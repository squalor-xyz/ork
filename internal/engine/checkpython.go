// SPDX-License-Identifier: GPL-3.0-or-later

package engine

import (
	"context"
	"fmt"
	"path/filepath"
	"slices"
	"strings"

	"github.com/squalor-xyz/ork/internal/runrec"
)

// pythonRun is one Check line that runs a python3 script (S1119, adj 1246).
type pythonRun struct {
	command string // the Check line with DIR replaced by the worktree path
	script  string // the script, relative to the worktree
}

// pythonFlags are the python3 options that may come before the script. Any
// other option, such as -c, -m or -, gives no grant.
var pythonFlags = []string{"-I", "-B", "-u"}

// pythonScriptRuns returns the Check lines of raw that run a python3 script
// (S1119, adj 1246): one simple command whose first word is python3, then any
// of pythonFlags, then the script. The script must stay inside worktree. Whether
// the base commit holds it is checkPythonGrants' test.
func pythonScriptRuns(raw, worktree string) []pythonRun {
	var runs []pythonRun
	for _, entry := range sliceCheckCommands(raw) {
		command := substituteWorktreeDir(entry.command, worktree)
		if !simplePythonCommand(command) {
			continue
		}
		row := checkStage(command, worktree, worktree)
		if row.notRun != "" || len(row.env) > 0 || len(row.argv) < 2 || row.argv[0] != "python3" {
			continue
		}
		args := row.argv[1:]
		for len(args) > 0 && slices.Contains(pythonFlags, args[0]) {
			args = args[1:]
		}
		if len(args) == 0 || strings.HasPrefix(args[0], "-") {
			continue
		}
		path := args[0]
		if !filepath.IsAbs(path) {
			path = filepath.Join(worktree, path)
		}
		rel, err := filepath.Rel(worktree, filepath.Clean(path))
		if err != nil || rel == "." || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
			continue
		}
		runs = append(runs, pythonRun{command: command, script: rel})
	}
	return runs
}

// simplePythonCommand reports whether command is one simple command that the
// permission check can match exactly: no shell syntax, quote, pipe, backslash
// or comma (S1119).
func simplePythonCommand(command string) bool {
	return plainCheckSyntax(command) && !quotedCommand(command) && !strings.ContainsAny(command, "|\\,")
}

// checkPythonGrants returns perm with a `Bash(COMMAND)` entry for each python3
// Check line of rootJSON whose script the run's base commit holds as a regular
// file, for an implementer or a part (S1119, adj 1246). rootJSON is the slice of
// the main checkout, so an edit to the worktree's slice cannot widen the grant.
// A read-only permission, any other role and a slice with no such line come
// back unchanged, with no git call. The grant is not stored: it lasts for the
// run. perm.Allow is never changed in place.
func (e *Engine) checkPythonGrants(ctx context.Context, rec runrec.Record, role, rootJSON string, perm Permission) (Permission, error) {
	if perm.ReadOnly || (role != RoleImplementer && role != RolePart) {
		return perm, nil
	}
	runs := pythonScriptRuns(rootJSON, rec.Worktree)
	if len(runs) == 0 {
		return perm, nil
	}
	base, err := e.mergeBase(ctx, rec)
	if err != nil {
		return perm, err
	}
	allow := slices.Clone(perm.Allow)
	for _, run := range runs {
		entry := "Bash(" + run.command + ")"
		if slices.Contains(allow, entry) {
			continue
		}
		listed, err := e.gitRead(ctx, rec.Worktree, "ls-tree", base, "--", run.script)
		if err != nil {
			return perm, fmt.Errorf("git ls-tree: %w", err)
		}
		if regularInTree(listed, run.script) {
			allow = append(allow, entry)
		}
	}
	perm.Allow = allow
	return perm, nil
}

// regularInTree reports whether lsTree, the output of git ls-tree for one path,
// lists script as a regular file (mode 100644 or 100755), not a symlink or a
// tree.
func regularInTree(lsTree, script string) bool {
	meta, path, ok := strings.Cut(strings.TrimSpace(lsTree), "\t")
	mode, _, _ := strings.Cut(meta, " ")
	return ok && path == script && (mode == "100644" || mode == "100755")
}
