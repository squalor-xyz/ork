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
	"strings"
)

const deletedSymbolsMarker = "Deleted symbols:"

// deletedSymbols returns the backticked names on the first Deleted symbols: line
// of the slice, read section by section in order. Each name is an identifier or
// Type.Method (S1368, adj 1374). It returns nil when no such line names a symbol.
// The sections are read in order, as removedPhrases reads them.
func deletedSymbols(raw string) []string {
	return markerSymbols(raw, deletedSymbolsMarker)
}

// markerSymbols returns the backticked names on the first line of the slice that
// starts with marker, read section by section in order. It returns nil when the
// slice is not valid JSON or no such line names a symbol.
func markerSymbols(raw, marker string) []string {
	var detail struct {
		Slice struct {
			Sections []struct{ Heading, Body string }
		}
	}
	if json.Unmarshal([]byte(raw), &detail) != nil {
		return nil
	}
	for _, section := range detail.Slice.Sections {
		for _, line := range strings.Split(section.Body, "\n") {
			rest, ok := strings.CutPrefix(strings.TrimSpace(line), marker)
			if !ok {
				continue
			}
			var names []string
			for _, m := range backticked.FindAllStringSubmatch(rest, -1) {
				if n := strings.TrimSpace(m[1]); n != "" {
					names = append(names, n)
				}
			}
			return names
		}
	}
	return nil
}

// deletedSymbolFindings lists, as "- PATH:N: TEXT" in path and line order, each
// line of a Go file that is not in Files and holds a deleted symbol's name (S1368,
// adj 1374). A symbol counts when a listed non-test .go file declares it; the
// package is that file's directory, and every .go file in the directory is
// searched, _test.go included. For a Type.Method name, the part after the last
// dot is matched. TEXT is trimmed and cut to supersededLineChars. It returns nil
// when the slice names no symbol, when no listed file declares one, or when no
// unlisted file in those directories uses one. A file that does not parse is
// skipped, and so is a Files path that leaves the checkout.
func deletedSymbolFindings(root, raw string) []string {
	names := deletedSymbols(raw)
	if len(names) == 0 {
		return nil
	}
	listed := checkFilesPaths(filesBodyFromSlice(raw))
	// dirs maps each declaring directory to the symbol names its listed files declare.
	dirs := map[string]map[string]bool{}
	for p := range listed {
		if !strings.HasSuffix(p, ".go") || strings.HasSuffix(p, "_test.go") || !filepath.IsLocal(p) {
			continue
		}
		src, err := os.ReadFile(filepath.Join(root, p))
		if err != nil {
			continue
		}
		declared := goDeclaredNames(src)
		for _, name := range names {
			last := name[strings.LastIndex(name, ".")+1:]
			if !declared[last] {
				continue
			}
			dir := filepath.Dir(p)
			if dirs[dir] == nil {
				dirs[dir] = map[string]bool{}
			}
			dirs[dir][last] = true
		}
	}
	var dirList []string
	for dir := range dirs {
		dirList = append(dirList, dir)
	}
	slices.Sort(dirList)
	var findings []string
	for _, dir := range dirList {
		entries, err := os.ReadDir(filepath.Join(root, dir))
		if err != nil {
			continue
		}
		for _, e := range entries {
			if e.IsDir() || !strings.HasSuffix(e.Name(), ".go") {
				continue
			}
			p := filepath.Join(dir, e.Name())
			if listed[p] {
				continue
			}
			src, err := os.ReadFile(filepath.Join(root, p))
			if err != nil {
				continue
			}
			text := strings.Split(string(src), "\n")
			for _, n := range usedLines(src, dirs[dir]) {
				line := strings.TrimSpace(text[n-1])
				if r := []rune(line); len(r) > supersededLineChars {
					line = string(r[:supersededLineChars])
				}
				findings = append(findings, fmt.Sprintf("- %s:%d: %s", filepath.ToSlash(p), n, line))
			}
		}
	}
	return findings
}

// goDeclaredNames is the set of top-level func, method, type, var and const
// names that src declares. It is nil when src does not parse.
func goDeclaredNames(src []byte) map[string]bool {
	f, err := parser.ParseFile(token.NewFileSet(), "", src, 0)
	if err != nil {
		return nil
	}
	names := map[string]bool{}
	for _, decl := range f.Decls {
		switch d := decl.(type) {
		case *ast.FuncDecl:
			names[d.Name.Name] = true
		case *ast.GenDecl:
			for _, spec := range d.Specs {
				switch s := spec.(type) {
				case *ast.TypeSpec:
					names[s.Name.Name] = true
				case *ast.ValueSpec:
					for _, id := range s.Names {
						names[id.Name] = true
					}
				}
			}
		}
	}
	return names
}

// goConstLiterals maps each top-level const name in src to the text of its plain
// literal value, with a string keeping its quotes (S1414). Only a spec with one name
// and exactly one BasicLit value counts, so an expression, an iota and a typed
// conversion are skipped. It is nil when src does not parse.
func goConstLiterals(src []byte) map[string]string {
	f, err := parser.ParseFile(token.NewFileSet(), "", src, 0)
	if err != nil {
		return nil
	}
	lits := map[string]string{}
	for _, decl := range f.Decls {
		d, ok := decl.(*ast.GenDecl)
		if !ok || d.Tok != token.CONST {
			continue
		}
		for _, spec := range d.Specs {
			s, ok := spec.(*ast.ValueSpec)
			if !ok || len(s.Names) != 1 || len(s.Values) != 1 {
				continue
			}
			if lit, ok := s.Values[0].(*ast.BasicLit); ok {
				lits[s.Names[0].Name] = lit.Value
			}
		}
	}
	return lits
}

// usedLines is the sorted, distinct line numbers of src that hold an identifier
// equal to one of names. It is nil when src does not parse.
func usedLines(src []byte, names map[string]bool) []int {
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, "", src, 0)
	if err != nil {
		return nil
	}
	seen := map[int]bool{}
	ast.Inspect(f, func(n ast.Node) bool {
		if id, ok := n.(*ast.Ident); ok && names[id.Name] {
			seen[fset.PositionFor(id.Pos(), false).Line] = true
		}
		return true
	})
	var lines []int
	for n := range seen {
		lines = append(lines, n)
	}
	slices.Sort(lines)
	return lines
}

// literalLines is the sorted, distinct line numbers of src that hold a basic literal
// whose text is one of lits (S1414). It is nil when src does not parse.
func literalLines(src []byte, lits map[string]bool) []int {
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, "", src, 0)
	if err != nil {
		return nil
	}
	seen := map[int]bool{}
	ast.Inspect(f, func(n ast.Node) bool {
		if lit, ok := n.(*ast.BasicLit); ok && lits[lit.Value] {
			seen[fset.PositionFor(lit.Pos(), false).Line] = true
		}
		return true
	})
	var lines []int
	for n := range seen {
		lines = append(lines, n)
	}
	slices.Sort(lines)
	return lines
}

// deletedSymbolSection builds the advisory section of the Go files that still use
// a deleted symbol and are not in Files, in slice id order (S1368), or returns
// nil when no slice has a finding.
func deletedSymbolSection(findings map[string][]string) *BriefSection {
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
	b.WriteString("\nFor each line above, write a Finding: line after the slice's Ready: add each listed file to Files and an Implement step that updates it. This list is advisory.")
	return &BriefSection{Title: "Deleted symbol references", Body: b.String()}
}
