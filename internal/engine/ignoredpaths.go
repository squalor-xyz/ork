// SPDX-License-Identifier: GPL-3.0-or-later

package engine

// The spec-check brief's Paths a slice worktree lacks (S914): per slice, each
// relative path in the Files, Implement, Failing tests or Check text that git
// ignores in the project checkout and that exists there (S1049), such as a
// .scratch/ file. A slice worktree is made by git worktree add, so it does not
// hold such a file. The section is advisory, so a failed git call skips the
// slice instead of failing the check.

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/squalor-xyz/ork/internal/clirun"
)

// specPathCandidates lists the relative path words of the slice's Files,
// Implement, Failing tests and Check bodies, sorted, without repeats.
func specPathCandidates(raw string) []string {
	sections := sliceChecklistSections(raw)
	seen := map[string]bool{}
	var out []string
	for _, heading := range []string{"Files", "Implement", "Failing tests", "Check"} {
		for _, word := range strings.Fields(sections[heading]) {
			word = trimPathWord(word)
			word = lineAnchor.ReplaceAllString(word, "")
			if !strings.Contains(word, "/") || strings.HasPrefix(word, "-") || strings.HasPrefix(word, "/") || strings.Contains(word, "://") {
				continue
			}
			if clean := filepath.Clean(word); clean == ".." || strings.HasPrefix(clean, "../") {
				continue
			}
			if !seen[word] {
				seen[word] = true
				out = append(out, word)
			}
		}
	}
	slices.Sort(out)
	return out
}

// trimPathWord trims a word of backticks, quotes, parentheses, commas and
// semicolons, and of one trailing . or : (before or after a closing
// backtick, as in `x.go`.).
func trimPathWord(word string) string {
	const marks = "`\"'(),;"
	word = strings.Trim(word, marks)
	word = strings.TrimSuffix(word, ".")
	word = strings.TrimSuffix(word, ":")
	return strings.Trim(word, marks)
}

// ignoredPathFindings is one line per ignored candidate that exists in the
// project checkout at root (a file, a directory or a link), in candidate
// order, or nil when there is none. An ignored path the checkout does not
// hold, such as one a test builds in its own temp repository, is left out.
func ignoredPathFindings(root string, candidates []string, ignored map[string]bool) []string {
	var out []string
	for _, p := range candidates {
		if !ignored[p] {
			continue
		}
		if _, err := os.Lstat(filepath.Join(root, filepath.FromSlash(p))); err == nil {
			out = append(out, "- `"+p+"` is ignored by git, so a slice worktree does not have it.")
		}
	}
	return out
}

// gitIgnoredPaths asks git check-ignore which of paths the checkout at root
// ignores, one --stdin -z call with NUL-delimited input and output, so git
// returns filename bytes verbatim. A colon-leading path is sent with a ./
// prefix, so git treats it as a pathname, and the returned spelling maps
// back to the original path. A path containing a NUL byte is not sent: git
// would read it as two operands and fail the whole call, so it stays out of
// the map and keeps its missing-path finding. Exit 1 means none is ignored (an empty map);
// any other failure gives nil, and so do no paths, without a call.
func gitIgnoredPaths(ctx context.Context, d Deps, root string, paths []string) map[string]bool {
	if len(paths) == 0 {
		return nil
	}
	var clean []string
	for _, p := range paths {
		if !strings.Contains(p, "\x00") {
			clean = append(clean, p)
		}
	}
	paths = clean
	if len(paths) == 0 {
		return nil
	}
	sent := make([]string, len(paths))
	bySent := map[string]string{}
	var input strings.Builder
	for i, p := range paths {
		sent[i] = p
		if strings.HasPrefix(p, ":") {
			sent[i] = "./" + p
		}
		bySent[sent[i]] = p
		input.WriteString(sent[i])
		input.WriteByte(0)
	}
	res, err := clirun.Run(ctx, clirun.Call{Bin: d.gitBin(), Args: []string{"-C", root, "check-ignore", "--stdin", "-z"}, Stdin: []byte(input.String()), Timeout: 30 * time.Second})
	if err != nil {
		var exit *clirun.ExitError
		if errors.As(err, &exit) && exit.Result.ExitCode == 1 {
			return map[string]bool{}
		}
		return nil
	}
	ignored := map[string]bool{}
	for _, entry := range strings.Split(string(res.Stdout), "\x00") {
		if entry == "" {
			continue
		}
		if orig, ok := bySent[entry]; ok {
			ignored[orig] = true
		} else {
			ignored[entry] = true
		}
	}
	return ignored
}

// ignoredPathsSection is the advisory brief section (S914), or nil when no
// slice has a line.
func ignoredPathsSection(findings map[string][]string) *BriefSection {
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
	b.WriteString("\nThese paths exist in the project checkout and git ignores them, so the slice's worktree, made by git worktree add, does not hold them, and no role can read them there. For each line above that a step relies on, write a Finding: line after the slice's Ready: put the facts the step needs in the slice text, or name a tracked file. This list is advisory.")
	return &BriefSection{Title: "Paths a slice worktree lacks", Body: b.String()}
}
