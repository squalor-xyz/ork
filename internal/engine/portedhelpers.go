// SPDX-License-Identifier: GPL-3.0-or-later

package engine

import (
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

// pyDefRe matches a Python def line. Group 1 is its indent and group 2 its name.
var pyDefRe = regexp.MustCompile(`^(\s*)def\s+([A-Za-z_][A-Za-z0-9_]*)\s*\(`)

// pyCallRe matches a NAME( call. The \b also matches after a ".", so a method
// call such as obj.NAME( matches too (S1396).
var pyCallRe = regexp.MustCompile(`\b([A-Za-z_][A-Za-z0-9_]*)\(`)

// portedIdentRe matches an identifier in the slice text (S1396).
var portedIdentRe = regexp.MustCompile(`[A-Za-z_][A-Za-z0-9_]*`)

// portedSkipDirs are the directories that portedGoKeys does not walk (S1396).
var portedSkipDirs = map[string]bool{".git": true, ".worktrees": true, ".scratch": true, ".slicer": true, "decisions": true}

// pyFunc is a Python function that a granted file defines: its name, the file,
// the line number of its first body line and its body lines (S1396).
type pyFunc struct {
	name, file string
	first      int
	body       []string
}

// portedCall is a helper that a ported Python function calls, with the first call
// site (S1396).
type portedCall struct {
	name, caller, file string
	line               int
}

// portedHelperFindings lists, as "- `HELPER` is called by ...", each helper that a
// Python function the slice ports calls when no Go file in the checkout declares
// it and the slice text does not name it (S1396, adj 1389). A ported function is
// a def in a granted .py file whose normalized name, with case and underscores
// removed, is an identifier of the slice text. A helper is a NAME( call in its
// body that a granted .py file defines, so builtins and stdlib calls are ignored.
// Strings and comments are not parsed; the list is advisory. Each helper is listed
// once, at its first call, in sorted order.
func portedHelperFindings(root, raw string, granted []string) []string {
	var files []string
	for _, p := range granted {
		files = append(files, pyFilesUnder(p)...)
	}
	var funcs []pyFunc
	defined := map[string]bool{}
	for _, file := range files {
		src, err := os.ReadFile(file)
		if err != nil {
			continue
		}
		for _, f := range pyFuncsIn(file, string(src)) {
			funcs = append(funcs, f)
			defined[f.name] = true
		}
	}
	if len(funcs) == 0 {
		return nil
	}
	var detail struct {
		Slice struct {
			Title string
			Lead  []string
		}
	}
	_ = json.Unmarshal([]byte(raw), &detail)
	texts := append([]string{detail.Slice.Title}, detail.Slice.Lead...)
	for _, body := range sliceChecklistSections(raw) {
		texts = append(texts, body)
	}
	named := map[string]bool{}
	for _, text := range texts {
		for _, id := range portedIdentRe.FindAllString(text, -1) {
			named[helperKey(id)] = true
		}
	}
	var calls []portedCall
	seen := map[string]bool{}
	for _, f := range funcs {
		if !named[helperKey(f.name)] {
			continue
		}
		for j, line := range f.body {
			if pyDefRe.MatchString(line) {
				continue
			}
			for _, m := range pyCallRe.FindAllStringSubmatch(line, -1) {
				callee := m[1]
				if !defined[callee] || named[helperKey(callee)] || seen[callee] {
					continue
				}
				seen[callee] = true
				calls = append(calls, portedCall{name: callee, caller: f.name, file: f.file, line: f.first + j})
			}
		}
	}
	if len(calls) == 0 {
		return nil
	}
	declared := portedGoKeys(root)
	var findings []string
	for _, c := range calls {
		if declared[helperKey(c.name)] {
			continue
		}
		findings = append(findings, fmt.Sprintf("- `%s` is called by `%s` (%s:%d) and has no Go declaration in the checkout; the slice text does not name it.", c.name, c.caller, c.file, c.line))
	}
	slices.Sort(findings)
	return findings
}

// pyFilesUnder lists the Python files that a granted path names: the path itself
// when it is a .py file, or each .py file under it when it is a directory. Any
// other path gives nothing (S1396).
func pyFilesUnder(p string) []string {
	info, err := os.Stat(p)
	if err != nil {
		return nil
	}
	if !info.IsDir() {
		if strings.HasSuffix(p, ".py") {
			return []string{p}
		}
		return nil
	}
	var out []string
	_ = filepath.WalkDir(p, func(path string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() && strings.HasSuffix(path, ".py") {
			out = append(out, path)
		}
		return nil
	})
	return out
}

// pyFuncsIn lists the functions that src, the Python file file, defines. The body
// of a def is the lines after its signature up to the next non-blank line indented
// no deeper than the def (S1396).
func pyFuncsIn(file, src string) []pyFunc {
	lines := strings.Split(src, "\n")
	var out []pyFunc
	for i, line := range lines {
		m := pyDefRe.FindStringSubmatch(line)
		if m == nil {
			continue
		}
		indent := len(m[1])
		sig := pySignatureEnd(lines, i)
		end := sig + 1
		for end < len(lines) && (strings.TrimSpace(lines[end]) == "" || pyIndent(lines[end]) > indent) {
			end++
		}
		out = append(out, pyFunc{name: m[2], file: file, first: sig + 2, body: lines[sig+1 : end]})
	}
	return out
}

// pySignatureEnd is the index of the line that closes the parameter list of the
// def at lines[i]: the first line from i on at which the parentheses balance. It
// is i when the list closes on the def line, and when it never closes (S1396).
func pySignatureEnd(lines []string, i int) int {
	depth := 0
	for j := i; j < len(lines); j++ {
		for _, r := range lines[j] {
			switch r {
			case '(':
				depth++
			case ')':
				depth--
			}
		}
		if depth <= 0 {
			return j
		}
	}
	return i
}

// pyIndent is the width of the leading blanks of line.
func pyIndent(line string) int {
	return len(line) - len(strings.TrimLeft(line, " \t"))
}

// portedGoKeys is the set of helperKey forms of the names that the Go files under
// root declare, skipping portedSkipDirs. A file that does not parse adds nothing
// (S1396).
func portedGoKeys(root string) map[string]bool {
	keys := map[string]bool{}
	_ = filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if d.IsDir() {
			if path != root && portedSkipDirs[d.Name()] {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(path, ".go") {
			return nil
		}
		src, err := os.ReadFile(path)
		if err != nil {
			return nil
		}
		for name := range goDeclaredNames(src) {
			keys[helperKey(name)] = true
		}
		return nil
	})
	return keys
}

// helperKey is a name with its case and underscores removed, the form in which
// helper names are compared (S1396).
func helperKey(name string) string {
	return strings.ReplaceAll(strings.ToLower(name), "_", "")
}

// portedHelperSection builds the advisory section of the ported helpers that no Go
// file declares, in slice id order (S1396), or returns nil when no slice has a
// finding.
func portedHelperSection(findings map[string][]string) *BriefSection {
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
	b.WriteString("\nFor each line above, write a Finding: line after the slice's Ready, asking for an Implement step and a Files line for the Go package that holds the helper, or for the slice text to say why the helper is not ported. This list is advisory.")
	return &BriefSection{Title: "Ported helpers without a Go counterpart", Body: b.String()}
}
