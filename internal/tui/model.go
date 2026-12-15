// SPDX-License-Identifier: GPL-3.0-or-later

// Package tui is ork's terminal UI: project sidebar, the Overview and the status
// line. It reads state through source.Source and sends owner actions through Live.
package tui

import (
	"context"
	"errors"
	"fmt"
	"os"
	osexec "os/exec"
	"strconv"
	"strings"
	"time"

	"charm.land/bubbles/v2/help"
	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/squalor-xyz/ork/internal/clirun"
	"github.com/squalor-xyz/ork/internal/daemon"
	"github.com/squalor-xyz/ork/internal/ipc"
	"github.com/squalor-xyz/ork/internal/poll"
	"github.com/squalor-xyz/ork/internal/projscan"
	"github.com/squalor-xyz/ork/internal/registry"
	"github.com/squalor-xyz/ork/internal/runrec"
	"github.com/squalor-xyz/ork/internal/slicercli"
	"github.com/squalor-xyz/ork/internal/source"
)

// holdFlag is the flag slicer's default hold_flags holds an item on: the item
// waits for the owner.
const holdFlag = "needs-owner"

// Config is what the Model needs from outside. Everything but Source and
// Projects has a default, and tests replace the clock, the timer and the bell
// so no test sleeps.
type Config struct {
	SlicerBin   string                                      // empty means slicer on PATH
	Exec        func(*osexec.Cmd, tea.ExecCallback) tea.Cmd // default tea.ExecProcess
	Version     string                                      // header version
	BuildID     string                                      // this TUI build
	DaemonBuild string                                      // daemon build reported by daemon.info
	Getwd       func() (string, error)                      // empty Welcome path offer; default os.Getwd
	Scan        func(root string) (projscan.Result, error)  // folder scan for the add checklist; default projscan.Scan
	Source      source.Source
	Projects    []registry.Project
	Now         func() time.Time              // default time.Now
	Schedule    poll.Schedule                 // default poll.DefaultSchedule
	TickEvery   time.Duration                 // how often the schedule is checked; default 1 s
	After       func(d time.Duration) tea.Cmd // a command that sends tickMsg after d; default tea.Tick
	FrameAfter  func(d time.Duration) tea.Cmd // sends frameMsg; default 250 ms tea.Tick
	ASCII       bool                          // use ASCII sparkline glyphs
	Bell        func()                        // rings the terminal bell; default writes BEL to stderr
	Theme       Theme
	Live        Live // the daemon's refresh, focus and notices; nil when there is no daemon
}

// tickMsg asks the Model to check which projects are due.
type tickMsg struct{}

// frameMsg advances only visible live animation, independently of polling.
type frameMsg struct{}

// snapshotMsg is one project's refresh coming back.
type snapshotMsg struct {
	name string
	snap source.Snapshot
}

// projectState is what the Model knows about one project.
type projectState struct {
	reg          registry.Project
	loaded       bool
	snap         source.Snapshot
	open         int  // open adj records, from the last Open call that worked
	held         int  // items held needs-owner, from the last Items call that worked
	hasOpen      bool // Open has had a good reading
	hasHeld      bool // Items has had a good reading
	running      bool
	dirty        bool
	dirtyRefresh bool // the coalesced follow-up must ask the daemon to refresh

	ended         map[string]bool // final run ids seen in earlier good readings
	hasEngineEnds bool
	hasBoardEnds  bool
}

// needs is the sidebar's needs-you number and rank; a muted project has
// neither (S1204; adj 1162).
func (p *projectState) needs() int {
	if p.setup() || p.reg.Muted {
		return 0
	}
	n := p.open + p.held
	linked := map[string]bool{}
	for _, r := range p.snap.EngineRuns {
		if r.RelayRun != "" {
			linked[r.RelayRun] = true
		}
		n += r.FindingNeeds(p.snap.EngineRuns...)
		if r.Section(p.snap.EngineRuns) == source.SectionNeeds {
			n++
		}
	}
	for _, r := range boardLedgers(p.snap) {
		if !linked[r.ID] && ledgerOwnerQuestion(r) != nil {
			n++
		}
	}
	return n
}

// setup reports whether the project is loaded and has no .slicer/ folder.
func (p *projectState) setup() bool { return p.loaded && !p.snap.Unavailable && isSetup(p.snap) }

// isSetup reports whether slicer says the project has no .slicer/ folder: its
// items or runs call failed with that error.
func isSetup(s source.Snapshot) bool { return noSlicerErr(s.Items.Err) || noSlicerErr(s.Runs.Err) }

// noSlicerErr reports whether err is slicer's "no .slicer/ folder" error. slicer
// has no code of its own for it: it is the state code with that message.
func noSlicerErr(err error) bool {
	var te *clirun.ToolError
	return errors.As(err, &te) && te.Code == "state" && strings.HasPrefix(te.Message, "no .slicer/ found")
}

// The two aggregate sidebar entries, above the registry indices. Every index
// below zero shows all projects.
const (
	runningEntry = -2 // the live runs of every project (S110, adj 169)
	needsEntry   = -1
)

// Model is the Bubble Tea model of the whole TUI.
type Model struct {
	daemonBuild string
	removing    projectRemoval
	welcome     welcomeState

	settings        *settingsState // the project settings pane (S251)
	settingsRequest uint64
	cfg             Config
	keys            keyMap
	help            help.Model
	projects        []*projectState
	byName          map[string]*projectState
	poller          *poll.Poller
	active          int // runningEntry, needsEntry, or a registry index
	view            int // the view in the bar: an index into views; 0 is the Overview

	questionsCursor int
	allProjects     bool
	decisionsTab    int
	decisionsCursor int
	decisionPane    *decisionRow
	relayInput      *textField
	decisionInput   *textField
	decisionScroll  int

	roadmapCursor    int
	roadmapLift      struct{ cursor, lines int }
	slicerTuiRestore *slicerTuiSelection
	itemPane         *itemPane
	itemRequest      uint64
	cursor           int // the Overview row under the cursor; drawn clamped to the rows there are
	sidebarHidden    bool
	mouse            bool // the mouse is captured: `M` toggles it, off at every launch (S66, adj 129)
	filtering        bool
	filter           string
	focusing         bool
	showHelp         bool
	helpOffset       int
	pageTop          pagerTop
	expanded         map[string]bool // the Running runs the owner opened, by project and run id (S164)
	staleOpen        bool            // the Running list shows the stale relay ledgers behind its `stale: N` line (S333)
	width            int
	height           int
	treeFrame        int
	frameArmed       bool
	pane             *runPane
	confirm          *runAction
	jumpRun          string
	waves            *wavesState
	wavesRequest     uint64
	waveFlights      map[string]runAction
	launch           *launchState
	launchRequest    uint64
	launchFlights    map[string]launchFlight
	actionFlights    map[string][]runAction
	renderSeq        int // the number of the last run.render ask; never restarts, so a closed pane's answer cannot match a new ask (S147)
	reportSeq        int // the number of the last run.report ask; never restarts, as renderSeq does (S190)
	actionStatus     string
	lastRefresh      time.Time
	drawn            drawnRows // the body window of the last screen, for the page keys
	hits             mouseHits // what the last screen drew for a left click to pick (S66)
	listening        bool      // the daemon's notice feed is being listened to (S13)

	roadmapFollow     *runAction
	roadmapNavigation uint64

	compose        *composeState
	composeRequest uint64

	matrixEdit        *matrixEditState // the form of the role matrix editor (S226)
	matrixEditRequest uint64
	closedRuns        map[uint64]closedMatrixRun // runs whose form esc closed while the run was out, by request

	specDraft        *specDraftState // the draft view of the Roadmap item pane (S179)
	specDraftRequest uint64

	projectsReading  bool
	projectsRevision uint64
}

// New returns a Model that has not fetched anything. Init starts the fetches.
func New(cfg Config) *Model {
	if cfg.SlicerBin == "" {
		cfg.SlicerBin = "slicer"
	}
	if cfg.Exec == nil {
		cfg.Exec = tea.ExecProcess
	}
	if cfg.Scan == nil {
		cfg.Scan = projscan.Scan
	}
	if cfg.Getwd == nil {
		cfg.Getwd = os.Getwd
	}
	if cfg.Now == nil {
		cfg.Now = time.Now
	}
	if cfg.Schedule == (poll.Schedule{}) {
		cfg.Schedule = poll.DefaultSchedule
	}
	if cfg.TickEvery <= 0 {
		cfg.TickEvery = time.Second
	}
	if cfg.After == nil {
		cfg.After = func(d time.Duration) tea.Cmd {
			return tea.Tick(d, func(time.Time) tea.Msg { return tickMsg{} })
		}
	}
	if cfg.FrameAfter == nil {
		cfg.FrameAfter = func(d time.Duration) tea.Cmd { return tea.Tick(d, func(time.Time) tea.Msg { return frameMsg{} }) }
	}
	if cfg.Bell == nil {
		cfg.Bell = func() { fmt.Fprint(os.Stderr, "\a") }
	}
	// The TUI opens on Running (S333, adj 282, ui.start-screen). The sidebar order
	// stays: Running, Needs you, then the projects.
	m := &Model{active: runningEntry, cfg: cfg, keys: newKeyMap(), byName: map[string]*projectState{}}
	m.help = help.Model{
		ShortSeparator: "  ",
		FullSeparator:  "    ",
		Ellipsis:       "...",
		Styles: help.Styles{
			Ellipsis: cfg.Theme.Dim, ShortKey: cfg.Theme.Title, ShortDesc: cfg.Theme.Dim, ShortSeparator: cfg.Theme.Dim,
			FullKey: cfg.Theme.Title, FullDesc: cfg.Theme.Dim, FullSeparator: cfg.Theme.Dim,
		},
		ShowAll: true,
	}
	var names []string
	for _, p := range cfg.Projects {
		ps := &projectState{reg: p}
		m.projects = append(m.projects, ps)
		m.byName[p.Name] = ps
		names = append(names, p.Name)
	}
	m.poller = poll.New(cfg.Schedule, names...)

	return m
}

// Init fetches every project, starts the schedule and tells the daemon which
// project is in view.
func (m *Model) Init() tea.Cmd {
	var discover tea.Cmd
	if reader, ok := m.cfg.Source.(source.UnavailableReader); ok {
		discover = func() tea.Msg {
			groups, err := reader.UnavailableProjects(context.Background())
			return unavailableProjectsMsg{groups: groups, err: err}
		}
	}
	return tea.Batch(m.tick(m.cfg.Now()), discover)
}

type unavailableProjectsMsg struct {
	groups []source.Snapshot
	err    error
}

// focus tells the daemon which project the owner sees, so it reads that one
// every 5 s. It returns nil without a daemon.
func (m *Model) focus() tea.Cmd {
	live := m.cfg.Live
	if live == nil || len(m.projects) == 0 {
		return nil
	}
	names := []string{}
	if m.active >= 0 {
		if !m.projects[m.active].snap.Unavailable {
			names = append(names, m.projects[m.active].reg.Name)
		}
	} else {
		for _, p := range m.projects {
			if p.snap.Unavailable {
				continue
			}
			names = append(names, p.reg.Name)
		}
	}
	m.focusing = true
	return func() tea.Msg {
		return focusMsg{err: live.Focus(context.Background(), names)}
	}
}

// listen waits for the next change notice. It returns noticeMsg when a notice
// comes or the feed fails.
func (m *Model) listen() tea.Cmd {
	live := m.cfg.Live
	return func() tea.Msg {
		name, err := live.Next(context.Background())
		return noticeMsg{project: name, err: err}
	}
}

// tick starts a fetch for every project that is due and schedules the next
// check.
func (m *Model) tick(now time.Time) tea.Cmd {
	var cmds []tea.Cmd
	cmds = append(cmds, m.discoverProjects())
	if m.cfg.Live != nil && !m.listening && !m.focusing {
		cmds = append(cmds, m.focus())
	}
	for _, name := range m.poller.Due(now) {
		if c := m.fetch(name, false); c != nil {
			cmds = append(cmds, c)
		}
	}
	cmds = append(cmds, m.cfg.After(m.cfg.TickEvery))
	cmds = append(cmds, m.pollSpecPermission())
	return tea.Batch(cmds...)
}

// fetch returns the command that reads one project, or nil when a call for it
// is already in flight (dash.refresh: never started twice). With refresh the
// daemon reads the project now before the snapshot is taken.
func (m *Model) fetch(name string, refresh bool) tea.Cmd {
	ps := m.byName[name]
	if ps == nil || ps.snap.Unavailable || !m.poller.Start(name) {
		return nil
	}
	src, reg, live := m.cfg.Source, ps.reg, m.cfg.Live
	return func() tea.Msg {
		ctx := context.Background()
		if refresh && live != nil {
			// A failed refresh shows in the snapshot's parts, so its error is not kept.
			_ = live.Refresh(ctx, reg.Name)
		}
		return snapshotMsg{name: name, snap: src.Snapshot(ctx, reg)}
	}
}

// Update implements tea.Model.
func (m *Model) Update(msg tea.Msg) (model tea.Model, cmd tea.Cmd) {
	defer func() {
		if frame := m.armFrame(); frame != nil {
			cmd = tea.Batch(cmd, frame)
		}
	}()
	switch msg := msg.(type) {
	case unavailableProjectsMsg:
		if msg.err != nil {
			m.actionStatus = "Read unavailable runs: " + actionError(msg.err)
			return m, nil
		}
		for _, group := range msg.groups {
			if !group.Unavailable || m.byName[group.Project.Name] != nil {
				continue
			}
			ps := &projectState{reg: group.Project, loaded: true, snap: group}
			m.projects = append(m.projects, ps)
			m.byName[ps.reg.Name] = ps
		}
		return m, nil
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
		m.clampPaneOffset()
	case frameMsg:
		m.frameArmed = false
		m.treeFrame = (m.treeFrame + 1) % 4
		return m, nil
	case tickMsg:
		return m, m.tick(m.cfg.Now())
	case snapshotMsg:
		cmd := m.apply(msg)
		m.settleRender()
		m.settleReport()
		return m, cmd
	case landCheckMsg:
		m.landCheckArrived(msg)
		return m, nil
	case projectsDiscoveredMsg:
		return m, m.applyProjectsDiscovered(msg)
	case projectRemovedMsg:
		return m, m.applyProjectRemoved(msg)
	case projectAddedMsg:
		return m, m.applyProjectAdded(msg)
	case scanAddedMsg:
		return m, m.applyScanAdded(msg)
	case slicerTuiDoneMsg:
		m.slicerTuiRestore = msg.selection
		if msg.selection != nil {
			msg.selection.atReturn = m.roadmapCursor
			msg.selection.skipOne = m.poller.InFlight(msg.project)
		}
		if ps := m.byName[msg.project]; ps != nil && m.poller.InFlight(msg.project) {
			ps.dirty = true
			ps.dirtyRefresh = true
		}
		m.actionStatus = ""
		if msg.err != nil {
			m.actionStatus = "slicer tui: " + msg.err.Error()
		}
		return m, m.fetch(msg.project, true)
	case newSliceMsg:
		return m, m.applyNew(msg)
	case roadmapEditMsg:
		return m, m.applyRoadmapEdit(msg)
	case noteMsg:
		return m, m.applyNote(msg)
	case itemShowMsg:
		if pane := m.itemPane; pane != nil && m.view == roadmapView && m.active >= 0 &&
			pane.project == msg.project && pane.id == msg.id && pane.request == msg.request &&
			m.projects[m.active].reg.Name == msg.project {
			pane.pending = false
			pane.detail, pane.err = msg.detail, msg.err
			m.clampPaneOffset()
		}
	case matrixMsg:
		if pane := m.itemPane; pane != nil && m.matrixPaneOpen() && m.active >= 0 &&
			pane.project == msg.project && pane.request == msg.request &&
			m.projects[m.active].reg.Name == msg.project {
			pane.pending, pane.reloading = false, false
			pane.matrix, pane.err = msg.result, msg.err
			m.clampPaneOffset()
		}
	case matrixEditMsg:
		return m, m.applyMatrixEdit(msg)
	case settingsMsg:
		m.applySettings(msg)
	case settingsSetupMsg:
		return m, m.applySettingsSetup(msg)
	case specDraftMsg:
		m.applySpecDraft(msg)
	case specApplyMsg:
		return m, m.applySpecApply(msg)
	case wavesMsg:
		return m, m.applyWaves(msg)
	case launchSpecMsg:
		return m, m.applyLaunchSpec(msg)
	case specAnswerMsg:
		if state, done := m.activeSpec(); state != nil && state == msg.state {
			return m, m.applyAnswer(state, done, msg)
		} else if state == nil && msg.err != nil {
			// The sitting is gone (the launch was dropped while the write ran): the
			// answers were still lost, and nothing else says so (S190).
			m.actionStatus = msg.item + ": " + actionError(msg.err)
		}
		return m, nil
	case specPermissionMsg:
		return m, m.applySpecPermission(msg)
	case launchMsg:
		return m, m.applyLaunch(msg)
	case reportMsg:
		m.reportArrived(msg)
		return m, nil
	case renderMsg:
		m.renderArrived(msg)
		return m, nil
	case actionMsg:
		flights := m.actionFlights[msg.action.flightKey()]
		for i, a := range flights {
			if a.verb == msg.action.verb {
				m.actionFlights[msg.action.flightKey()] = append(flights[:i], flights[i+1:]...)
				break
			}
		}
		if len(m.actionFlights[msg.action.flightKey()]) == 0 {
			delete(m.actionFlights, msg.action.flightKey())
		}
		if msg.action.verb == "relay-answer" {
			if msg.err != nil {
				m.actionStatus = actionError(msg.err)
			} else {
				m.actionStatus = msg.message
				if m.pane != nil && m.pane.ledger && m.pane.project == msg.action.project && m.pane.run == msg.action.run {
					m.pane = nil
					m.relayInput = nil
				}
			}
		}
		if msg.action.verb == "decide" {
			if msg.err != nil {
				m.actionStatus = actionError(msg.err)
			} else {
				m.actionStatus = msg.action.doneText()
				if p := m.decisionPane; p != nil && p.project == msg.action.project && p.record.ID == msg.action.adjID {
					m.decisionPane, m.decisionInput = nil, nil
				}
			}
		}
		if msg.action.verb == "approve-wave" {
			// The status names every run of the wave, not the selected row's.
			m.actionStatus = msg.action.waveDoneText(msg.err)
		} else if r, ok := m.actionRow(); ok && msg.action.run != "" && (r.engineID == msg.action.run || (msg.action.verb == "end" && r.ledgerID == msg.action.run)) && r.name == msg.action.project {
			switch {
			case msg.err != nil && msg.action.verb == "end" && isRefused(msg.err):
				m.actionStatus = actionError(msg.err) // the refusal names the run and its state
			case msg.err != nil:
				m.actionStatus = msg.action.named() + ": " + actionError(msg.err)
				if msg.action.verb == "answer" && m.pane != nil {
					m.pane.answered = false
				}
				if msg.action.verb == "fix" && m.pane != nil && m.pane.run == msg.action.run {
					// A failed fix keeps the note for another attempt.
					m.pane.fixing, m.pane.input = true, textField{}
					m.pane.input.insert(msg.action.text)
				}
			case msg.action.verb == "answer":
				m.actionStatus = msg.message
				if m.pane == nil {
					// The owner closed the pane while the call ran.
					m.actionStatus = "answered"
					if msg.message != "" {
						m.actionStatus += "; " + msg.message
					}
					break
				}
				m.pane.input = textField{}
				if msg.action.finding > 0 {
					m.pane.finding = 0
					m.pane.answered = false
					if m.actionStatus == "" {
						m.actionStatus = "answer recorded"
					}
					break
				}
				// A tracking that the run's next state already dropped stays dropped.
				m.pane.answerDone, m.pane.answerNotice = true, msg.message
				m.pane.answerStatus = m.actionStatus // the result replaced the status; tracking writes over it
				m.refreshAnswerStatus()
			case msg.action.verb == "retry" && msg.message != "":
				// The run is not retried yet: say why, not "done" (S274).
				m.actionStatus = msg.action.command() + ": " + msg.message
			default:
				m.actionStatus = msg.action.doneText()
				if msg.message != "" {
					m.actionStatus += "; " + msg.message
				}
			}
		}
		if m.poller.InFlight(msg.action.project) {
			m.byName[msg.action.project].dirty = true
		}
		return m, m.fetch(msg.action.project, true)
	case focusMsg:
		m.focusing = false
		// The feed starts once the daemon has the first focus, and a notice
		// that failed it stopped the feed: a focus that works starts it again.
		if msg.err == nil && !m.listening && m.cfg.Live != nil {
			m.listening = true
			return m, m.listen()
		}
	case noticeMsg:
		if msg.err != nil {
			m.listening = false
			return m, nil
		}
		if ps := m.byName[msg.project]; ps != nil && m.poller.InFlight(msg.project) {
			ps.dirty = true
		}
		return m, tea.Batch(m.fetch(msg.project, false), m.listen())
	case tea.KeyPressMsg:
		return m, m.key(msg)
	case tea.MouseClickMsg:
		// Only the left button acts; the wheel and the other buttons do nothing (S66).
		if mouse := msg.Mouse(); mouse.Button == tea.MouseLeft {
			return m, m.click(mouse.X, mouse.Y)
		}
		return m, nil
	case tea.MouseWheelMsg:
		// The wheel scrolls only the help, one line a notch (S535).
		switch msg.Mouse().Button {
		case tea.MouseWheelDown:
			m.wheelHelp(1)
		case tea.MouseWheelUp:
			m.wheelHelp(-1)
		}
		return m, nil
	case tea.PasteMsg:
		if m.removing.name != "" {
			return m, nil
		}
		if m.welcome.editing || m.registeredProjectCount() == 0 {
			if m.welcome.editing && m.welcome.confirm == "" && !m.welcome.pending && m.welcome.scan == nil {
				m.welcome.field.update(msg)
				m.actionStatus = ""
			}
			return m, nil
		}
		if state, _ := m.activeSpec(); state != nil {
			if s := state.sitting; s.free {
				s.input.update(msg)
			}
			return m, nil
		}
		if e := m.activeLineup(); e != nil {
			if e.custom {
				e.fields[e.focus].update(msg)
			} else if e.row > len(e.roles) && e.row <= len(e.roles)+len(e.budgets) {
				e.budgets[e.row-len(e.roles)-1].update(msg)
			}
			m.actionStatus = ""
			return m, nil
		}
		if n := m.waves; n != nil && m.view == wavesView && n.naming != nil && !n.naming.pending && !n.naming.replace && m.confirm == nil {
			n.naming.field.update(msg)
			return m, nil
		}
		if m.relayInput != nil && m.confirm == nil {
			m.relayInput.update(msg)
			return m, nil
		}
		if m.decisionInput != nil && m.confirm == nil {
			m.decisionInput.update(msg)
			return m, nil
		}
		if m.matrixEdit != nil {
			if !m.matrixEdit.pending && !m.matrixEdit.confirming {
				m.matrixEdit.update(msg)
				m.actionStatus = ""
			}
			return m, nil
		}
		if m.compose != nil {
			if !m.compose.pending {
				m.compose.field().update(msg)
				m.actionStatus = ""
			}
			return m, nil
		}
		if m.confirm == nil && m.pane != nil && m.paneQuestion() && (m.paneAsk() == nil || m.pane.freeText) {
			m.pane.input.update(msg)
			m.actionStatus = ""
		}
	}
	return m, nil
}

// helpWindow is the help body's line count, its window height and the last
// offset a window can start at, with helpOffset held inside that range.
func (m *Model) helpWindow() (total, bodyH, last int) {
	w, h, sideW := m.layoutSize()
	bodyH = max(h-4, 1)
	total = len(m.helpLines(max(w-sideW, 1), bodyH))
	last = windowStart(total-1, total, bodyH)
	m.helpOffset = min(max(m.helpOffset, 0), last)
	return total, bodyH, last
}

// wheelHelp is one mouse-wheel notch over the help: one line, like up and down
// (S535; owner 2026-11-25, ui.help-wheel-step). It acts only with mouse mode on
// (adj 129).
func (m *Model) wheelHelp(step int) {
	if !m.mouse || !m.showHelp {
		return
	}
	_, _, last := m.helpWindow()
	m.helpOffset = min(max(m.helpOffset+step, 0), last)
}

func (m *Model) scrollHelp(msg tea.KeyPressMsg) {
	total, bodyH, last := m.helpWindow()
	hi, _, _ := span(total, m.helpOffset, bodyH)
	step := 1
	if key.Matches(msg, m.keys.PageDown) {
		step = max(hi-m.helpOffset, 1)
	}
	if key.Matches(msg, m.keys.PageUp) {
		// Size the preceding window, whose markers can differ from this one.
		for from := 0; from < m.helpOffset; from++ {
			if end, _, _ := span(total, from, bodyH); end >= m.helpOffset {
				m.helpOffset = from
				return
			}
		}
		return
	}
	if key.Matches(msg, m.keys.RowPrev) {
		step = -step
	}
	m.helpOffset = min(max(m.helpOffset+step, 0), last)
}

func (m *Model) key(msg tea.KeyPressMsg) tea.Cmd {
	if m.showHelp && key.Matches(msg, m.keys.RowNext, m.keys.RowPrev, m.keys.PageDown, m.keys.PageUp) {
		m.scrollHelp(msg)
		return nil
	}
	if m.reportOn() > 0 {
		return m.paneKey(msg)
	}
	if m.welcome.editing || m.welcome.pending || m.welcome.confirm != "" {
		return m.welcomeKey(msg)
	}
	if m.removing.name != "" {
		return m.removeProjectKey(msg)
	}
	if m.settings != nil {
		return m.settingsKey(msg)
	}
	if !m.projectTextEntry() && m.confirm == nil {
		switch msg.String() {
		case "+":
			return m.welcomeKey(msg)
		case "-":
			return m.requestProjectRemoval()
		}
		// M turns mouse capture on and off wherever no text field or confirm bar
		// owns the keys; it stays text in a field (S66, adj 129).
		if key.Matches(msg, m.keys.Mouse) {
			m.mouse = !m.mouse
			return nil
		}
	}
	if key.Matches(msg, m.keys.RowNext, m.keys.RowPrev, m.keys.Next, m.keys.Prev, m.keys.NextView, m.keys.PrevView, m.keys.Jump, m.keys.First, m.keys.Last, m.keys.PageDown, m.keys.PageUp, m.keys.NextGroup, m.keys.PrevGroup, m.keys.Filter, m.keys.Select, m.keys.Close) {
		m.jumpRun = ""
		m.roadmapFollow = nil
		m.roadmapNavigation++
	}
	if m.registeredProjectCount() == 0 && m.pane == nil {
		editing := m.welcome.editing || m.welcome.pending || m.welcome.confirm != ""
		navigation := key.Matches(msg, m.keys.Next, m.keys.Prev, m.keys.Jump, m.keys.Sidebar)
		if len(m.projects) == 0 || editing || (m.active < 0 && !navigation) {
			return m.welcomeKey(msg)
		}
	}
	if m.confirm != nil {
		switch msg.String() {
		case "up", "down":
			if m.confirm.verb == "launch" && m.launch != nil {
				// confirmLine is the window's top line: a screen sets how far
				// it can go, so each press moves the view by one line (S449).
				m.screen()
				delta := 1
				if msg.String() == "up" {
					delta = -1
				}
				m.launch.confirmLine = max(0, min(m.launch.confirmLine+delta, m.launch.confirmMax))
			}
		case "e":
			if m.confirm.verb == "launch" {
				return m.openLaunchLineup()
			}
		case "s":
			if m.confirm.verb == "launch" {
				return m.toggleLaunchSplit()
			}
		case "ctrl+c":
			return tea.Quit
		case "y", "Y":
			a := *m.confirm
			if a.noCheck() {
				// The daemon would refuse (adj 191); the confirm shows the fix.
				m.actionStatus = "Not started: no check command (see the fix above)"
				return nil
			}
			m.confirm = nil
			return m.callAction(a)
		case "n", "N", "enter", "esc":
			cancelled := *m.confirm
			if m.confirm.verb == "launch" {
				m.dropLaunch()
			}
			m.confirm = nil
			m.actionStatus = "Cancelled"
			m.restoreDecisionDraft(cancelled)
		}
		return nil
	}

	if state, done := m.activeSpec(); state != nil {
		return m.sittingKey(state, done, msg)
	}
	if m.waves != nil && m.waves.lineup != nil {
		return m.lineupKey(msg)
	}
	if m.view == wavesView && m.waves != nil && m.waves.pane != nil {
		return m.waveItemKey(msg)
	}
	if m.view == wavesView && m.waves != nil && m.waves.naming != nil {
		return m.nameKey(msg)
	}
	if m.view == wavesView && m.waves != nil && m.waves.list != nil {
		return m.savedListKey(msg)
	}
	if m.relayInput != nil {
		return m.relayKey(msg)
	}
	if m.pane != nil && !m.showHelp && m.relayAnswerable() {
		switch msg.String() {
		case "1", "2", "3", "4", "t":
			return m.relayKey(msg)
		}
	}
	if m.decisionInput != nil {
		return m.decisionKey(msg)
	}
	if m.decisionPane != nil && !m.showHelp && m.decisionAnswerable() {
		switch msg.String() {
		case "1", "2", "3", "4", "t":
			return m.decisionKey(msg)
		}
	}
	if m.matrixEdit != nil {
		return m.matrixEditKey(msg)
	}
	if m.specDraft != nil {
		return m.specDraftKey(msg)
	}
	if m.compose != nil {
		return m.composeKey(msg)
	}
	if m.launch != nil {
		if m.launch.stage == launchEdit {
			return m.launchLineupKey(msg)
		}
		return m.launchKey(msg)
	}

	if m.pane != nil {
		return m.paneKey(msg)
	}

	if m.filtering {
		switch msg.String() {
		case "ctrl+c":
			return tea.Quit
		case "esc":
			m.filtering = false
			m.filter = ""
		case "enter":
			m.filtering = false
		case "backspace":
			r := []rune(m.filter)
			if len(r) > 0 {
				m.filter = string(r[:len(r)-1])
			}
		default:
			if msg.Text != "" {
				m.filter += msg.Text
			}
		}
		return nil
	}
	switch {
	case m.matrixPaneOpen() && !m.showHelp && m.matrixEditOp(msg) != "":
		return m.openMatrixEdit(m.matrixEditOp(msg))
	case m.view == wavesView && !m.showHelp && key.Matches(msg, m.keys.AllProjects):
		if w := m.waves; w != nil {
			rows := w.rows()
			id := ""
			if i := clampCursor(w.cursor, len(rows)); i >= 0 {
				id = rows[i].ID
			}
			w.showAll = !w.showAll
			rows = w.rows()
			w.cursor = clampCursor(len(rows)-1, len(rows))
			if !w.showAll {
				offset := 0
				for _, block := range w.blocks() {
					if block.plan == nil {
						continue
					}
					for _, wave := range block.plan.Waves[:w.visibleWaves(block.plan)] {
						offset += len(wave.Items)
						if len(wave.Items) > 0 {
							w.cursor = offset - 1
						}
					}
					offset += len(block.plan.Unplaced)
				}
			}
			for i, row := range rows {
				if row.ID == id {
					w.cursor = i
					break
				}
			}
		}
		return nil
	case m.view != decisionsView && !m.showHelp && key.Matches(msg, m.keys.TabNext, m.keys.TabPrev):
		// Left and right do nothing here: they belong to the Decisions tabs,
		// the lineup and the text fields. The status says what switches projects.
		m.actionStatus = "[ and ] switch projects"
		return nil
	case m.roadmapPaneOpen() && !m.showHelp && key.Matches(msg, m.keys.RowNext, m.keys.RowPrev, m.keys.PageDown, m.keys.PageUp, m.keys.First, m.keys.Last):
		m.scrollRoadmapPane(msg)
	case key.Matches(msg, m.keys.ScrollDown, m.keys.ScrollUp):
		m.scrollHalf(key.Matches(msg, m.keys.ScrollUp))
	case key.Matches(msg, m.keys.First, m.keys.Last, m.keys.PageDown, m.keys.PageUp, m.keys.NextGroup, m.keys.PrevGroup):
		m.moveRows(msg)
	case m.view == questionsView && key.Matches(msg, m.keys.RowNext, m.keys.RowPrev):
		delta := 1
		if key.Matches(msg, m.keys.RowPrev) {
			delta = -1
		}
		if m.decisionPane != nil {
			m.scrollDecision(delta, false)
		} else {
			n := len(m.selectableQuestions())
			m.questionsCursor = clampCursor(clampCursor(m.questionsCursor, n)+delta, n)
		}
	case m.view == questionsView && key.Matches(msg, m.keys.Select):
		return m.openQuestion()
	case m.view == decisionsView && key.Matches(msg, m.keys.AllProjects):
		m.allProjects = !m.allProjects
		m.decisionsCursor = 0
		m.decisionPane = nil
	case m.view == decisionsView && key.Matches(msg, m.keys.TabNext, m.keys.TabPrev):
		m.decisionsTab = 1 - m.decisionsTab
		m.decisionsCursor = 0
		m.decisionPane = nil
	case m.view == decisionsView && key.Matches(msg, m.keys.RowNext, m.keys.RowPrev):
		delta := 1
		if key.Matches(msg, m.keys.RowPrev) {
			delta = -1
		}
		if m.decisionPane != nil {
			m.scrollDecision(delta, false)
		} else {
			n := len(m.decisionRecords())
			m.decisionsCursor = clampCursor(clampCursor(m.decisionsCursor, n)+delta, n)
		}
	case m.view == decisionsView && key.Matches(msg, m.keys.Select):
		m.openDecision()
	case m.view == 0 && m.active == runningEntry && !m.showHelp && key.Matches(msg, m.keys.Expand):
		m.toggleExpanded()
	case m.view == 0 && m.active == runningEntry && !m.showHelp && key.Matches(msg, m.keys.ExpandAll):
		m.toggleAllExpanded()
	case m.view == wavesView && key.Matches(msg, m.keys.SaveWave):
		return m.openSaveWave()
	case m.view == wavesView && key.Matches(msg, m.keys.SavedWaves):
		return m.openSavedWaves()
	case key.Matches(msg, m.keys.EditLineup):
		return m.openLineup()
	case key.Matches(msg, m.keys.Tick):
		return m.tickWave()
	case key.Matches(msg, m.keys.New):
		return m.openNew()
	case key.Matches(msg, m.keys.OpenSlicerTui):
		return m.openSlicerTui()
	case key.Matches(msg, m.keys.Park):
		return m.requestRoadmapEdit("park")
	case key.Matches(msg, m.keys.MoveDown):
		return m.requestRoadmapEdit("down")
	case key.Matches(msg, m.keys.MoveUp):
		return m.requestRoadmapEdit("up")
	case key.Matches(msg, m.keys.Note):
		return m.openNote()
	case key.Matches(msg, m.keys.Launch):
		if m.view == wavesView {
			return m.confirmWave()
		}
		return m.openLaunch()
	case key.Matches(msg, m.keys.Matrix):
		return m.openMatrix()
	case key.Matches(msg, m.keys.Settings):
		return m.openSettings()
	case key.Matches(msg, m.keys.SpecDraft):
		return m.openSpecDraft()
	case key.Matches(msg, m.keys.Cleanup):
		return m.requestAction("cleanup")
	case key.Matches(msg, m.keys.Approve):
		return m.requestAction("approve")
	case key.Matches(msg, m.keys.ApproveWave):
		return m.requestAction("approve-wave")
	case key.Matches(msg, m.keys.Stop):
		return m.requestAction("stop")
	case key.Matches(msg, m.keys.Retry):
		return m.requestAction("retry")
	case key.Matches(msg, m.keys.Filter):
		m.filtering = true
	case key.Matches(msg, m.keys.Sidebar):
		m.sidebarHidden = !m.sidebarHidden
	case key.Matches(msg, m.keys.Quit):
		return tea.Quit
	case key.Matches(msg, m.keys.Help):
		m.showHelp = !m.showHelp
		if m.showHelp {
			m.helpOffset = 0
		}
	case key.Matches(msg, m.keys.Close):
		m.actionStatus = ""
		m.itemPane = nil
		m.decisionPane = nil
		m.showHelp = false
		m.filter = ""
	case key.Matches(msg, m.keys.Next):
		return m.move(1)
	case key.Matches(msg, m.keys.Prev):
		return m.move(-1)
	case key.Matches(msg, m.keys.NextView):
		return m.moveView(1)
	case key.Matches(msg, m.keys.PrevView):
		return m.moveView(-1)
	case key.Matches(msg, m.keys.RowNext):
		if m.view == wavesView {
			if m.waves != nil {
				m.waves.cursor = clampCursor(m.waves.cursor+1, len(m.waves.rows()))
			}
			return nil
		}
		if m.view == roadmapView {
			if m.itemPane == nil {
				n := len(m.roadmapItems())
				m.roadmapCursor = clampCursor(clampCursor(m.roadmapCursor, n)+1, n)
			}
		} else {
			m.moveRow(1)
		}
	case key.Matches(msg, m.keys.RowPrev):
		if m.view == wavesView {
			if m.waves != nil {
				m.waves.cursor = clampCursor(m.waves.cursor-1, len(m.waves.rows()))
			}
			return nil
		}
		if m.view == roadmapView {
			if m.itemPane == nil {
				n := len(m.roadmapItems())
				if m.launch == nil && n > 0 && clampCursor(m.roadmapCursor, n) == 0 {
					m.liftRoadmap(1)
					return nil
				}
				m.roadmapCursor = clampCursor(clampCursor(m.roadmapCursor, n)-1, n)
			}
		} else {
			m.moveRow(-1)
		}
	case key.Matches(msg, m.keys.Select):
		if m.view == wavesView {
			return m.openWaveItem()
		}
		if m.view == roadmapView {
			return m.openItem()
		}
		if r, ok := m.selectedRow(); ok {
			if r.staleN > 0 && !m.showHelp {
				m.staleOpen = !m.staleOpen // the `stale: N` line of the Running entry (S333)
				return nil
			}
			if (r.engineID != "" || r.ledgerID != "") && !m.showHelp {
				return m.openPane(r)
			}
			return m.switchTo(r.project)
		}
	case key.Matches(msg, m.keys.Jump):
		return m.jump(int(msg.String()[0] - '0'))
	case key.Matches(msg, m.keys.Refresh):
		if m.active >= 0 {
			return m.fetch(m.projects[m.active].reg.Name, true)
		}
		var cmds []tea.Cmd
		for _, p := range m.projects {
			cmds = append(cmds, m.fetch(p.reg.Name, true))
		}
		return tea.Batch(cmds...)
	}
	return nil
}

// rowCursor is the cursor the row keys move in the current view and the number
// of rows it walks. It is nil when an open pane holds the view.
func (m *Model) rowCursor() (*int, int) {
	switch m.view {
	case questionsView:
		return &m.questionsCursor, len(m.selectableQuestions())
	case decisionsView:
		return &m.decisionsCursor, len(m.decisionRecords())
	case wavesView:
		if m.waves == nil {
			return nil, 0
		}
		return &m.waves.cursor, len(m.waves.rows())
	case roadmapView:
		if m.itemPane != nil {
			return nil, 0
		}
		return &m.roadmapCursor, len(m.roadmapItems())
	}
	return &m.cursor, len(m.cursorRows())
}

// groupStarts lists the cursor rows that start a group: on the Overview each
// Needs you group, then the Running, Recent and Ready sections; on the
// Roadmap each run of items with one pass, the first row under its heading; on Waves each wave, then Unplaced.
func (m *Model) groupStarts() []int {
	switch m.view {
	case roadmapView:
		var starts []int
		for _, run := range passRuns(m.roadmapItems()) {
			starts = append(starts, run.start)
		}
		return starts
	case wavesView:
		if m.waves == nil {
			return nil
		}
		return m.waves.groupStarts()
	}
	if m.view != 0 {
		return nil
	}
	var starts []int
	next := 0
	section := func(n int) {
		if n > 0 {
			starts = append(starts, next)
		}
		next += n
	}
	if m.active == runningEntry {
		section(len(m.runningRows()))
		section(len(m.recentRows()))
		return starts
	}
	needs, running := m.rows()
	for i, r := range needs {
		if i == 0 || r.group != needs[i-1].group {
			starts = append(starts, next)
		}
		next++
	}
	section(len(running))
	section(len(m.recentRows()))
	section(len(m.readyRows()))
	return starts
}

// scrollHalf is ctrl+d (ctrl+u when back) in the decision pane of Questions
// and Decisions and in the Roadmap item pane: half of what the pane shows
// (S152). It does nothing elsewhere, with the help open included.
func (m *Model) scrollHalf(back bool) {
	if m.showHelp {
		return
	}
	switch {
	case m.decisionPane != nil && (m.view == questionsView || m.view == decisionsView):
		_, visible := m.decisionPage()
		step := halfPage(visible)
		if back {
			step = -step
		}
		m.scrollDecision(step, false)
	case m.itemPane != nil && m.view == roadmapView:
		step := halfPage(m.itemPane.room)
		if back {
			step = -step
		}
		m.itemPane.offset = max(m.itemPane.offset+step, 0)
	}
}

// moveRows handles the first, last, page and group keys. They move the row
// cursor of the view. On the first Roadmap row, first and page-up reveal the
// Goals above it. With a decision open on Questions or Decisions the page
// keys scroll it, and the others do nothing. With the help open they do
// nothing: the cursor is hidden under it.
func (m *Model) moveRows(msg tea.KeyPressMsg) {
	if m.showHelp {
		return
	}
	if m.decisionPane != nil && (m.view == questionsView || m.view == decisionsView) {
		switch {
		case key.Matches(msg, m.keys.PageDown):
			m.scrollDecision(1, true)
		case key.Matches(msg, m.keys.PageUp):
			m.scrollDecision(-1, true)
		}
		return
	}
	cur, n := m.rowCursor()
	if cur == nil {
		return
	}
	at := clampCursor(*cur, n)
	if at < 0 {
		return
	}
	if m.view == roadmapView && m.itemPane == nil && m.launch == nil && at == 0 {
		m.screen()
		d := m.drawn
		switch {
		case key.Matches(msg, m.keys.PageUp):
			// Size the preceding window with its own scroll markers.
			for from := 0; from < d.lo; from++ {
				if end, _, _ := span(d.total, from, d.n); end >= d.lo {
					m.liftRoadmap(d.lo - from)
					break
				}
			}
			return
		case key.Matches(msg, m.keys.First):
			m.liftRoadmap(d.lo)
			return
		}
	}
	m.roadmapLift = struct{ cursor, lines int }{}
	next := at
	switch {
	case key.Matches(msg, m.keys.First):
		next = 0
	case key.Matches(msg, m.keys.Last):
		next = n - 1
	case key.Matches(msg, m.keys.PageDown):
		next = m.pageDown(at, n)
	case key.Matches(msg, m.keys.PageUp):
		next = m.pageUp(at)
	case key.Matches(msg, m.keys.NextGroup):
		for _, start := range m.groupStarts() {
			if start > at {
				next = start
				break
			}
		}
	case key.Matches(msg, m.keys.PrevGroup):
		for _, start := range m.groupStarts() {
			if start < at {
				next = start
			}
		}
	}
	if cur == &m.cursor && next != at {
		m.actionStatus = ""
	}
	*cur = next
}

// liftRoadmap reveals body lines above the first row without moving its cursor.
func (m *Model) liftRoadmap(step int) {
	m.screen()
	m.roadmapLift.cursor = 0
	m.roadmapLift.lines += min(step, m.drawn.lo)
}

// pagerTop holds the window of a page down: the body line it starts at, kept
// while the cursor stays inside it (S151). A key that moves the cursor out of
// the window drops it, and the window follows the cursor again.
type pagerTop struct {
	view, active, line int
	on                 bool
}

// pageDown is the row a pgdown puts the cursor on. The page keys scroll like
// less ctrl-f: the window starts at the first row below the one on screen, and
// the cursor goes to that row. It draws the screen once, for the rows it shows.
func (m *Model) pageDown(at, n int) int {
	m.screen()
	d := m.drawn
	m.pageTop = pagerTop{}
	if len(d.rows) != n {
		return min(at+1, n-1)
	}
	for row, line := range d.rows {
		if line >= d.hi {
			row = max(row, at)
			m.pageTop = pagerTop{view: m.view, active: m.active, line: d.rows[row], on: true}
			return row
		}
	}
	return n - 1 // every row is on screen: the end
}

// pageUp is the mirror: the cursor goes to the last row above the window, which
// then ends the window.
func (m *Model) pageUp(at int) int {
	m.screen()
	d := m.drawn
	m.pageTop = pagerTop{}
	for row := len(d.rows) - 1; row >= 0; row-- {
		if d.rows[row] < d.lo {
			return min(row, at)
		}
	}
	return 0
}

// switchTo selects registry project i, or an aggregate entry below zero, and
// updates polling.
// It returns the command that tells the daemon which projects are visible.
func (m *Model) switchTo(i int) tea.Cmd {
	n := len(m.projects)
	if n == 0 {
		return nil
	}
	if m.launch == nil || m.launch.stage != launchStarting {
		m.actionStatus = ""
	}
	m.dropLaunch()
	m.compose = nil
	m.matrixEdit = nil
	m.specDraft = nil
	m.pane = nil
	m.active = i
	if !m.viewShown(m.view) {
		m.view = 0 // the Running entry has no Waves, Roadmap or Decisions (S262)
	}
	m.roadmapCursor = 0
	m.roadmapLift = struct{ cursor, lines int }{}
	m.decisionsCursor = 0
	m.questionsCursor = 0
	m.decisionPane = nil
	m.itemPane = nil
	m.cursor = 0
	if i >= 0 {
		m.poller.SetVisible(m.projects[i].reg.Name)
	} else {
		m.poller.SetVisible("")
	}
	return tea.Batch(m.focus(), m.openWaves())
}

// apply stores a returned snapshot. A part whose call failed keeps its last
// good count, so an error neither lowers the badge nor later looks like a
// new need. The bell rings when a part's count rises past an earlier good
// reading of that same part; a part's first good reading is its baseline, so
// needs that were already there before ork could read them do not ring.
// Newly ended runs also ring after their first good reading. A project can
// silence every bell with its registry setting; counts still update.
func (m *Model) apply(msg snapshotMsg) tea.Cmd {
	ps := m.byName[msg.name]
	if ps == nil || ps.snap.Unavailable {
		return nil
	}
	if msg.snap.DaemonBuild != "" {
		m.daemonBuild = msg.snap.DaemonBuild
	}
	now := m.cfg.Now()
	m.poller.Finish(msg.name, now)
	m.lastRefresh = now

	rose := false
	endedRose := false
	if isSetup(msg.snap) {
		// No .slicer/ folder: the project counts for nothing and rings nothing.
		// Its counts reset, so the first reading after a setup is a baseline.
		ps.open, ps.hasOpen, ps.held, ps.hasHeld, ps.running = 0, false, 0, false, false
		ps.ended, ps.hasEngineEnds, ps.hasBoardEnds = nil, false, false
	} else {
		if msg.snap.Open.Err == nil {
			n := len(msg.snap.Open.Value)
			rose = rose || (ps.hasOpen && n > ps.open)
			ps.open, ps.hasOpen = n, true
		}
		if msg.snap.Items.Err == nil {
			n := countHeld(msg.snap.Items.Value)
			rose = rose || (ps.hasHeld && n > ps.held)
			ps.held, ps.hasHeld = n, true
		}
		if ps.ended == nil {
			ps.ended = map[string]bool{}
		}
		linked := map[string]bool{}
		engineActive := false
		// A failed run-store read lists what it could, and that is not the whole
		// list: it rings nothing, records no id and takes no baseline (adj 703).
		engineRead := msg.snap.EngineRunsError == ""
		for _, r := range msg.snap.EngineRuns {
			if r.RelayRun != "" {
				linked[r.RelayRun] = true
			}
			if engineRead && !r.Unavailable && runrec.IsFinal(r.State) {
				id := "engine:" + r.ID
				endedRose = endedRose || (ps.hasEngineEnds && !ps.ended[id])
				ps.ended[id] = true
			}
			if r.Section(msg.snap.EngineRuns) == source.SectionRunning {
				engineActive = true
			}
		}
		ps.hasEngineEnds = ps.hasEngineEnds || engineRead
		if msg.snap.BoardRuns.Err == nil {
			for _, r := range msg.snap.BoardRuns.Value {
				if r.State == "ended" && !linked[r.ID] {
					id := "ledger:" + r.ID
					endedRose = endedRose || (ps.hasBoardEnds && !ps.ended[id])
					ps.ended[id] = true
				}
			}
			ps.hasBoardEnds = true
		}
		if msg.snap.Runs.Err == nil {
			ps.running = engineActive
			for _, r := range msg.snap.Runs.Value {
				if !linked[r.ID] && ledgerOwnerQuestion(r) == nil {
					ps.running = true
				}
			}
		} else if engineActive {
			ps.running = true
		}

	}
	if follow := m.roadmapFollow; follow != nil && follow.project == msg.name && msg.snap.Items.Err == nil && !sameRoadmapOrder(ps.snap.Items.Value, msg.snap.Items.Value) {
		if m.view == roadmapView && m.active >= 0 && m.projects[m.active].reg.Name == msg.name {
			for i, it := range msg.snap.Items.Value {
				if it.ID == follow.item {
					m.roadmapCursor = i
					break
				}
			}
		}
		m.roadmapFollow = nil
	}
	ps.loaded = true
	ps.snap = msg.snap
	m.restoreSlicerTuiCursor(msg.name)
	if m.pane != nil && m.pane.project == msg.name {
		m.refreshAnswerStatus()
		m.followNewestRun(msg.name)
	}
	m.selectJumpRun()
	m.pruneExpanded()
	var cmds []tea.Cmd
	if m.pane != nil && m.pane.project == msg.name {
		cmds = append(cmds, m.fetchLandCheck())
	}
	if ps.dirty {
		ps.dirty = false
		refresh := ps.dirtyRefresh
		ps.dirtyRefresh = false
		cmds = append(cmds, m.fetch(msg.name, refresh))
	}
	if (rose || endedRose) && ps.reg.BellOn() {
		bell := m.cfg.Bell
		cmds = append(cmds, func() tea.Msg { bell(); return nil })
	}
	return tea.Batch(cmds...)
}

func countHeld(items []slicercli.Item) int {
	n := 0
	for _, it := range items {
		if isHeld(it) {
			n++
		}
	}
	return n
}

func isHeld(it slicercli.Item) bool {
	for _, f := range it.Fields.Flags {
		if f == holdFlag {
			return true
		}
	}
	return false
}

// navigation lists registry indices in stable priority order, with the
// Running entry and Needs you first.
func (m *Model) navigation() []int {
	out := []int{runningEntry, needsEntry}
	for group := 0; group < 3; group++ {
		for i, p := range m.projects {
			rank := 2
			if p.needs() > 0 {
				rank = 0
			} else if p.running {
				rank = 1
			}
			if rank == group && (i == m.active || strings.Contains(strings.ToLower(p.reg.Name), strings.ToLower(m.filter))) {
				out = append(out, i)
			}
		}
	}
	return out
}

// numberedProjects lists the registry indices of the first nine project rows in
// the order the sidebar draws them. The sidebar numbers them 1 to 9 and the
// number keys select them (S85).
func (m *Model) numberedProjects() []int {
	var out []int
	for _, idx := range m.navigation() {
		if idx >= 0 && len(out) < 9 {
			out = append(out, idx)
		}
	}
	return out
}

// jump handles a number key: 0 selects Needs you, 1-9 the project the sidebar
// shows with that number. A number with no project does nothing.
func (m *Model) jump(n int) tea.Cmd {
	if n == 0 {
		return m.switchTo(needsEntry)
	}
	if projects := m.numberedProjects(); n <= len(projects) {
		return m.switchTo(projects[n-1])
	}
	return nil
}

func (m *Model) move(delta int) tea.Cmd {
	nav := m.navigation()
	pos := 0
	for i, n := range nav {
		if n == m.active {
			pos = i
			break
		}
	}
	return m.switchTo(nav[(pos+delta+len(nav))%len(nav)])
}

// moveView steps to the next view the entry shows in direction delta and wraps
// around. With no other view shown it does nothing (ui.view-list).
func (m *Model) moveView(delta int) tea.Cmd {
	n := len(views)
	for step := 1; step < n; step++ {
		i := ((m.view+delta*step)%n + n) % n
		if m.viewShown(i) {
			return m.showView(i)
		}
	}
	return nil
}

// showView selects view i, which the entry shows: what tab does, and what a
// click on the view's tab does (S66).
func (m *Model) showView(i int) tea.Cmd {
	if m.launch != nil && m.launch.stage != launchStarting {
		m.actionStatus = ""
	}
	m.dropLaunch()
	m.compose = nil
	m.matrixEdit = nil
	m.specDraft = nil
	m.view = i
	m.roadmapCursor = 0
	m.roadmapLift = struct{ cursor, lines int }{}
	m.decisionsCursor = 0
	m.questionsCursor = 0
	m.pane = nil
	m.decisionPane = nil
	m.itemPane = nil
	return m.openWaves()
}

// mouseReady reports whether a click may act: the keys of the main screen are
// in charge, as they are not while a confirm bar, the help, a pane, a text field
// or a sitting holds them (ui.confirm, adj 98). The key switch reads the same
// states in the same order.
func (m *Model) mouseReady() bool {
	if !m.mouse || m.showHelp || m.confirm != nil || m.removing.name != "" || m.settings != nil || m.reportOn() > 0 || m.pane != nil {
		return false
	}
	if m.welcome.editing || m.welcome.pending || m.welcome.confirm != "" || m.registeredProjectCount() == 0 {
		return false
	}
	if m.projectTextEntry() || m.specDraft != nil {
		return false
	}
	if w := m.waves; w != nil {
		if w.lineup != nil || w.sitting != nil || (m.view == wavesView && (w.pane != nil || w.naming != nil || w.list != nil)) {
			return false
		}
	}
	return true
}

// click is a left click at screen cell (x, y), with the effect of the key that
// does the same (S66): a view tab is tab, a sidebar entry its number key or ],
// and a row of the Overview, the Running entry or the Roadmap is the cursor
// moved to it. A click on anything else does nothing.
func (m *Model) click(x, y int) tea.Cmd {
	if !m.mouseReady() {
		return nil
	}
	m.screen() // the cells of the screen as it is now
	h := m.hits
	navigate := func() {
		m.jumpRun = ""
		m.roadmapFollow = nil
		m.roadmapNavigation++
	}
	switch {
	case y == 0:
		for _, t := range h.tabs {
			if x >= t.x0 && x < t.x1 && t.view != m.view {
				navigate()
				return m.showView(t.view)
			}
		}
	case x < h.sideW:
		for _, s := range h.side {
			if s.y == y {
				navigate()
				return m.switchTo(s.entry)
			}
		}
	default:
		if w, _, _ := m.termSize(); x >= w || (m.view != 0 && m.view != roadmapView) {
			return nil
		}
		cur, n := m.rowCursor()
		if cur == nil || n != h.rowCount {
			return nil
		}
		for _, r := range h.rows {
			if y >= r.y0 && y <= r.y1 {
				navigate()
				if cur == &m.cursor && r.row != clampCursor(*cur, n) {
					m.actionStatus = ""
				}
				*cur = r.row
				return nil
			}
		}
	}
	return nil
}

// runAction retains the exact target while a confirmation is on screen.
type runAction struct {
	adjID                    int
	question                 string
	option, adjTitle         string
	adjRecommended           bool
	stopAfter                string
	findingTitle             string
	scores                   *runrec.FindingScores
	verb, run, project, text string
	other, position          string // move: the neighbouring item and before/after
	item                     string // file: the slice the finding came from
	finding                  int    // file: the one-based finding
	check                    int    // check: the one-based human check
	state                    string // check: ticked, later or "" for open
	adj                      bool
	noAdj                    bool // answer: ctrl+a turned adj filing off for this pane (S355)
	by                       string
	cleanupCommand           string
	worktreeGone             bool // cleanup: the daemon skips git worktree remove, so the confirm omits it (S153)
	items                    []daemon.RunParams
	held                     []string // wave: notes for ticked items left out of the launch
	lineup                   map[string][]runrec.LineupEntry
	budgets                  *registry.Budgets
	plan                     *daemon.RunPlan
	wellSpecified, split     bool
	push                     bool                      // approve: the project's push setting is on
	outcome                  string                    // approve: "committed", "landed", "fix round", or ""
	rebuild                  bool                      // landed self-host run: the refreshed build is behind main
	wave                     string                    // approve-wave: the wave id (S222, *proposed*)
	waveItems                []string                  // approve-wave: the waiting runs' items in start order
	waveCommit               []bool                    // approve-wave: for each waiting run, whether it stops after its commit (committed, not landed)
	waveResult               *daemon.WaveApproveResult // approve-wave: what the call did
}

// cleanupCommand is the git commands of the cleanup key that will run, one per
// line (git.cleanup-key, adj 152). The daemon skips git worktree remove when
// the worktree is gone, so the command then leaves it out (S153).
func cleanupCommand(project, worktree, branch string, worktreeGone bool) string {
	path := shellQuote(project)
	branchStep := "git -C " + path + " branch -d " + shellQuote(branch)
	if worktreeGone {
		return branchStep
	}
	return "git -C " + path + " worktree remove " + shellQuote(worktree) + "\n" + branchStep
}

// cleanupQuestion asks about the steps that will run.
func (a runAction) cleanupQuestion() string {
	if a.worktreeGone {
		return "Remove branch? [y/N] (Enter is No)"
	}
	return "Remove worktree and branch? [y/N] (Enter is No)"
}

// named is how the status line calls the action. The cleanup is named by its
// item (S63, not the run id): its git commands are the confirm's, and the
// status must not echo steps that may not have run (S153).
func (a runAction) named() string {
	if a.verb == "cleanup" {
		return "cleanup " + a.cleanupItem()
	}
	if a.verb == "end" {
		return "end ledger run " + a.run
	}
	return a.command()
}

// cleanupItem is the slice a cleanup acts on; the run id stands in when the
// row carried none.
func (a runAction) cleanupItem() string {
	if a.item != "" {
		return a.item
	}
	return a.run
}

func (a runAction) command() string {
	switch a.verb {
	case "park", "unpark":
		return "slicer " + a.verb + " " + a.item
	case "move":
		return "slicer move " + a.item + " --" + a.position + " " + a.other
	}
	if a.verb == "decide" {
		flag, value := "--option", a.option
		if value == "" {
			flag, value = "--text", a.text
		}
		return fmt.Sprintf("ork adj answer %s %d %s %s", a.project, a.adjID, flag, strconv.Quote(value))
	}
	if a.verb == "cleanup" {
		return a.cleanupCommand
	}
	if a.verb == "approve-wave" {
		return "ork approve " + a.wave
	}
	if a.verb == "wave" {
		cmd := "ork wave start " + a.project
		for _, p := range a.items {
			cmd += " " + p.Item
		}
		return cmd
	}
	if a.verb == "launch" {
		return "ork run " + a.project + " " + a.run
	}
	if a.verb == "end" {
		return ledgerEndCommand(a.run)
	}
	if a.verb == "answer" && a.finding > 0 {
		return "Record answer to " + strconv.Quote(a.findingTitle) + ": " + a.text
	}
	if a.verb == "file" {
		return "slicer add " + shellQuote(a.text) + " --discovered-from " + a.item
	}
	// The approval card's actions have no ork command (S118): the status line
	// names them in words (card.go).
	if a.verb == "fix" {
		return "fix note"
	}
	if a.verb == "check" {
		return fmt.Sprintf("mark of check %d", a.check)
	}
	cmd := "ork " + a.verb + " " + a.run
	if a.verb == "answer" {
		cmd += " " + shellQuote(a.text)
	}
	return cmd
}

func (a runAction) noCheck() bool {
	return (a.verb == "launch" || a.verb == "wave") && a.plan != nil && a.plan.CheckCommand == ""
}

// prompt keeps the cleanup and approve questions separate from the command.
func (a runAction) prompt() string {
	if a.verb == "cleanup" {
		return a.command() + "\n" + a.cleanupQuestion()
	}
	if a.verb == "approve" || a.verb == "approve-wave" || a.verb == "file" || a.verb == "end" || a.verb == "decide" || a.verb == "relay-answer" {
		return a.promptWidth(0)
	}
	if a.noCheck() {
		// The daemon would refuse the start (adj 191): offer no y.
		if a.verb == "wave" {
			return "ork wave start: refused (n or esc closes)"
		}
		return a.command() + ": refused (n or esc closes)"
	}
	prompt := a.command() + "? [y/N] (Enter is No)"
	if len(a.held) > 0 {
		// Outside the command: ork does not run it with these items.
		prompt += "  " + strings.Join(a.held, "; ")
	}
	return prompt
}

// promptWidth is the prompt for a pane w columns wide (0: no limit). The
// approve prompt reads like the cleanup one: the command, then the question
// naming the landing, the push when the project pushes, and the cleanup the
// approval confirms (S119, adj 162, adj 152). The keys `[y/N] (Enter is No)`
// stay whole: they go on their own line when question and keys do not fit one.
func (a runAction) promptWidth(w int) string {
	if a.verb == "decide" || a.verb == "relay-answer" {
		label := a.option
		if label == "" {
			label = a.text
		}
		picked := strconv.Quote(label)
		if a.adjRecommended {
			picked += " (recommended)"
		}
		question := fmt.Sprintf("Decide #%d (%s) as %s in adj as %s?", a.adjID, a.adjTitle, picked, a.by)
		if a.verb == "relay-answer" {
			target := "in the ledger"
			if a.adjID > 0 {
				target += fmt.Sprintf(" and adj #%d", a.adjID)
			}
			question = fmt.Sprintf("Answer #%s (%s) on %s as %s %s as %s?", a.question, a.adjTitle, a.run, picked, target, a.by)
		}
		const keys = "[y/N] (Enter is No)"
		if w > 0 && lipgloss.Width(question+" "+keys) > w {
			return question + "\n" + keys
		}
		return question + " " + keys
	}

	if a.verb == "file" {
		note := "ork adds a Why section from the finding."
		if a.scores != nil {
			note += " Then slicer set applies proposed importance, urgency and effort."
		}
		question := "File this finding as a slice?"
		const keys = "[y/N] (Enter is No)"
		if w > 0 && lipgloss.Width(question+" "+keys) > w {
			return a.command() + "\n" + note + "\n" + question + "\n" + keys
		}
		return a.command() + "\n" + note + "\n" + question + " " + keys
	}
	if a.verb == "end" {
		const question = "End this run as stopped and fail its unfinished steps?"
		const keys = "[y/N] (Enter is No)"
		if w > 0 && lipgloss.Width(question+" "+keys) > w {
			return a.command() + "\n" + question + "\n" + keys
		}
		return a.command() + "\n" + question + " " + keys
	}
	if a.verb == "approve-wave" {
		// The command, what each approval does (S119, adj 162, adj 152) and where
		// the call stops, then the question naming the runs in start order. The
		// keys stay whole, as for one run.
		note, question := a.waveQuestion()
		const keys = "[y/N] (Enter is No)"
		lines := []string{a.command()}
		if w > 0 {
			lines = append(lines, wrapText(note, w)...)
		} else {
			lines = append(lines, note)
		}
		if w > 0 && lipgloss.Width(question+" "+keys) > w {
			return strings.Join(append(append(lines, wrapText(question, w)...), keys), "\n")
		}
		return strings.Join(append(lines, question+" "+keys), "\n")
	}
	if a.verb != "approve" {
		return a.prompt()
	}
	question := "Land " + a.item + ", then remove its worktree and branch?"
	if a.push {
		question = "Land and push " + a.item + ", then remove its worktree and branch?"
	}
	if a.stopAfter == runrec.StopAfterCommit {
		question = "Commit " + a.item + " on its branch?"
	}
	if a.item == "" {
		question = "Approve run " + a.run + "?"
	}
	const keys = "[y/N] (Enter is No)"
	if w > 0 && lipgloss.Width(question+" "+keys) > w {
		return a.command() + "\n" + question + "\n" + keys
	}
	return a.command() + "\n" + question + " " + keys
}

// cleanupConfirmLines caps long commands separately so both command starts
// and the default-no question remain visible while the body keeps three lines.
func (a runAction) cleanupConfirmLines(width, limit int) []string {
	limit = max(limit, 3)
	commands := strings.Split(a.command(), "\n")
	var lines []string
	for i, command := range commands {
		wrapped := wrapText(command, width)
		budget := (limit - 1) / 2
		if i == 0 {
			budget += (limit - 1) % 2
		}
		if len(wrapped) > budget {
			wrapped = wrapped[:budget]
			wrapped[budget-1] = clip(wrapped[budget-1]+"...", width)
		}
		lines = append(lines, wrapped...)
	}
	return append(lines, a.cleanupQuestion())
}

type actionMsg struct {
	message string
	action  runAction
	err     error
}

// actionRefusal is why the row refuses verb: the status line text, or "" when
// the refusal is silent. It reports refused false when the row takes the key. The
// keys refuse by it and the hint line (hintBindings) lists a key only when it
// does not, so the two cannot disagree.
func (m *Model) actionRefusal(verb string, r ovRow, ok bool) (status string, refused bool) {
	if !ok || r.engineID == "" {
		return "No engine run on this row; no actions", true
	}
	if r.unavailable {
		return source.RemovedProjectHelp(r.name), true
	}
	if r.ready && verb != "cleanup" {
		return "Ready rows have no run actions; c cleans up a merged row", true
	}
	if r.ready && verb == "cleanup" {
		switch {
		case r.branch == "":
			return "cleanup needs a merged branch; branch unknown", true
		case !r.mergeKnown:
			return "cleanup needs a merged branch; merge state unknown", true
		case !r.merged:
			return "cleanup needs a merged branch; this one is unmerged", true
		case r.worktree == "":
			return "cleanup needs a worktree; worktree unknown", true
		}
	}
	if verb == "cleanup" && (!r.ready || !r.merged || r.branch == "" || r.worktree == "") {
		return "", true
	}
	for _, a := range m.actionFlights[r.engineID] {
		// Stop can interrupt an approve or retry, but a second stop waits.
		if verb != "stop" || a.verb == "stop" {
			if a.verb == "cleanup" {
				// One wording for the pending state, first press or second.
				return a.pendingText(), true
			}
			return a.command() + " is pending", true
		}
	}
	if verb == "stop" && r.state == "stopped" {
		return "run is already stopped; dismiss removes its worktree:\nork dismiss " + r.engineID, true
	}
	if verb == "approve" {
		// A wave approval in flight is about to approve this run too (S222).
		if why := m.waveCallPending(r); why != "" {
			return why, true
		}
	}
	if verb == "approve-wave" {
		return m.waveApproveRefusal(r)
	}
	if verb == "approve" && r.state != "awaiting-approval" {
		return "approve needs " + stateWord("awaiting-approval") + "; run is " + stateWord(r.state), true
	}
	if verb == "approve" {
		if why := m.approvalBlock(r.name, r.engineID, m.pane != nil); why != "" {
			return why, true
		}
	}
	if r.resumeWaiting && (verb == "retry" || verb == "answer") {
		// The owner has acted; the run starts when a slot frees (S274). The text
		// names the key and not "ork stop RUN", so it fits one line at 80 columns
		// whatever the run id (S449; owner, 2026-11-20).
		return "resume queued; x stops it", true
	}
	if verb == "retry" {
		if r.state != "paused" {
			return "retry needs paused; run is " + r.state, true
		}
		if r.pending == "question" {
			return "answer with: ork answer " + r.engineID + " TEXT", true
		}
	}
	if verb == "answer" && (m.pane == nil || m.pane.finding == 0) && r.pending != "permission" && (r.state != "paused" || r.pending != "question") {
		return "", true
	}
	return "", false
}

func (m *Model) requestAction(verb string) tea.Cmd {
	if m.showHelp || m.view == roadmapView || m.view == wavesView || m.view == decisionsView || (m.view == questionsView && m.pane == nil) {
		return nil
	}
	r, ok := m.actionRow()
	if status, refused := m.actionRefusal(verb, r, ok); refused {
		if status != "" {
			m.actionStatus = status
		}
		return nil
	}
	if verb == "answer" && strings.TrimSpace(m.pane.input.Value()) == "" {
		m.actionStatus = "Answer must not be empty"
		return nil
	}
	if m.cfg.Live == nil {
		m.actionStatus = "No daemon connection; action unavailable"
		return nil
	}
	a := runAction{verb: verb, run: r.engineID, project: r.name}
	if verb == "cleanup" {
		a.worktreeGone = r.worktreeGone
		a.item = r.id
		a.cleanupCommand = cleanupCommand(m.projects[r.project].reg.Path, r.worktree, r.branch, r.worktreeGone)
	}
	if verb == "answer" {
		a.text = m.pane.input.Value()
		a.finding = m.pane.finding
		if f := m.paneOwner(); a.finding > 0 && f != nil {
			a.findingTitle = f.Title
		}
		_, reason := m.paneAdjKey()
		// A run question asks the daemon for no filing flag: it files by default
		// when an owner is known, and ctrl+a sends no_adj (S355, adj 524, adj 525).
		// A finding answer still asks for its filing.
		if a.finding > 0 {
			a.adj = m.pane.findingAdj && reason == ""
		} else {
			a.noAdj = !m.pane.adj && reason == ""
		}
		a.by = os.Getenv("ADJ_DECIDED_BY")
	}
	if verb == "approve" {
		// The prompt and the status line name the slice the approval lands.
		a.push = m.projects[r.project].reg.Push
		for _, run := range m.projects[r.project].snap.EngineRuns {
			if run.ID == r.engineID {
				a.item, a.stopAfter = run.Item, run.StopAfter
			}
		}
	}
	if verb == "approve-wave" {
		// The call approves and lands several runs: it always asks first, in the
		// pane as on a row, and names the runs in start order (S222).
		m.fillWave(&a, r)
	}
	if verb == "approve" && m.pane == nil {
		// On an Overview row approval asks first: it lands the slice and
		// cleans up (S119, adj 162). The approval card's own key stays one key.
		m.actionStatus = ""
		m.confirm = &a
		return nil
	}
	if verb == "approve" || (verb == "answer" && (m.paneAsk() == nil || m.pane.freeText)) {
		return m.callAction(a)
	}
	m.actionStatus = ""
	m.confirm = &a
	return nil
}

func (m *Model) callAction(a runAction) tea.Cmd {
	if a.verb == "park" || a.verb == "unpark" || a.verb == "move" {
		return m.startRoadmapEdit(a)
	}
	if a.verb == "wave" {
		return m.startWave(a)
	}
	if a.verb == "launch" {
		return m.startLaunch(a)
	}
	live := m.cfg.Live
	src := m.cfg.Source
	project := registry.Project{Name: a.project}
	if p := m.byName[a.project]; p != nil {
		project = p.reg
	}
	if m.actionFlights == nil {
		m.actionFlights = make(map[string][]runAction)
	}
	m.actionFlights[a.flightKey()] = append(m.actionFlights[a.flightKey()], a)
	m.actionStatus = a.pendingText()
	if a.verb == "fix" && m.pane != nil {
		m.pane.fixing, m.pane.input = false, textField{}
	}
	if a.verb == "answer" && a.finding == 0 && m.pane != nil {
		// The call blocks until the run rests, so follow the snapshots meanwhile.
		m.pane.answered, m.pane.answerDone = true, false
		m.pane.answerState, m.pane.answerNotice = "", ""
		m.pane.answerStatus = m.actionStatus
		m.pane.answerWait, m.pane.answerKey = m.paneRunQuestion()
		m.pane.answerPermission = m.panePermission()
		m.refreshAnswerStatus()
	}
	return func() tea.Msg {
		var err error
		var message string
		switch a.verb {
		case "relay-answer":
			if answerer, ok := live.(relayAnswerer); ok {
				message, err = answerer.RelayAnswer(context.Background(), daemon.RelayAnswerParams{Adj: a.adjID, Project: a.project, Run: a.run, Question: a.question, Option: a.option, Text: a.text, By: a.by, Via: "tui"})
			} else {
				err = errors.New("this daemon connection cannot answer ledger questions")
			}
		case "decide":
			if answerer, ok := live.(adjAnswerer); ok {
				message, err = answerer.AdjAnswer(context.Background(), daemon.AdjAnswerParams{Project: a.project, ID: a.adjID, Option: a.option, Text: a.text, By: a.by, Via: "tui"})
			} else {
				err = errors.New("this daemon connection cannot answer in adj")
			}
		case "cleanup":
			err = live.Cleanup(context.Background(), a.run)
		case "approve":
			if ap, ok := live.(approver); ok {
				var rec runrec.Record
				rec, err = ap.ApproveRecord(context.Background(), a.run)
				a.outcome = approveOutcome(rec)
				if err == nil && a.outcome == "landed" && src != nil {
					// Landing moved main. The pre-approval snapshot may still
					// say the daemon is current, so read the post-landing build.
					snap := src.Snapshot(context.Background(), project)
					// A project that rebuilds its own daemon (adj 464, adj 469) needs no
					// manual restart hint.
					a.rebuild = snap.SelfHost && snap.BehindMain && snap.Project.BuildCommand != "" && !snap.Project.AutoRebuild
				}
			} else {
				err = live.Approve(context.Background(), a.run)
			}
		case "approve-wave":
			if wa, ok := live.(waveApprover); ok {
				var result daemon.WaveApproveResult
				result, err = wa.WaveApprove(context.Background(), a.wave)
				a.waveResult = &result
			} else {
				err = errors.New("this daemon connection cannot approve a wave")
			}
		case "end":
			err = endLedger(live, a)
		case "stop":
			err = live.Stop(context.Background(), a.run)
		case "retry":
			if r, ok := live.(retrier); ok {
				message, err = r.RetryAction(context.Background(), a.run)
			} else {
				err = live.Retry(context.Background(), a.run)
			}
		case "fix", "check":
			actor, ok := live.(cardActor)
			switch {
			case !ok:
				err = errors.New("this daemon connection cannot act on the approval card")
			case a.verb == "fix":
				err = actor.Fix(context.Background(), a.run, a.text)
			default:
				err = actor.MarkCheck(context.Background(), a.run, a.check, a.state)
			}
		case "file":
			if filer, ok := live.(laterFiler); ok {
				message, err = filer.FileLater(context.Background(), a.run, a.finding)
			} else {
				err = errors.New("this daemon connection cannot file slices")
			}
		case "answer":
			message, err = live.AnswerAction(context.Background(), daemon.RunAction{Run: a.run, Text: a.text, Adj: a.adj, NoAdj: a.noAdj, By: a.by, Finding: a.finding})
		}
		return actionMsg{action: a, err: err, message: message}
	}
}

// isRefused reports whether the daemon refused the action with its own reason.
func isRefused(err error) bool {
	var wire *ipc.Error
	return errors.As(err, &wire) && wire.Code == daemon.CodeRefused
}

func viewerError(err error) string {
	var wire *ipc.Error
	if errors.As(err, &wire) && wire.Code == daemon.CodeNotFound {
		return wire.Message
	}
	return actionError(err)
}

func actionError(err error) string {
	var wire *ipc.Error
	if errors.As(err, &wire) {
		if wire.Code == daemon.CodeRefused {
			return wire.Message // the refusal is the text; the status line names the verb
		}
		// Some messages lead with the code in words ("bad params: ..."): say it once.
		return wire.Code + ": " + strings.TrimPrefix(wire.Message, strings.ReplaceAll(wire.Code, "_", " ")+": ")
	}
	return err.Error()
}

// registeredProjectCount excludes display-only removed-project groups.
func (m *Model) registeredProjectCount() int {
	count := 0
	for _, p := range m.projects {
		if !p.snap.Unavailable {
			count++
		}
	}
	return count
}
