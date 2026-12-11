// SPDX-License-Identifier: GPL-3.0-or-later

package engine

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// bareRefPathFindings lists each backticked relative path in the slice's
// sections other than Files that is not in Files and not in the checkout at
// root (S1615, *proposed*). A path with whitespace, an absolute path, a ./ or
// ../ path, a token with no "/" and a token whose last element has no "." is
// not a path to check. Each path is listed once, in section heading order.
func bareRefPathFindings(root, raw string) []string {
	sections := sliceChecklistSections(raw)
	listed := map[string]bool{}
	for _, line := range strings.Split(sections["Files"], "\n") {
		if m := filesLine.FindStringSubmatch(line); m != nil {
			listed[filepath.Clean(lineAnchor.ReplaceAllString(m[1], ""))] = true
		}
	}
	headings := make([]string, 0, len(sections))
	for heading := range sections {
		if heading != "Files" {
			headings = append(headings, heading)
		}
	}
	slices.Sort(headings)
	var findings []string
	seen := map[string]bool{}
	for _, heading := range headings {
		for _, m := range backtickedToken.FindAllStringSubmatch(sections[heading], -1) {
			path := lineAnchor.ReplaceAllString(m[1], "")
			if strings.ContainsAny(path, " \t\r\n") || filepath.IsAbs(path) ||
				strings.HasPrefix(path, "../") || strings.HasPrefix(path, "./") ||
				!strings.Contains(path, "/") || !strings.Contains(path[strings.LastIndex(path, "/")+1:], ".") {
				continue
			}
			if seen[path] || listed[filepath.Clean(path)] {
				continue
			}
			if _, err := os.Lstat(filepath.Join(root, path)); err == nil {
				continue
			}
			seen[path] = true
			findings = append(findings, fmt.Sprintf("- `%s` is neither in the checkout nor an absolute or ../ path; no role can read it.", path))
		}
	}
	return findings
}

// bareRefPathSection builds the advisory section in slice id order (S1615), or
// returns nil when no slice has a finding.
func bareRefPathSection(findings map[string][]string) *BriefSection {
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
	b.WriteString("\nIf the path is in another repo, name it from the project root as ../REPO/PATH so ork can copy it in (S1593); if it is a new file, list it in Files. Write a `Finding:` line after the slice's Ready. This list is advisory.")
	return &BriefSection{Title: "Reference paths not found", Body: b.String()}
}
