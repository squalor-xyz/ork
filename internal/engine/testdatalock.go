// SPDX-License-Identifier: GPL-3.0-or-later

package engine

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"path"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/squalor-xyz/ork/internal/codemap"
)

// testdataListing is one os.ReadDir call in a top-level Test function of a test
// file that runs a process (S1170): dir is the directory it lists, file is the
// test file relative to the root, slash-separated, and fn is the function.
type testdataListing struct {
	dir, file, fn string
}

// testdataScope holds the values the names of one test function may be bound
// to: local names of the function, and names of package level in the same file.
// A name maps to each expression bound to it, nil when the value is not one
// expression per name.
type testdataScope struct {
	local, pkg map[string][]ast.Expr
}

// testdataLockNote is the Files resolution paragraph for each new file under a
// testdata directory that a test locks (S1170, adj 1288). A test file counts
// when it calls exec.Command or exec.CommandContext, and a Test function in it
// lists the file's directory with os.ReadDir. The note keeps Files order, names
// each path once, and is "" when no new file draws one.
func testdataLockNote(root, filesBody string) string {
	var newFiles []string
	for _, line := range strings.Split(filesBody, "\n") {
		m := filesLine.FindStringSubmatch(line)
		if m == nil || !codemap.MarkedNew(m[2]) {
			continue
		}
		p := filepath.Clean(lineAnchor.ReplaceAllString(m[1], ""))
		if !filepath.IsLocal(p) || !slices.Contains(strings.Split(filepath.ToSlash(filepath.Dir(p)), "/"), "testdata") || slices.Contains(newFiles, p) {
			continue
		}
		newFiles = append(newFiles, p)
	}
	if len(newFiles) == 0 {
		return ""
	}
	listings := testdataListings(root)
	var sentences []string
	for _, p := range newFiles {
		dir := filepath.Dir(p)
		var names []string
		for _, l := range listings {
			if l.dir == filepath.Join(root, dir) {
				names = append(names, "`"+l.fn+"` in `"+l.file+"`")
			}
		}
		if len(names) == 0 {
			continue
		}
		lead, verb := "The test", "lists"
		if len(names) > 1 {
			lead, verb = "The tests", "list"
		}
		sentences = append(sentences, fmt.Sprintf("`%s` is new in `%s`. %s %s %s that directory, and each test file runs a process, so a test may require `%s` to match generated output exactly.",
			filepath.ToSlash(p), filepath.ToSlash(dir), lead, strings.Join(names, ", "), verb, filepath.ToSlash(dir)))
	}
	if len(sentences) == 0 {
		return ""
	}
	return "Locked testdata: " + strings.Join(sentences, " ") + " Read each test before you add its file, and say so in your report if a test rejects it."
}

// testdataListings lists each os.ReadDir call in a top-level Test function of
// a test file under root that calls exec.Command or exec.CommandContext, in
// walk order and then source order. It skips testdata, vendor and dot
// directories below root, and a file that does not parse (S1170).
func testdataListings(root string) []testdataListing {
	var out []testdataListing
	_ = filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		name := d.Name()
		if d.IsDir() {
			if p != root && (name == "testdata" || name == "vendor" || strings.HasPrefix(name, ".")) {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(name, "_test.go") {
			return nil
		}
		f, err := parser.ParseFile(token.NewFileSet(), p, nil, 0)
		if err != nil {
			return nil
		}
		rel, _ := filepath.Rel(root, p)
		out = append(out, testdataFileListings(f, filepath.Dir(p), filepath.ToSlash(rel))...)
		return nil
	})
	return out
}

// testdataFileListings returns the listings of one parsed test file, which is
// in dir and named rel. It returns none when the file calls no exec.Command or
// exec.CommandContext.
func testdataFileListings(f *ast.File, dir, rel string) []testdataListing {
	if !callsExecCommand(f) {
		return nil
	}
	pkg := map[string][]ast.Expr{}
	for _, decl := range f.Decls {
		if gd, ok := decl.(*ast.GenDecl); ok && (gd.Tok == token.CONST || gd.Tok == token.VAR) {
			for _, spec := range gd.Specs {
				if vs, ok := spec.(*ast.ValueSpec); ok {
					addValueSpec(pkg, vs)
				}
			}
		}
	}
	var out []testdataListing
	for _, decl := range f.Decls {
		fd, ok := decl.(*ast.FuncDecl)
		if !ok || fd.Recv != nil || fd.Body == nil || !isTestName(fd.Name.Name) {
			continue
		}
		scope := testdataScope{local: map[string][]ast.Expr{}, pkg: pkg}
		ast.Inspect(fd.Body, func(n ast.Node) bool {
			switch x := n.(type) {
			case *ast.AssignStmt:
				for i, lhs := range x.Lhs {
					id, ok := lhs.(*ast.Ident)
					if !ok || id.Name == "_" {
						continue
					}
					var v ast.Expr
					if len(x.Lhs) == len(x.Rhs) && (x.Tok == token.DEFINE || x.Tok == token.ASSIGN) {
						v = x.Rhs[i]
					}
					scope.local[id.Name] = append(scope.local[id.Name], v)
				}
			case *ast.ValueSpec:
				addValueSpec(scope.local, x)
			case *ast.RangeStmt:
				for _, e := range []ast.Expr{x.Key, x.Value} {
					if id, ok := e.(*ast.Ident); ok {
						scope.local[id.Name] = append(scope.local[id.Name], nil)
					}
				}
			}
			return true
		})
		var dirs []string
		ast.Inspect(fd.Body, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok || !isPkgCall(call, "os", "ReadDir") || len(call.Args) == 0 {
				return true
			}
			listed, ok := scope.resolve(call.Args[0], 0)
			if !ok {
				return true
			}
			listed = filepath.Join(dir, listed)
			if !slices.Contains(dirs, listed) {
				dirs = append(dirs, listed)
			}
			return true
		})
		for _, d := range dirs {
			out = append(out, testdataListing{dir: d, file: rel, fn: fd.Name.Name})
		}
	}
	return out
}

// resolve returns the string value of e when e is a string literal, a
// filepath.Join or path.Join of resolvable parts, or a name bound once to such
// a value (S1170). depth stops a name that is bound to itself.
func (s testdataScope) resolve(e ast.Expr, depth int) (string, bool) {
	if depth > 8 {
		return "", false
	}
	switch x := e.(type) {
	case *ast.BasicLit:
		if x.Kind != token.STRING {
			return "", false
		}
		v, err := strconv.Unquote(x.Value)
		return v, err == nil
	case *ast.Ident:
		bound := s.local[x.Name]
		if len(bound) == 0 {
			bound = s.pkg[x.Name]
		}
		if len(bound) != 1 || bound[0] == nil {
			return "", false
		}
		return s.resolve(bound[0], depth+1)
	case *ast.CallExpr:
		sel, ok := x.Fun.(*ast.SelectorExpr)
		if !ok || sel.Sel.Name != "Join" || len(x.Args) == 0 {
			return "", false
		}
		pkgID, ok := sel.X.(*ast.Ident)
		if !ok || (pkgID.Name != "filepath" && pkgID.Name != "path") {
			return "", false
		}
		parts := make([]string, 0, len(x.Args))
		for _, a := range x.Args {
			v, ok := s.resolve(a, depth+1)
			if !ok {
				return "", false
			}
			parts = append(parts, v)
		}
		if pkgID.Name == "path" {
			return path.Join(parts...), true
		}
		return filepath.Join(parts...), true
	}
	return "", false
}

// addValueSpec records the value each name of a const or var spec is bound to.
// A name gets nil when the spec does not give one value per name.
func addValueSpec(into map[string][]ast.Expr, spec *ast.ValueSpec) {
	for i, name := range spec.Names {
		if name.Name == "_" {
			continue
		}
		var v ast.Expr
		if len(spec.Values) == len(spec.Names) {
			v = spec.Values[i]
		}
		into[name.Name] = append(into[name.Name], v)
	}
}

// callsExecCommand reports whether f calls exec.Command or exec.CommandContext
// anywhere (S1170, adj 1288).
func callsExecCommand(f *ast.File) bool {
	found := false
	ast.Inspect(f, func(n ast.Node) bool {
		if call, ok := n.(*ast.CallExpr); ok && (isPkgCall(call, "exec", "Command") || isPkgCall(call, "exec", "CommandContext")) {
			found = true
		}
		return !found
	})
	return found
}

// isPkgCall reports whether call is pkg.fn(...), by the identifier's name.
func isPkgCall(call *ast.CallExpr, pkg, fn string) bool {
	sel, ok := call.Fun.(*ast.SelectorExpr)
	if !ok || sel.Sel.Name != fn {
		return false
	}
	id, ok := sel.X.(*ast.Ident)
	return ok && id.Name == pkg
}

// isTestName reports whether name is a Test function name as go test reads it:
// Test, or Test followed by a character that is not a lowercase letter.
func isTestName(name string) bool {
	rest, ok := strings.CutPrefix(name, "Test")
	if !ok {
		return false
	}
	r, _ := utf8.DecodeRuneInString(rest)
	return rest == "" || !unicode.IsLower(r)
}
