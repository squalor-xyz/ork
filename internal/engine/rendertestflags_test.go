// SPDX-License-Identifier: GPL-3.0-or-later

package engine

import (
	"context"
	"strings"
	"testing"

	"github.com/squalor-xyz/ork/internal/clitest"
)

func TestRenderTestFlagFindings(t *testing.T) {
	cases := []struct {
		name  string
		check string
		want  []string // the commands each finding names
	}{
		{
			name:  "cli views without renders",
			check: "- `go test -count=1 -run TestRenderCLIViews ./internal/cli` exits 0.",
			want:  []string{"go test -count=1 -run TestRenderCLIViews ./internal/cli"},
		},
		{
			name:  "cli views with renders",
			check: "- `go test -run TestRenderCLIViews ./internal/cli -renders DIR` exits 0.",
		},
		{
			name:  "cli views with renders equals",
			check: "- `go test -run TestRenderCLIViews ./internal/cli -renders=DIR` exits 0.",
		},
		{
			name:  "tui views with render-print",
			check: "- `go test -run TestRenderTUIViews ./internal/tui -render-print -v` exits 0.",
		},
		{
			name:  "tui views with neither flag",
			check: "- `go test -run TestRenderTUIViews ./internal/tui` exits 0.",
			want:  []string{"go test -run TestRenderTUIViews ./internal/tui"},
		},
		{
			name:  "cli views with render-print only",
			check: "- `go test -run TestRenderCLIViews ./internal/cli -render-print -v` exits 0.",
			want:  []string{"go test -run TestRenderCLIViews ./internal/cli -render-print -v"},
		},
		{
			name:  "anchored and quoted",
			check: "- `go test -run '^TestRenderCLIViews$' ./internal/cli` exits 0.",
			want:  []string{"go test -run '^TestRenderCLIViews$' ./internal/cli"},
		},
		{
			name:  "alternatives",
			check: "- `go test -run 'TestA|TestRenderTUIViews' ./internal/tui` exits 0.",
			want:  []string{"go test -run 'TestA|TestRenderTUIViews' ./internal/tui"},
		},
		{
			name:  "chain part judged alone",
			check: "- `go test -run TestRenderCLIViews ./internal/cli && go test -run TestRenderTUIViews ./internal/tui -renders DIR` exits 0.",
			want:  []string{"go test -run TestRenderCLIViews ./internal/cli"},
		},
		{
			name:  "chain with renders on the other part",
			check: "- `go test -run TestRenderCLIViews ./internal/cli -renders DIR && go vet ./...` exits 0.",
		},
		{
			name:  "other test",
			check: "- `go test -run TestRenderReportFixtures ./internal/cli` exits 0.",
		},
		{
			name:  "subtest",
			check: "- `go test -run TestRenderCLIViews/show ./internal/cli` exits 0.",
		},
		{
			name:  "longer name",
			check: "- `go test -run TestRenderCLIViewsHelper ./internal/cli` exits 0.",
		},
		{
			name:  "no run flag",
			check: "- `go test ./internal/cli` exits 0.",
		},
		{
			name:  "not go test",
			check: "- `rg TestRenderCLIViews internal` exits 0.",
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := renderTestFlagFindings(sectionsSliceJSON(t, "S1", [2]string{"Check", c.check}))
			if len(got) != len(c.want) {
				t.Fatalf("got %d findings, want %d: %q", len(got), len(c.want), got)
			}
			for i, want := range c.want {
				if !strings.Contains(got[i], "`"+want+"`") || !strings.Contains(got[i], "no -renders flag") {
					t.Errorf("finding %q does not name %q", got[i], want)
				}
			}
		})
	}
}

func TestRenderTestFlagsSection(t *testing.T) {
	s := renderTestFlagsSection(map[string][]string{"S2": {"- x"}, "S1": {"- y"}})
	if s == nil {
		t.Fatal("nil section")
	}
	if s.Title != "Render tests that render nothing" {
		t.Errorf("title %q", s.Title)
	}
	if !strings.HasPrefix(s.Body, "- S1: y\n- S2: x\n") {
		t.Errorf("body prefix: %q", s.Body)
	}
	for _, want := range []string{"advisory", "Finding:"} {
		if !strings.Contains(s.Body, want) {
			t.Errorf("body lacks %q: %q", want, s.Body)
		}
	}
	if s := renderTestFlagsSection(map[string][]string{"S1": nil}); s != nil {
		t.Errorf("empty lists: %+v", s)
	}
}

func renderTestSpecCheckBrief(t *testing.T, check string) string {
	t.Helper()
	h := newHarness(t, func(o *harnessOpts) {
		o.routesFor = func(P, W string) []clitest.Route {
			return []clitest.Route{
				{Tool: "git", Args: []string{"-C", P, "rev-parse", "HEAD"}, Stdout: "abc"},
				{Tool: "git", Args: []string{"-C", P, "rev-parse", "--show-prefix"}},
				{Tool: "git", Args: []string{"-C", P, "status", "--porcelain"}, Prefix: true},
				{Tool: "slicer", Args: []string{"show", "S10"}, Prefix: true, Stdout: sectionsSliceJSON(t, "S10", [2]string{"Check", check})},
				{Tool: "slicer", Args: []string{"show", "S11"}, Prefix: true, Stdout: specSliceJSON("S11", "eleven")},
			}
		}
	})
	var brief string
	h.runner.script = func(req Request, _ int) (Result, error) {
		brief = req.Brief
		return Result{Exit: ExitOK, Report: specReport}, nil
	}
	if _, err := RunSpecCheck(context.Background(), h.deps, specConfig(h, t)); err != nil {
		t.Fatal(err)
	}
	return brief
}

func TestSpecCheckBriefListsRenderTestsWithoutOutput(t *testing.T) {
	t.Run("no renders flag", func(t *testing.T) {
		brief := renderTestSpecCheckBrief(t, "- `go test -run TestRenderCLIViews ./internal/cli` exits 0.")
		_, body, found := strings.Cut(brief, "\n## Render tests that render nothing\n")
		if !found {
			t.Fatalf("no Render tests that render nothing section:\n%s", brief)
		}
		body, _, _ = strings.Cut(body, "\n## ")
		if !strings.Contains(body, "- S10: ") || !strings.Contains(body, "`go test -run TestRenderCLIViews ./internal/cli`") {
			t.Errorf("missing finding: %s", body)
		}
	})
	t.Run("with renders flag", func(t *testing.T) {
		brief := renderTestSpecCheckBrief(t, "- `go test -run TestRenderCLIViews ./internal/cli -renders DIR` exits 0.")
		if strings.Contains(brief, "## Render tests that render nothing") {
			t.Error("row with -renders got a Render tests that render nothing section")
		}
	})
}
