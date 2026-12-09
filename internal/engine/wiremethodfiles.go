// SPDX-License-Identifier: GPL-3.0-or-later

package engine

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

// wireMethodName captures an optional package qualifier and the Method name
// (S1616, proposed). A qualified name is kept only for daemon.
var wireMethodName = regexp.MustCompile(`(?:\b([A-Za-z_][A-Za-z0-9_]*)\.)?\b(Method[A-Z][A-Za-z0-9]*)\b`)

// wireMethodFindings lists the Method identifiers that Implement names and
// internal/daemon does not declare, when Files lacks the file that holds the
// wire method list (S1605). It returns nil for a project without that file.
func wireMethodFindings(root, raw string) []string {
	const list = "internal/engine/citekeys.go"
	if info, err := os.Stat(filepath.Join(root, list)); err != nil || !info.Mode().IsRegular() {
		return nil
	}
	for _, line := range strings.Split(sliceChecklistSections(raw)["Files"], "\n") {
		if m := filesLine.FindStringSubmatch(line); m != nil && lineAnchor.ReplaceAllString(m[1], "") == list {
			return nil
		}
	}
	// S1616, proposed: a Method name qualified by a package other than daemon
	// (such as http.MethodGet) is not a daemon wire method.
	var names []string
	for _, m := range wireMethodName.FindAllStringSubmatch(ImplementBody(raw), -1) {
		if m[1] == "" || m[1] == "daemon" {
			names = append(names, m[2])
		}
	}
	if len(names) == 0 {
		return nil
	}
	slices.Sort(names)
	declared := daemonMethodConstants(filepath.Join(root, "internal/daemon"))
	var findings []string
	for _, name := range slices.Compact(names) {
		if !declared[name] {
			findings = append(findings, fmt.Sprintf("- `%s` is a new daemon Method constant; `TestWireMethodsMatchDaemonConstants` needs its value in `wireMethods` in `%s`, which Files does not list.", name, list))
		}
	}
	return findings
}

// daemonMethodConstants returns the Method* constant names declared in the
// non-test Go files directly in dir (S1605). A missing directory and a file
// that does not parse declare nothing.
func daemonMethodConstants(dir string) map[string]bool {
	declared := map[string]bool{}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return declared
	}
	fset := token.NewFileSet()
	for _, entry := range entries {
		name := entry.Name()
		if entry.IsDir() || !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
			continue
		}
		file, err := parser.ParseFile(fset, filepath.Join(dir, name), nil, 0)
		if err != nil {
			continue
		}
		for _, decl := range file.Decls {
			gen, ok := decl.(*ast.GenDecl)
			if !ok || gen.Tok != token.CONST {
				continue
			}
			for _, spec := range gen.Specs {
				for _, ident := range spec.(*ast.ValueSpec).Names {
					if strings.HasPrefix(ident.Name, "Method") {
						declared[ident.Name] = true
					}
				}
			}
		}
	}
	return declared
}

// wireMethodSection builds the advisory section in slice id order (S1605), or
// returns nil when no slice has a finding.
func wireMethodSection(findings map[string][]string) *BriefSection {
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
	b.WriteString("\nFor each line above, write a Finding: line after the slice's Ready: add `internal/engine/citekeys.go` to Files and an Implement step that adds the method's value to `wireMethods`. This list is advisory.")
	return &BriefSection{Title: "New daemon wire methods", Body: b.String()}
}
