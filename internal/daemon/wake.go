// SPDX-License-Identifier: GPL-3.0-or-later

package daemon

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/squalor-xyz/ork/internal/clirun"
	"github.com/squalor-xyz/ork/internal/engine"
	"github.com/squalor-xyz/ork/internal/ipc"
	"github.com/squalor-xyz/ork/internal/registry"
	"github.com/squalor-xyz/ork/internal/runrec"
)

// projectWake files open later findings when file_later is on, commits
// tracking files when wake_commit is on, re-files a clash after the commit
// (S1821; adj 1220: when wake_refile is on, else only reports it), and pushes
// the main checkout when push is on (S803; adj 806, decided; S809; adj 808,
// decided). A registered project always returns all four steps. The method does not take specMu:
// trackingCommit takes it for the commit and releases it before the push.
// Filing takes each run's lock inside fileFinding, after engineRunsRead has
// released the run-manager lock.
func (d *Daemon) projectWake(ctx context.Context, p WakeParams) (*WakeResult, error) {
	if p.Project == "" {
		return nil, badParams(errors.New("project.wake needs a project"))
	}
	proj, err := d.registered(p.Project)
	if err != nil {
		return nil, err
	}
	res := &WakeResult{Push: WakeStep{State: "off"}, Tracking: WakeStep{State: "off"}, File: WakeStep{State: "off"}, Refile: WakeStep{State: "off"}}
	if !proj.Push && !proj.WakeCommit && !proj.FileLater && !proj.WakeRefile {
		return res, nil
	}
	msg, bad := wakeBranch(ctx, d.runDeps(proj), proj)
	if bad {
		if proj.FileLater {
			res.File = WakeStep{State: "error", Error: msg}
		}
		if proj.WakeCommit {
			res.Tracking = WakeStep{State: "error", Error: msg}
		}
		if proj.WakeRefile {
			res.Refile = WakeStep{State: "error", Error: msg}
		}
		if proj.Push {
			res.Push = WakeStep{State: "error", Error: msg}
		}
		return res, nil
	}
	if proj.FileLater {
		res.File = d.wakeFileLater(ctx, proj)
	}
	if proj.WakeCommit {
		got, err := d.trackingCommit(ctx, TrackingCommitParams{Project: p.Project})
		if err != nil {
			e := ipc.ErrorOf(err)
			if e.Code == CodeNothingToCommit {
				res.Tracking.State = "nothing_to_commit"
			} else {
				res.Tracking = WakeStep{State: "error", Error: e.Message}
			}
		} else {
			res.Tracking = WakeStep{State: "committed", Hash: got.Hash, Subject: got.Subject, Files: got.Files}
		}
	}
	res.Refile = d.wakeRefile(ctx, proj)
	if !proj.Push {
		return res, nil
	}
	if res.Tracking.State == "error" {
		res.Push = WakeStep{State: "error", Error: res.Tracking.Error}
		return res, nil
	}
	if proj.WakeRefile && (res.Refile.State == "error" || res.Refile.State == "refused") {
		res.Push = WakeStep{State: "error", Error: res.Refile.Error}
		return res, nil
	}
	release, ok := d.runs.deps.Landings.TryAcquire(proj.Path)
	if !ok {
		res.Push = WakeStep{State: "error", Error: "git pull skipped: a landing is in progress"}
		return res, nil
	}
	defer release()
	git := d.runDeps(proj).GitBin
	if git == "" {
		git = "git"
	}
	if _, err := clirun.Run(ctx, clirun.Call{Bin: git, Args: []string{"-C", proj.Path, "pull", "--ff-only"}, Env: append(os.Environ(), "GIT_TERMINAL_PROMPT=0"), Timeout: 2 * time.Minute}); err != nil {
		res.Push = WakeStep{State: "error", Error: strings.Replace(pushErrorText(err), "git push:", "git pull:", 1)}
		return res, nil
	}
	mark := d.markPush(ctx, proj)
	if _, err := engine.PlainGit(d.runDeps(proj))(ctx, proj.Path, "push"); err != nil {
		res.Push = WakeStep{State: "error", Error: pushErrorText(err)}
		return res, nil
	}
	res.Push.State = "ok"
	d.startPushCIWatch(ctx, mark)
	return res, nil
}

// pushErrorText keeps the exit status and stderr without the git call or paths.
func pushErrorText(err error) string {
	var exitErr *clirun.ExitError
	if errors.As(err, &exitErr) {
		text := fmt.Sprintf("git push: exit %d", exitErr.Result.ExitCode)
		if stderr := strings.TrimSpace(string(exitErr.Result.Stderr)); stderr != "" {
			text += ": " + stderr
		}
		return text
	}
	return "git push: " + err.Error()
}

// wakeFileLater files every open later finding through fileFinding. One
// failure does not stop the rest. A run-store listing error is kept: the
// runs that were read are still filed, and the step is an error that names
// the listing failure with any per-finding failures. The run-manager lock is
// not held here: engineRunsRead releases it, and fileFinding takes the
// per-run lock first.
func (d *Daemon) wakeFileLater(ctx context.Context, proj registry.Project) WakeStep {
	runs, listErr := d.engineRunsRead(proj.Name)
	type pair struct {
		run string
		n   int
	}
	var todo []pair
	for _, r := range runs {
		for _, f := range r.OpenFindings(runs...) {
			if f.Kind == runrec.FindingLater && f.Filed == "" {
				todo = append(todo, pair{r.ID, f.N})
			}
		}
	}
	// One pull before the loop (S1644, adj 1110): the FileLater calls in the loop
	// skip it by the 60-second rule, after a failed pull too (S1686), and get
	// the same warning. The filing goes on whatever it returns, and a warning
	// goes on the step, whatever the step's state.
	var warning string
	if len(todo) > 0 {
		warning = engine.PullBeforeFiling(ctx, d.runDeps(proj), proj.Path)
	}
	var ids, errs []string
	for _, item := range todo {
		reply, err := d.fileFinding(ctx, RunAction{Run: item.run, Finding: item.n})
		if err != nil {
			errs = append(errs, fmt.Sprintf("run %s finding %d: %s", item.run, item.n, err.Error()))
			continue
		}
		const mark = "filed as "
		at := strings.Index(reply.Message, mark)
		if at < 0 {
			errs = append(errs, fmt.Sprintf("run %s finding %d: %s", item.run, item.n, reply.Message))
			continue
		}
		ids = append(ids, reply.Message[at+len(mark):])
	}
	if listErr != nil {
		errs = append(errs, listErr.Error())
	}
	if len(errs) > 0 {
		return WakeStep{State: "error", IDs: ids, Error: strings.Join(errs, "; "), Warning: warning}
	}
	if len(ids) == 0 {
		return WakeStep{State: "nothing_to_file", Warning: warning}
	}
	return WakeStep{State: "filed", IDs: ids, Warning: warning}
}

// wakeBranch reads the checkout the way CommitTrackingFiles does and compares
// it with the default base branch. There is no --base flag and no stored base
// (adj 461). bad is false when the checkout is on that branch.
func wakeBranch(ctx context.Context, deps engine.Deps, proj registry.Project) (msg string, bad bool) {
	res, err := engine.PlainGit(deps)(ctx, proj.Path, "symbolic-ref", "--short", "HEAD")
	if err != nil {
		var exit *clirun.ExitError
		if errors.As(err, &exit) && exit.Result.ExitCode == 1 {
			return "the main checkout is not on a branch, not the base branch " + defaultBaseBranch, true
		}
		return fmt.Sprintf("git symbolic-ref: %v", err), true
	}
	branch := strings.TrimSpace(string(res.Stdout))
	if branch != defaultBaseBranch {
		return "the main checkout is on " + branch + ", not the base branch " + defaultBaseBranch, true
	}
	return "", false
}
