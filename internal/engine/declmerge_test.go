// SPDX-License-Identifier: GPL-3.0-or-later

package engine

import (
	"bytes"
	"go/ast"
	"go/format"
	"go/parser"
	"go/token"
	"slices"
	"strconv"
	"strings"
	"testing"
)

func declText(t *testing.T, src []byte, key string) string {
	t.Helper()
	fs := token.NewFileSet()
	f, err := parser.ParseFile(fs, "x.go", src, 0)
	if err != nil {
		t.Fatal(err)
	}
	for _, d := range f.Decls {
		match := false
		switch d := d.(type) {
		case *ast.FuncDecl:
			name := d.Name.Name
			if d.Recv != nil {
				typ := d.Recv.List[0].Type
				if p, ok := typ.(*ast.StarExpr); ok {
					typ = p.X
				}
				switch x := typ.(type) {
				case *ast.IndexExpr:
					typ = x.X
				case *ast.IndexListExpr:
					typ = x.X
				}
				name = typ.(*ast.Ident).Name + "." + name
			}
			match = name == key
		case *ast.GenDecl:
			for _, spec := range d.Specs {
				switch s := spec.(type) {
				case *ast.TypeSpec:
					match = match || s.Name.Name == key
				case *ast.ValueSpec:
					for _, n := range s.Names {
						match = match || n.Name == key
					}
				}
			}
		}
		if match {
			return strings.Join(strings.Fields(string(src[fs.Position(d.Pos()).Offset:fs.Position(d.End()).Offset])), " ")
		}
	}
	return ""
}

func importPaths(t *testing.T, src []byte) []string {
	t.Helper()
	f, err := parser.ParseFile(token.NewFileSet(), "x.go", src, 0)
	if err != nil {
		t.Fatal(err)
	}
	paths := []string{}
	for _, spec := range f.Imports {
		p, err := strconv.Unquote(spec.Path.Value)
		if err != nil {
			t.Fatal(err)
		}
		paths = append(paths, p)
	}
	slices.Sort(paths)
	return paths
}

func checkMerge900(t *testing.T, merge func(string, []byte, []byte) ([]byte, []string, error), base, branch string, names []string, decls map[string]string, imports []string) []byte {
	t.Helper()
	out, gotNames, err := merge("x.go", []byte(base), []byte(branch))
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(gotNames, names) {
		t.Errorf("names = %q, want %q", gotNames, names)
	}
	if out == nil {
		t.Fatal("merge returned nil source")
	}
	formatted, err := format.Source(out)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(out, formatted) {
		t.Error("output is not gofmt formatted")
	}
	for key, want := range decls {
		if got := declText(t, out, key); got != want {
			t.Errorf("%s = %q, want %q", key, got, want)
		}
	}
	if got := importPaths(t, out); !slices.Equal(got, imports) {
		t.Errorf("imports = %q, want %q", got, imports)
	}
	return out
}

// apiKeptNames900 adapts apiKeptSource to checkMerge900, which compares the kept names.
func apiKeptNames900(file string, base, branch []byte) ([]byte, []string, error) {
	out, names, _, err := apiKeptSource(file, base, branch)
	return out, names, err
}

func TestAPIKeptSourceKeepsAChangedSignatureWithTheBaseBody(t *testing.T) {
	checkMerge900(t, apiKeptNames900, "package x\n\nfunc f(a int) int { return a }\n", "package x\n\nfunc f(a int, on bool) int {\n\tif on {\n\t\treturn a + 1\n\t}\n\treturn a\n}\n", []string{"f"}, map[string]string{"f": "func f(a int, on bool) int { return a }"}, nil)
}

func TestAPIKeptSourceAppendsNewDeclarationsAndTheirImports(t *testing.T) {
	_, _, newFuncs, err := apiKeptSource("x.go", []byte(apiBase900), []byte(apiBranch900))
	if err != nil || !slices.Equal(newFuncs, []string{"label"}) {
		t.Errorf("new functions = %q, %v; want [label]", newFuncs, err)
	}
	out := checkMerge900(t, apiKeptNames900, apiBase900, apiBranch900, []string{"prefix", "label"}, map[string]string{"Show": "func Show(n int) string { return fmt.Sprint(n) }", "prefix": "const prefix = \"n\"", "label": "func label(n int) string { return prefix + strings.Repeat(\"!\", n) }"}, []string{"fmt", "strings"})
	if !bytes.Contains(out, []byte("// label is new.")) {
		t.Error("new declaration lost doc comment")
	}
}

func TestAPIKeptSourceKeysMethodsByReceiver(t *testing.T) {
	checkMerge900(t, apiKeptNames900, "package x\n\ntype T struct{}\n\nfunc (t *T) m() int { return 1 }\n", "package x\n\ntype T struct{}\n\nfunc (t *T) m(k int) int { return k }\n\nfunc (t T) n() {}\n", []string{"T.m", "T.n"}, map[string]string{"T.m": "func (t *T) m(k int) int { return 1 }", "T.n": "func (t T) n() {}", "T": "type T struct{}"}, nil)
}

func TestAPIKeptSourceNothingToKeep(t *testing.T) {
	out, names, newFuncs, err := apiKeptSource("x.go", []byte("package x\nfunc f() int { return 1 }"), []byte("package x\nfunc f() int { return 2 }"))
	if out != nil || names != nil || newFuncs != nil || err != nil {
		t.Errorf("nothing to keep = %q, %q, %q, %v", out, names, newFuncs, err)
	}
}

func TestAPIKeptSourceDropsAnImportOnlyTheRevertedBodiesUsed(t *testing.T) {
	checkMerge900(t, apiKeptNames900, "package x\nfunc f() string { return \"base\" }", "package x\nimport \"strings\"\nfunc f() string { return strings.Repeat(\"x\", 2) }\nfunc extra() {}", []string{"extra"}, map[string]string{"f": "func f() string { return \"base\" }", "extra": "func extra() {}"}, nil)
}

func TestAPIKeptSourceNamesAVersionedImportByItsPackage(t *testing.T) {
	checkMerge900(t, apiKeptNames900, "package x\n", "package x\nimport \"charm.land/lipgloss/v2\"\nfunc style() lipgloss.Style { return lipgloss.NewStyle() }", []string{"style"}, map[string]string{"style": "func style() lipgloss.Style { return lipgloss.NewStyle() }"}, []string{"charm.land/lipgloss/v2"})
}

func TestAPIKeptSourceErrors(t *testing.T) {
	for _, tc := range []struct{ name, base, branch string }{
		{"base", "not go", "package x"}, {"branch", "package x", "not go"},
		{"implicit-const", "package x\nconst A = 0", "package x\nconst (\nA = iota\nB\n)"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if _, _, _, err := apiKeptSource("x.go", []byte(tc.base), []byte(tc.branch)); err == nil {
				t.Error("expected merge error")
			}
		})
	}
}

func TestFixtureRevertSourceRevertsChangedFixtures(t *testing.T) {
	checkMerge900(t, fixtureRevertSource, fixtureBase900, fixtureBranch900, []string{"names", "views"}, map[string]string{"names": "var names = []string{\"a\"}", "views": "func views() []string { return []string{\"a\"} }", "TestOld": "func TestOld(t *testing.T) { _ = render() }", "TestNew": "func TestNew(t *testing.T) { _ = render() }", "render": "func render() string { return \"b\" }"}, []string{"testing"})
}

func TestFixtureRevertSourceNothingToRevert(t *testing.T) {
	out, names, err := fixtureRevertSource("x.go", []byte("package x\nfunc TestOld(t *T) {}"), []byte("package x\nfunc TestOld(t *T) { f() }\nfunc f() {}\nfunc TestNew(t *T) {}"))
	if out != nil || names != nil || err != nil {
		t.Errorf("nothing to revert = %q, %q, %v", out, names, err)
	}
}

func TestFixtureRevertSourceFixesImports(t *testing.T) {
	checkMerge900(t, fixtureRevertSource, "package x\nimport \"fmt\"\nfunc views() string { return fmt.Sprint(1) }", "package x\nimport \"strings\"\nfunc views() string { return strings.Repeat(\"x\", 2) }", []string{"views"}, map[string]string{"views": "func views() string { return fmt.Sprint(1) }"}, []string{"fmt"})
}

func TestFixtureRevertSourceSkipsMultipleInitFunctions(t *testing.T) {
	base := "package x\nvar a, b int\nfunc init() { a = 1 }\nfunc init() { b = 1 }\n"
	branch := strings.Replace(base, "a = 1", "a = 2", 1)
	out, names, err := fixtureRevertSource("x_test.go", []byte(base), []byte(branch))
	if out != nil || names != nil || err != nil {
		t.Fatalf("init-only change = %q, %q, %v; want nil, nil, nil", out, names, err)
	}
}
