// SPDX-License-Identifier: GPL-3.0-or-later

package engine

import (
	"context"
	"reflect"
	"strings"
	"testing"

	"github.com/squalor-xyz/ork/internal/clitest"
)

// renderTestBody is a checkout's internal/cli/render_test.go. Line 4 and line 6
// hold "Skipped: 1" in two cases, and line 8 holds it after 170 other runes.
var renderTestBody = "package cli\n\nfunc TestRenderAPITestsFixture(t *testing.T) {\n\twant := \"Skipped: 1\\n\"\n\tgot := \"other\"\n\tif x { // skipped: 1\n\t}\n\t" + strings.Repeat("x", 170) + "Skipped: 1\n}\n"

func TestCLIRenderBodyFindings(t *testing.T) {
	const files = "- `internal/cli/status.go`"
	const removed = "Removed phrases: \"Skipped: 1\""
	matches := []string{
		"- internal/cli/render_test.go:4: want := \"Skipped: 1\\n\"",
		"- internal/cli/render_test.go:6: if x { // skipped: 1",
		"- internal/cli/render_test.go:8: " + strings.Repeat("x", supersededLineChars),
	}
	for _, tc := range []struct {
		name, files, implement string
		noFile                 bool
		want                   []string
	}{
		{name: "lists matching lines in order", files: files, implement: "1. Change the output.\n" + removed, want: matches},
		{name: "test file listed", files: files + "\n- `internal/cli/render_test.go`", implement: "1. Change the output.\n" + removed},
		{name: "test file listed with anchor", files: files + "\n- `internal/cli/render_test.go:3-9`", implement: "1. Change the output.\n" + removed},
		{name: "no path under internal/cli", files: "- `internal/engine/status.go`", implement: "1. Change the output.\n" + removed},
		{name: "no removed phrases line", files: files, implement: "1. Change the output."},
		{name: "no line matches", files: files, implement: "1. Change the output.\nRemoved phrases: \"Dropped: 2\""},
		{name: "no render_test", files: files, implement: "1. Change the output.\n" + removed, noFile: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			if !tc.noFile {
				writeWireMethodFile(t, root, cliRenderTestPath, renderTestBody)
			}
			raw := sectionsSliceJSON(t, "S1", [2]string{"Files", tc.files}, [2]string{"Implement", tc.implement})
			if got := cliRenderBodyFindings(root, raw); !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("got %q; want %q", got, tc.want)
			}
		})
	}
}

func TestCLIRenderBodySection(t *testing.T) {
	for name, findings := range map[string]map[string][]string{"nil": nil, "empty lists": {"S1": nil}} {
		t.Run(name, func(t *testing.T) {
			if got := cliRenderBodySection(findings); got != nil {
				t.Fatalf("empty findings: %+v", got)
			}
		})
	}
	got := cliRenderBodySection(map[string][]string{"S2": {"- z"}, "S1": {"- x", "- y"}, "S0": nil})
	want := &BriefSection{
		Title: "CLI render test bodies",
		Body:  "- S1: x\n- S1: y\n- S2: z\n\nFor each line above, write a Finding: line after the slice's Ready: add `internal/cli/render_test.go` to Files and an Implement step that updates those bodies. This list is advisory.",
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %+v; want %+v", got, want)
	}
}

// cliRenderBodyBrief runs the spec check over S10, whose Files and Implement
// are files and implement, and S11, and returns the brief. The checkout holds
// internal/cli/render_test.go.
func cliRenderBodyBrief(t *testing.T, files, implement string) string {
	h := newHarness(t, func(o *harnessOpts) {
		o.routesFor = func(P, W string) []clitest.Route {
			return []clitest.Route{
				{Tool: "git", Args: []string{"-C", P, "rev-parse", "HEAD"}, Stdout: "abc"},
				{Tool: "git", Args: []string{"-C", P, "rev-parse", "--show-prefix"}},
				{Tool: "git", Args: []string{"-C", P, "status", "--porcelain"}, Prefix: true},
				{Tool: "slicer", Args: []string{"log"}, Prefix: true, Stdout: `[]`},
				{Tool: "slicer", Args: []string{"show", "S10"}, Prefix: true, Stdout: sectionsSliceJSON(t, "S10",
					[2]string{"Files", files},
					[2]string{"Implement", implement})},
				{Tool: "slicer", Args: []string{"show", "S11"}, Prefix: true, Stdout: specSliceJSON("S11", "eleven")},
			}
		}
	})
	writeWireMethodFile(t, h.P, cliRenderTestPath, renderTestBody)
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

func TestSpecCheckBriefListsCLIRenderBodies(t *testing.T) {
	brief := cliRenderBodyBrief(t, "- `internal/cli/status.go`", "1. Change the output.\nRemoved phrases: \"Skipped: 1\"")
	const heading = "\n## CLI render test bodies\n"
	if n := strings.Count(brief, heading); n != 1 {
		t.Fatalf("got %d CLI render body sections, want 1:\n%s", n, brief)
	}
	_, body, _ := strings.Cut(brief, heading)
	body, _, _ = strings.Cut(body, "\n## ")
	if !strings.Contains(body, "- S10: internal/cli/render_test.go:4: want := ") {
		t.Fatalf("missing S10 finding: %s", body)
	}
	if strings.Contains(body, "S11") {
		t.Fatalf("S11 has a finding: %s", body)
	}
}
