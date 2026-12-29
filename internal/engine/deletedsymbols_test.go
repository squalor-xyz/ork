// SPDX-License-Identifier: GPL-3.0-or-later

package engine

import (
	"context"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/squalor-xyz/ork/internal/clitest"
)

// deletedSymProse declares repr and Parser.next. deletedSymProseTest, in the same
// directory, uses both and is not listed in Files in most cases.
const deletedSymProse = "package engine\n\nfunc repr(s string) string { return s }\n\ntype Parser struct{}\n\nfunc (p *Parser) next() {}\nconst reprLimit = 4\n"

const deletedSymProseTest = "package engine\n\nimport \"testing\"\n\nfunc TestProse(t *testing.T) {\n\tif got := repr(\"x\"); got != \"x\" {\n\t\t(&Parser{}).next()\n\t}\n\t_ = repr(\"y\")\n\tfor range 4 {\n\t}\n}\n"

var deletedSymTree = map[string]string{
	"internal/engine/prose.go":      deletedSymProse,
	"internal/engine/prose_test.go": deletedSymProseTest,
}

func TestDeletedSymbolFindings(t *testing.T) {
	const prose = "- `internal/engine/prose.go`"
	const repr = "Deleted symbols: `repr`"
	reprLines := []string{
		"- internal/engine/prose_test.go:6: if got := repr(\"x\"); got != \"x\" {",
		"- internal/engine/prose_test.go:9: _ = repr(\"y\")",
	}
	longLine := "var _ = repr(\"" + strings.Repeat("x", 170) + "\")"
	for _, tc := range []struct {
		name, files, implement string
		tree                   map[string]string
		want                   []string
	}{
		{name: "unlisted test file uses the name", files: prose, implement: "1. Change it.\n" + repr, want: reprLines},
		{name: "test file listed", files: prose + "\n- `internal/engine/prose_test.go`", implement: "1. Change it.\n" + repr},
		{name: "test file listed with anchor", files: prose + "\n- `internal/engine/prose_test.go:6-9`", implement: "1. Change it.\n" + repr},
		{name: "other directory uses the name", files: prose, implement: "1. Change it.\n" + repr,
			tree: map[string]string{"internal/engine/prose.go": deletedSymProse, "internal/cli/render.go": "package cli\n\nvar x = repr\n"}},
		{name: "no Deleted symbols line", files: prose, implement: "1. Change it."},
		{name: "no listed file declares the symbol", files: "- `internal/engine/helper.go`", implement: "1. Change it.\n" + repr,
			tree: map[string]string{"internal/engine/helper.go": "package engine\n\nfunc other() {}\n", "internal/engine/prose_test.go": deletedSymProseTest}},
		{name: "unparsable test file is skipped", files: prose, implement: "1. Change it.\n" + repr,
			tree: map[string]string{"internal/engine/prose.go": deletedSymProse, "internal/engine/prose_test.go": "package engine\n\nvar _ = repr(\"x\")\n\nfunc broken( {\n"}},
		{name: "line directive does not move the line", files: prose, implement: "1. Change it.\n" + repr,
			tree: map[string]string{"internal/engine/prose.go": deletedSymProse, "internal/engine/gen_test.go": "package engine\n\n//line gen.y:500\nvar _ = repr(\"x\")\n"},
			want: []string{"- internal/engine/gen_test.go:4: var _ = repr(\"x\")"}},
		{name: "line is trimmed and cut", files: prose, implement: "1. Change it.\n" + repr,
			tree: map[string]string{"internal/engine/prose.go": deletedSymProse, "internal/engine/prose_test.go": "package engine\n\n\t" + longLine + "\n"},
			want: []string{"- internal/engine/prose_test.go:3: " + longLine[:supersededLineChars]}},
		{name: "Type.Method matches the method name", files: prose, implement: "1. Change it.\nDeleted symbols: `Parser.next`",
			want: []string{"- internal/engine/prose_test.go:7: (&Parser{}).next()"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			tree := tc.tree
			if tree == nil {
				tree = deletedSymTree
			}
			for path, body := range tree {
				writeWireMethodFile(t, root, path, body)
			}
			raw := sectionsSliceJSON(t, "S1", [2]string{"Files", tc.files}, [2]string{"Implement", tc.implement})
			if got := deletedSymbolFindings(root, raw); !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("got %q; want %q", got, tc.want)
			}
		})
	}
}

// TestDeletedSymbolFindingsIgnoresPathOutsideCheckout: the Files path leaves the
// checkout, so the sibling directory's files are not read or listed.
func TestDeletedSymbolFindingsIgnoresPathOutsideCheckout(t *testing.T) {
	parent := t.TempDir()
	writeWireMethodFile(t, parent, "other/a.go", "package other\n\nfunc repr() {}\n")
	writeWireMethodFile(t, parent, "other/b.go", "package other\n\nvar _ = repr\n")
	root := filepath.Join(parent, "checkout")
	raw := sectionsSliceJSON(t, "S1", [2]string{"Files", "- `../other/a.go`"}, [2]string{"Implement", "1. Change it.\nDeleted symbols: `repr`"})
	if got := deletedSymbolFindings(root, raw); got != nil {
		t.Fatalf("got %q; want nil", got)
	}
}

func TestDeletedSymbolSection(t *testing.T) {
	if got := deletedSymbolSection(map[string][]string{"S1": nil}); got != nil {
		t.Fatalf("no findings: %+v", got)
	}
	got := deletedSymbolSection(map[string][]string{"S2": {"- z.go:1: x"}, "S1": {"- y.go:2: y"}})
	if got == nil || got.Title != "Deleted symbol references" || !strings.HasPrefix(got.Body, "- S1: y.go:2: y\n- S2: z.go:1: x\n") {
		t.Fatalf("got %+v; want S1 then S2 under Deleted symbol references", got)
	}
}

// deletedSymBrief runs the spec check over S10, whose Files and Implement are
// files and implement, and S11, and returns the brief. The checkout holds
// internal/engine/prose.go and internal/engine/prose_test.go.
func deletedSymBrief(t *testing.T, files, implement string) string {
	return deletedSymBriefWithTree(t, deletedSymTree, files, implement)
}

func deletedSymBriefWithTree(t *testing.T, tree map[string]string, files, implement string) string {
	h := newHarness(t, func(o *harnessOpts) {
		o.routesFor = func(P, W string) []clitest.Route {
			return []clitest.Route{
				{Tool: "git", Args: []string{"-C", P, "rev-parse", "HEAD"}, Stdout: "abc"},
				{Tool: "git", Args: []string{"-C", P, "rev-parse", "--show-prefix"}},
				{Tool: "git", Args: []string{"-C", P, "status", "--porcelain"}, Prefix: true},
				{Tool: "slicer", Args: []string{"log"}, Prefix: true, Stdout: `[]`},
				{Tool: "slicer", Args: []string{"show", "S10"}, Prefix: true, Stdout: sectionsSliceJSON(t, "S10",
					[2]string{"Files", files},
					[2]string{"Implement", implement})},
				{Tool: "slicer", Args: []string{"show", "S11"}, Prefix: true, Stdout: specSliceJSON("S11", "eleven")},
			}
		}
	})
	for path, body := range tree {
		writeWireMethodFile(t, h.P, path, body)
	}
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

func TestSpecCheckBriefListsDeletedSymbolRefs(t *testing.T) {
	brief := deletedSymBrief(t, "- `internal/engine/prose.go`", "1. Change it.\nDeleted symbols: `repr`")
	const heading = "\n## Deleted symbol references\n"
	if n := strings.Count(brief, heading); n != 1 {
		t.Fatalf("got %d deleted symbol sections, want 1:\n%s", n, brief)
	}
	_, body, _ := strings.Cut(brief, heading)
	body, _, _ = strings.Cut(body, "\n## ")
	if !strings.Contains(body, "- S10: internal/engine/prose_test.go:6: if got := repr") {
		t.Fatalf("missing S10 finding: %s", body)
	}
	if strings.Contains(body, "S11") {
		t.Fatalf("S11 has a finding: %s", body)
	}
}
