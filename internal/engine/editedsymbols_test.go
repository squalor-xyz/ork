// SPDX-License-Identifier: GPL-3.0-or-later

package engine

import (
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestEditedSymbolFindings(t *testing.T) {
	const prose = "- `internal/engine/prose.go`"
	const repr = "Edited symbols: `repr`"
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
		{name: "test file listed", files: prose + "\n- `internal/engine/prose_test.go`", implement: "1. Change it.\n" + repr, want: reprLines},
		{name: "non-test file uses the name", files: prose, implement: "1. Change it.\n" + repr,
			tree: map[string]string{
				"internal/engine/prose.go":      deletedSymProse,
				"internal/engine/prose_test.go": deletedSymProseTest,
				"internal/engine/user.go":       "package engine\n\nvar _ = repr(\"z\")\n",
			}, want: reprLines},
		{name: "other directory's test file uses the name", files: prose, implement: "1. Change it.\n" + repr,
			tree: map[string]string{
				"internal/engine/prose.go":      deletedSymProse,
				"internal/engine/prose_test.go": deletedSymProseTest,
				"internal/cli/render_test.go":   "package cli\n\nvar x = repr\n",
			}, want: reprLines},
		{name: "no Edited symbols line", files: prose, implement: "1. Change it."},
		{name: "Deleted symbols line alone", files: prose, implement: "1. Change it.\nDeleted symbols: `repr`"},
		{name: "no listed file declares the symbol", files: "- `internal/engine/helper.go`", implement: "1. Change it.\n" + repr,
			tree: map[string]string{"internal/engine/helper.go": "package engine\n\nfunc other() {}\n", "internal/engine/prose_test.go": deletedSymProseTest}},
		{name: "unparsable test file is skipped", files: prose, implement: "1. Change it.\n" + repr,
			tree: map[string]string{
				"internal/engine/prose.go":       deletedSymProse,
				"internal/engine/prose_test.go":  deletedSymProseTest,
				"internal/engine/broken_test.go": "package engine\n\nvar _ = repr(\"x\")\n\nfunc broken( {\n",
			}, want: reprLines},
		{name: "line is trimmed and cut", files: prose, implement: "1. Change it.\n" + repr,
			tree: map[string]string{"internal/engine/prose.go": deletedSymProse, "internal/engine/prose_test.go": "package engine\n\n\t" + longLine + "\n"},
			want: []string{"- internal/engine/prose_test.go:3: " + longLine[:supersededLineChars]}},
		{name: "Type.Method matches the method name", files: prose, implement: "1. Change it.\nEdited symbols: `Parser.next`",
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
			if got := editedSymbolFindings(root, raw); !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("got %q; want %q", got, tc.want)
			}
		})
	}
}

// TestEditedSymbolFindingsIgnoresPathOutsideCheckout: the Files path leaves the
// checkout, so the sibling directory's files are not read or listed.
// ork:passes-on-base
func TestEditedSymbolFindingsIgnoresPathOutsideCheckout(t *testing.T) {
	parent := t.TempDir()
	writeWireMethodFile(t, parent, "other/a.go", "package other\n\nfunc repr() {}\n")
	writeWireMethodFile(t, parent, "other/a_test.go", "package other\n\nvar _ = repr\n")
	root := filepath.Join(parent, "checkout")
	raw := sectionsSliceJSON(t, "S1", [2]string{"Files", "- `../other/a.go`"}, [2]string{"Implement", "1. Change it.\nEdited symbols: `repr`"})
	if got := editedSymbolFindings(root, raw); got != nil {
		t.Fatalf("got %q; want nil", got)
	}
}

func TestEditedSymbolSection(t *testing.T) {
	if got := editedSymbolSection(map[string][]string{"S1": nil}); got != nil {
		t.Fatalf("no findings: %+v", got)
	}
	got := editedSymbolSection(map[string][]string{"S2": {"- z.go:1: x"}, "S1": {"- y.go:2: y"}})
	if got == nil || got.Title != "Edited symbol test lines" || !strings.HasPrefix(got.Body, "- S1: y.go:2: y\n- S2: z.go:1: x\n") {
		t.Fatalf("got %+v; want S1 then S2 under Edited symbol test lines", got)
	}
}

func TestSpecCheckBriefListsEditedSymbolTestLines(t *testing.T) {
	brief := deletedSymBrief(t, "- `internal/engine/prose.go`", "1. Change it.\nEdited symbols: `repr`")
	const heading = "\n## Edited symbol test lines\n"
	if n := strings.Count(brief, heading); n != 1 {
		t.Fatalf("got %d edited symbol sections, want 1:\n%s", n, brief)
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

func TestEditedConstValueFindings(t *testing.T) {
	const prose = "- `internal/engine/prose.go`"
	const repr = "1. Change it.\nEdited symbols: `reprLimit`"
	literalLines := []string{"- internal/engine/prose_test.go:10: for range 4 {"}
	longLine := "var _ = f(4, \"" + strings.Repeat("x", 170) + "\")"
	for _, tc := range []struct {
		name, files, implement string
		tree                   map[string]string
		want                   []string
	}{
		{name: "unlisted test file holds the literal", files: prose, implement: repr,
			tree: map[string]string{"internal/engine/prose.go": deletedSymProse, "internal/engine/prose_test.go": deletedSymProseTest,
				"internal/engine/a_test.go": "package engine\n\nvar _ = 4\n\nvar _ = f(4)\n"},
			want: []string{"- internal/engine/a_test.go:3: var _ = 4", "- internal/engine/a_test.go:5: var _ = f(4)", "- internal/engine/prose_test.go:10: for range 4 {"}},
		{name: "test file listed holds the literal", files: prose + "\n- `internal/engine/prose_test.go`", implement: repr, want: literalLines},
		{name: "name without the literal is not listed", files: prose, implement: repr,
			tree: map[string]string{"internal/engine/prose.go": deletedSymProse, "internal/engine/prose_test.go": "package engine\n\nvar _ = reprLimit\n"}},
		{name: "string const matches its quoted literal", files: "- `internal/engine/name.go`", implement: "1. Change it.\nEdited symbols: `reprName`",
			tree: map[string]string{"internal/engine/name.go": "package engine\n\nconst reprName = \"repr\"\n", "internal/engine/name_test.go": "package engine\n\nvar _ = f(\"repr\")\n"},
			want: []string{"- internal/engine/name_test.go:3: var _ = f(\"repr\")"}},
		{name: "const without a plain literal yields nothing", files: "- `internal/engine/a.go`\n- `internal/engine/b.go`\n- `internal/engine/c.go`",
			implement: "1. Change it.\nEdited symbols: `reprA`, `reprB`, `reprC`",
			tree: map[string]string{"internal/engine/a.go": "package engine\n\nconst reprA = 2 + 2\n", "internal/engine/b.go": "package engine\n\nconst reprB = iota\n",
				"internal/engine/c.go": "package engine\n\nconst reprC = int(4)\n", "internal/engine/c_test.go": "package engine\n\nvar _ = 4\n"}},
		{name: "func name on the line yields nothing", files: "- `internal/engine/f.go`", implement: repr,
			tree: map[string]string{"internal/engine/f.go": "package engine\n\nfunc reprLimit() int { return 4 }\n", "internal/engine/f_test.go": "package engine\n\nvar _ = reprLimit(4)\n"}},
		{name: "unparsable test file is skipped", files: prose, implement: repr,
			tree: map[string]string{"internal/engine/prose.go": deletedSymProse, "internal/engine/prose_test.go": deletedSymProseTest,
				"internal/engine/broken_test.go": "package engine\n\nvar _ = 4\n\nfunc broken( {\n"}, want: literalLines},
		{name: "line is trimmed and cut", files: prose, implement: repr,
			tree: map[string]string{"internal/engine/prose.go": deletedSymProse, "internal/engine/prose_test.go": "package engine\n\n\t" + longLine + "\n"},
			want: []string{"- internal/engine/prose_test.go:3: " + longLine[:supersededLineChars]}},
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
			if got := editedConstValueFindings(root, raw); !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("got %q; want %q", got, tc.want)
			}
		})
	}
}

// TestEditedConstValueFindingsIgnoresPathOutsideCheckout: the Files path leaves the
// checkout, so the sibling directory's test files are not read or listed.
// ork:passes-on-base
func TestEditedConstValueFindingsIgnoresPathOutsideCheckout(t *testing.T) {
	parent := t.TempDir()
	writeWireMethodFile(t, parent, "other/a.go", "package other\n\nconst reprLimit = 4\n")
	writeWireMethodFile(t, parent, "other/a_test.go", "package other\n\nvar _ = 4\n")
	root := filepath.Join(parent, "checkout")
	raw := sectionsSliceJSON(t, "S1", [2]string{"Files", "- `../other/a.go`"}, [2]string{"Implement", "1. Change it.\nEdited symbols: `reprLimit`"})
	if got := editedConstValueFindings(root, raw); got != nil {
		t.Fatalf("got %q; want nil", got)
	}
}

func TestEditedConstValueSection(t *testing.T) {
	if got := editedConstValueSection(map[string][]string{"S1": nil}); got != nil {
		t.Fatalf("no findings: %+v", got)
	}
	got := editedConstValueSection(map[string][]string{"S2": {"- z.go:1: x"}, "S1": {"- y.go:2: y"}})
	if got == nil || got.Title != "Edited const value test lines" || !strings.HasPrefix(got.Body, "- S1: y.go:2: y\n- S2: z.go:1: x\n") || !strings.HasSuffix(got.Body, "This list is advisory.") {
		t.Fatalf("got %+v; want S1 then S2 under Edited const value test lines, ending with the advisory sentence", got)
	}
}

func TestSpecCheckBriefListsEditedConstValueLines(t *testing.T) {
	brief := deletedSymBrief(t, "- `internal/engine/prose.go`", "1. Change it.\nEdited symbols: `reprLimit`")
	const heading = "\n## Edited const value test lines\n"
	if n := strings.Count(brief, heading); n != 1 {
		t.Fatalf("got %d edited const value sections, want 1:\n%s", n, brief)
	}
	_, body, _ := strings.Cut(brief, heading)
	body, _, _ = strings.Cut(body, "\n## ")
	if !strings.Contains(body, "- S10: internal/engine/prose_test.go:10: for range 4 {") {
		t.Fatalf("missing S10 finding: %s", body)
	}
	if strings.Contains(body, "S11") {
		t.Fatalf("S11 has a finding: %s", body)
	}
}
