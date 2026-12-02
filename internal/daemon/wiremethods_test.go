// SPDX-License-Identifier: GPL-3.0-or-later

package daemon

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"strconv"
	"strings"
	"testing"

	"github.com/squalor-xyz/ork/internal/engine"
)

// TestWireMethodsMatchDaemonConstants keeps engine's wire method list in step
// with the Method* constants of this package (S838, adj 861).
func TestWireMethodsMatchDaemonConstants(t *testing.T) {
	entries, err := os.ReadDir(".")
	if err != nil {
		t.Fatal(err)
	}
	fset := token.NewFileSet()
	values := map[string]string{}
	for _, entry := range entries {
		name := entry.Name()
		if entry.IsDir() || !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
			continue
		}
		file, err := parser.ParseFile(fset, name, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		for _, decl := range file.Decls {
			gen, ok := decl.(*ast.GenDecl)
			if !ok || gen.Tok != token.CONST {
				continue
			}
			for _, spec := range gen.Specs {
				vs := spec.(*ast.ValueSpec)
				for i, ident := range vs.Names {
					if !strings.HasPrefix(ident.Name, "Method") || i >= len(vs.Values) {
						continue
					}
					lit, ok := vs.Values[i].(*ast.BasicLit)
					if !ok || lit.Kind != token.STRING {
						continue
					}
					value, err := strconv.Unquote(lit.Value)
					if err != nil {
						t.Fatal(err)
					}
					values[value] = ident.Name
				}
			}
		}
	}
	if len(values) == 0 {
		t.Fatal("no Method constants found")
	}
	for value, name := range values {
		if !engine.IsWireMethod(value) {
			t.Errorf("engine.IsWireMethod(%q) = false for daemon constant %s", value, name)
		}
	}
	if got, want := engine.WireMethodCount(), len(values); got != want {
		t.Errorf("engine lists %d wire methods, daemon declares %d distinct values", got, want)
	}
}
