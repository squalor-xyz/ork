// SPDX-License-Identifier: GPL-3.0-or-later

package daemon

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/squalor-xyz/ork/internal/clirun"
	"github.com/squalor-xyz/ork/internal/engine"
	"github.com/squalor-xyz/ork/internal/ipc"
	"github.com/squalor-xyz/ork/internal/registry"
)

// projectWake commits tracking files when wake_commit is on and pushes the
// main checkout when push is on (S803; adj 806, decided). A registered
// project always returns both steps. The method does not take specMu:
// trackingCommit takes it for the commit and releases it before the push.
func (d *Daemon) projectWake(ctx context.Context, p WakeParams) (*WakeResult, error) {
	if p.Project == "" {
		return nil, badParams(errors.New("project.wake needs a project"))
	}
	proj, err := d.registered(p.Project)
	if err != nil {
		return nil, err
	}
	res := &WakeResult{Push: WakeStep{State: "off"}, Tracking: WakeStep{State: "off"}}
	if !proj.Push && !proj.WakeCommit {
		return res, nil
	}
	msg, bad := wakeBranch(ctx, d.runDeps(proj), proj)
	if bad {
		if proj.WakeCommit {
			res.Tracking = WakeStep{State: "error", Error: msg}
		}
		if proj.Push {
			res.Push = WakeStep{State: "error", Error: msg}
		}
		return res, nil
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
	if !proj.Push {
		return res, nil
	}
	if res.Tracking.State == "error" {
		res.Push = WakeStep{State: "error", Error: res.Tracking.Error}
		return res, nil
	}
	if _, err := engine.PlainGit(d.runDeps(proj))(ctx, proj.Path, "push"); err != nil {
		res.Push = WakeStep{State: "error", Error: "git push: " + err.Error()}
		return res, nil
	}
	res.Push.State = "ok"
	return res, nil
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
