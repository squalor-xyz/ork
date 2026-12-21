// SPDX-License-Identifier: GPL-3.0-or-later

package engine

import (
	"fmt"
	"path/filepath"
	"slices"
	"strings"
)

// absPathCommandFindings lists each backticked span of two or more words in
// a slice's Implement, Failing tests or Check section that holds an absolute
// path outside root (S889, S890). It walks the words as checkCommandRunnable
// does, which rejects such a command for every role, so a spec that expects
// one to be runnable contradicts the code.
// A word starting with // begins a Go line comment; words from there on are not checked (S908).
// A bare / is a separator or a Go string, not a path (S981, S989).
// A span whose first word holds `(` is a Go call, not a command, so its words are not checked (S1144).
// The quoted program text of an awk, gawk or sed span, from the word that opens its quote to the word that closes it, is not checked, so a regex such as /^- is not read as a path (S1407).
func absPathCommandFindings(root, raw string) []string {
	sections := sliceChecklistSections(raw)
	var findings []string
	seen := map[string]bool{}
	for _, heading := range []string{"Implement", "Failing tests", "Check"} {
		for _, match := range backticked.FindAllStringSubmatch(sections[heading], -1) {
			span := match[1]
			words := strings.Fields(span)
			if len(words) < 2 || strings.Contains(words[0], "(") || seen[span] {
				continue
			}
			program := slices.Contains([]string{"awk", "gawk", "sed"}, words[0])
			quote := "" // the quote that closes the program text being skipped
			for _, word := range words {
				if program {
					if quote == "" && (strings.HasPrefix(word, "'") || strings.HasPrefix(word, "\"")) {
						quote = word[:1]
						if len(word) > 1 && strings.HasSuffix(word, quote) {
							quote = ""
						}
						continue
					}
					if quote != "" {
						if strings.HasSuffix(word, quote) {
							quote = ""
						}
						continue
					}
				}
				if strings.HasPrefix(word, "//") {
					break
				}
				word = strings.Trim(word, "\"'")
				if _, value, ok := strings.Cut(word, "="); ok {
					word = strings.Trim(value, "\"'")
				}
				if word == "/" {
					continue
				}
				if !filepath.IsAbs(word) {
					continue
				}
				rel, err := filepath.Rel(root, filepath.Clean(word))
				if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
					seen[span] = true
					findings = append(findings, fmt.Sprintf("- `%s` holds the absolute path `%s`, outside the worktree.", span, word))
					break
				}
			}
		}
	}
	return findings
}

func absPathCommandsSection(findings map[string][]string) *BriefSection {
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
	b.WriteString("\nork's runnable-command rule (checkCommandRunnable) rejects every command with an absolute path outside the worktree, so no role brief lists such a command as runnable. For each line above that the spec expects to be runnable, or expects a brief to list as runnable, write a `Finding:` line after the slice's `Ready` with a fix: a path inside the worktree, or an expectation that the command is not listed. This list is advisory: an absolute path alone does not make a slice not ready.")
	return &BriefSection{Title: "Absolute paths in commands", Body: b.String()}
}
