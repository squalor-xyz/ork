// SPDX-License-Identifier: GPL-3.0-or-later

package engine

import (
	"context"
	"regexp"
	"strings"

	"github.com/squalor-xyz/ork/internal/runrec"
)

// timedEvent is one `Timed event:` line of an implementer report: a span the
// slice records, with the function where it opens and the one where it closes
// (S769, adj 800, `roles.reviewer-timed-events`).
type timedEvent struct{ Name, Opens, Closes string }

// timedEventLine matches the start of a Timed event line, after the optional
// list marker that testsLine in report.go allows. Group 1 is the rest of the
// line.
var timedEventLine = regexp.MustCompile(`^(?:(?:[-*+]|\d+[.)])[ \t]+)?Timed event:(.*)$`)

// parseTimedEvents reads the Timed event lines of a report, in report order. A
// line `Timed event: NAME | opens: WHERE | closes: WHERE`, with no `|` inside a
// value and no empty value, gives an event. Any other line that starts with
// `Timed event:` is returned trimmed in unparsed.
func parseTimedEvents(report string) (events []timedEvent, unparsed []string) {
	for _, line := range strings.Split(report, "\n") {
		line = strings.TrimSuffix(line, "\r")
		m := timedEventLine.FindStringSubmatch(line)
		if m == nil {
			continue
		}
		if ev, ok := parseTimedEventFields(m[1]); ok {
			events = append(events, ev)
		} else {
			unparsed = append(unparsed, strings.TrimSpace(line))
		}
	}
	return events, unparsed
}

// diffOpensFriction checks the added lines kept by decisionDiffLines.
// This literal scan includes comments and does not join split calls.
func diffOpensFriction(lines []decisionLine) bool {
	for _, line := range lines {
		if strings.Contains(line.text, "OpenFriction(") {
			return true
		}
	}
	return false
}

// frictionEventSection supplies an advisory fallback when the implementer
// reported no timed events. An unavailable read leaves the result unknown.
func (e *Engine) frictionEventSection(ctx context.Context, rec runrec.Record, change branchChangeResult) *BriefSection {
	lines, unavailable := e.branchDecisionLines(ctx, rec, change)
	if len(unavailable) > 0 {
		return &BriefSection{
			Title: "Friction event",
			Body: "Check incomplete: the branch diff against the base could not be read.\n\n" +
				"Whether the diff opens a friction event is not known. This note is advisory and never blocks the run.",
		}
	}
	body := "The diff opens no friction event."
	if diffOpensFriction(lines) {
		body = "The diff opens a friction event."
	}
	return &BriefSection{
		Title: "Friction event",
		Body:  body + "\n\nAn added line outside a test file calls OpenFriction. A memory-only wait does not. ork did not check further. This note is advisory and never blocks the run.",
	}
}

func parseTimedEventFields(rest string) (timedEvent, bool) {
	parts := strings.Split(rest, "|")
	if len(parts) != 3 {
		return timedEvent{}, false
	}
	name := strings.TrimSpace(parts[0])
	opens, okOpens := strings.CutPrefix(strings.TrimSpace(parts[1]), "opens:")
	closes, okCloses := strings.CutPrefix(strings.TrimSpace(parts[2]), "closes:")
	opens, closes = strings.TrimSpace(opens), strings.TrimSpace(closes)
	if name == "" || !okOpens || !okCloses || opens == "" || closes == "" {
		return timedEvent{}, false
	}
	return timedEvent{Name: name, Opens: opens, Closes: closes}, true
}

// timedEventsSection lists the timed events the newest implementer report
// names, with the function where each opens and closes, so the reviewer checks
// them against the owner decision without tracing call chains (S769, adj 800).
// It returns nil when the report holds no Timed event line. The section is
// advisory: ork does not check the lines, and a malformed line never pauses the
// run.
func (e *Engine) timedEventsSection(rec runrec.Record) *BriefSection {
	_, text := e.latestReport(rec, RoleImplementer)
	events, unparsed := parseTimedEvents(text)
	if len(events) == 0 && len(unparsed) == 0 {
		return nil
	}
	var b strings.Builder
	b.WriteString("The implementer reported these timed events and where each opens and closes. ork did not check the lines. Read each named function and check that the event opens and closes where the Owner decisions or the slice's text say. A mismatch is a `[fix]`.\n")
	if len(events) > 0 {
		b.WriteString("\n")
		for _, ev := range events {
			b.WriteString("- " + ev.Name + ": opens in " + ev.Opens + "; closes in " + ev.Closes + "\n")
		}
	}
	if len(unparsed) > 0 {
		b.WriteString("\nork could not parse these lines (the shape is `Timed event: NAME | opens: FUNCTION PATH:LINE | closes: FUNCTION PATH:LINE`). Read them as written:\n\n")
		for _, line := range unparsed {
			b.WriteString("- " + line + "\n")
		}
	}
	return &BriefSection{Title: "Timed events", Body: strings.TrimRight(b.String(), "\n")}
}
