// SPDX-License-Identifier: GPL-3.0-or-later

package engine

import (
	"context"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/squalor-xyz/ork/internal/clirun"
	"github.com/squalor-xyz/ork/internal/runrec"
)

// Local help (S1921, adj 1630): a local implementer or part round may stop with
// one question. A read-only cloud session answers it, and ork starts the local
// role again in the same round with the question and the answer.

// helpEntry is the helper's only lineup row (adj 1630).
var helpEntry = runrec.LineupEntry{Vendor: "claude", Model: "haiku", Effort: "high"}

// helpLimit is the number of helps of one round and part (adj 1630).
const helpLimit = 1

const helpOffer = "When you cannot go on without help, write only a `## Help needed` section with one question, what you tried and the paths involved, then `## Owner needed` with \"none\". A cloud model answers the question, and ork starts you again in this round. You get one help in this round. Owner decisions still go under `## Owner needed`."

// takesHelp reports whether a round of r on vendor may ask for help: a local
// implementer (a split run's lead included) or part, but not the finish step.
func takesHelp(r round, vendor string) bool {
	return IsLocalVendor(vendor) && (r.role == RoleImplementer || r.role == RolePart) && !r.finish
}

// helpQuestion returns the body of a report's Help needed section. It is empty
// when the section is missing or says none, and when the report also asks the
// owner: the owner's question wins.
func helpQuestion(text string) string {
	body, _ := section(text, "## Help needed")
	if isNone(body) {
		return ""
	}
	if owner, _ := ownerBody(text); owner != "" {
		return ""
	}
	return strings.TrimSpace(body)
}

// helpCount counts the help rounds of r's round and part.
func helpCount(rec runrec.Record, r round) int {
	n := 0
	for _, old := range rec.Roles {
		if old.Role == RoleHelp && old.Round == r.n && old.Part == r.part {
			n++
		}
	}
	return n
}

// helpSection is the brief section of a round that takes help: the offer while
// the round has a help left, else the question it asked and the answer.
func (e *Engine) helpSection(rec runrec.Record, r round) BriefSection {
	if helpCount(rec, r) < helpLimit {
		return BriefSection{Title: "Help", Body: helpOffer}
	}
	reply := "No answer is available. Finish without help."
	// A helper that did not exit ok, or wrote nothing, has no report.
	if text, _, err := e.refusedReport(rec, RoleHelp, r.n, r.part); err == nil {
		reply = "The answer:\n\n" + strings.TrimSpace(text)
	}
	return BriefSection{Title: "Help answer", Body: "You asked for help in this round:\n\n" + e.answeredHelpQuestion(rec, r) + "\n\n" + reply + "\n\nThere is no more help in this round."}
}

// answeredHelpQuestion is the question the round's helper was given: that of the
// newest report of the role, round and part that asks and is older than the
// helper. A later question got no helper.
func (e *Engine) answeredHelpQuestion(rec runrec.Record, r round) string {
	helper := slices.IndexFunc(rec.Roles, func(old runrec.RoleRecord) bool {
		return old.Role == RoleHelp && old.Round == r.n && old.Part == r.part
	})
	for i := helper - 1; i >= 0; i-- {
		old := rec.Roles[i]
		if !r.is(old) || old.Report == "" {
			continue
		}
		if b, err := clirun.ReadRegularFile(filepath.Join(e.run.Dir(), old.Report)); err == nil {
			if q := helpQuestion(string(b)); q != "" {
				return q
			}
		}
	}
	return ""
}

// askForHelp runs the helper on question, then the local round r again, in a
// fresh session, with the same pending context. A helper that paused or stopped
// the run ends the round here.
func (e *Engine) askForHelp(ctx context.Context, r round, question string, pend *runrec.Pending) (outcome, error) {
	help := round{role: RoleHelp, part: r.part, n: r.n, state: r.state, task: r.task + " help", parent: r.parent, concurrent: r.concurrent,
		sections: []BriefSection{{Title: "Question", Body: question}}}
	if _, err := e.runRound(ctx, help, nil); err != nil {
		return outcome{}, err
	}
	if state := e.run.Snapshot().State; state == runrec.StatePaused || state == runrec.StateStopped {
		return outcome{}, nil
	}
	return e.runRound(ctx, r, pend)
}

// siblingPartRan reports whether another part of a split run was running at any
// time since since. It writes the shared worktree, so a changed tree is then not
// the helper's doing.
func siblingPartRan(rec runrec.Record, part string, since time.Time) bool {
	return slices.ContainsFunc(rec.Roles, func(old runrec.RoleRecord) bool {
		return old.Role == RolePart && old.Part != part && (old.Running() || !old.EndedAt.Before(since))
	})
}
