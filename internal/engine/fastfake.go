// SPDX-License-Identifier: GPL-3.0-or-later

package engine

import (
	"context"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/squalor-xyz/ork/internal/clirun"
	"github.com/squalor-xyz/ork/internal/runrec"
)

// baseOverlayFastFakeIntro opens the block of added tests that passed very
// fast while they launch a fake subprocess (S1270, adj 978).
const baseOverlayFastFakeIntro = "Fast tests that launch a fake process: ork ran each test below with go test -v on the worktree. It passed in under 5 ms although it starts a fake subprocess, which can mean the assertions never reached the fake. Read the test and confirm it checks the fake's output or its exit, then rerun the command if in doubt."

// fastFakeCap caps the go test -v runs of one section (S1270, adj 978;
// *proposed*).
const fastFakeCap = 5

// fastFakeHelperJoin separates the marker from the helper that holds it.
const fastFakeHelperJoin = " in helper "

// launchesFakeProcess reports whether the test named test in file starts a
// subprocess: its body calls exec.Command, exec.CommandContext or
// os.StartProcess (the selector is read as the file imports the package), or
// holds a string literal that starts with "#!/" (a fake script). When the body
// has none, it looks once in each function of the file that the body calls by
// plain name and returns "MARKER in helper NAME"; it goes no deeper (S1270,
// adj 978; *proposed*: one level covers the S1218 helper). source is the text
// file was parsed from; the scan reads only the tree.
func launchesFakeProcess(file *ast.File, source []byte, test string) (marker string, ok bool) {
	funcs := make(map[string]*ast.FuncDecl)
	for _, decl := range file.Decls {
		if fn, isFn := decl.(*ast.FuncDecl); isFn && fn.Recv == nil && fn.Body != nil {
			funcs[fn.Name.Name] = fn
		}
	}
	fn := funcs[test]
	if fn == nil {
		return "", false
	}
	names := importNames(file)
	if marker, ok := fakeMarker(fn.Body, names); ok {
		return marker, true
	}
	seen := map[string]bool{test: true}
	var found string
	var inHelper bool
	ast.Inspect(fn.Body, func(n ast.Node) bool {
		if inHelper {
			return false
		}
		call, isCall := n.(*ast.CallExpr)
		if !isCall {
			return true
		}
		id, isIdent := call.Fun.(*ast.Ident)
		if !isIdent || seen[id.Name] {
			return true
		}
		seen[id.Name] = true
		helper := funcs[id.Name]
		if helper == nil {
			return true
		}
		if m, hit := fakeMarker(helper.Body, names); hit {
			found, inHelper = m+fastFakeHelperJoin+id.Name, true
		}
		return true
	})
	return found, inHelper
}

// importNames maps the import path of os/exec and os to the name the file
// uses for it, or "" when the file does not import it (or blanks it).
func importNames(file *ast.File) map[string]string {
	names := map[string]string{}
	for _, spec := range file.Imports {
		p, err := strconv.Unquote(spec.Path.Value)
		if err != nil || (p != "os/exec" && p != "os") {
			continue
		}
		name := path.Base(p)
		if spec.Name != nil {
			name = spec.Name.Name
		}
		if name != "_" && name != "." {
			names[p] = name
		}
	}
	return names
}

// fakeMarker finds the first start of a subprocess in body, in source order.
func fakeMarker(body *ast.BlockStmt, names map[string]string) (marker string, ok bool) {
	ast.Inspect(body, func(n ast.Node) bool {
		if ok {
			return false
		}
		switch n := n.(type) {
		case *ast.CallExpr:
			sel, isSel := n.Fun.(*ast.SelectorExpr)
			if !isSel {
				return true
			}
			id, isIdent := sel.X.(*ast.Ident)
			if !isIdent {
				return true
			}
			switch {
			case names["os/exec"] == id.Name && (sel.Sel.Name == "Command" || sel.Sel.Name == "CommandContext"),
				names["os"] == id.Name && sel.Sel.Name == "StartProcess":
				marker, ok = id.Name+"."+sel.Sel.Name, true
			}
		case *ast.BasicLit:
			if n.Kind == token.STRING {
				if s, err := strconv.Unquote(n.Value); err == nil && strings.HasPrefix(s, "#!/") {
					marker, ok = "#!/", true
				}
			}
		}
		return !ok
	})
	return marker, ok
}

// fastPassLine returns the "--- PASS: TEST (0.00s)" line of go test -v output.
// go test prints times in hundredths of a second, so (0.00s), under 5 ms, is
// the fastest it can show (S1270, adj 978; *proposed* threshold). A skip, a
// failure, a slower pass, a subtest line or another test gives false.
func fastPassLine(output, test string) (string, bool) {
	want := "--- PASS: " + test + " (0.00s)"
	for _, line := range strings.Split(output, "\n") {
		if line = strings.TrimSpace(line); line == want {
			return line, true
		}
	}
	return "", false
}

// fastFakeLines lists the tests the slice added to the changed test files that
// launch a fake subprocess and passed in (0.00s) under go test -v on the
// worktree as it is, in file and source order, at most fastFakeCap runs per
// call, each with the two-minute overlay test timeout (S1270, adj 978). A run
// that errors, times out or passes slower adds nothing: the lines are advisory.
func (e *Engine) fastFakeLines(ctx context.Context, rec runrec.Record, testFiles []string, added func(string) map[string]bool) []string {
	var lines []string
	runs := 0
	for _, f := range testFiles {
		if !filepath.IsLocal(f) || runs >= fastFakeCap {
			continue
		}
		wanted := added(f)
		if len(wanted) == 0 {
			continue
		}
		source, err := os.ReadFile(filepath.Join(rec.Worktree, filepath.FromSlash(f)))
		if err != nil {
			continue
		}
		parsed, err := parser.ParseFile(token.NewFileSet(), f, source, 0)
		if err != nil {
			continue
		}
		for _, decl := range parsed.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if !ok || !isRunTest(fn) || !wanted[fn.Name.Name] {
				continue
			}
			name := fn.Name.Name
			marker, launches := launchesFakeProcess(parsed, source, name)
			if !launches {
				continue
			}
			if runs >= fastFakeCap || ctx.Err() != nil {
				return lines
			}
			runs++
			pkg := packageArg(f)
			result, err := clirun.Run(ctx, clirun.Call{
				Bin: e.d.goBin(), Args: []string{"-C", rec.Worktree, "test", "-v", "-count=1", "-run", "^" + name + "$", pkg},
				Timeout: baseOverlayTestTimeout,
			})
			if err != nil {
				continue
			}
			pass, fast := fastPassLine(string(result.Stdout), name)
			if !fast {
				continue
			}
			text := "`" + marker + "`"
			if head, helper, found := strings.Cut(marker, fastFakeHelperJoin); found {
				text = "`" + head + "`" + fastFakeHelperJoin + "`" + helper + "`"
			}
			lines = append(lines, fmt.Sprintf("- `%s` (`%s`): `%s` while it launches a fake process (%s). Rerun: `go -C %s test -v -count=1 -run %s %s`", name, f, pass, text, ShellWord(rec.Worktree), ShellWord("^"+name+"$"), ShellWord(pkg)))
		}
	}
	return lines
}
