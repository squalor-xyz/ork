// SPDX-License-Identifier: GPL-3.0-or-later

package engine

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/squalor-xyz/ork/internal/clirun"
	"github.com/squalor-xyz/ork/internal/runrec"
)

// worktreeTree writes the worktree, tracked and untracked files that git does
// not ignore, to a git tree and returns its id (S1421, adj 1015
// engine.fix-round-overlay = write-tree). It works on a copy of the worktree's
// index in tmpDir (GIT_INDEX_FILE), so only git objects are added: no ref, no
// index and no worktree file changes. That is why it is not a writes[] entry.
// The copy keeps the index's mtime so that git's racy-git check still re-reads a same-size edit (S2215).
// The copy is removed on every path.
func (e *Engine) worktreeTree(ctx context.Context, worktree, tmpDir string) (string, error) {
	out, err := e.gitRead(ctx, worktree, "rev-parse", "--git-path", "index")
	if err != nil {
		return "", fmt.Errorf("git rev-parse --git-path index: %w", err)
	}
	index := strings.TrimSpace(out)
	if index == "" {
		return "", errors.New("git rev-parse --git-path index printed nothing")
	}
	if !filepath.IsAbs(index) {
		index = filepath.Join(worktree, index)
	}
	tmpIndex := filepath.Join(tmpDir, "round-index")
	defer os.Remove(tmpIndex)
	info, statErr := os.Stat(index)
	data, err := os.ReadFile(index)
	switch {
	case err == nil:
		if statErr != nil {
			return "", statErr
		}
		if err := os.WriteFile(tmpIndex, data, 0o600); err != nil {
			return "", err
		}
		if err := os.Chtimes(tmpIndex, info.ModTime(), info.ModTime()); err != nil {
			return "", err
		}
	case errors.Is(err, os.ErrNotExist):
		// A missing index starts empty.
	default:
		return "", err
	}
	env := append(os.Environ(), "GIT_INDEX_FILE="+tmpIndex)
	for _, args := range [][]string{{"add", "-A"}, {"write-tree"}} {
		res, err := clirun.Run(ctx, clirun.Call{Bin: e.d.gitBin(), Args: append([]string{"-C", worktree}, args...), Env: env, Timeout: 30 * time.Second})
		if err != nil {
			return "", fmt.Errorf("git %s: %w", args[0], err)
		}
		if args[0] == "write-tree" {
			id := strings.TrimSpace(string(res.Stdout))
			if id == "" {
				return "", errors.New("git write-tree printed nothing")
			}
			return id, nil
		}
	}
	return "", errors.New("unreachable")
}

// fixRoundTree returns the round and the start tree of the newest implementer
// fix round: a later round without a tree gives none. Every attempt of a round
// (a shape retry, a connection retry) writes a tree, but the round started at
// the first one, so the oldest tree of the round is the one returned; a retry's
// tree already holds the earlier attempt's edits.
func fixRoundTree(rec runrec.Record) (round int, tree string) {
	top := 0
	for _, old := range rec.Roles {
		if old.Role == RoleImplementer && old.Part == "" {
			top = max(top, old.Round)
		}
	}
	for _, old := range rec.Roles {
		if old.Role == RoleImplementer && old.Part == "" && old.Round == top && old.StartTree != "" {
			return top, old.StartTree
		}
	}
	return 0, ""
}

const roundOverlayIntro = "Each line runs the package's tests with only this file reverted to how it was when implementer fix round %d started, so a test added in round %d that fails here covers round %d's change; changes from earlier rounds stay in place. Use `## Base overlays` to revert the whole slice. A command changes nothing in the tree."

// roundOverlaySection lists, for each non-test Go file changed since the start
// of the newest implementer fix round, an overlay that reverts only that
// round's change (S1421, adj 1015). A file the round's tree lacks maps to "",
// which `go` reads as a file that does not exist. Like the base overlays it is
// advisory: a failed read gives one "Check incomplete" line and never pauses
// the run. It returns nil when no fix round tree is recorded or no non-test Go
// file changed since it.
func (e *Engine) roundOverlaySection(ctx context.Context, rec runrec.Record, tmpDir string) *BriefSection {
	const title = "Fix round overlays"
	round, tree := fixRoundTree(rec)
	if tree == "" {
		return nil
	}
	incomplete := &BriefSection{Title: title, Body: fmt.Sprintf("Check incomplete: the worktree at the start of fix round %d could not be read; this does not block the run.", round)}
	current, err := e.worktreeTree(ctx, rec.Worktree, tmpDir)
	if err != nil {
		return incomplete
	}
	out, err := e.gitRead(ctx, rec.Worktree, "diff-tree", "-r", "--name-only", "-z", "--no-renames", tree, current)
	if err != nil {
		return incomplete
	}
	var goFiles, testFiles []string
	for _, p := range strings.Split(out, "\x00") {
		switch {
		case p == "" || baseOverlayTrackingPath(p) || !strings.HasSuffix(p, ".go"):
		case strings.HasSuffix(p, "_test.go"):
			testFiles = append(testFiles, p)
		default:
			goFiles = append(goFiles, p)
		}
	}
	slices.Sort(goFiles)
	goFiles = slices.Compact(goFiles)
	slices.Sort(testFiles)
	testFiles = slices.Compact(testFiles)
	if len(goFiles) == 0 {
		return nil
	}
	leftOut := 0
	if len(goFiles) > baseOverlayLimit {
		leftOut = len(goFiles) - baseOverlayLimit
		goFiles = goFiles[:baseOverlayLimit]
	}
	copies := filepath.Join(tmpDir, fmt.Sprintf("round-%d", round))
	var entries, unread []string
	for _, p := range goFiles {
		_, key, replacement, err := e.writeRevCopy(ctx, rec, copies, tree, p)
		if err != nil {
			unread = append(unread, "`"+p+"`")
			continue
		}
		overlayFile := filepath.Join(tmpDir, fmt.Sprintf("overlay-round-%d-%d.json", round, len(entries)+1))
		if writeOverlayJSON(overlayFile, map[string]string{key: replacement}) != nil {
			unread = append(unread, "`"+p+"`")
			continue
		}
		if output, failed := e.overlayVetOutput(ctx, rec, overlayFile, packageArg(p)); failed {
			entries = append(entries, "- `"+p+"`: does not build: "+vetMessage(output)+".")
			continue
		}
		entry := fmt.Sprintf("- `%s`: `go -C %s test -overlay %s -count=1 %s`", p, ShellWord(rec.Worktree), ShellWord(overlayFile), ShellWord(packageArg(p)))
		for _, f := range testFiles {
			if path.Dir(f) != path.Dir(p) {
				continue
			}
			source, err := e.gitRead(ctx, rec.Worktree, "show", tree+":"+f)
			if err != nil && !notInBase(err) {
				continue
			}
			for _, name := range addedTestNames(rec.Worktree, f, source, err == nil) {
				entry += fmt.Sprintf("\n  - Test `%s`: `go -C %s test -overlay %s -count=1 -run %s %s`", name, ShellWord(rec.Worktree), ShellWord(overlayFile), ShellWord(perTestRunPattern(name)), ShellWord(packageArg(p)))
			}
		}
		entries = append(entries, entry)
	}
	var body strings.Builder
	fmt.Fprintf(&body, roundOverlayIntro+"\n\n", round, round, round)
	body.WriteString(strings.Join(entries, "\n"))
	if len(entries) > 0 {
		body.WriteString("\n")
	}
	if leftOut > 0 {
		noun := "files were"
		if leftOut == 1 {
			noun = "file was"
		}
		fmt.Fprintf(&body, "\n%d more changed Go %s left out (ork lists at most %d).\n", leftOut, noun, baseOverlayLimit)
	}
	if len(unread) > 0 {
		fmt.Fprintf(&body, "\nCheck incomplete: the version of %s at the start of fix round %d could not be read; this does not block the run.\n", strings.Join(unread, ", "), round)
	}
	return &BriefSection{Title: title, Body: strings.TrimRight(body.String(), "\n")}
}
