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

// outsideTestFindings lists, as "- PATH:N: TEXT" in path and line order, each
// line of a _test.go file outside Files that uses an exported constant named
// on the slice's Edited symbols line from another package, or that holds a
// phrase from the Removed phrases line (S1628). It returns nil when the slice
// names neither.
func outsideTestFindings(root, raw string) []string {
	names := editedSymbols(raw)
	phrases := removedPhrases(raw)
	if len(names) == 0 && len(phrases) == 0 {
		return nil
	}
	listed := checkFilesPaths(filesBodyFromSlice(raw))
	// dirs maps each declaring directory to the exported constant names its
	// listed files declare that an edited name names.
	dirs := map[string]map[string]bool{}
	pkgNames := map[string]string{}
	rootHandle, rootErr := os.OpenRoot(root)
	if rootErr != nil {
		return nil
	}
	defer rootHandle.Close()
	for p := range listed {
		if !strings.HasSuffix(p, ".go") || strings.HasSuffix(p, "_test.go") || !filepath.IsLocal(p) {
			continue
		}
		if info, err := rootHandle.Stat(p); err != nil || !info.Mode().IsRegular() {
			continue
		}
		src, err := rootHandle.ReadFile(p)
		if err != nil {
			continue
		}
		f, err := parser.ParseFile(token.NewFileSet(), "", src, 0)
		if err != nil {
			continue
		}
		pkgNames[filepath.Dir(p)] = f.Name.Name
		for _, decl := range f.Decls {
			d, ok := decl.(*ast.GenDecl)
			if !ok || d.Tok != token.CONST {
				continue
			}
			for _, spec := range d.Specs {
				s, ok := spec.(*ast.ValueSpec)
				if !ok {
					continue
				}
				for _, id := range s.Names {
					if id.Name == "" || !unicode.IsUpper([]rune(id.Name)[0]) {
						continue
					}
					for _, name := range names {
						if id.Name == name[strings.LastIndex(name, ".")+1:] {
							dir := filepath.Dir(p)
							if dirs[dir] == nil {
								dirs[dir] = map[string]bool{}
							}
							dirs[dir][id.Name] = true
						}
					}
				}
			}
		}
	}
	var lower []string
	for _, p := range phrases {
		lower = append(lower, strings.ToLower(p))
	}
	skipRender := len(phrases) > 0 && cliRenderBodyFindings(root, raw) != nil
	module := goModulePath(root)
	type hit struct {
		rel  string
		line int
		text string
	}
	var hits []hit
	_ = filepath.WalkDir(root, func(file string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		rel, err := filepath.Rel(root, file)
		if err != nil {
			return nil
		}
		relSlash := filepath.ToSlash(rel)
		if d.IsDir() {
			if rel == "." {
				return nil
			}
			if removedPhraseSkipDirs[relSlash] || d.Name() == "testdata" || strings.HasPrefix(d.Name(), ".") {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(d.Name(), "_test.go") || !d.Type().IsRegular() || listed[relSlash] {
			return nil
		}
		text, err := readDecisionKeyFile(file)
		if err != nil {
			return nil
		}
		lines := strings.Split(text, "\n")
		matched := map[int]bool{}
		// Constant match.
		if len(dirs) > 0 && module != "" {
			fset := token.NewFileSet()
			if f, perr := parser.ParseFile(fset, "", []byte(text), 0); perr == nil {
				aliases := map[string][]string{} // declaring dir -> local names
				for dir := range dirs {
					if filepath.Dir(relSlash) == dir {
						continue
					}
					want := module
					if dir != "." {
						want = module + "/" + filepath.ToSlash(dir)
					}
					for _, imp := range f.Imports {
						ip, err := strconv.Unquote(imp.Path.Value)
						if err != nil || ip != want {
							continue
						}
						if imp.Name != nil {
							if imp.Name.Name == "_" || imp.Name.Name == "." {
								continue
							}
							aliases[dir] = append(aliases[dir], imp.Name.Name)
						} else if pkgNames[dir] != "" {
							aliases[dir] = append(aliases[dir], pkgNames[dir])
						}
					}
				}
				if len(aliases) > 0 {
					ast.Inspect(f, func(n ast.Node) bool {
						sel, ok := n.(*ast.SelectorExpr)
						if !ok {
							return true
						}
						id, ok := sel.X.(*ast.Ident)
						if !ok {
							return true
						}
						for dir, names := range aliases {
							if dirs[dir][sel.Sel.Name] && slices.Contains(names, id.Name) {
								matched[fset.PositionFor(sel.Pos(), false).Line] = true
							}
						}
						return true
					})
				}
			}
		}
		// String match.
		if len(lower) > 0 && !(skipRender && relSlash == cliRenderTestPath) {
			for n, line := range lines {
				if slices.ContainsFunc(lower, func(p string) bool { return strings.Contains(strings.ToLower(line), p) }) {
					matched[n+1] = true
				}
			}
		}
		var nums []int
		for n := range matched {
			nums = append(nums, n)
		}
		slices.Sort(nums)
		for _, n := range nums {
			line := strings.TrimSpace(lines[n-1])
			if r := []rune(line); len(r) > supersededLineChars {
				line = string(r[:supersededLineChars])
			}
			hits = append(hits, hit{rel: relSlash, line: n, text: line})
		}
		return nil
	})
	if len(hits) == 0 {
		return nil
	}
	slices.SortFunc(hits, func(a, b hit) int {
		if c := strings.Compare(a.rel, b.rel); c != 0 {
			return c
		}
		return a.line - b.line
	})
	var findings []string
	for _, h := range hits {
		findings = append(findings, fmt.Sprintf("- %s:%d: %s", h.rel, h.line, h.text))
	}
	if len(findings) > supersededCitationsCap {
		more := len(findings) - supersededCitationsCap
		findings = append(findings[:supersededCitationsCap], fmt.Sprintf("%d more lines are not listed.", more))
	}
	return findings
}

// outsideTestSection builds the advisory section of test files outside Files
// that use a changed constant or quote a removed phrase, in slice id order
// (S1628), or returns nil when no slice has a finding.
func outsideTestSection(findings map[string][]string) *BriefSection {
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
	b.WriteString("\nFor each line that the change breaks, write a Finding: line after the slice's Ready: add the test file to Files and say in Implement how the test changes. This list is advisory.")
	return &BriefSection{Title: "Tests outside Files on changed constants and strings", Body: b.String()}
}
