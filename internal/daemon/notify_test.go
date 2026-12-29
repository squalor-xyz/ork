// SPDX-License-Identifier: GPL-3.0-or-later

package daemon

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/squalor-xyz/ork/internal/clitest"
	"github.com/squalor-xyz/ork/internal/engine"
	"github.com/squalor-xyz/ork/internal/registry"
	"github.com/squalor-xyz/ork/internal/runrec"
	"github.com/squalor-xyz/ork/internal/slicercli"
	"github.com/squalor-xyz/ork/internal/source"
)

func TestNotifySetWithUnfinishedRun(t *testing.T) {
	d, store, p := runDaemon(t, nil)
	if _, err := store.Create(runrec.Record{ID: "a-run", Project: p.Name, State: runrec.StatePaused}); err != nil {
		t.Fatal(err)
	}
	command := filepath.Join(t.TempDir(), "notify")
	if err := os.WriteFile(command, []byte("#!/bin/sh\nexit 0\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(map[string]string{"name": p.Name, "notify_command": command})
	if _, err := d.handle(context.Background(), MethodProjectsSet, raw); err != nil {
		t.Fatalf("notify with unfinished run: %v", err)
	}
	f, err := registry.Load(d.registryPath())
	if err != nil {
		t.Fatal(err)
	}
	b, _ := json.Marshal(f.Projects[0])
	var saved map[string]any
	if err := json.Unmarshal(b, &saved); err != nil {
		t.Fatal(err)
	}
	if saved["notify_command"] != command {
		t.Fatalf("notify not saved with unfinished run: %s", b)
	}
}

func notifyFixture(t *testing.T, body string) (*Daemon, *runrec.Store, registry.Project, string) {
	t.Helper()
	d, store, p := runDaemon(t, nil)
	p.NotifyCommand = filepath.Join(t.TempDir(), "notify command")
	if err := os.MkdirAll(p.Path, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p.NotifyCommand, []byte("#!/bin/sh\n"+body), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := registry.Save(d.registryPath(), &registry.File{Version: registry.Version, Projects: []registry.Project{p}}); err != nil {
		t.Fatal(err)
	}
	return d, store, p, p.NotifyCommand + ".events"
}

func TestAutoPassNotifiesNewQuestionsAndErrors(t *testing.T) {
	d, _ := trackingDaemonWith(t, autoQuietRefill()...)
	command := filepath.Join(t.TempDir(), "notify")
	if err := os.WriteFile(command, []byte("#!/bin/sh\nprintf '%s|%s|%s\\n' \"$ORK_EVENT\" \"$ORK_PROJECT\" \"$ORK_NEXT\" >> \"$0.events\"\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	autoEdit(t, d, func(f *registry.File) {
		f.Projects[0].Auto = true
		f.Projects[0].Push = true
		f.Projects[0].NotifyCommand = command
	})
	d.autoPass(context.Background())
	if got := notifyAwait(t, command+".events"); got != "auto-failure|p|ork auto status\n" {
		t.Fatalf("notice = %q", got)
	}
}

func TestAutoPassNotifiesFiledDraftQuestion(t *testing.T) {
	rig, _ := askRigRoutes(t, []clitest.Route{inboxRoute(blockerRecord(42, draftKey, "S1"))}, adjNoRecord, adjNoRecord)
	command := filepath.Join(t.TempDir(), "notify")
	if err := os.WriteFile(command, []byte("#!/bin/sh\nprintf '%s|%s|%s\\n' \"$ORK_EVENT\" \"$ORK_PROJECT\" \"$ORK_NEXT\" >> \"$0.events\"\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	autoEdit(t, rig.d, func(f *registry.File) {
		f.Projects[0].Auto = true
		f.Projects[0].NotifyCommand = command
	})
	rig.d.autoPass(context.Background())
	if got := notifyAwait(t, command+".events"); got != "auto-question|p|ork status --project p\n" {
		t.Fatalf("notice = %q", got)
	}
}

// TestAutoPassDoesNotNotifyExistingDraftQuestion guards against repeat notices: the
// first pass may tell the owner about the open question, and a second pass sends
// nothing more. ork:passes-on-base
func TestAutoPassDoesNotNotifyExistingDraftQuestion(t *testing.T) {
	const open42 = `{"decided":[],"open":[{"id":42,"key":"autopilot.s1-draft"}],"closed":[]}`
	rig, _ := askRigRoutes(t, []clitest.Route{inboxRoute(blockerRecord(42, draftKey, "S1"))}, open42)
	command := filepath.Join(t.TempDir(), "notify")
	if err := os.WriteFile(command, []byte("#!/bin/sh\necho notice >> \"$0.events\"\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	autoEdit(t, rig.d, func(f *registry.File) {
		f.Projects[0].Auto = true
		f.Projects[0].NotifyCommand = command
	})
	rig.d.autoPass(context.Background())
	rig.d.runs.notifications.wg.Wait()
	first := notifyRead(command + ".events")
	rig.d.autoPass(context.Background())
	rig.d.runs.notifications.wg.Wait()
	if got := notifyRead(command + ".events"); got != first {
		t.Fatalf("the second pass sent another notice: %s", got)
	}
}

func TestAutoPassNotifiesFiledRefillQuestion(t *testing.T) {
	rig := newRefillRig(t, 3, refillPlan("S1", "S2"), []string{"S1", "S2"}, append(refillAdjRoutes(refillNotFound), inboxRoute(blockerRecord(42, "cli.example-key", "S1")))...)
	rig.withAdj(t)
	rig.readyReport = false
	rig.report = refillReport("cli.example-key")
	command := filepath.Join(t.TempDir(), "notify")
	if err := os.WriteFile(command, []byte("#!/bin/sh\nprintf '%s|%s|%s\\n' \"$ORK_EVENT\" \"$ORK_PROJECT\" \"$ORK_REASON\" >> \"$0.events\"\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	autoEdit(t, rig.d, func(f *registry.File) {
		if err := os.MkdirAll(f.Projects[0].Path, 0o700); err != nil {
			t.Fatal(err)
		}
		f.Projects[0].NotifyCommand = command
	})
	rig.d.autoPass(context.Background())
	if got := notifyAwait(t, command+".events"); got != "auto-question|p|S1: adj 42\n" {
		t.Fatalf("notice = %q", got)
	}
}

// TestAutoPassNotifiesOpenSpecQuestion: a spec-check question with no adj record
// holds work, so a stalled pass notifies it, and a second pass sends it no more.
func TestAutoPassNotifiesOpenSpecQuestion(t *testing.T) {
	rig := newRefillRig(t, 3, refillPlan("S1", "S2"), []string{"S1", "S2"}, append(refillAdjRoutes(refillNotFound), inboxRoute())...)
	rig.withAdj(t)
	rig.readyReport = false
	rig.report = refillReport("cli.example-key")
	command := filepath.Join(t.TempDir(), "notify")
	if err := os.WriteFile(command, []byte("#!/bin/sh\nprintf '%s|%s|%s\\n' \"$ORK_EVENT\" \"$ORK_PROJECT\" \"$ORK_REASON\" >> \"$0.events\"\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	autoEdit(t, rig.d, func(f *registry.File) {
		if err := os.MkdirAll(f.Projects[0].Path, 0o700); err != nil {
			t.Fatal(err)
		}
		f.Projects[0].NotifyCommand = command
	})
	const want = "auto-question|p|S1: 1 open spec question\n"
	rig.d.autoPass(context.Background())
	if got := notifyAwait(t, command+".events"); got != want {
		t.Fatalf("notice = %q", got)
	}
	rig.d.autoPass(context.Background())
	rig.d.runs.notifications.wg.Wait()
	if got := logged(t, command+".events", "auto-question"); len(got) != 1 {
		t.Fatalf("the second pass sent a question notice again: %v", got)
	}
}

const notifyCapture = `printf '%s|%s|%s|%s|%s|%s|%s|%s\n' "$ORK_EVENT" "$ORK_PROJECT" "$ORK_RUN" "$ORK_ITEM" "$ORK_STATE" "$ORK_REASON" "$ORK_NEXT" "$#" >> "$0.events"
`

func notifyRead(path string) string {
	b, _ := os.ReadFile(path)
	return string(b)
}

func notifyAwait(t *testing.T, path string) string {
	t.Helper()
	deadline := time.Now().Add(testWait)
	for time.Now().Before(deadline) {
		if got := notifyRead(path); got != "" {
			return got
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatalf("notification output missing: %s", path)
	return ""
}

func notifyRun(t *testing.T, store *runrec.Store, p registry.Project, id, state, reason string, pending *runrec.Pending) *runrec.Run {
	t.Helper()
	r, err := store.Create(runrec.Record{ID: id, Project: p.Name, Item: "S1", State: runrec.StateSetup})
	if err != nil {
		t.Fatal(err)
	}
	if err := r.Update(func(rec *runrec.Record) {
		rec.State, rec.Reason, rec.Pending = state, reason, pending
		if state == runrec.StateCommitted {
			rec.LandedAt = time.Now().UTC()
		}
	}); err != nil {
		t.Fatal(err)
	}
	return r
}

func TestNotifyTransitions(t *testing.T) {
	for _, tc := range []struct {
		event, state, next string
		pending            *runrec.Pending
	}{
		{"question", runrec.StatePaused, "ork answer run TEXT", &runrec.Pending{Kind: runrec.PendingQuestion, Reason: "ready"}},
		{"awaiting-approval", runrec.StateAwaitingApproval, "ork approve run", nil},
		{"paused", runrec.StatePaused, "ork retry run", nil},
		{"stopped", runrec.StateStopped, "", nil},
		{"landed", runrec.StateCommitted, "", nil},
	} {
		t.Run(tc.event, func(t *testing.T) {
			_, store, p, output := notifyFixture(t, notifyCapture)
			notifyRun(t, store, p, "run", tc.state, "ready", tc.pending)
			want := strings.Join([]string{tc.event, "p", "run", "S1", tc.state, "ready", tc.next, "0"}, "|") + "\n"
			if got := notifyAwait(t, output); got != want {
				t.Fatalf("event environment = %q, want %q", got, want)
			}
		})
	}
}

func TestNotifyDeduplicatesAcrossRestart(t *testing.T) {
	for _, tc := range []struct {
		event, state string
		pending      *runrec.Pending
	}{
		{"paused", runrec.StatePaused, nil},
		{"question", runrec.StatePaused, &runrec.Pending{Kind: runrec.PendingQuestion, Reason: "ready"}},
		{"awaiting-approval", runrec.StateAwaitingApproval, nil},
		{"stopped", runrec.StateStopped, nil},
		{"landed", runrec.StateCommitted, nil},
	} {
		t.Run(tc.event, func(t *testing.T) {
			d, store, p, output := notifyFixture(t, notifyCapture)
			now := time.Now().UTC()
			store.Now = func() time.Time { return now }
			r := notifyRun(t, store, p, "run", tc.state, "ready", tc.pending)
			first := notifyAwait(t, output)
			d.runs.notifications.wg.Wait()
			firstSnapshot := r.Snapshot()
			now = now.Add(time.Second)
			for range 3 {
				if err := r.Update(func(rec *runrec.Record) { rec.Reason = "polled" }); err != nil {
					t.Fatal(err)
				}
			}
			// Replayed notices retain the occurrence's clock even if metadata changed.
			replay := r.Snapshot()
			if tc.event == "stopped" {
				replay = firstSnapshot
			}
			d.runs.notifications.changed(r, runrec.Record{State: runrec.StateSetup}, replay)
			d.runs.notifications.wg.Wait()
			if got := notifyRead(output); got != first {
				t.Fatalf("notification repeated for same-occurrence polls: %q", got)
			}
			d.closeRuns()
			deps := engine.Deps{Store: store, Slicer: slicercli.Client{Bin: lastFake.Bin("slicer")}}
			restarted := New(Config{Paths: d.cfg.Paths, RegistryPath: d.registryPath(), Engine: &deps, Source: &stubSource{}})
			t.Cleanup(restarted.cache.Close)
			t.Cleanup(restarted.closeRuns)
			r, err := store.Open("run")
			if err != nil {
				t.Fatal(err)
			}
			if err := r.Update(func(rec *runrec.Record) { rec.Reason = "after restart" }); err != nil {
				t.Fatal(err)
			}
			restarted.runs.notifications.changed(r, runrec.Record{State: runrec.StateSetup}, firstSnapshot)
			restarted.runs.notifications.wg.Wait()
			if got := notifyRead(output); got != first {
				t.Fatalf("notification repeated for same occurrence after restart: %q", got)
			}
			now = now.Add(time.Second)
			if err := r.Update(func(rec *runrec.Record) { rec.State = runrec.StateSetup }); err != nil {
				t.Fatal(err)
			}
			if err := r.Update(func(rec *runrec.Record) {
				rec.State = tc.state
				rec.Reason = "ready"
				if tc.event == "landed" {
					rec.LandedAt = now
				}
			}); err != nil {
				t.Fatal(err)
			}
			deadline := time.Now().Add(testWait)
			for notifyRead(output) != first+first && time.Now().Before(deadline) {
				time.Sleep(5 * time.Millisecond)
			}
			restarted.runs.notifications.wg.Wait()
			restarted.closeRuns()
			if got := notifyRead(output); got != first+first {
				t.Fatalf("fresh occurrence not delivered exactly once: %q, want %q", got, first+first)
			}
		})
	}
}

func TestNotifyUnsetWritesNothing(t *testing.T) {
	for _, artifact := range []string{"metadata", "output"} {
		t.Run(artifact, func(t *testing.T) {
			d, store, p, output := notifyFixture(t, notifyCapture)
			notifyRun(t, store, p, "baseline", runrec.StatePaused, "ready", nil)
			first := notifyAwait(t, output)
			dir := filepath.Dir(store.Dir)
			p.NotifyCommand = ""
			if err := registry.Save(filepath.Join(dir, "projects.json"), &registry.File{Version: registry.Version, Projects: []registry.Project{p}}); err != nil {
				t.Fatal(err)
			}
			r := notifyRun(t, store, p, "unset", runrec.StatePaused, "ready", nil)
			path := filepath.Join(r.Dir(), "run.json")
			d.runs.notifications.wg.Wait()
			after, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			if artifact == "metadata" && strings.Contains(string(after), `"notified"`) {
				t.Fatalf("unset command wrote notification metadata: %s", after)
			}
			if got := notifyRead(output); artifact == "output" && got != first {
				t.Fatalf("unset command ran: %q", got)
			}
		})
	}
}

func TestNotifySanitizesReason(t *testing.T) {
	_, store, p, output := notifyFixture(t, notifyCapture)
	notifyRun(t, store, p, "run", runrec.StatePaused, "\x1b[31mred\x1b[0m\nline\x00\x07", nil)
	if got, want := notifyAwait(t, output), "paused|p|run|S1|paused|red line|ork retry run|0\n"; got != want {
		t.Fatalf("unclean notification environment: %q, want %q", got, want)
	}
}

func TestNotifyFailures(t *testing.T) {
	for _, tc := range []struct{ name, body, failure string }{
		{"exit", "exit 7\n", "exit 7"},
		{"missing", "", "no such file"},
		{"timeout", "sleep 11\n", "timed out"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			d, store, p, _ := notifyFixture(t, tc.body)
			if tc.name == "missing" {
				if err := os.Remove(p.NotifyCommand); err != nil {
					t.Fatal(err)
				}
			}
			logPath := filepath.Join(t.TempDir(), "stderr")
			log, err := os.Create(logPath)
			if err != nil {
				t.Fatal(err)
			}
			old := os.Stderr
			os.Stderr = log
			defer func() { d.closeRuns(); os.Stderr = old; log.Close() }()
			started := time.Now()
			r := notifyRun(t, store, p, "run", runrec.StatePaused, "ready", nil)
			deadline := time.Now().Add(14 * time.Second)
			for notifyRead(logPath) == "" && time.Now().Before(deadline) {
				time.Sleep(10 * time.Millisecond)
			}
			got := notifyRead(logPath)
			if !strings.Contains(got, "notify run paused:") || !strings.Contains(got, tc.failure) {
				t.Fatalf("notification failure not logged: %q, want %q", got, tc.failure)
			}
			d.runs.notifications.wg.Wait()
			if got := r.Snapshot().State; got != runrec.StatePaused {
				t.Fatalf("notification failure changed run state: %s", got)
			}
			if tc.name == "timeout" && time.Since(started) < 9*time.Second {
				t.Fatal("notification timeout shorter than ten seconds")
			}
			if err := r.Update(func(rec *runrec.Record) { rec.Reason = "polled" }); err != nil {
				t.Fatal(err)
			}
			time.Sleep(50 * time.Millisecond)
			d.closeRuns()
			if got := notifyRead(logPath); strings.Count(got, "\n") != 1 {
				t.Fatalf("failure logged more than once: %q", got)
			}
		})
	}
}

// A change of state, of the pending question or of the number of ended role
// rounds sends a subscriber a notice for part runs that names the run (S403,
// *proposed*; adj 451, cli.wait-signal). A change of tokens or of updated_at
// alone sends none.
func TestRecordStateChangeSendsARunNotice(t *testing.T) {
	// The socket sits directly in a short temp directory, so the test runs
	// where shortDir finds no room for a state subdirectory and skips.
	dir, err := os.MkdirTemp("", "o")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(dir) })
	e := &env{dir: dir, paths: PathsIn(dir), regPath: filepath.Join(dir, "projects.json"), clock: &fakeClock{}, src: &stubSource{snaps: map[string]source.Snapshot{}}}
	if len(e.paths.Socket) > 100 {
		t.Fatalf("socket path %s is too long", e.paths.Socket)
	}
	twoProjects(t, e)
	e.src.put("alpha", alphaItems)
	r := e.start(t)
	e.dial(t).Snapshot(context.Background(), registry.Project{Name: "alpha"})
	sub := e.dial(t)
	if err := sub.Subscribe(context.Background(), []string{"alpha"}); err != nil {
		t.Fatal(err)
	}
	ch := notices(t, sub)
	settle()
	for len(ch) > 0 { // the reads of the attach
		<-ch
	}
	store := r.d.runs.deps.Store
	run, err := store.Create(runrec.Record{ID: "r1", Project: "alpha", Item: "S1", State: runrec.StateImplement,
		Roles: []runrec.RoleRecord{{Role: "implementer", Round: 1, StartedAt: time.Now()}}})
	if err != nil {
		t.Fatal(err)
	}
	// only returns the run notices that arrive within the settle time.
	runNotices := func() []SnapshotChanged {
		settle()
		var got []SnapshotChanged
		for len(ch) > 0 {
			if n := <-ch; len(n.Runs) > 0 {
				got = append(got, n)
			}
		}
		return got
	}
	runNotices() // the create is not a change of an existing record
	one := func(what string, fn func(*runrec.Record)) {
		t.Helper()
		if err := run.Update(fn); err != nil {
			t.Fatal(err)
		}
		got := runNotices()
		if len(got) != 1 || got[0].Project != "alpha" || !slices.Equal(got[0].Parts, []string{"runs"}) || !slices.Equal(got[0].Runs, []string{"r1"}) {
			t.Fatalf("%s: notices %+v, want one for part runs naming r1", what, got)
		}
	}
	none := func(what string, fn func(*runrec.Record)) {
		t.Helper()
		if err := run.Update(fn); err != nil {
			t.Fatal(err)
		}
		if got := runNotices(); len(got) != 0 {
			t.Fatalf("%s: notices %+v, want none", what, got)
		}
	}
	none("a change of tokens", func(rec *runrec.Record) { rec.Roles[0].Tokens = 500 })
	none("a change of updated_at only", func(*runrec.Record) {})
	one("the state moves to awaiting-approval", func(rec *runrec.Record) { rec.State = runrec.StateAwaitingApproval })
	one("a role round ends", func(rec *runrec.Record) { rec.Roles[0].EndedAt = time.Now(); rec.Roles[0].Exit = "clean" })
	one("a question is pending", func(rec *runrec.Record) {
		rec.State = runrec.StatePaused
		rec.Pending = &runrec.Pending{Kind: runrec.PendingQuestion, Key: "a.b"}
	})
	one("the pending key changes", func(rec *runrec.Record) { rec.Pending.Key = "c.d" })
	one("the pending kind changes", func(rec *runrec.Record) { rec.Pending.Kind = "shape" })
}

// A run of an auto-on project that pauses on a question sends no question notice
// while the cloud slots are full. The first stalled pass sends it, once. The same
// pause in an auto-off project notifies at once.
func TestAutoRunQuestionNoticeWaitsForStall(t *testing.T) {
	d, store, p := runDaemon(t, nil, autoQuietRefill()...)
	mkdirProject(t, p.Path)
	command, events := blockerNotify(t)
	d.cfg.Clock = blockerClock(t, 7)
	autoEdit(t, d, func(f *registry.File) {
		f.GlobalCap = 1
		f.Projects[0].Auto = true
		f.Projects[0].NotifyCommand = command
	})
	setSlots := func(n int) {
		d.runs.mu.Lock()
		d.runs.specAheadSlots = n
		d.runs.mu.Unlock()
	}
	pause := func(id string) {
		notifyRun(t, store, p, id, runrec.StatePaused, "ready", &runrec.Pending{Kind: runrec.PendingQuestion, Reason: "ready"})
		d.runs.notifications.wg.Wait()
	}
	pass := func() {
		d.autoPass(context.Background())
		d.runs.notifications.wg.Wait()
	}
	const q1 = "question|p|ready|ork answer q1 TEXT"

	setSlots(1)
	pause("q1")
	pass()
	if got := logged(t, events, "question"); len(got) != 0 {
		t.Fatalf("a question notified while the cloud slot was full: %v", got)
	}
	setSlots(0)
	pass()
	if got := logged(t, events, "question"); !reflect.DeepEqual(got, []string{q1}) {
		t.Fatalf("the first stalled pass sent %v, want [%s]", got, q1)
	}
	pass()
	if got := logged(t, events, "question"); !reflect.DeepEqual(got, []string{q1}) {
		t.Errorf("a later pass sent the question again: %v", got)
	}

	autoEdit(t, d, func(f *registry.File) { f.Projects[0].Auto = false })
	pause("q2")
	want := []string{q1, "question|p|ready|ork answer q2 TEXT"}
	if got := logged(t, events, "question"); !reflect.DeepEqual(got, want) {
		t.Errorf("auto-off question notices = %v, want %v", got, want)
	}
}

// S2142 (adj 1410): a marked keyed question that ork leaves to the owner sends one
// question notice in a project with auto off. The pause ork still answers sends
// none; the clearing of its mark, when ork declines the question, sends it once.
func TestRoutineDeclinedQuestionSendsNotice(t *testing.T) {
	d, store, p, output := notifyFixture(t, notifyCapture)
	autoEdit(t, d, func(f *registry.File) {
		f.Projects[0].Adj = true
		f.Projects[0].AutoAnswerRoutine = true
		f.Projects[0].Auto = false
	})
	keyed := &runrec.Pending{Kind: runrec.PendingQuestion, Reason: "ready", Role: "reviewer", Round: 1, Key: "wire.old-field", Ask: &runrec.OwnerQuestion{
		Title: "Keep?", Options: []runrec.Option{{Label: "drop", Summary: "remove"}, {Label: "keep", Summary: "keep it"}}, Recommend: 2, Reason: "safe", Routine: true,
	}}
	run := notifyRun(t, store, p, "run", runrec.StatePaused, "ready", keyed)
	d.runs.notifications.wg.Wait()
	if got := notifyRead(output); got != "" {
		t.Fatalf("a question notice for a question ork answers: %q", got)
	}
	if err := run.Update(func(rec *runrec.Record) { rec.Pending.Ask.Routine = false }); err != nil {
		t.Fatal(err)
	}
	d.runs.notifications.wg.Wait()
	if got := notifyRead(output); strings.Count(got, "question|") != 1 {
		t.Fatalf("question notices %q, want exactly one", got)
	}
}

func TestNotifyDoesNotBlockRunManager(t *testing.T) {
	d, store, p, output := notifyFixture(t, "printf started > \"$0.events\"\nsleep 11\n")
	started := time.Now()
	func() {
		d.runs.mu.Lock()
		defer d.runs.mu.Unlock()
		notifyRun(t, store, p, "run", runrec.StatePaused, "ready", nil)
	}()
	if time.Since(started) > time.Second {
		t.Fatal("notification blocked run update under manager lock")
	}
	notifyAwait(t, output)
	started = time.Now()
	d.closeRuns()
	if time.Since(started) > 3*time.Second {
		t.Fatal("shutdown did not cancel and join notification")
	}
}

// S1899: a pause that ork will answer sends no question notice. The same pause
// with the project's setting off sends one.
func TestRoutineQuestionSendsNoNotice(t *testing.T) {
	routine := &runrec.Pending{Kind: runrec.PendingQuestion, Reason: "ready", Role: "reviewer", Round: 1, Ask: &runrec.OwnerQuestion{
		Title: "Keep?", Options: []runrec.Option{{Label: "drop", Summary: "remove"}, {Label: "keep", Summary: "keep it"}}, Recommend: 2, Reason: "safe", Routine: true,
	}}
	for _, tc := range []struct {
		name string
		on   bool
		auto bool
	}{{"setting on", true, false}, {"setting off", false, false}, {"autopilot, setting on", true, true}, {"autopilot, setting off", false, true}} {
		t.Run(tc.name, func(t *testing.T) {
			d, store, p, output := notifyFixture(t, notifyCapture)
			raw, _ := json.Marshal(map[string]any{"name": p.Name, "auto_answer": tc.on})
			if _, err := d.handle(context.Background(), MethodProjectsSet, raw); err != nil {
				t.Fatal(err)
			}
			if tc.auto {
				// An autopilot project's question notice comes from the pass's
				// pendingQuestion, not from a record change (S1985).
				autoEdit(t, d, func(f *registry.File) { f.Projects[0].Auto = true })
				run := notifyRun(t, store, p, "run", runrec.StatePaused, "ready", routine)
				cur, err := d.registered(p.Name)
				if err != nil {
					t.Fatal(err)
				}
				d.pendingQuestionSender(run, cur)()
				d.runs.notifications.wg.Wait()
				if !tc.on {
					if got := notifyAwait(t, output); !strings.HasPrefix(got, "question|") {
						t.Fatalf("no question notice with the setting off: %q", got)
					}
					return
				}
				if got := notifyRead(output); got != "" {
					t.Fatalf("a question notice for a question ork answers: %q", got)
				}
				return
			}
			notifyRun(t, store, p, "run", runrec.StatePaused, "ready", routine)
			if !tc.on {
				if got := notifyAwait(t, output); !strings.HasPrefix(got, "question|") {
					t.Fatalf("no question notice with the setting off: %q", got)
				}
				return
			}
			// A later landed run's notice shows that the question's notice had its
			// turn: a question notice sent at all would be in the file by then.
			notifyRun(t, store, p, "done", runrec.StateCommitted, "", nil)
			deadline := time.Now().Add(testWait)
			for !strings.Contains(notifyRead(output), "landed|") {
				if time.Now().After(deadline) {
					t.Fatal("the landed notice never ran")
				}
				time.Sleep(5 * time.Millisecond)
			}
			if got := notifyRead(output); strings.Contains(got, "question|") {
				t.Fatalf("a question notice for a question ork answers: %q", got)
			}
		})
	}
}
