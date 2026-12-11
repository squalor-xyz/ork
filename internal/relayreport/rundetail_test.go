// SPDX-License-Identifier: GPL-3.0-or-later

package relayreport

import (
	"strings"
	"testing"
	"time"

	"github.com/squalor-xyz/ork/internal/runrec"
)

// detailReport builds the dashboard rows of dashboardFixture with recs as the
// run records, as the text of RunDetailText reads them.
func detailReport(recs ...runrec.Record) Report {
	in, now := dashboardFixture()
	in.Records = recs
	return BuildDashboard(in, now)
}

// roleAgo is one role record of the run detail fixtures, started and ended
// ago before dashboardNow (a zero end is a step that has not ended).
func roleAgo(role string, round int, vendor, model, exit string, startAgo, endAgo time.Duration, tokens int, cost float64) runrec.RoleRecord {
	step := runrec.RoleRecord{Role: role, Round: round, Vendor: vendor, Model: model, Exit: exit, StartedAt: dashboardNow.Add(-startAgo), Tokens: tokens, CostUSD: cost}
	if endAgo > 0 {
		step.EndedAt = dashboardNow.Add(-endAgo)
	}
	return step
}

func sp(n int) string { return strings.Repeat(" ", n) }

// squash collapses each line of text to its words, so a check does not depend
// on the column padding.
func squash(text string) []string {
	var lines []string
	for _, line := range strings.Split(text, "\n") {
		lines = append(lines, strings.Join(strings.Fields(line), " "))
	}
	return lines
}

func requireLines(t *testing.T, text string, want ...string) {
	t.Helper()
	have := squash(text)
	for _, line := range want {
		found := false
		for _, h := range have {
			found = found || h == line
		}
		if !found {
			t.Errorf("text has no line %q:\n%s", line, text)
		}
	}
}

func forbidLines(t *testing.T, text string, unwanted ...string) {
	t.Helper()
	for _, line := range unwanted {
		for _, h := range squash(text) {
			if strings.Contains(h, line) {
				t.Errorf("text has the line %q, which it must not:\n%s", h, text)
			}
		}
	}
}

// TestRunDetailTextMatchesTheScript holds the text of a landed run with a
// failed first attempt, a fix round, a gate retry and three waits against the
// panel dashboard.js draws (S1352): the record line, each step row with the
// script's columns and labels, then each step line and wait in start order.
func TestRunDetailTextMatchesTheScript(t *testing.T) {
	h := time.Hour
	m := time.Minute
	r := detailReport(runrec.Record{ID: "r5", Project: "alpha", Item: "S5", State: runrec.StateCommitted, CreatedAt: dashboardNow.Add(-3 * h), UpdatedAt: dashboardNow.Add(-45 * m), Roles: []runrec.RoleRecord{
		roleAgo("implementer", 1, "codex", "gpt-5", "error", 3*h, 2*h+40*m, 100, 0),
		roleAgo("implementer", 1, "claude", "opus", "ok", 2*h+40*m, 2*h, 12345, 0.5),
		roleAgo("reviewer", 1, "codex", "gpt-5", "ok", 2*h, h+50*m, 300, 0),
		roleAgo("implementer", 2, "claude", "opus", "ok", h+40*m, h+30*m, 200, 0.1),
		roleAgo("gate", 1, "grok", "grok-4", "ok", h+30*m, h+25*m, 0, 0),
		roleAgo("gate", 2, "grok", "grok-4", "ok", h+20*m, h+15*m, 0, 0),
	}})
	want := strings.Join([]string{
		"Run r5",
		"",
		"alpha, S5, committed; created 2026-12-04 12:20, updated 2026-12-04 14:35.",
		"",
		"Steps",
		"Role" + sp(9) + "Vendor" + sp(2) + "Model" + sp(14) + "Round" + sp(2) + "Exit" + sp(3) + "Tokens" + sp(10) + "Cost" + sp(2) + "Started" + sp(11) + "Ended" + sp(15) + "Time",
		"implementer" + sp(2) + "codex" + sp(3) + "gpt-5" + sp(18) + "1" + sp(2) + "error" + sp(5) + "100" + sp(2) + "not reported" + sp(2) + "2026-12-04 12:20" + sp(2) + "2026-12-04 12:40" + sp(2) + "20m 0s",
		"implementer" + sp(2) + "claude" + sp(2) + "opus" + sp(19) + "1" + sp(2) + "ok" + sp(5) + "12,345" + sp(2) + sp(7) + "$0.50" + sp(2) + "2026-12-04 12:40" + sp(2) + "2026-12-04 13:20" + sp(2) + "40m 0s",
		"reviewer" + sp(5) + "codex" + sp(3) + "gpt-5" + sp(18) + "1" + sp(2) + "ok" + sp(8) + "300" + sp(2) + "not reported" + sp(2) + "2026-12-04 13:20" + sp(2) + "2026-12-04 13:30" + sp(2) + "10m 0s",
		"implementer" + sp(2) + "claude" + sp(2) + "opus" + sp(5) + "2 (fix round 1)" + sp(2) + "ok" + sp(8) + "200" + sp(2) + sp(7) + "$0.10" + sp(2) + "2026-12-04 13:40" + sp(2) + "2026-12-04 13:50" + sp(2) + "10m 0s",
		"gate" + sp(9) + "grok" + sp(4) + "grok-4" + sp(17) + "1" + sp(2) + "ok" + sp(10) + "0" + sp(2) + "not reported" + sp(2) + "2026-12-04 13:50" + sp(2) + "2026-12-04 13:55" + sp(2) + sp(1) + "5m 0s",
		"gate" + sp(9) + "grok" + sp(4) + "grok-4" + sp(2) + "2 (gate retry 1)" + sp(2) + "ok" + sp(10) + "0" + sp(2) + "not reported" + sp(2) + "2026-12-04 14:00" + sp(2) + "2026-12-04 14:05" + sp(2) + sp(1) + "5m 0s",
		"",
		"Timeline",
		"implementer codex gpt-5, round 1: error; 100 tokens; cost not reported; 2026-12-04 12:20 to 2026-12-04 12:40, 20m 0s",
		"implementer claude opus, round 1: ok; 12,345 tokens; $0.50; 2026-12-04 12:40 to 2026-12-04 13:20, 40m 0s",
		"reviewer codex gpt-5, round 1: ok; 300 tokens; cost not reported; 2026-12-04 13:20 to 2026-12-04 13:30, 10m 0s",
		"wait 2026-12-04 13:30 to 2026-12-04 13:40, 10m",
		"implementer claude opus, round 2 (fix round 1): ok; 200 tokens; $0.10; 2026-12-04 13:40 to 2026-12-04 13:50, 10m 0s",
		"gate grok grok-4, round 1: ok; 0 tokens; cost not reported; 2026-12-04 13:50 to 2026-12-04 13:55, 5m 0s",
		"wait 2026-12-04 13:55 to 2026-12-04 14:00, 5m",
		"gate grok grok-4, round 2 (gate retry 1): ok; 0 tokens; cost not reported; 2026-12-04 14:00 to 2026-12-04 14:05, 5m 0s",
		"wait 2026-12-04 14:05 to 2026-12-04 14:35, 30m",
		"",
	}, "\n")
	if got := RunDetailText(r, "r5"); got != want {
		t.Errorf("RunDetailText(r5) =\n%s\nwant\n%s", got, want)
	}
}

// A step with no end reads "running" on a live run, up to the report's now; on
// a run that is not live it has no end, its Time is "-", and the timeline and
// the waits leave it out, as runSteps, runWaits and drawTimeline do.
func TestRunDetailTextRunningAndUnendedSteps(t *testing.T) {
	m := time.Minute
	// r9 is updated after the report's now, so only its running step keeps the
	// gap from the last end to the update from being a wait.
	r := detailReport(
		runrec.Record{ID: "r9", Project: "beta", Item: "S10", State: runrec.StateImplement, CreatedAt: dashboardNow.Add(-10 * m), UpdatedAt: dashboardNow.Add(2 * m), Roles: []runrec.RoleRecord{
			roleAgo("reviewer", 1, "claude", "opus", "ok", 10*m, 8*m, 0, 0),
			roleAgo("implementer", 1, "codex", "gpt-5", "", 4*m, 0, 0, 0),
		}},
		runrec.Record{ID: "r10", Project: "beta", Item: "S11", State: runrec.StatePaused, CreatedAt: dashboardNow.Add(-30 * m), UpdatedAt: dashboardNow.Add(-5 * m), Roles: []runrec.RoleRecord{
			roleAgo("reviewer", 1, "claude", "opus", "ok", 20*m, 15*m, 0, 0),
			roleAgo("implementer", 1, "codex", "gpt-5", "", 10*m, 0, 0, 0),
		}},
	)
	live := RunDetailText(r, "r9")
	requireLines(t, live,
		"implementer codex gpt-5 1 running 0 not reported 2026-12-04 15:16 running 4m 0s",
		"implementer codex gpt-5, round 1: running; 0 tokens; cost not reported; 2026-12-04 15:16 to now (running), 4m 0s",
		"wait 2026-12-04 15:12 to 2026-12-04 15:16, 4m",
	)
	forbidLines(t, live, "wait 2026-12-04 15:20", "to 2026-12-04 15:22")
	idle := RunDetailText(r, "r10")
	requireLines(t, idle,
		"implementer codex gpt-5 1 - 0 not reported 2026-12-04 15:10 - -",
		"wait 2026-12-04 15:05 to 2026-12-04 15:15, 10m",
	)
	forbidLines(t, idle, "running", "implementer codex gpt-5, round 1")
}

func TestRunDetailTextMissingRunAndSteps(t *testing.T) {
	r := detailReport(runrec.Record{ID: "r11", Project: "beta", UpdatedAt: dashboardNow.Add(-20 * time.Minute)})
	if got, want := RunDetailText(r, "r99"), "Run r99 has no record on this page yet.\n"; got != want {
		t.Errorf("RunDetailText(r99) = %q, want %q", got, want)
	}
	want := "Run r11\n\nbeta, no slice, no state; created -, updated 2026-12-04 15:00.\n\nNo role steps recorded for this run.\n"
	if got := RunDetailText(r, "r11"); got != want {
		t.Errorf("RunDetailText(r11) =\n%q\nwant\n%q", got, want)
	}
}
