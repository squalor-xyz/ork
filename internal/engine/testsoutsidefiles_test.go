// SPDX-License-Identifier: GPL-3.0-or-later

package engine

import (
	"context"
	"reflect"
	"strings"
	"testing"

	"github.com/squalor-xyz/ork/internal/clitest"
)

func TestFailingTestsOutsideFiles(t *testing.T) {
	files := "- `internal/a.go:3-9` (`A`)\n- `internal/a_test.go:40` (`TestOld`, the pattern)"
	cases := []struct {
		name  string
		tests string
		want  []string
	}{
		{name: "missing file", tests: "- `TestNew` (`internal/b_test.go`, new): fails now.",
			want: []string{"- `TestNew` is in `internal/b_test.go`, which the Files section does not list."}},
		{name: "listed after anchor strip", tests: "- `TestNew` (`internal/a_test.go`, new)"},
		{name: "entry anchor", tests: "- `TestNew` (`internal/a_test.go:12`)"},
		{name: "not the entry shape", tests: "- `TestNew` (same file, new)\n- harness as `x` in `internal/c_test.go`"},
		{name: "not Go only", tests: "- `test_feedback` (`tests/test_cli.py`, new)",
			want: []string{"- `test_feedback` is in `tests/test_cli.py`, which the Files section does not list."}},
		{name: "not a file", tests: "- `TestNew` (`internal/engine`, the package)"},
		{name: "absolute or outside", tests: "- `TestA` (`/abs/a_test.go`)\n- `TestA` (`../x_test.go`)"},
		{name: "existing and unchanged head", tests: "- `test_old` (`tests/test_b.py`), existing and unchanged: passes after the change."},
		{name: "existing and unchanged no colon case", tests: "- `test_old` (`tests/test_b.py`, Existing and unchanged)"},
		{name: "existing and unchanged after colon", tests: "- `test_new` (`tests/test_b.py`, new): the existing and unchanged rows still pass.",
			want: []string{"- `test_new` is in `tests/test_b.py`, which the Files section does not list."}},
		{name: "existing alone", tests: "- `test_old` (`tests/test_b.py`), existing: gains one row.",
			want: []string{"- `test_old` is in `tests/test_b.py`, which the Files section does not list."}},
		{name: "existing and unchanged skips one entry", tests: "- `test_old` (`tests/test_b.py`), existing and unchanged\n- `test_new` (`tests/test_b.py`, new)",
			want: []string{"- `test_new` is in `tests/test_b.py`, which the Files section does not list."}},
		{name: "same missing file twice", tests: "- `TestB` (`internal/b_test.go`, new)\n- `TestC` (`internal/b_test.go`)",
			want: []string{
				"- `TestB` is in `internal/b_test.go`, which the Files section does not list.",
				"- `TestC` is in `internal/b_test.go`, which the Files section does not list.",
			}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			raw := sectionsSliceJSON(t, "S1", [2]string{"Files", files}, [2]string{"Failing tests", c.tests})
			if got := failingTestsOutsideFiles(raw); !reflect.DeepEqual(got, c.want) {
				t.Fatalf("got %q\nwant %q", got, c.want)
			}
		})
	}
	t.Run("no Failing tests section", func(t *testing.T) {
		raw := sectionsSliceJSON(t, "S1", [2]string{"Files", files}, [2]string{"Implement", "- `TestNew` (`internal/b_test.go`, new)"})
		if got := failingTestsOutsideFiles(raw); got != nil {
			t.Fatalf("got %q, want nil", got)
		}
	})
}

func TestFailingTestsOutsideFilesSection(t *testing.T) {
	t.Run("text", func(t *testing.T) {
		s := failingTestsOutsideFilesSection(map[string][]string{"S2": {"- x"}, "S1": {"- y"}})
		if s == nil {
			t.Fatal("nil section")
		}
		if s.Title != "Failing tests outside Files" {
			t.Errorf("title %q", s.Title)
		}
		if !strings.HasPrefix(s.Body, "- S1: y\n- S2: x\n\n") {
			t.Errorf("body prefix: %q", s.Body)
		}
		if !strings.HasSuffix(s.Body, "This list is advisory.") {
			t.Errorf("missing advice: %q", s.Body)
		}
	})
	t.Run("empty lists", func(t *testing.T) {
		if s := failingTestsOutsideFilesSection(map[string][]string{"S1": nil}); s != nil {
			t.Errorf("empty lists: %+v", s)
		}
	})
}

// testsOutsideSpecCheckBrief runs a spec check of S10 and S11 where S10's
// Files section is files and its Failing tests section is tests (the harness
// of newFilesSpecCheckBrief).
func testsOutsideSpecCheckBrief(t *testing.T, files, tests string) string {
	t.Helper()
	h := newHarness(t, func(o *harnessOpts) {
		o.routesFor = func(P, W string) []clitest.Route {
			return []clitest.Route{
				{Tool: "git", Args: []string{"-C", P, "rev-parse", "HEAD"}, Stdout: "abc"},
				{Tool: "git", Args: []string{"-C", P, "rev-parse", "--show-prefix"}},
				{Tool: "git", Args: []string{"-C", P, "status", "--porcelain"}, Prefix: true},
				{Tool: "slicer", Args: []string{"log"}, Prefix: true, Stdout: `[]`},
				{Tool: "slicer", Args: []string{"show", "S10"}, Prefix: true, Stdout: sectionsSliceJSON(t, "S10",
					[2]string{"Files", files},
					[2]string{"Failing tests", tests},
					[2]string{"Implement", "1. Add a field."})},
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
	return brief
}

func TestSpecCheckBriefListsFailingTestsOutsideFiles(t *testing.T) {
	tests := "- `TestX` (`internal/x_test.go`, new): fails now."
	t.Run("missing", func(t *testing.T) {
		brief := testsOutsideSpecCheckBrief(t, "- `internal/x.go`", tests)
		if n := strings.Count(brief, "\n## Failing tests outside Files\n"); n != 1 {
			t.Fatalf("%d Failing tests outside Files sections, want 1:\n%s", n, brief)
		}
		_, body, _ := strings.Cut(brief, "\n## Failing tests outside Files\n")
		body, _, _ = strings.Cut(body, "\n## ")
		if !strings.Contains(body, "- S10: `TestX` is in `internal/x_test.go`, which the Files section does not list.") {
			t.Errorf("missing finding: %s", body)
		}
	})
	t.Run("listed", func(t *testing.T) {
		brief := testsOutsideSpecCheckBrief(t, "- `internal/x.go`\n- `internal/x_test.go` (new)", tests)
		if strings.Contains(brief, "Failing tests outside Files") {
			t.Error("listed test file got a Failing tests outside Files section")
		}
	})
}
