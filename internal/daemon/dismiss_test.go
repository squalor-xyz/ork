// SPDX-License-Identifier: GPL-3.0-or-later

package daemon

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/squalor-xyz/ork/internal/runrec"
)

func dismissFixture(t *testing.T, state string, unmerged bool) (*Daemon, string, string, string) {
	t.Helper()
	git, err := exec.LookPath("git")
	if err != nil {
		t.Fatal(err)
	}
	d, store, p := runDaemon(t, nil)
	if err := os.MkdirAll(p.Path, 0755); err != nil {
		t.Fatal(err)
	}
	run := func(dir string, args ...string) string {
		t.Helper()
		cmd := exec.Command(git, append([]string{"-C", dir}, args...)...)
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %v: %s", args, err, out)
		}
		return strings.TrimSpace(string(out))
	}
	run(p.Path, "init", "-b", "main")
	run(p.Path, "-c", "user.name=Test", "-c", "user.email=test@example.invalid", "commit", "--allow-empty", "-m", "base")
	worktree := filepath.Join(p.Path, "tree")
	run(p.Path, "worktree", "add", "-b", "slice", worktree)
	if unmerged {
		run(worktree, "-c", "user.name=Test", "-c", "user.email=test@example.invalid", "commit", "--allow-empty", "-m", "change")
	}
	head := run(p.Path, "rev-parse", "slice")
	if _, err := store.Create(runrec.Record{ID: "dismiss", Project: p.Name, Item: "S1", State: state, Worktree: worktree, Branch: "slice"}); err != nil {
		t.Fatal(err)
	}
	setGitBin(d, git)
	return d, p.Path, worktree, head
}

func dismissCall(t *testing.T, d *Daemon, force bool) (string, error) {
	t.Helper()
	args := map[string]any{"run": "dismiss"}
	if force {
		args["force"] = true
	}
	data, _ := json.Marshal(args)
	reply, err := d.handle(context.Background(), "run.dismiss", data)
	if err != nil {
		return "", err
	}
	encoded, err := json.Marshal(reply)
	if err != nil {
		t.Fatal(err)
	}
	return string(encoded), nil
}

func TestDismissFreesWorktreeAndBranch(t *testing.T) {
	d, project, tree, _ := dismissFixture(t, runrec.StateStopped, false)
	reply, err := dismissCall(t, d, false)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(tree); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("worktree remains: %v", err)
	}
	if out, err := exec.Command("git", "-C", project, "branch", "--list", "slice").Output(); err != nil || len(out) != 0 {
		t.Fatalf("branch remains: %s %v", out, err)
	}
	if !strings.Contains(reply, "dismissed_at") {
		t.Fatalf("missing dismissal: %s", reply)
	}
}

func TestDismissKeepsUnmergedBranch(t *testing.T) {
	d, project, tree, head := dismissFixture(t, runrec.StateStopped, true)
	reply, err := dismissCall(t, d, false)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(tree); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("worktree remains: %v", err)
	}
	if out, err := exec.Command("git", "-C", project, "branch", "--list", "slice").Output(); err != nil || len(out) == 0 {
		t.Fatalf("branch missing: %s %v", out, err)
	}
	if !strings.Contains(reply, "slice") || !strings.Contains(reply, "ork dismiss dismiss --force") {
		t.Fatalf("missing force advice: %s", reply)
	}
	reply, err = dismissCall(t, d, true)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(reply, head) {
		t.Fatalf("missing head SHA: %s", reply)
	}
	if out, err := exec.Command("git", "-C", project, "branch", "--list", "slice").Output(); err != nil || len(out) != 0 {
		t.Fatalf("branch remains: %s %v", out, err)
	}
}

func TestDismissKeepsDirtyWorktree(t *testing.T) {
	d, project, tree, _ := dismissFixture(t, runrec.StateStopped, false)
	if err := exec.Command("git", "-C", project, "config", "status.showUntrackedFiles", "no").Run(); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(tree, "new.txt"), []byte("draft\n"), 0644); err != nil {
		t.Fatal(err)
	}
	reply, err := dismissCall(t, d, false)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(tree, "new.txt")); err != nil {
		t.Fatalf("uncommitted file removed: %v", err)
	}
	if _, err := os.Stat(tree); err != nil {
		t.Fatalf("dirty worktree removed: %v", err)
	}
	if out, err := exec.Command("git", "-C", project, "branch", "--list", "slice").Output(); err != nil || len(out) == 0 {
		t.Fatalf("branch removed: %s %v", out, err)
	}
	for _, want := range []string{"worktree " + tree + " has uncommitted changes (1 paths)", "ork dismiss dismiss --force", "dismissed_at"} {
		if !strings.Contains(reply, want) {
			t.Fatalf("reply lacks %q: %s", want, reply)
		}
	}
	if _, err := dismissCall(t, d, true); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(tree); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("worktree remains after --force: %v", err)
	}
	if out, err := exec.Command("git", "-C", project, "branch", "--list", "slice").Output(); err != nil || len(out) != 0 {
		t.Fatalf("branch remains after --force: %s %v", out, err)
	}
}

func TestDismissKeepsDirtyWorktreeWithoutBranch(t *testing.T) {
	d, _, tree, _ := dismissFixture(t, runrec.StateStopped, false)
	if _, err := d.runs.deps.Store.Create(runrec.Record{ID: "nobranch", Project: "p", Item: "S1", State: runrec.StateStopped, Worktree: tree}); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(tree, "new.txt"), []byte("draft\n"), 0644); err != nil {
		t.Fatal(err)
	}
	data, _ := json.Marshal(map[string]any{"run": "nobranch"})
	reply, err := d.handle(context.Background(), "run.dismiss", data)
	if err != nil {
		t.Fatal(err)
	}
	encoded, err := json.Marshal(reply)
	if err != nil {
		t.Fatal(err)
	}
	if want := "kept it; ork dismiss nobranch --force removes them"; !strings.Contains(string(encoded), want) {
		t.Fatalf("reply lacks %q: %s", want, encoded)
	}
	if _, err := os.Stat(tree); err != nil {
		t.Fatalf("dirty worktree removed: %v", err)
	}
}

func TestDismissKeepsWorktreeWhenStatusFails(t *testing.T) {
	d, project, tree, _ := dismissFixture(t, runrec.StateStopped, false)
	if err := os.WriteFile(filepath.Join(project, ".git", "worktrees", "tree", "index"), []byte("not an index"), 0644); err != nil {
		t.Fatal(err)
	}
	if _, err := dismissCall(t, d, false); err == nil {
		t.Fatal("dismiss with a failing git status succeeded")
	}
	if _, err := os.Stat(tree); err != nil {
		t.Fatalf("worktree removed after a failing git status: %v", err)
	}
}

func TestDismissKeepsWorktreeOwnedByAnotherRun(t *testing.T) {
	d, project, tree, _ := dismissFixture(t, runrec.StateStopped, false)
	if _, err := d.runs.deps.Store.Create(runrec.Record{ID: "newer", Project: "p", Item: "S1", Worktree: tree, Branch: "slice", State: runrec.StatePaused}); err != nil {
		t.Fatal(err)
	}
	reply, err := dismissCall(t, d, false)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(tree); err != nil {
		t.Fatalf("shared worktree removed: %v", err)
	}
	if out, err := exec.Command("git", "-C", project, "branch", "--list", "slice").Output(); err != nil || len(out) == 0 {
		t.Fatalf("shared branch removed: %s %v", out, err)
	}
	if !strings.Contains(reply, "newer") {
		t.Fatalf("reply does not name owner: %s", reply)
	}
}

// TestDismissThenStart admits a new run after dismissal.
// ork:passes-on-base
func TestDismissThenStart(t *testing.T) {
	rig := stoppedDaemon(t, retryRunner, false, stoppedDiff, nil)
	request(t, rig.d, "run.dismiss", `{"run":"r1"}`)
	b := request(t, rig.d, "run.start", `{"project":"p","item":"S1"}`)
	var reply RunReply
	if err := json.Unmarshal(b, &reply); err != nil {
		t.Fatal(err)
	}
	if reply.ID == "" || reply.ID == "r1" {
		t.Fatalf("run.start returned %q, want a new run", reply.ID)
	}
	waitIdle(t, rig.d, reply.ID)
}

// TestDismissRefusesNonStopped guards the existing refusal and cleanup boundary.
// ork:passes-on-base
func TestDismissRefusesNonStopped(t *testing.T) {
	d, project, tree, _ := dismissFixture(t, runrec.StatePaused, false)
	if _, err := dismissCall(t, d, false); !errors.Is(err, runrec.ErrNotStopped) {
		t.Fatalf("dismiss paused: %v", err)
	}
	if _, err := os.Stat(tree); err != nil {
		t.Fatalf("worktree removed: %v", err)
	}
	if out, err := exec.Command("git", "-C", project, "branch", "--list", "slice").Output(); err != nil || len(out) == 0 {
		t.Fatalf("branch missing: %s %v", out, err)
	}
}

func TestDismissCleanupBlocksConcurrentAdmission(t *testing.T) {
	d, _, tree, _ := dismissFixture(t, runrec.StateStopped, false)
	d.runs.mu.Lock()
	d.runs.cleaning["dismiss"] = true
	d.runs.mu.Unlock()
	_, _, _, err := d.admitRun(context.Background(), &RunPlan{Worktree: tree}, RunParams{}, nil)
	if err == nil || !strings.Contains(err.Error(), "cleanup is in progress") {
		t.Fatalf("admission during cleanup: %v", err)
	}
}
