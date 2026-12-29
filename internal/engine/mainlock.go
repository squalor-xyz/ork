// SPDX-License-Identifier: GPL-3.0-or-later

package engine

import (
	"context"
	"path/filepath"
	"strings"
)

func (e *Engine) mainLockPath(ctx context.Context) (string, error) {
	out, err := e.gitRead(ctx, e.proj.Path, "rev-parse", "--git-common-dir")
	if err != nil {
		return "", err
	}
	dir := strings.TrimSpace(out)
	if !filepath.IsAbs(dir) {
		dir = filepath.Join(e.proj.Path, dir)
	}
	return filepath.Join(dir, "ork-main.lock"), nil
}

func (e *Engine) lockMain(ctx context.Context) (func(), error) {
	path, err := e.mainLockPath(ctx)
	if err != nil {
		return nil, err
	}
	return lockMainFile(ctx, path)
}

// TryLockMainCheckout takes the main lock of the checkout at P without waiting
// (S2210): the same file the landings take. ok is false when another holds it.
// git runs the rev-parse that finds the lock file.
func TryLockMainCheckout(ctx context.Context, git GitFunc, P string) (release func(), ok bool, err error) {
	res, err := git(ctx, P, "rev-parse", "--git-common-dir")
	if err != nil {
		return nil, false, err
	}
	dir := strings.TrimSpace(string(res.Stdout))
	if !filepath.IsAbs(dir) {
		dir = filepath.Join(P, dir)
	}
	return tryLockMainFile(filepath.Join(dir, "ork-main.lock"))
}
