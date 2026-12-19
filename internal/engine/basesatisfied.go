// SPDX-License-Identifier: GPL-3.0-or-later

package engine

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// baseTestItemStart is a list item at column 0 whose first token is a
// backticked name (S1276).
var baseTestItemStart = regexp.MustCompile("^[-*+]\\s+`([^`]+)`")

// baseTestEntry is a Failing tests entry (S1276): a list item whose first
// token is a backticked Go test name, with the indented lines under it.
type baseTestEntry struct {
	name, text string
}

// failingTestEntries returns the entries of a Failing tests section body in
// order. A column-0 line that is neither a list item nor indented, and is not
// blank, ends the entry before it.
func failingTestEntries(body string) []baseTestEntry {
	var entries []baseTestEntry
	current := -1
	for _, line := range strings.Split(body, "\n") {
		indented := strings.HasPrefix(line, " ") || strings.HasPrefix(line, "\t")
		if m := baseTestItemStart.FindStringSubmatch(line); m != nil {
			current = -1
			if testNameToken.MatchString(m[1]) {
				entries = append(entries, baseTestEntry{name: m[1]})
				current = len(entries) - 1
			}
		} else if !indented && strings.TrimSpace(line) != "" {
			current = -1
		}
		if current >= 0 {
			entries[current].text += line + "\n"
		}
	}
	return entries
}

// baseSatisfiedSpan is a backticked span of a kept Failing tests entry that
// names a brief section or a Type.Field of a struct (S1276).
type baseSatisfiedSpan struct {
	name, span string
}

// parsedGoFile is a non-test Go file directly in a directory of a Files Go
// path, with the file set it was parsed in (S1276).
type parsedGoFile struct {
	path string
	fset *token.FileSet
	file *ast.File
}

// goDirFiles parses each non-test Go file directly in the directory of a local
// `.go` path of the Files section, whether or not the path itself is there or
// parses. The directories and files are in sorted order. A directory that
// cannot be read and a file that does not parse are skipped.
func goDirFiles(root, files string) []parsedGoFile {
	dirs := map[string]bool{}
	for _, line := range strings.Split(files, "\n") {
		m := filesLine.FindStringSubmatch(line)
		if m == nil {
			continue
		}
		path := filepath.Clean(lineAnchor.ReplaceAllString(m[1], ""))
		if strings.HasSuffix(path, ".go") && filepath.IsLocal(path) {
			dirs[filepath.Dir(path)] = true
		}
	}
	fset := token.NewFileSet()
	var out []parsedGoFile
	for _, dir := range slices.Sorted(maps.Keys(dirs)) {
		entries, err := os.ReadDir(filepath.Join(root, dir))
		if err != nil {
			continue
		}
		for _, e := range entries {
			name := e.Name()
			if e.IsDir() || !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
				continue
			}
			path := filepath.ToSlash(filepath.Join(dir, name))
			file, err := parser.ParseFile(fset, filepath.Join(root, path), nil, 0)
			if err != nil {
				continue
			}
			out = append(out, parsedGoFile{path: path, fset: fset, file: file})
		}
	}
	return out
}

// literalText is the value of a string literal, and false for any other
// expression or a literal that does not unquote.
func literalText(e ast.Expr) (string, bool) {
	lit, ok := e.(*ast.BasicLit)
	if !ok || lit.Kind != token.STRING {
		return "", false
	}
	s, err := strconv.Unquote(lit.Value)
	return s, err == nil
}

// sectionLine is where files builds the brief section heading (`## TEXT`): a
// string literal that holds the heading as a whole line, or a key Title whose
// value is TEXT. It is the path and line of the first match, false when none.
func sectionLine(files []parsedGoFile, heading string) (string, int, bool) {
	text := strings.TrimPrefix(heading, "## ")
	for _, f := range files {
		line := 0
		ast.Inspect(f.file, func(n ast.Node) bool {
			if line != 0 {
				return false
			}
			switch n := n.(type) {
			case *ast.BasicLit:
				if s, ok := literalText(n); ok && slices.ContainsFunc(strings.Split(s, "\n"), func(l string) bool {
					return strings.TrimSpace(l) == heading
				}) {
					line = f.fset.Position(n.Pos()).Line
				}
			case *ast.KeyValueExpr:
				key, isIdent := n.Key.(*ast.Ident)
				if s, isText := literalText(n.Value); isIdent && key.Name == "Title" && isText && s == text {
					line = f.fset.Position(n.Value.Pos()).Line
				}
			}
			return true
		})
		if line != 0 {
			return f.path, line, true
		}
	}
	return "", 0, false
}

// baseSatisfiedFindings lists each new test of the Failing tests section whose
// entry asserts a brief section heading or a Type.Field span that the base
// already builds in the same package (S1276). The entries keep the order of
// the section, and each span gives one line naming the test, the span and the
// place it is built. A declared guard (baseOverlayGuardMarker) is skipped, as
// is a project without a go.mod file (missingNamedTests). The list is advisory.
func baseSatisfiedFindings(root, raw string) []string {
	sections := sliceChecklistSections(raw)
	entries := failingTestEntries(sections["Failing tests"])
	names := make([]string, 0, len(entries))
	for _, e := range entries {
		names = append(names, e.name)
	}
	isNew := map[string]bool{}
	for _, name := range missingNamedTests(root, names) {
		isNew[name] = true
	}
	var spans []baseSatisfiedSpan
	for _, e := range entries {
		if !isNew[e.name] || strings.Contains(e.text, baseOverlayGuardMarker) {
			continue
		}
		seen := map[string]bool{}
		for _, m := range backticked.FindAllStringSubmatch(e.text, -1) {
			span := m[1]
			if seen[span] || !(strings.HasPrefix(span, "## ") || structFieldSpan.MatchString(span)) {
				continue
			}
			seen[span] = true
			spans = append(spans, baseSatisfiedSpan{name: e.name, span: span})
		}
	}
	if len(spans) == 0 {
		return nil
	}
	parsed := goDirFiles(root, sections["Files"])
	structs := map[string]*structFields{}
	for _, f := range parsed {
		recordStructs(structs, f.path, f.file)
	}
	var findings []string
	for _, s := range spans {
		if strings.HasPrefix(s.span, "## ") {
			if path, line, ok := sectionLine(parsed, s.span); ok {
				findings = append(findings, fmt.Sprintf("- `%s` asserts `%s`, which `%s:%d` already builds.", s.name, s.span, path, line))
			}
			continue
		}
		m := structFieldSpan.FindStringSubmatch(s.span)
		st := structs[m[1]]
		if st != nil && (slices.Contains(st.fields, m[2]) || st.json[m[2]]) {
			findings = append(findings, fmt.Sprintf("- `%s` asserts `%s`, which the struct `%s` in `%s` already declares.", s.name, s.span, m[1], st.path))
		}
	}
	return findings
}

// baseSatisfiedSection is the spec-check brief's Failing tests the base may
// satisfy section (S1276): one line per finding, by slice id. It is nil when
// no slice has a finding.
func baseSatisfiedSection(findings map[string][]string) *BriefSection {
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
	b.WriteString("\nThe base already builds what each line names, in the same package. The role reads whether that code is on the path the test exercises, and whether the test asserts something new about it. When the base already satisfies the test, write a `Finding:` line after the slice's `Ready` that says to restate what the test newly asserts, or to mark it a guard with `// ork:passes-on-base`. This list is advisory.")
	return &BriefSection{Title: "Failing tests the base may satisfy", Body: b.String()}
}
