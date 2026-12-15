// SPDX-License-Identifier: GPL-3.0-or-later

package engine

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

// ToolsPathEnv returns env with ROOT/.tools/node/bin put first on PATH when that
// directory exists (S1829). scripts/install-node.sh fills it. Without the
// directory, env is returned unchanged. A nil env starts from os.Environ when the
// directory exists. env is never modified. The last PATH entry is the one exec
// uses, so that one is changed; with no PATH entry, one is added.
func ToolsPathEnv(root string, env []string) []string {
	if root == "" {
		return env
	}
	dir := filepath.Join(root, ".tools", "node", "bin")
	if info, err := os.Stat(dir); err != nil || !info.IsDir() {
		return env
	}
	if env == nil {
		env = os.Environ()
	}
	out := slices.Clone(env)
	for i := len(out) - 1; i >= 0; i-- {
		if value, ok := strings.CutPrefix(out[i], "PATH="); ok {
			if value == "" {
				out[i] = "PATH=" + dir
			} else {
				out[i] = "PATH=" + dir + string(os.PathListSeparator) + value
			}
			return out
		}
	}
	return append(out, "PATH="+dir)
}

// checkFuncFor is the round check's command runner: RunCheck, with the
// environment ToolsPathEnv gives for root (S1829).
func checkFuncFor(root string) CheckFunc {
	env := ToolsPathEnv(root, nil)
	return func(ctx context.Context, dir, command string, timeout time.Duration) (CheckOutput, error) {
		return runCheckEnv(ctx, dir, command, timeout, env)
	}
}

// checkRowEnv is the environment of a slice check row (S1829): ToolsPathEnv of
// the process environment, then the row's own variables, so a PATH= the row sets
// still wins.
func checkRowEnv(root string, rowEnv []string) []string {
	return append(ToolsPathEnv(root, os.Environ()), rowEnv...)
}
