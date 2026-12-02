// SPDX-License-Identifier: GPL-3.0-or-later

package tui

import (
	"fmt"
	"strconv"
	"strings"

	"charm.land/bubbles/v2/key"
)

// keyMap is every key the TUI answers. It also feeds the help view.
type keyMap struct {
	AllProjects   key.Binding
	OpenSlicerTui key.Binding

	Remove     key.Binding
	Add        key.Binding
	Cleanup    key.Binding
	EditLineup key.Binding
	Split      key.Binding // the launch confirm's split toggle (S61, *proposed*)
	Tick       key.Binding
	Expand     key.Binding
	ExpandAll  key.Binding
	New        key.Binding
	Park       key.Binding
	MoveDown   key.Binding
	MoveUp     key.Binding
	Note       key.Binding
	Launch     key.Binding
	SaveWave   key.Binding
	SavedWaves key.Binding
	Matrix     key.Binding
	// Settings opens the project settings pane (S251, owner decision
	// 2026-11-25, ui.settings-pane-key: S), and SettingsSetup opens its setup
	// step chooser.
	Settings      key.Binding
	SettingsSetup key.Binding
	Approve       key.Binding
	// ApproveWave approves every waiting run of the selected run's wave, in
	// start order (S222, *proposed*; owner decision 2026-11-07, AW-Q4: A). It is
	// the same key as AllProjects, which acts only on Decisions and Waves.
	ApproveWave key.Binding
	Stop        key.Binding
	Retry       key.Binding
	FileSlice   key.Binding
	Owner       key.Binding
	Fix         key.Binding
	MarkCheck   key.Binding
	Report      key.Binding
	Renders     key.Binding
	Next        key.Binding
	Prev        key.Binding
	TabNext     key.Binding
	TabPrev     key.Binding
	NextView    key.Binding
	PrevView    key.Binding
	Jump        key.Binding
	RowNext     key.Binding
	RowPrev     key.Binding
	First       key.Binding
	Last        key.Binding
	PageDown    key.Binding
	PageUp      key.Binding
	ScrollDown  key.Binding
	ScrollUp    key.Binding
	NextGroup   key.Binding
	PrevGroup   key.Binding
	Select      key.Binding
	Answer      key.Binding
	PickOption  key.Binding
	FreeAnswer  key.Binding
	FileAdj     key.Binding
	Refresh     key.Binding
	Help        key.Binding
	Close       key.Binding
	Quit        key.Binding
	Yes         key.Binding
	No          key.Binding
	Filter      key.Binding
	Sidebar     key.Binding

	// Mouse turns mouse capture on and off (S66, owner decision 2026-10-30:
	// M; adj 129: off at every launch). Capture stops the terminal's own text
	// selection, so the key is one press from selecting text again.
	Mouse key.Binding

	// SpecDraft opens the draft view of a Roadmap item pane (S179, owner
	// decision 2026-11-16, ui.spec-draft-key: D). The hint line lists it; the help
	// view does not.
	SpecDraft key.Binding

	// The matrix pane's edit keys (S226, *proposed*).
	MatrixEdit   key.Binding
	MatrixAdd    key.Binding
	MatrixRemove key.Binding
	MatrixMove   key.Binding
	MatrixRule   key.Binding
}

func newKeyMap() keyMap {
	return keyMap{
		AllProjects:   key.NewBinding(key.WithKeys("A", "shift+a"), key.WithHelp("A (Decisions)", "toggle all projects")),
		OpenSlicerTui: key.NewBinding(key.WithKeys("O", "shift+o"), key.WithHelp("O", "open slicer tui (Roadmap)")),

		Remove:     key.NewBinding(key.WithKeys("-"), key.WithHelp("-", "remove active project")),
		Add:        key.NewBinding(key.WithKeys("+"), key.WithHelp("+", "add project")),
		Cleanup:    key.NewBinding(key.WithKeys("c"), key.WithHelp("c", "remove merged worktree and branch (Ready)")),
		EditLineup: key.NewBinding(key.WithKeys("e"), key.WithHelp("e", "edit lineup (Waves, launch)")),
		Split:      key.NewBinding(key.WithKeys("s"), key.WithHelp("s", "split (launch)")),
		Tick:       key.NewBinding(key.WithKeys("space"), key.WithHelp("space", "tick item and plan it (Waves)")),
		Expand:     key.NewBinding(key.WithKeys("space"), key.WithHelp("space", "expand or collapse a run, or show the stale rows (Running)")),
		ExpandAll:  key.NewBinding(key.WithKeys("E", "shift+e"), key.WithHelp("E", "expand or collapse all")),
		New:        key.NewBinding(key.WithKeys("n"), key.WithHelp("n", "new slice")),
		Park:       key.NewBinding(key.WithKeys("P", "shift+p"), key.WithHelp("P", "park/unpark Roadmap item")),
		MoveDown:   key.NewBinding(key.WithKeys("J", "shift+j"), key.WithHelp("J", "move Roadmap item down")),
		MoveUp:     key.NewBinding(key.WithKeys("K", "shift+k"), key.WithHelp("K", "move Roadmap item up")),
		Note:       key.NewBinding(key.WithKeys("N", "shift+n"), key.WithHelp("N", "note on the Roadmap item")),
		Launch:     key.NewBinding(key.WithKeys("l"), key.WithHelp("l", "launch a ready slice (Roadmap) or wave (Waves)")),
		SaveWave:   key.NewBinding(key.WithKeys("w"), key.WithHelp("w", "save the ticked items as a named wave (Waves)")),
		SavedWaves: key.NewBinding(key.WithKeys("L", "shift+l"), key.WithHelp("L", "list saved waves; enter loads one (Waves)")),
		Matrix:     key.NewBinding(key.WithKeys("m"), key.WithHelp("m", "matrix")),

		Settings:      key.NewBinding(key.WithKeys("S", "shift+s"), key.WithHelp("S", "project settings")),
		SettingsSetup: key.NewBinding(key.WithKeys("i"), key.WithHelp("i", "run a setup step (settings pane)")),

		SpecDraft: key.NewBinding(key.WithKeys("D", "shift+d"), key.WithHelp("D", "draft the item's spec (Roadmap item pane)")),

		MatrixEdit:   key.NewBinding(key.WithKeys("e"), key.WithHelp("e", "edit a matrix row (matrix pane)")),
		MatrixAdd:    key.NewBinding(key.WithKeys("n"), key.WithHelp("n", "add a matrix row (matrix pane)")),
		MatrixRemove: key.NewBinding(key.WithKeys("d"), key.WithHelp("d", "remove a matrix row (matrix pane)")),
		MatrixMove:   key.NewBinding(key.WithKeys("m"), key.WithHelp("m", "move a matrix row (matrix pane)")),
		MatrixRule:   key.NewBinding(key.WithKeys("r"), key.WithHelp("r", "edit a matrix rule (matrix pane)")),

		Approve:     key.NewBinding(key.WithKeys("a"), key.WithHelp("a", "approve")),
		ApproveWave: key.NewBinding(key.WithKeys("A", "shift+a"), key.WithHelp("A", "approve wave")),
		Stop:        key.NewBinding(key.WithKeys("x"), key.WithHelp("x", "stop")),
		Retry:       key.NewBinding(key.WithKeys("t"), key.WithHelp("t", "retry")),
		Owner:       key.NewBinding(key.WithKeys("o"), key.WithHelp("o", "answer owner finding")),
		FileSlice:   key.NewBinding(key.WithKeys("f"), key.WithHelp("f", "file slice")),
		Fix:         key.NewBinding(key.WithKeys("F", "shift+f"), key.WithHelp("F", "fix round")),
		MarkCheck:   key.NewBinding(key.WithKeys("0", "1", "2", "3", "4", "5", "6", "7", "8", "9"), key.WithHelp("1-9", "mark check")),
		Report:      key.NewBinding(key.WithKeys("p"), key.WithHelp("p", "report")),
		Renders:     key.NewBinding(key.WithKeys("v"), key.WithHelp("v", "view renders")),
		Filter:      key.NewBinding(key.WithKeys("/"), key.WithHelp("/", "filter projects; esc clears")),
		Sidebar:     key.NewBinding(key.WithKeys("s"), key.WithHelp("s", "hide/show sidebar")),
		Mouse:       key.NewBinding(key.WithKeys("M", "shift+m"), key.WithHelp("M", "mouse on/off")),
		Next:        key.NewBinding(key.WithKeys("]"), key.WithHelp("]", "next project or entry")),
		Prev:        key.NewBinding(key.WithKeys("["), key.WithHelp("[", "previous project or entry")),
		TabNext:     key.NewBinding(key.WithKeys("right")),
		TabPrev:     key.NewBinding(key.WithKeys("left")),
		NextView:    key.NewBinding(key.WithKeys("tab"), key.WithHelp("tab", "next view")),
		PrevView:    key.NewBinding(key.WithKeys("shift+tab"), key.WithHelp("shift+tab", "previous view")),
		Jump:        key.NewBinding(key.WithKeys("0", "1", "2", "3", "4", "5", "6", "7", "8", "9"), key.WithHelp("1-9", "jump to project; 0 Needs you")),
		RowNext:     key.NewBinding(key.WithKeys("down", "j"), key.WithHelp("j/k", "down/up row or pane line; g/G home/end: first/last, pane top/bottom")),
		RowPrev:     key.NewBinding(key.WithKeys("up", "k"), key.WithHelp("up/k", "previous row")),
		First:       key.NewBinding(key.WithKeys("g", "home"), key.WithHelp("g/home", "first row")),
		Last:        key.NewBinding(key.WithKeys("G", "shift+g", "end"), key.WithHelp("G/end", "last row")),
		PageDown:    key.NewBinding(key.WithKeys("pgdown"), key.WithHelp("pgdown/pgup", "page rows or scroll a pane")),
		PageUp:      key.NewBinding(key.WithKeys("pgup"), key.WithHelp("pgup", "page up")),
		ScrollDown:  key.NewBinding(key.WithKeys("ctrl+d"), key.WithHelp("ctrl+d/u", "scroll a pane half a page")),
		ScrollUp:    key.NewBinding(key.WithKeys("ctrl+u"), key.WithHelp("ctrl+u", "scroll a pane back half a page")),
		NextGroup:   key.NewBinding(key.WithKeys("}"), key.WithHelp("}/{", "next/previous group, pass or wave")),
		PrevGroup:   key.NewBinding(key.WithKeys("{"), key.WithHelp("{", "previous group")),
		Select:      key.NewBinding(key.WithKeys("enter"), key.WithHelp("enter", "open run, question, item or decision; other rows select project")),
		FileAdj:     key.NewBinding(key.WithKeys("ctrl+a"), key.WithHelp("ctrl+a (answer)", "toggle filing the answer in adj")),
		PickOption:  key.NewBinding(key.WithKeys("1", "2", "3", "4"), key.WithHelp("1-4 (question)", "pick an option; y sends")),
		FreeAnswer:  key.NewBinding(key.WithKeys("t"), key.WithHelp("t (question)", "type a free answer")),
		Answer:      key.NewBinding(key.WithKeys("enter"), key.WithHelp("enter (answer)", "submit free text")),
		Refresh:     key.NewBinding(key.WithKeys("r"), key.WithHelp("r", "refresh now")),
		Help:        key.NewBinding(key.WithKeys("?"), key.WithHelp("?", "show or hide this help")),
		Close:       key.NewBinding(key.WithKeys("esc"), key.WithHelp("esc", "close run, question, item, decision, help or message")),
		Quit:        key.NewBinding(key.WithKeys("q", "ctrl+c"), key.WithHelp("q", "quit")),
		Yes:         key.NewBinding(key.WithKeys("y", "Y"), key.WithHelp("y", "confirm")),
		No:          key.NewBinding(key.WithKeys("n", "N", "enter", "esc"), key.WithHelp("n", "cancel")),
	}
}

// ShortHelp implements help.KeyMap.
func (k keyMap) ShortHelp() []key.Binding { return []key.Binding{k.Refresh, k.Help, k.Quit} }

// FullHelp implements help.KeyMap.
func (k keyMap) FullHelp() [][]key.Binding {
	return [][]key.Binding{{k.NextView, k.PrevView, k.AllProjects}, {k.Next, k.Prev, k.Jump}, {k.RowNext, k.PageDown, k.ScrollDown, k.NextGroup, k.Select}, {k.Filter, k.Sidebar, k.Add, k.Remove, k.Mouse, k.Settings}, {k.Expand, k.ExpandAll, k.Tick, k.EditLineup, k.Launch, k.New, k.Note, k.Park, k.MoveDown, k.MoveUp, k.Matrix, k.MatrixEdit, k.MatrixAdd, k.MatrixRemove, k.MatrixMove, k.MatrixRule, k.OpenSlicerTui}, {k.Approve, k.Fix, k.Stop, k.Retry, k.Renders, k.Report, k.FileSlice, k.Owner, k.Answer, k.PickOption, k.FreeAnswer, k.FileAdj, k.Cleanup}, {k.Refresh, k.Help, k.Close, k.Quit}}
}

// short is b with a short label and words for the hint line. It answers to the
// same keys as b, so the hint names no key the map does not bind.
func short(b key.Binding, label, desc string) key.Binding {
	h := key.NewBinding(key.WithKeys(b.Keys()...), key.WithHelp(label, desc))
	h.SetEnabled(b.Enabled())
	return h
}

// hintEntry is one hint of the hint line and how soon it drops when the line
// is too narrow: the highest drop goes first, and drop 0 never goes (the way
// out, esc in a pane and ? help elsewhere, which stand at the right end, and
// q quit on the main views, S152).
type hintEntry struct {
	b    key.Binding
	drop int
}

// The drop order of the hint line, first to go first: remove project, then
// the row's rarer keys (renders, fix, the check digits, retry, stop), then
// the pane scroll keys'
// second form and the global tab. Finding actions stay with row keys.
const (
	dropMouse      = 21 // M mouse is the first hint to go: it is a toggle, not a row key (S66)
	dropSettings   = 20 // S settings outlasts M mouse and ties with - remove project, which it stands right of, so it goes first of the two (S251; owner 2026-11-24, ui.settings-pane-hint); the help lists it
	dropMove       = 12 // wide Roadmap edits outlast project edits, notes and tab views
	dropPark       = 11
	dropMatrixWide = 10 // at 100 columns matrix outlasts tab views, alongside the edit keys
	dropRemove     = 20
	dropReport     = dropHalf - 1 // report outlasts the half-page hint (S176, owner)
	dropRender     = 19
	dropFix        = 18
	dropMark       = 17
	dropRetry      = 16
	dropStop       = 15
	dropApprCard   = 4       // on an approval card, a approve outlasts the card keys, x stop, p report and the scroll keys (S306, owner 2026-11-07)
	dropStopCard   = 7       // x stop outlasts p report and the scroll keys, and drops before the check digits, F, o and f
	dropReportCard = 8       // p report outlasts the scroll keys
	dropAdd        = 16      // project edits drop before note, matrix and tab on the Roadmap
	dropNew        = 16      // new slice drops with project edits, before note and matrix
	dropSlicerTui  = dropNew // slicer tui drops with add project and new slice
	dropNote       = 15      // note drops before matrix (S171, owner decision 2026-10-30)
	dropMatrix     = 14      // the Roadmap's role matrix outlasts add and remove project and drops before tab views
	dropHalf       = 14
	dropMatrixEdit = 12 // the matrix pane's edit keys outlast tab views and drop before the line and page fields (S226)
	dropTab        = 13
	dropQuit       = 12
	dropLine       = 11
	dropPage       = 10
	dropAppr       = 9
	dropApprWave   = dropAppr // A approve wave drops with a approve, and only shows when the wave has two runs waiting (S222); on an approval card it drops with x stop, just before it (dropStopCard, adj 390)
	dropClean      = 8
	dropResume     = 6 // the pane's retry on a paused run: it outlasts the scroll keys (S134)
	dropWavesEnter = 6 // the Waves enter hint goes before the row keys and the saved-wave keys (adj 270)
	dropRow        = 5
	dropPinned     = 0
)

// hintList collects the entries a context offers; an entry whose binding is
// disabled (its check refused the key) is left out.
type hintList []hintEntry

func (l *hintList) add(drop int, b ...key.Binding) {
	for _, h := range b {
		if h.Enabled() {
			*l = append(*l, hintEntry{h, drop})
		}
	}
}

// offer is short with the key left out when ok is false.
func offer(ok bool, b key.Binding, label, desc string) key.Binding {
	h := short(b, label, desc)
	h.SetEnabled(ok && b.Enabled())
	return h
}

// confirmWord is what y does for a confirmation, in the confirmation's own
// verb (U4); the prompt on screen carries the rest of the sentence.
func confirmWord(verb string) string {
	switch verb {
	case "launch":
		return "run"
	case "wave":
		return "start"
	case "approve", "stop", "retry", "file", "decide", "park", "unpark", "move":
		return verb
	case "approve-wave":
		return "approve wave"
	case "cleanup":
		return "clean up"
	case "end":
		return "end run"
	case "relay-answer":
		return "answer"
	case "answer":
		return "send"
	}
	return "confirm"
}

// contextHelp is the hint line's ShortHelp (S149): the keys that work now,
// from the bindings, for the selected row, the open pane and the view.
func (m *Model) contextHelp() []key.Binding {
	var out []key.Binding
	for _, e := range m.contextHints() {
		out = append(out, e.b)
	}
	return out
}

// contextHints is contextHelp with each hint's drop order. A key is listed
// only when the check that refuses it (actionRefusal, fileRefusal,
// launchRefusal, waveLaunchRefusal, tickRefusal) lets it through, so the hint
// never offers a key the row refuses.
func (m *Model) contextHints() []hintEntry {
	spec, _ := m.activeSpec()
	k := m.keys
	var l hintList
	// Elsewhere than in a pane the way out is ? help, at the right end.
	global := func() {
		l.add(dropTab, short(k.NextView, "tab", "views"))
		l.add(dropAdd, short(k.Add, "+", "add project"))
		l.add(dropRemove, offer(m.active >= 0 && !m.projects[m.active].snap.Unavailable, k.Remove, "-", "remove project"))
		l.add(dropMouse, short(k.Mouse, "M", "mouse"))
		_, settingsRefused := m.settingsRefusal()
		l.add(dropSettings, offer(!settingsRefused, k.Settings, "S", "settings"))
		l.add(dropPinned, short(k.Quit, "q", "quit"), short(k.Help, "?", "help"))
	}
	switch {
	case m.showHelp:
		w, h, sideW := m.layoutSize()
		bodyH := max(h-4, 1)
		showQuit := true
		if len(m.helpLines(max(w-sideW, 1), bodyH)) > bodyH {
			// The scroll hint takes the longest of three forms that fits beside
			// the close hint, so q quit goes first and the scroll keys stay. Where
			// none fits, q quit stays out too: it never shows without the scroll
			// keys while the help overflows (S535; owner 2026-11-25,
			// ui.help-narrow-hint). The widths are ASCII cell counts.
			const closeHint = "? or esc close help"
			showQuit = false
			for _, f := range [][2]string{{"up/down pgup/pgdown", "scroll"}, {"pgup/pgdown", "scroll"}, {"pgup/pgdown", ""}} {
				width := len(f[0]) + 2 + len(closeHint)
				if f[1] != "" {
					width += 1 + len(f[1])
				}
				if width <= max(w-sideW, 1)-1 {
					l.add(dropPage, short(k.PageDown, f[0], f[1]))
					showQuit = true
					break
				}
			}
		}
		l.add(dropPinned, short(k.Help, "? or esc", "close help"))
		if showQuit {
			l.add(dropQuit, short(k.Quit, "q", "quit"))
		}
	case m.settings != nil:
		m.settingsHints(&l)
	case m.removing.name != "":
		if m.removing.pending {
			l.add(dropPinned, short(k.Quit, "ctrl+c", "quit"))
		} else {
			l.add(dropRow, offer(m.cfg.Live != nil, k.Yes, "y", "remove project"))
			l.add(dropPinned, short(k.No, "n", "cancel"))
		}
	case m.welcome.editing || m.welcome.pending || m.welcome.confirm != "" || (m.registeredProjectCount() == 0 && m.pane == nil):
		switch {
		case m.welcome.pending:
			l.add(dropPinned, short(k.Quit, "ctrl+c", "quit"))
		case m.welcome.scan != nil && m.welcome.scan.done:
			l.add(dropPinned, short(k.Select, "enter", "close"))
		case m.welcome.scan != nil:
			ticked, _ := m.welcome.scan.tickedCount()
			l.add(dropLine, short(k.RowNext, "j/k", "row"))
			l.add(dropRow, short(k.Tick, "space", "tick"))
			l.add(dropPage, short(k.Approve, "a", "all"), short(k.New, "n", "none"))
			l.add(dropRow, offer(m.cfg.Live != nil && ticked > 0, k.Yes, "y", "add ticked"))
			l.add(dropPinned, short(k.Close, "esc", "back"))
		case m.welcome.confirm != "":
			l.add(dropRow, offer(m.cfg.Live != nil, k.Yes, "y", "add project"))
			l.add(dropPinned, short(k.No, "n", "cancel"))
		case m.welcome.editing:
			l.add(dropRow, short(k.Select, "enter", "review path"))
			l.add(dropPinned, short(k.Close, "esc", "cancel"))
		default:
			l.add(dropRow, short(k.Add, "+", "add project"))
			l.add(dropPinned, short(k.Quit, "q", "quit"))
		}
	case m.confirm != nil:
		if m.confirm.noCheck() {
			// The start would be refused (adj 191): the hint offers no y.
			l.add(dropRow, short(k.No, "n", "cancel"))
		} else {
			l.add(dropRow, short(k.Yes, "y", confirmWord(m.confirm.verb)), short(k.No, "n", "cancel"))
		}
		if m.confirm.verb == "launch" {
			l.add(dropRow, short(k.EditLineup, "e", "edit lineup"), short(k.Split, "s", "split"))
			l.add(dropLine, key.NewBinding(key.WithKeys("up", "down"), key.WithHelp("up/down", "scroll")))
		}
	case spec != nil && spec.permissionSending:
		l.add(dropPinned, short(k.Quit, "ctrl+c", "quit"))
	case spec != nil:
		sitting := spec.sitting
		if ask := sitting.current(); ask != nil {
			if sitting.free {
				l.add(dropRow, offer(strings.TrimSpace(sitting.input.Value()) != "", k.Answer, "enter", "submit"))
				desc := "skip the rest"
				if !ask.freeOnly() {
					desc = "back to options"
				}
				l.add(dropPinned, short(k.Close, "esc", desc))
			} else {
				l.add(dropRow, short(k.PickOption, fmt.Sprintf("1-%d", len(ask.q.Ask.Options)), "pick"))
				if spec.permission == nil {
					l.add(dropRow, short(k.FreeAnswer, "t", "free text"))
				}
				desc := "skip the rest"
				if spec.permission != nil {
					desc = "deny call"
				}
				l.add(dropPinned, key.NewBinding(key.WithKeys("s", "esc"), key.WithHelp("s/esc", desc)))
			}
		}
	case m.activeLineup() != nil:
		e := m.activeLineup()
		desc := "discard"
		if e.custom {
			desc = "back"
			l.add(dropRow, short(k.NextView, "tab/shift+tab", "field"), short(k.Select, "enter", "use entry"))
		} else {
			// The value hint outranks navigation on stop and budget rows (S152).
			rowDrop := dropRow
			if e.row >= len(e.roles) && e.row <= len(e.roles)+len(e.budgets) {
				rowDrop = dropRow + 1
			}
			l.add(rowDrop, short(k.NextView, "up/down/tab", "row"))
			if e.row > len(e.roles) && e.row <= len(e.roles)+len(e.budgets) {
				l.add(dropRow, short(k.MarkCheck, "type", "a whole number")) // the budget fields (S152)
			}
			if e.row == len(e.roles) {
				l.add(dropRow, short(k.TabNext, "left/right", "cycle"))
			}
			if e.row < len(e.roles) {
				l.add(dropRow, offer(len(e.plan.Lineup[e.roles[e.row]]) > 1, k.TabNext, "left/right", "cycle"), key.NewBinding(key.WithKeys("c"), key.WithHelp("c", "custom")))
			}
			if e.row < len(e.roles) && e.roles[e.row] == "architect" && len(e.chains[e.row]) > 0 {
				l.add(dropRow+1, key.NewBinding(key.WithKeys("d"), key.WithHelp("d", "drop architect")))
			}
			l.add(dropRow-1, short(k.Select, "enter", "save and replan"))
		}
		l.add(dropPinned, short(k.Close, "esc", desc))
	case m.relayInput != nil:
		l.add(dropRow, offer(strings.TrimSpace(m.relayInput.Value()) != "", k.Select, "enter", "review"))
		l.add(dropPinned, short(k.Close, "esc", "cancel"))
	case m.decisionInput != nil:
		l.add(dropRow, offer(strings.TrimSpace(m.decisionInput.Value()) != "", k.Select, "enter", "review"))
		l.add(dropPinned, short(k.Close, "esc", "cancel"))
	case m.matrixEdit != nil:
		switch e := m.matrixEdit; {
		case e.pending:
			l.add(dropPinned, short(k.Quit, "ctrl+c", "quit"))
			l.add(dropPinned, short(k.Close, "esc", "close"))
		case e.confirming:
			l.add(dropRow, short(k.Yes, "y", "run"))
			l.add(dropPinned, short(k.No, "n", "cancel"))
		default:
			if len(e.lines) > 1 {
				l.add(dropRow, short(k.NextView, "tab/shift+tab", "line"))
			}
			// enter moves to the next line, and from the last line sends the form.
			enter := "next"
			if e.focus == len(e.lines)-1 {
				enter = "review"
			}
			l.add(dropRow, short(k.Select, "enter", enter))
			l.add(dropRow, key.NewBinding(key.WithKeys("ctrl+s"), key.WithHelp("ctrl+s", "review")))
			l.add(dropPinned, short(k.Close, "esc", "cancel"))
		}
	case m.specDraft != nil:
		switch st := m.specDraft; {
		case st.pending || st.applying:
			l.add(dropPinned, short(k.Quit, "ctrl+c", "quit"))
			l.add(dropPinned, short(k.Close, "esc", "close"))
		case st.confirming:
			l.add(dropRow, short(k.Yes, "y", "apply"))
			l.add(dropPinned, key.NewBinding(key.WithKeys("n", "esc"), key.WithHelp("n/esc", "cancel")))
		default:
			ready := st.ready()
			l.add(dropRow, offer(ready && st.approvable(st.cursor) == "", k.Yes, "y", "approve"))
			l.add(dropRow, offer(ready, k.TabNext, "left/right", "section"))
			l.add(dropPage, offer(ready, k.PageDown, "pgup/pgdown", "page"))
			l.add(dropLine, offer(ready, k.RowNext, "j/k", "line"))
			l.add(dropPinned, short(k.Close, "esc", "close"))
		}
	case m.compose != nil:
		if m.compose.kind == composeNew {
			l.add(dropRow, offer(!m.compose.pending, k.NextView, "tab", "field"))
		}
		l.add(dropRow, offer(!m.compose.pending, k.Select, "enter", "send"))
		desc := "cancel"
		if m.compose.pending {
			desc = "close"
		}
		l.add(dropPinned, short(k.Close, "esc", desc))
	case m.launch != nil:
		switch m.launch.stage {
		case launchList:
			l.add(dropRow, offer(len(m.readyLaunchItems()) > 0, k.Select, "enter", "select slice"), short(k.RowNext, "up/down", "row"))
		}
		desc := "cancel"
		if m.launch.stage == launchPlanPending && m.launch.prev != nil {
			desc = "back"
		}
		if m.launch.stage == launchStarting {
			desc = "close"
		}
		l.add(dropPinned, short(k.Close, "esc", desc))
	case m.view == wavesView && m.waves != nil && m.waves.naming != nil:
		switch n := m.waves.naming; {
		case n.pending:
			l.add(dropPinned, short(k.Quit, "ctrl+c", "quit"))
		case n.replace:
			l.add(dropRow, short(k.Yes, "y", "replace"))
			l.add(dropPinned, short(k.No, "n", "cancel"))
		default:
			l.add(dropRow, offer(strings.TrimSpace(n.field.Value()) != "", k.Select, "enter", "save"))
			l.add(dropPinned, short(k.Close, "esc", "cancel"))
		}
	case m.view == wavesView && m.waves != nil && m.waves.list != nil:
		list := m.waves.list
		l.add(dropRow, offer(!list.pending && len(list.waves) > 0, k.Select, "enter", "load"), short(k.RowNext, "up/down", "wave"))
		l.add(dropPinned, short(k.Close, "esc", "close list"))
	case m.view == wavesView && m.waves != nil && m.waves.pane != nil:
		l.add(dropPage, short(k.PageDown, "pgup/pgdown", "page"))
		l.add(dropLine, short(k.RowNext, "j/k", "line"))
		l.add(dropHalf, short(k.ScrollDown, "ctrl+d/u", "half page"))
		l.add(dropPinned, short(k.Close, "esc", "close pane"))
	case m.pane != nil:
		return m.paneHints()
	case m.filtering:
		l.add(dropRow, short(k.Select, "enter", "keep filter"))
		l.add(dropPinned, short(k.Close, "esc", "clear filter"))
	case m.view == questionsView || m.view == decisionsView:
		if m.decisionPane != nil {
			answerable := m.decisionAnswerable() && !m.decisionAnswerPending()
			n := min(len(m.decisionPane.record.Options), 4)
			l.add(dropRow, offer(answerable && n > 0, k.PickOption, fmt.Sprintf("1-%d", n), "pick"), offer(answerable, k.FreeAnswer, "t", "free text"))
			l.add(dropPage, short(k.PageDown, "pgup/pgdown", "page"))
			l.add(dropLine, short(k.RowNext, "j/k", "line"))
			l.add(dropHalf, short(k.ScrollDown, "ctrl+d/u", "half page"))
			l.add(dropTab, short(k.NextView, "tab", "views"))
			l.add(dropPinned, short(k.Quit, "q", "quit"), short(k.Close, "esc", "close"), short(k.Help, "?", "help"))
			break
		}
		if m.view == questionsView {
			l.add(dropRow, offer(len(m.selectableQuestions()) > 0, k.Select, "enter", "open"))
		} else {
			l.add(dropRow, offer(len(m.decisionRecords()) > 0, k.Select, "enter", "open"),
				short(k.TabNext, "left/right", "switch tab"))
			if m.active >= 0 {
				scope := "all projects"
				if m.allProjects {
					scope = m.projects[m.active].reg.Name + " only"
				}
				l.add(dropRow, short(k.AllProjects, "A", scope))
			}
		}
		global()
	case m.view == roadmapView:
		_, slicerTuiRefused := m.slicerTuiRefusal()
		l.add(dropSlicerTui, offer(!slicerTuiRefused, k.OpenSlicerTui, "O", "slicer tui"))
		_, newRefused := m.composeRefusal(composeNew)
		l.add(dropNew, offer(!newRefused, k.New, "n", "new slice"))
		_, noteRefused := m.composeRefusal("note")
		l.add(dropNote, offer(!noteRefused, k.Note, "N", "note"))
		if m.itemPane != nil {
			// Both Roadmap panes scroll by line and page, as the Waves item pane does.
			l.add(dropPage, short(k.PageDown, "pgup/pgdown", "page"))
			// The matrix pane's edit keys go after the page field; they drop before the line and page fields (S226, *proposed*).
			_, editRefused := m.matrixEditRefusal()
			l.add(dropMatrixEdit, offer(!editRefused, k.MatrixEdit, "e/n/d/m/r", "edit"))
			// D opens the draft view of an item's spec (S179, ui.spec-draft-key).
			_, draftRefused := m.specDraftRefusal()
			// D outlasts the line field and drops with the page field, so that it
			// is still on the line at 80 columns (the help view does not list it).
			l.add(dropPage, offer(!draftRefused, k.SpecDraft, "D", "draft"))
			l.add(dropLine, short(k.RowNext, "j/k", "line"))
			l.add(dropHalf, short(k.ScrollDown, "ctrl+d/u", "half page"))
			l.add(dropTab, short(k.NextView, "tab", "views"))
			l.add(dropPinned, short(k.Quit, "q", "quit"), short(k.Close, "esc", "close"), short(k.Help, "?", "help"))
			break
		}
		_, launchRefused := m.launchRefusal()
		_, matrixRefused := m.matrixRefusal()
		l.add(dropRow, offer(m.active >= 0 && len(m.roadmapItems()) > 0, k.Select, "enter", "open"), offer(!launchRefused, k.Launch, "l", "launch"))
		_, parkRefused := m.roadmapEditRefusal("park")
		_, moveRefused := m.roadmapEditRefusal("move")
		park := "park"
		items := m.roadmapItems()
		if i := clampCursor(m.roadmapCursor, len(items)); i >= 0 && items[i].Status == "parked" {
			park = "unpark"
		}
		parkDrop, moveDrop, matrixDrop := dropPark, dropMove, dropMatrix
		if w, _, _ := m.termSize(); w < 100 {
			// Preserve the established 80-column line; these keys remain in help.
			parkDrop, moveDrop = dropNew+1, dropNew+2
		} else {
			matrixDrop = dropMatrixWide
		}
		l.add(parkDrop, offer(!parkRefused, k.Park, "P", park))
		l.add(moveDrop, offer(!moveRefused, k.MoveDown, "J/K", "move"))
		l.add(matrixDrop, offer(!matrixRefused, k.Matrix, "m", "matrix"))
		global()
	case m.view == wavesView:
		if w := m.waves; w != nil {
			rows := w.rows()
			open := !w.pending && w.err == nil && !w.starting && len(rows) > 0
			enter := "item"
			if len(rows) > 0 && w.launched[rows[clampCursor(w.cursor, len(rows))].ID] != "" {
				enter = "open run"
			}
			_, tickRefused := m.tickRefusal()
			_, launchRefused := m.waveLaunchRefusal()
			launch := "launch"
			if w.heldWithQuestions() {
				launch = "answer spec questions"
			}
			// Owner (adj 270, ui.waves-hint-priority): e edit lineup, w save and L saved
			// all fit at 100x30. The tick hint is the short `space tick`, and where the
			// line is still too long `enter item` goes first (the help lists it).
			enterDrop := dropRow
			if enter == "item" {
				enterDrop = dropWavesEnter // `enter open run` keeps its place
			}
			l.add(enterDrop, offer(open, k.Select, "enter", enter))
			l.add(dropRow, offer(!tickRefused, k.Tick, "space", "tick"), offer(!launchRefused, k.Launch, "l", launch))
			_, editRefused := m.lineupRefusal()
			l.add(dropRow, offer(!editRefused, k.EditLineup, "e", "edit lineup"))
			// Saved waves (S216, *proposed*): where the line is short these drop
			// first, so the edit key keeps its place at 100x30 (owner 2026-10-29);
			// the help lists both.
			_, saveRefused := m.saveWaveRefusal()
			_, listRefused := m.savedListRefusal()
			l.add(dropRow, offer(!saveRefused, k.SaveWave, "w", "save"), offer(!listRefused, k.SavedWaves, "L", "saved"))
		}
		global()
	default:
		if r, ok := m.selectedRow(); ok {
			switch {
			case r.ready:
				l.add(dropRow, short(k.Select, "enter", "open"))
			case r.engineID != "" || r.ledgerID != "":
				l.add(dropRow, short(k.Select, "enter", "open"))
			case r.staleN > 0:
				// The Running entry's `stale: N` line (S333).
				show := "show stale"
				if m.staleOpen {
					show = "hide stale"
				}
				l.add(dropRow, short(k.Select, "enter", show))
			default:
				l.add(dropRow, short(k.Select, "enter", "go to project"))
			}
			l.rowActions(m, r, ok, true)
			if m.active == runningEntry {
				// space acts on a live run's row; E on the whole entry, from any row.
				if expandKey(r) != "" {
					space := "expand"
					if m.expanded[expandKey(r)] {
						space = "collapse"
					}
					l.add(dropRow, short(k.Expand, "space", space))
				}
				if len(m.expandableKeys()) > 0 {
					all := "expand all"
					if m.allExpanded() {
						all = "collapse all"
					}
					l.add(dropLine, short(k.ExpandAll, "E", all))
				}
			}
		}
		global()
	}
	return l
}

// rowActions adds the run keys the row takes (cleanup only on the Overview, not
// in a pane), each only when the check that refuses the key lets it through.
// With no daemon connection every one refuses.
func (l *hintList) rowActions(m *Model, r ovRow, ok, cleanup bool) {
	k := m.keys
	if m.cfg.Live == nil {
		return
	}
	allowed := func(verb string) bool {
		_, refused := m.actionRefusal(verb, r, ok)
		return !refused
	}
	appr, stop := dropAppr, dropStop
	if !cleanup && r.resumeWaiting {
		stop = dropRow // the queued resume's remaining action outlasts scrolling
	}
	apprWave := dropApprWave
	onCard := !cleanup && m.paneCard() != nil
	if onCard {
		appr, stop = dropApprCard, dropStopCard // stopping a run at its approval card stays one key away (S306)
		// A approve wave ranks just after x stop (adj 390): it shares x's drop
		// and stands to its right, so it goes first of the two, and it outlasts
		// p report and the scroll keys.
		apprWave = dropStopCard
	}
	l.add(appr, offer(allowed("approve"), k.Approve, "a", "approve"))
	wave := offer(allowed("approve-wave"), k.ApproveWave, "A", "approve wave")
	if !onCard {
		l.add(apprWave, wave)
	}
	l.add(stop, offer(allowed("stop"), k.Stop, "x", "stop"))
	if onCard {
		l.add(apprWave, wave)
	}
	retry := dropRetry
	if !cleanup && r.state == "paused" {
		retry = dropResume // a pane: the reason no longer carries the CLI form
	}
	l.add(retry, offer(allowed("retry"), k.Retry, "t", "retry"))
	if cleanup {
		l.add(dropClean, offer(allowed("cleanup"), k.Cleanup, "c", "clean up"))
	}
}

// paneField reports whether the open pane holds a text field that owns the
// keys: the answer field, or the fix note. ctrl+u edits that field.
func (m *Model) paneField() bool {
	if m.pane == nil || m.renderOn() > 0 || m.reportOn() > 0 {
		return false
	}
	if m.paneQuestion() {
		return m.paneAsk() == nil || m.pane.freeText
	}
	return m.pane.fixing && m.paneCard() != nil
}

// paneHints is the hint of an open run pane: what the pane takes, then how to
// scroll it, then the way out at the right end.
func (m *Model) paneHints() []hintEntry {
	k := m.keys
	var l hintList
	card := m.paneCard()
	row, _, rowOK := m.paneRow()
	esc := func(desc string) { l.add(dropPinned, short(k.Close, "esc", desc)) }
	scroll := func() {
		// In a run pane pgup and pgdown move one line; ctrl+d/u half the pane.
		l.add(dropPage, short(k.PageDown, "pgup/pgdown", "line"))
		if m.paneField() {
			l.add(dropHalf, short(k.ScrollDown, "ctrl+d", "half page")) // ctrl+u edits the field
		} else {
			l.add(dropHalf, short(k.ScrollDown, "ctrl+d/u", "half page"))
		}
	}
	// The answer goes out only when the run takes it and a daemon is there.
	answers := func() bool {
		if m.cfg.Live == nil {
			return false
		}
		_, refused := m.actionRefusal("answer", row, rowOK)
		return !refused
	}
	switch {
	case m.reportOn() > 0:
		desc := "next report"
		if m.reportOn() == len(m.reportList()) {
			desc = "back to run"
		}
		l.add(dropRow, short(k.Report, "p", desc), short(k.Sidebar, "s", "sidebar"))
		scroll()
		esc("back to run")
	case m.renderOn() > 0:
		desc := "next render"
		if card != nil && m.renderOn() == len(card.Renders) {
			desc = "back to card"
		}
		l.add(dropRow, short(k.Renders, "v", desc), short(k.Sidebar, "s", "sidebar"))
		scroll()
		esc("back to card")
	case m.paneQuestion():
		_, noAdj := m.paneAdjKey()
		// Filing starts on, so ctrl+a turns it off first (S355).
		adjHint := "file in adj"
		if m.pane.adj {
			adjHint = "no adj"
		}
		ask := m.paneAsk()
		switch {
		case ask != nil && !m.pane.freeText:
			l.add(dropRow, offer(answers(), k.PickOption, fmt.Sprintf("1-%d", len(ask.Options)), "pick"))
			if !m.panePermission() {
				l.add(dropRow, short(k.FreeAnswer, "t", "free text"))
			}
			l.add(dropRow+1, offer(noAdj == "" && m.pane.finding == 0, k.FileAdj, "ctrl+a", adjHint))
			scroll()
			if m.pane.finding > 0 {
				esc("back to run")
			} else {
				esc("close pane")
			}
		default:
			l.add(dropRow, offer(answers(), k.Answer, "enter", "submit"))
			l.add(dropRow+1, offer(noAdj == "" && m.pane.finding == 0, k.FileAdj, "ctrl+a", adjHint))
			scroll()
			if ask != nil && m.pane.freeText {
				esc("back to options")
			} else if m.pane.finding > 0 {
				esc("back to run")
			} else {
				esc("close pane")
			}
		}
	case card != nil && m.pane.number != "":
		// A number that waits: the card's footer may be cut, this line is not.
		n, _ := strconv.Atoi(m.pane.number)
		hi := min(len(card.HumanChecks)-n*10, 9)
		l.add(dropRow, short(k.Select, "enter", "mark check "+m.pane.number+"_"), short(k.MarkCheck, fmt.Sprintf("0-%d", hi), "longer"))
		l.add(dropPinned, short(k.Close, "esc", "drop"))
	case m.pane.fixing && card != nil:
		l.add(dropRow, short(k.Select, "enter", "send note"))
		scroll()
		esc("back to card")
	case !rowOK:
		scroll()
		esc("close pane")
	case m.pane.ledger:
		// Live external questions can be answered; stale runs can only end.
		scroll()
		note := "started elsewhere, read-only"
		if m.relayAnswerable() {
			n := min(len(m.externalQuestion().Options), 4)
			ready := !m.relayAnswerPending()
			l.add(dropRow, offer(ready && n > 0, k.PickOption, fmt.Sprintf("1-%d", n), "pick"), offer(ready, k.FreeAnswer, "t", "free text"))
			note = "started elsewhere"
		}
		if m.paneLedgerStale() {
			// x outranks the scroll keys, and the note no longer says read-only.
			l.add(dropRow, offer(m.cfg.Live != nil && !m.ledgerEndPending(), k.Stop, "x", "end run"))
			note = "started elsewhere"
		}
		l.add(dropPinned, short(k.Close, "", note))
		esc("close pane")
	case row.unavailable:
		scroll()
		esc("close pane")
	default:
		report := dropReport
		if card != nil {
			report = dropReportCard
		}
		l.add(report, offer(len(m.reportList()) > 0, k.Report, "p", "report"))
		if row.state != "stopped" && row.state != "committed" {
			l.rowActions(m, row, rowOK, false)
		}
		if card != nil {
			markDrop, fixDrop := dropMark, dropFix
			if openCount(card) > 0 {
				markDrop, fixDrop = dropRow, dropRow+1
			}
			if n := len(card.HumanChecks); n > 0 {
				label := "1"
				if n > 1 {
					label = fmt.Sprintf("1-%d", n)
				}
				_, actor := m.cfg.Live.(cardActor)
				idle := len(m.actionFlights[row.engineID]) == 0
				l.add(markDrop, offer(actor && idle, k.MarkCheck, label, "tick/later"))
			}
			_, canFix := m.cfg.Live.(cardActor)
			l.add(fixDrop, offer(canFix, k.Fix, "F", "fix round"))
			l.add(dropRender, offer(len(card.Renders) > 0, k.Renders, "v", "renders"))
		}
		if m.paneOwner() != nil && m.cfg.Live != nil && !m.paneQuestion() {
			l.add(dropRow, short(k.Owner, "o", "answer"))
		}
		if _, refused := m.fileRefusal(); !refused && !m.paneQuestion() {
			l.add(dropRow, short(k.FileSlice, "f", "file slice"))
		}
		scroll()
		esc("close pane")
	}
	return l
}
