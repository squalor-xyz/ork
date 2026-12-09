// SPDX-License-Identifier: GPL-3.0-or-later

package relayreport

import (
	"fmt"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/squalor-xyz/ork/internal/runrec"
	"github.com/squalor-xyz/ork/internal/slicercli"
)

func rowsOf(r Report, kind string) []map[string]any {
	rows := []map[string]any{}
	for _, row := range r.Rows {
		if row["kind"] == kind {
			rows = append(rows, row)
		}
	}
	return rows
}

func runReport(items []slicercli.Item, runs []runrec.Record) Report {
	return Build("p", "", "v1.2", &slicercli.RelayReportStats{}, items, runs, reportClock)
}

func TestReportWithoutTargetHasNoLeftRows(t *testing.T) {
	for _, named := range []bool{false, true} {
		t.Run(fmt.Sprintf("named_done=%t", named), func(t *testing.T) {
			items := []slicercli.Item{reportItem("S2", "open", "")}
			if named {
				items = append(items, reportItem("S1", "done", "v1.2"))
			}
			r := Build("p", "", "", &slicercli.RelayReportStats{}, items, nil, reportClock)
			if got := rowsOf(r, "left"); len(got) != 0 {
				t.Fatalf("left rows without target: %v", got)
			}
		})
	}
}

func TestReportLeftRowsOrderOpenTargetSlicesByState(t *testing.T) {
	items := []slicercli.Item{}
	for i := 5; i >= 0; i-- {
		item := reportItem(fmt.Sprintf("S%d", i), "open", "v1.2")
		item.HasSlice = true
		item.Fields.Size = "M"
		items = append(items, item)
	}
	items[4].Fields.Flags = []string{"needs-owner", "held"}
	items[3].Fields.Flags = []string{"held"}
	items[2].HasSlice = false
	items[1].DependsOn = []string{"S0", "done"}
	items[0].Title = strings.Repeat("界", 81)
	items[5].ShortTitle = "Short"
	items = append(items, reportItem("done", "done", "v1.2"), reportItem("retired", "retired", "v1.2"), reportItem("other", "open", "v1.3"))
	got := rowsOf(runReport(items, []runrec.Record{{Item: "S0", State: "paused"}}), "left")
	want := []map[string]any{}
	for i, state := range []string{"running", "needs owner", "held", "unspecced", "waiting", "ready"} {
		id := fmt.Sprintf("S%d", i)
		title := "Title " + id
		note := ""
		if i == 0 {
			title = "Short"
			note = "paused"
		}
		if i == 4 {
			note = "S0"
		}
		if i == 5 {
			title = strings.Repeat("界", 77) + "..."
		}
		want = append(want, map[string]any{"kind": "left", "key": "left:" + id, "slice": id, "title": title, "size": "M", "state": state, "note": note, "order": i})
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("left rows = %#v, want %#v", got, want)
	}
}

func ended(exit string, min int) runrec.RoleRecord {
	return runrec.RoleRecord{Vendor: "codex", Exit: exit, EndedAt: reportClock.Add(time.Duration(min) * time.Minute)}
}

func TestReportOutageWindowsJoinFailedExits(t *testing.T) {
	for _, tc := range []struct {
		name       string
		roles      []runrec.RoleRecord
		n          int
		cause      string
		start, end int
	}{
		{"pair", []runrec.RoleRecord{ended("error", -60), ended("error", -30)}, 2, "error", -60, -30},
		{"single", []runrec.RoleRecord{ended("error", -60)}, 0, "", 0, 0},
		{"credits", []runrec.RoleRecord{ended("out_of_credits", -60)}, 1, "out_of_credits", -60, -60},
		{"clean", []runrec.RoleRecord{ended("error", -60), ended("ok", -45), ended("error", -30)}, 0, "", 0, 0},
		{"gap91", []runrec.RoleRecord{ended("error", -120), ended("error", -29)}, 0, "", 0, 0},
		{"gap90", []runrec.RoleRecord{ended("error", -120), ended("error", -30)}, 2, "error", -120, -30},
		{"ignored", []runrec.RoleRecord{ended("error", -1500), {Vendor: "codex", Exit: "out_of_credits"}, ended("error", -60), ended("other", -45), ended("error", -30), ended("out_of_credits", 1)}, 2, "error", -60, -30},
		{"majority", []runrec.RoleRecord{ended("lost", -90), ended("lost", -60), ended("error", -30)}, 3, "lost", -90, -30},
		{"tie", []runrec.RoleRecord{ended("lost", -60), ended("error", -30)}, 2, "error", -60, -30},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := rowsOf(runReport(nil, []runrec.Record{{Roles: tc.roles}}), "outage")
			want := []map[string]any{}
			if tc.n > 0 {
				start := reportClock.Add(time.Duration(tc.start) * time.Minute).Format(time.RFC3339)
				want = append(want, map[string]any{"kind": "outage", "key": "outage:codex:" + start, "vendor": "codex", "cause": tc.cause, "exits": tc.n, "start": start, "end": reportClock.Add(time.Duration(tc.end) * time.Minute).Format(time.RFC3339), "minutes": tc.end - tc.start})
			}
			if !reflect.DeepEqual(got, want) {
				t.Fatalf("outage = %#v, want %#v", got, want)
			}
		})
	}
}

func TestReportOutageAxisListsVendors(t *testing.T) {
	roles := []runrec.RoleRecord{ended("other", -30), ended("error", -60)}
	roles[0].Vendor = "claude"
	got := rowsOf(runReport(nil, []runrec.Record{{Roles: roles}}), "outage_axis")
	want := []map[string]any{{"kind": "outage_axis", "key": "outage_axis", "from": reportClock.Add(-24 * time.Hour).Format(time.RFC3339), "to": reportClock.Format(time.RFC3339), "vendors": `["claude","codex"]`}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("axis = %#v, want %#v", got, want)
	}
}

func attempt(vendor, model, exit string, round, start, duration int) runrec.RoleRecord {
	return runrec.RoleRecord{Role: "implementer", Vendor: vendor, Model: model, Exit: exit, Round: round, StartedAt: reportClock.Add(time.Duration(start) * time.Minute), EndedAt: reportClock.Add(time.Duration(start+duration) * time.Minute)}
}

func TestReportFallbackCountsImplementerRounds(t *testing.T) {
	runs := []runrec.Record{{ID: "r1", Roles: []runrec.RoleRecord{
		attempt("codex", "gpt-x", "ok", 1, -120, 10),
		attempt("claude", "opus-y", "ok", 2, -90, 10), attempt("codex", "gpt-x", "error", 2, -100, 5),
		attempt("codex", "gpt-x", "error", 3, -60, 5), attempt("codex", "gpt-x", "ok", 3, -50, 10),
		attempt("codex", "gpt-x", "error", 4, -1500, 5), attempt("claude", "opus-y", "ok", 4, -10, 5),
	}}}
	got := reportRowOf(t, runReport(nil, runs), "fallback")
	want := map[string]any{"kind": "fallback", "key": "fallback", "window": "24h", "rounds": 3, "first_failed": 2, "fell_back": 1, "pct": 33.3, "paths": `[{"path":"codex/gpt-x -\u003e claude/opus-y","n":1}]`}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("fallback = %#v, want %#v", got, want)
	}
}

func TestReportTrialSplitsLocalAndCloud(t *testing.T) {
	review := runrec.RoleRecord{Role: "reviewer", StartedAt: reportClock.Add(-60 * time.Minute)}
	runs := []runrec.Record{
		{ID: "local", CreatedAt: reportClock.Add(-90 * time.Minute), LandedAt: reportClock, Roles: []runrec.RoleRecord{attempt("claude-local", "m", "error", 1, -90, 10), attempt("claude-local", "m", "ok", 2, -75, 20), review}},
		{ID: "stopped", State: runrec.StateStopped, Roles: []runrec.RoleRecord{attempt("claude-local", "m", "lost", 1, -80, 30)}},
		{ID: "cloud", CreatedAt: reportClock.Add(-100 * time.Minute), LandedAt: reportClock, Roles: []runrec.RoleRecord{attempt("codex", "m", "ok", 1, -90, 40), review}},
	}
	got := rowsOf(runReport(nil, runs), "trial")
	want := []map[string]any{
		{"kind": "trial", "key": "trial:local", "side": "local", "runs": 2, "stopped": 1, "attempts": 3, "ok": 1, "ok_pct": reportPercent(1, 3), "median_min": float64(20), "fix_rounds": 1, "landed": 1, "first_review_min": float64(30), "first_review_n": 1},
		{"kind": "trial", "key": "trial:cloud", "side": "cloud", "runs": 1, "stopped": 0, "attempts": 1, "ok": 1, "ok_pct": float64(100), "median_min": float64(40), "fix_rounds": 0, "landed": 1, "first_review_min": float64(40), "first_review_n": 1},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("trial = %#v, want %#v", got, want)
	}
}

func TestReportWithoutRunsKeepsRunRowsEmpty(t *testing.T) {
	r := runReport(nil, nil)
	if len(rowsOf(r, "left")) != 0 || len(rowsOf(r, "outage")) != 0 {
		t.Fatal("unexpected left or outage")
	}
	if got := reportRowOf(t, r, "outage_axis")["vendors"]; got != "[]" {
		t.Fatalf("vendors = %v", got)
	}
	want := map[string]any{"kind": "fallback", "key": "fallback", "window": "24h", "rounds": 0, "first_failed": 0, "fell_back": 0, "pct": float64(0), "paths": "[]"}
	if got := reportRowOf(t, r, "fallback"); !reflect.DeepEqual(got, want) {
		t.Fatalf("empty fallback = %v", got)
	}
	trials := rowsOf(r, "trial")
	if len(trials) != 2 {
		t.Fatalf("trial count = %d", len(trials))
	}
	for i, side := range []string{"local", "cloud"} {
		want := map[string]any{"kind": "trial", "key": "trial:" + side, "side": side, "runs": 0, "stopped": 0, "attempts": 0, "ok": 0, "ok_pct": float64(0), "median_min": float64(0), "fix_rounds": 0, "landed": 0, "first_review_min": float64(0), "first_review_n": 0}
		if !reflect.DeepEqual(trials[i], want) {
			t.Fatalf("empty trial = %v", trials[i])
		}
	}
	for _, row := range r.Rows {
		for k, v := range row {
			switch reflect.TypeOf(v).Kind() {
			case reflect.Map, reflect.Slice:
				t.Fatalf("nested field %s", k)
			}
		}
	}
}
