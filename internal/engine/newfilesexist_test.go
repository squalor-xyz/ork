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
	"github.com/squalor-xyz/ork/internal/runrec"
)

func TestNewFilesThatExist(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "internal"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "internal", "x.go"), []byte("package x\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	// root/../outside.go exists, so only the .. rule drops it.
	if err := os.WriteFile(filepath.Join(root, "..", "outside.go"), []byte("package x\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	// Joined to root, /internal/x.go names the existing file, so only the
	// absolute-path rule drops it.
	abs := "/internal/x.go"
	finding := []string{"- `internal/x.go` is marked (new) but already exists in the checkout."}
	cases := []struct {
		name  string
		files string
		want  []string
	}{
		{name: "marked new", files: "- `internal/x.go` (new)", want: finding},
		{name: "line anchor", files: "- `internal/x.go:10-20` (new)", want: finding},
		{name: "absent", files: "- `internal/y.go` (new)"},
		{name: "no mark", files: "- `internal/x.go`"},
		{name: "absolute", files: "- `" + abs + "` (new)"},
		{name: "dot dot", files: "- `../outside.go` (new)"},
		{name: "repeat", files: "- `internal/x.go` (new)\n- `internal/x.go:3` (new)", want: finding},
		{name: "(new) after a symbol", files: "- `internal/x.go:1` (`F` (new))"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			raw := sectionsSliceJSON(t, "S1", [2]string{"Files", c.files})
			if got := newFilesThatExist(root, raw); !reflect.DeepEqual(got, c.want) {
				t.Fatalf("got %q\nwant %q", got, c.want)
			}
		})
	}
	t.Run("no Files section", func(t *testing.T) {
		raw := sectionsSliceJSON(t, "S1", [2]string{"Implement", "1. Add `internal/x.go` (new)."})
		if got := newFilesThatExist(root, raw); got != nil {
			t.Fatalf("got %q, want nil", got)
		}
	})
}

func TestNewFilesExistSection(t *testing.T) {
	t.Run("text", func(t *testing.T) {
		s := newFilesExistSection(map[string][]string{"S2": {"- x"}, "S1": {"- y", "- z"}})
		if s == nil {
			t.Fatal("nil section")
		}
		if s.Title != "New files that already exist" {
			t.Errorf("title %q", s.Title)
		}
		if !strings.HasPrefix(s.Body, "- S1: y\n- S1: z\n- S2: x\n\n") {
			t.Errorf("body prefix: %q", s.Body)
		}
		if !strings.HasSuffix(s.Body, "This list is advisory.") {
			t.Errorf("missing advice: %q", s.Body)
		}
	})
	t.Run("empty lists", func(t *testing.T) {
		if s := newFilesExistSection(map[string][]string{"S1": nil}); s != nil {
			t.Errorf("empty lists: %+v", s)
		}
	})
}

func TestMissingNewFiles(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "internal"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "internal", "x.go"), []byte("package x\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		name  string
		files string
		want  []string
	}{
		{name: "missing", files: "- `internal/y.go` (new)", want: []string{"internal/y.go"}},
		{name: "line anchor", files: "- `internal/y.go:10-20` (new)", want: []string{"internal/y.go"}},
		{name: "repeat once in order", files: "- `internal/b.go` (new)\n- `internal/a.go` (new)\n- `internal/b.go:3` (new)", want: []string{"internal/b.go", "internal/a.go"}},
		{name: "existing", files: "- `internal/x.go` (new)"},
		{name: "no mark", files: "- `internal/y.go`"},
		{name: "(new) after a symbol", files: "- `internal/y.go:1` (`F` (new))"},
		{name: "absolute", files: "- `/internal/y.go` (new)"},
		{name: "dot dot", files: "- `../outside.go` (new)"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			raw := sectionsSliceJSON(t, "S1", [2]string{"Files", c.files})
			if got := missingNewFiles(root, raw); !reflect.DeepEqual(got, c.want) {
				t.Fatalf("got %q\nwant %q", got, c.want)
			}
		})
	}
}

// TestRoundCheckFailsOnAMissingNewFile: the round check is red when a file
// the Files section marks (new) does not exist, even without a go.mod.
func TestRoundCheckFailsOnAMissingNewFile(t *testing.T) {
	const line = "Files lists internal/ai/ai.go as (new), but it does not exist in the worktree."
	h := newHarness(t, func(o *harnessOpts) {
		o.routesFor = func(P, W string) []clitest.Route {
			routes := []clitest.Route{
				{Tool: "slicer", Args: []string{"show", item, "--json", "--lean", "--root", W},
					Stdout: sectionsSliceJSON(t, item, [2]string{"Files", "- `internal/ai/ai.go` (new)"})},
			}
			return append(routes, presentWorktreeRoutes(P, W)...)
		}
	})
	h.runner.script = func(req Request, n int) (Result, error) {
		if req.Role == RoleImplementer && req.Round == 2 {
			if err := os.MkdirAll(filepath.Join(h.W, "internal", "ai"), 0o755); err != nil {
				t.Fatal(err)
			}
			writeFile(t, filepath.Join(h.W, "internal", "ai", "ai.go"), "package ai\n")
		}
		return Result{}, nil
	}
	rec := requireState(t, h.start(), runrec.StateAwaitingApproval)
	if got, want := h.runner.roles(), []string{"implementer-1", "implementer-2", "reviewer-2", "gate-2"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("role rounds %v, want %v: no review for the round without the new file", got, want)
	}
	if len(rec.Checks) < 2 || rec.Checks[0].OK || !rec.Checks[1].OK {
		t.Fatalf("checks: %+v", rec.Checks)
	}
	if log := h.readReport(rec, "checks-1.log"); !strings.Contains(log, "\n"+line+"\n") {
		t.Errorf("the round 1 log lacks the line:\n%s", log)
	}
	if log := h.readReport(rec, "checks-2.log"); strings.Contains(log, line) {
		t.Errorf("the round 2 log holds the line:\n%s", log)
	}
	if brief := h.runner.requests()[1].Brief; !strings.Contains(brief, "Failed checks:\n"+line) {
		t.Errorf("the fix brief lacks the line under Failed checks:\n%.3000s", brief)
	}
}

// newFilesSpecCheckBrief runs a spec check of S10 and S11 where internal/x.go
// exists in the project and S10's Files section is files.
func newFilesSpecCheckBrief(t *testing.T, files string) string {
	t.Helper()
	h := newHarness(t, func(o *harnessOpts) {
		o.routesFor = func(P, W string) []clitest.Route {
			if err := os.MkdirAll(filepath.Join(P, "internal"), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(P, "internal", "x.go"), []byte("package x\n"), 0o644); err != nil {
				t.Fatal(err)
			}
			return []clitest.Route{
				{Tool: "git", Args: []string{"-C", P, "rev-parse", "HEAD"}, Stdout: "abc"},
				{Tool: "git", Args: []string{"-C", P, "rev-parse", "--show-prefix"}},
				{Tool: "git", Args: []string{"-C", P, "status", "--porcelain"}, Prefix: true},
				{Tool: "slicer", Args: []string{"log"}, Prefix: true, Stdout: `[]`},
				{Tool: "slicer", Args: []string{"show", "S10"}, Prefix: true, Stdout: sectionsSliceJSON(t, "S10",
					[2]string{"Files", files},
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

func TestSpecCheckBriefListsNewFilesThatExist(t *testing.T) {
	t.Run("exists", func(t *testing.T) {
		brief := newFilesSpecCheckBrief(t, "- `internal/x.go` (new)\n- `internal/new.go` (new)")
		_, body, found := strings.Cut(brief, "\n## New files that already exist\n")
		if !found {
			t.Fatalf("no New files that already exist section:\n%s", brief)
		}
		body, _, _ = strings.Cut(body, "\n## ")
		if !strings.Contains(body, "- S10: `internal/x.go` is marked (new) but already exists in the checkout.") {
			t.Errorf("missing finding: %s", body)
		}
		if strings.Contains(body, "internal/new.go") {
			t.Errorf("absent new file listed: %s", body)
		}
		if !strings.Contains(body, "advisory") {
			t.Errorf("missing advisory: %s", body)
		}
	})
	t.Run("not marked", func(t *testing.T) {
		brief := newFilesSpecCheckBrief(t, "- `internal/x.go`")
		if strings.Contains(brief, "New files that already exist") {
			t.Error("unmarked path got a New files that already exist section")
		}
	})
}
