// SPDX-License-Identifier: GPL-3.0-or-later

// Package clitest fakes the slicer and adj CLIs for tests with the standard
// library's helper-process pattern. Install makes a directory holding
// symlinks named "slicer", "adj", "git" and "go" to a small fakecli binary,
// built once per test process without the race detector (falling back to the
// running test binary when it cannot be built). When a fake is started through
// one of them, Main (called first in TestMain, and by fakecli) replays the
// recorded file that matches the arguments, and logs the call. TestMain calls
// Run in place of m.Run, so the fakecli build is removed after the tests.
// Nothing here runs the real slicer or adj.
package clitest

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
)

const (
	envRoutes = "ORK_CLITEST_ROUTES"
	envLog    = "ORK_CLITEST_LOG"
)

// Route answers one call: the tool ("slicer", "adj" or "git") run with exactly
// Args, or with Args as its first arguments when Prefix is set. It prints
// File's bytes (or Stdout when File is empty) on stdout, Stderr on stderr, and
// exits with Exit. When Seq is set it answers instead: the n-th call the route
// matches (from 0) gets Seq[n], and every call past the end gets the last one.
// To fail one call of a repeated command, set Seq to a good reply for each
// earlier call, then the failing reply, then a good reply for the calls after
// it; {good, good, {Exit: 1}, good} fails only the third. A route that fails
// every call fails the earlier calls too: in the engine harness, a worktree
// slicer show route that always fails pauses the run in round 1 before any
// role starts.
// When MakeDir is set, Main creates that directory and its parents before
// it answers, like a real `git worktree add` leaving a directory behind. A
// failure to create it goes to fail.
// The first route that matches wins, so a specific route goes before a
// prefix route. An element of Args equal to AnyArg matches any argument.
//
// A git route answers only a call made with the fake's path (Fake.Bin). The
// engine takes that path from Deps.GitBin and the CLI from Tools.Git. A new
// git read must use that binary, never the literal name git, or no route
// can answer it.
type Route struct {
	Tool    string
	Args    []string
	Prefix  bool
	File    string
	Stdout  string
	Stderr  string
	Exit    int
	Seq     []Reply
	MakeDir string
}

// Reply is one answer of a Route's Seq.
type Reply struct {
	Stdout string
	Stderr string
	Exit   int
}

// Call is one logged invocation of a fake.
type Call struct {
	Tool  string
	Args  []string
	Stdin string
}

// Fake is an installed set of routes.
type Fake struct {
	Dir     string // holds the "slicer" and "adj" symlinks
	logPath string
}

// Bin returns the path of the fake binary for tool.
func (f *Fake) Bin(tool string) string { return filepath.Join(f.Dir, tool) }

// Calls returns every call made so far, in order.
func (f *Fake) Calls() []Call {
	data, err := os.ReadFile(f.logPath)
	if err != nil {
		return nil
	}
	var calls []Call
	for _, line := range strings.Split(strings.TrimSpace(string(data)), "\n") {
		if line == "" {
			continue
		}
		var c Call
		if err := json.Unmarshal([]byte(line), &c); err == nil {
			calls = append(calls, c)
		}
	}
	return calls
}

// CallsTo returns the calls made to tool.
func (f *Fake) CallsTo(tool string) []Call {
	var out []Call
	for _, c := range f.Calls() {
		if c.Tool == tool {
			out = append(out, c)
		}
	}
	return out
}

// Install creates the fakes for the test and points the environment at them.
// The test must not run in parallel, because it sets environment variables.
func Install(t *testing.T, routes ...Route) *Fake {
	t.Helper()
	fake := InstallParallel(t, routes...)
	t.Setenv(envRoutes, filepath.Join(fake.Dir, "routes.json"))
	t.Setenv(envLog, fake.logPath)
	// A fake started from a test binary built with -race (the fallback of
	// fakeBinary) would sleep one second at exit, which is 30 seconds for a
	// test that makes 30 calls.
	if os.Getenv("GORACE") == "" {
		t.Setenv("GORACE", "atexit_sleep_ms=0")
	}
	return fake
}

// InstallParallel creates the fakes for the test without setting an
// environment variable, so the test may run in parallel. A fake finds its
// routes beside itself, which works only when no Install is active and the
// test starts it by its absolute path (Fake.Bin), not through PATH. The test binary's own
// environment should hold GORACE=atexit_sleep_ms=0 (see Install).
func InstallParallel(t *testing.T, routes ...Route) *Fake {
	t.Helper()
	exe, err := fakeBinary()
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	for _, tool := range []string{"slicer", "adj", "git", "go"} {
		if err := os.Symlink(exe, filepath.Join(dir, tool)); err != nil {
			t.Fatal(err)
		}
	}
	data, err := json.Marshal(routes)
	if err != nil {
		t.Fatal(err)
	}
	routesPath := filepath.Join(dir, "routes.json")
	if err := os.WriteFile(routesPath, data, 0o644); err != nil {
		t.Fatal(err)
	}
	return &Fake{Dir: dir, logPath: filepath.Join(dir, "calls.log")}
}

// Main must be the first call in TestMain. When the process was started as a
// fake CLI it serves the call and exits; otherwise it returns.
func Main() {
	routesPath, logPath := os.Getenv(envRoutes), os.Getenv(envLog)
	tool := filepath.Base(os.Args[0])
	if routesPath == "" && filepath.IsAbs(os.Args[0]) {
		// No Install is active and the fake was started by its absolute path:
		// it serves the routes beside it, as InstallParallel set them (S1718).
		dir := filepath.Dir(os.Args[0])
		if _, err := os.Stat(filepath.Join(dir, "routes.json")); err == nil {
			routesPath, logPath = filepath.Join(dir, "routes.json"), filepath.Join(dir, "calls.log")
		}
	}
	if routesPath == "" || (tool != "slicer" && tool != "adj" && tool != "git" && tool != "go") {
		recordBuild()
		return
	}
	args := os.Args[1:]
	// Calls can overlap (an engine runs parts at the same time). One call at a
	// time logs itself and takes its Seq reply, so a reply is the call's place in
	// the log and no two calls get the same one.
	release = lock(filepath.Join(filepath.Dir(routesPath), "lock"))
	stdin, _ := io.ReadAll(os.Stdin)
	if logPath != "" {
		line, _ := json.Marshal(Call{Tool: tool, Args: args, Stdin: string(stdin)})
		if f, err := os.OpenFile(logPath, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644); err == nil {
			f.Write(append(line, '\n'))
			f.Close()
		}
	}
	data, err := os.ReadFile(routesPath)
	if err != nil {
		fail("cannot read routes: %v", err)
	}
	var routes []Route
	if err := json.Unmarshal(data, &routes); err != nil {
		fail("cannot parse routes: %v", err)
	}
	for i, r := range routes {
		if r.Tool != tool || !matches(r, args) {
			continue
		}
		if r.MakeDir != "" {
			if err := os.MkdirAll(r.MakeDir, 0o755); err != nil {
				fail("cannot create %s: %v", r.MakeDir, err)
			}
		}
		if len(r.Seq) > 0 {
			n := nextCount(filepath.Join(filepath.Dir(routesPath), fmt.Sprintf("seq-%d", i)))
			rep := r.Seq[min(n, len(r.Seq)-1)]
			exit(rep.Exit, rep.Stdout, rep.Stderr)
		}
		out := []byte(r.Stdout)
		if r.File != "" {
			if out, err = os.ReadFile(r.File); err != nil {
				fail("cannot read %s: %v", r.File, err)
			}
		}
		exit(r.Exit, string(out), r.Stderr)
	}
	fail("no route for %s %s", tool, strings.Join(args, " "))
}

// fakePkg is the package of the binary the fakes run.
const fakePkg = "github.com/squalor-xyz/ork/internal/clitest/fakecli"

// What Main records when the process is not a fake, before any test runs and
// can change PATH, HOME, TMPDIR or the working directory: the go command and
// the environment, directory and temp root to build fakecli with.
var (
	goBin    string
	buildEnv []string
	buildDir string
	tempRoot string
)

func recordBuild() {
	if p, err := exec.LookPath("go"); err == nil {
		goBin = p
	}
	buildEnv = os.Environ()
	buildDir, _ = os.Getwd()
	tempRoot = os.TempDir()
}

var (
	fakeOnce sync.Once
	fakePath string // the binary the fakes link to
	fakeErr  error
	fakeDir  string // the directory fakecli was built in, removed by Run
)

// fakeBinary returns the binary the fakes link to: fakecli, built once per
// process without the race detector. When it cannot be built, it returns the
// running test binary, as before fakecli, and says so once on stderr.
func fakeBinary() (string, error) {
	fakeOnce.Do(func() {
		path, err := buildFake()
		if err == nil {
			fakePath = path
			return
		}
		fmt.Fprintf(os.Stderr, "clitest: cannot build fakecli, the fakes run the test binary: %v\n", err)
		fakePath, fakeErr = os.Executable()
	})
	return fakePath, fakeErr
}

func buildFake() (string, error) {
	if goBin == "" {
		return "", fmt.Errorf("no go command on PATH")
	}
	dir, err := os.MkdirTemp(tempRoot, "ork-clitest")
	if err != nil {
		return "", err
	}
	out := filepath.Join(dir, "fakecli")
	// GOFLAGS= keeps a -race in GOFLAGS out of the build. -buildvcs=false: go
	// build would run git, which can be a fake by then.
	cmd := exec.Command(goBin, "build", "-buildvcs=false", "-o", out, fakePkg)
	cmd.Dir = buildDir
	cmd.Env = append(append([]string{}, buildEnv...), "GOFLAGS=")
	if msg, err := cmd.CombinedOutput(); err != nil {
		os.RemoveAll(dir)
		return "", fmt.Errorf("%v: %s", err, strings.TrimSpace(string(msg)))
	}
	fakeDir = dir
	return out, nil
}

// Run runs the tests and removes the fakecli build. Call it from TestMain in
// place of m.Run, after Main.
func Run(m *testing.M) int {
	code := m.Run()
	if fakeDir != "" {
		os.RemoveAll(fakeDir)
	}
	return code
}

// AnyArg in a Route's Args matches any one argument, such as a worktree path
// that a fixture does not know (S1452).
const AnyArg = "{any}"

func matches(r Route, args []string) bool {
	if r.Prefix {
		if len(args) < len(r.Args) {
			return false
		}
		args = args[:len(r.Args)]
	} else if len(args) != len(r.Args) {
		return false
	}
	for i, want := range r.Args {
		if want != AnyArg && want != args[i] {
			return false
		}
	}
	return true
}

// nextCount returns how many times it was called before, counting in a file.
// The caller holds the call lock (see lock).
func nextCount(path string) int {
	n := 0
	if b, err := os.ReadFile(path); err == nil {
		n, _ = strconv.Atoi(strings.TrimSpace(string(b)))
	}
	os.WriteFile(path, []byte(strconv.Itoa(n+1)), 0o644)
	return n
}

// release drops the call lock Main took.
var release = func() {}

// exit writes the answer, drops the call lock and ends the process.
func exit(code int, stdout, stderr string) {
	os.Stdout.WriteString(stdout)
	os.Stderr.WriteString(stderr)
	release()
	os.Exit(code)
}

func fail(format string, a ...any) {
	exit(97, "", fmt.Sprintf("clitest: "+format+"\n", a...))
}

func equal(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}
