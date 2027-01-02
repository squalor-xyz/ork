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
	templateTestPage     = "internal/r/page.html"
	templateTestFile     = "internal/c/page_test.go"
	templateTestPageBody = "<td class=\"proj\">\n"

	templateTestImplement = "8. internal/r/page.html: change the `<td class=\"proj\">` cell."
)

// templateTestFileBody is a Go test importing the template's directory and
// holding the `<td class="proj">` literal.
const templateTestFileBody = "package c\n\nimport _ \"ork/internal/r\"\n\nvar _ = \"<td class=\\\"proj\\\">\"\nvar _ = \"<tr class=\\\"x\\\">\"\n"

func templateTestGo(literals ...string) string {
	var b strings.Builder
	b.WriteString("package c\n\nimport _ \"ork/internal/r\"\n\n")
	for _, lit := range literals {
		b.WriteString("var _ = \"" + lit + "\"\n")
	}
	return b.String()
}

// templateTestWant is the finding for the test at path, from templateTestPage.
func templateTestWant(path string) string {
	return templateTestWantSpan(path, "<td class=\"proj\">", templateTestPage)
}

func templateTestWantSpan(path, span, tmpl string) string {
	return "- `" + path + "` asserts on `" + span + "` from `" + tmpl + "`, which the slice changes; Files does not list the test."
}

func TestTemplateTestFindings(t *testing.T) {
	const listed = "- `internal/r/page.html`"
	for _, tc := range []struct {
		name, files, implement string
		// template is the template's path, empty for templateTestPage; page is
		// its text, empty for templateTestPageBody; testFile is the test file's
		// path, empty for templateTestFile; extra is one more test file's path,
		// with the same text as testBody; testBody is the test file's text,
		// empty for templateTestFileBody; extraNonTest is one non-test file's
		// path, with extraNonTestBody as its text.
		template, page, testFile, extra, testBody, extraNonTest, extraNonTestBody string
		want                                                                      []string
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
		{name: "single common word", files: listed, page: "project feedback\n",
			implement: "8. internal/r/page.html: change `project` and `feedback`.",
			testBody:  templateTestGo("project", "feedback")},
		{name: "phrase", files: listed, page: "ork feedback P\n",
			implement: "8. internal/r/page.html: change `ork feedback`.",
			testBody:  templateTestGo("run ork feedback P"),
			want:      []string{templateTestWantSpan(templateTestFile, "ork feedback", templateTestPage)}},
		{name: "removed single word", files: listed, page: "feedback\n",
			implement: "8. internal/r/page.html: remove the word.\nRemoved phrases: \"feedback\"",
			testBody:  templateTestGo("feedback"),
			want:      []string{templateTestWantSpan(templateTestFile, "feedback", templateTestPage)}},
		{name: "comment only", files: listed, page: "ork feedback P\n",
			implement: "8. internal/r/page.html: change `ork feedback`.",
			testBody:  "package c\n\nimport _ \"ork/internal/r\"\n\n// asserts on ork feedback\nvar _ = 1\n"},
		{name: "not reading", files: listed, page: "ork feedback P\n",
			implement: "8. internal/r/page.html: change `ork feedback`.",
			testBody:  "package c\n\nvar _ = \"ork feedback\"\n"},
		{name: "file name", files: listed, page: "ork feedback P\n",
			implement: "8. internal/r/page.html: change `ork feedback`.",
			testBody:  "package c\n\nvar _ = \"page.html\"\nvar _ = \"ork feedback\"\n",
			want:      []string{templateTestWantSpan(templateTestFile, "ork feedback", templateTestPage)}},
		{name: "same package", files: listed, page: "ork feedback P\n",
			implement: "8. internal/r/page.html: change `ork feedback`.",
			testFile:  "internal/r/page_test.go",
			testBody:  "package r\n\nvar _ = \"ork feedback\"\n",
			want:      []string{templateTestWantSpan("internal/r/page_test.go", "ork feedback", templateTestPage)}},
		{name: "parent package", files: "- `internal/r/prompts/p.md`", page: "ork feedback P\n",
			implement:    "8. internal/r/prompts/p.md: change `ork feedback`.",
			template:     "internal/r/prompts/p.md",
			testFile:     "internal/r/r_test.go",
			testBody:     "package r\n\nvar _ = \"ork feedback\"\n",
			extraNonTest: "internal/r/r.go", extraNonTestBody: "package r\n",
			want: []string{templateTestWantSpan("internal/r/r_test.go", "ork feedback", "internal/r/prompts/p.md")}},
		{name: "escaped quotes", files: listed, implement: templateTestImplement,
			testBody: "package c\n\nimport _ \"ork/internal/r\"\n\nvar _ = \"<td class=\\\"proj\\\">\"\n",
			want:     []string{templateTestWant(templateTestFile)}},
		{name: "unparseable test", files: listed, page: "ork feedback P\n",
			implement: "8. internal/r/page.html: change `ork feedback`.",
			testBody:  "package c\n\nimport _ \"ork/internal/r\"\n\nvar _ = \"ork feedback\" ???\n"},
		{name: "literal equal to import path", files: listed, page: "ork/internal/r\n",
			implement: "8. internal/r/page.html: remove the word.\nRemoved phrases: \"ork/internal/r\"",
			testBody:  templateTestGo("ork/internal/r"),
			want:      []string{templateTestWantSpan(templateTestFile, "ork/internal/r", templateTestPage)}},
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
			body := tc.testBody
			if body == "" {
				body = templateTestFileBody
			}
			writeWireMethodFile(t, root, path, page)
			writeWireMethodFile(t, root, testFile, body)
			if tc.extra != "" {
				writeWireMethodFile(t, root, tc.extra, body)
			}
			if tc.extraNonTest != "" {
				writeWireMethodFile(t, root, tc.extraNonTest, tc.extraNonTestBody)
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
