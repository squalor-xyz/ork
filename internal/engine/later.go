// SPDX-License-Identifier: GPL-3.0-or-later

package engine

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/squalor-xyz/ork/internal/runrec"
	"github.com/squalor-xyz/ork/internal/slicercli"
)

// questionText is the raw text of a finding's question, in the shape of an
// Owner needed block.
func questionText(ask *OwnerQuestion) string {
	var b strings.Builder
	fmt.Fprintf(&b, "Question: %s\nOptions:\n", ask.Title)
	for i, o := range ask.Options {
		fmt.Fprintf(&b, "%d. %s: %s\n", i+1, o.Label, o.Summary)
	}
	fmt.Fprintf(&b, "Recommend: %d - %s", ask.Recommend, ask.Reason)
	return b.String()
}

func findingKey(kind, title string) string {
	return kind + "\x00" + strings.ToLower(strings.Join(strings.Fields(title), " "))
}

// similarLaterIndex returns the index in findings of the first later finding
// whose title is similar to title (the word-set check of adj 493), or -1. It
// compares titles only and skips findings of other kinds.
func similarLaterIndex(findings []runrec.Finding, title string) int {
	for i, f := range findings {
		if f.Kind == runrec.FindingLater && similarTitles(title, f.Title, nearDuplicateMin) {
			return i
		}
	}
	return -1
}

// recordFindings keeps the owner findings that do not block and the later
// findings of a report in the run record, once each: a finding that a later
// round raises again under the same title is not added twice. A later finding
// whose title is similar to an earlier later finding of the run (word-set
// similarity 0.5, adj 493, S732 proposed) is merged into it: the first is kept
// and gains the line "Also reported by the ROLE in round N.". Owner findings
// match by exact title only. A fix finding goes to the fix round, and a blocker
// is asked by askBlocker. Each owner finding that is newly kept is asked in the
// relay ledger without a wait, once the record holds it (S223, proposed); it
// has no context of its own to cancel from, and a ledger write is advisory.
func (e *Engine) recordFindings(r round, t *Triaged) error {
	var add []runrec.Finding
	for _, f := range t.Owner {
		if !f.Blocker {
			add = append(add, runrec.Finding{Kind: runrec.FindingOwner, Title: f.Title, Text: f.Text, Ask: f.Ask, Key: f.Key})
		}
	}
	for _, f := range t.Later {
		add = append(add, runrec.Finding{Kind: runrec.FindingLater, Title: f.Title, Text: f.Text, Scores: f.Scores})
	}
	if len(add) == 0 {
		return nil
	}
	var kept []runrec.Finding
	err := e.run.Update(func(rr *runrec.Record) {
		kept = nil
		seen := map[string]bool{}
		for _, f := range rr.Findings {
			seen[findingKey(f.Kind, f.Title)] = true
		}
		for _, f := range add {
			k := findingKey(f.Kind, f.Title)
			if seen[k] {
				continue
			}
			seen[k] = true
			if f.Kind == runrec.FindingLater {
				if i := similarLaterIndex(rr.Findings, f.Title); i >= 0 {
					// The first finding keeps its place, filed state and scores. A
					// repeat is noted once per role and round, so a rerun adds nothing.
					if note := fmt.Sprintf("Also reported by the %s in round %d.", r.role, r.n); !strings.Contains(rr.Findings[i].Text, note) {
						rr.Findings[i].Text += "\n\n" + note
					}
					continue
				}
			}
			f.Role, f.Round, f.At = r.role, r.n, e.d.now()
			if f.Key == "" && routineEligible(e.proj, f.Ask, f.Key) {
				// ork answers a keyless routine question with its recommended option (S1899;
				// S2142). The answer is written with the finding, so no fix round takes it
				// unless it is a change answer.
				f.Answer, f.AnsweredAt, f.AnsweredBy = routineAnswerText(f.Ask), f.At, runrec.AnsweredByOrk
			}
			rr.Findings = append(rr.Findings, f)
			kept = append(kept, f)
		}
	})
	if err != nil {
		return err
	}
	for _, f := range kept {
		if f.Kind == runrec.FindingOwner {
			// A keyed routine answer is filed in adj before the ledger asks (S2142).
			if f.Key != "" && routineEligible(e.proj, f.Ask, f.Key) {
				e.answerRoutineFinding(context.Background(), f)
			}
			e.askFinding(context.Background(), f)
		}
	}
	return nil
}

// answerRoutineFinding gives the kept keyed owner finding f its recommended option
// as ork's own answer, once adj files it (S2142; adj 1456). It holds fileMu, and
// writes the answer only while the finding is still unanswered. A finding that adj
// does not take stays unanswered for the owner.
func (e *Engine) answerRoutineFinding(ctx context.Context, f runrec.Finding) {
	e.fileMu.Lock()
	defer e.fileMu.Unlock()
	k := findingKey(f.Kind, f.Title)
	unanswered := func(r runrec.Record) bool {
		for _, g := range r.Findings {
			if findingKey(g.Kind, g.Title) == k {
				return g.Answer == ""
			}
		}
		return false
	}
	rec := e.run.Snapshot()
	if !unanswered(rec) {
		return
	}
	text := routineAnswerText(f.Ask)
	if _, filed := e.fileRoutineAnswer(ctx, f.Key, f.Title, rec.Item, questionText(f.Ask), text); !filed {
		return
	}
	e.run.Update(func(r *runrec.Record) {
		if !unanswered(*r) {
			return
		}
		for i := range r.Findings {
			if findingKey(r.Findings[i].Kind, r.Findings[i].Title) == k {
				r.Findings[i].Answer, r.Findings[i].AnsweredAt, r.Findings[i].AnsweredBy = text, e.d.now(), runrec.AnsweredByOrk
				return
			}
		}
	})
}

// askBlocker pauses the slice on an owner finding that its report marks as a
// blocker, as a question with the finding's structured shape, or as a free-text
// question when the owner accepted it without options. After the answer the
// role runs again with it.
func (e *Engine) askBlocker(r round, f Finding) error {
	text := fmt.Sprintf("The %s's report marks this owner finding as a blocker.\n", r.role)
	if f.Context != "" {
		text += f.Context + "\n"
	}
	if f.Ask != nil {
		text += questionText(f.Ask)
	} else {
		// The owner kept a blocker that has no options (S298, *proposed*): a
		// free-text question with the finding's own text.
		text += f.Text
	}
	err := e.run.Update(func(rr *runrec.Record) {
		rr.Questions = append(rr.Questions, runrec.Question{Ask: f.Ask, Role: r.role, Round: r.n, Text: text, Key: f.Key, At: e.d.now()})
	})
	if err != nil {
		return err
	}
	return e.pause(runrec.Pending{
		Kind: runrec.PendingQuestion, State: r.state, Role: r.role, Round: r.n,
		Reason:   fmt.Sprintf("%s round %d has an owner finding that blocks", r.role, r.n),
		Question: text, Ask: f.Ask, Key: f.Key,
	})
}

// FileLater files the later finding n (one-based, in the record's findings)
// as a slice, after the owner confirmed it: `slicer add TITLE
// --discovered-from ITEM` in the project, then a Why section from the finding
// (`slicer promote`). slicer owns the new record; ork only runs the two calls
// and keeps the new id on the finding. The add key makes a retry return the
// slice that the first call filed. It does not wait for the run: a role may
// be running.
func (e *Engine) FileLater(ctx context.Context, n int) (string, error) {
	e.fileMu.Lock()
	defer e.fileMu.Unlock()
	rec := e.run.Snapshot()
	if n < 1 || n > len(rec.Findings) {
		return "", fmt.Errorf("run %s has no finding %d", rec.ID, n)
	}
	f := rec.Findings[n-1]
	if f.Kind != runrec.FindingLater {
		return "", fmt.Errorf("finding %d is an %s finding; only a later finding is filed as a slice", n, f.Kind)
	}
	if f.Filed != "" {
		return "", fmt.Errorf("finding %d is already filed as %s", n, f.Filed)
	}
	// The outline stays in the run directory; the publish writes the slice
	// in a temporary worktree of the upstream main and pushes it. The finding
	// is marked filed only after the publish succeeds.
	outline := fmt.Sprintf("## %s\n\n### Why\n\nRaised by the %s in round %d of ork run %s for %s (discovered from %s):\n\n%s\n",
		f.Title, f.Role, f.Round, rec.ID, rec.Item, rec.Item, f.Text)
	path := filepath.Join(e.run.Dir(), fmt.Sprintf("later-%d.md", n))
	if err := os.WriteFile(path, []byte(outline), 0o600); err != nil {
		return "", fmt.Errorf("outline: %w", err)
	}
	key := rec.ID + "-later-" + strconv.Itoa(n)
	res, err := publishFiling(ctx, e.d, e.proj, func(ctx context.Context, _ runrec.Writer, wt, _ string) (publishOutcome, string, error) {
		added, err := e.d.Slicer.Add(ctx, e.wr, wt, f.Title, rec.Item, key)
		if err != nil {
			return publishOutcome{}, "", fmt.Errorf("slicer add: %w", err)
		}
		if !(added.Existing && added.HasSlice) {
			if err := e.d.Slicer.Promote(ctx, e.wr, wt, added.ID, path); err != nil {
				return publishOutcome{}, "", fmt.Errorf("nothing was filed: the Why section failed: slicer promote: %w", err)
			}
		}
		if f.Scores != nil {
			if err := e.d.Slicer.SetScores(ctx, e.wr, wt, added.ID, *f.Scores); err != nil {
				return publishOutcome{}, "", fmt.Errorf("nothing was filed: the proposed scores failed: %w", err)
			}
		}
		return publishOutcome{IDs: []string{added.ID}}, "Later finding: " + added.ID + " " + f.Title, nil
	})
	if err != nil {
		return "", err
	}
	id := ""
	if len(res.IDs) > 0 {
		id = res.IDs[0]
	}
	// A failed fast-forward keeps the finding filed, with the warning kept
	// on the run record as the last publish warning.
	e.run.Update(func(rr *runrec.Record) { rr.FilingWarning = res.Warning })
	_, err = e.markFiled(n, id)
	return id, err
}

// markFiled keeps the new slice's id on finding n.
func (e *Engine) markFiled(n int, id string) (string, error) {
	err := e.run.Update(func(rr *runrec.Record) {
		if n <= len(rr.Findings) {
			rr.Findings[n-1].Filed = id
			rr.Findings[n-1].FiledAt = e.d.now()
		}
	})
	return id, err
}

// AnswerFinding records a non-blocking finding's answer without advancing or
// pausing the run. A change answer to a run that awaits approval also moves it
// to a fix round (S1881, adj 1169); Run runs that round.
func (e *Engine) AnswerFinding(ctx context.Context, n int, text, by string) (string, error) {
	message, awaiting, err := e.recordFindingAnswer(ctx, n, text, by)
	if err != nil || !awaiting {
		return message, err
	}
	// The engine lock is taken after fileMu is released: work under the engine
	// lock takes fileMu.
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.run.Snapshot().State != runrec.StateAwaitingApproval {
		return message, nil
	}
	started, err := e.applyChangeAnswers()
	if err != nil || !started {
		return message, err
	}
	fixStarted(ctx)
	e.orchestratorPhase(ctx, "start", "")
	return message, nil
}

// recordFindingAnswer records the answer and reports whether it is a change
// answer given while the run awaits approval. Filing and answering share the
// record's action mutex.
func (e *Engine) recordFindingAnswer(ctx context.Context, n int, text, by string) (string, bool, error) {
	e.fileMu.Lock()
	defer e.fileMu.Unlock()
	rec := e.Snapshot()
	if n < 1 || n > len(rec.Findings) {
		return "", false, fmt.Errorf("run %s has no finding %d", rec.ID, n)
	}
	f := rec.Findings[n-1]
	if f.Kind != runrec.FindingOwner || f.Ask == nil {
		return "", false, fmt.Errorf("finding %d is not an owner question", n)
	}
	if f.Answer != "" {
		return "", false, fmt.Errorf("finding %d is already answered", n)
	}
	text = strings.TrimSpace(text)
	if text == "" {
		return "", false, fmt.Errorf("the answer is empty")
	}
	message := "answer recorded"
	if f.Key != "" && e.proj.Adj {
		if strings.TrimSpace(by) == "" {
			return "", false, fmt.Errorf("ADJ_DECIDED_BY is unset; set it in the caller before filing an answer in adj")
		}
		var err error
		message, _, err = fileDecision(ctx, e.d, e.wr, e.AdjRoot(), f.Key, f.Title, rec.Item, questionText(f.Ask), text, by)
		if err != nil {
			return "", false, err
		}
	}
	// The state is read with the answer's write: gatePassed takes an answer
	// written before the run awaits approval.
	awaiting := false
	err := e.run.Update(func(r *runrec.Record) {
		r.Findings[n-1].Answer = text
		r.Findings[n-1].AnsweredAt = e.d.now()
		awaiting = r.State == runrec.StateAwaitingApproval && unappliedChange(r.Findings[n-1])
	})
	if err != nil {
		return message, false, err
	}
	// The answer goes to the ledger question too, unless the run has committed
	// and no ledger step is recorded any more. The write is advisory. The id is
	// read after the update: an ask in flight may have stored it since the
	// snapshot above (askFinding writes the answer itself when it finds one).
	if now := e.run.Snapshot(); now.RelayRun != "" && now.Commit == nil && now.Findings[n-1].LedgerQuestion != "" {
		e.d.Slicer.RelayAnswer(ctx, e.wr, now.Worktree, now.RelayRun, now.Findings[n-1].LedgerQuestion, slicercli.RelayAnswerSpec{Text: text, By: by})
	}
	return message, awaiting, nil
}
