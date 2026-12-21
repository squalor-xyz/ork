// SPDX-License-Identifier: GPL-3.0-or-later

package engine

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

const editedSymbolsMarker = "Edited symbols:"

// editedSymbols returns the backticked names on the first Edited symbols: line of
// the slice (S1395). It reads the same way as deletedSymbols (S1368, adj 1374).
func editedSymbols(raw string) []string {
	return markerSymbols(raw, editedSymbolsMarker)
}

// editedSymbolFindings lists, as "- PATH:N: TEXT" in path and line order, each
// line of a _test.go file that holds an edited symbol's name (S1395, adj 1388).
// A symbol counts when a listed non-test .go file declares it; the package is that
// file's directory, and the _test.go files in the directory are searched whether
// or not they are in Files, so every row the change flips is shown. For a
// Type.Method name, the part after the last dot is matched. TEXT is trimmed and
// cut to supersededLineChars. It returns nil when the slice names no symbol, when
// no listed file declares one, or when no test file in those directories uses one.
// A file that does not parse is skipped, and so is a Files path that leaves the
// checkout.
func editedSymbolFindings(root, raw string) []string {
	names := editedSymbols(raw)
	if len(names) == 0 {
		return nil
	}
	listed := checkFilesPaths(filesBodyFromSlice(raw))
	// dirs maps each declaring directory to the symbol names its listed files declare.
	dirs := map[string]map[string]bool{}
	for p := range listed {
		if !strings.HasSuffix(p, ".go") || strings.HasSuffix(p, "_test.go") || !filepath.IsLocal(p) {
			continue
		}
		src, err := os.ReadFile(filepath.Join(root, p))
		if err != nil {
			continue
		}
		declared := goDeclaredNames(src)
		for _, name := range names {
			last := name[strings.LastIndex(name, ".")+1:]
			if !declared[last] {
				continue
			}
			dir := filepath.Dir(p)
			if dirs[dir] == nil {
				dirs[dir] = map[string]bool{}
			}
			dirs[dir][last] = true
		}
	}
	var dirList []string
	for dir := range dirs {
		dirList = append(dirList, dir)
	}
	slices.Sort(dirList)
	var findings []string
	for _, dir := range dirList {
		entries, err := os.ReadDir(filepath.Join(root, dir))
		if err != nil {
			continue
		}
		for _, e := range entries {
			if e.IsDir() || !strings.HasSuffix(e.Name(), "_test.go") {
				continue
			}
			p := filepath.Join(dir, e.Name())
			src, err := os.ReadFile(filepath.Join(root, p))
			if err != nil {
				continue
			}
			text := strings.Split(string(src), "\n")
			for _, n := range usedLines(src, dirs[dir]) {
				line := strings.TrimSpace(text[n-1])
				if r := []rune(line); len(r) > supersededLineChars {
					line = string(r[:supersededLineChars])
				}
				findings = append(findings, fmt.Sprintf("- %s:%d: %s", filepath.ToSlash(p), n, line))
			}
		}
	}
	return findings
}

// editedSymbolSection builds the advisory section of the _test.go lines that use an
// edited symbol, in slice id order (S1395), or returns nil when no slice has a
// finding.
func editedSymbolSection(findings map[string][]string) *BriefSection {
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
	b.WriteString("\nFor each line above, say in Implement whether the change flips that test row and update the test, or say it stays. Do not write 'No other existing test changes' without checking them. This list is advisory.")
	return &BriefSection{Title: "Edited symbol test lines", Body: b.String()}
}

// editedConstValueFindings lists, as "- PATH:N: TEXT" in path and line order, each
// line of a _test.go file that holds the plain literal value of an edited const
// (S1414, adj 1396). A name counts when a listed non-test .go file declares it as a
// const whose value is one literal (goConstLiterals). The package is that file's
// directory, and the _test.go files in the directory are searched whether or not
// they are in Files. TEXT is trimmed and cut to supersededLineChars. It returns nil
// when no edited symbol is such a const or no test file in those directories holds
// its value. A file that does not parse is skipped, and so is a Files path that
// leaves the checkout.
func editedConstValueFindings(root, raw string) []string {
	names := editedSymbols(raw)
	if len(names) == 0 {
		return nil
	}
	listed := checkFilesPaths(filesBodyFromSlice(raw))
	// dirs maps each declaring directory to the literal values of its edited consts.
	dirs := map[string]map[string]bool{}
	for p := range listed {
		if !strings.HasSuffix(p, ".go") || strings.HasSuffix(p, "_test.go") || !filepath.IsLocal(p) {
			continue
		}
		src, err := os.ReadFile(filepath.Join(root, p))
		if err != nil {
			continue
		}
		lits := goConstLiterals(src)
		for _, name := range names {
			lit, ok := lits[name[strings.LastIndex(name, ".")+1:]]
			if !ok {
				continue
			}
			dir := filepath.Dir(p)
			if dirs[dir] == nil {
				dirs[dir] = map[string]bool{}
			}
			dirs[dir][lit] = true
		}
	}
	var dirList []string
	for dir := range dirs {
		dirList = append(dirList, dir)
	}
	slices.Sort(dirList)
	var findings []string
	for _, dir := range dirList {
		entries, err := os.ReadDir(filepath.Join(root, dir))
		if err != nil {
			continue
		}
		for _, e := range entries {
			if e.IsDir() || !strings.HasSuffix(e.Name(), "_test.go") {
				continue
			}
			p := filepath.Join(dir, e.Name())
			src, err := os.ReadFile(filepath.Join(root, p))
			if err != nil {
				continue
			}
			text := strings.Split(string(src), "\n")
			for _, n := range literalLines(src, dirs[dir]) {
				line := strings.TrimSpace(text[n-1])
				if r := []rune(line); len(r) > supersededLineChars {
					line = string(r[:supersededLineChars])
				}
				findings = append(findings, fmt.Sprintf("- %s:%d: %s", filepath.ToSlash(p), n, line))
			}
		}
	}
	return findings
}

// editedConstValueSection builds the advisory section of the _test.go lines that
// hold an edited const's value, in slice id order (S1414), or returns nil when no
// slice has a finding.
func editedConstValueSection(findings map[string][]string) *BriefSection {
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
	b.WriteString("\nFor each line above, say in Implement whether the changed const value flips that test row and update the test, or say it stays. Do not write 'No other existing test changes' without checking them. This list is advisory.")
	return &BriefSection{Title: "Edited const value test lines", Body: b.String()}
}
