// SPDX-License-Identifier: GPL-3.0-or-later

package tui

import (
	"fmt"
	"slices"
	"strings"
	"time"

	"charm.land/lipgloss/v2"
	"github.com/squalor-xyz/ork/internal/runrec"
	"github.com/squalor-xyz/ork/internal/slicercli"
	"github.com/squalor-xyz/ork/internal/source"
)

// boardLedgers includes proposed stale and recent data, preferring the active read.
func boardLedgers(s source.Snapshot) []slicercli.RelayRun {
	out := append([]slicercli.RelayRun(nil), s.Runs.Value...)
	seen := map[string]bool{}
	for _, r := range out {
		seen[r.ID] = true
	}
	for _, r := range s.BoardRuns.Value {
		if !seen[r.ID] {
			out = append(out, r)
			seen[r.ID] = true
		}
	}
	return out
}

// sliverShape is what a batched mid sliver changes in the display (S1601):
// no reviewer, and a gate that runs in code.
type sliverShape struct {
	noReviewer bool
	gateInCode bool
}

// runShape reports whether r is a batched mid sliver: a chain member before
// the last, with no review-each flag and no recorded reviewer or UI role.
func runShape(r source.EngineRun) sliverShape {
	if r.Chain == "" || r.SliverIndex >= r.SliverCount || r.ReviewEachSliver {
		return sliverShape{}
	}
	for _, role := range r.Roles {
		if role.Role == "reviewer" || role.Role == "ui" {
			return sliverShape{}
		}
	}
	shape := sliverShape{noReviewer: true, gateInCode: true}
	for _, role := range r.Roles {
		if role.Role == "gate" && role.Vendor != "" && role.Vendor != "ork" {
			shape.gateInCode = false
		}
	}
	return shape
}

func pipelineRoles(steps []runTreeStep, shape ...sliverShape) []string {
	roles := []string{"implementer", "reviewer", "gate"}
	if len(shape) > 0 && shape[0].noReviewer {
		roles = []string{"implementer", "gate"}
	}
	for _, s := range steps {
		if s.Role == "architect" {
			return append([]string{"architect"}, roles...)
		}
	}
	return roles
}

func laneIndexes(steps []runTreeStep) []int {
	orchestrators := map[string]bool{}
	known := map[string]bool{}
	for _, s := range steps {
		known[s.ID] = true
		if s.Role == "orchestrator" {
			orchestrators[s.ID] = true
		}
	}
	var out []int
	for i, s := range steps {
		if s.Parent == "" || !known[s.Parent] || orchestrators[s.Parent] {
			out = append(out, i)
		}
	}
	return out
}

func laneSteps(steps []runTreeStep) []runTreeStep {
	var out []runTreeStep
	for _, i := range laneIndexes(steps) {
		out = append(out, steps[i])
	}
	return out
}

func roleCounts(steps []runTreeStep) map[string]int {
	counts := map[string]int{}
	for _, s := range laneSteps(steps) {
		counts[s.Role]++
	}
	return counts
}

func (m *Model) pipeline(steps []runTreeStep, stale, compact bool, shape ...sliverShape) string {
	steps = laneSteps(steps)
	var parts []string
	phases := pipelinePhases(steps)
	for _, role := range pipelineRoles(steps, shape...) {
		phase := phases[role]
		text := role
		if len(shape) > 0 && shape[0].gateInCode && role == "gate" {
			text = "gate in code"
		}
		style := m.cfg.Theme.Dim
		switch phase {
		case "done":
			style = m.cfg.Theme.Passed
		case "start":
			if !stale {
				text = "[" + text + "]"
			}
			style = m.cfg.Theme.Running
		case "wait":
			text += " waiting"
			style = m.cfg.Theme.Warn
		case "fail":
			style = m.cfg.Theme.Error
		}
		if stale {
			style = m.cfg.Theme.Dim
		}
		if compact {
			parts = append(parts, text)
		} else {
			parts = append(parts, style.Render(text))
		}
	}
	sep := " > "
	if compact {
		sep = ">"
	}
	return strings.Join(parts, sep)
}

func (m *Model) pipelineLine(steps []runTreeStep, stale bool, width int) string {
	return m.pipelineLineRound(steps, stale, width, true)
}

// pipelineLineRound is pipelineLine; showRound is false when the bar's own
// round word already says it. The round is the fix rounds plus one.
func (m *Model) pipelineLineRound(steps []runTreeStep, stale bool, width int, showRound bool, shape ...sliverShape) string {
	line := m.pipeline(steps, stale, false, shape...)
	n := roleCounts(steps)["implementer"]
	round := fmt.Sprintf("round %d", fixRounds(steps)+1)
	if showRound && n > 0 && lipgloss.Width(line)+2+len(round) <= width {
		return line + strings.Repeat(" ", width-lipgloss.Width(line)-len(round)) + m.cfg.Theme.Dim.Render(round)
	}
	// Drop the round, then whole roles from the right at very narrow widths.
	parts := strings.Split(line, " > ")
	for len(parts) > 0 && lipgloss.Width(strings.Join(parts, " > ")) > width {
		parts = parts[:len(parts)-1]
	}
	return strings.Join(parts, " > ")
}

// A live run is quiet past heardAmber (amber, the cue "!") and stalled past
// heardRed (red, the cue "!!"): heardRed is slicer's stale cutoff, the glossary's
// "30 minutes with no event". The cue is a word so mono keeps it.
const (
	heardAmber = 10 * time.Minute
	heardRed   = 30 * time.Minute
)

// clockOrDay is the time of day in now's zone, with the day ("Oct 27 16:42")
// when it is not now's day.
func clockOrDay(at, now time.Time) string {
	at = at.In(now.Location())
	if at.Year() == now.Year() && at.YearDay() == now.YearDay() {
		return at.Format("15:04")
	}
	return at.Format("Jan 2 15:04")
}

// heardCell is lastHeard for a row, where room is short: a run that waits says
// how long ("wait 19m"), not the clock. The pane and the detail line keep the
// clock (S154).
func (m *Model) heardCell(r slicercli.RelayRun) (string, lipgloss.Style) {
	if since, ok := waitingSince(r); ok {
		return "wait " + elapsed(m.cfg.Now().Sub(since)), m.cfg.Theme.Dim
	}
	return m.lastHeard(r)
}

// lastHeard is the quiet-time cell of a run. A run that waits on the owner, or
// has a step in phase wait, has not gone quiet: it says when the wait began
// instead, in the clock's zone and dim (S154).
func (m *Model) lastHeard(r slicercli.RelayRun) (string, lipgloss.Style) {
	if r.State == "queued" {
		// A run queued behind the cap has not started, so it has not gone quiet. It
		// says how long it has waited, dim and with no cue (S267). engineLedger puts
		// the engine run's CreatedAt in UpdatedAt.
		at, err := time.Parse(time.RFC3339Nano, r.UpdatedAt)
		if err != nil {
			return "queued", m.cfg.Theme.Dim
		}
		return "queued " + elapsed(m.cfg.Now().Sub(at)), m.cfg.Theme.Dim
	}
	if since, ok := waitingSince(r); ok {
		return "waiting since " + clockOrDay(since, m.cfg.Now()), m.cfg.Theme.Dim
	}
	at, err := time.Parse(time.RFC3339Nano, r.UpdatedAt)
	if err != nil {
		return "", m.cfg.Theme.Dim
	}
	age := m.cfg.Now().Sub(at)
	if !boardLive(r.State) {
		return "heard " + elapsed(age), m.cfg.Theme.Dim
	}
	cue := ""
	style := m.cfg.Theme.Dim
	if age > heardAmber {
		cue = "! "
		style = m.cfg.Theme.Warn
	}
	if age > heardRed || r.State == "stale" {
		cue = "!! "
		style = m.cfg.Theme.Error
	}
	return cue + "heard " + elapsed(age), style
}

// waitingSince is when the run's wait on the owner began. An engine run that
// is awaiting approval or paused carries its wait start in UpdatedAt (see
// engineLedger). Any other run takes the newest wait step's updated_at, or its
// own when the step has none. A run that is neither live nor waiting on the
// owner (ended, stopped, committed) is not waiting, whatever its ledger kept.
func waitingSince(r slicercli.RelayRun) (time.Time, bool) {
	if !boardLive(r.State) && !ownerWaitState(r.State) {
		return time.Time{}, false
	}
	if !ownerWaitState(r.State) {
		if !ledgerWaiting(r) {
			return time.Time{}, false
		}
		for i := len(r.Steps) - 1; i >= 0; i-- {
			if r.Steps[i].Phase != "wait" {
				continue
			}
			if at, err := time.Parse(time.RFC3339Nano, r.Steps[i].UpdatedAt); err == nil {
				return at, true
			}
			break
		}
	}
	at, err := time.Parse(time.RFC3339Nano, r.UpdatedAt)
	return at, err == nil
}

// waitStart is when an engine run's wait on the owner began. Older records have
// no durable wait-start timestamp, so their last update stands in. It is zero
// when the record has neither.
func waitStart(r source.EngineRun) time.Time {
	if r.ResumeWaiting && !r.ResumeQueuedAt.IsZero() {
		return r.ResumeQueuedAt
	}
	if !r.WaitStartedAt.IsZero() {
		return r.WaitStartedAt
	}
	return r.UpdatedAt
}

// engineLedger is the ledger the board shows for an engine run. The engine owns
// the state; a linked ledger supplies only its steps. A run that waits on the
// owner has no quiet time to report, so UpdatedAt carries the start of the wait.
// A run queued behind the cap has none either: UpdatedAt carries when it was
// queued, its CreatedAt, or nothing when the record has none (S267).
func engineLedger(ledger slicercli.RelayRun, r source.EngineRun) slicercli.RelayRun {
	ledger.State = r.State
	if at := waitStart(r); ownerWaitState(r.State) && !at.IsZero() {
		ledger.UpdatedAt = at.Format(time.RFC3339Nano)
	}
	if r.State == "queued" {
		ledger.UpdatedAt = ""
		if !r.CreatedAt.IsZero() {
			ledger.UpdatedAt = r.CreatedAt.Format(time.RFC3339Nano)
		}
	}
	return ledger
}

func (m *Model) paneBoardRun() slicercli.RelayRun {
	p := m.byName[m.pane.project]
	if p == nil {
		return slicercli.RelayRun{}
	}
	id := m.pane.run
	if !m.pane.ledger {
		for _, r := range p.snap.EngineRuns {
			if r.ID == id {
				for _, ledger := range boardLedgers(p.snap) {
					if r.RelayRun != "" && ledger.ID == r.RelayRun {
						return engineLedger(ledger, r)
					}
				}
				ledger, _ := engineBoard(r)
				return engineLedger(ledger, r)
			}
		}
	}
	for _, r := range boardLedgers(p.snap) {
		if r.ID == id {
			return r
		}
	}
	return slicercli.RelayRun{}
}

func (m *Model) boardLines(steps []runTreeStep, width int) []string {
	r := m.paneBoardRun()
	live := r.State != "stale" && boardLive(r.State)
	var shape sliverShape
	if run, ok := m.paneEngineRun(); ok {
		shape = runShape(run)
	}
	bar := treeClip(stageBar(steps, m.treeFrame, live, shape), width)
	if !live {
		bar = m.cfg.Theme.Dim.Render(bar)
	}
	// The bar says "fix N" or "gate" once there is one to say, so only a run
	// without a round word keeps a round on this line.
	lines := []string{bar, m.pipelineLineRound(steps, !live, width, roundWord(steps) == "", shape)}
	// Last heard sits on the bar's line, after its round word. A
	// pane too narrow for both keeps it on a line of its own.
	if heard, style := m.lastHeard(r); heard != "" {
		if strings.HasPrefix(heard, "heard ") || strings.Contains(heard, " heard ") {
			heard = strings.Replace(heard, "heard ", "last heard ", 1) + " ago"
		}
		if lipgloss.Width(bar)+2+lipgloss.Width(heard) <= width {
			lines[0] += "  " + style.Render(heard)
		} else {
			lines = append(lines, style.Render(treeClip(heard, width)))
		}
	}
	if live {
		if activity := m.paneActivity(); len(activity) > 0 {
			lines = append(lines, m.cfg.Theme.Dim.Render(treeClip("activity "+sparkline(activity, m.cfg.ASCII)+"  last 5m", width)))
		}
	}
	// The newest check row's command, as `ork status` says it (S325, adj 696).
	if run, ok := m.paneEngineRun(); ok && run.LastCheck != nil {
		lines = append(lines, m.cfg.Theme.Dim.Render(lastCheckLine(*run.LastCheck, width)))
	}
	return lines
}

// lastCheckLine is the check's text cut to width. A line too long is cut in the
// command, so the result and the round, which the line is there to show, stay.
// A pane too narrow to keep them beside a command clips the whole line.
func lastCheckLine(c source.EngineCheck, width int) string {
	text := c.Text()
	if lipgloss.Width(text) <= width {
		return text
	}
	prefix, command, suffix := c.Parts()
	if room := width - lipgloss.Width(prefix) - lipgloss.Width(suffix); room >= 4 {
		return prefix + treeClip(command, room) + suffix
	}
	return treeClip(text, width)
}

// boardTail lists the roles that have not begun. In a sliver's tree (nested)
// they sit under the sliver node, two levels in (S62).
func (m *Model) boardTail(steps []runTreeStep, width, roleWidth int, nested bool) []string {
	if !boardLive(m.paneBoardRun().State) {
		return nil
	}
	var lines []string
	run, ok := m.paneEngineRun()
	var shape sliverShape
	if ok {
		shape = runShape(run)
	}
	for _, role := range pipelineRoles(steps, shape) {
		begun := false
		for _, step := range laneSteps(steps) {
			if step.Role == role {
				begun = true
			}
		}
		if !begun {
			text := fmt.Sprintf(". %-*s queued", roleWidth, role)
			if nested {
				text = "    " + text
			}
			if shape.gateInCode && role == "gate" {
				text += "  in code"
			} else if plan := plannedEntry(run.Lineup, role); plan != "" {
				text += "  " + plan
			}
			lines = append(lines, m.cfg.Theme.Dim.Render(treeClip(text, width)))
		}
	}
	return lines
}

// paneEngineRun is the engine run the open pane shows, when it shows one.
func (m *Model) paneEngineRun() (source.EngineRun, bool) {
	p := m.byName[m.pane.project]
	if p == nil || m.pane.ledger {
		return source.EngineRun{}, false
	}
	for _, r := range p.snap.EngineRuns {
		if r.ID == m.pane.run {
			return r, true
		}
	}
	return source.EngineRun{}, false
}

// plannedEntry is the vendor, model and effort a role has planned: the first
// entry of its chain. The gate is the resumed reviewer, so it follows the
// reviewer's chain when it has none (the engine's rule). It is "" when the run
// has no plan for the role.
func plannedEntry(lineup map[string][]runrec.LineupEntry, role string) string {
	chain := lineup[role]
	if len(chain) == 0 && role == "gate" {
		chain = lineup["reviewer"]
	}
	if len(chain) == 0 {
		return ""
	}
	return entryText(chain[0])
}

// entryText is "vendor model effort", leaving out what the entry has not set.
func entryText(e runrec.LineupEntry) string {
	var parts []string
	for _, field := range []string{e.Vendor, e.Model, e.Effort} {
		if field != "" {
			parts = append(parts, treeText(field))
		}
	}
	return strings.Join(parts, " ")
}

// recentActiveTime counts the union of completed worker intervals. A step's
// updated_at is its end only once its phase is done or fail.
func recentActiveTime(steps []slicercli.Step) (time.Duration, bool) {
	type interval struct{ begin, end time.Time }
	var intervals []interval
	for _, step := range steps {
		if step.Phase != "done" && step.Phase != "fail" {
			continue
		}
		switch step.Role {
		case "implementer", "reviewer", "gate", "architect":
		default:
			continue
		}
		begin, beginErr := time.Parse(time.RFC3339Nano, step.BeganAt)
		end, endErr := time.Parse(time.RFC3339Nano, step.UpdatedAt)
		if beginErr != nil || endErr != nil || end.Before(begin) {
			continue
		}
		intervals = append(intervals, interval{begin, end})
	}
	if len(intervals) == 0 {
		return 0, false
	}
	slices.SortFunc(intervals, func(a, b interval) int { return a.begin.Compare(b.begin) })
	current := intervals[0]
	var active time.Duration
	for _, next := range intervals[1:] {
		if next.begin.After(current.end) {
			active += current.end.Sub(current.begin)
			current = next
		} else if next.end.After(current.end) {
			current.end = next.end
		}
	}
	return active + current.end.Sub(current.begin), true
}

// isSpecCheckRun reports a ledger run that holds only spec-check steps: the
// batch readiness check before a wave (adj 164) writes one, and it is not a
// relay run, so Recent leaves it out (S333, adj 284). A run with no step, or with
// any other role, is a run.
func isSpecCheckRun(r slicercli.RelayRun) bool {
	return len(r.Steps) > 0 && !slices.ContainsFunc(r.Steps, func(s slicercli.Step) bool { return s.Role != "spec-check" })
}

// outcomeGlyphs are the pass and fail marks of a Recent outcome: "✓" and "✗",
// or "+" and "x" with the ASCII option (S390, adj 418).
func outcomeGlyphs(ascii bool) (pass, fail string) {
	if ascii {
		return "+", "x"
	}
	return "✓", "✗"
}

// recentRows lists the runs that ended in the last hour, newest first: landed,
// stopped and failed runs, not spec-check results.
func (m *Model) recentRows() []ovRow {
	var rows []ovRow
	for i, p := range m.projects {
		if !p.loaded || p.setup() || (m.active >= 0 && i != m.active) {
			continue
		}
		// The ledger run of a slice that ork landed reads "landed" (S119).
		// A landing whose cleanup failed says so (S148).
		landed, cleanupFailed := map[string]bool{}, map[string]bool{}
		for _, run := range p.snap.EngineRuns {
			if run.Landed && run.RelayRun != "" {
				landed[run.RelayRun] = true
				cleanupFailed[run.RelayRun] = run.CleanupFailed != ""
			}
		}
		for _, r := range p.snap.BoardRuns.Value {
			at, err := time.Parse(time.RFC3339Nano, r.UpdatedAt)
			if r.State != "ended" || err != nil || m.cfg.Now().Sub(at) > time.Hour || isSpecCheckRun(r) {
				continue
			}
			pass, fail := outcomeGlyphs(m.cfg.ASCII)
			glyph := "~ stopped"
			if r.Outcome == "pass" {
				glyph = pass + " pass"
			}
			if r.Outcome == "fail" {
				glyph = fail + " fail"
			}
			if landed[r.ID] && r.Outcome == "pass" {
				glyph = pass + " landed"
				if cleanupFailed[r.ID] {
					glyph += ", cleanup failed"
				}
			}
			began, _ := time.Parse(time.RFC3339Nano, r.BeganAt)
			duration := elapsed(at.Sub(began))
			if active, ok := recentActiveTime(r.Steps); ok {
				duration += " (active " + elapsed(active) + ")"
			}
			counts := map[string]int{}
			for _, step := range r.Steps {
				counts[step.Role]++
			}
			recorded := func(role string) string {
				if counts[role] == 0 {
					return "-"
				}
				return fmt.Sprint(counts[role])
			}
			cells := []string{glyph, strings.Join(r.Items, ","), duration, "ended " + elapsed(m.cfg.Now().Sub(at)) + " ago", fmt.Sprintf("impl %d  review %s  gate %s", counts["implementer"], recorded("reviewer"), recorded("gate"))}
			rows = append(rows, ovRow{ledgerID: r.ID, project: i, name: p.reg.Name, style: m.cfg.Theme.Dim, text: strings.Join(cells, "  "), cells: cells, ended: at})
		}
	}
	slices.SortStableFunc(rows, func(a, b ovRow) int { return b.ended.Compare(a.ended) })
	return rows
}

func runClock(r slicercli.RelayRun, now time.Time) time.Time {
	if r.State == "stale" || r.State == "ended" {
		if at, e := time.Parse(time.RFC3339Nano, r.UpdatedAt); e == nil {
			return at
		}
	}
	return now
}

func (m *Model) boardRowParts(r slicercli.RelayRun, steps []runTreeStep, shape ...sliverShape) []relayRowPart {
	pipeline := m.pipeline(steps, r.State == "stale", true, shape...)
	bar := stageBar(steps, m.treeFrame, r.State != "stale" && boardLive(r.State), shape...)
	// Last heard follows the bar (and its round) and goes before the pipeline.
	parts := []relayRowPart{{header: bar, text: bar}}
	if heard, _ := m.lastHeard(r); heard != "" {
		parts = append(parts, relayRowPart{header: heard, text: heard})
	}
	return append(parts, relayRowPart{header: pipeline, text: pipeline})
}

func engineBoard(r source.EngineRun) (slicercli.RelayRun, []runTreeStep) {
	updated := r.CreatedAt
	var steps []runTreeStep
	for _, role := range r.Roles {
		phase := "start"
		if !role.EndedAt.IsZero() {
			phase = "done"
			if role.Exit != "ok" {
				phase = "fail"
			}
		}
		steps = append(steps, runTreeStep{Step: slicercli.Step{Role: role.Role, Phase: phase}, round: role.Round})
		if role.StartedAt.After(updated) {
			updated = role.StartedAt
		}
		if role.EndedAt.After(updated) {
			updated = role.EndedAt
		}
	}
	// A role that writes output is heard from, so its last output counts like a
	// role time (S394, *proposed*, adj 427).
	for _, w := range r.Working {
		if w.LastOutput.After(updated) {
			updated = w.LastOutput
		}
	}
	stamp := ""
	if !updated.IsZero() {
		stamp = updated.Format(time.RFC3339Nano)
	}
	return slicercli.RelayRun{State: r.State, UpdatedAt: stamp}, steps
}

// ownerWaitState reports the engine states in which the run waits on the owner
// and nothing runs.
func ownerWaitState(state string) bool {
	return state == "awaiting-approval" || state == "paused"
}

// boardLive excludes finished, suspended and owner-wait runs from live-only
// board cues: the bar, the queued rows, the spinner and the activity line stay
// still while nothing runs (S154).
func boardLive(state string) bool {
	switch state {
	case "ended", "stopped", "paused", "committed", "awaiting-approval":
		return false
	default:
		return true
	}
}

// ledgerOwnerQuestion identifies an unanswered owner question on an external
// ledger wait. A plain wait or approval wait has no question to show.
func ledgerOwnerQuestion(r slicercli.RelayRun) *slicercli.LedgerQuestion {
	if r.State == "ended" {
		return nil
	}
	for _, s := range r.Steps {
		if s.Phase == "wait" && s.WaitingOn == "owner" && s.Question != nil && s.Question.AnsweredAt == "" && len(s.Question.Answer) == 0 {
			return s.Question
		}
	}
	return nil
}

// ledgerExternalQuestion returns the latest unanswered question on a live run.
// Needs you deliberately continues using ledgerOwnerQuestion.
func ledgerExternalQuestion(r slicercli.RelayRun) *slicercli.LedgerQuestion {
	if r.State == "stale" || !boardLive(r.State) {
		return nil
	}
	var latest *slicercli.LedgerQuestion
	var latestAt time.Time
	for _, s := range r.Steps {
		q := s.Question
		if q == nil || q.AnsweredAt != "" || len(q.Answer) > 0 {
			continue
		}
		at, _ := time.Parse(time.RFC3339Nano, q.AskedAt)
		if latest == nil || !at.Before(latestAt) {
			latest, latestAt = q, at
		}
	}
	return latest
}
