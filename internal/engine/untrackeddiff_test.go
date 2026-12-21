// SPDX-License-Identifier: GPL-3.0-or-later

package engine

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// untrackedDiffAllowlist names the engine functions that read a file-scoped
// merge-base diff without an untracked fallback. The key is file.go:function.
var untrackedDiffAllowlist = map[string]string{
	"staledocs.go:staleDocsSection": "reads only removed lines, which a new file lacks",
}

// unhandledFileDiffReads returns one "func:line" description for each
// merge-base file diff read in f that has no untracked fallback. A function
// with such a read is handled when it also calls clirun.ReadRegularFile.
func unhandledFileDiffReads(fset *token.FileSet, f *ast.File) []string {
	file := filepath.Base(fset.Position(f.Pos()).Filename)
	var out []string
	for _, decl := range f.Decls {
		fd, ok := decl.(*ast.FuncDecl)
		if !ok || fd.Body == nil {
			continue
		}
		if _, ok := untrackedDiffAllowlist[file+":"+fd.Name.Name]; ok {
			continue
		}
		var lines []int
		fallback := false
		ast.Inspect(fd.Body, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok {
				return true
			}
			if isMergeBaseFileDiffRead(call) {
				lines = append(lines, fset.Position(call.Pos()).Line)
			}
			if calleeName(call.Fun) == "ReadRegularFile" {
				fallback = true
			}
			return true
		})
		if fallback {
			continue
		}
		for _, line := range lines {
			out = append(out, fd.Name.Name+":"+strconv.Itoa(line))
		}
	}
	return out
}

// countFileDiffReads returns the number of merge-base file diff reads in f.
func countFileDiffReads(f *ast.File) int {
	n := 0
	ast.Inspect(f, func(node ast.Node) bool {
		if call, ok := node.(*ast.CallExpr); ok && isMergeBaseFileDiffRead(call) {
			n++
		}
		return true
	})
	return n
}

// isMergeBaseFileDiffRead reports whether call is a gitRead diff scoped to
// paths against a merge base: "diff", then a non-literal argument (the merge
// base), then the "--" pathspec separator. A whole-tree diff has no "--".
func isMergeBaseFileDiffRead(call *ast.CallExpr) bool {
	if calleeName(call.Fun) != "gitRead" {
		return false
	}
	diff, base := false, false
	for _, arg := range call.Args {
		value, isLit := literalArg(arg)
		if !isLit {
			if diff {
				base = true
			}
			continue
		}
		switch value {
		case "diff":
			diff = true
		case "--":
			return diff && base
		}
	}
	return false
}

// literalArg returns the value of a basic literal argument and whether arg is
// a literal at all. A string literal's value is unquoted.
func literalArg(arg ast.Expr) (string, bool) {
	lit, ok := arg.(*ast.BasicLit)
	if !ok {
		return "", false
	}
	value, err := strconv.Unquote(lit.Value)
	if err != nil {
		return lit.Value, true
	}
	return value, true
}

// calleeName returns the name of the function or method that fun names.
func calleeName(fun ast.Expr) string {
	switch fn := fun.(type) {
	case *ast.Ident:
		return fn.Name
	case *ast.SelectorExpr:
		return fn.Sel.Name
	}
	return ""
}

func checkUntrackedDiffSnippet(t *testing.T, src string) []string {
	t.Helper()
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, "snippet.go", src, parser.SkipObjectResolution)
	if err != nil {
		t.Fatalf("parse snippet: %v", err)
	}
	return unhandledFileDiffReads(fset, f)
}

func TestUntrackedDiffFlagsUnhandledRead(t *testing.T) {
	got := checkUntrackedDiffSnippet(t, `package p

func unhandled(e *E, mergeBase string) {
	out, _ := e.gitRead(ctx, dir, "diff", "-U0", mergeBase, "--", file)
	_ = out
}
`)
	if len(got) != 1 || got[0] != "unhandled:4" {
		t.Fatalf("findings = %q, want [\"unhandled:4\"]", got)
	}
}

// ork:passes-on-base
func TestUntrackedDiffAcceptsFallbackRead(t *testing.T) {
	got := checkUntrackedDiffSnippet(t, `package p

func handled(e *E, mergeBase string) {
	out, err := e.gitRead(ctx, dir, "diff", "-U0", mergeBase, "--", file)
	if err != nil {
		out = ""
	}
	b, _ := clirun.ReadRegularFile(file)
	_, _ = out, b
}
`)
	if len(got) != 0 {
		t.Fatalf("findings = %q, want none", got)
	}
}

// ork:passes-on-base
func TestUntrackedDiffIgnoresWholeTreeRead(t *testing.T) {
	got := checkUntrackedDiffSnippet(t, `package p

func wholeTree(e *E, change Change) {
	out, _ := e.gitRead(ctx, dir, "diff", "--no-color", "--unified=0", change.MergeBase)
	_ = out
}
`)
	if len(got) != 0 {
		t.Fatalf("findings = %q, want none", got)
	}
}

func TestEngineMergeBaseFileDiffsHandleUntracked(t *testing.T) {
	files, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	if len(files) == 0 {
		t.Fatal("no .go files found in the package directory")
	}
	scanned, reads := 0, 0
	for _, name := range files {
		if strings.HasSuffix(name, "_test.go") {
			continue
		}
		src, err := os.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		fset := token.NewFileSet()
		f, err := parser.ParseFile(fset, name, src, parser.SkipObjectResolution)
		if err != nil {
			t.Fatalf("parse %s: %v", name, err)
		}
		scanned++
		reads += countFileDiffReads(f)
		for _, finding := range unhandledFileDiffReads(fset, f) {
			t.Errorf("%s:%s: merge-base file diff read has no untracked fallback; add a clirun.ReadRegularFile fallback, or add the function to untrackedDiffAllowlist with a reason", name, finding)
		}
	}
	if scanned == 0 {
		t.Fatal("no engine files were scanned")
	}
	if reads == 0 {
		t.Fatal("no merge-base file diff reads were found; the scan does not match gitRead diff calls")
	}
	t.Logf("scanned %d files, %d merge-base file diff reads", scanned, reads)
}
