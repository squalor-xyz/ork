// SPDX-License-Identifier: GPL-3.0-or-later

package engine

import (
	"context"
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
	candidates := []string{"z/b.txt", ".scratch/a.py", "internal/x.go"}
	got := ignoredPathFindings(candidates, map[string]bool{".scratch/a.py": true, "z/b.txt": true})
	want := []string{
		"- `z/b.txt` is ignored by git, so a slice worktree does not have it.",
		"- `.scratch/a.py` is ignored by git, so a slice worktree does not have it.",
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %q\nwant %q", got, want)
	}
	if got := ignoredPathFindings(candidates, map[string]bool{}); got != nil {
		t.Fatalf("none ignored: got %q, want nil", got)
	}
	if got := ignoredPathFindings(candidates, nil); got != nil {
		t.Fatalf("nil map: got %q, want nil", got)
	}
}

// ignoredPathsSpecCheckBrief runs a spec check of S10 and S11 where S10's
// Implement cites .scratch/relay-snapshot.py and its Files names
// internal/x.go; git check-ignore answers with route. It returns the brief and
// the fake's check-ignore calls.
func ignoredPathsSpecCheckBrief(t *testing.T, route clitest.Route) (string, []clitest.Call) {
	t.Helper()
	h := newHarness(t, func(o *harnessOpts) {
		o.routesFor = func(P, W string) []clitest.Route {
			r := route
			r.Tool, r.Args, r.Prefix = "git", []string{"-C", P, "check-ignore", "--"}, true
			return []clitest.Route{
				{Tool: "git", Args: []string{"-C", P, "rev-parse", "HEAD"}, Stdout: "abc"},
				{Tool: "git", Args: []string{"-C", P, "rev-parse", "--show-prefix"}},
				{Tool: "git", Args: []string{"-C", P, "status", "--porcelain"}, Prefix: true},
				r,
				{Tool: "slicer", Args: []string{"log"}, Prefix: true, Stdout: `[]`},
				{Tool: "slicer", Args: []string{"show", "S10"}, Prefix: true, Stdout: sectionsSliceJSON(t, "S10",
					[2]string{"Files", "- `internal/x.go`"},
					[2]string{"Implement", "1. Bind the field names to `.scratch/relay-snapshot.py`."})},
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
	var calls []clitest.Call
	for _, c := range h.fake.CallsTo("git") {
		if slices.Contains(c.Args, "check-ignore") {
			calls = append(calls, c)
		}
	}
	return brief, calls
}

func TestSpecCheckBriefListsIgnoredPaths(t *testing.T) {
	const title = "\n## Paths a slice worktree lacks\n"
	t.Run("ignored", func(t *testing.T) {
		brief, calls := ignoredPathsSpecCheckBrief(t, clitest.Route{Stdout: ".scratch/relay-snapshot.py\n"})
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
		// S11 cites no path, so only S10 calls git check-ignore.
		if len(calls) != 1 {
			t.Fatalf("check-ignore calls: %q", calls)
		}
		args := calls[0].Args
		i := slices.Index(args, "--")
		if i < 0 || !reflect.DeepEqual(args[i+1:], []string{".scratch/relay-snapshot.py", "internal/x.go"}) {
			t.Errorf("check-ignore args do not end with -- and the candidates: %q", args)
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
		brief, calls := ignoredPathsSpecCheckBrief(t, clitest.Route{Exit: 128, Stdout: ".scratch/relay-snapshot.py\n", Stderr: "fatal: bad"})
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
