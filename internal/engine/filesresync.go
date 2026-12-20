// SPDX-License-Identifier: GPL-3.0-or-later

package engine

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"strings"

	"github.com/squalor-xyz/ork/internal/runrec"
)

// filesSum is the SHA-256 of a Files body as ork compares it: trimmed, in hex.
func filesSum(body string) string {
	sum := sha256.Sum256([]byte(strings.TrimSpace(body)))
	return hex.EncodeToString(sum[:])
}

// resyncFiles copies a Files section that changed on main into the run's
// worktree slice, so the next role's brief lists it (S1816, adj 1216). The
// worktree's slice is the one a brief reads, and it is not updated when main
// changes after the worktree exists. ork copies only when the branch did not
// change Files: the worktree's body is the merge base's, or the copy ork made
// last (Record.FilesResynced). Anything that fails leaves the worktree as it is
// and never pauses the run. runRound calls it for a round that runs alone; review
// and runBatch call it once before the rounds that run at the same time start.
func (e *Engine) resyncFiles(ctx context.Context, rec runrec.Record) {
	mainRaw, err := e.d.Slicer.ShowRaw(ctx, e.proj.Path, rec.Item)
	if err != nil {
		return
	}
	root, err := e.slicerRoot(ctx, rec)
	if err != nil {
		return
	}
	workRaw, err := e.d.Slicer.ShowRaw(ctx, root, rec.Item)
	if err != nil {
		return
	}
	mainFiles := strings.TrimSpace(filesBodyFromSlice(string(mainRaw)))
	workFiles := strings.TrimSpace(filesBodyFromSlice(string(workRaw)))
	if mainFiles == "" || mainFiles == workFiles {
		return
	}
	base, err := e.mergeBase(ctx, rec)
	if err != nil {
		return
	}
	baseRaw, err := e.sliceAtCommit(ctx, rec, base)
	if err != nil {
		return
	}
	baseFiles := strings.TrimSpace(filesBodyFromSlice(string(baseRaw)))
	if mainFiles == baseFiles {
		return
	}
	if workFiles != baseFiles && filesSum(workFiles) != rec.FilesResynced {
		return
	}
	if err := e.d.Slicer.EditReplace(ctx, e.wr, root, rec.Item, "Files", mainFiles); err != nil {
		return
	}
	_ = e.run.Update(func(r *runrec.Record) { r.FilesResynced = filesSum(mainFiles) })
}
