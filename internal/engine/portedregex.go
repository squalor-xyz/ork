// SPDX-License-Identifier: GPL-3.0-or-later

package engine

import (
	"cmp"
	"errors"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"
)

// portedRegexp is one regexp of a ported pair: a Go variable or a Python
// assignment, with the file and line it sits on.
type portedRegexp struct {
	File, Name, Pattern string
	Line                int
}

// portedMaxLines is how many findings the Ported regexps section lists (S1139).
const portedMaxLines = 20

// portedExplain and portedAdvisory are the fixed sentences of the section body.
const (
	portedExplain  = "Each line names a Go regexp with fewer literal characters than the Python regexp of the same name. Check each dropped character is intended."
	portedAdvisory = "This check is advisory and does not block the run."
)

// portedRegexName is the name a Go regexp and a Python regexp share when they
// pair: lowercase, without underscores and without one trailing re (adj 1275).
// It is empty when nothing is left, and an empty name pairs with nothing.
func portedRegexName(name string) string {
	return strings.TrimSuffix(strings.ReplaceAll(strings.ToLower(name), "_", ""), "re")
}

// portedRegexLiterals returns the literal characters a Go or Python pattern
// matches, in order, from one scanner for both languages (S1139, adj 1275). A
// single class member, an escaped ASCII punctuation character or space and a \xNN
// or \x{...} code count. Group headers, quantifiers, POSIX classes, class ranges,
// class escapes, \uXXXX and \UXXXXXXXX codes and the metacharacters count nothing,
// and neither does any other escape.
func portedRegexLiterals(pattern string) []rune {
	rs := []rune(pattern)
	var out []rune
	for i := 0; i < len(rs); {
		c := rs[i]
		switch c {
		case '(':
			i = portedGroupEnd(rs, i)
		case '[':
			var lits []rune
			i, lits = portedClassEnd(rs, i)
			out = append(out, lits...)
		case '\\':
			r, ok, next := portedEscape(rs, i)
			if ok {
				out = append(out, r)
			}
			i = next
		case '{':
			if end := portedQuantifierEnd(rs, i); end > 0 {
				i = end
			} else {
				out = append(out, c)
				i++
			}
		case '.', '^', '$', '*', '+', '?', '|', ')', ']':
			i++
		default:
			out = append(out, c)
			i++
		}
	}
	return out
}

// portedGroupEnd returns the index after the group header that starts at rs[i],
// or i+1 for a plain parenthesis. A header is (?#...), (?P<name>...), (?P=name),
// (?<name>...), the flags of (?i) or (?i:, or the start of (?=, (?!, (?<= or (?<!.
func portedGroupEnd(rs []rune, i int) int {
	if i+1 >= len(rs) || rs[i+1] != '?' {
		return i + 1
	}
	j := i + 2
	switch {
	case j < len(rs) && rs[j] == '#':
		return portedSkipPast(rs, j, ')')
	case j+1 < len(rs) && rs[j] == 'P' && rs[j+1] == '<':
		return portedSkipPast(rs, j, '>')
	case j+1 < len(rs) && rs[j] == 'P' && rs[j+1] == '=':
		return portedSkipPast(rs, j, ')')
	case j < len(rs) && rs[j] == '<' && !(j+1 < len(rs) && (rs[j+1] == '=' || rs[j+1] == '!')):
		return portedSkipPast(rs, j, '>')
	}
	for j < len(rs) && (unicode.IsLetter(rs[j]) || rs[j] == '-') {
		j++
	}
	if j < len(rs) && rs[j] == '<' {
		return min(j+2, len(rs))
	}
	return min(j+1, len(rs))
}

// portedSkipPast returns the index after the first stop at or after rs[j], or
// len(rs) when there is none.
func portedSkipPast(rs []rune, j int, stop rune) int {
	for j < len(rs) && rs[j] != stop {
		j++
	}
	return min(j+1, len(rs))
}

// portedQuantifierEnd returns the index after the {m}, {m,}, {m,n} or {,n}
// quantifier at rs[i], or 0 when rs[i] opens no quantifier.
func portedQuantifierEnd(rs []rune, i int) int {
	j, digits := i+1, 0
	for ; j < len(rs) && portedIsDigit(rs[j]); j++ {
		digits++
	}
	if j < len(rs) && rs[j] == ',' {
		j++
		for ; j < len(rs) && portedIsDigit(rs[j]); j++ {
			digits++
		}
	}
	if digits == 0 || j >= len(rs) || rs[j] != '}' {
		return 0
	}
	return j + 1
}

// portedClassEnd reads the character class that opens at rs[i]. It returns the
// index after the closing bracket and the single members the class names. A
// range names none of its ends, a leading ^ is not a member, and a POSIX class
// such as [:alpha:] names nothing.
func portedClassEnd(rs []rune, i int) (int, []rune) {
	j := i + 1
	if j < len(rs) && rs[j] == '^' {
		j++
	}
	if end := portedPosixEnd(rs, j); end > 0 {
		return end, nil
	}
	var lits []rune
	first := true
	for j < len(rs) {
		if rs[j] == ']' && !first {
			return j + 1, lits
		}
		first = false
		if rs[j] == '[' {
			if end := portedPosixEnd(rs, j+1); end > 0 {
				j = end
				continue
			}
		}
		r, ok, next := portedMember(rs, j)
		if next+1 < len(rs) && rs[next] == '-' && rs[next+1] != ']' {
			_, _, j = portedMember(rs, next+1)
			continue
		}
		if ok {
			lits = append(lits, r)
		}
		j = next
	}
	return len(rs), lits
}

// portedMember reads the class member at rs[j]: the character it names, if it
// names one, and the index after it.
func portedMember(rs []rune, j int) (rune, bool, int) {
	if rs[j] == '\\' {
		return portedEscape(rs, j)
	}
	return rs[j], true, j + 1
}

// portedPosixEnd returns the index after a POSIX class name, `:name:]`, that
// starts at rs[j], or 0 when none does.
func portedPosixEnd(rs []rune, j int) int {
	if j >= len(rs) || rs[j] != ':' {
		return 0
	}
	k := j + 1
	for k < len(rs) && rs[k] >= 'a' && rs[k] <= 'z' {
		k++
	}
	if k == j+1 || k+1 >= len(rs) || rs[k] != ':' || rs[k+1] != ']' {
		return 0
	}
	return k + 2
}

// portedPunct is the ASCII punctuation and the space that a backslash escapes to
// itself.
const portedPunct = " !\"#$%&'()*+,-./:;<=>?@[\\]^_`{|}~"

// portedEscape reads the escape that starts with the backslash at rs[i]. It
// returns the character the escape names, if it names one, and the index after
// the escape. ASCII punctuation, a space and \xNN or \x{...} codes name a
// character. A \p class, a \N name and a \uXXXX or \UXXXXXXXX code are skipped,
// and any other escape names none.
func portedEscape(rs []rune, i int) (rune, bool, int) {
	if i+1 >= len(rs) {
		return 0, false, len(rs)
	}
	e := rs[i+1]
	switch {
	case e == 'x' && i+2 < len(rs) && rs[i+2] == '{':
		end := i + 3
		for end < len(rs) && rs[end] != '}' {
			end++
		}
		if end == len(rs) {
			return 0, false, end
		}
		r, ok := portedHex(string(rs[i+3 : end]))
		return r, ok, end + 1
	case e == 'x' && i+3 < len(rs) && portedIsHex(rs[i+2]) && portedIsHex(rs[i+3]):
		r, _ := portedHex(string(rs[i+2 : i+4]))
		return r, true, i + 4
	case e == 'u' && portedHexRun(rs, i+2, 4):
		return 0, false, i + 6
	case e == 'U' && portedHexRun(rs, i+2, 8):
		return 0, false, i + 10
	case e == 'p' || e == 'P' || e == 'N':
		next := i + 2
		if next < len(rs) && rs[next] == '{' {
			return 0, false, portedSkipPast(rs, next, '}')
		}
		if e != 'N' {
			next++
		}
		return 0, false, min(next, len(rs))
	case strings.ContainsRune(portedPunct, e):
		return e, true, i + 2
	}
	return 0, false, i + 2
}

// portedHexRun reports whether the n runes from rs[j] on are all hexadecimal digits.
func portedHexRun(rs []rune, j, n int) bool {
	if j+n > len(rs) {
		return false
	}
	for _, r := range rs[j : j+n] {
		if !portedIsHex(r) {
			return false
		}
	}
	return true
}

// portedHex decodes a hexadecimal code point, and reports false for other text.
func portedHex(digits string) (rune, bool) {
	n, err := strconv.ParseUint(digits, 16, 32)
	return rune(n), err == nil
}

func portedIsHex(r rune) bool { return strings.ContainsRune("0123456789abcdefABCDEF", r) }

func portedIsDigit(r rune) bool { return r >= '0' && r <= '9' }

// portedPyAssign matches the start of a Python assignment of a compiled regexp,
// NAME = re.compile(, with an optional annotation. Group 1 is the name.
var portedPyAssign = regexp.MustCompile(`(?m)^[ \t]*([A-Za-z_][A-Za-z0-9_]*)[ \t]*(?::[^=\n]*)?=[ \t]*re\.compile\(`)

// portedPyVerbose names the verbose flag of a call, and portedPyInlineVerbose the
// inline (?x) flag of a pattern.
var (
	portedPyVerbose       = regexp.MustCompile(`\bre\.(VERBOSE|X)\b`)
	portedPyInlineVerbose = regexp.MustCompile(`\(\?[a-zA-Z]*x[a-zA-Z]*\)`)
)

// portedPythonRegexps reads the regexps that src assigns with re.compile, each
// with the line of its name. A pattern built from anything but adjacent plain or
// raw string literals is skipped, and so is a call compiled in verbose mode.
func portedPythonRegexps(file, src string) []portedRegexp {
	var out []portedRegexp
	for _, m := range portedPyAssign.FindAllStringSubmatchIndex(src, -1) {
		pattern, ok := portedPyPattern(src, m[1])
		if !ok {
			continue
		}
		out = append(out, portedRegexp{File: file, Name: src[m[2]:m[3]], Pattern: pattern, Line: strings.Count(src[:m[2]], "\n") + 1})
	}
	return out
}

// portedPyPattern reads the pattern of a re.compile call whose arguments start at
// src[p]: its adjacent string literals, up to the first , or ). It reports false
// for a call without a literal, a call with a bytes or f-string, and a call that
// is compiled in verbose mode.
func portedPyPattern(src string, p int) (string, bool) {
	var pattern string
	literals := 0
	for {
		p = portedPySpace(src, p)
		lit, ok := portedPyLiteral(src, p)
		if !ok {
			break
		}
		if !slices.Contains([]string{"", "r", "R", "u", "U"}, lit.prefix) {
			return "", false
		}
		value := lit.body
		if !strings.ContainsAny(lit.prefix, "rR") {
			value = portedPyUnescape(value)
		}
		pattern += value
		literals++
		p = lit.end
	}
	p = portedPySpace(src, p)
	if literals == 0 || p >= len(src) || (src[p] != ',' && src[p] != ')') {
		return "", false
	}
	if portedPyVerbose.MatchString(portedPyCode(src, p)) || portedPyInlineVerbose.MatchString(pattern) {
		return "", false
	}
	return pattern, true
}

// portedPySpace returns the index of the next token at or after src[p], skipping
// spaces, line breaks, backslash line breaks and comments.
func portedPySpace(src string, p int) int {
	for p < len(src) {
		switch {
		case strings.IndexByte(" \t\r\n\f", src[p]) >= 0:
			p++
		case src[p] == '\\' && p+1 < len(src) && src[p+1] == '\n':
			p += 2
		case src[p] == '#':
			for p < len(src) && src[p] != '\n' {
				p++
			}
		default:
			return p
		}
	}
	return p
}

// portedPyCode returns the code from src[p], the , or ) after a pattern, up to the
// closing parenthesis of its call, without string literals and comments.
func portedPyCode(src string, p int) string {
	var code strings.Builder
	depth := 0
	for p < len(src) {
		if lit, ok := portedPyLiteral(src, p); ok {
			p = lit.end
			continue
		}
		switch c := src[p]; c {
		case '#':
			for p < len(src) && src[p] != '\n' {
				p++
			}
			continue
		case '(':
			depth++
		case ')':
			if depth == 0 {
				return code.String()
			}
			depth--
		}
		code.WriteByte(src[p])
		p++
	}
	return code.String()
}

// portedPyLit is a Python string literal: its prefix, its body as written, and
// the index after it.
type portedPyLit struct {
	prefix, body string
	end          int
}

// portedPyLiteral reads the string literal at src[p], with an optional prefix of
// up to two letters. It reports false when no closed literal starts there.
func portedPyLiteral(src string, p int) (portedPyLit, bool) {
	j := p
	for j < len(src) && j-p < 2 && strings.IndexByte("rRuUbBfF", src[j]) >= 0 {
		j++
	}
	if j >= len(src) || (src[j] != '"' && src[j] != '\'') {
		return portedPyLit{}, false
	}
	closing := src[j : j+1]
	start := j + 1
	if strings.HasPrefix(src[j:], closing+closing+closing) {
		closing += closing + closing
		start = j + 3
	}
	for k := start; k < len(src); k++ {
		switch {
		case src[k] == '\\':
			k++
		case strings.HasPrefix(src[k:], closing):
			return portedPyLit{prefix: src[p:j], body: src[start:k], end: k + len(closing)}, true
		case src[k] == '\n' && len(closing) == 1:
			return portedPyLit{}, false
		}
	}
	return portedPyLit{}, false
}

// portedPyUnescape decodes the escapes that a non-raw Python string changes into
// the text a regexp sees: \\, \' and \". Every other backslash stays.
func portedPyUnescape(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		if s[i] == '\\' && i+1 < len(s) && strings.IndexByte(`\'"`, s[i+1]) >= 0 {
			i++
		}
		b.WriteByte(s[i])
	}
	return b.String()
}

// portedGoRegexps reads the regexps a Go file compiles from string literals: a
// variable declaration or an assignment whose value is regexp.MustCompile or
// regexp.Compile of a literal, or of literals joined by +. The first name on the
// left side is used, and every other argument is skipped.
func portedGoRegexps(file string, src []byte) ([]portedRegexp, error) {
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, file, src, 0)
	if err != nil {
		return nil, err
	}
	var out []portedRegexp
	pair := func(name, value ast.Expr) {
		id, ok := name.(*ast.Ident)
		if !ok {
			return
		}
		pattern, ok := portedGoCompiled(value)
		if !ok {
			return
		}
		out = append(out, portedRegexp{File: file, Name: id.Name, Pattern: pattern, Line: fset.Position(id.Pos()).Line})
	}
	ast.Inspect(f, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.ValueSpec:
			for i := range min(len(n.Names), len(n.Values)) {
				pair(n.Names[i], n.Values[i])
			}
		case *ast.AssignStmt:
			for i := range min(len(n.Lhs), len(n.Rhs)) {
				pair(n.Lhs[i], n.Rhs[i])
			}
		}
		return true
	})
	return out, nil
}

// portedGoCompiled returns the pattern of a regexp.MustCompile or regexp.Compile
// call whose first argument is a string literal, or literals joined by +.
func portedGoCompiled(e ast.Expr) (string, bool) {
	call, ok := e.(*ast.CallExpr)
	if !ok || len(call.Args) == 0 {
		return "", false
	}
	sel, ok := call.Fun.(*ast.SelectorExpr)
	if !ok {
		return "", false
	}
	pkg, ok := sel.X.(*ast.Ident)
	if !ok || pkg.Name != "regexp" || (sel.Sel.Name != "MustCompile" && sel.Sel.Name != "Compile") {
		return "", false
	}
	return portedGoLiteral(call.Args[0])
}

// portedGoLiteral returns the value of a string literal, or of literals joined by
// +, and reports false for anything else.
func portedGoLiteral(e ast.Expr) (string, bool) {
	switch e := e.(type) {
	case *ast.BasicLit:
		if e.Kind != token.STRING {
			return "", false
		}
		s, err := strconv.Unquote(e.Value)
		return s, err == nil
	case *ast.BinaryExpr:
		if e.Op != token.ADD {
			return "", false
		}
		left, ok := portedGoLiteral(e.X)
		if !ok {
			return "", false
		}
		right, ok := portedGoLiteral(e.Y)
		return left + right, ok
	}
	return "", false
}

// portedPythonPaths returns the cited Python files, each once and sorted (adj
// 1276). They are each granted path that is a .py file or a directory, the .py
// files directly in a directory, and the same for each backticked word of the
// slice that names a path in the worktree or under the project's .scratch. A
// missing path is skipped.
func portedPythonPaths(projectRoot, worktree string, raw []byte, granted []string) []string {
	seen := map[string]bool{}
	var out []string
	add := func(path string) {
		if !seen[path] && strings.HasSuffix(path, ".py") {
			seen[path] = true
			out = append(out, path)
		}
	}
	visit := func(path string) {
		info, err := os.Stat(path)
		if err != nil {
			return
		}
		if !info.IsDir() {
			add(path)
			return
		}
		entries, err := os.ReadDir(path)
		if err != nil {
			return
		}
		for _, e := range entries {
			if !e.IsDir() {
				add(filepath.Join(path, e.Name()))
			}
		}
	}
	for _, path := range granted {
		visit(path)
	}
	for _, body := range sliceChecklistSections(string(raw)) {
		for _, span := range backticked.FindAllStringSubmatch(body, -1) {
			for _, word := range strings.Fields(span[1]) {
				if path, ok := portedCitedPath(word, projectRoot, worktree); ok {
					visit(path)
				}
			}
		}
	}
	slices.Sort(out)
	return out
}

// portedCitedPath resolves a backticked word of a slice to a path. A relative
// word is read from the worktree, a .scratch/ word from the project root, and
// an absolute or ../ word as it is. It reports whether the path is in the
// worktree or under the project's .scratch; the other paths are granted by
// citedPaths already.
func portedCitedPath(word, projectRoot, worktree string) (string, bool) {
	word = strings.TrimRight(strings.TrimLeft(word, `"'`), `"'.,;:)`)
	word = lineAnchor.ReplaceAllString(word, "")
	if word == "" || strings.ContainsAny(word, "*?{$") {
		return "", false
	}
	var path string
	switch {
	case strings.HasPrefix(word, "/"):
		path = filepath.Clean(word)
	case strings.HasPrefix(word, "../"), strings.HasPrefix(word, ".scratch/"):
		path = filepath.Join(projectRoot, word)
	default:
		path = filepath.Join(worktree, word)
	}
	return path, pathUnder(worktree, path) || pathUnder(filepath.Join(projectRoot, ".scratch"), path)
}

// portedDrops describes each literal character that the Python pattern has more
// of than the Go pattern, sorted by character. Extra Go characters are not
// described.
func portedDrops(goPattern, pyPattern string) []string {
	goCount := map[rune]int{}
	for _, r := range portedRegexLiterals(goPattern) {
		goCount[r]++
	}
	pyCount := map[rune]int{}
	for _, r := range portedRegexLiterals(pyPattern) {
		pyCount[r]++
	}
	var chars []rune
	for r, n := range pyCount {
		if goCount[r] < n {
			chars = append(chars, r)
		}
	}
	slices.Sort(chars)
	var out []string
	for _, r := range chars {
		out = append(out, fmt.Sprintf("`%c` (Go %d, Python %d)", r, goCount[r], pyCount[r]))
	}
	return out
}

// portedRegexSection builds the advisory Ported regexps section (S1139, adj 1275,
// adj 1276): a changed Go regexp whose literal characters fall short of the
// cited Python regexp of the same name. It returns nil when the slice cites no
// Python source, or when it finds nothing and every read succeeds.
func portedRegexSection(projectRoot, worktree string, raw []byte, granted []string, change branchChangeResult) *BriefSection {
	pyPaths := portedPythonPaths(projectRoot, worktree, raw, granted)
	if len(pyPaths) == 0 {
		return nil
	}
	var notes []string
	if change.Err != nil {
		notes = append(notes, "Check incomplete: the branch diff against the base could not be read.")
	}
	// defs counts every re.compile assignment of each name, including one whose
	// pattern cannot be read, so a name defined anywhere twice is ambiguous.
	defs := map[string]int{}
	readable := map[string]portedRegexp{}
	for _, path := range pyPaths {
		src, err := os.ReadFile(path)
		if err != nil {
			notes = append(notes, "Check incomplete: cited Python file "+path+" could not be read.")
			continue
		}
		for _, m := range portedPyAssign.FindAllStringSubmatch(string(src), -1) {
			defs[portedRegexName(m[1])]++
		}
		for _, p := range portedPythonRegexps(path, string(src)) {
			readable[portedRegexName(p.Name)] = p
		}
	}
	type finding struct {
		file string
		line int
		text string
	}
	var found []finding
	for _, rel := range change.Paths {
		if !strings.HasSuffix(rel, ".go") || strings.HasSuffix(rel, "_test.go") {
			continue
		}
		src, err := os.ReadFile(filepath.Join(worktree, rel))
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			notes = append(notes, "Check incomplete: Go file "+rel+" could not be read or parsed.")
			continue
		}
		goRegexps, err := portedGoRegexps(rel, src)
		if err != nil {
			notes = append(notes, "Check incomplete: Go file "+rel+" could not be read or parsed.")
			continue
		}
		for _, g := range goRegexps {
			name := portedRegexName(g.Name)
			// A name that pairs with nothing, or is defined twice, is ambiguous, and
			// so is a name whose one definition cannot be read.
			p, ok := readable[name]
			if name == "" || defs[name] != 1 || !ok {
				continue
			}
			drops := portedDrops(g.Pattern, p.Pattern)
			if len(drops) == 0 {
				continue
			}
			found = append(found, finding{file: rel, line: g.Line, text: fmt.Sprintf("%s:%d %s drops %s; Python %s:%d %s", rel, g.Line, g.Name, strings.Join(drops, ", "), p.File, p.Line, p.Name)})
		}
	}
	slices.SortStableFunc(found, func(a, b finding) int {
		return cmp.Or(strings.Compare(a.file, b.file), cmp.Compare(a.line, b.line))
	})
	var parts []string
	if len(found) > 0 {
		var lines []string
		for _, f := range found[:min(len(found), portedMaxLines)] {
			lines = append(lines, f.text)
		}
		block := strings.Join(lines, "\n")
		if extra := len(found) - portedMaxLines; extra > 0 {
			block += fmt.Sprintf("\n%d more not listed.", extra)
		}
		parts = append(parts, block, portedExplain)
	}
	parts = append(parts, notes...)
	if len(parts) == 0 {
		return nil
	}
	parts = append(parts, portedAdvisory)
	return &BriefSection{Title: "Ported regexps", Body: strings.Join(parts, "\n\n")}
}
