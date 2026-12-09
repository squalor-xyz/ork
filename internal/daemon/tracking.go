// SPDX-License-Identifier: GPL-3.0-or-later

package daemon

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/squalor-xyz/ork/internal/engine"
	"github.com/squalor-xyz/ork/internal/ipc"
	"github.com/squalor-xyz/ork/internal/runrec"
)

// defaultBaseBranch is the base branch of a tracking commit that names none
// (S405, *proposed*; adj 461). Nothing is stored for it.
const defaultBaseBranch = "main"

// trackingSpecWait is how long a tracking commit waits for a running spec
// check, spec answer or spec draft to release specMu before it refuses (S932).
// It is a variable so tests can shorten it.
var trackingSpecWait = 10 * time.Second

// trackingCommit commits the project's uncommitted tracking files on the base
// branch of its main checkout. It holds specMu, so it does not commit half of
// a spec answer that is still being filed. It waits at most trackingSpecWait
// for specMu and then refuses, so a long spec check does not hang it (S932).
func (d *Daemon) trackingCommit(ctx context.Context, p TrackingCommitParams) (*TrackingCommitResult, error) {
	if p.Project == "" {
		return nil, badParams(errors.New("tracking commit needs a project"))
	}
	if err := d.waitSpecLock(ctx, p.Project); err != nil {
		return nil, err
	}
	defer d.runs.specMu.Unlock()
	proj, err := d.registered(p.Project)
	if err != nil {
		return nil, err
	}
	base := p.Base
	if base == "" {
		base = defaultBaseBranch
	}
	// slicer edit renders lazily, so the render of the last section edited can
	// be stale. Render first: the commit holds the current render and none is
	// left modified in the main checkout (S776).
	deps := d.runDeps(proj)
	if err := deps.Slicer.Render(ctx, runrec.Writer{}, proj.Path); err != nil {
		return nil, fmt.Errorf("slicer render: %w", err)
	}
	// A cancel kills git, which then leaves .git/index.lock in the main checkout,
	// so a daemon that is exiting lets the commit finish (S1594). Each git call
	// keeps its own time limit.
	got, err := engine.CommitTrackingFiles(context.WithoutCancel(ctx), engine.PlainGit(deps), proj.Path, base, p.Leave)
	if err != nil {
		var refusal *engine.TrackingError
		if errors.As(err, &refusal) {
			return nil, &ipc.Error{Code: refusal.Code, Message: refusal.Message}
		}
		return nil, err
	}
	return &TrackingCommitResult{Hash: got.Hash, Subject: got.Subject, Files: len(got.Files)}, nil
}

// waitSpecLock takes specMu for a tracking commit on project, trying every
// 50ms. It refuses once trackingSpecWait has passed since the first try and
// returns ctx.Err() when ctx is done; on either error specMu is not held.
func (d *Daemon) waitSpecLock(ctx context.Context, project string) error {
	start := time.Now()
	for {
		if d.runs.specMu.TryLock() {
			return nil
		}
		if time.Since(start) >= trackingSpecWait {
			return &ipc.Error{Code: CodeRefused, Message: "a spec check, spec answer or spec draft on " + project + " holds the spec lock; run ork tracking commit again when it ends"}
		}
		timer := time.NewTimer(50 * time.Millisecond)
		select {
		case <-ctx.Done():
			timer.Stop()
			return ctx.Err()
		case <-timer.C:
		}
	}
}
