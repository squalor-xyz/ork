// SPDX-License-Identifier: GPL-3.0-or-later

package cli

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/squalor-xyz/ork/internal/daemon"
	"github.com/squalor-xyz/ork/internal/handoff"
	"github.com/squalor-xyz/ork/internal/registry"
)

// handoff is `ork handoff save [--prompt FILE] [--scratch DIR]` and `ork handoff
// resume` (S1585, *proposed*; adj 1061). save asks the daemon to write the
// session handoff snapshot. resume reads the saved file, so it needs no daemon.
func (a *App) handoff(ctx context.Context, o *output, args []string) int {
	if len(args) == 0 {
		return o.usage("handoff needs save, resume or note")
	}
	sub, rest := args[0], args[1:]
	if sub == "note" {
		return a.handoffNote(ctx, o, rest)
	}
	flags := flag.NewFlagSet("handoff "+sub, flag.ContinueOnError)
	flags.BoolVar(&o.json, "json", o.json, "print JSON")
	var prompt, scratch *string
	switch sub {
	case "save":
		prompt = flags.String("prompt", "", "file whose text is stored as the tick prompt")
		scratch = flags.String("scratch", "", "directory that gets the markdown copy")
	case "resume":
	default:
		return o.usage("unknown handoff command %q", sub)
	}
	pos, err := parse(flags, rest)
	if err != nil {
		return o.usage("handoff %s: %v", sub, err)
	}
	if len(pos) > 0 {
		return o.usage("handoff %s takes no arguments, got %q", sub, pos[0])
	}
	if sub == "resume" {
		return resumeHandoff(o)
	}

	p := daemon.HandoffSaveParams{By: "tick"}
	if *prompt != "" {
		data, err := os.ReadFile(*prompt)
		if err != nil {
			return o.failErr(err)
		}
		text := string(data)
		p.Prompt = &text
	}
	if *scratch != "" {
		// The daemon does not share the caller's working directory.
		dir, err := filepath.Abs(*scratch)
		if err != nil {
			return o.failErr(err)
		}
		p.Scratch = filepath.Join(dir, handoff.ScratchName)
	}
	var res daemon.HandoffSaveResult
	if code := a.call(ctx, o, daemon.MethodHandoffSave, p, &res); code != ExitOK {
		return code
	}
	if o.json {
		return o.printJSON(res)
	}
	for _, path := range []string{res.JSON, res.Markdown, res.Scratch} {
		if path != "" {
			fmt.Fprintln(o.stdout, path)
		}
	}
	return ExitOK
}

// handoffNote is `ork handoff note add [--project NAME] TEXT...`, `list
// [--project NAME]` and `done ID...` (S1620, *proposed*; adj 1080). The notes
// live in the daemon's state directory, so each one is a handoff.note call.
func (a *App) handoffNote(ctx context.Context, o *output, args []string) int {
	if len(args) == 0 {
		return o.usage("handoff note needs add, list or done")
	}
	sub, rest := args[0], args[1:]
	flags := flag.NewFlagSet("handoff note "+sub, flag.ContinueOnError)
	flags.BoolVar(&o.json, "json", o.json, "print JSON")
	var project *string
	switch sub {
	case "add", "list":
		project = flags.String("project", "", "project the note belongs to (default: the project at the working directory)")
	case "done":
	default:
		return o.usage("unknown handoff note command %q", sub)
	}
	pos, err := parse(flags, rest)
	if err != nil {
		return o.usage("handoff note %s: %v", sub, err)
	}

	p := daemon.HandoffNoteParams{Op: sub}
	switch sub {
	case "add":
		if len(pos) == 0 {
			return o.usage("handoff note add needs the text of the note")
		}
		p.Text = strings.Join(pos, " ")
	case "list":
		if len(pos) > 0 {
			return o.usage("handoff note list takes no arguments, got %q", pos[0])
		}
	case "done":
		if len(pos) == 0 {
			return o.usage("handoff note done needs at least one note id")
		}
		for _, s := range pos {
			id, err := strconv.Atoi(s)
			if err != nil || id < 1 {
				return o.usage("handoff note done: %q is not a note id", s)
			}
			if slices.Contains(p.IDs, id) {
				return o.usage("handoff note done: note %d is named twice", id)
			}
			p.IDs = append(p.IDs, id)
		}
	}
	if project != nil {
		name, code, ok := a.noteProject(o, *project, sub == "add")
		if !ok {
			return code
		}
		p.Project = name
	}

	var res daemon.HandoffNoteResult
	if code := a.call(ctx, o, daemon.MethodHandoffNote, p, &res); code != ExitOK {
		return code
	}
	if o.json {
		return o.printJSON(res)
	}
	switch sub {
	case "add":
		if len(res.Notes) > 0 {
			fmt.Fprintf(o.stdout, "note %d added to %s\n", res.Notes[0].ID, res.Notes[0].Project)
		}
	case "list":
		if len(res.Notes) == 0 {
			fmt.Fprintln(o.stdout, "no open notes")
		}
		for _, n := range res.Notes {
			fmt.Fprintf(o.stdout, "#%d %s %s: %s\n", n.ID, n.AddedAt.In(time.Local).Format("2006-01-02 15:04 MST"), n.Project, strings.Join(strings.Fields(n.Text), " "))
		}
	case "done":
		ids := make([]string, len(p.IDs))
		for i, id := range p.IDs {
			ids[i] = strconv.Itoa(id)
		}
		fmt.Fprintf(o.stdout, "done: %s\n", strings.Join(ids, ", "))
	}
	return ExitOK
}

// noteProject is the project a note command is about: the named one, else the
// registered project at the working directory. With neither, add fails and list
// asks for every project (the name comes back empty).
func (a *App) noteProject(o *output, name string, need bool) (string, int, bool) {
	if name != "" {
		return name, ExitOK, true
	}
	getwd := a.Getwd
	if getwd == nil {
		getwd = os.Getwd
	}
	root, err := getwd()
	if err != nil {
		return "", o.failErr(err), false
	}
	path, err := registry.DefaultPath()
	if err != nil {
		return "", o.fail(ExitFailure, "registry", err.Error()), false
	}
	file, err := registry.Load(path)
	if err != nil {
		return "", o.fail(ExitFailure, "registry", err.Error()), false
	}
	for _, p := range file.Projects {
		if p.Path == root {
			return p.Name, ExitOK, true
		}
	}
	if need {
		return "", o.fail(ExitFailure, daemon.CodeNotFound, fmt.Sprintf("no registered project at %s; name one with --project", root)), false
	}
	return "", ExitOK, true
}

// resumeHandoff prints the saved markdown, or with --json the saved JSON.
func resumeHandoff(o *output) int {
	paths, err := daemon.DefaultPaths()
	if err != nil {
		return o.failErr(err)
	}
	name := handoff.MarkdownName
	if o.json {
		name = handoff.JSONName
	}
	data, err := os.ReadFile(filepath.Join(paths.Dir, handoff.DirName, name))
	if errors.Is(err, os.ErrNotExist) {
		return o.fail(ExitFailure, daemon.CodeNotFound, "no handoff saved yet; run ork handoff save")
	}
	if err != nil {
		return o.failErr(err)
	}
	if _, err := o.stdout.Write(data); err != nil {
		return o.failErr(err)
	}
	return ExitOK
}
