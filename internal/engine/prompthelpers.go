// SPDX-License-Identifier: GPL-3.0-or-later

package engine

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
)

// promptHelperFindings lists unlisted role prompts that name ork api when
// Implement names it (S1079, adj 915). Missing directories and unreadable
// files produce no findings. Files anchors are stripped before matching.
func promptHelperFindings(root, raw string) []string {
	if !strings.Contains(ImplementBody(raw), "ork api") {
		return nil
	}
	listed := map[string]bool{}
	for _, line := range strings.Split(sliceChecklistSections(raw)["Files"], "\n") {
		if m := filesLine.FindStringSubmatch(line); m != nil {
			listed[lineAnchor.ReplaceAllString(m[1], "")] = true
		}
	}
	const dir = "internal/roles/prompts"
	entries, err := os.ReadDir(filepath.Join(root, dir))
	if err != nil {
		return nil
	}
	var findings []string
	for _, entry := range entries {
		path := dir + "/" + entry.Name()
		if !entry.Type().IsRegular() || !strings.HasSuffix(entry.Name(), ".md") || listed[path] {
			continue
		}
		body, err := os.ReadFile(filepath.Join(root, path))
		if err != nil {
			continue
		}
		var lines []string
		for i, line := range strings.Split(string(body), "\n") {
			if strings.Contains(line, "ork api") {
				lines = append(lines, strconv.Itoa(i+1))
			}
		}
		if len(lines) == 0 {
			continue
		}
		label := "line"
		if len(lines) > 1 {
			label = "lines"
		}
		findings = append(findings, fmt.Sprintf("- `%s` names ork api on %s %s; if this slice changes which ork api helpers a role is told about, check that this prompt still agrees.", path, label, strings.Join(lines, ", ")))
	}
	return findings
}

// promptHelperSection builds the advisory section in slice id order
// (S1079, adj 915), or returns nil when no slice has a finding.
func promptHelperSection(findings map[string][]string) *BriefSection {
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
	b.WriteString("\nThese role prompts name ork api commands outside the Helpers section that the brief builds. If the slice changes which helpers a role may run or is told about, write a Finding: line after the slice's Ready: add each prompt that must change to Files, or say under Not in this slice why it stays. This list is advisory.")
	return &BriefSection{Title: "Role prompts that name ork api", Body: b.String()}
}
