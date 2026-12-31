// SPDX-License-Identifier: GPL-3.0-or-later

package engine

import (
	"context"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/squalor-xyz/ork/internal/runrec"
)

// escalationLineup is a local-first lineup with a local row between two cloud
// rows.
func escalationLineup() []runrec.LineupEntry {
	return []runrec.LineupEntry{
		{Vendor: "codex-local", Model: "qwen", Effort: "low"},
		{Vendor: "claude", Model: "haiku", Effort: "high"},
		{Vendor: "codex-local", Model: "qwen", Effort: "medium"},
		{Vendor: "claude", Model: "sonnet", Effort: "high"},
	}
}

// onRow is one role record of the lineup row with the given exit.
func onRow(role string, row int, exit ExitClass, failed bool) runrec.RoleRecord {
	entry := escalationLineup()[row]
	return runrec.RoleRecord{Role: role, Vendor: entry.Vendor, Model: entry.Model, Effort: entry.Effort, Exit: string(exit), GateFail: failed}
}

func TestCurrentEntryEscalatesAfterTwoGateFails(t *testing.T) {
	fail := func(row int) runrec.RoleRecord { return onRow(RoleImplementer, row, ExitOK, true) }
	for _, tc := range []struct {
		name      string
		role      string
		chainFrom int
		gateFrom  int
		records   []runrec.RoleRecord
		want      int
	}{
		{name: "one fail on row 0", records: []runrec.RoleRecord{fail(0)}, want: 0},
		{name: "two fails on row 0", records: []runrec.RoleRecord{fail(0), fail(0)}, want: 1},
		{name: "then one on row 1", records: []runrec.RoleRecord{fail(0), fail(0), fail(1)}, want: 1},
		{name: "then two on row 1", records: []runrec.RoleRecord{fail(0), fail(0), fail(1), fail(1)}, want: 3},
		{name: "then two on the last row", records: []runrec.RoleRecord{fail(0), fail(0), fail(1), fail(1), fail(3), fail(3)}, want: 4},
		{name: "fails before ChainFrom", chainFrom: 2, gateFrom: 0, records: []runrec.RoleRecord{fail(0), fail(0)}, want: 1},
		{name: "one fail on each side of ChainFrom", chainFrom: 1, records: []runrec.RoleRecord{fail(0), fail(0)}, want: 1},
		{name: "fails before GateFrom", chainFrom: 2, gateFrom: 2, records: []runrec.RoleRecord{fail(0), fail(0)}, want: 0},
		{name: "vendor fallback before ChainFrom is forgotten", chainFrom: 2, gateFrom: 0, records: []runrec.RoleRecord{onRow(RoleImplementer, 0, ExitRateLimited, false), onRow(RoleImplementer, 1, ExitOK, false)}, want: 0},
		{name: "gate fails then fallback before ChainFrom", chainFrom: 3, gateFrom: 0, records: []runrec.RoleRecord{fail(0), fail(0), onRow(RoleImplementer, 1, ExitRateLimited, false)}, want: 1},
		{name: "fallback then lower row gate fails before ChainFrom", chainFrom: 4, gateFrom: 0, records: []runrec.RoleRecord{onRow(RoleImplementer, 0, ExitRateLimited, false), fail(1), fail(0), fail(0)}, want: 1},
		{name: "fallback, two fails on row 1, then two fails on row 0 before ChainFrom", chainFrom: 5, gateFrom: 0, records: []runrec.RoleRecord{onRow(RoleImplementer, 0, ExitRateLimited, false), fail(1), fail(1), fail(0), fail(0)}, want: 3},
		{name: "a rate limited row moves one row", records: []runrec.RoleRecord{onRow(RoleImplementer, 0, ExitRateLimited, true)}, want: 1},
		// A second count for the rate limited record would skip the local row 2.
		{name: "a rate limit is not a second fail", records: []runrec.RoleRecord{fail(0), fail(0), fail(1), onRow(RoleImplementer, 1, ExitRateLimited, true)}, want: 2},
		{name: "reviewer ignores gate fails", role: RoleReviewer, records: []runrec.RoleRecord{onRow(RoleReviewer, 0, ExitOK, true), onRow(RoleReviewer, 0, ExitOK, true)}, want: 0},
		{name: "part ignores gate fails", role: RolePart, records: []runrec.RoleRecord{onRow(RolePart, 0, ExitOK, true), onRow(RolePart, 0, ExitOK, true)}, want: 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			role := tc.role
			if role == "" {
				role = RoleImplementer
			}
			rec := runrec.Record{ChainFrom: tc.chainFrom, GateFrom: tc.gateFrom, Roles: tc.records,
				Lineup: map[string][]runrec.LineupEntry{role: escalationLineup()}}
			if got := currentEntry(rec, role, 1); got != tc.want {
				t.Errorf("currentEntry(%s) = %d, want %d", role, got, tc.want)
			}
		})
	}
}

func TestNextCloudEntry(t *testing.T) {
	mixed := escalationLineup()
	localTail := []runrec.LineupEntry{{Vendor: "claude"}, {Vendor: "claude-local"}, {Vendor: "grok-local"}, {Vendor: "codex-local"}}
	for _, tc := range []struct {
		entries       []runrec.LineupEntry
		current, want int
	}{
		{mixed, 0, 1},
		{mixed, 1, 3},
		{mixed, 2, 3},
		{mixed, 3, 4},
		{localTail, 0, 4},
	} {
		if got := nextCloudEntry(tc.entries, tc.current); got != tc.want {
			t.Errorf("nextCloudEntry(%v, %d) = %d, want %d", tc.entries, tc.current, got, tc.want)
		}
	}
}

// Implement step 5: only the last ok implementer record of the current chain is
// marked.
func TestGateFailMarkPicksTheLastOKImplementerRecord(t *testing.T) {
	roles := func() []runrec.RoleRecord {
		return []runrec.RoleRecord{
			{Role: RoleImplementer, Exit: string(ExitOK)},
			{Role: RoleImplementer, Exit: string(ExitOK)},
			{Role: RoleImplementer, Exit: string(ExitOK)},
			{Role: RoleImplementer, Exit: string(ExitError)},
			{Role: RolePart, Exit: string(ExitOK)},
			{Role: RoleReviewer, Exit: string(ExitOK)},
			{Role: RoleGate, Exit: string(ExitOK)},
		}
	}
	for _, tc := range []struct {
		name      string
		chainFrom int
		want      []int
	}{
		{name: "the whole history", want: []int{2}},
		{name: "a chain with an implementer record", chainFrom: 2, want: []int{2}},
		{name: "a chain with no ok implementer record", chainFrom: 3},
		{name: "a chain past the history", chainFrom: 7},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rec := runrec.Record{ChainFrom: tc.chainFrom, Roles: roles()}
			markGateFail(&rec)
			if got := gateFailed(rec); !slices.Equal(got, tc.want) {
				t.Errorf("marked records %v, want %v", got, tc.want)
			}
		})
	}
}

// gateFailed lists the indexes of the role records that carry GateFail.
func gateFailed(rec runrec.Record) []int {
	var out []int
	for i, r := range rec.Roles {
		if r.GateFail {
			out = append(out, i)
		}
	}
	return out
}

// Implement step 6: gate-failed rounds are named in record order with the
// fallback exits, and a record with both is named once.
func TestFallbackReasonsNameGateFailedRounds(t *testing.T) {
	records := []runrec.RoleRecord{
		onRow(RoleImplementer, 0, ExitOK, true),
		onRow(RoleImplementer, 0, ExitRateLimited, true),
		onRow(RoleImplementer, 1, ExitOK, false),
		onRow(RoleReviewer, 1, ExitOK, true),
		onRow(RoleImplementer, 1, ExitOK, true),
	}
	for i, round := range []int{1, 2, 2, 2, 3} {
		records[i].Round = round
	}
	got := fallbackReasons(runrec.Record{Roles: records}, RoleImplementer)
	want := "implementer round 1 (codex-local qwen low) failed its gate; " +
		"implementer round 2 (codex-local qwen low) exited rate_limited; " +
		"implementer round 3 (claude haiku high) failed its gate"
	if got != want {
		t.Errorf("reasons\n got %q\nwant %q", got, want)
	}
}

// gateScript FAILs every gate round that failing accepts.
func gateScript(failing func(round int) bool) func(Request, int) (Result, error) {
	return func(req Request, _ int) (Result, error) {
		if req.Role == RoleGate && failing(req.Round) {
			return Result{Exit: ExitOK, Session: "sess-gate", Report: gateFail}, nil
		}
		return Result{}, nil
	}
}

func implementerVendors(h *harness) []string {
	var out []string
	for _, req := range implementerRequests(h) {
		out = append(out, req.Vendor)
	}
	return out
}

func TestGateFailsEscalateTheImplementerRow(t *testing.T) {
	h := fallbackHarness(t, RoleImplementer)
	h.deps.MaxRounds = 10
	h.runner.script = gateScript(func(int) bool { return true })
	rec := requireState(t, h.start(), runrec.StateStopped)
	want := []string{"implementer-1", "reviewer-1", "gate-1", "implementer-2", "gate-2", "implementer-3", "gate-3", "implementer-4", "gate-4"}
	if got := h.runner.roles(); !reflect.DeepEqual(got, want) {
		t.Fatalf("role rounds %v, want %v", got, want)
	}
	if got, want := implementerVendors(h), []string{"codex", "codex", "claude", "claude"}; !reflect.DeepEqual(got, want) {
		t.Errorf("implementer vendors %v, want %v", got, want)
	}
	if rec.StoppedFrom != runrec.StateGate || rec.Fails != 4 {
		t.Errorf("stopped from %q with %d fails, want the gate and 4", rec.StoppedFrom, rec.Fails)
	}
	for _, text := range []string{"failed its gate 4 times", "no implementer row is left", "(codex sol high) failed its gate", "(claude sonnet medium) failed its gate"} {
		if !strings.Contains(rec.Reason, text) {
			t.Errorf("reason %q lacks %q", rec.Reason, text)
		}
	}
	notes := h.calls("slicer", "note")
	if len(notes) != 4 {
		t.Fatalf("%d notes, want one per FAIL: %q", len(notes), notes)
	}
	for _, note := range notes {
		if !strings.HasPrefix(note[2], "--text=Review FAIL: ") {
			t.Errorf("note %q", note)
		}
	}
	third := implementerRequests(h)[2]
	if third.Resume != "" {
		t.Errorf("the escalated row resumes session %q, want a fresh one", third.Resume)
	}
	for _, text := range []string{"## Earlier lineup rows", "implementer round 1 (codex sol high) failed its gate", "implementer round 2 (codex sol high) failed its gate"} {
		if !strings.Contains(third.Brief, text) {
			t.Errorf("the escalated row's brief lacks %q", text)
		}
	}
}

func TestGateFailEscalationThenPass(t *testing.T) {
	h := fallbackHarness(t, RoleImplementer)
	h.deps.MaxRounds = 10
	h.runner.script = gateScript(func(round int) bool { return round < 3 })
	rec := requireState(t, h.start(), runrec.StateAwaitingApproval)
	if got, want := implementerVendors(h), []string{"codex", "codex", "claude"}; !reflect.DeepEqual(got, want) {
		t.Errorf("implementer vendors %v, want %v", got, want)
	}
	if rec.Fails != 2 {
		t.Errorf("fails %d, want 2", rec.Fails)
	}
	if rec.Card == nil || len(rec.Card.Deviations) != 1 {
		t.Fatalf("Card.Deviations %v, want one line", rec.Card)
	}
	if got := rec.Card.Deviations[0]; !strings.HasPrefix(got, "role switched: implementer codex") || !strings.HasSuffix(got, "(gate FAIL twice)") {
		t.Errorf("Deviation %q, want starts with role switched: implementer codex and ends (gate FAIL twice)", got)
	}
}

func TestGateFailMarksTheImplementerRecord(t *testing.T) {
	h := fallbackHarness(t, RoleImplementer)
	fails := gateScript(func(round int) bool { return round == 1 })
	h.runner.script = func(req Request, n int) (Result, error) {
		// Round 1 has two implementer records: the first row is rate limited.
		if req.Role == RoleImplementer && req.Vendor == "codex" {
			return Result{Exit: ExitRateLimited}, nil
		}
		return fails(req, n)
	}
	rec := requireState(t, h.start(), runrec.StateAwaitingApproval)
	if len(rec.Roles) != 6 || rec.Roles[1].Role != RoleImplementer || rec.Roles[1].Round != 1 || rec.Roles[1].Vendor != "claude" {
		t.Fatalf("records: %+v", rec.Roles)
	}
	if got, want := gateFailed(rec), []int{1}; !slices.Equal(got, want) {
		t.Errorf("marked records %v, want %v", got, want)
	}
	saved, err := os.ReadFile(filepath.Join(h.store.RunDir(rec.ID), "run.json"))
	if err != nil {
		t.Fatal(err)
	}
	if n := strings.Count(string(saved), `"gate_fail"`); n != 1 {
		t.Errorf("run.json holds gate_fail %d times, want once", n)
	}
}

// A gate FAIL after a resume into the checks has no implementer record of its
// chain to mark.
//
// ork:passes-on-base
func TestGateFailOnAResumedRunWithNoImplementerRound(t *testing.T) {
	h := resumeHarness(t)
	h.mkWorktree()
	h.cfg.Lineup[RoleImplementer] = []runrec.LineupEntry{
		{Vendor: "codex", Model: "sol", Effort: "high"},
		{Vendor: "claude", Model: "sonnet", Effort: "medium"},
	}
	fails := gateScript(func(round int) bool { return round == 4 })
	h.runner.script = func(req Request, n int) (Result, error) {
		// The stopped run is on the second row, so row 0 after the resume
		// shows that the chain restarted.
		if req.Role == RoleImplementer && req.Vendor == "codex" && req.Round == 1 {
			return Result{Exit: ExitRateLimited}, nil
		}
		return fails(req, n)
	}
	h.checks.outputs = redRounds("original failure", 3)
	e := h.start()
	requireRoundsPause(t, e, 3)
	if err := e.Stop(context.Background(), "fix the check first"); err != nil {
		t.Fatal(err)
	}
	stopped := requireState(t, e, runrec.StateStopped)
	h.checks.reset(CheckOutput{OK: true, Output: "ok\n"})
	rolesBefore := len(h.runner.roles())
	e, err := h.resume(stopped.ID, h.proj, "", 2)
	if err != nil {
		t.Fatalf("resume: %v", err)
	}
	rec := requireState(t, e, runrec.StateAwaitingApproval)
	if got, want := h.runner.roles()[rolesBefore:], []string{"reviewer-4", "gate-4", "implementer-5", "gate-5"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("roles after the resume %v, want %v", got, want)
	}
	if got := gateFailed(rec); len(got) != 0 {
		t.Errorf("marked records %v, want none", got)
	}
	if fix := h.runner.requests()[rolesBefore+2]; fix.Vendor != "codex" || fix.Model != "sol" {
		t.Errorf("fix round on %s %s, want lineup row 0", fix.Vendor, fix.Model)
	}
	if rec.Fails != 1 {
		t.Errorf("fails %d, want 1", rec.Fails)
	}
}

// TestRoleSwitchesNamesGateFailEscalation checks that roleSwitches names a
// gate-FAIL escalation of the implementer after two gate FAILs (S1596).
func TestRoleSwitchesNamesGateFailEscalation(t *testing.T) {
	// Helper: build a record with the given role records and lineup.
	makeRec := func(recs []runrec.RoleRecord) runrec.Record {
		lineup := []runrec.LineupEntry{
			{Vendor: "codex", Model: "sol", Effort: "high"},
			{Vendor: "claude", Model: "sonnet", Effort: "medium"},
		}
		return runrec.Record{Roles: recs,
			Lineup: map[string][]runrec.LineupEntry{RoleImplementer: lineup}}
	}
	for _, tc := range []struct {
		name    string
		records []runrec.RoleRecord
		want    []string
	}{
		{
			name: "two GateFails on codex, then claude",
			records: []runrec.RoleRecord{
				{Role: RoleImplementer, Vendor: "codex", Model: "sol", Effort: "high", Exit: string(ExitOK), GateFail: true},
				{Role: RoleImplementer, Vendor: "codex", Model: "sol", Effort: "high", Exit: string(ExitOK), GateFail: true},
				{Role: RoleImplementer, Vendor: "claude", Model: "sonnet", Effort: "medium", Exit: string(ExitOK), GateFail: false},
			},
			want: []string{"role switched: implementer codex sol high to claude sonnet medium (gate FAIL twice)"},
		},
		{
			name: "two GateFails on codex with reviewer and gate records between",
			records: []runrec.RoleRecord{
				{Role: RoleImplementer, Vendor: "codex", Model: "sol", Effort: "high", Exit: string(ExitOK), GateFail: true},
				{Role: RoleImplementer, Vendor: "codex", Model: "sol", Effort: "high", Exit: string(ExitOK), GateFail: true},
				{Role: RoleReviewer, Vendor: "claude", Model: "haiku", Effort: "high", Exit: string(ExitOK), GateFail: false},
				{Role: RoleGate, Vendor: "ork", Model: "in-code", Exit: string(ExitOK), GateFail: false},
				{Role: RoleImplementer, Vendor: "claude", Model: "sonnet", Effort: "medium", Exit: string(ExitOK), GateFail: false},
			},
			want: []string{"role switched: implementer codex sol high to claude sonnet medium (gate FAIL twice)"},
		},
		{
			name: "one GateFail then another row",
			records: []runrec.RoleRecord{
				{Role: RoleImplementer, Vendor: "codex", Model: "sol", Effort: "high", Exit: string(ExitOK), GateFail: true},
				{Role: RoleImplementer, Vendor: "claude", Model: "sonnet", Effort: "medium", Exit: string(ExitOK), GateFail: false},
			},
			want: nil,
		},
		{
			name: "out of credits, then another row",
			records: []runrec.RoleRecord{
				{Role: RoleImplementer, Vendor: "codex", Model: "sol", Effort: "high", Exit: string(ExitOutOfCredits), GateFail: false},
				{Role: RoleImplementer, Vendor: "claude", Model: "sonnet", Effort: "medium", Exit: string(ExitOK), GateFail: false},
			},
			want: []string{"role switched: implementer codex sol high to claude sonnet medium (out of credits)"},
		},
		{
			name: "two GateFails, then third record on the same row",
			records: []runrec.RoleRecord{
				{Role: RoleImplementer, Vendor: "codex", Model: "sol", Effort: "high", Exit: string(ExitOK), GateFail: true},
				{Role: RoleImplementer, Vendor: "codex", Model: "sol", Effort: "high", Exit: string(ExitOK), GateFail: true},
				{Role: RoleImplementer, Vendor: "codex", Model: "sol", Effort: "high", Exit: string(ExitOK), GateFail: false},
			},
			want: nil,
		},
		{
			name: "two GateFails, then a rate limited record on the same row, then another row",
			records: []runrec.RoleRecord{
				{Role: RoleImplementer, Vendor: "codex", Model: "sol", Effort: "high", Exit: string(ExitOK), GateFail: true},
				{Role: RoleImplementer, Vendor: "codex", Model: "sol", Effort: "high", Exit: string(ExitOK), GateFail: true},
				{Role: RoleImplementer, Vendor: "codex", Model: "sol", Effort: "high", Exit: string(ExitRateLimited), GateFail: false},
				{Role: RoleImplementer, Vendor: "claude", Model: "sonnet", Effort: "medium", Exit: string(ExitOK), GateFail: false},
			},
			want: []string{"role switched: implementer codex sol high to claude sonnet medium (rate limited)"},
		},
		{
			name: "two GateFails on claude after codex escalation, then next row",
			records: []runrec.RoleRecord{
				{Role: RoleImplementer, Vendor: "codex", Model: "sol", Effort: "high", Exit: string(ExitOK), GateFail: true},
				{Role: RoleImplementer, Vendor: "codex", Model: "sol", Effort: "high", Exit: string(ExitOK), GateFail: true},
				{Role: RoleImplementer, Vendor: "claude", Model: "sonnet", Effort: "medium", Exit: string(ExitOK), GateFail: false},
				{Role: RoleImplementer, Vendor: "claude", Model: "sonnet", Effort: "medium", Exit: string(ExitOK), GateFail: true},
				{Role: RoleImplementer, Vendor: "claude", Model: "sonnet", Effort: "medium", Exit: string(ExitOK), GateFail: true},
				{Role: RoleImplementer, Vendor: "claude", Model: "haiku", Effort: "high", Exit: string(ExitOK), GateFail: false},
			},
			want: []string{
				"role switched: implementer codex sol high to claude sonnet medium (gate FAIL twice)",
				"role switched: implementer claude sonnet medium to claude haiku high (gate FAIL twice)",
			},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := roleSwitches(makeRec(tc.records))
			if !reflect.DeepEqual(got, tc.want) {
				t.Errorf("deviations %v, want %v", got, tc.want)
			}
		})
	}
}

func TestRetryAtARoundsPauseKeepsTheEscalatedRow(t *testing.T) {
	setup := func(t *testing.T) (*harness, *Engine) {
		t.Helper()
		h := fallbackHarness(t, RoleImplementer)
		h.runner.script = gateScript(func(int) bool { return true })
		e := h.start()
		r := requireState(t, e, runrec.StatePaused)
		if r.Round != 3 || r.Pending == nil || r.Pending.Kind != runrec.PendingRounds {
			t.Fatalf("round pause: round=%d pending=%+v", r.Round, r.Pending)
		}
		if got := implementerVendors(h); !reflect.DeepEqual(got, []string{"codex", "codex", "claude"}) {
			t.Fatalf("vendors before retry %v, want codex codex claude", got)
		}
		return h, e
	}
	t.Run("plain retry keeps escalated row", func(t *testing.T) {
		h, e := setup(t)
		before := len(h.runner.requests())
		if err := e.RetryNote(context.Background(), "", 2); err != nil {
			t.Fatal(err)
		}
		next := h.runner.requests()[before]
		if next.Vendor != "claude" || next.Round != 4 {
			t.Fatalf("round 4 on %s round %d, want claude round 4", next.Vendor, next.Round)
		}
		rec := requireState(t, e, runrec.StateStopped)
		for _, text := range []string{"failed its gate 4 times", "no implementer row is left"} {
			if !strings.Contains(rec.Reason, text) {
				t.Errorf("reason %q lacks %q", rec.Reason, text)
			}
		}
	})
	t.Run("restart chain returns to first row", func(t *testing.T) {
		h, e := setup(t)
		before := len(h.runner.requests())
		if err := e.RetryWith(context.Background(), RetryOptions{Rounds: 2, RestartChain: true}); err != nil {
			t.Fatal(err)
		}
		next := h.runner.requests()[before]
		if next.Vendor != "codex" || next.Round != 4 {
			t.Fatalf("round 4 on %s round %d, want codex round 4", next.Vendor, next.Round)
		}
		rec := requireState(t, e, runrec.StatePaused)
		if rec.Pending == nil || rec.Pending.Kind != runrec.PendingRounds {
			t.Fatalf("pending after round 4 = %+v, want rounds pause", rec.Pending)
		}
	})
	t.Run("new implementer chain returns to first row", func(t *testing.T) {
		h, e := setup(t)
		before := len(h.runner.requests())
		rows := []runrec.LineupEntry{{Vendor: "codex", Model: "sol", Effort: "high"}, {Vendor: "claude", Model: "sonnet", Effort: "medium"}}
		if err := e.RetryWith(context.Background(), RetryOptions{Rounds: 2, Implementer: rows}); err != nil {
			t.Fatal(err)
		}
		next := h.runner.requests()[before]
		if next.Vendor != "codex" || next.Round != 4 {
			t.Fatalf("round 4 on %s round %d, want codex round 4", next.Vendor, next.Round)
		}
	})
}
