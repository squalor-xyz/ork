// SPDX-License-Identifier: GPL-3.0-or-later

package engine

import (
	"context"
	"reflect"
	"strings"
	"testing"

	"github.com/squalor-xyz/ork/internal/clitest"
)

const (
	renderFixtureListedPath = "internal/cli/render.go"
	renderFixtureUsagePath  = "internal/cli/usage.txt"
	renderFixtureListed     = "var usage = \"ork api tests\"\n"
	renderFixtureTestPath   = "internal/cli/render_test.go"
	renderFixtureTest       = "func TestRenderAPITestsFixture(t *testing.T) {\n\tcheck(t, \"ork api tests\")\n}\n"
	renderFixtureImplement  = "8. internal/cli/render.go: change the `ork api tests` line."
)

// renderFixtureSource is a test file holding the given functions.
func renderFixtureSource(funcs string) string {
	return "package cli\n\n" + funcs
}

// renderFixtureWant is the finding for the test at path, from the listed file.
func renderFixtureWant(path, name, span, listed string) string {
	return "- `" + path + "` `" + name + "` asserts on `" + span + "` from `" + listed + "`, which the slice changes; Files does not list the test."
}

func TestRenderFixtureTestFindings(t *testing.T) {
	const listed = "- `internal/cli/render.go`"
	const apiTests = "ork api tests"
	for _, tc := range []struct {
		name, files, implement string
		// test is the test file's text, empty for renderFixtureTest; testPath is
		// its path, empty for renderFixtureTestPath; extra is one more test file's
		// path, with the same text.
		test, testPath, extra string
		want                  []string
	}{
		{name: "test outside Files", files: listed, implement: renderFixtureImplement,
			want: []string{renderFixtureWant(renderFixtureTestPath, "TestRenderAPITestsFixture", apiTests, renderFixtureListedPath)}},
		{name: "test listed in Files", files: listed + "\n- `internal/cli/render_test.go`", implement: renderFixtureImplement},
		{name: "test listed with anchor", files: listed + "\n- `internal/cli/render_test.go:3-9`", implement: renderFixtureImplement},
		{name: "two listed files", files: listed + "\n- `internal/cli/usage.txt`", implement: renderFixtureImplement,
			want: []string{
				renderFixtureWant(renderFixtureTestPath, "TestRenderAPITestsFixture", apiTests, renderFixtureListedPath),
				renderFixtureWant(renderFixtureTestPath, "TestRenderAPITestsFixture", apiTests, renderFixtureUsagePath),
			}},
		{name: "first span only", files: listed, implement: "8. internal/cli/render.go: change the `ork api tests` line and the `var usage` line.",
			test: "func TestRenderAPITestsFixture(t *testing.T) {\n\tcheck(t, \"var usage\", \"ork api tests\")\n}\n",
			want: []string{renderFixtureWant(renderFixtureTestPath, "TestRenderAPITestsFixture", apiTests, renderFixtureListedPath)}},
		{name: "short span", files: listed, implement: "8. internal/cli/render.go: change the `tests` word."},
		{name: "span not in listed file", files: listed, implement: "8. internal/cli/render.go: change the `ork api sync` line.",
			test: "func TestRenderAPISyncFixture(t *testing.T) {\n\tcheck(t, \"ork api sync\")\n}\n"},
		{name: "function not a render fixture", files: listed, implement: renderFixtureImplement,
			test: "func TestAPIFixture(t *testing.T) {\n\tcheck(t, \"ork api tests\")\n}\n\nfunc TestRenderAPITests(t *testing.T) {\n\tcheck(t, \"ork api tests\")\n}\n"},
		{name: "test under testdata", files: listed, implement: renderFixtureImplement,
			testPath: "internal/cli/testdata/render_test.go"},
		{name: "test under dot directory", files: listed, implement: renderFixtureImplement,
			testPath: "internal/.cli/render_test.go"},
		{name: "tests in path order", files: listed, implement: renderFixtureImplement, extra: "cmd/ork/render_test.go",
			want: []string{
				renderFixtureWant("cmd/ork/render_test.go", "TestRenderAPITestsFixture", apiTests, renderFixtureListedPath),
				renderFixtureWant(renderFixtureTestPath, "TestRenderAPITestsFixture", apiTests, renderFixtureListedPath),
			}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			writeWireMethodFile(t, root, renderFixtureListedPath, renderFixtureListed)
			writeWireMethodFile(t, root, renderFixtureUsagePath, renderFixtureListed)
			testPath := tc.testPath
			if testPath == "" {
				testPath = renderFixtureTestPath
			}
			test := tc.test
			if test == "" {
				test = renderFixtureTest
			}
			writeWireMethodFile(t, root, testPath, renderFixtureSource(test))
			if tc.extra != "" {
				writeWireMethodFile(t, root, tc.extra, renderFixtureSource(test))
			}
			raw := sectionsSliceJSON(t, "S1", [2]string{"Files", tc.files}, [2]string{"Implement", tc.implement})
			if got := renderFixtureTestFindings(root, raw); !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("got %q; want %q", got, tc.want)
			}
		})
	}
}

func TestRenderFixtureTestSection(t *testing.T) {
	for name, findings := range map[string]map[string][]string{"nil": nil, "empty lists": {"S1": nil}} {
		t.Run(name, func(t *testing.T) {
			if got := renderFixtureTestSection(findings); got != nil {
				t.Fatalf("empty findings: %+v", got)
			}
		})
	}
	got := renderFixtureTestSection(map[string][]string{"S2": {"- z"}, "S1": {"- x", "- y"}, "S0": nil})
	want := &BriefSection{
		Title: "Tests on rendered fixtures",
		Body:  "- S1: x\n- S1: y\n- S2: z\n\nFor each line above where the slice changes that text, add the test to Files and say in Implement how its expected text changes. This list is advisory.",
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %+v; want %+v", got, want)
	}
}

func TestSpecCheckBriefListsRenderFixtureTests(t *testing.T) {
	h := newHarness(t, func(o *harnessOpts) {
		o.routesFor = func(P, W string) []clitest.Route {
			return []clitest.Route{
				{Tool: "git", Args: []string{"-C", P, "rev-parse", "HEAD"}, Stdout: "abc"},
				{Tool: "git", Args: []string{"-C", P, "rev-parse", "--show-prefix"}},
				{Tool: "git", Args: []string{"-C", P, "status", "--porcelain"}, Prefix: true},
				{Tool: "slicer", Args: []string{"log"}, Prefix: true, Stdout: `[]`},
				{Tool: "slicer", Args: []string{"show", "S10"}, Prefix: true, Stdout: sectionsSliceJSON(t, "S10",
					[2]string{"Files", "- `internal/cli/render.go`"},
					[2]string{"Implement", renderFixtureImplement})},
				{Tool: "slicer", Args: []string{"show", "S11"}, Prefix: true, Stdout: specSliceJSON("S11", "eleven")},
			}
		}
	})
	writeWireMethodFile(t, h.P, renderFixtureListedPath, renderFixtureListed)
	writeWireMethodFile(t, h.P, renderFixtureTestPath, renderFixtureSource(renderFixtureTest))
	var brief string
	h.runner.script = func(req Request, _ int) (Result, error) {
		brief = req.Brief
		return Result{Exit: ExitOK, Report: specReport}, nil
	}
	if _, err := RunSpecCheck(context.Background(), h.deps, specConfig(h, t)); err != nil {
		t.Fatal(err)
	}
	const heading = "\n## Tests on rendered fixtures\n"
	if n := strings.Count(brief, heading); n != 1 {
		t.Fatalf("got %d rendered fixture test sections, want 1:\n%s", n, brief)
	}
	_, body, _ := strings.Cut(brief, heading)
	body, _, _ = strings.Cut(body, "\n## ")
	if !strings.Contains(body, "- S10: "+strings.TrimPrefix(renderFixtureWant(renderFixtureTestPath, "TestRenderAPITestsFixture", "ork api tests", renderFixtureListedPath), "- ")) {
		t.Fatalf("missing rendered fixture test finding: %s", body)
	}
	if strings.Contains(body, "S11") {
		t.Fatalf("S11 has a finding: %s", body)
	}
}
