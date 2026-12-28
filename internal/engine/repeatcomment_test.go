// SPDX-License-Identifier: GPL-3.0-or-later

package engine

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"testing"

	"github.com/squalor-xyz/ork/internal/clitest"
	"github.com/squalor-xyz/ork/internal/runrec"
)

const (
	repeatedCommentSentence = "Each line names a comment block that stands both directly above and directly below one added line. Check that one copy was not left by mistake."
	repeatedCommentAdvisory = "This check is advisory and does not block the run."
)

func TestRepeatedCommentBlocks(t *testing.T) {
	cases := []struct {
		name, path, src string
		added           []int
		want            []string
	}{
		{"go three-line block", "a.go", "package a\n// step one\n// step two\n// step three\nf()\n// step one\n// step two\n// step three\ng()\n", []int{5},
			[]string{"a.go:2-4 and a.go:6-8 repeat one comment block around added line 5"}},
		{"one-line block", "a.go", "// note\nf()\n// note\n", []int{2}, []string{"a.go:1-1 and a.go:3-3 repeat one comment block around added line 2"}},
		{"indentation only", "a.go", "\t// note\n\tf()\n    // note\n", []int{2}, []string{"a.go:1-1 and a.go:3-3 repeat one comment block around added line 2"}},
		{"cs", "a.cs", "// note\nx();\n// note\n", []int{2}, []string{"a.cs:1-1 and a.cs:3-3 repeat one comment block around added line 2"}},
		{"js", "a.js", "// note\nx();\n// note\n", []int{2}, []string{"a.js:1-1 and a.js:3-3 repeat one comment block around added line 2"}},
		{"ts", "a.ts", "// note\nx();\n// note\n", []int{2}, []string{"a.ts:1-1 and a.ts:3-3 repeat one comment block around added line 2"}},
		{"py", "a.py", "# note\nx = 1\n# note\n", []int{2}, []string{"a.py:1-1 and a.py:3-3 repeat one comment block around added line 2"}},
		{"sh", "a.sh", "# note\nx=1\n# note\n", []int{2}, []string{"a.sh:1-1 and a.sh:3-3 repeat one comment block around added line 2"}},
		{"added comment line", "a.go", "// a\n// a\n// a\n", []int{2}, nil},
		{"line between not added", "a.go", "// note\nf()\n// note\n", nil, nil},
		{"two code lines between", "a.go", "// a\n// b\n// c\nx()\ny()\n// a\n// b\n// c\n", []int{4}, nil},
		{"blocks differ", "a.go", "// a\n// b\nf()\n// a\n// c\n", []int{3}, nil},
		{"extra comment line", "a.go", "// a\n// b\nf()\n// a\n// b\n// c\n", []int{3}, nil},
		{"no comment above", "a.go", "x()\nf()\n// a\n", []int{2}, nil},
		{"no comment below", "a.go", "// a\nf()\nx()\n", []int{2}, nil},
		{"hash lines in go", "a.go", "# note\nf()\n# note\n", []int{2}, nil},
		{"slash lines in py", "a.py", "// note\nx = 1\n// note\n", []int{2}, nil},
		{"markdown", "README.md", "# note\nx\n# note\n", []int{2}, nil},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			added := map[int]bool{}
			for _, n := range tc.added {
				added[n] = true
			}
			if got := repeatedCommentBlocks(tc.path, tc.src, added); !reflect.DeepEqual(got, tc.want) {
				t.Errorf("got %q, want %q", got, tc.want)
			}
		})
	}
}

// repeatedCommentDiff returns a zero-context diff that adds every line of src to path.
func repeatedCommentDiff(path, src string) string {
	lines := strings.Split(strings.TrimSuffix(src, "\n"), "\n")
	var b strings.Builder
	fmt.Fprintf(&b, "diff --git a/%s b/%s\n--- /dev/null\n+++ b/%s\n@@ -0,0 +1,%d @@\n", path, path, path, len(lines))
	for _, l := range lines {
		b.WriteString("+" + l + "\n")
	}
	return b.String()
}

// repeatedCommentSectionRun runs repeatedCommentSection in a worktree that holds
// files. The branch diff, whatever its base, is answered by diff.
func repeatedCommentSectionRun(t *testing.T, diff clitest.Route, files map[string]string, change branchChangeResult) *BriefSection {
	t.Helper()
	h := newHarness(t, func(o *harnessOpts) {
		o.routesFor = func(P, W string) []clitest.Route {
			diff.Tool = "git"
			diff.Args = []string{"-C", W, "diff", "--no-color", "--no-ext-diff", "--no-renames", "--unified=0", clitest.AnyArg}
			return []clitest.Route{diff}
		}
	})
	ucsWrite(t, h, files)
	e := &Engine{d: h.deps, proj: h.proj}
	return e.repeatedCommentSection(context.Background(), runrec.Record{Worktree: h.W}, change)
}

func TestRepeatedCommentReviewerAndGateBriefs(t *testing.T) {
	const diff = "diff --git a/internal/x/x.go b/internal/x/x.go\n--- a/internal/x/x.go\n+++ b/internal/x/x.go\n@@ -5,0 +6 @@\n+func f() {}\n"
	h := timedEventsHarness(t, timedReport(), clitest.Route{Stdout: diff})
	ucsWrite(t, h, map[string]string{
		"internal/x/x.go":      "package x\n\n// step one\n// step two\n// step three\nfunc f() {}\n// step one\n// step two\n// step three\nfunc g() {}\n",
		"internal/x/x_test.go": "package x\n\n// check one\n// check two\nfunc t() {}\n// check one\n// check two\n",
	})
	requireState(t, h.start(), runrec.StateAwaitingApproval)
	const body = "internal/x/x.go:3-5 and internal/x/x.go:7-9 repeat one comment block around added line 6\n" +
		"internal/x/x_test.go:3-4 and internal/x/x_test.go:6-7 repeat one comment block around added line 5\n\n" +
		repeatedCommentSentence + "\n\n" + repeatedCommentAdvisory
	seen := map[string]bool{}
	for _, req := range h.runner.requests() {
		switch req.Role {
		case RoleReviewer, RoleGate:
			seen[string(req.Role)] = true
			if !strings.Contains(req.Brief, "## Repeated comment blocks\n\n"+body) {
				t.Errorf("%s brief lacks repeated comment findings", req.Role)
			}
		case RoleImplementer:
			if strings.Contains(req.Brief, "## Repeated comment blocks") {
				t.Error("implementer brief holds the repeated comment section")
			}
		}
	}
	if !seen[string(RoleReviewer)] || !seen[string(RoleGate)] {
		t.Errorf("missing reviewer or gate: %v", seen)
	}
}

func TestRepeatedCommentSectionIncomplete(t *testing.T) {
	got := repeatedCommentSectionRun(t, clitest.Route{}, nil, branchChangeResult{MergeBase: "base", Err: errors.New("read")})
	want := &BriefSection{Title: "Repeated comment blocks", Body: "Check incomplete: the branch diff against the base could not be read.\n\n" + repeatedCommentAdvisory}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("unreadable section = %#v, want %#v", got, want)
	}
	if got := repeatedCommentSectionRun(t, clitest.Route{}, nil, branchChangeResult{MergeBase: "base"}); got != nil {
		t.Errorf("clean section = %#v, want nil", got)
	}
}

func TestRepeatedCommentSectionCases(t *testing.T) {
	const block = "package x\n// a\n// b\nf()\n// a\n// b\n"
	const incomplete = "Check incomplete: the branch diff against the base could not be read.\n\n" + repeatedCommentAdvisory
	cases := []struct {
		name   string
		diff   clitest.Route
		files  map[string]string
		change branchChangeResult
		want   string // the section body; "" means no section
	}{
		{"skipped paths", clitest.Route{Stdout: repeatedCommentDiff(".slicer/a.go", block) + repeatedCommentDiff("decisions/a.go", block) + repeatedCommentDiff("landed-changed/a.go", block)},
			map[string]string{".slicer/a.go": block, "decisions/a.go": block, "landed-changed/a.go": block},
			branchChangeResult{MergeBase: "base"}, ""},
		{"missing file", clitest.Route{Stdout: repeatedCommentDiff("internal/x/gone.go", block)}, nil, branchChangeResult{MergeBase: "base"}, ""},
		{"path outside the worktree", clitest.Route{}, nil, branchChangeResult{MergeBase: "base", Paths: []string{"../outside.go"}},
			"Check incomplete for ../outside.go: the file could not be read.\n\n" + repeatedCommentAdvisory},
		{"unreadable file", clitest.Route{Stdout: repeatedCommentDiff("internal/x/a.go/b.go", block)}, map[string]string{"internal/x/a.go": "x"},
			branchChangeResult{MergeBase: "base"}, "Check incomplete for internal/x/a.go/b.go: the file could not be read.\n\n" + repeatedCommentAdvisory},
		{"failed diff read", clitest.Route{Exit: 1}, nil, branchChangeResult{MergeBase: "base"}, incomplete},
		{"missing merge base", clitest.Route{Stdout: repeatedCommentDiff("internal/x/x.go", block)}, map[string]string{"internal/x/x.go": block}, branchChangeResult{}, incomplete},
		{"sorted by path", clitest.Route{Stdout: repeatedCommentDiff("internal/x/z.go", block)}, map[string]string{"internal/x/z.go": block, "internal/x/a.go": block},
			branchChangeResult{MergeBase: "base", Paths: []string{"internal/x/a.go", "internal/x/z.go"}},
			"internal/x/a.go:2-3 and internal/x/a.go:5-6 repeat one comment block around added line 4\n" +
				"internal/x/z.go:2-3 and internal/x/z.go:5-6 repeat one comment block around added line 4\n\n" +
				repeatedCommentSentence + "\n\n" + repeatedCommentAdvisory},
		{"deleted file", clitest.Route{Stdout: "diff --git a/internal/x/old.go b/internal/x/old.go\n--- a/internal/x/old.go\n+++ /dev/null\n@@ -1,3 +0,0 @@\n-a\n-b\n-c\n"},
			nil, branchChangeResult{MergeBase: "base", Paths: []string{"internal/x/old.go"}}, ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := repeatedCommentSectionRun(t, tc.diff, tc.files, tc.change)
			if tc.want == "" {
				if got != nil {
					t.Errorf("section = %#v, want nil", got)
				}
				return
			}
			if got == nil || got.Title != "Repeated comment blocks" || got.Body != tc.want {
				t.Errorf("section = %#v, want body %q", got, tc.want)
			}
		})
	}
}

// TestRepeatedCommentSectionLimit: the section lists 20 findings and counts the rest.
func TestRepeatedCommentSectionLimit(t *testing.T) {
	src := strings.Repeat("// a\nf()\n", 21) + "// a\n"
	got := repeatedCommentSectionRun(t, clitest.Route{Stdout: repeatedCommentDiff("internal/x/x.go", src)},
		map[string]string{"internal/x/x.go": src}, branchChangeResult{MergeBase: "base", Paths: []string{"internal/x/x.go"}})
	var want []string
	for i := range 20 {
		n := 2 + 2*i
		want = append(want, fmt.Sprintf("internal/x/x.go:%d-%d and internal/x/x.go:%d-%d repeat one comment block around added line %d", n-1, n-1, n+1, n+1, n))
	}
	body := strings.Join(want, "\n") + "\n1 more not listed.\n\n" + repeatedCommentSentence + "\n\n" + repeatedCommentAdvisory
	if got == nil || got.Body != body {
		t.Errorf("section = %#v, want body %q", got, body)
	}
}
