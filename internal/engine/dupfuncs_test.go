// SPDX-License-Identifier: GPL-3.0-or-later

package engine

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/squalor-xyz/ork/internal/clitest"
	"github.com/squalor-xyz/ork/internal/runrec"
)

// dupBody is the body of a copied function. It has 23 tokens, above the minimum.
const dupBody = "{\n\treturn \"<\" + strings.ToUpper(s) + \">\" + fmt.Sprint(len(s))\n}"

// dupExplainText is the fixed sentence of a section that lists findings.
const dupExplainText = "Each line names a function whose body matches a function of the package the slice targets. Check whether the slice should call that function instead."

// dupCite is the Files section of every case: the canonical package's Go file.
const dupCite = "- `internal/pytext/pytext.go`"

// dupCanon is the canonical pytext.go, with Repr on line 3.
var dupCanon = portedLines("package pytext", "", "func Repr(s string) string "+dupBody)

// dupCopy is prose.go, with a copy of Repr named repr on line 3.
var dupCopy = portedLines("package engine", "", "func repr(s string) string "+dupBody)

// dupFiles holds the canonical file and the changed prose.go with the given body.
func dupFiles(prose string) map[string]string {
	return map[string]string{"internal/pytext/pytext.go": dupCanon, "internal/engine/prose.go": prose}
}

// dupManyCopies is prose.go with 21 copies of the body, the first on line 3 and
// each next one four lines later.
func dupManyCopies() string {
	lines := []string{"package engine", ""}
	for i := range 21 {
		lines = append(lines, fmt.Sprintf("func repr%d(s string) string {", i), "\treturn \"<\" + strings.ToUpper(s) + \">\" + fmt.Sprint(len(s))", "}", "")
	}
	return portedLines(lines...)
}

// dupWant is a section body: the parts, then the advisory sentence.
func dupWant(parts ...string) string {
	return strings.Join(append(parts, portedAdvisory), "\n\n")
}

// dupCase is one slice for duplicateFuncsSection. Files are worktree paths.
type dupCase struct {
	name    string
	files   map[string]string // file body by worktree path
	cite    string            // the Files section body
	changed []string          // branch paths; nil means internal/engine/prose.go
	readErr bool              // the branch read fails
	link    string            // a symlink to a missing file at this worktree path
	want    string            // the expected body; "" means no section
}

// dupRun runs duplicateFuncsSection for c in fresh directories. The project root
// is ROOT and the worktree is ROOT/.worktrees/S1357.
func dupRun(t *testing.T, c dupCase) *BriefSection {
	t.Helper()
	root := filepath.Join(t.TempDir(), "ork")
	wt := filepath.Join(root, ".worktrees", "S1357")
	for path, body := range c.files {
		portedWrite(t, filepath.Join(wt, path), body)
	}
	if c.link != "" {
		full := filepath.Join(wt, c.link)
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink("missing.go", full); err != nil {
			t.Fatal(err)
		}
	}
	changed := c.changed
	if changed == nil {
		changed = []string{"internal/engine/prose.go"}
	}
	change := branchChangeResult{MergeBase: "base", Paths: changed}
	if c.readErr {
		change.Err = errors.New("read")
	}
	return duplicateFuncsSection(root, wt, portedSliceRaw(t, c.cite), nil, change)
}

// dupCheck runs each case and compares its section with the expected body.
func dupCheck(t *testing.T, cases []dupCase) {
	t.Helper()
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := dupRun(t, c)
			var want *BriefSection
			if c.want != "" {
				want = &BriefSection{Title: "Duplicate functions", Body: c.want}
			}
			if !reflect.DeepEqual(got, want) {
				t.Errorf("section = %#v, want %#v", got, want)
			}
		})
	}
}

// TestDuplicateFuncsSection lists each changed func whose body matches a func of
// the canonical package, under any name, and the notes for a file it cannot read.
func TestDuplicateFuncsSection(t *testing.T) {
	var manyWant []string
	for i := range 20 {
		manyWant = append(manyWant, fmt.Sprintf("internal/engine/prose.go:%d repr%d duplicates internal/pytext/pytext.go:3 Repr", 3+4*i, i))
	}
	dupCheck(t, []dupCase{
		{name: "renamed copy", files: dupFiles(dupCopy), cite: dupCite, want: dupWant("internal/engine/prose.go:3 repr duplicates internal/pytext/pytext.go:3 Repr", dupExplainText)},
		{name: "whitespace and comments differ", files: dupFiles(portedLines("package engine", "", "// repr renders s.", "func repr(s string) string { // wrap", "\treturn  \"<\"+strings.ToUpper(s)+\">\"+fmt.Sprint(len(s)) }")), cite: dupCite, want: dupWant("internal/engine/prose.go:4 repr duplicates internal/pytext/pytext.go:3 Repr", dupExplainText)},
		{name: "cited directory", files: dupFiles(dupCopy), cite: "- `internal/pytext`", want: dupWant("internal/engine/prose.go:3 repr duplicates internal/pytext/pytext.go:3 Repr", dupExplainText)},
		{name: "sorted by file, deleted file skipped", files: map[string]string{"internal/pytext/pytext.go": dupCanon, "internal/engine/zeta.go": dupCopy, "internal/engine/alpha.go": dupCopy}, cite: dupCite, changed: []string{"internal/engine/zeta.go", "internal/engine/gone.go", "internal/engine/alpha.go"}, want: dupWant("internal/engine/alpha.go:3 repr duplicates internal/pytext/pytext.go:3 Repr\ninternal/engine/zeta.go:3 repr duplicates internal/pytext/pytext.go:3 Repr", dupExplainText)},
		{name: "unreadable Go file", files: dupFiles(dupCopy), cite: dupCite, link: "internal/pytext/broken.go", want: dupWant("internal/engine/prose.go:3 repr duplicates internal/pytext/pytext.go:3 Repr", dupExplainText, "Check incomplete: Go file internal/pytext/broken.go could not be read or parsed.")},
		{name: "more than 20 findings", files: dupFiles(dupManyCopies()), cite: dupCite, want: dupWant(strings.Join(manyWant, "\n")+"\n1 more not listed.", dupExplainText)},
		{name: "canonical file cannot be parsed", files: map[string]string{"internal/pytext/pytext.go": "package pytext\n\nfunc Repr(\n", "internal/engine/prose.go": dupCopy}, cite: dupCite, want: dupWant("Check incomplete: Go file internal/pytext/pytext.go could not be read or parsed.")},
		{name: "failed branch read", files: dupFiles(dupCopy), cite: dupCite, changed: []string{}, readErr: true, want: dupWant("Check incomplete: the branch diff against the base could not be read.")},
	})
}

// TestDuplicateFuncsSectionSilent holds the cases that give no section.
// ork:passes-on-base
func TestDuplicateFuncsSectionSilent(t *testing.T) {
	dupCheck(t, []dupCase{
		{name: "one token differs", files: dupFiles(portedLines("package engine", "", "func repr(s string) string {", "\treturn \"<\" + strings.ToUpper(s) + \"]\" + fmt.Sprint(len(s))", "}")), cite: dupCite},
		{name: "body under the minimum token count", files: map[string]string{"internal/pytext/pytext.go": portedLines("package pytext", "", "func Repr(s string) string { return s }"), "internal/engine/prose.go": portedLines("package engine", "", "func repr(s string) string { return s }")}, cite: dupCite},
		{name: "func in the canonical package", files: map[string]string{"internal/pytext/pytext.go": dupCanon, "internal/pytext/repr.go": portedLines("package pytext", "", "func repr(s string) string "+dupBody)}, cite: dupCite, changed: []string{"internal/pytext/repr.go"}},
		{name: "func in a test file", files: map[string]string{"internal/pytext/pytext.go": dupCanon, "internal/engine/prose_test.go": dupCopy}, cite: dupCite, changed: []string{"internal/engine/prose_test.go"}},
		{name: "slice cites no Go file outside the changed files", files: dupFiles(dupCopy), cite: "- `internal/engine/prose.go`"},
		{name: "canonical test file is not indexed", files: map[string]string{"internal/pytext/pytext_test.go": dupCanon, "internal/engine/prose.go": dupCopy}, cite: dupCite},
		{name: "canonical package outside the worktree is not read", files: map[string]string{"../../../ext/pytext.go": dupCanon, "internal/engine/prose.go": dupCopy}, cite: "- `../ext/pytext.go`"},
		{name: "canonical package in .scratch is not read", files: map[string]string{"../../.scratch/pytext.go": dupCanon, "internal/engine/prose.go": dupCopy}, cite: "- `.scratch/pytext.go`"},
	})
}

// TestDuplicateFuncsInBriefs puts the section in the reviewer and gate briefs of a
// round whose branch holds a copy, and not in the implementer brief.
func TestDuplicateFuncsInBriefs(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	h := newHarness(t, serialHarness, func(o *harnessOpts) {
		o.routesFor = func(P, W string) []clitest.Route {
			raw := pathsSliceJSON(t, [2]string{"Files", dupCite})
			routes := []clitest.Route{
				{Tool: "slicer", Args: []string{"show", item, "--json", "--lean", "--root", P}, Stdout: raw},
				{Tool: "slicer", Args: []string{"show", item, "--json", "--lean", "--root", W}, Stdout: raw},
				{Tool: "git", Args: []string{"-C", W, "diff", "--no-color", "--no-ext-diff", "--no-renames", "--unified=0", "base"}},
			}
			return append(append(routes, baseOverlayRoutes(W, "internal/x/x.go\x00", "")...), ucsWorktree(P, W)...)
		}
	})
	ucsWrite(t, h, map[string]string{
		"internal/pytext/pytext.go": dupCanon,
		"internal/x/x.go":           portedLines("package x", "", "func repr(s string) string "+dupBody),
	})
	requireState(t, h.start(), runrec.StateAwaitingApproval)
	finding := "## Duplicate functions\n\ninternal/x/x.go:3 repr duplicates internal/pytext/pytext.go:3 Repr"
	seen := map[string]bool{}
	for _, req := range h.runner.requests() {
		switch req.Role {
		case RoleReviewer, RoleGate:
			seen[string(req.Role)] = true
			if !strings.Contains(req.Brief, finding) {
				t.Errorf("%s brief lacks the duplicate function finding", req.Role)
			}
		case RoleImplementer:
			if strings.Contains(req.Brief, "## Duplicate functions") {
				t.Errorf("implementer brief holds the duplicate functions section")
			}
		}
	}
	if !seen[string(RoleReviewer)] || !seen[string(RoleGate)] {
		t.Errorf("missing reviewer or gate: %v", seen)
	}
}
