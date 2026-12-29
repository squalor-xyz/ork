// SPDX-License-Identifier: GPL-3.0-or-later

package engine

import (
	"context"
	"reflect"
	"strings"
	"testing"

	"github.com/squalor-xyz/ork/internal/clitest"
)

func cliFixtureWant(name string) string {
	return "- `" + name + "` looks like a new CLI render fixture; `TestCLIRenderFixtureFilesCoverEveryFixture` needs it in `cliRenderFixtureFiles` in `internal/engine/clifixtures.go`, which Files does not list."
}

func cliFixtureDocsWant(name string, docs ...string) string {
	return "- `" + name + "` looks like a new CLI render fixture; `TestRenderFixtureDocsListEveryFixture` needs it in the `-render-fixture` list of " + strings.Join(docs, " and ") + ", which Files does not list."
}

func TestCLIFixtureFindings(t *testing.T) {
	const files = "- `internal/cli/render_test.go`"
	const added = "8. internal/cli/render_test.go: add the `auto-status` fixture (renderAutoStatus)."
	const table = "package engine\n\nvar cliRenderFixtureFiles = []CLIFixtureSource{{\"status\", []string{\"internal/cli/statusfmt.go\"}}}\n"
	for _, tc := range []struct {
		name, files, implement string
		// table is the body of internal/engine/clifixtures.go; empty leaves
		// the file out. dir makes the path a directory instead.
		table string
		dir   bool
		// docs names the documentation files present in the checkout:
		// "", "guide", "design" or "both".
		docs string
		want []string
	}{
		{name: "new fixture", files: files, implement: added, table: table,
			want: []string{cliFixtureWant("auto-status")}},
		{name: "clifixtures listed", files: files + "\n- `internal/engine/clifixtures.go`", implement: added, table: table},
		{name: "clifixtures listed with anchor", files: files + "\n- `internal/engine/clifixtures.go:36-81`", implement: added, table: table},
		{name: "existing fixture", files: files, implement: "8. internal/cli/render_test.go: extend the `status` fixture.", table: table},
		{name: "no render_test", files: files, implement: "8. Add the `auto-status` fixture.", table: table},
		{name: "no word fixture", files: files, implement: "8. internal/cli/render_test.go: add `auto-status`.", table: table},
		{name: "single word name", files: files, implement: "8. internal/cli/render_test.go: add the `dashboard` fixture.", table: table,
			want: []string{cliFixtureWant("dashboard")}},
		{name: "not a fixture name", files: files, implement: "8. internal/cli/render_test.go: add the `renderAutoStatus` fixture (`Auto-Status`, `a`, `x_y`).", table: table},
		{name: "distinct names in order", files: files, implement: "8. internal/cli/render_test.go: add the `b-two` and `a-one` fixture.\n9. internal/cli/render_test.go: the `b-two` fixture prints it.", table: table,
			want: []string{cliFixtureWant("b-two"), cliFixtureWant("a-one")}},
		{name: "named outside Implement", files: files + " (`auto-status` fixture)", implement: "2. Change the brief.", table: table},
		{name: "no clifixtures file"},
		{name: "clifixtures is a directory", files: files, implement: added, dir: true},
		{name: "table cannot be read", files: files, implement: added, table: "package engine\n\nvar other = 1\n"},
		{name: "clifixtures listed, no documents", files: files + "\n- `internal/engine/clifixtures.go`", implement: added, table: table, docs: "both",
			want: []string{cliFixtureDocsWant("auto-status", "`docs/guide.md`", "`docs/design.md`")}},
		{name: "guide listed with anchor", files: files + "\n- `internal/engine/clifixtures.go`\n- `docs/guide.md:12`", implement: added, table: table, docs: "both",
			want: []string{cliFixtureDocsWant("auto-status", "`docs/design.md`")}},
		{name: "both documents listed", files: files + "\n- `internal/engine/clifixtures.go`\n- `docs/guide.md`\n- `docs/design.md`", implement: added, table: table, docs: "both"},
		{name: "none of the three listed", files: files, implement: added, table: table, docs: "both",
			want: []string{cliFixtureWant("auto-status"), cliFixtureDocsWant("auto-status", "`docs/guide.md`", "`docs/design.md`")}},
		{name: "two fixtures, documents missing", files: files + "\n- `internal/engine/clifixtures.go`", implement: "8. internal/cli/render_test.go: add the `b-two` and `a-one` fixture.", table: table, docs: "both",
			want: []string{cliFixtureDocsWant("b-two", "`docs/guide.md`", "`docs/design.md`"), cliFixtureDocsWant("a-one", "`docs/guide.md`", "`docs/design.md`")}},
		{name: "only guide present and missing", files: files + "\n- `internal/engine/clifixtures.go`", implement: added, table: table, docs: "guide",
			want: []string{cliFixtureDocsWant("auto-status", "`docs/guide.md`")}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			switch {
			case tc.dir:
				writeWireMethodFile(t, root, "internal/engine/clifixtures.go/x", "x")
			case tc.table != "":
				writeWireMethodFile(t, root, "internal/engine/clifixtures.go", tc.table)
			}
			if tc.docs == "guide" || tc.docs == "both" {
				writeWireMethodFile(t, root, "docs/guide.md", "guide\n")
			}
			if tc.docs == "design" || tc.docs == "both" {
				writeWireMethodFile(t, root, "docs/design.md", "design\n")
			}
			raw := sectionsSliceJSON(t, "S1", [2]string{"Files", tc.files}, [2]string{"Implement", tc.implement})
			if got := cliFixtureFindings(root, raw); !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("got %q; want %q", got, tc.want)
			}
		})
	}
}

func TestCLIFixtureSection(t *testing.T) {
	for name, findings := range map[string]map[string][]string{"nil": nil, "empty lists": {"S1": nil}} {
		t.Run(name, func(t *testing.T) {
			if got := cliFixtureSection(findings); got != nil {
				t.Fatalf("empty findings: %+v", got)
			}
		})
	}
	got := cliFixtureSection(map[string][]string{"S2": {"- z"}, "S1": {"- x", "- y"}, "S0": nil})
	want := &BriefSection{
		Title: "New CLI render fixtures",
		Body:  "- S1: x\n- S1: y\n- S2: z\n\nFor each line above, write a Finding: line after the slice's Ready: add each file the line says Files does not list, and an Implement step that adds the fixture there and in the files that print it. This list is advisory.",
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %+v; want %+v", got, want)
	}
}

// cliFixtureBrief runs the spec check over S10, whose Implement is implement,
// and S11, and returns the brief. The checkout holds the table file.
func cliFixtureBrief(t *testing.T, implement string) string {
	h := newHarness(t, func(o *harnessOpts) {
		o.routesFor = func(P, W string) []clitest.Route {
			return []clitest.Route{
				{Tool: "git", Args: []string{"-C", P, "rev-parse", "HEAD"}, Stdout: "abc"},
				{Tool: "git", Args: []string{"-C", P, "rev-parse", "--show-prefix"}},
				{Tool: "git", Args: []string{"-C", P, "status", "--porcelain"}, Prefix: true},
				{Tool: "slicer", Args: []string{"log"}, Prefix: true, Stdout: `[]`},
				{Tool: "slicer", Args: []string{"show", "S10"}, Prefix: true, Stdout: sectionsSliceJSON(t, "S10",
					[2]string{"Files", "- `internal/cli/render_test.go`"},
					[2]string{"Implement", implement})},
				{Tool: "slicer", Args: []string{"show", "S11"}, Prefix: true, Stdout: specSliceJSON("S11", "eleven")},
			}
		}
	})
	writeWireMethodFile(t, h.P, "internal/engine/clifixtures.go", "package engine\n\nvar cliRenderFixtureFiles = []CLIFixtureSource{{\"status\", []string{\"internal/cli/statusfmt.go\"}}}\n")
	writeWireMethodFile(t, h.P, "docs/guide.md", "guide\n")
	writeWireMethodFile(t, h.P, "docs/design.md", "design\n")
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

func TestSpecCheckBriefListsNewCLIFixtures(t *testing.T) {
	brief := cliFixtureBrief(t, "8. internal/cli/render_test.go: add the `auto-status` fixture.")
	const heading = "\n## New CLI render fixtures\n"
	if n := strings.Count(brief, heading); n != 1 {
		t.Fatalf("got %d CLI fixture sections, want 1:\n%s", n, brief)
	}
	_, body, _ := strings.Cut(brief, heading)
	body, _, _ = strings.Cut(body, "\n## ")
	if !strings.Contains(body, "- S10: `auto-status` looks like a new CLI render fixture; `TestCLIRenderFixtureFilesCoverEveryFixture` needs it in `cliRenderFixtureFiles` in `internal/engine/clifixtures.go`, which Files does not list.") {
		t.Fatalf("missing CLI fixture table finding: %s", body)
	}
	if !strings.Contains(body, "- S10: `auto-status` looks like a new CLI render fixture; `TestRenderFixtureDocsListEveryFixture` needs it in the `-render-fixture` list of `docs/guide.md` and `docs/design.md`, which Files does not list.") {
		t.Fatalf("missing CLI fixture documents finding: %s", body)
	}
	if strings.Contains(body, "S11") {
		t.Fatalf("S11 has a finding: %s", body)
	}
}

func cliFixturePathWant(path string) string {
	return "- `" + path + "` is listed for `cliRenderFixtureFiles`, but `TestCLIRenderFixtureFilesCoverEveryFixture` accepts only a non-test `.go` file directly under `internal/cli` or `internal/relayreport`."
}

func TestCLIFixturePathFindings(t *testing.T) {
	const table = "package engine\n\nvar cliRenderFixtureFiles = []CLIFixtureSource{{\"status\", []string{\"internal/cli/statusfmt.go\"}}}\n"
	for _, tc := range []struct {
		name, implement string
		noFile          bool
		want            []string
	}{
		{name: "table literal allowed", implement: "8. Add {\"auto\", []string{\"internal/cli/auto.go\"}} to cliRenderFixtureFiles."},
		{name: "relayreport allowed", implement: "8. Add internal/relayreport/dashboard.go to cliRenderFixtureFiles."},
		{name: "missing allowed file", implement: "8. Add internal/cli/missing.go to cliRenderFixtureFiles."},
		{name: "rejected paths", implement: "8. Add `internal/relayreport/dashboard.html`, `internal/cli/render_test.go`, `internal/cli/testdata/x.go` and `internal/engine/status.go` to cliRenderFixtureFiles.",
			want: []string{cliFixturePathWant("internal/relayreport/dashboard.html"), cliFixturePathWant("internal/cli/render_test.go"), cliFixturePathWant("internal/cli/testdata/x.go"), cliFixturePathWant("internal/engine/status.go")}},
		{name: "table file", implement: "8. Add the entries to cliRenderFixtureFiles in internal/engine/clifixtures.go."},
		{name: "rejected path in other sentence", implement: "8. Add the status entry to cliRenderFixtureFiles. Edit internal/cli/render_test.go; keep it."},
		{name: "no table name", implement: "8. Edit internal/cli/render_test.go to add the status fixture."},
		{name: "named twice in order", implement: "8. Add internal/cli/testdata/x.go to cliRenderFixtureFiles.\n9. Add internal/cli/testdata/x.go and internal/engine/status.go to cliRenderFixtureFiles.",
			want: []string{cliFixturePathWant("internal/cli/testdata/x.go"), cliFixturePathWant("internal/engine/status.go")}},
		{name: "no clifixtures file", implement: "8. Add internal/cli/render_test.go to cliRenderFixtureFiles.", noFile: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			if !tc.noFile {
				writeWireMethodFile(t, root, cliFixturesPath, table)
			}
			raw := sectionsSliceJSON(t, "S1", [2]string{"Implement", tc.implement})
			if got := cliFixturePathFindings(root, raw); !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("got %q; want %q", got, tc.want)
			}
		})
	}
}

func TestCLIFixturePathSection(t *testing.T) {
	for name, findings := range map[string]map[string][]string{"nil": nil, "empty lists": {"S1": nil}} {
		t.Run(name, func(t *testing.T) {
			if got := cliFixturePathSection(findings); got != nil {
				t.Fatalf("empty findings: %+v", got)
			}
		})
	}
	got := cliFixturePathSection(map[string][]string{"S2": {"- z"}, "S1": {"- x", "- y"}, "S0": nil})
	want := &BriefSection{
		Title: "CLI render fixture paths the table test rejects",
		Body:  "- S1: x\n- S1: y\n- S2: z\n\nFor each line above, write a Finding: line after the slice's Ready: correct the path in Implement to a non-test `.go` file directly under `internal/cli` or `internal/relayreport`. This list is advisory.",
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %+v; want %+v", got, want)
	}
}

func TestSpecCheckBriefListsRejectedCLIFixturePaths(t *testing.T) {
	brief := cliFixtureBrief(t, "8. Add `internal/cli/render_test.go` to cliRenderFixtureFiles.")
	const heading = "\n## CLI render fixture paths the table test rejects\n"
	if n := strings.Count(brief, heading); n != 1 {
		t.Fatalf("got %d sections, want 1:\n%s", n, brief)
	}
	_, body, _ := strings.Cut(brief, heading)
	body, _, _ = strings.Cut(body, "\n## ")
	if !strings.Contains(body, "- S10: `internal/cli/render_test.go` is listed for") {
		t.Fatalf("missing S10 finding: %s", body)
	}
	if strings.Contains(body, "- S11") {
		t.Fatalf("S11 has a finding: %s", body)
	}
}
