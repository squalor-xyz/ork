// SPDX-License-Identifier: GPL-3.0-or-later

package engine

import (
	"context"
	"errors"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/squalor-xyz/ork/internal/runrec"
)

// ocOthersLimit caps the other callers one row of the Other callers section lists.
const ocOthersLimit = 3

// ocKey names a top-level function by its directory, relative to the module
// root, and its name.
type ocKey struct {
	Dir  string
	Func string
}

// ocSite is one line of a file.
type ocSite struct {
	File string // relative to the worktree, with forward slashes
	Line int
}

// ocCall is one call in a file. Pkg is the package name as written, or "" for a
// call without one, which reaches a function of the file's own directory.
type ocCall struct {
	Line int
	Pkg  string
	Key  ocKey
}

// ocFile is one parsed non-test Go file of the module.
type ocFile struct {
	File  string
	Funcs []string // top-level functions, without methods
	Calls []ocCall
}

// ocRow is one qualified call in a changed file, with the unchanged callers of
// the function it calls.
type ocRow struct {
	File    string
	Line    int
	Pkg     string
	Key     ocKey
	Callers []ocSite
}

// ocSiteCmp orders sites by path, then line.
func ocSiteCmp(a, b ocSite) int {
	if c := strings.Compare(a.File, b.File); c != 0 {
		return c
	}
	return a.Line - b.Line
}

// ocParse parses one non-test Go file of the module. It lists the file's
// top-level functions and its calls: qualified calls of an imported package of
// the module, keyed by that package's directory, and unqualified calls, keyed by
// the file's own directory.
func ocParse(file string, src []byte, module string) (ocFile, error) {
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, file, src, parser.SkipObjectResolution)
	if err != nil {
		return ocFile{}, err
	}
	out := ocFile{File: file}
	for _, decl := range f.Decls {
		if fd, ok := decl.(*ast.FuncDecl); ok && fd.Recv == nil {
			out.Funcs = append(out.Funcs, fd.Name.Name)
		}
	}
	imports := map[string]string{} // package name -> directory relative to the module root
	for _, spec := range f.Imports {
		imp, err := strconv.Unquote(spec.Path.Value)
		if err != nil || (imp != module && !strings.HasPrefix(imp, module+"/")) {
			continue
		}
		name := path.Base(imp)
		if spec.Name != nil {
			name = spec.Name.Name
		}
		if name == "." || name == "_" {
			continue
		}
		imports[name] = path.Clean(strings.TrimPrefix(strings.TrimPrefix(imp, module), "/"))
	}
	ast.Inspect(f, func(n ast.Node) bool {
		call, ok := n.(*ast.CallExpr)
		if !ok {
			return true
		}
		line := fset.Position(call.Pos()).Line
		switch fun := call.Fun.(type) {
		case *ast.Ident:
			out.Calls = append(out.Calls, ocCall{Line: line, Key: ocKey{Dir: path.Dir(file), Func: fun.Name}})
		case *ast.SelectorExpr:
			if x, ok := fun.X.(*ast.Ident); ok {
				if dir, ok := imports[x.Name]; ok {
					out.Calls = append(out.Calls, ocCall{Line: line, Pkg: x.Name, Key: ocKey{Dir: dir, Func: fun.Sel.Name}})
				}
			}
		}
		return true
	})
	return out, nil
}

// otherCallerRows reads the module's non-test Go files: the changed ones from
// changed, and every other one found under the worktree. It returns one row for
// each qualified call in a changed file whose callee is a top-level function of
// another directory and has an unchanged caller, sorted by path then line. It
// also returns the paths it could not read or parse.
func otherCallerRows(worktree, module string, changed []string) ([]ocRow, []string) {
	var unread []string
	isChanged := map[string]bool{}
	var changedFiles []ocFile
	for _, p := range changed {
		if !strings.HasSuffix(p, ".go") || strings.HasSuffix(p, "_test.go") || isChanged[p] {
			continue
		}
		isChanged[p] = true
		if !filepath.IsLocal(p) {
			unread = append(unread, p)
			continue
		}
		src, err := os.ReadFile(filepath.Join(worktree, filepath.FromSlash(p)))
		if errors.Is(err, fs.ErrNotExist) {
			// Deleted: its lines are already in the diff.
			continue
		}
		if err != nil {
			unread = append(unread, p)
			continue
		}
		f, err := ocParse(p, src, module)
		if err != nil {
			unread = append(unread, p)
			continue
		}
		changedFiles = append(changedFiles, f)
	}

	var otherFiles []ocFile
	_ = filepath.WalkDir(worktree, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			unread = append(unread, ucsRel(worktree, p))
			if d != nil && d.IsDir() {
				return fs.SkipDir
			}
			return nil
		}
		if d.IsDir() {
			if p != worktree && (strings.HasPrefix(d.Name(), ".") || d.Name() == "testdata") {
				return fs.SkipDir
			}
			return nil
		}
		rel := ucsRel(worktree, p)
		if !d.Type().IsRegular() || !strings.HasSuffix(p, ".go") || strings.HasSuffix(p, "_test.go") || isChanged[rel] {
			return nil
		}
		src, err := os.ReadFile(p)
		if err != nil {
			unread = append(unread, rel)
			return nil
		}
		f, err := ocParse(rel, src, module)
		if err != nil {
			unread = append(unread, rel)
			return nil
		}
		otherFiles = append(otherFiles, f)
		return nil
	})

	decls := map[string]map[string]bool{} // directory -> top-level function names
	for _, files := range [][]ocFile{changedFiles, otherFiles} {
		for _, f := range files {
			dir := path.Dir(f.File)
			if decls[dir] == nil {
				decls[dir] = map[string]bool{}
			}
			for _, name := range f.Funcs {
				decls[dir][name] = true
			}
		}
	}
	callers := map[ocKey][]ocSite{}
	for _, f := range otherFiles {
		for _, c := range f.Calls {
			callers[c.Key] = append(callers[c.Key], ocSite{File: f.File, Line: c.Line})
		}
	}
	for key := range callers {
		slices.SortFunc(callers[key], ocSiteCmp)
	}

	var rows []ocRow
	for _, f := range changedFiles {
		dir := path.Dir(f.File)
		for _, c := range f.Calls {
			if c.Key.Dir == dir || !decls[c.Key.Dir][c.Key.Func] || len(callers[c.Key]) == 0 {
				continue
			}
			rows = append(rows, ocRow{File: f.File, Line: c.Line, Pkg: c.Pkg, Key: c.Key, Callers: callers[c.Key]})
		}
	}
	slices.SortFunc(rows, func(a, b ocRow) int {
		return ocSiteCmp(ocSite{a.File, a.Line}, ocSite{b.File, b.Line})
	})
	slices.Sort(unread)
	unread = slices.Compact(unread)
	return rows, unread
}

// ocRowText formats one row: the changed call, then up to ocOthersLimit other
// callers and a count of the rest.
func ocRowText(r ocRow) string {
	var sites []string
	for i, s := range r.Callers {
		if i == ocOthersLimit {
			break
		}
		sites = append(sites, fmt.Sprintf("`%s:%d`", s.File, s.Line))
	}
	list := strings.Join(sites, ", ")
	if more := len(r.Callers) - ocOthersLimit; more > 0 {
		list += fmt.Sprintf(", and %d more", more)
	}
	return fmt.Sprintf("- `%s:%d` calls `%s.%s`; also called from %s", r.File, r.Line, r.Pkg, r.Key.Func, list)
}

// otherCallersSection lists, for the reviewer, each package-qualified call in a
// changed Go file whose callee is a top-level function of another directory of
// the module and has an unchanged caller, so the reviewer can check whether
// those callers add handling the changed call skips (S1415, adj 1397). The list
// is advisory. An unreadable or unparsable unchanged file is named as an
// incomplete check. It returns nil when the branch diff cannot be read, when the
// module path is unknown, or when there is nothing to list.
func (e *Engine) otherCallersSection(ctx context.Context, rec runrec.Record, change branchChangeResult) *BriefSection {
	const title = "Other callers"
	if change.Err != nil {
		return nil
	}
	module := goModulePath(rec.Worktree)
	if module == "" {
		return nil
	}
	rows, unread := otherCallerRows(rec.Worktree, module, change.Paths)
	if len(rows) == 0 && len(unread) == 0 {
		return nil
	}

	var body strings.Builder
	if len(rows) > 0 {
		body.WriteString("These changed calls also have callers in unchanged files, so check whether those callers add handling around the callee, such as a post-processing rule, that the changed call skips; this list is advisory.\n\n")
		listed := rows
		if len(listed) > baseOverlayLimit {
			listed = listed[:baseOverlayLimit]
		}
		for _, r := range listed {
			body.WriteString(ocRowText(r) + "\n")
		}
		if leftOut := len(rows) - len(listed); leftOut > 0 {
			fmt.Fprintf(&body, "\n%d more calls left out (ork lists at most %d).\n", leftOut, baseOverlayLimit)
		}
	}
	if len(unread) > 0 {
		if body.Len() > 0 {
			body.WriteString("\n")
		}
		body.WriteString("Check incomplete: ork could not read " + ucsQuote(unread) + ". Trace the callers there yourself; this does not block the run.\n")
	}
	return &BriefSection{Title: title, Body: strings.TrimRight(body.String(), "\n")}
}
