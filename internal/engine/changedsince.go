// SPDX-License-Identifier: GPL-3.0-or-later

package engine

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/squalor-xyz/ork/internal/runrec"
)

const changedSinceLimit = 100

// changedSinceSection lists, with status letters, the files that differ
// between the start tree of the session's last ok round and the current
// worktree (S1436). Tracking files are left out. A failed read gives one
// "Check incomplete" line and never blocks the run. It returns nil for an
// empty session, a session with no ok row, or a last ok row with no start
// tree.
func (e *Engine) changedSinceSection(ctx context.Context, rec runrec.Record, session, tmpDir string) *BriefSection {
	const title = "Changed since your last report"
	if session == "" {
		return nil
	}
	var prev *runrec.RoleRecord
	for i := len(rec.Roles) - 1; i >= 0; i-- {
		old := &rec.Roles[i]
		if old.Part == "" && old.Session == session && old.Exit == string(ExitOK) {
			prev = old
			break
		}
	}
	if prev == nil || prev.StartTree == "" {
		return nil
	}
	incomplete := &BriefSection{Title: title, Body: "Check incomplete: the files changed since your last report could not be listed; this does not block the run."}
	current, err := e.worktreeTree(ctx, rec.Worktree, tmpDir)
	if err != nil {
		return incomplete
	}
	out, err := e.gitRead(ctx, rec.Worktree, "diff-tree", "-r", "--name-status", "-z", "--no-renames", prev.StartTree, current)
	if err != nil {
		return incomplete
	}
	type changedFile struct {
		status, path string
	}
	var files []changedFile
	parts := strings.Split(out, "\x00")
	for i := 0; i+1 < len(parts); i += 2 {
		status, p := parts[i], parts[i+1]
		if p == "" || baseOverlayTrackingPath(p) {
			continue
		}
		files = append(files, changedFile{status, p})
	}
	slices.SortFunc(files, func(a, b changedFile) int { return strings.Compare(a.path, b.path) })
	files = slices.CompactFunc(files, func(a, b changedFile) bool { return a == b })
	if len(files) == 0 {
		return &BriefSection{Title: title, Body: fmt.Sprintf("No file changed since your session's last report (%s round %d), apart from any tracking files.", prev.Role, prev.Round)}
	}
	leftOut := 0
	if len(files) > changedSinceLimit {
		leftOut = len(files) - changedSinceLimit
		files = files[:changedSinceLimit]
	}
	var b strings.Builder
	fmt.Fprintf(&b, "These are the files changed since your session's last report (%s round %d); tracking files are left out. `git diff %s %s -- PATH` shows one file's change.", prev.Role, prev.Round, prev.StartTree, current)
	for _, f := range files {
		fmt.Fprintf(&b, "\n- %s `%s`", f.status, f.path)
	}
	if leftOut > 0 {
		fmt.Fprintf(&b, "\nAnd %d more file(s) left out.", leftOut)
	}
	return &BriefSection{Title: title, Body: b.String()}
}
