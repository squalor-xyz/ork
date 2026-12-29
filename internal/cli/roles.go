// SPDX-License-Identifier: GPL-3.0-or-later

package cli

import (
	"bufio"
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"slices"
	"strconv"
	"strings"

	"github.com/squalor-xyz/ork/internal/daemon"
	"github.com/squalor-xyz/ork/internal/roles"
)

// roles prints the embedded role prompts (print, which never needs the daemon)
// or shows a project's role matrix (matrix).
func (a *App) roles(ctx context.Context, o *output, args []string) int {
	if len(args) > 0 && args[0] == "matrix" {
		return a.rolesMatrix(ctx, o, args[1:])
	}
	if len(args) == 0 || args[0] != "print" {
		return o.usage("roles needs the subcommand print or matrix")
	}
	fs := flag.NewFlagSet("roles print", flag.ContinueOnError)
	fs.BoolVar(&o.json, "json", o.json, "print JSON")
	pos, err := parse(fs, args[1:])
	if err != nil {
		return o.usage("roles print: %v", err)
	}
	if len(pos) > 1 {
		return o.usage("roles print takes at most one ROLE, got %d arguments", len(pos))
	}
	names := roles.Names()
	if len(pos) == 1 {
		names = []string{pos[0]}
	}
	type entry struct {
		Name   string `json:"name"`
		Prompt string `json:"prompt"`
	}
	var entries []entry
	for _, name := range names {
		prompt, err := roles.Prompt(name)
		if err != nil {
			return o.usage("%v (roles: %s)", err, strings.Join(roles.Names(), ", "))
		}
		entries = append(entries, entry{name, prompt})
	}
	if o.json {
		return o.printJSON(map[string]any{"roles": entries})
	}
	for i, e := range entries {
		if len(pos) == 0 { // all four: a header line before each prompt
			if i > 0 {
				fmt.Fprintln(o.stdout)
			}
			fmt.Fprintf(o.stdout, "==== %s ====\n", e.Name)
		}
		fmt.Fprint(o.stdout, e.Prompt)
		if !strings.HasSuffix(e.Prompt, "\n") {
			fmt.Fprintln(o.stdout)
		}
	}
	return ExitOK
}

// rolesMatrix shows the role matrix of a project: slicer's text, then which
// rows ork uses. It reads through the daemon and changes nothing.
func (a *App) rolesMatrix(ctx context.Context, o *output, args []string) int {
	if len(args) > 0 && args[0] == "apply" {
		return a.rolesMatrixApply(ctx, o, args[1:])
	}
	if len(args) > 0 && args[0] == "copy" {
		return a.rolesMatrixCopy(ctx, o, args[1:])
	}
	if len(args) > 0 && (args[0] == "pin" || args[0] == "unpin") {
		return a.rolesMatrixPin(ctx, o, args[0] == "pin", args[1:])
	}
	if len(args) > 0 && args[0] == "resync" {
		return a.rolesMatrixResync(ctx, o, args[1:])
	}
	fs := flag.NewFlagSet("roles matrix", flag.ContinueOnError)
	fs.BoolVar(&o.json, "json", o.json, "print JSON")
	pos, err := parse(fs, args)
	if err != nil {
		return o.usage("roles matrix: %v", err)
	}
	if len(pos) != 1 {
		return o.usage("roles matrix takes PROJECT, got %d arguments", len(pos))
	}
	var out daemon.RolesMatrixResult
	if code := a.call(ctx, o, daemon.MethodRolesMatrix, daemon.RolesMatrixParams{Project: pos[0]}, &out); code != ExitOK {
		return code
	}
	if o.json {
		return o.printJSON(out)
	}
	for _, line := range daemon.FormatMatrix(&out) {
		fmt.Fprintln(o.stdout, line)
	}
	return ExitOK
}

// rolesMatrixCopy copies one project's role matrix to others through the daemon
// (S261, *proposed*). It always previews with a dry run, then asks per project
// (Enter is no) unless --yes, then writes the confirmed projects in one call,
// each bound to the steps its preview showed (S548).
// A failed check stops the copy before any question. With --json the prompts go
// to stderr and stdout holds the last result as the daemon sent it.
func (a *App) rolesMatrixCopy(ctx context.Context, o *output, args []string) int {
	fs := flag.NewFlagSet("roles matrix copy", flag.ContinueOnError)
	fs.BoolVar(&o.json, "json", o.json, "print JSON")
	all := fs.Bool("all", false, "copy to every other registered project")
	dry := fs.Bool("dry-run", false, "show what would change and write nothing")
	yes := fs.Bool("yes", false, "write without asking per project")
	pos, err := parse(fs, args)
	if err != nil {
		return o.usage("roles matrix copy: %v", err)
	}
	switch {
	case len(pos) == 0:
		return o.usage("roles matrix copy needs FROM and TO... or --all")
	case len(pos) == 1 && !*all:
		return o.usage("roles matrix copy needs TO... or --all after FROM")
	case len(pos) > 1 && *all:
		return o.usage("roles matrix copy takes TO... or --all, not both")
	}
	params := daemon.MatrixCopyParams{From: pos[0], All: *all}
	if !*all {
		params.To = pos[1:]
	}
	preview := params
	preview.DryRun = true
	var checked daemon.MatrixCopyResult
	if code := a.call(ctx, o, daemon.MethodMatrixCopy, preview, &checked); code != ExitOK {
		return code
	}
	// show prints a result as text, or as the one JSON value; exit is 1 when a
	// project failed.
	show := func(res daemon.MatrixCopyResult) int {
		if o.json {
			o.printJSON(res)
		} else {
			printMatrixCopy(o.stdout, res)
		}
		return copyExit(res)
	}
	var todo []string
	for _, p := range checked.Projects {
		if p.Status == daemon.CopyWouldChange {
			todo = append(todo, p.Project)
		}
	}
	failed := copyExit(checked) != ExitOK
	if *dry || failed || len(todo) == 0 {
		code := show(checked)
		if failed && !*dry && !o.json {
			fmt.Fprintln(o.stdout, "nothing written: fix the failed projects, then copy again")
		}
		return code
	}
	if !o.json && *yes {
		printMatrixCopy(o.stdout, checked)
	}
	confirmed := todo
	if !*yes {
		confirmed = nil
		prompts := o.stdout
		if o.json {
			prompts = o.stderr
		}
		input := a.Input
		if input == nil {
			input = os.Stdin
		}
		reader := bufio.NewReader(input)
		for _, project := range checked.Projects {
			if !o.json {
				printMatrixCopy(o.stdout, daemon.MatrixCopyResult{Projects: []daemon.MatrixCopyProject{project}})
			}
			if project.Status != daemon.CopyWouldChange {
				continue
			}
			name := project.Project
			fmt.Fprintf(prompts, "Copy %s's matrix to %s? [y/N] ", params.From, name)
			line, err := readLine(reader, prompts)
			if err != nil && err != io.EOF {
				return o.failErr(err)
			}
			if yesNo(strings.TrimSpace(line)) == "yes" {
				confirmed = append(confirmed, name)
			}
		}
	}
	if len(confirmed) == 0 {
		if o.json {
			o.printJSON(checked)
		} else {
			fmt.Fprintln(o.stdout, "nothing copied")
		}
		return ExitOK
	}
	// Bind each confirmed project to the steps its preview showed, so the daemon
	// refuses a project whose copy changed since the owner said yes (S548).
	expect := map[string][]daemon.MatrixCopyStep{}
	rows := map[string]string{}
	for _, p := range checked.Projects {
		if slices.Contains(confirmed, p.Project) {
			expect[p.Project] = p.Steps
			rows[p.Project] = p.Digest
		}
	}
	var written daemon.MatrixCopyResult
	if code := a.call(ctx, o, daemon.MethodMatrixCopy, daemon.MatrixCopyParams{From: params.From, To: confirmed, ExpectSteps: expect, ExpectRows: rows}, &written); code != ExitOK {
		return code
	}
	if !o.json {
		fmt.Fprintln(o.stdout, "written:")
		for _, project := range written.Projects {
			if project.Status == daemon.CopyChanged {
				// Keep the step count, but do not repeat the already shown plan.
				noun := "steps"
				if len(project.Steps) == 1 {
					noun = "step"
				}
				fmt.Fprintf(o.stdout, "%s: %s (%d %s)\n", project.Project, project.Status, len(project.Steps), noun)
			} else {
				printMatrixCopy(o.stdout, daemon.MatrixCopyResult{Projects: []daemon.MatrixCopyProject{project}})
			}
		}
		return copyExit(written)
	}
	return show(written)
}

// copyExit is 1 when a project of the result failed, else 0. A skipped project
// is not a failure.
func copyExit(r daemon.MatrixCopyResult) int {
	for _, p := range r.Projects {
		if p.Status == daemon.CopyFailed {
			return ExitFailure
		}
	}
	return ExitOK
}

// printMatrixCopy prints one block per project: its status line, then each step
// and each warning, indented.
func printMatrixCopy(w io.Writer, r daemon.MatrixCopyResult) {
	for _, p := range r.Projects {
		switch p.Status {
		case daemon.CopyWouldChange, daemon.CopyChanged:
			noun := "steps"
			if len(p.Steps) == 1 {
				noun = "step"
			}
			fmt.Fprintf(w, "%s: %s (%d %s)\n", p.Project, p.Status, len(p.Steps), noun)
			for _, step := range p.Steps {
				fields := ""
				for _, key := range []string{"role", "when", "agent", "vendor", "model", "reasoning", "note"} {
					if value, ok := step.Fields[key]; ok {
						if value == "" || strings.ContainsAny(value, " \t\n\r") {
							value = strconv.Quote(value)
						}
						fields += " " + key + "=" + value
					}
				}
				if step.Changed {
					fmt.Fprintf(w, "  %s %s%s\n", step.Op, step.ID, fields)
				} else {
					fmt.Fprintf(w, "  %s %s: unchanged\n", step.Op, step.ID)
				}
			}
			for _, warning := range p.Warnings {
				fmt.Fprintf(w, "  warning: %s\n", warning)
			}
		case daemon.CopyFailed, daemon.CopySkipped:
			text := p.Status
			if p.Error != nil && p.Status == daemon.CopyFailed {
				text += ": " + p.Error.Message + " (" + p.Error.Code + ")"
			} else if p.Error != nil {
				text += ": " + p.Error.Message
			}
			for _, line := range wrapLines(p.Project+": "+text, 80, "  ") {
				fmt.Fprintln(w, line)
			}
		default:
			fmt.Fprintf(w, "%s: %s\n", p.Project, p.Status)
		}
	}
}

// rolesMatrixPin pins a project's role matrix to ork's, or unpins it (S2210, adj
// 1455). A change clears the mark, so the next sync follows the first-sync rule.
func (a *App) rolesMatrixPin(ctx context.Context, o *output, pinned bool, args []string) int {
	verb := "unpin"
	if pinned {
		verb = "pin"
	}
	fs := flag.NewFlagSet("roles matrix "+verb, flag.ContinueOnError)
	fs.BoolVar(&o.json, "json", o.json, "print JSON")
	pos, err := parse(fs, args)
	if err != nil {
		return o.usage("roles matrix %s: %v", verb, err)
	}
	if len(pos) != 1 {
		return o.usage("roles matrix %s takes PROJECT, got %d arguments", verb, len(pos))
	}
	var out daemon.MatrixSetPinResult
	if code := a.call(ctx, o, daemon.MethodMatrixSetPin, daemon.MatrixSetPinParams{Project: pos[0], Pinned: pinned}, &out); code != ExitOK {
		return code
	}
	if o.json {
		return o.printJSON(out)
	}
	if pinned {
		fmt.Fprintf(o.stdout, "%s: role matrix pinned to ork's\n", out.Project)
		fmt.Fprintf(o.stdout, "  if it differs from ork's now, run: ork roles matrix resync %s\n", out.Project)
	} else {
		fmt.Fprintf(o.stdout, "%s: role matrix unpinned; ork no longer syncs it\n", out.Project)
	}
	return ExitOK
}

// rolesMatrixResync overwrites a project's role matrix with ork's, and its own
// edits go (S2210, adj 1457). It previews with a dry run, asks (Enter is no)
// unless --yes, then writes bound to the digest the preview showed. A write
// commits the matrix files with uncommitted edits first. With --json the prompt
// goes to stderr and stdout holds the result as the daemon sent it.
func (a *App) rolesMatrixResync(ctx context.Context, o *output, args []string) int {
	fs := flag.NewFlagSet("roles matrix resync", flag.ContinueOnError)
	fs.BoolVar(&o.json, "json", o.json, "print JSON")
	yes := fs.Bool("yes", false, "write without asking")
	pos, err := parse(fs, args)
	if err != nil {
		return o.usage("roles matrix resync: %v", err)
	}
	if len(pos) != 1 {
		return o.usage("roles matrix resync takes PROJECT, got %d arguments", len(pos))
	}
	name := pos[0]
	var preview daemon.MatrixResyncResult
	if code := a.call(ctx, o, daemon.MethodMatrixResync, daemon.MatrixResyncParams{Project: name, DryRun: true}, &preview); code != ExitOK {
		return code
	}
	if !o.json {
		printMatrixResync(o.stdout, preview, "commit first")
	}
	// Nothing to change still writes: the write stores the mark and clears drift,
	// and it asks nothing (S2210, adj 1457).
	changes := preview.Status == daemon.CopyWouldChange || len(preview.Uncommitted) > 0
	if changes && !*yes {
		prompts := o.stdout
		if o.json {
			prompts = o.stderr
		}
		input := a.Input
		if input == nil {
			input = os.Stdin
		}
		question := fmt.Sprintf("Overwrite %s's role matrix with ork's? Its own spec check and UI pass rows stay. [y/N] ", name)
		if preview.Status != daemon.CopyWouldChange {
			// Only uncommitted files pend: the write commits them and changes nothing else.
			question = fmt.Sprintf("Commit %s's matrix files? [y/N] ", name)
		}
		fmt.Fprint(prompts, question)
		line, err := readLine(bufio.NewReader(input), prompts)
		if err != nil && err != io.EOF {
			return o.failErr(err)
		}
		if yesNo(strings.TrimSpace(line)) != "yes" {
			if o.json {
				return o.printJSON(preview)
			}
			fmt.Fprintln(o.stdout, "nothing written")
			return ExitOK
		}
	}
	var written daemon.MatrixResyncResult
	if code := a.call(ctx, o, daemon.MethodMatrixResync, daemon.MatrixResyncParams{Project: name, Expect: preview.Digest}, &written); code != ExitOK {
		return code
	}
	if o.json {
		return o.printJSON(written)
	}
	printMatrixResyncWritten(o.stdout, written)
	return ExitOK
}

// printMatrixResyncWritten prints what a re-sync wrote, without the steps the
// preview already showed: the files committed first, then the status with its
// step count, or one line when the matrix already matched ork's.
func printMatrixResyncWritten(w io.Writer, r daemon.MatrixResyncResult) {
	for _, path := range r.Uncommitted {
		fmt.Fprintf(w, "committed first: %s\n", path)
	}
	if r.Status != daemon.CopyChanged {
		fmt.Fprintf(w, "%s: role matrix matches ork's; drift cleared\n", r.Project)
		return
	}
	noun := "steps"
	if len(r.Steps) == 1 {
		noun = "step"
	}
	fmt.Fprintf(w, "%s: %s (%d %s)\n", r.Project, r.Status, len(r.Steps), noun)
}

// printMatrixResync prints a re-sync's steps as a copy prints them, then each
// matrix file with uncommitted edits, labelled as the caller says.
func printMatrixResync(w io.Writer, r daemon.MatrixResyncResult, label string) {
	printMatrixCopy(w, daemon.MatrixCopyResult{Projects: []daemon.MatrixCopyProject{{Project: r.Project, Status: r.Status, Steps: r.Steps, Warnings: r.Warnings}}})
	for _, path := range r.Uncommitted {
		fmt.Fprintf(w, "%s: %s\n", label, path)
	}
}

// rolesMatrixApply forwards a file or stdin to the daemon as slicer's set.
func (a *App) rolesMatrixApply(ctx context.Context, o *output, args []string) int {
	fs := flag.NewFlagSet("roles matrix apply", flag.ContinueOnError)
	fs.BoolVar(&o.json, "json", o.json, "print JSON")
	file := fs.String("file", "", "read change set from PATH")
	stdin := fs.Bool("stdin", false, "read change set from stdin")
	dry := fs.Bool("dry-run", false, "validate without writing")
	pos, err := parse(fs, args)
	if err != nil {
		return o.usage("roles matrix apply: %v", err)
	}
	fileGiven := false
	fs.Visit(func(f *flag.Flag) {
		if f.Name == "file" {
			fileGiven = true
		}
	})
	if len(pos) != 1 || fileGiven == *stdin || fileGiven && *file == "" {
		return o.usage("roles matrix apply needs PROJECT and exactly one of --file PATH or --stdin")
	}
	var set []byte
	if *stdin {
		input := a.Input
		if input == nil {
			input = os.Stdin
		}
		set, err = io.ReadAll(input)
	} else {
		set, err = os.ReadFile(*file)
	}
	if err != nil {
		return o.usage("roles matrix apply: %v", err)
	}
	if !json.Valid(set) {
		return o.usage("roles matrix apply: change set must be valid JSON")
	}
	var out daemon.MatrixApplyResult
	if code := a.call(ctx, o, daemon.MethodMatrixApply, daemon.MatrixApplyParams{Project: pos[0], Set: set, DryRun: *dry}, &out); code != ExitOK {
		return code
	}
	if o.json {
		return o.printJSON(out)
	}
	var result struct {
		Steps []struct {
			Op      string `json:"op"`
			ID      string `json:"id"`
			Changed bool   `json:"changed"`
		} `json:"steps"`
	}
	if err := json.Unmarshal(out.Slicer, &result); err != nil {
		return o.usage("roles matrix apply: %v", err)
	}
	if *dry {
		fmt.Fprintln(o.stdout, "dry run: nothing written")
	}
	if len(result.Steps) == 0 {
		fmt.Fprintln(o.stdout, "no steps: matrix unchanged")
	}
	for _, step := range result.Steps {
		state := "unchanged"
		if step.Changed {
			state = "changed"
		}
		fmt.Fprintf(o.stdout, "%s %s: %s\n", step.Op, step.ID, state)
	}
	for _, warning := range out.Warnings {
		fmt.Fprintln(o.stdout, warning)
	}
	return ExitOK
}
