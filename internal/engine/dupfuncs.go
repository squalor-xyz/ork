// SPDX-License-Identifier: GPL-3.0-or-later

package engine

import (
	"cmp"
	"errors"
	"fmt"
	"go/ast"
	"go/parser"
	"go/scanner"
	"go/token"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// dupFuncMinTokens is the fewest tokens a func body needs to be compared (S1357).
const dupFuncMinTokens = 12

// dupFuncMaxLines is how many findings the Duplicate functions section lists (S1357).
const dupFuncMaxLines = 20

// dupFuncExplain is the fixed sentence that follows the findings.
const dupFuncExplain = "Each line names a function whose body matches a function of the package the slice targets. Check whether the slice should call that function instead."

// dupFunc is a func of a canonical package: its file, its line and its name.
type dupFunc struct {
	file string
	line int
	name string
}

// dupDecl is a func or method of a Go file, with the fingerprint of its body. The
// key is empty when the body has fewer than dupFuncMinTokens tokens.
type dupDecl struct {
	line int
	name string
	key  string
}

// duplicateFuncsSection builds the advisory Duplicate functions section (S1357, adj
// 1371): a func of a changed Go file whose body matches a func of the package the
// slice targets, under any name. The target packages are the worktree directories
// that the slice's Files and Implement sections cite, minus a directory that holds
// a changed file. The section returns nil when no such directory is cited, and when
// it finds nothing and every read succeeds. granted is not read: the target
// packages are in the worktree, and runCitedPaths keeps worktree paths out of it.
func duplicateFuncsSection(projectRoot, worktree string, raw []byte, granted []string, change branchChangeResult) *BriefSection {
	dirs := dupFuncDirs(projectRoot, worktree, raw, change)
	if len(dirs) == 0 {
		return nil
	}
	var notes []string
	if change.Err != nil {
		notes = append(notes, "Check incomplete: the branch diff against the base could not be read.")
	}
	canon := map[string]dupFunc{}
	for _, dir := range dirs {
		entries, err := os.ReadDir(filepath.Join(worktree, dir))
		if err != nil {
			continue
		}
		for _, e := range entries {
			name := e.Name()
			if e.IsDir() || !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
				continue
			}
			rel := filepath.Join(dir, name)
			src, err := os.ReadFile(filepath.Join(worktree, rel))
			if err != nil {
				notes = append(notes, "Check incomplete: Go file "+filepath.ToSlash(rel)+" could not be read or parsed.")
				continue
			}
			decls, err := dupDecls(src)
			if err != nil {
				notes = append(notes, "Check incomplete: Go file "+filepath.ToSlash(rel)+" could not be read or parsed.")
				continue
			}
			for _, d := range decls {
				if _, ok := canon[d.key]; ok || d.key == "" {
					continue
				}
				canon[d.key] = dupFunc{file: filepath.ToSlash(rel), line: d.line, name: d.name}
			}
		}
	}
	type finding struct {
		file string
		line int
		text string
	}
	var found []finding
	for _, rel := range change.Paths {
		if !strings.HasSuffix(rel, ".go") || strings.HasSuffix(rel, "_test.go") {
			continue
		}
		src, err := os.ReadFile(filepath.Join(worktree, rel))
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			notes = append(notes, "Check incomplete: Go file "+rel+" could not be read or parsed.")
			continue
		}
		decls, err := dupDecls(src)
		if err != nil {
			notes = append(notes, "Check incomplete: Go file "+rel+" could not be read or parsed.")
			continue
		}
		for _, d := range decls {
			c, ok := canon[d.key]
			if d.key == "" || !ok {
				continue
			}
			found = append(found, finding{file: rel, line: d.line, text: fmt.Sprintf("%s:%d %s duplicates %s:%d %s", rel, d.line, d.name, c.file, c.line, c.name)})
		}
	}
	slices.SortStableFunc(found, func(a, b finding) int {
		return cmp.Or(strings.Compare(a.file, b.file), cmp.Compare(a.line, b.line))
	})
	var parts []string
	if len(found) > 0 {
		var lines []string
		for _, f := range found[:min(len(found), dupFuncMaxLines)] {
			lines = append(lines, f.text)
		}
		block := strings.Join(lines, "\n")
		if extra := len(found) - dupFuncMaxLines; extra > 0 {
			block += fmt.Sprintf("\n%d more not listed.", extra)
		}
		parts = append(parts, block, dupFuncExplain)
	}
	parts = append(parts, notes...)
	if len(parts) == 0 {
		return nil
	}
	parts = append(parts, portedAdvisory)
	return &BriefSection{Title: "Duplicate functions", Body: strings.Join(parts, "\n\n")}
}

// dupFuncDirs returns the worktree-relative directories that the Files and
// Implement sections cite: a cited directory itself, or the directory of a cited
// .go file, whether or not the file exists. A directory that holds a changed file
// is left out, and so is a path outside the worktree. The result is sorted and
// holds each directory once.
func dupFuncDirs(projectRoot, worktree string, raw []byte, change branchChangeResult) []string {
	changedDirs := map[string]bool{}
	for _, p := range change.Paths {
		changedDirs[filepath.Dir(filepath.FromSlash(p))] = true
	}
	sections := sliceChecklistSections(string(raw))
	seen := map[string]bool{}
	var dirs []string
	for _, body := range []string{sections["Files"], sections["Implement"]} {
		for _, span := range backticked.FindAllStringSubmatch(body, -1) {
			for _, word := range strings.Fields(span[1]) {
				path, ok := portedCitedPath(word, projectRoot, worktree)
				if !ok || !pathUnder(worktree, path) {
					continue
				}
				dir := path
				if info, err := os.Stat(path); err != nil || !info.IsDir() {
					if !strings.HasSuffix(path, ".go") {
						continue
					}
					dir = filepath.Dir(path)
				}
				rel, err := filepath.Rel(worktree, dir)
				if err != nil || changedDirs[rel] || seen[rel] {
					continue
				}
				seen[rel] = true
				dirs = append(dirs, rel)
			}
		}
	}
	slices.Sort(dirs)
	return dirs
}

// dupDecls parses a Go file and returns its funcs and methods in source order, each
// with the fingerprint of its body.
func dupDecls(src []byte) ([]dupDecl, error) {
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, "", src, parser.SkipObjectResolution)
	if err != nil {
		return nil, err
	}
	var out []dupDecl
	for _, decl := range file.Decls {
		fn, ok := decl.(*ast.FuncDecl)
		if !ok || fn.Body == nil {
			continue
		}
		start := fset.Position(fn.Body.Lbrace).Offset
		end := fset.Position(fn.Body.Rbrace).Offset + 1
		out = append(out, dupDecl{line: fset.Position(fn.Pos()).Line, name: fn.Name.Name, key: dupFingerprint(src[start:end])})
	}
	return out, nil
}

// dupFingerprint is the token sequence of a body, with comments and whitespace
// ignored. The semicolons a line break inserts are left out, so a reflowed body
// keeps its fingerprint. It is empty when the body has fewer than dupFuncMinTokens
// tokens.
func dupFingerprint(body []byte) string {
	fset := token.NewFileSet()
	file := fset.AddFile("", -1, len(body))
	var s scanner.Scanner
	s.Init(file, body, nil, 0)
	var b strings.Builder
	n := 0
	for {
		_, tok, lit := s.Scan()
		if tok == token.EOF {
			break
		}
		if tok == token.SEMICOLON && lit == "\n" {
			continue
		}
		n++
		fmt.Fprintf(&b, "%s %q\n", tok, lit)
	}
	if n < dupFuncMinTokens {
		return ""
	}
	return b.String()
}
