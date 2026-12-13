// SPDX-License-Identifier: GPL-3.0-or-later

package tui

import (
	"fmt"
	"slices"
	"sort"
	"strconv"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/squalor-xyz/ork/internal/brand"
	"github.com/squalor-xyz/ork/internal/daemon"
	"github.com/squalor-xyz/ork/internal/source"
)

// Size used until the terminal reports its own.
const (
	defaultWidth  = 80
	defaultHeight = 24
)

// View implements tea.Model. The view runs on the alternate screen.
func (m *Model) View() tea.View {
	v := tea.NewView(m.screen())
	v.AltScreen = true
	if m.mouse {
		// Clicks reach the TUI only while the owner turns capture on with M; the
		// terminal's own text selection works the rest of the time (adj 129).
		v.MouseMode = tea.MouseModeCellMotion
	}
	return v
}

// hintRows is the rows the hint line takes above the status line (S149).
const hintRows = 1

// layoutSize shares the terminal and sidebar dimensions with detail scrolling.
// Its height is the rows the layout has: the terminal's, less the hint line.
func (m *Model) layoutSize() (w, h, sideW int) {
	w, h, sideW = m.termSize()
	return w, max(h-hintRows, 1), sideW
}

// termSize is the terminal's width and height and the sidebar's width.
func (m *Model) termSize() (w, h, sideW int) {
	w, h = m.width, m.height
	if w <= 0 {
		w = defaultWidth
	}
	if h <= 0 {
		h = defaultHeight
	}

	sideW = 0
	if !m.sidebarHidden {
		sideW = 28
		if w < 100 {
			sideW = 20
		}
		sideW = min(sideW, max(w/3, 1))
	}
	return w, h, sideW
}

// screen is exactly height lines, none wider than width: sidebar, view bar,
// active view, hint line and status line, as in docs/tui.md. The body
// is laid out in h rows, the terminal's less the hint line.
func (m *Model) screen() string {
	w, h, sideW := m.layoutSize()
	_, termH, _ := m.termSize()
	mainW := max(w-sideW, 1)
	th := m.cfg.Theme
	var body, detail, footer []string
	bodyH, start := max(h-4, 1), 0
	m.drawn = drawnRows{sel: -1}
	m.hits = mouseHits{sideW: sideW}
	var rowStarts, rowEnds []int // the body line each row starts and ends on, for the page keys and clicks
	selectedLine, selExtra := -1, 0
	scrolls, scrollTop := false, 0 // the launch confirm's window top (S449)
	overviewBody := false
	collapse := false // a render on show takes the whole body (S121, *proposed*)
	if m.showHelp {
		body = m.helpLines(mainW, bodyH)
	} else if m.removing.name != "" {
		body = m.projectRemovalBody(mainW)
	} else if m.settings != nil {
		body = m.settingsBody(mainW, bodyH)
	} else if m.welcome.editing || m.welcome.pending || m.welcome.confirm != "" || (m.registeredProjectCount() == 0 && m.pane == nil && m.active < 0) {
		if m.welcome.scan != nil {
			body = m.scanBody(mainW, bodyH)
		} else {
			body = m.welcomeBody(mainW)
		}
	} else if m.view == roadmapView || m.view == wavesView || m.view == decisionsView || m.view == questionsView {
		rv := overviewView{}
		if m.view == questionsView {
			rv = m.questions(mainW)
		} else if m.view == decisionsView {
			rv = m.decisions(mainW)
		} else if m.view == wavesView {
			if m.waves != nil && m.waves.lineup != nil {
				rv = m.lineupBody(mainW)
			} else {
				rv, footer = m.wavesParts(mainW)
			}
		} else if m.launch != nil {
			rv = m.launchView(mainW)
		} else {
			rv = m.roadmap(mainW)
		}
		status := m.actionStatus
		if m.view == wavesView && m.waves != nil && m.waves.checking {
			// The wait line stays while the check runs; a refusal shows below it.
			var ids []string
			for _, p := range m.waves.items() {
				ids = append(ids, p.Item)
			}
			wait := specWaitText(ids, m.cfg.Now().Sub(m.waves.checkStarted))
			if status != "" {
				wait += "\n" + status
			}
			status = wait
		}
		if status == "" && m.view == wavesView && m.waves != nil && m.waves.lineup == nil && m.waves.sitting == nil && len(m.waves.picked) > 0 {
			status = fmt.Sprintf("%d ticked, not launched", len(m.waves.picked))
		}
		if n := m.waves; m.view == wavesView && n != nil && n.naming != nil {
			status = n.naming.prompt(max(mainW-len(indent)-2, 1), th, m.actionStatus)
		}
		if m.confirm != nil {
			status = m.confirm.promptWidth(max(mainW-len(indent), 1))
			if m.confirm.verb == "launch" || m.confirm.noCheck() {
				if m.confirm.lineup != nil || m.confirm.budgets != nil {
					status += "  " + th.Dim.Render("lineup edited")
				}
				if m.actionStatus != "" {
					status += "\n" + m.actionStatus
				}
			}
		}
		if m.relayInput != nil {
			status = "Answer in the ledger:\n" + m.relayInput.view(max(mainW-2, 1), th)
			if m.actionStatus != "" {
				status += "\n" + m.actionStatus
			}
		}
		if m.decisionInput != nil {
			status = "Answer in adj:\n" + m.decisionInput.view(max(mainW-2, 1), th)
			if m.actionStatus != "" {
				status += "\n" + m.actionStatus
			}
		}
		if c := m.compose; c != nil {
			status = "Note for " + c.item + ":\n" + c.input.view(max(mainW-2, 1), th)
			if c.kind == composeNew {
				title, why := clip(c.fields[0].Value(), max(mainW-9, 1)), clip(c.fields[1].Value(), max(mainW-7, 1))
				if c.focus == 0 {
					title = c.fields[0].view(max(mainW-9, 1), th)
				} else {
					why = c.fields[1].view(max(mainW-7, 1), th)
				}
				status = "New slice:\nTitle: " + title + "\nWhy: " + why
				if c.item != "" {
					status += "\nDiscovered from " + c.item
				}
			}
			if c.pending {
				if c.kind == composeNew {
					status += "\npending: item.new"
				} else {
					status += "\npending: item.note"
				}
			}
			if m.actionStatus != "" {
				status += "\n" + m.actionStatus
			}
		}
		if m.matrixEdit != nil {
			status = m.matrixEditView(max(mainW-len(indent)-2, 1))
		}
		if m.specDraft != nil {
			status = m.specDraftView(max(mainW-len(indent)-2, 1))
		}
		if m.view == questionsView && m.pane != nil {
			detail = m.paneLines(mainW, max(h-6, 1), status)
		} else if status != "" {
			detail = wrapText(status, max(mainW-len(indent), 1))
			for i := range detail {
				detail[i] = indent + detail[i]
			}
		}
		body = rv.body
		selectedLine = rv.sel
		scrolls, scrollTop = rv.scrolls, rv.scrollTop
		rowStarts, rowEnds = rv.rows, rv.ends
	} else {
		// Detail shares the height with its rule, the body and screen chrome.
		overviewBody = true
		ov := m.overview(mainW)
		body, detail = ov.body, ov.detail
		rowStarts, rowEnds = ov.rows, ov.ends
		status := m.actionStatus
		if m.confirm != nil {
			status = m.confirm.promptWidth(max(mainW-len(indent), 1))
		}
		if m.relayInput != nil {
			status = "Answer in the ledger:\n" + m.relayInput.view(max(mainW-len(indent)-2, 1), th)
			if m.actionStatus != "" {
				status += "\n" + m.actionStatus
			}
		}
		if m.pane != nil {
			// The pane opens inline under its row (S106), so it takes no
			// detail lines. At standard terminal heights a fitting pane retains
			// six Overview rows; tiny terminals give the pane's input and errors their
			// priority, and leave its row and the scroll markers a line each.
			paneHeight := max(h-7, 1)
			if h+hintRows >= 24 { // a terminal of 24 rows or more
				paneHeight = max(h-10, 1)
				// A Running run's second line is one more row line (S145). A pane
				// whose run left the rows sits under the cursor's row, so it takes
				// that row's second line into account (S146).
				extra := ov.paneExtra
				if ov.paneAt < 0 {
					extra = ov.selExtra
				}
				paneHeight = max(paneHeight-extra, 1)
			}
			// A render or report on show takes the whole body: the Overview rows above
			// the pane give way, so the pane leaves its row for the detail.
			if collapse = m.renderOn() > 0 || m.reportOn() > 0; collapse {
				detail = m.paneLines(mainW, max(h-4, 1), status)
				rowStarts, rowEnds = nil, nil
			} else {
				rowStarts, rowEnds = nil, nil // the pane's lines move the rows below it
				// Four columns in, the pane sits inside its row (S106).
				pane := m.paneLinesAs(max(mainW-len(indent), 1), paneHeight, status, true)
				for i := range pane {
					if pane[i] != "" {
						pane[i] = indent + pane[i]
					}
				}
				at := ov.paneAt
				if at < 0 {
					at = ov.selEnd // the pane's run left the rows: keep it under the cursor's row and its own lines (S146)
				}
				at = min(max(at, -1), len(body)-1)
				body = append(append(append([]string(nil), body[:at+1]...), pane...), body[at+1:]...)
				detail = nil
				// Scroll to the pane's last line; its row is a few lines above.
				ov.sel = at + len(pane)
			}
		} else if status != "" {
			detail = wrapText(status, max(mainW-len(indent), 1))
			if m.confirm != nil && m.confirm.verb == "cleanup" {
				detail = m.confirm.cleanupConfirmLines(max(mainW-len(indent), 1), max(h-7, 1))
			}
			for i := range detail {
				detail[i] = indent + detail[i]
			}
		}
		selectedLine = ov.sel
		selExtra = ov.selExtra
	}
	hasDetail := false
	for _, line := range detail {
		if strings.TrimSpace(line) != "" {
			hasDetail = true
			break
		}
	}
	bodyH = max(h-4, 1)
	if collapse && hasDetail {
		// No body: the bar, a rule, the pane, a rule and the status line.
		detail = detail[:min(len(detail), max(h-4, 1))]
		body, bodyH, footer = nil, 0, nil
	} else if hasDetail {
		detail = detail[:min(len(detail), max(h-6, 1))]
		bodyH = max(h-5-len(detail), 1)
	} else {
		detail = nil
	}
	if len(footer) > 0 {
		// The hints stay below the scrolling body; they never take more than half of it.
		if len(footer) > bodyH/2 && footer[0] == "" {
			footer = footer[1:]
		}
		footer = footer[:min(len(footer), max(bodyH/2, 1))]
		bodyH = max(bodyH-len(footer), 1)
	}
	rowLine := selectedLine // the selected row's own line, before the ready row's commands
	if overviewBody {
		if r, ok := m.selectedRow(); ok && r.ready && m.pane == nil {
			// The row's own lines: its commands, and the note under a
			// cleanup-failed row.
			below := len(r.commands)
			if r.note != "" {
				below++
			}
			if bodyH >= below+2 {
				selectedLine += below
			}
		}
		// A Running run's second line scrolls into view with its row (S145).
		if selExtra > 0 && m.pane == nil && bodyH >= 3 {
			selectedLine += selExtra
		}
	}

	// The last row brings the lines after it into view while they fit, so the
	// sections below it, empty or not, can be scrolled to (S151).
	if overviewBody && m.pane == nil && len(rowStarts) > 0 && rowLine == rowStarts[len(rowStarts)-1] {
		if trailing := len(body) - 1 - rowLine; trailing > 0 && bodyH >= trailing+2 {
			selectedLine = max(selectedLine, len(body)-1)
		}
	}
	if selectedLine >= 0 {
		start = windowStart(selectedLine, len(body), bodyH)
		if rowLine >= 0 && selectedLine > rowLine && start > rowLine {
			// The bump to the row's second line pushed its first line out of a
			// window too small for both with the markers: the row wins (S150).
			start = windowStart(rowLine, len(body), bodyH)
		}
		if top := m.pageTop; top.on {
			// A page down left the window at its first unseen row. Keep it while
			// the cursor is inside; the last page ends flush with the body.
			from := min(top.line, windowStart(len(body)-1, len(body), bodyH))
			hi, _, _ := span(len(body), from, bodyH)
			if top.view == m.view && top.active == m.active && m.pane == nil && !m.showHelp && bodyH > 0 && rowLine >= from && selectedLine < hi {
				start = from
			} else {
				m.pageTop = pagerTop{}
			}
		}
	}
	cue := ""
	if m.view == roadmapView && m.itemPane == nil && m.launch == nil {
		items := m.roadmapItems()
		if m.roadmapLift.cursor != clampCursor(m.roadmapCursor, len(items)) {
			m.roadmapLift = struct{ cursor, lines int }{}
		}
		m.roadmapLift.lines = min(m.roadmapLift.lines, start)
		start -= m.roadmapLift.lines
		if m.roadmapLift.lines > 0 && len(items) > 0 {
			cue = "cursor: " + items[clampCursor(m.roadmapCursor, len(items))].ID
		}
	}
	if m.showHelp {
		cue = ""
		start = min(max(m.helpOffset, 0), windowStart(len(body)-1, len(body), bodyH))
	}
	if scrolls && m.launch != nil && bodyH > 0 {
		// The confirm's window starts at its own line, so each up or down moves
		// the view by a line; the last window ends flush with the body.
		last := windowStart(len(body)-1, len(body), bodyH)
		start = min(max(scrollTop, 0), last)
		m.launch.confirmLine, m.launch.confirmMax = start, last
	}
	if bodyH > 0 {
		hi, _, _ := span(len(body), start, bodyH)
		m.drawn = drawnRows{lo: start, hi: hi, sel: rowLine, rows: rowStarts, total: len(body), n: bodyH}
		m.recordRowHits(rowStarts, rowEnds, start, hi, len(body), bodyH)
		body = window(body, start, bodyH, th, cue)
	}
	_, horizontal := th.rules(m.cfg.ASCII)
	rule := th.Dim.Render(strings.Repeat(horizontal, mainW))
	bar, tabs := m.viewBarTabs(true)
	trimmed := 0
	if lipgloss.Width(bar) > mainW && strings.HasPrefix(bar, " ") {
		bar = bar[1:] // the longer first tab still fits an 80 column screen
		trimmed = 1
	}
	if lipgloss.Width(bar) > mainW {
		// The Questions count is the first thing to go: the tab names matter more.
		bar, tabs = m.viewBarTabs(false)
		trimmed = 0
		if lipgloss.Width(bar) > mainW && strings.HasPrefix(bar, " ") {
			bar = bar[1:]
			trimmed = 1
		}
	}
	m.recordTabHits(tabs, sideW-trimmed, sideW+mainW)
	main := []string{bar, rule}
	main = append(main, body...)
	main = append(main, footer...)
	if len(detail) > 0 && bodyH > 0 {
		main = append(main, rule)
	}
	main = append(main, detail...)
	main = append(main, rule, m.hintLine(mainW), m.statusLine(mainW))
	if len(main) > termH {
		main = main[:termH]
	}
	side := m.sidebar(sideW, termH)
	clipStyle := lipgloss.NewStyle().MaxWidth(w)
	for i := range main {
		line := main[i]
		if sideW > 0 {
			line = side[i] + line
		}
		main[i] = clipStyle.Render(line)
	}
	return strings.Join(main, "\n")
}

// drawnRows is the window of body lines the last screen drew, lines lo up to
// hi, and the body line of the row under the cursor (-1 when none is drawn).
type drawnRows struct {
	lo, hi, sel int
	total, n    int   // body's total line count and window height, including markers
	rows        []int // the body line each row starts on; nil when the screen has no row list
}

// mouseHits is where the last screen drew what a left click picks (S66): the
// view tabs on screen row 0, the sidebar entries, and the rows of the list.
// A hit is a range of screen rows or columns, so a click lands on what is drawn.
type mouseHits struct {
	sideW    int       // the sidebar's width: a click left of it is the sidebar's
	tabs     []tabHit  // a view tab, by screen columns
	side     []sideHit // a sidebar entry, by screen row
	rows     []rowHit  // a list row, by screen rows
	rowCount int       // the rows the screen lists, drawn or not; a click needs the cursor's list to agree
}

// tabHit is a view tab: the screen columns x0 up to x1.
type tabHit struct{ view, x0, x1 int }

// sideHit is a sidebar entry (a registry index, runningEntry or needsEntry) and its screen row.
type sideHit struct{ y, entry int }

// rowHit is a list row, the cursor row at index row, on the screen rows y0 to y1 (both included).
type rowHit struct{ y0, y1, row int }

// recordTabHits keeps the tabs at their screen columns: origin is the column
// the bar's first column is drawn at, and limit the first column past the bar.
func (m *Model) recordTabHits(tabs []tabHit, origin, limit int) {
	for _, t := range tabs {
		t.x0, t.x1 = origin+t.x0, min(origin+t.x1, limit)
		if t.x0 < t.x1 {
			m.hits.tabs = append(m.hits.tabs, t)
		}
	}
}

// recordRowHits keeps the screen rows each list row is drawn on. starts and
// ends are the body lines a row begins and ends on (a row with no end is one
// line); the window shows body lines from to up to hi, below the two rows of
// the bar and its rule and under a "lines above" marker when it has one. It is
// the same window the screen draws (total lines, n of them in the window), so a
// click lands on the drawn row (S151).
func (m *Model) recordRowHits(starts, ends []int, lo, hi, total, n int) {
	m.hits.rowCount = len(starts)
	top := 2 - lo // the screen row of body line 0, were the window to reach it
	if _, above, _ := span(total, lo, n); above {
		top++ // the marker takes the window's first screen row
	}
	for i, s := range starts {
		e := s
		if i < len(ends) {
			e = max(ends[i], s)
		}
		s, e = max(s, lo), min(e, hi-1)
		if s <= e {
			m.hits.rows = append(m.hits.rows, rowHit{y0: top + s, y1: top + e, row: i})
		}
	}
}

func (m *Model) sidebar(w, h int) []string {
	header := m.cfg.Theme.Title.Render("ork")
	version := ""
	if w > 12 {
		version = lipgloss.NewStyle().MaxWidth(w - 12).Render(m.cfg.Version)
	}
	if version != "" {
		header += " " + m.cfg.Theme.Dim.Render(version)
	}
	lines := []string{header}
	nav := m.navigation()
	if len(m.projects) == 0 {
		nav = nil
	}
	slots := max(h-3, 1)
	start := 0
	selected := 0
	for i, n := range nav {
		if n == m.active {
			selected = i
		}
	}
	if selected >= slots {
		start = selected - slots + 1
	}
	end := min(start+slots, len(nav))
	numbers := map[int]int{} // registry index to the number the number key takes
	for i, idx := range m.numberedProjects() {
		numbers[idx] = i + 1
	}
	for _, idx := range nav[start:end] {
		label := "Needs you"
		badge := ""
		marker := " "
		dim := false
		switch idx {
		case runningEntry:
			label = "Running"
			aggregate := *m
			aggregate.active = runningEntry
			n := aggregate.liveRunCount()
			badge = fmt.Sprintf(" %d", n)
			// With nothing running the entry stays, dim, so no row moves.
			dim = n == 0
		case needsEntry:
			aggregate := *m
			aggregate.active = needsEntry
			needs, _ := aggregate.rows()
			badge = fmt.Sprintf(" %d", len(needs))
		}
		if idx >= 0 {
			p := m.projects[idx]
			label = p.reg.Name
			setup := p.setup() || p.snap.Unavailable
			dim = setup
			if p.snap.Unavailable {
				badge = " removed"
			} else if setup {
				badge = " no slicer"
			} else {
				if p.needs() > 0 {
					badge = fmt.Sprintf(" %d", p.needs())
				}
				if p.running {
					marker = "*"
				}
			}
			if m.refreshing(p.reg.Name) {
				marker = "~"
			}
		}
		// A project muted with --mute (adj 1164, ui.muted-project-sidebar-cue) ends
		// its row with a dim x; a project with its bell off (adj 702,
		// ui.muted-bell-cue) ends it with a dim m. Either cue takes one column, so
		// its label gives up one. A muted project shows the x only.
		cue := ""
		if idx >= 0 {
			switch {
			case m.projects[idx].reg.Muted:
				cue = "x"
			case !m.projects[idx].reg.BellOn():
				cue = "m"
			}
		}
		room := w - 4
		if cue != "" {
			room--
		}
		// The name gives way first. With 3 or more columns for it, or when it
		// fits, it ends in "..." as clip does; with fewer it is cut with no
		// ellipsis, and the badge is cut from the right only when it alone is
		// wider than the room (S688, adj 733). So the marker and the cue
		// keep their columns at every width.
		avail := room - lipgloss.Width(badge)
		if avail >= 3 || lipgloss.Width(label) <= avail {
			label = clip(label, max(avail, 1))
		} else {
			label = cutWidth(label, max(avail, 0))
			badge = cutWidth(badge, room)
		}
		label += strings.Repeat(" ", max(room-lipgloss.Width(label)-lipgloss.Width(badge), 0)) + badge + marker
		if cue != "" {
			if idx != m.active && !dim {
				cue = m.cfg.Theme.Dim.Render(cue)
			}
			label += cue
		}
		// A number takes the selection arrow's place on a project row, and 0
		// on Needs you; the selected row shows the number, then the arrow
		// (1>ork). A dim row is dimmed whole, so its number is not styled
		// twice.
		prefix := "  "
		number := -1 // the Running entry has none
		if idx >= 0 && numbers[idx] > 0 {
			number = numbers[idx]
		} else if idx == needsEntry {
			number = 0
		}
		if number >= 0 {
			prefix = strconv.Itoa(number) + " "
			if !dim {
				prefix = m.cfg.Theme.Dim.Render(strconv.Itoa(number)) + " "
			}
		}
		if idx == m.active {
			prefix = "> "
			if number >= 0 {
				prefix = strconv.Itoa(number) + ">"
			}
		}
		label = prefix + label
		switch {
		case idx == m.active && dim:
			label = m.cfg.Theme.TabActive.Faint(true).Render(label)
		case idx == m.active:
			label = m.cfg.Theme.TabActive.Render(label)
		case dim:
			label = m.cfg.Theme.Dim.Render(label)
		}
		if w > 0 {
			m.hits.side = append(m.hits.side, sideHit{y: len(lines), entry: idx})
		}
		lines = append(lines, label)
	}
	hidden := start + len(nav) - end
	if hidden > 0 {
		lines = append(lines, fmt.Sprintf("  +%d more", hidden))
	}
	if m.filtering || m.filter != "" {
		lines = append(lines, "/"+m.filter)
	}
	for len(lines) < h {
		lines = append(lines, "")
	}
	lines = lines[:h]
	vertical, _ := m.cfg.Theme.rules(m.cfg.ASCII)
	for i, l := range lines {
		l = lipgloss.NewStyle().MaxWidth(max(w-1, 1)).Render(l)
		lines[i] = l + strings.Repeat(" ", max(w-lipgloss.Width(l)-1, 0)) + vertical
	}
	return lines
}

// cutWidth cuts s from the right to at most n display columns, with no ellipsis.
func cutWidth(s string, n int) string {
	r := []rune(s)
	for len(r) > 0 && lipgloss.Width(string(r)) > n {
		r = r[:len(r)-1]
	}
	return string(r)
}

// views is the view bar, in order (ui.view-list). A view that is not built yet is
// drawn dim, and tab and shift+tab skip it. Each later slice sets built when its
// view lands.
var views = []struct {
	name  string
	built bool
}{
	{"Overview", true},
	{"Questions", true},
	{"Waves", true},
	{"Roadmap", true},
	{"Decisions", true},
}

// viewHidden reports whether the selected sidebar entry leaves view i off the
// bar. *Proposed* (S262): the Running entry shows only the Overview and
// Questions; every other entry shows every view.
func (m *Model) viewHidden(i int) bool {
	return m.active == runningEntry && i != 0 && i != questionsView
}

// viewShown reports whether tab and shift+tab stop at view i and the bar draws it.
func (m *Model) viewShown(i int) bool { return views[i].built && !m.viewHidden(i) }

// viewBar lists the views. The active view uses ViewActive. A view that is not
// built yet is drawn dim with the separators before it; a built view that is not
// active is plain. A view the entry hides is not drawn at all.
func (m *Model) viewBar() string {
	bar, _ := m.viewBarTabs(true)
	return bar
}

// viewBarTabs is the bar with or without the Questions count (S149), and the
// columns each drawn tab takes in it, for the clicks of S66.
func (m *Model) viewBarTabs(count bool) (string, []tabHit) {
	th := m.cfg.Theme
	var tabs []tabHit
	var b strings.Builder
	var idle string // separators and unbuilt names not yet drawn, drawn as one dim run
	flush := func() {
		if idle != "" {
			b.WriteString(th.ViewIdle.Render(idle))
			idle = ""
		}
	}
	b.WriteString(" ")
	drawn := 0
	for i, v := range views {
		if m.viewHidden(i) {
			continue
		}
		if i == 0 && m.active == runningEntry {
			v.name = "Overview (Running)" // the Running entry is the Overview, narrowed
		}
		tail := "" // the Questions count, in the Badge style (S152)
		if i == questionsView {
			// The Questions tab counts the rows Enter opens there (S149).
			if n := len(m.selectableQuestions()); count && n > 0 {
				tail = " " + th.Badge.Render(strconv.Itoa(n))
			}
		}
		if drawn > 0 {
			vertical, _ := th.rules(m.cfg.ASCII)
			idle += " " + vertical + " "
		}
		drawn++
		switch {
		case len(m.projects) == 0:
			idle += v.name + tail
		case i == m.view:
			flush()
			start := lipgloss.Width(b.String())
			b.WriteString(th.ViewActive.Render(v.name) + tail)
			tabs = append(tabs, tabHit{view: i, x0: start, x1: lipgloss.Width(b.String())})
		case v.built:
			flush()
			start := lipgloss.Width(b.String())
			b.WriteString(v.name + tail)
			tabs = append(tabs, tabHit{view: i, x0: start, x1: lipgloss.Width(b.String())})
		default:
			idle += v.name + tail
		}
	}
	flush()
	return b.String(), tabs
}

// statusLine shows the project count, the last refresh and the number of
// projects still refreshing. The token sparkline waits for S07 and the daemon figures for S03.
func (m *Model) statusLine(w int) string {
	count := m.registeredProjectCount()
	noun := "projects"
	if count == 1 {
		noun = "project"
	}
	refreshed := "never"
	if !m.lastRefresh.IsZero() {
		refreshed = m.lastRefresh.Format("15:04:05")
	}
	fields := []string{fmt.Sprintf("%d %s", count, noun)}
	if m.mouse {
		// Right after the count, so a narrow line drops the refresh time first and
		// the cue that text selection is off stays (S66).
		fields = append(fields, "mouse on")
	}
	if count > 0 {
		fields = append(fields, "refreshed "+refreshed)
	}
	if pending := m.poller.Pending(); pending > 0 {
		fields = append(fields, fmt.Sprintf("pending %d", pending))
	}
	if r, ok := m.selectedRow(); ok && r.ready && r.merged {
		fields = append(fields, "c clean up")
	}
	// Every daemon snapshot carries global activity, including other projects.
	status := &daemon.StatusResult{}
	for _, project := range m.projects {
		status.RolesRunning = status.RolesRunning || project.snap.RolesRunning
		status.Projects = append(status.Projects, daemon.ProjectStatus{
			SelfHost: project.snap.SelfHost, BehindMain: project.snap.BehindMain,
			BuildCommand: project.snap.Project.BuildCommand,
			Rebuild:      project.snap.Rebuild,
		})
	}
	notices := 0 // the daemon notice, which stays first
	daemonBuild := m.daemonBuild
	if daemonBuild == "" {
		daemonBuild = m.cfg.DaemonBuild
	}
	if notice := daemon.RebuildNotice(status); notice != "" {
		// The daemon is draining for its own rebuild, or the rebuild failed (S431).
		// It says why runs wait, and it replaces the behind notice while it shows.
		if lipgloss.Width(" "+notice) > w {
			notice = strings.SplitN(notice, ":", 2)[0]
		}
		fields = append([]string{m.cfg.Theme.Warn.Render(notice)}, fields...)
		notices = 1
	} else if notice := daemon.BehindWarning(status); notice != "" {
		if lipgloss.Width(" "+notice) > w {
			rebuild := strings.HasSuffix(notice, "--rebuild")
			notice = "behind main: ork daemon restart"
			if rebuild {
				notice += " --rebuild"
			}
		}
		fields = append([]string{m.cfg.Theme.Warn.Render(notice)}, fields...)
		notices = 1
	} else if (m.cfg.BuildID != "" || m.cfg.DaemonBuild != "") && daemon.StaleBuild(m.cfg.BuildID, daemonBuild) {
		// Empty builds are the seam for runs with no daemon info (tests).
		// The behind notice replaces the stale marker while it is shown.
		fields = append([]string{m.cfg.Theme.Warn.Render("restart daemon")}, fields...)
		notices = 1
	}
	// A vendor that the daemon remembers as out comes next after the daemon
	// notices (S169), so a narrow line drops the other fields first.
	var out []string
	for _, v := range m.vendorsOut() {
		out = append(out, m.cfg.Theme.Warn.Render(v.Vendor+" out until "+v.UntilText()))
	}
	fields = slices.Insert(fields, notices, out...)
	line := " " + strings.Join(fields, " | ")
	for len(fields) > 1 && lipgloss.Width(line) > w {
		fields = fields[:len(fields)-1]
		line = " " + strings.Join(fields, " | ")
	}
	// A drop that removed vendor fields leaves a "+N out" cue, so the owner knows
	// that an out mark is hidden. It must fit: kept vendor fields give way to it
	// and count in N (S322, adj 690).
	if hidden := max(0, notices+len(out)-len(fields)); hidden > 0 {
		kept := fields
		for {
			cue := m.cfg.Theme.Warn.Render(fmt.Sprintf("+%d out", hidden))
			fields = append(slices.Clone(kept), cue)
			line = " " + strings.Join(fields, " | ")
			if lipgloss.Width(line) <= w || len(kept) <= max(notices, 1) {
				break
			}
			kept = kept[:len(kept)-1]
			hidden++
		}
	}
	if m.sidebarHidden && m.cfg.Version != "" && lipgloss.Width(line)+1+lipgloss.Width(m.cfg.Version) <= w {
		line += strings.Repeat(" ", w-lipgloss.Width(line)-lipgloss.Width(m.cfg.Version)) + m.cfg.Theme.Dim.Render(m.cfg.Version)
	}
	return lipgloss.NewStyle().MaxWidth(max(w, 1)).Render(line)
}

// vendorsOut is the vendors that the daemon remembers as out, once each, sorted
// by vendor. Every snapshot carries the same global list (S169).
func (m *Model) vendorsOut() []source.VendorOut {
	seen := map[string]bool{}
	var out []source.VendorOut
	for _, project := range m.projects {
		for _, v := range project.snap.VendorsOut {
			if !seen[v.Vendor] {
				seen[v.Vendor] = true
				out = append(out, v)
			}
		}
	}
	slices.SortFunc(out, func(a, b source.VendorOut) int { return strings.Compare(a.Vendor, b.Vendor) })
	return out
}

// hintLine is the line above the status line: the keys that work now, from
// contextHelp. Whole hints drop by priority, then return at their original
// positions when spare columns fit them (S149).
func (m *Model) hintLine(w int) string {
	entries := m.contextHints()
	visible := make([]bool, len(entries))
	for i := range visible {
		visible[i] = true
	}
	var dropped []int
	join := func() string {
		var hints []string
		for i, e := range entries {
			if !visible[i] {
				continue
			}
			h := e.b.Help()
			if h.Key == "" {
				// A note with no key (a pane read-only) takes the screen's Dim style (S152).
				hints = append(hints, m.cfg.Theme.Dim.Render(h.Desc))
				continue
			}
			if h.Desc == "" {
				// A key with no words (the narrowest scroll hint, S535).
				hints = append(hints, h.Key)
				continue
			}
			hints = append(hints, strings.TrimSpace(h.Key+" "+lipgloss.NewStyle().Faint(true).Render(h.Desc)))
		}
		return strings.Join(hints, "; ")
	}
	room := max(w-1, 1)
	line := join()
	for lipgloss.Width(line) > room {
		// The hint that matters least goes first (the highest drop, the
		// rightmost of a tie); the way out has drop 0 and stays.
		at := -1
		for i, e := range entries {
			if visible[i] && e.drop > 0 && (at < 0 || e.drop >= entries[at].drop) {
				at = i
			}
		}
		if at < 0 {
			break
		}
		visible[at] = false
		dropped = append(dropped, at)
		line = join()
	}
	// Refill spare columns in priority order, preserving the original positions.
	sort.Slice(dropped, func(i, j int) bool {
		a, b := dropped[i], dropped[j]
		if entries[a].drop == entries[b].drop {
			return a < b
		}
		return entries[a].drop < entries[b].drop
	})
	for _, at := range dropped {
		visible[at] = true
		candidate := join()
		if lipgloss.Width(candidate) <= room {
			line = candidate
		} else {
			visible[at] = false
		}
	}
	if line == "" {
		return ""
	}
	return clip(" "+line, w)
}

// packHints joins as many keys with "; " as fit on each line. An individual
// hint may exceed w; helpLines wraps it without losing any words.
func packHints(hints []string, w int) []string {
	var lines []string
	line := ""
	for _, h := range hints {
		switch {
		case line == "":
			line = h
		case lipgloss.Width(line)+2+lipgloss.Width(h) <= w:
			line += "; " + h
		default:
			lines = append(lines, line)
			line = h
		}
	}
	if line != "" {
		lines = append(lines, line)
	}
	return lines
}

// wrapHelpLine keeps hints together before falling back to word wrapping an
// oversized hint. Continuations hang two spaces; prose notes wrap as sentences.
func wrapHelpLine(line string, w int) []string {
	w = max(w, 1)
	hang := strings.Repeat(" ", min(2, w-1))
	hints := []string{line}
	if !strings.HasPrefix(line, "Waves:") && !strings.HasPrefix(line, "Decisions:") {
		hints = strings.Split(line, "; ")
		for i := 0; i < len(hints)-1; i++ {
			hints[i] += ";"
		}
	}
	var out []string
	prefix, current := "", ""
	flush := func() {
		out = append(out, prefix+current)
		prefix, current = hang, ""
	}
	for _, hint := range hints {
		room := w - len(prefix)
		if current != "" {
			if lipgloss.Width(current)+1+lipgloss.Width(hint) <= room {
				current += " " + hint
				continue
			}
			flush()
			room = w - len(prefix)
		}
		for lipgloss.Width(hint) > room {
			part := wrapText(hint, room)[0]
			current = part
			flush()
			hint = strings.TrimLeft(strings.TrimPrefix(hint, part), " ")
			room = w - len(prefix)
		}
		current = hint
	}
	flush()
	return out
}

// helpLines is the key list shown in place of the Overview.
func (m *Model) helpLines(w, bodyH int) []string {
	th := m.cfg.Theme
	group, expand, all := m.keys.NextGroup.Help(), m.keys.Expand.Help(), m.keys.ExpandAll.Help()
	expandAllWithGroup := m.view != roadmapView &&
		lipgloss.Width(group.Key+" "+group.Desc+"; "+all.Key+" "+all.Desc) <= w &&
		lipgloss.Width(expand.Key+" "+expand.Desc+"; "+all.Key+" "+all.Desc) > w
	lines := []string{th.Heading.Render("Keys")}
	if m.view == wavesView {
		lines = append(lines, "Waves: A shows all waves. A again shows first 3. <S65: shares files with S65, an earlier item. w saves the ticked items; L lists saved waves.")
	}
	if m.view == decisionsView {
		lines = append(lines, "Decisions: left/right switch tabs; [ and ] switch projects or entries.")
	}
	var actionHints []string
	refresh, filter := "", ""
	for _, group := range m.keys.FullHelp() {
		for _, binding := range group {
			h := binding.Help()
			// Roadmap edits share a compact line. The Running space keys
			// have no action on the Roadmap and need no row in its help.
			if h == m.keys.Park.Help() || h == m.keys.MoveDown.Help() || h == m.keys.MoveUp.Help() ||
				h == m.keys.MatrixEdit.Help() || h == m.keys.MatrixAdd.Help() || h == m.keys.MatrixRemove.Help() || h == m.keys.MatrixMove.Help() || h == m.keys.MatrixRule.Help() ||
				(m.view == roadmapView && h == m.keys.Expand.Help()) {
				continue
			}

			if h == m.keys.Owner.Help() || h == m.keys.Report.Help() || h == m.keys.NextView.Help() {
				continue
			}
			if h == m.keys.PrevView.Help() {
				next := m.keys.NextView.Help()
				lines = append(lines, next.Key+" "+next.Desc+"; "+h.Key+" "+h.Desc)
				continue
			}
			if h == m.keys.Next.Help() {
				p := m.keys.Prev.Help()
				lines = append(lines, h.Key+" "+h.Desc+"; "+p.Key+" "+p.Desc)
				continue
			}
			if h == m.keys.Prev.Help() {
				continue
			}
			// ctrl+u clears a field: it shares the scroll keys' line (S152).
			if h == m.keys.ScrollDown.Help() {
				lines = append(lines, h.Key+" "+h.Desc+"; ctrl+u clears a field")
				continue
			}
			// Refresh shares the quit line, and the filter and sidebar keys one
			// line, so the help keeps its last line with ctrl+d/u added (S149).
			if h == m.keys.Refresh.Help() {
				if !m.matrixPaneOpen() { // r edits a rule there
					refresh = h.Key + " " + h.Desc + "; "
				}
				continue
			}
			if h == m.keys.Add.Help() {
				r, mouse := m.keys.Remove.Help(), m.keys.Mouse.Help()
				// M shares the project-edit line, so the help keeps its length (S66).
				lines = append(lines, h.Key+" "+h.Desc+"; "+r.Key+" "+r.Desc+"; "+mouse.Key+" "+mouse.Desc)
				continue
			}
			if h == m.keys.Remove.Help() || h == m.keys.Mouse.Help() || h == m.keys.ExpandAll.Help() || h == m.keys.Tick.Help() {
				continue
			}
			// S shares the refresh and quit line, so the help keeps its length (S251).
			if h == m.keys.Settings.Help() {
				continue
			}
			// The two Waves keys share a line, which pays for the expand keys' (S164).
			if h == m.keys.EditLineup.Help() {
				if m.view == roadmapView {
					lines = append(lines, h.Key+" "+h.Desc)
					continue
				}
				tick := m.keys.Tick.Help()
				lines = append(lines, tick.Key+" "+tick.Desc+"; "+h.Key+" "+h.Desc)
				continue
			}
			if h == m.keys.NextGroup.Help() && expandAllWithGroup {
				// The expand-all hint fits beside the group keys at 100x30.
				all := m.keys.ExpandAll.Help()
				lines = append(lines, h.Key+" "+h.Desc+"; "+all.Key+" "+all.Desc)
				continue
			}
			if h == m.keys.Expand.Help() && !expandAllWithGroup {
				lines = append(lines, h.Key+" "+h.Desc+"; "+all.Key+" "+all.Desc)
				continue
			}
			if h == m.keys.Filter.Help() {
				filter = h.Key + " " + h.Desc + "; "
				continue
			}
			if h == m.keys.Sidebar.Help() {
				lines = append(lines, filter+h.Key+" "+h.Desc)
				filter = ""
				continue
			}
			// Share a line so the added answer toggle keeps help and quit
			// visible at the standard terminal height.
			if h == m.keys.Quit.Help() {
				continue
			}
			if h == m.keys.Help.Help() {
				q := m.keys.Quit.Help()
				s := m.keys.Settings.Help()
				lines = append(lines, refresh+q.Key+" "+q.Desc+"; "+h.Key+" "+h.Desc+"; "+s.Key+" settings")
				continue
			}
			if h.Key == m.keys.AllProjects.Help().Key && m.view != decisionsView {
				continue
			}
			// Roadmap note and matrix keys share the launch line so help fits
			// at the standard height. The matrix has no item to note.
			if h == m.keys.OpenSlicerTui.Help() || h == m.keys.Matrix.Help() || h == m.keys.Note.Help() || h == m.keys.New.Help() {
				continue
			}
			if h == m.keys.Launch.Help() && m.view == roadmapView {
				text := "l launch a ready slice (Roadmap)"
				slicerTui := m.itemPane == nil && m.slicerTuiProjectReady()
				if m.itemPane == nil {
					text += "; m matrix"
				}
				if !m.matrixPaneOpen() {
					text += "; N note; n new slice"
				}
				// Keep the compact grouping on short terminals. Full labels
				// wrap and the help scrolls when the body does not fit.
				separate := slicerTui && bodyH >= 25
				if slicerTui && !separate {
					text += "; O slicer tui"
				}
				lines = append(lines, text)
				if m.matrixPaneOpen() {
					lines = append(lines, "e/n/d/m/r edit, add, remove, move a matrix row; edit a rule")
				}
				editHelp := "P park/unpark; J/K move item down/up"
				if separate {
					text := "O slicer tui"
					if m.itemPane == nil {
						text += "; " + editHelp
					}
					lines = append(lines, text)
				} else if m.itemPane == nil {
					lines = append(lines, editHelp)
				}
				continue
			}
			if h == m.keys.Approve.Help() && (m.view == decisionsView || m.view == questionsView) {
				continue
			}
			if m.view == questionsView && m.pane == nil &&
				(h == m.keys.Stop.Help() || h == m.keys.Retry.Help() || h == m.keys.FileSlice.Help() || h == m.keys.Fix.Help() || h == m.keys.Renders.Help() || h == m.keys.Cleanup.Help()) {
				continue
			}
			// Keep the added question keys and quit visible at standard height.
			if h == m.keys.Approve.Help() || h == m.keys.Stop.Help() || h == m.keys.Retry.Help() || h == m.keys.FileSlice.Help() || h == m.keys.Fix.Help() || h == m.keys.Renders.Help() {
				actionHints = append(actionHints, h.Key+" "+h.Desc)
				continue
			}
			if h == m.keys.Answer.Help() && len(actionHints) > 0 {
				if w < 24 {
					lines = append(lines, strings.Join(actionHints, "; ")) // too narrow to pack
				} else {
					lines = append(lines, packHints(actionHints, w)...)
				}
				ownerKeys := "o answer owner finding; p report (run pane)"
				if m.view == 0 {
					// A approves the runs of one wave in start order (S222, *proposed*);
					// on the other views it is all projects or all waves.
					ownerKeys += "; A approve wave"
				}
				lines = append(lines, ownerKeys)
			}
			if m.relayAnswerable() {
				if h == m.keys.PickOption.Help() {
					lines = append(lines, fmt.Sprintf("1-%d pick a ledger option; y answers after confirmation", min(len(m.externalQuestion().Options), 4)))
					continue
				}
				if h == m.keys.FreeAnswer.Help() {
					lines = append(lines, "t type a free ledger answer; enter reviews")
					continue
				}
			}
			if m.decisionPane != nil && m.decisionAnswerable() {
				if h == m.keys.PickOption.Help() {
					if n := min(len(m.decisionPane.record.Options), 4); n > 0 {
						lines = append(lines, fmt.Sprintf("1-%d pick an adj option; y decides after confirmation", n))
					}
					continue
				}
				if h == m.keys.FreeAnswer.Help() {
					lines = append(lines, "t type a free adj answer; enter reviews")
					continue
				}
			}
			lines = append(lines, h.Key+" "+h.Desc)
		}
	}
	available := "Overview, Questions, Waves, Roadmap and Decisions are available."
	if m.active == runningEntry {
		available = "Running has Overview and Questions only."
	}
	lines = append(lines, "", available)
	var wrapped []string
	for _, line := range lines {
		wrapped = append(wrapped, wrapHelpLine(line, w)...)
	}
	lines = wrapped
	mark := brand.Mark(!th.Mono, m.cfg.ASCII)
	if w >= 12 && bodyH >= len(lines)+len(mark)+1 {
		lines = append(append(mark, ""), lines...)
	}
	return lines
}

// span is the part of a body of total lines that a window of n lines shows
// from start: the lines start to hi, and whether a marker line is needed above
// and below. A marker takes the place of a line of the window.
func span(total, start, n int) (hi int, above, below bool) {
	if n < 3 {
		// Too short for markers: the window is just the lines.
		return min(start+n, total), false, false
	}
	avail := n
	above = start > 0
	if above {
		avail--
	}
	below = start+avail < total
	if below {
		avail--
	}
	return min(start+avail, total), above, below
}

// windowStart is the first body line a window of n lines starts at so that
// line sel is shown. It is the first line the window can start at with sel on
// it. sel -1 means no line, and the window starts at the top.
func windowStart(sel, total, n int) int {
	for start := 0; start < sel; start++ {
		if hi, _, _ := span(total, start, n); sel < hi {
			return start
		}
	}
	return max(sel, 0)
}

// window is n lines of body from start. Lines hidden above or below are said
// so on a marker line, and the window is padded to n lines.
func window(lines []string, start, n int, th Theme, note string) []string {
	n = max(n, 1)
	start = min(max(start, 0), max(len(lines)-1, 0))
	hi, above, below := span(len(lines), start, n)
	var out []string
	if above {
		out = append(out, th.Dim.Render(fmt.Sprintf("%s+%d lines above", indent, start)))
	}
	out = append(out, lines[start:hi]...)
	if below {
		marker := fmt.Sprintf("%s+%d more lines", indent, len(lines)-hi)
		if note != "" {
			marker += ", " + note
		}
		out = append(out, th.Dim.Render(marker))
	}
	for len(out) < n {
		out = append(out, "")
	}
	return out
}
