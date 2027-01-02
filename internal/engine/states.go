// SPDX-License-Identifier: GPL-3.0-or-later

package engine

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	pathpkg "path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode"

	"github.com/squalor-xyz/ork/internal/clirun"
	"github.com/squalor-xyz/ork/internal/registry"
	"github.com/squalor-xyz/ork/internal/runrec"
	"github.com/squalor-xyz/ork/internal/slicercli"
)

// excludeLine is the line setup adds to info/exclude so the worktrees never
// show as untracked files in the main checkout.
const excludeLine = ".worktrees/"

// setup creates the worktree and the ledger run. A tracking-commit failure
// pauses at setup before the worktree exists; a retry runs setup again.
// Exclude and worktree failures stop the slice. A worktree this setup creates
// is rendered before the ledger run begins, and a failed render pauses at setup
// (S2077, adj 1306). Once worktree and ledger both exist, it verifies the check
// command where the round check will run (S295, *proposed*); a command that
// cannot run pauses the run before round 1, at implement, so that a retry does
// not begin the ledger run again.
func (e *Engine) setup(ctx context.Context) error {
	rec := e.run.Snapshot()
	if err := e.ensureExclude(ctx); err != nil {
		return e.stop(ctx, "setup: "+err.Error())
	}
	_, statErr := os.Stat(rec.Worktree)
	reused := statErr == nil
	if errors.Is(statErr, os.ErrNotExist) {
		reason, err := e.launchTracking(ctx, rec.Item)
		if err != nil {
			return err
		}
		if reason != "" {
			return e.pause(runrec.Pending{Kind: runrec.PendingError, State: runrec.StateSetup, Reason: reason})
		}
	}
	if err := e.ensureWorktree(ctx, rec); err != nil {
		return e.stop(ctx, "setup: git worktree add: "+err.Error())
	}
	laterSliver := rec.Chain != "" && rec.SliverIndex > 1
	if reused {
		if !laterSliver {
			if reason := e.ffReusedWorktree(ctx, rec); reason != "" {
				return e.pause(runrec.Pending{Kind: runrec.PendingError, State: runrec.StateSetup, Reason: reason})
			}
		}
	} else {
		if reason := e.renderNewWorktree(ctx, rec); reason != "" {
			return e.pause(runrec.Pending{Kind: runrec.PendingError, State: runrec.StateSetup, Reason: reason})
		}
	}
	e.beginRelay(ctx, rec)
	if reason := e.checkCannotRun(ctx, rec); reason != "" {
		return e.pause(runrec.Pending{Kind: runrec.PendingError, State: runrec.StateImplement, Reason: reason})
	}
	e.checkVerified = true
	return e.run.Update(func(r *runrec.Record) { r.State = runrec.StateImplement })
}

// renderNewWorktree runs slicer render in the project's folder of a worktree
// that setup created (S2077, adj 1306). The launch commit takes the index but
// not the renders made from it, so the new worktree would start with stale
// renders. It returns the pause reason, or "" when the render ran or the folder
// cannot be named: the checks report that, as checkCannotRun leaves it to them.
func (e *Engine) renderNewWorktree(ctx context.Context, rec runrec.Record) string {
	dir, err := e.CheckDir(ctx, e.proj.Path, rec.Worktree)
	if err != nil {
		return ""
	}
	if err := e.d.Slicer.Render(ctx, e.wr, dir); err != nil {
		return oneLine("slicer render: " + err.Error())
	}
	return ""
}

// ffReusedWorktree brings a checkout left by an earlier run up to the base
// before roles read its spec (S1021). Like retry --merge-main (adj 738), it
// fast-forwards only and leaves a refusal for the owner to resolve (adj 739).
// When uncommitted changes block it, the pause suggests a stash or a restore,
// never a commit, since a commit on the branch stops the fast-forward (S1361).
// Setup does not call it for a later sliver of a chain (Chain set, SliverIndex
// above 1): that branch holds the chain's own commits, and landing merges
// main into it.
func (e *Engine) ffReusedWorktree(ctx context.Context, rec runrec.Record) string {
	out, err := e.gitRead(ctx, e.proj.Path, "symbolic-ref", "--short", "HEAD")
	base := strings.TrimSpace(out)
	if err != nil || base == "" {
		return ""
	}
	has, err := e.isAncestor(ctx, rec.Worktree, base, "HEAD")
	if err != nil || has {
		return ""
	}
	if _, err := e.gitWrite(ctx, rec.Worktree, "merge", "--ff-only", base); err != nil {
		text := err.Error()
		var exit *clirun.ExitError
		if errors.As(err, &exit) && strings.TrimSpace(string(exit.Result.Stderr)) != "" {
			text = string(exit.Result.Stderr)
		}
		if paths := e.blockingLocalChanges(ctx, rec.Worktree, base); len(paths) > 0 {
			quoted := make([]string, len(paths))
			for i, p := range paths {
				quoted[i] = ShellWord(p)
			}
			return oneLine(fmt.Sprintf("setup: the worktree %s is reused from an earlier run and holds uncommitted changes to %s that %s's newest commits also change, so git merge --ff-only %s refused; stash them (git -C %s stash push -- %s) or discard them (git -C %s restore -- %s); a commit on branch %s would stop it fast-forwarding, then ork retry %s", rec.Worktree, strings.Join(paths, ", "), base, base, ShellWord(rec.Worktree), strings.Join(quoted, " "), ShellWord(rec.Worktree), strings.Join(quoted, " "), rec.Branch, rec.ID))
		}
		return oneLine(fmt.Sprintf("setup: the worktree %s is reused from an earlier run and its branch %s lacks %s's newest commits; git merge --ff-only %s refused: %s; merge %s into %s by hand, or remove the worktree and the branch, then ork retry %s", rec.Worktree, rec.Branch, base, base, text, base, rec.Branch, rec.ID))
	}
	return ""
}

// blockingLocalChanges lists the paths with uncommitted changes in the
// worktree dir that base's commits also change, sorted and each once (S1239).
// The three-dot diff lists only what base changed since the merge base, so a
// file only the branch changed is not named. Any git read error returns nil,
// so the caller keeps its plain reason.
func (e *Engine) blockingLocalChanges(ctx context.Context, dir, base string) []string {
	local, err := e.gitRead(ctx, dir, "diff", "--name-only", "HEAD")
	if err != nil {
		return nil
	}
	moved, err := e.gitRead(ctx, dir, "diff", "--name-only", "HEAD..."+base)
	if err != nil {
		return nil
	}
	inBase := map[string]bool{}
	for _, p := range strings.Split(moved, "\n") {
		if p = strings.TrimSpace(p); p != "" {
			inBase[p] = true
		}
	}
	var paths []string
	for _, p := range strings.Split(local, "\n") {
		if p = strings.TrimSpace(p); p != "" && inBase[p] && !slices.Contains(paths, p) {
			paths = append(paths, p)
		}
	}
	slices.Sort(paths)
	return paths
}

// checkCannotRun is the static check (VerifyCheck) of the commands the run
// will run, in the directory the round check uses (CheckDir). It returns the
// reason of a pause, or "" when they can run. It runs nothing. A directory it
// cannot name is left to the checks, which pause with that reason.
func (e *Engine) checkCannotRun(ctx context.Context, rec runrec.Record) string {
	if e.proj.NoVerifyCheck {
		return "" // the owner stored the check with --no-verify
	}
	dir, err := e.CheckDir(ctx, e.proj.Path, rec.Worktree)
	if err != nil {
		return ""
	}
	problems, flag := CheckCommandProblems(ctx, e.proj, dir, e.d.Verify)
	if len(problems) == 0 {
		return ""
	}
	return oneLine(fmt.Sprintf(CheckCannotRunPrefix+"%s: %s; to fix the check: ork stop %s, ork projects set %s %s CMD, then ork retry %s",
		dir, strings.Join(problems, "; "), rec.ID, ShellWord(e.proj.Name), flag, rec.ID))
}

// beginRelay begins the slicer ledger run of the engine's run and its
// orchestrator step. Recording is advisory: a failed relay-run call never
// stops the relay.
func (e *Engine) beginRelay(ctx context.Context, rec runrec.Record) {
	run, err := e.d.Slicer.RelayBegin(ctx, e.wr, rec.Worktree, rec.Worktree, rec.Item)
	if err != nil {
		return
	}
	e.run.Update(func(r *runrec.Record) { r.RelayRun = run.ID })
	step, err := e.d.Slicer.RelayStep(ctx, e.wr, rec.Worktree, run.ID, slicercli.StepSpec{
		Role: rec.LedgerRoles["orchestrator"], Agent: "ork", Phase: "start", Task: rec.Item + " orchestrator",
	})
	if err == nil {
		e.run.Update(func(r *runrec.Record) { r.OrchestratorStep = step.ID })
	}
}

// ensureExclude adds .worktrees/ to the main checkout's info/exclude when it
// is missing. ork edits the file itself, so the edit is recorded in writes[]
// as a git write named "exclude".
func (e *Engine) ensureExclude(ctx context.Context) error {
	out, err := e.gitRead(ctx, e.proj.Path, "rev-parse", "--git-path", "info/exclude")
	if err != nil {
		return fmt.Errorf("git rev-parse --git-path info/exclude: %w", err)
	}
	path := strings.TrimSpace(out)
	if path == "" {
		return errors.New("git gave no path for info/exclude")
	}
	if !filepath.IsAbs(path) {
		path = filepath.Join(e.proj.Path, path)
	}
	data, err := os.ReadFile(path)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	for _, line := range strings.Split(string(data), "\n") {
		switch strings.TrimSpace(line) {
		case ".worktrees/", "/.worktrees/", ".worktrees", "/.worktrees":
			return nil
		}
	}
	start := e.d.now()
	add := excludeLine + "\n"
	if len(data) > 0 && !strings.HasSuffix(string(data), "\n") {
		add = "\n" + add
	}
	werr := os.MkdirAll(filepath.Dir(path), 0o755)
	if werr == nil {
		werr = appendFile(path, add)
	}
	w := runrec.Write{At: start, Tool: "git", Root: e.proj.Path, Argv: []string{"exclude", excludeLine}, MS: e.d.now().Sub(start).Milliseconds()}
	if werr != nil {
		w.Exit, w.Error = 1, werr.Error()
	}
	e.run.AddWrite(w)
	return werr
}

func appendFile(path, s string) error {
	f, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	if _, err := f.WriteString(s); err != nil {
		f.Close()
		return err
	}
	return f.Close()
}

// feedbackSection reads the file a fix round must act on.
func (e *Engine) feedbackSection(ctx context.Context, fb *runrec.Feedback) BriefSection {
	body := "(the file is gone)"
	if b, err := clirun.ReadRegularFile(filepath.Join(e.run.Dir(), fb.File)); err == nil {
		body = string(b)
		if fb.Kind != "checks" {
			// A role's tool feedback is advisory and is not sent back (relay v12).
			body, _ = splitToolFeedback("", body)
		}
	}
	switch fb.Kind {
	case "checks":
		notice := ""
		if repeatedReplay(e.run.Snapshot(), fb.File) {
			// S655, adj 718 (checks.replay-output, flag-in-brief).
			notice = "Possible replay: this output is byte-identical to the previous round's, and ork ran the check again once before sending this round and got it again. It may be a replayed result and not a failure of your change. Run the failing test yourself and say in your report what you saw.\n\n"
		}
		// S1687: a missing-test line for a name the slice's Failing tests no
		// longer names was fixed by a spec edit, so it is not sent again.
		if kept, n := e.dropStaleNamedTestLines(ctx, body); n > 0 {
			body = kept
			word := "lines"
			if n == 1 {
				word = "line"
			}
			notice = fmt.Sprintf("ork dropped %d %s the slice's Failing tests no longer names.\n\n", n, word) + notice
		}
		return BriefSection{Title: "Checks failed", Body: notice + "The project checks are red. Fix the failures below. No review was spent on this diff.\n\n" + checkFailureBody(body, e.checkCommandFor(fb.File), e.checkAttempts(fb.File))}
	case "findings":
		if strings.HasPrefix(fb.File, "findings-") {
			return BriefSection{Title: "Review findings", Body: "The reports below hold findings: the reviewer's, the UI pass's, or both. Apply only the findings in them; owner and later findings go to the owner, not to you. The UI pass gives suggested design edits for the screens this slice changes. If a finding is wrong, say so in your report with your evidence.\n\n" + body}
		}
		return BriefSection{Title: "Review findings", Body: "The reviewer's report is below. Apply only the findings in it. If a finding is wrong, say so in your report with your evidence.\n\n" + body}
	case "owner":
		return BriefSection{Title: "Owner fix request", Body: "The owner read the approval card and asks for the change below. Make it and nothing else: the slice already passed the gate. Say in your report what you changed.\n\n" + body}
	case "land":
		return BriefSection{Title: "Landing blocked", Body: "The owner approved the slice and ork began to land it: it merged the base branch into the slice branch in your worktree, rendered and committed. The checks are red after that merge, and the output is below. " +
			"Fix them; the base branch moved, for example a golden view that another slice changed. " +
			"You do not commit: ork commits your change at the next approval. Do not commit, rebase, force, reset or abort, and do not change anything else. The gate runs again after this round, and the owner approves again. Say in your report what you fixed.\n\n" + body}
	case "architect":
		return BriefSection{Title: "Architect findings", Body: "The architect's whole report is below. Apply its change-now findings. If a finding is wrong, say so in your report with your evidence. Keep later work out of this slice.\n\n" + body}
	default:
		return BriefSection{Title: "Gate FAIL", Body: "The gate failed this diff. Its report is below. Fix what it lists.\n\n" + body}
	}
}

// unpassedChangeAnswers returns the indexes of the owner findings whose change
// answer started a fix round that no gate has passed yet (S1901). A gate
// passed the round when the card holds that round or a later one.
func unpassedChangeAnswers(rec runrec.Record) []int {
	var out []int
	for i, f := range rec.Findings {
		if f.Kind == runrec.FindingOwner && f.Ask != nil && f.Answer != "" && f.FixRound > 0 && changeAnswer(f.Ask, f.Answer) && (rec.Card == nil || f.FixRound > rec.Card.Round) {
			out = append(out, i)
		}
	}
	return out
}

// changeAnswersSection tells the gate of a fix round that an owner change
// answer started which option the owner chose, and that a diff which does not
// make it fails (S1901, adj 1169). It is nil when no finding qualifies.
func changeAnswersSection(rec runrec.Record) *BriefSection {
	idx := unpassedChangeAnswers(rec)
	if len(idx) == 0 {
		return nil
	}
	var b strings.Builder
	b.WriteString("The owner answered these questions with an option that changes the slice, and this fix round was started to make it. For each one, confirm the new diff makes the chosen option and name the evidence (file and change) in your report. If the diff does not make one, your verdict is `VERDICT: FAIL` and the finding names the answer. Where the owner's answer says more than the chosen option, the owner's words win.\n\n")
	for _, i := range idx {
		f := rec.Findings[i]
		o := chosenOption(f.Ask, f.Answer)
		fmt.Fprintf(&b, "- Finding %d (%s), fix round %d: %s\n  Owner chose: %s: %s\n  Owner's answer: %s\n", i+1, f.Title, f.FixRound, f.Ask.Title, o.Label, o.Summary, f.Answer)
	}
	return &BriefSection{Title: "Owner change answers", Body: b.String()}
}

func (e *Engine) roundLimit(rec runrec.Record) int {
	return max(e.d.maxRounds(), rec.RoundLimit)
}

// noProgress requires adjacent checks and implementer content fingerprints.
// Missing fingerprints from older run records cannot prove no progress. Two
// rounds of one kind need no equal fingerprints: two empty rounds may change
// tracking files between them, and two rounds touching none of the slice's
// Files paths need not change the same product files (S1452, S1465).
func noProgress(rec runrec.Record) bool {
	var trees [2]string
	for i := len(rec.Roles) - 1; i >= 0; i-- {
		r := rec.Roles[i]
		d := rec.Round - r.Round
		if r.Role == RoleImplementer && d >= 0 && d < 2 && trees[d] == "" {
			trees[d] = r.TreeSHA256
		}
	}
	if trees[0] == "" || trees[1] == "" || !sameCheckLog(rec) {
		return false
	}
	return trees[0] == trees[1] || emptyRounds(rec, emptyRoundCommand) || emptyRounds(rec, untouchedRoundCommand)
}

// emptyRoundCommand is the command of the round check record of an empty
// implementer round (S1452).
const emptyRoundCommand = "ork: empty round"

// untouchedRoundCommand is the command of the round check record of a round
// whose branch touches none of the slice's Files paths (S1465).
const untouchedRoundCommand = "ork: no Files path"

// untouchedRoundLine is the one line of the checks log of such a round.
const untouchedRoundLine = "ork: the branch changes none of the paths in the slice's Files section; no check, review or gate ran. Make the slice's changes in the listed files, or say in your report why the list is wrong."

// emptyRounds says the check records of this round and the previous one are
// both rounds of the given kind: an empty round (S1452) or a round touching
// none of the slice's Files paths (S1465), whichever command is given.
func emptyRounds(rec runrec.Record, command string) bool {
	var empty [2]bool
	for _, c := range rec.Checks {
		d := rec.Round - c.Round
		if c.Command == command && c.Log == fmt.Sprintf("checks-%d.log", c.Round) && d >= 0 && d < 2 {
			empty[d] = true
		}
	}
	return empty[0] && empty[1]
}

// sameCheckLog says the newest round check log (checks-N.log) hashes the same
// as the previous round's (S655). Both hashes must be present. Replay reruns
// (checks-replay-N.log), the full check and other rows are not read.
func sameCheckLog(rec runrec.Record) bool {
	var logs [2]string
	for i := len(rec.Checks) - 1; i >= 0; i-- {
		c := rec.Checks[i]
		d := rec.Round - c.Round
		if d >= 0 && d < 2 && logs[d] == "" && c.Log == fmt.Sprintf("checks-%d.log", c.Round) {
			logs[d] = c.LogSHA256
		}
	}
	return logs[0] != "" && logs[0] == logs[1]
}

// replayPrefix names the log of the replay rerun: checks-replay-ROUND.log.
const replayPrefix = "checks-replay"

// renderPrefix names the log of the check after a render (S1812):
// checks-render-ROUND.log. The red round check's log is kept beside it.
const renderPrefix = "checks-render"

// repeatedReplay says the replay rerun that wrote log (checks-replay-N.log)
// is byte-identical to round N-1's check log (S655, adj 718). The rows say so;
// the feedback record carries no flag of its own.
func repeatedReplay(rec runrec.Record, log string) bool {
	var round int
	var hash string
	for _, c := range rec.Checks {
		if c.Log == log {
			round, hash = c.Round, c.LogSHA256
		}
	}
	if round < 2 || hash == "" || log != fmt.Sprintf("%s-%d.log", replayPrefix, round) {
		return false
	}
	prev := fmt.Sprintf("checks-%d.log", round-1)
	for i := len(rec.Checks) - 1; i >= 0; i-- {
		if c := rec.Checks[i]; c.Log == prev {
			return c.LogSHA256 == hash
		}
	}
	return false
}

// bumpRound preserves feedback at a pause, before the next round starts.
func (e *Engine) bumpRound(ctx context.Context, fb runrec.Feedback, failure ...string) error {
	rec := e.run.Snapshot()
	stalled := fb.Kind == "checks" && noProgress(rec)
	if stalled || rec.Round >= e.roundLimit(rec) {
		log, _ := clirun.ReadRegularFile(filepath.Join(e.run.Dir(), fb.File))
		lines := strings.Split(strings.TrimSpace(string(log)), "\n")
		last := strings.TrimSpace(lines[len(lines)-1])
		if len(failure) > 0 {
			last = failure[0]
		}
		step := fb.Kind
		switch fb.Kind {
		case "findings":
			step = "review"
		case "fail":
			step = "gate"
		}
		why := fmt.Sprintf("round %d ended red: %s failed (%s)", rec.Round, step, last)
		if stalled {
			why += fmt.Sprintf("; no change in the worktree and the same check output as round %d", rec.Round-1)
		}
		why += "; grant more rounds (2 by default), change the check (stop the run, set it, start a new run), or stop"
		if err := e.run.Update(func(r *runrec.Record) { r.Feedback = &fb }); err != nil {
			return err
		}
		return e.pause(runrec.Pending{Kind: runrec.PendingRounds, State: runrec.StateImplement, Role: RoleImplementer, Round: rec.Round + 1, Reason: why})
	}
	return e.run.Update(func(r *runrec.Record) {
		r.Round++
		r.Feedback = &fb
		r.State = runrec.StateImplement
	})
}

func (e *Engine) implement(ctx context.Context) error {
	pend := e.takePending()
	rec := e.run.Snapshot()
	// S295 (*proposed*): before round 1 the check command is verified, unless
	// setup just did. A retry of the setup pause, or a resume of the stopped run
	// (S296) with the project's fixed check, comes here and not through setup.
	if !e.checkVerified && rec.Feedback == nil && !hasImplementerRound(rec) {
		if reason := e.checkCannotRun(ctx, rec); reason != "" {
			return e.pause(runrec.Pending{Kind: runrec.PendingError, State: runrec.StateImplement, Reason: reason})
		}
	}
	// A split run's lead has the implementer's slot (S61, *proposed*). Its first
	// round returned the parts list; when that list stands, the parts go on.
	// A fix round's hand-back (owner decision, adj 385) that is not spent also
	// goes on with its parts and does not run the lead's round again.
	if rec.Split && len(rec.Parts) > 0 && (rec.Feedback == nil || pendingHandBack(rec)) {
		done, err := e.runParts(ctx, pend)
		if err != nil || !done {
			return err
		}
		return e.endImplement(ctx, rec)
	}
	who := "implementer"
	if rec.Split {
		who = "lead"
	}
	r := round{role: RoleImplementer, lead: rec.Split, n: rec.Round, state: runrec.StateImplement, task: rec.Item + " " + who, resumeFrom: []string{RoleImplementer}}
	if rec.Feedback == nil {
		status, leftover := e.leftoverChanges(ctx, rec)
		r.sections = []BriefSection{{Title: "Round", Body: firstRoundBody(rec.Item, status, leftover)}}
		// S1385: name the product paths an earlier run already committed on the slice branch.
		if body := committedBranchBody(e.committedChanges(ctx, rec)); body != "" {
			r.sections = append(r.sections, BriefSection{Title: "Committed work", Body: body})
		}
	} else {
		r.task = fmt.Sprintf("%s %s fix round %d", rec.Item, who, rec.Round-1)
		r.sections = []BriefSection{
			{Title: "Round", Body: fmt.Sprintf("This is fix round %d. The slice is already started; do not start it again.", rec.Round-1)},
			e.feedbackSection(ctx, rec.Feedback),
		}
		if rec.Split && len(rec.Parts) > 0 {
			r.sections = append(r.sections, handBackSection(rec.Parts))
		}
		// S1808: the results of the Test run lines the previous round asked for. A split run's rounds are not read.
		if !rec.Split {
			s, err := e.testRunsSection(rec)
			if err != nil {
				return e.pauseError(r, "test runs: "+err.Error())
			}
			if s != nil {
				r.sections = append(r.sections, *s)
			}
		}
	}
	// S1553: name a missing changelog entry before the gate's check (S332) fails it.
	if s := e.changelogSection(ctx, rec); s != nil {
		r.sections = append(r.sections, *s)
	}
	out, err := e.runRound(ctx, r, pend)
	if err != nil || !out.ok {
		return err
	}
	// S1808: run the Check rows this round's report asks for, outside the sandbox. A split run's lead is not read.
	if !rec.Split {
		if err := e.runTestRequests(ctx, rec, out.text); err != nil {
			return err
		}
	}
	if rec.Split && rec.Feedback != nil && len(rec.Parts) > 0 {
		back, err := parseHandBack(out.text, rec.Parts)
		if err != nil {
			return e.pauseError(r, "hand back: "+err.Error())
		}
		if len(back) > 0 {
			if err := e.run.Update(func(rr *runrec.Record) {
				for i := range rr.Parts {
					if text, ok := back[rr.Parts[i].ID]; ok {
						rr.Parts[i].Done, rr.Parts[i].HandBack = false, text
					}
				}
			}); err != nil {
				return err
			}
			done, err := e.runParts(ctx, nil)
			if err != nil || !done {
				return err
			}
		}
	}
	if rec.Split && rec.Feedback == nil {
		parts, err := e.planParts(ctx, rec, out.text)
		if err != nil {
			return e.pauseError(r, "parts list: "+err.Error())
		}
		if len(parts) > 0 {
			if err := e.run.Update(func(rr *runrec.Record) { rr.Parts = parts }); err != nil {
				return err
			}
			done, err := e.runParts(ctx, nil)
			if err != nil || !done {
				return err
			}
		}
	}
	return e.endImplement(ctx, rec)
}

// endImplement records the content fingerprint of the tree the implement state
// left, on the implementer's (the lead's) record of the round, and moves to the
// checks.
func (e *Engine) endImplement(ctx context.Context, rec runrec.Record) error {
	fingerprint, err := e.treeContent(ctx, rec.Worktree)
	if err != nil {
		return e.pause(runrec.Pending{Kind: runrec.PendingError, State: runrec.StateImplement, Reason: "worktree fingerprint: " + err.Error()})
	}
	if err := e.run.Update(func(rr *runrec.Record) {
		for i := len(rr.Roles) - 1; i >= 0; i-- {
			if rr.Roles[i].Role == RoleImplementer && rr.Roles[i].Round == rec.Round {
				rr.Roles[i].TreeSHA256 = fingerprint
				break
			}
		}
	}); err != nil {
		return err
	}
	return e.run.Update(func(rr *runrec.Record) { rr.Feedback = nil; rr.State = runrec.StateChecks })
}

// emptyRoundLine is the one line of the checks log of an empty round (S1452).
const emptyRoundLine = "ork: the implementer round changed no file outside .slicer/, decisions/ and landed-changed/ against the base; no check, review or gate ran. Make the slice's changes."

// emptyRound says no path is outside the tracking paths the run writes on its
// own: .slicer/, decisions/ and landed-changed/ (S1452). engineOnlyDiff treats
// .slicer/ and landed-changed/ as tracking too; decisions/ is added here.
func emptyRound(paths []string) bool {
	for _, p := range paths {
		if !strings.HasPrefix(p, ".slicer/") && !strings.HasPrefix(p, "decisions/") && !strings.HasPrefix(p, "landed-changed/") {
			return false
		}
	}
	return true
}

// trackingOnlyFlag is the slice flag that declares tracking-only output. The
// owner decided on 2026-12-11 that it is set explicitly, not inferred from
// Files (S1786).
const trackingOnlyFlag = "tracking-only"

// trackingOnly reports whether the slice has the tracking-only flag. A failed
// read reports false, so the round keeps the empty-round path (S1786).
func (e *Engine) trackingOnly(ctx context.Context, rec runrec.Record) bool {
	root, err := e.slicerRoot(ctx, rec)
	if err != nil {
		return false
	}
	current, err := e.d.Slicer.Show(ctx, root, rec.Item)
	if err != nil {
		return false
	}
	for _, f := range current.Fields.Flags {
		if f == trackingOnlyFlag {
			return true
		}
	}
	return false
}

// prefixStrippedPaths removes the project prefix from branch paths, which
// branchPaths lists from the repository root. The second result is false when
// the prefix read fails, so the caller keeps the round check.
func (e *Engine) prefixStrippedPaths(ctx context.Context, rec runrec.Record, paths []string) ([]string, bool) {
	prefix, err := projectPrefixWith(ctx, e.d.gitBin(), e.proj.Path)
	if err != nil {
		return nil, false
	}
	if prefix == "" {
		return paths, true
	}
	stripped := make([]string, len(paths))
	for i, p := range paths {
		stripped[i] = strings.TrimPrefix(p, prefix)
	}
	return stripped, true
}

// emptyRoundBack returns a round that gets no check to the implementer with
// the given line as its feedback: an empty round (S1452) or a round touching
// none of the slice's Files paths (S1465). No check, reviewer, UI pass,
// architect or gate runs. The check record and the log let bumpRound see two
// such rounds of the same kind in a row as no progress.
func (e *Engine) emptyRoundBack(ctx context.Context, rec runrec.Record, command, line string) error {
	logName := fmt.Sprintf("checks-%d.log", rec.Round)
	text := line + "\n"
	logPath := filepath.Join(e.run.Dir(), logName)
	err := os.WriteFile(logPath, []byte(text), 0o600)
	if err == nil {
		err = os.Chmod(logPath, 0o600)
	}
	if err != nil {
		return e.pause(runrec.Pending{Kind: runrec.PendingError, State: runrec.StateChecks, Reason: "check log: " + err.Error()})
	}
	err = e.run.Update(func(r *runrec.Record) {
		r.Pending = nil
		r.Checks = append(r.Checks, runrec.CheckRecord{Round: rec.Round, Command: command, OK: false, Log: logName, LogSHA256: fmt.Sprintf("%x", sha256.Sum256([]byte(text)))})
	})
	if err != nil {
		return err
	}
	return e.bumpRound(ctx, runrec.Feedback{Kind: "checks", File: logName}, line)
}

func (e *Engine) checks(ctx context.Context) error {
	rec := e.run.Snapshot()
	_, reportText := e.roundReport(rec, RoleImplementer)
	report, err := CheckReport(RoleImplementer, false, reportText)
	claim := ""
	if err == nil {
		claim = report.Refuted
	}
	// S1452: a round whose branch changed no file outside the tracking paths gets
	// no check, review or gate. A failed git read keeps the round check. A slice
	// flagged tracking-only passes with tracking changes only, checked by its Check
	// lines and review (S1786).
	paths, pathsErr := e.branchPaths(ctx, rec)
	if claim != "" {
		if pathsErr != nil {
			return e.pause(runrec.Pending{Kind: runrec.PendingError, State: runrec.StateChecks, Reason: "refuted claim: " + pathsErr.Error()})
		}
		if !emptyRound(paths) {
			return e.pause(runrec.Pending{Kind: runrec.PendingShape, State: runrec.StateImplement, Role: RoleImplementer, Round: rec.Round, Reason: "Refuted: requires an empty round"})
		}
		return e.run.Update(func(r *runrec.Record) { r.RefutedClaim = claim; r.State = runrec.StateReview })
	}
	if pathsErr == nil && emptyRound(paths) && !e.trackingOnly(ctx, rec) {
		return e.emptyRoundBack(ctx, rec, emptyRoundCommand, emptyRoundLine)
	}
	if pathsErr == nil && !emptyRound(paths) {
		// branchPaths lists paths from the repository root, so a project in a
		// subfolder has tracking paths the bare prefixes do not match. Classify
		// with the project prefix removed: a tracking-only flagged slice then
		// runs its round check as S1786 provides, and a failed prefix read
		// keeps the round check too.
		if stripped, ok := e.prefixStrippedPaths(ctx, rec, paths); ok && emptyRound(stripped) {
			if !e.trackingOnly(ctx, rec) {
				return e.emptyRoundBack(ctx, rec, emptyRoundCommand, emptyRoundLine)
			}
		} else if ok && !e.touchesSliceFiles(ctx, rec, paths) {
			return e.emptyRoundBack(ctx, rec, untouchedRoundCommand, untouchedRoundLine)
		}
	}
	run, paused, err := e.runChecks(ctx, rec, runrec.StateChecks, "checks", e.roundCommand())
	if paused || err != nil {
		return err
	}
	if !run.ok && run.staleOnly {
		// S1812 (*proposed*): the only red is stale renders, which the implementer
		// cannot clear from its sandbox. ork renders once and checks again; a
		// red result still goes on to the replay branch and a fix round.
		root, err := e.slicerRoot(ctx, rec)
		if err != nil {
			return e.pause(runrec.Pending{Kind: runrec.PendingError, State: runrec.StateChecks, Reason: "check directory: " + err.Error()})
		}
		if err := e.d.Slicer.Render(ctx, e.wr, root); err != nil {
			return e.pause(runrec.Pending{Kind: runrec.PendingError, State: runrec.StateChecks, Reason: "slicer render: " + err.Error()})
		}
		run, paused, err = e.runChecks(ctx, rec, runrec.StateChecks, renderPrefix, e.roundCommand())
		if paused || err != nil {
			return err
		}
	}
	if !run.ok {
		// S655: the tree changed but the whole log is byte-identical to the
		// previous round's, which a real run would almost never print again. The
		// check runs once more before another implementer round is spent on it.
		// An unchanged tree with the same log pauses at once, in bumpRound.
		if now := e.run.Snapshot(); !noProgress(now) && sameCheckLog(now) {
			run, paused, err = e.runChecks(ctx, rec, runrec.StateChecks, replayPrefix, e.roundCommand())
			if paused || err != nil {
				return err
			}
		}
	}
	if !run.ok {
		return e.bumpRound(ctx, runrec.Feedback{Kind: "checks", File: run.log}, run.failure)
	}
	if e.needsFullCheck() && !run.full {
		// S285 (*proposed*): a green round check is not enough for review or the
		// gate. The full command runs once, under its own log name, so noProgress
		// still reads only the round checks' logs. S1151: a round check that ran
		// the check command already has nothing more to run.
		run, paused, err = e.runChecks(ctx, rec, runrec.StateChecks, "checks-full", e.proj.CheckCommand)
		if paused || err != nil {
			return err
		}
		if !run.ok {
			return e.bumpRound(ctx, runrec.Feedback{Kind: "checks", File: run.log}, run.failure)
		}
	}
	next := runrec.StateReview
	for _, r := range rec.Roles {
		if r.Role == RoleReviewer {
			next = e.beforeGate(rec) // accepted reviewer findings are fixed before the architect
		}
	}
	switch {
	case batchedMid(rec):
		next = runrec.StateGate // no reviewer, UI pass or architect (adj 1064)
	case batchedLast(rec) && gateFailedSinceReview(rec):
		next = runrec.StateReview // the fix is reviewed and gated again (adj 1065)
	case e.localFixSinceReview(rec):
		next = runrec.StateReview // the review runs again after a local fix round (adj 1098)
	}
	return e.run.Update(func(r *runrec.Record) { r.State = next })
}

// gateFailedSinceReview reports a gate FAIL that no reviewer has finished a
// round after. It reads the gate's own record, not the implementer's GateFail:
// that mark belongs to the vendor-chain walk, which a resume restarts.
func gateFailedSinceReview(rec runrec.Record) bool {
	for i := len(rec.Roles) - 1; i >= 0; i-- {
		switch r := rec.Roles[i]; {
		case r.Role == RoleReviewer && r.Exit == string(ExitOK):
			return false
		case r.Role == RoleGate && r.VerdictFail:
			return true
		}
	}
	return false
}

// checkRun is the outcome of one run of the project's checks.
type checkRun struct {
	ok        bool
	cmdOK     bool     // the project command passed or did not run
	staleOnly bool     // the whole red is stale renders: the command passed and slicer check reports only stale_render (S1812)
	problems  []string // slicer check problems as strings, set only when they are the whole slicer red (S910)
	attempts  int      // 2 when the project command was run again (S239)
	log       string   // the log's file name in the run directory
	failure   string   // last meaningful output line from the first failed check
	full      bool     // the check command ran in place of the round command, which asked for it (S1151)
}

// checkAttempts is how many times the project command ran for the check log
// of that name: 2 when it was run again (S239), 0 when the record has no such
// check or the command ran once.
func (e *Engine) checkAttempts(log string) int {
	for _, c := range e.run.Snapshot().Checks {
		if c.Log == log {
			return c.Attempts
		}
	}
	return 0
}

// checkFailureLine skips blank lines and standalone JSON closing punctuation.
func checkFailureLine(output string) string {
	lines := strings.Split(output, "\n")
	for i := len(lines) - 1; i >= 0; i-- {
		line := strings.TrimSpace(lines[i])
		switch line {
		case "", "}", "]", "},", "],":
			continue
		}
		return line
	}
	return "no failure output"
}

// itemID is the shape slicer allows for an item ID (slicer/src/slicer/ids.py ID_RE).
var itemID = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]*$`)

// problemItem is the item a `slicer check` problem names: the text before the
// first ": ", cut at " / " when a section follows ("ITEM: message" or
// "ITEM / SECTION: message"). It is "" for a problem with no item and for text
// that is not shaped like an item ID.
func problemItem(problem string) string {
	head, _, ok := strings.Cut(problem, ": ")
	if !ok {
		return ""
	}
	head, _, _ = strings.Cut(head, " / ")
	head = strings.TrimSpace(head)
	if !itemID.MatchString(head) {
		return ""
	}
	return head
}

// outsideProblems returns the slicer check problems a round check defers to
// the landing (adj 178, checks.outside-problems; S279), and the base branch.
// It defers only when every problem names an item other than the run's own,
// nothing else is red in the report, and the branch is behind its base branch,
// so that the landing merges the base in and re-checks. A problem that is not
// a string, a problem with no item, and any git error mean no deferral: the
// round is red. Git is read only when the report could defer. ork writes no
// git here.
func (e *Engine) outsideProblems(ctx context.Context, rec runrec.Record, sres *slicercli.CheckResult) (base string, problems []string) {
	if len(sres.Problems) == 0 || len(sres.StaleRender) > 0 || len(sres.StaleSync) > 0 || len(sres.OrphanRender) > 0 {
		return "", nil
	}
	for _, raw := range sres.Problems {
		// A problem that is not a string stays empty here and has no item.
		var p string
		_ = json.Unmarshal(raw, &p)
		item := problemItem(p)
		if item == "" || strings.EqualFold(item, rec.Item) {
			return "", nil
		}
		problems = append(problems, p)
	}
	out, err := e.gitRead(ctx, e.proj.Path, "symbolic-ref", "--short", "HEAD")
	base = strings.TrimSpace(out)
	if err != nil || base == "" {
		return "", nil
	}
	has, err := e.isAncestor(ctx, rec.Worktree, base, "HEAD")
	if err != nil || has {
		return "", nil
	}
	return base, problems
}

// roundCommand is the command of the checks after implementer rounds: the
// project's round check command when it names one, else its check command
// (S285, *proposed*). The check before review or the gate and the landing
// re-check run the check command.
func (e *Engine) roundCommand() string { return roundCommandOf(e.proj) }

func roundCommandOf(p registry.Project) string {
	if p.RoundCheckCommand != "" {
		return p.RoundCheckCommand
	}
	return p.CheckCommand
}

// needsFullCheck says a green round check is followed by a check with the
// check command: the project has both commands and they differ.
func (e *Engine) needsFullCheck() bool {
	return e.proj.CheckCommand != "" && e.roundCommand() != e.proj.CheckCommand
}

// checkCommandFor is the command the check that wrote the log ran, as
// recorded; the project's check command when the record has no such check.
func (e *Engine) checkCommandFor(log string) string {
	for _, c := range e.run.Snapshot().Checks {
		if c.Log == log && c.Command != "" && c.Command != slicerCheckCommand {
			return c.Command
		}
	}
	return e.proj.CheckCommand
}

// slicerCheckCommand is what a check row names when the project has no command.
const slicerCheckCommand = "slicer check --json"

// outputAsksFor says the check output asks the user to run command (S1151, adj
// 1281): a line, with trailing spaces and a final period removed, ends with
// "run " and the command, and "run" starts the line or follows a space. A
// longer command that only begins with command does not match.
func outputAsksFor(output, command string) bool {
	if command == "" {
		return false
	}
	ask := "run " + command
	for _, line := range strings.Split(output, "\n") {
		line = strings.TrimSuffix(strings.TrimRight(line, " "), ".")
		if !strings.HasSuffix(line, ask) {
			continue
		}
		if pre := strings.TrimSuffix(line, ask); pre == "" || strings.HasSuffix(pre, " ") {
			return true
		}
	}
	return false
}

// runChecks runs the command cmd (when it is not empty) and `slicer check` in
// the worktree, writes their output to PREFIX-ROUND.log in the run directory
// and records the result in checks[]. A tool that cannot run pauses the slice
// at state, and paused is true; the caller returns err then.
func (e *Engine) runChecks(ctx context.Context, rec runrec.Record, state, prefix, cmd string) (run checkRun, paused bool, err error) {
	start := e.d.now()
	defer e.beginWork(prefix, nil)()
	check := e.d.Check
	if check == nil {
		check = checkFuncFor(e.proj.Path) // S1829: ROOT/.tools/node/bin first on PATH when it exists
	}
	timeout := time.Duration(e.proj.CheckMinutes) * time.Minute
	if timeout <= 0 {
		timeout = 10 * time.Minute
	}
	pauseWith := func(reason string) (checkRun, bool, error) {
		return checkRun{}, true, e.pause(runrec.Pending{Kind: runrec.PendingError, State: state, Reason: reason})
	}
	ok := true
	failure := ""
	attempts, flaky := 0, false
	var flakyTests []string
	var baseRed []string
	var baseCommit, baseLog string
	var treeKey string
	var fellBack bool // the round command asked for the check command, which ran instead (S1151)
	var log strings.Builder
	if cmd != "" {
		// S293: the command runs in the project's own folder of the worktree.
		// A project at the repository root has the worktree root; a project in
		// a subfolder (a monorepo) says so in the log, once per run.
		dir, err := e.CheckDir(ctx, e.proj.Path, rec.Worktree)
		if err != nil {
			return pauseWith("check directory: " + err.Error())
		}
		where := ""
		if rel, err := filepath.Rel(rec.Worktree, dir); err == nil && rel != "." {
			where = "(in " + filepath.ToSlash(rel) + ")\n"
		}
		// S1555 (*proposed*): the tree the command is about to run on, so a slice
		// row can reuse the result. A run in a subfolder is never reused, and
		// neither is one whose key cannot be read.
		if dir == rec.Worktree {
			treeKey, _ = e.checkTreeKey(ctx, rec.Worktree) // "" on an error
		}
		res, err := check(ctx, dir, cmd, timeout)
		if err != nil {
			return pauseWith("check command: " + err.Error())
		}
		// S1641 (*proposed*): a tool the daemon cannot find pauses the run; it
		// spends no round and is not run again.
		if res.MissingTool != "" {
			return pauseWith("check command: " + MissingToolReason(res.MissingTool, missingToolDetail(res.Output)))
		}
		fmt.Fprintf(&log, "$ %s\n%s%s\n", cmd, where, checkLogOutput(res.Output))
		// S1151 (adj 1281, checks.round-full-fallback): a round command that exits
		// 2 and asks for the project check command is replaced by one run of that
		// command, and its result decides the round. The round command is not run
		// again, and the S239 rerun below is of the check command.
		if e.proj.CheckCommand != "" && cmd != e.proj.CheckCommand && res.ExitCode == 2 && outputAsksFor(res.Output, e.proj.CheckCommand) {
			cmd, fellBack = e.proj.CheckCommand, true
			res, err = check(ctx, dir, cmd, timeout)
			if err != nil {
				return pauseWith("check command: " + err.Error())
			}
			if res.MissingTool != "" {
				return pauseWith("check command: " + MissingToolReason(res.MissingTool, missingToolDetail(res.Output)))
			}
			fmt.Fprintf(&log, "\n$ %s\n%s%s\n", cmd, where, checkLogOutput(res.Output))
		}
		// S239: an exit failure is run once more before a round is spent on
		// it, because load or a flaky test can fail a run that is fine. A
		// timeout is not run again. The rerun is of the project command only,
		// never of `slicer check`; the check after a render (S1812) is a
		// separate run.
		if !res.OK && !res.TimedOut && ctx.Err() == nil {
			again, err := check(ctx, dir, cmd, timeout)
			if err != nil {
				return pauseWith("check command: " + err.Error())
			}
			if again.MissingTool != "" {
				return pauseWith("check command: " + MissingToolReason(again.MissingTool, missingToolDetail(again.Output)))
			}
			attempts, flaky = 2, again.OK
			fmt.Fprintf(&log, "\n$ %s%s\n%s%s\n", cmd, rerunMarker, where, checkLogOutput(again.Output))
			res = again
			// S701: tests that failed in both runs, in packages the diff does not
			// touch, run once alone. A pass alone makes the command green.
			if !again.OK && !again.TimedOut && ctx.Err() == nil {
				names, green, err := e.rerunAlone(ctx, rec, check, dir, where, cmd, timeout, again.Output, &log)
				if err != nil {
					return pauseWith("check command: " + err.Error())
				}
				if green {
					res.OK, flaky, flakyTests = true, true, names
				}
			}
		}
		ok = res.OK
		if !res.OK {
			failure = checkFailureLine(res.Output)
		}
		// S865 (adj 878): a round check still red on tests whose files are
		// outside the slice Files list runs them once on the merge base. The
		// replay check and the landing re-check do not.
		if !res.OK && !res.TimedOut && ctx.Err() == nil && state == runrec.StateChecks && prefix != replayPrefix {
			baseRed, baseCommit, baseLog = e.baseRerun(ctx, rec, check, dir, cmd, timeout, res.Output)
		}
	}
	cmdOK := ok
	var problems []string
	root, rootErr := e.slicerRoot(ctx, rec)
	if rootErr != nil {
		return pauseWith("check directory: " + rootErr.Error())
	}
	sres, err := e.d.Slicer.Check(ctx, root)
	if err != nil {
		return pauseWith("slicer check: " + err.Error())
	}
	var base string
	var deferred []string
	if !sres.OK {
		if state == runrec.StateLand && len(sres.Problems) > 0 && len(sres.StaleRender) == 0 && len(sres.StaleSync) == 0 && len(sres.OrphanRender) == 0 {
			for _, raw := range sres.Problems {
				var p string
				if json.Unmarshal(raw, &p) != nil || strings.TrimSpace(string(raw)) == "null" {
					problems = nil
					break
				}
				problems = append(problems, p)
			}
		}
		// Only a round check defers: the landing re-check, which runs after
		// the merge, decides these problems.
		if state == runrec.StateChecks {
			base, deferred = e.outsideProblems(ctx, rec, sres)
		}
		if len(deferred) == 0 {
			if ok {
				failure = checkFailureLine(sres.Output)
			}
			ok = false
		}
	}
	// S1812: the whole red is stale renders, so checks() renders and checks again.
	staleOnly := state == runrec.StateChecks && cmdOK && !sres.OK && len(sres.StaleRender) > 0 && len(sres.Problems) == 0 && len(sres.StaleSync) == 0 && len(sres.OrphanRender) == 0
	// S1516 (*proposed*): keep the slicer check --json output whole, so
	// withoutSlicerWarnings can parse it and briefs leave its warnings out.
	fmt.Fprintf(&log, "\n$ slicer check --json\n%s\n", sres.Output)
	for _, p := range deferred {
		fmt.Fprintf(&log, "deferred to land (branch behind %s): %s\n", base, p)
	}
	// S1561 (*proposed*): a round check is also red when a Go test the slice's
	// Failing tests names is declared in no _test.go file of the worktree. The
	// replay of the round check and the check after a render are asked too, so
	// neither can pass what the round check failed. The full check, the landing
	// re-check, and a slice that cannot be read are not asked. The named-test
	// and Check-path lines below are Go worktrees only; a worktree without a
	// go.mod is still asked for the missing (new) files of S1558.
	if state == runrec.StateChecks && (prefix == "checks" || prefix == replayPrefix || prefix == renderPrefix) {
		if root, err := e.slicerRoot(ctx, rec); err == nil {
			if raw, err := e.d.Slicer.ShowRaw(ctx, root, rec.Item); err == nil {
				if isGoWorktree(rec.Worktree) {
					for _, name := range missingNamedTests(rec.Worktree, failingTestNames(string(raw))) {
						line := fmt.Sprintf("Failing tests names %s, which no _test.go file in the worktree declares.", name)
						fmt.Fprintf(&log, "\n%s\n", line)
						ok = false
						staleOnly = false
						if failure == "" {
							failure = line
						}
					}
					// S1428, adj 1421: a ./ or ../ package or file argument of a
					// Check row that the worktree lacks is red too. A folder that cannot be
					// read is not asked, as for an unreadable slice.
					if dir, err := e.CheckDir(ctx, e.proj.Path, rec.Worktree); err == nil {
						for _, miss := range missingCheckPaths(string(raw), rec.Worktree, dir) {
							line := fmt.Sprintf("Check path %s does not exist in the worktree (%s).", miss.path, miss.command)
							fmt.Fprintf(&log, "\n%s\n", line)
							ok = false
							staleOnly = false
							if failure == "" {
								failure = line
							}
						}
					}
				}
				// S1558: a path the Files section marks (new) that does not
				// exist in the project folder is red too, with or without a
				// go.mod. A folder that cannot be read adds no line.
				if dir, err := e.CheckDir(ctx, e.proj.Path, rec.Worktree); err == nil {
					for _, path := range missingNewFiles(dir, string(raw)) {
						line := fmt.Sprintf("Files lists %s as (new), but it does not exist in the worktree.", path)
						fmt.Fprintf(&log, "\n%s\n", line)
						ok = false
						staleOnly = false
						if failure == "" {
							failure = line
						}
					}
				}
				// S1757 (*proposed*): a Check section naming this slice as
				// a parent is red when slicer lists no child under it, with
				// or without a go.mod. A failed list is logged, never red.
				if requiresChildItems(string(raw), rec.Item) {
					if children, err := e.d.Slicer.ListAllChildren(ctx, root, rec.Item); err != nil {
						fmt.Fprintf(&log, "\ncould not run: slicer list --parent %s: %s\n", rec.Item, err)
					} else if len(children) == 0 {
						line := fmt.Sprintf("Check requires child items with parent %s, but slicer list shows none; file them in the worktree with slicer add --parent %s.", rec.Item, rec.Item)
						fmt.Fprintf(&log, "\n%s\n", line)
						ok = false
						staleOnly = false
						if failure == "" {
							failure = line
						}
					}
				}
			}
		}
	}

	// S1388 (*proposed*): a round check in a Go worktree is also red when gofmt -l
	// lists a changed Go file. The replay and the check after a render are asked
	// too. The full check, the landing re-check and a worktree without a go.mod
	// file are not asked. A gofmt that cannot run is logged and never pauses.
	if state == runrec.StateChecks && (prefix == "checks" || prefix == replayPrefix || prefix == renderPrefix) && isGoWorktree(rec.Worktree) {
		listed, reason := e.goFmtLists(ctx, rec, check, timeout)
		if reason != "" {
			fmt.Fprintf(&log, "\ncould not run: %s\n", reason)
		}
		for _, file := range listed {
			line := fmt.Sprintf("gofmt -l lists %s; run gofmt -w on it.", file)
			fmt.Fprintf(&log, "\n%s\n", line)
			ok = false
			staleOnly = false
			if failure == "" {
				failure = line
			}
		}
	}

	// S1406 (*proposed*), adj 1398: a round check in a Go worktree is also red when the
	// Windows or Darwin vet fails for a changed Go file that is build-constrained and
	// the same vet passes on the merge base. A vet that fails there too is advisory.
	// The replay and the check after a render are asked too. A vet that cannot run is
	// logged and never pauses the run or turns the round red.
	if state == runrec.StateChecks && (prefix == "checks" || prefix == replayPrefix || prefix == renderPrefix) && isGoWorktree(rec.Worktree) {
		vets := e.crossOSVetFails(ctx, rec, check, timeout)
		if ctx.Err() != nil {
			// A cancelled run records no row, and its state stays checks (S1406).
			return checkRun{}, false, ctx.Err()
		}
		for _, vet := range vets {
			switch {
			case vet.reason != "":
				fmt.Fprintf(&log, "\ncould not run: %s\n", vet.reason)
			case vet.advisory:
				fmt.Fprintf(&log, "\nadvisory: GOOS=%s go vet ./... also fails on the merge base; the round is not red for it (adj 1398).\n", vet.goos)
			default:
				fmt.Fprintf(&log, "\n$ GOOS=%s go vet ./...\n%s\n", vet.goos, tail(vet.output, 30000))
				line := fmt.Sprintf("GOOS=%s go vet ./... fails; fix the build for that OS.", vet.goos)
				fmt.Fprintf(&log, "%s\n", line)
				ok = false
				staleOnly = false
				if failure == "" {
					failure = line
				}
			}
		}
	}

	// S1839 (adj 1578): in a Go worktree with node-gated tests, each check log
	// says whether node is on the check PATH and names those tests. Information
	// only: it never changes ok, failure or staleOnly, and never pauses.
	if state == runrec.StateChecks && cmd != "" && isGoWorktree(rec.Worktree) {
		if line := e.nodeGatedLine(ctx, rec.Worktree, check, timeout); line != "" {
			fmt.Fprintf(&log, "\n%s\n", line)
		}
	}

	// S1197, adj 979: the project's slicer_check_command runs in the worktree and
	// its output is logged for the reviewer. It never changes ok, failure, cmdOK,
	// problems or deferred, never pauses and is never rerun: the installed slicer
	// check above stays the gate. It is written after the gofmt and missing-test
	// lines (S1412), so its advisory section ends the log and cuts none of them.
	if sc := e.proj.SlicerCheckCommand; sc != "" {
		fmt.Fprintf(&log, "\n$ %s%s\n", sc, slicerCheckMarker)
		if res, err := check(ctx, rec.Worktree, sc, timeout); err != nil {
			fmt.Fprintf(&log, "could not run: %v\n", err)
		} else {
			fmt.Fprintf(&log, "%s\n", tail(res.Output, 30000))
			if !res.OK {
				log.WriteString("exit: not zero\n")
			}
			if res.TimedOut {
				log.WriteString("timed out\n")
			}
		}
	}

	logName := fmt.Sprintf("%s-%d.log", prefix, rec.Round)
	logPath := filepath.Join(e.run.Dir(), logName)
	err = os.WriteFile(logPath, []byte(log.String()), 0o600)
	if err == nil {
		err = os.Chmod(logPath, 0o600)
	}
	if err != nil {
		return pauseWith("check log: " + err.Error())
	}
	command := cmd
	if command == "" {
		command = slicerCheckCommand
	}
	err = e.run.Update(func(r *runrec.Record) {
		r.Pending = nil
		seconds := int(e.d.now().Sub(start).Seconds())
		r.Checks = append(r.Checks, runrec.CheckRecord{Round: rec.Round, Command: command, OK: ok, Seconds: seconds, Log: logName, LogSHA256: fmt.Sprintf("%x", sha256.Sum256([]byte(log.String()))), Deferred: deferred, Attempts: attempts, Flaky: flaky, FlakyTests: flakyTests, BaseRed: baseRed, BaseCommit: baseCommit, BaseLog: baseLog, TreeSHA256: treeKey})
		if flaky {
			// The check's whole run time, retry included, is what the flake cost (S727).
			r.AddFriction(FrictionFlakyRetry, e.d.now(), seconds)
		}
	})
	return checkRun{ok: ok, cmdOK: cmdOK, staleOnly: staleOnly, problems: problems, attempts: attempts, log: logName, failure: failure, full: fellBack}, false, err
}

// goFmtLists runs gofmt -l on the changed Go files of the branch that still exist
// in the worktree (S1388, *proposed*) and returns the ones it lists. A branch
// whose changes cannot be read, or that changed no such file, runs nothing. reason
// says why gofmt could not run; it is "" when it ran.
func (e *Engine) goFmtLists(ctx context.Context, rec runrec.Record, check CheckFunc, timeout time.Duration) (listed []string, reason string) {
	files := e.changedGoFiles(ctx, rec)
	if len(files) == 0 {
		return nil, ""
	}
	quoted := make([]string, len(files))
	for i, file := range files {
		quoted[i] = shellQuoteWord(file)
	}
	res, err := check(ctx, rec.Worktree, "gofmt -l -- "+strings.Join(quoted, " "), timeout)
	switch {
	case err != nil:
		return nil, "gofmt: " + err.Error()
	case res.MissingTool != "":
		return nil, "gofmt: missing tool " + res.MissingTool
	case res.TimedOut:
		return nil, "gofmt: timed out"
	}
	want := make(map[string]bool, len(files))
	for _, file := range files {
		want[file] = true
	}
	for _, line := range strings.Split(res.Output, "\n") {
		if line = strings.TrimSpace(line); want[line] {
			listed = append(listed, line)
		}
	}
	return listed, ""
}

// changedGoFiles is the changed Go files of the branch that still exist in the
// worktree (S1388, S1406). A branch whose changes cannot be read gives nil.
func (e *Engine) changedGoFiles(ctx context.Context, rec runrec.Record) []string {
	paths, err := e.branchPaths(ctx, rec)
	if err != nil {
		return nil
	}
	var files []string
	for _, p := range paths {
		if !strings.HasSuffix(p, ".go") {
			continue
		}
		if _, err := os.Stat(filepath.Join(rec.Worktree, p)); err != nil {
			continue
		}
		files = append(files, p)
	}
	return files
}

// shellQuoteWord quotes s as one word for the shell that runs a check command
// (S1388, *proposed*).
func shellQuoteWord(s string) string {
	return "'" + strings.ReplaceAll(s, "'", `'"'"'`) + "'"
}

// crossOSVet is a GOOS vet of crossOSVetFails that did not pass in the worktree
// (S1406, *proposed*, adj 1398). It is red (output), advisory when the same vet also
// fails on the merge base, or could not run (reason).
type crossOSVet struct {
	goos     string
	output   string // the worktree output of a red vet
	reason   string // why a vet could not run, on the worktree or the merge base; "" otherwise
	advisory bool   // the vet fails on the merge base too: logged, not red
}

// goosFileSuffixes are the file name endings that Go builds only for some OSes
// (S1406, *proposed*).
var goosFileSuffixes = []string{
	"_windows.go", "_darwin.go", "_linux.go", "_freebsd.go", "_netbsd.go", "_openbsd.go",
	"_dragonfly.go", "_solaris.go", "_aix.go", "_plan9.go", "_js.go", "_android.go",
	"_illumos.go", "_ios.go", "_wasip1.go",
}

// buildConstrained reports whether the Go file path of worktree is constrained to
// some OSes: its name ends in one of goosFileSuffixes, or a //go:build or // +build
// line comes before its package clause (S1406, *proposed*). A file that cannot be
// read is not constrained.
func buildConstrained(worktree, path string) bool {
	for _, suffix := range goosFileSuffixes {
		if strings.HasSuffix(path, suffix) {
			return true
		}
	}
	text, err := os.ReadFile(filepath.Join(worktree, path))
	if err != nil {
		return false
	}
	for _, line := range strings.Split(string(text), "\n") {
		if strings.HasPrefix(line, "package ") {
			return false
		}
		if strings.HasPrefix(line, "//go:build ") || strings.HasPrefix(line, "// +build ") {
			return true
		}
	}
	return false
}

// crossOSVetFails runs `GOOS=windows go vet ./...` and then `GOOS=darwin go vet ./...`
// in the worktree when a changed Go file that still exists is build-constrained
// (S1406, *proposed*). A vet that fails there runs once more on the merge base, in a
// detached checkout that the first such failure makes: the round is red for it only
// when the same vet passes on the merge base, and it is advisory when that vet fails
// too (adj 1398). It returns the vets that are red, advisory or could not run, in
// order. A branch whose changes cannot be read, or that changed no constrained file,
// runs nothing. It stops once ctx is cancelled.
func (e *Engine) crossOSVetFails(ctx context.Context, rec runrec.Record, check CheckFunc, timeout time.Duration) []crossOSVet {
	constrained := false
	for _, file := range e.changedGoFiles(ctx, rec) {
		if buildConstrained(rec.Worktree, file) {
			constrained = true
			break
		}
	}
	if !constrained {
		return nil
	}
	var out []crossOSVet
	var baseDir string
	var removeBase func()
	var baseErr error
	baseTried := false
	defer func() {
		if removeBase != nil {
			removeBase()
		}
	}()
	for _, goos := range []string{"windows", "darwin"} {
		cmd := "GOOS=" + goos + " go vet ./..."
		res, err := check(ctx, rec.Worktree, cmd, timeout)
		if ctx.Err() != nil {
			break
		}
		if reason := vetCouldNotRun(goos, "", res, err); reason != "" {
			out = append(out, crossOSVet{goos: goos, reason: reason})
			continue
		}
		if res.OK {
			continue
		}
		if !baseTried {
			baseTried = true
			baseDir, removeBase, baseErr = e.crossOSBase(ctx, rec)
		}
		if baseErr != nil {
			out = append(out, crossOSVet{goos: goos, reason: fmt.Sprintf("GOOS=%s go vet on the merge base: checkout: %v", goos, baseErr)})
			continue
		}
		baseRes, err := check(ctx, baseDir, cmd, timeout)
		if ctx.Err() != nil {
			break
		}
		if reason := vetCouldNotRun(goos, " on the merge base", baseRes, err); reason != "" {
			out = append(out, crossOSVet{goos: goos, reason: reason})
			continue
		}
		if baseRes.OK {
			out = append(out, crossOSVet{goos: goos, output: res.Output})
		} else {
			out = append(out, crossOSVet{goos: goos, advisory: true})
		}
	}
	return out
}

// crossOSBase checks the merge base out at a detached worktree under the run's tmp
// directory, for the cross-OS vets that fail in the worktree (S1406, adj 1398). It
// returns the checkout's directory and the func that removes it. A checkout that an
// earlier round left is removed first, as baseSlicerProblems does.
func (e *Engine) crossOSBase(ctx context.Context, rec runrec.Record) (string, func(), error) {
	mergeBase, _, err := e.branchChange(ctx, rec)
	if err != nil {
		return "", nil, err
	}
	if mergeBase == "" {
		return "", nil, errors.New("no merge base")
	}
	dir := filepath.Join(e.run.Dir(), "tmp", fmt.Sprintf("cross-os-base-%d", rec.Round))
	if _, err := os.Stat(dir); err == nil {
		_, _ = e.gitWrite(ctx, rec.Worktree, "worktree", "remove", "--force", dir)
		if err := os.RemoveAll(dir); err != nil {
			return "", nil, err
		}
	}
	if _, err := e.gitWrite(ctx, rec.Worktree, "worktree", "add", "--detach", dir, mergeBase); err != nil {
		return "", nil, err
	}
	remove := func() {
		_, _ = e.gitWrite(context.WithoutCancel(ctx), rec.Worktree, "worktree", "remove", "--force", dir)
	}
	return dir, remove, nil
}

// vetCouldNotRun is why a cross-OS vet could not run, or "" when it ran. where is
// " on the merge base" for the vet of the merge base checkout, and "" in the worktree.
func vetCouldNotRun(goos, where string, res CheckOutput, err error) string {
	prefix := "GOOS=" + goos + " go vet" + where + ": "
	switch {
	case err != nil:
		return prefix + err.Error()
	case res.MissingTool != "":
		return prefix + "missing tool " + res.MissingTool
	case res.TimedOut:
		return prefix + "timed out"
	}
	return ""
}

// rerunAlone is the focused rerun of S701 and S746. output is the second full
// run of the project command, which failed. It runs the failing tests alone
// once, package by package, when cmd is a plain `go test`, every failure in
// output is a plain test failure, the diff changed no go.mod, go.sum or
// go.work, and the listing of each failing package (`go list -test -deps`)
// names a directory of the worktree. Each run is written to log under the
// aloneMarker heading. When a changed path lies in the directory of a failing
// package or of a package it imports, each failing package then also runs whole
// once, under the packageMarker heading (adj 785). green is true, with the tests
// that passed alone, when every run passed; any other outcome leaves the round
// as the second full run left it. A check that cannot run is returned as err.
func (e *Engine) rerunAlone(ctx context.Context, rec runrec.Record, check CheckFunc, dir, where, cmd string, timeout time.Duration, output string, log *strings.Builder) (names []string, green bool, err error) {
	pkgs, ok := failedTestsByPackage(output)
	if !ok {
		return nil, false, nil
	}
	focused := make([]string, len(pkgs))
	whole := make([]string, len(pkgs))
	for i, p := range pkgs {
		if focused[i], ok = focusedCommand(cmd, p.Package, p.Tests); !ok {
			return nil, false, nil
		}
		if whole[i], ok = packageCommand(cmd, p.Package); !ok {
			return nil, false, nil
		}
	}
	changed, gitErr := e.branchPaths(ctx, rec)
	if gitErr != nil {
		return nil, false, nil
	}
	for _, p := range changed {
		switch filepath.Base(p) {
		case "go.mod", "go.sum", "go.work":
			return nil, false, nil
		}
	}
	roots := []string{rec.Worktree}
	if real, err := filepath.EvalSymlinks(rec.Worktree); err == nil && real != rec.Worktree {
		roots = append(roots, real)
	}
	reachedAny := false
	for _, p := range pkgs {
		res, err := check(ctx, dir, "go list -test -deps -f '{{.Dir}}' "+p.Package, timeout)
		if err != nil {
			return nil, false, err
		}
		if !res.OK {
			return nil, false, nil
		}
		inside, reached := packageReach(res.Output, roots, changed)
		if !inside {
			return nil, false, nil
		}
		reachedAny = reachedAny || reached
	}
	for i, command := range focused {
		if ctx.Err() != nil {
			return nil, false, nil
		}
		res, err := check(ctx, dir, command, timeout)
		if err != nil {
			return nil, false, err
		}
		fmt.Fprintf(log, "\n$ %s%s\n%s%s\n", command, aloneMarker, where, checkLogOutput(res.Output))
		if !res.OK {
			return nil, false, nil
		}
		names = append(names, pkgs[i].Tests...)
	}
	if !reachedAny {
		return names, true, nil
	}
	// S746 (adj 785): the diff reaches a failing package, so each failing
	// package also runs whole, alone, once. The round is green only when both
	// the tests alone and the packages alone passed.
	for _, command := range whole {
		if ctx.Err() != nil {
			return nil, false, nil
		}
		res, err := check(ctx, dir, command, timeout)
		if err != nil {
			return nil, false, err
		}
		fmt.Fprintf(log, "\n$ %s%s\n%s%s\n", command, packageMarker, where, checkLogOutput(res.Output))
		if !res.OK {
			return nil, false, nil
		}
	}
	return names, true, nil
}

// packageReach reads the output of `go list -deps -f '{{.Dir}}'`, one
// directory a line. inside is true when the listing names at least one
// directory under a worktree root; a listing with none cannot be judged. reached
// is true when a changed path (relative to a worktree root) lies in a listed
// directory under a root.
func packageReach(listing string, roots, changed []string) (inside, reached bool) {
	for _, dir := range strings.Split(listing, "\n") {
		dir = strings.TrimSpace(dir)
		if dir == "" {
			continue
		}
		dir = filepath.Clean(dir)
		for _, root := range roots {
			if dir != root && !strings.HasPrefix(dir, root+string(filepath.Separator)) {
				continue
			}
			inside = true
			for _, p := range changed {
				if abs := filepath.Join(root, p); strings.HasPrefix(abs, dir+string(filepath.Separator)) {
					reached = true
				}
			}
		}
	}
	return inside, reached
}

// latestReport returns the newest report of a role, with its name.
func (e *Engine) latestReport(rec runrec.Record, role string) (name, text string) {
	for i := len(rec.Roles) - 1; i >= 0; i-- {
		if r := rec.Roles[i]; r.Role == role && r.Report != "" {
			if b, err := clirun.ReadRegularFile(filepath.Join(e.run.Dir(), r.Report)); err == nil {
				return strings.TrimSuffix(r.Report, ".md"), string(b)
			}
		}
	}
	return "", ""
}

func (e *Engine) review(ctx context.Context) error {
	pend := e.takePending()
	rec := e.run.Snapshot()
	rounds := []round{{role: RoleReviewer, n: rec.Round, state: runrec.StateReview, task: rec.Item + " reviewer",
		sections: []BriefSection{{Title: "Review", Body: "Review the slice's diff in the worktree. Run `ork api changed` before `git diff` or `git show`. It prints the branch's changed files and the changed functions and tests by name and line range. You may not change the tree. " + implementerReportPointer, CitesEarlier: true}}}}
	// S1745: a re-run reviewer works from the owner's answer, not the claim.
	if rec.RefutedClaim != "" && !roundAnswered(rec) {
		rounds[0].sections = append(rounds[0].sections, BriefSection{Title: "Refuted claim", Body: rec.RefutedClaim + "\n\nVerify this claim against the code. Only if it holds, write `Refuted: WHY` in your report; otherwise report findings as usual."})
	}
	// S1824, adj 1104: the reviewer checks each deviation the implementer stated.
	_, implementerText := e.latestReport(rec, RoleImplementer)
	if section := deviationsSection(implementerText); section != nil {
		rounds[0].sections = append(rounds[0].sections, *section)
	}
	if section := deferredSection(rec.Checks, false); section != nil {
		rounds[0].sections = append(rounds[0].sections, *section)
	}
	rounds[0].sections = append(rounds[0].sections, e.directionSection(ctx, rec))
	if _, ok := lineup(rec.Lineup, RoleUI); ok {
		ui, cliPaths, err := e.touchesUI(ctx, rec)
		if err != nil {
			return e.pause(runrec.Pending{Kind: runrec.PendingError, State: runrec.StateReview, Reason: "slicer show: " + err.Error()})
		}
		// A diff that changes only internal/engine files and docs (brief or prompt
		// text) changes no screen, so no UI round runs (S987, adj 921). A diff
		// with no file outside the tracking paths also runs no UI pass (S1450,
		// adj 1438). A diff that cannot be read keeps the UI round.
		var mergeBase string
		var paths []string
		var pathsErr error
		if ui {
			mergeBase, paths, pathsErr = e.branchChange(ctx, rec)
			if pathsErr == nil && (engineOnlyDiff(paths) || emptyRound(paths)) {
				ui = false
			}
		}
		if ui {
			sections := []BriefSection{{Title: "UI pass", Body: "The slice touches the UI. Check the screens the diff adds or changes, beside the reviewer, who checks the rest of the diff (adj 165). Use `git status` and `git diff`; you may not change the tree. " + implementerReportPointer, CitesEarlier: true}}
			cliRender, tuiRender := renderTestsIn(rec.Worktree)
			// A diff that cannot be read adds no section and does not pause: the
			// round is built as it was before S584.
			if pathsErr == nil {
				switch {
				case onlyTUITestFiles(paths):
					sections = append(sections, BriefSection{Title: uiNoRendersTitle, Body: "The diff changes only `_test.go` files under `internal/tui`, so no view, golden file or doc changed.\n\nNo renders are expected: write no files in the renders directory.\n\nSay so in your report, naming the changed files, and write \"nothing\" for each empty section."})
				case onlyCLITestAndDocFiles(paths):
					sections = append(sections, BriefSection{Title: uiNoRendersCLITitle, Body: "The diff changes only `_test.go` files under `internal/cli` and docs, so no view or golden file changed.\n\nNo renders are expected: write no files in the renders directory.\n\nSay so in your report, naming the changed files, and write \"nothing\" for each empty section."})
				case onlyTestAndDocFiles(paths):
					sections = append(sections, BriefSection{Title: uiNoRendersTestsTitle, Body: "The diff changes only `_test.go` files under `internal/cli` and `internal/tui` and docs, so no view or golden file changed.\n\nNo renders are expected: write no files in the renders directory.\n\nSay so in your report, naming the changed files, and write \"nothing\" for each empty section."})
				case cliOutputOnly(paths):
					body := uiIdenticalRendersBody
					if cliRender {
						body = uiIdenticalRendersCLIBody
					}
					sections = append(sections, BriefSection{Title: uiIdenticalRendersTitle, Body: body})
				case webDashboardOnly(paths):
					sections = append(sections, BriefSection{Title: uiWebDashboardTitle, Body: uiWebDashboardBody})
				}
			}
			// S1172, adj 1290: a diff that changes no TUI render code or golden file
			// keeps the TUI views as they were. The render request stays as it is.
			if pathsErr == nil && tuiRender && !onlyTUITestFiles(paths) && !onlyCLITestAndDocFiles(paths) && !onlyTestAndDocFiles(paths) && !webDashboardOnly(paths) && e.tuiViewsUnchanged(ctx, rec, mergeBase, paths) {
				sections = append(sections, BriefSection{Title: uiTUIUnchangedTitle, Body: uiTUIUnchangedBody})
			}
			// S1398, adj 1392: output strings a changed TUI source adds, with no
			// TUI fixture that shows them, are flagged for the UI pass only.
			if pathsErr == nil && tuiRender {
				if section := tuiFixturesSection(e.tuiChangeFor(ctx, rec, mergeBase, paths), tuiFixtureNames(rec.Worktree)); section != nil {
					sections = append(sections, *section)
				}
			}
			// The slice's own CLI source files name the fixtures that print their
			// output, whether or not the diff could be read (S678, adj 729). A diff
			// that cannot be read leaves the zero cliChange (S737).
			// The table comes from the worktree, so a fixture the slice maps is
			// named for its files, and from ork's own build when it cannot be read
			// (S1047, *proposed*).
			if cliRender && len(cliPaths) > 0 {
				table := worktreeCLIFixtureFiles(rec.Worktree)
				if table == nil {
					table = cliRenderFixtureFiles
				}
				sections = append(sections, cliFixturesSection(cliPaths, e.cliChangeFor(ctx, rec, cliPaths), table))
			}
			rounds = append(rounds, round{role: RoleUI, n: rec.Round, state: runrec.StateReview, task: rec.Item + " ui", sections: sections})
		}
	}

	// A role whose report already stands in this round is not run again after
	// a pause of the other role.
	var todo []round
	for _, r := range rounds {
		if !e.reviewDone(rec, pend, r.role) {
			todo = append(todo, r)
		}
	}
	// The reviewer and the UI pass run at the same time and neither waits for
	// the other. Each round ends its own way. The first pause is kept; a stop
	// overrides a pause. A sibling owner question is queued behind the first.
	// S1816: main's Files are copied once, before either round starts, so no
	// round changes the worktree during the other's read-only tree check.
	if len(todo) > 0 {
		e.resyncFiles(ctx, e.run.Snapshot())
	}
	for i := range todo {
		todo[i].concurrent = true
	}
	reviewCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	outs := make([]outcome, len(todo))
	errs := make([]error, len(todo))
	var wg sync.WaitGroup
	for i, r := range todo {
		wg.Add(1)
		go func() {
			defer wg.Done()
			p := pendFor(pend, r.role)
			if p == nil {
				p = answeredQuestion(rec, r.role)
			}
			outs[i], errs[i] = e.runRound(reviewCtx, r, p)
			if e.run.Snapshot().State == runrec.StateStopped {
				cancel()
			}
		}()
	}
	wg.Wait()
	stopped := e.run.Snapshot().State == runrec.StateStopped
	for i := range todo {
		if errs[i] != nil && !(stopped && ctx.Err() == nil && errors.Is(errs[i], context.Canceled)) {
			return errs[i]
		}
	}
	if stopped {
		return ctx.Err()
	}
	for i := range todo {
		if !outs[i].ok {
			return nil
		}
	}

	// Only the fix findings go to the fix round (adj 163). Owner and later
	// findings were kept, or asked, when each report was read.
	rec = e.run.Snapshot()
	revFile, revText := e.roundReport(rec, RoleReviewer)
	if rec.RefutedClaim != "" {
		rep, err := CheckReport(RoleReviewer, false, revText)
		// S1745: an owner answer on the round, or a fix finding in the report,
		// keeps the slice open. The claim is then cleared below and the report
		// is triaged as any other.
		if err == nil && rep.Refuted != "" && !roundAnswered(rec) && triaged(triage(revText, true)).Fix == "" {
			if err := e.d.Slicer.Retire(ctx, e.wr, e.proj.Path, rec.Item, "refuted (ork run "+rec.ID+"): "+rep.Refuted); err != nil {
				return e.pause(runrec.Pending{Kind: runrec.PendingError, State: runrec.StateReview, Reason: "slicer retire: " + err.Error()})
			}
			return e.stop(ctx, "retired: "+rep.Refuted)
		}
		if err := e.run.Update(func(r *runrec.Record) { r.RefutedClaim = "" }); err != nil {
			return err
		}
	}
	// Every report here was accepted by its round: its own shape, or the owner's
	// choice to keep owner findings that have no options (S298, *proposed*).
	rev := triaged(triage(revText, true))
	uiFile, uiText := e.roundReport(rec, RoleUI)
	ui := triaged(triage(uiText, true))
	// S1226, adj 1085, adj 1088, adj 1435: a claude-local or codex-local
	// implementer takes every finding of the round, as a cloud one does. A
	// round that took more than one finding ends with localFixNote, and the
	// review runs again after it (adj 1098).
	total := rev.FindingCount() + ui.FindingCount()
	vendor := ""
	if rows, i := rec.Lineup[RoleImplementer], currentEntry(rec, RoleImplementer, rec.Round); i < len(rows) {
		vendor = rows[i].Vendor
	}
	localNote := localFixVendor(vendor) && total > 1
	switch {
	case rev.Fix == "" && ui.Fix == "":
		if rec.RefutedClaim != "" {
			return e.bumpRound(ctx, runrec.Feedback{Kind: "findings", File: revFile})
		}
		return e.run.Update(func(rr *runrec.Record) { rr.State = e.beforeGate(rec) })
	case ui.Fix == "" && !rev.Tagged && !localNote:
		return e.bumpRound(ctx, runrec.Feedback{Kind: "findings", File: revFile})
	}
	// The findings of both reports reach the implementer in one fix round. A
	// report without tags goes in whole; one with tags, as its fix findings.
	var b strings.Builder
	if rev.Fix != "" {
		fmt.Fprintf(&b, "### Reviewer report (%s)\n\n%s\n\n", strings.TrimSuffix(revFile, ".md"), strings.TrimSpace(fixBody(rev, revText)))
	}
	if ui.Fix != "" {
		fmt.Fprintf(&b, "### UI pass report (%s)\n\n%s\n", strings.TrimSuffix(uiFile, ".md"), strings.TrimSpace(fixBody(ui, uiText)))
	}
	if localNote {
		return e.fixFindings(ctx, rec.Round, strings.TrimRight(b.String(), "\n")+"\n\n"+localFixNote+"\n")
	}
	return e.fixFindings(ctx, rec.Round, b.String())
}

// fixFindings writes the findings file of a review round and starts the fix
// round that reads it.
func (e *Engine) fixFindings(ctx context.Context, round int, body string) error {
	name := findingsFile(round)
	if err := os.WriteFile(filepath.Join(e.run.Dir(), name), []byte(body), 0o600); err != nil {
		return e.pause(runrec.Pending{Kind: runrec.PendingError, State: runrec.StateReview, Reason: "findings file: " + err.Error()})
	}
	return e.bumpRound(ctx, runrec.Feedback{Kind: "findings", File: name})
}

func findingsFile(round int) string { return fmt.Sprintf("findings-%d.md", round) }

// localFixNote ends the findings file of a claude-local or codex-local fix
// round that took more than one finding (adj 1435).
const localFixNote = "Fix every finding above (adj 1435). The reviewer reviews the whole diff again after this round."

// oneFindingLegacyNote ends the findings file of the one-finding round that
// adj 1085 made (S1226). It is read only, so a run in such a round when the
// daemon restarts is still reviewed again.
const oneFindingLegacyNote = "(adj 1085): fix this one only. The reviewer reviews the whole diff again after this round."

// localFixVendor says the implementer's fix round is one of the local ones
// that takes all its review findings and ends with localFixNote when there are
// more than one (adj 1085, adj 1088, adj 1435).
func localFixVendor(vendor string) bool {
	return vendor == "claude-local" || vendor == "codex-local"
}

// localFixSinceReview reports a fix round that took more than one finding and
// that no reviewer has finished a round after (S1226; adj 1098). The newest
// finished review's findings file ends with the note when it was such a round,
// so a red check round in between, or a restart, does not lose it.
func (e *Engine) localFixSinceReview(rec runrec.Record) bool {
	for i := len(rec.Roles) - 1; i >= 0; i-- {
		if r := rec.Roles[i]; r.Role == RoleReviewer && r.Exit == string(ExitOK) {
			b, err := clirun.ReadRegularFile(filepath.Join(e.run.Dir(), findingsFile(r.Round)))
			body := string(b)
			return err == nil && (strings.HasSuffix(body, localFixNote+"\n") || strings.HasSuffix(body, oneFindingLegacyNote+"\n"))
		}
	}
	return false
}

// triaged is t, or no findings when the report did not parse.
func triaged(t *Triaged, err error) *Triaged {
	if err != nil || t == nil {
		return &Triaged{}
	}
	return t
}

// fixBody is what a fix round reads of a report: the whole report when it
// carries no kind tags, else only its fix findings.
func fixBody(t *Triaged, text string) string {
	if t.Tagged {
		return t.Fix
	}
	return text
}

// roundAnswered reports whether an owner question of the current round has an
// answer (S1745).
func roundAnswered(rec runrec.Record) bool {
	for _, q := range rec.Questions {
		if q.Round == rec.Round && q.Answer != "" {
			return true
		}
	}
	return false
}

// answeredQuestion restores each parallel role's answer after queued questions
// have been answered, including across a daemon restart.
func answeredQuestion(rec runrec.Record, role string) *runrec.Pending {
	for i := len(rec.Questions) - 1; i >= 0; i-- {
		q := rec.Questions[i]
		if q.Role == role && q.Round == rec.Round {
			if q.Answer == "" {
				return nil
			}
			return &runrec.Pending{Kind: runrec.PendingQuestion, State: runrec.StateReview, Role: role, Round: q.Round, Question: q.Text, Ask: q.Ask, Key: q.Key, Answer: q.Answer}
		}
	}
	return nil
}

// pendFor is the pause context a round of the review state takes: its own, or
// a budget grant, which is for the whole review.
//
// A question that was asked before a retry carries that retry's context (S159).
// The role the question names gets its answer; any other role takes the
// retried pause if it names that role.
func pendFor(p *runrec.Pending, role string) *runrec.Pending {
	if p == nil {
		return nil
	}
	if p.Role == role {
		return p
	}
	if p.Retry != nil {
		if r := pendFor(p.Retry, role); r != nil {
			return r
		}
	}
	if p.Role == "" || p.Kind == runrec.PendingBudget {
		return p
	}
	return nil
}

// roundReport returns the file name and text of the role's newest report of
// the current round, empty when it has none.
func (e *Engine) roundReport(rec runrec.Record, role string) (name, text string) {
	for i := len(rec.Roles) - 1; i >= 0; i-- {
		r := rec.Roles[i]
		if r.Role != role || r.Round != rec.Round {
			continue
		}
		if b, err := clirun.ReadRegularFile(filepath.Join(e.run.Dir(), r.Report)); err == nil && r.Report != "" {
			return r.Report, string(b)
		}
		return "", ""
	}
	return "", ""
}

// reviewDone reports whether the role already gave a good report in this
// round: it exited well, and its report has the shape and asks nothing. A
// role that the pause names runs again.
func (e *Engine) reviewDone(rec runrec.Record, pend *runrec.Pending, role string) bool {
	for p := pend; p != nil; p = p.Retry {
		if p.Kind != runrec.PendingBudget && (p.Role == "" || p.Role == role) {
			return false
		}
	}
	for i := len(rec.Roles) - 1; i >= 0; i-- {
		r := rec.Roles[i]
		if r.Role != role || r.Round != rec.Round {
			continue
		}
		if r.Exit != string(ExitOK) || r.Report == "" {
			return false
		}
		b, err := clirun.ReadRegularFile(filepath.Join(e.run.Dir(), r.Report))
		if err != nil {
			return false
		}
		rep, err := CheckReport(role, false, string(b))
		if err != nil || rep.Question != "" {
			return false
		}
		// A blocker that no one asked yet means the round is not done.
		tri, err := triage(string(b), r.ShapeAccepted)
		return err == nil && tri.Blocker() == nil
	}
	return false
}

// touchesUI reports whether the slice's Files section names a UI path, and
// which internal/cli source files it names (S678). The last sliver of a batched
// chain answers for the Files sections of every sliver, in chain order, as its
// UI pass reads the combined diff (adj 1064).
func (e *Engine) touchesUI(ctx context.Context, rec runrec.Record) (bool, []string, error) {
	var ids []string
	if batchedLast(rec) {
		earlier, err := e.earlierSlivers(ctx, rec)
		if err != nil {
			return false, nil, err
		}
		for _, i := range earlier {
			ids = append(ids, i.ID)
		}
	}
	root, err := e.slicerRoot(ctx, rec)
	if err != nil {
		return false, nil, err
	}
	var sections []slicercli.Section
	for _, id := range append(ids, rec.Item) {
		raw, err := e.d.Slicer.ShowRaw(ctx, root, id)
		if err != nil {
			return false, nil, err
		}
		var detail slicercli.Detail
		if err := json.Unmarshal(raw, &detail); err != nil {
			return false, nil, err
		}
		if detail.Slice != nil {
			sections = append(sections, detail.Slice.Sections...)
		}
	}
	return sliceTouchesUI(sections), sliceCLISourcePaths(sections), nil
}

var (
	backticked = regexp.MustCompile("`([^`\n]+)`")
	lineAnchor = regexp.MustCompile(`:\d+(-\d+)?$`)
	adjUIKey   = regexp.MustCompile(`^ui\.[a-z][a-z0-9-]*$`)
)

// sliceTouchesUI applies the UI test of AGENTS.md and matrix rule u10 to the
// slice's Files section: a path under internal/tui (its golden views are
// there), docs/tui.md (the TUI doc, S1099), the web dashboard doc
// docs/dashboard.md (S1101), a path under internal/cli (its output), or a
// ui.* adj key. Only a path or key in backticks counts, as the Files section
// asks (AGENTS.md, Editing).
func sliceTouchesUI(sections []slicercli.Section) bool {
	for _, s := range sections {
		if !strings.EqualFold(s.Heading, "Files") {
			continue
		}
		for _, m := range backticked.FindAllStringSubmatch(s.Body, -1) {
			token := strings.TrimPrefix(lineAnchor.ReplaceAllString(strings.TrimSpace(m[1]), ""), "./")
			if adjUIKey.MatchString(token) || token == "docs/tui.md" ||
				token == "docs/dashboard.md" { // the web dashboard doc (S1101)
				return true
			}
			for _, dir := range []string{"internal/tui", "internal/cli"} {
				if token == dir || strings.HasPrefix(token, dir+"/") {
					return true
				}
			}
		}
	}
	return false
}

// sliceCLISourcePaths returns the non-test .go paths under internal/cli that the
// slice's Files section names in backticks, except those under
// internal/cli/testdata. A line anchor and a leading ./ are dropped, a repeated
// path appears once, and the order is the section's (S678).
func sliceCLISourcePaths(sections []slicercli.Section) []string {
	var paths []string
	for _, s := range sections {
		if !strings.EqualFold(s.Heading, "Files") {
			continue
		}
		for _, m := range backticked.FindAllStringSubmatch(s.Body, -1) {
			token := strings.TrimPrefix(lineAnchor.ReplaceAllString(strings.TrimSpace(m[1]), ""), "./")
			if !strings.HasPrefix(token, "internal/cli/") || strings.HasPrefix(token, "internal/cli/testdata/") ||
				!strings.HasSuffix(token, ".go") || strings.HasSuffix(token, "_test.go") {
				continue
			}
			if !slices.Contains(paths, token) {
				paths = append(paths, token)
			}
		}
	}
	return paths
}

// onlyTUITestFiles reports whether the changed paths are a diff that changes no
// view, golden file or doc (S584). The run's own tracking paths, under `.slicer/`
// and `landed-changed/`, are skipped (adj 600). At least one path must be left,
// and every path left must be a _test.go file under internal/tui.
func onlyTUITestFiles(paths []string) bool {
	found := false
	for _, p := range paths {
		if strings.HasPrefix(p, ".slicer/") || strings.HasPrefix(p, "landed-changed/") {
			continue
		}
		if !strings.HasPrefix(p, "internal/tui/") || !strings.HasSuffix(p, "_test.go") {
			return false
		}
		found = true
	}
	return found
}

// onlyCLITestAndDocFiles recognizes CLI tests and direct docs/*.md paths,
// ignoring the run's tracking paths (adj 600, adj 643).
func onlyCLITestAndDocFiles(paths []string) bool {
	found := false
	for _, p := range paths {
		if strings.HasPrefix(p, ".slicer/") || strings.HasPrefix(p, "landed-changed/") {
			continue
		}
		if !(strings.HasPrefix(p, "internal/cli/") && strings.HasSuffix(p, "_test.go")) &&
			!(strings.HasPrefix(p, "docs/") && strings.HasSuffix(p, ".md") && !strings.Contains(strings.TrimPrefix(p, "docs/"), "/")) {
			return false
		}
		found = true
	}
	return found
}

// onlyTestAndDocFiles recognizes a diff whose paths, with the run's tracking
// paths skipped, are all _test.go files under internal/cli or internal/tui or
// direct docs/*.md paths, and at least one path is left (S774, adj 600,
// adj 643).
func onlyTestAndDocFiles(paths []string) bool {
	found := false
	for _, p := range paths {
		if strings.HasPrefix(p, ".slicer/") || strings.HasPrefix(p, "landed-changed/") {
			continue
		}
		isTest := (strings.HasPrefix(p, "internal/cli/") || strings.HasPrefix(p, "internal/tui/")) && strings.HasSuffix(p, "_test.go")
		isDoc := strings.HasPrefix(p, "docs/") && strings.HasSuffix(p, ".md") && !strings.Contains(strings.TrimPrefix(p, "docs/"), "/")
		if !isTest && !isDoc {
			return false
		}
		found = true
	}
	return found
}

// cliOutputOnly requires a non-test CLI path and allows CLI tests and direct
// docs/*.md paths alongside it, ignoring tracking paths (adj 600, adj 643).
func cliOutputOnly(paths []string) bool {
	found := false
	for _, p := range paths {
		if strings.HasPrefix(p, ".slicer/") || strings.HasPrefix(p, "landed-changed/") {
			continue
		}
		if strings.HasPrefix(p, "internal/cli/") {
			if !strings.HasSuffix(p, "_test.go") {
				found = true
			}
			continue
		}
		if !(strings.HasPrefix(p, "docs/") && strings.HasSuffix(p, ".md") && !strings.Contains(strings.TrimPrefix(p, "docs/"), "/")) {
			return false
		}
	}
	return found
}

// webDashboardOnly requires a path under internal/relayreport and allows the
// other paths only when they are under internal/relayreport or are direct
// docs/*.md paths other than docs/tui.md, ignoring tracking paths (S1300, adj 600).
func webDashboardOnly(paths []string) bool {
	found := false
	for _, p := range paths {
		if strings.HasPrefix(p, ".slicer/") || strings.HasPrefix(p, "landed-changed/") {
			continue
		}
		if strings.HasPrefix(p, "internal/relayreport/") {
			found = true
			continue
		}
		if !(strings.HasPrefix(p, "docs/") && strings.HasSuffix(p, ".md") && !strings.Contains(strings.TrimPrefix(p, "docs/"), "/") && p != "docs/tui.md") {
			return false
		}
	}
	return found
}

// engineOnlyDiff recognizes a diff whose paths, with the run's tracking paths
// skipped, are all under internal/engine or direct docs/*.md paths other than
// docs/tui.md and the web dashboard doc docs/dashboard.md (S1099, S1101), and
// at least one is under internal/engine (S987, adj 921).
// internal/engine holds no view, so such a diff (brief or prompt text) changes
// no screen and runs no UI pass.
func engineOnlyDiff(paths []string) bool {
	found := false
	for _, p := range paths {
		if strings.HasPrefix(p, ".slicer/") || strings.HasPrefix(p, "landed-changed/") {
			continue
		}
		if strings.HasPrefix(p, "internal/engine/") {
			found = true
			continue
		}
		isDoc := strings.HasPrefix(p, "docs/") && strings.HasSuffix(p, ".md") && !strings.Contains(strings.TrimPrefix(p, "docs/"), "/")
		if !isDoc || p == "docs/tui.md" ||
			p == "docs/dashboard.md" { // the web dashboard doc (S1101)
			return false
		}
	}
	return found
}

// owedArchitectFix returns the newest architect question answered with a
// [change] option that still owes a fix round, or nil.
func owedArchitectFix(rec runrec.Record) *runrec.Question {
	for i := len(rec.Questions) - 1; i >= 0; i-- {
		q := &rec.Questions[i]
		if q.Role != RoleArchitect {
			continue
		}
		if q.Ask == nil || q.Answer == "" || !changeAnswer(q.Ask, q.Answer) {
			return nil
		}
		for _, r := range rec.Roles {
			if r.Role == RoleArchitect && r.Round > q.Round && r.Exit == string(ExitOK) {
				return nil
			}
		}
		return q
	}
	return nil
}

// beforeGate schedules the optional architect once, after accepted reviewer
// findings and before the gate (adj 123). The lineup alone enables it (adj 151).
func (e *Engine) beforeGate(rec runrec.Record) string {
	if _, ok := lineup(rec.Lineup, RoleArchitect); ok {
		if owedArchitectFix(rec) != nil {
			return runrec.StateArchitect
		}
		for _, r := range rec.Roles {
			if r.Role == RoleArchitect {
				return runrec.StateGate
			}
		}
		return runrec.StateArchitect
	}
	return runrec.StateGate
}

func (e *Engine) architect(ctx context.Context) error {
	pend := e.takePending()
	rec := e.run.Snapshot()
	if q := owedArchitectFix(rec); q != nil && q.Round == rec.Round {
		name, _ := e.roundReport(rec, RoleArchitect)
		if err := e.run.Update(func(r *runrec.Record) { r.Pending = nil }); err != nil {
			return err
		}
		return e.bumpRound(ctx, runrec.Feedback{Kind: "architect", File: name})
	}
	r := round{role: RoleArchitect, n: rec.Round, state: runrec.StateArchitect, task: rec.Item + " architect",
		sections: []BriefSection{{Title: "Architect review", Body: "Review the slice's diff after accepted reviewer findings have been addressed and before the gate (adj 123). You are read-only. " + implementerAndReviewerPointer + " " + reviewerFindingPointer + ", report whether it was fixed (CONFIRMED-FIXED, PARTIAL or NOT-FIXED) with evidence. Give change-now findings and later work separately.", CitesEarlier: true}}}
	if q := owedArchitectFix(rec); q != nil && q.Round < rec.Round {
		r.resumeFrom = []string{RoleArchitect}
		p := &runrec.Pending{Kind: runrec.PendingQuestion, Question: q.Text, Answer: q.Answer, Key: q.Key}
		r.sections = append(r.sections, pendingKindSection(p, false, r, "")...)
	} else if pend != nil && pend.Kind == runrec.PendingShape && pend.Role == RoleArchitect && pend.Round == rec.Round {
		// A shape retry records an OK exit before judging the report, so
		// owedArchitectFix no longer returns the answered question. Keep the
		// earlier answer in the brief; runRound still carries the retry's own
		// shape pending as its pending context.
		for i := len(rec.Questions) - 1; i >= 0; i-- {
			if q := &rec.Questions[i]; q.Role == RoleArchitect && q.Answer != "" {
				p := &runrec.Pending{Kind: runrec.PendingQuestion, Question: q.Text, Answer: q.Answer, Key: q.Key}
				r.sections = append(r.sections, pendingKindSection(p, false, r, "")...)
				break
			}
		}
	}
	r.sections = append(r.sections, e.directionSection(ctx, rec))
	out, err := e.runRound(ctx, r, pend)
	if err != nil || !out.ok {
		return err
	}
	// The free-form report has no findings parser. Every report goes back to
	// the implementer, including one with no blockers (adj 150).
	return e.bumpRound(ctx, runrec.Feedback{Kind: "architect", File: out.file})
}

const gateCriteria = "You are the gate. A small fix round is reviewed and gated in one pass: check the new diff against the earlier findings and decide. " +
	"The first line of your report is exactly `VERDICT: PASS` or `VERDICT: FAIL`. " +
	"A successful ork round check result is the tests-green evidence. You must accept it and must not run the suite. " +
	"The slice's own Check rows are also required tests-green evidence; read every row's command, result and log. " +
	"Cite ork's result separately and give only the counts of tests you actually ran on a `Tests: N passed, M failed` line, or use `Tests: relied on ork round results` when you ran no tests and relied on ork's round check."

func (e *Engine) gate(ctx context.Context) error {
	rec := e.run.Snapshot()
	check, paused, err := e.runSliceChecks(ctx, rec, runrec.StateGate, "slice-checks", false)
	if paused || err != nil {
		return err
	}
	if !check.ok {
		return e.bumpRound(ctx, runrec.Feedback{Kind: "checks", File: check.log}, check.failure)
	}
	// S332 (adj 404, adj 280): ork, not the gate role, checks the changelog entry.
	// It is no gate FAIL: nothing is noted and fails is not counted.
	entry, on, err := e.changelogEntry(ctx, rec)
	if err != nil {
		return e.pause(runrec.Pending{Kind: runrec.PendingError, State: runrec.StateGate, Reason: "changelog entry check: " + err.Error()})
	}
	if on {
		if info, err := os.Stat(filepath.Join(rec.Worktree, filepath.FromSlash(entry))); err != nil || !info.Mode().IsRegular() {
			name := fmt.Sprintf("changelog-entry-%d.md", rec.Round)
			dir := pathpkg.Dir(entry)
			text := "VERDICT: FAIL\n\nThe changelog entry " + entry + " is missing. This project keeps one changelog entry per slice in " + dir + "/ (adj 404). " +
				"Write it with `slicer changelog add " + rec.Item + " --text '...'`. Quote the text with single quotes and never double quotes: the shell reads a backtick inside double quotes as command substitution and the command is denied. Put no apostrophe in the text; reword it if it needs one. " +
				"Add `--category NAME` when `slicer config changelog_categories` lists any. Do not edit CHANGELOG.md.\n"
			if err := os.WriteFile(filepath.Join(e.run.Dir(), name), []byte(text), 0o600); err != nil {
				return e.pause(runrec.Pending{Kind: runrec.PendingError, State: runrec.StateGate, Reason: "changelog entry file: " + err.Error()})
			}
			return e.bumpRound(ctx, runrec.Feedback{Kind: "fail", File: name}, "changelog entry "+entry+" is missing")
		}
	}
	pend := e.takePending()
	rec = e.run.Snapshot()
	// A mid sliver of a batched chain passes on its code checks (adj 1064), and
	// S1552 (*proposed*): a clean first round passes, with no gate role. A gate
	// that was paused, for a question or an error, goes on with the role.
	inCode := ""
	switch {
	case pend != nil:
	case batchedMid(rec):
		inCode = sliverInCodeReport
	case e.cleanFirstRound(ctx, rec):
		inCode = gateInCodeReport
	}
	if inCode != "" {
		rep, err := e.passGateInCode(ctx, rec, inCode)
		if err != nil {
			return e.pause(runrec.Pending{Kind: runrec.PendingError, State: runrec.StateGate, Reason: "gate in code: " + err.Error()})
		}
		return e.gatePassed(ctx, rep, true)
	}
	r := round{role: RoleGate, n: rec.Round, state: runrec.StateGate, task: rec.Item + " gate",
		resumeFrom: []string{RoleGate, RoleReviewer},
		sections:   []BriefSection{{Title: "Gate", Body: gateCriteria}}}
	var evidence strings.Builder
	for _, c := range latestSliceChecks(rec.Checks) {
		b, err := ReadReport(e.run.Dir(), c.Log)
		if err != nil {
			return e.pause(runrec.Pending{Kind: runrec.PendingError, State: runrec.StateGate, Reason: "slice check evidence: " + err.Error()})
		}
		status := fmt.Sprintf("%d", c.Exit)
		if c.NotRun != "" {
			status = c.NotRun
		}
		fmt.Fprintf(&evidence, "Round: %d\nCommand: %s\nCheck log: %s\nExit status: %s\nResult: %t\n\n%s\n%s\n%s\n\n", c.Round, c.Command, c.Log, status, c.OK, fenceFor(string(b)), b, fenceFor(string(b)))
	}
	if evidence.Len() > 0 {
		r.sections = append(r.sections, BriefSection{Title: "Ork slice check results", Body: evidence.String()})
	}
	if len(rec.GateCriteria) > 0 {
		r.sections[0].Body += "\nThe criteria from slicer are:\n- " + strings.Join(rec.GateCriteria, "\n- ")
	}
	if name, text := e.latestReport(rec, RoleImplementer); text != "" {
		r.sections = append(r.sections, BriefSection{Title: "Implementer report (" + name + ")", Body: text})
	}
	if name, text := e.latestReport(rec, RoleArchitect); text != "" {
		r.sections = append(r.sections, BriefSection{Title: "Architect report (" + name + ")", Body: text})
	}
	if name, text := e.latestReport(rec, RoleUI); text != "" {
		r.sections = append(r.sections, BriefSection{Title: "UI pass report (" + name + ")", Body: text})
	}
	if missing := e.unrenderedFor(ctx, rec); len(missing) > 0 {
		r.sections = append(r.sections, unrenderedSection(missing))
	}
	// An owner fix goes to every gate until one passes the change: a red check
	// or a gate FAIL sends the slice to a later round (S141).
	// A change answer's fix round gets the chosen option instead (S1901): its
	// note only repeats the answer, so it is not sent again.
	if section := changeAnswersSection(rec); section != nil {
		r.sections = append(r.sections, *section)
	}
	answered := map[int]bool{}
	for _, i := range unpassedChangeAnswers(rec) {
		answered[rec.Findings[i].FixRound] = true
	}
	for _, fix := range rec.Fixes {
		if (rec.Card == nil || fix.Round > rec.Card.Round) && !answered[fix.Round] {
			r.sections = append(r.sections, BriefSection{Title: "Owner fix request", Body: "The owner asked for this change after the last pass. Check that the new diff makes it, and nothing else.\n\n" + fix.Note})
		}
	}
	if section := deferredSection(rec.Checks, false); section != nil {
		r.sections = append(r.sections, *section)
	}
	if section := e.scopeSection(ctx, rec); section != nil {
		r.sections = append(r.sections, *section)
	}
	out, err := e.runRound(ctx, r, pend)
	if err != nil || !out.ok {
		return err
	}
	if out.report.Verdict == "PASS" {
		return e.gatePassed(ctx, out.report, false)
	}
	// FAIL: record it on the item, then back to the implementer.
	if err := e.run.Update(func(rr *runrec.Record) { rr.Fails++; markGateFail(rr); markVerdictFail(rr) }); err != nil {
		return err
	}
	rec = e.run.Snapshot()
	summary := out.text
	if out.triage != nil && out.triage.Tagged {
		summary = out.triage.Fix
	}
	if root, err := e.slicerRoot(ctx, rec); err == nil {
		e.d.Slicer.Note(ctx, e.wr, root, rec.Item, "Review FAIL: "+failSummary(summary))
	}
	// Each implementer row gets two FAILs; the run stops when no row is left
	// (S1530, adj 1058).
	if currentEntry(rec, RoleImplementer, r.n) >= len(rec.Lineup[RoleImplementer]) {
		return e.stop(ctx, fmt.Sprintf("the slice failed its gate %d times; no implementer row is left: %s", rec.Fails, fallbackReasons(rec, RoleImplementer)))
	}
	// Only the gate's fix findings go back; its owner and later findings
	// were kept, or asked, when the report was read.
	file := out.file
	if out.triage != nil && out.triage.Tagged {
		file = fmt.Sprintf("gate-%d-fix.md", rec.Round)
		if err := os.WriteFile(filepath.Join(e.run.Dir(), file), []byte(out.triage.Fix), 0o600); err != nil {
			return e.pause(runrec.Pending{Kind: runrec.PendingError, State: runrec.StateGate, Reason: "gate fix file: " + err.Error()})
		}
	}
	return e.bumpRound(ctx, runrec.Feedback{Kind: "fail", File: file})
}

// markGateFail sets GateFail on the implementer record whose diff the gate
// judged: the last ok one of the current chain. A chain with none, as after a
// resume into the checks, marks nothing (S1530, adj 1058).
func markGateFail(rec *runrec.Record) {
	for i := len(rec.Roles) - 1; i >= max(rec.ChainFrom, 0); i-- {
		if r := &rec.Roles[i]; r.Role == RoleImplementer && r.Exit == string(ExitOK) {
			r.GateFail = true
			return
		}
	}
}

// markVerdictFail sets VerdictFail on the newest gate record, the one whose
// report gave the FAIL (adj 1065).
func markVerdictFail(rec *runrec.Record) {
	for i := len(rec.Roles) - 1; i >= 0; i-- {
		if rec.Roles[i].Role == RoleGate {
			rec.Roles[i].VerdictFail = true
			return
		}
	}
}

// gatePassed builds the approval card after a gate PASS, and approves the run
// or waits for the owner. inCode marks a pass that no role gave (S1552).
func (e *Engine) gatePassed(ctx context.Context, rep *Report, inCode bool) error {
	// An owner question answered in the ledger shows on the finding before
	// the card is built (S223, proposed).
	e.syncLedgerAnswers(ctx)
	card := e.buildCard(ctx, e.run.Snapshot(), rep)
	card.GateInCode = inCode
	// S331 (*proposed*; adj 281): a run that qualifies is approved here, with
	// no approve call. Its human checks never block: each open one is marked
	// later, and the landing adds them to the todo file.
	auto := chainMid(e.run.Snapshot()) || e.autoLandReady(e.run.Snapshot(), card) // a mid sliver of a chain is accepted here whatever the auto-land setting (S62)
	// A change answer that no fix round took starts one here, whatever auto
	// says (S1881, adj 1169). It is read with the card's write: an answer given
	// before this write is taken here, a later one by AnswerFinding.
	change := false
	err := e.run.Update(func(rr *runrec.Record) {
		change = slices.ContainsFunc(rr.Findings, unappliedChange)
		if auto && !change {
			for i := range card.HumanChecks {
				if !card.HumanChecks[i].Resolved() {
					card.HumanChecks[i].State = runrec.CheckLater
				}
			}
		}
		rr.Card, rr.State, rr.Reason = card, runrec.StateAwaitingApproval, ""
	})
	if err != nil {
		return err
	}
	if change {
		if started, err := e.applyChangeAnswers(); err != nil || started {
			return err
		}
	} else if auto {
		if err := e.accept(ctx); err != nil {
			// The run waits for the owner's approve, with the reason on it.
			e.orchestratorPhase(ctx, "wait", "approval")
			return e.run.Update(func(rr *runrec.Record) { rr.Reason = "automatic approval failed: " + err.Error() })
		}
		return nil
	}
	e.orchestratorPhase(ctx, "wait", "approval")
	return nil
}

// productContent ignores documentation and tracking, but includes untracked
// file contents, so edits to a new product file invalidate earlier evidence.
func (e *Engine) productContent(ctx context.Context, worktree string) (string, error) {
	names, err := e.gitRead(ctx, worktree, "ls-files", "--cached", "--others", "--exclude-standard", "-z")
	if err != nil {
		return "", err
	}
	h := sha256.New()
	for _, name := range strings.Split(names, "\x00") {
		if name == "" || name == "docs" || strings.HasPrefix(name, "docs/") || strings.HasPrefix(name, ".slicer/") {
			continue
		}
		path := filepath.Join(worktree, name)
		info, err := os.Lstat(path)
		if errors.Is(err, os.ErrNotExist) {
			fmt.Fprintf(h, "%s\x00deleted\x00", name)
			continue
		}
		if err != nil {
			return "", err
		}
		var data []byte
		if info.Mode()&os.ModeSymlink != 0 {
			target, err := os.Readlink(path)
			if err != nil {
				return "", err
			}
			data = []byte(target)
		} else if info.Mode().IsRegular() {
			data, err = os.ReadFile(path)
			if err != nil {
				return "", err
			}
		}
		fmt.Fprintf(h, "%s\x00%s\x00", name, info.Mode())
		h.Write(data)
		h.Write([]byte{0})
	}
	return fmt.Sprintf("%x", h.Sum(nil)), nil
}

// sliceCheckMinute is the minute of CheckMinutes for slice checks, and
// sliceCheckNow is the clock of a pipeline's shared deadline. Tests shorten
// the minute and move the clock (S669).
var (
	sliceCheckMinute = time.Minute
	sliceCheckNow    = time.Now
)

// runSliceChecks executes plain commands and read-only pipelines outside role sandboxes.
// Each row has its own deadline and log. Landing always forces a fresh batch; a
// plain row may still reuse a project check of the same tree (S1555).
func (e *Engine) runSliceChecks(ctx context.Context, rec runrec.Record, state, prefix string, force bool) (checkRun, bool, error) {
	pause := func(err error) (checkRun, bool, error) {
		if ctx.Err() != nil {
			return checkRun{}, false, ctx.Err()
		}
		return checkRun{}, true, e.pause(runrec.Pending{Kind: runrec.PendingError, State: state, Reason: "slice checks: " + err.Error()})
	}
	root, err := e.slicerRoot(ctx, rec)
	if err != nil {
		return pause(err)
	}
	raw, err := e.d.Slicer.ShowRaw(ctx, root, rec.Item)
	if err != nil {
		return pause(err)
	}
	if !json.Valid(raw) {
		return pause(errors.New("invalid slicer show JSON"))
	}
	// S1642 (*proposed*): the rows run in the project folder inside the worktree,
	// as the project check does. DIR stays the worktree root (adj 724), and so
	// does the folder a row's paths must stay inside. A relative path is read
	// from the project folder (S1685).
	dir, err := e.CheckDir(ctx, e.proj.Path, rec.Worktree)
	if err != nil {
		return pause(err)
	}
	rows := sliceChecks(string(raw), rec.Worktree, dir)
	// S1206 (adj 1309): a refused row may take a path the slice cites outside the
	// worktree. The paths are read only when a row is refused.
	if slices.ContainsFunc(rows, func(r sliceCheck) bool { return r.notRun != "" }) {
		paths, err := e.checkRowPaths(ctx, rec)
		if err != nil {
			return pause(err)
		}
		rows = sliceChecks(string(raw), rec.Worktree, dir, paths...)
	}
	if len(rows) == 0 {
		return checkRun{ok: true}, false, nil
	}
	// S1758 (checks.child-items-trigger, adj 1553): the Check section names
	// the run item as a parent, so plain slicer list rows are judged on
	// children as well as on exit.
	childItems := requiresChildItems(string(raw), rec.Item)
	fingerprint, err := e.productContent(ctx, rec.Worktree)
	if err != nil {
		return pause(err)
	}
	fingerprint = fmt.Sprintf("%x", sha256.Sum256([]byte(fingerprint+"\x00"+sliceChecklistSections(string(raw))["Check"])))
	// Reuse complete batches when product and Check spec are unchanged.
	// Red evidence stays red until a product change invalidates it or an owner
	// retry asks for a rerun, so a flake cannot pin a run (S545, adj
	// checks.red-evidence-retry). A green batch stays cached after a retry.
	if !force {
		var previous []runrec.CheckRecord
		for _, c := range rec.Checks {
			if c.Slice {
				previous = append(previous, c)
			}
		}
		if len(previous) >= len(rows) {
			previous = previous[len(previous)-len(rows):]
			// S1206 (adj 1309; adj 1339, checks.cited-batch-reuse): a batch with a cited row is never
			// reused whole, since the product fingerprint does not cover the reference tree.
			match := true
			for i, c := range previous {
				match = match && !rows[i].cited && !(childItems && childItemsRow(rows[i], rec.Item)) && c.Command == rows[i].command && c.ProductSHA256 == fingerprint
			}
			if match {
				red := ""
				for _, c := range previous {
					if !c.OK && c.NotRun == "" {
						red = c.Log
						break
					}
				}
				if red != "" && !rec.RecheckSlice {
					return checkRun{log: red, failure: "slice check remains red; product unchanged"}, false, nil
				}
				if red == "" {
					if err := e.spendRecheck(rec); err != nil {
						return checkRun{}, false, err
					}
					return checkRun{ok: true}, false, nil
				}
			}
		}
	}
	if err := e.spendRecheck(rec); err != nil {
		return checkRun{}, false, err
	}
	defer e.beginWork(prefix, nil)()
	timeout := time.Duration(e.proj.CheckMinutes) * sliceCheckMinute
	if timeout <= 0 {
		timeout = 10 * time.Minute
	}
	// S1555 (*proposed*): the tree key is read when a row may be reused, and
	// again after a row ran, since a row can write files. No key, no reuse.
	treeKey, stale := "", true
	failed := checkRun{ok: true}
	brokenChains := map[int]bool{} // && chains with a failed part: the rest are not run (S406)
	for i, row := range rows {
		start := e.d.now()
		notRun := row.notRun
		if notRun == "" && brokenChains[row.chain] {
			notRun = notRunChainFailed
		}
		c := runrec.CheckRecord{Slice: true, Round: rec.Round, Command: row.command, NotRun: notRun, ProductSHA256: fingerprint}
		log := "$ " + row.command + "\n"
		// S1555: only a plain row that expects exit 0 reuses a green result.
		var source runrec.CheckRecord
		reused := false
		// S1642: a row that runs in a subfolder never reuses the root tree key. S1206:
		// nor does a row that takes a cited path, which the tree key does not cover.
		if notRun == "" && dir == rec.Worktree && len(row.env) == 0 && len(row.pipe) == 0 && !row.empty && !row.nonzero && row.exit == 0 && row.runPattern == "" && !row.cited && !(childItems && childItemsRow(row, rec.Item)) {
			if stale {
				treeKey, _ = e.checkTreeKey(ctx, rec.Worktree) // "" on an error
				stale = false
			}
			source, reused = reusableCheck(rec.Checks, rec.Round, treeKey, row.command)
		}
		if reused {
			c.OK, c.ReusedLog = true, source.Log
			log += "reused: passed in " + source.Log + " on the same tree (S1555)\n"
		} else if notRun != "" {
			log += notRun + "\n"
		} else {
			stale = true
			timedOut := false
			// runOnce runs the row once and judges c and log. Each run has its own
			// deadline, stdin and stderr, and starts from a fresh exit code and
			// result (S1734).
			runOnce := func() (checkRun, bool, error) {
				c.Exit, c.OK = 0, false
				var res clirun.Result
				var runErr error
				var stderr []byte
				var stdin []byte
				missing, missingDetail := "", "" // S1641: the tool a stage could not find, and what it printed
				notStarted := false              // S1674: the stage's command never started (not found), so no exit code
				deadline := sliceCheckNow().Add(timeout)
				stages := append([][]string{row.argv}, row.pipe...)
				for _, argv := range stages {
					left := deadline.Sub(sliceCheckNow())
					if left <= 0 {
						runErr = &clirun.TimeoutError{Call: clirun.Call{Timeout: timeout}, Result: res}
						break
					}
					res, runErr = clirun.Run(ctx, clirun.Call{Bin: argv[0], Args: argv[1:], Env: checkRowEnv(e.proj.Path, row.env), Dir: dir, Stdin: stdin, Timeout: left})
					stderr = append(stderr, res.Stderr...)
					var stageExit *clirun.ExitError
					if errors.Is(runErr, exec.ErrNotFound) {
						missing, missingDetail, notStarted = argv[0], runErr.Error(), true
						break
					}
					// adj 1113 (checks.missing-tool-scope): an exit 127 the row does not
					// expect is a missing tool when the shell's line names a bare
					// name. The program started, so argv[0] is not the tool; a path
					// stays a red row.
					if errors.As(runErr, &stageExit) && res.ExitCode == 127 && row.exit != 127 && !row.nonzero {
						if name := missingToolName(strings.Join(argv, " "), string(res.Stderr)); !strings.Contains(name, "/") {
							missing, missingDetail = name, missingToolDetail(string(res.Stderr))
							break
						}
					}
					if runErr != nil && !errors.As(runErr, &stageExit) {
						break
					}
					// Even empty stdout supplies EOF to the following stage.
					stdin = append([]byte{}, res.Stdout...)
				}
				if ctx.Err() != nil {
					return checkRun{}, false, ctx.Err()
				}
				if missing != "" {
					reason := MissingToolReason(missing, missingDetail)
					if notStarted {
						reason = NotStartedReason(missing, missingDetail)
					}
					return pause(errors.New(reason))
				}
				var exitErr *clirun.ExitError
				var timeoutErr *clirun.TimeoutError
				if runErr != nil && !errors.As(runErr, &exitErr) && !errors.As(runErr, &timeoutErr) {
					return pause(runErr)
				}
				output := string(res.Stdout) + string(res.Stderr)
				if len(row.pipe) != 0 {
					output = string(stderr) + string(res.Stdout)
				}
				log += output
				c.Exit = res.ExitCode
				if row.empty {
					// A timeout is never ok, whatever exit code it reports.
					c.OK = timeoutErr == nil && printsNothingOK(row.command, c.Exit, output)
				} else if row.nonzero {
					// S1315 (checks.expected-exit): the line expects any exit but 0.
					c.OK = timeoutErr == nil && exitErr != nil
				} else if row.exit != 0 {
					// S1315 (checks.expected-exit): the line expects exit N.
					c.OK = timeoutErr == nil && exitErr != nil && c.Exit == row.exit
				} else {
					c.OK = runErr == nil
					// S1481: go test exits 0 when -run selects no test or subtest, so
					// a row such as "-run TestParity/merge" passed with no merge
					// scenario at all (S30 of slicer-go).
					if c.OK && row.runPattern != "" && !goTestRunMatched(row.runPattern, output) {
						c.OK = false
						log += "\ncheck ran no test that matches -run " + row.runPattern + "\n"
					}
				}
				// S1758: a green slicer list row is red when the Check
				// section requires children and slicer shows none.
				if childItems && childItemsRow(row, rec.Item) && c.OK {
					children, listErr := e.d.Slicer.ListAllChildren(ctx, root, rec.Item)
					if listErr != nil {
						return pause(listErr)
					}
					if len(children) == 0 {
						c.OK = false
						log += fmt.Sprintf("\ncheck expects an item with parent %s; slicer list shows none\n", rec.Item)
					}
				}
				if runErr != nil {
					log += "\n" + runErr.Error() + "\n"
					if c.Exit == 0 {
						c.Exit = -1
					}
				}
				if row.empty && !c.OK && strings.TrimSpace(output) != "" {
					log += "\ncheck must print nothing\n"
				}
				if !row.empty && !c.OK {
					if row.nonzero {
						log += "\ncheck expects a nonzero exit\n"
					} else if row.exit != 0 {
						log += fmt.Sprintf("\ncheck expects exit %d\n", row.exit)
					}
				}
				timedOut = timeoutErr != nil
				return checkRun{}, false, nil
			}
			if halt, paused, err := runOnce(); paused || err != nil {
				return halt, paused, err
			}
			// S1734 (*proposed*): at landing, a red row that did not time out runs
			// once more, and the second run decides the row. Gate rows are not run
			// twice (S545 keeps their red batch).
			if state == runrec.StateLand && !timedOut && !c.OK && ctx.Err() == nil {
				log += "$ " + row.command + rerunMarker + "\n"
				if halt, paused, err := runOnce(); paused || err != nil {
					return halt, paused, err
				}
				c.Attempts = 2
				c.Flaky = c.OK
			}
		}
		c.Log = fmt.Sprintf("%s-%d-%d.log", prefix, rec.Round, i+1)
		if !reused {
			c.Seconds = int(e.d.now().Sub(start).Seconds())
		}
		c.LogSHA256 = fmt.Sprintf("%x", sha256.Sum256([]byte(log)))
		if err := os.WriteFile(filepath.Join(e.run.Dir(), c.Log), []byte(log), 0o600); err != nil {
			return pause(err)
		}
		if err := e.run.Update(func(r *runrec.Record) { r.Checks = append(r.Checks, c) }); err != nil {
			return checkRun{}, false, err
		}
		if !c.OK && c.NotRun == "" && failed.ok {
			failed = checkRun{log: c.Log, failure: checkFailureLine(log)}
		}
		if row.chain != 0 && !c.OK {
			brokenChains[row.chain] = true
		}
	}
	return failed, false, nil
}

// goTestRunMatched reports whether one "=== RUN" line of go test -v output
// names a test that matches every level of pattern (S1481). It reads the
// pattern as package testing does (splitRegexp, rewrite): "|" outside brackets
// separates alternatives, "/" outside brackets separates levels, and a space
// is "_". A level that does not compile counts as matched, because go test
// reports that error itself.
func goTestRunMatched(pattern, output string) bool {
	var alternatives [][]*regexp.Regexp
	var levels []*regexp.Regexp
	level := func(text string) bool {
		re, err := regexp.Compile(strings.Map(func(r rune) rune {
			if unicode.IsSpace(r) {
				return '_'
			}
			return r
		}, text))
		levels = append(levels, re)
		return err == nil
	}
	square, paren, start := 0, 0, 0
	for i := 0; i < len(pattern); i++ {
		switch c := pattern[i]; c {
		case '[':
			square++
		case ']':
			square = max(square-1, 0)
		case '(':
			if square == 0 {
				paren++
			}
		case ')':
			if square == 0 {
				paren--
			}
		case '\\':
			i++
		case '/', '|':
			if square != 0 || paren != 0 {
				continue
			}
			if !level(pattern[start:i]) {
				return true
			}
			start = i + 1
			if c == '|' {
				alternatives, levels = append(alternatives, levels), nil
			}
		}
	}
	if !level(pattern[start:]) {
		return true
	}
	alternatives = append(alternatives, levels)
	for line := range strings.SplitSeq(output, "\n") {
		rest, ok := strings.CutPrefix(line, "=== RUN")
		if !ok {
			continue
		}
		name := strings.Split(strings.TrimSpace(rest), "/")
		for _, want := range alternatives {
			matched := len(name) >= len(want)
			for i := 0; matched && i < len(want); i++ {
				matched = want[i].MatchString(name[i])
			}
			if matched {
				return true
			}
		}
	}
	return false
}

// spendRecheck clears the retry mark once a slice check has seen it (S545).
func (e *Engine) spendRecheck(rec runrec.Record) error {
	if !rec.RecheckSlice {
		return nil
	}
	return e.run.Update(func(r *runrec.Record) { r.RecheckSlice = false })
}

// printsNothingOK judges a Check line that prints nothing (adj 468,
// checks.prints-nothing-exit). It is ok when the output is empty and the exit is
// 0, or 1 from rg, grep or git grep, whose exit 1 is "no match". The command that
// counts is the last of a pipeline. Any output, an exit of 2 or more, or exit 1
// from another command is not ok.
func printsNothingOK(command string, exit int, output string) bool {
	if strings.TrimSpace(output) != "" {
		return false
	}
	return exit == 0 || (exit == 1 && noMatchExit1(lastPipedCommand(command)))
}

// noMatchExit1 reports whether command is an rg, grep or git grep call. Leading
// VAR=value words are skipped.
func noMatchExit1(command string) bool {
	words := strings.Fields(command)
	for len(words) > 0 && regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*=`).MatchString(words[0]) {
		words = words[1:]
	}
	switch {
	case len(words) == 0:
		return false
	case words[0] == "rg", words[0] == "grep":
		return true
	default:
		return words[0] == "git" && len(words) > 1 && words[1] == "grep"
	}
}

// lastPipedCommand is command after its last | outside quotes, with the quote
// rules of shellSyntaxOutsideQuotes. A command without a pipe comes back whole.
func lastPipedCommand(command string) string {
	var quote byte
	start := 0
	for i := 0; i < len(command); i++ {
		c := command[i]
		switch {
		case c == '\\' && quote != '\'':
			i++
		case c == quote:
			quote = 0
		case quote != 0:
		case c == '\'' || c == '"':
			quote = c
		case c == '|':
			start = i + 1
		}
	}
	return strings.TrimSpace(command[start:])
}

func latestSliceChecks(checks []runrec.CheckRecord) []runrec.CheckRecord {
	end := len(checks)
	for end > 0 && !checks[end-1].Slice {
		end--
	}
	if end == 0 {
		return nil
	}
	start := end - 1
	for start > 0 && !strings.HasSuffix(checks[start].Log, "-1.log") && checks[start-1].Slice {
		start--
	}
	return checks[start:end]
}

// failSummary is a gate FAIL report as one line for a note: the text after the
// verdict line, up to the Owner needed section.
func failSummary(report string) string {
	_, body, _ := strings.Cut(report, "\n")
	if i := strings.Index(body, "\n## Owner needed"); i >= 0 {
		body = body[:i]
	}
	s := strings.Join(strings.Fields(body), " ")
	if len(s) > 600 {
		s = s[:600] + "..."
	}
	return s
}

// commit commits the approved slice in its worktree with the quoted title of the
// slice's Git section, falling back to "ID: title", and no attribution
// (git.commit). The run stops here for stop_after commit; otherwise landing follows.
func (e *Engine) commit(ctx context.Context) error {
	rec := e.run.Snapshot()
	pauseWith := func(reason string) error {
		return e.pause(runrec.Pending{Kind: runrec.PendingError, State: runrec.StateCommit, Reason: reason})
	}
	root, err := e.slicerRoot(ctx, rec)
	if err != nil {
		return pauseWith("check directory: " + err.Error())
	}
	raw, err := e.d.Slicer.ShowRaw(ctx, root, rec.Item)
	if err != nil {
		return pauseWith("slicer show: " + err.Error())
	}
	var detail slicercli.Detail
	if err := json.Unmarshal(raw, &detail); err != nil {
		return pauseWith("slicer show: " + err.Error())
	}
	title, err := sliceCommitTitle(detail)
	if err != nil {
		return pauseWith("the slice's Git section: " + err.Error())
	}
	// A landing that a fix round interrupted commits again after the next
	// approval; when the tree is already clean there is nothing new to commit.
	dirty := true
	if rec.Commit != nil {
		status, err := e.treeStatus(ctx, rec.Worktree)
		if err != nil {
			return pauseWith(err.Error())
		}
		dirty = strings.TrimSpace(status) != ""
	}
	if dirty {
		if _, err := e.gitWrite(ctx, rec.Worktree, "add", "-A"); err != nil {
			return pauseWith("git add: " + err.Error())
		}
		if _, err := e.gitWrite(ctx, rec.Worktree, "commit", "-m", title); err != nil {
			// finish already closed the ledger with PASS.
			return e.run.Update(func(r *runrec.Record) { markStopped(r, "git commit: "+err.Error()) })
		}
	}
	sha, err := e.gitRead(ctx, rec.Worktree, "rev-parse", "HEAD")
	if err != nil {
		return pauseWith("git rev-parse HEAD: " + err.Error())
	}
	return e.run.Update(func(r *runrec.Record) {
		r.Pending = nil
		r.Commit = &runrec.Commit{SHA: strings.TrimSpace(sha), Title: title, At: e.d.now()}
		r.State = runrec.StateLand
		// A mid sliver of a chain is committed and does not land (S62).
		if r.StopAfter == runrec.StopAfterCommit || chainMid(*r) {
			r.State = runrec.StateCommitted
		}
	})
}

// finish runs the finish step the contract orders after PASS: the implementer,
// resumed, writes the closing note and runs `slicer done` or `slicer handoff`,
// per `slicer config implement_finish`. The run ends when it is done.
func (e *Engine) finish(ctx context.Context) error {
	pend := e.takePending()
	// An owner question answered in the ledger since the card is read before
	// the closing note and the finish step (S223, proposed).
	e.syncLedgerAnswers(ctx)
	rec := e.run.Snapshot()
	root, err := e.slicerRoot(ctx, rec)
	if err != nil {
		return e.pause(runrec.Pending{Kind: runrec.PendingError, State: runrec.StateFinish, Reason: "check directory: " + err.Error()})
	}
	mode, err := e.d.Slicer.Config(ctx, root, "implement_finish")
	if err != nil {
		return e.pause(runrec.Pending{Kind: runrec.PendingError, State: runrec.StateFinish, Reason: "slicer config implement_finish: " + err.Error()})
	}
	// S2076 (adj 1305): in a subfolder project the printed commands name the project
	// folder, because the role runs them at the worktree root.
	rootFlag := ""
	if root != rec.Worktree {
		rootFlag = " --root " + root
	}
	var step string
	switch mode {
	case "done":
		step = fmt.Sprintf("`slicer done %s%s --note \"Describe the verified outcome\" --render --check`", rec.Item, rootFlag)
	case "handoff":
		step = fmt.Sprintf("`slicer handoff %s%s --render --check`", rec.Item, rootFlag)
	default:
		return e.pause(runrec.Pending{Kind: runrec.PendingError, State: runrec.StateFinish, Reason: fmt.Sprintf("implement_finish is %q; ork knows done and handoff", mode)})
	}
	// A plain v13 run whose accepted reports hold no Outcome line (it began on
	// an ork build from before S384) has no closing note for ork to write; it
	// keeps the implementer's finish round below.
	if outcome := e.lastOutcome(rec); orkFinishes(rec) && outcome != "" {
		return e.finishInOrk(ctx, rec, mode, outcome)
	}
	approved := "the owner approved"
	if chainMid(rec) {
		approved = "this sliver passed with no owner stop (the owner approves once, after the last sliver of the chain)"
	}
	body := fmt.Sprintf("The gate returned `VERDICT: PASS`, "+approved+", and the finish step must precede ork's commit (adj #81). The slice is final. "+
		"Run the closing note, then the finish step, and nothing else:\n\n"+
		"1. `slicer note %s%s --text \"Describe the verified outcome\" --render`\n"+
		"2. %s\n\n"+
		"Replace \"Describe the verified outcome\" with the outcome you verified. Do not commit. "+
		"Your report needs no Tests line; end it with `## Owner needed`.", rec.Item, rootFlag, step)
	who := "implementer"
	if rec.Split {
		who = "lead"
	}
	r := round{role: RoleImplementer, lead: rec.Split, n: rec.Round + 1, state: runrec.StateFinish, task: rec.Item + " " + who + " finish step", finish: true,
		resumeFrom: []string{RoleImplementer}, sections: []BriefSection{{Title: "Finish step", Body: body}}}
	if section := deferredSection(rec.Checks, true); section != nil {
		r.sections = append(r.sections, *section)
	}
	out, err := e.runRound(ctx, r, pend)
	if err != nil || !out.ok {
		return err
	}
	return e.finishDone(ctx)
}

// finishInOrk is the finish step of a plain relay v13 run (orkFinishes): ork
// writes the closing note, the Outcome line of the last accepted implementer
// report, and runs `slicer done` or `slicer handoff` itself, in the worktree,
// under the item's claim owner. A failed call pauses the run on this step;
// ork retry runs it again, and a closing note already on the item is not
// written twice. `slicer done` exits 1 when it landed but the tracking check
// failed, so a retry that finds the item already finished (done, or review
// for handoff) does not run the finish call again: it runs `slicer check`
// (S384, adj 407 engine.finish-runner).
func (e *Engine) finishInOrk(ctx context.Context, rec runrec.Record, mode, outcome string) error {
	pauseWith := func(reason string) error {
		return e.pause(runrec.Pending{Kind: runrec.PendingError, State: runrec.StateFinish, Reason: reason})
	}
	root, err := e.slicerRoot(ctx, rec)
	if err != nil {
		return pauseWith("check directory: " + err.Error())
	}
	raw, err := e.d.Slicer.ShowRaw(ctx, root, rec.Item)
	if err != nil {
		return pauseWith("slicer show: " + err.Error())
	}
	var detail slicercli.Detail
	if err := json.Unmarshal(raw, &detail); err != nil {
		return pauseWith("slicer show: " + err.Error())
	}
	owner := ""
	if detail.Claim != nil {
		owner = detail.Claim.Owner
	}
	noted := slices.ContainsFunc(detail.Notes, func(n string) bool { return strings.Contains(n, outcome) })
	if !noted {
		if err := e.d.Slicer.NoteBy(ctx, e.wr, root, rec.Item, outcome, owner); err != nil {
			return pauseWith("slicer note: " + err.Error())
		}
	}
	if detail.Status == finishedStatus(mode) {
		res, err := e.d.Slicer.Check(ctx, root)
		if err != nil {
			return pauseWith("slicer check: " + err.Error())
		}
		if !res.OK {
			return pauseWith(fmt.Sprintf("slicer %s landed (the item is %s) but slicer check fails: %s", mode, detail.Status, strings.Join(strings.Fields(res.Output), " ")))
		}
		return e.finishDone(ctx)
	}
	switch mode {
	case "done":
		err = e.d.Slicer.Done(ctx, e.wr, root, rec.Item, outcome, owner)
	case "handoff":
		err = e.d.Slicer.Handoff(ctx, e.wr, root, rec.Item, owner)
	}
	if err != nil {
		return pauseWith("slicer " + mode + ": " + err.Error())
	}
	return e.finishDone(ctx)
}

// finishedStatus is the status of an item after the finish call of mode: done
// for `slicer done`, review for `slicer handoff`.
func finishedStatus(mode string) string {
	if mode == "handoff" {
		return "review"
	}
	return "done"
}

// lastOutcome is the Outcome line of the last implementer report that the
// plain v13 shape accepts, or empty when none has one. A report that was
// refused for its shape does not count.
func (e *Engine) lastOutcome(rec runrec.Record) string {
	for i := len(rec.Roles) - 1; i >= 0; i-- {
		r := rec.Roles[i]
		if r.Role != RoleImplementer || r.Report == "" || r.Exit != string(ExitOK) {
			continue
		}
		b, err := clirun.ReadRegularFile(filepath.Join(e.run.Dir(), r.Report))
		if err != nil {
			continue
		}
		if rep, err := CheckReport(RoleImplementer, false, string(b), true); err == nil && rep.Outcome != "" {
			return rep.Outcome
		}
	}
	return ""
}

// finishDone moves a run whose finish step passed on to its commit and ends
// the ledger run once.
func (e *Engine) finishDone(ctx context.Context) error {
	// A finish step that follows a blocked landing finds the ledger run ended.
	first := e.run.Snapshot().Commit == nil
	if err := e.run.Update(func(rr *runrec.Record) { rr.State = runrec.StateCommit; rr.Reason = "" }); err != nil {
		return err
	}
	if first {
		e.endRelay(ctx, "pass", "done")
	}
	return nil
}

// ensureWorktree tolerates a setup interrupted after worktree creation. It
// verifies the checkout, branch and common repository before using it.
func (e *Engine) ensureWorktree(ctx context.Context, rec runrec.Record) error {
	if _, err := os.Stat(rec.Worktree); errors.Is(err, os.ErrNotExist) {
		_, err = e.gitWrite(ctx, e.proj.Path, "worktree", "add", rec.Worktree, "-b", rec.Branch)
		return err
	} else if err != nil {
		return err
	}
	top, err := e.gitRead(ctx, rec.Worktree, "rev-parse", "--show-toplevel")
	if err != nil {
		return err
	}
	branch, err := e.gitRead(ctx, rec.Worktree, "symbolic-ref", "--short", "HEAD")
	if err != nil {
		return err
	}
	common, err := e.gitRead(ctx, rec.Worktree, "rev-parse", "--git-common-dir")
	if err != nil {
		return err
	}
	mainCommon, err := e.gitRead(ctx, e.proj.Path, "rev-parse", "--git-common-dir")
	if err != nil {
		return err
	}
	canonical := func(base, value string) string {
		value = strings.TrimSpace(value)
		if !filepath.IsAbs(value) {
			value = filepath.Join(base, value)
		}
		resolved, err := filepath.EvalSymlinks(value)
		if err == nil {
			return resolved
		}
		return filepath.Clean(value)
	}
	if canonical(rec.Worktree, top) != canonical(rec.Worktree, rec.Worktree) || strings.TrimSpace(branch) != rec.Branch || canonical(rec.Worktree, common) != canonical(e.proj.Path, mainCommon) {
		return errors.New("existing worktree does not match this run")
	}
	return nil
}
