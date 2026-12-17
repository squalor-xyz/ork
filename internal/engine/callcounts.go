// SPDX-License-Identifier: GPL-3.0-or-later

package engine

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// callCountFindings lists the calls in unlisted test files, in the directories
// Files names, that count the calls to a git command which Implement names
// (S1158, adj 1282). A call counts when it is the argument of len, or when it
// is assigned to a name that the same function passes to len. Its subcommand is
// the first string literal after git, skipping -C and its argument. A spread
// call calls("git", x...) takes one subcommand from each row of a range over a
// composite literal x. Unparsable files are skipped.
func callCountFindings(root, raw string) []string {
	names := callCountImplementNames(ImplementBody(raw))
	if len(names) == 0 {
		return nil
	}
	listed, directories := goFilesScope(raw)
	var findings []string
	for _, dir := range directories {
		entries, err := os.ReadDir(filepath.Join(root, dir))
		if err != nil {
			continue
		}
		for _, entry := range entries {
			path := filepath.Join(dir, entry.Name())
			if entry.IsDir() || !strings.HasSuffix(path, "_test.go") || listed[path] {
				continue
			}
			data, err := os.ReadFile(filepath.Join(root, path))
			if err != nil {
				continue
			}
			fset := token.NewFileSet()
			file, err := parser.ParseFile(fset, filepath.Join(root, path), data, 0)
			if err != nil {
				continue
			}
			for _, decl := range file.Decls {
				fn, ok := decl.(*ast.FuncDecl)
				if !ok || fn.Body == nil {
					continue
				}
				findings = append(findings, callCountFuncFindings(path, fset, fn, names)...)
			}
		}
	}
	return findings
}

// callCountImplementNames gives the git subcommands that the backticked spans of
// Implement name. A span whose first word is git names its first word after
// git that is not a flag, skipping -C and -c with their values. Any other span
// names its first word.
func callCountImplementNames(implement string) map[string]bool {
	names := map[string]bool{}
	for _, span := range backticked.FindAllStringSubmatch(implement, -1) {
		fields := strings.Fields(span[1])
		if len(fields) == 0 {
			continue
		}
		name := fields[0]
		if name == "git" {
			name = ""
			for i := 1; i < len(fields); i++ {
				if fields[i] == "-C" || fields[i] == "-c" {
					i++
					continue
				}
				if strings.HasPrefix(fields[i], "-") {
					continue
				}
				name = fields[i]
				break
			}
		}
		if name != "" {
			names[name] = true
		}
	}
	return names
}

// callCountFuncFindings lists the counting calls in one function whose
// subcommands include a name that Implement names (S1158).
func callCountFuncFindings(path string, fset *token.FileSet, fn *ast.FuncDecl, names map[string]bool) []string {
	lenNames := map[string]bool{}
	counted := map[*ast.CallExpr]bool{}
	ast.Inspect(fn.Body, func(n ast.Node) bool {
		call, ok := n.(*ast.CallExpr)
		if !ok || !isCallCountIdent(call.Fun, "len") || len(call.Args) != 1 {
			return true
		}
		switch arg := call.Args[0].(type) {
		case *ast.CallExpr:
			counted[arg] = true
		case *ast.Ident:
			lenNames[arg.Name] = true
		}
		return true
	})
	ast.Inspect(fn.Body, func(n ast.Node) bool {
		assign, ok := n.(*ast.AssignStmt)
		if !ok || len(assign.Lhs) != len(assign.Rhs) {
			return true
		}
		for i, rhs := range assign.Rhs {
			call, isCall := rhs.(*ast.CallExpr)
			lhs, isIdent := assign.Lhs[i].(*ast.Ident)
			if isCall && isIdent && lenNames[lhs.Name] {
				counted[call] = true
			}
		}
		return true
	})
	// spread gives each spread call the subcommands of the rows of the range
	// whose value it passes (S1158). Ranges are visited outer first, so a
	// range inside another that reuses the name replaces the outer rows.
	spread := map[*ast.CallExpr][]string{}
	ast.Inspect(fn.Body, func(n ast.Node) bool {
		rs, ok := n.(*ast.RangeStmt)
		if !ok {
			return true
		}
		value, isIdent := rs.Value.(*ast.Ident)
		if !isIdent {
			return true
		}
		var subs []string
		if lit, isLit := rs.X.(*ast.CompositeLit); isLit {
			for _, elt := range lit.Elts {
				if row, ok := elt.(*ast.CompositeLit); ok {
					if sub := callCountSubcommand(row.Elts); sub != "" {
						subs = append(subs, sub)
					}
				}
			}
		}
		ast.Inspect(rs.Body, func(m ast.Node) bool {
			call, ok := m.(*ast.CallExpr)
			if ok && call.Ellipsis.IsValid() && len(call.Args) == 2 {
				if arg, isArg := call.Args[1].(*ast.Ident); isArg && arg.Name == value.Name {
					spread[call] = subs
				}
			}
			return true
		})
		return true
	})
	var findings []string
	ast.Inspect(fn.Body, func(n ast.Node) bool {
		call, ok := n.(*ast.CallExpr)
		if !ok || !counted[call] || !isCallCountGit(call) {
			return true
		}
		var subs []string
		if call.Ellipsis.IsValid() {
			subs = spread[call]
		} else if sub := callCountSubcommand(call.Args[1:]); sub != "" {
			subs = []string{sub}
		}
		var named []string
		for _, sub := range subs {
			if names[sub] && !slices.Contains(named, sub) {
				named = append(named, sub)
			}
		}
		if len(named) == 0 {
			return true
		}
		quoted := make([]string, len(named))
		for i, sub := range named {
			quoted[i] = "`git " + sub + "`"
		}
		findings = append(findings, fmt.Sprintf("- `%s:%d` (`%s`) counts calls to %s, which Implement names, so one more call to that command changes the count the test expects.", filepath.ToSlash(path), fset.Position(call.Pos()).Line, fn.Name.Name, strings.Join(quoted, ", ")))
		return true
	})
	return findings
}

// isCallCountGit reports whether call is calls("git", ...), a method or a plain
// function.
func isCallCountGit(call *ast.CallExpr) bool {
	if !isCallCountIdent(call.Fun, "calls") {
		if sel, ok := call.Fun.(*ast.SelectorExpr); !ok || sel.Sel.Name != "calls" {
			return false
		}
	}
	return len(call.Args) >= 1 && replySequenceString(call.Args[0]) == "git"
}

// isCallCountIdent reports whether expr is the plain identifier name.
func isCallCountIdent(expr ast.Expr, name string) bool {
	id, ok := expr.(*ast.Ident)
	return ok && id.Name == name
}

// callCountSubcommand gives the first string literal in elts, skipping -C and
// the element after it. It gives "" when there is none.
func callCountSubcommand(elts []ast.Expr) string {
	for i := 0; i < len(elts); i++ {
		s := replySequenceString(elts[i])
		if s == "-C" {
			i++
			continue
		}
		if s != "" {
			return s
		}
	}
	return ""
}

// callCountSection formats the advisory spec-check findings by slice id
// (S1158). An empty set produces no section.
func callCountSection(findings map[string][]string) *BriefSection {
	var ids []string
	for id, list := range findings {
		if len(list) > 0 {
			ids = append(ids, id)
		}
	}
	if len(ids) == 0 {
		return nil
	}
	slices.Sort(ids)
	var b strings.Builder
	for _, id := range ids {
		for _, finding := range findings[id] {
			b.WriteString("- " + id + ": " + strings.TrimPrefix(finding, "- ") + "\n")
		}
	}
	b.WriteString("\nThese tests count the calls to a git command that the slice's Implement names, so a slice that adds a call to that command changes the count and can turn the tests red. For each line above where the slice adds such a call, write a Finding: line after the slice's Ready: add the test file to Files and say in Implement how its expected count changes. This list is advisory.")
	return &BriefSection{Title: "Command call counts", Body: b.String()}
}
