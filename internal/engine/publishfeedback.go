// SPDX-License-Identifier: GPL-3.0-or-later

package engine

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/squalor-xyz/ork/internal/clirun"
	"github.com/squalor-xyz/ork/internal/registry"
	"github.com/squalor-xyz/ork/internal/runrec"
)

// Publishing a staged tool feedback item (S2098, *proposed*; adj 1319, 1325). The
// step writes to a project only when the owner accepts an item. It adds the item
// in a temporary worktree of the project's upstream main, commits it and pushes
// from there, then fast-forwards the main checkout. It holds the project's
// landing slot throughout, so no landing or other publish runs meanwhile.

const (
	// publishAttempts is how many times a push may be rejected before the
	// publish gives up (the fetch and the add repeat on each attempt).
	publishAttempts = 3
	// publishGitTimeout bounds a git call that talks to the remote.
	publishGitTimeout = 2 * time.Minute
	// publishLocalTimeout bounds a local git call.
	publishLocalTimeout = 30 * time.Second
	// filingBaseBranch is the branch a filing publishes to.
	filingBaseBranch = "main"
)

// The outcomes of a publish: a new slice was filed, an open slice of the same
// tool got the item as a repeat note, or the key already named a slice with its
// spec, which is returned and nothing is written.
const (
	PublishFiled = "filed"
	PublishNoted = "noted"
	PublishHeld  = "held"
)

// PublishRequest is one item to publish. Why is the Why section of a new slice,
// and Repeat the note an open slice of the same tool gets when the item repeats it.
type PublishRequest struct {
	Key            string
	Tool           string
	Title          string
	DiscoveredFrom string
	Why            string
	Repeat         string
}

// PublishResult says what a publish did. ID is the item the key names. Committed
// says a commit was pushed. Near and Covered are the open and done items with a
// similar title that the new slice was noted with. Warning is a failed fast
// forward of the main checkout after a push: the item is published anyway.
type PublishResult struct {
	Outcome   string
	ID        string
	Committed bool
	Near      []string
	Covered   []string
	Warning   string
}

// pushRejected is a push that the upstream refused. Only it is retried.
type pushRejected struct{ err error }

func (p pushRejected) Error() string { return p.err.Error() }
func (p pushRejected) Unwrap() error { return p.err }

// publishGit runs one git call in dir. A network call gets no terminal prompt.
func publishGit(ctx context.Context, d Deps, dir string, network bool, args ...string) (string, error) {
	call := clirun.Call{Bin: d.gitBin(), Args: append([]string{"-C", dir}, args...), Timeout: publishLocalTimeout}
	if network {
		call.Env = append(os.Environ(), "GIT_TERMINAL_PROMPT=0")
		call.Timeout = publishGitTimeout
	}
	res, err := clirun.Run(ctx, call)
	return strings.TrimSpace(string(res.Stdout)), err
}

// ErrNotReady is the cause of each refusal of publishReady: the main checkout of a
// project cannot take a write until its owner settles it (S2175). The refusals keep
// their messages.
var ErrNotReady = errors.New("the main checkout cannot take a write")

// notReady is a refusal of publishReady. It shows its own message and matches
// ErrNotReady, and it keeps the error it wraps.
type notReady struct{ err error }

func (e notReady) Error() string        { return e.err.Error() }
func (e notReady) Unwrap() error        { return e.err }
func (e notReady) Is(target error) bool { return target == ErrNotReady }

// publishReady returns the reason the main checkout of p cannot take a write, or
// nil. It fetches the upstream, so the check is against what is there now.
func publishReady(ctx context.Context, d Deps, p registry.Project) error {
	if out, err := publishGit(ctx, d, p.Path, false, "status", "--porcelain"); err != nil {
		return notReady{err}
	} else if out != "" {
		return notReady{fmt.Errorf("the main checkout of %s has uncommitted changes; commit or settle them, then try again", p.Name)}
	}
	if branch, err := publishGit(ctx, d, p.Path, false, "symbolic-ref", "--short", "HEAD"); err != nil || branch != filingBaseBranch {
		return notReady{fmt.Errorf("the main checkout of %s is not on %s; check it out, then try again", p.Name, filingBaseBranch)}
	}
	if _, err := publishGit(ctx, d, p.Path, false, "rev-parse", "--abbrev-ref", "--symbolic-full-name", "@{u}"); err != nil {
		return notReady{fmt.Errorf("%s has no upstream; set one, then try again", filingBaseBranch)}
	}
	if _, err := publishGit(ctx, d, p.Path, true, "fetch"); err != nil {
		return notReady{fmt.Errorf("fetch in %s: %w", p.Name, err)}
	}
	ahead, err := publishGit(ctx, d, p.Path, false, "rev-list", "--count", "@{u}..HEAD")
	if err != nil {
		return notReady{err}
	}
	if ahead != "0" {
		return notReady{fmt.Errorf("the local %s of %s has %s commits its upstream lacks; push or reset them, then try again", filingBaseBranch, p.Name, ahead)}
	}
	return nil
}

// publishDir is the directory under stateDir that holds the temporary worktree
// of the project at path, and the Why outlines of the items written there.
func publishDir(stateDir, path string) string {
	sum := sha256.Sum256([]byte(path))
	return filepath.Join(stateDir, "publish", hex.EncodeToString(sum[:])[:12])
}

// publishOutcome is what a publish write callback reports: the publish result,
// the ids it filed, in order, and whether an existing slice was returned.
type publishOutcome struct {
	PublishResult
	IDs      []string
	Existing bool
}

// publishWriteFunc runs in the temporary worktree wt of the project's upstream
// main, with the publish directory dir. It returns the outcome and the commit
// subject. It must be safe to run again after a rejected push: each attempt
// gets a fresh worktree of the upstream, so the first attempt's writes are gone.
type publishWriteFunc func(ctx context.Context, w runrec.Writer, wt, dir string) (publishOutcome, string, error)

// PublishFeedback adds one item to project p and pushes it (S2098, *proposed*).
// It returns the reason as an error when the checkout is not ready, or when a
// push fails after publishAttempts tries; nothing is written in either case. The
// temporary worktree is removed on every path.
func PublishFeedback(ctx context.Context, d Deps, p registry.Project, stateDir string, req PublishRequest) (PublishResult, error) {
	release, err := d.landings().Acquire(ctx, p.Path)
	if err != nil {
		return PublishResult{}, err
	}
	defer release()
	res, err := publishWrite(ctx, d, p, stateDir, func(ctx context.Context, w runrec.Writer, wt, dir string) (publishOutcome, string, error) {
		r, err := addOrNote(ctx, d, w, wt, dir, req)
		return publishOutcome{PublishResult: r}, "Tool feedback: " + r.ID + " " + req.Title, err
	})
	return res.PublishResult, err
}

// publishFiling publishes through publishWrite after taking the landing slot
// without waiting: a landing or another publish holding it blocks the filing.
// An empty StateDir files nothing.
func publishFiling(ctx context.Context, d Deps, p registry.Project, write publishWriteFunc) (publishOutcome, error) {
	if d.StateDir == "" {
		return publishOutcome{}, fmt.Errorf("no state directory is configured; the filing cannot publish")
	}
	release, ok := d.landings().TryAcquire(p.Path)
	if !ok {
		return publishOutcome{}, fmt.Errorf("a landing or another publish holds %s; try again", p.Name)
	}
	defer release()
	return publishWrite(ctx, d, p, d.StateDir, write)
}

// publishWrite runs the publish step for the caller, which holds the landing
// slot: publishReady, the upstream lookups, the attempt loop with its
// publishAttempts retries, and the fast-forward of the main checkout.
func publishWrite(ctx context.Context, d Deps, p registry.Project, stateDir string, write publishWriteFunc) (publishOutcome, error) {
	if err := publishReady(ctx, d, p); err != nil {
		return publishOutcome{}, err
	}
	remote, err := publishGit(ctx, d, p.Path, false, "config", "--get", "branch."+filingBaseBranch+".remote")
	if err != nil || remote == "" {
		return publishOutcome{}, fmt.Errorf("%s has no upstream remote", filingBaseBranch)
	}
	ref, err := publishGit(ctx, d, p.Path, false, "config", "--get", "branch."+filingBaseBranch+".merge")
	if err != nil || ref == "" {
		return publishOutcome{}, fmt.Errorf("%s has no upstream branch", filingBaseBranch)
	}
	upstream, err := publishGit(ctx, d, p.Path, false, "rev-parse", "--abbrev-ref", "--symbolic-full-name", "@{u}")
	if err != nil {
		return publishOutcome{}, err
	}
	var res publishOutcome
	for attempt := 1; ; attempt++ {
		res, err = publishAttempt(ctx, d, p, stateDir, upstream, remote, ref, write)
		var rejected pushRejected
		if errors.As(err, &rejected) && attempt < publishAttempts {
			if _, ferr := publishGit(ctx, d, p.Path, true, "fetch"); ferr != nil {
				return publishOutcome{}, fmt.Errorf("fetch in %s after a rejected push: %w", p.Name, ferr)
			}
			if upstream, err = publishGit(ctx, d, p.Path, false, "rev-parse", "--abbrev-ref", "--symbolic-full-name", "@{u}"); err != nil {
				return publishOutcome{}, err
			}
			continue
		}
		if err != nil {
			return publishOutcome{}, err
		}
		break
	}
	if _, ferr := publishGit(ctx, d, p.Path, false, "merge", "--ff-only", "@{u}"); ferr != nil {
		id := res.ID
		if len(res.IDs) > 0 {
			id = strings.Join(res.IDs, ", ")
		}
		res.Warning = fmt.Sprintf("published %s in %s, but its main checkout was not fast-forwarded: %v", id, p.Name, ferr)
	}
	return res, nil
}

// publishAttempt makes one temporary worktree of upstream, runs the write
// callback in it, and commits and pushes when that changed it. A rejected
// push is a pushRejected error. The worktree is removed on every path.
func publishAttempt(ctx context.Context, d Deps, p registry.Project, stateDir, upstream, remote, ref string, write publishWriteFunc) (publishOutcome, error) {
	dir := publishDir(stateDir, p.Path)
	wt := filepath.Join(dir, "worktree")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return publishOutcome{}, err
	}
	removeWorktree(ctx, d, p.Path, wt)
	defer removeWorktree(ctx, d, p.Path, wt)
	if _, err := publishGit(ctx, d, p.Path, false, "worktree", "add", "--detach", wt, upstream); err != nil {
		return publishOutcome{}, err
	}
	w := runrec.Writer{Now: d.now, Sleep: d.Sleep, Backoff: d.Backoff}
	// The slicer runs in the project's folder of the worktree, which is the
	// repository root for a project at the root.
	prefix, err := projectPrefixWith(ctx, d.gitBin(), p.Path)
	if err != nil {
		return publishOutcome{}, err
	}
	res, subject, err := write(ctx, w, filepath.Join(wt, filepath.FromSlash(prefix)), dir)
	if err != nil {
		return publishOutcome{}, err
	}
	changed, err := publishGit(ctx, d, wt, false, "status", "--porcelain")
	if err != nil {
		return publishOutcome{}, err
	}
	if changed == "" {
		return res, nil
	}
	if _, err := publishGit(ctx, d, wt, false, "add", "-A"); err != nil {
		return publishOutcome{}, err
	}
	if _, err := publishGit(ctx, d, wt, false, "commit", "-q", "-m", subject); err != nil {
		return publishOutcome{}, err
	}
	if _, err := publishGit(ctx, d, wt, true, "push", "-q", remote, "HEAD:"+ref); err != nil {
		return publishOutcome{}, pushRejected{err: err}
	}
	res.Committed = true
	return res, nil
}

// addOrNote changes the worktree wt: a repeat of an open slice of the tool gets a
// note, and anything else is added and promoted with its Why, unless the key
// already names a slice with its spec. The near-duplicate and done notes follow a
// new slice, as filing always wrote them.
func addOrNote(ctx context.Context, d Deps, w runrec.Writer, wt, dir string, req PublishRequest) (PublishResult, error) {
	items, err := d.Slicer.ListAll(ctx, wt)
	if err != nil {
		return PublishResult{}, fmt.Errorf("slicer list: %w", err)
	}
	if id, ok := repeatedSlice(items, req.Tool, req.Key, req.Title); ok {
		if err := d.Slicer.Note(ctx, w, wt, id, req.Repeat); err != nil {
			return PublishResult{}, fmt.Errorf("slicer note: %w", err)
		}
		return PublishResult{Outcome: PublishNoted, ID: id}, nil
	}
	added, err := d.Slicer.Add(ctx, w, wt, req.Title, req.DiscoveredFrom, req.Key)
	if err != nil {
		return PublishResult{}, fmt.Errorf("slicer add: %w", err)
	}
	res := PublishResult{Outcome: PublishFiled, ID: added.ID}
	if added.Existing && added.HasSlice {
		res.Outcome = PublishHeld
		return res, nil
	}
	outline := filepath.Join(dir, req.Key+".md")
	if err := os.WriteFile(outline, []byte(req.Why), 0o600); err != nil {
		return PublishResult{}, fmt.Errorf("outline: %w", err)
	}
	defer os.Remove(outline)
	if err := d.Slicer.Promote(ctx, w, wt, added.ID, outline); err != nil {
		return PublishResult{}, fmt.Errorf("nothing was filed: the Why section failed: slicer promote: %w", err)
	}
	if added.Existing {
		return res, nil
	}
	if items, err = d.Slicer.ListAll(ctx, wt); err != nil {
		return PublishResult{}, fmt.Errorf("near duplicates: slicer list: %w", err)
	}
	res.Near = NearDuplicateTitles(req.Title, added.ID, items, nearDuplicateMin)
	if len(res.Near) > 0 {
		if err := d.Slicer.Note(ctx, w, wt, added.ID, "possible duplicate of "+strings.Join(res.Near, ", ")); err != nil {
			return PublishResult{}, fmt.Errorf("near duplicates: slicer note: %w", err)
		}
	}
	res.Covered = NearDoneTitles(req.Title, added.ID, items, nearDuplicateMin)
	if len(res.Covered) > 0 {
		if err := d.Slicer.Note(ctx, w, wt, added.ID, "possibly covered by done "+strings.Join(res.Covered, ", ")); err != nil {
			return PublishResult{}, fmt.Errorf("near duplicates: slicer note: %w", err)
		}
	}
	return res, nil
}

// removeWorktree deletes the temporary worktree wt of the checkout at repo, and
// the directory left behind. Errors are ignored: a worktree that is already gone
// is the goal.
func removeWorktree(ctx context.Context, d Deps, repo, wt string) {
	_, _ = publishGit(ctx, d, repo, false, "worktree", "remove", "--force", wt)
	_ = os.RemoveAll(wt)
	_, _ = publishGit(ctx, d, repo, false, "worktree", "prune")
}
