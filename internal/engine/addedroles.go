// SPDX-License-Identifier: GPL-3.0-or-later

package engine

import (
	"encoding/json"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
)

const addedRolesMarker = "Added roles:"

// addedRoleMarkers parses every Added roles: line in section order. Roles are
// the backticked names before the first double quote; the fragment is between
// the first and last double quote. Lines with no role or empty fragment are ignored.
func addedRoleMarkers(raw string) []struct {
	roles    []string
	fragment string
} {
	var detail struct {
		Slice struct {
			Sections []struct{ Heading, Body string }
		}
	}
	if json.Unmarshal([]byte(raw), &detail) != nil {
		return nil
	}
	var out []struct {
		roles    []string
		fragment string
	}
	for _, section := range detail.Slice.Sections {
		for _, line := range strings.Split(section.Body, "\n") {
			rest, ok := strings.CutPrefix(strings.TrimSpace(line), addedRolesMarker)
			if !ok {
				continue
			}
			first := strings.Index(rest, "\"")
			if first < 0 {
				continue
			}
			last := strings.LastIndex(rest, "\"")
			if last <= first {
				continue
			}
			var roles []string
			for _, m := range backticked.FindAllStringSubmatch(rest[:first], -1) {
				if n := strings.TrimSpace(m[1]); n != "" {
					roles = append(roles, n)
				}
			}
			frag := rest[first+1 : last]
			if len(roles) == 0 || frag == "" {
				continue
			}
			out = append(out, struct {
				roles    []string
				fragment string
			}{roles, frag})
		}
	}
	return out
}

func addedRoleFalseRowFindings(root, raw string) []string {
	markers := addedRoleMarkers(raw)
	if len(markers) == 0 {
		return nil
	}
	listed := checkFilesPaths(filesBodyFromSlice(raw))
	dirs := map[string]bool{}
	for p := range listed {
		if !strings.HasSuffix(p, ".go") || !filepath.IsLocal(p) {
			continue
		}
		dirs[filepath.Dir(p)] = true
	}
	if len(dirs) == 0 {
		return nil
	}
	var dirList []string
	for d := range dirs {
		dirList = append(dirList, d)
	}
	slices.Sort(dirList)
	seen := map[string]bool{}
	type finding struct {
		path string
		line int
		text string
	}
	var findings []finding
	for _, dir := range dirList {
		entries, err := os.ReadDir(filepath.Join(root, dir))
		if err != nil {
			continue
		}
		for _, e := range entries {
			if e.IsDir() || !strings.HasSuffix(e.Name(), "_test.go") {
				continue
			}
			p := filepath.Join(dir, e.Name())
			src, err := os.ReadFile(filepath.Join(root, p))
			if err != nil {
				continue
			}
			fset := token.NewFileSet()
			f, err := parser.ParseFile(fset, p, src, 0)
			if err != nil {
				continue
			}
			text := strings.Split(string(src), "\n")
			for _, fn := range f.Decls {
				fd, ok := fn.(*ast.FuncDecl)
				if !ok || fd.Body == nil {
					continue
				}
				for _, m := range markers {
					if !funcHoldsFragment(fd, m.fragment) {
						continue
					}
					roleSet := map[string]bool{}
					for _, r := range m.roles {
						roleSet[r] = true
					}
					ast.Inspect(fd.Body, func(n ast.Node) bool {
						cl, ok := n.(*ast.CompositeLit)
						if !ok {
							return true
						}
						hasRole, hasFalse := false, false
						for _, elt := range cl.Elts {
							v := elt
							if kv, ok := elt.(*ast.KeyValueExpr); ok {
								v = kv.Value
							}
							if id, ok := v.(*ast.Ident); ok {
								if roleSet[id.Name] {
									hasRole = true
								}
								if id.Name == "false" {
									hasFalse = true
								}
							}
						}
						if hasRole && hasFalse {
							line := fset.Position(cl.Pos()).Line
							key := fmt.Sprintf("%s:%d", p, line)
							if seen[key] {
								return true
							}
							seen[key] = true
							txt := strings.TrimSpace(text[line-1])
							if r := []rune(txt); len(r) > supersededLineChars {
								txt = string(r[:supersededLineChars])
							}
							findings = append(findings, finding{path: filepath.ToSlash(p), line: line, text: txt})
						}
						return true
					})
				}
			}
		}
	}
	if len(findings) == 0 {
		return nil
	}
	slices.SortStableFunc(findings, func(a, b finding) int {
		if c := strings.Compare(a.path, b.path); c != 0 {
			return c
		}
		return a.line - b.line
	})
	out := make([]string, len(findings))
	for i, f := range findings {
		out[i] = fmt.Sprintf("- %s:%d: %s", f.path, f.line, f.text)
	}
	return out
}

func funcHoldsFragment(fd *ast.FuncDecl, fragment string) bool {
	found := false
	ast.Inspect(fd.Body, func(n ast.Node) bool {
		if found {
			return false
		}
		if lit, ok := n.(*ast.BasicLit); ok && lit.Kind == token.STRING {
			if unq, err := strconv.Unquote(lit.Value); err == nil && strings.Contains(unq, fragment) {
				found = true
			}
		}
		return true
	})
	return found
}

func addedRoleFalseRowSection(findings map[string][]string) *BriefSection {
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
	b.WriteString("\nFor each line above, say in Implement whether the added role flips that row and update the test, or say it stays. This list is advisory.")
	return &BriefSection{Title: "Added role false rows", Body: b.String()}
}
