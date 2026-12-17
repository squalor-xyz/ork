// SPDX-License-Identifier: GPL-3.0-or-later

package engine

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/squalor-xyz/ork/internal/clitest"
	"github.com/squalor-xyz/ork/internal/runrec"
)

func TestSameGoTokens(t *testing.T) {
	for _, tc := range []struct {
		name string
		a, b string
		same bool
	}{
		{"line comment added", "package p\n\nfunc F() int { return 1 }\n", "package p\n\n// F returns one.\nfunc F() int { return 1 }\n", true},
		{"line comment edited", "package p\n\nvar x = 1 // old\n", "package p\n\nvar x = 1 // new\n", true},
		{"line comment removed", "package p\n\nvar x = 1 // old\n", "package p\n\nvar x = 1\n", true},
		{"block comment edited", "/* a\nb */\npackage p\n", "/* c */\npackage p\n", true},
		{"doc comment edited", "package p\n\n// F is old.\nfunc F() {}\n", "package p\n\n// F is new.\nfunc F() {}\n", true},
		{"blank lines and indentation", "package p\n\nfunc F() {\n\treturn\n}\n", "package p\n\n\n\nfunc F() {\n        return\n}\n", true},
		{"written and inserted semicolon", "package p\n\nvar x = 1;\n", "package p\n\nvar x = 1\n", true},
		{"identifier changed", "package p\n\nfunc F() {}\n", "package p\n\nfunc G() {}\n", false},
		{"string literal changed", "package p\n\nvar s = \"a\"\n", "package p\n\nvar s = \"b\"\n", false},
		{"string literal holding slashes changed", "package p\n\nvar u = \"http://x\"\n", "package p\n\nvar u = \"http://y\"\n", false},
		{"statement added", "package p\n\nfunc F() {\n\tx++\n}\n", "package p\n\nfunc F() {\n\tx++\n\tx++\n}\n", false},
		{"go directive added", "package p\n", "//go:build linux\n\npackage p\n", false},
		{"go directive edited", "//go:build linux\n\npackage p\n", "//go:build darwin\n\npackage p\n", false},
		{"build tag removed", "// +build linux\n\npackage p\n", "package p\n", false},
		{"scan error against identical copy", "package p\n\nvar s = \"open\n", "package p\n\nvar s = \"open\n", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := sameGoTokens(tc.a, tc.b); got != tc.same {
				t.Fatalf("sameGoTokens = %v, want %v", got, tc.same)
			}
		})
	}
}

const (
	unchangedBaseSrc    = "package tui\n\n// Model draws the pane.\nfunc Model() int { return 1 }\n"
	unchangedCommentSrc = "package tui\n\n// Model draws the pane, with a new comment.\nfunc Model() int { return 1 }\n"
	unchangedCodeSrc    = "package tui\n\n// Model draws the pane.\nfunc Model() int { return 2 }\n"
	unchangedModel      = "internal/tui/model.go"
)

// unchangedCase is one diff of TestUIPassBriefNotesUnchangedTUIViews. base maps a
// changed path to its base text (git show base:PATH); a changed path that base
// does not list fails the show, as a new file does. files is what the
// implementer writes into the worktree, and it holds TestRenderTUIViews unless
// noRender is set.
type unchangedCase struct {
	name       string
	changed    []string
	base       map[string]string
	files      map[string]string
	noRender   bool
	unreadable bool
	want       bool
}

func unchangedHarness(t *testing.T, c unchangedCase) *harness {
	t.Helper()
	h := newHarness(t, func(o *harnessOpts) {
		o.routesFor = func(P, W string) []clitest.Route {
			diff := diffRoute(W, "base", c.changed...)
			if c.unreadable {
				diff.Exit = 1
			}
			routes := []clitest.Route{
				{Tool: "slicer", Args: []string{"show", item, "--json", "--lean", "--root", W}, Stdout: uiSliceJSON(tuiFiles)},
				{Tool: "git", Args: []string{"-C", W, "merge-base", "main", "HEAD"}, Stdout: "base\n"},
				diff,
				{Tool: "git", Args: []string{"-C", W, "ls-files", "--others", "--exclude-standard", "-z", "--full-name"}},
			}
			for _, path := range c.changed {
				show := clitest.Route{Tool: "git", Args: []string{"-C", W, "show", "base:" + path}, Stdout: c.base[path]}
				if _, ok := c.base[path]; !ok {
					show.Exit, show.Stderr = 128, "fatal: path '"+path+"' does not exist in 'base'\n"
				}
				routes = append(routes, show)
			}
			return routes
		}
	})
	h.cfg.Lineup[RoleUI] = []runrec.LineupEntry{{Vendor: "claude", Model: "opus", Effort: "medium"}}
	h.runner.script = func(req Request, _ int) (Result, error) {
		if req.Role != RoleImplementer {
			return Result{}, nil
		}
		files := make(map[string]string, len(c.files)+1)
		for path, text := range c.files {
			files[path] = text
		}
		if !c.noRender {
			files["internal/tui/render_test.go"] = "func TestRenderTUIViews("
		}
		for path, text := range files {
			abs := filepath.Join(h.W, filepath.FromSlash(path))
			if err := os.MkdirAll(filepath.Dir(abs), 0755); err != nil {
				return Result{}, err
			}
			if err := os.WriteFile(abs, []byte(text), 0644); err != nil {
				return Result{}, err
			}
		}
		return Result{}, nil
	}
	return h
}

func TestUIPassBriefNotesUnchangedTUIViews(t *testing.T) {
	const section = "\n## TUI views unchanged\n"
	for _, c := range []unchangedCase{
		{name: "comment-only change in tui source", changed: []string{unchangedModel},
			base: map[string]string{unchangedModel: unchangedBaseSrc}, files: map[string]string{unchangedModel: unchangedCommentSrc}, want: true},
		{name: "cli source only", changed: []string{"internal/cli/status.go"}, want: true},
		{name: "token of tui source changed", changed: []string{unchangedModel},
			base: map[string]string{unchangedModel: unchangedBaseSrc}, files: map[string]string{unchangedModel: unchangedCodeSrc}},
		{name: "tui golden file changed", changed: []string{"internal/tui/testdata/golden/launch.txt"},
			base: map[string]string{"internal/tui/testdata/golden/launch.txt": "old\n"}, files: map[string]string{"internal/tui/testdata/golden/launch.txt": "new\n"}},
		{name: "comment-only change in a tui golden go file", changed: []string{"internal/tui/testdata/golden/view.go"},
			base: map[string]string{"internal/tui/testdata/golden/view.go": unchangedBaseSrc}, files: map[string]string{"internal/tui/testdata/golden/view.go": unchangedCommentSrc}},
		{name: "new tui source", changed: []string{"internal/tui/new.go"}, files: map[string]string{"internal/tui/new.go": unchangedCommentSrc}},
		{name: "tui source gone from the worktree", changed: []string{unchangedModel},
			base: map[string]string{unchangedModel: unchangedBaseSrc}},
		{name: "diff cannot be read", changed: []string{unchangedModel},
			base: map[string]string{unchangedModel: unchangedBaseSrc}, files: map[string]string{unchangedModel: unchangedCommentSrc}, unreadable: true},
		{name: "no TestRenderTUIViews", changed: []string{unchangedModel},
			base: map[string]string{unchangedModel: unchangedBaseSrc}, files: map[string]string{unchangedModel: unchangedCommentSrc}, noRender: true},
		{name: "tui test file only", changed: []string{"internal/tui/scroll_sweep_test.go"}},
		{name: "cli test file only", changed: []string{"internal/cli/status_test.go"}},
		{name: "tui test file and a doc", changed: []string{"internal/tui/x_test.go", "docs/design.md"}},
		{name: "comment-only tui source with a tui test file", changed: []string{unchangedModel, "internal/tui/x_test.go"},
			base: map[string]string{unchangedModel: unchangedBaseSrc}, files: map[string]string{unchangedModel: unchangedCommentSrc}, want: true},
	} {
		t.Run(c.name, func(t *testing.T) {
			h := unchangedHarness(t, c)
			requireState(t, h.start(), runrec.StateAwaitingApproval)
			reviewer, ui, runs := briefsOf(h)
			if runs != 1 {
				t.Fatalf("the UI pass ran %d times", runs)
			}
			if got := strings.Contains(ui, section); got != c.want {
				t.Fatalf("UI brief holds the TUI views unchanged section = %v, want %v:\n%s", got, c.want, ui)
			}
			if strings.Contains(reviewer, "TUI views unchanged") {
				t.Errorf("reviewer brief holds the TUI views unchanged section:\n%s", reviewer)
			}
			if !c.want {
				return
			}
			for _, want := range []string{"should show unchanged views", "The render request stays as it is.", "\n## TUI renders\n", "Produce the required renders"} {
				if !strings.Contains(ui, want) {
					t.Errorf("UI brief lacks %q:\n%s", want, ui)
				}
			}
		})
	}
}
