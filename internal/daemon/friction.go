// SPDX-License-Identifier: GPL-3.0-or-later

package daemon

import (
	"context"
	"fmt"
	"os"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/squalor-xyz/ork/internal/engine"
	"github.com/squalor-xyz/ork/internal/runrec"
)

// frictionChanged says whether a record write added, closed or changed a
// friction event: the only writes after which a draft can become due.
func frictionChanged(before, after runrec.Record) bool {
	return !slices.Equal(before.Friction, after.Friction)
}

// askFrictionDrafts asks each due draft of the project's runs as a file-or-drop
// question in adj, once per key (S727; adj 773, adj 774). A draft is due when
// one kind repeats on one UTC date or one event costs 20 minutes or more. adj
// holds a key it has been asked, so a draft that was asked or dropped is not
// asked again. Asks run one at a time: the check and the ask of a key must not
// interleave. A failure is printed; the next friction change tries again.
func (d *Daemon) askFrictionDrafts(project string) {
	d.frictionAsk.Lock()
	defer d.frictionAsk.Unlock()
	res, err := d.statsFriction(FrictionParams{Project: project})
	if err != nil || len(res.Drafts) == 0 {
		return
	}
	f, err := d.loadRegistry()
	if err != nil {
		return
	}
	for _, p := range f.Projects {
		if p.Name != project {
			continue
		}
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
		defer cancel()
		for _, r := range engine.AskFrictionDrafts(ctx, d.runDeps(p), p, res.Drafts) {
			// A key adj already holds, or a target without adj, is not an error
			// to report: the draft has been dealt with or has nowhere to go.
			if r.Err != nil && !strings.Contains(r.Err.Error(), "not asked") {
				fmt.Fprintf(os.Stderr, "friction draft %s: %v\n", r.Key, r.Err)
			}
		}
		return
	}
}

// statsFriction reads the friction events that the stored run records hold
// (S727, *proposed*; adj 772), oldest first, and folds them with the engine's
// functions. ork keeps only the latest finished runs (state.runs-retention), so
// the read covers the runs still on disk. No record or report text is read into
// the reply.
func (d *Daemon) statsFriction(p FrictionParams) (FrictionResult, error) {
	var since time.Time
	if p.Since != "" {
		t, err := time.Parse("2006-01-02", p.Since)
		if err != nil {
			return FrictionResult{}, badParams(fmt.Errorf("since %q is not a YYYY-MM-DD date", p.Since))
		}
		since = t
	}
	stored, err := d.runs.deps.Store.List()
	if err != nil {
		return FrictionResult{}, err
	}
	events := []engine.FrictionEvent{}
	for _, r := range stored {
		rec := r.Snapshot()
		if p.Project != "" && rec.Project != p.Project {
			continue
		}
		for _, f := range rec.Friction {
			if f.At.Before(since) {
				continue
			}
			events = append(events, engine.FrictionEvent{Kind: f.Kind, Run: rec.ID, Item: rec.Item, At: f.At, Seconds: f.Seconds})
		}
	}
	sort.SliceStable(events, func(i, j int) bool { return events[i].At.Before(events[j].At) })
	return FrictionResult{Project: p.Project, Since: p.Since, Events: events, FrictionReport: engine.FoldFriction(events)}, nil
}
