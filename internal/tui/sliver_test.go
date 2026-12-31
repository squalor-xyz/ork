// SPDX-License-Identifier: GPL-3.0-or-later

package tui

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/squalor-xyz/ork/internal/slicercli"
	"github.com/squalor-xyz/ork/internal/source"
)

// The three slivers of one chain: the first is committed, the second runs and
// the third waits.
const (
	sliverA = `{"id":"run-a","item":"S1a","state":"committed","branch":"S1","parent":"S1","chain":"chain-1","sliver_index":1,"sliver_count":3,"created_at":"2026-10-19T16:30:00Z","roles":[{"role":"implementer","round":1,"vendor":"claude","model":"haiku","started_at":"2026-10-19T16:30:00Z","ended_at":"2026-10-19T16:35:00Z","exit":"ok"}]}`
	sliverB = `{"id":"run-b","item":"S1b","state":"implement","branch":"S1","parent":"S1","chain":"chain-1","sliver_index":2,"sliver_count":3,"created_at":"2026-10-19T16:40:00Z","roles":[{"role":"implementer","round":1,"vendor":"claude","model":"haiku","started_at":"2026-10-19T16:40:00Z"}]}`
	sliverC = `{"id":"run-c","item":"S1c","state":"queued","branch":"S1","parent":"S1","chain":"chain-1","sliver_index":3,"sliver_count":3,"created_at":"2026-10-19T16:40:00Z"}`
)

// sliverHarness shows the engine runs and opens the pane of the run named.
func sliverHarness(t *testing.T, open string, runs ...string) *harness {
	t.Helper()
	h := newHarness(t, proj("ork", false))
	s := snap(proj("ork", false), nil, nil)
	for _, raw := range runs {
		var r source.EngineRun
		if err := json.Unmarshal([]byte(raw), &r); err != nil {
			t.Fatal(err)
		}
		s.EngineRuns = append(s.EngineRuns, r)
	}
	h.src.set(s)
	h.start()
	h.m.Update(tea.WindowSizeMsg{Width: 120, Height: 40})
	if open != "" {
		h.m.pane = &runPane{run: open, project: "ork"}
	}
	return h
}

func sliverLine(text, want string) string {
	for _, line := range strings.Split(text, "\n") {
		if strings.Contains(line, want) {
			return line
		}
	}
	return ""
}

// The Running row itself names the parent and where this sliver sits in the
// chain, not only the detail strip under it.
func TestSliverRowShowsTheParentAndPosition(t *testing.T) {
	h := sliverHarness(t, "", sliverB)
	h.m.active = runningEntry
	h.m.Update(tea.WindowSizeMsg{Width: 120, Height: 30})
	row := sliverLine(plainView(h.m), "S1b")
	if !strings.Contains(row, "parent S1") || !strings.Contains(row, "2 of 3") {
		t.Fatalf("the S1b row lacks the parent and the position: %q", row)
	}
}

// A mid sliver of a chain is committed, but the parent's branch lands once,
// after the last sliver: only the last one is ready to land.
func TestReadyToLandSkipsAMidSliver(t *testing.T) {
	h := landingHarness(t, `[`+sliverA+`]`)
	if rows := h.m.readyRows(); len(rows) != 0 {
		t.Fatalf("a mid sliver is ready to land: %+v", rows)
	}
	last := strings.Replace(strings.Replace(sliverA, `"sliver_index":1`, `"sliver_index":3`, 1), `"item":"S1a"`, `"item":"S1c"`, 1)
	h = landingHarness(t, `[`+last+`]`)
	rows := h.m.readyRows()
	if len(rows) != 1 {
		t.Fatalf("the last sliver is not ready to land: %+v", rows)
	}
	// The last sliver lands the parent, as the engine does, not the sliver.
	if len(rows[0].commands) == 0 || rows[0].commands[0] != `slicer land 'S1' --branch 'S1' --note 'Landed S1'` {
		t.Fatalf("the last sliver's land command: %q", rows[0].commands)
	}
}

// The run tree puts a sliver's roles under the sliver, under the parent, and
// says what is true of each node.
func TestRunTreeNestsSliversUnderTheParent(t *testing.T) {
	h := sliverHarness(t, "run-b", sliverA, sliverB, sliverC)
	steps := h.m.paneSteps()
	tree := sgr.ReplaceAllString(strings.Join(h.m.runTreeLines(h.m.paneTreeSteps(steps), 100, 0), "\n"), "")
	indent := func(line string) int { return len(line) - len(strings.TrimLeft(line, " ")) }
	parent, current, role := sliverLine(tree, "chain"), sliverLine(tree, "S1b 2 of 3"), sliverLine(tree, "implementer")
	if parent == "" || current == "" || role == "" {
		t.Fatalf("the tree lacks the parent, the sliver or its role:\n%s", tree)
	}
	if !(indent(parent) < indent(current) && indent(current) < indent(role)) {
		t.Fatalf("sliver roles are not nested under the sliver under the parent:\n%s", tree)
	}
	// The parent is not done while the chain runs.
	if strings.Contains(parent, "+") || strings.Contains(parent, "done") {
		t.Fatalf("the parent reads as done while its chain runs: %q", parent)
	}
	// The committed sliver is done; the queued one is queued, not waiting on the owner.
	if done := sliverLine(tree, "S1a 1 of 3"); !strings.Contains(done, "+") {
		t.Fatalf("the committed sliver is not done: %q", done)
	}
	if queued := sliverLine(tree, "S1c 3 of 3"); strings.Contains(queued, "?") || !strings.Contains(queued, "queued") {
		t.Fatalf("a queued sliver does not read as queued: %q", queued)
	}
}

// The pane of a queued sliver shows it queued, not started, with its roles
// that have not begun nested under it.
func TestQueuedSliverPaneReadsQueued(t *testing.T) {
	h := sliverHarness(t, "run-c", sliverA, sliverB, sliverC)
	view := treePaneView(h.m, 100, 40)
	if node := sliverLine(view, "S1c 3 of 3"); !strings.Contains(node, "queued") || strings.Contains(node, "start") {
		t.Fatalf("the open sliver node does not read as queued: %q\n%s", node, view)
	}
	node, tail := sliverLine(view, "S1c 3 of 3"), sliverLine(view, ". implementer")
	indent := func(line string) int { return len(line) - len(strings.TrimLeft(line, " ")) }
	if tail == "" || indent(tail) <= indent(node) {
		t.Fatalf("the queued roles are not nested under the sliver: %q\n%s", tail, view)
	}
}

// A batched mid sliver runs implement and the code checks only: its pane has a
// two-cell bar, a pipeline of implementer then gate in code, and no queued
// reviewer row (S1601).
func TestBatchedMidSliverPaneShowsNoReviewer(t *testing.T) {
	h := sliverHarness(t, "run-b", batchedSliverB)
	view := treePaneView(h.m, 100, 40)
	if !hasBarCells(view, 2) || !strings.Contains(view, "[implementer] > gate in code") {
		t.Fatalf("the pane shows no two-cell bar with gate in code:\n%s", view)
	}
	for _, line := range strings.Split(view, "\n") {
		if strings.Contains(line, ". reviewer") {
			t.Fatalf("the pane has a queued reviewer row: %q\n%s", line, view)
		}
	}
	gate := sliverLine(view, ". gate")
	if gate == "" || !strings.HasSuffix(strings.TrimSpace(gate), "in code") || strings.Contains(gate, "codex sol") {
		t.Fatalf("the queued gate row does not end with in code without the reviewer's model: %q\n%s", gate, view)
	}
}

// A batched mid sliver's gate keeps the "in code" name while running or
// waiting, not only when done or failed (S1601).
func TestBatchedMidSliverGateInCodeWhileRunningOrWaiting(t *testing.T) {
	h := sliverHarness(t, "", batchedSliverB)
	for _, tc := range []struct{ phase, want string }{
		{"start", "[gate in code]"},
		{"wait", "gate in code waiting"},
	} {
		steps := []runTreeStep{
			{Step: slicercli.Step{Role: "implementer", Phase: "done"}},
			{Step: slicercli.Step{Role: "gate", Phase: tc.phase}},
		}
		if got := h.m.pipeline(steps, false, true, sliverShape{noReviewer: true, gateInCode: true}); !strings.Contains(got, tc.want) {
			t.Fatalf("phase %s: pipeline %q, want %q", tc.phase, got, tc.want)
		}
	}
}

// The Running row of a batched mid sliver has a two-cell bar and gate in code,
// with no reviewer (S1601).
func TestBatchedMidSliverRowShowsNoReviewer(t *testing.T) {
	h := sliverHarness(t, "", batchedSliverB)
	h.m.active = runningEntry
	h.m.Update(tea.WindowSizeMsg{Width: 120, Height: 30})
	row := sliverLine(plainView(h.m), "S1b")
	if !hasBarCells(row, 2) || !strings.Contains(row, "gate in code") || strings.Contains(row, "reviewer") {
		t.Fatalf("the Running row keeps the reviewer or a plain gate: %q", row)
	}
}

// runShape keeps the reviewer and a plain gate for a review-each chain, the
// last sliver, a recorded reviewer role, and a gate run by another vendor
// (S1601).
func TestSliverShapeKeepsRecordedRoles(t *testing.T) {
	mid := source.EngineRun{Chain: "chain-1", SliverIndex: 2, SliverCount: 3, Roles: []source.EngineRole{{Role: "implementer", Vendor: "claude"}}}
	cases := []struct {
		name     string
		run      source.EngineRun
		noReview bool
		gateCode bool
		cells    int
	}{
		{"batched mid", mid, true, true, 2},
		{"review-each mid", func() source.EngineRun { r := mid; r.ReviewEachSliver = true; return r }(), false, false, 3},
		{"last sliver", func() source.EngineRun { r := mid; r.SliverIndex = 3; return r }(), false, false, 3},
		{"recorded reviewer", func() source.EngineRun {
			r := mid
			r.Roles = append(r.Roles, source.EngineRole{Role: "reviewer", Vendor: "codex"})
			return r
		}(), false, false, 3},
		{"recorded ui", func() source.EngineRun {
			r := mid
			r.Roles = append(r.Roles, source.EngineRole{Role: "ui", Vendor: "claude"})
			return r
		}(), false, false, 3},
		{"gate by another vendor", func() source.EngineRun {
			r := mid
			r.Roles = append(r.Roles, source.EngineRole{Role: "gate", Vendor: "codex"})
			return r
		}(), true, false, 2},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			shape := runShape(tc.run)
			if shape.noReviewer != tc.noReview || shape.gateInCode != tc.gateCode {
				t.Fatalf("runShape = %+v, want noReviewer %t gateInCode %t", shape, tc.noReview, tc.gateCode)
			}
			roles := pipelineRoles(nil, shape)
			if len(roles) != tc.cells {
				t.Fatalf("pipelineRoles = %v, want %d roles", roles, tc.cells)
			}
			if tc.noReview && slices.Contains(roles, "reviewer") {
				t.Fatalf("pipelineRoles keeps the reviewer: %v", roles)
			}
		})
	}
}

// The pane's stage bar is the run's own, as its row reads, not one made from
// the parent and sliver nodes. A batched mid sliver has two cells (S1601).
func TestSliverPaneStageBarMatchesTheRow(t *testing.T) {
	h := sliverHarness(t, "run-b", sliverA, sliverB, sliverC)
	view := treePaneView(h.m, 100, 40)
	if !hasBarCells(view, 2) {
		t.Fatalf("the pane's stage bar is not a two-cell bar with the implementer running:\n%s", view)
	}
	for _, want := range []string{"[~~..]", "[~=..]", "[==..]", "[=~..]"} {
		if strings.Contains(view, want) {
			return
		}
	}
	t.Fatalf("the pane's stage bar has no running implementer cell:\n%s", view)
}

// batchedSliverB is sliver B with a reviewer and an implementer in its lineup
// and only an implementer role recorded.
const batchedSliverB = `{"id":"run-b","item":"S1b","state":"implement","branch":"S1","parent":"S1","chain":"chain-1","sliver_index":2,"sliver_count":3,"created_at":"2026-10-19T16:40:00Z","lineup":{"implementer":[{"vendor":"claude","model":"haiku","effort":"high"}],"reviewer":[{"vendor":"codex","model":"sol","effort":"medium"}]},"roles":[{"role":"implementer","round":1,"vendor":"claude","model":"haiku","started_at":"2026-10-19T16:40:00Z"}]}`

// hasBarCells reports whether text holds a stage bar of exactly n cells.
func hasBarCells(text string, n int) bool {
	for _, line := range strings.Split(text, "\n") {
		if i := strings.Index(line, "["); i >= 0 && strings.HasPrefix(line[i:], "[") {
			if j := strings.Index(line[i:], "]"); j == n*2+1 {
				return true
			}
		}
	}
	return false
}
