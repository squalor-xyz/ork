// SPDX-License-Identifier: GPL-3.0-or-later

package daemon

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// mainGitSite is one "pull", "merge" or "checkout" string in daemon code, the
// git verb of a run in a main checkout (S1932).
type mainGitSite struct {
	Pos    token.Pos
	Func   string
	Verb   string
	Locked bool
}

// mainGitSites returns the git verb sites of file in source order. fset is the
// file set file was parsed with. A site is a string literal "pull", "merge" or
// "checkout" that is a direct argument of a call or a direct element of a
// composite literal. Its function is the top-level FuncDecl that holds it, so a
// closure belongs to that function; a site outside any FuncDecl is unlocked. A
// site is locked when that function calls Acquire, AcquireWait or TryAcquire on
// Landings. Every such site counts as a run in a main checkout: the check does
// not tell a main checkout from a worktree, and it does not check that the lock
// is taken before the git call.
func mainGitSites(fset *token.FileSet, file *ast.File) []mainGitSite {
	var sites []mainGitSite
	for _, decl := range file.Decls {
		fn := ""
		locked := false
		if fd, ok := decl.(*ast.FuncDecl); ok && fd.Body != nil {
			fn = fd.Name.Name
			locked = takesLandingLock(fd.Body)
		}
		ast.Inspect(decl, func(n ast.Node) bool {
			var args []ast.Expr
			switch n := n.(type) {
			case *ast.CallExpr:
				args = n.Args
			case *ast.CompositeLit:
				args = n.Elts
			}
			for _, arg := range args {
				if verb, ok := gitVerb(arg); ok {
					sites = append(sites, mainGitSite{Pos: arg.Pos(), Func: fn, Verb: verb, Locked: locked})
				}
			}
			return true
		})
	}
	return sites
}

// gitVerb reports the verb of a string literal "pull", "merge" or "checkout".
func gitVerb(e ast.Expr) (string, bool) {
	lit, ok := e.(*ast.BasicLit)
	if !ok || lit.Kind != token.STRING {
		return "", false
	}
	verb, err := strconv.Unquote(lit.Value)
	if err != nil {
		return "", false
	}
	switch verb {
	case "pull", "merge", "checkout":
		return verb, true
	}
	return "", false
}

// takesLandingLock reports whether body calls Acquire, AcquireWait or
// TryAcquire on Landings, a selector or identifier named Landings.
func takesLandingLock(body *ast.BlockStmt) bool {
	found := false
	ast.Inspect(body, func(n ast.Node) bool {
		call, ok := n.(*ast.CallExpr)
		if !ok {
			return !found
		}
		sel, ok := call.Fun.(*ast.SelectorExpr)
		if !ok {
			return !found
		}
		switch sel.Sel.Name {
		case "Acquire", "AcquireWait", "TryAcquire":
		default:
			return !found
		}
		switch recv := sel.X.(type) {
		case *ast.Ident:
			found = found || recv.Name == "Landings"
		case *ast.SelectorExpr:
			found = found || recv.Sel.Name == "Landings"
		}
		return !found
	})
	return found
}

// TestMainGitSitesSeeTheLandingLock pins which strings mainGitSites counts as
// git sites and which of them count as locked (S1932).
func TestMainGitSitesSeeTheLandingLock(t *testing.T) {
	type view struct {
		Func, Verb string
		Locked     bool
	}
	cases := []struct {
		name string
		body string
		want []view
	}{
		{
			name: "pull in an args literal, no lock",
			body: `func run() { _ = []string{"-C", dir, "pull", "--ff-only"} }`,
			want: []view{{"run", "pull", false}},
		},
		{
			name: "merge and checkout as call arguments, no lock",
			body: `func sync() { runGit("merge"); runGit("checkout", "-q") }`,
			want: []view{{"sync", "merge", false}, {"sync", "checkout", false}},
		},
		{
			name: "each landing lock, git call in a closure",
			body: `func tryLock() { if _, ok := Landings.TryAcquire(p); ok { runGit("pull") } }
func acquireLock() { release, err := Landings.Acquire(ctx, p); _, _ = release, err; runGit("pull") }
func waitLock() { _, _, _ = Landings.AcquireWait(ctx, p, nil); func() { runGit("pull") }() }`,
			want: []view{{"tryLock", "pull", true}, {"acquireLock", "pull", true}, {"waitLock", "pull", true}},
		},
		{
			name: "vendor lock does not count",
			body: `func vendor() { if _, ok := Vendors.TryAcquire("claude"); ok { runGit("pull") } }`,
			want: []view{{"vendor", "pull", false}},
		},
		{
			name: "lock in another function does not count",
			body: `func locks() { Landings.TryAcquire(p) }
func pulls() { runGit("pull") }`,
			want: []view{{"pulls", "pull", false}},
		},
		{
			name: "merge-base, push and a comparison are not sites",
			body: `func names(verb string) bool { runGit("merge-base", "a", "b"); runGit("push"); return verb == "pull" }`,
			want: nil,
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			fset := token.NewFileSet()
			file, err := parser.ParseFile(fset, "x.go", "package daemon\n\n"+c.body+"\n", 0)
			if err != nil {
				t.Fatal(err)
			}
			var got []view
			for _, site := range mainGitSites(fset, file) {
				got = append(got, view{site.Func, site.Verb, site.Locked})
			}
			if !slices.Equal(got, c.want) {
				t.Errorf("sites = %+v, want %+v", got, c.want)
			}
		})
	}
}

// TestDaemonGitPullMergeCheckoutHoldsTheLandingLock fails on each git pull,
// merge or checkout in internal/daemon whose function does not take the landing
// lock, and on a scan that finds no such site (S1932).
// ork:passes-on-base
func TestDaemonGitPullMergeCheckoutHoldsTheLandingLock(t *testing.T) {
	entries, err := os.ReadDir(".")
	if err != nil {
		t.Fatal(err)
	}
	fset := token.NewFileSet()
	total := 0
	for _, entry := range entries {
		name := entry.Name()
		if entry.IsDir() || !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
			continue
		}
		file, err := parser.ParseFile(fset, name, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		for _, site := range mainGitSites(fset, file) {
			total++
			if !site.Locked {
				pos := fset.Position(site.Pos)
				t.Errorf("%s:%d: %s runs git %s without Landings.Acquire or TryAcquire; take the landing lock first", pos.Filename, pos.Line, site.Func, site.Verb)
			}
		}
	}
	if total == 0 {
		t.Fatal("no git pull, merge or checkout site found in internal/daemon; the scan cannot pass empty")
	}
}
