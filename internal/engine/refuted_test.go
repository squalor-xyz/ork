// SPDX-License-Identifier: GPL-3.0-or-later

package engine

import (
	"context"
	"strings"
	"testing"

	"github.com/squalor-xyz/ork/internal/clitest"
	"github.com/squalor-xyz/ork/internal/runrec"
)

func refutedHarness(t *testing.T, changed ...string) *harness {
	t.Helper()
	h := newHarness(t, func(o *harnessOpts) {
		o.routesFor = func(P, W string) []clitest.Route {
			return []clitest.Route{
				{Tool: "git", Args: []string{"-C", W, "merge-base", "main", "HEAD"}, Stdout: "base\n"},
				diffRouteExact(W, "base", changed...),
				{Tool: "git", Args: []string{"-C", W, "ls-files", "--others", "--exclude-standard", "-z", "--full-name"}},
				{Tool: "slicer", Args: []string{"retire", item}, Prefix: true, Stdout: `{}`},
			}
		}
	})
	return h
}

func TestRefutedEmptyRoundRunsReviewer(t *testing.T) {
	h := refutedHarness(t)
	h.runner.script = func(req Request, n int) (Result, error) {
		res := defaultResult(req)
		if req.Role == RoleImplementer {
			res.Report = "Refuted: premise is false\n\n" + implReport
		}
		if req.Role == RoleReviewer {
			res.Report = "Refuted: verified\n\n" + cleanReview
		}
		return res, nil
	}
	h.start()
	if len(h.checks.calls) != 0 {
		t.Errorf("round checks ran for refuted claim")
	}
	for _, req := range h.runner.requests() {
		if req.Role == RoleReviewer {
			if !strings.Contains(req.Brief, "## Refuted claim") || !strings.Contains(req.Brief, "premise is false") {
				t.Errorf("reviewer brief lacks refuted claim")
			}
			return
		}
	}
	t.Fatal("reviewer did not run for refuted claim")
}

func TestRefutedAgreedRetiresSlice(t *testing.T) {
	h := refutedHarness(t)
	h.runner.script = func(req Request, n int) (Result, error) {
		res := defaultResult(req)
		if req.Role == RoleImplementer {
			res.Report = "Refuted: premise is false\n\n" + implReport
		}
		if req.Role == RoleReviewer {
			res.Report = "Refuted: verified reason\n\n" + cleanReview
		}
		return res, nil
	}
	rec := h.start().Snapshot()
	calls := h.calls("slicer", "retire", item)
	if len(calls) != 1 {
		t.Fatalf("retire calls = %d, want 1", len(calls))
	}
	args := strings.Join(calls[0], " ")
	if !strings.Contains(args, h.P) || !strings.Contains(args, rec.ID) || !strings.Contains(args, "verified reason") {
		t.Errorf("retire arguments = %q", args)
	}
	if rec.State != runrec.StateStopped || !strings.HasPrefix(rec.Reason, "retired: verified reason") {
		t.Errorf("state = %s, reason = %q", rec.State, rec.Reason)
	}
}

func TestRefutedDisagreedGoesBack(t *testing.T) {
	h := refutedHarness(t)
	h.runner.script = func(req Request, n int) (Result, error) {
		res := defaultResult(req)
		if req.Role == RoleImplementer && req.Round == 1 {
			res.Report = "Refuted: premise is false\n\n" + implReport
		}
		if req.Role == RoleReviewer {
			res.Report = findingsReview("[fix] The premise holds.\n\n[later] Defer this separate issue.")
		}
		return res, nil
	}
	h.start()
	if len(h.calls("slicer", "retire")) != 0 {
		t.Error("disagreement retired slice")
	}
	for _, req := range h.runner.requests() {
		if req.Role == RoleImplementer && req.Round == 2 {
			if !strings.Contains(req.Brief, "The premise holds.") {
				t.Error("implementer did not receive reviewer findings")
			}
			if strings.Contains(req.Brief, "Defer this separate issue.") {
				t.Error("implementer received later finding")
			}
			return
		}
	}
	t.Fatal("disagreement did not return to implementer")
}

func TestRefutedNeedsEmptyRound(t *testing.T) {
	h := refutedHarness(t, "internal/example.go")
	h.runner.script = func(req Request, n int) (Result, error) {
		res := defaultResult(req)
		if req.Role == RoleImplementer {
			res.Report = "Refuted: premise is false\n\n" + implReport
		}
		return res, nil
	}
	rec := h.start().Snapshot()
	if rec.Pending == nil || rec.Pending.Kind != runrec.PendingShape {
		t.Fatalf("pending = %+v, want shape error", rec.Pending)
	}
}

// ork:passes-on-base
func TestRefutedDisagreedWithoutFindingsGoesBack(t *testing.T) {
	h := refutedHarness(t)
	h.runner.script = func(req Request, n int) (Result, error) {
		res := defaultResult(req)
		if req.Role == RoleImplementer && req.Round == 1 {
			res.Report = "Refuted: premise is false\n\n" + implReport
		}
		return res, nil
	}
	h.start()
	for _, req := range h.runner.requests() {
		if req.Role == RoleImplementer && req.Round == 2 {
			return
		}
	}
	t.Fatal("disagreement without findings did not return to implementer")
}

func TestRefutedReportShape(t *testing.T) {
	for _, text := range []string{"Refuted:\n\n", "Refuted: one\nRefuted: two\n\n"} {
		if _, err := CheckReport(RoleImplementer, false, text+implReport); err == nil {
			t.Errorf("accepted malformed refuted line %q", text)
		}
	}
}

func TestRefutedRetireFailurePauses(t *testing.T) {
	h := newHarness(t, func(o *harnessOpts) {
		o.routesFor = func(P, W string) []clitest.Route {
			return []clitest.Route{
				{Tool: "git", Args: []string{"-C", W, "merge-base", "main", "HEAD"}, Stdout: "base\n"},
				diffRouteExact(W, "base"),
				{Tool: "git", Args: []string{"-C", W, "ls-files", "--others", "--exclude-standard", "-z", "--full-name"}},
				{Tool: "slicer", Args: []string{"retire", item}, Prefix: true, Exit: 1, Stderr: "retire failed"},
			}
		}
	})
	h.runner.script = func(req Request, n int) (Result, error) {
		res := defaultResult(req)
		if req.Role == RoleImplementer {
			res.Report = "Refuted: premise is false\n\n" + implReport
		}
		if req.Role == RoleReviewer {
			res.Report = "Refuted: verified\n\n" + cleanReview
		}
		return res, nil
	}
	rec := h.start().Snapshot()
	if rec.Pending == nil || !strings.Contains(rec.Pending.Reason, "retire failed") {
		t.Fatalf("pending = %+v, want retire failure", rec.Pending)
	}
}

// refutedQuestion is the owner question a reviewer asks about a refuted claim.
const refutedQuestion = "Question: Proceed on the refuted premise?\nOptions:\n1. proceed: keep the slice open\n2. close: retire the slice\nRecommend: 1 - the owner chose to proceed"

// answeredRefutedHarness runs a refuted claim whose reviewer asks the owner on
// its first attempt. The owner answers 1. The reviewer's second attempt writes
// later, and the run goes on from the answer.
func answeredRefutedHarness(t *testing.T, later string) (*harness, *Engine) {
	t.Helper()
	h := refutedHarness(t)
	reviews := 0
	h.runner.script = func(req Request, n int) (Result, error) {
		res := defaultResult(req)
		if req.Role == RoleImplementer {
			res.Report = "Refuted: premise is false\n\n" + implReport
		}
		if req.Role == RoleReviewer {
			reviews++
			switch reviews {
			case 1:
				res.Report = "Refuted: verified\n\n" + strings.Replace(cleanReview, ownerNone, "\n## Owner needed\n\n"+refutedQuestion+"\n", 1)
			case 2:
				res.Report = "Refuted: verified\n\n" + later
			}
		}
		return res, nil
	}
	e := h.start()
	requireState(t, e, runrec.StatePaused)
	if err := e.Answer(context.Background(), "1"); err != nil {
		t.Fatal(err)
	}
	return h, e
}

// reviewerRequests returns the requests the reviewer role received, in order.
func reviewerRequests(h *harness) []Request {
	var out []Request
	for _, req := range h.runner.requests() {
		if req.Role == RoleReviewer {
			out = append(out, req)
		}
	}
	return out
}

func TestRefutedAnsweredProceedDoesNotRetire(t *testing.T) {
	h, e := answeredRefutedHarness(t, findingsReview("[fix] Finish steps 2-7."))
	if calls := h.calls("slicer", "retire", item); len(calls) != 0 {
		t.Errorf("retire calls = %d after the owner answered proceed", len(calls))
	}
	rec := e.Snapshot()
	if strings.HasPrefix(rec.Reason, "retired:") {
		t.Errorf("run stopped as retired: %q", rec.Reason)
	}
	if rec.RefutedClaim != "" {
		t.Errorf("refuted claim = %q, want cleared", rec.RefutedClaim)
	}
	for _, req := range h.runner.requests() {
		if req.Role == RoleImplementer && req.Round == 2 {
			if !strings.Contains(req.Brief, "Finish steps 2-7.") {
				t.Error("implementer fix round lacks the reviewer finding")
			}
			return
		}
	}
	t.Fatal("owner proceed did not reach an implementer fix round")
}

func TestRefutedAnsweredRepeatedRefutedDoesNotRetire(t *testing.T) {
	h, e := answeredRefutedHarness(t, cleanReview)
	if calls := h.calls("slicer", "retire", item); len(calls) != 0 {
		t.Errorf("retire calls = %d after the owner answered proceed", len(calls))
	}
	if rec := e.Snapshot(); strings.HasPrefix(rec.Reason, "retired:") {
		t.Errorf("run stopped as retired: %q", rec.Reason)
	}
}

func TestRefutedAnsweredReviewBriefOmitsRefutedClaim(t *testing.T) {
	h, _ := answeredRefutedHarness(t, cleanReview)
	reviewers := reviewerRequests(h)
	if len(reviewers) < 2 {
		t.Fatalf("reviewer ran %d times, want 2", len(reviewers))
	}
	if !strings.Contains(reviewers[0].Brief, "## Refuted claim") {
		t.Error("first reviewer brief lacks the refuted claim")
	}
	if strings.Contains(reviewers[1].Brief, "## Refuted claim") {
		t.Error("re-run reviewer brief still has the refuted claim section")
	}
	if !strings.Contains(reviewers[1].Brief, "The owner answered:") {
		t.Error("re-run reviewer brief lacks the owner answer")
	}
}

// An owner answer of an earlier round does not keep a later round's refuted
// claim open (S1745: the answer counts only on its own round).
//
// ork:passes-on-base
func TestRefutedEarlierRoundAnswerDoesNotBlockRetire(t *testing.T) {
	h := refutedHarness(t)
	impls, reviews := 0, 0
	h.runner.script = func(req Request, n int) (Result, error) {
		res := defaultResult(req)
		if req.Role == RoleImplementer {
			impls++
			res.Report = "Refuted: premise is false\n\n" + implReport
			if impls == 1 {
				res.Report = "Refuted: premise is false\n\n" + strings.Replace(implReport, ownerNone, "\n## Owner needed\n\n"+refutedQuestion+"\n", 1)
			}
		}
		if req.Role == RoleReviewer {
			reviews++
			res.Report = "Refuted: verified\n\n" + cleanReview
			if reviews == 1 {
				res.Report = findingsReview("[fix] The premise holds.")
			}
		}
		return res, nil
	}
	e := h.start()
	requireState(t, e, runrec.StatePaused)
	if err := e.Answer(context.Background(), "1"); err != nil {
		t.Fatal(err)
	}
	calls := h.calls("slicer", "retire", item)
	if len(calls) != 1 {
		t.Fatalf("retire calls = %d, want 1 in the second review round", len(calls))
	}
	if rec := e.Snapshot(); !strings.HasPrefix(rec.Reason, "retired: verified") {
		t.Errorf("reason = %q", rec.Reason)
	}
}

func TestRefutedWithFixFindingDoesNotRetire(t *testing.T) {
	h := refutedHarness(t)
	h.runner.script = func(req Request, n int) (Result, error) {
		res := defaultResult(req)
		if req.Role == RoleImplementer {
			res.Report = "Refuted: premise is false\n\n" + implReport
		}
		if req.Role == RoleReviewer {
			res.Report = "Refuted: verified\n\n" + findingsReview("[fix] Finish steps 2-7.")
		}
		return res, nil
	}
	h.start()
	if calls := h.calls("slicer", "retire", item); len(calls) != 0 {
		t.Errorf("retire calls = %d for a refuted claim with a fix finding", len(calls))
	}
	for _, req := range h.runner.requests() {
		if req.Role == RoleImplementer && req.Round == 2 {
			return
		}
	}
	t.Fatal("fix finding did not go to an implementer fix round")
}
