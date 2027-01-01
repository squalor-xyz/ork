// SPDX-License-Identifier: GPL-3.0-or-later

package engine

import (
	"path/filepath"
	"slices"
	"strconv"
	"strings"
)

// uncommittedPaths lists the paths of `git status --porcelain` output, in
// status order (S1031, S1072). A line shorter than 4 bytes is skipped; for a
// rename or copy, the path after ` -> ` is kept. It is nil when there are none.
func uncommittedPaths(status string) []string {
	var paths []string
	for _, line := range strings.Split(status, "\n") {
		if len(line) < 4 {
			continue
		}
		path := line[3:]
		if _, after, ok := strings.Cut(path, " -> "); ok {
			path = after
		}
		paths = append(paths, unquoteGitPath(path))
	}
	return paths
}

// unquoteGitPath decodes a C-style quoted Git path (e.g. one with a non-ASCII
// byte, quoted by `git status --porcelain`); unquoted paths pass through.
func unquoteGitPath(p string) string {
	if len(p) >= 2 && p[0] == '"' && p[len(p)-1] == '"' {
		if decoded, err := strconv.Unquote(p); err == nil {
			return decoded
		}
	}
	return p
}

// projectDirtyPaths rebases DirtyPaths, which git names from the repository
// root, onto the project folder: when briefProjectDir(in) is below
// in.Worktree it keeps only paths under that folder and strips its slash-form
// prefix; at the root it returns the list unchanged (S1802).
func projectDirtyPaths(in BriefInput) []string {
	proj := briefProjectDir(in)
	if proj == "" || proj == in.Worktree {
		return in.DirtyPaths
	}
	rel, err := filepath.Rel(in.Worktree, proj)
	if err != nil || !filepath.IsLocal(rel) || rel == "." {
		return in.DirtyPaths
	}
	prefix := filepath.ToSlash(rel) + "/"
	var kept []string
	for _, p := range in.DirtyPaths {
		// DirtyPaths already come decoded from uncommittedPaths; decoding
		// again would strip quotes that are part of the path itself.
		// DirtyPaths already come decoded from uncommittedPaths; decoding
		// again would strip quotes that are part of the path itself.
		if rest, ok := strings.CutPrefix(p, prefix); ok {
			kept = append(kept, rest)
		}
	}
	return kept
}

// filesDirtyNote is the Files resolution paragraph that names each Files path
// with uncommitted changes in the worktree (S1031, S1072). Files resolution
// reads the worktree, so an earlier attempt's own edits can make a range look
// moved. The paths keep Files order, each once. It is "" when no Files path is
// in dirty.
func filesDirtyNote(filesBody string, dirty []string) string {
	var kept []string
	for _, line := range strings.Split(filesBody, "\n") {
		m := filesLine.FindStringSubmatch(line)
		if m == nil {
			continue
		}
		path := lineAnchor.ReplaceAllString(m[1], "")
		if slices.Contains(dirty, path) && !slices.Contains(kept, path) {
			kept = append(kept, path)
		}
	}
	if len(kept) == 0 {
		return ""
	}
	quoted := make([]string, len(kept))
	for i, p := range kept {
		quoted[i] = "`" + p + "`"
	}
	return "Uncommitted changes: " + strings.Join(quoted, ", ") + " have edits in this worktree that are not committed, from an earlier attempt or session. Files resolution above reads the changed files, so a range it shows as moved may have moved because of those edits, not because the spec is stale. The spec's anchors count lines in the committed file; do not re-anchor to a range your own diff shifted."
}

// filesLineCountNote is the Files resolution paragraph that names each Files
// path that is neither Go nor Markdown (S1136). Files resolution reads symbols
// only in .go and .md files, so such a path gets a line count and no symbol
// range. The paths keep Files order, each once. It is "" when there are none.
func filesLineCountNote(filesBody string) string {
	var kept []string
	for _, line := range strings.Split(filesBody, "\n") {
		m := filesLine.FindStringSubmatch(line)
		if m == nil {
			continue
		}
		path := lineAnchor.ReplaceAllString(m[1], "")
		if ext := filepath.Ext(path); ext == ".go" || ext == ".md" {
			continue
		}
		if !slices.Contains(kept, path) {
			kept = append(kept, path)
		}
	}
	if len(kept) == 0 {
		return ""
	}
	quoted := make([]string, len(kept))
	for i, p := range kept {
		quoted[i] = "`" + p + "`"
	}
	return "Line counts only: " + strings.Join(quoted, ", ") + " are not Go or Markdown, so Files resolution gives no symbol ranges for them. Re-find a cited symbol with `ork api outline PATH --match NAME` or `rg -n NAME PATH`, not by line number."
}
