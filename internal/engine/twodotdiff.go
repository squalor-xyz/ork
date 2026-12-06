// SPDX-License-Identifier: GPL-3.0-or-later

package engine

import (
	"fmt"
	"slices"
	"strings"
)

// twoDotDiffFindings lists each backticked `git diff` in a slice's Implement
// or Check section that names two revisions without `...`, as `git diff A B`
// or `git diff A..B` (S1322). Both compare the two trees, so they also show
// the changes A made after the two split; `git diff A...B` compares B with
// the merge base, which is what B's own commits changed. S1239's spec wrote
// `git diff --name-only HEAD BASE` for the latter, and its reviewer's probe
// showed a wrong pause reason on a diverged branch. The list is advisory:
// ork cannot tell from the text which meaning a spec intends.
func twoDotDiffFindings(raw string) []string {
	sections := sliceChecklistSections(raw)
	var findings []string
	seen := map[string]bool{}
	for _, heading := range []string{"Implement", "Check"} {
		for _, match := range backticked.FindAllStringSubmatch(sections[heading], -1) {
			span := match[1]
			if seen[span] {
				continue
			}
			seen[span] = true
			a, b, ok := twoDotDiffRevisions(strings.Fields(span))
			if !ok {
				continue
			}
			findings = append(findings, fmt.Sprintf("- `%s` compares two trees, so it also shows the changes %s made after the two split; for the changes %s's own commits made, write `%s...%s`.", span, a, b, a, b))
		}
	}
	return findings
}

// twoDotDiffRevisions reads the words of one span as a git diff command and
// returns the two revisions it compares when it names two without `...`. A
// span with a command substitution among its revisions is skipped, because ork
// cannot tell what it names (S1409).
func twoDotDiffRevisions(words []string) (a, b string, ok bool) {
	if len(words) == 0 || words[0] != "git" {
		return "", "", false
	}
	i := 1
	for i < len(words) {
		w := words[i]
		if w == "-C" || w == "-c" {
			i += 2
			continue
		}
		if strings.HasPrefix(w, "-") {
			i++
			continue
		}
		break
	}
	if i >= len(words) || words[i] != "diff" {
		return "", "", false
	}
	var revs []string
	for _, w := range words[i+1:] {
		if w == "--" {
			break
		}
		if w == "--no-index" {
			return "", "", false
		}
		if strings.HasPrefix(w, "-") {
			continue
		}
		if strings.Contains(w, "$(") {
			return "", "", false
		}
		revs = append(revs, w)
	}
	if slices.ContainsFunc(revs, func(r string) bool { return strings.Contains(r, "...") }) {
		return "", "", false
	}
	for _, r := range revs {
		if left, right, found := strings.Cut(r, ".."); found {
			return left, right, true
		}
	}
	if len(revs) >= 2 {
		return revs[0], revs[1], true
	}
	return "", "", false
}

func twoDotDiffSection(findings map[string][]string) *BriefSection {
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
	b.WriteString("\n`git diff A B` and `git diff A..B` compare the two trees; `git diff A...B` compares B with the merge base of A and B, which is what B's own commits changed. For each line above that means B's own changes, write a `Finding:` line after the slice's `Ready` with the `A...B` form. This list is advisory: a line that means the two trees, or whose second word is a path, is fine as written.")
	return &BriefSection{Title: "Two-dot git diff", Body: b.String()}
}
