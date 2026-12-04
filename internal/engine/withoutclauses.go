// SPDX-License-Identifier: GPL-3.0-or-later

package engine

import (
	"regexp"
	"strings"
)

// withoutSpan finds named exclusions for S1081, prompted by S1068.
var withoutSpan = regexp.MustCompile("(?i)\\bwithout\\s+`([^`\n]+)`")

// implementExclusionsNote tells reviewers how to check S1081's S1068 exclusions.
const implementExclusionsNote = "Each line above is an Implement step that says to do something without a named value. At each place the change does it, check that no argument, variable or struct passed there still holds that value, for example a list built earlier that includes it."

// withoutClauses lists each line's distinct exclusions for S1081 so the indirect
// argument inclusion missed in S1068 can be checked at the call site.
func withoutClauses(implement string) []string {
	var out []string
	for _, line := range strings.Split(implement, "\n") {
		line = strings.TrimSpace(line)
		seen := make(map[string]bool)
		for _, match := range withoutSpan.FindAllStringSubmatch(line, -1) {
			span := match[1]
			if !seen[span] {
				out = append(out, "- `"+span+"`: "+line)
				seen[span] = true
			}
		}
	}
	return out
}
