// SPDX-License-Identifier: GPL-3.0-or-later

package engine

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/squalor-xyz/ork/internal/clitest"
)

func TestNewOccurrenceFindings(t *testing.T) {
	const phrase = "docs/dashboard.md"
	long := phrase + " " + strings.Repeat("x", 200)
	cases := []struct {
		name string
		diff []string
		want []string
	}{
		{
			name: "an added line of a hunk, counted from the hunk header",
			diff: []string{"commit abc1234 S1: add", "diff --git a/docs/x.md b/docs/x.md", "--- a/docs/x.md", "+++ b/docs/x.md",
				"@@ -1,0 +2,3 @@", "+one", "+two docs/dashboard.md", "+three"},
			want: []string{"abc1234 docs/x.md:3: two docs/dashboard.md"},
		},
		{
			name: "matching ignores case",
			diff: []string{"commit abc1234 S1: add", "diff --git a/docs/x.md b/docs/x.md", "--- a/docs/x.md", "+++ b/docs/x.md",
				"@@ -4,0 +5 @@", "+See DOCS/Dashboard.MD"},
			want: []string{"abc1234 docs/x.md:5: See DOCS/Dashboard.MD"},
		},
		{
			name: "one occurrence becomes two",
			diff: []string{"commit abc1234 S1: rewrite", "diff --git a/docs/x.md b/docs/x.md", "--- a/docs/x.md", "+++ b/docs/x.md",
				"@@ -7 +7,2 @@", "-Read docs/dashboard.md.", "+Read docs/dashboard.md, then docs/dashboard.md."},
			want: []string{"abc1234 docs/x.md:7: Read docs/dashboard.md, then docs/dashboard.md."},
		},
		{
			name: "the same number of occurrences",
			diff: []string{"commit abc1234 S1: rewrite", "diff --git a/docs/x.md b/docs/x.md", "--- a/docs/x.md", "+++ b/docs/x.md",
				"@@ -7 +7 @@", "-Read docs/dashboard.md.", "+Read docs/dashboard.md today."},
		},
		{
			name: "the role matrix file is listed",
			diff: []string{"commit abc1234 S1: add", "diff --git a/.slicer/relay-roles.json b/.slicer/relay-roles.json",
				"--- a/.slicer/relay-roles.json", "+++ b/.slicer/relay-roles.json", "@@ -2 +2 @@", "+\"docs/dashboard.md\""},
			want: []string{"abc1234 .slicer/relay-roles.json:2: \"docs/dashboard.md\""},
		},
		{
			name: "other tracking, decision, changelog and worktree files are not listed",
			diff: []string{"commit abc1234 S1: add",
				"diff --git a/.slicer/index.json b/.slicer/index.json", "--- a/.slicer/index.json", "+++ b/.slicer/index.json", "@@ -0,0 +1 @@", "+docs/dashboard.md",
				"diff --git a/decisions/d.md b/decisions/d.md", "--- a/decisions/d.md", "+++ b/decisions/d.md", "@@ -0,0 +1 @@", "+docs/dashboard.md",
				"diff --git a/landed-changed/S1.md b/landed-changed/S1.md", "--- a/landed-changed/S1.md", "+++ b/landed-changed/S1.md", "@@ -0,0 +1 @@", "+docs/dashboard.md",
				"diff --git a/.worktrees/S2/x.md b/.worktrees/S2/x.md", "--- a/.worktrees/S2/x.md", "+++ b/.worktrees/S2/x.md", "@@ -0,0 +1 @@", "+docs/dashboard.md"},
		},
		{
			name: "a rename with no hunk and a deleted file give nothing",
			diff: []string{"commit abc1234 S1: move", "diff --git a/docs/old.md b/docs/new.md", "similarity index 100%",
				"rename from docs/old.md", "rename to docs/new.md",
				"diff --git a/docs/gone.md b/docs/gone.md", "deleted file mode 100644", "--- a/docs/gone.md", "+++ /dev/null",
				"@@ -1 +0,0 @@", "-docs/dashboard.md"},
		},
		{
			name: "a long line is cut at 160 characters",
			diff: []string{"commit abc1234 S1: add", "diff --git a/docs/x.md b/docs/x.md", "--- a/docs/x.md", "+++ b/docs/x.md",
				"@@ -1 +1 @@", "-x", "+" + long},
			want: []string{"abc1234 docs/x.md:1: " + long[:160]},
		},
		{
			name: "a content line that starts with +++ is not a header",
			diff: []string{"commit abc1234 S1: add", "diff --git a/docs/x.md b/docs/x.md", "--- a/docs/x.md", "+++ b/docs/x.md",
				"@@ -1 +1 @@", "--- old", "+++ docs/dashboard.md"},
			want: []string{"abc1234 docs/x.md:1: ++ docs/dashboard.md"},
		},
		{
			name: "each finding has its own commit and file",
			diff: []string{"commit abc1234 S1: add", "diff --git a/docs/x.md b/docs/x.md", "--- a/docs/x.md", "+++ b/docs/x.md",
				"@@ -0,0 +1 @@", "+docs/dashboard.md",
				"commit def5678 S2: add", "diff --git a/docs/y.md b/docs/y.md", "--- a/docs/y.md", "+++ b/docs/y.md",
				"@@ -0,0 +3 @@", "+docs/dashboard.md"},
			want: []string{"abc1234 docs/x.md:1: docs/dashboard.md", "def5678 docs/y.md:3: docs/dashboard.md"},
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := newOccurrenceFindings(strings.Join(c.diff, "\n")+"\n", []string{phrase})
			if !reflect.DeepEqual(got, c.want) {
				t.Fatalf("got %q\nwant %q", got, c.want)
			}
		})
	}
}

// rewriteSpecCheckBrief runs a spec check of S10 and S11, where S10's Files
// section names internal/x.go and internal/y.go (both in the project) and its
// Implement is implement. The first git log call prints gitLog, and git show
// answers show. It returns the brief and the fake's git show calls.
func rewriteSpecCheckBrief(t *testing.T, implement, gitLog string, show clitest.Reply) (string, []clitest.Call) {
	t.Helper()
	const wrote = `[{"when":"2026-11-26T02:00:00Z"}]`
	h := newHarness(t, func(o *harnessOpts) {
		o.routesFor = func(P, W string) []clitest.Route {
			if err := os.MkdirAll(filepath.Join(P, "internal"), 0o755); err != nil {
				t.Fatal(err)
			}
			for _, name := range []string{"x.go", "y.go"} {
				if err := os.WriteFile(filepath.Join(P, "internal", name), []byte("package x\n"), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			return []clitest.Route{
				{Tool: "git", Args: []string{"-C", P, "rev-parse", "HEAD"}, Stdout: "abc"},
				{Tool: "git", Args: []string{"-C", P, "rev-parse", "--show-prefix"}},
				{Tool: "git", Args: []string{"-C", P, "status", "--porcelain"}, Prefix: true},
				{Tool: "git", Args: []string{"-C", P, "log"}, Prefix: true, Stdout: gitLog},
				{Tool: "git", Args: []string{"-C", P, "show"}, Prefix: true, Stdout: show.Stdout, Stderr: show.Stderr, Exit: show.Exit},
				{Tool: "slicer", Args: []string{"log"}, Prefix: true, Stdout: wrote},
				{Tool: "slicer", Args: []string{"show", "S10"}, Prefix: true, Stdout: sectionsSliceJSON(t, "S10",
					[2]string{"Files", "- `internal/x.go`\n- `internal/y.go`"},
					[2]string{"Implement", implement})},
				{Tool: "slicer", Args: []string{"show", "S11"}, Prefix: true, Stdout: specSliceJSON("S11", "eleven")},
			}
		}
	})
	var brief string
	h.runner.script = func(req Request, _ int) (Result, error) {
		brief = req.Brief
		return Result{Exit: ExitOK, Report: specReport}, nil
	}
	if _, err := RunSpecCheck(context.Background(), h.deps, specConfig(h, t)); err != nil {
		t.Fatal(err)
	}
	var shows []clitest.Call
	for _, c := range h.fake.CallsTo("git") {
		if slices.Contains(c.Args, "show") {
			shows = append(shows, c)
		}
	}
	return brief, shows
}

func TestSpecCheckBriefListsNewOccurrences(t *testing.T) {
	const implement = "1. Rename the path.\n\nRemoved phrases: \"docs/dashboard.md\""
	const gitLog = "commit abc1234 S881: add a field\ninternal/x.go\n"
	// The commit adds the phrase to a doc and to the role matrix file.
	const found = "commit abc1234 S881: add a field\n" +
		"diff --git a/docs/design.md b/docs/design.md\n--- a/docs/design.md\n+++ b/docs/design.md\n@@ -3 +3 @@\n-x\n+docs/dashboard.md\n" +
		"diff --git a/.slicer/relay-roles.json b/.slicer/relay-roles.json\n--- a/.slicer/relay-roles.json\n+++ b/.slicer/relay-roles.json\n@@ -1 +1 @@\n+{\"doc\": \"docs/dashboard.md\"}\n"
	section := func(t *testing.T, brief string) string {
		t.Helper()
		_, body, found := strings.Cut(brief, "\n## New occurrences of rewritten strings\n")
		if !found {
			t.Fatalf("no New occurrences of rewritten strings section:\n%s", brief)
		}
		body, _, _ = strings.Cut(body, "\n## ")
		return body
	}
	t.Run("lists the commit, file and line", func(t *testing.T) {
		brief, _ := rewriteSpecCheckBrief(t, implement, gitLog, clitest.Reply{Stdout: found})
		body := section(t, brief)
		for _, want := range []string{
			"- S10: abc1234 docs/design.md:3: docs/dashboard.md",
			"- S10: abc1234 .slicer/relay-roles.json:1: {\"doc\": \"docs/dashboard.md\"}",
		} {
			if !strings.Contains(body, want) {
				t.Errorf("missing %q in:\n%s", want, body)
			}
		}
	})
	t.Run("each commit once, past the newest five", func(t *testing.T) {
		var log strings.Builder
		var hashes []string
		for i := 1; i <= 7; i++ {
			hash := fmt.Sprintf("a%07d", i)
			hashes = append(hashes, hash)
			// Both paths name every commit, so each hash is found twice.
			fmt.Fprintf(&log, "commit %s S%d: change\ninternal/x.go\ninternal/y.go\n", hash, i)
		}
		_, shows := rewriteSpecCheckBrief(t, implement, log.String(), clitest.Reply{})
		if len(shows) != 1 {
			t.Fatalf("git show calls: %q", shows)
		}
		for _, hash := range hashes {
			n := 0
			for _, arg := range shows[0].Args {
				if arg == hash {
					n++
				}
			}
			if n != 1 {
				t.Errorf("git show gets %s %d times, want once: %q", hash, n, shows[0].Args)
			}
		}
	})
	t.Run("more than forty findings end in a count line", func(t *testing.T) {
		var diff strings.Builder
		diff.WriteString("commit abc1234 S881: add a field\ndiff --git a/docs/design.md b/docs/design.md\n--- a/docs/design.md\n+++ b/docs/design.md\n@@ -0,0 +1,41 @@\n")
		for i := 0; i < 41; i++ {
			diff.WriteString("+docs/dashboard.md\n")
		}
		brief, _ := rewriteSpecCheckBrief(t, implement, gitLog, clitest.Reply{Stdout: diff.String()})
		body := section(t, brief)
		if n := strings.Count(body, "- S10: abc1234 docs/design.md:"); n != 40 {
			t.Errorf("listed %d findings, want 40:\n%s", n, body)
		}
		if !strings.Contains(body, "- S10: 1 more not listed") {
			t.Errorf("missing count line:\n%s", body)
		}
	})
}

// ork:passes-on-base
// These guards assert that the new section stays out: a slice without a
// Removed phrases line, and a failed git show. Base never adds the section.
func TestSpecCheckBriefNewOccurrenceGuards(t *testing.T) {
	const gitLog = "commit abc1234 S881: add a field\ninternal/x.go\n"
	const found = "commit abc1234 S881: add a field\n" +
		"diff --git a/docs/design.md b/docs/design.md\n--- a/docs/design.md\n+++ b/docs/design.md\n@@ -3 +3 @@\n-x\n+docs/dashboard.md\n"
	t.Run("no Removed phrases line gets no section and no git show", func(t *testing.T) {
		brief, shows := rewriteSpecCheckBrief(t, "1. Add a field.", gitLog, clitest.Reply{Stdout: found})
		if strings.Contains(brief, "New occurrences of rewritten strings") {
			t.Error("a slice without a Removed phrases line got the section")
		}
		if len(shows) != 0 {
			t.Errorf("git show calls without a Removed phrases line: %q", shows)
		}
	})
	t.Run("a failed git show leaves the section out", func(t *testing.T) {
		const implement = "1. Rename the path.\n\nRemoved phrases: \"docs/dashboard.md\""
		brief, _ := rewriteSpecCheckBrief(t, implement, gitLog, clitest.Reply{Stderr: "fatal: bad object", Exit: 128})
		if strings.Contains(brief, "New occurrences of rewritten strings") {
			t.Error("a failed git show got the section")
		}
		if !strings.Contains(brief, "Files changed after the spec") {
			t.Error("the Files changed after the spec section is missing")
		}
	})
}
