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
	"sync"
	"testing"
	"time"

	"github.com/squalor-xyz/ork/internal/adjcli"
	"github.com/squalor-xyz/ork/internal/clitest"
	"github.com/squalor-xyz/ork/internal/registry"
	"github.com/squalor-xyz/ork/internal/runrec"
	"github.com/squalor-xyz/ork/internal/slicercli"
)

// aheadPlan is a plan-parallel answer with the placed ids in one wave and the
// unspecified ids listed.
func aheadPlan(placed []string, unspecified ...string) string {
	var items, missing []string
	for _, id := range placed {
		items = append(items, fmt.Sprintf(`{"id":%q}`, id))
	}
	for _, id := range unspecified {
		missing = append(missing, fmt.Sprintf(`{"id":%q,"missing":["Why"]}`, id))
	}
	return `{"width":4,"waves":[{"wave":1,"items":[` + strings.Join(items, ",") + `]}],"unspecified":[` + strings.Join(missing, ",") + `]}`
}

// aheadList is a slicer list answer of open slices that have a slice file.
func aheadList(ids ...string) string {
	var items []string
	for _, id := range ids {
		items = append(items, fmt.Sprintf(`{"id":%q,"status":"open","has_slice":true}`, id))
	}
	return "[" + strings.Join(items, ",") + "]"
}

// aheadRig is a draft rig whose slicer answers plan and list for the project,
// takes notes and whose spec-check role finds every requested slice ready.
func aheadRig(t *testing.T, plan, list string, extra ...clitest.Route) (*specRig, registry.Project) {
	t.Helper()
	// The project path is root/p, and the rig's root is known only after it is
	// made, so the routes match any root.
	routes := append([]clitest.Route{
		{Tool: "slicer", Args: []string{"plan-parallel", "--json", "--lean", "--root", clitest.AnyArg}, Stdout: plan},
		{Tool: "slicer", Args: []string{"list", "--json", "--lean", "--root", clitest.AnyArg}, Stdout: list},
		{Tool: "slicer", Args: []string{"note"}, Prefix: true, Stdout: `{}`},
	}, extra...)
	rig := draftRig(t, routes...)
	rig.readyReport = true
	reg, err := registry.Load(rig.d.cfg.RegistryPath)
	if err != nil {
		t.Fatal(err)
	}
	return rig, reg.Projects[0]
}

// notes are the slicer note calls of the rig's fake.
func (r *specRig) notes() [][]string {
	var out [][]string
	for _, c := range r.fake.CallsTo("slicer") {
		if c.Args[0] == "note" {
			out = append(out, c.Args)
		}
	}
	return out
}

// ready8 are eight placed ready slices.
var ready8 = []string{"R1", "R2", "R3", "R4", "R5", "R6", "R7", "R8"}

func TestSpecAheadPick(t *testing.T) {
	var plan slicercli.ParallelPlan
	const planJSON = `{"waves":[{"wave":1,"items":[{"id":"S1"},{"id":"S2"},{"id":"S3"}]}],"held":[{"id":"S5","flags":["hold"]}],"unspecified":[{"id":"S4"},{"id":"S5"},{"id":"S6"}]}`
	if err := json.Unmarshal([]byte(planJSON), &plan); err != nil {
		t.Fatal(err)
	}
	var items []slicercli.Item
	const listJSON = `[{"id":"S4","status":"open","has_slice":true},{"id":"S5","status":"open","has_slice":true},{"id":"S6","status":"open","has_slice":true,"claim":{"owner":"x"}},{"id":"S7","status":"open","has_slice":true}]`
	if err := json.Unmarshal([]byte(listJSON), &items); err != nil {
		t.Fatal(err)
	}
	ready, pick := SpecAheadPick(&plan, items, 5)
	if ready != 3 || !reflect.DeepEqual(pick, []string{"S4"}) {
		t.Errorf("ready %d, pick %v; want 3 and [S4]", ready, pick)
	}
}

func TestSpecAheadOneDraftsOnlyItsItem(t *testing.T) {
	rig, proj := aheadRig(t, aheadPlan([]string{"R1", "R2", "R3"}, "S1", "S2"), aheadList("S1", "S2"),
		clitest.Route{Tool: "slicer", Args: []string{"ai", "relay", "--json", "--root", clitest.AnyArg}, File: filepath.Join("..", "..", "testdata", "cli", "slicer", "relay-v12.json")})
	picks, err := rig.d.specAheadPicks(context.Background(), proj, 8)
	if err != nil {
		t.Fatal(err)
	}
	if len(picks) != 2 {
		t.Fatalf("picks %v, want 2 items", picks)
	}
	drafted, skip, full, _, err := rig.d.specAheadOne(context.Background(), proj, picks[1])
	if err != nil {
		t.Fatal(err)
	}
	if !drafted || skip != nil || full {
		t.Fatalf("drafted %v, skip %v, full %v; want true, nil, false", drafted, skip, full)
	}
	if len(rig.drafts) != 1 {
		t.Errorf("the draft role ran %d times, want 1", len(rig.drafts))
	}
	notes := rig.notes()
	if len(notes) != 1 || notes[0][1] != "S2" {
		t.Errorf("notes: %v, want only on S2", notes)
	}
}

// The pick rules that TestSpecAheadPick does not reach: a status other than
// open, a blocked slice, a slice counted twice and the batch limit (S863).
func TestSpecAheadPickRules(t *testing.T) {
	var plan slicercli.ParallelPlan
	const planJSON = `{"waves":[{"wave":1,"items":[{"id":"A"},{"id":"B"}]}],"unplaced":[{"id":"B"},{"id":"C"}],"blocked":[{"id":"U4","waiting_on":["A"]}],"unspecified":[{"id":"U1"},{"id":"U2"},{"id":"U3"},{"id":"U4"},{"id":"U5"},{"id":"U6"}]}`
	if err := json.Unmarshal([]byte(planJSON), &plan); err != nil {
		t.Fatal(err)
	}
	var items []slicercli.Item
	const listJSON = `[{"id":"U1","status":"open","has_slice":true,"claim":{"owner":"x"}},{"id":"U2","status":"done","has_slice":true},{"id":"U4","status":"open","has_slice":true},{"id":"U3","status":"open","has_slice":true},{"id":"U5","status":"open","has_slice":true},{"id":"U6","status":"open","has_slice":true}]`
	if err := json.Unmarshal([]byte(listJSON), &items); err != nil {
		t.Fatal(err)
	}
	ready, pick := SpecAheadPick(&plan, items, 1)
	if ready != 2 || !reflect.DeepEqual(pick, []string{"U3"}) {
		t.Errorf("batch 1: ready %d, pick %v", ready, pick)
	}
	if _, pick := SpecAheadPick(&plan, items, 5); !reflect.DeepEqual(pick, []string{"U3", "U5", "U6"}) {
		t.Errorf("batch 5: pick %v", pick)
	}
	// no_files picks with and without a slice file, in list order with
	// unspecified picks; held, blocked, claimed and done no_files do not, and
	// the batch limit counts both kinds.
	var plan2 slicercli.ParallelPlan
	const plan2JSON = `{"waves":[{"wave":1,"items":[{"id":"A"}]}],"unplaced":[{"id":"N1","reason":"no_files"},{"id":"N2","reason":"no_files"},{"id":"N3","reason":"no_files"},{"id":"N4","reason":"no_files"},{"id":"N5","reason":"no_files"},{"id":"N6","reason":"no_files"},{"id":"X1","reason":"other"}],"held":[{"id":"N3","flags":["hold"]}],"blocked":[{"id":"N4","waiting_on":["A"]}],"unspecified":[{"id":"U9"},{"id":"N1"}]}`
	if err := json.Unmarshal([]byte(plan2JSON), &plan2); err != nil {
		t.Fatal(err)
	}
	var items2 []slicercli.Item
	const list2JSON = `[{"id":"N1","status":"open","has_slice":false},{"id":"N2","status":"open","has_slice":true},{"id":"U9","status":"open","has_slice":true},{"id":"N3","status":"open","has_slice":false},{"id":"N4","status":"open","has_slice":false},{"id":"N5","status":"open","has_slice":false,"claim":{"owner":"x"}},{"id":"N6","status":"done","has_slice":false},{"id":"X1","status":"open","has_slice":false}]`
	if err := json.Unmarshal([]byte(list2JSON), &items2); err != nil {
		t.Fatal(err)
	}
	if ready, pick := SpecAheadPick(&plan2, items2, 5); ready != 1 || !reflect.DeepEqual(pick, []string{"N1", "N2", "U9"}) {
		t.Errorf("no_files: ready %d, pick %v; want 1 and [N1 N2 U9]", ready, pick)
	}
	if _, pick := SpecAheadPick(&plan2, items2, 2); !reflect.DeepEqual(pick, []string{"N1", "N2"}) {
		t.Errorf("batch 2 counts both kinds: pick %v", pick)
	}
}

// Only slices placed in a wave count toward the buffer (S1457).
func TestSpecAheadCountsOnlyPlacedSlices(t *testing.T) {
	var plan slicercli.ParallelPlan
	const planJSON = `{"waves":[{"wave":1,"items":[{"id":"A"},{"id":"B"}]}],"unplaced":[{"id":"C","reason":"no_files"},{"id":"D"}],"blocked":[{"id":"U","waiting_on":["A"]}],"held":[{"id":"H","flags":["hold"]}],"unspecified":[]}`
	if err := json.Unmarshal([]byte(planJSON), &plan); err != nil {
		t.Fatal(err)
	}
	if ready, _ := SpecAheadPick(&plan, nil, 5); ready != 2 {
		t.Errorf("ready %d, want 2", ready)
	}
}

func TestSpecAheadDraftsWhenBelowBuffer(t *testing.T) {
	rig, proj := aheadRig(t, aheadPlan([]string{"R1", "R2", "R3"}, "S1", "S2"), aheadList("S1", "S2"),
		clitest.Route{Tool: "slicer", Args: []string{"ai", "relay", "--json", "--root", clitest.AnyArg}, File: filepath.Join("..", "..", "testdata", "cli", "slicer", "relay-v12.json")})
	drafted, skipped, err := rig.d.specAhead(context.Background(), proj, 8, 5)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(drafted, []string{"S1", "S2"}) || len(skipped) != 0 {
		t.Fatalf("drafted %v, skipped %v; want [S1 S2] and none", drafted, skipped)
	}
	if len(rig.drafts) != 2 {
		t.Errorf("the draft role ran %d times, want 2", len(rig.drafts))
	}
	// Each slice's four changed sections were applied, S1 before S2.
	var order []string
	for _, e := range rig.edits() {
		order = append(order, e[1]+" "+e[3])
	}
	want := []string{"S1 Why", "S1 Files", "S1 Failing tests", "S1 Implement", "S2 Why", "S2 Files", "S2 Failing tests", "S2 Implement"}
	if !reflect.DeepEqual(order, want) {
		t.Errorf("edits %v, want %v", order, want)
	}
	notes := rig.notes()
	if len(notes) != 2 {
		t.Fatalf("notes: %v", notes)
	}
	for i, id := range []string{"S1", "S2"} {
		if joined := strings.Join(notes[i], " "); notes[i][1] != id || !strings.Contains(joined, SpecAheadNote) {
			t.Errorf("note %d: %v", i, notes[i])
		}
	}
	// Each applied slice was spec-checked on its own.
	reqs := rig.requests()
	if len(reqs) != 2 || !reflect.DeepEqual(reqs[0].SpecItems, []string{"S1"}) || !reflect.DeepEqual(reqs[1].SpecItems, []string{"S2"}) {
		t.Errorf("spec checks: %+v", reqs)
	}
}

func TestSpecAheadSkipsAtBuffer(t *testing.T) {
	rig, proj := aheadRig(t, aheadPlan(ready8, "S1"), aheadList("S1"))
	drafted, skipped, err := rig.d.specAhead(context.Background(), proj, 8, 5)
	if err != nil || len(drafted) != 0 || len(skipped) != 0 {
		t.Fatalf("drafted %v, skipped %v, err %v; want nothing", drafted, skipped, err)
	}
	if len(rig.drafts) != 0 || len(rig.requests()) != 0 || len(rig.edits()) != 0 || len(rig.notes()) != 0 {
		t.Errorf("a full buffer spent roles or wrote: %d drafts, %d checks, %d edits, %d notes", len(rig.drafts), len(rig.requests()), len(rig.edits()), len(rig.notes()))
	}
}

// cloudUsed is the cloud slots the daemon counts now.
func cloudUsed(t *testing.T, d *Daemon) int {
	t.Helper()
	f, err := d.loadRegistry()
	if err != nil {
		t.Fatal(err)
	}
	d.runs.mu.Lock()
	defer d.runs.mu.Unlock()
	return d.slotUseLocked(f).CloudUsed
}

// A running spec-ahead draft holds one global slot and gives it back (S1780).
func TestSpecAheadHoldsAGlobalSlot(t *testing.T) {
	rig, proj := aheadRig(t, aheadPlan([]string{"R1"}, "S1"), aheadList("S1"))
	var during []int
	rig.onDraft = func() { during = append(during, cloudUsed(t, rig.d)) }
	if _, _, err := rig.d.specAhead(context.Background(), proj, 8, 5); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(during, []int{1}) {
		t.Errorf("slots held while the draft ran: %v, want [1]", during)
	}
	if got := cloudUsed(t, rig.d); got != 0 {
		t.Errorf("slots held after specAhead: %d, want 0", got)
	}
}

// A spec-ahead spec check holds one global slot while its role runs (S1780).
func TestSpecAheadCheckHoldsAGlobalSlot(t *testing.T) {
	rig, proj := aheadRig(t, aheadPlan([]string{"R1"}, "S1"), aheadList("S1"))
	var during []int
	rig.onCheck = func() { during = append(during, cloudUsed(t, rig.d)) }
	if _, _, err := rig.d.specAhead(context.Background(), proj, 8, 5); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(during, []int{1}) {
		t.Errorf("slots held while the check ran: %v, want [1]", during)
	}
	if got := cloudUsed(t, rig.d); got != 0 {
		t.Errorf("slots held after specAhead: %d, want 0", got)
	}
}

// Releasing a spec-ahead slot starts the run that waited for it (S1780).
func TestSpecAheadReleaseStartsAQueuedRun(t *testing.T) {
	w := newWaveRig(t, 0, 0)
	w.start(t, "S1")
	w.expectStart(t, "S1")
	release, err := w.d.takeSpecAheadSlot()
	if err != nil {
		t.Fatal(err)
	}
	if second := w.start(t, "S2"); second.State != runrec.StateQueued {
		t.Fatalf("second run state %q, want queued", second.State)
	}
	w.expectNoStart(t)
	release()
	w.expectStart(t, "S2")
}

// With the global cap full, spec-ahead skips the tick and runs no role (S1780).
func TestSpecAheadSkipsWhenTheCapIsFull(t *testing.T) {
	rig, proj := aheadRig(t, aheadPlan([]string{"R1"}, "S1"), aheadList("S1"))
	autoEdit(t, rig.d, func(f *registry.File) { f.GlobalCap = 1 })
	rig.d.runs.mu.Lock()
	rig.d.runs.specAheadSlots = 1
	rig.d.runs.mu.Unlock()
	drafted, skipped, err := rig.d.specAhead(context.Background(), proj, 8, 5)
	if err != nil || len(drafted) != 0 || len(skipped) != 0 {
		t.Fatalf("drafted %v, skipped %v, err %v; want nothing", drafted, skipped, err)
	}
	if len(rig.drafts) != 0 || len(rig.requests()) != 0 {
		t.Errorf("a full cap spent roles: %d drafts, %d checks", len(rig.drafts), len(rig.requests()))
	}
	if got := cloudUsed(t, rig.d); got != 1 {
		t.Errorf("the preset slot changed: %d", got)
	}
}

// The keys and the record texts of the draft questions the redraft tests use.
const (
	draftKey        = "autopilot.s1-draft"
	draftKey2       = "autopilot.s1-draft-2"
	draftKey3       = "autopilot.s1-draft-3"
	draftContext42  = "Which store holds the index? Options: file, memory."
	draftDecision42 = "memory: rebuilt at each start"
	draftContext43  = "Which flag names the index? Options: short, long."
	draftDecision43 = "long: --extra"
)

// adjRecordCheck is the `adj check --json` answer that finds key as record id in
// the given state.
func adjRecordCheck(state string, id int, key string) string {
	rec := fmt.Sprintf(`[{"id":%d,"key":%q}]`, id, key)
	switch state {
	case "decided":
		return `{"decided":` + rec + `,"open":[],"closed":[]}`
	case "open":
		return `{"decided":[],"open":` + rec + `,"closed":[]}`
	}
	return `{"decided":[],"open":[],"closed":` + rec + `}`
}

// adjShow is the `adj show --json` answer for one record.
func adjShow(t *testing.T, id int, key, context, decision string) string {
	t.Helper()
	b, err := json.Marshal(adjcli.Record{ID: id, Key: key, Status: "decided", Context: context, Decision: decision})
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// draftAsks lists the adj ask calls the fake saw.
func draftAsks(r *specRig) []string {
	var out []string
	for _, c := range r.adjCalls() {
		if strings.HasPrefix(c, "ask ") {
			out = append(out, c)
		}
	}
	return out
}

// askRig is an aheadRig whose project uses adj and whose draft asks the owner.
// Each `adj check` of the draft key answers the next of checks, and the last for
// every call after.
func askRig(t *testing.T, checks ...string) (*specRig, registry.Project) {
	t.Helper()
	return askRigRoutes(t, nil, checks...)
}

// askRigRoutes is askRig with extra routes, which match before its own. The keys
// after the first are not found unless extra says otherwise, and `adj show 42`
// answers the first record's context and decision.
func askRigRoutes(t *testing.T, extra []clitest.Route, checks ...string) (*specRig, registry.Project) {
	t.Helper()
	seq := make([]clitest.Reply, len(checks))
	for i, c := range checks {
		seq[i] = clitest.Reply{Stdout: c}
	}
	routes := append(append([]clitest.Route{}, extra...),
		clitest.Route{Tool: "adj", Args: []string{"contract", "--json"}, Prefix: true, Stdout: `{"contract":"adj-json v1","version":1,"pinned":null}`},
		clitest.Route{Tool: "adj", Args: []string{"check", draftKey, "--json"}, Prefix: true, Seq: seq},
		clitest.Route{Tool: "adj", Args: []string{"check", draftKey2, "--json"}, Prefix: true, Stdout: adjNoRecord},
		clitest.Route{Tool: "adj", Args: []string{"check", draftKey3, "--json"}, Prefix: true, Stdout: adjNoRecord},
		clitest.Route{Tool: "adj", Args: []string{"show", "42"}, Prefix: true, Stdout: adjShow(t, 42, draftKey, draftContext42, draftDecision42)},
		clitest.Route{Tool: "adj", Args: []string{"ask"}, Prefix: true, Stdout: "42\n"})
	rig, _ := aheadRig(t, aheadPlan([]string{"R1", "R2", "R3"}, "S1"), aheadList("S1"), routes...)
	reg, err := registry.Load(rig.d.cfg.RegistryPath)
	if err != nil {
		t.Fatal(err)
	}
	reg.Projects[0].Adj = true
	if err := registry.Save(rig.d.cfg.RegistryPath, reg); err != nil {
		t.Fatal(err)
	}
	rig.d.runs.deps.Adj = adjcli.Client{Bin: rig.fake.Bin("adj")}
	rig.draft = askingReport
	return rig, reg.Projects[0]
}

func TestSpecAheadFilesAnOwnerQuestion(t *testing.T) {
	const open42 = `{"decided":[],"open":[{"id":42,"key":"autopilot.s1-draft"}],"closed":[]}`
	// The first pass checks the key twice (before the draft and in AskRecord);
	// every later check finds the record open.
	rig, proj := askRig(t, adjNoRecord, adjNoRecord, open42)
	drafted, skipped, err := rig.d.specAhead(context.Background(), proj, 8, 5)
	if err != nil {
		t.Fatal(err)
	}
	if len(drafted) != 0 || len(skipped) != 1 || skipped[0].Item != "S1" || !strings.Contains(skipped[0].Reason, "adj 42") {
		t.Fatalf("drafted %v, skipped %+v; want S1 skipped with adj 42", drafted, skipped)
	}
	if edits := rig.edits(); len(edits) != 0 {
		t.Errorf("a draft with a question wrote sections: %v", edits)
	}
	if n := len(rig.notes()); n != 0 {
		t.Errorf("a draft with a question was noted: %d notes", n)
	}
	if len(rig.requests()) != 0 {
		t.Error("a draft with a question was spec-checked")
	}
	var asks []string
	for _, c := range rig.adjCalls() {
		if strings.HasPrefix(c, "ask ") {
			asks = append(asks, c)
		}
	}
	if len(asks) != 1 {
		t.Fatalf("%d adj asks, want 1: %q", len(asks), asks)
	}
	for _, want := range []string{"Spec draft of S1 needs an owner answer", "--key autopilot.s1-draft", "--ref S1", "--by ork autopilot", "--context Question: Which store holds the index?", "Decision key: cache.index-store"} {
		if !strings.Contains(asks[0], want) {
			t.Errorf("ask lacks %q: %q", want, asks[0])
		}
	}
	if strings.Contains(asks[0], "--option") {
		t.Errorf("the ask has options: %q", asks[0])
	}

	// The second pass finds the record open: it files nothing and does not
	// draft the slice again.
	rounds := len(rig.drafts)
	drafted, skipped, err = rig.d.specAhead(context.Background(), proj, 8, 5)
	if err != nil {
		t.Fatal(err)
	}
	if len(drafted) != 0 || len(skipped) != 1 || skipped[0].Item != "S1" {
		t.Errorf("second pass: drafted %v, skipped %+v", drafted, skipped)
	}
	if rig.adjWrites() != 1 {
		t.Errorf("the second pass filed again: %q", rig.adjCalls())
	}
	if len(rig.drafts) != rounds {
		t.Errorf("the second pass ran the draft role %d more times", len(rig.drafts)-rounds)
	}
}

// S1898 (adj 1175): the spec-ahead step of a pass uses the project's
// spec_ahead_buffer, and 8 when it is unset.
func TestAutoPassUsesProjectSpecAheadBuffer(t *testing.T) {
	for _, tc := range []struct {
		name   string
		buffer int // 0 leaves the field unset
		placed []string
		drafts int
	}{
		{"a buffer of 3 with 3 ready drafts nothing", 3, []string{"R1", "R2", "R3"}, 0},
		{"a buffer of 3 with 2 ready drafts", 3, []string{"R1", "R2"}, 1},
		{"unset with 7 ready drafts", 0, ready8[:7], 1},
		{"unset with 8 ready drafts nothing", 0, ready8, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rig, proj := aheadRig(t, aheadPlan(tc.placed, "S1"), aheadList("S1"))
			rig.d.cfg.Clock = &fakeClock{}
			autoEdit(t, rig.d, func(f *registry.File) { f.Projects[0].SpecAheadBuffer = tc.buffer })
			rig.d.autoPassFor(context.Background(), proj.Name)
			if len(rig.drafts) != tc.drafts {
				t.Errorf("the draft role ran %d times, want %d", len(rig.drafts), tc.drafts)
			}
		})
	}
}

// A decided draft question is redrafted (adj 1229, adj 1233, adj 1234): the
// brief holds the record's context, decision and adj number, the changed sections
// are applied and spec-checked, and nothing is asked or decided in adj.
func TestSpecAheadRedraftsADecidedDraftQuestion(t *testing.T) {
	rig, proj := askRig(t, adjRecordCheck("decided", 42, draftKey))
	rig.draft = draftReportS1
	drafted, skipped, err := rig.d.specAhead(context.Background(), proj, 8, 5)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(drafted, []string{"S1"}) || len(skipped) != 0 {
		t.Fatalf("drafted %v, skipped %+v; want [S1] and none", drafted, skipped)
	}
	if len(rig.drafts) != 1 {
		t.Fatalf("the draft role ran %d times, want 1", len(rig.drafts))
	}
	for _, want := range []string{draftContext42, draftDecision42, "adj 42"} {
		if !strings.Contains(rig.drafts[0].Brief, want) {
			t.Errorf("the brief lacks %q", want)
		}
	}
	var sections []string
	for _, e := range rig.edits() {
		sections = append(sections, e[1]+" "+e[3])
	}
	if want := []string{"S1 Why", "S1 Files", "S1 Failing tests", "S1 Implement"}; !reflect.DeepEqual(sections, want) {
		t.Errorf("edits %v, want %v", sections, want)
	}
	if notes := rig.notes(); len(notes) != 1 || !strings.Contains(strings.Join(notes[0], " "), SpecAheadNote) {
		t.Errorf("notes: %v", notes)
	}
	if reqs := rig.requests(); len(reqs) != 1 || !reflect.DeepEqual(reqs[0].SpecItems, []string{"S1"}) {
		t.Errorf("spec checks: %+v", reqs)
	}
	if n := rig.adjWrites(); n != 0 {
		t.Errorf("the pass filed or decided %d times: %q", n, rig.adjCalls())
	}
}

// S2227 (adj 1490, draft.answer-apply): a decided draft question whose decision takes
// the recommended options is applied from the saved draft, each mark cited as its
// record, and no draft runs. Any other decision redrafts as before.
func TestSpecAheadAppliesARecommendedDecision(t *testing.T) {
	const owner = "Question: Which store holds the index?\nOptions:\n1. file: one JSON file\n2. memory: rebuilt at each start\n" +
		"Recommend: 2 - nothing reads it across restarts\n"
	marked := strings.Replace(strings.Replace(draftReportS1, "New why for S1.", "The index lives in memory, as {adj #1} decided.", 1),
		"## Owner needed\nnone\n", "## Owner needed\n"+owner, 1)
	// The first pass files the question as record 42, with the draft saved. The
	// second finds record 42 decided with the given decision.
	decidedPass := func(t *testing.T, decision string) (*specRig, registry.Project) {
		t.Helper()
		extra := []clitest.Route{{Tool: "adj", Args: []string{"show", "42"}, Prefix: true, Stdout: adjShow(t, 42, draftKey, owner, decision)}}
		rig, proj := askRigRoutes(t, extra, adjNoRecord, adjNoRecord, adjRecordCheck("decided", 42, draftKey))
		rig.draft = marked
		if _, skipped, err := rig.d.specAhead(context.Background(), proj, 8, 5); err != nil || len(skipped) != 1 {
			t.Fatalf("the first pass: skipped %+v, err %v", skipped, err)
		}
		return rig, proj
	}
	t.Run("the recommended decision", func(t *testing.T) {
		rig, proj := decidedPass(t, "memory: rebuilt at each start")
		drafts, asks := len(rig.drafts), rig.adjWrites()
		drafted, skipped, err := rig.d.specAhead(context.Background(), proj, 8, 5)
		if err != nil || len(skipped) != 0 || !reflect.DeepEqual(drafted, []string{"S1"}) {
			t.Fatalf("drafted %v, skipped %+v, err %v; want S1 applied", drafted, skipped, err)
		}
		if len(rig.drafts) != drafts || rig.adjWrites() != asks {
			t.Errorf("the pass ran %d draft rounds and %d adj writes; want none", len(rig.drafts)-drafts, rig.adjWrites()-asks)
		}
		var why []string
		for _, e := range rig.edits() {
			if e[3] == "Why" {
				why = e
			}
			if strings.Contains(strings.Join(e, " "), "{adj") {
				t.Errorf("an applied section keeps a mark: %v", e)
			}
		}
		if why == nil || !strings.Contains(strings.Join(why, " "), "as adj 42 decided.") {
			t.Errorf("Why edit %v: want the record cited", why)
		}
		if notes := rig.notes(); len(notes) != 1 || !strings.Contains(strings.Join(notes[0], " "), SpecAheadNote) {
			t.Errorf("notes: %v", notes)
		}
		if reqs := rig.requests(); len(reqs) != 1 || !reflect.DeepEqual(reqs[0].SpecItems, []string{"S1"}) {
			t.Errorf("spec checks: %+v", reqs)
		}
	})
	t.Run("another decision", func(t *testing.T) {
		rig, proj := decidedPass(t, "file: one JSON file")
		rig.draft = draftReportS1
		drafts := len(rig.drafts)
		drafted, skipped, err := rig.d.specAhead(context.Background(), proj, 8, 5)
		if err != nil || len(skipped) != 0 || !reflect.DeepEqual(drafted, []string{"S1"}) || len(rig.drafts) != drafts+1 {
			t.Fatalf("drafted %v, skipped %+v, err %v, %d more drafts; want one redraft", drafted, skipped, err, len(rig.drafts)-drafts)
		}
	})
}

// A closed draft question still skips the slice, with no draft and nothing filed
// (adj 1233). It guards against redrafting a closed question.
//
// ork:passes-on-base
func TestSpecAheadSkipsAClosedDraftQuestion(t *testing.T) {
	rig, proj := askRig(t, adjRecordCheck("closed", 42, draftKey))
	drafted, skipped, err := rig.d.specAhead(context.Background(), proj, 8, 5)
	if err != nil {
		t.Fatal(err)
	}
	want := []AutoSkip{{Item: "S1", Reason: "draft question closed; adj 42"}}
	if len(drafted) != 0 || !reflect.DeepEqual(skipped, want) {
		t.Errorf("drafted %v, skipped %+v; want %+v", drafted, skipped, want)
	}
	if len(rig.drafts) != 0 || rig.adjWrites() != 0 || len(rig.edits()) != 0 || len(rig.notes()) != 0 {
		t.Errorf("a closed question drafted %d times, filed %d, wrote %d sections and %d notes; want none", len(rig.drafts), rig.adjWrites(), len(rig.edits()), len(rig.notes()))
	}
}

// A redraft that asks again files the question under the next key, and the slice
// is skipped with the reason of a first question (adj 1235).
func TestSpecAheadFilesARedraftQuestionUnderTheNextKey(t *testing.T) {
	rig, proj := askRig(t, adjRecordCheck("decided", 42, draftKey))
	drafted, skipped, err := rig.d.specAhead(context.Background(), proj, 8, 5)
	if err != nil {
		t.Fatal(err)
	}
	if len(drafted) != 0 || len(skipped) != 1 || skipped[0].Item != "S1" || !strings.HasPrefix(skipped[0].Reason, "draft question; adj ") {
		t.Fatalf("drafted %v, skipped %+v", drafted, skipped)
	}
	asks := draftAsks(rig)
	if len(asks) != 1 || !strings.Contains(asks[0], "--key "+draftKey2) || !strings.Contains(asks[0], "--context Question: Which store holds the index?") {
		t.Fatalf("asks %q, want one ask under %s with the new questions", asks, draftKey2)
	}
	if len(rig.edits()) != 0 || len(rig.requests()) != 0 {
		t.Errorf("a draft with a question wrote sections or was spec-checked: %v, %d checks", rig.edits(), len(rig.requests()))
	}
}

// While the latest draft question is open, the slice is skipped with that
// question's number, and nothing is drafted (adj 1233, adj 1235).
func TestSpecAheadSkipsWhenTheLatestDraftQuestionIsOpen(t *testing.T) {
	extra := []clitest.Route{{Tool: "adj", Args: []string{"check", draftKey2, "--json"}, Prefix: true, Stdout: adjRecordCheck("open", 43, draftKey2)}}
	rig, proj := askRigRoutes(t, extra, adjRecordCheck("decided", 42, draftKey))
	drafted, skipped, err := rig.d.specAhead(context.Background(), proj, 8, 5)
	if err != nil {
		t.Fatal(err)
	}
	want := []AutoSkip{{Item: "S1", Reason: "draft question open; adj 43"}}
	if len(drafted) != 0 || !reflect.DeepEqual(skipped, want) {
		t.Errorf("drafted %v, skipped %+v; want %+v", drafted, skipped, want)
	}
	if len(rig.drafts) != 0 || rig.adjWrites() != 0 {
		t.Errorf("an open question drafted %d times and filed %d; want none", len(rig.drafts), rig.adjWrites())
	}
}

// A redraft brief holds every decided question of the chain, and a new question
// is filed under the next key (adj 1234, adj 1235).
func TestSpecAheadRedraftCarriesEveryDecidedDraftQuestion(t *testing.T) {
	extra := []clitest.Route{
		{Tool: "adj", Args: []string{"check", draftKey2, "--json"}, Prefix: true, Stdout: adjRecordCheck("decided", 43, draftKey2)},
		{Tool: "adj", Args: []string{"show", "43"}, Prefix: true, Stdout: adjShow(t, 43, draftKey2, draftContext43, draftDecision43)},
	}
	rig, proj := askRigRoutes(t, extra, adjRecordCheck("decided", 42, draftKey))
	drafted, skipped, err := rig.d.specAhead(context.Background(), proj, 8, 5)
	if err != nil {
		t.Fatal(err)
	}
	if len(drafted) != 0 || len(skipped) != 1 || !strings.HasPrefix(skipped[0].Reason, "draft question; adj ") {
		t.Fatalf("drafted %v, skipped %+v", drafted, skipped)
	}
	if len(rig.drafts) != 1 {
		t.Fatalf("the draft role ran %d times, want 1", len(rig.drafts))
	}
	for _, want := range []string{draftContext42, draftDecision42, "adj 42", draftContext43, draftDecision43, "adj 43"} {
		if !strings.Contains(rig.drafts[0].Brief, want) {
			t.Errorf("the brief lacks %q", want)
		}
	}
	if asks := draftAsks(rig); len(asks) != 1 || !strings.Contains(asks[0], "--key "+draftKey3) {
		t.Errorf("asks %q, want one ask under %s", asks, draftKey3)
	}
}

// A decided question is redrafted once (adj 1229). A redraft that fails leaves
// the slice unspecified, and the record's number is kept in auto-redrafted.json,
// so the next pass, and a pass of a new daemon on the same state directory, skip
// the slice and run no draft. A newer decided record gets one more redraft.
func TestSpecAheadRedraftsOncePerDecidedRecord(t *testing.T) {
	// Each pass checks the second key once: the first three find no record, and
	// the fourth finds it decided.
	extra := []clitest.Route{
		{Tool: "adj", Args: []string{"check", draftKey2, "--json"}, Prefix: true, Seq: []clitest.Reply{{Stdout: adjNoRecord}, {Stdout: adjNoRecord}, {Stdout: adjNoRecord}, {Stdout: adjRecordCheck("decided", 43, draftKey2)}}},
		{Tool: "adj", Args: []string{"show", "43"}, Prefix: true, Stdout: adjShow(t, 43, draftKey2, draftContext43, draftDecision43)},
	}
	rig, proj := askRigRoutes(t, extra, adjRecordCheck("decided", 42, draftKey))
	ctx := context.Background()
	rig.draft = "this is not a draft report"
	if _, _, err := rig.d.specAhead(ctx, proj, 8, 5); err == nil {
		t.Fatal("a malformed redraft did not fail")
	}
	ran := len(rig.drafts)
	wantSkip := []AutoSkip{{Item: "S1", Reason: "redrafted once from adj 42; run ork spec draft S1"}}

	rig.draft = draftReportS1
	drafted, skipped, err := rig.d.specAhead(ctx, proj, 8, 5)
	if err != nil || len(drafted) != 0 || !reflect.DeepEqual(skipped, wantSkip) || len(rig.drafts) != ran {
		t.Fatalf("the next pass: drafted %v, skipped %+v, err %v, %d more drafts; want the redraft skip", drafted, skipped, err, len(rig.drafts)-ran)
	}

	d2 := New(rig.d.cfg)
	t.Cleanup(d2.cache.Close)
	t.Cleanup(d2.closeRuns)
	d2.runs.deps.Adj = adjcli.Client{Bin: rig.fake.Bin("adj")}
	drafted, skipped, err = d2.specAhead(ctx, proj, 8, 5)
	if err != nil || len(drafted) != 0 || !reflect.DeepEqual(skipped, wantSkip) || len(rig.drafts) != ran {
		t.Fatalf("a new daemon: drafted %v, skipped %+v, err %v, %d more drafts; want the redraft skip", drafted, skipped, err, len(rig.drafts)-ran)
	}

	drafted, skipped, err = d2.specAhead(ctx, proj, 8, 5)
	if err != nil || !reflect.DeepEqual(drafted, []string{"S1"}) || len(skipped) != 0 || len(rig.drafts) != ran+1 {
		t.Fatalf("a newer decided record: drafted %v, skipped %+v, err %v, %d more drafts; want one redraft", drafted, skipped, err, len(rig.drafts)-ran)
	}
}

// A decided question that cannot be read stops the step: nothing is drafted and
// no redraft is recorded, so the next pass can try again (adj 1234).
func TestSpecAheadStopsWhenAShowFails(t *testing.T) {
	failing := clitest.Route{Tool: "adj", Args: []string{"show", "42"}, Prefix: true, Exit: 1, Stderr: "adj: no such record"}
	rig, proj := askRigRoutes(t, []clitest.Route{failing}, adjRecordCheck("decided", 42, draftKey))
	if _, _, err := rig.d.specAhead(context.Background(), proj, 8, 5); err == nil {
		t.Fatal("a failed read of the decided question did not stop the step")
	}
	if len(rig.drafts) != 0 || len(rig.edits()) != 0 {
		t.Errorf("a failed read drafted %d times and wrote %d sections; want none", len(rig.drafts), len(rig.edits()))
	}
	if got := rig.d.redraftedFrom(redraftKey{proj.Name, "S1"}); got != 0 {
		t.Errorf("a stopped step recorded a redraft from adj %d", got)
	}
}

// A redraft stopped by the full cap or by a move of main does not count: its
// entry is removed, so the next pass redrafts the same decided record.
func TestSpecAheadRedraftStoppedByTheCapOrMainMovedIsNotCounted(t *testing.T) {
	ctx := context.Background()
	t.Run("cap", func(t *testing.T) {
		rig, proj := askRig(t, adjRecordCheck("decided", 42, draftKey))
		rig.draft = draftReportS1
		autoEdit(t, rig.d, func(f *registry.File) { f.GlobalCap = 1 })
		rig.d.runs.mu.Lock()
		rig.d.runs.specAheadSlots = 1
		rig.d.runs.mu.Unlock()
		drafted, skipped, err := rig.d.specAhead(ctx, proj, 8, 5)
		if err != nil || len(drafted) != 0 || len(skipped) != 0 || len(rig.drafts) != 0 {
			t.Fatalf("a full cap: drafted %v, skipped %+v, err %v, %d drafts", drafted, skipped, err, len(rig.drafts))
		}
		rig.d.runs.mu.Lock()
		rig.d.runs.specAheadSlots = 0
		rig.d.runs.mu.Unlock()
		if drafted, _, err := rig.d.specAhead(ctx, proj, 8, 5); err != nil || !reflect.DeepEqual(drafted, []string{"S1"}) {
			t.Fatalf("the pass after the cap: drafted %v, err %v; want the redraft", drafted, err)
		}
	})
	t.Run("main moved", func(t *testing.T) {
		// Each attempt of RunSpecDraft reads HEAD before the role and after it. Both
		// attempts of the first pass see a move; the pass after reads one HEAD twice.
		// The moved commit touches a source file, not a tracking folder (S1474).
		head := clitest.Route{Tool: "git", Args: []string{"-C", clitest.AnyArg, "rev-parse", "HEAD"}, Seq: []clitest.Reply{{Stdout: "abc123\n"}, {Stdout: "def456\n"}, {Stdout: "ghi789\n"}, {Stdout: "jkl012\n"}}}
		diff := clitest.Route{Tool: "git", Args: []string{"-C", clitest.AnyArg, "diff", "--name-only", "--no-renames", clitest.AnyArg, clitest.AnyArg}, Stdout: "internal/a.go\n"}
		rig, proj := askRigRoutes(t, []clitest.Route{head, diff}, adjRecordCheck("decided", 42, draftKey))
		rig.draft = draftReportS1
		if _, _, err := rig.d.specAhead(ctx, proj, 8, 5); err == nil || !strings.Contains(err.Error(), "main moved") {
			t.Fatalf("a move of main: err %v", err)
		}
		if drafted, _, err := rig.d.specAhead(ctx, proj, 8, 5); err != nil || !reflect.DeepEqual(drafted, []string{"S1"}) {
			t.Fatalf("the pass after the move: drafted %v, err %v; want the redraft", drafted, err)
		}
	})
}

// Without adj the question has no record to go to, so the slice is skipped.
func TestSpecAheadWithoutAdjSkipsTheQuestion(t *testing.T) {
	rig, proj := aheadRig(t, aheadPlan([]string{"R1"}, "S1"), aheadList("S1"))
	rig.draft = askingReport
	drafted, skipped, err := rig.d.specAhead(context.Background(), proj, 8, 5)
	if err != nil {
		t.Fatal(err)
	}
	want := []AutoSkip{{Item: "S1", Reason: "draft question; project has no adj"}}
	if len(drafted) != 0 || !reflect.DeepEqual(skipped, want) {
		t.Errorf("drafted %v, skipped %+v; want %+v", drafted, skipped, want)
	}
	if len(rig.edits()) != 0 {
		t.Errorf("sections written: %v", rig.edits())
	}
}

// Without adj the question is remembered (S1986): the slice is skipped with no
// model call until the question is answered or its spec changes. A new daemon on
// the same state directory keeps the memory.
func TestSpecAheadWithoutAdjAsksOnce(t *testing.T) {
	rig, proj := aheadRig(t, aheadPlan([]string{"R1"}, "S1"), aheadList("S1"))
	rig.draft = askingReport
	ctx := context.Background()
	asked := []AutoSkip{{Item: "S1", Reason: "draft question; project has no adj"}}
	unanswered := []AutoSkip{{Item: "S1", Reason: "draft question unanswered; run ork spec draft " + proj.Name + " S1"}}
	pass := func(when string, d *Daemon, want []AutoSkip, drafts int) {
		t.Helper()
		drafted, skipped, err := d.specAhead(ctx, proj, 8, 5)
		if err != nil || len(drafted) != 0 || !reflect.DeepEqual(skipped, want) || len(rig.drafts) != drafts {
			t.Fatalf("%s: drafted %v, skipped %+v, err %v, %d drafts; want skipped %+v and %d drafts", when, drafted, skipped, err, len(rig.drafts), want, drafts)
		}
	}
	pass("the first pass", rig.d, asked, 1)
	pass("the second pass", rig.d, unanswered, 1)

	d2 := New(rig.d.cfg)
	t.Cleanup(d2.cache.Close)
	t.Cleanup(d2.closeRuns)
	pass("a new daemon", d2, unanswered, 1)

	rig.setSpec(t, "S1", "a new why for S1")
	pass("the pass after a spec change", d2, asked, 2)
	pass("the pass after that", d2, unanswered, 2)

	if n := len(rig.edits()); n != 0 {
		t.Errorf("the passes wrote %d sections: %v", n, rig.edits())
	}
	if n := len(rig.notes()); n != 0 {
		t.Errorf("the passes wrote %d notes", n)
	}
}

// A spec that cannot be read stops the step before any draft, so the question
// kept for the item is not judged on a spec that is unknown (S1986). It passes on
// the base, whose draft also fails on an unreadable spec. It guards the new
// pre-draft read: a read error that the step skipped past would let the kept
// question decide the slice without the spec it names.
//
// ork:passes-on-base
func TestSpecAheadStopsWhenTheSpecCannotBeRead(t *testing.T) {
	rig, proj := aheadRig(t, aheadPlan([]string{"R1"}, "S1"), aheadList("S1"))
	rig.draft = askingReport
	ctx := context.Background()
	if _, _, err := rig.d.specAhead(ctx, proj, 8, 5); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(rig.root, "S1.json")); err != nil {
		t.Fatal(err)
	}
	ran := len(rig.drafts)
	if _, _, err := rig.d.specAhead(ctx, proj, 8, 5); err == nil || len(rig.drafts) != ran {
		t.Fatalf("an unreadable spec: err %v, %d more drafts; want an error and no draft", err, len(rig.drafts)-ran)
	}
}

// A remembered question is released by an answer (S1986): after a pass that asked
// without adj, an answer to the question writes no section, and the next pass
// drafts the slice again instead of skipping it. It guards against a remembered
// question that never releases.
//
// ork:passes-on-base
func TestSpecAheadRedraftsAfterAnAnswer(t *testing.T) {
	rig, proj := aheadRig(t, aheadPlan([]string{"R1"}, "S1"), aheadList("S1"))
	rig.draft = askingReport
	ctx := context.Background()
	if _, skipped, err := rig.d.specAhead(ctx, proj, 8, 5); err != nil || len(skipped) != 1 {
		t.Fatalf("the first pass: skipped %+v, err %v", skipped, err)
	}
	rig.draft = draftReportS1
	if _, err := rig.specDraftAnswer("Jon Test", "cache.index-store=1"); err != nil {
		t.Fatal(err)
	}
	if n := len(rig.edits()); n != 0 {
		t.Errorf("the answer wrote %d sections", n)
	}
	ran := len(rig.drafts)
	drafted, skipped, err := rig.d.specAhead(ctx, proj, 8, 5)
	if err != nil || len(skipped) != 0 || !reflect.DeepEqual(drafted, []string{"S1"}) || len(rig.drafts) != ran+1 {
		t.Fatalf("the pass after the answer: drafted %v, skipped %+v, err %v, %d more drafts; want one redraft", drafted, skipped, err, len(rig.drafts)-ran)
	}
}

// A draft that asks nothing forgets the question the autopilot kept for the item
// (S1986). The spec goes back to the one the question was asked against, where a
// kept question would skip the slice, so the next pass drafts it instead. It
// passes on the base, which keeps no question. It guards the new drop: a draft
// with no question that left its entry in place would skip the slice again once
// the spec returns to the fingerprint the question was asked against.
//
// ork:passes-on-base
func TestSpecAheadForgetsAskedQuestionWhenTheDraftAsksNothing(t *testing.T) {
	rig, proj := aheadRig(t, aheadPlan([]string{"R1"}, "S1"), aheadList("S1"))
	rig.draft = askingReport
	ctx := context.Background()
	if _, skipped, err := rig.d.specAhead(ctx, proj, 8, 5); err != nil || len(skipped) != 1 {
		t.Fatalf("the first pass: skipped %+v, err %v", skipped, err)
	}
	rig.setSpec(t, "S1", "a new why for S1")
	rig.draft = draftReportS1
	if drafted, _, err := rig.d.specAhead(ctx, proj, 8, 5); err != nil || !reflect.DeepEqual(drafted, []string{"S1"}) {
		t.Fatalf("the draft with no question: drafted %v, err %v", drafted, err)
	}
	rig.setSpec(t, "S1", "why S1")
	rig.draft = askingReport
	ran := len(rig.drafts)
	drafted, skipped, err := rig.d.specAhead(ctx, proj, 8, 5)
	want := []AutoSkip{{Item: "S1", Reason: "draft question; project has no adj"}}
	if err != nil || len(drafted) != 0 || !reflect.DeepEqual(skipped, want) || len(rig.drafts) != ran+1 {
		t.Fatalf("the pass after: drafted %v, skipped %+v, err %v, %d more drafts; want one draft and the first skip", drafted, skipped, err, len(rig.drafts)-ran)
	}
}

// The autopilot's question file cannot be written when a directory has its name.
// A pass that cannot record its question stops with an error, and the next pass
// asks again (S1986). An answer that cannot release the question still drafts
// (S1986): the write is reported on stderr and the draft does not fail.
func TestSpecAheadAskedFileWriteFailures(t *testing.T) {
	ctx := context.Background()
	block := func(t *testing.T, rig *specRig) string {
		t.Helper()
		path := filepath.Join(rig.d.cfg.Paths.Dir, autoAskedFile)
		if err := os.MkdirAll(rig.d.cfg.Paths.Dir, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.RemoveAll(path); err != nil {
			t.Fatal(err)
		}
		if err := os.Mkdir(path, 0o755); err != nil {
			t.Fatal(err)
		}
		return path
	}
	t.Run("a pass that cannot record its question stops", func(t *testing.T) {
		rig, proj := aheadRig(t, aheadPlan([]string{"R1"}, "S1"), aheadList("S1"))
		rig.draft = askingReport
		path := block(t, rig)
		if _, _, err := rig.d.specAhead(ctx, proj, 8, 5); err == nil {
			t.Fatal("a question that could not be recorded did not stop the step")
		}
		if err := os.Remove(path); err != nil {
			t.Fatal(err)
		}
		drafted, skipped, err := rig.d.specAhead(ctx, proj, 8, 5)
		want := []AutoSkip{{Item: "S1", Reason: "draft question; project has no adj"}}
		if err != nil || len(drafted) != 0 || !reflect.DeepEqual(skipped, want) || len(rig.drafts) != 2 {
			t.Fatalf("the pass after: drafted %v, skipped %+v, err %v, %d drafts; want the first skip and 2 drafts", drafted, skipped, err, len(rig.drafts))
		}
	})
	t.Run("an answer that cannot release its question still drafts", func(t *testing.T) {
		rig, proj := aheadRig(t, aheadPlan([]string{"R1"}, "S1"), aheadList("S1"))
		rig.draft = askingReport
		if _, _, err := rig.d.specAhead(ctx, proj, 8, 5); err != nil {
			t.Fatal(err)
		}
		block(t, rig)
		rig.draft = draftReportS1
		if _, err := rig.specDraftAnswer("Jon Test", "cache.index-store=1"); err != nil {
			t.Fatalf("an answer whose release could not be written failed: %v", err)
		}
	})
}

// With file_answers off the question is not filed either, and the slice is
// skipped as unanswered on the next pass with no draft (S1986).
func TestSpecAheadFileAnswersOffFilesNothing(t *testing.T) {
	rig, proj := askRig(t, adjNoRecord)
	reg, err := registry.Load(rig.d.cfg.RegistryPath)
	if err != nil {
		t.Fatal(err)
	}
	off := false
	reg.FileAnswers = &off
	if err := registry.Save(rig.d.cfg.RegistryPath, reg); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	_, skipped, err := rig.d.specAhead(ctx, proj, 8, 5)
	if err != nil {
		t.Fatal(err)
	}
	if want := []AutoSkip{{Item: "S1", Reason: "draft question; file_answers is off"}}; !reflect.DeepEqual(skipped, want) {
		t.Errorf("skipped %+v, want %+v", skipped, want)
	}
	rounds := len(rig.drafts)
	_, skipped, err = rig.d.specAhead(ctx, proj, 8, 5)
	if err != nil {
		t.Fatal(err)
	}
	if want := []AutoSkip{{Item: "S1", Reason: "draft question unanswered; run ork spec draft " + proj.Name + " S1"}}; !reflect.DeepEqual(skipped, want) || len(rig.drafts) != rounds {
		t.Errorf("second pass: skipped %+v, %d more drafts; want %+v and none", skipped, len(rig.drafts)-rounds, want)
	}
	if rig.adjWrites() != 0 {
		t.Errorf("filed with file_answers off: %q", rig.adjCalls())
	}
	for _, c := range rig.adjCalls() {
		if strings.HasPrefix(c, "check autopilot.") {
			t.Errorf("read a draft question with file_answers off: %q", c)
		}
	}
}

// aheadRender is the slicer render route of an ahead rig; the tests that need a
// render to fail use their own route.
var aheadRender = clitest.Route{Tool: "slicer", Args: []string{"render"}, Prefix: true, Stdout: `{}`}

// aheadNote is the slicer note route of an ahead rig.
var aheadNote = clitest.Route{Tool: "slicer", Args: []string{"note"}, Prefix: true, Stdout: `{}`}

// aheadGitRepo makes the project of an ahead rig a git repository on main, set up
// as trackingDaemonWith does, and has the daemon run the real git.
func aheadGitRepo(t *testing.T, rig *specRig, P string) {
	t.Helper()
	t.Setenv("GIT_CONFIG_GLOBAL", filepath.Join(t.TempDir(), "gitconfig"))
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	for _, key := range []string{"GIT_AUTHOR_NAME", "GIT_COMMITTER_NAME"} {
		t.Setenv(key, "Test")
	}
	for _, key := range []string{"GIT_AUTHOR_EMAIL", "GIT_COMMITTER_EMAIL"} {
		t.Setenv(key, "test@example.invalid")
	}
	rig.d.runs.deps.GitBin = "git"
	trackingWrite(t, filepath.Join(P, ".adjudicate.json"), "{\"store\":\"decisions\"}\n")
	trackingWrite(t, filepath.Join(P, ".slicer", "index.json"), "{}\n")
	trackingGit(t, P, "init", "-q", "-b", "main")
	trackingGit(t, P, "add", "-A")
	trackingGit(t, P, "commit", "-q", "-m", "init")
}

// aheadDirty writes the slice JSON and render of each item, as a spec edit leaves
// them. The fake slicer's edit writes no file, so a test writes them itself.
func aheadDirty(t *testing.T, P string, items ...string) {
	t.Helper()
	for _, id := range items {
		trackingWrite(t, filepath.Join(P, ".slicer", "slices", id+".json"), "{}\n")
		trackingWrite(t, filepath.Join(P, ".slicer", "render", "slices", id+".md"), "x\n")
	}
}

// aheadUntracked is the sorted list of untracked files of the project at P.
func aheadUntracked(t *testing.T, P string) string {
	t.Helper()
	return trackingGit(t, P, "ls-files", "--others", "--exclude-standard")
}

const promotePlan = `{"waves":[{"wave":1,"items":[{"id":"R1"},{"id":"R2"},{"id":"R3"}]}],"unplaced":[{"id":"S1","reason":"no_files"}],"unspecified":[]}`

const promoteList = `[{"id":"S1","status":"open","has_slice":false}]`

var promoteOK = clitest.Route{Tool: "slicer", Args: []string{"promote"}, Prefix: true, Stdout: `{}`}

func writePromoteRow(t *testing.T, rig *specRig) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(rig.root, "S1.json"), []byte(`{"id":"S1","title":"Promote me","slice":{"id":"S1","title":"T","sections":[{"heading":"Why","body":"why S1"}]},"notes":["row body"]}`), 0o644); err != nil {
		t.Fatal(err)
	}
}

// A no_files row is promoted from its notes before its draft, then drafted
// and spec-checked (S2182).
func TestSpecAheadPromotesARowBeforeItsDraft(t *testing.T) {
	rig, proj := aheadRig(t, promotePlan, promoteList, promoteOK)
	writePromoteRow(t, rig)
	drafted, skipped, err := rig.d.specAhead(context.Background(), proj, 8, 5)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(drafted, []string{"S1"}) || len(skipped) != 0 {
		t.Fatalf("drafted %v, skipped %v; want [S1] and none", drafted, skipped)
	}
	var file string
	for _, c := range rig.fake.CallsTo("slicer") {
		if len(c.Args) >= 6 && c.Args[0] == "promote" && c.Args[1] == "S1" && c.Args[2] == "--file" {
			file = c.Args[3]
			if !reflect.DeepEqual(c.Args[4:], []string{"--render", "--json", "--lean", "--root", proj.Path}) {
				t.Errorf("promote args %v", c.Args)
			}
		}
	}
	if file == "" {
		t.Fatal("no promote S1 call was made")
	}
	data, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	if want := "## Promote me\n\n### Why\n\nrow body\n"; string(data) != want {
		t.Errorf("promote file %q, want %q", data, want)
	}
	if reqs := rig.requests(); len(reqs) != 1 || !reflect.DeepEqual(reqs[0].SpecItems, []string{"S1"}) {
		t.Errorf("spec checks: %+v", reqs)
	}
}

// A failed promote stops spec-ahead before the draft role runs (S2182).
func TestSpecAheadPromoteFailureStopsBeforeDraft(t *testing.T) {
	failing := clitest.Route{Tool: "slicer", Args: []string{"promote"}, Prefix: true, Stderr: "promote broke", Exit: 1}
	rig, proj := aheadRig(t, promotePlan, promoteList, failing)
	writePromoteRow(t, rig)
	if _, _, err := rig.d.specAhead(context.Background(), proj, 8, 5); err == nil {
		t.Fatal("specAhead returned no error for a failed promote")
	}
	if len(rig.drafts) != 0 {
		t.Errorf("the draft role ran %d times, want 0", len(rig.drafts))
	}
}

// A promoted row whose draft stops with an owner question is still committed
// (S2182, S2057).
func TestSpecAheadCommitsAPromotedRowWhoseDraftStops(t *testing.T) {
	rig, proj := aheadRig(t, promotePlan, promoteList, promoteOK, aheadRender)
	autoEdit(t, rig.d, func(f *registry.File) { f.Projects[0].WakeCommit = true })
	aheadGitRepo(t, rig, proj.Path)
	aheadDirty(t, proj.Path, "S1")
	writePromoteRow(t, rig)
	rig.draft = askingReport
	before := trackingGit(t, proj.Path, "rev-parse", "HEAD")
	drafted, skipped, err := rig.d.specAhead(context.Background(), proj, 8, 5)
	if err != nil {
		t.Fatal(err)
	}
	if len(drafted) != 0 || len(skipped) != 1 || skipped[0].Item != "S1" {
		t.Fatalf("drafted %v, skipped %+v; want S1 skipped and nothing drafted", drafted, skipped)
	}
	if subjects := trackingGit(t, proj.Path, "log", "--format=%s", before+"..HEAD"); subjects != "Tracking edits on main after spec-ahead of S1" {
		t.Errorf("commits %q, want the promoted-row commit", subjects)
	}
	if left := trackingGit(t, proj.Path, "status", "--porcelain", "--", ".slicer/slices/S1.json", ".slicer/render/slices/S1.md"); left != "" {
		t.Errorf("S1 files still changed: %q", left)
	}
}

// Spec-ahead commits each slice it drafts on main right after the draft is
// applied, before its spec check, and takes only that slice's files: S9 and a file
// the owner staged stay as they were (S2057).
func TestSpecAheadCommitsTheDraftedSliceFiles(t *testing.T) {
	rig, proj := aheadRig(t, aheadPlan([]string{"R1", "R2", "R3"}, "S1", "S2"), aheadList("S1", "S2"), aheadRender)
	autoEdit(t, rig.d, func(f *registry.File) { f.Projects[0].WakeCommit = true })
	aheadGitRepo(t, rig, proj.Path)
	aheadDirty(t, proj.Path, "S1", "S2", "S9")
	trackingWrite(t, filepath.Join(proj.Path, "internal", "owner.go"), "package internal\n")
	trackingGit(t, proj.Path, "add", "internal/owner.go")
	before := trackingGit(t, proj.Path, "rev-parse", "HEAD")
	drafted, skipped, err := rig.d.specAhead(context.Background(), proj, 8, 5)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(drafted, []string{"S1", "S2"}) || len(skipped) != 0 {
		t.Fatalf("drafted %v, skipped %v; want [S1 S2] and none", drafted, skipped)
	}
	if subjects, want := trackingGit(t, proj.Path, "log", "--format=%s", before+"..HEAD"), "Tracking edits on main after spec-ahead of S2\nTracking edits on main after spec-ahead of S1"; subjects != want {
		t.Errorf("commits %q, want %q", subjects, want)
	}
	for _, c := range []struct{ rev, files string }{
		{"HEAD~1", ".slicer/render/slices/S1.md\n.slicer/slices/S1.json"},
		{"HEAD", ".slicer/render/slices/S2.md\n.slicer/slices/S2.json"},
	} {
		if got := trackingGit(t, proj.Path, "show", "--name-only", "--format=", c.rev); got != c.files {
			t.Errorf("%s holds %q, want %q", c.rev, got, c.files)
		}
	}
	if staged := trackingGit(t, proj.Path, "diff", "--cached", "--name-only"); staged != "internal/owner.go" {
		t.Errorf("staged %q, want the owner's file", staged)
	}
	if left := aheadUntracked(t, proj.Path); left != ".slicer/render/slices/S9.md\n.slicer/slices/S9.json" {
		t.Errorf("untracked %q, want S9's files", left)
	}
	var renders [][]string
	for _, c := range rig.fake.CallsTo("slicer") {
		if len(c.Args) > 0 && c.Args[0] == "render" {
			renders = append(renders, c.Args)
		}
	}
	want := []string{"render", "--json", "--root", proj.Path}
	if len(renders) != 2 || strings.Join(renders[0], " ") != strings.Join(want, " ") {
		t.Errorf("slicer render calls %v, want one before each commit: %v", renders, want)
	}
}

// Spec-ahead commits nothing when wake_commit is off, and nothing when the main
// checkout is on another branch: the files stay dirty for the wake step or the
// owner (adj 1296, follow-setting; the base-branch rule).
// ork:passes-on-base
func TestSpecAheadLeavesDraftFilesUncommitted(t *testing.T) {
	for _, tc := range []struct {
		name       string
		wakeCommit bool
		branch     string
	}{
		{"wake_commit off", false, "main"},
		{"wake_commit on, another branch", true, "other"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rig, proj := aheadRig(t, aheadPlan([]string{"R1", "R2", "R3"}, "S1"), aheadList("S1"), aheadRender)
			autoEdit(t, rig.d, func(f *registry.File) { f.Projects[0].WakeCommit = tc.wakeCommit })
			aheadGitRepo(t, rig, proj.Path)
			if tc.branch != "main" {
				trackingGit(t, proj.Path, "checkout", "-q", "-b", tc.branch)
			}
			aheadDirty(t, proj.Path, "S1")
			before := trackingGit(t, proj.Path, "rev-parse", "HEAD")
			drafted, skipped, err := rig.d.specAhead(context.Background(), proj, 8, 5)
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(drafted, []string{"S1"}) || len(skipped) != 0 {
				t.Fatalf("drafted %v, skipped %v; want [S1] and none", drafted, skipped)
			}
			if after := trackingGit(t, proj.Path, "rev-parse", "HEAD"); after != before {
				t.Errorf("HEAD moved from %s to %s", before, after)
			}
			if left := aheadUntracked(t, proj.Path); left != ".slicer/render/slices/S1.md\n.slicer/slices/S1.json" {
				t.Errorf("untracked %q, want S1's files", left)
			}
		})
	}
}

// A commit that fails does not stop spec-ahead: when the render before it exits 1,
// both slices are still drafted and spec-checked and nothing is committed (S2057).
// ork:passes-on-base
func TestSpecAheadGoesOnWhenTheDraftCommitFails(t *testing.T) {
	failing := clitest.Route{Tool: "slicer", Args: []string{"render"}, Prefix: true, Stderr: "render broke", Exit: 1}
	rig, proj := aheadRig(t, aheadPlan([]string{"R1", "R2", "R3"}, "S1", "S2"), aheadList("S1", "S2"), failing)
	autoEdit(t, rig.d, func(f *registry.File) { f.Projects[0].WakeCommit = true })
	aheadGitRepo(t, rig, proj.Path)
	aheadDirty(t, proj.Path, "S1", "S2")
	before := trackingGit(t, proj.Path, "rev-parse", "HEAD")
	drafted, skipped, err := rig.d.specAhead(context.Background(), proj, 8, 5)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(drafted, []string{"S1", "S2"}) || len(skipped) != 0 {
		t.Fatalf("drafted %v, skipped %v; want [S1 S2] and none", drafted, skipped)
	}
	if reqs := rig.requests(); len(reqs) != 2 || !reflect.DeepEqual(reqs[0].SpecItems, []string{"S1"}) || !reflect.DeepEqual(reqs[1].SpecItems, []string{"S2"}) {
		t.Errorf("spec checks: %+v", reqs)
	}
	if after := trackingGit(t, proj.Path, "rev-parse", "HEAD"); after != before {
		t.Errorf("HEAD moved from %s to %s", before, after)
	}
}

// A commit that git refuses does not stop spec-ahead either: a pre-commit hook
// that exits 1 makes both commits fail, and both slices are still drafted and
// spec-checked (S2057).
// ork:passes-on-base
func TestSpecAheadGoesOnWhenTheCommitIsRefused(t *testing.T) {
	rig, proj := aheadRig(t, aheadPlan([]string{"R1", "R2", "R3"}, "S1", "S2"), aheadList("S1", "S2"), aheadRender)
	autoEdit(t, rig.d, func(f *registry.File) { f.Projects[0].WakeCommit = true })
	aheadGitRepo(t, rig, proj.Path)
	if err := os.WriteFile(filepath.Join(proj.Path, ".git", "hooks", "pre-commit"), []byte("#!/bin/sh\nexit 1\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	aheadDirty(t, proj.Path, "S1", "S2")
	before := trackingGit(t, proj.Path, "rev-parse", "HEAD")
	drafted, skipped, err := rig.d.specAhead(context.Background(), proj, 8, 5)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(drafted, []string{"S1", "S2"}) || len(skipped) != 0 {
		t.Fatalf("drafted %v, skipped %v; want [S1 S2] and none", drafted, skipped)
	}
	if reqs := rig.requests(); len(reqs) != 2 {
		t.Errorf("spec checks: %+v, want one for each slice", reqs)
	}
	if after := trackingGit(t, proj.Path, "rev-parse", "HEAD"); after != before {
		t.Errorf("HEAD moved from %s to %s", before, after)
	}
}

// A section that fails after an earlier one was written still leaves the note and
// the commit for the slice: the first edit of S1 (Why) is written, the second
// (Files) exits 1, and spec-ahead stops with that error (S2057).
func TestSpecAheadCommitsAPartialApply(t *testing.T) {
	partial := clitest.Route{Tool: "slicer", Args: []string{"edit", "S1"}, Prefix: true, Seq: []clitest.Reply{{Stdout: `{"id":"S1"}`}, {Stderr: "edit broke", Exit: 1}}}
	rig, proj := aheadRig(t, aheadPlan([]string{"R1", "R2", "R3"}, "S1"), aheadList("S1"), aheadRender, partial)
	autoEdit(t, rig.d, func(f *registry.File) { f.Projects[0].WakeCommit = true })
	aheadGitRepo(t, rig, proj.Path)
	aheadDirty(t, proj.Path, "S1")
	before := trackingGit(t, proj.Path, "rev-parse", "HEAD")
	if _, _, err := rig.d.specAhead(context.Background(), proj, 8, 5); err == nil {
		t.Fatal("spec-ahead went on after a failed edit")
	}
	if notes := rig.notes(); len(notes) != 1 || notes[0][1] != "S1" {
		t.Errorf("notes %v, want one on S1", notes)
	}
	if subjects := trackingGit(t, proj.Path, "log", "--format=%s", before+"..HEAD"); subjects != "Tracking edits on main after spec-ahead of S1" {
		t.Errorf("commits %q, want the one for S1", subjects)
	}
	if left := aheadUntracked(t, proj.Path); left != "" {
		t.Errorf("untracked %q, want none", left)
	}
}

// setCalls are the slicer set calls of the rig's fake (S2177).
func (r *specRig) setCalls() [][]string {
	var out [][]string
	for _, c := range r.fake.CallsTo("slicer") {
		if len(c.Args) > 0 && c.Args[0] == "set" {
			out = append(out, c.Args)
		}
	}
	return out
}

// estimateBlock is a draft's Estimate block, which the draft reads as Size M and
// Effort 2 (S2177).
const estimateBlock = "## Estimate\nSize: M\nEffort: 2\n\n## Owner needed"

// The draft's Estimate block sets the slice's size and effort when the slice has
// neither, and a value a person set is never changed: spec-ahead sets only the
// empty ones, with one slicer set (S2177).
func TestSpecAheadSetsAnEmptySizeAndEffort(t *testing.T) {
	setRoute := clitest.Route{Tool: "slicer", Args: []string{"set"}, Prefix: true, Stdout: `{}`}
	for _, tc := range []struct {
		name, fields, sliceSize string
		flags                   []string
	}{
		{"neither set", `{}`, "", []string{"--size", "M", "--effort", "2"}},
		{"size set", `{"size":"L"}`, "", []string{"--effort", "2"}},
		{"size only in the slice object", `{}`, "L", []string{"--size", "L", "--effort", "2"}},
		{"both set", `{"size":"L","effort":3}`, "", nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rig, proj := aheadRig(t, aheadPlan([]string{"R1", "R2", "R3"}, "S1"), aheadList("S1"), setRoute)
			rig.draft = strings.Replace(draftReportS1, "## Owner needed", estimateBlock, 1)
			body := `{"id":"S1","title":"T","fields":` + tc.fields + `,"slice":{"id":"S1","title":"T","size":"` + tc.sliceSize + `","sections":[{"heading":"Why","body":"why S1"}]}}`
			if err := os.WriteFile(filepath.Join(rig.root, "S1.json"), []byte(body), 0o644); err != nil {
				t.Fatal(err)
			}
			if _, _, err := rig.d.specAhead(context.Background(), proj, 8, 5); err != nil {
				t.Fatal(err)
			}
			var want [][]string
			if tc.flags != nil {
				want = [][]string{append(append([]string{"set", "S1"}, tc.flags...), "--render", "--json", "--lean", "--root", proj.Path)}
			}
			if got := rig.setCalls(); !reflect.DeepEqual(got, want) {
				t.Errorf("slicer set calls %v, want %v", got, want)
			}
		})
	}
}

// The estimate is set before spec-ahead renders and commits the drafted files, so
// the commit takes the set too (S2177).
func TestSpecAheadSetsTheEstimateBeforeItsCommit(t *testing.T) {
	setRoute := clitest.Route{Tool: "slicer", Args: []string{"set"}, Prefix: true, Stdout: `{}`}
	rig, proj := aheadRig(t, aheadPlan([]string{"R1", "R2", "R3"}, "S1"), aheadList("S1"), aheadRender, setRoute)
	rig.draft = strings.Replace(draftReportS1, "## Owner needed", estimateBlock, 1)
	autoEdit(t, rig.d, func(f *registry.File) { f.Projects[0].WakeCommit = true })
	aheadGitRepo(t, rig, proj.Path)
	aheadDirty(t, proj.Path, "S1")
	if _, _, err := rig.d.specAhead(context.Background(), proj, 8, 5); err != nil {
		t.Fatal(err)
	}
	var order []string
	for _, c := range rig.fake.CallsTo("slicer") {
		if len(c.Args) > 0 && (c.Args[0] == "set" || c.Args[0] == "render") {
			order = append(order, c.Args[0])
		}
	}
	if want := []string{"set", "render"}; !reflect.DeepEqual(order, want) {
		t.Errorf("slicer calls %v, want %v", order, want)
	}
}

// An owner's approval sets an empty size and effort from the draft's Estimate
// block, as spec-ahead does (S2177).
func TestSpecDraftApprovalSetsAnEmptyEstimate(t *testing.T) {
	rig := draftRig(t, clitest.Route{Tool: "slicer", Args: []string{"set"}, Prefix: true, Stdout: `{}`})
	rig.draft = strings.Replace(draftReportS1, "## Owner needed", estimateBlock, 1)
	reg, err := registry.Load(rig.d.cfg.RegistryPath)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := rig.specDraft(t, "S1"); err != nil {
		t.Fatal(err)
	}
	if _, err := rig.specDraftApply("S1", "Why"); err != nil {
		t.Fatal(err)
	}
	want := [][]string{{"set", "S1", "--size", "M", "--effort", "2", "--render", "--json", "--lean", "--root", reg.Projects[0].Path}}
	if got := rig.setCalls(); !reflect.DeepEqual(got, want) {
		t.Errorf("slicer set calls %v, want %v", got, want)
	}
}

// An approval by the owner is not spec-ahead: with wake_commit on it commits
// nothing and writes no spec-ahead note (S2057).
// ork:passes-on-base
func TestSpecDraftApprovalIsNotCommitted(t *testing.T) {
	rig := draftRig(t, aheadRender, aheadNote)
	autoEdit(t, rig.d, func(f *registry.File) { f.Projects[0].WakeCommit = true })
	reg, err := registry.Load(rig.d.cfg.RegistryPath)
	if err != nil {
		t.Fatal(err)
	}
	P := reg.Projects[0].Path
	aheadGitRepo(t, rig, P)
	aheadDirty(t, P, "S1")
	before := trackingGit(t, P, "rev-parse", "HEAD")
	if _, err := rig.specDraft(t, "S1"); err != nil {
		t.Fatal(err)
	}
	if _, err := rig.specDraftApply("S1", "Why"); err != nil {
		t.Fatal(err)
	}
	if after := trackingGit(t, P, "rev-parse", "HEAD"); after != before {
		t.Errorf("HEAD moved from %s to %s", before, after)
	}
	if notes := rig.notes(); len(notes) != 0 {
		t.Errorf("notes %v, want none", notes)
	}
	if left := aheadUntracked(t, P); left != ".slicer/render/slices/S1.md\n.slicer/slices/S1.json" {
		t.Errorf("untracked %q, want S1's files", left)
	}
}

// shareProjects makes three projects named a, b and c from proj, each with its
// own temp path holding internal/a.go, and saves them in the registry.
func shareProjects(t *testing.T, rig *specRig, proj registry.Project) []registry.Project {
	t.Helper()
	var projects []registry.Project
	for _, name := range []string{"a", "b", "c"} {
		p := proj
		p.Name = name
		p.Path = t.TempDir()
		if err := os.MkdirAll(filepath.Join(p.Path, "internal"), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(p.Path, "internal", "a.go"), []byte("package internal\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		projects = append(projects, p)
	}
	if err := registry.Save(rig.d.cfg.RegistryPath, &registry.File{Version: registry.Version, Projects: projects}); err != nil {
		t.Fatal(err)
	}
	return projects
}

func noteRoots(t *testing.T, rig *specRig, projects []registry.Project) []string {
	t.Helper()
	byPath := map[string]string{}
	for _, p := range projects {
		byPath[p.Path] = p.Name
	}
	var out []string
	for _, args := range rig.notes() {
		for i := 0; i+1 < len(args); i++ {
			if args[i] == "--root" {
				out = append(out, byPath[args[i+1]])
			}
		}
	}
	return out
}

func TestSpecAheadShareTakesTurns(t *testing.T) {
	rig, proj := aheadRig(t, aheadPlan([]string{"R1", "R2", "R3"}, "S1", "S2"), aheadList("S1", "S2"),
		clitest.Route{Tool: "slicer", Args: []string{"ai", "relay", "--json", "--root", clitest.AnyArg}, File: filepath.Join("..", "..", "testdata", "cli", "slicer", "relay-v12.json")})
	projects := shareProjects(t, rig, proj)
	results, last := rig.d.specAheadShare(context.Background(), projects, "", 5)
	if got, want := noteRoots(t, rig, projects), []string{"a", "b", "c", "a", "b", "c"}; !reflect.DeepEqual(got, want) {
		t.Errorf("draft order %v, want %v", got, want)
	}
	if last != "c" {
		t.Errorf("last %q, want c", last)
	}
	for _, p := range projects {
		if results[p.Name].err != nil || len(results[p.Name].drafted) != 2 {
			t.Errorf("%s result %+v, want 2 drafted and no error", p.Name, results[p.Name])
		}
	}

	rig, proj = aheadRig(t, aheadPlan([]string{"R1", "R2", "R3"}, "S1", "S2"), aheadList("S1", "S2"),
		clitest.Route{Tool: "slicer", Args: []string{"ai", "relay", "--json", "--root", clitest.AnyArg}, File: filepath.Join("..", "..", "testdata", "cli", "slicer", "relay-v12.json")})
	projects = shareProjects(t, rig, proj)
	results, last = rig.d.specAheadShare(context.Background(), projects, "a", 5)
	if got, want := noteRoots(t, rig, projects), []string{"b", "c", "a", "b", "c", "a"}; !reflect.DeepEqual(got, want) {
		t.Errorf("after a: draft order %v, want %v", got, want)
	}
	if last != "a" {
		t.Errorf("after a: last %q, want a", last)
	}

	rig, proj = aheadRig(t, aheadPlan([]string{"R1", "R2", "R3"}, "S1", "S2"), aheadList("S1", "S2"),
		clitest.Route{Tool: "slicer", Args: []string{"ai", "relay", "--json", "--root", clitest.AnyArg}, File: filepath.Join("..", "..", "testdata", "cli", "slicer", "relay-v12.json")},
		clitest.Route{Tool: "adj", Args: []string{"contract", "--json"}, Prefix: true, Stdout: `{"contract":"adj-json v1","version":1,"pinned":null}`},
		clitest.Route{Tool: "adj", Args: []string{"check", "autopilot.s1-draft", "--json"}, Prefix: true, Stdout: adjRecordCheck("open", 42, "autopilot.s1-draft")},
		clitest.Route{Tool: "adj", Args: []string{"check", "autopilot.s1-draft-2", "--json"}, Prefix: true, Stdout: adjNoRecord},
		clitest.Route{Tool: "adj", Args: []string{"check", "autopilot.s2-draft", "--json"}, Prefix: true, Stdout: adjNoRecord},
	)
	rig.d.runs.deps.Adj = adjcli.Client{Bin: rig.fake.Bin("adj")}
	projects = shareProjects(t, rig, proj)
	projects[0].Adj = true
	if err := registry.Save(rig.d.cfg.RegistryPath, &registry.File{Version: registry.Version, Projects: projects}); err != nil {
		t.Fatal(err)
	}
	results, _ = rig.d.specAheadShare(context.Background(), projects, "", 5)
	if got, want := noteRoots(t, rig, projects), []string{"a", "b", "c", "b", "c"}; !reflect.DeepEqual(got, want) {
		t.Errorf("skipped case: draft order %v, want %v", got, want)
	}
	if got := results["a"].skipped; len(got) != 1 || got[0].Item != "S1" {
		t.Errorf("a skipped %+v, want S1", got)
	}
}

func TestAutoPassKeepsPendingWhileSpecAheadDrafts(t *testing.T) {
	rig, proj := aheadRig(t, aheadPlan([]string{"R1", "R2", "R3"}, "S1"), aheadList("S1"),
		clitest.Route{Tool: "slicer", Args: []string{"ai", "relay", "--json", "--root", clitest.AnyArg}, File: filepath.Join("..", "..", "testdata", "cli", "slicer", "relay-v12.json")})
	proj.Auto = true
	if err := registry.Save(rig.d.cfg.RegistryPath, &registry.File{Version: registry.Version, Projects: []registry.Project{proj}}); err != nil {
		t.Fatal(err)
	}
	rig.d.cfg.Clock = &fakeClock{}
	started := make(chan struct{})
	release := make(chan struct{})
	var once sync.Once
	rig.onDraft = func() { once.Do(func() { close(started) }); <-release }
	done := make(chan bool, 1)
	go func() { done <- rig.d.autoPassFor(context.Background(), "") }()
	select {
	case <-started:
	case <-time.After(testWait):
		t.Fatal("spec-ahead draft did not start")
	}
	if e := autoEntry(t, rig.d, proj.Name); e.PassStarted == "" {
		t.Errorf("while drafting = %+v, want PassStarted set", e)
	}
	close(release)
	select {
	case <-done:
	case <-time.After(testWait):
		t.Fatal("autoPassFor did not return")
	}
}

func TestSpecAheadShareKeepsDraftWhenCapFillsDuringCheck(t *testing.T) {
	rig, proj := aheadRig(t, aheadPlan([]string{"R1", "R2", "R3"}, "S1", "S2"), aheadList("S1", "S2"),
		clitest.Route{Tool: "slicer", Args: []string{"ai", "relay", "--json", "--root", clitest.AnyArg}, File: filepath.Join("..", "..", "testdata", "cli", "slicer", "relay-v12.json")})
	projects := shareProjects(t, rig, proj)
	if err := registry.Save(rig.d.cfg.RegistryPath, &registry.File{Version: registry.Version, GlobalCap: 1, Projects: projects}); err != nil {
		t.Fatal(err)
	}
	rig.onDraft = func() {
		rig.d.runs.mu.Lock()
		rig.d.runs.specAheadSlots++
		rig.d.runs.mu.Unlock()
	}
	results, last := rig.d.specAheadShare(context.Background(), projects, "", 5)
	if got := results["a"].drafted; !reflect.DeepEqual(got, []string{"S1"}) {
		t.Errorf("a drafted %v, want [S1]", got)
	}
	if last != "a" {
		t.Errorf("last %q, want a", last)
	}
	for _, name := range []string{"b", "c"} {
		if len(results[name].drafted) != 0 {
			t.Errorf("%s drafted %v, want none", name, results[name].drafted)
		}
	}
	if len(rig.notes()) != 1 {
		t.Errorf("notes %v, want 1", rig.notes())
	}
}

func TestSpecAheadShareKeepsDraftAndErrorWhenCheckFails(t *testing.T) {
	rig, proj := aheadRig(t, aheadPlan([]string{"R1", "R2", "R3"}, "S1", "S2"), aheadList("S1", "S2"),
		clitest.Route{Tool: "slicer", Args: []string{"ai", "relay", "--json", "--root", clitest.AnyArg}, File: filepath.Join("..", "..", "testdata", "cli", "slicer", "relay-v12.json")})
	projects := shareProjects(t, rig, proj)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	rig.onCheck = func() { cancel() }
	results, last := rig.d.specAheadShare(ctx, projects, "", 5)
	if got := results["a"].drafted; !reflect.DeepEqual(got, []string{"S1"}) {
		t.Errorf("a drafted %v, want [S1]", got)
	}
	if results["a"].err == nil {
		t.Errorf("a err nil, want check error")
	}
	if last != "a" {
		t.Errorf("last %q, want a", last)
	}
}

func TestSpecAheadSharesThePassAcrossProjects(t *testing.T) {
	rig, proj := aheadRig(t, aheadPlan([]string{"R1", "R2", "R3"}, "S1", "S2"), aheadList("S1", "S2"),
		clitest.Route{Tool: "slicer", Args: []string{"ai", "relay", "--json", "--root", clitest.AnyArg}, File: filepath.Join("..", "..", "testdata", "cli", "slicer", "relay-v12.json")})
	projects := shareProjects(t, rig, proj)
	for i := range projects {
		projects[i].Auto = true
	}
	if err := registry.Save(rig.d.cfg.RegistryPath, &registry.File{Version: registry.Version, GlobalCap: 1, Projects: projects}); err != nil {
		t.Fatal(err)
	}
	rig.d.cfg.Clock = &fakeClock{}
	if !rig.d.autoPassFor(context.Background(), "") {
		t.Fatal("autoPassFor ran no project")
	}
	if got, want := noteRoots(t, rig, projects), []string{"a", "b", "c", "a", "b", "c"}; !reflect.DeepEqual(got, want) {
		t.Errorf("draft order %v, want %v", got, want)
	}
	rig.d.auto.mu.Lock()
	if got := rig.d.auto.aheadLast; got != "c" {
		t.Errorf("aheadLast %q, want c", got)
	}
	rig.d.auto.aheadLast = "a"
	rig.d.auto.mu.Unlock()
	before := len(rig.notes())
	if !rig.d.autoPassFor(context.Background(), "") {
		t.Fatal("second autoPassFor ran no project")
	}
	notes := rig.notes()[before:]
	var got []string
	byPath := map[string]string{}
	for _, p := range projects {
		byPath[p.Path] = p.Name
	}
	for _, args := range notes {
		for i := 0; i+1 < len(args); i++ {
			if args[i] == "--root" {
				got = append(got, byPath[args[i+1]])
			}
		}
	}
	if len(got) == 0 || got[0] != "b" {
		t.Errorf("second pass notes %v, want first b", got)
	}
}

// S2142 (adj 1451, 1453): with the routine setting on, ork decides the draft's
// question for the owner when every question of the draft is routine, and it
// decides one draft record per slice.

// routineAskedOwner is askedOwner with every question marked routine.
const routineAskedOwner = "Question: Which store holds the index?\nOptions:\n1. file: one JSON file\n2. memory: rebuilt at each start\n" +
	"Recommend: 2 - nothing reads it across restarts\nRoutine: yes\nDecision key: cache.index-store\n\n" +
	"Question: What names the flag?\nOptions:\n1. short: -x\n2. long: --extra\nRecommend: 2 - flags are spelled out\nRoutine: yes\n"

// routineAsking is askingReport with routineAskedOwner for its questions.
var routineAsking = strings.Replace(askingReport, askedOwner, routineAskedOwner, 1)

// routineMajorAsking is routineAsking with the second question's key in a major
// area (adj 1460).
var routineMajorAsking = strings.Replace(routineAsking, "Recommend: 2 - flags are spelled out\nRoutine: yes\n", "Recommend: 2 - flags are spelled out\nRoutine: yes\nDecision key: stack.flags\n", 1)

// adjDecideRoute answers the adj decide calls of a spec-ahead pass.
var adjDecideRoute = clitest.Route{Tool: "adj", Args: []string{"decide"}, Prefix: true}

// adjAnswerKeyRoute finds the draft's own decision key, cache.index-store, free:
// checkDraftKeys looks it up in the draft text, and a key that cannot be read makes
// the draft's question not routine.
var adjAnswerKeyRoute = clitest.Route{Tool: "adj", Args: []string{"check", answerKey, "--json"}, Prefix: true, Stdout: adjNoRecord}

// adjFlagKeyRoute finds the flag question's key, stack.flags, free, for the same reason.
var adjFlagKeyRoute = clitest.Route{Tool: "adj", Args: []string{"check", "stack.flags", "--json"}, Prefix: true, Stdout: adjNoRecord}

// adjCallsWith lists the adj calls the fake saw whose verb is verb.
func adjCallsWith(r *specRig, verb string) []string {
	var out []string
	for _, c := range r.adjCalls() {
		if strings.HasPrefix(c, verb+" ") {
			out = append(out, c)
		}
	}
	return out
}

// The draft's question is decided as ork's own when the setting is on and every
// question is routine, and the skip reason names the record.
func TestSpecAheadDecidesRoutineDraftQuestion(t *testing.T) {
	// The first pass checks the key before the draft and in AskRecord. The record
	// is filed as 42 and then decided by ork in the same pass.
	rig, proj := askRigRoutes(t, []clitest.Route{adjDecideRoute, adjAnswerKeyRoute}, adjNoRecord, adjNoRecord)
	rig.draft = routineAsking
	autoEdit(t, rig.d, func(f *registry.File) { f.Projects[0].AutoAnswerRoutine = true })
	proj.AutoAnswerRoutine = true
	drafted, skipped, err := rig.d.specAhead(context.Background(), proj, 8, 5)
	if err != nil {
		t.Fatal(err)
	}
	if len(drafted) != 0 || len(skipped) != 1 || !strings.Contains(skipped[0].Reason, "draft question decided by ork; adj 42") {
		t.Fatalf("drafted %v, skipped %+v; want S1 skipped with adj 42 decided by ork", drafted, skipped)
	}
	decides := adjCallsWith(rig, "decide")
	if len(decides) != 1 {
		t.Fatalf("%d decide calls, want 1: %q", len(decides), decides)
	}
	for _, want := range []string{"decide 42 --text cache.index-store: 2 - memory", "--by ork-autopilot", "standing delegation"} {
		if !strings.Contains(decides[0], want) {
			t.Errorf("decide lacks %q: %q", want, decides[0])
		}
	}
	if asks := draftAsks(rig); len(asks) != 1 {
		t.Errorf("%d adj asks, want 1: %q", len(asks), asks)
	}
}

// A draft that is not all routine, or a project whose setting is off, files its
// question and decides nothing.
// ork:passes-on-base (it asserts that no decision is made, which holds before the routine code exists).
func TestSpecAheadLeavesDraftQuestionToOwner(t *testing.T) {
	for _, tc := range []struct {
		name  string
		on    bool
		draft string
	}{
		{"setting off", false, routineAsking},
		{"a major question among routine ones", true, routineMajorAsking},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rig, proj := askRigRoutes(t, []clitest.Route{adjDecideRoute, adjAnswerKeyRoute, adjFlagKeyRoute}, adjNoRecord, adjNoRecord)
			rig.draft = tc.draft
			autoEdit(t, rig.d, func(f *registry.File) { f.Projects[0].AutoAnswerRoutine = tc.on })
			proj.AutoAnswerRoutine = tc.on
			_, skipped, err := rig.d.specAhead(context.Background(), proj, 8, 5)
			if err != nil {
				t.Fatal(err)
			}
			if len(skipped) != 1 || !strings.HasPrefix(skipped[0].Reason, "draft question; adj 42") {
				t.Fatalf("skipped %+v, want the question filed as adj 42", skipped)
			}
			if decides := adjCallsWith(rig, "decide"); len(decides) != 0 {
				t.Errorf("decide calls %q, want none", decides)
			}
			if n := rig.adjWrites(); n != 1 {
				t.Errorf("%d adj writes, want the ask only: %q", n, rig.adjCalls())
			}
		})
	}
}

// When an earlier draft record of the slice was decided by ork, the redraft's new
// routine question is filed and left open.
// ork:passes-on-base (it guards against a second decision, which only the routine code could make).
func TestSpecAheadDecidesOneDraftRecordPerSlice(t *testing.T) {
	byOrk, err := json.Marshal(adjcli.Record{ID: 42, Key: draftKey, Status: "decided", DecidedBy: "ork-autopilot", Context: draftContext42, Decision: draftDecision42})
	if err != nil {
		t.Fatal(err)
	}
	extra := []clitest.Route{
		{Tool: "adj", Args: []string{"show", "42"}, Prefix: true, Stdout: string(byOrk)},
		adjDecideRoute,
		adjAnswerKeyRoute,
	}
	rig, proj := askRigRoutes(t, extra, adjRecordCheck("decided", 42, draftKey))
	rig.draft = routineAsking
	autoEdit(t, rig.d, func(f *registry.File) { f.Projects[0].AutoAnswerRoutine = true })
	proj.AutoAnswerRoutine = true
	_, skipped, err := rig.d.specAhead(context.Background(), proj, 8, 5)
	if err != nil {
		t.Fatal(err)
	}
	if len(skipped) != 1 || !strings.HasPrefix(skipped[0].Reason, "draft question; adj 42") {
		t.Fatalf("skipped %+v, want the redraft's question filed as adj 42", skipped)
	}
	if asks := draftAsks(rig); len(asks) != 1 || !strings.Contains(asks[0], "--key "+draftKey2) {
		t.Errorf("asks %q, want the redraft's question under %s", asks, draftKey2)
	}
	if decides := adjCallsWith(rig, "decide"); len(decides) != 0 {
		t.Errorf("decide calls %q, want none for the redraft", decides)
	}
}

func singleAheadProject(t *testing.T, rig *specRig, proj registry.Project, adj bool) []registry.Project {
	t.Helper()
	proj.Adj = adj
	proj.SpecAheadBuffer = 9
	if err := registry.Save(rig.d.cfg.RegistryPath, &registry.File{Version: registry.Version, Projects: []registry.Project{proj}}); err != nil {
		t.Fatal(err)
	}
	if adj {
		rig.d.runs.deps.Adj = adjcli.Client{Bin: rig.fake.Bin("adj")}
	}
	return []registry.Project{proj}
}

func TestSpecAheadSkippedPicksDoNotFillTheBatch(t *testing.T) {
	extra := []clitest.Route{{Tool: "adj", Args: []string{"contract", "--json"}, Prefix: true, Stdout: `{"contract":"adj-json v1","version":1,"pinned":null}`}}
	for i, id := range []string{"S1", "S2", "S3"} {
		key := "autopilot." + strings.ToLower(id) + "-draft"
		extra = append(extra,
			clitest.Route{Tool: "adj", Args: []string{"check", key, "--json"}, Prefix: true, Stdout: adjRecordCheck("open", 41+i, key)},
			clitest.Route{Tool: "adj", Args: []string{"check", key + "-2", "--json"}, Prefix: true, Stdout: adjNoRecord})
	}
	for _, id := range []string{"S4", "S5", "S6", "S7"} {
		key := "autopilot." + strings.ToLower(id) + "-draft"
		extra = append(extra, clitest.Route{Tool: "adj", Args: []string{"check", key, "--json"}, Prefix: true, Stdout: adjNoRecord})
	}
	for _, id := range []string{"S4", "S5"} {
		extra = append(extra,
			clitest.Route{Tool: "slicer", Args: []string{"show", id}, Prefix: true, Stdout: fmt.Sprintf(`{"id":%q,"title":"T","slice":{"id":%q,"title":"T","sections":[{"heading":"Why","body":"why %s"}]}}`, id, id, id)},
			clitest.Route{Tool: "slicer", Args: []string{"edit", id}, Prefix: true, Stdout: fmt.Sprintf(`{"id":%q}`, id)})
	}
	routes := append([]clitest.Route{{Tool: "slicer", Args: []string{"ai", "relay", "--json", "--root", clitest.AnyArg}, File: filepath.Join("..", "..", "testdata", "cli", "slicer", "relay-v12.json")}}, extra...)
	rig, proj := aheadRig(t, aheadPlan(ready8, "S1", "S2", "S3", "S4", "S5", "S6", "S7"), aheadList("S1", "S2", "S3", "S4", "S5", "S6", "S7"), routes...)
	projects := singleAheadProject(t, rig, proj, true)
	results, _ := rig.d.specAheadShare(context.Background(), projects, "", 2)
	if got := results[proj.Name].drafted; !reflect.DeepEqual(got, []string{"S4", "S5"}) {
		t.Errorf("drafted %v, want [S4 S5]", got)
	}
	if got := results[proj.Name].skipped; len(got) != 3 {
		t.Fatalf("skipped %+v, want 3", got)
	} else {
		for i, id := range []string{"S1", "S2", "S3"} {
			if got[i].Item != id || !strings.Contains(got[i].Reason, "draft question open") {
				t.Errorf("skipped[%d] %+v, want %s with draft question open", i, got[i], id)
			}
		}
	}
	if len(rig.drafts) != 2 {
		t.Errorf("draft role ran %d times, want 2", len(rig.drafts))
	}
}

// ork:passes-on-base
func TestSpecAheadAskedDraftsFillTheBatch(t *testing.T) {
	rig, proj := aheadRig(t, aheadPlan(ready8, "S1", "S2", "S3", "S4"), aheadList("S1", "S2", "S3", "S4"),
		clitest.Route{Tool: "slicer", Args: []string{"ai", "relay", "--json", "--root", clitest.AnyArg}, File: filepath.Join("..", "..", "testdata", "cli", "slicer", "relay-v12.json")})
	rig.draft = askingReport
	projects := singleAheadProject(t, rig, proj, false)
	rig.d.specAheadShare(context.Background(), projects, "", 2)
	if len(rig.drafts) != 2 {
		t.Fatalf("draft role ran %d times, want 2", len(rig.drafts))
	}
	for _, d := range rig.drafts {
		if d.SpecItems[0] == "S3" || d.SpecItems[0] == "S4" {
			t.Errorf("drafted %v, want only S1 and S2", d.SpecItems)
		}
	}
}
