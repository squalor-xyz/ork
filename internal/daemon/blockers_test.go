// SPDX-License-Identifier: GPL-3.0-or-later

package daemon

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/squalor-xyz/ork/internal/adjcli"
	"github.com/squalor-xyz/ork/internal/clitest"
	"github.com/squalor-xyz/ork/internal/engine"
	"github.com/squalor-xyz/ork/internal/registry"
	"github.com/squalor-xyz/ork/internal/runrec"
	"github.com/squalor-xyz/ork/internal/slicercli"
	"github.com/squalor-xyz/ork/internal/source"
)

// blockerClock is a fake clock at hour o'clock local time on the epoch day. It
// leaves time.Local alone, because daemon goroutines read it: it moves the clock
// to the instant whose local hour is the one the morning summary reads.
func blockerClock(t *testing.T, hour int) *fakeClock {
	t.Helper()
	c := &fakeClock{}
	now := c.Now()
	y, m, d := now.Date()
	target := time.Date(y, m, d, hour, 0, 0, 0, time.Local)
	c.Advance(target.Sub(now))
	return c
}

// mkdirProject creates a project's directory: the notify command runs there.
func mkdirProject(t *testing.T, path string) {
	t.Helper()
	if err := os.MkdirAll(path, 0o700); err != nil {
		t.Fatal(err)
	}
}

// blockerRecord is one open adj record as `adj inbox` lists it.
func blockerRecord(id int, key string, refs ...string) string {
	b, err := json.Marshal(adjcli.Record{ID: id, Key: key, Title: "Question " + key, Status: "open", Refs: refs})
	if err != nil {
		panic(err)
	}
	return string(b)
}

// inboxRoute answers `adj inbox` with the records.
func inboxRoute(records ...string) clitest.Route {
	return clitest.Route{Tool: "adj", Args: []string{"inbox"}, Prefix: true, Stdout: `{"records":[` + strings.Join(records, ",") + `]}`}
}

// blockerList is slicer's list: S1 and S2 are open slices with a slice file.
const blockerList = `[{"id":"S1","title":"T","status":"open","has_slice":true},{"id":"S2","title":"T","status":"open","has_slice":true}]`

// blockerSpec is the spec slicer shows for S1 in the blocker tests.
const blockerSpec = `{"title":"Title","slice":{"sections":[{"heading":"Git","body":"One commit: \"S1: test\"."}]}}`

// setSpecQuestions remembers S1's open spec questions of project p, as a spec check
// of blockerSpec that found them.
func setSpecQuestions(t *testing.T, d *Daemon, qs ...engine.SpecQuestion) {
	t.Helper()
	fp, err := engine.SpecFingerprint([]byte(blockerSpec))
	if err != nil {
		t.Fatal(err)
	}
	d.runs.mu.Lock()
	d.runs.specs[specKey("p", "S1")] = specEntry{fingerprint: fp, questions: qs}
	d.runs.mu.Unlock()
}

// blockerNotify writes a notify command that logs EVENT|PROJECT|REASON|NEXT for
// each notice. It returns the command and the log's path.
func blockerNotify(t *testing.T) (command, events string) {
	t.Helper()
	command = filepath.Join(t.TempDir(), "notify")
	script := "#!/bin/sh\nprintf '%s|%s|%s|%s\\n' \"$ORK_EVENT\" \"$ORK_PROJECT\" \"$ORK_REASON\" \"$ORK_NEXT\" >> \"$0.events\"\n"
	if err := os.WriteFile(command, []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	return command, command + ".events"
}

// logged are the logged lines whose event is event, once the notices have run.
func logged(t *testing.T, path, event string) []string {
	t.Helper()
	var out []string
	for _, line := range strings.Split(strings.TrimSpace(notifyRead(path)), "\n") {
		if strings.HasPrefix(line, event+"|") {
			out = append(out, line)
		}
	}
	return out
}

// blockerRig is a daemon with one project p on the autopilot and adj on. Its
// slicer plan has no wave, so a pass starts and drafts nothing; its list names
// S1 and S2; its adj inbox answers the records. Its notify command logs each
// notice to events.
type blockerRig struct {
	d      *Daemon
	clock  *fakeClock
	events string
}

func newBlockerRig(t *testing.T, clock *fakeClock, records ...string) *blockerRig {
	t.Helper()
	root := t.TempDir()
	command, events := blockerNotify(t)
	routes := []clitest.Route{
		{Tool: "adj", Args: []string{"contract", "--json"}, Prefix: true, Stdout: `{"contract":"adj-json v1","version":1,"pinned":null}`},
		inboxRoute(records...),
		{Tool: "slicer", Args: []string{"plan-parallel"}, Prefix: true, Stdout: `{"width":4,"waves":[]}`},
		{Tool: "slicer", Args: []string{"list", "--json", "--lean"}, Prefix: true, Stdout: blockerList},
		{Tool: "slicer", Args: []string{"show", "S1"}, Prefix: true, Stdout: blockerSpec},
	}
	d, _, p := runDaemonIn(t, root, nil, append(routes, handoffRoutes(root)...)...)
	mkdirProject(t, p.Path)
	autoEdit(t, d, func(f *registry.File) {
		f.Projects[0].Auto = true
		f.Projects[0].Adj = true
		f.Projects[0].NotifyCommand = command
	})
	d.cfg.Clock = clock
	return &blockerRig{d: d, clock: clock, events: events}
}

// pass runs one full autopilot pass and waits for its notices.
func (r *blockerRig) pass(t *testing.T) {
	t.Helper()
	r.d.autoPass(context.Background())
	r.d.runs.notifications.wg.Wait()
}

// TestAutoPassHoldsQuestionsWhileSlotsAreFull: a pass that files a question and
// leaves no free cloud slot notifies nothing, even with a local slot idle.
func TestAutoPassHoldsQuestionsWhileSlotsAreFull(t *testing.T) {
	const key = "cli.example-key"
	routes := append(refillAdjRoutes(refillNotFound), refillLocalRoute("S1"), inboxRoute(blockerRecord(42, key, "S1")))
	rig := newRefillRig(t, 1, refillPlan("S1"), []string{"S1"}, routes...)
	rig.withAdj(t)
	rig.readyReport = false
	// The batch is S1 alone, so the report has no section for another slice.
	rig.report = "## Slice S1\nQuestion: Which store holds the index?\nOptions:\n1. file: one JSON file\n2. memory: rebuilt at each start\nRecommend: 2 - nothing reads it across restarts\nDecision key: " + key + "\n\n## Owner needed\nnone\n"
	command, events := blockerNotify(t)
	autoEdit(t, rig.d, func(f *registry.File) { f.Projects[0].NotifyCommand = command })
	proj, err := rig.d.registered("p")
	if err != nil {
		t.Fatal(err)
	}
	mkdirProject(t, proj.Path)
	rig.d.cfg.Clock = blockerClock(t, 9)
	// A running cloud draft holds the only cloud slot, so the refill of S1 can
	// only take a local slot.
	rig.d.runs.mu.Lock()
	rig.d.runs.specAheadSlots = 1
	rig.d.runs.mu.Unlock()

	rig.d.autoPass(context.Background())
	rig.d.runs.notifications.wg.Wait()

	if got := len(rig.asks()); got != 1 {
		t.Fatalf("adj asks = %d, want the pass to file S1's question once", got)
	}
	if got := logged(t, events, "auto-question"); len(got) != 0 {
		t.Errorf("auto-question notices while the cloud slot is full: %v", got)
	}
}

// TestAutoPassNotifiesBlockerOnce: with a free cloud slot and nothing ready to
// fill it, an open adj record that refs a listed slice is a blocker and is
// notified once. A tool-feedback record and a record with no slice ref are held.
func TestAutoPassNotifiesBlockerOnce(t *testing.T) {
	clock := blockerClock(t, 12)
	rig := newBlockerRig(t, clock,
		blockerRecord(42, "cli.index-store", "S1"),
		blockerRecord(43, "tool-feedback.ork-1", "S1"),
		blockerRecord(44, "cli.unrelated"))
	want := []string{"auto-question|p|S1: adj 42|ork status --project p"}

	rig.pass(t)
	if got := logged(t, rig.events, "auto-question"); !reflect.DeepEqual(got, want) {
		t.Fatalf("first pass notices = %v, want %v", got, want)
	}
	rig.pass(t)
	if got := logged(t, rig.events, "auto-question"); !reflect.DeepEqual(got, want) {
		t.Errorf("second pass notices = %v, want %v", got, want)
	}
	// A new daemon on the same state directory reads the sent record back.
	d2 := New(rig.d.cfg)
	t.Cleanup(d2.cache.Close)
	t.Cleanup(d2.closeRuns)
	d2.autoPass(context.Background())
	d2.runs.notifications.wg.Wait()
	if got := logged(t, rig.events, "auto-question"); !reflect.DeepEqual(got, want) {
		t.Errorf("a new daemon's pass notices = %v, want %v", got, want)
	}
}

// TestAutoPassStallNeedsEveryProject: with two auto-on projects, a question in
// the first stays held while the second project's ready slice fills the last
// free cloud slot. Once a second slot is free, nothing ready fills it, so the
// question is notified.
func TestAutoPassStallNeedsEveryProject(t *testing.T) {
	const key = "cli.example-key"
	pPath := filepath.Join(t.TempDir(), "p")
	// p plans nothing: it is the project with the question. Its plan is keyed to
	// its own path, and the project that runs the slice keeps the path runDaemon
	// gave it, which has the routes a run needs.
	// The inbox holds the question for p only: q's own inbox is empty.
	routes := append(refillAdjRoutes(refillNotFound),
		clitest.Route{Tool: "adj", Args: []string{"inbox", "--json", "--root", pPath}, Prefix: true, Stdout: `{"records":[` + blockerRecord(42, key, "S1") + `]}`},
		inboxRoute(),
		clitest.Route{Tool: "slicer", Args: []string{"plan-parallel", "--json", "--lean", "--root", pPath}, Prefix: true, Stdout: `{"width":4,"waves":[]}`},
		clitest.Route{Tool: "slicer", Args: []string{"ai", "relay", "--json", "--root", clitest.AnyArg}, File: filepath.Join("..", "..", "testdata", "cli", "slicer", "relay-v12.json")},
		clitest.Route{Tool: "slicer", Args: []string{"relay-run", "list", "--json", "--lean", "--root", clitest.AnyArg}, Stdout: `{"runs":[]}`})
	rig := newRefillRig(t, 1, refillPlan("S2"), []string{"S1", "S2"}, routes...)
	rig.withAdj(t)
	command, events := blockerNotify(t)
	autoEdit(t, rig.d, func(f *registry.File) {
		f.Projects[0].Name = "q"
		f.Projects[0].NotifyCommand = command
		p := f.Projects[0]
		p.Name, p.Path = "p", pPath
		f.Projects = []registry.Project{p, f.Projects[0]}
	})
	for _, proj := range []string{"p", "q"} {
		reg, err := rig.d.registered(proj)
		if err != nil {
			t.Fatal(err)
		}
		mkdirProject(t, reg.Path)
	}
	rig.d.cfg.Clock = blockerClock(t, 7)

	rig.d.autoPass(context.Background())
	rig.d.runs.notifications.wg.Wait()
	rig.expect(t, "S2")
	if got := logged(t, events, "auto-question"); len(got) != 0 {
		t.Fatalf("a question notified while q's slice held the last cloud slot: %v", got)
	}

	autoEdit(t, rig.d, func(f *registry.File) { f.GlobalCap = 2 })
	rig.d.autoPass(context.Background())
	rig.d.runs.notifications.wg.Wait()
	want := []string{"auto-question|p|S1: adj 42|ork status --project p"}
	if got := logged(t, events, "auto-question"); !reflect.DeepEqual(got, want) {
		t.Errorf("notices once a cloud slot is free = %v, want %v", got, want)
	}
}

// TestAutoPassSendsMorningSummaryOnce: the first pass at or after 08:00 sends one
// summary of the held questions for the projects that share a notify command. A
// later pass that day, also after a restart, sends none. A muted project is left
// out, and a morning with nothing held sends nothing.
func TestAutoPassSendsMorningSummaryOnce(t *testing.T) {
	clock := blockerClock(t, 7)
	rig := newBlockerRig(t, clock, blockerRecord(7, "cli.wait", "ZZ"))
	autoEdit(t, rig.d, func(f *registry.File) {
		q := f.Projects[0]
		q.Name, q.Path = "q", filepath.Join(rig.d.cfg.Paths.Dir, "q")
		f.Projects = append(f.Projects, q)
	})
	summary := func() []string { return logged(t, rig.events, "auto-summary") }

	rig.pass(t)
	if got := summary(); len(got) != 0 {
		t.Fatalf("a pass before 08:00 sent a summary: %v", got)
	}
	clock.Advance(time.Hour)
	rig.pass(t)
	want := []string{"auto-summary|p,q|p: 1 held, q: 1 held|ork status"}
	if got := summary(); !reflect.DeepEqual(got, want) {
		t.Fatalf("summary at 08:00 = %v, want %v", got, want)
	}
	rig.pass(t)
	d2 := New(rig.d.cfg)
	t.Cleanup(d2.cache.Close)
	t.Cleanup(d2.closeRuns)
	d2.autoPass(context.Background())
	d2.runs.notifications.wg.Wait()
	if got := summary(); !reflect.DeepEqual(got, want) {
		t.Errorf("a later pass the same day sent a summary: %v", got)
	}

	clock.Advance(24 * time.Hour)
	autoEdit(t, rig.d, func(f *registry.File) { f.Projects[1].Muted = true })
	rig.pass(t)
	want = append(want, "auto-summary|p|p: 1 held|ork status")
	if got := summary(); !reflect.DeepEqual(got, want) {
		t.Errorf("the next morning with q muted: summaries %v, want %v", got, want)
	}
}

// TestAutoPassSummarySendsNothingWhenNothingIsHeld: a morning with no open
// question sends no summary. ork:passes-on-base
func TestAutoPassSummarySendsNothingWhenNothingIsHeld(t *testing.T) {
	rig := newBlockerRig(t, blockerClock(t, 9))
	rig.pass(t)
	if got := logged(t, rig.events, "auto-summary"); len(got) != 0 {
		t.Errorf("a morning with nothing held sent %v", got)
	}
}

// TestStatusMarksBlockers: after a stalled pass, status marks the auto-on
// project's owner hold and the blocker adj record and paused question run. Once
// the cloud slots are full, or for an auto-off project, it marks no blocker.
func TestStatusMarksBlockers(t *testing.T) {
	rig := newBlockerRig(t, blockerClock(t, 12), blockerRecord(42, "cli.index-store", "S1"), blockerRecord(43, "tool-feedback.ork-1", "S1"))
	src := rig.d.cfg.Source.(*stubSource)
	src.snaps = map[string]source.Snapshot{"p": {
		Items: source.Result[[]slicercli.Item]{Value: []slicercli.Item{{ID: "S1"}}},
		Open: source.Result[[]adjcli.Record]{Value: []adjcli.Record{
			{ID: 42, Key: "cli.index-store", Refs: []string{"S1"}},
			{ID: 43, Key: "tool-feedback.ork-1", Refs: []string{"S1"}},
		}},
	}}
	p, err := rig.d.registered("p")
	if err != nil {
		t.Fatal(err)
	}
	notifyRun(t, rig.d.runs.deps.Store, p, "q1", runrec.StatePaused, "ready", &runrec.Pending{Kind: runrec.PendingQuestion, Reason: "ready"})
	// The owner answered q2: it waits for a slot, so it is no blocker.
	answered := notifyRun(t, rig.d.runs.deps.Store, p, "q2", runrec.StatePaused, "ready", &runrec.Pending{Kind: runrec.PendingQuestion, Reason: "ready"})
	if err := answered.Update(func(r *runrec.Record) { r.Resume = &runrec.ResumeRequest{Method: runrec.ResumeRetry, At: time.Now()} }); err != nil {
		t.Fatal(err)
	}
	setSpecQuestions(t, rig.d, engine.SpecQuestion{Text: "Which index format?"})
	rig.pass(t)
	status := func() ProjectStatus {
		t.Helper()
		res, err := rig.d.status(context.Background(), StatusParams{})
		if err != nil {
			t.Fatal(err)
		}
		return res.Projects[0]
	}
	blockers := func(p ProjectStatus) []string {
		var out []string
		for _, r := range p.Open {
			if r.Blocker {
				out = append(out, fmt.Sprint(r.ID))
			}
		}
		for _, r := range p.EngineRuns {
			if r.Blocker {
				out = append(out, r.ID)
			}
		}
		for _, q := range p.SpecQuestions {
			if q.Blocker {
				out = append(out, "spec "+q.Item)
			}
		}
		return out
	}

	got := status()
	if want := []string{"42", "q1", "spec S1"}; !got.OwnerHold || !reflect.DeepEqual(blockers(got), want) {
		t.Fatalf("after a stalled pass: owner_hold %t, blockers %v; want owner hold, %v", got.OwnerHold, blockers(got), want)
	}

	rig.d.runs.mu.Lock()
	rig.d.runs.specAheadSlots = 8
	rig.d.runs.mu.Unlock()
	if got := status(); !got.OwnerHold || len(blockers(got)) != 0 {
		t.Errorf("cloud slots full: owner_hold %t, blockers %v; want none", got.OwnerHold, blockers(got))
	}
	rig.d.runs.mu.Lock()
	rig.d.runs.specAheadSlots = 0
	rig.d.runs.mu.Unlock()

	autoEdit(t, rig.d, func(f *registry.File) { f.Projects[0].Auto = false })
	if got := status(); got.OwnerHold || len(blockers(got)) != 0 {
		t.Errorf("auto-off project: owner_hold %t, blockers %v; want none", got.OwnerHold, blockers(got))
	}
}

// TestStatusMarksNoBlockerBeforeAPass: a new daemon marks nothing until its
// first full pass.
func TestStatusMarksNoBlockerBeforeAPass(t *testing.T) {
	rig := newBlockerRig(t, blockerClock(t, 12), blockerRecord(42, "cli.index-store", "S1"))
	src := rig.d.cfg.Source.(*stubSource)
	src.snaps = map[string]source.Snapshot{"p": {Open: source.Result[[]adjcli.Record]{Value: []adjcli.Record{{ID: 42, Key: "cli.index-store", Refs: []string{"S1"}}}}}}
	res, err := rig.d.status(context.Background(), StatusParams{})
	if err != nil {
		t.Fatal(err)
	}
	if p := res.Projects[0]; !p.OwnerHold || p.Open[0].Blocker {
		t.Errorf("before a pass: owner_hold %t, record blocker %t; want the hold and no blocker", p.OwnerHold, p.Open[0].Blocker)
	}
}

// TestAutoPassNotifiesRecordAWaitingSpecCheckHolds: an adj record that a
// remembered spec check waits on holds work even when no listed slice names it,
// so it is a blocker once work stalls. A record nothing waits on stays held.
func TestAutoPassNotifiesRecordAWaitingSpecCheckHolds(t *testing.T) {
	rig := newBlockerRig(t, blockerClock(t, 9), blockerRecord(42, "cli.wait", "ZZ"), blockerRecord(44, "cli.plain"))
	rig.d.runs.mu.Lock()
	rig.d.runs.specs[specKey("p", "S1")] = specEntry{waitsOn: []int{42}}
	rig.d.runs.mu.Unlock()
	rig.pass(t)
	want := []string{"auto-question|p|adj 42|ork status --project p"}
	if got := logged(t, rig.events, "auto-question"); !reflect.DeepEqual(got, want) {
		t.Errorf("notices = %v, want %v", got, want)
	}
}

// TestAutoPassSendsNothingWhenTheSentStateIsNotSaved: a notice is recorded before
// it is sent, so a state that cannot be written sends none, and the pass reports
// the save failure.
func TestAutoPassSendsNothingWhenTheSentStateIsNotSaved(t *testing.T) {
	rig := newBlockerRig(t, blockerClock(t, 9), blockerRecord(42, "cli.index", "S1"))
	if err := os.MkdirAll(filepath.Join(rig.d.cfg.Paths.Dir, autoQuestionsFile), 0o700); err != nil {
		t.Fatal(err)
	}
	rig.pass(t)
	if got := logged(t, rig.events, "auto-question"); len(got) != 0 {
		t.Errorf("a notice was sent without its record: %v", got)
	}
	if got := autoReport(t, rig.d).Error; !strings.Contains(got, "record the owner questions sent") {
		t.Errorf("status error = %q, want the save failure", got)
	}
}

// TestAutoPassWaitsWhileADraftedSliceIsReady: a slice drafted in the pass with a
// ready spec check takes the free cloud slot, so the pass sends no question
// notice, even for an adj record that holds it.
func TestAutoPassWaitsWhileADraftedSliceIsReady(t *testing.T) {
	rig, _ := aheadRig(t, aheadPlan([]string{"R1", "R2"}, "S1"), aheadList("S1"),
		clitest.Route{Tool: "adj", Args: []string{"check"}, Prefix: true, Stdout: `{}`},
		inboxRoute(blockerRecord(42, "cli.index", "S1")))
	d := rig.d
	command, events := blockerNotify(t)
	d.cfg.Clock = blockerClock(t, 12)
	autoEdit(t, d, func(f *registry.File) {
		f.Projects[0].Auto = true
		f.Projects[0].Adj = true
		f.Projects[0].NotifyCommand = command
	})

	d.autoPass(context.Background())
	d.runs.notifications.wg.Wait()

	if report := autoReport(t, d); len(report.Projects) == 0 || !reflect.DeepEqual(report.Projects[0].Drafted, []string{"S1"}) {
		t.Fatalf("projects = %+v, want S1 drafted", report.Projects)
	}
	if got := logged(t, events, "auto-question"); len(got) != 0 {
		t.Errorf("a question notice while a drafted slice is ready: %v", got)
	}
}

// TestAutoPassNotifiesEachUnkeyedSpecQuestion: an unkeyed spec question is told
// apart by its text, so once the owner answers the first, a new question of the
// same item is notified too.
func TestAutoPassNotifiesEachUnkeyedSpecQuestion(t *testing.T) {
	rig := newBlockerRig(t, blockerClock(t, 12))
	setSpecQuestions(t, rig.d, engine.SpecQuestion{Text: "Which store holds the index?"})
	rig.pass(t)
	setSpecQuestions(t, rig.d, engine.SpecQuestion{Text: "Which index format?"})
	rig.pass(t)
	const want = "auto-question|p|S1: 1 open spec question|ork status --project p"
	if got := logged(t, rig.events, "auto-question"); !reflect.DeepEqual(got, []string{want, want}) {
		t.Errorf("notices = %v, want one per question", got)
	}
}

// TestAutoPassNotifiesBlockerOfAMutedProject: a muted project's blocker still
// reaches the owner once work stalls.
func TestAutoPassNotifiesBlockerOfAMutedProject(t *testing.T) {
	rig := newBlockerRig(t, blockerClock(t, 12), blockerRecord(42, "cli.index-store", "S1"))
	autoEdit(t, rig.d, func(f *registry.File) { f.Projects[0].Muted = true })
	rig.pass(t)
	want := []string{"auto-question|p|S1: adj 42|ork status --project p"}
	if got := logged(t, rig.events, "auto-question"); !reflect.DeepEqual(got, want) {
		t.Errorf("notices = %v, want %v", got, want)
	}
}

// TestAutoPassNotifiesBlockerDespiteAnUnreadableRunRecord: a run record that cannot
// be read is left out, and the questions of the readable runs and the morning
// summary still go.
func TestAutoPassNotifiesBlockerDespiteAnUnreadableRunRecord(t *testing.T) {
	rig := newBlockerRig(t, blockerClock(t, 9), blockerRecord(42, "cli.index-store", "S1"), blockerRecord(44, "cli.plain"))
	bad := filepath.Join(rig.d.runs.deps.Store.Dir, "bad")
	if err := os.MkdirAll(bad, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(bad, "run.json"), []byte(`{"version":2,"id":"bad"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	p, err := rig.d.registered("p")
	if err != nil {
		t.Fatal(err)
	}
	notifyRun(t, rig.d.runs.deps.Store, p, "q1", runrec.StatePaused, "ready", &runrec.Pending{Kind: runrec.PendingQuestion, Reason: "ready"})
	rig.pass(t)
	if got, want := logged(t, rig.events, "auto-question"), []string{"auto-question|p|S1: adj 42|ork status --project p"}; !reflect.DeepEqual(got, want) {
		t.Errorf("notices = %v, want %v", got, want)
	}
	if got := logged(t, rig.events, "question"); len(got) != 1 {
		t.Errorf("question notices = %v, want the readable run's one", got)
	}
	if got, want := logged(t, rig.events, "auto-summary"), []string{"auto-summary|p|p: 1 held|ork status"}; !reflect.DeepEqual(got, want) {
		t.Errorf("summary = %v, want %v", got, want)
	}
}

// TestAutoPassSkipsAnsweredQuestion: a run the owner answered waits for a slot, not
// for the owner. It is neither a blocker nor held, so it sends no question notice
// and the summary does not count it.
func TestAutoPassSkipsAnsweredQuestion(t *testing.T) {
	rig := newBlockerRig(t, blockerClock(t, 9), blockerRecord(44, "cli.plain"))
	p, err := rig.d.registered("p")
	if err != nil {
		t.Fatal(err)
	}
	run := notifyRun(t, rig.d.runs.deps.Store, p, "q1", runrec.StatePaused, "ready", &runrec.Pending{Kind: runrec.PendingQuestion, Reason: "ready"})
	if err := run.Update(func(r *runrec.Record) { r.Resume = &runrec.ResumeRequest{Method: runrec.ResumeRetry, At: time.Now()} }); err != nil {
		t.Fatal(err)
	}
	rig.pass(t)
	if got := logged(t, rig.events, "question"); len(got) != 0 {
		t.Errorf("a question notice for an answered run: %v", got)
	}
	if got, want := logged(t, rig.events, "auto-summary"), []string{"auto-summary|p|p: 1 held|ork status"}; !reflect.DeepEqual(got, want) {
		t.Errorf("summary = %v, want %v", got, want)
	}
}

// TestPendingQuestionDoesNotOverwriteAnAnsweredRun: a notice sent through a copy of
// a run that the owner answered after the copy was read claims nothing and saves
// nothing, so the daemon's run keeps the answer.
func TestPendingQuestionDoesNotOverwriteAnAnsweredRun(t *testing.T) {
	rig := newBlockerRig(t, blockerClock(t, 12))
	p, err := rig.d.registered("p")
	if err != nil {
		t.Fatal(err)
	}
	store := rig.d.runs.deps.Store
	run := notifyRun(t, store, p, "q1", runrec.StatePaused, "ready", &runrec.Pending{Kind: runrec.PendingQuestion, Reason: "ready"})
	rig.d.runs.mu.Lock()
	rig.d.runs.runs["q1"] = &managedRun{engine: engine.Load(rig.d.runDeps(p), p, run)}
	rig.d.runs.mu.Unlock()
	stale, err := store.Open("q1")
	if err != nil {
		t.Fatal(err)
	}
	if err := run.Update(func(r *runrec.Record) { r.State, r.Pending = runrec.StateImplement, nil }); err != nil {
		t.Fatal(err)
	}

	rig.d.pendingQuestionSender(stale, p)()
	rig.d.runs.notifications.wg.Wait()

	if got := logged(t, rig.events, "question"); len(got) != 0 {
		t.Errorf("a question notice for an answered run: %v", got)
	}
	reopened, err := store.Open("q1")
	if err != nil {
		t.Fatal(err)
	}
	if got := reopened.Snapshot().State; got != runrec.StateImplement {
		t.Errorf("the saved run is %q, want the answer's %q", got, runrec.StateImplement)
	}
}

// TestAutoPassSendsAQuestionOnceAfterALaterSave: the question notice is claimed on
// the run the daemon holds, so a later save of that run keeps the claim, and the
// next pass sends no second notice.
func TestAutoPassSendsAQuestionOnceAfterALaterSave(t *testing.T) {
	rig := newBlockerRig(t, blockerClock(t, 12))
	p, err := rig.d.registered("p")
	if err != nil {
		t.Fatal(err)
	}
	run := notifyRun(t, rig.d.runs.deps.Store, p, "q1", runrec.StatePaused, "ready", &runrec.Pending{Kind: runrec.PendingQuestion, Reason: "ready"})
	rig.d.runs.mu.Lock()
	rig.d.runs.runs["q1"] = &managedRun{engine: engine.Load(rig.d.runDeps(p), p, run)}
	rig.d.runs.mu.Unlock()
	rig.pass(t)
	if err := run.Update(func(r *runrec.Record) { r.Reason = "still waiting" }); err != nil {
		t.Fatal(err)
	}
	rig.pass(t)
	if got := logged(t, rig.events, "question"); len(got) != 1 {
		t.Errorf("question notices = %d, want 1 across two passes", len(got))
	}
}
