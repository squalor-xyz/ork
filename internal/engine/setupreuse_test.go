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
		r.State, r.Card, r.Round, r.Pending = runrec.StateSetup, nil, 0, nil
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

func TestSetupKeepsAChainGoingWhenMainMoved(t *testing.T) {
	for _, tc := range []struct {
		name  string
		index int
	}{
		{"later sliver", 2},
		{"first sliver", 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			env := newLandEnv(t, func(p *registry.Project) { p.NoVerifyCheck = true })
			writeFile(t, filepath.Join(env.W, "own.txt"), "own\n")
			gitRun(t, env.W, "add", "own.txt")
			gitRun(t, env.W, "commit", "-q", "-m", "own commit")
			env.moveBase("base.txt", "from main\n")
			tip := env.head()
			if err := env.run.Update(func(r *runrec.Record) {
				r.Chain, r.SliverIndex, r.SliverCount = "S2171", tc.index, 3
			}); err != nil {
				t.Fatal(err)
			}
			rec := setupReusedWorktree(t, env)
			if tc.index > 1 {
				if rec.State != runrec.StateImplement || rec.Pending != nil {
					t.Errorf("state = %s, pending = %+v; want implement without pending", rec.State, rec.Pending)
				}
				if got := env.head(); got != tip {
					t.Errorf("head = %s, want unchanged %s", got, tip)
				}
				if writes := mergeWrites(rec); len(writes) != 0 {
					t.Errorf("merge writes = %+v, want none", writes)
				}
			} else {
				if rec.State != runrec.StatePaused {
					t.Errorf("state = %s, want paused", rec.State)
				}
				if rec.Pending == nil || rec.Pending.Kind != runrec.PendingError || rec.Pending.State != runrec.StateSetup {
					t.Errorf("pending = %+v, want error at setup", rec.Pending)
				}
				if got := env.head(); got != tip {
					t.Errorf("head = %s, want unchanged %s", got, tip)
				}
			}
		})
	}
}

// TestSetupNamesUncommittedChangesThatBlockTheFastForward checks that a
// refusal caused by uncommitted edits names the files and the fix (S1239),
// and that the fix is a stash or a restore, never a commit (S1361).
func TestSetupNamesUncommittedChangesThatBlockTheFastForward(t *testing.T) {
	env := newLandEnv(t, func(p *registry.Project) { p.NoVerifyCheck = true })
	writeFile(t, filepath.Join(env.W, "shared.txt"), "edited in the worktree\n")
	tip := env.head()
	env.moveBase("shared.txt", "two\n")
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
		for _, text := range []string{"uncommitted changes", "shared.txt", "stash push -- shared.txt", "restore -- shared.txt", "ork retry"} {
			if !strings.Contains(rec.Pending.Reason, text) {
				t.Errorf("reason = %q, want %q", rec.Pending.Reason, text)
			}
		}
		for _, text := range []string{"by hand", "commit them", "git -C " + ShellWord(env.W) + " commit"} {
			if strings.Contains(rec.Pending.Reason, text) {
				t.Errorf("reason = %q, want no %q", rec.Pending.Reason, text)
			}
		}
	}
	content, err := os.ReadFile(filepath.Join(env.W, "shared.txt"))
	if err != nil || string(content) != "edited in the worktree\n" {
		t.Errorf("shared.txt = %q, %v; want the uncommitted edit kept", content, err)
	}
	if got := env.head(); got != tip {
		t.Errorf("head = %s, want unchanged %s", got, tip)
	}
}

// TestSetupStashAdviceLetsTheRetryFastForward checks that following the
// pause's stash advice lets the next setup fast-forward to the base tip and
// keeps the changes in the stash (S1361).
// ork:passes-on-base
func TestSetupStashAdviceLetsTheRetryFastForward(t *testing.T) {
	env := newLandEnv(t, func(p *registry.Project) { p.NoVerifyCheck = true })
	writeFile(t, filepath.Join(env.W, "shared.txt"), "edited in the worktree\n")
	tip := env.moveBase("shared.txt", "two\n")
	if rec := setupReusedWorktree(t, env); rec.State != runrec.StatePaused || rec.Pending == nil {
		t.Fatalf("state = %s, pending = %+v; want paused with a setup error", rec.State, rec.Pending)
	}
	gitRun(t, env.W, "stash", "push", "--", "shared.txt")
	rec := setupReusedWorktree(t, env)
	if rec.State != runrec.StateImplement || rec.Pending != nil {
		t.Errorf("state = %s, pending = %+v; want implement without pending", rec.State, rec.Pending)
	}
	if got := env.head(); got != tip {
		t.Errorf("head = %s, want base tip %s", got, tip)
	}
	if got := gitRun(t, env.W, "stash", "list"); len(strings.Split(got, "\n")) != 1 || got == "" {
		t.Errorf("stash list = %q, want one entry", got)
	}
}

// TestSetupKeepsTodaysReasonWhenADivergedBranchHasLocalEdits checks that an
// uncommitted edit to a file only the branch changed is not named as the
// cause when the branch has diverged from the base (S1239).
func TestSetupKeepsTodaysReasonWhenADivergedBranchHasLocalEdits(t *testing.T) {
	env := newLandEnv(t, func(p *registry.Project) { p.NoVerifyCheck = true })
	writeFile(t, filepath.Join(env.W, "own.txt"), "own\n")
	gitRun(t, env.W, "add", "own.txt")
	gitRun(t, env.W, "commit", "-q", "-m", "own commit")
	writeFile(t, filepath.Join(env.W, "own.txt"), "own, edited\n")
	env.moveBase("base.txt", "from main\n")
	rec := setupReusedWorktree(t, env)
	if rec.State != runrec.StatePaused || rec.Pending == nil {
		t.Fatalf("state = %s, pending = %+v; want paused with a setup error", rec.State, rec.Pending)
	}
	for _, text := range []string{"Not possible to fast-forward", "by hand", "ork retry"} {
		if !strings.Contains(rec.Pending.Reason, text) {
			t.Errorf("reason = %q, want %q", rec.Pending.Reason, text)
		}
	}
	if strings.Contains(rec.Pending.Reason, "uncommitted changes") {
		t.Errorf("reason = %q, want no %q", rec.Pending.Reason, "uncommitted changes")
	}
}

// TestBlockingLocalChangesKeepsOnlyPathsTheBaseChanges checks that a local
// change the base does not touch is left out, and a read error gives nil.
func TestBlockingLocalChangesKeepsOnlyPathsTheBaseChanges(t *testing.T) {
	env := newLandEnv(t, func(p *registry.Project) { p.NoVerifyCheck = true })
	writeFile(t, filepath.Join(env.W, "shared.txt"), "edited in the worktree\n")
	gitRun(t, env.W, "add", "feature.txt")
	env.moveBase("shared.txt", "two\n")
	ctx := context.Background()
	if got := env.e.blockingLocalChanges(ctx, env.W, "main"); !reflect.DeepEqual(got, []string{"shared.txt"}) {
		t.Errorf("blocking = %q, want [shared.txt]", got)
	}
	if got := env.e.blockingLocalChanges(ctx, env.W, "no-such-branch"); got != nil {
		t.Errorf("blocking with a bad base = %q, want nil", got)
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
