// SPDX-License-Identifier: GPL-3.0-or-later

package engine

import (
	"context"
	"reflect"
	"slices"
	"testing"

	"github.com/squalor-xyz/ork/internal/runrec"
)

var (
	fixGateOpus   = runrec.LineupEntry{Vendor: "claude", Model: "opus", Effort: "low"}
	fixGateSol    = runrec.LineupEntry{Vendor: "codex", Model: "gpt-6.1-sol", Effort: "medium"}
	fixGateSonnet = runrec.LineupEntry{Vendor: "claude", Model: "sonnet", Effort: "low"}
)

// fixGateLineup gives h the Gate rows and the fix-round gate row (adj 1052).
func fixGateLineup(h *harness) *harness {
	h.cfg.Lineup[RoleGate] = []runrec.LineupEntry{fixGateOpus, fixGateSol}
	h.cfg.Lineup["gate-fix"] = []runrec.LineupEntry{fixGateSonnet}
	return h
}

// failFirstGate fails the round 1 gate and answers every other role round with
// next, whose empty result is the default one.
func failFirstGate(h *harness, next func(req Request) Result) {
	h.runner.script = func(req Request, _ int) (Result, error) {
		if req.Role == RoleGate && req.Round == 1 {
			return Result{Exit: ExitOK, Session: "sess-gate", Report: gateFail}, nil
		}
		if next != nil {
			return next(req), nil
		}
		return Result{}, nil
	}
}

func gateRequests(h *harness, round int) []Request {
	var out []Request
	for _, req := range h.runner.requests() {
		if req.Role == RoleGate && req.Round == round {
			out = append(out, req)
		}
	}
	return out
}

func entriesOf(reqs []Request) []runrec.LineupEntry {
	var out []runrec.LineupEntry
	for _, req := range reqs {
		out = append(out, runrec.LineupEntry{Vendor: req.Vendor, Model: req.Model, Effort: req.Effort})
	}
	return out
}

func requireGateRows(t *testing.T, h *harness, round int, want ...runrec.LineupEntry) {
	t.Helper()
	if got := entriesOf(gateRequests(h, round)); !reflect.DeepEqual(got, want) {
		t.Fatalf("round %d gate rows %+v, want %+v (%v)", round, got, want, h.runner.roles())
	}
}

// The first round gate ran on the Gate rows before this slice too.
//
// ork:passes-on-base
func TestFirstRoundGateUsesTheGateRows(t *testing.T) {
	h := fixGateLineup(newHarness(t))
	requireState(t, h.start(), runrec.StateAwaitingApproval)
	requireGateRows(t, h, 1, fixGateOpus)
}

func TestFixRoundGateUsesTheFixRow(t *testing.T) {
	h := fixGateLineup(newHarness(t))
	failFirstGate(h, nil)
	requireState(t, h.start(), runrec.StateAwaitingApproval)
	requireGateRows(t, h, 1, fixGateOpus)
	requireGateRows(t, h, 2, fixGateSonnet)
	if got := gateRequests(h, 2)[0].Resume; got != "" {
		t.Errorf("round 2 gate resumes %q, want a fresh session", got)
	}
}

func TestFixRoundGateFallsBackToTheGateRows(t *testing.T) {
	h := fixGateLineup(newHarness(t))
	failFirstGate(h, func(req Request) Result {
		if req.Role == RoleGate && req.Vendor == "claude" {
			return Result{Exit: ExitRateLimited}
		}
		return Result{}
	})
	requireState(t, h.start(), runrec.StateAwaitingApproval)
	requireGateRows(t, h, 2, fixGateSonnet, fixGateOpus, fixGateSol)
}

// A later fix round keeps the row an earlier fix round fell back to.
func TestLaterFixRoundGateKeepsItsFallbackRow(t *testing.T) {
	h := fixGateLineup(newHarness(t))
	h.runner.script = func(req Request, _ int) (Result, error) {
		if req.Role != RoleGate {
			return Result{}, nil
		}
		if req.Round == 2 && req.Model == "sonnet" {
			return Result{Exit: ExitRateLimited}, nil
		}
		if req.Round < 3 {
			return Result{Exit: ExitOK, Session: "sess-gate", Report: gateFail}, nil
		}
		return Result{}, nil
	}
	// The second FAIL of one implementer row needs a next row (S1530).
	h.cfg.Lineup[RoleImplementer] = append(h.cfg.Lineup[RoleImplementer], runrec.LineupEntry{Vendor: "claude", Model: "opus", Effort: "high"})
	requireState(t, h.start(), runrec.StateAwaitingApproval)
	requireGateRows(t, h, 2, fixGateSonnet, fixGateOpus)
	requireGateRows(t, h, 3, fixGateOpus)
}

func TestFixRoundGateAfterAnInCodePass(t *testing.T) {
	h := fixGateLineup(inCodeHarness(t))
	e := h.start()
	requireInCodeGate(t, h, requireState(t, e, runrec.StateAwaitingApproval))
	if err := e.Fix(context.Background(), "Rename the flag."); err != nil {
		t.Fatal(err)
	}
	requireState(t, e, runrec.StateAwaitingApproval)
	requireGateRows(t, h, 2, fixGateSonnet)
}

func TestCurrentEntryOfAFixRoundGate(t *testing.T) {
	a := runrec.LineupEntry{Vendor: "claude", Model: "opus", Effort: "medium"}
	b := runrec.LineupEntry{Vendor: "codex", Model: "sol", Effort: "high"}
	ran := func(role string, round int, entry runrec.LineupEntry, exit ExitClass) runrec.RoleRecord {
		return runrec.RoleRecord{Role: role, Round: round, Vendor: entry.Vendor, Model: entry.Model, Effort: entry.Effort, Exit: string(exit)}
	}
	// The gate has no rows of its own, and the reviewer is on its second row.
	rec := runrec.Record{
		Lineup: map[string][]runrec.LineupEntry{RoleReviewer: {a, b}, "gate-fix": {fixGateSonnet}},
		Roles:  []runrec.RoleRecord{ran(RoleReviewer, 1, a, ExitRateLimited), ran(RoleReviewer, 1, b, ExitOK)},
	}
	if got, want := gateEntries(rec, 1), []runrec.LineupEntry{a, b}; !reflect.DeepEqual(got, want) {
		t.Errorf("round 1 entries %+v, want %+v", got, want)
	}
	if got, want := gateEntries(rec, 2), []runrec.LineupEntry{fixGateSonnet, a, b}; !reflect.DeepEqual(got, want) {
		t.Errorf("round 2 entries %+v, want %+v", got, want)
	}
	if got := currentEntry(rec, RoleGate, 1); got != 1 {
		t.Errorf("round 1 gate row %d, want the reviewer's row 1", got)
	}
	if got := currentEntry(rec, RoleGate, 2); got != 0 {
		t.Errorf("round 2 gate row %d, want the fix row 0", got)
	}
	rec.Roles = append(rec.Roles, ran(RoleGate, 1, b, ExitOK))
	if got := currentEntry(rec, RoleGate, 2); got != 0 {
		t.Errorf("round 2 gate row %d after a round 1 gate, want the fix row 0", got)
	}
	rec.Roles = append(rec.Roles, ran(RoleGate, 2, fixGateSonnet, ExitRateLimited))
	if got := currentEntry(rec, RoleGate, 2); got != 1 {
		t.Errorf("round 2 gate row %d after the fix row failed, want 1", got)
	}
	rec.ChainFrom = len(rec.Roles)
	if got := currentEntry(rec, RoleGate, 2); got != 0 {
		t.Errorf("round 2 gate row %d after ChainFrom, want the fix row 0", got)
	}
}

// With no gate-fix chain every gate runs as before this slice.
//
// ork:passes-on-base
func TestNoFixRowKeepsTodaysGate(t *testing.T) {
	h := fixGateLineup(newHarness(t))
	delete(h.cfg.Lineup, "gate-fix")
	failFirstGate(h, nil)
	requireState(t, h.start(), runrec.StateAwaitingApproval)
	requireGateRows(t, h, 1, fixGateOpus)
	requireGateRows(t, h, 2, fixGateOpus)
	if slices.Contains(entriesOf(h.runner.requests()), fixGateSonnet) {
		t.Errorf("a role ran on the fix row: %v", h.runner.roles())
	}
}
