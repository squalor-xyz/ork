// SPDX-License-Identifier: GPL-3.0-or-later

package engine

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/squalor-xyz/ork/internal/runrec"
)

// The check on the main checkout before a landing merges (*proposed*, S254).
// git refuses a fast-forward only when an uncommitted path in the main
// checkout is one the fast-forward writes, so that is the set the landing
// looks at: the paths that are dirty there and that the slice branch changes.
// dirtyOverlap computes it for committed branches. S217's approval-time check
// reuses the status parser and tracking rules, including uncommitted slice work.

// dirtyOverlap returns the sorted, unique paths that are dirty in the checkout
// at dir (tracked changes, staged changes, untracked files, both sides of a
// rename) and that the branch changes since it left base (`git diff
// base...branch`, with --no-relative so the owner's diff.relative setting
// cannot change what it reports). Paths are as git reports them: relative to the repository
// root, which is not dir when the project is a subdirectory of its repository.
// An error carries the failing git command as its prefix ("git status: ",
// "git diff: "). A clean checkout costs one git call.
func (e *Engine) dirtyOverlap(ctx context.Context, dir, base, branch string) ([]string, error) {
	dirty, err := e.changedPaths(ctx, dir)
	if err != nil {
		return nil, fmt.Errorf("git status: %w", err)
	}
	if len(dirty) == 0 {
		return nil, nil
	}
	out, err := e.gitRead(ctx, dir, "diff", "--name-only", "-z", "--no-renames", "--no-relative", base+"..."+branch)
	if err != nil {
		return nil, fmt.Errorf("git diff: %w", err)
	}
	changed := map[string]bool{}
	for _, p := range strings.Split(out, "\x00") {
		if p != "" {
			changed[p] = true
		}
	}
	var overlap []string
	seen := map[string]bool{}
	for _, p := range dirty {
		if changed[p] && !seen[p] {
			seen[p] = true
			overlap = append(overlap, p)
		}
	}
	sort.Strings(overlap)
	return overlap, nil
}

// nameList is up to maxConflictNames names, then "+N more". Names are the
// owner's bytes: a reason that contains them goes through runrec.PlainText
// (control characters and terminal escape sequences dropped) before it is
// drawn.
func nameList(files []string) string {
	names := files
	more := ""
	if len(names) > maxConflictNames {
		more = fmt.Sprintf(" +%d more", len(names)-maxConflictNames)
		names = names[:maxConflictNames]
	}
	return strings.Join(names, ", ") + more
}

// landingStoppedPrefix starts the two reasons that stop a landing on
// uncommitted files in the main checkout; the landing records them as
// stray-tracking friction (S727).
const landingStoppedPrefix = "landing stopped: "

// dirtyReason is the one line a landing pauses with when the main checkout
// holds uncommitted changes to files the slice changes.
func dirtyReason(dir string, files []string) string {
	return oneLine(runrec.PlainText(landingStoppedPrefix + "uncommitted changes in " + dir + " to files the slice changes: " + nameList(files) + "; commit or stash them"))
}

// trackingPath reports whether rel (relative to the project) is one of the files slicer writes for items, notes, the log, the
// index and the render: the project's .slicer folder without its two
// configuration files. A matrix or config edit can be a deliberate uncommitted
// owner edit, so those two are never ork's to commit (owner decision
// 2026-11-03, Q2).
func trackingPath(rel string) bool {
	return strings.HasPrefix(rel, ".slicer/") && rel != ".slicer/config.json" && rel != ".slicer/relay-roles.json"
}

// otherItemTrackingPath identifies another item's slice JSON or render.
// Shared tracking files keep the landing commit's existing rule (adj 483).
func otherItemTrackingPath(rel, item string) bool {
	for _, location := range []struct{ dir, ext string }{
		{".slicer/slices/", ".json"},
		{".slicer/slices/done/", ".json"},
		{".slicer/render/slices/", ".md"},
	} {
		name, ok := strings.CutPrefix(rel, location.dir)
		if ok && !strings.Contains(name, "/") && strings.HasSuffix(name, location.ext) {
			return strings.TrimSuffix(name, location.ext) != item
		}
	}
	return false
}

// splitTracking sorts paths as git reports them (relative to the repository
// root) into the project's tracking files, returned relative to the project
// directory, and everything else, returned as given. prefix is the project's
// folder in the repository (`git rev-parse --show-prefix`: empty at the root,
// otherwise ending in a slash). A sibling project's .slicer is in "other".
func splitTracking(prefix string, files []string) (tracking, other []string) {
	for _, f := range files {
		if rel, ok := strings.CutPrefix(f, prefix); ok && trackingPath(rel) {
			tracking = append(tracking, rel)
		} else {
			other = append(other, f)
		}
	}
	return tracking, other
}

// sliceFileItem returns the item id of a slice file (active, done or retired)
// or a slice render, or "" for any other path (S543).
func sliceFileItem(rel string) string {
	for _, location := range []struct{ dir, ext string }{
		{".slicer/slices/", ".json"},
		{".slicer/slices/done/", ".json"},
		{".slicer/slices/retired/", ".json"},
		{".slicer/render/slices/", ".md"},
	} {
		name, ok := strings.CutPrefix(rel, location.dir)
		if ok && !strings.Contains(name, "/") && strings.HasSuffix(name, location.ext) {
			return strings.TrimSuffix(name, location.ext)
		}
	}
	return ""
}

// movedItems returns the items whose slice file moved between the active
// folder and done/ or retired/: the active file and the file in done/ or
// retired/ are both dirty (one deleted, one new). An edit in place of a done
// or retired file dirties only one of them and is not a move. The index change
// that goes with a move is committed, so each moved item's slice files and
// render go with it and the commit leaves the tree consistent (S543).
func movedItems(tracking []string) map[string]bool {
	active := map[string]bool{}
	for _, rel := range tracking {
		if name, ok := strings.CutPrefix(rel, ".slicer/slices/"); ok && !strings.Contains(name, "/") && strings.HasSuffix(name, ".json") {
			active[strings.TrimSuffix(name, ".json")] = true
		}
	}
	moved := map[string]bool{}
	for _, rel := range tracking {
		if strings.HasPrefix(rel, ".slicer/slices/done/") || strings.HasPrefix(rel, ".slicer/slices/retired/") {
			if id := sliceFileItem(rel); active[id] {
				moved[id] = true
			}
		}
	}
	return moved
}

// movedFiles returns, in input order, each path in tracking that belongs to a
// moved item (movedItems): its slice files and its render. The start commit
// (S543) and the landing tracking commit (S911) add them with the index.
func movedFiles(tracking []string) []string {
	moved := movedItems(tracking)
	var files []string
	for _, rel := range tracking {
		if moved[sliceFileItem(rel)] {
			files = append(files, rel)
		}
	}
	return files
}

// launchTracking serializes the run-start commit with repository landings.
// An outside writer moving HEAD earns one retry; other failures pause at once.
func (e *Engine) launchTracking(ctx context.Context, item string) (string, error) {
	release, err := e.lockMain(ctx)
	if err != nil {
		if ctx.Err() != nil {
			return "", ctx.Err()
		}
		return oneLine("git rev-parse --git-common-dir: " + err.Error()), nil
	}
	defer release()
	before, err := e.gitRead(ctx, e.proj.Path, "rev-parse", "HEAD")
	if err != nil {
		return oneLine("git rev-parse HEAD: " + err.Error()), nil
	}
	reason := e.commitLaunchTracking(ctx, item)
	if reason != "" {
		after, err := e.gitRead(ctx, e.proj.Path, "rev-parse", "HEAD")
		if err == nil && after != before {
			reason = e.commitLaunchTracking(ctx, item)
		}
	}
	return reason, nil
}

// commitLaunchTracking carries this item's tracking edits into a new worktree.
// When it commits the index it also commits each moved item's slice-file move
// and render, so the worktree has no index status without its file (S543).
func (e *Engine) commitLaunchTracking(ctx context.Context, item string) string {
	P := e.proj.Path
	files, err := e.changedPaths(ctx, P)
	if err != nil {
		return oneLine("git status: " + err.Error())
	}
	if len(files) == 0 {
		return ""
	}
	out, err := e.gitRead(ctx, P, "rev-parse", "--show-prefix")
	if err != nil {
		return oneLine("git rev-parse: " + err.Error())
	}
	tracking, _ := splitTracking(strings.TrimSpace(out), files)
	own, err := itemTrackingFiles(ctx, e.d, e.gitRead, P, item, tracking)
	if err != nil {
		return oneLine(err.Error())
	}
	if len(own) == 0 {
		return ""
	}
	return e.commitTracking(ctx, P, own, "Tracking edits on main before starting "+item)
}

// gitReader runs `git -C dir ARGV...` as a read and returns what it printed.
// Engine.gitRead and a PlainGit call both have this shape.
type gitReader func(ctx context.Context, dir string, argv ...string) (string, error)

// itemTrackingFiles selects the files of an item's tracking commit from tracking,
// the changed paths that splitTracking gives relative to the project: the item's
// slice JSON and render, and .slicer/index.json. When the index is selected it
// also takes the listed untracked slice files and the moved items' files, so the
// committed index does not refer to files left only in the checkout (S543). No
// other item's files are taken (adj 483).
func itemTrackingFiles(ctx context.Context, d Deps, read gitReader, P, item string, tracking []string) ([]string, error) {
	listed, err := listedUntrackedSlices(ctx, d, read, P, tracking)
	if err != nil {
		return nil, err
	}
	include := map[string]bool{}
	for _, rel := range listed {
		include[rel] = true
	}
	for _, rel := range tracking {
		if rel == ".slicer/index.json" {
			for _, m := range movedFiles(tracking) {
				include[m] = true
			}
		}
	}
	var own []string
	for _, rel := range tracking {
		if include[rel] || rel == ".slicer/index.json" || rel == ".slicer/slices/"+item+".json" || rel == ".slicer/render/slices/"+item+".md" {
			own = append(own, rel)
		}
	}
	return own, nil
}

// CommitItemTracking commits one item's tracking files on the checkout at P, by
// literal path: its slice JSON and render, and the index with the files it takes
// along (itemTrackingFiles). Every other change stays where it is, staged or not,
// and no other item's edit is taken (adj 483). With nothing to commit it returns
// no error. It has no run to log on, so it takes no main-write lock.
func CommitItemTracking(ctx context.Context, d Deps, P, item, msg string) error {
	git := PlainGit(d)
	read := func(ctx context.Context, dir string, argv ...string) (string, error) {
		res, err := git(ctx, dir, argv...)
		return string(res.Stdout), err
	}
	out, err := read(ctx, P, "status", "--porcelain=v1", "-z", "--untracked-files=all")
	if err != nil {
		return fmt.Errorf("git status: %w", err)
	}
	files := parsePorcelainZ(out)
	if len(files) == 0 {
		return nil
	}
	prefix, err := read(ctx, P, "rev-parse", "--show-prefix")
	if err != nil {
		return fmt.Errorf("git rev-parse: %w", err)
	}
	tracking, _ := splitTracking(strings.TrimSpace(prefix), files)
	own, err := itemTrackingFiles(ctx, d, read, P, item, tracking)
	if err != nil {
		return err
	}
	if len(own) == 0 {
		return nil
	}
	if reason := commitLiteralPaths(ctx, git, P, own, msg); reason != "" {
		return errors.New(reason)
	}
	return nil
}

// listedUntrackedSlices returns the untracked slice files and renders that
// slicer lists, only when tracking includes the index that refers to them.
func listedUntrackedSlices(ctx context.Context, d Deps, read gitReader, P string, tracking []string) ([]string, error) {
	for _, rel := range tracking {
		if rel != ".slicer/index.json" {
			continue
		}
		items, err := d.Slicer.List(ctx, P)
		if err != nil {
			return nil, fmt.Errorf("slicer list: %w", err)
		}
		untracked, err := read(ctx, P, "ls-files", "--others", "--exclude-standard", "-z")
		if err != nil {
			return nil, fmt.Errorf("git ls-files: %w", err)
		}
		listed := map[string]bool{}
		for _, it := range items {
			if it.HasSlice {
				listed[".slicer/slices/"+it.ID+".json"] = true
				listed[".slicer/render/slices/"+it.ID+".md"] = true
			}
		}
		var files []string
		for _, path := range strings.Split(untracked, "\x00") {
			if listed[path] {
				files = append(files, path)
			}
		}
		return files, nil
	}
	return nil, nil
}

// Before the landing pauses on another item's tracking files it releases the
// main lock, waits and reads again, up to otherItemSettleReads times (S717).
const (
	otherItemSettleReads = 3
	otherItemSettleDelay = 5 * time.Second
)

// checkMain looks at the main checkout P before the landing merges the base
// branch in, and again before the fast-forward (S254). A non-empty reason
// pauses the landing. Dirty files that the slice does not change are left
// alone. Another item's overlapping slice file or render pauses (adj 483).
// When only own or shared tracking files overlap and commit is true,
// ork commits them on the base branch by name, so the merge-in takes them into
// the slice branch with slicer's merge drivers, and returns committed true:
// the base moved. Any other overlap stops the landing and ork commits nothing.
// When that commit includes the index, it also takes the slice-file moves and
// renders of items that moved on main (S911, as S543 for the start commit);
// an in-place edit of another item's file stays with the owner (adj 483).
func (e *Engine) checkMain(ctx context.Context, P, base, B, item string, commit bool) (committed bool, reason string) {
	committed, reason, _ = e.checkMainState(ctx, P, base, B, item, commit)
	return committed, reason
}

// sleep waits d, or until ctx ends, and returns the context's error then. It
// uses the engine's Sleep when set.
func (e *Engine) sleep(ctx context.Context, d time.Duration) error {
	if e.d.Sleep != nil {
		return e.d.Sleep(ctx, d)
	}
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}

// checkMainState is checkMain plus strayOthers: true only when reason is the
// pause for another item's tracking files, the one the landing may wait out
// (S717).
func (e *Engine) checkMainState(ctx context.Context, P, base, B, item string, commit bool) (committed bool, reason string, strayOthers bool) {
	files, err := e.dirtyOverlap(ctx, P, base, B)
	if err != nil {
		return false, oneLine(err.Error()), false
	}
	if len(files) == 0 {
		return false, "", false
	}
	out, err := e.gitRead(ctx, P, "rev-parse", "--show-prefix")
	if err != nil {
		return false, oneLine("git rev-parse: " + err.Error()), false
	}
	prefix := strings.TrimSpace(out)
	tracking, other := splitTracking(prefix, files)
	if len(other) > 0 {
		return false, dirtyReason(P, other), false
	}
	var otherItems []string
	for _, rel := range tracking {
		if otherItemTrackingPath(rel, item) {
			otherItems = append(otherItems, rel)
		}
	}
	if len(otherItems) > 0 {
		return false, oneLine(runrec.PlainText(landingStoppedPrefix + "uncommitted changes in " + P + " to another item's tracking files: " + nameList(otherItems) + "; commit them with ork tracking commit or discard them, then ork retry")), true
	}
	if !commit {
		return false, dirtyReason(P, files), false
	}
	listed, err := listedUntrackedSlices(ctx, e.d, e.gitRead, P, tracking)
	if err != nil {
		return false, oneLine(err.Error()), false
	}
	seen := map[string]bool{}
	for _, rel := range tracking {
		seen[rel] = true
	}
	for _, rel := range listed {
		if !seen[rel] {
			seen[rel] = true
			tracking = append(tracking, rel)
		}
	}
	// S1640 (*proposed*): the item's own slice JSON deleted in P, with its done/
	// copy untracked or changed there, is a move by hand. The commit takes the
	// copy with the deletion, so the merge sees the move and the owner's
	// checkout is left clean. It is the item's own file, so adj 483 allows it.
	ownJSON, doneJSON := ".slicer/slices/"+item+".json", ".slicer/slices/done/"+item+".json"
	if seen[ownJSON] && !seen[doneJSON] {
		if _, serr := os.Lstat(filepath.Join(P, ownJSON)); os.IsNotExist(serr) {
			if _, derr := os.Lstat(filepath.Join(P, doneJSON)); derr == nil {
				dirty, err := e.changedPaths(ctx, P)
				if err != nil {
					return false, oneLine("git status: " + err.Error()), false
				}
				for _, f := range dirty {
					if f == prefix+doneJSON {
						seen[doneJSON] = true
						tracking = append(tracking, doneJSON)
						break
					}
				}
			}
		}
	}
	if seen[".slicer/index.json"] {
		dirty, err := e.changedPaths(ctx, P)
		if err != nil {
			return false, oneLine("git status: " + err.Error()), false
		}
		dirtyTracking, _ := splitTracking(prefix, dirty)
		for _, rel := range movedFiles(dirtyTracking) {
			if !seen[rel] {
				seen[rel] = true
				tracking = append(tracking, rel)
			}
		}
	}
	reason = e.commitTracking(ctx, P, tracking, "Tracking edits on main before landing "+item)
	return reason == "", reason, false
}

// commitTracking commits literal paths, preserving unrelated staged changes.
// Its writes are logged on the run.
func (e *Engine) commitTracking(ctx context.Context, P string, tracking []string, msg string) string {
	return commitLiteralPaths(ctx, e.gitWrite, P, tracking, msg)
}

// commitLiteralPaths is commitTracking with the git runner passed in, so a
// command without a run can use it (S405).
func commitLiteralPaths(ctx context.Context, git GitFunc, P string, tracking []string, msg string) string {
	// By name, never a pathspec of ".", and literal, so a name with a glob
	// character cannot take another file along: the owner's staged files stay
	// staged. git add cannot name a path that is in neither the index nor the
	// tree (a deletion the owner staged), so only paths that exist are added;
	// the commit still records the deletions.
	var specs, present []string
	for _, rel := range tracking {
		specs = append(specs, ":(literal)"+rel)
		if _, err := os.Lstat(filepath.Join(P, rel)); err == nil {
			present = append(present, ":(literal)"+rel)
		}
	}
	var staged []string
	if len(present) > 0 {
		if _, err := git(ctx, P, append([]string{"add", "-A", "--"}, present...)...); err != nil {
			return oneLine("git add: " + err.Error())
		}
		for _, rel := range tracking {
			if _, err := os.Lstat(filepath.Join(P, rel)); err == nil {
				staged = append(staged, rel)
			}
		}
	}
	if _, err := git(ctx, P, append([]string{"commit", "-m", msg, "--"}, specs...)...); err != nil {
		note := ""
		if len(staged) > 0 {
			note = "; ork staged " + nameList(staged)
		}
		return oneLine(runrec.PlainText("git commit: " + err.Error() + note))
	}
	return ""
}
