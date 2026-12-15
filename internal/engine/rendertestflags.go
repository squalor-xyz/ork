// SPDX-License-Identifier: GPL-3.0-or-later

package engine

import (
	"fmt"
	"slices"
	"strings"
)

// renderTestFlagFindings lists each part of a Check row that runs go test with
// -run naming TestRenderCLIViews or TestRenderTUIViews and no output flag
// (S1664, *proposed*). Both tests return at once when -renders is empty
// (internal/cli/render_test.go, internal/tui/render_views_test.go), and the TUI
// test also prints with -render-print, so such a row proves nothing. A part of
// an && chain is judged alone. The -run pattern is read as |-separated
// alternatives with ^ and $ stripped, so a longer name or a subtest is not
// flagged.
func renderTestFlagFindings(raw string) []string {
	var findings []string
	seen := map[string]bool{}
	for _, check := range sliceCheckCommands(raw) {
		for _, part := range splitAndChain(check.command) {
			stage := splitPipeline(part)[0]
			pattern, _, ok := goTestRunPattern(checkStage(stage, "/", "/").argv)
			if !ok || seen[part] {
				continue
			}
			test := ""
			for _, alt := range strings.Split(pattern, "|") {
				alt = strings.TrimSuffix(strings.TrimPrefix(alt, "^"), "$")
				if alt == "TestRenderCLIViews" || alt == "TestRenderTUIViews" {
					test = alt
					break
				}
			}
			if test == "" || hasRenderOutputFlag(strings.Fields(stage), test == "TestRenderTUIViews") {
				continue
			}
			seen[part] = true
			findings = append(findings, fmt.Sprintf("- `%s` runs %s with no -renders flag; the test returns at once and checks nothing.", part, test))
		}
	}
	return findings
}

// hasRenderOutputFlag reports whether words hold -renders, or -render-print when
// print is set, as "-flag X" or "-flag=X" (one or two dashes).
func hasRenderOutputFlag(words []string, print bool) bool {
	for _, word := range words {
		name, _, _ := strings.Cut(strings.TrimLeft(word, "-"), "=")
		if !strings.HasPrefix(word, "-") {
			continue
		}
		if name == "renders" || print && name == "render-print" {
			return true
		}
	}
	return false
}

func renderTestFlagsSection(findings map[string][]string) *BriefSection {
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
	b.WriteString("\nTestRenderCLIViews and TestRenderTUIViews return at once without -renders DIR (TestRenderTUIViews also runs with -render-print), so a Check row that runs one without it passes and proves nothing. For each line above, write a `Finding:` line after the slice's `Ready` with a fix: name the test or subtest that checks the change (for example a `TestRender...Fixture` test, or `TestRenderCLIViews/NAME` with `-renders DIR`), or add `-renders DIR`. This list is advisory: it alone does not make a slice not ready.")
	return &BriefSection{Title: "Render tests that render nothing", Body: b.String()}
}
