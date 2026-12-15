// SPDX-License-Identifier: GPL-3.0-or-later

package cli

import (
	"context"
	"flag"
	"fmt"
	"slices"
	"strings"

	"github.com/squalor-xyz/ork/internal/daemon"
	"github.com/squalor-xyz/ork/internal/engine"
	"github.com/squalor-xyz/ork/internal/runrec"
)

// feedbackCommand files one tool feedback entry from outside a run (S723,
// *proposed*; adj 768, 771). The daemon applies the key, the dedupe, the target
// routing and the near-duplicate notes that a role's entry gets. --by names the
// source and has no default. The word consolidate, before any other argument
// but --json, runs feedbackConsolidate instead (S1823).
func (a *App) feedbackCommand(ctx context.Context, o *output, args []string) int {
	if rest, ok := consolidateArgs(args); ok {
		return a.feedbackConsolidate(ctx, o, rest)
	}
	fs := flag.NewFlagSet("feedback", flag.ContinueOnError)
	p := daemon.FeedbackFileParams{}
	fs.BoolVar(&o.json, "json", o.json, "print JSON")
	fs.StringVar(&p.Tool, "tool", "", "the tool the feedback is about")
	fs.StringVar(&p.Kind, "kind", "", "friction, feature or deterministic-check")
	fs.StringVar(&p.Proposal, "proposal", "", "what to change, one line")
	fs.StringVar(&p.Evidence, "evidence", "", "what was seen")
	fs.StringVar(&p.By, "by", "", "who reports it")
	fs.StringVar(&p.Item, "item", "", "the item it came up on")
	fs.StringVar(&p.Run, "run", "", "an ork run id, named in the filed text")
	pos, err := parse(fs, args)
	if err != nil {
		return o.usage("feedback: %v", err)
	}
	if len(pos) != 1 {
		return o.usage("feedback: takes PROJECT")
	}
	p.Project = pos[0]
	if strings.TrimSpace(p.By) == "" {
		return o.usage("feedback: --by NAME is required")
	}
	if err := engine.ValidateToolFeedback(runrec.ToolFeedback{Role: p.By, Tool: p.Tool, Kind: p.Kind, Proposal: p.Proposal, Evidence: p.Evidence}); err != nil {
		return o.usage("feedback: %v", err)
	}
	var out daemon.FeedbackFileResult
	if code := a.call(ctx, o, daemon.MethodFeedbackFile, p, &out); code != 0 {
		return code
	}
	if o.json {
		return o.printJSON(out)
	}
	switch {
	case out.Asked != 0:
		fmt.Fprintf(o.stdout, "asked adj #%d in %s\n", out.Asked, out.Project)
	case out.Existing:
		fmt.Fprintf(o.stdout, "%s in %s is already filed\n", out.Filed, out.Project)
	default:
		fmt.Fprintf(o.stdout, "filed %s in %s\n", out.Filed, out.Project)
	}
	if len(out.Near) > 0 {
		fmt.Fprintf(o.stdout, "possible duplicate of %s\n", strings.Join(out.Near, ", "))
	}
	if len(out.Covered) > 0 {
		fmt.Fprintf(o.stdout, "possibly covered by done %s\n", strings.Join(out.Covered, ", "))
	}
	return ExitOK
}

// consolidateArgs says whether a feedback command is `consolidate` (S1823): its
// first argument other than --json. It returns the arguments without it.
func consolidateArgs(args []string) ([]string, bool) {
	for i, arg := range args {
		if arg == "--json" {
			continue
		}
		if arg != "consolidate" {
			return nil, false
		}
		return slices.Concat(args[:i], args[i+1:]), true
	}
	return nil, false
}

// feedbackConsolidate lists the groups of likely duplicate open tool feedback
// slices of PROJECT (S1823, *proposed*; adj 1226). With --apply KEEPER it
// confirms that group: its duplicates are retired into KEEPER. Without --apply
// it changes nothing.
func (a *App) feedbackConsolidate(ctx context.Context, o *output, args []string) int {
	fs := flag.NewFlagSet("feedback consolidate", flag.ContinueOnError)
	p := daemon.FeedbackConsolidateParams{}
	fs.BoolVar(&o.json, "json", o.json, "print JSON")
	fs.StringVar(&p.Apply, "apply", "", "confirm the group of KEEPER: retire its duplicates into it")
	pos, err := parse(fs, args)
	if err != nil {
		return o.usage("feedback consolidate: %v", err)
	}
	if len(pos) != 1 {
		return o.usage("feedback consolidate: takes PROJECT")
	}
	p.Project = pos[0]
	var out daemon.FeedbackConsolidateResult
	if code := a.call(ctx, o, daemon.MethodFeedbackConsolidate, p, &out); code != 0 {
		return code
	}
	if o.json {
		return o.printJSON(out)
	}
	if out.Applied {
		for _, g := range out.Groups {
			fmt.Fprintf(o.stdout, "retired %s into %s in %s\n", sliceIDs(g.Duplicates), g.Keeper.ID, p.Project)
		}
		return ExitOK
	}
	if len(out.Groups) == 0 {
		fmt.Fprintf(o.stdout, "no likely duplicates in %s\n", p.Project)
		return ExitOK
	}
	for _, g := range out.Groups {
		fmt.Fprintf(o.stdout, "keep %s: %s\n", g.Keeper.ID, g.Keeper.Title)
		for _, dup := range g.Duplicates {
			fmt.Fprintf(o.stdout, "  retire %s: %s\n", dup.ID, dup.Title)
		}
		fmt.Fprintf(o.stdout, "confirm with: ork feedback consolidate %s --apply %s\n", p.Project, g.Keeper.ID)
	}
	return ExitOK
}

// sliceIDs joins the IDs of the slices with ", ".
func sliceIDs(items []daemon.FeedbackSlice) string {
	ids := make([]string, len(items))
	for i, item := range items {
		ids[i] = item.ID
	}
	return strings.Join(ids, ", ")
}
