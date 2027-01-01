// SPDX-License-Identifier: GPL-3.0-or-later

package engine

import (
	"context"
	"errors"
	"strconv"
	"strings"
	"unicode"

	"github.com/squalor-xyz/ork/internal/runrec"
)

func (e *Engine) branchWhitespaceDriftSection(ctx context.Context, rec runrec.Record, change branchChangeResult) *BriefSection {
	if change.Err != nil {
		return whitespaceDriftSection("", change.Err)
	}
	if change.MergeBase == "" {
		return whitespaceDriftSection("", errors.New("missing merge base"))
	}
	diff, err := e.gitRead(ctx, rec.Worktree, "diff", "--no-color", "--no-ext-diff", "--no-renames", "--unified=0", change.MergeBase)
	return whitespaceDriftSection(diff, err)
}

type whitespaceToken struct{ text, gap string }

func whitespaceTokens(line string) []whitespaceToken {
	runes := []rune(line)
	var tokens []whitespaceToken
	for i := 0; i < len(runes); {
		start := i
		for i < len(runes) && unicode.IsSpace(runes[i]) {
			i++
		}
		gap := string(runes[start:i])
		if i == len(runes) {
			break
		}
		start = i
		word := unicode.IsLetter(runes[i]) || unicode.IsDigit(runes[i]) || runes[i] == '_'
		i++
		if word {
			for i < len(runes) && (unicode.IsLetter(runes[i]) || unicode.IsDigit(runes[i]) || runes[i] == '_') {
				i++
			}
		}
		tokens = append(tokens, whitespaceToken{string(runes[start:i]), gap})
	}
	return tokens
}

func whitespaceChanged(old, new string) bool {
	a, b := whitespaceTokens(old), whitespaceTokens(new)
	lcs := make([][]int, len(a)+1)
	for i := range lcs {
		lcs[i] = make([]int, len(b)+1)
	}
	for i := len(a) - 1; i >= 0; i-- {
		for j := len(b) - 1; j >= 0; j-- {
			if a[i].text == b[j].text {
				lcs[i][j] = 1 + lcs[i+1][j+1]
			} else {
				lcs[i][j] = max(lcs[i+1][j], lcs[i][j+1])
			}
		}
	}
	prevA, prevB := -2, -2
	for i, j := 0, 0; i < len(a) && j < len(b); {
		if a[i].text == b[j].text {
			if i == prevA+1 && j == prevB+1 && a[i].gap != b[j].gap {
				return true
			}
			prevA, prevB = i, j
			i++
			j++
		} else if lcs[i+1][j] >= lcs[i][j+1] {
			i++
		} else {
			j++
		}
	}
	return false
}

func isCommaItemRune(r rune) bool {
	return unicode.IsLetter(r) || unicode.IsDigit(r) || r == '_' || r == '-'
}

func commaPairs(line string) (spaced, tight map[[2]string]bool) {
	runes := []rune(line)
	spaced, tight = map[[2]string]bool{}, map[[2]string]bool{}
	for i := 0; i < len(runes); {
		if !isCommaItemRune(runes[i]) {
			i++
			continue
		}
		start := i
		for i < len(runes) && isCommaItemRune(runes[i]) {
			i++
		}
		first := string(runes[start:i])
		if i >= len(runes) || runes[i] != ',' {
			continue
		}
		i++
		j := i
		for j < len(runes) && (runes[j] == ' ' || runes[j] == '\t') {
			j++
		}
		hadSpace := j > i
		i = j
		if i >= len(runes) || !isCommaItemRune(runes[i]) {
			continue
		}
		start = i
		for i < len(runes) && isCommaItemRune(runes[i]) {
			i++
		}
		pair := [2]string{first, string(runes[start:i])}
		if hadSpace {
			spaced[pair] = true
		} else {
			tight[pair] = true
		}
		i = start
	}
	return spaced, tight
}

func removedCommaPairs(removed []string) (spaced, tight map[[2]string]bool) {
	spaced, tight = map[[2]string]bool{}, map[[2]string]bool{}
	for _, line := range removed {
		s, t := commaPairs(line)
		for k := range s {
			spaced[k] = true
		}
		for k := range t {
			tight[k] = true
		}
	}
	return spaced, tight
}

func lostCommaSpace(spaced, tight map[[2]string]bool, addedLine string) bool {
	_, addedTight := commaPairs(addedLine)
	for pair := range addedTight {
		if spaced[pair] && !tight[pair] {
			return true
		}
	}
	return false
}

func whitespaceDriftLines(diff string) []string {
	var findings, removed, added []string
	path := ""
	hunk := false
	flush := func() {
		if path != "" && !skipDecisionKeyPath(path) && len(removed) == len(added) {
			for i := range removed {
				if whitespaceChanged(removed[i], added[i]) && len(findings) < 20 {
					findings = append(findings, path+": "+added[i])
				}
			}
		} else if path != "" && !skipDecisionKeyPath(path) && len(findings) < 20 {
			spaced, tight := removedCommaPairs(removed)
			for _, line := range added {
				if len(findings) >= 20 {
					break
				}
				if lostCommaSpace(spaced, tight, line) {
					findings = append(findings, path+": "+line)
				}
			}
		}
		removed, added = nil, nil
	}
	for _, line := range strings.Split(diff, "\n") {
		switch {
		case strings.HasPrefix(line, "diff --git "):
			flush()
			path = ""
			hunk = false
		case !hunk && strings.HasPrefix(line, "+++ "):
			path = strings.TrimPrefix(line, "+++ ")
			if strings.HasPrefix(path, "\"") {
				if p, err := strconv.Unquote(path); err == nil {
					path = p
				}
			}
			path = strings.TrimPrefix(path, "b/")
		case strings.HasPrefix(line, "@@"):
			flush()
			hunk = true
		case hunk && strings.HasPrefix(line, "-"):
			removed = append(removed, line[1:])
		case hunk && strings.HasPrefix(line, "+"):
			added = append(added, line[1:])
		}
	}
	flush()
	return findings
}

func whitespaceDriftSection(diff string, readErr error) *BriefSection {
	findings := whitespaceDriftLines(diff)
	if len(findings) == 0 && readErr == nil {
		return nil
	}
	var parts []string
	if len(findings) > 0 {
		parts = append(parts, strings.Join(findings, "\n"))
		parts = append(parts, "Each line changed its inner spacing, not only its words. Check each spacing change is intended.")
	}
	if readErr != nil {
		parts = append(parts, "Check incomplete: the branch diff against the base could not be read.")
	}
	if len(findings) > 0 {
		parts[len(parts)-1] += " This check is advisory and does not block the run."
	} else {
		parts = append(parts, "This check is advisory and does not block the run.")
	}
	return &BriefSection{Title: "Whitespace drift", Body: strings.Join(parts, "\n\n")}
}
