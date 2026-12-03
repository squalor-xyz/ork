// SPDX-License-Identifier: GPL-3.0-or-later

package relayreport

import (
	"encoding/json"
	"fmt"
	"math"
	"slices"
	"strings"
	"time"

	"github.com/squalor-xyz/ork/internal/runrec"
	"github.com/squalor-xyz/ork/internal/slicercli"
)

func leftRows(items []slicercli.Item, target string, runs []runrec.Record) []map[string]any {
	if target == "" {
		return nil
	}
	statuses := map[string]string{}
	active := map[string]string{}
	for _, item := range items {
		statuses[item.ID] = item.Status
	}
	for _, run := range runs {
		if !runrec.IsFinal(run.State) {
			active[run.Item] = run.State
		}
	}
	rows := []map[string]any{}
	states := []string{"running", "needs owner", "held", "unspecced", "waiting", "ready"}
	for _, item := range items {
		if item.Status == "done" || item.Status == "retired" || item.Fields.Target() != target {
			continue
		}
		order, note := 5, ""
		deps := []string{}
		for _, id := range item.DependsOn {
			if statuses[id] != "done" {
				deps = append(deps, id)
			}
		}
		switch {
		case active[item.ID] != "":
			order, note = 0, active[item.ID]
		case slices.Contains(item.Fields.Flags, "needs-owner"):
			order = 1
		case slices.Contains(item.Fields.Flags, "held"):
			order = 2
		case !item.HasSlice:
			order = 3
		case len(deps) > 0:
			order, note = 4, strings.Join(deps, ", ")
		}
		title := item.ShortTitle
		if title == "" {
			title = item.Title
		}
		runes := []rune(title)
		if len(runes) > 80 {
			title = string(runes[:80])
		}
		rows = append(rows, map[string]any{"kind": "left", "key": "left:" + item.ID, "slice": item.ID, "title": title, "size": item.Fields.Size, "state": states[order], "note": note, "order": order})
	}
	slices.SortFunc(rows, func(a, b map[string]any) int {
		if n := a["order"].(int) - b["order"].(int); n != 0 {
			return n
		}
		return strings.Compare(a["slice"].(string), b["slice"].(string))
	})
	return rows
}

func inReportWindow(at, now time.Time) bool {
	return !at.IsZero() && !at.Before(now.Add(-24*time.Hour)) && !at.After(now)
}
func reportTime(at time.Time) string { return at.UTC().Format(time.RFC3339) }
func failedExit(exit string) bool {
	return exit == "error" || exit == "lost" || exit == "out_of_credits"
}

// Lists contain only strings or fallbackPath values, so JSON encoding cannot fail.
func rowJSON(v any) string { b, _ := json.Marshal(v); return string(b) }

func outageRows(runs []runrec.Record, now time.Time) []map[string]any {
	vendors := map[string][]runrec.RoleRecord{}
	for _, run := range runs {
		for _, role := range run.Roles {
			if inReportWindow(role.EndedAt, now) {
				vendors[role.Vendor] = append(vendors[role.Vendor], role)
			}
		}
	}
	names := []string{}
	for name := range vendors {
		names = append(names, name)
	}
	slices.Sort(names)
	rows := []map[string]any{}
	for _, vendor := range names {
		roles := vendors[vendor]
		slices.SortStableFunc(roles, func(a, b runrec.RoleRecord) int { return a.EndedAt.Compare(b.EndedAt) })
		window := []runrec.RoleRecord{}
		flush := func() {
			counts := map[string]int{}
			for _, role := range window {
				counts[role.Exit]++
			}
			if len(window) >= 2 || counts["out_of_credits"] > 0 {
				cause := ""
				for exit, n := range counts {
					if n > counts[cause] || n == counts[cause] && exit < cause {
						cause = exit
					}
				}
				start, end := window[0].EndedAt, window[len(window)-1].EndedAt
				rows = append(rows, map[string]any{"kind": "outage", "key": "outage:" + vendor + ":" + reportTime(start), "vendor": vendor, "cause": cause, "exits": len(window), "start": reportTime(start), "end": reportTime(end), "minutes": int(end.Sub(start).Minutes())})
			}
			window = nil
		}
		for _, role := range roles {
			if role.Exit == "ok" {
				flush()
				continue
			}
			if !failedExit(role.Exit) {
				continue
			}
			if len(window) > 0 && role.EndedAt.Sub(window[len(window)-1].EndedAt) > 90*time.Minute {
				flush()
			}
			window = append(window, role)
		}
		flush()
	}
	return append(rows, map[string]any{"kind": "outage_axis", "key": "outage_axis", "from": reportTime(now.Add(-24 * time.Hour)), "to": reportTime(now), "vendors": rowJSON(names)})
}

type fallbackPath struct {
	Path string `json:"path"`
	N    int    `json:"n"`
}

func fallbackRow(runs []runrec.Record, now time.Time) map[string]any {
	type group struct {
		id    string
		round int
	}
	groups := map[group][]runrec.RoleRecord{}
	for _, run := range runs {
		for _, role := range run.Roles {
			if role.Role == "implementer" {
				key := group{run.ID, role.Round}
				groups[key] = append(groups[key], role)
			}
		}
	}
	rounds, failed, fallback := 0, 0, 0
	paths := map[string]int{}
	for _, roles := range groups {
		slices.SortStableFunc(roles, func(a, b runrec.RoleRecord) int { return a.StartedAt.Compare(b.StartedAt) })
		first := roles[0]
		if !inReportWindow(first.StartedAt, now) {
			continue
		}
		rounds++
		if !failedExit(first.Exit) {
			continue
		}
		failed++
		for _, role := range roles[1:] {
			if role.Vendor != first.Vendor || role.Model != first.Model {
				fallback++
				paths[fmt.Sprintf("%s/%s -> %s/%s", first.Vendor, first.Model, role.Vendor, role.Model)]++
				break
			}
		}
	}
	list := []fallbackPath{}
	for path, n := range paths {
		list = append(list, fallbackPath{path, n})
	}
	slices.SortFunc(list, func(a, b fallbackPath) int {
		if a.N != b.N {
			return b.N - a.N
		}
		return strings.Compare(a.Path, b.Path)
	})
	return map[string]any{"kind": "fallback", "key": "fallback", "window": "24h", "rounds": rounds, "first_failed": failed, "fell_back": fallback, "pct": math.Round(reportPercent(fallback, rounds)*10) / 10, "paths": rowJSON(list)}
}

func medianMinutes(values []float64) float64 {
	if len(values) == 0 {
		return 0
	}
	slices.Sort(values)
	n := len(values)
	if n%2 == 1 {
		return values[n/2]
	}
	return (values[n/2-1] + values[n/2]) / 2
}

func trialRows(runs []runrec.Record) []map[string]any {
	type totals struct {
		runs, stopped, attempts, ok, fix, landed int
		durations, reviews                       []float64
	}
	sides := [2]totals{}
	sideOf := func(vendor string) int {
		if vendor == "claude-local" {
			return 0
		}
		return 1
	}
	for _, run := range runs {
		side, hasImpl := 1, false
		var review time.Time
		var lastOK *runrec.RoleRecord
		for _, role := range run.Roles {
			if role.Role == "reviewer" && !role.StartedAt.IsZero() && (review.IsZero() || role.StartedAt.Before(review)) {
				review = role.StartedAt
			}
			if role.Role != "implementer" {
				continue
			}
			hasImpl = true
			if sideOf(role.Vendor) == 0 {
				side = 0
			}
			t := &sides[sideOf(role.Vendor)]
			t.attempts++
			if !role.EndedAt.IsZero() {
				t.durations = append(t.durations, role.EndedAt.Sub(role.StartedAt).Minutes())
			}
			if role.Exit == "ok" {
				t.ok++
				if role.Round > 1 {
					t.fix++
				}
				if lastOK == nil || role.StartedAt.After(lastOK.StartedAt) {
					copy := role
					lastOK = &copy
				}
			}
		}
		if !hasImpl {
			continue
		}
		t := &sides[side]
		t.runs++
		if run.State == runrec.StateStopped {
			t.stopped++
		}
		if !review.IsZero() {
			t.reviews = append(t.reviews, review.Sub(run.CreatedAt).Minutes())
		}
		if !run.LandedAt.IsZero() && lastOK != nil {
			sides[sideOf(lastOK.Vendor)].landed++
		}
	}
	rows := []map[string]any{}
	for i, side := range []string{"local", "cloud"} {
		t := sides[i]
		rows = append(rows, map[string]any{"kind": "trial", "key": "trial:" + side, "side": side, "runs": t.runs, "stopped": t.stopped, "attempts": t.attempts, "ok": t.ok, "ok_pct": reportPercent(t.ok, t.attempts), "median_min": medianMinutes(t.durations), "fix_rounds": t.fix, "landed": t.landed, "first_review_min": medianMinutes(t.reviews), "first_review_n": len(t.reviews)})
	}
	return rows
}
