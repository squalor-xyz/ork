// SPDX-License-Identifier: GPL-3.0-or-later

package engine

// S900 (adj 873, 875, 876, 886) merges declarations for advisory revert
// overlays. Byte edits preserve comments; format.Source normalizes the result.
import (
	"fmt"
	"go/ast"
	"go/format"
	"go/parser"
	"go/token"
	"path"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

func declKey(fn *ast.FuncDecl, src []byte, fset *token.FileSet) string {
	if fn.Recv == nil {
		return fn.Name.Name
	}
	typ := fn.Recv.List[0].Type
	for {
		switch t := typ.(type) {
		case *ast.StarExpr:
			typ = t.X
		case *ast.IndexExpr:
			typ = t.X
		case *ast.IndexListExpr:
			typ = t.X
		case *ast.ParenExpr:
			typ = t.X
		case *ast.Ident:
			return t.Name + "." + fn.Name.Name
		default:
			return string(src[fset.Position(typ.Pos()).Offset:fset.Position(typ.End()).Offset]) + "." + fn.Name.Name
		}
	}
}

func genNames(d *ast.GenDecl) []string {
	var names []string
	for _, spec := range d.Specs {
		switch s := spec.(type) {
		case *ast.TypeSpec:
			if s.Name.Name != "_" {
				names = append(names, s.Name.Name)
			}
		case *ast.ValueSpec:
			for _, n := range s.Names {
				if n.Name != "_" {
					names = append(names, n.Name)
				}
			}
		}
	}
	return names
}

func importLocalName(spec *ast.ImportSpec) string {
	if spec.Name != nil {
		return spec.Name.Name
	}
	p, _ := strconv.Unquote(spec.Path.Value)
	name := path.Base(p)
	if digits, ok := strings.CutPrefix(name, "v"); ok && digits != "" && strings.Trim(digits, "0123456789") == "" && path.Dir(p) != "." {
		return path.Base(path.Dir(p))
	}
	return name
}

type declEdit struct {
	start, end int
	text       string
}

func applyDeclEdits(src []byte, edits []declEdit) []byte {
	out := slices.Clone(src)
	slices.SortFunc(edits, func(a, b declEdit) int { return b.start - a.start })
	for _, edit := range edits {
		out = append(append(append([]byte{}, out[:edit.start]...), edit.text...), out[edit.end:]...)
	}
	return out
}

func fixImports(file string, src, other []byte) ([]byte, error) {
	fs := token.NewFileSet()
	f, err := parser.ParseFile(fs, file, src, parser.ParseComments)
	if err != nil {
		return nil, err
	}
	oset := token.NewFileSet()
	o, err := parser.ParseFile(oset, file, other, parser.ParseComments)
	if err != nil {
		return nil, err
	}
	used := make(map[string]bool)
	ast.Inspect(f, func(n ast.Node) bool {
		if s, ok := n.(*ast.SelectorExpr); ok {
			if id, ok := s.X.(*ast.Ident); ok {
				used[id.Name] = true
			}
		}
		return true
	})
	seen := make(map[string]bool)
	var specs []string
	for _, spec := range append(slices.Clone(f.Imports), o.Imports...) {
		p, _ := strconv.Unquote(spec.Path.Value)
		if seen[p] {
			continue
		}
		seen[p] = true
		name := importLocalName(spec)
		if name != "_" && name != "." && name != "C" && !used[name] {
			continue
		}
		text := spec.Path.Value
		if spec.Name != nil {
			text = spec.Name.Name + " " + text
		}
		specs = append(specs, text)
	}
	var edits []declEdit
	for _, d := range f.Decls {
		if g, ok := d.(*ast.GenDecl); ok && g.Tok == token.IMPORT {
			edits = append(edits, declEdit{fs.Position(g.Pos()).Offset, fs.Position(g.End()).Offset, ""})
		}
	}
	if len(specs) > 0 {
		// Insert after the package clause's line, including a trailing comment.
		end := fs.Position(f.Name.End()).Offset
		if i := strings.IndexByte(string(src[end:]), '\n'); i >= 0 {
			end += i + 1
		}
		edits = append(edits, declEdit{end, end, "\nimport (\n" + strings.Join(specs, "\n") + "\n)\n"})
	}
	return format.Source(applyDeclEdits(src, edits))
}

func apiKeptSource(file string, base, branch []byte) ([]byte, []string, error) {
	bset, rset := token.NewFileSet(), token.NewFileSet()
	b, err := parser.ParseFile(bset, file, base, parser.ParseComments)
	if err != nil {
		return nil, nil, err
	}
	r, err := parser.ParseFile(rset, file, branch, parser.ParseComments)
	if err != nil {
		return nil, nil, err
	}
	baseNames := make(map[string]bool)
	branchFuncs := make(map[string]*ast.FuncDecl)
	for _, d := range r.Decls {
		if fn, ok := d.(*ast.FuncDecl); ok {
			branchFuncs[declKey(fn, branch, rset)] = fn
		}
	}
	var edits []declEdit
	var names, appended []string
	for _, d := range b.Decls {
		switch d := d.(type) {
		case *ast.FuncDecl:
			key := declKey(d, base, bset)
			baseNames[key] = true
			fn := branchFuncs[key]
			if fn == nil || fn.Body == nil || d.Body == nil {
				continue
			}
			start, end := bset.Position(d.Pos()).Offset, bset.Position(d.Body.Lbrace).Offset
			text := string(branch[rset.Position(fn.Pos()).Offset:rset.Position(fn.Body.Lbrace).Offset])
			if normalizedDecl(string(base[start:end])) != normalizedDecl(text) {
				edits = append(edits, declEdit{start, end, text})
				names = append(names, key)
			}
		case *ast.GenDecl:
			for _, name := range genNames(d) {
				baseNames[name] = true
			}
		}
	}
	for _, d := range r.Decls {
		start := d.Pos()
		var keys []string
		switch d := d.(type) {
		case *ast.FuncDecl:
			key := declKey(d, branch, rset)
			if baseNames[key] {
				continue
			}
			keys = []string{key}
			if d.Doc != nil {
				start = d.Doc.Pos()
			}
		case *ast.GenDecl:
			if d.Tok == token.IMPORT {
				continue
			}
			keys = genNames(d)
			hasBase := slices.ContainsFunc(keys, func(k string) bool { return baseNames[k] })
			if hasBase {
				for _, spec := range d.Specs {
					keys := genNames(&ast.GenDecl{Specs: []ast.Spec{spec}})
					if len(keys) == 0 || slices.ContainsFunc(keys, func(k string) bool { return baseNames[k] }) {
						continue
					}
					if v, ok := spec.(*ast.ValueSpec); ok && d.Tok == token.CONST && len(v.Values) == 0 {
						return nil, nil, fmt.Errorf("%s: cannot extract implicit const %s", file, strings.Join(keys, ", "))
					}
					appended = append(appended, d.Tok.String()+" "+string(branch[rset.Position(spec.Pos()).Offset:rset.Position(spec.End()).Offset]))
					names = append(names, keys...)
				}
				continue
			}
			if d.Doc != nil {
				start = d.Doc.Pos()
			}
		}
		if len(keys) == 0 {
			continue
		}
		appended = append(appended, string(branch[rset.Position(start).Offset:rset.Position(d.End()).Offset]))
		names = append(names, keys...)
	}
	if len(names) == 0 {
		return nil, nil, nil
	}
	merged := applyDeclEdits(base, edits)
	if len(appended) > 0 {
		merged = append(merged, []byte("\n\n"+strings.Join(appended, "\n\n"))...)
	}
	out, err := fixImports(file, merged, branch)
	return out, names, err
}

func normalizedDecl(text string) string { return strings.Join(strings.Fields(text), " ") }

func runsUnderGoTest(name string) bool {
	for _, prefix := range []string{"Test", "Benchmark", "Fuzz", "Example"} {
		if rest, found := strings.CutPrefix(name, prefix); found {
			r, _ := utf8.DecodeRuneInString(rest)
			return !unicode.IsLower(r)
		}
	}
	return false
}

func fixtureRevertSource(file string, base, branch []byte) ([]byte, []string, error) {
	bset, rset := token.NewFileSet(), token.NewFileSet()
	b, err := parser.ParseFile(bset, file, base, parser.ParseComments)
	if err != nil {
		return nil, nil, err
	}
	r, err := parser.ParseFile(rset, file, branch, parser.ParseComments)
	if err != nil {
		return nil, nil, err
	}
	key := func(d ast.Decl, src []byte, fs *token.FileSet) (string, string) {
		switch d := d.(type) {
		case *ast.FuncDecl:
			// Multiple init functions may share a file, so their names cannot
			// identify matching declarations in the base and branch.
			if d.Recv == nil && (d.Name.Name == "init" || runsUnderGoTest(d.Name.Name)) {
				return "", ""
			}
			name := declKey(d, src, fs)
			return "func " + name, name
		case *ast.GenDecl:
			if d.Tok == token.IMPORT {
				return "", ""
			}
			names := genNames(d)
			if len(names) == 0 {
				return "", ""
			}
			sorted := slices.Clone(names)
			slices.Sort(sorted)
			return d.Tok.String() + " " + strings.Join(sorted, ", "), strings.Join(names, ", ")
		}
		return "", ""
	}
	baseDecls := make(map[string]ast.Decl)
	for _, d := range b.Decls {
		k, _ := key(d, base, bset)
		if k != "" {
			baseDecls[k] = d
		}
	}
	var edits []declEdit
	var names []string
	for _, d := range r.Decls {
		k, name := key(d, branch, rset)
		bd := baseDecls[k]
		if bd == nil {
			continue
		}
		start, end := rset.Position(d.Pos()).Offset, rset.Position(d.End()).Offset
		text := string(base[bset.Position(bd.Pos()).Offset:bset.Position(bd.End()).Offset])
		if normalizedDecl(string(branch[start:end])) != normalizedDecl(text) {
			edits = append(edits, declEdit{start, end, text})
			names = append(names, name)
		}
	}
	if len(names) == 0 {
		return nil, nil, nil
	}
	out, err := fixImports(file, applyDeclEdits(branch, edits), base)
	return out, names, err
}
