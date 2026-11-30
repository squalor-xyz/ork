// SPDX-License-Identifier: GPL-3.0-or-later

package daemon

import (
	"context"
	"errors"
	"fmt"

	"github.com/squalor-xyz/ork/internal/engine"
	"github.com/squalor-xyz/ork/internal/ipc"
	"github.com/squalor-xyz/ork/internal/runrec"
)

// defaultBaseBranch is the base branch of a tracking commit that names none
// (S405, *proposed*; adj 461). Nothing is stored for it.
const defaultBaseBranch = "main"

// trackingCommit commits the project's uncommitted tracking files on the base
// branch of its main checkout. It holds specMu, so it does not commit half of
// a spec answer that is still being filed.
func (d *Daemon) trackingCommit(ctx context.Context, p TrackingCommitParams) (*TrackingCommitResult, error) {
	if p.Project == "" {
		return nil, badParams(errors.New("tracking commit needs a project"))
	}
	d.runs.specMu.Lock()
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
	got, err := engine.CommitTrackingFiles(ctx, engine.PlainGit(deps), proj.Path, base, p.Leave)
	if err != nil {
		var refusal *engine.TrackingError
		if errors.As(err, &refusal) {
			return nil, &ipc.Error{Code: refusal.Code, Message: refusal.Message}
		}
		return nil, err
	}
	return &TrackingCommitResult{Hash: got.Hash, Subject: got.Subject, Files: len(got.Files)}, nil
}
