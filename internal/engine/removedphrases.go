// SPDX-License-Identifier: GPL-3.0-or-later

package engine

import (
	"encoding/json"
	"fmt"
	"io/fs"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

const removedPhrasesIntro = "These guidance lines still contain phrases this slice removes; check that each is updated or still correct after the slice; rewrite a line that states the removed concept."

const removedPhrasesMarker = "Removed phrases:"

var quotedPhrase = regexp.MustCompile(`"([^"]*)"`)

// removedPhraseSkipDirs are top-level folders the removed phrase search never
// enters: git, ork's worktrees, the tracking and decision stores, and the
// changelog fragments (S1799, adj 1190).
var removedPhraseSkipDirs = map[string]bool{
	".git": true, ".worktrees": true, ".slicer": true, "decisions": true, "landed-changed": true,
}

// removedPhrases returns the double-quoted phrases on the first Removed phrases:
// line of the slice, read section by section in order, with empty phrases
// dropped. It returns nil when no such line names a phrase (S1799, adj 1189).
// The sections are read in order, not through sliceChecklistSections, because
// that map has no order and a second marker line would be picked at random.
func removedPhrases(raw string) []string {
	var detail struct {
		Slice struct {
			Sections []struct{ Heading, Body string }
		}
	}
	if json.Unmarshal([]byte(raw), &detail) != nil {
		return nil
	}
	for _, section := range detail.Slice.Sections {
		for _, line := range strings.Split(section.Body, "\n") {
			rest, ok := strings.CutPrefix(strings.TrimSpace(line), removedPhrasesMarker)
			if !ok {
				continue
			}
			var phrases []string
			for _, m := range quotedPhrase.FindAllStringSubmatch(rest, -1) {
				if p := strings.TrimSpace(m[1]); p != "" {
					phrases = append(phrases, p)
				}
			}
			return phrases
		}
	}
	return nil
}

// docOnlySlice reports whether the slice's Files section names at least one path
// and every path, other than a changelog fragment under landed-changed/, is a
// .md file (S1799, adj 1192).
func docOnlySlice(raw string) bool {
	n := 0
	for path := range checkFilesPaths(filesBodyFromSlice(raw)) {
		if strings.HasPrefix(path, "landed-changed/") {
			continue
		}
		if !strings.HasSuffix(path, ".md") {
			return false
		}
		n++
	}
	return n > 0
}

// removedPhrasesSection lists the lines of the worktree's AGENTS.md and
// CLAUDE.md files, at any depth, and of the .md files under docs/, that hold a
// removed phrase, case-insensitively (S1799, adj 1189, 1190). It lists at most
// supersededCitationsCap lines and counts the rest. It returns nil when no line
// matches.
func removedPhrasesSection(worktree string, phrases []string) *BriefSection {
	if len(phrases) == 0 {
		return nil
	}
	lower := make([]string, len(phrases))
	for i, p := range phrases {
		lower[i] = strings.ToLower(p)
	}
	var rels []string
	_ = filepath.WalkDir(worktree, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		rel, err := filepath.Rel(worktree, path)
		if err != nil {
			return nil
		}
		rel = filepath.ToSlash(rel)
		if d.IsDir() {
			if removedPhraseSkipDirs[rel] {
				return filepath.SkipDir
			}
			return nil
		}
		name := d.Name()
		guidance := name == "AGENTS.md" || name == "CLAUDE.md" || (strings.HasPrefix(rel, "docs/") && strings.HasSuffix(rel, ".md"))
		if guidance && d.Type().IsRegular() {
			rels = append(rels, rel)
		}
		return nil
	})
	slices.Sort(rels)
	var lines []string
	for _, rel := range rels {
		text, err := readDecisionKeyFile(filepath.Join(worktree, filepath.FromSlash(rel)))
		if err != nil {
			continue
		}
		for n, line := range strings.Split(text, "\n") {
			folded := strings.ToLower(line)
			if !slices.ContainsFunc(lower, func(p string) bool { return strings.Contains(folded, p) }) {
				continue
			}
			line = strings.TrimSpace(line)
			if r := []rune(line); len(r) > supersededLineChars {
				line = string(r[:supersededLineChars])
			}
			lines = append(lines, fmt.Sprintf("%s:%d: %s", rel, n+1, line))
		}
	}
	if len(lines) == 0 {
		return nil
	}
	body := removedPhrasesIntro + "\n\n"
	if len(lines) > supersededCitationsCap {
		more := len(lines) - supersededCitationsCap
		lines = append(lines[:supersededCitationsCap], fmt.Sprintf("%d more lines are not listed; search AGENTS.md, CLAUDE.md and docs/ for the removed phrases.", more))
	}
	return &BriefSection{Title: "Removed phrases", Body: body + strings.Join(lines, "\n")}
}
