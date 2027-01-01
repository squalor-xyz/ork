// SPDX-License-Identifier: GPL-3.0-or-later

package engine

import (
	"regexp"
	"strings"
	"unicode"
)

// requiresChildItems reports whether the slice's Check section names item as
// a parent, as in "with parent ID" or the `--parent ID` flag of a Check
// command (S1757). The match ignores case and takes the ID as a whole word.
func requiresChildItems(raw, item string) bool {
	if item == "" {
		return false
	}
	check := sliceChecklistSections(raw)["Check"]
	if check == "" {
		return false
	}
	check = strings.Map(func(r rune) rune {
		if unicode.IsSpace(r) {
			return ' '
		}
		return r
	}, check)
	re := regexp.MustCompile(`(?i)\bparent[\s=]+` + regexp.QuoteMeta(item) + `\b`)
	return re.MatchString(check)
}
