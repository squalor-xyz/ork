// SPDX-License-Identifier: GPL-3.0-or-later

package engine

import (
	"context"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// nodeGatedTests returns NAME (FILE) for each function in a _test.go file of
// the worktree whose body holds exec.LookPath("node"), in walk order then
// source order. The vendor, testdata, .git and .worktrees directories are
// not searched. adj 1578.
func nodeGatedTests(worktree string) []string {
	var out []string
	_ = filepath.WalkDir(worktree, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if d.IsDir() {
			switch d.Name() {
			case "vendor", "testdata", ".git", ".worktrees":
				return filepath.SkipDir
			}
			return nil
		}
		if !d.Type().IsRegular() || !strings.HasSuffix(d.Name(), "_test.go") {
			return nil
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return nil
		}
		rel, err := filepath.Rel(worktree, path)
		if err != nil {
			return nil
		}
		rel = filepath.ToSlash(rel)
		var current string
		emitted := false
		for _, line := range strings.Split(string(data), "\n") {
			if rest, ok := strings.CutPrefix(line, "func "); ok {
				name := rest
				if strings.HasPrefix(name, "(") {
					if end := strings.Index(name, ")"); end >= 0 {
						name = strings.TrimSpace(name[end+1:])
					}
				}
				if n, _, ok := strings.Cut(name, "("); ok {
					current = n
				}
				emitted = false
			}
			if current == "" || emitted {
				continue
			}
			if strings.HasPrefix(strings.TrimSpace(line), "//") {
				continue
			}
			if strings.Contains(line, "exec.LookPath(\"node\")") {
				emitted = true
				out = append(out, current+" ("+rel+")")
			}
		}
		return nil
	})
	return out
}

// nodeGatedLine says whether node is on the check PATH, naming the
// node-gated tests. It is "" when the worktree has none. The line never
// turns a round red. adj 1578.
func (e *Engine) nodeGatedLine(ctx context.Context, worktree string, check CheckFunc, timeout time.Duration) string {
	tests := nodeGatedTests(worktree)
	if len(tests) == 0 {
		return ""
	}
	list := strings.Join(tests, ", ")
	res, err := check(ctx, worktree, "command -v node", timeout)
	if err != nil {
		return "could not run: command -v node: " + err.Error()
	}
	if res.TimedOut {
		return "could not run: command -v node: timed out"
	}
	if res.OK {
		return "node is on the check PATH (" + strings.TrimSpace(res.Output) + "), so these node-gated tests do not skip for lack of node: " + list + "."
	}
	return "node is not on the check PATH, so these node-gated tests skip and are not verified: " + list + "."
}
