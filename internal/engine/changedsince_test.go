// SPDX-License-Identifier: GPL-3.0-or-later

package engine

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/squalor-xyz/ork/internal/clitest"
	"github.com/squalor-xyz/ork/internal/runrec"
)

func changedSinceRec(env *landEnv, roles []runrec.RoleRecord) runrec.Record {
	rec := env.run.Snapshot()
	rec.Roles = roles
	return rec
}

func changedSinceEntries(body string) []string {
	var entries []string
	for _, line := range strings.Split(body, "\n") {
		if strings.HasPrefix(line, "- ") && strings.Contains(line, "`") {
			entries = append(entries, line)
		}
	}
	return entries
}

func TestChangedSinceSectionListsTheFiles(t *testing.T) {
	env := roundOverlayEnv(t)
	W, ctx := env.W, context.Background()
	writeFile(t, filepath.Join(W, "x", "a.go"), "package x\n\nfunc A() int { return 2 }\n")
	tree, err := env.e.worktreeTree(ctx, W, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	// After the row's tree: modify a.go, add b.go, delete a_test.go, change .slicer/.
	writeFile(t, filepath.Join(W, "x", "a.go"), "package x\n\nfunc A() int { return 3 }\n")
	writeFile(t, filepath.Join(W, "x", "b.go"), "package x\n\nfunc B() int { return 1 }\n")
	if err := os.Remove(filepath.Join(W, "x", "a_test.go")); err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(W, ".slicer", "tracked.json"), "{}\n")
	rec := changedSinceRec(env, []runrec.RoleRecord{{Role: RoleReviewer, Round: 1, Session: "s", Exit: string(ExitOK), StartTree: tree}})
	section := env.e.changedSinceSection(ctx, rec, "s", t.TempDir())
	if section == nil {
		t.Fatal("no section")
	}
	if section.Title != "Changed since your last report" {
		t.Fatalf("title = %q", section.Title)
	}
	for _, want := range []string{"reviewer", "round 1", "M", "A", "D", "x/a.go", "x/b.go", "x/a_test.go"} {
		if !strings.Contains(section.Body, want) {
			t.Errorf("body lacks %q:\n%s", want, section.Body)
		}
	}
	entries := changedSinceEntries(section.Body)
	if len(entries) != 3 {
		t.Fatalf("entries = %q, want exactly one M, one A and one D:\n%s", entries, section.Body)
	}
	// Entries are in path order: x/a.go (M), x/a_test.go (D), x/b.go (A).
	if !strings.Contains(entries[0], "M") || !strings.Contains(entries[0], "`x/a.go`") {
		t.Errorf("first entry = %q, want M x/a.go", entries[0])
	}
	if !strings.Contains(entries[1], "D") || !strings.Contains(entries[1], "`x/a_test.go`") {
		t.Errorf("second entry = %q, want D x/a_test.go", entries[1])
	}
	if !strings.Contains(entries[2], "A") || !strings.Contains(entries[2], "`x/b.go`") {
		t.Errorf("third entry = %q, want A x/b.go", entries[2])
	}
	if strings.Contains(section.Body, ".slicer/") {
		t.Errorf("body lists a .slicer/ path:\n%s", section.Body)
	}
	current, err := env.e.worktreeTree(ctx, W, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(section.Body, "git diff "+tree+" "+current+" -- ") {
		t.Errorf("body lacks the git diff command with both tree ids:\n%s", section.Body)
	}
}

func TestChangedSinceSectionSaysNothingChanged(t *testing.T) {
	env := roundOverlayEnv(t)
	ctx := context.Background()
	tree, err := env.e.worktreeTree(ctx, env.W, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	rec := changedSinceRec(env, []runrec.RoleRecord{{Role: RoleGate, Round: 2, Session: "s", Exit: string(ExitOK), StartTree: tree}})
	section := env.e.changedSinceSection(ctx, rec, "s", t.TempDir())
	if section == nil {
		t.Fatal("no section")
	}
	want := "No file changed since your session's last report (gate round 2), apart from any tracking files."
	if section.Body != want {
		t.Fatalf("body = %q, want %q", section.Body, want)
	}
	if len(changedSinceEntries(section.Body)) != 0 {
		t.Errorf("body holds a list:\n%s", section.Body)
	}
}

func TestChangedSinceSectionUsesTheSessionsLastOKRow(t *testing.T) {
	env := roundOverlayEnv(t)
	W, ctx := env.W, context.Background()
	writeFile(t, filepath.Join(W, "x", "a.go"), "package x\n\nfunc A() int { return 2 }\n")
	older, err := env.e.worktreeTree(ctx, W, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(W, "x", "b.go"), "package x\n\nfunc B() int { return 1 }\n")
	later, err := env.e.worktreeTree(ctx, W, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	rec := changedSinceRec(env, []runrec.RoleRecord{
		{Role: RoleReviewer, Round: 1, Session: "s", Exit: string(ExitOK), StartTree: older},
		{Role: RoleGate, Round: 1, Session: "s", Exit: string(ExitError), StartTree: later},
		{Role: RoleReviewer, Round: 1, Session: "other", Exit: string(ExitOK), StartTree: later},
	})
	section := env.e.changedSinceSection(ctx, rec, "s", t.TempDir())
	if section == nil {
		t.Fatal("no section")
	}
	// From the ok reviewer row (older tree): only b.go was added after it.
	if got := changedSinceEntries(section.Body); len(got) != 1 || !strings.Contains(got[0], "`x/b.go`") {
		t.Fatalf("entries = %q, want only b.go from the older tree:\n%s", got, section.Body)
	}
	if !strings.Contains(section.Body, "reviewer round 1") {
		t.Errorf("body does not name the ok reviewer row:\n%s", section.Body)
	}
}

func TestChangedSinceSectionIsOmitted(t *testing.T) {
	ctx := context.Background()
	env := roundOverlayEnv(t)
	tree, err := env.e.worktreeTree(ctx, env.W, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	rec := changedSinceRec(env, []runrec.RoleRecord{{Role: RoleReviewer, Round: 1, Session: "s", Exit: string(ExitOK), StartTree: tree}})
	if got := env.e.changedSinceSection(ctx, rec, "", t.TempDir()); got != nil {
		t.Errorf("empty session: section = %+v", got)
	}
	if got := env.e.changedSinceSection(ctx, rec, "missing", t.TempDir()); got != nil {
		t.Errorf("session with no row: section = %+v", got)
	}
	noTree := changedSinceRec(env, []runrec.RoleRecord{
		{Role: RoleReviewer, Round: 1, Session: "s", Exit: string(ExitOK), StartTree: tree},
		{Role: RoleGate, Round: 2, Session: "s", Exit: string(ExitOK)},
	})
	if got := env.e.changedSinceSection(ctx, noTree, "s", t.TempDir()); got != nil {
		t.Errorf("last ok row without a tree: section = %+v", got)
	}
	bad := changedSinceRec(env, []runrec.RoleRecord{{Role: RoleReviewer, Round: 1, Session: "s", Exit: string(ExitOK), StartTree: strings.Repeat("1", 40)}})
	got := env.e.changedSinceSection(ctx, bad, "s", t.TempDir())
	want := "Check incomplete: the files changed since your last report could not be listed; this does not block the run."
	if got == nil || got.Title != "Changed since your last report" || got.Body != want {
		t.Errorf("bad tree: section = %+v, want the one incomplete line", got)
	}
}

func TestResumedGateBriefListsFilesChangedSinceItsLastReport(t *testing.T) {
	repo, first, second := fixRoundTrees(t)
	h := newHarness(t, func(o *harnessOpts) {
		o.routesFor = func(P, W string) []clitest.Route {
			return []clitest.Route{
				{Tool: "git", Args: []string{"-C", W, "merge-base", "main", "HEAD"}, Stdout: "base\n"},
				diffRoute(W, "base", "internal/x/a.go"),
				{Tool: "git", Args: []string{"-C", W, "ls-files", "--others", "--exclude-standard", "-z", "--full-name"}},
				{Tool: "git", Args: []string{"-C", W, "rev-parse", "--git-path", "index"}, Stdout: "index\n"},
				{Tool: "git", Args: []string{"-C", W, "write-tree"}, Seq: []clitest.Reply{{Stdout: first + "\n"}, {Stdout: first + "\n"}, {Stdout: second + "\n"}}},
				{Tool: "git", Args: []string{"-C", W, "diff-tree", "-r", "--name-only", "-z", "--no-renames", first, second}, Stdout: "internal/x/a.go\x00"},
				{Tool: "git", Args: []string{"-C", W, "diff-tree", "-r", "--name-status", "-z", "--no-renames", first, second}, Stdout: "M\x00internal/x/a.go\x00"},
				{Tool: "git", Args: []string{"-C", W, "diff-tree", "-r", "--name-status", "-z", "--no-renames", second, second}},
				{Tool: "git", Args: []string{"-C", W, "show", first + ":internal/x/a.go"}, Stdout: "package x\n"},
			}
		}
	})
	h.runner.script = func(req Request, n int) (Result, error) {
		if req.Role == RoleReviewer {
			return Result{Exit: ExitOK, Session: "sess-reviewer", Report: findingsReview("1. engine.go:42 drops the error.")}, nil
		}
		return Result{}, nil
	}
	rec := requireState(t, h.start(), runrec.StateAwaitingApproval)
	if got, want := h.runner.roles(), []string{"implementer-1", "reviewer-1", "implementer-2", "gate-2"}; len(got) != len(want) || got[0] != want[0] || got[1] != want[1] || got[2] != want[2] || got[3] != want[3] {
		t.Fatalf("role rounds %v, want %v", got, want)
	}
	for _, req := range h.runner.requests() {
		switch req.Role + "-" + string(rune('0'+req.Round)) {
		case "gate-2":
			if !strings.Contains(req.Brief, "\n## Changed since your last report\n") {
				t.Errorf("gate-2 brief lacks the section:\n%s", req.Brief)
			}
			if !strings.Contains(req.Brief, "\n- M `internal/x/a.go`") {
				t.Errorf("gate-2 brief lacks the changed path:\n%s", req.Brief)
			}
		case "reviewer-1", "implementer-2":
			if strings.Contains(req.Brief, "## Changed since your last report") {
				t.Errorf("%s-%d brief holds the section", req.Role, req.Round)
			}
		}
	}
	trees := map[string]string{}
	for _, r := range rec.Roles {
		trees[r.Role+"-"+string(rune('0'+r.Round))] = r.StartTree
	}
	if trees["reviewer-1"] == "" {
		t.Errorf("reviewer-1 start_tree is empty")
	}
	if trees["gate-2"] == "" {
		t.Errorf("gate-2 start_tree is empty")
	}
	_ = repo
}
