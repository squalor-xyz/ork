// SPDX-License-Identifier: GPL-3.0-or-later

package daemon

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/squalor-xyz/ork/internal/handoff"
	"github.com/squalor-xyz/ork/internal/ipc"
	"github.com/squalor-xyz/ork/internal/registry"
)

// The autopilot (S1594, *proposed*; adj 1069, adj 1070): a switch per project
// and a daemon pass that runs the wake steps for each project that has it on.
const (
	MethodAutoSet    = "auto.set"
	MethodAutoStatus = "auto.status"
	// MethodAutoPass runs one pass now (S1646, *proposed*; adj 1111).
	MethodAutoPass = "auto.pass"
)

// autoPassEvery is the time from the end of one pass to the start of the next.
const autoPassEvery = 10 * time.Minute

// autoPassedFile holds only pass times (adj 1461), so the wait survives a restart.
const autoPassedFile = "auto-passed.json"

// loadAutoPassed reads the pass times. A missing file gives nothing; a file
// that cannot be read or parsed is reported and also gives nothing.
func loadAutoPassed(dir string) (time.Time, map[string]autoLast) {
	out := map[string]autoLast{}
	if dir == "" {
		return time.Time{}, out
	}
	b, err := os.ReadFile(filepath.Join(dir, autoPassedFile))
	if errors.Is(err, os.ErrNotExist) {
		return time.Time{}, out
	}
	var file struct {
		Ended    time.Time            `json:"ended,omitzero"`
		Projects map[string]time.Time `json:"projects"`
	}
	if err == nil {
		err = json.Unmarshal(b, &file)
	}
	if err != nil {
		fmt.Fprintf(os.Stderr, "autopilot pass times: %v\n", err)
		return time.Time{}, out
	}
	for name, at := range file.Projects {
		out[name] = autoLast{at: at}
	}
	return file.Ended, out
}

// saveAutoPassedLocked writes the pass times, with d.auto.mu held. A write
// error is reported on stderr and does not stop the pass.
func (d *Daemon) saveAutoPassedLocked() {
	dir := d.cfg.Paths.Dir
	if dir == "" {
		return
	}
	file := struct {
		Ended    time.Time            `json:"ended,omitzero"`
		Projects map[string]time.Time `json:"projects"`
	}{Ended: d.auto.ended, Projects: map[string]time.Time{}}
	for name, last := range d.auto.last {
		file.Projects[name] = last.at
	}
	if err := ipc.MkdirPrivate(dir); err != nil {
		fmt.Fprintf(os.Stderr, "autopilot pass times: %v\n", err)
		return
	}
	b, err := json.Marshal(file)
	if err == nil {
		err = handoff.WriteFile(filepath.Join(dir, autoPassedFile), append(b, '\n'))
	}
	if err != nil {
		fmt.Fprintf(os.Stderr, "autopilot pass times: %v\n", err)
	}
}

// autoState is what the last pass did. The pass times (ended and each last's at)
// outlive the daemon in auto-passed.json; the rest is in memory only, so a new
// daemon has none of it. Its lock is a leaf lock.
type autoState struct {
	mu         sync.Mutex
	ended      time.Time           // when the last completed pass ended, from auto-passed.json
	last       map[string]autoLast // by project name
	handoffErr string
	retried    map[string]bool       // the runs the recovery step has retried, read from auto-retried.json at start (S1618)
	redrafted  map[redraftKey]int    // the decided draft question each item was last redrafted from, read from auto-redrafted.json at start (S1954)
	asked      map[redraftKey]string // the spec fingerprint of the draft whose question was not filed, per item, read from auto-asked.json at start (S1986)
	publish    *AutoPublish          // the last build of the publish pages, nil before the first (S1619)
	publishErr string                // the last build's error, empty when it built or had no pages to build
	now        chan autoNowReq       // the running loop's request channel, nil without a loop (S1646)
	stopped    chan struct{}         // closed when that loop ends (S1646)
	stalled    bool                  // the last full pass found work stalled: a free cloud slot nothing ready can fill (S1985); false until a full pass
	told       autoTold              // what the autopilot has told the owner, read from auto-questions.json at start (S1985)
	pending    map[string]time.Time  // the start of the running pass, by project, while it has no result from that pass (S1929; adj 1271)
	aheadLast  string                // the last project to draft in the shared spec-ahead step (S2185)
}

// autoLast is one project's last pass: res, or err when the wake call failed,
// and what the refill step did (S1617, *proposed*): the slices it started and
// skipped, and refillErr when the step was refused as a whole. The recovery step
// (S1618, *proposed*) adds the runs it retried and recoverErr, its errors. The
// spec-ahead step (S1619, *proposed*) adds the slices it drafted and aheadErr,
// its error; its skips join skipped.
type autoLast struct {
	at         time.Time
	res        *WakeResult
	err        string
	landed     []string
	landErr    string
	started    []string
	skipped    []AutoSkip
	refillErr  string
	retried    []string
	recoverErr string
	drafted    []string
	aheadErr   string
	free       *AutoFree // the free slots the refill left and why its slices waited (S1984; adj 1250)
	matrixErr  string    // the role matrix sync's error, empty when it synced or was skipped (S2210)
}

// autoSpecBatch is the spec-ahead step's batch (S1619, *proposed*): at most 5
// draft roles started for one project in a pass (adj 972, decided: command);
// a slice skipped before any draft runs does not count toward the batch. The
// buffer is the project's spec_ahead_buffer (S1898; adj 1175, decided).
const autoSpecBatch = 5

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
			item.Started, item.Skipped, item.Retried, item.Drafted, item.Landed = last.started, last.skipped, last.retried, last.drafted, last.landed
			item.Free = last.free
			if last.matrixErr != "" || last.landErr != "" || last.refillErr != "" || last.recoverErr != "" || last.aheadErr != "" {
				item.Error = strings.Join(slices.DeleteFunc([]string{item.Error, last.matrixErr, last.landErr, last.recoverErr, last.refillErr, last.aheadErr}, func(s string) bool { return s == "" }), "; ")
			}
		}
		if at, ok := d.auto.pending[proj.Name]; ok {
			item.PassStarted = at.UTC().Format(time.RFC3339)
		}
		out.Projects = append(out.Projects, item)
	}
	// A failed build keeps the last good build's time and count and carries its
	// own error, so Error stays the handoff's alone.
	if d.auto.publish != nil || d.auto.publishErr != "" {
		built := AutoPublish{}
		if d.auto.publish != nil {
			built = *d.auto.publish
		}
		built.Error = d.auto.publishErr
		out.Publish = &built
	}
	return out, nil
}

// wakeErrors joins the errors of a wake's steps. A tracking error that stopped
// the push is on both steps and is named once.
func wakeErrors(res *WakeResult) string {
	var out []string
	for _, text := range []string{res.Tracking.Error, res.Push.Error, res.File.Error, res.Refile.Error} {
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
// the refill step (S1617, *proposed*) and the spec-ahead step (S1619,
// *proposed*) for each project with the switch on, in registry order. It then
// rebuilds the dashboard publish pages once (autoPublish) and saves the handoff
// once. A step's error is recorded and does not stop the other steps.
func (d *Daemon) autoPass(ctx context.Context) {
	d.autoPassFor(ctx, "")
}

// autoRuns reports whether a pass for only runs proj: the named project, whatever
// its switch, or with only empty, a project with the switch on.
func autoRuns(proj registry.Project, only string) bool {
	if only != "" {
		return proj.Name == only
	}
	return proj.Auto
}

// autoPassFor is autoPass for one project when only is a name (S1646,
// *proposed*; adj 1111): that project runs whatever its switch, and no other
// does. With only empty it runs the projects with the switch on. It reports
// whether any project ran.
func (d *Daemon) autoPassFor(ctx context.Context, only string) bool {
	f, err := d.loadRegistry()
	if err != nil {
		return false
	}
	// Every project the pass runs is pending from the pass's start until its own
	// result is stored (S1929; adj 1271), then every project that ran is marked
	// pending again under the last store's lock until the shared spec-ahead
	// step finishes (S2207), so a running pass is never reported as finished
	// in between.
	started := d.cfg.Clock.Now()
	lastIdx := -1
	for i, proj := range f.Projects {
		if autoRuns(proj, only) {
			lastIdx = i
		}
	}
	d.auto.mu.Lock()
	if d.auto.pending == nil {
		d.auto.pending = map[string]time.Time{}
	}
	for _, proj := range f.Projects {
		if autoRuns(proj, only) {
			d.auto.pending[proj.Name] = started
		}
	}
	d.auto.mu.Unlock()
	on := false
	var autoProjects []registry.Project // the auto-on projects of a full pass (S1985)
	var ranProjects []registry.Project  // every project the pass ran, for the shared spec-ahead step (S2185)
	draftedReady := false               // a slice this pass drafted has a ready spec check (S1985)
	for idx, proj := range f.Projects {
		if !autoRuns(proj, only) {
			continue
		}
		on = true
		ranProjects = append(ranProjects, proj)
		if only == "" {
			autoProjects = append(autoProjects, proj)
		}
		last := autoLast{at: d.cfg.Clock.Now()}
		// The role matrix syncs before the land (S2210, adj 1455). A skip is not an
		// error; a failed sync is this project's pass error.
		if _, err := d.matrixSync(ctx, proj.Name); err != nil {
			last.matrixErr = ipc.ErrorOf(err).Message
		}
		var landErr error
		last.landed, landErr = d.autoLand(ctx, proj)
		if landErr != nil {
			last.landErr = ipc.ErrorOf(landErr).Message
		}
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
		last.started, last.skipped, last.free, refillErr = d.autoRefill(ctx, proj)
		if refillErr != nil {
			last.refillErr = ipc.ErrorOf(refillErr).Message
		}
		d.auto.mu.Lock()
		if d.auto.last == nil {
			d.auto.last = map[string]autoLast{}
		}
		d.auto.last[proj.Name] = last
		d.saveAutoPassedLocked()
		delete(d.auto.pending, proj.Name)
		if idx == lastIdx {
			// Re-mark under this same lock, so no reader sees the pass as
			// finished while the spec-ahead step still runs (S2207).
			for _, ran := range ranProjects {
				d.auto.pending[ran.Name] = started
			}
		}
		d.auto.mu.Unlock()
	}
	if !on {
		return false
	}
	// The shared spec-ahead step runs once over the projects that ran, after
	// every refill, so a slice a refill is about to start is not drafted over
	// (S1619; shared since S2185).
	d.auto.mu.Lock()
	after := d.auto.aheadLast
	d.auto.mu.Unlock()
	aheadResults, lastAhead := d.specAheadShare(ctx, ranProjects, after, autoSpecBatch)
	d.auto.mu.Lock()
	d.auto.aheadLast = lastAhead
	d.auto.mu.Unlock()
	for _, proj := range ranProjects {
		res := aheadResults[proj.Name]
		d.auto.mu.Lock()
		last := d.auto.last[proj.Name]
		last.drafted = res.drafted
		last.skipped = append(last.skipped, res.skipped...)
		if res.err != nil {
			last.aheadErr = ipc.ErrorOf(res.err).Message
		}
		d.auto.last[proj.Name] = last
		d.saveAutoPassedLocked()
		delete(d.auto.pending, proj.Name)
		d.auto.mu.Unlock()
		for _, id := range res.drafted {
			if d.specReady(proj.Name, id) {
				draftedReady = true
			}
		}
		wakeErr := ""
		if last.res != nil {
			wakeErr = wakeErrors(last.res)
		}
		reason := strings.Join(slices.DeleteFunc([]string{last.err, last.matrixErr, last.landErr, last.recoverErr, last.refillErr, last.aheadErr, wakeErr}, func(s string) bool { return s == "" }), "; ")
		if reason != "" {
			d.runs.notifications.autoNotify(proj, "auto-failure", reason)
		}
	}
	var passErrs []error
	if only == "" {
		if err := d.autoQuestions(ctx, f, autoProjects, draftedReady); err != nil {
			passErrs = append(passErrs, err)
		}
	}
	d.autoPublish(ctx, f)
	if err := d.daemonHandoff(ctx); err != nil {
		passErrs = append(passErrs, err)
	}
	text := ""
	if err := errors.Join(passErrs...); err != nil {
		text = err.Error()
	}
	d.auto.mu.Lock()
	d.auto.handoffErr = text
	if ctx.Err() == nil {
		d.auto.ended = d.cfg.Clock.Now()
		d.saveAutoPassedLocked()
	}
	d.auto.mu.Unlock()
	return true
}

// autoNowReq asks the loop for a pass now: the project to run, empty for every
// project with the switch on, and a channel the loop closes when the pass ends.
type autoNowReq struct {
	project string
	done    chan struct{}
}

// autoPassNow serves auto.pass (S1646, *proposed*; adj 1111): one pass now, for
// the projects with the switch on or for the named project whatever its switch.
// The loop runs it, on its own context, so it never overlaps the timed pass and
// a client that leaves does not cancel it. The reply is the status after it. A
// request the loop takes after its context ended is not run: the call returns
// the daemon-is-stopping error (S1688, adj 1114).
// Run (internal/daemon/daemon.go) always starts autoLoop in a goroutine, so a
// running daemon sends the request to the loop. The pass runs inline, through
// autoPassFor on the caller's context, only when no loop is up: a daemon under
// test, or the short time before the loop has started or after it has ended.
func (d *Daemon) autoPassNow(ctx context.Context, p AutoPassParams) (AutoStatusResult, error) {
	f, err := d.loadRegistry()
	if err != nil {
		return AutoStatusResult{}, err
	}
	if p.Project != "" {
		if !slices.ContainsFunc(f.Projects, func(proj registry.Project) bool { return proj.Name == p.Project }) {
			return AutoStatusResult{}, notFound(p.Project, f)
		}
	} else if !slices.ContainsFunc(f.Projects, func(proj registry.Project) bool { return proj.Auto }) {
		return AutoStatusResult{}, badParams(errors.New("no project has auto on; name a PROJECT"))
	}
	d.auto.mu.Lock()
	now, stopped := d.auto.now, d.auto.stopped
	d.auto.mu.Unlock()
	if now == nil {
		d.autoPassFor(ctx, p.Project)
		return d.autoStatus()
	}
	req := autoNowReq{project: p.Project, done: make(chan struct{})}
	select {
	case now <- req:
	case <-stopped:
		return AutoStatusResult{}, errors.New("auto.pass: the daemon is stopping")
	case <-ctx.Done():
		return AutoStatusResult{}, ctx.Err()
	}
	select {
	case <-req.done:
	case <-stopped:
		return AutoStatusResult{}, errors.New("auto.pass: the daemon is stopping")
	case <-ctx.Done():
		return AutoStatusResult{}, ctx.Err()
	}
	return d.autoStatus()
}

// autoPublish rebuilds the dashboard publish pages once per pass when
// dashboard_artifact or any project's report_artifact is set (S1619,
// *proposed*; adj 1083), in reports/publish of the state directory. A session
// still publishes them (adj 1063). A build error is kept for auto.status.
func (d *Daemon) autoPublish(ctx context.Context, f *registry.File) {
	if f.DashboardArtifact == "" && !slices.ContainsFunc(f.Projects, func(p registry.Project) bool { return p.ReportArtifact != "" }) {
		return
	}
	list, err := d.dashboardPublish(ctx, filepath.Join(d.cfg.Paths.Dir, "reports", "publish"))
	d.auto.mu.Lock()
	defer d.auto.mu.Unlock()
	d.auto.publishErr = ""
	if err != nil {
		d.auto.publishErr = err.Error()
		return
	}
	if list != nil {
		d.auto.publish = &AutoPublish{BuiltAt: list.BuiltAt, Pages: len(list.Pages)}
	}
}

// autoLoop runs a pass every autoPassEvery until ctx ends. The pass runs on the
// loop's goroutine, not on the timer's, so two passes never overlap. A request
// from autoPassNow (S1646, *proposed*) runs there too, and the timer restarts
// after it, as after any pass. A request taken after ctx ended is not run; the
// loop returns and closes stopped (S1688). The first timer runs for what is
// left of the interval since the last completed pass, so a restart does not
// reset the wait and a due pass starts as soon as the loop is up; every later
// timer is autoPassEvery.
func (d *Daemon) autoLoop(ctx context.Context) {
	now, stopped := make(chan autoNowReq), make(chan struct{})
	d.auto.mu.Lock()
	d.auto.now, d.auto.stopped = now, stopped
	wait := autoPassEvery
	if !d.auto.ended.IsZero() {
		wait = autoPassEvery - d.cfg.Clock.Now().Sub(d.auto.ended)
		if wait < 0 {
			wait = 0
		}
		if wait > autoPassEvery {
			wait = autoPassEvery
		}
	}
	d.auto.mu.Unlock()
	defer func() {
		d.auto.mu.Lock()
		d.auto.now, d.auto.stopped = nil, nil
		d.auto.mu.Unlock()
		close(stopped)
	}()
	for {
		// A new channel for each timer, so a timer that fired while a requested
		// pass ran does not start a second pass at once.
		fire := make(chan struct{}, 1)
		timer := d.cfg.Clock.AfterFunc(wait, func() { fire <- struct{}{} })
		wait = autoPassEvery
		select {
		case <-ctx.Done():
			timer.Stop()
			return
		case <-fire:
			d.autoPass(ctx)
		case req := <-now:
			timer.Stop()
			if ctx.Err() != nil {
				// Taken after the context ended: run nothing and leave req.done
				// open; autoPassNow sees stopped close.
				return
			}
			d.autoPassFor(ctx, req.project)
			close(req.done)
		}
	}
}
