// SPDX-License-Identifier: GPL-3.0-or-later

package engine

import (
	"fmt"
	"regexp"
	"strings"

	"github.com/squalor-xyz/ork/internal/runrec"
)

// checkLogCompareMax caps the shared lines a brief lists (S1809).
const checkLogCompareMax = 40

// checkLogCompareSentence tells the reviewer and the gate how to read the lines.
// It does not decide relevance (adj 1205).
const checkLogCompareSentence = "These lines appear in both logs. A slice that changes test output settings should have changed them; judge whether a line that remains means a setting has no effect."

// These patterns are what normalizeCheckLine removes (S1809, adj 1206).
var (
	checkLogISOTime  = regexp.MustCompile(`\d{4}-\d{2}-\d{2}[T ]\d{2}:\d{2}:\d{2}(?:[.,]\d+)?(?:Z|[+-]\d{2}:?\d{2})?`)
	checkLogClock    = regexp.MustCompile(`\b\d{1,2}:\d{2}:\d{2}(?:\.\d+)?\b`)
	checkLogDuration = regexp.MustCompile(`[\[(]?\s*<?\s*\b\d+(?:\.\d+)?\s*(?:ns|µs|us|ms|s|m|h)(?:\s*\d+(?:\.\d+)?\s*(?:ns|µs|us|ms|s|m|h))*\b\s*[\])]?`)
	checkLogSpaces   = regexp.MustCompile(`\s+`)
)

// normalizeCheckLine removes ISO-8601 timestamps, clock times and durations from
// a check log line, collapses its spaces and trims it (S1809).
func normalizeCheckLine(line string) string {
	s := checkLogISOTime.ReplaceAllString(line, " ")
	s = checkLogClock.ReplaceAllString(s, " ")
	s = checkLogDuration.ReplaceAllString(s, " ")
	return strings.TrimSpace(checkLogSpaces.ReplaceAllString(s, " "))
}

// checkLogCompareSection compares the newest non-slice check record, the one
// roundCheckSection shows, with the newest earlier record of the same command
// (S1809). It lists the normalized lines the two logs share, in the order of the
// newer log, at most checkLogCompareMax of them. It returns nil when there is no
// such base round, when either log cannot be read or when no line is shared,
// because the comparison is advisory.
func checkLogCompareSection(runDir string, checks []runrec.CheckRecord) *BriefSection {
	var cur *runrec.CheckRecord
	for i := len(checks) - 1; i >= 0; i-- {
		if !checks[i].Slice {
			cur = &checks[i]
			break
		}
	}
	if cur == nil {
		return nil
	}
	var base *runrec.CheckRecord
	for i := len(checks) - 1; i >= 0; i-- {
		if c := &checks[i]; !c.Slice && c.Command == cur.Command && c.Round < cur.Round {
			base = c
			break
		}
	}
	if base == nil {
		return nil
	}
	curLog, err := readCheckLogFull(runDir, cur.Log)
	if err != nil {
		return nil
	}
	baseLog, err := readCheckLogFull(runDir, base.Log)
	if err != nil {
		return nil
	}
	// S1516, proposed: filter the slicer check warnings out of both logs
	// before comparing, as roundCheckSection does, so shared warning lines
	// are not listed.
	curLog = withoutSlicerWarnings(curLog)
	baseLog = withoutSlicerWarnings(baseLog)
	inBase := map[string]bool{}
	for _, line := range strings.Split(baseLog, "\n") {
		inBase[normalizeCheckLine(line)] = true
	}
	var lines []string
	seen := map[string]bool{}
	left := 0
	for _, line := range strings.Split(curLog, "\n") {
		n := normalizeCheckLine(line)
		if n == "" || seen[n] || !inBase[n] {
			continue
		}
		seen[n] = true
		if len(lines) < checkLogCompareMax {
			lines = append(lines, n)
		} else {
			left++
		}
	}
	if len(lines) == 0 {
		return nil
	}
	if left > 0 {
		lines = append(lines, fmt.Sprintf("%d more shared lines left out", left))
	}
	list := strings.Join(lines, "\n")
	fence := fenceFor(list)
	body := fmt.Sprintf("This compares round %d's check log %s with round %d's check log %s. Timestamps and durations are removed from both.\n\n%s\n%s\n%s\n\n%s",
		cur.Round, cur.Log, base.Round, base.Log, fence, list, fence, checkLogCompareSentence)
	return &BriefSection{Title: fmt.Sprintf("Check log lines also in round %d", base.Round), Body: body}
}
