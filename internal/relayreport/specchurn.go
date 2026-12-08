// SPDX-License-Identifier: GPL-3.0-or-later

package relayreport

import (
	"cmp"
	"maps"
	"slices"
	"time"

	"github.com/squalor-xyz/ork/internal/slicercli"
)

// specDays is how many UTC days, ending with today, count spec checks.
const specDays = 14

// Titles is the title of each item by its id.
func Titles(items []slicercli.Item) map[string]string {
	titles := map[string]string{}
	for _, item := range items {
		titles[item.ID] = item.Title
	}
	return titles
}

// AddSpecChurn adds the spec check rows from slicer's relay-run ledger (S1506;
// adj 1034). A spec check is one slice named by a run whose steps are all
// spec-check (adj 1049). It is a first check when no earlier such run of the
// whole ledger names the slice, else a re-check. Over the last specDays UTC
// days it adds a spec_day row for each day with a check, where failed counts
// the ended runs whose outcome is not pass (a run with no outcome is still
// running, and slicer sets the outcome when the run ends), and then a
// spec_slice row for each slice checked twice or more, the most checked first.
// A run with no readable begin time has no place in the order and is left out.
func AddSpecChurn(r *Report, runs []slicercli.RelayRun, titles map[string]string, now time.Time) {
	type check struct {
		at  time.Time
		run slicercli.RelayRun
	}
	var checks []check
	for _, run := range runs {
		if len(run.Steps) == 0 || slices.ContainsFunc(run.Steps, func(s slicercli.Step) bool { return s.Role != "spec-check" }) {
			continue
		}
		if at, err := time.Parse(time.RFC3339, run.BeganAt); err == nil {
			checks = append(checks, check{at.UTC(), run})
		}
	}
	slices.SortStableFunc(checks, func(a, b check) int { return a.at.Compare(b.at) })
	today := now.UTC().Format(time.DateOnly)
	oldest := now.UTC().AddDate(0, 0, 1-specDays).Format(time.DateOnly)
	type count struct{ first, recheck, failed int }
	days := map[string]count{}
	seen := map[string]bool{}
	bySlice := map[string]int{}
	for _, c := range checks {
		day := c.at.Format(time.DateOnly)
		counted := day >= oldest && day <= today
		d := days[day]
		for _, id := range c.run.Items {
			if counted {
				if seen[id] {
					d.recheck++
				} else {
					d.first++
				}
				bySlice[id]++
			}
			seen[id] = true
		}
		if counted {
			if c.run.Outcome != "" && c.run.Outcome != "pass" {
				d.failed++
			}
			days[day] = d
		}
	}
	for _, day := range slices.Sorted(maps.Keys(days)) {
		d := days[day]
		r.Rows = append(r.Rows, map[string]any{"kind": "spec_day", "key": "spec_day:" + day, "day": day, "first": d.first, "recheck": d.recheck, "failed": d.failed})
	}
	ids := slices.SortedFunc(maps.Keys(bySlice), func(a, b string) int {
		// compareReportRelease orders digit groups as numbers: S2 before S10.
		return cmp.Or(bySlice[b]-bySlice[a], compareReportRelease(a, b))
	})
	for _, id := range ids {
		if bySlice[id] < 2 {
			continue
		}
		r.Rows = append(r.Rows, map[string]any{"kind": "spec_slice", "key": "spec_slice:" + id, "slice": id, "title": titles[id], "checks": bySlice[id]})
	}
}
