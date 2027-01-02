// SPDX-License-Identifier: GPL-3.0-or-later

package engine

import (
	"encoding/json"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"unicode"
)

// isListedPath reports whether cleaned is a cleaned Files entry or a
// whole-component tail of one.
func isListedPath(listed map[string]bool, cleaned string) bool {
	if listed[cleaned] {
		return true
	}
	for entry := range listed {
		if strings.HasSuffix(entry, "/"+cleaned) {
			return true
		}
	}
	return false
}

// bareRefPaths returns each backticked relative path in the slice's sections
// other than Files that is not in Files and not in the checkout at root
// (S1615, *proposed*). A path counts as in Files when its cleaned form equals
// a cleaned Files entry or when a cleaned Files entry ends with a "/"
// followed by that cleaned form (S1979). A path with whitespace, an absolute
// path, a ./ or ../ path, a token with no "/" and a token whose last element
// has no "." is not a path to check. Each path is returned once, in section
// heading order.
func bareRefPaths(root, raw string) []string {
	sections := sliceChecklistSections(raw)
	listed := map[string]bool{}
	for _, line := range strings.Split(sections["Files"], "\n") {
		if m := filesLine.FindStringSubmatch(line); m != nil {
			listed[filepath.Clean(lineAnchor.ReplaceAllString(m[1], ""))] = true
		}
	}
	headings := make([]string, 0, len(sections))
	for heading := range sections {
		if heading != "Files" {
			headings = append(headings, heading)
		}
	}
	slices.Sort(headings)
	var paths []string
	seen := map[string]bool{}
	for _, heading := range headings {
		for _, m := range backtickedToken.FindAllStringSubmatch(sections[heading], -1) {
			path := lineAnchor.ReplaceAllString(m[1], "")
			if strings.ContainsAny(path, " \t\r\n") || filepath.IsAbs(path) ||
				strings.HasPrefix(path, "../") || strings.HasPrefix(path, "./") ||
				!strings.Contains(path, "/") || !strings.Contains(path[strings.LastIndex(path, "/")+1:], ".") {
				continue
			}
			if seen[path] || isListedPath(listed, filepath.Clean(path)) {
				continue
			}
			if _, err := os.Lstat(filepath.Join(root, path)); err == nil {
				continue
			}
			seen[path] = true
			paths = append(paths, path)
		}
	}
	return paths
}

// implementNames reports whether the slice's Implement section names path,
// split on whitespace, backticks, quotes, =, <, >, parentheses, commas and
// semicolons, with a trailing . or : trimmed and a line anchor removed.
func implementNames(raw, path string) bool {
	want := filepath.Clean(path)
	for _, word := range strings.FieldsFunc(sliceChecklistSections(raw)["Implement"], func(r rune) bool {
		switch r {
		case '`', '"', '\'', '=', '<', '>', '(', ')', ',', ';':
			return true
		}
		return unicode.IsSpace(r)
	}) {
		word = strings.TrimRight(word, ".:")
		if filepath.Clean(lineAnchor.ReplaceAllString(word, "")) == want {
			return true
		}
	}
	return false
}

// bareRefPathFindings lists each path from bareRefPaths (S1615, *proposed*),
// except a path that git ignores and that the slice's Implement section names
// (S2017, adj 1680).
func bareRefPathFindings(root, raw string, ignored map[string]bool) []string {
	var findings []string
	for _, path := range bareRefPaths(root, raw) {
		if ignored[path] && implementNames(raw, path) {
			continue
		}
		findings = append(findings, fmt.Sprintf("- `%s` is neither in the checkout nor an absolute or ../ path; no role can read it.", path))
	}
	return findings
}

// portedNameRe matches the bare Python file name right after Port, in any case,
// with an optional backtick before it. A name with a "/" does not match (S1165).
var portedNameRe = regexp.MustCompile("(?i)\\bport\\s+`?([\\w.-]+\\.py)\\b")

// portedNameFindings lists each bare Python file name that the slice's title,
// lead or sections say to Port (S1165). A name is not listed when the checkout
// or a path the slice cites reaches it: a granted path with that base name, a
// granted directory that holds a file of that name at any depth, the checkout
// root, a relative path with that base name in the slice's text that exists in
// the checkout, or a Files line with that base name. The boundary is not read.
// Each name is listed once, in sorted order.
func portedNameFindings(root, raw string, granted []string) []string {
	var detail struct {
		Slice struct {
			Title string
			Lead  []string
		}
	}
	_ = json.Unmarshal([]byte(raw), &detail)
	sections := sliceChecklistSections(raw)
	texts := append([]string{detail.Slice.Title}, detail.Slice.Lead...)
	for _, body := range sections {
		texts = append(texts, body)
	}
	names := map[string]bool{}
	var rel []string
	for _, text := range texts {
		for _, m := range portedNameRe.FindAllStringSubmatch(text, -1) {
			names[m[1]] = true
		}
		for _, word := range strings.Fields(text) {
			word = lineAnchor.ReplaceAllString(strings.TrimRight(strings.TrimLeft(word, "`\"'("), "`\"'.,;:)"), "")
			if strings.Contains(word, "/") && !strings.HasPrefix(word, "/") && !strings.HasPrefix(word, "../") {
				rel = append(rel, filepath.Clean(word))
			}
		}
	}
	files := map[string]bool{}
	for _, line := range strings.Split(sections["Files"], "\n") {
		if m := filesLine.FindStringSubmatch(line); m != nil {
			files[filepath.Base(lineAnchor.ReplaceAllString(m[1], ""))] = true
		}
	}
	var out []string
	for _, name := range slices.Sorted(maps.Keys(names)) {
		if !portedNameReached(root, name, granted, rel, files) {
			out = append(out, fmt.Sprintf("- `%s` follows Port, but neither the checkout nor a path the slice cites has it.", name))
		}
	}
	return out
}

// portedNameReached reports whether the checkout, the Files section or a path
// the slice cites reaches a file named name (S1165). rel holds the relative
// paths written in the slice's text.
func portedNameReached(root, name string, granted, rel []string, files map[string]bool) bool {
	if files[name] {
		return true
	}
	if _, err := os.Lstat(filepath.Join(root, name)); err == nil {
		return true
	}
	for _, path := range rel {
		if _, err := os.Lstat(filepath.Join(root, path)); err == nil && filepath.Base(path) == name {
			return true
		}
	}
	for _, path := range granted {
		if filepath.Base(path) == name || dirHoldsName(path, name) {
			return true
		}
	}
	return false
}

// dirHoldsName reports whether dir holds a file named name at any depth. A
// symlink to a directory is searched as that directory, because WalkDir does
// not follow a symlink given as its root. It stops at the first match (S1165).
func dirHoldsName(dir, name string) bool {
	if resolved, err := filepath.EvalSymlinks(dir); err == nil {
		dir = resolved
	}
	found := false
	_ = filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if !d.IsDir() && d.Name() == name {
			found = true
			return fs.SkipAll
		}
		return nil
	})
	return found
}

// bareRefPathSection builds the advisory section in slice id order (S1615), or
// returns nil when no slice has a finding.
func bareRefPathSection(findings map[string][]string) *BriefSection {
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
	b.WriteString("\nIf the path is in another repo, name it from the project root as ../REPO/PATH so ork can copy it in (S1593); if it is a new file, list it in Files. Write a `Finding:` line after the slice's Ready. This list is advisory.")
	return &BriefSection{Title: "Reference paths not found", Body: b.String()}
}
