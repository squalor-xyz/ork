// SPDX-License-Identifier: GPL-3.0-or-later

package tui

import (
	"context"
	"fmt"
	"maps"
	"strings"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/squalor-xyz/ork/internal/daemon"
	"github.com/squalor-xyz/ork/internal/engine"
	"github.com/squalor-xyz/ork/internal/runrec"
	"github.com/squalor-xyz/ork/internal/slicercli"
)

type launchStage int

const (
	launchList launchStage = iota
	launchPlanPending
	launchSpecPending
	launchSitting
	launchConfirm
	launchEdit
	launchStarting
)

type launchState struct {
	specState
	lineup       *lineupEditor
	prev         *daemon.RunPlan
	prevParams   daemon.RunParams
	replanCancel context.CancelFunc
	rechecked    bool // a replan's plan still carved, so its spec check ran again (S359)
	stage        launchStage
	cursor       int
	confirmLine  int // the confirm body line its window starts at (S449)
	confirmMax   int // the last such line the window can start at, set by the last screen
	params       daemon.RunParams
	plan         *daemon.RunPlan
	request      uint64
	ctx          context.Context
	cancel       context.CancelFunc
}

type launchMsg struct {
	request  uint64
	action   runAction
	plan     *daemon.RunPlan
	starting bool
	run      string // the ID of the run a successful Start returned
	err      error
}

type launchFlight struct {
	action  runAction
	request uint64
}

func (m *Model) dropLaunch() {
	if m.launch != nil {
		m.launch.cancel()
		m.launch = nil
	}
	if m.confirm != nil && m.confirm.verb == "launch" {
		m.confirm = nil
	}
}

// launchRefusal is why l does not open the launch flow on the Roadmap: the
// status line text, or "" for a silent refusal. It reports refused false when l
// opens the flow. The key refuses by it and the hint line lists l only when it
// does not.
func (m *Model) launchRefusal() (status string, refused bool) {
	if m.view != roadmapView || m.active < 0 || m.itemPane != nil || m.showHelp || m.projects[m.active].snap.Unavailable {
		return "", true
	}
	if m.cfg.Live == nil {
		return "No daemon connection; action unavailable", true
	}
	if flight, ok := m.launchFlights[m.projects[m.active].reg.Name]; ok {
		return flight.action.command() + " is pending", true
	}
	return "", false
}

func (m *Model) openLaunch() tea.Cmd {
	if status, refused := m.launchRefusal(); refused {
		if status != "" {
			m.actionStatus = status
		}
		return nil
	}
	project := m.projects[m.active].reg.Name
	m.launchRequest++
	ctx, cancel := context.WithCancel(context.Background())
	// Adj 189: the plan is made as well specified = yes and split = no; the
	// spec check holds an item that is not Ready.
	l := &launchState{params: daemon.RunParams{Project: project, WellSpecified: true}, request: m.launchRequest, ctx: ctx, cancel: cancel}
	m.launch = l
	m.actionStatus = ""
	return nil
}

func (m *Model) readyLaunchItems() []slicercli.Item {
	if m.active < 0 {
		return nil
	}
	s := m.projects[m.active].snap
	var items []slicercli.Item
	for _, it := range m.roadmapItems() {
		if readySlice(s, it) {
			items = append(items, it)
		}
	}
	return items
}

func (m *Model) launchKey(msg tea.KeyPressMsg) tea.Cmd {
	l := m.launch
	switch msg.String() {
	case "ctrl+c":
		return tea.Quit
	case "esc":
		if l.stage == launchPlanPending && l.prev != nil {
			l.replanCancel()
			l.replanCancel = nil
			l.plan, l.params = l.prev, l.prevParams
			l.prev = nil
			m.actionStatus = ""
			m.confirmLaunch()
			return nil
		}
		if l.stage != launchStarting {
			m.actionStatus = "Cancelled"
		}
		m.dropLaunch()
		return nil
	}
	items := m.readyLaunchItems()
	l.cursor = clampCursor(l.cursor, len(items))
	// Project and view navigation drop the launch, including a pending plan.
	switch {
	case key.Matches(msg, m.keys.Next):
		return m.move(1)
	case key.Matches(msg, m.keys.Prev):
		return m.move(-1)
	case key.Matches(msg, m.keys.NextView):
		return m.moveView(1)
	case key.Matches(msg, m.keys.PrevView):
		return m.moveView(-1)
	case key.Matches(msg, m.keys.Jump):
		return m.jump(int(msg.String()[0] - '0'))
	case key.Matches(msg, m.keys.RowNext):
		if l.stage == launchList {
			l.cursor = clampCursor(l.cursor+1, len(items))
		}
	case key.Matches(msg, m.keys.RowPrev):
		if l.stage == launchList {
			l.cursor = clampCursor(l.cursor-1, len(items))
		}
	case key.Matches(msg, m.keys.Select):
		if l.stage == launchList && len(items) > 0 {
			l.params.Item = items[l.cursor].ID
			l.stage = launchPlanPending
			live, params, request, ctx := m.cfg.Live, l.params, l.request, l.ctx
			return func() tea.Msg {
				if ctx.Err() != nil {
					return nil
				}
				plan, err := live.Plan(ctx, params)
				return launchMsg{request: request, plan: plan, err: err}
			}
		}
	}
	return nil
}

func (m *Model) startLaunch(a runAction) tea.Cmd {
	l := m.launch
	if l == nil || l.stage != launchConfirm || l.plan == nil {
		return nil
	}
	if _, ok := m.launchFlights[a.project]; ok {
		return nil
	}
	if m.launchFlights == nil {
		m.launchFlights = map[string]launchFlight{}
	}
	m.launchFlights[a.project] = launchFlight{action: a, request: l.request}
	l.stage = launchStarting
	m.actionStatus = a.command() + ": pending"
	params := daemon.RunParams{Project: a.project, Item: a.run, WellSpecified: a.wellSpecified, Split: a.split, Expected: a.plan, StopAfter: a.stopAfter, Lineup: a.lineup, Budgets: a.budgets}
	live, request, ctx := m.cfg.Live, l.request, l.ctx
	return func() tea.Msg {
		if ctx.Err() != nil {
			return launchMsg{request: request, action: a, starting: true, err: ctx.Err()}
		}
		rec, err := live.Start(context.Background(), params)
		return launchMsg{request: request, action: a, starting: true, run: rec.ID, err: err}
	}
}

func (m *Model) applyLaunch(msg launchMsg) tea.Cmd {
	if msg.starting {
		flight, ok := m.launchFlights[msg.action.project]
		if !ok || flight.request != msg.request {
			return nil
		}
		delete(m.launchFlights, msg.action.project)
		// The owner is still on this Roadmap launch (S262). A reply after they left
		// shows the plain status and moves nothing.
		here := m.launch != nil && m.launch.request == msg.request && m.view == roadmapView && m.active >= 0 && m.projects[m.active].reg.Name == msg.action.project
		if m.launch != nil && m.launch.request == msg.request {
			m.dropLaunch()
		}
		if msg.err != nil {
			m.actionStatus = msg.action.command() + ": " + actionError(msg.err)
			return nil
		}
		m.actionStatus = msg.action.command() + ": done"
		if m.poller.InFlight(msg.action.project) {
			m.byName[msg.action.project].dirty = true
		}
		if here && msg.run != "" {
			// Move to Running with the new run selected once a snapshot shows it.
			status := "launched " + msg.action.run + " as " + msg.run + "; enter opens it"
			m.view = 0
			cmd := m.switchTo(runningEntry)
			m.jumpRun = msg.run
			m.selectJumpRun()
			m.actionStatus = status
			return tea.Batch(cmd, m.fetch(msg.action.project, true))
		}
		return m.fetch(msg.action.project, true)
	}
	l := m.launch
	if l == nil || l.request != msg.request || m.view != roadmapView || m.active < 0 || m.projects[m.active].reg.Name != l.params.Project {
		return nil
	}
	if l.stage != launchPlanPending {
		return nil
	}
	if l.replanCancel != nil {
		l.replanCancel()
		l.replanCancel = nil
	}
	if msg.err != nil {
		if l.prev != nil {
			l.plan, l.params = l.prev, l.prevParams
			l.prev = nil
			m.confirmLaunch()
		} else {
			m.dropLaunch()
		}
		m.actionStatus = actionError(msg.err)
		return nil
	}
	if msg.plan == nil {
		// A replan with no plan acts as one with an error: the plan the owner was
		// looking at stays (S190).
		if l.prev != nil {
			l.plan, l.params = l.prev, l.prevParams
			l.prev = nil
			m.confirmLaunch()
		} else {
			m.dropLaunch()
		}
		m.actionStatus = "No run plan returned"
		return nil
	}
	replan := l.prev != nil
	l.plan = msg.plan
	l.prev = nil
	m.actionStatus = ""
	// A replan whose plan still has slivers to carve (the owner's lineup edit
	// chose a local implementer after the check) needs the check that carves
	// them, once; the plan that follows lists them (S359, *proposed*).
	if replan && !(msg.plan.Carve && !l.rechecked) {
		m.confirmLaunch()
		return nil
	}
	l.rechecked = replan
	return m.startLaunchSpecCheck()
}

// startLaunchSpecCheck asks for the spec check of the launch's item with its
// lineup, which carves a local implementer's slivers once the item is Ready.
func (m *Model) startLaunchSpecCheck() tea.Cmd {
	l := m.launch
	l.stage = launchSpecPending
	l.checking = true
	l.checkStarted = m.cfg.Now()
	l.checkProject = l.params.Project
	l.checkItems = []string{l.params.Item}
	l.lineups = lineupsOf([]daemon.RunParams{l.params})
	live, ctx, request, project, item, lineups := m.cfg.Live, l.ctx, l.request, l.params.Project, l.params.Item, l.lineups
	return func() tea.Msg {
		if ctx.Err() != nil {
			return nil
		}
		res, err := live.SpecCheck(ctx, project, []string{item}, lineups)
		return launchSpecMsg{request: request, check: res, err: err}
	}
}

type launchSpecMsg struct {
	request uint64
	check   *daemon.SpecCheckResult
	err     error
}

func (m *Model) applyLaunchSpec(msg launchSpecMsg) tea.Cmd {
	l := m.launch
	if l == nil || l.request != msg.request || l.stage != launchSpecPending || m.view != roadmapView || m.active < 0 || m.projects[m.active].reg.Name != l.params.Project {
		return nil
	}
	l.checking = false
	l.clearPermission()
	m.actionStatus = ""
	if msg.err != nil {
		m.dropLaunch()
		m.actionStatus = actionError(msg.err)
		return nil
	}
	if msg.check == nil {
		m.dropLaunch()
		m.actionStatus = "No spec check returned"
		return nil
	}
	l.answerProject = l.params.Project
	l.ownerNeeded = msg.check.OwnerNeeded
	l.specs = map[string]daemon.SpecItemResult{}
	for _, r := range msg.check.Items {
		l.specs[r.Item] = r
	}
	r := l.specs[l.params.Item]
	if len(r.WaitsOn) > 0 {
		return m.finishLaunchSpec()
	}
	if len(r.Notices) > 0 {
		m.actionStatus = strings.Join(r.Notices, "; ")
	}
	if r.Ready {
		return m.finishLaunchSpec()
	}
	var asks []specAsk
	for i, q := range r.Questions {
		asks = append(asks, specAsk{item: l.params.Item, n: i + 1, of: len(r.Questions), q: q})
	}
	if len(asks) == 0 {
		return m.finishLaunchSpec()
	}
	l.sitting = &specSitting{asks: asks, answers: map[string][]string{}, free: asks[0].freeOnly()}
	l.unsaved = nil
	l.stage = launchSitting
	return nil
}

func (m *Model) finishLaunchSpec() tea.Cmd {
	l := m.launch
	if l.specReady(l.params.Item) {
		if len(l.specs[l.params.Item].Carved) > 0 {
			// The check carved slivers: the plan the owner saw lists none, so plan
			// again and confirm the one that lists them (S359, *proposed*).
			return m.replanLaunch(l.params)
		}
		m.confirmLaunch()
		return nil
	}
	// l starts the whole launch flow again. A failed write means the owner did
	// answer: say the answers were not saved, not that questions remain (S190).
	if strings.Contains(m.actionStatus, "answers recorded in "+l.params.Item) {
		status := l.params.Item + ": answers saved; l starts the launch again"
		m.dropLaunch()
		if m.actionStatus != "" {
			status = m.actionStatus + "; " + status
		}
		m.actionStatus = status
		return nil
	}
	status := heldNote(l.params.Item, l.specs[l.params.Item]) + "; l starts the launch again"
	if len(l.specs[l.params.Item].Findings) > 0 {
		status = heldNote(l.params.Item, l.specs[l.params.Item]) + "; edit Check, then l starts the launch again"
	}
	if l.unsaved[l.params.Item] {
		status = l.params.Item + ": answers not saved; l starts the launch again"
	}
	m.dropLaunch()
	if m.actionStatus != "" {
		status = m.actionStatus + "; " + status
	}
	m.actionStatus = status
	return nil
}

func (m *Model) confirmLaunch() {
	l := m.launch
	l.stage = launchConfirm
	l.rechecked = false
	m.confirm = &runAction{verb: "launch", project: l.params.Project, run: l.params.Item, plan: l.plan, wellSpecified: l.params.WellSpecified, split: l.params.Split, stopAfter: l.params.StopAfter, lineup: l.params.Lineup, budgets: l.params.Budgets}
}

func (m *Model) openLaunchLineup() tea.Cmd {
	l := m.launch
	if l == nil || l.stage != launchConfirm || l.plan == nil {
		return nil
	}
	m.confirm = nil
	l.lineup = newLineupEditor(l.params.Item, l.plan)
	l.stage = launchEdit
	m.actionStatus = ""
	return nil
}

func (m *Model) launchLineupKey(msg tea.KeyPressMsg) tea.Cmd {
	l := m.launch
	m.actionStatus = ""
	switch editLineup(l.lineup, msg) {
	case lineupQuit:
		return tea.Quit
	case lineupDiscard:
		l.lineup = nil
		m.confirmLaunch()
	case lineupSave:
		p, changed, ok := lineupOverrides(l.lineup, l.params)
		if !ok {
			m.actionStatus = "Budget must be a whole number of zero or more"
			return nil
		}
		l.lineup = nil
		if !changed {
			m.confirmLaunch()
			return nil
		}
		return m.replanLaunch(p)
	}
	return nil
}

// replanLaunch asks for a new plan with params p. The plan the owner was looking
// at stays until the new one arrives, and comes back on esc or an error.
func (m *Model) replanLaunch(p daemon.RunParams) tea.Cmd {
	l := m.launch
	l.prev, l.prevParams = l.plan, l.params
	l.params, l.stage = p, launchPlanPending
	// Each replan gets a new request so cancelled replies cannot replace a newer one.
	m.launchRequest++
	l.request = m.launchRequest
	ctx, cancel := context.WithCancel(l.ctx)
	l.replanCancel = cancel
	live, request := m.cfg.Live, l.request
	return func() tea.Msg {
		if ctx.Err() != nil {
			return nil
		}
		plan, err := live.Plan(ctx, p)
		return launchMsg{request: request, plan: plan, err: err}
	}
}

// toggleLaunchSplit flips split on the launch confirm and plans again (S61,
// *proposed*; owner decision 2026-10-28: a toggle in the launch confirm). The
// new plan has the lead and part rows, or none of them; the daemon refuses a part
// override on a run with no split, so it goes when the split goes.
func (m *Model) toggleLaunchSplit() tea.Cmd {
	l := m.launch
	if l == nil || l.stage != launchConfirm || l.plan == nil {
		return nil
	}
	p := l.params
	p.Split = !p.Split
	if _, has := p.Lineup["part"]; has && !p.Split {
		p.Lineup = maps.Clone(p.Lineup)
		delete(p.Lineup, "part")
		if len(p.Lineup) == 0 {
			p.Lineup = nil
		}
	}
	m.confirm = nil
	m.actionStatus = ""
	return m.replanLaunch(p)
}

func (m *Model) launchView(w int) overviewView {
	out := overviewView{sel: -1}
	th, l := m.cfg.Theme, m.launch
	if l.sitting != nil {
		out, _ := m.sittingParts(&l.specState, w, m.specCheckBodyLines(w))
		return out
	}
	if l.stage == launchEdit {
		title := ""
		for _, item := range m.readyLaunchItems() {
			if item.ID == l.params.Item {
				title = item.Title
				break
			}
		}
		return m.editorBody(l.lineup, title, w)
	}
	add := func(text string) {
		for _, line := range wrapText(text, max(w-2, 1)) {
			out.body = append(out.body, indent+line)
		}
	}
	out.body = append(out.body, th.Heading.Render("Ready slices"))
	switch l.stage {
	case launchList:
		items := m.readyLaunchItems()
		cursor := clampCursor(l.cursor, len(items))
		if len(items) == 0 {
			add("No ready slices")
		}
		for i, it := range items {
			title := it.ShortTitle
			if title == "" {
				title = it.Title
			}
			size, effort := it.Fields.Size, "-"
			if size == "" {
				size = "-"
			}
			if it.Fields.Effort != 0 {
				effort = fmt.Sprint(it.Fields.Effort)
			}
			prefix := it.ID + "  "
			fields := fmt.Sprintf("  %s  effort %s", size, effort)
			line := indent + prefix + clip(title, max(w-2-lipgloss.Width(prefix)-lipgloss.Width(fields), 1)) + fields
			if i == cursor {
				out.sel = len(out.body)
				line = th.TabActive.Render(line)
			}
			out.body = append(out.body, line)
		}
	case launchPlanPending:
		add("pending: run.plan")
	case launchSpecPending:
		add(specWaitText([]string{l.params.Item}, m.cfg.Now().Sub(l.checkStarted)))
	case launchConfirm, launchStarting:
		p := l.plan
		add(p.Project.Name + " " + p.Item)
		add("worktree: " + p.Worktree)
		add("branch: " + p.Branch)
		if p.Parent != "" && p.Item != p.Parent {
			add("parent: " + p.Parent)
		}
		// A chain of slivers (S62; S359 carves it for a local implementer): the
		// owner approves all of them at once, so each one is named. They share one
		// wrapped line, so a long chain does not push the roles and the warnings
		// below the pane before the owner scrolls it.
		if len(p.Slivers) > 0 {
			ids := make([]string, len(p.Slivers))
			for i, sliver := range p.Slivers {
				ids[i] = sliver.Item
			}
			add(fmt.Sprintf("slivers: %d, one landing of %s: %s", len(p.Slivers), p.Parent, strings.Join(ids, ", ")))
		}
		warn := func(text string) {
			for _, line := range wrapText(text, max(w-2, 1)) {
				out.body = append(out.body, indent+th.Warn.Render(line))
			}
		}
		check := p.CheckCommand
		if check == "" {
			check = "none"
		}
		add("check: " + check)
		if p.RoundCheckCommand != "" {
			add("round check: " + p.RoundCheckCommand)
		}
		if p.CheckCommand == "" {
			// The daemon refuses the start (adj 191). Say so once, with both
			// fixes, by the check line: a long plan can clip the lines below.
			name := p.Project.Name
			warn("refused: " + name + " has no check command, so only slicer check would run.")
			warn("fix: ork projects set " + engine.ShellWord(name) + " --check CMD")
			warn("start anyway: ork run " + engine.ShellWord(name) + " " + p.Item + " --allow-no-check")
		}
		// S295 (*proposed*): a check that cannot run is said by the check line
		// too, and not again after the roles. S348: so are the missing merge
		// drivers, which a plan with ui and architect rows would clip at 80x24.
		for _, warning := range p.Warnings {
			if byTheCheckLine(warning) {
				warn("warning: " + warning)
			}
		}
		stop := "after landing"
		if p.StopAfter == runrec.StopAfterCommit {
			stop = "after commit (you land it)"
		}
		add("stop: " + stop)
		if p.Split {
			add("split: yes (a lead and parts in one worktree)")
		}
		if l.params.Budgets != nil {
			add(fmt.Sprintf("budgets: %d min, %d tokens", p.Budgets.Minutes, p.Budgets.Tokens))
		}
		for _, role := range []string{"implementer", "part", "reviewer", "ui", "architect", "gate"} {
			if (role == "architect" || role == "ui" || role == "part") && len(p.Lineup[role]) == 0 {
				continue
			}
			// In a split run (S61, *proposed*) the implementer's slot is the lead.
			label := roleLabel(role, p.Split)
			for i, e := range p.Lineup[role] {
				// The second entry of a chain is a fallback, not another part.
				fallback := ""
				if i > 0 {
					fallback = " (fallback)"
				}
				add(fmt.Sprintf("%s: %s %s %s%s", label, e.Vendor, runrec.ModelLabel(e), e.Effort, fallback))
			}
			perm := p.Permissions[role]
			if perm.ReadOnly {
				add("  permissions: read-only")
			} else {
				add("  allowlist: " + strings.Join(perm.Allow, ", "))
			}
		}
		for _, warning := range p.Warnings {
			if warning != engine.NoCheckMessage(p.Project.Name) && !byTheCheckLine(warning) {
				warn("warning: " + warning)
			}
		}
		if p.Note != "" {
			warn("note: " + p.Note)
		}
		out.scrolls, out.scrollTop = true, l.confirmLine
	}
	return out
}

// byTheCheckLine reports whether the launch confirm shows a plan warning by the
// check line, and not after the role rows, where a long plan clips it: a check
// that cannot run (S295) and missing merge drivers (S348).
func byTheCheckLine(warning string) bool {
	return strings.HasPrefix(warning, engine.CheckCannotRunPrefix) || strings.HasPrefix(warning, engine.MissingDriversPrefix)
}
