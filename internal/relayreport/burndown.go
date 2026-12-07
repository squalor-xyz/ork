// SPDX-License-Identifier: GPL-3.0-or-later

package relayreport

import (
	"time"

	"github.com/squalor-xyz/ork/internal/slicercli"
)

// burndownDays is how many UTC days, ending with today, get a burndown row.
const burndownDays = 14

// Target is the release of the release row marked target, or "" when r has
// none.
func Target(r Report) string {
	for _, row := range r.Rows {
		if row["kind"] == "release" && row["target"] == true {
			release, _ := row["release"].(string)
			return release
		}
	}
	return ""
}

// AddBurndown adds one burndown row for each of the last burndownDays UTC days:
// the open slices of target at the end of the day and the slices done on it
// (S1504; adj 1034). The open count is counted back from today: open now, plus
// the slices done or retired after the day, less those added after it. Only
// items whose release target is target now count. With no target it adds
// nothing.
func AddBurndown(r *Report, items []slicercli.Item, target string, log []slicercli.LogEntry, now time.Time) {
	if target == "" {
		return
	}
	open := 0
	counted := map[string]bool{}
	for _, item := range items {
		if item.Fields.Target() != target {
			continue
		}
		counted[item.ID] = true
		if item.Status != "done" && item.Status != "retired" {
			open++
		}
	}
	// By day: done entries, and what the day took off the open count.
	done, closed := map[string]int{}, map[string]int{}
	for _, entry := range log {
		at, err := time.Parse(time.RFC3339, entry.When)
		if err != nil || !counted[entry.Item] {
			continue
		}
		day := at.UTC().Format(time.DateOnly)
		switch {
		case entry.Action == "status" && entry.To == "done":
			done[day]++
			closed[day]++
		case entry.Action == "retire", entry.Action == "status" && entry.To == "retired":
			closed[day]++
		case entry.Action == "add":
			closed[day]--
		}
	}
	for i := range burndownDays {
		day := now.UTC().AddDate(0, 0, i+1-burndownDays).Format(time.DateOnly)
		n := open
		for later, count := range closed {
			if later > day {
				n += count
			}
		}
		r.Rows = append(r.Rows, map[string]any{"kind": "burndown", "key": "burndown:" + day, "day": day, "release": target, "open": n, "done": done[day]})
	}
}
