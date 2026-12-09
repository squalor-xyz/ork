// SPDX-License-Identifier: GPL-3.0-or-later

package tui

import (
	"go/ast"
	"go/parser"
	"go/token"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

// TestTUIRenderRunPatternMatchesOneTest checks that only TestRenderTUIViews
// has a name that contains TestRenderTUIViews. The render command in the UI
// brief runs `-run TestRenderTUIViews` unanchored, so no other test name may
// contain that name (S929).
func TestTUIRenderRunPatternMatchesOneTest(t *testing.T) {
	const name = "TestRenderTUIViews"
	files, err := filepath.Glob("*_test.go")
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	fset := token.NewFileSet()
	for _, path := range files {
		f, err := parser.ParseFile(fset, path, nil, parser.SkipObjectResolution)
		if err != nil {
			t.Fatal(err)
		}
		for _, decl := range f.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if ok && fn.Recv == nil && strings.Contains(fn.Name.Name, name) {
				got = append(got, fn.Name.Name)
			}
		}
	}
	if want := []string{name}; !reflect.DeepEqual(got, want) {
		t.Fatalf("test funcs containing %s = %q, want %q", name, got, want)
	}
}
