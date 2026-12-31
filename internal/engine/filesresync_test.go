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
	"github.com/squalor-xyz/ork/internal/slicercli"
)

const (
	resyncBase   = "- `internal/engine/old.go`"
	resyncMain   = "- `internal/engine/new.go`"
	resyncMain2  = "- `internal/engine/newer.go`"
	resyncBranch = "- `internal/engine/branch.go`"
)

// filesResyncHarness starts a run whose slice answers: the worktree's show
// with workFiles, one reply per read (the last one repeats), main's show with
// mainFiles in the same way, and the merge base's show with baseFiles. The
// merge base is the branch's own base commit, as in specEditsHarness. Every
// slicer edit answers as a success, so a test reads the calls it made.
func filesResyncHarness(t *testing.T, workFiles, mainFiles []string, baseFiles string) *harness {
	t.Helper()
	archive := filepath.Join(t.TempDir(), "base.tar")
	if err := os.WriteFile(archive, slicerTar(t, tarEntry{name: ".slicer/", dir: true}), 0o600); err != nil {
		t.Fatal(err)
	}
	replies := func(files []string) []clitest.Reply {
		var out []clitest.Reply
		for _, body := range files {
			out = append(out, clitest.Reply{Stdout: uiSliceJSON(body)})
		}
		return out
	}
	h := newHarness(t, func(o *harnessOpts) {
		o.routesFor = func(P, W string) []clitest.Route {
			return []clitest.Route{
				{Tool: "git", Args: []string{"-C", W, "status", "--porcelain=v1", "-z", "--untracked-files=all"}},
				{Tool: "git", Args: []string{"-C", W, "merge-base", "main", "HEAD"}, Stdout: "base\n"},
				diffRouteExact(W, "base", "internal/tui/model.go"),
				{Tool: "git", Args: []string{"-C", W, "ls-files", "--others", "--exclude-standard", "-z", "--full-name"}},
				{Tool: "git", Args: []string{"-C", W, "archive", "--format=tar", "base", "--", ".slicer"}, File: archive},
				{Tool: "slicer", Args: []string{"show", item, "--json", "--lean", "--root", W}, Seq: replies(workFiles)},
				{Tool: "slicer", Args: []string{"show", item, "--json", "--lean", "--root", P}, Seq: replies(mainFiles)},
				{Tool: "slicer", Args: []string{"show", item, "--json", "--lean", "--root"}, Prefix: true, Stdout: uiSliceJSON(baseFiles)},
				{Tool: "slicer", Args: []string{"edit", item, "--section", "Files"}, Prefix: true, Stdout: "{}"},
			}
		}
	})
	for _, role := range []string{RoleArchitect, RoleUI} {
		h.cfg.Lineup[role] = []runrec.LineupEntry{{Vendor: "claude", Model: "opus", Effort: "high"}}
	}
	h.runner.script = func(req Request, _ int) (Result, error) {
		if req.Role == RoleArchitect {
			return Result{Exit: ExitOK, Report: architectReport}, nil
		}
		return Result{}, nil
	}
	return h
}

// resyncEdits returns the slicer edit calls the run made, in order.
func resyncEdits(h *harness) []clitest.Call {
	var out []clitest.Call
	for _, c := range h.fake.CallsTo("slicer") {
		if len(c.Args) > 0 && c.Args[0] == "edit" {
			out = append(out, c)
		}
	}
	return out
}

// resyncBrief returns the brief of the run's first round of role.
func resyncBrief(t *testing.T, h *harness, role string) string {
	t.Helper()
	for _, req := range h.runner.requests() {
		if req.Role == role {
			return req.Brief
		}
	}
	t.Fatalf("%s did not run", role)
	return ""
}

func TestResyncFilesCopiesMainFilesIntoWorktreeBrief(t *testing.T) {
	// The worktree's first read is the one ork resyncs from; the reads after
	// its edit see main's Files.
	h := filesResyncHarness(t, []string{resyncBase, resyncMain}, []string{resyncMain}, resyncBase)
	requireState(t, h.start(), runrec.StateAwaitingApproval)
	edits := resyncEdits(h)
	if len(edits) != 1 {
		t.Fatalf("slicer edit calls = %d, want 1: %v", len(edits), edits)
	}
	if args := edits[0].Args; !strings.HasSuffix(strings.Join(args, " "), "--root "+h.W) || !containsArg(args, "--text="+resyncMain) {
		t.Fatalf("edit args = %v, want main's Files on root %s", args, h.W)
	}
	brief := resyncBrief(t, h, RoleImplementer)
	if !strings.Contains(brief, resyncMain) || strings.Contains(brief, resyncBase) {
		t.Fatalf("implementer brief does not list the resynced Files:\n%s", brief)
	}
	// ork's own copy is not the implementer's edit, so the reviewer's notice does not name Files (S1816).
	if _, notice, found := strings.Cut(resyncBrief(t, h, RoleReviewer), "## Spec edited on this branch\n\n"); found {
		t.Fatalf("reviewer notice names the resynced Files as a branch edit: %q", notice)
	}
}

// TestResyncFilesCopiesInTheReviewersRound asserts that a copy made before the
// reviewer's round is not named as a branch edit in that round's notice.
// main's Files change after the implementer's round, so review copies before
// it starts its rounds.
func TestResyncFilesCopiesInTheReviewersRound(t *testing.T) {
	// Reads in order: the implementer's cited and resync main reads (the first
	// main reply is the one New takes), the worktree reads of the implementer's
	// resync and its own round, one more worktree read, the checks read for
	// the Files paths (S1465, one worktree reply of the base Files), then the
	// reviewer's resync (base), where main's reply has changed, and its own
	// round (copy).
	h := filesResyncHarness(t, []string{resyncBase, resyncBase, resyncBase, resyncBase, resyncBase, resyncBase, resyncMain}, []string{resyncBase, resyncBase, resyncBase, resyncMain, resyncMain}, resyncBase)
	requireState(t, h.start(), runrec.StateAwaitingApproval)
	if edits := resyncEdits(h); len(edits) != 1 {
		t.Fatalf("slicer edit calls = %d, want 1: %v", len(edits), edits)
	}
	if _, notice, found := strings.Cut(resyncBrief(t, h, RoleReviewer), "## Spec edited on this branch\n\n"); found {
		t.Fatalf("reviewer notice names the resynced Files as a branch edit: %q", notice)
	}
}

// TestResyncFilesKeepsWorktreeFilesEdit asserts that no copy happens over a
// branch edit, so it stays green on the base by design.
// ork:passes-on-base
func TestResyncFilesKeepsWorktreeFilesEdit(t *testing.T) {
	// The branch edited Files: the worktree no longer matches the merge base.
	h := filesResyncHarness(t, []string{resyncBranch}, []string{resyncMain}, resyncBase)
	requireState(t, h.start(), runrec.StateAwaitingApproval)
	if edits := resyncEdits(h); len(edits) != 0 {
		t.Fatalf("slicer edit calls = %v, want none", edits)
	}
	brief := resyncBrief(t, h, RoleImplementer)
	if !strings.Contains(brief, resyncBranch) || strings.Contains(brief, resyncMain) {
		t.Fatalf("implementer brief does not keep the branch's Files:\n%s", brief)
	}
}

func TestResyncFilesCopiesASecondMainEdit(t *testing.T) {
	// The first resync reads main's first edit and copies it. Between the
	// two calls main's Files change again; the worktree still holds the copy.
	// New reads the main checkout's slice once before the first resync, so
	// main's first reply is that read's.
	h := filesResyncHarness(t, []string{resyncBase, resyncMain}, []string{resyncMain, resyncMain, resyncMain2}, resyncBase)
	e, err := New(context.Background(), h.deps, h.cfg)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	e.resyncFiles(context.Background(), e.Snapshot())
	e.resyncFiles(context.Background(), e.Snapshot())
	edits := resyncEdits(h)
	if len(edits) != 2 {
		t.Fatalf("slicer edit calls = %d, want 2: %v", len(edits), edits)
	}
	if !containsArg(edits[1].Args, "--text="+resyncMain2) {
		t.Fatalf("second edit args = %v, want main's second Files", edits[1].Args)
	}
}

// TestResyncFilesLeavesWorktreeAlone asserts that no copy happens, so it stays
// green on the base by design.
// ork:passes-on-base
func TestResyncFilesLeavesWorktreeAlone(t *testing.T) {
	for _, tc := range []struct {
		name       string
		main, work string
		copied     bool // the worktree holds ork's earlier copy of work
	}{
		{"main matches the worktree", resyncMain, resyncMain, false},
		{"main matches the worktree's copy", resyncMain, resyncMain, true},
		{"main has no Files", "", resyncBase, false},
		{"main is back at the merge base", resyncBase, resyncMain, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := filesResyncHarness(t, []string{tc.work}, []string{tc.main}, resyncBase)
			e, err := New(context.Background(), h.deps, h.cfg)
			if err != nil {
				t.Fatalf("New: %v", err)
			}
			if tc.copied {
				if err := e.run.Update(func(r *runrec.Record) { r.FilesResynced = filesSum(tc.work) }); err != nil {
					t.Fatal(err)
				}
			}
			e.resyncFiles(context.Background(), e.Snapshot())
			if edits := resyncEdits(h); len(edits) != 0 {
				t.Fatalf("slicer edit calls = %v, want none", edits)
			}
		})
	}
}

func TestSpecEditsSectionLeavesOutResyncedFiles(t *testing.T) {
	main := specEditsJSON(t, &slicercli.Spec{Sections: []slicercli.Section{{Heading: "Files", Body: "old"}, {Heading: "Check", Body: "same"}}})
	work := specEditsJSON(t, &slicercli.Spec{Sections: []slicercli.Section{{Heading: "Files", Body: "copied"}, {Heading: "Check", Body: "changed"}}})
	want := "The implementer changed these sections of the slice on this branch: Check.\n" + specEditsCurrent
	if got := specEditsSection(work, main, filesSum("copied")); got == nil || got.Body != want {
		t.Fatalf("section = %+v; want %q", got, want)
	}
}

func containsArg(args []string, want string) bool {
	for _, a := range args {
		if a == want {
			return true
		}
	}
	return false
}
