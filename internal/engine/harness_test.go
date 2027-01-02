// SPDX-License-Identifier: GPL-3.0-or-later

package engine

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/squalor-xyz/ork/internal/clitest"
	"github.com/squalor-xyz/ork/internal/feedbackinbox"
	"github.com/squalor-xyz/ork/internal/registry"
	"github.com/squalor-xyz/ork/internal/runrec"
	"github.com/squalor-xyz/ork/internal/slicercli"
)

// sharedFakes holds the fake scripts of the landing tests (name to path),
// written once per test binary, because the first run of a newly written
// script is slow on some hosts. A landing test links them into its own
// directory.
var sharedFakes = map[string]string{}

func TestMain(m *testing.M) {
	clitest.Main()
	dir, err := os.MkdirTemp("", "ork-fakes")
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	// The git identity of every test is set once for the process, so a test
	// can run in parallel: t.Setenv is not allowed there (S1718).
	gitConfig := filepath.Join(dir, "gitconfig")
	if err := os.WriteFile(gitConfig, nil, 0o644); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	for k, v := range map[string]string{
		"GIT_CONFIG_GLOBAL": gitConfig, "GIT_CONFIG_NOSYSTEM": "1",
		"GIT_AUTHOR_NAME": "Test", "GIT_COMMITTER_NAME": "Test",
		"GIT_AUTHOR_EMAIL": "test@example.invalid", "GIT_COMMITTER_EMAIL": "test@example.invalid",
		// A fake that runs as a race-built test binary would sleep one second
		// at exit (see clitest.Install).
		"GORACE": "atexit_sleep_ms=0",
	} {
		if k == "GORACE" && os.Getenv(k) != "" {
			continue
		}
		os.Setenv(k, v)
	}
	for name, body := range map[string]string{"slicer": fakeSlicerScript, "gitw": fakeGitScript} {
		sharedFakes[name] = filepath.Join(dir, name)
		if err := os.WriteFile(sharedFakes[name], []byte(body), 0o755); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
	}
	code := clitest.Run(m)
	os.RemoveAll(dir)
	os.Exit(code)
}

// decidedTests holds the tests that parallel or serial has already decided.
var decidedTests sync.Map

// decide records that t is decided and reports whether it was not before.
func decide(t *testing.T) bool {
	if _, done := decidedTests.LoadOrStore(t, true); done {
		return false
	}
	t.Cleanup(func() { decidedTests.Delete(t) })
	return true
}

// parallel lets a top-level test run alongside the others. A helper that
// builds the test's fixtures calls it first, so a test that uses the helper
// runs in parallel without a line of its own, and a test that calls two such
// helpers pauses once. A subtest does not pause: its parent runs the subtests
// one after another. A test that needs t.Setenv or t.Chdir calls serial first,
// so a helper that calls parallel leaves it alone (S1718).
func parallel(t *testing.T) {
	t.Helper()
	if strings.Contains(t.Name(), "/") || !decide(t) {
		return
	}
	t.Parallel()
}

// serial keeps the test out of parallel, for a test that calls t.Setenv or
// t.Chdir (they panic in a parallel test).
func serial(t *testing.T) {
	t.Helper()
	decide(t)
}

const (
	item     = "S04"
	gitTitle = "S04: engine core for one slice"
)

// Reports a role writes. Every one ends with the Owner needed section.
const (
	implReport   = "Diff stat.\n\nTests: 12 passed, 0 failed\n\n## Owner needed\n\nnone\n"
	gatePass     = "VERDICT: PASS\n\n- earlier blockers resolved\nTests: 12 passed, 0 failed\n\n## Owner needed\n\nnone\n"
	gateFail     = "VERDICT: FAIL\n\n- engine.go:10 missing nil check\nTests: 12 passed, 0 failed\n\n## Owner needed\n\nnone\n"
	finishReport = "Closed S04.\n\n## Owner needed\n\nnone\n"
)

var cleanReview = review("nothing", "nothing", "nothing", "nothing")

func findingsReview(a string) string { return review(a, "nothing", "nothing", "nothing") }

// fakeClock moves one second on every call, or step when step is set.
type fakeClock struct {
	mu   sync.Mutex
	t    time.Time
	step time.Duration
}

func (c *fakeClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	step := c.step
	if step == 0 {
		step = time.Second
	}
	c.t = c.t.Add(step)
	return c.t
}

type fakeSleep struct {
	mu     sync.Mutex
	delays []time.Duration
}

func (s *fakeSleep) Sleep(ctx context.Context, d time.Duration) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.delays = append(s.delays, d)
	return ctx.Err()
}

// fakeRunner answers role rounds from a script. The default script returns a
// good report for each role, with a session id per role.
type fakeRunner struct {
	mu     sync.Mutex
	reqs   []Request
	script func(req Request, n int) (Result, error)
	exits  map[string]ExitClass // scripted exit by adapter row
}

func (f *fakeRunner) Run(ctx context.Context, req Request) (Result, error) {
	f.mu.Lock()
	n := len(f.reqs)
	f.reqs = append(f.reqs, req)
	script := f.script
	f.mu.Unlock()
	if req.OnStart != nil {
		req.OnStart(4000 + n)
	}
	if script != nil {
		if res, err := script(req, n); res.Exit != "" || err != nil {
			return res, err
		}
	}
	if class := f.exits[req.Vendor]; class != "" {
		return Result{Exit: class, Session: "failed-" + req.Vendor}, nil
	}
	return defaultResult(req), nil
}

func (f *fakeRunner) requests() []Request {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]Request(nil), f.reqs...)
}

func (f *fakeRunner) roles() []string {
	var out []string
	for _, r := range f.requests() {
		out = append(out, fmt.Sprintf("%s-%d", r.Role, r.Round))
	}
	return out
}

func defaultResult(req Request) Result {
	res := Result{Exit: ExitOK, Session: "sess-" + req.Role, Tokens: 1000, CostUSD: 0.5}
	switch req.Role {
	case RoleImplementer:
		res.Report = implReport
		if strings.Contains(req.Brief, "## Finish step") {
			res.Report = finishReport
		}
	case RoleReviewer, RoleUI:
		res.Report = cleanReview
	case RoleGate:
		res.Report = gatePass
	}
	return res
}

type fakeChecks struct {
	mu           sync.Mutex
	calls        []string // "dir|command"
	outputs      []CheckOutput
	err          error
	errAt        map[int]error // the call number (from 0) that returns this error and runs nothing
	byCommand    map[string]CheckOutput
	errByCommand map[string]error
}

func (f *fakeChecks) Run(ctx context.Context, dir, command string, timeout time.Duration) (CheckOutput, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	n := len(f.calls)
	f.calls = append(f.calls, dir+"|"+command)
	if f.err != nil {
		return CheckOutput{}, f.err
	}
	if err := f.errAt[n]; err != nil {
		return CheckOutput{}, err
	}
	if err := f.errByCommand[command]; err != nil {
		return CheckOutput{}, err
	}
	if out, ok := f.byCommand[command]; ok {
		return out, nil
	}
	if len(f.outputs) == 0 {
		return CheckOutput{OK: true, Output: "ok  \tall packages\n"}, nil
	}
	return f.outputs[min(n, len(f.outputs)-1)], nil
}

type fakeProc struct {
	alive  map[int]bool
	killed []int
}

func (f *fakeProc) Alive(pgid int) bool { return f.alive[pgid] }
func (f *fakeProc) Kill(pgid int) error {
	f.killed = append(f.killed, pgid)
	delete(f.alive, pgid)
	return nil
}

type harnessOpts struct {
	routes    []clitest.Route                   // answered before the defaults
	routesFor func(P, W string) []clitest.Route // the same, for routes that name the paths
	project   func(*registry.Project)
	exclude   *string       // contents of .git/info/exclude; nil means the file does not exist
	contract  int           // relay contract version the fake slicer prints: 12 (default) or 13
	clockStep time.Duration // how far Deps.Now moves on each call; zero means one second
	serial    bool          // the test sets the environment: the harness neither runs it in parallel nor leaves the fakes' routes out of it
}

// serialHarness is the option of a test that calls t.Setenv or t.Chdir after
// newHarness, or runs a fake by name through PATH (S1718).
func serialHarness(o *harnessOpts) { o.serial = true }

// diffRoute includes the run's own tracking paths before changed (adj 600, adj 602).
// Use diffRouteExact for a diff that must list no tracking paths.
func diffRoute(W, base string, changed ...string) clitest.Route {
	paths := append([]string{".slicer/index.json", "landed-changed/" + item + ".md"}, changed...)
	return diffRouteExact(W, base, paths...)
}

// diffRouteExact routes a diff listing only changed, without tracking defaults.
func diffRouteExact(W, base string, changed ...string) clitest.Route {
	var stdout string
	for _, path := range changed {
		stdout += path + "\x00"
	}
	return clitest.Route{Tool: "git", Args: []string{"-C", W, "diff", "--name-only", "-z", "--no-renames", "--no-relative", base}, Stdout: stdout}
}

func TestDiffRouteAddsTrackingPaths(t *testing.T) {
	got := diffRoute("W", "base", "internal/tui/x_test.go")
	want := clitest.Route{Tool: "git", Args: []string{"-C", "W", "diff", "--name-only", "-z", "--no-renames", "--no-relative", "base"}, Stdout: ".slicer/index.json\x00landed-changed/S04.md\x00internal/tui/x_test.go\x00"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("diffRoute = %#v, want %#v", got, want)
	}
}

func TestDiffRouteExactListsOnlyGivenPaths(t *testing.T) {
	got := diffRouteExact("W", "base", "internal/tui/x_test.go")
	want := clitest.Route{Tool: "git", Args: []string{"-C", "W", "diff", "--name-only", "-z", "--no-renames", "--no-relative", "base"}, Stdout: "internal/tui/x_test.go\x00"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("diffRouteExact = %#v, want %#v", got, want)
	}
}

func TestDiffRouteWithNoPathsStillAddsTrackingPaths(t *testing.T) {
	got := diffRoute("W", "base")
	if want := ".slicer/index.json\x00landed-changed/S04.md\x00"; got.Stdout != want {
		t.Fatalf("empty diffRoute stdout = %q, want %q", got.Stdout, want)
	}
}

func TestNoRendersHarnessDiffCarriesTrackingPaths(t *testing.T) {
	h := noRendersHarness(t, "- `internal/tui/scroll_sweep_test.go`", "internal/tui/scroll_sweep_test.go")
	h.start()
	wantArgs := []string{"-C", h.W, "diff", "--name-only", "-z", "--no-renames", "--no-relative", "base"}
	var args []string
	for _, call := range h.fake.CallsTo("git") {
		if reflect.DeepEqual(call.Args, wantArgs) {
			args = call.Args
			break
		}
	}
	if args == nil {
		t.Fatal("engine made no expected git diff --name-only call")
	}
	// Replay the engine's recorded call to inspect the installed fake's output.
	out, err := exec.Command(h.fake.Bin("git"), args...).Output()
	if err != nil {
		t.Fatalf("replay git diff: %v", err)
	}
	if want := ".slicer/index.json\x00landed-changed/S04.md\x00internal/tui/scroll_sweep_test.go\x00"; string(out) != want {
		t.Fatalf("harness diff stdout = %q, want %q", out, want)
	}
	_, ui, _ := briefsOf(h)
	if !strings.Contains(ui, "## No renders expected") {
		t.Fatalf("UI brief lacks No renders expected:\n%s", ui)
	}
}

type harness struct {
	t      *testing.T
	fake   *clitest.Fake
	proj   registry.Project
	P, W   string
	store  *runrec.Store
	runner *fakeRunner
	checks *fakeChecks
	proc   *fakeProc
	sleep  *fakeSleep
	deps   Deps
	cfg    Config
}

func sliceJSON() string {
	return `{"id":"S04","title":"Engine","status":"started","slice":{"id":"S04","title":"Engine","size":"M","sections":[` +
		`{"heading":"Why","body":"Because."},{"heading":"Git","body":"One commit: \"` + gitTitle + `\"."}]}}`
}

func stepReplies(n int) []clitest.Reply {
	var out []clitest.Reply
	for i := 1; i <= n; i++ {
		out = append(out, clitest.Reply{Stdout: fmt.Sprintf(`{"step":{"id":"%d"}}`, i)})
	}
	return out
}

func newHarness(t *testing.T, opts ...func(*harnessOpts)) *harness {
	t.Helper()
	var o harnessOpts
	for _, f := range opts {
		f(&o)
	}
	if o.serial {
		serial(t)
	} else {
		parallel(t)
	}
	root := t.TempDir()
	P := filepath.Join(root, "ork")
	if err := os.MkdirAll(filepath.Join(P, ".git", "info"), 0o755); err != nil {
		t.Fatal(err)
	}
	if o.exclude != nil {
		if err := os.WriteFile(filepath.Join(P, ".git", "info", "exclude"), []byte(*o.exclude), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	proj := registry.Project{
		Name: "ork", Path: P, CheckCommand: "go test ./...", CheckMinutes: 10,
		EnvironmentLines: []string{"Shell: zsh on darwin.", "Go 1.27.2."},
	}
	// The default is off: these tests rest at the approval card and approve by
	// hand. A test of the automatic landing (S331) sets AutoLand to nil.
	noAutoLand := false
	proj.AutoLand = &noAutoLand
	if o.project != nil {
		o.project(&proj)
	}
	wtPattern, brPattern := ".worktrees/{id}", "{id}"
	if proj.WorktreePattern != "" {
		wtPattern = proj.WorktreePattern
	}
	if proj.BranchPattern != "" {
		brPattern = proj.BranchPattern
	}
	W := filepath.Join(P, strings.ReplaceAll(wtPattern, "{id}", item))
	branch := strings.ReplaceAll(brPattern, "{id}", item)
	s := func(args ...string) clitest.Route { return clitest.Route{Tool: "slicer", Args: args} }
	g := func(args ...string) clitest.Route { return clitest.Route{Tool: "git", Args: args} }
	with := func(r clitest.Route, stdout string) clitest.Route { r.Stdout = stdout; return r }
	routes := append([]clitest.Route{}, o.routes...)
	if o.routesFor != nil {
		routes = append(routes, o.routesFor(P, W)...)
	}
	version := 12
	if o.contract != 0 {
		version = o.contract
	}
	routes = append(routes,
		clitest.Route{Tool: "go", Args: []string{"-C", W, "vet"}, Prefix: true},
		clitest.Route{Tool: "go", Args: []string{"-C", W, "list"}, Prefix: true},
		clitest.Route{Tool: "slicer", Args: []string{"ai", "relay", "--json", "--root", P}, File: filepath.Join("..", "..", "testdata", "cli", "slicer", fmt.Sprintf("relay-v%d.json", version))},
		with(clitest.Route{Tool: "slicer", Args: []string{"relay-run", "begin"}, Prefix: true}, `{"run":{"id":"run-1"}}`),
		with(clitest.Route{Tool: "slicer", Args: []string{"relay-run", "ask"}, Prefix: true}, `{"question":{"id":"q1"}}`),
		with(clitest.Route{Tool: "slicer", Args: []string{"relay-run", "answer"}, Prefix: true}, `{}`),
		with(s("show", item, "--json", "--lean", "--root", W), sliceJSON()),
		// ork reads the cited paths from the main checkout (adj 1029).
		with(s("show", item, "--json", "--lean", "--root", P), sliceJSON()),
		with(s("config", "implement_finish", "--json", "--root", W), `{"key":"implement_finish","value":"done"}`),
		// The changelog entry folder is off by default (S332): no gate test needs an entry file.
		with(s("config", "--json", "--root", W), `{"changelog_path":"","changelog_entries_dir":"landed-changed"}`),
		with(s("check", "--json", "--root", W), `{"ok":true,"stale_render":[],"stale_sync":[],"problems":[],"warnings":[]}`),
		// Setup renders a worktree it creates (S2077); a test's own render route wins.
		with(clitest.Route{Tool: "slicer", Args: []string{"render"}, Prefix: true}, `{}`),
		with(s("relay-run", "begin", item, "--worktree", W, "--json", "--root", W), `{"run":{"id":"run-1","items":["S04"],"state":"active"}}`),
		clitest.Route{Tool: "slicer", Args: []string{"relay-run", "step", "run-1"}, Prefix: true, Seq: stepReplies(80)},
		with(clitest.Route{Tool: "slicer", Args: []string{"relay-run", "end", "run-1"}, Prefix: true}, `{"run":{"id":"run-1","state":"ended"}}`),
		with(clitest.Route{Tool: "slicer", Args: []string{"note", item}, Prefix: true}, `{"id":"S04","added":true}`),
		// ork's own finish step on a plain v13 run (S384).
		with(clitest.Route{Tool: "slicer", Args: []string{"done", item}, Prefix: true}, `{"id":"S04","status":"done"}`),
		with(clitest.Route{Tool: "slicer", Args: []string{"handoff", item}, Prefix: true}, `{"id":"S04","status":"handoff"}`),
		with(g("-C", P, "rev-parse", "--git-path", "info/exclude"), ".git/info/exclude\n"),
		with(g("-C", P, "rev-parse", "--git-common-dir"), filepath.Join(P, ".git")+"\n"),
		with(g("-C", P, "rev-parse", "HEAD"), "base123\n"),
		clitest.Route{Tool: "git", Args: []string{"-C", P, "worktree", "add", W, "-b", branch}, MakeDir: W},
		// The project is the repository root (S293); a test that wants a
		// subfolder routes its own prefix first.
		g("-C", P, "rev-parse", "--show-prefix"),
		g("-C", W, "status", "--porcelain"),
		g("-C", W, "status", "--untracked-files=normal", "--porcelain=v1", "-z"),
		g("-C", W, "diff", "HEAD", "--binary", "--no-ext-diff"),
		// A claude-local implementer reads the stat when its session starts (S841);
		// withDiff routes ahead of this one and wins.
		g("-C", W, "diff", "--stat", "HEAD"),
		g("-C", W, "ls-files", "--others", "--exclude-standard", "-z"),
		g("-C", W, "add", "-A"),
		g("-C", W, "commit", "-m", gitTitle),
		with(g("-C", W, "rev-parse", "HEAD"), "0123abc\n"),
		// The landing (S119) on a base branch that did not move.
		with(g("-C", P, "symbolic-ref", "--short", "HEAD"), "main\n"),
		g("-C", P, "status", "--porcelain=v1", "-z", "--untracked-files=all"),
		clitest.Route{Tool: "git", Args: []string{"-C", P, "merge-base", "--is-ancestor", branch, "main"}, Exit: 1},
		g("-C", W, "merge-base", "--is-ancestor", "main", "HEAD"),
		g("-C", P, "merge", "--ff-only", branch),
		with(clitest.Route{Tool: "slicer", Args: []string{"land", item}, Prefix: true}, `{"item":{"id":"S04"}}`),
		g("-C", P, "status", "--porcelain", "--", ".slicer"),
		// The checks marked later go to the todo file (S331, *proposed*).
		with(g("-C", P, "status", "--porcelain", "--", "human-checks-todo.md"), "?? human-checks-todo.md\n"),
		g("-C", P, "add", "--", "human-checks-todo.md"),
		clitest.Route{Tool: "git", Args: []string{"-C", P, "commit", "-m"}, Prefix: true},
		g("-C", P, "push"),
		g("-C", P, "worktree", "remove", W),
		g("-C", P, "branch", "-d", branch),
	)
	install := clitest.InstallParallel
	if o.serial {
		install = clitest.Install
	}
	fake := install(t, routes...)
	h := &harness{t: t, fake: fake, proj: proj, P: P, W: W,
		store:  &runrec.Store{Dir: filepath.Join(root, "state", "runs"), Now: (&fakeClock{t: time.Date(2026, 10, 19, 16, 0, 0, 0, time.UTC)}).Now},
		runner: &fakeRunner{}, checks: &fakeChecks{}, proc: &fakeProc{alive: map[int]bool{}}, sleep: &fakeSleep{}}
	clock := &fakeClock{t: time.Date(2026, 10, 19, 16, 12, 0, 0, time.UTC), step: o.clockStep}
	h.deps = Deps{
		Runner: h.runner, Slicer: slicercli.Client{Bin: fake.Bin("slicer")}, GitBin: fake.Bin("git"), GoBin: fake.Bin("go"),
		Store: h.store, Check: h.checks.Run, Proc: h.proc, Now: clock.Now, Sleep: h.sleep.Sleep,
		Backoff: []time.Duration{time.Millisecond, 2 * time.Millisecond, 4 * time.Millisecond},
		RandHex: func() string { return "a1b2" },
		Inbox:   feedbackinbox.New(filepath.Join(root, "state", "inbox")),
	}
	h.cfg = Config{Project: proj, Item: item, Lineup: map[string][]runrec.LineupEntry{
		RoleImplementer: {{Vendor: "claude", Model: "sonnet", Effort: "high"}},
		RoleReviewer:    {{Vendor: "claude", Model: "opus", Effort: "medium"}},
	}}
	return h
}

func TestHarnessWorktreeAddMakesTheWorktree(t *testing.T) {
	h := newHarness(t)
	if _, err := os.Stat(h.W); !os.IsNotExist(err) {
		t.Fatalf("worktree exists before the run: err=%v", err)
	}
	h.start()
	info, err := os.Stat(h.W)
	if err != nil || !info.IsDir() {
		t.Fatalf("worktree is not a directory after the run: info=%v err=%v", info, err)
	}
	if got := SliceCheckDir(context.Background(), h.deps.GitBin, h.P, h.W); got != h.W {
		t.Fatalf("SliceCheckDir = %q, want the worktree %q", got, h.W)
	}
}

// start creates the engine and runs it to its first rest.
func (h *harness) start() *Engine {
	h.t.Helper()
	e, err := New(context.Background(), h.deps, h.cfg)
	if err != nil {
		h.t.Fatalf("New: %v", err)
	}
	if err := e.Run(context.Background()); err != nil {
		h.t.Fatalf("Run: %v", err)
	}
	return e
}

// calls returns the arguments of every call made to tool whose arguments start
// with prefix.
func (h *harness) calls(tool string, prefix ...string) [][]string {
	var out [][]string
	for _, c := range h.fake.CallsTo(tool) {
		if len(c.Args) >= len(prefix) && strings.Join(c.Args[:len(prefix)], "\x00") == strings.Join(prefix, "\x00") {
			out = append(out, c.Args)
		}
	}
	return out
}

// stepCall is one `slicer relay-run step` call, parsed.
type stepCall struct {
	Role, Agent, Vendor, Model, Reasoning, Phase, Task, Parent, Step string
}

func (h *harness) steps() []stepCall {
	var out []stepCall
	for _, a := range h.calls("slicer", "relay-run", "step") {
		var s stepCall
		for i := 3; i < len(a)-1; i++ {
			v := a[i+1]
			switch a[i] {
			case "--role":
				s.Role = v
			case "--agent":
				s.Agent = v
			case "--vendor":
				s.Vendor = v
			case "--model":
				s.Model = v
			case "--reasoning":
				s.Reasoning = v
			case "--phase":
				s.Phase = v
			case "--task":
				s.Task = v
			case "--parent":
				s.Parent = v
			case "--step":
				s.Step = v
			}
		}
		out = append(out, s)
	}
	return out
}

func join(args []string) string { return strings.Join(args, " ") }

func (h *harness) readReport(rec runrec.Record, name string) string {
	h.t.Helper()
	b, err := os.ReadFile(filepath.Join(h.store.RunDir(rec.ID), name))
	if err != nil {
		h.t.Fatal(err)
	}
	return string(b)
}

func requireState(t *testing.T, e *Engine, want string) runrec.Record {
	t.Helper()
	rec := e.Snapshot()
	if rec.State != want {
		t.Fatalf("state %q (reason %q, pending %+v), want %q", rec.State, rec.Reason, rec.Pending, want)
	}
	return rec
}
