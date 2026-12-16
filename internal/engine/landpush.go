// SPDX-License-Identifier: GPL-3.0-or-later

package engine

import (
	"context"
	"strings"
)

// landingCheck is the check of the main checkout that land runs before it
// merges. With commit false it only reads the checkout; reason is the pause to
// take, when there is one (S254).
type landingCheck func(commit bool) (committed bool, reason string, err error)

// upstreamAfterRejectedPush is the first step after the landing's push was
// refused (S1989). It fetches origin and reads the upstream of the main
// checkout's branch. ok is false when the refusal cannot be recovered: the fetch
// failed, the branch has no upstream, or the upstream is already on the base
// (so origin did not move and the refusal has another cause). It does not
// parse git's stderr.
func (e *Engine) upstreamAfterRejectedPush(ctx context.Context, P, base string) (upstream string, ok bool) {
	if _, err := e.gitWrite(ctx, P, "fetch"); err != nil {
		return "", false
	}
	out, err := e.gitRead(ctx, P, "rev-parse", "--abbrev-ref", "--symbolic-full-name", "@{u}")
	if err != nil {
		return "", false
	}
	upstream = strings.TrimSpace(out)
	if upstream == "" {
		return "", false
	}
	onBase, err := e.isAncestor(ctx, P, upstream, base)
	if err != nil || onBase {
		return "", false
	}
	return upstream, true
}

// landRejectedPushAgain is the recovery of a landing whose push origin refused
// because its base moved (S1989). The slice has merged, committed and been
// fast-forwarded onto the local base; the upstream is not in it yet. It:
//
//   - brings the local base into the slice branch, unless a merge is open;
//   - merges the upstream into the slice branch, renders and re-checks it, as
//     a moved base is merged (mergeBaseIn);
//   - checks the main checkout for overlap, runs the contract probe and
//     fast-forwards the base branch;
//   - pushes again.
//
// It runs once per landing attempt (adj 601). A merge conflict, a red re-check
// and any other failed step pause the run; ork retry starts another attempt. A
// red re-check after the upstream merge does not start a fix round (landBlocked).
// landed is true when the push went through; otherwise the run is paused, or
// err is the result to return.
func (e *Engine) landRejectedPushAgain(ctx context.Context, base, upstream string, check landingCheck, pauseWith func(string) error) (landed bool, err error) {
	rec := e.run.Snapshot()
	P, W, B := e.proj.Path, rec.Worktree, rec.Branch
	if !e.mergeInProgress(ctx, W) {
		headInBase, err := e.isAncestor(ctx, W, "HEAD", base)
		if err != nil {
			return false, pauseWith("git merge-base: " + err.Error())
		}
		if headInBase {
			if _, err := e.gitWrite(ctx, W, "merge", "--ff-only", base); err != nil {
				return false, pauseWith(oneLine("git merge --ff-only " + base + ": " + errText(err)))
			}
		} else {
			// A slice branch that already holds the base (a retry after a red
			// re-check of origin's merge) has nothing to merge in from main. Calling
			// mergeBaseIn for it would re-check the tree and name main, not origin.
			baseInHead, err := e.isAncestor(ctx, W, base, "HEAD")
			if err != nil {
				return false, pauseWith("git merge-base: " + err.Error())
			}
			if !baseInHead {
				if proceed, err := e.mergeBaseIn(ctx, e.run.Snapshot(), base); !proceed {
					return false, err
				}
			}
		}
	}
	if proceed, err := e.mergeBaseIn(ctx, e.run.Snapshot(), upstream); !proceed {
		return false, err
	}
	_, reason, err := check(false)
	if err != nil {
		return false, err
	}
	if reason != "" {
		return false, pauseWith(reason)
	}
	if reason := e.probeContract(ctx, W); reason != "" {
		return false, pauseWith(reason)
	}
	if _, err := e.gitWrite(ctx, P, "merge", "--ff-only", B); err != nil {
		return false, pauseWith(oneLine("git merge --ff-only " + B + ": " + errText(err)))
	}
	if _, err := e.gitWrite(ctx, P, "push"); err != nil {
		return false, pauseWith("git push: " + err.Error())
	}
	return true, nil
}
