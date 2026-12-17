// SPDX-License-Identifier: GPL-3.0-or-later

package engine

import (
	"context"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/squalor-xyz/ork/internal/clitest"
)

// callCountFixture holds the counting forms that TestCallCountFindings reads.
// The expected findings cite its line numbers.
const callCountFixture = `package p

func TestCounts(t *testing.T) {
	_ = len(h.calls("git", "-C", "W", "symbolic-ref"))
	if got := h.calls("git", "-C", h.P, "symbolic-ref", "HEAD"); len(got) != 1 {
	}
	for _, args := range [][]string{{"-C", h.P, "symbolic-ref", "HEAD"}, {"-C", h.P, "merge-base", "main", "HEAD"}, {"-C", h.P, "symbolic-ref", "HEAD"}} {
		_ = len(h.calls("git", args...))
	}
	_ = len(h.calls("git", "-C", h.P, "log"))
	_ = len(h.calls("slicer", "merge-base"))
	_ = len(calls("git", "merge-base"))
	for _, out := range h.calls("git", "merge-base") {
		_ = out
	}
	for _, args := range [][]string{{"-C", h.P, "log"}} {
		_ = len(h.calls("git", args...))
	}
	for _, args := range [][]string{{"merge-base"}} {
		for _, args := range h.rows() {
			_ = len(h.calls("git", args...))
		}
	}
}
`

// callCountBroken has a counting call before a syntax error, so a parser that
// keeps the partial tree would still see the call.
const callCountBroken = `package p

func TestBroken(t *testing.T) {
	_ = len(h.calls("git", "symbolic-ref"))
}

func broken(
`

const callCountSpecFixture = `package p

func TestMerge(t *testing.T) {
	_ = len(h.calls("git", "merge-base", "BASE", "HEAD"))
}
`

const callCountAdvice = "These tests count the calls to a git command that the slice's Implement names, so a slice that adds a call to that command changes the count and can turn the tests red. For each line above where the slice adds such a call, write a Finding: line after the slice's Ready: add the test file to Files and say in Implement how its expected count changes. This list is advisory."

func writeCallCountFixture(t *testing.T, root, test string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Join(root, "p"), 0o755); err != nil {
		t.Fatal(err)
	}
	for path, body := range map[string]string{"a.go": "package p\n", "a_test.go": test} {
		if err := os.WriteFile(filepath.Join(root, "p", path), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

func TestCallCountFindings(t *testing.T) {
	root := t.TempDir()
	writeCallCountFixture(t, root, callCountFixture)
	const tail = ", which Implement names, so one more call to that command changes the count the test expects."
	symbolic4 := "- `p/a_test.go:4` (`TestCounts`) counts calls to `git symbolic-ref`" + tail
	symbolic5 := "- `p/a_test.go:5` (`TestCounts`) counts calls to `git symbolic-ref`" + tail
	both8 := "- `p/a_test.go:8` (`TestCounts`) counts calls to `git symbolic-ref`, `git merge-base`" + tail
	symbolic8 := "- `p/a_test.go:8` (`TestCounts`) counts calls to `git symbolic-ref`" + tail
	merge12 := "- `p/a_test.go:12` (`TestCounts`) counts calls to `git merge-base`" + tail
	all := []string{symbolic4, symbolic5, both8, merge12}
	cases := []struct {
		name, files, implement string
		want                   []string
	}{
		{"git span", "- `p/a.go`", "Run `git -C W symbolic-ref HEAD` and `git -C W merge-base main HEAD`.", all},
		{"bare span", "- `p/a.go`", "Run `symbolic-ref HEAD` and `merge-base BASE HEAD`.", all},
		{"git flags", "- `p/a.go`", "Run `git -c core.x=y merge-base BASE HEAD` and `git --no-pager symbolic-ref HEAD`.", all},
		{"subcommand not named", "- `p/a.go`", "Run `git -C W symbolic-ref HEAD`.", []string{symbolic4, symbolic5, symbolic8}},
		{"helper span", "- `p/a.go`", "Call `e.mergeBase` once more.", nil},
		{"listed", "- `p/a.go`\n- `p/a_test.go:4-15`", "Run `git -C W symbolic-ref HEAD` and `merge-base BASE HEAD`.", nil},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			raw := sectionsSliceJSON(t, "S1", [2]string{"Files", c.files}, [2]string{"Implement", c.implement})
			if got := callCountFindings(root, raw); !reflect.DeepEqual(got, c.want) {
				t.Fatalf("got %q\nwant %q", got, c.want)
			}
		})
	}
	writeCallCountFixture(t, root, callCountBroken)
	raw := sectionsSliceJSON(t, "S1", [2]string{"Files", "- `p/a.go`"}, [2]string{"Implement", "Run `git -C W symbolic-ref HEAD`."})
	if got := callCountFindings(root, raw); got != nil {
		t.Fatalf("unparsable file: %q", got)
	}
}

func TestCallCountSection(t *testing.T) {
	for _, findings := range []map[string][]string{nil, {"S1": nil}} {
		if got := callCountSection(findings); got != nil {
			t.Fatalf("empty: %+v", got)
		}
	}
	want := &BriefSection{Title: "Command call counts", Body: "- S1: a\n- S1: b\n- S2: c\n\n" + callCountAdvice}
	if got := callCountSection(map[string][]string{"S2": {"- c"}, "S1": {"- a", "- b"}}); !reflect.DeepEqual(got, want) {
		t.Fatalf("got %+v\nwant %+v", got, want)
	}
}

func TestSpecCheckBriefListsCommandCallCounts(t *testing.T) {
	h := newHarness(t, func(o *harnessOpts) {
		o.routesFor = func(P, W string) []clitest.Route {
			writeCallCountFixture(t, P, callCountSpecFixture)
			return []clitest.Route{
				{Tool: "git", Args: []string{"-C", P, "rev-parse", "HEAD"}, Stdout: "abc"},
				{Tool: "git", Args: []string{"-C", P, "rev-parse", "--show-prefix"}},
				{Tool: "git", Args: []string{"-C", P, "status", "--porcelain"}, Prefix: true},
				{Tool: "slicer", Args: []string{"log"}, Prefix: true, Stdout: `[]`},
				{Tool: "slicer", Args: []string{"show", "S10"}, Prefix: true, Stdout: sectionsSliceJSON(t, "S10", [2]string{"Files", "- `p/a.go`"}, [2]string{"Implement", "Run `merge-base BASE HEAD`."})},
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
	if n := strings.Count(brief, "\n## Command call counts\n"); n != 1 {
		t.Fatalf("%d Command call counts sections, want 1", n)
	}
	_, body, _ := strings.Cut(brief, "\n## Command call counts\n")
	body, _, _ = strings.Cut(body, "\n## ")
	want := "- S10: `p/a_test.go:4` (`TestMerge`) counts calls to `git merge-base`, which Implement names, so one more call to that command changes the count the test expects."
	if !strings.Contains(body, want) {
		t.Fatalf("missing finding: %s", body)
	}
}
