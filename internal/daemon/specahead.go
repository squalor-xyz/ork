// SPDX-License-Identifier: GPL-3.0-or-later

package daemon

import (
	"context"
	"fmt"
	"os"
	"strings"
	"sync"

	"github.com/squalor-xyz/ork/internal/adjcli"
	"github.com/squalor-xyz/ork/internal/engine"
	"github.com/squalor-xyz/ork/internal/ipc"
	"github.com/squalor-xyz/ork/internal/registry"
	"github.com/squalor-xyz/ork/internal/runrec"
	"github.com/squalor-xyz/ork/internal/slicercli"
)

// SpecAheadNote is the slicer note on each slice that spec-ahead applied a
// draft to (S863, adj 857, adj 1021): the review list. The owner reads it in
// slicer show ID and in the notes field of slicer list --json (--all adds done
// slices); slicer find does not search notes. *Proposed:* the text.
const SpecAheadNote = "spec-ahead (S863, adj 857): ork drafted and applied this spec; not reviewed by the owner"

// SpecAheadPick counts the ready slices of a plan-parallel plan and picks the
// slices to draft (S863, adj 972). *Proposed (S1457):* a ready slice is one the
// plan places in a wave, counted once per id; an unplaced slice (for example one
// with no Files) is not, because no wave can start it. The picks are the first
// batch items in list order that are open, have a slice file and no claim, and
// that the plan lists as unspecified and neither held nor blocked.
func SpecAheadPick(plan *slicercli.ParallelPlan, items []slicercli.Item, batch int) (ready int, pick []string) {
	seen := map[string]bool{}
	count := func(id string) {
		if !seen[id] {
			seen[id] = true
			ready++
		}
	}
	for _, wave := range plan.Waves {
		for _, item := range wave.Items {
			count(item.ID)
		}
	}
	unspecified, skip := map[string]bool{}, map[string]bool{}
	for _, item := range plan.Unspecified {
		unspecified[item.ID] = true
	}
	for _, item := range plan.Held {
		skip[item.ID] = true
	}
	for _, item := range plan.Blocked {
		skip[item.ID] = true
	}
	for _, item := range items {
		if len(pick) == batch {
			break
		}
		if item.Status == "open" && item.HasSlice && item.Claim == nil && unspecified[item.ID] && !skip[item.ID] {
			pick = append(pick, item.ID)
		}
	}
	return ready, pick
}

// specAheadKey is the adj key of the question a draft files for an item.
func specAheadKey(item string) string {
	return "autopilot." + strings.ToLower(item) + "-draft"
}

// specAhead is the spec-ahead step of an autopilot pass (S1619, *proposed*; adj
// 1083, adj 857, adj 972). When the project has fewer than buffer ready slices,
// it drafts, applies and spec-checks the next batch unspecced slices as ork wave
// spec-ahead does. It applies every section of a draft that has no problem and
// is not unchanged, writes SpecAheadNote on a slice it applied a section to, and
// runs the spec check for it. A draft with an Owner needed question is not
// applied: when the project has adj and file_answers is on, the question is
// filed in adj under autopilot.ID-draft (no options, no needs-owner flag) and the
// slice is skipped; a slice whose question has any record in adj, open, decided
// or closed, is skipped without a new draft, so a pass does not spend the role
// again, until the owner runs ork spec draft ID --answer (adj 1108). A daemon
// error stops the step and is returned with what was done before it. A draft or
// check holds one global_cap slot while it runs; when the cap is full the step
// stops without an error and the tick is skipped (S1780).
func (d *Daemon) specAhead(ctx context.Context, proj registry.Project, buffer, batch int) (drafted []string, skipped []AutoSkip, err error) {
	deps := d.runDeps(proj)
	plan, err := deps.Slicer.PlanParallel(ctx, proj.Path)
	if err != nil {
		return nil, nil, err
	}
	items, err := deps.Slicer.List(ctx, proj.Path)
	if err != nil {
		return nil, nil, err
	}
	ready, pick := SpecAheadPick(plan, items, batch)
	if ready >= buffer || len(pick) == 0 {
		return nil, nil, nil
	}
	f, err := d.loadRegistry()
	if err != nil {
		return nil, nil, err
	}
	filing := proj.Adj && f.FileAnswersOn()
	w := runrec.Writer{Now: deps.Now, Sleep: deps.Sleep, Backoff: deps.Backoff}
	for _, id := range pick {
		key := specAheadKey(id)
		if filing {
			state, n, err := deps.Adj.Check(ctx, w, proj.Path, key)
			if err != nil {
				return drafted, skipped, err
			}
			if state != "not found" {
				skipped = append(skipped, AutoSkip{Item: id, Reason: fmt.Sprintf("draft question %s; adj %d", state, n)})
				continue
			}
		}
		draft, err := d.specDraft(ctx, SpecDraftParams{Project: proj.Name, Item: id, SpecAhead: true})
		if capFull(err) {
			return drafted, skipped, nil
		}
		if err != nil {
			return drafted, skipped, err
		}
		if strings.TrimSpace(draft.OwnerNeeded) != "" {
			skipped = append(skipped, specAheadAsk(ctx, deps, proj, id, draft.OwnerNeeded, f))
			continue
		}
		var sections []string
		for _, s := range draft.Sections {
			if !s.Unchanged && len(s.Problems) == 0 {
				sections = append(sections, s.Name)
			}
		}
		if len(sections) > 0 {
			applied, err := d.specDraftApply(ctx, SpecDraftApplyParams{Project: proj.Name, Item: id, Sections: sections})
			if err != nil {
				return drafted, skipped, err
			}
			if len(applied.Applied) > 0 {
				drafted = append(drafted, id)
				// A section is written, even when the check fails after it.
				if err := deps.Slicer.Note(ctx, runrec.Writer{}, proj.Path, id, SpecAheadNote); err != nil {
					fmt.Fprintf(os.Stderr, "autopilot: spec-ahead note on %s failed: %v\n", id, err)
				}
			}
		}
		if _, err := d.specCheck(ctx, SpecCheckParams{Project: proj.Name, Items: []string{id}, SpecAhead: true}); err != nil {
			if capFull(err) {
				return drafted, skipped, nil
			}
			return drafted, skipped, err
		}
	}
	return drafted, skipped, nil
}

// takeSpecAheadSlot holds one global slot for a spec-ahead draft or check
// (S1780). It fails with CodeCapFull when the global cap is full. The caller
// calls release once, when the call ends.
func (d *Daemon) takeSpecAheadSlot() (release func(), err error) {
	f, err := d.loadRegistry()
	if err != nil {
		return nil, err
	}
	global := f.GlobalCap
	if global == 0 {
		global = defaultGlobalCap
	}
	d.runs.mu.Lock()
	defer d.runs.mu.Unlock()
	if total, _ := d.frontierSlotsLocked(""); total >= global {
		return nil, &ipc.Error{Code: CodeCapFull, Message: fmt.Sprintf("spec-ahead: global cap %d is full", global)}
	}
	d.runs.specAheadSlots++
	var once sync.Once
	return func() {
		once.Do(func() {
			d.runs.mu.Lock()
			d.runs.specAheadSlots--
			// The freed slot starts a queued run or a waiting resume, as the end
			// of a run's job does.
			if !d.runs.closed && len(d.runs.runs) > 0 {
				if f, err := d.loadRunRegistryLocked(); err == nil {
					d.startQueuedLocked(f)
				}
			}
			d.runs.mu.Unlock()
		})
	}, nil
}

// capFull reports whether err is a spec-ahead call that found the cap full.
func capFull(err error) bool {
	e := ipc.ErrorOf(err)
	return e != nil && e.Code == CodeCapFull
}

// specAheadAsk files the Owner needed text of a draft as one adj question and
// returns the skip that says so (S1619, *proposed*; adj 1083). With no adj, or
// with file_answers off, nothing is filed and the skip says why.
func specAheadAsk(ctx context.Context, deps engine.Deps, proj registry.Project, id, text string, f *registry.File) AutoSkip {
	switch {
	case !proj.Adj:
		return AutoSkip{Item: id, Reason: "draft question; project has no adj"}
	case !f.FileAnswersOn():
		return AutoSkip{Item: id, Reason: "draft question; file_answers is off"}
	}
	n, err := engine.AskRecord(ctx, deps, engine.AskRecordConfig{Project: proj, Spec: adjcli.AskSpec{
		Title:   "Spec draft of " + id + " needs an owner answer",
		Key:     specAheadKey(id),
		Context: text,
		Refs:    []string{id},
		By:      "ork autopilot",
	}})
	if err != nil {
		return AutoSkip{Item: id, Reason: "adj ask failed: " + firstLine(err.Error())}
	}
	return AutoSkip{Item: id, Reason: fmt.Sprintf("draft question; adj %d", n)}
}
