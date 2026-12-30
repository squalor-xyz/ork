// SPDX-License-Identifier: GPL-3.0-or-later

package engine

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/squalor-xyz/ork/internal/clirun"
	"github.com/squalor-xyz/ork/internal/roles"
	"github.com/squalor-xyz/ork/internal/runrec"
)

// land runs after the commit (adj 162, landing.in-ork; S119): merge the base
// branch into the slice branch when it moved, render, re-check, fast-forward
// the base branch, run `slicer land`, add the checks marked later to the todo
// file and commit it with the tracking change (S331, *proposed*), push when
// the project says so, and remove the worktree and the branch. The owner's
// approval, or the engine's automatic one at the gate (S331), is the confirm
// of the cleanup (adj 152, git.cleanup-key). Each step reads git first, so a
// retry after a pause picks up where the landing stopped. A push that origin
// refuses because its base moved is recovered by a merge and a second push
// (S1989, landpush.go).
//
// A merge conflict is the owner's (*proposed*, S238): ork merges the CHANGELOG.md
// entries itself, pauses with a one-line reason that names the other files, and
// after `ork retry` stages the files the owner resolved and commits the merge.
// No role commits. A red re-check after the merge gets one implementer fix
// round with the details as the brief, then the checks, the gate and a new
// approval. A second red re-check stops the slice in Needs you with the
// worktree kept.
func (e *Engine) land(ctx context.Context) error {
	// One landing per project at a time: the next waits, then reads the base
	// branch the first one moved.
	// A wait is memory-only and counted only while it lasts (S784).
	// releaseSlot is what the defer calls, so a settle wait can drop the slot
	// and a later acquire can put the new release in its place (S806).
	onLandWait := func() { e.landWait.add(1) }
	releaseSlot, waited, err := e.d.landings().AcquireWait(ctx, e.proj.Path, onLandWait)
	if waited {
		e.landWait.add(-1)
	}
	if err != nil {
		return err
	}
	defer func() { releaseSlot() }()
	rec := e.run.Snapshot()
	P, W, B := e.proj.Path, rec.Worktree, rec.Branch
	pauseWith := func(reason string) error {
		// A stop on uncommitted files in the main checkout is stray-tracking
		// friction (S727); every other landing pause records none.
		friction := ""
		if strings.HasPrefix(reason, landingStoppedPrefix) {
			friction = FrictionStrayTracking
		}
		return e.pauseFriction(runrec.Pending{Kind: runrec.PendingError, State: runrec.StateLand, Reason: reason}, friction)
	}
	releaseMain, err := e.lockMain(ctx)
	if err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return pauseWith(oneLine("git rev-parse --git-common-dir: " + err.Error()))
	}
	defer func() { releaseMain() }()
	if B == "" || W == "" || strings.HasPrefix(B, "-") || strings.HasPrefix(W, "-") {
		return pauseWith("the run has no usable branch and worktree to land")
	}
	out, err := e.gitRead(ctx, P, "symbolic-ref", "--short", "HEAD")
	base := strings.TrimSpace(out)
	if err != nil || base == "" {
		return pauseWith("the main checkout is not on a branch: " + errText(err))
	}
	if base == B {
		return pauseWith("the main checkout is on the slice branch " + B)
	}
	// check reads the main checkout (S254). When only another item's tracking
	// files block the landing, it releases the main lock and the landing slot,
	// waits and reads again, up to otherItemSettleReads times, so a file that
	// was just committed or discarded no longer stops the landing (S717, adj
	// 746, adj 747; S806). It commits none of them (adj 483). After the wait
	// it takes the slot back, then the file lock, before it reads again. A
	// context error from the wait or the re-acquire is returned and does not
	// pause.
	check := func(commit bool) (committed bool, reason string, err error) {
		for waits := 0; ; waits++ {
			committed, reason, stray := e.checkMainState(ctx, P, base, B, rec.Item, commit)
			if !stray || waits >= otherItemSettleReads {
				return committed, reason, nil
			}
			releaseMain()
			releaseMain = func() {}
			releaseSlot()
			releaseSlot = func() {}
			if err := e.sleep(ctx, otherItemSettleDelay); err != nil {
				return false, "", err
			}
			againSlot, waited, err := e.d.landings().AcquireWait(ctx, e.proj.Path, onLandWait)
			if waited {
				e.landWait.add(-1)
			}
			if err != nil {
				return false, "", err
			}
			releaseSlot = againSlot
			again, err := e.lockMain(ctx)
			if err != nil {
				if ctx.Err() != nil {
					return false, "", ctx.Err()
				}
				return false, oneLine("git rev-parse --git-common-dir: " + err.Error()), nil
			}
			releaseMain = again
		}
	}
	// S1989: the merge, the tracking commit and the first push are done, and
	// origin refused the push. Only its recovery is left (landpush.go).
	if rec.LandUpstream != "" {
		if _, err := e.gitWrite(ctx, P, "fetch"); err != nil {
			return pauseWith("git fetch: " + errText(err))
		}
		landed, err := e.landRejectedPushAgain(ctx, base, rec.LandUpstream, check, pauseWith)
		if !landed {
			return err
		}
		return e.finishLanding(ctx, P, W, B)
	}
	merged, err := e.isAncestor(ctx, P, B, base)
	if err != nil {
		return pauseWith("git merge-base: " + err.Error())
	}
	if !merged {
		// Before anything is merged or re-checked: a dirty main stops the
		// landing in one line, or ork commits its tracking edits (S254).
		if _, reason, err := check(true); err != nil {
			return err
		} else if reason != "" {
			return pauseWith(reason)
		}
		// Before the fast-forward, commit a tracking edit made during the
		// merge-in or the re-check and merge the base in again. A commit that
		// landed on the base in that gap (another writer, or this landing's
		// own tracking commit while an older merge was still open) is the
		// same kind of move: merge it in once more. One retry. A further
		// overlap pauses as above (S377). If an outside commit defeats the
		// fast-forward, repeat the merge-in passes once (S614, adj 601).
		for attempt := 0; ; attempt++ {
			for first := true; ; first = false {
				proceed, err := e.mergeBaseIn(ctx, e.run.Snapshot(), base)
				if !proceed {
					return err
				}
				committed, reason, err := check(first)
				if err != nil {
					return err
				}
				if reason != "" {
					return pauseWith(reason)
				}
				if committed {
					continue
				}
				has, err := e.isAncestor(ctx, W, base, "HEAD")
				if err != nil {
					return pauseWith("git merge-base: " + err.Error())
				}
				if has || !first {
					break
				}
			}
			if reason := e.probeContract(ctx, W); reason != "" {
				return pauseWith(reason)
			}
			if _, err := e.gitWrite(ctx, P, "merge", "--ff-only", B); err != nil {
				if has, ancestorErr := e.isAncestor(ctx, W, base, "HEAD"); ancestorErr == nil && !has && attempt == 0 {
					continue
				}
				return pauseWith(oneLine("git merge --ff-only " + B + ": " + errText(err)))
			}
			break
		}
	}
	// The last sliver of a chain lands the parent once (S62). A lone sliver, and
	// a run with no parent, land their own item.
	landItem := rec.Item
	if rec.Parent != "" && rec.Chain != "" && rec.SliverIndex == rec.SliverCount {
		landItem = rec.Parent
	}
	if err := e.d.Slicer.Land(ctx, e.wr, P, landItem, B, "Landed "+B); err != nil {
		return pauseWith("slicer land: " + err.Error())
	}
	// In handoff mode slicer land marked the item done in the main checkout.
	// Commit that, as the commands slicer prints say to.
	status, err := e.gitRead(ctx, P, "status", "--porcelain", "--", ".slicer")
	if err != nil {
		return pauseWith("git status: " + err.Error())
	}
	commitPaths, message := []string(nil), landItem+" done"
	if strings.TrimSpace(status) != "" {
		if _, err := e.gitWrite(ctx, P, "add", "-A", "--", ".slicer"); err != nil {
			return pauseWith("git add .slicer: " + err.Error())
		}
		commitPaths = append(commitPaths, ".slicer")
	}
	// S331 (*proposed*; adj 281): the checks marked later go to the todo file at
	// the project root, in the same commit by path. A retry finds the run's
	// section there and adds nothing, and still commits a file left uncommitted.
	if lines := laterChecks(rec.Card); len(lines) > 0 {
		date := e.d.now().Format("2006-01-02")
		if err := appendHumanChecksTodo(filepath.Join(P, humanChecksTodoFile), rec.Item, rec.ID, date, lines); err != nil {
			return pauseWith(humanChecksTodoFile + ": " + err.Error())
		}
		dirty, err := e.gitRead(ctx, P, "status", "--porcelain", "--", humanChecksTodoFile)
		if err != nil {
			return pauseWith("git status: " + err.Error())
		}
		if strings.TrimSpace(dirty) != "" {
			if _, err := e.gitWrite(ctx, P, "add", "--", humanChecksTodoFile); err != nil {
				return pauseWith("git add " + humanChecksTodoFile + ": " + err.Error())
			}
			if len(commitPaths) == 0 {
				message = rec.Item + " human checks"
			}
			commitPaths = append(commitPaths, humanChecksTodoFile)
		}
	}
	if len(commitPaths) > 0 {
		if _, err := e.gitWrite(ctx, P, append([]string{"commit", "-m", message, "--"}, commitPaths...)...); err != nil {
			return pauseWith("git commit " + message + ": " + err.Error())
		}
	}
	if e.proj.Push {
		if _, err := e.gitWrite(ctx, P, "push"); err != nil {
			// S1989: a push origin refused because its base moved is recovered
			// here; any other refusal pauses with git push, as before.
			upstream, ok := e.upstreamAfterRejectedPush(ctx, P, base)
			if !ok {
				return pauseWith("git push: " + err.Error())
			}
			if err := e.run.Update(func(r *runrec.Record) { r.LandUpstream = upstream }); err != nil {
				return err
			}
			landed, err := e.landRejectedPushAgain(ctx, base, upstream, check, pauseWith)
			if !landed {
				return err
			}
		}
	}
	return e.finishLanding(ctx, P, W, B)
}

// finishLanding runs once the landing has pushed (or needs no push): it removes
// the worktree and the branch, and records the run committed.
func (e *Engine) finishLanding(ctx context.Context, P, W, B string) error {
	// The approval confirmed the cleanup: remove the worktree, then delete the
	// branch with -d, which refuses a branch that is not merged. Never forced.
	reason := ""
	for _, args := range [][]string{{"worktree", "remove", W}, {"branch", "-d", B}} {
		if _, err := e.gitWrite(ctx, P, args...); err != nil {
			reason = "landed; cleanup failed at git " + strings.Join(args, " ") + ": " + err.Error()
			break
		}
	}
	return e.run.Update(func(r *runrec.Record) {
		r.Pending = nil
		r.Reason = reason
		r.LandUpstream = ""
		if r.LandedAt.IsZero() {
			r.LandedAt = e.d.now()
		}
		r.State = runrec.StateCommitted
	})
}

// probeContract is a read-only landing guard (adj 484). It never spends a
// fix round; retry runs it again before the fast-forward.
func (e *Engine) probeContract(ctx context.Context, worktree string) string {
	if e.proj.ContractProbe == "" {
		return ""
	}
	defer e.beginWork("contract-probe", nil)()
	check := e.d.Check
	if check == nil {
		check = checkFuncFor(e.proj.Path) // S1829: ROOT/.tools/node/bin first on PATH when it exists
	}
	timeout := time.Duration(e.proj.CheckMinutes) * time.Minute
	if timeout <= 0 {
		timeout = 10 * time.Minute
	}
	out, err := check(ctx, worktree, e.proj.ContractProbe, timeout)
	if err != nil {
		return "contract probe: " + oneLine(err.Error())
	}
	if out.TimedOut {
		return "contract probe timed out: " + oneLine(out.Output)
	}
	if !out.OK {
		return "contract probe failed: " + oneLine(out.Output)
	}
	line, _, _ := strings.Cut(out.Output, "\n")
	v, err := roles.CheckContractLine(line)
	if err == nil {
		return ""
	}
	reason := "contract probe: " + err.Error()
	if v != 0 {
		return fmt.Sprintf("%s; land it after an ork that accepts relay v%d", reason, v)
	}
	return reason + "; ork accepts relay " + roles.AcceptedContractsPhrase()
}

// mergeBaseIn merges the base branch into the slice branch in the worktree
// when the base moved, renders and re-checks. proceed is true when the branch
// is ready to fast-forward onto the base; otherwise the slice has been moved
// to a fix round (red re-check), a stop or a pause (a conflict among them),
// and err is the result to return.
func (e *Engine) mergeBaseIn(ctx context.Context, rec runrec.Record, base string) (proceed bool, err error) {
	W, B := rec.Worktree, rec.Branch
	pauseWith := func(reason string) (bool, error) {
		return false, e.pause(runrec.Pending{Kind: runrec.PendingError, State: runrec.StateLand, Reason: reason})
	}
	// The marker is set before the merge and cleared by a green re-check, so a
	// stop at any point in between (a failed render or check, a crash) is
	// resumed at the re-check and never fast-forwards an unchecked tree. A
	// retry with the marker set still merges when the base is not in yet.
	if !rec.LandRecheck {
		has, err := e.isAncestor(ctx, W, base, "HEAD")
		if err != nil {
			return pauseWith("git merge-base: " + err.Error())
		}
		if has {
			return true, nil
		}
		if err := e.run.Update(func(r *runrec.Record) { r.LandRecheck = true }); err != nil {
			return false, err
		}
	}
	has, err := e.isAncestor(ctx, W, base, "HEAD")
	if err != nil {
		return pauseWith("git merge-base: " + err.Error())
	}
	rendered := false // the render output is already in the merge commit
	if !has {
		if e.mergeInProgress(ctx, W) {
			// A merge that stopped on conflicts is still open: the run was
			// retried after the owner worked on it. Settle it; never merge again.
			if done, err := e.settleMerge(ctx, rec, base, true); !done {
				return false, err
			}
		} else if _, err := e.gitWrite(ctx, W, "merge", "-m", "Merge "+base+" into "+B, "--no-commit", base); err != nil {
			// ork aborts nothing: the conflict stays in the worktree for the owner.
			files, ferr := e.unmergedFiles(ctx, W)
			if ferr != nil || len(files) == 0 {
				return pauseWith("git merge " + base + ": " + errText(err))
			}
			if done, err := e.settleMerge(ctx, rec, base, false); !done {
				return false, err
			}
		} else if e.mergeInProgress(ctx, W) {
			// S1647 (*proposed*): a clean merge stopped before its commit (no
			// fast-forward), so the render output goes into the merge commit and
			// no separate render commit follows. A crash before the commit leaves
			// a merge in progress with no unmerged files, which the retry settles.
			root, err := e.slicerRoot(ctx, rec)
			if err != nil {
				return pauseWith("check directory: " + err.Error())
			}
			if err := e.d.Slicer.Render(ctx, e.wr, root); err != nil {
				return pauseWith("slicer render: " + err.Error())
			}
			if _, err := e.gitWrite(ctx, W, "add", "-A"); err != nil {
				return pauseWith("git add: " + err.Error())
			}
			if _, err := e.gitWrite(ctx, W, "commit", "-m", "Merge "+base+" into "+B); err != nil {
				return pauseWith("git commit: " + err.Error())
			}
			rendered = true
		}
	}
	if !rendered {
		root, err := e.slicerRoot(ctx, rec)
		if err != nil {
			return pauseWith("check directory: " + err.Error())
		}
		if err := e.d.Slicer.Render(ctx, e.wr, root); err != nil {
			return pauseWith("slicer render: " + err.Error())
		}
		status, err := e.treeStatus(ctx, W)
		if err != nil {
			return pauseWith(err.Error())
		}
		if strings.TrimSpace(status) != "" {
			if _, err := e.gitWrite(ctx, W, "add", "-A"); err != nil {
				return pauseWith("git add: " + err.Error())
			}
			if _, err := e.gitWrite(ctx, W, "commit", "-m", "Render after merging "+base+" into "+B); err != nil {
				return pauseWith("git commit: " + err.Error())
			}
		}
	}
	run, paused, err := e.runChecks(ctx, e.run.Snapshot(), runrec.StateLand, "land-checks", e.proj.CheckCommand)
	if paused || err != nil {
		return false, err
	}
	if !run.ok {
		note := ""
		if len(run.problems) > 0 {
			commit, baseProblems, berr := e.baseSlicerProblems(ctx, e.run.Snapshot(), base)
			var extra strings.Builder
			var baseRed, own []string
			if berr != nil {
				fmt.Fprintf(&extra, "\nbase check failed: %v\n", berr)
			} else {
				baseRed, own = splitBaseRed(run.problems, baseProblems)
				for _, p := range baseRed {
					fmt.Fprintf(&extra, "base-red (also on %s at %.8s): %s\n", base, commit, p)
				}
			}
			if extra.Len() > 0 {
				path := filepath.Join(e.run.Dir(), run.log)
				f, err := os.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0)
				if err != nil {
					return pauseWith("check log: " + err.Error())
				}
				_, werr := f.WriteString(extra.String())
				cerr := f.Close()
				if werr != nil {
					return pauseWith("check log: " + werr.Error())
				}
				if cerr != nil {
					return pauseWith("check log: " + cerr.Error())
				}
				text, err := os.ReadFile(path)
				if err != nil {
					return pauseWith("check log: " + err.Error())
				}
				if err := e.run.Update(func(r *runrec.Record) {
					row := &r.Checks[len(r.Checks)-1]
					row.LogSHA256 = fmt.Sprintf("%x", sha256.Sum256(text))
					if len(baseRed) > 0 {
						row.BaseRedProblems = baseRed
						row.BaseRedCommit = commit
					}
				}); err != nil {
					return false, err
				}
			}
			if len(baseRed) > 0 {
				if len(own) == 0 && run.cmdOK {
					return pauseWith(baseRedReason(base, commit, baseRed, rec.ID))
				}
				note = baseRedNote(base, commit, baseRed)
			}
		}
		b, _ := os.ReadFile(filepath.Join(e.run.Dir(), run.log))
		detail := fmt.Sprintf("The checks are red after `git merge %s` and `slicer render`:\n\n%s", base, checkFailureBody(string(b), e.proj.CheckCommand, run.attempts))
		// An unreadable diff leaves the detail as it was: no note, no pause (S778).
		if paths, perr := e.branchPaths(ctx, e.run.Snapshot()); perr == nil {
			if note := changedFilesNote(paths); note != "" {
				detail = note + "\n\n" + detail
			}
		}
		if note != "" {
			detail = note + "\n\n" + detail
		}
		return false, e.landBlocked(ctx, "checks red after merging "+base, detail)
	}
	run, paused, err = e.runSliceChecks(ctx, e.run.Snapshot(), runrec.StateLand, "land-slice-checks", true)
	if paused || err != nil {
		return false, err
	}
	if !run.ok {
		b, _ := os.ReadFile(filepath.Join(e.run.Dir(), run.log))
		// S1516 (*proposed*): put the failing test lines first, as a red
		// project check brief does, instead of quoting the raw log.
		first := string(b)
		if i := strings.Index(first, "\n"); i >= 0 {
			first = first[:i]
		}
		detail := first + "\n\n" + checkFailureBody(string(b), "", 0)
		return false, e.landBlocked(ctx, "slice checks red after merging "+base, detail)
	}
	if err := e.run.Update(func(r *runrec.Record) { r.LandRecheck = false }); err != nil {
		return false, err
	}
	return true, nil
}

// changedFilesNoteMax is how many changed paths changedFilesNote names.
const changedFilesNoteMax = 30

// changedFilesNote is the paragraph a red landing re-check adds to the fix
// brief (S778): the files the slice changes, and what to do with a failing
// test in a package they do not reach. It is advice only; ork does not judge
// package reach here (rerunAlone does, with go list). No paths give "".
func changedFilesNote(paths []string) string {
	if len(paths) == 0 {
		return ""
	}
	noun := "files"
	if len(paths) == 1 {
		noun = "file"
	}
	named := paths
	if len(named) > changedFilesNoteMax {
		named = named[:changedFilesNoteMax]
	}
	list := make([]string, 0, len(named)+1)
	for _, p := range named {
		list = append(list, "`"+p+"`")
	}
	if rest := len(paths) - len(named); rest > 0 {
		list = append(list, fmt.Sprintf("and %d more", rest))
	}
	return fmt.Sprintf("The slice changes %d %s (git diff against the merge base): %s.", len(paths), noun, strings.Join(list, ", ")) +
		" A failing test in a package none of these files reach, directly or by import, is outside the diff." +
		" If such a test passes when you run it alone, change nothing for it and say in your report what you saw." +
		" Otherwise fix it as the rest of this brief says."
}

// landBlocked sends a landing whose re-check is red to its one implementer
// fix round, or stops the slice when it already had one. The stop names
// ork retry, which re-lands the run and resets that one fix round (adj 458).
// A merge conflict does not come here: it pauses for the owner (settleMerge).
// The worktree and the branch stay.
// After a rejected push (S1989) the merge is origin's and no fix round starts:
// the run pauses in the worktree, where the owner fixes, commits and retries.
func (e *Engine) landBlocked(ctx context.Context, what, detail string) error {
	rec := e.run.Snapshot()
	if rec.LandUpstream != "" {
		return e.pause(runrec.Pending{Kind: runrec.PendingError, State: runrec.StateLand, Reason: what + "; fix it in " + rec.Worktree + ", commit, then ork retry " + rec.ID})
	}
	if rec.LandFixes >= 1 {
		return e.stop(ctx, fmt.Sprintf("land blocked: %s; ork retry %s re-lands with one more fix round", what, rec.ID))
	}
	name := fmt.Sprintf("land-%d.md", rec.Round)
	text := "Landing blocked: " + what + "\n\n" + detail + "\n"
	if err := os.WriteFile(filepath.Join(e.run.Dir(), name), []byte(text), 0o600); err != nil {
		return e.pause(runrec.Pending{Kind: runrec.PendingError, State: runrec.StateLand, Reason: "land file: " + err.Error()})
	}
	if err := e.run.Update(func(r *runrec.Record) { r.LandFixes++; r.LandRecheck = false }); err != nil {
		return err
	}
	return e.bumpRound(ctx, runrec.Feedback{Kind: "land", File: name})
}

// isAncestor reports whether a is an ancestor of b in the repository at dir:
// exit 0 is yes, exit 1 is no, anything else is an error.
func (e *Engine) isAncestor(ctx context.Context, dir, a, b string) (bool, error) {
	res, err := clirun.Run(ctx, clirun.Call{Bin: e.d.gitBin(), Args: []string{"-C", dir, "merge-base", "--is-ancestor", a, b}, Timeout: 30 * time.Second})
	if err == nil {
		return true, nil
	}
	var exit *clirun.ExitError
	if errors.As(err, &exit) && res.ExitCode == 1 {
		return false, nil
	}
	return false, err
}

func errText(err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}

// MarkCleaned records that the owner's cleanup removed the worktree and the
// branch (S95), and drops the reason a landed run kept for a failed cleanup
// (S119).
func (e *Engine) MarkCleaned(at time.Time) error { return e.MarkCleanedWith(at, "") }

// MarkCleanedWith is MarkCleaned that also records why a run whose branch is
// gone and not merged counts as cleaned (S263).
func (e *Engine) MarkCleanedWith(at time.Time, reason string) error {
	return e.run.Update(func(r *runrec.Record) { runrec.MarkCleanedWith(r, at, reason) })
}
