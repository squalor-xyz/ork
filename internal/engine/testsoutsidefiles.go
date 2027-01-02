// SPDX-License-Identifier: GPL-3.0-or-later

package engine

import (
	"fmt"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

// failingTestEntry is a Failing tests list item in the conventional shape
// (S1028): a bullet whose first token is a backticked test name, then a
// parenthesis that opens with the backticked path of the test's file. It
// captures the name and the path.
var failingTestEntry = regexp.MustCompile("^\\s*[-*+]\\s+`([A-Za-z_][A-Za-z0-9_.]*)`\\s*\\(`([^`]+)`")

// existingAndUnchanged marks a Failing tests entry whose test is existing
// and unchanged (S2020).
var existingAndUnchanged = regexp.MustCompile(`(?i)\bexisting and unchanged\b`)

// failingTestsOutsideFiles lists each Failing tests entry of a slice whose
// test file is not a path of its Files section (S1028). Line anchors are
// stripped on both sides; an absolute path, one that leaves the checkout and
// one with no extension in its last element are skipped. An entry whose head
// (after the path's closing backtick, up to the first colon of its first
// line) says existing and unchanged is skipped (S2020). The findings keep
// the order of the Failing tests lines. It is nil when nothing is found.
func failingTestsOutsideFiles(raw string) []string {
	sections := sliceChecklistSections(raw)
	listed := map[string]bool{}
	for _, line := range strings.Split(sections["Files"], "\n") {
		if m := filesLine.FindStringSubmatch(line); m != nil {
			listed[lineAnchor.ReplaceAllString(m[1], "")] = true
		}
	}
	var findings []string
	for _, line := range strings.Split(sections["Failing tests"], "\n") {
		m := failingTestEntry.FindStringSubmatch(line)
		if m == nil {
			continue
		}
		path := lineAnchor.ReplaceAllString(m[2], "")
		if head, _, _ := strings.Cut(line[failingTestEntry.FindStringIndex(line)[1]:], ":"); existingAndUnchanged.MatchString(head) {
			continue
		}
		// IsLocal is false for an absolute path and for one that leaves the checkout.
		if !filepath.IsLocal(path) || !strings.Contains(filepath.Base(path), ".") || listed[path] {
			continue
		}
		findings = append(findings, fmt.Sprintf("- `%s` is in `%s`, which the Files section does not list.", m[1], path))
	}
	return findings
}

// failingTestsOutsideFilesSection is the spec-check brief's Failing tests
// outside Files section (S1028): one line per finding, by slice id. It is nil
// when no slice has a finding.
func failingTestsOutsideFilesSection(findings map[string][]string) *BriefSection {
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
	b.WriteString("\nA test file that a Failing tests entry adds or edits belongs in Files, so every role and slicer plan-parallel see it. For each line above, write a Finding: line after the slice's Ready: add the path to Files, or correct the path in the entry. This list is advisory.")
	return &BriefSection{Title: "Failing tests outside Files", Body: b.String()}
}
