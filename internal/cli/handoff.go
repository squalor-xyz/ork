// SPDX-License-Identifier: GPL-3.0-or-later

package cli

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"

	"github.com/squalor-xyz/ork/internal/daemon"
	"github.com/squalor-xyz/ork/internal/handoff"
)

// handoff is `ork handoff save [--prompt FILE] [--scratch DIR]` and `ork handoff
// resume` (S1585, *proposed*; adj 1061). save asks the daemon to write the
// session handoff snapshot. resume reads the saved file, so it needs no daemon.
func (a *App) handoff(ctx context.Context, o *output, args []string) int {
	if len(args) == 0 {
		return o.usage("handoff needs save or resume")
	}
	sub, rest := args[0], args[1:]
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
