// SPDX-License-Identifier: GPL-3.0-or-later

package cli

import (
	"fmt"
	"html"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"unicode/utf8"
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

// phoneTestPage is a page with the given phone rules and body (S1539, adj 1057).
func phoneTestPage(rules, body string) string {
	return "<!doctype html><html><head><style>table{width:100%}@media (max-width:600px){" + rules + "}</style></head><body>" + body + "</body></html>"
}

// At 400 px the columns and elements of a hidden class are dropped; the block
// does not apply above its max-width (S1539, adj 1057).
func TestPageTextAtHidesPhoneColumns(t *testing.T) {
	page := phoneTestPage(".opt{display:none}", `<p>keep <span class="opt">x</span></p><table><tr><th>Day</th><th class="opt">Tokens</th><th>Steps</th></tr><tr><td>a</td><td class="opt">9</td><td>b</td></tr></table>`)
	narrow := pageTextAt(page, 400)
	requireRender(t, "400 px", narrow, false, "keep\n", "\nDay | Steps\n", "\na | b\n")
	requireRender(t, "400 px", narrow, true, "Tokens", "9", "keep x")
	wide := pageTextAt(page, 800)
	requireRender(t, "800 px", wide, false, "keep x\n", "\nDay | Tokens | Steps\n", "\na | 9 | b\n")
}

// The S1536 day table: six equal columns of 51 px, so the date breaks inside the
// word (S1539, adj 1057).
func TestPageTextAtFlagsWordsWiderThanTheirColumn(t *testing.T) {
	page := phoneTestPage(".opt{display:none}", `<table><thead><tr><th>Day</th><th>Landed</th><th>Steps</th><th>Failed</th><th>Tokens</th><th>Cost</th></tr></thead><tbody><tr><td>2026-12-07</td><td>3</td><td>12</td><td>0</td><td>1234567</td><td>0.12</td></tr></tbody></table>`)
	want := "[width 400 px: Day 51 | Landed 51 | Steps 51 | Failed 51 | Tokens 51 | Cost 51]\n" +
		"Day | Landed | Steps | Failed | Tokens | Cost\n" +
		"2026-12-07 | 3 | 12 | 0 | 1234567 | 0.12\n" +
		"[breaks: Day \"2026-12-07\" 65 px > 51 px]\n" +
		"[width 400 px: 1 cell does not fit]\n"
	if got := pageTextAt(page, 400); got != want {
		t.Errorf("pageTextAt = %q, want %q", got, want)
	}
}

// A table with a nowrap first column gives it the phone rule's width and shares
// the rest; a nowrap cell is measured whole (S1536, S1539, adj 1057).
func TestPageTextAtNowrapFirstColumn(t *testing.T) {
	page := phoneTestPage(".opt{display:none}.nw{white-space:nowrap}table:has(.nw) th:first-child{width:80px}", `<table><tr><th>Role</th><th>Model</th><th>Steps</th></tr><tr><td class="nw">implementer</td><td>gpt-6.1-sol</td><td>4</td></tr><tr><td class="nw">implementer-architect</td><td>x</td><td>1</td></tr></table>`)
	want := "[width 400 px: Role 74 | Model 127 | Steps 127]\n" +
		"Role | Model | Steps\n" +
		"implementer | gpt-6.1-sol | 4\n" +
		"implementer-architect | x | 1\n" +
		"[overflows: Role \"implementer-architect\" 137 px > 74 px]\n" +
		"[width 400 px: 1 cell does not fit]\n"
	if got := pageTextAt(page, 400); got != want {
		t.Errorf("pageTextAt = %q, want %q", got, want)
	}
	// A nowrap cell of short words is measured as its whole text.
	words := phoneTestPage(".nw{white-space:nowrap}", `<table><tr><td class="num nw">ab cd ef gh</td><td>ab cd ef gh</td><td>a</td><td>b</td><td>c</td><td>d</td></tr></table>`)
	requireRender(t, "nowrap words", pageTextAt(words, 400), false,
		"[overflows: col1 \"ab cd ef gh\" 72 px > 51 px]\n[width 400 px: 1 cell does not fit]\n")
}

func TestPageTextAtEveryCellFits(t *testing.T) {
	page := phoneTestPage(".opt{display:none}", `<table><tr><th>Vendor</th><th>Now</th></tr><tr><td>grok</td><td>out</td></tr></table>`)
	want := "[width 400 px: Vendor 167 | Now 167]\nVendor | Now\ngrok | out\n[width 400 px: every table cell fits]\n"
	if got := pageTextAt(page, 400); got != want {
		t.Errorf("pageTextAt = %q, want %q", got, want)
	}
}

// A table with no header row names its columns col1 and on; header cells are
// flagged like data cells; the block applies at its own max-width; a rule
// outside a media block is ignored; each table has its own width line and the
// count covers all of them (S1539 step 2, adj 1057).
func TestPageTextAtColumnsAndCounts(t *testing.T) {
	page := "<style>.base{display:none}@media (max-width:600px){.opt{display:none}}</style>" +
		`<p class="base">base</p><p class="a opt">gone</p><table><tr><td>abcdefghijklmnopqrstuvwxyz0123</td><td>b</td></tr></table>` +
		`<h2>Next</h2><table><tr><th>Anextremelylongheadingword</th><th>B</th></tr><tr><td>1</td><td>2</td></tr></table>`
	want := "base\n" +
		"[width 600 px: col1 267 | col2 267]\n" +
		"abcdefghijklmnopqrstuvwxyz0123 | b\n" +
		"## Next\n" +
		"[width 600 px: Anextremelylongheadingword 267 | B 267]\n" +
		"Anextremelylongheadingword | B\n" +
		"1 | 2\n" +
		"[width 600 px: every table cell fits]\n"
	if got := pageTextAt(page, 600); got != want {
		t.Errorf("pageTextAt at 600 = %q, want %q", got, want)
	}
	narrow := pageTextAt(page, 200)
	requireRender(t, "200 px", narrow, false,
		"[width 200 px: col1 67 | col2 67]\n",
		"[breaks: col1 \"abcdefghijklmnopqrstuvwxyz0123\" 195 px > 67 px]\n",
		"Anextremelylongheadingword | B\n[breaks: Anextremelylongheadingword \"Anextremelylongheadingword\" 169 px > 67 px]\n1 | 2\n",
		"\n[width 200 px: 2 cells do not fit]\n")
}

// The width constants of pageTextAt are read off the pages' shared phone block
// and table rules, so a change to either must update them (S1539, adj 1057).
//
// ork:passes-on-base
func TestPhoneConstantsMatchThePages(t *testing.T) {
	for _, name := range []string{"dashboard.html", "dashboard_static.html", "report.html"} {
		data, err := os.ReadFile(filepath.Join("..", "relayreport", name))
		if err != nil {
			t.Fatal(err)
		}
		base, phone, ok := strings.Cut(string(data), "@media (max-width:600px){")
		phone, _, closed := strings.Cut(phone, "</style>")
		if !ok || !closed {
			t.Errorf("%s lacks the phone @media block: update the width constants of pageTextAt", name)
			continue
		}
		require := func(where, css, rule string) {
			if !strings.Contains(css, rule) {
				t.Errorf("%s: %s lacks %q: update the width constants of pageTextAt", name, where, rule)
			}
		}
		for _, rule := range []string{"body{padding:12px}", "section{padding:14px}", "table{font-size:13px}", "th,td{padding:8px 3px}"} {
			require("the phone block", phone, rule)
		}
		require("the base style", base, "table{width:100%;table-layout:fixed")
		_, cell, _ := strings.Cut(base, "th,td{")
		cell, _, _ = strings.Cut(cell, "}")
		require("the base th,td rule", cell, "overflow-wrap:anywhere")
		_, section, _ := strings.Cut(base, "\nsection{")
		section, _, _ = strings.Cut(section, "}")
		require("the base section rule", section, "border:1px")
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
	return p.scan(page, nil)
}

// The estimates of pageTextAt, taken from the phone block the pages share
// (S1539, adj 1057). TestPhoneConstantsMatchThePages names the rules.
const (
	phoneCharTenthsPx = 65 // one character of 13 px text is 6.5 px
	phoneInsetPx      = 54 // body padding 12, section border 1, section padding 14, on each side
	phoneCellPadPx    = 6  // th,td{padding:8px 3px}
)

// pageTextAt is pageText at a page width of px, for the UI pass (S1539, adj
// 1057). It applies the page's max-width media rules (phoneRules), puts a line of
// estimated column widths above each table, flags each cell that is wider than
// its column and ends with a count. It is an estimate of column fit, not a
// layout, and it does not expect a table inside a table.
func pageTextAt(page string, px int) string {
	hide, nowrap, firstColPx := phoneRules(page, px)
	p := textPage{width: px, nowrap: nowrap, firstColPx: firstColPx}
	text := p.scan(page, hide)
	summary := "every table cell fits"
	switch {
	case p.misfits == 1:
		summary = "1 cell does not fit"
	case p.misfits > 1:
		summary = fmt.Sprintf("%d cells do not fit", p.misfits)
	}
	return fmt.Sprintf("%s[width %d px: %s]\n", text, px, summary)
}

// phoneRules reads, from the page's style elements, the rules of each
// "@media (max-width:Wpx)" block that applies at px: the classes it hides, the
// classes it keeps on one line, and the first column width of a table that
// holds a class. Every other rule is ignored.
func phoneRules(page string, px int) (hide, nowrap map[string]bool, firstColPx map[string]int) {
	hide, nowrap, firstColPx = map[string]bool{}, map[string]bool{}, map[string]int{}
	for {
		_, rest, ok := strings.Cut(page, "<style")
		if !ok {
			return hide, nowrap, firstColPx
		}
		_, rest, _ = strings.Cut(rest, ">")
		var css string
		css, page, _ = strings.Cut(rest, "</style>")
		for {
			_, media, ok := strings.Cut(css, "@media")
			if !ok {
				break
			}
			query, body, _ := strings.Cut(media, "{")
			var block string
			block, css = cutBlock(body)
			if limit, ok := cutPx(strings.Trim(query, " ()"), "max-width:"); !ok || px > limit {
				continue
			}
			for block != "" {
				selector, body, _ := strings.Cut(block, "{")
				var decls string
				decls, block = cutBlock(body)
				selector = strings.TrimSpace(selector)
				class, isClass := strings.CutPrefix(selector, ".")
				isClass = isClass && !strings.ContainsAny(class, " .:,>+~[#")
				first, isFirst := strings.CutPrefix(selector, "table:has(.")
				first, isColumn := strings.CutSuffix(first, ") th:first-child")
				for _, decl := range strings.Split(decls, ";") {
					decl = strings.TrimSpace(decl)
					if isClass && decl == "display:none" {
						hide[class] = true
					}
					if isClass && decl == "white-space:nowrap" {
						nowrap[class] = true
					}
					if n, ok := cutPx(decl, "width:"); ok && isFirst && isColumn {
						firstColPx[first] = n
					}
				}
			}
		}
	}
}

// cutBlock splits s, the text after a "{", at the matching "}".
func cutBlock(s string) (inside, after string) {
	depth := 1
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case '{':
			depth++
		case '}':
			if depth--; depth == 0 {
				return s[:i], s[i+1:]
			}
		}
	}
	return s, ""
}

// cutPx is N of a text "PREFIXNpx".
func cutPx(s, prefix string) (int, bool) {
	s, hasPrefix := strings.CutPrefix(s, prefix)
	s, hasSuffix := strings.CutSuffix(s, "px")
	n, err := strconv.Atoi(s)
	return n, hasPrefix && hasSuffix && err == nil
}

// scan reads the page into p and returns its text. An element with a class in
// hide is left out whole.
func (p *textPage) scan(page string, hide map[string]bool) string {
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
		case droppedTag(tag, hide):
			if !tag.selfClosing && !voidTags[tag.name] {
				i = skipElement(page, i, tag.name)
			}
		case tag.name == "svg":
			p.chart(tag.attr("aria-label"))
			if !tag.selfClosing {
				i = skipElement(page, i, tag.name)
			}
		default:
			p.openTag(tag)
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

// droppedTag reports whether the element is left out of the text whole: by its
// name, by the attribute hidden, or by a class in hide.
func droppedTag(t pageTag, hide map[string]bool) bool {
	switch t.name {
	case "head", "script", "style", "noscript", "template":
		return true
	}
	return t.has("hidden") || hasClass(strings.Fields(t.attr("class")), hide)
}

// hasClass reports whether any of the classes is in set.
func hasClass(classes []string, set map[string]bool) bool {
	return slices.ContainsFunc(classes, func(c string) bool { return set[c] })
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
// place of lines, and a line break inside a cell is a space. With a width
// (pageTextAt) the rows of a table are kept until the table ends.
type textPage struct {
	lines  []string
	cur    strings.Builder
	prefix string
	inRow  bool
	inCell bool
	cells  []pageCell
	cell   pageCell // the open cell, without its text

	width      int // 0 for pageText
	nowrap     map[string]bool
	firstColPx map[string]int
	inTable    bool
	rows       [][]pageCell
	misfits    int
}

// pageCell is one cell of a table row: its text, its classes and whether it is
// a th.
type pageCell struct {
	text    string
	classes []string
	heading bool
}

// rowLine is the line of a row, or "" when all its cells are empty.
func rowLine(cells []pageCell) string {
	texts := make([]string, len(cells))
	for i, c := range cells {
		texts[i] = c.text
	}
	line := strings.TrimSpace(strings.Join(texts, " | "))
	if strings.Trim(line, "| ") == "" {
		return ""
	}
	return line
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
		p.cell.text = cell
		p.cells = append(p.cells, p.cell)
	}
}

// openCell ends the previous cell and starts the next one.
func (p *textPage) openCell(tag pageTag) {
	if !p.inRow {
		p.cur.WriteByte(' ')
		return
	}
	p.cellBreak()
	p.inCell = true
	p.cell = pageCell{classes: strings.Fields(tag.attr("class")), heading: tag.name == "th"}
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
	if line := rowLine(p.cells); line != "" {
		if p.inTable {
			p.rows = append(p.rows, p.cells)
		} else {
			p.lines = append(p.lines, line)
		}
	}
	p.cells = nil
}

// finishTable writes the kept rows of a table: the line of estimated column
// widths, then each row with a line for each cell wider than its column. Column
// 1 takes the phone rule's width when the table holds such a class; the other
// columns share the rest.
func (p *textPage) finishTable() {
	rows := p.rows
	p.rows, p.inTable = nil, false
	if len(rows) == 0 {
		return
	}
	columns, first := 0, 0
	var header []pageCell
	for _, row := range rows {
		columns = max(columns, len(row))
		if header == nil && !slices.ContainsFunc(row, func(c pageCell) bool { return !c.heading }) {
			header = row
		}
		for _, c := range row {
			for _, class := range c.classes {
				if n, ok := p.firstColPx[class]; ok {
					first = n
				}
			}
		}
	}
	table := p.width - phoneInsetPx
	names, widths, line := make([]string, columns), make([]int, columns), make([]string, columns)
	for i := range columns {
		names[i] = fmt.Sprintf("col%d", i+1)
		if i < len(header) {
			names[i] = header[i].text
		}
		share := table / columns
		if first > 0 {
			share = first
			if i > 0 {
				share = (table - first) / (columns - 1)
			}
		}
		widths[i] = share - phoneCellPadPx
		line[i] = fmt.Sprintf("%s %d", names[i], widths[i])
	}
	p.lines = append(p.lines, fmt.Sprintf("[width %d px: %s]", p.width, strings.Join(line, " | ")))
	for _, row := range rows {
		p.lines = append(p.lines, rowLine(row))
		for i, c := range row {
			kind, word := "overflows", c.text
			if !hasClass(c.classes, p.nowrap) {
				kind, word = "breaks", ""
				for _, field := range strings.Fields(c.text) {
					if utf8.RuneCountInString(field) > utf8.RuneCountInString(word) {
						word = field
					}
				}
			}
			if need := (utf8.RuneCountInString(word)*phoneCharTenthsPx + 9) / 10; need > widths[i] {
				p.misfits++
				p.lines = append(p.lines, fmt.Sprintf("[%s: %s \"%s\" %d px > %d px]", kind, names[i], word, need, widths[i]))
			}
		}
	}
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

func (p *textPage) openTag(tag pageTag) {
	name := tag.name
	switch {
	case name == "br":
		p.breakLine()
	case name == "td" || name == "th":
		p.openCell(tag)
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
		if name == "table" {
			p.finishTable()
			p.inTable = p.width > 0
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
		if name == "table" {
			p.finishTable()
		}
		p.breakLine()
	}
}

func (p *textPage) result() string {
	p.finishRow()
	p.finishTable()
	p.endLine()
	if len(p.lines) == 0 {
		return ""
	}
	return strings.Join(p.lines, "\n") + "\n"
}
