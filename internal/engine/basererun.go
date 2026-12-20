// SPDX-License-Identifier: GPL-3.0-or-later

package engine

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/squalor-xyz/ork/internal/runrec"
)

// S865 (adj 878): a round check that stays red on plain test failures, after
// the S239 rerun and the S701 alone run, runs the failing tests whose test file
// is outside the slice Files list once more, alone, in a detached checkout of
// the merge base. The reviewer and the gate then learn which tests the base
// already failed. The base run is advisory: anything that cannot be set up or
// read records nothing and never pauses the run.

// modulePath reads the module path from dir/go.mod: the value of its first
// `module` line, trimmed and unquoted. ok is false without a go.mod or a
// module line.
func modulePath(dir string) (string, bool) {
	b, err := os.ReadFile(filepath.Join(dir, "go.mod"))
	if err != nil {
		return "", false
	}
	for _, line := range strings.Split(string(b), "\n") {
		rest, found := strings.CutPrefix(strings.TrimSpace(line), "module ")
		if !found {
			continue
		}
		mod := strings.Trim(strings.TrimSpace(rest), "\"`")
		return mod, mod != ""
	}
	return "", false
}

// testFileOf is the base name of the _test.go file in pkgDir that declares the
// test name: the first file, in name order, with a line that starts with
// `func NAME(`. ok is false when no test file declares it.
func testFileOf(pkgDir, name string) (string, bool) {
	entries, err := os.ReadDir(pkgDir)
	if err != nil {
		return "", false
	}
	decl := "func " + name + "("
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), "_test.go") {
			continue
		}
		b, err := os.ReadFile(filepath.Join(pkgDir, entry.Name()))
		if err != nil {
			continue
		}
		for _, line := range strings.Split(string(b), "\n") {
			if strings.HasPrefix(line, decl) {
				return entry.Name(), true
			}
		}
	}
	return "", false
}

// baseRerun runs once on the merge base each failing test of output whose test
// file is outside the slice Files list. dir is the check directory, cmd the
// project command, output its last red run. red names, as NAME in PKG, each
// test that failed on the base; commit is the merge base and logName the base
// run's log in the run directory, both set whenever a base run happened. Every
// failure to set up or read the base run returns what is known so far.
func (e *Engine) baseRerun(ctx context.Context, rec runrec.Record, check CheckFunc, dir, cmd string, timeout time.Duration, output string) (red []string, commit, logName string) {
	pkgs, ok := failedTestsByPackage(output)
	if !ok {
		return nil, "", ""
	}
	mod, ok := modulePath(dir)
	if !ok {
		return nil, "", ""
	}
	root, err := e.slicerRoot(ctx, rec)
	if err != nil {
		return nil, "", ""
	}
	raw, err := e.d.Slicer.ShowRaw(ctx, root, rec.Item)
	if err != nil {
		return nil, "", ""
	}
	var files []string
	for path := range checkFilesPaths(sliceChecklistSections(string(raw))["Files"]) {
		files = append(files, filepath.ToSlash(path))
	}
	type baseCommand struct {
		command, pkg string
		tests        []string
	}
	var commands []baseCommand
	for _, p := range pkgs {
		var pkgDir string
		switch {
		case p.Package == mod:
			pkgDir = dir
		case strings.HasPrefix(p.Package, mod+"/"):
			pkgDir = filepath.Join(dir, filepath.FromSlash(strings.TrimPrefix(p.Package, mod+"/")))
		default:
			continue
		}
		var kept []string
		for _, name := range p.Tests {
			file, ok := testFileOf(pkgDir, name)
			if !ok {
				continue
			}
			rel, err := filepath.Rel(rec.Worktree, filepath.Join(pkgDir, file))
			if err != nil {
				continue
			}
			if !touchesPaths(files, []string{filepath.ToSlash(rel)}) {
				kept = append(kept, name)
			}
		}
		if command, ok := focusedCommand(cmd, p.Package, kept); ok {
			commands = append(commands, baseCommand{command: command, pkg: p.Package, tests: kept})
		}
	}
	if len(commands) == 0 {
		return nil, "", ""
	}
	mergeBase, _, err := e.branchChange(ctx, rec)
	if err != nil || mergeBase == "" {
		return nil, "", ""
	}
	rel, err := filepath.Rel(rec.Worktree, dir)
	if err != nil {
		return nil, "", ""
	}
	baseDir := filepath.Join(e.run.Dir(), "tmp", fmt.Sprintf("base-rerun-%d", rec.Round))
	_ = os.RemoveAll(baseDir)
	if _, err := e.gitWrite(ctx, rec.Worktree, "worktree", "add", "--detach", baseDir, mergeBase); err != nil {
		return nil, "", ""
	}
	defer func() { _, _ = e.gitWrite(ctx, rec.Worktree, "worktree", "remove", "--force", baseDir) }()
	runDir := filepath.Join(baseDir, rel)
	var log strings.Builder
	write := func() string {
		name := fmt.Sprintf("base-rerun-%d.log", rec.Round)
		path := filepath.Join(e.run.Dir(), name)
		if err := os.WriteFile(path, []byte(log.String()), 0o600); err != nil {
			return ""
		}
		if err := os.Chmod(path, 0o600); err != nil {
			return ""
		}
		return name
	}
	for _, c := range commands {
		if ctx.Err() != nil {
			break
		}
		res, err := check(ctx, runDir, c.command, timeout)
		if err != nil {
			break
		}
		fmt.Fprintf(&log, "$ %s (on the merge base %s)\n%s\n", c.command, mergeBase, checkLogOutput(res.Output))
		if res.OK {
			continue
		}
		failed, ok := failedTestsByPackage(res.Output)
		if !ok {
			continue
		}
		for _, f := range failed {
			for _, name := range f.Tests {
				if f.Package == c.pkg && slices.Contains(c.tests, name) {
					red = append(red, name+" in "+f.Package)
				}
			}
		}
	}
	logName = write()
	if logName == "" {
		return nil, "", ""
	}
	return red, mergeBase, logName
}

// baseRedIntro opens the Base already red section of the reviewer and gate
// briefs (S865, adj 878).
const baseRedIntro = "These tests failed in an earlier round check of this run. Their test files are outside the slice Files list, and ork ran them alone on the merge base, where they failed too. The latest round check passes. A change outside Files that makes them pass repairs a base that was already red (S865, adj 878): judge it on its merits, not as scope creep."

// baseRedSection is the Base already red section: nil unless the latest round
// check (not a slice row) passed and an earlier row recorded base_red. Each
// test is listed once, with the first row that named it.
func baseRedSection(checks []runrec.CheckRecord) *BriefSection {
	latest := -1
	for i := len(checks) - 1; i >= 0; i-- {
		if !checks[i].Slice {
			latest = i
			break
		}
	}
	if latest < 0 || !checks[latest].OK {
		return nil
	}
	var b strings.Builder
	seen := map[string]bool{}
	for _, c := range checks {
		for _, test := range c.BaseRed {
			if seen[test] {
				continue
			}
			seen[test] = true
			short := c.BaseCommit
			if len(short) > 9 {
				short = short[:9]
			}
			fmt.Fprintf(&b, "\n- %s: round %d, merge base %s, log %s", test, c.Round, short, c.BaseLog)
		}
	}
	if len(seen) == 0 {
		return nil
	}
	return &BriefSection{Title: "Base already red", Body: baseRedIntro + "\n" + b.String()}
}
