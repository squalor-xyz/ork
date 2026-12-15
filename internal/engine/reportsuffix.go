// SPDX-License-Identifier: GPL-3.0-or-later

package engine

import (
	"fmt"
	"regexp"
	"slices"
	"strings"
)

// reportGoPath is the file that holds ReadReport's name rules.
const reportGoPath = "internal/engine/report.go"

// reportSuffixName is a plain file name: no path, and a lowercase extension.
var reportSuffixName = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]*\.[a-z]+$`)

// reportSuffixFindings lists each backticked plain file name in a slice's
// Implement that runReport or ReadReport would have to serve, when the name
// ends in none of reportSuffixes and Files lacks reportGoPath (S1264,
// *proposed*). It returns nil when Implement names neither reader, or when
// Files lists the file.
func reportSuffixFindings(raw string) []string {
	for _, line := range strings.Split(sliceChecklistSections(raw)["Files"], "\n") {
		if m := filesLine.FindStringSubmatch(line); m != nil && lineAnchor.ReplaceAllString(m[1], "") == reportGoPath {
			return nil
		}
	}
	body := ImplementBody(raw)
	if !strings.Contains(body, "runReport") && !strings.Contains(body, "ReadReport") {
		return nil
	}
	var findings []string
	var seen []string
	for _, m := range backtickToken.FindAllStringSubmatch(body, -1) {
		name := m[1]
		if !reportSuffixName.MatchString(name) || strings.HasSuffix(name, ".go") || hasReportSuffix(name) || slices.Contains(seen, name) {
			continue
		}
		seen = append(seen, name)
		findings = append(findings, fmt.Sprintf("- `%s` is served through runReport or ReadReport, which read only names ending in %s (`%s`, `readRunFile`); Files does not list that file.", name, reportSuffixList(), reportGoPath))
	}
	return findings
}

// reportSuffixList writes reportSuffixes for a sentence: ".md, .log or -exit.txt".
func reportSuffixList() string {
	last := len(reportSuffixes) - 1
	return strings.Join(reportSuffixes[:last], ", ") + " or " + reportSuffixes[last]
}

// reportSuffixSection builds the advisory section in slice id order (S1264,
// *proposed*), or returns nil when no slice has a finding.
func reportSuffixSection(findings map[string][]string) *BriefSection {
	var ids []string
	for id, list := range findings {
		if len(list) > 0 {
			ids = append(ids, id)
		}
	}
	if len(ids) == 0 {
		return nil
	}
	slices.Sort(ids)
	var b strings.Builder
	for _, id := range ids {
		for _, finding := range findings[id] {
			b.WriteString("- " + id + ": " + strings.TrimPrefix(finding, "- ") + "\n")
		}
	}
	b.WriteString("\nFor each line above, write a Finding: line after the slice's Ready: add `" + reportGoPath + "` to Files with a step that admits the suffix, or name the reader that serves the file. This list is advisory.")
	return &BriefSection{Title: "Run files ReadReport refuses", Body: b.String()}
}
