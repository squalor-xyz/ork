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

	"github.com/squalor-xyz/ork/internal/clitest"
	"github.com/squalor-xyz/ork/internal/runrec"
)

// A sliver that is not the last of its chain is accepted at its gate with no
// owner stop. It runs its finish step and the ledger close, is committed, and
// does not land: the next sliver then starts on a clean tree (S62).
func TestMidSliverIsFinishedAndCommittedAtItsGate(t *testing.T) {
	h := newHarness(t)
	h.cfg.Parent, h.cfg.Chain, h.cfg.SliverIndex, h.cfg.SliverCount = "S00", "chain-1", 1, 2
	e := h.start()
	rec := requireState(t, e, runrec.StateCommitted)
	if rec.Commit == nil || rec.Commit.Title != gitTitle || len(rec.Approvals) != 1 || !rec.LandedAt.IsZero() {
		t.Fatalf("a mid sliver was not finished and committed: commit %+v, approvals %+v, landed %v", rec.Commit, rec.Approvals, rec.LandedAt)
	}
	for _, c := range h.fake.CallsTo("slicer") {
		if len(c.Args) > 0 && c.Args[0] == "land" {
			t.Fatalf("a mid sliver landed: %v", c.Args)
		}
	}
	reqs := h.runner.requests()
	fin := reqs[len(reqs)-1]
	if fin.Role != RoleImplementer || !strings.Contains(finishSection(t, fin.Brief), "no owner stop") {
		t.Errorf("the finish step did not run for the mid sliver: %+v", fin)
	}
	if end := h.calls("slicer", "relay-run", "end"); len(end) != 1 {
		t.Errorf("the ledger run was not ended once: %v", end)
	}
	var order []string
	for _, c := range h.fake.Calls() {
		switch {
		case c.Tool == "git" && len(c.Args) > 3 && c.Args[2] == "commit":
			order = append(order, "commit")
		case c.Tool == "slicer" && len(c.Args) > 2 && c.Args[0] == "relay-run" && c.Args[1] == "end":
			order = append(order, "end")
		}
	}
	if strings.Join(order, ",") != "end,commit" {
		t.Errorf("order %v, want the finish and ledger close before the commit", order)
	}
}

// The last sliver of a chain waits for the owner, as a slice does.
func TestLastSliverWaitsForTheOwner(t *testing.T) {
	h := newHarness(t)
	h.cfg.Parent, h.cfg.Chain, h.cfg.SliverIndex, h.cfg.SliverCount = "S00", "chain-1", 2, 2
	requireState(t, h.start(), runrec.StateAwaitingApproval)
}

// Only the last sliver of a chain lands the parent. A lone sliver lands its
// own item on the parent's branch.
func TestOnlyTheLastSliverLandsTheParent(t *testing.T) {
	for _, tc := range []struct {
		name, chain string
		index       int
		want        string
	}{
		{"lone", "", 0, "land " + item + " --branch " + item},
		{"last", "chain-1", 2, "land S00 --branch " + item},
	} {
		t.Run(tc.name, func(t *testing.T) {
			env := newLandEnv(t)
			count := 0
			if tc.chain != "" {
				count = 2
			}
			if err := env.run.Update(func(r *runrec.Record) {
				r.Parent, r.Chain, r.SliverIndex, r.SliverCount = "S00", tc.chain, tc.index, count
			}); err != nil {
				t.Fatal(err)
			}
			if err := env.e.Approve(context.Background()); err != nil {
				t.Fatal(err)
			}
			if rec := env.e.Snapshot(); rec.State != runrec.StateCommitted || rec.LandedAt.IsZero() {
				t.Fatalf("did not land: %+v", rec)
			}
			slicer := env.log("slicer.log")
			land := indexOf(slicer, "land ")
			if land < 0 || !strings.HasPrefix(slicer[land], tc.want+" ") {
				t.Fatalf("land call %q, want it to start with %q", slicer[max(land, 0):], tc.want)
			}
		})
	}
}

// sliverReport is the whole gate report ork writes for a mid sliver of a
// batched chain (adj 1064).
const sliverReport = "VERDICT: PASS\n\n" +
	"ork passed this sliver's gate in code because it is a mid sliver of a batched chain (adj 1064): the round check and the sliver's Check rows passed, and the chain's last sliver runs one review and one gate on the combined diff.\n\n" +
	"Tests: relied on ork round results\n\n" +
	"## Owner needed\n\nnone\n"

// sliverOf makes the harness run sliver index of the two of chain-1.
func sliverOf(h *harness, index int) {
	h.cfg.Parent, h.cfg.Chain, h.cfg.SliverIndex, h.cfg.SliverCount = "S00", "chain-1", index, 2
}

// midSliverHarness is sliver 1 of 2 with Check rows, a Files section that names
// a TUI path, and UI and architect rows, so that any of those roles would run.
func midSliverHarness(t *testing.T) *harness {
	t.Helper()
	h := inCodeHarness(t, withShow(inCodeSliceJSON("", `{"heading":"Files","body":"- `+"`internal/tui/model.go`"+`"},`)))
	sliverOf(h, 1)
	h.cfg.Lineup[RoleUI] = []runrec.LineupEntry{{Vendor: "claude", Model: "opus", Effort: "medium"}}
	h.cfg.Lineup[RoleArchitect] = []runrec.LineupEntry{{Vendor: "claude", Model: "opus", Effort: "high"}}
	return h
}

// requireImplementerOnly fails when any role but the implementer was started.
func requireImplementerOnly(t *testing.T, h *harness) {
	t.Helper()
	for _, req := range h.runner.requests() {
		if req.Role != RoleImplementer {
			t.Errorf("a mid sliver of a batched chain ran %s-%d", req.Role, req.Round)
		}
	}
}

// adj 1064: a mid sliver runs the code checks only, and ork passes its gate.
func TestBatchedMidSliverRunsNoReviewOrGateRole(t *testing.T) {
	h := midSliverHarness(t)
	rec := requireState(t, h.start(), runrec.StateCommitted)
	if rec.Commit == nil || !rec.LandedAt.IsZero() {
		t.Fatalf("commit %+v, landed %v; want committed and not landed", rec.Commit, rec.LandedAt)
	}
	requireImplementerOnly(t, h)
	gates := gateRecords(rec)
	if len(gates) != 1 || gates[0].Vendor != "ork" || gates[0].Model != "in-code" || gates[0].Report != "gate-1.md" {
		t.Fatalf("gate records %+v, want one in-code record with gate-1.md", gates)
	}
	if got := h.readReport(rec, "gate-1.md"); got != sliverReport {
		t.Errorf("gate-1.md:\n%q\nwant:\n%q", got, sliverReport)
	}
	if rec.Card == nil || !rec.Card.GateInCode {
		t.Errorf("card %+v, want gate in code", rec.Card)
	}
	if !slices.ContainsFunc(rec.Checks, func(c runrec.CheckRecord) bool { return c.Slice && strings.HasPrefix(c.Log, "slice-checks") }) {
		t.Errorf("no slice-checks log in %+v", rec.Checks)
	}
	if !slices.ContainsFunc(rec.Checks, func(c runrec.CheckRecord) bool { return !c.Slice && c.OK && strings.HasPrefix(c.Log, "checks") }) {
		t.Errorf("no round check in %+v", rec.Checks)
	}
}

// adj 1064: a red round check on a mid sliver still gets its fix round, and the
// in-code report is that round's.
func TestBatchedMidSliverFixesARedCheck(t *testing.T) {
	h := midSliverHarness(t)
	// Red twice, so that a rerun of a flake does not turn it green.
	h.checks.outputs = []CheckOutput{{OK: false, Output: "FAIL\n"}, {OK: false, Output: "FAIL\n"}, {OK: true}}
	rec := requireState(t, h.start(), runrec.StateCommitted)
	requireImplementerOnly(t, h)
	reqs := h.runner.requests()
	if len(reqs) < 2 || reqs[1].Round != 2 || !strings.Contains(reqs[1].Brief, "This is fix round 1.") {
		t.Fatalf("role rounds %v, want an implementer fix round 2", h.runner.roles())
	}
	gates := gateRecords(rec)
	if len(gates) != 1 || gates[0].Round != 2 || gates[0].Report != "gate-2.md" {
		t.Fatalf("gate records %+v, want one for round 2 with gate-2.md", gates)
	}
	if got := h.readReport(rec, "gate-2.md"); got != sliverReport {
		t.Errorf("gate-2.md:\n%q", got)
	}
}

// A red Check row still sends a mid sliver back to the implementer (S1590
// step 4).
func TestBatchedMidSliverRedCheckRowGoesBack(t *testing.T) {
	h := midSliverHarness(t)
	// The `slicer check` row; the other row reuses the round check's result.
	writeCheckTool(t, h.W, "slicer", "exit 1")
	rec := h.start().Snapshot()
	requireImplementerOnly(t, h)
	if got := h.runner.roles(); !slices.Contains(got, "implementer-2") {
		t.Fatalf("role rounds %v, want an implementer fix round", got)
	}
	if rec.State != runrec.StatePaused || len(gateRecords(rec)) != 0 {
		t.Fatalf("state %s, gates %+v; want a pause on the red row with no gate", rec.State, gateRecords(rec))
	}
}

// A missing changelog entry still sends a mid sliver back to the implementer
// (S1590 step 4).
func TestBatchedMidSliverMissingChangelogEntryGoesBack(t *testing.T) {
	h := entryHarness(t, clitest.Reply{Stdout: entryFolderOn})
	sliverOf(h, 1)
	rec := h.start().Snapshot()
	requireImplementerOnly(t, h)
	if rec.State != runrec.StatePaused || len(changelogEntryFiles(t, h, rec)) == 0 || len(gateRecords(rec)) != 0 {
		t.Fatalf("state %s, entry files %v, gates %+v; want a pause on the missing entry with no gate", rec.State, changelogEntryFiles(t, h, rec), gateRecords(rec))
	}
}

// A mid sliver's gate that was paused goes on with the gate role (S1590
// step 4).
func TestBatchedMidSliverPausedGateRunsTheRole(t *testing.T) {
	h := midSliverHarness(t)
	e, err := New(context.Background(), h.deps, h.cfg)
	if err != nil {
		t.Fatal(err)
	}
	// A directory in the place of the report makes the in-code gate fail.
	report := filepath.Join(h.store.RunDir(e.Snapshot().ID), "gate-1.md")
	if err := os.Mkdir(report, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := e.Run(context.Background()); err != nil {
		t.Fatal(err)
	}
	if rec := requireState(t, e, runrec.StatePaused); !strings.HasPrefix(rec.Pending.Reason, "gate in code: ") {
		t.Fatalf("pause reason %q", rec.Pending.Reason)
	}
	if err := os.Remove(report); err != nil {
		t.Fatal(err)
	}
	if err := e.Retry(context.Background()); err != nil {
		t.Fatal(err)
	}
	requireState(t, e, runrec.StateCommitted)
	if !slices.ContainsFunc(h.runner.requests(), func(r Request) bool { return r.Role == RoleGate }) {
		t.Errorf("role rounds %v, want the gate role after the pause", h.runner.roles())
	}
}

// adj 1066: --review-each-sliver keeps the review and gate of each sliver.
func TestReviewEachSliverKeepsTheReview(t *testing.T) {
	h := newHarness(t)
	sliverOf(h, 1)
	h.cfg.ReviewEachSliver = true
	rec := requireState(t, h.start(), runrec.StateCommitted)
	if !rec.ReviewEachSliver {
		t.Error("the record does not keep ReviewEachSliver")
	}
	want := []string{"implementer-1", "reviewer-1", "gate-1"}
	if got := h.runner.roles(); len(got) < 3 || !reflect.DeepEqual(got[:3], want) {
		t.Fatalf("role rounds %v, want %v and the finish step", got, want)
	}
	if rec.Card == nil || rec.Card.GateInCode {
		t.Errorf("card %+v, want the model gate", rec.Card)
	}
}

// listChildren answers the list of S00's children as slicer does: finished
// slivers are listed only with --all.
func listChildren(all string) func(*harnessOpts) {
	return func(o *harnessOpts) {
		o.routesFor = func(P, W string) []clitest.Route {
			return []clitest.Route{
				{Tool: "slicer", Args: []string{"list", "--parent", "S00", "--all", "--json", "--lean", "--root", W}, Stdout: all},
				{Tool: "slicer", Args: []string{"list", "--parent", "S00"}, Prefix: true, Stdout: `[]`},
			}
		}
	}
}

// chainChildren is the chain of a finished sliver S01, the run's own item, a
// retired sliver S03 and a sliver S05 that is not done. S05, not S04, because
// item is S04 and earlierSlivers drops every child with the run's own ID.
var chainChildren = listChildren(`[{"id":"S01","title":"First half","status":"done"},{"id":"` + item + `","title":"Second half","status":"started"},{"id":"S03","title":"Dropped part","status":"retired"},{"id":"S05","title":"Filed later","status":"open"}]`)

// roleBrief is the brief of the first request of role.
func roleBrief(t *testing.T, h *harness, role string) string {
	t.Helper()
	for _, req := range h.runner.requests() {
		if req.Role == role {
			return req.Brief
		}
	}
	t.Fatalf("no %s request in %v", role, h.runner.roles())
	return ""
}

// adj 1064: the last sliver's reviewer and gate are told that the diff holds
// every sliver of the chain.
func TestBatchedLastSliverReviewsTheChain(t *testing.T) {
	h := newHarness(t, chainChildren)
	sliverOf(h, 2)
	requireState(t, h.start(), runrec.StateAwaitingApproval)
	for _, role := range []string{RoleReviewer, RoleGate} {
		section, _ := briefSection(roleBrief(t, h, role), "Sliver chain")
		for _, want := range []string{"sliver 2 of 2 of S00", "- S01: First half (done)\n", "- S05: Filed later (open)\n", "Only a sliver marked done was committed on this branch", "adj 1064", "holds every sliver", "slicer show ID"} {
			if !strings.Contains(section, want) {
				t.Errorf("%s Sliver chain section lacks %q:\n%s", role, want, section)
			}
		}
		if strings.Contains(section, "The earlier slivers were committed") {
			t.Errorf("%s Sliver chain section still says every earlier sliver was committed:\n%s", role, section)
		}
		if strings.Contains(section, "Second half") || strings.Contains(section, "S03") {
			t.Errorf("%s Sliver chain section lists its own or a retired sliver as earlier:\n%s", role, section)
		}
	}
	if brief := roleBrief(t, h, RoleImplementer); strings.Contains(brief, "## Sliver chain") {
		t.Error("the implementer brief has a Sliver chain section")
	}

	each := newHarness(t, chainChildren)
	sliverOf(each, 2)
	each.cfg.ReviewEachSliver = true
	requireState(t, each.start(), runrec.StateAwaitingApproval)
	for _, role := range []string{RoleReviewer, RoleGate} {
		if strings.Contains(roleBrief(t, each, role), "## Sliver chain") {
			t.Errorf("with ReviewEachSliver the %s brief has a Sliver chain section", role)
		}
	}
}

// A sliver list that cannot be read does not pause the run: the section names
// the error and still says what the diff holds (S1590 step 5).
func TestBatchedLastSliverListErrorDoesNotPause(t *testing.T) {
	h := newHarness(t, func(o *harnessOpts) {
		o.routes = append(o.routes, clitest.Route{Tool: "slicer", Args: []string{"list", "--parent", "S00"}, Prefix: true, Stderr: "no such parent", Exit: 1})
	})
	sliverOf(h, 2)
	requireState(t, h.start(), runrec.StateAwaitingApproval)
	for _, role := range []string{RoleReviewer, RoleGate} {
		section, _ := briefSection(roleBrief(t, h, role), "Sliver chain")
		for _, want := range []string{"no such parent", "holds every sliver"} {
			if !strings.Contains(section, want) {
				t.Errorf("%s Sliver chain section lacks %q:\n%s", role, want, section)
			}
		}
	}
}

// The Sliver chain section names each earlier sliver's slicer status, and says
// what an empty status means (S1604).
func TestSliverChainSectionNamesAMissingStatus(t *testing.T) {
	h := newHarness(t, listChildren(`[{"id":"S01","title":"First half","status":""},{"id":"`+item+`","title":"Second half","status":"started"}]`))
	sliverOf(h, 2)
	requireState(t, h.start(), runrec.StateAwaitingApproval)
	section, _ := briefSection(roleBrief(t, h, RoleReviewer), "Sliver chain")
	if !strings.Contains(section, "- S01: First half (status unknown)\n") {
		t.Errorf("Sliver chain section does not name the missing status:\n%s", section)
	}
}

// adj 1065: a failing combined gate runs one fix round on the whole branch,
// then the reviewer and the gate again. A later fix round that no gate FAIL
// caused goes to the gate, as before.
func TestBatchedLastSliverGateFailRunsOneFixRound(t *testing.T) {
	h := newHarness(t, chainChildren)
	sliverOf(h, 2)
	h.runner.script = func(req Request, n int) (Result, error) {
		if req.Role == RoleGate && req.Round == 1 {
			return Result{Exit: ExitOK, Session: "sess-gate", Report: gateFail}, nil
		}
		return Result{}, nil
	}
	e := h.start()
	requireState(t, e, runrec.StateAwaitingApproval)
	want := []string{"implementer-1", "reviewer-1", "gate-1", "implementer-2", "reviewer-2", "gate-2"}
	if got := h.runner.roles(); !reflect.DeepEqual(got, want) {
		t.Fatalf("role rounds %v, want %v", got, want)
	}
	if fix := h.runner.requests()[3].Brief; !strings.Contains(fix, "engine.go:10 missing nil check") {
		t.Errorf("the fix round lacks the gate's finding:\n%s", fix)
	}
	if err := e.Fix(context.Background(), "Rename the flag."); err != nil {
		t.Fatal(err)
	}
	requireState(t, e, runrec.StateAwaitingApproval)
	want = append(want, "implementer-3", "gate-3")
	if got := h.runner.roles(); !reflect.DeepEqual(got, want) {
		t.Fatalf("after the owner fix, role rounds %v, want %v", got, want)
	}
}

// A red check in the fix round of a gate FAIL does not lose the re-review.
func TestBatchedLastSliverReviewsAgainAfterARedFixRound(t *testing.T) {
	h := newHarness(t, chainChildren)
	sliverOf(h, 2)
	// Round 1 is green, round 2 is red twice, round 3 is green.
	h.checks.outputs = []CheckOutput{{OK: true}, {OK: false, Output: "FAIL\n"}, {OK: false, Output: "FAIL\n"}, {OK: true}}
	h.runner.script = func(req Request, n int) (Result, error) {
		if req.Role == RoleGate && req.Round == 1 {
			return Result{Exit: ExitOK, Session: "sess-gate", Report: gateFail}, nil
		}
		return Result{}, nil
	}
	requireState(t, h.start(), runrec.StateAwaitingApproval)
	want := []string{"implementer-1", "reviewer-1", "gate-1", "implementer-2", "implementer-3", "reviewer-3", "gate-3"}
	if got := h.runner.roles(); !reflect.DeepEqual(got, want) {
		t.Fatalf("role rounds %v, want %v", got, want)
	}
}

// adj 1065: the re-review answers the gate FAIL. Its own fix findings take the
// usual fix round and then the gate, with no further review.
func TestBatchedLastSliverReReviewFindingsGoToTheGate(t *testing.T) {
	h := newHarness(t, chainChildren)
	sliverOf(h, 2)
	h.runner.script = func(req Request, n int) (Result, error) {
		switch {
		case req.Role == RoleGate && req.Round == 1:
			return Result{Exit: ExitOK, Session: "sess-gate", Report: gateFail}, nil
		case req.Role == RoleReviewer && req.Round == 2:
			return Result{Exit: ExitOK, Session: "sess-reviewer", Report: findingsReview("1. run.go:10 crashes on nil.")}, nil
		}
		return Result{}, nil
	}
	requireState(t, h.start(), runrec.StateAwaitingApproval)
	want := []string{"implementer-1", "reviewer-1", "gate-1", "implementer-2", "reviewer-2", "implementer-3", "gate-3"}
	if got := h.runner.roles(); !reflect.DeepEqual(got, want) {
		t.Fatalf("role rounds %v, want %v", got, want)
	}
}

// adj 1065: a stop and resume restarts the implementer's vendor chain, so the
// resumed gate has no implementer record to mark. Its FAIL still brings the
// re-review.
func TestBatchedLastSliverGateFailAfterAResumeIsReviewedAgain(t *testing.T) {
	h := resumeHarness(t)
	h.mkWorktree()
	sliverOf(h, 2)
	h.runner.script = func(req Request, n int) (Result, error) {
		switch {
		case req.Role == RoleGate && req.Round == 1:
			return Result{Exit: ExitOK, Session: "sess-gate", Report: "no verdict here"}, nil
		case req.Role == RoleGate && req.Round == 2:
			return Result{Exit: ExitOK, Session: "sess-gate", Report: gateFail}, nil
		}
		return Result{}, nil
	}
	e := h.start()
	if rec := requireState(t, e, runrec.StatePaused); rec.Pending.State != runrec.StateGate {
		t.Fatalf("pending %+v, want a gate pause", rec.Pending)
	}
	if err := e.Stop(context.Background(), "look at the gate"); err != nil {
		t.Fatal(err)
	}
	resumed, err := h.resume(e.Snapshot().ID, h.proj, "", 3)
	if err != nil {
		t.Fatalf("resume: %v", err)
	}
	requireState(t, resumed, runrec.StateAwaitingApproval)
	want := []string{"implementer-1", "reviewer-1", "gate-1", "gate-1", "gate-2", "implementer-3", "reviewer-3", "gate-3"}
	if got := h.runner.roles(); !reflect.DeepEqual(got, want) {
		t.Fatalf("role rounds %v, want %v", got, want)
	}
}

// adj 1065: a re-review that did not finish is not a review. A run stopped
// there and resumed is reviewed before its next gate.
func TestBatchedLastSliverStoppedReReviewRunsAgain(t *testing.T) {
	h := resumeHarness(t)
	h.mkWorktree()
	sliverOf(h, 2)
	h.runner.script = func(req Request, n int) (Result, error) {
		switch {
		case req.Role == RoleGate && req.Round == 1:
			return Result{Exit: ExitOK, Session: "sess-gate", Report: gateFail}, nil
		case req.Role == RoleReviewer && req.Round == 2:
			return Result{Exit: ExitError, Session: "sess-reviewer"}, nil
		}
		return Result{}, nil
	}
	e := h.start()
	// The only reviewer row failed, so the run stopped.
	requireState(t, e, runrec.StateStopped)
	before := len(h.runner.roles())
	resumed, err := h.resume(e.Snapshot().ID, h.proj, "", 3)
	if err != nil {
		t.Fatalf("resume: %v", err)
	}
	requireState(t, resumed, runrec.StateAwaitingApproval)
	want := []string{"reviewer-3", "gate-3"}
	if got := h.runner.roles()[before:]; !reflect.DeepEqual(got, want) {
		t.Fatalf("roles after the resume %v, want %v", got, want)
	}
}

// The UI pass cannot be chosen without the earlier slivers, so a list that
// cannot be read pauses the review, as a slice that cannot be shown does (S1590
// step 6).
func TestBatchedLastSliverUIListErrorPauses(t *testing.T) {
	h := newHarness(t, func(o *harnessOpts) {
		o.routes = append(o.routes, clitest.Route{Tool: "slicer", Args: []string{"list", "--parent", "S00"}, Prefix: true, Stderr: "no such parent", Exit: 1})
	})
	h.cfg.Lineup[RoleUI] = []runrec.LineupEntry{{Vendor: "claude", Model: "opus", Effort: "medium"}}
	sliverOf(h, 2)
	rec := requireState(t, h.start(), runrec.StatePaused)
	if rec.Pending == nil || rec.Pending.State != runrec.StateReview || !strings.Contains(rec.Pending.Reason, "no such parent") {
		t.Fatalf("pending %+v, want a review pause that names the list error", rec.Pending)
	}
}

// adj 1064: the UI pass of the last sliver covers the whole chain.
func TestBatchedLastSliverUIPassReadsEverySliver(t *testing.T) {
	const tuiFile, engineFile = "- `internal/tui/model.go`", "- `internal/engine/round.go`"
	for _, tc := range []struct {
		name       string
		each       bool
		first, own string
		ui         int
	}{
		{"batched", false, tuiFile, engineFile, 1},
		{"batched with no UI sliver", false, engineFile, engineFile, 0},
		{"each sliver reviewed", true, tuiFile, engineFile, 0},
		{"each sliver reviewed, UI in this one", true, engineFile, tuiFile, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := newHarness(t, func(o *harnessOpts) {
				o.routes = append(o.routes,
					clitest.Route{Tool: "slicer", Args: []string{"show", "S01"}, Prefix: true, Stdout: uiSliceJSON(tc.first)},
					clitest.Route{Tool: "slicer", Args: []string{"show", item}, Prefix: true, Stdout: uiSliceJSON(tc.own)},
					clitest.Route{Tool: "slicer", Args: []string{"show", "S05"}, Prefix: true, Stdout: uiSliceJSON("")})
			}, chainChildren, func(o *harnessOpts) {
				chain := o.routesFor
				o.routesFor = func(P, W string) []clitest.Route {
					return append(baseOverlayRoutes(W, "internal/tui/model.go\x00", "", chain(P, W)...),
						clitest.Route{Tool: "git", Args: []string{"-C", P, "symbolic-ref", "--short", "HEAD"}, Stdout: "main\n"})
				}
			})
			h.cfg.Lineup[RoleUI] = []runrec.LineupEntry{{Vendor: "claude", Model: "opus", Effort: "medium"}}
			sliverOf(h, 2)
			h.cfg.ReviewEachSliver = tc.each
			requireState(t, h.start(), runrec.StateAwaitingApproval)
			_, brief, runs := briefsOf(h)
			if runs != tc.ui {
				t.Fatalf("%d UI rounds, want %d (%v)", runs, tc.ui, h.runner.roles())
			}
			if runs == 0 {
				return
			}
			// git status and git diff show only the last sliver's work.
			for title, want := range map[string]string{"Diff base": "git diff base", "Sliver chain": "- S01: First half (done)\n"} {
				section, found := briefSection(brief, title)
				switch {
				case tc.each && found:
					t.Errorf("with ReviewEachSliver the UI brief has a %s section", title)
				case !tc.each && !strings.Contains(section, want):
					t.Errorf("UI brief %s section lacks %q:\n%s", title, want, section)
				}
			}
		})
	}
}

// The CLI fixtures the UI pass is told about come from every sliver's Files, in
// chain order, each path once (S1590 step 6).
func TestBatchedLastSliverCLIPathsAreTheUnionOfTheChain(t *testing.T) {
	h := newHarness(t, func(o *harnessOpts) {
		o.routes = append(o.routes,
			clitest.Route{Tool: "slicer", Args: []string{"show", "S01"}, Prefix: true, Stdout: uiSliceJSON("- `internal/cli/run.go`\n- `internal/cli/wave.go`")},
			clitest.Route{Tool: "slicer", Args: []string{"show", "S02"}, Prefix: true, Stdout: uiSliceJSON("- `internal/engine/round.go`")},
			clitest.Route{Tool: "slicer", Args: []string{"show", item}, Prefix: true, Stdout: uiSliceJSON("- `internal/cli/show.go`\n- `internal/cli/run.go`")})
	}, listChildren(`[{"id":"S01","title":"One","status":"done"},{"id":"S02","title":"Two","status":"done"},{"id":"`+item+`","title":"Three","status":"started"}]`))
	h.cfg.Parent, h.cfg.Chain, h.cfg.SliverIndex, h.cfg.SliverCount = "S00", "chain-1", 3, 3
	e, err := New(context.Background(), h.deps, h.cfg)
	if err != nil {
		t.Fatal(err)
	}
	rec := e.Snapshot()
	ui, paths, err := e.touchesUI(context.Background(), rec)
	want := []string{"internal/cli/run.go", "internal/cli/wave.go", "internal/cli/show.go"}
	if err != nil || !ui || !reflect.DeepEqual(paths, want) {
		t.Fatalf("ui %t, paths %v, err %v; want true and %v", ui, paths, err, want)
	}
}

// A sliver run on its own has no chain, and a chain of one sliver has nothing
// before it, so neither is batched.
//
// ork:passes-on-base
func TestLoneSliverIsUnchanged(t *testing.T) {
	for _, chain := range []string{"", "chain-1"} {
		h := newHarness(t, chainChildren)
		h.cfg.Parent, h.cfg.Chain = "S00", chain
		if chain != "" {
			h.cfg.SliverIndex, h.cfg.SliverCount = 1, 1
		}
		requireState(t, h.start(), runrec.StateAwaitingApproval)
		want := []string{"implementer-1", "reviewer-1", "gate-1"}
		if got := h.runner.roles(); !reflect.DeepEqual(got, want) {
			t.Fatalf("chain %q: role rounds %v, want %v", chain, got, want)
		}
		for _, role := range []string{RoleReviewer, RoleGate} {
			if strings.Contains(roleBrief(t, h, role), "## Sliver chain") {
				t.Errorf("chain %q: the %s brief has a Sliver chain section", chain, role)
			}
		}
	}
}
