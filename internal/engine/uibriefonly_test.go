// SPDX-License-Identifier: GPL-3.0-or-later

package engine

import (
	"reflect"
	"strings"
	"testing"

	"github.com/squalor-xyz/ork/internal/clitest"
	"github.com/squalor-xyz/ork/internal/runrec"
)

func TestEngineOnlyDiff(t *testing.T) {
	brief := []string{"internal/engine/brief.go", "internal/engine/clifixtures.go", "docs/design.md"}
	with := func(extra ...string) []string { return append(append([]string{}, brief...), extra...) }
	for name, tc := range map[string]struct {
		paths []string
		want  bool
	}{
		"engine and docs":       {brief, true},
		"with tracking paths":   {with(".slicer/index.json", "landed-changed/S1.md"), true},
		"engine test alone":     {[]string{"internal/engine/brief_test.go"}, true},
		"with dashboard doc":    {with("docs/dashboard.md"), false},
		"with tui doc":          {with("docs/tui.md"), false},
		"with cli source":       {with("internal/cli/show.go"), false},
		"with tui source":       {with("internal/tui/model.go"), false},
		"with role prompt":      {with("internal/roles/prompts/ui.md"), false},
		"with nested doc":       {with("docs/sub/x.md"), false},
		"design doc alone":      {[]string{"docs/design.md"}, false},
		"tracking paths alone":  {[]string{".slicer/index.json", "landed-changed/S1.md"}, false},
		"empty list":            {nil, false},
		"lookalike engine path": {[]string{"internal/engine2/x.go"}, false},
	} {
		t.Run(name, func(t *testing.T) {
			if got := engineOnlyDiff(tc.paths); got != tc.want {
				t.Fatalf("engineOnlyDiff(%q) = %v, want %v", tc.paths, got, tc.want)
			}
		})
	}
}

func TestUIPassSkippedOnTrackingOnlyDiff(t *testing.T) {
	flagged := strings.Replace(uiSliceJSON(tuiFiles), `"status":"started"`, `"status":"started","fields":{"flags":["tracking-only"]}`, 1)
	h := newHarness(t, func(o *harnessOpts) {
		o.routesFor = func(P, W string) []clitest.Route {
			return []clitest.Route{
				{Tool: "git", Args: []string{"-C", W, "merge-base", "main", "HEAD"}, Stdout: "base\n"},
				diffRouteExact(W, "base", ".slicer/index.json", "decisions/0001-x.md", "landed-changed/S04.md"),
				{Tool: "git", Args: []string{"-C", W, "ls-files", "--others", "--exclude-standard", "-z", "--full-name"}},
				{Tool: "slicer", Args: []string{"show", item, "--json", "--lean", "--root", W}, Stdout: flagged},
			}
		}
	})
	h.cfg.Lineup[RoleUI] = []runrec.LineupEntry{{Vendor: "claude", Model: "opus", Effort: "medium"}}
	requireState(t, h.start(), runrec.StateAwaitingApproval)
	want := []string{"implementer-1", "reviewer-1", "gate-1"}
	if got := h.runner.roles(); !reflect.DeepEqual(got, want) {
		t.Fatalf("roles %v, want %v", got, want)
	}
}

func TestUIPassSkippedOnBriefOnlyDiff(t *testing.T) {
	files := "- `internal/engine/brief.go`\n- `internal/cli/render_test.go` (read only)"
	t.Run("brief only", func(t *testing.T) {
		h := noRendersHarness(t, files, "internal/engine/brief.go", "internal/engine/clifixtures.go", "docs/design.md")
		requireState(t, h.start(), runrec.StateAwaitingApproval)
		want := []string{"implementer-1", "reviewer-1", "gate-1"}
		if got := h.runner.roles(); !reflect.DeepEqual(got, want) {
			t.Fatalf("roles %v, want %v", got, want)
		}
	})
	t.Run("cli source too", func(t *testing.T) {
		h := noRendersHarness(t, files, "internal/engine/brief.go", "internal/cli/show.go")
		requireState(t, h.start(), runrec.StateAwaitingApproval)
		if _, _, runs := briefsOf(h); runs != 1 {
			t.Fatalf("the UI pass ran %d times, want 1", runs)
		}
	})
}
