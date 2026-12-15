// SPDX-License-Identifier: GPL-3.0-or-later

package daemon

import (
	"context"
	"encoding/json"
	"fmt"
	"reflect"
	"strings"
	"testing"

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
	rig, proj := aheadRig(t, aheadPlan([]string{"R1", "R2", "R3"}, "S1", "S2"), aheadList("S1", "S2"))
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

// askRig is an aheadRig whose project uses adj and whose draft asks the owner.
// Each `adj check` of the draft key answers the next of checks, and the last for
// every call after.
func askRig(t *testing.T, checks ...string) (*specRig, registry.Project) {
	t.Helper()
	seq := make([]clitest.Reply, len(checks))
	for i, c := range checks {
		seq[i] = clitest.Reply{Stdout: c}
	}
	rig, _ := aheadRig(t, aheadPlan([]string{"R1", "R2", "R3"}, "S1"), aheadList("S1"),
		clitest.Route{Tool: "adj", Args: []string{"contract", "--json"}, Prefix: true, Stdout: `{"contract":"adj-json v1","version":1,"pinned":null}`},
		clitest.Route{Tool: "adj", Args: []string{"check", "autopilot.s1-draft", "--json"}, Prefix: true, Seq: seq},
		clitest.Route{Tool: "adj", Args: []string{"ask"}, Prefix: true, Stdout: "42\n"})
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

// adj 1108: a filed draft question that the owner has decided or closed still
// skips the slice. The pass does not redraft it or file again; the owner runs
// ork spec draft ID --answer.
func TestSpecAheadSkipsADecidedOrClosedDraftQuestion(t *testing.T) {
	for _, tc := range []struct{ state, check string }{
		{"decided", `{"decided":[{"id":42,"key":"autopilot.s1-draft"}],"open":[],"closed":[]}`},
		{"closed", `{"decided":[],"open":[],"closed":[{"id":42,"key":"autopilot.s1-draft"}]}`},
	} {
		rig, proj := askRig(t, tc.check)
		drafted, skipped, err := rig.d.specAhead(context.Background(), proj, 8, 5)
		if err != nil {
			t.Fatalf("%s: %v", tc.state, err)
		}
		if len(drafted) != 0 || len(skipped) != 1 || skipped[0].Item != "S1" ||
			!strings.Contains(skipped[0].Reason, tc.state) || !strings.Contains(skipped[0].Reason, "adj 42") {
			t.Errorf("%s: drafted %v, skipped %+v; want S1 skipped with %s and adj 42", tc.state, drafted, skipped, tc.state)
		}
		if len(rig.drafts) != 0 || rig.adjWrites() != 0 || len(rig.edits()) != 0 || len(rig.notes()) != 0 {
			t.Errorf("%s: the pass drafted %d times, filed %d, wrote %d sections and %d notes; want none", tc.state, len(rig.drafts), rig.adjWrites(), len(rig.edits()), len(rig.notes()))
		}
	}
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

// With file_answers off the question is not filed either.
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
	_, skipped, err := rig.d.specAhead(context.Background(), proj, 8, 5)
	if err != nil {
		t.Fatal(err)
	}
	if want := []AutoSkip{{Item: "S1", Reason: "draft question; file_answers is off"}}; !reflect.DeepEqual(skipped, want) {
		t.Errorf("skipped %+v, want %+v", skipped, want)
	}
	if rig.adjWrites() != 0 {
		t.Errorf("filed with file_answers off: %q", rig.adjCalls())
	}
}
