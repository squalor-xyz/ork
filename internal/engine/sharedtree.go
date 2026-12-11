// SPDX-License-Identifier: GPL-3.0-or-later

package engine

import (
	"context"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/squalor-xyz/ork/internal/runrec"
)

// The names are built from parts so that this file holds neither literal
// itself and never lists its own lines.
const (
	sharedTreeWorktreeLit = "\"" + "worktree" + "\""
	sharedTreeRemoveLit   = "\"" + "remove" + "\""
	sharedTreeCall        = "filledTree" + "("
	sharedTreeDecl        = "func " + sharedTreeCall
)

// sharedTreeEntry is one line that calls the function that builds a run's
// worktree path.
type sharedTreeEntry struct {
	Path string // relative to the worktree, with forward slashes
	Line int    // 1-based
	Text string
}

// sharedTreeAddsRemove reports whether the branch adds, in a non-test Go file,
// a line that holds both "worktree" and "remove" as string literals.
func sharedTreeAddsRemove(lines []decisionLine) bool {
	for _, l := range lines {
		if strings.HasSuffix(l.path, ".go") && strings.Contains(l.text, sharedTreeWorktreeLit) && strings.Contains(l.text, sharedTreeRemoveLit) {
			return true
		}
	}
	return false
}

// sharedTreeCallers finds the lines under worktree/internal that call the
// worktree path builder, apart from its declaration, sorted by path, then line.
// It also returns the paths it could not read.
func sharedTreeCallers(worktree string) ([]sharedTreeEntry, []string) {
	root := filepath.Join(worktree, "internal")
	var entries []sharedTreeEntry
	var unread []string
	_ = filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			if p == root && os.IsNotExist(err) {
				return nil
			}
			unread = append(unread, ucsRel(worktree, p))
			if d != nil && d.IsDir() {
				return fs.SkipDir
			}
			return nil
		}
		if d.IsDir() || !d.Type().IsRegular() || !strings.HasSuffix(p, ".go") || strings.HasSuffix(p, "_test.go") {
			return nil
		}
		rel := ucsRel(worktree, p)
		src, err := os.ReadFile(p)
		if err != nil {
			unread = append(unread, rel)
			return nil
		}
		for i, line := range strings.Split(string(src), "\n") {
			text := strings.TrimSpace(line)
			if strings.Contains(text, sharedTreeCall) && !strings.HasPrefix(text, sharedTreeDecl) {
				entries = append(entries, sharedTreeEntry{Path: rel, Line: i + 1, Text: text})
			}
		}
		return nil
	})
	slices.SortFunc(entries, func(a, b sharedTreeEntry) int {
		if c := strings.Compare(a.Path, b.Path); c != 0 {
			return c
		}
		return a.Line - b.Line
	})
	return entries, unread
}

// sharedTreeSection tells the reviewer which code paths admit a run into a
// worktree path built by the path builder, when the branch adds a git worktree
// remove (S1747). A newer run of the same item reuses the path, so a remove
// there can delete a tree another run uses. Like the other branch checks, it is
// advisory: a failed read says the check is incomplete and never pauses the
// run. It returns nil when the branch adds no such line or no caller is found.
func (e *Engine) sharedTreeSection(ctx context.Context, rec runrec.Record, change branchChangeResult) *BriefSection {
	const title = "Runs that share a worktree path"
	lines, unavailable := e.branchDecisionLines(ctx, rec, change)
	if len(unavailable) > 0 {
		return &BriefSection{Title: title, Body: "Check incomplete: the branch diff could not be read; trace it yourself."}
	}
	if !sharedTreeAddsRemove(lines) {
		return nil
	}
	entries, unread := sharedTreeCallers(rec.Worktree)
	if len(entries) == 0 && len(unread) == 0 {
		return nil
	}

	var body strings.Builder
	if len(entries) > 0 {
		body.WriteString("This branch adds a git worktree remove. These code paths admit a run into a worktree path built by filledTree, so a newer run of the same item can share the removed tree; check that the remove cannot delete a tree another run uses. This list is advisory.\n\n")
		listed := entries
		if len(listed) > baseOverlayLimit {
			listed = listed[:baseOverlayLimit]
		}
		for _, entry := range listed {
			fmt.Fprintf(&body, "- `%s:%d` (`%s`)\n", entry.Path, entry.Line, entry.Text)
		}
		if leftOut := len(entries) - len(listed); leftOut > 0 {
			noun := "callers were"
			if leftOut == 1 {
				noun = "caller was"
			}
			fmt.Fprintf(&body, "\n%d more %s left out (ork lists at most %d). Search `internal/` for the rest yourself.\n", leftOut, noun, baseOverlayLimit)
		}
	}
	if len(unread) > 0 {
		if body.Len() > 0 {
			body.WriteString("\n")
		}
		body.WriteString("Check incomplete: ork could not read " + ucsQuote(unread) + ". Trace the callers there yourself; this does not block the run.\n")
	}
	return &BriefSection{Title: title, Body: strings.TrimRight(body.String(), "\n")}
}
