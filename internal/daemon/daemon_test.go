// SPDX-License-Identifier: GPL-3.0-or-later

package daemon

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/squalor-xyz/ork/internal/adjcli"
	"github.com/squalor-xyz/ork/internal/clirun"
	"github.com/squalor-xyz/ork/internal/clitest"
	"github.com/squalor-xyz/ork/internal/engine"
	"github.com/squalor-xyz/ork/internal/ipc"
	"github.com/squalor-xyz/ork/internal/registry"
	"github.com/squalor-xyz/ork/internal/runrec"
	"github.com/squalor-xyz/ork/internal/slicercli"
	"github.com/squalor-xyz/ork/internal/source"
)

// shortDir returns a directory whose socket path fits macOS's 104 byte limit.
func shortDir(t *testing.T) string {
	t.Helper()
	dir, err := os.MkdirTemp("", "ork")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(dir) })
	if len(filepath.Join(dir, "state", "ork.sock")) > 100 {
		dir = t.TempDir()
		if len(filepath.Join(dir, "state", "ork.sock")) > 100 {
			t.Skipf("no temp directory short enough for a socket: %s", dir)
		}
	}
	return dir
}

// fakeClock fires timers when the test advances it.
type fakeClock struct {
	mu     sync.Mutex
	now    time.Duration
	timers []*fakeTimer

	// stopFails makes Stop return false without stopping, like a timer that
	// fired just before Stop was called.
	stopFails bool
}

type fakeTimer struct {
	c       *fakeClock
	d       time.Duration
	at      time.Duration
	f       func()
	stopped bool
	fired   bool
}

func (c *fakeClock) AfterFunc(d time.Duration, f func()) Timer {
	c.mu.Lock()
	defer c.mu.Unlock()
	t := &fakeTimer{c: c, d: d, at: c.now + d, f: f}
	c.timers = append(c.timers, t)
	return t
}

func (t *fakeTimer) Stop() bool {
	t.c.mu.Lock()
	defer t.c.mu.Unlock()
	if t.c.stopFails {
		return false
	}
	was := !t.stopped && !t.fired
	t.stopped = true
	return was
}

// Pending returns the number of timers that can still fire.
func (c *fakeClock) Pending() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	n := 0
	for _, t := range c.timers {
		if !t.stopped && !t.fired {
			n++
		}
	}
	return n
}

// idlePending is Pending without the autopilot pass timer, which a running
// daemon also holds.
func (c *fakeClock) idlePending() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	n := 0
	for _, t := range c.timers {
		if !t.stopped && !t.fired && t.d != autoPassEvery {
			n++
		}
	}
	return n
}

// Advance moves time forward and runs the timers that are due, in order.
func (c *fakeClock) Advance(d time.Duration) {
	c.mu.Lock()
	c.now += d
	var due []*fakeTimer
	for _, t := range c.timers {
		if !t.stopped && !t.fired && t.at <= c.now {
			t.fired = true
			due = append(due, t)
		}
	}
	c.mu.Unlock()
	for _, t := range due {
		t.f()
	}
}

// stubSource answers Fetch from a map by project name, and records each call.
type stubSource struct {
	mu    sync.Mutex
	snaps map[string]source.Snapshot
	calls []string // "part project", one per call
}

func (s *stubSource) Fetch(ctx context.Context, p registry.Project, part source.Part) (any, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.calls = append(s.calls, string(part)+" "+p.Name)
	snap := s.snaps[p.Name]
	switch part {
	case source.Items:
		return snap.Items.Value, snap.Items.Err
	case source.Deps:
		return snap.Deps.Value, snap.Deps.Err
	case source.Goals:
		return snap.Goals.Value, snap.Goals.Err
	case source.Runs:
		return snap.Runs.Value, snap.Runs.Err
	case source.Open:
		return snap.Open.Value, snap.Open.Err
	case source.Decided:
		return snap.Decided.Value, snap.Decided.Err
	case source.Head:
		return "h1", nil
	}
	return nil, fmt.Errorf("unknown part %s", part)
}

func (s *stubSource) BoardRuns(ctx context.Context, p registry.Project) source.Result[[]slicercli.RelayRun] {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.snaps[p.Name].BoardRuns
}

// put replaces a project's snapshot as the calls after it see it.
func (s *stubSource) put(name string, snap source.Snapshot) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.snaps[name] = snap
}

func (s *stubSource) callCount() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.calls)
}

type env struct {
	dir     string
	paths   Paths
	regPath string
	clock   *fakeClock
	src     *stubSource
	fetch   source.Fetcher // when set, the daemon reads through it instead of src
	deps    *engine.Deps   // when set, the daemon's slicer calls go through it
}

func newEnv(t *testing.T) *env {
	t.Helper()
	dir := shortDir(t)
	return &env{
		dir:     dir,
		paths:   PathsIn(filepath.Join(dir, "state")),
		regPath: filepath.Join(dir, "projects.json"),
		clock:   &fakeClock{},
		src:     &stubSource{snaps: map[string]source.Snapshot{}},
	}
}

func (e *env) config() Config {
	var f source.Fetcher = e.src
	if e.fetch != nil {
		f = e.fetch
	}
	return Config{Paths: e.paths, RegistryPath: e.regPath, Source: f, Clock: e.clock, Engine: e.deps}
}

func (e *env) writeRegistry(t *testing.T, idleMinutes int, projects ...registry.Project) {
	t.Helper()
	if projects == nil {
		projects = []registry.Project{}
	}
	f := &registry.File{Version: registry.Version, DaemonIdleMinutes: idleMinutes, Projects: projects}
	if err := registry.Save(e.regPath, f); err != nil {
		t.Fatal(err)
	}
}

// run is a daemon running in the background.
type run struct {
	d      *Daemon
	exited chan struct{} // closed when Run returned
	err    error         // Run's result, valid once exited is closed
	stop   context.CancelFunc
}

func (e *env) start(t *testing.T) *run {
	t.Helper()
	d := New(e.config())
	ctx, cancel := context.WithCancel(context.Background())
	r := &run{d: d, exited: make(chan struct{}), stop: cancel}
	go func() {
		r.err = d.Run(ctx)
		close(r.exited)
	}()
	select {
	case <-d.Ready():
	case <-r.exited:
		t.Fatalf("daemon stopped before it was ready: %v", r.err)
	case <-time.After(testWait):
		t.Fatal("daemon not ready before the wait limit")
	}
	t.Cleanup(func() {
		cancel()
		select {
		case <-r.exited:
		case <-time.After(testWait):
			t.Error("daemon did not stop at the end of the test")
		}
	})
	return r
}

func (r *run) waitExit(t *testing.T) error {
	t.Helper()
	select {
	case <-r.exited:
		return r.err
	case <-time.After(testWait):
		t.Fatal("daemon did not exit")
		return nil
	}
}

// stays fails the test if the daemon exits within a short wait. A daemon that
// should keep running is given time to show that it does not.
func (r *run) stays(t *testing.T, msg string) {
	t.Helper()
	select {
	case <-r.exited:
		t.Fatalf("%s (Run returned %v)", msg, r.err)
	case <-time.After(60 * time.Millisecond):
	}
}

func (e *env) dial(t *testing.T) *Client {
	t.Helper()
	c, err := Dial(context.Background(), e.paths.Socket)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { c.Close() })
	return c
}

// testWait is the limit after which a test that waits for something that must
// happen gives up. A passing test never waits that long.
const testWait = 60 * time.Second

func waitFor(t *testing.T, what string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(testWait)
	for !cond() {
		if time.Now().After(deadline) {
			t.Fatalf("%s: not true before the wait limit", what)
		}
		time.Sleep(5 * time.Millisecond)
	}
}

func TestPathsFollowXDGStateHome(t *testing.T) {
	t.Setenv("XDG_STATE_HOME", "/x/state")
	p, err := DefaultPaths()
	if err != nil || p.Dir != "/x/state/ork" || p.Socket != "/x/state/ork/ork.sock" || p.Pid != "/x/state/ork/ork.pid" {
		t.Fatalf("paths: %+v, %v", p, err)
	}
	t.Setenv("XDG_STATE_HOME", "")
	t.Setenv("HOME", "/home/u")
	p, err = DefaultPaths()
	if err != nil || p.Socket != "/home/u/.local/state/ork/ork.sock" || p.Pid != "/home/u/.local/state/ork/ork.pid" {
		t.Fatalf("paths: %+v, %v", p, err)
	}
}

func TestLiveDaemonRefusesASecondOne(t *testing.T) {
	e := newEnv(t)
	e.writeRegistry(t, 0)
	a := e.start(t)

	b := New(e.config())
	err := b.Run(context.Background())
	if !errors.Is(err, ErrAlreadyRunning) {
		t.Fatalf("second daemon: %v", err)
	}
	if !strings.Contains(err.Error(), strconv.Itoa(os.Getpid())) {
		t.Fatalf("the refusal does not name the running pid: %v", err)
	}
	// The first daemon is untouched: its socket still answers.
	if _, err := e.dial(t).Projects(context.Background()); err != nil {
		t.Fatalf("first daemon stopped answering: %v", err)
	}
	a.stays(t, "first daemon exited")
}

func TestStaleSocketWithDeadPidIsReplaced(t *testing.T) {
	e := newEnv(t)
	e.writeRegistry(t, 0)
	if err := os.MkdirAll(e.paths.Dir, 0o700); err != nil {
		t.Fatal(err)
	}
	// A pid that is dead: a process that ran and was reaped.
	dead := exec.Command(os.Args[0], "-test.run=NONE")
	if err := dead.Run(); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(e.paths.Pid, []byte(strconv.Itoa(dead.Process.Pid)+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	// A stale socket: bound, then closed without being unlinked.
	l, err := net.ListenUnix("unix", &net.UnixAddr{Name: e.paths.Socket, Net: "unix"})
	if err != nil {
		t.Fatal(err)
	}
	l.SetUnlinkOnClose(false)
	l.Close()
	if info, err := os.Lstat(e.paths.Socket); err != nil || info.Mode()&os.ModeSocket == 0 {
		t.Fatalf("no stale socket to start from: %v", err)
	}
	if c, err := net.Dial("unix", e.paths.Socket); err == nil {
		c.Close()
		t.Fatal("the stale socket answers")
	}

	r := e.start(t)
	if _, err := e.dial(t).Projects(context.Background()); err != nil {
		t.Fatalf("the replacement daemon does not answer: %v", err)
	}
	pid, err := os.ReadFile(e.paths.Pid)
	if err != nil || strings.TrimSpace(string(pid)) != strconv.Itoa(os.Getpid()) {
		t.Fatalf("pidfile holds %q, %v", pid, err)
	}
	r.stop()
	r.waitExit(t)
	if _, err := os.Lstat(e.paths.Socket); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("the socket is left behind after exit: %v", err)
	}
	// A new daemon can start once the old one is gone.
	e.start(t)
}

func TestLiveSocketIsNotReplacedWhenThePidfileIsGone(t *testing.T) {
	e := newEnv(t)
	e.writeRegistry(t, 0)
	a := e.start(t)
	if err := os.Remove(e.paths.Pid); err != nil { // the lock went with the file
		t.Fatal(err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), testWait)
	defer cancel()
	err := New(e.config()).Run(ctx)
	if !errors.Is(err, ErrAlreadyRunning) {
		t.Fatalf("second daemon with a live socket: %v", err)
	}
	if _, err := e.dial(t).Projects(context.Background()); err != nil {
		t.Fatalf("first daemon lost its socket: %v", err)
	}
	a.stays(t, "first daemon exited")
}

func TestRegularFileAtSocketPathIsNotRemoved(t *testing.T) {
	e := newEnv(t)
	e.writeRegistry(t, 0)
	os.MkdirAll(e.paths.Dir, 0o700)
	if err := os.WriteFile(e.paths.Socket, []byte("precious"), 0o600); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	err := New(e.config()).Run(ctx)
	if err == nil {
		t.Fatal("Run replaced a regular file")
	}
	if b, _ := os.ReadFile(e.paths.Socket); string(b) != "precious" {
		t.Fatalf("the file was changed: %q", b)
	}
}

func TestSocketAndDirectoryModes(t *testing.T) {
	e := newEnv(t)
	e.writeRegistry(t, 0)
	e.start(t)
	d, err := os.Stat(e.paths.Dir)
	if err != nil || d.Mode().Perm() != 0o700 {
		t.Fatalf("state directory: %v, %v", d, err)
	}
	s, err := os.Stat(e.paths.Socket)
	if err != nil || s.Mode().Perm() != 0o600 {
		t.Fatalf("socket: %v, %v", s, err)
	}
}

func TestIdleExit(t *testing.T) {
	for _, tc := range []struct {
		name    string
		minutes int // the registry's daemon_idle_minutes
		want    time.Duration
	}{
		{"configured", 3, 3 * time.Minute},
		{"zero means the default of 10", 0, 10 * time.Minute},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e := newEnv(t)
			e.writeRegistry(t, tc.minutes)
			r := e.start(t)

			e.clock.Advance(tc.want - time.Second)
			r.stays(t, fmt.Sprintf("daemon exited before %v of idle time", tc.want))
			e.clock.Advance(time.Second)
			if err := r.waitExit(t); err != nil {
				t.Fatalf("idle exit returned %v", err)
			}
		})
	}
}

func TestMissingRegistryUsesTheDefaultIdle(t *testing.T) {
	e := newEnv(t) // no projects.json
	r := e.start(t)
	e.clock.Advance(10*time.Minute - time.Second)
	r.stays(t, "daemon exited early")
	e.clock.Advance(time.Second)
	r.waitExit(t)
}

func TestConnectedClientHoldsOffIdleAndResetsTheTimer(t *testing.T) {
	e := newEnv(t)
	e.writeRegistry(t, 1)
	r := e.start(t)

	e.clock.Advance(50 * time.Second) // 50 s of the first minute are used up
	c := e.dial(t)
	if _, err := c.Projects(context.Background()); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "idle timer stopped while connected", func() bool { return e.clock.idlePending() == 0 })

	e.clock.Advance(time.Hour)
	r.stays(t, "daemon exited with a client connected")
	if _, err := c.Projects(context.Background()); err != nil {
		t.Fatalf("connected client lost its daemon: %v", err)
	}

	c.Close()
	waitFor(t, "idle timer restarted on disconnect", func() bool { return e.clock.idlePending() == 1 })
	e.clock.Advance(59 * time.Second) // the 50 s before the client do not count
	r.stays(t, "daemon exited before a full idle period after the last client left")
	e.clock.Advance(time.Second)
	r.waitExit(t)
}

func TestAStaleTimerDoesNotEndTheIdlePeriodEarly(t *testing.T) {
	e := newEnv(t)
	e.writeRegistry(t, 1)
	e.clock.stopFails = true // the first timer cannot be stopped and still fires at 60 s
	r := e.start(t)

	e.clock.Advance(30 * time.Second)
	c := e.dial(t)
	if _, err := c.Projects(context.Background()); err != nil {
		t.Fatal(err)
	}
	c.Close()
	waitFor(t, "second idle timer armed", func() bool { return e.clock.idlePending() == 2 })

	e.clock.Advance(30 * time.Second) // 60 s: the stale timer fires, 30 s after the client left
	time.Sleep(100 * time.Millisecond)
	r.stays(t, "a stale timer ended the idle period early")
	e.clock.Advance(30 * time.Second) // 90 s: a full minute after the client left
	r.waitExit(t)
}

func TestRunningWaveHoldsOffIdle(t *testing.T) {
	e := newEnv(t)
	e.writeRegistry(t, 1)
	var mu sync.Mutex
	wave := true
	cfg := e.config()
	cfg.WaveRunning = func() bool { mu.Lock(); defer mu.Unlock(); return wave }
	d := New(cfg)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan error, 1)
	go func() { done <- d.Run(ctx) }()
	select {
	case <-d.Ready():
	case err := <-done:
		t.Fatalf("daemon stopped before it was ready: %v", err)
	}

	e.clock.Advance(time.Minute) // the timer fires, finds a wave, and waits again
	select {
	case err := <-done:
		t.Fatalf("daemon exited while a wave runs: %v", err)
	case <-time.After(100 * time.Millisecond):
	}
	waitFor(t, "idle timer re-armed", func() bool { return e.clock.idlePending() == 1 })
	mu.Lock()
	wave = false
	mu.Unlock()
	e.clock.Advance(time.Minute)
	select {
	case <-done:
	case <-time.After(testWait):
		t.Fatal("daemon did not exit once the wave ended")
	}
}

func TestContextCancelStopsTheDaemon(t *testing.T) {
	e := newEnv(t)
	e.writeRegistry(t, 0)
	r := e.start(t)
	r.stop()
	if err := r.waitExit(t); err != nil {
		t.Fatalf("Run on cancel returned %v", err)
	}
}

// ---- handlers ----

func twoProjects(t *testing.T, e *env) {
	t.Helper()
	e.writeRegistry(t, 0,
		registry.Project{Name: "alpha", Path: "/p/alpha", Adj: true},
		registry.Project{Name: "beta", Path: "/p/beta"},
	)
}

func TestStatusListsProjectsWithNeedsYouAndActiveRelays(t *testing.T) {
	e := newEnv(t)
	twoProjects(t, e)
	e.src.snaps["alpha"] = source.Snapshot{
		Open: source.Result[[]adjcli.Record]{Value: make([]adjcli.Record, 3)},
		Runs: source.Result[[]slicercli.RelayRun]{Value: []slicercli.RelayRun{
			{ID: "run-1", Items: []string{"S03"}, State: "running", Worktree: "s03", BeganAt: "b", UpdatedAt: "u",
				Counts: slicercli.Counts{Steps: 4, Running: 1}},
		}},
	}
	e.src.snaps["beta"] = source.Snapshot{}
	e.start(t)
	c := e.dial(t)

	all, err := c.Status(context.Background(), "")
	if err != nil {
		t.Fatal(err)
	}
	if len(all.Projects) != 2 || all.Projects[0].Name != "alpha" || all.Projects[1].Name != "beta" {
		t.Fatalf("projects: %+v", all.Projects)
	}
	a, b := all.Projects[0], all.Projects[1]
	if a.NeedsYou != 3 || !a.Adj || a.Path != "/p/alpha" {
		t.Fatalf("alpha: %+v", a)
	}
	want := Relay{ID: "run-1", Items: []string{"S03"}, State: "running", Worktree: "s03", BeganAt: "b", UpdatedAt: "u", Steps: 4, Running: 1}
	if len(a.ActiveRelays) != 1 || fmt.Sprint(a.ActiveRelays[0]) != fmt.Sprint(want) {
		t.Fatalf("alpha relays: %+v", a.ActiveRelays)
	}
	if b.NeedsYou != 0 || b.ActiveRelays == nil || len(b.ActiveRelays) != 0 {
		t.Fatalf("beta: %+v", b)
	}

	one, err := c.Status(context.Background(), "beta")
	if err != nil || len(one.Projects) != 1 || one.Projects[0].Name != "beta" {
		t.Fatalf("status --project beta: %+v, %v", one, err)
	}
	// The parts were read by the first status; the next status reads the cache.
	settle()
	before := e.src.callCount()
	if _, err := c.Status(context.Background(), ""); err != nil {
		t.Fatal(err)
	}
	settle()
	if after := e.src.callCount(); after != before {
		t.Fatalf("a status made %d CLI calls with the parts cached, want none", after-before)
	}

	var re *ipc.Error
	if _, err := c.Status(context.Background(), "nope"); !errors.As(err, &re) || re.Code != CodeNotFound || !strings.Contains(re.Message, "nope") {
		t.Fatalf("unknown project: %v", err)
	}
}

func TestStatusReportsPartErrorsWithToolCodes(t *testing.T) {
	e := newEnv(t)
	twoProjects(t, e)
	toolErr := &clirun.ExitError{Tool: &clirun.ToolError{Code: "no_such_item", Message: "no such item: NOPE", Command: "show"}}
	e.src.snaps["alpha"] = source.Snapshot{
		Items: source.Result[[]slicercli.Item]{Err: fmt.Errorf("list: %w", toolErr)},
		Open:  source.Result[[]adjcli.Record]{Err: errors.New("adj exploded")},
	}
	e.start(t)
	st, err := e.dial(t).Status(context.Background(), "alpha")
	if err != nil {
		t.Fatal(err)
	}
	got := st.Projects[0].Errors
	want := []PartError{
		{Part: "items", Code: "no_such_item", Message: "no such item: NOPE"},
		{Part: "open", Code: "internal", Message: "adj exploded"},
	}
	if fmt.Sprint(got) != fmt.Sprint(want) {
		t.Fatalf("errors: %+v, want %+v", got, want)
	}
}

func TestSnapshotOverTheSocketKeepsValuesAndToolErrorCodes(t *testing.T) {
	e := newEnv(t)
	twoProjects(t, e)
	toolErr := &clirun.ExitError{Tool: &clirun.ToolError{Code: "no_such_item", Message: "no such item: NOPE", Command: "show"}}
	e.src.snaps["alpha"] = source.Snapshot{
		Items:     source.Result[[]slicercli.Item]{Value: []slicercli.Item{{ID: "S03", Title: "Daemon"}}},
		Deps:      source.Result[[]slicercli.Item]{Value: []slicercli.Item{{ID: "S03"}}},
		Goals:     source.Result[*slicercli.Goals]{Err: fmt.Errorf("goals: %w", toolErr)},
		Runs:      source.Result[[]slicercli.RelayRun]{Value: []slicercli.RelayRun{{ID: "run-1"}}},
		BoardRuns: source.Result[[]slicercli.RelayRun]{Value: []slicercli.RelayRun{{ID: "ended", State: "ended", Outcome: "pass"}}},
		Decided:   source.Result[[]adjcli.Record]{Err: toolErr},
	}
	e.start(t)
	c := e.dial(t)

	snap := c.Snapshot(context.Background(), registry.Project{Name: "alpha", Path: "/ignored"})
	if snap.Project.Name != "alpha" || snap.Project.Path != "/p/alpha" {
		t.Fatalf("project: %+v", snap.Project)
	}
	if snap.Items.Err != nil || len(snap.Items.Value) != 1 || snap.Items.Value[0].ID != "S03" {
		t.Fatalf("items: %+v", snap.Items)
	}
	if len(snap.Deps.Value) != 1 || snap.Deps.Value[0].ID != "S03" || snap.Deps.Err != nil {
		t.Fatalf("deps: %+v", snap.Deps)
	}
	if len(snap.BoardRuns.Value) != 1 || snap.BoardRuns.Value[0].ID != "ended" {
		t.Fatalf("board lost: %+v", snap.BoardRuns)
	}
	if len(snap.Runs.Value) != 1 || snap.Runs.Err != nil {
		t.Fatalf("runs: %+v", snap.Runs)
	}
	for name, err := range map[string]error{"goals": snap.Goals.Err, "decided": snap.Decided.Err} {
		var re *ipc.Error
		if !errors.As(err, &re) || re.Code != "no_such_item" || re.Message != "no such item: NOPE" {
			t.Errorf("%s error: %T %v", name, err, err)
		}
	}
	if snap.Goals.Value != nil || snap.Open.Err != nil {
		t.Fatalf("goals value %v, open error %v", snap.Goals.Value, snap.Open.Err)
	}

	missing := c.Snapshot(context.Background(), registry.Project{Name: "gone"})
	var re *ipc.Error
	if !errors.As(missing.Items.Err, &re) || re.Code != CodeNotFound || !errors.As(missing.Decided.Err, &re) {
		t.Fatalf("a snapshot of an unknown project: %+v", missing)
	}
}

func TestSnapshotMasksVendorEnv(t *testing.T) {
	e := newEnv(t)
	secret := registry.Project{Name: "alpha", Path: "/p/alpha", VendorEnv: map[string]map[string]string{"codex": {"K": "s3cr3t"}}}
	plain := registry.Project{Name: "beta", Path: "/p/beta"}
	e.writeRegistry(t, 7, secret, plain)
	e.start(t)
	c := e.dial(t)
	ctx := context.Background()

	var raw json.RawMessage
	if err := c.Call(ctx, MethodSnapshot, SnapshotParams{Project: "alpha"}, &raw); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(raw), "s3cr3t") {
		t.Fatalf("snapshot holds the value:\n%s", raw)
	}
	var got SnapshotResult
	if err := json.Unmarshal(raw, &got); err != nil {
		t.Fatal(err)
	}
	if want := map[string]map[string]string{"codex": {"K": registry.MaskedValue}}; !reflect.DeepEqual(got.Project.VendorEnv, want) {
		t.Fatalf("snapshot vendor_env = %+v, want %v", got.Project.VendorEnv, want)
	}
	if got.Project.Name != "alpha" || got.Project.Path != "/p/alpha" {
		t.Fatalf("project: %+v", got.Project)
	}
	file, err := os.ReadFile(e.regPath)
	if err != nil || !strings.Contains(string(file), "s3cr3t") {
		t.Fatalf("the registry file lost the value: %v\n%s", err, file)
	}

	var none SnapshotResult
	if err := c.Call(ctx, MethodSnapshot, SnapshotParams{Project: "beta"}, &none); err != nil {
		t.Fatal(err)
	}
	if none.Project.VendorEnv != nil || !reflect.DeepEqual(none.Project, plain) {
		t.Fatalf("a project without vendor_env changed: %+v, want %+v", none.Project, plain)
	}
}

func TestProjectsAddListRemoveSaveTheRegistry(t *testing.T) {
	e := newEnv(t)
	e.writeRegistry(t, 7, registry.Project{Name: "keep", Path: "/p/keep"})
	withAdj := filepath.Join(e.dir, "with-adj")
	plain := filepath.Join(e.dir, "plain")
	for _, d := range []string{withAdj, plain} {
		os.MkdirAll(d, 0o755)
	}
	os.WriteFile(filepath.Join(withAdj, ".adjudicate.json"), []byte("{}"), 0o644)
	e.start(t)
	c := e.dial(t)
	ctx := context.Background()

	p, err := c.AddProject(ctx, withAdj, "")
	if err != nil || p.Name != "with-adj" || p.Path != withAdj || !p.Adj {
		t.Fatalf("add with .adjudicate.json: %+v, %v", p, err)
	}
	p, err = c.AddProject(ctx, plain, "named")
	if err != nil || p.Name != "named" || p.Adj {
		t.Fatalf("add with --name: %+v, %v", p, err)
	}

	saved, err := registry.Load(e.regPath)
	if err != nil {
		t.Fatal(err)
	}
	if saved.Version != 3 || saved.DaemonIdleMinutes != 7 || len(saved.Projects) != 3 || saved.Projects[1].Name != "with-adj" || saved.Projects[2].Name != "named" {
		t.Fatalf("saved registry: %+v", saved)
	}
	list, err := c.Projects(ctx)
	if err != nil || len(list) != 3 || list[0].Name != "keep" {
		t.Fatalf("list: %+v, %v", list, err)
	}

	var re *ipc.Error
	if _, err := c.AddProject(ctx, plain, "named"); !errors.As(err, &re) || re.Code != CodeDuplicateName || !strings.Contains(re.Message, "named") {
		t.Fatalf("duplicate name: %v", err)
	}
	if _, err := c.AddProject(ctx, "relative/dir", ""); !errors.As(err, &re) || re.Code != CodeInvalidPath || !strings.Contains(re.Message, "relative/dir") {
		t.Fatalf("relative path: %v", err)
	}
	if _, err := c.AddProject(ctx, "/", ""); !errors.As(err, &re) || re.Code != CodeInvalidPath {
		t.Fatalf("path with no base name: %v", err)
	}
	missing := filepath.Join(e.dir, "missing")
	if _, err := c.AddProject(ctx, missing, ""); !errors.As(err, &re) || re.Code != CodeInvalidPath || !strings.Contains(re.Message, missing) {
		t.Fatalf("path that does not exist: %v", err)
	}
	file := filepath.Join(withAdj, ".adjudicate.json")
	if _, err := c.AddProject(ctx, file, ""); !errors.As(err, &re) || re.Code != CodeInvalidPath {
		t.Fatalf("path that is a file: %v", err)
	}
	if again, _ := registry.Load(e.regPath); len(again.Projects) != 3 {
		t.Fatalf("a refused add changed the registry: %+v", again.Projects)
	}

	if err := c.RemoveProject(ctx, "named"); err != nil {
		t.Fatal(err)
	}
	if err := c.RemoveProject(ctx, "named"); !errors.As(err, &re) || re.Code != CodeNotFound || !strings.Contains(re.Message, "named") {
		t.Fatalf("remove twice: %v", err)
	}
	after, _ := registry.Load(e.regPath)
	if len(after.Projects) != 2 || after.Projects[1].Name != "with-adj" {
		t.Fatalf("after rm: %+v", after.Projects)
	}
}

// mergeDriverRepo is a git repo whose .slicer/.gitattributes names the
// slicer-index merge driver, with no global git config in the way.
func mergeDriverRepo(t *testing.T, e *env) string {
	t.Helper()
	t.Setenv("GIT_CONFIG_GLOBAL", filepath.Join(e.dir, "gitconfig"))
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	repo := filepath.Join(e.dir, "drivers")
	if err := os.MkdirAll(filepath.Join(repo, ".slicer"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repo, ".slicer", ".gitattributes"), []byte("index.json merge=slicer-index\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if out, err := exec.Command("git", "-C", repo, "init", "-q").CombinedOutput(); err != nil {
		t.Fatalf("git init: %v\n%s", err, out)
	}
	return repo
}

// TestProjectsAddConfiguresMergeDrivers: projects.add runs slicer setup-git and
// its lines for a project with unconfigured merge drivers (S1647).
func TestProjectsAddConfiguresMergeDrivers(t *testing.T) {
	e := newEnv(t)
	e.writeRegistry(t, 7)
	repo := mergeDriverRepo(t, e)
	fake := clitest.Install(t, clitest.Route{Tool: "slicer", Args: []string{"setup-git", "--root", repo}, Stdout: "git config merge.slicer-index.driver true\n"})
	e.deps = &engine.Deps{Slicer: slicercli.Client{Bin: fake.Bin("slicer")}}
	e.start(t)
	c := e.dial(t)

	p, err := c.AddProject(context.Background(), repo, "")
	if err != nil || p.Name != "drivers" || p.Path != repo {
		t.Fatalf("add: %+v, %v", p, err)
	}
	out, err := exec.Command("git", "-C", repo, "config", "--get", "merge.slicer-index.driver").CombinedOutput()
	if got := strings.TrimSpace(string(out)); err != nil || got != "true" {
		t.Errorf("merge.slicer-index.driver = %q, %v; want true", got, err)
	}
	if calls := fake.CallsTo("slicer"); len(calls) != 1 {
		t.Errorf("slicer calls: %+v", calls)
	}
}

// TestProjectsAddSucceedsWhenSetupGitFails: a failed setup-git does not stop
// the add (S1647).
func TestProjectsAddSucceedsWhenSetupGitFails(t *testing.T) {
	e := newEnv(t)
	e.writeRegistry(t, 7)
	repo := mergeDriverRepo(t, e)
	fake := clitest.Install(t, clitest.Route{Tool: "slicer", Args: []string{"setup-git", "--root", repo}, Stderr: "setup-git broke", Exit: 1})
	e.deps = &engine.Deps{Slicer: slicercli.Client{Bin: fake.Bin("slicer")}}
	e.start(t)
	c := e.dial(t)

	p, err := c.AddProject(context.Background(), repo, "")
	if err != nil || p.Name != "drivers" {
		t.Fatalf("add: %+v, %v", p, err)
	}
	if calls := fake.CallsTo("slicer"); len(calls) != 1 {
		t.Errorf("setup-git was not tried: %+v", calls)
	}
	list, err := c.Projects(context.Background())
	if err != nil || len(list) != 1 || list[0].Name != "drivers" {
		t.Fatalf("list: %+v, %v", list, err)
	}
	saved, err := registry.Load(e.regPath)
	if err != nil || len(saved.Projects) != 1 || saved.Projects[0].Path != repo {
		t.Fatalf("saved registry: %+v, %v", saved, err)
	}
}

func TestProjectsRmRefusesAnUnfinishedRun(t *testing.T) {
	states := []string{
		runrec.StateSetup, runrec.StateImplement, runrec.StateChecks,
		runrec.StateReview, runrec.StateArchitect, runrec.StateGate,
		runrec.StateAwaitingApproval, runrec.StateCommit, runrec.StateFinish,
		runrec.StatePaused, runrec.StateQueued,
	}
	for _, state := range states {
		t.Run(state, func(t *testing.T) {
			d, store, p := runDaemon(t, nil)
			for _, id := range []string{"z-run", "a-run"} {
				if _, err := store.Create(runrec.Record{ID: id, Project: p.Name, State: state}); err != nil {
					t.Fatal(err)
				}
			}
			// An unavailable managed run has no engine; use its stored record.
			d.runs.runs["z-run"] = &managedRun{failure: errors.New("unavailable")}
			_, err := d.handle(context.Background(), MethodProjectsRm, json.RawMessage(`{"name":"p"}`))
			var re *ipc.Error
			if !errors.As(err, &re) || re.Code != "project_busy" || re.Message != "project p has unfinished runs: a-run, z-run" {
				t.Fatalf("unfinished runs: %v", err)
			}
			f, err := registry.Load(d.registryPath())
			if err != nil || len(f.Projects) != 1 || f.Projects[0].Name != p.Name {
				t.Fatalf("refusal changed registry: %+v, %v", f, err)
			}
		})
	}
}

func TestProjectsRmAllowsOnlyFinalRuns(t *testing.T) {
	d, store, p := runDaemon(t, nil)
	for _, state := range []string{runrec.StateCommitted, runrec.StateStopped} {
		if _, err := store.Create(runrec.Record{ID: state, Project: p.Name, State: state}); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := store.Create(runrec.Record{ID: "other", Project: "other", State: runrec.StateImplement}); err != nil {
		t.Fatal(err)
	}
	if err := d.removeProject(p.Name); err != nil {
		t.Fatal(err)
	}
	f, err := registry.Load(d.registryPath())
	if err != nil || len(f.Projects) != 0 {
		t.Fatalf("project not removed: %+v, %v", f, err)
	}
}

func TestProjectsRmUsesEngineSnapshot(t *testing.T) {
	for _, live := range []string{runrec.StatePaused, runrec.StateStopped} {
		t.Run(live, func(t *testing.T) {
			d, store, p := runDaemon(t, nil)
			r, err := store.Create(runrec.Record{ID: "live", Project: p.Name, State: live})
			if err != nil {
				t.Fatal(err)
			}
			d.runs.runs["live"] = &managedRun{engine: engine.Load(d.runDeps(p), p, r)}
			// A separate handle changes disk while the engine keeps its snapshot.
			disk, err := store.Open("live")
			if err != nil {
				t.Fatal(err)
			}
			if err := disk.Update(func(rec *runrec.Record) {
				if live == runrec.StatePaused {
					rec.State = runrec.StateStopped
				} else {
					rec.State = runrec.StatePaused
				}
			}); err != nil {
				t.Fatal(err)
			}
			err = d.removeProject(p.Name)
			if live == runrec.StateStopped {
				if err != nil {
					t.Fatalf("final engine snapshot: %v", err)
				}
			} else {
				var re *ipc.Error
				if !errors.As(err, &re) || re.Code != "project_busy" || re.Message != "project p has unfinished runs: live" {
					t.Fatalf("unfinished engine snapshot: %v", err)
				}
			}
		})
	}
}

func TestProjectsRmFailsClosedOnStoreError(t *testing.T) {
	d, store, p := runDaemon(t, nil)
	r, err := store.Create(runrec.Record{ID: "broken", Project: p.Name, State: runrec.StateStopped})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(store.RunDir(r.Snapshot().ID), "run.json"), []byte("invalid"), 0o600); err != nil {
		t.Fatal(err)
	}
	var re *ipc.Error
	if err := d.removeProject(p.Name); !errors.As(err, &re) || re.Code != ipc.CodeInternal || !strings.Contains(re.Message, "broken") {
		t.Fatalf("store failure: %v", err)
	}
	f, err := registry.Load(d.registryPath())
	if err != nil || len(f.Projects) != 1 || f.Projects[0].Name != p.Name {
		t.Fatalf("store failure changed registry: %+v, %v", f, err)
	}
}

func TestConcurrentAddsAreAllKept(t *testing.T) {
	e := newEnv(t)
	e.writeRegistry(t, 0)
	e.start(t)
	const n = 12
	var wg sync.WaitGroup
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			c, err := Dial(context.Background(), e.paths.Socket)
			if err != nil {
				t.Error(err)
				return
			}
			defer c.Close()
			dir := filepath.Join(e.dir, fmt.Sprintf("proj%d", i))
			if err := os.Mkdir(dir, 0o755); err != nil {
				t.Error(err)
				return
			}
			if _, err := c.AddProject(context.Background(), dir, ""); err != nil {
				t.Error(err)
			}
		}()
	}
	wg.Wait()
	saved, err := registry.Load(e.regPath)
	if err != nil || len(saved.Projects) != n {
		t.Fatalf("saved %d projects, want %d: %v", len(saved.Projects), n, err)
	}
}

func TestMissingRegistryIsEmptyAndNeverWrittenByReads(t *testing.T) {
	e := newEnv(t)
	e.regPath = filepath.Join(e.dir, "missing", "projects.json")
	e.start(t)
	c := e.dial(t)
	list, err := c.Projects(context.Background())
	if err != nil || list == nil || len(list) != 0 {
		t.Fatalf("projects: %+v, %v", list, err)
	}
	status, err := c.Status(context.Background(), "")
	if err != nil || len(status.Projects) != 0 {
		t.Fatalf("status: %+v, %v", status, err)
	}
	var snapshot SnapshotResult
	err = c.Call(context.Background(), MethodSnapshot, SnapshotParams{Project: "missing"}, &snapshot)
	if ipc.ErrorOf(err).Code != CodeNotFound {
		t.Fatalf("snapshot: %v", err)
	}
	if _, err := os.Stat(filepath.Dir(e.regPath)); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("registry directory created: %v", err)
	}
}

func TestBrokenRegistryIsAnErrorNotAnExit(t *testing.T) {
	e := newEnv(t)
	os.WriteFile(e.regPath, []byte(`{"version": 2, "projects": [], "bogus": 1}`), 0o644)
	r := e.start(t)
	var re *ipc.Error
	_, err := e.dial(t).Projects(context.Background())
	if !errors.As(err, &re) || re.Code != CodeRegistry || !strings.Contains(re.Message, "bogus") {
		t.Fatalf("broken registry: %v", err)
	}
	r.stays(t, "daemon exited on a broken registry")
}

func TestUnknownMethodAndBadParams(t *testing.T) {
	e := newEnv(t)
	e.writeRegistry(t, 0)
	e.start(t)
	raw, err := ipc.Dial(context.Background(), e.paths.Socket)
	if err != nil {
		t.Fatal(err)
	}
	defer raw.Close()
	var re *ipc.Error
	if err := raw.Call(context.Background(), "wave.nope", nil, nil); !errors.As(err, &re) || re.Code != CodeUnknownMethod || !strings.Contains(re.Message, "wave.nope") {
		t.Fatalf("unknown method: %v", err)
	}
	if err := raw.Call(context.Background(), MethodProjectsAdd, []int{1}, nil); !errors.As(err, &re) || re.Code != CodeBadParams {
		t.Fatalf("bad params: %v", err)
	}
	if err := raw.Call(context.Background(), MethodProjectsAdd, map[string]any{"path": "/p/x", "nme": "typo"}, nil); !errors.As(err, &re) || re.Code != CodeBadParams || !strings.Contains(re.Message, "nme") {
		t.Fatalf("unknown param key: %v", err)
	}
}

// ---- the snapshot cache, subscriptions and notices (S15) ----

func TestMain(m *testing.M) {
	configDir, err := os.MkdirTemp("", "ork-config")
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	if err := os.Setenv("XDG_CONFIG_HOME", configDir); err != nil {
		os.RemoveAll(configDir)
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	blockedGitMain()
	clitest.Main()
	code := clitest.Run(m)
	os.RemoveAll(configDir)
	os.Exit(code)
}

var epoch = time.Date(2026, 10, 19, 12, 0, 0, 0, time.UTC)

// Now is the fake clock's time: epoch plus the time advanced so far.
func (c *fakeClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return epoch.Add(c.now)
}

// settle gives calls that were started a moment to run.
func settle() { time.Sleep(50 * time.Millisecond) }

// notices reads a subscribed connection's notices into a channel until the
// test ends.
func notices(t *testing.T, c *Client) <-chan SnapshotChanged {
	t.Helper()
	ch := make(chan SnapshotChanged, 100)
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	go func() {
		for {
			n, err := c.Next(ctx)
			if err != nil {
				return
			}
			ch <- n
		}
	}()
	return ch
}

// advanceFiveSeconds moves the fake clock on by 5 s and lets the calls it
// started run.
func advanceFiveSeconds(e *env) {
	e.clock.Advance(5 * time.Second)
	settle()
}

var alphaItems = source.Snapshot{
	Items:   source.Result[[]slicercli.Item]{Value: []slicercli.Item{{ID: "S1", Title: "one"}}},
	Goals:   source.Result[*slicercli.Goals]{Value: &slicercli.Goals{}},
	Runs:    source.Result[[]slicercli.RelayRun]{Value: []slicercli.RelayRun{}},
	Open:    source.Result[[]adjcli.Record]{Value: []adjcli.Record{}},
	Decided: source.Result[[]adjcli.Record]{Value: []adjcli.Record{}},
}

func TestTwoClientsReadingAtOnceMakeOneCallPerPart(t *testing.T) {
	e := newEnv(t)
	e.writeRegistry(t, 0, registry.Project{Name: "alpha", Path: "/p/alpha", Adj: true})
	const root = "/p/alpha"
	fake := clitest.Install(t,
		// Items, goals and runs are read with one batched snapshot call (S335).
		clitest.Route{Tool: "slicer", Args: []string{"snapshot", "--json", "--lean", "--parts", "items,goals,runs", "--root", root},
			Stdout: `{"snapshot":2,"projects":[{"root":"/p/alpha","revision":"r","parts":{` +
				`"items":{"revision":"i","fingerprint":null,"value":[]},` +
				`"goals":{"revision":"g","fingerprint":null,"value":{}},` +
				`"runs":{"revision":"u","fingerprint":null,"value":{"runs":[]}}},"error":null}]}`},
		clitest.Route{Tool: "slicer", Args: []string{"deps", "--json", "--lean", "--root", root}, Stdout: "[]"},
		clitest.Route{Tool: "slicer", Args: []string{"relay-run", "list", "--json", "--lean", "--root", root}, Stdout: `{"runs":[]}`},
		clitest.Route{Tool: "adj", Args: []string{"inbox", "--json", "--root", root}, Stdout: `{"records":[]}`},
		clitest.Route{Tool: "adj", Args: []string{"list", "--json", "--status", "decided", "--root", root}, Stdout: `{"records":[]}`},
		clitest.Route{Tool: "git", Args: []string{"-C", root, "rev-parse", "HEAD"}, Stdout: "h1\n"},
	)
	direct := source.NewDirect(slicercli.Client{Bin: fake.Bin("slicer")}, adjcli.Client{Bin: fake.Bin("adj")})
	direct.Git = fake.Bin("git")
	e.fetch = direct
	e.start(t)

	c1, c2 := e.dial(t), e.dial(t)
	var wg sync.WaitGroup
	for _, c := range []*Client{c1, c2} {
		wg.Add(1)
		go func() {
			defer wg.Done()
			c.Snapshot(context.Background(), registry.Project{Name: "alpha"})
		}()
	}
	wg.Wait()
	waitFor(t, "git HEAD read", func() bool { return len(fake.CallsTo("git")) == 1 })
	settle()
	// Cached parts still share one call, and the items, goals and runs parts
	// share one batched snapshot call. Board runs are read per snapshot.
	snap, active, board := 0, 0, 0
	for _, call := range fake.CallsTo("slicer") {
		switch {
		case len(call.Args) > 0 && call.Args[0] == "snapshot":
			snap++
		case len(call.Args) > 0 && call.Args[0] == "relay-run":
			if slices.Contains(call.Args, "--active") {
				active++
			} else {
				board++
			}
		}
	}
	if snap != 1 || active != 0 || board != 2 {
		t.Fatalf("snapshot %d, active %d, board %d", snap, active, board)
	}
	for _, tc := range []struct {
		tool  string
		verbs int
	}{{"slicer", 4}, {"adj", 2}, {"git", 1}} { // slicer: one snapshot, deps, two board reads
		if n := len(fake.CallsTo(tc.tool)); n != tc.verbs {
			t.Errorf("%s calls for two snapshots: %d, want %d (one per part)", tc.tool, n, tc.verbs)
		}
	}
}

func TestVisibleProjectRefreshesEvery5sAndOthersEvery30s(t *testing.T) {
	e := newEnv(t)
	twoProjects(t, e)
	e.src.put("alpha", alphaItems)
	e.src.put("beta", alphaItems)
	r := e.start(t)
	c := e.dial(t)
	ctx := context.Background()
	c.Snapshot(ctx, registry.Project{Name: "alpha"})
	c.Snapshot(ctx, registry.Project{Name: "beta"})

	sub := e.dial(t)
	if err := sub.Subscribe(ctx, []string{"alpha"}); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "alpha goals read on tab open", func() bool { return e.src.count("goals alpha") == 2 })

	for step := 1; step <= 6; step++ { // 5 s to 30 s
		e.clock.Advance(5 * time.Second)
		want := step + 1 // one cold read, then one per 5 s step
		waitFor(t, fmt.Sprintf("visible items read %d times", want), func() bool {
			return e.src.count("items alpha") == want
		})
		// The read of this tick must end before the clock moves on: a read still
		// running then makes the next due read pending, and that one is skipped.
		at := epoch.Add(time.Duration(5*step) * time.Second)
		waitFor(t, "items read at this tick ended", func() bool {
			return c.Snapshot(ctx, registry.Project{Name: "alpha"}).Items.ReadAt.Equal(at)
		})
	}
	waitFor(t, "other project's items read twice by 30 s", func() bool { return e.src.count("items beta") == 2 })

	// The subscriber leaves: no TUI is attached, so nothing is read on a timer
	// (S336, adj 301).
	sub.Close()
	waitFor(t, "the subscriber's projects dropped", func() bool {
		r.d.subsMu.Lock()
		defer r.d.subsMu.Unlock()
		return len(r.d.focus) == 0
	})
	e.clock.Advance(10 * time.Minute)
	settle()
	if n := e.src.count("items alpha"); n != 7 {
		t.Fatalf("items read in 10 minutes after the subscriber left: %d reads, want 7", n)
	}
	if n := e.src.count("items beta"); n != 2 {
		t.Fatalf("beta's items read in 10 minutes after the subscriber left: %d reads, want 2", n)
	}
}

// With no TUI attached the daemon reads nothing on a timer. A TUI that
// attaches gets one read of each part of the projects it shows (S336, adj 301).
func TestDaemonReadsNothingOnATimerUntilATUIAttaches(t *testing.T) {
	e := newEnv(t)
	twoProjects(t, e)
	e.src.put("alpha", alphaItems)
	e.src.put("beta", alphaItems)
	e.start(t)
	c := e.dial(t)
	ctx := context.Background()
	c.Snapshot(ctx, registry.Project{Name: "alpha"})
	c.Snapshot(ctx, registry.Project{Name: "beta"})

	e.clock.Advance(10 * time.Minute)
	settle()
	for _, k := range []string{"items alpha", "items beta", "runs alpha", "goals alpha", "decided alpha"} {
		if n := e.src.count(k); n != 1 {
			t.Fatalf("%s read %d times in 10 minutes with no TUI attached, want 1", k, n)
		}
	}

	sub := e.dial(t)
	if err := sub.Subscribe(ctx, []string{"alpha"}); err != nil {
		t.Fatal(err)
	}
	for _, k := range []string{"items alpha", "runs alpha", "goals alpha", "decided alpha"} {
		waitFor(t, k+" read on attach", func() bool { return e.src.count(k) == 2 })
	}
	settle()
	for _, k := range []string{"items alpha", "runs alpha", "goals alpha", "decided alpha"} {
		if n := e.src.count(k); n != 2 {
			t.Errorf("%s read %d times on attach, want 2", k, n)
		}
	}
	if n := e.src.count("items beta"); n != 1 {
		t.Errorf("beta's items read %d times on attach, want 1 (not shown)", n)
	}
}

func TestSubscriberGetsANoticeOnlyWhenAPartChanges(t *testing.T) {
	e := newEnv(t)
	twoProjects(t, e)
	e.src.put("alpha", alphaItems)
	r := e.start(t)
	e.dial(t).Snapshot(context.Background(), registry.Project{Name: "alpha"})
	// Snapshot does not wait for the Head read that the cache starts with the
	// others. The first Head read ends in checkMerged, which sends a Runs notice
	// (landed.go, S747). Wait for that read before subscribing so the notice
	// cannot reach the new subscriber.
	p, err := r.d.registered("alpha")
	if err != nil {
		t.Fatal(err)
	}
	r.d.cache.Get(context.Background(), p, source.Head)

	sub := e.dial(t)
	if err := sub.Subscribe(context.Background(), []string{"alpha"}); err != nil {
		t.Fatal(err)
	}
	ch := notices(t, sub)
	settle()
	select {
	case n := <-ch:
		t.Fatalf("a notice for a subscription with nothing changed: %+v", n)
	default:
	}

	changed := alphaItems
	changed.Items = source.Result[[]slicercli.Item]{Value: []slicercli.Item{{ID: "S1"}, {ID: "S2"}}}
	e.src.put("alpha", changed)
	advanceFiveSeconds(e)
	select {
	case n := <-ch:
		if n.Project != "alpha" || len(n.Parts) != 1 || n.Parts[0] != "items" {
			t.Fatalf("notice: %+v, want alpha's items", n)
		}
	case <-time.After(testWait):
		t.Fatal("no notice when the items changed")
	}

	advanceFiveSeconds(e) // the same items again
	select {
	case n := <-ch:
		t.Fatalf("a notice for unchanged items: %+v", n)
	case <-time.After(100 * time.Millisecond):
	}
}

// headGate blocks a Head read until the gate is opened and passes every other
// call to the stub.
type headGate struct {
	*stubSource
	gate chan struct{}
}

func (g headGate) Fetch(ctx context.Context, p registry.Project, part source.Part) (any, error) {
	if part == source.Head {
		select {
		case <-g.gate:
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
	return g.stubSource.Fetch(ctx, p, part)
}

func TestFirstHeadReadSendsOneRunsNoticeToALateSubscriber(t *testing.T) {
	e := newEnv(t)
	twoProjects(t, e)
	e.src.put("alpha", alphaItems)
	g := headGate{stubSource: e.src, gate: make(chan struct{})}
	e.fetch = g
	var once sync.Once
	open := func() { once.Do(func() { close(g.gate) }) }
	t.Cleanup(open)
	e.start(t)
	e.dial(t).Snapshot(context.Background(), registry.Project{Name: "alpha"})

	sub := e.dial(t)
	if err := sub.Subscribe(context.Background(), []string{"alpha"}); err != nil {
		t.Fatal(err)
	}
	ch := notices(t, sub)
	open() // the first Head read ends now, after the subscription
	select {
	case n := <-ch:
		if n.Project != "alpha" || !reflect.DeepEqual(n.Parts, []string{"runs"}) {
			t.Fatalf("notice: %+v, want alpha's runs", n)
		}
	case <-time.After(testWait):
		t.Fatal("no notice from the first Head read")
	}
	settle()
	select {
	case n := <-ch:
		t.Fatalf("a second notice: %+v", n)
	default:
	}
}

func TestStaleValueKeepsTheLastGoodValueWithItsErrorAndAge(t *testing.T) {
	e := newEnv(t)
	twoProjects(t, e)
	e.src.put("alpha", alphaItems)
	e.start(t)
	c := e.dial(t)
	ctx := context.Background()
	c.Snapshot(ctx, registry.Project{Name: "alpha"})
	if err := e.dial(t).Subscribe(ctx, []string{"alpha"}); err != nil {
		t.Fatal(err)
	}

	failing := alphaItems
	failing.Items = source.Result[[]slicercli.Item]{Err: &clirun.ToolError{Code: "io", Message: "disk gone"}}
	e.src.put("alpha", failing)
	e.clock.Advance(5 * time.Second) // the items are read again at 5 s, and fail
	waitFor(t, "items failed at 5 s", func() bool {
		st, err := c.Status(ctx, "alpha")
		return err == nil && st.Projects[0].Parts["items"].Stale
	})

	snap := c.Snapshot(ctx, registry.Project{Name: "alpha"})
	if len(snap.Items.Value) != 1 || snap.Items.Value[0].ID != "S1" {
		t.Fatalf("the last good items were lost: %+v", snap.Items)
	}
	var re *ipc.Error
	if !errors.As(snap.Items.Err, &re) || re.Code != "io" {
		t.Fatalf("items error: %v", snap.Items.Err)
	}
	if !snap.Items.Stale() || !snap.Items.ReadAt.Equal(epoch) {
		t.Fatalf("items stale %v, read at %v; want stale, read at %v", snap.Items.Stale(), snap.Items.ReadAt, epoch)
	}

	st, err := c.Status(ctx, "alpha")
	if err != nil {
		t.Fatal(err)
	}
	items := st.Projects[0].Parts["items"]
	if !items.Stale || items.AgeMs != 5000 || items.Error == nil || items.Error.Code != "io" {
		t.Fatalf("status items: %+v, want stale, 5000 ms old, code io", items)
	}
}

func TestRefreshReadsEveryPartNowAndUnknownProjectsAreRefused(t *testing.T) {
	e := newEnv(t)
	twoProjects(t, e)
	e.src.put("alpha", alphaItems)
	e.start(t)
	c := e.dial(t)
	ctx := context.Background()
	c.Snapshot(ctx, registry.Project{Name: "alpha"})

	e.src.put("alpha", source.Snapshot{Items: source.Result[[]slicercli.Item]{Value: []slicercli.Item{{ID: "S2"}}}})
	if err := c.Refresh(ctx, "alpha"); err != nil {
		t.Fatal(err)
	}
	if n := e.src.count("items alpha"); n != 2 {
		t.Fatalf("items read %d times after an explicit refresh, want 2", n)
	}
	snap := c.Snapshot(ctx, registry.Project{Name: "alpha"})
	if len(snap.Items.Value) != 1 || snap.Items.Value[0].ID != "S2" {
		t.Fatalf("items after refresh: %+v", snap.Items.Value)
	}

	var re *ipc.Error
	if err := c.Refresh(ctx, "gone"); !errors.As(err, &re) || re.Code != CodeNotFound {
		t.Fatalf("refresh of an unknown project: %v", err)
	}
	if err := e.dial(t).Subscribe(ctx, []string{"gone"}); !errors.As(err, &re) || re.Code != CodeNotFound {
		t.Fatalf("subscribe to an unknown project: %v", err)
	}
}

func TestShutdownStopsRefreshesAndCalls(t *testing.T) {
	e := newEnv(t)
	twoProjects(t, e)
	e.src.put("alpha", alphaItems)
	r := e.start(t)
	sub := e.dial(t)
	if err := sub.Subscribe(context.Background(), []string{"alpha"}); err != nil {
		t.Fatal(err)
	}
	settle()
	r.stop()
	r.waitExit(t)
	if n := e.clock.Pending(); n != 0 {
		t.Fatalf("%d timers still pending after the daemon exited", n)
	}
	before := e.src.callCount()
	e.clock.Advance(time.Minute)
	settle()
	if after := e.src.callCount(); after != before {
		t.Fatalf("%d calls after the daemon exited, want none", after-before)
	}
}

// count returns how many calls had the text "part project".
func (s *stubSource) count(call string) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	n := 0
	for _, c := range s.calls {
		if c == call {
			n++
		}
	}
	return n
}

func TestRemovedProjectIsNoLongerRead(t *testing.T) {
	e := newEnv(t)
	twoProjects(t, e)
	e.src.put("beta", alphaItems)
	e.start(t)
	c := e.dial(t)
	ctx := context.Background()
	c.Snapshot(ctx, registry.Project{Name: "beta"})
	if err := c.RemoveProject(ctx, "beta"); err != nil {
		t.Fatal(err)
	}
	settle()
	before := e.src.count("items beta")
	e.clock.Advance(time.Minute)
	settle()
	if after := e.src.count("items beta"); after != before {
		t.Fatalf("a removed project was read %d more times, want none", after-before)
	}
}

func TestAgeOfAPartReadJustNowIsOnTheWire(t *testing.T) {
	e := newEnv(t)
	twoProjects(t, e)
	e.src.put("alpha", alphaItems)
	e.start(t)
	c := e.dial(t)
	ctx := context.Background()
	c.Snapshot(ctx, registry.Project{Name: "alpha"})
	st, err := c.Status(ctx, "alpha")
	if err != nil {
		t.Fatal(err)
	}
	// A value 0 ms old is still read: its age must be on the wire, not omitted
	// the way a part that was never read is.
	b, err := json.Marshal(st.Projects[0].Parts["items"])
	if err != nil || !strings.Contains(string(b), `"age_ms":0`) {
		t.Fatalf("a part read at this instant has no age_ms on the wire: %s, %v", b, err)
	}
}

// ---- wave reads for the Waves screen (S81) ----

// waveRoot is the path the wave read tests register project "p" at.
const waveRoot = "/p/waves"

// readDaemon is runDaemon for the wave reads: project "p" at waveRoot, and a
// fake slicer that answers the given routes. The fake is lastFake.
func readDaemon(t *testing.T, routes ...clitest.Route) *Daemon {
	t.Helper()
	dir := t.TempDir()
	reg := filepath.Join(dir, "projects.json")
	if err := registry.Save(reg, &registry.File{Version: registry.Version, Projects: []registry.Project{{Name: "p", Path: waveRoot}}}); err != nil {
		t.Fatal(err)
	}
	fake := clitest.Install(t, routes...)
	lastFake = fake
	deps := engine.Deps{Slicer: slicercli.Client{Bin: fake.Bin("slicer")}}
	d := New(Config{Paths: PathsIn(filepath.Join(dir, "state")), RegistryPath: reg, Source: &stubSource{}, Engine: &deps})
	t.Cleanup(d.cache.Close)
	t.Cleanup(d.closeRuns)
	return d
}

// recordedSlicer is the path of a recorded slicer answer.
func recordedSlicer(name string) string {
	return filepath.Join("..", "..", "testdata", "cli", "slicer", name)
}

func TestWaveSuggestReturnsPlanParallel(t *testing.T) {
	d := readDaemon(t, clitest.Route{Tool: "slicer", Args: []string{"plan-parallel", "--json", "--lean", "--root", waveRoot}, File: recordedSlicer("plan-parallel.json")})
	var got, want slicercli.ParallelPlan
	if err := json.Unmarshal(request(t, d, "wave.suggest", `{"project":"p"}`), &got); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(recordedSlicer("plan-parallel.json"))
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(raw, &want); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, want) || got.Width != 4 || len(got.Waves) != 14 {
		t.Fatalf("suggest: %+v, want %+v", got, want)
	}
	// The engine rule reads each placed item with show (S218); the plan itself
	// is read once. This fake answers no show, so those reads fail open.
	plans := 0
	for _, c := range lastFake.CallsTo("slicer") {
		if len(c.Args) > 0 && c.Args[0] == "plan-parallel" {
			plans++
		}
	}
	if plans != 1 {
		t.Fatalf("plan-parallel calls: %d in %+v", plans, lastFake.CallsTo("slicer"))
	}
}

func TestWaveSuggestKeepsSlicerErrorCode(t *testing.T) {
	d := readDaemon(t, clitest.Route{Tool: "slicer", Args: []string{"plan-parallel", "--json", "--lean", "--root", waveRoot}, Exit: 2, File: recordedSlicer("plan-parallel-error.json")})
	_, err := d.handle(context.Background(), "wave.suggest", json.RawMessage(`{"project":"p"}`))
	raw, rerr := os.ReadFile(recordedSlicer("plan-parallel-error.json"))
	if rerr != nil {
		t.Fatal(rerr)
	}
	var recorded struct {
		Error struct {
			Code    string `json:"code"`
			Message string `json:"message"`
		} `json:"error"`
	}
	if err := json.Unmarshal(raw, &recorded); err != nil {
		t.Fatal(err)
	}
	got := ipc.ErrorOf(err)
	if got == nil || got.Code != "usage" || got.Code != recorded.Error.Code || got.Message != recorded.Error.Message {
		t.Fatalf("error: %+v, want code %q and message %q", got, recorded.Error.Code, recorded.Error.Message)
	}
}

func TestWaveOverlapReturnsSharedPaths(t *testing.T) {
	d := readDaemon(t, clitest.Route{Tool: "slicer", Args: []string{"deps", "--overlap", "S60", "S52", "--json", "--lean", "--root", waveRoot}, File: recordedSlicer("deps-overlap.json")})
	var got struct {
		Overlap []struct {
			A      string   `json:"a"`
			B      string   `json:"b"`
			Shared []string `json:"shared"`
		} `json:"overlap"`
	}
	if err := json.Unmarshal(request(t, d, "wave.overlap", `{"project":"p","items":["S60","S52"]}`), &got); err != nil {
		t.Fatal(err)
	}
	if len(got.Overlap) != 1 || got.Overlap[0].A != "S60" || got.Overlap[0].B != "S52" || !reflect.DeepEqual(got.Overlap[0].Shared, []string{"internal/cli/run.go", "docs/dashboard.md"}) {
		t.Fatalf("overlap: %+v", got)
	}
	if calls := lastFake.CallsTo("slicer"); len(calls) != 1 {
		t.Fatalf("calls: %+v", calls)
	}
}

func TestWaveOverlapNeedsTwoItems(t *testing.T) {
	d := readDaemon(t)
	for _, raw := range []string{`{"project":"p"}`, `{"project":"p","items":[]}`, `{"project":"p","items":["S60"]}`} {
		_, err := d.handle(context.Background(), "wave.overlap", json.RawMessage(raw))
		var re *ipc.Error
		if !errors.As(err, &re) || re.Code != CodeBadParams {
			t.Fatalf("%s: error %v, want bad_params", raw, err)
		}
	}
	if calls := lastFake.CallsTo("slicer"); len(calls) != 0 {
		t.Fatalf("slicer was called: %+v", calls)
	}
}

// The client methods over the socket: the codes and the tool's message come
// back as the wire carries them, and each request runs slicer again.
func TestWaveReadsOverTheSocket(t *testing.T) {
	e := newEnv(t)
	e.writeRegistry(t, 0, registry.Project{Name: "p", Path: waveRoot}, registry.Project{Name: "q", Path: "/p/q"})
	fake := clitest.Install(t,
		clitest.Route{Tool: "slicer", Args: []string{"plan-parallel", "--json", "--lean", "--root", waveRoot}, File: recordedSlicer("plan-parallel.json")},
		clitest.Route{Tool: "slicer", Args: []string{"plan-parallel", "--json", "--lean", "--root", "/p/q"}, Exit: 2, File: recordedSlicer("plan-parallel-error.json")},
		clitest.Route{Tool: "slicer", Args: []string{"deps", "--overlap", "S60", "S52", "--json", "--lean", "--root", waveRoot}, File: recordedSlicer("deps-overlap.json")},
	)
	e.deps = &engine.Deps{Slicer: slicercli.Client{Bin: fake.Bin("slicer")}}
	e.start(t)
	c := e.dial(t)
	ctx := context.Background()

	plan, err := c.WaveSuggest(ctx, "p")
	if err != nil || plan.Width != 4 || len(plan.Waves) != 14 {
		t.Fatalf("suggest: %+v, %v", plan, err)
	}
	if _, err := c.WaveSuggest(ctx, "p"); err != nil {
		t.Fatal(err)
	}
	// The engine rule also reads each placed item with show (S218); those reads
	// fail open here, since the fake has no show route. The plan itself is read
	// once per request, never cached.
	plans := 0
	for _, call := range fake.CallsTo("slicer") {
		if len(call.Args) > 0 && call.Args[0] == "plan-parallel" {
			plans++
		}
	}
	if plans != 2 {
		t.Fatalf("two suggest requests made %d plan-parallel calls, want 2: %+v", plans, fake.CallsTo("slicer"))
	}
	ov, err := c.WaveOverlap(ctx, "p", []string{"S60", "S52"})
	if err != nil || len(ov.Overlap) != 1 || !reflect.DeepEqual(ov.Overlap[0].Shared, []string{"internal/cli/run.go", "docs/dashboard.md"}) {
		t.Fatalf("overlap: %+v, %v", ov, err)
	}

	var re *ipc.Error
	if _, err := c.WaveSuggest(ctx, "q"); !errors.As(err, &re) || re.Code != "usage" ||
		re.Message != "plan-parallel needs files_section: name the section that lists an item's files with `slicer config files_section NAME`" {
		t.Fatalf("tool error over the socket: %v", err)
	}
	if _, err := c.WaveSuggest(ctx, "nope"); !errors.As(err, &re) || re.Code != CodeNotFound {
		t.Fatalf("unknown project: %v", err)
	}
	if _, err := c.WaveOverlap(ctx, "p", []string{"S60"}); !errors.As(err, &re) || re.Code != CodeBadParams {
		t.Fatalf("one item: %v", err)
	}
}

func TestWaveReadsUnknownProject(t *testing.T) {
	d := readDaemon(t)
	for _, tc := range []struct{ method, raw string }{
		{"wave.suggest", `{"project":"nope"}`},
		{"wave.overlap", `{"project":"nope","items":["S60","S52"]}`},
	} {
		_, err := d.handle(context.Background(), tc.method, json.RawMessage(tc.raw))
		var re *ipc.Error
		if !errors.As(err, &re) || re.Code != CodeNotFound || !strings.Contains(re.Message, "nope") {
			t.Fatalf("%s: error %v, want not_found", tc.method, err)
		}
	}
	if calls := lastFake.CallsTo("slicer"); len(calls) != 0 {
		t.Fatalf("slicer was called: %+v", calls)
	}
}

func TestProjectStatusStaleRelays(t *testing.T) {
	stale := slicercli.RelayRun{ID: "stale-ledger", Items: []string{"S308"}, State: "stale", Worktree: "/projects/ork/.worktrees/S308", BeganAt: "2026-11-08T00:00:00Z", UpdatedAt: "2026-11-08T00:10:00Z", Counts: slicercli.Counts{Steps: 3}}
	active := slicercli.RelayRun{ID: "active-ledger", Items: []string{"S30"}, State: "active", Counts: slicercli.Counts{Steps: 1, Running: 1}, Steps: []slicercli.Step{{Role: "implementer", Phase: "start", Task: "Implement S30"}}}
	wantStale := Relay{ID: stale.ID, Items: stale.Items, State: "stale", Worktree: stale.Worktree, BeganAt: stale.BeganAt, UpdatedAt: stale.UpdatedAt, Steps: 3}
	for _, mixed := range []bool{false, true} {
		t.Run(fmt.Sprintf("mixed=%t", mixed), func(t *testing.T) {
			snap := source.Snapshot{BoardRuns: source.Result[[]slicercli.RelayRun]{Value: []slicercli.RelayRun{stale, {ID: "ended-ledger", State: "ended"}}}}
			want := []Relay{wantStale}
			if mixed {
				snap.Runs.Value = []slicercli.RelayRun{active}
				want = append([]Relay{{ID: active.ID, Items: active.Items, State: "active", Steps: 1, Running: 1, RunningStep: &RelayStep{Role: "implementer", Phase: "start", Task: "Implement S30"}}}, want...)
			}
			got := projectStatus(registry.Project{Name: "ork"}, snap, time.Now()).ActiveRelays
			if !reflect.DeepEqual(got, want) {
				t.Fatalf("active relays: got %+v, want %+v", got, want)
			}
		})
	}
}

func TestProjectStatusRelaySteps(t *testing.T) {
	steps := []slicercli.Step{
		{Role: "orchestrator", Vendor: "claude", Model: "sonnet", Phase: "start", Task: "Run relay"},
		{Role: "implementer", Vendor: "codex", Model: "gpt-6.1", Phase: "start", Task: "Implement S30"},
		{Role: "implementer", Phase: "fail", Task: "Earlier failure"},
		{Role: "reviewer", Vendor: "claude", Model: "opus", Phase: "fail", Task: "Review S30"},
		{Role: "gate", Phase: "done", Task: "Finished gate"},
	}
	ps := projectStatus(registry.Project{Name: "ork"}, source.Snapshot{
		Runs: source.Result[[]slicercli.RelayRun]{Value: []slicercli.RelayRun{{ID: "ledger", Steps: steps}}},
	}, time.Now())
	raw, err := json.Marshal(ps.ActiveRelays)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		`"running_step":{"role":"implementer","vendor":"codex","model":"gpt-6.1","task":"Implement S30","phase":"start"}`,
		`"failed_step":{"role":"reviewer","vendor":"claude","model":"opus","task":"Review S30","phase":"fail"}`,
	} {
		if !strings.Contains(string(raw), want) {
			t.Errorf("relay missing %s: %s", want, raw)
		}
	}
}

// ---- projects set (S161) ----

func setParams(t *testing.T, raw string) json.RawMessage {
	t.Helper()
	return json.RawMessage(raw)
}

func TestProjectsSetUpdatesOneField(t *testing.T) {
	d, _, p := runDaemon(t, nil)
	other := registry.Project{Name: "other", Path: filepath.Join(filepath.Dir(p.Path), "other"), Cap: 3, UIDoc: "keep.md"}
	f, err := registry.Load(d.registryPath())
	if err != nil {
		t.Fatal(err)
	}
	f.Projects[0].EnvironmentLines = []string{"zsh"}
	f.Projects[0].Permissions = map[string]registry.Permission{"reviewer": {Preset: "read-only"}}
	f.Projects[0].Push = false
	f.GlobalCap = 4
	f.DaemonIdleMinutes = 7
	f.Projects = append(f.Projects, other)
	if err := registry.Save(d.registryPath(), f); err != nil {
		t.Fatal(err)
	}
	before, _ := registry.Load(d.registryPath())

	got, err := d.handle(context.Background(), MethodProjectsSet, setParams(t, `{"name":"p","push":true}`))
	if err != nil {
		t.Fatal(err)
	}
	if res, ok := got.(SetProjectResult); !ok || !res.Project.Push || res.Project.Name != "p" {
		t.Fatalf("result: %#v", got)
	}
	after, err := registry.Load(d.registryPath())
	if err != nil {
		t.Fatal(err)
	}
	want := *before
	want.Projects = slices.Clone(before.Projects)
	want.Projects[0].Push = true
	if !reflect.DeepEqual(*after, want) {
		t.Fatalf("only push should change:\n got %+v\nwant %+v", *after, want)
	}
}

// S248 (*proposed*): a dry run runs every check the real call runs and
// returns the project as it would be saved, without saving.
func TestProjectsSetDryRunSavesNothing(t *testing.T) {
	d, _, _ := runDaemon(t, nil)
	before, err := os.ReadFile(d.registryPath())
	if err != nil {
		t.Fatal(err)
	}
	got, err := d.handle(context.Background(), MethodProjectsSet, setParams(t, `{"name":"p","push":true,"dry_run":true}`))
	if err != nil {
		t.Fatalf("dry run: %v", err)
	}
	res, ok := got.(SetProjectResult)
	if !ok || !res.Project.Push {
		t.Fatalf("result: %#v", got)
	}
	if after, _ := os.ReadFile(d.registryPath()); string(after) != string(before) {
		t.Fatalf("a dry run changed the registry file:\n%s", after)
	}
}

// S248 (*proposed*): a dry run is refused exactly as a real call is, and a
// refusal saves nothing.
func TestProjectsSetDryRunRefusesLikeTheRealCall(t *testing.T) {
	d, store, p := runDaemon(t, nil)
	if _, err := store.Create(runrec.Record{ID: "a-run", Project: p.Name, State: runrec.StatePaused}); err != nil {
		t.Fatal(err)
	}
	before, _ := os.ReadFile(d.registryPath())
	// A bad pattern is bad_params.
	_, err := d.handle(context.Background(), MethodProjectsSet, setParams(t, `{"name":"p","branch_pattern":"{ID}","dry_run":true}`))
	var re *ipc.Error
	if !errors.As(err, &re) || re.Code != CodeBadParams || !strings.Contains(re.Message, "branch_pattern") {
		t.Fatalf("bad pattern: %v", err)
	}
	// An unknown project is not_found.
	_, err = d.handle(context.Background(), MethodProjectsSet, setParams(t, `{"name":"nope","push":true,"dry_run":true}`))
	if !errors.As(err, &re) || re.Code != CodeNotFound || !strings.Contains(re.Message, `"nope"`) {
		t.Fatalf("unknown project: %v", err)
	}
	// An unfinished run is project_busy, with the same message as a real call.
	_, err = d.handle(context.Background(), MethodProjectsSet, setParams(t, `{"name":"p","push":true,"dry_run":true}`))
	if !errors.As(err, &re) || re.Code != CodeProjectBusy || re.Message != wantBusy("--push", "it") {
		t.Fatalf("unfinished run: %v", err)
	}
	// A dry run with no field sets nothing.
	_, err = d.handle(context.Background(), MethodProjectsSet, setParams(t, `{"name":"p","dry_run":true}`))
	if !errors.As(err, &re) || re.Code != CodeBadParams || !strings.Contains(re.Message, "no field") {
		t.Fatalf("no field: %v", err)
	}
	after, _ := os.ReadFile(d.registryPath())
	if string(after) != string(before) {
		t.Fatalf("a dry run refusal changed the registry:\n%s", after)
	}
}

// S248 (*proposed*): idempotence. Two identical real calls give the same
// project and leave the registry file byte-for-byte where the first one did.
func TestProjectsSetTwiceIsTheSame(t *testing.T) {
	d, _, _ := runDaemon(t, nil)
	first, err := d.handle(context.Background(), MethodProjectsSet, setParams(t, `{"name":"p","push":true,"cap":2,"budget_tokens":5000}`))
	if err != nil {
		t.Fatalf("first: %v", err)
	}
	mid, err := os.ReadFile(d.registryPath())
	if err != nil {
		t.Fatal(err)
	}
	second, err := d.handle(context.Background(), MethodProjectsSet, setParams(t, `{"name":"p","push":true,"cap":2,"budget_tokens":5000}`))
	if err != nil {
		t.Fatalf("second: %v", err)
	}
	if !reflect.DeepEqual(first, second) {
		t.Fatalf("two identical calls gave different projects:\n%#v\n%#v", first, second)
	}
	if after, _ := os.ReadFile(d.registryPath()); string(after) != string(mid) {
		t.Fatalf("a second identical call rewrote the registry:\n%s", after)
	}
}

func TestProjectsSetSetsAndClearsEveryField(t *testing.T) {
	d, _, _ := runDaemon(t, nil)
	all := `{"name":"p","push":true,"ui_doc":"docs/ui.md","worktree_pattern":".wt/{id_lower}","branch_pattern":"b/{id}","check_command":"make test","check_minutes":9,"cap":2,"budget_minutes":30,"budget_tokens":5000,"spec_ahead_buffer":3}`
	if _, err := d.handle(context.Background(), MethodProjectsSet, setParams(t, all)); err != nil {
		t.Fatal(err)
	}
	f, _ := registry.Load(d.registryPath())
	// runDaemon registers the project with auto_land off; this call leaves it.
	noAutoLand := false
	want := registry.Project{Name: "p", Path: f.Projects[0].Path, Push: true, UIDoc: "docs/ui.md", WorktreePattern: ".wt/{id_lower}", BranchPattern: "b/{id}",
		CheckCommand: "make test", CheckMinutes: 9, Cap: 2, Budgets: registry.Budgets{Minutes: 30, Tokens: 5000}, AutoLand: &noAutoLand, SpecAheadBuffer: 3}
	if !reflect.DeepEqual(f.Projects[0], want) {
		t.Fatalf("set all:\n got %+v\nwant %+v", f.Projects[0], want)
	}
	// One budget alone leaves the other budget.
	if _, err := d.handle(context.Background(), MethodProjectsSet, setParams(t, `{"name":"p","budget_tokens":0}`)); err != nil {
		t.Fatal(err)
	}
	f, _ = registry.Load(d.registryPath())
	want.Budgets = registry.Budgets{Minutes: 30}
	if !reflect.DeepEqual(f.Projects[0], want) {
		t.Fatalf("clear one budget:\n got %+v\nwant %+v", f.Projects[0], want)
	}
	// An empty string and zero clear the rest.
	clear := `{"name":"p","push":false,"ui_doc":"","worktree_pattern":"","branch_pattern":"","check_command":"","check_minutes":0,"cap":0,"budget_minutes":0,"spec_ahead_buffer":0}`
	if _, err := d.handle(context.Background(), MethodProjectsSet, setParams(t, clear)); err != nil {
		t.Fatal(err)
	}
	f, _ = registry.Load(d.registryPath())
	if !reflect.DeepEqual(f.Projects[0], registry.Project{Name: "p", Path: want.Path, AutoLand: &noAutoLand}) {
		t.Fatalf("clear all: %+v", f.Projects[0])
	}
}

// S285 (*proposed*): a round check command needs a check command, so the gate
// and the landing always have a real command to run.
func TestProjectsSetRoundCheckNeedsACheckCommand(t *testing.T) {
	d, _, _ := runDaemon(t, nil)
	set := func(raw string) (registry.Project, error) {
		got, err := d.handle(context.Background(), MethodProjectsSet, setParams(t, raw))
		if err != nil {
			return registry.Project{}, err
		}
		return got.(SetProjectResult).Project, nil
	}
	badParams := func(raw string) {
		t.Helper()
		before, _ := os.ReadFile(d.registryPath())
		_, err := set(raw)
		var re *ipc.Error
		if !errors.As(err, &re) || re.Code != CodeBadParams || !strings.Contains(re.Message, "round_check_command needs a check_command") {
			t.Errorf("%s: %v", raw, err)
		}
		if after, _ := os.ReadFile(d.registryPath()); string(after) != string(before) {
			t.Errorf("%s: a refusal changed the registry:\n%s", raw, after)
		}
	}
	stored := func() registry.Project {
		t.Helper()
		f, err := registry.Load(d.registryPath())
		if err != nil {
			t.Fatal(err)
		}
		return f.Projects[0]
	}

	// No check command (the test project starts with one): refused.
	if _, err := set(`{"name":"p","check_command":""}`); err != nil {
		t.Fatal(err)
	}
	badParams(`{"name":"p","round_check_command":"fast"}`)
	// With one, in the same call or already saved: stored and read back.
	got, err := set(`{"name":"p","check_command":"full","round_check_command":"fast"}`)
	if err != nil || got.RoundCheckCommand != "fast" || got.CheckCommand != "full" {
		t.Fatalf("set both: %+v, %v", got, err)
	}
	if s := stored(); s.RoundCheckCommand != "fast" || s.CheckCommand != "full" {
		t.Fatalf("stored: %+v", s)
	}
	// The key is on the wire as round_check_command.
	if b, _ := json.Marshal(stored()); !strings.Contains(string(b), `"round_check_command":"fast"`) {
		t.Errorf("wire form: %s", b)
	}
	// Clearing the check command would leave the round command alone: refused.
	badParams(`{"name":"p","check_command":""}`)
	if s := stored(); s.CheckCommand != "full" || s.RoundCheckCommand != "fast" {
		t.Fatalf("a refusal changed the project: %+v", s)
	}
	// An empty value clears the round command and keeps the check command.
	if got, err := set(`{"name":"p","round_check_command":""}`); err != nil || got.RoundCheckCommand != "" {
		t.Fatalf("clear: %+v, %v", got, err)
	}
	if s := stored(); s.RoundCheckCommand != "" || s.CheckCommand != "full" {
		t.Fatalf("after clear: %+v", s)
	}
	// With the round command gone, the check command may be cleared.
	if _, err := set(`{"name":"p","check_command":""}`); err != nil {
		t.Fatalf("clear check: %v", err)
	}
	// Clearing both in one call is fine.
	if _, err := set(`{"name":"p","check_command":"full","round_check_command":"fast"}`); err != nil {
		t.Fatal(err)
	}
	if _, err := set(`{"name":"p","check_command":"","round_check_command":""}`); err != nil {
		t.Fatalf("clear both: %v", err)
	}
	if s := stored(); s.CheckCommand != "" || s.RoundCheckCommand != "" {
		t.Fatalf("after clear both: %+v", s)
	}
}

// A refused projects.set is bad_params (or not_found) and saves nothing. Each
// case is a call and the text its message names (S1709 merged four tests).
func TestProjectsSetFieldValidation(t *testing.T) {
	type refusal struct{ raw, want string }
	ui := func(bad string) refusal {
		raw, _ := json.Marshal(map[string]any{"name": "p", "ui_doc": bad})
		return refusal{string(raw), "ui_doc"}
	}
	for _, tc := range []struct {
		name  string
		cases []refusal
	}{
		{"TestProjectsSetRefusesUnknownField", []refusal{
			{`{"name":"p","adj":true}`, "unknown field"}, {`{"name":"p","path":"/x"}`, "unknown field"},
			{`{"name":"p","nope":1}`, "unknown field"}, {`{"name":"p","global_cap":3}`, "unknown field"},
			{`{"name":"p","daemon_idle_minutes":3}`, "unknown field"}}},
		{"TestProjectsSetValidatesUIDoc", []refusal{ui("/etc/passwd"), ui("../outside.md"), ui("docs/../../outside.md"), ui("..")}},
		{"TestProjectsSetValidatesPatternsAndNumbers", []refusal{
			{`{"name":"p","worktree_pattern":".worktrees/x"}`, "worktree_pattern"},
			{`{"name":"p","branch_pattern":"{ID}"}`, "branch_pattern"},
			{`{"name":"p","cap":-1}`, "cap"},
			{`{"name":"p","check_minutes":-2}`, "check_minutes"},
			{`{"name":"p","budget_minutes":-3}`, "budget_minutes"},
			{`{"name":"p","budget_tokens":-4}`, "budget_tokens"},
			{`{"name":"p","spec_ahead_buffer":-1}`, "spec_ahead_buffer must not be negative"}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			d, _, _ := runDaemon(t, nil)
			before, _ := os.ReadFile(d.registryPath())
			for _, c := range tc.cases {
				_, err := d.handle(context.Background(), MethodProjectsSet, setParams(t, c.raw))
				var re *ipc.Error
				if !errors.As(err, &re) || re.Code != CodeBadParams || !strings.Contains(re.Message, c.want) {
					t.Errorf("%s: %v", c.raw, err)
				}
			}
			after, _ := os.ReadFile(d.registryPath())
			if string(after) != string(before) {
				t.Fatalf("a refusal changed the registry:\n%s", after)
			}
			if tc.name != "TestProjectsSetValidatesUIDoc" {
				return
			}
			// A valid path is stored cleaned.
			if _, err := d.handle(context.Background(), MethodProjectsSet, setParams(t, `{"name":"p","ui_doc":"./docs/../docs/ui.md"}`)); err != nil {
				t.Fatal(err)
			}
			f, _ := registry.Load(d.registryPath())
			if f.Projects[0].UIDoc != "docs/ui.md" {
				t.Fatalf("ui_doc %q", f.Projects[0].UIDoc)
			}
		})
	}

	t.Run("TestProjectsSetRefusesNoFieldsAndUnknownProject", func(t *testing.T) {
		d, _, _ := runDaemon(t, nil)
		_, err := d.handle(context.Background(), MethodProjectsSet, setParams(t, `{"name":"p"}`))
		var re *ipc.Error
		if !errors.As(err, &re) || re.Code != CodeBadParams || !strings.Contains(re.Message, "no field") {
			t.Fatalf("no fields: %v", err)
		}
		_, err = d.handle(context.Background(), MethodProjectsSet, setParams(t, `{"name":"nope","push":true}`))
		if !errors.As(err, &re) || re.Code != CodeNotFound || !strings.Contains(re.Message, `"nope"`) {
			t.Fatalf("unknown project: %v", err)
		}
		_, err = d.handle(context.Background(), MethodProjectsSet, setParams(t, `{"push":true}`))
		if !errors.As(err, &re) || re.Code != CodeBadParams {
			t.Fatalf("no name: %v", err)
		}
	})
}

func TestProjectsSetRefusesAnUnfinishedRun(t *testing.T) {
	d, store, p := runDaemon(t, nil)
	busy, err := store.Create(runrec.Record{ID: "a-run", Project: p.Name, State: runrec.StatePaused})
	if err != nil {
		t.Fatal(err)
	}
	before, _ := os.ReadFile(d.registryPath())
	_, err = d.handle(context.Background(), MethodProjectsSet, setParams(t, `{"name":"p","push":true}`))
	var re *ipc.Error
	if !errors.As(err, &re) || re.Code != CodeProjectBusy || re.Message != wantBusy("--push", "it") {
		t.Fatalf("unfinished run: %v", err)
	}
	after, _ := os.ReadFile(d.registryPath())
	if string(after) != string(before) {
		t.Fatalf("refusal changed registry:\n%s", after)
	}
	// A run of another project, or a final run, does not block.
	if _, err := store.Create(runrec.Record{ID: "other-run", Project: "other", State: runrec.StateImplement}); err != nil {
		t.Fatal(err)
	}
	if err := busy.Update(func(r *runrec.Record) { r.State = runrec.StateStopped }); err != nil {
		t.Fatal(err)
	}
	if _, err := d.handle(context.Background(), MethodProjectsSet, setParams(t, `{"name":"p","push":true}`)); err != nil {
		t.Fatalf("final run: %v", err)
	}
}

// S295 (*proposed*): projects.set verifies a new check command where the round
// check will run, and refuses one that cannot; no_verify stores it anyway.
func TestProjectsSetCheckRefusesAMissingFile(t *testing.T) {
	d, _, p := runDaemon(t, nil)
	if err := os.MkdirAll(p.Path, 0o755); err != nil {
		t.Fatal(err)
	}
	const cmd = "go build App.slnx"
	before, _ := os.ReadFile(d.registryPath())
	_, err := d.handle(context.Background(), MethodProjectsSet, setParams(t, `{"name":"p","check_command":"`+cmd+`"}`))
	var re *ipc.Error
	if !errors.As(err, &re) || re.Code != CodeBadParams {
		t.Fatalf("a check that names a missing file: %v, want a bad-params refusal", err)
	}
	for _, part := range []string{"App.slnx", p.Path, cmd, "--no-verify"} {
		if !strings.Contains(re.Message, part) {
			t.Errorf("refusal %q lacks %q", re.Message, part)
		}
	}
	if n := strings.Count(re.Message, p.Path); n != 1 {
		t.Errorf("refusal %q names the directory %d times, want once", re.Message, n)
	}
	if after, _ := os.ReadFile(d.registryPath()); string(after) != string(before) {
		t.Fatalf("a refusal changed the registry:\n%s", after)
	}

	// The same command with no_verify is stored.
	got, err := d.handle(context.Background(), MethodProjectsSet, setParams(t, `{"name":"p","check_command":"`+cmd+`","no_verify":true}`))
	if err != nil || got.(SetProjectResult).Project.CheckCommand != cmd {
		t.Fatalf("no_verify: %+v, %v", got, err)
	}
	if f, _ := registry.Load(d.registryPath()); f.Projects[0].CheckCommand != cmd {
		t.Errorf("stored %q", f.Projects[0].CheckCommand)
	}
	// no_verify is not a field: it alone sets nothing.
	_, err = d.handle(context.Background(), MethodProjectsSet, setParams(t, `{"name":"p","no_verify":true}`))
	if !errors.As(err, &re) || !strings.Contains(re.Message, "sets no field") {
		t.Errorf("no_verify alone: %v", err)
	}

	// A check that can run is stored; a field other than the check command is
	// not verified (the stored command is not looked at again).
	if _, err := d.handle(context.Background(), MethodProjectsSet, setParams(t, `{"name":"p","check_command":"go test ./..."}`)); err != nil {
		t.Fatalf("a check that can run: %v", err)
	}
	if _, err := d.handle(context.Background(), MethodProjectsSet, setParams(t, `{"name":"p","check_command":"go test ./...","round_check_command":"go vet Fast.slnx"}`)); err == nil || !strings.Contains(err.Error(), "Fast.slnx") {
		t.Errorf("a round check that names a missing file: %v", err)
	}
}

// --no-verify is remembered per project (owner decision 2026-11-10,
// no_verify_check): setup skips the verification until a check is changed
// again without it.
func TestProjectsSetRemembersNoVerify(t *testing.T) {
	d, _, p := runDaemon(t, nil)
	if err := os.MkdirAll(p.Path, 0o755); err != nil {
		t.Fatal(err)
	}
	set := func(raw string) error {
		_, err := d.handle(context.Background(), MethodProjectsSet, setParams(t, raw))
		return err
	}
	stored := func() registry.Project {
		t.Helper()
		f, err := registry.Load(d.registryPath())
		if err != nil {
			t.Fatal(err)
		}
		return f.Projects[0]
	}
	if err := set(`{"name":"p","check_command":"go build App.slnx","no_verify":true}`); err != nil {
		t.Fatal(err)
	}
	if s := stored(); !s.NoVerifyCheck || s.CheckCommand != "go build App.slnx" {
		t.Fatalf("stored %+v, want the check and no_verify_check", s)
	}
	if b, _ := os.ReadFile(d.registryPath()); !strings.Contains(string(b), `"no_verify_check": true`) {
		t.Errorf("the registry lacks no_verify_check:\n%s", b)
	}
	// A field that is not a check leaves it.
	if err := set(`{"name":"p","push":true}`); err != nil || !stored().NoVerifyCheck {
		t.Fatalf("push: %v, stored %+v", err, stored())
	}
	// A refused call changes nothing.
	if err := set(`{"name":"p","check_command":"go build Other.slnx"}`); err == nil || !stored().NoVerifyCheck {
		t.Fatalf("a refused check: %v, stored %+v", err, stored())
	}
	// A changed check without --no-verify clears it.
	if err := set(`{"name":"p","check_command":"go test ./..."}`); err != nil {
		t.Fatal(err)
	}
	if s := stored(); s.NoVerifyCheck || s.CheckCommand != "go test ./..." {
		t.Fatalf("stored %+v, want the flag cleared", s)
	}
	// So does a changed round check.
	if err := set(`{"name":"p","check_command":"go test ./...","round_check_command":"go vet Fast.slnx","no_verify":true}`); err != nil || !stored().NoVerifyCheck {
		t.Fatalf("round check with no_verify: %v, stored %+v", err, stored())
	}
	if err := set(`{"name":"p","round_check_command":"go vet ./..."}`); err != nil || stored().NoVerifyCheck {
		t.Fatalf("round check without no_verify: %v, stored %+v", err, stored())
	}
}

// The round check runs in the project's own folder of the worktree (S293), so
// a new check is verified in the project's folder of the main checkout, which
// is the registry path, and not at the repository's top level.
func TestProjectsSetCheckVerifiesWhereTheRoundCheckRuns(t *testing.T) {
	d, _, p := runDaemon(t, nil)
	repo := filepath.Dir(p.Path)
	sub := filepath.Join(repo, "sub")
	if err := os.MkdirAll(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	f, err := registry.Load(d.registryPath())
	if err != nil {
		t.Fatal(err)
	}
	f.Projects[0].Path = sub
	if err := registry.Save(d.registryPath(), f); err != nil {
		t.Fatal(err)
	}
	set := func(cmd string) error {
		_, err := d.handle(context.Background(), MethodProjectsSet, setParams(t, `{"name":"p","check_command":"`+cmd+`"}`))
		return err
	}

	// The file is at the repository's top level only: the round check, in sub,
	// would not find it.
	if err := os.WriteFile(filepath.Join(repo, "Top.slnx"), []byte("<Solution/>\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := set("go build Top.slnx"); err == nil || !strings.Contains(err.Error(), sub) {
		t.Errorf("a file at the repository top: %v, want a refusal that names %s", err, sub)
	}
	// The file is in the project's folder: accepted.
	if err := os.WriteFile(filepath.Join(sub, "App.slnx"), []byte("<Solution/>\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := set("go build App.slnx"); err != nil {
		t.Errorf("a file in the project's folder: %v", err)
	}
}

func TestProjectsSetConcurrentCallsKeepEveryChange(t *testing.T) {
	d, _, _ := runDaemon(t, nil)
	calls := []string{
		`{"name":"p","push":true}`, `{"name":"p","ui_doc":"u.md"}`, `{"name":"p","worktree_pattern":"w/{id}"}`,
		`{"name":"p","branch_pattern":"b/{id}"}`, `{"name":"p","check_command":"make"}`, `{"name":"p","check_minutes":4}`,
		`{"name":"p","cap":2}`, `{"name":"p","budget_minutes":6}`, `{"name":"p","budget_tokens":7}`,
	}
	var wg sync.WaitGroup
	for _, raw := range calls {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if _, err := d.handle(context.Background(), MethodProjectsSet, json.RawMessage(raw)); err != nil {
				t.Errorf("%s: %v", raw, err)
			}
		}()
	}
	wg.Wait()
	f, err := registry.Load(d.registryPath())
	if err != nil {
		t.Fatal(err)
	}
	want := registry.Project{Name: "p", Path: f.Projects[0].Path, Push: true, UIDoc: "u.md", WorktreePattern: "w/{id}", BranchPattern: "b/{id}",
		CheckCommand: "make", CheckMinutes: 4, Cap: 2, Budgets: registry.Budgets{Minutes: 6, Tokens: 7}}
	want.AutoLand = f.Projects[0].AutoLand // runDaemon registers the project with auto_land off; no call here sets it
	if f.Projects[0].AutoLand == nil || *f.Projects[0].AutoLand {
		t.Fatalf("a concurrent set changed auto_land: %+v", f.Projects[0].AutoLand)
	}
	if !reflect.DeepEqual(f.Projects[0], want) {
		t.Fatalf("a concurrent set lost a change:\n got %+v\nwant %+v", f.Projects[0], want)
	}
}

// seedSetFixture gives the registry other keys and a second project, so a
// test can see that a call changes only what it sets.
func seedSetFixture(t *testing.T, d *Daemon) {
	t.Helper()
	f, err := registry.Load(d.registryPath())
	if err != nil {
		t.Fatal(err)
	}
	f.GlobalCap = 5
	f.DaemonIdleMinutes = 7
	f.Projects[0].Push = true
	f.Projects[0].Cap = 2
	f.Projects[0].Budgets = registry.Budgets{Minutes: 9}
	f.Projects = append(f.Projects, registry.Project{Name: "other", Path: filepath.Join(filepath.Dir(f.Projects[0].Path), "other"),
		EnvironmentLines: []string{"keep"}, Permissions: map[string]registry.Permission{"implementer": {Allow: []string{"Read"}}},
		VendorEnv: map[string]map[string]string{"codex": {"K": "v"}}})
	if err := registry.Save(d.registryPath(), f); err != nil {
		t.Fatal(err)
	}
}

func TestProjectsSetEnvironmentPermissionsAndVendorEnv(t *testing.T) {
	d, _, _ := runDaemon(t, nil)
	seedSetFixture(t, d)
	before, _ := registry.Load(d.registryPath())
	want := *before
	want.Projects = slices.Clone(before.Projects)
	call := func(raw string) registry.Project {
		t.Helper()
		got, err := d.handle(context.Background(), MethodProjectsSet, setParams(t, raw))
		if err != nil {
			t.Fatalf("%s: %v", raw, err)
		}
		return got.(SetProjectResult).Project
	}

	res := call(`{"name":"p","environment_lines":["zsh on darwin","Go 1.27.x"],"permissions":{"implementer":["Read","Grep"],"reviewer":"read-only"},"vendor_env":{"codex":{"A":"1","B":"two words"},"claude":{"X":"y"}}}`)
	want.Projects[0].EnvironmentLines = []string{"zsh on darwin", "Go 1.27.x"}
	want.Projects[0].Permissions = map[string]registry.Permission{"implementer": {Allow: []string{"Read", "Grep"}}, "reviewer": {Preset: "read-only"}}
	want.Projects[0].VendorEnv = map[string]map[string]string{"codex": {"A": "1", "B": "two words"}, "claude": {"X": "y"}}
	after, err := registry.Load(d.registryPath())
	if err != nil {
		t.Fatal(err)
	}
	// The file keeps the real values; the result masks them (S192, adj 701).
	if !reflect.DeepEqual(*after, want) || !reflect.DeepEqual(res, want.Projects[0].WithMaskedVendorEnv()) {
		t.Fatalf("first call:\n got %+v\nwant %+v\n res %+v", *after, want, res)
	}

	// One more key leaves the earlier keys and roles.
	call(`{"name":"p","vendor_env":{"codex":{"C":"3"}}}`)
	want.Projects[0].VendorEnv["codex"]["C"] = "3"
	after, _ = registry.Load(d.registryPath())
	if !reflect.DeepEqual(*after, want) {
		t.Fatalf("one more key:\n got %+v\nwant %+v", *after, want)
	}

	// null removes one role's entry; the other role stays.
	call(`{"name":"p","permissions":{"reviewer":null}}`)
	delete(want.Projects[0].Permissions, "reviewer")
	after, _ = registry.Load(d.registryPath())
	if !reflect.DeepEqual(*after, want) {
		t.Fatalf("remove a role:\n got %+v\nwant %+v", *after, want)
	}

	// A role set again replaces its list.
	call(`{"name":"p","permissions":{"implementer":["Edit"]}}`)
	want.Projects[0].Permissions["implementer"] = registry.Permission{Allow: []string{"Edit"}}
	after, _ = registry.Load(d.registryPath())
	if !reflect.DeepEqual(*after, want) {
		t.Fatalf("replace a role:\n got %+v\nwant %+v", *after, want)
	}

	// Removing the last role drops the map; removing the last key drops the
	// vendor, and the last vendor drops the map.
	res = call(`{"name":"p","permissions":{"implementer":null},"vendor_env":{"claude":{"X":null},"codex":{"A":null,"B":null,"C":null}}}`)
	want.Projects[0].Permissions = nil
	want.Projects[0].VendorEnv = nil
	if res.Permissions != nil || res.VendorEnv != nil {
		t.Fatalf("the result holds an emptied map: %+v", res)
	}
	after, _ = registry.Load(d.registryPath())
	if !reflect.DeepEqual(*after, want) {
		t.Fatalf("empty vendors:\n got %+v\nwant %+v", *after, want)
	}
	raw, _ := os.ReadFile(d.registryPath())
	if strings.Contains(string(raw), "vendor_env\": {}") || strings.Contains(string(raw), "permissions\": {}") {
		t.Fatalf("an emptied map was written:\n%s", raw)
	}

	// An empty list clears the env lines.
	res = call(`{"name":"p","environment_lines":[]}`)
	if res.EnvironmentLines != nil {
		t.Fatalf("the result holds an empty list: %+v", res)
	}
	want.Projects[0].EnvironmentLines = nil
	after, _ = registry.Load(d.registryPath())
	if !reflect.DeepEqual(*after, want) {
		t.Fatalf("clear env lines:\n got %+v\nwant %+v", *after, want)
	}
}

func TestProjectsListMasksVendorEnv(t *testing.T) {
	d, _, _ := runDaemon(t, nil)
	f, err := registry.Load(d.registryPath())
	if err != nil {
		t.Fatal(err)
	}
	f.Projects[0].VendorEnv = map[string]map[string]string{"codex": {"K": "s3cr3t"}}
	if err := registry.Save(d.registryPath(), f); err != nil {
		t.Fatal(err)
	}
	raw := request(t, d, MethodProjectsList, `{}`)
	if strings.Contains(string(raw), "s3cr3t") {
		t.Fatalf("projects.list holds the value:\n%s", raw)
	}
	var got ProjectsResult
	if err := json.Unmarshal(raw, &got); err != nil {
		t.Fatal(err)
	}
	if want := map[string]map[string]string{"codex": {"K": registry.MaskedValue}}; len(got.Projects) != 1 || !reflect.DeepEqual(got.Projects[0].VendorEnv, want) {
		t.Fatalf("projects.list vendor_env = %+v, want %v", got.Projects, want)
	}
	file, err := os.ReadFile(d.registryPath())
	if err != nil || !strings.Contains(string(file), "s3cr3t") {
		t.Fatalf("the registry file lost the value: %v\n%s", err, file)
	}
}

func TestProjectsSetResultMasksVendorEnv(t *testing.T) {
	d, _, _ := runDaemon(t, nil)
	seedSetFixture(t, d)
	for _, dry := range []bool{false, true} {
		before, err := os.ReadFile(d.registryPath())
		if err != nil {
			t.Fatal(err)
		}
		loaded, _ := registry.Load(d.registryPath())
		wantProject := loaded.Projects[0]
		call := `{"name":"p","vendor_env":{"codex":{"A":"s3cr3t"}}`
		if dry {
			call += `,"dry_run":true`
		}
		call += `}`
		got, err := d.handle(context.Background(), MethodProjectsSet, setParams(t, call))
		if err != nil {
			t.Fatalf("dry_run=%v: %v", dry, err)
		}
		raw, _ := json.Marshal(got)
		if strings.Contains(string(raw), "s3cr3t") {
			t.Errorf("dry_run=%v: the result holds the value:\n%s", dry, raw)
		}
		res := got.(SetProjectResult).Project
		if res.VendorEnv["codex"]["A"] != registry.MaskedValue {
			t.Errorf("dry_run=%v: A = %q, want %q", dry, res.VendorEnv["codex"]["A"], registry.MaskedValue)
		}
		// Only vendor_env differs from the project before the call.
		wantProject.VendorEnv = map[string]map[string]string{"codex": {"A": registry.MaskedValue}}
		if !reflect.DeepEqual(res, wantProject) {
			t.Errorf("dry_run=%v: other fields changed:\n got %+v\nwant %+v", dry, res, wantProject)
		}
		after, err := os.ReadFile(d.registryPath())
		if err != nil {
			t.Fatal(err)
		}
		if dry {
			if string(after) != string(before) {
				t.Errorf("dry_run changed the registry:\n%s", after)
			}
		} else if !strings.Contains(string(after), "s3cr3t") {
			t.Errorf("the saved registry lost the value:\n%s", after)
		}
	}
}

func TestProjectsSetPermissionErrorsNameTheRegistryKey(t *testing.T) {
	d, _, _ := runDaemon(t, nil)
	before, _ := os.ReadFile(d.registryPath())
	roles := "roles: architect, gate, implementer, reviewer, spec-check, spec-draft, ui"
	for raw, want := range map[string][]string{
		`{"name":"p","allow_add":{"reviewer":["Read"]}}`:   {"permissions.reviewer: ", "is read-only, so it takes no allowlist"},
		`{"name":"p","permissions":{"reviewer":["Read"]}}`: {"permissions.reviewer: ", "is read-only, so it takes no allowlist"},
		`{"name":"p","permissions":{"bogus":"read-only"}}`: {"permissions.bogus: ", `unknown role "bogus"`, roles},
		`{"name":"p","allow_add":{"bogus":["Read"]}}`:      {"permissions.bogus: ", `unknown role "bogus"`, roles},
	} {
		_, err := d.handle(context.Background(), MethodProjectsSet, setParams(t, raw))
		var re *ipc.Error
		if !errors.As(err, &re) || re.Code != CodeBadParams {
			t.Errorf("%s: %v, want bad_params", raw, err)
			continue
		}
		if !strings.HasPrefix(re.Message, want[0]) {
			t.Errorf("%s: message %q does not start with %q", raw, re.Message, want[0])
		}
		for _, part := range want[1:] {
			if !strings.Contains(re.Message, part) {
				t.Errorf("%s: message %q lacks %q", raw, re.Message, part)
			}
		}
		if strings.Contains(re.Message, "gives it") {
			t.Errorf("%s: message %q still says \"gives it\"", raw, re.Message)
		}
		if strings.Count(re.Message, "permissions.") != 1 {
			t.Errorf("%s: want the permissions.ROLE prefix once: %q", raw, re.Message)
		}
	}
	after, _ := os.ReadFile(d.registryPath())
	if string(after) != string(before) {
		t.Fatalf("a refusal changed the registry:\n%s", after)
	}
}

func TestProjectsSetValidatesTheNewFields(t *testing.T) {
	d, _, _ := runDaemon(t, nil)
	before, _ := os.ReadFile(d.registryPath())
	for raw, want := range map[string]string{
		`{"name":"p","permissions":{"boss":"read-only"}}`:                   "boss",
		`{"name":"p","permissions":{"boss":null}}`:                          "boss", // not in the file, so there is nothing to remove
		`{"name":"p","permissions":{"reviewer":["Read"]}}`:                  "read-only",
		`{"name":"p","permissions":{"gate":["Read"]}}`:                      "read-only",
		`{"name":"p","permissions":{"implementer":"write-all"}}`:            "write-all",
		`{"name":"p","permissions":{"implementer":["Read",""]}}`:            "permissions.implementer",
		`{"name":"p","permissions":{"implementer":[]}}`:                     "permissions.implementer",
		`{"name":"p","environment_lines":["ok",""]}`:                        "environment_lines",
		`{"name":"p","environment_lines":["two\nlines"]}`:                   "environment_lines",
		`{"name":"p","vendor_env":{"Codex":{"A":"1"}}}`:                     "vendor",
		`{"name":"p","vendor_env":{"codex":{"1A":"1"}}}`:                    "key",
		`{"name":"p","vendor_env":{"codex":{"A-B":"1"}}}`:                   "key",
		`{"name":"p","vendor_env":{"codex":{"A":"x\u0000y"}}}`:              "NUL",
		`{"name":"p","vendor_env":{"codex":{"A":"ok","B":"sec\u0000ret"}}}`: "NUL",
	} {
		_, err := d.handle(context.Background(), MethodProjectsSet, setParams(t, raw))
		var re *ipc.Error
		if !errors.As(err, &re) || re.Code != CodeBadParams || !strings.Contains(re.Message, want) {
			t.Errorf("%s: %v, want bad_params naming %q", raw, err, want)
			continue
		}
		if strings.Contains(re.Message, "sec") || strings.Contains(re.Message, "two words") {
			t.Errorf("%s: the message quotes a vendor_env value: %q", raw, re.Message)
		}
	}
	after, _ := os.ReadFile(d.registryPath())
	if string(after) != string(before) {
		t.Fatalf("a refusal changed the registry:\n%s", after)
	}
}

// A null entry removes any role key that exists in the file, even one ork
// does not know, so a hand-edited typo can be cleaned up. Setting an unknown
// role stays refused (S174, owner decision 2026-10-29).
func TestProjectsSetNullRemovesAnyExistingRoleKey(t *testing.T) {
	d, _, _ := runDaemon(t, nil)
	f, err := registry.Load(d.registryPath())
	if err != nil {
		t.Fatal(err)
	}
	f.Projects[0].Permissions = map[string]registry.Permission{
		"reviwer": {Preset: "read-only"}, "implementer": {Allow: []string{"Read"}}}
	if err := registry.Save(d.registryPath(), f); err != nil {
		t.Fatal(err)
	}
	// Setting a role ork does not know is refused even when the key is in the file.
	_, err = d.handle(context.Background(), MethodProjectsSet, setParams(t, `{"name":"p","permissions":{"reviwer":["Read"]}}`))
	var re *ipc.Error
	if !errors.As(err, &re) || re.Code != CodeBadParams || !strings.Contains(re.Message, "unknown role") {
		t.Fatalf("setting an existing unknown role: %v", err)
	}
	if _, err := d.handle(context.Background(), MethodProjectsSet, setParams(t, `{"name":"p","permissions":{"reviwer":null}}`)); err != nil {
		t.Fatalf("removing a hand-edited role key: %v", err)
	}
	after, _ := registry.Load(d.registryPath())
	if want := map[string]registry.Permission{"implementer": {Allow: []string{"Read"}}}; !reflect.DeepEqual(after.Projects[0].Permissions, want) {
		t.Fatalf("permissions after removal: %+v, want %+v", after.Projects[0].Permissions, want)
	}
	// The same key is gone now, so a second removal is an unknown role again.
	// Setting an unknown role is refused, and so is a mixed call.
	before, _ := os.ReadFile(d.registryPath())
	for _, raw := range []string{
		`{"name":"p","permissions":{"reviwer":null}}`,
		`{"name":"p","permissions":{"bogus":"read-only"}}`,
		`{"name":"p","permissions":{"implementer":null,"bogus":["Read"]}}`,
	} {
		_, err := d.handle(context.Background(), MethodProjectsSet, setParams(t, raw))
		if !errors.As(err, &re) || re.Code != CodeBadParams || !strings.Contains(re.Message, "unknown role") {
			t.Errorf("%s: %v, want bad_params unknown role", raw, err)
		}
	}
	if got, _ := os.ReadFile(d.registryPath()); string(got) != string(before) {
		t.Fatalf("a refusal changed the registry:\n%s", got)
	}
}

func TestProjectsSetNewFieldsRefuseAnUnfinishedRun(t *testing.T) {
	d, store, p := runDaemon(t, nil)
	if _, err := store.Create(runrec.Record{ID: "a-run", Project: p.Name, State: runrec.StatePaused}); err != nil {
		t.Fatal(err)
	}
	before, _ := os.ReadFile(d.registryPath())
	// TestProjectsSetRefusesEachFieldAStartedRunReads covers the busy refusal of
	// each of these fields.
	// A call that sets nothing stays bad_params, empty maps included.
	for _, raw := range []string{`{"name":"p"}`, `{"name":"p","permissions":{}}`, `{"name":"p","vendor_env":{}}`} {
		_, err := d.handle(context.Background(), MethodProjectsSet, setParams(t, raw))
		var re *ipc.Error
		if !errors.As(err, &re) || re.Code != CodeBadParams || !strings.Contains(re.Message, "sets no field") {
			t.Errorf("%s: %v", raw, err)
		}
	}
	after, _ := os.ReadFile(d.registryPath())
	if string(after) != string(before) {
		t.Fatalf("a refusal changed the registry:\n%s", after)
	}
}

// S1420 (adj 1014, roles.reference-bundle): projects.set takes ref_bundle, the
// whole list of absolute paths of regular files; [] clears it, and a started
// run does not read it, so an unfinished run does not refuse the call.
func TestProjectsSetRefBundle(t *testing.T) {
	d, store, p := runDaemon(t, nil)
	dir := t.TempDir()
	a, b := filepath.Join(dir, "cli_track.py"), filepath.Join(dir, "errors.py")
	for _, path := range []string{a, b} {
		if err := os.WriteFile(path, []byte("x = 1\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := store.Create(runrec.Record{ID: "a-run", Project: p.Name, State: runrec.StatePaused}); err != nil {
		t.Fatal(err)
	}
	var reply registry.Project
	call := func(paths ...string) error {
		paths = append([]string{}, paths...) // [] on the wire, never null
		raw, _ := json.Marshal(map[string]any{"name": "p", "ref_bundle": paths})
		got, err := d.handle(context.Background(), MethodProjectsSet, setParams(t, string(raw)))
		if err == nil {
			reply = got.(SetProjectResult).Project
		}
		return err
	}
	saved := func() []string {
		f, err := registry.Load(d.registryPath())
		if err != nil {
			t.Fatal(err)
		}
		return f.Projects[0].RefBundle
	}
	if err := call(a, b); err != nil {
		t.Fatalf("set with an unfinished run: %v", err)
	}
	if got := saved(); !reflect.DeepEqual(got, []string{a, b}) {
		t.Fatalf("saved %q, want [%s %s]", got, a, b)
	}
	before, _ := os.ReadFile(d.registryPath())
	// "wire.go" is a regular file relative to this package and dir+"/./errors.py"
	// exists, so only the shape check refuses them.
	for _, path := range []string{filepath.Join(dir, "missing.py"), dir, "rel/x.py", "wire.go", dir + "/./errors.py"} {
		err := call(path)
		var re *ipc.Error
		if !errors.As(err, &re) || re.Code != CodeBadParams || !strings.Contains(re.Message, path) {
			t.Errorf("%s: %v, want bad_params naming the path", path, err)
		}
	}
	if got, _ := os.ReadFile(d.registryPath()); string(got) != string(before) {
		t.Fatalf("a refusal changed the registry:\n%s", got)
	}
	if err := call(); err != nil {
		t.Fatal(err)
	}
	if got := saved(); got != nil || reply.RefBundle != nil {
		t.Fatalf("[] left %q and replied %q, want nil", got, reply.RefBundle)
	}
	if raw, _ := os.ReadFile(d.registryPath()); strings.Contains(string(raw), "ref_bundle") {
		t.Fatalf("an empty list is written:\n%s", raw)
	}
}

func TestProjectsSetOverTheSocket(t *testing.T) {
	e := newEnv(t)
	e.writeRegistry(t, 7, registry.Project{Name: "keep", Path: "/p/keep"})
	e.start(t)
	c := e.dial(t)
	push, doc := true, "docs/ui.md"
	p, err := c.SetProject(context.Background(), SetProjectParams{Name: "keep", Push: &push, UIDoc: &doc})
	if err != nil || !p.Project.Push || p.Project.UIDoc != doc {
		t.Fatalf("set: %+v, %v", p, err)
	}
	saved, _ := registry.Load(e.regPath)
	if saved.DaemonIdleMinutes != 7 || !saved.Projects[0].Push || saved.Projects[0].UIDoc != doc {
		t.Fatalf("saved: %+v", saved)
	}
	list, _ := c.Projects(context.Background())
	if len(list) != 1 || !list[0].Push {
		t.Fatalf("list: %+v", list)
	}
}

// S224 (*proposed*) and S331 (*proposed*; adj 281): projects.set takes bell and
// auto_land, each a pointer to a boolean. The other fields stay as they are.
// The owner decided on 2026-11-11 (projects.set-busy-unread-fields) that bell
// is not read by a started run, so it is set while a run is unfinished; a
// started run reads auto_land at its gate, so that call is refused, as --push
// is, and nothing is saved.
func TestProjectsSetBellAndAutoLand(t *testing.T) {
	for _, tc := range []struct {
		name, key string
		stored    func(registry.Project) *bool
	}{
		{"TestProjectsSetBell", "bell", func(p registry.Project) *bool { return p.Bell }},
		{"TestProjectsSetAutoLand", "auto_land", func(p registry.Project) *bool { return p.AutoLand }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			d, _, _ := runDaemon(t, nil)
			if _, err := d.handle(context.Background(), MethodProjectsSet, setParams(t, `{"name":"p","cap":4}`)); err != nil {
				t.Fatal(err)
			}
			for _, want := range []bool{false, true} {
				got, err := d.handle(context.Background(), MethodProjectsSet, setParams(t, fmt.Sprintf(`{"name":"p","%s":%v}`, tc.key, want)))
				if err != nil {
					t.Fatalf("%s %v: %v", tc.key, want, err)
				}
				reply, _ := json.Marshal(got)
				if want := fmt.Sprintf(`"%s":%v`, tc.key, want); !strings.Contains(string(reply), want) {
					t.Fatalf("reply lacks %s: %s", want, reply)
				}
				f, _ := registry.Load(d.registryPath())
				if b := tc.stored(f.Projects[0]); b == nil || *b != want || f.Projects[0].Cap != 4 {
					t.Fatalf("saved after %s %v: %+v", tc.key, want, f.Projects[0])
				}
			}
		})
	}

	t.Run("TestProjectsSetBellWhileARunIsUnfinished", func(t *testing.T) {
		d, store, p := runDaemon(t, nil)
		if _, err := store.Create(runrec.Record{ID: "a-run", Project: p.Name, State: runrec.StatePaused}); err != nil {
			t.Fatal(err)
		}
		if _, err := d.handle(context.Background(), MethodProjectsSet, setParams(t, `{"name":"p","bell":false}`)); err != nil {
			t.Fatalf("bell with an unfinished run: %v", err)
		}
		f, _ := registry.Load(d.registryPath())
		if f.Projects[0].Bell == nil || *f.Projects[0].Bell {
			t.Fatalf("bell not saved: %+v", f.Projects[0])
		}
		// A busy field in the same call still refuses it and saves nothing.
		before, _ := os.ReadFile(d.registryPath())
		_, err := d.handle(context.Background(), MethodProjectsSet, setParams(t, `{"name":"p","bell":true,"push":true}`))
		var re *ipc.Error
		if !errors.As(err, &re) || re.Code != CodeProjectBusy || re.Message != wantBusy("--push", "it") {
			t.Fatalf("bell with push: %v", err)
		}
		if after, _ := os.ReadFile(d.registryPath()); string(after) != string(before) {
			t.Fatalf("a refusal changed the registry:\n%s", after)
		}
	})

	t.Run("TestProjectsSetAutoLandWhileARunIsUnfinished", func(t *testing.T) {
		d, store, p := runDaemon(t, nil)
		if _, err := store.Create(runrec.Record{ID: "a-run", Project: p.Name, State: runrec.StatePaused}); err != nil {
			t.Fatal(err)
		}
		before, _ := os.ReadFile(d.registryPath())
		_, err := d.handle(context.Background(), MethodProjectsSet, setParams(t, `{"name":"p","auto_land":false}`))
		var re *ipc.Error
		if !errors.As(err, &re) || re.Code != CodeProjectBusy || re.Message != wantBusy("--auto-land", "it") {
			t.Fatalf("auto_land with an unfinished run: %v", err)
		}
		if after, _ := os.ReadFile(d.registryPath()); string(after) != string(before) {
			t.Fatalf("a refusal changed the registry:\n%s", after)
		}
	})
}

// S1899: the daemon stores the auto-answer setting, which is off when unset, and
// refuses the change while a run is unfinished.
func TestProjectsSetAutoAnswer(t *testing.T) {
	d, store, p := runDaemon(t, nil)
	if _, err := d.handle(context.Background(), MethodProjectsSet, setParams(t, `{"name":"p","cap":4}`)); err != nil {
		t.Fatal(err)
	}
	if f, _ := registry.Load(d.registryPath()); f.Projects[0].AutoAnswer {
		t.Fatalf("auto-answer is on when unset: %+v", f.Projects[0])
	}
	for _, want := range []bool{true, false} {
		if _, err := d.handle(context.Background(), MethodProjectsSet, setParams(t, fmt.Sprintf(`{"name":"p","auto_answer":%v}`, want))); err != nil {
			t.Fatalf("auto_answer %v: %v", want, err)
		}
		if f, _ := registry.Load(d.registryPath()); f.Projects[0].AutoAnswer != want || f.Projects[0].Cap != 4 {
			t.Fatalf("saved after %v: %+v", want, f.Projects[0])
		}
	}
	if _, err := store.Create(runrec.Record{ID: "a-run", Project: p.Name, State: runrec.StatePaused}); err != nil {
		t.Fatal(err)
	}
	before, _ := os.ReadFile(d.registryPath())
	_, err := d.handle(context.Background(), MethodProjectsSet, setParams(t, `{"name":"p","auto_answer":true}`))
	var re *ipc.Error
	if !errors.As(err, &re) || re.Code != CodeProjectBusy || re.Message != wantBusy("--auto-answer", "it") {
		t.Fatalf("auto_answer with an unfinished run: %v", err)
	}
	if after, _ := os.ReadFile(d.registryPath()); string(after) != string(before) {
		t.Fatalf("a refusal changed the registry:\n%s", after)
	}
}

// S2142 (adj 1410): the daemon stores the routine setting, which is off when unset,
// and refuses the change while a run is unfinished, as it refuses auto_answer.
func TestProjectsSetAutoAnswerRoutine(t *testing.T) {
	d, store, p := runDaemon(t, nil)
	if _, err := d.handle(context.Background(), MethodProjectsSet, setParams(t, `{"name":"p","cap":4}`)); err != nil {
		t.Fatal(err)
	}
	if f, _ := registry.Load(d.registryPath()); f.Projects[0].AutoAnswerRoutine {
		t.Fatalf("routine setting is on when unset: %+v", f.Projects[0])
	}
	for _, want := range []bool{true, false} {
		if _, err := d.handle(context.Background(), MethodProjectsSet, setParams(t, fmt.Sprintf(`{"name":"p","auto_answer_routine":%v}`, want))); err != nil {
			t.Fatalf("auto_answer_routine %v: %v", want, err)
		}
		if f, _ := registry.Load(d.registryPath()); f.Projects[0].AutoAnswerRoutine != want || f.Projects[0].Cap != 4 {
			t.Fatalf("saved after %v: %+v", want, f.Projects[0])
		}
	}
	if _, err := store.Create(runrec.Record{ID: "a-run", Project: p.Name, State: runrec.StatePaused}); err != nil {
		t.Fatal(err)
	}
	before, _ := os.ReadFile(d.registryPath())
	_, err := d.handle(context.Background(), MethodProjectsSet, setParams(t, `{"name":"p","auto_answer_routine":true}`))
	var re *ipc.Error
	if !errors.As(err, &re) || re.Code != CodeProjectBusy || re.Message != wantBusy("--auto-answer-routine", "it") {
		t.Fatalf("auto_answer_routine with an unfinished run: %v", err)
	}
	if after, _ := os.ReadFile(d.registryPath()); string(after) != string(before) {
		t.Fatalf("a refusal changed the registry:\n%s", after)
	}
}

// S2142; adj 1456: runDeps hands the engine the registry's file_answers switch,
// read at each call, so a keyed routine answer is refused while it is off.
func TestRunDepsFileAnswersFollowsRegistry(t *testing.T) {
	d, _, p := runDaemon(t, nil)
	for _, want := range []bool{true, false} {
		setting := want
		setAnswerRegistry(t, d, true, "", &setting)
		if got := d.runDeps(p).FileAnswers(); got != want {
			t.Fatalf("file_answers %v: runDeps FileAnswers() = %v", want, got)
		}
	}
}

// S1204: a mute is saved while a run is unfinished, since no run reads it,
// and the status of a muted project keeps its asks.
func TestProjectsSetMute(t *testing.T) {
	d, store, p := runDaemon(t, nil)
	if _, err := store.Create(runrec.Record{ID: "a-run", Project: p.Name, State: runrec.StatePaused}); err != nil {
		t.Fatal(err)
	}
	for _, want := range []bool{true, false} {
		if _, err := d.handle(context.Background(), MethodProjectsSet, setParams(t, fmt.Sprintf(`{"name":"p","muted":%v}`, want))); err != nil {
			t.Fatalf("muted %v: %v", want, err)
		}
		f, err := registry.Load(d.registryPath())
		if err != nil || f.Projects[0].Muted != want {
			t.Fatalf("saved after muted %v: %+v, %v", want, f, err)
		}
		if got := statusOf(t, d).Muted; got != want {
			t.Fatalf("status muted = %v, want %v", got, want)
		}
	}

	ps := projectStatus(registry.Project{Name: "p", Adj: true, Muted: true}, source.Snapshot{
		Open: source.Result[[]adjcli.Record]{Value: []adjcli.Record{{ID: 11, Key: "ui.x"}}},
	}, time.Now())
	if !ps.Muted || len(ps.Open) != 1 || ps.NeedsYou != 1 {
		t.Fatalf("status of a muted project: %+v", ps)
	}
}

func TestSetsNothingCountsAutoLand(t *testing.T) {
	v := false
	if (SetProjectParams{Name: "p", AutoLand: &v}).SetsNothing() {
		t.Fatal("auto_land alone sets nothing")
	}
}

func TestSetsNothingCountsBell(t *testing.T) {
	v := false
	if (SetProjectParams{Name: "p", Bell: &v}).SetsNothing() {
		t.Fatal("bell alone sets nothing")
	}
}

func TestSetsNothingCountsWakeCommit(t *testing.T) {
	v := false
	if (SetProjectParams{Name: "p", WakeCommit: &v}).SetsNothing() {
		t.Fatal("wake_commit alone sets nothing")
	}
}

func TestSetsNothingCountsFileLater(t *testing.T) {
	v := false
	if (SetProjectParams{Name: "p", FileLater: &v}).SetsNothing() {
		t.Fatal("file_later alone sets nothing")
	}
}

func TestProjectsSetUIPassSkills(t *testing.T) {
	d, _, _ := runDaemon(t, nil)
	for _, raw := range []string{`{"name":"p","ui_pass_skills":["tui-design","frontend-design"]}`, `{"name":"p","ui_pass_skills":[]}`} {
		got, err := d.handle(context.Background(), MethodProjectsSet, setParams(t, raw))
		if err != nil {
			t.Fatal(err)
		}
		data, _ := json.Marshal(got)
		var result struct {
			Project map[string]json.RawMessage `json:"project"`
		}
		if err := json.Unmarshal(data, &result); err != nil {
			t.Fatal(err)
		}
		var input struct {
			Skills []string `json:"ui_pass_skills"`
		}
		json.Unmarshal([]byte(raw), &input)
		var skills []string
		if result.Project["ui_pass_skills"] != nil {
			json.Unmarshal(result.Project["ui_pass_skills"], &skills)
		}
		if len(input.Skills) != len(skills) || (len(skills) > 0 && !reflect.DeepEqual(input.Skills, skills)) {
			t.Fatalf("returned %s", data)
		}
		saved, _ := os.ReadFile(d.registryPath())
		if len(input.Skills) > 0 && !strings.Contains(string(saved), "tui-design") {
			t.Fatalf("not saved: %s", saved)
		}
		if len(input.Skills) == 0 && strings.Contains(string(saved), "tui-design") {
			t.Fatalf("not cleared: %s", saved)
		}
	}
	before, _ := os.ReadFile(d.registryPath())
	for _, bad := range []string{"", " ", "a\x00b", "a\nb", "a\rb"} {
		raw, _ := json.Marshal(map[string]any{"name": "p", "ui_pass_skills": []string{bad}})
		_, err := d.handle(context.Background(), MethodProjectsSet, raw)
		var re *ipc.Error
		if !errors.As(err, &re) || re.Code != CodeBadParams || !strings.Contains(re.Message, "ui_pass_skills") {
			t.Errorf("%q: %v", bad, err)
		}
	}
	after, _ := os.ReadFile(d.registryPath())
	if string(before) != string(after) {
		t.Fatal("invalid skills changed registry")
	}
}

func TestProjectsSetUIPassSkillsStrictNames(t *testing.T) {
	d, _, _ := runDaemon(t, nil)
	before, err := os.ReadFile(d.registryPath())
	if err != nil {
		t.Fatal(err)
	}
	for _, bad := range []string{"a,b", " b", "b ", "", "a\r", "a\n", "a\x00"} {
		t.Run(fmt.Sprintf("%q", bad), func(t *testing.T) {
			raw, err := json.Marshal(map[string]any{"name": "p", "ui_pass_skills": []string{"ok", bad}})
			if err != nil {
				t.Fatal(err)
			}
			_, err = d.handle(context.Background(), MethodProjectsSet, raw)
			var re *ipc.Error
			if !errors.As(err, &re) || re.Code != CodeBadParams || !strings.Contains(re.Message, "ui_pass_skills:") || !strings.Contains(re.Message, fmt.Sprintf("%q", bad)) {
				t.Fatalf("name %q: expected quoted bad_params: %v", bad, err)
			}
			if bad == "" && !strings.Contains(re.Message, "item 2") {
				t.Fatalf("missing blank position: %v", err)
			}
		})
	}
	after, err := os.ReadFile(d.registryPath())
	if err != nil {
		t.Fatal(err)
	}
	if string(before) != string(after) {
		t.Fatal("invalid skills changed registry")
	}
}

// ui_pass_rows and spec_check_rows are lists of matrix rows: a good list is
// returned and saved, [] clears it, and a bad list is bad_params that saves
// nothing.
func TestProjectsSetRowLists(t *testing.T) {
	for _, tc := range []struct {
		name, key string
		rows      func(registry.Project) []string
		good, bad [][]string
	}{
		{"TestProjectsSetUIPassRows", "ui_pass_rows", func(p registry.Project) []string { return p.UIPassRows },
			[][]string{{"r36", "r14"}, {}}, [][]string{{"r36", "r36"}, {""}, {"r1x"}, {"16"}, {" r36"}}},
		{"TestProjectsSetSpecCheckRows", "spec_check_rows", func(p registry.Project) []string { return p.SpecCheckRows },
			[][]string{{"r16", "r24"}, {}}, [][]string{{"r1x"}, {"16"}, {""}, {"r16", "r16"}, {" r16"}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			d, _, _ := runDaemon(t, nil)
			for _, rows := range tc.good {
				raw, _ := json.Marshal(map[string]any{"name": "p", tc.key: rows})
				got, err := d.handle(context.Background(), MethodProjectsSet, raw)
				if err != nil {
					t.Fatal(err)
				}
				want := append([]string(nil), rows...)
				if returned := tc.rows(got.(SetProjectResult).Project); !reflect.DeepEqual(returned, want) {
					t.Errorf("returned rows %v, want %v", returned, rows)
				}
				f, err := registry.Load(d.registryPath())
				if err != nil {
					t.Fatal(err)
				}
				if saved := tc.rows(f.Projects[0]); !reflect.DeepEqual(saved, want) {
					t.Errorf("saved rows %v, want %v", saved, rows)
				}
			}
			before, _ := os.ReadFile(d.registryPath())
			for _, rows := range tc.bad {
				raw, _ := json.Marshal(map[string]any{"name": "p", tc.key: rows})
				_, err := d.handle(context.Background(), MethodProjectsSet, raw)
				var re *ipc.Error
				if !errors.As(err, &re) || re.Code != CodeBadParams || !strings.Contains(re.Message, tc.key) {
					t.Errorf("%v: %v", rows, err)
				}
			}
			if after, _ := os.ReadFile(d.registryPath()); string(before) != string(after) {
				t.Fatal("an invalid list changed the registry")
			}
		})
	}
}

func TestProjectsSetAllowAddAppendsToTheList(t *testing.T) {
	d, _, _ := runDaemon(t, nil)
	set := func(raw string) (registry.Project, error) {
		t.Helper()
		got, err := d.handle(context.Background(), MethodProjectsSet, setParams(t, raw))
		if err != nil {
			return registry.Project{}, err
		}
		return got.(SetProjectResult).Project, nil
	}
	list := func() []string {
		t.Helper()
		f, err := registry.Load(d.registryPath())
		if err != nil {
			t.Fatal(err)
		}
		return f.Projects[0].Permissions["implementer"].Allow
	}

	// A project with no entry starts from the default, with its check command.
	if _, err := set(`{"name":"p","allow_add":{"implementer":["Bash(python3 *)"]}}`); err != nil {
		t.Fatal(err)
	}
	want := append(engine.DefaultImplementerAllowlist("go test ./..."), "Bash(python3 *)")
	if got := list(); !reflect.DeepEqual(got, want) {
		t.Fatalf("from the default:\n got %q\nwant %q", got, want)
	}

	// A project with a list appends to it; the same call again adds nothing.
	editProject(t, d, func(p *registry.Project) {
		p.Permissions = map[string]registry.Permission{"implementer": {Allow: []string{"Read", "Edit"}}}
	})
	for i := range 2 {
		res, err := set(`{"name":"p","allow_add":{"implementer":["Bash(python3 *)"]}}`)
		if err != nil {
			t.Fatal(err)
		}
		if got := list(); !reflect.DeepEqual(got, []string{"Read", "Edit", "Bash(python3 *)"}) || !reflect.DeepEqual(res.Permissions["implementer"].Allow, got) {
			t.Fatalf("call %d: %q, result %+v", i+1, got, res.Permissions)
		}
	}
	// A pattern repeated inside one call counts once, and one already in the list is skipped.
	if _, err := set(`{"name":"p","allow_add":{"implementer":["Edit","Write","Write"]}}`); err != nil {
		t.Fatal(err)
	}
	if got := list(); !reflect.DeepEqual(got, []string{"Read", "Edit", "Bash(python3 *)", "Write"}) {
		t.Fatalf("duplicates: %q", got)
	}

	before, _ := os.ReadFile(d.registryPath())
	for raw, want := range map[string]string{
		`{"name":"p","allow_add":{"reviewer":["Read"]}}`:                                           "role reviewer is read-only, so it takes no allowlist",
		`{"name":"p","allow_add":{"implementer":["Read"]},"permissions":{"implementer":["Edit"]}}`: "permissions and allow_add both set implementer",
		`{"name":"p","allow_add":{"implementer":[""]}}`:                                            "permissions.implementer has a blank pattern",
		`{"name":"p","allow_add":{"implementer":[]}}`:                                              "permissions.implementer must be the preset read-only or a non-empty list of patterns",
		`{"name":"p","allow_add":{"bogus":["Read"]}}`:                                              "unknown role",
	} {
		_, err := set(raw)
		var re *ipc.Error
		if !errors.As(err, &re) || re.Code != CodeBadParams || !strings.Contains(re.Message, want) {
			t.Errorf("%s: %v, want bad_params %q", raw, err, want)
		}
	}
	if got, _ := os.ReadFile(d.registryPath()); string(got) != string(before) {
		t.Fatalf("a refusal changed the registry:\n%s", got)
	}

	// An implementer held to the read-only preset cannot gain patterns by adding.
	editProject(t, d, func(p *registry.Project) {
		p.Permissions = map[string]registry.Permission{"implementer": {Preset: "read-only"}}
	})
	_, err := set(`{"name":"p","allow_add":{"implementer":["Read"]}}`)
	var re *ipc.Error
	if !errors.As(err, &re) || re.Code != CodeBadParams || !strings.Contains(re.Message, "read-only preset") {
		t.Fatalf("read-only implementer: %v", err)
	}
}

func TestProjectsSetImplementerPreset(t *testing.T) {
	d, _, _ := runDaemon(t, nil)
	const check = "python3 -m unittest discover -s tests -t tests"
	set := func(raw string) (registry.Project, error) {
		t.Helper()
		got, err := d.handle(context.Background(), MethodProjectsSet, setParams(t, raw))
		if err != nil {
			return registry.Project{}, err
		}
		return got.(SetProjectResult).Project, nil
	}
	res, err := set(`{"name":"p","check_command":"` + check + `","implementer_preset":"python"}`)
	if err != nil {
		t.Fatal(err)
	}
	want, _ := engine.ImplementerPreset("python", check)
	if res.CheckCommand != check || !reflect.DeepEqual(res.Permissions["implementer"].Allow, want) {
		t.Fatalf("preset with the new check command: %+v", res)
	}
	saved, _ := registry.Load(d.registryPath())
	if !reflect.DeepEqual(saved.Projects[0], res) {
		t.Fatalf("saved %+v, result %+v", saved.Projects[0], res)
	}

	// The preset uses the check command already saved when the call sets none.
	if _, err := set(`{"name":"p","permissions":{"implementer":null}}`); err != nil {
		t.Fatal(err)
	}
	res, err = set(`{"name":"p","implementer_preset":"go"}`)
	if err != nil || !reflect.DeepEqual(res.Permissions["implementer"].Allow, engine.DefaultImplementerAllowlist(check)) {
		t.Fatalf("go preset: %+v, %v", res.Permissions, err)
	}

	// allow_add in the same call follows the preset.
	res, err = set(`{"name":"p","implementer_preset":"python","allow_add":{"implementer":["Bash(make *)"]}}`)
	want, _ = engine.ImplementerPreset("python", check)
	if err != nil || !reflect.DeepEqual(res.Permissions["implementer"].Allow, append(want, "Bash(make *)")) {
		t.Fatalf("preset then add: %+v, %v", res.Permissions, err)
	}

	before, _ := os.ReadFile(d.registryPath())
	for raw, want := range map[string]string{
		`{"name":"p","implementer_preset":"rust"}`:                                          `unknown preset "rust" (presets: go, python)`,
		`{"name":"p","implementer_preset":"python","permissions":{"implementer":["Edit"]}}`: "permissions and implementer_preset both set implementer",
		`{"name":"p","implementer_preset":"python","permissions":{"implementer":null}}`:     "permissions and implementer_preset both set implementer",
	} {
		_, err := set(raw)
		var re *ipc.Error
		if !errors.As(err, &re) || re.Code != CodeBadParams || re.Message != want {
			t.Errorf("%s: %v, want bad_params %q", raw, err, want)
		}
	}
	if got, _ := os.ReadFile(d.registryPath()); string(got) != string(before) {
		t.Fatalf("a refusal changed the registry:\n%s", got)
	}
}

func TestProjectsSetSafeFieldsWhileARunIsUnfinished(t *testing.T) {
	d, store, p := runDaemon(t, nil)
	if _, err := store.Create(runrec.Record{ID: "a-run", Project: p.Name, State: runrec.StatePaused}); err != nil {
		t.Fatal(err)
	}
	for _, raw := range []string{
		`{"name":"p","cap":2}`, `{"name":"p","worktree_pattern":"w/{id}"}`, `{"name":"p","branch_pattern":"b/{id}"}`,
		`{"name":"p","budget_minutes":30}`, `{"name":"p","budget_tokens":5000}`,
		`{"name":"p","cap":3,"budget_minutes":31,"budget_tokens":5001,"worktree_pattern":"x/{id}","branch_pattern":"y/{id}"}`,
	} {
		if _, err := d.handle(context.Background(), MethodProjectsSet, setParams(t, raw)); err != nil {
			t.Errorf("%s: %v", raw, err)
		}
	}
	f, _ := registry.Load(d.registryPath())
	got := f.Projects[0]
	if got.Cap != 3 || got.Budgets != (registry.Budgets{Minutes: 31, Tokens: 5001}) || got.WorktreePattern != "x/{id}" || got.BranchPattern != "y/{id}" {
		t.Fatalf("safe fields did not save: %+v", got)
	}

	// One refused field refuses the call and saves nothing, and the message
	// names the refused fields in the call's order.
	before, _ := os.ReadFile(d.registryPath())
	pronoun := map[string]string{"--push": "it", "--push, --check and --check-minutes": "them", "--ui-doc, --ui-pass-skills and --spec-check-rows": "them"}
	for raw, fields := range map[string]string{
		`{"name":"p","cap":9,"push":true}`:                                                     "--push",
		`{"name":"p","cap":9,"check_command":"make","check_minutes":3,"push":false}`:           "--push, --check and --check-minutes",
		`{"name":"p","cap":9,"ui_doc":"d.md","ui_pass_skills":["a"],"spec_check_rows":["r1"]}`: "--ui-doc, --ui-pass-skills and --spec-check-rows",
	} {
		_, err := d.handle(context.Background(), MethodProjectsSet, setParams(t, raw))
		var re *ipc.Error
		want := wantBusy(fields, pronoun[fields])
		if !errors.As(err, &re) || re.Code != CodeProjectBusy || re.Message != want {
			t.Errorf("%s: %v\nwant %s", raw, err, want)
		}
	}
	if after, _ := os.ReadFile(d.registryPath()); string(after) != string(before) {
		t.Fatalf("a refusal changed the registry:\n%s", after)
	}
}

func TestSetProjectParamsWire(t *testing.T) {
	preset := "python"
	p := SetProjectParams{Name: "p", AllowAdd: map[string][]string{"implementer": {"Bash(make *)"}}, Preset: &preset}
	b, err := json.Marshal(p)
	if err != nil {
		t.Fatal(err)
	}
	if string(b) != `{"name":"p","implementer_preset":"python","allow_add":{"implementer":["Bash(make *)"]}}` {
		t.Fatalf("wire form: %s", b)
	}
	var back SetProjectParams
	if err := json.Unmarshal(b, &back); err != nil || !reflect.DeepEqual(back, p) {
		t.Fatalf("round trip: %+v, %v", back, err)
	}
	// Either new field alone is a field to set.
	if (SetProjectParams{Name: "p", AllowAdd: map[string][]string{"implementer": {"x"}}}).SetsNothing() || (SetProjectParams{Name: "p", Preset: &preset}).SetsNothing() {
		t.Fatal("allow_add or implementer_preset alone sets nothing")
	}
	if !(SetProjectParams{Name: "p", AllowAdd: map[string][]string{}}).SetsNothing() {
		t.Fatal("an empty allow_add sets a field")
	}
	var run RunParams
	if err := json.Unmarshal([]byte(`{"project":"p","item":"S1","allow_no_check":true}`), &run); err != nil || !run.AllowNoCheck {
		t.Fatalf("allow_no_check: %+v, %v", run, err)
	}
}

func TestProjectsSetRefusesEachFieldAStartedRunReads(t *testing.T) {
	d, store, p := runDaemon(t, nil)
	if _, err := store.Create(runrec.Record{ID: "a-run", Project: p.Name, State: runrec.StateImplement}); err != nil {
		t.Fatal(err)
	}
	before, _ := os.ReadFile(d.registryPath())
	for raw, field := range map[string]string{
		`{"name":"p","push":true}`:                          "--push",
		`{"name":"p","ui_doc":"d.md"}`:                      "--ui-doc",
		`{"name":"p","ui_pass_skills":["a"]}`:               "--ui-pass-skills",
		`{"name":"p","spec_check_rows":["r1"]}`:             "--spec-check-rows",
		`{"name":"p","ui_pass_rows":["r36","r14"]}`:         "--ui-pass-rows",
		`{"name":"p","check_command":"make"}`:               "--check",
		`{"name":"p","round_check_command":"f"}`:            "--round-check",
		`{"name":"p","check_minutes":3}`:                    "--check-minutes",
		`{"name":"p","environment_lines":["x"]}`:            "--env-line",
		`{"name":"p","permissions":{"implementer":null}}`:   "--permission",
		`{"name":"p","implementer_preset":"go"}`:            "--preset",
		`{"name":"p","allow_add":{"implementer":["Read"]}}`: "--allow",
		`{"name":"p","vendor_env":{"codex":{"A":"1"}}}`:     "--vendor-env",
	} {
		_, err := d.handle(context.Background(), MethodProjectsSet, setParams(t, raw))
		var re *ipc.Error
		want := wantBusy(field, "it")
		if !errors.As(err, &re) || re.Code != CodeProjectBusy || re.Message != want {
			t.Errorf("%s: %v", raw, err)
		}
	}
	if after, _ := os.ReadFile(d.registryPath()); string(after) != string(before) {
		t.Fatalf("a refusal changed the registry:\n%s", after)
	}
}

// wantBusy is the project_busy message for the unfinished run a-run of project
// p; reads is the flags a running slice reads, and pronoun is "it" or "them".
func wantBusy(reads, pronoun string) string {
	return "project p has unfinished runs: a-run; a running slice reads " + reads + ", so set " + pronoun + " after they finish or stop (--cap, --bell, the budgets and the worktree and branch patterns may change now)"
}
