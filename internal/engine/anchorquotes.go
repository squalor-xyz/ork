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

var anchorQuote = regexp.MustCompile("`([A-Za-z0-9_./-]+):([0-9]+)(?:-([0-9]+))?`[^`]*?\\b(?:replace|change)\\s+`([^`]+)`")

func anchorQuoteFindings(root, implement string) []string {
	var findings []string
	collapse := func(s string) string { return strings.Join(strings.Fields(s), " ") }
	for _, line := range strings.Split(implement, "\n") {
		for _, match := range anchorQuote.FindAllStringSubmatch(line, -1) {
			path, quote := match[1], match[4]
			if filepath.IsAbs(path) || strings.HasPrefix(filepath.Clean(path), "..") {
				continue
			}
			raw, err := os.ReadFile(filepath.Join(root, path))
			if err != nil {
				continue
			}
			lines := strings.Split(string(raw), "\n")
			if lines[len(lines)-1] == "" {
				lines = lines[:len(lines)-1]
			}
			n, _ := strconv.Atoi(match[2])
			m := n
			anchor := path + ":" + match[2]
			if match[3] != "" {
				m, _ = strconv.Atoi(match[3])
				anchor += "-" + match[3]
			}
			if n < 1 || n > len(lines) {
				findings = append(findings, fmt.Sprintf("- `%s` is past the end of the file, which has %d lines.", anchor, len(lines)))
				continue
			}
			m = min(max(m, n), len(lines))
			if strings.Contains(collapse(strings.Join(lines[n-1:m], " ")), collapse(quote)) {
				continue
			}
			location := "it is not in the file."
			for k := 1; k <= len(lines); k++ {
				if strings.Contains(collapse(strings.Join(lines[k-1:min(k-1+(m-n+1), len(lines))], " ")), collapse(quote)) {
					location = fmt.Sprintf("it is at line %d.", k)
					break
				}
			}
			findings = append(findings, fmt.Sprintf("- `%s` does not hold `%s`; %s", anchor, quote, location))
		}
	}
	return findings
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
	b.WriteString("\nThese Implement steps cite a line anchor whose lines do not hold the text the step replaces, or that is past the end of the file. In the slice's section of your report, name the corrected anchor for each, so the spec is fixed before the implementer copies it. This list is advisory: a stale anchor alone does not make a slice not ready.")
	return &BriefSection{Title: "Citation anchors", Body: b.String()}
}
