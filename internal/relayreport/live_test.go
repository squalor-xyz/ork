// SPDX-License-Identifier: GPL-3.0-or-later

package relayreport

import (
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/squalor-xyz/ork/internal/adjcli"
	"github.com/squalor-xyz/ork/internal/runrec"
	"github.com/squalor-xyz/ork/internal/slicercli"
	"github.com/squalor-xyz/ork/internal/source"
)

func liveReport() Report {
	return Build("p", "", "", &slicercli.RelayReportStats{}, nil, nil, reportClock)
}

func liveRowsOf(r Report, kind string) []map[string]any {
	var rows []map[string]any
	for _, row := range r.Rows {
		if row["kind"] == kind {
			rows = append(rows, row)
		}
	}
	return rows
}

func ago(min int) time.Time { return reportClock.Add(-time.Duration(min) * time.Minute) }

func TestCutRunesMarksTheCut(t *testing.T) {
	for _, tc := range []struct {
		name, text string
		n          int
		want       string
	}{
		{"boundary", strings.Repeat("é", 80), 80, strings.Repeat("é", 80)},
		{"cut", strings.Repeat("é", 81), 80, strings.Repeat("é", 77) + "..."},
		{"short", "abc", 140, "abc"},
		{"empty", "", 80, ""},
		{"space", "aaaa bbbb cccc", 8, "aaaa..."},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := cutRunes(tc.text, tc.n); got != tc.want {
				t.Errorf("cutRunes(%q, %d) = %q, want %q", tc.text, tc.n, got, tc.want)
			}
		})
	}
}

func TestLiveTitleCutShowsACue(t *testing.T) {
	for _, tc := range []struct {
		name, title, want string
	}{
		{"cut", strings.Repeat("界", 81), strings.Repeat("界", 77) + "..."},
		{"whole", strings.Repeat("界", 80), strings.Repeat("界", 80)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := liveReport()
			AddLive(&r, source.Snapshot{
				Items:      source.Result[[]slicercli.Item]{Value: []slicercli.Item{{ID: "S1", Title: tc.title}}},
				EngineRuns: []source.EngineRun{{ID: "r1", Item: "S1", State: runrec.StatePaused, Wait: "checks red"}},
			}, reportClock)
			for _, kind := range []string{"active", "stuck"} {
				t.Run(kind, func(t *testing.T) {
					rows := liveRowsOf(r, kind)
					if len(rows) != 1 {
						t.Fatalf("%s rows = %v, want one", kind, rows)
					}
					if got := rows[0]["title"]; got != tc.want {
						t.Errorf("%s title = %q, want %q", kind, got, tc.want)
					}
				})
			}
		})
	}
}

func TestLiveActiveRowsListUnfinishedRuns(t *testing.T) {
	snap := source.Snapshot{
		Items: source.Result[[]slicercli.Item]{Value: []slicercli.Item{{ID: "S1", Title: "Long title one", ShortTitle: "One"}, {ID: "S2", Title: "Title two"}}},
		EngineRuns: []source.EngineRun{
			{ID: "r-a-paused", Item: "S2", State: runrec.StatePaused, Wait: "Question?", CreatedAt: ago(30), WaitStartedAt: ago(5),
				Roles: []source.EngineRole{{Role: "implementer", Round: 1, Vendor: "codex", Model: "gpt-x", StartedAt: ago(29), EndedAt: ago(5)}}},
			{ID: "r-impl", Item: "S1", State: runrec.StateImplement, CreatedAt: ago(90),
				Roles: []source.EngineRole{
					{Role: "implementer", Round: 1, Vendor: "codex", Model: "gpt-x", StartedAt: ago(89), EndedAt: ago(60)},
					{Role: "reviewer", Round: 3, Vendor: "codex", Model: "gpt-x", StartedAt: ago(59), EndedAt: ago(40)},
					{Role: "implementer", Round: 2, Vendor: "claude", Model: "opus", StartedAt: ago(12)},
				}},
			{ID: "r-done", Item: "S3", State: runrec.StateCommitted, CreatedAt: ago(200)},
			{ID: "r-stop", Item: "S4", State: runrec.StateStopped, CreatedAt: ago(150)},
			{ID: "r-hidden", Item: "S5", State: runrec.StateImplement, Dismissed: true, CreatedAt: ago(100)},
		},
	}
	r := liveReport()
	AddLive(&r, snap, reportClock)
	got := liveRowsOf(r, "active")
	want := []map[string]any{
		{"kind": "active", "key": "active:r-impl", "slice": "S1", "title": "One", "run": "r-impl", "state": "implement", "round": 2, "up_min": 90,
			"roles": `[{"role":"implementer","vendor":"claude","model":"opus","min":12}]`},
		{"kind": "active", "key": "active:r-a-paused", "slice": "S2", "title": "Title two", "run": "r-a-paused", "state": "paused", "round": 1, "up_min": 30,
			"roles": `[]`},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("active rows:\n got %v\nwant %v", got, want)
	}
	for _, row := range got {
		for key, v := range row {
			switch v.(type) {
			case string, int, bool, float64:
			default:
				t.Errorf("%s = %T, want a scalar", key, v)
			}
		}
	}
}

func TestLiveStuckRowsSayWhoTheyWaitOn(t *testing.T) {
	long := strings.Repeat("é", 150)
	for _, tc := range []struct {
		name                  string
		run                   source.EngineRun
		waitsOn, reason, next string
		waitMin               int
	}{
		{"approval", source.EngineRun{State: runrec.StateAwaitingApproval, Wait: "approve the diff", WaitStartedAt: ago(7)}, "owner", "approve the diff", "", 7},
		{"question", source.EngineRun{State: runrec.StatePaused, Wait: "Which option?", Question: &runrec.OwnerQuestion{}, WaitStartedAt: ago(3)}, "owner", "Which option?", "", 3},
		{"rebuild", source.EngineRun{State: runrec.StateImplement, Wait: "rebuild pending: waiting for 2 roles"}, "daemon", "rebuild pending: waiting for 2 roles", "", 0},
		{"daemon", source.EngineRun{State: runrec.StatePaused, Wait: "daemon restarted; next: ork retry r1", WaitStartedAt: ago(1)}, "daemon", "daemon restarted", "ork retry r1", 1},
		{"other", source.EngineRun{State: runrec.StatePaused, Wait: `checks red {"exit":1} [x]; next: fix it`, WaitStartedAt: ago(12)}, "orchestrator", "checks red", "fix it", 12},
		{"bracket", source.EngineRun{State: runrec.StatePaused, Wait: "merge conflict [a.go b.go]"}, "orchestrator", "merge conflict", "", 0},
		{"long", source.EngineRun{State: runrec.StatePaused, Wait: long}, "orchestrator", strings.Repeat("é", 137) + "...", "", 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			run := tc.run
			run.ID, run.Item, run.CreatedAt = "r1", "S1", ago(60)
			r := liveReport()
			AddLive(&r, source.Snapshot{EngineRuns: []source.EngineRun{run}}, reportClock)
			got := liveRowsOf(r, "stuck")
			want := []map[string]any{{"kind": "stuck", "key": "stuck:r1", "slice": "S1", "title": "", "run": "r1", "waits_on": tc.waitsOn, "reason": tc.reason, "next": tc.next, "wait_min": tc.waitMin}}
			if !reflect.DeepEqual(got, want) {
				t.Fatalf("stuck rows:\n got %v\nwant %v", got, want)
			}
		})
	}
	r := liveReport()
	AddLive(&r, source.Snapshot{EngineRuns: []source.EngineRun{{ID: "r2", Item: "S2", State: runrec.StateImplement, CreatedAt: ago(5)}}}, reportClock)
	if rows := liveRowsOf(r, "stuck"); len(rows) != 0 {
		t.Errorf("a run without Wait gave stuck rows %v", rows)
	}
}

func TestLiveQuestionRowsSplitIntoGroups(t *testing.T) {
	snap := source.Snapshot{
		Open: source.Result[[]adjcli.Record]{Value: []adjcli.Record{
			{ID: 41, Key: "tool-feedback.ork.abc", Title: "Feedback ask", Refs: []string{"S9"}},
			{ID: 7, Key: "stats.x", Title: "Which stat?", Refs: []string{"S1", "S2"}, Recommendation: &adjcli.Recommendation{Label: "keep"}},
		}},
		Items: source.Result[[]slicercli.Item]{Value: []slicercli.Item{
			{ID: "S3", Title: "Plain"},
			{ID: "S4", Title: "Flagged", Fields: slicercli.Fields{Flags: []string{"held", "needs-owner"}}},
		}},
	}
	r := liveReport()
	AddLive(&r, snap, reportClock)
	got := liveRowsOf(r, "question")
	want := []map[string]any{
		{"kind": "question", "key": "adj:7", "group": "decision", "title": "Which stat?", "recommend": "keep", "refs": "S1, S2"},
		{"kind": "question", "key": "slice:S4", "group": "slice", "title": "Flagged", "recommend": "", "refs": ""},
		{"kind": "question", "key": "adj:41", "group": "feedback", "title": "Feedback ask", "recommend": "", "refs": "S9"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("question rows:\n got %v\nwant %v", got, want)
	}
}

func TestLiveVendorOutRows(t *testing.T) {
	east := time.FixedZone("east", -5*3600)
	snap := source.Snapshot{VendorsOut: []source.VendorOut{
		{Vendor: "grok", Reason: "rate limit", Since: ago(20).In(east), Until: reportClock.Add(time.Hour).In(east)},
		{Vendor: "codex", Reason: "marked out", Since: ago(90)},
	}}
	r := liveReport()
	AddLive(&r, snap, reportClock)
	got := liveRowsOf(r, "vendor_out")
	want := []map[string]any{
		{"kind": "vendor_out", "key": "vendor_out:codex", "vendor": "codex", "reason": "marked out", "since": "2026-12-03T10:30:00Z", "until": ""},
		{"kind": "vendor_out", "key": "vendor_out:grok", "vendor": "grok", "reason": "rate limit", "since": "2026-12-03T11:40:00Z", "until": "2026-12-03T13:00:00Z"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("vendor_out rows:\n got %v\nwant %v", got, want)
	}
}

func TestLiveSummaryCountsAndErrors(t *testing.T) {
	running := []source.EngineRun{
		{ID: "r1", Item: "S1", State: runrec.StateImplement, CreatedAt: ago(10)},
		{ID: "r2", Item: "S2", State: runrec.StateReview, CreatedAt: ago(5)},
	}
	open := source.Result[[]adjcli.Record]{Value: []adjcli.Record{{ID: 1, Key: "a.b"}, {ID: 2, Key: "tool-feedback.x.y"}}}
	items := source.Result[[]slicercli.Item]{Value: []slicercli.Item{{ID: "S9", Fields: slicercli.Fields{Flags: []string{"needs-owner"}}}}}
	r := liveReport()
	AddLive(&r, source.Snapshot{EngineRuns: running, Open: open, Items: items, RolesRunning: true, BehindMain: true}, reportClock)
	summary := reportRowOf(t, r, "summary")
	for key, want := range map[string]any{"active_runs": 2, "needs_you": 2, "roles_running": 1, "behind_main": 1, "live": true, "queue_open": 0} {
		if !reflect.DeepEqual(summary[key], want) {
			t.Errorf("summary %s = %v, want %v", key, summary[key], want)
		}
	}
	if rows := liveRowsOf(r, "live_error"); len(rows) != 0 {
		t.Errorf("live_error rows without errors: %v", rows)
	}
	if n := len(liveRowsOf(r, "summary")); n != 1 {
		t.Errorf("summary rows %d, want 1 updated in place", n)
	}

	r = liveReport()
	failed := source.Result[[]adjcli.Record]{Value: open.Value, Err: errors.New("adj went away")}
	AddLive(&r, source.Snapshot{Open: failed, Items: items}, reportClock)
	for _, row := range liveRowsOf(r, "question") {
		if row["group"] != "slice" {
			t.Errorf("question row from a failed open read: %v", row)
		}
	}
	if got, want := liveRowsOf(r, "live_error"), []map[string]any{{"kind": "live_error", "key": "live_error:open", "part": "open", "error": "adj went away"}}; !reflect.DeepEqual(got, want) {
		t.Errorf("live_error rows %v, want %v", got, want)
	}
	if got := reportRowOf(t, r, "summary")["needs_you"]; got != 1 {
		t.Errorf("needs_you %v after a failed open read, want 1", got)
	}

	r = liveReport()
	AddLive(&r, source.Snapshot{EngineRuns: running[:1], EngineRunsError: "run store: bad record"}, reportClock)
	if rows := liveRowsOf(r, "active"); len(rows) != 1 || rows[0]["run"] != "r1" {
		t.Errorf("active rows with a partial run list: %v", rows)
	}
	if got, want := liveRowsOf(r, "live_error"), []map[string]any{{"kind": "live_error", "key": "live_error:runs", "part": "runs", "error": "run store: bad record"}}; !reflect.DeepEqual(got, want) {
		t.Errorf("live_error rows %v, want %v", got, want)
	}

	r = liveReport()
	AddLive(&r, source.Snapshot{Items: source.Result[[]slicercli.Item]{Err: errors.New("slicer went away")}}, reportClock)
	if got, want := liveRowsOf(r, "live_error"), []map[string]any{{"kind": "live_error", "key": "live_error:items", "part": "items", "error": "slicer went away"}}; !reflect.DeepEqual(got, want) {
		t.Errorf("live_error rows %v, want %v", got, want)
	}
}

// liveFixture is a report with every live row kind.
func liveFixture() Report {
	r := liveReport()
	AddLive(&r, source.Snapshot{
		Items: source.Result[[]slicercli.Item]{Value: []slicercli.Item{{ID: "S1", Title: "Running slice"}, {ID: "S4", Title: "Flagged slice", Fields: slicercli.Fields{Flags: []string{"needs-owner"}}}}},
		EngineRuns: []source.EngineRun{
			{ID: "r1", Item: "S1", State: runrec.StateImplement, CreatedAt: ago(40), Roles: []source.EngineRole{{Role: "implementer", Round: 1, Vendor: "claude", Model: "opus", StartedAt: ago(39)}}},
			{ID: "r2", Item: "S2", State: runrec.StatePaused, Wait: "Which option?", Question: &runrec.OwnerQuestion{}, CreatedAt: ago(70), WaitStartedAt: ago(15)},
		},
		Open:       source.Result[[]adjcli.Record]{Value: []adjcli.Record{{ID: 7, Key: "stats.x", Title: "Which stat?", Recommendation: &adjcli.Recommendation{Label: "keep"}}, {ID: 8, Key: "tool-feedback.ork.a", Title: "Feedback"}}},
		VendorsOut: []source.VendorOut{{Vendor: "grok", Reason: "rate limit", Since: ago(20)}},
	}, reportClock)
	return r
}

func TestLivePageStuckTableFitsShortColumns(t *testing.T) {
	page, err := LivePage(liveFixture())
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name, want string
	}{
		{"auto-layout", `table.stuck{table-layout:auto}`},
		{"short-columns", `.stuck .fit{white-space:nowrap;overflow-wrap:normal}`},
		{"reason-width", `.stuck .grow{width:100%}`},
		{"header", `<table class="stuck"><thead><tr><th class="fit">Slice</th><th class="fit">Waits on</th><th class="grow">Reason</th><th class="fit">Minutes</th></tr></thead>`},
		{"row", `<tr><td class="fit">S2</td><td class="fit">owner</td><td>Which option?</td><td class="fit">15</td></tr>`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if !strings.Contains(string(page), tc.want) {
				t.Errorf("page missing %s", tc.want)
			}
		})
	}
	if got := strings.Count(string(page), `class="stuck"`); got != 1 {
		t.Errorf("stuck table count = %d, want 1", got)
	}
}
