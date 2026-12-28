// SPDX-License-Identifier: GPL-3.0-or-later

package engine

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

// rgShortValue lists the one-letter rg options that take a value.
const rgShortValue = "ABCEMTdefgjmrt"

// rgLongLetter maps the long rg options this check reads to the letter that
// readRgCount reads them as.
var rgLongLetter = map[string]byte{
	"count": 'c', "count-matches": 'c', "multiline": 'U', "fixed-strings": 'F', "ignore-case": 'i', "hidden": '.',
	"regexp": 'e', "glob": 'g', "iglob": 'g', "type": 't', "file": 'f',
}

// rgLongValue lists the other long rg options that take a value.
var rgLongValue = map[string]bool{
	"after-context": true, "before-context": true, "context": true, "encoding": true, "max-count": true,
	"max-columns": true, "max-depth": true, "maxdepth": true, "replace": true, "threads": true, "type-not": true,
	"type-add": true, "type-clear": true, "color": true, "colors": true, "sort": true, "sortr": true,
	"max-filesize": true, "context-separator": true, "path-separator": true, "engine": true, "pre": true,
	"pre-glob": true, "ignore-file": true, "dfa-size-limit": true, "regex-size-limit": true,
	"field-context-separator": true, "field-match-separator": true, "hostname-bin": true,
	"hyperlink-format": true, "generate": true,
}

// rgCount is the part of an rg command that a wrapped count reads (S1424).
type rgCount struct {
	count, multiline, fixed, ignoreCase, hidden bool
	patternFile                                 bool // -f: the patterns come from a file
	patterns, globs, types                      []string
	operands                                    []string // words that are neither flags nor flag values
}

// set applies one option by its letter (rgLongLetter, rgShortValue). A letter
// this check does not read changes nothing.
func (c *rgCount) set(letter byte, value string) {
	switch letter {
	case 'c':
		c.count = true
	case 'U':
		c.multiline = true
	case 'F':
		c.fixed = true
	case 'i':
		c.ignoreCase = true
	case '.':
		c.hidden = true
	case 'e':
		c.patterns = append(c.patterns, value)
	case 'g':
		c.globs = append(c.globs, value)
	case 't':
		c.types = append(c.types, value)
	case 'f':
		c.patternFile = true
	}
}

// readRgCount reads the options and words of one rg command, the words after
// rg. An option's value is taken as its value, never as the pattern or a path.
func readRgCount(args []string) rgCount {
	var c rgCount
	for i := 0; i < len(args); i++ {
		a := args[i]
		switch {
		case strings.HasPrefix(a, "--"):
			name, value, hasValue := strings.Cut(a[2:], "=")
			letter := rgLongLetter[name]
			if (rgLongValue[name] || strings.IndexByte("egtf", letter) >= 0) && !hasValue {
				i++
				value = rgWordAt(args, i)
			}
			c.set(letter, value)
		case len(a) > 1 && a[0] == '-':
			for j := 1; j < len(a); j++ {
				letter := a[j]
				if strings.IndexByte(rgShortValue, letter) >= 0 {
					value := a[j+1:]
					if value == "" {
						i++
						value = rgWordAt(args, i)
					}
					c.set(letter, value)
					break
				}
				c.set(letter, "")
			}
		default:
			c.operands = append(c.operands, a)
		}
	}
	return c
}

// rgWordAt is args[i], or "" past the end.
func rgWordAt(args []string, i int) string {
	if i < len(args) {
		return args[i]
	}
	return ""
}

// wrappedPhrase returns the pattern as a regular expression over its words when
// it is a literal phrase with a space, else nil. Between two words a line break
// is allowed with spaces and tabs around it, so a blank line does not match.
func wrappedPhrase(pattern string, c rgCount) *regexp.Regexp {
	if !strings.Contains(pattern, " ") || (!c.fixed && strings.ContainsAny(pattern, `\*+?()[]{}|^$`)) {
		return nil
	}
	words := strings.Fields(pattern)
	if len(words) < 2 {
		return nil
	}
	for i, w := range words {
		words[i] = regexp.QuoteMeta(w)
	}
	expr := strings.Join(words, `(?:[ \t]+|[ \t]*\r?\n[ \t]*)`)
	if c.ignoreCase {
		expr = "(?i)" + expr
	}
	return regexp.MustCompile(expr)
}

// wrappedLine returns the line where the first occurrence that holds a line
// break starts, and whether there is one.
func wrappedLine(text string, phrase *regexp.Regexp) (int, bool) {
	for _, m := range phrase.FindAllStringIndex(text, -1) {
		if strings.Contains(text[m[0]:m[1]], "\n") {
			return strings.Count(text[:m[0]], "\n") + 1, true
		}
	}
	return 0, false
}

// globsExclude reports whether the -g and --glob values leave out a walked file,
// matched against its base name name. A value with a / or a { is not applied,
// since filepath.Match reads neither as rg does (S1424, *proposed*). A value with
// ! excludes; when some applied value does not, a file must match one of them.
func globsExclude(globs []string, name string) bool {
	included, matched := false, false
	for _, g := range globs {
		neg := strings.HasPrefix(g, "!")
		pattern := strings.TrimPrefix(g, "!")
		if strings.ContainsAny(pattern, "/{") {
			continue
		}
		ok, _ := filepath.Match(pattern, name)
		if neg {
			if ok {
				return true
			}
			continue
		}
		included = true
		matched = matched || ok
	}
	return included && !matched
}

// withinFolder reports whether path, with symbolic links resolved, lies inside
// dir, with symbolic links resolved.
func withinFolder(dir, path string) bool {
	realDir, err := filepath.EvalSymlinks(dir)
	if err != nil {
		return false
	}
	realPath, err := filepath.EvalSymlinks(path)
	if err != nil {
		return false
	}
	rel, err := filepath.Rel(realDir, realPath)
	return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

// countedMarkdownFiles returns the .md files that an rg command reads: a named
// .md file, and the .md files walked below a named folder, with dir for a
// command that names no path. A named path whose real location is outside dir
// is skipped. The walk does not follow symbolic links. Dot-named entries are
// skipped below the named path unless --hidden is given. -t narrows the walk,
// but not a named file, and walks no file unless it names md or markdown.
func countedMarkdownFiles(c rgCount, paths []string, dir string) []string {
	walkMD := len(c.types) == 0 || slices.ContainsFunc(c.types, func(t string) bool { return t == "md" || t == "markdown" })
	var files []string
	for _, p := range paths {
		abs := filepath.Clean(p)
		if !filepath.IsAbs(abs) {
			abs = filepath.Join(dir, abs)
		}
		if !withinFolder(dir, abs) {
			continue
		}
		info, err := os.Stat(abs)
		if err != nil {
			continue
		}
		if !info.IsDir() {
			if filepath.Ext(abs) == ".md" {
				files = append(files, abs)
			}
			continue
		}
		_ = filepath.WalkDir(abs, func(path string, d fs.DirEntry, err error) error {
			if err != nil || path == abs {
				return nil
			}
			if !c.hidden && strings.HasPrefix(d.Name(), ".") {
				if d.IsDir() {
					return fs.SkipDir
				}
				return nil
			}
			if d.IsDir() || !d.Type().IsRegular() || !walkMD || filepath.Ext(path) != ".md" {
				return nil
			}
			if !globsExclude(c.globs, d.Name()) {
				files = append(files, path)
			}
			return nil
		})
	}
	return files
}

// wrappedCountWarnings warns about each Check entry that counts a literal phrase
// with rg while a .md file the command names or walks wraps that phrase, so the
// count misses it there (S1424, *proposed*). dir is the folder the entry runs
// in; a DIR word is replaced by dir (adj 1420). It gives at most one warning per
// entry, naming the first wrapped occurrence relative to dir.
func wrappedCountWarnings(entries []checkEntry, dir string) []string {
	var warnings []string
	for _, entry := range entries {
		if !entry.leading {
			continue
		}
		wrapped := map[string]bool{} // relative paths that hold a wrapped occurrence
		var files []string
		first := ""
		for _, words := range simpleCommands(substituteWorktreeDir(entry.command.command, dir)) {
			i := 0
			for i < len(words) && envAssignment.MatchString(words[i].text) {
				i++
			}
			if i >= len(words) || words[i].text != "rg" {
				continue
			}
			args := make([]string, 0, len(words)-i-1)
			for _, w := range words[i+1:] {
				args = append(args, w.text)
			}
			c := readRgCount(args)
			if !c.count || c.multiline || c.patternFile {
				continue
			}
			patterns, paths := c.patterns, c.operands
			if len(patterns) == 0 {
				if len(paths) == 0 {
					continue
				}
				patterns, paths = paths[:1], paths[1:]
			}
			if len(paths) == 0 {
				paths = []string{dir}
			}
			var phrases []*regexp.Regexp
			for _, p := range patterns {
				if re := wrappedPhrase(p, c); re != nil {
					phrases = append(phrases, re)
				}
			}
			if len(phrases) == 0 {
				continue
			}
			for _, file := range countedMarkdownFiles(c, paths, dir) {
				rel, err := filepath.Rel(dir, file)
				if err != nil || wrapped[rel] {
					continue
				}
				data, err := os.ReadFile(file)
				if err != nil {
					continue
				}
				for _, phrase := range phrases {
					if line, ok := wrappedLine(string(data), phrase); ok {
						wrapped[rel] = true
						files = append(files, rel)
						if first == "" {
							first = fmt.Sprintf("%s:%d", filepath.ToSlash(rel), line)
						}
						break
					}
				}
			}
		}
		if len(files) > 0 {
			warnings = append(warnings, fmt.Sprintf(`Check entry %q: the phrase is wrapped across lines in %d .md file(s), first %s, so this count misses it there; match one word, or use rg -U with \s+ between the words.`, entry.command.command, len(files), first))
		}
	}
	return warnings
}
