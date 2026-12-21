// SPDX-License-Identifier: GPL-3.0-or-later

package engine

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// listedFileSpans is a Files path that is a local regular file, with the
// Implement spans that occur in its text (S1320, *proposed*). Unlike a template,
// the file's ending is not checked.
type listedFileSpans struct {
	path  string
	spans []string
}

// renderFixtureTestFindings lists each TestRender...Fixture... function in a
// _test.go file outside the slice's Files section whose body holds a backticked
// Implement span that is at least templateStringMinBytes long and occurs in the
// text of a local regular file the Files section lists (S1320, *proposed*). A
// listed file may be of any kind, since a rendered command's text can sit in a Go
// or text file. A test file is one under internal/ or cmd/, outside any testdata
// or dot directory. Each function and listed file gives one finding, naming the
// first such span in Implement order. Findings are in test path order, then in
// function order, then in Files order. It is nil when there is no such span.
func renderFixtureTestFindings(root, raw string) []string {
	implement := ImplementBody(raw)
	listed := map[string]bool{}
	var files []listedFileSpans
	for _, line := range strings.Split(sliceChecklistSections(raw)["Files"], "\n") {
		m := filesLine.FindStringSubmatch(line)
		if m == nil {
			continue
		}
		path := filepath.Clean(lineAnchor.ReplaceAllString(m[1], ""))
		listed[path] = true
		if !filepath.IsLocal(path) || slices.ContainsFunc(files, func(f listedFileSpans) bool { return f.path == path }) {
			continue
		}
		info, err := os.Stat(filepath.Join(root, path))
		if err != nil || !info.Mode().IsRegular() {
			continue
		}
		text, err := os.ReadFile(filepath.Join(root, path))
		if err != nil {
			continue
		}
		var spans []string
		for _, m := range backtickToken.FindAllStringSubmatch(implement, -1) {
			if s := m[1]; len(s) >= templateStringMinBytes && strings.Contains(string(text), s) {
				spans = append(spans, s)
			}
		}
		if len(spans) > 0 {
			files = append(files, listedFileSpans{path: path, spans: spans})
		}
	}
	if len(files) == 0 {
		return nil
	}
	var findings []string
	for _, test := range templateTestFiles(root, listed) {
		src := []byte(test.text)
		fset := token.NewFileSet()
		parsed, err := parser.ParseFile(fset, test.path, src, 0)
		if err != nil {
			continue
		}
		for _, decl := range parsed.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if !ok || !strings.HasPrefix(fn.Name.Name, "TestRender") || !strings.Contains(fn.Name.Name, "Fixture") {
				continue
			}
			body := funcBodyText(src, fset, fn)
			for _, file := range files {
				for _, s := range file.spans {
					if strings.Contains(body, s) {
						findings = append(findings, fmt.Sprintf("- `%s` `%s` asserts on `%s` from `%s`, which the slice changes; Files does not list the test.", test.path, fn.Name.Name, s, file.path))
						break
					}
				}
			}
		}
	}
	return findings
}

// renderFixtureTestSection is the spec-check brief's tests on rendered fixtures
// section (S1320, *proposed*): one line per finding, by slice id. It is nil
// when no slice has a finding.
func renderFixtureTestSection(findings map[string][]string) *BriefSection {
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
	b.WriteString("\nFor each line above where the slice changes that text, add the test to Files and say in Implement how its expected text changes. This list is advisory.")
	return &BriefSection{Title: "Tests on rendered fixtures", Body: b.String()}
}
