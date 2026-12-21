// SPDX-License-Identifier: GPL-3.0-or-later

package engine

import (
	"fmt"
	"path/filepath"
	"slices"
	"strings"
)

// cliRenderBodyFindings lists each line of cliRenderTestPath that holds a
// phrase of the slice's Removed phrases line, ignoring case, in line order, as
// "- PATH:N: TEXT" with TEXT trimmed and cut to supersededLineChars (S1318). It
// returns nil when the slice names no phrase, when Files lists the test file or
// no path under internal/cli/, or when the checkout has no such file.
func cliRenderBodyFindings(root, raw string) []string {
	phrases := removedPhrases(raw)
	cliPath := false
	for _, line := range strings.Split(sliceChecklistSections(raw)["Files"], "\n") {
		m := filesLine.FindStringSubmatch(line)
		if m == nil {
			continue
		}
		path := lineAnchor.ReplaceAllString(m[1], "")
		if path == cliRenderTestPath {
			return nil
		}
		if strings.HasPrefix(path, "internal/cli/") {
			cliPath = true
		}
	}
	if !cliPath {
		return nil
	}
	text, err := readDecisionKeyFile(filepath.Join(root, cliRenderTestPath))
	if err != nil {
		return nil
	}
	lower := make([]string, len(phrases))
	for i, p := range phrases {
		lower[i] = strings.ToLower(p)
	}
	var findings []string
	for n, line := range strings.Split(text, "\n") {
		folded := strings.ToLower(line)
		if !slices.ContainsFunc(lower, func(p string) bool { return strings.Contains(folded, p) }) {
			continue
		}
		line = strings.TrimSpace(line)
		if r := []rune(line); len(r) > supersededLineChars {
			line = string(r[:supersededLineChars])
		}
		findings = append(findings, fmt.Sprintf("- %s:%d: %s", cliRenderTestPath, n+1, line))
	}
	return findings
}

// cliRenderBodySection builds the advisory section of the render test bodies
// that hold a removed phrase, in slice id order (S1318), or returns nil when no
// slice has a finding.
func cliRenderBodySection(findings map[string][]string) *BriefSection {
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
	b.WriteString("\nFor each line above, write a Finding: line after the slice's Ready: add `" + cliRenderTestPath + "` to Files and an Implement step that updates those bodies. This list is advisory.")
	return &BriefSection{Title: "CLI render test bodies", Body: b.String()}
}
