// SPDX-License-Identifier: GPL-3.0-or-later

package cli

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"text/tabwriter"
	"time"
	"unicode"

	"github.com/squalor-xyz/ork/internal/daemon"
	"github.com/squalor-xyz/ork/internal/engine"
	"github.com/squalor-xyz/ork/internal/registry"
	"github.com/squalor-xyz/ork/internal/runrec"
	"github.com/squalor-xyz/ork/internal/slicercli"
	"github.com/squalor-xyz/ork/internal/source"
)

// status prints each project's needs-you count and active relays.
func (a *App) status(ctx context.Context, o *output, args []string) int {
	fs := flag.NewFlagSet("status", flag.ContinueOnError)
	project := fs.String("project", "", "show only this project")
	summary := fs.Bool("summary", false, "summarize one project's running, needs-you, blocked and next items")
	fs.BoolVar(&o.json, "json", o.json, "print JSON")
	pos, err := parse(fs, args)
	if err != nil {
		return o.usage("status: %v", err)
	}
	if len(pos) > 0 {
		return o.usage("status takes no arguments, got %q", pos[0])
	}
	var res daemon.StatusResult
	if code := a.call(ctx, o, daemon.MethodStatus, daemon.StatusParams{Project: *project}, &res); code != 0 {
		return code
	}
	if *summary {
		return a.statusSummary(ctx, o, res, *project)
	}
	if o.json {
		return o.printJSON(res)
	}
	// S1641 (*proposed*): the PATH the daemon runs checks with.
	if res.DaemonPath != "" {
		fmt.Fprintf(o.stdout, "daemon PATH: %s\n", runrec.PlainText(res.DaemonPath))
	}
	// The vendors that are out come first: they change what every run does (S169).
	for _, v := range res.VendorsOut {
		fmt.Fprintln(o.stdout, v.Sentence())
	}
	if len(res.Projects) == 0 {
		fmt.Fprintln(o.stdout, daemon.NoProjectsGuide)
		return ExitOK
	}
	now := time.Now()
	if a.Now != nil {
		now = a.Now()
	}
	for _, p := range res.Projects {
		name := p.Name
		if p.Unavailable {
			name += " (removed)"
		}
		if p.Muted {
			name += " (muted)"
		}
		if p.MatrixPin != "" { // S2210
			name += " (matrix " + p.MatrixPin + ")"
		}
		needsYou := p.ShownNeedsYou()
		if p.Muted {
			// The asks stay open in the daemon; only this text leaves them out.
			p.Open, p.Held, p.SpecQuestions = nil, nil, nil
		}
		inProgress := 0
		for _, r := range p.EngineRuns {
			if r.Section(p.EngineRuns) == source.SectionRunning {
				inProgress++
			}
		}
		fmt.Fprintf(o.stdout, "%s: needs you %d, in progress %d, active relays %d\n", name, needsYou, inProgress, len(p.ActiveRelays))
		if p.MatrixPin == daemon.MatrixPinDrifted { // S2210
			fmt.Fprintf(o.stdout, "  role matrix differs from ork's and is not synced\n    take ork's: ork roles matrix resync %s\n    keep this one: ork roles matrix unpin %s\n", p.Name, p.Name)
		}
		// The daemon's own rebuild: the drain that holds role starts, or the failure (S431).
		if p.Rebuild != nil {
			fmt.Fprintf(o.stdout, "  %s\n", p.Rebuild.Message)
			for _, line := range p.Rebuild.Output {
				fmt.Fprintf(o.stdout, "    %s\n", line)
			}
		}
		if p.OwnerHold {
			blockers, held := statusOwnerRows(p)
			printOwnerGroups(o.stdout, blockers, held)
		} else {
			for _, r := range p.Open {
				fmt.Fprintf(o.stdout, "  #%d %s  %s\n", r.ID, r.Key, r.Title)
			}
		}
		for _, it := range p.Held {
			fmt.Fprintf(o.stdout, "  %s  %s  (needs-owner)\n", it.ID, it.Title)
		}
		if !p.OwnerHold {
			for _, q := range p.SpecQuestions {
				fmt.Fprintf(o.stdout, "  %s\n", specQuestionLine(q))
			}
		}
		for _, r := range p.ActiveRelays {
			items := strings.Join(r.Items, ",")
			if items == "" {
				items = "-"
			}
			fmt.Fprintf(o.stdout, "  relay %s %s %s (%d steps, %d running)\n", r.ID, items, r.State, r.Steps, r.Running)
			if step := r.RunningStep; step != nil {
				// Say what the Running row says: no "<id> <role>" label (S150).
				running := *step
				running.Task = daemon.StripTaskLabel(running.Task, r.Items, running.Role)
				fmt.Fprintf(o.stdout, "    %s\n", daemon.FormatRelayStep("running", running))
			}
			if step := r.FailedStep; step != nil {
				fmt.Fprintf(o.stdout, "    %s\n", daemon.FormatRelayStep("failed", *step))
			}
		}
		for _, section := range []source.Section{source.SectionNeeds, source.SectionRunning} {
			for _, r := range p.EngineRuns {
				if r.Section(p.EngineRuns) != section {
					continue
				}
				fmt.Fprintf(o.stdout, "  %s %s %s%s", r.ID, r.Item, r.State, stateTime(r, now))
				if p.OwnerHold && r.State == runrec.StatePaused && r.Pending == runrec.PendingQuestion && !r.ResumeWaiting {
					// A question of an autopilot project is a blocker or held (S1985).
					if r.Blocker {
						fmt.Fprint(o.stdout, " (blocker)")
					} else {
						fmt.Fprint(o.stdout, " (held)")
					}
				}
				if r.ShapeRetry {
					fmt.Fprint(o.stdout, " (shape retry)")
				}
				// The first line of a question is on the row; the other lines and
				// the command to run next follow, one to a line (S240, proposed).
				waitLines, next := splitWait(r.Wait)
				if len(waitLines) > 0 {
					again := ""
					if r.State == "awaiting-approval" && r.LandFixes > 0 {
						// A red landing re-check had its fix round: this is the second approval (S238).
						again = ", again: the landing was blocked and its fix round is done"
					}
					fmt.Fprintf(o.stdout, " (wait: %s%s)", waitLines[0], again)
				}
				if len(r.Denials) > 0 {
					fmt.Fprint(o.stdout, " "+statusDenialsText(r.Denials))
				}
				fmt.Fprintln(o.stdout)
				for _, line := range waitLines[min(1, len(waitLines)):] {
					fmt.Fprintf(o.stdout, "      %s\n", line)
				}
				if next != "" {
					fmt.Fprintf(o.stdout, "    next: %s\n", hintCommand(next))
				}
				// The wave comes after the question, its options and the next:
				// command, so they stay together (S553, ui.status-wave-line-order).
				if r.Wave != "" {
					fmt.Fprintf(o.stdout, "    wave: %s\n", plainLine(r.Wave))
				}
				if r.ReleaseTarget != "" {
					fmt.Fprintf(o.stdout, "    release target: %s", plainLine(r.ReleaseTarget))
					if r.PlannedWave != 0 {
						fmt.Fprintf(o.stdout, ", planned wave %d", r.PlannedWave)
					}
					fmt.Fprintln(o.stdout)
				}
				if c := r.LastCheck; c != nil {
					fmt.Fprintf(o.stdout, "    %s\n", c.Text())
				}
				for _, w := range r.Working {
					fmt.Fprintf(o.stdout, "    %s\n", workingLine(w, now))
				}
				if r.Error != "" {
					fmt.Fprintf(o.stdout, "    error: %s\n", strings.NewReplacer("\r\n", " ", "\n", " ", "\r", " ").Replace(r.Error))
				}
			}
		}
		for _, line := range findingLines(p.EngineRuns) {
			fmt.Fprintf(o.stdout, "  %s\n", line)
		}
		for _, e := range p.Errors {
			fmt.Fprintf(o.stdout, "  error %s: %s (%s)\n", e.Part, e.Message, e.Code)
		}
	}
	return ExitOK
}

// statusDenialsText bounds the CLI summary; the snapshot and TUI keep full texts.
func statusDenialsText(denials []string) string {
	command := "commands"
	if len(denials) == 1 {
		command = "command"
	}
	first := []rune(denials[0])
	text := string(first)
	if len(first) > 40 {
		text = string(first[:37]) + "..."
	}
	return fmt.Sprintf("(denied: %d %s, first: %s)", len(denials), command, text)
}

// workingLine says what runs, for how long, how long ago a role last sent
// output and how long the machine slept meanwhile (S235, proposed). A check has
// no last output, and a clause that does not apply is left out.
func workingLine(w source.EngineWork, now time.Time) string {
	line := fmt.Sprintf("working: %s, %s", w.What, workingDuration(now.Sub(w.Since)))
	var clauses []string
	if !w.LastOutput.IsZero() {
		clauses = append(clauses, "last output "+workingDuration(now.Sub(w.LastOutput))+" ago")
	}
	if w.SleptSeconds > 0 {
		clauses = append(clauses, "slept "+workingDuration(time.Duration(w.SleptSeconds)*time.Second))
	}
	if len(clauses) > 0 {
		line += " (" + strings.Join(clauses, ", ") + ")"
	}
	return line
}

// workingDuration prints seconds under a minute, NNm under an hour and
// NhMMm above. A negative span (clocks that disagree) prints as zero.
func workingDuration(d time.Duration) string {
	d = max(d, 0)
	switch {
	case d < time.Minute:
		return fmt.Sprintf("%ds", int(d/time.Second))
	case d < time.Hour:
		return fmt.Sprintf("%dm", int(d/time.Minute))
	}
	return fmt.Sprintf("%dh%02dm", int(d/time.Hour), int(d%time.Hour/time.Minute))
}

// projects dispatches the projects subcommands.
func (a *App) projects(ctx context.Context, o *output, args []string) int {
	if len(args) == 0 {
		return o.usage("projects needs add, list, show, rm, set, setup, pin or unpin")
	}
	sub, rest := args[0], args[1:]
	fs := flag.NewFlagSet("projects "+sub, flag.ContinueOnError)
	fs.BoolVar(&o.json, "json", o.json, "print JSON")
	switch sub {
	case "list":
		pos, err := parse(fs, rest)
		if err != nil {
			return o.usage("projects list: %v", err)
		}
		if len(pos) > 0 {
			return o.usage("projects list takes no arguments, got %q", pos[0])
		}
		return a.withDaemon(ctx, o, func(c *daemon.Client) int {
			list, err := c.Projects(ctx)
			if err != nil {
				return o.failErr(err)
			}
			if o.json {
				return o.printJSON(daemon.ProjectsResult{Projects: list})
			}
			printProjects(o.stdout, list)
			return ExitOK
		})
	case "show":
		pos, err := parse(fs, rest)
		if err != nil {
			return o.usage("projects show: %v", err)
		}
		if len(pos) != 1 {
			return o.usage("projects show takes one NAME, got %d arguments", len(pos))
		}
		var res daemon.ProjectsShowResult
		if code := a.call(ctx, o, daemon.MethodProjectsShow, daemon.ProjectsShowParams{Name: pos[0]}, &res); code != 0 {
			return code
		}
		if o.json {
			return o.printJSON(res)
		}
		printProjectShow(o.stdout, res)
		return ExitOK
	case "add":
		name := fs.String("name", "", "the project's name; default is the path's base name")
		scan := fs.String("scan", "", "list the projects below this folder and add them")
		yes := fs.Bool("yes", false, "with --scan, add the tracked projects without asking")
		pos, err := parse(fs, rest)
		if err != nil {
			return o.usage("projects add: %v", err)
		}
		if *scan != "" {
			return a.projectsScan(ctx, o, *scan, *yes, *name != "", pos)
		}
		if *yes {
			return o.usage("projects add: --yes needs --scan")
		}
		if len(pos) > 1 || (len(pos) == 0 && o.json) {
			return o.usage("projects add takes one PATH, got %d arguments", len(pos))
		}
		if len(pos) == 0 {
			getwd := a.Getwd
			if getwd == nil {
				getwd = os.Getwd
			}
			dir, err := getwd()
			if err != nil {
				return o.failErr(err)
			}
			projectName := *name
			if projectName == "" {
				projectName = filepath.Base(dir)
			}
			fmt.Fprintf(o.stdout, "Add %s as project %s? [y/N]: ", dir, projectName)
			input := a.Input
			if input == nil {
				input = os.Stdin
			}
			answer, err := bufio.NewReader(input).ReadString('\n')
			if err != nil && err != io.EOF {
				return o.failErr(err)
			}
			if yesNo(strings.TrimSpace(answer)) != "yes" {
				return o.fail(ExitFailure, "cancelled", "cancelled")
			}
			pos = []string{dir}
		}
		if !filepath.IsAbs(pos[0]) {
			return o.usage("path %q is not absolute", pos[0])
		}
		return a.withDaemon(ctx, o, func(c *daemon.Client) int {
			p, err := c.AddProject(ctx, pos[0], *name)
			if err != nil {
				return o.failErr(err)
			}
			effective, _ := effectiveCheckCommand(ctx, slicercli.Client{Bin: a.Tools.Slicer, Timeout: versionTimeout}, p)
			setup := engine.SetupWarnings(effective, func(name string) bool {
				_, err := os.Stat(filepath.Join(p.Path, name))
				return err == nil
			})
			if setup == nil {
				setup = []string{}
			}
			if o.json {
				return o.printJSON(map[string]any{"project": p, "setup": setup})
			}
			adj := ""
			if p.Adj {
				adj = " (adj)"
			}
			fmt.Fprintf(o.stdout, "added %s %s%s\n", p.Name, p.Path, adj)
			for _, warning := range setup {
				fmt.Fprintf(o.stdout, "setup: %s\n", warning)
			}
			return ExitOK
		})
	case "rm":
		pos, err := parse(fs, rest)
		if err != nil {
			return o.usage("projects rm: %v", err)
		}
		if len(pos) != 1 {
			return o.usage("projects rm takes one NAME, got %d arguments", len(pos))
		}
		return a.withDaemon(ctx, o, func(c *daemon.Client) int {
			if err := c.RemoveProject(ctx, pos[0]); err != nil {
				return o.failErr(err)
			}
			if o.json {
				return o.printJSON(map[string]any{"removed": pos[0]})
			}
			fmt.Fprintf(o.stdout, "removed %s\n", pos[0])
			return ExitOK
		})
	case "set":
		return a.projectsSet(ctx, o, fs, rest)
	case "setup":
		dryRun := fs.Bool("dry-run", false, "print the command without running it")
		pos, err := parse(fs, rest)
		if err != nil {
			return o.usage("projects setup: %v", err)
		}
		if len(pos) != 2 || !slices.Contains([]string{"slicer-init", "relay-roles-init", "adj-init", "adj-off"}, pos[1]) {
			return o.usage("projects setup NAME STEP: STEP is slicer-init, relay-roles-init, adj-init or adj-off")
		}
		var res daemon.ProjectSetupResult
		if code := a.call(ctx, o, daemon.MethodProjectSetup, daemon.ProjectSetupParams{Project: pos[0], Step: pos[1], Preview: *dryRun}, &res); code != 0 {
			return code
		}
		if o.json {
			return o.printJSON(res)
		}
		if !res.Done {
			fmt.Fprintf(o.stdout, "would run: %s\n", res.Command)
		} else {
			fmt.Fprintf(o.stdout, "ran: %s", res.Command)
			if res.Adj != nil {
				state := "off"
				if *res.Adj {
					state = "on"
				}
				fmt.Fprintf(o.stdout, " (adj %s)", state)
			}
			fmt.Fprintln(o.stdout)
		}
		return ExitOK
	case "pin":
		return a.projectsPin(ctx, o, fs, rest)
	case "unpin":
		return a.projectsUnpin(ctx, o, fs, rest)
	}
	return o.usage("unknown projects command %q", sub)
}

func printProjects(w io.Writer, list []registry.Project) {
	tw := tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
	for _, p := range list {
		var words []string
		if p.Adj {
			words = append(words, "adj")
		}
		if p.Push {
			words = append(words, "push")
		}
		if len(p.UIPassSkills) > 0 {
			words = append(words, "ui-pass-skills="+strings.Join(p.UIPassSkills, ","))
		}
		if p.MatrixDrifted { // S2210
			words = append(words, "matrix=drifted")
		} else if p.MatrixUnpinned {
			words = append(words, "matrix=unpinned")
		}
		cell := "-"
		if len(words) > 0 {
			cell = strings.Join(words, " ")
		}
		fmt.Fprintf(tw, "%s\t%s\t%s", p.Name, p.Path, cell)
		if p.NotifyCommand != "" {
			command := strings.Join(strings.Fields(runrec.PlainText(p.NotifyCommand)), " ")
			fmt.Fprintf(tw, "\tnotify_command=%s", command)
		}
		fmt.Fprintln(tw)
	}
	tw.Flush()
}

// matrixPin is the role matrix row of projects show (S2210, adj 1455): source
// for ork, which the others sync from, else unpinned, drifted or pinned.
func matrixPin(p registry.Project) string {
	switch {
	case p.Name == "ork":
		return "source"
	case p.MatrixUnpinned:
		return "unpinned"
	case p.MatrixDrifted:
		return "drifted"
	}
	return "pinned"
}

// printProjectShow prints a project's settings, one block per owner (S247,
// *proposed*): ork's registry entry, ork's global settings, slicer's config,
// slicer's role matrix and adj. A line is KEY and VALUE; a matrix row is one
// line. vendor_env prints the names of its keys and never a value. Every
// string comes from a file or a tool, so control characters are taken out.
func printProjectShow(w io.Writer, r daemon.ProjectsShowResult) {
	plain := func(s string) string {
		return strings.Join(strings.Split(runrec.PlainText(s), "\n"), " ")
	}
	text := func(s string) string {
		if s == "" {
			return "unset"
		}
		return plain(s)
	}
	list := func(items []string) string {
		if len(items) == 0 {
			return "unset"
		}
		return plain(strings.Join(items, ","))
	}
	block := func(heading string, rows [][2]string) {
		fmt.Fprintln(w, heading)
		tw := tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
		for _, row := range rows {
			fmt.Fprintf(tw, "%s\t%s\n", row[0], row[1])
		}
		tw.Flush()
	}
	partError := func(part string) string {
		for _, e := range r.Slicer.Errors {
			if e.Part == part {
				return fmt.Sprintf("%s (%s)", plain(e.Message), plain(e.Code))
			}
		}
		return "not read"
	}

	p := r.Project
	rows := [][2]string{
		{"name", text(p.Name)}, {"path", text(p.Path)}, {"adj", onOff(p.Adj)}, {"push", onOff(p.Push)},
		{"wake_commit", onOff(p.WakeCommit)},
		{"file_later", onOff(p.FileLater)},
		{"wake_refile", onOff(p.WakeRefile)},
		{"bell", onOff(p.BellOn())}, {"auto_land", onOff(p.AutoLandOn())},
		// S1623 (proposed): the autopilot switch, right after auto_land.
		{"auto", onOff(p.Auto)}, {"auto_answer", onOff(p.AutoAnswer)}, {"auto_answer_routine", onOff(p.AutoAnswerRoutine)}, {"cap", unsetOr(p.Cap)},
		{"matrix_pin", matrixPin(p)}, // S2210, adj 1455
		{"check_command", text(p.CheckCommand)}, {"round_check_command", text(p.RoundCheckCommand)},
		{"build_command", text(p.BuildCommand)}, {"contract_probe", text(p.ContractProbe)}, {"slicer_check_command", text(p.SlicerCheckCommand)}, {"no_verify_check", onOff(p.NoVerifyCheck)},
		{"check_minutes", unsetOr(p.CheckMinutes)}, {"budget_minutes", unsetOr(p.Budgets.Minutes)},
		{"budget_tokens", unsetOr(p.Budgets.Tokens)}, {"worktree_pattern", text(p.WorktreePattern)},
		{"branch_pattern", text(p.BranchPattern)}, {"ui_doc", text(p.UIDoc)},
		{"help_command", text(p.HelpCommand)},
		{"report_artifact", text(p.ReportArtifact)},
		{"ui_pass_skills", list(p.UIPassSkills)}, {"spec_check_rows", list(p.SpecCheckRows)},
		{"feedback_for", list(p.FeedbackFor)}, // S1763, *proposed*
		{"ui_pass_rows", list(p.UIPassRows)}, {"notify_command", text(p.NotifyCommand)},
		{"reviewer_scripts", list(p.ReviewerScripts)},
		{"local_trial", func() string {
			if p.LocalTrial == nil {
				return "unset"
			}
			return fmt.Sprintf("%s:%d", p.LocalTrial.Size, p.LocalTrial.Runs)
		}()},
	}
	if len(p.EnvironmentLines) == 0 {
		rows = append(rows, [2]string{"environment_line", "unset"})
	}
	for _, line := range p.EnvironmentLines {
		rows = append(rows, [2]string{"environment_line", text(line)})
	}
	if len(p.RefBundle) == 0 {
		rows = append(rows, [2]string{"ref_bundle", "unset"})
	}
	for _, path := range p.RefBundle {
		rows = append(rows, [2]string{"ref_bundle", text(path)})
	}
	if len(p.Permissions) == 0 {
		rows = append(rows, [2]string{"permission", "unset"})
	}
	for _, role := range slices.Sorted(maps.Keys(p.Permissions)) {
		perm, value := p.Permissions[role], ""
		if perm.Preset != "" {
			value = perm.Preset
		} else {
			value = "allow " + strings.Join(perm.Allow, ", ")
		}
		rows = append(rows, [2]string{"permission", plain(role) + ": " + plain(value)})
	}
	if len(p.VendorEnv) == 0 {
		rows = append(rows, [2]string{"vendor_env", "unset"})
	}
	for _, vendor := range slices.Sorted(maps.Keys(p.VendorEnv)) {
		keys := slices.Sorted(maps.Keys(p.VendorEnv[vendor]))
		rows = append(rows, [2]string{"vendor_env", plain(vendor) + ": " + plain(strings.Join(keys, ", "))})
	}
	block("ork (projects.json)", rows)

	g := r.Global
	fmt.Fprintln(w)
	block("ork (global)", [][2]string{
		{"global_cap", fmt.Sprintf("%s (effective %d)", unsetOr(g.GlobalCap), g.EffectiveGlobalCap)},
		{"daemon_idle_minutes", fmt.Sprintf("%s (effective %d)", unsetOr(g.DaemonIdleMinutes), g.EffectiveDaemonIdleMinutes)},
		{"owner", ownerOr(plain(g.Owner))}, {"file_answers", onOff(g.FileAnswers)},
	})

	// S1641 (*proposed*): the PATH the daemon runs checks with, and whether the
	// first word of each check command resolves on it. S1672 (*proposed*): a
	// daemon that sent no PATH checked nothing, so it gets no check_command row,
	// and a project with neither a check nor a round check command has no tool
	// to find. S1675 (*proposed*): the label is check_command, since each row
	// holds any CheckCommandProblems line (a missing tool, shell syntax, a named
	// file that does not exist), not only a missing tool. The JSON field
	// check_tools is unchanged.
	rows = [][2]string{{"PATH", text(r.DaemonPath)}}
	switch {
	case r.DaemonPath == "":
		rows = [][2]string{{"PATH", "not reported (restart the daemon)"}}
	case len(r.CheckTools) > 0:
		for _, problem := range r.CheckTools {
			rows = append(rows, [2]string{"check_command", plain(problem)})
		}
	case p.CheckCommand == "" && p.RoundCheckCommand == "":
		rows = append(rows, [2]string{"check_command", "no check command"})
	default:
		rows = append(rows, [2]string{"check_command", "found"})
	}
	fmt.Fprintln(w)
	block("daemon", rows)

	var config map[string]json.RawMessage
	if err := json.Unmarshal(r.Slicer.Config, &config); err != nil || config == nil {
		config = nil
	}
	rows = nil
	if config == nil {
		rows = append(rows, [2]string{"unavailable", partError("config")})
	}
	for _, key := range slices.Sorted(maps.Keys(config)) {
		value, raw := "", config[key]
		var s string
		if strings.HasPrefix(strings.TrimSpace(string(raw)), `"`) && json.Unmarshal(raw, &s) == nil {
			value = s
		} else {
			value = string(raw)
		}
		rows = append(rows, [2]string{plain(key), plain(value)})
	}
	fmt.Fprintln(w)
	if config != nil && len(config) == 0 {
		fmt.Fprintln(w, "slicer config")
		fmt.Fprintln(w, "no keys")
	} else {
		block("slicer config", rows)
	}

	fmt.Fprintln(w)
	fmt.Fprintln(w, "slicer relay-roles")
	m := r.Slicer.Matrix
	switch {
	case m == nil:
		fmt.Fprintf(w, "unavailable  %s\n", partError("matrix"))
	default:
		if m.Revision != "" {
			fmt.Fprintf(w, "revision  %s\n", plain(m.Revision))
		}
		for _, row := range m.Rows {
			words := []string{row.ID, row.Role, row.Agent, row.Model, row.Reasoning}
			words = slices.DeleteFunc(words, func(s string) bool { return s == "" })
			fmt.Fprintf(w, "%s  %s\n", plain(strings.Join(words, " ")), plain(row.Use))
		}
		if len(m.Rows) == 0 {
			fmt.Fprintln(w, "no rows")
		}
	}

	configFile := "absent"
	if r.Adj.ConfigFile {
		configFile = "present"
	}
	fmt.Fprintln(w)
	block("adj", [][2]string{{"enabled", onOff(r.Adj.Enabled)}, {"config_file", configFile}})
}

// projectsSet is `ork projects set NAME --field VALUE...` (S161, *proposed*).
// A flag that is given sets its field; a flag that is left out keeps the
// registry value. An empty string or 0 clears a field.
func (a *App) projectsSet(ctx context.Context, o *output, fs *flag.FlagSet, args []string) int {
	push := fs.String("push", "", "on or off: push the base branch after a landing")
	wakeCommit := fs.String("wake-commit", "", "on or off: commit tracking files on a relay wake")
	fileLater := fs.String("file-later", "", "on or off: file open later findings on a relay wake")
	wakeRefile := fs.String("wake-refile", "", "on or off: re-file a main that clashes with origin on a relay wake; off only reports the clash")
	bell := fs.String("bell", "", "on or off: ring the terminal bell for this project")
	mute := fs.String("mute", "", "on or off: hide the project's asks from ork status, the web dashboard and the TUI's Needs you list")
	notify := fs.String("notify", "", "the notification command; empty clears it")
	autoLand := fs.String("auto-land", "", "on or off: approve and land a passing run with no approve call (on unless set off)")
	autoAnswer := fs.String("auto-answer", "", "on or off: ork answers a routine owner question with its keep recommendation (off unless set on)")
	autoAnswerRoutine := fs.String("auto-answer-routine", "", "on or off: ork answers a question a role marks routine, under the owner's standing delegation (off unless set on)")
	uiDoc := fs.String("ui-doc", "", "the UI design doc, a path inside the project")
	helpCommand := fs.String("help-command", "", "the project CLI command prefix for spec-check --help; empty clears it")
	reportArtifact := fs.String("report-artifact", "", "the artifact slug of the published relay report; empty clears it")
	uiPassSkills := fs.String("ui-pass-skills", "", "comma-separated skills for a Claude UI pass; empty clears the list")
	reviewerScripts := fs.String("reviewer-scripts", "", "comma-separated project scripts a claude or claude-local reviewer and gate may run as python3 -I -B; empty clears the list")
	specCheckRows := fs.String("spec-check-rows", "", "comma-separated matrix rows the spec check runs on, in order (r16,r24); empty clears the list")
	feedbackFor := fs.String("feedback-for", "", "comma-separated tool names whose tool feedback this project receives (slicer,some-cli); empty clears the list")
	uiPassRows := fs.String("ui-pass-rows", "", "comma-separated matrix rows the UI pass runs on, in order (r36,r14); empty clears the list")
	worktree := fs.String("worktree-pattern", "", "the worktree path, with {id} or {id_lower}")
	branch := fs.String("branch-pattern", "", "the branch name, with {id} or {id_lower}")
	check := fs.String("check", "", "the check command")
	contractProbe := fs.String("contract-probe", "", "read-only command that prints the worktree's relay contract before landing; empty clears it")
	slicerCheck := fs.String("slicer-check", "", "a command run after the installed slicer check in every check, its output logged for the reviewer; never the gate; empty clears it")
	build := fs.String("build", "", "the self-host build-only command; empty clears it")
	autoRebuild := fs.String("auto-rebuild", "", "on or off: a self-host daemon rebuilds and restarts itself after a landing that leaves it behind main; needs --build (off unless set on)")
	roundCheck := fs.String("round-check", "", "a faster check command for the checks after implementer rounds; needs --check; empty clears it")
	noVerify := fs.Bool("no-verify", false, "store --check or --round-check even when the static check says it cannot run in the project's folder")
	dryRun := fs.Bool("dry-run", false, "run every check and show the change without saving")
	checkMinutes := fs.Int("check-minutes", 0, "minutes the check may run")
	capN := fs.Int("cap", 0, "the project's concurrent run cap")
	budgetMinutes := fs.Int("budget-minutes", 0, "the run time budget in minutes")
	budgetTokens := fs.Int("budget-tokens", 0, "the run token budget")
	specAheadBuffer := fs.Int("spec-ahead-buffer", 0, "draft specs ahead while fewer than N slices are ready (default 8); 0 clears it")
	localTrial := fs.String("local-trial", "", "SIZE:N gives the next N slices of size S, M or L to the local implementer whole; empty clears it (S2211)")
	preset := fs.String("preset", "", "go or python: set the implementer's allowlist to the language's list")
	replaceAllow := fs.Bool("replace-allow", false, "make the --allow patterns replace the role's list instead of adding to it")
	var envLines, permissions, allows, vendorEnvs, unsetVendorEnvs stringList
	fs.Var(&envLines, "env-line", "an environment line for the role briefs; repeat to give the list, one empty value clears it")
	var refBundle stringList // S1420; adj 1014
	fs.Var(&refBundle, "ref-bundle", "an absolute path of a reference file copied read-only into every run's refs dir at launch; repeat to give the list, one empty value clears it")
	fs.Var(&permissions, "permission", "ROLE=read-only sets a role's preset, ROLE= removes its entry")
	fs.Var(&allows, "allow", "ROLE=PATTERN adds a tool pattern to the role's list; repeat to add several")
	fs.Var(&vendorEnvs, "vendor-env", "VENDOR:KEY=VALUE sets one vendor environment variable")
	fs.Var(&unsetVendorEnvs, "unset-vendor-env", "VENDOR:KEY removes one vendor environment variable")
	pos, err := parse(fs, args)
	if err != nil {
		return o.usage("projects set: %v", err)
	}
	if len(pos) != 1 {
		return o.usage("projects set takes one NAME, got %d arguments", len(pos))
	}
	p := daemon.SetProjectParams{Name: pos[0], NoVerify: *noVerify, DryRun: *dryRun}
	given := map[string]bool{}
	fs.Visit(func(f *flag.Flag) { given[f.Name] = true })
	if given["notify"] {
		p.NotifyCommand = notify
	}
	if given["push"] {
		switch *push {
		case "on", "off":
			on := *push == "on"
			p.Push = &on
		default:
			return o.usage("projects set: --push takes on or off, got %q", *push)
		}
	}
	if given["wake-commit"] {
		switch *wakeCommit {
		case "on", "off":
			on := *wakeCommit == "on"
			p.WakeCommit = &on
		default:
			return o.usage("projects set: --wake-commit takes on or off, got %q", *wakeCommit)
		}
	}
	if given["file-later"] {
		switch *fileLater {
		case "on", "off":
			on := *fileLater == "on"
			p.FileLater = &on
		default:
			return o.usage("projects set: --file-later takes on or off, got %q", *fileLater)
		}
	}
	if given["wake-refile"] {
		switch *wakeRefile {
		case "on", "off":
			on := *wakeRefile == "on"
			p.WakeRefile = &on
		default:
			return o.usage("projects set: --wake-refile takes on or off, got %q", *wakeRefile)
		}
	}
	if given["bell"] {
		switch *bell {
		case "on", "off":
			on := *bell == "on"
			p.Bell = &on
		default:
			return o.usage("projects set: --bell takes on or off, got %q", *bell)
		}
	}
	if given["mute"] {
		switch *mute {
		case "on", "off":
			on := *mute == "on"
			p.Muted = &on
		default:
			return o.usage("projects set: --mute takes on or off, got %q", *mute)
		}
	}
	if given["auto-land"] {
		switch *autoLand {
		case "on", "off":
			on := *autoLand == "on"
			p.AutoLand = &on
		default:
			return o.usage("projects set: --auto-land takes on or off, got %q", *autoLand)
		}
	}
	if given["auto-answer"] {
		switch *autoAnswer {
		case "on", "off":
			on := *autoAnswer == "on"
			p.AutoAnswer = &on
		default:
			return o.usage("projects set: --auto-answer takes on or off, got %q", *autoAnswer)
		}
	}
	if given["auto-answer-routine"] {
		switch *autoAnswerRoutine {
		case "on", "off":
			on := *autoAnswerRoutine == "on"
			p.AutoAnswerRoutine = &on
		default:
			return o.usage("projects set: --auto-answer-routine takes on or off, got %q", *autoAnswerRoutine)
		}
	}
	if given["auto-rebuild"] {
		switch *autoRebuild {
		case "on", "off":
			on := *autoRebuild == "on"
			p.AutoRebuild = &on
		default:
			return o.usage("projects set: --auto-rebuild takes on or off, got %q", *autoRebuild)
		}
	}
	if given["ui-pass-skills"] {
		skills := []string{}
		if *uiPassSkills != "" {
			skills = strings.Split(*uiPassSkills, ",")
			for i := range skills {
				// Preserve forbidden control characters for the shared validator.
				if !strings.ContainsAny(skills[i], "\x00\r\n") {
					skills[i] = strings.TrimSpace(skills[i])
				}
			}
		}
		p.UIPassSkills = &skills
	}
	if given["reviewer-scripts"] {
		scripts := []string{}
		if *reviewerScripts != "" {
			scripts = strings.Split(*reviewerScripts, ",")
			for i := range scripts {
				// Preserve forbidden control characters for the shared validator.
				if !strings.ContainsAny(scripts[i], "\x00\r\n") {
					scripts[i] = strings.TrimSpace(scripts[i])
				}
			}
		}
		p.ReviewerScripts = &scripts
	}
	if given["feedback-for"] {
		tools := []string{}
		if *feedbackFor != "" {
			tools = strings.Split(*feedbackFor, ",")
			for i := range tools {
				// Preserve forbidden control characters for the shared validator.
				if !strings.ContainsFunc(tools[i], unicode.IsControl) {
					tools[i] = strings.TrimSpace(tools[i])
				}
			}
		}
		p.FeedbackFor = &tools
	}
	if given["spec-check-rows"] {
		rows := []string{}
		if *specCheckRows != "" {
			rows = strings.Split(*specCheckRows, ",")
			for i := range rows {
				rows[i] = strings.TrimSpace(rows[i])
			}
		}
		p.SpecCheckRows = &rows
	}
	if given["ui-doc"] {
		p.UIDoc = uiDoc
	}
	if given["help-command"] {
		p.HelpCommand = helpCommand
	}
	if given["report-artifact"] {
		if err := registry.ValidateArtifactSlug(*reportArtifact); err != nil {
			return o.usage("projects set: --report-artifact: %v", err)
		}
		p.ReportArtifact = reportArtifact
	}
	if given["ui-pass-rows"] {
		rows := []string{}
		if *uiPassRows != "" {
			rows = strings.Split(*uiPassRows, ",")
			for i := range rows {
				rows[i] = strings.TrimSpace(rows[i])
			}
		}
		p.UIPassRows = &rows
	}
	if given["worktree-pattern"] {
		p.WorktreePattern = worktree
	}
	if given["branch-pattern"] {
		p.BranchPattern = branch
	}
	if given["check"] {
		p.CheckCommand = check
	}
	if given["contract-probe"] {
		p.ContractProbe = contractProbe
	}
	if given["slicer-check"] {
		p.SlicerCheckCommand = slicerCheck
	}
	if given["build"] {
		p.BuildCommand = build
	}
	if given["round-check"] {
		p.RoundCheckCommand = roundCheck
	}
	if given["check-minutes"] {
		p.CheckMinutes = checkMinutes
	}
	if given["cap"] {
		p.Cap = capN
	}
	if given["budget-minutes"] {
		p.BudgetMinutes = budgetMinutes
	}
	if given["budget-tokens"] {
		p.BudgetTokens = budgetTokens
	}
	if given["spec-ahead-buffer"] {
		p.SpecAheadBuffer = specAheadBuffer
	}
	if given["local-trial"] {
		p.LocalTrial = localTrial
	}
	if given["env-line"] {
		lines := []string(slices.Clone(envLines))
		if len(lines) == 1 && lines[0] == "" {
			lines = []string{}
		}
		p.EnvironmentLines = &lines
	}
	if given["ref-bundle"] {
		paths := []string(slices.Clone(refBundle))
		if len(paths) == 1 && paths[0] == "" {
			paths = []string{}
		}
		p.RefBundle = &paths
	}
	if *replaceAllow && len(allows) == 0 {
		return o.usage("projects set: --replace-allow needs --allow")
	}
	if err := setPermissionsAndVendorEnv(&p, permissions, allows, *replaceAllow, vendorEnvs, unsetVendorEnvs); err != nil {
		return o.usage("projects set: %v", err)
	}
	if given["preset"] {
		if _, has := p.Permissions[engine.RoleImplementer]; has {
			flag := "--replace-allow"
			if slices.ContainsFunc(permissions, func(s string) bool { return strings.HasPrefix(s, engine.RoleImplementer+"=") }) {
				flag = "--permission"
			}
			return o.usage("projects set: --preset and %s both set implementer", flag)
		}
		p.Preset = preset
	}
	if p.SetsNothing() {
		return o.usage("projects set needs at least one field flag (--push, --wake-commit, --file-later, --wake-refile, --bell, --mute, --notify, --auto-land, --auto-answer, --auto-answer-routine, --auto-rebuild, --ui-doc, --help-command, --report-artifact, --ui-pass-skills, --reviewer-scripts, --spec-check-rows, --feedback-for, --ui-pass-rows, --worktree-pattern, --branch-pattern, --check, --contract-probe, --slicer-check, --build, --round-check, --check-minutes, --cap, --budget-minutes, --budget-tokens, --spec-ahead-buffer, --local-trial, --env-line, --ref-bundle, --preset, --permission, --allow, --vendor-env, --unset-vendor-env)")
	}
	var result daemon.SetProjectResult
	if code := a.call(ctx, o, daemon.MethodProjectsSet, p, &result); code != ExitOK {
		return code
	}
	if o.json {
		return o.printJSON(struct {
			daemon.SetProjectResult
			DryRun bool `json:"dry_run,omitempty"`
		}{result, *dryRun})
	}
	// Say what the registry holds now: the daemon may clean a value.
	proj := result.Project
	text := func(name, value string) string {
		if value == "" {
			return name + "=unset"
		}
		return fmt.Sprintf("%s=%q", name, value)
	}
	number := func(name string, value int) string {
		if value == 0 {
			return name + "=unset"
		}
		return fmt.Sprintf("%s=%d", name, value)
	}
	var changed []string
	if p.NotifyCommand != nil {
		changed = append(changed, text("notify_command", proj.NotifyCommand))
	}
	if p.Push != nil {
		changed = append(changed, map[bool]string{true: "push=on", false: "push=off"}[proj.Push])
	}
	if p.WakeCommit != nil {
		changed = append(changed, map[bool]string{true: "wake_commit=on", false: "wake_commit=off"}[proj.WakeCommit])
	}
	if p.FileLater != nil {
		changed = append(changed, map[bool]string{true: "file_later=on", false: "file_later=off"}[proj.FileLater])
	}
	if p.WakeRefile != nil {
		changed = append(changed, map[bool]string{true: "wake_refile=on", false: "wake_refile=off"}[proj.WakeRefile])
	}
	if p.Bell != nil {
		changed = append(changed, map[bool]string{true: "bell=on", false: "bell=off"}[proj.BellOn()])
	}
	if p.Muted != nil {
		changed = append(changed, map[bool]string{true: "muted=on", false: "muted=off"}[proj.Muted])
	}
	if p.AutoLand != nil {
		changed = append(changed, map[bool]string{true: "auto_land=on", false: "auto_land=off"}[proj.AutoLandOn()])
	}
	if p.AutoAnswer != nil {
		changed = append(changed, map[bool]string{true: "auto_answer=on", false: "auto_answer=off"}[proj.AutoAnswer])
	}
	if p.AutoAnswerRoutine != nil {
		changed = append(changed, map[bool]string{true: "auto_answer_routine=on", false: "auto_answer_routine=off"}[proj.AutoAnswerRoutine])
	}
	if p.AutoRebuild != nil {
		changed = append(changed, map[bool]string{true: "auto_rebuild=on", false: "auto_rebuild=off"}[proj.AutoRebuild])
	}
	if p.UIDoc != nil {
		changed = append(changed, text("ui_doc", proj.UIDoc))
	}
	if p.HelpCommand != nil {
		changed = append(changed, text("help_command", proj.HelpCommand))
	}
	if p.ReportArtifact != nil {
		changed = append(changed, "report_artifact="+slugOr(proj.ReportArtifact))
	}
	if p.UIPassSkills != nil {
		changed = append(changed, text("ui_pass_skills", strings.Join(proj.UIPassSkills, ",")))
	}
	if p.ReviewerScripts != nil {
		changed = append(changed, text("reviewer_scripts", strings.Join(proj.ReviewerScripts, ",")))
	}
	if p.SpecCheckRows != nil {
		changed = append(changed, text("spec_check_rows", strings.Join(proj.SpecCheckRows, ",")))
	}
	if p.FeedbackFor != nil {
		changed = append(changed, text("feedback_for", strings.Join(proj.FeedbackFor, ",")))
	}
	if p.UIPassRows != nil {
		changed = append(changed, text("ui_pass_rows", strings.Join(proj.UIPassRows, ",")))
	}
	if p.WorktreePattern != nil {
		changed = append(changed, text("worktree_pattern", proj.WorktreePattern))
	}
	if p.BranchPattern != nil {
		changed = append(changed, text("branch_pattern", proj.BranchPattern))
	}
	if p.CheckCommand != nil {
		changed = append(changed, text("check_command", proj.CheckCommand))
	}
	if p.BuildCommand != nil {
		changed = append(changed, text("build_command", proj.BuildCommand))
	}
	if p.RoundCheckCommand != nil {
		changed = append(changed, text("round_check_command", proj.RoundCheckCommand))
	}
	if p.ContractProbe != nil {
		changed = append(changed, text("contract_probe", proj.ContractProbe))
	}
	if p.SlicerCheckCommand != nil {
		changed = append(changed, text("slicer_check_command", proj.SlicerCheckCommand))
	}
	if p.CheckMinutes != nil {
		changed = append(changed, number("check_minutes", proj.CheckMinutes))
	}
	if p.Cap != nil {
		changed = append(changed, number("cap", proj.Cap))
	}
	if p.BudgetMinutes != nil {
		changed = append(changed, number("budget_minutes", proj.Budgets.Minutes))
	}
	if p.BudgetTokens != nil {
		changed = append(changed, number("budget_tokens", proj.Budgets.Tokens))
	}
	if p.SpecAheadBuffer != nil {
		changed = append(changed, number("spec_ahead_buffer", proj.SpecAheadBuffer))
	}
	if p.LocalTrial != nil {
		if proj.LocalTrial == nil {
			changed = append(changed, "local_trial=unset")
		} else {
			changed = append(changed, fmt.Sprintf("local_trial=%s:%d", proj.LocalTrial.Size, proj.LocalTrial.Runs))
		}
	}
	if p.EnvironmentLines != nil {
		if len(proj.EnvironmentLines) == 0 {
			changed = append(changed, "environment_lines=unset")
		} else {
			changed = append(changed, "environment_lines="+count(len(proj.EnvironmentLines), "line"))
		}
	}
	if p.RefBundle != nil {
		if len(proj.RefBundle) == 0 {
			changed = append(changed, "ref_bundle=unset")
		} else {
			changed = append(changed, "ref_bundle="+count(len(proj.RefBundle), "file"))
		}
	}
	if len(p.Permissions) != 0 || p.Preset != nil || len(p.AllowAdd) != 0 {
		touched := map[string]bool{}
		for role := range p.Permissions {
			touched[role] = true
		}
		for role := range p.AllowAdd {
			touched[role] = true
		}
		if p.Preset != nil {
			touched[engine.RoleImplementer] = true
		}
		var roles []string
		for _, role := range slices.Sorted(maps.Keys(touched)) {
			entry, has := proj.Permissions[role]
			switch {
			case len(p.AllowAdd[role]) > 0:
				summary := role + ": " + count(len(result.Added[role]), "pattern") + " added, " + fmt.Sprint(len(result.AlreadyListed[role])) + " already listed"
				if role == engine.RoleImplementer && p.Preset != nil {
					summary += " (preset " + *p.Preset + ")"
				}
				roles = append(roles, summary)
			case !has:
				roles = append(roles, role+":default")
			case entry.Preset != "":
				roles = append(roles, role+":"+entry.Preset)
			case role == engine.RoleImplementer && p.Preset != nil:
				roles = append(roles, role+":"+count(len(entry.Allow), "pattern")+" (preset "+*p.Preset+")")
			default:
				roles = append(roles, role+":"+count(len(entry.Allow), "pattern"))
			}
		}
		changed = append(changed, "permissions="+strings.Join(roles, "; "))
	}
	if len(p.VendorEnv) != 0 {
		// Keys only: a value is never printed.
		var vendors []string
		for _, vendor := range slices.Sorted(maps.Keys(p.VendorEnv)) {
			keys := slices.Sorted(maps.Keys(proj.VendorEnv[vendor]))
			if len(keys) == 0 {
				// A shell name has no parentheses, so the label is no key.
				vendors = append(vendors, vendor+":(no keys)")
			} else {
				vendors = append(vendors, vendor+":"+strings.Join(keys, ","))
			}
		}
		changed = append(changed, "vendor_env="+strings.Join(vendors, "; "))
	}
	verb := "updated"
	if *dryRun {
		verb = "would update"
	}
	fmt.Fprintf(o.stdout, "%s %s: %s\n", verb, proj.Name, strings.Join(changed, ", "))
	return ExitOK
}

// count is "1 line" or "3 lines".
func count(n int, noun string) string {
	if n == 1 {
		return "1 " + noun
	}
	return fmt.Sprintf("%d %ss", n, noun)
}

// stringList is a flag that can be given more than once.
type stringList []string

func (s *stringList) String() string {
	if s == nil {
		return ""
	}
	return strings.Join(*s, ",")
}

func (s *stringList) Set(v string) error {
	*s = append(*s, v)
	return nil
}

// setPermissionsAndVendorEnv turns the --permission, --allow, --vendor-env and
// --unset-vendor-env values into params (S174, *proposed*). Every error is a
// usage error. None quotes a --vendor-env value, even a malformed one.
func setPermissionsAndVendorEnv(p *daemon.SetProjectParams, permissions, allows stringList, replaceAllow bool, vendorEnvs, unsets stringList) error {
	if len(permissions) != 0 || (len(allows) != 0 && replaceAllow) {
		p.Permissions = map[string]*registry.Permission{}
	}
	for _, s := range permissions {
		role, preset, ok := strings.Cut(s, "=")
		if !ok || role == "" {
			return fmt.Errorf("--permission wants ROLE=read-only or ROLE=, got %q", s)
		}
		if _, dup := p.Permissions[role]; dup {
			return fmt.Errorf("--permission names %s twice", role)
		}
		if preset == "" {
			p.Permissions[role] = nil
		} else {
			p.Permissions[role] = &registry.Permission{Preset: preset}
		}
	}
	allowed := map[string][]string{}
	for _, s := range allows {
		role, pattern, ok := strings.Cut(s, "=")
		if !ok || role == "" {
			return fmt.Errorf("--allow wants ROLE=PATTERN, got %q", s)
		}
		if _, has := p.Permissions[role]; has && allowed[role] == nil {
			return fmt.Errorf("--permission and --allow both set %s", role)
		}
		allowed[role] = append(allowed[role], pattern)
	}
	for role, patterns := range allowed {
		// --allow adds (adj 190, cli.allow-adds); --replace-allow gives the
		// role's whole list, as --allow did before S265.
		if !replaceAllow {
			if p.AllowAdd == nil {
				p.AllowAdd = map[string][]string{}
			}
			p.AllowAdd[role] = patterns
			continue
		}
		p.Permissions[role] = &registry.Permission{Allow: patterns}
	}

	if len(vendorEnvs) != 0 || len(unsets) != 0 {
		p.VendorEnv = map[string]map[string]*string{}
	}
	put := func(vendor, key string, value *string) {
		if p.VendorEnv[vendor] == nil {
			p.VendorEnv[vendor] = map[string]*string{}
		}
		p.VendorEnv[vendor][key] = value
	}
	for _, s := range vendorEnvs {
		vendor, rest, ok := strings.Cut(s, ":")
		key, value, ok2 := strings.Cut(rest, "=")
		if !ok || !ok2 || vendor == "" || key == "" || strings.Contains(vendor, "=") {
			return errors.New("--vendor-env wants VENDOR:KEY=VALUE")
		}
		if _, dup := p.VendorEnv[vendor][key]; dup {
			return fmt.Errorf("--vendor-env names %s:%s twice", vendor, key)
		}
		put(vendor, key, &value)
	}
	for _, s := range unsets {
		vendor, key, ok := strings.Cut(s, ":")
		if !ok || vendor == "" || key == "" || strings.ContainsAny(s, "=") {
			return errors.New("--unset-vendor-env wants VENDOR:KEY")
		}
		if v, dup := p.VendorEnv[vendor][key]; dup {
			if v != nil {
				return fmt.Errorf("--vendor-env and --unset-vendor-env both name %s:%s", vendor, key)
			}
			return fmt.Errorf("--unset-vendor-env names %s:%s twice", vendor, key)
		}
		put(vendor, key, nil)
	}
	return nil
}
