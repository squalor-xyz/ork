// SPDX-License-Identifier: GPL-3.0-or-later

package engine

import (
	"context"
	"go/ast"
	"go/parser"
	"go/token"
	"maps"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/squalor-xyz/ork/internal/clirun"
	"github.com/squalor-xyz/ork/internal/runrec"
)

// tuiRenderViewsTestPath is the file whose renderViews hold the TUI fixtures.
const tuiRenderViewsTestPath = "internal/tui/render_views_test.go"

// uiTUIFixturesTitle titles the UI round's section that flags output strings a
// changed TUI source adds and no TUI fixture shows (S1398, adj 1392).
const uiTUIFixturesTitle = "TUI render fixtures for the changed output"

// tuiChange is what the slice's diff adds to internal/tui (S1398, adj 1392): the
// output fragments added to each changed non-test Go source
// under internal/tui, and whether it changes render_views_test.go. The zero value
// is a diff that could not be read.
type tuiChange struct {
	Added              map[string][]string
	RenderViewsChanged bool
}

// tuiFixtureNames returns the names of the `{name: ...}` rows that renderViews in
// the worktree's tuiRenderViewsTestPath returns, in order (S1398). A
// row of another table in the file is not returned. It returns nil when the file
// cannot be read or parsed, or has no renderViews function that returns a
// composite literal.
func tuiFixtureNames(worktree string) []string {
	b, err := clirun.ReadRegularFile(filepath.Join(worktree, filepath.FromSlash(tuiRenderViewsTestPath)))
	if err != nil {
		return nil
	}
	file, err := parser.ParseFile(token.NewFileSet(), tuiRenderViewsTestPath, b, 0)
	if err != nil {
		return nil
	}
	for _, decl := range file.Decls {
		fn, ok := decl.(*ast.FuncDecl)
		if !ok || fn.Recv != nil || fn.Name.Name != "renderViews" || fn.Body == nil {
			continue
		}
		for _, stmt := range fn.Body.List {
			ret, ok := stmt.(*ast.ReturnStmt)
			if !ok || len(ret.Results) != 1 {
				continue
			}
			lit, ok := ret.Results[0].(*ast.CompositeLit)
			if !ok {
				return nil
			}
			return fixtureRowNames(lit)
		}
		return nil
	}
	return nil
}

// fixtureRowNames returns the string value of the name key of each composite
// literal in table, in order.
func fixtureRowNames(table *ast.CompositeLit) []string {
	var names []string
	for _, elt := range table.Elts {
		row, ok := elt.(*ast.CompositeLit)
		if !ok {
			continue
		}
		for _, field := range row.Elts {
			kv, ok := field.(*ast.KeyValueExpr)
			if !ok {
				continue
			}
			if key, ok := kv.Key.(*ast.Ident); !ok || key.Name != "name" {
				continue
			}
			if name, ok := stringLit(kv.Value); ok {
				names = append(names, name)
			}
			break
		}
	}
	return names
}

// tuiChangeFor reads what the slice's diff adds to the changed non-test Go
// sources under internal/tui, and whether it changes render_views_test.go
// (S1398, adj 1392). paths are the changed paths of the branch from
// mergeBase. A diff that cannot be read gives the zero tuiChange.
func (e *Engine) tuiChangeFor(ctx context.Context, rec runrec.Record, mergeBase string, paths []string) tuiChange {
	var change tuiChange
	for _, path := range paths {
		if !strings.HasPrefix(path, "internal/tui/") || strings.HasPrefix(path, "internal/tui/testdata/") ||
			!strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			continue
		}
		diff, err := e.gitRead(ctx, rec.Worktree, "diff", "-U0", "--no-renames", "--no-relative", mergeBase, "--", path)
		if err != nil {
			return tuiChange{}
		}
		if strings.TrimSpace(diff) == "" {
			// An untracked new file has no diff: every line of it is added.
			b, err := clirun.ReadRegularFile(filepath.Join(rec.Worktree, filepath.FromSlash(path)))
			if err != nil {
				return tuiChange{}
			}
			diff = allLinesAdded(string(b))
		}
		if fragments := addedOutputFragments(diff); len(fragments) > 0 {
			if change.Added == nil {
				change.Added = map[string][]string{}
			}
			change.Added[path] = fragments
		}
	}
	change.RenderViewsChanged = slices.Contains(paths, tuiRenderViewsTestPath)
	return change
}

// tuiFixturesSection is the UI round's section that flags the output strings a
// changed internal/tui source adds when the slice does not change
// render_views_test.go, so no fixture is known to show them (S1398, adj 1392).
// It returns nil when render_views_test.go changed or no output
// string was added. The flag is advisory, as the CLI section is (S737).
func tuiFixturesSection(change tuiChange, fixtures []string) *BriefSection {
	if change.RenderViewsChanged || len(change.Added) == 0 {
		return nil
	}
	var b strings.Builder
	b.WriteString("The diff adds these output strings to the changed `internal/tui` source:\n")
	for _, path := range slices.Sorted(maps.Keys(change.Added)) {
		quoted := make([]string, len(change.Added[path]))
		for i, f := range change.Added[path] {
			quoted[i] = strconv.Quote(f)
		}
		b.WriteString("\n- `" + path + "`: " + strings.Join(quoted, ", "))
	}
	existing := "none could be read"
	if len(fixtures) > 0 {
		existing = strings.Join(fixtures, ",")
	}
	b.WriteString("\n\nThe diff leaves `" + tuiRenderViewsTestPath + "` unchanged, so no fixture is known to show these strings. The fixtures that exist are: " + existing + ".\n\n")
	b.WriteString("The pass renders the existing fixtures with `-render-fixture NAME[,NAME...]`, searches each text for each string, and names each string no render shows in its report as a [later] finding. It writes no render for it.")
	return &BriefSection{Title: uiTUIFixturesTitle, Body: b.String()}
}
