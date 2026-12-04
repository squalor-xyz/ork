// SPDX-License-Identifier: GPL-3.0-or-later

package engine

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

var pinnedHashLiteral = regexp.MustCompile(`^[0-9a-f]{64}$`)

// pinnedHashTestFindings lists tests that pin output from a changed Files
// path (S1073). Findings keep Files, test file and test declaration order;
// each test is listed once, unless the slice already names it.
func pinnedHashTestFindings(root, raw string) []string {
	var findings []string
	seen := map[string]bool{}
	for _, line := range strings.Split(sliceChecklistSections(raw)["Files"], "\n") {
		m := filesLine.FindStringSubmatch(line)
		if m == nil {
			continue
		}
		path := lineAnchor.ReplaceAllString(m[1], "")
		note := strings.ToLower(m[2])
		if !filepath.IsLocal(path) || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") || strings.Contains(note, "read only") || strings.Contains(note, "reuse") {
			continue
		}
		file, err := parser.ParseFile(token.NewFileSet(), filepath.Join(root, path), nil, 0)
		if err != nil {
			continue
		}
		var names []string
		for _, decl := range file.Decls {
			if fn, ok := decl.(*ast.FuncDecl); ok {
				names = append(names, fn.Name.Name)
			}
		}
		slices.Sort(names)
		testPaths, _ := filepath.Glob(filepath.Join(root, filepath.Dir(path), "*_test.go"))
		for _, testPath := range testPaths {
			file, err := parser.ParseFile(token.NewFileSet(), testPath, nil, 0)
			if err != nil {
				continue
			}
			for _, decl := range file.Decls {
				fn, ok := decl.(*ast.FuncDecl)
				if !ok || !strings.HasPrefix(fn.Name.Name, "Test") || strings.Contains(raw, fn.Name.Name) || fn.Body == nil {
					continue
				}
				key := testPath + ":" + fn.Name.Name
				if seen[key] {
					continue
				}
				hash := false
				calls := map[string]bool{}
				ast.Inspect(fn.Body, func(node ast.Node) bool {
					switch n := node.(type) {
					case *ast.BasicLit:
						if n.Kind == token.STRING {
							value, err := strconv.Unquote(n.Value)
							hash = hash || (err == nil && pinnedHashLiteral.MatchString(value))
						}
					case *ast.CallExpr:
						switch call := n.Fun.(type) {
						case *ast.Ident:
							calls[call.Name] = true
						case *ast.SelectorExpr:
							calls[call.Sel.Name] = true
						}
					}
					return true
				})
				if !hash {
					continue
				}
				for _, name := range names {
					if calls[name] {
						rel, _ := filepath.Rel(root, testPath)
						findings = append(findings, fmt.Sprintf("- `%s` (`%s`) compares a sha256 of what `%s` (`%s`) returns; if this slice changes that output, list the test file in Files and say in Implement that its hash is updated.", fn.Name.Name, rel, name, path))
						seen[key] = true
						break
					}
				}
			}
		}
	}
	return findings
}

// pinnedHashSection builds the advisory pinned-output section by slice id
// (S1073), omitting the section when no slice has findings.
func pinnedHashSection(findings map[string][]string) *BriefSection {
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
	b.WriteString("\nThese tests pin a sha256 of output from a function that a Files path declares, so a slice that changes that output turns them red until the hash is updated. For each line above where the slice changes the output, write a Finding: line after the slice's Ready: add the test file to Files and an Implement step that updates the hash. This list is advisory.")
	return &BriefSection{Title: "Pinned output hashes", Body: b.String()}
}
