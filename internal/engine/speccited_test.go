// SPDX-License-Identifier: GPL-3.0-or-later

package engine

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/squalor-xyz/ork/internal/clitest"
	"github.com/squalor-xyz/ork/internal/runrec"
)

// citedWhySliceJSON is a slice whose Why cites each path in backticks.
func citedWhySliceJSON(id string, paths ...string) string {
	var spans []string
	for _, p := range paths {
		spans = append(spans, "`"+p+"`")
	}
	return `{"id":"` + id + `","title":"T` + id + `","status":"ready","slice":{"id":"` + id + `","title":"T` + id + `","size":"M","sections":[{"heading":"Why","body":"Reads ` + strings.Join(spans, " and ") + `."}]}}`
}

// citedRoleRun runs one of the spec check, spec draft or carve roles on slices
// S10 and S11 that both cite paths, and returns the role's requests.
func citedRoleRun(t *testing.T, role, vendor string, paths ...string) []Request {
	t.Helper()
	h := specHarnessRoutes(t, []clitest.Route{
		{Tool: "slicer", Args: []string{"show", "S10"}, Prefix: true, Stdout: citedWhySliceJSON("S10", paths...)},
		{Tool: "slicer", Args: []string{"show", "S11"}, Prefix: true, Stdout: citedWhySliceJSON("S11", paths...)},
	}, nil)
	model := map[string]string{"claude": "sonnet", "codex": "terra"}[vendor]
	lineup := []runrec.LineupEntry{{Vendor: vendor, Model: model, Effort: "medium"}}
	dir := t.TempDir()
	var err error
	switch role {
	case "spec check":
		h.runner.script = func(Request, int) (Result, error) { return Result{Exit: ExitOK, Report: specReport}, nil }
		_, err = RunSpecCheck(context.Background(), h.deps, SpecCheckConfig{Project: h.proj, Items: []string{"S10", "S11"}, Dir: dir, Lineup: lineup})
	case "spec draft":
		h.runner.script = func(Request, int) (Result, error) { return Result{Exit: ExitOK, Report: draftReport}, nil }
		_, err = RunSpecDraft(context.Background(), h.deps, SpecDraftConfig{Project: h.proj, Item: "S10", Dir: dir, Lineup: lineup})
	case "carve":
		h.runner.script = carveScript(carveReport)
		_, err = RunCarve(context.Background(), h.deps, CarveConfig{Project: h.proj, Item: "S10", Dir: dir, Lineup: lineup})
	default:
		t.Fatalf("unknown role %q", role)
	}
	if err != nil {
		t.Fatalf("%s: %v", role, err)
	}
	return h.runner.requests()
}

// TestSpecRolesNameCitedPaths: the spec check, spec draft and carve briefs name
// the existing paths their slices cite outside the project root (adj 1240). A
// Claude row gets the read-only grant (adj 1029); any other vendor gets a copy
// in the role's temp dir (adj 1079). A missing cited path stops none of them.
func TestSpecRolesNameCitedPaths(t *testing.T) {
	serial(t)
	for _, role := range []string{"spec check", "spec draft", "carve"} {
		for _, vendor := range []string{"claude", "codex"} {
			t.Run(role+" "+vendor, func(t *testing.T) {
				t.Setenv("HOME", t.TempDir())
				cited := citedFile(t, filepath.Join(t.TempDir(), "ref.md"))
				gone := filepath.Join(t.TempDir(), "gone.md")
				reqs := citedRoleRun(t, role, vendor, cited, gone)
				if len(reqs) != 1 {
					t.Fatalf("%d requests, want one", len(reqs))
				}
				req := reqs[0]
				claude := vendor == "claude"
				var want []string
				if claude {
					want = []string{cited}
				}
				if !slices.Equal(req.CitedPaths, want) {
					t.Errorf("CitedPaths %q, want %q", req.CitedPaths, want)
				}
				_, limit, _ := strings.Cut(req.Brief, "## Workspace limit\n\n")
				limit, _, _ = strings.Cut(limit, "\n")
				named := strings.HasSuffix(limit, "You may also read, but not change, these paths the slice cites (adj 1029): `"+cited+"`.")
				if named != claude {
					t.Errorf("Workspace limit names the cited path: %v, want %v: %q", named, claude, limit)
				}
				if has := strings.Contains(req.Brief, "## Cited reference copies"); has != !claude {
					t.Errorf("Cited reference copies section present: %v, want %v", has, !claude)
				}
				copyPath := filepath.Join(req.TempDir, "cited", cited)
				if !claude {
					if !strings.Contains(req.Brief, "- "+cited+": "+copyPath+"\n") {
						t.Errorf("Cited reference copies section does not name %s", copyPath)
					}
					orig, _ := os.ReadFile(cited)
					if got, err := os.ReadFile(copyPath); err != nil || string(got) != string(orig) {
						t.Errorf("copy %q: %q, %v; want the original's bytes %q", copyPath, got, err, orig)
					}
				}
				if strings.Contains(limit, gone) || strings.Contains(req.Brief, "- "+gone+": ") || slices.Contains(req.CitedPaths, gone) {
					t.Errorf("the missing path %s is named as granted or copied", gone)
				}
				if _, err := os.Stat(filepath.Join(req.TempDir, "cited", gone)); !os.IsNotExist(err) {
					t.Errorf("a copy of the missing path exists: %v", err)
				}
			})
		}
	}
	t.Run("spec check of two slices", citedUnionCase)
}

// S1206 (adj 1309): the spec check brief lists a Check line that runs go run of
// a worktree package over a cited directory under the commands ork runs.
func TestSpecCheckBriefListsCitedGoRunAsOrkRun(t *testing.T) {
	serial(t)
	t.Setenv("HOME", t.TempDir())
	ref := citedMkdir(t, filepath.Join(t.TempDir(), "ref"))
	drift := "go run ./parity/drift --py-src " + ref
	slice := func(id string) string {
		raw, _ := json.Marshal(map[string]any{"id": id, "title": "T" + id, "status": "ready", "slice": map[string]any{"id": id, "title": "T" + id, "size": "M", "sections": []map[string]string{
			{"heading": "Why", "body": "Reads `" + ref + "`."},
			{"heading": "Check", "body": "- `" + drift + "`"},
		}}})
		return string(raw)
	}
	h := specHarnessRoutes(t, []clitest.Route{
		{Tool: "slicer", Args: []string{"show", "S10"}, Prefix: true, Stdout: slice("S10")},
		{Tool: "slicer", Args: []string{"show", "S11"}, Prefix: true, Stdout: slice("S11")},
	}, nil)
	h.runner.script = func(Request, int) (Result, error) { return Result{Exit: ExitOK, Report: specReport}, nil }
	if _, err := RunSpecCheck(context.Background(), h.deps, specConfig(h, t)); err != nil {
		t.Fatal(err)
	}
	reqs := h.runner.requests()
	if len(reqs) != 1 {
		t.Fatalf("%d requests, want one", len(reqs))
	}
	if want := "## Check commands ork runs\n\n- " + drift + "\n"; !strings.Contains(reqs[0].Brief, want) {
		t.Errorf("spec check brief lacks %q", want)
	}
}

// citedUnionCase is a spec check of two slices that cite different files and
// share one: it grants each path once, sorted.
func citedUnionCase(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	dir := t.TempDir()
	a := citedFile(t, filepath.Join(dir, "a.md"))
	b := citedFile(t, filepath.Join(dir, "b.md"))
	shared := citedFile(t, filepath.Join(dir, "shared.md"))
	h := specHarnessRoutes(t, []clitest.Route{
		{Tool: "slicer", Args: []string{"show", "S10"}, Prefix: true, Stdout: citedWhySliceJSON("S10", a, shared)},
		{Tool: "slicer", Args: []string{"show", "S11"}, Prefix: true, Stdout: citedWhySliceJSON("S11", b, shared)},
	}, nil)
	h.runner.script = func(Request, int) (Result, error) { return Result{Exit: ExitOK, Report: specReport}, nil }
	if _, err := RunSpecCheck(context.Background(), h.deps, specConfig(h, t)); err != nil {
		t.Fatal(err)
	}
	reqs := h.runner.requests()
	if len(reqs) != 1 {
		t.Fatalf("%d requests, want one", len(reqs))
	}
	if want := []string{a, b, shared}; !slices.Equal(reqs[0].CitedPaths, want) {
		t.Errorf("CitedPaths %q, want %q", reqs[0].CitedPaths, want)
	}
}

// TestSpecCheckBriefListsMissingCitedPaths: the spec check brief names, for each
// slice, each cited path that makes its launch fail (adj 1029), and has no such
// section when no slice cites a missing path. The check itself still runs.
func TestSpecCheckBriefListsMissingCitedPaths(t *testing.T) {
	serial(t)
	t.Setenv("HOME", t.TempDir())
	cited := citedFile(t, filepath.Join(t.TempDir(), "ref.md"))
	gone := filepath.Join(t.TempDir(), "gone.md")
	run := func(t *testing.T, pattern string, s10 ...string) string {
		t.Helper()
		h := specHarnessRoutes(t, []clitest.Route{
			{Tool: "slicer", Args: []string{"show", "S10"}, Prefix: true, Stdout: citedWhySliceJSON("S10", s10...)},
			{Tool: "slicer", Args: []string{"show", "S11"}, Prefix: true, Stdout: citedWhySliceJSON("S11", cited)},
		}, nil)
		if pattern != "" {
			h.proj.WorktreePattern = pattern
		}
		h.runner.script = func(Request, int) (Result, error) { return Result{Exit: ExitOK, Report: specReport}, nil }
		if _, err := RunSpecCheck(context.Background(), h.deps, specConfig(h, t)); err != nil {
			t.Fatal(err)
		}
		reqs := h.runner.requests()
		if len(reqs) != 1 {
			t.Fatalf("%d requests, want one", len(reqs))
		}
		return reqs[0].Brief
	}
	const heading = "## Cited paths that do not exist\n\n"
	brief := run(t, "", cited, gone)
	_, section, found := strings.Cut(brief, heading)
	if !found {
		t.Fatalf("brief has no %q section for the missing path %s", heading, gone)
	}
	section, _, _ = strings.Cut(section, "\n## ")
	if !strings.Contains(section, "- S10: ") || !strings.Contains(section, gone) {
		t.Errorf("section %q does not name %s for S10", section, gone)
	}
	if strings.Contains(section, "S11") || strings.Contains(section, cited) {
		t.Errorf("section %q names a slice or path with no missing cited path", section)
	}
	if has := strings.Contains(run(t, "", cited), heading); has {
		t.Errorf("brief has the %q section with no missing cited path", heading)
	}
	// A missing path in the slice's own worktree has its own grant, and a launch
	// skips it, so the check skips it too (S2074).
	wt := filepath.Join(t.TempDir(), "wt")
	inTree := filepath.Join(wt, "S10", "gone.md")
	if has := strings.Contains(run(t, filepath.Join(wt, "{id}"), inTree), heading); has {
		t.Errorf("brief has the %q section for a path in the slice's worktree", heading)
	}
}
