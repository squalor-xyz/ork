// SPDX-License-Identifier: GPL-3.0-or-later

package engine

import (
	"context"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/squalor-xyz/ork/internal/registry"
)

// These tests run real git in temp repos with a bare origin (S1644, adj 1110).
// The git binary the engine gets is a wrapper that logs each call and runs the
// real git, so a test can tell that no pull ran.

const logGitScript = `#!/bin/sh
echo "$@" >> "$(dirname "$0")/git.log"
exec git "$@"
`

// pullEnv is a bare origin, the project clone A (on main, tracking
// origin/main) and a second clone B that stands for the other PC.
type pullEnv struct {
	t      *testing.T
	root   string
	origin string
	A, B   string
	deps   Deps
	now    time.Time
}

func newPullEnv(t *testing.T) *pullEnv {
	t.Helper()
	parallel(t)
	root := t.TempDir()
	p := &pullEnv{t: t, root: root, origin: filepath.Join(root, "origin.git"), A: filepath.Join(root, "a"), B: filepath.Join(root, "b"),
		now: time.Date(2026, 12, 9, 12, 0, 0, 0, time.UTC)}
	if err := os.MkdirAll(p.A, 0o755); err != nil {
		t.Fatal(err)
	}
	gitRun(t, root, "init", "-q", "--bare", "-b", "main", p.origin)
	gitRun(t, p.A, "init", "-q", "-b", "main")
	gitRun(t, p.A, "remote", "add", "origin", p.origin)
	writeFile(t, filepath.Join(p.A, "one.txt"), "one\n")
	gitRun(t, p.A, "add", "-A")
	gitRun(t, p.A, "commit", "-q", "-m", "init")
	gitRun(t, p.A, "push", "-q", "-u", "origin", "main")
	gitRun(t, root, "clone", "-q", p.origin, p.B)
	wrapper := filepath.Join(root, "bin", "git")
	writeFile(t, wrapper, logGitScript)
	if err := os.Chmod(wrapper, 0o755); err != nil {
		t.Fatal(err)
	}
	p.deps = Deps{GitBin: wrapper, Now: func() time.Time { return p.now }, Landings: &Landings{}}
	return p
}

// commitIn adds a commit to clone dir with a new file and pushes it when push is set.
func (p *pullEnv) commitIn(dir, name string, push bool) {
	p.t.Helper()
	writeFile(p.t, filepath.Join(dir, name), name+"\n")
	gitRun(p.t, dir, "add", "-A")
	gitRun(p.t, dir, "commit", "-q", "-m", name)
	if push {
		gitRun(p.t, dir, "push", "-q", "origin", "main")
	}
}

// pulls is how many pull calls the engine made.
func (p *pullEnv) pulls() int {
	data, _ := os.ReadFile(filepath.Join(p.root, "bin", "git.log"))
	n := 0
	for _, line := range strings.Split(string(data), "\n") {
		if strings.Contains(line, " pull ") {
			n++
		}
	}
	return n
}

// calls is how many git calls the engine made.
func (p *pullEnv) calls() int {
	data, _ := os.ReadFile(filepath.Join(p.root, "bin", "git.log"))
	return len(strings.Fields(string(data)))
}

func TestPullBeforeFilingFastForwards(t *testing.T) {
	p := newPullEnv(t)
	p.commitIn(p.B, "two.txt", true)
	want := gitRun(t, p.B, "rev-parse", "HEAD")
	if got := PullBeforeFiling(context.Background(), p.deps, p.A); got != "" {
		t.Fatalf("warning = %q, want none", got)
	}
	if got := gitRun(t, p.A, "rev-parse", "main"); got != want {
		t.Errorf("main = %s, want origin's %s", got, want)
	}
	if got := gitRun(t, p.A, "rev-parse", "origin/main"); got != want {
		t.Errorf("origin/main = %s, want %s", got, want)
	}
}

// ork:passes-on-base
// The skip cases assert that nothing happens, so they stay green on a stub.
func TestPullBeforeFilingSkipsSilently(t *testing.T) {
	t.Run("another branch", func(t *testing.T) {
		p := newPullEnv(t)
		gitRun(t, p.A, "checkout", "-q", "-b", "feature", "--track", "origin/main")
		p.commitIn(p.B, "two.txt", true)
		head := gitRun(t, p.A, "rev-parse", "HEAD")
		before := gitRun(t, p.A, "rev-parse", "origin/main")
		if got := PullBeforeFiling(context.Background(), p.deps, p.A); got != "" {
			t.Fatalf("warning = %q, want none", got)
		}
		if p.pulls() != 0 {
			t.Errorf("a pull ran on another branch")
		}
		if got := gitRun(t, p.A, "rev-parse", "HEAD"); got != head {
			t.Errorf("HEAD moved to %s", got)
		}
		if got := gitRun(t, p.A, "rev-parse", "origin/main"); got != before {
			t.Errorf("origin/main moved to %s: something was fetched", got)
		}
	})
	t.Run("no upstream", func(t *testing.T) {
		p := newPullEnv(t)
		gitRun(t, p.A, "branch", "--unset-upstream")
		p.commitIn(p.B, "two.txt", true)
		head := gitRun(t, p.A, "rev-parse", "HEAD")
		before := gitRun(t, p.A, "rev-parse", "origin/main")
		if got := PullBeforeFiling(context.Background(), p.deps, p.A); got != "" {
			t.Fatalf("warning = %q, want none", got)
		}
		if p.pulls() != 0 {
			t.Errorf("a pull ran without an upstream")
		}
		if got := gitRun(t, p.A, "rev-parse", "HEAD"); got != head {
			t.Errorf("HEAD moved to %s", got)
		}
		if got := gitRun(t, p.A, "rev-parse", "origin/main"); got != before {
			t.Errorf("origin/main moved to %s: something was fetched", got)
		}
	})
}

func TestPullBeforeFilingWarnsWhenDiverged(t *testing.T) {
	p := newPullEnv(t)
	p.commitIn(p.A, "local.txt", false)
	p.commitIn(p.B, "remote.txt", true)
	head := gitRun(t, p.A, "rev-parse", "HEAD")
	got := PullBeforeFiling(context.Background(), p.deps, p.A)
	if !strings.HasPrefix(got, "pull before filing: ") {
		t.Fatalf("warning = %q, want it to start with \"pull before filing: \"", got)
	}
	if strings.Contains(got, "\n") {
		t.Errorf("warning has more than one line: %q", got)
	}
	if now := gitRun(t, p.A, "rev-parse", "HEAD"); now != head {
		t.Errorf("HEAD moved to %s", now)
	}
}

func TestPullBeforeFilingSkipsDuringLanding(t *testing.T) {
	p := newPullEnv(t)
	p.commitIn(p.B, "two.txt", true)
	release, err := p.deps.Landings.Acquire(context.Background(), p.A)
	if err != nil {
		t.Fatal(err)
	}
	defer release()
	want := "pull before filing skipped: a landing is in progress"
	if got := PullBeforeFiling(context.Background(), p.deps, p.A); got != want {
		t.Fatalf("warning = %q, want %q", got, want)
	}
	if n := p.calls(); n != 0 {
		t.Errorf("%d git calls ran during a landing", n)
	}
}

// ork:passes-on-base
// A guard against a bug that only the new code could add: a pull that keeps
// the landing slot after it returns.
func TestPullBeforeFilingReleasesTheLandingSlot(t *testing.T) {
	p := newPullEnv(t)
	PullBeforeFiling(context.Background(), p.deps, p.A)
	release, ok := p.deps.Landings.TryAcquire(p.A)
	if !ok {
		t.Fatal("the pull kept the landing slot")
	}
	release()
}

func TestPullBeforeFilingDoesNotRepeat(t *testing.T) {
	p := newPullEnv(t)
	p.commitIn(p.B, "two.txt", true)
	PullBeforeFiling(context.Background(), p.deps, p.A)
	p.now = p.now.Add(59 * time.Second)
	p.commitIn(p.B, "three.txt", true)
	PullBeforeFiling(context.Background(), p.deps, p.A)
	if n := p.pulls(); n != 1 {
		t.Fatalf("pulls within a minute = %d, want 1", n)
	}
	p.now = p.now.Add(2 * time.Second)
	if got := PullBeforeFiling(context.Background(), p.deps, p.A); got != "" {
		t.Fatalf("warning = %q, want none", got)
	}
	if n := p.pulls(); n != 2 {
		t.Fatalf("pulls after a minute = %d, want 2", n)
	}
	if got, want := gitRun(t, p.A, "rev-parse", "main"), gitRun(t, p.B, "rev-parse", "HEAD"); got != want {
		t.Errorf("main = %s, want %s", got, want)
	}
}

// Implement step 2: a failed pull holds the next one off for a minute too, and
// each caller in that minute gets the same warning.
func TestPullBeforeFilingHoldsOffAfterAFailedPull(t *testing.T) {
	p := newPullEnv(t)
	p.commitIn(p.A, "local.txt", false)
	p.commitIn(p.B, "remote.txt", true)
	first := PullBeforeFiling(context.Background(), p.deps, p.A)
	if !strings.HasPrefix(first, "pull before filing: ") {
		t.Fatalf("warning = %q, want it to start with \"pull before filing: \"", first)
	}
	p.now = p.now.Add(time.Second)
	if got := PullBeforeFiling(context.Background(), p.deps, p.A); got != first {
		t.Errorf("warning = %q, want the same %q", got, first)
	}
	if n := p.pulls(); n != 1 {
		t.Fatalf("pulls within a minute of a failed pull = %d, want 1", n)
	}
	p.now = p.now.Add(60 * time.Second)
	PullBeforeFiling(context.Background(), p.deps, p.A)
	if n := p.pulls(); n != 2 {
		t.Fatalf("pulls after a minute = %d, want 2", n)
	}
}

// Implement step 2: the two calls of the hold test write the warning to stderr
// once, not once per filing.
func TestPullBeforeFilingWarnsOnceOnStderr(t *testing.T) {
	serial(t) // captureStderr swaps the global os.Stderr, so no parallel test may write meanwhile
	p := newPullEnv(t)
	p.commitIn(p.A, "local.txt", false)
	p.commitIn(p.B, "remote.txt", true)
	stderr := captureStderr(t, func() {
		PullBeforeFiling(context.Background(), p.deps, p.A)
		p.now = p.now.Add(time.Second)
		PullBeforeFiling(context.Background(), p.deps, p.A)
	})
	if n := strings.Count(stderr, "ork: "+p.A+": pull before filing: "); n != 1 {
		t.Errorf("stderr holds the warning %d times, want 1: %q", n, stderr)
	}
}

// captureStderr returns what f writes to os.Stderr.
func captureStderr(t *testing.T, f func()) string {
	t.Helper()
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	old := os.Stderr
	defer func() { os.Stderr = old }()
	os.Stderr = w
	done := make(chan string)
	go func() {
		data, _ := io.ReadAll(r)
		done <- string(data)
	}()
	f()
	os.Stderr = old
	w.Close()
	return <-done
}

func TestLandingsTryAcquireTakesAFreeSlotOnly(t *testing.T) {
	var l Landings
	release, ok := l.TryAcquire("P")
	if !ok {
		t.Fatal("a free slot was refused")
	}
	if _, ok := l.TryAcquire("P"); ok {
		t.Fatal("a busy slot was taken")
	}
	if _, ok := l.TryAcquire("Q"); !ok {
		t.Fatal("another project's slot was refused")
	}
	release()
	if _, ok := l.TryAcquire("P"); !ok {
		t.Fatal("a freed slot was refused")
	}
}

// pullCallSite gives a filing function the recording git, the clone A as its
// project and slicer's capture fake, with B's new commit waiting on origin.
func pullCallSite(t *testing.T) (*pullEnv, Deps, NewSliceConfig, string) {
	t.Helper()
	p := newPullEnv(t)
	d, c, _ := newSliceCapture(t)
	d.GitBin, d.Landings, d.Now = p.deps.GitBin, p.deps.Landings, p.deps.Now
	c.Project = registry.Project{Name: "ork", Path: p.A}
	p.commitIn(p.B, "two.txt", true)
	return p, d, c, gitRun(t, p.B, "rev-parse", "HEAD")
}

// wantPulled checks that the clone A took B's commit.
func wantPulled(t *testing.T, p *pullEnv, want string) {
	t.Helper()
	if got := gitRun(t, p.A, "rev-parse", "main"); got != want {
		t.Errorf("main = %s, want the pulled %s", got, want)
	}
}

// Implement step 4: FileNewSlice pulls before it files.
func TestFileNewSlicePullsFirst(t *testing.T) {
	p, d, c, want := pullCallSite(t)
	if _, _, err := FileNewSlice(context.Background(), d, c); err != nil {
		t.Fatal(err)
	}
	wantPulled(t, p, want)
}

// Implement step 4: FileSliver pulls before it files.
func TestFileSliverPullsFirst(t *testing.T) {
	p, d, c, want := pullCallSite(t)
	sl := CarvedSliver{Title: "Add the field", Files: []string{"internal/a.go"}, Tests: []string{"a test"}, Checks: []string{"`go test ./...`"}}
	if _, err := FileSliver(context.Background(), d, c.Project, "S9", 1, sl, c.TempDir); err != nil {
		t.Fatal(err)
	}
	wantPulled(t, p, want)
}
