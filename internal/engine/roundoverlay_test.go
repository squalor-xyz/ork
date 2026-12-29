// SPDX-License-Identifier: GPL-3.0-or-later

package engine

import (
	"context"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/squalor-xyz/ork/internal/clitest"
	"github.com/squalor-xyz/ork/internal/runrec"
)

// S1421, adj 1015 (engine.fix-round-overlay = write-tree): the worktree is
// written to a git tree at the start of each implementer fix round, and the
// Fix round overlays section reverts only that round's change.

const (
	roundOverlayGoMod = "module example.test/m\n\ngo 1.21\n"
	roundOverlayA     = "package x\n\nfunc A() int { return 1 }\n"
	roundOverlayTestA = "package x\n\nimport \"testing\"\n\nfunc TestA(t *testing.T) {\n\tif A() < 1 {\n\t\tt.Fatal(\"a\")\n\t}\n}\n"
)

// roundOverlayEnv is a real repository whose worktree holds a Go module with
// x/a.go and x/a_test.go committed.
func roundOverlayEnv(t *testing.T) *landEnv {
	t.Helper()
	env := newLandEnv(t)
	writeFile(t, filepath.Join(env.W, "go.mod"), roundOverlayGoMod)
	writeFile(t, filepath.Join(env.W, "x", "a.go"), roundOverlayA)
	writeFile(t, filepath.Join(env.W, "x", "a_test.go"), roundOverlayTestA)
	gitRun(t, env.W, "add", "-A")
	gitRun(t, env.W, "commit", "-q", "-m", "base")
	return env
}

func readFileString(t *testing.T, file string) string {
	t.Helper()
	b, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func isHexID(s string) bool {
	if len(s) != 40 {
		return false
	}
	for _, c := range s {
		if !strings.ContainsRune("0123456789abcdef", c) {
			return false
		}
	}
	return true
}

func TestWorktreeTreeLeavesTheIndexAndTreeAlone(t *testing.T) {
	env := roundOverlayEnv(t)
	W := env.W
	writeFile(t, filepath.Join(W, "x", "a.go"), "package x\n\nfunc A() int { return 5 }\n")
	writeFile(t, filepath.Join(W, "x", "b.go"), "package x\n\nfunc B() int { return 6 }\n")
	index := gitRun(t, W, "rev-parse", "--git-path", "index")
	if !filepath.IsAbs(index) {
		index = filepath.Join(W, index)
	}
	statusBefore, headBefore := gitRun(t, W, "status", "--porcelain"), gitRun(t, W, "rev-parse", "HEAD")
	indexBefore := readFileString(t, index)
	scratch := t.TempDir()

	id, err := env.e.worktreeTree(context.Background(), W, scratch)
	if err != nil {
		t.Fatal(err)
	}
	if !isHexID(id) {
		t.Fatalf("tree id %q is not 40 hex digits", id)
	}
	if got := gitRun(t, W, "cat-file", "-t", id); got != "tree" {
		t.Errorf("object %s is a %q, want tree", id, got)
	}
	if got := gitRun(t, W, "show", id+":x/a.go"); !strings.Contains(got, "return 5") {
		t.Errorf("x/a.go in the tree: %q", got)
	}
	gitRun(t, W, "cat-file", "-e", id+":x/b.go")
	if got := gitRun(t, W, "status", "--porcelain"); got != statusBefore {
		t.Errorf("status changed:\n%s\nwas:\n%s", got, statusBefore)
	}
	if got := gitRun(t, W, "rev-parse", "HEAD"); got != headBefore {
		t.Errorf("HEAD moved: %s, was %s", got, headBefore)
	}
	if got := readFileString(t, index); got != indexBefore {
		t.Error("the worktree's index file changed")
	}
	if left, _ := os.ReadDir(scratch); len(left) != 0 {
		t.Errorf("the temporary index was left in the scratch directory: %v", left)
	}
}

func TestWorktreeTreeSeesASameSizeEditInTheIndexMtimeTick(t *testing.T) {
	env := roundOverlayEnv(t)
	W := env.W
	gitRun(t, W, "config", "core.trustctime", "false")
	instant := time.Now().Add(-time.Hour).Truncate(time.Second)
	a := filepath.Join(W, "x", "a.go")
	if err := os.Chtimes(a, instant, instant); err != nil {
		t.Fatal(err)
	}
	gitRun(t, W, "add", "x/a.go")
	writeFile(t, a, "package x\n\nfunc A() int { return 2 }\n")
	index := gitRun(t, W, "rev-parse", "--git-path", "index")
	if !filepath.IsAbs(index) {
		index = filepath.Join(W, index)
	}
	if err := os.Chtimes(a, instant, instant); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(index, instant, instant); err != nil {
		t.Fatal(err)
	}
	id, err := env.e.worktreeTree(context.Background(), W, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if got := gitRun(t, W, "show", id+":x/a.go"); !strings.Contains(got, "return 2") {
		t.Errorf("x/a.go in the tree: %q, want return 2", got)
	}
}

func TestFixRoundTreeNeedsTheNewestImplementerRound(t *testing.T) {
	tree := strings.Repeat("a", 40)
	impl := func(round int, tree string) runrec.RoleRecord {
		return runrec.RoleRecord{Role: RoleImplementer, Round: round, StartTree: tree}
	}
	for name, tc := range map[string]struct {
		roles []runrec.RoleRecord
		round int
		tree  string
	}{
		"round 2":                      {[]runrec.RoleRecord{impl(1, ""), impl(2, tree)}, 2, tree},
		"round 1 only":                 {[]runrec.RoleRecord{impl(1, "")}, 0, ""},
		"a later round without a tree": {[]runrec.RoleRecord{impl(1, ""), impl(2, tree), impl(3, "")}, 0, ""},
		"a retry of the same round":    {[]runrec.RoleRecord{impl(2, tree), impl(2, "")}, 2, tree},
		// Every attempt of round N writes a tree (round.go); the round started at
		// the first one, so a retry must not move the overlay base.
		"a retry with its own tree wants the first attempt's": {[]runrec.RoleRecord{impl(1, ""), impl(2, tree), impl(2, strings.Repeat("b", 40))}, 2, tree},
		"the first attempt wrote no tree":                     {[]runrec.RoleRecord{impl(2, ""), impl(2, strings.Repeat("b", 40))}, 2, strings.Repeat("b", 40)},
		"newest tree wins":                                    {[]runrec.RoleRecord{impl(2, strings.Repeat("b", 40)), impl(3, tree)}, 3, tree},
		"a part row is not a fix round": {[]runrec.RoleRecord{
			{Role: RoleImplementer, Part: "p1", Round: 2, StartTree: tree}}, 0, ""},
		"a reviewer row is not": {[]runrec.RoleRecord{{Role: RoleReviewer, Round: 2, StartTree: tree}}, 0, ""},
	} {
		t.Run(name, func(t *testing.T) {
			round, got := fixRoundTree(runrec.Record{Roles: tc.roles})
			if round != tc.round || got != tc.tree {
				t.Errorf("fixRoundTree = %d, %q; want %d, %q", round, got, tc.round, tc.tree)
			}
		})
	}
}

// roundOverlayRecord is the run record of a fix round that started at tree.
func roundOverlayRecord(env *landEnv, tree string) runrec.Record {
	rec := env.run.Snapshot()
	rec.Roles = []runrec.RoleRecord{
		{Role: RoleImplementer, Round: 1},
		{Role: RoleImplementer, Round: 2, StartTree: tree},
	}
	return rec
}

func roundOverlayLines(body string) (entries []string) {
	for _, line := range strings.Split(body, "\n") {
		if strings.HasPrefix(line, "- `") {
			entries = append(entries, line)
		}
	}
	return entries
}

func TestRoundOverlayRevertsOnlyTheFixRoundChange(t *testing.T) {
	env := roundOverlayEnv(t)
	W, ctx, tmp := env.W, context.Background(), t.TempDir()
	// Round 1 changes A; round 2 starts from that.
	writeFile(t, filepath.Join(W, "x", "a.go"), "package x\n\nfunc A() int { return 2 }\n")
	tree, err := env.e.worktreeTree(ctx, W, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(W, "x", "a.go"), "package x\n\nfunc A() int { return 2 }\n\nfunc B() int { return 3 }\n")
	writeFile(t, filepath.Join(W, "x", "a_test.go"), roundOverlayTestA+"\nfunc TestB(t *testing.T) {}\n")

	section := env.e.roundOverlaySection(ctx, roundOverlayRecord(env, tree), tmp)
	if section == nil || section.Title != "Fix round overlays" {
		t.Fatalf("section = %+v", section)
	}
	overlay := filepath.Join(tmp, "overlay-round-2-1.json")
	command := "go -C " + ShellWord(W) + " test -overlay " + ShellWord(overlay) + " -count=1 ./x"
	if got, want := roundOverlayLines(section.Body), []string{"- `x/a.go`: `" + command + "`"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("entries = %q, want %q\n%s", got, want, section.Body)
	}
	testLine := "  - Test `TestB`: `go -C " + ShellWord(W) + " test -overlay " + ShellWord(overlay) + " -count=1 -run TestB ./x`"
	if !strings.Contains(section.Body, "\n"+testLine) {
		t.Errorf("no Test sub-line for TestB:\n%s", section.Body)
	}
	if strings.Contains(section.Body, "TestA") {
		t.Errorf("TestA was not added in the round:\n%s", section.Body)
	}
	for _, want := range []string{"fix round 2 started", "changes from earlier rounds stay in place", "`## Base overlays`"} {
		if !strings.Contains(section.Body, want) {
			t.Errorf("the intro lacks %q:\n%s", want, section.Body)
		}
	}
	replace := baseOverlayReplace(t, overlay)
	copyPath := filepath.Join(tmp, "round-2", "x", "a.go")
	if want := map[string]string{wantOverlayKey(W, "x", "a.go"): copyPath}; !reflect.DeepEqual(replace, want) {
		t.Fatalf("Replace = %v, want %v", replace, want)
	}
	if got := readFileString(t, copyPath); !strings.Contains(got, "return 2") || strings.Contains(got, "B()") {
		t.Errorf("the copy is not round 1's text:\n%s", got)
	}
}

// TestRoundOverlayHidesAFileNewInTheRound: a file the tree lacks maps to "".
func TestRoundOverlayHidesAFileNewInTheRound(t *testing.T) {
	env := roundOverlayEnv(t)
	W, ctx, tmp := env.W, context.Background(), t.TempDir()
	tree, err := env.e.worktreeTree(ctx, W, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(W, "x", "c.go"), "package x\n\nfunc C() int { return 4 }\n")

	section := env.e.roundOverlaySection(ctx, roundOverlayRecord(env, tree), tmp)
	if section == nil {
		t.Fatal("no section for a file new in the round")
	}
	overlay := filepath.Join(tmp, "overlay-round-2-1.json")
	if got, want := roundOverlayLines(section.Body), []string{"- `x/c.go`: `go -C " + ShellWord(W) + " test -overlay " + ShellWord(overlay) + " -count=1 ./x`"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("entries = %q, want %q", got, want)
	}
	if got, want := baseOverlayReplace(t, overlay), map[string]string{wantOverlayKey(W, "x", "c.go"): ""}; !reflect.DeepEqual(got, want) {
		t.Errorf("Replace = %v, want %v", got, want)
	}
}

func TestRoundOverlayReportsAFileThatDoesNotBuildWithoutIt(t *testing.T) {
	env := roundOverlayEnv(t)
	W, ctx := env.W, context.Background()
	tree, err := env.e.worktreeTree(ctx, W, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	// A test of the round calls the function the round adds, so reverting the
	// product file alone does not build.
	writeFile(t, filepath.Join(W, "x", "a.go"), roundOverlayA+"\nfunc B() int { return 3 }\n")
	writeFile(t, filepath.Join(W, "x", "a_test.go"), roundOverlayTestA+"\nfunc TestB(t *testing.T) { _ = B() }\n")

	section := env.e.roundOverlaySection(ctx, roundOverlayRecord(env, tree), t.TempDir())
	if section == nil {
		t.Fatal("no section")
	}
	entries := roundOverlayLines(section.Body)
	if len(entries) != 1 || !strings.HasPrefix(entries[0], "- `x/a.go`: does not build: ") || !strings.Contains(entries[0], "undefined: B") {
		t.Errorf("entries = %q", entries)
	}
	if strings.Contains(section.Body, "-overlay") && strings.Contains(section.Body, "Test `TestB`") {
		t.Errorf("a file that does not build offers test commands:\n%s", section.Body)
	}
}

// TestRoundOverlayKeysMatchThroughASymlinkedWorktree: `go -C DIR` reads its
// working directory as the symlink-resolved path (macOS t.TempDir() is under
// /var, a link to /private/var), so a Replace key built from the unresolved
// worktree path matches no package file and go ignores the overlay.
func TestRoundOverlayKeysMatchThroughASymlinkedWorktree(t *testing.T) {
	env := roundOverlayEnv(t)
	W, ctx := env.W, context.Background()
	tree, err := env.e.worktreeTree(ctx, W, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(W, "x", "a.go"), roundOverlayA+"\nfunc B() int { return 3 }\n")
	writeFile(t, filepath.Join(W, "x", "a_test.go"), roundOverlayTestA+"\nfunc TestB(t *testing.T) { _ = B() }\n")
	link := filepath.Join(t.TempDir(), "link")
	if err := os.Symlink(W, link); err != nil {
		t.Skipf("symlinks are not available: %v", err)
	}
	rec := roundOverlayRecord(env, tree)
	rec.Worktree = link

	section := env.e.roundOverlaySection(ctx, rec, t.TempDir())
	if section == nil {
		t.Fatal("no section")
	}
	entries := roundOverlayLines(section.Body)
	if len(entries) != 1 || !strings.HasPrefix(entries[0], "- `x/a.go`: does not build: ") || !strings.Contains(entries[0], "undefined: B") {
		t.Errorf("entries = %q", entries)
	}
}

// TestMutationOverlayKeyMatchesThroughASymlinkedWorktree covers the mutation
// overlay (S697), which keys its Replace map the same way (S1717): deleting
// the function body of x/a.go must fail go vet when the worktree is a link.
func TestMutationOverlayKeyMatchesThroughASymlinkedWorktree(t *testing.T) {
	env := roundOverlayEnv(t)
	link := filepath.Join(t.TempDir(), "link")
	if err := os.Symlink(env.W, link); err != nil {
		t.Skipf("symlinks are not available: %v", err)
	}
	rec := env.run.Snapshot()
	rec.Worktree = link

	// Line 3 is the func A line; the test file still calls A().
	_, _, problem := env.e.buildMutationOverlay(context.Background(), rec, t.TempDir(), 1, lineDeletion{path: "x/a.go", ranges: []lineRange{{3, 3}}})
	if !strings.HasPrefix(problem, "does not build with those lines deleted: ") {
		t.Errorf("problem = %q", problem)
	}
}

func TestRoundOverlaySectionIsOmitted(t *testing.T) {
	ctx := context.Background()
	t.Run("no tree recorded", func(t *testing.T) {
		env := roundOverlayEnv(t)
		writeFile(t, filepath.Join(env.W, "x", "a.go"), "package x\n\nfunc A() int { return 9 }\n")
		rec := env.run.Snapshot()
		rec.Roles = []runrec.RoleRecord{{Role: RoleImplementer, Round: 1}}
		if got := env.e.roundOverlaySection(ctx, rec, t.TempDir()); got != nil {
			t.Errorf("section for round 1 only: %+v", got)
		}
	})
	t.Run("no Go change since the tree", func(t *testing.T) {
		env := roundOverlayEnv(t)
		tree, err := env.e.worktreeTree(ctx, env.W, t.TempDir())
		if err != nil {
			t.Fatal(err)
		}
		if got := env.e.roundOverlaySection(ctx, roundOverlayRecord(env, tree), t.TempDir()); got != nil {
			t.Errorf("section with no change: %+v", got)
		}
		// A test file and a text file changed: no non-test Go file.
		writeFile(t, filepath.Join(env.W, "x", "a_test.go"), roundOverlayTestA+"\nfunc TestB(t *testing.T) {}\n")
		writeFile(t, filepath.Join(env.W, "notes.md"), "notes\n")
		if got := env.e.roundOverlaySection(ctx, roundOverlayRecord(env, tree), t.TempDir()); got != nil {
			t.Errorf("section with only a test file and a text file changed: %+v", got)
		}
	})
	t.Run("tree not in the repository", func(t *testing.T) {
		env := roundOverlayEnv(t)
		writeFile(t, filepath.Join(env.W, "x", "a.go"), "package x\n\nfunc A() int { return 9 }\n")
		got := env.e.roundOverlaySection(ctx, roundOverlayRecord(env, strings.Repeat("1", 40)), t.TempDir())
		want := "Check incomplete: the worktree at the start of fix round 2 could not be read; this does not block the run."
		if got == nil || got.Title != "Fix round overlays" || got.Body != want {
			t.Errorf("section = %+v, want the one incomplete line", got)
		}
	})
}

// fixRoundTrees makes a real repository with two trees (the worktree at the
// start of the fix round, and later) for harness runs whose git is a fake.
func fixRoundTrees(t *testing.T) (dir, first, second string) {
	t.Helper()
	dir = t.TempDir()
	gitRun(t, dir, "init", "-q", "-b", "main")
	writeFile(t, filepath.Join(dir, "a.txt"), "one\n")
	gitRun(t, dir, "add", "-A")
	first = gitRun(t, dir, "write-tree")
	writeFile(t, filepath.Join(dir, "a.txt"), "two\n")
	gitRun(t, dir, "add", "-A")
	second = gitRun(t, dir, "write-tree")
	return dir, first, second
}

// fixRoundHarness runs a slice whose check stays red once, so a fix round runs,
// and then the reviewer and the gate. The git fake answers the tree calls.
func fixRoundHarness(t *testing.T) (h *harness, repo, first, second string) {
	t.Helper()
	repo, first, second = fixRoundTrees(t)
	h = newHarness(t, func(o *harnessOpts) {
		o.routesFor = func(P, W string) []clitest.Route {
			return []clitest.Route{
				{Tool: "git", Args: []string{"-C", W, "merge-base", "main", "HEAD"}, Stdout: "base\n"},
				diffRoute(W, "base", "internal/x/a.go"),
				{Tool: "git", Args: []string{"-C", W, "ls-files", "--others", "--exclude-standard", "-z", "--full-name"}},
				{Tool: "git", Args: []string{"-C", W, "rev-parse", "--git-path", "index"}, Stdout: "index\n"},
				{Tool: "git", Args: []string{"-C", W, "write-tree"}, Seq: []clitest.Reply{{Stdout: first + "\n"}, {Stdout: second + "\n"}}},
				{Tool: "git", Args: []string{"-C", W, "diff-tree", "-r", "--name-only", "-z", "--no-renames", first, second}, Stdout: "internal/x/a.go\x00"},
				{Tool: "git", Args: []string{"-C", W, "diff-tree", "-r", "--name-status", "-z", "--no-renames", first, second}, Stdout: "M\x00internal/x/a.go\x00"},
				{Tool: "git", Args: []string{"-C", W, "diff-tree", "-r", "--name-status", "-z", "--no-renames", second, second}},
				{Tool: "git", Args: []string{"-C", W, "show", first + ":internal/x/a.go"}, Stdout: "package x\n"},
			}
		}
	})
	h.checks.outputs = []CheckOutput{{Output: goFailOutput("TestSecond")}, {Output: goFailOutput("TestSecond")}, {OK: true, Output: "ok\n"}}
	return h, repo, first, second
}

func TestFixRoundRecordsTheStartTree(t *testing.T) {
	h, repo, first, second := fixRoundHarness(t)
	rec := requireState(t, h.start(), runrec.StateAwaitingApproval)
	if got, want := h.runner.roles(), []string{"implementer-1", "implementer-2", "reviewer-2", "gate-2"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("role rounds %v, want %v", got, want)
	}
	trees := map[string]string{}
	for _, r := range rec.Roles {
		trees[r.Role+"-"+string(rune('0'+r.Round))] = r.StartTree
	}
	if got := trees["implementer-1"]; got != "" {
		t.Errorf("implementer round 1 has start_tree %q", got)
	}
	if got := trees["implementer-2"]; got == "" || got != first {
		t.Fatalf("implementer round 2 start_tree = %q, want %q", got, first)
	}
	if got := gitRun(t, repo, "cat-file", "-t", trees["implementer-2"]); got != "tree" {
		t.Errorf("start_tree is a %q, want tree", got)
	}
	for _, name := range []string{"reviewer-2", "gate-2"} {
		if got := trees[name]; got == "" || got != second {
			t.Errorf("%s start_tree = %q, want %q", name, got, second)
		}
	}
}

func TestFixRoundBriefsHoldFixRoundOverlays(t *testing.T) {
	h, _, _, _ := fixRoundHarness(t)
	requireState(t, h.start(), runrec.StateAwaitingApproval)
	for _, req := range h.runner.requests() {
		_, brief, _ := strings.Cut(req.Brief, "\n# Brief\n")
		has := strings.Contains(brief, "\n## Fix round overlays\n")
		switch req.Role + "-" + string(rune('0'+req.Round)) {
		case "reviewer-2", "gate-2":
			if !has {
				t.Errorf("%s-%d brief lacks the section", req.Role, req.Round)
				continue
			}
			overlay := filepath.Join(req.TMPDir, "overlay-round-2-1.json")
			want := "- `internal/x/a.go`: `go -C " + ShellWord(h.W) + " test -overlay " + ShellWord(overlay) + " -count=1 ./internal/x`"
			if !strings.Contains(req.Brief, want) {
				t.Errorf("%s-%d brief lacks %q:\n%s", req.Role, req.Round, want, req.Brief)
			}
			if !strings.Contains(brief, "\n## Base overlays\n") {
				t.Errorf("%s-%d lost the Base overlays section", req.Role, req.Round)
			} else if strings.Index(brief, "\n## Fix round overlays\n") < strings.Index(brief, "\n## Base overlays\n") {
				t.Errorf("%s-%d: Fix round overlays come before Base overlays", req.Role, req.Round)
			}
		default:
			if has {
				t.Errorf("%s-%d brief holds the section", req.Role, req.Round)
			}
		}
	}
}
