// SPDX-License-Identifier: GPL-3.0-or-later

package daemon

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/squalor-xyz/ork/internal/adjcli"
	"github.com/squalor-xyz/ork/internal/clitest"
	"github.com/squalor-xyz/ork/internal/engine"
	"github.com/squalor-xyz/ork/internal/ipc"
	"github.com/squalor-xyz/ork/internal/registry"
	"github.com/squalor-xyz/ork/internal/runrec"
)

func frictionRead(t *testing.T, d *Daemon, params string) (FrictionResult, string) {
	t.Helper()
	raw := request(t, d, MethodStatsFriction, params)
	var got FrictionResult
	if err := json.Unmarshal(raw, &got); err != nil {
		t.Fatalf("%v: %s", err, raw)
	}
	return got, string(raw)
}

func at(s string) time.Time {
	v, err := time.Parse(time.RFC3339, s)
	if err != nil {
		panic(err)
	}
	return v
}

func TestFrictionReportReadsRunRecords(t *testing.T) {
	d, store, p := runDaemon(t, nil)
	create := func(id, item, project string, ev ...runrec.FrictionEvent) {
		t.Helper()
		if _, err := store.Create(runrec.Record{
			ID: id, Project: project, Item: item, State: runrec.StateCommitted,
			Reason: "REPORT TEXT THAT MUST NOT TRAVEL", Friction: ev,
		}); err != nil {
			t.Fatal(err)
		}
	}
	create("r-new", "S2", p.Name,
		runrec.FrictionEvent{Kind: engine.FrictionMergeConflict, At: at("2026-11-30T12:00:00Z"), Seconds: 600},
		runrec.FrictionEvent{Kind: engine.FrictionFlakyRetry, At: at("2026-11-29T08:00:00Z"), Seconds: 30},
	)
	create("r-old", "S1", p.Name,
		runrec.FrictionEvent{Kind: engine.FrictionMergeConflict, At: at("2026-11-30T09:00:00Z"), Seconds: 300},
		runrec.FrictionEvent{Kind: engine.FrictionRebuildWait, At: at("2026-11-28T09:00:00Z"), Open: true},
	)
	create("r-other", "S3", "elsewhere", runrec.FrictionEvent{Kind: engine.FrictionStrayTracking, At: at("2026-11-30T10:00:00Z"), Seconds: 60})
	create("r-none", "S4", p.Name)

	got, raw := frictionRead(t, d, fmt.Sprintf(`{"project":%q}`, p.Name))
	var order []string
	for _, ev := range got.Events {
		order = append(order, ev.Run+"/"+ev.Kind)
	}
	want := []string{"r-old/rebuild-wait", "r-new/flaky-retry", "r-old/merge-conflict", "r-new/merge-conflict"}
	if !reflect.DeepEqual(order, want) {
		t.Fatalf("events %v, want %v (oldest first, newest last, this project's runs only)", order, want)
	}
	if got.Events[2].Item != "S1" || got.Events[2].Seconds != 300 {
		t.Errorf("event %+v lost its item or seconds", got.Events[2])
	}
	if totals := map[string]int{}; true {
		for _, x := range got.Totals {
			totals[x.Kind] = x.Count
		}
		if totals[engine.FrictionMergeConflict] != 2 || totals[engine.FrictionRebuildWait] != 1 || totals[engine.FrictionStrayTracking] != 0 {
			t.Errorf("totals %+v", got.Totals)
		}
	}
	// Two merge conflicts on 2026-11-30, one over 5 minutes each: one draft.
	if len(got.Drafts) != 1 || got.Drafts[0].Friction != engine.FrictionMergeConflict || !reflect.DeepEqual(got.Drafts[0].Runs, []string{"r-old", "r-new"}) {
		t.Errorf("drafts %+v", got.Drafts)
	}
	if len(got.Days) == 0 || len(got.Runs) == 0 {
		t.Errorf("days %+v runs %+v", got.Days, got.Runs)
	}
	if strings.Contains(raw, "REPORT TEXT") {
		t.Errorf("the reply carries record text: %s", raw)
	}
	var keys map[string]json.RawMessage
	if err := json.Unmarshal([]byte(raw), &keys); err != nil {
		t.Fatal(err)
	}
	var names []string
	for k := range keys {
		names = append(names, k)
	}
	sort.Strings(names)
	if want := []string{"days", "drafts", "events", "project", "runs", "totals"}; !reflect.DeepEqual(names, want) {
		t.Errorf("reply fields %v, want %v", names, want)
	}

	since, _ := frictionRead(t, d, fmt.Sprintf(`{"project":%q,"since":"2026-11-30"}`, p.Name))
	order = nil
	for _, ev := range since.Events {
		order = append(order, ev.Run+"/"+ev.Kind)
	}
	if want := []string{"r-old/merge-conflict", "r-new/merge-conflict"}; !reflect.DeepEqual(order, want) {
		t.Errorf("--since 2026-11-30 gave %v, want %v", order, want)
	}
	if since.Since != "2026-11-30" {
		t.Errorf("since %q", since.Since)
	}

	all, _ := frictionRead(t, d, `{}`)
	if len(all.Events) != 5 {
		t.Errorf("no project gave %d events, want all 5", len(all.Events))
	}
	if len(all.Drafts) != 1 || all.Drafts[0].State != "not asked" || all.Drafts[0].Where != "no registered project named ork" {
		t.Errorf("a read that names no project: %+v", all.Drafts)
	}
	empty, raw := frictionRead(t, d, `{"project":"nobody"}`)
	if len(empty.Events) != 0 || !strings.Contains(raw, `"events":[]`) {
		t.Errorf("an unknown project gave %s", raw)
	}
	create("r-ghost-a", "S9", "ghost", runrec.FrictionEvent{Kind: engine.FrictionMergeConflict, At: at("2026-11-30T13:00:00Z"), Seconds: 60})
	create("r-ghost-b", "S9", "ghost", runrec.FrictionEvent{Kind: engine.FrictionMergeConflict, At: at("2026-11-30T14:00:00Z"), Seconds: 60})
	ghost, _ := frictionRead(t, d, `{"project":"ghost"}`)
	if len(ghost.Drafts) != 1 || ghost.Drafts[0].State != "not asked" || ghost.Drafts[0].Where != "no registered project named ghost" {
		t.Errorf("an unregistered project: %+v", ghost.Drafts)
	}
	if got.Drafts[0].State != "not asked" || got.Drafts[0].Where != "p does not use adj" {
		t.Errorf("draft state %q where %q, want not asked and p does not use adj", got.Drafts[0].State, got.Drafts[0].Where)
	}
	if n := len(lastFake.CallsTo("adj")); n != 0 {
		t.Errorf("%d adj calls, want none", n)
	}
}

func TestFrictionReportRefusesABadDate(t *testing.T) {
	d, _, _ := runDaemon(t, nil)
	_, err := d.handle(context.Background(), MethodStatsFriction, json.RawMessage(`{"since":"yesterday"}`))
	if err == nil || ipc.ErrorOf(err).Code != CodeBadParams {
		t.Fatalf("error %v, want %s", err, CodeBadParams)
	}
}

// frictionAskDaemon is a daemon whose project p has adj, whose adj finds no
// key and answers every ask with record 12.
func frictionAskDaemon(t *testing.T) (*Daemon, *runrec.Store, registry.Project) {
	t.Helper()
	d, store, p := runDaemon(t, nil,
		clitest.Route{Tool: "adj", Args: []string{"contract", "--json"}, Prefix: true, Stdout: `{"contract":"adj-json v1","version":1,"pinned":null}`},
		clitest.Route{Tool: "adj", Args: []string{"check"}, Prefix: true, Stdout: `{}`},
		clitest.Route{Tool: "adj", Args: []string{"ask"}, Prefix: true, Stdout: "12\n"},
	)
	p.Adj = true
	if err := registry.Save(d.registryPath(), &registry.File{Version: registry.Version, Projects: []registry.Project{p}}); err != nil {
		t.Fatal(err)
	}
	d.runs.deps.Adj = adjcli.Client{Bin: lastFake.Bin("adj")}
	return d, store, p
}

func adjAsks() []clitest.Call {
	var out []clitest.Call
	for _, c := range lastFake.CallsTo("adj") {
		if c.Args[0] == "ask" {
			out = append(out, c)
		}
	}
	return out
}

// A run record that makes a kind repeat gets its draft asked in adj (adj 773,
// adj 774); one short event asks nothing.
func TestFrictionDraftIsAskedWhenARunRecordsARepeat(t *testing.T) {
	d, store, p := frictionAskDaemon(t)
	var runs []*runrec.Run
	for _, id := range []string{"r-a", "r-b"} {
		r, err := store.Create(runrec.Record{ID: id, Project: p.Name, Item: "S1", State: runrec.StatePaused})
		if err != nil {
			t.Fatal(err)
		}
		runs = append(runs, r)
	}
	add := func(r *runrec.Run, when string) {
		t.Helper()
		if err := r.Update(func(rec *runrec.Record) { rec.AddFriction(engine.FrictionMergeConflict, at(when), 60) }); err != nil {
			t.Fatal(err)
		}
	}
	add(runs[0], "2026-11-30T01:00:00Z")
	d.askFrictionDrafts(p.Name)
	if n := len(adjAsks()); n != 0 {
		t.Fatalf("one short event asked %d questions", n)
	}
	add(runs[1], "2026-11-30T02:00:00Z") // the second event of the day: the change asks
	deadline := time.Now().Add(5 * time.Second)
	for len(adjAsks()) == 0 && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	// Each friction change starts its own ask on a goroutine, and the fake adj
	// holds no key, so the goroutine of the first event can run after the second
	// event is written and ask the same draft too. Real adj holds the key after
	// the first ask. So the test requires an ask and that every ask is the same.
	asks := adjAsks()
	if len(asks) == 0 {
		t.Fatal("no adj ask call")
	}
	for _, a := range asks[1:] {
		if !slices.Equal(a.Args, asks[0].Args) {
			t.Fatalf("adj ask calls differ: %q and %q", asks[0].Args, a.Args)
		}
	}
	if !strings.Contains(strings.Join(asks[0].Args, "\x00"), "r-a, r-b") || !strings.HasPrefix(asks[0].Args[1], "Tool feedback (friction, ork): ") {
		t.Errorf("ask %q", asks[0].Args)
	}
}

// closeRuns joins a friction ask that is still calling adj. The ask writes
// its failure to stderr, so a later test that reads stderr must not see it.
func TestCloseRunsJoinsAFrictionAsk(t *testing.T) {
	hold := t.TempDir()
	release := filepath.Join(hold, "release")
	t.Cleanup(func() {
		os.WriteFile(release, []byte("x"), 0o644)
	})
	script := filepath.Join(t.TempDir(), "adj")
	body := "#!/bin/sh\ntouch \"$ORK_FRICTION_HOLD/started\"\nwhile [ ! -f \"$ORK_FRICTION_HOLD/release\" ]; do\n\tsleep 0.05\ndone\nprintf '12\\n'\n"
	if err := os.WriteFile(script, []byte(body), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("ORK_FRICTION_HOLD", hold)
	d, store, p := runDaemon(t, nil)
	p.Adj = true
	if err := registry.Save(d.registryPath(), &registry.File{Version: registry.Version, Projects: []registry.Project{p}}); err != nil {
		t.Fatal(err)
	}
	d.runs.deps.Adj = adjcli.Client{Bin: script}
	var runs []*runrec.Run
	for _, id := range []string{"r-a", "r-b"} {
		r, err := store.Create(runrec.Record{ID: id, Project: p.Name, Item: "S1", State: runrec.StatePaused})
		if err != nil {
			t.Fatal(err)
		}
		runs = append(runs, r)
	}
	add := func(r *runrec.Run, when string) {
		t.Helper()
		if err := r.Update(func(rec *runrec.Record) {
			rec.AddFriction(engine.FrictionMergeConflict, at(when), 60)
		}); err != nil {
			t.Fatal(err)
		}
	}
	add(runs[0], "2026-11-30T01:00:00Z")
	add(runs[1], "2026-11-30T02:00:00Z")
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		if _, err := os.Stat(filepath.Join(hold, "started")); err == nil {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if _, err := os.Stat(filepath.Join(hold, "started")); err != nil {
		t.Fatal("friction ask did not start adj")
	}
	done := make(chan struct{})
	go func() {
		d.closeRuns()
		close(done)
	}()
	select {
	case <-done:
		t.Fatal("closeRuns returned while the friction ask was still running")
	case <-time.After(300 * time.Millisecond):
	}
	if err := os.WriteFile(release, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	select {
	case <-done:
	case <-time.After(3 * time.Second):
		t.Fatal("closeRuns did not return after the friction ask finished")
	}
}

// Two merge conflicts on one UTC date, in a project that uses adj, come back
// as one open draft. The read checks that ask key and does not ask.
func TestFrictionReportShowsAnOpenDraftFromAdj(t *testing.T) {
	ask := engine.ToolFeedbackAskKey(engine.ToolFeedbackKey("ork", "friction", engine.FrictionProposal(engine.FrictionMergeConflict)))
	d, store, p := runDaemon(t, nil,
		clitest.Route{Tool: "adj", Args: []string{"check"}, Prefix: true, Stdout: fmt.Sprintf(`{"open":[{"id":3,"key":%q,"status":"open"}]}`, ask)},
		clitest.Route{Tool: "adj", Args: []string{"ask"}, Prefix: true, Stdout: "12\n"},
	)
	p.Adj = true
	if err := registry.Save(d.registryPath(), &registry.File{Version: registry.Version, Projects: []registry.Project{p}}); err != nil {
		t.Fatal(err)
	}
	d.runs.deps.Adj = adjcli.Client{Bin: lastFake.Bin("adj")}
	before, _ := frictionRead(t, d, fmt.Sprintf(`{"project":%q}`, p.Name))
	if len(before.Drafts) != 0 || len(lastFake.CallsTo("adj")) != 0 {
		t.Fatalf("no events: drafts %+v, adj calls %d", before.Drafts, len(lastFake.CallsTo("adj")))
	}
	for i, id := range []string{"r-a", "r-b"} {
		if _, err := store.Create(runrec.Record{
			ID: id, Project: p.Name, Item: "S1", State: runrec.StateCommitted,
			Friction: []runrec.FrictionEvent{{Kind: engine.FrictionMergeConflict, At: at(fmt.Sprintf("2026-11-30T0%d:00:00Z", i+1)), Seconds: 60}},
		}); err != nil {
			t.Fatal(err)
		}
	}
	got, _ := frictionRead(t, d, fmt.Sprintf(`{"project":%q}`, p.Name))
	want := fmt.Sprintf("Needs you in ork status, adj inbox --root %s, key %s", p.Path, ask)
	if len(got.Drafts) != 1 || got.Drafts[0].State != "open" || got.Drafts[0].Where != want {
		t.Fatalf("draft %+v, want open where %q", got.Drafts, want)
	}
	var checks, asks int
	for _, c := range lastFake.CallsTo("adj") {
		switch c.Args[0] {
		case "check":
			checks++
			if c.Args[1] != ask || !slices.Contains(c.Args, p.Path) {
				t.Errorf("adj check %q, want key %s at %s", c.Args, ask, p.Path)
			}
		case "ask":
			asks++
		}
	}
	if checks != 1 || asks != 0 {
		t.Errorf("adj check %d ask %d, want one check and no ask", checks, asks)
	}
}

// A check that fails is the read's error, and the draft ask prints it and
// asks nothing.
func TestFrictionReportReturnsTheAdjCheckError(t *testing.T) {
	d, store, p := runDaemon(t, nil,
		clitest.Route{Tool: "adj", Args: []string{"check"}, Prefix: true, Exit: 2, Stderr: "adj broke"},
		clitest.Route{Tool: "adj", Args: []string{"ask"}, Prefix: true, Stdout: "12\n"},
	)
	p.Adj = true
	if err := registry.Save(d.registryPath(), &registry.File{Version: registry.Version, Projects: []registry.Project{p}}); err != nil {
		t.Fatal(err)
	}
	d.runs.deps.Adj = adjcli.Client{Bin: lastFake.Bin("adj")}
	for _, id := range []string{"r-a", "r-b"} {
		if _, err := store.Create(runrec.Record{
			ID: id, Project: p.Name, Item: "S1", State: runrec.StateCommitted,
			Friction: []runrec.FrictionEvent{{Kind: engine.FrictionMergeConflict, At: at("2026-11-30T01:00:00Z"), Seconds: 60}},
		}); err != nil {
			t.Fatal(err)
		}
	}
	_, err := d.handle(context.Background(), MethodStatsFriction, json.RawMessage(fmt.Sprintf(`{"project":%q}`, p.Name)))
	if err == nil || !strings.Contains(err.Error(), "adj broke") {
		t.Fatalf("error %v, want the adj check error", err)
	}
	stderr := captureRunErrors(t, func() { d.askFrictionDrafts(p.Name) })
	if !strings.Contains(stderr, "friction drafts: ") || !strings.Contains(stderr, "adj broke") {
		t.Errorf("stderr %q, want friction drafts and the check error", stderr)
	}
	if n := len(adjAsks()); n != 0 {
		t.Errorf("%d adj ask calls, want none", n)
	}
}

// A rebuild wait is closed when the successor daemon resumes the run.
func TestRebuildResumeClosesTheRebuildWaitEvent(t *testing.T) {
	started := make(chan engine.Request, 1)
	d, store, p := runDaemon(t, rebuildResumeRunner(started))
	rebuildResumeRecord(t, store, p, true)
	r, err := store.Open("rebuild")
	if err != nil {
		t.Fatal(err)
	}
	if err := r.Update(func(rec *runrec.Record) {
		rec.OpenFriction(engine.FrictionRebuildWait, time.Now().UTC().Add(-5*time.Minute))
	}); err != nil {
		t.Fatal(err)
	}
	recoverRebuildDaemon(t, d)
	select {
	case <-started:
	case <-time.After(2 * time.Second):
		t.Fatal("marked run did not resume")
	}
	r, err = store.Open("rebuild")
	if err != nil {
		t.Fatal(err)
	}
	got := r.Snapshot().Friction
	if len(got) != 1 || got[0].Open || got[0].Seconds < 299 || got[0].Seconds > 400 {
		t.Fatalf("friction %+v, want the rebuild wait closed at about 300 seconds", got)
	}
}
