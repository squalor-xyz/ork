// SPDX-License-Identifier: GPL-3.0-or-later

package engine

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

var (
	backtickToken   = regexp.MustCompile("`([^`]+)`")
	cliFixtureName  = regexp.MustCompile(`^[a-z][a-z0-9]*(-[a-z0-9]+)+$`)
	cliFixtureWord  = regexp.MustCompile(`^[a-z][a-z0-9]+$`)
	fixtureWordText = regexp.MustCompile(`\bfixture`)
)

// cliFixtureFindings lists the backticked names that an Implement line about
// internal/cli/render_test.go and a fixture adds, which the checkout's
// cliRenderFixtureFiles table does not list, when Files lacks the file that
// holds the table (S1621, *proposed*). It returns nil for a checkout without
// that file or one whose table cannot be read.
func cliFixtureFindings(root, raw string) []string {
	if info, err := os.Stat(filepath.Join(root, cliFixturesPath)); err != nil || !info.Mode().IsRegular() {
		return nil
	}
	for _, line := range strings.Split(sliceChecklistSections(raw)["Files"], "\n") {
		if m := filesLine.FindStringSubmatch(line); m != nil && lineAnchor.ReplaceAllString(m[1], "") == cliFixturesPath {
			return nil
		}
	}
	table := worktreeCLIFixtureFiles(root)
	if table == nil {
		return nil
	}
	var findings []string
	var seen []string
	for _, line := range strings.Split(ImplementBody(raw), "\n") {
		if !strings.Contains(line, cliRenderTestPath) || !fixtureWordText.MatchString(line) {
			continue
		}
		for _, m := range backtickToken.FindAllStringSubmatch(line, -1) {
			name := m[1]
			if !cliFixtureName.MatchString(name) && !cliFixtureWord.MatchString(name) {
				continue
			}
			if slices.Contains(seen, name) || tableListsAll(table, []string{name}) {
				continue
			}
			seen = append(seen, name)
			findings = append(findings, fmt.Sprintf("- `%s` looks like a new CLI render fixture; `TestCLIRenderFixtureFilesCoverEveryFixture` needs it in `cliRenderFixtureFiles` in `%s`, which Files does not list.", name, cliFixturesPath))
		}
	}
	return findings
}

// cliFixtureSection builds the advisory section in slice id order (S1621,
// *proposed*), or returns nil when no slice has a finding.
func cliFixtureSection(findings map[string][]string) *BriefSection {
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
	b.WriteString("\nFor each line above, write a Finding: line after the slice's Ready: add `" + cliFixturesPath + "` to Files and an Implement step that adds the fixture and the files that print it. This list is advisory.")
	return &BriefSection{Title: "New CLI render fixtures", Body: b.String()}
}
