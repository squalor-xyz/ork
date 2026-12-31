// SPDX-License-Identifier: GPL-3.0-or-later

package engine

import (
	"regexp"
	"slices"
	"strconv"
)

// heldWord matches hold markers, not the word "held" alone (S982, S1524).
var heldWord = regexp.MustCompile("(?i)\\bheld\\s*:|\\bheld\\s+(?:on|for|until|pending)\\s+(?:(?:the|an?)\\s+)?(?:adj\\b|decision\\b|`)|\\b(?:slice|step)\\s+(?:is|stays|remains)\\s+held\\b|\\b(?:waits\\s+on|blocked\\s+on)\\b")

// heldCitedLines keeps lines with a hold marker that cite an adj id or key (S982, S1524).
func heldCitedLines(lines []decisionLine) []proposedCite {
	var out []proposedCite
	for _, line := range lines {
		text := withoutInsertionQuotes(line.text)
		if !heldWord.MatchString(text) {
			continue
		}
		cite := proposedCite{path: line.path, text: line.text}
		for _, num := range decisionIDs(text) {
			id, err := strconv.Atoi(num)
			if err == nil && id > 0 && !slices.Contains(cite.ids, id) {
				cite.ids = append(cite.ids, id)
			}
		}
		for _, m := range pathKeyMatches(text) {
			cite.keys = append(cite.keys, m[1])
		}
		for _, m := range decisionCitation.FindAllStringSubmatch(text, -1) {
			cite.keys = append(cite.keys, m[1])
		}
		slices.Sort(cite.keys)
		cite.keys = slices.Compact(cite.keys)
		if len(cite.ids)+len(cite.keys) > 0 {
			out = append(out, cite)
		}
	}
	return out
}
