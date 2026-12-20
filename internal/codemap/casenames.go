// SPDX-License-Identifier: GPL-3.0-or-later

package codemap

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"strings"
)

// CaseName is a name a spec spells with different letter case from its only
// definition in the worktree (S1248, adj 1327). Defined is the spelling the
// worktree defines, and Path is the Go file that defines it.
type CaseName struct {
	Name, Defined, Path string
}

// caseDef is one definition in a Go file, by its bare name and file path.
type caseDef struct {
	bare, path string
}

// CaseOnlyNames returns each name in names that no Go file under root spells
// exactly, but that a definition under root spells with other letter case
// (S1248, adj 1327). A name with no definition in any case is not returned.
// It returns nil, and reads no file, when names is empty. The files are the
// ones goFiles lists, so .worktrees, .scratch, vendor and testdata are skipped.
func CaseOnlyNames(root string, names []string) []CaseName {
	if len(names) == 0 {
		return nil
	}
	files, _, _ := goFiles(root, "", nil)
	exact := map[string]bool{}
	var defs []caseDef
	for _, f := range files {
		if ext(f.abs) != ".go" {
			continue
		}
		src, err := os.ReadFile(f.abs)
		if err != nil {
			continue
		}
		if file, _ := parser.ParseFile(token.NewFileSet(), f.abs, src, parser.SkipObjectResolution); file != nil {
			ast.Inspect(file, func(n ast.Node) bool {
				if id, ok := n.(*ast.Ident); ok {
					exact[id.Name] = true
				}
				return true
			})
		}
		items, _ := goDecls(f.abs, src)
		for _, it := range items {
			defs = append(defs, caseDef{bare: it.Bare, path: f.rel})
		}
		for _, it := range goValues(f.abs, src) {
			defs = append(defs, caseDef{bare: it.Bare, path: f.rel})
		}
	}
	var out []CaseName
	asked := map[string]bool{}
	for _, name := range names {
		if asked[name] || exact[name] {
			continue
		}
		asked[name] = true
		kept := map[caseDef]bool{}
		for _, d := range defs {
			if !strings.EqualFold(d.bare, name) || kept[d] {
				continue
			}
			kept[d] = true
			out = append(out, CaseName{Name: name, Defined: d.bare, Path: d.path})
		}
	}
	return out
}
