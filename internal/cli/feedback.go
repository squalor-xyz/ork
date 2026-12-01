// SPDX-License-Identifier: GPL-3.0-or-later

package cli

import (
	"context"
	"flag"
	"fmt"
	"strings"

	"github.com/squalor-xyz/ork/internal/daemon"
	"github.com/squalor-xyz/ork/internal/engine"
	"github.com/squalor-xyz/ork/internal/runrec"
)

// feedbackCommand files one tool feedback entry from outside a run (S723,
// *proposed*; adj 768, 771). The daemon applies the key, the dedupe, the target
// routing and the near-duplicate notes that a role's entry gets. --by names the
// source and has no default.
func (a *App) feedbackCommand(ctx context.Context, o *output, args []string) int {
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
