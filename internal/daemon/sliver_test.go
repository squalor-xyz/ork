// SPDX-License-Identifier: GPL-3.0-or-later

package daemon

import (
	"context"
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/squalor-xyz/ork/internal/clitest"
	"github.com/squalor-xyz/ork/internal/engine"
	"github.com/squalor-xyz/ork/internal/ipc"
	"github.com/squalor-xyz/ork/internal/runrec"
)

// sliverRoutes makes slicer call a sliver a sliver: recommend sets the flag,
// show names the parent, and list --parent returns the parent's slivers in order.
func sliverRoutes(parent string, ids ...string) []clitest.Route {
	roles := `{"sliver":true,"roles":[{"role":"implementer","row":{"agent":"Claude Code","model":"haiku","reasoning":"xhigh"}},{"role":"reviewer","row":{"agent":"Claude Code","model":"opus","reasoning":"medium"}},{"role":"architect","row":null,"alternatives":[]}]}`
	// The parent is open: a sliver plan reads it to see whether it is done (S1792).
	routes := []clitest.Route{{Tool: "slicer", Args: []string{"show", parent}, Prefix: true, Stdout: `{"id":"` + parent + `","status":"open","title":"t"}`}}
	var items []string
	for _, id := range ids {
		routes = append(routes,
			clitest.Route{Tool: "slicer", Args: []string{"relay-roles", "recommend", id}, Prefix: true, Stdout: roles},
			clitest.Route{Tool: "slicer", Args: []string{"show", id}, Prefix: true, Stdout: `{"id":"` + id + `","fields":{"parent":"` + parent + `"},"title":"t","slice":{"sections":[{"heading":"Git","body":"One commit."}]}}`})
		items = append(items, `{"id":"`+id+`","fields":{"parent":"`+parent+`"}}`)
	}
	routes = append(routes, clitest.Route{Tool: "slicer", Args: []string{"list", "--parent", parent}, Prefix: true, Stdout: "[" + strings.Join(items, ",") + "]"})
	return routes
}

// A sliver with a parent plans and records the parent, whether it is started
// alone or as one of the parent's chain.
func TestSliverPlansWithItsParentLink(t *testing.T) {
	d, _, _ := runDaemon(t, nil, sliverRoutes("S1", "S1a", "S1b")...)
	lone := string(request(t, d, MethodRunPlan, `{"project":"p","item":"S1a"}`))
	if !strings.Contains(lone, `"parent":"S1"`) {
		t.Fatalf("a sliver plan does not record its parent: %s", lone)
	}
	chain := string(request(t, d, MethodRunPlan, `{"project":"p","item":"S1","slivers":true}`))
	for _, want := range []string{`"parent":"S1"`, `"item":"S1a"`, `"item":"S1b"`} {
		if !strings.Contains(chain, want) {
			t.Fatalf("a sliver chain plan does not record %s: %s", want, chain)
		}
	}
	if strings.Index(chain, `"item":"S1a"`) > strings.Index(chain, `"item":"S1b"`) {
		t.Fatalf("slivers are not in slicer's order: %s", chain)
	}
}

// A sliver whose parent slicer does not name runs as a standalone slice, with a
// plan warning and no parent (S1792).
func TestSliverWithNoParentRunsStandalone(t *testing.T) {
	routes := sliverRoutes("S1", "S1a")
	for i, route := range routes {
		if route.Args[0] == "show" && route.Args[1] == "S1a" {
			routes[i].Stdout = `{"id":"S1a","fields":{"parent":""},"title":"t","slice":{"sections":[{"heading":"Git","body":"One commit."}]}}`
		}
	}
	d, _, _ := runDaemon(t, nil, routes...)
	var plan RunPlan
	if err := json.Unmarshal(request(t, d, MethodRunPlan, `{"project":"p","item":"S1a"}`), &plan); err != nil {
		t.Fatal(err)
	}
	if plan.Parent != "" || !strings.Contains(strings.Join(plan.Warnings, "\n"), "runs as a standalone slice") {
		t.Fatalf("a sliver with no parent plans parent %q, warnings %q; want no parent and a standalone warning", plan.Parent, plan.Warnings)
	}
}

// A sliver whose parent is done runs as a standalone slice in its own worktree
// and branch, with a plan warning (S1792).
func TestSliverOfADoneParentRunsStandalone(t *testing.T) {
	doneParent := clitest.Route{Tool: "slicer", Args: []string{"show", "S1"}, Prefix: true, Stdout: `{"id":"S1","status":"done","title":"t","slice":{"sections":[{"heading":"Git","body":"One commit."}]}}`}
	w := newWaveRigRoutes(t, 10, 0, append([]clitest.Route{doneParent}, sliverRoutes("S1", "S1a")...)...)
	var plan RunPlan
	if err := json.Unmarshal(request(t, w.d, MethodRunPlan, `{"project":"p","item":"S1a"}`), &plan); err != nil {
		t.Fatal(err)
	}
	if plan.Parent != "" || !strings.Contains(strings.Join(plan.Warnings, "\n"), "runs as a standalone slice") {
		t.Fatalf("a sliver of a done parent plans parent %q, warnings %q; want no parent and a standalone warning", plan.Parent, plan.Warnings)
	}
	var rec runrec.Record
	if err := json.Unmarshal(request(t, w.d, MethodRunStart, `{"project":"p","item":"S1a"}`), &rec); err != nil {
		t.Fatal(err)
	}
	if want := filepath.Join(w.p.Path, ".worktrees", "S1a"); rec.Worktree != want || rec.Branch != "S1a" {
		t.Fatalf("sliver of a done parent worktree %q branch %q, want its own worktree %q branch S1a", rec.Worktree, rec.Branch, want)
	}
}

// A chain of a done parent runs in the parent's worktree with no standalone
// warning: the standalone rule covers single slivers only (S1792, adj 1150).
func TestSliverChainOfDoneParentHasNoStandaloneWarning(t *testing.T) {
	doneParent := clitest.Route{Tool: "slicer", Args: []string{"show", "S1"}, Prefix: true, Stdout: `{"id":"S1","status":"done","title":"t","slice":{"sections":[{"heading":"Git","body":"One commit."}]}}`}
	d, _, p := runDaemon(t, nil, append([]clitest.Route{doneParent}, sliverRoutes("S1", "S1a", "S1b")...)...)
	var plan RunPlan
	if err := json.Unmarshal(request(t, d, MethodRunPlan, `{"project":"p","item":"S1","slivers":true}`), &plan); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(strings.Join(plan.Warnings, "\n"), "runs as a standalone slice") {
		t.Fatalf("a chain of a done parent warns it runs standalone: %q", plan.Warnings)
	}
	if want := filepath.Join(p.Path, ".worktrees", "S1"); plan.Parent != "S1" || plan.Worktree != want {
		t.Fatalf("a chain of a done parent plans parent %q worktree %q, want parent S1 in %q", plan.Parent, plan.Worktree, want)
	}
}

// A sliver run uses the parent's worktree and branch (record 124).
func TestSliverRunsInTheParentWorktree(t *testing.T) {
	w := newWaveRigRoutes(t, 10, 0, sliverRoutes("S1", "S1a")...)
	raw := request(t, w.d, MethodRunStart, `{"project":"p","item":"S1a"}`)
	var rec runrec.Record
	if err := json.Unmarshal(raw, &rec); err != nil {
		t.Fatal(err)
	}
	want := filepath.Join(w.p.Path, ".worktrees", "S1")
	if rec.Worktree != want || rec.Branch != "S1" {
		t.Fatalf("sliver worktree %q branch %q, want parent worktree %q branch S1", rec.Worktree, rec.Branch, want)
	}
}

// A missing cited path in a later sliver fails the start before the chain
// creates a run (adj 1029).
func TestSliverChainChecksEveryCitedPathFirst(t *testing.T) {
	// A TMPDIR under ~/.local would make the dot-entry rule drop the path.
	t.Setenv("HOME", t.TempDir())
	gone := filepath.Join(t.TempDir(), "gone.md")
	routes := sliverRoutes("S1", "S1a", "S1b")
	for i, route := range routes {
		if route.Args[0] == "show" && route.Args[1] == "S1b" {
			routes[i].Stdout = `{"id":"S1b","fields":{"parent":"S1"},"title":"t","slice":{"sections":[{"heading":"Why","body":"` + "`" + gone + "`" + `"},{"heading":"Git","body":"One commit."}]}}`
		}
	}
	w := newWaveRigRoutes(t, 10, 0, routes...)
	_, err := w.d.handle(context.Background(), MethodRunStart, json.RawMessage(`{"project":"p","item":"S1","slivers":true}`))
	if err == nil || !strings.Contains(err.Error(), "S1b cites paths that do not exist: "+gone) {
		t.Fatalf("start: %v, want S1b's missing %s", err, gone)
	}
	runs, err := w.store.List()
	if err != nil {
		t.Fatal(err)
	}
	for _, run := range runs {
		t.Errorf("run left behind: %s %s", run.Snapshot().Item, run.Snapshot().State)
	}
}

// Every record of a chain keeps --review-each-sliver. Without the flag it is
// false and the record's JSON has no key for it (adj 1066).
func TestSliverChainRecordsReviewEachSliver(t *testing.T) {
	for _, each := range []bool{true, false} {
		params, err := json.Marshal(RunParams{Project: "p", Item: "S1", Slivers: true, ReviewEachSliver: each})
		if err != nil {
			t.Fatal(err)
		}
		w := newWaveRigRoutes(t, 10, 0, sliverRoutes("S1", "S1a", "S1b")...)
		if _, err := w.d.handle(context.Background(), MethodRunStart, params); err != nil {
			t.Fatal(err)
		}
		runs, err := w.store.List()
		if err != nil {
			t.Fatal(err)
		}
		if len(runs) != 2 {
			t.Fatalf("%d runs, want the 2 slivers", len(runs))
		}
		for _, run := range runs {
			rec := run.Snapshot()
			raw, err := json.Marshal(rec)
			if err != nil {
				t.Fatal(err)
			}
			if rec.ReviewEachSliver != each || strings.Contains(string(raw), `"review_each_sliver"`) != each {
				t.Errorf("review each %t: sliver %s records %t: %s", each, rec.Item, rec.ReviewEachSliver, raw)
			}
		}
	}
}

// A second sliver of one parent does not start until the first run ends.
func TestSecondSliverWaitsForTheFirst(t *testing.T) {
	w := newWaveRigRoutes(t, 10, 0, sliverRoutes("S1", "S1a", "S1b")...)
	first := w.start(t, "S1a")
	select {
	case <-w.started:
	case <-time.After(testWait):
		t.Fatal("first sliver did not start")
	}
	second := w.start(t, "S1b")
	if second.State != runrec.StateQueued {
		t.Fatalf("second sliver of S1 started (%s) before the first run ended", second.State)
	}
	w.expectNoStart(t)
	if _, err := w.d.ownerRun(context.Background(), MethodRunStop, RunAction{Run: first.ID}); err != nil {
		t.Fatal(err)
	}
	waitState(t, w.store, first.ID, runrec.StateStopped)
	deadline := time.Now().Add(testWait)
	for time.Now().Before(deadline) {
		run, err := w.store.Open(second.ID)
		if err == nil && run.Snapshot().State != runrec.StateQueued {
			return
		}
		time.Sleep(time.Millisecond)
	}
	t.Fatal("second sliver stayed queued after the first run ended")
}

// With the project cap at 1, the chain's first sliver runs and the second waits.
func TestProjectCapHoldsSliverRuns(t *testing.T) {
	w := newWaveRigRoutes(t, 10, 1, sliverRoutes("S1", "S1a", "S1b")...)
	if _, err := w.d.handle(context.Background(), MethodRunStart, json.RawMessage(`{"project":"p","item":"S1","slivers":true}`)); err != nil {
		t.Fatal(err)
	}
	runs, err := w.store.List()
	if err != nil {
		t.Fatal(err)
	}
	var first, second runrec.Record
	for _, run := range runs {
		rec := run.Snapshot()
		switch rec.Item {
		case "S1a":
			first = rec
		case "S1b":
			second = rec
		}
	}
	if first.ID == "" || second.ID == "" || first.State == runrec.StateQueued || second.State != runrec.StateQueued {
		t.Fatalf("project cap 1 queues the second sliver and runs the first: first %s %q, second %s %q", first.Item, first.State, second.Item, second.State)
	}
	fb, _ := json.Marshal(first)
	sb, _ := json.Marshal(second)
	if !strings.Contains(string(fb), `"chain":`) || !strings.Contains(string(sb), `"chain":"`+firstChain(fb)+`"`) {
		t.Fatalf("the two slivers are not one chain: %s %s", fb, sb)
	}
}

// S1638: a pending daemon restart queues the whole chain, including the first
// sliver, with room in every cap. The first starts when the restart is over.
func TestRebuildPendingQueuesASliverChain(t *testing.T) {
	w := newWaveRigRoutes(t, 10, 0, sliverRoutes("S1", "S1a", "S1b")...)
	w.setRebuild(w.p.Path, RebuildDraining)
	if _, err := w.d.handle(context.Background(), MethodRunStart, json.RawMessage(`{"project":"p","item":"S1","slivers":true}`)); err != nil {
		t.Fatal(err)
	}
	runs, err := w.store.List()
	if err != nil {
		t.Fatal(err)
	}
	if len(runs) != 2 {
		t.Fatalf("%d runs, want the 2 slivers", len(runs))
	}
	for _, run := range runs {
		if rec := run.Snapshot(); rec.State != runrec.StateQueued {
			t.Fatalf("sliver %s is %s while a restart is pending, want queued", rec.Item, rec.State)
		}
	}
	w.expectNoStart(t)
	w.setRebuild("", "")
	w.d.startQueuedAfterLand()
	w.expectStart(t, "S1")
}

// firstChain is the chain id in a run record's JSON, or "".
func firstChain(raw []byte) string {
	var rec struct {
		Chain string `json:"chain"`
	}
	json.Unmarshal(raw, &rec)
	return rec.Chain
}

// chainRecord is one sliver of chain-1 in the parent's worktree.
func chainRecord(w *waveRig, id, item string, index int, state string) runrec.Record {
	return runrec.Record{ID: id, Project: "p", Item: item, Parent: "S1", Chain: "chain-1", SliverIndex: index, SliverCount: 2, State: state,
		Wave: "wave-x", Worktree: filepath.Join(w.p.Path, ".worktrees", "S1"), Branch: "S1",
		Lineup: map[string][]runrec.LineupEntry{engine.RoleImplementer: {{Vendor: "claude", Model: "haiku"}}, engine.RoleReviewer: {{Vendor: "claude", Model: "opus"}}}}
}

// A stopped sliver keeps the chain's worktree and branch for a retry. After a
// restart the later sliver of its chain, and any other run on that worktree,
// stay queued.
func TestStoppedChainStaysQueuedAfterARestart(t *testing.T) {
	w := newWaveRigRoutes(t, 10, 0, sliverRoutes("S1", "S1a", "S1b", "S1x")...)
	base := time.Date(2026, 10, 20, 9, 0, 0, 0, time.UTC)
	for i, rec := range []runrec.Record{chainRecord(w, "run-a", "S1a", 1, runrec.StateStopped), chainRecord(w, "run-b", "S1b", 2, runrec.StateQueued), {ID: "run-x", Project: "p", Item: "S1x", Parent: "S1", State: runrec.StateQueued, Wave: "wave-x",
		Worktree: filepath.Join(w.p.Path, ".worktrees", "S1"), Branch: "S1",
		Lineup: map[string][]runrec.LineupEntry{engine.RoleImplementer: {{Vendor: "claude", Model: "haiku"}}, engine.RoleReviewer: {{Vendor: "claude", Model: "opus"}}}}} {
		w.store.Now = func() time.Time { return base.Add(time.Duration(i) * time.Minute) }
		if _, err := w.store.Create(rec); err != nil {
			t.Fatal(err)
		}
	}
	if err := w.d.recoverRuns(context.Background()); err != nil {
		t.Fatal(err)
	}
	w.expectNoStart(t)
	for _, id := range []string{"run-b", "run-x"} {
		if rec := w.record(t, id); rec.State != runrec.StateQueued {
			t.Fatalf("%s is %s after the restart, want queued behind the stopped sliver", id, rec.State)
		}
	}
}

// A chain between two slivers keeps its one slot: the first is committed, the
// second waits, and a run of another item does not take the slot in the gap.
func TestChainKeepsItsSlotBetweenSlivers(t *testing.T) {
	w := newWaveRigRoutes(t, 1, 0, sliverRoutes("S1", "S1a", "S1b")...)
	for _, rec := range []runrec.Record{chainRecord(w, "run-a", "S1a", 1, runrec.StateCommitted), chainRecord(w, "run-b", "S1b", 2, runrec.StateQueued)} {
		run, err := w.store.Create(rec)
		if err != nil {
			t.Fatal(err)
		}
		w.d.runs.runs[rec.ID] = &managedRun{engine: engine.Load(w.d.runDeps(w.p), w.p, run)}
	}
	other := w.start(t, "S9")
	if other.State != runrec.StateQueued {
		t.Fatalf("another run took the slot between two slivers of a chain: %s", other.State)
	}
}

// The gap between two slivers keeps its slot across a restart: the committed
// first sliver and the queued second are recovered, and an older run of
// another item does not take the only slot.
func TestChainKeepsItsSlotAcrossARestart(t *testing.T) {
	w := newWaveRigRoutes(t, 1, 0, sliverRoutes("S1", "S1a", "S1b")...)
	base := time.Date(2026, 10, 20, 9, 0, 0, 0, time.UTC)
	other := runrec.Record{ID: "run-o", Project: "p", Item: "S9", State: runrec.StateQueued, Wave: "wave-x",
		Worktree: filepath.Join(w.p.Path, ".worktrees", "S9"), Branch: "S9",
		Lineup: map[string][]runrec.LineupEntry{engine.RoleImplementer: {{Vendor: "claude", Model: "haiku"}}, engine.RoleReviewer: {{Vendor: "claude", Model: "opus"}}}}
	for i, rec := range []runrec.Record{other, chainRecord(w, "run-a", "S1a", 1, runrec.StateCommitted), chainRecord(w, "run-b", "S1b", 2, runrec.StateQueued)} {
		w.store.Now = func() time.Time { return base.Add(time.Duration(i) * time.Minute) }
		if _, err := w.store.Create(rec); err != nil {
			t.Fatal(err)
		}
	}
	if err := w.d.recoverRuns(context.Background()); err != nil {
		t.Fatal(err)
	}
	// The chain's next sliver takes the slot it holds; the older run waits.
	w.expectStart(t, "S1")
	if rec := w.record(t, "run-o"); rec.State != runrec.StateQueued {
		t.Fatalf("an older run took the chain's slot across the restart: %s", rec.State)
	}
}

func TestSpecCheckOfAChainIgnoresItsOwnSlivers(t *testing.T) {
	deps := clitest.Route{Tool: "slicer", Args: []string{"deps", "S1"}, Prefix: true, Stdout: `{"id":"S1","blocked_by":["S1a","S1b"]}`}
	d, _, _ := runDaemon(t, nil, append([]clitest.Route{deps}, sliverRoutes("S1", "S1a", "S1b")...)...)
	if _, err := d.handle(context.Background(), MethodSpecCheck, json.RawMessage(`{"project":"p","items":["S1"],"slivers":["S1"]}`)); err != nil {
		t.Fatalf("chain spec check refused by its own slivers: %v", err)
	}
	extra := clitest.Route{Tool: "slicer", Args: []string{"deps", "S1"}, Prefix: true, Stdout: `{"id":"S1","blocked_by":["S1a","S1b","S9"]}`}
	d2, _, _ := runDaemon(t, nil, append([]clitest.Route{extra}, sliverRoutes("S1", "S1a", "S1b")...)...)
	_, err := d2.handle(context.Background(), MethodSpecCheck, json.RawMessage(`{"project":"p","items":["S1"],"slivers":["S1"]}`))
	if err == nil || ipc.ErrorOf(err).Code != CodeRefused || !strings.Contains(ipc.ErrorOf(err).Message, "S9") || strings.Contains(ipc.ErrorOf(err).Message, "S1a") || strings.Contains(ipc.ErrorOf(err).Message, "S1b") {
		t.Fatalf("chain with another blocker: %v, want refusal naming S9 only", err)
	}
	d3, _, _ := runDaemon(t, nil, append([]clitest.Route{deps}, sliverRoutes("S1", "S1a", "S1b")...)...)
	_, err = d3.handle(context.Background(), MethodSpecCheck, json.RawMessage(`{"project":"p","items":["S1"]}`))
	if err == nil || ipc.ErrorOf(err).Code != CodeRefused || !strings.Contains(ipc.ErrorOf(err).Message, "S1a") {
		t.Fatalf("whole run with open slivers: %v, want refusal naming S1a", err)
	}
	// A local implementer on an already carved parent is not blocked by its
	// own slivers, even without asking for the chain (runs.go IsLocalRun).
	localLaunchers(t)
	sizeM := clitest.Route{Tool: "slicer", Args: []string{"show", "S1"}, Prefix: true, Stdout: `{"id":"S1","fields":{"size":"M","effort":1},"title":"t"}`}
	d4, _, proj4 := runDaemon(t, nil, append([]clitest.Route{deps, sizeM}, sliverRoutes("S1", "S1a", "S1b")...)...)
	if err := d4.blockedItems(context.Background(), proj4, []RunParams{{Project: "p", Item: "S1", Lineup: localImplementer}}); err != nil {
		t.Fatalf("local run of an already carved parent blocked by its own slivers: %v", err)
	}
}

// A sliver occupies a global-cap slot. Cap 1 leaves the next run queued.
func TestGlobalCapCountsSliverRuns(t *testing.T) {
	w := newWaveRigRoutes(t, 1, 0, sliverRoutes("S1", "S1a")...)
	raw := request(t, w.d, MethodRunStart, `{"project":"p","item":"S1a"}`)
	other := w.start(t, "S9")
	if !strings.Contains(string(raw), `"parent":"S1"`) || other.State != runrec.StateQueued {
		t.Fatalf("global cap 1 did not count the sliver: record %s, next run %s", raw, other.State)
	}
}

// A carved sliver keeps its instructions under Failing tests, so an empty
// Implement section alone does not refuse it (S2197); a sliver with no
// Failing tests text is still refused.
func TestSliverStartsWithAnEmptyImplement(t *testing.T) {
	routes := sliverRoutes("S1", "S1a", "S1b")
	for i, route := range routes {
		if route.Args[0] == "show" && (route.Args[1] == "S1a" || route.Args[1] == "S1b") {
			routes[i].Stdout = `{"id":"` + route.Args[1] + `","unspecified":["Implement"],"fields":{"parent":"S1"},"title":"t","slice":{"sections":[{"heading":"Failing tests","body":"` + "`TestExample`" + ` must pass."},{"heading":"Git","body":"One commit."}]}}`
		}
	}
	w := newWaveRigRoutes(t, 10, 0, routes...)
	var plan RunPlan
	if err := json.Unmarshal(request(t, w.d, MethodRunPlan, `{"project":"p","item":"S1","slivers":true}`), &plan); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(strings.Join(plan.Warnings, "\n"), "as unspecified") {
		t.Fatalf("plan warns about an empty Implement on a carved sliver: %q", plan.Warnings)
	}
	if _, err := w.d.handle(context.Background(), MethodRunStart, json.RawMessage(`{"project":"p","item":"S1","slivers":true}`)); err != nil {
		t.Fatalf("start: %v", err)
	}
	runs, err := w.store.List()
	if err != nil {
		t.Fatal(err)
	}
	if len(runs) != 2 {
		t.Fatalf("%d runs, want the 2 slivers", len(runs))
	}
	routes = sliverRoutes("S1", "S1a")
	for i, route := range routes {
		if route.Args[0] == "show" && route.Args[1] == "S1a" {
			routes[i].Stdout = `{"id":"S1a","unspecified":["Implement","Failing tests"],"fields":{"parent":"S1"},"title":"t","slice":{"sections":[{"heading":"Git","body":"One commit."}]}}`
		}
	}
	w = newWaveRigRoutes(t, 10, 0, routes...)
	_, err = w.d.handle(context.Background(), MethodRunStart, json.RawMessage(`{"project":"p","item":"S1a"}`))
	if err == nil || ipc.ErrorOf(err).Code != CodeRefused {
		t.Fatalf("start: %v, want refusal", err)
	}
	runs, err = w.store.List()
	if err != nil {
		t.Fatal(err)
	}
	if len(runs) != 0 {
		t.Fatalf("%d runs, want none", len(runs))
	}
}
