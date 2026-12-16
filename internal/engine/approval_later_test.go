// SPDX-License-Identifier: GPL-3.0-or-later

package engine

import (
	"context"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/squalor-xyz/ork/internal/clitest"
	"github.com/squalor-xyz/ork/internal/runrec"
)

// S316 (*proposed*; adj 233, 234): the owner defers every open human check in
// one step, with MarkOpenLater or with ApproveLater, which then approves.

func checkStates(card *runrec.ApprovalCard) []string {
	var got []string
	for _, c := range card.HumanChecks {
		got = append(got, c.State)
	}
	return got
}

func TestMarkOpenLaterChangesOnlyTheOpenChecks(t *testing.T) {
	h := newHarness(t, withHumanChecks(checkOne, checkTwo, checkThree))
	e := h.start()
	if err := e.MarkCheck(1, runrec.CheckTicked); err != nil {
		t.Fatal(err)
	}
	if err := e.MarkCheck(2, runrec.CheckLater); err != nil {
		t.Fatal(err)
	}
	deferred, err := e.MarkOpenLater()
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"3. " + checkThree}; !reflect.DeepEqual(deferred, want) {
		t.Errorf("deferred %q, want %q", deferred, want)
	}
	want := []string{runrec.CheckTicked, runrec.CheckLater, runrec.CheckLater}
	if got := checkStates(e.Snapshot().Card); !reflect.DeepEqual(got, want) {
		t.Errorf("states %q, want %q", got, want)
	}
	// Nothing is open now: a second call changes nothing and names nothing.
	if deferred, err := e.MarkOpenLater(); err != nil || len(deferred) != 0 {
		t.Errorf("second call: %q, %v", deferred, err)
	}
	if got := checkStates(e.Snapshot().Card); !reflect.DeepEqual(got, want) {
		t.Errorf("states after the second call %q, want %q", got, want)
	}
	// The slice is still awaiting approval: marking does not approve.
	rec := requireState(t, e, runrec.StateAwaitingApproval)
	if len(rec.Approvals) != 0 {
		t.Errorf("approvals %+v", rec.Approvals)
	}
}

// The state it writes is the state ork check RUN N later writes.
func TestMarkOpenLaterWritesWhatMarkCheckLaterWrites(t *testing.T) {
	one := newHarness(t, withHumanChecks(checkOne, checkTwo))
	a := one.start()
	if _, err := a.MarkOpenLater(); err != nil {
		t.Fatal(err)
	}
	two := newHarness(t, withHumanChecks(checkOne, checkTwo))
	b := two.start()
	for n := 1; n <= 2; n++ {
		if err := b.MarkCheck(n, runrec.CheckLater); err != nil {
			t.Fatal(err)
		}
	}
	if got, want := a.Snapshot().Card.HumanChecks, b.Snapshot().Card.HumanChecks; !reflect.DeepEqual(got, want) {
		t.Errorf("card checks %+v, want %+v", got, want)
	}
	// The follow-up list is built from the card, so it is the same too.
	if got, want := laterChecks(a.Snapshot().Card), laterChecks(b.Snapshot().Card); len(got) != 2 || !reflect.DeepEqual(got, want) {
		t.Errorf("follow-up list %q, want %q", got, want)
	}
}

func TestMarkOpenLaterNamesTheFirst80CharactersOfAText(t *testing.T) {
	long := strings.Repeat("abcdefghij", 10)
	h := newHarness(t, withHumanChecks(long, checkOne))
	deferred, err := h.start().MarkOpenLater()
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"1. " + long[:80] + "...", "2. " + checkOne}
	if !reflect.DeepEqual(deferred, want) {
		t.Errorf("deferred %q, want %q", deferred, want)
	}
}

func TestMarkOpenLaterIsRefusedOutsideAwaitingApproval(t *testing.T) {
	h := newHarness(t, withHumanChecks(checkOne))
	e, err := New(context.Background(), h.deps, h.cfg)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := e.MarkOpenLater(); err == nil || !strings.Contains(err.Error(), "not awaiting approval") {
		t.Errorf("before the run: %v", err)
	}
}

func TestApproveLaterDefersOpenChecksAndApproves(t *testing.T) {
	h := newHarness(t, withHumanChecks(checkOne, checkTwo))
	e := h.start()
	deferred, err := e.ApproveLater(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"1. " + checkOne, "2. " + checkTwo}; !reflect.DeepEqual(deferred, want) {
		t.Errorf("deferred %q, want %q", deferred, want)
	}
	rec := requireState(t, e, runrec.StateCommitted)
	if got, want := checkStates(rec.Card), []string{runrec.CheckLater, runrec.CheckLater}; !reflect.DeepEqual(got, want) {
		t.Errorf("states %q, want %q", got, want)
	}
	// The slicer note records them as later, as a per-check mark does.
	notes := h.calls("slicer", "note")
	if len(notes) != 1 || !strings.Contains(noteText(notes[0]), "later: "+checkOne) || !strings.Contains(noteText(notes[0]), "later: "+checkTwo) {
		t.Errorf("notes %v", notes)
	}
}

func TestApproveLaterKeepsTickedAndLaterChecks(t *testing.T) {
	h := newHarness(t, withHumanChecks(checkOne, checkTwo, checkThree))
	e := h.start()
	if err := e.MarkCheck(1, runrec.CheckTicked); err != nil {
		t.Fatal(err)
	}
	if err := e.MarkCheck(2, runrec.CheckLater); err != nil {
		t.Fatal(err)
	}
	deferred, err := e.ApproveLater(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"3. " + checkThree}; !reflect.DeepEqual(deferred, want) {
		t.Errorf("deferred %q, want %q", deferred, want)
	}
	rec := requireState(t, e, runrec.StateCommitted)
	if got, want := checkStates(rec.Card), []string{runrec.CheckTicked, runrec.CheckLater, runrec.CheckLater}; !reflect.DeepEqual(got, want) {
		t.Errorf("states %q, want %q", got, want)
	}
}

func TestApproveLaterWithNoChecksApprovesAsBefore(t *testing.T) {
	h := newHarness(t)
	e := h.start()
	deferred, err := e.ApproveLater(context.Background())
	if err != nil || len(deferred) != 0 {
		t.Fatalf("deferred %q, err %v", deferred, err)
	}
	rec := requireState(t, e, runrec.StateCommitted)
	if len(rec.Approvals) != 1 {
		t.Errorf("approvals %+v", rec.Approvals)
	}
}

// A refused plain approval names the way out.
func TestApprovalRefusalMentionsLaterChecks(t *testing.T) {
	h := newHarness(t, withHumanChecks(checkOne, checkTwo))
	err := h.start().Approve(context.Background())
	if err == nil || !strings.Contains(err.Error(), "2 human checks still open") || !strings.Contains(err.Error(), "--later-checks") ||
		!strings.Contains(err.Error(), "1. "+checkOne) || !strings.Contains(err.Error(), "2. "+checkTwo) {
		t.Fatalf("refusal: %v", err)
	}
}

// S1881 (adj 1169): an owner finding answered with a [change] option never lands
// without a fix round whose note holds the answer.
const changeNote = "Owner answer to finding 1 (Cap the list): "

func capFinding() runrec.Finding {
	return runrec.Finding{Kind: runrec.FindingOwner, Role: RoleReviewer, Round: 1, Title: "Cap the list", Ask: &runrec.OwnerQuestion{
		Title: "Cap the list",
		Options: []runrec.Option{
			{Label: "as-is", Summary: "leave it"},
			{Label: "cap", Summary: "limit to 2 lines", Change: true},
			{Label: "untagged", Summary: "an old report"},
		},
		Recommend: 1, Reason: "it works",
	}}
}

func addFinding(t *testing.T, e *Engine, f runrec.Finding) {
	t.Helper()
	if err := e.run.Update(func(r *runrec.Record) { r.Findings = append(r.Findings, f) }); err != nil {
		t.Fatal(err)
	}
}

func answerFinding(t *testing.T, e *Engine, n int, text string) {
	t.Helper()
	if _, err := e.AnswerFinding(context.Background(), n, text, "jon"); err != nil {
		t.Fatal(err)
	}
}

func TestAnswerChangeOptionStartsFix(t *testing.T) {
	for _, answer := range []string{"2 - cap", "cap: limit to 2 lines"} {
		t.Run(answer, func(t *testing.T) {
			h := newHarness(t)
			e := h.start()
			requireState(t, e, runrec.StateAwaitingApproval)
			addFinding(t, e, capFinding())
			answerFinding(t, e, 1, answer)
			rec := requireState(t, e, runrec.StateImplement)
			if len(rec.Fixes) != 1 || rec.Fixes[0].Note != changeNote+answer || rec.Fixes[0].Round != 2 || rec.Findings[0].FixRound != 2 {
				t.Fatalf("fixes %+v, finding %+v", rec.Fixes, rec.Findings[0])
			}
			if err := e.Run(context.Background()); err != nil {
				t.Fatal(err)
			}
			requireState(t, e, runrec.StateAwaitingApproval)
			if got, want := h.runner.roles(), []string{"implementer-1", "reviewer-1", "gate-1", "implementer-2", "gate-2"}; !reflect.DeepEqual(got, want) {
				t.Errorf("roles %q, want %q", got, want)
			}
		})
	}
}

// S1901 (adj 1169): the gate of a fix round that a change answer started is
// told the chosen option, and fails a diff that does not make it. Its brief does
// not repeat the answer as an Owner fix request.
func TestGateBriefAsksForTheChangeAnswer(t *testing.T) {
	// The second answer says more than its option: the owner's words reach the gate.
	for _, answer := range []string{"2 - cap", "2 - cap, but at 5 lines, not 2"} {
		t.Run(answer, func(t *testing.T) {
			h := newHarness(t)
			e := h.start()
			requireState(t, e, runrec.StateAwaitingApproval)
			addFinding(t, e, capFinding())
			answerFinding(t, e, 1, answer)
			requireState(t, e, runrec.StateImplement)
			if err := e.Run(context.Background()); err != nil {
				t.Fatal(err)
			}
			requireState(t, e, runrec.StateAwaitingApproval)
			var gate1, gate2 string
			for _, req := range h.runner.requests() {
				if req.Role != RoleGate {
					continue
				}
				switch req.Round {
				case 1:
					gate1 = req.Brief
				case 2:
					gate2 = req.Brief
				}
			}
			if gate2 == "" {
				t.Fatalf("no gate-2 request among %v", h.runner.roles())
			}
			var lines []string
			in := false
			for _, line := range strings.Split(gate2, "\n") {
				if strings.HasPrefix(line, "## ") {
					in = line == "## Owner change answers"
				}
				if in {
					lines = append(lines, line)
				}
			}
			if len(lines) == 0 {
				t.Fatalf("gate-2 brief lacks the Owner change answers section")
			}
			section := strings.Join(lines, "\n")
			for _, want := range []string{"Cap the list", "cap: limit to 2 lines", "Owner's answer: " + answer, "VERDICT: FAIL"} {
				if !strings.Contains(section, want) {
					t.Errorf("Owner change answers section lacks %q", want)
				}
			}
			if strings.Contains(gate2, "## Owner fix request") {
				t.Errorf("gate-2 brief repeats the answer as an owner fix request")
			}
			if strings.Contains(gate1, "## Owner change answers") {
				t.Errorf("gate-1 brief names a change answer")
			}
		})
	}
}

// ork:passes-on-base
// S1901: once a gate has passed a change answer's fix round, the next round's
// gate gets no Owner change answers section for it, and the owner's fix on the
// card is sent alone.
func TestOwnerFixAfterAPassedChangeAnswerNamesOnlyTheFix(t *testing.T) {
	h := newHarness(t)
	e := h.start()
	addFinding(t, e, capFinding())
	answerFinding(t, e, 1, "2 - cap")
	if err := e.Run(context.Background()); err != nil {
		t.Fatal(err)
	}
	requireState(t, e, runrec.StateAwaitingApproval)
	if err := e.Fix(context.Background(), "Rename the flag."); err != nil {
		t.Fatal(err)
	}
	requireState(t, e, runrec.StateAwaitingApproval)
	reqs := h.runner.requests()
	gate := reqs[len(reqs)-1]
	if gate.Role != RoleGate || gate.Round != 3 {
		t.Fatalf("last request %s-%d, want gate-3 (%v)", gate.Role, gate.Round, h.runner.roles())
	}
	if strings.Contains(gate.Brief, "## Owner change answers") || strings.Contains(gate.Brief, changeNote) {
		t.Errorf("gate-3 brief repeats the passed change answer")
	}
	if !strings.Contains(gate.Brief, "## Owner fix request") || !strings.Contains(gate.Brief, "Rename the flag.") {
		t.Errorf("gate-3 brief lacks the owner fix request")
	}
}

// The forms of an answer that pick an option, as clients write them.
func TestChangeAnswerForms(t *testing.T) {
	ask := capFinding().Ask
	for answer, want := range map[string]bool{
		"2": true, "2 - cap": true, "2: the cap": true, "2. cap": true, "2 widen-now": true,
		"cap: limit to 2 lines": true, "cap": true, "Cap": true,
		"1": false, "1 - as-is": false, "3": false, "4": false, "as-is": false,
		"2.5 lines": false, "20": false, "no more than 2": false, "cap it at 3": false,
	} {
		if got := changeAnswer(ask, answer); got != want {
			t.Errorf("changeAnswer(%q) = %v, want %v", answer, got, want)
		}
	}
}

// ork:passes-on-base
func TestAnswerKeepOptionNoFix(t *testing.T) {
	for _, answer := range []string{"1 - as-is", "3 - untagged", "ask me again next week"} {
		t.Run(answer, func(t *testing.T) {
			env := newGateEnv(t, autoLandCheckBody)
			addFinding(t, env.e, capFinding())
			answerFinding(t, env.e, 1, answer)
			rec := env.runToRest()
			if rec.State != runrec.StateCommitted || len(rec.Fixes) != 0 || rec.Findings[0].Answer != answer {
				t.Fatalf("state %q (reason %q), fixes %+v, finding %+v", rec.State, rec.Reason, rec.Fixes, rec.Findings[0])
			}
		})
	}
	t.Run("awaiting approval", func(t *testing.T) {
		e := newHarness(t).start()
		addFinding(t, e, capFinding())
		answerFinding(t, e, 1, "1 - as-is")
		rec := requireState(t, e, runrec.StateAwaitingApproval)
		if len(rec.Fixes) != 0 || rec.Findings[0].Answer != "1 - as-is" {
			t.Errorf("fixes %+v, finding %+v", rec.Fixes, rec.Findings[0])
		}
	})
}

func TestChangeAnswerBeforeGateHoldsAutoLand(t *testing.T) {
	t.Run("auto-land", func(t *testing.T) {
		env := newGateEnv(t, autoLandCheckBody)
		// The review that raised the findings ran before the gate.
		writeFile(t, filepath.Join(env.run.Dir(), "reviewer-1.md"), cleanReview)
		if err := env.run.Update(func(r *runrec.Record) {
			at := env.e.d.now()
			r.Roles = append(r.Roles, runrec.RoleRecord{Role: RoleReviewer, Round: 1, Vendor: "claude", Model: "opus", Effort: "medium", Exit: string(ExitOK), Report: "reviewer-1.md", StartedAt: at, EndedAt: at})
		}); err != nil {
			t.Fatal(err)
		}
		addFinding(t, env.e, capFinding())
		second := capFinding()
		second.Title = "Cap the log"
		addFinding(t, env.e, second)
		gates := 0
		env.runner.script = func(req Request, n int) (Result, error) {
			if req.Role != RoleGate {
				return Result{}, nil
			}
			// The owner answers while the gate is still working.
			if gates++; gates == 1 {
				answerFinding(t, env.e, 1, "2 - cap")
				answerFinding(t, env.e, 2, "2")
				if env.e.autoLandReady(env.e.Snapshot(), &runrec.ApprovalCard{}) {
					t.Error("ready to auto-land with a change answer not applied")
				}
			}
			return Result{}, nil
		}
		rec := env.runToRest()
		want := changeNote + "2 - cap\nOwner answer to finding 2 (Cap the log): 2"
		if len(rec.Fixes) != 1 || rec.Fixes[0].Note != want || rec.Findings[0].FixRound != 2 || rec.Findings[1].FixRound != 2 {
			t.Fatalf("state %q (reason %q), fixes %+v, findings %+v", rec.State, rec.Reason, rec.Fixes, rec.Findings)
		}
		// implementer-3 is the finish step, after the fix round's gate.
		if got, want := env.runner.roles(), []string{"gate-1", "implementer-2", "gate-2", "implementer-3"}; !reflect.DeepEqual(got, want) {
			t.Errorf("roles %q, want %q", got, want)
		}
		// The pass after the fix round has no new change answer, so it lands.
		if rec.State != runrec.StateCommitted || rec.LandedAt.IsZero() {
			t.Errorf("state %q (reason %q), want a landed run", rec.State, rec.Reason)
		}
	})
	t.Run("auto-land off", func(t *testing.T) {
		h := newHarness(t)
		e, err := New(context.Background(), h.deps, h.cfg)
		if err != nil {
			t.Fatal(err)
		}
		addFinding(t, e, capFinding())
		answerFinding(t, e, 1, "2 - cap")
		if err := e.Run(context.Background()); err != nil {
			t.Fatal(err)
		}
		rec := requireState(t, e, runrec.StateAwaitingApproval)
		if len(rec.Fixes) != 1 || rec.Fixes[0].Note != changeNote+"2 - cap" || rec.Round != 2 {
			t.Errorf("round %d, fixes %+v", rec.Round, rec.Fixes)
		}
	})
}

// At the round limit no fix round can start: the run waits and says why.
func TestChangeAnswerAtTheRoundLimitStaysAwaitingApproval(t *testing.T) {
	const reason = "owner change answer not applied: round limit reached"
	t.Run("answered on the card", func(t *testing.T) {
		h := newHarness(t)
		h.deps.MaxRounds = 1
		e := h.start()
		addFinding(t, e, capFinding())
		answerFinding(t, e, 1, "2 - cap")
		rec := requireState(t, e, runrec.StateAwaitingApproval)
		if rec.Reason != reason || len(rec.Fixes) != 0 || rec.Findings[0].FixRound != 0 {
			t.Errorf("reason %q, fixes %+v, finding %+v", rec.Reason, rec.Fixes, rec.Findings[0])
		}
	})
	t.Run("answered before the gate", func(t *testing.T) {
		env := newGateEnv(t, autoLandCheckBody)
		env.e.d.MaxRounds = 1
		addFinding(t, env.e, capFinding())
		answerFinding(t, env.e, 1, "2 - cap")
		rec := env.runToRest()
		if rec.State != runrec.StateAwaitingApproval || rec.Reason != reason || len(rec.Fixes) != 0 || len(rec.Approvals) != 0 {
			t.Errorf("state %q, reason %q, fixes %+v, approvals %+v", rec.State, rec.Reason, rec.Fixes, rec.Approvals)
		}
	})
}

// An approval that fails after the checks were deferred puts them back, so the
// owner who never saw the list is not left with checks marked later.
func TestApproveLaterRestoresTheChecksWhenTheApprovalFails(t *testing.T) {
	h := newHarness(t, withHumanChecks(checkOne, checkTwo), func(o *harnessOpts) {
		o.routes = append(o.routes, clitest.Route{Tool: "slicer", Args: []string{"note", item}, Prefix: true, Stderr: "slicer: cannot write the note\n", Exit: 1})
	})
	e := h.start()
	if err := e.MarkCheck(1, runrec.CheckTicked); err != nil {
		t.Fatal(err)
	}
	if _, err := e.ApproveLater(context.Background()); err == nil {
		t.Fatal("approval with a failing note succeeded")
	}
	rec := requireState(t, e, runrec.StateAwaitingApproval)
	if got, want := checkStates(rec.Card), []string{runrec.CheckTicked, ""}; !reflect.DeepEqual(got, want) {
		t.Errorf("states %q, want %q", got, want)
	}
}
