// SPDX-License-Identifier: GPL-3.0-or-later

package engine

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// stateDocFindings flags a slice whose Files lists the run record source but
// not docs/state.md, where the fields of run.json are documented (S1743,
// proposed). It returns nil for a project without docs/state.md.
func stateDocFindings(root, raw string) []string {
	const record, doc = "internal/runrec/record.go", "docs/state.md"
	if info, err := os.Stat(filepath.Join(root, doc)); err != nil || !info.Mode().IsRegular() {
		return nil
	}
	var hasRecord bool
	for _, line := range strings.Split(sliceChecklistSections(raw)["Files"], "\n") {
		m := filesLine.FindStringSubmatch(line)
		if m == nil {
			continue
		}
		switch filepath.Clean(lineAnchor.ReplaceAllString(m[1], "")) {
		case doc:
			return nil
		case record:
			hasRecord = true
		}
	}
	if !hasRecord {
		return nil
	}
	return []string{"- Files lists `" + record + "` but not `" + doc + "`; a new or renamed run.json field must be documented there."}
}

// stateDocSection builds the advisory section in slice id order (S1743), or
// returns nil when no slice has a finding.
func stateDocSection(findings map[string][]string) *BriefSection {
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
	b.WriteString("\nIf the slice adds or renames a json field of the run record, add `docs/state.md` to Files and a step that documents it; write a `Finding:` line after the slice's Ready. This list is advisory: a slice that changes no field needs nothing.")
	return &BriefSection{Title: "Run record fields without docs/state.md", Body: b.String()}
}
