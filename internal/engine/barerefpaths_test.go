// SPDX-License-Identifier: GPL-3.0-or-later

package engine

import (
	"context"
	"reflect"
	"strings"
	"testing"

	"github.com/squalor-xyz/ork/internal/clitest"
)

func TestSpecCheckBriefListsBareRefPaths(t *testing.T) {
	h := newHarness(t, func(o *harnessOpts) {
		o.routesFor = func(P, W string) []clitest.Route {
			return []clitest.Route{
				{Tool: "git", Args: []string{"-C", P, "rev-parse", "HEAD"}, Stdout: "abc"},
				{Tool: "git", Args: []string{"-C", P, "rev-parse", "--show-prefix"}},
				{Tool: "git", Args: []string{"-C", P, "status", "--porcelain"}, Prefix: true},
				{Tool: "slicer", Args: []string{"log"}, Prefix: true, Stdout: `[]`},
				{Tool: "slicer", Args: []string{"show", "S10"}, Prefix: true, Stdout: sectionsSliceJSON(t, "S10",
					[2]string{"Files", "- `internal/engine/brief.go`"},
					[2]string{"Why", "Port the tests in `tests/test_ids.py`."})},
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
	const heading = "\n## Reference paths not found\n"
	if n := strings.Count(brief, heading); n != 1 {
		t.Fatalf("got %d reference path sections, want 1:\n%s", n, brief)
	}
	_, body, _ := strings.Cut(brief, heading)
	body, _, _ = strings.Cut(body, "\n## ")
	if !strings.Contains(body, "- S10: `tests/test_ids.py` is neither in the checkout") {
		t.Fatalf("missing reference path finding: %s", body)
	}
}

func bareRefWant(path string) string {
	return "- `" + path + "` is neither in the checkout nor an absolute or ../ path; no role can read it."
}

func TestBareRefPathFindings(t *testing.T) {
	const files = "- `internal/engine/gone.go` (new)\n- `a/listed.go:5-9`"
	for _, tc := range []struct {
		name, why string
		want      []string
	}{
		{name: "bare path", why: "S70 names `tests/test_ids.py`.",
			want: []string{bareRefWant("tests/test_ids.py")}},
		{name: "bare path with anchor", why: "See `tests/test_ids.py:3-9`.",
			want: []string{bareRefWant("tests/test_ids.py")}},
		{name: "in checkout", why: "See `a/b.go`."},
		{name: "in checkout with anchor", why: "See `a/b.go:3-9`."},
		{name: "in Files but missing", why: "See `internal/engine/gone.go` and `a/listed.go`."},
		{name: "absolute", why: "See `/abs/x.py`."},
		{name: "parent relative", why: "See `../slicer/x.py`."},
		{name: "dot relative", why: "Run `./...` and `./x/y.go`."},
		{name: "space", why: "Run `go test x/y.go`."},
		{name: "no slash", why: "See `y.go`."},
		{name: "no extension", why: "See `x/y` and `x/y.d/z`."},
		{name: "once per slice", why: "`tests/a.py`, `tests/a.py`.",
			want: []string{bareRefWant("tests/a.py")}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			writeWireMethodFile(t, root, "a/b.go", "package a\n")
			raw := sectionsSliceJSON(t, "S1", [2]string{"Files", files}, [2]string{"Why", tc.why})
			if got := bareRefPathFindings(root, raw); !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("got %q; want %q", got, tc.want)
			}
		})
	}
	t.Run("once across sections", func(t *testing.T) {
		root := t.TempDir()
		raw := sectionsSliceJSON(t, "S1", [2]string{"Files", files},
			[2]string{"Why", "`t/x.py`"}, [2]string{"Implement", "1. Read `t/x.py` and `t/w.py`."})
		want := []string{bareRefWant("t/x.py"), bareRefWant("t/w.py")}
		if got := bareRefPathFindings(root, raw); !reflect.DeepEqual(got, want) {
			t.Fatalf("got %q; want %q", got, want)
		}
	})
	t.Run("Files section is not scanned", func(t *testing.T) {
		raw := sectionsSliceJSON(t, "S1", [2]string{"Files", "- `t/x.py`"})
		if got := bareRefPathFindings(t.TempDir(), raw); got != nil {
			t.Fatalf("got %q; want none", got)
		}
	})
}

func TestBareRefPathSection(t *testing.T) {
	for name, findings := range map[string]map[string][]string{"nil": nil, "empty lists": {"S1": nil}} {
		t.Run(name, func(t *testing.T) {
			if got := bareRefPathSection(findings); got != nil {
				t.Fatalf("empty findings: %+v", got)
			}
		})
	}
	got := bareRefPathSection(map[string][]string{"S2": {"- z"}, "S1": {"- x", "- y"}, "S0": nil})
	want := &BriefSection{
		Title: "Reference paths not found",
		Body:  "- S1: x\n- S1: y\n- S2: z\n\nIf the path is in another repo, name it from the project root as ../REPO/PATH so ork can copy it in (S1593); if it is a new file, list it in Files. Write a `Finding:` line after the slice's Ready. This list is advisory.",
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %+v; want %+v", got, want)
	}
}
