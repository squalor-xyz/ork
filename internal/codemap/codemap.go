// SPDX-License-Identifier: GPL-3.0-or-later

// Package codemap is a *candidate* outline and symbol lookup for Go and
// Markdown files (S811), and it resolves a slice's Files anchors (S804).
// Changed joins a branch diff with those outlines (S812, *proposed*).
// Refs lists where a Go identifier is used (S813, *proposed*).
// It reads only regular files inside the root it is given, and every text
// result is at most 150 lines.
package codemap

import (
	"context"
	"errors"
	"fmt"
	"go/ast"
	"go/parser"
	"go/scanner"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/squalor-xyz/ork/internal/clirun"
)

// maxLines is the fixed bound for every role (adj 815).
const maxLines = 150

// skippedDirs are not walked unless a path argument names that directory.
// .venv and venv hold installed Python packages, not project code (S969).
var skippedDirs = map[string]bool{
	".git": true, ".worktrees": true, ".scratch": true, "vendor": true, "testdata": true,
	".venv": true, "venv": true,
}

// Outline returns the text outline of path and an exit code. A .go file lists
// top-level types and functions. A .cs file lists its types, constructors,
// methods and properties (S1798). A .py file lists top-level functions and
// classes and the methods of top-level classes (S969). A .js file lists named
// functions at any depth (S1538). A .md file lists ATX headings. match keeps
// items whose name contains it, case-sensitive; an empty match keeps all. A
// directory outlines each such file directly in it (S1610).
func Outline(root, path, match string) (string, int) {
	_, text, code := OutlineValue(root, path, match)
	return text, code
}

// OutlineValue is Outline plus the value ork api encodes as JSON. The value
// is nil when the exit code is not 0. It takes any number of match texts and
// drops the empty ones; when any text is left, it keeps an item whose name
// contains at least one of them, case-sensitive (S1348).
func OutlineValue(root, path string, matches ...string) (any, string, int) {
	return OutlineValueShown(root, "", path, matches...)
}

// shownPath is the path a command prints for a file whose path under the root
// is rel: rel itself, or rel joined onto shown when shown is not empty
// (S1111, adj 1023).
func shownPath(shown, rel string) string {
	if shown == "" {
		return rel
	}
	return filepath.Join(shown, filepath.FromSlash(rel))
}

// OutlineValueShown is OutlineValue with the printed path joined onto shown
// when shown is not empty; ork api passes the refs dir, so a file under it
// prints as an absolute path (S1111, adj 1023). A directory outlines each file
// in it (S1610).
func OutlineValueShown(root, shown, path string, matches ...string) (any, string, int) {
	abs, rel, code, msg := locate(root, path)
	if code != 0 {
		return nil, msg, code
	}
	rel = shownPath(shown, rel)
	info, err := os.Stat(abs)
	if err != nil {
		return nil, err.Error() + "\n", 1
	}
	if info.IsDir() {
		return outlineDir(abs, rel, matches)
	}
	if !info.Mode().IsRegular() || !outlines(abs) {
		return nil, "outline reads a .go, .cs, .js, .py or .md file; for any other file, use Grep and Read in line ranges\n", 2
	}
	doc, text, code, err := outlineFile(abs, rel, matches, maxLines)
	if err != nil {
		return nil, err.Error() + "\n", 1
	}
	if code != 0 {
		return nil, text, code
	}
	return doc, text, 0
}

// outlines reports whether outline reads a file with this name.
func outlines(path string) bool {
	switch ext(path) {
	case ".go", ".cs", ".js", ".py", ".md":
		return true
	}
	return false
}

// outlineFile is the outline of one regular file, printed as rel, in at most
// limit lines. The error is a failed read; a parse error is in the text, with
// exit code 1.
func outlineFile(abs, rel string, matches []string, limit int) (outlineDoc, string, int, error) {
	src, err := os.ReadFile(abs)
	if err != nil {
		return outlineDoc{}, "", 0, err
	}
	items, errText := itemsOf(abs, src)
	var texts []string
	for _, m := range matches {
		if m != "" {
			texts = append(texts, m)
		}
	}
	if len(texts) > 0 {
		kept := items[:0]
		for _, it := range items {
			for _, m := range texts {
				if strings.Contains(it.Name, m) {
					kept = append(kept, it)
					break
				}
			}
		}
		items = kept
	}
	text, doc, code := renderOutline(rel, lineCount(string(src)), items, errText, limit)
	return doc, text, code, nil
}

// outlineDir joins the outlines of the files directly in abs, in name order,
// leaving out whole files past maxLines (S1610). A symlink is not a regular
// file, so it is not read. With a match, a file with no kept item is left out.
func outlineDir(abs, rel string, matches []string) (any, string, int) {
	entries, err := os.ReadDir(abs)
	if err != nil {
		return nil, err.Error() + "\n", 1
	}
	matched := slices.ContainsFunc(matches, func(m string) bool { return m != "" })
	type block struct {
		abs, rel, text string
		doc            outlineDoc
		code           int
	}
	var blocks []block
	found := false
	for _, e := range entries {
		if !e.Type().IsRegular() || !outlines(e.Name()) {
			continue
		}
		found = true
		b := block{abs: filepath.Join(abs, e.Name()), rel: filepath.ToSlash(filepath.Join(rel, e.Name()))}
		b.doc, b.text, b.code, err = outlineFile(b.abs, b.rel, matches, maxLines)
		if err != nil {
			return nil, err.Error() + "\n", 1
		}
		if matched && len(b.doc.Items) == 0 {
			continue
		}
		blocks = append(blocks, b)
	}
	if !found {
		return nil, rel + " holds no .go, .cs, .js, .py or .md file\n", 2
	}
	doc := outlineDirDoc{Dir: rel, Files: []outlineDoc{}}
	if len(blocks) == 0 {
		return doc, rel + "  no item matches\n", 0
	}
	var text strings.Builder
	lines, code := 0, 0
	for i, b := range blocks {
		n := strings.Count(b.text, "\n")
		if i > 0 && lines+n+1 > maxLines {
			doc.CutFiles = len(blocks) - i
			break
		}
		// The first block is always added. When it fills the bound and more
		// files follow, its text gives up one line to the cut note (adj 815).
		if i == 0 && len(blocks) > 1 && n+1 > maxLines {
			_, b.text, _, err = outlineFile(b.abs, b.rel, matches, maxLines-1)
			if err != nil {
				return nil, err.Error() + "\n", 1
			}
			n = strings.Count(b.text, "\n")
		}
		text.WriteString(b.text)
		lines += n
		code = max(code, b.code)
		doc.Files = append(doc.Files, b.doc)
	}
	if doc.CutFiles > 0 {
		fmt.Fprintf(&text, "cut: %d files omitted; outline one file or narrow with --match TEXT\n", doc.CutFiles)
	}
	if code != 0 {
		return nil, text.String(), code
	}
	return doc, text.String(), 0
}

// filesLine and lineAnchor are copies of filesLine in internal/engine/specdraft.go
// and lineAnchor in internal/engine/states.go. A Files bullet is a list item
// whose first backtick span is the path. A trailing :N or :N-M inside that
// span is the cited range. The (new) mark comes right after the span, with
// nothing but spaces or tabs between them, and prints as (new) only while
// the file does not exist; a (new) later in the text, after
// a symbol or a note, does not mark the file new (S1512). The text after the
// span may name a symbol in backticks (S885). A named symbol is also printed as moved
// when the range now sits in a different symbol (S896). A Markdown range
// inside a much larger section also gets the paragraph that starts nearest it
// (S898). A Markdown bullet naming a full heading or the SNNN paragraph after
// the path also gets that target's current range when the range has moved (S937).
// A named symbol wholly inside the cited range is printed as holds, not moved (S923).
var (
	filesLine        = regexp.MustCompile("^\\s*[-*+]\\s+`([^`]+)`(.*)$")
	lineAnchor       = regexp.MustCompile(`:\d+(-\d+)?$`)
	bulletSymbol     = regexp.MustCompile("`([^`]*)`")
	bulletIdentifier = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)
	// bulletNamedText copies anchorNamedQuote in internal/engine/anchorquotes.go (S937).
	bulletNamedText = regexp.MustCompile(`\bthe ((?:S|adj )[0-9]+) (?:sentence|paragraph)\b`)
	// bulletNamedItem names a Markdown list item by its text (S1157, proposed).
	bulletNamedItem = regexp.MustCompile(`\bthe ((?:S|adj )[0-9]+) item\b`)
	// listMarker is a Markdown list marker: its indent, then the marker (S1157).
	listMarker = regexp.MustCompile(`^([ \t]*)([-*+]|[0-9]+[.)])([ \t]|$)`)
	// scriptSymbol is an identifier or dotted chain of identifiers, where an
	// identifier may hold $ (S1182).
	scriptSymbol = regexp.MustCompile(`^[A-Za-z_$][A-Za-z0-9_$]*(\.[A-Za-z_$][A-Za-z0-9_$]*)*$`)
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

// Target is a symbol, heading, paragraph or list item that a Files bullet note names.
type Target struct {
	Kind, Name string
	Start, End int
}

// NamedTarget resolves the target named in a Files bullet note (S1042). In a
// Go note only the first identifier counts. Missing, outside, unsupported and
// ambiguous targets return ok false.
func NamedTarget(root, path, note string) (kind, name string, start, end int, ok bool) {
	if ext(path) == ".go" {
		first := ""
		for _, span := range bulletSymbol.FindAllStringSubmatch(note, -1) {
			if bulletIdentifier.MatchString(span[1]) {
				first = span[0]
				break
			}
		}
		note = first
	}
	targets := NamedTargets(root, path, note)
	if len(targets) == 0 {
		return
	}
	t := targets[0]
	return t.Kind, t.Name, t.Start, t.End, true
}

// NamedTargets resolves the targets named in a Files bullet note (S1492,
// proposed). A Go note gives each backticked identifier that names one symbol,
// in note order and without repeats. A Python, JavaScript or C# note gives each
// backticked identifier or dotted chain that names one outline item: its full
// name, such as C.run or Foo, else a unique bare name (S1182, adj 1297). A
// Markdown note is read whole and gives at most one heading, paragraph or list
// item; a note can name a list item by its SNNN or adj NNN text (S1157,
// proposed). Missing, outside and unsupported paths give none.
func NamedTargets(root, path, note string) []Target {
	abs, _, code, _ := locate(root, path)
	if code != 0 {
		return nil
	}
	info, err := os.Stat(abs)
	if err != nil || !info.Mode().IsRegular() {
		return nil
	}
	src, err := os.ReadFile(abs)
	if err != nil {
		return nil
	}
	var out []Target
	switch ext(abs) {
	case ".go":
		items, _ := itemsOf(abs, src)
		items = append(items, goValues(abs, src)...)
		for _, span := range bulletSymbol.FindAllStringSubmatch(note, -1) {
			if !bulletIdentifier.MatchString(span[1]) {
				continue
			}
			it, ok := namedItem(items, span[1])
			if !ok {
				continue
			}
			if t := (Target{it.Kind, it.Name, it.Start, it.End}); !slices.Contains(out, t) {
				out = append(out, t)
			}
		}
	case ".py", ".js", ".cs":
		items, _ := itemsOf(abs, src)
		for _, span := range bulletSymbol.FindAllStringSubmatch(note, -1) {
			if !scriptSymbol.MatchString(span[1]) {
				continue
			}
			it, ok := namedScriptItem(items, span[1])
			if !ok {
				continue
			}
			if t := (Target{it.Kind, it.Name, it.Start, it.End}); !slices.Contains(out, t) {
				out = append(out, t)
			}
		}
	case ".md":
		items, _ := itemsOf(abs, src)
		lines := splitLines(string(src))
		if h, ok := namedHeading(items, note); ok {
			out = append(out, Target{h.Kind, h.Name, h.Start, h.End})
		} else if block, found := namedParagraph(lines, note); found {
			out = append(out, Target{"paragraph", blockText(block.first), block.start, block.end})
		} else if block, found := namedListItem(lines, note); found {
			out = append(out, Target{"item", blockText(block.first), block.start, block.end})
		}
	}
	return out
}

// RangeTargets returns the innermost items overlapping start-end in path,
// sorted by start line (S1473, adj 1446). Missing, outside and unsupported
// paths give none; outlines says which files are supported.
func RangeTargets(root, path string, start, end int) []Target {
	abs, _, code, _ := locate(root, path)
	if code != 0 || !outlines(path) {
		return nil
	}
	info, err := os.Stat(abs)
	if err != nil || !info.Mode().IsRegular() {
		return nil
	}
	src, err := os.ReadFile(abs)
	if err != nil {
		return nil
	}
	items, _ := itemsOf(abs, src)
	if ext(abs) == ".go" {
		items = append(items, goValues(abs, src)...)
	}
	overlapping := overlappingItems(items, start, end)
	slices.SortFunc(overlapping, func(a, b item) int { return a.Start - b.Start })
	out := make([]Target, 0, len(overlapping))
	for _, it := range overlapping {
		out = append(out, Target{it.Kind, it.Name, it.Start, it.End})
	}
	return out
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
	anchors []bulletAnchor
}

type bulletAnchor struct {
	start, end int
	name       string
	note       string
}

// MarkedNew reports whether rest, the text of a Files line after the path's
// closing backtick, marks the path as a new file: rest, with leading spaces
// and tabs trimmed, starts with "(new)". A "(new)" anywhere later in the
// line does not count.
func MarkedNew(rest string) bool {
	return strings.HasPrefix(strings.TrimLeft(rest, " \t"), "(new)")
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
		isNew := MarkedNew(m[2])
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
			var name string
			for _, span := range bulletSymbol.FindAllStringSubmatch(m[2], -1) {
				if bulletIdentifier.MatchString(span[1]) {
					name = span[1]
					break
				}
			}
			order[i].anchors = append(order[i].anchors, bulletAnchor{start: start, end: end, name: name, note: m[2]})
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
		if pathOutside(g.path) {
			return fileDoc{Path: g.path, New: true}, []string{g.path + "  (new)"}, 0
		}
		if abs, _, locCode, _ := locate(root, g.path); locCode == 0 {
			if info, err := os.Stat(abs); err == nil && info.Mode().IsRegular() {
				// Existing file: fall through and resolve like an unmarked one.
			} else {
				return fileDoc{Path: g.path, New: true}, []string{g.path + "  (new)"}, 0
			}
		} else {
			return fileDoc{Path: g.path, New: true}, []string{g.path + "  (new)"}, 0
		}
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
			lines = append(lines, fmt.Sprintf("  %d-%d  not a Go or Markdown file", a.start, a.end))
			fd.Anchors = append(fd.Anchors, anchorDoc{Start: a.start, End: a.end, Note: "not a Go or Markdown file"})
		}
		return fd, lines, 0
	}
	items, errText := itemsOf(abs, src)
	if ext(abs) == ".go" {
		items = append(items, goValues(abs, src)...)
	}
	// Append both named Markdown targets in heading-then-paragraph order.
	markdownMoved := func(a bulletAnchor) bool {
		if ext(abs) != ".md" {
			return false
		}
		found := false
		if h, ok := namedHeading(items, a.note); ok && (h.Start > a.start || h.End < a.end) && !within(h, a.start, a.end) {
			lines = append(lines, fmt.Sprintf("  %d-%d  moved  %s  %s  %d-%d", a.start, a.end, h.Kind, h.Name, h.Start, h.End))
			fd.Anchors = append(fd.Anchors, anchorDoc{Start: a.start, End: a.end, Note: "moved", Kind: h.Kind, Name: h.Name, SymbolStart: h.Start, SymbolEnd: h.End})
			found = true
		}
		if b, ok := namedParagraph(splitLines(string(src)), a.note); ok && (a.end < b.start || a.start > b.end+2) {
			lines = append(lines, fmt.Sprintf("  %d-%d  moved  paragraph  %s  %d-%d", a.start, a.end, blockText(b.first), b.start, b.end))
			fd.Anchors = append(fd.Anchors, anchorDoc{Start: a.start, End: a.end, Note: "moved", Kind: "paragraph", Name: blockText(b.first), SymbolStart: b.start, SymbolEnd: b.end})
			found = true
		}
		return found
	}
	for _, a := range g.anchors {
		if it, ok := tightestItem(items, a.start, a.end); ok {
			lines = append(lines, fmt.Sprintf("  %d-%d  %s  %s  %d-%d", a.start, a.end, it.Kind, it.Name, it.Start, it.End))
			fd.Anchors = append(fd.Anchors, anchorDoc{
				Start: a.start, End: a.end, Kind: it.Kind, Name: it.Name,
				SymbolStart: it.Start, SymbolEnd: it.End,
			})
			if ext(abs) == ".md" && it.End-it.Start+1 >= paragraphSectionMin && it.End-it.Start+1 > paragraphSectionRatio*(a.end-a.start+1) {
				if b, ok := nearestBlock(mdBlocks(splitLines(string(src)), it.Start, it.End), a.start, a.end); ok {
					lines = append(lines, fmt.Sprintf("  %d-%d  paragraph  %d-%d  %s", a.start, a.end, b.start, b.end, blockText(b.first)))
					fd.Anchors = append(fd.Anchors, anchorDoc{Start: a.start, End: a.end, Note: "paragraph", Name: blockText(b.first), SymbolStart: b.start, SymbolEnd: b.end})
				}
			}
			if ext(abs) == ".go" && (it.Kind == "func" || it.Kind == "method") && it.End-it.Start+1 >= paragraphSectionMin && it.End-it.Start+1 > paragraphSectionRatio*(a.end-a.start+1) {
				if s, e, first, ok := innermostStmt(src, a.start, a.end); ok && e-s < it.End-it.Start {
					lines = append(lines, fmt.Sprintf("  %d-%d  block  %d-%d  %s", a.start, a.end, s, e, first))
					fd.Anchors = append(fd.Anchors, anchorDoc{Start: a.start, End: a.end, Note: "block", Name: first, SymbolStart: s, SymbolEnd: e})
				}
			}
			markdownMoved(a)
			if a.name != "" && it.Bare != a.name {
				if m, ok := namedItem(items, a.name); ok && (m.Start > a.start || m.End < a.end) && !within(m, a.start, a.end) {
					lines = append(lines, fmt.Sprintf("  %d-%d  moved  %s  %s  %d-%d", a.start, a.end, m.Kind, m.Name, m.Start, m.End))
					fd.Anchors = append(fd.Anchors, anchorDoc{Start: a.start, End: a.end, Note: "moved", Kind: m.Kind, Name: m.Name, SymbolStart: m.Start, SymbolEnd: m.End})
				}
			}
			continue
		}
		if markdownMoved(a) {
			continue
		}
		if a.name != "" {
			if it, ok := namedItem(items, a.name); ok {
				if within(it, a.start, a.end) {
					lines = append(lines, fmt.Sprintf("  %d-%d  holds  %s  %s  %d-%d", a.start, a.end, it.Kind, it.Name, it.Start, it.End))
					fd.Anchors = append(fd.Anchors, anchorDoc{Start: a.start, End: a.end, Note: "holds", Kind: it.Kind, Name: it.Name, SymbolStart: it.Start, SymbolEnd: it.End})
					continue
				}
				lines = append(lines, fmt.Sprintf("  %d-%d  moved  %s  %s  %d-%d", a.start, a.end, it.Kind, it.Name, it.Start, it.End))
				fd.Anchors = append(fd.Anchors, anchorDoc{Start: a.start, End: a.end, Note: "moved", Kind: it.Kind, Name: it.Name, SymbolStart: it.Start, SymbolEnd: it.End})
				continue
			}
		}
		if overlaps := overlappingItems(items, a.start, a.end); len(overlaps) > 0 {
			for _, it := range overlaps[:min(3, len(overlaps))] {
				lines = append(lines, fmt.Sprintf("  %d-%d  overlaps  %s  %s  %d-%d", a.start, a.end, it.Kind, it.Name, it.Start, it.End))
				fd.Anchors = append(fd.Anchors, anchorDoc{Start: a.start, End: a.end, Note: "overlaps", Kind: it.Kind, Name: it.Name, SymbolStart: it.Start, SymbolEnd: it.End})
			}
			if len(overlaps) > 3 {
				lines = append(lines, fmt.Sprintf("  %d-%d  %d more overlapping symbols left out", a.start, a.end, len(overlaps)-3))
			}
			continue
		}
		lines = append(lines, fmt.Sprintf("  %d-%d  no symbol", a.start, a.end))
		fd.Anchors = append(fd.Anchors, anchorDoc{Start: a.start, End: a.end, Note: "no symbol"})
	}
	if errText == "" {
		return fd, lines, 0
	}
	fd.Error = strings.TrimRight(errText, "\n")
	lines = append(lines, fd.Error)
	return fd, lines, 1
}

// namedItem finds a unique bare name (S896).
func namedItem(items []item, name string) (item, bool) {
	var match item
	found := false
	for _, it := range items {
		if it.Bare == name {
			if found {
				return item{}, false
			}
			match, found = it, true
		}
	}
	return match, found
}

// namedScriptItem finds the item a Python, JavaScript or C# name gives (S1182).
// An outline name such as C.run or Foo wins when exactly one item has it.
// Otherwise a unique bare name counts, so two items with the same outline name
// give none too.
func namedScriptItem(items []item, name string) (item, bool) {
	var match item
	count := 0
	for _, it := range items {
		if it.Name == name {
			match = it
			count++
		}
	}
	if count == 1 {
		return match, true
	}
	return namedItem(items, name)
}

// within reports whether the named symbol lies wholly inside the cited range,
// so it has not moved (S923).
func within(it item, start, end int) bool {
	return it.Start >= start && it.End <= end
}

// namedHeading finds the longest full heading named after a path (S937).
func namedHeading(items []item, note string) (item, bool) {
	note = strings.Join(strings.Fields(note), " ")
	var name string
	longest := 0
	for _, it := range items {
		if it.Kind < "h1" || it.Kind > "h6" {
			continue
		}
		text := strings.Join(strings.Fields(it.Bare), " ")
		n := len([]rune(text))
		if n >= 8 && n > longest && strings.Contains(note, text) {
			name, longest = it.Bare, n
		}
	}
	if name == "" {
		return item{}, false
	}
	return namedItem(items, name)
}

// namedParagraph prefers a token on the first line over a later mention (S937).
func namedParagraph(lines []string, note string) (mdBlock, bool) {
	m := bulletNamedText.FindStringSubmatch(note)
	if m == nil {
		return mdBlock{}, false
	}
	token := regexp.MustCompile(`(^|[^\pL\pN])` + regexp.QuoteMeta(m[1]) + `($|[^\pL\pN])`)
	blocks := mdBlocks(lines, 1, len(lines))
	for _, b := range blocks {
		if token.MatchString(b.first) {
			return b, true
		}
	}
	for _, b := range blocks {
		for _, line := range lines[b.start-1 : b.end] {
			if token.MatchString(line) {
				return b, true
			}
		}
	}
	return mdBlock{}, false
}

// namedListItem finds the list item a note names by its SNNN or adj NNN text
// (S1157, proposed). The first item whose marker line holds the token wins.
// Otherwise the innermost item that holds the first list line with the token
// does. A fenced line never matches, and a paragraph gives nothing.
func namedListItem(lines []string, note string) (mdBlock, bool) {
	m := bulletNamedItem.FindStringSubmatch(note)
	if m == nil {
		return mdBlock{}, false
	}
	token := regexp.MustCompile(`(^|[^\pL\pN])` + regexp.QuoteMeta(m[1]) + `($|[^\pL\pN])`)
	items, fenced := listItems(lines)
	block := func(it listItem) mdBlock {
		return mdBlock{start: it.start, end: it.end, first: strings.TrimLeft(lines[it.start-1], " \t")}
	}
	for _, it := range items {
		if token.MatchString(lines[it.start-1]) {
			return block(it), true
		}
	}
	for i, line := range lines {
		if fenced[i] || !token.MatchString(line) {
			continue
		}
		n := i + 1
		var best listItem
		found := false
		for _, it := range items {
			if it.start <= n && n <= it.end && (!found || it.start > best.start) {
				best, found = it, true
			}
		}
		if found {
			return block(best), true
		}
	}
	return mdBlock{}, false
}

// listItem is a Markdown list item from its marker line (start) through its
// last line (end). indent is the marker's indent (S1157).
type listItem struct {
	start, end, indent int
}

// listItems finds the list items of lines (S1157). A marker outside a fenced
// block starts an item. A marker, a heading or a fence at the same or a
// shallower indent than an open item ends it. Any other line after a blank line
// ends the items it is not indented past. Other lines extend the open items, and
// blank lines do not. fenced reports, for each line, whether it is a fence line
// or inside one.
func listItems(lines []string) (items []listItem, fenced []bool) {
	fenced = make([]bool, len(lines))
	var open []int
	var fence byte
	fenceLen := 0
	blank := true
	// keep returns the open items indented less than indent.
	keep := func(indent int) {
		var next []int
		for _, k := range open {
			if items[k].indent < indent {
				next = append(next, k)
			}
		}
		open = next
	}
	for i, line := range lines {
		n := i + 1
		if fence != 0 {
			fenced[i] = true
			if c, ch, rest, ok := fenceMark(line); ok && ch == fence && c >= fenceLen && rest == "" {
				fence, fenceLen = 0, 0
			}
			for _, k := range open {
				items[k].end = n
			}
			blank = false
			continue
		}
		if strings.TrimLeft(line, " \t") == "" {
			blank = true
			continue
		}
		indent := len(line) - len(strings.TrimLeft(line, " \t"))
		if sub := listMarker.FindStringSubmatch(line); sub != nil {
			keep(len(sub[1]))
			items = append(items, listItem{start: n, end: n, indent: len(sub[1])})
			open = append(open, len(items)-1)
			blank = false
			continue
		}
		if c, ch, _, ok := fenceMark(line); ok {
			keep(indent)
			fence, fenceLen = ch, c
			fenced[i] = true
			blank = false
			continue
		}
		if _, _, ok := atx(line); ok {
			keep(indent)
			blank = false
			continue
		}
		if blank {
			keep(indent)
		}
		for _, k := range open {
			items[k].end = n
		}
		blank = false
	}
	return items, fenced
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

// overlappingItems keeps only innermost overlapping items, in source order.
func overlappingItems(items []item, start, end int) []item {
	var result []item
	for i, it := range items {
		if it.Start > end || it.End < start {
			continue
		}
		contains := false
		for j, other := range items {
			if i != j && other.Start <= end && other.End >= start &&
				it.Start <= other.Start && it.End >= other.End &&
				(it.Start < other.Start || it.End > other.End) {
				contains = true
				break
			}
		}
		if !contains {
			result = append(result, it)
		}
	}
	return result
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
// or directories read. A bare name matches a type, function or method, or a
// package-level var or const (S896). T.Name matches a method whose receiver
// type's last identifier is T. It also reads .cs files (S1798), where Record.Param
// matches a positional parameter of a C# record (S1801, adj 1194), and .py files,
// where Class.name matches a method of a top-level class (S969).
func Sym(root, name string, paths []string) (string, int) {
	_, text, code := SymValue(root, name, paths)
	return text, code
}

// Refs returns where name is used and an exit code. With no paths it walks
// root, skipping the same directories as Sym. paths, when set, are the only
// files or directories read. A use is an identifier token named name, except
// the declared name of a top-level function, method or type. A PKG.NAME
// argument (S971) keeps the selector uses PKG.NAME and the bare uses of NAME
// inside files of package PKG. Refs does not filter enclosing names (S1076).
func Refs(root, name string, paths []string) (string, int) {
	_, text, code := RefsValue(root, name, paths, "")
	return text, code
}

// RefsValue is Refs plus the value ork api encodes as JSON. The value is nil
// when the exit code is not 0. A PKG.NAME argument keeps the selector uses
// PKG.NAME and the bare uses of NAME inside files of package PKG; the JSON
// name gives the argument as typed. A nonempty match keeps uses whose enclosing
// name contains match, case-sensitive (S1076).
func RefsValue(root, name string, paths []string, match string) (any, string, int) {
	return RefsValueShown(root, "", name, paths, match, false)
}

// RefsValueShown is RefsValue with each printed path joined onto shown when
// shown is not empty (S1111, adj 1023).
func RefsValueShown(root, shown, name string, paths []string, match string, guards bool) (any, string, int) {
	pkg, ident, qualified := strings.Cut(name, ".")
	if !qualified {
		pkg, ident = "", name
	}
	if !token.IsIdentifier(ident) || (qualified && !token.IsIdentifier(pkg)) {
		return nil, "refs takes NAME or PKG.NAME, each a Go identifier\n", 2
	}
	files, code, msg := goFiles(root, shown, paths)
	if code != 0 {
		return nil, msg, code
	}
	var uses []refUse
	for _, f := range files {
		if ext(f.abs) != ".go" {
			continue // refs reads Go only; goFiles also keeps .py and .cs for sym (S969, S1798)
		}
		src, err := os.ReadFile(f.abs)
		if err != nil {
			return nil, err.Error() + "\n", 1
		}
		uses = append(uses, refsInFile(f, src, pkg, ident, guards)...)
	}
	if match != "" && len(uses) > 0 {
		kept := uses[:0]
		for _, use := range uses {
			if strings.Contains(use.in, match) {
				kept = append(kept, use)
			}
		}
		uses = kept
		if len(uses) == 0 {
			return nil, "no use of " + name + " in a name containing " + match + "\n", 1
		}
	}
	text, doc, code := renderRefs(name, uses)
	if code != 0 {
		return nil, text, code
	}
	return doc, text, 0
}

type refUse struct {
	path   string
	line   int
	in     string
	guards []string
}

type refsDoc struct {
	Name  string   `json:"name"`
	Items []refDoc `json:"items"`
	Cut   int      `json:"cut"`
}

type refDoc struct {
	Path   string   `json:"path"`
	Line   int      `json:"line"`
	In     string   `json:"in"`
	Guards []string `json:"guards,omitempty"`
}

// refsInFile lists the uses of name in one file. With a pkg, a use is the Sel
// of a selector pkg.name, or a bare name (not the Sel of any selector) in a
// file of package pkg.
func refsInFile(f goFile, src []byte, pkg, name string, guards bool) []refUse {
	fset := token.NewFileSet()
	file, _ := parser.ParseFile(fset, f.abs, src, parser.SkipObjectResolution)
	if file == nil {
		return nil
	}
	// sels maps the Sel of each selector to whether its X is the ident pkg.
	var sels map[token.Pos]bool
	if pkg != "" {
		sels = map[token.Pos]bool{}
		ast.Inspect(file, func(n ast.Node) bool {
			sel, ok := n.(*ast.SelectorExpr)
			if !ok || sel.Sel == nil {
				return true
			}
			x, ok := sel.X.(*ast.Ident)
			sels[sel.Sel.Pos()] = ok && x.Name == pkg
			return true
		})
	}
	inPkg := file.Name != nil && file.Name.Name == pkg
	skip := map[token.Pos]struct{}{}
	for _, decl := range file.Decls {
		switch d := decl.(type) {
		case *ast.FuncDecl:
			if d.Name != nil {
				skip[d.Name.Pos()] = struct{}{}
			}
		case *ast.GenDecl:
			if d.Tok != token.TYPE {
				continue
			}
			for _, spec := range d.Specs {
				ts, ok := spec.(*ast.TypeSpec)
				if !ok || ts.Name == nil {
					continue
				}
				skip[ts.Name.Pos()] = struct{}{}
			}
		}
	}
	items, _ := goDecls(f.abs, src)
	var uses []refUse
	var stack []ast.Node
	ast.Inspect(file, func(n ast.Node) bool {
		if n == nil {
			stack = stack[:len(stack)-1]
			return true
		}
		stack = append(stack, n)
		id, ok := n.(*ast.Ident)
		if !ok || id.Name != name {
			return true
		}
		if _, found := skip[id.Pos()]; found {
			return true
		}
		if pkg != "" {
			if qualified, isSel := sels[id.Pos()]; isSel {
				if !qualified {
					return true
				}
			} else if !inPkg {
				return true
			}
		}
		line := lineAt(fset, id.Pos())
		label := "-"
		if it, ok := tightestItem(items, line, line); ok {
			label = it.Name
		}
		use := refUse{path: f.rel, line: line, in: label}
		if guards {
			use.guards = enclosingGuards(stack, fset, src, id.Pos())
		}
		uses = append(uses, use)
		return true
	})
	return uses
}

func enclosingGuards(stack []ast.Node, fset *token.FileSet, src []byte, pos token.Pos) []string {
	start := -1
	for i, n := range stack {
		switch n.(type) {
		case *ast.FuncDecl, *ast.FuncLit:
			start = i
		}
	}
	if start < 0 {
		return nil
	}
	fragment := func(a, b token.Pos) string {
		s := strings.Join(strings.Fields(string(src[fset.Position(a).Offset:fset.Position(b).Offset])), " ")
		if len(s) > 120 {
			s = s[:120] + "..."
		}
		return s
	}
	contains := func(n ast.Node) bool { return n != nil && n.Pos() <= pos && pos < n.End() }
	var out []string
	for _, n := range stack[start+1:] {
		switch v := n.(type) {
		case *ast.IfStmt:
			if contains(v.Body) {
				out = append(out, "if "+fragment(v.Cond.Pos(), v.Cond.End()))
			} else if contains(v.Else) {
				out = append(out, "else of if "+fragment(v.Cond.Pos(), v.Cond.End()))
			}
		case *ast.CaseClause:
			if len(v.List) == 0 {
				out = append(out, "default")
			} else {
				out = append(out, "case "+fragment(v.List[0].Pos(), v.List[len(v.List)-1].End()))
			}
		case *ast.CommClause:
			if v.Comm == nil {
				out = append(out, "select default")
			} else {
				out = append(out, "select case "+fragment(v.Comm.Pos(), v.Comm.End()))
			}
		case *ast.ForStmt:
			if v.Cond != nil && contains(v.Body) {
				out = append(out, "for "+fragment(v.Cond.Pos(), v.Cond.End()))
			}
		case *ast.RangeStmt:
			if contains(v.Body) {
				out = append(out, "range "+fragment(v.X.Pos(), v.X.End()))
			}
		}
	}
	return out
}

func renderRefs(name string, uses []refUse) (string, refsDoc, int) {
	if len(uses) == 0 {
		return "no use of " + name + "\n", refsDoc{}, 1
	}
	sort.Slice(uses, func(i, j int) bool {
		if uses[i].path != uses[j].path {
			return uses[i].path < uses[j].path
		}
		return uses[i].line < uses[j].line
	})
	kept := uses[:0]
	for _, u := range uses {
		if n := len(kept); n > 0 {
			prev := kept[n-1]
			if prev.path == u.path && prev.line == u.line && prev.in == u.in && slices.Equal(prev.guards, u.guards) {
				continue
			}
		}
		kept = append(kept, u)
	}
	uses = kept
	shown := uses
	cut := 0
	if len(uses) > maxLines {
		shown = uses[:maxLines-1]
		cut = len(uses) - len(shown)
	}
	var b strings.Builder
	docs := make([]refDoc, 0, len(shown))
	for _, u := range shown {
		fmt.Fprintf(&b, "%s:%d  %s\n", u.path, u.line, u.in)
		for _, guard := range u.guards {
			fmt.Fprintf(&b, "    %s\n", guard)
		}
		docs = append(docs, refDoc{Path: u.path, Line: u.line, In: u.in, Guards: u.guards})
	}
	if cut > 0 {
		fmt.Fprintf(&b, "cut: %d more uses omitted; narrow with PATH\n", cut)
	}
	return b.String(), refsDoc{Name: name, Items: docs, Cut: cut}, 0
}

// SymValue is Sym plus the value ork api encodes as JSON. The value is nil
// when the exit code is not 0.
func SymValue(root, name string, paths []string) (any, string, int) {
	return SymValueShown(root, "", name, paths)
}

// SymValueShown is SymValue with each printed path joined onto shown when shown
// is not empty (S1111, adj 1023).
func SymValueShown(root, shown, name string, paths []string) (any, string, int) {
	files, code, msg := goFiles(root, shown, paths)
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
		var items []item
		switch ext(f.abs) {
		case ".py":
			items = pyItems(string(src))
		case ".cs":
			items = append(csItems(string(src)), csParamItems(string(src))...)
		default:
			items, _ = goDecls(f.abs, src)
			items = append(items, goValues(f.abs, src)...)
		}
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
	return (it.Kind == "method" || it.Kind == "property" || it.Kind == "param") && it.Recv == q.recv
}

type outlineDoc struct {
	Path  string    `json:"path"`
	Lines int       `json:"lines"`
	Items []itemDoc `json:"items"`
	Cut   int       `json:"cut"`
}

// outlineDirDoc is the outline of a directory (S1610).
type outlineDirDoc struct {
	Dir      string       `json:"dir"`
	Files    []outlineDoc `json:"files"`
	CutFiles int          `json:"cut_files"`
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

// goFiles lists the .go, .py and .cs files under paths, with rel joined onto
// shown when shown is not empty (S1111, adj 1023).
func goFiles(root, shown string, paths []string) ([]goFile, int, string) {
	rootResolved, err := filepath.EvalSymlinks(filepath.Clean(root))
	if err != nil {
		rootResolved = filepath.Clean(root)
	}
	var files []goFile
	// add keeps .go, .py and .cs files; RefsValue reads only the .go ones (S969, S1798).
	add := func(abs, rel string) {
		if ext(abs) != ".go" && ext(abs) != ".py" && ext(abs) != ".cs" {
			return
		}
		files = append(files, goFile{abs: abs, rel: shownPath(shown, rel)})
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
	if ext(abs) == ".py" {
		return pyItems(string(src)), ""
	}
	if ext(abs) == ".js" {
		return jsItems(string(src)), ""
	}
	if ext(abs) == ".cs" {
		return csItems(string(src)), ""
	}
	return goDecls(abs, src)
}

// pyDef and pyClass match a Python def (async or not) and class header line.
var (
	pyDef   = regexp.MustCompile(`^([ \t]*)(?:async[ \t]+)?def[ \t]+([A-Za-z_][A-Za-z0-9_]*)[ \t]*\(`)
	pyClass = regexp.MustCompile(`^([ \t]*)class[ \t]+([A-Za-z_][A-Za-z0-9_]*)[ \t]*[(:]`)
)

// pyItems lists the top-level functions and classes of a Python file and the
// methods of its top-level classes, as Class.name (S969, S984). It is a line
// scanner, not a Python parser, so ork adds no dependency: a line inside a
// triple-quoted string or inside open brackets never opens or ends a block,
// and a block ends before the next code line at its indent or less. A def
// built by exec or a class body on its header line is not listed.
func pyItems(src string) []item {
	lines := splitLines(src)
	state := pyScan(lines)
	type open struct {
		indent int
		class  string // the name, for a top-level class
		listed int    // index in items, or -1
	}
	var items []item
	var stack []open
	last, lastNonBlank := 0, 0
	for i, line := range lines {
		if strings.TrimSpace(line) == "" {
			continue
		}
		lastNonBlank = i + 1
		trimmed := strings.TrimLeft(line, " \t")
		code := !state[i].inString && !state[i].cont
		if code && strings.HasPrefix(trimmed, "#") {
			continue
		}
		if !code {
			last = i + 1
			continue
		}
		indent := len(line) - len(trimmed)
		for len(stack) > 0 && stack[len(stack)-1].indent >= indent {
			if top := stack[len(stack)-1]; top.listed >= 0 {
				items[top.listed].End = last
			}
			stack = stack[:len(stack)-1]
		}
		last = i + 1
		isDef := true
		m := pyDef.FindStringSubmatch(line)
		if m == nil {
			isDef = false
			m = pyClass.FindStringSubmatch(line)
		}
		if m == nil {
			continue
		}
		name := m[2]
		it := item{Name: name, Bare: name, Start: pyStart(lines, i, indent) + 1}
		o := open{indent: indent, listed: -1}
		switch {
		case indent == 0 && isDef:
			it.Kind = "func"
		case indent == 0:
			it.Kind = "class"
			o.class = name
		case isDef && len(stack) > 0 && stack[len(stack)-1].class != "":
			parent := stack[len(stack)-1].class
			it.Kind, it.Name, it.Recv = "method", parent+"."+name, parent
		}
		if it.Kind != "" {
			items = append(items, it)
			o.listed = len(items) - 1
		}
		stack = append(stack, o)
	}
	for _, o := range stack {
		if o.listed >= 0 {
			items[o.listed].End = lastNonBlank
		}
	}
	return items
}

// pyStart returns the 0-based index of the first of the contiguous decorator
// lines right above header i at the same indent, or i when there are none.
func pyStart(lines []string, i, indent int) int {
	start := i
	for j := i - 1; j >= 0; j-- {
		line := lines[j]
		trimmed := strings.TrimLeft(line, " \t")
		if len(line)-len(trimmed) != indent || !strings.HasPrefix(trimmed, "@") {
			break
		}
		start = j
	}
	return start
}

// pyLine is the state of a Python line where it starts: inside a
// triple-quoted string, or a continuation inside open brackets.
type pyLine struct {
	inString bool
	cont     bool
}

// pyScan reads each line once, outside a string tracking the bracket depth
// and skipping text after a # and inside '...' or "..." on that line.
func pyScan(lines []string) []pyLine {
	out := make([]pyLine, len(lines))
	triple := ""
	depth := 0
	for i, line := range lines {
		out[i] = pyLine{inString: triple != "", cont: depth > 0}
		j := 0
		if triple != "" {
			k := strings.Index(line, triple)
			if k < 0 {
				continue
			}
			j = k + 3
			triple = ""
		}
		for j < len(line) {
			c := line[j]
			switch {
			case c == '#':
				j = len(line)
				continue
			case strings.HasPrefix(line[j:], `"""`) || strings.HasPrefix(line[j:], `'''`):
				delim := line[j : j+3]
				k := strings.Index(line[j+3:], delim)
				if k < 0 {
					triple = delim
					j = len(line)
					continue
				}
				j += 3 + k + 3
				continue
			case c == '"' || c == '\'':
				j++
				for j < len(line) && line[j] != c {
					if line[j] == '\\' {
						j++
					}
					j++
				}
			case c == '(' || c == '[' || c == '{':
				depth++
			case c == ')' || c == ']' || c == '}':
				if depth > 0 {
					depth--
				}
			}
			j++
		}
	}
	return out
}

// jsName is a JavaScript identifier. jsFunc matches the function shapes
// jsItems lists: function NAME(, and var, let or const NAME set to a function
// or to an arrow up to the brace of its body.
const jsName = `[A-Za-z_$][A-Za-z0-9_$]*`

var jsFunc = regexp.MustCompile(
	`\bfunction[ \t]+(` + jsName + `)[ \t]*\(` +
		`|\b(?:var|let|const)[ \t]+(` + jsName + `)[ \t]*=[ \t]*(?:async[ \t]+)?function\b` +
		`|\b(?:var|let|const)[ \t]+(` + jsName + `)[ \t]*=[ \t]*(?:async\b[ \t]*)?\((?:[^()]|\([^()]*\))*\)[ \t]*=>[ \t]*\{`)

// jsItems lists every named function of a JavaScript file, at any depth, by its
// plain name (S1538, adj 1038). A function runs from its line to the line that
// closes the first { after the match. It is a line scanner, not a JavaScript
// parser, so ork adds no dependency, and the outline is only a reading aid. A
// method in a class or object literal and an arrow with no { body are not
// listed. A template literal with ${ and a regex literal are not recognised, so
// a brace, quote or comment opener in one can mislead the scan, as can a { in
// the parameter list of a function.
func jsItems(src string) []item {
	lines := splitLines(src)
	type body struct{ index, depth int }
	var items []item
	var waiting []int // items whose { is still to come
	var open []body
	depth := 0
	for i, line := range jsCode(lines) {
		found := jsFunc.FindAllStringSubmatchIndex(line, -1)
		for j := 0; j < len(line); j++ {
			// An arrow match ends with its {, so the wait starts on that byte.
			for len(found) > 0 && j >= found[0][1]-1 {
				m := found[0]
				found = found[1:]
				for g := 2; g < len(m); g += 2 {
					if m[g] >= 0 {
						name := line[m[g]:m[g+1]]
						waiting = append(waiting, len(items))
						items = append(items, item{Kind: "func", Name: name, Bare: name, Start: i + 1, End: len(lines)})
					}
				}
			}
			switch line[j] {
			case '{':
				depth++
				for _, k := range waiting {
					open = append(open, body{k, depth})
				}
				waiting = nil
			case '}':
				for len(open) > 0 && open[len(open)-1].depth >= depth {
					items[open[len(open)-1].index].End = i + 1
					open = open[:len(open)-1]
				}
				depth--
			}
		}
	}
	return items
}

// jsCode returns the lines with comments and strings blanked, so only code is
// matched and counted. A block comment and a template literal go on across
// lines; a '...' or "..." string ends with its line.
func jsCode(lines []string) []string {
	out := make([]string, len(lines))
	var in byte // the quote of the open string, * in a block comment, 0 in code
	for i, line := range lines {
		code := []byte(line)
		for j := 0; j < len(code); j++ {
			c := code[j]
			var next byte
			if j+1 < len(code) {
				next = code[j+1]
			}
			switch {
			case in == '*':
				code[j] = ' '
				if c == '*' && next == '/' {
					j++
					code[j] = ' '
					in = 0
				}
			case in != 0:
				code[j] = ' '
				if c == '\\' && j+1 < len(code) {
					j++
					code[j] = ' '
				} else if c == in {
					in = 0
				}
			case c == '/' && next == '/':
				code = code[:j]
			case c == '/' && next == '*':
				code[j], code[j+1] = ' ', ' '
				j++
				in = '*'
			case c == '\'' || c == '"' || c == '`':
				code[j] = ' '
				in = c
			}
		}
		if in == '\'' || in == '"' {
			in = 0
		}
		out[i] = string(code)
	}
	return out
}

// jsMemberName is a dotted name whose every part is a JavaScript identifier.
var jsMemberName = regexp.MustCompile(`^` + jsName + `(\.` + jsName + `)+$`)

// JSMemberAccess reports whether a .js file under root holds the dotted name,
// such as state.from, as a complete member access (S1294, adj 1333). The name
// needs at least two parts, each a JavaScript identifier. Only .js files are
// read, inside root and outside .worktrees, node_modules and the other skipped
// directories; a symlink that leaves root is not read. Comments and strings do
// not count (jsCode), and a file that cannot be read is no match.
func JSMemberAccess(root, name string) bool {
	if !jsMemberName.MatchString(name) {
		return false
	}
	rootResolved, err := filepath.EvalSymlinks(filepath.Clean(root))
	if err != nil {
		rootResolved = filepath.Clean(root)
	}
	found := false
	_ = filepath.WalkDir(rootResolved, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if d.IsDir() {
			if path != rootResolved && (skippedDirs[d.Name()] || d.Name() == "node_modules") {
				return fs.SkipDir
			}
			return nil
		}
		if ext(path) != ".js" {
			return nil
		}
		abs, _, ok := regularInside(rootResolved, path, d)
		if !ok {
			return nil
		}
		src, err := os.ReadFile(abs)
		if err != nil {
			return nil
		}
		for _, line := range jsCode(splitLines(string(src))) {
			if jsHasMember(line, name) {
				found = true
				return fs.SkipAll
			}
		}
		return nil
	})
	return found
}

// jsHasMember reports whether one line of code holds name as a complete member
// access. The byte before it must not be a letter, digit, _, $ or ., and the
// byte after it must not be a letter, digit, _ or $, so state.from does not
// match this.state.from or state.fromDay (S1294).
func jsHasMember(line, name string) bool {
	isName := func(c byte) bool {
		return c == '_' || c == '$' || c >= '0' && c <= '9' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z'
	}
	for i := 0; i < len(line); {
		j := strings.Index(line[i:], name)
		if j < 0 {
			return false
		}
		start := i + j
		end := start + len(name)
		if (start == 0 || !isName(line[start-1]) && line[start-1] != '.') && (end == len(line) || !isName(line[end])) {
			return true
		}
		i = start + 1
	}
	return false
}

// csItems lists the types, constructors, methods and properties of a C# file
// (S1798, adj 1187, adj 1188). It is a line scanner, not a C# parser, so ork
// adds no dependency, as for Python and JavaScript. csCode blanks comments,
// literals and preprocessor lines. Each header between ;, { and } is read in
// the scope it sits in: the file or a namespace, a type body, or another block.
// A constructor or method is named Type.Member, a property the same way, and
// Recv is the innermost type. Fields, events, indexers, operators, delegates
// and local functions are not listed. A brace after an = or => belongs to an
// expression, so it does not open a body and does not end the member (S1798).
func csItems(src string) []item {
	code := csCode(src)
	raw := splitLines(src)
	lineOf := csLineOf(code)
	var items []item
	scopes := []csScope{{kind: csFile, index: -1}}
	start := 0 // the offset where the header being read begins
	// expr counts the braces open inside an expression of that header.
	expr := 0
	for i := 0; i < len(code); i++ {
		c := code[i]
		if c != '{' && c != '}' && c != ';' {
			continue
		}
		if expr > 0 {
			switch c {
			case '{':
				expr++
			case '}':
				expr--
			}
			continue
		}
		top := scopes[len(scopes)-1]
		if c == '{' && csAssigns(code[start:i]) {
			expr = 1 // a lambda or an object initializer, not a body
			continue
		}
		if c == '}' {
			if len(scopes) > 1 {
				if top.index >= 0 {
					items[top.index].End = lineOf(i)
				}
				scopes = scopes[:len(scopes)-1]
			}
			start = i + 1
			continue
		}
		hs := start
		head := code[hs:i]
		start = i + 1
		s := csScope{kind: csBody, index: -1}
		if d, ok := csClassify(head, top, c == '{', code[i+1:]); ok {
			items = append(items, item{Kind: d.kind, Name: d.name, Bare: d.bare, Recv: d.recv,
				Start: csStart(raw, lineOf, hs, head), End: lineOf(i)})
			s.index = len(items) - 1
			if d.kind == "type" {
				s.kind, s.name = csType, d.bare
			}
		} else if top.kind == csFile {
			s.kind = csFile
		}
		if c == '{' {
			scopes = append(scopes, s)
		}
	}
	// A body that never closes ends at the last line.
	for _, s := range scopes {
		if s.index >= 0 {
			items[s.index].End = lineOf(len(code) - 1)
		}
	}
	return items
}

// csRecordHead matches the keyword of a C# record, an optional class or struct
// after it, and the record's name (S1801).
var csRecordHead = regexp.MustCompile(`\brecord\s+(?:(?:class|struct)\s+)?([A-Za-z_]\w*)`)

// csParamItems lists the positional parameters of each C# record as Record.Param,
// with the line of the parameter's name (S1801, adj 1194). It is a line scanner,
// as csItems is. csCode blanks comments, strings and preprocessor lines, so text
// in them is not read as a record. A parameter's name is the last identifier of
// its span before any default value, so an attribute before the type is skipped.
// A record whose list has no closing ) lists no parameters.
func csParamItems(src string) []item {
	code := csCode(src)
	lineOf := csLineOf(code)
	var items []item
	for _, m := range csRecordHead.FindAllStringSubmatchIndex(code, -1) {
		record := code[m[2]:m[3]]
		open := csSkipSpace(code, m[1])
		if open < len(code) && code[open] == '<' {
			open = csSkipSpace(code, csSkipAngle(code, open))
		}
		if open >= len(code) || code[open] != '(' {
			continue
		}
		spans, ok := csParamSpans(code, open+1)
		if !ok {
			continue
		}
		for _, span := range spans {
			name, at, ok := csParamName(code, span[0], span[1])
			if !ok {
				continue
			}
			line := lineOf(at)
			items = append(items, item{Kind: "param", Name: record + "." + name, Bare: name, Recv: record, Start: line, End: line})
		}
	}
	return items
}

// csSkipSpace returns the offset of the first byte at or after i that is not a
// space, tab, carriage return or newline.
func csSkipSpace(code string, i int) int {
	for i < len(code) && strings.IndexByte(" \t\r\n", code[i]) >= 0 {
		i++
	}
	return i
}

// csSkipAngle returns the offset just past the > that closes the < at i, or
// len(code) when a ;, { or } comes before it.
func csSkipAngle(code string, i int) int {
	depth := 0
	for ; i < len(code); i++ {
		switch code[i] {
		case '<':
			depth++
		case '>':
			depth--
			if depth == 0 {
				return i + 1
			}
		case ';', '{', '}':
			return len(code)
		}
	}
	return len(code)
}

// csParamSpans returns the spans of the parameters of a list that starts at from,
// just after its (, split at top-level commas. ok is false when no ) closes the
// list before a ;. A ] } or > with no open bracket is ignored, so a > in a default
// value does not end a parameter. After a top-level =, < and > are operators, not
// brackets, until the next top-level comma: a default such as 1 << 4 or 1 < 2 does
// not open a bracket that never closes.
func csParamSpans(code string, from int) (spans [][2]int, ok bool) {
	depth := 0
	start := from
	inDefault := false
	for i := from; i < len(code); i++ {
		switch code[i] {
		case '(', '[', '{':
			depth++
		case '<':
			if !inDefault {
				depth++
			}
		case ']', '}':
			if depth > 0 {
				depth--
			}
		case '>':
			if !inDefault && depth > 0 {
				depth--
			}
		case ')':
			if depth == 0 {
				return append(spans, [2]int{start, i}), true
			}
			depth--
		case '=':
			if depth == 0 {
				inDefault = true
			}
		case ',':
			if depth == 0 {
				spans = append(spans, [2]int{start, i})
				start = i + 1
				inDefault = false
			}
		case ';':
			return nil, false
		}
	}
	return nil, false
}

// csParamName returns the name of the parameter in code[s:e], the offset where
// the name starts, and ok. The name is the last identifier before a top-level =
// (a default value). ok is false when no type precedes the name, or when the
// name starts with a digit.
func csParamName(code string, s, e int) (string, int, bool) {
	text := code[s:e]
	if eq := csTopLevelByte(text, '='); eq >= 0 {
		text = text[:eq]
	}
	text = strings.TrimRight(text, " \t\r\n")
	name, prefix := csTrailingIdent(text)
	if name == "" || strings.TrimSpace(prefix) == "" || name[0] >= '0' && name[0] <= '9' {
		return "", 0, false
	}
	return name, s + len(prefix), true
}

// csTopLevelByte returns the offset of the first c in s outside any brackets, or
// -1 when there is none.
func csTopLevelByte(s string, c byte) int {
	depth := 0
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case '(', '[', '{', '<':
			depth++
		case ')', ']', '}', '>':
			if depth > 0 {
				depth--
			}
		default:
			if s[i] == c && depth == 0 {
				return i
			}
		}
	}
	return -1
}

// The kinds of scope csItems is in: the file or a namespace, a type body, and
// any other block, such as a method body.
const (
	csFile = iota
	csType
	csBody
)

// csScope is an open brace of csItems. name is the type name of a csType
// scope; index is the item the brace ends, or -1.
type csScope struct {
	kind  int
	name  string
	index int
}

// csDecl is a declaration csClassify found.
type csDecl struct {
	kind, name, bare, recv string
}

var (
	// csTypeDecl matches a type keyword and its name, with an optional class or
	// struct after record (record class and record struct).
	csTypeDecl = regexp.MustCompile(`\b(?:class|struct|interface|enum|record)\s+(?:(?:class|struct)\s+)?([A-Za-z_]\w*)`)
	csWhere    = regexp.MustCompile(`\bwhere\b`)
	csAccessor = regexp.MustCompile(`^\s*(?:\[[^\]]*\]\s*)*(?:(?:private|protected|internal|readonly)\s+)*(?:get|set|init)\b`)
	// csSkipWord marks a header that declares an operator or a delegate.
	csSkipWord = regexp.MustCompile(`\b(?:operator|delegate)\b`)
)

// csClassify reads the header that ends at a { (brace true) or a ; in the scope
// top. after is the code that follows the {. A type is declared in a file, a
// namespace or a type body. A member is declared only in a type body.
func csClassify(head string, top csScope, brace bool, after string) (csDecl, bool) {
	if top.kind == csBody {
		return csDecl{}, false
	}
	masked := csMask(head)
	arrow := strings.Index(masked, "=>")
	part := masked
	if arrow >= 0 {
		part = masked[:arrow]
	}
	if loc := csWhere.FindStringIndex(part); loc != nil {
		part = part[:loc[0]]
	}
	part = csCutColon(part) // a base list or a constructor initializer
	if m := csTypeDecl.FindStringSubmatch(part); m != nil {
		return csDecl{kind: "type", name: m[1], bare: m[1]}, true
	}
	if top.kind != csType {
		return csDecl{}, false
	}
	if strings.Contains(part, "=") {
		return csDecl{}, false // a field, or a value with a call or lambda
	}
	part = strings.TrimSpace(part)
	if strings.HasSuffix(part, ")") {
		open := strings.LastIndexByte(part, '(')
		if open < 0 {
			return csDecl{}, false
		}
		before := strings.TrimSpace(part[:open])
		if strings.HasSuffix(before, ">") {
			before = csGenericHead(before)
		}
		name, prefix := csTrailingIdent(before)
		if name == "" || csSkipWord.MatchString(prefix) || strings.HasSuffix(strings.TrimSpace(prefix), "~") {
			return csDecl{}, false
		}
		return csDecl{kind: "method", name: top.name + "." + name, bare: name, recv: top.name}, true
	}
	name, prefix := csTrailingIdent(part)
	if name == "" || csSkipWord.MatchString(prefix) {
		return csDecl{}, false
	}
	if arrow < 0 && (!brace || !csAccessor.MatchString(after)) {
		return csDecl{}, false // a field, or an indexer or event accessor
	}
	return csDecl{kind: "property", name: top.name + "." + name, bare: name, recv: top.name}, true
}

// csStart is the first line of the declaration whose header head begins at
// offset hs of the code: its first code line, moved up over the /// lines
// directly above it, which csCode blanks (S1798). Attributes are already in the
// header, so a [ line above is another declaration and is not moved over.
func csStart(raw []string, lineOf func(int) int, hs int, head string) int {
	line := lineOf(hs + len(head) - len(strings.TrimLeft(head, " \t\r\n")))
	for line > 1 && strings.HasPrefix(strings.TrimSpace(raw[line-2]), "///") {
		line--
	}
	return line
}

// csAssigns reports whether the header h has an = or => outside its parentheses
// and brackets, so a { after it opens an expression, not a body (S1798).
func csAssigns(h string) bool {
	m := csMask(h)
	for i := 0; i < len(m); i++ {
		if m[i] != '=' {
			continue
		}
		if i > 0 && strings.IndexByte("=!<>", m[i-1]) >= 0 {
			continue // the second byte of ==, !=, <= or >=
		}
		if i+1 < len(m) && m[i+1] == '=' {
			i++ // the first byte of ==
			continue
		}
		return true
	}
	return false
}

// csCutColon is s cut before its first single colon, which starts a base list
// or a constructor initializer. A :: is part of a name, as in global::Foo.
func csCutColon(s string) string {
	for i := 0; i < len(s); i++ {
		if s[i] != ':' {
			continue
		}
		if i+1 < len(s) && s[i+1] == ':' {
			i++
			continue
		}
		return s[:i]
	}
	return s
}

// csMask is s with the text inside each outer () and [] blanked, so only the
// text outside the parameter lists, attribute lists and brackets is read as the
// declaration.
func csMask(s string) string {
	b := []byte(s)
	depth := 0
	for i, c := range b {
		switch c {
		case '(', '[':
			depth++
			if depth > 1 {
				b[i] = ' '
			}
		case ')', ']':
			if depth > 1 {
				b[i] = ' '
			}
			if depth > 0 {
				depth--
			}
		default:
			if depth > 0 {
				b[i] = ' '
			}
		}
	}
	return string(b)
}

// csGenericHead is s without its trailing <...> type arguments, or s itself
// when they do not balance.
func csGenericHead(s string) string {
	depth := 0
	for j := len(s) - 1; j >= 0; j-- {
		switch s[j] {
		case '>':
			depth++
		case '<':
			depth--
			if depth == 0 {
				return strings.TrimSpace(s[:j])
			}
		}
	}
	return s
}

// csTrailingIdent splits s into its trailing identifier and the text before it.
// The identifier is empty when s does not end in one.
func csTrailingIdent(s string) (string, string) {
	i := len(s)
	for i > 0 && csIdentByte(s[i-1]) {
		i--
	}
	return s[i:], s[:i]
}

func csIdentByte(c byte) bool {
	return c == '_' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9'
}

// csCode is src with comments, string and char literals and preprocessor lines
// blanked to spaces. Newlines stay, so a line number is the same in both
// (S1798). A verbatim string may span lines, and so may a raw string.
func csCode(src string) string {
	b := []byte(src)
	blank := func(j int) {
		if b[j] != '\n' {
			b[j] = ' '
		}
	}
	// A preprocessor line holds no code. Blanking it first keeps a directive
	// from opening a string or a comment.
	for i := 0; i < len(b); {
		j := i
		for j < len(b) && b[j] != '\n' {
			j++
		}
		k := i
		for k < j && (b[k] == ' ' || b[k] == '\t') {
			k++
		}
		if k < j && b[k] == '#' {
			for m := i; m < j; m++ {
				blank(m)
			}
		}
		i = j + 1
	}
	const (
		plain = iota
		lineComment
		blockComment
		quoted   // "..." or $"...": escapes; a line end closes it
		verbatim // @"...": a doubled quote is one quote
		raw      // """...""": closed by the same run of quotes
		char     // '...'
	)
	state, rawQuotes := plain, 0
	for i := 0; i < len(b); i++ {
		c := b[i]
		var next byte
		if i+1 < len(b) {
			next = b[i+1]
		}
		switch state {
		case plain:
			switch {
			case c == '/' && next == '/':
				state = lineComment
				blank(i)
				blank(i + 1)
				i++
			case c == '/' && next == '*':
				state = blockComment
				blank(i)
				blank(i + 1)
				i++
			case c == '"' && next == '"' && i+2 < len(b) && b[i+2] == '"':
				n := 0
				for i+n < len(b) && b[i+n] == '"' {
					n++
				}
				rawQuotes, state = n, raw
				for j := 0; j < n; j++ {
					blank(i + j)
				}
				i += n - 1
			case c == '@':
				// A verbatim string, also @$"...": a backslash is not an escape.
				// A $"..." string is read as an ordinary one.
				j := i
				for j < len(b) && (b[j] == '@' || b[j] == '$') {
					j++
				}
				if j < len(b) && b[j] == '"' {
					state = verbatim
					for k := i; k <= j; k++ {
						blank(k)
					}
					i = j
				}
			case c == '"':
				state = quoted
				blank(i)
			case c == '\'':
				state = char
				blank(i)
			}
		case lineComment:
			if c == '\n' {
				state = plain
			} else {
				blank(i)
			}
		case blockComment:
			if c == '*' && next == '/' {
				state = plain
				blank(i)
				blank(i + 1)
				i++
			} else {
				blank(i)
			}
		case quoted:
			switch {
			case c == '\\' && next != '\n':
				blank(i)
				blank(i + 1)
				i++
			case c == '"' || c == '\n':
				blank(i)
				state = plain
			default:
				blank(i)
			}
		case verbatim:
			switch {
			case c == '"' && next == '"':
				blank(i)
				blank(i + 1)
				i++
			case c == '"':
				blank(i)
				state = plain
			default:
				blank(i)
			}
		case raw:
			if c != '"' {
				blank(i)
				continue
			}
			n := 0
			for i+n < len(b) && b[i+n] == '"' {
				n++
			}
			for j := 0; j < n; j++ {
				blank(i + j)
			}
			if n >= rawQuotes {
				state = plain
			}
			i += n - 1
		case char:
			switch {
			case c == '\\' && next != '\n':
				blank(i)
				blank(i + 1)
				i++
			case c == '\'' || c == '\n':
				blank(i)
				state = plain
			default:
				blank(i)
			}
		}
	}
	return string(b)
}

// csLineOf returns a function from a byte offset of s to its 1-based line.
func csLineOf(s string) func(int) int {
	starts := []int{0}
	for i := 0; i < len(s); i++ {
		if s[i] == '\n' {
			starts = append(starts, i+1)
		}
	}
	return func(pos int) int {
		return sort.SearchInts(starts, pos+1)
	}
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

// goValues finds package-level var and const names without changing outlines
// used by Outline, Refs and Changed (S896).
func goValues(filename string, src []byte) []item {
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, filename, src, parser.ParseComments|parser.SkipObjectResolution)
	errAt := 0
	if err != nil {
		var list scanner.ErrorList
		if errorsAsList(err, &list) && len(list) > 0 {
			errAt = list[0].Pos.Line
		} else {
			errAt = 1
		}
	}
	if file == nil {
		return nil
	}
	var items []item
	for _, decl := range file.Decls {
		d, ok := decl.(*ast.GenDecl)
		if !ok || (d.Tok != token.VAR && d.Tok != token.CONST) {
			continue
		}
		for _, s := range d.Specs {
			spec, ok := s.(*ast.ValueSpec)
			if !ok {
				continue
			}
			start, end, doc := spec.Pos(), spec.End(), spec.Doc
			if !d.Lparen.IsValid() {
				start, end, doc = d.Pos(), d.End(), d.Doc
			}
			if doc != nil {
				start = doc.Pos()
			}
			first := lineAt(fset, start)
			if errAt != 0 && first >= errAt {
				continue
			}
			for _, name := range spec.Names {
				if name.Name != "_" {
					items = append(items, item{Kind: d.Tok.String(), Name: name.Name, Bare: name.Name, Start: first, End: lineAt(fset, end)})
				}
			}
		}
	}
	return items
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

// A Markdown range whose containing section is at least paragraphSectionMin
// lines and more than paragraphSectionRatio times the range also gets the
// paragraph that holds it, or starts nearest it (S898, S1060). The same size
// thresholds apply to Go statement blocks (S1001).
const (
	paragraphSectionMin   = 30
	paragraphSectionRatio = 3
)

// mdBlock is a blank-line separated block of Markdown lines (S898).
type mdBlock struct {
	start, end int
	first      string
}

// mdBlocks splits lines from to to (1-based, inclusive) into blocks. A blank
// line ends a block, a heading is a block of its own, and a fenced block runs
// to its closing fence, blank lines included (S898).
func mdBlocks(lines []string, from, to int) []mdBlock {
	var blocks []mdBlock
	open := false
	var fence byte
	fenceLen := 0
	add := func(n int, line string) {
		if !open {
			blocks = append(blocks, mdBlock{start: n, end: n, first: strings.TrimLeft(line, " \t")})
			open = true
			return
		}
		blocks[len(blocks)-1].end = n
	}
	for n := max(from, 1); n <= to && n <= len(lines); n++ {
		line := lines[n-1]
		if fence != 0 {
			add(n, line)
			if c, ch, rest, ok := fenceMark(line); ok && ch == fence && c >= fenceLen && rest == "" {
				fence = 0
				fenceLen = 0
			}
			continue
		}
		if strings.TrimLeft(line, " \t") == "" {
			open = false
			continue
		}
		if c, ch, _, ok := fenceMark(line); ok {
			fence = ch
			fenceLen = c
			add(n, line)
			continue
		}
		if _, _, ok := atx(line); ok {
			open = false
			add(n, line)
			open = false
			continue
		}
		add(n, line)
	}
	return blocks
}

// nearestBlock prefers a block holding the whole range (S1060), otherwise
// the closest start. A tie keeps the block starting at or after start (S898).
func nearestBlock(blocks []mdBlock, start, end int) (mdBlock, bool) {
	var best mdBlock
	found := false
	bestDist := 0
	for _, b := range blocks {
		if b.start <= start && end <= b.end {
			return b, true
		}
		d := b.start - start
		if d < 0 {
			d = -d
		}
		if !found || d < bestDist || (d == bestDist && b.start >= start) {
			best, bestDist, found = b, d, true
		}
	}
	return best, found
}

// innermostStmt finds the smallest compound statement holding the range,
// preferring a later start on ties (S1001).
func innermostStmt(src []byte, start, end int) (s, e int, first string, ok bool) {
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, "", src, 0)
	if err != nil {
		return 0, 0, "", false
	}
	ast.Inspect(f, func(n ast.Node) bool {
		switch n.(type) {
		case *ast.IfStmt, *ast.ForStmt, *ast.RangeStmt, *ast.SwitchStmt,
			*ast.TypeSwitchStmt, *ast.SelectStmt, *ast.CaseClause, *ast.CommClause, *ast.FuncLit:
			ns, ne := fset.Position(n.Pos()).Line, fset.Position(n.End()).Line
			if ns <= start && end <= ne && (!ok || ne-ns < e-s || (ne-ns == e-s && ns > s)) {
				s, e, ok = ns, ne, true
			}
		}
		return true
	})
	if ok {
		first = blockText(strings.TrimSpace(splitLines(string(src))[s-1]))
	}
	return
}

// blockText cuts s to its first 60 runes, plus ... when it is longer (S898).
func blockText(s string) string {
	r := []rune(s)
	if len(r) <= 60 {
		return s
	}
	return string(r[:60]) + "..."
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

func renderOutline(rel string, nlines int, items []item, errText string, limit int) (string, outlineDoc, int) {
	code := 0
	if errText != "" {
		code = 1
	}
	shown := items
	cut := 0
	room := limit - 1
	if errText != "" {
		room--
	}
	if len(shown) > room {
		if errText == "" {
			room = limit - 2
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

// ChangedInput is one `ork api changed` join. Diff is a `git diff -U0` patch.
// Untracked paths are repository paths from `git ls-files`, in that order.
type ChangedInput struct {
	Root      string
	Git       string
	Timeout   time.Duration
	Base      string
	MergeBase string
	Diff      string
	Untracked []string
}

type changedItemDoc struct {
	Kind    string `json:"kind"`
	Name    string `json:"name"`
	Start   int    `json:"start"`
	End     int    `json:"end"`
	Deleted bool   `json:"deleted,omitempty"`
}

type changedFileDoc struct {
	Path  string           `json:"path"`
	Items []changedItemDoc `json:"items"`
}

type changedDoc struct {
	Base      string           `json:"base"`
	MergeBase string           `json:"merge_base"`
	Files     []changedFileDoc `json:"files"`
	Cut       int              `json:"cut"`
	Note      string           `json:"note,omitempty"`
}

type patchFile struct {
	path      string
	oldNull   bool
	newNull   bool
	untracked bool
	oldLines  map[int]struct{}
	newLines  map[int]struct{}
}

type changedHit struct {
	item    item
	deleted bool
}

type changedBuilt struct {
	path  string
	items []changedHit
	notes []string
	bad   bool
}

type changedRow struct {
	text string
	file int
	item int
}

var hunkHead = regexp.MustCompile(`^@@ -(\d+)(?:,(\d+))? \+(\d+)(?:,(\d+))? @@`)

// Changed joins diff hunks with the outlines they overlap. The text is at most
// 150 lines. The exit code is 1 when a Go file does not parse or git show
// fails, and 0 for no changes, a cut and a path outside the working directory.
func Changed(ctx context.Context, in ChangedInput) (any, string, int) {
	files := parseDiff(in.Diff)
	seen := map[string]bool{}
	for _, f := range files {
		seen[f.path] = true
	}
	for _, path := range in.Untracked {
		if path == "" || seen[path] {
			continue
		}
		files = append(files, patchFile{
			path: path, oldNull: true, untracked: true,
			oldLines: map[int]struct{}{}, newLines: map[int]struct{}{},
		})
	}
	built := make([]changedBuilt, 0, len(files))
	code := 0
	for _, f := range files {
		one, c, errText := buildChanged(ctx, in, f)
		if errText != "" {
			return nil, errText, 1
		}
		if c != 0 {
			code = 1
		}
		built = append(built, one)
	}
	return renderChanged(in.Base, in.MergeBase, built, code)
}

func isRenderPath(p string) bool {
	return strings.HasPrefix(p, ".slicer/render/") || strings.Contains(p, "/.slicer/render/")
}

func buildChanged(ctx context.Context, in ChangedInput, f patchFile) (changedBuilt, int, string) {
	out := changedBuilt{path: f.path}
	if isRenderPath(f.path) {
		return out, 0, ""
	}
	code := 0
	var newOutline []item
	if !f.newNull {
		abs, _, locCode, msg := locate(in.Root, f.path)
		switch locCode {
		case 2:
			out.notes = append(out.notes, strings.TrimRight(msg, "\n"))
		case 0:
			if ext(abs) == ".go" || ext(abs) == ".md" || ext(abs) == ".cs" {
				src, err := os.ReadFile(abs)
				if err != nil {
					out.notes = append(out.notes, err.Error())
					code = 1
					break
				}
				if f.untracked {
					n := lineCount(string(src))
					for i := 1; i <= n; i++ {
						f.newLines[i] = struct{}{}
					}
				}
				items, errText := itemsOf(abs, src)
				newOutline = items
				if errText != "" {
					out.notes = append(out.notes, strings.TrimRight(errText, "\n"))
					code = 1
				}
			}
		default:
			out.notes = append(out.notes, strings.TrimRight(msg, "\n"))
			code = 1
		}
	}
	// A pure deletion has a new-side count of 0, so the surviving item's range
	// contains no new-side line. Keep that new item, without deleted, when the
	// old outline still has the same kind and name on a changed line.
	keep := map[string]bool{}
	if !f.oldNull && (ext(f.path) == ".go" || ext(f.path) == ".md" || ext(f.path) == ".cs") {
		src, missing, err := gitShow(ctx, in.Git, in.Root, in.Timeout, in.MergeBase, f.path)
		if err != nil {
			return changedBuilt{}, 1, "git show: " + err.Error() + "\n"
		}
		if !missing {
			items, errText := itemsOf(f.path, src)
			present := map[string]bool{}
			for _, it := range newOutline {
				present[it.Kind+"\n"+it.Name] = true
			}
			for _, hit := range hitsOf(items, f.oldLines, true) {
				key := hit.item.Kind + "\n" + hit.item.Name
				if present[key] {
					keep[key] = true
					continue
				}
				out.items = append(out.items, hit)
			}
			if errText != "" {
				out.notes = append(out.notes, strings.TrimRight(errText, "\n"))
				code = 1
			}
		}
	}
	var fresh []changedHit
	for _, it := range newOutline {
		key := it.Kind + "\n" + it.Name
		if !overlaps(it, f.newLines) && !keep[key] {
			continue
		}
		fresh = append(fresh, changedHit{item: it, deleted: false})
	}
	out.items = append(fresh, out.items...)
	return out, code, ""
}

func hitsOf(items []item, lines map[int]struct{}, deleted bool) []changedHit {
	var out []changedHit
	for _, it := range items {
		if !overlaps(it, lines) {
			continue
		}
		out = append(out, changedHit{item: it, deleted: deleted})
	}
	return out
}

func overlaps(it item, lines map[int]struct{}) bool {
	for n := it.Start; n <= it.End; n++ {
		if _, ok := lines[n]; ok {
			return true
		}
	}
	return false
}

func gitShow(ctx context.Context, gitBin, root string, timeout time.Duration, rev, path string) ([]byte, bool, error) {
	if gitBin == "" {
		gitBin = "git"
	}
	res, err := clirun.Run(ctx, clirun.Call{
		Bin: gitBin, Args: []string{"show", rev + ":" + path}, Dir: root, Timeout: timeout,
	})
	if err == nil {
		return res.Stdout, false, nil
	}
	var exitErr *clirun.ExitError
	if errors.As(err, &exitErr) && exitErr.Result.ExitCode == 128 {
		return nil, true, nil
	}
	return nil, false, err
}

func renderChanged(base, merge string, files []changedBuilt, code int) (any, string, int) {
	rows := []changedRow{{text: "base " + base, file: -1, item: -1}, {text: "merge-base " + merge, file: -1, item: -1}}
	if len(files) == 0 {
		rows = append(rows, changedRow{text: "no changes", file: -1, item: -1})
	}
	for i, f := range files {
		rows = append(rows, changedRow{text: f.path, file: i, item: -1})
		for j, hit := range f.items {
			line := fmt.Sprintf("%d-%d  %s  %s", hit.item.Start, hit.item.End, hit.item.Kind, hit.item.Name)
			if hit.deleted {
				line += "  deleted"
			}
			rows = append(rows, changedRow{text: line, file: i, item: j})
		}
		for _, note := range f.notes {
			if note == "" {
				continue
			}
			rows = append(rows, changedRow{text: note, file: i, item: -1})
		}
	}
	cut := 0
	shown := rows
	if len(rows) > maxLines {
		cut = len(rows) - (maxLines - 1)
		shown = append(append([]changedRow{}, rows[:maxLines-1]...), changedRow{text: fmt.Sprintf("cut: %d lines omitted", cut), file: -1, item: -1})
	}
	docs := make([]changedFileDoc, 0)
	index := map[int]int{}
	for _, row := range shown {
		if row.file < 0 {
			continue
		}
		n, ok := index[row.file]
		if !ok {
			n = len(docs)
			index[row.file] = n
			docs = append(docs, changedFileDoc{Path: files[row.file].path, Items: []changedItemDoc{}})
		}
		if row.item < 0 {
			continue
		}
		hit := files[row.file].items[row.item]
		docs[n].Items = append(docs[n].Items, changedItemDoc{
			Kind: hit.item.Kind, Name: hit.item.Name, Start: hit.item.Start, End: hit.item.End, Deleted: hit.deleted,
		})
	}
	if docs == nil {
		docs = []changedFileDoc{}
	}
	doc := changedDoc{Base: base, MergeBase: merge, Files: docs, Cut: cut}
	if len(files) == 0 {
		doc.Note = "no changes"
	}
	var b strings.Builder
	for _, row := range shown {
		b.WriteString(row.text)
		b.WriteByte('\n')
	}
	return doc, b.String(), code
}

func parseDiff(patch string) []patchFile {
	var out []patchFile
	var cur *patchFile
	inHunk := false
	for _, line := range strings.Split(patch, "\n") {
		if rest, ok := strings.CutPrefix(line, "diff --git "); ok {
			_, path, ok := headerPaths(rest)
			if !ok {
				path = ""
			}
			out = append(out, patchFile{path: path, oldLines: map[int]struct{}{}, newLines: map[int]struct{}{}})
			cur = &out[len(out)-1]
			inHunk = false
			continue
		}
		if cur == nil {
			continue
		}
		if !inHunk {
			if ok, null := devNull(line, "--- "); ok {
				cur.oldNull = null
				continue
			}
			if ok, null := devNull(line, "+++ "); ok {
				cur.newNull = null
				continue
			}
		}
		m := hunkHead.FindStringSubmatch(line)
		if m == nil {
			continue
		}
		inHunk = true
		addSpan(cur.oldLines, m[1], m[2])
		addSpan(cur.newLines, m[3], m[4])
	}
	return out
}

func headerPaths(rest string) (string, string, bool) {
	a, rest, ok := oneGitPath(rest)
	if !ok {
		return "", "", false
	}
	b, _, ok := oneGitPath(strings.TrimLeft(rest, " "))
	if !ok {
		return a, a, true
	}
	return a, b, true
}

func oneGitPath(s string) (string, string, bool) {
	if s == "" {
		return "", "", false
	}
	if s[0] == '"' {
		u, rest, ok := unquoteGitToken(s)
		if !ok {
			return "", "", false
		}
		return stripAB(u), rest, true
	}
	i := strings.IndexByte(s, ' ')
	if i < 0 {
		return stripAB(s), "", true
	}
	return stripAB(s[:i]), s[i:], true
}

func unquoteGitToken(s string) (string, string, bool) {
	i := 1
	for i < len(s) {
		if s[i] == '\\' {
			if i+1 >= len(s) {
				return "", s, false
			}
			i += 2
			continue
		}
		if s[i] == '"' {
			u, err := strconv.Unquote(s[:i+1])
			if err != nil {
				return "", s, false
			}
			return u, s[i+1:], true
		}
		i++
	}
	return "", s, false
}

func stripAB(p string) string {
	if rest, ok := strings.CutPrefix(p, "a/"); ok {
		return rest
	}
	if rest, ok := strings.CutPrefix(p, "b/"); ok {
		return rest
	}
	return p
}

func devNull(line, prefix string) (bool, bool) {
	tok, ok := strings.CutPrefix(line, prefix)
	if !ok {
		return false, false
	}
	if i := strings.IndexByte(tok, '\t'); i >= 0 {
		tok = tok[:i]
	}
	tok = strings.TrimSpace(tok)
	if strings.HasPrefix(tok, `"`) {
		if u, _, ok := unquoteGitToken(tok); ok {
			tok = u
		}
	}
	return true, tok == "/dev/null"
}

func addSpan(dst map[int]struct{}, start, count string) {
	s, err := strconv.Atoi(start)
	if err != nil {
		return
	}
	n := 1
	if count != "" {
		n, err = strconv.Atoi(count)
		if err != nil {
			return
		}
	}
	for i := 0; i < n; i++ {
		dst[s+i] = struct{}{}
	}
}
