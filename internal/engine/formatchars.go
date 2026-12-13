// SPDX-License-Identifier: GPL-3.0-or-later

package engine

import (
	"fmt"
	"strings"
	"unicode"
)

func formatCharLines(lines []decisionLine) []string {
	var findings []string
	for _, line := range lines {
		var codes []string
		var visible strings.Builder
		for _, r := range line.text {
			if unicode.Is(unicode.Cf, r) {
				code := fmt.Sprintf("U+%04X", r)
				codes = append(codes, code)
				visible.WriteString("<" + code + ">")
			} else {
				visible.WriteRune(r)
			}
		}
		if len(codes) > 0 {
			findings = append(findings, line.path+": "+strings.Join(codes, ", ")+": "+visible.String())
			if len(findings) == 20 {
				break
			}
		}
	}
	return findings
}

func formatCharsSection(lines []decisionLine, unavailable []string) *BriefSection {
	findings := formatCharLines(lines)
	if len(findings) == 0 && len(unavailable) == 0 {
		return nil
	}
	var parts []string
	if len(findings) > 0 {
		parts = append(parts, strings.Join(findings, "\n"))
	}
	if len(unavailable) > 0 {
		parts = append(parts, "Check incomplete: the branch diff against the base could not be read.")
	}
	parts = append(parts, "Invisible format and bidi control characters change how code reads without changing what tests see. Check each one is intended. This check is advisory and does not block the run.")
	return &BriefSection{Title: "Format characters", Body: strings.Join(parts, "\n\n")}
}
