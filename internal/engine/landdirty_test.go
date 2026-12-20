// SPDX-License-Identifier: GPL-3.0-or-later

package engine

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/squalor-xyz/ork/internal/clitest"
	"github.com/squalor-xyz/ork/internal/registry"
	"github.com/squalor-xyz/ork/internal/runrec"
	"github.com/squalor-xyz/ork/internal/slicercli"
)

func launchLockEngine(t *testing.T, h *harness) *Engine {
	t.Helper()
	writeFile(t, filepath.Join(h.P, ".slicer/slices/S04.json"), "edited\n")
	e, err := New(context.Background(), h.deps, h.cfg)
	if err != nil {
		t.Fatal(err)
	}
	e.proj = h.proj
	return e
}

func TestLaunchTrackingWaitsForTheMainLock(t *testing.T) {
	h := launchTrackingHarness(t, false)
	e := launchLockEngine(t, h)
	before := gitRun(t, h.P, "rev-parse", "HEAD")
	release, err := lockMainFile(context.Background(), filepath.Join(h.P, ".git", "ork-main.lock"))
	if err != nil {
		t.Fatal(err)
	}
	defer release()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	done := make(chan error, 1)
	go func() { done <- e.setup(ctx) }()
	select {
	case err := <-done:
		t.Fatalf("setup returned while locked: %v", err)
	case <-time.After(200 * time.Millisecond):
	}
	if got := gitRun(t, h.P, "rev-parse", "HEAD"); got != before {
		t.Errorf("main moved while locked: %s", got)
	}
	if _, err := os.Stat(e.Snapshot().Worktree); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("worktree exists while locked: %v", err)
	}
	release()
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	requireState(t, e, runrec.StateImplement)
	if got := gitRun(t, h.P, "log", "-1", "--format=%s"); got != "Tracking edits on main before starting S04" {
		t.Errorf("tracking commit: %q", got)
	}
}

func TestLaunchTrackingWaitGivesUpOnCancel(t *testing.T) {
	h := launchTrackingHarness(t, false)
	e := launchLockEngine(t, h)
	release, err := lockMainFile(context.Background(), filepath.Join(h.P, ".git", "ork-main.lock"))
	if err != nil {
		t.Fatal(err)
	}
	defer release()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan error, 1)
	go func() { done <- e.setup(ctx) }()
	time.Sleep(200 * time.Millisecond)
	cancel()
	if err := <-done; !errors.Is(err, context.Canceled) {
		t.Fatalf("setup: %v, want context.Canceled", err)
	}
	rec := requireState(t, e, runrec.StateSetup)
	if rec.Pending != nil {
		t.Errorf("setup paused: %+v", rec.Pending)
	}
}

func launchMovingGit(t *testing.T, h *harness, always bool) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "gitw")
	again := "[ ! -e \"$0.once\" ]"
	if always {
		again = "true"
	}
	writeFile(t, path, "#!/bin/sh\nif [ \"$3\" = commit ] && "+again+"; then\n touch \"$0.once\"\n git -C \"$2\" commit --allow-empty --only -qm outside || exit 2\n printf 'commit moved\\nsecond line\\n' >&2\n exit 1\nfi\nexec git \"$@\"\n")
	if err := os.Chmod(path, 0o755); err != nil {
		t.Fatal(err)
	}
	h.deps.GitBin = path
}

func TestLaunchTrackingRetriesOnceWhenMainMovedMeanwhile(t *testing.T) {
	h := launchTrackingHarness(t, false)
	launchMovingGit(t, h, false)
	e := launchLockEngine(t, h)
	if err := e.setup(context.Background()); err != nil {
		t.Fatal(err)
	}
	requireState(t, e, runrec.StateImplement)
	if got := gitRun(t, h.P, "log", "-2", "--format=%s"); got != "Tracking edits on main before starting S04\noutside" {
		t.Errorf("main commits: %q", got)
	}
	if got := gitRun(t, h.P, "show", "HEAD:.slicer/slices/S04.json"); got != "edited" {
		t.Errorf("tracking output: %q", got)
	}
}

func TestLaunchTrackingPausesWhenTheRetryFailsToo(t *testing.T) {
	h := launchTrackingHarness(t, false)
	launchMovingGit(t, h, true)
	e := launchLockEngine(t, h)
	if err := e.setup(context.Background()); err != nil {
		t.Fatal(err)
	}
	rec := requireState(t, e, runrec.StatePaused)
	if rec.Pending == nil || rec.Pending.State != runrec.StateSetup || !strings.HasPrefix(rec.Reason, "git commit:") || strings.Contains(rec.Reason, "\n") {
		t.Errorf("setup pause: %+v", rec)
	}
	if got := gitRun(t, h.P, "log", "--format=%s", "--grep=^outside$"); got != "outside\noutside" {
		t.Errorf("outside commits: %q, want two", got)
	}
	if _, err := os.Stat(rec.Worktree); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("worktree exists after failure: %v", err)
	}
}

func TestLaunchTrackingListedSlices(t *testing.T) {
	for _, tracked := range []string{"", ".slicer/slices/S901.json", ".slicer/render/slices/S901.md"} {
		t.Run("tracked="+tracked, func(t *testing.T) {
			h := launchTrackingHarness(t, false)
			if tracked != "" {
				writeFile(t, filepath.Join(h.P, tracked), "old\n")
				gitRun(t, h.P, "add", "--", tracked)
				gitRun(t, h.P, "commit", "-qm", "tracked slice")
			}
			paths := []string{".slicer/index.json", ".slicer/render/slices/S900.md", ".slicer/render/slices/S901.md", ".slicer/slices/S900.json", ".slicer/slices/S901.json"}
			var wantCommit, wantDirty []string
			for _, p := range paths {
				writeFile(t, filepath.Join(h.P, p), "new\n")
				if p == tracked {
					wantDirty = append(wantDirty, " M "+p)
				} else {
					wantCommit = append(wantCommit, p)
				}
			}
			// Unlisted S902 and has_slice:false S903 must stay with the owner,
			// along with staged config, matrix and ordinary project files.
			for _, p := range []string{".slicer/config.json", ".slicer/relay-roles.json", ".slicer/slices/S902.json", "notes.txt"} {
				writeFile(t, filepath.Join(h.P, p), "owner\n")
				gitRun(t, h.P, "add", "--", p)
				wantDirty = append(wantDirty, "A  "+p)
			}
			writeFile(t, filepath.Join(h.P, ".slicer/slices/S903.json"), "owner\n")
			wantDirty = append(wantDirty, "?? .slicer/slices/S903.json")
			fake := clitest.InstallParallel(t, clitest.Route{Tool: "slicer", Args: []string{"list", "--json", "--lean", "--root", h.P}, Stdout: `[{"id":"S900","has_slice":true},{"id":"S901","has_slice":true},{"id":"S903","has_slice":false}]`})
			e := &Engine{proj: h.proj, d: h.deps}
			e.d.Slicer = slicercli.Client{Bin: fake.Bin("slicer")}
			reason := e.commitLaunchTracking(context.Background(), "S900")
			committed := gitRun(t, h.P, "diff-tree", "--no-commit-id", "--name-only", "-r", "HEAD")
			dirty := strings.Split(gitRun(t, h.P, "status", "--porcelain"), "\n")
			// gitRun trims the first status column's leading space.
			for i := range dirty {
				dirty[i] = strings.TrimSpace(dirty[i])
			}
			for i := range wantDirty {
				wantDirty[i] = strings.TrimSpace(wantDirty[i])
			}
			sort.Strings(dirty)
			sort.Strings(wantDirty)
			if reason != "" || committed != strings.Join(wantCommit, "\n") || strings.Join(dirty, "\n") != strings.Join(wantDirty, "\n") {
				t.Errorf("launch reason %q; committed paths %q, want %q; owner status %q, want %q", reason, committed, wantCommit, dirty, wantDirty)
			}
		})
	}
}

// S543: a retire (or done) move on main changes the index, so the start commit
// carries the slice-file move and the render of each moved item with it, and
// leaves other dirty tracking files with the owner.
func TestLaunchTrackingCommitsRetireMoves(t *testing.T) {
	h := launchTrackingHarness(t, false)
	moved := map[string]string{"S502": "retired", "S532": "retired", "S600": "done"}
	for id := range moved {
		writeFile(t, filepath.Join(h.P, ".slicer/slices/"+id+".json"), "{}\n")
		writeFile(t, filepath.Join(h.P, ".slicer/render/slices/"+id+".md"), "# "+id+"\n")
	}
	writeFile(t, filepath.Join(h.P, ".slicer/slices/S700.json"), "{}\n")
	writeFile(t, filepath.Join(h.P, ".slicer/render/slices/S700.md"), "# S700\n")
	writeFile(t, filepath.Join(h.P, ".slicer/index.json"), "[]\n")
	gitRun(t, h.P, "add", "-A")
	gitRun(t, h.P, "commit", "-qm", "slices")
	// The retire: move the file, update the index and the render. S700 is an
	// unrelated edit the owner has not committed.
	var wantCommit []string
	for id, folder := range moved {
		if err := os.MkdirAll(filepath.Join(h.P, ".slicer/slices/"+folder), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.Rename(filepath.Join(h.P, ".slicer/slices/"+id+".json"), filepath.Join(h.P, ".slicer/slices/"+folder+"/"+id+".json")); err != nil {
			t.Fatal(err)
		}
		writeFile(t, filepath.Join(h.P, ".slicer/render/slices/"+id+".md"), "# "+id+" "+folder+"\n")
		wantCommit = append(wantCommit, ".slicer/render/slices/"+id+".md", ".slicer/slices/"+id+".json", ".slicer/slices/"+folder+"/"+id+".json")
	}
	wantCommit = append(wantCommit, ".slicer/index.json")
	sort.Strings(wantCommit)
	writeFile(t, filepath.Join(h.P, ".slicer/index.json"), `[{"id":"S502","status":"retired"}]`+"\n")
	writeFile(t, filepath.Join(h.P, ".slicer/slices/S700.json"), "owner\n")
	writeFile(t, filepath.Join(h.P, ".slicer/render/slices/S700.md"), "owner\n")
	fake := clitest.InstallParallel(t, clitest.Route{Tool: "slicer", Args: []string{"list", "--json", "--lean", "--root", h.P}, Stdout: `[]`})
	e := &Engine{proj: h.proj, d: h.deps}
	e.d.Slicer = slicercli.Client{Bin: fake.Bin("slicer")}
	if reason := e.commitLaunchTracking(context.Background(), "S900"); reason != "" {
		t.Fatalf("launch reason %q", reason)
	}
	committed := strings.Split(gitRun(t, h.P, "diff-tree", "--no-commit-id", "--name-only", "-r", "HEAD"), "\n")
	sort.Strings(committed)
	if strings.Join(committed, "\n") != strings.Join(wantCommit, "\n") {
		t.Errorf("committed paths %q, want %q", committed, wantCommit)
	}
	dirty := gitRun(t, h.P, "status", "--porcelain", "--untracked-files=all")
	if want := "M .slicer/render/slices/S700.md\n M .slicer/slices/S700.json"; strings.TrimSpace(dirty) != strings.TrimSpace(want) {
		t.Errorf("owner status %q, want %q", dirty, want)
	}
}

// An in-place edit of a done item (a note, say) is not a move: the active file
// is not dirty, so the start commit takes the index alone and leaves the done
// file and the render with the owner.
func TestLaunchTrackingLeavesInPlaceDoneEdit(t *testing.T) {
	h := launchTrackingHarness(t, false)
	writeFile(t, filepath.Join(h.P, ".slicer/slices/done/S100.json"), "{}\n")
	writeFile(t, filepath.Join(h.P, ".slicer/render/slices/S100.md"), "# S100\n")
	writeFile(t, filepath.Join(h.P, ".slicer/index.json"), "[]\n")
	gitRun(t, h.P, "add", "-A")
	gitRun(t, h.P, "commit", "-qm", "slices")
	writeFile(t, filepath.Join(h.P, ".slicer/slices/done/S100.json"), "{\"note\":1}\n")
	writeFile(t, filepath.Join(h.P, ".slicer/render/slices/S100.md"), "# S100 note\n")
	writeFile(t, filepath.Join(h.P, ".slicer/index.json"), `[{"id":"S100"}]`+"\n")
	fake := clitest.InstallParallel(t, clitest.Route{Tool: "slicer", Args: []string{"list", "--json", "--lean", "--root", h.P}, Stdout: `[]`})
	e := &Engine{proj: h.proj, d: h.deps}
	e.d.Slicer = slicercli.Client{Bin: fake.Bin("slicer")}
	if reason := e.commitLaunchTracking(context.Background(), "S900"); reason != "" {
		t.Fatalf("launch reason %q", reason)
	}
	if got := gitRun(t, h.P, "diff-tree", "--no-commit-id", "--name-only", "-r", "HEAD"); got != ".slicer/index.json" {
		t.Errorf("committed paths %q, want the index alone", got)
	}
	if got, want := gitRun(t, h.P, "status", "--porcelain"), "M .slicer/render/slices/S100.md\n M .slicer/slices/done/S100.json"; got != want {
		t.Errorf("owner status %q, want %q", got, want)
	}
}

// Without an index change the start commit has nothing to keep consistent, so a
// move stays with the owner.
func TestLaunchTrackingLeavesMovesWithoutIndex(t *testing.T) {
	h := launchTrackingHarness(t, false)
	writeFile(t, filepath.Join(h.P, ".slicer/slices/S502.json"), "{}\n")
	gitRun(t, h.P, "add", "-A")
	gitRun(t, h.P, "commit", "-qm", "slice")
	if err := os.MkdirAll(filepath.Join(h.P, ".slicer/slices/retired"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(filepath.Join(h.P, ".slicer/slices/S502.json"), filepath.Join(h.P, ".slicer/slices/retired/S502.json")); err != nil {
		t.Fatal(err)
	}
	e := &Engine{proj: h.proj, d: h.deps}
	if reason := e.commitLaunchTracking(context.Background(), "S900"); reason != "" {
		t.Fatalf("launch reason %q", reason)
	}
	if got := gitRun(t, h.P, "log", "-1", "--format=%s"); got != "slice" {
		t.Errorf("a commit was made: %q", got)
	}
}

// landingTrackingIndex gives both branches index edits, with newly listed
// slice files present only as untracked files in the main checkout.
func landingTrackingIndex(t *testing.T) *landEnv {
	t.Helper()
	env := newLandEnv(t)
	writeFile(t, filepath.Join(env.P, ".slicer/index.json"), "[]\n")
	gitRun(t, env.P, "add", ".slicer/index.json")
	gitRun(t, env.P, "commit", "-qm", "index base")
	gitRun(t, env.W, "merge", "--ff-only", "main")
	writeFile(t, filepath.Join(env.W, ".slicer/index.json"), `[{"id":"S454"}]`+"\n")
	gitRun(t, env.W, "add", ".slicer/index.json")
	gitRun(t, env.W, "commit", "-qm", "slice index")
	writeFile(t, filepath.Join(env.P, ".slicer/index.json"), `[{"id":"S900","has_slice":true}]`+"\n")
	writeFile(t, filepath.Join(env.P, ".slicer/slices/S900.json"), "{}\n")
	writeFile(t, filepath.Join(env.P, ".slicer/render/slices/S900.md"), "# S900\n")
	fake := clitest.InstallParallel(t, clitest.Route{Tool: "slicer", Args: []string{"list", "--json", "--lean", "--root", env.P}, Stdout: `[{"id":"S900","has_slice":true}]`})
	env.e.d.Slicer = slicercli.Client{Bin: fake.Bin("slicer")}
	return env
}

func TestLandingTrackingCommitTakesListedUntrackedSlices(t *testing.T) {
	env := landingTrackingIndex(t)
	committed, reason := env.e.checkMain(context.Background(), env.P, "main", item, item, true)
	got := gitRun(t, env.P, "diff-tree", "--no-commit-id", "--name-only", "-r", "HEAD")
	want := ".slicer/index.json\n.slicer/render/slices/S900.md\n.slicer/slices/S900.json"
	if !committed || reason != "" || got != want {
		t.Errorf("landing committed %v, reason %q; committed paths %q, want %q", committed, reason, got, want)
	}
}

func TestLandingTrackingCommitLeavesUnlistedUntrackedFiles(t *testing.T) {
	env := landingTrackingIndex(t)
	writeFile(t, filepath.Join(env.P, ".slicer/slices/S901.json"), "owner\n")
	writeFile(t, filepath.Join(env.P, "notes.txt"), "owner\n")
	committed, reason := env.e.checkMain(context.Background(), env.P, "main", item, item, true)
	got := gitRun(t, env.P, "status", "--porcelain", "--untracked-files=all")
	want := "?? .slicer/slices/S901.json\n?? notes.txt"
	if !committed || reason != "" || got != want {
		t.Errorf("landing committed %v, reason %q; owner status %q, want %q", committed, reason, got, want)
	}
}

func TestLandingTrackingCommitTakesRetireMoves(t *testing.T) {
	env := landingTrackingIndex(t)
	writeFile(t, filepath.Join(env.P, ".slicer/slices/S899.json"), "{}\n")
	writeFile(t, filepath.Join(env.P, ".slicer/render/slices/S899.md"), "# S899\n")
	gitRun(t, env.P, "add", "--", ".slicer/slices/S899.json", ".slicer/render/slices/S899.md")
	gitRun(t, env.P, "commit", "-qm", "S899", "--", ".slicer/slices/S899.json", ".slicer/render/slices/S899.md")
	if err := os.MkdirAll(filepath.Join(env.P, ".slicer/slices/retired"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(filepath.Join(env.P, ".slicer/slices/S899.json"), filepath.Join(env.P, ".slicer/slices/retired/S899.json")); err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(env.P, ".slicer/render/slices/S899.md"), "# S899 retired\n")
	committed, reason := env.e.checkMain(context.Background(), env.P, "main", item, item, true)
	if !committed || reason != "" {
		t.Errorf("landing committed %v, reason %q", committed, reason)
	}
	want := ".slicer/index.json\n.slicer/render/slices/S899.md\n.slicer/render/slices/S900.md\n.slicer/slices/S899.json\n.slicer/slices/S900.json\n.slicer/slices/retired/S899.json"
	if got := gitRun(t, env.P, "diff-tree", "--no-commit-id", "--name-only", "-r", "HEAD"); got != want {
		t.Errorf("committed paths %q, want %q", got, want)
	}
	if got := gitRun(t, env.P, "status", "--porcelain", "--untracked-files=all"); got != "" {
		t.Errorf("remaining status %q, want clean", got)
	}
}

func TestLandingTrackingCommitLeavesInPlaceDoneEdit(t *testing.T) {
	env := landingTrackingIndex(t)
	writeFile(t, filepath.Join(env.P, ".slicer/slices/done/S100.json"), "{}\n")
	writeFile(t, filepath.Join(env.P, ".slicer/render/slices/S100.md"), "# S100\n")
	gitRun(t, env.P, "add", "--", ".slicer/slices/done/S100.json", ".slicer/render/slices/S100.md")
	gitRun(t, env.P, "commit", "-qm", "S100", "--", ".slicer/slices/done/S100.json", ".slicer/render/slices/S100.md")
	writeFile(t, filepath.Join(env.P, ".slicer/slices/done/S100.json"), "{\"note\":1}\n")
	writeFile(t, filepath.Join(env.P, ".slicer/render/slices/S100.md"), "# S100 note\n")
	committed, reason := env.e.checkMain(context.Background(), env.P, "main", item, item, true)
	if !committed || reason != "" {
		t.Errorf("landing committed %v, reason %q", committed, reason)
	}
	want := ".slicer/index.json\n.slicer/render/slices/S900.md\n.slicer/slices/S900.json"
	if got := gitRun(t, env.P, "diff-tree", "--no-commit-id", "--name-only", "-r", "HEAD"); got != want {
		t.Errorf("committed paths %q, want %q", got, want)
	}
	if got, want := gitRun(t, env.P, "status", "--porcelain"), "M .slicer/render/slices/S100.md\n M .slicer/slices/done/S100.json"; got != want {
		t.Errorf("owner status %q, want %q", got, want)
	}
}

// S1640: main's checkout moved the item's own slice JSON to done/ by hand (the
// old path deleted, the done/ copy untracked) while the branch edited the old
// path. The tracking commit takes the deletion and the done/ copy together, so
// the merge sees the move and the owner's checkout is left clean.
func TestLandingTrackingCommitTakesTheItemsDoneCopy(t *testing.T) {
	env := newLandEnv(t)
	env.moveBase(movedOldPath, sliceDoc('a', "old"))
	gitRun(t, env.W, "merge", "--no-edit", "main")
	writeFile(t, filepath.Join(env.W, movedOldPath), sliceDoc('a', "branch note"))
	gitRun(t, env.W, "add", "--", movedOldPath)
	gitRun(t, env.W, "commit", "-q", "-m", "branch edits the slice JSON")
	if err := os.MkdirAll(filepath.Join(env.P, ".slicer/slices/done"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(filepath.Join(env.P, movedOldPath), filepath.Join(env.P, movedDonePath)); err != nil {
		t.Fatal(err)
	}
	env.approve()
	commits := trackingCommits(t, env)
	if len(commits) != 1 {
		t.Fatalf("%d tracking commits on main, want 1", len(commits))
	}
	want := ".slicer/slices/S04.json\n.slicer/slices/done/S04.json"
	if got := gitRun(t, env.P, "show", "--name-only", "--no-renames", "--format=", commits[0]); got != want {
		t.Errorf("the tracking commit holds %q, want %q", got, want)
	}
	if got := gitRun(t, env.P, "status", "--porcelain"); got != "" {
		t.Errorf("main checkout status %q, want clean", got)
	}
}

// S254: the landing looks at the main checkout before it merges, and again
// before the fast-forward. These tests run real git in temp repos (newLandEnv).

// dirtyStop is the reason a landing pauses with when the main checkout has
// uncommitted changes to files the slice changes.
func dirtyStop(P, names string) string {
	return "landing stopped: uncommitted changes in " + P + " to files the slice changes: " + names + "; commit or stash them"
}

func appendLine(t *testing.T, path, text string) {
	t.Helper()
	b, _ := os.ReadFile(path)
	writeFile(t, path, string(b)+text)
}

// requireLandPause checks the run is paused in the landing with this reason.
func requireLandPause(t *testing.T, env *landEnv, reason string) {
	t.Helper()
	rec := requireState(t, env.e, runrec.StatePaused)
	if rec.Pending == nil || rec.Pending.Kind != runrec.PendingError || rec.Pending.State != runrec.StateLand {
		t.Errorf("pending %+v, want an error pause in the landing", rec.Pending)
	}
	if rec.Reason != reason {
		t.Errorf("reason %q, want %q", rec.Reason, reason)
	}
}

// requireNothingLanded checks no merge ran, no re-check ran and slicer land
// did not run.
func requireNothingLanded(t *testing.T, env *landEnv, mainTip string) {
	t.Helper()
	for _, l := range env.gitCalls() {
		if strings.HasPrefix(l, "W: merge -m ") || strings.HasPrefix(l, "P: merge --ff-only") {
			t.Errorf("git call %q although the landing stopped early", l)
		}
	}
	if len(env.seen) != 0 {
		t.Errorf("%d re-checks ran, want 0", len(env.seen))
	}
	if indexOf(env.log("slicer.log"), "land ") >= 0 {
		t.Errorf("slicer land ran")
	}
	if got := gitRun(t, env.P, "rev-parse", "main"); got != mainTip {
		t.Errorf("main moved: %s, was %s", got, mainTip)
	}
}

func TestLandStopsBeforeTheMergeWhenMainHasChangesTheSliceTouches(t *testing.T) {
	env := newLandEnv(t)
	moved := env.moveBase("base.txt", "from main\n")
	writeFile(t, filepath.Join(env.W, "shared.txt"), "slice\n")
	writeFile(t, filepath.Join(env.P, "shared.txt"), "owner\n")
	env.approve()
	requireLandPause(t, env, dirtyStop(env.P, "shared.txt"))
	requireNothingLanded(t, env, moved)
	if b, _ := os.ReadFile(filepath.Join(env.P, "shared.txt")); string(b) != "owner\n" {
		t.Errorf("the owner's file changed: %q", b)
	}
}

func TestLandDirtyStopNamesAtMostFiveFiles(t *testing.T) {
	env := newLandEnv(t)
	// git lists the tracked change first, then the untracked files: the names
	// are sorted by the landing, not by git.
	for _, n := range []string{"shared", "f", "a", "e", "c", "b", "d"} {
		writeFile(t, filepath.Join(env.W, n+".txt"), "slice\n")
		writeFile(t, filepath.Join(env.P, n+".txt"), "owner\n")
	}
	env.approve()
	requireLandPause(t, env, dirtyStop(env.P, "a.txt, b.txt, c.txt, d.txt, e.txt +2 more"))
}

func TestLandIgnoresUncommittedFilesTheSliceDoesNotTouch(t *testing.T) {
	env := newLandEnv(t)
	writeFile(t, filepath.Join(env.P, "shared.txt"), "owner\n")
	writeFile(t, filepath.Join(env.P, "scratch.txt"), "scratch\n")
	writeFile(t, filepath.Join(env.P, "notes.txt"), "notes\n")
	gitRun(t, env.P, "add", "notes.txt")
	// shared.txt is dirty but the slice does not change it.
	env.approve()
	requireState(t, env.e, runrec.StateCommitted)
	if got := gitRun(t, env.P, "log", "-1", "--format=%s", "main"); got != gitTitle {
		t.Errorf("main tip %q, want the slice's commit", got)
	}
	got := strings.Split(gitRun(t, env.P, "status", "--porcelain"), "\n")
	sort.Strings(got)
	if want := []string{" M shared.txt", "?? scratch.txt", "A  notes.txt"}; strings.Join(got, "|") != strings.Join(want, "|") {
		t.Errorf("status %q, want %q", got, want)
	}
}

func TestLandChecksMainAgainBeforeTheFastForward(t *testing.T) {
	env := newLandEnv(t)
	moved := env.moveBase("base.txt", "from main\n")
	writeFile(t, filepath.Join(env.W, "shared.txt"), "slice\n")
	env.beforeCheck = func() { writeFile(t, filepath.Join(env.P, "shared.txt"), "owner\n") }
	env.approve()
	rec := requireState(t, env.e, runrec.StatePaused)
	if want := dirtyStop(env.P, "shared.txt"); rec.Reason != want {
		t.Errorf("reason %q, want %q", rec.Reason, want)
	}
	if len(env.seen) != 1 {
		t.Errorf("%d re-checks, want 1", len(env.seen))
	}
	if rec.LandRecheck {
		t.Errorf("the re-check marker stays set after a green re-check")
	}
	if got := gitRun(t, env.P, "rev-parse", "main"); got != moved {
		t.Errorf("main moved to %s, was %s", got, moved)
	}
	if i := indexOf(env.gitCalls(), "P: merge --ff-only"); i >= 0 {
		t.Errorf("the fast-forward ran: %q", env.gitCalls())
	}
	gitRun(t, env.P, "checkout", "--", "shared.txt")
	if err := env.e.Retry(context.Background()); err != nil {
		t.Fatal(err)
	}
	requireState(t, env.e, runrec.StateCommitted)
	if len(env.seen) != 1 {
		t.Errorf("%d re-checks after the retry, want no second one", len(env.seen))
	}
}

func TestLandFastForwardFailureIsOneLine(t *testing.T) {
	env := newLandEnv(t)
	writeFile(t, filepath.Join(env.fakes, "ff-fails"), "")
	env.approve()
	rec := requireState(t, env.e, runrec.StatePaused)
	if strings.Contains(rec.Reason, "\n") || !strings.HasPrefix(rec.Reason, "git merge --ff-only "+item+": ") || !strings.Contains(rec.Reason, "fatal: one fatal: two") {
		t.Errorf("reason %q", rec.Reason)
	}
	if n := strings.Count(strings.Join(env.gitCalls(), "\n"), "P: merge --ff-only "+item); n != 1 {
		t.Errorf("%d fast-forward attempts, want 1", n)
	}
}

func TestLandDirtyCheckErrorPauses(t *testing.T) {
	env := newLandEnv(t)
	writeFile(t, filepath.Join(env.fakes, "status-fails"), env.P)
	env.approve()
	rec := requireState(t, env.e, runrec.StatePaused)
	if !strings.HasPrefix(rec.Reason, "git status: ") || strings.Contains(rec.Reason, "\n") {
		t.Errorf("reason %q", rec.Reason)
	}
	requireNothingLanded(t, env, env.baseTip)
}

// trackingEnv sets up the Q1 (b) case: main holds .slicer/log.jsonl with a
// union merge driver, the worktree has it and appends a line of its own, and
// the main checkout holds an uncommitted line of the owner's and a staged file.
func trackingEnv(t *testing.T, opts ...func(*registry.Project)) *landEnv {
	t.Helper()
	env := newLandEnv(t, opts...)
	trackingBase(t, env, ".slicer")
	return env
}

// trackingBase commits dir/log.jsonl and a union driver for it on main, takes
// them into the worktree, appends "branch" there and "owner" in the main
// checkout (uncommitted).
func trackingBase(t *testing.T, env *landEnv, dir string) {
	t.Helper()
	writeFile(t, filepath.Join(env.P, dir, "log.jsonl"), "a\n")
	writeFile(t, filepath.Join(env.P, dir, ".gitattributes"), "log.jsonl merge=union\n")
	gitRun(t, env.P, "add", "-A")
	gitRun(t, env.P, "commit", "-q", "-m", "tracking base")
	gitRun(t, env.W, "merge", "--ff-only", "main")
	appendLine(t, filepath.Join(env.W, dir, "log.jsonl"), "branch\n")
	appendLine(t, filepath.Join(env.P, dir, "log.jsonl"), "owner\n")
}

const trackingSubject = "Tracking edits on main before landing " + item

func TestLandPausesOnAnotherItemsDirtySliceFiles(t *testing.T) {
	for _, phase := range []string{"before merge", "during recheck"} {
		t.Run(phase, func(t *testing.T) {
			env := newLandEnv(t)
			if err := env.run.Update(func(r *runrec.Record) { r.Item = "S5" }); err != nil {
				t.Fatal(err)
			}
			path := ".slicer/render/slices/S9.md"
			tip := env.moveBase(path, "base\n")
			gitRun(t, env.W, "merge", "--ff-only", "main")
			writeFile(t, filepath.Join(env.W, path), "slice\n")
			dirty := func() {
				writeFile(t, filepath.Join(env.P, path), "owner\n")
				writeFile(t, filepath.Join(env.P, ".slicer/slices/S9.json"), "owner json\n")
			}
			if phase == "during recheck" {
				tip = env.moveBase("base.txt", "base moved\n")
				env.beforeCheck = dirty
			} else {
				dirty()
			}
			env.approve()
			requireLandPause(t, env, "landing stopped: uncommitted changes in "+env.P+" to another item's tracking files: "+path+"; commit them with ork tracking commit or discard them, then ork retry")
			if got := gitRun(t, env.P, "rev-parse", "main"); got != tip {
				t.Errorf("main moved: %s, was %s", got, tip)
			}
		})
	}
}

func TestLandCommitsTheItemsOwnAndSharedTrackingFiles(t *testing.T) {
	env := newLandEnv(t)
	paths := []string{".slicer/index.json", ".slicer/log.jsonl", ".slicer/render/ROADMAP.md", ".slicer/render/slices/S5.md", ".slicer/slices/S5.json", ".slicer/slices/done/S5.json"}
	for _, path := range paths {
		env.moveBase(path, "base\n")
	}
	gitRun(t, env.W, "merge", "--ff-only", "main")
	for _, path := range paths {
		writeFile(t, filepath.Join(env.W, path), "slice\n")
		writeFile(t, filepath.Join(env.P, path), "owner\n")
	}
	gitRun(t, env.W, "add", ".slicer")
	gitRun(t, env.W, "commit", "-qm", "slice tracking")
	fake := clitest.InstallParallel(t, clitest.Route{Tool: "slicer", Args: []string{"list", "--json", "--lean", "--root", env.P}, Stdout: `[]`})
	env.e.d.Slicer = slicercli.Client{Bin: fake.Bin("slicer")}
	committed, reason := env.e.checkMain(context.Background(), env.P, "main", item, "S5", true)
	got := gitRun(t, env.P, "show", "--format=", "--name-only", "HEAD")
	if !committed || reason != "" || got != strings.Join(paths, "\n") {
		t.Errorf("committed %v, reason %q; committed paths %q, want %q", committed, reason, got, paths)
	}
}

func TestLandOtherItemPauseNamesAtMostFiveFiles(t *testing.T) {
	env := newLandEnv(t)
	paths := []string{".slicer/render/slices/S1.md", ".slicer/render/slices/S2.md", ".slicer/render/slices/S3.md", ".slicer/slices/S1.json", ".slicer/slices/S2.json", ".slicer/slices/done/S1.json", ".slicer/slices/done/S2.json"}
	for _, path := range paths {
		writeFile(t, filepath.Join(env.W, path), "slice\n")
		writeFile(t, filepath.Join(env.P, path), "owner\n")
	}
	env.approve()
	requireLandPause(t, env, "landing stopped: uncommitted changes in "+env.P+" to another item's tracking files: .slicer/render/slices/S1.md, .slicer/render/slices/S2.md, .slicer/render/slices/S3.md, .slicer/slices/S1.json, .slicer/slices/S2.json +2 more; commit them with ork tracking commit or discard them, then ork retry")
}

// otherItemPath is another item's render, which the slice also changes.
const otherItemPath = ".slicer/render/slices/S9.md"

// otherItemEnv sets up a run of S5 whose slice changes otherItemPath, while the
// main checkout holds an uncommitted edit of the same file. It returns main's
// tip.
func otherItemEnv(t *testing.T) (*landEnv, string) {
	t.Helper()
	env := newLandEnv(t)
	if err := env.run.Update(func(r *runrec.Record) { r.Item = "S5" }); err != nil {
		t.Fatal(err)
	}
	tip := env.moveBase(otherItemPath, "base\n")
	gitRun(t, env.W, "merge", "--ff-only", "main")
	writeFile(t, filepath.Join(env.W, otherItemPath), "slice\n")
	writeFile(t, filepath.Join(env.P, otherItemPath), "owner\n")
	return env, tip
}

// wrapSleep records the landing's waits and runs fn, when set, at the start of
// each one with its 1-based number. An error from fn ends the wait with it.
func wrapSleep(env *landEnv, fn func(n int) error) *[]time.Duration {
	delays := new([]time.Duration)
	inner := env.e.d.Sleep
	env.e.d.Sleep = func(ctx context.Context, d time.Duration) error {
		*delays = append(*delays, d)
		if fn != nil {
			if err := fn(len(*delays)); err != nil {
				return err
			}
		}
		return inner(ctx, d)
	}
	return delays
}

func requireDelays(t *testing.T, got *[]time.Duration, n int) {
	t.Helper()
	if len(*got) != n {
		t.Fatalf("%d waits %v, want %d", len(*got), *got, n)
	}
	for _, d := range *got {
		if d != otherItemSettleDelay {
			t.Errorf("wait %v, want %v", d, otherItemSettleDelay)
		}
	}
}

func TestLandSettlesWhenAnotherItemsTrackingFileGetsClean(t *testing.T) {
	env, _ := otherItemEnv(t)
	delays := wrapSleep(env, func(int) error {
		gitRun(t, env.P, "checkout", "--", otherItemPath)
		return nil
	})
	env.approve()
	requireState(t, env.e, runrec.StateCommitted)
	requireDelays(t, delays, 1)
	if n := len(trackingCommits(t, env)); n != 0 {
		t.Errorf("%d tracking commits, want none", n)
	}
}

func TestLandPausesWhenAnotherItemsTrackingFilesStayDirty(t *testing.T) {
	env, tip := otherItemEnv(t)
	delays := wrapSleep(env, nil)
	env.approve()
	requireLandPause(t, env, "landing stopped: uncommitted changes in "+env.P+" to another item's tracking files: "+otherItemPath+"; commit them with ork tracking commit or discard them, then ork retry")
	requireDelays(t, delays, otherItemSettleReads)
	requireNothingLanded(t, env, tip)
	if b, _ := os.ReadFile(filepath.Join(env.P, otherItemPath)); string(b) != "owner\n" {
		t.Errorf("the other item's file changed: %q", b)
	}
	if n := len(trackingCommits(t, env)); n != 0 {
		t.Errorf("%d tracking commits, want none", n)
	}
}

func TestLandSettleWaitReleasesTheMainLock(t *testing.T) {
	env, _ := otherItemEnv(t)
	// The base moves after the worktree took it, so a merge-in and a re-check
	// follow the settled check. Commit by name: moveBase would take the dirty
	// file along.
	writeFile(t, filepath.Join(env.P, "base.txt"), "base moved\n")
	gitRun(t, env.P, "add", "base.txt")
	gitRun(t, env.P, "commit", "-q", "-m", "base moves", "--", "base.txt")
	try := func() error {
		ctx, cancel := context.WithTimeout(context.Background(), 300*time.Millisecond)
		defer cancel()
		release, err := env.e.lockMain(ctx)
		if err == nil {
			release()
		}
		return err
	}
	var duringWait error
	delays := wrapSleep(env, func(int) error {
		duringWait = try()
		gitRun(t, env.P, "checkout", "--", otherItemPath)
		return nil
	})
	var duringRecheck error
	env.beforeCheck = func() { duringRecheck = try() }
	env.approve()
	requireState(t, env.e, runrec.StateCommitted)
	requireDelays(t, delays, 1)
	if duringWait != nil {
		t.Errorf("the main lock was held during the wait: %v", duringWait)
	}
	if len(env.seen) != 1 {
		t.Fatalf("%d re-checks, want 1", len(env.seen))
	}
	if !errors.Is(duringRecheck, context.DeadlineExceeded) {
		t.Errorf("the main lock was not held again after the wait: %v", duringRecheck)
	}
}

func TestLandSettleWaitReleasesTheLandingSlot(t *testing.T) {
	env, _ := otherItemEnv(t)
	try := func() error {
		ctx, cancel := context.WithTimeout(context.Background(), 300*time.Millisecond)
		defer cancel()
		release, err := env.deps.Landings.Acquire(ctx, env.P)
		if err == nil {
			release()
		}
		return err
	}
	var duringWait error
	delays := wrapSleep(env, func(int) error {
		duringWait = try()
		gitRun(t, env.P, "checkout", "--", otherItemPath)
		return nil
	})
	env.approve()
	requireState(t, env.e, runrec.StateCommitted)
	requireDelays(t, delays, 1)
	if duringWait != nil {
		t.Errorf("the landing slot was held during the wait: %v", duringWait)
	}
	if subjects := gitRun(t, env.P, "log", "--format=%s", "main"); strings.Contains(subjects, "Tracking edits on main before landing") {
		t.Errorf("tracking commit present: %q", subjects)
	}
}

// The landing gives the slot up for the settle wait, then waits to take it
// back. While that second wait is blocked it counts the wait, and once it
// holds the slot the count is gone (S806).
func TestLandSettleReacquireReportsTheWait(t *testing.T) {
	env, _ := otherItemEnv(t)
	hold, cancelHold := context.WithTimeout(context.Background(), 300*time.Millisecond)
	defer cancelHold()
	var slotRelease func()
	took := make(chan struct{})
	delays := wrapSleep(env, func(int) error {
		var err error
		slotRelease, err = env.deps.Landings.Acquire(hold, env.P)
		if err != nil {
			return err
		}
		close(took)
		return nil
	})
	errc := make(chan error, 1)
	go func() { errc <- env.e.Approve(context.Background()) }()
	select {
	case <-took:
	case err := <-errc:
		t.Fatalf("landing ended before the slot was free: %v", err)
	case <-time.After(5 * time.Second):
		t.Fatal("the landing never released the slot during the wait")
	}
	deadline := time.Now().Add(5 * time.Second)
	for !env.e.WaitsForLanding() {
		if time.Now().After(deadline) {
			t.Fatal("the landing did not report the wait for the slot")
		}
		time.Sleep(5 * time.Millisecond)
	}
	gitRun(t, env.P, "checkout", "--", otherItemPath)
	slotRelease()
	select {
	case err := <-errc:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(30 * time.Second):
		t.Fatal("the landing did not finish")
	}
	requireState(t, env.e, runrec.StateCommitted)
	requireDelays(t, delays, 1)
	if env.e.WaitsForLanding() {
		t.Error("the landing still reports a slot wait after it holds the slot")
	}
}

// A canceled re-acquire returns the context error and does not pause, and the
// wait count is cleared on that path too (S806).
func TestLandSettleReacquireCancelReturnsWithoutPause(t *testing.T) {
	env, tip := otherItemEnv(t)
	hold, cancelHold := context.WithTimeout(context.Background(), 300*time.Millisecond)
	defer cancelHold()
	var slotRelease func()
	took := make(chan struct{})
	delays := wrapSleep(env, func(int) error {
		var err error
		slotRelease, err = env.deps.Landings.Acquire(hold, env.P)
		if err != nil {
			return err
		}
		close(took)
		return nil
	})
	defer func() {
		if slotRelease != nil {
			slotRelease()
		}
	}()
	landCtx, cancelLand := context.WithCancel(context.Background())
	defer cancelLand()
	errc := make(chan error, 1)
	go func() { errc <- env.e.Approve(landCtx) }()
	select {
	case <-took:
	case err := <-errc:
		t.Fatalf("landing ended before the slot was free: %v", err)
	case <-time.After(5 * time.Second):
		t.Fatal("the landing never released the slot during the wait")
	}
	deadline := time.Now().Add(5 * time.Second)
	for !env.e.WaitsForLanding() {
		if time.Now().After(deadline) {
			t.Fatal("the landing did not report the wait for the slot")
		}
		time.Sleep(5 * time.Millisecond)
	}
	cancelLand()
	var err error
	select {
	case err = <-errc:
	case <-time.After(5 * time.Second):
		t.Fatal("the landing did not return after cancel")
	}
	if !errors.Is(err, context.Canceled) {
		t.Errorf("Approve returned %v, want context.Canceled", err)
	}
	if rec := env.e.Snapshot(); rec.State == runrec.StatePaused || rec.Pending != nil {
		t.Errorf("the run paused: state %q, pending %+v", rec.State, rec.Pending)
	}
	if env.e.WaitsForLanding() {
		t.Error("the landing still reports a slot wait after the canceled re-acquire")
	}
	requireDelays(t, delays, 1)
	requireNothingLanded(t, env, tip)
	if subjects := gitRun(t, env.P, "log", "--format=%s", "main"); strings.Contains(subjects, "Tracking edits on main before landing") {
		t.Errorf("tracking commit present: %q", subjects)
	}
}

func TestLandSettleWaitGivesUpOnCancel(t *testing.T) {
	env, tip := otherItemEnv(t)
	delays := wrapSleep(env, func(int) error { return context.Canceled })
	err := env.e.Approve(context.Background())
	if !errors.Is(err, context.Canceled) {
		t.Errorf("Approve returned %v, want context.Canceled", err)
	}
	requireDelays(t, delays, 1)
	if rec := env.e.Snapshot(); rec.State == runrec.StatePaused || rec.Pending != nil {
		t.Errorf("the run paused: state %q, pending %+v", rec.State, rec.Pending)
	}
	requireNothingLanded(t, env, tip)
	if n := len(trackingCommits(t, env)); n != 0 {
		t.Errorf("%d tracking commits, want none", n)
	}
}

func TestLandDoesNotSettleForNonTrackingFiles(t *testing.T) {
	env := newLandEnv(t)
	moved := env.moveBase("base.txt", "from main\n")
	writeFile(t, filepath.Join(env.W, "shared.txt"), "slice\n")
	writeFile(t, filepath.Join(env.P, "shared.txt"), "owner\n")
	delays := wrapSleep(env, nil)
	env.approve()
	requireLandPause(t, env, dirtyStop(env.P, "shared.txt"))
	requireNothingLanded(t, env, moved)
	if len(*delays) != 0 {
		t.Errorf("%d waits %v, want none", len(*delays), *delays)
	}
}

func trackingCommits(t *testing.T, env *landEnv) []string {
	t.Helper()
	out := gitRun(t, env.P, "log", "--format=%H", "--grep=^"+trackingSubject+"$", "main")
	if out == "" {
		return nil
	}
	return strings.Split(out, "\n")
}

func TestLandCommitsUncommittedTrackingEditsFirst(t *testing.T) {
	env := trackingEnv(t)
	writeFile(t, filepath.Join(env.P, "notes.txt"), "notes\n")
	gitRun(t, env.P, "add", "notes.txt")
	env.approve()
	requireState(t, env.e, runrec.StateCommitted)
	commits := trackingCommits(t, env)
	if len(commits) != 1 {
		t.Fatalf("%d tracking commits on main, want 1", len(commits))
	}
	if got := gitRun(t, env.P, "show", "--name-only", "--format=", commits[0]); got != ".slicer/log.jsonl" {
		t.Errorf("the tracking commit holds %q, want only .slicer/log.jsonl", got)
	}
	log := gitRun(t, env.P, "show", "main:.slicer/log.jsonl")
	if strings.Count(log, "owner") != 1 || strings.Count(log, "branch") != 1 {
		t.Errorf("log.jsonl on main: %q, want owner and branch once each", log)
	}
	if got := gitRun(t, env.P, "status", "--porcelain"); got != "A  notes.txt" {
		t.Errorf("status %q, want only the staged notes.txt", got)
	}
	if len(env.seen) != 1 {
		t.Fatalf("%d re-checks, want 1", len(env.seen))
	}
	if s := env.seen[0]; s.mainTip != commits[0] || !s.hasBase {
		t.Errorf("the re-check saw %+v, want main at the tracking commit %s", s, commits[0])
	}
	// The tracking commit is a git write of the run: by name, never a bare dot.
	calls := env.gitCalls()
	if indexOf(calls, "P: add -A -- :(literal).slicer/log.jsonl") < 0 || indexOf(calls, "P: commit -m "+trackingSubject+" -- :(literal).slicer/log.jsonl") < 0 {
		t.Errorf("git calls %q", calls)
	}
}

func TestLandTrackingCommitSkipsWhenTheSliceDoesNotTouchThem(t *testing.T) {
	env := newLandEnv(t)
	writeFile(t, filepath.Join(env.P, ".slicer", "slices", "S99.json"), "{}\n")
	env.approve()
	requireState(t, env.e, runrec.StateCommitted)
	if n := len(trackingCommits(t, env)); n != 0 {
		t.Errorf("%d tracking commits, want none", n)
	}
	// Nothing was committed before the landing: the base did not move, so
	// there was no merge-in and no re-check. (The ID done commit after
	// slicer land sweeps up whatever is dirty under .slicer; that is S119's,
	// not this slice's.)
	if len(env.seen) != 0 {
		t.Errorf("%d re-checks ran, want 0 (the base must not have moved)", len(env.seen))
	}
	for _, l := range env.gitCalls() {
		if strings.HasPrefix(l, "W: merge -m ") {
			t.Errorf("merge-in %q although nothing was committed on main", l)
		}
	}
}

func TestLandMixedDirtyStopsAndCommitsNothing(t *testing.T) {
	env := trackingEnv(t)
	tip := gitRun(t, env.P, "rev-parse", "main")
	writeFile(t, filepath.Join(env.W, "shared.txt"), "slice\n")
	writeFile(t, filepath.Join(env.P, "shared.txt"), "owner\n")
	env.approve()
	requireLandPause(t, env, dirtyStop(env.P, "shared.txt"))
	requireNothingLanded(t, env, tip)
	if n := len(trackingCommits(t, env)); n != 0 {
		t.Errorf("%d tracking commits, want none", n)
	}
	if got := gitRun(t, env.P, "status", "--porcelain"); !strings.Contains(got, "M .slicer/log.jsonl") {
		t.Errorf("status %q, want log.jsonl still modified", got)
	}
}

func TestLandDoesNotCommitConfigOrMatrixEdits(t *testing.T) {
	for _, name := range []string{"relay-roles.json", "config.json"} {
		t.Run(name, func(t *testing.T) {
			env := newLandEnv(t)
			writeFile(t, filepath.Join(env.W, ".slicer", name), "{\"slice\":1}\n")
			writeFile(t, filepath.Join(env.P, ".slicer", name), "{\"owner\":1}\n")
			env.approve()
			requireLandPause(t, env, dirtyStop(env.P, ".slicer/"+name))
			requireNothingLanded(t, env, env.baseTip)
			if n := len(trackingCommits(t, env)); n != 0 {
				t.Errorf("%d tracking commits, want none", n)
			}
		})
	}
}

// A failed commit after a good add leaves the files staged: the reason says so.
func TestLandTrackingCommitFailurePauses(t *testing.T) {
	env := trackingEnv(t)
	tip := gitRun(t, env.P, "rev-parse", "main")
	// Arm the one-shot commit failure when the tracking edits are first staged
	// in P, so the commit in the worktree at approval is not the one that fails.
	script := strings.Replace(fakeGitScript, "exec git", "if [ \"$2\" = \""+env.P+"\" ] && [ \"$3\" = add ] && [ ! -e \"$d/armed\" ]; then touch \"$d/armed\" \"$d/commit-fails\"; fi\nexec git", 1)
	replaceFake(t, filepath.Join(env.fakes, "gitw"), script)
	env.approve()
	rec := requireState(t, env.e, runrec.StatePaused)
	if !strings.HasPrefix(rec.Reason, "git commit: ") || strings.Contains(rec.Reason, "\n") || !strings.Contains(rec.Reason, "commit broke") || !strings.HasSuffix(rec.Reason, "; ork staged .slicer/log.jsonl") {
		t.Errorf("reason %q", rec.Reason)
	}
	requireNothingLanded(t, env, tip)
	if err := env.e.Retry(context.Background()); err != nil {
		t.Fatal(err)
	}
	requireState(t, env.e, runrec.StateCommitted)
	if n := len(trackingCommits(t, env)); n != 1 {
		t.Errorf("%d tracking commits after the retry, want 1", n)
	}
}

func TestLandTrackingEditDuringTheRecheckGoesBackToTheMergeOnce(t *testing.T) {
	env := trackingEnv(t)
	n := 0
	env.beforeCheck = func() {
		n++
		if n == 1 {
			appendLine(t, filepath.Join(env.P, ".slicer", "log.jsonl"), "during\n")
		}
	}
	env.approve()
	requireState(t, env.e, runrec.StateCommitted)
	if got := len(trackingCommits(t, env)); got != 2 {
		t.Errorf("%d tracking commits, want 2", got)
	}
	if len(env.seen) != 2 {
		t.Fatalf("%d re-checks, want 2", len(env.seen))
	}
	log := gitRun(t, env.P, "show", "main:.slicer/log.jsonl")
	for _, want := range []string{"owner", "branch", "during"} {
		if strings.Count(log, want) != 1 {
			t.Errorf("log.jsonl on main: %q, want %q once", log, want)
		}
	}
	if s := env.seen[1]; !s.hasBase || !s.treeClean {
		t.Errorf("the second re-check saw %+v", s)
	}
}

func TestLandTrackingEditOnEveryRecheckPausesAfterTheSecond(t *testing.T) {
	env := trackingEnv(t)
	env.beforeCheck = func() { appendLine(t, filepath.Join(env.P, ".slicer", "log.jsonl"), "again\n") }
	env.approve()
	requireLandPause(t, env, dirtyStop(env.P, ".slicer/log.jsonl"))
	if len(env.seen) != 2 {
		t.Errorf("%d re-checks, want 2", len(env.seen))
	}
	if got := len(trackingCommits(t, env)); got != 2 {
		t.Errorf("%d tracking commits, want 2", got)
	}
	if indexOf(env.gitCalls(), "P: merge --ff-only") >= 0 {
		t.Errorf("the fast-forward ran")
	}
}

// The project is a subdirectory of the repository (S254, the prism-ui case):
// tracking paths are matched under the project's folder, and the commit names
// them from there.
func subProject(sub string) func(*registry.Project) {
	return func(p *registry.Project) { p.Path = filepath.Join(p.Path, sub) }
}

func TestLandCommitsTrackingEditsOfASubdirectoryProject(t *testing.T) {
	env := newLandEnv(t, subProject("libs/ui"))
	trackingBase(t, env, "libs/ui/.slicer")
	// A sibling project's dirty tracking file that the slice does not touch is
	// not this landing's to commit.
	writeFile(t, filepath.Join(env.P, "libs", "other", ".slicer", "log.jsonl"), "sibling\n")
	env.approve()
	requireState(t, env.e, runrec.StateCommitted)
	commits := trackingCommits(t, env)
	if len(commits) != 1 {
		t.Fatalf("%d tracking commits, want 1", len(commits))
	}
	if got := gitRun(t, env.P, "show", "--name-only", "--format=", commits[0]); got != "libs/ui/.slicer/log.jsonl" {
		t.Errorf("the tracking commit holds %q", got)
	}
	log := gitRun(t, env.P, "show", "main:libs/ui/.slicer/log.jsonl")
	if strings.Count(log, "owner") != 1 || strings.Count(log, "branch") != 1 {
		t.Errorf("log.jsonl on main: %q", log)
	}
	if got := gitRun(t, env.P, "status", "--porcelain", "--untracked-files=all"); got != "?? libs/other/.slicer/log.jsonl" {
		t.Errorf("status %q, want only the sibling's file", got)
	}
}

func TestLandStopsOnASiblingProjectsTrackingFile(t *testing.T) {
	env := newLandEnv(t, subProject("libs/ui"))
	trackingBase(t, env, "libs/ui/.slicer")
	writeFile(t, filepath.Join(env.W, "libs", "other", ".slicer", "log.jsonl"), "slice\n")
	writeFile(t, filepath.Join(env.P, "libs", "other", ".slicer", "log.jsonl"), "sibling\n")
	env.approve()
	requireLandPause(t, env, dirtyStop(filepath.Join(env.P, "libs", "ui"), "libs/other/.slicer/log.jsonl"))
	if n := len(trackingCommits(t, env)); n != 0 {
		t.Errorf("%d tracking commits, want none", n)
	}
}

// The slice renames a file the main checkout has changed: the fast-forward
// writes the old path too, so the old path counts.
func TestLandStopsWhenTheSliceRenamesAFileMainHasChanged(t *testing.T) {
	env := newLandEnv(t)
	gitRun(t, env.W, "mv", "shared.txt", "moved.txt")
	writeFile(t, filepath.Join(env.P, "shared.txt"), "owner\n")
	env.approve()
	requireLandPause(t, env, dirtyStop(env.P, "shared.txt"))
	requireNothingLanded(t, env, env.baseTip)
}

func TestTrackingPath(t *testing.T) {
	for rel, want := range map[string]bool{
		".slicer/log.jsonl":          true,
		".slicer/slices/S04.json":    true,
		".slicer/render/ROADMAP.md":  true,
		".slicer/.gitattributes":     true,
		".slicer/config.json":        false,
		".slicer/relay-roles.json":   false,
		".slicer/sub/config.json":    true,
		".slicer":                    false,
		".slicerx/log.jsonl":         false,
		"decisions/1.md":             false,
		"x/.slicer/log.jsonl":        false,
		"shared.txt":                 false,
		".slicer/relay-roles.json.x": true,
	} {
		if got := trackingPath(rel); got != want {
			t.Errorf("trackingPath(%q) = %v, want %v", rel, got, want)
		}
	}
}

func TestSplitTrackingMatchesUnderTheProjectPrefix(t *testing.T) {
	files := []string{"libs/other/.slicer/log.jsonl", "libs/ui/.slicer/config.json", "libs/ui/.slicer/log.jsonl", "libs/ui/src/a.go", "libs/uix/.slicer/log.jsonl"}
	tracking, other := splitTracking("libs/ui/", files)
	if got := strings.Join(tracking, " "); got != ".slicer/log.jsonl" {
		t.Errorf("tracking %q, want the project's log only, relative to the project", got)
	}
	if got := strings.Join(other, " "); got != "libs/other/.slicer/log.jsonl libs/ui/.slicer/config.json libs/ui/src/a.go libs/uix/.slicer/log.jsonl" {
		t.Errorf("other %q", got)
	}
	tracking, other = splitTracking("", []string{".slicer/log.jsonl", "libs/ui/.slicer/log.jsonl"})
	if len(tracking) != 1 || tracking[0] != ".slicer/log.jsonl" || len(other) != 1 || other[0] != "libs/ui/.slicer/log.jsonl" {
		t.Errorf("at the repository root: tracking %q, other %q", tracking, other)
	}
}

func TestDirtyReasonFoldsToOneLine(t *testing.T) {
	got := dirtyReason("/p", []string{"a b.txt", "x\ny.txt", "\x1b[31mz\x00.txt"})
	if want := "landing stopped: uncommitted changes in /p to files the slice changes: a b.txt, x y.txt, z.txt; commit or stash them"; got != want {
		t.Errorf("reason %q, want %q", got, want)
	}
}

// A failing read while the main checkout is looked at pauses the landing with
// one line that starts with the failing command, and nothing is merged.
func TestLandDirtyCheckReadErrorsPause(t *testing.T) {
	// The rev-parse of the main checkout's prefix is first read by the finish step's
	// slicer call, which names the project folder (S2076), so its reason is that pause.
	for _, tc := range []struct{ op, want string }{{"diff", "git diff: "}, {"rev-parse", "check directory: "}} {
		t.Run(tc.op, func(t *testing.T) {
			env := newLandEnv(t)
			if tc.op == "rev-parse" {
				writeFile(t, filepath.Join(env.W, ".slicer", "log.jsonl"), "branch\n")
				writeFile(t, filepath.Join(env.P, ".slicer", "log.jsonl"), "owner\n")
			} else {
				writeFile(t, filepath.Join(env.W, "shared.txt"), "slice\n")
				writeFile(t, filepath.Join(env.P, "shared.txt"), "owner\n")
			}
			guard := ""
			if tc.op == "rev-parse" {
				guard = " && [ \"$4\" = --show-prefix ]"
			}
			script := strings.Replace(fakeGitScript, "exec git", "if [ \"$2\" = \""+env.P+"\" ] && [ \"$3\" = "+tc.op+" ]"+guard+"; then echo \"read broke\" >&2; exit 1; fi\nexec git", 1)
			replaceFake(t, filepath.Join(env.fakes, "gitw"), script)
			env.approve()
			rec := requireState(t, env.e, runrec.StatePaused)
			if !strings.HasPrefix(rec.Reason, tc.want) || strings.Contains(rec.Reason, "\n") || !strings.Contains(rec.Reason, "read broke") {
				t.Errorf("reason %q, want it to start %q", rec.Reason, tc.want)
			}
			requireNothingLanded(t, env, env.baseTip)
		})
	}
}

func TestLandTrackingAddFailurePauses(t *testing.T) {
	env := trackingEnv(t)
	tip := gitRun(t, env.P, "rev-parse", "main")
	script := strings.Replace(fakeGitScript, "for op in add commit; do", "if [ \"$2\" = \""+env.P+"\" ] && [ \"$3\" = add ] && [ ! -e \"$d/added\" ]; then touch \"$d/added\"; echo \"add broke\" >&2; exit 1; fi\nfor op in add commit; do", 1)
	replaceFake(t, filepath.Join(env.fakes, "gitw"), script)
	env.approve()
	rec := requireState(t, env.e, runrec.StatePaused)
	if !strings.HasPrefix(rec.Reason, "git add: ") || strings.Contains(rec.Reason, "\n") || !strings.Contains(rec.Reason, "add broke") {
		t.Errorf("reason %q", rec.Reason)
	}
	requireNothingLanded(t, env, tip)
	if n := len(trackingCommits(t, env)); n != 0 {
		t.Errorf("%d tracking commits after a failed add, want none", n)
	}
	if err := env.e.Retry(context.Background()); err != nil {
		t.Fatal(err)
	}
	requireState(t, env.e, runrec.StateCommitted)
}

// A tracking file the slice deletes and the owner deleted with git rm: the path
// is in neither the index nor the tree, so git add cannot name it. ork adds only
// what exists and the commit still records the deletion.
func TestLandCommitsTrackingDeletionsStagedInMain(t *testing.T) {
	env := newLandEnv(t)
	writeFile(t, filepath.Join(env.P, ".slicer", "x.json"), "x\n")
	gitRun(t, env.P, "add", "-A")
	gitRun(t, env.P, "commit", "-q", "-m", "x base")
	gitRun(t, env.W, "merge", "--ff-only", "main")
	if err := os.Remove(filepath.Join(env.W, ".slicer", "x.json")); err != nil {
		t.Fatal(err)
	}
	gitRun(t, env.P, "rm", "-q", ".slicer/x.json")
	env.approve()
	requireState(t, env.e, runrec.StateCommitted)
	commits := trackingCommits(t, env)
	if len(commits) != 1 {
		t.Fatalf("%d tracking commits, want 1", len(commits))
	}
	if got := gitRun(t, env.P, "show", "--name-status", "--format=", commits[0]); got != "D\t.slicer/x.json" {
		t.Errorf("the tracking commit holds %q, want the deletion", got)
	}
	if _, err := os.Stat(filepath.Join(env.P, ".slicer", "x.json")); err == nil {
		t.Errorf("x.json is back in the main checkout")
	}
}

// Pathspecs are literal: a tracking file named like a glob must not stage the
// matrix file the glob would match.
func TestLandTrackingCommitPathspecsAreLiteral(t *testing.T) {
	env := newLandEnv(t)
	writeFile(t, filepath.Join(env.P, ".slicer", "c*"), "a\n")
	writeFile(t, filepath.Join(env.P, ".slicer", "config.json"), "{}\n")
	gitRun(t, env.P, "add", "-A")
	gitRun(t, env.P, "commit", "-q", "-m", "glob base")
	gitRun(t, env.W, "merge", "--ff-only", "main")
	// The same line on both sides, so the merge-in has nothing to settle.
	appendLine(t, filepath.Join(env.W, ".slicer", "c*"), "same\n")
	appendLine(t, filepath.Join(env.P, ".slicer", "c*"), "same\n")
	writeFile(t, filepath.Join(env.P, ".slicer", "config.json"), "{\"owner\":1}\n")
	// During the re-check, the tracking commit is made: config.json must be as
	// the owner left it, modified and not staged.
	var during string
	env.beforeCheck = func() { during = gitRun(t, env.P, "status", "--porcelain") }
	env.approve()
	requireState(t, env.e, runrec.StateCommitted)
	commits := trackingCommits(t, env)
	if len(commits) != 1 {
		t.Fatalf("%d tracking commits, want 1", len(commits))
	}
	if got := gitRun(t, env.P, "show", "--name-only", "--format=", commits[0]); got != ".slicer/c*" {
		t.Errorf("the tracking commit holds %q, want only .slicer/c*", got)
	}
	if during != "M .slicer/config.json" {
		t.Errorf("main checkout during the re-check: %q, want config.json modified and unstaged", during)
	}
}

// diff.relative in the owner's git config must not turn the check off for a
// project in a subfolder.
func TestLandDiffRelativeConfigDoesNotSwitchTheCheckOff(t *testing.T) {
	env := newLandEnv(t, subProject("libs/ui"))
	gitRun(t, env.P, "config", "diff.relative", "true")
	trackingBase(t, env, "libs/ui/.slicer")
	writeFile(t, filepath.Join(env.W, "libs", "other", ".slicer", "log.jsonl"), "slice\n")
	writeFile(t, filepath.Join(env.P, "libs", "other", ".slicer", "log.jsonl"), "sibling\n")
	env.approve()
	requireLandPause(t, env, dirtyStop(filepath.Join(env.P, "libs", "ui"), "libs/other/.slicer/log.jsonl"))
	if n := len(trackingCommits(t, env)); n != 0 {
		t.Errorf("%d tracking commits, want none", n)
	}
}

func TestDiffRelativeConfigStillFindsTheTrackingOverlap(t *testing.T) {
	env := newLandEnv(t, subProject("libs/ui"))
	gitRun(t, env.P, "config", "diff.relative", "true")
	trackingBase(t, env, "libs/ui/.slicer")
	env.approve()
	requireState(t, env.e, runrec.StateCommitted)
	if n := len(trackingCommits(t, env)); n != 1 {
		t.Errorf("%d tracking commits, want 1", n)
	}
}

// File names are the owner's bytes: an escape sequence or control character in
// one never reaches the pause reason, which the TUI and ork status draw.
func TestLandDirtyStopDropsControlBytesFromNames(t *testing.T) {
	env := newLandEnv(t)
	name := "a\x1b[31mb\x07.txt"
	writeFile(t, filepath.Join(env.W, name), "slice\n")
	writeFile(t, filepath.Join(env.P, name), "owner\n")
	env.approve()
	rec := requireState(t, env.e, runrec.StatePaused)
	for _, r := range rec.Reason {
		if r < 0x20 || r == 0x7f {
			t.Fatalf("reason %q holds the control character %q", rec.Reason, r)
		}
	}
	if want := dirtyStop(env.P, "ab.txt"); rec.Reason != want {
		t.Errorf("reason %q, want %q", rec.Reason, want)
	}
}

func TestLandTrackingCommitFailureReasonDropsControlBytes(t *testing.T) {
	env := trackingEnv(t)
	name := ".slicer/x\x07y.json"
	writeFile(t, filepath.Join(env.W, name), "same\n")
	writeFile(t, filepath.Join(env.P, name), "same\n")
	script := strings.Replace(fakeGitScript, "exec git", "if [ \"$2\" = \""+env.P+"\" ] && [ \"$3\" = add ] && [ ! -e \"$d/armed\" ]; then touch \"$d/armed\" \"$d/commit-fails\"; fi\nexec git", 1)
	replaceFake(t, filepath.Join(env.fakes, "gitw"), script)
	env.approve()
	rec := requireState(t, env.e, runrec.StatePaused)
	if !strings.HasPrefix(rec.Reason, "git commit: ") || !strings.Contains(rec.Reason, "; ork staged ") || !strings.Contains(rec.Reason, "xy.json") {
		t.Errorf("reason %q", rec.Reason)
	}
	for _, r := range rec.Reason {
		if r < 0x20 || r == 0x7f {
			t.Fatalf("reason %q holds the control character %q", rec.Reason, r)
		}
	}
}
