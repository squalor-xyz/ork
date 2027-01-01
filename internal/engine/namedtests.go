// SPDX-License-Identifier: GPL-3.0-or-later

package engine

import (
	"context"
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
// name, deduplicated, in order. A token followed only by spaces or tabs and
// then exactly "(example)" is example data and is skipped before it is marked
// seen, so a later unmarked occurrence still counts (adj 1610). A slice with
// no such section returns nil.
func failingTestNames(raw string) []string {
	body := sliceChecklistSections(raw)["Failing tests"]
	var names []string
	seen := make(map[string]bool)
	for _, m := range backtickedToken.FindAllStringSubmatchIndex(body, -1) {
		if strings.HasPrefix(strings.TrimLeft(body[m[1]:], " \t"), "(example)") {
			continue
		}
		name, _, _ := strings.Cut(body[m[2]:m[3]], "/")
		if !testNameToken.MatchString(name) || seen[name] {
			continue
		}
		seen[name] = true
		names = append(names, name)
	}
	return names
}

// missingNamedTestLine matches the log line the round check writes for a named
// test that no _test.go file declares (S1561); the first group is the name.
var missingNamedTestLine = regexp.MustCompile(`^Failing tests names (\S+), which no _test.go file in the worktree declares\.$`)

// dropStaleNamedTestLines removes from a checks log the missing-test lines whose
// name the slice's current Failing tests section no longer names (S1687), and
// says how many it removed. Other lines stay: only a new check run can refresh
// them. A slice that cannot be read leaves the log as it is.
func (e *Engine) dropStaleNamedTestLines(ctx context.Context, log string) (string, int) {
	if !strings.Contains(log, "Failing tests names ") {
		return log, 0
	}
	rec := e.run.Snapshot()
	root, err := e.slicerRoot(ctx, rec)
	if err != nil {
		return log, 0
	}
	raw, err := e.d.Slicer.ShowRaw(ctx, root, rec.Item)
	if err != nil {
		return log, 0
	}
	current := make(map[string]bool)
	for _, name := range failingTestNames(string(raw)) {
		current[name] = true
	}
	var kept []string
	dropped := 0
	for _, line := range strings.Split(log, "\n") {
		if m := missingNamedTestLine.FindStringSubmatch(line); m != nil && !current[m[1]] {
			dropped++
			continue
		}
		kept = append(kept, line)
	}
	if dropped == 0 {
		return log, 0
	}
	return strings.Join(kept, "\n"), dropped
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
