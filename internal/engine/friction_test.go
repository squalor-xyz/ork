// SPDX-License-Identifier: GPL-3.0-or-later

package engine

import (
	"context"
	"fmt"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/squalor-xyz/ork/internal/adjcli"
	"github.com/squalor-xyz/ork/internal/clitest"
	"github.com/squalor-xyz/ork/internal/feedbackinbox"
	"github.com/squalor-xyz/ork/internal/registry"
	"github.com/squalor-xyz/ork/internal/runrec"
)

func onlyFriction(t *testing.T, rec runrec.Record, kind string) runrec.FrictionEvent {
	t.Helper()
	if len(rec.Friction) != 1 || rec.Friction[0].Kind != kind {
		t.Fatalf("friction %+v, want one %s event", rec.Friction, kind)
	}
	return rec.Friction[0]
}

// The recording tests: each source of an event writes it to the run's record
// where it happens (S727, adj 772).

func TestLandConflictPauseRecordsAnOpenMergeConflictEvent(t *testing.T) {
	env := mixedConflict(t)
	env.approve()
	rec := requireConflictPause(t, env)
	ev := onlyFriction(t, rec, FrictionMergeConflict)
	if !ev.Open || ev.Seconds != 0 || ev.At.IsZero() {
		t.Errorf("event %+v, want an open event with a start time and 0 seconds", ev)
	}
}

func TestLandStopOnDirtyFilesRecordsAnOpenStrayTrackingEvent(t *testing.T) {
	for name, setup := range map[string]func(env *landEnv){
		"another item's tracking file": func(env *landEnv) {
			path := ".slicer/render/slices/S9.md"
			env.moveBase(path, "base\n")
			gitRun(t, env.W, "merge", "--ff-only", "main")
			writeFile(t, filepath.Join(env.W, path), "slice\n")
			writeFile(t, filepath.Join(env.P, path), "owner\n")
		},
		"a dirty file the slice changes": func(env *landEnv) {
			env.moveBase("shared.txt", "base\n")
			gitRun(t, env.W, "merge", "--ff-only", "main")
			writeFile(t, filepath.Join(env.W, "shared.txt"), "slice\n")
			writeFile(t, filepath.Join(env.P, "shared.txt"), "owner\n")
		},
	} {
		t.Run(name, func(t *testing.T) {
			env := newLandEnv(t)
			if err := env.run.Update(func(r *runrec.Record) { r.Item = "S5" }); err != nil {
				t.Fatal(err)
			}
			setup(env)
			env.approve()
			rec := requireState(t, env.e, runrec.StatePaused)
			if !strings.HasPrefix(rec.Reason, "landing stopped:") {
				t.Fatalf("reason %q", rec.Reason)
			}
			if ev := onlyFriction(t, rec, FrictionStrayTracking); !ev.Open || ev.Seconds != 0 {
				t.Errorf("event %+v, want an open event", ev)
			}
		})
	}
}

func TestLandPauseThatIsNeitherConflictNorStrayRecordsNothing(t *testing.T) {
	env := newLandEnv(t, func(p *registry.Project) { p.ContractProbe = "probe relay" })
	env.e.d.Check = func(context.Context, string, string, time.Duration) (CheckOutput, error) {
		return CheckOutput{OK: true, Output: "Contract: relay v14\n"}, nil
	}
	env.approve()
	if rec := env.run.Snapshot(); rec.State != runrec.StatePaused || len(rec.Friction) != 0 {
		t.Errorf("state %s friction %+v, want a pause with no friction event", rec.State, rec.Friction)
	}
}

func frictionAskHarness(t *testing.T, adj bool, check string) *harness {
	t.Helper()
	h := newHarness(t, func(o *harnessOpts) {
		o.project = func(p *registry.Project) { p.Name, p.Adj = "ork", adj }
		o.routes = append(o.routes,
			clitest.Route{Tool: "adj", Args: []string{"contract", "--json"}, Prefix: true, Stdout: `{"contract":"adj-json v1","version":1,"pinned":null}`},
			clitest.Route{Tool: "adj", Args: []string{"check"}, Prefix: true, Stdout: check},
			clitest.Route{Tool: "adj", Args: []string{"ask"}, Prefix: true, Stdout: "12\n"},
		)
	})
	h.deps.Adj = adjcli.Client{Bin: h.fake.Bin("adj")}
	return h
}

func repeatedMergeConflicts() FrictionReport {
	return FoldFriction([]FrictionEvent{
		fev(FrictionMergeConflict, "run-a", "2026-11-30T01:00:00Z", 60),
		fev(FrictionMergeConflict, "run-b", "2026-11-30T02:00:00Z", 60),
	})
}

// A draft is staged in the inbox once per key, and no adj ask is made (S727;
// adj 773; S2098). A key that adj holds is not staged: its result names the
// record. The state reads staged, then dropped after a drop.
func TestStageFrictionDraftsStagesOnePerKey(t *testing.T) {
	drafts := repeatedMergeConflicts().Drafts
	t.Run("one staged entry, and a drop sticks", func(t *testing.T) {
		h := frictionAskHarness(t, true, `{}`)
		h.deps.Inbox = feedbackinbox.New(t.TempDir())
		for range 2 {
			res := StageFrictionDrafts(context.Background(), h.deps, h.proj, drafts)
			if len(res) != 1 || res[0].Err != nil || !res[0].Staged || res[0].Key != drafts[0].Key {
				t.Fatalf("results %+v, want the draft staged", res)
			}
		}
		if list, err := h.deps.Inbox.List(); err != nil || len(list) != 1 || len(list[0].Sources) != 1 {
			t.Fatalf("inbox %+v, %v: want one entry with one source", list, err)
		}
		if n := len(h.calls("adj", "ask")); n != 0 {
			t.Errorf("%d adj ask calls, want none", n)
		}
		out, err := AnnotateFrictionDrafts(context.Background(), h.deps, h.proj.Name, h.proj, true, drafts)
		if err != nil || out[0].State != "staged" || out[0].Where != "ork feedback inbox" {
			t.Fatalf("annotate %+v, %v: want staged", out, err)
		}
		if err := h.deps.Inbox.Drop(drafts[0].Key); err != nil {
			t.Fatal(err)
		}
		out, err = AnnotateFrictionDrafts(context.Background(), h.deps, h.proj.Name, h.proj, true, drafts)
		if err != nil || out[0].State != "dropped" {
			t.Fatalf("annotate %+v, %v: want dropped after a drop", out, err)
		}
	})
	t.Run("a key adj holds is not staged", func(t *testing.T) {
		key := ToolFeedbackAskKey(drafts[0].Key)
		h := frictionAnnotateHarness(t, true, adjList(t, adjcli.Record{ID: 9, Key: key, Status: "closed"}))
		h.deps.Inbox = feedbackinbox.New(t.TempDir())
		res := StageFrictionDrafts(context.Background(), h.deps, h.proj, drafts)
		if len(res) != 1 || res[0].Err != nil || res[0].Staged || res[0].Asked != 9 {
			t.Fatalf("results %+v, want adj record 9 and nothing staged", res)
		}
		if list, err := h.deps.Inbox.List(); err != nil || len(list) != 0 {
			t.Errorf("inbox %+v, %v: want nothing staged", list, err)
		}
	})
}

func TestFrictionDraftStateMapsTheAdjRecord(t *testing.T) {
	cases := []struct {
		name string
		rec  *adjcli.Record
		want string
	}{
		{name: "nil", want: "not asked"},
		{name: "open", rec: &adjcli.Record{Status: "open"}, want: "open"},
		{name: "file", rec: &adjcli.Record{Status: "decided", Decision: "file"}, want: "filed"},
		{name: "drop", rec: &adjcli.Record{Status: "decided", Decision: "drop"}, want: "dropped"},
		{name: "other decision", rec: &adjcli.Record{Status: "decided", Decision: "later"}, want: "decided"},
		{name: "closed", rec: &adjcli.Record{Status: "closed"}, want: "closed"},
		{name: "other status", rec: &adjcli.Record{Status: "parked"}, want: "parked"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := FrictionDraftState(c.rec); got != c.want {
				t.Errorf("FrictionDraftState(%+v) = %q, want %q", c.rec, got, c.want)
			}
		})
	}
}

// adjRecordJSON is one adj check reply whose single record has this key.
func adjRecordJSON(group, key, status, decision string) string {
	rec := fmt.Sprintf(`{"id":4,"key":%q,"status":%q`, key, status)
	if decision != "" {
		rec += fmt.Sprintf(`,"decision":%q`, decision)
	}
	return fmt.Sprintf("{%q:[%s]}", group, rec+"}")
}

// frictionAnnotateHarness is frictionAskHarness with the adj check route the
// caller builds, so a test can sequence one reply per draft.
func frictionAnnotateHarness(t *testing.T, adj bool, check clitest.Route) *harness {
	t.Helper()
	check.Tool = "adj"
	if len(check.Args) == 0 {
		check.Args = []string{"check"}
		check.Prefix = true
	}
	h := newHarness(t, func(o *harnessOpts) {
		o.project = func(p *registry.Project) { p.Name, p.Adj = "ork", adj }
		o.routes = append(o.routes,
			clitest.Route{Tool: "adj", Args: []string{"contract", "--json"}, Prefix: true, Stdout: `{"contract":"adj-json v1","version":1,"pinned":null}`},
			check,
			clitest.Route{Tool: "adj", Args: []string{"ask"}, Prefix: true, Stdout: "12\n"},
		)
	})
	h.deps.Adj = adjcli.Client{Bin: h.fake.Bin("adj")}
	return h
}

func keyedDrafts(n int) []FrictionDraft {
	base := repeatedMergeConflicts().Drafts[0]
	out := make([]FrictionDraft, n)
	for i := range out {
		out[i] = base
		out[i].Key = fmt.Sprintf("%s-%d", base.Key, i)
	}
	return out
}

func TestAnnotateFrictionDraftsReadsTheAskKey(t *testing.T) {
	t.Run("each record", func(t *testing.T) {
		drafts := keyedDrafts(6)
		asks := make([]string, len(drafts))
		replies := make([]clitest.Reply, len(drafts))
		for i := range drafts {
			asks[i] = ToolFeedbackAskKey(drafts[i].Key)
		}
		replies[0] = clitest.Reply{Stdout: adjRecordJSON("open", asks[0], "open", "")}
		replies[1] = clitest.Reply{Stdout: adjRecordJSON("decided", asks[1], "decided", "file")}
		replies[2] = clitest.Reply{Stdout: adjRecordJSON("decided", asks[2], "decided", "drop")}
		replies[3] = clitest.Reply{Stdout: adjRecordJSON("closed", asks[3], "closed", "")}
		replies[4] = clitest.Reply{Stdout: `{}`}
		replies[5] = clitest.Reply{Stdout: adjRecordJSON("decided", asks[5], "decided", "later")}
		h := frictionAnnotateHarness(t, true, clitest.Route{Seq: replies})
		in := append([]FrictionDraft(nil), drafts...)
		out, err := AnnotateFrictionDrafts(context.Background(), h.deps, h.proj.Name, h.proj, true, drafts)
		if err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(drafts, in) {
			t.Fatalf("input drafts changed: %+v", drafts)
		}
		wantWhere := []string{
			fmt.Sprintf("Needs you in ork status, adj inbox --root %s, key %s", h.proj.Path, asks[0]),
			"", "", "",
			"the daemon stages this when a friction event next changes",
			"",
		}
		wantState := []string{"open", "filed", "dropped", "closed", "not staged", "decided"}
		if len(out) != len(drafts) {
			t.Fatalf("drafts %d, want %d", len(out), len(drafts))
		}
		for i := range out {
			if out[i].State != wantState[i] || out[i].Where != wantWhere[i] || out[i].Key != drafts[i].Key {
				t.Errorf("draft %d state %q where %q key %q, want state %q where %q", i, out[i].State, out[i].Where, out[i].Key, wantState[i], wantWhere[i])
			}
		}
		checks := h.calls("adj", "check")
		if len(checks) != len(drafts) || len(h.calls("adj", "ask")) != 0 {
			t.Fatalf("adj check %d ask %d, want one check per draft and no ask", len(checks), len(h.calls("adj", "ask")))
		}
		for i, c := range checks {
			if c[1] != asks[i] || !slicesHas(c, h.proj.Path) {
				t.Errorf("check %d %q, want key %s at %s", i, c, asks[i], h.proj.Path)
			}
		}
	})
	t.Run("tool project", func(t *testing.T) {
		drafts := keyedDrafts(1)
		ask := ToolFeedbackAskKey(drafts[0].Key)
		drafts[0].Tool = "slicer"
		h := frictionAnnotateHarness(t, true, clitest.Route{Stdout: adjRecordJSON("open", ask, "open", "")})
		other := registry.Project{Name: "slicer", Path: filepath.Join(h.P, "slicer"), Adj: true}
		h.deps.Project = registeredProjects(h.proj, other)
		out, err := AnnotateFrictionDrafts(context.Background(), h.deps, h.proj.Name, h.proj, true, drafts)
		if err != nil {
			t.Fatal(err)
		}
		want := fmt.Sprintf("Needs you in ork status, adj inbox --root %s, key %s", other.Path, ask)
		if len(out) != 1 || out[0].State != "open" || out[0].Where != want {
			t.Fatalf("draft %+v, want open where %q", out, want)
		}
		checks := h.calls("adj", "check")
		if len(checks) != 1 || checks[0][1] != ask || !slicesHas(checks[0], other.Path) || len(h.calls("adj", "ask")) != 0 {
			t.Fatalf("check %q ask %d, want key %s at %s and no ask", checks, len(h.calls("adj", "ask")), ask, other.Path)
		}
	})
	t.Run("adj off", func(t *testing.T) {
		drafts := keyedDrafts(1)
		h := frictionAnnotateHarness(t, false, clitest.Route{Stdout: `{}`})
		out, err := AnnotateFrictionDrafts(context.Background(), h.deps, h.proj.Name, h.proj, true, drafts)
		if err != nil || len(out) != 1 || out[0].State != "not staged" || out[0].Where != "the daemon stages this when a friction event next changes" {
			t.Fatalf("err %v draft %+v", err, out)
		}
		if n := len(h.calls("adj")); n != 0 {
			t.Fatalf("adj calls %d, want none", n)
		}
	})
	t.Run("no project and tool is not registered", func(t *testing.T) {
		drafts := keyedDrafts(1)
		drafts[0].Tool = "Ork"
		h := frictionAnnotateHarness(t, true, clitest.Route{Stdout: `{}`})
		h.deps.Project = nil
		out, err := AnnotateFrictionDrafts(context.Background(), h.deps, "", registry.Project{}, false, drafts)
		if err != nil || len(out) != 1 || out[0].State != "not staged" || out[0].Where != "no registered project named ork" {
			t.Fatalf("err %v draft %+v", err, out)
		}
		if n := len(h.calls("adj")); n != 0 {
			t.Fatalf("adj calls %d, want none", n)
		}
	})
	t.Run("no project uses the registered tool", func(t *testing.T) {
		drafts := keyedDrafts(1)
		ask := ToolFeedbackAskKey(drafts[0].Key)
		h := frictionAnnotateHarness(t, true, clitest.Route{Stdout: adjRecordJSON("open", ask, "open", "")})
		tool := registry.Project{Name: "ork", Path: filepath.Join(h.P, "named-ork"), Adj: true}
		h.deps.Project = registeredProjects(tool)
		out, err := AnnotateFrictionDrafts(context.Background(), h.deps, "", registry.Project{}, false, drafts)
		if err != nil {
			t.Fatal(err)
		}
		want := fmt.Sprintf("Needs you in ork status, adj inbox --root %s, key %s", tool.Path, ask)
		if len(out) != 1 || out[0].State != "open" || out[0].Where != want {
			t.Fatalf("draft %+v, want %q", out, want)
		}
		checks := h.calls("adj", "check")
		if len(checks) != 1 || !slicesHas(checks[0], tool.Path) || len(h.calls("adj", "ask")) != 0 {
			t.Fatalf("check %q ask %d", checks, len(h.calls("adj", "ask")))
		}
	})
	t.Run("project is not registered", func(t *testing.T) {
		drafts := keyedDrafts(1)
		h := frictionAnnotateHarness(t, true, clitest.Route{Stdout: `{}`})
		h.deps.Project = func(string) (registry.Project, bool) {
			t.Errorf("lookup")
			return registry.Project{}, false
		}
		out, err := AnnotateFrictionDrafts(context.Background(), h.deps, "missing", registry.Project{}, false, drafts)
		if err != nil || len(out) != 1 || out[0].State != "not staged" || out[0].Where != "no registered project named missing" {
			t.Fatalf("err %v draft %+v", err, out)
		}
		if n := len(h.calls("adj")); n != 0 {
			t.Fatalf("adj calls %d, want none", n)
		}
	})
	t.Run("check fails", func(t *testing.T) {
		drafts := keyedDrafts(2)
		h := frictionAnnotateHarness(t, true, clitest.Route{Seq: []clitest.Reply{{Exit: 2, Stderr: "adj broke"}, {Stdout: `{}`}}})
		out, err := AnnotateFrictionDrafts(context.Background(), h.deps, h.proj.Name, h.proj, true, drafts)
		if err == nil || !strings.Contains(err.Error(), "adj broke") || out != nil {
			t.Fatalf("err %v out %+v, want the check error and no drafts", err, out)
		}
		if len(h.calls("adj", "check")) != 1 || len(h.calls("adj", "ask")) != 0 {
			t.Fatalf("check %d ask %d, want the first check only", len(h.calls("adj", "check")), len(h.calls("adj", "ask")))
		}
	})
	t.Run("no drafts", func(t *testing.T) {
		h := frictionAnnotateHarness(t, true, clitest.Route{Stdout: `{}`})
		h.deps.Project = func(string) (registry.Project, bool) {
			t.Errorf("lookup")
			return registry.Project{}, false
		}
		out, err := AnnotateFrictionDrafts(context.Background(), h.deps, h.proj.Name, h.proj, true, nil)
		if err != nil || len(out) != 0 {
			t.Fatalf("err %v out %+v", err, out)
		}
		if n := len(h.calls("adj")); n != 0 {
			t.Fatalf("adj calls %d, want none", n)
		}
	})
}

func slicesHas(args []string, want string) bool {
	for _, a := range args {
		if a == want {
			return true
		}
	}
	return false
}

// The rebuild wait starts when a role start first waits at the hold, not when
// the daemon exits (reviewer finding, S727): the minutes are the drain time.
func heldRoleStart(t *testing.T) (env *landEnv, hold *Hold, advance func(time.Duration), start func(ctx context.Context) chan error) {
	t.Helper()
	env = newLandEnv(t)
	var mu sync.Mutex
	now := time.Date(2026, 11, 30, 10, 0, 0, 0, time.UTC)
	env.e.d.Now = func() time.Time { mu.Lock(); defer mu.Unlock(); return now }
	advance = func(d time.Duration) { mu.Lock(); now = now.Add(d); mu.Unlock() }
	hold = NewHold(nil)
	env.e.d.Hold = hold
	hold.Set(true)
	start = func(ctx context.Context) chan error {
		done := make(chan error, 1)
		go func() { done <- env.e.waitForHold(ctx) }()
		deadline := time.Now().Add(5 * time.Second)
		for !env.e.WaitsForHold() {
			if time.Now().After(deadline) {
				t.Fatal("the role start never waited at the hold")
			}
			time.Sleep(time.Millisecond)
		}
		return done
	}
	return env, hold, advance, start
}

func TestHeldRoleStartRecordsTheRebuildWaitFromTheHoldToTheRelease(t *testing.T) {
	env, hold, advance, start := heldRoleStart(t)
	done := start(context.Background())
	ev := onlyFriction(t, env.run.Snapshot(), FrictionRebuildWait)
	if !ev.Open || ev.Seconds != 0 || !ev.At.Equal(time.Date(2026, 11, 30, 10, 0, 0, 0, time.UTC)) {
		t.Fatalf("while held: %+v, want an open event that began when the start first waited", ev)
	}
	advance(8 * time.Minute) // the drain: other runs' roles finish
	hold.Set(false)          // a failed rebuild releases the hold
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	ev = onlyFriction(t, env.run.Snapshot(), FrictionRebuildWait)
	if ev.Open || ev.Seconds != 480 {
		t.Errorf("after the release: %+v, want a closed event of 480 seconds", ev)
	}
}

// Two starts of one run (the parts of a split) waiting at the hold are one wait.
func TestTwoHeldRoleStartsRecordOneRebuildWait(t *testing.T) {
	env, hold, advance, start := heldRoleStart(t)
	first := start(context.Background())
	second := make(chan error, 1)
	go func() { second <- env.e.waitForHold(context.Background()) }()
	deadline := time.Now().Add(5 * time.Second)
	for {
		env.e.holdWait.mu.Lock()
		n := env.e.holdWait.n
		env.e.holdWait.mu.Unlock()
		if n == 2 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("the second start never waited")
		}
		time.Sleep(time.Millisecond)
	}
	advance(2 * time.Minute)
	hold.Set(false)
	<-first
	<-second
	if ev := onlyFriction(t, env.run.Snapshot(), FrictionRebuildWait); ev.Open || ev.Seconds != 120 {
		t.Errorf("%+v, want one closed event of 120 seconds", ev)
	}
}

// A wait that ends because the run or the daemon ends stays open: the
// successor daemon closes it when it resumes the run.
func TestHeldRoleStartCancelledKeepsTheRebuildWaitOpen(t *testing.T) {
	env, _, advance, start := heldRoleStart(t)
	ctx, cancel := context.WithCancel(context.Background())
	done := start(ctx)
	advance(3 * time.Minute)
	cancel()
	if err := <-done; err == nil {
		t.Fatal("a cancelled wait returned nil")
	}
	if ev := onlyFriction(t, env.run.Snapshot(), FrictionRebuildWait); !ev.Open || ev.Seconds != 0 {
		t.Errorf("%+v, want the event still open", ev)
	}
}

// MarkRebuildResume only marks the run: the event is already open.
func TestMarkRebuildResumeOnlySetsTheMarker(t *testing.T) {
	env := newLandEnv(t)
	if err := env.e.MarkRebuildResume(); err != nil {
		t.Fatal(err)
	}
	if rec := env.run.Snapshot(); !rec.RebuildResume || len(rec.Friction) != 0 {
		t.Errorf("rebuild resume %v, friction %+v", rec.RebuildResume, rec.Friction)
	}
}

func TestUnclassifiedExitRecordsAFrictionEvent(t *testing.T) {
	h := fallbackHarness(t, RoleImplementer)
	h.runner.script = func(req Request, n int) (Result, error) {
		return Result{Exit: ExitUnclassified, Report: implReport}, nil
	}
	rec := requireState(t, h.start(), runrec.StateStopped)
	ev := onlyFriction(t, rec, FrictionUnclassifiedExit)
	if ev.Open || !ev.At.Equal(rec.Roles[0].EndedAt) {
		t.Errorf("event %+v, role ended %s", ev, rec.Roles[0].EndedAt)
	}
	// Other exit classes are not this friction.
	h = fallbackHarness(t, RoleImplementer)
	h.runner.script = func(req Request, n int) (Result, error) {
		return Result{Exit: ExitAuth, Report: implReport}, nil
	}
	if rec := requireState(t, h.start(), runrec.StateStopped); len(rec.Friction) != 0 {
		t.Errorf("an auth exit recorded %+v", rec.Friction)
	}
}

func TestFlakyCheckRecordsAFrictionEventAndAPassingOneDoesNot(t *testing.T) {
	h := newHarness(t)
	rec := requireState(t, h.start(), runrec.StateAwaitingApproval)
	if len(rec.Friction) != 0 {
		t.Errorf("a first-time pass recorded %+v", rec.Friction)
	}
	h = newHarness(t)
	h.checks.outputs = []CheckOutput{{Output: "red\n"}, {OK: true, Output: "ok\n"}}
	rec = requireState(t, h.start(), runrec.StateAwaitingApproval)
	ev := onlyFriction(t, rec, FrictionFlakyRetry)
	if ev.Open || ev.Seconds != rec.Checks[0].Seconds || ev.At.IsZero() {
		t.Errorf("event %+v, check %+v", ev, rec.Checks[0])
	}
}

func fev(kind, run string, at string, seconds int) FrictionEvent {
	t, err := time.Parse(time.RFC3339, at)
	if err != nil {
		panic(err)
	}
	return FrictionEvent{Kind: kind, Run: run, Item: "S" + run, At: t, Seconds: seconds}
}

func totalOf(t *testing.T, r FrictionReport, kind string) FrictionTotal {
	t.Helper()
	for _, x := range r.Totals {
		if x.Kind == kind {
			return x
		}
	}
	t.Fatalf("no total for %s in %+v", kind, r.Totals)
	return FrictionTotal{}
}

func runCount(r FrictionReport, run, kind string) (FrictionRunCount, bool) {
	for _, x := range r.Runs {
		if x.Run == run && x.Kind == kind {
			return x, true
		}
	}
	return FrictionRunCount{}, false
}

func TestFrictionCountsPerRunAndKind(t *testing.T) {
	events := []FrictionEvent{
		fev(FrictionMergeConflict, "r1", "2026-11-29T10:00:00Z", 60),
		fev(FrictionMergeConflict, "r1", "2026-11-29T11:00:00Z", 60),
		fev(FrictionStrayTracking, "r2", "2026-11-29T12:00:00Z", 60),
		fev(FrictionUnclassifiedExit, "r2", "2026-11-29T13:00:00Z", 0),
		fev(FrictionRebuildWait, "r3", "2026-11-29T14:00:00Z", 300),
		fev(FrictionFlakyRetry, "r3", "2026-11-29T15:00:00Z", 30),
		fev(FrictionMergeConflict, "r3", "2026-11-29T16:00:00Z", 60),
	}
	r := FoldFriction(events)
	want := map[[2]string]int{
		{"r1", FrictionMergeConflict}:    2,
		{"r2", FrictionStrayTracking}:    1,
		{"r2", FrictionUnclassifiedExit}: 1,
		{"r3", FrictionRebuildWait}:      1,
		{"r3", FrictionFlakyRetry}:       1,
		{"r3", FrictionMergeConflict}:    1,
	}
	if len(r.Runs) != len(want) {
		t.Fatalf("%d run rows, want %d: %+v", len(r.Runs), len(want), r.Runs)
	}
	for k, n := range want {
		got, ok := runCount(r, k[0], k[1])
		if !ok || got.Count != n {
			t.Errorf("run %s kind %s: %+v, want count %d", k[0], k[1], got, n)
		}
	}
	if got, _ := runCount(r, "r1", FrictionMergeConflict); got.Item != "Sr1" {
		t.Errorf("the run row lost its item: %+v", got)
	}
	totals := map[string]int{FrictionMergeConflict: 3, FrictionStrayTracking: 1, FrictionUnclassifiedExit: 1, FrictionRebuildWait: 1, FrictionFlakyRetry: 1}
	if len(r.Totals) != len(totals) {
		t.Fatalf("%d totals: %+v", len(r.Totals), r.Totals)
	}
	for k, n := range totals {
		if got := totalOf(t, r, k); got.Count != n {
			t.Errorf("total %s = %d, want %d", k, got.Count, n)
		}
	}
	for i, k := range FrictionKinds {
		if r.Totals[i].Kind != k {
			t.Errorf("totals are not in kind order: %+v", r.Totals)
			break
		}
	}
}

func TestFrictionCountsPerDay(t *testing.T) {
	r := FoldFriction([]FrictionEvent{
		fev(FrictionFlakyRetry, "r1", "2026-11-29T23:59:30Z", 30),
		fev(FrictionFlakyRetry, "r2", "2026-11-30T00:00:30Z", 30),
		fev(FrictionFlakyRetry, "r3", "2026-11-30T09:00:00Z", 30),
		// 19:00 in New York on the 29th is 00:00 UTC on the 30th: days are UTC.
		fev(FrictionMergeConflict, "r4", "2026-11-29T19:30:00-05:00", 60),
	})
	got := map[[2]string]int{}
	for _, d := range r.Days {
		got[[2]string{d.Day, d.Kind}] = d.Count
	}
	want := map[[2]string]int{
		{"2026-11-29", FrictionFlakyRetry}:    1,
		{"2026-11-30", FrictionFlakyRetry}:    2,
		{"2026-11-30", FrictionMergeConflict}: 1,
	}
	if len(got) != len(want) {
		t.Fatalf("day rows %+v, want %+v", r.Days, want)
	}
	for k, n := range want {
		if got[k] != n {
			t.Errorf("day %s kind %s = %d, want %d (%+v)", k[0], k[1], got[k], n, r.Days)
		}
	}
	for i := 1; i < len(r.Days); i++ {
		if r.Days[i-1].Day > r.Days[i].Day {
			t.Errorf("days are not oldest first: %+v", r.Days)
		}
	}
}

func TestFrictionMinutesPerKind(t *testing.T) {
	r := FoldFriction([]FrictionEvent{
		fev(FrictionStrayTracking, "r1", "2026-11-29T10:00:00Z", 90),
		fev(FrictionStrayTracking, "r2", "2026-11-29T10:10:00Z", 30),
		fev(FrictionStrayTracking, "r3", "2026-11-29T10:20:00Z", 0),
		fev(FrictionRebuildWait, "r1", "2026-11-29T10:30:00Z", 0),
	})
	if got := totalOf(t, r, FrictionStrayTracking); got.Seconds != 120 || got.Minutes != 2 {
		t.Errorf("stray-tracking %+v, want 120 seconds and 2 minutes", got)
	}
	r = FoldFriction([]FrictionEvent{fev(FrictionStrayTracking, "r1", "2026-11-29T10:00:00Z", 90)})
	if got := totalOf(t, r, FrictionStrayTracking); got.Minutes != 1.5 {
		t.Errorf("90 seconds is %v minutes, want 1.5", got.Minutes)
	}
	r = FoldFriction([]FrictionEvent{fev(FrictionRebuildWait, "r1", "2026-11-29T10:30:00Z", 0)})
	if got := totalOf(t, r, FrictionRebuildWait); got.Count != 1 || got.Seconds != 0 || got.Minutes != 0 {
		t.Errorf("an event with no duration: %+v, want one event and 0 minutes", got)
	}
	row, _ := runCount(r, "r1", FrictionRebuildWait)
	if row.Seconds != 0 || row.Minutes != 0 {
		t.Errorf("run row %+v", row)
	}
	if len(r.Days) != 1 || r.Days[0].Seconds != 0 {
		t.Errorf("day rows %+v", r.Days)
	}
}

func TestFrictionSecondEventInADayDraftsEntry(t *testing.T) {
	r := FoldFriction([]FrictionEvent{
		fev(FrictionMergeConflict, "r1", "2026-11-30T01:00:00Z", 60),
		fev(FrictionMergeConflict, "r2", "2026-11-30T20:00:00Z", 60),
		// Another day and another kind, one event each: no repeat.
		fev(FrictionMergeConflict, "r3", "2026-11-29T20:00:00Z", 60),
		fev(FrictionFlakyRetry, "r1", "2026-11-30T20:00:00Z", 60),
	})
	if len(r.Drafts) != 1 || r.Drafts[0].Friction != FrictionMergeConflict {
		t.Fatalf("drafts %+v, want one for merge-conflict", r.Drafts)
	}
	if got := r.Drafts[0].Runs; len(got) != 2 || got[0] != "r1" || got[1] != "r2" {
		t.Errorf("draft runs %v, want r1 and r2 (the repeat's runs, not r3)", got)
	}
}

func TestFrictionLongEventDraftsEntryAtOnce(t *testing.T) {
	over := FoldFriction([]FrictionEvent{fev(FrictionStrayTracking, "r1", "2026-11-30T01:00:00Z", FrictionLongSeconds)})
	if len(over.Drafts) != 1 || over.Drafts[0].Friction != FrictionStrayTracking || len(over.Drafts[0].Runs) != 1 || over.Drafts[0].Runs[0] != "r1" {
		t.Errorf("an event of exactly the threshold: drafts %+v", over.Drafts)
	}
	under := FoldFriction([]FrictionEvent{fev(FrictionStrayTracking, "r1", "2026-11-30T01:00:00Z", FrictionLongSeconds-1)})
	if len(under.Drafts) != 0 {
		t.Errorf("an event one second under the threshold drafted %+v", under.Drafts)
	}
	if FrictionLongSeconds != 20*60 {
		t.Errorf("the threshold is %d seconds, adj 774 says 20 minutes", FrictionLongSeconds)
	}
}

func TestFrictionSingleShortEventDraftsNothing(t *testing.T) {
	var events []FrictionEvent
	for i, k := range FrictionKinds {
		events = append(events, fev(k, "r"+string(rune('1'+i)), "2026-11-30T01:00:00Z", 60))
	}
	if r := FoldFriction(events); len(r.Drafts) != 0 || len(r.Totals) != len(FrictionKinds) {
		t.Errorf("drafts %+v, totals %+v", r.Drafts, r.Totals)
	}
}

func TestFrictionDraftIsSharedEntry(t *testing.T) {
	r := FoldFriction([]FrictionEvent{
		fev(FrictionMergeConflict, "run-a", "2026-11-30T01:00:00Z", 60),
		fev(FrictionMergeConflict, "run-b", "2026-11-30T02:00:00Z", 60),
		fev(FrictionRebuildWait, "run-c", "2026-11-30T03:00:00Z", 25*60),
	})
	if len(r.Drafts) != 2 {
		t.Fatalf("drafts %+v", r.Drafts)
	}
	byKind := map[string]FrictionDraft{}
	for _, d := range r.Drafts {
		byKind[d.Friction] = d
	}
	seen := map[string]bool{}
	for kind, d := range byKind {
		if d.Tool != "ork" || d.Kind != "friction" {
			t.Errorf("%s: tool %q kind %q", kind, d.Tool, d.Kind)
		}
		if d.Proposal == "" || strings.ContainsAny(d.Proposal, "|\n") {
			t.Errorf("%s: proposal %q must be one line with no pipe", kind, d.Proposal)
		}
		if want := ToolFeedbackKey("ork", "friction", d.Proposal); d.Key != want {
			t.Errorf("%s: key %s, want %s", kind, d.Key, want)
		}
		if seen[d.Key] {
			t.Errorf("two kinds share the key %s", d.Key)
		}
		seen[d.Key] = true
		for _, id := range d.Runs {
			if !strings.Contains(d.Evidence, id) {
				t.Errorf("%s: evidence %q lacks run %s", kind, d.Evidence, id)
			}
		}
	}
	if ev := byKind[FrictionMergeConflict].Evidence; !strings.Contains(ev, "run-a") || !strings.Contains(ev, "run-b") || strings.Contains(ev, "run-c") {
		t.Errorf("merge-conflict evidence %q", ev)
	}
	later := FoldFriction([]FrictionEvent{
		fev(FrictionMergeConflict, "run-x", "2026-12-05T01:00:00Z", 60),
		fev(FrictionMergeConflict, "run-y", "2026-12-05T02:00:00Z", 60),
	})
	if len(later.Drafts) != 1 || later.Drafts[0].Key != byKind[FrictionMergeConflict].Key {
		t.Errorf("a later day gives key %+v, want %s", later.Drafts, byKind[FrictionMergeConflict].Key)
	}
	for _, k := range FrictionKinds {
		if FrictionProposal(k) == "" || strings.Contains(FrictionProposal(k), "|") {
			t.Errorf("kind %s has proposal %q", k, FrictionProposal(k))
		}
	}
}
