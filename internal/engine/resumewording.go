// SPDX-License-Identifier: GPL-3.0-or-later

package engine

import (
	"encoding/json"
	"regexp"
	"slices"
	"strings"

	"github.com/squalor-xyz/ork/internal/slicercli"
)

// resumeWord matches resume wording, ignoring case and on word boundaries.
var resumeWord = regexp.MustCompile(`(?i)\b(resume|resumes|resumed|resuming|same[- ]session)\b`)

// resumeWordingLines returns one "HEADING: line" entry for each lead or
// Implement line of the slice that says resume or same session, lead first,
// in text order. It returns nil when raw is not JSON or holds no slice.
func resumeWordingLines(raw []byte) []string {
	var detail slicercli.Detail
	if err := json.Unmarshal(raw, &detail); err != nil || detail.Slice == nil {
		return nil
	}
	var out []string
	scan := func(heading, text string) {
		for _, line := range strings.Split(text, "\n") {
			if resumeWord.MatchString(withoutCitedKeys(line)) {
				out = append(out, heading+": "+strings.TrimSpace(line))
			}
		}
	}
	for _, lead := range detail.Slice.Lead {
		scan("Lead", lead)
	}
	for _, section := range detail.Slice.Sections {
		if section.Heading == "Implement" {
			scan("Implement", section.Body)
		}
	}
	return out
}

// resumeWordingSection is the brief's Resume wording section for the spec
// check (adj 960, adj 1571): one "- ID: HEADING: line" per line, IDs sorted,
// then the advice. It is nil when no item has a line.
func resumeWordingSection(lines map[string][]string) *BriefSection {
	var ids []string
	for id, l := range lines {
		if len(l) > 0 {
			ids = append(ids, id)
		}
	}
	if len(ids) == 0 {
		return nil
	}
	slices.Sort(ids)
	var b strings.Builder
	for _, id := range ids {
		for _, l := range lines[id] {
			b.WriteString("- " + id + ": " + l + "\n")
		}
	}
	b.WriteString("\nThese slices have a local planned implementer, and these lines speak of resuming a session. A claude-local or codex-local role never resumes: every fix round and retry starts fresh (adj 960). For each line, decide whether it tells the implementer or the reader that a local role resumes. If it does, the slice is not ready: name the line and the corrected wording. A line about a cloud role, about resuming a run, or that says there is no resume is fine. This list is advisory.")
	return &BriefSection{Title: "Resume wording", Body: b.String()}
}
