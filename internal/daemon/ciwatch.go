// SPDX-License-Identifier: GPL-3.0-or-later

package daemon

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/squalor-xyz/ork/internal/clirun"
	"github.com/squalor-xyz/ork/internal/engine"
	"github.com/squalor-xyz/ork/internal/registry"
	"github.com/squalor-xyz/ork/internal/runrec"
)

// The CI watch after a push ork made (S1900; owner, Jon, 2026-12-15): the
// daemon polls gh for the CI runs of the pushed commit, and files each failed
// run as an item keyed ci-RUNID with the tail of its failing log.
const (
	ciWatchTimeout   = 30 * time.Minute
	ciWatchPoll      = time.Minute
	ciFailedMaxLines = 200
	ciFailedMaxBytes = 16 << 10
)

// ciGHFunc runs gh with args in dir and returns its stdout.
type ciGHFunc func(ctx context.Context, dir string, args ...string) ([]byte, error)

// ciRun is one row of `gh run list --json`.
type ciRun struct {
	ID         int64  `json:"databaseId"`
	Status     string `json:"status"`
	Conclusion string `json:"conclusion"`
	URL        string `json:"url"`
	Workflow   string `json:"workflowName"`
}

// startCIWatch starts the CI watch of sha in proj, in the background under the
// daemon's lifetime. A watch starts once per commit and project, so a commit
// that origin gets again starts none (S1900). A closed run manager starts none.
// The seam in tests records the call instead.
func (d *Daemon) startCIWatch(proj registry.Project, sha string) {
	d.runs.mu.Lock()
	if d.runs.closed || d.runs.ciSeen[proj.Path] == sha {
		d.runs.mu.Unlock()
		return
	}
	if d.runs.ciSeen == nil {
		d.runs.ciSeen = map[string]string{}
	}
	d.runs.ciSeen[proj.Path] = sha
	if d.runs.ciWatch != nil {
		d.runs.mu.Unlock()
		d.runs.ciWatch(proj, sha)
		return
	}
	if d.runs.ciCancel == nil {
		d.runs.ciCtx, d.runs.ciCancel = context.WithCancel(d.runs.ctx)
	}
	d.runs.wg.Add(1)
	ctx := d.runs.ciCtx
	d.runs.mu.Unlock()
	go func() {
		defer d.runs.wg.Done()
		d.ciWatch(ctx, proj, sha)
	}()
}

// ciPushMark is origin's branch tip taken before a push ork makes. The tip
// after the push tells startPushCIWatch whether the push moved origin's branch,
// and which commits it sent. The zero mark starts no watch.
type ciPushMark struct {
	on   bool
	name string
	proj registry.Project
	tip  string
	err  error // the tip could not be read, or the project is not registered
}

// remoteTip reads origin's branch tip, the upstream of the current branch.
func (d *Daemon) remoteTip(ctx context.Context, proj registry.Project) (string, error) {
	res, err := engine.PlainGit(d.runDeps(proj))(ctx, proj.Path, "rev-parse", "--verify", "@{u}")
	if err != nil {
		return "", fmt.Errorf("git rev-parse @{u}: %w", err)
	}
	return strings.TrimSpace(string(res.Stdout)), nil
}

// markPush takes the mark of a push that is about to run in proj.
func (d *Daemon) markPush(ctx context.Context, proj registry.Project) ciPushMark {
	tip, err := d.remoteTip(ctx, proj)
	return ciPushMark{on: true, name: proj.Name, proj: proj, tip: tip, err: err}
}

// markLandingPush takes the mark of the push a landing in the project name
// makes. A project with push off gets the zero mark.
func (d *Daemon) markLandingPush(name string) ciPushMark {
	proj, err := d.registered(name)
	if err != nil {
		return ciPushMark{on: true, name: name, err: err}
	}
	if !proj.Push {
		return ciPushMark{}
	}
	return d.markPush(d.runs.ctx, proj)
}

// startPushCIWatch starts the CI watch of the commits that the push marked m
// sent. It starts one only when the push moved origin's branch, and when the
// pushed commits change a file outside .slicer/ (S1900; owner decision 2 and
// finding 1, 2026-12-16). Any error logs one line and starts no watch.
func (d *Daemon) startPushCIWatch(ctx context.Context, m ciPushMark) {
	if !m.on {
		return
	}
	if m.err != nil {
		d.ciLogf("CI watch %s: %v\n", m.name, m.err)
		return
	}
	after, err := d.remoteTip(ctx, m.proj)
	if err != nil {
		d.ciLogf("CI watch %s: %v\n", m.name, err)
		return
	}
	if after == m.tip {
		return
	}
	res, err := engine.PlainGit(d.runDeps(m.proj))(ctx, m.proj.Path, "diff", "--name-only", m.tip, after)
	if err != nil {
		d.ciLogf("CI watch %s: git diff --name-only: %v\n", m.name, err)
		return
	}
	if ciSlicerOnly(string(res.Stdout)) {
		return
	}
	d.startCIWatch(m.proj, after)
}

// ciSlicerOnly reports whether every path in a name-only diff is under .slicer/.
// An empty diff counts as slicer-only.
func ciSlicerOnly(names string) bool {
	for _, name := range strings.Split(names, "\n") {
		if name != "" && !strings.HasPrefix(name, ".slicer/") {
			return false
		}
	}
	return true
}

// ciWatch polls gh for the CI runs of sha until every run has completed, or
// until the watch times out. Then it files each failed run (S1900).
func (d *Daemon) ciWatch(ctx context.Context, proj registry.Project, sha string) {
	short := sha
	if len(short) > 7 {
		short = short[:7]
	}
	lookPath := d.runs.ciLookPath
	if lookPath == nil {
		lookPath = exec.LookPath
	}
	bin, err := lookPath("gh")
	if err != nil {
		d.ciLogf("CI watch %s: gh is not on PATH\n", short)
		return
	}
	gh := ciGHFunc(d.runs.ciGH)
	if gh == nil {
		gh = func(ctx context.Context, dir string, args ...string) ([]byte, error) {
			res, err := clirun.Run(ctx, clirun.Call{Bin: bin, Args: args, Dir: dir, Env: append(os.Environ(), "GH_PROMPT_DISABLED=1"), Timeout: 2 * time.Minute})
			return res.Stdout, err
		}
	}
	poll, timeout := ciWatchPoll, ciWatchTimeout
	if d.runs.ciPoll > 0 {
		poll = d.runs.ciPoll
	}
	if d.runs.ciTimeout > 0 {
		timeout = d.runs.ciTimeout
	}
	deadline := time.Now().Add(timeout)
	var runs []ciRun
	for {
		listed, err := ciListRuns(ctx, gh, proj.Path, sha)
		if err != nil {
			d.ciLogf("CI watch %s: gh run list: %v\n", short, err)
		} else if ciAllDone(listed) {
			runs = listed
			break
		}
		if !time.Now().Before(deadline) {
			d.ciLogf("CI watch %s: timed out after %v\n", short, timeout)
			return
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(poll):
		}
	}
	deps := d.runDeps(proj)
	for _, r := range runs {
		if !ciFailed(r.Conclusion) {
			continue
		}
		out, err := gh(ctx, proj.Path, "run", "view", strconv.FormatInt(r.ID, 10), "--log-failed")
		if err != nil {
			d.ciLogf("CI watch %s: gh run view %d: %v\n", short, r.ID, err)
			continue
		}
		added, err := deps.Slicer.Add(ctx, runrec.Writer{}, proj.Path, fmt.Sprintf("CI failed: %s on %s", r.Workflow, short), "", fmt.Sprintf("ci-%d", r.ID))
		if err != nil {
			d.ciLogf("CI watch %s: slicer add ci-%d: %v\n", short, r.ID, err)
			continue
		}
		if added.Existing {
			continue
		}
		note := fmt.Sprintf("CI run %s failed on %s.\n\n```\n%s\n```", r.URL, sha, ciFailedLines(string(out)))
		if err := deps.Slicer.Note(ctx, runrec.Writer{}, proj.Path, added.ID, note); err != nil {
			d.ciLogf("CI watch %s: slicer note %s: %v\n", short, added.ID, err)
		}
	}
}

// ciListRuns reads the CI runs of sha with gh.
func ciListRuns(ctx context.Context, gh ciGHFunc, dir, sha string) ([]ciRun, error) {
	out, err := gh(ctx, dir, "run", "list", "--commit", sha, "--json", "databaseId,status,conclusion,url,workflowName")
	if err != nil {
		return nil, err
	}
	var runs []ciRun
	if err := json.Unmarshal(out, &runs); err != nil {
		return nil, err
	}
	return runs, nil
}

// ciAllDone reports whether runs holds runs and every one has completed.
func ciAllDone(runs []ciRun) bool {
	if len(runs) == 0 {
		return false
	}
	for _, r := range runs {
		if r.Status != "completed" {
			return false
		}
	}
	return true
}

// ciFailed reports whether a completed run's conclusion is a failure.
func ciFailed(conclusion string) bool {
	return conclusion == "failure" || conclusion == "timed_out" || conclusion == "startup_failure"
}

// ciFailedLines keeps the last ciFailedMaxLines lines of a failed log, and of
// those the last ciFailedMaxBytes bytes, cut at a rune boundary.
func ciFailedLines(log string) string {
	lines := strings.Split(strings.TrimRight(log, "\n"), "\n")
	if len(lines) > ciFailedMaxLines {
		lines = lines[len(lines)-ciFailedMaxLines:]
	}
	text := strings.Join(lines, "\n")
	if len(text) > ciFailedMaxBytes {
		cut := len(text) - ciFailedMaxBytes
		for cut < len(text) && !utf8.RuneStart(text[cut]) {
			cut++
		}
		text = text[cut:]
	}
	return text
}

// ciLogf writes a CI watch line to the run manager's log, stderr by default.
func (d *Daemon) ciLogf(format string, args ...any) {
	w := d.runs.ciLog
	if w == nil {
		w = os.Stderr
	}
	fmt.Fprintf(w, format, args...)
}
