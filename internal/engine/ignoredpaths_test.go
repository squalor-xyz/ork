// SPDX-License-Identifier: GPL-3.0-or-later

package engine

import (
	"context"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/squalor-xyz/ork/internal/clitest"
)

func TestSpecPathCandidates(t *testing.T) {
	cases := []struct {
		name     string
		sections [][2]string
		want     []string
	}{
		{
			name: "implement paths in and out of backticks",
			sections: [][2]string{{"Implement",
				"1. Bind the field names to `.scratch/relay-snapshot.py` and .scratch/relay-page2.html."}},
			want: []string{".scratch/relay-page2.html", ".scratch/relay-snapshot.py"},
		},
		{
			name:     "trailing comma, parenthesis and colon",
			sections: [][2]string{{"Check", "- see (docs/a.md), docs/b.md) and docs/d.md: here"}},
			want:     []string{"docs/a.md", "docs/b.md", "docs/d.md"},
		},
		{
			name:     "files line anchor",
			sections: [][2]string{{"Files", "- `internal/x.go:10-20`"}},
			want:     []string{"internal/x.go"},
		},
		{
			name: "failing tests and check bodies, sorted without repeats",
			sections: [][2]string{
				{"Failing tests", "- `TestX` (`internal/z_test.go`), `TestY` (`internal/y_test.go`)"},
				{"Check", "- `go vet docs/c.md` and internal/z_test.go"},
			},
			want: []string{"docs/c.md", "internal/y_test.go", "internal/z_test.go"},
		},
		{
			name: "no slash, absolute, URL, flag and dot-dot give nothing",
			sections: [][2]string{{"Implement",
				"1. Run plain words /abs/path.go https://x/y -run -coverpkg=./internal/x ../ork/x.go a/../../ a/../../b.go."}},
			want: nil,
		},
		{
			name:     "other sections are not read",
			sections: [][2]string{{"Why", "see .scratch/why.txt"}},
			want:     nil,
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			raw := sectionsSliceJSON(t, "S10", c.sections...)
			if got := specPathCandidates(raw); !reflect.DeepEqual(got, c.want) {
				t.Fatalf("got %q\nwant %q", got, c.want)
			}
		})
	}
}

func TestIgnoredPathFindings(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, ".scratch", "dir"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, ".scratch", "a.py"), []byte("x\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	// z/b.txt and .worktrees/S04 are ignored but absent from root.
	candidates := []string{"z/b.txt", ".scratch/a.py", ".worktrees/S04", ".scratch/dir", "internal/x.go"}
	ignored := map[string]bool{".scratch/a.py": true, "z/b.txt": true, ".worktrees/S04": true, ".scratch/dir": true}
	got := ignoredPathFindings(root, candidates, ignored)
	want := []string{
		"- `.scratch/a.py` is ignored by git, so a slice worktree does not have it.",
		"- `.scratch/dir` is ignored by git, so a slice worktree does not have it.",
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %q\nwant %q", got, want)
	}
	if got := ignoredPathFindings(root, candidates, map[string]bool{}); got != nil {
		t.Fatalf("none ignored: got %q, want nil", got)
	}
	if got := ignoredPathFindings(root, candidates, nil); got != nil {
		t.Fatalf("nil map: got %q, want nil", got)
	}
}

// ignoredPathsSpecCheckBrief runs a spec check of S10 and S11 where S10's
// Implement cites .scratch/relay-snapshot.py and .worktrees/S04 and its Files
// names internal/x.go; git check-ignore answers with route. Each path in
// present is written into the project checkout first. It returns the brief and
// the fake's check-ignore calls.
func ignoredPathsSpecCheckBrief(t *testing.T, route clitest.Route, present ...string) (string, []clitest.Call) {
	t.Helper()
	h := newHarness(t, func(o *harnessOpts) {
		o.routesFor = func(P, W string) []clitest.Route {
			r := route
			r.Tool, r.Args, r.Prefix = "git", []string{"-C", P, "check-ignore", "--stdin", "-z"}, true
			return []clitest.Route{
				{Tool: "git", Args: []string{"-C", P, "rev-parse", "HEAD"}, Stdout: "abc"},
				{Tool: "git", Args: []string{"-C", P, "rev-parse", "--show-prefix"}},
				{Tool: "git", Args: []string{"-C", P, "status", "--porcelain"}, Prefix: true},
				r,
				{Tool: "slicer", Args: []string{"log"}, Prefix: true, Stdout: `[]`},
				{Tool: "slicer", Args: []string{"show", "S10"}, Prefix: true, Stdout: sectionsSliceJSON(t, "S10",
					[2]string{"Files", "- `internal/x.go`"},
					[2]string{"Implement", "1. Bind the field names to `.scratch/relay-snapshot.py`. newLandEnv builds `.worktrees/S04` under t.TempDir()."})},
				{Tool: "slicer", Args: []string{"show", "S11"}, Prefix: true, Stdout: specSliceJSON("S11", "eleven")},
			}
		}
	})
	for _, p := range present {
		path := filepath.Join(h.P, filepath.FromSlash(p))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte("x\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	var brief string
	h.runner.script = func(req Request, _ int) (Result, error) {
		brief = req.Brief
		return Result{Exit: ExitOK, Report: specReport}, nil
	}
	if _, err := RunSpecCheck(context.Background(), h.deps, specConfig(h, t)); err != nil {
		t.Fatal(err)
	}
	var calls []clitest.Call
	for _, c := range h.fake.CallsTo("git") {
		if slices.Contains(c.Args, "check-ignore") {
			calls = append(calls, c)
		}
	}
	return brief, calls
}

func TestGitIgnoredPathsSkipsNULPaths(t *testing.T) {
	root := t.TempDir()
	fake := clitest.Install(t, clitest.Route{Tool: "git", Args: []string{"-C", root, "check-ignore", "--stdin", "-z"}, Stdout: ".scratch/s2017.out\x00"})
	got := gitIgnoredPaths(context.Background(), Deps{GitBin: fake.Bin("git")}, root, []string{".scratch/s2017.out", "bad/x\x00../outside.out", "plain/x.out"})
	if !got[".scratch/s2017.out"] || got["bad/x\x00../outside.out"] || got["plain/x.out"] {
		t.Fatalf("got %v, want .scratch/s2017.out only", got)
	}
	calls := fake.CallsTo("git")
	if len(calls) != 1 || calls[0].Stdin != ".scratch/s2017.out\x00plain/x.out\x00" {
		t.Fatalf("calls = %q, want one call with NUL path omitted from stdin", calls)
	}
	fake2 := clitest.Install(t, clitest.Route{Tool: "git", Args: []string{"-C", root, "check-ignore", "--stdin", "-z"}})
	if got := gitIgnoredPaths(context.Background(), Deps{GitBin: fake2.Bin("git")}, root, []string{"bad/x\x00../outside.out"}); got != nil {
		t.Fatalf("all-NUL batch: got %v, want nil", got)
	}
	if calls := fake2.CallsTo("git"); len(calls) != 0 {
		t.Fatalf("all-NUL batch: %d calls, want none", len(calls))
	}
}

func TestSpecCheckBriefListsIgnoredPaths(t *testing.T) {
	const title = "\n## Paths a slice worktree lacks\n"
	t.Run("ignored", func(t *testing.T) {
		brief, calls := ignoredPathsSpecCheckBrief(t, clitest.Route{Stdout: ".scratch/relay-snapshot.py\x00"}, ".scratch/relay-snapshot.py")
		_, body, found := strings.Cut(brief, title)
		if !found {
			t.Fatalf("no Paths a slice worktree lacks section:\n%s", brief)
		}
		body, _, _ = strings.Cut(body, "\n## ")
		if !strings.Contains(body, "- S10: `.scratch/relay-snapshot.py` is ignored by git") {
			t.Errorf("missing finding: %s", body)
		}
		if strings.Contains(body, "internal/x.go") {
			t.Errorf("a path git did not report is listed: %s", body)
		}
		if !strings.Contains(body, "advisory") {
			t.Errorf("missing advisory: %s", body)
		}
		if !strings.Contains(body, "\nThese paths exist in the project checkout and git ignores them, so the slice's worktree") {
			t.Errorf("closing sentence does not say the paths exist in the checkout: %s", body)
		}
		// S11 cites no path, so only S10 calls git check-ignore.
		if len(calls) != 1 {
			t.Fatalf("check-ignore calls: %q", calls)
		}
		args := calls[0].Args
		if !slices.Contains(args, "--stdin") || !slices.Contains(args, "-z") {
			t.Errorf("check-ignore args do not use --stdin -z: %q", args)
		}
		if got, want := calls[0].Stdin, ".scratch/relay-snapshot.py\x00.worktrees/S04\x00internal/x.go\x00"; got != want {
			t.Errorf("check-ignore stdin = %q, want %q", got, want)
		}
	})
	t.Run("ignored but absent", func(t *testing.T) {
		brief, calls := ignoredPathsSpecCheckBrief(t, clitest.Route{Stdout: ".worktrees/S04\x00"})
		if brief == "" {
			t.Fatal("the spec check did not run")
		}
		if _, body, found := strings.Cut(brief, title); found {
			t.Errorf("an ignored path the checkout does not hold got a Paths a slice worktree lacks section:\n%s", body)
		}
		if len(calls) != 1 {
			t.Errorf("check-ignore calls: %q", calls)
		}
	})
	t.Run("nothing ignored", func(t *testing.T) {
		brief, calls := ignoredPathsSpecCheckBrief(t, clitest.Route{Exit: 1})
		if strings.Contains(brief, title) {
			t.Error("nothing ignored got a Paths a slice worktree lacks section")
		}
		if len(calls) != 1 {
			t.Errorf("check-ignore calls: %q", calls)
		}
	})
	t.Run("git fails", func(t *testing.T) {
		brief, calls := ignoredPathsSpecCheckBrief(t, clitest.Route{Exit: 128, Stdout: ".scratch/relay-snapshot.py\x00", Stderr: "fatal: bad"})
		if brief == "" {
			t.Fatal("the spec check did not run")
		}
		if strings.Contains(brief, title) {
			t.Error("a failed git call got a Paths a slice worktree lacks section")
		}
		if len(calls) != 1 {
			t.Errorf("check-ignore calls: %q", calls)
		}
	})
}
