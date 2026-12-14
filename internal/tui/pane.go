// SPDX-License-Identifier: GPL-3.0-or-later

package tui

import (
	"context"
	"fmt"
	"os"
	"slices"
	"strconv"
	"strings"
	"time"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/squalor-xyz/ork/internal/daemon"
	"github.com/squalor-xyz/ork/internal/engine"
	"github.com/squalor-xyz/ork/internal/runrec"
	"github.com/squalor-xyz/ork/internal/source"
)

// noticeFor is how long a switch notice stays: it fades on the first snapshot
// that arrives this long after the switch (proposed). The ledger refresh sends
// a snapshot every second, so the next one would be too soon to read it.
const noticeFor = 5 * time.Second

// optionText is an option's label and summary, joined by a colon; an empty
// summary leaves the label alone, with no trailing colon (S132, *proposed*).
func optionText(label, summary string) string {
	if strings.TrimSpace(summary) == "" {
		return label
	}
	return label + ": " + summary
}

// hangLines wraps text to width columns. The first line starts with first and
// the rest start with rest, so a long option hangs under its text instead of
// looking like a new option (S132, *proposed*).
func hangLines(first, rest, text string, width int) []string {
	lines := wrapText(text, max(width-lipgloss.Width(first), 1))
	for i := range lines {
		if i == 0 {
			lines[i] = first + lines[i]
		} else {
			lines[i] = rest + lines[i]
		}
	}
	return lines
}

// hangDetail wraps one line of a tool input at width. A line that wraps
// continues under a two-space hanging indent, so it reads as a wrap and not as
// a new line of the input (S373, adj 378). Only the first line may use the
// whole width: the rest is wrapped again at the width the indent leaves.
func hangDetail(line string, width int) []string {
	first := wrapText(line, width)[0]
	if len(first) >= len(line) {
		return []string{line}
	}
	rest := strings.TrimLeft(line[len(first):], " ")
	return append([]string{first}, hangLines("  ", "  ", rest, width)...)
}

// gapPriority is the drop priority of the blank lines between the card's
// blocks: above every other footer line, so they go first (S141).
const gapPriority = 9

// minBodyRoom is the room the pane's scrolling body keeps before the card's
// blank lines may take any (S141).
const minBodyRoom = 8

// runPane keeps its run target while snapshots reorder Overview rows.
//
// One mode's write to a field can change what another mode reads as its
// starting value (S355). A new field must be added to paneFieldWriters in
// panefields_test.go, and so must each new function that writes a field;
// TestPaneFieldWritersAreListed fails until it is listed.
type runPane struct {
	landCheck                 engine.LandCheck
	landSeq                   uint64
	reportLayout              *reportLayout          // the shown report layout, before pane indentation
	reportName                string                 // proposed: role report on show (S176)
	reports                   map[string]renderFetch // run.report answers, by file name
	finding                   int                    // one-based non-blocking owner finding being answered
	run, project              string
	answered, answerDone      bool
	answerPermission          bool // the answer grants one tool call without resuming a role
	answerState, answerNotice string
	answerStatus              string // the status text answer tracking wrote last (S134)
	answerWait, answerKey     string // the run's wait text and decision key when the answer was sent
	freeText                  bool
	fixing                    bool                   // the fix note field of the approval card is open
	number                    string                 // digits of a check number typed on a card of 10 or more checks, not yet sent (S141)
	render                    int                    // the card's render on show, one-based; 0 shows the card (S121, proposed)
	renderRound               int                    // the card round that render was opened on
	fetched                   map[string]renderFetch // run.render answers, by card round and name
	adj                       bool                   // run question: file the answer in adj; starts on, ctrl+a flips it (S355)
	findingAdj                bool                   // finding answer: the finding has a decision key; kept apart from adj so finding mode leaves ctrl+a's setting alone
	ledger                    bool
	input                     textField
	offset                    int
	room                      int       // the lines of the scrolling part the last draw had
	notice                    string    // proposed: why the pane moved to this run
	noticeAt                  time.Time // when it moved
}

func (m *Model) openPane(r ovRow) tea.Cmd {
	// Filing the answer in adj starts on: the daemon files it when an owner is
	// known, and ctrl+a turns it off for this pane (S355, *proposed*; adj 524,
	// adj 525).
	m.pane = &runPane{run: r.engineID, project: r.name, adj: true}
	if r.ledgerID != "" {
		m.pane.run, m.pane.ledger = r.ledgerID, true
	}
	m.actionStatus = ""
	return m.fetchLandCheck()
}

type landCheckMsg struct {
	pane   *runPane
	seq    uint64
	result engine.LandCheck
	err    error
}

// fetchLandCheck runs git through Live in a command, never during Update or
// View. A pane identity and sequence keep old replies from replacing new ones.
func (m *Model) fetchLandCheck() tea.Cmd {
	pane := m.pane
	if pane == nil {
		return nil
	}
	pane.landSeq++
	run := m.paneRun()
	if run == nil || run.Unavailable || run.State != runrec.StateAwaitingApproval || run.StopAfter == runrec.StopAfterCommit || m.cfg.Live == nil {
		pane.landCheck = engine.LandCheck{}
		return nil
	}
	seq, id, live := pane.landSeq, pane.run, m.cfg.Live
	return func() tea.Msg {
		result, err := live.LandCheck(context.Background(), id)
		return landCheckMsg{pane: pane, seq: seq, result: result, err: err}
	}
}

func (m *Model) landCheckArrived(msg landCheckMsg) {
	if m.pane == nil || m.pane != msg.pane || m.pane.landSeq != msg.seq {
		return
	}
	m.pane.landCheck = engine.LandCheck{}
	if run := m.paneRun(); run == nil || run.State != runrec.StateAwaitingApproval || run.StopAfter == runrec.StopAfterCommit {
		return
	}
	if msg.err == nil && msg.result.Error == "" {
		m.pane.landCheck = msg.result
	}
}

// dropNextCommand removes the daemon's closing "; next: ork ..." from a wait
// reason. The pane names the key in its hint line, so the CLI form adds noise
// (S134).
func dropNextCommand(wait string) string {
	if i := strings.LastIndex(wait, "; next: ork "); i >= 0 && !strings.Contains(wait[i:], "\n") {
		return wait[:i]
	}
	return wait
}

func (m *Model) paneRow() (ovRow, string, bool) {
	p := m.byName[m.pane.project]
	if p != nil {
		if m.pane.ledger {
			for _, r := range boardLedgers(p.snap) {
				if r.ID == m.pane.run {
					return ovRow{ledgerID: r.ID, name: p.reg.Name, id: strings.Join(r.Items, ", "), state: r.State}, "", true
				}
			}
			return ovRow{}, "", false
		}
		for _, r := range p.snap.EngineRuns {
			if r.ID == m.pane.run {
				reason := dropNextCommand(r.Wait)
				if !showsWait(r) {
					reason = ""
				}
				return ovRow{unavailable: r.Unavailable, failure: r.Error, engineID: r.ID, name: p.reg.Name, id: r.Item, state: r.State, pending: r.Pending, resumeWaiting: r.ResumeWaiting}, reason, true
			}
		}
	}
	return ovRow{}, "", false
}

// paneEnded describes the pane's run when it is terminal: an engine run that
// is stopped (or superseded) or committed, or a ledger run that has ended.
// An engine run missing from the snapshot, or a stale ledger run, is not.
func (m *Model) paneEnded() (string, bool) {
	p := m.byName[m.pane.project]
	if p == nil {
		return "", false
	}
	if m.pane.ledger {
		for _, r := range boardLedgers(p.snap) {
			if r.ID == m.pane.run && r.State == "ended" {
				// The words of the Recent rows: pass, fail, and stopped for the rest.
				word := "stopped"
				switch r.Outcome {
				case "pass":
					word = "passed"
				case "fail":
					word = "failed"
				}
				return strings.Join(r.Items, ", ") + " " + word, true
			}
		}
		return "", false
	}
	for _, r := range p.snap.EngineRuns {
		if r.ID != m.pane.run || r.Unavailable {
			continue
		}
		switch {
		case r.Superseded(p.snap.EngineRuns):
			return r.Item + " superseded", true
		case r.State == runrec.StateStopped || r.State == runrec.StateCommitted:
			return r.Item + " " + r.State, true
		}
	}
	return "", false
}

// newestRunning is the newest run the project is running: an engine run in
// the Running section, or an active ledger run that no engine run links to
// (a relay started elsewhere; the logic of ps.running). A stale ledger run is
// not running.
func newestRunning(s source.Snapshot) (ovRow, string, bool) {
	var best ovRow
	var item string
	var bestAt time.Time
	found := false
	consider := func(row ovRow, label string, at time.Time) {
		if !found || at.After(bestAt) {
			best, item, bestAt, found = row, label, at, true
		}
	}
	linked := map[string]bool{}
	for _, r := range s.EngineRuns {
		if r.RelayRun != "" {
			linked[r.RelayRun] = true
		}
	}
	for _, r := range s.EngineRuns {
		// A run whose resume waits for a slot is not running yet.
		if r.Section(s.EngineRuns) == source.SectionRunning && !r.ResumeWaiting {
			consider(ovRow{engineID: r.ID, name: s.Project.Name}, r.Item, r.CreatedAt)
		}
	}
	if s.Runs.Err == nil {
		for _, r := range s.Runs.Value {
			if linked[r.ID] || r.State == "stale" {
				continue
			}
			at, _ := time.Parse(time.RFC3339Nano, r.BeganAt)
			consider(ovRow{ledgerID: r.ID, name: s.Project.Name}, strings.Join(r.Items, ", "), at)
		}
	}
	return best, item, found
}

// followNewestRun points the pane at the newest running run of its project
// once the pane's run is over (proposed). It acts only on the Overview. It
// never moves a pane whose answer field has text or that has a confirmation
// open, and it stays on the ended run when nothing else is running.
func (m *Model) followNewestRun(project string) {
	pane := m.pane
	if pane == nil || pane.project != project || m.view != 0 {
		return // only the Overview pane follows
	}
	now := m.cfg.Now()
	if pane.notice != "" && !now.Before(pane.noticeAt.Add(noticeFor)) {
		pane.notice = ""
	}
	if pane.input.Value() != "" || m.confirm != nil {
		return
	}
	ended, ok := m.paneEnded()
	if !ok {
		return
	}
	next, item, ok := newestRunning(m.byName[project].snap)
	if !ok {
		return
	}
	m.openPane(next)
	m.pane.notice, m.pane.noticeAt = ended+"; now showing "+item, now
}

func (m *Model) actionRow() (ovRow, bool) {
	if m.pane != nil {
		r, _, ok := m.paneRow()
		return r, ok
	}
	return m.selectedRow()
}

func (m *Model) paneQuestion() bool {
	r, _, ok := m.paneRow()
	return ok && !r.unavailable && !m.pane.ledger && (m.pane.finding > 0 || r.pending == "permission" || (r.state == "paused" && r.pending == "question" && !r.resumeWaiting))
}

func (m *Model) panePermission() bool {
	if m.pane == nil || m.pane.finding != 0 || m.pane.ledger {
		return false
	}
	r, _, ok := m.paneRow()
	return ok && r.pending == "permission"
}

// halfPage is the step of ctrl+d and ctrl+u in a pane that shows room lines
// of its scrolling part: the run pane's room, or what the decision, Roadmap
// item and Waves item panes last drew (S152).
func halfPage(room int) int { return max(room/2, 1) }

func (m *Model) paneKey(msg tea.KeyPressMsg) tea.Cmd {
	m.settleRender()
	m.settleReport()
	m.pane.notice = "" // the first key read the switch notice
	if m.pane.number != "" && msg.String() != "esc" && msg.String() != "enter" && !key.Matches(msg, m.keys.MarkCheck) {
		m.dropNumber() // any key but a digit, enter or esc drops a waiting number (S141)
	}
	switch msg.String() {
	case "ctrl+c":
		return tea.Quit
	case "esc":
		if m.reportOn() > 0 {
			m.pane.reportName, m.pane.offset = "", 0
			return nil
		}
		if m.pane.number != "" {
			m.dropNumber()
			return nil
		}
		if m.renderOn() > 0 {
			m.pane.render, m.pane.offset = 0, 0
			return nil
		}
		if m.pane.fixing {
			m.pane.fixing, m.pane.input = false, textField{}
			m.actionStatus = ""
			return nil
		}
		if m.paneAsk() != nil && m.pane.freeText {
			m.pane.freeText = false
			m.actionStatus = ""
			return nil
		}
		if m.pane.finding > 0 {
			m.pane.finding = 0
			m.pane.freeText = false
			m.pane.input = textField{}
			m.actionStatus = ""
			return nil
		}
		m.pane = nil
		m.actionStatus = ""
		return nil
	case "pgup":
		m.pane.offset = max(m.pane.offset-1, 0)
		return nil
	case "pgdown":
		m.pane.offset++
		return nil
	case "ctrl+d":
		// Half a page of the scrolling part (S149). Nothing in a field uses ctrl+d.
		m.pane.offset += halfPage(m.pane.room)
		return nil
	case "ctrl+u":
		// ctrl+u in an answer field or the fix note still clears the field.
		if !m.paneField() {
			m.pane.offset = max(m.pane.offset-halfPage(m.pane.room), 0)
			return nil
		}
	}
	if m.reportOn() > 0 {
		return m.reportKey(msg)
	}
	if m.renderOn() > 0 {
		return m.renderKey(msg)
	}
	if key.Matches(msg, m.keys.Report) && !m.paneField() && !m.pane.ledger {
		return m.reportKey(msg)
	}
	if m.paneQuestion() {
		if msg.String() == "ctrl+a" && m.pane.finding == 0 {
			if _, reason := m.paneAdjKey(); reason == "" {
				m.pane.adj = !m.pane.adj
			}
			return nil
		}
		if ask := m.paneAsk(); ask != nil && !m.pane.freeText {
			if msg.String() == "t" {
				if m.panePermission() {
					return nil
				}
				m.pane.freeText = true
				m.pane.input = textField{}
				m.actionStatus = ""
				return nil
			}
			if n, err := strconv.Atoi(msg.String()); err == nil && n >= 1 && n <= len(ask.Options) {
				option := ask.Options[n-1]
				m.pane.input = textField{}
				m.pane.input.insert(option.Label + ": " + option.Summary)
				return m.requestAction("answer")
			}
			return nil
		}
		if msg.String() == "enter" {
			return m.requestAction("answer")
		}
		m.pane.input.update(msg)
		m.actionStatus = ""
		return nil
	}
	if m.pane.fixing {
		if m.paneCard() != nil {
			return m.fixKey(msg)
		}
		m.pane.fixing = false // the run left the card; the field has nothing to send
	}
	if cmd, ok := m.cardKey(msg); ok {
		return cmd
	}
	if key.Matches(msg, m.keys.Owner) {
		if f := m.paneOwner(); f != nil && m.cfg.Live != nil {
			m.pane.finding = f.N
			m.pane.findingAdj = f.Key != ""
			m.pane.input = textField{}
			m.pane.freeText = false
		}
		return nil
	}
	if key.Matches(msg, m.keys.FileSlice) {
		m.requestFile() // a finished run keeps its later findings
		return nil
	}
	if m.pane.ledger && key.Matches(msg, m.keys.Stop) {
		m.requestLedgerEnd() // a stale ledger run ends here; any other ledger pane is read-only
		return nil
	}
	r, _, ok := m.paneRow()
	if !ok || m.pane.ledger || r.state == "stopped" || r.state == "committed" {
		return nil
	}
	switch {
	case key.Matches(msg, m.keys.Approve):
		return m.requestAction("approve")
	case key.Matches(msg, m.keys.ApproveWave):
		return m.requestAction("approve-wave")
	case key.Matches(msg, m.keys.Stop):
		return m.requestAction("stop")
	case key.Matches(msg, m.keys.Retry):
		return m.requestAction("retry")
	}
	return nil
}

// paneLines expands the selected run below the Overview. The field, command
// and status stay visible while Page Up/Down scroll the tree and Wait reason.
func (m *Model) paneLines(w, h int, status string) []string {
	return m.paneLinesAs(w, h, status, false)
}

// paneLinesAs is paneLines; inline is the pane under its Overview row (S106),
// whose title is the run ID alone because the row above names the item and the
// stage.
func (m *Model) paneLinesAs(w, h int, status string, inline bool) []string {
	r, reason, ok := m.paneRow()
	if !ok {
		return []string{indent + "Run " + m.pane.run + ": no longer in snapshot"}
	}
	width := max(w-len(indent), 1)
	run := r.engineID
	if m.pane.ledger {
		run = r.ledgerID
	}
	displayState := stateWord(r.state)
	stale := m.paneBoardRun().State == "stale"
	if stale {
		displayState = "stale"
	}
	title := "Run " + run + "  " + r.id + "  " + displayState
	if m.pane.ledger {
		title += "  started elsewhere"
	}
	if inline {
		title = "Run " + run
	}
	header := wrapText(title, width)
	for i := range header {
		if stale {
			header[i] = m.cfg.Theme.Dim.Render(header[i])
		} else {
			header[i] = m.cfg.Theme.Title.Render(header[i])
		}
	}
	if m.pane.notice != "" {
		for _, line := range wrapText(m.pane.notice, width) {
			header = append(header, m.cfg.Theme.Dim.Render(line))
		}
	}
	footer := []string{}
	var priorities, groups []int
	// A group is a set of lines that stay or drop together (0: a line alone).
	nextGroup := 0
	addGroup := func(lines []string, priority int, grouped bool) {
		footer = append(footer, lines...)
		if grouped {
			nextGroup++
		}
		for range lines {
			priorities = append(priorities, priority)
			if grouped {
				groups = append(groups, nextGroup)
			} else {
				groups = append(groups, 0)
			}
		}
	}
	addFooter := func(lines []string, priority int) { addGroup(lines, priority, false) }
	// An option is one group that drops whole; optionGroups remembers them so the
	// marker can count the ones that went (S132, *proposed*).
	var optionGroups []int
	// The group and the line count of a permission question's detail (S373).
	detailGroup, detailRows := 0, 0
	addOption := func(lines []string) {
		addGroup(lines, 0, true)
		optionGroups = append(optionGroups, nextGroup)
	}
	card := m.paneCard()
	if card == nil {
		m.pane.number = "" // a number waits only on a card (S141)
	}
	// A render or report on show takes the room of the card's summary and checks.
	idx := m.renderOn()
	reporting := m.reportOn() > 0
	viewing := idx > 0 || reporting
	if viewing {
		// A dim rule sets the render apart from the run line above it.
		_, horizontal := m.cfg.Theme.rules(m.cfg.ASCII)
		header = append(header, m.cfg.Theme.Dim.Render(strings.Repeat(horizontal, width)))
	}
	// A blank line sets the card's blocks apart when the terminal is taller than
	// 24 rows. It is the first line to go when the pane is short (S141).
	gap := func() {
		if card != nil && !viewing && !m.pane.fixing && m.height > 24 && len(footer) > 0 {
			addFooter([]string{""}, gapPriority)
		}
	}
	if card != nil && !viewing {
		priority := 0
		if m.pane.fixing {
			priority = 2
		}
		addFooter(m.cardSummary(card, width), priority)
	}
	if !viewing {
		// On a short pane the later findings drop first, then the owner findings.
		laterLines, ownerLines := m.findingLines(width)
		if len(laterLines)+len(ownerLines) > 0 {
			gap()
		}
		addFooter(laterLines, 4)
		for _, finding := range ownerLines {
			addGroup(finding, 2, true) // an owner finding drops whole
		}
	}
	switch {
	case reporting:
		addFooter(wrapText(m.reportTitle(), width), 0)
	case viewing:
		addFooter(wrapText(m.renderTitle(card), width), 0)
	case r.unavailable:
		addFooter(wrapText(source.RemovedProjectHelp(r.name), width), 2)
	case m.pane.ledger:
		q := m.externalQuestion()
		if q == nil {
			q = ledgerOwnerQuestion(m.paneBoardRun())
		}
		if q != nil {
			title := wrapText(q.Title, width)
			for i := range title {
				title[i] = m.cfg.Theme.Heading.Render(title[i])
			}
			addFooter(title, 0)
			for i, o := range q.Options {
				text := optionText(o.Label, o.Summary)
				if o.Label == q.Recommend {
					text += " (recommended)"
				}
				addOption(hangLines(fmt.Sprintf("%d. ", i+1), "   ", text, width))
			}
		}
		// The external-run note and available keys are on the hint line.
	case m.paneQuestion():
		if ask := m.paneAsk(); ask != nil && !m.pane.freeText {
			title := wrapText(ask.Title, width)
			for i := range title {
				title[i] = m.cfg.Theme.Heading.Render(title[i])
			}
			addFooter(title, 0)
			if ask.Detail != "" {
				// The whole tool input of a permission call (S373): an allow depends
				// on every token, so every token is shown, wrapped. A tab is four
				// spaces so the width holds. It drops whole, with a marker that says
				// so, after the status, Why and adj lines.
				detail := strings.NewReplacer("\r\n", "\n", "\r", "\n", "\t", "    ").Replace(ask.Detail)
				var rows []string
				for _, line := range strings.Split(detail, "\n") {
					rows = append(rows, hangDetail(line, width)...)
				}
				addGroup(rows, 1, true)
				detailGroup, detailRows = nextGroup, len(rows)
			}
			for i, option := range ask.Options {
				text := optionText(option.Label, option.Summary)
				if i+1 == ask.Recommend {
					text += " (recommended)"
				}
				addOption(hangLines(fmt.Sprintf("%d. ", i+1), "   ", text, width))
			}
			addFooter(wrapText("Why "+strconv.Itoa(ask.Recommend)+": "+ask.Reason, width), 2)
		} else {
			addFooter([]string{"Answer: " + m.pane.input.view(max(width-len("Answer: "), 1), m.cfg.Theme)}, 0)
			// The preview stays out while the call runs: the command is sent.
			if !m.answerInFlight() {
				command := "ork answer " + r.engineID + " " + shellQuote(m.pane.input.Value())
				if m.pane.finding > 0 {
					if f := m.paneOwner(); f != nil {
						command = "Record answer to " + strconv.Quote(f.Title) + ": " + m.pane.input.Value()
					}
				}
				addFooter(wrapText(command, width), 5)
			}
		}
		decisionKey, disabledReason := m.paneAdjKey()
		on := m.pane.adj && disabledReason == ""
		toggle := "[ ] file answer in adj as " + decisionKey
		if on {
			toggle = "[x] file answer in adj as " + decisionKey
		}
		if disabledReason != "" {
			toggle = "adj filing off: " + disabledReason
		}
		if m.pane.finding > 0 {
			toggle = ""
			if f := m.paneOwner(); f != nil && f.Key != "" && m.byName[m.pane.project].reg.Adj {
				toggle = "Answer also recorded in adj as " + f.Key
				on = true
			} else {
				on = false
				disabledReason = ""
			}
		}
		warningAt := len(toggle)
		// A run question's owner may come from ork's settings, which the pane
		// does not read; the daemon's notice says when none is known (S355). A
		// finding answer still needs the caller's ADJ_DECIDED_BY.
		if on && m.pane.finding > 0 && strings.TrimSpace(os.Getenv("ADJ_DECIDED_BY")) == "" {
			toggle += "  ADJ_DECIDED_BY unset"
			warningAt += 2
		}
		// Wrap plain text first so each physical line has its own style.
		toggleLines := wrapText(toggle, width)
		offset := 0
		for i, line := range toggleLines {
			offset += strings.Index(toggle[offset:], line)
			switch {
			case disabledReason != "":
				toggleLines[i] = m.cfg.Theme.Dim.Render(line)
			case on:
				split := min(max(warningAt-offset, 0), len(line))
				toggleLines[i] = ""
				if split > 0 {
					toggleLines[i] = m.cfg.Theme.Heading.Render(line[:split])
				}
				if split < len(line) {
					toggleLines[i] += m.cfg.Theme.Warn.Render(line[split:])
				}
			}
			offset += len(line)
		}
		priority := 4
		if on {
			priority = 2
		}
		addFooter(toggleLines, priority)
	case r.state == "stopped":
		addFooter(wrapText("Stopped; relaunch, or dismiss (removes its worktree):\nork dismiss "+r.engineID, width), 2)
	case card != nil && m.pane.fixing:
		addFooter([]string{"Fix note: " + m.pane.input.view(max(width-len("Fix note: "), 1), m.cfg.Theme)}, 0)
		addFooter(wrapText("enter sends the note to a fix round; esc back to card", width), 0)
	case card != nil:
		gap()
		addFooter(m.cardChecks(card, width), 0)
		gap()
		// The line that says approval lands drops before an owner finding; the one
		// that says it also pushes ranks above it (S141).
		landPriority := 3
		if m.cardPushes() {
			landPriority = 1
		}
		addFooter(wrapText(m.cardLandNote(), width), landPriority)
		if text := m.cardLandWarning(); text != "" {
			warning := wrapText(text, width)
			for i := range warning {
				warning[i] = m.cfg.Theme.Warn.Render(warning[i])
			}
			addGroup(warning, 0, true)
		}
	}
	if status != "" {
		priority := 1
		if m.relayInput != nil || (m.confirm != nil && (m.confirm.verb == "answer" || m.confirm.verb == "relay-answer")) {
			priority = -1
		}
		addFooter(wrapText(status, width), priority)
	}
	// Drop the lowest priority lines first: preview, off/disabled toggle,
	// on toggle, status, then input. An option confirmation
	// takes priority over the question. Preserve earlier lines
	// within a priority when the terminal cannot fit the whole group.
	// A card leaves a line for the header that names the run.
	limit := h
	if card != nil {
		limit = max(h-1, 0)
	}
	dropOne := func() {
		drop := 0
		for i, priority := range priorities {
			if priority >= priorities[drop] {
				drop = i
			}
		}
		group := groups[drop]
		for i := len(footer) - 1; i >= 0; i-- {
			if i == drop || (group != 0 && groups[i] == group) {
				footer = append(footer[:i], footer[i+1:]...)
				priorities = append(priorities[:i], priorities[i+1:]...)
				groups = append(groups[:i], groups[i+1:]...)
			}
		}
	}
	for len(footer) > limit && len(footer) > 0 {
		dropOne()
	}
	// Options never drop silently: the last footer line says how many are left
	// out. It needs a line of its own, so one more group may go to make room.
	hiddenOptions := func() int {
		n := 0
		for _, g := range optionGroups {
			if !slices.Contains(groups, g) {
				n++
			}
		}
		return n
	}
	// A detail that dropped is not silent either (S373): a line says how many of
	// its lines are hidden, and where the whole input is.
	hiddenDetail := detailGroup != 0 && !slices.Contains(groups, detailGroup)
	markers := func() int {
		n := 0
		if hiddenDetail {
			n++
		}
		if hiddenOptions() > 0 {
			n++
		}
		return n
	}
	if limit > 0 && markers() > 0 {
		for len(footer)+markers() > limit && len(footer) > 0 {
			dropOne()
		}
		if hiddenDetail {
			word := "lines"
			if detailRows == 1 {
				word = "line"
			}
			marker := m.cfg.Theme.Dim.Render(fmt.Sprintf("+%d detail %s hidden; ork show %s", detailRows, word, r.engineID))
			footer, priorities, groups = append(footer, marker), append(priorities, 0), append(groups, 0)
		}
	}
	if hiddenOptions() > 0 && limit > 0 {
		word := "options"
		if n := hiddenOptions(); n == 1 {
			word = "option"
		}
		marker := m.cfg.Theme.Dim.Render(fmt.Sprintf("+%d more %s", hiddenOptions(), word))
		footer, priorities, groups = append(footer, marker), append(priorities, 0), append(groups, 0)
	}
	// The action area takes priority if the header no longer fits.
	fullHeader := header
	header = header[:min(len(header), max(h-len(footer), 0))]
	var lines []string
	if m.paneAsk() != nil {
		context := []string{}
		for _, line := range strings.Split(strings.NewReplacer("\r\n", "\n", "\r", "\n").Replace(reason), "\n") {
			if strings.HasPrefix(strings.TrimSpace(line), "Question:") {
				break
			}
			context = append(context, line)
		}
		reason = strings.TrimSpace(strings.Join(context, "\n"))
	}
	sepAt := -1 // the row that sets the reason off from the progress line
	if reporting {
		lines = m.reportLines(width)
	} else if viewing {
		lines = m.renderLines(card, idx, width)
	} else {
		if reason != "" {
			lines = append(lines, wrapText(reason, width)...)
		}
		if card != nil {
			lines = append(lines, m.cardBody(card, width)...)
		}
		if reason != "" && len(lines) > 0 && lines[len(lines)-1] != "" {
			sepAt = len(lines)
			lines = append(lines, "") // the progress line starts after a blank line
		}
		steps := m.paneSteps()
		lines = append(lines, m.boardLines(steps, width)...)
		tree := m.paneTreeSteps(steps)
		roleWidth := treeRoleWidth(tree)
		if boardLive(m.paneBoardRun().State) {
			for _, role := range pipelineRoles(steps) {
				roleWidth = max(roleWidth, len(role))
			}
		}
		// The spinner of a step that has not ended stands still while nothing runs.
		frame := m.treeFrame
		if !boardLive(m.paneBoardRun().State) {
			frame = 0
		}
		lines = append(lines, m.runTreeLinesWithRoleWidth(tree, width, frame, roleWidth)...)
		lines = append(lines, m.boardTail(steps, width, roleWidth, len(tree) > len(steps))...)
	}
	if len(lines) == 0 {
		lines = wrapText(reason, width)
	}
	room := max(h-len(header)-len(footer)-1, 0)
	if room < min(len(lines), minBodyRoom) {
		// The blank lines between the card's blocks never take room the body
		// needs: without enough of it they go (S141).
		kept := 0
		for i, p := range priorities {
			if p != gapPriority {
				footer[kept], priorities[kept] = footer[i], p
				kept++
			}
		}
		if kept < len(footer) {
			footer, priorities = footer[:kept], priorities[:kept]
			header = fullHeader[:min(len(fullHeader), max(h-len(footer), 0))]
			room = max(h-len(header)-len(footer)-1, 0)
		}
	}
	if sepAt >= 0 && room < sepAt+2 {
		// The reason, the blank and one progress line must fit; else the blank goes.
		lines = append(lines[:sepAt], lines[sepAt+1:]...)
		sepAt = -1
	}
	last := max(len(lines)-room, 0)
	if len(lines) > room && room >= 3 {
		last++ // the marker above uses one line at the bottom of the content
	}
	m.pane.offset = min(m.pane.offset, last)
	m.pane.room = room
	// Indent content before window adds styled markers at the same column.
	for _, section := range [][]string{header, lines, footer} {
		for i := range section {
			section[i] = indent + section[i]
		}
	}
	if sepAt >= 0 {
		lines[sepAt] = "" // the separator row stays bare
	}
	for viewing && len(lines) < room {
		lines = append(lines, "") // the footer stays at the bottom of the pane
	}
	// With no room the step lines go; a dim count says how many (S1876). A render
	// or report has no step lines, so it drops without the count.
	hidden := 0
	if room == 0 {
		if !viewing {
			hidden = len(lines)
		}
		lines = nil
	} else if len(lines) > room {
		lines = window(lines, m.pane.offset, room, m.cfg.Theme, "")
	}
	out := append(header, lines...)
	marker := fmt.Sprintf("+%d step lines hidden", hidden)
	if len(out)+len(footer) < h {
		row := ""
		if hidden > 0 {
			row = indent + m.cfg.Theme.Dim.Render(marker)
		}
		out = append(out, row)
	} else if hidden > 0 && len(out) > 0 {
		// No spare row: the count goes on the title's last line, and no card line
		// goes. A title too long to leave the count its columns is cut with "..." (S1876).
		at := min(len(wrapText(title, width)), len(out)) - 1
		tail := "  " + m.cfg.Theme.Dim.Render(marker)
		if lipgloss.Width(out[at])+lipgloss.Width(tail) <= w {
			out[at] += tail
		} else {
			cut := clip(wrapText(title, width)[at], max(w-len(indent)-lipgloss.Width(tail), 1))
			style := m.cfg.Theme.Title
			if stale {
				style = m.cfg.Theme.Dim
			}
			out[at] = indent + style.Render(cut) + tail
		}
	}
	out = append(out, footer...)
	for i := range out {
		out[i] = lipgloss.NewStyle().MaxWidth(max(w, 1)).Render(out[i])
	}
	return out
}

func (m *Model) paneAdjKey() (string, string) {
	if m.pane.finding > 0 {
		if f := m.paneOwner(); f != nil && m.byName[m.pane.project].reg.Adj && f.Key != "" {
			return f.Key, ""
		}
		return "", "question has no available adj decision key"
	}
	p := m.byName[m.pane.project]
	if p == nil {
		return "", "no adj in this project"
	}
	for _, r := range p.snap.EngineRuns {
		if r.ID == m.pane.run {
			if !p.reg.Adj {
				return r.Key, "no adj in this project"
			}
			if r.Key == "" {
				return "", "question has no decision key"
			}
			return r.Key, ""
		}
	}
	return "", "question has no decision key"
}

func (m *Model) paneAsk() *runrec.OwnerQuestion {
	if m.pane == nil || !m.paneQuestion() {
		return nil
	}
	if m.pane.finding > 0 {
		if f := m.paneOwner(); f != nil {
			return f.Ask
		}
		return nil
	}
	p := m.byName[m.pane.project]
	for _, r := range p.snap.EngineRuns {
		if r.ID == m.pane.run {
			return r.Question
		}
	}
	return nil
}

// paneRunQuestion is the wait text and the decision key of the pane's engine
// run: together they tell one question from the next.
func (m *Model) paneRunQuestion() (wait, key string) {
	if p := m.byName[m.pane.project]; p != nil {
		for _, r := range p.snap.EngineRuns {
			if r.ID == m.pane.run {
				return r.Wait, r.Key
			}
		}
	}
	return "", ""
}

// refreshAnswerStatus follows the resumed run until its next state change, or
// until it pauses again with other wait text, which is a new question. The
// tracking writes the status line only while the line still shows what it
// wrote last or is empty (typing in the field clears it), so another message
// stays until something replaces it (S134).
func (m *Model) refreshAnswerStatus() {
	p := m.pane
	if p == nil || !p.answered {
		return
	}
	write := func(text string) {
		if m.actionStatus == p.answerStatus || m.actionStatus == "" {
			m.actionStatus, p.answerStatus = text, text
		}
	}
	project := m.byName[p.project]
	for _, r := range project.snap.EngineRuns {
		if r.ID != p.run {
			continue
		}
		// A wait that reads "resume waits for a slot" is this answer waiting, not a
		// new question (S274).
		if p.answerState != "" && r.State != p.answerState || (r.Pending == "permission" || p.answerState == "" && r.State == "paused" && !r.ResumeWaiting) && (r.Wait != p.answerWait || r.Key != p.answerKey) {
			p.answered = false
			write("")
			return
		}
		text := "sending answer"
		if p.answerDone {
			text = "answered"
		}
		if r.State != "paused" {
			p.answerState = r.State
			text = "answered"
			for i := len(r.Roles) - 1; !p.answerPermission && i >= 0; i-- {
				role := r.Roles[i]
				if role.EndedAt.IsZero() && role.Round > 0 {
					text += fmt.Sprintf("; %s resumed (round %d)", role.Role, role.Round)
					break
				}
			}
		}
		notice := p.answerNotice
		if r.State != "paused" {
			// The wait note is stale once the run has started.
			notice = strings.TrimSuffix(strings.TrimSuffix(notice, daemon.ResumeWaitNote), "; ")
		}
		if notice != "" {
			text += "; " + notice
		}
		write(text)
		return
	}
	p.answered = false
	write("")
}

// answerInFlight is true while an answer to the pane's run is being sent.
func (m *Model) answerInFlight() bool {
	for _, a := range m.actionFlights[m.pane.run] {
		if a.verb == "answer" {
			return true
		}
	}
	return false
}
