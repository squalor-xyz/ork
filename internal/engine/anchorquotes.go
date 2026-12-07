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
	// anchorLineQuote (S1066) is a double-quoted text followed by its own
	// line number, as in (line N) or (lines N-M).
	anchorLineQuote = regexp.MustCompile(`"([^"]+)"\s*\(lines?\s+([0-9]+)(?:-([0-9]+))?\)`)
	// anchorVerbQuote is the backticked or double-quoted text a step
	// replaces, changes, extends, or adds after or before (S891, S920, S995).
	// The optional description names the line, sentence or paragraph.
	// The leftmost match on the segment wins, so the text after the verb is used,
	// not a later span.
	anchorVerbQuote = regexp.MustCompile("\\b(?:replace|change|extend|after|before)\\s+(?:the (?:line|sentence|paragraph)\\s+)?(?:`([^`]+)`|\"([^\"]+)\")")
	// anchorNamedQuote (S891) is a text the step names, as in the S697
	// sentence or the adj 878 paragraph.
	anchorNamedQuote = regexp.MustCompile(`\bthe ((?:S|adj )[0-9]+) (?:sentence|paragraph)\b`)
)

// anchorQuoteFindings lists each Implement anchor whose lines do not hold
// the text its step quotes or names. S891 adds the anchor written after the
// path, add after and add before, the named text, and the Files line that
// carries the same anchor. A line that starts with Why: is history, not a
// step, and is skipped (S1002). S1066 adds the double-quoted text followed by
// its own line number, checked against the last file path named before it.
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
		quote      string // set when the citation carries its own text
	}
	var findings []string
	for _, line := range strings.Split(implement, "\n") {
		if strings.HasPrefix(strings.TrimLeft(line, " \t"), "Why:") {
			continue
		}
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
		for _, idx := range anchorLineQuote.FindAllStringSubmatchIndex(line, -1) {
			path := anchorPathBefore(root, line[:idx[0]])
			if path == "" {
				continue
			}
			c := citation{start: idx[0], end: idx[1], path: path, quote: line[idx[2]:idx[3]], n: line[idx[4]:idx[5]]}
			if idx[6] >= 0 {
				c.m = line[idx[6]:idx[7]]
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
			quote, named := c.quote, false
			if quote == "" {
				rest := line[c.end:]
				if i+1 < len(cites) {
					rest = line[c.end:cites[i+1].start]
				}
				rest = rest[:anchorClauseEnd(rest)]
				if q := anchorVerbQuote.FindStringSubmatch(rest); q != nil {
					quote = q[1]
					if quote == "" {
						quote = q[2]
					}
				} else if q := anchorNamedQuote.FindStringSubmatch(rest); q != nil {
					quote = q[1]
					named = true
				} else {
					continue
				}
			}
			n, _ := strconv.Atoi(c.n)
			m := n
			anchor := c.path + ":" + c.n
			if c.m != "" {
				m, _ = strconv.Atoi(c.m)
				anchor += "-" + c.m
			}
			finding, ok := anchorFinding(root, c.path, n, m, anchor, quote, named)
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

// anchorPathBefore (S1066) is the path of the last backticked span in s that,
// without any :N or :N-M suffix, is a regular file under root, or "". An
// absolute path or one that leaves the checkout does not count.
func anchorPathBefore(root, s string) string {
	for _, span := range slices.Backward(backticked.FindAllStringSubmatch(s, -1)) {
		path := lineAnchor.ReplaceAllString(span[1], "")
		if !filepath.IsLocal(path) {
			continue
		}
		if info, err := os.Stat(filepath.Join(root, path)); err == nil && info.Mode().IsRegular() {
			return path
		}
	}
	return ""
}

// anchorClauseEnd (S1062, S1036) ends an anchor's clause at a semicolon or a
// period followed by a space, outside backticks and double quotes.
func anchorClauseEnd(s string) int {
	var quote byte
	for i := 0; i < len(s); i++ {
		if quote != 0 {
			if s[i] == quote {
				quote = 0
			}
			continue
		}
		switch s[i] {
		case '`', '"':
			quote = s[i]
		case ';':
			return i
		case '.':
			if i+1 < len(s) && s[i+1] == ' ' {
				return i
			}
		}
	}
	return len(s)
}

// implementFilesMismatches (S926) lists Implement anchors left outside the
// Files range for the same named symbol and path. Conflicting names are ignored.
func implementFilesMismatches(implement, files string) []string {
	type fileAnchor struct {
		path, text string
		start, end int
	}
	identifier := regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)
	bullet := regexp.MustCompile(`^\s*[-*+]\s+`)
	parse := func(m []string) fileAnchor {
		n, _ := strconv.Atoi(m[2])
		e := n
		if m[3] != "" {
			e, _ = strconv.Atoi(m[3])
		}
		return fileAnchor{m[1], m[0], n, e}
	}
	names := map[string]fileAnchor{}
	ambiguous := map[string]bool{}
	for _, line := range strings.Split(files, "\n") {
		prefix := bullet.FindString(line)
		if prefix == "" {
			continue
		}
		rest := line[len(prefix):]
		m := anchorSpan.FindStringSubmatch(rest)
		if m == nil || !strings.HasPrefix(rest, m[0]) {
			continue
		}
		for _, span := range backticked.FindAllStringSubmatch(rest[len(m[0]):], -1) {
			name := span[1]
			if !identifier.MatchString(name) {
				continue
			}
			a := parse(m)
			if old, ok := names[name]; ok && (old.path != a.path || old.start != a.start || old.end != a.end) {
				ambiguous[name] = true
			}
			names[name] = a
			break
		}
	}
	var findings []string
	for _, line := range strings.Split(implement, "\n") {
		for _, m := range anchorSpan.FindAllStringSubmatch(line, -1) {
			a := parse(m)
			for _, span := range backticked.FindAllStringSubmatch(line, -1) {
				name := span[1]
				f, ok := names[name]
				if ok && !ambiguous[name] && f.path == a.path && (a.start < f.start || a.end > f.end) {
					findings = append(findings, fmt.Sprintf("- Implement cites %s for `%s`; the Files line has %s.", a.text, name, f.text))
					break
				}
			}
		}
	}
	return findings
}

// anchorFinding reads path under root and says whether lines n to m hold
// quote, in S867's text. S940 narrows the matching window to the lines that
// hold the quote. It reports false when the anchor holds the quote or the
// file cannot be read.
func anchorFinding(root, path string, n, m int, anchor, quote string, named bool) (string, bool) {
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
	// S953 lists every whole-word mention of a named record, up to five,
	// because the first mention may not be the paragraph the step means.
	if named {
		word := regexp.MustCompile(`(^|[^\p{L}\p{N}])` + regexp.QuoteMeta(quote) + `([^\p{L}\p{N}]|$)`)
		var mentions []string
		for i, line := range lines {
			if word.MatchString(line) {
				mentions = append(mentions, strconv.Itoa(i+1))
			}
		}
		if len(mentions) > 0 {
			switch {
			case len(mentions) == 1:
				location = fmt.Sprintf("it is at line %s.", mentions[0])
			case len(mentions) <= 5:
				location = fmt.Sprintf("it is on lines %s and %s.", strings.Join(mentions[:len(mentions)-1], ", "), mentions[len(mentions)-1])
			default:
				location = fmt.Sprintf("it is on lines %s and %d more.", strings.Join(mentions[:5], ", "), len(mentions)-5)
			}
			return fmt.Sprintf("- `%s` does not hold `%s`; %s", anchor, quote, location), true
		}
	}
	for k := 1; k <= len(lines); k++ {
		if strings.Contains(collapse(strings.Join(lines[k-1:min(k-1+(m-n+1), len(lines))], " ")), collapse(quote)) {
			e := k
			for !strings.Contains(collapse(strings.Join(lines[k-1:e], " ")), collapse(quote)) {
				e++
			}
			s := k
			for s < e && strings.Contains(collapse(strings.Join(lines[s:e], " ")), collapse(quote)) {
				s++
			}
			if s == e {
				location = fmt.Sprintf("it is at line %d.", s)
			} else {
				location = fmt.Sprintf("it is at lines %d-%d.", s, e)
			}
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
