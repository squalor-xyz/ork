// SPDX-License-Identifier: GPL-3.0-or-later

package engine

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/squalor-xyz/ork/internal/clitest"
	"github.com/squalor-xyz/ork/internal/runrec"
	"github.com/squalor-xyz/ork/internal/slicercli"
)

const specEditsCurrent = "The Slice JSON above is the current text. An earlier report may describe the old text; where they disagree, the Slice JSON wins."

func specEditsJSON(t *testing.T, spec *slicercli.Spec) []byte {
	t.Helper()
	raw, err := json.Marshal(slicercli.Detail{Slice: spec})
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func TestSpecEditsSectionNamesChangedSections(t *testing.T) {
	main := specEditsJSON(t, &slicercli.Spec{Sections: []slicercli.Section{{Heading: "Failing tests", Body: "old tests"}, {Heading: "Why", Body: "same"}, {Heading: "Check", Body: "old check"}}})
	work := specEditsJSON(t, &slicercli.Spec{Sections: []slicercli.Section{{Heading: "Failing tests", Body: "new tests"}, {Heading: "Why", Body: "same"}, {Heading: "Check", Body: "new check"}}})
	want := BriefSection{Title: "Spec edited on this branch", Body: "The implementer changed these sections of the slice on this branch: Failing tests, Check.\n" + specEditsCurrent}
	if got := specEditsSection(work, main, ""); got == nil || *got != want {
		t.Fatalf("section = %+v; want %+v", got, want)
	}
}

func TestSpecEditsSectionIgnoresWhitespace(t *testing.T) {
	main := specEditsJSON(t, &slicercli.Spec{Lead: []string{"lead", "second line"}, Boundary: "boundary", Sections: []slicercli.Section{{Heading: "Check", Body: "check"}}})
	for _, field := range []string{"Lead", "Boundary", "Check"} {
		t.Run(field, func(t *testing.T) {
			spec := &slicercli.Spec{Lead: []string{"lead", "second line"}, Boundary: "boundary", Sections: []slicercli.Section{{Heading: "Check", Body: "check"}}}
			switch field {
			case "Lead":
				spec.Lead = []string{"\n lead", "second line\t "}
			case "Boundary":
				spec.Boundary = "\n boundary\t "
			case "Check":
				spec.Sections[0].Body = "\n check\t "
			}
			if got := specEditsSection(specEditsJSON(t, spec), main, ""); got != nil {
				t.Fatalf("whitespace-only section = %+v; want nil", got)
			}
		})
	}
}

func TestSpecEditsSectionLeadAndNewSection(t *testing.T) {
	base := &slicercli.Spec{Lead: []string{"lead", "second line"}, Boundary: "boundary", Sections: []slicercli.Section{{Heading: "Check", Body: "same"}, {Heading: "Removed", Body: "gone"}}}
	main := specEditsJSON(t, base)
	for _, name := range []string{"Lead", "Boundary", "New"} {
		t.Run(name, func(t *testing.T) {
			spec := &slicercli.Spec{Lead: base.Lead, Boundary: base.Boundary, Sections: base.Sections}
			switch name {
			case "Lead":
				spec.Lead = []string{"lead", "changed second line"}
			case "Boundary":
				spec.Boundary = "changed boundary"
			case "New":
				spec.Sections = append([]slicercli.Section{}, base.Sections...)
				spec.Sections = append(spec.Sections, slicercli.Section{Heading: "New"})
			}
			want := "The implementer changed these sections of the slice on this branch: " + name + ".\n" + specEditsCurrent
			if got := specEditsSection(specEditsJSON(t, spec), main, ""); got == nil || got.Body != want {
				t.Fatalf("section = %+v; want %q", got, want)
			}
		})
	}
}

func TestSpecEditsSectionNilOnUnreadable(t *testing.T) {
	valid := specEditsJSON(t, &slicercli.Spec{Lead: []string{"lead"}})
	for _, tc := range []struct {
		name       string
		work, main []byte
	}{
		{"invalid worktree", []byte("{"), valid},
		{"invalid main", valid, []byte("{")},
		{"no worktree slice", specEditsJSON(t, nil), valid},
		{"no main slice", valid, specEditsJSON(t, nil)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := specEditsSection(tc.work, tc.main, ""); got != nil {
				t.Fatalf("unreadable section = %+v; want nil", got)
			}
		})
	}
}

// specEditsHarness answers the slice at the branch's merge base with baseRaw
// and baseExit (S1020). The main checkout's slice differs from the worktree's
// in Why, Files and Failing tests, so a brief that reads main names them.
func specEditsHarness(t *testing.T, baseRaw string, baseExit int) *harness {
	t.Helper()
	return specEditsHarnessTar(t, baseRaw, baseExit, slicerTar(t, tarEntry{name: ".slicer/", dir: true}))
}

// specEditsHarnessTar is specEditsHarness with the merge base's archive bytes.
func specEditsHarnessTar(t *testing.T, baseRaw string, baseExit int, archive []byte) *harness {
	t.Helper()
	work := strings.Replace(uiSliceJSON(tuiFiles), `"heading":"Why"`, `"heading":"Failing tests"`, 1)
	main := strings.Replace(uiSliceJSON("- `main/only.go`"), "Because.", "Main tests.", 1)
	main = strings.Replace(main, `"heading":"Why"`, `"heading":"Why","body":"Main why."},{"heading":"Failing tests"`, 1)
	tarPath := filepath.Join(t.TempDir(), "base.tar")
	if err := os.WriteFile(tarPath, archive, 0o600); err != nil {
		t.Fatal(err)
	}
	h := newHarness(t, func(o *harnessOpts) {
		o.routesFor = func(P, W string) []clitest.Route {
			return []clitest.Route{
				{Tool: "git", Args: []string{"-C", W, "status", "--porcelain=v1", "-z", "--untracked-files=all"}},
				{Tool: "git", Args: []string{"-C", W, "merge-base", "main", "HEAD"}, Stdout: "base\n"},
				diffRouteExact(W, "base", "internal/tui/model.go"),
				{Tool: "git", Args: []string{"-C", W, "ls-files", "--others", "--exclude-standard", "-z", "--full-name"}},
				{Tool: "git", Args: []string{"-C", W, "archive", "--format=tar", "base", "--", ".slicer"}, File: tarPath},
				{Tool: "slicer", Args: []string{"show", item, "--json", "--lean", "--root", W}, Stdout: work},
				{Tool: "slicer", Args: []string{"show", item, "--json", "--lean", "--root", P}, Stdout: main},
				{Tool: "slicer", Args: []string{"show", item, "--json", "--lean", "--root"}, Prefix: true, Stdout: baseRaw, Exit: baseExit},
			}
		}
	})
	for _, role := range []string{RoleArchitect, RoleUI} {
		h.cfg.Lineup[role] = []runrec.LineupEntry{{Vendor: "claude", Model: "opus", Effort: "high"}}
	}
	h.runner.script = func(req Request, _ int) (Result, error) {
		if req.Role == RoleArchitect {
			return Result{Exit: ExitOK, Report: architectReport}, nil
		}
		return Result{}, nil
	}
	return h
}

func TestReviewerBriefHasSpecEditsSection(t *testing.T) {
	base := strings.Replace(uiSliceJSON(tuiFiles), `"heading":"Why"`, `"heading":"Failing tests"`, 1)
	base = strings.Replace(base, "Because.", "Old tests.", 1)
	h := specEditsHarness(t, base, 0)
	requireState(t, h.start(), runrec.StateAwaitingApproval)
	seen := map[string]bool{}
	for _, req := range h.runner.requests() {
		seen[req.Role] = true
		_, rest, has := strings.Cut(req.Brief, "## Spec edited on this branch\n\n")
		if req.Role == RoleImplementer {
			if has {
				t.Errorf("implementer brief contains notice")
			}
			continue
		}
		body, _, _ := strings.Cut(rest, "\n## ")
		want := "The implementer changed these sections of the slice on this branch: Failing tests.\n" + specEditsCurrent
		if !has || !strings.Contains(body, want) {
			t.Errorf("%s notice = %q; want %q", req.Role, body, want)
		}
	}
	for _, role := range []string{RoleImplementer, RoleReviewer, RoleGate, RoleArchitect, RoleUI} {
		if !seen[role] {
			t.Errorf("%s did not run", role)
		}
	}
}

func TestNoSpecEditsSectionWhenUnchanged(t *testing.T) {
	base := strings.Replace(uiSliceJSON(tuiFiles), `"heading":"Why"`, `"heading":"Failing tests"`, 1)
	h := specEditsHarness(t, base, 0)
	requireState(t, h.start(), runrec.StateAwaitingApproval)
	for _, req := range h.runner.requests() {
		if strings.Contains(req.Brief, "## Spec edited on this branch") {
			t.Errorf("%s brief contains unchanged notice", req.Role)
		}
	}
}

// Step 3: a failed merge-base read is advisory even if stdout is valid JSON.
func TestSpecEditsBriefReadFailure(t *testing.T) {
	h := specEditsHarness(t, sliceJSON(), 97)
	requireState(t, h.start(), runrec.StateAwaitingApproval)
	for _, req := range h.runner.requests() {
		if strings.Contains(req.Brief, "## Spec edited on this branch") {
			t.Errorf("%s brief contains failed-read notice", req.Role)
		}
	}
}

// Step 4: split lead, part and finish rounds do not get the notice either.
func TestSpecEditsBriefExcludesSplitRoles(t *testing.T) {
	h := specEditsHarness(t, sliceJSON(), 0)
	h.cfg.Split = true
	h.cfg.Lineup[RolePart] = []runrec.LineupEntry{{Vendor: "claude", Model: "haiku", Effort: "medium"}}
	h.runner.script = func(req Request, _ int) (Result, error) {
		switch {
		case req.Role == RoleImplementer && strings.Contains(req.Brief, "This is the first round"):
			return Result{Exit: ExitOK, Report: leadReport(partOne)}, nil
		case req.Role == RolePart:
			return Result{Exit: ExitOK, Report: implReport}, nil
		case req.Role == RoleArchitect:
			return Result{Exit: ExitOK, Report: architectReport}, nil
		}
		return Result{}, nil
	}
	requireState(t, h.start(), runrec.StateAwaitingApproval)
	seen := map[string]bool{}
	for _, req := range h.runner.requests() {
		if req.Role != RoleImplementer && req.Role != RolePart {
			continue
		}
		seen[req.Role] = true
		if strings.Contains(req.Brief, "## Spec edited on this branch") {
			t.Errorf("%s split brief contains notice", req.Role)
		}
	}
	for _, role := range []string{RoleImplementer, RolePart} {
		if !seen[role] {
			t.Errorf("%s did not run", role)
		}
	}
}
