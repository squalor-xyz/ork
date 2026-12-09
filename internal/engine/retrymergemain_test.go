// SPDX-License-Identifier: GPL-3.0-or-later

package engine

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/squalor-xyz/ork/internal/runrec"
)

// S695 (adj 738 retry.merge-main, adj 739 retry.merge-main-failure, adj 740
// retry.merge-main-checks-first): ork retry --merge-main fast-forwards the
// run's branch to main, and the checks run again before any role.

// pauseAtRounds puts the landing environment's run at a rounds pause after a
// red round 2: paused, pending kind rounds with state implement, no commit, and
// the uncommitted feature.txt that newLandEnv wrote in the worktree.
func (env *landEnv) pauseAtRounds() {
	env.t.Helper()
	if err := env.run.Update(func(r *runrec.Record) {
		r.State = runrec.StatePaused
		r.Card = nil
		r.Round, r.RoundLimit = 2, 2
		r.Feedback = &runrec.Feedback{Kind: "checks", File: "checks-2.log"}
		r.Pending = &runrec.Pending{Kind: runrec.PendingRounds, State: runrec.StateImplement, Role: RoleImplementer, Round: 3, Reason: "round 2 ended red: checks failed (FAIL)"}
		r.Reason = r.Pending.Reason
	}); err != nil {
		env.t.Fatal(err)
	}
}

// mergeWrites counts the merge writes the record logs.
func mergeWrites(rec runrec.Record) []runrec.Write {
	var out []runrec.Write
	for _, w := range rec.Writes {
		if w.Tool == "git" && len(w.Argv) > 0 && w.Argv[0] == "merge" {
			out = append(out, w)
		}
	}
	return out
}

func (env *landEnv) head() string { return gitRun(env.t, env.W, "rev-parse", "HEAD") }

func (env *landEnv) hasMain() bool {
	return exec.Command("git", "-C", env.W, "merge-base", "--is-ancestor", "main", "HEAD").Run() == nil
}

// sameRecord checks the fields a refused retry leaves as they were. The write
// log is left out: a git call that failed is logged.
func (env *landEnv) sameRecord(before runrec.Record) {
	env.t.Helper()
	got := env.run.Snapshot()
	if got.State != before.State || got.Round != before.Round || got.RoundLimit != before.RoundLimit || got.Reason != before.Reason || got.RecheckSlice != before.RecheckSlice ||
		!reflect.DeepEqual(got.Pending, before.Pending) || !reflect.DeepEqual(got.Feedback, before.Feedback) || !reflect.DeepEqual(got.Resume, before.Resume) ||
		!reflect.DeepEqual(got.QueuedQuestions, before.QueuedQuestions) || got.ChainFrom != before.ChainFrom {
		env.t.Errorf("the refused retry changed the record:\nbefore %+v pending %+v\nafter  %+v pending %+v", before, before.Pending, got, got.Pending)
	}
}

func TestRetryMergeMainMergesMainBeforeTheChecks(t *testing.T) {
	env := newLandEnv(t)
	env.pauseAtRounds()
	tip := env.moveBase("base.txt", "from main\n")
	var rolesAtFirstCheck = -1
	env.beforeCheck = func() {
		if rolesAtFirstCheck < 0 {
			rolesAtFirstCheck = len(env.runner.requests())
		}
	}
	if err := env.e.RetryWith(context.Background(), RetryOptions{MergeMain: true}); err != nil {
		t.Fatal(err)
	}
	if !env.hasMain() || env.head() != tip {
		t.Errorf("branch tip %s, want main's tip %s", env.head(), tip)
	}
	if b, err := os.ReadFile(filepath.Join(env.W, "feature.txt")); err != nil || string(b) != "the slice\n" {
		t.Errorf("feature.txt = %q, %v", b, err)
	}
	if status := gitRun(t, env.W, "status", "--porcelain"); status != "?? feature.txt" {
		t.Errorf("worktree status %q, want only the uncommitted feature.txt", status)
	}
	rec := env.run.Snapshot()
	writes := mergeWrites(rec)
	if len(writes) != 1 || strings.Join(writes[0].Argv, " ") != "merge --ff-only main" {
		t.Errorf("merge writes %+v, want one merge --ff-only main", writes)
	}
	if calls := env.gitCalls(); indexOf(calls, "W: merge --ff-only main") < 0 {
		t.Errorf("git calls %q", calls)
	}
	if len(env.seen) == 0 || !env.seen[0].hasBase {
		t.Errorf("the first check saw %+v, want the worktree to hold main", env.seen)
	}
	if rolesAtFirstCheck != 0 {
		t.Errorf("%d role requests before the first check, want none", rolesAtFirstCheck)
	}
}

func TestRetryMergeMainRerunsTheChecksNotTheImplementer(t *testing.T) {
	env := newLandEnv(t)
	env.pauseAtRounds()
	env.moveBase("base.txt", "from main\n")
	if err := env.e.RetryWith(context.Background(), RetryOptions{MergeMain: true}); err != nil {
		t.Fatal(err)
	}
	roles := env.runner.roles()
	if len(roles) == 0 || !strings.HasPrefix(roles[0], RoleReviewer+"-") {
		t.Errorf("roles %q, want the reviewer first", roles)
	}
	for _, r := range roles {
		if strings.HasPrefix(r, RoleImplementer+"-") {
			t.Errorf("an implementer round ran: %q", roles)
		}
	}
	if len(env.checks.calls) == 0 {
		t.Error("no check ran")
	}
}

func TestRetryMergeMainStillRedGetsTheGrantedFixRounds(t *testing.T) {
	env := newLandEnv(t)
	env.pauseAtRounds()
	env.moveBase("base.txt", "from main\n")
	env.checks.outputs = redRounds("after the merge", 4)
	var first runrec.Record
	env.beforeCheck = func() {
		if first.ID == "" {
			first = env.run.Snapshot()
		}
	}
	var kinds []string
	env.runner.script = func(req Request, n int) (Result, error) {
		if req.Role == RoleImplementer {
			if fb := env.run.Snapshot().Feedback; fb != nil {
				kinds = append(kinds, fb.Kind)
			}
		}
		return Result{}, nil
	}
	if err := env.e.RetryWith(context.Background(), RetryOptions{MergeMain: true}); err != nil {
		t.Fatal(err)
	}
	if first.State != runrec.StateChecks || first.Round != 3 || first.RoundLimit != 5 || first.Feedback != nil {
		t.Errorf("entering the checks: state %q round %d limit %d feedback %+v, want checks, round 3, limit 5, none", first.State, first.Round, first.RoundLimit, first.Feedback)
	}
	if got := env.runner.roles(); !reflect.DeepEqual(got, []string{"implementer-4", "implementer-5"}) {
		t.Errorf("roles %q, want implementer fix rounds 4 and 5", got)
	}
	if !reflect.DeepEqual(kinds, []string{"checks", "checks"}) {
		t.Errorf("feedback kinds %q, want checks twice", kinds)
	}
	rec := env.run.Snapshot()
	if rec.State != runrec.StatePaused || rec.Pending == nil || rec.Pending.Kind != runrec.PendingRounds || rec.Round != 5 {
		t.Errorf("end state %q round %d pending %+v, want a rounds pause at round 5", rec.State, rec.Round, rec.Pending)
	}
}

func TestRetryMergeMainRefusesWhenAnUncommittedFileIsChangedOnMain(t *testing.T) {
	env := newLandEnv(t)
	env.pauseAtRounds()
	writeFile(t, filepath.Join(env.W, "shared.txt"), "mine\n")
	env.moveBase("shared.txt", "two\n")
	before, tip := env.run.Snapshot(), env.head()
	err := env.e.RetryWith(context.Background(), RetryOptions{MergeMain: true})
	if err == nil || !IsRefusal(err) || !strings.Contains(err.Error(), "git merge --ff-only") || !strings.Contains(err.Error(), "shared.txt") {
		t.Fatalf("err = %v, want a refusal that names git merge --ff-only and shared.txt", err)
	}
	env.sameRecord(before)
	if env.head() != tip {
		t.Errorf("branch tip moved to %s", env.head())
	}
	if b, _ := os.ReadFile(filepath.Join(env.W, "shared.txt")); string(b) != "mine\n" {
		t.Errorf("shared.txt = %q", b)
	}
	if len(env.runner.requests()) != 0 {
		t.Error("a role ran")
	}
}

func TestRetryMergeMainRefusesWhenTheBranchHasItsOwnCommits(t *testing.T) {
	env := newLandEnv(t)
	env.pauseAtRounds()
	writeFile(t, filepath.Join(env.W, "own.txt"), "own\n")
	gitRun(t, env.W, "add", "own.txt")
	gitRun(t, env.W, "commit", "-q", "-m", "own commit")
	env.moveBase("base.txt", "from main\n")
	before, tip := env.run.Snapshot(), env.head()
	err := env.e.RetryWith(context.Background(), RetryOptions{MergeMain: true})
	if err == nil || !IsRefusal(err) || !strings.Contains(err.Error(), "Not possible to fast-forward") {
		t.Fatalf("err = %v, want a refusal with git's text", err)
	}
	env.sameRecord(before)
	if env.head() != tip {
		t.Errorf("branch tip moved to %s", env.head())
	}
	if len(env.runner.requests()) != 0 {
		t.Error("a role ran")
	}
}

func TestRetryMergeMainRefusesWhenMainIsAlreadyInTheBranch(t *testing.T) {
	env := newLandEnv(t)
	env.pauseAtRounds()
	before := env.run.Snapshot()
	err := env.e.RetryWith(context.Background(), RetryOptions{MergeMain: true})
	if err == nil || !IsRefusal(err) || !strings.Contains(err.Error(), "already has main") {
		t.Fatalf("err = %v, want a refusal that says the branch already has main", err)
	}
	env.sameRecord(before)
	if got := mergeWrites(env.run.Snapshot()); len(got) != 0 {
		t.Errorf("merge writes %+v", got)
	}
	if indexOf(env.gitCalls(), "W: merge ") >= 0 {
		t.Errorf("git calls %q include a merge", env.gitCalls())
	}
	if len(env.runner.requests()) != 0 || len(env.checks.calls) != 0 {
		t.Error("a role or a check ran")
	}
}

func TestRetryMergeMainIsRefusedOutsideAPlainPause(t *testing.T) {
	tests := []struct {
		name  string
		setup func(r *runrec.Record)
		want  string
	}{
		{"question pause", func(r *runrec.Record) {
			r.Pending = &runrec.Pending{Kind: runrec.PendingQuestion, State: runrec.StateImplement, Role: RoleImplementer, Question: "which?", Reason: "asks"}
		}, "waits for an answer"},
		{"land pause", func(r *runrec.Record) {
			r.Pending = &runrec.Pending{Kind: runrec.PendingError, State: runrec.StateLand, Reason: "the checks failed in land"}
		}, "land"},
		{"run with a commit", func(r *runrec.Record) {
			r.Commit = &runrec.Commit{SHA: "abc123", Title: "S01"}
		}, "commit"},
		{"stopped run", func(r *runrec.Record) {
			r.State, r.StoppedFrom, r.Pending = runrec.StateStopped, runrec.StateImplement, nil
		}, "ork retry"},
		{"queued sibling question", func(r *runrec.Record) {
			r.QueuedQuestions = []runrec.Pending{{Kind: runrec.PendingQuestion, State: runrec.StateReview, Role: RoleReviewer, Question: "sibling?", Reason: "asks"}}
		}, "queued"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			env := newLandEnv(t)
			env.pauseAtRounds()
			env.moveBase("base.txt", "from main\n")
			if err := env.run.Update(tt.setup); err != nil {
				t.Fatal(err)
			}
			before, tip := env.run.Snapshot(), env.head()
			err := env.e.RetryWith(context.Background(), RetryOptions{MergeMain: true})
			if err == nil || !IsRefusal(err) || !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("err = %v, want a refusal that contains %q", err, tt.want)
			}
			env.sameRecord(before)
			if env.head() != tip || indexOf(env.gitCalls(), "W: merge ") >= 0 {
				t.Errorf("git moved: head %s, calls %q", env.head(), env.gitCalls())
			}
			if len(env.runner.requests()) != 0 || len(env.checks.calls) != 0 {
				t.Error("a role or a check ran")
			}
		})
	}
}

// The checks run before the implementer's next round, which is where a note
// goes, so a note at a rounds pause is refused before the merge.
func TestRetryMergeMainTakesNoNoteAtARoundsPause(t *testing.T) {
	env := newLandEnv(t)
	env.pauseAtRounds()
	env.moveBase("base.txt", "from main\n")
	before, tip := env.run.Snapshot(), env.head()
	err := env.e.RetryWith(context.Background(), RetryOptions{MergeMain: true, Note: "look at the golden"})
	if err == nil || !IsRefusal(err) || !strings.Contains(err.Error(), "takes no note") {
		t.Fatalf("err = %v, want a refusal that says the retry takes no note", err)
	}
	env.sameRecord(before)
	if env.head() != tip || len(env.runner.requests()) != 0 {
		t.Errorf("git moved or a role ran: head %s", env.head())
	}
}

// Guard: a plain retry writes no git, even when main is ahead.
func TestRetryWithoutMergeMainWritesNoGit(t *testing.T) {
	env := newLandEnv(t)
	env.pauseAtRounds()
	env.moveBase("base.txt", "from main\n")
	if err := env.e.RetryWith(context.Background(), RetryOptions{}); err != nil {
		t.Fatal(err)
	}
	if got := mergeWrites(env.run.Snapshot()); len(got) != 0 {
		t.Errorf("merge writes %+v", got)
	}
	if indexOf(env.gitCalls(), "W: merge ") >= 0 {
		t.Errorf("git calls %q include a merge", env.gitCalls())
	}
	if env.hasMain() {
		t.Error("a plain retry moved the branch to main")
	}
	if roles := env.runner.roles(); len(roles) == 0 || roles[0] != "implementer-3" {
		t.Errorf("roles %q, want the implementer round 3 first", roles)
	}
}

func TestSetResumeKeepsMergeMainAndRefusesItForABadPause(t *testing.T) {
	env := newLandEnv(t)
	env.pauseAtRounds()
	env.moveBase("base.txt", "from main\n")
	if err := env.e.SetResume(runrec.ResumeRequest{Method: runrec.ResumeRetry, MergeMain: true}); err != nil {
		t.Fatal(err)
	}
	rec := env.run.Snapshot()
	if rec.Resume == nil || !rec.Resume.MergeMain {
		t.Fatalf("resume = %+v, want MergeMain", rec.Resume)
	}
	if indexOf(env.gitCalls(), "W: merge ") >= 0 || env.hasMain() {
		t.Error("SetResume merged main; the merge belongs to the start")
	}

	bad := newLandEnv(t)
	bad.pauseAtRounds()
	if err := bad.run.Update(func(r *runrec.Record) {
		r.Pending = &runrec.Pending{Kind: runrec.PendingError, State: runrec.StateLand, Reason: "the checks failed in land"}
	}); err != nil {
		t.Fatal(err)
	}
	err := bad.e.SetResume(runrec.ResumeRequest{Method: runrec.ResumeRetry, MergeMain: true})
	if err == nil || !IsRefusal(err) || !strings.Contains(err.Error(), "land") {
		t.Fatalf("err = %v, want a refusal for a land pause", err)
	}
	if got := bad.run.Snapshot(); got.Resume != nil {
		t.Errorf("resume = %+v, want none", got.Resume)
	}
	// The same pause is accepted without the flag.
	if err := bad.e.SetResume(runrec.ResumeRequest{Method: runrec.ResumeRetry}); err != nil {
		t.Errorf("plain SetResume: %v", err)
	}
}
