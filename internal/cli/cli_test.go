// SPDX-License-Identifier: GPL-3.0-or-later

package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/squalor-xyz/ork/internal/adjcli"
	"github.com/squalor-xyz/ork/internal/clitest"
	"github.com/squalor-xyz/ork/internal/daemon"
	"github.com/squalor-xyz/ork/internal/engine"
	"github.com/squalor-xyz/ork/internal/ipc"
	"github.com/squalor-xyz/ork/internal/registry"
	"github.com/squalor-xyz/ork/internal/roles"
	"github.com/squalor-xyz/ork/internal/runrec"
	"github.com/squalor-xyz/ork/internal/slicercli"
	"github.com/squalor-xyz/ork/internal/source"
)

const matrixApplyReply = `{"slicer":{"dry_run":true,"changed":true,"steps":[{"op":"add","id":"r25","changed":true},{"op":"move","id":"r25","changed":false}],"extra":42},"warnings":["r25: agent \"Acme\" has no ork adapter: a plan skips this row"]}`

func TestRolesMatrixApplyReadsTheFileOrStdin(t *testing.T) {
	for _, set := range []string{`{"ops":[]}`, `{"replace":{"rows":[],"rules":[]}}`} {
		for _, stdin := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s/%t", set, stdin), func(t *testing.T) {
				a := &App{Input: strings.NewReader(set), Call: func(_ context.Context, method string, params, result any) error {
					b, err := json.Marshal(params)
					if err != nil {
						t.Fatal(err)
					}
					var p struct {
						Project string
						Set     json.RawMessage
					}
					if err := json.Unmarshal(b, &p); err != nil {
						t.Fatal(err)
					}
					if method != "matrix.apply" || p.Project != "p" || string(p.Set) != set {
						t.Fatalf("call %s %s", method, b)
					}
					return json.Unmarshal([]byte(matrixApplyReply), result)
				}}
				args := []string{"roles", "matrix", "apply", "p"}
				if stdin {
					args = append(args, "--stdin")
				} else {
					path := filepath.Join(t.TempDir(), "set.json")
					if err := os.WriteFile(path, []byte(set), 0600); err != nil {
						t.Fatal(err)
					}
					args = append(args, "--file", path)
				}
				if code, stdout, stderr := run(t, a, args...); code != 0 || !strings.Contains(stdout, "r25") {
					t.Fatalf("exit %d: %q %s", code, stdout, stderr)
				}
			})
		}
	}
}

func TestRolesMatrixApplyDryRunText(t *testing.T) {
	a := &App{Input: strings.NewReader(`{"ops":[]}`), Call: func(_ context.Context, method string, params, result any) error {
		b, _ := json.Marshal(params)
		var p struct {
			DryRun bool `json:"dry_run"`
		}
		json.Unmarshal(b, &p)
		if !p.DryRun {
			t.Fatalf("dry_run missing: %s", b)
		}
		return json.Unmarshal([]byte(matrixApplyReply), result)
	}}
	code, stdout, stderr := run(t, a, "roles", "matrix", "apply", "p", "--stdin", "--dry-run")
	want := "dry run: nothing written\nadd r25: changed\nmove r25: unchanged\nr25: agent \"Acme\" has no ork adapter: a plan skips this row\n"
	if code != 0 || stdout != want {
		t.Fatalf("exit %d: %q %s; want %q", code, stdout, stderr, want)
	}
}

func TestRolesMatrixApplyRealWriteHasNoDryRunLine(t *testing.T) {
	a := &App{Input: strings.NewReader(`{"ops":[]}`), Call: func(_ context.Context, _ string, _, result any) error {
		return json.Unmarshal([]byte(matrixApplyReply), result)
	}}
	code, stdout, stderr := run(t, a, "roles", "matrix", "apply", "p", "--stdin")
	want := "add r25: changed\nmove r25: unchanged\nr25: agent \"Acme\" has no ork adapter: a plan skips this row\n"
	if code != 0 || stdout != want {
		t.Fatalf("exit %d: %q %s; want %q", code, stdout, stderr, want)
	}
}

func TestRolesMatrixApplyEmptyResultSaysSo(t *testing.T) {
	for _, dry := range []bool{false, true} {
		t.Run(fmt.Sprintf("dry=%t", dry), func(t *testing.T) {
			a := &App{Input: strings.NewReader(`{"ops":[]}`), Call: func(_ context.Context, _ string, _, result any) error {
				return json.Unmarshal([]byte(`{"slicer":{"changed":false,"steps":[]},"warnings":[]}`), result)
			}}
			args := []string{"roles", "matrix", "apply", "p", "--stdin"}
			want := "no steps: matrix unchanged\n"
			if dry {
				args = append(args, "--dry-run")
				want = "dry run: nothing written\n" + want
			}
			code, stdout, stderr := run(t, a, args...)
			if code != 0 || stdout != want {
				t.Fatalf("exit %d: %q %s; want %q", code, stdout, stderr, want)
			}
		})
	}
}

func setupApp(t *testing.T, preview bool, response string) *App {
	t.Helper()
	return &App{Call: func(_ context.Context, method string, params, result any) error {
		if method != "project.setup" {
			t.Fatalf("method: %s", method)
		}
		b, err := json.Marshal(params)
		if err != nil {
			return err
		}
		var p map[string]any
		if err := json.Unmarshal(b, &p); err != nil {
			return err
		}
		if p["project"] != "p" || p["step"] != "adj-init" || (p["preview"] == true) != preview {
			t.Fatalf("params: %s", b)
		}
		return json.Unmarshal([]byte(response), result)
	}}
}

func TestProjectsSetupDryRunPrintsTheCommand(t *testing.T) {
	a := setupApp(t, true, `{"command":"adj init","done":false,"adj":false}`)
	code, out, errs := run(t, a, "projects", "setup", "p", "adj-init", "--dry-run")
	if code != 0 || out != "would run: adj init\n" || errs != "" {
		t.Fatalf("dry run: %d %q %q", code, out, errs)
	}
}

func TestProjectsSetupRunsAndReports(t *testing.T) {
	const response = `{"command":"adj init","done":true,"adj":true}`
	for _, asJSON := range []bool{false, true} {
		t.Run(fmt.Sprint(asJSON), func(t *testing.T) {
			a := setupApp(t, false, response)
			args := []string{"projects", "setup", "p", "adj-init"}
			if asJSON {
				args = append(args, "--json")
			}
			code, out, errs := run(t, a, args...)
			if code != 0 || errs != "" {
				t.Fatalf("run: %d %q %q", code, out, errs)
			}
			if asJSON {
				var got, want any
				if err := json.Unmarshal([]byte(out), &got); err != nil {
					t.Fatal(err)
				}
				_ = json.Unmarshal([]byte(response), &want)
				if !reflect.DeepEqual(got, want) {
					t.Fatalf("JSON: %s", out)
				}
			} else if out != "ran: adj init (adj on)\n" {
				t.Fatalf("text: %q", out)
			}
		})
	}
}

func TestRolesMatrixApplyJSONIsTheWireResult(t *testing.T) {
	a := &App{Input: strings.NewReader(`{"ops":[]}`), Call: func(_ context.Context, _ string, _, result any) error {
		return json.Unmarshal([]byte(matrixApplyReply), result)
	}}
	code, stdout, stderr := run(t, a, "roles", "matrix", "apply", "p", "--stdin", "--json")
	if code != 0 {
		t.Fatalf("exit %d: %s", code, stderr)
	}
	var got, want any
	mustJSON(t, stdout, &got)
	mustJSON(t, matrixApplyReply, &want)
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("wire JSON %s", stdout)
	}
}

func TestRolesMatrixApplyUsage(t *testing.T) {
	for _, args := range [][]string{
		{"p"}, {"p", "--stdin", "--file", "set.json"}, {"--stdin"}, {"p", "q", "--stdin"},
	} {
		a := &App{Call: func(context.Context, string, any, any) error { t.Fatal("usage called daemon"); return nil }}
		code, _, stderr := run(t, a, append([]string{"roles", "matrix", "apply"}, args...)...)
		if code != ExitUsage || !strings.Contains(stderr, "roles matrix apply needs PROJECT and exactly one of --file PATH or --stdin") {
			t.Fatalf("exit %d: %s", code, stderr)
		}
	}
}

func TestProjectsSetupUsage(t *testing.T) {
	for _, args := range [][]string{{"projects", "setup"}, {"projects", "setup", "p"}, {"projects", "setup", "p", "bad"}, {"projects", "setup", "p", "adj-init", "extra"}} {
		t.Run(strings.Join(args, " "), func(t *testing.T) {
			a := &App{Call: func(context.Context, string, any, any) error { t.Fatal("usage called daemon"); return nil }}
			code, _, errs := run(t, a, args...)
			if code != ExitUsage || !strings.Contains(errs, "STEP") {
				t.Fatalf("usage: %d %q", code, errs)
			}
		})
	}
	if !strings.Contains(usageText, "ork projects setup NAME STEP [--dry-run]") {
		t.Fatal("help lacks setup usage")
	}
}

// fakeVendorScript is the one script every fakeVendor link points at. It logs
// to $0.log and answers --version from $0.version, so each link keeps its own
// log and version beside it.
const fakeVendorScript = `#!/bin/sh
echo "$@" >> "$0.log"
if [ "$1" = "--version" ]; then cat "$0.version"; exit 0; fi
echo "unexpected call" >&2
exit 97
`

// fakeVendorShared is the path of fakeVendorScript, written once per test
// binary, because the first run of a newly written script is slow on some hosts.
var fakeVendorShared string

func TestMain(m *testing.M) {
	clitest.Main()
	dir, err := os.MkdirTemp("", "ork-fakes")
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	fakeVendorShared = filepath.Join(dir, "vendor")
	if err := os.WriteFile(fakeVendorShared, []byte(fakeVendorScript), 0o755); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	code := clitest.Run(m)
	os.RemoveAll(dir)
	os.Exit(code)
}

// shortDir returns a directory whose socket path fits macOS's 104 byte limit.
func shortDir(t *testing.T) string {
	t.Helper()
	dir, err := os.MkdirTemp("", "")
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

// stubSource answers Fetch from a map by project name.
type stubSource map[string]source.Snapshot

func (s stubSource) Fetch(ctx context.Context, p registry.Project, part source.Part) (any, error) {
	snap := s[p.Name]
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

// world is a temp state directory with a registry and an App whose Start
// launches an in-process daemon.
type world struct {
	dir         string
	paths       daemon.Paths
	regPath     string
	src         source.Fetcher
	waveRunning func() bool
	starts      atomic.Int32
	daemonDone  <-chan struct{}
	app         *App
}

func newWorld(t *testing.T, src source.Fetcher, projects ...registry.Project) *world {
	t.Helper()
	// The in-process daemon reports its PATH in status (S1641); an empty
	// PATH leaves daemon_path out, so the exact-output tests stay as they are.
	// TestStatusPrintsTheDaemonPath sets one.
	t.Setenv("PATH", "")
	dir := shortDir(t)
	w := &world{dir: dir, paths: daemon.PathsIn(filepath.Join(dir, "state")), regPath: filepath.Join(dir, "projects.json"), src: src}
	if projects == nil {
		projects = []registry.Project{}
	}
	if err := registry.Save(w.regPath, &registry.File{Version: registry.Version, Projects: projects}); err != nil {
		t.Fatal(err)
	}
	w.app = &App{Socket: w.paths.Socket, StartWait: 5 * time.Second, PollEvery: 5 * time.Millisecond, Start: w.startDaemon(t)}
	return w
}

// startDaemon returns a Start function that runs a daemon in this process.
func (w *world) startDaemon(t *testing.T) func(context.Context) error {
	return func(ctx context.Context) error {
		w.starts.Add(1)
		d := daemon.New(daemon.Config{Paths: w.paths, RegistryPath: w.regPath, Source: w.src, WaveRunning: w.waveRunning})
		dctx, cancel := context.WithCancel(context.Background())
		done := make(chan struct{})
		w.daemonDone = done
		go func() { d.Run(dctx); close(done) }()
		t.Cleanup(func() {
			cancel()
			select {
			case <-done:
			case <-time.After(5 * time.Second):
				t.Error("daemon did not stop")
			}
		})
		return nil
	}
}

// run runs the command line and returns its exit code and output.
func run(t *testing.T, a *App, args ...string) (code int, stdout, stderr string) {
	t.Helper()
	var out, errb bytes.Buffer
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	code = a.Run(ctx, args, &out, &errb)
	return code, out.String(), errb.String()
}

func mustJSON(t *testing.T, s string, v any) {
	t.Helper()
	if err := json.Unmarshal([]byte(s), v); err != nil {
		t.Fatalf("output is not JSON: %v\n%s", err, s)
	}
}

// noDaemon is an App that fails the test if it tries to start a daemon.
func noDaemon(t *testing.T) *App {
	return &App{
		Socket: filepath.Join(shortDir(t), "none.sock"),
		Start:  func(context.Context) error { t.Error("a daemon was started for a local command"); return nil },
	}
}

// ---- starting the daemon ----

func TestStartsTheDaemonOnceWhenNoneAnswers(t *testing.T) {
	w := newWorld(t, stubSource{}, registry.Project{Name: "a", Path: "/p/a"})
	code, stdout, stderr := run(t, w.app, "projects", "list")
	if code != 0 || !strings.Contains(stdout, "/p/a") {
		t.Fatalf("exit %d\nstdout: %s\nstderr: %s", code, stdout, stderr)
	}
	if w.starts.Load() != 1 {
		t.Fatalf("Start was called %d times, want 1", w.starts.Load())
	}
	// The daemon now answers, so a second command does not start another.
	if code, _, stderr := run(t, w.app, "projects", "list"); code != 0 {
		t.Fatalf("second run: exit %d: %s", code, stderr)
	}
	if w.starts.Load() != 1 {
		t.Fatalf("Start was called again: %d", w.starts.Load())
	}
}

func TestStartRetriesUntilTheDaemonAnswers(t *testing.T) {
	w := newWorld(t, stubSource{})
	var starts atomic.Int32
	w.app.Start = func(ctx context.Context) error {
		starts.Add(1)
		go func() { // the daemon needs a moment to come up
			time.Sleep(150 * time.Millisecond)
			w.startDaemon(t)(ctx)
		}()
		return nil
	}
	code, _, stderr := run(t, w.app, "projects", "list")
	if code != 0 || starts.Load() != 1 {
		t.Fatalf("exit %d, %d starts: %s", code, starts.Load(), stderr)
	}
}

func TestStartFailureIsPrintedAndExitsOne(t *testing.T) {
	w := newWorld(t, stubSource{})
	w.app.Start = func(context.Context) error { return fmt.Errorf("fork failed: no such binary") }
	code, stdout, stderr := run(t, w.app, "status")
	if code != 1 || stdout != "" || !strings.Contains(stderr, "fork failed: no such binary") {
		t.Fatalf("exit %d\nstdout: %q\nstderr: %q", code, stdout, stderr)
	}
	code, stdout, stderr = run(t, w.app, "status", "--json")
	var e struct {
		Error struct{ Code, Message string }
	}
	mustJSON(t, stdout, &e)
	if code != 1 || e.Error.Code == "" || !strings.Contains(e.Error.Message, "fork failed") || stderr != "" {
		t.Fatalf("--json: exit %d\nstdout: %s\nstderr: %q", code, stdout, stderr)
	}
}

func TestDaemonThatNeverAnswersAfterStartExitsOne(t *testing.T) {
	w := newWorld(t, stubSource{})
	w.app.Start = func(context.Context) error { return nil } // starts nothing
	w.app.StartWait = 100 * time.Millisecond
	began := time.Now()
	code, _, stderr := run(t, w.app, "status")
	if time.Since(began) > 3*time.Second {
		t.Fatalf("gave up after %v, want about 100ms", time.Since(began))
	}
	if code != 1 || !strings.Contains(stderr, "did not answer") || !strings.Contains(stderr, w.paths.Socket) {
		t.Fatalf("exit %d: %q", code, stderr)
	}
}

func TestNoStartFunctionExitsOne(t *testing.T) {
	w := newWorld(t, stubSource{})
	w.app.Start = nil
	code, _, stderr := run(t, w.app, "status")
	if code != 1 || !strings.Contains(stderr, w.paths.Socket) {
		t.Fatalf("exit %d: %q", code, stderr)
	}
}

func TestDaemonThatNeverAnswersNamesTheSocketOnce(t *testing.T) {
	w := newWorld(t, stubSource{})
	w.app.Start = func(context.Context) error { return nil } // starts nothing
	w.app.StartWait = 100 * time.Millisecond
	code, _, stderr := run(t, w.app, "status")
	if code != 1 || !strings.Contains(stderr, "did not answer at "+w.paths.Socket+" within") {
		t.Fatalf("exit %d: %q", code, stderr)
	}
	if n := strings.Count(stderr, w.paths.Socket); n != 1 {
		t.Fatalf("socket named %d times, want once: %q", n, stderr)
	}
	if strings.Contains(stderr, "dial unix") {
		t.Fatalf("stderr has the dial text: %q", stderr)
	}
	line := strings.TrimSpace(stderr)
	if !strings.HasSuffix(line, "connect: no such file or directory") && !strings.HasSuffix(line, "connect: connection refused") {
		t.Fatalf("stderr does not end with the cause: %q", stderr)
	}
}

func TestNoStartFunctionNamesTheSocketOnce(t *testing.T) {
	w := newWorld(t, stubSource{})
	w.app.Start = nil
	code, _, stderr := run(t, w.app, "status")
	if code != 1 || !strings.Contains(stderr, "no daemon answers at "+w.paths.Socket) {
		t.Fatalf("exit %d: %q", code, stderr)
	}
	if n := strings.Count(stderr, w.paths.Socket); n != 1 {
		t.Fatalf("socket named %d times, want once: %q", n, stderr)
	}
	if strings.Contains(stderr, "dial unix") {
		t.Fatalf("stderr has the dial text: %q", stderr)
	}
}

// ---- status ----

func TestStatusFromTheDaemonsSourceSnapshot(t *testing.T) {
	root := "/projects/ork"
	fixture := func(tool, name string) string { return filepath.Join("..", "..", "testdata", "cli", tool, name) }
	fake := clitest.Install(t,
		clitest.Route{Tool: "slicer", Args: []string{"list", "--json", "--lean", "--root", root}, File: fixture("slicer", "list.json")},
		clitest.Route{Tool: "slicer", Args: []string{"goals", "--json", "--root", root}, File: fixture("slicer", "goals.json")},
		clitest.Route{Tool: "slicer", Args: []string{"relay-run", "list", "--json", "--lean", "--active", "--root", root},
			Stdout: `{"runs":[{"id":"run-A","items":["S03"],"worktree":"s03","begun_at":"b","updated_at":"u","state":"active","counts":{"steps":5,"running":2}},{"id":"run-B","items":["S04","S05"],"state":"active","counts":{"steps":1,"running":1}}]}`},
		clitest.Route{Tool: "adj", Args: []string{"inbox", "--json", "--root", root}, File: fixture("adj", "inbox-nonempty.json")}, // 2 open records
		clitest.Route{Tool: "adj", Args: []string{"list", "--json", "--status", "decided", "--root", root}, File: fixture("adj", "list.json")},
	)
	src := source.NewDirect(slicercli.Client{Bin: fake.Bin("slicer")}, adjcli.Client{Bin: fake.Bin("adj")})
	src.Git = fake.Bin("git")
	w := newWorld(t, src,
		registry.Project{Name: "ork", Path: root, Adj: true},
		registry.Project{Name: "plain", Path: "/projects/plain"}, // no routes: its calls fail
	)

	code, stdout, stderr := run(t, w.app, "status", "--json")
	if code != 0 {
		t.Fatalf("exit %d: %s", code, stderr)
	}
	var st daemon.StatusResult
	mustJSON(t, stdout, &st)
	if len(st.Projects) != 2 || st.Projects[0].Name != "ork" || st.Projects[1].Name != "plain" {
		t.Fatalf("projects: %s", stdout)
	}
	ork := st.Projects[0]
	if ork.NeedsYou != 2 || len(ork.ActiveRelays) != 2 || len(ork.Errors) != 0 || len(ork.Open) != 2 || ork.Open[0].ID != 11 || ork.Open[1].Key != "vendor.codex-ratelimit" {
		t.Fatalf("ork: %+v", ork)
	}
	if r := ork.ActiveRelays[0]; r.ID != "run-A" || r.State != "active" || r.Steps != 5 || r.Running != 2 || len(r.Items) != 1 || r.Items[0] != "S03" {
		t.Fatalf("first relay: %+v", r)
	}
	if ork.ActiveRelays[1].ID != "run-B" || len(ork.ActiveRelays[1].Items) != 2 {
		t.Fatalf("second relay: %+v", ork.ActiveRelays[1])
	}
	if plain := st.Projects[1]; plain.NeedsYou != 0 || len(plain.Errors) == 0 {
		t.Fatalf("plain should report its failed calls: %+v", plain)
	}
	if calls := fake.CallsTo("adj"); len(calls) != 2 {
		t.Fatalf("adj called %d times, want 2 (only the adj project): %+v", len(calls), calls)
	}

	// Text output: one line per project, then its relays and errors.
	code, stdout, _ = run(t, w.app, "status", "--project", "ork")
	want := "ork: needs you 2, in progress 0, active relays 2\n" +
		"  #11 ui.slicer-tui  Does ork reimplement slicer's roadmap editor or reuse slicer tui?\n" +
		"  #51 vendor.codex-ratelimit  Does codex count as rate-limit-capable in v1?\n" +
		"  relay run-A S03 active (5 steps, 2 running)\n" +
		"  relay run-B S04,S05 active (1 steps, 1 running)\n"
	if code != 0 || stdout != want {
		t.Fatalf("text status, exit %d:\n%s\nwant:\n%s", code, stdout, want)
	}
}

func TestStatusErrorsAreListedInText(t *testing.T) {
	w := newWorld(t, stubSource{"a": {Items: source.Result[[]slicercli.Item]{Err: fmt.Errorf("slicer is gone")}}},
		registry.Project{Name: "a", Path: "/p/a"}, registry.Project{Name: "b", Path: "/p/b"})
	_, stdout, _ := run(t, w.app, "status")
	want := "a: needs you 0, in progress 0, active relays 0\n  error items: slicer is gone (internal)\n" +
		"b: needs you 0, in progress 0, active relays 0\n"
	if stdout != want {
		t.Fatalf("status:\n%s\nwant:\n%s", stdout, want)
	}
}

// S1641 (*proposed*): the daemon reports its own PATH, and status prints it.
func TestStatusPrintsTheDaemonPath(t *testing.T) {
	w := newWorld(t, stubSource{}, registry.Project{Name: "a", Path: "/p/a"})
	t.Setenv("PATH", "/s1641/bin:/s1641/other")
	code, stdout, _ := run(t, w.app, "status")
	want := "daemon PATH: /s1641/bin:/s1641/other\n" +
		"a: needs you 0, in progress 0, active relays 0\n"
	if code != 0 || stdout != want {
		t.Fatalf("status, exit %d:\n%s\nwant:\n%s", code, stdout, want)
	}
	_, stdout, _ = run(t, w.app, "status", "--json")
	var st daemon.StatusResult
	mustJSON(t, stdout, &st)
	if st.DaemonPath != "/s1641/bin:/s1641/other" {
		t.Fatalf("daemon_path %q in %s", st.DaemonPath, stdout)
	}
}

// S431 (*proposed*; adj 464): status prints the daemon's own rebuild under the
// project line: the drain's message, or a failed build's message and its output.
func TestStatusPrintsTheDaemonRebuild(t *testing.T) {
	a := statusRebuildFixture()
	var out, errout bytes.Buffer
	if code := a.Run(context.Background(), []string{"status"}, &out, &errout); code != 0 {
		t.Fatalf("exit %d: %s", code, &errout)
	}
	want := "a: needs you 0, in progress 0, active relays 0\n  rebuild pending: waiting for 2 roles\n" +
		"b: needs you 0, in progress 0, active relays 0\n  daemon not rebuilt: build failed (exit 1)\n    x.go:1: undefined: y\n    make: *** Error 1\n" +
		"c: needs you 0, in progress 0, active relays 0\n"
	if out.String() != want {
		t.Fatalf("status:\n%s\nwant:\n%s", out.String(), want)
	}
}

func statusRebuildFixture() App {
	return App{Call: func(_ context.Context, method string, _, result any) error {
		return json.Unmarshal([]byte(`{"build_id":"dev","projects":[
			{"name":"a","rebuild":{"state":"draining","waiting":2,"message":"rebuild pending: waiting for 2 roles"}},
			{"name":"b","rebuild":{"state":"failed","message":"daemon not rebuilt: build failed (exit 1)","output":["x.go:1: undefined: y","make: *** Error 1"]}},
			{"name":"c"}]}`), result)
	}}
}

func TestStatusUnknownProject(t *testing.T) {
	w := newWorld(t, stubSource{}, registry.Project{Name: "a", Path: "/p/a"})
	code, _, stderr := run(t, w.app, "status", "--project", "nope")
	if code != 1 || !strings.Contains(stderr, `"nope"`) {
		t.Fatalf("exit %d: %q", code, stderr)
	}
	code, stdout, _ := run(t, w.app, "status", "--project", "nope", "--json")
	var e struct {
		Error struct{ Code, Message string }
	}
	mustJSON(t, stdout, &e)
	if code != 1 || e.Error.Code != daemon.CodeNotFound {
		t.Fatalf("--json: exit %d: %s", code, stdout)
	}
}

func TestStatusWithNoProjects(t *testing.T) {
	w := newWorld(t, stubSource{})
	code, stdout, _ := run(t, w.app, "status")
	if code != 0 || stdout != daemon.NoProjectsGuide+"\n" {
		t.Fatalf("exit %d: %q", code, stdout)
	}
	_, stdout, _ = run(t, w.app, "status", "--json")
	if strings.TrimSpace(stdout) != "{\n  \"build_id\": \"dev\",\n  \"roles_running\": false,\n  \"slots\": {\n    \"cloud_used\": 0,\n    \"cloud_cap\": 2,\n    \"local_used\": 0,\n    \"local_cap\": 2\n  },\n  \"projects\": []\n}" {
		t.Fatalf("empty status JSON: %q", stdout)
	}
}

// ---- projects ----

func TestProjectsAddPrintsSetupLines(t *testing.T) {
	testProjectsAddSetupText(t, "pyproject.toml", true)
}

func TestProjectsAddGoProjectPrintsNoPresetLine(t *testing.T) {
	testProjectsAddSetupText(t, "go.mod", false)
}

func testProjectsAddSetupText(t *testing.T, marker string, python bool) {
	t.Helper()
	w := newWorld(t, stubSource{})
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, marker), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	fake := clitest.Install(t, clitest.Route{Tool: "slicer", Args: []string{"config", "check_command", "--json", "--root", dir}, Stdout: `{"value":""}`})
	w.app.Tools.Slicer = fake.Bin("slicer")
	code, out, errs := run(t, w.app, "projects", "add", dir, "--name", "demo")
	want := fmt.Sprintf("added demo %s\nsetup: %s\n", dir, engine.NoCheckMessage("demo"))
	if python {
		want += "setup: the implementer has the built-in Go allowlist, but demo has no go.mod (fix: ork projects set demo --preset python)\n"
	}
	if code != 0 || out != want {
		t.Errorf("add: exit %d, stdout %q, stderr %q; want %q", code, out, errs, want)
	}
	saved, err := registry.Load(w.regPath)
	wantProject := registry.Project{Name: "demo", Path: dir}
	if err != nil || len(saved.Projects) != 1 || !reflect.DeepEqual(saved.Projects[0], wantProject) {
		t.Errorf("add applied setup: registry %+v, error %v", saved, err)
	}
}

func TestProjectsAddJSONCarriesSetupWarnings(t *testing.T) {
	for _, tc := range []struct {
		name, marker, check string
		failed              bool
	}{
		{"python", "pyproject.toml", "", false},
		{"effective python", "pyproject.toml", " python3 -m unittest ", false},
		{"effective go", "go.mod", "go test ./...", false},
		{"failed read", "go.mod", "", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w := newWorld(t, stubSource{})
			dir := t.TempDir()
			if err := os.WriteFile(filepath.Join(dir, tc.marker), nil, 0o644); err != nil {
				t.Fatal(err)
			}
			route := clitest.Route{Tool: "slicer", Args: []string{"config", "check_command", "--json", "--root", dir}, Stdout: fmt.Sprintf(`{"value":%q}`, tc.check)}
			if tc.failed {
				route.Exit = 1
			}
			fake := clitest.Install(t, route)
			w.app.Tools.Slicer = fake.Bin("slicer")
			code, out, errs := run(t, w.app, "projects", "add", dir, "--name", "demo", "--json")
			var got struct {
				Project registry.Project
				Setup   []string
			}
			mustJSON(t, out, &got)
			p := registry.Project{Name: "demo", Path: dir}
			if code != 0 || !reflect.DeepEqual(got.Project, p) {
				t.Errorf("add: exit %d, project %+v, stderr %q", code, got.Project, errs)
			}
			p.CheckCommand = strings.TrimSpace(tc.check)
			want := engine.SetupWarnings(p, func(name string) bool { return name == tc.marker })
			if want == nil {
				want = []string{}
			}
			if !reflect.DeepEqual(got.Setup, want) {
				t.Errorf("setup = %#v; want %#v; output %s", got.Setup, want, out)
			}
		})
	}
}

func TestProjectsAddListRemove(t *testing.T) {
	w := newWorld(t, stubSource{}, registry.Project{Name: "keep", Path: "/p/keep"})
	withAdj := filepath.Join(w.dir, "with-adj")
	plain := filepath.Join(w.dir, "plain")
	for _, d := range []string{withAdj, plain} {
		os.MkdirAll(d, 0o755)
	}
	os.WriteFile(filepath.Join(withAdj, ".adjudicate.json"), []byte("{}"), 0o644)

	code, stdout, stderr := run(t, w.app, "projects", "add", withAdj)
	if code != 0 || stdout != fmt.Sprintf("added with-adj %s (adj)\nsetup: %s\nsetup: the implementer has the built-in Go allowlist, but with-adj has no go.mod (fix: ork projects set with-adj --preset go|python, or --allow implementer=PATTERN)\n", withAdj, engine.NoCheckMessage("with-adj")) {
		t.Fatalf("add: exit %d\nstdout: %q\nstderr: %q", code, stdout, stderr)
	}
	// --name may follow the path.
	code, stdout, stderr = run(t, w.app, "projects", "add", plain, "--name", "other", "--json")
	var added struct{ Project registry.Project }
	mustJSON(t, stdout, &added)
	if code != 0 || added.Project.Name != "other" || added.Project.Adj || added.Project.Path != plain {
		t.Fatalf("add --name: exit %d\n%s\n%s", code, stdout, stderr)
	}

	saved, err := registry.Load(w.regPath)
	if err != nil || saved.Version != 3 || len(saved.Projects) != 3 || saved.Projects[1].Name != "with-adj" || !saved.Projects[1].Adj || saved.Projects[2].Name != "other" {
		t.Fatalf("saved registry: %+v, %v", saved, err)
	}

	code, stdout, _ = run(t, w.app, "projects", "list")
	width := len(withAdj) + 2 // withAdj is the longest path; the third column follows it
	want := fmt.Sprintf("keep      %-*s-\nwith-adj  %s  adj\nother     %-*s-\n", width, "/p/keep", withAdj, width, plain)
	if code != 0 || stdout != want {
		t.Fatalf("list text, exit %d:\n%q\nwant:\n%q", code, stdout, want)
	}
	code, stdout, _ = run(t, w.app, "projects", "list", "--json")
	var list struct{ Projects []registry.Project }
	mustJSON(t, stdout, &list)
	if code != 0 || len(list.Projects) != 3 || list.Projects[2].Name != "other" {
		t.Fatalf("list --json: %s", stdout)
	}

	code, stdout, _ = run(t, w.app, "projects", "rm", "other")
	if code != 0 || stdout != "removed other\n" {
		t.Fatalf("rm: exit %d: %q", code, stdout)
	}
	code, stdout, _ = run(t, w.app, "projects", "rm", "with-adj", "--json")
	var rm struct{ Removed string }
	mustJSON(t, stdout, &rm)
	if code != 0 || rm.Removed != "with-adj" {
		t.Fatalf("rm --json: exit %d: %s", code, stdout)
	}
	after, _ := registry.Load(w.regPath)
	if len(after.Projects) != 1 || after.Projects[0].Name != "keep" {
		t.Fatalf("after rm: %+v", after.Projects)
	}
}

func TestProjectsRefusals(t *testing.T) {
	w := newWorld(t, stubSource{}, registry.Project{Name: "keep", Path: "/p/keep"})
	elsewhere := filepath.Join(w.dir, "elsewhere")
	os.MkdirAll(elsewhere, 0o755)

	// A duplicate name is a failure the daemon reports.
	code, _, stderr := run(t, w.app, "projects", "add", elsewhere, "--name", "keep")
	if code != 1 || !strings.Contains(stderr, `"keep"`) || !strings.Contains(stderr, "already registered") {
		t.Fatalf("duplicate: exit %d: %q", code, stderr)
	}
	code, stdout, _ := run(t, w.app, "projects", "add", elsewhere, "--name", "keep", "--json")
	var e struct {
		Error struct{ Code, Message string }
	}
	mustJSON(t, stdout, &e)
	if code != 1 || e.Error.Code != daemon.CodeDuplicateName {
		t.Fatalf("duplicate --json: exit %d: %s", code, stdout)
	}

	// A path that does not exist is a failure the daemon reports.
	missing := filepath.Join(w.dir, "missing")
	code, _, stderr = run(t, w.app, "projects", "add", missing)
	if code != 1 || !strings.Contains(stderr, missing) || !strings.Contains(stderr, "does not exist") {
		t.Fatalf("missing: exit %d: %q", code, stderr)
	}

	// A relative path is a usage error, caught before any daemon starts.
	starts := w.starts.Load()
	code, _, stderr = run(t, w.app, "projects", "add", "relative/dir")
	if code != 2 || !strings.Contains(stderr, "relative/dir") {
		t.Fatalf("relative: exit %d: %q", code, stderr)
	}
	if w.starts.Load() != starts {
		t.Fatal("a usage error started the daemon")
	}

	code, _, stderr = run(t, w.app, "projects", "rm", "nope")
	if code != 1 || !strings.Contains(stderr, `"nope"`) {
		t.Fatalf("rm unknown: exit %d: %q", code, stderr)
	}
	if saved, _ := registry.Load(w.regPath); len(saved.Projects) != 1 {
		t.Fatalf("a refusal changed the registry: %+v", saved.Projects)
	}

	// Start before seeding, so recovery cannot launch the unfinished run.
	if code, _, stderr := run(t, w.app, "projects", "list"); code != 0 {
		t.Fatalf("start daemon: exit %d: %s", code, stderr)
	}
	store := &runrec.Store{Dir: filepath.Join(w.paths.Dir, "runs")}
	if _, err := store.Create(runrec.Record{ID: "busy-run", Project: "keep", State: runrec.StatePaused}); err != nil {
		t.Fatal(err)
	}
	want := "project keep has unfinished runs: busy-run"
	code, _, stderr = run(t, w.app, "projects", "rm", "keep")
	if code != 1 || !strings.Contains(stderr, want) {
		t.Errorf("rm busy: exit %d: %q", code, stderr)
	}
	code, stdout, _ = run(t, w.app, "projects", "rm", "keep", "--json")
	mustJSON(t, stdout, &e)
	if code != 1 || e.Error.Code != "project_busy" || e.Error.Message != want {
		t.Errorf("rm busy --json: exit %d: %s", code, stdout)
	}
	if saved, err := registry.Load(w.regPath); err != nil || len(saved.Projects) != 1 || saved.Projects[0].Name != "keep" {
		t.Fatalf("busy refusal changed registry: %+v, %v", saved, err)
	}
}

// ---- roles ----

func TestRolesPrintAllFour(t *testing.T) {
	code, stdout, _ := run(t, noDaemon(t), "roles", "print")
	if code != 0 {
		t.Fatalf("exit %d", code)
	}
	var want strings.Builder
	for i, name := range roles.Names() {
		p, err := roles.Prompt(name)
		if err != nil {
			t.Fatal(err)
		}
		if i > 0 {
			want.WriteString("\n")
		}
		fmt.Fprintf(&want, "==== %s ====\n%s", name, p)
		if !strings.HasSuffix(p, "\n") {
			want.WriteString("\n")
		}
	}
	if stdout != want.String() {
		t.Fatalf("roles print differs from the embedded prompts:\n%s", stdout)
	}
	for _, name := range []string{"implementer", "reviewer", "gate", "architect", "ui", "spec-check"} {
		if !strings.Contains(stdout, "==== "+name+" ====\n") {
			t.Errorf("no section for %s", name)
		}
	}
}

func TestRolesPrintOne(t *testing.T) {
	code, stdout, _ := run(t, noDaemon(t), "roles", "print", "gate")
	gate, _ := roles.Prompt("gate")
	if code != 0 || stdout != gate {
		t.Fatalf("roles print gate: exit %d\n%s", code, stdout)
	}
	code, stdout, _ = run(t, noDaemon(t), "roles", "print", "gate", "--json")
	var out struct {
		Roles []struct{ Name, Prompt string }
	}
	mustJSON(t, stdout, &out)
	if code != 0 || len(out.Roles) != 1 || out.Roles[0].Name != "gate" || out.Roles[0].Prompt != gate {
		t.Fatalf("--json: exit %d\n%s", code, stdout)
	}
	_, stdout, _ = run(t, noDaemon(t), "roles", "print", "--json")
	mustJSON(t, stdout, &out)
	if len(out.Roles) != 9 || out.Roles[0].Name != "implementer" || out.Roles[5].Name != "spec-check" || out.Roles[6].Name != "lead" || out.Roles[7].Name != "part" || out.Roles[8].Name != "spec-draft" {
		t.Fatalf("--json for all: %s", stdout)
	}
}

func TestRolesPrintUnknownRoleIsUsage(t *testing.T) {
	code, stdout, stderr := run(t, noDaemon(t), "roles", "print", "janitor")
	if code != 2 || stdout != "" || !strings.Contains(stderr, `unknown role "janitor"`) {
		t.Fatalf("exit %d\nstdout: %q\nstderr: %q", code, stdout, stderr)
	}
	code, stdout, _ = run(t, noDaemon(t), "roles", "print", "janitor", "--json")
	var e struct {
		Error struct{ Code, Message string }
	}
	mustJSON(t, stdout, &e)
	if code != 2 || e.Error.Code != "usage" || !strings.Contains(e.Error.Message, "janitor") {
		t.Fatalf("--json: exit %d\n%s", code, stdout)
	}
}

// ---- usage ----

func TestUsageErrorsExitTwo(t *testing.T) {
	for _, args := range [][]string{
		{},
		{"frobnicate"},
		{"status", "extra"},
		{"status", "--nope"},
		{"status", "--project"},
		{"projects"},
		{"projects", "frobnicate"},
		{"projects", "add", "/a", "/b"},
		{"projects", "rm"},
		{"projects", "list", "extra"},
		{"roles"},
		{"roles", "print", "gate", "reviewer"},
		{"doctor", "extra"},
	} {
		code, stdout, stderr := run(t, noDaemon(t), args...)
		if code != 2 || stdout != "" || stderr == "" {
			t.Errorf("%q: exit %d\nstdout: %q\nstderr: %q", args, code, stdout, stderr)
		}
	}
}

func TestHelp(t *testing.T) {
	for _, flag := range []string{"-h", "--help", "help"} {
		code, stdout, _ := run(t, noDaemon(t), flag)
		if code != 0 || !strings.Contains(stdout, "ork status") || !strings.Contains(stdout, "ork doctor") {
			t.Errorf("%s: exit %d: %q", flag, code, stdout)
		}
	}
}

// ---- doctor ----

func TestDoctorMergeDriver(t *testing.T) {
	for _, tc := range []struct {
		name, input     string
		fix, configured bool
		json            bool
		fault           string
		otherWarning    bool
	}{
		{name: "report"},
		{name: "enter declines", input: "\n", fix: true},
		{name: "no declines", input: "n\n", fix: true},
		{name: "yes configures", input: "y\n", fix: true, configured: true},
		{name: "json yes", input: "y\n", fix: true, configured: true, json: true},
		{name: "setup fails", fault: "setup failed"},
		{name: "fix setup fails", fix: true, fault: "setup failed"},
		{name: "execution fails", input: "y\n", fix: true, fault: "execution failed"},
		{name: "yes keeps other warning", input: "y\n", fix: true, configured: true, otherWarning: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			t.Setenv("GIT_CONFIG_GLOBAL", filepath.Join(dir, "global"))
			t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
			cmd := exec.Command("git", "-C", dir, "init", "-q")
			if out, err := cmd.CombinedOutput(); err != nil {
				t.Fatalf("init: %s %v", out, err)
			}
			if err := os.MkdirAll(filepath.Join(dir, ".slicer"), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(dir, ".slicer", ".gitattributes"), []byte("index.json merge=slicer-index\nlog.jsonl merge=union\n"), 0o644); err != nil {
				t.Fatal(err)
			}
			t.Setenv("XDG_CONFIG_HOME", t.TempDir())
			path, err := registry.DefaultPath()
			if err != nil {
				t.Fatal(err)
			}
			project := setUpProject(t, registry.Project{Name: "demo", Path: dir})
			if tc.otherWarning {
				project.BranchPattern = "fixed"
			}
			if err := registry.Save(path, &registry.File{Version: registry.Version, Projects: []registry.Project{project}}); err != nil {
				t.Fatal(err)
			}
			contract, err := os.ReadFile(filepath.Join("..", "..", "testdata", "cli", "slicer", "relay-v12.json"))
			if err != nil {
				t.Fatal(err)
			}
			setup := clitest.Route{Tool: "slicer", Args: []string{"setup-git", "--root", dir}, Stdout: "git config merge.slicer-index.driver 'slicer merge-index %O %A %B'\n"}
			if tc.fault == "setup failed" {
				setup.Stdout = ""
				setup.Stderr = tc.fault
				setup.Exit = 1
			}
			if tc.fault == "execution failed" {
				setup.Stdout = "echo 'execution failed' >&2\nexit 1\n"
			}
			fake := clitest.Install(t,
				setup,
				clitest.Route{Tool: "slicer", Args: []string{"ai", "relay", "--json"}, Prefix: true, Stdout: string(contract)},
				clitest.Route{Tool: "slicer", Args: []string{"--version"}, Stdout: "slicer test\n"},
				clitest.Route{Tool: "adj", Args: []string{"--version"}, Stdout: "adj test\n"},
			)
			app := &App{Tools: Tools{Slicer: fake.Bin("slicer"), Adj: fake.Bin("adj"), Git: "git"}, Call: func(context.Context, string, any, any) error { return fmt.Errorf("offline") }}
			app.Input = strings.NewReader(tc.input)
			args := []string{"doctor"}
			if tc.fix {
				args = append(args, "--fix")
			}
			if tc.json {
				args = append(args, "--json")
			}
			code, out, errs := run(t, app, args...)
			if tc.fault != "" {
				if !strings.Contains(out+errs, ": exit 1: "+tc.fault) || (tc.fix && code != 1) {
					t.Errorf("failure not reported: exit %d: %s %s", code, out, errs)
				}
				return
			}
			if code != 0 || !strings.Contains(out, "git config merge.slicer-index.driver") {
				t.Fatalf("missing finding or setup commands: exit %d: %s %s", code, out, errs)
			}
			if tc.fix && !strings.Contains(out+errs, "project demo ("+dir+"): merge drivers missing: slicer-index\n") {
				t.Errorf("prompt header lacks missing names: %s %s", out, errs)
			}
			final := out
			if !tc.json {
				if i := strings.LastIndex(out, "project demo  "); i >= 0 {
					final = out[i:]
				}
			}
			if tc.configured {
				if strings.Contains(final, "merge drivers missing") || !strings.Contains(final, "merge drivers configured: slicer-index") {
					t.Errorf("stale or missing success finding: %s", final)
				}
				if !tc.json {
					status := "[ok]"
					if tc.otherWarning {
						status = "[WARN]"
					}
					if !strings.Contains(out, status+" project demo  ") {
						t.Errorf("wrong project status: %s", out)
					}
				}
			} else if !strings.Contains(final, "merge drivers missing: slicer-index (fix: run the lines slicer setup-git prints)") {
				t.Errorf("wrong missing drivers: %s", final)
			}
			if tc.otherWarning && !strings.Contains(final, "branch_pattern") {
				t.Errorf("lost unrelated warning: %s", final)
			}
			if tc.json && !json.Valid([]byte(out)) {
				t.Errorf("invalid JSON: %s", out)
			}
			if tc.fix && !strings.Contains(out+errs, "[y/N]") {
				t.Error("missing default-No prompt")
			}
			if !tc.fix && strings.Contains(out+errs, "[y/N]") {
				t.Error("prompted without --fix")
			}
			got, err := exec.Command("git", "-C", dir, "config", "--get", "merge.slicer-index.driver").Output()
			if tc.configured {
				if err != nil || strings.TrimSpace(string(got)) != "slicer merge-index %O %A %B" {
					t.Errorf("driver not configured: %q %v", got, err)
				}
				_, out, _ = run(t, app, "doctor")
				if strings.Contains(out, "merge drivers missing") {
					t.Errorf("configured driver finding: %s", out)
				}
			} else if err == nil {
				t.Errorf("driver configured without consent: %s", got)
			}
		})
	}
}

// fakeVendor links the shared fake vendor script as DIR/NAME and writes
// DIR/NAME.version, so the executable logs its arguments to DIR/NAME.log and
// answers --version. It returns its path and the log.
func fakeVendor(t *testing.T, dir, name, version string) (bin, log string) {
	t.Helper()
	bin = filepath.Join(dir, name)
	log = filepath.Join(dir, name+".log")
	if err := os.Symlink(fakeVendorShared, bin); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, name+".version"), []byte(version+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	return bin, log
}

func readLog(t *testing.T, path string) []string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("the fake was never called: %v", err)
	}
	return strings.Split(strings.TrimSpace(string(b)), "\n")
}

// Two fakeVendor calls share one script file but keep their own version and
// log, so no test depends on another test's files.
func TestFakeVendorLinksKeepTheirOwnLogs(t *testing.T) {
	dirA, dirB := t.TempDir(), t.TempDir()
	binA, logA := fakeVendor(t, dirA, "claude", "1.1.1 (A)")
	binB, logB := fakeVendor(t, dirB, "claude", "2.2.2 (B)")
	for _, c := range []struct{ bin, version string }{{binA, "1.1.1 (A)"}, {binB, "2.2.2 (B)"}} {
		out, err := exec.Command(c.bin, "--version").Output()
		if err != nil || strings.TrimSpace(string(out)) != c.version {
			t.Errorf("%s --version = %q, %v; want %q", c.bin, out, err, c.version)
		}
	}
	if err := exec.Command(binA, "other", "call").Run(); err == nil {
		t.Error("an unexpected call must exit non-zero")
	} else if ee, ok := err.(*exec.ExitError); !ok || ee.ExitCode() != 97 {
		t.Errorf("unexpected call: %v; want exit 97", err)
	}
	if got := readLog(t, logA); !reflect.DeepEqual(got, []string{"--version", "other call"}) {
		t.Errorf("log A = %q", got)
	}
	if got := readLog(t, logB); !reflect.DeepEqual(got, []string{"--version"}) {
		t.Errorf("log B = %q", got)
	}
	a, errA := filepath.EvalSymlinks(binA)
	b, errB := filepath.EvalSymlinks(binB)
	if errA != nil || errB != nil || a != b {
		t.Errorf("the two fakes are not one shared script: %q (%v) and %q (%v)", a, errA, b, errB)
	}
}

type doctorOut struct {
	OK    bool `json:"ok"`
	Tools []struct {
		Name     string `json:"name"`
		Required bool   `json:"required"`
		Present  bool   `json:"present"`
		Path     string `json:"path"`
		Version  string `json:"version"`
		OK       bool   `json:"ok"`
		Error    string `json:"error"`
	} `json:"tools"`
	Contract struct {
		Accepted []int  `json:"accepted"`
		Found    string `json:"found"`
		OK       bool   `json:"ok"`
		Error    string `json:"error"`
	} `json:"contract"`
	Projects []struct {
		Name     string   `json:"name"`
		Path     string   `json:"path"`
		Findings []string `json:"findings"`
	} `json:"projects"`
	Binary string `json:"binary"`
}

func TestLocalDoctorListsOptionalLaunchers(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	fake := clitest.Install(t, clitest.Route{Tool: "slicer", Args: []string{"ai", "relay", "--json"}, Prefix: true, File: filepath.Join("..", "..", "testdata", "cli", "slicer", "relay-v12.json")})
	app := &App{Call: func(context.Context, string, any, any) error { return fmt.Errorf("no daemon") }, Tools: Tools{Slicer: fake.Bin("slicer"), Adj: fake.Bin("adj"), Git: fake.Bin("git")}}
	dir := t.TempDir()
	for _, vendor := range []string{"claude-local", "codex-local", "grok-local"} {
		if err := os.WriteFile(filepath.Join(dir, vendor), []byte("#!/bin/sh\nprintf 'local-launcher-test\\n'\n"), 0700); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("PATH", dir)
	_, out, _ := run(t, app, "doctor", "--json")
	var rep struct{ Tools []toolCheck }
	if err := json.Unmarshal([]byte(out), &rep); err != nil {
		t.Fatal(err)
	}
	for _, vendor := range []string{"claude-local", "codex-local", "grok-local"} {
		found := false
		for _, tool := range rep.Tools {
			if tool.Name == vendor && tool.Present && tool.OK && !tool.Required && tool.Version == "local-launcher-test" {
				found = true
			}
		}
		if !found {
			t.Errorf("doctor missing optional launcher %s: %+v", vendor, rep.Tools)
		}
	}
}

func doctorApp(t *testing.T, relayFirstLine string) (app *App, fake *clitest.Fake, logs map[string]string) {
	t.Helper()
	return doctorAppWith(t, relayFirstLine)
}

// doctorAppWith is doctorApp with extra fake routes (for example git), which
// go after the slicer and adj routes.
func doctorAppWith(t *testing.T, relayFirstLine string, extra ...clitest.Route) (app *App, fake *clitest.Fake, logs map[string]string) {
	t.Helper()
	return doctorAppLead(t, nil, relayFirstLine, extra...)
}

// doctorAppLead is doctorAppWith with routes that go first, so a route for one
// project root beats the generic `ai relay --json` route.
func doctorAppLead(t *testing.T, lead []clitest.Route, relayFirstLine string, extra ...clitest.Route) (app *App, fake *clitest.Fake, logs map[string]string) {
	t.Helper()
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	// The recorded v13 contract, with the contract string of the line given.
	file, recordedAs := "relay-v13.json", `"contract": "relay v13"`
	raw, err := os.ReadFile(filepath.Join("..", "..", "testdata", "cli", "slicer", file))
	if err != nil {
		t.Fatal(err)
	}
	contractJSON := strings.Replace(string(raw), recordedAs, `"contract": "`+strings.TrimPrefix(relayFirstLine, "Contract: ")+`"`, 1)
	routes := append(append([]clitest.Route{}, lead...),
		clitest.Route{Tool: "slicer", Args: []string{"ai", "relay", "--json"}, Prefix: true, Stdout: contractJSON},
		clitest.Route{Tool: "slicer", Args: []string{"--version"}, Stdout: "slicer 1.15.0\n"},
		clitest.Route{Tool: "adj", Args: []string{"--version"}, Stdout: "v0.1.0\n"},
	)
	fake = clitest.Install(t, append(routes, extra...)...)
	dir := t.TempDir()
	logs = map[string]string{}
	var bins = map[string]string{}
	for name, ver := range map[string]string{"claude": "2.1.303 (Claude Code)", "codex": "codex-cli 0.163.0", "grok": "grok 1.0.62 (fake)"} {
		bins[name], logs[name] = fakeVendor(t, dir, name, ver)
	}
	app = noDaemon(t)
	app.Tools = Tools{Slicer: fake.Bin("slicer"), Adj: fake.Bin("adj"), Git: fake.Bin("git"), Claude: bins["claude"], Codex: bins["codex"], Grok: bins["grok"]}
	return app, fake, logs
}

// doctorProjects writes only a temporary registry and uses fake tool binaries.
func doctorProjects(t *testing.T, projects ...registry.Project) (*App, string) {
	t.Helper()
	app, _, _ := doctorApp(t, "Contract: relay v12")
	path, err := registry.DefaultPath()
	if err != nil {
		t.Fatal(err)
	}
	if projects != nil {
		if err := registry.Save(path, &registry.File{Version: registry.Version, Projects: projects}); err != nil {
			t.Fatal(err)
		}
	}
	return app, path
}

// setUpProject gives a doctor fixture what ork wants of a project, a go.mod and
// a check command, so doctor reports no setup finding (S265).
func setUpProject(t *testing.T, p registry.Project) registry.Project {
	t.Helper()
	if p.CheckCommand == "" {
		p.CheckCommand = "go version"
	}
	if info, err := os.Stat(p.Path); err == nil && info.IsDir() {
		if err := os.WriteFile(filepath.Join(p.Path, "go.mod"), nil, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return p
}

func projectReport(t *testing.T, app *App) doctorOut {
	t.Helper()
	code, out, stderr := run(t, app, "doctor", "--json")
	var d doctorOut
	mustJSON(t, out, &d)
	if code != 0 || !d.OK {
		t.Fatalf("exit %d: %s %s", code, out, stderr)
	}
	if len(d.Projects) != 1 {
		t.Fatalf("want one project: %s", out)
	}
	return d
}

func TestDoctorChecksEachProjectCheckCommand(t *testing.T) {
	for _, tc := range []struct{ name, command, finding string }{
		{"path", "check-tool --never-run", ""},
		{"assignments", "MODE=test OTHER='two words' check-tool", ""},
		{"missing", "MODE=test missing-check-tool test", `check_command: "missing-check-tool" not found on PATH`},
		{"dot-relative", "./local-check-tool", ""},
		{"relative", "bin/check-tool", ""},
		{"quoted", "'./check tool'", ""},
		{"double-quoted", `"./check tool"`, ""},
		{"escaped", `./check\ tool`, ""},
		{"operator", "check-tool&& missing-second-command", `check_command: "missing-second-command" not found on PATH`},
		{"named-file", "check-tool App.slnx", `check_command: "App.slnx" does not exist in project directory`},
		{"absolute", "ABSOLUTE", ""},
		{"missing-relative", "./missing-check-tool", `check_command: "./missing-check-tool" not found in project directory`},
		{"not-executable", "./plain-file", `check_command: "./plain-file" not executable`},
		{"directory", "./bin", `check_command: "./bin" not executable`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			pathDir := t.TempDir()
			if err := os.Mkdir(filepath.Join(dir, "bin"), 0o755); err != nil {
				t.Fatal(err)
			}
			// Executing this file would leave a marker. Doctor must only parse and resolve.
			marker := filepath.Join(dir, "executed")
			for _, name := range []string{"local-check-tool", "bin/check-tool", "check tool"} {
				if err := os.WriteFile(filepath.Join(dir, name), []byte("#!/bin/sh\ntouch '"+marker+"'\n"), 0o755); err != nil {
					t.Fatal(err)
				}
			}
			if err := os.WriteFile(filepath.Join(dir, "plain-file"), nil, 0o644); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(pathDir, "check-tool"), []byte("#!/bin/sh\ntouch '"+marker+"'\n"), 0o755); err != nil {
				t.Fatal(err)
			}
			command := tc.command
			if tc.name == "path" {
				command += " $(touch '" + marker + "') > '" + marker + "'"
			}
			if command == "ABSOLUTE" {
				command = filepath.Join(dir, "local-check-tool")
			}
			app, _ := doctorProjects(t, setUpProject(t, registry.Project{Name: "demo", Path: dir, CheckCommand: command}))
			t.Setenv("PATH", pathDir+string(os.PathListSeparator)+os.Getenv("PATH"))
			d := projectReport(t, app)
			findings := strings.Join(d.Projects[0].Findings, "\n")
			if tc.finding == "" && findings != "" || tc.finding != "" && findings != tc.finding {
				t.Fatalf("findings %q, want %q", findings, tc.finding)
			}
			if _, err := os.Stat(marker); !os.IsNotExist(err) {
				t.Fatalf("check command was executed: %v", err)
			}
		})
	}
}

// S246: doctor checks the command a run would use, slicer's check_command when
// it is set, and names its source. The tools below exist nowhere on PATH, so the
// finding says which command doctor looked at.
func TestDoctorChecksTheEffectiveCheckCommand(t *testing.T) {
	for _, tc := range []struct {
		name, slicer, finding string
	}{
		{"slicer", "zz-slicer-tool test", `check_command (slicer): "zz-slicer-tool" not found on PATH`},
		{"registry", "", `check_command: "zz-registry-tool" not found on PATH`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			P := t.TempDir()
			p := setUpProject(t, registry.Project{Name: "p", Path: P, CheckCommand: "zz-registry-tool test"})
			app, fake, _ := pinWorld(t, []clitest.Route{
				{Tool: "slicer", Args: []string{"config", "check_command", "--json", "--root", P}, Stdout: fmt.Sprintf(`{"key":"check_command","value":%q}`, tc.slicer)},
			}, p)
			d := projectReport(t, app)
			if got := strings.Join(d.Projects[0].Findings, "\n"); got != tc.finding {
				t.Fatalf("findings %q, want %q", got, tc.finding)
			}
			asked := 0
			for _, args := range slicerArgs(fake) {
				if len(args) == 5 && args[0] == "config" && args[1] == "check_command" && args[4] == P {
					asked++
				}
			}
			if asked != 1 {
				t.Fatalf("slicer asked for check_command %d times with --root %s: %v", asked, P, slicerArgs(fake))
			}
		})
	}
}

// The findings of the shared static check (S295, *proposed*), read from
// checkProject without a daemon: a later command's first word, and a named file
// in the project directory.
func TestDoctorFindsWhatTheStaticCheckFinds(t *testing.T) {
	for _, tc := range []struct{ command, finding string }{
		{"go vet ./... && missing-second-command", `check_command: "missing-second-command" not found on PATH`},
		{"go build App.slnx", `check_command: "App.slnx" does not exist in project directory`},
		{"./missing-check-tool", `check_command: "./missing-check-tool" not found in project directory`},
		{"go build ./...", ""},
	} {
		t.Run(tc.command, func(t *testing.T) {
			d := checkProject(context.Background(), setUpProject(t, registry.Project{Name: "demo", Path: t.TempDir(), CheckCommand: tc.command}), "registry")
			if got := strings.Join(d.Findings, "\n"); !strings.Contains(got, tc.finding) || tc.finding == "" && got != "" {
				t.Fatalf("findings %q, want %q", got, tc.finding)
			}
		})
	}
}

func TestDoctorCheckCommandSyntaxError(t *testing.T) {
	d := checkProject(context.Background(), registry.Project{Name: "demo", Path: t.TempDir(), CheckCommand: "go test ("}, "registry")
	if got := strings.Join(d.Findings, " "); !strings.Contains(strings.ToLower(got), "syntax") {
		t.Fatalf("want syntax finding: %q", got)
	}
}

func TestDoctorReportsProjectWithMissingPath(t *testing.T) {
	for _, file := range []bool{false, true} {
		t.Run(fmt.Sprint(file), func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "project")
			if file {
				if err := os.WriteFile(path, nil, 0o644); err != nil {
					t.Fatal(err)
				}
			}
			app, _ := doctorProjects(t, registry.Project{Name: "demo", Path: path})
			d := projectReport(t, app)
			want := "path: does not exist"
			if file {
				want = "path: not a directory"
			}
			if got := strings.Join(d.Projects[0].Findings, " "); got != want {
				t.Fatalf("want path finding: %q", got)
			}
		})
	}
}

func TestDoctorPatternWithoutIdIsReported(t *testing.T) {
	for _, tc := range []struct{ worktree, branch, finding string }{
		{"", "", ""}, {".worktrees/{id}", "slice/{id}", ""},
		{".worktrees/fixed", "", "worktree_pattern"}, {"", "fixed", "branch_pattern"},
		{"{id_lower}", "", ""}, {"", "{id_lower}", ""},
		{"Fixed/{id}/{id_lower}", "feat/{id_lower}/{id}", ""},
	} {
		t.Run(tc.worktree+"/"+tc.branch, func(t *testing.T) {
			app, _ := doctorProjects(t, setUpProject(t, registry.Project{Name: "demo", Path: t.TempDir(), WorktreePattern: tc.worktree, BranchPattern: tc.branch}))
			d := projectReport(t, app)
			got := strings.Join(d.Projects[0].Findings, " ")
			if tc.finding == "" && got != "" || tc.finding != "" && (!strings.Contains(got, tc.finding) || !strings.Contains(got, "has no {id} or {id_lower}") || !strings.Contains(got, fmt.Sprintf("%q", tc.worktree+tc.branch))) {
				t.Fatalf("findings %q, want %q", got, tc.finding)
			}
			if hint := "(fix: `ork projects set demo --" + strings.ReplaceAll(tc.finding, "_", "-") + " PATTERN`)"; tc.finding != "" && !strings.Contains(got, hint) {
				t.Fatalf("findings %q lack the hint %q", got, hint)
			}
		})
	}
}

func TestDoctorPatternHintQuotesAnAwkwardName(t *testing.T) {
	app, _ := doctorProjects(t, registry.Project{Name: "my proj", Path: t.TempDir(), BranchPattern: "fixed"})
	d := projectReport(t, app)
	got := strings.Join(d.Projects[0].Findings, " ")
	if !strings.Contains(got, "(fix: `ork projects set 'my proj' --branch-pattern PATTERN`)") {
		t.Fatalf("findings %q", got)
	}
}

func TestDoctorProjectWithoutCheckCommandHasAFinding(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "go.mod"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	app, _ := doctorProjects(t, registry.Project{Name: "demo", Path: dir})
	d := projectReport(t, app)
	want := []string{"no check command: ork refuses to start a run (fix: slicer config check_command CMD, ork projects set demo --check CMD, or start with --allow-no-check)"}
	if !reflect.DeepEqual(d.Projects[0].Findings, want) {
		t.Fatalf("findings: %q, want %q", d.Projects[0].Findings, want)
	}
	// The finding keeps the exit code at zero.
	code, out, _ := run(t, app, "doctor")
	if code != 0 || !strings.Contains(out, "[WARN] project demo  "+dir+"\n  "+want[0]+"\n") {
		t.Fatalf("text: exit %d: %s", code, out)
	}
}

func TestDoctorWarnsOfAnAllowlistWithoutEdit(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "pyproject.toml"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	app, _ := doctorProjects(t, registry.Project{Name: "demo", Path: dir, CheckCommand: "true",
		Permissions: map[string]registry.Permission{"implementer": {Allow: []string{"Bash(true*)"}}}})
	d := projectReport(t, app)
	want := []string{"the implementer allowlist has no Read, Edit or Write; it replaces the built-in list as a whole (fix: ork projects set demo --preset python)"}
	if !reflect.DeepEqual(d.Projects[0].Findings, want) {
		t.Fatalf("findings: %q, want %q", d.Projects[0].Findings, want)
	}
	code, out, _ := run(t, app, "doctor")
	if code != 0 || !strings.Contains(out, "[WARN] project demo  "+dir+"\n  "+want[0]+"\n") {
		t.Fatalf("text: exit %d: %s", code, out)
	}
}

func TestDoctorProjectFindingsKeepExitZero(t *testing.T) {
	path := filepath.Join(t.TempDir(), "missing")
	app, _ := doctorProjects(t, registry.Project{Name: "demo", Path: path, BranchPattern: "fixed"})
	d := projectReport(t, app)
	if len(d.Projects[0].Findings) != 2 {
		t.Fatalf("findings: %+v", d.Projects[0])
	}
	code, out, _ := run(t, app, "doctor")
	if code != 0 || !strings.Contains(out, "[WARN] project demo  "+path+"\n  ") || !strings.Contains(out, "\n  branch_pattern") {
		t.Fatalf("text: exit %d: %s", code, out)
	}
}

func TestDoctorJSONListsEachProject(t *testing.T) {
	projects := []registry.Project{setUpProject(t, registry.Project{Name: "one", Path: t.TempDir()}), setUpProject(t, registry.Project{Name: "two", Path: t.TempDir(), BranchPattern: "fixed"})}
	app, path := doctorProjects(t, projects...)
	// Compact, deliberately reordered JSON detects a doctor-side Save.
	before := []byte(fmt.Sprintf(`{"projects":[{"path":%q,"name":"one","adj":false,"check_command":"go version"},{"path":%q,"name":"two","adj":false,"branch_pattern":"fixed","check_command":"go version"}],"version":2}`, projects[0].Path, projects[1].Path))
	if err := os.WriteFile(path, before, 0o644); err != nil {
		t.Fatal(err)
	}
	code, out, _ := run(t, app, "doctor", "--json")
	var d doctorOut
	mustJSON(t, out, &d)
	if !strings.HasPrefix(out, "{\n  \"ok\":") || strings.LastIndex(out, `"projects":`) < strings.Index(out, `"binary":`) {
		t.Fatalf("field order: %s", out)
	}
	if strings.Contains(out, `"registry_error"`) {
		t.Fatalf("unexpected registry_error: %s", out)
	}
	if code != 0 || len(d.Projects) != 2 {
		t.Fatalf("exit %d: %s", code, out)
	}
	for i, p := range projects {
		if d.Projects[i].Name != p.Name || d.Projects[i].Path != p.Path || d.Projects[i].Findings == nil {
			t.Fatalf("project %d: %+v", i, d.Projects[i])
		}
	}
	after, _ := os.ReadFile(path)
	if !bytes.Equal(before, after) {
		t.Fatal("doctor rewrote registry")
	}
	code, out, _ = run(t, app, "doctor")
	if code != 0 || !strings.Contains(out, "[ok] project one  "+projects[0].Path+"\n") {
		t.Fatalf("healthy project text: %s", out)
	}
}

func TestDoctorWithoutRegistry(t *testing.T) {
	app, path := doctorProjects(t)
	code, out, _ := run(t, app, "doctor", "--json")
	var d doctorOut
	mustJSON(t, out, &d)
	if code != 0 || !d.OK || d.Projects == nil || len(d.Projects) != 0 {
		t.Fatalf("exit %d: %s", code, out)
	}
	if _, err := os.Stat(filepath.Dir(path)); !os.IsNotExist(err) {
		t.Fatalf("registry directory created: %v", err)
	}
}

func TestDoctorRegistryReadFailureIsAdvisory(t *testing.T) {
	app, path := doctorProjects(t, registry.Project{Name: "demo", Path: t.TempDir()})
	if err := os.WriteFile(path, []byte("{"), 0o644); err != nil {
		t.Fatal(err)
	}
	code, out, _ := run(t, app, "doctor")
	if code != 0 || !strings.Contains(out, "[WARN] registry  ") || strings.Index(out, "[WARN] registry") < strings.Index(out, "[ok] contract") {
		t.Fatalf("exit %d: %s", code, out)
	}
	code, out, _ = run(t, app, "doctor", "--json")
	var d struct {
		OK            bool   `json:"ok"`
		Warning       string `json:"warning"`
		RegistryError string `json:"registry_error"`
		FileAnswers   bool   `json:"file_answers"`
	}
	mustJSON(t, out, &d)
	if code != 0 || !d.OK || d.Warning != "" || !strings.Contains(d.RegistryError, "unexpected end of JSON input") {
		t.Fatalf("exit %d: %s", code, out)
	}
	// An unreadable registry says nothing about filing: it is not reported as on.
	if d.FileAnswers {
		t.Fatalf("file_answers is true with a registry error: %s", out)
	}
}

func TestDoctorFindingsAreSingleLine(t *testing.T) {
	for _, command := range []string{`go test "`, ""} {
		t.Run(command, func(t *testing.T) {
			path := t.TempDir()
			if command == "" {
				file := filepath.Join(path, "file\nline")
				if err := os.WriteFile(file, nil, 0o644); err != nil {
					t.Fatal(err)
				}
				path = filepath.Join(file, "child")
			}
			app, _ := doctorProjects(t, setUpProject(t, registry.Project{Name: "demo", Path: path, CheckCommand: command}))
			d := projectReport(t, app)
			if len(d.Projects[0].Findings) != 1 {
				t.Fatalf("findings: %+v", d.Projects[0].Findings)
			}
			for _, finding := range d.Projects[0].Findings {
				if strings.ContainsAny(finding, "\r\n") {
					t.Fatalf("multiline finding: %q", finding)
				}
			}
			_, out, _ := run(t, app, "doctor")
			_, findings, ok := strings.Cut(out, "[WARN] project demo  "+path+"\n")
			if !ok {
				t.Fatalf("project line missing: %s", out)
			}
			for _, line := range strings.Split(strings.TrimSuffix(findings, "\n"), "\n") {
				if !strings.HasPrefix(line, "  ") {
					t.Fatalf("unindented finding: %q", line)
				}
			}
		})
	}
}

func TestDoctorSyntaxFindingOmitsShellCall(t *testing.T) {
	app, _ := doctorProjects(t, setUpProject(t, registry.Project{Name: "demo", Path: t.TempDir(), CheckCommand: "go test ("}))
	dir := t.TempDir()
	script := `#!/bin/sh
printf '%s\n' "sh: -c: line 1: syntax error near unexpected token '('" "sh: -c: line 1: go test (" >&2
exit 2
`
	if err := os.WriteFile(filepath.Join(dir, "sh"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	d := projectReport(t, app)
	want := "check_command: syntax error near unexpected token '('"
	if got := strings.Join(d.Projects[0].Findings, " "); got != want {
		t.Fatalf("finding %q, want %q", got, want)
	}
}

// The parser's own test of shell words moved to the engine with the parser
// (TestVerifyCheckSkipsShellWords, S295).

func TestDoctorShellCommandsHaveNoLookupFinding(t *testing.T) {
	for _, command := range []string{"if :; then :; fi", "{ :; }", ". ./missing-script", "cd /missing-dir", "command missing-check-tool", `"$TOOL"`, "`printf tool`", "~/bin/check"} {
		t.Run(command, func(t *testing.T) {
			app, _ := doctorProjects(t, setUpProject(t, registry.Project{Name: "demo", Path: t.TempDir(), CheckCommand: command}))
			d := projectReport(t, app)
			if len(d.Projects[0].Findings) != 0 {
				t.Fatalf("findings: %+v", d.Projects[0].Findings)
			}
		})
	}
}

func TestDoctorReportsEachToolAndTheAcceptedContracts(t *testing.T) {
	app, fake, logs := doctorApp(t, fmt.Sprintf("Contract: relay v%d", roles.ContractVersion))
	code, stdout, stderr := run(t, app, "doctor", "--json")
	if code != 0 {
		t.Fatalf("exit %d\nstdout: %s\nstderr: %s", code, stdout, stderr)
	}
	var d doctorOut
	mustJSON(t, stdout, &d)
	if !d.OK || len(d.Tools) != 8 {
		t.Fatalf("report: %s", stdout)
	}
	versions := map[string]string{"slicer": "slicer 1.15.0", "adj": "v0.1.0", "claude": "2.1.303 (Claude Code)", "codex": "codex-cli 0.163.0", "grok": "grok 1.0.62 (fake)"}
	for i, name := range []string{"slicer", "adj", "claude", "codex", "grok"} {
		tool := d.Tools[i]
		if tool.Name != name || !tool.Present || !tool.OK || tool.Version != versions[name] || tool.Path == "" {
			t.Errorf("%s: %+v", name, tool)
		}
		if tool.Required != (name == "slicer" || name == "adj") {
			t.Errorf("%s required = %v", name, tool.Required)
		}
	}
	if !reflect.DeepEqual(d.Contract.Accepted, roles.AcceptedContracts()) || d.Contract.Found != fmt.Sprintf("Contract: relay v%d", roles.ContractVersion) || !d.Contract.OK {
		t.Fatalf("contract: %+v", d.Contract)
	}

	// No vendor model call: each vendor was asked for its version and nothing else.
	for name, log := range logs {
		if got := readLog(t, log); len(got) != 1 || got[0] != "--version" {
			t.Errorf("%s was called with %q", name, got)
		}
	}
	var slicerCalls [][]string
	for _, c := range fake.CallsTo("slicer") {
		slicerCalls = append(slicerCalls, c.Args)
	}
	cwd, _ := os.Getwd()
	if fmt.Sprint(slicerCalls) != "[[--version] [ai relay --json --root "+cwd+"]]" {
		t.Fatalf("slicer calls: %v", slicerCalls)
	}
	if got := fake.CallsTo("adj"); len(got) != 1 || fmt.Sprint(got[0].Args) != "[--version]" {
		t.Fatalf("adj calls: %v", got)
	}
}

func TestDoctorTextOutput(t *testing.T) {
	app, _, _ := doctorApp(t, "Contract: relay v12")
	app.Tools.Grok = filepath.Join(t.TempDir(), "no-such-grok")
	code, stdout, _ := run(t, app, "doctor")
	if code != 0 {
		t.Fatalf("exit %d\n%s", code, stdout)
	}
	for _, want := range []string{
		"[ok] slicer  slicer 1.15.0\n",
		"[ok] adj  v0.1.0\n",
		"[ok] claude  2.1.303 (Claude Code)\n",
		"[ok] codex  codex-cli 0.163.0\n",
		"[--] grok  not found (optional)\n",
		"[ok] contract  accepts v12 or v13, slicer prints \"Contract: relay v12\"\n",
	} {
		if !strings.Contains(stdout, want) {
			t.Errorf("output lacks %q:\n%s", want, stdout)
		}
	}
}

// doctor reports the path of the ork binary that runs it: in the JSON report
// and as the first text line. The expected path is the running test binary's.
func TestDoctorReportsWhereTheBinaryIs(t *testing.T) {
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	want, err := filepath.EvalSymlinks(exe)
	if err != nil {
		t.Fatal(err)
	}
	app, _, _ := doctorApp(t, "Contract: relay v12")
	code, stdout, stderr := run(t, app, "doctor", "--json")
	var d doctorOut
	mustJSON(t, stdout, &d)
	if code != 0 || d.Binary != want {
		t.Fatalf("exit %d, binary %q, want %q\nstdout: %s\nstderr: %s", code, d.Binary, want, stdout, stderr)
	}
	code, stdout, _ = run(t, app, "doctor")
	if line := "[ok] ork  " + want + "\n"; code != 0 || !strings.Contains(stdout, line) {
		t.Fatalf("text: exit %d, output lacks %q:\n%s", code, line, stdout)
	}
}

func TestDoctorAcceptsAV12Slicer(t *testing.T) {
	app, _, _ := doctorApp(t, "Contract: relay v12")
	code, stdout, _ := run(t, app, "doctor", "--json")
	var d doctorOut
	mustJSON(t, stdout, &d)
	if code != 0 || !d.OK || !d.Contract.OK || d.Contract.Found != "Contract: relay v12" || !reflect.DeepEqual(d.Contract.Accepted, []int{12, 13}) || d.Contract.Error != "" {
		t.Fatalf("exit %d\n%s", code, stdout)
	}
}

func TestDoctorContractMismatchFails(t *testing.T) {
	app, _, _ := doctorApp(t, "Contract: relay v8")
	code, stdout, _ := run(t, app, "doctor", "--json")
	var d doctorOut
	mustJSON(t, stdout, &d)
	if code != 1 || d.OK || d.Contract.OK || d.Contract.Found != "Contract: relay v8" || d.Contract.Error == "" {
		t.Fatalf("exit %d\n%s", code, stdout)
	}
	// A contract mismatch must not mark a present tool as failing. The
	// optional local launchers are looked up on PATH and are absent on CI.
	for _, tool := range d.Tools {
		if tool.Present && !tool.OK {
			t.Errorf("%s should still be ok: %+v", tool.Name, tool)
		}
	}
	code, stdout, _ = run(t, app, "doctor")
	if code != 1 || !strings.Contains(stdout, "[FAIL] contract") {
		t.Fatalf("text: exit %d\n%s", code, stdout)
	}
}

// The accepted set replaces the exact pin (boundary.contract): an older
// version is refused as well as a newer one, and the error names both sides.
func TestDoctorRefusesEveryVersionOutsideTheAcceptedSet(t *testing.T) {
	for _, v := range []int{6, 7, 8, 9, 10, 11, 14, 70} {
		app, _, _ := doctorApp(t, fmt.Sprintf("Contract: relay v%d", v))
		code, stdout, _ := run(t, app, "doctor", "--json")
		var d doctorOut
		mustJSON(t, stdout, &d)
		if code != 1 || d.OK || d.Contract.OK || !strings.Contains(d.Contract.Error, fmt.Sprintf("v%d", v)) || !strings.Contains(d.Contract.Error, "ork accepts relay v12 or v13") {
			t.Errorf("v%d: exit %d\n%s", v, code, stdout)
		}
	}
}

func TestDoctorUnrecognizedContractLine(t *testing.T) {
	app, _, _ := doctorApp(t, "something else entirely")
	code, stdout, _ := run(t, app, "doctor", "--json")
	var d doctorOut
	mustJSON(t, stdout, &d)
	if code != 1 || d.Contract.OK || d.Contract.Found != "Contract: something else entirely" {
		t.Fatalf("exit %d\n%s", code, stdout)
	}
}

func TestDoctorMissingRequiredToolFails(t *testing.T) {
	for _, tool := range []string{"slicer", "adj"} {
		t.Run(tool, func(t *testing.T) {
			app, _, _ := doctorApp(t, "Contract: relay v12")
			missing := filepath.Join(t.TempDir(), "gone")
			if tool == "slicer" {
				app.Tools.Slicer = missing
			} else {
				app.Tools.Adj = missing
			}
			code, stdout, _ := run(t, app, "doctor", "--json")
			var d doctorOut
			mustJSON(t, stdout, &d)
			if code != 1 || d.OK {
				t.Fatalf("exit %d\n%s", code, stdout)
			}
			for _, got := range d.Tools {
				if got.Name == tool && (got.Present || got.OK || got.Error == "") {
					t.Errorf("%s: %+v", tool, got)
				}
			}
			if tool == "slicer" && (d.Contract.OK || d.Contract.Error == "") {
				t.Errorf("without slicer the contract cannot be checked: %+v", d.Contract)
			}
		})
	}
}

func TestDoctorMissingVendorIsNotAFailure(t *testing.T) {
	app, _, _ := doctorApp(t, "Contract: relay v12")
	app.Tools.Codex = filepath.Join(t.TempDir(), "gone")
	code, stdout, _ := run(t, app, "doctor", "--json")
	var d doctorOut
	mustJSON(t, stdout, &d)
	if code != 0 || !d.OK {
		t.Fatalf("exit %d\n%s", code, stdout)
	}
	if codex := d.Tools[3]; codex.Name != "codex" || codex.Present || codex.OK || codex.Required {
		t.Fatalf("codex: %+v", codex)
	}
}

func TestDoctorToolThatFailsItsVersionCall(t *testing.T) {
	app, _, _ := doctorApp(t, "Contract: relay v12")
	bad := filepath.Join(t.TempDir(), "claude")
	os.WriteFile(bad, []byte("#!/bin/sh\necho 'boom' >&2\nexit 3\n"), 0o755)
	app.Tools.Claude = bad
	code, stdout, _ := run(t, app, "doctor", "--json")
	var d doctorOut
	mustJSON(t, stdout, &d)
	claude := d.Tools[2]
	if claude.Name != "claude" || !claude.Present || claude.OK || !strings.Contains(claude.Error, "exit 3") {
		t.Fatalf("claude: %+v", claude)
	}
	if code != 0 { // optional tool: reported, not fatal
		t.Fatalf("exit %d", code)
	}
}

// statusBoardSource adds the board read used by status to the ordinary stub.
type statusBoardSource struct{ stubSource }

func (s statusBoardSource) BoardRuns(_ context.Context, p registry.Project) source.Result[[]slicercli.RelayRun] {
	return s.stubSource[p.Name].BoardRuns
}

func TestStatusStaleRelays(t *testing.T) {
	for _, mixed := range []bool{false, true} {
		name := "stale"
		if mixed {
			name = "mixed"
		}
		t.Run(name, func(t *testing.T) {
			snap := source.Snapshot{BoardRuns: source.Result[[]slicercli.RelayRun]{Value: []slicercli.RelayRun{
				{ID: "stale-ledger", Items: []string{"S308"}, State: "stale", Counts: slicercli.Counts{Steps: 3}},
				{ID: "ended-ledger", State: "ended"},
			}}}
			want := "ork: needs you 0, in progress 0, active relays 1\n"
			if mixed {
				snap.Runs.Value = []slicercli.RelayRun{{ID: "active-ledger", Items: []string{"S30"}, State: "active", Counts: slicercli.Counts{Steps: 1, Running: 1}, Steps: []slicercli.Step{{Role: "implementer", Vendor: "codex", Model: "gpt-6.1", Phase: "start", Task: "Implement S30"}}}}
				want = "ork: needs you 0, in progress 0, active relays 2\n  relay active-ledger S30 active (1 steps, 1 running)\n    running: implementer codex/gpt-6.1: Implement S30\n"
			}
			want += "  relay stale-ledger S308 stale (3 steps, 0 running)\n"
			w := newWorld(t, statusBoardSource{stubSource{"ork": snap}}, registry.Project{Name: "ork", Path: "/projects/ork"})
			code, stdout, stderr := run(t, w.app, "status")
			if code != 0 || stdout != want {
				t.Fatalf("stale status exit %d: %s\ngot:\n%swant:\n%s", code, stderr, stdout, want)
			}
		})
	}
}

func TestStatusRelaySteps(t *testing.T) {
	steps := []slicercli.Step{
		{Role: "orchestrator", Vendor: "claude", Model: "sonnet", Phase: "start", Task: "Run relay"},
		{Role: "implementer", Vendor: "codex", Model: "gpt-6.1", Phase: "start", Task: "Implement S30"},
		{Role: "implementer", Phase: "fail", Task: "Earlier failure"},
		{Role: "reviewer", Vendor: "claude", Model: "opus", Phase: "fail", Task: "Review S30"},
		{Role: "gate", Phase: "done", Task: "Finished gate"},
	}
	w := newWorld(t, stubSource{"ork": {Runs: source.Result[[]slicercli.RelayRun]{Value: []slicercli.RelayRun{
		{ID: "ledger", Items: []string{"S30"}, State: "active", Counts: slicercli.Counts{Steps: 5, Running: 2}, Steps: steps},
	}}}}, registry.Project{Name: "ork", Path: "/projects/ork"})
	code, stdout, stderr := run(t, w.app, "status")
	want := "ork: needs you 0, in progress 0, active relays 1\n  relay ledger S30 active (5 steps, 2 running)\n    running: implementer codex/gpt-6.1: Implement S30\n    failed: reviewer: Review S30\n"
	if code != 0 || stdout != want {
		t.Fatalf("step status exit %d: %s\ngot:\n%swant:\n%s", code, stderr, stdout, want)
	}
	code, stdout, stderr = run(t, w.app, "status", "--json")
	for _, field := range []string{
		`"running_step":{"role":"implementer","vendor":"codex","model":"gpt-6.1","task":"Implement S30","phase":"start"}`,
		`"failed_step":{"role":"reviewer","vendor":"claude","model":"opus","task":"Review S30","phase":"fail"}`,
	} {
		var compact bytes.Buffer
		if err := json.Compact(&compact, []byte(stdout)); err != nil {
			t.Fatal(err)
		}
		if code != 0 || !strings.Contains(compact.String(), field) {
			t.Fatalf("step JSON exit %d: %s\n%s", code, stderr, stdout)
		}
	}
}

// ork status says what the Running row says: the leading "<id> <role>" label is
// cut from the running step's task (S150). The failed step and --json keep the
// task as it was recorded.
func TestStatusRunningTextCutsTheTaskLabel(t *testing.T) {
	for _, tc := range []struct{ task, running string }{
		{"s30 implementer", "running: implementer codex/gpt-6.1"},
		{"S30/Implementer", "running: implementer codex/gpt-6.1"},
		{"s30 implementer fix round 2", "running: implementer codex/gpt-6.1: fix round 2"},
		{"s30 implementer - fix round 2: x", "running: implementer codex/gpt-6.1: fix round 2: x"},
		{"Implement S30", "running: implementer codex/gpt-6.1: Implement S30"},
	} {
		t.Run(tc.task, func(t *testing.T) {
			w := newWorld(t, stubSource{"ork": {Runs: source.Result[[]slicercli.RelayRun]{Value: []slicercli.RelayRun{
				{ID: "ledger", Items: []string{"S30"}, State: "active", Steps: []slicercli.Step{
					{Role: "implementer", Vendor: "codex", Model: "gpt-6.1", Task: tc.task, Phase: "start"},
					{Role: "reviewer", Task: "s30 reviewer", Phase: "fail"},
				}},
			}}}}, registry.Project{Name: "ork", Path: "/projects/ork"})
			code, stdout, stderr := run(t, w.app, "status")
			want := "ork: needs you 0, in progress 0, active relays 1\n  relay ledger S30 active (0 steps, 0 running)\n    " + tc.running + "\n    failed: reviewer: s30 reviewer\n"
			if code != 0 || stdout != want {
				t.Fatalf("exit %d: %s\ngot %q\nwant %q", code, stderr, stdout, want)
			}
			code, stdout, _ = run(t, w.app, "status", "--json")
			if code != 0 || !strings.Contains(stdout, `"task": "`+tc.task+`"`) && !strings.Contains(stdout, `"task":"`+tc.task+`"`) {
				t.Fatalf("--json must keep the recorded task %q:\n%s", tc.task, stdout)
			}
		})
	}
}

func TestStatusRelayOptionalFields(t *testing.T) {
	for _, tc := range []struct {
		name, vendor, model, task, running, failed string
	}{
		{"empty", "", "", "", "running: implementer", "failed: reviewer"},
		{"vendor", "codex", "", "", "running: implementer codex", "failed: reviewer"},
		{"model", "", "sol", "", "running: implementer sol", "failed: reviewer"},
		{"task", "", "", "Work", "running: implementer: Work", "failed: reviewer: Work"},
		{"multiline", "codex", "sol", "One\r\ntwo\nthree\rfour", "running: implementer codex/sol: One two three four", "failed: reviewer: One two three four"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w := newWorld(t, stubSource{"ork": {Runs: source.Result[[]slicercli.RelayRun]{Value: []slicercli.RelayRun{
				{ID: "ledger", Items: []string{"S30"}, State: "active", Steps: []slicercli.Step{
					{Role: "implementer", Vendor: tc.vendor, Model: tc.model, Task: tc.task, Phase: "start"},
					{Role: "reviewer", Vendor: tc.vendor, Model: tc.model, Task: tc.task, Phase: "fail"},
				}},
			}}}}, registry.Project{Name: "ork", Path: "/projects/ork"})
			code, stdout, stderr := run(t, w.app, "status")
			want := "ork: needs you 0, in progress 0, active relays 1\n  relay ledger S30 active (0 steps, 0 running)\n    " + tc.running + "\n    " + tc.failed + "\n"
			if code != 0 || stdout != want {
				t.Fatalf("optional fields exit %d: %s\ngot %q\nwant %q", code, stderr, stdout, want)
			}
		})
	}
}

func TestStatusBoundsDenials(t *testing.T) {
	app := &App{Call: func(_ context.Context, _ string, _, result any) error {
		return json.Unmarshal([]byte(`{"projects":[{"name":"p","engine_runs":[{"id":"r1","item":"S43","state":"implement","denials":["A","B","C","D","E"]}]}]}`), result)
	}}
	code, stdout, stderr := run(t, app, "status")
	if code != 0 || !strings.Contains(stdout, "(denied: 5 commands, first: A)\n") {
		t.Fatalf("bounded denials missing: code %d stdout=%s stderr=%s", code, stdout, stderr)
	}
}

func statusDenialsApp(t *testing.T, denials []string) *App {
	t.Helper()
	raw, err := json.Marshal(denials)
	if err != nil {
		t.Fatal(err)
	}
	reply := `{"projects":[{"name":"p","engine_runs":[{"id":"r1","item":"S243","state":"implement","denials":` + string(raw) + `}]}]}`
	return &App{Call: func(_ context.Context, _ string, _, result any) error { return json.Unmarshal([]byte(reply), result) }}
}

func TestStatusCountsDeniedCommands(t *testing.T) {
	denials := []string{"Bash: " + strings.Repeat("x", 114), "second", "third", "fourth", "fifth"}
	code, out, errout := run(t, statusDenialsApp(t, denials), "status")
	want := "p: needs you 0, in progress 1, active relays 0\n  r1 S243 implement (denied: 5 commands, first: Bash: " + strings.Repeat("x", 31) + "...)\n"
	if code != 0 || out != want {
		t.Fatalf("status %d: got %q, want %q; %s", code, out, want, errout)
	}
}

func TestStatusDeniedOneCommandIsSingular(t *testing.T) {
	code, out, errout := run(t, statusDenialsApp(t, []string{"Write: /x.txt"}), "status")
	want := "p: needs you 0, in progress 1, active relays 0\n  r1 S243 implement (denied: 1 command, first: Write: /x.txt)\n"
	if code != 0 || out != want {
		t.Fatalf("status %d: got %q, want %q; %s", code, out, want, errout)
	}
}

func TestStatusDeniedCutsOnRunesNotBytes(t *testing.T) {
	code, out, errout := run(t, statusDenialsApp(t, []string{"Bash: " + strings.Repeat("界", 50)}), "status")
	want := "p: needs you 0, in progress 1, active relays 0\n  r1 S243 implement (denied: 1 command, first: Bash:" + " " + strings.Repeat("界", 31) + "...)\n"
	if code != 0 || out != want || !utf8.ValidString(out) {
		t.Fatalf("status %d: got %q, want %q; %s", code, out, want, errout)
	}
}

func TestStatusJSONKeepsEveryDenial(t *testing.T) {
	denials := []string{strings.Repeat("first", 30), strings.Repeat("second", 30), strings.Repeat("third", 30), strings.Repeat("fourth", 30), strings.Repeat("fifth", 30)}
	code, out, errout := run(t, statusDenialsApp(t, denials), "status", "--json")
	var got struct {
		Projects []struct {
			EngineRuns []source.EngineRun `json:"engine_runs"`
		}
	}
	mustJSON(t, out, &got)
	if code != 0 || len(got.Projects) != 1 || len(got.Projects[0].EngineRuns) != 1 || !reflect.DeepEqual(got.Projects[0].EngineRuns[0].Denials, denials) {
		t.Fatalf("JSON changed denials: %d %s %s", code, out, errout)
	}
}

// ---- projects set (S161) ----

func TestProjectsSetUpdatesOneField(t *testing.T) {
	w := newWorld(t, stubSource{},
		registry.Project{Name: "keep", Path: "/p/keep", Cap: 2, UIDoc: "a.md"},
		registry.Project{Name: "other", Path: "/p/other", CheckCommand: "make"})
	code, stdout, stderr := run(t, w.app, "projects", "set", "other", "--push", "on")
	if code != 0 || stdout != "updated other: push=on\n" {
		t.Fatalf("exit %d\nstdout: %q\nstderr: %q", code, stdout, stderr)
	}
	saved, err := registry.Load(w.regPath)
	if err != nil {
		t.Fatal(err)
	}
	wantKeep := registry.Project{Name: "keep", Path: "/p/keep", Cap: 2, UIDoc: "a.md"}
	wantOther := registry.Project{Name: "other", Path: "/p/other", CheckCommand: "make", Push: true}
	if !reflect.DeepEqual(saved.Projects, []registry.Project{wantKeep, wantOther}) {
		t.Fatalf("saved: %+v", saved.Projects)
	}

	// Several flags at once, in a fixed order; --json prints the project.
	code, stdout, stderr = run(t, w.app, "projects", "set", "other", "--json",
		"--budget-tokens", "900", "--budget-minutes", "30", "--check", "go test ./...", "--ui-doc", "docs/ui.md",
		"--worktree-pattern", ".wt/{id_lower}", "--branch-pattern", "{id_lower}", "--cap", "3", "--check-minutes", "5", "--push", "off")
	var res struct{ Project registry.Project }
	mustJSON(t, stdout, &res)
	want := registry.Project{Name: "other", Path: "/p/other", CheckCommand: "go test ./...", CheckMinutes: 5, Cap: 3, UIDoc: "docs/ui.md",
		WorktreePattern: ".wt/{id_lower}", BranchPattern: "{id_lower}", Budgets: registry.Budgets{Minutes: 30, Tokens: 900}}
	if code != 0 || !reflect.DeepEqual(res.Project, want) {
		t.Fatalf("exit %d\nstdout: %s\nstderr: %s", code, stdout, stderr)
	}
	saved, _ = registry.Load(w.regPath)
	if !reflect.DeepEqual(saved.Projects[1], want) || !reflect.DeepEqual(saved.Projects[0], wantKeep) {
		t.Fatalf("saved: %+v", saved.Projects)
	}

	// An empty value clears a text field, and the text output says so.
	code, stdout, _ = run(t, w.app, "projects", "set", "other", "--ui-doc", "", "--check-minutes", "0")
	if code != 0 || stdout != "updated other: ui_doc=unset, check_minutes=unset\n" {
		t.Fatalf("clear: exit %d: %q", code, stdout)
	}
}

// --contract-probe sets or clears the landing probe and names it in the summary.
func TestProjectsSetContractProbe(t *testing.T) {
	w := newWorld(t, stubSource{}, registry.Project{Name: "demo", Path: "/p/demo"})
	for _, value := range []string{"probe relay", ""} {
		code, stdout, stderr := run(t, w.app, "projects", "set", "demo", "--contract-probe", value)
		want := "updated demo: contract_probe=\"probe relay\"\n"
		if value == "" {
			want = "updated demo: contract_probe=unset\n"
		}
		if code != 0 || stdout != want {
			t.Fatalf("set %q: exit %d stdout %q stderr %q", value, code, stdout, stderr)
		}
		saved, err := registry.Load(w.regPath)
		if err != nil {
			t.Fatal(err)
		}
		b, _ := json.Marshal(saved.Projects[0])
		var fields map[string]any
		if err := json.Unmarshal(b, &fields); err != nil {
			t.Fatal(err)
		}
		got, _ := fields["contract_probe"].(string)
		if got != value {
			t.Fatalf("stored probe %q, want %q", got, value)
		}
	}
}

// --slicer-check sets or clears the command run beside the installed slicer
// check and names it in the summary (S1197, adj 979).
func TestProjectsSetSlicerCheck(t *testing.T) {
	w := newWorld(t, stubSource{}, registry.Project{Name: "demo", Path: "/p/demo"})
	const cmd = "PYTHONPATH=src python3 -m slicer check --json"
	for _, value := range []string{cmd, ""} {
		code, stdout, stderr := run(t, w.app, "projects", "set", "demo", "--slicer-check", value)
		want := "updated demo: slicer_check_command=" + fmt.Sprintf("%q", value) + "\n"
		if value == "" {
			want = "updated demo: slicer_check_command=unset\n"
		}
		if code != 0 || stdout != want {
			t.Fatalf("set %q: exit %d stdout %q stderr %q", value, code, stdout, stderr)
		}
		saved, err := registry.Load(w.regPath)
		if err != nil {
			t.Fatal(err)
		}
		b, _ := json.Marshal(saved.Projects[0])
		var fields map[string]any
		if err := json.Unmarshal(b, &fields); err != nil {
			t.Fatal(err)
		}
		got, has := fields["slicer_check_command"].(string)
		if got != value || has != (value != "") {
			t.Fatalf("stored slicer_check_command %q (present %v), want %q", got, has, value)
		}
	}
}

// --round-check sets the round check command beside --check (S285, *proposed*).
// The daemon refuses it while the project has no check command.
func TestProjectsSetRoundCheck(t *testing.T) {
	w := newWorld(t, stubSource{}, registry.Project{Name: "full", Path: "/p/full", CheckCommand: "make test"})
	code, stdout, stderr := run(t, w.app, "projects", "set", "full", "--round-check", "make fast")
	if code != 0 || stdout != "updated full: round_check_command=\"make fast\"\n" {
		t.Fatalf("exit %d\nstdout: %q\nstderr: %q", code, stdout, stderr)
	}
	saved, _ := registry.Load(w.regPath)
	if got := saved.Projects[0]; got.RoundCheckCommand != "make fast" || got.CheckCommand != "make test" {
		t.Fatalf("saved: %+v", got)
	}
	code, stdout, _ = run(t, w.app, "projects", "set", "full", "--round-check", "")
	if code != 0 || stdout != "updated full: round_check_command=unset\n" {
		t.Fatalf("clear: exit %d: %q", code, stdout)
	}
}

// --spec-ahead-buffer sets the autopilot's spec-ahead buffer; 0 clears it
// (S1898, adj 1175).
func TestProjectsSetSpecAheadBuffer(t *testing.T) {
	w := newWorld(t, stubSource{}, registry.Project{Name: "full", Path: "/p/full"})
	code, stdout, stderr := run(t, w.app, "projects", "set", "full", "--spec-ahead-buffer", "3")
	if code != 0 || stdout != "updated full: spec_ahead_buffer=3\n" {
		t.Fatalf("exit %d\nstdout: %q\nstderr: %q", code, stdout, stderr)
	}
	saved, _ := registry.Load(w.regPath)
	if got := saved.Projects[0].SpecAheadBuffer; got != 3 {
		t.Fatalf("saved %d, want 3", got)
	}
	code, stdout, _ = run(t, w.app, "projects", "set", "full", "--spec-ahead-buffer", "0")
	if code != 0 || stdout != "updated full: spec_ahead_buffer=unset\n" {
		t.Fatalf("clear: exit %d: %q", code, stdout)
	}
}

// --local-trial sets the counted local size trial (S2211, adj 1458, 1459).
func TestProjectsSetLocalTrial(t *testing.T) {
	w := newWorld(t, stubSource{}, registry.Project{Name: "demo", Path: "/p/demo"})
	code, stdout, stderr := run(t, w.app, "projects", "set", "demo", "--local-trial", "M:3")
	if code != 0 || stdout != "updated demo: local_trial=M:3\n" {
		t.Fatalf("exit %d stdout %q stderr %q", code, stdout, stderr)
	}
	saved, err := registry.Load(w.regPath)
	if err != nil {
		t.Fatal(err)
	}
	if saved.Projects[0].LocalTrial == nil || saved.Projects[0].LocalTrial.Size != "M" || saved.Projects[0].LocalTrial.Runs != 3 {
		t.Fatalf("saved: %+v", saved.Projects[0].LocalTrial)
	}
	code, stdout, _ = run(t, w.app, "projects", "set", "demo", "--local-trial", "")
	if code != 0 || stdout != "updated demo: local_trial=unset\n" {
		t.Fatalf("clear: exit %d stdout %q", code, stdout)
	}
	code, _, stderr = run(t, w.app, "projects", "set", "demo", "--local-trial", "M:0")
	if code == 0 || !strings.Contains(stderr, "local_trial") {
		t.Fatalf("bad value: exit %d stderr %q", code, stderr)
	}
}

// The projects show block lists the local trial (S2211).
func TestProjectsShowListsLocalTrial(t *testing.T) {
	w := newWorld(t, stubSource{}, registry.Project{Name: "demo", Path: "/p/demo", LocalTrial: &registry.LocalTrial{Size: "M", Runs: 3}})
	_, stdout, _ := run(t, w.app, "projects", "show", "demo")
	if !strings.Contains(stdout, "local_trial           M:3\n") {
		t.Fatalf("show: %q", stdout)
	}
	w2 := newWorld(t, stubSource{}, registry.Project{Name: "demo", Path: "/p/demo"})
	_, stdout, _ = run(t, w2.app, "projects", "show", "demo")
	if !strings.Contains(stdout, "local_trial           unset\n") {
		t.Fatalf("show unset: %q", stdout)
	}
}

// --check is verified in the project's folder; --no-verify stores it anyway
// (S295, *proposed*).
func TestProjectsSetCheckVerifiesAndNoVerifyStoresIt(t *testing.T) {
	dir := t.TempDir()
	w := newWorld(t, stubSource{}, registry.Project{Name: "demo", Path: dir})
	// The daemon refuses a check that names a missing file (daemon test
	// TestProjectsSetCheckRefusesAMissingFile), so only --no-verify stores it.
	code, stdout, stderr := run(t, w.app, "projects", "set", "demo", "--check", "go build App.slnx", "--no-verify")
	if code != 0 || stdout != "updated demo: check_command=\"go build App.slnx\"\n" {
		t.Fatalf("--no-verify: exit %d\nstdout: %q\nstderr: %q", code, stdout, stderr)
	}
	// --no-verify alone is not a field.
	code, _, stderr = run(t, w.app, "projects", "set", "demo", "--no-verify")
	if code == 0 || !strings.Contains(stderr, "at least one field flag") {
		t.Fatalf("--no-verify alone: exit %d, stderr %q", code, stderr)
	}
}

// The text says what the registry now holds, not what was typed (S161).
func TestProjectsSetPrintsTheStoredValues(t *testing.T) {
	w := newWorld(t, stubSource{}, registry.Project{Name: "keep", Path: "/p/keep"})
	code, stdout, stderr := run(t, w.app, "projects", "set", "keep", "--ui-doc", "./docs/../docs/ui.md")
	if code != 0 || stdout != "updated keep: ui_doc=\"docs/ui.md\"\n" {
		t.Fatalf("exit %d\nstdout: %q\nstderr: %q", code, stdout, stderr)
	}
}

func TestProjectsSetRefusesUnknownField(t *testing.T) {
	w := newWorld(t, stubSource{}, registry.Project{Name: "keep", Path: "/p/keep"})
	starts := w.starts.Load()
	for _, tc := range []struct {
		args []string
		want string
	}{
		{[]string{"projects", "set", "keep", "--nope", "x"}, "flag provided but not defined: -nope"},
		{[]string{"projects", "set", "keep", "--adj", "on"}, "flag provided but not defined: -adj"},
		{[]string{"projects", "set", "keep"}, "needs at least one field flag"},
		{[]string{"projects", "set", "--push", "on"}, "takes one NAME, got 0"},
		{[]string{"projects", "set", "keep", "other", "--push", "on"}, "takes one NAME, got 2"},
		{[]string{"projects", "set", "keep", "--push", "maybe"}, `--push takes on or off, got "maybe"`},
		{[]string{"projects", "set", "keep", "--cap", "many"}, `invalid value "many" for flag -cap`},
	} {
		code, _, stderr := run(t, w.app, tc.args...)
		if code != 2 || !strings.Contains(stderr, "projects set") || !strings.Contains(stderr, tc.want) {
			t.Errorf("%v: exit %d: %q, want %q", tc.args, code, stderr, tc.want)
		}
	}
	if w.starts.Load() != starts {
		t.Fatal("a usage error started the daemon")
	}
	if saved, _ := registry.Load(w.regPath); !reflect.DeepEqual(saved.Projects, []registry.Project{{Name: "keep", Path: "/p/keep"}}) {
		t.Fatalf("a refusal changed the registry: %+v", saved.Projects)
	}
}

// --bell (S224, *proposed*), --auto-land (S331, *proposed*; adj 281) and
// --auto-rebuild (S431, *proposed*; adj 464) take on|off. The first two save a
// pointer to a boolean; a value other than on or off is a usage error (exit 2)
// that never reaches the daemon. The daemon decides the rest, such as refusing
// --auto-rebuild on for a project that is not self-host.
func TestProjectsSetOnOffFlags(t *testing.T) {
	type switchFlag struct {
		flag, key string
		stored    func(registry.Project) *bool
	}
	bell := switchFlag{"--bell", "bell", func(p registry.Project) *bool { return p.Bell }}
	autoLand := switchFlag{"--auto-land", "auto_land", func(p registry.Project) *bool { return p.AutoLand }}
	for _, tc := range []struct {
		name string
		switchFlag
	}{{"TestProjectsSetBellOnOff", bell}, {"TestProjectsSetAutoLandOnOff", autoLand}} {
		t.Run(tc.name, func(t *testing.T) {
			w := newWorld(t, stubSource{},
				registry.Project{Name: "p", Path: "/p/p", Cap: 2},
				registry.Project{Name: "q", Path: "/p/q"})
			code, stdout, stderr := run(t, w.app, "projects", "set", "p", tc.flag, "off")
			if code != 0 || stdout != "updated p: "+tc.key+"=off\n" {
				t.Fatalf("off: exit %d\nstdout: %q\nstderr: %q", code, stdout, stderr)
			}
			saved, _ := registry.Load(w.regPath)
			if b := tc.stored(saved.Projects[0]); b == nil || *b || saved.Projects[0].Cap != 2 || tc.stored(saved.Projects[1]) != nil {
				t.Fatalf("saved after off: %+v", saved.Projects)
			}
			code, stdout, stderr = run(t, w.app, "projects", "set", "p", tc.flag, "on")
			if code != 0 || stdout != "updated p: "+tc.key+"=on\n" {
				t.Fatalf("on: exit %d\nstdout: %q\nstderr: %q", code, stdout, stderr)
			}
			saved, _ = registry.Load(w.regPath)
			if b := tc.stored(saved.Projects[0]); b == nil || !*b {
				t.Fatalf("saved after on: %+v", saved.Projects[0])
			}
			if tc.flag == "--bell" {
				// The text lists the fields in a fixed order, not the order typed.
				code, stdout, _ = run(t, w.app, "projects", "set", "p", "--bell", "off", "--push", "on")
				if code != 0 || stdout != "updated p: push=on, bell=off\n" {
					t.Fatalf("with push: exit %d: %q", code, stdout)
				}
			}
			code, stdout, stderr = run(t, w.app, "projects", "set", "p", tc.flag, "off", "--json")
			var res struct{ Project map[string]any }
			mustJSON(t, stdout, &res)
			if code != 0 || res.Project[tc.key] != false {
				t.Fatalf("--json: exit %d\nstdout: %s\nstderr: %s", code, stdout, stderr)
			}
		})
	}

	for _, tc := range []struct{ name, flag string }{
		{"TestProjectsSetBellRefusesABadValue", "--bell"},
		{"TestProjectsSetAutoLandRefusesABadValue", "--auto-land"},
		{"TestProjectsSetAutoRebuildRefusesABadValue", "--auto-rebuild"},
		{"TestProjectsSetMuteRefusesABadValue", "--mute"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w := newWorld(t, stubSource{}, registry.Project{Name: "p", Path: "/p/p"})
			starts := w.starts.Load()
			code, _, stderr := run(t, w.app, "projects", "set", "p", tc.flag, "maybe")
			if code != 2 || !strings.Contains(stderr, `projects set: `+tc.flag+` takes on or off, got "maybe"`) {
				t.Fatalf("exit %d: %q", code, stderr)
			}
			if w.starts.Load() != starts {
				t.Fatal("a usage error started the daemon")
			}
			if saved, _ := registry.Load(w.regPath); !reflect.DeepEqual(saved.Projects, []registry.Project{{Name: "p", Path: "/p/p"}}) {
				t.Fatalf("a refusal changed the registry: %+v", saved.Projects)
			}
		})
	}

	t.Run("TestProjectsSetAutoRebuild", func(t *testing.T) {
		w := newWorld(t, stubSource{}, registry.Project{Name: "p", Path: "/p/p", Cap: 2, BuildCommand: "make build"})
		code, stdout, stderr := run(t, w.app, "projects", "set", "p", "--auto-rebuild", "off")
		if code != 0 || stdout != "updated p: auto_rebuild=off\n" {
			t.Fatalf("off: exit %d\nstdout: %q\nstderr: %q", code, stdout, stderr)
		}
	})

	// --mute (S1204, *proposed*) saves a plain boolean.
	t.Run("TestProjectsSetMuteOnOff", func(t *testing.T) {
		w := newWorld(t, stubSource{}, registry.Project{Name: "p", Path: "/p/p"})
		for _, value := range []string{"on", "off"} {
			code, stdout, stderr := run(t, w.app, "projects", "set", "p", "--mute", value)
			if code != 0 || stdout != "updated p: muted="+value+"\n" {
				t.Fatalf("%s: exit %d\nstdout: %q\nstderr: %q", value, code, stdout, stderr)
			}
			if saved, _ := registry.Load(w.regPath); saved.Projects[0].Muted != (value == "on") {
				t.Fatalf("saved after %s: %+v", value, saved.Projects[0])
			}
		}
	})

}

// ork:passes-on-base
// TestProjectsSetNoFieldFlagUsageListsEveryFlag guards that every field flag
// projectsSet defines appears, as an exact item, in the parenthesised list
// of the no-field-flag usage error.
func TestProjectsSetNoFieldFlagUsageListsEveryFlag(t *testing.T) {
	fs := flag.NewFlagSet("projects set", flag.ContinueOnError)
	var stdout, stderr bytes.Buffer
	o := &output{stdout: &stdout, stderr: &stderr}
	code := usageOnlyApp(t).projectsSet(context.Background(), o, fs, []string{"p"})
	if code != ExitUsage {
		t.Fatalf("exit %d, want %d\nstderr: %q", code, ExitUsage, stderr.String())
	}
	msg := "needs at least one field flag"
	idx := strings.Index(stderr.String(), msg)
	if idx < 0 {
		t.Fatalf("stderr %q lacks %q", stderr.String(), msg)
	}
	after := stderr.String()[idx+len(msg):]
	open := strings.Index(after, "(")
	if open < 0 {
		t.Fatalf("stderr %q lacks the parenthesised list after %q", stderr.String(), msg)
	}
	close := strings.Index(after[open+1:], ")")
	if close < 0 {
		t.Fatalf("stderr %q lacks the closing parenthesis of the list after %q", stderr.String(), msg)
	}
	listed := strings.Split(after[open+1:open+1+close], ", ")
	// --no-verify, --dry-run and --replace-allow change how a call runs and
	// set no field, so they are not field flags.
	skip := map[string]bool{"no-verify": true, "dry-run": true, "replace-allow": true}
	var missing []string
	fs.VisitAll(func(f *flag.Flag) {
		if skip[f.Name] {
			return
		}
		if !slices.Contains(listed, "--"+f.Name) {
			missing = append(missing, "--"+f.Name)
		}
	})
	if len(missing) > 0 {
		t.Fatalf("usage list missing field flags: %s", strings.Join(missing, ", "))
	}
}

// S2142 (adj 1410): --auto-answer-routine on and off save the project's setting,
// and projects show prints it; any other value is a usage error that never reaches
// the daemon.
func TestProjectsSetStoresAutoAnswerRoutine(t *testing.T) {
	w := newWorld(t, stubSource{}, registry.Project{Name: "p", Path: "/p/p"})
	for _, value := range []string{"on", "off"} {
		code, stdout, stderr := run(t, w.app, "projects", "set", "p", "--auto-answer-routine", value)
		if code != 0 || stdout != "updated p: auto_answer_routine="+value+"\n" {
			t.Fatalf("%s: exit %d\nstdout: %q\nstderr: %q", value, code, stdout, stderr)
		}
		if saved, _ := registry.Load(w.regPath); saved.Projects[0].AutoAnswerRoutine != (value == "on") {
			t.Fatalf("saved after %s: %+v", value, saved.Projects[0])
		}
		_, shown, _ := run(t, w.app, "projects", "show", "p")
		row := ""
		for _, line := range strings.Split(shown, "\n") {
			if f := strings.Fields(line); len(f) == 2 && f[0] == "auto_answer_routine" {
				row = f[1]
			}
		}
		if row != value {
			t.Fatalf("projects show has auto_answer_routine %q after %s:\n%s", row, value, shown)
		}
	}
	starts := w.starts.Load()
	code, _, stderr := run(t, w.app, "projects", "set", "p", "--auto-answer-routine", "maybe")
	if code != 2 || !strings.Contains(stderr, `projects set: --auto-answer-routine takes on or off, got "maybe"`) {
		t.Fatalf("exit %d: %q", code, stderr)
	}
	if w.starts.Load() != starts {
		t.Fatal("a usage error started the daemon")
	}
}

// S1899: --auto-answer on and off save the project's setting; any other value is
// a usage error that never reaches the daemon.
func TestProjectsSetStoresAutoAnswer(t *testing.T) {
	w := newWorld(t, stubSource{}, registry.Project{Name: "p", Path: "/p/p"})
	for _, value := range []string{"on", "off"} {
		code, stdout, stderr := run(t, w.app, "projects", "set", "p", "--auto-answer", value)
		if code != 0 || stdout != "updated p: auto_answer="+value+"\n" {
			t.Fatalf("%s: exit %d\nstdout: %q\nstderr: %q", value, code, stdout, stderr)
		}
		if saved, _ := registry.Load(w.regPath); saved.Projects[0].AutoAnswer != (value == "on") {
			t.Fatalf("saved after %s: %+v", value, saved.Projects[0])
		}
		_, shown, _ := run(t, w.app, "projects", "show", "p")
		row := ""
		for _, line := range strings.Split(shown, "\n") {
			if f := strings.Fields(line); len(f) == 2 && f[0] == "auto_answer" {
				row = f[1]
			}
		}
		if row != value {
			t.Fatalf("projects show has auto_answer %q after %s:\n%s", row, value, shown)
		}
	}
	starts := w.starts.Load()
	code, _, stderr := run(t, w.app, "projects", "set", "p", "--auto-answer", "maybe")
	if code != 2 || !strings.Contains(stderr, `projects set: --auto-answer takes on or off, got "maybe"`) {
		t.Fatalf("exit %d: %q", code, stderr)
	}
	if w.starts.Load() != starts {
		t.Fatal("a usage error started the daemon")
	}
}

// S248 (*proposed*): --dry-run validates and shows the change without saving.
func TestProjectsSetDryRunText(t *testing.T) {
	w := newWorld(t, stubSource{}, registry.Project{Name: "p", Path: "/p/p"})
	before, _ := os.ReadFile(w.regPath)
	code, stdout, stderr := run(t, w.app, "projects", "set", "p", "--push", "on", "--dry-run")
	if code != 0 || stdout != "would update p: push=on\n" {
		t.Fatalf("exit %d\nstdout: %q\nstderr: %q", code, stdout, stderr)
	}
	// Nothing was saved: dry_run reached the daemon.
	if after, _ := os.ReadFile(w.regPath); string(after) != string(before) {
		t.Fatalf("a dry run changed the registry:\n%s", after)
	}
}

func TestProjectsSetDryRunJSON(t *testing.T) {
	w := newWorld(t, stubSource{}, registry.Project{Name: "p", Path: "/p/p"})
	code, stdout, stderr := run(t, w.app, "projects", "set", "p", "--push", "on", "--dry-run", "--json")
	m := map[string]any{}
	mustJSON(t, stdout, &m)
	if code != 0 || m["dry_run"] != true {
		t.Fatalf("dry run: exit %d\nstdout: %s\nstderr: %s", code, stdout, stderr)
	}
	proj, _ := m["project"].(map[string]any)
	if proj == nil || proj["push"] != true {
		t.Fatalf("project: %v", m["project"])
	}
	// A real call has no dry_run key and saves.
	code, stdout, stderr = run(t, w.app, "projects", "set", "p", "--push", "on", "--json")
	m = map[string]any{}
	mustJSON(t, stdout, &m)
	if code != 0 {
		t.Fatalf("real call: exit %d\nstdout: %s\nstderr: %s", code, stdout, stderr)
	}
	if _, has := m["dry_run"]; has {
		t.Fatalf("a real call printed a dry_run key: %s", stdout)
	}
	proj, _ = m["project"].(map[string]any)
	if proj == nil || proj["push"] != true {
		t.Fatalf("project: %v", m["project"])
	}
	saved, _ := registry.Load(w.regPath)
	if saved.Projects[0].Push != true {
		t.Fatalf("real call saved nothing: %+v", saved.Projects[0])
	}
}

// usageOnlyApp is an App for a command that fails as a usage error before it
// reaches the daemon: it needs no socket directory, and fails the test when a
// daemon is started.
func usageOnlyApp(t *testing.T) *App {
	t.Helper()
	return &App{Socket: "/nonexistent-ork/none.sock", Start: func(context.Context) error {
		t.Error("a usage error started the daemon")
		return nil
	}}
}

func TestUsageTextNamesProjectsSetAutoRebuild(t *testing.T) {
	if !strings.Contains(usageText, "[--auto-rebuild on|off]") {
		t.Errorf("usage lacks [--auto-rebuild on|off]:\n%s", usageText)
	}
	code, _, stderr := run(t, usageOnlyApp(t), "projects", "set", "p")
	if code != 2 || !strings.Contains(stderr, "--auto-rebuild") {
		t.Fatalf("the field flag list lacks --auto-rebuild: exit %d: %q", code, stderr)
	}
}

// storedBool reads a boolean key of a project straight from the registry file.
func storedBool(t *testing.T, path, name, key string) (value bool, present bool) {
	t.Helper()
	saved, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var file struct {
		Projects []map[string]any `json:"projects"`
	}
	if err := json.Unmarshal(saved, &file); err != nil {
		t.Fatal(err)
	}
	for _, p := range file.Projects {
		if p["name"] != name {
			continue
		}
		v, ok := p[key]
		on, _ := v.(bool)
		return on, ok
	}
	t.Fatalf("project %s is not in the registry", name)
	return false, false
}

// --wake-commit and --file-later are on|off flags that the registry stores only
// when on, and a started run does not read them (S1709 merged the four tests).
func TestProjectsSetStoresOnOffSwitches(t *testing.T) {
	for _, tc := range []struct{ flag, key, stores, unfinished string }{
		{"--wake-commit", "wake_commit", "TestProjectsSetStoresWakeCommit", "TestProjectsSetWakeCommitDuringUnfinishedRuns"},
		{"--file-later", "file_later", "TestProjectsSetStoresFileLater", "TestProjectsSetFileLaterDuringUnfinishedRuns"},
		{"--wake-refile", "wake_refile", "TestProjectsSetStoresWakeRefile", "TestProjectsSetWakeRefileDuringUnfinishedRuns"},
	} {
		t.Run(tc.stores, func(t *testing.T) {
			w := newWorld(t, stubSource{}, registry.Project{Name: "p", Path: "/p/p"})
			code, stdout, stderr := run(t, w.app, "projects", "set", "p", tc.flag, "on")
			if code != 0 || stdout != "updated p: "+tc.key+"=on\n" || stderr != "" {
				t.Fatalf("on: exit %d stdout %q stderr %q", code, stdout, stderr)
			}
			if on, present := storedBool(t, w.regPath, "p", tc.key); !present || !on {
				t.Fatalf("%s stored present=%v on=%v", tc.key, present, on)
			}
			code, stdout, stderr = run(t, w.app, "projects", "set", "p", tc.flag, "off")
			if code != 0 || stdout != "updated p: "+tc.key+"=off\n" || stderr != "" {
				t.Fatalf("off: exit %d stdout %q stderr %q", code, stdout, stderr)
			}
			if _, present := storedBool(t, w.regPath, "p", tc.key); present {
				t.Fatalf("%s off was written", tc.key)
			}
			code, _, stderr = run(t, usageOnlyApp(t), "projects", "set", "p", tc.flag, "maybe")
			if code != 2 || !strings.Contains(stderr, tc.flag+" takes on or off") {
				t.Fatalf("maybe: exit %d stderr %q", code, stderr)
			}
			code, _, stderr = run(t, usageOnlyApp(t), "projects", "set", "p")
			if code != 2 || !strings.Contains(stderr, tc.flag) {
				t.Fatalf("the field flag list lacks %s: exit %d: %q", tc.flag, code, stderr)
			}
		})
		t.Run(tc.unfinished, func(t *testing.T) {
			w := newWorld(t, stubSource{}, registry.Project{Name: "keep", Path: "/p/keep"})
			if code, _, stderr := run(t, w.app, "projects", "list"); code != 0 {
				t.Fatalf("start daemon: exit %d: %s", code, stderr)
			}
			store := &runrec.Store{Dir: filepath.Join(w.paths.Dir, "runs")}
			if _, err := store.Create(runrec.Record{ID: "busy-run", Project: "keep", State: runrec.StatePaused}); err != nil {
				t.Fatal(err)
			}
			code, stdout, stderr := run(t, w.app, "projects", "set", "keep", tc.flag, "on")
			if code != 0 || stdout != "updated keep: "+tc.key+"=on\n" || stderr != "" {
				t.Fatalf("exit %d stdout %q stderr %q", code, stdout, stderr)
			}
			if on, present := storedBool(t, w.regPath, "keep", tc.key); !present || !on {
				t.Fatalf("%s stored present=%v on=%v", tc.key, present, on)
			}
		})
	}
}

func TestProjectsShowPrintsWakeCommit(t *testing.T) {
	code, stdout, stderr := run(t, showApp(t, showFixture, nil), "projects", "show", "ork")
	if code != ExitOK || stderr != "" {
		t.Fatalf("exit %d, stderr %q", code, stderr)
	}
	block := showBlock(t, stdout, "ork (projects.json)")
	at := slices.Index(block, "push on")
	if at < 0 || at+1 >= len(block) || block[at+1] != "wake_commit off" {
		t.Fatalf("want wake_commit off immediately after push on, got %q", block)
	}
}

func TestProjectsShowPrintsFileLater(t *testing.T) {
	code, stdout, stderr := run(t, showApp(t, showFixture, nil), "projects", "show", "ork")
	if code != ExitOK || stderr != "" {
		t.Fatalf("exit %d, stderr %q", code, stderr)
	}
	block := showBlock(t, stdout, "ork (projects.json)")
	at := slices.Index(block, "wake_commit off")
	if at < 0 || at+1 >= len(block) || block[at+1] != "file_later off" {
		t.Fatalf("want file_later off immediately after wake_commit off, got %q", block)
	}
}

// TestProjectsShowPrintsAuto: the auto switch sits right after auto_land (S1623).
func TestProjectsShowPrintsAuto(t *testing.T) {
	off := showFixture
	on := showFixture
	on.Project.Auto = true
	for _, tc := range []struct {
		name    string
		fixture daemon.ProjectsShowResult
		want    string
	}{{"off", off, "auto off"}, {"on", on, "auto on"}} {
		code, stdout, stderr := run(t, showApp(t, tc.fixture, nil), "projects", "show", "ork")
		if code != ExitOK || stderr != "" {
			t.Fatalf("%s: exit %d, stderr %q", tc.name, code, stderr)
		}
		block := showBlock(t, stdout, "ork (projects.json)")
		at := slices.IndexFunc(block, func(line string) bool { return strings.HasPrefix(line, "auto_land ") })
		if at < 0 || at+1 >= len(block) || block[at+1] != tc.want {
			t.Fatalf("%s: want %q immediately after the auto_land line, got %q", tc.name, tc.want, block)
		}
	}
}

func TestDoctorRegistryErrorDoesNotRepeatTheWord(t *testing.T) {
	app, path := doctorProjects(t, registry.Project{Name: "demo", Path: t.TempDir()})
	if err := os.WriteFile(path, []byte("{"), 0o644); err != nil {
		t.Fatal(err)
	}
	_, out, _ := run(t, app, "doctor")
	if strings.Contains(out, "registry  registry") {
		t.Fatalf("registry word repeated:\n%s", out)
	}
	want := "[WARN] registry  " + path + ": unexpected end of JSON input\n"
	if !strings.Contains(out, want) {
		t.Fatalf("output lacks %q:\n%s", want, out)
	}
	// The JSON field keeps the full error text.
	_, out, _ = run(t, app, "doctor", "--json")
	var d struct {
		RegistryError string `json:"registry_error"`
	}
	mustJSON(t, out, &d)
	if want := "registry " + path + ": unexpected end of JSON input"; d.RegistryError != want {
		t.Fatalf("registry_error %q, want %q", d.RegistryError, want)
	}
}

func TestDoctorShellErrorPrefixStopsAtTheFirstMarker(t *testing.T) {
	app, _ := doctorProjects(t, setUpProject(t, registry.Project{Name: "demo", Path: t.TempDir(), CheckCommand: "go test ("}))
	dir := t.TempDir()
	script := `#!/bin/sh
printf '%s\n' "sh: -c: line 1: unexpected word sh: 2: tail" >&2
exit 2
`
	if err := os.WriteFile(filepath.Join(dir, "sh"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	d := projectReport(t, app)
	want := "check_command: unexpected word sh: 2: tail"
	if got := strings.Join(d.Projects[0].Findings, " "); got != want {
		t.Fatalf("finding %q, want %q", got, want)
	}
}

func TestDoctorTimeIsOnTheShellWordSkipList(t *testing.T) {
	// PATH holds only sh, so a lookup of time would warn on any host.
	pathDir := t.TempDir()
	if err := os.Symlink("/bin/sh", filepath.Join(pathDir, "sh")); err != nil {
		t.Fatal(err)
	}
	app, _ := doctorProjects(t, setUpProject(t, registry.Project{Name: "demo", Path: t.TempDir(), CheckCommand: "time go test"}))
	t.Setenv("PATH", pathDir)
	d := projectReport(t, app)
	if len(d.Projects[0].Findings) != 0 {
		t.Fatalf("findings: %+v", d.Projects[0].Findings)
	}
}

func TestDoctorShowsNoneRegisteredForAnEmptyRegistry(t *testing.T) {
	const want = "[--] projects  none registered: run `ork projects add PATH`\n"
	t.Run("missing", func(t *testing.T) {
		app, _ := doctorProjects(t)
		_, out, _ := run(t, app, "doctor")
		if !strings.Contains(out, want) || strings.Index(out, want) < strings.Index(out, "[ok] contract") {
			t.Fatalf("output lacks %q after the contract line:\n%s", want, out)
		}
	})
	t.Run("empty", func(t *testing.T) {
		app, path := doctorProjects(t)
		if err := registry.Save(path, &registry.File{Version: registry.Version, Projects: []registry.Project{}}); err != nil {
			t.Fatal(err)
		}
		_, out, _ := run(t, app, "doctor")
		if !strings.Contains(out, want) {
			t.Fatalf("output lacks %q:\n%s", want, out)
		}
	})
	t.Run("projects", func(t *testing.T) {
		app, _ := doctorProjects(t, registry.Project{Name: "demo", Path: t.TempDir()})
		_, out, _ := run(t, app, "doctor")
		if strings.Contains(out, "none registered") {
			t.Fatalf("unexpected line:\n%s", out)
		}
	})
	t.Run("unreadable", func(t *testing.T) {
		app, path := doctorProjects(t, registry.Project{Name: "demo", Path: t.TempDir()})
		if err := os.WriteFile(path, []byte("{"), 0o644); err != nil {
			t.Fatal(err)
		}
		_, out, _ := run(t, app, "doctor")
		if strings.Contains(out, "none registered") {
			t.Fatalf("unexpected line:\n%s", out)
		}
	})
}

// ---- projects set: env lines, permissions and vendor env (S174) ----

func TestProjectsSetEnvLinePermissionAndAllowFlags(t *testing.T) {
	keep := registry.Project{Name: "keep", Path: "/p/keep", Cap: 2, EnvironmentLines: []string{"old"},
		Permissions: map[string]registry.Permission{"gate": {Preset: "read-only"}},
		VendorEnv:   map[string]map[string]string{"codex": {"K": "v"}}}
	other := registry.Project{Name: "other", Path: "/p/other", EnvironmentLines: []string{"other line"}}
	w := newWorld(t, stubSource{}, keep, other)
	saved := func() registry.Project {
		t.Helper()
		f, err := registry.Load(w.regPath)
		if err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(f.Projects[1], other) {
			t.Fatalf("the other project changed: %+v", f.Projects[1])
		}
		return f.Projects[0]
	}

	code, stdout, stderr := run(t, w.app, "projects", "set", "keep",
		"--env-line", "zsh on darwin", "--env-line", "Go 1.27.x",
		"--permission", "reviewer=read-only", "--replace-allow", "--allow", "implementer=Read", "--allow", "implementer=Bash(go test*)",
		"--vendor-env", "codex:A=1", "--vendor-env", "codex:URL=http://x?a=b")
	want := "updated keep: environment_lines=2 lines, permissions=implementer:2 patterns; reviewer:read-only, vendor_env=codex:A,K,URL\n"
	if code != 0 || stdout != want {
		t.Fatalf("exit %d\nstdout: %q\nwant:   %q\nstderr: %q", code, stdout, want, stderr)
	}
	wantKeep := keep
	wantKeep.EnvironmentLines = []string{"zsh on darwin", "Go 1.27.x"}
	wantKeep.Permissions = map[string]registry.Permission{"gate": {Preset: "read-only"}, "reviewer": {Preset: "read-only"},
		"implementer": {Allow: []string{"Read", "Bash(go test*)"}}}
	wantKeep.VendorEnv = map[string]map[string]string{"codex": {"K": "v", "A": "1", "URL": "http://x?a=b"}}
	if got := saved(); !reflect.DeepEqual(got, wantKeep) {
		t.Fatalf("saved:\n got %+v\nwant %+v", got, wantKeep)
	}

	// One empty --env-line clears the list.
	code, stdout, stderr = run(t, w.app, "projects", "set", "keep", "--env-line", "")
	if code != 0 || stdout != "updated keep: environment_lines=unset\n" {
		t.Fatalf("clear env lines: exit %d: %q %q", code, stdout, stderr)
	}
	wantKeep.EnvironmentLines = nil
	if got := saved(); !reflect.DeepEqual(got, wantKeep) {
		t.Fatalf("after clearing env lines:\n got %+v\nwant %+v", got, wantKeep)
	}

	// One line reads in the singular, and --allow adds to the role's list.
	code, stdout, stderr = run(t, w.app, "projects", "set", "keep", "--env-line", "just one", "--allow", "implementer=Edit")
	if code != 0 || stdout != "updated keep: environment_lines=1 line, permissions=implementer: 1 pattern added, 0 already listed\n" {
		t.Fatalf("singular: exit %d: %q %q", code, stdout, stderr)
	}
	code, stdout, stderr = run(t, w.app, "projects", "set", "keep", "--env-line", "")
	if code != 0 || stdout != "updated keep: environment_lines=unset\n" {
		t.Fatalf("clear again: exit %d: %q %q", code, stdout, stderr)
	}
	wantKeep.Permissions["implementer"] = registry.Permission{Allow: []string{"Read", "Bash(go test*)", "Edit"}}

	// ROLE= removes the role's entry; the other roles stay.
	code, stdout, stderr = run(t, w.app, "projects", "set", "keep", "--permission", "reviewer=")
	if code != 0 || stdout != "updated keep: permissions=reviewer:default\n" {
		t.Fatalf("remove a role: exit %d: %q %q", code, stdout, stderr)
	}
	delete(wantKeep.Permissions, "reviewer")
	if got := saved(); !reflect.DeepEqual(got, wantKeep) {
		t.Fatalf("after removing a role:\n got %+v\nwant %+v", got, wantKeep)
	}

	// --unset-vendor-env removes one key, then the vendor once it is empty.
	code, stdout, stderr = run(t, w.app, "projects", "set", "keep", "--unset-vendor-env", "codex:K", "--unset-vendor-env", "codex:A")
	if code != 0 || stdout != "updated keep: vendor_env=codex:URL\n" {
		t.Fatalf("unset keys: exit %d: %q %q", code, stdout, stderr)
	}
	code, stdout, _ = run(t, w.app, "projects", "set", "keep", "--unset-vendor-env", "codex:URL", "--json")
	var res struct{ Project registry.Project }
	mustJSON(t, stdout, &res)
	wantKeep.VendorEnv = nil
	if code != 0 || !reflect.DeepEqual(res.Project, wantKeep) {
		t.Fatalf("--json after the last key: exit %d: %s", code, stdout)
	}
	if got := saved(); !reflect.DeepEqual(got, wantKeep) {
		t.Fatalf("after unsetting every key:\n got %+v\nwant %+v", got, wantKeep)
	}
	code, stdout, _ = run(t, w.app, "projects", "set", "keep", "--unset-vendor-env", "codex:URL")
	if code != 0 || stdout != "updated keep: vendor_env=codex:(no keys)\n" {
		t.Fatalf("unset a missing key: exit %d: %q", code, stdout)
	}
}

// A hand-edited role key that ork does not know can be removed with ROLE=
// (S174, owner decision 2026-10-29). The daemon refuses setting an unknown role.
func TestProjectsSetRemovesAHandEditedRoleKey(t *testing.T) {
	w := newWorld(t, stubSource{}, registry.Project{Name: "keep", Path: "/p/keep",
		Permissions: map[string]registry.Permission{"reviwer": {Preset: "read-only"}, "gate": {Preset: "read-only"}}})
	code, stdout, stderr := run(t, w.app, "projects", "set", "keep", "--permission", "reviwer=")
	if code != 0 || stdout != "updated keep: permissions=reviwer:default\n" {
		t.Fatalf("remove the typo: exit %d: %q %q", code, stdout, stderr)
	}
	saved, _ := registry.Load(w.regPath)
	if want := map[string]registry.Permission{"gate": {Preset: "read-only"}}; !reflect.DeepEqual(saved.Projects[0].Permissions, want) {
		t.Fatalf("saved: %+v", saved.Projects[0].Permissions)
	}
}

func TestProjectsSetNeverPrintsVendorEnvValues(t *testing.T) {
	const secret = "s3cr3t-value"
	w := newWorld(t, stubSource{}, registry.Project{Name: "keep", Path: "/p/keep"})
	code, stdout, stderr := run(t, w.app, "projects", "set", "keep", "--vendor-env", "codex:MYKEY="+secret)
	if code != 0 || !strings.Contains(stdout, "MYKEY") || strings.Contains(stdout+stderr, secret) {
		t.Fatalf("set: exit %d\nstdout: %q\nstderr: %q", code, stdout, stderr)
	}
	// A call the daemon refuses names the key and not the value.
	code, stdout, stderr = run(t, w.app, "projects", "set", "keep", "--vendor-env", "codex:1BAD="+secret)
	if code != 1 || !strings.Contains(stderr, "1BAD") || strings.Contains(stdout+stderr, secret) {
		t.Fatalf("daemon refusal: exit %d\nstdout: %q\nstderr: %q", code, stdout, stderr)
	}
	code, stdout, stderr = run(t, w.app, "projects", "set", "keep", "--vendor-env", "Codex:MYKEY="+secret)
	if code != 1 || strings.Contains(stdout+stderr, secret) {
		t.Fatalf("daemon refusal of the vendor: exit %d\nstdout: %q\nstderr: %q", code, stdout, stderr)
	}
	// A usage error quotes no value, even when the flag is malformed.
	for _, arg := range []string{secret, "MYKEY=" + secret, "codex-" + secret, "A=" + secret + ":B=c"} {
		code, stdout, stderr = run(t, w.app, "projects", "set", "keep", "--vendor-env", arg)
		if code != 2 || strings.Contains(stdout+stderr, secret) {
			t.Errorf("--vendor-env %q: exit %d\nstdout: %q\nstderr: %q", arg, code, stdout, stderr)
		}
	}
	// A refusal for an unfinished run names no value either.
	if code, _, stderr := run(t, w.app, "projects", "list"); code != 0 {
		t.Fatalf("start daemon: %s", stderr)
	}
	store := &runrec.Store{Dir: filepath.Join(w.paths.Dir, "runs")}
	if _, err := store.Create(runrec.Record{ID: "busy-run", Project: "keep", State: runrec.StatePaused}); err != nil {
		t.Fatal(err)
	}
	code, stdout, stderr = run(t, w.app, "projects", "set", "keep", "--vendor-env", "codex:MYKEY="+secret)
	if code != 1 || !strings.Contains(stderr, "unfinished runs") || strings.Contains(stdout+stderr, secret) {
		t.Fatalf("busy: exit %d\nstdout: %q\nstderr: %q", code, stdout, stderr)
	}
}

func TestProjectsJSONMasksVendorEnv(t *testing.T) {
	const secret = "s3cr3t"
	w := newWorld(t, stubSource{}, registry.Project{Name: "keep", Path: "/p/keep",
		VendorEnv: map[string]map[string]string{"codex": {"K1": secret}}})

	code, stdout, stderr := run(t, w.app, "projects", "list", "--json")
	if code != 0 || strings.Contains(stdout, secret) {
		t.Fatalf("list --json: exit %d\nstdout: %s\nstderr: %s", code, stdout, stderr)
	}
	var list struct{ Projects []registry.Project }
	mustJSON(t, stdout, &list)
	if want := map[string]map[string]string{"codex": {"K1": registry.MaskedValue}}; len(list.Projects) != 1 || !reflect.DeepEqual(list.Projects[0].VendorEnv, want) {
		t.Fatalf("list --json vendor_env: %s", stdout)
	}

	code, stdout, stderr = run(t, w.app, "projects", "set", "keep", "--vendor-env", "codex:K2="+secret, "--json")
	if code != 0 || strings.Contains(stdout, secret) {
		t.Fatalf("set --json: exit %d\nstdout: %s\nstderr: %s", code, stdout, stderr)
	}
	var res struct{ Project registry.Project }
	mustJSON(t, stdout, &res)
	if want := map[string]map[string]string{"codex": {"K1": registry.MaskedValue, "K2": registry.MaskedValue}}; !reflect.DeepEqual(res.Project.VendorEnv, want) {
		t.Fatalf("set --json vendor_env: %s", stdout)
	}

	f, err := registry.Load(w.regPath)
	if err != nil {
		t.Fatal(err)
	}
	if want := map[string]map[string]string{"codex": {"K1": secret, "K2": secret}}; !reflect.DeepEqual(f.Projects[0].VendorEnv, want) {
		t.Fatalf("the registry file holds %v, want the real values", f.Projects[0].VendorEnv)
	}
}

func TestProjectsSetUnsetLastVendorKeyLabel(t *testing.T) {
	w := newWorld(t, stubSource{}, registry.Project{Name: "keep", Path: "/p/keep",
		VendorEnv: map[string]map[string]string{"codex": {"K": "v"}}})
	code, stdout, stderr := run(t, w.app, "projects", "set", "keep", "--unset-vendor-env", "codex:K")
	if code != 0 || stdout != "updated keep: vendor_env=codex:(no keys)\n" {
		t.Fatalf("unset the last key: exit %d\nstdout: %q\nstderr: %q", code, stdout, stderr)
	}
}

func TestProjectsSetNewFlagUsageErrors(t *testing.T) {
	w := newWorld(t, stubSource{}, registry.Project{Name: "keep", Path: "/p/keep"})
	starts := w.starts.Load()
	for _, tc := range []struct {
		args []string
		want string
	}{
		{[]string{"--allow", "implementer"}, "--allow wants ROLE=PATTERN"},
		{[]string{"--allow", "=Read"}, "--allow wants ROLE=PATTERN"},
		{[]string{"--permission", "reviewer"}, "--permission wants ROLE=read-only or ROLE="},
		{[]string{"--permission", "=read-only"}, "--permission wants ROLE=read-only or ROLE="},
		{[]string{"--vendor-env", "codex"}, "--vendor-env wants VENDOR:KEY=VALUE"},
		{[]string{"--vendor-env", "codex:A"}, "--vendor-env wants VENDOR:KEY=VALUE"},
		{[]string{"--vendor-env", "A=1"}, "--vendor-env wants VENDOR:KEY=VALUE"},
		{[]string{"--vendor-env", ":A=1"}, "--vendor-env wants VENDOR:KEY=VALUE"},
		{[]string{"--vendor-env", "A=1:B=2"}, "--vendor-env wants VENDOR:KEY=VALUE"},
		{[]string{"--unset-vendor-env", "A"}, "--unset-vendor-env wants VENDOR:KEY"},
		{[]string{"--unset-vendor-env", "codex:"}, "--unset-vendor-env wants VENDOR:KEY"},
		{[]string{"--permission", "reviewer=read-only", "--allow", "reviewer=Read"}, "--permission and --allow both set reviewer"},
		{[]string{"--permission", "reviewer=", "--allow", "reviewer=Read"}, "--permission and --allow both set reviewer"},
		{[]string{"--permission", "reviewer=read-only", "--permission", "reviewer="}, "--permission names reviewer twice"},
		{[]string{"--vendor-env", "codex:A=1", "--unset-vendor-env", "codex:A"}, "--vendor-env and --unset-vendor-env both name codex:A"},
		{[]string{"--vendor-env", "codex:A=1", "--vendor-env", "codex:A=2"}, "--vendor-env names codex:A twice"},
	} {
		args := append([]string{"projects", "set", "keep"}, tc.args...)
		code, _, stderr := run(t, w.app, args...)
		if code != 2 || !strings.Contains(stderr, "projects set") || !strings.Contains(stderr, tc.want) {
			t.Errorf("%v: exit %d: %q, want %q", tc.args, code, stderr, tc.want)
		}
	}
	if w.starts.Load() != starts {
		t.Fatal("a usage error started the daemon")
	}
	if saved, _ := registry.Load(w.regPath); !reflect.DeepEqual(saved.Projects, []registry.Project{{Name: "keep", Path: "/p/keep"}}) {
		t.Fatalf("a refusal changed the registry: %+v", saved.Projects)
	}
}

func TestProjectsSetUIPassSkills(t *testing.T) {
	w := newWorld(t, stubSource{}, registry.Project{Name: "keep", Path: "/p/keep", UIDoc: "keep.md"})
	for _, tc := range []struct {
		value, output string
		want          []string
	}{
		{"tui-design,frontend-design", "updated keep: ui_pass_skills=\"tui-design,frontend-design\"\n", []string{"tui-design", "frontend-design"}},
		{"", "updated keep: ui_pass_skills=unset\n", nil},
	} {
		code, stdout, stderr := run(t, w.app, "projects", "set", "keep", "--ui-pass-skills", tc.value)
		if code != 0 || stdout != tc.output {
			t.Fatalf("exit %d stdout %q stderr %s", code, stdout, stderr)
		}
		data, err := os.ReadFile(w.regPath)
		if err != nil {
			t.Fatal(err)
		}
		var saved struct {
			Projects []struct {
				UIDoc  string   `json:"ui_doc"`
				Skills []string `json:"ui_pass_skills"`
			}
		}
		if err := json.Unmarshal(data, &saved); err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(saved.Projects[0].Skills, tc.want) || saved.Projects[0].UIDoc != "keep.md" {
			t.Fatalf("saved: %+v", saved)
		}
	}
	for _, bad := range []string{"a,", ",b", " ", "a\nb", "a\x00b"} {
		code, _, stderr := run(t, w.app, "projects", "set", "keep", "--ui-pass-skills", bad)
		if code != 1 || !strings.Contains(stderr, "ui_pass_skills") {
			t.Errorf("%q: exit %d: %s", bad, code, stderr)
		}
	}
}

func TestProjectsSetUIPassSkillsTrimsNames(t *testing.T) {
	w := newWorld(t, stubSource{}, registry.Project{Name: "keep", Path: "/p/keep"})
	code, stdout, stderr := run(t, w.app, "projects", "set", "keep", "--ui-pass-skills", " a, b ")
	if code != 0 || stdout != "updated keep: ui_pass_skills=\"a,b\"\n" {
		t.Fatalf("exit %d stdout %q stderr %s", code, stdout, stderr)
	}
	saved, err := registry.Load(w.regPath)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(saved.Projects[0].UIPassSkills, []string{"a", "b"}) {
		t.Fatalf("saved names: %q", saved.Projects[0].UIPassSkills)
	}
}

// The next two guard the CLI split and trim of --ui-pass-skills (S1709 kept
// them: the daemon test sends the list straight to the handler).
func TestProjectsSetUIPassSkillsBlankPosition(t *testing.T) {
	w := newWorld(t, stubSource{}, registry.Project{Name: "keep", Path: "/p/keep"})
	for _, bad := range []string{"a,,b", "a,"} {
		t.Run(bad, func(t *testing.T) {
			code, _, stderr := run(t, w.app, "projects", "set", "keep", "--ui-pass-skills", bad)
			if code != 1 || !strings.Contains(stderr, `ui_pass_skills: item 2 name "" must not be blank`) {
				t.Fatalf("%q exit %d: %s", bad, code, stderr)
			}
		})
	}
}

func TestProjectsSetUIPassSkillsRejectsControlCharacters(t *testing.T) {
	w := newWorld(t, stubSource{}, registry.Project{Name: "keep", Path: "/p/keep"})
	for _, bad := range []string{"a\r", "a\n", "a\x00"} {
		t.Run(fmt.Sprintf("%q", bad), func(t *testing.T) {
			code, _, stderr := run(t, w.app, "projects", "set", "keep", "--ui-pass-skills", bad)
			if code != 1 || !strings.Contains(stderr, fmt.Sprintf("name %q must not contain NUL, CR or LF", bad)) {
				t.Fatalf("%q exit %d: %s", bad, code, stderr)
			}
		})
	}
}

// ---- projects show (S247, proposed) ----

// showSecret is a vendor_env value in the stubbed wire result. The CLI prints
// the wire result as it receives it, so --json shows it; the real daemon masks
// the values (S192, adj 701). The text never prints a value.
const showSecret = "http://secret-host.example"

var showFixture = daemon.ProjectsShowResult{
	Project: registry.Project{
		Name: "ork", Path: "/p/ork", Adj: true, Push: true, Cap: 2, CheckCommand: "go test ./...",
		VendorEnv: map[string]map[string]string{"claude": {"ANTHROPIC_BASE_URL": showSecret}},
	},
	Global: daemon.SettingsResult{GlobalCap: 3, EffectiveGlobalCap: 3, EffectiveDaemonIdleMinutes: 10, Owner: "jon", FileAnswers: true},
	Slicer: daemon.ShowSlicer{
		Config: json.RawMessage(`{"implement_finish":"done","relay_contract":11}`),
		Matrix: &daemon.ShowMatrix{
			Rows: []daemon.MatrixRow{
				{ID: "r9", Role: "implementer", Agent: "Codex", Vendor: "OpenAI", Model: "gpt-6.1-sol", Reasoning: "medium", Use: "used as codex"},
				{ID: "r6", Role: "gate", Agent: "Claude Code", Use: "used as claude"},
			},
			Rules:    []slicercli.Rule{{ID: "u1", Text: "A reviewer never wrote code."}},
			Revision: "rev-1",
		},
		Errors: []daemon.PartError{},
	},
	Adj: daemon.ShowAdj{Enabled: true, ConfigFile: true},
}

// showApp answers projects.show for project ork with res, and fails the test on
// any other call.
func showApp(t *testing.T, res daemon.ProjectsShowResult, calls *[]any) *App {
	t.Helper()
	return &App{Call: func(_ context.Context, method string, params, result any) error {
		if method != daemon.MethodProjectsShow {
			t.Errorf("unexpected method %s", method)
		}
		if calls != nil {
			*calls = append(*calls, params)
		}
		if p, ok := params.(daemon.ProjectsShowParams); !ok || p.Name != "ork" {
			return &ipc.Error{Code: daemon.CodeNotFound, Message: `no project named "nope"`}
		}
		b, err := json.Marshal(res)
		if err != nil {
			return err
		}
		return json.Unmarshal(b, result)
	}}
}

// showBlock is the lines of the block that starts at the line heading: up to
// the next blank line, with each line's runs of spaces made single.
func showBlock(t *testing.T, stdout, heading string) []string {
	t.Helper()
	lines := strings.Split(stdout, "\n")
	for i, line := range lines {
		if line != heading {
			continue
		}
		var block []string
		for _, l := range lines[i+1:] {
			if l == "" {
				break
			}
			block = append(block, strings.Join(strings.Fields(l), " "))
		}
		return block
	}
	t.Fatalf("no block %q in:\n%s", heading, stdout)
	return nil
}

// S1420 (adj 1014): --ref-bundle repeats, one empty value sends [], and the
// show block has one ref_bundle row per path or ref_bundle unset.
func TestProjectsSetRefBundleFlag(t *testing.T) {
	var sent []daemon.SetProjectParams
	app := &App{Call: func(_ context.Context, method string, params, result any) error {
		if method != daemon.MethodProjectsSet {
			t.Errorf("unexpected method %s", method)
		}
		p := params.(daemon.SetProjectParams)
		sent = append(sent, p)
		var bundle []string
		if p.RefBundle != nil {
			bundle = *p.RefBundle
		}
		b, err := json.Marshal(daemon.SetProjectResult{Project: registry.Project{Name: p.Name, RefBundle: bundle}})
		if err != nil {
			return err
		}
		return json.Unmarshal(b, result)
	}}
	code, stdout, stderr := run(t, app, "projects", "set", "p", "--ref-bundle", "/a/cli_track.py", "--ref-bundle", "/a/errors.py")
	if code != ExitOK || stdout != "updated p: ref_bundle=2 files\n" {
		t.Fatalf("set two: exit %d: %q %q", code, stdout, stderr)
	}
	code, stdout, stderr = run(t, app, "projects", "set", "p", "--ref-bundle", "")
	if code != ExitOK || stdout != "updated p: ref_bundle=unset\n" {
		t.Fatalf("clear: exit %d: %q %q", code, stdout, stderr)
	}
	if len(sent) != 2 || sent[0].RefBundle == nil || !reflect.DeepEqual(*sent[0].RefBundle, []string{"/a/cli_track.py", "/a/errors.py"}) {
		t.Fatalf("sent %+v", sent)
	}
	if sent[1].RefBundle == nil || len(*sent[1].RefBundle) != 0 {
		t.Fatalf("one empty --ref-bundle sent %+v, want []", sent[1].RefBundle)
	}
	if raw, _ := json.Marshal(sent[1]); !strings.Contains(string(raw), `"ref_bundle":[]`) {
		t.Fatalf("wire form %s", raw)
	}

	for _, tc := range []struct {
		name   string
		bundle []string
		want   []string
	}{
		{"set", []string{"/a/cli_track.py", "/a/errors.py"}, []string{"ref_bundle /a/cli_track.py", "ref_bundle /a/errors.py"}},
		{"unset", nil, []string{"ref_bundle unset"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			res := showFixture
			res.Project.RefBundle = tc.bundle
			code, stdout, stderr := run(t, showApp(t, res, nil), "projects", "show", "ork")
			if code != ExitOK || stderr != "" {
				t.Fatalf("exit %d, stderr %q", code, stderr)
			}
			block := showBlock(t, stdout, "ork (projects.json)")
			var got []string
			for _, line := range block {
				if strings.HasPrefix(line, "ref_bundle") {
					got = append(got, line)
				}
			}
			if !reflect.DeepEqual(got, tc.want) {
				t.Errorf("ref_bundle rows %q, want %q", got, tc.want)
			}
		})
	}
}

func TestProjectsShowContractProbe(t *testing.T) {
	for _, tc := range []struct {
		name, probe, want string
	}{
		{"set", "probe relay", "contract_probe probe relay"},
		{"unset", "", "contract_probe unset"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			res := showFixture
			res.Project.ContractProbe = tc.probe
			code, stdout, stderr := run(t, showApp(t, res, nil), "projects", "show", "ork")
			if code != ExitOK || stderr != "" {
				t.Fatalf("exit %d, stderr %q", code, stderr)
			}
			block := showBlock(t, stdout, "ork (projects.json)")
			at := slices.Index(block, "build_command unset")
			if at < 0 || at+1 >= len(block) || block[at+1] != tc.want {
				t.Errorf("want %q immediately after build_command, got %q", tc.want, block)
			}
		})
	}
}

func TestProjectsShowSlicerCheck(t *testing.T) {
	for _, tc := range []struct {
		name, cmd, want string
	}{
		{"set", "PYTHONPATH=src python3 -m slicer check --json", "slicer_check_command PYTHONPATH=src python3 -m slicer check --json"},
		{"unset", "", "slicer_check_command unset"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			res := showFixture
			res.Project.SlicerCheckCommand = tc.cmd
			code, stdout, stderr := run(t, showApp(t, res, nil), "projects", "show", "ork")
			if code != ExitOK || stderr != "" {
				t.Fatalf("exit %d, stderr %q", code, stderr)
			}
			block := showBlock(t, stdout, "ork (projects.json)")
			at := slices.IndexFunc(block, func(l string) bool { return strings.HasPrefix(l, "contract_probe ") })
			if at < 0 || at+1 >= len(block) || block[at+1] != tc.want {
				t.Errorf("want %q immediately after contract_probe, got %q", tc.want, block)
			}
		})
	}
}

func TestProjectsShowTextHasOneBlockPerOwner(t *testing.T) {
	var calls []any
	code, stdout, stderr := run(t, showApp(t, showFixture, &calls), "projects", "show", "ork")
	if code != ExitOK || stderr != "" {
		t.Fatalf("exit %d\nstderr: %s", code, stderr)
	}
	if !reflect.DeepEqual(calls, []any{daemon.ProjectsShowParams{Name: "ork"}}) {
		t.Fatalf("calls %+v", calls)
	}
	at := -1
	lines := strings.Split(stdout, "\n")
	for _, heading := range []string{"ork (projects.json)", "ork (global)", "slicer config", "slicer relay-roles", "adj"} {
		i := slices.Index(lines, heading)
		if i <= at {
			t.Fatalf("heading %q at line %d, after line %d, in:\n%s", heading, i, at, stdout)
		}
		at = i
	}
	for _, want := range []string{
		"r9 implementer Codex gpt-6.1-sol medium  used as codex",
		"r6 gate Claude Code  used as claude",
	} {
		if !slices.Contains(lines, want) {
			t.Errorf("no matrix line %q in:\n%s", want, stdout)
		}
	}
	if strings.Contains(stdout, showSecret) {
		t.Errorf("text prints a vendor_env value:\n%s", stdout)
	}
	for heading, want := range map[string][]string{
		"ork (projects.json)": {"name ork", "path /p/ork", "adj on", "check_command go test ./...", "cap 2", "push on", "vendor_env claude: ANTHROPIC_BASE_URL"},
		"ork (global)":        {"global_cap 3 (effective 3)", "owner jon"},
		"slicer config":       {"implement_finish done", "relay_contract 11"},
		"slicer relay-roles":  {"revision rev-1"},
		"adj":                 {"enabled on", "config_file present"},
	} {
		block := showBlock(t, stdout, heading)
		for _, line := range want {
			if !slices.Contains(block, line) {
				t.Errorf("block %q has no line %q: %q", heading, line, block)
			}
		}
	}
}

func TestProjectsShowTextNamesAPartSlicerCouldNotRead(t *testing.T) {
	res := showFixture
	res.Slicer = daemon.ShowSlicer{Config: json.RawMessage("null"), Errors: []daemon.PartError{
		{Part: "config", Code: "no_slicer", Message: "no .slicer directory"},
		{Part: "matrix", Code: "no_relay_roles", Message: "no relay roles file"},
	}}
	code, stdout, stderr := run(t, showApp(t, res, nil), "projects", "show", "ork")
	if code != ExitOK || stderr != "" {
		t.Fatalf("exit %d\nstderr: %s", code, stderr)
	}
	for heading, want := range map[string]string{
		"slicer config":      "unavailable no .slicer directory (no_slicer)",
		"slicer relay-roles": "unavailable no relay roles file (no_relay_roles)",
	} {
		if block := showBlock(t, stdout, heading); !reflect.DeepEqual(block, []string{want}) {
			t.Errorf("block %q: %q, want %q", heading, block, want)
		}
	}
	if block := showBlock(t, stdout, "adj"); !slices.Contains(block, "enabled on") {
		t.Errorf("adj block: %q", block)
	}
}

func TestProjectsShowTextSaysSlicerHasNoConfigKeys(t *testing.T) {
	res := showFixture
	res.Slicer.Config = json.RawMessage("{}")
	code, stdout, stderr := run(t, showApp(t, res, nil), "projects", "show", "ork")
	if code != ExitOK || stderr != "" {
		t.Fatalf("exit %d\nstderr: %s", code, stderr)
	}
	if block := showBlock(t, stdout, "slicer config"); !reflect.DeepEqual(block, []string{"no keys"}) {
		t.Errorf("block %q, want one no keys line", block)
	}
}

func TestProjectsShowTextPrintsNullConfigValueAsNull(t *testing.T) {
	res := showFixture
	res.Slicer.Config = json.RawMessage(`{"release_target": null, "implement_finish": "done", "empty": ""}`)
	code, stdout, stderr := run(t, showApp(t, res, nil), "projects", "show", "ork")
	if code != ExitOK || stderr != "" {
		t.Fatalf("exit %d\nstderr: %s", code, stderr)
	}
	if block := showBlock(t, stdout, "slicer config"); !reflect.DeepEqual(block, []string{"empty", "implement_finish done", "release_target null"}) {
		t.Errorf("block %q, want the null value printed as null", block)
	}
}

func TestProjectsShowJSONIsTheWireResult(t *testing.T) {
	code, stdout, stderr := run(t, showApp(t, showFixture, nil), "projects", "show", "ork", "--json")
	if code != ExitOK || stderr != "" {
		t.Fatalf("exit %d\nstderr: %s", code, stderr)
	}
	var got, want any
	dec := json.NewDecoder(strings.NewReader(stdout))
	if err := dec.Decode(&got); err != nil {
		t.Fatalf("output is not JSON: %v\n%s", err, stdout)
	}
	if dec.More() {
		t.Fatalf("more than one value:\n%s", stdout)
	}
	b, err := json.Marshal(showFixture)
	if err != nil {
		t.Fatal(err)
	}
	mustJSON(t, string(b), &want)
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %s\nwant the daemon's result %s", stdout, b)
	}
	// The CLI prints the wire result as it receives it, vendor_env included;
	// the daemon is what masks the values (S192, adj 701).
	if !strings.Contains(stdout, showSecret) {
		t.Errorf("--json changed the wire result's vendor_env:\n%s", stdout)
	}
}

func TestProjectsShowUsage(t *testing.T) {
	for _, tc := range []struct {
		name string
		args []string
		code int
		want string
	}{
		{"no name", []string{"projects", "show"}, ExitUsage, "NAME"},
		{"two names", []string{"projects", "show", "ork", "other"}, ExitUsage, "NAME"},
		{"no subcommand", []string{"projects"}, ExitUsage, "show"},
		{"unknown project", []string{"projects", "show", "nope"}, ExitFailure, `no project named "nope"`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var calls []any
			code, stdout, stderr := run(t, showApp(t, showFixture, &calls), tc.args...)
			if code != tc.code || stdout != "" || !strings.Contains(stderr, tc.want) {
				t.Fatalf("exit %d, want %d\nstdout: %q\nstderr: %q", code, tc.code, stdout, stderr)
			}
			if tc.code == ExitUsage && len(calls) != 0 {
				t.Fatalf("a usage error called the daemon: %+v", calls)
			}
		})
	}
}

func TestUsageTextBuildsTheAcceptedSetFromRoles(t *testing.T) {
	if !strings.Contains(usageText, "("+roles.AcceptedContractsPhrase()+") through slicer") {
		t.Fatal("usage does not use accepted phrase")
	}
}

// The daemon refuses a duplicate skill name; no daemon test covers that
// message (registry_test.go checks the validator), so this one stays (S1709).
func TestProjectsSetRefusesDuplicateSkillNames(t *testing.T) {
	w := newWorld(t, stubSource{}, registry.Project{Name: "p", Path: "/p"})
	before, err := os.ReadFile(w.regPath)
	if err != nil {
		t.Fatal(err)
	}
	code, _, stderr := run(t, w.app, "projects", "set", "p", "--ui-pass-skills", "a,a")
	if code != 1 || !strings.Contains(stderr, `name "a" is listed twice (items 1 and 2)`) {
		t.Errorf("duplicate exit %d: %s", code, stderr)
	}
	after, err := os.ReadFile(w.regPath)
	if err != nil {
		t.Fatal(err)
	}
	if string(before) != string(after) {
		t.Error("duplicate request changed registry")
	}
}

func TestDoctorContractFailLineNamesTheSetOnce(t *testing.T) {
	for _, tc := range []struct {
		line, want string
		invalid    bool
	}{
		{"Contract: relay v9", "[FAIL] contract  ork accepts relay v12 or v13 and slicer prints v9", false},
		{"Contract: relay v12", `[FAIL] contract  accepts v12 or v13, slicer prints "Contract: relay v12": relay conformance missing finding_kinds`, true},
		{"something else entirely", "[FAIL] contract  accepts v12 or v13, slicer prints \"Contract: something else entirely\": the first line of `slicer ai relay` is not a contract line", false},
	} {
		t.Run(tc.line+fmt.Sprint(tc.invalid), func(t *testing.T) {
			var lead []clitest.Route
			if tc.invalid {
				raw, err := os.ReadFile(recordedSlicer("relay-v12.json"))
				if err != nil {
					t.Fatal(err)
				}
				lead = []clitest.Route{{Tool: "slicer", Args: []string{"ai", "relay", "--json"}, Prefix: true, Stdout: strings.ReplaceAll(string(raw), `"key": "finding_kinds"`, `"key": "missing"`)}}
			}
			app, _, _ := doctorAppLead(t, lead, tc.line)
			code, out, _ := run(t, app, "doctor")
			if code != 1 || !strings.Contains(out, tc.want+"\n") {
				t.Errorf("exit %d, want line %q:\n%s", code, tc.want, out)
			}
			_, raw, _ := run(t, app, "doctor", "--json")
			var d doctorOut
			mustJSON(t, raw, &d)
			found := "Contract: " + strings.TrimPrefix(tc.line, "Contract: ")
			_, wantErr := roles.CheckContractLine(found)
			wantError := "relay conformance missing finding_kinds"
			if !tc.invalid {
				wantError = wantErr.Error()
			}
			if d.Contract.Found != found || d.Contract.Error != wantError {
				t.Errorf("JSON contract changed: %+v", d.Contract)
			}
		})
	}
}

func TestDoctorSkipsTheContractCheckOfAMissingProject(t *testing.T) {
	for _, file := range []bool{false, true} {
		t.Run(fmt.Sprint(file), func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "project")
			if file {
				if err := os.WriteFile(path, nil, 0o644); err != nil {
					t.Fatal(err)
				}
			}
			app, fake, _ := pinWorld(t, nil, registry.Project{Name: "p", Path: path})
			_, raw, _ := run(t, app, "doctor", "--json")
			var d DoctorReport
			mustJSON(t, raw, &d)
			if len(d.Contract.Projects) != 0 {
				t.Errorf("contract checked invalid path: %+v", d.Contract.Projects)
			}
			for _, c := range fake.CallsTo("slicer") {
				if reflect.DeepEqual(c.Args, []string{"ai", "relay", "--json", "--root", path}) {
					t.Error("slicer asked for invalid project root")
				}
			}
			want := "path: does not exist"
			if file {
				want = "path: not a directory"
			}
			if len(d.Projects) != 1 || strings.Join(d.Projects[0].Findings, " ") != want {
				t.Errorf("missing path finding: %+v", d.Projects)
			}
		})
	}
}

func TestStatusShowsShapeRetry(t *testing.T) {
	app := &App{Call: func(_ context.Context, _ string, _, result any) error {
		return json.Unmarshal([]byte(`{"projects":[{"name":"p","engine_runs":[{"id":"r1","item":"S275","state":"implement","shape_retry":true}]}]}`), result)
	}}
	code, stdout, stderr := run(t, app, "status")
	if code != 0 || !strings.Contains(stdout, "r1 S275 implement (shape retry)") {
		t.Fatalf("shape retry missing: code %d stdout=%s stderr=%s", code, stdout, stderr)
	}
}

func TestProjectsSetUIPassRows(t *testing.T) {
	w := newWorld(t, stubSource{}, registry.Project{Name: "keep", Path: "/p/keep"})
	for _, tc := range []struct{ value, output string }{
		{"r36,r14", "updated keep: ui_pass_rows=\"r36,r14\"\n"},
		{" r36 , r14 ", "updated keep: ui_pass_rows=\"r36,r14\"\n"},
		{"", "updated keep: ui_pass_rows=unset\n"},
	} {
		code, stdout, stderr := run(t, w.app, "projects", "set", "keep", "--ui-pass-rows", tc.value)
		if code != 0 || stdout != tc.output {
			t.Fatalf("%q: exit %d stdout %q stderr %s", tc.value, code, stdout, stderr)
		}
		saved, err := registry.Load(w.regPath)
		if err != nil {
			t.Fatal(err)
		}
		want := []string(nil)
		if tc.value != "" {
			want = []string{"r36", "r14"}
		}
		if !reflect.DeepEqual(saved.Projects[0].UIPassRows, want) {
			t.Errorf("saved rows %v, want %v", saved.Projects[0].UIPassRows, want)
		}
	}
	// A trailing comma is a blank item from the CLI split; the daemon decides
	// the other bad row lists (daemon TestProjectsSetRowLists).
	code, _, stderr := run(t, w.app, "projects", "set", "keep", "--ui-pass-rows", "r36,")
	if code != 1 || !strings.Contains(stderr, "ui_pass_rows") {
		t.Errorf("r36,: exit %d: %s", code, stderr)
	}
}

// --feedback-for stores the slugs of the tools, in order and without
// duplicates, clears with ”, refuses a bad name and a slug another project
// already claims, and projects show prints the row (S1763, *proposed*).
func TestProjectsSetFeedbackFor(t *testing.T) {
	w := newWorld(t, stubSource{},
		registry.Project{Name: "slicer", Path: "/p/slicer"},
		registry.Project{Name: "slicer-go", Path: "/p/slicer-go"},
		registry.Project{Name: "other", Path: "/p/other"})
	saved := func(i int) []string {
		t.Helper()
		f, err := registry.Load(w.regPath)
		if err != nil {
			t.Fatal(err)
		}
		return f.Projects[i].FeedbackFor
	}
	code, stdout, stderr := run(t, w.app, "projects", "set", "slicer-go", "--feedback-for", " Slicer , some_cli,slicer")
	if code != 0 || stdout != "updated slicer-go: feedback_for=\"slicer,some-cli\"\n" {
		t.Fatalf("set: exit %d stdout %q stderr %s", code, stdout, stderr)
	}
	if want := []string{"slicer", "some-cli"}; !reflect.DeepEqual(saved(1), want) {
		t.Fatalf("saved %v, want %v", saved(1), want)
	}
	code, stdout, stderr = run(t, w.app, "projects", "show", "slicer-go")
	if code != 0 || !strings.Contains(strings.Join(strings.Fields(stdout), " "), "spec_check_rows unset feedback_for slicer,some-cli ui_pass_rows") {
		t.Fatalf("show: exit %d stdout %q stderr %s", code, stdout, stderr)
	}
	// Another project may not claim a slug that slicer-go holds.
	code, _, stderr = run(t, w.app, "projects", "set", "other", "--feedback-for", "some-cli")
	if code != 1 || !strings.Contains(stderr, "slicer-go") {
		t.Errorf("a claimed slug: exit %d: %s", code, stderr)
	}
	if got := saved(2); got != nil {
		t.Errorf("a refused claim saved %v", got)
	}
	// The owner may set its own list again.
	if code, _, stderr = run(t, w.app, "projects", "set", "slicer-go", "--feedback-for", "slicer"); code != 0 {
		t.Errorf("reset: exit %d: %s", code, stderr)
	}
	for _, bad := range []string{"a b", "a|b", "a,,b", "a\x01b"} {
		code, _, stderr := run(t, w.app, "projects", "set", "slicer-go", "--feedback-for", bad)
		if code != 1 || !strings.Contains(stderr, "feedback_for") {
			t.Errorf("%q: exit %d: %s", bad, code, stderr)
		}
	}
	if want := []string{"slicer"}; !reflect.DeepEqual(saved(1), want) {
		t.Fatalf("a refused name changed the list: %v", saved(1))
	}
	code, stdout, stderr = run(t, w.app, "projects", "set", "slicer-go", "--feedback-for", "")
	if code != 0 || stdout != "updated slicer-go: feedback_for=unset\n" || saved(1) != nil {
		t.Fatalf("clear: exit %d stdout %q stderr %s saved %v", code, stdout, stderr, saved(1))
	}
}

func TestProjectsSetSpecCheckRows(t *testing.T) {
	w := newWorld(t, stubSource{}, registry.Project{Name: "keep", Path: "/p/keep", UIDoc: "keep.md"})
	for _, tc := range []struct {
		value, output string
		want          []string
	}{
		{"r16,r24", "updated keep: spec_check_rows=\"r16,r24\"\n", []string{"r16", "r24"}},
		{" r16 , r24 ", "updated keep: spec_check_rows=\"r16,r24\"\n", []string{"r16", "r24"}},
		{"", "updated keep: spec_check_rows=unset\n", nil},
	} {
		code, stdout, stderr := run(t, w.app, "projects", "set", "keep", "--spec-check-rows", tc.value)
		if code != 0 || stdout != tc.output {
			t.Fatalf("%q: exit %d stdout %q stderr %s", tc.value, code, stdout, stderr)
		}
		saved, err := registry.Load(w.regPath)
		if err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(saved.Projects[0].SpecCheckRows, tc.want) || saved.Projects[0].UIDoc != "keep.md" {
			t.Fatalf("saved: %+v", saved.Projects[0])
		}
	}
	// A trailing comma is a blank item from the CLI split; the daemon decides
	// the other bad row lists (daemon TestProjectsSetRowLists).
	code, _, stderr := run(t, w.app, "projects", "set", "keep", "--spec-check-rows", "r16,")
	if code != 1 || !strings.Contains(stderr, "spec_check_rows") {
		t.Errorf("r16,: exit %d: %s", code, stderr)
	}
}

// --spec-check-rows has its own clause in the usage, so the parenthetical about
// the chains cannot read as describing --ui-pass-skills.
func TestUsageGivesSpecCheckRowsItsOwnClause(t *testing.T) {
	flat := strings.Join(strings.Fields(usageText), " ")
	for _, want := range []string{
		"--ui-pass-skills takes one comma-separated value; --spec-check-rows lists the matrix rows the spec check runs on, in order, as r16,r24 (a listed row leaves every run's reviewer and gate chains);",
	} {
		if !strings.Contains(flat, want) {
			t.Errorf("usage lacks %q", want)
		}
	}
}

func TestProjectsSetAllowAdds(t *testing.T) {
	keep := registry.Project{Name: "keep", Path: "/p/keep", Permissions: map[string]registry.Permission{"implementer": {Allow: []string{"Read", "Bash(go test*)"}}}}
	w := newWorld(t, stubSource{}, keep)
	list := func() []string {
		t.Helper()
		f, err := registry.Load(w.regPath)
		if err != nil {
			t.Fatal(err)
		}
		return f.Projects[0].Permissions["implementer"].Allow
	}
	code, stdout, stderr := run(t, w.app, "projects", "set", "keep", "--allow", "implementer=Edit")
	if code != 0 || stdout != "updated keep: permissions=implementer: 1 pattern added, 0 already listed\n" || !reflect.DeepEqual(list(), []string{"Read", "Bash(go test*)", "Edit"}) {
		t.Fatalf("add: exit %d: %q %q, list %q", code, stdout, stderr, list())
	}
	// The same call again adds nothing.
	code, stdout, _ = run(t, w.app, "projects", "set", "keep", "--allow", "implementer=Edit")
	if code != 0 || stdout != "updated keep: permissions=implementer: 0 patterns added, 1 already listed\n" || len(list()) != 3 {
		t.Fatalf("repeat: exit %d: %q, list %q", code, stdout, list())
	}
	code, stdout, stderr = run(t, w.app, "projects", "set", "keep", "--replace-allow", "--allow", "implementer=Edit")
	if code != 0 || stdout != "updated keep: permissions=implementer:1 pattern\n" || !reflect.DeepEqual(list(), []string{"Edit"}) {
		t.Fatalf("replace: exit %d: %q %q, list %q", code, stdout, stderr, list())
	}
	code, _, stderr = run(t, w.app, "projects", "set", "keep", "--replace-allow", "--cap", "2")
	if code != ExitUsage || !strings.Contains(stderr, "--replace-allow needs --allow") {
		t.Fatalf("--replace-allow alone: exit %d: %q", code, stderr)
	}
	code, _, stderr = run(t, w.app, "projects", "set", "keep", "--replace-allow", "--allow", "implementer=Read", "--preset", "go")
	if code != ExitUsage || !strings.Contains(stderr, "--preset and --replace-allow both set implementer") {
		t.Fatalf("--preset with --replace-allow: exit %d: %q", code, stderr)
	}
	if !reflect.DeepEqual(list(), []string{"Edit"}) {
		t.Fatalf("a usage error changed the registry: %q", list())
	}
}

func TestProjectsSetAllowSummaryAndJSON(t *testing.T) {
	const reply = `{"project":{"name":"keep","path":"/p/keep","adj":false,"permissions":{"implementer":["B","A"]}},"added":{"implementer":["A"]},"already_listed":{"implementer":["B"]}}`
	for _, jsonMode := range []bool{false, true} {
		t.Run(fmt.Sprint(jsonMode), func(t *testing.T) {
			a := &App{Call: func(ctx context.Context, method string, params, result any) error {
				return json.Unmarshal([]byte(reply), result)
			}}
			args := []string{"projects", "set", "keep", "--allow", "implementer=A", "--allow", "implementer=B"}
			if jsonMode {
				args = append(args, "--json")
			}
			code, stdout, stderr := run(t, a, args...)
			if code != 0 {
				t.Fatalf("exit %d: %s", code, stderr)
			}
			if !jsonMode {
				if stdout != "updated keep: permissions=implementer: 1 pattern added, 1 already listed\n" {
					t.Fatalf("summary: %q", stdout)
				}
			} else {
				var got, want any
				mustJSON(t, stdout, &got)
				mustJSON(t, reply, &want)
				if !reflect.DeepEqual(got, want) {
					t.Fatalf("JSON: %s", stdout)
				}
			}
		})
	}
}

func TestOnlyAnswerAndRetryWaitSetWaitQueued(t *testing.T) {
	for _, command := range []string{"answer", "retry"} {
		for _, wait := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s/%v", command, wait), func(t *testing.T) {
				a := &App{Call: func(ctx context.Context, method string, params, result any) error {
					b, err := json.Marshal(params)
					if err != nil {
						return err
					}
					var got struct {
						WaitQueued bool `json:"wait_queued"`
						NoWait     bool `json:"no_wait"`
					}
					if err := json.Unmarshal(b, &got); err != nil {
						return err
					}
					if got.WaitQueued != wait || got.NoWait == wait {
						t.Errorf("%s wait=%v: %s", method, wait, b)
					}
					return nil
				}}
				args := []string{command, "r1"}
				if command == "answer" {
					args = append(args, "yes")
				}
				if wait {
					args = append(args, "--wait")
				}
				if code, _, stderr := run(t, a, args...); code != 0 {
					t.Fatalf("exit %d: %s", code, stderr)
				}
			})
		}
	}
}

func TestProjectsSetPresetFlag(t *testing.T) {
	w := newWorld(t, stubSource{}, registry.Project{Name: "slicer", Path: "/p/slicer"})
	const check = "python3 -m unittest discover -s tests -t tests"
	code, stdout, stderr := run(t, w.app, "projects", "set", "slicer", "--check", check, "--preset", "python")
	want := `updated slicer: check_command="` + check + `", permissions=implementer:30 patterns (preset python)` + "\n"
	if code != 0 || stdout != want {
		t.Fatalf("exit %d\nstdout: %q\nwant:   %q\nstderr: %q", code, stdout, want, stderr)
	}
	f, _ := registry.Load(w.regPath)
	wantList, _ := engine.ImplementerPreset("python", check)
	if f.Projects[0].CheckCommand != check || !reflect.DeepEqual(f.Projects[0].Permissions["implementer"].Allow, wantList) {
		t.Fatalf("saved: %+v", f.Projects[0])
	}
	// --allow after the preset adds to it.
	code, stdout, _ = run(t, w.app, "projects", "set", "slicer", "--preset", "python", "--allow", "implementer=Bash(make *)")
	if code != 0 || stdout != "updated slicer: permissions=implementer: 1 pattern added, 0 already listed (preset python)\n" {
		t.Fatalf("preset and allow: exit %d: %q", code, stdout)
	}
	for _, args := range [][]string{
		{"--preset", "python", "--permission", "implementer=read-only"},
		{"--preset", "python", "--permission", "implementer="},
	} {
		code, _, stderr = run(t, w.app, append([]string{"projects", "set", "slicer"}, args...)...)
		if code != ExitUsage || !strings.Contains(stderr, "--preset and --permission both set implementer") {
			t.Errorf("%v: exit %d: %q", args, code, stderr)
		}
	}
}

// S346 (*proposed*; adj 479): ork retry RUN --allow PATTERN.

func TestRetryAllowSendsEachPattern(t *testing.T) {
	calls, code, _, stderr := ownerCalls(t, "retry", "r1", "--allow", "Bash(git mv*)", "--allow", "Bash(git rm *)")
	if want := `run.retry {"run":"r1","allow":["Bash(git mv*)","Bash(git rm *)"],"no_wait":true}`; code != ExitOK || len(calls) != 1 || calls[0] != want {
		t.Errorf("retry --allow: code %d, stderr %q, calls %q, want %q", code, stderr, calls, want)
	}
	// Only retry takes it.
	if calls, code, _, _ := ownerCalls(t, "answer", "r1", "text", "--allow", "Bash(git mv*)"); code != ExitUsage || len(calls) != 0 {
		t.Errorf("answer --allow: code %d, calls %q, want a usage error", code, calls)
	}
}

func TestRetryImplementerFlag(t *testing.T) {
	calls, code, _, stderr := ownerCalls(t, "retry", "r1", "--implementer", "claude:sonnet:high")
	want := `run.retry {"run":"r1","no_wait":true,"implementer":[{"vendor":"claude","model":"sonnet","effort":"high"}]}`
	if code != ExitOK || len(calls) != 1 || calls[0] != want {
		t.Fatalf("retry --implementer: code %d, stderr %q, calls %q, want %q", code, stderr, calls, want)
	}
	calls, code, _, stderr = ownerCalls(t, "retry", "r1", "--implementer", "bad")
	if code != ExitUsage || len(calls) != 0 || !strings.Contains(stderr, "--implementer requires VENDOR:MODEL:EFFORT") {
		t.Fatalf("bad implementer: code %d, calls %q, stderr %q", code, calls, stderr)
	}
}

func TestDismissAndRetryUsageExplainActions(t *testing.T) {
	if !strings.Contains(usageText, "clear a stopped run from Needs you") {
		t.Error("dismiss purpose missing from usage")
	}
	if !strings.Contains(usageText, "--implementer replaces the implementer chain") {
		t.Error("retry implementer explanation missing from usage")
	}
}

func TestRetryImplementerLocalWarning(t *testing.T) {
	_, code, stdout, stderr := ownerCalls(t, "retry", "r1", "--implementer", "claude-local:sonnet:high")
	if code != ExitOK || !strings.Contains(stdout+stderr, "implementer chain has only local rows") {
		t.Fatalf("local retry: code %d, stdout %q, stderr %q", code, stdout, stderr)
	}
}

// S1589 (adj 1072): settings set --dashboard-artifact stores the slug, prints
// it and settings show prints it; a bad slug is a usage error before any
// daemon call.
func TestSettingsSetDashboardArtifact(t *testing.T) {
	const slug = "0da1130e-cad2-468f-a6fc-5a1b6472695f"
	w := newWorld(t, stubSource{}, registry.Project{Name: "keep", Path: "/p/keep"})
	starts := w.starts.Load()
	code, _, stderr := run(t, w.app, "settings", "set", "--dashboard-artifact", "not-a-slug")
	if code != ExitUsage || !strings.Contains(stderr, "settings set: --dashboard-artifact: ") {
		t.Fatalf("a bad slug: exit %d: %q", code, stderr)
	}
	if w.starts.Load() != starts {
		t.Fatal("a bad slug started the daemon")
	}

	code, stdout, stderr := run(t, w.app, "settings", "set", "--dashboard-artifact", slug)
	if code != ExitOK || stdout != "updated settings: dashboard_artifact="+slug+"\n" {
		t.Fatalf("set: exit %d\nstdout: %q\nstderr: %q", code, stdout, stderr)
	}
	if saved, err := registry.Load(w.regPath); err != nil || saved.DashboardArtifact != slug {
		t.Fatalf("saved: %+v, %v", saved, err)
	}
	code, stdout, _ = run(t, w.app, "settings", "show")
	if code != ExitOK || !strings.Contains(stdout, "file_answers=on\ndashboard_artifact="+slug+"\n") {
		t.Fatalf("show: exit %d: %q", code, stdout)
	}
	code, stdout, _ = run(t, w.app, "settings", "set", "--dashboard-artifact", "")
	if code != ExitOK || stdout != "updated settings: dashboard_artifact=unset\n" {
		t.Fatalf("clear: exit %d: %q", code, stdout)
	}
	code, stdout, _ = run(t, w.app, "settings", "show")
	if code != ExitOK || !strings.Contains(stdout, "file_answers=on\ndashboard_artifact=unset\n") {
		t.Fatalf("show after clear: exit %d: %q", code, stdout)
	}
}

// S1589 (adj 1072): projects set --report-artifact sends the field and prints
// it, projects show has a report_artifact row after help_command, and a bad
// slug is a usage error with no call.
func TestProjectsSetReportArtifact(t *testing.T) {
	const slug = "777070bd-5fa2-424d-aafc-b79ec2a6210d"
	var sent []daemon.SetProjectParams
	app := &App{Call: func(_ context.Context, method string, params, result any) error {
		if method != daemon.MethodProjectsSet {
			t.Errorf("unexpected method %s", method)
		}
		p := params.(daemon.SetProjectParams)
		sent = append(sent, p)
		proj := registry.Project{Name: p.Name}
		if p.ReportArtifact != nil {
			proj.ReportArtifact = *p.ReportArtifact
		}
		b, err := json.Marshal(daemon.SetProjectResult{Project: proj})
		if err != nil {
			return err
		}
		return json.Unmarshal(b, result)
	}}
	code, _, stderr := run(t, app, "projects", "set", "p", "--report-artifact", "not-a-slug")
	if code != ExitUsage || !strings.Contains(stderr, "projects set: --report-artifact: ") || len(sent) != 0 {
		t.Fatalf("a bad slug: exit %d, %d calls: %q", code, len(sent), stderr)
	}
	code, stdout, stderr := run(t, app, "projects", "set", "p", "--report-artifact", slug)
	if code != ExitOK || stdout != "updated p: report_artifact="+slug+"\n" {
		t.Fatalf("set: exit %d: %q %q", code, stdout, stderr)
	}
	code, stdout, stderr = run(t, app, "projects", "set", "p", "--report-artifact", "")
	if code != ExitOK || stdout != "updated p: report_artifact=unset\n" {
		t.Fatalf("clear: exit %d: %q %q", code, stdout, stderr)
	}
	if len(sent) != 2 || sent[0].ReportArtifact == nil || *sent[0].ReportArtifact != slug || sent[1].ReportArtifact == nil || *sent[1].ReportArtifact != "" {
		t.Fatalf("sent %+v", sent)
	}
	code, _, stderr = run(t, app, "projects", "set", "p")
	if code != ExitUsage || !strings.Contains(stderr, "--report-artifact") {
		t.Fatalf("no field flag: exit %d: %q", code, stderr)
	}

	for _, tc := range []struct{ name, value, want string }{
		{"set", slug, "report_artifact " + slug},
		{"unset", "", "report_artifact unset"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			res := showFixture
			res.Project.ReportArtifact = tc.value
			code, stdout, stderr := run(t, showApp(t, res, nil), "projects", "show", "ork")
			if code != ExitOK || stderr != "" {
				t.Fatalf("exit %d, stderr %q", code, stderr)
			}
			block := showBlock(t, stdout, "ork (projects.json)")
			at := slices.IndexFunc(block, func(l string) bool { return strings.HasPrefix(l, "help_command") })
			if at < 0 || at+1 >= len(block) || block[at+1] != tc.want {
				t.Errorf("want %q immediately after help_command, got %q", tc.want, block)
			}
		})
	}
}

// S1589 (adj 1063): the usage text names ork dashboard publish and both flags.
func TestDashboardPublishUsageText(t *testing.T) {
	for _, tc := range []struct {
		args []string
		want []string
	}{
		{[]string{"help", "dashboard"}, []string{"ork dashboard publish [--out DIR]", "write publish.json"}},
		{[]string{"dashboard", "publish", "--help"}, []string{"ork dashboard publish [--out DIR]"}},
		{[]string{"help", "settings"}, []string{
			"[--dashboard-artifact SLUG]",
			"[--local-slot-cap N]",
			"show global_cap, local_slot_cap and",
			"stored and effective, dashboard_artifact and vendor_out_minutes",
			"[--vendor-out-minutes VENDOR=N]...",
			"change them; --local-slot-cap is the most local rounds at once (default 2); SLUG is the artifact of the published all-projects page; VENDOR=N sets how many minutes an automatic out mark of that vendor lasts (default 60, codex 120); 0 or an empty SLUG clears one; allowed while runs are unfinished",
		}},
		{[]string{"help", "projects"}, []string{"[--report-artifact SLUG]"}},
	} {
		code, out, stderr := run(t, &App{}, tc.args...)
		// The usage text wraps, so match with the line breaks collapsed.
		flat := strings.Join(strings.Fields(out), " ")
		for _, line := range strings.Split(out, "\n") {
			if len(line) > 80 {
				t.Errorf("%v: line over 80 columns: %q", tc.args, line)
			}
		}
		for _, want := range tc.want {
			if code != ExitOK || !strings.Contains(flat, want) {
				t.Errorf("%v: exit %d, stderr %q, output lacks %q:\n%s", tc.args, code, stderr, want, out)
			}
		}
	}
}

func TestRetryAllowRefusesABadPattern(t *testing.T) {
	for name, pattern := range map[string]string{"empty": "", "blank": "  ", "newline": "Bash(git mv*)\nRead", "NUL": "Bash(git\x00 mv*)"} {
		calls, code, _, stderr := ownerCalls(t, "retry", "r1", "--allow", pattern)
		if code != ExitUsage || len(calls) != 0 || !strings.Contains(stderr, "--allow") {
			t.Errorf("%s pattern: code %d, calls %q, stderr %q, want a usage error naming --allow and no call", name, code, calls, stderr)
		}
	}
	// One bad pattern among good ones sends nothing.
	if calls, code, _, _ := ownerCalls(t, "retry", "r1", "--allow", "Bash(git mv*)", "--allow", ""); code != ExitUsage || len(calls) != 0 {
		t.Errorf("a bad pattern after a good one: code %d, calls %q", code, calls)
	}
}
