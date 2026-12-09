// SPDX-License-Identifier: GPL-3.0-or-later

package engine

import (
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// testNameToken is a Go test function name: Test, then an upper-case letter, a
// digit or an underscore, then identifier characters.
var testNameToken = regexp.MustCompile(`^Test[A-Z0-9_][A-Za-z0-9_]*$`)

// backtickedToken finds the backticked tokens of a line.
var backtickedToken = regexp.MustCompile("`([^`]*)`")

// failingTestNames is the Go test names the slice's Failing tests section gives
// (S1561, *proposed*): each backticked token whose part before a "/" is a test
// name, deduplicated, in order. A slice with no such section returns nil.
func failingTestNames(raw string) []string {
	body := sliceChecklistSections(raw)["Failing tests"]
	var names []string
	seen := make(map[string]bool)
	for _, m := range backtickedToken.FindAllStringSubmatch(body, -1) {
		name, _, _ := strings.Cut(m[1], "/")
		if !testNameToken.MatchString(name) || seen[name] {
			continue
		}
		seen[name] = true
		names = append(names, name)
	}
	return names
}

// isGoWorktree says the worktree root holds a go.mod file (S1561, *proposed*).
func isGoWorktree(worktree string) bool {
	info, err := os.Stat(filepath.Join(worktree, "go.mod"))
	return err == nil && info.Mode().IsRegular()
}

// missingNamedTests is the names that no _test.go file of the worktree declares
// as a line `func NAME(` (S1561, *proposed*), in input order. A worktree without
// a go.mod file and an empty names list give nil. The directories vendor,
// testdata, .git and .worktrees are not searched.
func missingNamedTests(worktree string, names []string) []string {
	if len(names) == 0 {
		return nil
	}
	if !isGoWorktree(worktree) {
		return nil
	}
	found := make(map[string]bool)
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
		if !strings.HasSuffix(d.Name(), "_test.go") {
			return nil
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return nil
		}
		for _, line := range strings.Split(string(data), "\n") {
			rest, ok := strings.CutPrefix(line, "func ")
			if !ok {
				continue
			}
			if name, _, ok := strings.Cut(rest, "("); ok {
				found[name] = true
			}
		}
		return nil
	})
	var missing []string
	for _, name := range names {
		if !found[name] {
			missing = append(missing, name)
		}
	}
	return missing
}
