// SPDX-License-Identifier: GPL-3.0-or-later

// Package codemap is a *candidate* outline and symbol lookup for Go and
// Markdown files (S811), and it resolves a slice's Files anchors (S804).
// It reads only regular files inside the root it is given, and every text
// result is at most 150 lines.
package codemap

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/scanner"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

// maxLines is the fixed bound for every role (adj 815).
const maxLines = 150

// skippedDirs are not walked unless a path argument names that directory.
var skippedDirs = map[string]bool{
	".git": true, ".worktrees": true, ".scratch": true, "vendor": true, "testdata": true,
}

// Outline returns the text outline of path and an exit code. A .go file lists
// top-level types and functions. A .md file lists ATX headings. match keeps
// items whose name contains it, case-sensitive; an empty match keeps all.
func Outline(root, path, match string) (string, int) {
	_, text, code := OutlineValue(root, path, match)
	return text, code
}

// OutlineValue is Outline plus the value ork api encodes as JSON. The value
// is nil when the exit code is not 0.
func OutlineValue(root, path, match string) (any, string, int) {
	abs, rel, code, msg := locate(root, path)
	if code != 0 {
		return nil, msg, code
	}
	info, err := os.Stat(abs)
	if err != nil {
		return nil, err.Error() + "\n", 1
	}
	if !info.Mode().IsRegular() || (ext(abs) != ".go" && ext(abs) != ".md") {
		return nil, "outline reads a .go or a .md file\n", 2
	}
	src, err := os.ReadFile(abs)
	if err != nil {
		return nil, err.Error() + "\n", 1
	}
	items, errText := itemsOf(abs, src)
	if match != "" {
		kept := items[:0]
		for _, it := range items {
			if strings.Contains(it.Name, match) {
				kept = append(kept, it)
			}
		}
		items = kept
	}
	text, doc, code := renderOutline(rel, lineCount(string(src)), items, errText)
	if code != 0 {
		return nil, text, code
	}
	return doc, text, 0
}

// filesLine and lineAnchor are copies of filesLine in internal/engine/specdraft.go
// and lineAnchor in internal/engine/states.go. A Files bullet is a list item
// whose first backtick span is the path. A trailing :N or :N-M inside that
// span is the cited range. The text after the span may hold a (new) mark.
var (
	filesLine  = regexp.MustCompile("^\\s*[-*+]\\s+`([^`]+)`(.*)$")
	lineAnchor = regexp.MustCompile(`:\d+(-\d+)?$`)
)

// ResolveFiles resolves a slice Files body against root. The text is at most
// 150 lines. The exit code is 1 when a Go file does not parse, and 0 for
// missing, new and outside paths. The value is the same facts as JSON.
func ResolveFiles(root, id, filesBody string) (any, string, int) {
	groups := parseFileBullets(filesBody)
	if len(groups) == 0 {
		doc := filesDoc{ID: id, Files: []fileDoc{}, Note: "no paths"}
		return doc, id + "\nno paths\n", 0
	}
	files := make([]fileDoc, 0, len(groups))
	chunks := make([][]string, 0, len(groups))
	code := 0
	for _, g := range groups {
		fd, lines, c := resolvePath(root, g)
		if c != 0 {
			code = 1
		}
		files = append(files, fd)
		chunks = append(chunks, lines)
	}
	return capFiles(id, files, chunks, code)
}

type filesDoc struct {
	ID    string    `json:"id"`
	Files []fileDoc `json:"files"`
	Cut   int       `json:"cut"`
	Note  string    `json:"note,omitempty"`
}

type fileDoc struct {
	Path    string      `json:"path"`
	Lines   int         `json:"lines,omitempty"`
	Missing bool        `json:"missing,omitempty"`
	New     bool        `json:"new,omitempty"`
	Outside bool        `json:"outside,omitempty"`
	NotFile bool        `json:"not_file,omitempty"`
	Error   string      `json:"error,omitempty"`
	Anchors []anchorDoc `json:"anchors,omitempty"`
}

type anchorDoc struct {
	Start       int    `json:"start"`
	End         int    `json:"end"`
	Kind        string `json:"kind,omitempty"`
	Name        string `json:"name,omitempty"`
	SymbolStart int    `json:"symbol_start,omitempty"`
	SymbolEnd   int    `json:"symbol_end,omitempty"`
	Note        string `json:"note,omitempty"`
}

type fileBullet struct {
	path    string
	isNew   bool
	anchors [][2]int
}

func parseFileBullets(body string) []fileBullet {
	var order []fileBullet
	index := map[string]int{}
	for _, line := range strings.Split(body, "\n") {
		m := filesLine.FindStringSubmatch(line)
		if m == nil {
			continue
		}
		path, start, end, cited := splitAnchor(m[1])
		isNew := strings.Contains(m[2], "(new)")
		i, ok := index[path]
		if !ok {
			index[path] = len(order)
			order = append(order, fileBullet{path: path})
			i = len(order) - 1
		}
		if isNew {
			order[i].isNew = true
		}
		if cited && !isNew {
			order[i].anchors = append(order[i].anchors, [2]int{start, end})
		}
	}
	return order
}

func splitAnchor(span string) (path string, start, end int, cited bool) {
	path = span
	if m := lineAnchor.FindString(span); m != "" {
		cited = true
		path = strings.TrimSuffix(span, m)
		num := strings.TrimPrefix(m, ":")
		if a, b, ok := strings.Cut(num, "-"); ok {
			start, _ = strconv.Atoi(a)
			end, _ = strconv.Atoi(b)
		} else {
			start, _ = strconv.Atoi(num)
			end = start
		}
	}
	path = strings.TrimPrefix(path, "./")
	return path, start, end, cited
}

func pathOutside(path string) bool {
	if filepath.IsAbs(path) {
		return true
	}
	clean := filepath.Clean(path)
	return clean == ".." || strings.HasPrefix(clean, ".."+string(filepath.Separator))
}

func resolvePath(root string, g fileBullet) (fileDoc, []string, int) {
	if g.isNew {
		return fileDoc{Path: g.path, New: true}, []string{g.path + "  (new)"}, 0
	}
	if pathOutside(g.path) {
		return fileDoc{Path: g.path, Outside: true}, []string{g.path + "  outside the working directory"}, 0
	}
	abs, _, locCode, _ := locate(root, g.path)
	if locCode == 2 {
		return fileDoc{Path: g.path, Outside: true}, []string{g.path + "  outside the working directory"}, 0
	}
	if locCode != 0 {
		return fileDoc{Path: g.path, Missing: true}, []string{g.path + "  missing"}, 0
	}
	info, err := os.Stat(abs)
	if err != nil {
		return fileDoc{Path: g.path, Missing: true}, []string{g.path + "  missing"}, 0
	}
	if !info.Mode().IsRegular() {
		return fileDoc{Path: g.path, NotFile: true}, []string{g.path + "  not a file"}, 0
	}
	src, err := os.ReadFile(abs)
	if err != nil {
		msg := err.Error()
		return fileDoc{Path: g.path, Error: msg}, []string{g.path + "  " + msg}, 1
	}
	n := lineCount(string(src))
	fd := fileDoc{Path: g.path, Lines: n}
	lines := []string{fmt.Sprintf("%s  %d lines", g.path, n)}
	if ext(abs) != ".go" && ext(abs) != ".md" {
		for _, a := range g.anchors {
			lines = append(lines, fmt.Sprintf("  %d-%d  not a Go or Markdown file", a[0], a[1]))
			fd.Anchors = append(fd.Anchors, anchorDoc{Start: a[0], End: a[1], Note: "not a Go or Markdown file"})
		}
		return fd, lines, 0
	}
	items, errText := itemsOf(abs, src)
	for _, a := range g.anchors {
		if it, ok := tightestItem(items, a[0], a[1]); ok {
			lines = append(lines, fmt.Sprintf("  %d-%d  %s  %s  %d-%d", a[0], a[1], it.Kind, it.Name, it.Start, it.End))
			fd.Anchors = append(fd.Anchors, anchorDoc{
				Start: a[0], End: a[1], Kind: it.Kind, Name: it.Name,
				SymbolStart: it.Start, SymbolEnd: it.End,
			})
			continue
		}
		lines = append(lines, fmt.Sprintf("  %d-%d  no symbol", a[0], a[1]))
		fd.Anchors = append(fd.Anchors, anchorDoc{Start: a[0], End: a[1], Note: "no symbol"})
	}
	if errText == "" {
		return fd, lines, 0
	}
	fd.Error = strings.TrimRight(errText, "\n")
	lines = append(lines, fd.Error)
	return fd, lines, 1
}

// tightestItem is the outline item that contains start-end with the smallest
// span. The same span keeps the item that starts later.
func tightestItem(items []item, start, end int) (item, bool) {
	var best item
	found := false
	bestSpan := 0
	for _, it := range items {
		if it.Start > start || it.End < end {
			continue
		}
		span := it.End - it.Start
		if !found || span < bestSpan || (span == bestSpan && it.Start > best.Start) {
			best = it
			bestSpan = span
			found = true
		}
	}
	return best, found
}

func capFiles(id string, files []fileDoc, chunks [][]string, code int) (filesDoc, string, int) {
	var body []string
	var owners []int
	for i, lines := range chunks {
		for _, line := range lines {
			body = append(body, line)
			owners = append(owners, i)
		}
	}
	shown := body
	cut := 0
	if len(body)+1 > maxLines {
		keep := maxLines - 2
		if keep < 0 {
			keep = 0
		}
		if keep > len(body) {
			keep = len(body)
		}
		cut = len(body) - keep
		shown = body[:keep]
		owners = owners[:keep]
	}
	kept := make([]fileDoc, 0)
	for i := 0; i < len(shown); {
		fi := owners[i]
		n := 1
		for i+n < len(shown) && owners[i+n] == fi {
			n++
		}
		kept = append(kept, trimFile(files[fi], n))
		i += n
	}
	if kept == nil {
		kept = []fileDoc{}
	}
	var b strings.Builder
	b.WriteString(id)
	b.WriteByte('\n')
	for _, line := range shown {
		b.WriteString(line)
		b.WriteByte('\n')
	}
	if cut > 0 {
		fmt.Fprintf(&b, "cut: %d lines omitted\n", cut)
	}
	return filesDoc{ID: id, Files: kept, Cut: cut}, b.String(), code
}

func trimFile(fd fileDoc, shown int) fileDoc {
	anchors := len(fd.Anchors)
	total := 1 + anchors
	if fd.Error != "" {
		total++
	}
	if shown >= total {
		return fd
	}
	keep := shown - 1
	if keep < 0 {
		keep = 0
	}
	if keep > anchors {
		keep = anchors
	}
	if keep == 0 {
		fd.Anchors = nil
	} else {
		fd.Anchors = fd.Anchors[:keep]
	}
	fd.Error = ""
	return fd
}

// Sym returns where name is defined and an exit code. With no paths it walks
// root, skipping hidden and vendor trees. paths, when set, are the only files
// or directories read. A bare name matches a type, function or method. T.Name
// matches a method whose receiver type's last identifier is T.
func Sym(root, name string, paths []string) (string, int) {
	_, text, code := SymValue(root, name, paths)
	return text, code
}

// SymValue is Sym plus the value ork api encodes as JSON. The value is nil
// when the exit code is not 0.
func SymValue(root, name string, paths []string) (any, string, int) {
	files, code, msg := goFiles(root, paths)
	if code != 0 {
		return nil, msg, code
	}
	q := parseQuery(name)
	var hits []hit
	for _, f := range files {
		src, err := os.ReadFile(f.abs)
		if err != nil {
			return nil, err.Error() + "\n", 1
		}
		items, _ := goDecls(f.abs, src)
		lines := splitLines(string(src))
		for _, it := range items {
			if !q.matches(it) {
				continue
			}
			hits = append(hits, hit{path: f.rel, item: it, lines: lines})
		}
	}
	text, doc, code := renderSym(name, hits)
	if code != 0 {
		return nil, text, code
	}
	return doc, text, 0
}

type item struct {
	Kind  string
	Name  string
	Bare  string
	Recv  string
	Start int
	End   int
}

type hit struct {
	path  string
	item  item
	lines []string
}

type query struct {
	recv string
	name string
}

func parseQuery(s string) query {
	recv, name, ok := strings.Cut(s, ".")
	if !ok {
		return query{name: s}
	}
	return query{recv: recv, name: name}
}

func (q query) matches(it item) bool {
	if it.Bare != q.name {
		return false
	}
	if q.recv == "" {
		return true
	}
	return it.Kind == "method" && it.Recv == q.recv
}

type outlineDoc struct {
	Path  string    `json:"path"`
	Lines int       `json:"lines"`
	Items []itemDoc `json:"items"`
	Cut   int       `json:"cut"`
}

type itemDoc struct {
	Kind  string `json:"kind"`
	Name  string `json:"name"`
	Start int    `json:"start"`
	End   int    `json:"end"`
}

type symDoc struct {
	Path  string    `json:"path"`
	Kind  string    `json:"kind"`
	Name  string    `json:"name"`
	Start int       `json:"start"`
	End   int       `json:"end"`
	Lines []lineDoc `json:"lines"`
	Cut   int       `json:"cut"`
}

type lineDoc struct {
	N    int    `json:"n"`
	Text string `json:"text"`
}

type symListDoc struct {
	Name  string     `json:"name"`
	Items []placeDoc `json:"items"`
	Note  string     `json:"note"`
}

type placeDoc struct {
	Path  string `json:"path"`
	Kind  string `json:"kind"`
	Name  string `json:"name"`
	Start int    `json:"start"`
	End   int    `json:"end"`
}

type goFile struct {
	abs string
	rel string
}

func goFiles(root string, paths []string) ([]goFile, int, string) {
	rootResolved, err := filepath.EvalSymlinks(filepath.Clean(root))
	if err != nil {
		rootResolved = filepath.Clean(root)
	}
	var files []goFile
	add := func(abs, rel string) {
		if ext(abs) != ".go" {
			return
		}
		files = append(files, goFile{abs: abs, rel: rel})
	}
	if len(paths) == 0 {
		err := filepath.WalkDir(rootResolved, func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if d.IsDir() {
				if path != rootResolved && skippedDirs[d.Name()] {
					return fs.SkipDir
				}
				return nil
			}
			abs, rel, ok := regularInside(rootResolved, path, d)
			if !ok {
				return nil
			}
			add(abs, rel)
			return nil
		})
		if err != nil {
			return nil, 1, err.Error() + "\n"
		}
	} else {
		for _, arg := range paths {
			abs, rel, code, msg := locate(root, arg)
			if code != 0 {
				return nil, code, msg
			}
			info, err := os.Stat(abs)
			if err != nil {
				return nil, 1, err.Error() + "\n"
			}
			if info.IsDir() {
				err := filepath.WalkDir(abs, func(path string, d fs.DirEntry, err error) error {
					if err != nil {
						return err
					}
					if d.IsDir() {
						if path != abs && skippedDirs[d.Name()] {
							return fs.SkipDir
						}
						return nil
					}
					fileAbs, fileRel, ok := regularInside(rootResolved, path, d)
					if !ok {
						return nil
					}
					add(fileAbs, fileRel)
					return nil
				})
				if err != nil {
					return nil, 1, err.Error() + "\n"
				}
				continue
			}
			if info.Mode().IsRegular() {
				add(abs, rel)
			}
		}
	}
	sort.Slice(files, func(i, j int) bool { return files[i].rel < files[j].rel })
	return files, 0, ""
}

// regularInside returns a regular file inside root. A symlink is resolved and
// refused, without reading it, when the target is outside root.
func regularInside(root, path string, d fs.DirEntry) (string, string, bool) {
	abs := path
	if d.Type()&os.ModeSymlink != 0 {
		resolved, err := filepath.EvalSymlinks(path)
		if err != nil || !inside(root, resolved) {
			return "", "", false
		}
		info, err := os.Stat(resolved)
		if err != nil || !info.Mode().IsRegular() {
			return "", "", false
		}
		abs = resolved
	} else if !d.Type().IsRegular() {
		return "", "", false
	}
	rel, err := filepath.Rel(root, path)
	if err != nil {
		return "", "", false
	}
	return abs, filepath.ToSlash(rel), true
}

func locate(root, arg string) (abs, rel string, code int, msg string) {
	root = filepath.Clean(root)
	rootResolved, err := filepath.EvalSymlinks(root)
	if err != nil {
		rootResolved = root
	}
	joined := arg
	if !filepath.IsAbs(joined) {
		joined = filepath.Join(root, arg)
	}
	joined = filepath.Clean(joined)
	resolved, rerr := filepath.EvalSymlinks(joined)
	if rerr != nil {
		if parent, perr := filepath.EvalSymlinks(filepath.Dir(joined)); perr == nil {
			resolved = filepath.Join(parent, filepath.Base(joined))
		} else {
			resolved = joined
		}
	}
	if !inside(rootResolved, resolved) {
		return "", "", 2, arg + " is outside the working directory\n"
	}
	if rerr != nil {
		if _, err := os.Stat(resolved); err != nil {
			return "", "", 1, err.Error() + "\n"
		}
	}
	rel, err = filepath.Rel(rootResolved, resolved)
	if err != nil || !inside(rootResolved, resolved) {
		return "", "", 2, arg + " is outside the working directory\n"
	}
	return resolved, filepath.ToSlash(rel), 0, ""
}

func inside(root, path string) bool {
	rel, err := filepath.Rel(root, path)
	if err != nil {
		return false
	}
	return rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

func ext(path string) string { return strings.ToLower(filepath.Ext(path)) }

func itemsOf(abs string, src []byte) ([]item, string) {
	if ext(abs) == ".md" {
		return mdItems(string(src)), ""
	}
	return goDecls(abs, src)
}

func goDecls(filename string, src []byte) ([]item, string) {
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, filename, src, parser.ParseComments|parser.SkipObjectResolution)
	errAt := 0
	errText := ""
	if err != nil {
		var list scanner.ErrorList
		if errorsAsList(err, &list) && len(list) > 0 {
			errAt = list[0].Pos.Line
			errText = list[0].Error()
		} else {
			errAt = 1
			errText = err.Error()
		}
	}
	var items []item
	if file == nil {
		return nil, errText
	}
	for _, decl := range file.Decls {
		switch d := decl.(type) {
		case *ast.FuncDecl:
			it := funcItem(fset, d)
			if errAt == 0 || it.Start < errAt {
				items = append(items, it)
			}
		case *ast.GenDecl:
			if d.Tok != token.TYPE {
				continue
			}
			for _, spec := range d.Specs {
				ts, ok := spec.(*ast.TypeSpec)
				if !ok {
					continue
				}
				doc := ts.Doc
				if doc == nil && len(d.Specs) == 1 {
					doc = d.Doc
				}
				start := lineAt(fset, ts.Pos())
				if doc != nil && doc.Pos().IsValid() {
					start = lineAt(fset, doc.Pos())
				}
				it := item{Kind: "type", Name: ts.Name.Name, Bare: ts.Name.Name, Start: start, End: lineAt(fset, ts.End())}
				if errAt == 0 || it.Start < errAt {
					items = append(items, it)
				}
			}
		}
	}
	return items, errText
}

func errorsAsList(err error, list *scanner.ErrorList) bool {
	return err != nil && asErrorList(err, list)
}

func asErrorList(err error, list *scanner.ErrorList) bool {
	type unwrapper interface{ Unwrap() error }
	for err != nil {
		if el, ok := err.(scanner.ErrorList); ok {
			*list = el
			return true
		}
		u, ok := err.(unwrapper)
		if !ok {
			return false
		}
		err = u.Unwrap()
	}
	return false
}

func funcItem(fset *token.FileSet, d *ast.FuncDecl) item {
	start := lineAt(fset, d.Pos())
	if d.Doc != nil && d.Doc.Pos().IsValid() {
		start = lineAt(fset, d.Doc.Pos())
	}
	it := item{Kind: "func", Name: d.Name.Name, Bare: d.Name.Name, Start: start, End: lineAt(fset, d.End())}
	if d.Recv != nil && len(d.Recv.List) > 0 {
		it.Kind = "method"
		it.Name = "(" + exprString(d.Recv.List[0].Type) + ") " + d.Name.Name
		it.Recv = lastIdent(d.Recv.List[0].Type)
	}
	return it
}

func exprString(e ast.Expr) string {
	switch n := e.(type) {
	case *ast.Ident:
		return n.Name
	case *ast.StarExpr:
		return "*" + exprString(n.X)
	case *ast.SelectorExpr:
		return exprString(n.X) + "." + n.Sel.Name
	case *ast.IndexExpr:
		return exprString(n.X) + "[" + exprString(n.Index) + "]"
	case *ast.IndexListExpr:
		parts := make([]string, len(n.Indices))
		for i, ix := range n.Indices {
			parts[i] = exprString(ix)
		}
		return exprString(n.X) + "[" + strings.Join(parts, ", ") + "]"
	case *ast.ParenExpr:
		return "(" + exprString(n.X) + ")"
	default:
		return ""
	}
}

func lastIdent(e ast.Expr) string {
	switch n := e.(type) {
	case *ast.Ident:
		return n.Name
	case *ast.StarExpr:
		return lastIdent(n.X)
	case *ast.SelectorExpr:
		return n.Sel.Name
	case *ast.IndexExpr:
		return lastIdent(n.X)
	case *ast.IndexListExpr:
		return lastIdent(n.X)
	case *ast.ParenExpr:
		return lastIdent(n.X)
	default:
		return ""
	}
}

func lineAt(fset *token.FileSet, pos token.Pos) int {
	if !pos.IsValid() {
		return 0
	}
	return fset.Position(pos).Line
}

func mdItems(src string) []item {
	lines := splitLines(src)
	type head struct {
		level int
		text  string
		line  int
	}
	var heads []head
	var fence byte
	fenceLen := 0
	for i, line := range lines {
		if n, ch, rest, ok := fenceMark(line); ok {
			if fence == 0 {
				fence = ch
				fenceLen = n
				continue
			}
			if ch == fence && n >= fenceLen && rest == "" {
				fence = 0
				fenceLen = 0
				continue
			}
		}
		if fence != 0 {
			continue
		}
		level, text, ok := atx(line)
		if !ok {
			continue
		}
		heads = append(heads, head{level: level, text: text, line: i + 1})
	}
	items := make([]item, 0, len(heads))
	last := len(lines)
	for i, h := range heads {
		end := last
		for _, next := range heads[i+1:] {
			if next.level <= h.level {
				end = next.line - 1
				break
			}
		}
		if end < h.line {
			end = h.line
		}
		items = append(items, item{Kind: fmt.Sprintf("h%d", h.level), Name: h.text, Bare: h.text, Start: h.line, End: end})
	}
	return items
}

func fenceMark(line string) (n int, ch byte, rest string, ok bool) {
	i := 0
	for i < len(line) && i < 3 && line[i] == ' ' {
		i++
	}
	if i >= len(line) {
		return 0, 0, "", false
	}
	ch = line[i]
	if ch != '`' && ch != '~' {
		return 0, 0, "", false
	}
	j := i
	for j < len(line) && line[j] == ch {
		j++
	}
	n = j - i
	if n < 3 {
		return 0, 0, "", false
	}
	rest = strings.TrimSpace(line[j:])
	if ch == '`' && strings.ContainsRune(rest, '`') {
		return 0, 0, "", false
	}
	return n, ch, rest, true
}

func atx(line string) (int, string, bool) {
	i := 0
	for i < len(line) && i < 3 && line[i] == ' ' {
		i++
	}
	if i >= len(line) || line[i] != '#' {
		return 0, "", false
	}
	j := i
	for j < len(line) && line[j] == '#' {
		j++
	}
	level := j - i
	if level < 1 || level > 6 {
		return 0, "", false
	}
	if j < len(line) && line[j] != ' ' && line[j] != '\t' {
		return 0, "", false
	}
	text := strings.TrimSpace(line[j:])
	if k := strings.LastIndexAny(text, " \t"); k >= 0 {
		tail := strings.TrimSpace(text[k+1:])
		if tail != "" && strings.Trim(tail, "#") == "" {
			text = strings.TrimSpace(text[:k])
		}
	}
	return level, text, true
}

func renderOutline(rel string, nlines int, items []item, errText string) (string, outlineDoc, int) {
	code := 0
	if errText != "" {
		code = 1
	}
	shown := items
	cut := 0
	room := maxLines - 1
	if errText != "" {
		room--
	}
	if len(shown) > room {
		if errText == "" {
			room = maxLines - 2
		}
		if len(shown) > room {
			cut = len(shown) - room
			shown = shown[:room]
		}
	}
	var b strings.Builder
	fmt.Fprintf(&b, "%s  %d lines\n", rel, nlines)
	docs := make([]itemDoc, 0, len(shown))
	for _, it := range shown {
		fmt.Fprintf(&b, "%d-%d  %s  %s\n", it.Start, it.End, it.Kind, it.Name)
		docs = append(docs, itemDoc{Kind: it.Kind, Name: it.Name, Start: it.Start, End: it.End})
	}
	if cut > 0 && errText == "" {
		fmt.Fprintf(&b, "cut: %d items omitted; narrow with --match TEXT\n", cut)
	}
	if errText != "" {
		b.WriteString(errText)
		if !strings.HasSuffix(errText, "\n") {
			b.WriteByte('\n')
		}
	}
	return b.String(), outlineDoc{Path: rel, Lines: nlines, Items: docs, Cut: cut}, code
}

func renderSym(name string, hits []hit) (string, any, int) {
	if len(hits) == 0 {
		return "no definition of " + name + "\n", nil, 1
	}
	sort.Slice(hits, func(i, j int) bool {
		if hits[i].path != hits[j].path {
			return hits[i].path < hits[j].path
		}
		return hits[i].item.Start < hits[j].item.Start
	})
	if len(hits) > 1 {
		const note = "pass one path to print one declaration"
		places := make([]placeDoc, 0, len(hits))
		lines := make([]string, 0, len(hits))
		for _, h := range hits {
			lines = append(lines, fmt.Sprintf("%s:%d-%d  %s  %s", h.path, h.item.Start, h.item.End, h.item.Kind, h.item.Name))
			places = append(places, placeDoc{Path: h.path, Kind: h.item.Kind, Name: h.item.Name, Start: h.item.Start, End: h.item.End})
		}
		if len(lines)+1 > maxLines {
			lines = lines[:maxLines-1]
			places = places[:maxLines-1]
		}
		var b strings.Builder
		for _, line := range lines {
			b.WriteString(line)
			b.WriteByte('\n')
		}
		b.WriteString(note)
		b.WriteByte('\n')
		return b.String(), symListDoc{Name: name, Items: places, Note: note}, 0
	}
	h := hits[0]
	header := fmt.Sprintf("%s:%d-%d  %s  %s", h.path, h.item.Start, h.item.End, h.item.Kind, h.item.Name)
	body := sourceLines(h.lines, h.item.Start, h.item.End)
	shown := body
	cut := 0
	var b strings.Builder
	b.WriteString(header)
	b.WriteByte('\n')
	if 1+len(body) > maxLines {
		shown = body[:maxLines-2]
		cut = len(body) - len(shown)
		limit := cut
		if limit > maxLines {
			limit = maxLines
		}
		for i, line := range shown {
			fmt.Fprintf(&b, "%d\t%s\n", h.item.Start+i, line)
		}
		fmt.Fprintf(&b, "rest: offset %d limit %d\n", h.item.Start+len(shown), limit)
	} else {
		for i, line := range shown {
			fmt.Fprintf(&b, "%d\t%s\n", h.item.Start+i, line)
		}
	}
	docs := make([]lineDoc, len(shown))
	for i, line := range shown {
		docs[i] = lineDoc{N: h.item.Start + i, Text: line}
	}
	doc := symDoc{
		Path: h.path, Kind: h.item.Kind, Name: h.item.Name,
		Start: h.item.Start, End: h.item.End, Lines: docs, Cut: cut,
	}
	return b.String(), doc, 0
}

func sourceLines(lines []string, start, end int) []string {
	if start < 1 {
		start = 1
	}
	if end > len(lines) {
		end = len(lines)
	}
	if end < start {
		return nil
	}
	return lines[start-1 : end]
}

func lineCount(src string) int {
	if src == "" {
		return 0
	}
	n := strings.Count(src, "\n")
	if !strings.HasSuffix(src, "\n") {
		n++
	}
	return n
}

func splitLines(src string) []string {
	if src == "" {
		return nil
	}
	return strings.Split(strings.TrimSuffix(src, "\n"), "\n")
}
