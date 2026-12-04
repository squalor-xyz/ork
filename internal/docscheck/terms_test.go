// SPDX-License-Identifier: GPL-3.0-or-later

package docscheck

import (
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"testing"
)

// termDocs are the live docs, help text and package docs read from the repo
// root that must not call the terminal UI "the dashboard" (S1099, adj 928).
var termDocs = []string{
	"README.md", "PROJECT.md", "NOTICE", "AGENTS.md", "cmd/ork/main.go",
	"docs/glossary.md", "docs/guide.md", "docs/design.md", "docs/how-it-works.md",
	"docs/state.md", "docs/slivering.md", "docs/manual-steps.md",
	"docs/boundaries.md", "docs/tui.md",
}

// dashboardTermProblems returns one "name:line: text" entry for each line of
// text that names docs/dashboard.md without saying it is the web dashboard doc
// (web or S1101), or that calls the terminal UI the dashboard: "terminal
// dashboard", "the dashboard" or "dashboard and engine", case-insensitive,
// with none of "ork dashboard", "web" or "page" on the line.
func dashboardTermProblems(name, text string) []string {
	var out []string
	for i, line := range strings.Split(text, "\n") {
		lower := strings.ToLower(line)
		bad := false
		if strings.Contains(line, "docs/dashboard.md") && !strings.Contains(lower, "web") && !strings.Contains(line, "S1101") {
			bad = true
		}
		for _, phrase := range []string{"terminal dashboard", "the dashboard", "dashboard and engine"} {
			if strings.Contains(lower, phrase) && !strings.Contains(lower, "ork dashboard") && !strings.Contains(lower, "web") && !strings.Contains(lower, "page") {
				bad = true
			}
		}
		if bad {
			out = append(out, name+":"+strconv.Itoa(i+1)+": "+strings.TrimSpace(line))
		}
	}
	return out
}

// The checker of TestNoDashboardMeansTUI flags the TUI meaning and lets the
// web meaning through.
// ork:passes-on-base
func TestDashboardTermProblems(t *testing.T) {
	text := strings.Join([]string{
		"A terminal dashboard and engine.",        // 1: bad
		"See docs/dashboard.md for the screens.",  // 2: bad
		"`docs/dashboard.md` (the web dashboard)", // 3: web
		"docs/dashboard.md, S1101's doc",          // 4: S1101
		"Run ork dashboard to open the dashboard", // 5: ork dashboard
		"The Dashboard page lists runs",           // 6: page
		"ork: Dashboard and Engine",               // 7: bad, any case
		"the dash.cache key",                      // 8: fine
		"The TUI shows runs.",                     // 9: fine
		"Open the dashboard in a web browser",     // 10: web
	}, "\n")
	want := []string{
		"x.md:1: A terminal dashboard and engine.",
		"x.md:2: See docs/dashboard.md for the screens.",
		"x.md:7: ork: Dashboard and Engine",
	}
	if got := dashboardTermProblems("x.md", text); !reflect.DeepEqual(got, want) {
		t.Fatalf("dashboardTermProblems:\n got %q\nwant %q", got, want)
	}
}

func TestNoDashboardMeansTUI(t *testing.T) {
	root := filepath.Join("..", "..")
	var problems []string
	for _, name := range termDocs {
		b, err := os.ReadFile(filepath.Join(root, name))
		if err != nil {
			t.Errorf("read %s: %v", name, err)
			continue
		}
		problems = append(problems, dashboardTermProblems(name, string(b))...)
	}
	internal := filepath.Join(root, "internal")
	err := filepath.WalkDir(internal, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if d.Name() == "testdata" {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		b, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		problems = append(problems, dashboardTermProblems(filepath.ToSlash(rel), string(b))...)
		return nil
	})
	if err != nil {
		t.Fatalf("walk internal: %v", err)
	}
	for _, p := range problems {
		t.Errorf("calls the TUI the dashboard: %s", p)
	}

	if b, err := os.ReadFile(filepath.Join(root, "docs", "tui.md")); err != nil {
		t.Errorf("docs/tui.md: %v", err)
	} else if first, _, _ := strings.Cut(string(b), "\n"); first != "# TUI" {
		t.Errorf("docs/tui.md first line %q, want %q", first, "# TUI")
	}

	b, err := os.ReadFile(filepath.Join(root, "docs", "glossary.md"))
	if err != nil {
		t.Fatalf("read docs/glossary.md: %v", err)
	}
	for _, entry := range []string{"**TUI.**", "**Dashboard.**"} {
		found := false
		for _, line := range strings.Split(string(b), "\n") {
			if strings.HasPrefix(line, entry) {
				found = true
			}
		}
		if !found {
			t.Errorf("docs/glossary.md has no line starting %s", entry)
		}
	}
}
