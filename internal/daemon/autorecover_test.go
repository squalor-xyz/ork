// SPDX-License-Identifier: GPL-3.0-or-later

package daemon

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/squalor-xyz/ork/internal/clitest"
	"github.com/squalor-xyz/ork/internal/engine"
	"github.com/squalor-xyz/ork/internal/registry"
	"github.com/squalor-xyz/ork/internal/runrec"
)

// The autopilot recovery step (S1618, *proposed*; adj 1070, adj 1086).

var recoverAt = time.Date(2026, 12, 8, 9, 0, 0, 0, time.UTC)

// stoppedOnExit makes the record a run that stopped because its last role
// exited with the class, on the vendor.
func stoppedOnExit(exit, vendor string) func(*runrec.Record) {
	return func(r *runrec.Record) {
		r.Reason = "implementer round 3 exited " + exit
		r.Roles = []runrec.RoleRecord{{Role: engine.RoleImplementer, Round: 3, Vendor: vendor, Model: "sonnet", Exit: exit, StartedAt: recoverAt, EndedAt: recoverAt, TreeSHA256: treeOf(stoppedDiff, stoppedNames)}}
	}
}

// pausedOn makes the record a run paused with the pending kind, after a role
// that exited with the class.
func pausedOn(kind, exit string) func(*runrec.Record) {
	return func(r *runrec.Record) {
		stoppedOnExit(exit, "claude")(r)
		r.State, r.StoppedFrom, r.Reason = runrec.StatePaused, "", ""
		r.Pending = &runrec.Pending{Kind: kind, State: runrec.StateImplement, Role: engine.RoleImplementer, Round: 3, Reason: "paused: " + kind}
	}
}

func TestRecoverKind(t *testing.T) {
	stopped := func(exit, vendor, reason string) runrec.Record {
		rec := runrec.Record{ID: "r1", State: runrec.StateStopped, StoppedFrom: runrec.StateImplement}
		stoppedOnExit(exit, vendor)(&rec)
		if reason != "" {
			rec.Reason = reason
		}
		return rec
	}
	paused := func(kind string) runrec.Record {
		rec := runrec.Record{ID: "r1"}
		pausedOn(kind, "ok")(&rec)
		return rec
	}
	vendors := engine.NewVendors(nil)
	vendors.MarkOut("codex", "rate limit", time.Now())
	vendors.MarkOut("claude", "rate limit", time.Now().Add(-3*time.Hour)) // its mark has ended
	committed := stopped("connection", "claude", "")
	committed.Commit = &runrec.Commit{SHA: "abc"}
	noRoles := stopped("connection", "claude", "")
	noRoles.Roles = nil
	setup := stopped("connection", "claude", "")
	setup.StoppedFrom = runrec.StateSetup
	finished := stopped("connection", "claude", "")
	finished.State = runrec.StateAwaitingApproval
	for _, tc := range []struct {
		name string
		rec  runrec.Record
		want string
	}{
		{"stopped on connection", stopped("connection", "claude", ""), "infra"},
		{"stopped on unclassified", stopped("unclassified", "claude", ""), "infra"},
		{"stopped on rate limit, vendor back", stopped("rate_limited", "claude", ""), "usage"},
		{"stopped on out of credits, vendor back", stopped("out_of_credits", "claude", ""), "usage"},
		{"stopped on rate limit, vendor out", stopped("rate_limited", "codex", ""), ""},
		{"stopped on out of credits, vendor out", stopped("out_of_credits", "codex", ""), ""},
		{"stopped on error", stopped("error", "claude", ""), ""},
		{"stopped on auth", stopped("auth", "claude", ""), ""},
		{"stopped by the owner", stopped("connection", "claude", "stopped by the owner: CLI stop"), ""},
		{"stopped with no role", noRoles, ""},
		{"stopped in setup", setup, ""},
		{"committed", committed, ""},
		{"awaiting approval", finished, ""},
		{"paused lost", paused(runrec.PendingLost), "infra"},
		{"paused interrupted", paused(runrec.PendingInterrupted), "infra"},
		{"paused error", paused(runrec.PendingError), "infra"},
		{"paused question", paused(runrec.PendingQuestion), ""},
		{"paused rounds", paused(runrec.PendingRounds), ""},
		{"paused budget", paused(runrec.PendingBudget), ""},
		{"paused shape", paused(runrec.PendingShape), ""},
		{"paused with no pending step", runrec.Record{ID: "r1", State: runrec.StatePaused}, ""},
	} {
		if got := recoverKind(tc.rec, vendors); got != tc.want {
			t.Errorf("%s: recoverKind = %q, want %q", tc.name, got, tc.want)
		}
	}
}

// recoverRig is a daemon with a stopped or paused run r1 of item S1 in an
// auto project. Roles of items that start with H hold their slot until the test
// ends; the others exit as exit says.
type recoverRig struct {
	*stoppedRig
	mu      sync.Mutex
	exit    engine.ExitClass // what the roles of the recovered runs exit with; empty is ok
	calls   []string         // the item worktree of each role the rig ran
	holding chan string      // the item of each holding role that began
}

// hold starts a run of the item whose role keeps its slot until the run stops,
// and returns the run's id.
func (r *recoverRig) hold(t *testing.T, item string) string {
	t.Helper()
	rec, err := r.d.startRun(context.Background(), RunParams{Project: "p", Item: item})
	if err != nil {
		t.Fatal(err)
	}
	select {
	case <-r.holding:
	case <-time.After(5 * time.Second):
		run, _ := r.store.Open(rec.ID)
		snap := run.Snapshot()
		t.Fatalf("the role of %s did not start: run %s is %s, pending %+v, reason %q", item, rec.ID, snap.State, snap.Pending, snap.Reason)
	}
	return rec.ID
}

func (r *recoverRig) run(ctx context.Context, req engine.Request) (engine.Result, error) {
	base := filepath.Base(req.Worktree)
	if strings.HasPrefix(base, "H") {
		r.holding <- base
		<-ctx.Done()
		return engine.Result{}, ctx.Err()
	}
	r.mu.Lock()
	r.calls = append(r.calls, base)
	exit := r.exit
	r.mu.Unlock()
	if exit != "" && exit != engine.ExitOK {
		return engine.Result{Exit: exit}, nil
	}
	return retryRunner(ctx, req)
}

func (r *recoverRig) ran() []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]string(nil), r.calls...)
}

func (r *recoverRig) setExit(exit engine.ExitClass) {
	r.mu.Lock()
	r.exit = exit
	r.mu.Unlock()
}

// newRecoverRig builds the rig with auto on. The registry file keeps the
// plan-parallel answer empty, so a pass starts no refill run.
func newRecoverRig(t *testing.T, change func(*runrec.Record), extra ...clitest.Route) *recoverRig {
	t.Helper()
	rig := &recoverRig{holding: make(chan string, 8)}
	extra = append(extra, clitest.Route{Tool: "slicer", Args: []string{"plan-parallel"}, Prefix: true, Stdout: `{"width":4,"waves":[]}`})
	rig.stoppedRig = stoppedDaemonIn(t, t.TempDir(), rig.run, true, stoppedDiff, change, extra...)
	autoEdit(t, rig.d, func(f *registry.File) { f.Projects[0].Auto = true })
	// A new run takes the main lock in the git common directory, which the
	// routes put at p/.git.
	if err := os.MkdirAll(filepath.Join(rig.root, "p", ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	return rig
}

// addRun copies r1 as a run with the id and item, created a minute later, on
// the same worktree, and gives it to the run manager.
func (r *recoverRig) addRun(t *testing.T, id, item string, mod ...func(*runrec.Record)) {
	t.Helper()
	first, err := r.store.Open("r1")
	if err != nil {
		t.Fatal(err)
	}
	rec := first.Snapshot()
	rec.ID, rec.Item = id, item
	rec.CreatedAt = rec.CreatedAt.Add(time.Minute)
	for _, m := range mod {
		m(&rec)
	}
	run, err := r.store.Create(rec)
	if err != nil {
		t.Fatal(err)
	}
	r.d.runs.runs[id] = &managedRun{engine: engine.Load(r.d.runDeps(r.p), r.p, run)}
}

// restart starts a second daemon on the same state, as a daemon restart does:
// it loads the runs through recoverRuns, which leaves out the final ones.
func (r *recoverRig) restart(t *testing.T) (*Daemon, registry.Project) {
	t.Helper()
	d2 := New(r.d.cfg)
	t.Cleanup(d2.closeRuns)
	if err := d2.recoverRuns(context.Background()); err != nil {
		t.Fatal(err)
	}
	proj, err := d2.registered("p")
	if err != nil {
		t.Fatal(err)
	}
	return d2, proj
}

// recover runs the recovery step for the project.
func (r *recoverRig) recover(t *testing.T) []string {
	t.Helper()
	proj, err := r.d.registered("p")
	if err != nil {
		t.Fatal(err)
	}
	retried, err := r.d.autoRecover(context.Background(), proj)
	if err != nil {
		t.Fatalf("autoRecover: %v", err)
	}
	return retried
}

// state is the stored state of the run, with the reason it carries for a stop.
func (r *recoverRig) state(t *testing.T, id string) string {
	t.Helper()
	run, err := r.store.Open(id)
	if err != nil {
		t.Fatal(err)
	}
	rec := run.Snapshot()
	if rec.State == runrec.StateStopped && rec.Reason != "" {
		t.Logf("run %s stopped: %s", id, rec.Reason)
	}
	return rec.State
}

// retriedFile is the ids the daemon stored as retried.
func retriedFile(t *testing.T, d *Daemon) []string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(d.cfg.Paths.Dir, "auto-retried.json"))
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		t.Fatal(err)
	}
	var ids []string
	if err := json.Unmarshal(b, &ids); err != nil {
		t.Fatal(err)
	}
	return ids
}

func TestAutoRecoverRetriesAnInfraStopOnce(t *testing.T) {
	// A second connection exit pauses the run on kind error, and a second
	// unclassified exit stops it. Both are infra kinds, and neither is
	// retried again.
	for _, tc := range []struct {
		name string
		exit engine.ExitClass
		want string
	}{
		{"connection", engine.ExitConnection, runrec.StatePaused},
		{"unclassified", engine.ExitUnclassified, runrec.StateStopped},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rig := newRecoverRig(t, stoppedOnExit(string(tc.exit), "claude"))
			rig.setExit(tc.exit)
			autoRecoverOnce(t, rig, tc.want)
		})
	}
}

// A restart drops every stopped run from the manager, so the pass reads them
// from the store: a run stopped before the restart is retried after it.
func TestAutoRecoverRetriesAStoppedRunAfterARestart(t *testing.T) {
	for _, exit := range []string{"connection", "rate_limited"} {
		t.Run(exit, func(t *testing.T) {
			rig := newRecoverRig(t, stoppedOnExit(exit, "claude"))
			d2, proj := rig.restart(t)
			if d2.runs.runs["r1"] != nil {
				t.Fatal("recoverRuns loaded a stopped run: the restart does not match a real one")
			}
			got, err := d2.autoRecover(context.Background(), proj)
			if err != nil || !reflect.DeepEqual(got, []string{"r1"}) {
				t.Fatalf("after a restart: retried %v, err %v; want [r1]", got, err)
			}
			waitIdle(t, d2, "r1")
			if got := rig.state(t, "r1"); got != runrec.StateAwaitingApproval {
				t.Errorf("run is %s after the retry, want awaiting_approval", got)
			}
			if got := retriedFile(t, d2); !reflect.DeepEqual(got, []string{"r1"}) {
				t.Errorf("retried file = %v, want [r1]", got)
			}
		})
	}
}

// ork retry of a run whose resume waits for a slot is refused, so the pass
// leaves such a run alone and keeps its one retry.
func TestAutoRecoverLeavesAWaitingResume(t *testing.T) {
	rig := newRecoverRig(t, pausedOn(runrec.PendingError, "ok"))
	if err := rig.d.runs.runs["r1"].engine.SetResume(runrec.ResumeRequest{Method: runrec.ResumeRetry}); err != nil {
		t.Fatal(err)
	}
	if got, err := rig.d.autoRecover(context.Background(), mustProject(t, rig.d)); err != nil || len(got) != 0 {
		t.Fatalf("retried %v, err %v; want nothing and no error", got, err)
	}
	if got := retriedFile(t, rig.d); len(got) != 0 {
		t.Errorf("a skipped run was recorded as retried: %v", got)
	}
}

// A stopped run that ork retry would refuse is left alone and keeps its retry:
// one the owner dismissed, one whose worktree is gone, and one whose item has
// another unfinished run.
func TestAutoRecoverLeavesWhatRetryRefuses(t *testing.T) {
	t.Run("dismissed", func(t *testing.T) {
		rig := newRecoverRig(t, func(r *runrec.Record) {
			stoppedOnExit("connection", "claude")(r)
			r.DismissedAt = recoverAt
		})
		rig.expectNoRetry(t)
	})
	t.Run("no worktree", func(t *testing.T) {
		rig := newRecoverRig(t, func(r *runrec.Record) {
			stoppedOnExit("connection", "claude")(r)
			r.Worktree = filepath.Join(r.Worktree, "gone")
		})
		rig.expectNoRetry(t)
	})
	t.Run("another unfinished run of the item", func(t *testing.T) {
		rig := newRecoverRig(t, stoppedOnExit("connection", "claude"))
		// r2 is an unfinished run of the item on another worktree, so r1 is not
		// superseded by it.
		rig.addRun(t, "r2", "S1", func(r *runrec.Record) {
			r.State, r.StoppedFrom, r.Reason, r.Pending = runrec.StatePaused, "", "", &runrec.Pending{Kind: runrec.PendingQuestion, State: runrec.StateImplement}
			r.Worktree = filepath.Join(rig.W, "other")
		})
		rig.expectNoRetry(t)
	})
}

// expectNoRetry runs a pass and wants nothing retried, no error and no record.
func (r *recoverRig) expectNoRetry(t *testing.T) {
	t.Helper()
	if got, err := r.d.autoRecover(context.Background(), mustProject(t, r.d)); err != nil || len(got) != 0 {
		t.Fatalf("retried %v, err %v; want nothing and no error", got, err)
	}
	if got := retriedFile(t, r.d); len(got) != 0 {
		t.Errorf("a skipped run was recorded as retried: %v", got)
	}
}

func mustProject(t *testing.T, d *Daemon) registry.Project {
	t.Helper()
	proj, err := d.registered("p")
	if err != nil {
		t.Fatal(err)
	}
	return proj
}

func autoRecoverOnce(t *testing.T, rig *recoverRig, wantState string) {
	t.Helper()
	if got := rig.recover(t); !reflect.DeepEqual(got, []string{"r1"}) {
		t.Fatalf("first pass retried %v, want [r1]", got)
	}
	waitIdle(t, rig.d, "r1")
	if calls := rig.ran(); len(calls) == 0 {
		t.Fatal("the retry ran no role")
	}
	// The run ends the same way again: the one retry is spent.
	if got := rig.state(t, "r1"); got != wantState {
		t.Fatalf("after the retry the run is %s, want %s", got, wantState)
	}
	ran := len(rig.ran())
	if got := rig.recover(t); len(got) != 0 {
		t.Errorf("second pass retried %v, want nothing", got)
	}
	if got := len(rig.ran()); got != ran {
		t.Errorf("second pass ran %d roles more", got-ran)
	}
	if got := retriedFile(t, rig.d); !reflect.DeepEqual(got, []string{"r1"}) {
		t.Errorf("retried file = %v, want [r1]", got)
	}

	// A new daemon on the same state reads the file and does not retry again.
	d2, proj := rig.restart(t)
	if got, err := d2.autoRecover(context.Background(), proj); err != nil || len(got) != 0 {
		t.Errorf("after a restart: retried %v, err %v; want nothing", got, err)
	}
	if got := len(rig.ran()); got != ran {
		t.Errorf("the new daemon ran %d roles more", got-ran)
	}
}

func TestAutoRecoverWaitsForTheVendorMark(t *testing.T) {
	rig := newRecoverRig(t, stoppedOnExit("rate_limited", "claude"))
	rig.d.runs.deps.Vendors.MarkOut("claude", "rate limit", time.Now())

	if got := rig.recover(t); len(got) != 0 {
		t.Fatalf("while the vendor is out, retried %v", got)
	}
	if got := rig.state(t, "r1"); got != runrec.StateStopped {
		t.Fatalf("run is %s, want stopped", got)
	}
	// The mark ends.
	rig.d.runs.deps.Vendors.Back("claude")
	if got := rig.recover(t); !reflect.DeepEqual(got, []string{"r1"}) {
		t.Fatalf("after the mark ended, retried %v, want [r1]", got)
	}
	waitIdle(t, rig.d, "r1")
	if got := rig.state(t, "r1"); got != runrec.StateAwaitingApproval {
		t.Errorf("run is %s after the retry, want awaiting_approval", got)
	}
}

func TestAutoRecoverResumesAnErrorPause(t *testing.T) {
	rig := newRecoverRig(t, pausedOn(runrec.PendingError, "ok"))

	if got := rig.recover(t); !reflect.DeepEqual(got, []string{"r1"}) {
		t.Fatalf("retried %v, want [r1]", got)
	}
	waitIdle(t, rig.d, "r1")
	if got := rig.state(t, "r1"); got != runrec.StateAwaitingApproval {
		t.Errorf("run is %s after the retry, want awaiting_approval (the path of ork retry)", got)
	}
	if got := retriedFile(t, rig.d); !reflect.DeepEqual(got, []string{"r1"}) {
		t.Errorf("retried file = %v, want [r1]", got)
	}
}

func TestAutoRecoverRespectsTheCaps(t *testing.T) {
	t.Run("cloud", func(t *testing.T) {
		rig := newRecoverRig(t, stoppedOnExit("connection", "claude"))
		autoEdit(t, rig.d, func(f *registry.File) { f.GlobalCap = 1 })
		holder := rig.hold(t, "H1")

		if got := rig.recover(t); len(got) != 0 {
			t.Fatalf("with the cloud pool full, retried %v", got)
		}
		if got := rig.state(t, "r1"); got != runrec.StateStopped {
			t.Fatalf("run is %s, want stopped", got)
		}
		if got := retriedFile(t, rig.d); len(got) != 0 {
			t.Errorf("a skipped retry was recorded: %v", got)
		}
		// The slot frees: the run kept its one retry and gets it now.
		request(t, rig.d, "run.stop", `{"run":"`+holder+`"}`)
		if got := rig.recover(t); !reflect.DeepEqual(got, []string{"r1"}) {
			t.Errorf("with a free slot, retried %v, want [r1]", got)
		}
		waitIdle(t, rig.d, "r1")
	})
	t.Run("one free slot for two stopped runs", func(t *testing.T) {
		rig := newRecoverRig(t, stoppedOnExit("connection", "claude"))
		autoEdit(t, rig.d, func(f *registry.File) { f.GlobalCap = 2 })
		holder := rig.hold(t, "H1")
		// r2 is a second stopped run of another item, created later.
		rig.addRun(t, "r2", "S2")

		if got := rig.recover(t); !reflect.DeepEqual(got, []string{"r1"}) {
			t.Fatalf("with one free slot, retried %v, want [r1] only", got)
		}
		if got := retriedFile(t, rig.d); !reflect.DeepEqual(got, []string{"r1"}) {
			t.Errorf("retried file = %v, want [r1]", got)
		}
		waitIdle(t, rig.d, "r1")
		request(t, rig.d, "run.stop", `{"run":"`+holder+`"}`)
	})
	t.Run("local", func(t *testing.T) {
		rig := newRecoverRig(t, func(r *runrec.Record) {
			stoppedOnExit("connection", "claude-local")(r)
			r.Lineup[engine.RoleImplementer] = []runrec.LineupEntry{{Vendor: "claude-local", Model: "qwen", Effort: "medium"}}
		})
		for range engine.LocalSlotCap {
			release, ok := rig.d.runs.deps.Vendors.TryAcquire("claude-local")
			if !ok {
				t.Fatal("no local slot to hold")
			}
			t.Cleanup(release)
		}
		if got := rig.recover(t); len(got) != 0 {
			t.Fatalf("with the local pool full, retried %v", got)
		}
		if got := rig.state(t, "r1"); got != runrec.StateStopped {
			t.Fatalf("run is %s, want stopped", got)
		}
	})
}

func TestAutoRecoverSkipsASupersededRun(t *testing.T) {
	rig := newRecoverRig(t, stoppedOnExit("connection", "claude"))
	rig.addRun(t, "r2", "S1") // a newer run of the same item and worktree
	if got := rig.recover(t); !reflect.DeepEqual(got, []string{"r2"}) {
		t.Fatalf("retried %v, want [r2] only: r1 is superseded", got)
	}
	waitIdle(t, rig.d, "r2")
	if got := retriedFile(t, rig.d); !reflect.DeepEqual(got, []string{"r2"}) {
		t.Errorf("retried file = %v, want [r2]", got)
	}
}

func TestAutoRecoverLeavesOwnerStopsAndAutoOffProjects(t *testing.T) {
	t.Run("owner stop", func(t *testing.T) {
		rig := newRecoverRig(t, pausedOn(runrec.PendingError, "connection"))
		request(t, rig.d, "run.stop", `{"run":"r1"}`)
		if got := rig.state(t, "r1"); got != runrec.StateStopped {
			t.Fatalf("run is %s after ork stop", got)
		}
		if got := rig.recover(t); len(got) != 0 {
			t.Errorf("retried %v, want nothing", got)
		}
		if got := rig.state(t, "r1"); got != runrec.StateStopped || len(rig.ran()) != 0 {
			t.Errorf("run is %s after the pass, roles run %v", got, rig.ran())
		}
	})
	t.Run("auto off", func(t *testing.T) {
		rig := newRecoverRig(t, stoppedOnExit("connection", "claude"))
		autoEdit(t, rig.d, func(f *registry.File) { f.Projects[0].Auto = false })
		rig.d.autoPass(context.Background())
		if got := rig.state(t, "r1"); got != runrec.StateStopped || len(rig.ran()) != 0 {
			t.Errorf("run is %s after the pass, roles run %v", got, rig.ran())
		}
	})
}

func TestAutoPassRecordsTheRetriedRuns(t *testing.T) {
	rig := newRecoverRig(t, stoppedOnExit("connection", "claude"))

	rig.d.autoPass(context.Background())
	waitIdle(t, rig.d, "r1")

	report := autoReport(t, rig.d)
	if len(report.Projects) != 1 || !reflect.DeepEqual(report.Projects[0].Retried, []string{"r1"}) {
		t.Fatalf("status = %+v, want retried [r1]", report.Projects)
	}
	// The next pass has nothing to retry, and the list is that pass's.
	rig.d.autoPass(context.Background())
	if report = autoReport(t, rig.d); len(report.Projects[0].Retried) != 0 {
		t.Errorf("second pass status retried %v, want none", report.Projects[0].Retried)
	}
}
