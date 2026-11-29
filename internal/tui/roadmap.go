// SPDX-License-Identifier: GPL-3.0-or-later

package tui

import (
	"context"
	"fmt"
	"math"
	"regexp"
	"strings"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/squalor-xyz/ork/internal/daemon"
	"github.com/squalor-xyz/ork/internal/slicercli"
	"github.com/squalor-xyz/ork/internal/source"
)

const roadmapView = 3

var noteLeadingDate = regexp.MustCompile(`^\*\*([0-9]{4}-[0-9]{2}-[0-9]{2})\*\*`)

type itemPane struct {
	project, id string
	request     uint64
	pending     bool
	detail      *slicercli.Detail
	matrix      *daemon.RolesMatrixResult // the Roadmap's role matrix pane (id matrixPaneID)
	reloading   bool                      // an edit's reload of the matrix is out; the old matrix and offset stay on screen (S226)
	err         error
	offset      int // the first line shown below the heading (Roadmap item pane)
	room        int // the lines of the scrolling part the last draw had
	page        int // the offset step of a page key: the lines of the scrolling part the last draw showed above the "+N more lines" marker
}

type itemShowMsg struct {
	project, id string
	request     uint64
	detail      *slicercli.Detail
	err         error
}

// matrixPaneID is the id of the item pane that shows the role matrix (S168).
const matrixPaneID = "matrix"

type matrixMsg struct {
	project string
	request uint64
	result  *daemon.RolesMatrixResult
	err     error
}

// roadmapPaneOpen reports whether the Roadmap shows an item pane or the role
// matrix pane: the panes that scroll by line, page and to the ends.
func (m *Model) roadmapPaneOpen() bool {
	return m.view == roadmapView && m.itemPane != nil
}

// matrixPaneOpen reports whether the Roadmap shows the role matrix pane.
func (m *Model) matrixPaneOpen() bool {
	return m.view == roadmapView && m.itemPane != nil && m.itemPane.id == matrixPaneID
}

// matrixRefusal is why m does not open the role matrix on the Roadmap: the
// status line text, or "" for a silent refusal. The key refuses by it and the
// hint line lists m only when it does not.
func (m *Model) matrixRefusal() (status string, refused bool) {
	if m.view != roadmapView || m.active < 0 || m.itemPane != nil || m.showHelp || !m.projects[m.active].loaded || m.projects[m.active].snap.Unavailable {
		return "", true
	}
	if m.cfg.Live == nil {
		return "No daemon connection; action unavailable", true
	}
	return "", false
}

// openMatrix opens the read-only role matrix pane of the active project. The
// read runs in the command, as the item pane's does.
func (m *Model) openMatrix() tea.Cmd {
	if status, refused := m.matrixRefusal(); refused {
		if status != "" {
			m.actionStatus = status
		}
		return nil
	}
	m.itemRequest++
	pane := &itemPane{project: m.projects[m.active].reg.Name, id: matrixPaneID, request: m.itemRequest, pending: true}
	m.itemPane = pane
	m.actionStatus = ""
	live, project, request := m.cfg.Live, pane.project, pane.request
	return func() tea.Msg {
		result, err := live.RolesMatrix(context.Background(), project)
		return matrixMsg{project: project, request: request, result: result, err: err}
	}
}

// scrollRoadmapPane moves the item pane or the matrix pane by a line (j, k), a
// page (pgdown, pgup) or to an end (g, G), as the Waves item pane does; ctrl+d
// and ctrl+u are scrollHalf's. A load or a resize clamps an offset past the end
// (clampPaneOffset) and the draw does too (scrollItemPane).
func (m *Model) scrollRoadmapPane(msg tea.KeyPressMsg) {
	pane := m.itemPane
	if m.specDraft != nil {
		pane = m.specDraft.pane // the draft view scrolls by itself (S179)
	}
	switch {
	case key.Matches(msg, m.keys.First):
		pane.offset = 0
	case key.Matches(msg, m.keys.Last):
		pane.offset = math.MaxInt32
	case key.Matches(msg, m.keys.RowNext):
		pane.offset++
	case key.Matches(msg, m.keys.RowPrev):
		pane.offset = max(pane.offset-1, 0)
	case key.Matches(msg, m.keys.PageDown):
		pane.offset += max(pane.page, 1)
	case key.Matches(msg, m.keys.PageUp):
		pane.offset = max(pane.offset-max(pane.page, 1), 0)
	}
}

func (m *Model) roadmapItems() []slicercli.Item {
	if m.active < 0 {
		return nil
	}
	s := m.projects[m.active].snap
	if s.Items.Err != nil {
		return nil
	}
	return s.Items.Value
}

func (m *Model) openItem() tea.Cmd {
	if m.active < 0 {
		return nil
	}
	items := m.roadmapItems()
	i := clampCursor(m.roadmapCursor, len(items))
	if i < 0 || m.showHelp || m.itemPane != nil {
		return nil
	}
	m.itemRequest++
	pane := &itemPane{project: m.projects[m.active].reg.Name, id: items[i].ID, request: m.itemRequest, pending: true}
	m.itemPane = pane
	live := m.cfg.Live
	if live == nil {
		pane.pending = false
		pane.err = fmt.Errorf("No daemon connection; detail unavailable")
		return nil
	}
	project, id, request := pane.project, pane.id, pane.request
	return func() tea.Msg {
		detail, err := live.ItemShow(context.Background(), project, id)
		return itemShowMsg{project: project, id: id, request: request, detail: detail, err: err}
	}
}

// clampPaneOffset clamps the stored offset of the open Roadmap pane (item,
// matrix or spec draft) to the lines it has at the current width and height. It
// runs when the pane's content loads and when the window changes, so the offset
// does not stay past the end until the next draw (adj 710). The draw keeps its
// own clamp (scrollItemPane). It lays the pane out as the draw does and drops the
// lines.
func (m *Model) clampPaneOffset() {
	if m.view != roadmapView || m.itemPane == nil || m.active < 0 || !m.projects[m.active].loaded {
		return
	}
	w, _, sideW := m.layoutSize()
	m.roadmap(max(w-sideW, 1))
}

// scrollItemPane keeps the heading of the item pane and shows the rest from
// the pane's offset, as the Waves item pane does. It notes how many lines the
// scrolling part has for ctrl+d and ctrl+u (S152).
func (m *Model) scrollItemPane(pane *itemPane, out *overviewView, head int) {
	_, total := m.decisionPage()
	visible := max(total-head, 1)
	pane.room = visible
	// The window starts at line 0, so only the "+N more lines" marker takes a
	// line. span draws no marker below 3 lines, but the heading is at least a
	// line, so then visible is 1 and the step is 1 either way.
	pane.page = max(visible-1, 1)
	pane.offset = min(pane.offset, max(len(out.body)-head-visible, 0))
	out.body = append(out.body[:head:head], out.body[head+pane.offset:]...)
}

// hangWrap wraps text with its first line at first columns and the lines that
// follow at rest columns, which leaves room for the hang the caller adds under
// the first line. The words break as wrapText breaks them. A newline starts a
// paragraph: the first wraps as above and every later one at rest columns.
func hangWrap(text string, first, rest int) []string {
	text = strings.NewReplacer("\r\n", "\n", "\r", "\n").Replace(text)
	head, tail, more := strings.Cut(text, "\n")
	lines := wrapText(head, first)
	if len(lines) >= 2 {
		remainder := strings.TrimLeft(strings.TrimPrefix(head, lines[0]), " ")
		lines = append(lines[:1:1], wrapText(remainder, rest)...)
	}
	if more {
		lines = append(lines, wrapText(tail, rest)...)
	}
	return lines
}

// matrixLines draws the role matrix pane's body: ork's section first, with the
// words of each row's use dim and a skipped row in the warning colour, then
// slicer's text as it prints it. The text is daemon.FormatMatrixOrkFirst (the
// CLI prints slicer's text first). A wrapped line hangs two spaces under its
// first line, so each table row and each rule bullet stands out.
func (m *Model) matrixLines(out *overviewView, r *daemon.RolesMatrixResult, w int) {
	th := m.cfg.Theme
	for i, text := range daemon.FormatMatrixOrkFirst(r) {
		ork := i >= 1 && i <= len(r.Rows) // the rows of ork's section; line 0 is its heading
		for j, line := range hangWrap(text, max(w-2, 1), max(w-4, 1)) {
			switch {
			case ork:
				style := th.Dim
				if strings.Contains(r.Rows[i-1].Use, "skipped") {
					style = th.Warn.Bold(th.Mono)
				}
				if head, use, ok := strings.Cut(line, ": "); ok && j == 0 {
					line = head + ": " + style.Render(use)
				} else if j > 0 {
					line = style.Render(line)
				}
			case strings.HasPrefix(text, "#"):
				line = th.Heading.Render(line)
			}
			if j > 0 {
				line = "  " + line
			}
			out.body = append(out.body, indent+line)
		}
	}
}

// roadmap renders only snapshot state; detail reads run in openItem's command.
func (m *Model) roadmap(w int) overviewView {
	th := m.cfg.Theme
	out := overviewView{sel: -1}
	add := func(text string) {
		for _, line := range wrapText(text, max(w-2, 1)) {
			out.body = append(out.body, indent+line)
		}
	}
	heading := func(text string) {
		for _, line := range wrapText(text, max(w, 1)) {
			out.body = append(out.body, th.Heading.Render(line))
		}
	}
	if m.active < 0 {
		add("Select a project to see its roadmap.")
		return out
	}
	p := m.projects[m.active]
	if !p.loaded {
		add("pending: waiting for the first reply")
		return out
	}
	if pane := m.itemPane; pane != nil && pane.id == matrixPaneID {
		heading("Role matrix  (esc returns)")
		head := len(out.body)
		switch {
		case pane.pending:
			add("pending: roles.matrix")
		case pane.err != nil:
			add(actionError(pane.err))
		case pane.matrix != nil:
			m.matrixLines(&out, pane.matrix, w)
		default:
			add("No role matrix returned")
		}
		m.scrollItemPane(pane, &out, head)
		return out
	}
	if st := m.specDraft; st != nil && m.itemPane != nil {
		heading("Spec draft " + st.item + "  (esc returns)")
		head := len(out.body)
		switch {
		case st.pending:
			add("pending: spec.draft (the role reads the checkout; this can take minutes)")
		case st.err != nil:
			add(actionError(st.err))
		case st.result != nil:
			m.specDraftLines(&out, st, w)
		default:
			add("No draft returned")
		}
		m.scrollItemPane(st.pane, &out, head)
		return out
	}
	if pane := m.itemPane; pane != nil {
		heading("Item " + pane.id + "  (esc returns)")
		head := len(out.body)
		switch {
		case pane.pending:
			add("pending: item.show")
		case pane.err != nil:
			add(actionError(pane.err))
		case pane.detail != nil:
			d := pane.detail
			if d.Slice != nil {
				spec := d.Slice
				heading(spec.Title)
				add("Size: " + spec.Size)
				for _, lead := range spec.Lead {
					add(lead)
				}
				for _, section := range spec.Sections {
					heading(section.Heading)
					add(section.Body)
				}
			} else {
				heading(d.Title)
				add("Size: " + d.Fields.Size)
			}
			if len(d.Notes) > 0 {
				heading(fmt.Sprintf("Notes (%d)", len(d.Notes)))
				for _, note := range d.Notes {
					note = noteLeadingDate.ReplaceAllString(note, "$1")
					for i, line := range wrapText(note, max(w-4, 1)) {
						prefix := "- "
						if i > 0 {
							prefix = "  "
						}
						out.body = append(out.body, indent+prefix+line)
					}
				}
			}
		default:
			add("No item detail returned")
		}
		m.scrollItemPane(pane, &out, head)
		return out
	}
	s := p.snap
	showError := func(part string, err error) {
		code, msg := errParts(err)
		row := errRow{code: code, parts: []string{part}, msgs: []string{msg}}
		for _, line := range wrapText(row.text(), max(w-2, 1)) {
			out.body = append(out.body, indent+th.Error.Render(line))
		}
	}
	heading("Goals")
	if s.Goals.Err != nil {
		showError("goals", s.Goals.Err)
	} else if g := s.Goals.Value; g != nil {
		if g.Goals != "" {
			add(g.Goals)
		}
		for _, goal := range g.Records.Goal {
			add(goal.ID + " " + goal.Title)
			if goal.Body != "" {
				add(goal.Body)
			}
		}
	}
	out.body = append(out.body, "")
	ready, open, parked := 0, 0, 0
	for _, it := range s.Items.Value {
		if it.Status == "open" {
			open++
		}
		if it.Status == "parked" {
			parked++
		}
		if readySlice(s, it) {
			ready++
		}
	}
	summary := "all open"
	if open != len(s.Items.Value) {
		counts := []string{fmt.Sprintf("%d open", open)}
		if parked > 0 {
			counts = append(counts, fmt.Sprintf("%d parked", parked))
		}
		if other := len(s.Items.Value) - open - parked; other > 0 {
			counts = append(counts, fmt.Sprintf("%d other", other))
		}
		summary = strings.Join(counts, ", ")
	}
	if s.Items.Err != nil {
		heading("Roadmap")
	} else if s.Deps.Err != nil {
		heading(fmt.Sprintf("Roadmap  ? ready of %d, %s", len(s.Items.Value), summary))
	} else {
		heading(fmt.Sprintf("Roadmap  %d ready of %d, %s", ready, len(s.Items.Value), summary))
	}
	if s.Deps.Err != nil {
		showError("deps", s.Deps.Err)
	}
	if s.Items.Err != nil {
		showError("items", s.Items.Err)
		return out
	}
	cursor := clampCursor(m.roadmapCursor, len(s.Items.Value))
	headings := map[int]string{} // item index of a run's first item -> its heading
	for _, run := range passRuns(s.Items.Value) {
		headings[run.start] = fmt.Sprintf("%s (%d)", run.label(), run.n)
	}
	for i, it := range s.Items.Value {
		if text, ok := headings[i]; ok {
			out.body = append(out.body, indent+th.Dim.Render(text))
		}
		readiness := " "
		if s.Deps.Err != nil {
			readiness = "?"
		} else if readySlice(s, it) {
			readiness = "·"
			if m.cfg.ASCII {
				readiness = "*"
			}
		}
		title := it.ShortTitle
		if title == "" {
			title = it.Title
		}
		size := it.Fields.Size
		if size == "" {
			size = "-"
		}
		effort := "-"
		if it.Fields.Effort != 0 {
			effort = fmt.Sprint(it.Fields.Effort)
		}
		fields := size + effort
		if it.Status == "parked" {
			fields = th.Dim.Render("parked ") + fields
		}
		marker := readiness
		if i != cursor {
			marker = th.Dim.Render(marker)
		}
		prefix := indent + marker + " " + it.ID + "  "
		room := max(w-lipgloss.Width(prefix)-lipgloss.Width(fields)-2, 1)
		title = clip(title, room)
		line := prefix + title + strings.Repeat(" ", max(w-lipgloss.Width(prefix)-lipgloss.Width(title)-lipgloss.Width(fields), 2)) + fields
		out.rows = append(out.rows, len(out.body))
		if i == cursor {
			out.sel = len(out.body)
			line = th.TabActive.Render(line)
		}
		out.body = append(out.body, line)
	}
	if len(s.Items.Value) == 0 {
		add("No items")
	}
	return out
}

// passRun is a run of consecutive items with one pass: the index of its first
// item and its length.
type passRun struct {
	pass     string
	start, n int
}

// label is the pass as the Roadmap heading names it.
func (r passRun) label() string {
	if r.pass == "" {
		return "No pass"
	}
	return r.pass
}

// passRuns splits items, in slicer's order, into runs of one pass. Slicer
// lists a pass together, but a pass that comes back after another starts a
// new run with its own heading (S162). The headings and the group keys both
// use these runs.
func passRuns(items []slicercli.Item) []passRun {
	var runs []passRun
	for i, it := range items {
		if i > 0 && it.Fields.Target() == runs[len(runs)-1].pass {
			runs[len(runs)-1].n++
			continue
		}
		runs = append(runs, passRun{pass: it.Fields.Target(), start: i, n: 1})
	}
	return runs
}

// readySlice is shared by the Roadmap and launch list. Claims are not exposed
// by slicer (roadmap.readiness, record 140).
func readySlice(s source.Snapshot, it slicercli.Item) bool {
	if s.Deps.Err != nil || it.Status != "open" || !it.HasSlice {
		return false
	}
	for _, dep := range s.Deps.Value {
		if dep.ID == it.ID {
			return true
		}
	}
	return false
}
