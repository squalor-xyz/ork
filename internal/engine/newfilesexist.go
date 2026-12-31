// SPDX-License-Identifier: GPL-3.0-or-later

package engine

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/squalor-xyz/ork/internal/codemap"
)

// newFilesThatExist lists each path a slice's Files section marks `(new)`
// that already exists in the checkout at root (S913). A line anchor is
// stripped first; an absolute path or one that leaves root is skipped. The
// findings keep the order of the Files lines, without repeats.
func newFilesThatExist(root, raw string) []string {
	var findings []string
	seen := map[string]bool{}
	for _, line := range strings.Split(sliceChecklistSections(raw)["Files"], "\n") {
		m := filesLine.FindStringSubmatch(line)
		if m == nil || !codemap.MarkedNew(m[2]) {
			continue
		}
		path := lineAnchor.ReplaceAllString(m[1], "")
		// IsLocal is false for an absolute path and for one that leaves root.
		if !filepath.IsLocal(path) || seen[path] {
			continue
		}
		if _, err := os.Stat(filepath.Join(root, path)); err != nil {
			continue
		}
		seen[path] = true
		findings = append(findings, fmt.Sprintf("- `%s` is marked (new) but already exists in the checkout.", path))
	}
	return findings
}

// missingNewFiles lists each path a slice's Files section marks `(new)` that
// does not exist under root (S1558). A line anchor is stripped first; an
// absolute path or one that leaves root is skipped. The findings keep the
// order of the Files lines, without repeats. Any stat error other than
// non-existence is not reported.
func missingNewFiles(root, raw string) []string {
	var findings []string
	seen := map[string]bool{}
	for _, line := range strings.Split(sliceChecklistSections(raw)["Files"], "\n") {
		m := filesLine.FindStringSubmatch(line)
		if m == nil || !codemap.MarkedNew(m[2]) {
			continue
		}
		path := lineAnchor.ReplaceAllString(m[1], "")
		// IsLocal is false for an absolute path and for one that leaves root.
		if !filepath.IsLocal(path) || seen[path] {
			continue
		}
		if _, err := os.Stat(filepath.Join(root, path)); !os.IsNotExist(err) {
			continue
		}
		seen[path] = true
		findings = append(findings, path)
	}
	return findings
}

// newFilesExistSection is the spec-check brief's New files that already
// exist section: one line per finding, by slice id. It is nil when no slice
// has a finding.
func newFilesExistSection(findings map[string][]string) *BriefSection {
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
	b.WriteString("\nA Files line marked (new) names a file the slice creates. For each path above, write a Finding: line after the slice's Ready: drop the (new) mark and give the line range the slice edits, or name the new path the slice means. This list is advisory.")
	return &BriefSection{Title: "New files that already exist", Body: b.String()}
}
