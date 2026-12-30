// SPDX-License-Identifier: GPL-3.0-or-later

package engine

import (
	"context"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/squalor-xyz/ork/internal/runrec"
)

// reviewerSays makes the reviewer give report on its first round and a clean
// review afterwards.
func reviewerSays(h *harness, report string) {
	h.runner.script = func(req Request, n int) (Result, error) {
		if req.Role == RoleReviewer && req.Round == 1 && !strings.Contains(req.Brief, "Owner answer") {
			return Result{Exit: ExitOK, Session: "sess-reviewer", Report: report}, nil
		}
		return Result{}, nil
	}
}

func TestFindingKindsRouted(t *testing.T) {
	h := newHarness(t)
	reviewerSays(h, review(fixFinding+"\n"+ownerFinding+"\n"+laterFinding, "nothing", "nothing", "nothing"))
	e := h.start()
	rec := requireState(t, e, runrec.StateAwaitingApproval)

	// fix: the fix round gets it, and only it.
	if got, want := h.runner.roles(), []string{"implementer-1", "reviewer-1", "implementer-2", "gate-2"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("role rounds %v, want %v", got, want)
	}
	fix := h.runner.requests()[2].Brief
	if !strings.Contains(fix, "engine.go:42 drops the error.") {
		t.Errorf("the fix round lacks the fix finding:\n%s", fix)
	}
	for _, not := range []string{"Should the cache be shared", "--json flag", "isolation is simpler"} {
		if strings.Contains(fix, not) {
			t.Errorf("the fix round carries a non-fix finding %q:\n%s", not, fix)
		}
	}

	// owner: a structured question, recorded and not blocking.
	// later: an offer.
	if len(rec.Findings) != 2 {
		t.Fatalf("findings %+v, want one owner and one later", rec.Findings)
	}
	owner, later := rec.Findings[0], rec.Findings[1]
	if owner.Kind != runrec.FindingOwner || owner.Role != RoleReviewer || owner.Round != 1 || owner.Title != "Should the cache be shared across projects?" {
		t.Errorf("owner finding %+v", owner)
	}
	if owner.Ask == nil || len(owner.Ask.Options) != 2 || owner.Ask.Recommend != 2 || owner.Ask.Options[0].Label != "shared" {
		t.Errorf("owner finding question %+v", owner.Ask)
	}
	if later.Kind != runrec.FindingLater || later.Title != "Add a --json flag to ork status" || later.Filed != "" {
		t.Errorf("later finding %+v", later)
	}
	if len(rec.Questions) != 0 || rec.Pending != nil {
		t.Errorf("a non-blocking owner finding must not ask or pause: questions %+v, pending %+v", rec.Questions, rec.Pending)
	}
	if n := len(h.calls("slicer", "add")); n != 0 {
		t.Errorf("a later finding is only offered; slicer add ran %d times", n)
	}
}

func TestFindingKindsWithoutKindsAreAllFix(t *testing.T) {
	h := newHarness(t)
	reviewerSays(h, findingsReview("1. engine.go:42 drops the error."))
	e := h.start()
	rec := requireState(t, e, runrec.StateAwaitingApproval)
	if got, want := h.runner.roles(), []string{"implementer-1", "reviewer-1", "implementer-2", "gate-2"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("role rounds %v, want %v", got, want)
	}
	if len(rec.Findings) != 0 {
		t.Errorf("findings %+v", rec.Findings)
	}
}

func TestOnlyNonFixFindingsStartNoFixRound(t *testing.T) {
	h := newHarness(t)
	reviewerSays(h, review(laterFinding+"\n"+ownerFinding, "nothing", "nothing", "nothing"))
	e := h.start()
	rec := requireState(t, e, runrec.StateAwaitingApproval)
	if got, want := h.runner.roles(), []string{"implementer-1", "reviewer-1", "gate-1"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("role rounds %v, want %v", got, want)
	}
	if len(rec.Findings) != 2 {
		t.Errorf("findings %+v", rec.Findings)
	}
}

func TestAFindingKeptOnceAcrossRounds(t *testing.T) {
	h := newHarness(t)
	h.runner.script = func(req Request, n int) (Result, error) {
		if req.Role == RoleReviewer {
			return Result{Exit: ExitOK, Session: "sess-reviewer", Report: review(laterFinding, "nothing", "nothing", "nothing")}, nil
		}
		if req.Role == RoleGate && req.Round == 1 {
			return Result{Exit: ExitOK, Report: "VERDICT: FAIL\n\n- engine.go:10 missing nil check\n- [later] Add a --json flag to ork status\nTests: 1 passed, 0 failed\n\n## Owner needed\n\nnone\n"}, nil
		}
		return Result{}, nil
	}
	e := h.start()
	rec := requireState(t, e, runrec.StateAwaitingApproval)
	if len(rec.Findings) != 1 {
		t.Errorf("the same later finding from two reports is offered once: %+v", rec.Findings)
	}
	fix := h.runner.requests()[3].Brief
	if !strings.Contains(fix, "engine.go:10 missing nil check") || strings.Contains(fix, "--json flag") {
		t.Errorf("the fix round after a gate FAIL carries only the fix findings:\n%s", fix)
	}
	notes := h.calls("slicer", "note")
	if len(notes) != 1 || !strings.Contains(noteText(notes[0]), "engine.go:10 missing nil check") || strings.Contains(noteText(notes[0]), "--json flag") {
		t.Errorf("the Review FAIL note carries only the fix findings: %q", notes)
	}
}

const (
	rewordedLaterFinding = "- [later] Add a json flag to the ork status command"
	otherLaterFinding    = "- [later] Move the cache to its own package"
	similarOwnerFinding  = "- [owner] Add a --json flag to ork status?\n" +
		"  Options:\n" +
		"  1. add: add the flag\n" +
		"  2. skip: leave it\n" +
		"  Recommend: 1 - cheap"
)

// reviewerThenGateRepeat has the reviewer report laterFinding in round 1 and
// the gate FAIL round 1 report the reworded copy.
func reviewerThenGateRepeat(h *harness) {
	h.runner.script = func(req Request, n int) (Result, error) {
		if req.Role == RoleReviewer && req.Round == 1 {
			return Result{Exit: ExitOK, Session: "sess-reviewer", Report: review(laterFinding, "nothing", "nothing", "nothing")}, nil
		}
		if req.Role == RoleGate && req.Round == 1 {
			return Result{Exit: ExitOK, Report: "VERDICT: FAIL\n\n- engine.go:10 missing nil check\n" + rewordedLaterFinding + "\nTests: 1 passed, 0 failed\n\n## Owner needed\n\nnone\n"}, nil
		}
		return Result{}, nil
	}
}

func TestSimilarLaterFindingFromAnotherRoleIsMerged(t *testing.T) {
	h := newHarness(t)
	reviewerThenGateRepeat(h)
	e := h.start()
	rec := requireState(t, e, runrec.StateAwaitingApproval)
	if len(rec.Findings) != 1 {
		t.Fatalf("a reworded later finding from another role is merged: %+v", rec.Findings)
	}
	f := rec.Findings[0]
	if f.Kind != runrec.FindingLater || f.Title != "Add a --json flag to ork status" || f.Role != RoleReviewer || f.Round != 1 {
		t.Errorf("the first finding is kept: %+v", f)
	}
}

func TestSimilarLaterFindingsInOneReportAreMerged(t *testing.T) {
	h := newHarness(t)
	reviewerSays(h, review(laterFinding+"\n"+rewordedLaterFinding, "nothing", "nothing", "nothing"))
	e := h.start()
	rec := requireState(t, e, runrec.StateAwaitingApproval)
	if len(rec.Findings) != 1 {
		t.Fatalf("two wordings in one report are one finding: %+v", rec.Findings)
	}
	if f := rec.Findings[0]; f.Title != "Add a --json flag to ork status" || f.Role != RoleReviewer || f.Round != 1 {
		t.Errorf("the first wording is kept: %+v", f)
	}
}

func TestMergedLaterFindingNamesTheRepeatingRole(t *testing.T) {
	h := newHarness(t)
	reviewerThenGateRepeat(h)
	e := h.start()
	rec := requireState(t, e, runrec.StateAwaitingApproval)
	if len(rec.Findings) != 1 {
		t.Fatalf("findings %+v", rec.Findings)
	}
	if want := "Also reported by the gate in round 1."; strings.Count(rec.Findings[0].Text, want) != 1 {
		t.Errorf("the kept finding lacks the line %q once:\n%s", want, rec.Findings[0].Text)
	}
	if rec.Findings[0].Title != "Add a --json flag to ork status" {
		t.Errorf("the first finding is kept: %+v", rec.Findings[0])
	}
}

func TestMergedLaterFindingNoteIsNotRepeatedOnARerun(t *testing.T) {
	h := newHarness(t)
	reviewerThenGateRepeat(h)
	e := h.start()
	requireState(t, e, runrec.StateAwaitingApproval)
	again := &Triaged{Later: []Finding{{Kind: runrec.FindingLater, Title: "Add a json flag to the ork status command", Text: "Add a json flag to the ork status command"}}}
	if err := e.recordFindings(round{role: RoleGate, n: 1}, again); err != nil {
		t.Fatal(err)
	}
	if err := e.recordFindings(round{role: RoleUI, n: 2}, again); err != nil {
		t.Fatal(err)
	}
	found := e.Snapshot().Findings
	if len(found) != 1 {
		t.Fatalf("findings %+v", found)
	}
	for _, want := range []string{"Also reported by the gate in round 1.", "Also reported by the ui in round 2."} {
		if n := strings.Count(found[0].Text, want); n != 1 {
			t.Errorf("%q appears %d times:\n%s", want, n, found[0].Text)
		}
	}
}

func TestDifferentLaterFindingsAreBothKept(t *testing.T) {
	t.Run("different titles", func(t *testing.T) {
		h := newHarness(t)
		reviewerSays(h, review(laterFinding+"\n"+otherLaterFinding, "nothing", "nothing", "nothing"))
		e := h.start()
		rec := requireState(t, e, runrec.StateAwaitingApproval)
		if len(rec.Findings) != 2 || rec.Findings[0].Title != "Add a --json flag to ork status" || rec.Findings[1].Title != "Move the cache to its own package" {
			t.Fatalf("findings %+v", rec.Findings)
		}
		for _, f := range rec.Findings {
			if strings.Contains(f.Text, "Also reported") {
				t.Errorf("an unrelated finding is not noted as repeated: %+v", f)
			}
		}
	})

	t.Run("a later and an owner finding", func(t *testing.T) {
		h := newHarness(t)
		reviewerSays(h, review(similarOwnerFinding+"\n"+laterFinding, "nothing", "nothing", "nothing"))
		e := h.start()
		rec := requireState(t, e, runrec.StateAwaitingApproval)
		if len(rec.Findings) != 2 || rec.Findings[0].Kind != runrec.FindingOwner || rec.Findings[1].Kind != runrec.FindingLater {
			t.Fatalf("only later findings merge: %+v", rec.Findings)
		}
	})
}

func TestOwnerFindingBlocksOnlyWhenMarked(t *testing.T) {
	t.Run("unmarked does not block", func(t *testing.T) {
		h := newHarness(t)
		reviewerSays(h, review(ownerFinding, "nothing", "nothing", "nothing"))
		e := h.start()
		rec := requireState(t, e, runrec.StateAwaitingApproval)
		if len(rec.Questions) != 0 || rec.Pending != nil || len(rec.Findings) != 1 {
			t.Errorf("questions %+v, pending %+v, findings %+v", rec.Questions, rec.Pending, rec.Findings)
		}
	})

	t.Run("blocker pauses the reviewer round on a structured question", func(t *testing.T) {
		h := newHarness(t)
		reviewerSays(h, review(blockerFinding, "nothing", "nothing", "nothing"))
		e := h.start()
		rec := requireState(t, e, runrec.StatePaused)
		if rec.Pending == nil || rec.Pending.Kind != runrec.PendingQuestion || rec.Pending.State != runrec.StateReview || rec.Pending.Role != RoleReviewer {
			t.Fatalf("pending %+v", rec.Pending)
		}
		if ask := rec.Pending.Ask; ask == nil || ask.Title != "Drop the old wire field now?" || len(ask.Options) != 2 || ask.Recommend != 1 {
			t.Errorf("pending question %+v", rec.Pending.Ask)
		}
		if rec.Pending.Key != "wire.old-field" {
			t.Errorf("pending key %q", rec.Pending.Key)
		}
		if len(rec.Questions) != 1 || rec.Questions[0].Ask == nil || rec.Questions[0].Role != RoleReviewer {
			t.Errorf("questions %+v", rec.Questions)
		}
		if len(rec.Findings) != 0 {
			t.Errorf("a blocker is asked, not kept as a finding: %+v", rec.Findings)
		}
		if got, want := h.runner.roles(), []string{"implementer-1", "reviewer-1"}; !reflect.DeepEqual(got, want) {
			t.Fatalf("role rounds %v, want %v", got, want)
		}

		// The answer reaches the reviewer, who may now give a clean review.
		if err := e.Answer(context.Background(), "drop"); err != nil {
			t.Fatal(err)
		}
		requireState(t, e, runrec.StateAwaitingApproval)
		reqs := h.runner.requests()
		if again := reqs[2]; again.Role != RoleReviewer || again.Resume != "sess-reviewer" || !strings.Contains(again.Brief, "drop") || !strings.Contains(again.Brief, "Owner answer") {
			t.Errorf("the reviewer is asked again with the answer: %+v\n%s", again.Role, again.Brief)
		}
	})

	t.Run("blocker in a gate PASS blocks the gate", func(t *testing.T) {
		h := newHarness(t)
		h.runner.script = func(req Request, n int) (Result, error) {
			if req.Role == RoleGate && !strings.Contains(req.Brief, "Owner answer") {
				return Result{Exit: ExitOK, Session: "sess-gate", Report: "VERDICT: PASS\n\n" + blockerFinding + "\nTests: 12 passed, 0 failed\n\n## Owner needed\n\nnone\n"}, nil
			}
			return Result{}, nil
		}
		e := h.start()
		rec := requireState(t, e, runrec.StatePaused)
		if rec.Pending == nil || rec.Pending.Kind != runrec.PendingQuestion || rec.Pending.State != runrec.StateGate || rec.Pending.Role != RoleGate || rec.Pending.Ask == nil {
			t.Fatalf("pending %+v", rec.Pending)
		}
		if err := e.Answer(context.Background(), "keep"); err != nil {
			t.Fatal(err)
		}
		requireState(t, e, runrec.StateAwaitingApproval)
	})

	t.Run("unmarked in a gate PASS does not", func(t *testing.T) {
		h := newHarness(t)
		h.runner.script = func(req Request, n int) (Result, error) {
			if req.Role == RoleGate {
				return Result{Exit: ExitOK, Report: "VERDICT: PASS\n\n" + ownerFinding + "\n" + laterFinding + "\nTests: 12 passed, 0 failed\n\n## Owner needed\n\nnone\n"}, nil
			}
			return Result{}, nil
		}
		e := h.start()
		rec := requireState(t, e, runrec.StateAwaitingApproval)
		if len(rec.Findings) != 2 {
			t.Errorf("findings %+v", rec.Findings)
		}
	})
}

func TestMalformedOwnerFindingPausesOnAShapeError(t *testing.T) {
	h := newHarness(t)
	reviewerSays(h, review("- [owner] Which one?", "nothing", "nothing", "nothing"))
	e := h.start()
	rec := requireState(t, e, runrec.StatePaused)
	if rec.Pending == nil || rec.Pending.Kind != runrec.PendingShape || !strings.Contains(rec.Pending.Reason, "Which one?") {
		t.Errorf("pending %+v", rec.Pending)
	}
}

func TestMalformedOwnerFindingBesideAQuestionRetriesOnce(t *testing.T) {
	h := newHarness(t)
	asking := func(finding string) string {
		return strings.Replace(review(finding, "nothing", "nothing", "nothing"), ownerNone, "\n## Owner needed\n\n"+retryQuestion, 1)
	}
	calls := 0
	h.runner.script = func(req Request, n int) (Result, error) {
		if req.Role != RoleReviewer {
			return Result{}, nil
		}
		calls++
		if calls == 1 {
			return Result{Exit: ExitOK, Session: "sess-reviewer", Report: asking("- [owner] Which one?")}, nil
		}
		return Result{Exit: ExitOK, Session: "sess-reviewer", Report: asking("nothing")}, nil
	}
	rec := requireState(t, h.start(), runrec.StatePaused)
	reqs := shapeRequests(h, RoleReviewer)
	if len(reqs) != 2 {
		t.Fatalf("reviewer calls = %d, want 2", len(reqs))
	}
	if reqs[0].Round != reqs[1].Round || reqs[1].Resume != "sess-reviewer" {
		t.Fatalf("retry changed round or session: %+v", reqs[1])
	}
	for _, want := range []string{"## Report shape", "Which one?", "Keep your owner question"} {
		if !strings.Contains(reqs[1].Brief, want) {
			t.Errorf("retry brief missing %q:\n%s", want, reqs[1].Brief)
		}
	}
	if rec.Pending == nil || rec.Pending.Kind != runrec.PendingQuestion || rec.Pending.Role != RoleReviewer {
		t.Fatalf("pending %+v", rec.Pending)
	}
	if len(rec.Questions) != 1 {
		t.Fatalf("questions %+v, want the one question once", rec.Questions)
	}
}

func TestMalformedGateBlockerBesideAQuestionRetriesOnce(t *testing.T) {
	h := newHarness(t)
	gate := func(finding string) string {
		return "VERDICT: PASS\n\n" + finding + "\nTests: 12 passed, 0 failed\n\n## Owner needed\n\n" + retryQuestion
	}
	calls := 0
	h.runner.script = func(req Request, n int) (Result, error) {
		if req.Role != RoleGate {
			return Result{}, nil
		}
		calls++
		if calls == 1 {
			return Result{Exit: ExitOK, Session: "sess-gate", Report: gate("- [owner blocker] Which one?")}, nil
		}
		return Result{Exit: ExitOK, Session: "sess-gate", Report: gate("- earlier blockers resolved")}, nil
	}
	rec := requireState(t, h.start(), runrec.StatePaused)
	reqs := shapeRequests(h, RoleGate)
	if len(reqs) != 2 {
		t.Fatalf("gate calls = %d, want 2", len(reqs))
	}
	if reqs[0].Round != reqs[1].Round || reqs[1].Resume != "sess-gate" {
		t.Fatalf("retry changed round or session: %+v", reqs[1])
	}
	for _, want := range []string{"## Report shape", "Which one?", "Keep your owner question"} {
		if !strings.Contains(reqs[1].Brief, want) {
			t.Errorf("retry brief missing %q:\n%s", want, reqs[1].Brief)
		}
	}
	if rec.Pending == nil || rec.Pending.Kind != runrec.PendingQuestion || rec.Pending.Role != RoleGate {
		t.Fatalf("pending %+v", rec.Pending)
	}
	if len(rec.Questions) != 1 {
		t.Fatalf("questions %+v, want the one question once", rec.Questions)
	}
}

func TestOwnerFindingWithAnEnDashKeepsItsAsk(t *testing.T) {
	finding := strings.Replace(ownerFinding, "Recommend: 2 - isolation", "Recommend: 2 – isolation", 1)
	got, err := Triage(review(finding, "nothing", "nothing", "nothing"))
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Owner) != 1 || got.Owner[0].Ask == nil || got.Owner[0].Ask.Recommend != 2 || got.Owner[0].Ask.Reason != "isolation is simpler" {
		t.Fatalf("owner findings: %+v", got.Owner)
	}
}

func TestLaterFindingFiledOnConfirm(t *testing.T) {
	e := newPublishEnv(t)
	eng := filingEngine(t, e, []runrec.Finding{publishLaterFinding("Add a --json flag to ork status", "Status prints text only today.", nil)})
	id, err := eng.FileLater(context.Background(), 1)
	if err != nil || id != "S1" {
		t.Fatalf("FileLater: %q, %v", id, err)
	}
	got := originFile(t, e, "specs/S1.md")
	for _, want := range []string{"## Add a --json flag to ork status", "### Why", "Status prints text only today.", "reviewer"} {
		if !strings.Contains(got, want) {
			t.Errorf("outline lacks %q:\n%s", want, got)
		}
	}
	if f := eng.Snapshot().Findings[0]; f.Filed != "S1" || f.FiledAt.IsZero() {
		t.Errorf("finding after filing %+v", f)
	}
	if _, err := eng.FileLater(context.Background(), 1); err == nil || !strings.Contains(err.Error(), "S1") {
		t.Errorf("filing twice: %v", err)
	}
	adds := 0
	for _, line := range strings.Split(readFile(t, e.log), "\n") {
		if strings.HasPrefix(line, "add ") {
			adds++
		}
	}
	if adds != 1 {
		t.Errorf("slicer add ran %d times", adds)
	}
	writes := eng.Snapshot().Writes
	if len(writes) == 0 {
		t.Fatal("no writes recorded for the filing")
	}
	found := false
	for _, w := range writes {
		if w.Tool == "slicer" && len(w.Argv) > 0 && w.Argv[0] == "add" && strings.HasPrefix(w.Root, publishDir(e.state, e.A)) {
			found = true
		}
	}
	if !found {
		t.Errorf("no slicer add write names the publish worktree root: %+v", writes)
	}
}

func TestFileLaterRefusesWhatIsNotALaterFinding(t *testing.T) {
	e := newPublishEnv(t)
	eng := filingEngine(t, e, []runrec.Finding{
		{Kind: runrec.FindingOwner, Title: "Owner finding", Text: "text"},
		publishLaterFinding("Add a --json flag to ork status", "text", nil),
	})
	for _, n := range []int{0, 3, -1, 1} {
		if _, err := eng.FileLater(context.Background(), n); err == nil {
			t.Errorf("FileLater(%d) accepted", n)
		}
	}
	if b, rerr := os.ReadFile(e.log); rerr == nil && strings.Contains(string(b), "add") {
		t.Error("slicer add ran")
	}
	if id, err := eng.FileLater(context.Background(), 2); err != nil || id != "S1" {
		t.Errorf("FileLater of the later finding: %q, %v", id, err)
	}
	if !strings.Contains(readFile(t, e.log), "-later-2") {
		t.Errorf("the filing key names the finding: %s", readFile(t, e.log))
	}
}

func TestFileLaterRetriesAfterAFailedWhySection(t *testing.T) {
	e := newPublishEnv(t)
	eng := filingEngine(t, e, []runrec.Finding{publishLaterFinding("Add a --json flag to ork status", "text", nil)})
	writeFile(t, filepath.Join(e.root, "promote-fail"), "S1")
	before := originCount(t, e)
	_, err := eng.FileLater(context.Background(), 1)
	if err == nil || strings.Contains(err.Error(), "filed S1") || !strings.Contains(err.Error(), "Why") {
		t.Fatalf("a failed promote must not name a filed slice: %v", err)
	}
	if got := originCount(t, e); got != before {
		t.Fatalf("origin commits = %d, want %d (unchanged)", got, before)
	}
	if f := eng.Snapshot().Findings[0]; f.Filed != "" {
		t.Fatalf("a finding without its Why section is not filed: %+v", f)
	}
	if err := os.Remove(filepath.Join(e.root, "promote-fail")); err != nil {
		t.Fatal(err)
	}
	id, err := eng.FileLater(context.Background(), 1)
	if err != nil || id != "S1" {
		t.Fatalf("retry: %q, %v", id, err)
	}
	if f := eng.Snapshot().Findings[0]; f.Filed != "S1" {
		t.Errorf("finding after the retry %+v", f)
	}
}

// A blocker raised in the same round as another role's pause is asked once
// that pause is answered: the queued blocker is shown before roles rerun.
func TestBlockerBesideAnotherRolesPauseIsStillAsked(t *testing.T) {
	h := uiHarness(t, tuiFiles)
	uiDone := make(chan struct{})
	var reviewerCalls int
	h.runner.script = func(req Request, _ int) (Result, error) {
		switch req.Role {
		case RoleUI:
			if strings.Contains(req.Brief, "Owner answer") {
				return Result{}, nil
			}
			defer close(uiDone)
			return Result{Exit: ExitOK, Session: "sess-ui", Report: strings.Replace(cleanReview, "none", queuedQuestion("Which library?"), 1)}, nil
		case RoleReviewer:
			reviewerCalls++
			if reviewerCalls == 1 {
				<-uiDone
				time.Sleep(200 * time.Millisecond) // the UI pass has paused the slice by now
				return Result{Exit: ExitOK, Session: "sess-reviewer", Report: review(blockerFinding, "nothing", "nothing", "nothing")}, nil
			}
		}
		return Result{}, nil
	}
	e := h.start()
	rec := requireState(t, e, runrec.StatePaused)
	if rec.Pending == nil || rec.Pending.Role != RoleUI {
		t.Fatalf("the UI pass paused first: %+v", rec.Pending)
	}
	if err := e.Answer(context.Background(), "stdlib"); err != nil {
		t.Fatal(err)
	}
	var reviewerRounds int
	for _, r := range h.runner.roles() {
		if strings.HasPrefix(r, "reviewer") {
			reviewerRounds++
		}
	}
	if reviewerRounds != 1 {
		t.Errorf("reviewer reran before its queued question was answered: %v", h.runner.roles())
	}
	rec = requireState(t, e, runrec.StatePaused)
	if rec.Pending.Role != RoleReviewer || rec.Pending.Ask == nil || rec.Pending.Ask.Title != "Drop the old wire field now?" {
		t.Fatalf("queued blocker not shown: %+v", rec.Pending)
	}
	if err := e.Answer(context.Background(), "keep"); err != nil {
		t.Fatal(err)
	}
	requireState(t, e, runrec.StateAwaitingApproval)
}

func TestUIPassFindingsAreSortedByKindToo(t *testing.T) {
	h := uiHarness(t, tuiFiles)
	h.runner.script = func(req Request, _ int) (Result, error) {
		if req.Role == RoleUI && req.Round == 1 {
			return Result{Exit: ExitOK, Session: "sess-ui", Report: review("- [fix] model.go:10 the key hint clips at 80 columns\n"+laterFinding, "nothing", "nothing", "nothing")}, nil
		}
		return Result{}, nil
	}
	e := h.start()
	rec := requireState(t, e, runrec.StateAwaitingApproval)
	fix := ""
	for _, req := range h.runner.requests() {
		if req.Role == RoleImplementer && req.Round == 2 {
			fix = req.Brief
		}
	}
	if !strings.Contains(fix, "model.go:10 the key hint clips at 80 columns") || !strings.Contains(fix, "### UI pass report (ui-1)") || strings.Contains(fix, "--json flag") {
		t.Errorf("fix round brief:\n%s", fix)
	}
	if len(rec.Findings) != 1 || rec.Findings[0].Role != RoleUI || rec.Findings[0].Kind != runrec.FindingLater {
		t.Errorf("findings %+v", rec.Findings)
	}
}

// A retry after the Why section was written: slicer add finds the item by its
// key, already specified, and promote would refuse it. Only that combination
// skips promote.
func TestFileLaterSkipsPromoteWhenTheSliceAlreadyHasItsSpec(t *testing.T) {
	e := newPublishEnv(t)
	eng := filingEngine(t, e, []runrec.Finding{publishLaterFinding("Add a --json flag to ork status", "text", nil)})
	id, err := eng.FileLater(context.Background(), 1)
	if err != nil || id != "S1" {
		t.Fatalf("FileLater: %q, %v", id, err)
	}
	promotes := func() int {
		n := 0
		for _, line := range strings.Split(readFile(t, e.log), "\n") {
			if strings.HasPrefix(line, "promote ") {
				n++
			}
		}
		return n
	}
	if promotes() != 1 {
		t.Fatalf("promote ran %d times, want 1", promotes())
	}
	eng.run.Update(func(rr *runrec.Record) { rr.Findings[0].Filed = "" })
	id, err = eng.FileLater(context.Background(), 1)
	if err != nil || id != "S1" {
		t.Fatalf("retry FileLater: %q, %v", id, err)
	}
	if promotes() != 1 {
		t.Errorf("promote ran %d times after retry, want 1", promotes())
	}
}

func TestEveryOwnerBlockerAsked(t *testing.T) {
	h := newHarness(t)
	second := strings.ReplaceAll(blockerFinding, "old wire field", "legacy flag")
	second = strings.ReplaceAll(second, "wire.old-field", "wire.legacy-flag")
	reviewerSays(h, review(blockerFinding+"\n"+second, "nothing", "nothing", "nothing"))
	e := h.start()
	requireState(t, e, runrec.StatePaused)
	if err := e.Answer(context.Background(), "keep first"); err != nil {
		t.Fatal(err)
	}
	rec := requireState(t, e, runrec.StatePaused)
	if rec.Pending.Ask.Title != "Drop the legacy flag now?" {
		t.Fatalf("second blocker not asked: %+v", rec.Pending)
	}
	if len(h.runner.requests()) != 2 {
		t.Fatal("role reran before all answers")
	}
	if err := e.Answer(context.Background(), "keep second"); err != nil {
		t.Fatal(err)
	}
	rec = requireState(t, e, runrec.StateAwaitingApproval)
	if len(rec.Questions) != 2 || rec.Questions[0].Answer == "" || rec.Questions[1].Answer == "" {
		t.Fatalf("questions %+v", rec.Questions)
	}
	brief := h.runner.requests()[2].Brief
	for _, answer := range []string{"keep first", "keep second"} {
		if !strings.Contains(brief, answer) {
			t.Errorf("brief lacks %q", answer)
		}
	}
}

func TestAnsweredBlockerDoesNotLoop(t *testing.T) {
	h := newHarness(t)
	h.runner.script = func(req Request, _ int) (Result, error) {
		if req.Role == RoleReviewer {
			return Result{Exit: ExitOK, Report: review(blockerFinding, "nothing", "nothing", "nothing")}, nil
		}
		return Result{}, nil
	}
	e := h.start()
	if err := e.Answer(context.Background(), "keep"); err != nil {
		t.Fatal(err)
	}
	rec := requireState(t, e, runrec.StatePaused)
	if rec.Pending.Kind == runrec.PendingQuestion || !strings.Contains(rec.Pending.Reason, "answered blocker") {
		t.Fatalf("answered blocker asked again: %+v", rec.Pending)
	}
	if len(rec.Questions) != 1 {
		t.Fatalf("duplicate questions: %+v", rec.Questions)
	}
}

func TestLaterFindingProposedScoresApplied(t *testing.T) {
	e := newPublishEnv(t)
	eng := filingEngine(t, e, []runrec.Finding{publishLaterFinding("Add a --json flag to ork status", "text", &runrec.FindingScores{Importance: 3, Urgency: 2, Effort: 1})})
	if _, err := eng.FileLater(context.Background(), 1); err != nil {
		t.Fatal(err)
	}
	got := originFile(t, e, "sets/S1")
	for _, want := range []string{"--importance", "3", "--urgency", "2", "--effort", "1"} {
		if !strings.Contains(got, want) {
			t.Errorf("sets/S1 %q lacks %q", got, want)
		}
	}
}

func TestLaterFindingRejectsMalformedScores(t *testing.T) {
	for _, text := range []string{"Importance: 4\n  Urgency: 2\n  Effort: 1", "Importance: 2", "Importance: 2\n  Importance: 3\n  Urgency: 2\n  Effort: 1"} {
		if _, err := Triage(review(laterFinding+"\n  "+text, "nothing", "nothing", "nothing")); err == nil {
			t.Errorf("accepted malformed proposal %q", text)
		}
	}
}

func TestLaterFindingIgnoresProseScores(t *testing.T) {
	tri, err := Triage(review(laterFinding+"\n  Importance: useful later\n  Urgency: low priority\n  Effort: unknown", "nothing", "nothing", "nothing"))
	if err != nil {
		t.Fatal(err)
	}
	if tri.Later[0].Scores != nil {
		t.Fatal("prose became proposed scores")
	}
}

func TestResumedBriefIncludesEachAnswerOnce(t *testing.T) {
	h := newHarness(t)
	reviewerSays(h, review(blockerFinding, "nothing", "nothing", "nothing"))
	e := h.start()
	if err := e.Answer(context.Background(), "unique owner reply"); err != nil {
		t.Fatal(err)
	}
	brief := h.runner.requests()[2].Brief
	if n := strings.Count(brief, "unique owner reply"); n != 1 {
		t.Fatalf("latest answer appears %d times", n)
	}
}

func TestSplitUntaggedFixesMatchesCount(t *testing.T) {
	cases := []struct {
		name  string
		lines string
		want  []string
	}{
		{"list items", "- first\n2) second", []string{"- first", "2) second"}},
		{"wrapped lines", "1. first\nwrapped\n2. second\n   wrapped too", []string{"1. first\nwrapped", "2. second\n   wrapped too"}},
		{"indented evidence", "- first\n\n  evidence\n\n- second", []string{"- first\n\n  evidence", "- second"}},
		{"paragraphs", "First\ngoes on.\n\nSecond.", []string{"First\ngoes on.", "Second."}},
		{"fenced example", "```\n- an example\n```\n- first\n```sh\n\n- not a finding\n```\n- second", []string{"- first\n```sh\n\n- not a finding\n```", "- second"}},
		{"heading", "- first\n## Notes\n```\nexample\n```\nParagraph.\n### More", []string{"- first", "Paragraph."}},
		{"empty", "\n\n", nil},
	}
	for _, c := range cases {
		lines := strings.Split(c.lines, "\n")
		got := splitUntaggedFixes(lines)
		if !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s: items %q, want %q", c.name, got, c.want)
		}
		if n := countUntaggedFixes(lines); len(got) != n {
			t.Errorf("%s: %d items, count %d", c.name, len(got), n)
		}
	}
}

func TestTriageFixItems(t *testing.T) {
	cases := []struct {
		name   string
		report string
		want   []string
		tagged []bool
	}{
		{"tagged and untagged sections", review("- [fix] a.go:1 one\n- [fix] a.go:2 two", "- b.go:3 three\n- b.go:4 four", "nothing", "nothing"),
			[]string{"- [fix] a.go:1 one", "- [fix] a.go:2 two", "- b.go:3 three", "- b.go:4 four"}, []bool{true, true, false, false}},
		{"untagged text in a tagged section", review("A loose paragraph.\n\n- [fix] a.go:1 one", "nothing", "[fix] c.go:5 in direction", "nothing"),
			[]string{"A loose paragraph.", "- [fix] a.go:1 one", "[fix] c.go:5 in direction"}, []bool{false, true, true}},
	}
	for _, c := range cases {
		got, err := triage(c.report, false)
		if err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		if !reflect.DeepEqual(got.FixItems, c.want) || got.FixCount != len(c.want) {
			t.Errorf("%s: items %q, count %d, want %q", c.name, got.FixItems, got.FixCount, c.want)
		}
		if !reflect.DeepEqual(got.FixTagged, c.tagged) {
			t.Errorf("%s: tagged %v, want %v", c.name, got.FixTagged, c.tagged)
		}
	}
}

// S288: a blocker with list markers and prose around the block is asked as a
// question, not paused as a shape error, and the question keeps the prose.
func TestOwnerBlockerWithProseAndMarkersIsAsked(t *testing.T) {
	h := newHarness(t)
	finding := "- [owner blocker] Drop the old wire field now?\n" +
		"  - The field is read by one old client.\n" +
		"  - Options:\n" +
		"    1. drop: remove it\n" +
		"    2. keep: keep one more release\n" +
		"  - Recommend: 1 - nothing reads it\n" +
		"  Decision key: wire.old-field\n" +
		"  A closing remark."
	reviewerSays(h, review(finding, "nothing", "nothing", "nothing"))
	e := h.start()
	rec := requireState(t, e, runrec.StatePaused)
	if rec.Pending == nil || rec.Pending.Kind != runrec.PendingQuestion {
		t.Fatalf("pending %+v, want a question", rec.Pending)
	}
	if ask := rec.Pending.Ask; ask == nil || len(ask.Options) != 2 || ask.Recommend != 1 || rec.Pending.Key != "wire.old-field" {
		t.Errorf("pending ask %+v, key %q", rec.Pending.Ask, rec.Pending.Key)
	}
	for _, want := range []string{"The field is read by one old client.", "A closing remark."} {
		if len(rec.Questions) != 1 || !strings.Contains(rec.Questions[0].Text, want) {
			t.Errorf("question text lacks %q: %+v", want, rec.Questions)
		}
	}
}
