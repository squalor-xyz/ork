// SPDX-License-Identifier: GPL-3.0-or-later

package engine

import (
	"context"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/squalor-xyz/ork/internal/clitest"
	"github.com/squalor-xyz/ork/internal/registry"
	"github.com/squalor-xyz/ork/internal/runrec"
)

// S1899 (adj 1270): with the project's auto-answer setting on, ork answers a
// question that a role marks routine and that recommends a keep option. The
// tests drive a run through a role's report, as kinds_test.go does.

// routineOptions is an owner block's options and recommendation. An untagged
// option is a keep option (S1881), so the recommended option 2 is keep.
const routineOptions = "Options:\n1. drop: remove it\n2. keep: keep one more release\nRecommend: 2 - nothing reads it yet"

// routineChange is the same block with the recommended option tagged [change].
const routineChange = "Options:\n1. [keep] drop: remove it\n2. [change] keep: keep one more release\nRecommend: 2 - nothing reads it yet"

// routineAnswer is the answer ork records for routineOptions.
const routineAnswer = "2 - keep"

// autoAnswerOn is a newHarness option that turns the setting on.
var autoAnswerOn = func(o *harnessOpts) {
	o.project = func(p *registry.Project) { p.AutoAnswer = true }
}

// ownerFindingBlock is an owner finding with the given tag ("owner" or "owner
// blocker"). Its block is options, then extra lines, indented under the tag.
func ownerFindingBlock(tag, options, extra string) string {
	return "- [" + tag + "] Drop the wire field?\n" + "  " + strings.ReplaceAll(options+extra, "\n", "\n  ")
}

// ownerQuestion is the block of an Owner needed section.
func ownerQuestion(options, extra string) string {
	return "Question: Drop the wire field?\n" + options + extra
}

// ownerNeeded is a reviewer report whose Owner needed section holds block.
func ownerNeeded(block string) string {
	return strings.Replace(cleanReview, "## Owner needed\n\nnone\n", "## Owner needed\n\n"+block+"\n", 1)
}

// reviewerAsksOnce makes the reviewer give report on its first round and a
// clean review afterwards.
func reviewerAsksOnce(report string) func(Request, int) (Result, error) {
	asked := false
	return func(req Request, _ int) (Result, error) {
		if req.Role == RoleReviewer && !asked {
			asked = true
			return Result{Exit: ExitOK, Session: "sess-reviewer", Report: report}, nil
		}
		return Result{}, nil
	}
}

// checkRoutineAnswer checks a run that ork answered once: the reviewer ran
// again with the answer in its brief, and the record holds the answer as ork's.
func checkRoutineAnswer(t *testing.T, h *harness, rec runrec.Record) {
	t.Helper()
	if got, want := h.runner.roles(), []string{"implementer-1", "reviewer-1", "reviewer-1", "gate-1"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("role rounds %v, want %v", got, want)
	}
	if brief := h.runner.requests()[2].Brief; !strings.Contains(brief, "\n"+routineAnswer+"\n") {
		t.Errorf("the next brief lacks the answer:\n%s", brief)
	}
	if len(rec.Questions) != 1 || rec.Questions[0].Answer != routineAnswer || rec.Questions[0].AnsweredBy != runrec.AnsweredByOrk || rec.Pending != nil {
		t.Errorf("questions %+v, pending %+v", rec.Questions, rec.Pending)
	}
}

// A marked owner finding that recommends a keep option is answered by ork with
// no fix round, and the run lands with no owner answer.
func TestRoutineFindingAnsweredByOrk(t *testing.T) {
	h := newHarness(t, func(o *harnessOpts) {
		o.project = func(p *registry.Project) { p.AutoAnswer = true; p.AutoLand = nil }
	})
	reviewerSays(h, review(ownerFindingBlock("owner", routineOptions, "\nRoutine: yes"), "nothing", "nothing", "nothing"))
	e := h.start()
	rec := requireState(t, e, runrec.StateCommitted)
	if len(rec.Findings) != 1 {
		t.Fatalf("findings %+v", rec.Findings)
	}
	if f := rec.Findings[0]; f.Answer != routineAnswer || f.AnsweredBy != runrec.AnsweredByOrk || f.AnsweredAt.IsZero() || f.FixRound != 0 {
		t.Errorf("finding %+v", f)
	}
	// The last round is the finish step a landed run runs as the implementer. No
	// fix round runs between the reviewer and the gate.
	if got, want := h.runner.roles(), []string{"implementer-1", "reviewer-1", "gate-1", "implementer-2"}; !reflect.DeepEqual(got, want) {
		t.Errorf("role rounds %v, want %v", got, want)
	}
	if brief := h.runner.requests()[3].Brief; !strings.Contains(brief, "## Finish step") {
		t.Errorf("the last round is not the finish step:\n%s", brief)
	}
}

// A marked role question and a marked blocker each resume the role in the same
// Run call, with the answer in the next brief.
func TestRoutinePauseAnsweredByOrk(t *testing.T) {
	t.Run("role question", func(t *testing.T) {
		h := newHarness(t, autoAnswerOn)
		h.runner.script = reviewerAsksOnce(ownerNeeded(ownerQuestion(routineOptions, "\nRoutine: yes")))
		rec := requireState(t, h.start(), runrec.StateAwaitingApproval)
		checkRoutineAnswer(t, h, rec)
	})
	t.Run("blocker finding", func(t *testing.T) {
		h := newHarness(t, autoAnswerOn)
		reviewerSays(h, review(ownerFindingBlock("owner blocker", routineOptions, "\nRoutine: yes"), "nothing", "nothing", "nothing"))
		rec := requireState(t, h.start(), runrec.StateAwaitingApproval)
		checkRoutineAnswer(t, h, rec)
	})
}

// Each of these is left for the owner, both as a finding and as a pause: the
// setting is off, the question has no mark or a mark of no, its recommendation
// is a change, or it has a decision key. A blocker with no options pauses too.
// ork:passes-on-base (it asserts that nothing is answered, which holds before the
// auto-answer code exists).
func TestRoutineQuestionStaysWithOwner(t *testing.T) {
	for _, tc := range []struct {
		name, options, extra string
		setting              bool
	}{
		{"setting off", routineOptions, "\nRoutine: yes", false},
		{"no mark", routineOptions, "", true},
		{"Routine: no", routineOptions, "\nRoutine: no", true},
		{"a change recommendation", routineChange, "\nRoutine: yes", true},
		{"a decision key", routineOptions, "\nRoutine: yes\nDecision key: wire.old-field", true},
	} {
		setting := func(o *harnessOpts) {
			o.project = func(p *registry.Project) { p.AutoAnswer = tc.setting }
		}
		t.Run(tc.name+", finding", func(t *testing.T) {
			h := newHarness(t, setting)
			reviewerSays(h, review(ownerFindingBlock("owner", tc.options, tc.extra), "nothing", "nothing", "nothing"))
			rec := requireState(t, h.start(), runrec.StateAwaitingApproval)
			if len(rec.Findings) != 1 || rec.Findings[0].Answer != "" || rec.Findings[0].AnsweredBy != "" {
				t.Errorf("findings %+v", rec.Findings)
			}
		})
		t.Run(tc.name+", pause", func(t *testing.T) {
			h := newHarness(t, setting)
			h.runner.script = reviewerAsksOnce(ownerNeeded(ownerQuestion(tc.options, tc.extra)))
			rec := requireState(t, h.start(), runrec.StatePaused)
			if rec.Pending == nil || rec.Pending.Kind != runrec.PendingQuestion || len(rec.Questions) != 1 || rec.Questions[0].Answer != "" || rec.Questions[0].AnsweredBy != "" {
				t.Errorf("pending %+v, questions %+v", rec.Pending, rec.Questions)
			}
		})
	}

	t.Run("blocker with no options, pause", func(t *testing.T) {
		h := newHarness(t, autoAnswerOn)
		reviewerSays(h, review("- [owner blocker] Drop the wire field?\n  Routine: yes", "nothing", "nothing", "nothing"))
		rec := requireState(t, h.start(), runrec.StatePaused)
		for _, q := range rec.Questions {
			if q.AnsweredBy != "" || q.Answer != "" {
				t.Errorf("a blocker with no options was answered: %+v", q)
			}
		}
	})
}

// ork answers a role's routine question once in a round: when the resumed role
// asks a second marked question in the same round, the run pauses for the owner.
func TestRoutineAnswerOncePerRoleAndRound(t *testing.T) {
	h := newHarness(t, autoAnswerOn)
	h.runner.script = func(req Request, _ int) (Result, error) {
		if req.Role == RoleReviewer {
			return Result{Exit: ExitOK, Session: "sess-reviewer", Report: ownerNeeded(ownerQuestion(routineOptions, "\nRoutine: yes"))}, nil
		}
		return Result{}, nil
	}
	rec := requireState(t, h.start(), runrec.StatePaused)
	if got, want := h.runner.roles(), []string{"implementer-1", "reviewer-1", "reviewer-1"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("role rounds %v, want %v", got, want)
	}
	if len(rec.Questions) != 2 || rec.Questions[0].AnsweredBy != runrec.AnsweredByOrk || rec.Questions[1].Answer != "" || rec.Questions[1].AnsweredBy != "" {
		t.Errorf("questions %+v", rec.Questions)
	}
	if rec.Pending == nil || rec.Pending.Kind != runrec.PendingQuestion {
		t.Errorf("pending %+v", rec.Pending)
	}
}

// A routine question queued behind a sibling's owner question is answered by
// ork once it becomes the pause, so the run never waits on it (S1899).
func TestRoutineQueuedQuestionAnsweredByOrk(t *testing.T) {
	h := newHarness(t, autoAnswerOn, func(o *harnessOpts) {
		o.routesFor = func(P, W string) []clitest.Route {
			return []clitest.Route{{Tool: "slicer", Args: []string{"show", item, "--json", "--lean", "--root", W}, Stdout: uiSliceJSON(tuiFiles)}}
		}
	})
	h.cfg.Lineup[RoleUI] = []runrec.LineupEntry{{Vendor: "claude", Model: "opus", Effort: "medium"}}
	e, err := New(context.Background(), h.deps, h.cfg)
	if err != nil {
		t.Fatal(err)
	}
	h.runner.script = func(req Request, _ int) (Result, error) {
		if req.Role != RoleReviewer && req.Role != RoleUI {
			return Result{}, nil
		}
		if strings.Contains(req.Brief, "Owner answer") {
			return Result{}, nil
		}
		if req.Role == RoleReviewer {
			return Result{Exit: ExitOK, Session: "sess-reviewer", Report: strings.Replace(cleanReview, "none", queuedQuestion("question-reviewer"), 1)}, nil
		}
		// The UI pass asks once the reviewer's owner question has paused the run,
		// so its routine question is queued behind that pause.
		for deadline := time.Now().Add(2 * time.Second); time.Now().Before(deadline); time.Sleep(time.Millisecond) {
			if e.Snapshot().State == runrec.StatePaused {
				break
			}
		}
		return Result{Exit: ExitOK, Session: "sess-ui", Report: strings.Replace(cleanReview, "none", queuedQuestion("question-ui")+"\nRoutine: yes", 1)}, nil
	}
	if err := e.Run(context.Background()); err != nil {
		t.Fatal(err)
	}
	rec := requireState(t, e, runrec.StatePaused)
	if rec.Pending == nil || rec.Pending.Role != RoleReviewer || len(rec.QueuedQuestions) != 1 {
		t.Fatalf("pending %+v queue %+v, want the reviewer's pause with the UI question queued", rec.Pending, rec.QueuedQuestions)
	}
	if err := e.Answer(context.Background(), "answer-reviewer"); err != nil {
		t.Fatal(err)
	}
	rec = requireState(t, e, runrec.StateAwaitingApproval)
	for _, q := range rec.Questions {
		switch q.Role {
		case RoleReviewer:
			if q.AnsweredBy != "" || q.Answer != "answer-reviewer" {
				t.Errorf("owner question: %+v", q)
			}
		case RoleUI:
			if q.AnsweredBy != runrec.AnsweredByOrk || q.Answer != "1 - stdlib" {
				t.Errorf("queued routine question: %+v, want ork's answer 1 - stdlib", q)
			}
		}
	}
}
