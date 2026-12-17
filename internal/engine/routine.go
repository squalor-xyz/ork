// SPDX-License-Identifier: GPL-3.0-or-later

package engine

import (
	"context"
	"fmt"

	"github.com/squalor-xyz/ork/internal/registry"
	"github.com/squalor-xyz/ork/internal/runrec"
)

// routineMark is the line a role writes to mark its owner question routine
// (S1899; adj 1270, questions.routine-mark). It must stand alone, with no list
// marker. Any other Routine: text marks nothing.
const routineMark = "Routine: yes"

// routineEligible reports whether ork answers ask on its own, under the decision
// key key. The project must have the auto-answer setting, the role must have
// marked the question routine, the question must have no decision key, and its
// recommended option must be a keep option: an untagged option is keep (S1881).
func routineEligible(proj registry.Project, ask *runrec.OwnerQuestion, key string) bool {
	if !proj.AutoAnswer || ask == nil || !ask.Routine || key != "" {
		return false
	}
	if ask.Recommend < 1 || ask.Recommend > len(ask.Options) {
		return false
	}
	return !ask.Options[ask.Recommend-1].Change
}

// routineAnswerText is the answer ork gives an eligible question: its recommended
// option, as the owner gives an answer, N - LABEL (S1899).
func routineAnswerText(ask *runrec.OwnerQuestion) string {
	return fmt.Sprintf("%d - %s", ask.Recommend, ask.Options[ask.Recommend-1].Label)
}

// RoutineQuestion reports whether ork answers the question that rec rests on,
// with the recommended option (S1899; adj 1270). It is true for a paused run
// whose pending question is eligible and has no answer yet, unless ork has already
// answered a pausing question of the same role and round. A role that keeps
// asking then waits for the owner.
func RoutineQuestion(proj registry.Project, rec runrec.Record) bool {
	p := rec.Pending
	if rec.State != runrec.StatePaused || p == nil || p.Kind != runrec.PendingQuestion || p.Answer != "" || !routineEligible(proj, p.Ask, p.Key) {
		return false
	}
	for _, q := range rec.Questions {
		if q.AnsweredBy == runrec.AnsweredByOrk && q.Role == p.Role && q.Round == p.Round {
			return false
		}
	}
	return true
}

// routineAnswer answers the paused question with its recommended option, given by
// ork, when RoutineQuestion says so. It reports whether it answered. The caller
// holds e.mu.
func (e *Engine) routineAnswer(ctx context.Context) (bool, error) {
	rec := e.run.Snapshot()
	if !RoutineQuestion(e.proj, rec) {
		return false, nil
	}
	// ork's own answer grants no read path (adj 1274).
	if err := e.answerQuestion(ctx, routineAnswerText(rec.Pending.Ask), runrec.AnsweredByOrk, nil); err != nil {
		return false, err
	}
	return true, nil
}
