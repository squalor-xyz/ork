// SPDX-License-Identifier: GPL-3.0-or-later

package daemon

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/squalor-xyz/ork/internal/adjcli"
	"github.com/squalor-xyz/ork/internal/agent/claude"
	"github.com/squalor-xyz/ork/internal/clitest"
	"github.com/squalor-xyz/ork/internal/engine"
	"github.com/squalor-xyz/ork/internal/ipc"
	"github.com/squalor-xyz/ork/internal/registry"
	"github.com/squalor-xyz/ork/internal/runrec"
)

const retryReport = "Tests: 1 passed, 0 failed\n\n## Owner needed\nnone\n"

func retryRunner(_ context.Context, r engine.Request) (engine.Result, error) {
	report := retryReport
	if r.Role == engine.RoleReviewer {
		report = "(A): nothing\n(B): nothing\n(D): nothing\n\n## Owner needed\nnone\n"
	}
	if r.Role == engine.RoleGate {
		report = "VERDICT: PASS\n" + report
	}
	return engine.Result{Exit: engine.ExitOK, Report: report}, nil
}

func retryDaemon(t *testing.T, state string, pending *runrec.Pending) (*Daemon, *runrec.Store) {
	t.Helper()
	d, store, _ := retryDaemonWith(t, state, pending, retryRunner, nil)
	return d, store
}

// retryDaemonWith is retryDaemon with its own runner, a change to the record
// before the engine loads it, and optional fake CLI routes.
func retryDaemonWith(t *testing.T, state string, pending *runrec.Pending, runner roundRunner, change func(*runrec.Record), routes ...clitest.Route) (*Daemon, *runrec.Store, registry.Project) {
	t.Helper()
	d, store, p := runDaemonIn(t, t.TempDir(), runner, routes...)
	lineup := map[string][]runrec.LineupEntry{}
	for _, role := range []string{engine.RoleImplementer, engine.RoleReviewer, engine.RoleGate} {
		lineup[role] = []runrec.LineupEntry{{Vendor: "claude", Model: "sonnet"}}
	}
	rec := runrec.Record{
		ID: "r1", Project: p.Name, Item: "S1", Worktree: filepath.Join(p.Path, ".worktrees", "S1"),
		State: state, Round: 1, Lineup: lineup, Pending: pending,
	}
	if change != nil {
		change(&rec)
	}
	r, err := store.Create(rec)
	if err != nil {
		t.Fatal(err)
	}
	d.runs.deps.Check = func(context.Context, string, string, time.Duration) (engine.CheckOutput, error) {
		return engine.CheckOutput{OK: true, Output: "retry checks\n"}, nil
	}
	d.runs.runs["r1"] = &managedRun{engine: engine.Load(d.runDeps(p), p, r)}
	return d, store, p
}

func TestRunRetryResumesPausedRole(t *testing.T) {
	for _, kind := range []string{runrec.PendingShape, runrec.PendingError, runrec.PendingLost, runrec.PendingInterrupted} {
		t.Run(kind, func(t *testing.T) {
			d, store := retryDaemon(t, runrec.StatePaused, &runrec.Pending{Kind: kind, State: runrec.StateImplement, Role: engine.RoleImplementer, Round: 1, Reason: "bad report"})
			b := request(t, d, "run.retry", `{"run":"r1"}`)
			var rec runrec.Record
			if err := json.Unmarshal(b, &rec); err != nil {
				t.Fatal(err)
			}
			if rec.State != runrec.StateAwaitingApproval {
				t.Fatalf("retry did not leave paused for approval: %s", b)
			}
			report, err := os.ReadFile(filepath.Join(store.RunDir("r1"), "implementer-1.md"))
			if err != nil || string(report) != retryReport {
				t.Fatalf("retried implementer report = %q, err = %v", report, err)
			}
		})
	}
}

func TestRunRetryCarriesTheText(t *testing.T) {
	for _, tc := range []struct{ params, note string }{
		{`{"run":"r1","text":"re-read testdata"}`, "## Owner note\n\nre-read testdata\n"},
		{`{"run":"r1"}`, ""},
	} {
		var mu sync.Mutex
		var briefs []string
		runner := func(ctx context.Context, r engine.Request) (engine.Result, error) {
			mu.Lock()
			briefs = append(briefs, r.Brief)
			mu.Unlock()
			return retryRunner(ctx, r)
		}
		d, _, _ := retryDaemonWith(t, runrec.StatePaused, &runrec.Pending{Kind: runrec.PendingShape, State: runrec.StateImplement, Role: engine.RoleImplementer, Round: 1, Reason: "bad report"}, runner, nil)
		request(t, d, "run.retry", tc.params)
		mu.Lock()
		if len(briefs) == 0 {
			t.Fatalf("%s: the role did not run again", tc.params)
		}
		if got := strings.Contains(briefs[0], "## Owner note"); got != (tc.note != "") || !strings.Contains(briefs[0], tc.note) {
			t.Errorf("%s: owner note in the rerun brief %v, want %q:\n%s", tc.params, got, tc.note, briefs[0])
		}
		mu.Unlock()
	}
}

// S346 (*proposed*; adj 479): run.retry carries allow, a grant for this run's
// implementer, even while another run of the project is running, when
// projects.set would refuse --allow.
func TestRetryAllowWhileAnotherRunIsRunning(t *testing.T) {
	var mu sync.Mutex
	var lists [][]string
	runner := func(ctx context.Context, r engine.Request) (engine.Result, error) {
		if r.Role == engine.RoleImplementer {
			mu.Lock()
			lists = append(lists, r.Allowlist)
			mu.Unlock()
		}
		return retryRunner(ctx, r)
	}
	pending := &runrec.Pending{Kind: runrec.PendingError, State: runrec.StateImplement, Role: engine.RoleImplementer, Round: 1, Reason: "denied: Bash: git mv a b"}
	d, store, p := retryDaemonWith(t, runrec.StatePaused, pending, runner, nil)
	other, err := store.Create(runrec.Record{ID: "r2", Project: p.Name, Item: "S2", State: runrec.StateImplement})
	if err != nil {
		t.Fatal(err)
	}
	d.runs.runs["r2"] = &managedRun{engine: engine.Load(d.runDeps(p), p, other), busy: true}
	if _, err := d.handle(context.Background(), "projects.set", json.RawMessage(`{"name":"p","allow_add":{"implementer":["Bash(git mv*)"]}}`)); err == nil || !strings.Contains(err.Error(), "unfinished runs") {
		t.Fatalf("projects.set with a run in flight: %v, want it refused as busy", err)
	}
	before, err := os.ReadFile(d.registryPath())
	if err != nil {
		t.Fatal(err)
	}

	b := request(t, d, "run.retry", `{"run":"r1","allow":["Bash(make test*)"]}`)
	var rec runrec.Record
	if err := json.Unmarshal(b, &rec); err != nil {
		t.Fatal(err)
	}
	if rec.State != runrec.StateAwaitingApproval || !reflect.DeepEqual(rec.Grants, []string{"Bash(make test*)"}) {
		t.Fatalf("state %s grants %v, want awaiting-approval with the grant: %s", rec.State, rec.Grants, b)
	}
	mu.Lock()
	defer mu.Unlock()
	if len(lists) != 1 || !slices.Contains(lists[0], "Bash(make test*)") || !slices.Contains(lists[0], "Read") {
		t.Errorf("the rerun's allowlist %v, want the default list with the grant", lists)
	}
	after, err := os.ReadFile(d.registryPath())
	if err != nil || string(after) != string(before) {
		t.Errorf("the registry changed: %v\nbefore %s\nafter  %s", err, before, after)
	}
	if got := d.runs.runs["r2"].engine.Snapshot().Grants; len(got) != 0 {
		t.Errorf("the other run got grants %v", got)
	}
}

func TestRunShowNamesTheGrants(t *testing.T) {
	pending := &runrec.Pending{Kind: runrec.PendingError, State: runrec.StateImplement, Role: engine.RoleImplementer, Round: 1, Reason: "x"}
	d, _, _ := retryDaemonWith(t, runrec.StatePaused, pending, retryRunner, func(r *runrec.Record) { r.Grants = []string{"Bash(make test*)", "Bash(git mv*)"} })
	var reply ShowReply
	if err := json.Unmarshal(request(t, d, MethodRunShow, `{"run":"r1"}`), &reply); err != nil {
		t.Fatal(err)
	}
	if want := []string{"Bash(make test*)", "Bash(git mv*)"}; !reflect.DeepEqual(reply.Grants, want) {
		t.Errorf("run.show grants %v, want %v", reply.Grants, want)
	}
}

// A refused pattern stops the retry before the run changes.
func TestRetryAllowWithABadPatternChangesNothing(t *testing.T) {
	pending := &runrec.Pending{Kind: runrec.PendingError, State: runrec.StateImplement, Role: engine.RoleImplementer, Round: 1, Reason: "x"}
	d, store := retryDaemon(t, runrec.StatePaused, pending)
	_, err := d.handle(context.Background(), "run.retry", json.RawMessage(`{"run":"r1","allow":["Read","  "]}`))
	if err == nil || !strings.Contains(err.Error(), "blank pattern") {
		t.Fatalf("retry with a blank pattern: %v", err)
	}
	r, err := store.Open("r1")
	if err != nil {
		t.Fatal(err)
	}
	if rec := r.Snapshot(); rec.State != runrec.StatePaused || len(rec.Grants) != 0 || rec.Pending == nil {
		t.Errorf("the refused retry changed the run: %+v", rec)
	}
}

// ownerWithoutOptions is a reviewer report whose one owner finding has no
// options: a shape problem that ork retry --accept-shape can keep.
const ownerWithoutOptions = "(A): nothing\n(B): nothing\n(D):\n- [owner] Which format?\n  Needs a call from the owner.\n\n## Owner needed\nnone\n"

// cappedShapeDaemon is a run paused at its second shape pause: the reviewer's
// refused report is in the run directory. calls counts the reviewer's reruns.
func cappedShapeDaemon(t *testing.T, report string, calls *int) *Daemon {
	t.Helper()
	var mu sync.Mutex
	runner := func(ctx context.Context, r engine.Request) (engine.Result, error) {
		if r.Role == engine.RoleReviewer {
			mu.Lock()
			*calls++
			mu.Unlock()
			return engine.Result{Exit: engine.ExitOK, Report: report}, nil
		}
		return retryRunner(ctx, r)
	}
	pending := &runrec.Pending{Kind: runrec.PendingShape, State: runrec.StateReview, Role: engine.RoleReviewer, Round: 1, Reason: "report shape: x", ShapePauses: runrec.ShapePauseCap}
	at := time.Date(2026, 11, 11, 12, 0, 0, 0, time.UTC)
	d, store, _ := retryDaemonWith(t, runrec.StatePaused, pending, runner, func(r *runrec.Record) {
		r.Roles = []runrec.RoleRecord{{Role: engine.RoleReviewer, Round: 1, Vendor: "claude", Model: "sonnet", Exit: string(engine.ExitOK), Report: "reviewer-1.md", StartedAt: at, EndedAt: at.Add(time.Minute)}}
	})
	if err := os.WriteFile(filepath.Join(store.RunDir("r1"), "reviewer-1.md"), []byte(report), 0o600); err != nil {
		t.Fatal(err)
	}
	return d
}

// adj 706 (retry.vendor-after-fallback): a retry with RestartChain that waits
// for a slot keeps the flag in its resume request, and the flag reaches the
// engine's retry when the slot frees: the chain restarts after the roles the
// record holds. A plain retry leaves the chain where it was.
func TestRetryRestartChainWaitsForASlotAndKeepsTheFlag(t *testing.T) {
	for _, restart := range []bool{true, false} {
		t.Run(fmt.Sprintf("restart=%t", restart), func(t *testing.T) {
			w := newWaveRig(t, 0, 1)
			_, err := w.store.Create(runrec.Record{ID: "s1", Project: "p", Item: "S1", State: runrec.StatePaused, Pending: errorPause(),
				Worktree: filepath.Join(w.p.Path, ".worktrees", "S1"),
				Lineup: map[string][]runrec.LineupEntry{
					engine.RoleImplementer: {{Vendor: "codex", Model: "sol"}, {Vendor: "claude", Model: "sonnet"}},
					engine.RoleReviewer:    {{Vendor: "claude", Model: "opus"}}},
				Roles: []runrec.RoleRecord{
					{Role: engine.RoleImplementer, Round: 1, Vendor: "codex", Model: "sol", Exit: string(engine.ExitRateLimited)},
					{Role: engine.RoleImplementer, Round: 1, Vendor: "claude", Model: "sonnet", Exit: string(engine.ExitOK)},
				}})
			if err != nil {
				t.Fatal(err)
			}
			if err := w.d.recoverRuns(context.Background()); err != nil {
				t.Fatal(err)
			}
			w.start(t, "S2") // the paused run holds no slot, so S2 starts
			w.expectStart(t, "S2")
			ctx, cancel := context.WithTimeout(context.Background(), testWait)
			defer cancel()
			reply, err := w.d.ownerRunReply(ctx, MethodRunRetry, RunAction{Run: "s1", RestartChain: restart, NoWait: true})
			if err != nil {
				t.Fatal(err)
			}
			if reply.Resume == nil || reply.Resume.RestartChain != restart {
				t.Fatalf("reply resume %+v, want restart_chain %t", reply.Resume, restart)
			}
			if got := w.record(t, "s1"); got.Resume == nil || got.Resume.RestartChain != restart {
				t.Fatalf("stored resume %+v, want restart_chain %t", got.Resume, restart)
			}
			if b, _ := json.Marshal(reply.Resume); strings.Contains(string(b), "restart_chain") != restart {
				t.Errorf("resume JSON %s, restart_chain present should be %t", b, restart)
			}
			if got := w.record(t, "s1"); got.ChainFrom != 0 {
				t.Fatalf("the chain restarted before the slot freed: ChainFrom %d", got.ChainFrom)
			}
			w.free <- struct{}{} // S2 ends
			w.expectStart(t, "S1")
			want := 0
			if restart {
				want = 2
			}
			waitFor(t, "retry applied", func() bool { return w.record(t, "s1").Resume == nil })
			if got := w.record(t, "s1"); got.ChainFrom != want {
				t.Errorf("ChainFrom %d after the retry, want %d", got.ChainFrom, want)
			}
		})
	}
}

// newMergeMainRig is newWaveRigRoutes for a test that names the project's
// paths in its routes: the project is root/p.
func newMergeMainRig(t *testing.T, root string, routes ...clitest.Route) *waveRig {
	t.Helper()
	rig := &waveRig{started: make(chan string, 32), free: make(chan struct{}, 32)}
	d, store, p := runDaemonIn(t, root, func(ctx context.Context, r engine.Request) (engine.Result, error) {
		rig.started <- filepath.Base(r.Worktree)
		select {
		case <-rig.free:
			return engine.Result{Exit: engine.ExitAuth}, nil
		case <-ctx.Done():
			return engine.Result{}, ctx.Err()
		}
	}, routes...)
	p.Cap = 1
	if err := registry.Save(d.cfg.RegistryPath, &registry.File{Version: registry.Version, GlobalCap: 0, Projects: []registry.Project{p}}); err != nil {
		t.Fatal(err)
	}
	rig.d, rig.store, rig.p, rig.fake = d, store, p, lastFake
	return rig
}

// adj 738 (retry.merge-main): a retry with MergeMain that waits for a slot keeps
// the flag in its resume request, and the flag reaches the engine's retry when
// the slot frees: the engine fast-forwards the branch to main in the worktree
// before the role runs. A plain retry writes no merge.
func TestRetryMergeMainWaitsForASlotAndKeepsTheFlag(t *testing.T) {
	for _, merge := range []bool{true, false} {
		t.Run(fmt.Sprintf("merge=%t", merge), func(t *testing.T) {
			root := t.TempDir()
			W := filepath.Join(root, "p", ".worktrees", "S1")
			w := newMergeMainRig(t, root,
				clitest.Route{Tool: "git", Args: []string{"-C", W, "merge-base", "--is-ancestor", "main", "HEAD"}, Exit: 1})
			w.mkPaused(t, "s1", "S1", errorPause(), nil)
			if err := w.d.recoverRuns(context.Background()); err != nil {
				t.Fatal(err)
			}
			w.start(t, "S2") // the paused run holds no slot, so S2 starts
			w.expectStart(t, "S2")
			ctx, cancel := context.WithTimeout(context.Background(), testWait)
			defer cancel()
			reply, err := w.d.ownerRunReply(ctx, MethodRunRetry, RunAction{Run: "s1", MergeMain: merge, NoWait: true})
			if err != nil {
				t.Fatal(err)
			}
			if reply.Resume == nil || reply.Resume.MergeMain != merge {
				t.Fatalf("reply resume %+v, want merge_main %t", reply.Resume, merge)
			}
			if got := w.record(t, "s1"); got.Resume == nil || got.Resume.MergeMain != merge {
				t.Fatalf("stored resume %+v, want merge_main %t", got.Resume, merge)
			}
			if b, _ := json.Marshal(reply.Resume); strings.Contains(string(b), "merge_main") != merge {
				t.Errorf("resume JSON %s, merge_main present should be %t", b, merge)
			}
			merged := func() bool {
				for _, c := range w.fake.CallsTo("git") {
					if slices.Equal(c.Args, []string{"-C", W, "merge", "--ff-only", "main"}) {
						return true
					}
				}
				return false
			}
			if merged() {
				t.Fatal("the branch was merged before the slot freed")
			}
			w.free <- struct{}{} // S2 ends
			w.expectStart(t, "S1")
			if merged() != merge {
				t.Errorf("merge --ff-only main ran = %t, want %t; git calls %v", merged(), merge, w.fake.CallsTo("git"))
			}
		})
	}
}

func TestRunRetryCarriesAcceptShape(t *testing.T) {
	calls := 0
	d := cappedShapeDaemon(t, ownerWithoutOptions, &calls)
	b := request(t, d, "run.retry", `{"run":"r1","accept_shape":true}`)
	var rec runrec.Record
	if err := json.Unmarshal(b, &rec); err != nil {
		t.Fatal(err)
	}
	if calls != 0 {
		t.Errorf("accepting ran the reviewer %d times", calls)
	}
	if len(rec.Findings) != 1 || rec.Findings[0].Kind != runrec.FindingOwner || rec.Findings[0].Ask != nil {
		t.Fatalf("findings %+v, want the owner finding kept without an ask: %s", rec.Findings, b)
	}
	if rec.State != runrec.StateAwaitingApproval {
		t.Errorf("state %s, want the run to go on to approval", rec.State)
	}
}

func TestPlainRetryAtTheShapeCapIsRefused(t *testing.T) {
	calls := 0
	d := cappedShapeDaemon(t, ownerWithoutOptions, &calls)
	_, err := d.handle(context.Background(), "run.retry", json.RawMessage(`{"run":"r1"}`))
	var wire *ipc.Error
	if !errors.As(err, &wire) || wire.Code != CodeRefused {
		t.Fatalf("err %v, want a refusal", err)
	}
	for _, want := range []string{"ork show r1", "ork retry r1 --accept-shape", "ork retry r1 --again", "ork stop r1"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("refusal %q lacks %q", err, want)
		}
	}
	if calls != 0 {
		t.Errorf("a refused retry ran the reviewer %d times", calls)
	}
	if rec := d.runs.runs["r1"].engine.Snapshot(); rec.State != runrec.StatePaused {
		t.Errorf("state %s, want paused", rec.State)
	}
}

func TestRetryAgainAtTheShapeCapRerunsTheRole(t *testing.T) {
	calls := 0
	// The rerun fails the check again: it pauses at the cap again.
	d := cappedShapeDaemon(t, "(A): nothing\n", &calls)
	b := request(t, d, "run.retry", `{"run":"r1","again":true}`)
	var rec runrec.Record
	if err := json.Unmarshal(b, &rec); err != nil {
		t.Fatal(err)
	}
	if calls != 1 {
		t.Fatalf("reviewer reruns = %d, want 1", calls)
	}
	if rec.State != runrec.StatePaused || rec.Pending == nil || rec.Pending.Kind != runrec.PendingShape || rec.Pending.ShapePauses != runrec.ShapePauseCap+1 {
		t.Fatalf("pending %+v in state %s, want a capped shape pause again", rec.Pending, rec.State)
	}
	if _, err := d.handle(context.Background(), "run.retry", json.RawMessage(`{"run":"r1"}`)); err == nil || !strings.Contains(err.Error(), "--again") {
		t.Errorf("a plain retry after --again: %v, want the refusal", err)
	}
}

func TestStatusShowsTheCappedShapePauseAndItsNextStep(t *testing.T) {
	calls := 0
	d := cappedShapeDaemon(t, ownerWithoutOptions, &calls)
	b := request(t, d, "status", `{"project":"p"}`)
	want := "next: ork retry r1 --accept-shape, ork retry r1 --again or ork stop r1"
	if !strings.Contains(string(b), want) {
		t.Fatalf("status lacks %q: %s", want, b)
	}
}

func TestRunRetryResumesPausedStep(t *testing.T) {
	for _, kind := range []string{runrec.PendingError, runrec.PendingInterrupted} {
		t.Run(kind, func(t *testing.T) {
			d, store := retryDaemon(t, runrec.StatePaused, &runrec.Pending{Kind: kind, State: runrec.StateChecks, Reason: "check failed"})
			b := request(t, d, "run.retry", `{"run":"r1"}`)
			var rec runrec.Record
			if err := json.Unmarshal(b, &rec); err != nil {
				t.Fatal(err)
			}
			if rec.State != runrec.StateAwaitingApproval {
				t.Fatalf("step retry did not reach approval: %s", b)
			}
			log, err := os.ReadFile(filepath.Join(store.RunDir("r1"), "checks-1.log"))
			if err != nil || !strings.Contains(string(log), "retry checks") {
				t.Fatalf("retried check log = %q, err = %v", log, err)
			}
		})
	}
}

func TestRunRetryGrantsRoundsAtTheRoundPause(t *testing.T) {
	d, _, _ := retryDaemonWith(t, runrec.StatePaused, &runrec.Pending{Kind: "rounds", State: runrec.StateImplement}, retryRunner, func(r *runrec.Record) { r.Round = 3 })
	b := request(t, d, "run.retry", `{"run":"r1","rounds":4}`)
	var r runrec.Record
	if err := json.Unmarshal(b, &r); err != nil {
		t.Fatal(err)
	}
	if r.Round != 4 || r.RoundLimit != 7 || r.State != runrec.StateAwaitingApproval {
		t.Fatalf("grant not carried: %s", b)
	}
}

func TestStatusShowsTheRoundPauseAndItsNextStep(t *testing.T) {
	d, _ := retryDaemon(t, runrec.StatePaused, &runrec.Pending{Kind: "rounds", State: runrec.StateImplement, Reason: "checks failed; grant more rounds, change the check, or stop"})
	b := request(t, d, "status", `{"project":"p"}`)
	for _, want := range []string{`"pending":"rounds"`, "checks failed; grant more rounds, change the check, or stop; next: ork retry r1 [--rounds N] or ork stop r1"} {
		if !strings.Contains(string(b), want) {
			t.Fatalf("status lacks %q: %s", want, b)
		}
	}
}

func TestRunRetryUnknownRun(t *testing.T) {
	d, _, _ := runDaemon(t, nil)
	_, err := d.handle(context.Background(), "run.retry", json.RawMessage(`{"run":"missing"}`))
	var wire *ipc.Error
	if !errors.As(err, &wire) || wire.Code != CodeNotFound || !strings.Contains(wire.Message, "missing") {
		t.Fatalf("retry unknown run: %v", err)
	}
}

func TestRunRetryWrongState(t *testing.T) {
	for _, state := range []string{runrec.StateImplement, runrec.StateAwaitingApproval} {
		t.Run(state, func(t *testing.T) {
			d, _ := retryDaemon(t, state, &runrec.Pending{Kind: runrec.PendingShape, State: runrec.StateImplement})
			_, err := d.handle(context.Background(), "run.retry", json.RawMessage(`{"run":"r1"}`))
			if err == nil || !strings.Contains(err.Error(), "not paused") || !strings.Contains(err.Error(), "ork stop r1") {
				t.Fatalf("retry wrong state needs stop guidance: %v", err)
			}
		})
	}
}

func TestRunRetryQuestionNeedsAnswer(t *testing.T) {
	d, _ := retryDaemon(t, runrec.StatePaused, &runrec.Pending{Kind: runrec.PendingQuestion, State: runrec.StateImplement, Question: "Which library?"})
	_, err := d.handle(context.Background(), "run.retry", json.RawMessage(`{"run":"r1"}`))
	if err == nil || !strings.Contains(err.Error(), "ork answer r1 TEXT") || !strings.Contains(err.Error(), "ork stop r1") {
		t.Fatalf("retry question needs answer or stop guidance: %v", err)
	}
}

func TestRunRetryBusyNamesStop(t *testing.T) {
	d, _ := retryDaemon(t, runrec.StateImplement, nil)
	d.runs.runs["r1"].busy = true
	_, err := d.handle(context.Background(), "run.retry", json.RawMessage(`{"run":"r1"}`))
	if err == nil || !strings.Contains(err.Error(), "busy") || !strings.Contains(err.Error(), "ork stop r1") {
		t.Fatalf("retry busy run needs stop guidance: %v", err)
	}
}

func TestRunAnswerWithoutQuestionNamesRetry(t *testing.T) {
	for _, pending := range []*runrec.Pending{nil, {Kind: runrec.PendingShape, State: runrec.StateImplement}} {
		name := "no-pending"
		if pending != nil {
			name = pending.Kind
		}
		t.Run(name, func(t *testing.T) {
			d, _ := retryDaemon(t, runrec.StatePaused, pending)
			_, err := d.handle(context.Background(), "run.answer", json.RawMessage(`{"run":"r1","text":"try again"}`))
			if err == nil || !strings.Contains(err.Error(), "no pending question") || !strings.Contains(err.Error(), "ork retry r1") {
				t.Fatalf("answer without question needs retry guidance: %v", err)
			}
		})
	}
}

func TestPausedStatusNamesNextCommand(t *testing.T) {
	for _, tc := range []struct{ kind, want string }{
		{runrec.PendingShape, "bad report; next: ork retry r1"},
		{runrec.PendingError, "bad report; next: ork retry r1"},
		{runrec.PendingLost, "bad report; next: ork retry r1"},
		{runrec.PendingInterrupted, "bad report; next: ork retry r1"},
		{runrec.PendingQuestion, "Which library?; next: ork answer r1 TEXT"},
	} {
		t.Run(tc.kind, func(t *testing.T) {
			pending := &runrec.Pending{Kind: tc.kind, State: runrec.StateImplement, Reason: "bad report", Question: "Which library?"}
			d, _ := retryDaemon(t, runrec.StatePaused, pending)
			b := request(t, d, "status", `{"project":"p"}`)
			if !strings.Contains(string(b), `"wait":"`+tc.want+`"`) {
				t.Fatalf("paused status lacks reason and next command %q: %s", tc.want, b)
			}
		})
	}
}

// roleGate holds each role round until the test opens it, or the job's context
// ends. started has one token per round that began.
type roleGate struct {
	started chan struct{}
	release chan struct{}
	once    sync.Once
	// brief is the brief of the round that follows an answer (adjAnswerRunGated
	// sets it before it signals started).
	brief atomic.Value
}

func (g *roleGate) open() { g.once.Do(func() { close(g.release) }) }

func (g *roleGate) run(ctx context.Context, r engine.Request) (engine.Result, error) {
	g.started <- struct{}{}
	select {
	case <-g.release:
	case <-ctx.Done():
		return engine.Result{}, ctx.Err()
	}
	return retryRunner(ctx, r)
}

var askedQuestion = &runrec.Pending{Kind: runrec.PendingQuestion, State: runrec.StateImplement, Role: engine.RoleImplementer, Round: 1, Question: "Which library?"}
var lostPause = &runrec.Pending{Kind: runrec.PendingLost, State: runrec.StateImplement, Role: engine.RoleImplementer, Round: 1, Reason: "lost"}

// gatedRetryDaemon is retryDaemon with a runner that blocks until the test
// opens the gate; the gate opens at the end of the test, too.
func gatedRetryDaemon(t *testing.T, pending *runrec.Pending) (*Daemon, *runrec.Store, *roleGate) {
	t.Helper()
	g := &roleGate{started: make(chan struct{}, 8), release: make(chan struct{})}
	d, store, _ := retryDaemonWith(t, runrec.StatePaused, pending, g.run, nil)
	t.Cleanup(g.open)
	return d, store, g
}

type ownerReply struct {
	runrec.Record
	Message string `json:"message"`
}

type callResult struct {
	rep ownerReply
	err error
}

// startCall makes an owner call in the background. It never touches the test,
// so the caller reports every failure on the test goroutine.
func startCall(d *Daemon, method, raw string) <-chan callResult {
	ch := make(chan callResult, 1)
	go func() {
		var res callResult
		v, err := d.handle(context.Background(), method, json.RawMessage(raw))
		res.err = err
		if err == nil {
			b, merr := json.Marshal(v)
			if merr == nil {
				merr = json.Unmarshal(b, &res.rep)
			}
			res.err = merr
		}
		ch <- res
	}()
	return ch
}

// callWithin makes an owner call and fails the test when it does not return
// within the time.
func callWithin(t *testing.T, d *Daemon, method, raw string, within time.Duration) (ownerReply, error) {
	t.Helper()
	select {
	case res := <-startCall(d, method, raw):
		return res.rep, res.err
	case <-time.After(within):
		t.Fatalf("%s did not return within %s", method, within)
	}
	return ownerReply{}, nil
}

func (g *roleGate) wait(t *testing.T) {
	t.Helper()
	select {
	case <-g.started:
	case <-time.After(testWait):
		t.Fatal("the role did not start")
	}
}

func busyNow(d *Daemon, id string) bool {
	d.runs.mu.Lock()
	defer d.runs.mu.Unlock()
	return d.runs.runs[id].busy
}

func TestRunAnswerNoWaitReturnsBeforeTheRoleEnds(t *testing.T) {
	d, store, g := gatedRetryDaemon(t, askedQuestion)
	rep, err := callWithin(t, d, "run.answer", `{"run":"r1","text":"8","no_wait":true}`, testWait)
	if err != nil {
		t.Fatal(err)
	}
	if rep.State != runrec.StateImplement {
		t.Fatalf("early reply state %q, want implement", rep.State)
	}
	g.wait(t)
	if !busyNow(d, "r1") {
		t.Error("the run is not busy while its role runs")
	}
	g.open()
	waitState(t, store, "r1", runrec.StateAwaitingApproval)
	waitIdle(t, d, "r1")
}

func TestRunRetryNoWaitReturnsBeforeTheRoleEnds(t *testing.T) {
	d, store, g := gatedRetryDaemon(t, lostPause)
	rep, err := callWithin(t, d, "run.retry", `{"run":"r1","no_wait":true}`, testWait)
	if err != nil {
		t.Fatal(err)
	}
	if rep.State != runrec.StateImplement {
		t.Fatalf("early reply state %q, want implement", rep.State)
	}
	g.wait(t)
	if !busyNow(d, "r1") {
		t.Error("the run is not busy while its role runs")
	}
	g.open()
	waitState(t, store, "r1", runrec.StateAwaitingApproval)
	waitIdle(t, d, "r1")
}

// requireWaitsUntilRest makes the call, checks that it has not returned while
// the role runs, then lets the role end and checks the reply. Every failure is
// reported on the test goroutine, so a failing call fails the test and does not
// hang it.
func requireWaitsUntilRest(t *testing.T, d *Daemon, g *roleGate, method, raw string) {
	t.Helper()
	ch := startCall(d, method, raw)
	g.wait(t)
	select {
	case res := <-ch:
		t.Fatalf("%s %s returned while the role ran: %+v, %v", method, raw, res.rep.State, res.err)
	case <-time.After(100 * time.Millisecond):
	}
	g.open()
	select {
	case res := <-ch:
		if res.err != nil {
			t.Fatalf("%s %s: %v", method, raw, res.err)
		}
		if res.rep.State != runrec.StateAwaitingApproval {
			t.Errorf("%s %s: reply state %q, want awaiting-approval", method, raw, res.rep.State)
		}
	case <-time.After(testWait):
		t.Fatalf("%s %s did not return after the role ended", method, raw)
	}
}

func TestRunAnswerWithoutNoWaitStillWaitsUntilTheRunRests(t *testing.T) {
	for _, raw := range []string{`{"run":"r1","text":"8"}`, `{"run":"r1","text":"8","no_wait":false}`} {
		d, _, g := gatedRetryDaemon(t, askedQuestion)
		requireWaitsUntilRest(t, d, g, "run.answer", raw)
	}
}

func TestRunRetryWithoutNoWaitStillWaitsUntilTheRunRests(t *testing.T) {
	d, _, g := gatedRetryDaemon(t, lostPause)
	requireWaitsUntilRest(t, d, g, "run.retry", `{"run":"r1"}`)
}

func TestRunNoWaitRefusalsAreUnchanged(t *testing.T) {
	type tc struct {
		name, method, pendingKind, want string
		busy                            bool
		roleRunning                     bool
	}
	for _, c := range []tc{
		{name: "answer without a question", method: "run.answer", pendingKind: runrec.PendingShape, want: "ork retry r1"},
		{name: "retry of a question", method: "run.retry", pendingKind: runrec.PendingQuestion, want: "ork answer r1 TEXT"},
		{name: "answer of a busy run", method: "run.answer", pendingKind: runrec.PendingQuestion, busy: true, want: "is busy"},
		{name: "retry of a busy run", method: "run.retry", pendingKind: runrec.PendingLost, busy: true, want: "is busy"},
		{name: "retry with a role running", method: "run.retry", pendingKind: runrec.PendingLost, roleRunning: true, want: "still running"},
	} {
		t.Run(c.name, func(t *testing.T) {
			pending := &runrec.Pending{Kind: c.pendingKind, State: runrec.StateImplement, Role: engine.RoleImplementer, Round: 1, Question: "Which library?"}
			change := func(rec *runrec.Record) {
				if c.roleRunning {
					rec.Roles = []runrec.RoleRecord{{Role: engine.RoleImplementer, Round: 1, Vendor: "claude", StartedAt: time.Date(2026, 11, 3, 12, 0, 0, 0, time.UTC)}}
				}
			}
			var got [2]*ipc.Error
			var msgs [2]string
			for i, raw := range []string{`{"run":"r1","text":"x"}`, `{"run":"r1","text":"x","no_wait":true}`} {
				d, _, _ := retryDaemonWith(t, runrec.StatePaused, pending, retryRunner, change)
				d.runs.runs["r1"].busy = c.busy
				_, err := callWithin(t, d, c.method, raw, testWait)
				if err == nil || !strings.Contains(err.Error(), c.want) {
					t.Fatalf("%s: %v, want text %q", raw, err, c.want)
				}
				got[i], msgs[i] = ipc.ErrorOf(err), err.Error()
			}
			if msgs[0] != msgs[1] || got[0].Code != got[1].Code {
				t.Errorf("no_wait changed the refusal: %q (%s) vs %q (%s)", msgs[0], got[0].Code, msgs[1], got[1].Code)
			}
			if c.roleRunning && got[1].Code != CodeRefused {
				t.Errorf("engine refusal has code %q, want %q", got[1].Code, CodeRefused)
			}
		})
	}
}

func TestSecondAnswerAfterAnEarlyReturnIsBusy(t *testing.T) {
	d, store, g := gatedRetryDaemon(t, askedQuestion)
	if _, err := callWithin(t, d, "run.answer", `{"run":"r1","text":"8","no_wait":true}`, testWait); err != nil {
		t.Fatal(err)
	}
	g.wait(t)
	_, err := callWithin(t, d, "run.answer", `{"run":"r1","text":"again","no_wait":true}`, testWait)
	if err == nil || !strings.Contains(err.Error(), "is busy") {
		t.Fatalf("second answer: %v, want busy", err)
	}
	rep, err := callWithin(t, d, "run.stop", `{"run":"r1"}`, testWait)
	if err != nil {
		t.Fatal(err)
	}
	if rep.State != runrec.StateStopped {
		t.Fatalf("stop left state %q", rep.State)
	}
	waitState(t, store, "r1", runrec.StateStopped)
	waitIdle(t, d, "r1")
	stored, err := store.Open("r1")
	if err != nil {
		t.Fatal(err)
	}
	for _, role := range stored.Snapshot().Roles {
		if role.Running() {
			t.Errorf("a role is still recorded as running after the stop: %+v", role)
		}
	}
}

func TestNoWaitJobFailureAppearsInStatus(t *testing.T) {
	d, store, g := gatedRetryDaemon(t, askedQuestion)
	if _, err := callWithin(t, d, "run.answer", `{"run":"r1","text":"8","no_wait":true}`, testWait); err != nil {
		t.Fatal(err)
	}
	g.wait(t)
	// The run record can no longer be written: the job fails after the reply.
	// The record comes back afterwards, so that status can list the run.
	dir := store.RunDir("r1")
	saved, err := os.ReadFile(filepath.Join(dir, "run.json"))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.RemoveAll(dir); err != nil {
		t.Fatal(err)
	}
	g.open()
	waitIdle(t, d, "r1")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "run.json"), saved, 0o600); err != nil {
		t.Fatal(err)
	}
	if got := wireRunError(t, d.engineRuns("p")[0]); got == "" {
		t.Error("the job's failure is not on the run row")
	}
}

// uiPassRoute answers the slicer show that the UI round reads with a Files
// section that names a UI path, so the round runs beside the reviewer (S1739).
var uiPassRoute = clitest.Route{Tool: "slicer", Args: []string{"show"}, Prefix: true, Stdout: "{\"title\":\"Title\",\"slice\":{\"sections\":[{\"heading\":\"Files\",\"body\":\"- \x60internal/tui/model.go\x60\"}]}}"}

// busyQuestionDaemon is a run in its review state with a reviewer and a UI pass.
// The reviewer runs until the test opens the gate; the UI pass pauses the run on
// a keyed question (ui.screen) while the reviewer still runs, so the run is busy
// on its question. The UI pass asks that question once: its later rounds report
// no question, so an answer ends the pause.
func busyQuestionDaemon(t *testing.T) (*Daemon, *runrec.Store, *roleGate) {
	return busyDaemon(t, "Question: Which screen?\nOptions:\n1. YES: continue\n2. NO: stop\nRecommend: 1 - test pause\nDecision key: ui.screen\n", false)
}

// busyDaemon is busyQuestionDaemon with the UI pass's question block given, and
// with the project's auto-answer setting on when autoAnswer is set (S1899).
func busyDaemon(t *testing.T, question string, autoAnswer bool) (*Daemon, *runrec.Store, *roleGate) {
	t.Helper()
	g := &roleGate{started: make(chan struct{}, 8), release: make(chan struct{})}
	var asked atomic.Bool
	runner := func(ctx context.Context, r engine.Request) (engine.Result, error) {
		if r.Role == engine.RoleUI {
			report := "(A): nothing\n(B): nothing\n(D): nothing\n\n## Owner needed\nnone\n"
			if !asked.Swap(true) {
				report = "(A): nothing\n(B): nothing\n(D): nothing\n\n## Owner needed\n" + question
			}
			return engine.Result{Exit: engine.ExitOK, Report: report}, nil
		}
		return g.run(ctx, r)
	}
	pending := &runrec.Pending{Kind: runrec.PendingLost, State: runrec.StateReview, Role: engine.RoleReviewer, Round: 1, Reason: "lost"}
	d, store, p := retryDaemonWith(t, runrec.StatePaused, pending, runner, func(rec *runrec.Record) {
		rec.Lineup[engine.RoleUI] = []runrec.LineupEntry{{Vendor: "claude", Model: "sonnet"}}
	}, append([]clitest.Route{uiPassRoute}, busyAdjRoutes...)...)
	// An engine copies its dependencies when it loads, so the fake adj is set
	// and the run's engine loaded again.
	d.runs.deps.Adj = adjcli.Client{Bin: lastFake.Bin("adj")}
	r, err := store.Open("r1")
	if err != nil {
		t.Fatal(err)
	}
	if autoAnswer {
		autoEdit(t, d, func(f *registry.File) { f.Projects[0].AutoAnswer = true })
		p.AutoAnswer = true
	}
	d.runs.runs["r1"].engine = engine.Load(d.runDeps(p), p, r)
	t.Cleanup(g.open)
	return d, store, g
}

// busyAdjRoutes answer the adj calls of a filed answer: the key has no open or
// decided record, and the ask and the decide get id 42 (S355).
var busyAdjRoutes = []clitest.Route{
	{Tool: "adj", Args: []string{"check"}, Prefix: true, Stdout: "{}"},
	{Tool: "adj", Args: []string{"ask"}, Prefix: true, Stdout: "42\n"},
	{Tool: "adj", Args: []string{"decide"}, Prefix: true, Stdout: "42\n"},
}

// startBusyQuestion retries the busy question run without waiting, then waits
// until the UI pass has paused the run while the reviewer still runs.
func startBusyQuestion(t *testing.T, d *Daemon, store *runrec.Store, g *roleGate) {
	t.Helper()
	if _, err := callWithin(t, d, MethodRunRetry, `{"run":"r1","no_wait":true}`, testWait); err != nil {
		t.Fatal(err)
	}
	g.wait(t)
	waitState(t, store, "r1", runrec.StatePaused)
	if !busyNow(d, "r1") {
		t.Fatal("the run is not busy while the reviewer runs")
	}
}

// answersGiven counts the questions of rec that got the answer text.
func answersGiven(rec runrec.Record, text string) int {
	n := 0
	for _, q := range rec.Questions {
		if q.Answer == text {
			n++
		}
	}
	return n
}

// checkQuestionNext checks the next command that status and run.show give the
// busy question run.
func checkQuestionNext(t *testing.T, d *Daemon, next string) {
	t.Helper()
	if b := request(t, d, "status", `{"project":"p"}`); !strings.Contains(string(b), `; next: `+next+`"`) {
		t.Fatalf("status lacks the next command %q: %s", next, b)
	}
	var reply ShowReply
	if err := json.Unmarshal(request(t, d, MethodRunShow, `{"run":"r1"}`), &reply); err != nil {
		t.Fatal(err)
	}
	if reply.Next != next {
		t.Errorf("run.show next %q, want %q", reply.Next, next)
	}
}

// TestAnswerWhileAnotherRoleRunsIsQueued: an answer to a question that the UI
// pass raised while the reviewer runs is queued and returns at once; a second
// answer is refused; when the reviewer ends, the run takes the answer once.
func TestAnswerWhileAnotherRoleRunsIsQueued(t *testing.T) {
	d, store, g := busyQuestionDaemon(t)
	startBusyQuestion(t, d, store, g)
	ctx := context.Background()
	if _, err := d.ownerRunReply(ctx, MethodRunAnswer, RunAction{Run: "r1", Text: " "}); err == nil || err.Error() != "run needs a pending question and a non-empty answer" {
		t.Fatalf("blank answer: %v", err)
	}
	rep, err := d.ownerRunReply(ctx, MethodRunAnswer, RunAction{Run: "r1", Text: "1"})
	if want := "answer queued; ork applies it when reviewer ends"; err != nil || rep.Message != want {
		t.Fatalf("answer: message %q, error %v, want %q and no error", rep.Message, err, want)
	}
	if _, err := d.ownerRunReply(ctx, MethodRunAnswer, RunAction{Run: "r1", Text: "2"}); err == nil || err.Error() != "run r1 already has a queued answer; use ork stop r1" {
		t.Fatalf("second answer: %v", err)
	}
	g.open()
	rec := waitState(t, store, "r1", runrec.StateAwaitingApproval)
	waitIdle(t, d, "r1")
	if n := answersGiven(rec, "1"); n != 1 {
		t.Errorf("the engine got the answer %d times, want once: %+v", n, rec.Questions)
	}
}

// TestQueuedAnswerChecksTheAdjFilingLikeAWaitingAnswer: a queued answer gets the
// adj checks of a waiting answer (S355). An adj filing without a decider is
// refused and queues nothing; a plain answer says why it is not filed.
func TestQueuedAnswerChecksTheAdjFilingLikeAWaitingAnswer(t *testing.T) {
	d, store, g := busyQuestionDaemon(t)
	startBusyQuestion(t, d, store, g)
	setAnswerRegistry(t, d, true, "", nil)
	ctx := context.Background()
	if _, err := d.ownerRunReply(ctx, MethodRunAnswer, RunAction{Run: "r1", Text: "1", Adj: true}); err == nil || !strings.Contains(err.Error(), "ADJ_DECIDED_BY") {
		t.Fatalf("adj answer without a decider: %v", err)
	}
	want := "no owner set; run ork settings set --owner NAME (answer not filed in adj); answer queued; ork applies it when reviewer ends"
	if rep, err := d.ownerRunReply(ctx, MethodRunAnswer, RunAction{Run: "r1", Text: "1"}); err != nil || rep.Message != want {
		t.Fatalf("plain answer: message %q, error %v, want %q", rep.Message, err, want)
	}
	g.open()
	rec := waitState(t, store, "r1", runrec.StateAwaitingApproval)
	waitIdle(t, d, "r1")
	if n := answersGiven(rec, "1"); n != 1 {
		t.Errorf("the engine got the answer %d times, want once", n)
	}
}

// TestStopDropsAQueuedAnswer: a stop of the run drops the answer queued for the
// running role, so the job's end does not resume the stopped run with it.
func TestStopDropsAQueuedAnswer(t *testing.T) {
	d, store, g := busyQuestionDaemon(t)
	startBusyQuestion(t, d, store, g)
	if _, err := d.ownerRunReply(context.Background(), MethodRunAnswer, RunAction{Run: "r1", Text: "1"}); err != nil {
		t.Fatal(err)
	}
	rep, err := callWithin(t, d, MethodRunStop, `{"run":"r1"}`, testWait)
	if err != nil {
		t.Fatal(err)
	}
	if rep.State != runrec.StateStopped {
		t.Fatalf("stop left state %q", rep.State)
	}
	waitIdle(t, d, "r1")
	rec := waitState(t, store, "r1", runrec.StateStopped)
	if rec.Resume != nil || answersGiven(rec, "1") != 0 {
		t.Errorf("the stopped run took the queued answer: resume %+v, questions %+v", rec.Resume, rec.Questions)
	}
}

// TestQueuedAnswerIsDroppedWhenTheRunNoLongerWaits: a queued answer that reaches
// the job's end of a run that no longer waits for an answer is dropped, and the
// run takes no resume from it (S1861).
func TestQueuedAnswerIsDroppedWhenTheRunNoLongerWaits(t *testing.T) {
	d, _, _ := retryDaemonWith(t, runrec.StateImplement, askedQuestion, retryRunner, nil)
	msg := captureRunErrors(t, func() {
		d.runs.mu.Lock()
		d.applyQueuedAnswerLocked(d.runs.runs["r1"], RunAction{Run: "r1", Text: "1"})
		d.runs.mu.Unlock()
	})
	if want := "queued answer of r1 dropped: the run no longer waits for an answer"; !strings.Contains(msg, want) {
		t.Errorf("stderr %q, want %q", msg, want)
	}
	if rec := d.runs.runs["r1"].engine.Snapshot(); rec.Resume != nil {
		t.Errorf("a resume was set from the dropped answer: %+v", rec.Resume)
	}
}

// TestRoutineQuestionAnswerIsRefusedWhileARoleRuns: with the setting on, an owner
// answer to a routine question that a role raised while another role runs is
// refused, because ork answers that question when the role ends. The refused
// answer is not applied, and ork's answer is the one recorded (S1899).
func TestRoutineQuestionAnswerIsRefusedWhileARoleRuns(t *testing.T) {
	d, store, g := busyDaemon(t, "Question: Which screen?\nOptions:\n1. YES: continue\n2. NO: stop\nRecommend: 1 - keep as it is\nRoutine: yes\n", true)
	startBusyQuestion(t, d, store, g)
	if _, err := d.ownerRunReply(context.Background(), MethodRunAnswer, RunAction{Run: "r1", Text: "2"}); err == nil || !strings.Contains(err.Error(), "ork answers this routine question itself when reviewer ends") {
		t.Fatalf("answer to a routine question: %v", err)
	}
	g.open()
	rec := waitState(t, store, "r1", runrec.StateAwaitingApproval)
	waitIdle(t, d, "r1")
	if n := answersGiven(rec, "1 - YES"); n != 1 {
		t.Errorf("ork's answer recorded %d times, want once: %+v", n, rec.Questions)
	}
	if n := answersGiven(rec, "2"); n != 0 {
		t.Errorf("the refused answer was applied: %+v", rec.Questions)
	}
}

// TestRoutineQuestionNextSaysOrkAnswers: while a role runs, status and run.show
// say that ork answers a routine question itself when the role ends. They name no
// answer command, since the owner's answer would be refused (S1899, adj 1279).
func TestRoutineQuestionNextSaysOrkAnswers(t *testing.T) {
	d, store, g := busyDaemon(t, "Question: Which screen?\nOptions:\n1. YES: continue\n2. NO: stop\nRecommend: 1 - keep as it is\nRoutine: yes\n", true)
	startBusyQuestion(t, d, store, g)
	checkQuestionNext(t, d, "ork answers this routine question itself when reviewer ends")
	g.open()
	waitState(t, store, "r1", runrec.StateAwaitingApproval)
	waitIdle(t, d, "r1")
}

// TestQueuedAnswerIsDroppedWhenAnotherQuestionPauses: at the job's end a queued
// answer is applied only while the question it answers still pauses the run. A
// run that waits on another question takes none of it (S1899).
func TestQueuedAnswerIsDroppedWhenAnotherQuestionPauses(t *testing.T) {
	other := runrec.Pending{Kind: runrec.PendingQuestion, State: runrec.StateImplement, Role: engine.RoleImplementer, Round: 1, Question: "Which font?"}
	for _, tc := range []struct {
		name      string
		queuedFor runrec.Pending
		applied   bool
	}{{"the question it answers", *askedQuestion, true}, {"another question", other, false}} {
		t.Run(tc.name, func(t *testing.T) {
			d, _, _ := retryDaemonWith(t, runrec.StatePaused, askedQuestion, retryRunner, nil)
			m := d.runs.runs["r1"]
			m.queuedFor = tc.queuedFor
			msg := captureRunErrors(t, func() {
				d.runs.mu.Lock()
				d.applyQueuedAnswerLocked(m, RunAction{Run: "r1", Text: "1"})
				d.runs.mu.Unlock()
			})
			if got := m.engine.Snapshot().Resume != nil; got != tc.applied {
				t.Errorf("resume set %v, want %v (stderr %q)", got, tc.applied, msg)
			}
			if !tc.applied && !strings.Contains(msg, "queued answer of r1 dropped: the run now waits on another question") {
				t.Errorf("stderr %q", msg)
			}
		})
	}
}

// TestQueuedAnswerFilesInAdjWhenItIsApplied: an answer queued with an adj filing
// is filed when the run applies it, not when it is queued (S355).
func TestQueuedAnswerFilesInAdjWhenItIsApplied(t *testing.T) {
	d, store, g := busyQuestionDaemon(t)
	startBusyQuestion(t, d, store, g)
	setAnswerRegistry(t, d, true, "", nil)
	if _, err := d.ownerRunReply(context.Background(), MethodRunAnswer, RunAction{Run: "r1", Text: "1", Adj: true, By: "owner"}); err != nil {
		t.Fatal(err)
	}
	if calls := lastFake.CallsTo("adj"); len(calls) != 0 {
		t.Fatalf("adj calls while the answer is queued: %+v", calls)
	}
	g.open()
	waitState(t, store, "r1", runrec.StateAwaitingApproval)
	waitIdle(t, d, "r1")
	if calls := lastFake.CallsTo("adj"); len(calls) == 0 || calls[len(calls)-1].Args[0] != "decide" || !slices.Contains(calls[len(calls)-1].Args, "owner") {
		t.Fatalf("adj calls: %+v, want the decide of the answer by owner last", calls)
	}
}

// TestRunAnswerReadRefusedLeavesTheRunPaused: an answer whose read path the daemon
// refuses gets a refusal, and nothing is filed, queued, stored or answered: the
// run still waits for its answer. A permission answer with a read path is refused
// too, and its permission call keeps waiting (adj 1274).
func TestRunAnswerReadRefusedLeavesTheRunPaused(t *testing.T) {
	t.Run("paused", func(t *testing.T) {
		d, _, _ := retryDaemonWith(t, runrec.StatePaused, askedQuestion, retryRunner, nil)
		requireReadRefused(t, d, "r1")
	})
	t.Run("queued behind a running role", func(t *testing.T) {
		d, store, g := busyQuestionDaemon(t)
		startBusyQuestion(t, d, store, g)
		requireReadRefused(t, d, "r1")
		g.open()
		waitIdle(t, d, "r1")
	})
	t.Run("permission call", func(t *testing.T) {
		d, _, _ := retryDaemonWith(t, runrec.StatePaused, askedQuestion, retryRunner, nil)
		w := &permissionWait{seq: 1, reply: make(chan claude.Approval, 1)}
		d.runs.mu.Lock()
		d.runs.approvals = map[string]*approvalSession{"tok": {req: engine.Request{RunID: "r1"}, waiting: []*permissionWait{w}}}
		d.runs.mu.Unlock()
		sib := t.TempDir()
		_, err := d.ownerRunReply(context.Background(), MethodRunAnswer, RunAction{Run: "r1", Text: "allow", Read: []string{sib}})
		if wire := ipc.ErrorOf(err); wire == nil || wire.Code != CodeRefused || !strings.Contains(wire.Message, "permission answer") {
			t.Fatalf("permission answer with a read path: %v, want a permission refusal", err)
		}
		d.runs.mu.Lock()
		answered, delivered := w.answered, len(w.reply)
		d.runs.mu.Unlock()
		if answered || delivered != 0 {
			t.Fatalf("the permission call was answered (answered %v, %d replies)", answered, delivered)
		}
	})
}

// requireReadRefused sends an answer with a read path that the daemon refuses and
// checks that the refusal names the path, and that the run still waits for its
// answer with nothing queued, stored or recorded.
func requireReadRefused(t *testing.T, d *Daemon, id string) {
	t.Helper()
	_, err := d.ownerRunReply(context.Background(), MethodRunAnswer, RunAction{Run: id, Text: "1", Read: []string{"/etc"}})
	if wire := ipc.ErrorOf(err); wire == nil || wire.Code != CodeRefused || !strings.Contains(wire.Message, "/etc") {
		t.Fatalf("answer with a refused read path: %v, want a refusal that names it", err)
	}
	if calls := lastFake.CallsTo("adj"); len(calls) != 0 {
		t.Errorf("adj calls for a refused answer: %+v", calls)
	}
	d.runs.mu.Lock()
	m := d.runs.runs[id]
	queued := m.queuedAnswer != nil
	rec := m.engine.Snapshot()
	d.runs.mu.Unlock()
	if queued || rec.Resume != nil || rec.State != runrec.StatePaused || rec.Pending == nil || rec.Pending.Kind != runrec.PendingQuestion || answersGiven(rec, "1") != 0 {
		t.Fatalf("a refused answer changed the run: queued %v, resume %+v, state %q, questions %+v", queued, rec.Resume, rec.State, rec.Questions)
	}
}

// TestRunAnswerReadSurvivesAQueuedResume: an answer with a read path that is queued
// behind a running role gives its path to the round that starts later. A stored
// resume request keeps the path until the resumed round starts.
func TestRunAnswerReadSurvivesAQueuedResume(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	dir := filepath.Join(t.TempDir(), "sib")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	t.Run("queued behind a role", func(t *testing.T) {
		d, store, g := busyQuestionDaemon(t)
		startBusyQuestion(t, d, store, g)
		if _, err := d.ownerRunReply(ctx, MethodRunAnswer, RunAction{Run: "r1", Text: "1", Read: []string{dir + "/"}}); err != nil {
			t.Fatal(err)
		}
		d.runs.mu.Lock()
		queued := d.runs.runs["r1"].queuedAnswer
		d.runs.mu.Unlock()
		if queued == nil || !slices.Equal(queued.Read, []string{dir}) {
			t.Fatalf("queued answer %+v, want the read path", queued)
		}
		g.open()
		rec := waitState(t, store, "r1", runrec.StateAwaitingApproval)
		waitIdle(t, d, "r1")
		if q := answeredQuestion(rec, "1"); !slices.Equal(q.ReadPaths, []string{dir}) {
			t.Fatalf("the resumed round's question has read paths %q, want %q", q.ReadPaths, []string{dir})
		}
	})
	t.Run("stored resume, path gone", func(t *testing.T) {
		// A path deleted after the answer is stored is left out when the resume
		// starts, and the answer text still goes in (adj 1274).
		gone := filepath.Join(t.TempDir(), "gone")
		if err := os.MkdirAll(gone, 0o700); err != nil {
			t.Fatal(err)
		}
		d, store, _ := retryDaemonWith(t, runrec.StatePaused, askedQuestion, retryRunner, func(rec *runrec.Record) {
			rec.Questions = []runrec.Question{{Role: askedQuestion.Role, Round: askedQuestion.Round, Text: askedQuestion.Question}}
		})
		m := d.runs.runs["r1"]
		d.runs.mu.Lock()
		m.queuedFor = *askedQuestion
		d.applyQueuedAnswerLocked(m, RunAction{Run: "r1", Text: "1", Read: []string{gone}})
		if err := os.Remove(gone); err != nil {
			t.Fatal(err)
		}
		f, err := d.loadRunRegistryLocked()
		if err == nil {
			d.startResumesLocked(f)
		}
		d.runs.mu.Unlock()
		rec := waitState(t, store, "r1", runrec.StateAwaitingApproval)
		if q := answeredQuestion(rec, "1"); q.Answer != "1" || len(q.ReadPaths) != 0 {
			t.Fatalf("the resumed round's question %+v, want the answer and no read path", q)
		}
	})
	t.Run("stored resume", func(t *testing.T) {
		// The pause records its question, as a real pause does: the answer's read
		// paths go on that record.
		d, store, _ := retryDaemonWith(t, runrec.StatePaused, askedQuestion, retryRunner, func(rec *runrec.Record) {
			rec.Questions = []runrec.Question{{Role: askedQuestion.Role, Round: askedQuestion.Round, Text: askedQuestion.Question}}
		})
		m := d.runs.runs["r1"]
		d.runs.mu.Lock()
		m.queuedFor = *askedQuestion
		d.applyQueuedAnswerLocked(m, RunAction{Run: "r1", Text: "1", Read: []string{dir}})
		stored := m.engine.Snapshot().Resume
		f, err := d.loadRunRegistryLocked()
		if err == nil {
			d.startResumesLocked(f)
		}
		d.runs.mu.Unlock()
		if stored == nil || !slices.Equal(stored.Read, []string{dir}) {
			t.Fatalf("stored resume %+v, want the read path", stored)
		}
		rec := waitState(t, store, "r1", runrec.StateAwaitingApproval)
		if q := answeredQuestion(rec, "1"); !slices.Equal(q.ReadPaths, []string{dir}) {
			t.Fatalf("the resumed round's question has read paths %q, want %q", q.ReadPaths, []string{dir})
		}
	})
}

// answeredQuestion is the question of rec that got the answer text.
func answeredQuestion(rec runrec.Record, text string) runrec.Question {
	for _, q := range rec.Questions {
		if q.Answer == text {
			return q
		}
	}
	return runrec.Question{}
}

// TestStatusOfAQuestionWhileARoleRunsSaysWhenAnswered: status and show of the
// busy question run say the answer is taken once the running role ends, and say
// the answer is queued once one is queued.
func TestStatusOfAQuestionWhileARoleRunsSaysWhenAnswered(t *testing.T) {
	d, store, g := busyQuestionDaemon(t)
	startBusyQuestion(t, d, store, g)
	checkQuestionNext(t, d, "ork answer r1 TEXT once reviewer ends")
	if _, err := d.ownerRunReply(context.Background(), MethodRunAnswer, RunAction{Run: "r1", Text: "1"}); err != nil {
		t.Fatal(err)
	}
	checkQuestionNext(t, d, "answer queued; applies when reviewer ends")
	g.open()
	waitIdle(t, d, "r1")
}

func TestOwnerActionOnARelayRunIDNamesTheOrkRun(t *testing.T) {
	d, _, _ := retryDaemonWith(t, runrec.StatePaused, askedQuestion, retryRunner, func(rec *runrec.Record) { rec.RelayRun = "run-20261103-abc" })
	for _, method := range []string{"run.answer", "run.retry"} {
		_, err := d.handle(context.Background(), method, json.RawMessage(`{"run":"run-20261103-abc","text":"x"}`))
		wire := ipc.ErrorOf(err)
		if wire == nil || wire.Code != CodeNotFound || wire.Message != "no run run-20261103-abc; that is the slicer run of ork run r1" {
			t.Errorf("%s with the relay run id: %v", method, err)
		}
		_, err = d.handle(context.Background(), method, json.RawMessage(`{"run":"unknown","text":"x"}`))
		wire = ipc.ErrorOf(err)
		if wire == nil || wire.Code != CodeNotFound || wire.Message != "no run unknown" {
			t.Errorf("%s with an unknown id: %v", method, err)
		}
	}
}
