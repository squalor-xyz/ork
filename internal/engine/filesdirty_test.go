// SPDX-License-Identifier: GPL-3.0-or-later

package engine

import (
	"reflect"
	"strings"
	"testing"

	"github.com/squalor-xyz/ork/internal/clitest"
	"github.com/squalor-xyz/ork/internal/runrec"
)

func TestUncommittedPathsFromStatus(t *testing.T) {
	got := uncommittedPaths(" M internal/a.go\n?? new.go\nR  old.go -> internal/b.go\n")
	want := []string{"internal/a.go", "new.go", "internal/b.go"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("uncommittedPaths = %q, want %q", got, want)
	}
	if got := uncommittedPaths(""); got != nil {
		t.Fatalf("uncommittedPaths(\"\") = %q, want nil", got)
	}
}

// filesResolutionSection returns the body of the brief's ## Files resolution
// section, up to the next ## heading.
func filesResolutionSection(t *testing.T, brief string) string {
	t.Helper()
	body, ok := section(brief, "## Files resolution")
	if !ok {
		t.Fatalf("brief has no Files resolution section:\n%s", brief)
	}
	return body
}

// TestImplementerRoundNamesUncommittedFilesPaths covers runRound's wiring
// (S1031): the implementer's brief names a Files path that git status lists,
// and a failed git status leaves the paragraph out without pausing the run.
func TestImplementerRoundNamesUncommittedFilesPaths(t *testing.T) {
	for name, first := range map[string]clitest.Reply{
		"dirty":  {Stdout: " M internal/x.go\n"},
		"failed": {Exit: 128, Stderr: "fatal: not a git repository\n"},
	} {
		t.Run(name, func(t *testing.T) {
			h := newHarness(t, func(o *harnessOpts) {
				o.routesFor = func(P, W string) []clitest.Route {
					return []clitest.Route{
						{Tool: "git", Args: []string{"-C", W, "status", "--porcelain"}, Seq: []clitest.Reply{first, {}}},
						{Tool: "slicer", Args: []string{"show", item, "--json", "--lean", "--root", W}, Stdout: sectionsSliceJSON(t, item, [2]string{"Files", "- `internal/x.go:1-3`"})},
					}
				}
			})
			requireState(t, h.start(), runrec.StateAwaitingApproval)
			var brief string
			for _, req := range h.runner.requests() {
				if req.Role == RoleImplementer {
					brief = req.Brief
					break
				}
			}
			sec := filesResolutionSection(t, brief)
			has := strings.Contains(sec, "Uncommitted changes: `internal/x.go` have edits")
			if want := name == "dirty"; has != want {
				t.Errorf("Uncommitted changes paragraph present = %v, want %v:\n%s", has, want, sec)
			}
		})
	}
}

// TestResumedImplementerReusesTheRoundStatusForUncommittedPaths covers the
// in.Tree branch of runRound's wiring (S1031): a resumed implementer reads its
// dirty paths from the status it already read, with no second git call.
func TestResumedImplementerReusesTheRoundStatusForUncommittedPaths(t *testing.T) {
	const dirty = " M internal/x.go\n"
	h := newHarness(t, func(o *harnessOpts) {
		o.routesFor = func(P, W string) []clitest.Route {
			// Call 0: implementer-1; 1 and 2: reviewer-1; 3: implementer-2
			// (resumed, in.Tree); 4 and 5: gate-2.
			return []clitest.Route{
				{Tool: "git", Args: []string{"-C", W, "status", "--porcelain"}, Seq: []clitest.Reply{{}, {}, {}, {Stdout: dirty}}},
				{Tool: "slicer", Args: []string{"show", item, "--json", "--lean", "--root", W}, Stdout: sectionsSliceJSON(t, item, [2]string{"Files", "- `internal/x.go:1-3`"})},
			}
		}
	})
	h.runner.script = func(req Request, n int) (Result, error) {
		if req.Role == RoleReviewer {
			return Result{Exit: ExitOK, Session: "sess-reviewer", Report: findingsReview("1. x.go:2 drops the error.")}, nil
		}
		return Result{}, nil
	}
	requireState(t, h.start(), runrec.StateAwaitingApproval)
	reqs := h.runner.requests()
	if got, want := h.runner.roles(), []string{"implementer-1", "reviewer-1", "implementer-2", "gate-2"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("role rounds %v, want %v", got, want)
	}
	const para = "Uncommitted changes: `internal/x.go` have edits"
	if strings.Contains(reqs[0].Brief, para) {
		t.Errorf("implementer-1 on a clean tree names an uncommitted path")
	}
	if fix := reqs[2]; fix.Resume != "sess-implementer" || !strings.Contains(filesResolutionSection(t, fix.Brief), para) {
		t.Errorf("resumed implementer-2 (resume %q) lacks the paragraph:\n%s", fix.Resume, filesResolutionSection(t, fix.Brief))
	}
	if n := len(h.calls("git", "-C", h.W, "status", "--porcelain")); n != 6 {
		t.Errorf("status calls = %d, want 6: the resumed round reuses its one call", n)
	}
}

func TestFilesLineCountNote(t *testing.T) {
	if got := filesLineCountNote("- `internal/a.go:1-3`\n- `docs/b.md`"); got != "" {
		t.Errorf("Go and Markdown paths gave a note: %q", got)
	}
	got := filesLineCountNote("- `src/a.py:10-20`\n- `src/a.py`\n- `docs/x.md`\n- `web/b.js`")
	if !strings.HasPrefix(got, "Line counts only: `src/a.py`, `web/b.js` are not Go or Markdown, so Files resolution gives no symbol ranges for them.") {
		t.Errorf("note = %q", got)
	}
	if n := strings.Count(got, "`src/a.py`"); n != 1 {
		t.Errorf("src/a.py named %d times, want 1: %q", n, got)
	}
	if strings.Contains(got, "docs/x.md") {
		t.Errorf("note names docs/x.md: %q", got)
	}
	if !strings.Contains(got, "ork api outline PATH --match NAME") || !strings.Contains(got, "rg -n NAME PATH") {
		t.Errorf("note lacks the re-find commands: %q", got)
	}

	in := baseBrief()
	in.SliceJSON = sectionsSliceJSON(t, "S04", [2]string{"Files", "- `src/slicer/check.py:127`"})
	brief, err := BuildBrief(in)
	if err != nil {
		t.Fatal(err)
	}
	if sec := filesResolutionSection(t, brief); !strings.Contains(sec, "\nLine counts only: `src/slicer/check.py`") {
		t.Errorf("Files resolution lacks the line counts note:\n%s", sec)
	}
	in.SliceJSON = sectionsSliceJSON(t, "S04", [2]string{"Files", "- `internal/a.go:1-3`\n- `docs/b.md`"})
	brief, err = BuildBrief(in)
	if err != nil {
		t.Fatal(err)
	}
	if sec := filesResolutionSection(t, brief); strings.Contains(sec, "Line counts only:") {
		t.Errorf("Go and Markdown Files resolution holds the note:\n%s", sec)
	}
}

func TestBriefFilesResolutionNamesUncommittedPaths(t *testing.T) {
	in := baseBrief()
	in.SliceJSON = sectionsSliceJSON(t, "S04", [2]string{"Files", "- `internal/a.go:1-3`\n- `docs/b.md`"})

	in.DirtyPaths = []string{"internal/a.go", "c.go"}
	brief, err := BuildBrief(in)
	if err != nil {
		t.Fatal(err)
	}
	sec := filesResolutionSection(t, brief)
	i := strings.Index(sec, "\nUncommitted changes: ")
	if i < 0 {
		t.Fatalf("Files resolution has no Uncommitted changes paragraph:\n%s", sec)
	}
	para, _, _ := strings.Cut(sec[i+1:], "\n")
	if !strings.Contains(para, "`internal/a.go`") {
		t.Errorf("paragraph does not name `internal/a.go`:\n%s", para)
	}
	if strings.Contains(para, "c.go") {
		t.Errorf("paragraph names c.go, which is not in Files:\n%s", para)
	}
	if !strings.Contains(para, "the changed files") {
		t.Errorf("paragraph does not say the ranges are read from the changed files:\n%s", para)
	}

	clean := in
	clean.DirtyPaths = nil
	brief, err = BuildBrief(clean)
	if err != nil {
		t.Fatal(err)
	}
	if sec := filesResolutionSection(t, brief); strings.Contains(sec, "Uncommitted changes:") {
		t.Errorf("clean worktree Files resolution holds Uncommitted changes:\n%s", sec)
	}

	rev := in
	rev.Role = RoleReviewer
	brief, err = BuildBrief(rev)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(brief, "Uncommitted changes:") {
		t.Errorf("reviewer brief holds Uncommitted changes:\n%s", brief)
	}
}
