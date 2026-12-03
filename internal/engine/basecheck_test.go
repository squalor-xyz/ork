// SPDX-License-Identifier: GPL-3.0-or-later

package engine

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/squalor-xyz/ork/internal/runrec"
)

const baseProblem = "S899: slice file is in the wrong folder for status 'retired'"

// Shell glob order supplies stable problem ordering. awk JSON-escapes each line.
var problemSlicer = strings.Replace(fakeSlicerScript, `check) echo`, `check)
 if [ -f "$d/base-check-fails" ]; then case "$root" in */tmp/base-check-*) exit 2;; esac; fi
 set -- "$root"/*.problem
 if [ -f "$1" ]; then
   printf '{"ok":false,"stale_render":[],"stale_sync":[],"problems":['
   sep=""
   for p in "$@"; do
     printf '%s' "$sep"
     awk 'BEGIN { ORS="" } { gsub(/\\/, "\\\\"); gsub(/"/, "\\\""); printf "\"%s\"", $0 }' "$p"
     sep=,
   done
   printf '],"warnings":[]}\n'
   exit 1
 fi
 echo`, 1)

func TestSplitBaseRed(t *testing.T) {
	for _, tc := range []struct {
		name                   string
		branch, base, red, own []string
	}{
		{"intersection", []string{"a", "b"}, []string{"b", "c"}, []string{"b"}, []string{"a"}},
		{"empty", []string{"a", "b"}, nil, nil, []string{"a", "b"}},
		{"all", []string{"a", "b"}, []string{"b", "a"}, []string{"a", "b"}, nil},
		{"exact", []string{"a", "A", "a "}, []string{"a"}, []string{"a"}, []string{"A", "a "}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			red, own := splitBaseRed(tc.branch, tc.base)
			if !slices.Equal(red, tc.red) {
				t.Errorf("base-red %q, want %q", red, tc.red)
			}
			if !slices.Equal(own, tc.own) {
				t.Errorf("own %q, want %q", own, tc.own)
			}
		})
	}
}

func baseProblemEnv(t *testing.T) (*landEnv, string) {
	t.Helper()
	env := newLandEnv(t)
	replaceFake(t, filepath.Join(env.fakes, "slicer"), problemSlicer)
	commit := env.moveBase("S899.problem", baseProblem+"\n")
	return env, commit
}

func landingFixBrief(env *landEnv) string {
	for _, r := range env.runner.requests() {
		if strings.Contains(r.Brief, "## Landing blocked") {
			return r.Brief
		}
	}
	return ""
}

func requireBasePause(t *testing.T, env *landEnv, commit string) runrec.Record {
	t.Helper()
	rec := requireState(t, env.e, runrec.StatePaused)
	if rec.Pending == nil || rec.Pending.Kind != runrec.PendingError || rec.Pending.State != runrec.StateLand {
		t.Fatalf("pending = %+v", rec.Pending)
	}
	if !strings.HasPrefix(rec.Reason, "land paused: base-red:") {
		t.Errorf("reason = %q", rec.Reason)
	}
	for _, part := range []string{baseProblem, "main", commit[:8], "ork retry " + rec.ID} {
		if !strings.Contains(rec.Reason, part) {
			t.Errorf("reason missing %q: %s", part, rec.Reason)
		}
	}
	if rec.LandFixes != 0 || !rec.LandRecheck {
		t.Errorf("fixes=%d recheck=%v", rec.LandFixes, rec.LandRecheck)
	}
	if brief := landingFixBrief(env); brief != "" {
		t.Errorf("unexpected fix brief: %s", brief)
	}
	if indexOf(env.gitCalls(), "P: merge --ff-only") >= 0 {
		t.Error("fast-forward on base-red")
	}
	return rec
}

func requireBaseRecord(t *testing.T, env *landEnv, rec runrec.Record, commit string) {
	t.Helper()
	var row struct {
		BaseRedProblems []string `json:"base_red_problems"`
		BaseRedCommit   string   `json:"base_red_commit"`
	}
	check := rec.Checks[0]
	b, _ := json.Marshal(check)
	if err := json.Unmarshal(b, &row); err != nil {
		t.Fatal(err)
	}
	if check.OK || !slices.Equal(row.BaseRedProblems, []string{baseProblem}) || row.BaseRedCommit != commit {
		t.Errorf("check record = %s", b)
	}
	log, err := os.ReadFile(filepath.Join(env.run.Dir(), check.Log))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(log), "base-red (also on main at "+commit[:8]+"): "+baseProblem) {
		t.Errorf("missing base-red log: %s", log)
	}
	if check.LogSHA256 != fmt.Sprintf("%x", sha256.Sum256(log)) {
		t.Error("stale log digest")
	}
}

func TestLandPausesOnBaseRedSlicerProblems(t *testing.T) {
	env, commit := baseProblemEnv(t)
	env.approve()
	rec := requireBasePause(t, env, commit)
	requireBaseRecord(t, env, rec, commit)
	calls := env.gitCalls()
	add := indexOf(calls, "W: worktree add --detach ")
	dir := filepath.Join(env.run.Dir(), "tmp", "base-check-1")
	remove := indexOf(calls, "W: worktree remove --force "+dir)
	if add < 0 || remove <= add || calls[add] != "W: worktree add --detach "+dir+" "+commit {
		t.Errorf("checkout lifecycle: %q", calls)
	}
	if _, err := os.Stat(dir); !os.IsNotExist(err) {
		t.Errorf("checkout remains: %v", err)
	}
}

func TestLandBaseRedRetryLandsAfterTheBaseIsFixed(t *testing.T) {
	for _, fixed := range []bool{false, true} {
		t.Run(fmt.Sprint(fixed), func(t *testing.T) {
			env, commit := baseProblemEnv(t)
			env.approve()
			requireBasePause(t, env, commit)
			if fixed {
				gitRun(t, env.P, "rm", "-q", "S899.problem")
				gitRun(t, env.P, "commit", "-qm", "fix base")
			}
			if err := env.e.Retry(context.Background()); err != nil {
				t.Fatal(err)
			}
			if fixed {
				requireState(t, env.e, runrec.StateCommitted)
				if indexOf(env.gitCalls(), "P: merge --ff-only") < 0 {
					t.Error("no fast-forward after base fixed")
				}
			} else {
				requireBasePause(t, env, commit)
			}
		})
	}
}

func TestLandSendsOwnSlicerProblemsToTheFixRound(t *testing.T) {
	env, commit := baseProblemEnv(t)
	writeFile(t, filepath.Join(env.W, "S04.problem"), "S04: own problem\n")
	env.approve()
	brief := landingFixBrief(env)
	for _, part := range []string{"## Landing blocked", "base-red", baseProblem, "already on main", "Do not edit tracking files"} {
		if !strings.Contains(brief, part) {
			t.Errorf("brief missing %q", part)
		}
	}
	requireBaseRecord(t, env, env.run.Snapshot(), commit)
}

func TestLandBaseCheckFailureKeepsTodaysPath(t *testing.T) {
	env, _ := baseProblemEnv(t)
	writeFile(t, filepath.Join(env.fakes, "base-check-fails"), "")
	env.approve()
	if landingFixBrief(env) == "" {
		t.Error("no fix round")
	}
	rec := env.run.Snapshot()
	log, err := os.ReadFile(filepath.Join(env.run.Dir(), rec.Checks[0].Log))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(log), "base check failed:") {
		t.Errorf("missing base failure: %s", log)
	}
}

func TestLandRedCommandIsNotBaseRed(t *testing.T) {
	env, _ := baseProblemEnv(t)
	red := CheckOutput{Output: "FAIL TestGolden sidebar\n"}
	env.setCheckOutputs(red, red)
	env.approve()
	if brief := landingFixBrief(env); !strings.Contains(brief, "base-red") || !strings.Contains(brief, baseProblem) {
		t.Error("missing base-red fix brief")
	}
	if strings.HasPrefix(env.run.Snapshot().Reason, "land paused: base-red:") {
		t.Error("red command paused as base-red")
	}
}
