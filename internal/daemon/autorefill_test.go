// SPDX-License-Identifier: GPL-3.0-or-later

package daemon

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/squalor-xyz/ork/internal/adjcli"
	"github.com/squalor-xyz/ork/internal/clitest"
	"github.com/squalor-xyz/ork/internal/engine"
	"github.com/squalor-xyz/ork/internal/registry"
	"github.com/squalor-xyz/ork/internal/runrec"
)

// refillRig is a specRig for the autopilot refill (S1617): the project has auto
// on, slicer's plan-parallel and list answer what the test sets, and every role
// but the spec check holds its slot until the test ends.
type refillRig struct {
	*specRig
	started chan string // the worktree name of each role that began
}

// refillPlan is a plan-parallel answer with one wave of the given items.
func refillPlan(ids ...string) string {
	var items []string
	for _, id := range ids {
		items = append(items, fmt.Sprintf(`{"id":%q,"title":"T"}`, id))
	}
	return `{"width":4,"waves":[{"wave":1,"items":[` + strings.Join(items, ",") + `]}]}`
}

// refillLocalRoute plans the item's implementer on the local vendor.
func refillLocalRoute(item string) clitest.Route {
	return clitest.Route{Tool: "slicer", Args: []string{"relay-roles", "recommend", item}, Prefix: true, Stdout: `{"roles":[{"role":"implementer","row":{"agent":"claude-local","model":"qwen3.8-27b","reasoning":"medium"}},{"role":"reviewer","row":{"id":"r5","agent":"Claude Code","vendor":"Claude","model":"opus","reasoning":"medium"},"alternatives":[{"id":"r16","agent":"Claude Code","vendor":"Claude","model":"sonnet-spec","reasoning":"low"}]}]}`}
}

// refillAdjRoutes answers adj for a project with adj on: the check replies in
// order (the last repeats), and ask answers with id 42.
func refillAdjRoutes(checks ...string) []clitest.Route {
	var seq []clitest.Reply
	for _, c := range checks {
		seq = append(seq, clitest.Reply{Stdout: c})
	}
	return []clitest.Route{
		{Tool: "adj", Args: []string{"contract", "--json"}, Prefix: true, Stdout: `{"contract":"adj-json v1","version":1,"pinned":null}`},
		{Tool: "adj", Args: []string{"check"}, Prefix: true, Seq: seq},
		{Tool: "adj", Args: []string{"ask"}, Prefix: true, Stdout: "42\n"},
	}
}

const refillNotFound = `{"result":"not found"}`

// refillOpen is adj's answer for a key filed as record 42.
func refillOpen(key string) string {
	return `{"open":[{"id":42,"key":"` + key + `"}]}`
}

// refillReport is a spec check report with one question on S1 (keyed when key
// is set) and S2 ready.
func refillReport(key string) string {
	text := "## Slice S1\nQuestion: Which store holds the index?\nOptions:\n1. file: one JSON file\n2. memory: rebuilt at each start\nRecommend: 2 - nothing reads it across restarts\n"
	if key != "" {
		text += "Decision key: " + key + "\n"
	}
	return text + "\n## Slice S2\nReady\n\n## Owner needed\nnone\n"
}

// newRefillRig makes the rig with the global cap, the plan-parallel answer and
// the items slicer lists in the planned wave. extra routes go first.
func newRefillRig(t *testing.T, global int, plan string, ids []string, extra ...clitest.Route) *refillRig {
	t.Helper()
	stubCommandsOnPATH(t, "claude-local")
	var list []string
	for _, id := range ids {
		list = append(list, fmt.Sprintf(`{"id":%q,"title":"T","fields":{"release_target":"v1.4","wave":1}}`, id))
	}
	routes := append(slices.Clone(extra),
		clitest.Route{Tool: "slicer", Args: []string{"plan-parallel"}, Prefix: true, Stdout: plan},
		clitest.Route{Tool: "slicer", Args: []string{"list"}, Prefix: true, Stdout: "[" + strings.Join(list, ",") + "]"},
	)
	rig := &refillRig{specRig: newSpecRig(t, rulesJSON(u11), routes...), started: make(chan string, 32)}
	rig.readyReport = true
	orig := rig.d.runs.deps.Runner
	rig.d.runs.deps.Runner = roundRunner(func(ctx context.Context, r engine.Request) (engine.Result, error) {
		if r.Role == engine.RoleSpecCheck || r.Role == engine.RoleSpecDraft {
			return orig.Run(ctx, r)
		}
		rig.started <- filepath.Base(r.Worktree)
		<-ctx.Done()
		return engine.Result{}, ctx.Err()
	})
	autoEdit(t, rig.d, func(f *registry.File) {
		f.GlobalCap = global
		f.Projects[0].Auto = true
	})
	return rig
}

// withAdj turns adj on for the project and points the daemon at the fake.
func (r *refillRig) withAdj(t *testing.T) {
	t.Helper()
	autoEdit(t, r.d, func(f *registry.File) { f.Projects[0].Adj = true })
	r.d.runs.deps.Adj = adjcli.Client{Bin: r.fake.Bin("adj")}
}

// hold starts a run of the item that keeps its slot, cloud or local.
func (r *refillRig) hold(t *testing.T, id string, local bool) {
	t.Helper()
	p := RunParams{Project: "p", Item: id}
	if local {
		p.Lineup = map[string][]runrec.LineupEntry{engine.RoleImplementer: {{Vendor: "claude-local", Model: "qwen3.8-27b", Effort: "medium"}}}
	}
	if _, err := r.d.startRun(context.Background(), p); err != nil {
		t.Fatal(err)
	}
	r.expect(t, id)
}

// expect waits for one role start per item, in any order.
func (r *refillRig) expect(t *testing.T, items ...string) {
	t.Helper()
	want := slices.Clone(items)
	for range items {
		select {
		case got := <-r.started:
			i := slices.Index(want, got)
			if i < 0 {
				t.Fatalf("role started for %s, want one of %v", got, items)
			}
			want = slices.Delete(want, i, i+1)
		case <-time.After(5 * time.Second):
			t.Fatalf("roles did not start for %v", want)
		}
	}
}

// expectNone checks that no further role starts.
func (r *refillRig) expectNone(t *testing.T) {
	t.Helper()
	select {
	case got := <-r.started:
		t.Fatalf("role started for %s", got)
	case <-time.After(150 * time.Millisecond):
	}
}

// checkedItems is every item a spec check role was asked about.
func (r *refillRig) checkedItems() []string {
	var out []string
	for _, req := range r.requests() {
		out = append(out, req.SpecItems...)
	}
	return out
}

// refill runs the refill step for the project.
func (r *refillRig) refill(t *testing.T) ([]string, []AutoSkip) {
	t.Helper()
	proj, err := r.d.registered("p")
	if err != nil {
		t.Fatal(err)
	}
	started, skipped, err := r.d.autoRefill(context.Background(), proj)
	if err != nil {
		t.Fatalf("autoRefill: %v", err)
	}
	return started, skipped
}

// asks is the adj ask calls made so far.
func (r *refillRig) asks() [][]string {
	var out [][]string
	for _, c := range r.fake.CallsTo("adj") {
		if c.Args[0] == "ask" {
			out = append(out, c.Args)
		}
	}
	return out
}

// argValues is the values that follow each occurrence of flag.
func argValues(args []string, flag string) []string {
	var out []string
	for i, a := range args {
		if a == flag && i+1 < len(args) {
			out = append(out, args[i+1])
		}
	}
	return out
}

func TestAutoRefillStartsTheNextWaveWithinFreeSlots(t *testing.T) {
	rig := newRefillRig(t, 2, refillPlan("S1", "S2", "S3"), []string{"S1", "S2", "S3"})
	rig.hold(t, "S9", false)

	rig.d.autoPass(context.Background())

	rig.expect(t, "S1")
	rig.expectNone(t)
	if got := rig.checkedItems(); !reflect.DeepEqual(got, []string{"S1"}) {
		t.Errorf("spec checked %v, want only S1", got)
	}
	report := autoReport(t, rig.d)
	if len(report.Projects) != 1 || !reflect.DeepEqual(report.Projects[0].Started, []string{"S1"}) || len(report.Projects[0].Skipped) != 0 {
		t.Errorf("status = %+v, want started [S1] and nothing skipped", report.Projects)
	}
}

func TestAutoRefillCountsLocalSlotsForLocalPlans(t *testing.T) {
	rig := newRefillRig(t, 1, refillPlan("S1", "S2"), []string{"S1", "S2"}, refillLocalRoute("S2"))
	rig.hold(t, "S9", false)

	started, skipped := rig.refill(t)

	rig.expect(t, "S2")
	rig.expectNone(t)
	if !reflect.DeepEqual(started, []string{"S2"}) || len(skipped) != 0 {
		t.Errorf("started %v skipped %v, want [S2] and none", started, skipped)
	}
	if got := rig.checkedItems(); !reflect.DeepEqual(got, []string{"S2"}) {
		t.Errorf("spec checked %v, want only S2", got)
	}
}

func TestAutoRefillSkipsHeldSlices(t *testing.T) {
	plan := `{"width":4,"waves":[{"wave":1,"items":[{"id":"S1","title":"T"}]}],"held":[{"id":"S2","title":"T","flags":["needs-owner"]}]}`
	rig := newRefillRig(t, 3, plan, []string{"S1", "S2"})

	started, skipped := rig.refill(t)

	rig.expect(t, "S1")
	rig.expectNone(t)
	if !reflect.DeepEqual(started, []string{"S1"}) || len(skipped) != 0 {
		t.Errorf("started %v skipped %v, want [S1] and none", started, skipped)
	}
	if got := rig.checkedItems(); !reflect.DeepEqual(got, []string{"S1"}) {
		t.Errorf("spec checked %v, want only S1", got)
	}
}

func TestAutoRefillFilesASpecQuestionAndSkips(t *testing.T) {
	const key = "cli.example-key"
	secondPlan := `{"width":4,"in_flight":[{"id":"S2","title":"T"}],"waves":[{"wave":1,"items":[{"id":"S1","title":"T"}]}]}`
	routes := append(refillAdjRoutes(refillNotFound, refillNotFound, refillOpen(key)),
		clitest.Route{Tool: "slicer", Args: []string{"plan-parallel"}, Prefix: true, Seq: []clitest.Reply{{Stdout: refillPlan("S1", "S2")}, {Stdout: secondPlan}}})
	rig := newRefillRig(t, 3, "", []string{"S1", "S2"}, routes...)
	rig.withAdj(t)
	rig.readyReport = false
	rig.report = refillReport(key)

	started, skipped := rig.refill(t)

	rig.expect(t, "S2")
	rig.expectNone(t)
	asks := rig.asks()
	if len(asks) != 1 {
		t.Fatalf("adj ask called %d times, want 1: %v", len(asks), asks)
	}
	args := asks[0]
	if args[1] != "Which store holds the index?" {
		t.Errorf("title = %q", args[1])
	}
	if got := argValues(args, "--key"); !reflect.DeepEqual(got, []string{key}) {
		t.Errorf("key = %v", got)
	}
	if got := argValues(args, "--option"); !reflect.DeepEqual(got, []string{"file:one JSON file", "memory:rebuilt at each start"}) {
		t.Errorf("options = %v", got)
	}
	if got := argValues(args, "--recommend"); !reflect.DeepEqual(got, []string{"memory"}) {
		t.Errorf("recommend = %v", got)
	}
	if got := argValues(args, "--reasoning"); !reflect.DeepEqual(got, []string{"nothing reads it across restarts"}) {
		t.Errorf("reasoning = %v", got)
	}
	if got := argValues(args, "--ref"); !reflect.DeepEqual(got, []string{"S1"}) {
		t.Errorf("ref = %v", got)
	}
	if !reflect.DeepEqual(started, []string{"S2"}) || !reflect.DeepEqual(skipped, []AutoSkip{{Item: "S1", Reason: "adj 42", filed: []int{42}}}) {
		t.Errorf("started %v skipped %v, want [S2] and S1 for adj 42", started, skipped)
	}

	// The spec is unchanged and the record is open: nothing new is filed, and S1
	// stays out.
	started, skipped = rig.refill(t)
	rig.expectNone(t)
	if len(rig.asks()) != 1 || len(rig.requests()) != 1 {
		t.Errorf("second pass: %d asks and %d spec check rounds, want 1 and 1", len(rig.asks()), len(rig.requests()))
	}
	if len(started) != 0 || !reflect.DeepEqual(skipped, []AutoSkip{{Item: "S1", Reason: "waits on adj 42"}}) {
		t.Errorf("second pass: started %v skipped %v, want none and S1 waiting on adj 42", started, skipped)
	}
}

func TestAutoRefillKeysAnUnkeyedQuestion(t *testing.T) {
	if got := autoQuestionKey("S1", 0); got != "autopilot.s1-q1" {
		t.Fatalf("autoQuestionKey(S1, 0) = %q, want autopilot.s1-q1", got)
	}
	secondPlan := `{"width":4,"in_flight":[{"id":"S2","title":"T"}],"waves":[{"wave":1,"items":[{"id":"S1","title":"T"}]}]}`
	routes := append(refillAdjRoutes(refillNotFound, refillOpen("autopilot.s1-q1")),
		clitest.Route{Tool: "slicer", Args: []string{"plan-parallel"}, Prefix: true, Seq: []clitest.Reply{{Stdout: refillPlan("S1", "S2")}, {Stdout: secondPlan}}})
	rig := newRefillRig(t, 3, "", []string{"S1", "S2"}, routes...)
	rig.withAdj(t)
	rig.readyReport = false
	rig.report = refillReport("")

	_, skipped := rig.refill(t)

	rig.expect(t, "S2")
	asks := rig.asks()
	if len(asks) != 1 || !reflect.DeepEqual(argValues(asks[0], "--key"), []string{"autopilot.s1-q1"}) {
		t.Fatalf("first pass asks = %v, want one under autopilot.s1-q1", asks)
	}
	if !reflect.DeepEqual(skipped, []AutoSkip{{Item: "S1", Reason: "adj 42", filed: []int{42}}}) {
		t.Errorf("first pass skipped %v, want S1 for adj 42", skipped)
	}

	started, skipped := rig.refill(t)
	if len(rig.asks()) != 1 {
		t.Errorf("second pass asked again: %v", rig.asks())
	}
	if len(started) != 0 || !reflect.DeepEqual(skipped, []AutoSkip{{Item: "S1", Reason: "adj 42"}}) {
		t.Errorf("second pass: started %v skipped %v, want none and S1 for adj 42", started, skipped)
	}
}

// ork:passes-on-base
func TestAutoRefillWithNoFreeSlotStartsNothing(t *testing.T) {
	rig := newRefillRig(t, 1, refillPlan("S1", "S2"), []string{"S1", "S2"}, refillLocalRoute("S2"))
	rig.hold(t, "S9", false)
	for i := 1; i <= engine.LocalSlotCap; i++ {
		rig.hold(t, fmt.Sprintf("L%d", i), true)
	}
	before := len(rig.fake.Calls())

	started, skipped := rig.refill(t)

	rig.expectNone(t)
	if len(started) != 0 || len(skipped) != 0 {
		t.Errorf("started %v skipped %v, want none", started, skipped)
	}
	for _, c := range rig.fake.Calls()[before:] {
		t.Errorf("the pass called %s %v with no slot free", c.Tool, c.Args)
	}
	if len(rig.requests()) != 0 {
		t.Errorf("the pass ran %d spec check rounds with no slot free", len(rig.requests()))
	}
}

// ork:passes-on-base
func TestAutoRefillLeavesProjectsWithAutoOff(t *testing.T) {
	rig := newRefillRig(t, 3, refillPlan("S1"), []string{"S1"})
	const other = "/elsewhere/q"
	autoEdit(t, rig.d, func(f *registry.File) {
		q := f.Projects[0]
		q.Name, q.Path, q.Auto = "q", other, false
		f.Projects = append(f.Projects, q)
	})

	rig.d.autoPass(context.Background())

	rig.expect(t, "S1") // the project with auto on
	// The handoff snapshot reads every project; the refill reads only a project
	// with auto on, so it never lists or plans roles for q.
	for _, c := range rig.fake.Calls() {
		if slices.Contains(c.Args, other) && (c.Args[0] == "list" || c.Args[0] == "relay-roles") {
			t.Errorf("the refill touched the project with auto off: %s %v", c.Tool, c.Args)
		}
	}
	runs, err := rig.store.List()
	if err != nil || len(runs) != 1 || runs[0].Snapshot().Project != "p" {
		t.Errorf("runs = %d, %v; want one run of p", len(runs), err)
	}
}

func TestAutoRefillWithoutAdjSkipsQuestions(t *testing.T) {
	rig := newRefillRig(t, 3, refillPlan("S1", "S2"), []string{"S1", "S2"})
	rig.readyReport = false
	rig.report = refillReport("cli.example-key")

	started, skipped := rig.refill(t)

	rig.expect(t, "S2")
	if !reflect.DeepEqual(started, []string{"S2"}) || !reflect.DeepEqual(skipped, []AutoSkip{{Item: "S1", Reason: "spec question; project has no adj"}}) {
		t.Errorf("started %v skipped %v, want [S2] and S1 with no adj", started, skipped)
	}
	if calls := rig.fake.CallsTo("adj"); len(calls) != 0 {
		t.Errorf("adj was called: %v", calls)
	}
}

// Implement step 3: a project whose file_answers is off does not file.
func TestAutoRefillWithFileAnswersOffSkipsQuestions(t *testing.T) {
	rig := newRefillRig(t, 3, refillPlan("S1", "S2"), []string{"S1", "S2"}, refillAdjRoutes(refillNotFound)...)
	rig.withAdj(t)
	autoEdit(t, rig.d, func(f *registry.File) {
		off := false
		f.FileAnswers = &off
	})
	rig.readyReport = false
	rig.report = refillReport("")

	started, skipped := rig.refill(t)

	rig.expect(t, "S2")
	if !reflect.DeepEqual(started, []string{"S2"}) || !reflect.DeepEqual(skipped, []AutoSkip{{Item: "S1", Reason: "spec question; file_answers is off"}}) {
		t.Errorf("started %v skipped %v, want [S2] and S1 with file_answers off", started, skipped)
	}
	if asks := rig.asks(); len(asks) != 0 {
		t.Errorf("filed with file_answers off: %v", asks)
	}
}

// Implement step 3: a slice with no spec, or a finding, is skipped with the
// reason and never started.
func TestAutoRefillSkipsASliceWithoutASpec(t *testing.T) {
	rig := newRefillRig(t, 3, refillPlan("S1", "S2"), []string{"S1", "S2"})
	rig.noSpec(t, "S1")

	started, skipped := rig.refill(t)

	rig.expect(t, "S2")
	if !reflect.DeepEqual(started, []string{"S2"}) || !reflect.DeepEqual(skipped, []AutoSkip{{Item: "S1", Reason: "no spec"}}) {
		t.Errorf("started %v skipped %v, want [S2] and S1 with no spec", started, skipped)
	}
}

// Implement step 3: a slice whose spec check holds a finding is skipped with the
// reason `finding`, not the finding text, which could fill the status line.
func TestAutoRefillSkipsASliceWithAFindingByName(t *testing.T) {
	rig := newRefillRig(t, 3, refillPlan("S1", "S2"), []string{"S1", "S2"})
	raw := `{"id":"S1","slice":{"id":"S1","sections":[{"heading":"Check","body":"- ` + "`q quit`" + `"}]}}`
	if err := os.WriteFile(filepath.Join(rig.root, "S1.json"), []byte(raw), 0o644); err != nil {
		t.Fatal(err)
	}

	started, skipped := rig.refill(t)

	rig.expect(t, "S2")
	if !reflect.DeepEqual(started, []string{"S2"}) || !reflect.DeepEqual(skipped, []AutoSkip{{Item: "S1", Reason: "finding"}}) {
		t.Errorf("started %v skipped %v, want [S2] and S1 with a finding", started, skipped)
	}
}

// Implement step 3: an adj ask that fails skips the slice with `adj ask failed:
// TEXT`.
func TestAutoRefillSkipsASliceWhoseQuestionCannotBeFiled(t *testing.T) {
	failing := clitest.Route{Tool: "adj", Args: []string{"ask"}, Prefix: true, Stderr: "adj is down", Exit: 1}
	routes := append([]clitest.Route{failing}, refillAdjRoutes(refillNotFound)...)
	rig := newRefillRig(t, 3, refillPlan("S1", "S2"), []string{"S1", "S2"}, routes...)
	rig.withAdj(t)
	rig.readyReport = false
	rig.report = refillReport("cli.example-key")

	started, skipped := rig.refill(t)

	rig.expect(t, "S2")
	if !reflect.DeepEqual(started, []string{"S2"}) || len(skipped) != 1 || skipped[0].Item != "S1" ||
		!strings.HasPrefix(skipped[0].Reason, "adj ask failed: ") || !strings.Contains(skipped[0].Reason, "adj is down") {
		t.Errorf("started %v skipped %v, want [S2] and S1 with adj ask failed", started, skipped)
	}
}

// Implement step 3: owner text that no parsed question carries is the pass error
// text, on one line, and the ready slices still start.
func TestAutoPassKeepsTheSpecCheckOwnerText(t *testing.T) {
	rig := newRefillRig(t, 3, refillPlan("S1", "S2"), []string{"S1", "S2"})
	rig.readyReport = false
	rig.report = "## Slice S1\nReady\n\n## Slice S2\nReady\n\n## Owner needed\nConfirm the rollout\nwindow with ops.\n"

	rig.d.autoPass(context.Background())

	rig.expect(t, "S1", "S2")
	report := autoReport(t, rig.d)
	if len(report.Projects) != 1 || !strings.Contains(report.Projects[0].Error, "Confirm the rollout window with ops.") ||
		!reflect.DeepEqual(report.Projects[0].Started, []string{"S1", "S2"}) {
		t.Errorf("status = %+v, want the owner text as the error and S1, S2 started", report.Projects)
	}
}

// refillPlanFails makes slicer's relay-roles recommend fail for the item, so
// planRun refuses it.
func refillPlanFails(item string) clitest.Route {
	return clitest.Route{Tool: "slicer", Args: []string{"relay-roles", "recommend", item}, Prefix: true, Stderr: "no roles for " + item, Exit: 1}
}

// A slice whose plan fails is skipped with the plan error as the reason and is
// never spec checked; the others go on.
func TestAutoRefillSkipsAnItemWhosePlanFails(t *testing.T) {
	rig := newRefillRig(t, 3, refillPlan("S1", "S2"), []string{"S1", "S2"}, refillPlanFails("S1"))

	started, skipped := rig.refill(t)

	rig.expect(t, "S2")
	rig.expectNone(t)
	if !reflect.DeepEqual(started, []string{"S2"}) || len(skipped) != 1 || skipped[0].Item != "S1" ||
		!strings.Contains(skipped[0].Reason, "no roles for S1") {
		t.Errorf("started %v skipped %v, want [S2] and S1 with the plan error", started, skipped)
	}
	if got := rig.checkedItems(); !reflect.DeepEqual(got, []string{"S2"}) {
		t.Errorf("spec checked %v, want only S2", got)
	}
}

// A wave that startWave refuses as a whole starts nothing, and autoRefill
// returns the refusal with the skips it gathered before the wave.
func TestAutoRefillReturnsAWholeWaveRefusal(t *testing.T) {
	// The wave suggestion defers a second engine slice to its own wave when it
	// reads the Files, but a read that fails leaves the item plain. So the first
	// slicer show of each item fails and the later ones return the engine Files.
	var routes []clitest.Route
	for _, id := range []string{"S1", "S2"} {
		body := fmt.Sprintf(`{"id":%q,"title":"T","slice":{"id":%q,"title":"T","sections":[{"heading":"Files","body":"- `+"`internal/daemon/x.go`"+`"}]}}`, id, id)
		routes = append(routes, clitest.Route{Tool: "slicer", Args: []string{"show", id}, Prefix: true,
			Seq: []clitest.Reply{{Stderr: "slicer is busy", Exit: 1}, {Stdout: body}}})
	}
	rig := newRefillRig(t, 3, refillPlan("S1", "S2", "S3"), []string{"S1", "S2", "S3"}, append(routes, refillPlanFails("S3"))...)
	proj, err := rig.d.registered("p")
	if err != nil {
		t.Fatal(err)
	}

	started, skipped, err := rig.d.autoRefill(context.Background(), proj)

	if err == nil || !strings.Contains(err.Error(), EngineConflict("S1", "S2")) {
		t.Fatalf("autoRefill error = %v, want %q (started %v skipped %v checked %v)", err, EngineConflict("S1", "S2"), started, skipped, rig.checkedItems())
	}
	rig.expectNone(t)
	if len(started) != 0 {
		t.Errorf("started %v, want none", started)
	}
	if len(skipped) != 1 || skipped[0].Item != "S3" || !strings.Contains(skipped[0].Reason, "no roles for S3") {
		t.Errorf("skipped %v, want S3 with the plan error", skipped)
	}
}

// A wave member that startWave could not start is skipped with its error as the
// reason; the member that started is listed as started.
func TestAutoRefillSkipsAnItemTheWaveCouldNotStart(t *testing.T) {
	rig := newRefillRig(t, 3, refillPlan("S1", "S2"), []string{"S1", "S2"})
	rig.hold(t, "S1", false) // a run already owns S1's worktree

	started, skipped := rig.refill(t)

	rig.expect(t, "S2")
	rig.expectNone(t)
	if !reflect.DeepEqual(started, []string{"S2"}) || len(skipped) != 1 || skipped[0].Item != "S1" ||
		!strings.Contains(skipped[0].Reason, "already owns") {
		t.Errorf("started %v skipped %v, want [S2] and S1 with the start error", started, skipped)
	}
}

// noSpec rewrites the item's slicer show output so it has no slice spec.
func (r *refillRig) noSpec(t *testing.T, id string) {
	t.Helper()
	body := fmt.Sprintf(`{"id":%q,"title":"T","has_slice":false}`, id)
	if err := os.WriteFile(filepath.Join(r.root, id+".json"), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

// Implement step 4: the refill result is kept and shown by auto.status, and a
// refill error joins the project's error text.
func TestAutoStatusReportsTheRefillResult(t *testing.T) {
	d, _, _ := runDaemon(t, nil)
	autoEdit(t, d, func(f *registry.File) {
		f.Projects = append(f.Projects, registry.Project{Name: "q", Path: "/p/q", Auto: true})
	})
	at := time.Date(2026, 12, 8, 9, 5, 0, 0, time.UTC)
	d.auto.last = map[string]autoLast{
		"p": {at: at, started: []string{"S1", "S2"}, skipped: []AutoSkip{{Item: "S3", Reason: "adj 12"}}, err: "wake failed", refillErr: "plan boom"},
		"q": {at: at, res: &WakeResult{Push: WakeStep{State: "error", Error: "push failed"}}, refillErr: "plan boom"},
	}
	want := []AutoProject{
		{Name: "p", LastPass: "2026-12-08T09:05:00Z", Error: "wake failed; plan boom", Started: []string{"S1", "S2"}, Skipped: []AutoSkip{{Item: "S3", Reason: "adj 12"}}},
		{Name: "q", On: true, LastPass: "2026-12-08T09:05:00Z", Push: "error", Error: "push failed; plan boom"},
	}
	if got := autoReport(t, d); !reflect.DeepEqual(got.Projects, want) {
		t.Errorf("projects = %+v\nwant %+v", got.Projects, want)
	}
}

// Implement step 4: a refill that fails is recorded in the project's error
// text and the pass goes on.
func TestAutoPassRecordsARefillError(t *testing.T) {
	rig := newRefillRig(t, 3, refillPlan("S1"), []string{"S1"},
		clitest.Route{Tool: "slicer", Args: []string{"plan-parallel"}, Prefix: true, Stderr: "plan exploded", Exit: 1})

	rig.d.autoPass(context.Background())

	report := autoReport(t, rig.d)
	if len(report.Projects) != 1 || !strings.Contains(report.Projects[0].Error, "plan exploded") || len(report.Projects[0].Started) != 0 {
		t.Errorf("status = %+v, want the refill error and nothing started", report.Projects)
	}
	rig.expectNone(t)
}
