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
