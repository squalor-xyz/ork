// SPDX-License-Identifier: GPL-3.0-or-later
package daemon

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/squalor-xyz/ork/internal/clitest"
	"github.com/squalor-xyz/ork/internal/engine"
	"github.com/squalor-xyz/ork/internal/ipc"
	"github.com/squalor-xyz/ork/internal/registry"
	"github.com/squalor-xyz/ork/internal/runrec"
	"github.com/squalor-xyz/ork/internal/slicercli"
)

func TestStaleBuild(t *testing.T) {
	for _, tc := range []struct {
		own, theirs string
		want        bool
	}{
		{"a", "a", false}, {"a", "b", true}, {"", "dev", false}, {"dev", "", true}, {"unknown", "unknown", true}, {"a", "unknown", true}, {"", "", true},
	} {
		if got := StaleBuild(tc.own, tc.theirs); got != tc.want {
			t.Errorf("%+v: %v", tc, got)
		}
	}
}

func TestSnapshotCarriesTheDaemonBuild(t *testing.T) {
	d, _, p := runDaemon(t, nil)
	d.cfg.BuildID = "daemon-build"
	snap, err := d.snapshot(context.Background(), SnapshotParams{Project: p.Name})
	if err != nil {
		t.Fatal(err)
	}
	if snap.DaemonBuild != "daemon-build" {
		t.Fatalf("snapshot daemon build = %q, want daemon-build", snap.DaemonBuild)
	}
}

// selfHostRepo creates commits only in the test's disposable repository.
func selfHostRepo(t *testing.T) (string, string, func(...string) string) {
	t.Helper()
	root := t.TempDir()
	git := func(args ...string) string {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-C", root}, args...)...)
		cmd.Env = append(os.Environ(), "GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL=/dev/null", "GIT_AUTHOR_NAME=Test", "GIT_AUTHOR_EMAIL=test@example.invalid", "GIT_COMMITTER_NAME=Test", "GIT_COMMITTER_EMAIL=test@example.invalid")
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %s: %v", args, out, err)
		}
		return strings.TrimSpace(string(out))
	}
	git("init", "-b", "main")
	git("commit", "--allow-empty", "-m", "base")
	return root, git("rev-parse", "HEAD"), git
}

func buildProject(t *testing.T, root, build string) map[string]bool {
	t.Helper()
	d, _, p := runDaemon(t, nil)
	// The registry path is test-owned; use its normal registration storage.
	p.Path = root
	if err := registry.Save(d.cfg.RegistryPath, &registry.File{Version: registry.Version, Projects: []registry.Project{p}}); err != nil {
		t.Fatal(err)
	}
	d.cfg.BuildID = build
	setGitBin(d, "git")
	out, err := d.status(context.Background(), StatusParams{})
	if err != nil {
		t.Fatal(err)
	}
	snap, err := d.snapshot(context.Background(), SnapshotParams{Project: p.Name})
	if err != nil {
		t.Fatal(err)
	}
	if snap.SelfHost != out.Projects[0].SelfHost || snap.BehindMain != out.Projects[0].BehindMain {
		t.Fatalf("snapshot build state disagrees with status: %+v, %+v", snap, out.Projects[0])
	}
	for _, active := range []bool{false, true} {
		d.cfg.WaveRunning = func() bool { return active }
		snap, err = d.snapshot(context.Background(), SnapshotParams{Project: p.Name})
		if err != nil || snap.RolesRunning != active {
			t.Fatalf("snapshot activity=%v, want %v: %v", snap.RolesRunning, active, err)
		}
	}
	result := map[string]bool{"self_host": out.Projects[0].SelfHost, "behind_main": out.Projects[0].BehindMain}
	return result
}

func TestSelfHostDetectedByRevision(t *testing.T) {
	root, revision, git := selfHostRepo(t)
	git("tag", "dev") // symbolic revision names must never count as a build commit.
	for _, tc := range []struct {
		build string
		want  bool
	}{
		{revision + "+modified=false", true}, {revision + "+modified=true", true},
		{"dev", false}, {"unknown", false}, {"", false}, {strings.Repeat("f", 40), false}, {"main", false},
	} {
		t.Run(tc.build, func(t *testing.T) {
			if got := buildProject(t, root, tc.build)["self_host"]; got != tc.want {
				t.Fatalf("self_host=%v, want %v", got, tc.want)
			}
		})
	}
}

func TestDaemonBehindBaseBranch(t *testing.T) {
	root, base, git := selfHostRepo(t)
	if buildProject(t, root, base)["behind_main"] {
		t.Fatal("equal revision reported behind")
	}
	git("commit", "--allow-empty", "-m", "landed")
	head := git("rev-parse", "HEAD")
	if !buildProject(t, root, base+"+modified=false")["behind_main"] {
		t.Fatal("ancestor build not reported behind main")
	}
	git("checkout", "-b", "slice", base)
	git("commit", "--allow-empty", "-m", "diverged")
	diverged := git("rev-parse", "HEAD")
	if buildProject(t, root, diverged)["behind_main"] {
		t.Fatal("diverged build reported behind main")
	}
	if buildProject(t, root, head)["behind_main"] {
		t.Fatal("diverged build reported behind checkout branch")
	}
	git("branch", "-D", "main")
	if !buildProject(t, root, base)["behind_main"] {
		t.Fatal("checkout branch ancestor not behind after deleting main")
	}
}

// countingGit records real git invocations, including their arguments.
func countingGit(t *testing.T, d *Daemon) func() []string {
	t.Helper()
	real, err := exec.LookPath("git")
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	log, script := filepath.Join(dir, "calls"), filepath.Join(dir, "git")
	quote := func(s string) string { return "'" + strings.ReplaceAll(s, "'", "'\"'\"'") + "'" }
	if err := os.WriteFile(script, []byte("#!/bin/sh\nprintf '%s\\n' \"$*\" >> "+quote(log)+"\nexec "+quote(real)+" \"$@\"\n"), 0700); err != nil {
		t.Fatal(err)
	}
	setGitBin(d, script)
	return func() []string {
		t.Helper()
		b, err := os.ReadFile(log)
		if os.IsNotExist(err) {
			return nil
		}
		if err != nil {
			t.Fatal(err)
		}
		return strings.Split(strings.TrimSpace(string(b)), "\n")
	}
}

func selfHostDaemon(t *testing.T, root, build string) (*Daemon, registry.Project) {
	t.Helper()
	d, _, p := runDaemon(t, nil)
	p.Path = root
	if err := registry.Save(d.cfg.RegistryPath, &registry.File{Version: registry.Version, Projects: []registry.Project{p}}); err != nil {
		t.Fatal(err)
	}
	d.cfg.BuildID = build
	setGitBin(d, "git")
	return d, p
}

func TestProjectBuildCachedUntilHeadMoves(t *testing.T) {
	root, base, git := selfHostRepo(t)
	d, p := selfHostDaemon(t, root, base)
	calls := countingGit(t, d)
	check := func(wantBehind, hit bool) {
		t.Helper()
		before := len(calls())
		self, behind := d.projectBuild(context.Background(), p)
		if !self || behind != wantBehind {
			t.Fatalf("build state = (%v, %v), want (true, %v)", self, behind, wantBehind)
		}
		got := calls()[before:]
		if hit && (len(got) != 1 || got[0] != "-C "+root+" rev-parse HEAD --symbolic-full-name HEAD") {
			t.Fatalf("cache hit git calls = %v, want only checkout rev-parse", got)
		}
		if !hit && len(got) <= 1 {
			t.Fatalf("cache miss git calls = %v, want full computation", got)
		}
	}
	check(false, false)
	check(false, true)
	git("commit", "--allow-empty", "-m", "moved")
	check(true, false)
	check(true, true)
}

func TestRunDepsBehindFollowsDaemonBuild(t *testing.T) {
	root, base, git := selfHostRepo(t)
	d, p := selfHostDaemon(t, root, base)
	if d.runs.deps.Behind == nil {
		t.Fatal("run deps have no Behind")
	}
	ctx := context.Background()
	if d.runs.deps.Behind(ctx, p) {
		t.Fatal("build at main's revision reported behind")
	}
	git("commit", "--allow-empty", "-m", "landed")
	if !d.runs.deps.Behind(ctx, p) {
		t.Fatal("build not reported behind after a commit landed on main")
	}
	d.cfg.BuildID = "dev"
	if d.runs.deps.Behind(ctx, p) {
		t.Fatal("a build ID that is not a commit reported behind")
	}
}

func TestBaseBranchIsTheMainCheckoutsCurrentBranch(t *testing.T) {
	root, base, git := selfHostRepo(t)
	d, p := selfHostDaemon(t, root, base)
	git("checkout", "-b", "trunk")
	git("commit", "--allow-empty", "-m", "trunk ahead")
	if self, behind := d.projectBuild(context.Background(), p); !self || !behind {
		t.Fatalf("trunk build state = (%v, %v), want (true, true)", self, behind)
	}
	git("checkout", "main")
	if self, behind := d.projectBuild(context.Background(), p); !self || behind {
		t.Fatalf("main build state = (%v, %v), want (true, false)", self, behind)
	}
}

func TestNoBaseBranchIsNotBehind(t *testing.T) {
	for _, name := range []string{"detached", "unborn", "deleted-main"} {
		t.Run(name, func(t *testing.T) {
			root, base, git := selfHostRepo(t)
			git("commit", "--allow-empty", "-m", "ahead")
			wantSelf, wantBehind := true, false
			switch name {
			case "detached":
				git("checkout", "--detach")
			case "unborn":
				root = t.TempDir()
				cmd := exec.Command("git", "-C", root, "init", "-b", "main")
				if out, err := cmd.CombinedOutput(); err != nil {
					t.Fatalf("init: %s: %v", out, err)
				}
				wantSelf = false
			case "deleted-main":
				git("checkout", "-b", "trunk")
				git("branch", "-D", "main")
				wantBehind = true
			}
			d, p := selfHostDaemon(t, root, base)
			if self, behind := d.projectBuild(context.Background(), p); self != wantSelf || behind != wantBehind {
				t.Fatalf("build state = (%v, %v), want (%v, %v)", self, behind, wantSelf, wantBehind)
			}
		})
	}
}

func TestSnapshotAndStatusAgreeAfterTheCacheHits(t *testing.T) {
	root, base, git := selfHostRepo(t)
	git("checkout", "-b", "trunk")
	git("commit", "--allow-empty", "-m", "ahead")
	d, p := selfHostDaemon(t, root, base)
	calls := countingGit(t, d)
	d.projectBuild(context.Background(), p)
	for range 2 {
		before := len(calls())
		status, err := d.status(context.Background(), StatusParams{})
		if err != nil {
			t.Fatal(err)
		}
		if got := status.Projects[0]; !got.SelfHost || !got.BehindMain {
			t.Fatalf("status build state = (%v, %v), want (true, true)", got.SelfHost, got.BehindMain)
		}
		if got := len(calls()) - before; got != 1 {
			t.Fatalf("warm status git calls = %d, want 1", got)
		}
		before = len(calls())
		snap, err := d.snapshot(context.Background(), SnapshotParams{Project: p.Name})
		if err != nil {
			t.Fatal(err)
		}
		if !snap.SelfHost || !snap.BehindMain {
			t.Fatalf("snapshot build state = (%v, %v), want (true, true)", snap.SelfHost, snap.BehindMain)
		}
		if got := len(calls()) - before; got != 1 {
			t.Fatalf("warm snapshot git calls = %d, want 1", got)
		}
	}
}

func TestEngineSliceFiles(t *testing.T) {
	for _, tc := range []struct {
		heading, body string
		want          bool
	}{
		{"Files", "- `internal/engine/x.go:2-9`", true},
		{"Files", "- `./internal/daemon/x.go`", true},
		{"Files", "- `cmd/ork/main.go`", true},
		{"Files", "- `internal/engineer/x.go`", false},
		{"Files", "- `docs/internal/daemon/x.md`", false},
		{"Implement", "Change `internal/daemon/x.go`", false},
		{"Files", "- `docs/design.md`", false},
	} {
		detail := &slicercli.Detail{Slice: &slicercli.Spec{Sections: []slicercli.Section{{Heading: tc.heading, Body: tc.body}}}}
		if got := EngineSlice(detail); got != tc.want {
			t.Errorf("%+v: %v", tc, got)
		}
	}
	if EngineSlice(nil) || EngineSlice(&slicercli.Detail{}) {
		t.Fatal("missing spec matched")
	}
}

// RunBuild is the one build step of the CLI's restart --rebuild and the daemon's
// own rebuild: it keeps the last twenty lines of a failure and says why it failed.
func TestRunBuild(t *testing.T) {
	dir := t.TempDir()
	if err := RunBuild(context.Background(), dir, "true"); err != nil {
		t.Fatalf("a build that exits 0: %v", err)
	}
	err := RunBuild(context.Background(), dir, "i=1; while [ $i -le 30 ]; do echo line$i; i=$((i+1)); done; exit 3")
	if err == nil || err.Reason != "exit 3" || len(err.Lines) != BuildTailLines || err.Lines[0] != "line11" || err.Lines[BuildTailLines-1] != "line30" {
		t.Fatalf("a failed build: %+v", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := RunBuild(ctx, dir, "true"); err == nil || err.Reason != "cancelled" {
		t.Fatalf("a cancelled build: %+v", err)
	}
}

// S431 (*proposed*; adj 464, adj 465): the daemon of a self-host project that
// opted in drains, builds and restarts itself after a landing.

// rebuildFake stands for the build command and for the start of the successor.
type rebuildFake struct {
	mu       sync.Mutex
	builds   int
	prepares int
	starts   int
	fail     *BuildError
	built    string // the revision the built executable holds; rebuildNew unless a test sets it

	hold    *engine.Hold // the daemon's hold; each build step notes whether it is set
	heldAt  []string     // the build steps that ran while the hold was set (S777)
	gate    chan struct{}
	entered chan struct{}
	once    sync.Once
}

// note records a build step that ran while the hold was set. The caller holds mu.
func (f *rebuildFake) note(step string) {
	if f.hold.Held() {
		f.heldAt = append(f.heldAt, step)
	}
}

// blockBuild makes the build wait until releaseBuild, so a test looks at the
// daemon while the build runs. The build ends with the test at the latest.
func (f *rebuildFake) blockBuild(t *testing.T) {
	t.Helper()
	f.mu.Lock()
	f.gate, f.entered = make(chan struct{}), make(chan struct{})
	f.mu.Unlock()
	t.Cleanup(f.releaseBuild)
}

func (f *rebuildFake) releaseBuild() {
	f.mu.Lock()
	gate := f.gate
	f.mu.Unlock()
	f.once.Do(func() { close(gate) })
}

func (f *rebuildFake) waitBuilding(t *testing.T) {
	t.Helper()
	select {
	case <-f.entered:
	case <-time.After(testWait):
		t.Fatal("the build never started")
	}
}

// heldSteps is the build steps that ran with the hold set.
func (f *rebuildFake) heldSteps() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.heldAt...)
}

func (f *rebuildFake) revision(context.Context) (string, string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.note("revision")
	return f.built, "/fake/bin/ork", nil
}

func (f *rebuildFake) build(ctx context.Context, _ registry.Project) *BuildError {
	f.mu.Lock()
	f.builds++
	f.note("build")
	gate, entered, fail := f.gate, f.entered, f.fail
	f.mu.Unlock()
	if gate != nil {
		close(entered)
		select {
		case <-gate:
		case <-ctx.Done():
		}
	}
	return fail
}

func (f *rebuildFake) prepare(context.Context) (func(context.Context) error, error) {
	f.mu.Lock()
	f.prepares++
	f.note("prepare")
	f.mu.Unlock()
	return func(context.Context) error {
		f.mu.Lock()
		defer f.mu.Unlock()
		f.starts++
		return nil
	}, nil
}

func (f *rebuildFake) counts() (builds, starts int) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.builds, f.starts
}

var (
	rebuildOld = strings.Repeat("a", 40) // the daemon's build
	rebuildNew = strings.Repeat("b", 40) // main after a landing
)

// rebuildDaemon is a daemon whose project p is self-host, has a build command
// and is behind main: a landing has moved main past the daemon's build.
func rebuildDaemon(t *testing.T, autoRebuild bool, runner roundRunner) (*Daemon, *runrec.Store, registry.Project, *rebuildFake) {
	t.Helper()
	return rebuildDaemonIn(t, t.TempDir(), autoRebuild, runner)
}

// rebuildDaemonIn is rebuildDaemon with its own root directory and extra routes,
// so a test can name the project's path (root/p) in a git route. The extra routes
// go before the catch-all git route, which answers with empty output.
func rebuildDaemonIn(t *testing.T, root string, autoRebuild bool, runner roundRunner, routes ...clitest.Route) (*Daemon, *runrec.Store, registry.Project, *rebuildFake) {
	t.Helper()
	pp := filepath.Join(root, "p")
	d, store, p := runDaemonIn(t, root, runner, append([]clitest.Route{{Tool: "git", Args: []string{"-C", pp, "rev-parse", "HEAD", "--symbolic-full-name", "HEAD"}, Stdout: rebuildNew + " refs/heads/main\n"}}, routes...)...)
	f, err := registry.Load(d.cfg.RegistryPath)
	if err != nil {
		t.Fatal(err)
	}
	f.Projects[0].AutoRebuild, f.Projects[0].BuildCommand = autoRebuild, "make build"
	if err := registry.Save(d.cfg.RegistryPath, f); err != nil {
		t.Fatal(err)
	}
	p = f.Projects[0]
	fake := &rebuildFake{built: rebuildNew, hold: d.runs.deps.Hold}
	d.cfg.BuildID = rebuildOld + "+modified=false"
	d.cfg.Rebuild = RebuildConfig{Build: fake.build, Prepare: fake.prepare, Revision: fake.revision, Poll: 5 * time.Millisecond}
	d.runs.deps.Check = func(context.Context, string, string, time.Duration) (engine.CheckOutput, error) {
		return engine.CheckOutput{OK: true}, nil
	}
	return d, store, p, fake
}

// pausedRun stores a run that rests at an error pause in implement and loads its
// engine, as a recovered run is. run.retry then starts its implementer.
func pausedRun(t *testing.T, d *Daemon, store *runrec.Store, p registry.Project, id string) {
	t.Helper()
	pausedRunIn(t, d, store, p, id, runrec.StateImplement, "claude")
}

// pausedLandRun is pausedRun for a run whose pause is in the landing: run.retry
// starts its landing, which first waits for the project's landing slot (S784).
func pausedLandRun(t *testing.T, d *Daemon, store *runrec.Store, p registry.Project, id string) {
	t.Helper()
	pausedRunIn(t, d, store, p, id, runrec.StateLand, "claude")
}

// pausedRunIn stores the paused run; its implementer runs on the vendor implementer.
func pausedRunIn(t *testing.T, d *Daemon, store *runrec.Store, p registry.Project, id, state, implementer string) {
	t.Helper()
	lineup := map[string][]runrec.LineupEntry{}
	for _, role := range []string{engine.RoleImplementer, engine.RoleReviewer, engine.RoleGate} {
		lineup[role] = []runrec.LineupEntry{{Vendor: "claude", Model: "sonnet"}}
	}
	lineup[engine.RoleImplementer] = []runrec.LineupEntry{{Vendor: implementer, Model: "sonnet"}}
	r, err := store.Create(runrec.Record{
		ID: id, Project: p.Name, Item: "S1", Worktree: filepath.Join(p.Path, ".worktrees", "S1"),
		State: runrec.StatePaused, Round: 1, Lineup: lineup,
		Pending: &runrec.Pending{Kind: runrec.PendingError, State: state, Role: engine.RoleImplementer, Round: 1, Reason: "bad report"},
	})
	if err != nil {
		t.Fatal(err)
	}
	d.runs.mu.Lock()
	d.runs.runs[id] = &managedRun{engine: engine.Load(d.runDeps(p), p, r)}
	d.runs.mu.Unlock()
}

// queuedRun stores a queued run and loads its engine, as a recovered run is. It
// starts when startQueuedAfterLand finds room and no pending restart (S1638).
func queuedRun(t *testing.T, d *Daemon, store *runrec.Store, p registry.Project, id string) {
	t.Helper()
	lineup := map[string][]runrec.LineupEntry{}
	for _, role := range []string{engine.RoleImplementer, engine.RoleReviewer, engine.RoleGate} {
		lineup[role] = []runrec.LineupEntry{{Vendor: "claude", Model: "sonnet"}}
	}
	r, err := store.Create(runrec.Record{
		ID: id, Project: p.Name, Item: "S2", Worktree: filepath.Join(p.Path, ".worktrees", "S2"),
		State: runrec.StateQueued, Lineup: lineup,
	})
	if err != nil {
		t.Fatal(err)
	}
	d.runs.mu.Lock()
	d.runs.runs[id] = &managedRun{engine: engine.Load(d.runDeps(p), p, r)}
	d.runs.mu.Unlock()
}

// queuedRoom gives the queued run of queuedRun room under the caps, so only a
// pending restart keeps it queued.
func queuedRoom(t *testing.T, d *Daemon) {
	t.Helper()
	f, err := registry.Load(d.cfg.RegistryPath)
	if err != nil {
		t.Fatal(err)
	}
	f.GlobalCap = 10
	f.Projects[0].Cap = 10
	if err := registry.Save(d.cfg.RegistryPath, f); err != nil {
		t.Fatal(err)
	}
}

// captureExit stands for Run, whose socket path does not fit in a long temp
// directory: it records the request to end the daemon. endLikeRun then does what
// Run's defers do, in their order (TestAutoRebuildRunStartsTheSuccessor runs the
// real Run where the path fits).
func captureExit(d *Daemon) <-chan struct{} {
	exited := make(chan struct{})
	d.rebuild.mu.Lock()
	d.rebuild.stop = func() { close(exited) }
	d.rebuild.mu.Unlock()
	return exited
}

func endLikeRun(d *Daemon) {
	d.closeRuns()
	d.startSuccessor()
}

func neverExited(t *testing.T, exited <-chan struct{}, why string) {
	t.Helper()
	select {
	case <-exited:
		t.Fatalf("the daemon was ended: %s", why)
	default:
	}
}

func rebuildOf(t *testing.T, d *Daemon) *RebuildStatus {
	t.Helper()
	out, err := d.status(context.Background(), StatusParams{})
	if err != nil {
		t.Fatal(err)
	}
	return out.Projects[0].Rebuild
}

func engineRunWait(d *Daemon, id string) string {
	for _, r := range d.engineRuns("p") {
		if r.ID == id {
			return r.Wait
		}
	}
	return ""
}

// blockingFirstRunner records each role start and blocks the first one until
// release is closed. entered is closed when the first starts; ctxs holds the
// context of each start.
type blockingFirstRunner struct {
	mu      sync.Mutex
	started []string
	ctxs    []context.Context
	entered chan struct{}
	release chan struct{}
	once    sync.Once
}

// newBlockingFirstRunner's first role also ends when the test does, so a test
// that fails early does not hang in its cleanup.
func newBlockingFirstRunner(t *testing.T) *blockingFirstRunner {
	b := &blockingFirstRunner{entered: make(chan struct{}), release: make(chan struct{})}
	t.Cleanup(b.open)
	return b
}

// open ends the first role's wait.
func (b *blockingFirstRunner) open() { b.once.Do(func() { close(b.release) }) }

func (b *blockingFirstRunner) waitEntered(t *testing.T) {
	t.Helper()
	select {
	case <-b.entered:
	case <-time.After(testWait):
		t.Fatal("the first role never started")
	}
}

func (b *blockingFirstRunner) run(ctx context.Context, r engine.Request) (engine.Result, error) {
	b.mu.Lock()
	b.started = append(b.started, r.RunID+" "+r.Role)
	b.ctxs = append(b.ctxs, ctx)
	first := len(b.started) == 1
	b.mu.Unlock()
	if first {
		close(b.entered)
		select {
		case <-b.release:
		case <-ctx.Done():
			return engine.Result{}, ctx.Err()
		}
	}
	return retryRunner(ctx, r)
}

func (b *blockingFirstRunner) starts() []string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return append([]string(nil), b.started...)
}

// roleGates holds the implementer of each named run until the test opens its
// gate; every other role runs as retryRunner runs it.
type roleGates struct {
	mu      sync.Mutex
	gates   map[string]chan struct{}
	started []string
}

func newRoleGates(t *testing.T, runs ...string) *roleGates {
	g := &roleGates{gates: map[string]chan struct{}{}}
	for _, id := range runs {
		g.gates[id] = make(chan struct{})
	}
	t.Cleanup(g.openAll)
	return g
}

func (g *roleGates) run(ctx context.Context, r engine.Request) (engine.Result, error) {
	if r.Role == engine.RoleImplementer {
		g.mu.Lock()
		g.started = append(g.started, r.RunID+" "+r.Role)
		gate, gated := g.gates[r.RunID]
		g.mu.Unlock()
		if gated {
			select {
			case <-gate:
			case <-ctx.Done():
				return engine.Result{}, ctx.Err()
			}
		}
	}
	return retryRunner(ctx, r)
}

// open lets the implementer of run id finish.
func (g *roleGates) open(id string) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if gate, ok := g.gates[id]; ok {
		close(gate)
		delete(g.gates, id)
	}
}

func (g *roleGates) openAll() {
	g.mu.Lock()
	defer g.mu.Unlock()
	for id, gate := range g.gates {
		close(gate)
		delete(g.gates, id)
	}
}

func (g *roleGates) starts() []string {
	g.mu.Lock()
	defer g.mu.Unlock()
	return append([]string(nil), g.started...)
}

func TestAutoRebuildDrainsThenRestarts(t *testing.T) {
	roles := newBlockingFirstRunner(t)
	d, store, p, fake := rebuildDaemon(t, true, roles.run)
	exited := captureExit(d)
	pausedRun(t, d, store, p, "r1")
	pausedRun(t, d, store, p, "r2")
	request(t, d, "run.retry", `{"run":"r1","no_wait":true}`)
	roles.waitEntered(t)

	// A landing leaves the daemon behind main: it builds while the role runs.
	fake.blockBuild(t)
	d.checkRebuild()
	fake.waitBuilding(t)
	if builds, starts := fake.counts(); builds != 1 || starts != 0 {
		t.Fatalf("while a role runs: %d builds and %d restarts, want 1 and 0", builds, starts)
	}
	// The build ends: the drain waits for the role.
	fake.releaseBuild()
	waitFor(t, "the drain names the running role", func() bool {
		r := rebuildOf(t, d)
		return r != nil && r.Message == "rebuild pending: waiting for 1 role"
	})
	// No new role starts meanwhile: r2's start waits, and says why.
	request(t, d, "run.retry", `{"run":"r2","no_wait":true}`)
	waitFor(t, "r2's role start is held", func() bool { return engineRunWait(d, "r2") == engine.HoldReason })
	if builds, starts := fake.counts(); builds != 1 || starts != 0 {
		t.Fatalf("under a running role: %d builds and %d restarts, want 1 and 0", builds, starts)
	}
	neverExited(t, exited, "under a running role")

	// The role finishes; the runs are held at their next role start; then the
	// daemon ends with its successor to start once, with no second build.
	roles.open()
	select {
	case <-exited:
	case <-time.After(testWait):
		t.Fatal("the daemon did not end for the rebuild")
	}
	d.runs.mu.Lock()
	closed := d.runs.closed
	d.runs.mu.Unlock()
	if !closed {
		t.Fatal("admission was left open as the daemon ended")
	}
	endLikeRun(d)
	if builds, starts := fake.counts(); builds != 1 || starts != 1 {
		t.Fatalf("after the drain: %d builds and %d restarts, want 1 and 1", builds, starts)
	}
	if got := roles.starts(); !reflect.DeepEqual(got, []string{"r1 implementer"}) {
		t.Fatalf("roles started: %v, want only r1's implementer, which was running", got)
	}
	r1, err := store.Open("r1")
	if err != nil {
		t.Fatal(err)
	}
	if first := r1.Snapshot().Roles[0]; first.Exit != string(engine.ExitOK) || first.EndedAt.IsZero() {
		t.Fatalf("the running role was cut short: %+v", first)
	}
}

func TestManualDrainRestartsAfterRunningRoles(t *testing.T) {
	roles := newBlockingFirstRunner(t)
	d, store, p, fake := rebuildDaemon(t, false, roles.run)
	exited := captureExit(d)
	pausedRun(t, d, store, p, "r1")
	pausedRun(t, d, store, p, "r2")
	request(t, d, "run.retry", `{"run":"r1","no_wait":true}`)
	roles.waitEntered(t)
	fake.blockBuild(t)
	v, err := d.handle(context.Background(), "daemon.drain", nil)
	if err != nil || !strings.Contains(fmt.Sprintf("%+v", v), "Started:true") {
		t.Fatalf("manual drain did not start: %+v %v", v, err)
	}
	fake.waitBuilding(t)
	v, err = d.handle(context.Background(), "daemon.drain", nil)
	if err != nil || !strings.Contains(fmt.Sprintf("%+v", v), "Started:false Message:rebuild pending: building") {
		t.Fatalf("active drain: %+v %v", v, err)
	}
	request(t, d, "run.retry", `{"run":"r2","no_wait":true}`)
	waitFor(t, "held role", func() bool { return engineRunWait(d, "r2") == engine.HoldReason })
	fake.releaseBuild()
	waitFor(t, "waiting for role", func() bool {
		r := rebuildOf(t, d)
		return r != nil && r.Message == "rebuild pending: waiting for 1 role"
	})
	neverExited(t, exited, "role still running")
	roles.open()
	select {
	case <-exited:
	case <-time.After(testWait):
		t.Fatal("daemon did not exit")
	}
	endLikeRun(d)
	if _, starts := fake.counts(); starts != 1 {
		t.Fatalf("successors: %d", starts)
	}
	r, err := store.Open("r1")
	if err != nil || r.Snapshot().Roles[0].Exit != string(engine.ExitOK) {
		t.Fatalf("role did not finish: %v", err)
	}
}

func TestManualDrainRefusals(t *testing.T) {
	for _, tc := range []struct{ name, want string }{{"missing", "self-host"}, {"build", "ork projects set p --build"}, {"current", "daemon is current; nothing to rebuild"}} {
		t.Run(tc.name, func(t *testing.T) {
			d, _, _, _ := rebuildDaemon(t, false, nil)
			f, err := registry.Load(d.cfg.RegistryPath)
			if err != nil {
				t.Fatal(err)
			}
			switch tc.name {
			case "missing":
				f.Projects = nil
			case "build":
				f.Projects[0].BuildCommand = ""
			case "current":
				d.cfg.BuildID = rebuildNew
			}
			if err := registry.Save(d.cfg.RegistryPath, f); err != nil {
				t.Fatal(err)
			}
			_, err = d.handle(context.Background(), "daemon.drain", nil)
			e, ok := err.(*ipc.Error)
			if !ok || e.Code != "drain_refused" || !strings.Contains(e.Message, tc.want) {
				t.Fatalf("refusal = %v, want drain_refused containing %q", err, tc.want)
			}
		})
	}
}

func TestStopDaemonTreatsAHeldRunAsIdle(t *testing.T) {
	for _, check := range []string{"stop", "marker", "status", "snapshot"} {
		t.Run(check, func(t *testing.T) {
			d, store, p, _ := rebuildDaemon(t, false, retryRunner)
			pausedRun(t, d, store, p, "held")
			d.runs.deps.Hold.Set(true)
			request(t, d, "run.retry", `{"run":"held","no_wait":true}`)
			waitFor(t, "held start", func() bool { return engineRunWait(d, "held") == engine.HoldReason })
			switch check {
			case "status":
				v, err := d.status(context.Background(), StatusParams{})
				if err != nil || v.RolesRunning {
					t.Fatalf("status roles running: %v, %v", v, err)
				}
			case "snapshot":
				v, err := d.snapshot(context.Background(), SnapshotParams{Project: p.Name})
				if err != nil || v.RolesRunning {
					t.Fatalf("snapshot roles running: %v, %v", v, err)
				}
			default:
				_, err := d.stopDaemon(StopParams{})
				if err != nil {
					t.Fatalf("stop held run: %v", err)
				}
				if check == "marker" {
					r, err := store.Open("held")
					if err != nil || !r.Snapshot().RebuildResume {
						t.Fatalf("resume marker missing: %v", err)
					}
				}
			}
		})
	}
}

// S1638 (owner decision 2026-12-09, *proposed*): the hold is set when the drain
// starts, before the build, so no role starts while the build runs. The running
// role flushes, and the daemon ends once, with one build.
func TestAutoRebuildHoldsRoleStartsDuringTheBuild(t *testing.T) {
	roles := newBlockingFirstRunner(t)
	d, store, p, fake := rebuildDaemon(t, true, roles.run)
	exited := captureExit(d)
	pausedRun(t, d, store, p, "r1")
	pausedRun(t, d, store, p, "r2")
	request(t, d, "run.retry", `{"run":"r1","no_wait":true}`)
	roles.waitEntered(t)

	fake.blockBuild(t)
	d.checkRebuild()
	fake.waitBuilding(t)
	if builds, _ := fake.counts(); builds != 1 {
		t.Fatalf("builds = %d while a role runs, want 1", builds)
	}
	if !d.runs.deps.Hold.Held() {
		t.Fatal("the hold is not set while the build runs")
	}
	if r := rebuildOf(t, d); r == nil || r.State != RebuildBuilding || r.Message != "rebuild pending: building" {
		t.Fatalf("status during the build: %+v", r)
	}
	// A run retried now waits at the hold, and says why.
	request(t, d, "run.retry", `{"run":"r2","no_wait":true}`)
	waitFor(t, "r2's role start is held during the build", func() bool { return engineRunWait(d, "r2") == engine.HoldReason })
	if got := roles.starts(); !reflect.DeepEqual(got, []string{"r1 implementer"}) {
		t.Fatalf("roles started: %v, want only r1's implementer", got)
	}
	neverExited(t, exited, "during the build")

	fake.releaseBuild()
	roles.open()
	select {
	case <-exited:
	case <-time.After(testWait):
		t.Fatal("the daemon did not end for the rebuild")
	}
	endLikeRun(d)
	if builds, starts := fake.counts(); builds != 1 || starts != 1 {
		t.Fatalf("after the drain: %d builds and %d restarts, want 1 and 1", builds, starts)
	}
	if got := roles.starts(); !reflect.DeepEqual(got, []string{"r1 implementer"}) {
		t.Fatalf("roles started: %v, want only r1's implementer", got)
	}
	// Every build step ran with the hold set.
	if got := fake.heldSteps(); !reflect.DeepEqual(got, []string{"build", "prepare", "revision"}) {
		t.Fatalf("build steps that ran with the hold set: %v, want all three", got)
	}
}

// Once the build has succeeded and the executable is validated, the hold is
// still set (S1638): a run retried then waits for the rebuild, and status names
// the role that runs.
func TestAutoRebuildHoldsRoleStartsAfterTheBuild(t *testing.T) {
	roles := newBlockingFirstRunner(t)
	d, store, p, fake := rebuildDaemon(t, true, roles.run)
	captureExit(d)
	pausedRun(t, d, store, p, "r1")
	pausedRun(t, d, store, p, "r2")
	request(t, d, "run.retry", `{"run":"r1","no_wait":true}`)
	roles.waitEntered(t)

	fake.blockBuild(t)
	d.checkRebuild()
	fake.waitBuilding(t)
	fake.releaseBuild()
	// The hold was set before the build, so wait for the drain state that follows
	// the prepare and the revision check.
	waitFor(t, "the build is done", func() bool {
		r := rebuildOf(t, d)
		return r != nil && r.State == RebuildDraining
	})
	if !d.runs.deps.Hold.Held() {
		t.Fatal("the hold is not set after the build")
	}
	// The build, the prepare and the revision check are done.
	fake.mu.Lock()
	prepares := fake.prepares
	fake.mu.Unlock()
	if builds, _ := fake.counts(); builds != 1 || prepares != 1 {
		t.Fatalf("%d builds and %d prepares when the hold was set, want 1 and 1", builds, prepares)
	}
	waitFor(t, "status names the running role", func() bool {
		r := rebuildOf(t, d)
		return r != nil && r.State == RebuildDraining && r.Message == "rebuild pending: waiting for 1 role"
	})
	request(t, d, "run.retry", `{"run":"r2","no_wait":true}`)
	waitFor(t, "r2's role start is held", func() bool { return engineRunWait(d, "r2") == engine.HoldReason })
	if got := roles.starts(); !reflect.DeepEqual(got, []string{"r1 implementer"}) {
		t.Fatalf("roles started: %v, want only r1's implementer", got)
	}
	roles.open()
}

// S1365 (adj 997 selfhost.rebuild-drain-limit = both): a drain holds role starts
// for at most the hold limit. Then it releases the hold, so a held start goes on
// with the current build, status says so, and the daemon restarts at the first
// moment no role runs.
func TestAutoRebuildReleasesTheHoldAfterTheLimit(t *testing.T) {
	roles := newBlockingFirstRunner(t)
	d, store, p, fake := rebuildDaemon(t, true, roles.run)
	exited := captureExit(d)
	pausedRun(t, d, store, p, "r1")
	pausedRun(t, d, store, p, "r2")
	request(t, d, "run.retry", `{"run":"r1","no_wait":true}`)
	roles.waitEntered(t)

	d.cfg.Rebuild.HoldLimit = 200 * time.Millisecond
	fake.blockBuild(t)
	d.checkRebuild()
	fake.waitBuilding(t)
	fake.releaseBuild()
	waitFor(t, "the hold is set", func() bool { return d.runs.deps.Hold.Held() })
	request(t, d, "run.retry", `{"run":"r2","no_wait":true}`)
	waitFor(t, "r2's role start is held", func() bool { return engineRunWait(d, "r2") == engine.HoldReason })

	// The limit passes while r1's role still runs: the hold is released and r2's
	// role starts on the current build.
	waitFor(t, "the hold is released", func() bool { return !d.runs.deps.Hold.Held() })
	waitFor(t, "r2's role starts after the release", func() bool {
		return slices.Contains(roles.starts(), "r2 implementer")
	})
	waitFor(t, "status says the hold is released", func() bool {
		r := rebuildOf(t, d)
		return r != nil && r.State == RebuildReleased && r.Message == "rebuild pending: hold released; restarts when no role runs"
	})
	neverExited(t, exited, "while r1's role still runs")

	// r1's role ends: the daemon restarts once no role runs, with one build.
	roles.open()
	select {
	case <-exited:
	case <-time.After(testWait):
		t.Fatal("the daemon did not end once no role ran")
	}
	endLikeRun(d)
	if builds, starts := fake.counts(); builds != 1 || starts != 1 {
		t.Fatalf("after the drain: %d builds and %d restarts, want 1 and 1", builds, starts)
	}
}

// S2192 (adj 1436, selfhost.rebuild-hold-again = hold-again): after the hold limit
// releases the hold, the drain sets it again once a limit has passed and releases
// it again after the next limit. The daemon ends once, with one build. The release
// is seen on a poll, so the checks allow half a limit.
func TestAutoRebuildHoldsAgainAfterTheRelease(t *testing.T) {
	roles := newBlockingFirstRunner(t)
	d, store, p, fake := rebuildDaemon(t, true, roles.run)
	exited := captureExit(d)
	pausedRun(t, d, store, p, "r1")
	pausedRun(t, d, store, p, "r2")
	request(t, d, "run.retry", `{"run":"r1","no_wait":true}`)
	roles.waitEntered(t)

	limit := 200 * time.Millisecond
	d.cfg.Rebuild.HoldLimit = limit
	fake.blockBuild(t)
	d.checkRebuild()
	fake.waitBuilding(t)
	fake.releaseBuild()
	waitFor(t, "the hold is set", func() bool { return d.runs.deps.Hold.Held() })
	request(t, d, "run.retry", `{"run":"r2","no_wait":true}`)
	waitFor(t, "r2's role start is held", func() bool { return engineRunWait(d, "r2") == engine.HoldReason })

	// r1's cloud role runs past the limit: the hold is released, then set again
	// after a limit, then released again after the next limit.
	waitFor(t, "the hold is released", func() bool { return !d.runs.deps.Hold.Held() })
	released := time.Now()
	waitFor(t, "the hold is set again", func() bool { return d.runs.deps.Hold.Held() })
	if got := time.Since(released); got < limit/2 {
		t.Fatalf("the hold was set again %v after its release, want about a limit (%v)", got, limit)
	}
	waitFor(t, "status says the drain waits again", func() bool {
		r := rebuildOf(t, d)
		return r != nil && r.State == RebuildDraining
	})
	set := time.Now()
	waitFor(t, "the hold is released again", func() bool { return !d.runs.deps.Hold.Held() })
	if got := time.Since(set); got < limit/2 {
		t.Fatalf("the hold was released again %v after it was set, want about a limit (%v)", got, limit)
	}
	neverExited(t, exited, "while r1's role still runs")

	// r1's role ends: the daemon restarts once, with one build.
	roles.open()
	select {
	case <-exited:
	case <-time.After(testWait):
		t.Fatal("the daemon did not end once no role ran")
	}
	endLikeRun(d)
	if builds, starts := fake.counts(); builds != 1 || starts != 1 {
		t.Fatalf("after the drain: %d builds and %d restarts, want 1 and 1", builds, starts)
	}
}

// S2192 (adj 1436): while an implementer of a local vendor runs, the drain does
// not set the hold again. When that role ends and a cloud role still runs, the
// drain sets it again.
func TestAutoRebuildDoesNotHoldAgainWhileALocalImplementerRuns(t *testing.T) {
	gates := newRoleGates(t, "local", "cloud")
	d, store, p, fake := rebuildDaemon(t, true, gates.run)
	exited := captureExit(d)
	pausedRunIn(t, d, store, p, "local", runrec.StateImplement, "claude-local")
	pausedRun(t, d, store, p, "cloud")
	request(t, d, "run.retry", `{"run":"local","no_wait":true}`)
	waitFor(t, "the local implementer starts", func() bool { return slices.Contains(gates.starts(), "local implementer") })

	limit := 200 * time.Millisecond
	d.cfg.Rebuild.HoldLimit = limit
	fake.blockBuild(t)
	d.checkRebuild()
	fake.waitBuilding(t)
	fake.releaseBuild()
	waitFor(t, "the hold is set", func() bool { return d.runs.deps.Hold.Held() })
	waitFor(t, "the hold is released", func() bool { return !d.runs.deps.Hold.Held() })
	released := time.Now()

	// The local implementer runs for three limits: the hold stays released.
	for time.Since(released) < 3*limit {
		if d.runs.deps.Hold.Held() {
			t.Fatalf("the hold was set again %v after its release, while the local implementer runs", time.Since(released))
		}
		time.Sleep(5 * time.Millisecond)
	}
	neverExited(t, exited, "while the local implementer runs")

	// A cloud role starts while the local one runs, then the local one ends: the
	// hold is set again, and the daemon does not end while the cloud role runs.
	request(t, d, "run.retry", `{"run":"cloud","no_wait":true}`)
	waitFor(t, "the cloud implementer starts", func() bool { return slices.Contains(gates.starts(), "cloud implementer") })
	gates.open("local")
	waitFor(t, "the hold is set again", func() bool { return d.runs.deps.Hold.Held() })
	neverExited(t, exited, "while the cloud role runs")

	gates.open("cloud")
	select {
	case <-exited:
	case <-time.After(testWait):
		t.Fatal("the daemon did not end once no role ran")
	}
	endLikeRun(d)
	if builds, starts := fake.counts(); builds != 1 || starts != 1 {
		t.Fatalf("after the drain: %d builds and %d restarts, want 1 and 1", builds, starts)
	}
}

// S2192 (adj 1436): when the run records cannot be read, the drain does not set
// the hold again, however long the release lasts. Once they can be read, it does.
func TestAutoRebuildDoesNotHoldAgainWhileTheRecordsCannotBeRead(t *testing.T) {
	roles := newBlockingFirstRunner(t)
	d, store, p, fake := rebuildDaemon(t, true, roles.run)
	exited := captureExit(d)
	pausedRun(t, d, store, p, "r1")
	request(t, d, "run.retry", `{"run":"r1","no_wait":true}`)
	roles.waitEntered(t)

	limit := 200 * time.Millisecond
	d.cfg.Rebuild.HoldLimit = limit
	fake.blockBuild(t)
	d.checkRebuild()
	fake.waitBuilding(t)
	fake.releaseBuild()
	waitFor(t, "the hold is set", func() bool { return d.runs.deps.Hold.Held() })
	waitFor(t, "the hold is released", func() bool { return !d.runs.deps.Hold.Held() })
	released := time.Now()

	// A record that cannot be read stands for a run the drain cannot judge.
	bad := store.RunDir("unreadable")
	if err := os.MkdirAll(bad, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(bad, "run.json"), []byte("{"), 0o644); err != nil {
		t.Fatal(err)
	}
	for time.Since(released) < 3*limit {
		if d.runs.deps.Hold.Held() {
			t.Fatalf("the hold was set again %v after its release, while a record cannot be read", time.Since(released))
		}
		time.Sleep(5 * time.Millisecond)
	}

	// The record is readable again: the hold is set again, and the daemon ends
	// once r1's role ends.
	if err := os.RemoveAll(bad); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "the hold is set again", func() bool { return d.runs.deps.Hold.Held() })
	roles.open()
	select {
	case <-exited:
	case <-time.After(testWait):
		t.Fatal("the daemon did not end once no role ran")
	}
	endLikeRun(d)
	if builds, starts := fake.counts(); builds != 1 || starts != 1 {
		t.Fatalf("after the drain: %d builds and %d restarts, want 1 and 1", builds, starts)
	}
}

// S2192 (adj 1436): the local-role check counts only the runs that have a role
// now. A stopped or paused run can keep an unended role record from a role that
// did not end, and it must not turn the hold off for good.
func TestLocalImplementerRunsCountsOnlyRunsWithARole(t *testing.T) {
	for _, tc := range []struct {
		name, state, role string
		want              bool
	}{
		{"a stopped run", runrec.StateStopped, engine.RoleImplementer, false},
		{"a paused run", runrec.StatePaused, engine.RoleImplementer, false},
		{"a live implementer", runrec.StateImplement, engine.RoleImplementer, true},
		{"a live split part", runrec.StateImplement, engine.RolePart, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			d, store, p, _ := rebuildDaemon(t, true, nil)
			if _, err := store.Create(runrec.Record{
				ID: "run", Project: p.Name, Item: "S1", State: tc.state,
				Roles: []runrec.RoleRecord{{Role: tc.role, Round: 1, Vendor: "claude-local", Model: "qwen3.8-27b", StartedAt: time.Now()}},
			}); err != nil {
				t.Fatal(err)
			}
			d.runs.mu.Lock()
			got, readable := d.localImplementerRunsLocked()
			d.runs.mu.Unlock()
			if !readable || got != tc.want {
				t.Fatalf("running = %v (readable %v), want %v", got, readable, tc.want)
			}
		})
	}
}

// S1638: the hold limit release starts the queue at once. Only r1's role runs,
// so no job end wakes the queue: the release itself must. The queued run waited
// with the hold set until then.
func TestAutoRebuildHoldLimitReleaseStartsTheQueue(t *testing.T) {
	roles := newBlockingFirstRunner(t)
	d, store, p, _ := rebuildDaemon(t, true, roles.run)
	captureExit(d)
	pausedRun(t, d, store, p, "r1")
	queuedRun(t, d, store, p, "q1")
	queuedRoom(t, d)
	request(t, d, "run.retry", `{"run":"r1","no_wait":true}`)
	roles.waitEntered(t)

	d.cfg.Rebuild.HoldLimit = 300 * time.Millisecond
	d.checkRebuild()
	waitFor(t, "the drain holds", func() bool {
		r := rebuildOf(t, d)
		return r != nil && r.State == RebuildDraining
	})
	d.startQueuedAfterLand()
	if q1, err := store.Open("q1"); err != nil || q1.Snapshot().State != runrec.StateQueued {
		t.Fatalf("the queued run left the queue under the hold: %v", err)
	}
	waitFor(t, "the queued run starts at the release", func() bool { return slices.Contains(roles.starts(), "q1 implementer") })
	if r := rebuildOf(t, d); r == nil || r.State != RebuildReleased {
		t.Fatalf("status after the release: %+v", r)
	}
	roles.open()
}

// S1365: the default hold limit is adj 997's example value.
func TestRebuildHoldLimitDefault(t *testing.T) {
	if RebuildHoldLimit != 20*time.Minute {
		t.Fatalf("RebuildHoldLimit = %v, want 20m", RebuildHoldLimit)
	}
}

// A build that failed releases the hold it set when the drain started (S1638):
// held starts go on with the current build, and the head is kept so the build is
// not tried again.
func TestAutoRebuildFailedBuildReleasesTheHold(t *testing.T) {
	roles := newBlockingFirstRunner(t)
	d, store, p, fake := rebuildDaemon(t, true, roles.run)
	fake.fail = &BuildError{Reason: "exit 1", Lines: []string{"internal/engine/x.go:1: undefined: y", "make: *** [build] Error 1"}}
	exited := captureExit(d)
	pausedRun(t, d, store, p, "r1")
	pausedRun(t, d, store, p, "r2")
	queuedRun(t, d, store, p, "q1")
	queuedRoom(t, d)
	request(t, d, "run.retry", `{"run":"r1","no_wait":true}`)
	roles.waitEntered(t)
	fake.blockBuild(t)
	d.checkRebuild()
	fake.waitBuilding(t)
	// The hold is set while the build runs: r2's role start waits at it, and the
	// queued run does not start.
	request(t, d, "run.retry", `{"run":"r2","no_wait":true}`)
	waitFor(t, "r2's role start is held", func() bool { return engineRunWait(d, "r2") == engine.HoldReason })
	d.startQueuedAfterLand()
	time.Sleep(50 * time.Millisecond)
	// A started run would leave the queue at once, even if its role waits at the hold.
	if q1, err := store.Open("q1"); err != nil || q1.Snapshot().State != runrec.StateQueued {
		t.Fatalf("the queued run left the queue during the build: %v", err)
	}
	// The role still runs when the build fails.
	fake.releaseBuild()
	waitFor(t, "the failed build is in status", func() bool {
		r := rebuildOf(t, d)
		return r != nil && r.State == RebuildFailed
	})
	r := rebuildOf(t, d)
	if r.Message != "daemon not rebuilt: build failed (exit 1)" || !reflect.DeepEqual(r.Output, fake.fail.Lines) {
		t.Fatalf("status of the failed build: %+v", r)
	}
	// The failure shows in status just before rebuildFail releases the hold.
	waitFor(t, "the hold is released", func() bool { return !d.runs.deps.Hold.Held() })
	// The held start goes on with the current build: r2's role starts.
	waitFor(t, "r2's role starts", func() bool { return slices.Contains(roles.starts(), "r2 implementer") })
	// The queue starts at once, with no landing or job end to wake it.
	waitFor(t, "the queued run starts", func() bool { return slices.Contains(roles.starts(), "q1 implementer") })
	if got := engineRunWait(d, "r2"); got == engine.HoldReason {
		t.Fatalf("r2 waits with %q after the build failed", got)
	}
	roles.open()
	waitState(t, store, "r1", runrec.StateAwaitingApproval)
	waitState(t, store, "r2", runrec.StateAwaitingApproval)
	neverExited(t, exited, "after a failed build")
	if _, starts := fake.counts(); starts != 0 {
		t.Fatalf("a failed build started a successor %d times", starts)
	}
	// Not tried again until main moves: the same commit builds nothing.
	d.checkRebuild()
	if r := rebuildOf(t, d); r == nil || r.State != RebuildFailed {
		t.Fatalf("a second check of the same main left the status at %+v, want the failure kept", r)
	}
	time.Sleep(30 * time.Millisecond)
	if builds, _ := fake.counts(); builds != 1 {
		t.Fatalf("builds = %d after a second check of the same main, want 1", builds)
	}
}

// S1638: a failed build starts the queue at once. Only r1's role runs, so no job
// end wakes the queue: the release itself must.
func TestAutoRebuildFailedBuildStartsTheQueue(t *testing.T) {
	roles := newBlockingFirstRunner(t)
	d, store, p, fake := rebuildDaemon(t, true, roles.run)
	fake.fail = &BuildError{Reason: "exit 1", Lines: []string{"make: *** [build] Error 1"}}
	captureExit(d)
	pausedRun(t, d, store, p, "r1")
	queuedRun(t, d, store, p, "q1")
	queuedRoom(t, d)
	request(t, d, "run.retry", `{"run":"r1","no_wait":true}`)
	roles.waitEntered(t)
	fake.blockBuild(t)
	d.checkRebuild()
	fake.waitBuilding(t)
	d.startQueuedAfterLand()
	if q1, err := store.Open("q1"); err != nil || q1.Snapshot().State != runrec.StateQueued {
		t.Fatalf("the queued run left the queue during the build: %v", err)
	}
	fake.releaseBuild()
	waitFor(t, "the queued run starts", func() bool { return slices.Contains(roles.starts(), "q1 implementer") })
	roles.open()
}

// The build takes the project's landing slot (S777; owner decision 2026-11-30): a
// landing in progress finishes first, and a landing that wants to start waits
// for the build to end.
func TestAutoRebuildWaitsForALandingInProgress(t *testing.T) {
	d, _, p, fake := rebuildDaemon(t, true, nil)
	captureExit(d)
	release, err := d.runs.deps.Landings.Acquire(context.Background(), p.Path)
	if err != nil {
		t.Fatal(err)
	}
	released := false
	t.Cleanup(func() {
		if !released {
			release()
		}
	})
	d.checkRebuild()
	waitFor(t, "status shows the rebuild", func() bool { return rebuildOf(t, d) != nil })
	time.Sleep(50 * time.Millisecond)
	if builds, _ := fake.counts(); builds != 0 {
		t.Fatalf("built %d times while a landing was in progress", builds)
	}
	release()
	released = true
	waitFor(t, "the build after the landing", func() bool { b, _ := fake.counts(); return b == 1 })
}

func TestAutoRebuildBlocksALandingDuringTheBuild(t *testing.T) {
	d, _, p, fake := rebuildDaemon(t, true, nil)
	captureExit(d)
	fake.blockBuild(t)
	d.checkRebuild()
	fake.waitBuilding(t)
	got := make(chan func(), 1)
	go func() {
		rel, err := d.runs.deps.Landings.Acquire(context.Background(), p.Path)
		if err != nil {
			rel = func() {}
		}
		got <- rel
	}()
	select {
	case <-got:
		t.Fatal("a landing started while the build ran")
	case <-time.After(50 * time.Millisecond):
	}
	fake.releaseBuild()
	select {
	case rel := <-got:
		rel()
	case <-time.After(testWait):
		t.Fatal("the landing did not start after the build")
	}
}

// A landing that waits for the slot while the build holds it says so, and the
// text goes when the build ends (S784).
func TestAutoRebuildLandingShowsItWaitsForTheBuild(t *testing.T) {
	d, store, p, fake := rebuildDaemon(t, true, nil)
	captureExit(d)
	pausedLandRun(t, d, store, p, "r1")
	fake.blockBuild(t)
	d.checkRebuild()
	fake.waitBuilding(t)
	if got := engineRunWait(d, "r1"); got == engine.LandBuildReason {
		t.Fatalf("r1 waits with %q before it lands", got)
	}
	request(t, d, "run.retry", `{"run":"r1","no_wait":true}`)
	waitFor(t, "r1's landing waits for the build", func() bool { return engineRunWait(d, "r1") == engine.LandBuildReason })
	if !d.rebuildHoldsSlot(p.Path) {
		t.Error("the build holds the slot, but rebuildHoldsSlot says it does not")
	}
	fake.releaseBuild()
	waitFor(t, "the wait ends with the build", func() bool { return engineRunWait(d, "r1") != engine.LandBuildReason })
	waitFor(t, "the build gives up the slot", func() bool { return !d.rebuildHoldsSlot(p.Path) })
}

// The status state building also shows while the build waits for a landing in
// progress. A landing that waits behind that one shows no build wait: the build
// does not hold the slot yet (S784).
func TestAutoRebuildLandingBehindALandingShowsNoBuildWait(t *testing.T) {
	d, store, p, fake := rebuildDaemon(t, true, nil)
	captureExit(d)
	pausedLandRun(t, d, store, p, "r1")
	holder, err := d.runs.deps.Landings.Acquire(context.Background(), p.Path)
	if err != nil {
		t.Fatal(err)
	}
	released := false
	t.Cleanup(func() {
		if !released {
			holder()
		}
	})
	fake.blockBuild(t)
	d.checkRebuild()
	waitFor(t, "status shows the rebuild", func() bool { return rebuildOf(t, d) != nil })
	// The build queued for the slot first; the landing queues behind it.
	time.Sleep(50 * time.Millisecond)
	request(t, d, "run.retry", `{"run":"r1","no_wait":true}`)
	waitFor(t, "r1's landing waits for the slot", func() bool {
		d.runs.mu.Lock()
		defer d.runs.mu.Unlock()
		return d.runs.runs["r1"].engine.WaitsForLanding()
	})
	time.Sleep(50 * time.Millisecond)
	if got := engineRunWait(d, "r1"); got == engine.LandBuildReason {
		t.Fatalf("r1 waits with %q while a landing holds the slot and the build has not started", got)
	}
	// The landing in progress ends: the build takes the slot, and only now does the
	// waiting landing say it waits for the build.
	holder()
	released = true
	fake.waitBuilding(t)
	waitFor(t, "r1's landing waits for the build", func() bool { return engineRunWait(d, "r1") == engine.LandBuildReason })
	fake.releaseBuild()
	waitFor(t, "the wait ends with the build", func() bool { return engineRunWait(d, "r1") != engine.LandBuildReason })
}

// landingDiffRoute answers `git diff --name-only -z <running build> <main>` in
// the project at pp with the paths, NUL-separated as git writes them (S721).
func landingDiffRoute(pp string, paths ...string) clitest.Route {
	out := ""
	for _, p := range paths {
		out += p + "\x00"
	}
	return clitest.Route{Tool: "git", Args: []string{"-C", pp, "diff", "--name-only", "--no-renames", "-z", rebuildOld, rebuildNew}, Stdout: out}
}

// A landing that changed only files that cannot enter the binary starts no drain:
// no hold, no status notice, no build (S721; adj 761).
func TestAutoRebuildSkipsALandingThatChangedOnlyInertFiles(t *testing.T) {
	roles := newBlockingFirstRunner(t)
	root := t.TempDir()
	d, store, p, fake := rebuildDaemonIn(t, root, true, roles.run, landingDiffRoute(filepath.Join(root, "p"),
		"docs/design.md", "decisions/0410-x.md", "landed-changed/S1.md", ".slicer/tracking.json", "internal/daemon/build_test.go"))
	exited := captureExit(d)
	pausedRun(t, d, store, p, "r1")
	pausedRun(t, d, store, p, "r2")
	request(t, d, "run.retry", `{"run":"r1","no_wait":true}`)
	roles.waitEntered(t)

	d.checkRebuild()
	if d.runs.deps.Hold.Held() {
		t.Fatal("the hold is set after a landing of inert files")
	}
	if r := rebuildOf(t, d); r != nil {
		t.Fatalf("status carries a rebuild notice %+v after a landing of inert files", r)
	}
	// A second run's role starts at once, with no wait at the hold.
	request(t, d, "run.retry", `{"run":"r2","no_wait":true}`)
	waitFor(t, "r2's role starts", func() bool {
		for _, s := range roles.starts() {
			if s == "r2 implementer" {
				return true
			}
		}
		return false
	})
	if got := engineRunWait(d, "r2"); got == engine.HoldReason {
		t.Fatalf("r2 waits with %q after a landing of inert files", got)
	}
	time.Sleep(30 * time.Millisecond)
	if builds, starts := fake.counts(); builds != 0 || starts != 0 {
		t.Fatalf("%d builds and %d restarts after a landing of inert files, want none", builds, starts)
	}
	neverExited(t, exited, "after a landing of inert files")
}

// One code file among inert ones drains as before.
func TestAutoRebuildDrainsWhenALandingChangedACodeFile(t *testing.T) {
	roles := newBlockingFirstRunner(t)
	root := t.TempDir()
	d, store, p, fake := rebuildDaemonIn(t, root, true, roles.run, landingDiffRoute(filepath.Join(root, "p"), "docs/design.md", "internal/engine/hold.go"))
	exited := captureExit(d)
	pausedRun(t, d, store, p, "r1")
	pausedRun(t, d, store, p, "r2")
	request(t, d, "run.retry", `{"run":"r1","no_wait":true}`)
	roles.waitEntered(t)

	d.checkRebuild()
	waitFor(t, "the drain names the running role", func() bool {
		r := rebuildOf(t, d)
		return r != nil && r.Message == "rebuild pending: waiting for 1 role"
	})
	request(t, d, "run.retry", `{"run":"r2","no_wait":true}`)
	waitFor(t, "r2's role start is held", func() bool { return engineRunWait(d, "r2") == engine.HoldReason })
	if builds, starts := fake.counts(); builds != 1 || starts != 0 {
		t.Fatalf("while a role runs: %d builds and %d restarts, want 1 and 0", builds, starts)
	}
	neverExited(t, exited, "under a running role")
}

// A diff that cannot be read, is empty, lists a file that enters the binary or
// starts from a modified build says nothing safe: the drain starts as before.
func TestAutoRebuildDrainsWhenTheDiffCannotBeTrusted(t *testing.T) {
	cases := []struct {
		name    string
		route   func(pp string) clitest.Route
		buildID string
	}{
		{"the diff exits non-zero", func(pp string) clitest.Route {
			r := landingDiffRoute(pp, "docs/design.md")
			r.Exit, r.Stderr = 128, "fatal: bad revision\n"
			return r
		}, ""},
		{"the diff is empty", func(pp string) clitest.Route { return landingDiffRoute(pp) }, ""},
		{"a file is embedded in the binary", func(pp string) clitest.Route {
			return landingDiffRoute(pp, "docs/design.md", "internal/roles/prompts/implementer.md")
		}, ""},
		// With rename detection git lists only the new path of a moved file, here
		// an inert one. The diff must not ask for it: it asks with --no-renames,
		// which this route does not answer, so the catch-all route gives no paths.
		{"a diff with rename detection would hide a moved file", func(pp string) clitest.Route {
			r := landingDiffRoute(pp, "docs/carve.md")
			r.Args = []string{"-C", pp, "diff", "--name-only", "-z", rebuildOld, rebuildNew}
			return r
		}, ""},
		{"the daemon build is modified", func(pp string) clitest.Route {
			return landingDiffRoute(pp, "docs/design.md")
		}, rebuildOld + "+modified=true"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			roles := newBlockingFirstRunner(t)
			root := t.TempDir()
			d, store, p, _ := rebuildDaemonIn(t, root, true, roles.run, c.route(filepath.Join(root, "p")))
			if c.buildID != "" {
				d.cfg.BuildID = c.buildID
			}
			captureExit(d)
			pausedRun(t, d, store, p, "r1")
			request(t, d, "run.retry", `{"run":"r1","no_wait":true}`)
			roles.waitEntered(t)
			d.checkRebuild()
			waitFor(t, "the drain names the running role", func() bool {
				r := rebuildOf(t, d)
				return r != nil && r.Message == "rebuild pending: waiting for 1 role"
			})
			if !d.runs.deps.Hold.Held() {
				t.Fatal("the hold is not set")
			}
		})
	}
}

func TestInertLandingPath(t *testing.T) {
	for p, want := range map[string]bool{
		"docs/x.md":                        true,
		"README.md":                        true,
		"PROJECT.md":                       true,
		"decisions/1.md":                   true,
		".slicer/a/b.json":                 true,
		"landed-changed/S1.md":             true,
		"internal/x/y_test.go":             true,
		"internal/x/testdata/golden/a.txt": true,
		"internal/daemon/build.go":         false,
		"go.mod":                           false,
		"go.sum":                           false,
		"build-only-in-home-dir.sh":        false,
		"internal/roles/prompts/a.md":      false,
		"internal/cli/ai_instructions.md":  false,
		"docs/embedded.go":                 false,
		"docs/../go.mod":                   false,
		"../x_test.go":                     false,
		"/docs/x.md":                       false,
		"":                                 false,
	} {
		if got := inertPath(p); got != want {
			t.Errorf("inertPath(%q) = %v, want %v", p, got, want)
		}
	}
}

// A role start that already waits for a vendor slot when the hold begins does
// not start when the slot comes: it gives the slot back and waits at the hold.
func TestAutoRebuildHoldsAStartQueuedForASlot(t *testing.T) {
	roles := newBlockingFirstRunner(t)
	d, store, p, fake := rebuildDaemon(t, true, roles.run)
	d.runs.deps.Vendors = engine.NewVendors(map[string]int{"claude": 1})
	exited := captureExit(d)
	pausedRun(t, d, store, p, "r1")
	pausedRun(t, d, store, p, "r2")
	request(t, d, "run.retry", `{"run":"r1","no_wait":true}`)
	roles.waitEntered(t)
	request(t, d, "run.retry", `{"run":"r2","no_wait":true}`) // waits for the one claude slot
	waitFor(t, "r2 waits for the slot", func() bool {
		for _, r := range d.engineRuns("p") {
			if r.ID == "r2" && r.VendorWait == "claude" {
				return true
			}
		}
		return false
	})
	d.checkRebuild()
	// The build runs first; the hold is set after it (S777). Wait for the hold, or
	// r2 would take the slot when r1 ends.
	waitFor(t, "the drain waits for the role", func() bool { return d.runs.deps.Hold.Held() })
	roles.open()
	select {
	case <-exited:
	case <-time.After(testWait):
		t.Fatal("the daemon did not end for the rebuild")
	}
	if got := roles.starts(); !reflect.DeepEqual(got, []string{"r1 implementer"}) {
		t.Fatalf("roles started: %v, want only r1's implementer: r2 got the slot after the hold began", got)
	}
	endLikeRun(d)
	if builds, starts := fake.counts(); builds != 1 || starts != 1 {
		t.Fatalf("%d builds and %d restarts, want 1 and 1", builds, starts)
	}
}

// A build that leaves the daemon's own executable at its old revision (the build
// command wrote another file) would start the same build again, and the successor
// would rebuild again, with no end. The daemon keeps running and says why.
func TestAutoRebuildUnchangedBuildKeepsTheDaemon(t *testing.T) {
	d, _, _, fake := rebuildDaemon(t, true, nil)
	fake.built = rebuildOld // the executable still holds the daemon's revision
	exited := captureExit(d)
	d.checkRebuild()
	waitFor(t, "the unchanged build is in status", func() bool {
		r := rebuildOf(t, d)
		return r != nil && r.State == RebuildFailed
	})
	r := rebuildOf(t, d)
	if !strings.Contains(r.Message, "did not change the daemon executable /fake/bin/ork") || len(r.Output) == 0 {
		t.Fatalf("status of the unchanged build: %+v", r)
	}
	neverExited(t, exited, "after a build that changed nothing")
	if builds, starts := fake.counts(); builds != 1 || starts != 0 {
		t.Fatalf("%d builds and %d successors started, want 1 and 0", builds, starts)
	}
	if d.runs.deps.Hold.Held() {
		t.Fatal("the hold is still set after the failure")
	}
	d.runs.mu.Lock()
	closed := d.runs.closed
	d.runs.mu.Unlock()
	if closed {
		t.Fatal("admission was closed although the daemon stays")
	}
}

// The real revision reader finds the executable of the test process, which a Go
// build stamps or leaves without a revision; it never fails on it.
func TestExecutableRevisionReadsThisProcess(t *testing.T) {
	_, path, err := executableRevision(context.Background())
	if err != nil || path == "" {
		t.Fatalf("executableRevision: %q, %v", path, err)
	}
}

func TestAutoRebuildOffKeepsManual(t *testing.T) {
	roles := newBlockingFirstRunner(t)
	d, store, p, fake := rebuildDaemon(t, false, roles.run)
	pausedRun(t, d, store, p, "r1")
	pausedRun(t, d, store, p, "r2")
	request(t, d, "run.retry", `{"run":"r1","no_wait":true}`)
	roles.waitEntered(t)
	d.checkRebuild()
	// Nothing is held: r2's role starts although the daemon is behind main.
	request(t, d, "run.retry", `{"run":"r2","no_wait":true}`)
	waitFor(t, "r2's role starts", func() bool { return len(roles.starts()) >= 2 })
	if d.runs.deps.Hold.Held() || rebuildOf(t, d) != nil || engineRunWait(d, "r2") == engine.HoldReason {
		t.Fatal("a project with auto_rebuild off held a role start")
	}
	roles.open()
	waitState(t, store, "r1", runrec.StateAwaitingApproval)
	waitState(t, store, "r2", runrec.StateAwaitingApproval)
	waitIdle(t, d, "r1")
	waitIdle(t, d, "r2")
	if builds, starts := fake.counts(); builds != 0 || starts != 0 {
		t.Fatalf("auto_rebuild off built %d times and restarted %d", builds, starts)
	}
	// The behind notice is the manual one.
	out, err := d.status(context.Background(), StatusParams{})
	if err != nil {
		t.Fatal(err)
	}
	if got := BehindWarning(out); got != BehindNotice+" --rebuild" {
		t.Fatalf("behind notice = %q, want the manual restart", got)
	}
}

// A daemon that starts behind main, for a project that opted in, builds, ends
// and starts its successor, through the real Run. It needs a socket path that
// fits, which a long temp directory does not give.
func TestAutoRebuildRunStartsTheSuccessor(t *testing.T) {
	d, _, _, fake := rebuildDaemon(t, true, nil)
	d.cfg.Paths = PathsIn(filepath.Join(shortDir(t), "state"))
	done := make(chan error, 1)
	go func() { done <- d.Run(context.Background()) }()
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("daemon run: %v", err)
		}
	case <-time.After(testWait):
		t.Fatal("the daemon did not end for the rebuild")
	}
	if builds, starts := fake.counts(); builds != 1 || starts != 1 {
		t.Fatalf("%d builds and %d successors started, want 1 and 1", builds, starts)
	}
}

func TestAutoRebuildNeverKillsARole(t *testing.T) {
	roles := newBlockingFirstRunner(t)
	d, store, p, fake := rebuildDaemon(t, true, roles.run)
	pausedRun(t, d, store, p, "r1")
	request(t, d, "run.retry", `{"run":"r1","no_wait":true}`)
	roles.waitEntered(t)
	d.checkRebuild()
	waitFor(t, "the drain waits for the role", func() bool { return rebuildOf(t, d) != nil })
	// Many looks of the drain pass; the role's context stays alive throughout.
	time.Sleep(100 * time.Millisecond)
	roles.mu.Lock()
	err := roles.ctxs[0].Err()
	roles.mu.Unlock()
	if err != nil {
		t.Fatalf("the drain cancelled the running role: %v", err)
	}
	// The build ran under the role, and did not cut it short (S777).
	if builds, _ := fake.counts(); builds != 1 {
		t.Fatalf("built %d times under a running role, want 1", builds)
	}
	roles.open()
	waitFor(t, "the role ends", func() bool {
		r, err := store.Open("r1")
		return err == nil && len(r.Snapshot().Roles) > 0 && !r.Snapshot().Roles[0].EndedAt.IsZero()
	})
	r1, err := store.Open("r1")
	if err != nil {
		t.Fatal(err)
	}
	if first := r1.Snapshot().Roles[0]; first.Exit != string(engine.ExitOK) {
		t.Fatalf("the running role did not end on its own: %+v", first)
	}
}
