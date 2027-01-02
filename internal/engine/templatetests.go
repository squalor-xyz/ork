// SPDX-License-Identifier: GPL-3.0-or-later

package engine

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"unicode"
)

// templateExts are the endings of a template: an embedded HTML, JS, CSS or
// prompt file (S1227, *proposed*).
var templateExts = []string{".html", ".js", ".css", ".tmpl", ".txt", ".md"}

// templateStringMinBytes is the shortest backticked Implement span that counts
// as text a test can assert on (S1227, *proposed*).
const templateStringMinBytes = 6

// templateFile is a Files template with the Implement spans that occur in its text.
type templateFile struct {
	path  string
	spans []string
}

// templateTestSource is a _test.go file of the checkout, with its text.
type templateTestSource struct {
	path string
	text string
}

// templateTestFindings lists each _test.go file outside the slice's Files
// section that reads a template the slice's Files section lists and holds a
// string literal containing a qualifying string for that template (S1227,
// S1974, *proposed*). A template is a local file under internal/ or cmd/
// with one of the templateExts endings, outside any testdata directory. A
// qualifying string is at least templateStringMinBytes long, occurs in the
// template's current text, and is a backticked Implement span holding white
// space after trimming or a phrase removedPhrases returns. A test reads a
// template when it is in the template's package directory, imports that
// directory, or holds a string literal naming the template's base name.
// Each test file and template gives one finding, naming the first such
// string. Findings are in test path order, then in Files order of the
// templates. It is nil when no template has such a string.
func templateTestFindings(root, raw string) []string {
	listed := map[string]bool{}
	var templates []templateFile
	for _, line := range strings.Split(sliceChecklistSections(raw)["Files"], "\n") {
		m := filesLine.FindStringSubmatch(line)
		if m == nil {
			continue
		}
		path := filepath.Clean(lineAnchor.ReplaceAllString(m[1], ""))
		listed[path] = true
		if !isTemplatePath(root, path) || slices.ContainsFunc(templates, func(t templateFile) bool { return t.path == path }) {
			continue
		}
		text, err := os.ReadFile(filepath.Join(root, path))
		if err != nil {
			continue
		}
		var spans []string
		addSpan := func(s string) {
			if len(s) >= templateStringMinBytes && strings.Contains(string(text), s) && !slices.Contains(spans, s) {
				spans = append(spans, s)
			}
		}
		for _, m := range backtickToken.FindAllStringSubmatch(ImplementBody(raw), -1) {
			if strings.ContainsFunc(strings.TrimSpace(m[1]), unicode.IsSpace) {
				addSpan(m[1])
			}
		}
		for _, p := range removedPhrases(raw) {
			addSpan(p)
		}
		if len(spans) > 0 {
			templates = append(templates, templateFile{path: path, spans: spans})
		}
	}
	if len(templates) == 0 {
		return nil
	}
	tests := templateTestFiles(root, listed)
	var findings []string
	for _, test := range tests {
		parsed, ok := parseTemplateTest(test.text)
		if !ok {
			continue
		}
		parsed.path = test.path
		for _, tmpl := range templates {
			if !templateTestReads(root, parsed, tmpl.path) {
				continue
			}
			for _, s := range tmpl.spans {
				if slices.ContainsFunc(parsed.literals, func(lit string) bool { return strings.Contains(lit, s) }) {
					findings = append(findings, fmt.Sprintf("- `%s` asserts on `%s` from `%s`, which the slice changes; Files does not list the test.", test.path, s, tmpl.path))
					break
				}
			}
		}
	}
	return findings
}

// templateTestParsed is a parsed _test.go file: its unquoted string literal
// values (excluding import paths) and its import paths.
type templateTestParsed struct {
	path     string
	literals []string
	imports  []string
}

// parseTemplateTest parses Go test source, returning false when it does not
// parse. Import paths are excluded from literals.
func parseTemplateTest(src string) (templateTestParsed, bool) {
	f, err := parser.ParseFile(token.NewFileSet(), "", src, parser.SkipObjectResolution)
	if err != nil {
		return templateTestParsed{}, false
	}
	var p templateTestParsed
	for _, imp := range f.Imports {
		if v, err := strconv.Unquote(imp.Path.Value); err == nil {
			p.imports = append(p.imports, v)
		}
	}
	ast.Inspect(f, func(n ast.Node) bool {
		if _, ok := n.(*ast.ImportSpec); ok {
			return false
		}
		if lit, ok := n.(*ast.BasicLit); ok && lit.Kind == token.STRING {
			if v, err := strconv.Unquote(lit.Value); err == nil {
				p.literals = append(p.literals, v)
			}
		}
		return true
	})
	return p, true
}

// templateTestReads reports whether the parsed test reads the template: the
// test is in the template's package directory, an import path is that
// directory, or a string literal names the template's base name.
func templateTestReads(root string, p templateTestParsed, tmplPath string) bool {
	pkgDir := templatePackageDir(root, tmplPath)
	if filepath.Dir(p.path) == pkgDir {
		return true
	}
	for _, imp := range p.imports {
		if imp == pkgDir || strings.HasSuffix(imp, "/"+pkgDir) {
			return true
		}
	}
	base := filepath.Base(tmplPath)
	for _, lit := range p.literals {
		if lit == base || strings.HasSuffix(lit, "/"+base) {
			return true
		}
	}
	return false
}

// templatePackageDir returns the nearest directory from the template's own
// directory upward, staying under internal/ or cmd/, that holds a non-test
// .go file, or the template's own directory when none does.
func templatePackageDir(root, tmplPath string) string {
	own := filepath.Dir(tmplPath)
	for dir := own; ; dir = filepath.Dir(dir) {
		entries, err := os.ReadDir(filepath.Join(root, dir))
		if err == nil {
			for _, e := range entries {
				if name := e.Name(); e.Type().IsRegular() && strings.HasSuffix(name, ".go") && !strings.HasSuffix(name, "_test.go") {
					return dir
				}
			}
		}
		if dir == "internal" || dir == "cmd" {
			return own
		}
	}
}

// isTemplatePath reports whether path is a template under root: a local path
// under internal/ or cmd/ with a templateExts ending, no testdata element, and
// a regular file on disk.
func isTemplatePath(root, path string) bool {
	if !filepath.IsLocal(path) || (!strings.HasPrefix(path, "internal/") && !strings.HasPrefix(path, "cmd/")) {
		return false
	}
	if slices.Contains(strings.Split(path, "/"), "testdata") || !slices.ContainsFunc(templateExts, func(ext string) bool { return strings.HasSuffix(path, ext) }) {
		return false
	}
	info, err := os.Stat(filepath.Join(root, path))
	return err == nil && info.Mode().IsRegular()
}

// templateTestFiles reads the _test.go files under root's internal and cmd
// directories that are not in listed, skipping testdata and dot directories,
// in sorted path order. A file that cannot be read is skipped.
func templateTestFiles(root string, listed map[string]bool) []templateTestSource {
	var tests []templateTestSource
	for _, top := range []string{"internal", "cmd"} {
		_ = filepath.WalkDir(filepath.Join(root, top), func(p string, d fs.DirEntry, err error) error {
			if err != nil {
				return nil
			}
			name := d.Name()
			if d.IsDir() {
				if name == "testdata" || strings.HasPrefix(name, ".") {
					return filepath.SkipDir
				}
				return nil
			}
			rel, relErr := filepath.Rel(root, p)
			if relErr != nil || !d.Type().IsRegular() || !strings.HasSuffix(name, "_test.go") || listed[rel] {
				return nil
			}
			text, readErr := os.ReadFile(p)
			if readErr == nil {
				tests = append(tests, templateTestSource{path: rel, text: string(text)})
			}
			return nil
		})
	}
	slices.SortFunc(tests, func(a, b templateTestSource) int { return strings.Compare(a.path, b.path) })
	return tests
}

// templateTestSection is the spec-check brief's tests on changed templates
// section (S1227, *proposed*): one line per finding, by slice id. It is nil
// when no slice has a finding.
func templateTestSection(findings map[string][]string) *BriefSection {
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
	b.WriteString("\nFor each line above where the slice changes that text, write a Finding: line after the slice's Ready: add the test to Files and say in Implement how its assertion changes. This list is advisory.")
	return &BriefSection{Title: "Tests on changed templates", Body: b.String()}
}
