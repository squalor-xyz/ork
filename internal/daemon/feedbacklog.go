// SPDX-License-Identifier: GPL-3.0-or-later

package daemon

import (
	"context"
	"fmt"
	"os"

	"github.com/squalor-xyz/ork/internal/engine"
	"github.com/squalor-xyz/ork/internal/registry"
)

// askSlicerFeedbackLog reads the feedback log of the project that the slug
// slicer names, through `slicer feedback --json`, and asks in its adj about
// each entry that adj does not hold yet (S726, *proposed*; adj 778, 779, 780).
// The decided part's read calls it, so the log is read at most once per read of
// that part. Other projects, and a slicer project without adj, are not read.
// The pass holds feedbackLog from the read to the last ask, so two overlapping
// fetches cannot ask the same entry twice. A failure is printed and the next
// fetch tries again. It never decides a record, and it does not refresh: the
// open part's next read shows the new question.
func (d *Daemon) askSlicerFeedbackLog(ctx context.Context, p registry.Project) {
	if engine.ToolFeedbackSlug(p.Name) != "slicer" || !p.Adj {
		return
	}
	d.feedbackLog.Lock()
	defer d.feedbackLog.Unlock()
	deps := d.runDeps(p)
	entries, err := deps.Slicer.Feedback(ctx, p.Path)
	if err != nil {
		fmt.Fprintf(os.Stderr, "tool feedback log %s: %v\n", p.Name, err)
		return
	}
	results, err := engine.AskFeedbackLog(ctx, deps, p, entries)
	if err != nil {
		fmt.Fprintf(os.Stderr, "tool feedback log %s: %v\n", p.Name, err)
		return
	}
	for _, res := range results {
		if res.Err != nil {
			fmt.Fprintf(os.Stderr, "tool feedback log %s: %v\n", p.Name, res.Err)
		}
	}
}
