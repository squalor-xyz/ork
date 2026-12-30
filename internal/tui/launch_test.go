// SPDX-License-Identifier: GPL-3.0-or-later

package tui

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/squalor-xyz/ork/internal/daemon"
	"github.com/squalor-xyz/ork/internal/engine"
	"github.com/squalor-xyz/ork/internal/ipc"
	"github.com/squalor-xyz/ork/internal/registry"
	"github.com/squalor-xyz/ork/internal/runrec"
	"github.com/squalor-xyz/ork/internal/slicercli"
	"github.com/squalor-xyz/ork/internal/source"
)

type launchLive struct {
	fakeLive
	plans, starts     []daemon.RunParams
	runID             string // the ID Start returns; new-run when empty
	plan              daemon.RunPlan
	planErr, startErr error
	checks            [][]string
	lineups           []map[string]map[string][]runrec.LineupEntry // the lineups of each spec check (S359)
	check             func([]string) (*daemon.SpecCheckResult, error)
	answers           []daemon.SpecAnswerParams
	answerErr         error
	answerCarved      []string // the slivers an answer reports it carved (S359)
}

func (l *launchLive) Plan(_ context.Context, p daemon.RunParams) (*daemon.RunPlan, error) {
	l.plans = append(l.plans, p)
	plan := l.plan
	return &plan, l.planErr
}
func (l *launchLive) Start(_ context.Context, p daemon.RunParams) (runrec.Record, error) {
	l.starts = append(l.starts, p)
	if l.runID != "" {
		return runrec.Record{ID: l.runID}, l.startErr
	}
	return runrec.Record{ID: "new-run"}, l.startErr
}
func (l *launchLive) SpecCheck(_ context.Context, project string, items []string, lineups map[string]map[string][]runrec.LineupEntry) (*daemon.SpecCheckResult, error) {
	l.checks = append(l.checks, append([]string{project}, items...))
	l.lineups = append(l.lineups, lineups)
	if l.check != nil {
		return l.check(items)
	}
	out := &daemon.SpecCheckResult{}
	for _, id := range items {
		out.Items = append(out.Items, daemon.SpecItemResult{Item: id, Ready: true})
	}
	return out, nil
}
func (l *launchLive) SpecAnswer(_ context.Context, p daemon.SpecAnswerParams) (*daemon.SpecAnswerResult, error) {
	l.answers = append(l.answers, p)
	return &daemon.SpecAnswerResult{Item: p.Item, Ready: true, Carved: l.answerCarved}, l.answerErr
}
func launchHarness(t *testing.T) (*harness, *launchLive) {
	t.Helper()
	h := roadmapHarness(t)
	l := &launchLive{plan: daemon.RunPlan{
		Project: registry.Project{Name: "ork"}, Item: "S90", Worktree: "/project/.worktrees/S90", Branch: "S90", CheckCommand: "go test ./...",
		Lineup: map[string][]runrec.LineupEntry{
			"implementer": {{Vendor: "Codex", Model: "gpt", Effort: "high"}},
			"reviewer":    {{Vendor: "Claude", Model: "opus", Effort: "medium"}},
			"gate":        {{Vendor: "Codex", Model: "gpt", Effort: "low"}},
		}, Permissions: map[string]engine.Permission{"reviewer": {ReadOnly: true}},
	}}
	h.m.cfg.Live = l
	h.m.Update(tea.WindowSizeMsg{Width: 100, Height: 30})
	return h, l
}

// launchPlanning opens the launch list and picks the first slice. The pick
// asks nothing and returns the run.plan command (adj 189).
func launchPlanning(t *testing.T, h *harness) tea.Cmd {
	t.Helper()
	h.m.Update(press("l"))
	_, cmd := h.m.Update(press("enter"))
	if cmd == nil {
		t.Fatalf("missing plan command:\n%s", h.view())
	}
	return cmd
}
func launchConfirmed(t *testing.T, h *harness) {
	t.Helper()
	h.deliver(launchPlanning(t, h)())
	// A plan with no check command asks nothing: the bar says it is refused.
	if v := h.view(); !strings.Contains(v, "ork run ork S90? [y/N] (Enter is No)") && !strings.Contains(v, "ork run ork S90: refused (n or esc closes)") {
		t.Fatalf("missing confirmation:\n%s", v)
	}
}

func TestLaunchConfirmScrollsToClippedWarnings(t *testing.T) {
	for _, mono := range []bool{true, false} {
		t.Run(fmt.Sprint(mono), func(t *testing.T) {
			h, l := launchHarness(t)
			h.m.cfg.Theme = NewTheme(mono)
			for i := 1; i <= 8; i++ {
				l.plan.Warnings = append(l.plan.Warnings, fmt.Sprintf("warning number %d", i))
			}
			launchConfirmed(t, h)
			h.m.Update(tea.WindowSizeMsg{Width: 80, Height: 24})
			before := plainView(h.m)
			if strings.Contains(before, "warning number 8") {
				t.Fatal("last warning was not clipped in the fixture")
			}
			// One press moves the view: the owner has no cursor to count (S449).
			h.deliver(press("down"))
			one := plainView(h.m)
			if one == before {
				t.Error("one down press left the view as it was")
			}
			for range 30 {
				h.deliver(press("down"))
			}
			bottom := plainView(h.m)
			if !strings.Contains(bottom, "warning number 8") {
				t.Error("down did not reveal the clipped last warning")
			}
			checkGolden(t, fmt.Sprintf("launch-scrolled-80x24-mono-%t.txt", mono), h.m.View().Content)
			h.deliver(press("up"))
			if plainView(h.m) == bottom {
				t.Error("one up press from the bottom left the view as it was")
			}
			h.deliver(press("down"))
			if plainView(h.m) != bottom {
				t.Error("down after up did not return to the bottom")
			}
			for range 30 {
				h.deliver(press("up"))
			}
			if plainView(h.m) != before {
				t.Error("up did not restore the top of the plan")
			}
			h.deliver(press("y"))
			if !strings.Contains(plainView(h.m), "launched S90 as new-run") {
				t.Error("y did not start after scrolling")
			}
		})
	}
}
func TestLaunchListsOnlyReadySlices(t *testing.T) {
	h, l := launchHarness(t)
	h.m.Update(press("l"))
	v := h.view()
	if rowsWith(v, "S90", "Ninety", "M", "effort 2") != 1 {
		t.Fatalf("claimed ready slice absent:\n%s", v)
	}
	for _, id := range []string{"S02", "S03", "S04", "SECRET-CLAIM"} {
		if strings.Contains(v, id) {
			t.Errorf("unexpected %s:\n%s", id, v)
		}
	}
	if len(l.plans)+len(l.starts) != 0 {
		t.Fatal("list wrote")
	}
	h.m.Update(press("esc"))
	h.m.projects[0].snap.Deps.Err = errors.New("deps failed")
	h.m.Update(press("l"))
	if v = h.view(); !strings.Contains(v, "No ready slices") || strings.Contains(v, "S90") {
		t.Fatalf("deps error permits launch:\n%s", v)
	}
	if _, c := h.m.Update(press("enter")); c != nil || strings.Contains(h.view(), "pending: run.plan") {
		t.Fatal("empty list picked a slice")
	}
}
func TestLaunchPlanBeforeConfirm(t *testing.T) {
	h, l := launchHarness(t)
	c := launchPlanning(t, h)
	if len(l.plans) != 0 || len(l.starts) != 0 || !strings.Contains(h.view(), "pending: run.plan") {
		t.Fatal("Plan must run in command")
	}
	h.deliver(c())
	want := daemon.RunParams{Project: "ork", Item: "S90", WellSpecified: true, Split: false}
	if len(l.plans) != 1 || !reflect.DeepEqual(l.plans[0], want) || len(l.starts) != 0 {
		t.Fatalf("calls: %+v %+v", l.plans, l.starts)
	}
	for _, s := range []string{"ork S90", "worktree: /project/.worktrees/S90", "branch: S90", "check: go test ./...", "implementer: Codex gpt high", "reviewer: Claude opus medium", "gate: Codex gpt low", "permissions: read-only", "ork run ork S90? [y/N] (Enter is No)"} {
		if !strings.Contains(h.view(), s) {
			t.Errorf("missing %q:\n%s", s, h.view())
		}
	}
}

// S61 (*proposed*): the launch confirm of a split plan shows the lead (the
// implementer's slot) and the part rows, and a plan with no split shows neither.
func TestLaunchPlanShowsTheLeadAndPartRowsOfASplit(t *testing.T) {
	for _, split := range []bool{true, false} {
		h, l := launchHarness(t)
		l.plan.Split = split
		if split {
			l.plan.Lineup["part"] = []runrec.LineupEntry{{Vendor: "Claude", Model: "haiku", Effort: "medium"}}
			l.plan.Permissions["part"] = engine.Permission{Allow: []string{"Read", "Bash(slicer show*)"}}
		}
		c := launchPlanning(t, h)
		h.deliver(c())
		v := h.view()
		if got := strings.Contains(v, "lead: Codex gpt high") && strings.Contains(v, "part: Claude haiku medium"); got != split {
			t.Errorf("split %v: lead and part rows shown = %v:\n%s", split, got, v)
		}
		if !split && (strings.Contains(v, "lead:") || strings.Contains(v, "part:")) {
			t.Errorf("a plan with no split shows split rows:\n%s", v)
		}
	}
}

// S61 (*proposed*; owner decision 2026-10-28: a toggle in the launch confirm):
// s on the launch confirm flips split and plans again; the start carries the
// split and the new plan.
func TestLaunchConfirmToggleSplitPlansAgainAndStartsASplit(t *testing.T) {
	h, l := launchHarness(t)
	launchConfirmed(t, h)
	if v := h.view(); !strings.Contains(v, "s split") || strings.Contains(v, "split: yes") {
		t.Fatalf("the confirm of a run with no split offers s split and shows no split:\n%s", v)
	}
	l.plan.Split = true
	l.plan.Lineup["part"] = []runrec.LineupEntry{{Vendor: "Claude", Model: "haiku", Effort: "medium"}}
	l.plan.Permissions["part"] = engine.Permission{Allow: []string{"Read"}}
	_, cmd := h.m.Update(press("s"))
	if cmd == nil || !strings.Contains(h.view(), "pending: run.plan") {
		t.Fatalf("s did not ask for a new plan:\n%s", h.view())
	}
	h.deliver(cmd())
	if len(l.plans) != 2 || l.plans[0].Split || !l.plans[1].Split || l.plans[1].Item != "S90" {
		t.Fatalf("plans %+v, want the first with no split and the second with split", l.plans)
	}
	v := h.view()
	for _, want := range []string{"split: yes", "lead: Codex gpt high", "part: Claude haiku medium", "ork run ork S90? [y/N]"} {
		if !strings.Contains(v, want) {
			t.Errorf("the split confirm lacks %q:\n%s", want, v)
		}
	}
	_, start := h.m.Update(press("y"))
	if start == nil {
		t.Fatal("no start")
	}
	start()
	if len(l.starts) != 1 || !l.starts[0].Split || l.starts[0].Expected == nil || !l.starts[0].Expected.Split {
		t.Fatalf("starts %+v, want a split start that carries the split plan", l.starts)
	}
}

// s again turns the split off; the part override of a split plan goes with it,
// because the daemon refuses a part override on a run with no split.
func TestLaunchConfirmToggleSplitBackDropsThePartOverride(t *testing.T) {
	h, l := launchHarness(t)
	launchConfirmed(t, h)
	l.plan.Split = true
	l.plan.Lineup["part"] = []runrec.LineupEntry{{Vendor: "Claude", Model: "haiku", Effort: "medium"}}
	_, cmd := h.m.Update(press("s"))
	if cmd == nil {
		t.Fatal("s did not ask for a new plan")
	}
	h.deliver(cmd())
	h.m.launch.params.Lineup = map[string][]runrec.LineupEntry{"part": {{Vendor: "Claude", Model: "custom", Effort: "low"}}, "implementer": {{Vendor: "Codex", Model: "x", Effort: "high"}}}
	l.plan.Split = false
	delete(l.plan.Lineup, "part")
	_, cmd = h.m.Update(press("s"))
	if cmd == nil {
		t.Fatal("no replan")
	}
	h.deliver(cmd())
	if len(l.plans) != 3 || l.plans[2].Split {
		t.Fatalf("plans %+v", l.plans)
	}
	if _, has := l.plans[2].Lineup["part"]; has || l.plans[2].Lineup["implementer"][0].Model != "x" {
		t.Fatalf("the third plan params %+v: the part override must go and the implementer override stay", l.plans[2].Lineup)
	}
	if strings.Contains(h.view(), "split: yes") {
		t.Errorf("the confirm still shows a split:\n%s", h.view())
	}
}

// esc during the new plan keeps the plan the owner was looking at.
func TestLaunchConfirmToggleSplitEscKeepsThePlan(t *testing.T) {
	h, l := launchHarness(t)
	launchConfirmed(t, h)
	old := *h.m.confirm
	_, cmd := h.m.Update(press("s"))
	if cmd == nil {
		t.Fatal("no replan")
	}
	h.m.Update(press("esc"))
	if h.m.confirm == nil || !reflect.DeepEqual(*h.m.confirm, old) || h.m.launch.params.Split {
		t.Fatalf("esc did not restore the plan: %+v", h.m.confirm)
	}
	_ = l
}

// The lineup editor of a split plan has the lead and the part row, and the part
// chain is an override like the others.
func TestLineupEditorOfASplitPlanHasAPartRow(t *testing.T) {
	plan := &daemon.RunPlan{Split: true, Lineup: map[string][]runrec.LineupEntry{
		"implementer": {{Vendor: "claude", Model: "sonnet", Effort: "high"}},
		"reviewer":    {{Vendor: "claude", Model: "opus", Effort: "medium"}},
		"part":        {{Vendor: "claude", Model: "haiku", Effort: "medium"}},
	}}
	e := newLineupEditor("S1", plan)
	if fmt.Sprint(e.roles) != "[implementer reviewer architect part]" {
		t.Fatalf("roles %v", e.roles)
	}
	if got := newLineupEditor("S1", &daemon.RunPlan{}).roles; len(got) != len(lineupRoles) {
		t.Fatalf("a plan with no split has roles %v", got)
	}
	e.chains[3] = []runrec.LineupEntry{{Vendor: "claude", Model: "custom", Effort: "low"}}
	p, changed, ok := lineupOverrides(e, daemon.RunParams{Project: "ork", Item: "S1", Split: true})
	if !ok || !changed || p.Lineup["part"][0].Model != "custom" || len(p.Lineup) != 1 {
		t.Fatalf("overrides %+v changed %v ok %v", p.Lineup, changed, ok)
	}
}

// The launch confirm marks a fallback entry, so two rows of one role are not read
// as two parts.
func TestLaunchPlanMarksAFallbackRow(t *testing.T) {
	h, l := launchHarness(t)
	l.plan.Split = true
	l.plan.Lineup["part"] = []runrec.LineupEntry{{Vendor: "Claude", Model: "haiku", Effort: "medium"}, {Vendor: "Codex", Model: "gpt", Effort: "low"}}
	h.deliver(launchPlanning(t, h)())
	v := h.view()
	if !strings.Contains(v, "part: Claude haiku medium\n") && !strings.Contains(v, "part: Claude haiku medium ") {
		t.Fatalf("no first part row:\n%s", v)
	}
	if !strings.Contains(v, "part: Codex gpt low (fallback)") || strings.Contains(v, "part: Claude haiku medium (fallback)") {
		t.Fatalf("the second part entry is not marked as a fallback:\n%s", v)
	}
}

// The launch confirm names the round check command under the check command
// when the plan has one (S285), and shows no such line when it has none.
func TestLaunchPlanShowsTheRoundCheckCommand(t *testing.T) {
	for _, round := range []string{"go test -short ./...", ""} {
		h, l := launchHarness(t)
		l.plan.RoundCheckCommand = round
		c := launchPlanning(t, h)
		h.deliver(c())
		if got := strings.Contains(h.view(), "round check: go test -short ./..."); got != (round != "") {
			t.Errorf("round %q: round check line shown = %v:\n%s", round, got, h.view())
		}
	}
}

// A plan made without the UI or spec-check rules shows its note under the
// plan lines in the confirm, before the question (S159). The note is a
// warning: drawn in the Warn style (owner decision 2026-10-27).
func TestLaunchConfirmShowsThePlanNote(t *testing.T) {
	const note = "planning without UI or spec-check rules: exit 2"
	for _, present := range []bool{false, true} {
		h, l := launchHarness(t)
		h.m.cfg.Theme = NewTheme(false)
		if present {
			l.plan.Note = note
		}
		launchConfirmed(t, h)
		view := h.view()
		if present && !strings.Contains(h.m.View().Content, h.m.cfg.Theme.Warn.Render("note: "+note)) {
			t.Errorf("the note is not drawn in the Warn style:\n%q", h.m.View().Content)
		}
		if got := strings.Contains(view, "note: "+note); got != present {
			t.Fatalf("present=%v:\n%s", present, view)
		}
		if present && !(strings.Index(view, "gate: Codex gpt low") < strings.Index(view, "note: ") && strings.Index(view, "note: ") < strings.Index(view, "ork run ork S90?")) {
			t.Errorf("the note is not between the plan and the question:\n%s", view)
		}
	}
}
func TestLaunchYesStartsWithExpectedPlan(t *testing.T) {
	for _, k := range []string{"y", "Y", "enter", "n", "N", "esc"} {
		t.Run(k, func(t *testing.T) {
			h, l := launchHarness(t)
			launchConfirmed(t, h)
			_, c := h.m.Update(press(k))
			if len(l.starts) != 0 {
				t.Fatal("Start called in Update")
			}
			if k != "y" && k != "Y" {
				if c != nil || !strings.Contains(h.view(), "Cancelled") {
					t.Fatal("must cancel")
				}
				return
			}
			if c == nil {
				t.Fatal("missing Start")
			}
			for _, key := range []string{"y", "l", "enter"} {
				if _, extra := h.m.Update(press(key)); extra != nil {
					t.Fatalf("second command from %s while Start pending", key)
				}
			}
			_, refresh := h.m.Update(c())
			if len(l.starts) != 1 || !reflect.DeepEqual(l.starts[0].Expected, &l.plan) || !l.starts[0].WellSpecified || l.starts[0].Split || l.starts[0].Project != "ork" || l.starts[0].Item != "S90" || l.starts[0].Lineup != nil || l.starts[0].Budgets != nil {
				t.Fatalf("start: %+v", l.starts)
			}
			if refresh == nil || !strings.Contains(h.view(), "launched S90 as new-run; enter opens it") {
				t.Fatal("success must show the launch and refresh")
			}
		})
	}
}

// A single-item launch from the Roadmap moves to the Running entry with the new
// run selected once a snapshot shows it (S262, owner 2026-11-07).
func TestRoadmapLaunchJumpsToRunning(t *testing.T) {
	h, l := launchHarness(t)
	l.runID = "ork-one"
	launchConfirmed(t, h)
	h.deliver(press("y"))
	if h.m.active != runningEntry || h.m.view != 0 || h.m.launch != nil {
		t.Fatalf("active %d view %d launch %v, want the Running Overview", h.m.active, h.m.view, h.m.launch)
	}
	if want := "launched S90 as ork-one; enter opens it"; h.m.actionStatus != want {
		t.Errorf("status %q, want %q", h.m.actionStatus, want)
	}
	s := h.m.projects[0].snap
	s.EngineRuns = []source.EngineRun{{ID: "other", Item: "S01", State: "queued"}, {ID: "ork-one", Item: "S90", State: "queued"}}
	h.deliver(snapshotMsg{name: "ork", snap: s})
	if r, ok := h.m.selectedRow(); !ok || r.engineID != "ork-one" {
		t.Fatalf("the jump selected %q, want ork-one", r.engineID)
	}
}

// Retry and answer act on a run that is already on the screen, so they never
// move the owner (S262).
func TestRetryAndAnswerDoNotJump(t *testing.T) {
	t.Run("retry", func(t *testing.T) {
		h := actionHarness(t, "paused", "shape")
		h.deliver(tea.WindowSizeMsg{Width: 100, Height: 30})
		h.m.switchTo(needsEntry)
		h.deliver(press("t"))
		h.deliver(press("y"))
		if !strings.Contains(h.view(), "S22  implement") {
			t.Fatalf("the retry did not run:\n%s", h.view())
		}
		if h.m.active != needsEntry {
			t.Errorf("retry moved the owner to entry %d", h.m.active)
		}
	})
	t.Run("answer", func(t *testing.T) {
		h := actionHarness(t, "paused", "question")
		h.m.switchTo(needsEntry)
		h.deliver(press("enter"))
		if h.m.pane == nil {
			t.Fatal("enter did not open the answer pane")
		}
		typeAnswer(h, "use local storage")
		h.deliver(press("enter"))
		if !strings.Contains(h.view(), "answered") {
			t.Fatalf("the answer did not go:\n%s", h.view())
		}
		if h.m.active != needsEntry {
			t.Errorf("answer moved the owner to entry %d", h.m.active)
		}
	})
}

// A failed Start stays on the Roadmap with its error.
func TestRoadmapLaunchErrorDoesNotJump(t *testing.T) {
	h, l := launchHarness(t)
	l.startErr = &ipc.Error{Code: "start_failed", Message: "Exact ERROR."}
	launchConfirmed(t, h)
	h.deliver(press("y"))
	if h.m.active != 0 || h.m.view != roadmapView {
		t.Errorf("active %d view %d: a failed Start must stay on the Roadmap", h.m.active, h.m.view)
	}
}
func TestLaunchErrorVerbatim(t *testing.T) {
	for _, stage := range []string{"plan", "start"} {
		t.Run(stage, func(t *testing.T) {
			h, l := launchHarness(t)
			e := &ipc.Error{Code: "launch_failed", Message: "Exact ERROR: keep punctuation."}
			if stage == "plan" {
				l.planErr = e
			} else {
				l.startErr = e
			}
			c := launchPlanning(t, h)
			h.deliver(c())
			if stage == "start" {
				_, c = h.m.Update(press("y"))
				if c == nil {
					t.Fatal("missing Start")
				}
				h.deliver(c())
			}
			if !strings.Contains(h.view(), "launch_failed: Exact ERROR: keep punctuation.") {
				t.Fatalf("error changed:\n%s", h.view())
			}
			if _, c = h.m.Update(press("y")); c != nil {
				t.Fatal("error retried")
			}
		})
	}
}
func TestLaunchEscapeAndLateResults(t *testing.T) {
	for _, stage := range []string{"list", "pending", "confirm"} {
		t.Run(stage, func(t *testing.T) {
			h, l := launchHarness(t)
			var late tea.Msg
			if stage == "list" {
				h.m.Update(press("l"))
			} else {
				c := launchPlanning(t, h)
				late = c()
				if stage == "confirm" {
					h.m.Update(late)
					late = nil
				}
			}
			h.m.Update(press("esc"))
			if late != nil {
				h.m.Update(late)
			}
			if len(l.starts) != 0 || (stage != "pending" && stage != "confirm" && len(l.plans) != 0) || strings.Contains(h.view(), "[y/N]") || !strings.Contains(h.view(), "Cancelled") {
				t.Fatalf("cancel: plans %d starts %d\n%s", len(l.plans), len(l.starts), h.view())
			}
		})
	}
	for _, drop := range []string{"project", "view", "reopen"} {
		t.Run(drop, func(t *testing.T) {
			h, l := launchHarness(t)
			c := launchPlanning(t, h)
			late := c()
			if drop == "project" {
				h.m.switchTo(1)
			} else if drop == "view" {
				h.m.moveView(1)
			} else {
				h.m.Update(press("esc"))
				launchPlanning(t, h)
			}
			h.m.Update(late)
			if h.m.confirm != nil || len(l.starts) != 0 {
				t.Fatal("stale plan accepted")
			}
		})
	}
	for _, drop := range []string{"esc", "project", "view"} {
		t.Run("queued-"+drop, func(t *testing.T) {
			h, l := launchHarness(t)
			c := launchPlanning(t, h)
			if drop == "esc" {
				h.m.Update(press("esc"))
			} else if drop == "project" {
				h.m.switchTo(1)
			} else {
				h.m.moveView(1)
			}
			if msg := c(); msg != nil {
				h.m.Update(msg)
			}
			if len(l.plans)+len(l.starts) != 0 || h.m.confirm != nil {
				t.Fatal("dropped command called old project")
			}
		})
	}
}
func TestLaunchScopeAndHelp(t *testing.T) {
	for _, where := range []string{"overview", "needs-you", "detail", "offline"} {
		t.Run(where, func(t *testing.T) {
			h, l := launchHarness(t)
			switch where {
			case "overview":
				h.m.view = 0
			case "needs-you":
				h.m.switchTo(-1)
			case "detail":
				h.m.Update(press("enter"))
			case "offline":
				h.m.cfg.Live = nil
			}
			h.m.Update(press("l"))
			if strings.Contains(h.view(), "Ready slices") || len(l.plans)+len(l.starts) != 0 {
				t.Fatal("launch outside scope")
			}
			if where == "offline" && !strings.Contains(h.view(), "No daemon connection; action unavailable") {
				t.Fatal("missing offline error")
			}
		})
	}
	h, _ := launchHarness(t)
	h.m.Update(press("?"))
	if !strings.Contains(h.view(), "launch a ready slice (Roadmap)") {
		t.Fatal("launch missing from help")
	}
}
func TestLaunchReadyListNavigation(t *testing.T) {
	h, _ := launchHarness(t)
	s := h.m.projects[0].snap
	second := s.Items.Value[0]
	second.ID = "S91"
	second.ShortTitle = "Next ready"
	s.Items.Value = append(s.Items.Value, second)
	s.Deps.Value = append(s.Deps.Value, second)
	h.m.projects[0].snap = s
	h.m.Update(press("l"))
	if strings.Index(h.view(), "S90") >= strings.Index(h.view(), "S91") {
		t.Fatal("list order changed")
	}
	for _, keys := range [][]string{{"down"}, {"j"}, {"down", "up", "down"}, {"down", "k", "j"}} {
		h.m.Update(press("esc"))
		h.m.Update(press("l"))
		for _, k := range keys {
			h.m.Update(press(k))
		}
		_, c := h.m.Update(press("enter"))
		if c == nil {
			t.Fatal("missing Plan")
		}
		h.deliver(c())
		if !strings.Contains(h.view(), "ork run ork S91?") {
			t.Fatalf("wrong selection for %v", keys)
		}
	}
}

func TestLaunchPendingStartCannotRepeatAfterClose(t *testing.T) {
	h, l := launchHarness(t)
	launchConfirmed(t, h)
	_, c := h.m.Update(press("y"))
	if c == nil {
		t.Fatal("no Start command")
	}
	result := c()
	h.m.Update(press("esc"))
	h.m.Update(press("l"))
	if !strings.Contains(h.view(), "ork run ork S90 is pending") {
		t.Fatal("pending Start can be repeated")
	}
	h.m.Update(result)
	if len(l.starts) != 1 || h.m.confirm != nil {
		t.Fatal("late Start reopened launch")
	}
	h.m.Update(press("l"))
	if !strings.Contains(h.view(), "Ready slices") {
		t.Fatal("completed Start still blocks launch")
	}
}

type blockingStartLive struct {
	*launchLive
	started   chan context.Context
	release   chan struct{}
	cancelled bool
}

func (l *blockingStartLive) Start(ctx context.Context, p daemon.RunParams) (runrec.Record, error) {
	l.starts = append(l.starts, p)
	l.started <- ctx
	select {
	case <-ctx.Done():
	case <-l.release:
	}
	l.cancelled = ctx.Err() != nil
	if l.cancelled {
		return runrec.Record{}, ctx.Err()
	}
	return runrec.Record{ID: "new-run"}, l.startErr
}

// The cleanup joins the command even when an assertion stops the test early.
func launchBlockedStart(t *testing.T, h *harness, l *launchLive) (*blockingStartLive, context.Context, func() tea.Msg) {
	t.Helper()
	b := &blockingStartLive{launchLive: l, started: make(chan context.Context, 1), release: make(chan struct{})}
	h.m.cfg.Live = b
	launchConfirmed(t, h)
	_, cmd := h.m.Update(press("y"))
	if cmd == nil {
		t.Fatal("no Start command")
	}
	result, finished := make(chan tea.Msg, 1), make(chan struct{})
	go func() {
		defer close(finished)
		result <- cmd()
	}()
	var once sync.Once
	release := func() { once.Do(func() { close(b.release) }) }
	t.Cleanup(func() { release(); <-finished })
	ctx := <-b.started
	return b, ctx, func() tea.Msg { release(); return <-result }
}

func TestLaunchSentStartSurvivesNavigation(t *testing.T) {
	for _, key := range []string{"esc", "]", "[", "2", "tab", "shift+tab"} {
		t.Run(key, func(t *testing.T) {
			h, l := launchHarness(t)
			b, ctx, reply := launchBlockedStart(t, h, l)
			h.m.Update(press(key))
			if ctx.Err() != nil {
				t.Errorf("sent Start context cancelled by %s: %v", key, ctx.Err())
			}
			if h.m.actionStatus != "ork run ork S90: pending" {
				t.Errorf("pending status lost after %s: %q", key, h.m.actionStatus)
			}
			// Return to the item while the daemon still has not replied.
			h.m.switchTo(0)
			h.m.view = roadmapView
			h.m.Update(press("l"))
			if h.m.launch != nil || !strings.Contains(h.view(), "ork run ork S90 is pending") {
				t.Errorf("sent Start can be repeated before its reply:\n%s", h.view())
			}
			h.m.Update(reply())
			if b.cancelled || len(b.starts) != 1 {
				t.Errorf("Start cancelled=%t calls=%d", b.cancelled, len(b.starts))
			}
		})
	}
}

func TestLaunchStartReplyAfterLeaving(t *testing.T) {
	for _, key := range []string{"esc", "]", "tab"} {
		for _, failed := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s/failed-%t", key, failed), func(t *testing.T) {
				h, l := launchHarness(t)
				if failed {
					l.startErr = &ipc.Error{Code: "start_failed", Message: "Exact ERROR: keep punctuation."}
				}
				_, _, reply := launchBlockedStart(t, h, l)
				h.m.Update(press(key))
				var log []string
				l.log = &log
				h.m.cfg.Source = loggingSource{inner: h.src, log: &log}
				_, refresh := h.m.Update(reply())
				want := "ork run ork S90: done"
				if failed {
					want = "ork run ork S90: start_failed: Exact ERROR: keep punctuation."
				}
				if h.m.actionStatus != want || !strings.Contains(h.view(), want) {
					t.Errorf("reply status = %q, want %q\n%s", h.m.actionStatus, want, h.view())
				}
				if len(h.m.launchFlights) != 0 || h.m.launch != nil {
					t.Error("reply left a flight or restored the launch")
				}
				if failed {
					if refresh != nil {
						t.Error("failed Start refreshed")
					}
					h.m.Update(press("y"))
					if len(l.starts) != 1 {
						t.Error("failed Start retried")
					}
					return
				}
				for _, msg := range exec(refresh) {
					h.m.Update(msg)
				}
				if want := []string{"refresh ork", "snapshot ork"}; !reflect.DeepEqual(log, want) {
					t.Errorf("refresh calls = %v, want %v", log, want)
				}
			})
		}
	}
}

func TestLaunchStartReplyMatchesFlightRequest(t *testing.T) {
	h, _ := launchHarness(t)
	launchConfirmed(t, h)
	_, first := h.m.Update(press("y"))
	oldReply := first()
	h.send(oldReply)
	// The reply moved to Running (S262); go back to the Roadmap to launch again.
	h.m.switchTo(0)
	h.m.view = roadmapView
	launchConfirmed(t, h)
	_, second := h.m.Update(press("y"))
	current := h.m.launch
	_, refresh := h.m.Update(oldReply)
	if refresh != nil || h.m.launch != current || len(h.m.launchFlights) != 1 || h.m.actionStatus != "ork run ork S90: pending" {
		t.Error("stale reply changed the current Start flight")
	}
	h.m.Update(second())
	if len(h.m.launchFlights) != 0 || h.m.actionStatus != "launched S90 as new-run; enter opens it" {
		t.Error("current Start reply was dropped")
	}
}

func TestLaunchStartReplyPreservesOtherLaunch(t *testing.T) {
	h, _ := launchHarness(t)
	launchConfirmed(t, h)
	_, start := h.m.Update(press("y"))
	reply := start()
	h.m.switchTo(1)
	h.m.Update(press("l"))
	other := h.m.launch
	_, refresh := h.m.Update(reply)
	if other == nil || h.m.launch != other || refresh == nil || h.m.actionStatus != "ork run ork S90: done" {
		t.Fatal("Start reply lost its result or dropped the other project's launch")
	}
}

func TestLaunchQueuedStartDropped(t *testing.T) {
	for _, key := range []string{"esc", "]", "tab"} {
		t.Run(key, func(t *testing.T) {
			h, l := launchHarness(t)
			launchConfirmed(t, h)
			_, c := h.m.Update(press("y"))
			h.m.Update(press(key))
			h.deliver(c())
			if len(l.starts) != 0 || len(h.m.launchFlights) != 0 {
				t.Fatal("dropped queued Start called the daemon or left a flight")
			}
		})
	}
}

func TestLaunchPendingNavigationDropsPlan(t *testing.T) {
	for _, k := range []string{"tab", "shift+tab", "]", "[", "2"} {
		t.Run(k, func(t *testing.T) {
			h, _ := launchHarness(t)
			c := launchPlanning(t, h)
			late := c()
			h.m.Update(press(k))
			h.m.Update(late)
			if h.m.confirm != nil || h.m.launch != nil {
				t.Fatal("navigation kept launch")
			}
		})
	}
}

func TestGoldenLaunch(t *testing.T) {
	for _, tc := range []struct {
		name string
		mono bool
	}{
		{"launch-100x30-color.txt", false}, {"launch-100x30-mono.txt", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h, l := launchHarness(t)
			l.plan.Lineup["architect"] = []runrec.LineupEntry{{Vendor: "codex", Model: "sol", Effort: "high"}}
			l.plan.Permissions["architect"] = engine.Permission{ReadOnly: true}
			l.plan.Note = "slicer relay-roles show failed; planning without UI or spec-check rules: exit 2"
			h.m.cfg.Theme = NewTheme(tc.mono)
			launchConfirmed(t, h)
			checkGolden(t, tc.name, h.m.View().Content)
		})
	}
}

func TestLaunchDaemonConnectFailure(t *testing.T) {
	failed := errors.New("exact connect failure")
	d := &Daemon{Connect: func(context.Context) (*daemon.Client, error) { return nil, failed }}
	if _, err := d.Plan(context.Background(), daemon.RunParams{}); err != failed {
		t.Fatalf("Plan: %v", err)
	}
	if _, err := d.Start(context.Background(), daemon.RunParams{}); err != failed {
		t.Fatalf("Start: %v", err)
	}
}

func TestDaemonTypedLaunch(t *testing.T) {
	for _, fail := range []bool{false, true} {
		t.Run(fmt.Sprint(fail), func(t *testing.T) {
			plan := daemon.RunPlan{Project: registry.Project{Name: "ork"}, Item: "S52", Worktree: "/ork/.worktrees/S52", Branch: "S52", CheckCommand: "go test ./..."}
			params := daemon.RunParams{Project: "ork", Item: "S52", WellSpecified: true, Split: false}
			d, _, _, _ := requestServer(t, func(_ context.Context, method string, raw json.RawMessage) (any, error) {
				var got daemon.RunParams
				if err := json.Unmarshal(raw, &got); err != nil {
					return nil, err
				}
				want := params
				if method == daemon.MethodRunStart {
					want.Expected = &plan
				}
				if (method != daemon.MethodRunPlan && method != daemon.MethodRunStart) || !reflect.DeepEqual(got, want) {
					return nil, fmt.Errorf("wrong request: %s %s", method, raw)
				}
				if fail {
					return nil, &ipc.Error{Code: "launch_failed", Message: "Exact wire error."}
				}
				if method == daemon.MethodRunPlan {
					return plan, nil
				}
				return runrec.Record{ID: "engine"}, nil
			})
			got, err := d.Plan(context.Background(), params)
			if !fail && (err != nil || !reflect.DeepEqual(got, &plan)) {
				t.Fatalf("Plan: %+v %v", got, err)
			}
			if fail {
				var e *ipc.Error
				if !errors.As(err, &e) || e.Code != "launch_failed" || e.Message != "Exact wire error." {
					t.Fatalf("Plan error: %v", err)
				}
			}
			params.Expected = &plan
			rec, err := d.Start(context.Background(), params)
			if !fail && (err != nil || rec.ID != "engine") {
				t.Fatalf("Start: %+v %v", rec, err)
			}
			if fail {
				var e *ipc.Error
				if !errors.As(err, &e) || e.Code != "launch_failed" || e.Message != "Exact wire error." {
					t.Fatalf("Start error: %v", err)
				}
			}
		})
	}
}

func TestLaunchListKeepsSizeAndEffort(t *testing.T) {
	h, _ := launchHarness(t)
	h.m.projects[0].snap.Items.Value[0].ShortTitle = strings.Repeat("Long title ", 20)
	h.m.Update(press("l"))
	if rowsWith(h.view(), "S90", "M", "effort 2") != 1 {
		t.Fatalf("long title hid fields:\n%s", h.view())
	}
}

func TestLaunchListUsesCurrentReadiness(t *testing.T) {
	h, l := launchHarness(t)
	h.m.Update(press("l"))
	h.m.projects[0].snap.Deps.Err = errors.New("deps failed after list opened")
	h.m.Update(press("enter"))
	if !strings.Contains(h.view(), "No ready slices") || strings.Contains(h.view(), "pending: run.plan") || len(l.plans) != 0 {
		t.Fatalf("stale readiness selected a slice:\n%s", h.view())
	}
}

func TestLaunchStartsWithTheDefaults(t *testing.T) {
	h, l := launchHarness(t)
	h.deliver(launchPlanning(t, h)())
	_, c := h.m.Update(press("y"))
	if c == nil {
		t.Fatal("no Start")
	}
	h.deliver(c())
	if len(l.plans) != 1 || len(l.starts) != 1 || !l.plans[0].WellSpecified || l.plans[0].Split || !l.starts[0].WellSpecified || l.starts[0].Split || !reflect.DeepEqual(l.starts[0].Expected, &l.plan) {
		t.Fatalf("Plan and Start: %+v %+v", l.plans, l.starts)
	}
}

func TestLaunchPlanShowsOptionalRoleRows(t *testing.T) {
	for _, tc := range []struct {
		name, role, row string
		entry           runrec.LineupEntry
	}{
		{"TestPlanTextShowsTheArchitectRow", "architect", "architect: codex sol high", runrec.LineupEntry{Vendor: "codex", Model: "sol", Effort: "high"}},
		{"TestLaunchPlanShowsUIPassRow", "ui", "ui: claude opus medium", runrec.LineupEntry{Vendor: "claude", Model: "opus", Effort: "medium"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			for _, present := range []bool{false, true} {
				h, l := launchHarness(t)
				if present {
					l.plan.Lineup[tc.role] = []runrec.LineupEntry{tc.entry}
					l.plan.Permissions[tc.role] = engine.Permission{ReadOnly: true}
				}
				launchConfirmed(t, h)
				if strings.Contains(h.view(), tc.row) != present {
					t.Fatalf("present=%v: %s", present, h.view())
				}
			}
		})
	}
}

func openTestLaunchLineup(t *testing.T, h *harness) {
	t.Helper()
	h.m.Update(press("e"))
	if !strings.Contains(h.view(), "Edit lineup: S90") {
		t.Fatalf("editor not opened:\n%s", h.view())
	}
}
func TestLaunchConfirmEKeyOpensLineupEditor(t *testing.T) {
	h, l := launchHarness(t)
	launchConfirmed(t, h)
	old := h.m.confirm
	openTestLaunchLineup(t, h)
	if !strings.Contains(h.view(), "Codex gpt high") || h.m.confirm != nil {
		t.Fatal("editor not seeded or confirmation still open")
	}
	h.m.Update(press("esc"))
	if h.m.confirm == nil || !reflect.DeepEqual(h.m.confirm, old) || len(l.plans) != 1 {
		t.Fatal("discard changed confirmation or planned")
	}
}
func editTestLaunchLineup(t *testing.T, h *harness) tea.Cmd {
	t.Helper()
	openTestLaunchLineup(t, h)
	changeImplementer(h)
	for range len(lineupRoles) + 1 {
		h.m.Update(press("down"))
	}
	replaceLineupField(h, "20")
	_, cmd := h.m.Update(press("enter"))
	if cmd == nil {
		t.Fatal("save did not replan")
	}
	return cmd
}
func TestLaunchLineupSaveReplansWithOverrides(t *testing.T) {
	h, l := launchHarness(t)
	launchConfirmed(t, h)
	cmd := editTestLaunchLineup(t, h)
	if len(l.plans) != 1 || !strings.Contains(h.view(), "pending: run.plan") {
		t.Fatal("missing pending or synchronous Plan")
	}
	msg := cmd()
	if len(l.plans) != 2 {
		t.Fatalf("plans %d", len(l.plans))
	}
	p := l.plans[1]
	if p.Lineup["implementer"][0].Model != "custom-model" || p.Budgets == nil || p.Budgets.Minutes != 20 {
		t.Fatalf("params: %+v", p)
	}
	h.m.Update(msg)
	if h.m.confirm == nil || !strings.Contains(h.view(), "lineup edited") {
		t.Fatal("new confirmation missing")
	}
}
func TestLaunchLineupReplanErrorKeepsOldPlan(t *testing.T) {
	for _, priorEdit := range []bool{false, true} {
		t.Run(fmt.Sprint(priorEdit), func(t *testing.T) {
			h, l := launchHarness(t)
			launchConfirmed(t, h)
			if priorEdit {
				cmd := editTestLaunchLineup(t, h)
				l.plan.Lineup = map[string][]runrec.LineupEntry{"implementer": {{Vendor: "Codex", Model: "custom-model", Effort: "high"}}}
				l.plan.Budgets = registry.Budgets{Minutes: 20}
				h.m.Update(cmd())
			}
			old := *h.m.confirm
			l.planErr = &ipc.Error{Code: "bad_params", Message: "Exact override failure."}
			openTestLaunchLineup(t, h)
			changeImplementer(h)
			for range len(lineupRoles) + 1 {
				h.m.Update(press("down"))
			}
			replaceLineupField(h, "30")
			_, cmd := h.m.Update(press("enter"))
			if cmd == nil {
				t.Fatal("missing replan")
			}
			h.m.Update(cmd())
			if !strings.Contains(h.view(), "bad_params: Exact override failure.") || !reflect.DeepEqual(h.m.confirm, &old) {
				t.Fatalf("old confirmation/error lost:\n%s", h.view())
			}
			_, start := h.m.Update(press("y"))
			if start == nil {
				t.Fatal("old plan cannot start")
			}
			start()
			if len(l.starts) != 1 || l.starts[0].Expected != old.plan || !reflect.DeepEqual(l.starts[0].Lineup, old.lineup) || !reflect.DeepEqual(l.starts[0].Budgets, old.budgets) {
				t.Fatalf("start: %+v", l.starts)
			}
		})
	}
}
func TestLaunchStartCarriesOverridesAndEditedPlan(t *testing.T) {
	h, l := launchHarness(t)
	launchConfirmed(t, h)
	cmd := editTestLaunchLineup(t, h)
	edited := l.plan
	edited.Branch = "edited"
	edited.Lineup = map[string][]runrec.LineupEntry{"implementer": {{Vendor: "Codex", Model: "custom-model", Effort: "high"}}}
	edited.Budgets = registry.Budgets{Minutes: 20}
	l.plan = edited
	h.m.Update(cmd())
	_, start := h.m.Update(press("y"))
	if start == nil {
		t.Fatal("no Start")
	}
	start()
	if len(l.starts) != 1 {
		t.Fatal("no start call")
	}
	p := l.starts[0]
	if p.Lineup["implementer"][0].Model != "custom-model" || p.Budgets == nil || p.Budgets.Minutes != 20 || !reflect.DeepEqual(p.Expected, &edited) {
		t.Fatalf("start: %+v", p)
	}
}
func TestLaunchUnchangedEditorDoesNotPlan(t *testing.T) {
	h, l := launchHarness(t)
	launchConfirmed(t, h)
	openTestLaunchLineup(t, h)
	_, cmd := h.m.Update(press("enter"))
	if cmd != nil || len(l.plans) != 1 || h.m.confirm == nil {
		t.Fatal("unchanged save planned or lost confirmation")
	}
}
func TestLaunchLineupGolden(t *testing.T) {
	for _, mono := range []bool{false, true} {
		h, _ := launchHarness(t)
		h.m.cfg.Theme = NewTheme(mono)
		launchConfirmed(t, h)
		openTestLaunchLineup(t, h)
		theme := "color"
		if mono {
			theme = "mono"
		}
		h.at(100, 30)
		checkGolden(t, "launch-lineup-100x30-"+theme+".txt", h.m.View().Content)
	}
}

func TestLaunchBudgetOnlyEditShowsEffectiveBudgets(t *testing.T) {
	for _, value := range []string{"20", "0"} {
		t.Run(value, func(t *testing.T) {
			h, l := launchHarness(t)
			l.plan.Budgets = registry.Budgets{Minutes: 45, Tokens: 9000}
			launchConfirmed(t, h)
			if strings.Contains(h.view(), "budgets:") {
				t.Fatal("unoverridden budget shown")
			}
			openTestLaunchLineup(t, h)
			for range len(lineupRoles) + 1 {
				h.m.Update(press("down"))
			}
			replaceLineupField(h, value)
			_, cmd := h.m.Update(press("enter"))
			if cmd == nil {
				t.Fatal("missing budget replan")
			}
			if value == "20" {
				l.plan.Budgets.Minutes = 20
			}
			h.m.Update(cmd())
			p := l.plans[len(l.plans)-1]
			if p.Lineup != nil || p.Budgets == nil {
				t.Fatalf("not a budget-only edit: %+v", p)
			}
			row := fmt.Sprintf("budgets: %d min, 9000 tokens", l.plan.Budgets.Minutes)
			if !strings.Contains(h.view(), row) {
				t.Fatalf("effective budget missing: %s", h.view())
			}
		})
	}
}

type replanContextLive struct {
	*launchLive
	planContext context.Context
}

func (l *replanContextLive) Plan(ctx context.Context, p daemon.RunParams) (*daemon.RunPlan, error) {
	l.planContext = ctx
	return l.launchLive.Plan(ctx, p)
}

func TestLaunchPendingReplanEscRestoresConfirmation(t *testing.T) {
	for _, priorEdit := range []bool{false, true} {
		t.Run(fmt.Sprint(priorEdit), func(t *testing.T) {
			h, l := launchHarness(t)
			launchConfirmed(t, h)
			if priorEdit {
				cmd := editTestLaunchLineup(t, h)
				l.plan.Lineup = map[string][]runrec.LineupEntry{"implementer": {{Vendor: "Codex", Model: "custom-model", Effort: "high"}}}
				l.plan.Budgets = registry.Budgets{Minutes: 20}
				h.m.Update(cmd())
			}
			old := *h.m.confirm
			live := &replanContextLive{launchLive: l}
			h.m.cfg.Live = live
			openTestLaunchLineup(t, h)
			for range len(lineupRoles) + 1 {
				h.m.Update(press("down"))
			}
			replaceLineupField(h, "30")
			_, cmd := h.m.Update(press("enter"))
			if cmd == nil {
				t.Fatal("no replan command")
			}
			if !strings.Contains(hintLine(h.view()), "esc back") {
				t.Errorf("pending replan hint: %s", hintLine(h.view()))
			}
			late := cmd()
			h.m.Update(press("esc"))
			if h.m.launch == nil || !reflect.DeepEqual(h.m.confirm, &old) {
				t.Fatal("Esc lost previous confirmation")
			}
			if live.planContext.Err() != context.Canceled {
				t.Fatal("replan context not cancelled")
			}
			h.m.Update(late)
			if !reflect.DeepEqual(h.m.confirm, &old) || h.m.confirm.plan != old.plan {
				t.Fatal("late reply changed confirmation")
			}
			_, start := h.m.Update(press("y"))
			if start == nil {
				t.Fatal("old plan cannot start")
			}
			start()
			if len(l.starts) != 1 || !reflect.DeepEqual(l.starts[0], daemon.RunParams{Project: "ork", Item: "S90", WellSpecified: true, Expected: old.plan, Lineup: old.lineup, Budgets: old.budgets}) {
				t.Fatalf("old params lost: %+v", l.starts)
			}
		})
	}
}

func TestLaunchCancelledReplanLateReplyIgnored(t *testing.T) {
	for _, fail := range []bool{false, true} {
		t.Run(fmt.Sprint(fail), func(t *testing.T) {
			h, l := launchHarness(t)
			launchConfirmed(t, h)
			cmd := editTestLaunchLineup(t, h)
			if fail {
				l.planErr = errors.New("cancelled replan error")
			}
			late := cmd()
			l.planErr = nil
			h.m.Update(press("esc"))
			if h.m.confirm == nil {
				t.Fatal("Esc dropped launch")
			}
			cmd2 := editTestLaunchLineup(t, h)
			request := h.m.launch.request
			h.m.Update(late)
			if h.m.launch == nil || h.m.launch.stage != launchPlanPending || h.m.launch.request != request || h.m.confirm != nil || strings.Contains(h.view(), "cancelled replan error") {
				t.Fatal("cancelled reply affected newer pending replan")
			}
			h.m.Update(cmd2())
			if h.m.confirm == nil {
				t.Fatal("new replan lost")
			}
		})
	}
}

func TestLaunchFirstPlanEscStillCancels(t *testing.T) {
	h, _ := launchHarness(t)
	cmd := launchPlanning(t, h)
	if !strings.Contains(hintLine(h.view()), "esc cancel") {
		t.Fatal("first plan hint changed")
	}
	h.m.Update(press("esc"))
	h.m.Update(cmd())
	if h.m.launch != nil || h.m.confirm != nil || !strings.Contains(h.view(), "Cancelled") {
		t.Fatal("first plan Esc did not cancel")
	}
}

func launchQuestions(l *launchLive) {
	l.check = func([]string) (*daemon.SpecCheckResult, error) {
		return &daemon.SpecCheckResult{OwnerNeeded: "Confirm the rollout window.", Items: []daemon.SpecItemResult{{Item: "S90", Questions: twoQuestions()}}}, nil
	}
}
func TestLaunchRunsTheSpecCheckBeforeTheConfirmation(t *testing.T) {
	h, l := launchHarness(t)
	_, check := h.m.Update(launchPlanning(t, h)())
	const wait = "spec check: S90, 0s; wait for the confirmation"
	if check == nil || h.m.confirm != nil || !strings.Contains(h.view(), wait) {
		t.Fatalf("no pending check before confirmation:\n%s", h.view())
	}
	if m := h.m; m.actionStatus != "" || strings.Count(h.view(), wait) != 1 {
		t.Fatalf("pending check must appear in the launch body only; status %q:\n%s", m.actionStatus, h.view())
	}
	h.deliver(press("y"))
	h.deliver(press("s"))
	h.deliver(press("l"))
	if len(l.checks) != 0 || len(l.starts) != 0 {
		t.Fatal("check ran synchronously or launch skipped it")
	}
	h.deliver(check())
	if !reflect.DeepEqual(l.checks, [][]string{{"ork", "S90"}}) || h.m.confirm == nil {
		t.Fatalf("checks %v confirm %v", l.checks, h.m.confirm)
	}
}
func TestLaunchSpecCheckSaysToWaitWithItsElapsedTime(t *testing.T) {
	h, _ := launchHarness(t)
	_, check := h.m.Update(launchPlanning(t, h)())
	const wait = "spec check: S90, 0s; wait for the confirmation"
	if v := h.view(); strings.Count(v, wait) != 1 || h.m.actionStatus != "" {
		t.Fatalf("wait text %d times, status %q:\n%s", strings.Count(v, wait), h.m.actionStatus, v)
	}
	h.now = h.now.Add(12 * time.Second)
	if v := h.view(); strings.Count(v, "spec check: S90, 12s; wait for the confirmation") != 1 {
		t.Fatalf("clock did not move:\n%s", v)
	}
	h.deliver(check())
	if h.m.confirm == nil || strings.Contains(h.view(), "wait for the confirmation") {
		t.Fatalf("no confirmation:\n%s", h.view())
	}
}

func TestLaunchCheckingGolden(t *testing.T) {
	for _, size := range [][2]int{{80, 24}, {100, 30}} {
		for _, mono := range []bool{false, true} {
			theme := "color"
			if mono {
				theme = "mono"
			}
			name := fmt.Sprintf("launch-checking-%dx%d-%s.txt", size[0], size[1], theme)
			t.Run(name, func(t *testing.T) {
				h, _ := launchHarness(t)
				h.m.cfg.Theme = NewTheme(mono)
				h.m.Update(launchPlanning(t, h)())
				h.now = h.now.Add(72 * time.Second)
				if v := h.at(size[0], size[1]); !strings.Contains(v, "spec check: S90, 1m12s; wait for the confirmation") {
					t.Fatalf("no wait text:\n%s", v)
				}
				checkGolden(t, name, h.m.View().Content)
			})
		}
	}
}

func TestLaunchSittingAnswersRecordThenConfirm(t *testing.T) {
	h, l := launchHarness(t)
	launchQuestions(l)
	t.Setenv("ADJ_DECIDED_BY", "jon")
	h.m.byName["ork"].reg.Adj = true
	h.deliver(launchPlanning(t, h)())
	if !strings.Contains(h.view(), "[S90 1/2]") || h.m.confirm != nil {
		t.Fatalf("no sitting:\n%s", h.view())
	}
	h.deliver(press("2"))
	if len(l.answers) != 0 || !strings.Contains(h.view(), "[S90 2/2]") {
		t.Fatal("partial answer recorded or question not advanced")
	}
	h.deliver(press("t"))
	h.deliver(tea.PasteMsg{Content: "call it --widen"})
	_, cmd := h.m.Update(press("enter"))
	if h.m.confirm != nil {
		t.Fatal("confirmed before recording")
	}
	if cmd != nil {
		h.deliver(cmd())
	}
	want := daemon.SpecAnswerParams{Project: "ork", Item: "S90", Answers: []string{"memory: rebuilt at each start", "call it --widen"}, Adj: true, By: "jon"}
	if !reflect.DeepEqual(l.answers, []daemon.SpecAnswerParams{want}) || h.m.confirm == nil || len(l.starts) != 0 {
		t.Fatalf("answers %v confirm %v starts %v", l.answers, h.m.confirm, l.starts)
	}
	h.deliver(press("y"))
	if len(l.starts) != 1 {
		t.Fatal("ready launch did not start")
	}
}

func TestLaunchNoSpecStatusNamesPromote(t *testing.T) {
	h, l := launchHarness(t)
	l.check = func([]string) (*daemon.SpecCheckResult, error) {
		return &daemon.SpecCheckResult{Items: []daemon.SpecItemResult{{Item: "S90", NoSpec: true}}}, nil
	}
	h.deliver(launchPlanning(t, h)())
	if h.m.launch != nil || h.m.confirm != nil || len(l.starts) != 0 {
		t.Errorf("launch %v confirm %v starts %v", h.m.launch, h.m.confirm, l.starts)
	}
	if want := "S90: no slice spec; run slicer promote S90; l starts the launch again"; h.m.actionStatus != want {
		t.Errorf("status %q, want %q", h.m.actionStatus, want)
	}
	if strings.Contains(h.view(), "waits on 0") {
		t.Errorf("no-spec launch contains waits on 0: %s", h.view())
	}
}

func TestLaunchCheckFindingNamesTheEditBeforeRetry(t *testing.T) {
	const finding = `Check entry "q quit": first word "q" is not a runnable command`
	const want = "S90: " + finding + "; edit Check, then l starts the launch again"
	for _, size := range [][2]int{{80, 24}, {120, 40}} {
		for _, ascii := range []bool{false, true} {
			t.Run(fmt.Sprintf("%dx%d/ascii-%t", size[0], size[1], ascii), func(t *testing.T) {
				h, l := launchHarness(t)
				h.m.cfg.Theme, h.m.cfg.ASCII = NewTheme(ascii), ascii
				h.m.Update(tea.WindowSizeMsg{Width: size[0], Height: size[1]})
				l.check = func([]string) (*daemon.SpecCheckResult, error) {
					return &daemon.SpecCheckResult{Items: []daemon.SpecItemResult{{Item: "S90", Findings: []string{finding}}}}, nil
				}
				h.deliver(launchPlanning(t, h)())
				view := strings.NewReplacer("\u2502", "", "|", "").Replace(plainView(h.m))
				view = strings.Join(strings.Fields(view), " ")
				if !strings.Contains(view, want) {
					t.Fatalf("launch status lacks %q:\n%s", want, plainView(h.m))
				}
			})
		}
	}
}

func TestLaunchSittingSkipClosesTheLaunchWithAStatus(t *testing.T) {
	for _, key := range []string{"s", "esc"} {
		t.Run(key, func(t *testing.T) {
			h, l := launchHarness(t)
			launchQuestions(l)
			h.deliver(launchPlanning(t, h)())
			if !strings.Contains(h.view(), "[S90 1/2]") {
				t.Fatal("no sitting")
			}
			h.deliver(press("1"))
			h.deliver(press(key))
			h.deliver(press("y"))
			if h.m.launch != nil || h.m.confirm != nil || len(l.starts) != 0 || len(l.answers) != 0 || h.m.actionStatus != "S90 waits on 2 spec questions; l starts the launch again" {
				t.Fatalf("launch %v confirm %v status %q", h.m.launch, h.m.confirm, h.m.actionStatus)
			}
			h.deliver(launchPlanning(t, h)())
			if len(l.checks) != 2 {
				t.Fatal("retry did not check again")
			}
		})
	}
}

// A failed answer write leaves the item's questions open, but the owner did
// answer them: the status says the answers were not saved and what starts the
// launch again, not a count of questions (S190, S193 note).
func TestSpecStatusAfterAFailedAnswerWriteSaysTheAnswersWereNotSaved(t *testing.T) {
	h, l := launchHarness(t)
	launchQuestions(l)
	l.answerErr = &ipc.Error{Code: "internal", Message: "Exact ANSWER failure."}
	h.deliver(launchPlanning(t, h)())
	h.deliver(press("1"))
	h.deliver(press("1"))
	const want = "S90: internal: Exact ANSWER failure.; S90: answers not saved; l starts the launch again"
	if h.m.launch != nil || h.m.actionStatus != want {
		t.Fatalf("launch %v status %q, want %q", h.m.launch, h.m.actionStatus, want)
	}
	// A new sitting of the same launch flow starts clean: a skip reads the count.
	l.answerErr = nil
	h.deliver(launchPlanning(t, h)())
	h.deliver(press("1"))
	h.deliver(press("s"))
	if h.m.actionStatus != "S90 waits on 2 spec questions; l starts the launch again" {
		t.Fatalf("status after a skip: %q", h.m.actionStatus)
	}
}

func TestSpecStatusAfterBlockedCarveSaysAnswersSaved(t *testing.T) {
	h, l := launchHarness(t)
	launchQuestions(l)
	l.answerErr = &ipc.Error{Code: "internal", Message: "answers recorded in S90: carve S90: the slivers were not filed: the main checkout of p has uncommitted changes; commit or settle them, then try again. Run the spec check again"}
	h.deliver(launchPlanning(t, h)())
	h.deliver(press("1"))
	h.deliver(press("1"))
	wantSuffix := "S90: answers saved; l starts the launch again"
	if h.m.launch != nil || !strings.HasSuffix(h.m.actionStatus, wantSuffix) || strings.Contains(h.m.actionStatus, "answers not saved") {
		t.Fatalf("launch %v status %q, want suffix %q", h.m.launch, h.m.actionStatus, wantSuffix)
	}
}

// Replan with no plan and no error keeps the plan the owner was looking at
// (S190, S187 note).
func TestReplanWithNoPlanRestoresThePreviousPlan(t *testing.T) {
	h, _ := launchHarness(t)
	launchConfirmed(t, h)
	old := *h.m.confirm
	editTestLaunchLineup(t, h)
	if h.m.launch == nil || h.m.launch.stage != launchPlanPending || h.m.launch.prev == nil {
		t.Fatal("the replan is not pending")
	}
	h.deliver(launchMsg{request: h.m.launch.request})
	if h.m.launch == nil || h.m.confirm == nil || !reflect.DeepEqual(*h.m.confirm, old) || h.m.launch.prev != nil || h.m.actionStatus != "No run plan returned" {
		t.Fatalf("launch %v confirm %v status %q", h.m.launch != nil, h.m.confirm, h.m.actionStatus)
	}
	if !strings.Contains(h.view(), "ork run ork S90? [y/N] (Enter is No)") {
		t.Fatalf("the old confirmation is not back:\n%s", h.view())
	}
	// A first plan with no plan still closes the launch.
	h, _ = launchHarness(t)
	launchPlanning(t, h)
	h.deliver(launchMsg{request: h.m.launch.request})
	if h.m.launch != nil || h.m.actionStatus != "No run plan returned" {
		t.Fatalf("first plan: launch %v status %q", h.m.launch != nil, h.m.actionStatus)
	}
}
func TestLaunchSpecCheckErrorDropsTheLaunch(t *testing.T) {
	blocked := daemon.BlockedMessage([]string{"S90"}, []slicercli.ItemDeps{{ID: "S90", BlockedBy: []string{"S89"}}}, map[string]string{"S89": "Prior slice"})
	for _, tc := range []struct {
		err  *ipc.Error
		want string
	}{
		{err: &ipc.Error{Code: "internal", Message: "Exact CHECK failure."}, want: "internal: Exact CHECK failure."},
		{err: &ipc.Error{Code: "refused", Message: blocked}, want: blocked},
	} {
		e := tc.err
		t.Run(e.Code, func(t *testing.T) {
			h, l := launchHarness(t)
			l.check = func([]string) (*daemon.SpecCheckResult, error) { return nil, e }
			h.deliver(launchPlanning(t, h)())
			h.deliver(press("y"))
			h.deliver(press("s"))
			if h.m.launch != nil || h.m.confirm != nil || len(l.starts) != 0 || h.m.actionStatus != tc.want {
				t.Fatalf("launch %v status %q", h.m.launch, h.m.actionStatus)
			}
		})
	}
}
func TestLaunchReplanAfterEditDoesNotCheckAgain(t *testing.T) {
	h, l := launchHarness(t)
	launchConfirmed(t, h)
	if len(l.checks) != 1 {
		t.Fatalf("initial checks %v", l.checks)
	}
	h.deliver(editTestLaunchLineup(t, h)())
	if len(l.checks) != 1 || h.m.confirm == nil || len(l.plans) != 2 {
		t.Fatalf("checks %v confirm %v plans %v", l.checks, h.m.confirm, l.plans)
	}
}
func TestLaunchSittingGolden(t *testing.T) {
	for _, mono := range []bool{false, true} {
		t.Run(fmt.Sprint(mono), func(t *testing.T) {
			h, l := launchHarness(t)
			h.m.cfg.Theme = NewTheme(mono)
			launchQuestions(l)
			h.deliver(launchPlanning(t, h)())
			if !strings.Contains(h.view(), "[S90 1/2]") {
				t.Fatal("no launch sitting")
			}
			theme := "color"
			if mono {
				theme = "mono"
			}
			h.at(100, 30)
			checkGolden(t, "launch-sitting-100x30-"+theme+".txt", h.m.View().Content)
		})
	}
}

func TestLaunchSittingAnswerFailureBlocksLaunch(t *testing.T) {
	h, l := launchHarness(t)
	launchQuestions(l)
	l.answerErr = &ipc.Error{Code: "internal", Message: "Exact ANSWER failure."}
	h.deliver(launchPlanning(t, h)())
	h.deliver(press("1"))
	h.deliver(press("1"))
	if h.m.launch != nil || h.m.confirm != nil || len(l.starts) != 0 || !strings.Contains(h.m.actionStatus, "internal: Exact ANSWER failure.") {
		t.Fatalf("launch %v status %q", h.m.launch, h.m.actionStatus)
	}
}

func TestLaunchStaleSpecCheckAfterNavigation(t *testing.T) {
	for _, key := range []string{"esc", "]", "tab"} {
		t.Run(key, func(t *testing.T) {
			h, l := launchHarness(t)
			_, cmd := h.m.Update(launchPlanning(t, h)())
			if cmd == nil {
				t.Fatal("no check")
			}
			late := cmd()
			h.deliver(press(key))
			h.deliver(late)
			if h.m.launch != nil || h.m.confirm != nil || len(l.starts) != 0 {
				t.Fatal("stale check restored launch")
			}
		})
	}
	// A reply from the previous launch must not finish a newer launch's check.
	h, l := launchHarness(t)
	_, cmd := h.m.Update(launchPlanning(t, h)())
	late := cmd()
	h.deliver(press("esc"))
	_, next := h.m.Update(launchPlanning(t, h)())
	h.deliver(late)
	if h.m.confirm != nil || !strings.Contains(h.view(), "spec check: S90, 0s; wait for the confirmation") {
		t.Fatal("old request confirmed new launch")
	}
	h.deliver(next())
	if h.m.confirm == nil || len(l.checks) != 2 {
		t.Fatal("new check lost")
	}
}

func TestLaunchMissingSpecCheckDoesNotConfirm(t *testing.T) {
	for _, res := range []*daemon.SpecCheckResult{nil, {}, {Items: []daemon.SpecItemResult{{Item: "different", Ready: true}}}} {
		t.Run(fmt.Sprint(res), func(t *testing.T) {
			h, l := launchHarness(t)
			l.check = func([]string) (*daemon.SpecCheckResult, error) { return res, nil }
			h.deliver(launchPlanning(t, h)())
			h.deliver(press("y"))
			if h.m.launch != nil || h.m.confirm != nil || len(l.starts) != 0 {
				t.Fatal("missing readiness allowed launch")
			}
		})
	}
}

func TestLaunchLateAnswerDoesNotConfirmAnotherLaunch(t *testing.T) {
	h, l := launchHarness(t)
	launchQuestions(l)
	h.deliver(launchPlanning(t, h)())
	h.deliver(press("1"))
	_, record := h.m.Update(press("1"))
	if record == nil {
		t.Fatal("no answer command")
	}
	// Navigation can drop a launch while an answer is being recorded.
	h.m.switchTo(1)
	h.m.switchTo(0)
	l.check = nil
	launchConfirmed(t, h)
	confirm := h.m.confirm
	for _, msg := range exec(record) {
		h.deliver(msg)
	}
	if h.m.confirm != confirm || len(l.answers) != 1 || len(l.starts) != 0 {
		t.Fatal("old answer affected new launch or was not recorded")
	}
}

// A plan's setup warnings show in the confirm after the plan rows and before
// the note, in the Warn style, wrapped to the width (S265, *proposed*). An
// empty check command reads "check: none".
func TestLaunchConfirmShowsSetupWarnings(t *testing.T) {
	const long = "the implementer has the built-in Go allowlist, but ork has no go.mod (fix: ork projects set ork --preset go|python, or --allow implementer=PATTERN)"
	for _, present := range []bool{false, true} {
		h, l := launchHarness(t)
		h.m.cfg.Theme = NewTheme(false)
		l.plan.Note = "a note"
		if present {
			l.plan.Warnings = []string{"short warning", long}
			l.plan.CheckCommand = ""
		}
		launchConfirmed(t, h)
		view := h.view()
		if got := strings.Contains(view, "check: none"); got != present {
			t.Fatalf("present=%v: check line:\n%s", present, view)
		}
		if !present {
			if strings.Contains(view, "warning:") {
				t.Fatalf("a plan without warnings shows one:\n%s", view)
			}
			continue
		}
		if !strings.Contains(h.m.View().Content, h.m.cfg.Theme.Warn.Render("warning: short warning")) {
			t.Errorf("the warning is not drawn in the Warn style:\n%q", h.m.View().Content)
		}
		if i := strings.Index(view, "warning: short warning"); !(strings.Index(view, "gate: Codex gpt low") < i && i < strings.Index(view, "note: a note") && strings.Index(view, "note: a note") < strings.Index(view, "ork run ork S90: refused")) {
			t.Errorf("warnings are not between the plan rows and the note:\n%s", view)
		}
		// The long warning wraps at the width: no line is wider than the screen.
		for _, line := range strings.Split(view, "\n") {
			if lipgloss.Width(line) > 100 {
				t.Errorf("line of %d columns: %q", lipgloss.Width(line), line)
			}
		}
		if joined := strings.Join(strings.Fields(strings.ReplaceAll(view, "│", " ")), " "); !strings.Contains(joined, "warning: "+long) {
			t.Errorf("the long warning is cut:\n%s", view)
		}
		// At 80 columns no line runs off the edge either.
		for _, line := range strings.Split(h.view80(), "\n") {
			if lipgloss.Width(line) > 80 {
				t.Errorf("line of %d columns at 80: %q", lipgloss.Width(line), line)
			}
		}
	}
}

// The warning that the check command cannot run shows by the check line, not
// after the role rows, where a long plan can clip it (S295, *proposed*; UI pass
// finding). It is said once.
func TestLaunchConfirmShowsACheckThatCannotRunByTheCheckLine(t *testing.T) {
	h, l := launchHarness(t)
	h.m.cfg.Theme = NewTheme(true)
	l.plan.Warnings = []string{"other warning", engine.CheckCannotRunPrefix + `/w: "App.slnx" does not exist in the check directory (command: go test ./...) (fix: ork projects set ork --check CMD)`}
	launchConfirmed(t, h)
	view := h.view()
	at := func(s string) int { return strings.Index(view, s) }
	if n := strings.Count(view, "check command cannot run in"); n != 1 {
		t.Fatalf("the warning shows %d times, want once:\n%s", n, view)
	}
	check, warn, stop, other := at("check: "), at("check command cannot run in"), at("stop: "), at("warning: other warning")
	if check < 0 || warn < check || warn > stop || other < stop {
		t.Errorf("order: check %d, cannot-run warning %d, stop %d, other warning %d; want check < warning < stop < other:\n%s", check, warn, stop, other, view)
	}
}

// The merge drivers warning shows by the check line too, so a plan with ui and
// architect rows does not clip it at 80x24 (S348, UI pass finding). It is said
// once, for both its texts.
func TestLaunchConfirmShowsMissingMergeDriversByTheCheckLine(t *testing.T) {
	// key is the start of each text, short enough not to wrap at 80 columns.
	for _, tc := range []struct{ warning, key string }{
		{engine.MissingDriversWarning([]string{"slicer-render"}), "warning: merge drivers missing: slicer-render"},
		{engine.MissingDriversPrefix + ": read .slicer/.gitattributes: is a directory", "warning: merge drivers: read"},
	} {
		warning, key := tc.warning, tc.key
		h, l := launchHarness(t)
		h.m.cfg.Theme = NewTheme(true)
		l.plan.Lineup["ui"] = []runrec.LineupEntry{{Vendor: "claude", Model: "opus", Effort: "medium"}}
		l.plan.Lineup["architect"] = []runrec.LineupEntry{{Vendor: "codex", Model: "sol", Effort: "high"}}
		l.plan.Permissions["ui"] = engine.Permission{ReadOnly: true}
		l.plan.Permissions["architect"] = engine.Permission{ReadOnly: true}
		l.plan.Warnings = []string{"other warning", warning}
		launchConfirmed(t, h)
		for name, view := range map[string]string{"100x30": h.view(), "80x24": h.view80()} {
			at := func(s string) int { return strings.Index(view, s) }
			if n := strings.Count(view, key); n != 1 {
				t.Fatalf("%s: %q shows %d times, want once:\n%s", name, key, n, view)
			}
			check, warn, stop := at("check: "), at(key), at("stop: ")
			if check < 0 || warn < check || warn > stop {
				t.Errorf("%s: order: check %d, drivers warning %d, stop %d; want check < warning < stop:\n%s", name, check, warn, stop, view)
			}
		}
	}
}

// A plan with no check command cannot start (adj 191): the confirm says why
// and how to fix it, once, and y starts nothing.
func TestLaunchConfirmRefusesAPlanWithNoCheckCommand(t *testing.T) {
	h, l := launchHarness(t)
	h.m.cfg.Theme = NewTheme(false)
	l.plan.CheckCommand = ""
	l.plan.Warnings = []string{engine.NoCheckMessage("ork"), "other warning"}
	launchConfirmed(t, h)
	view := h.view()
	for _, want := range []string{
		"check: none",
		"refused: ork has no check command",
		"fix: ork projects set ork --check CMD",
		"start anyway: ork run ork S90 --allow-no-check",
		"warning: other warning",
	} {
		if !strings.Contains(strings.Join(strings.Fields(view), " "), want) {
			t.Errorf("missing %q:\n%s", want, view)
		}
	}
	if strings.Contains(view, "warning: no check command") {
		t.Errorf("the refusal is said twice:\n%s", view)
	}
	if !strings.Contains(h.m.View().Content, h.m.cfg.Theme.Warn.Render("refused: ork has no check command, so only slicer check would run.")) {
		t.Errorf("the refusal is not drawn in the Warn style:\n%q", h.m.View().Content)
	}
	// The bar and the hint offer no start: no y, and the bar says it is refused.
	if !strings.Contains(view, "ork run ork S90: refused (n or esc closes)") || strings.Contains(view, "[y/N]") {
		t.Errorf("the bar offers a start it refuses:\n%s", view)
	}
	if strings.Contains(view, "y run") || !strings.Contains(view, "n cancel") {
		t.Errorf("the hint offers a start it refuses:\n%s", view)
	}
	_, cmd := h.m.Update(press("y"))
	if cmd != nil || len(l.starts) != 0 {
		t.Fatalf("y started a run: %+v", l.starts)
	}
	view = h.view()
	if !strings.Contains(view, "Not started: no check command") || !strings.Contains(view, "ork run ork S90: refused (n or esc closes)") || strings.Contains(view, "[y/N]") {
		t.Fatalf("y must leave the confirm open and say why:\n%s", view)
	}
	h.m.Update(press("n"))
	if !strings.Contains(h.view(), "Cancelled") || h.m.confirm != nil {
		t.Fatalf("n must cancel:\n%s", h.view())
	}
}

// The confirm of a plan with no check command and a setup warning, at the two
// sizes the golden views cover (S265, *proposed*).
func TestGoldenLaunchNoCheck(t *testing.T) {
	for _, size := range [][2]int{{100, 30}, {80, 24}} {
		for _, mono := range []bool{false, true} {
			name := fmt.Sprintf("launch-nocheck-%dx%d-%s.txt", size[0], size[1], map[bool]string{false: "color", true: "mono"}[mono])
			t.Run(name, func(t *testing.T) {
				h, l := launchHarness(t)
				l.plan.CheckCommand = ""
				l.plan.Warnings = []string{engine.NoCheckMessage("ork"), "the implementer has the built-in Go allowlist, but ork has no go.mod (fix: ork projects set ork --preset go|python, or --allow implementer=PATTERN)"}
				h.m.cfg.Theme = NewTheme(mono)
				launchConfirmed(t, h)
				h.m.Update(tea.WindowSizeMsg{Width: size[0], Height: size[1]})
				checkGolden(t, name, h.m.View().Content)
			})
		}
	}
}
