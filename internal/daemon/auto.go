// SPDX-License-Identifier: GPL-3.0-or-later

package daemon

import (
	"context"
	"errors"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/squalor-xyz/ork/internal/ipc"
	"github.com/squalor-xyz/ork/internal/registry"
)

// The autopilot (S1594, *proposed*; adj 1069, adj 1070): a switch per project
// and a daemon pass that runs the wake steps for each project that has it on.
const (
	MethodAutoSet    = "auto.set"
	MethodAutoStatus = "auto.status"
)

// autoPassEvery is the time from the end of one pass to the start of the next.
const autoPassEvery = 10 * time.Minute

// autoState is what the last pass did. It is kept in memory only, so a new
// daemon has none. Its lock is a leaf lock.
type autoState struct {
	mu         sync.Mutex
	last       map[string]autoLast // by project name
	handoffErr string
	retried    map[string]bool // the runs the recovery step has retried, read from auto-retried.json at start (S1618)
}

// autoLast is one project's last pass: res, or err when the wake call failed,
// and what the refill step did (S1617, *proposed*): the slices it started and
// skipped, and refillErr when the step was refused as a whole. The recovery step
// (S1618, *proposed*) adds the runs it retried and recoverErr, its errors.
type autoLast struct {
	at         time.Time
	res        *WakeResult
	err        string
	started    []string
	skipped    []AutoSkip
	refillErr  string
	retried    []string
	recoverErr string
}

// autoSet puts a project on the autopilot allowlist or takes it off. Unfinished
// runs do not block it: no run reads the switch. It holds the run lock through
// Save, as setSettings does.
func (d *Daemon) autoSet(p AutoSetParams) (AutoProject, error) {
	if p.Project == "" {
		return AutoProject{}, badParams(errors.New("auto.set needs a project"))
	}
	d.regMu.Lock()
	defer d.regMu.Unlock()
	f, err := d.loadRegistry()
	if err != nil {
		return AutoProject{}, err
	}
	d.runs.mu.Lock()
	defer d.runs.mu.Unlock()
	i := slices.IndexFunc(f.Projects, func(proj registry.Project) bool { return proj.Name == p.Project })
	if i < 0 {
		return AutoProject{}, notFound(p.Project, f)
	}
	f.Projects[i].Auto = p.On
	if err := registry.Save(d.registryPath(), f); err != nil {
		return AutoProject{}, &ipc.Error{Code: CodeRegistry, Message: err.Error()}
	}
	d.runs.lastRegistry = f
	return AutoProject{Name: p.Project, On: p.On}, nil
}

// autoStatus lists every registered project with its switch and last pass.
func (d *Daemon) autoStatus() (AutoStatusResult, error) {
	f, err := d.loadRegistry()
	if err != nil {
		return AutoStatusResult{}, err
	}
	d.auto.mu.Lock()
	defer d.auto.mu.Unlock()
	out := AutoStatusResult{EveryMinutes: int(autoPassEvery / time.Minute), Projects: []AutoProject{}, Error: d.auto.handoffErr}
	for _, proj := range f.Projects {
		item := AutoProject{Name: proj.Name, On: proj.Auto}
		if last, ok := d.auto.last[proj.Name]; ok {
			item.LastPass = last.at.UTC().Format(time.RFC3339)
			item.Error = last.err
			if last.res != nil {
				item.Tracking, item.Push = last.res.Tracking.State, last.res.Push.State
				item.Error = wakeErrors(last.res)
			}
			item.Started, item.Skipped, item.Retried = last.started, last.skipped, last.retried
			if last.refillErr != "" || last.recoverErr != "" {
				item.Error = strings.Join(slices.DeleteFunc([]string{item.Error, last.recoverErr, last.refillErr}, func(s string) bool { return s == "" }), "; ")
			}
		}
		out.Projects = append(out.Projects, item)
	}
	return out, nil
}

// wakeErrors joins the errors of a wake's steps. A tracking error that stopped
// the push is on both steps and is named once.
func wakeErrors(res *WakeResult) string {
	var out []string
	for _, text := range []string{res.Tracking.Error, res.Push.Error, res.File.Error} {
		if text != "" && !slices.Contains(out, text) {
			out = append(out, text)
		}
	}
	return strings.Join(out, "; ")
}

// autoOn reports whether any registered project has the switch on. A registry
// that cannot be read counts as off.
func (d *Daemon) autoOn() bool {
	f, err := d.loadRegistry()
	return err == nil && slices.ContainsFunc(f.Projects, func(p registry.Project) bool { return p.Auto })
}

// autoPass runs the wake steps, the recovery step (S1618, *proposed*) and then
// the refill step (S1617, *proposed*) for each project with the switch on, in
// registry order, and then saves the handoff once. A project's error is recorded
// and does not stop the pass.
func (d *Daemon) autoPass(ctx context.Context) {
	f, err := d.loadRegistry()
	if err != nil {
		return
	}
	on := false
	for _, proj := range f.Projects {
		if !proj.Auto {
			continue
		}
		on = true
		last := autoLast{at: d.cfg.Clock.Now()}
		last.res, err = d.projectWake(ctx, WakeParams{Project: proj.Name})
		if err != nil {
			last.err = ipc.ErrorOf(err).Message
		}
		// The refill runs after the wake step, also when the wake failed (S1617).
		var recoverErr, refillErr error
		// The recovery runs before the refill, also when the wake failed, so a
		// recovered run takes its slot before new starts (S1618).
		last.retried, recoverErr = d.autoRecover(ctx, proj)
		if recoverErr != nil {
			last.recoverErr = ipc.ErrorOf(recoverErr).Message
		}
		last.started, last.skipped, refillErr = d.autoRefill(ctx, proj)
		if refillErr != nil {
			last.refillErr = ipc.ErrorOf(refillErr).Message
		}
		d.auto.mu.Lock()
		if d.auto.last == nil {
			d.auto.last = map[string]autoLast{}
		}
		d.auto.last[proj.Name] = last
		d.auto.mu.Unlock()
	}
	if !on {
		return
	}
	text := ""
	if err := d.daemonHandoff(ctx); err != nil {
		text = err.Error()
	}
	d.auto.mu.Lock()
	d.auto.handoffErr = text
	d.auto.mu.Unlock()
}

// autoLoop runs a pass every autoPassEvery until ctx ends. The pass runs on the
// loop's goroutine, not on the timer's, so two passes never overlap.
func (d *Daemon) autoLoop(ctx context.Context) {
	fire := make(chan struct{}, 1)
	for {
		timer := d.cfg.Clock.AfterFunc(autoPassEvery, func() { fire <- struct{}{} })
		select {
		case <-ctx.Done():
			timer.Stop()
			return
		case <-fire:
			d.autoPass(ctx)
		}
	}
}
