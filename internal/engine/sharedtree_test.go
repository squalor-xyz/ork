// SPDX-License-Identifier: GPL-3.0-or-later

package engine

import (
	"strings"
	"testing"

	"github.com/squalor-xyz/ork/internal/clitest"
	"github.com/squalor-xyz/ork/internal/runrec"
)

// sharedTreeDiffRoute answers the branch diff read against the merge base
// "base" with stdout, or fails it when exit is not 0.
func sharedTreeDiffRoute(W, stdout string, exit int) clitest.Route {
	return clitest.Route{Tool: "git", Args: []string{"-C", W, "diff", "--no-color", "--no-ext-diff", "--no-renames", "--unified=0", "base"}, Stdout: stdout, Exit: exit}
}

// sharedTreeAddDiff is a diff that adds a line holding the two string literals
// to the Go file path.
func sharedTreeAddDiff(path, added string) string {
	return "diff --git a/" + path + " b/" + path + "\n" +
		"index 1111111..2222222 100644\n" +
		"--- a/" + path + "\n" +
		"+++ b/" + path + "\n" +
		"@@ -10,0 +11 @@\n" +
		"+" + added + "\n"
}

const sharedTreeRemoveLine = `	out, err := git.Run("worktree", "remove", "--force", rec.Worktree)`

const (
	sharedTreeDaemon = "package daemon\n\nfunc plan() {\n\ttree := filledTree(proj, item)\n\t_ = tree\n}\n\nfunc filledTree(proj, item string) string { return proj + item }\n"
	sharedTreeEngine = "package engine\n\nfunc other() {\n\tp := filledTree(a, b)\n\t_ = p\n}\n"
)

// sharedTreeHarness runs a round whose branch diff read answers with diff
// (failing when exit is not 0) over a worktree that holds files.
func sharedTreeHarness(t *testing.T, diff string, exit int, files map[string]string) *harness {
	t.Helper()
	return ucsReviewerHarness(t, files, "internal/x/x.go\x00", func(W string) []clitest.Route {
		return []clitest.Route{sharedTreeDiffRoute(W, diff, exit)}
	})
}

// sharedTreeBody returns the body of the brief's Runs that share a worktree
// path section.
func sharedTreeBody(brief string) (string, bool) {
	_, body, found := strings.Cut(brief, "## Runs that share a worktree path\n\n")
	if !found {
		return "", false
	}
	body, _, _ = strings.Cut(body, "\n## ")
	return body, true
}

func TestSharedTreeSectionListsFilledTreeCallers(t *testing.T) {
	files := map[string]string{
		"internal/daemon/runs.go":        sharedTreeDaemon,
		"internal/engine/other.go":       sharedTreeEngine,
		"internal/engine/other_test.go":  "package engine\n\nfunc TestOther() { filledTree(a, b) }\n",
		"cmd/ork/main.go":                "package main\n\nfunc main() { filledTree(a, b) }\n",
		"internal/engine/not_go.md":      "filledTree(a, b)\n",
		"internal/engine/placeholder.go": "package engine\n",
	}
	h := sharedTreeHarness(t, sharedTreeAddDiff("internal/x/x.go", sharedTreeRemoveLine), 0, files)
	requireState(t, h.start(), runrec.StateAwaitingApproval)
	for _, role := range []string{RoleReviewer, RoleGate} {
		body, found := sharedTreeBody(staleDocsRequest(t, h, role).Brief)
		if want := role == RoleReviewer; found != want {
			t.Errorf("%s brief holds the section = %v, want %v", role, found, want)
			continue
		}
		if !found {
			continue
		}
		first := "- `internal/daemon/runs.go:4` (`tree := filledTree(proj, item)`)"
		second := "- `internal/engine/other.go:4` (`p := filledTree(a, b)`)"
		if !strings.Contains(body, first+"\n"+second) {
			t.Errorf("section does not list both callers in order:\n%s", body)
		}
		if n := strings.Count(body, "\n- `"); n != 2 || !strings.HasPrefix(body, "This branch adds a git worktree remove.") {
			t.Errorf("section lists %d callers, want 2, or lacks the opening:\n%s", n, body)
		}
		if !strings.Contains(body, "advisory") || strings.Contains(body, "Check incomplete") {
			t.Errorf("section is not a plain advisory list:\n%s", body)
		}
	}
}

// TestSharedTreeSectionNoSection checks that nothing is added when the branch
// adds no remove line or the tree has no caller.
//
// ork:passes-on-base
func TestSharedTreeSectionNoSection(t *testing.T) {
	for _, tc := range []struct {
		name  string
		diff  string
		files map[string]string
	}{
		{"no added remove line", sharedTreeAddDiff("internal/x/x.go", "\tx := filledTree(a, b)"), map[string]string{"internal/daemon/runs.go": sharedTreeDaemon}},
		{"remove line only in a test file", sharedTreeAddDiff("internal/x/x_test.go", sharedTreeRemoveLine), map[string]string{"internal/daemon/runs.go": sharedTreeDaemon, "internal/x/x.go": "package x\n"}},
		{"remove line in a non-Go file", sharedTreeAddDiff("docs/x.md", sharedTreeRemoveLine), map[string]string{"internal/daemon/runs.go": sharedTreeDaemon, "internal/x/x.go": "package x\n"}},
		{"no filledTree call", sharedTreeAddDiff("internal/x/x.go", sharedTreeRemoveLine), map[string]string{"internal/daemon/runs.go": "package daemon\n\nfunc filledTree(proj, item string) string { return proj + item }\n"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := sharedTreeHarness(t, tc.diff, 0, tc.files)
			requireState(t, h.start(), runrec.StateAwaitingApproval)
			if body, found := sharedTreeBody(staleDocsRequest(t, h, RoleReviewer).Brief); found {
				t.Errorf("reviewer brief holds the section:\n%s", body)
			}
		})
	}
}

func TestSharedTreeSectionLimit(t *testing.T) {
	var src strings.Builder
	src.WriteString("package daemon\n\nfunc plan() {\n")
	for i := 0; i < baseOverlayLimit+3; i++ {
		src.WriteString("\t_ = filledTree(a, b)\n")
	}
	src.WriteString("}\n")
	h := sharedTreeHarness(t, sharedTreeAddDiff("internal/x/x.go", sharedTreeRemoveLine), 0, map[string]string{"internal/daemon/runs.go": src.String()})
	requireState(t, h.start(), runrec.StateAwaitingApproval)
	body, found := sharedTreeBody(staleDocsRequest(t, h, RoleReviewer).Brief)
	if !found {
		t.Fatal("reviewer brief lacks the section")
	}
	if n := strings.Count(body, "\n- `"); n != baseOverlayLimit {
		t.Errorf("section lists %d callers, want %d:\n%s", n, baseOverlayLimit, body)
	}
	if !strings.Contains(body, "3 more callers were left out") {
		t.Errorf("section does not count the callers left out:\n%s", body)
	}
}

func TestSharedTreeSectionAdvisory(t *testing.T) {
	h := sharedTreeHarness(t, "", 1, map[string]string{"internal/daemon/runs.go": sharedTreeDaemon})
	rec := requireState(t, h.start(), runrec.StateAwaitingApproval)
	if rec.Pending != nil {
		t.Errorf("the run paused: %+v", rec.Pending)
	}
	body, found := sharedTreeBody(staleDocsRequest(t, h, RoleReviewer).Brief)
	if !found || !strings.Contains(body, "Check incomplete: the branch diff could not be read; trace it yourself.") {
		t.Errorf("section does not report an incomplete check (found %v):\n%s", found, body)
	}
}
