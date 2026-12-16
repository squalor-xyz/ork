// SPDX-License-Identifier: GPL-3.0-or-later

package daemon

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/squalor-xyz/ork/internal/engine"
	"github.com/squalor-xyz/ork/internal/handoff"
	"github.com/squalor-xyz/ork/internal/ipc"
	"github.com/squalor-xyz/ork/internal/registry"
	"github.com/squalor-xyz/ork/internal/runrec"
	"github.com/squalor-xyz/ork/internal/source"
)

// Owner questions (S1985, *proposed*). An auto-on project holds its
// open questions while work can still start. A question that holds work is a
// blocker, and the owner hears of one only when work stalls: a cloud slot is free
// and no ready slice can take it. The other questions are held and reach the owner
// in one morning summary a day.

// autoQuestionsFile keeps the notices the autopilot has sent, in the state
// directory, so a restarted daemon does not send them again (S1985).
const autoQuestionsFile = "auto-questions.json"

// autoSummaryHour is the local hour at which the morning summary is due (S1985).
const autoSummaryHour = 8

// autoAsked is autoQuestionsFile: the notice keys already sent and the local date
// of the last morning summary.
type autoAsked struct {
	Sent    []string `json:"sent,omitempty"`    // a notice key per blocker sent, see askedKey
	Summary string   `json:"summary,omitempty"` // the local date of the last morning summary
}

// loadAutoAsked reads autoQuestionsFile. A missing file is empty; a file that
// cannot be read is reported and also gives an empty state.
func loadAutoAsked(dir string) autoAsked {
	var out autoAsked
	if dir == "" {
		return out
	}
	b, err := os.ReadFile(filepath.Join(dir, autoQuestionsFile))
	if errors.Is(err, os.ErrNotExist) {
		return out
	}
	if err == nil {
		err = json.Unmarshal(b, &out)
	}
	if err != nil {
		fmt.Fprintf(os.Stderr, "autopilot questions: %v\n", err)
		return autoAsked{}
	}
	return out
}

// saveAutoAsked writes autoQuestionsFile. A state with no directory is not saved.
func (d *Daemon) saveAutoAsked(next autoAsked) error {
	dir := d.cfg.Paths.Dir
	if dir == "" {
		return nil
	}
	if err := ipc.MkdirPrivate(dir); err != nil {
		return err
	}
	b, err := json.Marshal(next)
	if err != nil {
		return err
	}
	return handoff.WriteFile(filepath.Join(dir, autoQuestionsFile), append(b, '\n'))
}

// ownerQuestion is one open question of a project as the autopilot sees it.
type ownerQuestion struct {
	key    string      // the notice key of an adj record or spec question; empty for a run, which claims its own notice
	reason string      // the notice reason of a blocker
	holds  bool        // the question holds work: a slice can start once it is answered
	run    *runrec.Run // set for a run paused on a question
}

// holdsWork reports whether an open adj record holds work: a slice it names is
// listed by slicer, or a remembered spec check waits on it. A tool-feedback
// record never holds work.
func holdsWork(id int, key string, refs []string, items map[string]bool, waited map[int]bool) bool {
	if strings.HasPrefix(key, "tool-feedback.") {
		return false
	}
	return waited[id] || slices.ContainsFunc(refs, func(ref string) bool { return items[ref] })
}

// specOpen is a spec check that waits on the owner: its item and the keys of its
// open questions.
type specOpen struct {
	item string
	keys []string // the addresses ork wave start takes: a key, or #N for a question with none
	ids  []string // the identity each question is sent under, see questionIdentity
}

// questionIdentity is the identity a spec question is sent under. A question with a
// key is its key. One without is told apart by its text: its position would name
// another question once an earlier one is answered (S1985).
func questionIdentity(q engine.SpecQuestion) string {
	if q.Key != "" {
		return q.Key
	}
	sum := sha256.Sum256([]byte(q.Text))
	return "text:" + hex.EncodeToString(sum[:8])
}

// openSpecQuestions lists the open spec-check questions the daemon remembers for
// the project. An item counts while its remembered check still matches the spec:
// the fingerprint is read from slicer outside the runs lock, and an item whose
// spec cannot be read is left out. An item that waits on an open adj record is
// left out too: that record is already listed as a question.
func (d *Daemon) openSpecQuestions(ctx context.Context, proj registry.Project) []specOpen {
	type candidate struct {
		item        string
		fingerprint string
		keys, ids   []string
	}
	var found []candidate
	prefix := proj.Name + "\x00"
	d.runs.mu.Lock()
	for key, e := range d.runs.specs {
		item, ok := strings.CutPrefix(key, prefix)
		if !ok || e.ready || len(e.waitsOn) > 0 || len(e.questions) == 0 {
			continue
		}
		keys := make([]string, len(e.questions))
		ids := make([]string, len(e.questions))
		for i, q := range e.questions {
			keys[i] = q.Key
			if q.Key == "" {
				keys[i] = fmt.Sprintf("#%d", i+1) // as ork wave start addresses it
			}
			ids[i] = questionIdentity(q)
		}
		found = append(found, candidate{item, e.fingerprint, keys, ids})
	}
	d.runs.mu.Unlock()
	sort.Slice(found, func(i, j int) bool { return found[i].item < found[j].item })
	var out []specOpen
	for _, c := range found {
		raw, err := d.runDeps(proj).Slicer.ShowRaw(ctx, proj.Path, c.item)
		if err != nil {
			continue
		}
		if fp, err := engine.SpecFingerprintWithNotes(ctx, d.runDeps(proj), proj.Path, c.item, raw); err != nil || fp != c.fingerprint {
			continue
		}
		out = append(out, specOpen{c.item, c.keys, c.ids})
	}
	return out
}

// specWaits is the set of adj records that a remembered spec check of the project
// waits on.
func (d *Daemon) specWaits(proj registry.Project) map[int]bool {
	out := map[int]bool{}
	prefix := proj.Name + "\x00"
	d.runs.mu.Lock()
	defer d.runs.mu.Unlock()
	for key, e := range d.runs.specs {
		if strings.HasPrefix(key, prefix) {
			for _, id := range e.waitsOn {
				out[id] = true
			}
		}
	}
	return out
}

// specReady reports whether the remembered spec check of an item is ready.
func (d *Daemon) specReady(project, item string) bool {
	d.runs.mu.Lock()
	defer d.runs.mu.Unlock()
	return d.runs.specs[specKey(project, item)].ready
}

// liveRunLocked returns the run the daemon holds for a stored copy: the object its
// engine writes. A copy read from disk can be stale, and a save through it would
// overwrite the live record (S1985). d.runs.mu is held.
func (d *Daemon) liveRunLocked(stored *runrec.Run) *runrec.Run {
	if m := d.runs.runs[stored.Snapshot().ID]; m != nil && m.engine != nil {
		return m.engine.LiveRun()
	}
	return stored
}

// questionWait reports whether a run waits for the owner on a question. A run the
// owner answered waits for a slot, not for the owner (S274).
func questionWait(rec runrec.Record) bool {
	return rec.State == runrec.StatePaused && rec.Pending != nil && rec.Pending.Kind == runrec.PendingQuestion && rec.Resume == nil
}

// pausedQuestions lists the project's runs that wait for the owner on a question,
// as the daemon holds them. A run record that cannot be read is reported and left
// out, and the other runs still count, as recoverRuns does.
func (d *Daemon) pausedQuestions(proj registry.Project) []*runrec.Run {
	d.runs.mu.Lock()
	defer d.runs.mu.Unlock()
	stored, err := d.runs.deps.Store.List()
	if err != nil {
		fmt.Fprintf(os.Stderr, "owner questions: %v\n", err)
	}
	var out []*runrec.Run
	for _, s := range stored {
		run := d.liveRunLocked(s)
		if rec := run.Snapshot(); rec.Project == proj.Name && questionWait(rec) {
			out = append(out, run)
		}
	}
	return out
}

// ownerQuestionsOf reads one project's open questions: its open adj records when
// it files questions, its open spec questions and its runs paused on a question.
// An adj record that holds work has its first ref naming a listed item as the
// reason's item.
func (d *Daemon) ownerQuestionsOf(ctx context.Context, proj registry.Project) ([]ownerQuestion, error) {
	deps := d.runDeps(proj)
	items, err := deps.Slicer.List(ctx, proj.Path)
	if err != nil {
		return nil, err
	}
	have := map[string]bool{}
	for _, it := range items {
		have[it.ID] = true
	}
	var out []ownerQuestion
	filed := map[string]bool{} // the keys of open adj records: a spec question with one of them is that record
	if proj.Adj {
		open, err := deps.Adj.Inbox(ctx, proj.Path)
		if err != nil {
			return nil, err
		}
		waited := d.specWaits(proj)
		for _, r := range open {
			filed[r.Key] = true
			reason := fmt.Sprintf("adj %d", r.ID)
			if i := slices.IndexFunc(r.Refs, func(ref string) bool { return have[ref] }); i >= 0 {
				reason = fmt.Sprintf("%s: %s", r.Refs[i], reason)
			}
			out = append(out, ownerQuestion{
				key:    fmt.Sprintf("adj %s %d", proj.Name, r.ID),
				reason: reason,
				holds:  holdsWork(r.ID, r.Key, r.Refs, have, waited),
			})
		}
	}
	for _, s := range d.openSpecQuestions(ctx, proj) {
		var ids []string
		for i, k := range s.keys {
			if !filed[k] {
				ids = append(ids, s.ids[i])
			}
		}
		if len(ids) == 0 {
			continue
		}
		out = append(out, ownerQuestion{
			key:    fmt.Sprintf("spec %s %s %s", proj.Name, s.item, strings.Join(ids, ",")),
			reason: fmt.Sprintf("%s: %d open spec question%s", s.item, len(ids), plural(len(ids))),
			holds:  true,
		})
	}
	for _, run := range d.pausedQuestions(proj) {
		out = append(out, ownerQuestion{holds: true, run: run})
	}
	return out, nil
}

func plural(n int) string {
	if n == 1 {
		return ""
	}
	return "s"
}

// heldCount is one project's held questions for the morning summary.
type heldCount struct {
	proj registry.Project
	n    int
}

// autoQuestions is the question step of a full pass (S1985). It sends each
// blocker once, when work stalls, and sends one morning summary of the held
// questions per local day at or after autoSummaryHour. It reads a project's
// questions only when work stalls or the summary is due. A question that cannot
// be read is reported and the rest go on. Nothing is sent when the sent state
// cannot be saved, so the next pass sends it.
func (d *Daemon) autoQuestions(ctx context.Context, f *registry.File, projects []registry.Project, draftedReady bool) error {
	d.runs.mu.Lock()
	slots := d.slotUseLocked(f)
	d.runs.mu.Unlock()
	stalled := slots.CloudUsed < slots.CloudCap && !draftedReady
	d.auto.mu.Lock()
	d.auto.stalled = stalled
	asked := d.auto.asked
	d.auto.mu.Unlock()
	now := d.cfg.Clock.Now().Local()
	today := now.Format(time.DateOnly)
	summaryDue := now.Hour() >= autoSummaryHour && asked.Summary != today
	if !stalled && !summaryDue {
		return nil
	}
	next := autoAsked{Sent: slices.Clone(asked.Sent), Summary: asked.Summary}
	var errs []error
	var sends []func()
	var held []heldCount
	for _, proj := range projects {
		qs, err := d.ownerQuestionsOf(ctx, proj)
		if err != nil {
			errs = append(errs, fmt.Errorf("questions of %s: %w", proj.Name, err))
			continue
		}
		n := 0
		for _, q := range qs {
			if !stalled || !q.holds {
				n++
				continue
			}
			if q.run != nil {
				sends = append(sends, d.pendingQuestionSender(q.run, proj))
				continue
			}
			if slices.Contains(next.Sent, q.key) {
				continue
			}
			next.Sent = append(next.Sent, q.key)
			sends = append(sends, func() { d.runs.notifications.autoNotify(proj, "auto-question", q.reason) })
		}
		// A muted project keeps its blockers and is left out of the summary.
		if n > 0 && !proj.Muted {
			held = append(held, heldCount{proj, n})
		}
	}
	if summaryDue && len(errs) == 0 {
		next.Summary = today
		sends = append(sends, summarySends(d, held)...)
	}
	if next.Summary != asked.Summary || len(next.Sent) != len(asked.Sent) {
		if err := d.saveAutoAsked(next); err != nil {
			return errors.Join(append(errs, fmt.Errorf("record the owner questions sent: %w", err))...)
		}
		d.auto.mu.Lock()
		d.auto.asked = next
		d.auto.mu.Unlock()
	}
	for _, send := range sends {
		send()
	}
	return errors.Join(errs...)
}

// pendingQuestionSender returns the send of a paused question's notice for proj.
func (d *Daemon) pendingQuestionSender(run *runrec.Run, proj registry.Project) func() {
	return func() { d.runs.notifications.pendingQuestion(run, proj) }
}

// summarySends returns one summary notice per distinct notify command among the
// held projects (S1985). ORK_PROJECT lists the projects that share the command,
// and ORK_REASON counts each one's held questions. A project with no command
// gets none.
func summarySends(d *Daemon, held []heldCount) []func() {
	var commands []string
	groups := map[string][]heldCount{}
	for _, h := range held {
		cmd := notifyCommand(h.proj)
		if h.proj.NotifyCommand == "" {
			continue
		}
		if _, ok := groups[cmd]; !ok {
			commands = append(commands, cmd)
		}
		groups[cmd] = append(groups[cmd], h)
	}
	var out []func()
	for _, cmd := range commands {
		group := groups[cmd]
		var names, counts []string
		for _, h := range group {
			names = append(names, h.proj.Name)
			counts = append(counts, fmt.Sprintf("%s: %d held", h.proj.Name, h.n))
		}
		out = append(out, func() {
			d.runs.notifications.autoSend(group[0].proj, strings.Join(names, ","), "auto-summary", strings.Join(counts, ", "), "ork status")
		})
	}
	return out
}

// markOwnerBlockers sets OwnerHold on a project's status (S1985). While the last
// full pass found work stalled and a cloud slot is free now, it also marks each
// blocker: an open adj record that holds work, every spec question, and every run
// paused on a question. A status with no pass yet marks no blocker.
func (d *Daemon) markOwnerBlockers(proj registry.Project, ps *ProjectStatus, s source.Snapshot, cloudFree bool) {
	ps.OwnerHold = proj.Auto
	d.auto.mu.Lock()
	stalled := d.auto.stalled
	d.auto.mu.Unlock()
	if !proj.Auto || !stalled || !cloudFree {
		return
	}
	have := map[string]bool{}
	for _, it := range s.Items.Value {
		have[it.ID] = true
	}
	waited := d.specWaits(proj)
	for i, r := range ps.Open {
		ps.Open[i].Blocker = holdsWork(r.ID, r.Key, r.Refs, have, waited)
	}
	for i := range ps.SpecQuestions {
		ps.SpecQuestions[i].Blocker = true
	}
	ps.EngineRuns = slices.Clone(ps.EngineRuns)
	for i := range ps.EngineRuns {
		if r := ps.EngineRuns[i]; r.Pending == runrec.PendingQuestion && !r.ResumeWaiting {
			ps.EngineRuns[i].Blocker = true
		}
	}
}
