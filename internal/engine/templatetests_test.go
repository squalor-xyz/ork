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
	templateTestPage      = "internal/r/page.html"
	templateTestFile      = "internal/c/page_test.go"
	templateTestPageBody  = "<td class=\"proj\">\n"
	templateTestFileBody  = "<td class=\"proj\">\n<tr class=\"x\">\n"
	templateTestImplement = "8. internal/r/page.html: change the `<td class=\"proj\">` cell."
)

// templateTestWant is the finding for the test at path, from templateTestPage.
func templateTestWant(path string) string {
	return "- `" + path + "` asserts on `<td class=\"proj\">` from `internal/r/page.html`, which the slice changes; Files does not list the test."
}

func TestTemplateTestFindings(t *testing.T) {
	const listed = "- `internal/r/page.html`"
	for _, tc := range []struct {
		name, files, implement string
		// template is the template's path, empty for templateTestPage; page is
		// its text, empty for templateTestPageBody; testFile is the test file's
		// path, empty for templateTestFile; extra is one more test file's path,
		// with the same text.
		template, page, testFile, extra string
		want                            []string
	}{
		{name: "test outside Files", files: listed, implement: templateTestImplement,
			want: []string{templateTestWant(templateTestFile)}},
		{name: "test listed in Files", files: listed + "\n- `internal/c/page_test.go`", implement: templateTestImplement},
		{name: "test listed with anchor", files: listed + "\n- `internal/c/page_test.go:3-9`", implement: templateTestImplement},
		{name: "first string in template", files: listed, page: templateTestPageBody + "<tr class=\"x\">\n",
			implement: "8. internal/r/page.html: keep the `<td class=\"proj\">` cell and add the `<tr class=\"x\">` row.",
			want:      []string{templateTestWant(templateTestFile)}},
		{name: "span not in template", files: listed, implement: "8. internal/r/page.html: add the `<tr class=\"x\">` row."},
		{name: "short span", files: listed, implement: "8. internal/r/page.html: change the `class` attribute."},
		{name: "template under testdata", files: "- `internal/r/testdata/page.html`", implement: templateTestImplement,
			template: "internal/r/testdata/page.html"},
		{name: "template not a template extension", files: "- `internal/r/page.go`", implement: templateTestImplement,
			template: "internal/r/page.go"},
		{name: "template not in Files", implement: templateTestImplement},
		{name: "test under cmd", files: listed, implement: templateTestImplement,
			testFile: "cmd/ork/page_test.go", want: []string{templateTestWant("cmd/ork/page_test.go")}},
		{name: "test under testdata", files: listed, implement: templateTestImplement,
			testFile: "internal/c/testdata/page_test.go"},
		{name: "tests in path order", files: listed, implement: templateTestImplement, extra: "cmd/ork/page_test.go",
			want: []string{templateTestWant("cmd/ork/page_test.go"), templateTestWant(templateTestFile)}},
		{name: "test under dot directory", files: listed, implement: templateTestImplement,
			testFile: "internal/.c/page_test.go"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			path := tc.template
			if path == "" {
				path = templateTestPage
			}
			testFile := tc.testFile
			if testFile == "" {
				testFile = templateTestFile
			}
			page := tc.page
			if page == "" {
				page = templateTestPageBody
			}
			writeWireMethodFile(t, root, path, page)
			writeWireMethodFile(t, root, testFile, templateTestFileBody)
			if tc.extra != "" {
				writeWireMethodFile(t, root, tc.extra, templateTestFileBody)
			}
			raw := sectionsSliceJSON(t, "S1", [2]string{"Files", tc.files}, [2]string{"Implement", tc.implement})
			if got := templateTestFindings(root, raw); !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("got %q; want %q", got, tc.want)
			}
		})
	}
}

func TestTemplateTestSection(t *testing.T) {
	for name, findings := range map[string]map[string][]string{"nil": nil, "empty lists": {"S1": nil}} {
		t.Run(name, func(t *testing.T) {
			if got := templateTestSection(findings); got != nil {
				t.Fatalf("empty findings: %+v", got)
			}
		})
	}
	got := templateTestSection(map[string][]string{"S2": {"- z"}, "S1": {"- x", "- y"}, "S0": nil})
	want := &BriefSection{
		Title: "Tests on changed templates",
		Body:  "- S1: x\n- S1: y\n- S2: z\n\nFor each line above where the slice changes that text, write a Finding: line after the slice's Ready: add the test to Files and say in Implement how its assertion changes. This list is advisory.",
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %+v; want %+v", got, want)
	}
}

func TestSpecCheckBriefListsTemplateTests(t *testing.T) {
	h := newHarness(t, func(o *harnessOpts) {
		o.routesFor = func(P, W string) []clitest.Route {
			return []clitest.Route{
				{Tool: "git", Args: []string{"-C", P, "rev-parse", "HEAD"}, Stdout: "abc"},
				{Tool: "git", Args: []string{"-C", P, "rev-parse", "--show-prefix"}},
				{Tool: "git", Args: []string{"-C", P, "status", "--porcelain"}, Prefix: true},
				{Tool: "slicer", Args: []string{"log"}, Prefix: true, Stdout: `[]`},
				{Tool: "slicer", Args: []string{"show", "S10"}, Prefix: true, Stdout: sectionsSliceJSON(t, "S10",
					[2]string{"Files", "- `internal/r/page.html`"},
					[2]string{"Implement", templateTestImplement})},
				{Tool: "slicer", Args: []string{"show", "S11"}, Prefix: true, Stdout: specSliceJSON("S11", "eleven")},
			}
		}
	})
	writeWireMethodFile(t, h.P, templateTestPage, templateTestPageBody)
	writeWireMethodFile(t, h.P, templateTestFile, templateTestFileBody)
	var brief string
	h.runner.script = func(req Request, _ int) (Result, error) {
		brief = req.Brief
		return Result{Exit: ExitOK, Report: specReport}, nil
	}
	if _, err := RunSpecCheck(context.Background(), h.deps, specConfig(h, t)); err != nil {
		t.Fatal(err)
	}
	const heading = "\n## Tests on changed templates\n"
	if n := strings.Count(brief, heading); n != 1 {
		t.Fatalf("got %d template test sections, want 1:\n%s", n, brief)
	}
	_, body, _ := strings.Cut(brief, heading)
	body, _, _ = strings.Cut(body, "\n## ")
	if !strings.Contains(body, "- S10: "+strings.TrimPrefix(templateTestWant(templateTestFile), "- ")) {
		t.Fatalf("missing template test finding: %s", body)
	}
	if strings.Contains(body, "S11") {
		t.Fatalf("S11 has a finding: %s", body)
	}
}
