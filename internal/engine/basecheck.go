// SPDX-License-Identifier: GPL-3.0-or-later

package engine

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/squalor-xyz/ork/internal/runrec"
)

// S910 separates landing problems already present on the merged base.
func splitBaseRed(branch, base []string) (baseRed, own []string) {
	for _, p := range branch {
		found := false
		for _, b := range base {
			if p == b {
				found = true
				break
			}
		}
		if found {
			baseRed = append(baseRed, p)
		} else {
			own = append(own, p)
		}
	}
	return
}

func (e *Engine) baseSlicerProblems(ctx context.Context, rec runrec.Record, base string) (commit string, problems []string, err error) {
	out, err := e.gitRead(ctx, rec.Worktree, "merge-base", "HEAD", base)
	if err != nil {
		return "", nil, err
	}
	commit = strings.TrimSpace(out)
	dir := filepath.Join(e.run.Dir(), "tmp", fmt.Sprintf("base-check-%d", rec.Round))
	if _, err := os.Stat(dir); err == nil {
		_, _ = e.gitWrite(ctx, rec.Worktree, "worktree", "remove", "--force", dir)
		if err := os.RemoveAll(dir); err != nil {
			return commit, nil, err
		}
	}
	if _, err := e.gitWrite(ctx, rec.Worktree, "worktree", "add", "--detach", dir, commit); err != nil {
		return commit, nil, err
	}
	defer func() {
		_, _ = e.gitWrite(context.WithoutCancel(ctx), rec.Worktree, "worktree", "remove", "--force", dir)
	}()
	res, err := e.d.Slicer.Check(ctx, dir)
	if err != nil {
		return commit, nil, err
	}
	for _, raw := range res.Problems {
		var p string
		if json.Unmarshal(raw, &p) == nil && strings.TrimSpace(string(raw)) != "null" {
			problems = append(problems, p)
		}
	}
	return commit, problems, nil
}

func baseRedReason(base, commit string, problems []string, runID string) string {
	return oneLine(fmt.Sprintf("land paused: base-red: slicer check reports the same problems on %s at %.8s, so they are not from this slice: %s. ork does not edit tracking files. Fix them on %s, then ork retry %s", base, commit, strings.Join(problems, "; "), base, runID))
}

func baseRedNote(base, commit string, problems []string) string {
	return fmt.Sprintf("These slicer check problems are already on %s at %.8s (base-red), not from this slice: %s. Do not edit tracking files for them and do not count them as yours; ork pauses for the owner on them if they are all that is left.", base, commit, strings.Join(problems, "; "))
}
