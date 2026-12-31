// SPDX-License-Identifier: GPL-3.0-or-later

package daemon

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/squalor-xyz/ork/internal/adjcli"
	"github.com/squalor-xyz/ork/internal/clitest"
	"github.com/squalor-xyz/ork/internal/engine"
	"github.com/squalor-xyz/ork/internal/ipc"
	"github.com/squalor-xyz/ork/internal/registry"
	"github.com/squalor-xyz/ork/internal/runrec"
	"github.com/squalor-xyz/ork/internal/slicercli"
	"github.com/squalor-xyz/ork/internal/source"
)

type roundRunner func(context.Context, engine.Request) (engine.Result, error)

func TestPlanWhoseSpecCheckRowsTakeEveryReviewerRowIsRefused(t *testing.T) {
	for _, tc := range []struct {
		name    string
		setting bool
		rule    string
		want    []string
		notWant []string
	}{
		{name: "setting only", setting: true, want: []string{"spec_check_rows", "r16", "ork projects set p --spec-check-rows"}},
		{name: "draft rule only", rule: "Spec draft row (r16)", want: []string{"Spec draft row", "r16", "slicer relay-roles rule-edit"}, notWant: []string{"spec_check_rows"}},
		{name: "both", setting: true, rule: "Spec draft row (r16)", want: []string{"spec_check_rows", "Spec draft row", "r16", "ork projects set p --spec-check-rows", "slicer relay-roles rule-edit"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			show := `{"rows":[],"rules":[]}`
			if tc.rule != "" {
				show = `{"rows":[],"rules":[{"id":"u1","text":` + strconv.Quote(tc.rule) + `}]}`
			}
			d, _, _ := runDaemon(t, nil,
				clitest.Route{Tool: "slicer", Args: []string{"relay-roles", "show"}, Prefix: true, Stdout: show},
				clitest.Route{Tool: "slicer", Args: []string{"relay-roles", "recommend"}, Prefix: true, Stdout: `{"roles":[{"role":"implementer","row":{"agent":"Claude Code","model":"sonnet"}},{"role":"reviewer","row":{"id":"r16","agent":"Claude Code","model":"opus"}}]}`})
			if tc.setting {
				setSpecCheckRows(t, d, "r16")
			}
			_, err := d.planRun(context.Background(), RunParams{Project: "p", Item: "S1"})
			var wire *ipc.Error
			if !errors.As(err, &wire) {
				t.Fatalf("plan error %T: %v, want ipc refusal", err, err)
			}
			if wire.Code != CodeRefused {
				t.Errorf("code %q, want refused", wire.Code)
			}
			for _, want := range tc.want {
				if !strings.Contains(wire.Message, want) {
					t.Errorf("refusal lacks %q: %s", want, wire.Message)
				}
			}
			for _, not := range tc.notWant {
				if strings.Contains(wire.Message, not) {
					t.Errorf("refusal unexpectedly contains %q: %s", not, wire.Message)
				}
			}
		})
	}
}

func TestAnswerWaitOnAQueuedResume(t *testing.T) {
	for _, method := range []string{MethodRunAnswer, MethodRunRetry} {
		t.Run(method, func(t *testing.T) {
			w := newWaveRig(t, 0, 1)
			pending := questionPause()
			if method == MethodRunRetry {
				pending = errorPause()
			}
			w.mkPaused(t, "s1", "S1", pending, nil)
			if err := w.d.recoverRuns(context.Background()); err != nil {
				t.Fatal(err)
			}
			w.start(t, "S2")
			w.expectStart(t, "S2")
			// Decode independently of the new Go field so the baseline compiles.
			var action RunAction
			if err := json.Unmarshal([]byte(`{"run":"s1","text":"use stdlib","wait_queued":true}`), &action); err != nil {
				t.Fatal(err)
			}
			ctx, cancel := context.WithTimeout(context.Background(), testWait)
			defer cancel()
			out := make(chan callResult, 1)
			go func() {
				rep, err := w.d.ownerRunReply(ctx, method, action)
				out <- callResult{rep: ownerReply{Record: rep.Record, Message: rep.Message}, err: err}
			}()
			waitFor(t, "stored resume", func() bool { return w.record(t, "s1").Resume != nil })
			select {
			case res := <-out:
				t.Fatalf("reply before a slot freed: %+v %v", res.rep, res.err)
			case <-time.After(100 * time.Millisecond):
			}
			w.free <- struct{}{}
			w.expectStart(t, "S1")
			select {
			case res := <-out:
				t.Fatalf("reply before resumed role rested: %+v %v", res.rep, res.err)
			case <-time.After(100 * time.Millisecond):
			}
			w.free <- struct{}{}
			res := waitReply(t, out, "queued resume")
			if res.err != nil || res.rep.State != runrec.StateStopped || res.rep.Resume != nil {
				t.Fatalf("rest reply: %+v %v", res.rep, res.err)
			}
		})
	}
}

func TestStopDuringAnAnsweredRoundKeepsTheFilingNotice(t *testing.T) {
	gate := &roleGate{started: make(chan struct{}, 8), release: make(chan struct{})}
	d, _, id := adjAnswerRunGated(t, gate, `{"result":"not found"}`, false)
	t.Cleanup(gate.open)
	b, _ := json.Marshal(RunAction{Run: id, Text: "use stdlib", Adj: true, By: "owner"})
	out := startCall(d, MethodRunAnswer, string(b))
	select {
	case <-gate.started:
	case <-time.After(testWait):
		t.Fatal("answered round did not start")
	}
	stop := waitReply(t, stopAsync(d, id), "stop")
	if stop.err != nil {
		t.Fatal(stop.err)
	}
	res := waitReply(t, out, "answer")
	want := "run " + id + " was stopped; answer filed in adj as #42"
	if res.err != nil || res.rep.Message != want {
		t.Fatalf("answer reply: message %q, err %v; want %q", res.rep.Message, res.err, want)
	}
}

func TestQueuedWaitEndsWhenTheManagerCloses(t *testing.T) {
	w := newWaveRig(t, 0, 1)
	w.mkPaused(t, "s1", "S1", questionPause(), nil)
	if err := w.d.recoverRuns(context.Background()); err != nil {
		t.Fatal(err)
	}
	w.start(t, "S2")
	w.expectStart(t, "S2")
	ctx, cancel := context.WithTimeout(context.Background(), testWait)
	defer cancel()
	out := make(chan error, 1)
	go func() {
		_, err := w.d.ownerRunReply(ctx, MethodRunAnswer, RunAction{Run: "s1", Text: "yes", WaitQueued: true})
		out <- err
	}()
	waitFor(t, "stored resume", func() bool { return w.record(t, "s1").Resume != nil })
	w.d.closeRuns()
	select {
	case err := <-out:
		if err == nil || err.Error() != "run manager is closed" {
			t.Fatalf("close reply: %v", err)
		}
	case <-time.After(200 * time.Millisecond):
		t.Fatal("manager close left the queued waiter blocked")
	}
}

func TestStopDuringAQueuedAnsweredRoundKeepsTheFilingNotice(t *testing.T) {
	w := newWaveRigRoutes(t, 0, 1,
		clitest.Route{Tool: "adj", Args: []string{"check"}, Prefix: true, Stdout: `{"result":"not found"}`},
		clitest.Route{Tool: "adj", Args: []string{"ask"}, Prefix: true, Stdout: "42\n"},
		clitest.Route{Tool: "adj", Args: []string{"decide"}, Prefix: true, Stdout: "42\n"})
	w.d.runs.deps.Adj = adjcli.Client{Bin: w.fake.Bin("adj")}
	pending := questionPause()
	pending.Key = "storage.engine"
	w.mkPaused(t, "s1", "S1", pending, nil)
	if err := w.d.recoverRuns(context.Background()); err != nil {
		t.Fatal(err)
	}
	w.start(t, "S2")
	w.expectStart(t, "S2")
	out := startCall(w.d, MethodRunAnswer, `{"run":"s1","text":"use stdlib","adj":true,"by":"owner","wait_queued":true}`)
	waitFor(t, "stored answer", func() bool { return w.record(t, "s1").Resume != nil })
	w.free <- struct{}{}
	w.expectStart(t, "S1")
	if stop := waitReply(t, stopAsync(w.d, "s1"), "stop"); stop.err != nil {
		t.Fatal(stop.err)
	}
	res := waitReply(t, out, "queued answer")
	if res.err != nil || res.rep.Message != "run s1 was stopped; answer filed in adj as #42" {
		t.Fatalf("queued answer reply: message %q, err %v", res.rep.Message, res.err)
	}
}

func TestWaitingAnswerFilingOutlivesTheRequest(t *testing.T) {
	d, store, id, _ := fullProjectRig(t)
	started, open := gateAdj(t, d, store, id)
	// Hold decide after ask succeeded: disconnecting must not leave an open key.
	bin := d.runs.deps.Adj.Bin
	dir := filepath.Dir(bin)
	script := fmt.Sprintf("#!/bin/sh\nif [ \"$1\" = decide ]; then\n: > %q\nwhile [ ! -e %q ]; do sleep 0.01; done\nfi\nexec %q \"$@\"\n", filepath.Join(dir, "started"), filepath.Join(dir, "open"), lastFake.Bin("adj"))
	if err := os.WriteFile(bin, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	out := make(chan callResult, 1)
	go func() {
		rep, err := d.ownerRunReply(ctx, MethodRunAnswer, RunAction{Run: id, Text: "use stdlib", Adj: true, By: "owner", NoWait: true})
		out <- callResult{rep: ownerReply{Record: rep.Record, Message: rep.Message}, err: err}
	}()
	started()
	cancel()
	open()
	res := waitReply(t, out, "filing")
	if res.err != nil || !strings.Contains(res.rep.Message, "decided in adj as #42") {
		t.Fatalf("filing after disconnect: %+v %v", res.rep, res.err)
	}
}

func TestSetProjectReturnsAllowChanges(t *testing.T) {
	d, _, p := runDaemon(t, nil)
	p.Permissions = map[string]registry.Permission{"implementer": {Allow: []string{"B"}}}
	if err := registry.Save(d.registryPath(), &registry.File{Version: registry.Version, Projects: []registry.Project{p}}); err != nil {
		t.Fatal(err)
	}
	for _, dry := range []bool{true, false} {
		t.Run(fmt.Sprint(dry), func(t *testing.T) {
			b := request(t, d, MethodProjectsSet, fmt.Sprintf(`{"name":"p","allow_add":{"implementer":["A","B"]},"dry_run":%v}`, dry))
			var got struct {
				Project       registry.Project    `json:"project"`
				Added         map[string][]string `json:"added"`
				AlreadyListed map[string][]string `json:"already_listed"`
			}
			if err := json.Unmarshal(b, &got); err != nil {
				t.Fatal(err)
			}
			if got.Project.Name != "p" {
				t.Errorf("reply lacks project wrapper: %s", b)
			}
			if !reflect.DeepEqual(got.Added["implementer"], []string{"A"}) {
				t.Errorf("added: %s", b)
			}
			if !reflect.DeepEqual(got.AlreadyListed["implementer"], []string{"B"}) {
				t.Errorf("already listed: %s", b)
			}
			saved, err := os.ReadFile(d.registryPath())
			if err != nil {
				t.Fatal(err)
			}
			if strings.Contains(string(saved), `"added"`) || strings.Contains(string(saved), `"already_listed"`) {
				t.Errorf("saved transient changes: %s", saved)
			}
		})
	}
}

func (f roundRunner) Run(c context.Context, r engine.Request) (engine.Result, error) { return f(c, r) }

var lastFake *clitest.Fake // the fakes of the latest runDaemon

func runDaemon(t *testing.T, runner roundRunner, routes ...clitest.Route) (*Daemon, *runrec.Store, registry.Project) {
	t.Helper()
	return runDaemonIn(t, t.TempDir(), runner, routes...)
}

// runDaemonIn is runDaemon with its own root directory, so a test can name the
// project's paths in its routes: the project is root/p.
func runDaemonIn(t *testing.T, root string, runner roundRunner, routes ...clitest.Route) (*Daemon, *runrec.Store, registry.Project) {
	t.Helper()
	if runner == nil {
		runner = func(context.Context, engine.Request) (engine.Result, error) {
			return engine.Result{}, fmt.Errorf("unexpected role call")
		}
	}
	// Auto-land is off: these runs rest at the approval card and the tests
	// approve by hand (S331). A test of the default sets the field itself.
	noAutoLand := false
	p := registry.Project{Name: "p", Path: filepath.Join(root, "p"), CheckCommand: "go test ./...", AutoLand: &noAutoLand}
	store := &runrec.Store{Dir: filepath.Join(root, "runs")}
	reg := filepath.Join(root, "projects.json")
	if err := registry.Save(reg, &registry.File{Version: registry.Version, Projects: []registry.Project{p}}); err != nil {
		t.Fatal(err)
	}
	fake := clitest.Install(t, append(routes, []clitest.Route{
		clitest.Route{Tool: "slicer", Args: []string{"deps"}, Prefix: true, Stdout: `{"id":"S1"}`},
		clitest.Route{Tool: "slicer", Args: []string{"plan-parallel", "--json", "--lean", "--root", p.Path}, File: filepath.Join("..", "..", "testdata", "cli", "slicer", "plan-parallel.json")},
		clitest.Route{Tool: "slicer", Args: []string{"relay-roles"}, Prefix: true, Stdout: `{"roles":[{"role":"implementer","row":{"agent":"Unknown","vendor":"Claude","model":"wrong"},"alternatives":[{"agent":"Claude Code","vendor":"Acme","model":"sonnet","reasoning":"high"},{"agent":"Codex","vendor":"OpenAI","model":"gpt","reasoning":"high"}]},{"role":"reviewer","row":{"agent":"Claude Code","vendor":"Claude","model":"opus","reasoning":"medium"}},{"role":"architect","row":null,"alternatives":[],"selected_by":"unmatched"}]}`},
		clitest.Route{Tool: "slicer", Args: []string{"ai", "relay", "--json", "--root", p.Path}, File: filepath.Join("..", "..", "testdata", "cli", "slicer", "relay-v12.json")},
		clitest.Route{Tool: "slicer", Args: []string{"show"}, Prefix: true, Stdout: `{"title":"Title","slice":{"sections":[{"heading":"Git","body":"One commit: \"S1: test\"."}]}}`},
		// slicer has no check_command here, so the registry's stays in force (S246).
		slicerCheckRoute(p.Path, ""),
		clitest.Route{Tool: "slicer", Args: []string{"config"}, Prefix: true, Stdout: `{"value":"done"}`},
		clitest.Route{Tool: "slicer", Args: []string{"check"}, Prefix: true, Stdout: `{"ok":true}`},
		// Setup renders a worktree it creates (S2077).
		clitest.Route{Tool: "slicer", Args: []string{"render"}, Prefix: true, Stdout: `{}`},
		clitest.Route{Tool: "slicer", Args: []string{"relay-run", "begin"}, Prefix: true, Stdout: `{"run":{"id":"relay-1"}}`},
		clitest.Route{Tool: "slicer", Args: []string{"relay-run", "step"}, Prefix: true, Stdout: `{"step":{"id":"1"}}`},
		clitest.Route{Tool: "slicer", Args: []string{"relay-run", "end"}, Prefix: true, Stdout: `{}`},
		clitest.Route{Tool: "git", Args: []string{"-C", p.Path, "rev-parse", "--git-path", "info/exclude"}, Stdout: filepath.Join(root, "exclude")},
		clitest.Route{Tool: "git", Args: []string{"-C", p.Path, "rev-parse", "--git-common-dir"}, Stdout: filepath.Join(root, "gitdir") + "\n"},
		clitest.Route{Tool: "git", Args: []string{"-C", filepath.Join(p.Path, ".worktrees", "S1"), "rev-parse", "HEAD"}, Stdout: "abc123\n"},
		// The landing after an approval (S119) on a base branch that did not move.
		clitest.Route{Tool: "git", Args: []string{"-C", p.Path, "symbolic-ref", "--short", "HEAD"}, Stdout: "main\n"},
		clitest.Route{Tool: "git", Args: []string{"-C", p.Path, "merge-base", "--is-ancestor", "S1", "main"}, Exit: 1},
		clitest.Route{Tool: "slicer", Args: []string{"land"}, Prefix: true, Stdout: `{}`},
		clitest.Route{Tool: "slicer", Args: []string{"relay-run", "stats"}, Prefix: true, File: filepath.Join("..", "..", "testdata", "cli", "slicer", "relay-run-stats-empty.json")},
		// The relay report reads the list when a run stops or lands (S978).
		clitest.Route{Tool: "slicer", Args: []string{"list", "--all", "--json", "--lean"}, Prefix: true, File: filepath.Join("..", "..", "testdata", "cli", "slicer", "list-all.json")},
		// and slicer's history, for the burndown (S1504).
		clitest.Route{Tool: "slicer", Args: []string{"log", "--action", "status"}, Prefix: true, Stdout: "[]"},
		// and the relay-run ledger, for the spec checks (S1506).
		clitest.Route{Tool: "slicer", Args: []string{"relay-run", "list", "--json", "--lean", "--root", p.Path}, Stdout: `{"runs":[]}`},
		// The branch read of a round (S1452): the merge base, and a product path
		// changed, so a round here is not empty. Any other git call gets the
		// catch-all below.
		clitest.Route{Tool: "git", Args: []string{"-C", clitest.AnyArg, "merge-base", "main", "HEAD"}, Stdout: "base\n"},
		clitest.Route{Tool: "git", Args: []string{"-C", clitest.AnyArg, "diff", "--name-only", "-z", "--no-renames", "--no-relative", "base"}, Stdout: "internal/x/x.go\x00"},
		// The publish readiness and upstream lookups of a filing (S2100).
		clitest.Route{Tool: "git", Args: []string{"-C", clitest.AnyArg, "rev-list", "--count", "@{u}..HEAD"}, Stdout: "0\n"},
		clitest.Route{Tool: "git", Args: []string{"-C", clitest.AnyArg, "config", "--get", "branch.main.remote"}, Stdout: "origin\n"},
		clitest.Route{Tool: "git", Args: []string{"-C", clitest.AnyArg, "config", "--get", "branch.main.merge"}, Stdout: "refs/heads/main\n"},
		clitest.Route{Tool: "git", Args: []string{"-C", clitest.AnyArg, "rev-parse", "--abbrev-ref", "--symbolic-full-name", "@{u}"}, Stdout: "origin/main\n"},
		clitest.Route{Tool: "git", Prefix: true},
	}...)...)
	lastFake = fake
	// The main lock file lives in the git common directory. It is under root,
	// not p.Path: a project path that exists makes projects set verify the check
	// command on PATH (verifyNewCheck), which these tests do not want.
	if err := os.MkdirAll(filepath.Join(root, "gitdir"), 0o755); err != nil {
		t.Fatal(err)
	}
	deps := engine.Deps{Store: store, Slicer: slicercli.Client{Bin: fake.Bin("slicer")}, Adj: adjcli.Client{Bin: fake.Bin("adj")}, GitBin: fake.Bin("git"), Runner: runner,
		Check: func(context.Context, string, string, time.Duration) (engine.CheckOutput, error) {
			return engine.CheckOutput{OK: true}, nil
		},
		// The setup verification looks at PATH, which a test may replace with a
		// directory of fake launchers (S295).
		Verify: func(context.Context, string, string) []string { return nil },
		// Every vendor helper is found, so a codex round starts (S1805).
		LookPath: func(name string) (string, error) { return "/fake/bin/" + name, nil }}
	d := New(Config{Paths: PathsIn(filepath.Join(root, "state")), RegistryPath: reg, Source: &stubSource{}, Engine: &deps})
	// No CI watch runs after a push here (S1900): it would call gh. A test of
	// the watch sets the seam itself.
	d.runs.ciWatch = func(registry.Project, string) {}
	t.Cleanup(d.cache.Close)
	t.Cleanup(d.closeRuns)
	return d, store, p
}

// TestDaemonChecksVendorHelpersOnPATH guards the daemon's default LookPath
// (S1805): a helper that is not on PATH is not found.
func TestDaemonChecksVendorHelpersOnPATH(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	d := New(Config{Paths: PathsIn(filepath.Join(t.TempDir(), "state")), Source: &stubSource{}})
	t.Cleanup(d.cache.Close)
	t.Cleanup(d.closeRuns)
	if _, err := d.runs.deps.LookPath("codex-code-mode-host"); err == nil {
		t.Fatal("the daemon found a vendor helper that is not on PATH")
	}
}

// TestHelperLookPathBesideVendor guards the daemon's helper lookup (S1964, the
// S1805 gate finding): a helper that is not on PATH but sits beside the
// resolved, symlinked vendor binary is found. Once it is gone, or is not
// executable, the lookup fails.
func TestHelperLookPathBesideVendor(t *testing.T) {
	root := t.TempDir()
	binDir := filepath.Join(root, "bin")
	vendorDir := filepath.Join(root, "real")
	for _, dir := range []string{binDir, vendorDir} {
		if err := os.Mkdir(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	vendorBin := filepath.Join(vendorDir, "codex")
	if err := os.WriteFile(vendorBin, []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(vendorBin, filepath.Join(binDir, "codex")); err != nil {
		t.Fatal(err)
	}
	helper := filepath.Join(vendorDir, "codex-code-mode-host")
	if err := os.WriteFile(helper, []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", binDir)
	d := New(Config{Paths: PathsIn(filepath.Join(t.TempDir(), "state")), Source: &stubSource{}})
	t.Cleanup(d.cache.Close)
	t.Cleanup(d.closeRuns)
	if _, err := d.runs.deps.LookPath("codex-code-mode-host"); err != nil {
		t.Fatalf("the daemon did not find a helper beside the resolved vendor binary: %v", err)
	}
	if err := os.Remove(helper); err != nil {
		t.Fatal(err)
	}
	if _, err := d.runs.deps.LookPath("codex-code-mode-host"); err == nil {
		t.Fatal("the daemon found a helper that is missing from PATH and beside the vendor binary")
	}
	if err := os.WriteFile(helper, []byte("#!/bin/sh\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := d.runs.deps.LookPath("codex-code-mode-host"); err == nil {
		t.Fatal("the daemon found a helper beside the vendor binary that is not executable")
	}
}

func request(t *testing.T, d *Daemon, method, raw string) json.RawMessage {
	t.Helper()
	v, err := d.handle(context.Background(), method, json.RawMessage(raw))
	if err != nil {
		t.Fatal(err)
	}
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return b
}
func waitState(t *testing.T, store *runrec.Store, id, state string) runrec.Record {
	t.Helper()
	deadline := time.Now().Add(testWait)
	for time.Now().Before(deadline) {
		r, err := store.Open(id)
		if err == nil && r.Snapshot().State == state {
			return r.Snapshot()
		}
		time.Sleep(time.Millisecond)
	}
	r, _ := store.Open(id)
	t.Fatalf("run did not reach %s: %+v", state, r.Snapshot())
	return runrec.Record{}
}

// waitIdle waits until the run's job has ended. The record shows a rest state
// before the job goroutine clears busy.
func waitIdle(t *testing.T, d *Daemon, id string) {
	t.Helper()
	deadline := time.Now().Add(testWait)
	for time.Now().Before(deadline) {
		d.runs.mu.Lock()
		r := d.runs.runs[id]
		busy := r != nil && r.busy
		d.runs.mu.Unlock()
		if !busy {
			return
		}
		time.Sleep(time.Millisecond)
	}
	t.Fatalf("run %s is still busy", id)
}
func TestRunPlanKeepsEveryRowWithAnAdapter(t *testing.T) {
	d, store, p := runDaemon(t, nil)
	b := request(t, d, "run.plan", `{"project":"p","item":"S1","well_specified":true,"split":false}`)
	for _, want := range []string{filepath.Join(p.Path, ".worktrees", "S1"), `"branch":"S1"`, `"check_command":"go test ./..."`, `"model":"sonnet"`, `"model":"gpt"`, `"vendor":"codex"`, `"model":"opus"`, `Bash(go test ./...*)`} {
		if !strings.Contains(string(b), want) {
			t.Fatalf("plan missing %s: %s", want, b)
		}
	}
	if strings.Contains(string(b), "wrong") {
		t.Fatalf("wrong lineup: %s", b)
	}
	var plan RunPlan
	if err := json.Unmarshal(b, &plan); err != nil {
		t.Fatal(err)
	}
	want := []runrec.LineupEntry{{Vendor: "claude", Model: "sonnet", Effort: "high"}, {Vendor: "codex", Model: "gpt", Effort: "high"}}
	if !reflect.DeepEqual(plan.Lineup[engine.RoleImplementer], want) {
		t.Fatalf("ordered adapters: %+v", plan.Lineup)
	}
	runs, err := store.List()
	if err != nil || len(runs) != 0 {
		t.Fatalf("plan created run: %v %v", runs, err)
	}
}

// slicerCheckRoute makes `slicer config check_command --json --root PATH`
// answer with value (S246).
func slicerCheckRoute(path, value string) clitest.Route {
	return clitest.Route{Tool: "slicer", Args: []string{"config", "check_command", "--json", "--root", path}, Stdout: fmt.Sprintf(`{"key":"check_command","value":%q}`, value)}
}

const planParams = `{"project":"p","item":"S1","well_specified":true,"split":false}`

func planOf(t *testing.T, d *Daemon) RunPlan {
	t.Helper()
	var plan RunPlan
	if err := json.Unmarshal(request(t, d, "run.plan", planParams), &plan); err != nil {
		t.Fatal(err)
	}
	return plan
}

// writeGoProject makes dir a Go project folder: the folder and an empty go.mod.
func writeGoProject(t *testing.T, dir string) {
	t.Helper()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "go.mod"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
}

// goProjectOf makes the rig's project p a Go project folder and returns it.
func goProjectOf(t *testing.T, rig *specRig) registry.Project {
	t.Helper()
	proj, err := rig.d.registered("p")
	if err != nil {
		t.Fatal(err)
	}
	writeGoProject(t, proj.Path)
	return proj
}

// writeSliceJSON writes a slicer show answer for the rig's S1.
func writeSliceJSON(t *testing.T, rig *specRig, raw string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(rig.root, "S1.json"), []byte(raw), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestRunPlanPrefersSlicersCheckCommand(t *testing.T) {
	root := t.TempDir()
	d, _, p := runDaemonIn(t, root, nil, slicerCheckRoute(filepath.Join(root, "p"), "make test"))
	plan, err := d.planRun(context.Background(), RunParams{Project: "p", Item: "S1", WellSpecified: true})
	if err != nil {
		t.Fatal(err)
	}
	if plan.CheckCommand != "make test" || plan.CheckSource != "slicer" {
		t.Fatalf("plan check = %q from %q, want make test from slicer (registry has %q)", plan.CheckCommand, plan.CheckSource, p.CheckCommand)
	}
	if plan.project.CheckCommand != "go test ./..." {
		t.Fatalf("plan.project must stay the raw registry entry: %q", plan.project.CheckCommand)
	}
	if got := plan.Permissions[engine.RoleImplementer].Allow; !slices.Contains(got, "Bash(make test*)") {
		t.Fatalf("the implementer allowlist lacks the effective command: %v", got)
	}
}

func TestRunPlanFallsBackToTheRegistryCheckCommand(t *testing.T) {
	d, _, _ := runDaemon(t, nil)
	plan := planOf(t, d)
	if plan.CheckCommand != "go test ./..." || plan.CheckSource != "registry" {
		t.Fatalf("slicer empty: plan check = %q from %q", plan.CheckCommand, plan.CheckSource)
	}
	request(t, d, "projects.set", `{"name":"p","check_command":""}`)
	plan = planOf(t, d)
	if plan.CheckCommand != "" || plan.CheckSource != "none" {
		t.Fatalf("both empty: plan check = %q from %q", plan.CheckCommand, plan.CheckSource)
	}
}

func TestRunPlanCheckCommandReadFailureKeepsTheRegistry(t *testing.T) {
	root := t.TempDir()
	d, _, _ := runDaemonIn(t, root, nil, clitest.Route{Tool: "slicer", Args: []string{"config", "check_command", "--json", "--root", filepath.Join(root, "p")}, Stderr: "no config", Exit: 3})
	plan := planOf(t, d)
	if plan.CheckCommand != "go test ./..." || plan.CheckSource != "registry" {
		t.Fatalf("failed read: plan check = %q from %q", plan.CheckCommand, plan.CheckSource)
	}
	if !strings.Contains(plan.Note, "slicer config check_command failed") {
		t.Fatalf("the plan note does not name the failure: %q", plan.Note)
	}
}

func TestRunStartPassesTheEffectiveCheckCommandToTheEngine(t *testing.T) {
	root := t.TempDir()
	d, store, _ := runDaemonIn(t, root, retryRunner, slicerCheckRoute(filepath.Join(root, "p"), "make test"))
	var mu sync.Mutex
	var checks []string
	d.runs.deps.Check = func(_ context.Context, _, command string, _ time.Duration) (engine.CheckOutput, error) {
		mu.Lock()
		checks = append(checks, command)
		mu.Unlock()
		return engine.CheckOutput{OK: true}, nil
	}
	// The owner confirms the plan as shown: the start must not call it changed.
	shown := request(t, d, "run.plan", planParams)
	b := request(t, d, "run.start", `{"project":"p","item":"S1","well_specified":true,"split":false,"expected":`+string(shown)+`}`)
	var rec runrec.Record
	if err := json.Unmarshal(b, &rec); err != nil {
		t.Fatal(err)
	}
	waitState(t, store, rec.ID, runrec.StateAwaitingApproval)
	waitIdle(t, d, rec.ID)
	mu.Lock()
	defer mu.Unlock()
	if len(checks) == 0 {
		t.Fatal("the engine ran no check")
	}
	for _, c := range checks {
		if c != "make test" {
			t.Fatalf("the engine ran %q, want make test: %v", c, checks)
		}
	}
}

func TestReloadedRunUsesTheEffectiveCheckCommand(t *testing.T) {
	root := t.TempDir()
	d, store, p := runDaemonIn(t, root, retryRunner, slicerCheckRoute(filepath.Join(root, "p"), "make test"))
	lineup := map[string][]runrec.LineupEntry{}
	for _, role := range []string{engine.RoleImplementer, engine.RoleReviewer, engine.RoleGate} {
		lineup[role] = []runrec.LineupEntry{{Vendor: "claude", Model: "sonnet"}}
	}
	if _, err := store.Create(runrec.Record{
		ID: "r1", Project: p.Name, Item: "S1", Worktree: filepath.Join(p.Path, ".worktrees", "S1"),
		State: runrec.StatePaused, Round: 1, Lineup: lineup,
		Pending: &runrec.Pending{Kind: runrec.PendingError, State: runrec.StateChecks, Reason: "check failed"},
	}); err != nil {
		t.Fatal(err)
	}
	var mu sync.Mutex
	var checks []string
	d.runs.deps.Check = func(_ context.Context, _, command string, _ time.Duration) (engine.CheckOutput, error) {
		mu.Lock()
		checks = append(checks, command)
		mu.Unlock()
		return engine.CheckOutput{OK: true}, nil
	}
	if err := d.recoverRuns(context.Background()); err != nil {
		t.Fatal(err)
	}
	request(t, d, "run.retry", `{"run":"r1"}`)
	mu.Lock()
	defer mu.Unlock()
	if len(checks) == 0 || checks[0] != "make test" {
		t.Fatalf("the reloaded run ran %v, want make test", checks)
	}
}

// modelLists is a fake of the vendors' model lists (S244): it answers from
// names and records each vendor it was asked for.
type modelLists struct {
	mu    sync.Mutex
	names map[string][]string
	calls []string
}

func (m *modelLists) list(_ context.Context, vendor string) ([]string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.calls = append(m.calls, vendor)
	return m.names[vendor], nil
}

func (m *modelLists) called() []string {
	m.mu.Lock()
	defer m.mu.Unlock()
	return append([]string(nil), m.calls...)
}

// useModelLists replaces the daemon's vendor list commands with a fake.
func useModelLists(d *Daemon, names map[string][]string) *modelLists {
	l := &modelLists{names: names}
	d.models.list = l.list
	return l
}

var codexModelNames = []string{"gpt-6.1-sol", "gpt-6.2-sol", "gpt-5.5", "gpt-6.3-terra"}

// rolesRoute makes `slicer relay-roles` answer with the roles JSON.
func rolesRoute(roles string) clitest.Route {
	return clitest.Route{Tool: "slicer", Args: []string{"relay-roles"}, Prefix: true, Stdout: roles}
}

func latestRow(agent, vendor, model, effort string) string {
	return fmt.Sprintf(`{"id":"r9","agent":%q,"vendor":%q,"model":%q,"reasoning":%q}`, agent, vendor, model, effort)
}

func TestRunPlanResolvesLatestWithinAFamily(t *testing.T) {
	roles := `{"roles":[{"role":"implementer","row":` + latestRow("Codex", "OpenAI", "gpt-*-sol@latest", "high") + `,"alternatives":[` + latestRow("Claude Code", "Anthropic", "sonnet", "high") + `]},{"role":"reviewer","row":` + latestRow("Claude Code", "Anthropic", "opus@latest", "medium") + `}]}`
	d, _, _ := runDaemon(t, nil, rolesRoute(roles))
	useModelLists(d, map[string][]string{"codex": codexModelNames})
	b := request(t, d, MethodRunPlan, `{"project":"p","item":"S1"}`)
	var plan RunPlan
	if err := json.Unmarshal(b, &plan); err != nil {
		t.Fatal(err)
	}
	wantImpl := []runrec.LineupEntry{{Vendor: "codex", Model: "gpt-6.2-sol", Effort: "high", Requested: "gpt-*-sol@latest"}, {Vendor: "claude", Model: "sonnet", Effort: "high"}}
	wantReview := []runrec.LineupEntry{{Vendor: "claude", Model: "opus", Effort: "medium", Requested: "opus@latest"}}
	if !reflect.DeepEqual(plan.Lineup[engine.RoleImplementer], wantImpl) {
		t.Errorf("implementer %+v, want %+v", plan.Lineup[engine.RoleImplementer], wantImpl)
	}
	for _, role := range []string{engine.RoleReviewer, engine.RoleGate} {
		if !reflect.DeepEqual(plan.Lineup[role], wantReview) {
			t.Errorf("%s %+v, want %+v", role, plan.Lineup[role], wantReview)
		}
	}
	// The plan's JSON carries requested for the three resolved entries and for no pinned one.
	if n := strings.Count(string(b), `"requested"`); n != 3 {
		t.Errorf("%d requested keys in the plan, want 3: %s", n, b)
	}
}

func TestRunPlanRefusesBareLatest(t *testing.T) {
	roles := `{"roles":[{"role":"implementer","row":` + latestRow("Claude Code", "Anthropic", "sonnet", "high") + `},{"role":"reviewer","row":` + latestRow("Grok", "xAI", "latest", "medium") + `}]}`
	d, _, _ := runDaemon(t, nil, rolesRoute(roles))
	lists := useModelLists(d, map[string][]string{"grok": {"grok-4.7"}})
	_, err := d.handle(context.Background(), MethodRunPlan, json.RawMessage(`{"project":"p","item":"S1"}`))
	if err == nil || !strings.Contains(err.Error(), `model "latest" names no family; write FAMILY@latest, for example grok-*@latest`) {
		t.Fatalf("a row at bare latest must refuse the plan with the family message: %v", err)
	}
	if got := lists.called(); len(got) != 0 {
		t.Errorf("a refused text ran list commands: %v", got)
	}
}

func TestRunPlanRefusesWhenTheListFails(t *testing.T) {
	roles := `{"roles":[{"role":"implementer","row":` + latestRow("Codex", "OpenAI", "gpt-*-sol@latest", "high") + `},{"role":"reviewer","row":` + latestRow("Claude Code", "Anthropic", "opus", "medium") + `}]}`
	d, store, _ := runDaemon(t, nil, rolesRoute(roles))
	bin := t.TempDir()
	log := filepath.Join(bin, "log")
	script := "#!/bin/sh\necho \"$@\" >> " + log + "\necho 'no catalog' >&2\nexit 1\n"
	if err := os.WriteFile(filepath.Join(bin, "codex"), []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin)
	for _, method := range []string{MethodRunPlan, MethodRunStart} {
		_, err := d.handle(context.Background(), method, json.RawMessage(`{"project":"p","item":"S1"}`))
		if err == nil {
			t.Fatalf("%s: the plan must be refused", method)
		}
		for _, want := range []string{"codex debug models --bundled", "exit 1", "gpt-*-sol"} {
			if !strings.Contains(err.Error(), want) {
				t.Errorf("%s: error %q lacks %q", method, err, want)
			}
		}
	}
	if b, _ := os.ReadFile(log); !strings.Contains(string(b), "debug models --bundled") {
		t.Errorf("the list command was not run: %q", b)
	}
	if runs, err := store.List(); err != nil || len(runs) != 0 {
		t.Errorf("a refused start created runs: %v %v", runs, err)
	}
}

func TestModelListIsReadOncePerDaemon(t *testing.T) {
	roles := `{"roles":[{"role":"implementer","row":` + latestRow("Codex", "OpenAI", "gpt-*-sol@latest", "high") + `},{"role":"reviewer","row":` + latestRow("Codex", "OpenAI", "gpt-*-terra@latest", "medium") + `,"alternatives":[` + latestRow("Grok", "xAI", "grok-*@latest", "high") + `]}]}`
	d, _, _ := runDaemon(t, nil, rolesRoute(roles))
	lists := useModelLists(d, map[string][]string{"codex": codexModelNames, "grok": {"grok-4.7", "grok-4.10"}})
	for range 2 {
		plan := launchPlan(t, d, `{"project":"p","item":"S1"}`)
		if got := plan.Lineup[engine.RoleImplementer]; len(got) != 1 || got[0].Model != "gpt-6.2-sol" {
			t.Fatalf("implementer %+v", got)
		}
		if got := plan.Lineup[engine.RoleReviewer]; len(got) != 2 || got[0].Model != "gpt-6.3-terra" || got[1].Model != "grok-4.10" {
			t.Fatalf("reviewer %+v", got)
		}
	}
	got := lists.called()
	slices.Sort(got)
	if !slices.Equal(got, []string{"codex", "grok"}) {
		t.Fatalf("list calls %v, want one for each vendor", got)
	}
}

func TestResumedRoundKeepsTheRecordedModel(t *testing.T) {
	roles := `{"roles":[{"role":"implementer","row":` + latestRow("Claude Code", "Anthropic", "sonnet", "high") + `},{"role":"reviewer","row":` + latestRow("Codex", "OpenAI", "gpt-*-sol@latest", "medium") + `}]}`
	var mu sync.Mutex
	var reviewing []string // the vendor and model of each review and gate round
	runner := func(ctx context.Context, r engine.Request) (engine.Result, error) {
		if r.Role == engine.RoleReviewer || r.Role == engine.RoleGate {
			mu.Lock()
			reviewing = append(reviewing, r.Vendor+" "+r.Model)
			mu.Unlock()
		}
		return retryRunner(ctx, r)
	}
	rig := stoppedDaemon(t, runner, false, stoppedDiff, func(rec *runrec.Record) {
		for _, role := range []string{engine.RoleReviewer, engine.RoleGate} {
			rec.Lineup[role] = []runrec.LineupEntry{{Vendor: "codex", Model: "gpt-6.2-sol", Effort: "medium", Requested: "gpt-*-sol@latest"}}
		}
	}, rolesRoute(roles))
	useModelLists(rig.d, map[string][]string{"codex": {"gpt-6.2-sol", "gpt-6.3-sol"}})
	// The list has moved on: a fresh plan now says gpt-6.3-sol.
	if plan := launchPlan(t, rig.d, `{"project":"p","item":"S1"}`); plan.Lineup[engine.RoleReviewer][0].Model != "gpt-6.3-sol" {
		t.Fatalf("a new plan must use the current list: %+v", plan.Lineup)
	}
	var reply RunReply
	if err := json.Unmarshal(request(t, rig.d, "run.start", `{"project":"p","item":"S1"}`), &reply); err != nil || reply.ID != "r1" {
		t.Fatalf("run.start must resume r1: %+v %v", reply, err)
	}
	waitIdle(t, rig.d, "r1")
	stored := waitState(t, rig.store, "r1", runrec.StateAwaitingApproval)
	mu.Lock()
	got := append([]string(nil), reviewing...)
	mu.Unlock()
	if len(got) == 0 {
		t.Fatal("the resumed run ran no review round")
	}
	for _, ran := range got {
		if ran != "codex gpt-6.2-sol" {
			t.Errorf("a resumed round ran %q, want codex gpt-6.2-sol: %v", ran, got)
		}
	}
	if e := stored.Lineup[engine.RoleReviewer]; len(e) != 1 || e[0].Model != "gpt-6.2-sol" || e[0].Requested != "gpt-*-sol@latest" {
		t.Errorf("the stored lineup changed: %+v", e)
	}
}

func TestLaunchOverrideResolvesLatest(t *testing.T) {
	d, _, _ := runDaemon(t, nil)
	lists := useModelLists(d, map[string][]string{"codex": codexModelNames})
	plan := launchPlan(t, d, `{"project":"p","item":"S1","lineup":{"reviewer":[{"vendor":"codex","model":"gpt-*-sol@latest","effort":"medium"}]}}`)
	want := []runrec.LineupEntry{{Vendor: "codex", Model: "gpt-6.2-sol", Effort: "medium", Requested: "gpt-*-sol@latest"}}
	for _, role := range []string{engine.RoleReviewer, engine.RoleGate} {
		if !reflect.DeepEqual(plan.Lineup[role], want) {
			t.Errorf("%s %+v, want %+v", role, plan.Lineup[role], want)
		}
	}
	if got := lists.called(); !slices.Equal(got, []string{"codex"}) {
		t.Errorf("list calls %v", got)
	}
}

// An override replaces a role's lineup before anything is resolved, so it gets
// the owner past a row whose family cannot be resolved.
func TestLaunchOverrideRescuesAFailedResolution(t *testing.T) {
	roles := `{"roles":[{"role":"implementer","row":` + latestRow("Codex", "OpenAI", "gpt-*-luna@latest", "high") + `},{"role":"reviewer","row":` + latestRow("Claude Code", "Anthropic", "opus", "medium") + `}]}`
	d, _, _ := runDaemon(t, nil, rolesRoute(roles))
	useModelLists(d, map[string][]string{"codex": codexModelNames})
	if _, err := d.handle(context.Background(), MethodRunPlan, json.RawMessage(`{"project":"p","item":"S1"}`)); err == nil || !strings.Contains(err.Error(), "gpt-*-luna") {
		t.Fatalf("an unmatched family must refuse the plan naming it: %v", err)
	}
	plan := launchPlan(t, d, `{"project":"p","item":"S1","lineup":{"implementer":[{"vendor":"claude","model":"sonnet","effort":"high"}]}}`)
	if got := plan.Lineup[engine.RoleImplementer]; len(got) != 1 || got[0].Model != "sonnet" {
		t.Fatalf("override %+v", got)
	}
}

func TestSpecChainResolvesLatestWithinAFamily(t *testing.T) {
	recommend := `{"roles":[{"role":"implementer","row":` + latestRow("Claude Code", "Anthropic", "sonnet", "high") + `},{"role":"reviewer","row":` + latestRow("Claude Code", "Anthropic", "opus", "medium") + `,"alternatives":[{"id":"r16","agent":"Codex","vendor":"OpenAI","model":"gpt-*-sol@latest","reasoning":"low"}]}]}`
	rig := newSpecRig(t, rulesJSON(u11), clitest.Route{Tool: "slicer", Args: []string{"relay-roles", "recommend"}, Prefix: true, Stdout: recommend})
	useModelLists(rig.d, map[string][]string{"codex": codexModelNames})
	chain, err := specChainOf(t, rig)
	if err != nil {
		t.Fatal(err)
	}
	want := []runrec.LineupEntry{{Vendor: "codex", Model: "gpt-6.2-sol", Effort: "low", Requested: "gpt-*-sol@latest"}}
	if !reflect.DeepEqual(chain, want) {
		t.Fatalf("chain %+v, want %+v", chain, want)
	}
}

func TestRunPlanPassesALocalRowsModelThrough(t *testing.T) {
	roles := `{"roles":[{"role":"implementer","row":` + latestRow("Claude Code", "Anthropic", "sonnet", "high") + `},{"role":"reviewer","row":` + latestRow("grok-local", "xAI", "qwen3.8-27b", "medium") + `,"alternatives":[` + latestRow("Codex", "Local", "qwen3.8-27b", "medium") + `]}]}`
	d, _, _ := runDaemon(t, nil, rolesRoute(roles))
	localLaunchers(t)
	lists := useModelLists(d, map[string][]string{"codex": codexModelNames, "grok": {"grok-4.7"}})
	plan := launchPlan(t, d, `{"project":"p","item":"S1"}`)
	want := []runrec.LineupEntry{{Vendor: "grok-local", Model: "qwen3.8-27b", Effort: "medium"}, {Vendor: "codex", Model: "qwen3.8-27b", Effort: "medium"}}
	if !reflect.DeepEqual(plan.Lineup[engine.RoleReviewer], want) {
		t.Fatalf("reviewer %+v, want %+v", plan.Lineup[engine.RoleReviewer], want)
	}
	if got := lists.called(); len(got) != 0 {
		t.Errorf("a local row ran list commands: %v", got)
	}
}

func TestRunPlanRefusesLatestOnALocalRow(t *testing.T) {
	for name, row := range map[string]string{
		"a local launcher": latestRow("grok-local", "xAI", "qwen3.8-27b@latest", "medium"),
		"a Local vendor":   latestRow("Codex", "Local", "gpt-*-sol@latest", "medium"),
	} {
		t.Run(name, func(t *testing.T) {
			roles := `{"roles":[{"role":"implementer","row":` + latestRow("Claude Code", "Anthropic", "sonnet", "high") + `},{"role":"reviewer","row":` + row + `}]}`
			d, _, _ := runDaemon(t, nil, rolesRoute(roles))
			localLaunchers(t)
			lists := useModelLists(d, map[string][]string{"codex": codexModelNames, "grok": {"grok-4.7"}})
			_, err := d.handle(context.Background(), MethodRunPlan, json.RawMessage(`{"project":"p","item":"S1"}`))
			if err == nil || !strings.Contains(err.Error(), "local models are pinned") {
				t.Fatalf("a local row at @latest must be refused: %v", err)
			}
			if got := lists.called(); len(got) != 0 {
				t.Errorf("list commands ran: %v", got)
			}
		})
	}
	t.Run("an override", func(t *testing.T) {
		d, _, _ := runDaemon(t, nil)
		localLaunchers(t)
		useModelLists(d, nil)
		_, err := d.handle(context.Background(), MethodRunPlan, json.RawMessage(`{"project":"p","item":"S1","lineup":{"reviewer":[{"vendor":"claude-local","model":"qwen3.8-27b@latest","effort":"medium"}]}}`))
		if err == nil || !strings.Contains(err.Error(), "local models are pinned") {
			t.Fatalf("an override of a local launcher at @latest must be refused: %v", err)
		}
	})
}

// The local mark belongs to its row: a cloud row that gives the same lineup
// entry as a Local row, in another role, is still resolved.
func TestLocalMarkStaysWithItsRow(t *testing.T) {
	roles := `{"roles":[{"role":"implementer","row":` + latestRow("Codex", "OpenAI", "gpt-*-sol@latest", "high") + `},{"role":"reviewer","row":` + latestRow("Codex", "Local", "gpt-*-sol@latest", "high") + `}]}`
	d, _, _ := runDaemon(t, nil, rolesRoute(roles))
	useModelLists(d, map[string][]string{"codex": codexModelNames})
	_, err := d.handle(context.Background(), MethodRunPlan, json.RawMessage(`{"project":"p","item":"S1"}`))
	// The gate has no row of its own, so it clones the Local reviewer chain and
	// is resolved first. The cloud implementer row is not the refusal.
	if err == nil || !strings.Contains(err.Error(), "lineup for gate") || !strings.Contains(err.Error(), "local models are pinned") || strings.Contains(err.Error(), "implementer") {
		t.Fatalf("the Local reviewer row must be refused on the gate clone, and only it: %v", err)
	}
	// An override replaces the Local role, so its mark goes too, and the cloud
	// implementer row and the override resolve as any cloud entry does.
	plan := launchPlan(t, d, `{"project":"p","item":"S1","lineup":{"reviewer":[{"vendor":"codex","model":"gpt-*-sol@latest","effort":"high"}]}}`)
	want := []runrec.LineupEntry{{Vendor: "codex", Model: "gpt-6.2-sol", Effort: "high", Requested: "gpt-*-sol@latest"}}
	for _, role := range []string{engine.RoleImplementer, engine.RoleReviewer, engine.RoleGate} {
		if !reflect.DeepEqual(plan.Lineup[role], want) {
			t.Errorf("%s %+v, want %+v", role, plan.Lineup[role], want)
		}
	}
}

// A Grok alternate comes after the recommended row, never before it (S72). The
// implementer's Grok alternate stays too: Grok writes in dontAsk mode (S305).
func TestPlanKeepsAGrokAlternateAfterTheRecommendedRow(t *testing.T) {
	roles := `{"roles":[{"role":"implementer","row":{"agent":"Claude Code","vendor":"Anthropic","model":"sonnet","reasoning":"high"},"alternatives":[{"agent":"Grok","vendor":"xAI","model":"grok-*@latest","reasoning":"high"},{"agent":"Codex","vendor":"OpenAI","model":"gpt","reasoning":"high"}]},{"role":"reviewer","row":{"agent":"Claude Code","vendor":"Anthropic","model":"opus","reasoning":"medium"},"alternatives":[{"agent":"Grok","vendor":"xAI","model":"grok-*@latest","reasoning":"high"}]}]}`
	d, _, _ := runDaemon(t, nil, clitest.Route{Tool: "slicer", Args: []string{"relay-roles"}, Prefix: true, Stdout: roles})
	useModelLists(d, map[string][]string{"grok": {"grok-4.7", "grok-4.7-build-fast", "grok-4.6"}})
	plan := launchPlan(t, d, `{"project":"p","item":"S1"}`)
	wantImpl := []runrec.LineupEntry{{Vendor: "claude", Model: "sonnet", Effort: "high"}, {Vendor: "grok", Model: "grok-4.7", Effort: "high", Requested: "grok-*@latest"}, {Vendor: "codex", Model: "gpt", Effort: "high"}}
	wantReview := []runrec.LineupEntry{{Vendor: "claude", Model: "opus", Effort: "medium"}, {Vendor: "grok", Model: "grok-4.7", Effort: "high", Requested: "grok-*@latest"}}
	if !reflect.DeepEqual(plan.Lineup[engine.RoleImplementer], wantImpl) || !reflect.DeepEqual(plan.Lineup[engine.RoleReviewer], wantReview) || !reflect.DeepEqual(plan.Lineup[engine.RoleGate], wantReview) {
		t.Fatalf("lineup %+v", plan.Lineup)
	}
}

// startRunRegistrationDaemon changes the registry inside the fake
// RecommendRoles call, after planRun's read and before startRun's admission.
func startRunRegistrationDaemon(t *testing.T, remove bool) (*Daemon, *runrec.Store, registry.Project, <-chan struct{}) {
	t.Helper()
	return startRunRegistryChange(t, func(f *registry.File) {
		if remove {
			f.Projects = f.Projects[1:]
		}
	})
}

// startRunRegistryChange runs change on the registry inside the fake
// RecommendRoles call, as startRunRegistrationDaemon does. The registry holds
// the project first, then "other".
func startRunRegistryChange(t *testing.T, change func(*registry.File)) (*Daemon, *runrec.Store, registry.Project, <-chan struct{}) {
	t.Helper()
	started := make(chan struct{}, 1)
	d, store, p := runDaemon(t, func(ctx context.Context, _ engine.Request) (engine.Result, error) {
		started <- struct{}{}
		<-ctx.Done()
		return engine.Result{}, ctx.Err()
	})
	other := registry.Project{Name: "other", Path: filepath.Join(t.TempDir(), "other")}
	f := &registry.File{Version: registry.Version, Projects: []registry.Project{p, other}}
	if err := registry.Save(d.registryPath(), f); err != nil {
		t.Fatal(err)
	}
	change(f)
	data, err := json.Marshal(f)
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("ORK_TEST_ADMISSION_REGISTRY", d.registryPath())
	t.Setenv("ORK_TEST_ADMISSION_CONTENT", string(data))
	t.Setenv("ORK_TEST_ADMISSION_SLICER", lastFake.Bin("slicer"))
	bin := filepath.Join(t.TempDir(), "slicer")
	script := `#!/bin/sh
if [ "$1" = relay-roles ] && [ "$2" = recommend ]; then
    printf '%s\n' "$ORK_TEST_ADMISSION_CONTENT" > "$ORK_TEST_ADMISSION_REGISTRY" || exit 1
fi
exec "$ORK_TEST_ADMISSION_SLICER" "$@"
`
	if err := os.WriteFile(bin, []byte(script), 0755); err != nil {
		t.Fatal(err)
	}
	d.runs.deps.Slicer = slicercli.Client{Bin: bin}
	return d, store, p, started
}

func TestStartRunRefusesAProjectRemovedAfterPlanning(t *testing.T) {
	d, store, p, _ := startRunRegistrationDaemon(t, true)
	_, err := d.startRun(context.Background(), RunParams{Project: p.Name, Item: "S1"})
	var ipcErr *ipc.Error
	if !errors.As(err, &ipcErr) || ipcErr.Code != CodeNotFound || !strings.Contains(ipcErr.Message, `"`+p.Name+`"`) {
		t.Errorf("removed project must fail with not_found naming %q: %v", p.Name, err)
	}
	// Stop any incorrectly admitted job before inspecting its side effects.
	d.closeRuns()
	if runs, err := store.List(); err != nil || len(runs) != 0 {
		t.Errorf("removed project created run records: %v, %v", runs, err)
	}
	if len(d.runs.runs) != 0 {
		t.Errorf("removed project created managed engines: %d", len(d.runs.runs))
	}
	for _, call := range lastFake.CallsTo("slicer") {
		if len(call.Args) >= 2 && slices.Equal(call.Args[:2], []string{"ai", "relay"}) {
			t.Error("removed project reached engine.New's contract read")
		}
	}
}

func TestStartRunRefusesAProjectReAddedUnderANewPath(t *testing.T) {
	d, store, p, _ := startRunRegistryChange(t, func(f *registry.File) {
		replacement := f.Projects[0]
		replacement.Path = filepath.Join(t.TempDir(), "replacement")
		f.Projects = append(f.Projects[1:], replacement)
	})
	_, err := d.startRun(context.Background(), RunParams{Project: p.Name, Item: "S1"})
	var ipcErr *ipc.Error
	if !errors.As(err, &ipcErr) || ipcErr.Code != CodeNotFound || !strings.Contains(ipcErr.Message, `"`+p.Name+`"`) {
		t.Errorf("re-added project must fail with not_found naming %q: %v", p.Name, err)
	}
	// Stop any incorrectly admitted job before inspecting its side effects.
	d.closeRuns()
	if runs, err := store.List(); err != nil || len(runs) != 0 {
		t.Errorf("re-added project created run records: %v, %v", runs, err)
	}
	if len(d.runs.runs) != 0 {
		t.Errorf("re-added project created managed engines: %d", len(d.runs.runs))
	}
	for _, call := range lastFake.CallsTo("slicer") {
		if len(call.Args) >= 2 && slices.Equal(call.Args[:2], []string{"ai", "relay"}) {
			t.Error("re-added project reached engine.New's contract read")
		}
	}
}

// A projects.set that lands between planRun and admission must not start the
// run with the old fields (S161).
func TestStartRunRefusesAProjectChangedAfterPlanning(t *testing.T) {
	d, store, p, _ := startRunRegistryChange(t, func(f *registry.File) {
		f.Projects[0].WorktreePattern = ".wt/{id}"
	})
	_, err := d.startRun(context.Background(), RunParams{Project: p.Name, Item: "S1"})
	if err == nil || !strings.Contains(err.Error(), "plan changed; run the command again to confirm it") {
		t.Errorf("changed project must fail with plan changed: %v", err)
	}
	if runs, err := store.List(); err != nil || len(runs) != 0 {
		t.Errorf("changed project created run records: %v, %v", runs, err)
	}
	d.runs.mu.Lock()
	engines := len(d.runs.runs)
	d.runs.mu.Unlock()
	if engines != 0 {
		t.Errorf("changed project created managed engines: %d", engines)
	}
	// Planning again reads the new fields, so the second start is admitted.
	rec, err := d.startRun(context.Background(), RunParams{Project: p.Name, Item: "S1"})
	if err != nil || !strings.HasSuffix(rec.Worktree, filepath.Join(".wt", "S1")) {
		t.Errorf("second start: %+v, %v", rec, err)
	}
}

func TestStartRunStillAdmitsARegisteredProject(t *testing.T) {
	d, store, p, started := startRunRegistrationDaemon(t, false)
	rec, err := d.startRun(context.Background(), RunParams{Project: p.Name, Item: "S1"})
	if err != nil {
		t.Fatal(err)
	}
	if runs, err := store.List(); err != nil || len(runs) != 1 {
		t.Fatalf("registered project run records: %v, %v", runs, err)
	}
	d.runs.mu.Lock()
	managed := d.runs.runs[rec.ID]
	d.runs.mu.Unlock()
	if rec.Project != p.Name || managed == nil || managed.engine == nil {
		t.Fatalf("registered project not admitted: %+v, %v", rec, managed)
	}
	select {
	case <-started:
	case <-time.After(testWait):
		t.Fatal("registered project's engine did not start its role")
	}
}

func TestPlanAddsTheArchitectRowOnlyWhenRecommended(t *testing.T) {
	for _, recommended := range []bool{false, true} {
		t.Run(fmt.Sprint(recommended), func(t *testing.T) {
			roles := `{"roles":[{"role":"implementer","row":{"agent":"Claude Code","model":"sonnet","reasoning":"high"}},{"role":"reviewer","row":{"agent":"Claude Code","model":"opus","reasoning":"medium"}}`
			if recommended {
				roles += `,{"role":"architect","row":{"agent":"Codex","vendor":"OpenAI","model":"sol","reasoning":"high"},"alternatives":[{"agent":"Unknown","vendor":"Claude","model":"wrong"},{"agent":"Claude Code","vendor":"Anthropic","model":"opus","reasoning":"medium"}]}`
			} else {
				roles += `,{"role":"architect","row":null,"alternatives":[],"selected_by":"unmatched"}`
			}
			roles += `]}`
			d, store, _ := runDaemon(t, nil, clitest.Route{Tool: "slicer", Args: []string{"relay-roles"}, Prefix: true, Stdout: roles})
			plan := launchPlan(t, d, `{"project":"p","item":"S1"}`)
			entries, present := plan.Lineup["architect"]
			if present != recommended {
				t.Fatalf("architect present %v, recommended %v: %+v", present, recommended, plan.Lineup)
			}
			if recommended {
				want := []runrec.LineupEntry{{Vendor: "codex", Model: "sol", Effort: "high"}, {Vendor: "claude", Model: "opus", Effort: "medium"}}
				if !reflect.DeepEqual(entries, want) || !plan.Permissions["architect"].ReadOnly || len(plan.Permissions["architect"].Allow) != 0 {
					t.Fatalf("architect plan: entries %+v, permission %+v", entries, plan.Permissions["architect"])
				}
			} else if _, present := plan.Permissions["architect"]; present {
				t.Fatal("absent architect has a permission entry")
			}
			if runs, err := store.List(); err != nil || len(runs) != 0 {
				t.Fatalf("planning created runs: %v %v", runs, err)
			}
		})
	}
}

func TestRunPlanRefusesAnArchitectRecommendationWithoutAnAdapter(t *testing.T) {
	roles := `{"roles":[{"role":"implementer","row":{"agent":"Claude Code","model":"sonnet","reasoning":"high"}},{"role":"reviewer","row":{"agent":"Claude Code","model":"opus","reasoning":"medium"}},{"role":"architect","row":{"agent":"Unknown","vendor":"Claude","model":"wrong"}}]}`
	for _, extra := range []string{"", `,"lineup":{"architect":[]}`, `,"lineup":{"architect":[{"vendor":"codex","model":"sol","effort":"high"}]}`} {
		d, _, _ := runDaemon(t, nil, clitest.Route{Tool: "slicer", Args: []string{"relay-roles"}, Prefix: true, Stdout: roles})
		_, err := d.handle(context.Background(), MethodRunPlan, json.RawMessage(`{"project":"p","item":"S1"`+extra+`}`))
		if err == nil || !strings.Contains(err.Error(), "no row with an adapter for architect") {
			t.Fatalf("unsupported architect row with %s: %v", extra, err)
		}
	}
}

func launchPlan(t *testing.T, d *Daemon, raw string) RunPlan {
	t.Helper()
	var plan RunPlan
	if err := json.Unmarshal(request(t, d, MethodRunPlan, raw), &plan); err != nil {
		t.Fatal(err)
	}
	return plan
}

func TestRunPlanAppliesLineupOverride(t *testing.T) {
	d, _, _ := runDaemon(t, nil)
	baseline := launchPlan(t, d, `{"project":"p","item":"S1"}`)
	plan := launchPlan(t, d, `{"project":"p","item":"S1","lineup":{"implementer":[{"vendor":"claude","model":"custom","effort":"max"},{"vendor":"claude","model":"backup","effort":"low"}]}}`)
	want := []runrec.LineupEntry{{Vendor: "claude", Model: "custom", Effort: "max"}, {Vendor: "claude", Model: "backup", Effort: "low"}}
	if !reflect.DeepEqual(plan.Lineup[engine.RoleImplementer], want) {
		t.Fatalf("override chain: got %+v, want %+v", plan.Lineup[engine.RoleImplementer], want)
	}
	for _, role := range []string{engine.RoleReviewer, engine.RoleGate} {
		if !reflect.DeepEqual(plan.Lineup[role], baseline.Lineup[role]) {
			t.Errorf("%s changed: %+v", role, plan.Lineup[role])
		}
	}
}

// gateMatrixRecommend is a recommend whose reviewer is Claude Code opus
// medium, then Codex gpt high. gateRow is the gate primary JSON object and
// gateAlt its alternative, or "" when the gate has no alternative.
func gateMatrixRecommend(gateRow, gateAlt string) string {
	alt := ""
	if gateAlt != "" {
		alt = `,"alternatives":[` + gateAlt + `]`
	}
	return `{"roles":[{"role":"implementer","row":{"agent":"Claude Code","model":"sonnet","reasoning":"high"}},{"role":"reviewer","row":{"agent":"Claude Code","model":"opus","reasoning":"medium"},"alternatives":[{"agent":"Codex","model":"gpt","reasoning":"high"}]},{"role":"gate","row":` + gateRow + alt + `}]}`
}

const (
	claudeOpusLowJSON    = `{"agent":"Claude Code","model":"opus","reasoning":"low"}`
	claudeOpusMediumJSON = `{"agent":"Claude Code","model":"opus","reasoning":"medium"}`
)

// TestRunPlanGateChain: the gate chain is its own rows, else the reviewer's, and
// only a reviewer override or a missing launcher changes it. A case names the
// roles the plan must hold, as the old single tests did.
func TestRunPlanGateChain(t *testing.T) {
	entry := func(vendor, model, effort string) runrec.LineupEntry {
		return runrec.LineupEntry{Vendor: vendor, Model: model, Effort: effort}
	}
	matrix := rolesRoute(gateMatrixRecommend(claudeOpusLowJSON, claudeOpusMediumJSON))
	reviewer := []runrec.LineupEntry{entry("claude", "opus", "medium"), entry("codex", "gpt", "high")}
	gate := []runrec.LineupEntry{entry("claude", "opus", "low"), entry("claude", "opus", "medium")}
	opus := []runrec.LineupEntry{entry("claude", "opus", "medium")}
	customReview := []runrec.LineupEntry{entry("claude", "custom-review", "high")}
	for _, tc := range []struct {
		name     string
		route    *clitest.Route // slicer's relay-roles answer; nil keeps the rig's
		override string         // the request's lineup field
		noLaunch bool           // PATH holds no launcher
		note     string         // the plan note must contain it
		want     map[string][]runrec.LineupEntry
		gateRO   bool
	}{
		{name: "TestRunPlanGateFollowsReviewerOverride",
			override: `,"lineup":{"reviewer":[{"vendor":"claude","model":"custom-review","effort":"high"},{"vendor":"claude","model":"backup-review","effort":"low"}]}`,
			want: map[string][]runrec.LineupEntry{
				engine.RoleReviewer: {entry("claude", "custom-review", "high"), entry("claude", "backup-review", "low")},
				engine.RoleGate:     {entry("claude", "custom-review", "high"), entry("claude", "backup-review", "low")}}},
		{name: "TestRunPlanUsesTheGateRows", route: &matrix, gateRO: true,
			want: map[string][]runrec.LineupEntry{engine.RoleReviewer: reviewer, engine.RoleGate: gate}},
		{name: "TestRunPlanGateFallsBackWithoutAGateAdapter", gateRO: true,
			route: &clitest.Route{Tool: "slicer", Args: []string{"relay-roles"}, Prefix: true, Stdout: gateMatrixRecommend(`{"agent":"Acme Agent","model":"tiny","reasoning":"low"}`, "")},
			want:  map[string][]runrec.LineupEntry{engine.RoleReviewer: reviewer, engine.RoleGate: reviewer}},
		{name: "TestRunPlanReviewerOverrideReplacesTheGateRows", route: &matrix,
			override: `,"lineup":{"reviewer":[{"vendor":"claude","model":"custom-review","effort":"high"}]}`,
			want:     map[string][]runrec.LineupEntry{engine.RoleReviewer: customReview, engine.RoleGate: customReview}},
		{name: "TestRunPlanImplementerOverrideLeavesTheGateChain", route: &matrix,
			override: `,"lineup":{"implementer":[{"vendor":"claude","model":"custom-impl","effort":"high"}]}`,
			want: map[string][]runrec.LineupEntry{engine.RoleImplementer: {entry("claude", "custom-impl", "high")},
				engine.RoleGate: gate, engine.RoleReviewer: reviewer}},
		{name: "TestRunPlanArchitectOverrideLeavesTheGateChain",
			route:    &clitest.Route{Tool: "slicer", Args: []string{"relay-roles"}, Prefix: true, Stdout: `{"roles":[{"role":"implementer","row":{"agent":"Claude Code","model":"sonnet","reasoning":"high"}},{"role":"reviewer","row":{"agent":"Claude Code","model":"opus","reasoning":"medium"},"alternatives":[{"agent":"Codex","model":"gpt","reasoning":"high"}]},{"role":"gate","row":` + claudeOpusLowJSON + `,"alternatives":[` + claudeOpusMediumJSON + `]},{"role":"architect","row":{"agent":"Codex","model":"sol","reasoning":"high"}}]}`},
			override: `,"lineup":{"architect":[{"vendor":"claude","model":"custom-arch","effort":"low"}]}`,
			want:     map[string][]runrec.LineupEntry{engine.RoleArchitect: {entry("claude", "custom-arch", "low")}, engine.RoleGate: gate}},
		{name: "TestRunPlanDropsAMissingGateLauncher", noLaunch: true, note: "skipped: launcher claude-local is not on PATH",
			route: &clitest.Route{Tool: "slicer", Args: []string{"relay-roles"}, Prefix: true, Stdout: `{"roles":[{"role":"implementer","row":{"agent":"Claude Code","model":"sonnet","reasoning":"high"}},{"role":"reviewer","row":{"agent":"Claude Code","model":"opus","reasoning":"medium"}},{"role":"gate","row":{"agent":"claude-local","model":"qwen3.8-27b","reasoning":"low"},"alternatives":[{"agent":"Claude Code","model":"opus","reasoning":"medium"}]}]}`},
			want:  map[string][]runrec.LineupEntry{engine.RoleGate: opus, engine.RoleReviewer: opus}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var routes []clitest.Route
			if tc.route != nil {
				routes = append(routes, *tc.route)
			}
			d, _, _ := runDaemon(t, nil, routes...)
			if tc.noLaunch {
				t.Setenv("PATH", t.TempDir())
			}
			plan := launchPlan(t, d, `{"project":"p","item":"S1"`+tc.override+`}`)
			for role, want := range tc.want {
				if !reflect.DeepEqual(plan.Lineup[role], want) {
					t.Errorf("%s: got %+v, want %+v", role, plan.Lineup[role], want)
				}
			}
			if tc.gateRO && !plan.Permissions[engine.RoleGate].ReadOnly {
				t.Errorf("gate permission %+v, want read-only", plan.Permissions[engine.RoleGate])
			}
			if !strings.Contains(plan.Note, tc.note) {
				t.Errorf("note %q, want it to contain %q", plan.Note, tc.note)
			}
		})
	}
}

func TestRunPlanGateFallbackKeepsTheLocalMark(t *testing.T) {
	roles := `{"roles":[{"role":"implementer","row":` + latestRow("Claude Code", "Anthropic", "sonnet", "high") + `},{"role":"reviewer","row":` + latestRow("Codex", "Local", "gpt-*-sol@latest", "high") + `},{"role":"gate","row":{"agent":"Acme Agent","model":"tiny","reasoning":"low"}}]}`
	d, _, _ := runDaemon(t, nil, rolesRoute(roles))
	useModelLists(d, map[string][]string{"codex": codexModelNames})
	_, err := d.handle(context.Background(), MethodRunPlan, json.RawMessage(`{"project":"p","item":"S1"}`))
	if err == nil || !strings.Contains(err.Error(), "lineup for gate") || !strings.Contains(err.Error(), "local models are pinned") {
		t.Fatalf("fallback must keep the local mark and refuse the gate: %v", err)
	}
}

// TestRunPlanWarnsWhenTheImplementerChainIsAllLocal checks the S1238 plan
// note (adj 963): an implementer override of only local rows is kept as it is,
// and the plan says a local failure has no cloud row to fall back to.
func TestRunPlanWarnsWhenTheImplementerChainIsAllLocal(t *testing.T) {
	const warning = "implementer chain has only local rows; a local failure has no cloud row to fall back to"
	d, _, _ := runDaemon(t, nil)
	claudeLocalOnPATH(t)
	local := launchPlan(t, d, `{"project":"p","item":"S1","lineup":{"implementer":[{"vendor":"claude-local","model":"qwen3.8-27b","effort":"low"},{"vendor":"claude-local","model":"qwen3.8-27b","effort":"medium"}]}}`)
	if !strings.Contains(local.Note, warning) {
		t.Fatalf("all-local implementer note %q, want %q", local.Note, warning)
	}
	want := []runrec.LineupEntry{{Vendor: "claude-local", Model: "qwen3.8-27b", Effort: "low"}, {Vendor: "claude-local", Model: "qwen3.8-27b", Effort: "medium"}}
	if !reflect.DeepEqual(local.Lineup[engine.RoleImplementer], want) {
		t.Fatalf("all-local implementer chain %+v, want %+v", local.Lineup[engine.RoleImplementer], want)
	}
	mixed := launchPlan(t, d, `{"project":"p","item":"S1","lineup":{"implementer":[{"vendor":"claude-local","model":"qwen3.8-27b","effort":"low"},{"vendor":"claude","model":"sonnet","effort":"high"}]}}`)
	if strings.Contains(mixed.Note, warning) {
		t.Fatalf("local then cloud implementer note %q has the all-local warning", mixed.Note)
	}
	plain := launchPlan(t, d, `{"project":"p","item":"S1"}`)
	if strings.Contains(plain.Note, warning) {
		t.Fatalf("plan without an override note %q has the all-local warning", plain.Note)
	}
}

func TestRunPlanWithoutOverrideIsUnchanged(t *testing.T) {
	d, _, _ := runDaemon(t, nil)
	want := map[string][]runrec.LineupEntry{
		engine.RoleImplementer: {{Vendor: "claude", Model: "sonnet", Effort: "high"}, {Vendor: "codex", Model: "gpt", Effort: "high"}},
		engine.RoleReviewer:    {{Vendor: "claude", Model: "opus", Effort: "medium"}},
		engine.RoleGate:        {{Vendor: "claude", Model: "opus", Effort: "medium"}},
	}
	for _, extra := range []string{"", `,"lineup":null`, `,"lineup":{}`} {
		plan := launchPlan(t, d, `{"project":"p","item":"S1"`+extra+`}`)
		if !reflect.DeepEqual(plan.Lineup, want) || plan.Budgets != (registry.Budgets{}) {
			t.Fatalf("defaults changed: lineup %+v, budgets %+v", plan.Lineup, plan.Budgets)
		}
	}
}

func TestRunPlanRefusesBadOverride(t *testing.T) {
	for name, override := range map[string]string{
		"unknown role":       `"lineup":{"unknown":[{"vendor":"claude","model":"m","effort":"high"}]}`,
		"gate":               `"lineup":{"gate":[{"vendor":"claude","model":"m","effort":"high"}]}`,
		"empty chain":        `"lineup":{"implementer":[]}`,
		"null chain":         `"lineup":{"reviewer":null}`,
		"empty model":        `"lineup":{"implementer":[{"vendor":"claude","effort":"high"}]}`,
		"empty effort":       `"lineup":{"reviewer":[{"vendor":"claude","model":"m"}]}`,
		"unsupported vendor": `"lineup":{"implementer":[{"vendor":"acme","model":"m","effort":"high"}]}`,
		"bad alternative":    `"lineup":{"implementer":[{"vendor":"claude","model":"m","effort":"high"},{"vendor":"acme","model":"m","effort":"high"}]}`,
		"alternative model":  `"lineup":{"reviewer":[{"vendor":"claude","model":"m","effort":"high"},{"vendor":"claude","effort":"low"}]}`,
		"alternative effort": `"lineup":{"reviewer":[{"vendor":"claude","model":"m","effort":"high"},{"vendor":"claude","model":"m"}]}`,
		"negative minutes":   `"budgets":{"minutes":-1}`,
		"negative tokens":    `"budgets":{"tokens":-1}`,
	} {
		for _, method := range []string{MethodRunPlan, MethodRunStart} {
			t.Run(name+"/"+method, func(t *testing.T) {
				d, store, _ := runDaemon(t, nil)
				_, err := d.handle(context.Background(), method, json.RawMessage(`{"project":"p","item":"S1",`+override+`}`))
				var wireErr *ipc.Error
				if !errors.As(err, &wireErr) || wireErr.Code != "bad_params" {
					t.Errorf("want bad_params, got %v", err)
				}
				if runs, err := store.List(); err != nil || len(runs) != 0 {
					t.Errorf("invalid override created run: %v %v", runs, err)
				}
				for _, call := range lastFake.CallsTo("slicer") {
					// The read of slicer's check_command (S246) comes before the override is checked.
					if len(call.Args) >= 2 && call.Args[0] == "config" && call.Args[1] == "check_command" {
						continue
					}
					if len(call.Args) < 2 || call.Args[0] != "relay-roles" || (call.Args[1] != "recommend" && call.Args[1] != "show") {
						t.Errorf("invalid override caused slicer call: %v", call.Args)
					}
				}
				if calls := lastFake.CallsTo("git"); len(calls) != 0 {
					t.Errorf("invalid override caused git calls: %v", calls)
				}
			})
		}
	}
}

func TestRunPlanNormalisesVendorCase(t *testing.T) {
	d, _, _ := runDaemon(t, nil)
	plan := launchPlan(t, d, `{"project":"p","item":"S1","lineup":{"implementer":[{"vendor":"Claude","model":"custom","effort":"max"},{"vendor":" CLAUDE ","model":"backup","effort":"low"}],"reviewer":[{"vendor":"Claude","model":"rev","effort":"high"}]}}`)
	wantImplementer := []runrec.LineupEntry{{Vendor: "claude", Model: "custom", Effort: "max"}, {Vendor: "claude", Model: "backup", Effort: "low"}}
	if !reflect.DeepEqual(plan.Lineup[engine.RoleImplementer], wantImplementer) {
		t.Fatalf("implementer: got %+v, want %+v", plan.Lineup[engine.RoleImplementer], wantImplementer)
	}
	wantReviewer := []runrec.LineupEntry{{Vendor: "claude", Model: "rev", Effort: "high"}}
	for _, role := range []string{engine.RoleReviewer, engine.RoleGate} {
		if !reflect.DeepEqual(plan.Lineup[role], wantReviewer) {
			t.Errorf("%s: got %+v, want %+v", role, plan.Lineup[role], wantReviewer)
		}
	}
}

func TestRunPlanUnsupportedVendorListsTheVendors(t *testing.T) {
	d, _, _ := runDaemon(t, nil)
	for _, method := range []string{MethodRunPlan, MethodRunStart} {
		_, err := d.handle(context.Background(), method, json.RawMessage(`{"project":"p","item":"S1","lineup":{"implementer":[{"vendor":"acme","model":"m","effort":"high"}]}}`))
		var wireErr *ipc.Error
		want := `unsupported vendor "acme" for implementer; use ` + strings.Join(Vendors(), ", ")
		if !errors.As(err, &wireErr) || wireErr.Code != "bad_params" || !strings.Contains(wireErr.Message, want) {
			t.Errorf("%s: got %v, want bad_params with %q", method, err, want)
		}
	}
}

func setLaunchBudgets(t *testing.T, d *Daemon, budgets registry.Budgets) {
	t.Helper()
	f, err := d.loadRegistry()
	if err != nil {
		t.Fatal(err)
	}
	f.Projects[0].Budgets = budgets
	if err := registry.Save(d.cfg.RegistryPath, f); err != nil {
		t.Fatal(err)
	}
}

func TestRunPlanBudgetsFallBackPerField(t *testing.T) {
	for name, tc := range map[string]struct {
		raw  string
		want registry.Budgets
	}{
		"absent":  {``, registry.Budgets{Minutes: 60, Tokens: 10000}},
		"null":    {`,"budgets":null`, registry.Budgets{Minutes: 60, Tokens: 10000}},
		"zero":    {`,"budgets":{}`, registry.Budgets{Minutes: 60, Tokens: 10000}},
		"minutes": {`,"budgets":{"minutes":90}`, registry.Budgets{Minutes: 90, Tokens: 10000}},
		"tokens":  {`,"budgets":{"tokens":20000}`, registry.Budgets{Minutes: 60, Tokens: 20000}},
		"both":    {`,"budgets":{"minutes":90,"tokens":20000}`, registry.Budgets{Minutes: 90, Tokens: 20000}},
	} {
		t.Run(name, func(t *testing.T) {
			d, _, _ := runDaemon(t, nil)
			setLaunchBudgets(t, d, registry.Budgets{Minutes: 60, Tokens: 10000})
			plan := launchPlan(t, d, `{"project":"p","item":"S1"`+tc.raw+`}`)
			if plan.Budgets != tc.want {
				t.Fatalf("budgets: got %+v, want %+v", plan.Budgets, tc.want)
			}
		})
	}
}

func TestRunStartRecordsOverridesInRunJSON(t *testing.T) {
	d, store, _ := runDaemon(t, func(ctx context.Context, _ engine.Request) (engine.Result, error) {
		<-ctx.Done()
		return engine.Result{}, ctx.Err()
	})
	setLaunchBudgets(t, d, registry.Budgets{Minutes: 60, Tokens: 10000})
	raw := `{"project":"p","item":"S1","lineup":{"implementer":[{"vendor":"claude","model":"custom","effort":"max"},{"vendor":"claude","model":"backup","effort":"low"}],"reviewer":[{"vendor":"claude","model":"custom-review","effort":"high"}]},"budgets":{"minutes":90}}`
	plan := launchPlan(t, d, raw)
	var params map[string]json.RawMessage
	if err := json.Unmarshal([]byte(raw), &params); err != nil {
		t.Fatal(err)
	}
	params["expected"], _ = json.Marshal(plan)
	confirmed, err := json.Marshal(params)
	if err != nil {
		t.Fatal(err)
	}
	var rec runrec.Record
	if err := json.Unmarshal(request(t, d, MethodRunStart, string(confirmed)), &rec); err != nil {
		t.Fatal(err)
	}
	run, err := store.Open(rec.ID)
	if err != nil {
		t.Fatal(err)
	}
	for _, got := range []runrec.Record{rec, run.Snapshot()} {
		if !reflect.DeepEqual(got.Lineup, plan.Lineup) || got.Lineup[engine.RoleImplementer][0].Model != "custom" || got.Lineup[engine.RoleReviewer][0].Model != "custom-review" || got.Budgets != (registry.Budgets{Minutes: 90, Tokens: 10000}) {
			t.Fatalf("launch values not recorded: lineup %+v, budgets %+v", got.Lineup, got.Budgets)
		}
	}
}

func TestRunStartExpectedCoversOverrides(t *testing.T) {
	for name, changed := range map[string]string{
		"lineup":      `"lineup":{"implementer":[{"vendor":"claude","model":"changed","effort":"high"},{"vendor":"claude","model":"backup","effort":"low"}]}`,
		"alternative": `"lineup":{"implementer":[{"vendor":"claude","model":"custom","effort":"high"},{"vendor":"claude","model":"changed","effort":"low"}]}`,
		"budgets":     `"budgets":{"tokens":20000}`,
	} {
		t.Run(name, func(t *testing.T) {
			d, store, _ := runDaemon(t, nil)
			plan := launchPlan(t, d, `{"project":"p","item":"S1","lineup":{"implementer":[{"vendor":"claude","model":"custom","effort":"high"},{"vendor":"claude","model":"backup","effort":"low"}]}}`)
			shown, err := json.Marshal(plan)
			if err != nil {
				t.Fatal(err)
			}
			// Keep the original chain when only the budgets change.
			lineup := ""
			if name == "budgets" {
				lineup = `,"lineup":{"implementer":[{"vendor":"claude","model":"custom","effort":"high"},{"vendor":"claude","model":"backup","effort":"low"}]}`
			}
			_, err = d.handle(context.Background(), MethodRunStart, json.RawMessage(`{"project":"p","item":"S1","expected":`+string(shown)+`,`+changed+lineup+`}`))
			if err == nil || !strings.Contains(err.Error(), "plan changed") {
				t.Errorf("changed override accepted: %v", err)
			}
			if runs, err := store.List(); err != nil || len(runs) != 0 {
				t.Errorf("changed plan created run: %v %v", runs, err)
			}
		})
	}
}

func TestRunOverrideWritesNoMatrix(t *testing.T) {
	d, _, _ := runDaemon(t, nil)
	before, err := os.ReadFile(d.cfg.RegistryPath)
	if err != nil {
		t.Fatal(err)
	}
	baseline := launchPlan(t, d, `{"project":"p","item":"S1"}`)
	request(t, d, MethodRunStart, `{"project":"p","item":"S1","lineup":{"implementer":[{"vendor":"claude","model":"custom","effort":"high"}]},"budgets":{"minutes":90}}`)
	d.closeRuns()
	for _, call := range lastFake.CallsTo("slicer") {
		if call.Args[0] == "relay-roles" && (len(call.Args) < 2 || (call.Args[1] != "recommend" && call.Args[1] != "show")) {
			t.Errorf("matrix write: %v", call.Args)
		}
	}
	after, err := os.ReadFile(d.cfg.RegistryPath)
	if err != nil {
		t.Fatal(err)
	}
	if string(after) != string(before) {
		t.Fatal("launch changed the registry")
	}
	if next := launchPlan(t, d, `{"project":"p","item":"S1"}`); !reflect.DeepEqual(next, baseline) {
		t.Fatalf("launch changed defaults: got %+v, want %+v", next, baseline)
	}
}
func TestRunStartAnswerApproveThroughDaemon(t *testing.T) {
	runner := roundRunner(func(_ context.Context, r engine.Request) (engine.Result, error) {
		report := "Tests: 1 passed, 0 failed\n\n## Owner needed\nnone\n"
		if r.Role == engine.RoleImplementer && !strings.Contains(r.Brief, "## Finish step") && !strings.Contains(r.Brief, "use stdlib") {
			report = "Tests: 1 passed, 0 failed\n\n## Owner needed\nWhich library?\n"
		}
		if r.Role == engine.RoleReviewer {
			report = "(A): nothing\n(B): nothing\n(D): nothing\n\n## Owner needed\nnone\n"
		}
		if r.Role == engine.RoleGate {
			report = "VERDICT: PASS\n" + report
		}
		return engine.Result{Exit: engine.ExitOK, Session: "session", Report: report}, nil
	})
	d, store, _ := runDaemon(t, runner)
	b := request(t, d, "run.start", `{"project":"p","item":"S1","well_specified":true,"split":false}`)
	var rec runrec.Record
	if err := json.Unmarshal(b, &rec); err != nil {
		t.Fatal(err)
	}
	waitState(t, store, rec.ID, runrec.StatePaused)
	waitIdle(t, d, rec.ID)
	request(t, d, "run.answer", fmt.Sprintf(`{"run":%q,"text":"use stdlib"}`, rec.ID))
	waitState(t, store, rec.ID, runrec.StateAwaitingApproval)
	waitIdle(t, d, rec.ID)
	b = request(t, d, "run.approve", fmt.Sprintf(`{"run":%q}`, rec.ID))
	if !strings.Contains(string(b), `"state":"committed"`) || !strings.Contains(string(b), `"sha":"abc123"`) {
		t.Fatalf("approval did not commit: %s", b)
	}
}
func TestDaemonStopCancelsAnActiveRole(t *testing.T) {
	started := make(chan struct{})
	killed := make(chan struct{})
	d, store, _ := runDaemon(t, func(ctx context.Context, r engine.Request) (engine.Result, error) {
		close(started)
		<-ctx.Done()
		close(killed)
		return engine.Result{}, ctx.Err()
	})
	b := request(t, d, "run.start", `{"project":"p","item":"S1"}`)
	var rec runrec.Record
	json.Unmarshal(b, &rec)
	select {
	case <-started:
	case <-time.After(testWait):
		t.Fatal("role did not start")
	}
	b = request(t, d, "run.stop", fmt.Sprintf(`{"run":%q}`, rec.ID))
	select {
	case <-killed:
	default:
		t.Fatal("stop returned before role was killed")
	}
	if !strings.Contains(string(b), `"state":"stopped"`) {
		t.Fatalf("stop: %s", b)
	}
	stopped := waitState(t, store, rec.ID, runrec.StateStopped)
	for _, role := range stopped.Roles {
		if role.Running() {
			t.Fatalf("stopped role is still running: %+v", role)
		}
	}
}

// holdProc keeps a surviving process group alive until the test frees it, so
// the stop job stays in flight.
type holdProc struct {
	killing chan struct{}
	release chan struct{}
}

func (p holdProc) Alive(int) bool { return true }
func (p holdProc) Kill(int) error {
	close(p.killing)
	<-p.release
	return nil
}

// stopOutcome is what one owner stop returned.
type stopOutcome struct {
	rec runrec.Record
	err error
}

// stopInBackground sends an owner stop without waiting for it.
func stopInBackground(d *Daemon, id string) <-chan stopOutcome {
	out := make(chan stopOutcome, 1)
	go func() {
		rec, err := d.ownerRun(context.Background(), MethodRunStop, RunAction{Run: id})
		out <- stopOutcome{rec, err}
	}()
	return out
}

func awaitStop(t *testing.T, out <-chan stopOutcome) stopOutcome {
	t.Helper()
	select {
	case o := <-out:
		return o
	case <-time.After(testWait):
		t.Fatal("stop did not return")
	}
	return stopOutcome{}
}

func TestSecondStopJoinsTheInFlightStop(t *testing.T) {
	d, store, p := runDaemon(t, nil)
	hold := holdProc{killing: make(chan struct{}), release: make(chan struct{})}
	free := sync.OnceFunc(func() { close(hold.release) })
	t.Cleanup(free)
	d.runs.deps.Proc = hold
	run, err := store.Create(runrec.Record{ID: "busy", Project: p.Name, State: runrec.StateImplement, RelayRun: "relay-1",
		Roles: []runrec.RoleRecord{{Role: "implementer", PGID: 4242, StartedAt: time.Now()}}})
	if err != nil {
		t.Fatal(err)
	}
	r := &managedRun{engine: engine.Load(d.runDeps(p), p, run)}
	d.runs.mu.Lock()
	d.runs.runs["busy"] = r
	// The role blocks until the first stop cancels it. Its process group
	// survives, so the stop job has to kill it.
	d.launchRun(r, func(ctx context.Context) error { <-ctx.Done(); return ctx.Err() })
	d.runs.mu.Unlock()
	first := stopInBackground(d, "busy")
	select {
	case <-hold.killing:
	case <-time.After(testWait):
		t.Fatal("stop job did not reach the kill")
	}
	second := stopInBackground(d, "busy")
	time.Sleep(100 * time.Millisecond) // the second stop must arrive before the kill returns
	free()
	a, b := awaitStop(t, first), awaitStop(t, second)
	if a.err != nil {
		t.Fatalf("first stop: %v", a.err)
	}
	if b.err != nil {
		t.Fatalf("second stop: %v, want the first stop's record", b.err)
	}
	if !reflect.DeepEqual(a.rec, b.rec) || a.rec.State != runrec.StateStopped {
		t.Fatalf("second stop returned %+v, want the first stop's %+v", b.rec, a.rec)
	}
	// A cancelled job context fails the relay end write, and the record keeps the failure.
	ended := false
	for _, w := range a.rec.Writes {
		if len(w.Argv) > 1 && w.Argv[0] == "relay-run" && w.Argv[1] == "end" {
			ended = true
			if w.Error != "" {
				t.Fatalf("stop job context was cancelled: %s", w.Error)
			}
		}
	}
	if !ended {
		t.Fatalf("stop job did not end the relay: %+v", a.rec.Writes)
	}
}
func TestSecondStopJoinsAStopStillWaiting(t *testing.T) {
	d, store, p := runDaemon(t, nil)
	run, err := store.Create(runrec.Record{ID: "waiting", Project: p.Name, State: runrec.StateImplement})
	if err != nil {
		t.Fatal(err)
	}
	r := &managedRun{engine: engine.Load(d.runDeps(p), p, run)}
	release := make(chan struct{})
	free := sync.OnceFunc(func() { close(release) })
	t.Cleanup(free)
	d.runs.mu.Lock()
	d.runs.runs["waiting"] = r
	// The role blocks past its cancel, so the first stop waits for it.
	d.launchRun(r, func(ctx context.Context) error { <-ctx.Done(); <-release; return ctx.Err() })
	d.runs.mu.Unlock()
	first := stopInBackground(d, "waiting")
	deadline := time.Now().Add(testWait)
	for {
		d.runs.mu.Lock()
		waiting := r.stopping
		d.runs.mu.Unlock()
		if waiting {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("first stop did not wait for its role")
		}
		time.Sleep(time.Millisecond)
	}
	second := stopInBackground(d, "waiting")
	time.Sleep(100 * time.Millisecond) // the second stop must arrive before the role is freed
	free()
	a, b := awaitStop(t, first), awaitStop(t, second)
	if a.err != nil {
		t.Fatalf("first stop: %v", a.err)
	}
	if b.err != nil {
		t.Fatalf("second stop: %v, want the first stop's record", b.err)
	}
	if !reflect.DeepEqual(a.rec, b.rec) || a.rec.State != runrec.StateStopped {
		t.Fatalf("second stop returned %+v, want the first stop's %+v", b.rec, a.rec)
	}
}
func TestStopOfAFinishedRunNamesItsState(t *testing.T) {
	d, store, p := runDaemon(t, nil)
	run, err := store.Create(runrec.Record{ID: "finished", Project: p.Name, State: runrec.StateImplement})
	if err != nil {
		t.Fatal(err)
	}
	d.runs.mu.Lock()
	d.runs.runs["finished"] = &managedRun{engine: engine.Load(d.runDeps(p), p, run)}
	d.runs.mu.Unlock()
	first, err := d.ownerRun(context.Background(), MethodRunStop, RunAction{Run: "finished"})
	if err != nil || first.State != runrec.StateStopped {
		t.Fatalf("first stop: %+v, %v", first, err)
	}
	// The run has finished, so a later stop is an error and does not join the old stop.
	_, err = d.ownerRun(context.Background(), MethodRunStop, RunAction{Run: "finished"})
	if err == nil || !strings.Contains(err.Error(), "already") || !strings.Contains(err.Error(), runrec.StateStopped) {
		t.Fatalf("stop after the run finished: %v, want an error naming %s", err, runrec.StateStopped)
	}
}
func TestFailedStopHandleDoesNotJoinALaterJob(t *testing.T) {
	d, store, p := runDaemon(t, nil)
	run, err := store.Create(runrec.Record{ID: "failed", Project: p.Name, State: runrec.StateImplement})
	if err != nil {
		t.Fatal(err)
	}
	r := &managedRun{engine: engine.Load(d.runDeps(p), p, run)}
	cancelled := make(chan struct{})
	d.runs.mu.Lock()
	d.runs.runs["failed"] = r
	// An earlier stop failed and left its handle behind. The run is not final.
	failed := &stopCall{started: make(chan struct{})}
	failed.abandon(errors.New("reconcile failed"))
	r.stop = failed
	// A later job starts as a queued run does. It blocks until a stop cancels it.
	d.launchRun(r, func(ctx context.Context) error { <-ctx.Done(); close(cancelled); return ctx.Err() })
	d.runs.mu.Unlock()
	o := awaitStop(t, stopInBackground(d, "failed"))
	if o.err != nil {
		t.Fatalf("stop joined the failed stop: %v", o.err)
	}
	if o.rec.State != runrec.StateStopped {
		t.Fatalf("stop returned %+v, want a fresh stopped record", o.rec)
	}
	select {
	case <-cancelled:
	default:
		t.Fatal("stop returned without cancelling the later job")
	}
}
func TestStatusIncludesEngineWaitsAndNeedsYou(t *testing.T) {
	d, store, p := runDaemon(t, nil)
	for _, s := range []string{runrec.StateAwaitingApproval, runrec.StatePaused, runrec.StateStopped, runrec.StateCommitted} {
		_, err := store.Create(runrec.Record{ID: s, Item: s, Project: p.Name, State: s, Reason: "owner action"})
		if err != nil {
			t.Fatal(err)
		}
	}
	b := request(t, d, "status", `{"project":"p"}`)
	if !strings.Contains(string(b), `"needs_you":3`) || !strings.Contains(string(b), `"state":"awaiting-approval"`) || !strings.Contains(string(b), `"wait":"owner action"`) {
		t.Fatalf("status: %s", b)
	}
}

// A landing whose re-check was red had a fix round; the row carries the count
// so `ork status` can say the next approval is a repeat (S238).
func TestEngineRunRowCarriesLandFixes(t *testing.T) {
	d, store, p := runDaemon(t, nil)
	for id, fixes := range map[string]int{"again": 1, "first": 0} {
		if _, err := store.Create(runrec.Record{ID: id, Item: id, Project: p.Name, State: runrec.StateAwaitingApproval, LandFixes: fixes}); err != nil {
			t.Fatal(err)
		}
	}
	b := request(t, d, "status", `{"project":"p"}`)
	var reply struct {
		Projects []struct {
			EngineRuns []json.RawMessage `json:"engine_runs"`
		} `json:"projects"`
	}
	if err := json.Unmarshal(b, &reply); err != nil || len(reply.Projects) != 1 {
		t.Fatalf("status: %s (%v)", b, err)
	}
	seen := 0
	for _, raw := range reply.Projects[0].EngineRuns {
		var row source.EngineRun
		if err := json.Unmarshal(raw, &row); err != nil {
			t.Fatal(err)
		}
		want := map[string]int{"again": 1, "first": 0}[row.ID]
		if row.LandFixes != want {
			t.Errorf("%s: LandFixes %d, want %d", row.ID, row.LandFixes, want)
		}
		if has := strings.Contains(string(raw), "land_fixes"); has != (want > 0) {
			t.Errorf("%s: land_fixes in the JSON = %v: %s", row.ID, has, raw)
		}
		seen++
	}
	if seen != 2 {
		t.Fatalf("%d rows, want 2: %s", seen, b)
	}
}

// The status row carries ReviewEachSliver when the stored sliver record has
// it, and omits the key when it does not (S1601, *proposed*).
func TestEngineRunRowCarriesReviewEachSliver(t *testing.T) {
	d, store, p := runDaemon(t, nil)
	for id, each := range map[string]bool{"each": true, "batched": false} {
		if _, err := store.Create(runrec.Record{ID: id, Item: id, Project: p.Name, State: runrec.StateImplement, Chain: "chain-1", SliverIndex: 2, SliverCount: 3, ReviewEachSliver: each}); err != nil {
			t.Fatal(err)
		}
	}
	b := request(t, d, "status", `{"project":"p"}`)
	var reply struct {
		Projects []struct {
			EngineRuns []json.RawMessage `json:"engine_runs"`
		} `json:"projects"`
	}
	if err := json.Unmarshal(b, &reply); err != nil || len(reply.Projects) != 1 {
		t.Fatalf("status: %s (%v)", b, err)
	}
	seen := 0
	for _, raw := range reply.Projects[0].EngineRuns {
		var row source.EngineRun
		if err := json.Unmarshal(raw, &row); err != nil {
			t.Fatal(err)
		}
		want := map[string]bool{"each": true, "batched": false}[row.ID]
		if row.ReviewEachSliver != want {
			t.Errorf("%s: ReviewEachSliver %t, want %t", row.ID, row.ReviewEachSliver, want)
		}
		if has := strings.Contains(string(raw), "review_each_sliver"); has != want {
			t.Errorf("%s: review_each_sliver in the JSON = %v: %s", row.ID, has, raw)
		}
		seen++
	}
	if seen != 2 {
		t.Fatalf("%d rows, want 2: %s", seen, b)
	}
}

// The row names the command of the newest check row, so a status says whether
// the round command or the full command ran last (S285, *proposed*).
func TestEngineRunRowCarriesTheNewestCheck(t *testing.T) {
	d, store, p := runDaemon(t, nil)
	checks := []runrec.CheckRecord{
		{Round: 1, Command: "fast", OK: true, Log: "checks-1.log"},
		{Round: 1, Command: "full", OK: false, Log: "checks-full-1.log"},
	}
	if _, err := store.Create(runrec.Record{ID: "with", Item: "S1", Project: p.Name, State: runrec.StateImplement, Round: 2, Checks: checks}); err != nil {
		t.Fatal(err)
	}
	if _, err := store.Create(runrec.Record{ID: "without", Item: "S2", Project: p.Name, State: runrec.StateImplement}); err != nil {
		t.Fatal(err)
	}
	b := request(t, d, "status", `{"project":"p"}`)
	var reply struct {
		Projects []struct {
			EngineRuns []source.EngineRun `json:"engine_runs"`
		} `json:"projects"`
	}
	if err := json.Unmarshal(b, &reply); err != nil || len(reply.Projects) != 1 {
		t.Fatalf("status: %s (%v)", b, err)
	}
	seen := 0
	for _, row := range reply.Projects[0].EngineRuns {
		switch row.ID {
		case "with":
			want := &source.EngineCheck{Round: 1, Command: "full", OK: false, Log: "checks-full-1.log"}
			if !reflect.DeepEqual(row.LastCheck, want) {
				t.Errorf("last check %+v, want %+v", row.LastCheck, want)
			}
		case "without":
			if row.LastCheck != nil {
				t.Errorf("a run with no check has last check %+v", row.LastCheck)
			}
		}
		seen++
	}
	if seen != 2 {
		t.Fatalf("%d rows, want 2: %s", seen, b)
	}
}

func TestActiveRunInhibitsDaemonIdleExit(t *testing.T) {
	d, store, p := runDaemon(t, nil)
	_, err := store.Create(runrec.Record{ID: "active", Project: p.Name, State: runrec.StateImplement})
	if err != nil {
		t.Fatal(err)
	}
	clock := &fakeClock{}
	exited := false
	idle := &idleTimer{clock: clock, timeout: func() time.Duration { return time.Minute }, waveRunning: d.activeRuns, onIdle: func() { exited = true }}
	idle.start()
	defer idle.stop()
	clock.Advance(time.Minute)
	if exited {
		t.Fatal("daemon idle-exited during active run")
	}
}

func TestRecoveredRunCanBeStoppedAndActiveRunIsPaused(t *testing.T) {
	d, store, p := runDaemon(t, nil)
	_, err := store.Create(runrec.Record{ID: "interrupted", Project: p.Name, State: runrec.StateImplement})
	if err != nil {
		t.Fatal(err)
	}
	if err := d.recoverRuns(context.Background()); err != nil {
		t.Fatal(err)
	}
	rec := waitState(t, store, "interrupted", runrec.StatePaused)
	if rec.Pending == nil || rec.Pending.Kind != runrec.PendingInterrupted {
		t.Fatalf("recovery: %+v", rec)
	}
	b := request(t, d, "run.stop", `{"run":"interrupted"}`)
	if !strings.Contains(string(b), `"state":"stopped"`) {
		t.Fatalf("recovered stop: %s", b)
	}
}

// Seed through JSON to exercise the durable marker across daemon instances.
func rebuildResumeRecord(t *testing.T, store *runrec.Store, p registry.Project, marked bool) {
	t.Helper()
	raw := fmt.Sprintf(`{"id":"rebuild","project":%q,"item":"S1","worktree":%q,"state":"paused","round":1,"rebuild_resume":%t,"pending":{"kind":"interrupted","state":%q,"role":"implementer","round":1},"lineup":{"implementer":[{"vendor":"claude","model":"sonnet"}],"reviewer":[{"vendor":"claude","model":"sonnet"}]}}`, p.Name, filepath.Join(p.Path, ".worktrees", "S1"), marked, runrec.StateImplement)
	var rec runrec.Record
	if err := json.Unmarshal([]byte(raw), &rec); err != nil {
		t.Fatal(err)
	}
	if _, err := store.Create(rec); err != nil {
		t.Fatal(err)
	}
}

func rebuildMarker(t *testing.T, store *runrec.Store, id string) bool {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(store.RunDir(id), "run.json"))
	if err != nil {
		t.Fatal(err)
	}
	var rec struct {
		RebuildResume bool `json:"rebuild_resume"`
	}
	if err := json.Unmarshal(b, &rec); err != nil {
		t.Fatal(err)
	}
	return rec.RebuildResume
}

func recoverRebuildDaemon(t *testing.T, d *Daemon) {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	if err := d.recoverRuns(ctx); err != nil {
		t.Fatal(err)
	}
}

func rebuildResumeRunner(started chan<- engine.Request) roundRunner {
	return func(ctx context.Context, req engine.Request) (engine.Result, error) {
		started <- req
		<-ctx.Done()
		return engine.Result{}, ctx.Err()
	}
}

func TestRebuildHeldRunResumesAtStart(t *testing.T) {
	started := make(chan engine.Request, 1)
	d, store, p := runDaemon(t, rebuildResumeRunner(started))
	rebuildResumeRecord(t, store, p, true)
	recoverRebuildDaemon(t, d)
	select {
	case req := <-started:
		r, _ := store.Open("rebuild")
		if req.Role != engine.RoleImplementer || r.Snapshot().State != runrec.StateImplement {
			t.Fatalf("resumed role/state = %s/%s, want implementer/implement", req.Role, r.Snapshot().State)
		}
	case <-time.After(testWait):
		t.Fatal("marked run did not resume its implementer at startup")
	}
	if rebuildMarker(t, store, "rebuild") {
		t.Fatal("successful resume kept the rebuild marker")
	}
}

func TestUnmarkedInterruptedRunStillWaits(t *testing.T) {
	started := make(chan engine.Request, 1)
	d, store, p := runDaemon(t, rebuildResumeRunner(started))
	rebuildResumeRecord(t, store, p, false)
	recoverRebuildDaemon(t, d)
	r, _ := store.Open("rebuild")
	rec := r.Snapshot()
	if rec.State != runrec.StatePaused || rec.Pending == nil || rec.Pending.Kind != runrec.PendingInterrupted || len(rec.Roles) != 0 || rec.Resume != nil {
		t.Fatalf("unmarked interrupted run resumed: %+v", rec)
	}
}

func TestRebuildMarkerRetriedOnlyOnce(t *testing.T) {
	d, store, p := runDaemon(t, retryRunner)
	d.runs.deps.Check = func(context.Context, string, string, time.Duration) (engine.CheckOutput, error) {
		return engine.CheckOutput{}, context.DeadlineExceeded
	}
	rebuildResumeRecord(t, store, p, true)
	recoverRebuildDaemon(t, d)
	waitIdle(t, d, "rebuild")
	r, _ := store.Open("rebuild")
	first := r.Snapshot()
	if len(first.Roles) != 1 || first.State != runrec.StatePaused || first.Pending == nil || first.Pending.Kind != runrec.PendingError {
		t.Fatalf("marked run did not attempt and fail its retry: %+v", first)
	}
	if rebuildMarker(t, store, "rebuild") {
		t.Error("failed retry kept the rebuild marker")
	}
	d.closeRuns()
	deps := d.runs.deps
	deps.Hold, deps.Wake, deps.Vendors = nil, nil, nil
	d2 := New(Config{Paths: d.cfg.Paths, RegistryPath: d.cfg.RegistryPath, Source: &stubSource{}, Engine: &deps})
	t.Cleanup(d2.cache.Close)
	t.Cleanup(d2.closeRuns)
	recoverRebuildDaemon(t, d2)
	waitIdle(t, d2, "rebuild")
	r, err := store.Open("rebuild")
	if err != nil {
		t.Fatal(err)
	}
	if got := r.Snapshot(); !reflect.DeepEqual(got, first) {
		t.Fatalf("failed retry ran again at next startup: %+v", got)
	}
}

func TestRebuildExitMarksOnlyHeldRuns(t *testing.T) {
	d, store, p := runDaemon(t, nil)
	pausedRun(t, d, store, p, "held")
	for _, state := range []string{runrec.StatePaused, runrec.StateQueued, runrec.StateAwaitingApproval} {
		pausedRun(t, d, store, p, state)
		r, _ := store.Open(state)
		if err := r.Update(func(rec *runrec.Record) { rec.State = state }); err != nil {
			t.Fatal(err)
		}
	}
	d.runs.deps.Hold.Set(true)
	request(t, d, MethodRunRetry, `{"run":"held","no_wait":true}`)
	waitFor(t, "held role start", func() bool { return engineRunWait(d, "held") == engine.HoldReason })
	if !d.exitForRebuild(func(context.Context) error { return nil }) {
		t.Fatal("rebuild exit refused held runs")
	}
	if !rebuildMarker(t, store, "held") {
		t.Error("held run has no durable rebuild marker")
	}
	for _, state := range []string{runrec.StatePaused, runrec.StateQueued, runrec.StateAwaitingApproval} {
		if rebuildMarker(t, store, state) {
			t.Errorf("resting run %s marked for rebuild", state)
		}
	}
}

func TestRebuildMarkerWriteFailureStillExits(t *testing.T) {
	d, store, p := runDaemon(t, nil)
	pausedRun(t, d, store, p, "held")
	d.runs.deps.Hold.Set(true)
	request(t, d, MethodRunRetry, `{"run":"held","no_wait":true}`)
	waitFor(t, "held role start", func() bool { return engineRunWait(d, "held") == engine.HoldReason })

	// The engine retains its open record. Replacing its directory with a file
	// makes Update fail without depending on permission bits or privileges.
	dir := store.RunDir("held")
	saved := filepath.Join(t.TempDir(), "held")
	if err := os.Rename(dir, saved); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := os.Remove(dir); err != nil && !errors.Is(err, os.ErrNotExist) {
			t.Error(err)
		}
		if err := os.Rename(saved, dir); err != nil {
			t.Error(err)
		}
	})
	if err := os.WriteFile(dir, []byte("not a directory"), 0o600); err != nil {
		t.Fatal(err)
	}
	exited := captureExit(d)
	didExit := d.exitForRebuild(func(context.Context) error { return nil })
	signalled := false
	select {
	case <-exited:
		signalled = true
	default:
	}
	if !didExit || !signalled {
		t.Fatalf("marker write failure blocked rebuild exit: returned %t, stop signalled %t", didExit, signalled)
	}
}

func TestTwoOpenTUIsShareCLIReads(t *testing.T) {
	e := newEnv(t)
	e.writeRegistry(t, 0, registry.Project{Name: "alpha", Path: "/p/alpha", Adj: true})
	fake := clitest.Install(t,
		// Items, goals and runs are read with one batched snapshot call (S335).
		clitest.Route{Tool: "slicer", Args: []string{"snapshot"}, Prefix: true,
			Stdout: `{"snapshot":2,"projects":[{"root":"/p/alpha","revision":"r","parts":{` +
				`"items":{"revision":"i","fingerprint":null,"value":[{"id":"S1","title":"shared"}]},` +
				`"goals":{"revision":"g","fingerprint":null,"value":{}},` +
				`"runs":{"revision":"u","fingerprint":null,"value":{"runs":[]}}},"error":null}]}`},
		clitest.Route{Tool: "slicer", Args: []string{"relay-run"}, Prefix: true, Stdout: `{"runs":[]}`},
		clitest.Route{Tool: "adj", Prefix: true, Stdout: `{"records":[]}`},
		clitest.Route{Tool: "git", Prefix: true, Stdout: "head\n"},
	)
	direct := source.NewDirect(slicercli.Client{Bin: fake.Bin("slicer")}, adjcli.Client{Bin: fake.Bin("adj")})
	direct.Git = fake.Bin("git")
	e.fetch = direct
	e.start(t)
	ctx := context.Background()
	f1, f2 := NewFeed(e.paths.Socket), NewFeed(e.paths.Socket)
	defer f1.Close()
	defer f2.Close()
	if err := f1.Focus(ctx, []string{"alpha"}); err != nil {
		t.Fatal(err)
	}
	c1, c2 := e.dial(t), e.dial(t)
	s1 := c1.Snapshot(ctx, registry.Project{Name: "alpha"})
	if err := f2.Focus(ctx, []string{"alpha"}); err != nil {
		t.Fatal(err)
	}
	s2 := c2.Snapshot(ctx, registry.Project{Name: "alpha"})
	if len(s1.Items.Value) != 1 || len(s2.Items.Value) != 1 || s1.Items.Value[0].ID != "S1" || s2.Items.Value[0].ID != "S1" {
		t.Fatalf("TUI snapshots: %+v %+v", s1.Items, s2.Items)
	}
	settle()
	board := 0
	for _, call := range fake.CallsTo("slicer") {
		if call.Args[0] == "relay-run" && !slices.Contains(call.Args, "--active") {
			board++
		}
	}
	if board != 2 {
		t.Fatalf("board reads %d, want one per snapshot", board)
	}
	for verb, want := range map[string]int{"snapshot": 1, "list": 0, "goals": 0} {
		n := 0
		for _, call := range fake.CallsTo("slicer") {
			if call.Args[0] == verb {
				n++
			}
		}
		if n != want {
			t.Fatalf("two open TUIs: %s invoked %d times, want %d (one shared batched read)", verb, n, want)
		}
	}
	for _, call := range fake.CallsTo("slicer") {
		if call.Args[0] == "relay-run" && slices.Contains(call.Args, "--active") {
			t.Fatalf("the active runs were read apart from the batch: %v", call.Args)
		}
	}
}

func TestChangedConfirmationPlanCannotStart(t *testing.T) {
	d, _, _ := runDaemon(t, nil)
	_, err := d.handle(context.Background(), "run.start", json.RawMessage(`{"project":"p","item":"S1","expected":{"item":"S1","branch":"stale"}}`))
	if err == nil || !strings.Contains(err.Error(), "plan changed") {
		t.Fatalf("changed plan: %v", err)
	}
}

func TestRecoveryIgnoresFinishedRunsFromRemovedProjects(t *testing.T) {
	d, store, _ := runDaemon(t, nil)
	for _, state := range []string{runrec.StateCommitted, runrec.StateStopped} {
		if _, err := store.Create(runrec.Record{ID: state, Project: "removed", State: state}); err != nil {
			t.Fatal(err)
		}
	}
	if err := d.recoverRuns(context.Background()); err != nil {
		t.Fatalf("finished history blocks daemon startup: %v", err)
	}
}

func TestDaemonActiveRunHoldsOffIdle(t *testing.T) {
	started := make(chan struct{})
	d, _, _ := runDaemon(t, func(ctx context.Context, _ engine.Request) (engine.Result, error) {
		close(started)
		<-ctx.Done()
		return engine.Result{}, ctx.Err()
	})
	e := newEnv(t)
	d.cfg.Paths = e.paths
	d.cfg.Clock = e.clock
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan error, 1)
	go func() { done <- d.Run(ctx) }()
	t.Cleanup(func() {
		cancel()
		select {
		case <-done:
		case <-time.After(testWait):
			t.Error("daemon did not stop")
		}
	})
	select {
	case <-d.Ready():
	case err := <-done:
		done <- err
		t.Fatalf("daemon startup: %v", err)
	case <-time.After(testWait):
		t.Fatal("daemon did not become ready")
	}
	b := request(t, d, "run.start", `{"project":"p","item":"S1"}`)
	var rec runrec.Record
	if err := json.Unmarshal(b, &rec); err != nil {
		t.Fatal(err)
	}
	select {
	case <-started:
	case <-time.After(testWait):
		t.Fatal("role did not start")
	}
	e.clock.Advance(10 * time.Minute)
	select {
	case err := <-done:
		done <- err
		t.Fatalf("daemon idle-exited during active run: %v", err)
	case <-time.After(500 * time.Millisecond):
	}
	request(t, d, "run.stop", fmt.Sprintf(`{"run":%q}`, rec.ID))
	e.clock.Advance(10 * time.Minute)
	select {
	case err := <-done:
		done <- err
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(testWait):
		t.Fatal("idle daemon did not exit after stopping its run")
	}
}

func TestBusyRunHoldsOffIdle(t *testing.T) {
	d, _, _ := runDaemon(t, nil)
	d.runs.runs["busy"] = &managedRun{busy: true}
	clock := &fakeClock{}
	exited := false
	idle := &idleTimer{clock: clock, timeout: func() time.Duration { return time.Minute }, waveRunning: d.activeRuns, onIdle: func() { exited = true }}
	idle.start()
	defer idle.stop()
	clock.Advance(time.Minute)
	if exited {
		t.Fatal("daemon idle-exited during busy job")
	}
}

type failedRecoveryProc struct{}

func (failedRecoveryProc) Alive(int) bool { return true }
func (failedRecoveryProc) Kill(int) error { return errors.New("kill refused") }

func captureRunErrors(t *testing.T, fn func()) string {
	t.Helper()
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	old := os.Stderr
	os.Stderr = w
	defer func() { os.Stderr = old; r.Close(); w.Close() }()
	fn()
	w.Close()
	b, err := io.ReadAll(r)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// settleCache waits for every cache read of p in flight, so a background read
// that writes to os.Stderr ends before captureRunErrors puts os.Stderr back
// (S1323).
func settleCache(t *testing.T, d *Daemon, p registry.Project) {
	t.Helper()
	if err := d.cache.Refresh(context.Background(), p, allParts...); err != nil {
		t.Fatalf("settle cache: %v", err)
	}
}

func TestRecoverySkipsBadRuns(t *testing.T) {
	for _, kind := range []string{"removed-project", "kill", "list"} {
		t.Run(kind, func(t *testing.T) {
			d, store, p := runDaemon(t, nil)
			bad := runrec.Record{ID: "bad", Project: p.Name, State: runrec.StateImplement}
			want := ""
			switch kind {
			case "removed-project":
				bad.Project = "removed"
				want = "not registered"
			case "kill":
				d.runs.deps.Proc = failedRecoveryProc{}
				bad.Roles = []runrec.RoleRecord{{Role: engine.RoleImplementer, PGID: 987654, StartedAt: time.Now()}}
				want = "kill refused"
			case "list":
				want = "run record"
			}
			if _, err := store.Create(bad); err != nil {
				t.Fatal(err)
			}
			if kind == "list" {
				if err := os.WriteFile(filepath.Join(store.RunDir("bad"), "run.json"), []byte("broken"), 0644); err != nil {
					t.Fatal(err)
				}
			}
			if _, err := store.Create(runrec.Record{ID: "good", Project: p.Name, State: runrec.StateImplement}); err != nil {
				t.Fatal(err)
			}
			log := captureRunErrors(t, func() {
				if err := d.recoverRuns(context.Background()); err != nil {
					t.Errorf("bad run blocks startup: %v", err)
				}
				// The pause during recovery queued a handoff save that reads
				// os.Stderr: join it before captureRunErrors puts os.Stderr back
				// (S1716).
				d.runs.handoffs.wg.Wait()
			})
			if !strings.Contains(log, want) {
				t.Errorf("recovery stderr %q lacks %q", log, want)
			}
			if kind != "list" {
				rows := d.engineRuns(bad.Project)
				var row EngineRun
				for _, candidate := range rows {
					if candidate.ID == bad.ID {
						row = candidate
					}
				}
				if got := wireRunError(t, row); !strings.Contains(got, want) {
					t.Errorf("recovery row error = %q, want %q", got, want)
				}
				rec, err := d.ownerRun(context.Background(), MethodRunStop, RunAction{Run: bad.ID})
				if err == nil || !strings.Contains(err.Error(), want) || rec.ID != bad.ID || rec.State != bad.State {
					t.Errorf("failed recovery stop must return run and error: %+v, %v", rec, err)
				}
			}
			// Exercise the recovered run through the owner surface.
			b, err := d.handle(context.Background(), MethodRunStop, json.RawMessage(`{"run":"good"}`))
			if err != nil {
				t.Fatalf("healthy recovered run unavailable: %v", err)
			}
			if b.(runrec.Record).State != runrec.StateStopped {
				t.Fatalf("healthy stop: %+v", b)
			}
		})
	}
}

func TestStatusSurvivesRunListError(t *testing.T) {
	d, store, p := runDaemon(t, nil)
	for _, id := range []string{"bad", "good"} {
		if _, err := store.Create(runrec.Record{ID: id, Project: p.Name, State: runrec.StateAwaitingApproval}); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(store.RunDir("bad"), "run.json"), []byte("broken"), 0644); err != nil {
		t.Fatal(err)
	}
	log := captureRunErrors(t, func() {
		b, err := d.handle(context.Background(), "status", json.RawMessage(`{"project":"p"}`))
		if err != nil {
			t.Fatalf("run list error blocks status: %v", err)
		}
		raw, _ := json.Marshal(b)
		if !strings.Contains(string(raw), `"id":"good"`) {
			t.Errorf("healthy run missing from status: %s", raw)
		}
		settleCache(t, d, p)
	})
	if !strings.Contains(log, "run record") {
		t.Errorf("status stderr missing list error: %q", log)
	}
}

func TestClosedRunManagerRefusesJobs(t *testing.T) {
	d, store, p := runDaemon(t, nil)
	r, err := store.Create(runrec.Record{ID: "waiting", Project: p.Name, State: runrec.StateAwaitingApproval})
	if err != nil {
		t.Fatal(err)
	}
	d.runs.runs["waiting"] = &managedRun{engine: engine.Load(d.runDeps(p), p, r)}
	cancelled := make(chan struct{})
	release := make(chan struct{})
	d.runs.mu.Lock()
	busy := &managedRun{engine: d.runs.runs["waiting"].engine}
	d.runs.runs["busy"] = busy
	d.launchRun(busy, func(ctx context.Context) error {
		<-ctx.Done()
		close(cancelled)
		<-release
		return ctx.Err()
	})
	d.runs.mu.Unlock()
	closed := make(chan struct{})
	go func() { d.closeRuns(); close(closed) }()
	defer func() { close(release); <-closed }()
	select {
	case <-cancelled:
	case <-time.After(testWait):
		t.Fatal("close did not cancel active job")
	}
	if _, err := d.startRun(context.Background(), RunParams{Project: "p", Item: "S1"}); err == nil {
		t.Error("start accepted after close")
	}
	if _, err := d.ownerRun(context.Background(), MethodRunStop, RunAction{Run: "waiting"}); err == nil {
		t.Error("owner job accepted after close")
	}
}

func TestCloseRefusesAStopWaitingForItsRole(t *testing.T) {
	d, store, p := runDaemon(t, nil)
	run, err := store.Create(runrec.Record{ID: "waiting", Project: p.Name, State: runrec.StateImplement})
	if err != nil {
		t.Fatal(err)
	}
	r := &managedRun{engine: engine.Load(d.runDeps(p), p, run)}
	cancelled, release := make(chan struct{}), make(chan struct{})
	var releaseOnce sync.Once
	releaseRole := func() { releaseOnce.Do(func() { close(release) }) }
	d.runs.mu.Lock()
	d.runs.runs["waiting"] = r
	d.launchRun(r, func(ctx context.Context) error {
		<-ctx.Done()
		close(cancelled)
		<-release
		return ctx.Err()
	})
	d.runs.mu.Unlock()
	result := make(chan error, 1)
	go func() {
		_, err := d.ownerRun(context.Background(), MethodRunStop, RunAction{Run: "waiting"})
		result <- err
	}()
	select {
	case <-cancelled:
	case <-time.After(testWait):
		releaseRole()
		t.Fatal("stop did not cancel role")
	}
	closed := make(chan struct{})
	go func() { d.closeRuns(); close(closed) }()
	defer func() { releaseRole(); <-closed }()
	deadline := time.Now().Add(testWait)
	for {
		d.runs.mu.Lock()
		closing := d.runs.closed
		d.runs.mu.Unlock()
		if closing {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("close did not begin")
		}
		time.Sleep(time.Millisecond)
	}
	// Release the old job after shutdown has closed admission.
	releaseRole()
	select {
	case err := <-result:
		if err == nil {
			t.Fatal("waiting stop launched a new job during close")
		}
	case <-time.After(testWait):
		t.Fatal("waiting stop did not return")
	}
}

// waveRig holds roles open until the test frees them one at a time.
type waveRig struct {
	d       *Daemon
	store   *runrec.Store
	p       registry.Project
	started chan string // the worktree of each role that began
	free    chan struct{}
	fake    *clitest.Fake
	briefs  sync.Map // the latest brief of each role, by worktree name
}

func newWaveRig(t *testing.T, global, projectCap int) *waveRig {
	t.Helper()
	return newWaveRigRoutes(t, global, projectCap)
}

// newWaveRigRoutes is newWaveRig with fake routes of its own, which go before
// runDaemon's.
func newWaveRigRoutes(t *testing.T, global, projectCap int, routes ...clitest.Route) *waveRig {
	t.Helper()
	rig := &waveRig{started: make(chan string, 32), free: make(chan struct{}, 32)}
	d, store, p := runDaemon(t, func(ctx context.Context, r engine.Request) (engine.Result, error) {
		rig.briefs.Store(filepath.Base(r.Worktree), r.Brief)
		rig.started <- filepath.Base(r.Worktree)
		select {
		case <-rig.free:
			// Free the slot with a terminal exit, even with fallback rows.
			return engine.Result{Exit: engine.ExitAuth}, nil
		case <-ctx.Done():
			return engine.Result{}, ctx.Err()
		}
	}, routes...)
	p.Cap = projectCap
	if err := registry.Save(d.cfg.RegistryPath, &registry.File{Version: registry.Version, GlobalCap: global, Projects: []registry.Project{p}}); err != nil {
		t.Fatal(err)
	}
	rig.d, rig.store, rig.p, rig.fake = d, store, p, lastFake
	return rig
}

func (w *waveRig) start(t *testing.T, item string) runrec.Record {
	t.Helper()
	b := request(t, w.d, "run.start", fmt.Sprintf(`{"project":"p","item":%q}`, item))
	var rec runrec.Record
	if err := json.Unmarshal(b, &rec); err != nil {
		t.Fatal(err)
	}
	return rec
}

func (w *waveRig) expectStart(t *testing.T, item string) {
	t.Helper()
	select {
	case got := <-w.started:
		if got != item {
			t.Fatalf("role started for %s, want %s", got, item)
		}
	case <-time.After(testWait):
		t.Fatalf("no role started for %s", item)
	}
}

// expectStarts waits for one role start per item, in any order.
func (w *waveRig) expectStarts(t *testing.T, items ...string) {
	t.Helper()
	want := map[string]bool{}
	for _, item := range items {
		want[item] = true
	}
	for range items {
		select {
		case got := <-w.started:
			if !want[got] {
				t.Fatalf("role started for %s, want one of %v", got, items)
			}
			delete(want, got)
		case <-time.After(testWait):
			t.Fatalf("roles did not start for %v", want)
		}
	}
}

func (w *waveRig) expectNoStart(t *testing.T) {
	t.Helper()
	select {
	case got := <-w.started:
		t.Fatalf("role started for %s over the cap", got)
	case <-time.After(150 * time.Millisecond):
	}
}

func (w *waveRig) startWithLineup(t *testing.T, id string, entries []runrec.LineupEntry) runrec.Record {
	t.Helper()
	p := RunParams{Project: "p", Item: id, Lineup: map[string][]runrec.LineupEntry{engine.RoleImplementer: entries}}
	b, err := json.Marshal(p)
	if err != nil {
		t.Fatal(err)
	}
	var rec runrec.Record
	if err := json.Unmarshal(request(t, w.d, MethodRunStart, string(b)), &rec); err != nil {
		t.Fatal(err)
	}
	return rec
}

func (w *waveRig) startLocal(t *testing.T, id string) runrec.Record {
	t.Helper()
	return w.startWithLineup(t, id, []runrec.LineupEntry{{Vendor: "claude-local", Model: "qwen3.8-27b", Effort: "medium"}})
}

func TestLocalRunBypassesFullFrontierCaps(t *testing.T) {
	for _, tc := range []struct {
		name            string
		global, project int
	}{{"global", 1, 0}, {"project", 10, 1}} {
		t.Run(tc.name, func(t *testing.T) {
			w := newWaveRig(t, tc.global, tc.project)
			localLaunchers(t)
			w.start(t, "S1")
			w.expectStart(t, "S1")
			rec := w.startLocal(t, "S2")
			if rec.State == runrec.StateQueued {
				t.Fatalf("local run queued behind full %s cap", tc.name)
			}
			w.expectStart(t, "S2")
		})
	}
}

// fillLocalPool starts engine.DefaultLocalSlotCap local runs and returns their ids,
// which the test then expects to start (S1405: the cap is no longer a literal).
func (w *waveRig) fillLocalPool(t *testing.T) []string {
	t.Helper()
	var ids []string
	for i := 1; i <= engine.DefaultLocalSlotCap; i++ {
		id := fmt.Sprintf("S%d", i)
		w.startLocal(t, id)
		ids = append(ids, id)
	}
	return ids
}

func TestFrontierRunBypassesFullLocalPool(t *testing.T) {
	w := newWaveRig(t, 10, 10)
	localLaunchers(t)
	w.expectStarts(t, w.fillLocalPool(t)...)
	p := w.p
	p.Cap = 1
	if err := registry.Save(w.d.cfg.RegistryPath, &registry.File{Version: registry.Version, GlobalCap: 1, Projects: []registry.Project{p}}); err != nil {
		t.Fatal(err)
	}
	over := fmt.Sprintf("S%d", engine.DefaultLocalSlotCap+1)
	rec := w.start(t, over)
	if rec.State == runrec.StateQueued {
		t.Fatal("frontier run queued behind local reservations")
	}
	w.expectStart(t, over)
}

func TestLocalRunOverCapQueuesUntilReservationReleased(t *testing.T) {
	w := newWaveRig(t, 10, 10)
	localLaunchers(t)
	w.expectStarts(t, w.fillLocalPool(t)...)
	over := fmt.Sprintf("S%d", engine.DefaultLocalSlotCap+1)
	extra := w.startLocal(t, over)
	if extra.State != runrec.StateQueued {
		t.Fatalf("over-cap local run state %s, want queued", extra.State)
	}
	w.expectNoStart(t)
	w.free <- struct{}{}
	w.expectStart(t, over)
}

func TestLocalReservationWakesQueueWhenRoleSlotFrees(t *testing.T) {
	w := newWaveRig(t, 10, 10)
	localLaunchers(t)
	var holders []func()
	for range engine.DefaultLocalSlotCap {
		release, _, err := w.d.runs.deps.Vendors.Acquire(context.Background(), "grok-local")
		if err != nil {
			t.Fatal(err)
		}
		holders = append(holders, release)
	}
	defer func() {
		for _, release := range holders {
			release()
		}
	}()
	rec := w.startLocal(t, "S1")
	if rec.State != runrec.StateQueued {
		t.Fatalf("local run over role pool state %s, want queued", rec.State)
	}
	holders[0]() // no run job ends: the pool release itself must wake admission
	w.expectStart(t, "S1")
}

func localCapReport(role string) engine.Result {
	report := "Tests: 1 passed, 0 failed\n\n## Owner needed\nnone\n"
	if role == engine.RoleReviewer || role == engine.RoleUI {
		report = "(A): nothing\n(B): nothing\n(D): nothing\n\n## Owner needed\nnone\n"
	}
	if role == engine.RoleGate {
		report = "VERDICT: PASS\n" + report
	}
	return engine.Result{Exit: engine.ExitOK, Report: report}
}

// TestLocalRunReservationLastsThroughCloudRoles pins that a local-primary run
// keeps its reservation through its cloud reviewer and gate rounds. Approval
// waits and pauses give it back (adj 1341); TestLocalRunGivesItsSlotBackWhileItWaits
// covers those. ork:passes-on-base
func TestLocalRunReservationLastsThroughCloudRoles(t *testing.T) {
	for _, phase := range []string{engine.RoleReviewer, engine.RoleGate} {
		t.Run(phase, func(t *testing.T) {
			w := newWaveRig(t, 10, 10)
			localLaunchers(t)
			w.d.runs.deps.Runner = roundRunner(func(ctx context.Context, req engine.Request) (engine.Result, error) {
				if req.Role == phase {
					w.started <- filepath.Base(req.Worktree)
					select {
					case <-ctx.Done():
						return engine.Result{}, ctx.Err()
					case <-w.free:
					}
				}
				return localCapReport(req.Role), nil
			})
			var recs []runrec.Record
			var ids []string
			for i := 1; i <= engine.DefaultLocalSlotCap; i++ {
				id := fmt.Sprintf("S%d", i)
				ids = append(ids, id)
				recs = append(recs, w.startLocal(t, id))
			}
			w.expectStarts(t, ids...)
			over := fmt.Sprintf("S%d", engine.DefaultLocalSlotCap+1)
			fifth := w.startLocal(t, over)
			if fifth.State != runrec.StateQueued {
				t.Fatalf("over-cap local run during %s is %s, want queued", phase, fifth.State)
			}
			if _, err := w.d.ownerRun(context.Background(), MethodRunStop, RunAction{Run: recs[0].ID}); err != nil {
				t.Fatal(err)
			}
			w.expectStart(t, over)
		})
	}
}

// localHeld reports whether a run holds a local reservation.
func localHeld(w *waveRig, id string) bool {
	w.d.runs.mu.Lock()
	defer w.d.runs.mu.Unlock()
	return w.d.runs.runs[id].engine.HasLocalReservation()
}

// ownerWithin is ownerRun, failing the test if the owner action does not return
// within testWait: an action that waits for a local slot would hang here.
func ownerWithin(t *testing.T, d *Daemon, method string, action RunAction) runrec.Record {
	t.Helper()
	type result struct {
		rec runrec.Record
		err error
	}
	done := make(chan result, 1)
	go func() {
		rec, err := d.ownerRun(context.Background(), method, action)
		done <- result{rec, err}
	}()
	select {
	case got := <-done:
		if got.err != nil {
			t.Fatalf("%s %s: %v", method, action.Run, got.err)
		}
		return got.rec
	case <-time.After(testWait):
		t.Fatalf("%s %s waited for a local slot", method, action.Run)
	}
	return runrec.Record{}
}

// slotRig is the pool of the local slot tests. S1 is the run under test, S2
// holds a local slot until the daemon closes, and S3 queues behind them. The
// first implementer round of each run holds until the test frees it. S1's
// second implementer round (the resume, or the fix round) holds at atSecond
// until the test sends on proceed.
type slotRig struct {
	*waveRig
	holds    map[string]chan struct{}
	atSecond chan struct{}
	proceed  chan struct{}
}

// newSlotRig returns the rig for phase: S1 pauses on a question when phase is
// paused, and its first gate fails when phase is fix-round.
func newSlotRig(t *testing.T, phase string) *slotRig {
	t.Helper()
	const question = "Tests: 1 passed, 0 failed\n\n## Owner needed\nQuestion: Continue?\nOptions:\n1. YES: continue\n2. NO: stop\nRecommend: 1 - test pause\n"
	const gateFail = "VERDICT: FAIL\n\n- engine.go:10 missing nil check\nTests: 1 passed, 0 failed\n\n## Owner needed\nnone\n"
	var routes []clitest.Route
	if phase == runrec.StateAwaitingApproval {
		// Approval of a plain v13 run finishes in ork: no implementer round, so no slot.
		routes = append(routes,
			clitest.Route{Tool: "slicer", Args: []string{"ai", "relay"}, Prefix: true, File: filepath.Join("..", "..", "testdata", "cli", "slicer", "relay-v13.json")},
			clitest.Route{Tool: "slicer", Args: []string{"note"}, Prefix: true, Stdout: `{"id":"S1","added":true}`},
			clitest.Route{Tool: "slicer", Args: []string{"done"}, Prefix: true, Stdout: `{}`})
	}
	w := newWaveRigRoutes(t, 10, 10, routes...)
	localLaunchers(t)
	s := &slotRig{
		waveRig:  w,
		holds:    map[string]chan struct{}{"S1": make(chan struct{}), "S2": make(chan struct{}), "S3": make(chan struct{})},
		atSecond: make(chan struct{}),
		proceed:  make(chan struct{}),
	}
	var mu sync.Mutex
	implementer := map[string]int{}
	gate := 0
	w.d.runs.deps.Runner = roundRunner(func(ctx context.Context, req engine.Request) (engine.Result, error) {
		item := filepath.Base(req.Worktree)
		round, gateRound := 0, 0
		mu.Lock()
		if req.Role == engine.RoleImplementer {
			implementer[item]++
			round = implementer[item]
		}
		if req.Role == engine.RoleGate && item == "S1" {
			gate++
			gateRound = gate
		}
		mu.Unlock()
		if round == 1 {
			w.started <- item
			select {
			case <-ctx.Done():
				return engine.Result{}, ctx.Err()
			case <-s.holds[item]:
			}
		}
		if item == "S1" && round == 2 {
			select {
			case s.atSecond <- struct{}{}:
			case <-ctx.Done():
				return engine.Result{}, ctx.Err()
			}
			select {
			case <-s.proceed:
			case <-ctx.Done():
				return engine.Result{}, ctx.Err()
			}
		}
		res := localCapReport(req.Role)
		if phase == runrec.StateAwaitingApproval && req.Role == engine.RoleImplementer {
			res.Report = "Outcome: the slice works\n" + res.Report
		}
		if phase == runrec.StatePaused && item == "S1" && round == 1 {
			res.Report = question
		}
		if phase == "fix-round" && item == "S1" && gateRound == 1 {
			res.Report = gateFail
		}
		return res, nil
	})
	return s
}

// fillPool starts S1 and S2, which hold their slots, and queues S3 behind them.
// It then frees S1, so S1 runs on to its rest or to its fix round.
func (s *slotRig) fillPool(t *testing.T) (s1, s3 runrec.Record) {
	t.Helper()
	s1 = s.startLocal(t, "S1")
	s.expectStart(t, "S1")
	s.startLocal(t, "S2")
	s.expectStart(t, "S2")
	s3 = s.startLocal(t, "S3")
	if s3.State != runrec.StateQueued {
		t.Fatalf("local run over the full pool is %s, want queued", s3.State)
	}
	s.expectNoStart(t)
	close(s.holds["S1"])
	return s1, s3
}

// awaitSecond waits until S1's second implementer round has begun.
func (s *slotRig) awaitSecond(t *testing.T, what string) {
	t.Helper()
	select {
	case <-s.atSecond:
	case <-time.After(testWait):
		t.Fatalf("timed out waiting for %s", what)
	}
}

// TestLocalRunGivesItsSlotBackWhileItWaits covers adj 1341 (S2139): a local-primary
// run that waits for approval or is paused holds no local slot, so a queued local
// run starts. Approval does not wait for a slot, and a resume takes one again
// before its next role, and waits for one in order when the pool is full.
func TestLocalRunGivesItsSlotBackWhileItWaits(t *testing.T) {
	for _, phase := range []string{runrec.StateAwaitingApproval, runrec.StatePaused} {
		t.Run(phase, func(t *testing.T) {
			s := newSlotRig(t, phase)
			s1, _ := s.fillPool(t)
			waitState(t, s.store, s1.ID, phase)
			waitIdle(t, s.d, s1.ID)
			if localHeld(s.waveRig, s1.ID) {
				t.Fatalf("run waiting in %s still holds its local slot", phase)
			}
			s.expectStart(t, "S3")
			if got := s.d.runs.deps.Vendors.HeldLocal(); got != engine.DefaultLocalSlotCap {
				t.Fatalf("HeldLocal = %d after the queued run started, want %d", got, engine.DefaultLocalSlotCap)
			}
			if phase == runrec.StateAwaitingApproval {
				ownerWithin(t, s.d, MethodRunApprove, RunAction{Run: s1.ID})
				waitState(t, s.store, s1.ID, runrec.StateCommitted)
				waitIdle(t, s.d, s1.ID)
				if got := s.record(t, s1.ID); got.LandedAt.IsZero() {
					t.Fatal("approved run did not land while the pool was full")
				}
				if got := s.d.runs.deps.Vendors.HeldLocal(); got != engine.DefaultLocalSlotCap {
					t.Fatalf("HeldLocal = %d after approval and landing, want %d", got, engine.DefaultLocalSlotCap)
				}
				return
			}
			answered := ownerWithin(t, s.d, MethodRunAnswer, RunAction{Run: s1.ID, Text: "YES"})
			if answered.Resume == nil {
				t.Fatal("answer with the pool full did not wait for a slot")
			}
			s4 := s.startLocal(t, "S4")
			if s4.State != runrec.StateQueued {
				t.Fatalf("local run over the full pool is %s, want queued", s4.State)
			}
			close(s.holds["S3"])
			s.awaitSecond(t, "the resumed round")
			if got := recordState(t, s.store, s4.ID); got != runrec.StateQueued {
				t.Fatalf("queued run is %s when the resumed run takes its slot, want queued", got)
			}
			if got := s.d.runs.deps.Vendors.HeldLocal(); got != engine.DefaultLocalSlotCap {
				t.Fatalf("HeldLocal = %d during the resumed round, want %d", got, engine.DefaultLocalSlotCap)
			}
			close(s.proceed)
		})
	}
}

// TestLocalRunFixRoundKeepsItsSlot pins that a fix round after a failed gate keeps
// the local slot its run holds, so a queued local run does not start between the
// gate and the fix (adj 1341). The base passes too, since it never released a slot
// in a fix round. ork:passes-on-base
func TestLocalRunFixRoundKeepsItsSlot(t *testing.T) {
	s := newSlotRig(t, "fix-round")
	s1, s3 := s.fillPool(t)
	s.awaitSecond(t, "the fix round")
	if !localHeld(s.waveRig, s1.ID) {
		t.Fatal("fix round released the local slot")
	}
	if got := s.d.runs.deps.Vendors.HeldLocal(); got != engine.DefaultLocalSlotCap {
		t.Fatalf("HeldLocal = %d during the fix round, want %d", got, engine.DefaultLocalSlotCap)
	}
	if got := recordState(t, s.store, s3.ID); got != runrec.StateQueued {
		t.Fatalf("queued run is %s during the fix round, want queued", got)
	}
	close(s.proceed)
}

// recordState reads a run's state from its record.
func recordState(t *testing.T, store *runrec.Store, id string) string {
	t.Helper()
	run, err := store.Open(id)
	if err != nil {
		t.Fatal(err)
	}
	return run.Snapshot().State
}

func TestPrimaryLocalRunKeepsCapClassAfterCloudFallback(t *testing.T) {
	w := newWaveRig(t, 1, 1)
	localLaunchers(t)
	w.d.runs.deps.Runner = roundRunner(func(ctx context.Context, req engine.Request) (engine.Result, error) {
		if req.Vendor == "claude-local" {
			return engine.Result{Exit: engine.ExitError}, nil
		}
		w.started <- filepath.Base(req.Worktree)
		<-ctx.Done()
		return engine.Result{}, ctx.Err()
	})
	w.startWithLineup(t, "S1", []runrec.LineupEntry{{Vendor: "claude-local", Model: "qwen", Effort: "medium"}, {Vendor: "claude", Model: "sonnet", Effort: "medium"}})
	w.expectStart(t, "S1")
	frontier := w.start(t, "S2")
	if frontier.State == runrec.StateQueued {
		t.Fatal("primary-local run consumed frontier cap after cloud fallback")
	}
	w.expectStart(t, "S2")
}

func TestPrimaryFrontierRunKeepsCapClassAfterLocalFallback(t *testing.T) {
	w := newWaveRig(t, 1, 1)
	localLaunchers(t)
	w.d.runs.deps.Runner = roundRunner(func(ctx context.Context, req engine.Request) (engine.Result, error) {
		if filepath.Base(req.Worktree) == "S1" && req.Vendor == "claude" {
			return engine.Result{Exit: engine.ExitError}, nil
		}
		w.started <- filepath.Base(req.Worktree)
		<-ctx.Done()
		return engine.Result{}, ctx.Err()
	})
	w.startWithLineup(t, "S1", []runrec.LineupEntry{{Vendor: "claude", Model: "sonnet", Effort: "medium"}, {Vendor: "claude-local", Model: "qwen", Effort: "medium"}})
	w.expectStart(t, "S1")
	frontier := w.start(t, "S2")
	if frontier.State != runrec.StateQueued {
		t.Fatalf("second frontier run state %s, want queued", frontier.State)
	}
	local := w.startLocal(t, "S3")
	if local.State == runrec.StateQueued {
		t.Fatal("local run queued behind primary-frontier fallback")
	}
	w.expectStart(t, "S3")
}

func TestLocalReservationsReleasedAfterDaemonJoinsRoles(t *testing.T) {
	w := newWaveRig(t, 10, 10)
	localLaunchers(t)
	w.expectStarts(t, w.fillLocalPool(t)...)
	closed := make(chan struct{})
	go func() { w.d.closeRuns(); close(closed) }()
	defer func() {
		if w.d.runs.localWakeCancel != nil {
			w.d.runs.localWakeCancel()
		}
		<-closed
	}()
	select {
	case <-closed:
	case <-time.After(testWait):
		t.Fatal("daemon close did not join its local admission watcher")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer cancel()
	var releases []func()
	defer func() {
		for _, release := range releases {
			release()
		}
	}()
	for range engine.DefaultLocalSlotCap {
		release, waited, err := w.d.runs.deps.Vendors.Acquire(ctx, "codex-local")
		if err != nil || waited {
			t.Fatalf("daemon close kept a local reservation: waited=%v err=%v", waited, err)
		}
		releases = append(releases, release)
	}
}

// TestLocalReservationOfInterruptedRunIsNotRestored pins adj 1341 across a restart:
// a local run that was mid-round when the daemon closed comes back paused, holds no
// local slot, and so a queued local run starts (S2139).
func TestLocalReservationOfInterruptedRunIsNotRestored(t *testing.T) {
	w := newWaveRig(t, 10, 10)
	localLaunchers(t)
	// S1 and S2 are mid-round when the daemon closes. S3 is the queued run: it
	// pauses for an answer once it starts.
	w.d.runs.deps.Runner = roundRunner(func(ctx context.Context, req engine.Request) (engine.Result, error) {
		if item := filepath.Base(req.Worktree); item != "S3" {
			w.started <- item
			<-ctx.Done()
			return engine.Result{}, ctx.Err()
		}
		res := localCapReport(req.Role)
		res.Report = "Tests: 1 passed, 0 failed\n\n## Owner needed\nQuestion: Continue?\nOptions:\n1. YES: continue\n2. NO: stop\nRecommend: 1 - test pause\n"
		return res, nil
	})
	var recs []runrec.Record
	var ids []string
	for i := 1; i <= engine.DefaultLocalSlotCap; i++ {
		id := fmt.Sprintf("S%d", i)
		ids = append(ids, id)
		recs = append(recs, w.startLocal(t, id))
	}
	w.expectStarts(t, ids...)
	fifth := w.startLocal(t, fmt.Sprintf("S%d", engine.DefaultLocalSlotCap+1))
	if fifth.State != runrec.StateQueued {
		t.Fatalf("over-cap local run is %s, want queued", fifth.State)
	}
	w.d.closeRuns()
	deps, cfg := w.d.runs.deps, w.d.cfg
	cfg.Engine = &deps
	recovered := New(cfg)
	t.Cleanup(recovered.cache.Close)
	t.Cleanup(recovered.closeRuns)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	if err := recovered.recoverRuns(ctx); err != nil {
		t.Fatal(err)
	}
	for _, rec := range recs {
		if got := recordState(t, w.store, rec.ID); got != runrec.StatePaused {
			t.Fatalf("interrupted run %s is %s after recovery, want paused", rec.ID, got)
		}
		recovered.runs.mu.Lock()
		m := recovered.runs.runs[rec.ID]
		recovered.runs.mu.Unlock()
		if m == nil || m.engine == nil {
			t.Fatalf("run %s was not recovered", rec.ID)
		}
		if m.engine.HasLocalReservation() {
			t.Fatalf("recovered paused run %s holds a local slot", rec.ID)
		}
	}
	waitState(t, w.store, fifth.ID, runrec.StatePaused)
}

// TestLocalRunRecoveredWhileItWaitsHoldsNoSlot pins adj 1341 across a restart: a
// local-primary run that waits for approval or is paused holds no local slot once
// the daemon has recovered it (S2139).
func TestLocalRunRecoveredWhileItWaitsHoldsNoSlot(t *testing.T) {
	const question = "Tests: 1 passed, 0 failed\n\n## Owner needed\nQuestion: Continue?\nOptions:\n1. YES: continue\n2. NO: stop\nRecommend: 1 - test pause\n"
	for _, phase := range []string{runrec.StateAwaitingApproval, runrec.StatePaused} {
		t.Run(phase, func(t *testing.T) {
			w := newWaveRig(t, 10, 10)
			localLaunchers(t)
			w.d.runs.deps.Runner = roundRunner(func(_ context.Context, req engine.Request) (engine.Result, error) {
				res := localCapReport(req.Role)
				if phase == runrec.StatePaused && req.Role == engine.RoleImplementer {
					res.Report = question
				}
				return res, nil
			})
			var recs []runrec.Record
			for i := 1; i <= engine.DefaultLocalSlotCap; i++ {
				recs = append(recs, w.startLocal(t, fmt.Sprintf("S%d", i)))
			}
			for _, rec := range recs {
				waitState(t, w.store, rec.ID, phase)
				waitIdle(t, w.d, rec.ID)
			}
			if got := w.d.runs.deps.Vendors.HeldLocal(); got != 0 {
				t.Fatalf("runs waiting in %s hold %d local slots before the restart, want 0", phase, got)
			}
			w.d.closeRuns()
			deps, cfg := w.d.runs.deps, w.d.cfg
			cfg.Engine = &deps
			recovered := New(cfg)
			t.Cleanup(recovered.cache.Close)
			t.Cleanup(recovered.closeRuns)
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			if err := recovered.recoverRuns(ctx); err != nil {
				t.Fatal(err)
			}
			if got := recovered.runs.deps.Vendors.HeldLocal(); got != 0 {
				t.Fatalf("recovered runs waiting in %s hold %d local slots, want 0", phase, got)
			}
			for _, rec := range recs {
				recovered.runs.mu.Lock()
				m := recovered.runs.runs[rec.ID]
				recovered.runs.mu.Unlock()
				if m == nil || m.engine == nil {
					t.Fatalf("run %s was not recovered", rec.ID)
				}
				if m.engine.HasLocalReservation() {
					t.Fatalf("recovered run %s waiting in %s holds a local slot", rec.ID, phase)
				}
			}
		})
	}
}

func TestDefaultGlobalCapQueuesTheThirdRunUntilASlotFrees(t *testing.T) {
	w := newWaveRig(t, 0, 0)
	w.start(t, "S1")
	w.start(t, "S2")
	w.expectStarts(t, "S1", "S2")
	third := w.start(t, "S3")
	if third.State != runrec.StateQueued {
		t.Fatalf("third run state %q, want queued", third.State)
	}
	w.expectNoStart(t)
	w.free <- struct{}{}
	w.expectStart(t, "S3")
}

// mkBusy installs a run whose job the test holds open: the record rests in
// the given state and the manager counts it busy. The returned handle is the
// engine's own, so a record update through it is seen by the daemon.
func (w *waveRig) mkBusy(t *testing.T, id, item, state string) *runrec.Run {
	t.Helper()
	run, err := w.store.Create(runrec.Record{ID: id, Project: "p", Item: item, State: state})
	if err != nil {
		t.Fatal(err)
	}
	w.d.runs.mu.Lock()
	w.d.runs.runs[id] = &managedRun{engine: engine.Load(w.d.runDeps(w.p), w.p, run), busy: true}
	w.d.runs.mu.Unlock()
	return run
}

// setState moves a run's record to state, as the engine does between steps.
func setState(t *testing.T, run *runrec.Run, state string) {
	t.Helper()
	if err := run.Update(func(r *runrec.Record) { r.State = state }); err != nil {
		t.Fatal(err)
	}
}

// blockedBy is blockedByLocked for project p, read under the manager lock.
func (w *waveRig) blockedBy(t *testing.T) string {
	t.Helper()
	f, err := w.d.loadRegistry()
	if err != nil {
		t.Fatal(err)
	}
	w.d.runs.mu.Lock()
	defer w.d.runs.mu.Unlock()
	return w.d.blockedByLocked(f, "p")
}

// endBusy ends the held job of a busy run and starts the queue, as launchRun
// does at the end of every job.
func (w *waveRig) endBusy(t *testing.T, id string) {
	t.Helper()
	w.d.runs.mu.Lock()
	defer w.d.runs.mu.Unlock()
	w.d.runs.runs[id].busy = false
	f, err := w.d.loadRunRegistryLocked()
	if err != nil {
		t.Fatal(err)
	}
	w.d.startQueuedLocked(f)
}

// S1503 (adj 1034): the status carries the slots held as admission counts
// them: busy frontier runs, not paused ones, and the local pool apart.
func TestStatusSlots(t *testing.T) {
	w := newWaveRig(t, 3, 0)
	localLaunchers(t)
	w.start(t, "S1")
	w.start(t, "S2")
	w.startLocal(t, "S3")
	w.expectStarts(t, "S1", "S2", "S3")
	w.mkBusy(t, "paused", "P1", runrec.StatePaused)
	w.d.runs.mu.Lock()
	w.d.runs.runs["paused"].busy = false
	w.d.runs.mu.Unlock()

	status := func() string {
		t.Helper()
		return string(request(t, w.d, "status", `{}`))
	}
	if got, want := status(), `"slots":{"cloud_used":2,"cloud_cap":3,"local_used":1,"local_cap":2}`; !strings.Contains(got, want) {
		t.Errorf("status lacks %s: %s", want, got)
	}
	if err := registry.Save(w.d.cfg.RegistryPath, &registry.File{Version: registry.Version, Projects: []registry.Project{w.p}}); err != nil {
		t.Fatal(err)
	}
	var out StatusResult
	if err := json.Unmarshal([]byte(status()), &out); err != nil {
		t.Fatal(err)
	}
	if want := (SlotUse{CloudUsed: 2, CloudCap: 2, LocalUsed: 1, LocalCap: 2}); out.Slots == nil || *out.Slots != want {
		t.Errorf("slots with global_cap 0 = %+v, want %+v", out.Slots, want)
	}
}

func TestLandingRunHoldsNoFrontierSlot(t *testing.T) {
	w := newWaveRig(t, 2, 0)
	w.mkBusy(t, "busy", "B1", runrec.StateImplement)
	landing := w.mkBusy(t, "landing", "L1", runrec.StateImplement)
	if got := w.blockedBy(t); got != "global cap 2" {
		t.Fatalf("two busy runs: blockedBy %q, want global cap 2", got)
	}
	setState(t, landing, runrec.StateLand)
	if got := w.blockedBy(t); got != "" {
		t.Fatalf("one busy run and one landing: blockedBy %q, want empty", got)
	}
	third := w.start(t, "S3")
	if third.State == runrec.StateQueued {
		t.Fatalf("third run queued while one run lands")
	}
	w.expectStart(t, "S3")
}

func TestLandingRunDoesNotCountAgainstTheProjectCap(t *testing.T) {
	w := newWaveRig(t, 0, 1)
	w.mkBusy(t, "landing", "L1", runrec.StateLand)
	queued := w.start(t, "S2")
	if queued.State == runrec.StateQueued {
		t.Fatalf("run queued behind a landing run under project cap 1")
	}
	w.expectStart(t, "S2")
}

func TestRunLeavingLandCountsAgainstTheCapAgain(t *testing.T) {
	w := newWaveRig(t, 2, 0)
	w.mkBusy(t, "busy", "B1", runrec.StateImplement)
	leaving := w.mkBusy(t, "leaving", "L1", runrec.StateLand)
	w.start(t, "S3")
	w.expectStart(t, "S3")                      // B1 and S3 hold the slots; L1 lands
	setState(t, leaving, runrec.StateImplement) // a red re-check sends it to a fix round
	if got := w.blockedBy(t); got != "global cap 2" {
		t.Fatalf("run back in implement: blockedBy %q, want global cap 2", got)
	}
	fourth := w.start(t, "S4")
	if fourth.State != runrec.StateQueued {
		t.Fatalf("fourth run state %q, want queued", fourth.State)
	}
	w.endBusy(t, "busy") // the slots held are now L1 and S3: still full
	w.expectNoStart(t)
	w.endBusy(t, "leaving")
	w.expectStart(t, "S4")
}

func TestFinishingLandFreesAQueuedRun(t *testing.T) {
	w := newWaveRig(t, 2, 0)
	w.mkBusy(t, "other", "O1", runrec.StateImplement)
	landing := w.mkBusy(t, "landing", "L1", runrec.StateImplement)
	for _, item := range []string{"S1", "S2"} { // global cap 2 is full: both queue
		if rec := w.start(t, item); rec.State != runrec.StateQueued {
			t.Fatalf("%s state %q, want queued", item, rec.State)
		}
	}
	setState(t, landing, runrec.StateLand) // no job ends: the state change wakes the queue
	w.expectStart(t, "S1")
	w.expectNoStart(t) // one slot opened, so S2 still waits
	w.endBusy(t, "landing")
	w.expectNoStart(t) // the landing run's job ending frees nothing more, and S1 starts once
	w.endBusy(t, "other")
	w.expectStart(t, "S2")
	w.expectNoStart(t)
}

// S1990 (adj 760, adj 177): a retry of a run paused at landing needs no slot,
// so it starts under a full cap, while the busy run keeps its slot.
func TestRetryOfALandPauseStartsUnderAFullCap(t *testing.T) {
	w := newWaveRig(t, 1, 1)
	w.mkPaused(t, "s1", "S1", &runrec.Pending{Kind: runrec.PendingError, State: runrec.StateLand, Reason: "seeded"}, nil)
	if err := w.d.recoverRuns(context.Background()); err != nil {
		t.Fatal(err)
	}
	w.mkBusy(t, "busy", "B1", runrec.StateImplement)
	if got := w.blockedBy(t); got == "" {
		t.Fatal("the busy run leaves no room, so the cap is full")
	}
	reply := w.retryNoWait(t, "s1")
	if reply.Resume != nil || strings.Contains(reply.Message, "waits for a slot") {
		t.Fatalf("reply resume %+v message %q, want the land retry to start at once", reply.Resume, reply.Message)
	}
	waitFor(t, "landing ran and paused again", func() bool {
		got := w.record(t, "s1")
		return got.Pending != nil && got.Pending.Reason != "seeded"
	})
	if got := w.record(t, "s1"); got.Resume != nil {
		t.Errorf("stored resume %+v, want none", got.Resume)
	}
}

// S1990 (adj 760): a paused run whose retry is launched at landing holds no
// frontier slot before the engine moves its record to land.
func TestPausedLandRunBeingResumedHoldsNoFrontierSlot(t *testing.T) {
	w := newWaveRig(t, 2, 0)
	w.mkBusy(t, "busy", "B1", runrec.StateImplement)
	resuming := w.mkBusy(t, "resuming", "L1", runrec.StatePaused)
	if err := resuming.Update(func(r *runrec.Record) {
		r.Pending = &runrec.Pending{Kind: runrec.PendingError, State: runrec.StateLand, Reason: "seeded"}
	}); err != nil {
		t.Fatal(err)
	}
	if got := w.blockedBy(t); got != "" {
		t.Fatalf("one busy run and one paused run resuming at land: blockedBy %q, want empty", got)
	}
}

func TestNewChainIDEndsInEightHexDigits(t *testing.T) {
	if id := newChainID(time.Now()); !regexp.MustCompile(`^chain-\d{8}-\d{6}-[0-9a-f]{8}$`).MatchString(id) {
		t.Errorf("chain id %q, want eight hex digits", id)
	}
}

func TestNewWaveIDEndsInEightHexDigits(t *testing.T) {
	if id := newWaveID(time.Now()); !regexp.MustCompile(`^wave-\d{8}-\d{6}-[0-9a-f]{8}$`).MatchString(id) {
		t.Errorf("wave id %q, want eight hex digits", id)
	}
}

func TestWaveGlobalCapQueuesTheFifthRun(t *testing.T) {
	w := newWaveRig(t, 4, 0)
	var recs []runrec.Record
	for i := 1; i <= 5; i++ {
		recs = append(recs, w.start(t, fmt.Sprintf("S%d", i)))
	}
	w.expectStarts(t, "S1", "S2", "S3", "S4")
	w.expectNoStart(t)
	for i, rec := range recs {
		want := runrec.StateSetup
		if i == 4 {
			want = runrec.StateQueued
		}
		if i < 4 && rec.State == runrec.StateQueued {
			t.Errorf("run %d queued under the cap", i+1)
		}
		if i == 4 && rec.State != want {
			t.Errorf("fifth run state %q, want queued", rec.State)
		}
		if !regexp.MustCompile(`^wave-\d{8}-\d{6}-[0-9a-f]{8}$`).MatchString(rec.Wave) {
			t.Errorf("run %d wave id %q", i+1, rec.Wave)
		}
	}
	got := w.store.Dir
	b, err := os.ReadFile(filepath.Join(got, recs[4].ID, "run.json"))
	if err != nil {
		t.Fatal(err)
	}
	var disk map[string]any
	if err := json.Unmarshal(b, &disk); err != nil {
		t.Fatal(err)
	}
	if disk["state"] != "queued" || disk["wave"] == "" || disk["wave"] == nil {
		t.Errorf("queued run.json: state %v wave %v", disk["state"], disk["wave"])
	}
	if ws, _ := disk["writes"].([]any); len(ws) != 0 {
		t.Errorf("queued run wrote: %v", ws)
	}
}

func TestWaveProjectCapHoldsASecondRun(t *testing.T) {
	w := newWaveRig(t, 0, 1)
	first := w.start(t, "S1")
	second := w.start(t, "S2")
	w.expectStart(t, "S1")
	w.expectNoStart(t)
	if first.State == runrec.StateQueued || second.State != runrec.StateQueued {
		t.Errorf("states %q %q", first.State, second.State)
	}
}

func TestQueuedRunStartsWhenASlotFrees(t *testing.T) {
	w := newWaveRig(t, 1, 0)
	w.start(t, "S1")
	w.start(t, "S2")
	third := w.start(t, "S3")
	w.expectStart(t, "S1")
	w.free <- struct{}{}
	w.expectStart(t, "S2") // oldest first
	waitState(t, w.store, third.ID, runrec.StateQueued)
	w.expectNoStart(t)
	w.free <- struct{}{}
	w.expectStart(t, "S3")
}

func TestQueuedRunOfARemovedProjectStopsWithAReason(t *testing.T) {
	w := newWaveRig(t, 1, 0)
	w.start(t, "S1")
	removed := w.start(t, "S2")
	w.expectStart(t, "S1")
	if removed.State != runrec.StateQueued {
		t.Fatal("second run must queue")
	}
	// Share the fixture path so the next project's run uses the same fake tools.
	q := w.p
	q.Name = "q"
	if err := registry.Save(w.d.cfg.RegistryPath, &registry.File{Version: registry.Version, GlobalCap: 1, Projects: []registry.Project{w.p, q}}); err != nil {
		t.Fatal(err)
	}
	request(t, w.d, "run.start", `{"project":"q","item":"S3"}`)
	if err := registry.Save(w.d.cfg.RegistryPath, &registry.File{Version: registry.Version, GlobalCap: 1, Projects: []registry.Project{q}}); err != nil {
		t.Fatal(err)
	}
	w.free <- struct{}{}
	rec := waitState(t, w.store, removed.ID, runrec.StateStopped)
	if rec.Reason != "project was removed" {
		t.Errorf("reason %q, want project was removed", rec.Reason)
	}
	w.expectStart(t, "S3") // skipping the removed project must advance the queue
	w.expectNoStart(t)
}

func TestQueuedRunStartsWithCachedRegistry(t *testing.T) {
	for _, caps := range []struct {
		name            string
		global, project int
	}{{"global", 1, 0}, {"project", 0, 1}} {
		t.Run(caps.name, func(t *testing.T) {
			w := newWaveRig(t, caps.global, caps.project)
			w.start(t, "S1")
			second := w.start(t, "S2")
			third := w.start(t, "S3")
			w.expectStart(t, "S1")
			if second.State != runrec.StateQueued || third.State != runrec.StateQueued {
				t.Fatal("runs over the cap must queue")
			}
			if err := os.WriteFile(w.d.cfg.RegistryPath, []byte(`{"projects":`), 0600); err != nil {
				t.Fatal(err)
			}
			w.free <- struct{}{}
			w.expectStart(t, "S2")
			w.expectNoStart(t) // cached caps still hold the third run
			waitState(t, w.store, third.ID, runrec.StateQueued)
			w.free <- struct{}{}
			w.expectStart(t, "S3") // a failed read must not erase the cache
		})
	}
}

func TestQueuedRunUsesLatestJobEndRegistry(t *testing.T) {
	w := newWaveRig(t, 1, 0)
	w.start(t, "S1")
	w.start(t, "S2")
	w.start(t, "S3")
	fourth := w.start(t, "S4")
	w.expectStart(t, "S1")
	if fourth.State != runrec.StateQueued {
		t.Fatal("fourth run must queue")
	}
	// Only a job-end read sees the new cap before the registry breaks.
	if err := registry.Save(w.d.cfg.RegistryPath, &registry.File{Version: registry.Version, GlobalCap: 2, Projects: []registry.Project{w.p}}); err != nil {
		t.Fatal(err)
	}
	w.free <- struct{}{}
	w.expectStarts(t, "S2", "S3")
	w.expectNoStart(t)
	if err := os.WriteFile(w.d.cfg.RegistryPath, []byte(`{"projects":`), 0600); err != nil {
		t.Fatal(err)
	}
	w.free <- struct{}{}
	w.expectStart(t, "S4")
}

func TestQueuedRunWaitsForFirstGoodRegistryRead(t *testing.T) {
	w := newWaveRig(t, 1, 0)
	// Install records without admission or recovery: neither has read a registry.
	queued, err := w.store.Create(runrec.Record{ID: "queued", Project: "p", Item: "S1", State: runrec.StateQueued,
		Worktree: filepath.Join(w.p.Path, ".worktrees", "S1"), Lineup: map[string][]runrec.LineupEntry{
			engine.RoleImplementer: {{Vendor: "claude", Model: "sonnet"}}, engine.RoleReviewer: {{Vendor: "claude", Model: "opus"}}}})
	if err != nil {
		t.Fatal(err)
	}
	held, err := w.store.Create(runrec.Record{ID: "held", Project: "p", Item: "H1", State: runrec.StatePaused})
	if err != nil {
		t.Fatal(err)
	}
	w.d.runs.runs["queued"] = &managedRun{engine: engine.Load(w.d.runDeps(w.p), w.p, queued)}
	r := &managedRun{engine: engine.Load(w.d.runDeps(w.p), w.p, held)}
	w.d.runs.runs["held"] = r
	endJob := func() {
		t.Helper()
		w.d.runs.mu.Lock()
		w.d.launchRun(r, func(context.Context) error { return nil })
		done := r.done
		w.d.runs.mu.Unlock()
		select {
		case <-done:
		case <-time.After(testWait):
			t.Fatal("job did not end")
		}
		// done closes before the queue check, which holds this lock.
		w.d.runs.mu.Lock()
		w.d.runs.mu.Unlock()
	}
	if err := os.WriteFile(w.d.cfg.RegistryPath, []byte(`{"projects":`), 0600); err != nil {
		t.Fatal(err)
	}
	endJob()
	w.expectNoStart(t)
	waitState(t, w.store, "queued", runrec.StateQueued)
	if err := registry.Save(w.d.cfg.RegistryPath, &registry.File{Version: registry.Version, GlobalCap: 1, Projects: []registry.Project{w.p}}); err != nil {
		t.Fatal(err)
	}
	endJob()
	w.expectStart(t, "S1")
}

func TestQueuedRunsRestartOldestFirst(t *testing.T) {
	w := newWaveRig(t, 1, 0)
	// Created newest id first, so the order is the creation time, not the id.
	base := time.Date(2026, 10, 20, 9, 0, 0, 0, time.UTC)
	for i, item := range []string{"S3", "S1", "S2"} {
		w.store.Now = func() time.Time { return base.Add(time.Duration(i) * time.Minute) }
		_, err := w.store.Create(runrec.Record{ID: "q-" + item, Project: "p", Item: item, State: runrec.StateQueued, Wave: "wave-x",
			Worktree: filepath.Join(w.p.Path, ".worktrees", item), Lineup: map[string][]runrec.LineupEntry{
				engine.RoleImplementer: {{Vendor: "claude", Model: "sonnet"}}, engine.RoleReviewer: {{Vendor: "claude", Model: "opus"}}}})
		if err != nil {
			t.Fatal(err)
		}
	}
	if err := w.d.recoverRuns(context.Background()); err != nil {
		t.Fatal(err)
	}
	w.expectStart(t, "S3")
	w.free <- struct{}{}
	w.expectStart(t, "S1")
	w.free <- struct{}{}
	w.expectStart(t, "S2")
}

// setRebuild stands for a drain that runs: the project and the drain state.
func (w *waveRig) setRebuild(active, state string) {
	w.d.rebuild.mu.Lock()
	w.d.rebuild.active, w.d.rebuild.state = active, state
	w.d.rebuild.mu.Unlock()
}

// S1638 (owner decision 2026-12-09, *proposed*): while a restart is pending a
// new run queues, even with room in every cap and a local run, and no queued run
// starts. When the restart is over the queued runs start in their old order.
func TestRebuildPendingQueuesNewRunsAndKeepsTheirOrder(t *testing.T) {
	w := newWaveRig(t, 10, 10)
	localLaunchers(t)
	// The order the queue is left in: the role starts race each other, but the
	// manager dequeues one run at a time, so the record writes keep the order.
	var mu sync.Mutex
	var left []string
	store := w.d.runs.deps.Store
	prev := store.OnChange
	store.OnChange = func(run *runrec.Run, before, after runrec.Record) {
		if before.State == runrec.StateQueued && after.State != runrec.StateQueued {
			mu.Lock()
			left = append(left, after.Item)
			mu.Unlock()
		}
		if prev != nil {
			prev(run, before, after)
		}
	}
	w.setRebuild(w.p.Path, RebuildDraining)
	for _, rec := range []runrec.Record{w.start(t, "S1"), w.start(t, "S2"), w.startLocal(t, "S3")} {
		if rec.State != runrec.StateQueued {
			t.Fatalf("run %s is %s while a restart is pending, want queued", rec.Item, rec.State)
		}
	}
	w.expectNoStart(t)
	// A start of the queue while the restart is pending starts nothing.
	w.d.startQueuedAfterLand()
	w.expectNoStart(t)

	w.setRebuild("", "")
	w.d.startQueuedAfterLand()
	w.expectStarts(t, "S1", "S2", "S3")
	mu.Lock()
	defer mu.Unlock()
	i1, i2 := slices.Index(left, "S1"), slices.Index(left, "S2")
	if len(left) != 3 || i1 < 0 || i2 < 0 || i1 > i2 {
		t.Fatalf("the queue was left in the order %v, want S1 before S2 and S3 too", left)
	}
}

// S1638: a released hold (the hold limit passed; adj 997) lets a new run start.
// It guards against over-holding by the new check.
//
// ork:passes-on-base
func TestRebuildReleasedHoldLetsRunsStart(t *testing.T) {
	w := newWaveRig(t, 10, 10)
	localLaunchers(t)
	w.setRebuild(w.p.Path, RebuildReleased)
	if rec := w.start(t, "S1"); rec.State == runrec.StateQueued {
		t.Fatalf("run S1 queued after the hold was released")
	}
	w.expectStart(t, "S1")
}

// S1655: while a restart is pending a queued run with room under the caps says it
// waits for the daemon rebuild. With no drain it says nothing, and a member that
// waits on another run still says what it waits on.
func TestQueuedRunSaysItWaitsForTheRestart(t *testing.T) {
	w := newWaveRig(t, 10, 10)
	for _, rec := range []runrec.Record{
		{ID: "q-plain", Project: "p", Item: "S1", State: runrec.StateQueued},
		{ID: "q-member", Project: "p", Item: "S2", State: runrec.StateQueued, After: []string{"S9"}},
	} {
		if _, err := w.store.Create(rec); err != nil {
			t.Fatal(err)
		}
	}
	waits := func() map[string]string {
		got := map[string]string{}
		for _, row := range w.d.engineRuns("p") {
			got[row.ID] = row.Wait
		}
		return got
	}
	w.setRebuild(w.p.Path, RebuildDraining)
	got := waits()
	if got["q-plain"] != engine.HoldReason {
		t.Errorf("queued run wait %q during a drain, want %q", got["q-plain"], engine.HoldReason)
	}
	if got["q-member"] != "waits on S9 (no run)" {
		t.Errorf("queued member wait %q during a drain, want waits on S9 (no run)", got["q-member"])
	}
	w.setRebuild("", "")
	if got := waits(); got["q-plain"] != "" {
		t.Errorf("queued run wait %q with no drain, want none", got["q-plain"])
	}
}

func TestQueuedRunCountsAsBusy(t *testing.T) {
	w := newWaveRig(t, 1, 0)
	// A busy run whose record rests fills the only slot, so S1 queues. It is
	// then made idle, so only the queued record can keep the daemon.
	held, err := w.store.Create(runrec.Record{ID: "held", Project: "p", Item: "H1", State: runrec.StatePaused})
	if err != nil {
		t.Fatal(err)
	}
	w.d.runs.runs["held"] = &managedRun{engine: engine.Load(w.d.runDeps(w.p), w.p, held), busy: true}
	queued := w.start(t, "S1")
	if queued.State != runrec.StateQueued {
		t.Fatalf("run over the cap: %q", queued.State)
	}
	w.d.runs.mu.Lock()
	w.d.runs.runs["held"].busy = false
	w.d.runs.mu.Unlock()
	if !w.d.activeRuns() {
		t.Error("a queued run must count as active")
	}
	if _, err := w.d.stopDaemon(StopParams{}); err == nil || !strings.Contains(err.Error(), "running") {
		t.Errorf("daemon stop without force accepted with a queued run: %v", err)
	}
	clock := &fakeClock{}
	exited := false
	idle := &idleTimer{clock: clock, timeout: func() time.Duration { return time.Minute }, waveRunning: w.d.activeRuns, onIdle: func() { exited = true }}
	idle.start()
	defer idle.stop()
	clock.Advance(time.Minute)
	if exited {
		t.Error("idle timer fired with a queued run")
	}
}

func TestRunDaemonRoutesTheRelayReportReads(t *testing.T) {
	d, s, p := runDaemon(t, nil)
	var log bytes.Buffer
	d.runs.reports.log = &log
	run := statsReportRun(t, s, "routed-report")
	if err := run.Update(func(r *runrec.Record) { r.State = runrec.StateStopped }); err != nil {
		t.Fatal(err)
	}
	d.runs.reports.wg.Wait()
	if got := log.String(); got != "" {
		t.Errorf("relay report logged an error: %q", got)
	}
	want := []string{"list", "--all", "--json", "--lean", "--root", p.Path}
	var calls []clitest.Call
	for _, call := range lastFake.Calls() {
		if call.Tool == "slicer" && len(call.Args) > 0 && call.Args[0] == "list" {
			calls = append(calls, call)
		}
	}
	if len(calls) != 1 || !slices.Equal(calls[0].Args, want) {
		t.Errorf("relay report list calls = %v, want one slicer %v", calls, want)
	}
}

func TestWithoutRelayReportReads(t *testing.T) {
	keep := []clitest.Call{
		{Tool: "adj", Args: []string{"relay-run", "stats"}},
		{Tool: "slicer"},
		{Tool: "slicer", Args: []string{"relay-run"}},
		{Tool: "slicer", Args: []string{"other", "stats"}},
		{Tool: "slicer", Args: []string{"relay-run", "begin"}},
		{Tool: "adj", Args: []string{"list", "--all", "--json", "--lean"}},
		{Tool: "slicer", Args: []string{"list"}},
		{Tool: "slicer", Args: []string{"other", "--all", "--json", "--lean"}},
		{Tool: "slicer", Args: []string{"list", "--json", "--lean"}},
		{Tool: "slicer", Args: []string{"list", "--all", "--lean"}},
		{Tool: "slicer", Args: []string{"list", "--all", "--json"}},
		{Tool: "adj", Args: []string{"log", "--action", "status"}},
		{Tool: "slicer", Args: []string{"log", "--action"}},
		{Tool: "slicer", Args: []string{"log", "--item", "S1", "--action", "edit"}},
		{Tool: "slicer", Args: []string{"log", "--action", "edit"}},
		{Tool: "adj", Args: []string{"relay-run", "list", "--json", "--lean", "--root", "project"}},
		{Tool: "slicer", Args: []string{"relay-run", "list", "--json", "--lean"}},
		{Tool: "slicer", Args: []string{"relay-run", "list", "--json", "--lean", "--active", "--root", "project"}},
		{Tool: "slicer", Args: []string{"plan-parallel", "--json", "--lean"}},
	}
	calls := append([]clitest.Call{{Tool: "slicer", Args: []string{"log", "--action", "status", "--action", "add"}}, {Tool: "slicer", Args: []string{"relay-run", "stats"}}}, keep...)
	calls = append(calls, clitest.Call{Tool: "slicer", Args: []string{"relay-run", "list", "--json", "--lean", "--root", "project"}})
	calls = append(calls, clitest.Call{Tool: "slicer", Args: []string{"relay-run", "stats", "--json", "--root", "project"}})
	calls = append(calls,
		clitest.Call{Tool: "slicer", Args: []string{"list", "--all", "--json", "--lean"}},
		clitest.Call{Tool: "slicer", Args: []string{"list", "--all", "--json", "--lean", "--root", "project"}},
		clitest.Call{Tool: "slicer", Args: []string{"plan-parallel", "--json", "--lean", "--root", "project"}},
	)
	if got := withoutRelayReportReads(calls); !reflect.DeepEqual(got, keep) {
		t.Errorf("withoutRelayReportReads = %v, want %v", got, keep)
	}
}

func withoutRelayReportReads(calls []clitest.Call) []clitest.Call {
	var kept []clitest.Call
	for _, call := range calls {
		if call.Tool == "slicer" && len(call.Args) >= 2 && call.Args[0] == "relay-run" && call.Args[1] == "stats" {
			continue
		}
		if call.Tool == "slicer" && len(call.Args) >= 4 && slices.Equal(call.Args[:4], []string{"list", "--all", "--json", "--lean"}) {
			continue
		}
		// The burndown's log read (S1504).
		if call.Tool == "slicer" && len(call.Args) >= 3 && slices.Equal(call.Args[:3], []string{"log", "--action", "status"}) {
			continue
		}
		// The spec checks' ledger read (S1506).
		if call.Tool == "slicer" && len(call.Args) >= 5 && slices.Equal(call.Args[:5], []string{"relay-run", "list", "--json", "--lean", "--root"}) {
			continue
		}
		// The handoff's ready read (S2016).
		if call.Tool == "slicer" && len(call.Args) >= 4 && slices.Equal(call.Args[:4], []string{"plan-parallel", "--json", "--lean", "--root"}) {
			continue
		}
		kept = append(kept, call)
	}
	return kept
}

func TestStopQueuedRunMakesNoWrites(t *testing.T) {
	w := newWaveRig(t, 1, 0)
	// The handoff save reads slicer and git in the background, which would race the call count (S2040).
	w.d.runs.handoffs.write = func(context.Context) error { return nil }
	w.start(t, "S1")
	queued := w.start(t, "S2")
	w.expectStart(t, "S1")
	before := len(withoutRelayReportReads(w.fake.Calls()))
	rec, err := w.d.ownerRun(context.Background(), MethodRunStop, RunAction{Run: queued.ID})
	if err != nil {
		t.Fatal(err)
	}
	if rec.State != runrec.StateStopped || len(rec.Writes) != 0 {
		t.Errorf("stopped queued run: state %q writes %+v", rec.State, rec.Writes)
	}
	if got := withoutRelayReportReads(w.fake.Calls()); len(got) != before {
		t.Errorf("queued stop called tools: %v", got[before:])
	}
}

// mkPaused stores a paused run of project p, as a restart would find it.
func (w *waveRig) mkPaused(t *testing.T, id, item string, pending *runrec.Pending, resume *runrec.ResumeRequest) {
	t.Helper()
	_, err := w.store.Create(runrec.Record{ID: id, Project: "p", Item: item, State: runrec.StatePaused, Pending: pending, Resume: resume,
		Worktree: filepath.Join(w.p.Path, ".worktrees", item), Lineup: map[string][]runrec.LineupEntry{
			engine.RoleImplementer: {{Vendor: "claude", Model: "sonnet"}}, engine.RoleReviewer: {{Vendor: "claude", Model: "opus"}}}})
	if err != nil {
		t.Fatal(err)
	}
}

func errorPause() *runrec.Pending {
	return &runrec.Pending{Kind: runrec.PendingError, State: runrec.StateImplement, Role: engine.RoleImplementer, Reason: "x"}
}

func questionPause() *runrec.Pending {
	return &runrec.Pending{Kind: runrec.PendingQuestion, State: runrec.StateImplement, Role: engine.RoleImplementer, Reason: "q", Question: "which?"}
}

// retryNoWait asks for a retry the way the CLI does: the reply comes once the
// action is applied, or at once when the resume waits.
func (w *waveRig) retryNoWait(t *testing.T, run string) RunReply {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), testWait)
	defer cancel()
	reply, err := w.d.ownerRunReply(ctx, MethodRunRetry, RunAction{Run: run, NoWait: true})
	if err != nil {
		t.Fatalf("retry %s: %v", run, err)
	}
	return reply
}

func (w *waveRig) record(t *testing.T, id string) runrec.Record {
	t.Helper()
	r, err := w.store.Open(id)
	if err != nil {
		t.Fatal(err)
	}
	return r.Snapshot()
}

// mkLocalPaused is mkPaused for a local-primary run, whose admitted implementer
// is claude-local.
func (w *waveRig) mkLocalPaused(t *testing.T, id, item string, pending *runrec.Pending, resume *runrec.ResumeRequest) {
	t.Helper()
	if _, err := w.store.Create(runrec.Record{ID: id, Project: "p", Item: item, State: runrec.StatePaused, Pending: pending, Resume: resume,
		Worktree: filepath.Join(w.p.Path, ".worktrees", item), Lineup: map[string][]runrec.LineupEntry{
			engine.RoleImplementer: {{Vendor: "claude-local", Model: "qwen3.8-27b"}}}}); err != nil {
		t.Fatal(err)
	}
}

// holdLocalPool takes every local slot, so a local run over the pool waits. The
// releases run at cleanup; a test may free one earlier.
func holdLocalPool(t *testing.T, d *Daemon) []func() {
	t.Helper()
	var holds []func()
	for range engine.DefaultLocalSlotCap {
		release, ok := d.runs.deps.Vendors.TryAcquire("claude-local")
		if !ok {
			t.Fatal("the local pool has no free slot to hold")
		}
		holds = append(holds, release)
	}
	t.Cleanup(func() {
		for _, release := range holds {
			release()
		}
	})
	return holds
}

// TestRetryOfALocalLandPauseStartsUnderAFullPool pins that a retry of a local run
// paused at landing takes no local slot, so it starts while the pool is full
// (adj 760, adj 1341, S2139).
func TestRetryOfALocalLandPauseStartsUnderAFullPool(t *testing.T) {
	w := newWaveRig(t, 10, 10)
	localLaunchers(t)
	w.mkLocalPaused(t, "s1", "S1", &runrec.Pending{Kind: runrec.PendingError, State: runrec.StateLand, Reason: "seeded"}, nil)
	if err := w.d.recoverRuns(context.Background()); err != nil {
		t.Fatal(err)
	}
	holdLocalPool(t, w.d)
	reply := w.retryNoWait(t, "s1")
	if reply.Resume != nil || strings.Contains(reply.Message, "waits for a slot") {
		t.Fatalf("reply resume %+v message %q, want the land retry to start at once", reply.Resume, reply.Message)
	}
	waitFor(t, "landing ran and paused again", func() bool {
		got := w.record(t, "s1")
		return got.Pending != nil && got.Pending.Reason != "seeded"
	})
	if got := w.record(t, "s1"); got.Resume != nil {
		t.Errorf("stored resume %+v, want none", got.Resume)
	}
}

// TestStoredLandResumeStartsUnderAFullPool pins that a landing resume stored
// while the pool was full (before a landing took no slot) starts with the pool
// still full (adj 760, S2139).
func TestStoredLandResumeStartsUnderAFullPool(t *testing.T) {
	w := newWaveRig(t, 10, 10)
	localLaunchers(t)
	w.mkLocalPaused(t, "s1", "S1", &runrec.Pending{Kind: runrec.PendingError, State: runrec.StateLand, Reason: "seeded"},
		&runrec.ResumeRequest{Method: runrec.ResumeRetry, At: time.Now()})
	holdLocalPool(t, w.d)
	if err := w.d.recoverRuns(context.Background()); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "stored landing resume ran with the pool full", func() bool {
		got := w.record(t, "s1")
		return got.Resume == nil && got.Pending != nil && got.Pending.Reason != "seeded"
	})
}

// TestRefusedRetryOfALocalRunGivesItsSlotBack pins that a retry which ends before
// its advance, because a queued owner question is asked first, leaves the run
// paused with no local slot: the resume took one to start, and the job end gives
// it back (adj 1341, S2139).
func TestRefusedRetryOfALocalRunGivesItsSlotBack(t *testing.T) {
	w := newWaveRig(t, 10, 10)
	localLaunchers(t)
	w.mkLocalPaused(t, "s1", "S1", errorPause(), nil)
	run, err := w.store.Open("s1")
	if err != nil {
		t.Fatal(err)
	}
	if err := run.Update(func(r *runrec.Record) { r.QueuedQuestions = []runrec.Pending{*questionPause()} }); err != nil {
		t.Fatal(err)
	}
	if err := w.d.recoverRuns(context.Background()); err != nil {
		t.Fatal(err)
	}
	holds := holdLocalPool(t, w.d)
	reply := w.retryNoWait(t, "s1")
	if reply.Resume == nil {
		t.Fatal("retry with the pool full did not wait for a slot")
	}
	holds[0]()
	waitFor(t, "the resume was taken from the record", func() bool { return w.record(t, "s1").Resume == nil })
	waitIdle(t, w.d, "s1")
	if got := w.record(t, "s1"); got.State != runrec.StatePaused || got.Pending == nil || got.Pending.Kind != runrec.PendingQuestion {
		t.Fatalf("after the refused resume: state %s pending %+v, want the queued question", got.State, got.Pending)
	}
	if got := w.d.runs.deps.Vendors.HeldLocal(); got != engine.DefaultLocalSlotCap-1 {
		t.Fatalf("HeldLocal = %d after the refused resume ended, want %d", got, engine.DefaultLocalSlotCap-1)
	}
}

func TestRetryOfAPausedRunWaitsForTheProjectSlot(t *testing.T) {
	w := newWaveRig(t, 0, 1)
	w.mkPaused(t, "s1", "S1", errorPause(), nil)
	if err := w.d.recoverRuns(context.Background()); err != nil {
		t.Fatal(err)
	}
	w.start(t, "S2") // the paused run holds no slot, so S2 starts
	w.expectStart(t, "S2")
	reply := w.retryNoWait(t, "s1")
	if reply.State != runrec.StatePaused || reply.Resume == nil || reply.Resume.Method != runrec.ResumeRetry {
		t.Fatalf("reply: state %q resume %+v, want paused with a retry waiting", reply.State, reply.Resume)
	}
	if !strings.Contains(reply.Message, "waits for a slot") {
		t.Errorf("reply message %q", reply.Message)
	}
	w.expectNoStart(t)
	if got := w.record(t, "s1"); got.State != runrec.StatePaused || got.Resume == nil {
		t.Fatalf("stored record: state %q resume %+v", got.State, got.Resume)
	}
	w.free <- struct{}{} // S2 ends
	w.expectStart(t, "S1")
	waitFor(t, "resume cleared", func() bool { return w.record(t, "s1").Resume == nil })
}

func TestRetryImplementerWaitsAndReachesEngine(t *testing.T) {
	w := newWaveRig(t, 0, 1)
	w.mkPaused(t, "s1", "S1", errorPause(), nil)
	if err := w.d.recoverRuns(context.Background()); err != nil {
		t.Fatal(err)
	}
	w.start(t, "S2")
	w.expectStart(t, "S2")
	result, err := w.d.handle(context.Background(), MethodRunRetry, json.RawMessage(`{"run":"s1","no_wait":true,"implementer":[{"vendor":" Claude ","model":"sonnet","effort":"high"}]}`))
	if err != nil {
		t.Fatal(err)
	}
	reply := result.(RunReply)
	want := []runrec.LineupEntry{{Vendor: "claude", Model: "sonnet", Effort: "high"}}
	if reply.Resume == nil || !reflect.DeepEqual(reply.Resume.Implementer, want) {
		t.Fatalf("queued resume: %+v, want %+v", reply.Resume, want)
	}
	w.free <- struct{}{}
	w.expectStart(t, "S1")
	waitFor(t, "lineup stored", func() bool { return reflect.DeepEqual(w.record(t, "s1").Lineup[engine.RoleImplementer], want) })
}

// S346 (*proposed*; adj 479): a retry with --allow that waits for a slot keeps
// the patterns in its resume request and stores them as the run's grants when
// it starts. A bad pattern does not wait.
func TestRetryAllowWaitsForASlotAndIsStoredWhenItStarts(t *testing.T) {
	w := newWaveRig(t, 0, 1)
	w.mkPaused(t, "s1", "S1", errorPause(), nil)
	if err := w.d.recoverRuns(context.Background()); err != nil {
		t.Fatal(err)
	}
	w.start(t, "S2")
	w.expectStart(t, "S2")
	ctx, cancel := context.WithTimeout(context.Background(), testWait)
	defer cancel()
	if _, err := w.d.ownerRunReply(ctx, MethodRunRetry, RunAction{Run: "s1", Allow: []string{"Bash(make test*)", " "}, NoWait: true}); err == nil || !strings.Contains(err.Error(), "blank pattern") {
		t.Fatalf("a retry with a blank pattern: %v", err)
	}
	if got := w.record(t, "s1"); got.Resume != nil || len(got.Grants) != 0 {
		t.Fatalf("a refused retry stored resume %+v grants %v", got.Resume, got.Grants)
	}
	reply, err := w.d.ownerRunReply(ctx, MethodRunRetry, RunAction{Run: "s1", Allow: []string{"Bash(make test*)"}, NoWait: true})
	if err != nil {
		t.Fatal(err)
	}
	if reply.Resume == nil || !reflect.DeepEqual(reply.Resume.Allow, []string{"Bash(make test*)"}) {
		t.Fatalf("reply resume %+v, want the patterns kept", reply.Resume)
	}
	if got := w.record(t, "s1"); len(got.Grants) != 0 {
		t.Errorf("the grant was stored before the run started: %v", got.Grants)
	}
	w.free <- struct{}{} // S2 ends
	w.expectStart(t, "S1")
	waitFor(t, "grant stored", func() bool {
		return reflect.DeepEqual(w.record(t, "s1").Grants, []string{"Bash(make test*)"})
	})
}

func TestAnswerOfAPausedRunWaitsForTheGlobalSlot(t *testing.T) {
	w := newWaveRig(t, 1, 0)
	q := w.p
	q.Name = "q"
	if err := registry.Save(w.d.cfg.RegistryPath, &registry.File{Version: registry.Version, GlobalCap: 1, Projects: []registry.Project{w.p, q}}); err != nil {
		t.Fatal(err)
	}
	w.mkPaused(t, "a1", "A1", questionPause(), nil)
	if err := w.d.recoverRuns(context.Background()); err != nil {
		t.Fatal(err)
	}
	request(t, w.d, "run.start", `{"project":"q","item":"B1"}`)
	w.expectStart(t, "B1")
	b := request(t, w.d, "run.answer", `{"run":"a1","text":"use stdlib","no_wait":true}`)
	var reply RunReply
	if err := json.Unmarshal(b, &reply); err != nil {
		t.Fatal(err)
	}
	if reply.State != runrec.StatePaused || reply.Resume == nil || reply.Resume.Method != runrec.ResumeAnswer || reply.Resume.Text != "use stdlib" {
		t.Fatalf("reply: %s", b)
	}
	if !strings.Contains(reply.Message, "waits for a slot") {
		t.Errorf("reply message %q", reply.Message)
	}
	w.expectNoStart(t)
	w.free <- struct{}{} // B1 ends
	w.expectStart(t, "A1")
	brief, _ := w.briefs.Load("A1")
	if got, _ := brief.(string); !strings.Contains(got, "use stdlib") {
		t.Errorf("A1 brief lacks the stored answer: %q", got)
	}
}

func TestAWaitingResumeGoesBeforeTheOldestQueuedRun(t *testing.T) {
	w := newWaveRig(t, 0, 1)
	w.mkPaused(t, "s1", "S1", errorPause(), nil)
	if err := w.d.recoverRuns(context.Background()); err != nil {
		t.Fatal(err)
	}
	w.start(t, "S2")
	w.expectStart(t, "S2")
	s3 := w.start(t, "S3")
	if s3.State != runrec.StateQueued {
		t.Fatalf("S3 state %q, want queued", s3.State)
	}
	w.retryNoWait(t, "s1")
	w.expectNoStart(t)   // the resume waits for S2's slot
	w.free <- struct{}{} // S2 ends
	w.expectStart(t, "S1")
	w.expectNoStart(t)
	waitState(t, w.store, s3.ID, runrec.StateQueued)
	w.free <- struct{}{} // S1 ends
	w.expectStart(t, "S3")
}

func TestRetryWithRoomStartsAtOnce(t *testing.T) {
	w := newWaveRig(t, 0, 1)
	w.mkPaused(t, "s1", "S1", errorPause(), nil)
	if err := w.d.recoverRuns(context.Background()); err != nil {
		t.Fatal(err)
	}
	reply := w.retryNoWait(t, "s1")
	w.expectStart(t, "S1")
	if reply.Resume != nil || reply.Message != "" {
		t.Errorf("a resume with room waited: resume %+v message %q", reply.Resume, reply.Message)
	}
}

func TestApproveStillBypassesTheCaps(t *testing.T) {
	w := newWaveRig(t, 0, 1)
	if _, err := w.store.Create(runrec.Record{ID: "p1", Project: "p", Item: "P1", State: runrec.StateAwaitingApproval,
		Worktree: filepath.Join(w.p.Path, ".worktrees", "P1"), Lineup: map[string][]runrec.LineupEntry{
			engine.RoleImplementer: {{Vendor: "claude", Model: "sonnet"}}, engine.RoleReviewer: {{Vendor: "claude", Model: "opus"}}}}); err != nil {
		t.Fatal(err)
	}
	if err := w.d.recoverRuns(context.Background()); err != nil {
		t.Fatal(err)
	}
	w.start(t, "S2")
	w.expectStart(t, "S2") // fills the project cap of 1
	ctx, cancel := context.WithTimeout(context.Background(), testWait)
	defer cancel()
	go w.d.ownerRun(ctx, MethodRunApprove, RunAction{Run: "p1"})
	w.expectStart(t, "P1") // the finish step runs a role at once, over the cap
}

func TestAWaitingResumeSurvivesARestart(t *testing.T) {
	w := newWaveRig(t, 0, 1)
	resume := &runrec.ResumeRequest{Method: runrec.ResumeAnswer, Text: "use stdlib", At: time.Now()}
	w.mkPaused(t, "s1", "S1", questionPause(), resume)
	if err := w.d.recoverRuns(context.Background()); err != nil {
		t.Fatal(err)
	}
	w.expectStart(t, "S1") // a free slot starts the stored resume
	brief, _ := w.briefs.Load("S1")
	if got, _ := brief.(string); !strings.Contains(got, "use stdlib") {
		t.Errorf("S1 brief lacks the stored answer: %q", got)
	}
	waitFor(t, "resume cleared", func() bool { return w.record(t, "s1").Resume == nil })
}

func TestARestartStartsTheOldestWaitingResumeFirst(t *testing.T) {
	w := newWaveRig(t, 0, 1)
	at := time.Now()
	// The ids sort against the request times, so only the times can order them.
	w.mkPaused(t, "a-late", "S2", errorPause(), &runrec.ResumeRequest{Method: runrec.ResumeRetry, At: at})
	w.mkPaused(t, "b-early", "S1", errorPause(), &runrec.ResumeRequest{Method: runrec.ResumeRetry, At: at.Add(-time.Minute)})
	if err := w.d.recoverRuns(context.Background()); err != nil {
		t.Fatal(err)
	}
	w.expectStart(t, "S1")
	w.expectNoStart(t) // the project cap of 1 holds the later resume
	if got := w.record(t, "a-late"); got.State != runrec.StatePaused || got.Resume == nil {
		t.Fatalf("later resume: state %q resume %+v", got.State, got.Resume)
	}
	w.free <- struct{}{}
	w.expectStart(t, "S2")
}

func TestAWaitingRetryKeepsItsRoundGrant(t *testing.T) {
	w := newWaveRig(t, 0, 1)
	w.mkPaused(t, "s1", "S1", &runrec.Pending{Kind: runrec.PendingRounds, State: runrec.StateImplement, Role: engine.RoleImplementer, Round: 1, Reason: "rounds"}, nil)
	if err := w.d.recoverRuns(context.Background()); err != nil {
		t.Fatal(err)
	}
	w.start(t, "S2")
	w.expectStart(t, "S2")
	reply, err := w.d.ownerRunReply(context.Background(), MethodRunRetry, RunAction{Run: "s1", Rounds: 3, NoWait: true})
	if err != nil || reply.Resume == nil || reply.Resume.Rounds != 3 {
		t.Fatalf("retry --rounds 3: resume %+v, err %v", reply.Resume, err)
	}
	w.free <- struct{}{} // S2 ends
	w.expectStart(t, "S1")
	if got := w.record(t, "s1"); got.RoundLimit != 3 {
		t.Errorf("round limit %d, want the stored grant of 3", got.RoundLimit)
	}
}

func TestStopClearsAWaitingResume(t *testing.T) {
	w := newWaveRig(t, 0, 1)
	w.mkPaused(t, "s1", "S1", errorPause(), nil)
	if err := w.d.recoverRuns(context.Background()); err != nil {
		t.Fatal(err)
	}
	w.start(t, "S2")
	w.expectStart(t, "S2")
	w.start(t, "S3")
	w.retryNoWait(t, "s1")
	w.expectNoStart(t)
	b := request(t, w.d, "run.stop", `{"run":"s1"}`)
	var stopped runrec.Record
	if err := json.Unmarshal(b, &stopped); err != nil {
		t.Fatal(err)
	}
	if stopped.State != runrec.StateStopped || stopped.Resume != nil {
		t.Fatalf("stopped reply: state %q resume %+v", stopped.State, stopped.Resume)
	}
	if got := w.record(t, "s1"); got.State != runrec.StateStopped || got.Resume != nil {
		t.Fatalf("stored record: state %q resume %+v", got.State, got.Resume)
	}
	w.free <- struct{}{} // S2 ends
	w.expectStart(t, "S3")
	w.expectNoStart(t)
}

func TestASecondResumeIsRefusedWhileOneWaits(t *testing.T) {
	w := newWaveRig(t, 0, 1)
	w.mkPaused(t, "s1", "S1", errorPause(), nil)
	if err := w.d.recoverRuns(context.Background()); err != nil {
		t.Fatal(err)
	}
	w.start(t, "S2")
	w.expectStart(t, "S2")
	w.retryNoWait(t, "s1")
	_, err := w.d.ownerRunReply(context.Background(), MethodRunRetry, RunAction{Run: "s1", NoWait: true})
	if err == nil || !strings.Contains(err.Error(), "already has a resume waiting; use ork stop s1") {
		t.Fatalf("second retry error: %v", err)
	}
}

// A second answer or retry is refused as a waiting resume whatever the kind of
// the first one or of the pause.
func TestACrossKindResumeIsRefusedWhileOneWaits(t *testing.T) {
	for _, tc := range []struct {
		name    string
		pause   *runrec.Pending
		first   string
		second  string
		secondA RunAction
	}{
		{"answer while a retry waits", errorPause(), MethodRunRetry, MethodRunAnswer, RunAction{Run: "s1", Text: "use stdlib", NoWait: true}},
		{"retry while an answer waits", questionPause(), MethodRunAnswer, MethodRunRetry, RunAction{Run: "s1", NoWait: true}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w := newWaveRig(t, 0, 1)
			w.mkPaused(t, "s1", "S1", tc.pause, nil)
			if err := w.d.recoverRuns(context.Background()); err != nil {
				t.Fatal(err)
			}
			w.start(t, "S2")
			w.expectStart(t, "S2")
			if _, err := w.d.ownerRunReply(context.Background(), tc.first, RunAction{Run: "s1", Text: "use stdlib", NoWait: true}); err != nil {
				t.Fatal(err)
			}
			_, err := w.d.ownerRunReply(context.Background(), tc.second, tc.secondA)
			if err == nil || err.Error() != "run s1 already has a resume waiting; use ork stop s1" {
				t.Fatalf("second %s: %v", tc.second, err)
			}
		})
	}
}

// The retry reply carries the wait note, as the answer reply does, so a client
// can show it (S274).
func TestRetryReplyCarriesTheWaitNote(t *testing.T) {
	w := newWaveRig(t, 0, 1)
	w.mkPaused(t, "s1", "S1", errorPause(), nil)
	if err := w.d.recoverRuns(context.Background()); err != nil {
		t.Fatal(err)
	}
	w.start(t, "S2")
	w.expectStart(t, "S2")
	var reply RunReply
	if err := json.Unmarshal(request(t, w.d, "run.retry", `{"run":"s1","no_wait":true}`), &reply); err != nil {
		t.Fatal(err)
	}
	if reply.Message != ResumeWaitNote || reply.Resume == nil {
		t.Fatalf("retry reply: message %q resume %+v", reply.Message, reply.Resume)
	}
}

func TestARetryThatTheEngineWouldRefuseDoesNotWait(t *testing.T) {
	w := newWaveRig(t, 0, 1)
	w.mkPaused(t, "s1", "S1", errorPause(), nil)
	if err := w.d.recoverRuns(context.Background()); err != nil {
		t.Fatal(err)
	}
	w.start(t, "S2")
	w.expectStart(t, "S2")
	// Rounds can only be granted at a rounds pause; the owner hears that now.
	_, err := w.d.ownerRunReply(context.Background(), MethodRunRetry, RunAction{Run: "s1", Rounds: 3, NoWait: true})
	if err == nil || !strings.Contains(err.Error(), "rounds can only be granted at a rounds pause") {
		t.Fatalf("retry --rounds error: %v", err)
	}
	if got := w.record(t, "s1"); got.Resume != nil {
		t.Errorf("a refused retry stored %+v", got.Resume)
	}
}

func TestStatusNamesAWaitingResume(t *testing.T) {
	for _, tc := range []struct {
		name            string
		global, project int
		want            string
	}{{"project", 0, 1, "resume waits for a slot under project cap 1; next: ork stop s1"}, {"global", 1, 0, "resume waits for a slot under global cap 1; next: ork stop s1"}} {
		t.Run(tc.name, func(t *testing.T) {
			w := newWaveRig(t, tc.global, tc.project)
			w.mkPaused(t, "s1", "S1", errorPause(), nil)
			if err := w.d.recoverRuns(context.Background()); err != nil {
				t.Fatal(err)
			}
			w.start(t, "S2")
			w.expectStart(t, "S2")
			w.retryNoWait(t, "s1")
			var found bool
			for _, run := range w.d.engineRuns("p") {
				if run.ID == "s1" {
					found = true
					if run.Wait != tc.want {
						t.Errorf("wait %q, want %q", run.Wait, tc.want)
					}
					if !run.ResumeWaiting {
						t.Error("status does not mark the run as resume waiting")
					}
				}
			}
			if !found {
				t.Fatal("run s1 is not in status")
			}
		})
	}
}

func TestEngineRunCarriesResumeQueueTime(t *testing.T) {
	d, store, _ := runDaemon(t, nil)
	at := time.Date(2026, 11, 20, 12, 0, 0, 0, time.UTC)
	if _, err := store.Create(runrec.Record{ID: "waiting", Project: "p", Item: "S1", State: runrec.StatePaused,
		Resume: &runrec.ResumeRequest{Method: runrec.ResumeRetry, At: at}}); err != nil {
		t.Fatal(err)
	}
	b, err := json.Marshal(d.engineRuns("p"))
	if err != nil {
		t.Fatal(err)
	}
	var rows []struct {
		ResumeQueuedAt time.Time `json:"resume_queued_at"`
	}
	if err := json.Unmarshal(b, &rows); err != nil {
		t.Fatal(err)
	}
	if len(rows) != 1 || !rows[0].ResumeQueuedAt.Equal(at) {
		t.Errorf("resume queue time missing from engine snapshot: %s", b)
	}
}

func TestEngineRunRolesWire(t *testing.T) {
	d, store, _ := runDaemon(t, nil)
	at := time.Date(2026, 10, 19, 16, 40, 0, 0, time.UTC)
	role := runrec.RoleRecord{Role: "implementer", Round: 2, Vendor: "claude", Model: "sonnet", Effort: "high", Step: "step-2", StartedAt: at, EndedAt: at.Add(time.Minute), Exit: "ok", Session: "private-session", PGID: 123, Report: "implementer-2.md"}
	if _, err := store.Create(runrec.Record{ID: "tree", Project: "p", Item: "S55", State: "paused", Roles: []runrec.RoleRecord{role}}); err != nil {
		t.Fatal(err)
	}
	b, err := json.Marshal(d.engineRuns("p"))
	if err != nil {
		t.Fatal(err)
	}
	var got []struct {
		Roles []map[string]any `json:"roles"`
	}
	if err := json.Unmarshal(b, &got); err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || len(got[0].Roles) != 1 {
		t.Fatalf("missing roles: %s", b)
	}
	want := map[string]any{"report": "implementer-2.md", "role": "implementer", "round": float64(2), "vendor": "claude", "model": "sonnet", "effort": "high", "step": "step-2", "started_at": at.Format(time.RFC3339), "ended_at": at.Add(time.Minute).Format(time.RFC3339), "exit": "ok"}
	if !reflect.DeepEqual(got[0].Roles[0], want) {
		t.Fatalf("roles wire: got %s, want %v", b, want)
	}
}

func wireRunError(t *testing.T, row EngineRun) string {
	t.Helper()
	b, err := json.Marshal(row)
	if err != nil {
		t.Fatal(err)
	}
	var wire struct {
		Error string `json:"error"`
	}
	if err := json.Unmarshal(b, &wire); err != nil {
		t.Fatal(err)
	}
	return wire.Error
}

// The wire row of a queued run carries the record's planned lineup, so the TUI
// can show what will run before it starts (S267, ui.queued-plan-source).
func TestEngineRunCarriesThePlannedLineup(t *testing.T) {
	d, store, p := runDaemon(t, nil)
	lineup := map[string][]runrec.LineupEntry{
		engine.RoleImplementer: {{Vendor: "claude", Model: "sonnet", Effort: "high"}},
		engine.RoleReviewer:    {{Vendor: "codex", Model: "sol", Effort: "medium"}, {Vendor: "claude", Model: "opus", Effort: "high"}},
	}
	if _, err := store.Create(runrec.Record{ID: "queued", Project: p.Name, Item: "S1", State: runrec.StateQueued, Lineup: lineup}); err != nil {
		t.Fatal(err)
	}
	rows := d.engineRuns(p.Name)
	if len(rows) != 1 {
		t.Fatalf("rows = %d, want 1", len(rows))
	}
	if !reflect.DeepEqual(rows[0].Lineup, lineup) {
		t.Errorf("wire lineup = %v, want the record's %v", rows[0].Lineup, lineup)
	}
}

func TestBackgroundErrorStaysOnTheWireRow(t *testing.T) {
	d, store, p := runDaemon(t, nil)
	run, err := store.Create(runrec.Record{ID: "failed", Project: p.Name, State: runrec.StateImplement})
	if err != nil {
		t.Fatal(err)
	}
	r := &managedRun{engine: engine.Load(d.runDeps(p), p, run)}
	d.runs.mu.Lock()
	d.runs.runs["failed"] = r
	d.launchRun(r, func(context.Context) error { return errors.New("background broke") })
	d.runs.mu.Unlock()
	waitIdle(t, d, "failed")
	row := d.engineRuns(p.Name)[0]
	if got := wireRunError(t, row); got != "background broke" {
		t.Errorf("background row error = %q, want background broke", got)
	}
	for _, method := range []string{MethodStatus, MethodSnapshot} {
		wire := request(t, d, method, `{"project":"p"}`)
		if !strings.Contains(string(wire), `"error":"background broke"`) {
			t.Errorf("%s lost background error: %s", method, wire)
		}
	}
	if row.State != runrec.StateImplement {
		t.Errorf("failure changed state: %s", row.State)
	}
	b, err := os.ReadFile(filepath.Join(store.RunDir("failed"), "run.json"))
	if err != nil {
		t.Fatal(err)
	}
	var disk map[string]any
	if err := json.Unmarshal(b, &disk); err != nil {
		t.Fatal(err)
	}
	if _, ok := disk["error"]; ok {
		t.Error("run.json contains error")
	}
	if !d.activeRuns() {
		t.Error("background failure must remain active")
	}
	if _, err := d.stopDaemon(StopParams{}); err == nil {
		t.Error("background failure allowed daemon stop")
	}
	started := make(chan struct{})
	release := make(chan struct{})
	d.runs.mu.Lock()
	d.launchRun(r, func(ctx context.Context) error {
		close(started)
		select {
		case <-release:
			return nil
		case <-ctx.Done():
			return ctx.Err()
		}
	})
	cleared := r.failure == nil
	d.runs.mu.Unlock()
	<-started
	if !cleared {
		t.Error("launch did not clear previous error")
	}
	if got := wireRunError(t, d.engineRuns(p.Name)[0]); got != "" {
		t.Errorf("busy row kept error: %q", got)
	}
	close(release)
	waitIdle(t, d, "failed")
	if _, err := d.ownerRun(context.Background(), MethodRunStop, RunAction{Run: "failed"}); err != nil {
		t.Fatal(err)
	}
	if got := wireRunError(t, d.engineRuns(p.Name)[0]); got != "" {
		t.Errorf("next job retained error: %q", got)
	}
}

func TestBackgroundErrorCanceledIsNotFailure(t *testing.T) {
	d, store, p := runDaemon(t, nil)
	run, err := store.Create(runrec.Record{ID: "cancelled", Project: p.Name, State: runrec.StateImplement})
	if err != nil {
		t.Fatal(err)
	}
	r := &managedRun{engine: engine.Load(d.runDeps(p), p, run)}
	d.runs.mu.Lock()
	d.runs.runs["cancelled"] = r
	d.launchRun(r, func(ctx context.Context) error { <-ctx.Done(); return fmt.Errorf("round: %w", ctx.Err()) })
	r.cancel()
	d.runs.mu.Unlock()
	waitIdle(t, d, "cancelled")
	if got := wireRunError(t, d.engineRuns(p.Name)[0]); got != "" {
		t.Errorf("canceled job recorded failure: %q", got)
	}
}

// TestRecoverRunsWritesTheRunMapUnderTheLock exercises every publication path.
// Run with -race: the reader uses the same lock as run-manager clients.
func TestRecoverRunsWritesTheRunMapUnderTheLock(t *testing.T) {
	for _, tc := range []struct {
		name    string
		state   string
		removed bool
		failed  bool
	}{
		{name: "queued", state: runrec.StateQueued},
		{name: "reconciled", state: runrec.StateImplement},
		{name: "reconcile_failed", state: runrec.StateImplement, failed: true},
		{name: "removed_queued", state: runrec.StateQueued, removed: true},
		{name: "removed_active", state: runrec.StateImplement, removed: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			d, store, p := runDaemon(t, nil)
			// Keep registered queued runs queued; admission is not under test.
			d.runs.closed = true
			project := p.Name
			if tc.removed {
				project = "removed"
			}
			rec := runrec.Record{ID: "recover", Project: project, State: tc.state}
			if tc.failed {
				d.runs.deps.Proc = failedRecoveryProc{}
				rec.Roles = []runrec.RoleRecord{{Role: engine.RoleImplementer, PGID: 987654, StartedAt: time.Now()}}
			}
			if _, err := store.Create(rec); err != nil {
				t.Fatal(err)
			}
			ready, stop, done := make(chan struct{}), make(chan struct{}), make(chan struct{})
			go func() {
				defer close(done)
				close(ready)
				for {
					select {
					case <-stop:
						return
					default:
						d.runs.mu.Lock()
						_ = d.runs.runs[rec.ID]
						d.runs.mu.Unlock()
					}
				}
			}()
			<-ready
			defer func() { close(stop); <-done }()
			if err := d.recoverRuns(context.Background()); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestFailedRecoveryAllowsIdleAndDaemonStop(t *testing.T) {
	for _, removed := range []bool{false, true} {
		t.Run(fmt.Sprint(removed), func(t *testing.T) {
			d, store, p := runDaemon(t, nil)
			d.runs.deps.Proc = failedRecoveryProc{}
			project := p.Name
			if removed {
				project = "removed"
			}
			_, err := store.Create(runrec.Record{ID: "failed", Project: project, State: runrec.StateImplement, Roles: []runrec.RoleRecord{{Role: engine.RoleImplementer, PGID: 987654, StartedAt: time.Now()}}})
			if err != nil {
				t.Fatal(err)
			}
			if err := d.recoverRuns(context.Background()); err != nil {
				t.Fatal(err)
			}
			clock := &fakeClock{}
			exited := false
			idle := &idleTimer{clock: clock, timeout: func() time.Duration { return time.Minute }, waveRunning: d.activeRuns, onIdle: func() { exited = true }}
			idle.start()
			defer idle.stop()
			clock.Advance(time.Minute)
			if !exited {
				t.Error("failed recovery blocked idle exit")
			}
			if _, err := d.stopDaemon(StopParams{}); err != nil {
				t.Errorf("failed recovery blocked daemon stop: %v", err)
			}
		})
	}
}

func TestRecoveryRemovedQueuedProjectStops(t *testing.T) {
	d, store, _ := runDaemon(t, nil)
	_, err := store.Create(runrec.Record{ID: "queued", Project: "removed", State: runrec.StateQueued})
	if err != nil {
		t.Fatal(err)
	}
	if err := d.recoverRuns(context.Background()); err != nil {
		t.Fatal(err)
	}
	run, err := store.Open("queued")
	if err != nil {
		t.Fatal(err)
	}
	if rec := run.Snapshot(); rec.State != runrec.StateStopped || rec.Reason != "project was removed" {
		t.Fatalf("removed queued run: %+v", rec)
	}
	if d.activeRuns() {
		t.Error("stopped queued run is active")
	}
}

func TestRecoveryMissingProjectNilEngineSafety(t *testing.T) {
	d, store, _ := runDaemon(t, nil)
	_, err := store.Create(runrec.Record{ID: "missing", Project: "removed", Wave: "wave-missing", State: runrec.StateImplement})
	if err != nil {
		t.Fatal(err)
	}
	if err := d.recoverRuns(context.Background()); err != nil {
		t.Fatal(err)
	}
	if r := d.runs.runs["missing"]; r == nil || r.engine != nil {
		t.Fatal("missing project run must be retained without engine")
	}
	rows := d.engineRuns("removed")
	if len(rows) != 1 || rows[0].Section(rows) != source.SectionNeeds {
		t.Errorf("missing project not in Needs you: %+v", rows)
	}
	for _, method := range []string{MethodRunStop, MethodRunRetry, MethodRunApprove, MethodRunAnswer} {
		rec, err := d.ownerRun(context.Background(), method, RunAction{Run: "missing", Text: "answer"})
		if rec.ID != "missing" || err == nil || !strings.Contains(err.Error(), `project "removed" is not registered`) {
			t.Errorf("%s: %+v, %v", method, rec, err)
		}
	}
	if _, err := d.stopWave(context.Background(), WaveAction{Wave: "wave-missing"}); err != nil {
		t.Fatal(err)
	}
	d.runs.mu.Lock()
	f, err := d.loadRunRegistryLocked()
	if err == nil {
		d.hasRoomLocked(f, "removed")
		d.startQueuedLocked(f)
	}
	d.runs.mu.Unlock()
	if err != nil {
		t.Fatal(err)
	}
	d.checkMerged(context.Background(), registry.Project{Name: "removed"}, "head")
	if err := d.cleanupRun(context.Background(), RunAction{Run: "missing"}); err == nil {
		t.Error("cleanup accepted unfinished missing-project run")
	}
	d.closeRuns()
}

type recoveryProc struct {
	failure error
	kills   int
}

func (p *recoveryProc) Alive(int) bool { return true }
func (p *recoveryProc) Kill(int) error { p.kills++; return p.failure }

func TestFailedRecoveryStopReconcilesBeforeFinalizing(t *testing.T) {
	d, store, p := runDaemon(t, nil)
	proc := &recoveryProc{failure: errors.New("first kill failure")}
	d.runs.deps.Proc = proc
	_, err := store.Create(runrec.Record{ID: "failed", Project: p.Name, State: runrec.StateImplement, Roles: []runrec.RoleRecord{{Role: engine.RoleImplementer, PGID: 987654, StartedAt: time.Now()}}})
	if err != nil {
		t.Fatal(err)
	}
	if err := d.recoverRuns(context.Background()); err != nil {
		t.Fatal(err)
	}
	proc.failure = errors.New("second kill failure")
	rec, err := d.ownerRun(context.Background(), MethodRunStop, RunAction{Run: "failed"})
	if err == nil || !strings.Contains(err.Error(), "second kill failure") || rec.ID != "failed" || rec.State != runrec.StateImplement {
		t.Fatalf("failed stop lost run or finalized it: %+v, %v", rec, err)
	}
	if got := wireRunError(t, d.engineRuns(p.Name)[0]); !strings.Contains(got, "second kill failure") {
		t.Errorf("stop did not record new error: %q", got)
	}
	if d.activeRuns() {
		t.Error("failed stop Reconcile did not restore idle exception")
	}
	proc.failure = nil
	rec, err = d.ownerRun(context.Background(), MethodRunStop, RunAction{Run: "failed"})
	if err != nil || rec.State != runrec.StateStopped {
		t.Fatalf("reconciled stop: %+v, %v", rec, err)
	}
	if proc.kills != 3 {
		t.Errorf("kills = %d, want 3", proc.kills)
	}
	if got := wireRunError(t, d.engineRuns(p.Name)[0]); got != "" {
		t.Errorf("successful stop retained error: %q", got)
	}
	if d.runs.runs["failed"].recoveryFailed {
		t.Error("successful reconcile retained idle exception")
	}
}

func TestRemovedProjectDisplayGroup(t *testing.T) {
	d, store, p := runDaemon(t, nil)
	for _, id := range []string{"missing-a", "missing-b"} {
		if _, err := store.Create(runrec.Record{ID: id, Project: "removed", Item: "S35", State: runrec.StateImplement}); err != nil {
			t.Fatal(err)
		}
	}
	if err := d.recoverRuns(context.Background()); err != nil {
		t.Fatal(err)
	}
	b := request(t, d, MethodStatus, `{}`)
	var status struct {
		Projects []struct {
			Name        string
			Unavailable bool
			NeedsYou    int         `json:"needs_you"`
			Runs        []EngineRun `json:"engine_runs"`
		}
	}
	if err := json.Unmarshal(b, &status); err != nil {
		t.Fatal(err)
	}
	if len(status.Projects) != 2 {
		t.Errorf("status lost missing-project group: %s", b)
	} else {
		group := status.Projects[1]
		if group.Name != "removed" || !group.Unavailable || group.NeedsYou != 2 || len(group.Runs) != 2 {
			t.Errorf("bad missing-project group: %s", b)
		}
	}
	b = request(t, d, MethodProjectsList, `{}`)
	var list struct {
		Projects    []registry.Project
		Unavailable []struct {
			Name        string
			Unavailable bool
		}
	}
	if err := json.Unmarshal(b, &list); err != nil {
		t.Fatal(err)
	}
	if len(list.Projects) != 1 || list.Projects[0].Name != p.Name || len(list.Unavailable) != 1 || list.Unavailable[0].Name != "removed" || !list.Unavailable[0].Unavailable {
		t.Errorf("discovery mixed registered and unavailable projects: %s", b)
	}
	f, err := d.loadRegistry()
	if err != nil {
		t.Fatal(err)
	}
	if len(f.Projects) != 1 {
		t.Error("pseudo-project entered registry")
	}
	if _, err := d.planRun(context.Background(), RunParams{Project: "removed", Item: "S35"}); err == nil {
		t.Error("pseudo-project accepted for launch")
	}
	b, err = json.Marshal(d.engineRuns("removed")[0])
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(b), `"unavailable":true`) {
		t.Errorf("missing unavailable flag: %s", b)
	}
}

func TestUnavailableProjectClientDiscovery(t *testing.T) {
	d, store, _ := runDaemon(t, nil)
	if _, err := store.Create(runrec.Record{ID: "missing", Project: "removed", State: runrec.StateImplement}); err != nil {
		t.Fatal(err)
	}
	e := newEnv(t)
	d.cfg.Paths = e.paths
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- d.Run(ctx) }()
	defer func() {
		cancel()
		select {
		case err := <-done:
			if err != nil {
				t.Error(err)
			}
		case <-time.After(testWait):
			t.Error("daemon did not stop")
		}
	}()
	select {
	case <-d.Ready():
	case err := <-done:
		done <- err
		t.Fatalf("daemon failed: %v", err)
	case <-time.After(testWait):
		t.Fatal("daemon not ready")
	}
	c, err := Dial(context.Background(), d.cfg.Paths.Socket)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	groups, err := c.UnavailableProjects(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(groups) != 1 || !groups[0].Unavailable || groups[0].Project.Name != "removed" || len(groups[0].EngineRuns) != 1 || !groups[0].EngineRuns[0].Unavailable {
		t.Fatalf("client lost display group: %+v", groups)
	}
	registered, err := c.Projects(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(registered) != 1 || registered[0].Name != "p" {
		t.Errorf("display group entered registered list: %+v", registered)
	}
	snapshot := c.Snapshot(context.Background(), registry.Project{Name: "removed"})
	if !snapshot.Unavailable || len(snapshot.EngineRuns) != 1 || snapshot.Items.Err != nil {
		t.Errorf("unavailable snapshot: %+v", snapshot)
	}
	status, err := c.Status(context.Background(), "removed")
	if err != nil {
		t.Fatal(err)
	}
	if len(status.Projects) != 1 || !status.Projects[0].Unavailable || status.Projects[0].NeedsYou != 1 {
		t.Errorf("filtered missing-project status: %+v", status)
	}
	src := d.cfg.Source.(*stubSource)
	src.mu.Lock()
	defer src.mu.Unlock()
	for _, call := range src.calls {
		if strings.HasSuffix(call, " removed") {
			t.Errorf("unavailable project fetched data: %s", call)
		}
	}
}

func TestRetryClearsFailedRecoveryIdleException(t *testing.T) {
	d, store, p := runDaemon(t, func(context.Context, engine.Request) (engine.Result, error) {
		return engine.Result{Exit: engine.ExitOK, Report: "bad report"}, nil
	})
	run, err := store.Create(runrec.Record{ID: "failed", Project: p.Name, Item: "S1", State: runrec.StatePaused, Pending: &runrec.Pending{Kind: runrec.PendingError, State: runrec.StateImplement, Role: engine.RoleImplementer, Round: 1}, Lineup: map[string][]runrec.LineupEntry{engine.RoleImplementer: {{Vendor: "claude", Model: "sonnet", Effort: "high"}}}})
	if err != nil {
		t.Fatal(err)
	}
	// Model a Reconcile write failure on a paused record without live roles.
	d.runs.runs["failed"] = &managedRun{engine: engine.Load(d.runDeps(p), p, run), failure: errors.New("reconcile write failed"), recoveryFailed: true}
	if d.activeRuns() {
		t.Error("unretried failed recovery is active")
	}
	if _, err := d.ownerRun(context.Background(), MethodRunRetry, RunAction{Run: "failed"}); err != nil {
		t.Fatal(err)
	}
	d.runs.mu.Lock()
	r := d.runs.runs["failed"]
	stillFailed := r.recoveryFailed
	d.runs.mu.Unlock()
	if stillFailed {
		t.Error("retry retained failed-recovery idle exception")
	}
	if err := run.Update(func(rec *runrec.Record) { rec.State = runrec.StateImplement }); err != nil {
		t.Fatal(err)
	}
	d.runs.mu.Lock()
	d.launchRun(r, func(context.Context) error { return errors.New("background broke after retry") })
	d.runs.mu.Unlock()
	waitIdle(t, d, "failed")
	if !d.activeRuns() {
		t.Error("background failure after retry did not count as active")
	}
}

func TestRemovedProjectRecoveryGuidanceAndRestart(t *testing.T) {
	d, store, p := runDaemon(t, nil)
	if _, err := store.Create(runrec.Record{ID: "missing", Project: "removed", State: runrec.StateImplement}); err != nil {
		t.Fatal(err)
	}
	if err := d.recoverRuns(context.Background()); err != nil {
		t.Fatal(err)
	}
	row := d.engineRuns("removed")[0]
	if row.Error != `project "removed" is not registered` {
		t.Errorf("wire error has run prefix: %q", row.Error)
	}
	if !strings.Contains(row.Wait, "ork projects add PATH --name removed") || !strings.Contains(row.Wait, "ork daemon restart") {
		t.Errorf("missing recovery next step: %q", row.Wait)
	}
	p.Name = "removed"
	if err := registry.Save(d.cfg.RegistryPath, &registry.File{Version: registry.Version, Projects: []registry.Project{p}}); err != nil {
		t.Fatal(err)
	}
	d.initRunManager()
	if err := d.recoverRuns(context.Background()); err != nil {
		t.Fatal(err)
	}
	if r := d.runs.runs["missing"]; r == nil || r.engine == nil {
		t.Fatal("re-add and restart did not load engine")
	}
	row = d.engineRuns("removed")[0]
	if row.Unavailable || row.Error != "" || row.State != runrec.StatePaused {
		t.Errorf("re-added recovery did not reconcile: %+v", row)
	}
}

func TestBackgroundRunnerErrorIsHandledByEngine(t *testing.T) {
	d, store, _ := runDaemon(t, func(context.Context, engine.Request) (engine.Result, error) {
		return engine.Result{}, errors.New("runner broke")
	})
	raw := request(t, d, MethodRunStart, `{"project":"p","item":"S1","lineup":{"implementer":[{"vendor":"claude","model":"sonnet","effort":"high"}]}}`)
	var rec runrec.Record
	if err := json.Unmarshal(raw, &rec); err != nil {
		t.Fatal(err)
	}
	rec = waitState(t, store, rec.ID, runrec.StateStopped)
	waitIdle(t, d, rec.ID)
	if !strings.Contains(rec.Reason, "runner broke") {
		t.Errorf("engine lost runner failure: %+v", rec)
	}
	if got := wireRunError(t, d.engineRuns("p")[0]); got != "" {
		t.Errorf("handled runner failure became background error: %q", got)
	}
}

func TestRunDismissRules(t *testing.T) {
	for _, mode := range []string{"stored", "managed", "unavailable", "busy", "stopping", "paused", "implement", "unknown"} {
		t.Run(mode, func(t *testing.T) {
			d, store, p := runDaemon(t, nil)
			state := runrec.StateStopped
			if mode == "paused" || mode == "implement" {
				state = mode
			}
			var r *runrec.Run
			if mode != "unknown" {
				var err error
				r, err = store.Create(runrec.Record{ID: "dismiss", Project: p.Name, State: state})
				if err != nil {
					t.Fatal(err)
				}
				if mode == "managed" || mode == "busy" || mode == "stopping" {
					d.runs.runs["dismiss"] = &managedRun{engine: engine.Load(d.runDeps(p), p, r), busy: mode == "busy", stopping: mode == "stopping"}
				} else if mode == "unavailable" {
					d.runs.runs["dismiss"] = &managedRun{failure: errors.New("unavailable")}
				}
			}
			result, err := d.handle(context.Background(), "run.dismiss", json.RawMessage("{\"run\":\"dismiss\"}"))
			if mode == "unknown" {
				var wire *ipc.Error
				if !errors.As(err, &wire) || wire.Code != CodeNotFound {
					t.Fatalf("unknown: %v", err)
				}
				return
			}
			if mode == "busy" || mode == "stopping" || mode == "paused" || mode == "implement" {
				if mode == "paused" || mode == "implement" {
					if !errors.Is(err, runrec.ErrNotStopped) {
						t.Fatalf("unstopped dismissal: %v", err)
					}
				} else if err == nil || !strings.Contains(err.Error(), "busy") {
					t.Fatalf("busy dismissal: %v", err)
				}
				opened, openErr := store.Open("dismiss")
				if openErr != nil || !opened.Snapshot().DismissedAt.IsZero() {
					t.Fatalf("changed record: %v", openErr)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			record := result.(runrec.Record)
			if record.DismissedAt.IsZero() {
				t.Fatal("missing dismissal")
			}
			if mode == "managed" {
				if err := r.Update(func(rec *runrec.Record) { rec.Reason = "later save" }); err != nil {
					t.Fatal(err)
				}
			}
			opened, err := store.Open("dismiss")
			if err != nil || opened.Snapshot().DismissedAt != record.DismissedAt {
				t.Fatalf("dismissal lost: %v", err)
			}
		})
	}
}

func TestBudgetPausedStatusIncludesRetryHint(t *testing.T) {
	d, store, p := runDaemon(t, nil)
	reason := "token budget 9000 reached (9100 used)"
	_, err := store.Create(runrec.Record{ID: "budget", Item: "S65", Project: p.Name, State: runrec.StatePaused, Pending: &runrec.Pending{Kind: "budget", State: runrec.StateReview, Role: engine.RoleReviewer, Round: 1, Reason: reason}})
	if err != nil {
		t.Fatal(err)
	}
	runs := d.engineRuns(p.Name)
	if len(runs) != 1 || runs[0].Pending != "budget" || runs[0].Wait != reason+"; next: ork retry budget" {
		t.Fatalf("runs: %+v", runs)
	}
	b := request(t, d, "status", `{"project":"p"}`)
	if !strings.Contains(string(b), `"needs_you":1`) || !strings.Contains(string(b), `"pending":"budget"`) {
		t.Fatalf("status: %s", b)
	}
}

func TestStructuredQuestionWire(t *testing.T) {
	d, store, _ := runDaemon(t, nil)
	ask := &runrec.OwnerQuestion{Title: "Which storage?", Options: []runrec.Option{{Label: "local", Summary: "local storage"}, {Label: "remote", Summary: "remote storage"}}, Recommend: 1, Reason: "nearby"}
	_, err := store.Create(runrec.Record{ID: "structured", Project: "p", Item: "S111", State: runrec.StatePaused, Pending: &runrec.Pending{Kind: runrec.PendingQuestion, Question: "raw question", Ask: ask}})
	if err != nil {
		t.Fatal(err)
	}
	b, err := json.Marshal(d.engineRuns("p"))
	if err != nil {
		t.Fatal(err)
	}
	var rows []EngineRun
	if err := json.Unmarshal(b, &rows); err != nil {
		t.Fatal(err)
	}
	if len(rows) != 1 || rows[0].Question == nil || rows[0].Question.Title != ask.Title || rows[0].Question.Options[1].Summary != "remote storage" || rows[0].Question.Recommend != 1 || rows[0].Question.Reason != "nearby" || !strings.Contains(rows[0].Wait, "raw question") {
		t.Fatalf("wire: %s", b)
	}
}

func TestAnsweredRunWaitClearsPendingQuestion(t *testing.T) {
	d, store, p := runDaemon(t, nil)
	_, err := store.Create(runrec.Record{ID: "answered", Project: p.Name, Item: "S127", State: runrec.StateImplement, Pending: &runrec.Pending{Kind: runrec.PendingQuestion, Question: "Old owner question", Reason: "Old question reason"}})
	if err != nil {
		t.Fatal(err)
	}
	rows := d.engineRuns(p.Name)
	if len(rows) != 1 || rows[0].Wait != "" || rows[0].Pending != "" || rows[0].Question != nil {
		t.Fatalf("answered run exposes pending question: %+v", rows)
	}
}

func TestRunPlanAcceptsAnArchitectOverride(t *testing.T) {
	for _, chain := range []string{`[{"vendor":"codex","model":"custom","effort":"high"},{"vendor":"claude","model":"backup","effort":"medium"}]`, `[]`, `null`} {
		t.Run(chain, func(t *testing.T) {
			d, _, _ := runDaemon(t, nil)
			plan := launchPlan(t, d, `{"project":"p","item":"S1","lineup":{"architect":`+chain+`}}`)
			var want []runrec.LineupEntry
			if err := json.Unmarshal([]byte(chain), &want); err != nil {
				t.Fatal(err)
			}
			if len(want) == 0 {
				if _, ok := plan.Lineup["architect"]; ok {
					t.Fatal("dropped architect remains in plan")
				}
				if _, ok := plan.Permissions["architect"]; ok {
					t.Fatal("dropped architect retains permissions")
				}
			} else if !reflect.DeepEqual(plan.Lineup["architect"], want) || !plan.Permissions["architect"].ReadOnly {
				t.Fatalf("architect override: %+v", plan)
			}
		})
	}
}

func TestRunPlanDropsARecommendedArchitect(t *testing.T) {
	roles := `{"roles":[{"role":"implementer","row":{"agent":"Claude Code","model":"sonnet","reasoning":"high"}},{"role":"reviewer","row":{"agent":"Claude Code","model":"opus","reasoning":"medium"}},{"role":"architect","row":{"agent":"Codex","model":"sol","reasoning":"high"}}]}`
	d, _, _ := runDaemon(t, nil, clitest.Route{Tool: "slicer", Args: []string{"relay-roles"}, Prefix: true, Stdout: roles})
	plan := launchPlan(t, d, `{"project":"p","item":"S1","lineup":{"architect":[]}}`)
	if _, ok := plan.Lineup["architect"]; ok {
		t.Fatal("architect not dropped")
	}
	if _, ok := plan.Permissions["architect"]; ok {
		t.Fatal("architect permission not dropped")
	}
}

func TestRunPlanValidatesArchitectEntries(t *testing.T) {
	for _, entry := range []string{`{"vendor":"unknown","model":"m","effort":"high"}`, `{"vendor":"codex","effort":"high"}`, `{"vendor":"codex","model":"m"}`} {
		d, _, _ := runDaemon(t, nil)
		_, err := d.handle(context.Background(), MethodRunPlan, json.RawMessage(`{"project":"p","item":"S1","lineup":{"architect":[`+entry+`]}}`))
		if err == nil || !strings.Contains(err.Error(), "architect") || strings.Contains(err.Error(), "cannot override") {
			t.Fatalf("validation: %v", err)
		}
	}
}

func TestPlanAndEngineAgreeOnPaths(t *testing.T) {
	for _, tc := range []struct{ name, worktree, branch, wantWorktree, wantBranch string }{
		{"defaults", "", "", ".worktrees/S78", "S78"},
		{"id", ".worktrees/{id}", "{id}", ".worktrees/S78", "S78"},
		{"lower", ".worktrees/{id_lower}", "{id_lower}", ".worktrees/s78", "s78"},
		{"mixed", "Fixed/{id}/{id_lower}/{id_lower}", "feat/{id}/{id_lower}", "Fixed/S78/s78/s78", "feat/S78/s78"},
		{"absolute", "/absolute/{id_lower}/../{id}", "{id_lower}", "/absolute/S78", "s78"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			d, _, p := runDaemon(t, nil)
			p.WorktreePattern, p.BranchPattern = tc.worktree, tc.branch
			if err := registry.Save(d.registryPath(), &registry.File{Version: registry.Version, Projects: []registry.Project{p}}); err != nil {
				t.Fatal(err)
			}
			plan, err := d.planRun(context.Background(), RunParams{Project: p.Name, Item: "S78"})
			if err != nil {
				t.Fatal(err)
			}
			e, err := engine.New(context.Background(), *d.cfg.Engine, engine.Config{Project: p, Item: "S78", Lineup: plan.Lineup, Queued: true})
			if err != nil {
				t.Fatal(err)
			}
			want := tc.wantWorktree
			if !filepath.IsAbs(want) {
				want = filepath.Join(p.Path, want)
			}
			rec := e.Snapshot()
			if plan.Worktree != want || rec.Worktree != want || plan.Branch != tc.wantBranch || rec.Branch != tc.wantBranch {
				t.Errorf("plan %q %q; engine %q %q; want %q %q", plan.Worktree, plan.Branch, rec.Worktree, rec.Branch, want, tc.wantBranch)
			}
			runs, err := d.cfg.Engine.Store.List()
			if err != nil || len(runs) != 1 || rec.State != runrec.StateQueued {
				t.Fatalf("queued engine record: %v %v, state %s", runs, err, rec.State)
			}
		})
	}
}

func TestRunPlanEchoesStopAfter(t *testing.T) {
	d, _, _ := runDaemon(t, nil)
	for _, stop := range []string{"", "land", "commit"} {
		plan, err := d.planRun(context.Background(), RunParams{Project: "p", Item: "S1", StopAfter: stop})
		if err != nil {
			t.Fatal(err)
		}
		want := stop
		if want == "" {
			want = "land"
		}
		if plan.StopAfter != want {
			t.Fatalf("stop %q: got %q", stop, plan.StopAfter)
		}
	}
}
func TestRunPlanRefusesAnUnknownStopAfter(t *testing.T) {
	d, _, _ := runDaemon(t, nil)
	_, err := d.handle(context.Background(), MethodRunPlan, json.RawMessage(`{"project":"p","item":"S1","stop_after":"merge"}`))
	var rpc *ipc.Error
	if !errors.As(err, &rpc) || rpc.Code != "bad_params" {
		t.Fatalf("error: %v", err)
	}
}
func TestRunStartRefusesAChangedStopAfter(t *testing.T) {
	for _, stop := range []string{"land", "commit"} {
		t.Run(stop, func(t *testing.T) {
			d, store, _ := runDaemon(t, func(ctx context.Context, _ engine.Request) (engine.Result, error) {
				<-ctx.Done()
				return engine.Result{}, ctx.Err()
			})
			p := RunParams{Project: "p", Item: "S1", StopAfter: stop}
			plan, err := d.planRun(context.Background(), p)
			if err != nil {
				t.Fatal(err)
			}
			p.Expected = plan
			if stop == "land" {
				p.StopAfter = "commit"
			} else {
				p.StopAfter = "land"
			}
			if _, err := d.startRun(context.Background(), p); err == nil || err.Error() != "plan changed; run the command again to confirm it" {
				t.Fatalf("error: %v", err)
			}
			if runs, err := store.List(); err != nil || len(runs) != 0 {
				t.Fatalf("runs %v, %v", runs, err)
			}
			p.StopAfter = stop
			rec, err := d.startRun(context.Background(), p)
			if err != nil {
				t.Fatal(err)
			}
			disk, err := store.Open(rec.ID)
			if err != nil {
				t.Fatal(err)
			}
			if rec.StopAfter != stop || disk.Snapshot().StopAfter != stop {
				t.Fatalf("stop point lost: %+v", rec)
			}
			rows := d.engineRuns("p")
			if len(rows) != 1 || rows[0].StopAfter != stop {
				t.Fatalf("wire stop point: %+v", rows)
			}
		})
	}
}

// The hung-role watchdog (S182): the daemon's runs use the fixed 30-minute
// limit, and an engine value set in the config is kept, including the
// negative value that turns the watchdog off.
func TestDaemonRunsUseTheThirtyMinuteWatchdog(t *testing.T) {
	d, _, p := runDaemon(t, nil)
	if got := d.runDeps(p).HungAfter; got != 30*time.Minute {
		t.Errorf("default HungAfter %s, want 30m", got)
	}
	for _, set := range []time.Duration{7 * time.Second, -1} {
		d.runs.deps.HungAfter = set
		if got := d.runDeps(p).HungAfter; got != set {
			t.Errorf("HungAfter %s from the config became %s", set, got)
		}
	}
}

// The shared sleep detector counts sleep only once it has started, so the
// daemon must start it when it recovers its runs (S259). Without the start, the
// watchdog's own 30s look would be the only sample of the clock.
func TestRecoverRunsStartsTheWake(t *testing.T) {
	d, _, p := runDaemon(t, nil)
	wake := d.runDeps(p).Wake
	if wake == nil {
		t.Fatal("the daemon built no Wake")
	}
	if wake.Started() {
		t.Fatal("the Wake started before recoverRuns")
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	if err := d.recoverRuns(ctx); err != nil {
		t.Fatal(err)
	}
	if !wake.Started() {
		t.Error("recoverRuns did not start the Wake")
	}
}

// A running role shows in the status rows as working: what runs, since when
// and the last output (S235). A run at rest has no working key, and every
// run of the daemon shares one sleep detector.
func TestStatusCarriesWorkingForARunningRun(t *testing.T) {
	started := make(chan struct{}, 1)
	d, store, p := runDaemon(t, func(ctx context.Context, req engine.Request) (engine.Result, error) {
		req.OnEvent()
		started <- struct{}{}
		<-ctx.Done()
		return engine.Result{}, ctx.Err()
	})
	if d.runDeps(p).Wake == nil || d.runDeps(p).Wake != d.runDeps(registry.Project{Name: "other"}).Wake {
		t.Error("the runs do not share one Wake")
	}
	before := time.Now()
	request(t, d, MethodRunStart, `{"project":"p","item":"S1","lineup":{"implementer":[{"vendor":"claude","model":"sonnet","effort":"high"}]}}`)
	select {
	case <-started:
	case <-time.After(testWait):
		t.Fatal("the role never ran")
	}
	b, err := json.Marshal(d.engineRuns("p")[0])
	if err != nil {
		t.Fatal(err)
	}
	var row struct {
		Working []struct {
			What       string    `json:"what"`
			Since      time.Time `json:"since"`
			LastOutput time.Time `json:"last_output"`
		} `json:"working"`
	}
	if err := json.Unmarshal(b, &row); err != nil {
		t.Fatal(err)
	}
	if len(row.Working) != 1 || row.Working[0].What != "implementer round 1" {
		t.Fatalf("working: %s", b)
	}
	w := row.Working[0]
	if w.Since.Before(before.Add(-time.Second)) || w.LastOutput.IsZero() || w.LastOutput.Before(w.Since) {
		t.Errorf("since %s, last output %s", w.Since, w.LastOutput)
	}

	// A run at rest has no working key.
	rest, err := store.Create(runrec.Record{ID: "rest", Project: "p", Item: "S2", State: runrec.StateStopped})
	if err != nil {
		t.Fatal(err)
	}
	d.runs.mu.Lock()
	d.runs.runs["rest"] = &managedRun{engine: engine.Load(d.runDeps(p), p, rest)}
	d.runs.mu.Unlock()
	for _, r := range d.engineRuns("p") {
		if r.ID != "rest" {
			continue
		}
		b, err := json.Marshal(r)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(b), `"working"`) {
			t.Errorf("a run at rest has a working key: %s", b)
		}
		return
	}
	t.Error("the run at rest is not listed")
}

func TestShapeRetryStatusFromRecord(t *testing.T) {
	d, store, p := runDaemon(t, nil)
	retry := &runrec.Pending{Kind: runrec.PendingShape, State: runrec.StateImplement, Role: engine.RoleImplementer, Round: 1, Reason: "missing Tests", AutomaticShapeRetry: true}
	record, err := store.Create(runrec.Record{ID: "shape", Item: "S275", Project: p.Name, State: runrec.StateImplement, Pending: retry, Roles: []runrec.RoleRecord{{Role: engine.RoleImplementer, Round: 1, EndedAt: time.Now(), ShapeRetry: retry}}})
	if err != nil {
		t.Fatal(err)
	}
	b, err := json.Marshal(d.engineRuns(p.Name))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Count(string(b), `"shape_retry":true`) != 2 {
		t.Fatalf("retry missing from run and role status: %s", b)
	}
	if err := record.Update(func(rec *runrec.Record) { rec.Pending = nil }); err != nil {
		t.Fatal(err)
	}
	b, err = json.Marshal(d.engineRuns(p.Name))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Count(string(b), `"shape_retry":true`) != 2 {
		t.Fatalf("role-only retry missing from status: %s", b)
	}
}

// A role that does not hold the single pending slot keeps its counted shape
// pause on its role record (S298); that row was not an automatic retry and is
// not labelled one.
func TestCountedShapeContextOnARoleIsNotShownAsAShapeRetry(t *testing.T) {
	d, store, p := runDaemon(t, nil)
	counted := &runrec.Pending{Kind: runrec.PendingShape, State: runrec.StateReview, Role: engine.RoleReviewer, Round: 1, Reason: "x", ShapePauses: 1}
	if _, err := store.Create(runrec.Record{ID: "counted", Item: "S298", Project: p.Name, State: runrec.StatePaused, Pending: counted, Roles: []runrec.RoleRecord{{Role: engine.RoleReviewer, Round: 1, EndedAt: time.Now(), ShapeRetry: counted}}}); err != nil {
		t.Fatal(err)
	}
	b, err := json.Marshal(d.engineRuns(p.Name))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(b), `"shape_retry":true`) {
		t.Fatalf("a counted shape context is shown as a shape retry: %s", b)
	}
}

// editProject changes the registry's first project.
func editProject(t *testing.T, d *Daemon, change func(*registry.Project)) {
	t.Helper()
	f, err := d.loadRegistry()
	if err != nil {
		t.Fatal(err)
	}
	change(&f.Projects[0])
	if err := registry.Save(d.cfg.RegistryPath, f); err != nil {
		t.Fatal(err)
	}
}

func TestPlanWarnsOnANonCommandCheckEntry(t *testing.T) {
	stubCommandsOnPATH(t, "slicer")
	for _, tc := range []struct {
		name, body string
		want       []string
	}{
		// S1642: a span inside prose never runs, so a path in prose is no warning.
		{"prose path", "- UI pass: `internal/cli` output changes.", nil},
		{"prose command", "- UI pass: run `go vet ./...` once.", []string{`Check line "UI pass:": span "go vet ./..." does not run, since it does not start the row; start the row with the command`}},
		{"Files path", "- `scripts/new-check.sh --x`", nil},
		// S1008: a backticked span after "prints" is expected output, not a command.
		{"quoted output", "- `slicer ai relay` prints `Contract: relay v13`.", nil},
		{"go", "- `go test ./...`", nil},
		{"gofmt", "- `gofmt -l .` prints nothing.", nil},
		{"local executable", "- `./check-local`", nil},
		{"bare local executable", "- `check-local`", []string{`Check entry "check-local": first word "check-local" is not a runnable command`}},
		{"env prefix", "- `GOFLAGS=-count=1 go test ./...`", nil},
		{"env prefix local executable", "- `A=1 B=2 ./check-local`", nil},
		{"env prefix bare local executable", "- `A=1 check-local`", []string{`Check entry "A=1 check-local": first word "check-local" is not a runnable command`}},
		{"env only", "- `A=1`", []string{`Check entry "A=1": first word "A=1" is not a runnable command`}},
		{"quoted local executable", "- `\"./check local\" --check`", nil},
		{"non executable", "- `./check-text`", []string{`Check entry "./check-text": first word "./check-text" is not a runnable command`}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			raw, err := json.Marshal(map[string]any{"slice": map[string]any{"sections": []map[string]string{{"heading": "Check", "body": tc.body}, {"heading": "Files", "body": "- `scripts/new-check.sh`"}}}})
			if err != nil {
				t.Fatal(err)
			}
			d, store, p := runDaemon(t, func(ctx context.Context, _ engine.Request) (engine.Result, error) {
				<-ctx.Done()
				return engine.Result{}, ctx.Err()
			}, clitest.Route{Tool: "slicer", Args: []string{"show"}, Prefix: true, Stdout: string(raw)})
			if err := os.MkdirAll(filepath.Join(p.Path, "internal", "cli"), 0o755); err != nil {
				t.Fatal(err)
			}
			for _, file := range []struct {
				name string
				mode os.FileMode
			}{{"go.mod", 0o644}, {"check-local", 0o755}, {"check local", 0o755}, {"check-text", 0o644}} {
				if err := os.WriteFile(filepath.Join(p.Path, file.name), nil, file.mode); err != nil {
					t.Fatal(err)
				}
			}
			plan := launchPlan(t, d, `{"project":"p","item":"S1"}`)
			if !reflect.DeepEqual(plan.Warnings, tc.want) {
				t.Errorf("warnings %q, want %q", plan.Warnings, tc.want)
			}
			shown, err := json.Marshal(plan)
			if err != nil {
				t.Fatal(err)
			}
			var rec runrec.Record
			if len(tc.want) > 0 {
				_, err := d.handle(context.Background(), MethodRunStart, json.RawMessage(`{"project":"p","item":"S1","expected":`+string(shown)+`}`))
				if re := ipc.ErrorOf(err); err == nil || re.Code != CodeRefused {
					t.Errorf("warned plan must refuse: %v", err)
				}
				if runs, err := store.List(); err != nil || len(runs) != 0 {
					t.Errorf("refusal created runs: %+v, %v", runs, err)
				}
				return
			}
			if err := json.Unmarshal(request(t, d, MethodRunStart, `{"project":"p","item":"S1","expected":`+string(shown)+`}`), &rec); err != nil || rec.ID == "" {
				t.Fatalf("start with a warned plan: %+v, %v", rec, err)
			}
		})
	}
}

// S1642: the run-start validation reads a Check row's path arguments in the
// folder the row runs in, the project folder inside the worktree. The project
// is the "sub" folder of its repository here.
func TestRunStartValidatesCheckPathsInTheProjectFolder(t *testing.T) {
	for _, tc := range []struct {
		name, body string
		want       []string
	}{
		{"a project path", "- `cat src/Prism.slnx`", nil},
		{"a repository root path", "- `cat docs/root-only.txt`", []string{`Check entry "cat docs/root-only.txt": path argument "docs/root-only.txt" does not exist in the worktree`}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			raw, err := json.Marshal(map[string]any{"slice": map[string]any{"sections": []map[string]string{{"heading": "Check", "body": tc.body}, {"heading": "Files", "body": ""}}}})
			if err != nil {
				t.Fatal(err)
			}
			root := t.TempDir()
			projectPath := filepath.Join(root, "p")
			d, _, p := runDaemonIn(t, root, func(ctx context.Context, _ engine.Request) (engine.Result, error) {
				<-ctx.Done()
				return engine.Result{}, ctx.Err()
			},
				clitest.Route{Tool: "slicer", Args: []string{"show"}, Prefix: true, Stdout: string(raw)},
				clitest.Route{Tool: "git", Args: []string{"-C", projectPath, "rev-parse", "--show-prefix"}, Stdout: "sub/\n"})
			worktree, _ := filledTree(p, "S1")
			for path, text := range map[string]string{
				filepath.Join(projectPath, "go.mod"):                "",
				filepath.Join(worktree, "sub", "src", "Prism.slnx"): "project file\n",
				filepath.Join(worktree, "docs", "root-only.txt"):    "repository root file\n",
			} {
				if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			plan := launchPlan(t, d, `{"project":"p","item":"S1"}`)
			if !reflect.DeepEqual(plan.Warnings, tc.want) {
				t.Fatalf("warnings %q, want %q", plan.Warnings, tc.want)
			}
			if len(tc.want) > 0 {
				return
			}
			shown, err := json.Marshal(plan)
			if err != nil {
				t.Fatal(err)
			}
			var rec runrec.Record
			if err := json.Unmarshal(request(t, d, MethodRunStart, `{"project":"p","item":"S1","expected":`+string(shown)+`}`), &rec); err != nil || rec.ID == "" {
				t.Fatalf("start: %+v, %v", rec, err)
			}
		})
	}
}

func TestRunStartRefusesAnImplementStepThatKeepsADecidedKeyProposed(t *testing.T) {
	const line = "Mark both *proposed* until adj records the decision (`draft.taken-key`)"
	want := "Implement step says to mark a change proposed until draft.taken-key is decided, but adj check reports it decided (adj 748): " + line
	rig := proposedUntilRig(t, true)
	goProjectOf(t, rig)
	writeImplementSlice(t, rig, "S1", line, "")
	plan := launchPlan(t, rig.d, `{"project":"p","item":"S1"}`)
	if !reflect.DeepEqual(plan.Warnings, []string{want}) {
		t.Fatalf("warnings %q, want %q", plan.Warnings, []string{want})
	}
	_, err := rig.d.handle(context.Background(), MethodRunStart, json.RawMessage(`{"project":"p","item":"S1"}`))
	re := ipc.ErrorOf(err)
	if err == nil || re.Code != CodeRefused {
		t.Fatalf("start: %v", err)
	}
	for _, text := range []string{"S1", "draft.taken-key", "748", "edit the Implement step", "start again"} {
		if !strings.Contains(re.Message, text) {
			t.Errorf("refusal %q lacks %q", re.Message, text)
		}
	}
	if runs, err := rig.store.List(); err != nil || len(runs) != 0 {
		t.Fatalf("refusal created runs: %+v %v", runs, err)
	}
	writeImplementSlice(t, rig, "S2", "", "- `q quit`")
	_, err = rig.d.handle(context.Background(), MethodRunStart, json.RawMessage(`{"project":"p","item":"S2"}`))
	re = ipc.ErrorOf(err)
	if err == nil || re.Code != CodeRefused || !strings.Contains(re.Message, "edit the Check section") || strings.Contains(re.Message, "edit the Implement step") {
		t.Fatalf("check-only refusal: %v", err)
	}
	writeImplementSlice(t, rig, "S1", "1. Do the work.", "")
	var rec runrec.Record
	if err := json.Unmarshal(request(t, rig.d, MethodRunStart, `{"project":"p","item":"S1"}`), &rec); err != nil || rec.ID == "" {
		t.Fatalf("rewritten step start: %+v %v", rec, err)
	}
}

// TestRunStartRefusesAnUnspecifiedSlice: an item whose slicer show JSON lists
// required sections under unspecified is refused before any run record exists,
// and the plan lists it as a warning (S992).
func TestRunStartRefusesAnUnspecifiedSlice(t *testing.T) {
	const want = "S1: slicer lists Implement, Check as unspecified (the spec is not written)"
	rig := proposedUntilRig(t, false)
	goProjectOf(t, rig)
	writeSliceJSON(t, rig, `{"id":"S1","unspecified":["Implement","Check"],"slice":{"id":"S1","sections":[{"heading":"Why","body":"why"}]}}`)
	plan := launchPlan(t, rig.d, `{"project":"p","item":"S1"}`)
	if !reflect.DeepEqual(plan.Warnings, []string{want}) {
		t.Fatalf("warnings %q, want %q", plan.Warnings, []string{want})
	}
	_, err := rig.d.handle(context.Background(), MethodRunStart, json.RawMessage(`{"project":"p","item":"S1"}`))
	re := ipc.ErrorOf(err)
	if err == nil || re.Code != CodeRefused {
		t.Fatalf("start: %v", err)
	}
	if msg := want + "; write them with ork spec draft p S1 --apply or slicer edit S1 --section NAME, then start again"; re.Message != msg {
		t.Fatalf("refusal %q, want %q", re.Message, msg)
	}
	if runs, err := rig.store.List(); err != nil || len(runs) != 0 {
		t.Fatalf("refusal created runs: %+v %v", runs, err)
	}
	writeSliceJSON(t, rig, `{"id":"S1","unspecified":[],"slice":{"id":"S1","sections":[{"heading":"Implement","body":"1. Do the work."}]}}`)
	var rec runrec.Record
	if err := json.Unmarshal(request(t, rig.d, MethodRunStart, `{"project":"p","item":"S1"}`), &rec); err != nil || rec.ID == "" {
		t.Fatalf("written spec start: %+v %v", rec, err)
	}
}

// TestRunStartNamesAFailingTestsPlaceholder distinguishes written placeholders
// from empty sections in both plan warnings and start refusals (S1059).
func TestRunStartNamesAFailingTestsPlaceholder(t *testing.T) {
	const placeholder = "slicer lists Failing tests as unspecified: it has text but no test name in backticks, which slicer reads as a placeholder; name at least one test in backticks (for a docs-only slice, an existing test that must still pass)"
	for _, tc := range []struct {
		name, unspecified, sections, want string
	}{
		{"placeholder", `["Failing tests"]`, `{"heading":"Implement","body":"1. Do the work."}`, "S1: " + placeholder},
		{"mixed", `["Failing tests","Check"]`, `{"heading":"Implement","body":"1. Do the work."}`, "S1: slicer lists Check as unspecified (the spec is not written); " + placeholder},
		{"blank", `["Failing tests","Check"]`, `{"heading":"Check","body":" \n\t"}`, "S1: slicer lists Check as unspecified (the spec is not written); " + placeholder},
		{"other-placeholder", `["Check","Failing tests"]`, `{"heading":"Check","body":"written"}`, "S1: slicer lists Check as unspecified: it has text, which slicer reads as a placeholder; " + placeholder},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rig := proposedUntilRig(t, false)
			goProjectOf(t, rig)
			writeSliceJSON(t, rig, `{"id":"S1","unspecified":`+tc.unspecified+`,"slice":{"id":"S1","sections":[{"heading":"Failing tests","body":"None. This is a whitespace-only docs change."},`+tc.sections+`]}}`)
			plan := launchPlan(t, rig.d, `{"project":"p","item":"S1"}`)
			if !reflect.DeepEqual(plan.Warnings, []string{tc.want}) {
				t.Errorf("warnings %q, want %q", plan.Warnings, []string{tc.want})
			}
			_, err := rig.d.handle(context.Background(), MethodRunStart, json.RawMessage(`{"project":"p","item":"S1"}`))
			re := ipc.ErrorOf(err)
			if err == nil || re.Code != CodeRefused {
				t.Errorf("start: %v", err)
			}
			if msg := tc.want + "; write them with ork spec draft p S1 --apply or slicer edit S1 --section NAME, then start again"; re != nil && re.Message != msg {
				t.Errorf("refusal %q, want %q", re.Message, msg)
			}
			if runs, err := rig.store.List(); err != nil || len(runs) != 0 {
				t.Errorf("refusal created runs: %+v %v", runs, err)
			}
		})
	}
}

func TestRunStartRefusesWhenCheckAndProposedFindingsAreBothPresent(t *testing.T) {
	const line = "Mark both *proposed* until adj records the decision (`draft.taken-key`)"
	rig := proposedUntilRig(t, true)
	goProjectOf(t, rig)
	writeImplementSlice(t, rig, "S1", line, "- `q quit`")
	_, err := rig.d.handle(context.Background(), MethodRunStart, json.RawMessage(`{"project":"p","item":"S1"}`))
	re := ipc.ErrorOf(err)
	checkSentence := `S1: Check entry "q quit": first word "q" is not a runnable command; edit the Check section, then start again`
	proposedSentence := "S1: Implement step says to mark a change proposed until draft.taken-key is decided, but adj check reports it decided (adj 748): " + line + "; edit the Implement step, then start again"
	if err == nil || re.Code != CodeRefused || re.Message != checkSentence+" "+proposedSentence {
		t.Fatalf("refusal %q", re.Message)
	}
	if runs, err := rig.store.List(); err != nil || len(runs) != 0 {
		t.Fatalf("refusal created runs: %+v %v", runs, err)
	}
}

// rewrapPhraseCheckRow is a Check row whose grep phrase holds a space, under an
// Implement step that says to rewrap (S1312).
const rewrapPhraseCheckRow = "- `grep -n 'a cited name adj does not find' go.mod`"

// stubGrepOnPATH puts a grep that exits 0 first on PATH, so a Check row that
// starts with grep is runnable without the real tool.
func stubGrepOnPATH(t *testing.T) {
	t.Helper()
	binDir := t.TempDir()
	if err := os.WriteFile(filepath.Join(binDir, "grep"), []byte("#!/bin/sh\nexit 0\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", binDir+string(os.PathListSeparator)+os.Getenv("PATH"))
}

// TestRunStartAdmitsARewrapPhraseWarning: the rewrap phrase warning is a plan
// warning and does not refuse a start (S1312, owner answer adj 1370).
func TestRunStartAdmitsARewrapPhraseWarning(t *testing.T) {
	stubGrepOnPATH(t)
	const want = `Check entry "grep -n 'a cited name adj does not find' go.mod": Implement says to rewrap, and a single-line phrase can split across lines; match one word, or use rg -U with \s+ between the words.`
	rig := proposedUntilRig(t, false)
	goProjectOf(t, rig)
	writeImplementSlice(t, rig, "S1", "Rewrap the paragraph's last lines.", rewrapPhraseCheckRow)
	plan := launchPlan(t, rig.d, `{"project":"p","item":"S1"}`)
	if !reflect.DeepEqual(plan.Warnings, []string{want}) {
		t.Fatalf("warnings %q, want %q", plan.Warnings, []string{want})
	}
	var rec runrec.Record
	if err := json.Unmarshal(request(t, rig.d, MethodRunStart, `{"project":"p","item":"S1"}`), &rec); err != nil || rec.ID == "" {
		t.Fatalf("start: %+v %v", rec, err)
	}
}

// TestRunStartAdmitsAWrappedCountWarning: the wrapped count warning is a plan
// warning and does not refuse a start (S1424). The plan names the project
// folder's files, so the warning holds before the worktree exists.
func TestRunStartAdmitsAWrappedCountWarning(t *testing.T) {
	stubCommandsOnPATH(t, "rg")
	const command = "rg -c 'no _, capitals or spaces' docs"
	const want = `Check entry "rg -c 'no _, capitals or spaces' docs": the phrase is wrapped across lines in 1 .md file(s), first docs/design.md:2, so this count misses it there; match one word, or use rg -U with \s+ between the words.`
	rig := proposedUntilRig(t, false)
	proj := goProjectOf(t, rig)
	if err := os.MkdirAll(filepath.Join(proj.Path, "docs"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(proj.Path, "docs", "design.md"), []byte("Intro.\nno _, capitals\nor spaces.\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	writeImplementSlice(t, rig, "S1", "", "- `"+command+"`")
	plan := launchPlan(t, rig.d, `{"project":"p","item":"S1"}`)
	if !reflect.DeepEqual(plan.Warnings, []string{want}) {
		t.Fatalf("warnings %q, want %q", plan.Warnings, []string{want})
	}
	var rec runrec.Record
	if err := json.Unmarshal(request(t, rig.d, MethodRunStart, `{"project":"p","item":"S1"}`), &rec); err != nil || rec.ID == "" {
		t.Fatalf("start: %+v %v", rec, err)
	}
}

func TestRunStartSkipsProposedUntilWhenTheProjectHasNoAdj(t *testing.T) {
	const line = "Mark both *proposed* until adj records the decision (`draft.taken-key`)"
	rig := proposedUntilRig(t, false)
	goProjectOf(t, rig)
	writeImplementSlice(t, rig, "S1", line, "")
	plan := launchPlan(t, rig.d, `{"project":"p","item":"S1"}`)
	if len(plan.Warnings) != 0 {
		t.Fatalf("warnings %q, want none", plan.Warnings)
	}
	var rec runrec.Record
	if err := json.Unmarshal(request(t, rig.d, MethodRunStart, `{"project":"p","item":"S1"}`), &rec); err != nil || rec.ID == "" {
		t.Fatalf("start: %+v %v", rec, err)
	}
	if n := len(rig.fake.CallsTo("adj")); n != 0 {
		t.Fatalf("%d adj calls with adj off", n)
	}
}

func TestRunPlanCarriesSetupWarnings(t *testing.T) {
	d, _, p := runDaemon(t, nil)
	if err := os.MkdirAll(p.Path, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(p.Path, "pyproject.toml"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	editProject(t, d, func(p *registry.Project) { p.CheckCommand = "" })
	plan := launchPlan(t, d, `{"project":"p","item":"S1"}`)
	want := []string{
		"no check command: ork refuses to start a run (fix: slicer config check_command CMD, ork projects set p --check CMD, or start with --allow-no-check)",
		"the implementer has the built-in Go allowlist, but p has no go.mod (fix: ork projects set p --preset python)",
	}
	if !reflect.DeepEqual(plan.Warnings, want) {
		t.Fatalf("warnings %q, want %q", plan.Warnings, want)
	}

	// A Go project with a check command has none, and the JSON has no key.
	if err := os.WriteFile(filepath.Join(p.Path, "go.mod"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	editProject(t, d, func(p *registry.Project) { p.CheckCommand = "go test ./..." })
	b := request(t, d, MethodRunPlan, `{"project":"p","item":"S1"}`)
	if strings.Contains(string(b), `"warnings"`) {
		t.Fatalf("a plan with no warnings has the key: %s", b)
	}
}

// driverPlanDaemon is a daemon whose project p is a real git repository with a
// go.mod and the default check command, using the real git for the driver
// lookup and no git config of the machine (S348).
func driverPlanDaemon(t *testing.T) (*Daemon, string) {
	t.Helper()
	t.Setenv("GIT_CONFIG_GLOBAL", filepath.Join(t.TempDir(), "gitconfig"))
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	d, _, p := runDaemon(t, nil)
	setGitBin(d, "git")
	writeGoProject(t, p.Path)
	trackingGit(t, p.Path, "init", "-q")
	return d, p.Path
}

// driverLines are the plan's warnings that name merge drivers.
func driverLines(warnings []string) []string {
	var out []string
	for _, w := range warnings {
		if strings.HasPrefix(w, "merge drivers") {
			out = append(out, w)
		}
	}
	return out
}

// S348 (adj 480): a plan warns, before any slice starts, when the slicer merge
// drivers are not configured; the warning is ork doctor's text.
func TestRunPlanWarnsOnMissingMergeDrivers(t *testing.T) {
	d, dir := driverPlanDaemon(t)
	if err := os.MkdirAll(filepath.Join(dir, ".slicer"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, ".slicer", ".gitattributes"), []byte("render/* merge=slicer-render\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	plan := launchPlan(t, d, `{"project":"p","item":"S1"}`)
	want := []string{engine.MissingDriversWarning([]string{"slicer-render"})}
	if got := driverLines(plan.Warnings); !reflect.DeepEqual(got, want) {
		t.Fatalf("driver warnings %q, want %q (all: %q)", got, want, plan.Warnings)
	}
	if !strings.Contains(want[0], "slicer-render") || len(plan.Warnings) != 1 {
		t.Fatalf("warnings %q, want only the drivers line naming slicer-render", plan.Warnings)
	}
	trackingGit(t, dir, "config", "merge.slicer-render.driver", "true")
	if plan := launchPlan(t, d, `{"project":"p","item":"S1"}`); len(plan.Warnings) != 0 {
		t.Errorf("warnings %q, want none once the driver is configured", plan.Warnings)
	}
}

func TestRunPlanWithoutSlicerAttributesHasNoDriverWarning(t *testing.T) {
	d, _ := driverPlanDaemon(t)
	if plan := launchPlan(t, d, `{"project":"p","item":"S1"}`); len(plan.Warnings) != 0 {
		t.Errorf("warnings %q, want none without .slicer/.gitattributes", plan.Warnings)
	}
}

func TestRunPlanDriverReadErrorIsAWarning(t *testing.T) {
	d, dir := driverPlanDaemon(t)
	if err := os.MkdirAll(filepath.Join(dir, ".slicer", ".gitattributes"), 0o755); err != nil {
		t.Fatal(err)
	}
	plan := launchPlan(t, d, `{"project":"p","item":"S1"}`)
	got := driverLines(plan.Warnings)
	if len(got) != 1 || !strings.HasPrefix(got[0], "merge drivers: ") || strings.HasPrefix(got[0], "merge drivers missing") {
		t.Fatalf("driver warnings %q, want one `merge drivers: ERR`", got)
	}
	if len(plan.Warnings) != 1 {
		t.Errorf("warnings %q, want only the read error", plan.Warnings)
	}
}

// S295 (*proposed*): the plan says when the check command cannot run in the
// project's folder, so the launch shows it before the start.
func TestRunPlanWarnsWhenTheCheckCannotRun(t *testing.T) {
	d, _, p := runDaemon(t, nil)
	writeGoProject(t, p.Path)
	editProject(t, d, func(p *registry.Project) { p.CheckCommand = "go build App.slnx" })
	plan := launchPlan(t, d, `{"project":"p","item":"S1"}`)
	if len(plan.Warnings) != 1 {
		t.Fatalf("warnings %q, want one", plan.Warnings)
	}
	for _, part := range []string{"check command cannot run in " + p.Path, "App.slnx", "(command: go build App.slnx)"} {
		if !strings.Contains(plan.Warnings[0], part) {
			t.Errorf("warning %q lacks %q", plan.Warnings[0], part)
		}
	}
	if n := strings.Count(plan.Warnings[0], p.Path); n != 1 {
		t.Errorf("warning %q names the directory %d times, want once", plan.Warnings[0], n)
	}
	// A check stored with --no-verify (no_verify_check) is not warned about.
	editProject(t, d, func(p *registry.Project) { p.NoVerifyCheck = true })
	if plan := launchPlan(t, d, `{"project":"p","item":"S1"}`); len(plan.Warnings) != 0 {
		t.Errorf("warnings %q, want none for a check stored with --no-verify", plan.Warnings)
	}
	editProject(t, d, func(p *registry.Project) { p.NoVerifyCheck = false })
	// The file is there: no warning.
	if err := os.WriteFile(filepath.Join(p.Path, "App.slnx"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if plan := launchPlan(t, d, `{"project":"p","item":"S1"}`); len(plan.Warnings) != 0 {
		t.Errorf("warnings %q, want none", plan.Warnings)
	}
}

// The setup pause for a check that cannot run says to stop first: a plain
// retry verifies the same command again (S295, review finding).
func TestPausedNextOfTheSetupPauseIsAStop(t *testing.T) {
	rec := runrec.Record{ID: "r1", State: runrec.StatePaused, Pending: &runrec.Pending{
		Kind: runrec.PendingError, State: runrec.StateImplement,
		Reason: engine.CheckCannotRunPrefix + "/w: \"App.slnx\" does not exist (command: go build App.slnx); to fix the check: ork stop r1, ork projects set p --check CMD, then ork retry r1"}}
	if got := pausedNext(rec); got != "ork stop r1" {
		t.Errorf("next %q, want ork stop r1", got)
	}
	// Another error pause keeps the retry.
	rec.Pending.Reason = "check command: sh went away"
	if got := pausedNext(rec); got != "ork retry r1" {
		t.Errorf("next %q, want ork retry r1", got)
	}
}

// S246: the fix of a check command that came from slicer is slicer's config,
// not `ork projects set --check`, which writes the registry that slicer's value
// overrides (adj 367). The round check stays a registry setting.
func TestRunPlanCannotRunWarningNamesWhereToFixIt(t *testing.T) {
	for _, tc := range []struct {
		name, slicer, round string
		want, notWant       string
	}{
		{"slicer check", "go build App.slnx", "", "(fix: slicer config check_command CMD --root ", "ork projects set"},
		{"registry check", "", "", "(fix: ork projects set p --check CMD)", "slicer config"},
		{"round check", "go version", "go build App.slnx", "(fix: ork projects set p --round-check CMD)", "slicer config"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			d, _, p := runDaemonIn(t, root, nil, slicerCheckRoute(filepath.Join(root, "p"), tc.slicer))
			writeGoProject(t, p.Path)
			editProject(t, d, func(p *registry.Project) {
				// The registry's check is the broken one unless slicer or the round check is.
				p.CheckCommand, p.RoundCheckCommand = "go build App.slnx", tc.round
				if tc.slicer != "" || tc.round != "" {
					p.CheckCommand = "go version"
				}
			})
			plan := launchPlan(t, d, `{"project":"p","item":"S1"}`)
			if len(plan.Warnings) != 1 {
				t.Fatalf("warnings %q, want one", plan.Warnings)
			}
			if w := plan.Warnings[0]; !strings.Contains(w, tc.want) || strings.Contains(w, tc.notWant) {
				t.Fatalf("warning %q, want it to contain %q and not %q", w, tc.want, tc.notWant)
			}
		})
	}
}

func TestRunStartAcceptsAPlanWithWarnings(t *testing.T) {
	d, _, _ := runDaemon(t, func(ctx context.Context, _ engine.Request) (engine.Result, error) {
		<-ctx.Done()
		return engine.Result{}, ctx.Err()
	})
	// The project directory has no go.mod, so the plan warns of the Go default.
	plan := launchPlan(t, d, `{"project":"p","item":"S1"}`)
	if len(plan.Warnings) != 1 {
		t.Fatalf("warnings: %q", plan.Warnings)
	}
	shown, _ := json.Marshal(plan)
	var rec runrec.Record
	if err := json.Unmarshal(request(t, d, MethodRunStart, `{"project":"p","item":"S1","expected":`+string(shown)+`}`), &rec); err != nil || rec.ID == "" {
		t.Fatalf("start with a warned plan: %+v, %v", rec, err)
	}
}

// S246: slicer's check_command counts where the start refuses a project with no
// check command, in a run start and in a wave start.
func TestStartsAcceptASlicerCheckCommandWhenTheRegistryHasNone(t *testing.T) {
	for _, method := range []string{MethodRunStart, MethodWaveStart} {
		t.Run(method, func(t *testing.T) {
			root := t.TempDir()
			d, store, _ := runDaemonIn(t, root, func(ctx context.Context, _ engine.Request) (engine.Result, error) {
				<-ctx.Done()
				return engine.Result{}, ctx.Err()
			}, slicerCheckRoute(filepath.Join(root, "p"), "make test"))
			editProject(t, d, func(p *registry.Project) { p.CheckCommand = "" })
			raw := `{"project":"p","item":"S1"}`
			if method == MethodWaveStart {
				raw = `{"items":[` + raw + `]}`
			}
			if _, err := d.handle(context.Background(), method, json.RawMessage(raw)); err != nil {
				t.Fatalf("%s with slicer's check_command: %v", method, err)
			}
			if runs, err := store.List(); err != nil || len(runs) != 1 {
				t.Fatalf("runs: %v %v", runs, err)
			}
		})
	}
}

// S246: a stopped run that is retried, held by the manager or not, runs slicer's
// check command, not the registry's.
func TestRunRetryOfAStoppedRunUsesSlicersCheckCommand(t *testing.T) {
	for _, managed := range []bool{true, false} {
		t.Run(fmt.Sprintf("managed=%v", managed), func(t *testing.T) {
			root := t.TempDir()
			rig := stoppedDaemonIn(t, root, retryRunner, managed, stoppedDiff, nil, slicerCheckRoute(filepath.Join(root, "p"), "make test"))
			request(t, rig.d, "run.retry", `{"run":"r1"}`)
			if checks := rig.ranChecks(); len(checks) != 1 || checks[0] != "make test" {
				t.Fatalf("checks after the retry: %v", checks)
			}
		})
	}
}

// S246: a retry reads slicer's check command with no manager lock held, so a
// slow `slicer config` does not stall status, starts or queue admission.
func TestRunRetryReadsSlicersCheckCommandWithoutTheManagerLock(t *testing.T) {
	rig, started, release := blockedCheckRead(t)
	done := make(chan error, 1)
	go func() {
		_, err := rig.d.handle(context.Background(), "run.retry", json.RawMessage(`{"run":"r1"}`))
		done <- err
	}()
	waitForFile(t, started, release)
	locked := make(chan struct{})
	go func() {
		rig.d.runs.mu.Lock()
		rig.d.runs.mu.Unlock()
		close(locked)
	}()
	select {
	case <-locked:
	case <-time.After(testWait):
		t.Error("the manager lock was held while slicer config check_command was blocked")
	}
	if err := os.WriteFile(release, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := <-done; err != nil {
		t.Fatalf("run.retry: %v", err)
	}
	if checks := rig.ranChecks(); len(checks) != 1 || checks[0] != "make test" {
		t.Fatalf("checks after the retry: %v", checks)
	}
}

// A project edited while the retry reads slicer's command is not resumed with
// the copy that was read: the retry is refused and says why.
func TestRunRetryRefusedWhenTheProjectChangesDuringTheRead(t *testing.T) {
	rig, started, release := blockedCheckRead(t)
	done := make(chan error, 1)
	go func() {
		_, err := rig.d.handle(context.Background(), "run.retry", json.RawMessage(`{"run":"r1"}`))
		done <- err
	}()
	waitForFile(t, started, release)
	editProject(t, rig.d, func(p *registry.Project) { p.CheckCommand = "go vet ./..." })
	if err := os.WriteFile(release, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	err := <-done
	if re := ipc.ErrorOf(err); err == nil || re.Code != CodeRefused || !strings.Contains(re.Message, "changed while the retry was being prepared") {
		t.Fatalf("run.retry: %v", err)
	}
	if checks := rig.ranChecks(); len(checks) != 0 {
		t.Fatalf("a refused retry ran checks: %v", checks)
	}
}

// S431 (*proposed*; adj 464): while the daemon drains for a rebuild, a run that
// reaches a role start waits and says why; after the restart the daemon that
// recovers the run starts that role.
func TestAutoRebuildHoldsNewRoles(t *testing.T) {
	var mu sync.Mutex
	var started []string
	runner := func(ctx context.Context, r engine.Request) (engine.Result, error) {
		mu.Lock()
		started = append(started, r.RunID+" "+r.Role)
		mu.Unlock()
		return retryRunner(ctx, r)
	}
	starts := func() []string {
		mu.Lock()
		defer mu.Unlock()
		return append([]string(nil), started...)
	}
	d, store, p, _ := rebuildDaemon(t, true, runner)
	pausedRun(t, d, store, p, "r1")
	d.runs.deps.Hold.Set(true) // what a drain sets
	request(t, d, "run.retry", `{"run":"r1","no_wait":true}`)
	waitFor(t, "the run waits for the rebuild", func() bool { return engineRunWait(d, "r1") == "waiting for daemon rebuild" })
	time.Sleep(50 * time.Millisecond)
	if got := starts(); len(got) != 0 {
		t.Fatalf("roles started while the daemon drains: %v", got)
	}

	// The daemon restarts: the old one ends, a new one recovers the run, and its
	// role starts (the new daemon holds nothing).
	if !d.exitForRebuild(func(context.Context) error { return nil }) {
		t.Fatal("rebuild exit refused the held run")
	}
	d.closeRuns()
	deps := d.runs.deps
	deps.Hold, deps.Wake, deps.Vendors = nil, nil, nil
	d2 := New(Config{Paths: d.cfg.Paths, RegistryPath: d.cfg.RegistryPath, Source: &stubSource{}, Engine: &deps})
	t.Cleanup(d2.cache.Close)
	t.Cleanup(d2.closeRuns)
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	if err := d2.recoverRuns(ctx); err != nil {
		t.Fatal(err)
	}
	waitState(t, store, "r1", runrec.StateAwaitingApproval)
	waitIdle(t, d2, "r1")
	if got := starts(); len(got) == 0 || got[0] != "r1 implementer" {
		t.Fatalf("roles started after the restart: %v, want r1's implementer first", got)
	}
}

// waitForFile waits for the marker the blocked read leaves; on a timeout it
// releases the read so no goroutine stays blocked.
func waitForFile(t *testing.T, marker, release string) {
	t.Helper()
	deadline := time.Now().Add(testWait)
	for {
		if _, err := os.Stat(marker); err == nil {
			return
		}
		if time.Now().After(deadline) {
			os.WriteFile(release, nil, 0o644)
			t.Fatal("the retry never read check_command")
		}
		time.Sleep(5 * time.Millisecond)
	}
}

// blockedCheckRead is a stopped-run rig whose slicer blocks the read of
// check_command until the release file exists, and leaves the started file
// once it is blocked there. Every other slicer call goes to the fake slicer.
func blockedCheckRead(t *testing.T) (rig *stoppedRig, started, release string) {
	t.Helper()
	root := t.TempDir()
	rig = stoppedDaemonIn(t, root, retryRunner, false, stoppedDiff, nil, slicerCheckRoute(filepath.Join(root, "p"), "make test"))
	dir := t.TempDir()
	started, release = filepath.Join(dir, "started"), filepath.Join(dir, "release")
	script := "#!/bin/sh\nif [ \"$1\" = config ] && [ \"$2\" = check_command ]; then\n  : > '" + started + "'\n  while [ ! -e '" + release + "' ]; do sleep 0.02; done\nfi\nexec '" + rig.d.runs.deps.Slicer.Bin + "' \"$@\"\n"
	wrapper := filepath.Join(dir, "slicer")
	if err := os.WriteFile(wrapper, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	rig.d.runs.deps.Slicer = slicercli.Client{Bin: wrapper}
	return rig, started, release
}

func TestRunStartRefusesAProjectWithoutACheckCommand(t *testing.T) {
	d, store, _ := runDaemon(t, func(ctx context.Context, _ engine.Request) (engine.Result, error) {
		<-ctx.Done()
		return engine.Result{}, ctx.Err()
	})
	editProject(t, d, func(p *registry.Project) { p.CheckCommand = "" })
	_, err := d.handle(context.Background(), MethodRunStart, json.RawMessage(`{"project":"p","item":"S1"}`))
	re := ipc.ErrorOf(err)
	want := "project p: no check command: ork refuses to start a run (fix: slicer config check_command CMD, ork projects set p --check CMD, or start with --allow-no-check)"
	if err == nil || re.Code != CodeRefused || re.Message != want {
		t.Fatalf("got %v, want %s: %s", err, CodeRefused, want)
	}
	if runs, err := store.List(); err != nil || len(runs) != 0 {
		t.Fatalf("a refusal created a run: %v %v", runs, err)
	}
	// The plan is still shown: the owner sees `check: none` before the refusal.
	if plan := launchPlan(t, d, `{"project":"p","item":"S1"}`); plan.CheckCommand != "" {
		t.Fatalf("plan: %+v", plan)
	}
	// --allow-no-check starts it.
	var rec runrec.Record
	if err := json.Unmarshal(request(t, d, MethodRunStart, `{"project":"p","item":"S1","allow_no_check":true}`), &rec); err != nil || rec.ID == "" {
		t.Fatalf("allow_no_check: %+v, %v", rec, err)
	}
}

// A committed run that stopped in land is retried back into land. The main
// checkout's symbolic-ref blocks until release, so the reply is the record
// as retry sets it, before landing goes on.
func TestDaemonRetryRelandsCommittedRun(t *testing.T) {
	rig := stoppedDaemon(t, nil, false, stoppedDiff, func(r *runrec.Record) {
		r.StoppedFrom = runrec.StateLand
		r.Commit = &runrec.Commit{SHA: "abc123", Title: "S1: slice"}
		r.LandFixes = 1
		r.Reason = "land blocked: checks red after merging main"
	})
	dir := t.TempDir()
	release := filepath.Join(dir, "release")
	main := filepath.Join(rig.root, "p")
	if err := os.MkdirAll(filepath.Join(main, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	orig := rig.d.runs.deps.GitBin
	script := "#!/bin/sh\nif [ \"$1\" = -C ] && [ \"$2\" = '" + main + "' ] && [ \"$3\" = symbolic-ref ]; then\n  while [ ! -e '" + release + "' ]; do sleep 0.02; done\n  echo 'not on a branch' >&2\n  exit 1\nfi\nexec '" + orig + "' \"$@\"\n"
	wrapper := filepath.Join(dir, "git")
	if err := os.WriteFile(wrapper, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	rig.d.runs.deps.GitBin = wrapper

	v, err := rig.d.handle(context.Background(), "run.retry", json.RawMessage(`{"run":"r1","no_wait":true}`))
	if wire := ipc.ErrorOf(err); err != nil {
		t.Fatalf("retry refused: code %s: %v", wire.Code, err)
	}
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	got := decodeRecord(t, b)
	if got.State != runrec.StateLand || got.LandFixes != 0 || !got.LandRecheck {
		t.Fatalf("state %s land_fixes %d recheck %v, want land, 0, true", got.State, got.LandFixes, got.LandRecheck)
	}
	if err := os.WriteFile(release, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	waitIdle(t, rig.d, "r1")
}
