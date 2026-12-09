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

func writePromptHelperFixture(t *testing.T, root string) {
	t.Helper()
	dir := filepath.Join(root, "internal/roles/prompts")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	for name, body := range map[string]string{
		"a.md":  "Helpers\nork api outline\nmore\nork api outline\n",
		"b.md":  "No helpers here.\n",
		"c.txt": "ork api sym\n",
	} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

func TestPromptHelperFindings(t *testing.T) {
	root := t.TempDir()
	writePromptHelperFixture(t, root)
	files := "- `internal/engine/brief.go`"
	implement := "2. Change what the Helpers section says about `ork api`."
	want := []string{"- `internal/roles/prompts/a.md` names ork api on lines 2, 4; if this slice changes which ork api helpers a role is told about, check that this prompt still agrees."}
	for _, tc := range []struct {
		name, root, files, implement string
		want                         []string
	}{
		{"unlisted", root, files, implement, want},
		{"listed with anchor", root, files + "\n- `internal/roles/prompts/a.md:2-4`", implement, nil},
		{"no trigger", root, files, "2. Change Helpers.", nil},
		{"missing directory", t.TempDir(), files, implement, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			raw := sectionsSliceJSON(t, "S1", [2]string{"Files", tc.files}, [2]string{"Implement", tc.implement})
			if got := promptHelperFindings(tc.root, raw); !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("got %q; want %q", got, tc.want)
			}
		})
	}
	t.Run("single line and name order", func(t *testing.T) {
		if err := os.WriteFile(filepath.Join(root, "internal/roles/prompts/z.md"), []byte("ork api sym\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		raw := sectionsSliceJSON(t, "S1", [2]string{"Files", files}, [2]string{"Implement", implement})
		want := append(want, "- `internal/roles/prompts/z.md` names ork api on line 1; if this slice changes which ork api helpers a role is told about, check that this prompt still agrees.")
		if got := promptHelperFindings(root, raw); !reflect.DeepEqual(got, want) {
			t.Fatalf("got %q; want %q", got, want)
		}
	})
}

func TestPromptHelperSection(t *testing.T) {
	for name, findings := range map[string]map[string][]string{"nil": nil, "empty lists": {"S1": nil}} {
		t.Run(name, func(t *testing.T) {
			if got := promptHelperSection(findings); got != nil {
				t.Fatalf("empty findings: %+v", got)
			}
		})
	}
	got := promptHelperSection(map[string][]string{"S2": {"- z"}, "S1": {"- x", "- y"}, "S0": nil})
	want := &BriefSection{
		Title: "Role prompts that name ork api",
		Body:  "- S1: x\n- S1: y\n- S2: z\n\nThese role prompts name ork api commands outside the Helpers section that the brief builds. If the slice changes which helpers a role may run or is told about, write a Finding: line after the slice's Ready: add each prompt that must change to Files, or say under Not in this slice why it stays. This list is advisory.",
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %+v; want %+v", got, want)
	}
}

func promptHelperSpecCheckBrief(t *testing.T, implement string) string {
	t.Helper()
	h := newHarness(t, func(o *harnessOpts) {
		o.routesFor = func(P, W string) []clitest.Route {
			return []clitest.Route{
				{Tool: "git", Args: []string{"-C", P, "rev-parse", "HEAD"}, Stdout: "abc"},
				{Tool: "git", Args: []string{"-C", P, "rev-parse", "--show-prefix"}},
				{Tool: "git", Args: []string{"-C", P, "status", "--porcelain"}, Prefix: true},
				{Tool: "slicer", Args: []string{"log"}, Prefix: true, Stdout: `[]`},
				{Tool: "slicer", Args: []string{"show", "S10"}, Prefix: true, Stdout: sectionsSliceJSON(t, "S10",
					[2]string{"Files", "- `internal/engine/brief.go`"},
					[2]string{"Implement", implement})},
				{Tool: "slicer", Args: []string{"show", "S11"}, Prefix: true, Stdout: specSliceJSON("S11", "eleven")},
			}
		}
	})
	writePromptHelperFixture(t, h.P)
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

func TestSpecCheckBriefListsPromptsNamingOrkAPI(t *testing.T) {
	brief := promptHelperSpecCheckBrief(t, "2. Change what the Helpers section says about `ork api`.")
	const heading = "\n## Role prompts that name ork api\n"
	if n := strings.Count(brief, heading); n != 1 {
		t.Fatalf("got %d prompt sections, want 1:\n%s", n, brief)
	}
	_, body, _ := strings.Cut(brief, heading)
	body, _, _ = strings.Cut(body, "\n## ")
	if !strings.Contains(body, "- S10: `internal/roles/prompts/a.md` names ork api on lines 2, 4;") {
		t.Fatalf("missing prompt finding: %s", body)
	}
}

// TestSpecCheckBriefOmitsPromptHelpersWithoutTrigger guards against adding an
// advisory section when Implement does not name the helpers (step 3).
// ork:passes-on-base
func TestSpecCheckBriefOmitsPromptHelpersWithoutTrigger(t *testing.T) {
	brief := promptHelperSpecCheckBrief(t, "2. Change Helpers.")
	if strings.Contains(brief, "\n## Role prompts that name ork api\n") {
		t.Fatal("unexpected prompt section without trigger")
	}
}
