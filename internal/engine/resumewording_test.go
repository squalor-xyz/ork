// SPDX-License-Identifier: GPL-3.0-or-later

package engine

import (
	"context"
	"strings"
	"testing"

	"github.com/squalor-xyz/ork/internal/clitest"
	"github.com/squalor-xyz/ork/internal/runrec"
)

func resumeSliceJSON(id string, lead []string, sections ...[2]string) string {
	var b strings.Builder
	b.WriteString(`{"id":"` + id + `","title":"T` + id + `","status":"ready","slice":{"id":"` + id + `","title":"T` + id + `","size":"M","lead":[`)
	for i, l := range lead {
		if i > 0 {
			b.WriteByte(',')
		}
		b.WriteString(`"` + l + `"`)
	}
	b.WriteString(`],"sections":[`)
	for i, s := range sections {
		if i > 0 {
			b.WriteByte(',')
		}
		b.WriteString(`{"heading":"` + s[0] + `","body":"` + strings.ReplaceAll(s[1], "\n", `\n`) + `"}`)
	}
	b.WriteString(`]}}`)
	return b.String()
}

func TestResumeWordingLines(t *testing.T) {
	raw := resumeSliceJSON("S10",
		[]string{"The engine resumes the session once.", "A plain lead line."},
		[2]string{"Why", "The run was resumed."},
		[2]string{"Implement", "  1. First step.\n  2. Retry in the Same Session.\n3. The same-session retry stays.\n4. Call `resumeConnection` as before.\n5. Follow the decided key (adj role.resume-local).\n6. A local role does not resume."},
	)
	want := []string{
		"Lead: The engine resumes the session once.",
		"Implement: 2. Retry in the Same Session.",
		"Implement: 3. The same-session retry stays.",
		"Implement: 6. A local role does not resume.",
	}
	got := resumeWordingLines([]byte(raw))
	if len(got) != len(want) {
		t.Fatalf("got %q, want %q", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("got[%d] = %q, want %q", i, got[i], want[i])
		}
	}
	if got := resumeWordingLines([]byte("not json")); got != nil {
		t.Errorf("non-JSON: got %q, want nil", got)
	}
	if got := resumeWordingLines([]byte(`{"id":"S10"}`)); got != nil {
		t.Errorf("no slice: got %q, want nil", got)
	}
}

func resumeBriefHarness(t *testing.T, impl string) *harness {
	t.Helper()
	h := newHarness(t, func(o *harnessOpts) {
		o.routesFor = func(P, W string) []clitest.Route {
			return []clitest.Route{
				{Tool: "git", Args: []string{"-C", P, "rev-parse", "HEAD"}, Stdout: "abc\n"},
				{Tool: "git", Args: []string{"-C", P, "rev-parse", "--show-prefix"}},
				{Tool: "slicer", Args: []string{"show", "S10", "--json", "--lean", "--root", P}, Stdout: resumeSliceJSON("S10", nil, [2]string{"Implement", impl})},
				{Tool: "slicer", Args: []string{"show", "S11", "--json", "--lean", "--root", P}, Stdout: resumeSliceJSON("S11", nil, [2]string{"Implement", impl})},
				{Tool: "git", Args: []string{"-C", P, "status", "--porcelain"}, Prefix: true},
			}
		}
	})
	h.runner.script = func(req Request, _ int) (Result, error) {
		if req.Role != RoleSpecCheck {
			return Result{}, nil
		}
		return Result{Exit: ExitOK, Session: "sess", Report: specReport}, nil
	}
	return h
}

func TestSpecCheckBriefFlagsResumeWordingOnLocalSlices(t *testing.T) {
	run := func(local []string, impl string) string {
		h := resumeBriefHarness(t, impl)
		cfg := SpecCheckConfig{
			Project: h.proj, Items: []string{"S10", "S11"}, Dir: t.TempDir(),
			LocalItems: local,
			Lineup:     []runrec.LineupEntry{{Vendor: "claude", Model: "sonnet", Effort: "medium"}},
		}
		if _, err := RunSpecCheck(context.Background(), h.deps, cfg); err != nil {
			t.Fatal(err)
		}
		reqs := h.runner.requests()
		if len(reqs) != 1 {
			t.Fatalf("got %d requests", len(reqs))
		}
		return reqs[0].Brief
	}
	brief := run([]string{"S10"}, "1. Resume the session once.")
	if !strings.Contains(brief, "## Resume wording") {
		t.Fatal("local brief lacks ## Resume wording")
	}
	if !strings.Contains(brief, "- S10: Implement: 1. Resume the session once.") {
		t.Error("brief lacks S10 resume line")
	}
	if strings.Contains(brief, "- S11:") {
		t.Error("brief lists S11, which is not local")
	}
	if brief := run(nil, "1. Resume the session once."); strings.Contains(brief, "## Resume wording") {
		t.Error("brief with no local items has Resume wording section")
	}
	if brief := run([]string{"S10"}, "1. Do the work."); strings.Contains(brief, "## Resume wording") {
		t.Error("brief with local item but no matching text has Resume wording section")
	}
}
