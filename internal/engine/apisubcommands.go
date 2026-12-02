// SPDX-License-Identifier: GPL-3.0-or-later

package engine

import (
	"context"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/squalor-xyz/ork/internal/runrec"
)

// apiSourcePath is the file whose apiSubcommands variable lists the `ork api`
// subcommands (S852).
const apiSourcePath = "internal/cli/api.go"

// apiSubcommandsIn returns the string elements of the top-level variable
// apiSubcommands in Go source src. It reports false when src does not parse or
// holds no such variable with a composite literal value.
func apiSubcommandsIn(src []byte) ([]string, bool) {
	file, err := parser.ParseFile(token.NewFileSet(), "api.go", src, 0)
	if err != nil {
		return nil, false
	}
	for _, decl := range file.Decls {
		gen, ok := decl.(*ast.GenDecl)
		if !ok || gen.Tok != token.VAR {
			continue
		}
		for _, spec := range gen.Specs {
			value, ok := spec.(*ast.ValueSpec)
			if !ok {
				continue
			}
			for i, name := range value.Names {
				if name.Name != "apiSubcommands" || i >= len(value.Values) {
					continue
				}
				lit, ok := value.Values[i].(*ast.CompositeLit)
				if !ok {
					continue
				}
				names := []string{}
				for _, elt := range lit.Elts {
					basic, ok := elt.(*ast.BasicLit)
					if !ok || basic.Kind != token.STRING {
						continue
					}
					if s, err := strconv.Unquote(basic.Value); err == nil {
						names = append(names, s)
					}
				}
				return names, true
			}
		}
	}
	return nil, false
}

// newAPISubcommandsSection names, for the reviewer and the UI pass, each `ork
// api` subcommand this branch adds to apiSubcommands (S852). Every role runs
// the ork on PATH, which was built from main, so it lacks them until the slice
// lands. The section is advisory: a failed read omits it and never pauses the
// run. It returns nil when the branch adds no subcommand.
func (e *Engine) newAPISubcommandsSection(ctx context.Context, rec runrec.Record, change branchChangeResult) *BriefSection {
	if change.Err != nil || change.MergeBase == "" || !slices.Contains(change.Paths, apiSourcePath) {
		return nil
	}
	work, err := os.ReadFile(filepath.Join(rec.Worktree, filepath.FromSlash(apiSourcePath)))
	if err != nil {
		return nil
	}
	base, err := e.gitRead(ctx, rec.Worktree, "show", change.MergeBase+":"+apiSourcePath)
	if err != nil {
		return nil
	}
	have, ok := apiSubcommandsIn(work)
	if !ok {
		return nil
	}
	before, ok := apiSubcommandsIn([]byte(base))
	if !ok {
		return nil
	}
	var added []string
	for _, name := range have {
		if !slices.Contains(before, name) {
			added = append(added, "`ork api "+name+"`")
		}
	}
	if len(added) == 0 {
		return nil
	}
	return &BriefSection{Title: "New ork api subcommands", Body: "This branch adds " + strings.Join(added, ", ") +
		". The ork on PATH was built from main before this branch and answers unknown api subcommand for them. " +
		"Do not run them; judge them from their code and tests, which ork's round checks run. " +
		"This check is advisory and does not block the run."}
}
