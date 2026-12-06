// SPDX-License-Identifier: GPL-3.0-or-later

package cli

import (
	"html"
	"strings"
	"testing"
)

// TestPageText checks the text render of a page (S1284, adj 977): head, script,
// style, noscript and hidden parts are dropped, a chart is one line, a table row
// is its cells joined by " | ", and entities are unescaped.
func TestPageText(t *testing.T) {
	page := "<!doctype html><html><head><title>T</title><style>p{}</style></head><body><main><h1>Relay</h1><p>A &amp; B<br>C</p><noscript><meta http-equiv=\"refresh\"></noscript><section hidden><p>gone</p></section><h2>Landings</h2><svg viewBox=\"0 0 1 1\" aria-label=\"Landings per hour\"><rect/><svg><g></g></svg></svg><table><tr><th>Vendor</th><th>Now</th></tr><tr><td>grok</td><td><strong>out</strong>: rate limit</td></tr></table><ul><li>one</li><li>two</li></ul><script id=\"d\" type=\"application/json\">{\"a\":\"<p>\"}</script><script>if(a<b){}</script></main></body></html>"
	want := "# Relay\nA & B\nC\n## Landings\n[chart: Landings per hour]\nVendor | Now\ngrok | out: rate limit\n- one\n- two\n"
	if got := pageText(page); got != want {
		t.Errorf("pageText = %q, want %q", got, want)
	}
}

// An empty cell keeps its column, so a row of the dashboard tables still lines up
// with its header (S1284, adj 977). A row of only empty cells is dropped.
func TestPageTextKeepsEmptyCells(t *testing.T) {
	page := "<table><tr><th>A</th><th>B</th><th>C</th></tr><tr><td>1</td><td></td><td>3</td></tr><tr><td></td><td></td></tr><tr><td>x<td>y</table>"
	want := "A | B | C\n1 |  | 3\nx | y\n"
	if got := pageText(page); got != want {
		t.Errorf("pageText = %q, want %q", got, want)
	}
}

// Adjacent buttons and options do not run together (S1284, adj 977).
func TestPageTextSeparatesControls(t *testing.T) {
	page := "<div><button>24 h</button><button>7 d</button><select><option>All</option><option>alpha</option></select></div><p>a<button>b</button>c</p>"
	want := "24 h 7 d All alpha\na b c\n"
	if got := pageText(page); got != want {
		t.Errorf("pageText = %q, want %q", got, want)
	}
}

// pageText renders an HTML page as plain text for the UI pass (S1284, adj 977):
// no markup, script or style. It drops head, script, style, noscript, template
// and any element with the attribute hidden, whole and nested; it writes each
// svg as one "[chart: LABEL]" line; it breaks lines at block elements and br,
// marks headings and list items, and joins the cells of a table row with " | ".
// It is a small scanner for the pages ork writes, not an HTML parser.
func pageText(page string) string {
	var p textPage
	i := 0
	for i < len(page) {
		lt := strings.IndexByte(page[i:], '<')
		if lt < 0 {
			p.text(page[i:])
			break
		}
		p.text(page[i : i+lt])
		i += lt
		if strings.HasPrefix(page[i:], "<!--") {
			end := strings.Index(page[i+4:], "-->")
			if end < 0 {
				break
			}
			i += 4 + end + 3
			continue
		}
		tag, ok := readTag(page, i)
		if !ok {
			p.text("<")
			i++
			continue
		}
		i = tag.end
		switch {
		case tag.other:
		case tag.closing:
			p.closeTag(tag.name)
		case tag.name == "script" || tag.name == "style":
			i = skipRaw(page, i, tag.name)
		case droppedTag(tag):
			if !tag.selfClosing && !voidTags[tag.name] {
				i = skipElement(page, i, tag.name)
			}
		case tag.name == "svg":
			p.chart(tag.attr("aria-label"))
			if !tag.selfClosing {
				i = skipElement(page, i, tag.name)
			}
		default:
			p.openTag(tag.name)
		}
	}
	return p.result()
}

// pageTag is one tag the scanner read: its lower-case name, whether it closes or
// self-closes, its attributes, and the offset after its ">". other is a comment,
// doctype or processing instruction.
type pageTag struct {
	name        string
	closing     bool
	selfClosing bool
	other       bool
	attrs       [][2]string
	end         int
}

// attr is the value of the named attribute, or "".
func (t pageTag) attr(name string) string {
	for _, a := range t.attrs {
		if a[0] == name {
			return a[1]
		}
	}
	return ""
}

// has reports whether the tag carries the named attribute, with or without a value.
func (t pageTag) has(name string) bool {
	for _, a := range t.attrs {
		if a[0] == name {
			return true
		}
	}
	return false
}

func isTagLetter(c byte) bool { return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' }

func isTagSpace(c byte) bool { return c == ' ' || c == '\t' || c == '\n' || c == '\r' || c == '\f' }

// readTag reads the tag that starts at s[i], which is "<". It reports false when
// the "<" is text, as in "a < b". A quoted attribute value may hold a ">".
func readTag(s string, i int) (pageTag, bool) {
	if i+1 >= len(s) {
		return pageTag{}, false
	}
	var tag pageTag
	j := i + 1
	switch c := s[j]; {
	case c == '!' || c == '?':
		tag.other = true
		if k := strings.IndexByte(s[j:], '>'); k >= 0 {
			tag.end = j + k + 1
		} else {
			tag.end = len(s)
		}
		return tag, true
	case c == '/':
		tag.closing = true
		j++
		if j >= len(s) || !isTagLetter(s[j]) {
			return pageTag{}, false
		}
	case !isTagLetter(c):
		return pageTag{}, false
	}
	start := j
	for j < len(s) && !isTagSpace(s[j]) && s[j] != '>' && s[j] != '/' {
		j++
	}
	tag.name = strings.ToLower(s[start:j])
	for {
		for j < len(s) && isTagSpace(s[j]) {
			j++
		}
		if j >= len(s) {
			break
		}
		if s[j] == '>' {
			j++
			break
		}
		if s[j] == '/' {
			if j+1 < len(s) && s[j+1] == '>' {
				tag.selfClosing = true
				j += 2
				break
			}
			j++
			continue
		}
		start = j
		for j < len(s) && !isTagSpace(s[j]) && s[j] != '=' && s[j] != '>' && s[j] != '/' {
			j++
		}
		name := strings.ToLower(s[start:j])
		for j < len(s) && isTagSpace(s[j]) {
			j++
		}
		value := ""
		if j < len(s) && s[j] == '=' {
			j++
			for j < len(s) && isTagSpace(s[j]) {
				j++
			}
			if j < len(s) && (s[j] == '"' || s[j] == '\'') {
				quote := s[j]
				if k := strings.IndexByte(s[j+1:], quote); k >= 0 {
					value = s[j+1 : j+1+k]
					j += k + 2
				} else {
					value = s[j+1:]
					j = len(s)
				}
			} else {
				start = j
				for j < len(s) && !isTagSpace(s[j]) && s[j] != '>' {
					j++
				}
				value = s[start:j]
			}
		}
		if name != "" {
			tag.attrs = append(tag.attrs, [2]string{name, html.UnescapeString(value)})
		}
	}
	tag.end = j
	return tag, true
}

// voidTags are the elements that never have content or a closing tag.
var voidTags = map[string]bool{"area": true, "base": true, "br": true, "col": true, "embed": true, "hr": true, "img": true, "input": true, "link": true, "meta": true, "source": true, "track": true, "wbr": true}

// droppedTag reports whether the element is left out of the text whole.
func droppedTag(t pageTag) bool {
	switch t.name {
	case "head", "script", "style", "noscript", "template":
		return true
	}
	return t.has("hidden")
}

// indexCloseTag is the offset of the first "</name" at or after i, matched
// without regard to case, or -1.
func indexCloseTag(s string, i int, name string) int {
	for {
		k := strings.Index(s[i:], "</")
		if k < 0 {
			return -1
		}
		i += k
		if i+2+len(name) <= len(s) && strings.EqualFold(s[i+2:i+2+len(name)], name) {
			return i
		}
		i += 2
	}
}

// skipRaw is the offset after the closing tag of a script or style element whose
// open tag ends at i. Its content is raw text, so a "<" in it is not a tag.
func skipRaw(s string, i int, name string) int {
	k := indexCloseTag(s, i, name)
	if k < 0 {
		return len(s)
	}
	if e := strings.IndexByte(s[k:], '>'); e >= 0 {
		return k + e + 1
	}
	return len(s)
}

// skipElement is the offset after the closing tag that matches the open tag of
// name that ended at i, counting nested elements of the same name.
func skipElement(s string, i int, name string) int {
	depth := 1
	for i < len(s) {
		lt := strings.IndexByte(s[i:], '<')
		if lt < 0 {
			return len(s)
		}
		i += lt
		if strings.HasPrefix(s[i:], "<!--") {
			end := strings.Index(s[i+4:], "-->")
			if end < 0 {
				return len(s)
			}
			i += 4 + end + 3
			continue
		}
		tag, ok := readTag(s, i)
		if !ok {
			i++
			continue
		}
		i = tag.end
		switch {
		case tag.other:
		case !tag.closing && (tag.name == "script" || tag.name == "style"):
			i = skipRaw(s, i, tag.name)
		case tag.name != name:
		case tag.closing:
			depth--
			if depth == 0 {
				return i
			}
		case !tag.selfClosing:
			depth++
		}
	}
	return len(s)
}

// blockTags end the current line where they open and where they close.
var blockTags = map[string]bool{"p": true, "div": true, "section": true, "main": true, "header": true, "footer": true, "table": true, "thead": true, "tbody": true, "tfoot": true, "tr": true, "ul": true, "ol": true, "li": true, "details": true, "summary": true, "h1": true, "h2": true, "h3": true, "h4": true, "h5": true, "h6": true}

// spaceTags are the controls of the page. They stay on the line, with a space on
// each side, so that adjacent buttons and options do not run together.
var spaceTags = map[string]bool{"button": true, "label": true, "option": true, "select": true}

// textPage collects the lines of pageText. In a table row the cells collect in
// place of lines, and a line break inside a cell is a space.
type textPage struct {
	lines  []string
	cur    strings.Builder
	prefix string
	inRow  bool
	inCell bool
	cells  []string
}

func (p *textPage) text(s string) { p.cur.WriteString(html.UnescapeString(s)) }

// endLine writes the current text as a line, with its pending marker, unless it
// is empty.
func (p *textPage) endLine() {
	line := strings.Join(strings.Fields(p.cur.String()), " ")
	p.cur.Reset()
	if line != "" {
		p.lines = append(p.lines, p.prefix+line)
	}
	p.prefix = ""
}

func (p *textPage) breakLine() {
	if p.inRow {
		p.cur.WriteByte(' ')
		return
	}
	p.endLine()
}

// cellBreak ends the current cell of a row. An empty cell stays, so the cells
// that follow keep their columns; a row whose cells are all empty is dropped.
// Text in a row outside a cell is dropped.
func (p *textPage) cellBreak() {
	cell := strings.Join(strings.Fields(p.cur.String()), " ")
	p.cur.Reset()
	if p.inCell {
		p.cells = append(p.cells, cell)
	}
}

// openCell ends the previous cell and starts the next one.
func (p *textPage) openCell() {
	if !p.inRow {
		p.cur.WriteByte(' ')
		return
	}
	p.cellBreak()
	p.inCell = true
}

// closeCell ends the current cell; text after it, before the next cell, is not
// a cell of its own.
func (p *textPage) closeCell() {
	if !p.inRow {
		p.cur.WriteByte(' ')
		return
	}
	p.cellBreak()
	p.inCell = false
}

func (p *textPage) finishRow() {
	if !p.inRow {
		return
	}
	p.cellBreak()
	p.inRow, p.inCell = false, false
	if line := strings.TrimSpace(strings.Join(p.cells, " | ")); strings.Trim(line, "| ") != "" {
		p.lines = append(p.lines, line)
	}
	p.cells = nil
}

func (p *textPage) chart(label string) {
	label = strings.Join(strings.Fields(label), " ")
	line := "[chart]"
	if label != "" {
		line = "[chart: " + label + "]"
	}
	if p.inRow {
		p.cur.WriteString(" " + line + " ")
		return
	}
	p.endLine()
	p.lines = append(p.lines, line)
}

func (p *textPage) openTag(name string) {
	switch {
	case name == "br":
		p.breakLine()
	case name == "td" || name == "th":
		p.openCell()
	case name == "tr":
		p.finishRow()
		p.endLine()
		p.inRow = true
	case spaceTags[name]:
		p.cur.WriteByte(' ')
	case blockTags[name]:
		if name == "table" || name == "thead" || name == "tbody" || name == "tfoot" {
			p.finishRow()
		}
		p.breakLine()
		if p.inRow {
			return
		}
		switch name {
		case "h1":
			p.prefix = "# "
		case "h2", "h3", "h4", "h5", "h6":
			p.prefix = "## "
		case "li":
			p.prefix = "- "
		}
	}
}

func (p *textPage) closeTag(name string) {
	switch {
	case name == "td" || name == "th":
		p.closeCell()
	case name == "tr":
		p.finishRow()
	case spaceTags[name]:
		p.cur.WriteByte(' ')
	case blockTags[name]:
		if name == "table" || name == "thead" || name == "tbody" || name == "tfoot" {
			p.finishRow()
		}
		p.breakLine()
	}
}

func (p *textPage) result() string {
	p.finishRow()
	p.endLine()
	if len(p.lines) == 0 {
		return ""
	}
	return strings.Join(p.lines, "\n") + "\n"
}
