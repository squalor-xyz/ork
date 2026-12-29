// SPDX-License-Identifier: GPL-3.0-or-later

package daemon

import (
	"context"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/squalor-xyz/ork/internal/adjcli"
	"github.com/squalor-xyz/ork/internal/engine"
	"github.com/squalor-xyz/ork/internal/ipc"
	"github.com/squalor-xyz/ork/internal/registry"
	"github.com/squalor-xyz/ork/internal/runrec"
)

// The autopilot refill (S1617, *proposed*; adj 1068, adj 1070, adj 1071): each
// pass starts the next planned slices that fit the free cloud and local slots and
// whose spec check finds them ready. The walk goes on through the release targets
// and their waves until the slots are full (S1984). A slice with a spec question
// is filed in adj and skipped; it is not started.

// autoQuestionKey is the adj key of a spec question the role gave no key.
func autoQuestionKey(item string, i int) string {
	return fmt.Sprintf("autopilot.%s-q%d", strings.ToLower(item), i+1)
}

// autoRow is one slice the refill walk saw, in walk order (S1984). A candidate
// (cand) is one the refill may start: any member of a parallel set of its release
// target and wave (adj 1256). wave is the number of that parallel set in the plan.
// The plan numbers its sets 1..n (ApplyEngineRule), so one pass takes from one set
// only (adj 692). Any other row keeps the reason it waits for, which the status
// shows.
type autoRow struct {
	id     string
	cand   bool
	wave   int
	reason string
}

// autoCandidates reads the plan once and walks the release targets and their waves
// in the order of waveGroups (S1984). For each group the candidates are the members
// of every parallel set of its wave, in plan order (adj 1256). Every other row keeps
// its reason, except an in-flight one. The rows come in walk order.
func (d *Daemon) autoCandidates(ctx context.Context, proj registry.Project) ([]autoRow, error) {
	r, err := d.readWavePlan(ctx, proj)
	if err != nil {
		return nil, err
	}
	if r.listErr != nil {
		return nil, r.listErr
	}
	var rows []autoRow
	for _, g := range waveGroups(r.items) {
		next := narrowWave(r.items, r.plan, r.cap, g.target, g.wave, true)
		for _, set := range next.Waves {
			for _, it := range set.Items {
				rows = append(rows, autoRow{id: it.ID, cand: true, wave: set.Wave})
			}
		}
		for _, it := range next.Next.Deferred {
			if it.Reason != "in flight" {
				rows = append(rows, autoRow{id: it.ID, reason: it.Reason})
			}
		}
	}
	return rows, nil
}

// refillState is what the walk has done with one row.
type refillState struct {
	planned bool // planRun ran for the row
	local   bool // planRun's lineup is on the local pool
	taken   bool // reserved by a round, or skipped: not tried again in the pass
}

// refillWalk is one refill step: its free slots, its rows and what came of each.
type refillWalk struct {
	rows     []autoRow
	state    []refillState
	cloud    int
	local    int
	locked   bool // a slice has started: later rounds take only from lockWave
	lockWave int  // the plan wave number of the set the pass started from
	started  []string
	skipped  []AutoSkip
	owner    []string // the owner text of each round's spec check
}

// autoRefill starts the slices of an auto-on project that fit the free slots and
// that the spec check finds ready. It works in rounds (refillRounds) over the walk
// of the release targets and their waves (autoCandidates). It returns the slices it
// started and those it skipped, each with a reason, and the free slots it left with
// the slices that did not start (AutoFree, S1984, adj 1250). That is nil when no
// slot was free to start with, when every slot was filled, and when the step
// returned an error. The pass loop runs it on one goroutine, so two refills never
// overlap; a run another client starts between the slot read and the start is
// admitted or queued by startWave as usual.
func (d *Daemon) autoRefill(ctx context.Context, proj registry.Project) (started []string, skipped []AutoSkip, free *AutoFree, err error) {
	f, err := d.loadRegistry()
	if err != nil {
		return nil, nil, nil, err
	}
	d.runs.mu.Lock()
	use := d.slotUseLocked(f)
	d.runs.mu.Unlock()
	w := &refillWalk{cloud: max(0, use.CloudCap-use.CloudUsed), local: max(0, use.LocalCap-use.LocalUsed)}
	if w.cloud <= 0 && w.local <= 0 {
		return nil, nil, nil, nil
	}
	w.rows, err = d.autoCandidates(ctx, proj)
	if err != nil {
		return nil, nil, nil, err
	}
	w.state = make([]refillState, len(w.rows))
	if err := d.refillRounds(ctx, proj, f, w); err != nil {
		return w.started, w.skipped, nil, err
	}
	// Owner text that no parsed question carries has no adj record to hold it, so
	// it is the pass error text, on one line, and the pass goes on.
	if len(w.owner) > 0 {
		return w.started, w.skipped, nil, fmt.Errorf("spec check needs the owner: %s", strings.Join(w.owner, "; "))
	}
	if w.cloud <= 0 && w.local <= 0 {
		return w.started, w.skipped, nil, nil
	}
	return w.started, w.skipped, &AutoFree{Cloud: w.cloud, Local: w.local, Slices: w.unstarted()}, nil
}

// refillRounds takes rounds until both pools are full or a round takes nothing. A
// round's slices are spec checked and started (refillStart), and a slot reserved
// for a slice that did not start is given back. It returns the error that ends the
// step; what started and was skipped is kept on w.
func (d *Daemon) refillRounds(ctx context.Context, proj registry.Project, f *registry.File, w *refillWalk) error {
	for w.cloud > 0 || w.local > 0 {
		round := d.reserveRound(ctx, proj, w)
		if len(round) == 0 {
			return nil
		}
		ids := make([]string, len(round))
		for k, i := range round {
			ids[k] = w.rows[i].id
		}
		started, skipped, owner, err := d.refillStart(ctx, proj, f, ids)
		w.started = append(w.started, started...)
		w.skipped = append(w.skipped, skipped...)
		if owner != "" {
			w.owner = append(w.owner, owner)
		}
		for _, i := range round {
			if slices.Contains(started, w.rows[i].id) {
				continue
			}
			if w.state[i].local {
				w.local++
			} else {
				w.cloud++
			}
		}
		if len(started) > 0 {
			w.locked, w.lockWave = true, w.rows[round[0]].wave
		}
		if err != nil {
			return err
		}
	}
	return nil
}

// reserveRound reserves the free slots for the candidates of one parallel set and
// returns their rows. Once a slice has started, the set is the one the pass started
// from; before that it is the set of the first candidate that fits a free slot. A
// candidate whose plan fails is skipped with the plan error and is not tried again.
// A candidate whose pool is full stays pending for a later round.
func (d *Daemon) reserveRound(ctx context.Context, proj registry.Project, w *refillWalk) []int {
	pinned, wave := w.locked, w.lockWave
	var round []int
	for i := range w.rows {
		row, st := &w.rows[i], &w.state[i]
		if !row.cand || st.taken || (pinned && row.wave != wave) {
			continue
		}
		if !st.planned {
			plan, err := d.planRun(ctx, RunParams{Project: proj.Name, Item: row.id, WellSpecified: true})
			st.planned = true
			if err != nil {
				st.taken = true
				w.skipped = append(w.skipped, AutoSkip{Item: row.id, Reason: ipc.ErrorOf(err).Message})
				continue
			}
			st.local = engine.IsLocalRun(plan.Lineup)
		}
		switch {
		case st.local && w.local > 0:
			w.local--
		case !st.local && w.cloud > 0:
			w.cloud--
		default:
			continue
		}
		st.taken = true
		round = append(round, i)
		pinned, wave = true, row.wave
	}
	return round
}

// refillStart is one round's spec check and start, as the refill did before
// S1984: the ready slices start (startWave) and the rest are skipped with the
// reason autoNotReady gives. It returns what started, what it skipped, the owner
// text of the spec check, and the error that ends the step.
func (d *Daemon) refillStart(ctx context.Context, proj registry.Project, f *registry.File, items []string) (started []string, skipped []AutoSkip, owner string, err error) {
	checked, err := d.specCheck(ctx, SpecCheckParams{Project: proj.Name, Items: items})
	if err != nil {
		return nil, nil, "", err
	}
	// Owner text that no parsed question carries has no adj record to hold it, so
	// it is the pass error text, on one line, and the pass goes on.
	if text := strings.Join(strings.Fields(checked.OwnerNeeded), " "); text != "" &&
		!slices.ContainsFunc(checked.Items, func(r SpecItemResult) bool { return len(r.Questions) > 0 }) {
		owner = text
	}
	var ready []RunParams
	for _, res := range checked.Items {
		if res.Ready && !res.NoSpec {
			ready = append(ready, RunParams{Project: proj.Name, Item: res.Item, WellSpecified: true})
			continue
		}
		skipped = append(skipped, d.autoNotReady(ctx, proj, f, res))
	}
	if len(ready) == 0 {
		return nil, skipped, owner, nil
	}
	wave, err := d.startWave(ctx, WaveStartParams{Items: ready})
	if err != nil {
		return nil, skipped, owner, err
	}
	for _, res := range wave.Items {
		if res.Run != nil {
			started = append(started, res.Item)
			continue
		}
		reason := "not started"
		if res.Error != nil {
			reason = res.Error.Message
		}
		skipped = append(skipped, AutoSkip{Item: res.Item, Reason: reason})
	}
	return started, skipped, owner, nil
}

// unstarted lists every row that did not start, with its reason, in walk order
// (S1984, adj 1250): the skip reason of a skipped slice; "no free cloud slot" or
// "no free local slot" for a candidate whose pool is full; "later parallel set" for
// a candidate left out by the one-set rule; and otherwise the reason of the row.
func (w *refillWalk) unstarted() []AutoSkip {
	skips := map[string]string{}
	for _, s := range w.skipped {
		skips[s.Item] = s.Reason
	}
	var out []AutoSkip
	for i, row := range w.rows {
		st := w.state[i]
		reason := row.reason
		switch {
		case !row.cand:
		case slices.Contains(w.started, row.id):
			continue
		case st.taken:
			reason = skips[row.id]
			if reason == "" {
				reason = "not started"
			}
		case st.planned && st.local && w.local <= 0:
			reason = "no free local slot"
		case st.planned && !st.local && w.cloud <= 0:
			reason = "no free cloud slot"
		case w.locked && row.wave != w.lockWave:
			reason = "later parallel set"
		default:
			reason = "later parallel set"
		}
		out = append(out, AutoSkip{Item: row.id, Reason: reason})
	}
	return out
}

// autoNotReady says why a checked slice is not started, and files its spec
// questions in adj when the project does (adj 1071).
func (d *Daemon) autoNotReady(ctx context.Context, proj registry.Project, f *registry.File, res SpecItemResult) (skip AutoSkip) {
	skip.Item = res.Item
	switch {
	case res.NoSpec:
		skip.Reason = "no spec"
	case len(res.Questions) > 0:
		if !proj.Adj {
			skip.Reason = "spec question; project has no adj"
			return
		}
		if !f.FileAnswersOn() {
			skip.Reason = "spec question; file_answers is off"
			return
		}
		deps := d.runDeps(proj)
		var ids []string
		for i, q := range res.Questions {
			id, filed, err := autoAskSpecQuestion(ctx, deps, proj, res.Item, i, q)
			if err != nil {
				skip.Reason = "adj ask failed: " + err.Error()
				return
			}
			if filed {
				skip.filed = append(skip.filed, id)
			}
			ids = append(ids, strconv.Itoa(id))
		}
		skip.Reason = "adj " + strings.Join(ids, ", ")
	case len(res.WaitsOn) > 0:
		ids := make([]string, len(res.WaitsOn))
		for i, id := range res.WaitsOn {
			ids[i] = strconv.Itoa(id)
		}
		skip.Reason = "waits on adj " + strings.Join(ids, ", ")
	case len(res.Findings) > 0:
		skip.Reason = "finding"
		skip.Findings = res.Findings
	default:
		skip.Reason = "spec check is not ready"
	}
	return
}

// autoAskSpecQuestion files one spec question in adj under its decision key, or
// under autoQuestionKey when the role gave none, and returns the record's id.
// A key that adj already has, open or decided, files nothing and returns the
// record that holds it, so a later pass does not ask the same question again.
// The slice is the record's ref.
func autoAskSpecQuestion(ctx context.Context, deps engine.Deps, proj registry.Project, item string, i int, q engine.SpecQuestion) (int, bool, error) {
	key := q.Key
	if key == "" {
		key = autoQuestionKey(item, i)
	}
	spec := adjcli.AskSpec{Title: firstLine(q.Text), Key: key, Context: q.Text, Refs: []string{item}}
	if q.Ask != nil {
		spec.Title = q.Ask.Title
		for _, opt := range q.Ask.Options {
			spec.Options = append(spec.Options, adjcli.AskOption{Label: opt.Label, Summary: opt.Summary})
		}
		if n := q.Ask.Recommend; n >= 1 && n <= len(spec.Options) {
			spec.Recommend = spec.Options[n-1].Label
			spec.Reasoning = q.Ask.Reason
		}
	}
	if err := engine.ValidateRecordAsk(spec); err != nil {
		return 0, false, err
	}
	w := runrec.Writer{Now: deps.Now, Sleep: deps.Sleep, Backoff: deps.Backoff}
	state, id, err := deps.Adj.Check(ctx, w, proj.Path, key)
	if err != nil {
		return 0, false, err
	}
	if state != "not found" {
		return id, false, nil
	}
	id, err = deps.Adj.AskQuestion(ctx, w, proj.Path, spec)
	return id, err == nil, err
}

// firstLine is the first non-blank line of text, the title of a question that
// the role gave as free text.
func firstLine(text string) string {
	for _, line := range strings.Split(text, "\n") {
		if line = strings.TrimSpace(line); line != "" {
			return line
		}
	}
	return "Spec question"
}
