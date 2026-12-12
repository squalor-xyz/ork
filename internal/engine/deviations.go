// SPDX-License-Identifier: GPL-3.0-or-later

package engine

import "strings"

// deviationsSection copies the Deviations part of an implementer report into a
// reviewer brief section, so the reviewer checks each deviation from the slice
// or the brief (S1824, adj 1104). The part is the lines after the first heading
// whose text starts with "deviations", up to the next heading or the end of the
// report. It is nil when the report has no such heading, when the part is empty,
// or when the part says none.
func deviationsSection(report string) *BriefSection {
	lines := strings.Split(report, "\n")
	start := -1
	for i, line := range lines {
		if text, ok := markdownHeading(line); ok && strings.HasPrefix(strings.ToLower(strings.TrimSpace(text)), "deviations") {
			start = i + 1
			break
		}
	}
	if start < 0 {
		return nil
	}
	var body []string
	for _, line := range lines[start:] {
		if _, ok := markdownHeading(line); ok {
			break
		}
		body = append(body, line)
	}
	for len(body) > 0 && strings.TrimSpace(body[0]) == "" {
		body = body[1:]
	}
	for len(body) > 0 && strings.TrimSpace(body[len(body)-1]) == "" {
		body = body[:len(body)-1]
	}
	if len(body) == 0 {
		return nil
	}
	text := strings.Join(body, "\n")
	said := strings.TrimPrefix(strings.TrimSuffix(strings.ToLower(strings.TrimSpace(text)), "."), "- ")
	if said == "none" {
		return nil
	}
	return &BriefSection{Title: "Implementer deviations", Body: "The implementer's report states these deviations from the slice or the brief. Check each one against the spec step it departs from, and report a finding when it leaves the slice's stated outcome undone.\n\n" + text}
}

// markdownHeading returns the text of a Markdown heading line: one to six #
// characters and a space, then the text. It reports false for any other line.
func markdownHeading(line string) (string, bool) {
	n := 0
	for n < len(line) && n < 7 && line[n] == '#' {
		n++
	}
	if n < 1 || n > 6 || n >= len(line) || line[n] != ' ' {
		return "", false
	}
	return line[n+1:], true
}
