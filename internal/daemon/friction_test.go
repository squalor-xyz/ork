// SPDX-License-Identifier: GPL-3.0-or-later

package daemon

import (
	"context"
	"encoding/json"
	"fmt"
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
	empty, raw := frictionRead(t, d, `{"project":"nobody"}`)
	if len(empty.Events) != 0 || !strings.Contains(raw, `"events":[]`) {
		t.Errorf("an unknown project gave %s", raw)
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
