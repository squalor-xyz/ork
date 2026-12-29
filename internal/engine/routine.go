// SPDX-License-Identifier: GPL-3.0-or-later

package engine

import (
	"context"
	"fmt"
	"os"
	"strings"

	"github.com/squalor-xyz/ork/internal/registry"
	"github.com/squalor-xyz/ork/internal/runrec"
)

// routineMark is the line a role writes to mark its owner question routine
// (S1899; adj 1270, questions.routine-mark). It must stand alone, with no list
// marker. Any other Routine: text marks nothing.
const routineMark = "Routine: yes"

// RoutineDecider is the adj decider of an answer ork files under the owner's
// standing delegation (S2142; adj 1456).
const RoutineDecider = "ork-autopilot"

// routineMajorAreas are the decision key areas that are major: a question keyed
// in one of them waits for the owner (S2142; adj 1460). The list is fixed in code.
var routineMajorAreas = map[string]bool{"stack": true, "release": true, "scope": true, "boundary": true, "vendor": true, "launch": true}

// routineMajorKey reports whether key sits in a major area. The area is the text
// before the key's first dot.
func routineMajorKey(key string) bool {
	area, _, _ := strings.Cut(key, ".")
	return routineMajorAreas[area]
}

// routineEligible reports whether ork answers ask on its own, under the decision
// key key. The role must have marked the question routine, and its recommended
// option must be in range. With the project's auto_answer_routine setting (S2142;
// adj 1410) a keyless question is eligible whatever its tag, and a keyed one is
// eligible when its key is not major and the project uses adj. Otherwise the
// auto-answer setting applies: a keyless question whose recommended option is a
// keep option (S1881).
func routineEligible(proj registry.Project, ask *runrec.OwnerQuestion, key string) bool {
	if ask == nil || !ask.Routine || ask.Recommend < 1 || ask.Recommend > len(ask.Options) {
		return false
	}
	if proj.AutoAnswerRoutine {
		return key == "" || (proj.Adj && !routineMajorKey(key))
	}
	return proj.AutoAnswer && key == "" && !ask.Options[ask.Recommend-1].Change
}

// RoutineDraft reads the decision text of a spec draft whose owner questions are
// all routine (S2142; adj 1451): each is marked, none has a key in a major area,
// none carries an adj check line, and the text holds a question block. The text
// has one line per question, its key or its number when it has none, then the
// recommended option. It reports false otherwise.
func RoutineDraft(ownerNeeded string) (string, bool) {
	if strayKeyOrNote(ownerNeeded) {
		return "", false
	}
	questions, err := ParseOwnerQuestions(ownerNeeded)
	if err != nil {
		return "", false
	}
	var lines []string
	for i, q := range questions {
		if q.Ask == nil || !q.Ask.Routine || (q.Key != "" && routineMajorKey(q.Key)) || hasAdjCheckLine(q.Text) {
			return "", false
		}
		who := q.Key
		if who == "" {
			who = fmt.Sprintf("#%d", i+1)
		}
		lines = append(lines, fmt.Sprintf("%s: %d - %s", who, q.Ask.Recommend, q.Ask.Options[q.Ask.Recommend-1].Label))
	}
	return strings.Join(lines, "\n"), true
}

// strayKeyOrNote reports whether a line above the first Question: line holds a
// decision key or an adj check note. ParseOwnerQuestions drops those lines, so
// RoutineDraft checks them itself (S2142 review). A key there is treated as not
// routine, whatever area it is in.
func strayKeyOrNote(text string) bool {
	for _, line := range strings.Split(text, "\n") {
		t := strings.TrimSpace(line)
		if strings.HasPrefix(t, "Question:") {
			return false
		}
		if strings.HasPrefix(t, "Decision key:") || strings.HasPrefix(t, "adj check ") {
			return true
		}
	}
	return false
}

// hasAdjCheckLine reports whether a line of text starts with adj check, the note
// checkDraftKeys adds for a key that is taken or unreadable.
func hasAdjCheckLine(text string) bool {
	for _, line := range strings.Split(text, "\n") {
		if strings.HasPrefix(strings.TrimSpace(line), "adj check ") {
			return true
		}
	}
	return false
}

// routineSection is the Routine questions brief section of a project with the
// routine setting (S2142; adj 1410). A role's brief carries it, and so does a
// spec draft's.
func routineSection() BriefSection {
	return BriefSection{Title: "Routine questions", Body: "This section overrides any other rule about the `Routine: yes` line. " +
		"Add the line `Routine: yes` alone, inside the block after `Question:`, on every question that is not major, whatever option is recommended, with or without a `Decision key:`. " +
		"A question is major when it adds a dependency, reverses a decided adj record, sets release, tag or vendor timing, takes a destructive or external action (a write to another repository is one), sets the project's direction or widens an allowlist. " +
		"When unsure, leave the line out."}
}

// fileRoutineAnswer records a keyed routine answer in adj as ork's own (S2142; adj
// 1456): it asks the key and decides it with RoutineDecider, and the rationale cites
// the owner's standing delegation. It refuses, so the question stays with the owner,
// when file_answers is off and when adj holds the key as decided, open or closed. A
// failed adj call is written to stderr and also leaves the question to the owner.
// It returns the adj record and whether ork filed the answer.
func (e *Engine) fileRoutineAnswer(ctx context.Context, key, title, ref, question, text string) (int, bool) {
	if !e.proj.Adj {
		return 0, false
	}
	if e.d.FileAnswers != nil && !e.d.FileAnswers() {
		return 0, false
	}
	root := e.AdjRoot()
	// ork reads the key once and acts only on that read (adj 1456). decideInAdj would
	// read it again, and act on a record that appeared in between.
	c := e.d.Adj
	state, _, err := c.Check(ctx, e.wr, root, key)
	if err != nil {
		fmt.Fprintf(os.Stderr, "autopilot: answer to %s not filed in adj: %v\n", key, err)
		return 0, false
	}
	if state != "not found" {
		return 0, false
	}
	why := fmt.Sprintf("Answered by ork on %s under the owner's standing delegation (project setting auto_answer_routine): %s", e.d.now().Format("2006-01-02"), title)
	id, err := c.Ask(ctx, e.wr, root, title, key, ref, question, RoutineDecider)
	if err == nil {
		err = c.Decide(ctx, e.wr, root, id, text, why, RoutineDecider)
	}
	if err != nil {
		fmt.Fprintf(os.Stderr, "autopilot: answer to %s not filed in adj: %v\n", key, err)
		return 0, false
	}
	return id, true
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
	ask := rec.Pending.Ask
	text := routineAnswerText(ask)
	if key := rec.Pending.Key; key != "" {
		// A keyed answer is filed in adj before it is given (S2142). When adj does not
		// take it, ork clears the mark on this pause, so the owner gets the question.
		id, filed := e.fileRoutineAnswer(ctx, key, ask.Title, rec.Item, rec.Pending.Question, text)
		if !filed {
			return false, e.run.Update(func(r *runrec.Record) {
				if r.Pending != nil && r.Pending.Ask != nil {
					declined := *r.Pending.Ask
					declined.Routine = false
					r.Pending.Ask = &declined
				}
			})
		}
		if err := e.run.Update(func(r *runrec.Record) {
			if r.Pending != nil {
				r.Pending.AdjID = id
			}
		}); err != nil {
			return false, err
		}
	}
	// ork's own answer grants no read path (adj 1274).
	if err := e.answerQuestion(ctx, text, runrec.AnsweredByOrk, nil); err != nil {
		return false, err
	}
	return true, nil
}
