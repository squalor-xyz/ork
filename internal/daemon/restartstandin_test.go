// SPDX-License-Identifier: GPL-3.0-or-later

package daemon

import (
	"go/ast"
	"go/parser"
	"go/token"
	"go/types"
	"os"
	"reflect"
	"strings"
	"testing"
)

// restartStandInSite is one hand-inserted run in a restarted daemon.
type restartStandInSite struct {
	Pos    token.Pos
	Func   string
	Daemon string
}

// restartStandIns returns the number of restarted daemons and one entry per
// hand-inserted run in a restarted daemon, in source order. A restart call is
// a call of the identifier New whose arguments hold, at any depth, a selector
// named cfg, or a call of a restart helper: a function or method in the scanned
// files whose first result is *Daemon and whose body holds a restart call. A
// restarted daemon is the first left-hand expression of an assignment whose
// right side is a restart call, compared by types.ExprString inside one
// top-level FuncDecl, so closures belong to that function. A site is a later
// assignment in the same function whose left side is V.runs.runs[...] or
// V.runs.runs[...].engine, where V is a restarted daemon. A call of
// recoverRuns does not excuse a site. The restart count leaves out assignments
// inside a restart helper. The scan does not see a restart made by New(cfg) or
// daemonOn, a helper that returns no daemon (restartSpecRig), or a run map
// reached through another variable.
func restartStandIns(fset *token.FileSet, files []*ast.File) (int, []restartStandInSite) {
	helpers := map[string]bool{}
	for changed := true; changed; {
		changed = false
		for _, file := range files {
			for _, decl := range file.Decls {
				fd, ok := decl.(*ast.FuncDecl)
				if !ok || fd.Body == nil || helpers[fd.Name.Name] || !firstResultIsDaemon(fd) {
					continue
				}
				if holdsRestartCall(fd.Body, helpers) {
					helpers[fd.Name.Name] = true
					changed = true
				}
			}
		}
	}
	count := 0
	var sites []restartStandInSite
	for _, file := range files {
		for _, decl := range file.Decls {
			fd, ok := decl.(*ast.FuncDecl)
			if !ok || fd.Body == nil {
				continue
			}
			restarted := map[string]bool{}
			// Helpers are keyed by name, shared by methods on different
			// receivers: only exclude assignments when this declaration
			// itself qualifies as a restart helper.
			isHelper := helpers[fd.Name.Name] && firstResultIsDaemon(fd) && holdsRestartCall(fd.Body, helpers)
			ast.Inspect(fd.Body, func(n ast.Node) bool {
				assign, ok := n.(*ast.AssignStmt)
				if !ok {
					return true
				}
				if len(assign.Lhs) > 0 && len(assign.Rhs) > 0 {
					for _, lhs := range assign.Lhs {
						if v, ok := standInDaemon(lhs); ok && restarted[v] {
							sites = append(sites, restartStandInSite{Pos: lhs.Pos(), Func: fd.Name.Name, Daemon: v})
						}
					}
					if isRestartCall(assign.Rhs[0], helpers) {
						restarted[types.ExprString(assign.Lhs[0])] = true
						if !isHelper {
							count++
						}
					}
				}
				return true
			})
		}
	}
	return count, sites
}

func firstResultIsDaemon(fd *ast.FuncDecl) bool {
	if fd.Type.Results == nil || len(fd.Type.Results.List) == 0 {
		return false
	}
	star, ok := fd.Type.Results.List[0].Type.(*ast.StarExpr)
	if !ok {
		return false
	}
	ident, ok := star.X.(*ast.Ident)
	return ok && ident.Name == "Daemon"
}

func holdsRestartCall(body *ast.BlockStmt, helpers map[string]bool) bool {
	found := false
	ast.Inspect(body, func(n ast.Node) bool {
		if call, ok := n.(*ast.CallExpr); ok && isRestartCall(call, helpers) {
			found = true
		}
		return true
	})
	return found
}

func isRestartCall(expr ast.Expr, helpers map[string]bool) bool {
	call, ok := expr.(*ast.CallExpr)
	if !ok {
		return false
	}
	if isNewRestartCall(call) {
		return true
	}
	switch fun := call.Fun.(type) {
	case *ast.Ident:
		return helpers[fun.Name]
	case *ast.SelectorExpr:
		return helpers[fun.Sel.Name]
	}
	return false
}

func isNewRestartCall(call *ast.CallExpr) bool {
	ident, ok := call.Fun.(*ast.Ident)
	if !ok || ident.Name != "New" {
		return false
	}
	for _, arg := range call.Args {
		if holdsCfgSelector(arg) {
			return true
		}
	}
	return false
}

func holdsCfgSelector(expr ast.Expr) bool {
	found := false
	ast.Inspect(expr, func(n ast.Node) bool {
		if sel, ok := n.(*ast.SelectorExpr); ok && sel.Sel.Name == "cfg" {
			found = true
		}
		return true
	})
	return found
}

// standInDaemon reports whether lhs is V.runs.runs[...] or
// V.runs.runs[...].engine, and if so returns V.
func standInDaemon(lhs ast.Expr) (string, bool) {
	target := lhs
	if sel, ok := target.(*ast.SelectorExpr); ok && sel.Sel.Name == "engine" {
		target = sel.X
	}
	index, ok := target.(*ast.IndexExpr)
	if !ok {
		return "", false
	}
	outer, ok := index.X.(*ast.SelectorExpr)
	if !ok || outer.Sel.Name != "runs" {
		return "", false
	}
	inner, ok := outer.X.(*ast.SelectorExpr)
	if !ok || inner.Sel.Name != "runs" {
		return "", false
	}
	return types.ExprString(inner.X), true
}

// TestRestartStandInsSeeHandInsertedRuns checks the restart stand-in scan
// against small Go sources parsed in memory.
// ork:passes-on-base
func TestRestartStandInsSeeHandInsertedRuns(t *testing.T) {
	cases := []struct {
		name     string
		src      string
		wantRest int
		want     []restartStandInSite
	}{
		{
			name: "insert into New d cfg daemon",
			src: `package daemon
func TestX(t *testing.T) {
	d2 := New(d.cfg)
	d2.runs.runs["r1"] = &managedRun{}
}`,
			wantRest: 1,
			want:     []restartStandInSite{{Func: "TestX", Daemon: "d2"}},
		},
		{
			name: "insert into New Config with d cfg Paths",
			src: `package daemon
func TestX(t *testing.T) {
	d2 := New(Config{Paths: d.cfg.Paths})
	d2.runs.runs["r1"] = &managedRun{}
}`,
			wantRest: 1,
			want:     []restartStandInSite{{Func: "TestX", Daemon: "d2"}},
		},
		{
			name: "insert after recoverRuns still flagged",
			src: `package daemon
func TestX(t *testing.T) {
	d2 := New(d.cfg)
	d2.recoverRuns(ctx)
	d2.runs.runs["r1"] = &managedRun{}
}`,
			wantRest: 1,
			want:     []restartStandInSite{{Func: "TestX", Daemon: "d2"}},
		},
		{
			name: "engine write on restarted daemon",
			src: `package daemon
func TestX(t *testing.T) {
	d2 := New(d.cfg)
	d2.runs.runs["r1"].engine = eng
}`,
			wantRest: 1,
			want:     []restartStandInSite{{Func: "TestX", Daemon: "d2"}},
		},
		{
			name: "rig d assignment",
			src: `package daemon
func TestX(t *testing.T) {
	rig.d = New(old.cfg)
	rig.d.runs.runs["r1"] = &managedRun{}
}`,
			wantRest: 1,
			want:     []restartStandInSite{{Func: "TestX", Daemon: "rig.d"}},
		},
		{
			name: "restart helper caller",
			src: `package daemon
func makeDaemon(d *Daemon) *Daemon {
	return New(d.cfg)
}
func (rig *recoverRig) restart(t *testing.T) (*Daemon, string) {
	return New(d.cfg), ""
}
func TestX(t *testing.T) {
	d2, proj := rig.restart(t)
	_ = proj
	d2.runs.runs["r1"] = &managedRun{}
}`,
			wantRest: 1,
			want:     []restartStandInSite{{Func: "TestX", Daemon: "d2"}},
		},
		{
			name: "New cfg is not a restart",
			src: `package daemon
func TestX(t *testing.T) {
	d := New(cfg)
	d.runs.runs["r1"] = &managedRun{}
}`,
			wantRest: 0,
			want:     nil,
		},
		{
			name: "insert into first daemon restart without insert into second",
			src: `package daemon
func TestX(t *testing.T) {
	d.runs.runs["r1"] = &managedRun{}
	d2 := New(d.cfg)
}`,
			wantRest: 1,
			want:     nil,
		},
		{
			name: "read only or busy write on loaded run",
			src: `package daemon
func TestX(t *testing.T) {
	d2 := New(d.cfg)
	_ = d2.runs.runs["r1"]
	d2.runs.runs["r1"].busy = true
}`,
			wantRest: 1,
			want:     nil,
		},
		{
			name: "insert inside restart helper body",
			src: `package daemon
func makeDaemon(d *Daemon) *Daemon {
	d2 := New(d.cfg)
	d2.runs.runs["r1"] = &managedRun{}
	return d2
}`,
			wantRest: 0,
			want:     []restartStandInSite{{Func: "makeDaemon", Daemon: "d2"}},
		},
		{
			name: "wrapped restart helper caller",
			src: `package daemon
func wrappedRestart(t *testing.T, d *Daemon) *Daemon {
	return restartAutoDaemon(t, d)
}
func restartAutoDaemon(t *testing.T, d *Daemon) *Daemon {
	return New(d.cfg)
}
func TestX(t *testing.T) {
	d2 := wrappedRestart(t, d)
	d2.runs.runs["r1"] = &managedRun{}
}`,
			wantRest: 1,
			want:     []restartStandInSite{{Func: "TestX", Daemon: "d2"}},
		},
		{
			name: "same assignment replaces daemon and targets old one",
			src: `package daemon
func TestX(t *testing.T) {
	d2 := New(cfg)
	d2, d2.runs.runs["r1"] = New(d2.cfg), &managedRun{}
}`,
			wantRest: 1,
			want:     nil,
		},
		{
			name: "same method name on another receiver is not a helper",
			src: `package daemon
type first struct{}
func (first) restart(d *Daemon) *Daemon {
	return New(d.cfg)
}
type second struct{}
func (second) restart(d *Daemon) {
	d2 := New(d.cfg)
	_ = d2
}`,
			wantRest: 1,
			want:     nil,
		},
		{
			name: "restart and insert in different functions",
			src: `package daemon
func TestA(t *testing.T) {
	d2 := New(d.cfg)
}
func TestB(t *testing.T) {
	d2.runs.runs["r1"] = &managedRun{}
}`,
			wantRest: 1,
			want:     nil,
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			fset := token.NewFileSet()
			file, err := parser.ParseFile(fset, "case_test.go", c.src, 0)
			if err != nil {
				t.Fatal(err)
			}
			gotRest, got := restartStandIns(fset, []*ast.File{file})
			if gotRest != c.wantRest {
				t.Errorf("restarted daemons = %d, want %d", gotRest, c.wantRest)
			}
			var summary []restartStandInSite
			for _, s := range got {
				summary = append(summary, restartStandInSite{Func: s.Func, Daemon: s.Daemon})
			}
			if !reflect.DeepEqual(summary, c.want) {
				t.Errorf("sites = %+v, want %+v", summary, c.want)
			}
		})
	}
}

// TestDaemonTestsRestartThroughRecoverRuns fails on each hand-inserted run in
// a restarted daemon in internal/daemon's tests, and on a scan that finds no
// restarted daemon at all.
// ork:passes-on-base
func TestDaemonTestsRestartThroughRecoverRuns(t *testing.T) {
	entries, err := os.ReadDir(".")
	if err != nil {
		t.Fatal(err)
	}
	fset := token.NewFileSet()
	var files []*ast.File
	for _, entry := range entries {
		name := entry.Name()
		if entry.IsDir() || !strings.HasSuffix(name, "_test.go") {
			continue
		}
		file, err := parser.ParseFile(fset, name, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		files = append(files, file)
	}
	count, sites := restartStandIns(fset, files)
	for _, site := range sites {
		pos := fset.Position(site.Pos)
		t.Errorf("%s:%d: %s inserts a run by hand into restarted daemon %s; load the runs with recoverRuns instead", pos.Filename, pos.Line, site.Func, site.Daemon)
	}
	if count == 0 {
		t.Fatal("no restarted daemon found in internal/daemon tests; the scan cannot pass empty")
	}
}
