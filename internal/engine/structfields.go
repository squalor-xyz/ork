// SPDX-License-Identifier: GPL-3.0-or-later

package engine

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"maps"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// structFieldSpan is a backticked span of the form `Type.Field`.
var structFieldSpan = regexp.MustCompile(`^([A-Za-z_][A-Za-z0-9_]*)\.([A-Za-z_][A-Za-z0-9_]*)$`)

// methodDecl matches a Go method declaration and captures the receiver type
// name and the method name, accepting a named or unnamed receiver, with or
// without `*`, with or without type parameters.
var methodDecl = regexp.MustCompile(`\bfunc\s*\(\s*(?:[\p{L}_][\p{L}\p{N}_]*\s+)?\*?\s*([\p{L}_][\p{L}\p{N}_]*)(?:\s*\[[^\]]*\])?\s*\)\s*([\p{L}_][\p{L}\p{N}_]*)\s*\(`)

// structFields is what structFieldFindings knows of one struct type: the
// Files path it was first declared in, its Go field names in declaration
// order, its json tag names, and whether it has an embedded field.
type structFields struct {
	path     string
	fields   []string
	json     map[string]bool
	embedded bool
}

// structFieldFindings lists each backticked `Type.Field` span in any section
// of a slice whose Type is a struct declared in a Go path of the slice's Files
// section and whose Field is not a Go field, json tag name or method of it,
// counting a method the slice's Implement section declares as a method of it
// (S1570) (S1029; adj 986, `spec.struct-field-names`, dotted). S892's spec named a
// vendor_out `owner` field that `source.VendorOut` lacks. Only backticked
// spans are checked, so prose is never flagged; the Implement text, however,
// is scanned as a whole for method declarations. A struct with an embedded field is never flagged, since its promoted
// fields cannot be listed without loading the embedded type. A path that is
// missing or does not parse is skipped. A span ending in `.go` is a file
// name and is not checked, since `go` is a keyword and cannot name a field
// or method. The list is advisory: a field the slice itself adds is not in
// the struct yet.
func structFieldFindings(root, raw string) []string {
	sections := sliceChecklistSections(raw)
	structs := map[string]*structFields{}
	dirs := map[string]bool{}
	for _, line := range strings.Split(sections["Files"], "\n") {
		m := filesLine.FindStringSubmatch(line)
		if m == nil {
			continue
		}
		path := filepath.Clean(lineAnchor.ReplaceAllString(m[1], ""))
		if !strings.HasSuffix(path, ".go") || !filepath.IsLocal(path) {
			continue
		}
		file, err := parser.ParseFile(token.NewFileSet(), filepath.Join(root, path), nil, 0)
		if err != nil {
			continue
		}
		dirs[filepath.Dir(path)] = true
		recordStructs(structs, path, file)
	}
	if len(structs) == 0 {
		return nil
	}
	methods := map[string]map[string]bool{}
	for dir := range dirs {
		recordMethods(methods, filepath.Join(root, dir))
	}
	for _, m := range methodDecl.FindAllStringSubmatch(sections["Implement"], -1) {
		if methods[m[1]] == nil {
			methods[m[1]] = map[string]bool{}
		}
		methods[m[1]][m[2]] = true
	}
	var findings []string
	seen := map[string]bool{}
	for _, heading := range slices.Sorted(maps.Keys(sections)) {
		for _, match := range backticked.FindAllStringSubmatch(sections[heading], -1) {
			span := match[1]
			m := structFieldSpan.FindStringSubmatch(span)
			if m == nil || m[2] == "go" || seen[span] {
				continue
			}
			seen[span] = true
			s := structs[m[1]]
			if s == nil || s.embedded || slices.Contains(s.fields, m[2]) || s.json[m[2]] || methods[m[1]][m[2]] {
				continue
			}
			findings = append(findings, fmt.Sprintf("- `%s`: struct `%s` in `%s` has no field or json name `%s` (fields: %s); name an existing field, or say in Implement that this slice adds it.", span, m[1], filepath.ToSlash(s.path), m[2], strings.Join(s.fields, ", ")))
		}
	}
	return findings
}

// recordStructs adds each top-level struct type of file to structs, unioning
// the fields of a name declared in more than one Files path.
func recordStructs(structs map[string]*structFields, path string, file *ast.File) {
	for _, decl := range file.Decls {
		gen, ok := decl.(*ast.GenDecl)
		if !ok || gen.Tok != token.TYPE {
			continue
		}
		for _, spec := range gen.Specs {
			ts, ok := spec.(*ast.TypeSpec)
			if !ok {
				continue
			}
			st, ok := ts.Type.(*ast.StructType)
			if !ok {
				continue
			}
			s := structs[ts.Name.Name]
			if s == nil {
				s = &structFields{path: path, json: map[string]bool{}}
				structs[ts.Name.Name] = s
			}
			for _, field := range st.Fields.List {
				if len(field.Names) == 0 {
					s.embedded = true
				}
				for _, name := range field.Names {
					if !slices.Contains(s.fields, name.Name) {
						s.fields = append(s.fields, name.Name)
					}
				}
				if field.Tag == nil {
					continue
				}
				tag, err := strconv.Unquote(field.Tag.Value)
				if err != nil {
					continue
				}
				name, _, _ := strings.Cut(reflect.StructTag(tag).Get("json"), ",")
				if name != "" && name != "-" {
					s.json[name] = true
				}
			}
		}
	}
}

// recordMethods adds each method declared in a non-test Go file of dir to
// methods, by its receiver type name. A file that does not parse is skipped.
func recordMethods(methods map[string]map[string]bool, dir string) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	for _, e := range entries {
		name := e.Name()
		if e.IsDir() || !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
			continue
		}
		file, err := parser.ParseFile(token.NewFileSet(), filepath.Join(dir, name), nil, 0)
		if err != nil {
			continue
		}
		for _, decl := range file.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if !ok || fn.Recv == nil || len(fn.Recv.List) == 0 {
				continue
			}
			recv := receiverTypeName(fn.Recv.List[0].Type)
			if recv == "" {
				continue
			}
			if methods[recv] == nil {
				methods[recv] = map[string]bool{}
			}
			methods[recv][fn.Name.Name] = true
		}
	}
}

// receiverTypeName returns the type name of a method receiver: T for T, *T,
// T[P] and *T[P].
func receiverTypeName(expr ast.Expr) string {
	if star, ok := expr.(*ast.StarExpr); ok {
		expr = star.X
	}
	switch e := expr.(type) {
	case *ast.IndexExpr:
		expr = e.X
	case *ast.IndexListExpr:
		expr = e.X
	}
	if id, ok := expr.(*ast.Ident); ok {
		return id.Name
	}
	return ""
}

func structFieldSection(findings map[string][]string) *BriefSection {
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
	b.WriteString("\nEach span above names a field that the struct in Files does not declare, by Go name or json name. For each one that is a mistake, write a `Finding:` line after the slice's `Ready`. This list is advisory: a field the slice itself adds is fine.")
	return &BriefSection{Title: "Struct field names", Body: b.String()}
}
