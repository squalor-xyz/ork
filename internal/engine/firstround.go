// SPDX-License-Identifier: GPL-3.0-or-later

package engine

import (
	"context"
	"fmt"
	"strings"

	"github.com/squalor-xyz/ork/internal/runrec"
)

// S895: ensureWorktree may reuse a worktree an earlier run left with product
// changes. Name them before asking the implementer to finish the slice.
const maxLeftoverPaths = 20

func leftoverProductPaths(paths []string) []string {
	var product []string
	for _, path := range paths {
		first, _, _ := strings.Cut(path, "/")
		if first != ".slicer" && !strings.Contains(path, "/.slicer/") {
			product = append(product, path)
		}
	}
	return product
}

func firstRoundBody(item, status string, leftover []string) string {
	notStarted := "The slice is not started: run `slicer start " + item + " --render --strict` first."
	if len(leftover) == 0 {
		return "This is the first round. " + notStarted
	}
	n := min(len(leftover), maxLeftoverPaths)
	listing := strings.Join(leftover[:n], "\n") + "\n"
	if n < len(leftover) {
		listing += fmt.Sprintf("... and %d more\n", len(leftover)-n)
	}
	var sentence string
	switch status {
	case "started":
		sentence = "The slice is already started; do not start it again."
	case "open":
		sentence = notStarted
	default:
		sentence = "Run `slicer show " + item + "` to see whether the slice is started; start it with `slicer start " + item + " --render --strict` only if it is not."
	}
	return "This is the first round of this run, but the worktree already holds uncommitted changes from an earlier attempt:\n\n```\n" + listing + "```\n\n" + sentence + " Read `git diff HEAD` and the files above before you change anything; keep what fits the spec and finish the slice."
}

// committedBranchBody names the product paths an earlier run committed on the
// slice branch (S1385). It returns "" when there are none.
func committedBranchBody(paths []string) string {
	paths = leftoverProductPaths(paths)
	if len(paths) == 0 {
		return ""
	}
	n := min(len(paths), maxLeftoverPaths)
	listing := strings.Join(paths[:n], "\n") + "\n"
	if n < len(paths) {
		listing += fmt.Sprintf("... and %d more\n", len(paths)-n)
	}
	return "Earlier commits on this slice branch already change these paths:\n\n```\n" + listing + "```\n\nRead them with `git diff` against the merge base before you write tests. Some of the failing tests may already pass, so run them first, and write only the tests and code still missing."
}

// committedChanges returns the product paths the slice branch already changes
// against the merge base (S1385). A failed read is advisory and returns nil.
func (e *Engine) committedChanges(ctx context.Context, rec runrec.Record) []string {
	mergeBase, err := e.mergeBase(ctx, rec)
	if err != nil {
		return nil
	}
	out, err := e.gitRead(ctx, rec.Worktree, "diff", "--name-only", "-z", "--no-renames", mergeBase, "HEAD")
	if err != nil {
		return nil
	}
	var paths []string
	for _, p := range strings.Split(out, "\x00") {
		if p != "" {
			paths = append(paths, p)
		}
	}
	return leftoverProductPaths(paths)
}

// startedRetryBody replaces the clean first-round body on a later attempt of
// the same first round when the slice is already started (S1336).
const startedRetryBody = "This is the first round of this run, but an earlier attempt already started the slice; do not start it again."

// retriedFirstRound is S1336: when status is started, it returns a copy of
// sections in which a Round section holding the clean first-round body gets
// startedRetryBody. Otherwise it returns sections as given. It never changes
// the input slice.
func retriedFirstRound(item, status string, sections []BriefSection) []BriefSection {
	if status != "started" {
		return sections
	}
	clean := firstRoundBody(item, "", nil)
	var out []BriefSection
	for i, s := range sections {
		if s.Title == "Round" && s.Body == clean {
			if out == nil {
				out = append([]BriefSection(nil), sections...)
			}
			out[i].Body = startedRetryBody
		}
	}
	if out == nil {
		return sections
	}
	return out
}

func (e *Engine) leftoverChanges(ctx context.Context, rec runrec.Record) (string, []string) {
	out, err := e.gitRead(ctx, rec.Worktree, "status", "--untracked-files=normal", "--porcelain=v1", "-z")
	if err != nil {
		return "", nil
	}
	paths := leftoverProductPaths(parsePorcelainZ(out))
	if len(paths) == 0 {
		return "", nil
	}
	root, err := e.slicerRoot(ctx, rec)
	if err != nil {
		return "", paths
	}
	raw, err := e.d.Slicer.ShowRaw(ctx, root, rec.Item)
	if err != nil {
		return "", paths
	}
	return sliceStatus(raw), paths
}
