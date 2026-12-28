// SPDX-License-Identifier: GPL-3.0-or-later

package engine

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/squalor-xyz/ork/internal/runrec"
)

// repeatedCommentLimit is the most findings the section lists.
const repeatedCommentLimit = 20

// repeatedCommentMarker returns the line-comment marker of a file type the
// repeated comment check reads, or "" for any other file (adj 1425).
func repeatedCommentMarker(path string) string {
	switch filepath.Ext(path) {
	case ".go", ".cs", ".js", ".ts":
		return "//"
	case ".py", ".sh":
		return "#"
	}
	return ""
}

// repeatedCommentBlocks returns one finding for each added line that has a
// comment block directly above it and an equal one directly below it. A comment
// line is a line whose trimmed text starts with the file's marker.
func repeatedCommentBlocks(path, src string, added map[int]bool) []string {
	marker := repeatedCommentMarker(path)
	if marker == "" {
		return nil
	}
	lines := strings.Split(src, "\n")
	text := func(n int) string { return strings.TrimSpace(lines[n-1]) }
	isComment := func(n int) bool {
		return n >= 1 && n <= len(lines) && strings.HasPrefix(text(n), marker)
	}
	var findings []string
	for n := 1; n <= len(lines); n++ {
		if !added[n] || isComment(n) {
			continue
		}
		above := n - 1
		for isComment(above) {
			above--
		}
		below := n + 1
		for isComment(below) {
			below++
		}
		// The blocks are lines aFrom to aTo, above the added line, and bFrom to bTo, below it.
		aFrom, aTo, bFrom, bTo := above+1, n-1, n+1, below-1
		if aFrom > aTo || bFrom > bTo || aTo-aFrom != bTo-bFrom {
			continue
		}
		same := true
		for i := 0; i <= aTo-aFrom; i++ {
			if text(aFrom+i) != text(bFrom+i) {
				same = false
				break
			}
		}
		if same {
			findings = append(findings, fmt.Sprintf("%s:%d-%d and %s:%d-%d repeat one comment block around added line %d", path, aFrom, aTo, path, bFrom, bTo, n))
		}
	}
	return findings
}

// repeatedCommentHeaderPath returns the new-side path from the first "+++ "
// line of one file's diff, or false for a deleted file.
func repeatedCommentHeaderPath(chunk string) (string, bool) {
	for _, line := range strings.Split(chunk, "\n") {
		if !strings.HasPrefix(line, "+++ ") {
			continue
		}
		path := strings.TrimPrefix(line, "+++ ")
		if strings.HasPrefix(path, "\"") {
			if p, err := strconv.Unquote(path); err == nil {
				path = p
			}
		}
		path = strings.TrimPrefix(path, "b/")
		return path, path != "/dev/null"
	}
	return "", false
}

// repeatedCommentAdded maps each file with a new-side header in a zero-context
// diff to the new line numbers its hunks add.
func repeatedCommentAdded(diff string) map[string]map[int]bool {
	added := map[string]map[int]bool{}
	for _, chunk := range strings.Split("\n"+diff, "\ndiff --git ")[1:] {
		path, ok := repeatedCommentHeaderPath(chunk)
		if !ok {
			continue
		}
		lines := map[int]bool{}
		for _, h := range parseZeroContextHunks(chunk) {
			for n := h.newStart; n < h.newStart+h.newCount; n++ {
				lines[n] = true
			}
		}
		added[path] = lines
	}
	return added
}

// repeatedCommentSkipPath reports whether the check leaves a path alone. Test
// files are read.
func repeatedCommentSkipPath(path string) bool {
	for _, prefix := range []string{".slicer/", "decisions/", "landed-changed/"} {
		if strings.HasPrefix(path, prefix) {
			return true
		}
	}
	return false
}

// repeatedCommentSection returns the advisory Repeated comment blocks section
// for the reviewer and gate briefs, or nil when it has nothing to report.
func (e *Engine) repeatedCommentSection(ctx context.Context, rec runrec.Record, change branchChangeResult) *BriefSection {
	if change.Err != nil || change.MergeBase == "" {
		return repeatedCommentSectionOf(nil, nil, true)
	}
	diff, err := e.gitRead(ctx, rec.Worktree, "diff", "--no-color", "--no-ext-diff", "--no-renames", "--unified=0", change.MergeBase)
	if err != nil {
		return repeatedCommentSectionOf(nil, nil, true)
	}
	added := repeatedCommentAdded(diff)
	// A changed path with no diff header is untracked, so every line of it is added.
	untracked := map[string]bool{}
	var paths []string
	for p := range added {
		paths = append(paths, p)
	}
	for _, p := range change.Paths {
		if _, ok := added[p]; !ok && !untracked[p] {
			untracked[p] = true
			paths = append(paths, p)
		}
	}
	slices.Sort(paths)
	var findings, notes []string
	for _, p := range paths {
		if repeatedCommentSkipPath(p) {
			continue
		}
		if !filepath.IsLocal(p) {
			notes = append(notes, "Check incomplete for "+p+": the file could not be read.")
			continue
		}
		src, err := readDecisionKeyFile(filepath.Join(rec.Worktree, filepath.FromSlash(p)))
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			notes = append(notes, "Check incomplete for "+p+": the file could not be read.")
			continue
		}
		lines := added[p]
		if untracked[p] {
			lines = map[int]bool{}
			for _, n := range allLineNumbers(src) {
				lines[n] = true
			}
		}
		findings = append(findings, repeatedCommentBlocks(p, src, lines)...)
	}
	return repeatedCommentSectionOf(findings, notes, false)
}

// repeatedCommentSectionOf builds the section from the findings, the notes on
// files that could not be read, and whether the branch diff could not be read.
func repeatedCommentSectionOf(findings, notes []string, incomplete bool) *BriefSection {
	if len(findings) == 0 && len(notes) == 0 && !incomplete {
		return nil
	}
	var parts []string
	if len(findings) > 0 {
		listed := findings
		if len(listed) > repeatedCommentLimit {
			listed = listed[:repeatedCommentLimit]
		}
		body := strings.Join(listed, "\n")
		if more := len(findings) - len(listed); more > 0 {
			body += fmt.Sprintf("\n%d more not listed.", more)
		}
		parts = append(parts, body, "Each line names a comment block that stands both directly above and directly below one added line. Check that one copy was not left by mistake.")
	}
	parts = append(parts, notes...)
	if incomplete {
		parts = append(parts, "Check incomplete: the branch diff against the base could not be read.")
	}
	parts = append(parts, "This check is advisory and does not block the run.")
	return &BriefSection{Title: "Repeated comment blocks", Body: strings.Join(parts, "\n\n")}
}
