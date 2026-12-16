// SPDX-License-Identifier: GPL-3.0-or-later

package cli

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// movedMaxLines caps the text of `ork api moved`, as renderChanged caps
// `ork api changed` (S1803).
const movedMaxLines = 150

// movedLine is a removed or an added line: its file, its line number in that
// file and its exact text.
type movedLine struct {
	Path string `json:"path"`
	Line int    `json:"line"`
	Text string `json:"text"`
}

// movedFile is an untracked file. A symlink, a file that is not regular and a
// binary file (one with a NUL byte) are Skipped and not read, so no text from
// outside the worktree and no binary bytes are printed.
type movedFile struct {
	Path    string
	Content string
	Skipped bool
}

// movedOrder is a new file with Count moved lines out of order.
type movedOrder struct {
	Path  string `json:"path"`
	Count int    `json:"count"`
}

// movedDoc is the --json object of `ork api moved`. The counts are the full
// totals. The lists hold the rows the text shows, and Cut counts the rows past
// the cap.
type movedDoc struct {
	Base                  string       `json:"base"`
	MergeBase             string       `json:"merge_base"`
	Note                  string       `json:"note,omitempty"`
	Removed               int          `json:"removed"`
	Added                 int          `json:"added"`
	Matched               int          `json:"matched"`
	UnmatchedRemoved      []movedLine  `json:"unmatched_removed"`
	UnmatchedRemovedCount int          `json:"unmatched_removed_count"`
	UnmatchedAdded        []movedLine  `json:"unmatched_added"`
	UnmatchedAddedCount   int          `json:"unmatched_added_count"`
	OrderKept             bool         `json:"order_kept"`
	OutOfOrder            []movedOrder `json:"out_of_order"`
	NotRead               []string     `json:"not_read"`
	Cut                   int          `json:"cut"`
}

// The sections of a movedRow, which pick the --json list its text feeds.
const (
	movedSectionNone = iota
	movedSectionRemoved
	movedSectionAdded
	movedSectionOrder
	movedSectionNotRead
)

// movedRow is one line of the text, with the data its --json list needs.
type movedRow struct {
	text    string
	section int
	line    movedLine
	order   movedOrder
}

// apiMoved is `ork api moved`. It reads the branch's diff and untracked files
// with git and does not dial the daemon (S1803, adj 1195, adj 1196).
func (a *App) apiMoved(ctx context.Context, o *output, root string) int {
	g, code := a.readChangedGit(ctx, o, root)
	if code != ExitOK {
		return code
	}
	files := make([]movedFile, 0, len(g.untracked))
	for _, path := range g.untracked {
		files = append(files, readMovedFile(root, path))
	}
	doc, text := movedReport(g.base, g.mergeBase, g.diff, files)
	if o.json {
		return o.printJSON(doc)
	}
	fmt.Fprint(o.stdout, text)
	return ExitOK
}

// readMovedFile reads the untracked file path under root. A symlink, a file that
// is not regular and a binary file are Skipped, so a link out of the worktree is
// not read and no binary bytes are printed.
func readMovedFile(root, path string) movedFile {
	full := filepath.Join(root, path)
	st, err := os.Lstat(full)
	if err != nil || !st.Mode().IsRegular() {
		return movedFile{Path: path, Skipped: true}
	}
	b, err := os.ReadFile(full)
	if err != nil || bytes.IndexByte(b, 0) >= 0 {
		return movedFile{Path: path, Skipped: true}
	}
	return movedFile{Path: path, Content: string(b)}
}

// movedReport compares the removed and added lines of patch, a `git diff -U0`
// of the branch against its merge-base, and the lines of the untracked files,
// as exact multisets (adj 1196). It returns the --json object and the text.
func movedReport(base, mergeBase, patch string, files []movedFile) (movedDoc, string) {
	removed, added, notRead := movedPatchLines(patch)
	for _, f := range files {
		if f.Skipped {
			notRead = append(notRead, f.Path)
			continue
		}
		for n, text := range movedTextLines(f.Content) {
			added = append(added, movedLine{Path: f.Path, Line: n + 1, Text: text})
		}
	}
	doc := movedDoc{
		Base: base, MergeBase: mergeBase, Removed: len(removed), Added: len(added),
		UnmatchedRemoved: []movedLine{}, UnmatchedAdded: []movedLine{},
		OutOfOrder: []movedOrder{}, NotRead: []string{},
	}
	// A diff with no hunk, such as a binary, mode-only or empty-file change, is
	// still a change: it reads as no changes only when the patch is empty.
	if len(removed) == 0 && len(added) == 0 && len(files) == 0 && strings.TrimSpace(patch) == "" {
		doc.Note = "no changes"
		doc.OrderKept = true
		return movedCut(doc, []movedRow{
			{text: "base " + base}, {text: "merge-base " + mergeBase}, {text: "no changes"},
		})
	}
	from, used := movedMatch(removed, added)
	var unRemoved, unAdded []movedLine
	for j, r := range removed {
		if !used[j] {
			unRemoved = append(unRemoved, r)
		}
	}
	for i, a := range added {
		if from[i] < 0 {
			unAdded = append(unAdded, a)
		}
	}
	order := movedOutOfOrder(removed, added, from)
	doc.Matched = len(added) - len(unAdded)
	doc.UnmatchedRemovedCount = len(unRemoved)
	doc.UnmatchedAddedCount = len(unAdded)
	doc.OrderKept = len(order) == 0

	rows := []movedRow{{text: "base " + base}, {text: "merge-base " + mergeBase}}
	rows = append(rows, movedRow{text: fmt.Sprintf("counts: removed %d, added %d, matched %d, unmatched removed %d, unmatched added %d",
		len(removed), len(added), doc.Matched, len(unRemoved), len(unAdded))})
	// The order rows come right after the counts, so the line cap does not hide
	// them (S1963).
	for _, o := range order {
		rows = append(rows, movedRow{text: fmt.Sprintf("%s: order differs, %d lines out of order", o.Path, o.Count), section: movedSectionOrder, order: o})
	}
	if len(order) == 0 {
		rows = append(rows, movedRow{text: "order kept"})
	}
	rows = appendMovedLines(rows, "unmatched removed:", movedSectionRemoved, unRemoved)
	rows = appendMovedLines(rows, "unmatched added:", movedSectionAdded, unAdded)
	for _, p := range notRead {
		rows = append(rows, movedRow{text: "not read: " + p, section: movedSectionNotRead, line: movedLine{Path: p}})
	}
	return movedCut(doc, rows)
}

// appendMovedLines adds a head row and one row per line, or nothing when lines
// is empty.
func appendMovedLines(rows []movedRow, head string, section int, lines []movedLine) []movedRow {
	if len(lines) == 0 {
		return rows
	}
	rows = append(rows, movedRow{text: head})
	for _, l := range lines {
		rows = append(rows, movedRow{text: fmt.Sprintf("%s:%d  %s", l.Path, l.Line, l.Text), section: section, line: l})
	}
	return rows
}

// movedCut joins the rows into the text. Past movedMaxLines it keeps the first
// movedMaxLines-1 rows and ends with "cut: N lines omitted", as renderChanged
// does. The --json lists take the rows shown.
func movedCut(doc movedDoc, rows []movedRow) (movedDoc, string) {
	shown := rows
	if len(rows) > movedMaxLines {
		doc.Cut = len(rows) - (movedMaxLines - 1)
		shown = append(append([]movedRow{}, rows[:movedMaxLines-1]...), movedRow{text: fmt.Sprintf("cut: %d lines omitted", doc.Cut)})
	}
	var b strings.Builder
	for _, r := range shown {
		b.WriteString(r.text)
		b.WriteByte('\n')
		switch r.section {
		case movedSectionRemoved:
			doc.UnmatchedRemoved = append(doc.UnmatchedRemoved, r.line)
		case movedSectionAdded:
			doc.UnmatchedAdded = append(doc.UnmatchedAdded, r.line)
		case movedSectionOrder:
			doc.OutOfOrder = append(doc.OutOfOrder, r.order)
		case movedSectionNotRead:
			doc.NotRead = append(doc.NotRead, r.line.Path)
		}
	}
	return doc, b.String()
}

// movedMatch pairs each added line, in diff order, with the earliest unused
// removed line of equal text (S1963). A repeated line may pair with another
// copy than the one that moved; movedOutOfOrder says which pairs it counts.
// from[i] is the index in removed that added line i matched, or -1. used[j]
// reports whether removed line j matched.
func movedMatch(removed, added []movedLine) (from []int, used []bool) {
	pool := map[string][]int{}
	for j, r := range removed {
		pool[r.Text] = append(pool[r.Text], j)
	}
	from = make([]int, len(added))
	used = make([]bool, len(removed))
	for i, a := range added {
		from[i] = -1
		if js := pool[a.Text]; len(js) > 0 {
			from[i] = js[0]
			used[js[0]] = true
			pool[a.Text] = js[1:]
		}
	}
	return from, used
}

// movedOutOfOrder counts, for each new file, the matched lines whose source line
// is lower than that of the previous matched line from the same source file. It
// counts only a non-blank line whose text occurs once in removed and once in
// added: any other pair may join copies that did not move, such as a `)` or a
// blank line of a new file's header (S1963). Only new files with lines out of
// order are returned, in diff order.
func movedOutOfOrder(removed, added []movedLine, from []int) []movedOrder {
	removedCount, addedCount := movedTextCounts(removed), movedTextCounts(added)
	var out []movedOrder
	for start := 0; start < len(added); {
		end := start
		for end < len(added) && added[end].Path == added[start].Path {
			end++
		}
		last := map[string]int{}
		count := 0
		for i := start; i < end; i++ {
			text := added[i].Text
			if from[i] < 0 || removedCount[text] > 1 || addedCount[text] > 1 || strings.TrimSpace(text) == "" {
				continue
			}
			src := removed[from[i]]
			if prev, ok := last[src.Path]; ok && src.Line < prev {
				count++
			}
			last[src.Path] = src.Line
		}
		if count > 0 {
			out = append(out, movedOrder{Path: added[start].Path, Count: count})
		}
		start = end
	}
	return out
}

// movedTextCounts is how often each text occurs in lines.
func movedTextCounts(lines []movedLine) map[string]int {
	n := map[string]int{}
	for _, l := range lines {
		n[l.Text]++
	}
	return n
}

// movedPatchLines reads the removed and added lines of a `git diff -U0` patch,
// in diff order, and the files whose binary change has no lines to compare. A
// hunk body is read by the counts in its header, so a removed line that starts
// with "--" is not taken for a file header. A removed line takes the old file's
// path and number, an added line the new file's.
func movedPatchLines(patch string) (removed, added []movedLine, binary []string) {
	var oldPath, newPath string
	var oldNo, oldLeft, newNo, newLeft int
	for _, line := range strings.Split(patch, "\n") {
		if oldLeft > 0 || newLeft > 0 {
			switch {
			case oldLeft > 0 && strings.HasPrefix(line, "-"):
				removed = append(removed, movedLine{Path: oldPath, Line: oldNo, Text: line[1:]})
				oldNo++
				oldLeft--
				continue
			case newLeft > 0 && strings.HasPrefix(line, "+"):
				added = append(added, movedLine{Path: newPath, Line: newNo, Text: line[1:]})
				newNo++
				newLeft--
				continue
			}
		}
		switch {
		case strings.HasPrefix(line, "diff --git "):
			oldPath, newPath = "", ""
		case strings.HasPrefix(line, "--- "):
			oldPath = movedPatchPath(line[len("--- "):], "a/")
		case strings.HasPrefix(line, "+++ "):
			newPath = movedPatchPath(line[len("+++ "):], "b/")
		case strings.HasPrefix(line, "@@ "):
			oldNo, oldLeft, newNo, newLeft = movedHunkStarts(line)
		case strings.HasPrefix(line, "Binary files "):
			binary = append(binary, movedBinaryPath(line))
		}
	}
	return removed, added, binary
}

// movedBinaryPath is the file that a "Binary files A and B differ" line names:
// B, or A when B is /dev/null. The sides are a/PATH and b/PATH. A path that
// holds " and " is read wrong, and the name is printed only as not read.
func movedBinaryPath(line string) string {
	rest := strings.TrimSuffix(strings.TrimPrefix(line, "Binary files "), " differ")
	oldSide, newSide, _ := strings.Cut(rest, " and ")
	if newSide == "/dev/null" {
		return movedPatchPath(oldSide, "a/")
	}
	return movedPatchPath(newSide, "b/")
}

// movedHunkStarts reads the starts and counts of a hunk header, "@@ -a[,b]
// +c[,d] @@".
func movedHunkStarts(header string) (oldNo, oldLeft, newNo, newLeft int) {
	f := strings.Fields(header)
	if len(f) < 3 || !strings.HasPrefix(f[1], "-") || !strings.HasPrefix(f[2], "+") {
		return 0, 0, 0, 0
	}
	oldNo, oldLeft = movedRange(f[1][1:])
	newNo, newLeft = movedRange(f[2][1:])
	return oldNo, oldLeft, newNo, newLeft
}

// movedRange reads "start" or "start,count". A missing count is 1.
func movedRange(s string) (int, int) {
	start, count, hasCount := strings.Cut(s, ",")
	n, err := strconv.Atoi(start)
	if err != nil {
		return 0, 0
	}
	if !hasCount {
		return n, 1
	}
	c, err := strconv.Atoi(count)
	if err != nil {
		return 0, 0
	}
	return n, c
}

// movedPatchPath is the path on a --- or +++ header line without its a/ or b/
// prefix. A quoted name is unquoted, a trailing tab is dropped, and /dev/null
// is "".
func movedPatchPath(rest, prefix string) string {
	rest = strings.TrimSuffix(rest, "\t")
	if strings.HasPrefix(rest, "\"") {
		if u, err := strconv.Unquote(rest); err == nil {
			rest = u
		}
	}
	if rest == "/dev/null" {
		return ""
	}
	return strings.TrimPrefix(rest, prefix)
}

// movedTextLines splits file content into lines. A final newline ends the last
// line and adds none.
func movedTextLines(s string) []string {
	if s == "" {
		return nil
	}
	return strings.Split(strings.TrimSuffix(s, "\n"), "\n")
}
