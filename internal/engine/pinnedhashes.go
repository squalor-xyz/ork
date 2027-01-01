// SPDX-License-Identifier: GPL-3.0-or-later

package engine

import (
	"errors"
	"fmt"
	"go/ast"
	"go/build"
	"go/parser"
	"go/token"
	"go/types"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

var pinnedHashLiteral = regexp.MustCompile(`^[0-9a-f]{64}$`)

// pinnedHashTestFindings lists tests that pin output from a changed Files
// path (S1073), or a brief that can embed a role prompt named in Files
// (S1870). Findings keep Files, test file and test declaration order;
// each test is listed once, unless the slice already names it. A call counts
// only when it resolves, by receiver type and package, to a function or
// method the changed file declares (S1569).
func pinnedHashTestFindings(root, raw string) []string {
	var findings []string
	seen := map[string]bool{}
	for _, line := range strings.Split(sliceChecklistSections(raw)["Files"], "\n") {
		m := filesLine.FindStringSubmatch(line)
		if m == nil {
			continue
		}
		path := lineAnchor.ReplaceAllString(m[1], "")
		note := strings.ToLower(m[2])
		if !filepath.IsLocal(path) || strings.Contains(note, "read only") || strings.Contains(note, "reuse") {
			continue
		}
		if strings.HasSuffix(path, ".go") && !strings.HasSuffix(path, "_test.go") {
			for _, f := range pinnedHashFindingsForFile(root, path, raw, seen, "") {
				findings = append(findings, f)
			}
			continue
		}
		if strings.HasSuffix(path, ".md") && filepath.Dir(filepath.ToSlash(path)) == "internal/roles/prompts" && filepath.Base(path) != "local-system.md" {
			if info, err := os.Stat(filepath.Join(root, filepath.FromSlash(path))); err != nil || !info.Mode().IsRegular() {
				continue
			}
			for _, f := range pinnedHashFindingsForFile(root, "internal/engine/brief.go", raw, seen, filepath.ToSlash(path)) {
				findings = append(findings, f)
			}
		}
	}
	return findings
}

type pinnedHashParsed struct {
	path string
	file *ast.File
}

func pinnedHashFindingsForFile(root, path, raw string, seen map[string]bool, prompt string) []string {
	fset := token.NewFileSet()
	changedPath := filepath.Join(root, path)
	changed, err := parser.ParseFile(fset, changedPath, nil, 0)
	if err != nil {
		return nil
	}
	dir := filepath.Dir(changedPath)
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	var names []string
	for _, e := range entries {
		if !e.IsDir() && strings.HasSuffix(e.Name(), ".go") {
			names = append(names, e.Name())
		}
	}
	slices.Sort(names)
	parsed := []pinnedHashParsed{{path: changedPath, file: changed}}
	for _, name := range names {
		if name == filepath.Base(changedPath) {
			continue
		}
		ok, merr := build.Default.MatchFile(dir, name)
		if !ok || merr != nil {
			continue
		}
		p := filepath.Join(dir, name)
		f, err := parser.ParseFile(fset, p, nil, 0)
		if err != nil {
			continue
		}
		parsed = append(parsed, pinnedHashParsed{path: p, file: f})
	}
	declared := map[token.Pos]bool{}
	for _, decl := range changed.Decls {
		if fn, ok := decl.(*ast.FuncDecl); ok && (prompt == "" || (fn.Recv == nil && fn.Name.Name == "BuildBrief")) {
			declared[fn.Name.Pos()] = true
		}
	}
	pkgName := changed.Name.Name
	var unit1, unit2 []*ast.File
	for _, p := range parsed {
		switch {
		case !strings.HasSuffix(p.path, "_test.go"):
			unit1 = append(unit1, p.file)
		case p.file.Name.Name == pkgName:
			unit1 = append(unit1, p.file)
		case p.file.Name.Name == pkgName+"_test":
			unit2 = append(unit2, p.file)
		}
	}
	info := &types.Info{Uses: map[*ast.Ident]types.Object{}}
	cfg := &types.Config{Error: func(error) {}, FakeImportC: true, DisableUnusedImportCheck: true, Importer: pinnedHashFailImporter{}}
	first, _ := cfg.Check(pkgName, fset, unit1, info)
	if len(unit2) > 0 {
		if impPath := pinnedHashImportPath(root, dir); impPath != "" {
			cfg.Importer = pinnedHashImporter{path: impPath, pkg: first}
		} else {
			cfg.Importer = pinnedHashFailImporter{}
		}
		cfg.Check(pkgName+"_test", fset, unit2, info)
	}
	var findings []string
	testPaths := []string{}
	for _, p := range parsed {
		if strings.HasSuffix(p.path, "_test.go") {
			testPaths = append(testPaths, p.path)
		}
	}
	slices.Sort(testPaths)
	byPath := map[string]*ast.File{}
	for _, p := range parsed {
		byPath[p.path] = p.file
	}
	for _, testPath := range testPaths {
		file := byPath[testPath]
		for _, decl := range file.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if !ok || !strings.HasPrefix(fn.Name.Name, "Test") || strings.Contains(raw, fn.Name.Name) || fn.Body == nil {
				continue
			}
			key := testPath + ":" + fn.Name.Name
			if seen[key] {
				continue
			}
			hash := false
			matched := map[string]bool{}
			ast.Inspect(fn.Body, func(node ast.Node) bool {
				switch n := node.(type) {
				case *ast.BasicLit:
					if n.Kind == token.STRING {
						value, err := strconv.Unquote(n.Value)
						hash = hash || (err == nil && pinnedHashLiteral.MatchString(value))
					}
				case *ast.CallExpr:
					var id *ast.Ident
					switch call := n.Fun.(type) {
					case *ast.Ident:
						id = call
					case *ast.SelectorExpr:
						id = call.Sel
					}
					if id == nil {
						return true
					}
					fnObj, ok := info.Uses[id].(*types.Func)
					if ok && fnObj != nil && declared[fnObj.Origin().Pos()] {
						matched[id.Name] = true
					}
				}
				return true
			})
			if !hash || len(matched) == 0 {
				continue
			}
			var matchedNames []string
			for name := range matched {
				matchedNames = append(matchedNames, name)
			}
			slices.Sort(matchedNames)
			rel, _ := filepath.Rel(root, testPath)
			if prompt != "" {
				findings = append(findings, fmt.Sprintf("- `%s` (`%s`) compares a sha256 of what `BuildBrief` (`%s`) returns, and that brief can embed `%s`; if this slice changes that output, list the test file in Files and say in Implement that its hash is updated.", fn.Name.Name, rel, path, prompt))
			} else {
				findings = append(findings, fmt.Sprintf("- `%s` (`%s`) compares a sha256 of what `%s` (`%s`) returns; if this slice changes that output, list the test file in Files and say in Implement that its hash is updated.", fn.Name.Name, rel, matchedNames[0], path))
			}
			seen[key] = true
		}
	}
	return findings
}

type pinnedHashFailImporter struct{}

func (pinnedHashFailImporter) Import(path string) (*types.Package, error) {
	return nil, errors.New("import not available: " + path)
}

type pinnedHashImporter struct {
	path string
	pkg  *types.Package
}

func (imp pinnedHashImporter) Import(path string) (*types.Package, error) {
	if path == imp.path && imp.pkg != nil {
		return imp.pkg, nil
	}
	return nil, errors.New("import not available: " + path)
}

func pinnedHashImportPath(root, dir string) string {
	for d := dir; ; d = filepath.Dir(d) {
		data, err := os.ReadFile(filepath.Join(d, "go.mod"))
		if err == nil {
			for _, line := range strings.Split(string(data), "\n") {
				if f := strings.Fields(line); len(f) >= 2 && f[0] == "module" {
					rel, err := filepath.Rel(d, dir)
					if err != nil || rel == "." {
						return f[1]
					}
					return f[1] + "/" + filepath.ToSlash(rel)
				}
			}
		}
		if d == root || !strings.HasPrefix(d, root+string(filepath.Separator)) {
			return ""
		}
	}
}

// pinnedHashSection builds the advisory pinned-output section by slice id
// (S1073), omitting the section when no slice has findings.
func pinnedHashSection(findings map[string][]string) *BriefSection {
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
	b.WriteString("\nThese tests pin a sha256 of output from a function that a Files path declares, or of a brief that can embed a role prompt in Files, so a slice that changes that output turns them red until the hash is updated. For each line above where the slice changes the output, write a Finding: line after the slice's Ready: add the test file to Files and an Implement step that updates the hash. This list is advisory.")
	return &BriefSection{Title: "Pinned output hashes", Body: b.String()}
}
