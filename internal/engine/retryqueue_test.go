// SPDX-License-Identifier: GPL-3.0-or-later

package engine

import (
	"context"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/squalor-xyz/ork/internal/runrec"
)

func queuedQuestion(title string) string {
	return "Question: " + title + "\nOptions:\n1. stdlib: use standard library\n2. existing: reuse existing\nRecommend: 1 - no dependency"
}

// retryWithQueuedQuestion runs a review where the reviewer breaks the report
// shape and the UI pass asks the owner a question after that pause. The
// reviewer's shape pause is first; the question is queued behind it (S159).
//
// A malformed report is retried once on its own (S275, S287), so the reviewer
// pauses on its second malformed attempt. The first attempt is refused while
// the UI pass asks an earlier question; its answer starts the second attempt,
// and the UI pass asks again while that attempt pauses.
func retryWithQueuedQuestion(t *testing.T) (*harness, *Engine, runrec.Record) {
	t.Helper()
	h := uiHarness(t, tuiFiles)
	e, err := New(context.Background(), h.deps, h.cfg)
	if err != nil {
		t.Fatal(err)
	}
	var mu sync.Mutex
	runs := map[string]int{}
	h.runner.script = func(req Request, _ int) (Result, error) {
		if req.Role != RoleReviewer && req.Role != RoleUI {
			return Result{}, nil
		}
		mu.Lock()
		runs[req.Role]++
		n := runs[req.Role]
		mu.Unlock()
		if req.Role == RoleReviewer {
			if n > 2 {
				return Result{Exit: ExitOK, Session: "sess-reviewer", Report: cleanReview}, nil
			}
			return Result{Exit: ExitOK, Session: "sess-reviewer", Report: strings.Replace(noSections, "none", queuedQuestion("Which report format?"), 1)}, nil
		}
		switch n {
		case 1:
			return Result{Exit: ExitOK, Session: "sess-ui", Report: strings.Replace(cleanReview, "none", queuedQuestion("Which scope?"), 1)}, nil
		case 2:
			for deadline := time.Now().Add(2 * time.Second); time.Now().Before(deadline); time.Sleep(time.Millisecond) {
				if e.Snapshot().State == runrec.StatePaused {
					break
				}
			}
			return Result{Exit: ExitOK, Session: "sess-ui", Report: strings.Replace(cleanReview, "none", queuedQuestion("Which library?"), 1)}, nil
		}
		return Result{Exit: ExitOK, Session: "sess-ui", Report: cleanReview}, nil
	}
	if err := e.Run(context.Background()); err != nil {
		t.Fatal(err)
	}
	if rec := requireState(t, e, runrec.StatePaused); rec.Pending == nil || rec.Pending.Kind != runrec.PendingQuestion || rec.Pending.Role != RoleUI || rec.Pending.Question != queuedQuestion("Which scope?") || rec.Pending.Ask == nil || rec.Pending.Ask.Title != "Which scope?" {
		t.Fatalf("pending %+v, want the UI pass's first question", rec.Pending)
	}
	if err := e.Answer(context.Background(), "wide"); err != nil {
		t.Fatal(err)
	}
	rec := requireState(t, e, runrec.StatePaused)
	if rec.Pending == nil || rec.Pending.Kind != runrec.PendingShape || rec.Pending.Role != RoleReviewer || len(rec.QueuedQuestions) != 1 {
		t.Fatalf("pending %+v queue %+v, want the reviewer's shape pause with the UI question queued", rec.Pending, rec.QueuedQuestions)
	}
	return h, e, rec
}

// A retry of a pause that is not a question asks the sibling's queued
// question first: no role runs until it is answered.
func TestRetryAsksTheQueuedQuestionFirst(t *testing.T) {
	h, e, _ := retryWithQueuedQuestion(t)
	before := len(h.runner.requests())
	if err := e.Retry(context.Background()); err != nil {
		t.Fatal(err)
	}
	rec := requireState(t, e, runrec.StatePaused)
	if rec.Pending == nil || rec.Pending.Kind != runrec.PendingQuestion || rec.Pending.Role != RoleUI || rec.Pending.Question != queuedQuestion("Which library?") || rec.Pending.Ask == nil || rec.Pending.Ask.Title != "Which library?" {
		t.Fatalf("pending %+v, want the UI pass's question", rec.Pending)
	}
	if len(rec.QueuedQuestions) != 0 {
		t.Errorf("the question is still queued: %+v", rec.QueuedQuestions)
	}
	if got := len(h.runner.requests()); got != before {
		t.Errorf("%d role runs before the question was answered", got-before)
	}
	if rec.Pending.Retry == nil || rec.Pending.Retry.Kind != runrec.PendingShape {
		t.Errorf("the retry context was dropped: %+v", rec.Pending.Retry)
	}
}

// S346 (*proposed*): a retry with --allow that shows a queued question first
// stores the grant at once, and a waiting resume refuses a bad pattern.
func TestRetryAllowIsStoredWhenAQueuedQuestionComesFirst(t *testing.T) {
	_, e, _ := retryWithQueuedQuestion(t)
	if err := e.RetryWith(context.Background(), RetryOptions{Allow: []string{"Bash(make test*)"}}); err != nil {
		t.Fatal(err)
	}
	rec := requireState(t, e, runrec.StatePaused)
	if rec.Pending == nil || rec.Pending.Kind != runrec.PendingQuestion {
		t.Fatalf("pending %+v, want the queued question", rec.Pending)
	}
	if want := []string{"Bash(make test*)"}; !reflect.DeepEqual(rec.Grants, want) {
		t.Errorf("grants %v, want %v", rec.Grants, want)
	}
}

func TestSetResumeRefusesABadGrantAndStoresNothing(t *testing.T) {
	_, e, _ := retryWithQueuedQuestion(t)
	err := e.SetResume(runrec.ResumeRequest{Method: runrec.ResumeRetry, Allow: []string{"Bash(make test*)", ""}, At: time.Now()})
	if !IsRefusal(err) || !strings.Contains(err.Error(), "blank pattern") {
		t.Fatalf("SetResume with a blank pattern: %v", err)
	}
	if rec := e.Snapshot(); rec.Resume != nil || len(rec.Grants) != 0 {
		t.Errorf("a refused resume changed the record: resume %+v grants %v", rec.Resume, rec.Grants)
	}
	if err := e.SetResume(runrec.ResumeRequest{Method: runrec.ResumeRetry, Allow: []string{"Bash(make test*)"}, At: time.Now()}); err != nil {
		t.Fatal(err)
	}
	if rec := e.Snapshot(); rec.Resume == nil || !reflect.DeepEqual(rec.Resume.Allow, []string{"Bash(make test*)"}) || len(rec.Grants) != 0 {
		t.Errorf("a waiting resume: resume %+v grants %v, want the patterns kept in the request only", rec.Resume, rec.Grants)
	}
}

// The retry path that returns without advance still reports the action as
// applied, once, when it returns.
func TestRetryOfAQueuedQuestionCallsTheHookOnce(t *testing.T) {
	_, e, _ := retryWithQueuedQuestion(t)
	var calls int
	var state string
	ctx := WithApplied(context.Background(), func() { calls++; state = e.Snapshot().State })
	if err := e.Retry(ctx); err != nil {
		t.Fatal(err)
	}
	if calls != 1 {
		t.Errorf("hook called %d times, want 1", calls)
	}
	if state != runrec.StatePaused {
		t.Errorf("state at the hook %q, want paused (the question)", state)
	}
}

// The retry that follows the answer still carries the first pause's context:
// the reviewer's brief has its report shape section and resumes its session,
// and the UI pass gets the owner's answer.
func TestRetryContextSurvivesTheQueuedQuestion(t *testing.T) {
	h, e, rec := retryWithQueuedQuestion(t)
	if err := e.Retry(context.Background()); err != nil {
		t.Fatal(err)
	}
	// Reload before the answer to prove the retry context is durable.
	run, err := h.store.Open(rec.ID)
	if err != nil {
		t.Fatal(err)
	}
	e = Load(h.deps, h.proj, run)
	before := len(h.runner.requests())
	if err := e.Answer(context.Background(), "stdlib"); err != nil {
		t.Fatal(err)
	}
	requireState(t, e, runrec.StateAwaitingApproval)
	var reviewer, ui *Request
	for _, r := range h.runner.requests()[before:] {
		switch r.Role {
		case RoleReviewer:
			reviewer = &r
		case RoleUI:
			ui = &r
		}
	}
	if reviewer == nil || ui == nil {
		t.Fatalf("roles after the answer: %v", h.runner.roles()[before:])
	}
	if !strings.Contains(reviewer.Brief, "ork checked your last report and refused it") {
		t.Errorf("the reviewer lost its report shape section:\n%s", reviewer.Brief)
	}
	if reviewer.Resume != "sess-reviewer" {
		t.Errorf("the reviewer resumed %q, want sess-reviewer", reviewer.Resume)
	}
	if !strings.Contains(ui.Brief, "stdlib") || !strings.Contains(ui.Brief, "Which library?") {
		t.Errorf("the UI pass lost its answer:\n%s", ui.Brief)
	}
	if ui.Resume != "sess-ui" {
		t.Errorf("the UI pass resumed %q, want sess-ui", ui.Resume)
	}
}

// With more than one question queued, the retry context waits through all of
// them: each answer shows the next question and the context stays.
func TestRetryContextWaitsThroughEveryQueuedQuestion(t *testing.T) {
	h := uiHarness(t, tuiFiles)
	shape := runrec.Pending{Kind: runrec.PendingShape, State: runrec.StateReview, Role: RoleReviewer, Round: 1, Reason: "shape"}
	q := func(text string) runrec.Pending {
		return runrec.Pending{Kind: runrec.PendingQuestion, State: runrec.StateReview, Role: RoleUI, Round: 1, Reason: "ui round 1 needs the owner", Question: text}
	}
	first := q("first?")
	first.Retry = &shape
	run, err := h.store.Create(runrec.Record{
		ID: "ork-queue", Project: "p", Item: item, State: runrec.StatePaused, Round: 1,
		Pending: &first, QueuedQuestions: []runrec.Pending{q("second?")},
		Questions: []runrec.Question{{Role: RoleUI, Round: 1, Text: "first?"}, {Role: RoleUI, Round: 1, Text: "second?"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	e := Load(h.deps, h.proj, run)
	if err := e.Answer(context.Background(), "one"); err != nil {
		t.Fatal(err)
	}
	rec := e.Snapshot()
	if rec.State != runrec.StatePaused || rec.Pending == nil || rec.Pending.Question != "second?" {
		t.Fatalf("state %s pending %+v, want the second question", rec.State, rec.Pending)
	}
	if rec.Pending.Retry == nil || rec.Pending.Retry.Kind != runrec.PendingShape || rec.Pending.Retry.Role != RoleReviewer {
		t.Errorf("the retry context was dropped by the second question: %+v", rec.Pending.Retry)
	}
}

// A role that the retried pause names runs again, though its report stands,
// also when a sibling's question was asked before the retry.
func TestReviewDoneHonoursTheRetriedPause(t *testing.T) {
	h := uiHarness(t, tuiFiles)
	run, err := h.store.Create(runrec.Record{
		ID: "ork-done", Project: "p", Item: item, State: runrec.StateReview, Round: 1,
		Roles: []runrec.RoleRecord{{Role: RoleReviewer, Round: 1, Exit: string(ExitOK), Report: "reviewer-1.md"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(run.Dir(), "reviewer-1.md"), []byte(cleanReview), 0o600); err != nil {
		t.Fatal(err)
	}
	e := Load(h.deps, h.proj, run)
	rec := e.Snapshot()
	if !e.reviewDone(rec, nil, RoleReviewer) {
		t.Fatal("a good report must stand without a pause")
	}
	retried := runrec.Pending{Kind: runrec.PendingError, State: runrec.StateReview, Role: RoleReviewer, Round: 1, Reason: "error"}
	question := runrec.Pending{Kind: runrec.PendingQuestion, State: runrec.StateReview, Role: RoleUI, Round: 1, Question: "q?", Answer: "a", Retry: &retried}
	if e.reviewDone(rec, &question, RoleReviewer) {
		t.Error("the reviewer is named by the retried pause and must run again")
	}
	question.Retry = nil
	if !e.reviewDone(rec, &question, RoleReviewer) {
		t.Error("a question of the UI pass must not rerun the reviewer")
	}
}
