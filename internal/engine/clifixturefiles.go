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
	// cliFixturePathToken is a relative file path with a slash and an extension
	// (S1178, *proposed*).
	cliFixturePathToken = regexp.MustCompile(`(?:[A-Za-z0-9_.-]+/)+[A-Za-z0-9_.-]+\.[A-Za-z0-9]+`)
	// cliFixtureSentenceEnd is a period or semicolon followed by white space.
	cliFixtureSentenceEnd = regexp.MustCompile(`[.;]\s+`)
)

// cliFixtureFindings lists the backticked names that an Implement line about
// internal/cli/render_test.go and a fixture adds, which the checkout's
// cliRenderFixtureFiles table does not list, and for each such name a line
// for every documentation file that lists the fixtures in its
// `-render-fixture` list when Files lacks it (S1621, S1462, *proposed*). It
// returns nil for a checkout without the table file or one whose table cannot
// be read.
func cliFixtureFindings(root, raw string) []string {
	if info, err := os.Stat(filepath.Join(root, cliFixturesPath)); err != nil || !info.Mode().IsRegular() {
		return nil
	}
	var listed []string
	for _, line := range strings.Split(sliceChecklistSections(raw)["Files"], "\n") {
		if m := filesLine.FindStringSubmatch(line); m != nil {
			listed = append(listed, lineAnchor.ReplaceAllString(m[1], ""))
		}
	}
	table := worktreeCLIFixtureFiles(root)
	if table == nil {
		return nil
	}
	var docPaths []string
	for _, path := range []string{"docs/guide.md", "docs/design.md"} {
		if info, err := os.Stat(filepath.Join(root, path)); err == nil && info.Mode().IsRegular() && !slices.Contains(listed, path) {
			docPaths = append(docPaths, path)
		}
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
			if !slices.Contains(listed, cliFixturesPath) {
				findings = append(findings, fmt.Sprintf("- `%s` looks like a new CLI render fixture; `TestCLIRenderFixtureFilesCoverEveryFixture` needs it in `cliRenderFixtureFiles` in `%s`, which Files does not list.", name, cliFixturesPath))
			}
			if len(docPaths) > 0 {
				var quoted []string
				for _, path := range docPaths {
					quoted = append(quoted, "`"+path+"`")
				}
				findings = append(findings, fmt.Sprintf("- `%s` looks like a new CLI render fixture; `TestRenderFixtureDocsListEveryFixture` needs it in the `-render-fixture` list of %s, which Files does not list.", name, strings.Join(quoted, " and ")))
			}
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
	b.WriteString("\nFor each line above, write a Finding: line after the slice's Ready: add each file the line says Files does not list, and an Implement step that adds the fixture there and in the files that print it. This list is advisory.")
	return &BriefSection{Title: "New CLI render fixtures", Body: b.String()}
}

// cliFixturePathFindings lists each path that an Implement sentence naming
// cliRenderFixtureFiles adds and that CLIFixturePathAllowed rejects, once, in
// first-seen order (S1178, *proposed*). Other sentences and the table's own
// file are skipped. It returns nil for a checkout without that file.
func cliFixturePathFindings(root, raw string) []string {
	if info, err := os.Stat(filepath.Join(root, cliFixturesPath)); err != nil || !info.Mode().IsRegular() {
		return nil
	}
	var findings []string
	var seen []string
	for _, line := range strings.Split(ImplementBody(raw), "\n") {
		for _, sentence := range cliFixtureSentenceEnd.Split(line, -1) {
			if !strings.Contains(sentence, "cliRenderFixtureFiles") {
				continue
			}
			for _, file := range cliFixturePathToken.FindAllString(sentence, -1) {
				if file == cliFixturesPath || CLIFixturePathAllowed(file) || slices.Contains(seen, file) {
					continue
				}
				seen = append(seen, file)
				findings = append(findings, "- `"+file+"` is listed for `cliRenderFixtureFiles`, but `TestCLIRenderFixtureFilesCoverEveryFixture` accepts only a non-test `.go` file directly under `internal/cli` or `internal/relayreport`.")
			}
		}
	}
	return findings
}

// cliFixturePathSection builds the advisory section of the rejected fixture
// paths in slice id order (S1178, *proposed*), or returns nil when no slice has
// a finding.
func cliFixturePathSection(findings map[string][]string) *BriefSection {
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
	b.WriteString("\nFor each line above, write a Finding: line after the slice's Ready: correct the path in Implement to a non-test `.go` file directly under `internal/cli` or `internal/relayreport`. This list is advisory.")
	return &BriefSection{Title: "CLI render fixture paths the table test rejects", Body: b.String()}
}
