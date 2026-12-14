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
// pass starts the next planned wave slices that fit the free cloud and local
// slots and whose spec check finds them ready. A slice with a spec question is
// filed in adj and skipped; it is not started.

// autoQuestionKey is the adj key of a spec question the role gave no key.
func autoQuestionKey(item string, i int) string {
	return fmt.Sprintf("autopilot.%s-q%d", strings.ToLower(item), i+1)
}

// autoCandidates lists the items the refill may take, in plan order: the next
// wave's slices, then those that only the wave cap left out. The cap is on the
// slots of one pool, and a local slice does not use the cloud pool, so the
// slots decide for these (a slice that waits for a slot is left for a later
// pass). Held, blocked, unspecified and in-flight slices are not candidates.
func (d *Daemon) autoCandidates(ctx context.Context, proj registry.Project) ([]string, error) {
	plan, err := d.waveSuggest(ctx, WaveSuggestParams{Project: proj.Name, Next: true})
	if err != nil {
		return nil, err
	}
	var out []string
	for _, set := range plan.Waves {
		for _, it := range set.Items {
			if !slices.Contains(out, it.ID) {
				out = append(out, it.ID)
			}
		}
	}
	if plan.Next != nil {
		for _, it := range plan.Next.Deferred {
			if strings.HasPrefix(it.Reason, "cap ") && !slices.Contains(out, it.ID) {
				out = append(out, it.ID)
			}
		}
	}
	return out, nil
}

// autoRefill starts the next planned wave slices of an auto-on project that fit
// the free slots and that the spec check finds ready. It returns the slices it
// started and those it skipped, each with a reason. A slice that does not fit
// the free slots is left for a later pass and is not listed. With no free slot
// it reads nothing. The pass loop runs it on one goroutine, so two refills
// never overlap; a run another client starts between the slot read and the
// start is admitted or queued by startWave as usual.
func (d *Daemon) autoRefill(ctx context.Context, proj registry.Project) (started []string, skipped []AutoSkip, err error) {
	f, err := d.loadRegistry()
	if err != nil {
		return nil, nil, err
	}
	d.runs.mu.Lock()
	use := d.slotUseLocked(f)
	d.runs.mu.Unlock()
	cloudFree, localFree := use.CloudCap-use.CloudUsed, use.LocalCap-use.LocalUsed
	if cloudFree <= 0 && localFree <= 0 {
		return nil, nil, nil
	}
	items, err := d.autoCandidates(ctx, proj)
	if err != nil {
		return nil, nil, err
	}
	var taken []string
	for _, item := range items {
		if cloudFree <= 0 && localFree <= 0 {
			break
		}
		plan, err := d.planRun(ctx, RunParams{Project: proj.Name, Item: item, WellSpecified: true})
		if err != nil {
			skipped = append(skipped, AutoSkip{Item: item, Reason: ipc.ErrorOf(err).Message})
			continue
		}
		switch {
		case engine.IsLocalRun(plan.Lineup) && localFree > 0:
			localFree--
		case !engine.IsLocalRun(plan.Lineup) && cloudFree > 0:
			cloudFree--
		default:
			continue // its pool is full: a later pass
		}
		taken = append(taken, item)
	}
	if len(taken) == 0 {
		return nil, skipped, nil
	}
	checked, err := d.specCheck(ctx, SpecCheckParams{Project: proj.Name, Items: taken})
	if err != nil {
		return nil, skipped, err
	}
	// Owner text that no parsed question carries has no adj record to hold it, so
	// it is the pass error text, on one line, and the pass goes on.
	if text := strings.Join(strings.Fields(checked.OwnerNeeded), " "); text != "" &&
		!slices.ContainsFunc(checked.Items, func(r SpecItemResult) bool { return len(r.Questions) > 0 }) {
		defer func() {
			if err == nil {
				err = fmt.Errorf("spec check needs the owner: %s", text)
			}
		}()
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
		return nil, skipped, nil
	}
	wave, err := d.startWave(ctx, WaveStartParams{Items: ready})
	if err != nil {
		return nil, skipped, err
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
	return started, skipped, nil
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
