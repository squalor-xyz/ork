// SPDX-License-Identifier: GPL-3.0-or-later

package engine

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/squalor-xyz/ork/internal/clirun"
)

// MatrixSyncSubject is the subject of the commit a role matrix sync makes
// (S2210, adj 1455).
const MatrixSyncSubject = "Sync the role matrix from ork"

// MatrixCheckoutReason says why the checkout at P cannot take a role matrix write
// now, or "" when it can: it must be on base, with no merge in progress (S2210).
// git is the runner the caller uses (PlainGit for the daemon).
func MatrixCheckoutReason(ctx context.Context, git GitFunc, P, base string) (string, error) {
	res, err := git(ctx, P, "symbolic-ref", "--short", "HEAD")
	if err != nil {
		var exit *clirun.ExitError
		if errors.As(err, &exit) && exit.Result.ExitCode == 1 {
			return "the checkout is not on a branch, not the base branch " + base, nil
		}
		return "", fmt.Errorf("git symbolic-ref: %w", err)
	}
	if branch := strings.TrimSpace(string(res.Stdout)); branch != base {
		return "the checkout is on " + branch + ", not the base branch " + base, nil
	}
	_, err = git(ctx, P, "rev-parse", "-q", "--verify", "MERGE_HEAD")
	if err == nil {
		return "a merge is in progress", nil
	}
	var exit *clirun.ExitError
	if !errors.As(err, &exit) || exit.Result.ExitCode != 1 {
		return "", fmt.Errorf("git rev-parse: %w", err)
	}
	return "", nil
}

// ChangedPaths lists the paths of the checkout at P with uncommitted changes,
// untracked files included, relative to P (S2210). A path outside P is left out.
func ChangedPaths(ctx context.Context, git GitFunc, P string) ([]string, error) {
	res, err := git(ctx, P, "rev-parse", "--show-prefix")
	if err != nil {
		return nil, fmt.Errorf("git rev-parse: %w", err)
	}
	prefix := strings.TrimSpace(string(res.Stdout))
	res, err = git(ctx, P, "status", "--porcelain=v1", "-z", "--untracked-files=all")
	if err != nil {
		return nil, fmt.Errorf("git status: %w", err)
	}
	var out []string
	for _, name := range parsePorcelainZ(string(res.Stdout)) {
		if rel, ok := strings.CutPrefix(name, prefix); ok {
			out = append(out, rel)
		}
	}
	return out, nil
}

// CommitMatrixPaths commits the project-relative paths by name with subject. It
// leaves every other change, staged or not, as it is (S2210).
func CommitMatrixPaths(ctx context.Context, git GitFunc, P string, paths []string, subject string) error {
	if reason := commitLiteralPaths(ctx, git, P, paths, subject); reason != "" {
		return errors.New(reason)
	}
	return nil
}
