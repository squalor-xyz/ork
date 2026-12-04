// SPDX-License-Identifier: GPL-3.0-or-later

package engine

import (
	"context"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/squalor-xyz/ork/internal/registry"
	"github.com/squalor-xyz/ork/internal/runrec"
)

func setupReusedWorktree(t *testing.T, env *landEnv) runrec.Record {
	t.Helper()
	if err := env.run.Update(func(r *runrec.Record) {
		r.State, r.Card, r.Round = runrec.StateSetup, nil, 0
	}); err != nil {
		t.Fatal(err)
	}
	if err := env.e.setup(context.Background()); err != nil {
		t.Fatal(err)
	}
	return env.run.Snapshot()
}

func TestSetupFastForwardsAReusedWorktreeBehindMain(t *testing.T) {
	env := newLandEnv(t, func(p *registry.Project) { p.NoVerifyCheck = true })
	tip := env.moveBase("spec.txt", "the spec\n")
	rec := setupReusedWorktree(t, env)
	if rec.State != runrec.StateImplement || rec.Pending != nil {
		t.Errorf("state = %s, pending = %+v; want implement without pending", rec.State, rec.Pending)
	}
	if got := env.head(); got != tip {
		t.Errorf("head = %s, want main tip %s", got, tip)
	}
	content, err := os.ReadFile(filepath.Join(env.W, "feature.txt"))
	if err != nil || string(content) != "the slice\n" {
		t.Errorf("feature.txt = %q, %v; want preserved slice work", content, err)
	}
	if got := gitRun(t, env.W, "status", "--porcelain"); got != "?? feature.txt" {
		t.Errorf("status = %q, want only untracked feature.txt", got)
	}
	writes := mergeWrites(rec)
	if len(writes) != 1 {
		t.Errorf("merge writes = %+v, want exactly one", writes)
	} else if !reflect.DeepEqual(writes[0].Argv, []string{"merge", "--ff-only", "main"}) {
		t.Errorf("merge argv = %q, want merge --ff-only main", writes[0].Argv)
	}
}

func TestSetupPausesWhenAReusedWorktreeCannotFastForward(t *testing.T) {
	env := newLandEnv(t, func(p *registry.Project) { p.NoVerifyCheck = true })
	writeFile(t, filepath.Join(env.W, "own.txt"), "own\n")
	gitRun(t, env.W, "add", "own.txt")
	gitRun(t, env.W, "commit", "-q", "-m", "own commit")
	env.moveBase("base.txt", "from main\n")
	tip := env.head()
	rec := setupReusedWorktree(t, env)
	if rec.State != runrec.StatePaused {
		t.Errorf("state = %s, want paused", rec.State)
	}
	if rec.Pending == nil {
		t.Error("pending = nil, want setup error")
	} else {
		if rec.Pending.Kind != runrec.PendingError || rec.Pending.State != runrec.StateSetup {
			t.Errorf("pending = %+v, want error at setup", rec.Pending)
		}
		for _, text := range []string{"reused", ".worktrees/S04", "branch S04", "git merge --ff-only main", "Not possible to fast-forward", "ork retry"} {
			if !strings.Contains(rec.Pending.Reason, text) {
				t.Errorf("reason = %q, want %q", rec.Pending.Reason, text)
			}
		}
	}
	if got := env.head(); got != tip {
		t.Errorf("head = %s, want unchanged %s", got, tip)
	}
}

// TestSetupLeavesAReusedWorktreeThatHasMain preserves setup without a merge.
// ork:passes-on-base
func TestSetupLeavesAReusedWorktreeThatHasMain(t *testing.T) {
	env := newLandEnv(t, func(p *registry.Project) { p.NoVerifyCheck = true })
	tip := env.head()
	rec := setupReusedWorktree(t, env)
	if rec.State != runrec.StateImplement {
		t.Errorf("state = %s, want implement", rec.State)
	}
	if got := env.head(); got != tip {
		t.Errorf("head = %s, want unchanged %s", got, tip)
	}
	if writes := mergeWrites(rec); len(writes) != 0 {
		t.Errorf("merge writes = %+v, want none", writes)
	}
}
