// SPDX-License-Identifier: GPL-3.0-or-later

package engine

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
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
// section that holds a string the Implement section names in backticks, when
// that string is in a template the slice's Files section lists (S1227,
// *proposed*). A template is a local file under internal/ or cmd/ with one of
// the templateExts endings, outside any testdata directory. The string is at
// least templateStringMinBytes long and occurs in the template's current text.
// Each test file and template gives one finding, naming the first such string.
// Findings are in test path order, then in Files order of the templates. It
// is nil when no template has such a string.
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
		for _, m := range backtickToken.FindAllStringSubmatch(ImplementBody(raw), -1) {
			if s := m[1]; len(s) >= templateStringMinBytes && strings.Contains(string(text), s) {
				spans = append(spans, s)
			}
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
		for _, tmpl := range templates {
			for _, s := range tmpl.spans {
				if strings.Contains(test.text, s) {
					findings = append(findings, fmt.Sprintf("- `%s` asserts on `%s` from `%s`, which the slice changes; Files does not list the test.", test.path, s, tmpl.path))
					break
				}
			}
		}
	}
	return findings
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
