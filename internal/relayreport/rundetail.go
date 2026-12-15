// SPDX-License-Identifier: GPL-3.0-or-later

package relayreport

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

// detailStep is one dash_step row of a run with the readings dashboard.js
// makes of it in runSteps: its start and end, whether it is running, and its
// label.
type detailStep struct {
	row        map[string]any
	role       string
	round      int
	start, end time.Time // the zero time is NaN in the script
	running    bool
	label      string
}

func (s detailStep) timed() bool { return !s.start.IsZero() && !s.end.IsZero() }

// detailWait is a gap in which no step of the run ran.
type detailWait struct{ from, to time.Time }

// RunDetailText is the run detail panel of the dashboard page, as plain text
// (S1352, *proposed*): the panel dashboard.js draws in the browser from the
// report's dash_record row of run and its dash_step rows. It writes the heading,
// the record line, the Steps table with the script's columns, then the Timeline
// as one line per step (the script's stepLine) and one per wait, in start
// order. Times are the RFC3339 wall clock the builder wrote, not the viewing
// browser's zone. A step with no end reads "running" on a live run, up to the
// report's now, and has no end on a run that is not live, so its Time is "-" and
// the Timeline and the waits leave it out, as in runSteps, runWaits and
// drawTimeline. Every text ends with a newline.
func RunDetailText(r Report, run string) string {
	var record map[string]any
	var rows []map[string]any
	var now time.Time
	for _, row := range r.Rows {
		switch row["kind"] {
		case "dash_record":
			if record == nil && detailString(row, "run") == run {
				record = row
			}
		case "dash_step":
			if detailString(row, "run") == run {
				rows = append(rows, row)
			}
		case "dash_totals":
			if now.IsZero() {
				now = detailTime(detailString(row, "now"))
			}
		}
	}
	if record == nil {
		return "Run " + run + " has no record on this page yet.\n"
	}
	if now.IsZero() {
		now = detailTime(r.GeneratedAt)
	}
	var b strings.Builder
	b.WriteString("Run " + run + "\n\n")
	item := detailString(record, "item")
	if item == "" {
		item = "no slice"
	}
	state := detailString(record, "state")
	if state == "" {
		state = "no state"
	}
	updated := detailString(record, "updated")
	fmt.Fprintf(&b, "%s, %s, %s; created %s, updated %s.\n\n", detailString(record, "project"), item, state,
		detailWhen(detailString(record, "created")), detailWhen(updated))
	steps := detailSteps(rows, now, detailBool(record, "live"))
	if len(steps) == 0 {
		b.WriteString("No role steps recorded for this run.\n")
		return b.String()
	}
	b.WriteString("Steps\n")
	table := [][]string{{"Role", "Vendor", "Model", "Round", "Exit", "Tokens", "Cost", "Started", "Ended", "Time"}}
	for _, s := range steps {
		round := strconv.Itoa(s.round)
		if s.label != "" {
			round += " (" + s.label + ")"
		}
		ended := "running"
		if !s.running {
			ended = detailWhen(detailString(s.row, "ended"))
		}
		table = append(table, []string{s.role, detailString(s.row, "vendor"), detailString(s.row, "model"), round, detailExit(s),
			detailThousands(detailInt(s.row, "tokens")), detailCost(detailFloat(s.row, "cost_usd")),
			detailWhen(detailString(s.row, "started")), ended, detailMinSec(s)})
	}
	b.WriteString(detailTable(table, []bool{false, false, false, true, false, true, true, false, false, true}))
	b.WriteString("\nTimeline\n")
	type entry struct {
		start time.Time
		line  string
	}
	var entries []entry
	for _, s := range steps {
		if s.timed() {
			entries = append(entries, entry{s.start, detailStepLine(s)})
		}
	}
	for _, w := range detailWaits(detailTime(updated), steps) {
		entries = append(entries, entry{w.from, "wait " + detailAt(w.from) + " to " + detailAt(w.to) + ", " + detailSpan(w.to.Sub(w.from))})
	}
	slices.SortStableFunc(entries, func(a, c entry) int { return a.start.Compare(c.start) })
	for _, e := range entries {
		b.WriteString(e.line + "\n")
	}
	return b.String()
}

// detailSteps is runSteps of dashboard.js: the run's dash_step rows in i order,
// each with its start, its end and its label. A step that has not ended ends at
// now (but not before its start) and is running only while the run is live.
func detailSteps(rows []map[string]any, now time.Time, live bool) []detailStep {
	rows = slices.Clone(rows)
	slices.SortStableFunc(rows, func(a, b map[string]any) int { return detailInt(a, "i") - detailInt(b, "i") })
	var steps []detailStep
	gates := 0
	for _, row := range rows {
		ended := detailString(row, "ended")
		s := detailStep{row: row, role: detailString(row, "role"), round: detailInt(row, "round"), start: detailTime(detailString(row, "started")), running: ended == "" && live}
		switch {
		case ended != "":
			s.end = detailTime(ended)
		case s.running && !s.start.IsZero():
			s.end = now
			if s.start.After(now) {
				s.end = s.start
			}
		}
		s.label = detailLabel(s.role, s.round, gates)
		if s.role == "gate" {
			gates++
		}
		steps = append(steps, s)
	}
	return steps
}

// detailLabel is stepLabel of dashboard.js: "fix round N-1" for an implementer
// step of round 2 or more, "gate retry K" for every gate step after the run's
// first, where gates is the number of gate steps before it.
func detailLabel(role string, round, gates int) string {
	if role == "implementer" && round >= 2 {
		return "fix round " + strconv.Itoa(round-1)
	}
	if role == "gate" && gates >= 1 {
		return "gate retry " + strconv.Itoa(gates)
	}
	return ""
}

// detailWaits is runWaits of dashboard.js: each gap between the latest end so
// far and the next start in which no timed step runs, and, when no step is
// running, the gap from the last end to the run's update.
func detailWaits(updated time.Time, steps []detailStep) []detailWait {
	var timed []detailStep
	running := false
	for _, s := range steps {
		if s.timed() {
			timed = append(timed, s)
		}
		running = running || s.running
	}
	slices.SortStableFunc(timed, func(a, b detailStep) int { return a.start.Compare(b.start) })
	var waits []detailWait
	var last time.Time
	for _, s := range timed {
		if !last.IsZero() && s.start.After(last) {
			waits = append(waits, detailWait{last, s.start})
		}
		if s.end.After(last) {
			last = s.end
		}
	}
	if !running && !last.IsZero() && !updated.IsZero() && updated.After(last) {
		waits = append(waits, detailWait{last, updated})
	}
	return waits
}

// detailStepLine is stepLine of dashboard.js.
func detailStepLine(s detailStep) string {
	var who []string
	for _, part := range []string{s.role, detailString(s.row, "vendor"), detailString(s.row, "model")} {
		if part != "" {
			who = append(who, part)
		}
	}
	round := "round " + strconv.Itoa(s.round)
	if s.label != "" {
		round += " (" + s.label + ")"
	}
	cost := "cost not reported"
	if c := detailFloat(s.row, "cost_usd"); c > 0 {
		cost = detailMoney(c)
	}
	end := detailAt(s.end)
	if s.running {
		end = "now (running)"
	} else if ended := detailString(s.row, "ended"); ended != "" {
		end = detailWhen(ended)
	}
	return strings.Join(who, " ") + ", " + round + ": " + detailExit(s) + "; " + detailThousands(detailInt(s.row, "tokens")) + " tokens; " + cost + "; " +
		detailWhen(detailString(s.row, "started")) + " to " + end + ", " + detailMinSec(s)
}

func detailExit(s detailStep) string {
	if s.running {
		return "running"
	}
	if exit := detailString(s.row, "exit"); exit != "" {
		return exit
	}
	return "-"
}

// detailTable writes rows as aligned columns two spaces apart, right-aligning
// the columns marked in right, with no trailing space.
func detailTable(rows [][]string, right []bool) string {
	widths := make([]int, len(right))
	for _, row := range rows {
		for i, cell := range row {
			widths[i] = max(widths[i], utf8.RuneCountInString(cell))
		}
	}
	var b strings.Builder
	for _, row := range rows {
		var cells []string
		for i, cell := range row {
			pad := strings.Repeat(" ", widths[i]-utf8.RuneCountInString(cell))
			if right[i] {
				cells = append(cells, pad+cell)
			} else {
				cells = append(cells, cell+pad)
			}
		}
		b.WriteString(strings.TrimRight(strings.Join(cells, "  "), " ") + "\n")
	}
	return b.String()
}

// detailTime parses an RFC3339 time, or returns the zero time.
func detailTime(text string) time.Time {
	t, err := time.Parse(time.RFC3339, text)
	if err != nil {
		return time.Time{}
	}
	return t
}

// detailAt is fmtWhen of dashboard.js for a time, as "YYYY-MM-DD HH:MM" on the
// wall clock it carries.
func detailAt(t time.Time) string {
	if t.IsZero() {
		return "-"
	}
	return t.Format("2006-01-02 15:04")
}

// detailWhen is fmtWhen of dashboard.js for an RFC3339 text, or "-".
func detailWhen(text string) string { return detailAt(detailTime(text)) }

// detailRound is Math.round of the script: halves round up.
func detailRound(x float64) int { return int(math.Floor(x + 0.5)) }

// detailSpan is span of dashboard.js: "40s", "12m", "2h 5m" or "3d 4h".
func detailSpan(d time.Duration) string {
	s := detailRound(d.Seconds())
	if s < 60 {
		return strconv.Itoa(s) + "s"
	}
	m := detailRound(float64(s) / 60)
	if m < 60 {
		return strconv.Itoa(m) + "m"
	}
	if m < 48*60 {
		return fmt.Sprintf("%dh %dm", m/60, m%60)
	}
	return fmt.Sprintf("%dd %dh", m/1440, m%1440/60)
}

// detailMinSec is minSec of dashboard.js for a step: "40m 0s", or "-" for a
// step with no start or no end.
func detailMinSec(s detailStep) string {
	if !s.timed() {
		return "-"
	}
	secs := max(0, detailRound(s.end.Sub(s.start).Seconds()))
	return fmt.Sprintf("%dm %ds", secs/60, secs%60)
}

// detailMoney is money of dashboard.js.
func detailMoney(n float64) string {
	cents := detailRound(n * 100)
	return fmt.Sprintf("$%d.%02d", cents/100, cents%100)
}

func detailCost(n float64) string {
	if n > 0 {
		return detailMoney(n)
	}
	return "not reported"
}

// detailThousands is thousands of dashboard.js.
func detailThousands(n int) string {
	text := strconv.Itoa(n)
	digits := strings.TrimPrefix(text, "-")
	var b strings.Builder
	for i, c := range digits {
		if i > 0 && (len(digits)-i)%3 == 0 {
			b.WriteByte(',')
		}
		b.WriteRune(c)
	}
	return text[:len(text)-len(digits)] + b.String()
}

func detailString(row map[string]any, key string) string {
	s, _ := row[key].(string)
	return s
}

func detailBool(row map[string]any, key string) bool {
	b, _ := row[key].(bool)
	return b
}

// detailFloat reads a number the builder wrote as an int or a float, or a
// float64 after a JSON round trip.
func detailFloat(row map[string]any, key string) float64 {
	switch v := row[key].(type) {
	case int:
		return float64(v)
	case int64:
		return float64(v)
	case float64:
		return v
	}
	return 0
}

func detailInt(row map[string]any, key string) int { return int(detailFloat(row, key)) }
