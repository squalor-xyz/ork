// SPDX-License-Identifier: GPL-3.0-or-later

package engine

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/squalor-xyz/ork/internal/clitest"
	"github.com/squalor-xyz/ork/internal/runrec"
)

func insertionConflict(t *testing.T, path, branch, base string) *landEnv {
	t.Helper()
	env := newLandEnv(t)
	env.moveBase(path, "a\nb\nc\n")
	gitRun(t, env.W, "merge", "--no-edit", "main")
	writeFile(t, filepath.Join(env.W, path), branch)
	env.moveBase(path, base)
	return env
}

// Read the persisted JSON as well as its public field name.
func keptInsertions(t *testing.T, env *landEnv) []string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(env.run.Dir(), "run.json"))
	if err != nil {
		t.Fatal(err)
	}
	var saved struct {
		Kept []string `json:"kept_insertions"`
	}
	if err := json.Unmarshal(b, &saved); err != nil {
		t.Fatal(err)
	}
	return saved.Kept
}

func TestLandKeepsBothInsertions(t *testing.T) {
	env := insertionConflict(t, "list.txt", "a\nb\nx\nc\n", "a\nb\ny\nc\n")
	env.approve()
	requireState(t, env.e, runrec.StateCommitted)
	if got := gitRun(t, env.P, "show", "main:list.txt"); got != "a\nb\nx\ny\nc" {
		t.Errorf("merged content = %q", got)
	}
	if got := keptInsertions(t, env); !slices.Equal(got, []string{"list.txt"}) {
		t.Errorf("kept = %v", got)
	}
	if got := gitRun(t, env.P, "log", "--merges", "-1", "--format=%B", "main"); !strings.Contains(got, "ork kept both insertions (branch first) in list.txt") {
		t.Errorf("merge message = %q", got)
	}
	if indexOf(env.gitCalls(), "P: merge --ff-only") < 0 {
		t.Error("did not fast-forward")
	}
}

func TestLandPausesWhenAConflictChangesABaseLine(t *testing.T) {
	env := insertionConflict(t, "list.txt", "a\nB1\nc\n", "a\nB2\nc\n")
	env.approve()
	rec := requireConflictPause(t, env)
	if !strings.Contains(rec.Reason, "list.txt") {
		t.Errorf("reason = %q", rec.Reason)
	}
	if !hasConflictMarkers(filepath.Join(env.W, "list.txt")) {
		t.Error("markers lost")
	}
	if got := keptInsertions(t, env); len(got) != 0 {
		t.Errorf("kept = %v", got)
	}
}

func TestLandKeepsInsertionsAndPausesOnTheRest(t *testing.T) {
	env := insertionConflict(t, "list.txt", "a\nb\nx\nc\n", "a\nb\ny\nc\n")
	writeFile(t, filepath.Join(env.W, "shared.txt"), "branch\n")
	env.moveBase("shared.txt", "base\n")
	env.approve()
	rec := requireConflictPause(t, env)
	if !strings.Contains(rec.Reason, "shared.txt") || strings.Contains(rec.Reason, "list.txt") {
		t.Errorf("reason = %q", rec.Reason)
	}
	if got := unmerged(t, env); got != "shared.txt" {
		t.Errorf("unmerged = %q", got)
	}
	if got := gitRun(t, env.W, "show", ":list.txt"); got != "a\nb\nx\ny\nc" {
		t.Errorf("staged content = %q", got)
	}
	if got := keptInsertions(t, env); !slices.Equal(got, []string{"list.txt"}) {
		t.Errorf("kept = %v", got)
	}
	writeFile(t, filepath.Join(env.W, "shared.txt"), "merged\n")
	if err := env.e.Retry(context.Background()); err != nil {
		t.Fatal(err)
	}
	requireState(t, env.e, runrec.StateCommitted)
	if got := gitRun(t, env.P, "log", "--merges", "-1", "--format=%B", "main"); !strings.Contains(got, "ork kept both insertions (branch first) in list.txt") {
		t.Errorf("merge message = %q", got)
	}
}

func TestLandKeepsBothOnlyWhenTheJoinedGoParses(t *testing.T) {
	const ancestor = "package p\n\ntype T struct {\n\tA int\n}\n"
	rows := []struct {
		name, branch, base string
	}{
		{
			name:   "does not parse",
			branch: "package p\n\ntype T struct {\n\tA int\n\tB int\n}\n\nfunc f() {\n\tg()\n}\n",
			base:   "package p\n\ntype T struct {\n\tA int\n\tC int\n\tD int\n}\n",
		},
		{
			name:   "parses",
			branch: "package p\n\ntype T struct {\n\tA int\n\tB int\n}\n",
			base:   "package p\n\ntype T struct {\n\tA int\n\tC int\n}\n",
		},
	}
	for _, row := range rows {
		t.Run(row.name, func(t *testing.T) {
			env := newLandEnv(t)
			env.moveBase("x.go", ancestor)
			gitRun(t, env.W, "merge", "--no-edit", "main")
			writeFile(t, filepath.Join(env.W, "x.go"), row.branch)
			env.moveBase("x.go", row.base)
			if row.name == "does not parse" {
				writeFile(t, filepath.Join(env.W, "shared.txt"), "branch\n")
				env.moveBase("shared.txt", "base\n")
			}
			env.approve()
			if row.name == "does not parse" {
				rec := requireConflictPause(t, env)
				if !strings.Contains(rec.Reason, "x.go") || !strings.Contains(rec.Reason, "shared.txt") {
					t.Errorf("reason = %q", rec.Reason)
				}
				if got := unmerged(t, env); !strings.Contains(got, "x.go") || !strings.Contains(got, "shared.txt") {
					t.Errorf("unmerged = %q", got)
				}
				if !hasConflictMarkers(filepath.Join(env.W, "x.go")) {
					t.Error("markers lost in x.go")
				}
				if got := keptInsertions(t, env); len(got) != 0 {
					t.Errorf("kept = %v", got)
				}
				return
			}
			requireState(t, env.e, runrec.StateCommitted)
			got := gitRun(t, env.P, "show", "main:x.go")
			ia, ib, ic := strings.Index(got, "A int"), strings.Index(got, "B int"), strings.Index(got, "C int")
			if ia < 0 || ib <= ia || ic <= ib {
				t.Errorf("merged content = %q", got)
			}
			if got := keptInsertions(t, env); !slices.Equal(got, []string{"x.go"}) {
				t.Errorf("kept = %v", got)
			}
		})
	}
}

func TestLandDoesNotKeepBothInTrackingFiles(t *testing.T) {
	for _, path := range []string{trackingConflictPath, "decisions/0001-x.md"} {
		t.Run(path, func(t *testing.T) {
			env := newLandEnv(t)
			env.moveBase(path, "{\n\"a\":1\n}\n")
			gitRun(t, env.W, "merge", "--no-edit", "main")
			writeFile(t, filepath.Join(env.W, path), "{\n\"x\":2,\n\"a\":1\n}\n")
			env.moveBase(path, "{\n\"y\":3,\n\"a\":1\n}\n")
			env.approve()
			rec := requireConflictPause(t, env)
			want := conflictReason("main", rec.Branch, env.W, rec.ID, []string{path})
			if path == trackingConflictPath {
				want = wantTrackingPause(rec, path)
			}
			if rec.Reason != want {
				t.Errorf("reason = %q; want %q", rec.Reason, want)
			}
			if !hasConflictMarkers(filepath.Join(env.W, path)) {
				t.Error("markers lost")
			}
			if got := keptInsertions(t, env); len(got) != 0 {
				t.Errorf("kept = %v", got)
			}
		})
	}
}

func TestLandRetryDoesNotKeepBoth(t *testing.T) {
	env := insertionConflict(t, "list.txt", "a\nB1\nc\n", "a\nB2\nc\n")
	env.approve()
	requireConflictPause(t, env)
	const edited = "a\n<<<<<<< S1\nx\n||||||| merge base\n=======\ny\n>>>>>>> main\nc\n"
	writeFile(t, filepath.Join(env.W, "list.txt"), edited)
	if err := env.e.Retry(context.Background()); err != nil {
		t.Fatal(err)
	}
	requireConflictPause(t, env)
	if b, err := os.ReadFile(filepath.Join(env.W, "list.txt")); err != nil || string(b) != edited {
		t.Errorf("owner text = %q, %v", b, err)
	}
	if got := keptInsertions(t, env); len(got) != 0 {
		t.Errorf("kept = %v", got)
	}
}

// Unlike the base-line guard above, these stages would resolve if the retry
// accidentally enabled the resolver (Implement step 5).
func TestLandRetryLeavesInsertOnlyStages(t *testing.T) {
	env := insertionConflict(t, "list.txt", "a\nb\nx\nc\n", "a\nb\ny\nc\n")
	script := strings.Replace(fakeGitScript, "exec git", "if [ \"$3\" = merge-file ]; then exit 2; fi\nexec git", 1)
	replaceFake(t, filepath.Join(env.fakes, "gitw"), script)
	env.approve()
	requireConflictPause(t, env)
	replaceFake(t, filepath.Join(env.fakes, "gitw"), fakeGitScript)
	before, err := os.ReadFile(filepath.Join(env.W, "list.txt"))
	if err != nil {
		t.Fatal(err)
	}
	if err := env.e.Retry(context.Background()); err != nil {
		t.Fatal(err)
	}
	requireConflictPause(t, env)
	after, err := os.ReadFile(filepath.Join(env.W, "list.txt"))
	if err != nil || string(after) != string(before) {
		t.Errorf("retry changed markers: %q, %v", after, err)
	}
	if got := keptInsertions(t, env); len(got) != 0 {
		t.Errorf("kept = %v", got)
	}
}

func TestLandMergeDriverPause(t *testing.T) {
	serial(t)
	// Each subtest's fixture starts beneath a path containing spaces.
	temp := filepath.Join(t.TempDir(), "space dir")
	if err := os.MkdirAll(temp, 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("TMPDIR", temp)
	for _, tc := range []struct {
		name       string
		path       string
		configured bool
		clause     bool
	}{
		{"slicer missing", ".slicer/render/ROADMAP.md", false, true},
		{"source missing", "internal/x.go", false, false},
		{"slicer configured", ".slicer/render/ROADMAP.md", true, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			env := insertionConflict(t, tc.path, "a\nbranch\nc\n", "a\nbase\nc\n")
			writeFile(t, filepath.Join(env.W, ".slicer", ".gitattributes"), "render/* merge=slicer-generated\nlog.jsonl merge=union\n")
			if tc.configured {
				// A real text merge driver still conflicts, isolating configuration
				// from the conflicted path and file contents.
				gitRun(t, env.W, "config", "merge.slicer-generated.driver", "git merge-file %A %O %B")
			}
			env.approve()
			rec := requireConflictPause(t, env)
			want := conflictReason("main", rec.Branch, env.W, rec.ID, []string{tc.path})
			if tc.clause {
				want += "; slicer merge drivers are not configured in this clone; run slicer setup-git and the lines it prints, then git -C " + ShellWord(env.W) + " merge --abort and retry"
			}
			if rec.Reason != want {
				t.Errorf("pause reason = %q; want %q", rec.Reason, want)
			}
		})
	}
}

// mixedConflict is a landing where both CHANGELOG.md (an entry on each side)
// and shared.txt (the same line on each side) conflict.
func mixedConflict(t *testing.T) *landEnv {
	t.Helper()
	env := changelogConflict(t, "CHANGELOG.md", true)
	writeFile(t, filepath.Join(env.W, "shared.txt"), "branch\n")
	env.moveBase("shared.txt", "base\n")
	return env
}

// requireConflictPause checks the run paused at the landing with an error and
// returns the record. It also checks that no role was asked and nothing was
// undone.
func requireConflictPause(t *testing.T, env *landEnv) runrec.Record {
	t.Helper()
	rec := requireState(t, env.e, runrec.StatePaused)
	if rec.Pending == nil || rec.Pending.Kind != runrec.PendingError || rec.Pending.State != runrec.StateLand {
		t.Fatalf("pending %+v", rec.Pending)
	}
	if rec.LandFixes != 0 {
		t.Errorf("LandFixes = %d, want 0", rec.LandFixes)
	}
	for _, req := range env.runner.requests() {
		if strings.Contains(req.Brief, "## Landing blocked") {
			t.Error("ran a landing fix round")
		}
	}
	for _, call := range env.gitCalls() {
		if strings.Contains(call, "--abort") || strings.Contains(call, "reset") {
			t.Errorf("undid the merge: %s", call)
		}
	}
	return rec
}

func unmerged(t *testing.T, env *landEnv) string {
	t.Helper()
	return gitRun(t, env.W, "diff", "--name-only", "--diff-filter=U")
}

func countCalls(env *landEnv, prefix string) int {
	n := 0
	for _, c := range env.gitCalls() {
		if strings.HasPrefix(c, prefix) {
			n++
		}
	}
	return n
}

func TestLandMixedConflictResolvesTheChangelogAndPausesOnTheRest(t *testing.T) {
	env := mixedConflict(t)
	env.approve()
	rec := requireConflictPause(t, env)
	if got := unmerged(t, env); got != "shared.txt" {
		t.Errorf("unmerged = %q, want only shared.txt", got)
	}
	staged := gitRun(t, env.W, "show", ":CHANGELOG.md")
	for _, want := range []string{"- S1: branch thing.", "- S2: base thing."} {
		if !strings.Contains(staged, want) {
			t.Errorf("staged CHANGELOG.md lacks %q:\n%s", want, staged)
		}
	}
	if !strings.Contains(rec.Reason, "shared.txt") || strings.Contains(rec.Reason, "CHANGELOG.md") {
		t.Errorf("reason %q", rec.Reason)
	}
	if indexOf(env.gitCalls(), "P: merge --ff-only") >= 0 {
		t.Error("landed with a conflict open")
	}
}

// compactChangelogConflict is a CHANGELOG.md-only conflict where old holds the
// Unreleased entries of the merge base, in CHANGELOG.md's layout: compact
// entries with two-space continuation lines.
func compactChangelogConflict(t *testing.T, old string) *landEnv {
	t.Helper()
	env := newLandEnv(t)
	const head = "# Changelog\n\n## Unreleased\n\n"
	const tail = "\n## v1.0.0\n\n- released\n"
	env.moveBase("CHANGELOG.md", head+old+tail)
	gitRun(t, env.W, "merge", "--no-edit", "main")
	writeFile(t, filepath.Join(env.W, "CHANGELOG.md"), head+"- S1: branch thing.\n  Docs updated: `docs/design.md`.\n"+old+tail)
	env.moveBase("CHANGELOG.md", head+"- S2: base thing.\n  Docs updated: `docs/design.md`.\n"+old+tail)
	return env
}

func TestLandResolvesACompactChangelogConflict(t *testing.T) {
	const old = "- old one\n  second line.\n- old two.\n"
	env := compactChangelogConflict(t, old)
	env.approve()
	rec := env.run.Snapshot()
	if rec.LandFixes != 0 {
		t.Fatalf("LandFixes = %d, want 0", rec.LandFixes)
	}
	requireState(t, env.e, runrec.StateCommitted)
	want := "# Changelog\n\n## Unreleased\n\n- S1: branch thing.\n  Docs updated: `docs/design.md`.\n- S2: base thing.\n  Docs updated: `docs/design.md`.\n" + old + "\n## v1.0.0\n\n- released"
	if got := gitRun(t, env.P, "show", "main:CHANGELOG.md"); got != want {
		t.Errorf("merged content: %q, want %q", got, want)
	}
	if got := strings.Fields(gitRun(t, env.P, "show", "-s", "--format=%P", gitRun(t, env.P, "log", "--merges", "-1", "--format=%H", "main"))); len(got) != 2 {
		t.Errorf("merge parents: %v", got)
	}
	if indexOf(env.gitCalls(), "P: merge --ff-only") < 0 {
		t.Error("landing did not finish")
	}
}

func TestLandResolvesAMixedLayoutChangelogConflict(t *testing.T) {
	const old = "- old one\n  second line.\n- old two.\n\n- old three.\n"
	env := compactChangelogConflict(t, old)
	env.approve()
	requireState(t, env.e, runrec.StateCommitted)
	want := "# Changelog\n\n## Unreleased\n\n- S1: branch thing.\n  Docs updated: `docs/design.md`.\n- S2: base thing.\n  Docs updated: `docs/design.md`.\n" + old + "\n## v1.0.0\n\n- released"
	if got := gitRun(t, env.P, "show", "main:CHANGELOG.md"); got != want {
		t.Errorf("merged content: %q, want %q", got, want)
	}
}

func TestLandLeavesOtherConflictsToThePause(t *testing.T) {
	env := mixedConflict(t)
	env.approve()
	rec := requireConflictPause(t, env)
	if !strings.Contains(rec.Reason, "shared.txt") {
		t.Errorf("reason does not name the file: %q", rec.Reason)
	}
	if indexOf(env.gitCalls(), "W: add -- shared.txt") >= 0 {
		t.Error("staged a file that still conflicts")
	}
	if b, err := os.ReadFile(filepath.Join(env.W, "shared.txt")); err != nil || !strings.Contains(string(b), "<<<<<<<") {
		t.Errorf("the conflict markers were lost: %q %v", b, err)
	}
}

const trackingConflictPath = ".slicer/slices/S04.json"

func trackingConflict(t *testing.T) *landEnv {
	t.Helper()
	env := newLandEnv(t)
	env.moveBase(trackingConflictPath, "{\"Files\":\"old\",\"note\":\"old\"}\n")
	gitRun(t, env.W, "merge", "--no-edit", "main")
	writeFile(t, filepath.Join(env.W, trackingConflictPath), "{\"Files\":\"branch edit\",\"note\":\"old\"}\n")
	env.moveBase(trackingConflictPath, "{\"Files\":\"old\",\"note\":\"base note\"}\n")
	return env
}

func wantTrackingPause(rec runrec.Record, path string) string {
	return "merging main into " + rec.Branch + " stopped on conflicts in " + path +
		"; slicer tracking files: both sides changed them; inspect branch with git -C " + ShellWord(rec.Worktree) +
		" show " + ShellWord(":2:"+path) + "; inspect base with git -C " + ShellWord(rec.Worktree) +
		" show " + ShellWord(":3:"+path) + "; keep both changes and remove the markers in " + rec.Worktree +
		" (no need to git add), then retry; ork commits the merge"
}

func TestLandTrackingOnlyConflictPauseNamesTheFix(t *testing.T) {
	env := trackingConflict(t)
	env.approve()
	rec := requireConflictPause(t, env)
	if want := wantTrackingPause(rec, trackingConflictPath); rec.Reason != want {
		t.Errorf("tracking pause = %q; want %q", rec.Reason, want)
	}
}

func TestLandTrackingOnlyConflictKeepsBothTextsAfterRetry(t *testing.T) {
	env := trackingConflict(t)
	env.approve()
	rec := requireConflictPause(t, env)
	if want := wantTrackingPause(rec, trackingConflictPath); rec.Reason != want {
		t.Errorf("tracking pause = %q; want %q", rec.Reason, want)
	}
	const resolved = "{\"Files\":\"branch edit\",\"note\":\"base note\"}"
	writeFile(t, filepath.Join(env.W, trackingConflictPath), resolved+"\n")
	if err := env.e.Retry(context.Background()); err != nil {
		t.Fatal(err)
	}
	requireState(t, env.e, runrec.StateCommitted)
	if got := gitRun(t, env.P, "show", "main:"+trackingConflictPath); got != resolved {
		t.Errorf("landed tracking text = %q; want %q", got, resolved)
	}
	if got := gitRun(t, env.P, "show", "main:rendered.txt"); got != "render" {
		t.Errorf("landed render = %q; want render", got)
	}
	if len(env.seen) != 1 || !env.seen[0].treeClean || !env.seen[0].hasBase {
		t.Errorf("re-check: %+v", env.seen)
	}
}

const (
	movedOldPath  = ".slicer/slices/S04.json"
	movedDonePath = ".slicer/slices/done/S04.json"
)

// sliceDoc is a slice JSON with eight long fields, a line no test changes and
// a note. Rewriting the fields (letter) leaves too little of the file for git
// to see a rename, so the branch's move to done/ shows as a delete and an add.
func sliceDoc(letter byte, note string) string {
	var b strings.Builder
	b.WriteString("{\n")
	for i := 0; i < 8; i++ {
		fmt.Fprintf(&b, "  \"f%d\": \"%s\",\n", i, strings.Repeat(string(rune(int(letter)+i)), 40))
	}
	b.WriteString("  \"keep\": \"same\",\n  \"note\": \"" + note + "\"\n}\n")
	return b.String()
}

// movedSliceJSON is a landing where the branch ran `slicer done` (the file
// moved to done/ and rewritten, with branchNote) while the base edited the old
// path (mainNote). Git reports the old path as deleted by us.
func movedSliceJSON(t *testing.T, branchNote, mainNote string) *landEnv {
	t.Helper()
	env := newLandEnv(t)
	env.moveBase(movedOldPath, sliceDoc('a', "old"))
	gitRun(t, env.W, "merge", "--no-edit", "main")
	if err := os.Remove(filepath.Join(env.W, movedOldPath)); err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(env.W, movedDonePath), sliceDoc('A', branchNote))
	env.moveBase(movedOldPath, sliceDoc('a', mainNote))
	return env
}

func wantMovedPause(rec runrec.Record) string {
	return "merging main into " + rec.Branch + " stopped on conflicts in " + movedDonePath +
		"; slicer tracking files: both sides changed them; inspect branch with git -C " + ShellWord(rec.Worktree) +
		" show " + ShellWord("HEAD:"+movedDonePath) + "; inspect base with git -C " + ShellWord(rec.Worktree) +
		" show " + ShellWord(":3:"+movedOldPath) + "; keep both changes and remove the markers in " + rec.Worktree +
		" (no need to git add), then retry; ork commits the merge"
}

func pathOnMain(env *landEnv, path string) bool {
	return exec.Command("git", "-C", env.P, "cat-file", "-e", "main:"+path).Run() == nil
}

func TestLandMergesMainsEditIntoTheMovedSliceJSON(t *testing.T) {
	env := movedSliceJSON(t, "old", "main note")
	env.approve()
	rec := requireState(t, env.e, runrec.StateCommitted)
	if rec.LandFixes != 0 {
		t.Errorf("LandFixes = %d, want 0", rec.LandFixes)
	}
	if want := sliceDoc('A', "main note"); gitRun(t, env.P, "show", "main:"+movedDonePath) != strings.TrimSpace(want) {
		t.Errorf("done copy on main:\n%s\nwant:\n%s", gitRun(t, env.P, "show", "main:"+movedDonePath), want)
	}
	if pathOnMain(env, movedOldPath) {
		t.Error("the old path is back on main")
	}
	if got := gitRun(t, env.P, "show", "main:rendered.txt"); got != "render" {
		t.Errorf("render did not run after the merge: %q", got)
	}
	if got := gitRun(t, env.P, "log", "--merges", "-1", "--format=%s", "main"); got != "Merge main into "+item {
		t.Errorf("merge commit message %q", got)
	}
}

func TestLandPausesWhenBothSidesEditedTheMovedSliceJSON(t *testing.T) {
	env := movedSliceJSON(t, "branch note", "main note")
	env.approve()
	rec := requireConflictPause(t, env)
	if want := wantMovedPause(rec); rec.Reason != want {
		t.Errorf("pause = %q; want %q", rec.Reason, want)
	}
	if got := unmerged(t, env); got != movedOldPath {
		t.Errorf("unmerged = %q, want the old path", got)
	}
	b, err := os.ReadFile(filepath.Join(env.W, movedDonePath))
	if err != nil || !hasConflictMarkers(filepath.Join(env.W, movedDonePath)) {
		t.Errorf("the done copy holds no markers: %q %v", b, err)
	}
	for _, want := range []string{"branch note", "main note"} {
		if !strings.Contains(string(b), want) {
			t.Errorf("the done copy lost %q:\n%s", want, b)
		}
	}
}

func TestLandRetryAfterAHandMergeOfTheMovedSliceJSON(t *testing.T) {
	env := movedSliceJSON(t, "branch note", "main note")
	env.approve()
	requireConflictPause(t, env)
	// The owner merges by hand into the done copy and leaves the old path
	// absent; no git rm.
	const resolved = "{\"merged\":\"by hand\"}"
	writeFile(t, filepath.Join(env.W, movedDonePath), resolved+"\n")
	if err := os.Remove(filepath.Join(env.W, movedOldPath)); err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	if err := env.e.Retry(context.Background()); err != nil {
		t.Fatal(err)
	}
	requireState(t, env.e, runrec.StateCommitted)
	if got := gitRun(t, env.P, "show", "main:"+movedDonePath); got != resolved {
		t.Errorf("done copy on main = %q; want %q", got, resolved)
	}
	if pathOnMain(env, movedOldPath) {
		t.Error("the old path is back on main")
	}
}

func TestLandRetryPausesAgainWhileTheMovedSliceJSONHoldsMarkers(t *testing.T) {
	env := movedSliceJSON(t, "branch note", "main note")
	env.approve()
	first := requireConflictPause(t, env)
	commits := countCalls(env, "W: commit")
	if err := env.e.Retry(context.Background()); err != nil {
		t.Fatal(err)
	}
	rec := requireConflictPause(t, env)
	if rec.Reason != first.Reason {
		t.Errorf("reason changed:\n%q\n%q", first.Reason, rec.Reason)
	}
	if got := unmerged(t, env); got != movedOldPath {
		t.Errorf("unmerged = %q, want the old path", got)
	}
	if countCalls(env, "W: commit") != commits {
		t.Errorf("committed with markers left: %q", env.gitCalls())
	}
}

// Deleted by them: the base removed the old path, the branch edited it and
// also holds the done copy. Retry stages the absent path as deleted.
func TestLandRetryStagesAnAbsentSliceJSONDeletedByThem(t *testing.T) {
	env := newLandEnv(t)
	env.moveBase(movedOldPath, sliceDoc('a', "old"))
	gitRun(t, env.W, "merge", "--no-edit", "main")
	writeFile(t, filepath.Join(env.W, movedOldPath), sliceDoc('a', "branch note"))
	writeFile(t, filepath.Join(env.W, movedDonePath), sliceDoc('A', "branch note"))
	gitRun(t, env.P, "rm", "-q", movedOldPath)
	gitRun(t, env.P, "commit", "-q", "-m", "base removes the old path")
	env.approve()
	rec := requireConflictPause(t, env)
	if want := wantTrackingPause(rec, movedOldPath); rec.Reason != want {
		t.Errorf("pause = %q; want %q", rec.Reason, want)
	}
	if err := os.Remove(filepath.Join(env.W, movedOldPath)); err != nil {
		t.Fatal(err)
	}
	if err := env.e.Retry(context.Background()); err != nil {
		t.Fatal(err)
	}
	requireState(t, env.e, runrec.StateCommitted)
	if pathOnMain(env, movedOldPath) {
		t.Error("the old path is back on main")
	}
	if !pathOnMain(env, movedDonePath) {
		t.Error("the done copy is missing on main")
	}
}

// Both sides modified the old path (stages 1, 2 and 3) and the branch also holds
// a done copy. An absent old path is no deletion then: retry must not drop the
// branch's and the base's edits, and pauses again.
func TestLandRetryKeepsAnAbsentSliceJSONBothSidesModified(t *testing.T) {
	env := newLandEnv(t)
	env.moveBase(movedOldPath, sliceDoc('a', "old"))
	gitRun(t, env.W, "merge", "--no-edit", "main")
	writeFile(t, filepath.Join(env.W, movedOldPath), sliceDoc('a', "branch note"))
	writeFile(t, filepath.Join(env.W, movedDonePath), sliceDoc('A', "branch note"))
	env.moveBase(movedOldPath, sliceDoc('a', "main note"))
	env.approve()
	requireConflictPause(t, env)
	if err := os.Remove(filepath.Join(env.W, movedOldPath)); err != nil {
		t.Fatal(err)
	}
	commits := countCalls(env, "W: commit")
	if err := env.e.Retry(context.Background()); err != nil {
		t.Fatal(err)
	}
	rec := requireConflictPause(t, env)
	if want := wantTrackingPause(rec, movedOldPath); rec.Reason != want {
		t.Errorf("pause = %q; want %q", rec.Reason, want)
	}
	if got := unmerged(t, env); got != movedOldPath {
		t.Errorf("unmerged = %q, want the old path", got)
	}
	if countCalls(env, "W: commit") != commits {
		t.Errorf("committed with the old path still unmerged: %q", env.gitCalls())
	}
}

// Without a done copy the absent path stays unmerged, as before.
func TestLandRetryKeepsAnAbsentSliceJSONWithoutADoneCopy(t *testing.T) {
	env := trackingConflict(t)
	env.approve()
	requireConflictPause(t, env)
	if err := os.Remove(filepath.Join(env.W, trackingConflictPath)); err != nil {
		t.Fatal(err)
	}
	if err := env.e.Retry(context.Background()); err != nil {
		t.Fatal(err)
	}
	rec := requireConflictPause(t, env)
	if want := wantTrackingPause(rec, trackingConflictPath); rec.Reason != want {
		t.Errorf("pause = %q; want %q", rec.Reason, want)
	}
	if got := unmerged(t, env); got != trackingConflictPath {
		t.Errorf("unmerged = %q", got)
	}
}

// mainMovedSliceJSON is the mirror landing (S1640): the branch edits the old
// path (branchNote) while the base moves it to done/ (a new text, doneNote).
// Git reports the old path as deleted by them and the done/ copy as new.
func mainMovedSliceJSON(t *testing.T, doneNote string) *landEnv {
	t.Helper()
	env := newLandEnv(t)
	env.moveBase(movedOldPath, sliceDoc('a', "old"))
	gitRun(t, env.W, "merge", "--no-edit", "main")
	writeFile(t, filepath.Join(env.W, movedOldPath), sliceDoc('a', "branch note"))
	gitRun(t, env.W, "add", "--", movedOldPath)
	gitRun(t, env.W, "commit", "-q", "-m", "branch edits the slice JSON")
	if err := os.Remove(filepath.Join(env.P, movedOldPath)); err != nil {
		t.Fatal(err)
	}
	env.moveBase(movedDonePath, sliceDoc('A', doneNote))
	return env
}

func wantMainMovedPause(rec runrec.Record) string {
	return "merging main into " + rec.Branch + " stopped on conflicts in " + movedDonePath +
		"; slicer tracking files: both sides changed them; inspect branch with git -C " + ShellWord(rec.Worktree) +
		" show " + ShellWord(":2:"+movedOldPath) + "; inspect base with git -C " + ShellWord(rec.Worktree) +
		" show " + ShellWord("MERGE_HEAD:"+movedDonePath) + "; keep both changes and remove the markers in " + rec.Worktree +
		" (no need to git add), then retry; ork commits the merge"
}

func TestLandMergesTheBranchEditIntoMainsDoneCopy(t *testing.T) {
	env := mainMovedSliceJSON(t, "old")
	env.approve()
	rec := requireState(t, env.e, runrec.StateCommitted)
	if rec.LandFixes != 0 {
		t.Errorf("LandFixes = %d, want 0", rec.LandFixes)
	}
	if want := sliceDoc('A', "branch note"); gitRun(t, env.P, "show", "main:"+movedDonePath) != strings.TrimSpace(want) {
		t.Errorf("done copy on main:\n%s\nwant:\n%s", gitRun(t, env.P, "show", "main:"+movedDonePath), want)
	}
	if pathOnMain(env, movedOldPath) {
		t.Error("the old path is back on main")
	}
	// The merge commit itself holds the merged copy, not main's text.
	merge := gitRun(t, env.P, "log", "--merges", "-1", "--format=%H", "main")
	if got, want := gitRun(t, env.P, "show", merge+":"+movedDonePath), strings.TrimSpace(sliceDoc('A', "branch note")); got != want {
		t.Errorf("done copy in the merge commit:\n%s\nwant:\n%s", got, want)
	}
}

func TestLandPausesWhenTheBranchAndMainsDoneCopyConflict(t *testing.T) {
	env := mainMovedSliceJSON(t, "main note")
	env.approve()
	rec := requireConflictPause(t, env)
	if want := wantMainMovedPause(rec); rec.Reason != want {
		t.Errorf("pause = %q; want %q", rec.Reason, want)
	}
	b, err := os.ReadFile(filepath.Join(env.W, movedDonePath))
	if err != nil || !hasConflictMarkers(filepath.Join(env.W, movedDonePath)) {
		t.Errorf("the done copy holds no markers: %q %v", b, err)
	}
	for _, want := range []string{"branch note", "main note"} {
		if !strings.Contains(string(b), want) {
			t.Errorf("the done copy lost %q:\n%s", want, b)
		}
	}
	if _, err := os.Lstat(filepath.Join(env.W, movedOldPath)); !os.IsNotExist(err) {
		t.Errorf("the old path is in the worktree: %v", err)
	}
	if got := unmerged(t, env); got != movedOldPath {
		t.Errorf("unmerged = %q, want the old path", got)
	}
	// The owner merges into the done copy; no git rm.
	const resolved = "{\"merged\":\"by hand\"}"
	writeFile(t, filepath.Join(env.W, movedDonePath), resolved+"\n")
	if err := env.e.Retry(context.Background()); err != nil {
		t.Fatal(err)
	}
	requireState(t, env.e, runrec.StateCommitted)
	if got := gitRun(t, env.P, "show", "main:"+movedDonePath); got != resolved {
		t.Errorf("done copy on main = %q; want %q", got, resolved)
	}
	if pathOnMain(env, movedOldPath) {
		t.Error("the old path is back on main")
	}
	// The merge commit itself holds the owner's text (the retry staged it).
	merge := gitRun(t, env.P, "log", "--merges", "-1", "--format=%H", "main")
	if got := gitRun(t, env.P, "show", merge+":"+movedDonePath); got != resolved {
		t.Errorf("done copy in the merge commit = %q; want %q", got, resolved)
	}
}

// The base moved the file only when its done/ copy comes from the base
// (MERGE_HEAD); a copy that is just in the worktree does not count (S1640,
// step 5).
func TestBaseMovedSliceJSONNeedsTheCopyFromTheBase(t *testing.T) {
	ctx := context.Background()
	moved := mainMovedSliceJSON(t, "main note")
	if out, err := exec.Command("git", "-C", moved.W, "merge", "main").CombinedOutput(); err == nil {
		t.Fatalf("the merge did not stop: %s", out)
	}
	if !moved.e.baseMovedSliceJSON(ctx, moved.W, movedOldPath, movedDonePath) {
		t.Error("main moved the file, but baseMovedSliceJSON is false")
	}
	removed := newLandEnv(t)
	removed.moveBase(movedOldPath, sliceDoc('a', "old"))
	gitRun(t, removed.W, "merge", "--no-edit", "main")
	writeFile(t, filepath.Join(removed.W, movedOldPath), sliceDoc('a', "branch note"))
	gitRun(t, removed.W, "add", "--", movedOldPath)
	gitRun(t, removed.W, "commit", "-q", "-m", "branch edits the slice JSON")
	gitRun(t, removed.P, "rm", "-q", movedOldPath)
	gitRun(t, removed.P, "commit", "-q", "-m", "base removes the old path")
	if out, err := exec.Command("git", "-C", removed.W, "merge", "main").CombinedOutput(); err == nil {
		t.Fatalf("the merge did not stop: %s", out)
	}
	writeFile(t, filepath.Join(removed.W, movedDonePath), sliceDoc('A', "branch note"))
	if removed.e.baseMovedSliceJSON(ctx, removed.W, movedOldPath, movedDonePath) {
		t.Error("main only removed the file, but baseMovedSliceJSON is true")
	}
}

func TestLandPauseNamesAModifyDeleteConflict(t *testing.T) {
	env := newLandEnv(t)
	env.moveBase("notes.txt", "one\n")
	gitRun(t, env.W, "merge", "--no-edit", "main")
	writeFile(t, filepath.Join(env.W, "notes.txt"), "branch\n")
	gitRun(t, env.W, "add", "--", "notes.txt")
	gitRun(t, env.W, "commit", "-q", "-m", "branch edits notes")
	gitRun(t, env.P, "rm", "-q", "notes.txt")
	gitRun(t, env.P, "commit", "-q", "-m", "base removes notes")
	env.approve()
	rec := requireConflictPause(t, env)
	w := ShellWord(env.W)
	want := "; notes.txt is a modify/delete conflict and has no markers: keep the deletion with git -C " + w +
		" rm -q --cached notes.txt, or keep the file with git -C " + w + " add notes.txt, then retry"
	if !strings.HasSuffix(rec.Reason, want) {
		t.Errorf("pause = %q; want it to end with %q", rec.Reason, want)
	}
	if strings.Contains(rec.Reason, "merge driver") {
		t.Errorf("pause names a merge driver: %q", rec.Reason)
	}
}

// Main deletes the item's own slice JSON and no done/ copy exists (S1640, fix
// round 1): it is a plain modify/delete, so the pause names the git rm fix and
// not the markers wording, and a retry after that fix lands.
func TestLandPausesOnTheItemsSliceJSONDeletedWithNoDoneCopy(t *testing.T) {
	env := newLandEnv(t)
	env.moveBase(movedOldPath, sliceDoc('a', "old"))
	gitRun(t, env.W, "merge", "--no-edit", "main")
	writeFile(t, filepath.Join(env.W, movedOldPath), sliceDoc('a', "branch note"))
	gitRun(t, env.W, "add", "--", movedOldPath)
	gitRun(t, env.W, "commit", "-q", "-m", "branch edits the slice JSON")
	gitRun(t, env.P, "rm", "-q", movedOldPath)
	gitRun(t, env.P, "commit", "-q", "-m", "base removes the slice JSON")
	env.approve()
	rec := requireConflictPause(t, env)
	w := ShellWord(env.W)
	want := "; " + movedOldPath + " is a modify/delete conflict and has no markers: keep the deletion with git -C " + w +
		" rm -q " + movedOldPath + ", or keep the file with git -C " + w + " add " + movedOldPath + ", then retry"
	if !strings.HasSuffix(rec.Reason, want) {
		t.Errorf("pause = %q; want it to end with %q", rec.Reason, want)
	}
	for _, bad := range []string{"remove the markers", ":3:"} {
		if strings.Contains(rec.Reason, bad) {
			t.Errorf("pause = %q; want no %q wording", rec.Reason, bad)
		}
	}
	gitRun(t, env.W, "rm", "-q", "--", movedOldPath)
	if err := env.e.Retry(context.Background()); err != nil {
		t.Fatal(err)
	}
	requireState(t, env.e, runrec.StateCommitted)
	if pathOnMain(env, movedOldPath) {
		t.Error("the old path is back on main")
	}
}

// Merge drivers do not apply to a modify/delete (S1640, step 6): with the
// drivers missing, the pause names the deletion fix and holds no driver note.
func TestLandModifyDeleteOfASlicerFileHasNoMergeDriverNote(t *testing.T) {
	const path = ".slicer/render/ROADMAP.md"
	env := newLandEnv(t)
	writeFile(t, filepath.Join(env.W, ".slicer", ".gitattributes"), "render/* merge=slicer-generated\n")
	env.moveBase(path, "one\n")
	gitRun(t, env.W, "merge", "--no-edit", "main")
	writeFile(t, filepath.Join(env.W, path), "branch\n")
	gitRun(t, env.W, "add", "--", path)
	gitRun(t, env.W, "commit", "-q", "-m", "branch edits the render")
	gitRun(t, env.P, "rm", "-q", path)
	gitRun(t, env.P, "commit", "-q", "-m", "base removes the render")
	env.approve()
	rec := requireConflictPause(t, env)
	if !strings.Contains(rec.Reason, path+" is a modify/delete conflict and has no markers") {
		t.Errorf("pause = %q; want the modify/delete note", rec.Reason)
	}
	if strings.Contains(rec.Reason, "merge driver") {
		t.Errorf("pause names a merge driver: %q", rec.Reason)
	}
}

func TestLandMixedTrackingAndCodeConflictPausesAsToday(t *testing.T) {
	env := trackingConflict(t)
	writeFile(t, filepath.Join(env.W, "main.go"), "branch\n")
	env.moveBase("main.go", "base\n")
	env.approve()
	rec := requireConflictPause(t, env)
	if want := conflictReason("main", rec.Branch, env.W, rec.ID, []string{trackingConflictPath, "main.go"}); rec.Reason != want {
		t.Errorf("mixed pause = %q; want generic %q", rec.Reason, want)
	}
}

func TestLandTrackingPathsAreUnderTheProjectRoot(t *testing.T) {
	for _, path := range []string{"sub/" + trackingConflictPath, "other/.slicer/slices/X.json", "sub/.slicer/index.json", "sub/.slicer/log.jsonl", "sub/.slicer/relay-roles.json", "sub/.slicer/render/ROADMAP.md"} {
		t.Run(path, func(t *testing.T) {
			env := insertionConflict(t, path, "a\nbranch\nc\n", "a\nbase\nc\n")
			writeFile(t, filepath.Join(env.P, "sub", "placeholder"), "project\n")
			// The project's folder is in the worktree too, as a real checkout has it (S2076).
			if err := os.MkdirAll(filepath.Join(env.W, "sub"), 0o755); err != nil {
				t.Fatal(err)
			}
			env.e.proj.Path = filepath.Join(env.P, "sub")
			env.approve()
			rec := requireConflictPause(t, env)
			want := conflictReason("main", rec.Branch, env.W, rec.ID, []string{path})
			if path == "sub/"+trackingConflictPath {
				want = wantTrackingPause(rec, path)
			}
			if rec.Reason != want {
				t.Errorf("project tracking pause = %q; want %q", rec.Reason, want)
			}
		})
	}
}

func TestLandConflictPauseIsOneLineAndNamesFilesWorktreeAndRetry(t *testing.T) {
	env := newLandEnv(t)
	names := []string{"a.txt", "b.txt", "c.txt", "d.txt", "e.txt", "f.txt", "g.txt"}
	for _, n := range names {
		writeFile(t, filepath.Join(env.W, n), "branch\n")
		writeFile(t, filepath.Join(env.P, n), "base\n")
	}
	gitRun(t, env.P, "add", "-A")
	gitRun(t, env.P, "commit", "-q", "-m", "base adds seven files")
	env.approve()
	rec := requireConflictPause(t, env)
	if strings.Contains(rec.Reason, "\n") {
		t.Errorf("reason has a newline: %q", rec.Reason)
	}
	for _, n := range names[:5] {
		if !strings.Contains(rec.Reason, n) {
			t.Errorf("reason lacks %s: %q", n, rec.Reason)
		}
	}
	for _, n := range names[5:] {
		if strings.Contains(rec.Reason, n) {
			t.Errorf("reason names %s beyond the fifth: %q", n, rec.Reason)
		}
	}
	for _, want := range []string{"+2 more", env.W, "then retry; ork commits the merge", "no need to git add"} {
		if !strings.Contains(rec.Reason, want) {
			t.Errorf("reason lacks %q: %q", want, rec.Reason)
		}
	}
	if brief, _ := filepath.Glob(filepath.Join(env.store.RunDir(rec.ID), "land-*.md")); len(brief) != 0 {
		t.Errorf("a brief file was written: %v", brief)
	}
}

func TestConflictReasonNamesEveryFileUpToFive(t *testing.T) {
	got := conflictReason("main", "S04", "/w", "run-1", []string{"a", "b", "c", "d", "e"})
	if strings.Contains(got, "more") || strings.Contains(got, "\n") {
		t.Errorf("five files: %q", got)
	}
	got = conflictReason("main", "S04", "/w", "run-1", []string{"a", "b", "c", "d", "e", "f"})
	if !strings.Contains(got, "+1 more") || strings.Contains(got, "f,") {
		t.Errorf("six files: %q", got)
	}
}

func TestLandConflictReasonNamesRetryOnce(t *testing.T) {
	files := []string{"a.txt", "b.txt"}
	reasons := map[string]string{
		"conflictReason":         conflictReason("main", "S04", "/w", "run-1", files),
		"trackingConflictReason": trackingConflictReason("main", "S04", "/w", "run-1", files),
		"movedConflictReason":    movedConflictReason("main", "S04", "/w", "run-1", movedOldPath, movedDonePath),
	}
	for name, got := range reasons {
		if !strings.Contains(got, "retry") {
			t.Errorf("%s lacks retry: %q", name, got)
		}
		if strings.Contains(got, "ork retry") || strings.Contains(got, "run-1") {
			t.Errorf("%s names the command or the run: %q", name, got)
		}
	}
}

func TestConflictReasonSaysHowToResolveADeletion(t *testing.T) {
	got := conflictReason("main", "S04", "/w", "run-1", []string{"a.txt"})
	if !strings.Contains(got, "a file resolved by deleting it needs git rm FILE") {
		t.Errorf("reason does not say how to resolve a deletion: %q", got)
	}
	if strings.Contains(got, "\n") {
		t.Errorf("reason has a newline: %q", got)
	}
}

func TestLandRetryCommitsAMergeTheOwnerResolved(t *testing.T) {
	env := newLandEnv(t)
	writeFile(t, filepath.Join(env.W, "shared.txt"), "branch\n")
	env.moveBase("shared.txt", "base\n")
	env.approve()
	requireConflictPause(t, env)
	requests := len(env.runner.requests())
	// The owner edits the file and does not git add it.
	writeFile(t, filepath.Join(env.W, "shared.txt"), "resolved\n")
	if err := env.e.Retry(context.Background()); err != nil {
		t.Fatal(err)
	}
	rec := requireState(t, env.e, runrec.StateCommitted)
	if rec.LandFixes != 0 {
		t.Errorf("LandFixes = %d, want 0", rec.LandFixes)
	}
	if got := len(env.runner.requests()); got != requests {
		t.Errorf("%d role requests after the retry, want none", got-requests)
	}
	if got := gitRun(t, env.P, "show", "main:shared.txt"); got != "resolved" {
		t.Errorf("shared.txt on main: %q", got)
	}
	merge := gitRun(t, env.P, "log", "--merges", "-1", "--format=%s", "main")
	if merge != "Merge main into "+item {
		t.Errorf("merge commit message %q", merge)
	}
	if got := gitRun(t, env.P, "show", "main:rendered.txt"); got != "render" {
		t.Errorf("rendered.txt on main: %q", got)
	}
	if len(env.seen) != 1 || !env.seen[0].treeClean || !env.seen[0].hasBase {
		t.Errorf("re-check: %+v", env.seen)
	}
	if rec.LandRecheck {
		t.Error("LandRecheck still set")
	}
}

func TestLandRetryAfterTheOwnerStagedTheResolution(t *testing.T) {
	env := newLandEnv(t)
	writeFile(t, filepath.Join(env.W, "shared.txt"), "branch\n")
	env.moveBase("shared.txt", "base\n")
	env.approve()
	requireConflictPause(t, env)
	requests := len(env.runner.requests())
	writeFile(t, filepath.Join(env.W, "shared.txt"), "resolved\n")
	gitRun(t, env.W, "add", "shared.txt")
	if err := env.e.Retry(context.Background()); err != nil {
		t.Fatal(err)
	}
	rec := requireState(t, env.e, runrec.StateCommitted)
	if rec.LandFixes != 0 || len(env.runner.requests()) != requests {
		t.Errorf("LandFixes %d, %d new role requests", rec.LandFixes, len(env.runner.requests())-requests)
	}
	if got := gitRun(t, env.P, "show", "main:shared.txt"); got != "resolved" {
		t.Errorf("shared.txt on main: %q", got)
	}
	if got := gitRun(t, env.P, "log", "--merges", "-1", "--format=%s", "main"); got != "Merge main into "+item {
		t.Errorf("merge commit message %q", got)
	}
}

func TestLandRetryAfterTheOwnerCommittedTheMerge(t *testing.T) {
	env := newLandEnv(t)
	writeFile(t, filepath.Join(env.W, "shared.txt"), "branch\n")
	env.moveBase("shared.txt", "base\n")
	env.approve()
	requireConflictPause(t, env)
	writeFile(t, filepath.Join(env.W, "shared.txt"), "resolved\n")
	gitRun(t, env.W, "add", "shared.txt")
	gitRun(t, env.W, "commit", "-q", "--no-edit")
	merges := countCalls(env, "W: merge -m ")
	if err := env.e.Retry(context.Background()); err != nil {
		t.Fatal(err)
	}
	requireState(t, env.e, runrec.StateCommitted)
	if got := countCalls(env, "W: merge -m "); got != merges {
		t.Errorf("git merge ran again (%d calls, was %d)", got, merges)
	}
	if indexOf(env.log("slicer.log"), "render --json --root "+env.W) < 0 {
		t.Error("render did not run")
	}
	if len(env.seen) != 1 {
		t.Errorf("%d re-checks, want 1", len(env.seen))
	}
	if i, j := indexOf(env.gitCalls(), "W: merge -m "), indexOf(env.gitCalls(), "P: merge --ff-only"); i < 0 || j < i {
		t.Errorf("git calls: %q", env.gitCalls())
	}
}

func TestLandRetryAfterTheOwnerAbortedTheMerge(t *testing.T) {
	env := newLandEnv(t)
	writeFile(t, filepath.Join(env.W, "shared.txt"), "branch\n")
	env.moveBase("shared.txt", "base\n")
	env.approve()
	first := requireConflictPause(t, env)
	gitRun(t, env.W, "merge", "--abort")
	if err := env.e.Retry(context.Background()); err != nil {
		t.Fatal(err)
	}
	second := requireConflictPause(t, env)
	if second.Reason != first.Reason {
		t.Errorf("reason changed:\n%q\n%q", first.Reason, second.Reason)
	}
	if got := countCalls(env, "W: merge -m "); got != 2 {
		t.Errorf("%d git merge calls, want 2", got)
	}
}

func TestLandRetryPausesAgainWhileMarkersRemain(t *testing.T) {
	env := newLandEnv(t)
	writeFile(t, filepath.Join(env.W, "shared.txt"), "branch\n")
	env.moveBase("shared.txt", "base\n")
	env.approve()
	requireConflictPause(t, env)
	adds, commits := countCalls(env, "W: add"), countCalls(env, "W: commit")
	if err := env.e.Retry(context.Background()); err != nil {
		t.Fatal(err)
	}
	rec := requireConflictPause(t, env)
	if !strings.Contains(rec.Reason, "shared.txt") {
		t.Errorf("reason %q", rec.Reason)
	}
	if countCalls(env, "W: add") != adds || countCalls(env, "W: commit") != commits {
		t.Errorf("staged or committed with markers left: %q", env.gitCalls())
	}
}

func TestLandKeepsAnUnmergedFileThatIsMissing(t *testing.T) {
	env := newLandEnv(t)
	writeFile(t, filepath.Join(env.W, "shared.txt"), "branch\n")
	env.moveBase("shared.txt", "base\n")
	env.approve()
	requireConflictPause(t, env)
	if err := os.Remove(filepath.Join(env.W, "shared.txt")); err != nil {
		t.Fatal(err)
	}
	adds := countCalls(env, "W: add")
	if err := env.e.Retry(context.Background()); err != nil {
		t.Fatal(err)
	}
	rec := requireConflictPause(t, env)
	if !strings.Contains(rec.Reason, "shared.txt") {
		t.Errorf("reason %q", rec.Reason)
	}
	if countCalls(env, "W: add") != adds {
		t.Errorf("staged a missing file: %q", env.gitCalls())
	}
	if got := unmerged(t, env); got != "shared.txt" {
		t.Errorf("unmerged = %q", got)
	}
}

func TestLandStagesOnlyTheUnmergedFilesItResolved(t *testing.T) {
	env := newLandEnv(t)
	writeFile(t, filepath.Join(env.W, "shared.txt"), "branch\n")
	env.moveBase("shared.txt", "base\n")
	env.approve()
	requireConflictPause(t, env)
	writeFile(t, filepath.Join(env.W, "shared.txt"), "resolved\n")
	writeFile(t, filepath.Join(env.W, "stray.txt"), "not part of the merge\n")
	if err := env.e.Retry(context.Background()); err != nil {
		t.Fatal(err)
	}
	// The render commit that follows takes the tree as it is (unchanged
	// behavior); the merge commit itself holds only what the merge staged.
	merge := gitRun(t, env.P, "log", "--merges", "-1", "--format=%H", "main")
	if files := gitRun(t, env.P, "ls-tree", "-r", "--name-only", merge); strings.Contains(files, "stray.txt") {
		t.Errorf("the merge commit holds the stray file: %q", files)
	}
	if got := gitRun(t, env.P, "show", merge+":shared.txt"); got != "resolved" {
		t.Errorf("shared.txt in the merge commit: %q", got)
	}
}

// A conflict git leaves without markers (a binary file) is unseen by anyone
// right after `git merge`; ork must not stage it as resolved then.
func TestLandDoesNotStageAFreshConflictWithoutMarkers(t *testing.T) {
	env := newLandEnv(t)
	writeFile(t, filepath.Join(env.P, "logo.bin"), "\x00base\n")
	gitRun(t, env.P, "add", "-A")
	gitRun(t, env.P, "commit", "-q", "-m", "binary")
	gitRun(t, env.W, "merge", "-q", "main")
	writeFile(t, filepath.Join(env.W, "logo.bin"), "\x00branch\n")
	env.moveBase("logo.bin", "\x00main\n")
	env.approve()
	rec := requireConflictPause(t, env)
	if got := unmerged(t, env); got != "logo.bin" {
		t.Errorf("unmerged = %q, want logo.bin", got)
	}
	if !strings.Contains(rec.Reason, "logo.bin") {
		t.Errorf("reason %q", rec.Reason)
	}
	if got := countCalls(env, "W: add"); got != 1 { // the approval's own add -A
		t.Errorf("%d git add calls, want only the commit step's", got)
	}
}

func TestLandOwnerEditedChangelogIsNotOverwritten(t *testing.T) {
	// No ancestor stage: the entry merge cannot run, so CHANGELOG.md stays
	// unmerged for the owner.
	env := changelogConflict(t, "CHANGELOG.md", false)
	writeFile(t, filepath.Join(env.W, "shared.txt"), "branch\n")
	env.moveBase("shared.txt", "base\n")
	env.approve()
	rec := requireConflictPause(t, env)
	if !strings.Contains(rec.Reason, "CHANGELOG.md") {
		t.Fatalf("reason %q", rec.Reason)
	}
	stageReads := countCalls(env, "W: show :")
	owner := "# Changelog\n\nOwner's own text.\n"
	writeFile(t, filepath.Join(env.W, "CHANGELOG.md"), owner)
	writeFile(t, filepath.Join(env.W, "shared.txt"), "resolved\n")
	if err := env.e.Retry(context.Background()); err != nil {
		t.Fatal(err)
	}
	requireState(t, env.e, runrec.StateCommitted)
	if got := gitRun(t, env.P, "show", "main:CHANGELOG.md"); got != strings.TrimSpace(owner) {
		t.Errorf("CHANGELOG.md on main: %q", got)
	}
	if got := countCalls(env, "W: show :"); got != stageReads {
		t.Errorf("the entry merge ran on an owner-edited file (%d stage reads, was %d)", got, stageReads)
	}
}

func TestLandMergeCommitFailurePausesWithGitsMessage(t *testing.T) {
	env := newLandEnv(t)
	writeFile(t, filepath.Join(env.W, "shared.txt"), "branch\n")
	env.moveBase("shared.txt", "base\n")
	env.approve()
	requireConflictPause(t, env)
	writeFile(t, filepath.Join(env.W, "shared.txt"), "resolved\n")
	writeFile(t, filepath.Join(env.fakes, "commit-fails"), "")
	if err := env.e.Retry(context.Background()); err != nil {
		t.Fatal(err)
	}
	rec := requireConflictPause(t, env)
	if !strings.Contains(rec.Reason, "git commit") || !strings.Contains(rec.Reason, "commit broke") || strings.Contains(rec.Reason, "\n") {
		t.Errorf("reason %q", rec.Reason)
	}
	// The switch is spent: the next retry commits.
	if err := env.e.Retry(context.Background()); err != nil {
		t.Fatal(err)
	}
	requireState(t, env.e, runrec.StateCommitted)
}

func TestLandCleanMergeIsUnchanged(t *testing.T) {
	env := newLandEnv(t)
	env.moveBase("base.txt", "from main\n")
	env.approve()
	requireState(t, env.e, runrec.StateCommitted)
	// S1647: git stops before the merge commit, and ork commits it once, after
	// the render, so no separate render commit follows.
	if got := countCalls(env, "W: commit -m Merge main into "+item); got != 1 {
		t.Errorf("ork made %d merge commits, want 1", got)
	}
	if got := countCalls(env, "W: commit -m Render"); got != 0 {
		t.Errorf("ork made %d render commits after a clean merge", got)
	}
}

func TestLandFixBriefDoesNotAskTheRoleToCommit(t *testing.T) {
	env := newLandEnv(t)
	section := env.e.feedbackSection(context.Background(), &runrec.Feedback{Kind: "land", File: "land-1.md"})
	body := section.Body
	for _, bad := range []string{"git add", "git commit", "--no-edit", "commit what it rewrote"} {
		if strings.Contains(body, bad) {
			t.Errorf("the land brief contains %q:\n%s", bad, body)
		}
	}
	if !strings.Contains(body, "do not commit") && !strings.Contains(body, "Do not commit") {
		t.Errorf("the land brief does not say the role does not commit:\n%s", body)
	}
}

func TestRoleToolsStillCannotCommit(t *testing.T) {
	commands := []string{"git add x", "git commit -m x", "git commit --no-edit", "git -C /w add x", "git -C /w commit -m x"}
	for _, entry := range DefaultImplementerAllowlist("") {
		if !strings.HasPrefix(entry, "Bash(") || !strings.HasSuffix(entry, ")") {
			continue
		}
		pat := strings.TrimSuffix(strings.TrimPrefix(entry, "Bash("), ")")
		// `*` matches any run of characters, slashes included.
		re := regexp.MustCompile("^" + strings.ReplaceAll(regexp.QuoteMeta(pat), `\*`, ".*") + "$")
		for _, cmd := range commands {
			if re.MatchString(cmd) {
				t.Errorf("allowlist entry %q matches %q", entry, cmd)
			}
		}
	}
}

func TestHasConflictMarkers(t *testing.T) {
	dir := t.TempDir()
	for name, tc := range map[string]struct {
		text string
		want bool
	}{
		"both":       {"a\n<<<<<<< HEAD\nx\n=======\ny\n>>>>>>> main\n", true},
		"lone rule":  {"Title\n=======\ntext\n", false},
		"open only":  {"<<<<<<< HEAD\n", false},
		"close only": {">>>>>>> main\n", false},
		"none":       {"plain\n", false},
	} {
		path := filepath.Join(dir, strings.ReplaceAll(name, " ", "-"))
		writeFile(t, path, tc.text)
		if got := hasConflictMarkers(path); got != tc.want {
			t.Errorf("%s: %v, want %v", name, got, tc.want)
		}
	}
	if hasConflictMarkers(filepath.Join(dir, "missing")) {
		t.Error("a missing file has markers")
	}
}

func TestSettleMergeReadsThePrefixThroughDepsGit(t *testing.T) {
	h := newHarness(t, func(o *harnessOpts) {
		o.routesFor = func(P, W string) []clitest.Route {
			return []clitest.Route{
				{Tool: "git", Args: []string{"-C", P, "rev-parse", "--show-prefix"}, Stdout: "sub/\n"},
				{Tool: "git", Args: []string{"-C", W, "diff", "--name-only", "--diff-filter=U", "-z"}, Stdout: "sub/.slicer/slices/S05.json\x00"},
			}
		}
	})
	e, err := New(context.Background(), h.deps, h.cfg)
	if err != nil {
		t.Fatal(err)
	}
	rec := e.run.Snapshot()
	done, err := e.settleMerge(context.Background(), rec, "main", false)
	if done {
		t.Fatal("settleMerge done, want a pause")
	}
	_ = err
	if calls := h.calls("git", "-C", h.P, "rev-parse", "--show-prefix"); len(calls) == 0 {
		t.Fatal("fake git never logged the rev-parse --show-prefix call for the project path")
	}
	files := []string{"sub/.slicer/slices/S05.json"}
	want := oneLine(trackingConflictReason("main", rec.Branch, h.W, rec.ID, files))
	if got := e.run.Snapshot().Reason; got != want {
		t.Fatalf("pause reason = %q, want %q", got, want)
	}
}
