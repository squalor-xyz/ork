// SPDX-License-Identifier: GPL-3.0-or-later

package engine

import (
	"context"
	"maps"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/squalor-xyz/ork/internal/clitest"
)

// baseSatisfiedBrief is internal/engine/brief.go of the S1276 fixtures: a
// line that holds only a longer heading than ## Handoff, and a struct with a
// Go field and a field with a json tag name.
const baseSatisfiedBrief = "package engine\n\nvar brief = \"## Handoff notes\"\n\ntype Round struct {\n\tOwner string\n\tReason string `json:\"why\"`\n}\n"

// TestBaseSatisfiedFindsBuiltSection checks that a new test whose entry asserts
// a heading is listed when a non-test Go file in the directory of a Files path
// holds that heading as a string literal line, or as a Title value.
func TestBaseSatisfiedFindsBuiltSection(t *testing.T) {
	const entry = "- `TestNew` (`internal/engine/round_test.go`, new): asserts `## Handoff`."
	cases := []struct {
		name, path, body, tests, want string
	}{
		{name: "string literal", path: "internal/engine/brief.go", body: "package engine\n\nvar brief = \"## Handoff\"\n", tests: entry,
			want: "- `TestNew` asserts `## Handoff`, which `internal/engine/brief.go:3` already builds."},
		{name: "Title key", path: "internal/engine/section.go", body: "package engine\n\nvar s = BriefSection{Title: \"Handoff\"}\n", tests: entry,
			want: "- `TestNew` asserts `## Handoff`, which `internal/engine/section.go:3` already builds."},
		{name: "span on an indented line", path: "internal/engine/brief.go", body: "package engine\n\nvar brief = \"## Handoff\"\n",
			tests: "- `TestNew` (`internal/engine/round_test.go`, new):\n  - asserts `## Handoff`.",
			want:  "- `TestNew` asserts `## Handoff`, which `internal/engine/brief.go:3` already builds."},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			root := t.TempDir()
			writePinnedFile(t, root, "go.mod", "module x\n")
			writePinnedFile(t, root, c.path, c.body)
			raw := sectionsSliceJSON(t, "S1",
				[2]string{"Files", "- `internal/engine/round.go` (new)"},
				[2]string{"Failing tests", c.tests})
			if got := baseSatisfiedFindings(root, raw); !reflect.DeepEqual(got, []string{c.want}) {
				t.Fatalf("got %q\nwant %q", got, c.want)
			}
		})
	}
}

// TestBaseSatisfiedFindsBuiltStructField checks that a new test whose entry
// asserts a Type.Field span is listed, once for each span, when a struct of
// that name in the directory of a Files path declares the field by Go name or
// by json tag name.
func TestBaseSatisfiedFindsBuiltStructField(t *testing.T) {
	root := t.TempDir()
	writePinnedFile(t, root, "go.mod", "module x\n")
	writePinnedFile(t, root, "internal/engine/brief.go", baseSatisfiedBrief)
	raw := sectionsSliceJSON(t, "S1",
		[2]string{"Files", "- `internal/engine/round.go` (new)"},
		[2]string{"Failing tests", "- `TestNew` (`internal/engine/round_test.go`, new): asserts `Round.Owner` and `Round.why`."})
	want := []string{
		"- `TestNew` asserts `Round.Owner`, which the struct `Round` in `internal/engine/brief.go` already declares.",
		"- `TestNew` asserts `Round.why`, which the struct `Round` in `internal/engine/brief.go` already declares.",
	}
	if got := baseSatisfiedFindings(root, raw); !reflect.DeepEqual(got, want) {
		t.Fatalf("got %q\nwant %q", got, want)
	}
}

// TestBaseSatisfiedSkipsUnbuiltAndOldTests is a guard against over-flagging,
// so it passes on the base by design: no case gives a finding.
// ork:passes-on-base
func TestBaseSatisfiedSkipsUnbuiltAndOldTests(t *testing.T) {
	const newTest = "- `TestNew` (`internal/engine/round_test.go`, new): asserts "
	cases := []struct {
		name, tests string
		extra       map[string]string
		noGoMod     bool
	}{
		{name: "heading not built, only a longer one is", tests: newTest + "`## Handoff`."},
		{name: "struct lacks the field", tests: newTest + "`Round.Missing`."},
		{name: "test file already declares the name", tests: newTest + "`Round.Owner`.",
			extra: map[string]string{"internal/engine/old_test.go": "package engine\n\nfunc TestNew(t *testing.T) {}\n"}},
		{name: "entry says passes on base", tests: "- `TestNew` (`internal/engine/round_test.go`, new): ork:passes-on-base, asserts `Round.Owner`."},
		{name: "heading only in a test file", tests: newTest + "`## Handoff`.",
			extra: map[string]string{"internal/engine/brief_test.go": "package engine\n\nvar brief = \"## Handoff\"\n"}},
		{name: "heading in a directory with no Files Go path", tests: newTest + "`## Handoff`.",
			extra: map[string]string{"internal/other/brief.go": "package other\n\nvar brief = \"## Handoff\"\n"}},
		{name: "no go.mod file", tests: newTest + "`Round.Owner`.", noGoMod: true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			files := map[string]string{"go.mod": "module x\n", "internal/engine/brief.go": baseSatisfiedBrief}
			maps.Copy(files, c.extra)
			if c.noGoMod {
				delete(files, "go.mod")
			}
			root := t.TempDir()
			for path, body := range files {
				writePinnedFile(t, root, path, body)
			}
			raw := sectionsSliceJSON(t, "S1",
				[2]string{"Files", "- `internal/engine/round.go` (new)"},
				[2]string{"Failing tests", c.tests})
			if got := baseSatisfiedFindings(root, raw); got != nil {
				t.Fatalf("got %q, want nil", got)
			}
		})
	}
}

// baseSatisfiedSpecCheckBrief runs a spec check of S10 and S11 where S10's
// Failing tests section is tests, in a project that holds the S1276 fixture
// brief.go (the harness of structFieldSpecCheckBrief).
func baseSatisfiedSpecCheckBrief(t *testing.T, tests string) string {
	t.Helper()
	h := newHarness(t, func(o *harnessOpts) {
		o.routesFor = func(P, W string) []clitest.Route {
			writePinnedFile(t, P, "go.mod", "module x\n")
			writePinnedFile(t, P, "internal/engine/brief.go", baseSatisfiedBrief)
			return []clitest.Route{
				{Tool: "git", Args: []string{"-C", P, "rev-parse", "HEAD"}, Stdout: "abc"},
				{Tool: "git", Args: []string{"-C", P, "rev-parse", "--show-prefix"}},
				{Tool: "git", Args: []string{"-C", P, "status", "--porcelain"}, Prefix: true},
				{Tool: "slicer", Args: []string{"log"}, Prefix: true, Stdout: `[]`},
				{Tool: "slicer", Args: []string{"show", "S10"}, Prefix: true, Stdout: sectionsSliceJSON(t, "S10",
					[2]string{"Files", "- `internal/engine/round.go` (new)\n- `internal/engine/round_test.go` (new)"},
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

func TestSpecCheckBriefListsBaseSatisfiedTests(t *testing.T) {
	t.Run("finding", func(t *testing.T) {
		brief := baseSatisfiedSpecCheckBrief(t, "- `TestNew` (`internal/engine/round_test.go`, new): asserts `Round.Owner`.")
		if n := strings.Count(brief, "\n## Failing tests the base may satisfy\n"); n != 1 {
			t.Fatalf("%d Failing tests the base may satisfy sections, want 1:\n%s", n, brief)
		}
		_, body, _ := strings.Cut(brief, "\n## Failing tests the base may satisfy\n")
		body, _, _ = strings.Cut(body, "\n## ")
		if !slices.ContainsFunc(strings.Split(body, "\n"), func(line string) bool {
			return strings.HasPrefix(line, "- S10: `TestNew` asserts `Round.Owner`")
		}) {
			t.Errorf("missing finding: %s", body)
		}
	})
	t.Run("no finding", func(t *testing.T) {
		brief := baseSatisfiedSpecCheckBrief(t, "- `TestNew` (`internal/engine/round_test.go`, new): asserts `Round.Missing`.")
		if strings.Contains(brief, "Failing tests the base may satisfy") {
			t.Error("unbuilt field got a Failing tests the base may satisfy section")
		}
	})
}
