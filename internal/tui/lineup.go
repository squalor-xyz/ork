// SPDX-License-Identifier: GPL-3.0-or-later

package tui

import (
	"cmp"
	"fmt"
	"maps"
	"reflect"
	"strconv"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/squalor-xyz/ork/internal/daemon"
	"github.com/squalor-xyz/ork/internal/registry"
	"github.com/squalor-xyz/ork/internal/runrec"
)

var lineupRoles = [...]string{"implementer", "reviewer", "architect"}

// maxLineupRoles is the rows an editor can have: the three roles and, for a
// split plan, the part chain (S61, *proposed*).
const maxLineupRoles = len(lineupRoles) + 1

// lineupRolesFor is the roles the editor of a plan lets the owner change. A
// split plan adds the part chain after the others; its implementer row is the
// lead's.
func lineupRolesFor(plan *daemon.RunPlan) []string {
	roles := lineupRoles[:]
	if plan != nil && plan.Split {
		roles = append(append([]string(nil), roles...), "part")
	}
	return roles
}

// roleLabel is what the editor and the launch confirm call a role: the
// implementer's slot is the lead in a split run.
func roleLabel(role string, split bool) string {
	if role == "implementer" && split {
		return "lead"
	}
	return role
}

type lineupEditor struct {
	stopAfter string
	item      string
	plan      *daemon.RunPlan
	roles     []string
	chains    [maxLineupRoles][]runrec.LineupEntry
	choice    [maxLineupRoles]int
	budgets   [2]textField
	row       int
	custom    bool
	fields    [3]textField
	focus     int
}

func (m *Model) lineupRefusal() (string, bool) {
	w := m.waves
	if m.view != wavesView || m.showHelp || w == nil || w.pending || w.starting {
		return "Wait for the plan before editing", true
	}
	rows := w.rows()
	if len(rows) == 0 {
		return "Tick the item before editing its lineup", true
	}
	p, ok := w.picked[rows[clampCursor(w.cursor, len(rows))].ID]
	if !ok {
		return "Tick the item before editing its lineup", true
	}
	if w.planning != "" || p.Expected == nil {
		return "Wait for the plan before editing", true
	}
	return "", false
}

func (m *Model) openLineup() tea.Cmd {
	if m.view != wavesView || m.showHelp {
		return nil
	}
	if status, refused := m.lineupRefusal(); refused {
		m.actionStatus = status
		return nil
	}
	w := m.waves
	rows := w.rows()
	p := w.picked[rows[clampCursor(w.cursor, len(rows))].ID]

	e := newLineupEditor(p.Item, p.Expected)
	w.lineup = e
	m.actionStatus = ""
	return nil
}

type lineupEditResult int

const (
	lineupNone lineupEditResult = iota
	lineupSave
	lineupDiscard
	lineupQuit
)

func newLineupEditor(item string, plan *daemon.RunPlan) *lineupEditor {
	e := &lineupEditor{item: item, plan: plan, stopAfter: plan.StopAfter, roles: lineupRolesFor(plan)}
	if e.stopAfter == "" {
		e.stopAfter = runrec.StopAfterLand
	}
	for i, role := range e.roles {
		e.chains[i] = append([]runrec.LineupEntry(nil), plan.Lineup[role]...)
	}
	e.budgets[0].insert(strconv.Itoa(plan.Budgets.Minutes))
	e.budgets[1].insert(strconv.Itoa(plan.Budgets.Tokens))
	return e
}

func (m *Model) lineupKey(msg tea.KeyPressMsg) tea.Cmd {
	m.actionStatus = ""
	switch editLineup(m.waves.lineup, msg) {
	case lineupQuit:
		return tea.Quit
	case lineupDiscard:
		m.waves.lineup = nil
	case lineupSave:
		return m.saveLineup()
	}
	return nil
}

func editLineup(e *lineupEditor, msg tea.KeyPressMsg) lineupEditResult {
	if msg.String() == "ctrl+c" {
		return lineupQuit
	}
	if e.custom {
		switch msg.String() {
		case "esc":
			e.custom = false // a step back to the rows; the next esc discards (S190)
		case "tab":
			e.focus = (e.focus + 1) % 3
		case "shift+tab":
			e.focus = (e.focus + 2) % 3
		case "enter":
			entry := runrec.LineupEntry{Vendor: e.fields[0].Value(), Model: e.fields[1].Value(), Effort: e.fields[2].Value()}
			if len(e.chains[e.row]) == 0 {
				e.chains[e.row] = []runrec.LineupEntry{entry}
			} else {
				e.chains[e.row][0] = entry
			}
			e.custom = false
		default:
			e.fields[e.focus].update(msg)
		}
		return lineupNone
	}
	switch msg.String() {
	case "esc":
		return lineupDiscard
	case "down", "tab":
		e.row = (e.row + 1) % (len(e.roles) + len(e.budgets) + 1)
	case "up", "shift+tab":
		e.row = (e.row + len(e.roles) + len(e.budgets)) % (len(e.roles) + len(e.budgets) + 1)
	case "left", "right":
		if e.row == len(e.roles) {
			if e.stopAfter == runrec.StopAfterLand {
				e.stopAfter = runrec.StopAfterCommit
			} else {
				e.stopAfter = runrec.StopAfterLand
			}
			break
		}
		if e.row > len(e.roles) && e.row <= len(e.roles)+len(e.budgets) {
			e.budgets[e.row-len(e.roles)-1].update(msg)
			break
		}
		chain := e.plan.Lineup[e.roles[e.row]]
		if len(chain) == 0 {
			break
		}
		delta := 1
		if msg.String() == "left" {
			delta = -1
		}
		e.choice[e.row] = (e.choice[e.row] + delta + len(chain)) % len(chain)
		choice := e.choice[e.row]
		e.chains[e.row] = append([]runrec.LineupEntry{chain[choice]}, chain[:choice]...)
		e.chains[e.row] = append(e.chains[e.row], chain[choice+1:]...)
	case "d":
		if e.row < len(e.roles) && e.roles[e.row] == "architect" {
			e.chains[e.row] = nil
			e.choice[e.row] = 0
		}
	case "c":
		if e.row < len(e.roles) {
			entry := runrec.LineupEntry{}
			if len(e.chains[e.row]) > 0 {
				entry = e.chains[e.row][0]
			}
			e.fields = [3]textField{}
			// The model field holds the text that was asked for, so an edit
			// that keeps it asks for the latest again (S245, proposed).
			model := cmp.Or(entry.Requested, entry.Model)
			for i, value := range []string{entry.Vendor, model, entry.Effort} {
				e.fields[i].insert(value)
			}
			e.custom, e.focus = true, 0
		}
	case "enter":
		return lineupSave
	default:
		if e.row > len(e.roles) && e.row <= len(e.roles)+len(e.budgets) {
			e.budgets[e.row-len(e.roles)-1].update(msg)
		}
	}
	return lineupNone
}

func lineupOverrides(e *lineupEditor, p daemon.RunParams) (daemon.RunParams, bool, bool) {
	original := p
	stop := e.plan.StopAfter
	if stop == "" {
		stop = runrec.StopAfterLand
	}
	if e.stopAfter != stop {
		p.StopAfter = e.stopAfter
	}
	var values [2]int
	for i := range values {
		value, err := strconv.Atoi(e.budgets[i].Value())
		if err != nil || value < 0 {
			e.row = i + len(e.roles) + 1
			return p, false, false
		}
		values[i] = value
	}
	p.Lineup = maps.Clone(p.Lineup)
	for i, role := range e.roles {
		if !reflect.DeepEqual(e.chains[i], e.plan.Lineup[role]) {
			if p.Lineup == nil {
				p.Lineup = map[string][]runrec.LineupEntry{}
			}
			p.Lineup[role] = append([]runrec.LineupEntry(nil), e.chains[i]...)
		}
	}
	budgets := registry.Budgets{Minutes: values[0], Tokens: values[1]}
	if budgets != e.plan.Budgets {
		p.Budgets = &budgets
	}
	return p, !reflect.DeepEqual(p, original), true
}

func (m *Model) saveLineup() tea.Cmd {
	w, e := m.waves, m.waves.lineup
	p, changed, ok := lineupOverrides(e, w.picked[e.item])
	if !ok {
		m.actionStatus = "Budget must be a whole number of zero or more"
		return nil
	}
	w.lineup = nil
	if !changed {
		return nil
	}
	w.planning = e.item
	w.planRequest++
	live, ctx, request, seq := m.cfg.Live, w.ctx, w.request, w.planRequest
	return func() tea.Msg {
		if ctx.Err() != nil {
			return nil
		}
		plan, err := live.Plan(ctx, p)
		return wavesMsg{request: request, kind: "plan", sequence: seq, item: p.Item, plan: plan, params: &p, err: err}
	}
}

func (m *Model) lineupBody(width int) overviewView {
	e := m.waves.lineup
	title := ""
	for _, item := range m.waves.rows() {
		if item.ID == e.item {
			title = item.Title
			break
		}
	}
	return m.editorBody(e, title, width)
}

func (m *Model) editorBody(e *lineupEditor, title string, width int) overviewView {
	th := m.cfg.Theme
	out := overviewView{sel: -1}
	add := func(s string) {
		for _, line := range wrapText(s, max(width-2, 1)) {
			out.body = append(out.body, indent+line)
		}
	}
	out.body = append(out.body, th.Heading.Render("Edit lineup: "+e.item+"  "+title))
	add("Run only; a reviewer edit also sets the gate.")
	for i, role := range e.roles {
		entry := runrec.LineupEntry{}
		if len(e.chains[i]) > 0 {
			entry = e.chains[i][0]
		}
		prefix := "  "
		focused := e.row == i && !e.custom
		if focused {
			prefix = "> "
			out.sel = len(out.body)
		}
		label := roleLabel(role, e.plan.Split)
		if !reflect.DeepEqual(e.chains[i], e.plan.Lineup[role]) {
			label += "*"
		}
		value := entry.Vendor + " " + runrec.ModelLabel(entry) + " " + entry.Effort
		if role == "architect" && len(e.chains[i]) == 0 {
			value = "off"
		}
		if e.custom && e.row == i {
			value += " (editing)"
		} else if focused && len(e.chains[i]) > 0 {
			if n := len(e.plan.Lineup[role]); n > 1 {
				value = fmt.Sprintf("< %s >  %d/%d", value, e.choice[i]+1, n)
			} else {
				value += " (no alternatives)"
			}
		}
		start := len(out.body)
		add(prefix + label + ": " + value)
		for _, fallback := range e.chains[i][min(1, len(e.chains[i])):] {
			add(th.Dim.Render("    fallback: " + fallback.Vendor + " " + runrec.ModelLabel(fallback) + " " + fallback.Effort))
		}
		if focused {
			for j := start; j < len(out.body); j++ {
				out.body[j] = th.TabActive.Render(out.body[j])
			}
		}
	}
	if chain := e.plan.Lineup["ui"]; len(chain) > 0 {
		var rows []string
		for _, entry := range chain {
			rows = append(rows, entry.Vendor+" "+runrec.ModelLabel(entry)+" "+entry.Effort)
		}
		add("  ui: " + strings.Join(rows, " -> ") + " (UI slices only; from the matrix)")
	}
	prefix, label := "  ", "stop"
	if e.row == len(e.roles) {
		prefix = "> "
		out.sel = len(out.body)
	}
	stop := e.plan.StopAfter
	if stop == "" {
		stop = runrec.StopAfterLand
	}
	if e.stopAfter != stop {
		label += "*"
	}
	value := e.stopAfter
	if e.row == len(e.roles) {
		value = "< " + value + " >"
	}
	start := len(out.body)
	add(prefix + label + ": " + value)
	if e.row == len(e.roles) {
		for j := start; j < len(out.body); j++ {
			out.body[j] = th.TabActive.Render(out.body[j])
		}
	}
	for i, label := range []string{"Budget minutes", "Budget tokens"} {
		prefix := "  "
		if e.row != i+len(e.roles)+1 {
			add(prefix + label + ": " + e.budgets[i].Value())
			continue
		}
		// The focused row is a bar like a role row. Its cursor is the inverse of
		// the bar, so it shows against it (S190).
		out.sel = len(out.body)
		room := max(width-len(label)-6, 1)
		before, cursor, after := e.budgets[i].parts(room)
		line := th.TabActive.Render(indent + "> " + label + ": " + before)
		line += th.TabActive.Reverse(false).Render(cursor)
		if left := room - lipgloss.Width(before) - lipgloss.Width(cursor); left > 0 && after != "" {
			line += th.TabActive.Render(lipgloss.NewStyle().MaxWidth(left).Render(after))
		}
		out.body = append(out.body, line)
	}
	add("Zero budget uses the project default.")
	if e.custom {
		add("Custom " + roleLabel(e.roles[e.row], e.plan.Split) + ":")
		for i, label := range []string{"Vendor", "Model", "Effort"} {
			prefix, value := "  ", e.fields[i].Value()
			if e.focus == i {
				prefix = "> "
				value = e.fields[i].view(max(width-len(label)-6, 1), th)
				out.sel = len(out.body)
			}
			add(fmt.Sprintf("%s%s: %s", prefix, label, value))
		}
	}
	return out
}

func (m *Model) activeLineup() *lineupEditor {
	if m.launch != nil && m.launch.stage == launchEdit {
		return m.launch.lineup
	}
	if m.waves != nil {
		return m.waves.lineup
	}
	return nil
}
