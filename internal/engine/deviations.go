// SPDX-License-Identifier: GPL-3.0-or-later

package engine

import (
	"regexp"
	"strings"
)

// numberedItem matches the trimmed text of a numbered item, such as "3. Deviations".
var numberedItem = regexp.MustCompile(`^\d+[.)]\s+(.*)$`)

// deviationsSection copies the Deviations part of an implementer report into a
// reviewer brief section, so the reviewer checks each deviation from the slice
// or the brief (S1824, adj 1104). The part starts at the first line that is a
// Markdown heading whose text starts with "deviations", or a numbered item or a
// bold label (`**Deviations**`) whose text starts with "deviations" (S1880). Text
// after a colon that follows the label on the same line is the first line of the
// part. A heading start
// runs to the next heading. A numbered start runs to the next numbered item at the
// same indent or to a heading. A bold start runs to the next bold line or heading.
// The part is nil when the report has no such start, when the part is empty, or
// when the part says none.
func deviationsSection(report string) *BriefSection {
	lines := strings.Split(report, "\n")
	start, first := -1, ""
	var ends func(string) bool
	for i, line := range lines {
		if text, ok := markdownHeading(line); ok {
			if strings.HasPrefix(strings.ToLower(strings.TrimSpace(text)), "deviations") {
				start, ends = i+1, isHeading
				break
			}
			continue
		}
		if rest, stop, ok := deviationsLabelLine(line); ok {
			start, first, ends = i+1, rest, stop
			break
		}
	}
	if start < 0 {
		return nil
	}
	var body []string
	if first != "" {
		body = append(body, first)
	}
	for _, line := range lines[start:] {
		if ends(line) {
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

// isHeading reports whether line is a Markdown heading.
func isHeading(line string) bool {
	_, ok := markdownHeading(line)
	return ok
}

// deviationsLabelLine reports whether line is a numbered item or a bold label
// whose text starts with "deviations". It returns the text after the label on
// that line and the rule that ends the part the line starts.
func deviationsLabelLine(line string) (string, func(string) bool, bool) {
	trimmed := strings.TrimSpace(line)
	if m := numberedItem.FindStringSubmatch(trimmed); m != nil {
		rest, ok := deviationsLabel(m[1])
		if !ok {
			return "", nil, false
		}
		indent := line[:len(line)-len(strings.TrimLeft(line, " \t"))]
		return rest, func(next string) bool {
			if isHeading(next) {
				return true
			}
			return next[:len(next)-len(strings.TrimLeft(next, " \t"))] == indent && numberedItem.MatchString(strings.TrimSpace(next))
		}, true
	}
	if !strings.HasPrefix(trimmed, "**") {
		return "", nil, false
	}
	rest, ok := deviationsLabel(trimmed)
	if !ok {
		return "", nil, false
	}
	return rest, func(next string) bool {
		return isHeading(next) || strings.HasPrefix(strings.TrimSpace(next), "**")
	}, true
}

// deviationsLabel reports whether text, with leading * and spaces removed, starts
// with "deviations". It returns the text after a : that follows the label (with
// optional * before the colon), with the * and spaces before the text removed.
// It returns "" when no colon follows the label.
func deviationsLabel(text string) (string, bool) {
	s := strings.TrimLeft(text, "* ")
	const label = "deviations"
	if len(s) < len(label) || !strings.EqualFold(s[:len(label)], label) {
		return "", false
	}
	rest := strings.TrimLeft(s[len(label):], "*")
	after, hasColon := strings.CutPrefix(rest, ":")
	if !hasColon {
		return "", true
	}
	return strings.TrimLeft(after, " *"), true
}
