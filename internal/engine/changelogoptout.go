// SPDX-License-Identifier: GPL-3.0-or-later

package engine

import (
	"context"
	"encoding/json"
	"regexp"
	"slices"
	"strings"
)

// noChangelogPattern matches an Implement line that opts out of the changelog.
var noChangelogPattern = regexp.MustCompile(`(?i)\bno changelog\b`)

// changelogOptOutFindings lists each Implement line of raw that says no
// changelog, when on is true: the project keeps one entry per slice in
// landed-changed/ and the gate fails a slice without it (adj 404). The list is
// advisory (S1411, *proposed*).
func changelogOptOutFindings(on bool, raw string) []string {
	if !on {
		return nil
	}
	var findings []string
	for _, line := range strings.Split(ImplementBody(raw), "\n") {
		line = strings.TrimSpace(line)
		if !noChangelogPattern.MatchString(line) {
			continue
		}
		findings = append(findings, "- Implement line `"+line+"` says no changelog, but the project keeps one entry per slice in `landed-changed/` (adj 404), and the gate fails a slice without it.")
	}
	return findings
}

// changelogOptOutSection builds the advisory section in slice id order
// (S1411, *proposed*), or returns nil when no slice has a finding.
func changelogOptOutSection(findings map[string][]string) *BriefSection {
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
	b.WriteString("\nFor each line above, write a Finding: line under the slice's Ready: that asks for a step that runs `slicer changelog add ID --text '...'`. This list is advisory.")
	return &BriefSection{Title: "Changelog entry required", Body: b.String()}
}

// changelogRequired reports whether the project's slicer config sets
// changelog_path, so the project keeps one entry per slice (S332, adj 404).
// A config read or decode failure reads as not required, so it adds no section.
func changelogRequired(ctx context.Context, d Deps, root string) bool {
	raw, err := d.Slicer.ConfigAll(ctx, root)
	if err != nil {
		return false
	}
	var cfg struct {
		Path string `json:"changelog_path"`
	}
	if err := json.Unmarshal(raw, &cfg); err != nil {
		return false
	}
	return cfg.Path != ""
}
