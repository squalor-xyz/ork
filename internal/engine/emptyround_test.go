// SPDX-License-Identifier: GPL-3.0-or-later

package engine

import (
	"context"
	"fmt"
	"reflect"
	"strings"
	"testing"

	"github.com/squalor-xyz/ork/internal/clitest"
	"github.com/squalor-xyz/ork/internal/runrec"
)

// emptyRoundLineText is the one line the implementer gets back for an empty
// round (S1452).
const emptyRoundLineText = "the implementer round changed no file outside .slicer/, decisions/ and landed-changed/ against the base; no check, review or gate ran."

// emptyRoundHarness answers the branch's changes against the merge base with
// the changed paths only, and no untracked file (S1452).
func emptyRoundHarness(t *testing.T, changed ...string) *harness {
	t.Helper()
	return newHarness(t, func(o *harnessOpts) {
		o.routesFor = func(P, W string) []clitest.Route {
			return []clitest.Route{
				{Tool: "git", Args: []string{"-C", W, "merge-base", "main", "HEAD"}, Stdout: "base\n"},
				diffRouteExact(W, "base", changed...),
				{Tool: "git", Args: []string{"-C", W, "ls-files", "--others", "--exclude-standard", "-z", "--full-name"}},
			}
		}
	})
}

// An implementer round whose branch changed only tracking files runs no check
// and starts no reviewer. The next implementer round gets the one-line log
// (S1452).
func TestEmptyRoundSkipsChecksAndReview(t *testing.T) {
	h := emptyRoundHarness(t, ".slicer/index.json", "landed-changed/S04.md")
	rec := h.start().Snapshot()
	if n := len(h.checks.calls); n != 0 {
		t.Fatalf("the round check ran %d times; want none for an empty round", n)
	}
	var implementer []Request
	for _, req := range h.runner.requests() {
		if req.Role == RoleImplementer {
			implementer = append(implementer, req)
			continue
		}
		t.Errorf("%s round started after an empty round", req.Role)
	}
	if len(implementer) < 2 {
		t.Fatalf("implementer ran %d times; want a second round with the feedback", len(implementer))
	}
	if !strings.Contains(implementer[1].Brief, "Checks failed") || !strings.Contains(implementer[1].Brief, emptyRoundLineText) {
		t.Errorf("second implementer brief lacks the empty round feedback:\n%s", implementer[1].Brief)
	}
	if log := h.readReport(rec, "checks-1.log"); !strings.Contains(log, emptyRoundLineText) {
		t.Errorf("checks-1.log = %q; want the empty round line", log)
	}
	found := false
	for _, c := range rec.Checks {
		if c.Round != 1 {
			continue
		}
		found = true
		if c.OK || c.Log != "checks-1.log" {
			t.Errorf("round 1 check record = %+v; want OK false and Log checks-1.log", c)
		}
	}
	if !found {
		t.Errorf("no check record for round 1: %+v", rec.Checks)
	}
}

// Two empty rounds in a row have the same tree and the same log, so the run
// pauses for the owner as a round with no progress does (S1452).
func TestEmptyRoundTwiceAsksTheOwner(t *testing.T) {
	h := emptyRoundHarness(t, ".slicer/index.json", "landed-changed/S04.md")
	rec := h.start().Snapshot()
	if rec.Pending == nil {
		t.Fatalf("run is not paused; state %q", rec.State)
	}
	if rec.Pending.Kind != runrec.PendingRounds {
		t.Fatalf("pending kind = %q (reason %q); want %q", rec.Pending.Kind, rec.Pending.Reason, runrec.PendingRounds)
	}
	if !strings.Contains(rec.Pending.Reason, "no change in the worktree") {
		t.Errorf("pending reason = %q; want the no-progress reason", rec.Pending.Reason)
	}
	var trees []string
	for _, r := range rec.Roles {
		if r.Role == RoleImplementer {
			trees = append(trees, r.TreeSHA256)
		}
	}
	if len(trees) != 2 || trees[0] == "" || trees[0] != trees[1] {
		t.Errorf("implementer tree fingerprints = %q; want two equal, non-empty", trees)
	}
	for _, req := range h.runner.requests() {
		if req.Role != RoleImplementer {
			t.Errorf("%s round started after an empty round", req.Role)
		}
	}
}

// Two empty rounds still pause when tracking files changed between them: the
// tree fingerprint differs each round, but neither round changed a product
// file (S1452).
func TestEmptyRoundTwiceWithTrackingChangesAsksTheOwner(t *testing.T) {
	var replies []clitest.Reply
	for i := range 20 {
		replies = append(replies, clitest.Reply{Stdout: fmt.Sprintf("tracking change %d\n", i)})
	}
	h := newHarness(t, func(o *harnessOpts) {
		o.routesFor = func(P, W string) []clitest.Route {
			return []clitest.Route{
				{Tool: "git", Args: []string{"-C", W, "merge-base", "main", "HEAD"}, Stdout: "base\n"},
				diffRouteExact(W, "base", ".slicer/index.json", "landed-changed/S04.md"),
				{Tool: "git", Args: []string{"-C", W, "ls-files", "--others", "--exclude-standard", "-z", "--full-name"}},
				{Tool: "git", Args: []string{"-C", W, "diff", "HEAD", "--binary", "--no-ext-diff"}, Seq: replies},
				{Tool: "git", Args: []string{"-C", W, "ls-files", "--others", "--exclude-standard", "-z"}},
			}
		}
	})
	rec := h.start().Snapshot()
	if rec.Pending == nil {
		t.Fatalf("run is not paused; state %q, roles %v", rec.State, h.runner.roles())
	}
	if rec.Pending.Kind != runrec.PendingRounds || !strings.Contains(rec.Pending.Reason, "no change in the worktree") {
		t.Errorf("pending = %q (reason %q); want the no-progress pause", rec.Pending.Kind, rec.Pending.Reason)
	}
	if got, want := h.runner.roles(), []string{"implementer-1", "implementer-2"}; !reflect.DeepEqual(got, want) {
		t.Errorf("role rounds %v, want %v", got, want)
	}
	var trees []string
	for _, r := range rec.Roles {
		if r.Role == RoleImplementer {
			trees = append(trees, r.TreeSHA256)
		}
	}
	if len(trees) != 2 || trees[0] == "" || trees[0] == trees[1] {
		t.Errorf("implementer tree fingerprints = %q; want two different, non-empty", trees)
	}
	if n := len(h.checks.calls); n != 0 {
		t.Errorf("the round check ran %d times; want none for an empty round", n)
	}
}

// noProgress needs both rounds' implementer fingerprints and the same check
// log. Two empty rounds may differ in their fingerprint, but a round with no
// fingerprint, or a round that ran a check, does not count (S1452).
func TestNoProgressForEmptyRounds(t *testing.T) {
	impl := func(round int, tree string) runrec.RoleRecord {
		return runrec.RoleRecord{Role: RoleImplementer, Round: round, TreeSHA256: tree}
	}
	empty := func(round int) runrec.CheckRecord {
		return runrec.CheckRecord{Round: round, Command: emptyRoundCommand, Log: fmt.Sprintf("checks-%d.log", round), LogSHA256: "same"}
	}
	ran := empty(1)
	ran.Command = "go test ./..."
	for _, tc := range []struct {
		name string
		rec  runrec.Record
		want bool
	}{
		{"tracking changed between empty rounds", runrec.Record{Round: 2, Roles: []runrec.RoleRecord{impl(1, "a"), impl(2, "b")}, Checks: []runrec.CheckRecord{empty(1), empty(2)}}, true},
		{"same tree, empty rounds", runrec.Record{Round: 2, Roles: []runrec.RoleRecord{impl(1, "a"), impl(2, "a")}, Checks: []runrec.CheckRecord{empty(1), empty(2)}}, true},
		{"previous round has no fingerprint", runrec.Record{Round: 2, Roles: []runrec.RoleRecord{impl(2, "b")}, Checks: []runrec.CheckRecord{empty(1), empty(2)}}, false},
		{"previous round ran a check", runrec.Record{Round: 2, Roles: []runrec.RoleRecord{impl(1, "a"), impl(2, "b")}, Checks: []runrec.CheckRecord{ran, empty(2)}}, false},
		{"previous round has no check record", runrec.Record{Round: 2, Roles: []runrec.RoleRecord{impl(1, "a"), impl(2, "b")}, Checks: []runrec.CheckRecord{empty(2)}}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := noProgress(tc.rec); got != tc.want {
				t.Errorf("noProgress = %v, want %v", got, tc.want)
			}
		})
	}
}

// A round that changed a product, test or doc file is not empty, so
// emptyRound is false for it, and for nothing but tracking files it is true
// (S1452).
func TestTrackingOnlyRoundIsEmpty(t *testing.T) {
	tracking := []string{".slicer/x.json", "decisions/0001-x.md", "landed-changed/S04.md"}
	type testCase struct {
		name  string
		paths []string
		want  bool
	}
	cases := []testCase{{"nil", nil, true}}
	for _, p := range tracking {
		cases = append(cases, testCase{p, []string{p}, true})
		for _, src := range []string{"internal/x.go", "docs/guide.md"} {
			cases = append(cases, testCase{p + " with " + src, []string{p, src}, false})
		}
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := emptyRound(tc.paths); got != tc.want {
				t.Fatalf("emptyRound(%q) = %v, want %v", tc.paths, got, tc.want)
			}
		})
	}
}

// A failed git read keeps today's path: the round check runs and the reviewer
// starts (S1452).
// ork:passes-on-base
func TestEmptyRoundGitErrorKeepsTheChecks(t *testing.T) {
	h := newHarness(t)
	requireState(t, h.start(), runrec.StateAwaitingApproval)
	if len(h.checks.calls) == 0 {
		t.Fatal("the round check did not run after a failed git read")
	}
	reviewer := false
	for _, req := range h.runner.requests() {
		if req.Role == RoleReviewer {
			reviewer = true
		}
	}
	if !reviewer {
		t.Fatal("the reviewer did not start after a failed git read")
	}
}

// A slice flagged tracking-only runs its round check and review when its round
// changed only tracking files, so it can pass with no product change (S1786).
func TestTrackingOnlySliceRunsChecksAndReview(t *testing.T) {
	flagged := strings.Replace(sliceJSON(), `"status":"started"`, `"status":"started","fields":{"flags":["tracking-only"]}`, 1)
	h := newHarness(t, func(o *harnessOpts) {
		o.routesFor = func(P, W string) []clitest.Route {
			return []clitest.Route{
				{Tool: "git", Args: []string{"-C", W, "merge-base", "main", "HEAD"}, Stdout: "base\n"},
				diffRouteExact(W, "base", ".slicer/index.json", "landed-changed/S04.md"),
				{Tool: "git", Args: []string{"-C", W, "ls-files", "--others", "--exclude-standard", "-z", "--full-name"}},
				{Tool: "slicer", Args: []string{"show", item, "--json", "--lean", "--root", W}, Stdout: flagged},
			}
		}
	})
	rec := requireState(t, h.start(), runrec.StateAwaitingApproval)
	if n := len(h.checks.calls); n == 0 {
		t.Fatal("the round check did not run for a tracking-only slice")
	}
	reviewer := false
	for _, req := range h.runner.requests() {
		if req.Role == RoleReviewer {
			reviewer = true
		}
	}
	if !reviewer {
		t.Fatal("the reviewer did not start for a tracking-only slice")
	}
	for _, c := range rec.Checks {
		if log := h.readReport(rec, c.Log); strings.Contains(log, emptyRoundLineText) {
			t.Errorf("check log %s holds the empty round line; want the round check to run", c.Log)
		}
	}
}

// A failed slicer show read cannot show the tracking-only flag, so the slice
// counts as unflagged and its round keeps the empty-round path (S1786).
func TestTrackingOnlyFailedShowIsNotFlagged(t *testing.T) {
	h := newHarness(t, func(o *harnessOpts) {
		o.routesFor = func(P, W string) []clitest.Route {
			return []clitest.Route{
				{Tool: "slicer", Args: []string{"show", item, "--json", "--lean", "--root", W}, Exit: 1},
			}
		}
	})
	e, err := New(context.Background(), h.deps, h.cfg)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	if e.trackingOnly(context.Background(), runrec.Record{Worktree: h.W, Item: item}) {
		t.Fatal("trackingOnly = true after a failed show; want false")
	}
}
