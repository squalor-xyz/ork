// SPDX-License-Identifier: GPL-3.0-or-later

package daemon

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/squalor-xyz/ork/internal/slicercli"
)

// AnnotatePlan joins current slicer metadata without storing a second copy.
// The input plan is left untouched, including when the list read failed.
func AnnotatePlan(plan *slicercli.ParallelPlan, items []slicercli.Item) *slicercli.ParallelPlan {
	if items == nil {
		return plan
	}
	byID := map[string]slicercli.Fields{}
	for _, it := range items {
		byID[it.ID] = it.Fields
	}
	annotate := func(in []slicercli.ParallelItem) []slicercli.ParallelItem {
		if in == nil {
			return nil
		}
		out := append([]slicercli.ParallelItem{}, in...)
		for i := range out {
			if f, ok := byID[out[i].ID]; ok {
				out[i].ReleaseTarget = f.Target()
				out[i].PlannedWave = f.Wave
			}
		}
		return out
	}
	out := *plan
	out.Waves = append(plan.Waves[:0:0], plan.Waves...)
	for i := range out.Waves {
		out.Waves[i].Items = annotate(out.Waves[i].Items)
	}
	out.Unplaced = annotate(out.Unplaced)
	return &out
}

// NextWave narrows the engine-safe parallel plan to one owner-planned wave.
// Slicer's list order selects the target (its first unfinished item), and the
// lowest planned wave of that target is the wave: the list orders by readiness
// before release target and wave, so list position is not wave order. A target
// with no numbered wave uses its no-wave group.
func NextWave(items []slicercli.Item, plan *slicercli.ParallelPlan, cap int, target string, wave int) *slicercli.ParallelPlan {
	if target == "" {
		for _, it := range items {
			if it.Fields.Target() != "" {
				target = it.Fields.Target()
				break
			}
		}
	}
	if wave == 0 {
		for _, it := range items {
			if it.Fields.Target() == target && it.Fields.Wave != 0 && (wave == 0 || it.Fields.Wave < wave) {
				wave = it.Fields.Wave
			}
		}
	}
	candidates := map[string]bool{}
	for _, it := range items {
		if it.Fields.Target() == target && it.Fields.Wave == wave {
			candidates[it.ID] = true
		}
	}
	out := *plan
	out.Next = &slicercli.NextWave{ReleaseTarget: target, Wave: wave, Cap: cap}
	out.Waves = nil
	out.Unplaced = nil
	out.Blocked = nil
	placed := map[string]bool{}
	deferred := map[string]slicercli.ParallelItem{}
	selected := false
	for _, set := range plan.Waves {
		var keep []slicercli.ParallelItem
		for _, it := range set.Items {
			if !candidates[it.ID] {
				continue
			}
			if !selected && len(keep) < cap {
				keep = append(keep, it)
				placed[it.ID] = true
				continue
			}
			if !selected {
				it.Reason = fmt.Sprintf("cap %d", cap)
			} else if it.Reason == "" {
				it.Reason = "later parallel set"
			}
			deferred[it.ID] = it
		}
		if len(keep) > 0 {
			set.Items = keep
			out.Waves = append(out.Waves, set)
			selected = true
		}
	}
	for _, it := range plan.Unplaced {
		if candidates[it.ID] {
			deferred[it.ID] = it
		}
	}
	for _, it := range plan.Blocked {
		if candidates[it.ID] {
			deferred[it.ID] = slicercli.ParallelItem{ID: it.ID, Reason: "waiting on " + strings.Join(it.WaitingOn, ", ")}
		}
	}
	for _, it := range plan.Held {
		if candidates[it.ID] {
			deferred[it.ID] = slicercli.ParallelItem{ID: it.ID, Title: it.Title, Reason: strings.Join(it.Flags, ", ")}
		}
	}
	for _, it := range plan.Unspecified {
		if candidates[it.ID] {
			deferred[it.ID] = slicercli.ParallelItem{ID: it.ID, Reason: "missing " + strings.Join(it.Missing, ", ")}
		}
	}
	// A started item stays in the list; plan-parallel reports it as {id,title}.
	for _, raw := range plan.InFlight {
		var row struct {
			ID    string `json:"id"`
			Title string `json:"title"`
		}
		if json.Unmarshal(raw, &row) == nil && candidates[row.ID] {
			deferred[row.ID] = slicercli.ParallelItem{ID: row.ID, Title: row.Title, Reason: "in flight"}
		}
	}
	for _, it := range items {
		if !candidates[it.ID] || placed[it.ID] {
			continue
		}
		row, ok := deferred[it.ID]
		if !ok {
			row = slicercli.ParallelItem{ID: it.ID, Title: it.Title, Reason: "later parallel set"}
		}
		out.Next.Deferred = append(out.Next.Deferred, row)
	}
	return &out
}
