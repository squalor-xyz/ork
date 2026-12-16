// SPDX-License-Identifier: GPL-3.0-or-later

package daemon

import (
	"encoding/json"
	"reflect"
	"testing"

	"github.com/squalor-xyz/ork/internal/clitest"
	"github.com/squalor-xyz/ork/internal/registry"
	"github.com/squalor-xyz/ork/internal/slicercli"
)

func nextItems() []slicercli.Item {
	return []slicercli.Item{
		{ID: "A", Fields: slicercli.Fields{ReleaseTarget: "v1.2", Wave: 1}},
		{ID: "B", Fields: slicercli.Fields{ReleaseTarget: "v1.2", Wave: 1}},
		{ID: "C", Fields: slicercli.Fields{ReleaseTarget: "v1.2", Wave: 2}},
		{ID: "D", Fields: slicercli.Fields{ReleaseTarget: "v1.3", Wave: 1}},
	}
}

func nextPlan(t *testing.T, raw string) *slicercli.ParallelPlan {
	t.Helper()
	var p slicercli.ParallelPlan
	if err := json.Unmarshal([]byte(raw), &p); err != nil {
		t.Fatal(err)
	}
	return &p
}

const nextPlanJSON = `{"width":4,"waves":[{"wave":1,"items":[{"id":"A"},{"id":"B"},{"id":"C"},{"id":"D"}]}]}`

func checkNext(t *testing.T, p *slicercli.ParallelPlan, ids [][]string, target string, wave, cap int, deferred []slicercli.ParallelItem) {
	t.Helper()
	if !reflect.DeepEqual(waveIDs(p), ids) {
		t.Errorf("waves=%v, want %v", waveIDs(p), ids)
	}
	want := &slicercli.NextWave{ReleaseTarget: target, Wave: wave, Cap: cap, Deferred: deferred}
	if !reflect.DeepEqual(p.Next, want) {
		t.Errorf("next=%+v, want %+v", p.Next, want)
	}
	if len(p.Unplaced) != 0 || len(p.Blocked) != 0 || p.Width != 4 {
		t.Errorf("narrowed plan=%+v", p)
	}
}

func TestNextWavePicksTheFirstUnfinishedWaveOfTheFirstReleaseTarget(t *testing.T) {
	checkNext(t, NextWave(nextItems(), nextPlan(t, nextPlanJSON), 2, "", 0), [][]string{{"A", "B"}}, "v1.2", 1, 2, nil)
}
func TestNextWaveSkipsAWaveWhoseItemsAreAllDone(t *testing.T) {
	checkNext(t, NextWave(nextItems()[2:], nextPlan(t, nextPlanJSON), 2, "", 0), [][]string{{"C"}}, "v1.2", 2, 2, nil)
}
func TestNextWaveKeepsOnlyTheFirstParallelSetOfTheWave(t *testing.T) {
	p := nextPlan(t, `{"width":4,"waves":[{"wave":1,"items":[{"id":"A"}]},{"wave":2,"items":[{"id":"B","reason":"shares: A x.go"}]}]}`)
	checkNext(t, NextWave(nextItems(), p, 2, "", 0), [][]string{{"A"}}, "v1.2", 1, 2, []slicercli.ParallelItem{{ID: "B", Reason: "shares: A x.go"}})
}
func TestNextWaveStopsAtTheEffectiveCap(t *testing.T) {
	for _, cap := range []int{2, 1} {
		items := nextItems()
		items[2].Fields.Wave = 1
		want := [][]string{{"A", "B"}}
		deferred := []slicercli.ParallelItem{{ID: "C", Reason: "cap 2"}}
		if cap == 1 {
			want = [][]string{{"A"}}
			deferred = []slicercli.ParallelItem{{ID: "B", Reason: "cap 1"}, {ID: "C", Reason: "cap 1"}}
		}
		checkNext(t, NextWave(items, nextPlan(t, nextPlanJSON), cap, "", 0), want, "v1.2", 1, cap, deferred)
	}
	// Verify registry caps through the wire, independently of the pure selector.
	for _, projectCap := range []int{0, 1} {
		d := readDaemon(t, clitest.Route{Tool: "slicer", Args: []string{"plan-parallel"}, Prefix: true, Stdout: nextPlanJSON}, clitest.Route{Tool: "slicer", Args: []string{"list"}, Prefix: true, Stdout: `[{"id":"A","fields":{"pass":"v1"}},{"id":"B","fields":{"pass":"v1"}},{"id":"C","fields":{"pass":"v1"}}]`})
		if err := registry.Save(d.cfg.RegistryPath, &registry.File{Version: registry.Version, GlobalCap: 2, Projects: []registry.Project{{Name: "p", Path: waveRoot, Cap: projectCap}}}); err != nil {
			t.Fatal(err)
		}
		var got slicercli.ParallelPlan
		json.Unmarshal(request(t, d, "wave.suggest", `{"project":"p","next":true}`), &got)
		want := 2
		if projectCap == 1 {
			want = 1
		}
		if len(got.Waves) != 1 || len(got.Waves[0].Items) != want || got.Next == nil || got.Next.Cap != want {
			t.Errorf("project cap %d: %+v", projectCap, got)
		}
	}
}
func TestNextWaveWithOnlyPassTreatsEachPassAsOneWave(t *testing.T) {
	items := nextItems()
	for i := range items {
		items[i].Fields.Pass = items[i].Fields.ReleaseTarget
		items[i].Fields.ReleaseTarget = ""
		items[i].Fields.Wave = 0
	}
	checkNext(t, NextWave(items, nextPlan(t, nextPlanJSON), 4, "", 0), [][]string{{"A", "B", "C"}}, "v1.2", 0, 4, nil)
}
func TestNextWaveOverridesTheTargetAndTheWave(t *testing.T) {
	checkNext(t, NextWave(nextItems(), nextPlan(t, nextPlanJSON), 2, "v1.3", 1), [][]string{{"D"}}, "v1.3", 1, 2, nil)
	checkNext(t, NextWave(nextItems(), nextPlan(t, nextPlanJSON), 2, "", 2), [][]string{{"C"}}, "v1.2", 2, 2, nil)
}
func TestNextWaveWithNothingPlacedReturnsNoWaves(t *testing.T) {
	p := nextPlan(t, `{"width":4,"unplaced":[{"id":"A","reason":"no_files"}],"blocked":[{"id":"B","waiting_on":["X"]}]}`)
	checkNext(t, NextWave(nextItems(), p, 2, "", 0), nil, "v1.2", 1, 2, []slicercli.ParallelItem{{ID: "A", Reason: "no_files"}, {ID: "B", Reason: "waiting on X"}})
}

// Slicer's list orders by readiness before release target and wave, so a ready
// wave-2 item can come ahead of a blocked wave-1 item. The lowest planned wave
// of the target wins, not the first list position.
func TestNextWavePicksTheLowestPlannedWaveWhenTheListIsNotInWaveOrder(t *testing.T) {
	items := []slicercli.Item{nextItems()[2], nextItems()[0], nextItems()[1], nextItems()[3]}
	p := nextPlan(t, `{"width":4,"waves":[{"wave":1,"items":[{"id":"C"},{"id":"A"},{"id":"B"}]}],"blocked":[]}`)
	checkNext(t, NextWave(items, p, 4, "", 0), [][]string{{"A", "B"}}, "v1.2", 1, 4, nil)
}

// A started item stays in `slicer list`; plan-parallel reports it under
// in_flight as {id,title}. It is deferred as in flight, not as a later set.
func TestNextWaveDefersAnInFlightItemOfTheWaveAsInFlight(t *testing.T) {
	p := nextPlan(t, `{"width":4,"in_flight":[{"id":"A","title":"Alpha"}],"waves":[{"wave":1,"items":[{"id":"B"}]}]}`)
	checkNext(t, NextWave(nextItems(), p, 4, "", 0), [][]string{{"B"}}, "v1.2", 1, 4, []slicercli.ParallelItem{{ID: "A", Title: "Alpha", Reason: "in flight"}})

	all := nextPlan(t, `{"width":4,"in_flight":[{"id":"A","title":"Alpha"},{"id":"B","title":"Beta"}]}`)
	checkNext(t, NextWave(nextItems(), all, 4, "", 0), nil, "v1.2", 1, 4, []slicercli.ParallelItem{{ID: "A", Title: "Alpha", Reason: "in flight"}, {ID: "B", Title: "Beta", Reason: "in flight"}})
}

func TestWaveSuggestAnnotatesEachItemWithItsReleaseTargetAndWave(t *testing.T) {
	for _, failed := range []bool{false, true} {
		route := clitest.Route{Tool: "slicer", Args: []string{"list"}, Prefix: true, Stdout: `[{"id":"A","fields":{"release_target":"v1.2","wave":2}},{"id":"B","fields":{"pass":"v1.1"}}]`}
		if failed {
			route.Exit = 1
		}
		d := readDaemon(t, clitest.Route{Tool: "slicer", Args: []string{"plan-parallel"}, Prefix: true, Stdout: `{"waves":[{"wave":1,"items":[{"id":"A"}]}],"unplaced":[{"id":"B","reason":"no_files"}]}`}, route)
		var got slicercli.ParallelPlan
		json.Unmarshal(request(t, d, "wave.suggest", `{"project":"p"}`), &got)
		wantA, wantB := slicercli.ParallelItem{ID: "A", ReleaseTarget: "v1.2", PlannedWave: 2}, slicercli.ParallelItem{ID: "B", ReleaseTarget: "v1.1", Reason: "no_files"}
		if failed {
			wantA.ReleaseTarget = ""
			wantA.PlannedWave = 0
			wantB.ReleaseTarget = ""
		}
		if !reflect.DeepEqual(got.Waves[0].Items, []slicercli.ParallelItem{wantA}) || !reflect.DeepEqual(got.Unplaced, []slicercli.ParallelItem{wantB}) {
			t.Errorf("failed=%v: %+v", failed, got)
		}
	}
}

// The refill walks the release targets in the list's order and each target's
// waves from lowest to highest, with the no-wave group last (S1984).
func TestWaveGroupsOrdersTargetsByListAndWavesByNumber(t *testing.T) {
	items := []slicercli.Item{
		{ID: "A", Fields: slicercli.Fields{ReleaseTarget: "v1.5", Wave: 2}},
		{ID: "B", Fields: slicercli.Fields{ReleaseTarget: "v1.6", Wave: 1}},
		{ID: "C", Fields: slicercli.Fields{ReleaseTarget: "v1.5", Wave: 1}},
		{ID: "D", Fields: slicercli.Fields{ReleaseTarget: "v1.5"}},
	}
	want := []waveGroup{{"v1.5", 1}, {"v1.5", 2}, {"v1.5", 0}, {"v1.6", 1}}
	if got := waveGroups(items); !reflect.DeepEqual(got, want) {
		t.Errorf("waveGroups = %v, want %v", got, want)
	}
	// An item with no target is left out when another has one; with none, the
	// waves of the untargeted items are the groups.
	mixed := []slicercli.Item{{ID: "E", Fields: slicercli.Fields{Wave: 1}}, {ID: "F", Fields: slicercli.Fields{ReleaseTarget: "v1.5", Wave: 1}}}
	if got := waveGroups(mixed); !reflect.DeepEqual(got, []waveGroup{{"v1.5", 1}}) {
		t.Errorf("mixed: waveGroups = %v, want only v1.5 wave 1", got)
	}
	bare := []slicercli.Item{{ID: "G", Fields: slicercli.Fields{Wave: 2}}, {ID: "H"}}
	if got := waveGroups(bare); !reflect.DeepEqual(got, []waveGroup{{"", 2}, {"", 0}}) {
		t.Errorf("bare: waveGroups = %v, want waves 2 and none", got)
	}
}

func TestWaveSuggestWithoutNextKeepsSlicersWavesAndOrder(t *testing.T) {
	d := readDaemon(t, clitest.Route{Tool: "slicer", Args: []string{"plan-parallel"}, Prefix: true, Stdout: nextPlanJSON})
	got := nextPlan(t, string(request(t, d, "wave.suggest", `{"project":"p"}`)))
	if !reflect.DeepEqual(got, nextPlan(t, nextPlanJSON)) {
		t.Fatalf("plan changed: %+v", got)
	}
}
