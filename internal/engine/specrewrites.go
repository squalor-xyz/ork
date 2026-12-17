// SPDX-License-Identifier: GPL-3.0-or-later

package engine

// The spec-check brief's New occurrences of rewritten strings section (S1171).
// The scan scope is decided (adj 1289). A slice whose Removed phrases line names
// a string lists the added lines that commits made after the spec was written,
// and that still hold it. A commit that changed a Files path can add the string
// in a file the spec does not list; this section names that line.

import (
	"context"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/squalor-xyz/ork/internal/clirun"
)

// removedRolesPath is the one file under a folder removedPhraseSkipDirs names
// whose added lines the scan reads: the role matrix (adj 1289).
const removedRolesPath = ".slicer/relay-roles.json"

// hunkStart reads the first new-file line number from a hunk header.
var hunkStart = regexp.MustCompile(`^@@ -\d+(?:,\d+)? \+(\d+)`)

// rewrittenLine is an added line of a hunk and its line number in the new file.
type rewrittenLine struct {
	line int
	text string
}

// rewrittenPathWanted reports whether the scan reads the added lines of path:
// every path except one under a folder removedPhraseSkipDirs names, and the
// role matrix file.
func rewrittenPathWanted(path string) bool {
	if path == removedRolesPath {
		return true
	}
	top, _, nested := strings.Cut(path, "/")
	return !nested || !removedPhraseSkipDirs[top]
}

// newOccurrenceFindings reads the output of git show -U0 in changedLogFormat and
// lists each added line, as HASH PATH:LINE: TEXT, that holds a phrase more often
// than its hunk removes it, ignoring case. LINE is the line number as of that
// commit. Lines of a path rewrittenPathWanted does not read are not listed.
func newOccurrenceFindings(out string, phrases []string) []string {
	var findings []string
	var hash, path string
	inHeader := false
	var added []rewrittenLine
	var removed []string
	next := 0
	flush := func() {
		if path != "" {
			findings = append(findings, hunkOccurrences(hash, path, phrases, added, removed)...)
		}
		added, removed = nil, nil
	}
	for _, line := range strings.Split(out, "\n") {
		switch {
		case strings.HasPrefix(line, "commit "):
			flush()
			hash, _, _ = strings.Cut(strings.TrimPrefix(line, "commit "), " ")
			path, inHeader = "", false
		case strings.HasPrefix(line, "diff --git "):
			flush()
			path, inHeader = "", true
		case inHeader && strings.HasPrefix(line, "+++ "):
			// The +++ header is read only before the first hunk of a file.
			path = ""
			if name := strings.TrimPrefix(strings.TrimPrefix(line, "+++ "), "b/"); name != "/dev/null" && rewrittenPathWanted(name) {
				path = name
			}
		case strings.HasPrefix(line, "@@"):
			flush()
			inHeader = false
			if m := hunkStart.FindStringSubmatch(line); m != nil {
				next, _ = strconv.Atoi(m[1])
			}
		case inHeader:
		case strings.HasPrefix(line, "+"):
			added = append(added, rewrittenLine{next, line[1:]})
			next++
		case strings.HasPrefix(line, "-"):
			removed = append(removed, line[1:])
		case strings.HasPrefix(line, " "):
			next++
		}
	}
	flush()
	return findings
}

// hunkOccurrences lists the added lines of one hunk that hold a phrase more
// often than the hunk's removed lines do. A line is listed once, however many
// phrases it holds. Its text is trimmed and cut to supersededLineChars.
func hunkOccurrences(hash, path string, phrases []string, added []rewrittenLine, removed []string) []string {
	listed := make([]bool, len(added))
	for _, p := range phrases {
		p = strings.ToLower(p)
		n, m := 0, 0
		for _, a := range added {
			n += strings.Count(strings.ToLower(a.text), p)
		}
		for _, r := range removed {
			m += strings.Count(strings.ToLower(r), p)
		}
		if n <= m {
			continue
		}
		for i, a := range added {
			if strings.Contains(strings.ToLower(a.text), p) {
				listed[i] = true
			}
		}
	}
	var out []string
	for i, a := range added {
		if !listed[i] {
			continue
		}
		text := strings.TrimSpace(a.text)
		if r := []rune(text); len(r) > supersededLineChars {
			text = string(r[:supersededLineChars])
		}
		out = append(out, fmt.Sprintf("%s %s:%d: %s", hash, path, a.line, text))
	}
	return out
}

// rewrittenStringFindings runs one git show over commits and returns what
// newOccurrenceFindings lists for phrases. It returns nil, with no git call,
// when there are no phrases or no commits, and nil when git show fails. The
// scan does not apply docOnlySlice (S1171, adj 1289).
func rewrittenStringFindings(ctx context.Context, d Deps, root string, phrases, commits []string) []string {
	if len(phrases) == 0 || len(commits) == 0 {
		return nil
	}
	args := []string{"-C", root, "show", changedLogFormat, "-U0", "-M", "--relative", "--no-color", "--no-ext-diff", "--no-textconv", "--src-prefix=a/", "--dst-prefix=b/"}
	res, err := clirun.Run(ctx, clirun.Call{Bin: d.gitBin(), Args: append(args, commits...), Timeout: 30 * time.Second})
	if err != nil {
		return nil
	}
	return newOccurrenceFindings(string(res.Stdout), phrases)
}

// newOccurrencesSection is the advisory brief section, or nil when no slice has
// a finding. For each slice it lists at most supersededCitationsCap findings and
// then a count line for the rest (S1171, proposed).
func newOccurrencesSection(findings map[string][]string) *BriefSection {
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
		list := findings[id]
		for _, f := range list[:min(len(list), supersededCitationsCap)] {
			b.WriteString("- " + id + ": " + f + "\n")
		}
		if more := len(list) - supersededCitationsCap; more > 0 {
			fmt.Fprintf(&b, "- %s: %d more not listed\n", id, more)
		}
	}
	b.WriteString("\nCommits that changed a Files path after the spec added these lines, which hold a string the slice's Removed phrases line names. Line numbers are as of the listed commit. For each, check that the slice's Files and Implement cover the line or that it is correct as it stands; a line that the slice leaves stale is a finding for that slice. This list is advisory.")
	return &BriefSection{Title: "New occurrences of rewritten strings", Body: b.String()}
}
