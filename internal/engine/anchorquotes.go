// SPDX-License-Identifier: GPL-3.0-or-later

package engine

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

var (
	// anchorSpan is S867's backticked `path:N` or `path:N-M` anchor.
	anchorSpan = regexp.MustCompile("`([A-Za-z0-9_./-]+):([0-9]+)(?:-([0-9]+))?`")
	// anchorParen (S891) is an anchor written after the backticked path, as
	// in (the paragraph at N-M) or (line N).
	anchorParen = regexp.MustCompile("`([A-Za-z0-9_./-]+)`\\s*\\([^)]*?(?:\\b(?:at|lines?)\\s+([0-9]+)(?:-([0-9]+))?|\\b([0-9]+)-([0-9]+))\\)")
	// anchorVerbQuote is the backticked or double-quoted text a step
	// replaces, changes, or adds after or before (S891, S920). The leftmost
	// match on the segment wins, so the text right after the verb is used,
	// not a later span.
	anchorVerbQuote = regexp.MustCompile("\\b(?:replace|change|after|before)\\s+(?:`([^`]+)`|\"([^\"]+)\")")
	// anchorNamedQuote (S891) is a text the step names, as in the S697
	// sentence or the adj 878 paragraph.
	anchorNamedQuote = regexp.MustCompile(`\bthe ((?:S|adj )[0-9]+) (?:sentence|paragraph)\b`)
)

// anchorQuoteFindings lists each Implement anchor whose lines do not hold
// the text its step quotes or names. S891 adds the anchor written after the
// path, add after and add before, the named text, and the Files line that
// carries the same anchor.
func anchorQuoteFindings(root, implement, files string) []string {
	fileAnchors := map[string]bool{}
	for _, match := range backticked.FindAllStringSubmatch(files, -1) {
		if anchorSpan.MatchString("`" + match[1] + "`") {
			fileAnchors[match[1]] = true
		}
	}
	type citation struct {
		start, end int
		path, n, m string
	}
	var findings []string
	for _, line := range strings.Split(implement, "\n") {
		var cites []citation
		for _, idx := range anchorSpan.FindAllStringSubmatchIndex(line, -1) {
			c := citation{start: idx[0], end: idx[1], path: line[idx[2]:idx[3]], n: line[idx[4]:idx[5]]}
			if idx[6] >= 0 {
				c.m = line[idx[6]:idx[7]]
			}
			cites = append(cites, c)
		}
		for _, idx := range anchorParen.FindAllStringSubmatchIndex(line, -1) {
			c := citation{start: idx[0], end: idx[1], path: line[idx[2]:idx[3]]}
			if idx[4] >= 0 {
				c.n = line[idx[4]:idx[5]]
				if idx[6] >= 0 {
					c.m = line[idx[6]:idx[7]]
				}
			} else {
				c.n, c.m = line[idx[8]:idx[9]], line[idx[10]:idx[11]]
			}
			cites = append(cites, c)
		}
		slices.SortFunc(cites, func(a, b citation) int { return a.start - b.start })
		// A stray backtick can start a parenthesis anchor inside the
		// anchor before it; keep the first.
		kept := cites[:0]
		for _, c := range cites {
			if len(kept) == 0 || c.start >= kept[len(kept)-1].end {
				kept = append(kept, c)
			}
		}
		cites = kept
		for i, c := range cites {
			rest := line[c.end:]
			if i+1 < len(cites) {
				rest = line[c.end:cites[i+1].start]
			}
			var quote string
			if q := anchorVerbQuote.FindStringSubmatch(rest); q != nil {
				quote = q[1]
				if quote == "" {
					quote = q[2]
				}
			} else if q := anchorNamedQuote.FindStringSubmatch(rest); q != nil {
				quote = q[1]
			} else {
				continue
			}
			n, _ := strconv.Atoi(c.n)
			m := n
			anchor := c.path + ":" + c.n
			if c.m != "" {
				m, _ = strconv.Atoi(c.m)
				anchor += "-" + c.m
			}
			finding, ok := anchorFinding(root, c.path, n, m, anchor, quote)
			if !ok {
				continue
			}
			if fileAnchors[anchor] {
				finding += " The Files line `" + anchor + "` has the same anchor."
			}
			findings = append(findings, finding)
		}
	}
	return findings
}

// anchorFinding reads path under root and says whether lines n to m hold
// quote, in S867's text. It reports false when the anchor holds the quote or
// the file cannot be read.
func anchorFinding(root, path string, n, m int, anchor, quote string) (string, bool) {
	if filepath.IsAbs(path) || strings.HasPrefix(filepath.Clean(path), "..") {
		return "", false
	}
	raw, err := os.ReadFile(filepath.Join(root, path))
	if err != nil {
		return "", false
	}
	collapse := func(s string) string { return strings.Join(strings.Fields(s), " ") }
	lines := strings.Split(string(raw), "\n")
	if lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}
	if n < 1 || n > len(lines) {
		return fmt.Sprintf("- `%s` is past the end of the file, which has %d lines.", anchor, len(lines)), true
	}
	m = min(max(m, n), len(lines))
	if strings.Contains(collapse(strings.Join(lines[n-1:m], " ")), collapse(quote)) {
		return "", false
	}
	location := "it is not in the file."
	for k := 1; k <= len(lines); k++ {
		if strings.Contains(collapse(strings.Join(lines[k-1:min(k-1+(m-n+1), len(lines))], " ")), collapse(quote)) {
			location = fmt.Sprintf("it is at line %d.", k)
			break
		}
	}
	return fmt.Sprintf("- `%s` does not hold `%s`; %s", anchor, quote, location), true
}

func citationAnchorsSection(findings map[string][]string) *BriefSection {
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
	b.WriteString("\nThese Implement steps cite a line anchor whose lines do not hold the text the step quotes or names, or that is past the end of the file. After the slice's `Ready`, write a `Finding:` line with the corrected anchor for each, so the spec is fixed before the implementer copies it. This list is advisory: a stale anchor alone does not make a slice not ready.")
	return &BriefSection{Title: "Citation anchors", Body: b.String()}
}
