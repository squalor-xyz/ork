// SPDX-License-Identifier: GPL-3.0-or-later

package engine

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/squalor-xyz/ork/internal/runrec"
)

// filingEngine builds an engine over a publish env whose run holds the given
// findings. Its deps carry the env's state directory and a fresh landing set.
func filingEngine(t *testing.T, e *publishEnv, findings []runrec.Finding) *Engine {
	t.Helper()
	e.deps.StateDir = e.state
	e.deps.Landings = &Landings{}
	store := &runrec.Store{Dir: filepath.Join(e.root, "runs")}
	run, err := store.Create(runrec.Record{ID: "run1", Item: "S1", Project: "ork", Findings: findings})
	if err != nil {
		t.Fatal(err)
	}
	return newEngine(e.deps, e.project(), run)
}

func publishLaterFinding(title, text string, scores *runrec.FindingScores) runrec.Finding {
	return runrec.Finding{Kind: runrec.FindingLater, Role: "reviewer", Round: 1, Title: title, Text: text, Scores: scores}
}

func originCount(t *testing.T, e *publishEnv) int {
	t.Helper()
	out := gitRun(t, e.origin, "rev-list", "--count", "main")
	n := 0
	for _, c := range out {
		if c >= '0' && c <= '9' {
			n = n*10 + int(c-'0')
		}
	}
	return n
}

func originFile(t *testing.T, e *publishEnv, path string) string {
	t.Helper()
	cmd := exec.Command("git", "-C", e.origin, "show", "main:"+path)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git show main:%s: %v\n%s", path, err, out)
	}
	return string(out)
}

func readFile(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func noTempWorktree(t *testing.T, e *publishEnv) {
	t.Helper()
	if entries, err := os.ReadDir(filepath.Join(publishDir(e.state, e.A), "worktree")); err == nil {
		t.Fatalf("temporary worktree left behind: %v", entries)
	}
	if out := gitRun(t, e.A, "worktree", "list", "--porcelain"); strings.Contains(out, publishDir(e.state, e.A)) {
		t.Fatalf("temporary worktree still registered:\n%s", out)
	}
}

func TestFileLaterPublishesOneCommit(t *testing.T) {
	e := newPublishEnv(t)
	eng := filingEngine(t, e, []runrec.Finding{
		publishLaterFinding("Add a retry", "Retries help.", &runrec.FindingScores{Importance: 2, Urgency: 1, Effort: 2}),
	})
	before := originCount(t, e)
	id, err := eng.FileLater(context.Background(), 1)
	if err != nil {
		t.Fatal(err)
	}
	if id != "S1" {
		t.Fatalf("id = %q, want S1", id)
	}
	if got := originCount(t, e); got != before+1 {
		t.Fatalf("origin commits = %d, want %d (one new commit)", got, before+1)
	}
	if got := originFile(t, e, "items/S1"); !strings.Contains(got, "Add a retry") {
		t.Fatalf("origin items/S1 = %q, want the title", got)
	}
	if got := originFile(t, e, "specs/S1.md"); !strings.Contains(got, "Retries help.") {
		t.Fatalf("origin specs/S1.md = %q, want the Why text", got)
	}
	if got := originFile(t, e, "sets/S1"); !strings.Contains(got, "--importance") {
		t.Fatalf("origin sets/S1 = %q, want proposed scores", got)
	}
	if gitRun(t, e.A, "status", "--porcelain") != "" {
		t.Fatal("main checkout is not clean")
	}
	if gitRun(t, e.A, "rev-parse", "HEAD") != gitRun(t, e.origin, "rev-parse", "main") {
		t.Fatal("main checkout is not level with origin")
	}
	if got := eng.Snapshot().Findings[0].Filed; got != "S1" {
		t.Fatalf("finding filed = %q, want S1", got)
	}
	noTempWorktree(t, e)
}

func TestFileLaterBlockedKeepsTheFindingOpen(t *testing.T) {
	dirty := func(t *testing.T, e *publishEnv) {
		writeFile(t, filepath.Join(e.A, "dirty.txt"), "uncommitted\n")
	}
	held := func(t *testing.T, e *publishEnv) {
		release, ok := e.deps.Landings.TryAcquire(e.A)
		if !ok {
			t.Fatal("landing slot was not free to hold")
		}
		t.Cleanup(release)
	}
	brokenFetch := func(t *testing.T, e *publishEnv) {
		gitRun(t, e.A, "remote", "set-url", "origin", filepath.Join(e.root, "missing.git"))
	}
	for _, tc := range []struct {
		name  string
		setup func(t *testing.T, e *publishEnv)
		// want is a substring of the returned error
		want string
	}{
		{"dirty checkout", dirty, "uncommitted changes"},
		{"held landing slot", held, "holds"},
		{"failed fetch", brokenFetch, "fetch in ork"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e := newPublishEnv(t)
			eng := filingEngine(t, e, []runrec.Finding{publishLaterFinding("Blocked finding", "text", nil)})
			before := originCount(t, e)
			tc.setup(t, e)
			id, err := eng.FileLater(context.Background(), 1)
			if err == nil {
				t.Fatalf("err = nil, want a blocked error")
			}
			if tc.want != "" && !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("err = %v, want it to mention %q", err, tc.want)
			}
			if id != "" {
				t.Fatalf("id = %q, want none", id)
			}
			if got := originCount(t, e); got != before {
				t.Fatalf("origin commits = %d, want %d (unchanged)", got, before)
			}
			if eng.Snapshot().Findings[0].Filed != "" {
				t.Fatal("finding was marked filed")
			}
			if b, rerr := os.ReadFile(e.log); rerr == nil && strings.Contains(string(b), "add") {
				t.Fatalf("slicer add ran on a blocked filing:\n%s", b)
			}
		})
	}
}

func TestFileLaterKeepsTheFastForwardWarning(t *testing.T) {
	e := newPublishEnv(t)
	eng := filingEngine(t, e, []runrec.Finding{publishLaterFinding("Warned finding", "text", nil)})
	// The hook runs on the first add, after the readiness check: it makes a
	// local commit in A, so the push succeeds but the fast-forward of A
	// cannot run.
	writeFile(t, e.hook, "printf 'diverge\\n' > \""+e.A+"/diverge.txt\"\ngit -C \""+e.A+"\" add -A\ngit -C \""+e.A+"\" commit -q -m diverge\n")
	before := originCount(t, e)
	id, err := eng.FileLater(context.Background(), 1)
	if err != nil {
		t.Fatal(err)
	}
	if id != "S1" {
		t.Fatalf("id = %q, want S1", id)
	}
	if got := originCount(t, e); got != before+1 {
		t.Fatalf("origin commits = %d, want %d", got, before+1)
	}
	if got := eng.Snapshot().Findings[0].Filed; got != "S1" {
		t.Fatalf("finding filed = %q, want S1", got)
	}
	warning := eng.Snapshot().FilingWarning
	if warning == "" {
		t.Fatal("FilingWarning is empty, want the fast-forward failure")
	}
	if !strings.Contains(strings.ToLower(warning), "fast-forward") {
		t.Fatalf("FilingWarning = %q, want it to name the fast-forward failure", warning)
	}
	noTempWorktree(t, e)
}

func TestFileNewSlicePublishesOrRefuses(t *testing.T) {
	e := newPublishEnv(t)
	e.deps.StateDir = e.state
	e.deps.Landings = &Landings{}
	cfg := NewSliceConfig{Project: e.project(), Title: "Brand new", Why: "Because it helps.", TempDir: e.root}
	before := originCount(t, e)
	id, _, warning, err := FileNewSlice(context.Background(), e.deps, cfg)
	if err != nil {
		t.Fatal(err)
	}
	if id == "" {
		t.Fatal("no id returned")
	}
	if warning != "" {
		t.Fatalf("warning = %q, want empty", warning)
	}
	if got := originCount(t, e); got != before+1 {
		t.Fatalf("origin commits = %d, want %d", got, before+1)
	}
	if gitRun(t, e.A, "rev-parse", "HEAD") != gitRun(t, e.origin, "rev-parse", "main") {
		t.Fatal("main checkout is not level with origin")
	}
	// Dirty checkout: refuses with no id and no slicer add.
	writeFile(t, filepath.Join(e.A, "dirty.txt"), "uncommitted\n")
	logBefore := readFile(t, e.log)
	id, _, _, err = FileNewSlice(context.Background(), e.deps, NewSliceConfig{Project: e.project(), Title: "Another one", Why: "Why.", TempDir: e.root})
	if err == nil || !strings.Contains(err.Error(), "uncommitted changes") {
		t.Fatalf("err = %v, want uncommitted changes", err)
	}
	if id != "" {
		t.Fatalf("id = %q, want none", id)
	}
	if got := readFile(t, e.log); got != logBefore {
		t.Fatalf("slicer log changed on a refused filing:\n%s", got)
	}
}

func TestFileSliversPublishOneCommit(t *testing.T) {
	e := newPublishEnv(t)
	e.deps.StateDir = e.state
	e.deps.Landings = &Landings{}
	before := originCount(t, e)
	ids, warning, err := FileSlivers(context.Background(), e.deps, e.project(), "S1", []CarvedSliver{
		{Title: "First sliver", Files: []string{"a.go"}, Tests: []string{"TestA"}, Checks: []string{"go test"}},
		{Title: "Second sliver", Files: []string{"b.go"}, Tests: []string{"TestB"}, Checks: []string{"go test"}},
	}, e.root)
	if err != nil {
		t.Fatal(err)
	}
	if warning != "" {
		t.Fatalf("warning = %q, want empty", warning)
	}
	if len(ids) != 2 || ids[0] != "S1" || ids[1] != "S2" {
		t.Fatalf("ids = %v, want [S1 S2] in sliver order", ids)
	}
	if got := originCount(t, e); got != before+1 {
		t.Fatalf("origin commits = %d, want %d (one commit)", got, before+1)
	}
	noTempWorktree(t, e)
}

func TestFileSliversPublishNothingOnAFailedSliver(t *testing.T) {
	e := newPublishEnv(t)
	e.deps.StateDir = e.state
	e.deps.Landings = &Landings{}
	writeFile(t, filepath.Join(e.root, "promote-fail"), "S2")
	before := originCount(t, e)
	ids, _, err := FileSlivers(context.Background(), e.deps, e.project(), "S1", []CarvedSliver{
		{Title: "First sliver", Files: []string{"a.go"}},
		{Title: "Second sliver", Files: []string{"b.go"}},
	}, e.root)
	if err == nil {
		t.Fatal("err = nil, want the failed promote")
	}
	if len(ids) != 0 {
		t.Fatalf("ids = %v, want none", ids)
	}
	if got := originCount(t, e); got != before {
		t.Fatalf("origin commits = %d, want %d (unchanged)", got, before)
	}
	if gitRun(t, e.A, "status", "--porcelain") != "" {
		t.Fatal("main checkout is not clean")
	}
}

func TestFileNewSliceRetryFastForwardsWithoutACommit(t *testing.T) {
	e := newPublishEnv(t)
	e.deps.StateDir = e.state
	e.deps.Landings = &Landings{}
	cfg := NewSliceConfig{Project: e.project(), Title: "Retry ff", Why: "Why.", TempDir: e.root}
	writeFile(t, e.hook, "mkdir -p \""+e.A+"/items\"\nprintf 'untracked\\n' > \""+e.A+"/items/S1\"")
	_, _, warning, err := FileNewSlice(context.Background(), e.deps, cfg)
	if err != nil {
		t.Fatal(err)
	}
	if warning == "" {
		t.Fatal("first filing has no fast-forward warning")
	}
	if err := os.Remove(filepath.Join(e.A, "items", "S1")); err != nil {
		t.Fatal(err)
	}
	id, _, warning, err := FileNewSlice(context.Background(), e.deps, cfg)
	if err != nil || id != "S1" || warning != "" {
		t.Fatalf("retry: id %q warning %q err %v, want S1, empty warning, no error", id, warning, err)
	}
	if gitRun(t, e.A, "rev-parse", "HEAD") != gitRun(t, e.origin, "rev-parse", "main") {
		t.Fatal("main checkout is not level with origin after the retry")
	}
}
