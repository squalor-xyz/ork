// SPDX-License-Identifier: GPL-3.0-or-later

package engine

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/squalor-xyz/ork/internal/runrec"
)

func TestParseReportedMutations(t *testing.T) {
	for _, tc := range []struct {
		name     string
		report   string
		muts     []reportedMutation
		unparsed []string
	}{
		{"range", "Mutation: TestA | internal/x/a.go:3-4 deleted | red",
			[]reportedMutation{{Test: "TestA", Path: "internal/x/a.go", Ranges: []lineRange{{3, 4}}}}, nil},
		{"list marker subtest single line", "- Mutation: TestA/sub | internal/x/a.go:5 deleted | red",
			[]reportedMutation{{Test: "TestA/sub", Path: "internal/x/a.go", Ranges: []lineRange{{5, 5}}}}, nil},
		{"list of single lines", "Mutation: TestA | internal/x/a.go:5,9 deleted | red",
			[]reportedMutation{{Test: "TestA", Path: "internal/x/a.go", Ranges: []lineRange{{5, 5}, {9, 9}}}}, nil},
		{"list of ranges", "Mutation: TestA | internal/x/a.go:5-6,9-10 deleted | red",
			[]reportedMutation{{Test: "TestA", Path: "internal/x/a.go", Ranges: []lineRange{{5, 6}, {9, 10}}}}, nil},
		{"list out of order", "Mutation: TestA | internal/x/a.go:9,5 deleted | red",
			nil, []string{"Mutation: TestA | internal/x/a.go:9,5 deleted | red"}},
		{"list overlapping", "Mutation: TestA | internal/x/a.go:5-7,6 deleted | red",
			nil, []string{"Mutation: TestA | internal/x/a.go:5-7,6 deleted | red"}},
		{"list trailing comma", "Mutation: TestA | internal/x/a.go:5,9, deleted | red",
			nil, []string{"Mutation: TestA | internal/x/a.go:5,9, deleted | red"}},
		{"not a deletion", "Mutation: TestA | flipped the condition at internal/x/a.go:5 | red  \r",
			nil, []string{"Mutation: TestA | flipped the condition at internal/x/a.go:5 | red"}},
		{"test file", "Mutation: TestA | internal/x/a_test.go:5 deleted | red",
			nil, []string{"Mutation: TestA | internal/x/a_test.go:5 deleted | red"}},
		{"parent path", "Mutation: TestA | ../a.go:5 deleted | red",
			nil, []string{"Mutation: TestA | ../a.go:5 deleted | red"}},
		{"from after to", "Mutation: TestA | internal/x/a.go:7-5 deleted | red",
			nil, []string{"Mutation: TestA | internal/x/a.go:7-5 deleted | red"}},
		{"green", "Mutation: TestA | internal/x/a.go:5 deleted | green",
			nil, []string{"Mutation: TestA | internal/x/a.go:5 deleted | green"}},
		{"not at line start", "The mutation table: Mutation: TestA | a.go:1 deleted | red", nil, nil},
		{"duplicate dropped, order kept", "1. Mutation: TestB | b.go:2 deleted | red\n* Mutation: TestA | ./a.go:1 deleted | red\nMutation: TestB | b.go:2 deleted | red",
			[]reportedMutation{{Test: "TestB", Path: "b.go", Ranges: []lineRange{{2, 2}}}, {Test: "TestA", Path: "a.go", Ranges: []lineRange{{1, 1}}}}, nil},
		{"test name with a space", "Mutation: Test A | a.go:1 deleted | red", nil, []string{"Mutation: Test A | a.go:1 deleted | red"}},
		{"four parts", "Mutation: TestA | a.go:1 deleted | red | extra", nil, []string{"Mutation: TestA | a.go:1 deleted | red | extra"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			muts, unparsed := parseReportedMutations(tc.report)
			if !reflect.DeepEqual(muts, tc.muts) || !reflect.DeepEqual(unparsed, tc.unparsed) {
				t.Errorf("parseReportedMutations = %+v, %q; want %+v, %q", muts, unparsed, tc.muts, tc.unparsed)
			}
		})
	}
}

func TestParseReportedMutationsStopsAtTheLimit(t *testing.T) {
	var report strings.Builder
	for i := 1; i <= baseOverlayLimit+3; i++ {
		fmt.Fprintf(&report, "Mutation: TestA | a.go:%d deleted | red\n", i)
	}
	muts, unparsed := parseReportedMutations(report.String())
	if len(muts) != baseOverlayLimit || muts[len(muts)-1].Ranges[0].from != baseOverlayLimit || len(unparsed) != 0 {
		t.Errorf("mutations = %d, last %+v, unparsed %q; want %d ending at line %d", len(muts), muts[len(muts)-1], unparsed, baseOverlayLimit, baseOverlayLimit)
	}
}

func TestDistinctReportedMutationsKeepsDistinctDeletions(t *testing.T) {
	const product = "package x\n\nfunc A() {}\nfunc B() {}\nfunc C() {}\nfunc D() {}\nfunc E() {}\nfunc F() {}\nfunc G() {}\nfunc H() {}\nfunc I() {}\nfunc J() {}\nfunc K() {}\n"
	const testFile = "package x\n\nimport \"testing\"\n\nfunc TestNewA(t *testing.T) {}\n\nfunc TestNewB(t *testing.T) {}\n\nfunc TestNewC(t *testing.T) {}\n"
	h := mutationHarness(t, map[string]string{"internal/x/x.go": product, "internal/x/x_test.go": testFile}, 0, "internal/x/x_test.go")
	var report strings.Builder
	for i := 1; i <= 10; i++ {
		fmt.Fprintf(&report, "Mutation: TestNewA | internal/x/x.go:%d deleted | red\nMutation: TestNewB | internal/x/x.go:%d deleted | red\n", i+2, i+2)
	}
	fmt.Fprintf(&report, "Mutation: TestNewC | internal/x/x.go:13 deleted | red\n")
	_, body := reportedSection(t, h, "run-distinct", "", []roleReport{{RoleImplementer, report.String()}}, "internal/x/x_test.go")
	lines := implementerMutationLines(body)
	if len(lines) != 11 {
		t.Fatalf("implementer mutation lines = %d %q, want 11 distinct deletions", len(lines), lines)
	}
	if !strings.Contains(lines[10], "`TestNewC`") || !strings.Contains(lines[10], "`internal/x/x.go:13`") {
		t.Errorf("eleventh rerun = %q, want TestNewC internal/x/x.go:13", lines[10])
	}
	wantFocused := []string{
		focusedWant(h, "TestNewA") + " Named in the implementer's mutation table: `internal/x/x.go:3` deleted.",
		focusedWant(h, "TestNewB") + " Named in the implementer's mutation table: `internal/x/x.go:3` deleted.",
		focusedWant(h, "TestNewC") + " Named in the implementer's mutation table: `internal/x/x.go:13` deleted.",
	}
	if got := focusedTestLines(body); !reflect.DeepEqual(got, wantFocused) {
		t.Errorf("focused lines = %q, want %q", got, wantFocused)
	}
}

// reportedTestFile is a changed test file that adds TestNewA and TestNewB.
const reportedTestFile = "package x\n\nimport \"testing\"\n\nfunc TestNewA(t *testing.T) {}\n\nfunc TestNewB(t *testing.T) {}\n"

// reportedHarness makes a test-only change: internal/x/x_test.go adds TestNewA
// and TestNewB, and internal/x/x.go is the unchanged product file.
func reportedHarness(t *testing.T) *harness {
	t.Helper()
	return mutationHarness(t, map[string]string{"internal/x/x.go": mutationSix, "internal/x/x_test.go": reportedTestFile}, 0, "internal/x/x_test.go")
}

type roleReport struct{ role, text string }

// reportedSection calls baseOverlaySection with an engine whose run holds the
// reports, oldest first, and returns the temp directory with the body.
func reportedSection(t *testing.T, h *harness, id, check string, reports []roleReport, changed ...string) (string, string) {
	t.Helper()
	var roles []runrec.RoleRecord
	for i, r := range reports {
		roles = append(roles, runrec.RoleRecord{Role: r.role, Round: i + 1, Report: fmt.Sprintf("%s-%d.md", r.role, i+1)})
	}
	run, err := h.store.Create(runrec.Record{ID: id, Project: "p", Item: item, State: runrec.StateReview, Worktree: h.W, Roles: roles})
	if err != nil {
		t.Fatal(err)
	}
	for i, r := range reports {
		if err := os.WriteFile(filepath.Join(run.Dir(), roles[i].Report), []byte(r.text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	e := Load(h.deps, h.proj, run)
	tmp := t.TempDir()
	section := e.baseOverlaySection(context.Background(), run.Snapshot(), tmp, branchChangeResult{MergeBase: "base", Paths: changed}, check, nil)
	if section == nil {
		t.Fatal("no Base overlays section")
	}
	return tmp, section.Body
}

func focusedWant(h *harness, name string) string {
	return "- Focused test `" + name + "` (`internal/x/x_test.go`): `go -C " + ShellWord(h.W) + " test -count=1 -run " + name + " ./internal/x`"
}

func implementerMutationLines(body string) []string {
	var out []string
	for _, line := range strings.Split(body, "\n") {
		if strings.HasPrefix(line, "- Implementer mutation ") {
			out = append(out, line)
		}
	}
	return out
}

func TestTestOnlyOverlayMarksFocusedTestsTheMutationTableNames(t *testing.T) {
	h := reportedHarness(t)
	report := "## Mutations\n\nMutation: TestNewA | internal/x/x.go:3 deleted | red\n"
	tmp, body := reportedSection(t, h, "run-marks", "", []roleReport{{RoleImplementer, report}}, "internal/x/x_test.go")
	wantFocused := []string{
		focusedWant(h, "TestNewA") + " Named in the implementer's mutation table: `internal/x/x.go:3` deleted.",
		focusedWant(h, "TestNewB"),
	}
	if got := focusedTestLines(body); !reflect.DeepEqual(got, wantFocused) {
		t.Errorf("focused lines = %q, want %q", got, wantFocused)
	}
	overlay := filepath.Join(tmp, "overlay-mutation-1.json")
	command := "go -C " + ShellWord(h.W) + " test -overlay " + ShellWord(overlay) + " -count=1 -run TestNewA ./internal/x"
	want := []string{"- Implementer mutation `TestNewA`, `internal/x/x.go:3`, first deleted line `func A() {}`: `" + command + "`"}
	if got := implementerMutationLines(body); !reflect.DeepEqual(got, want) {
		t.Errorf("implementer mutation lines = %q, want %q", got, want)
	}
	if strings.Count(body, implementerMutationIntro) != 1 || strings.Index(body, implementerMutationIntro) < strings.Index(body, wantFocused[1]) || strings.Index(body, overlayTestOnlyWant) < strings.Index(body, want[0]) {
		t.Errorf("intro or order wrong: %s", body)
	}
	copied, err := os.ReadFile(filepath.Join(tmp, "mutation", "1", "internal", "x", "x.go"))
	if err != nil {
		t.Fatal(err)
	}
	if want := "package x\n\nfunc B() {}\nfunc C() {}\nfunc D() {}\n"; string(copied) != want {
		t.Errorf("mutation copy = %q, want %q", copied, want)
	}
}

// The lead report stands in when no implementer report exists, and the newest
// implementer report wins over an older one.
func TestImplementerMutationReadsTheNewestImplementerElseLeadReport(t *testing.T) {
	for _, tc := range []struct {
		name    string
		reports []roleReport
		want    string
	}{
		{"lead only", []roleReport{{RoleLead, "Mutation: TestNewB | internal/x/x.go:4 deleted | red"}}, "TestNewB"},
		{"newest implementer", []roleReport{
			{RoleImplementer, "Mutation: TestNewA | internal/x/x.go:3 deleted | red"},
			{RoleImplementer, "Mutation: TestNewB | internal/x/x.go:4 deleted | red"},
		}, "TestNewB"},
		{"implementer over lead", []roleReport{
			{RoleImplementer, "Mutation: TestNewA | internal/x/x.go:3 deleted | red"},
			{RoleLead, "Mutation: TestNewB | internal/x/x.go:4 deleted | red"},
		}, "TestNewA"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := reportedHarness(t)
			_, body := reportedSection(t, h, "run-newest", "", tc.reports, "internal/x/x_test.go")
			lines := implementerMutationLines(body)
			if len(lines) != 1 || !strings.HasPrefix(lines[0], "- Implementer mutation `"+tc.want+"`") {
				t.Errorf("implementer mutation lines = %q, want one for %s", lines, tc.want)
			}
		})
	}
}

// A subtest name marks the Focused test of its top-level name.
func TestImplementerMutationSubtestMarksItsTopLevelTest(t *testing.T) {
	h := reportedHarness(t)
	_, body := reportedSection(t, h, "run-sub", "", []roleReport{{RoleImplementer, "- Mutation: TestNewB/case | internal/x/x.go:4-5 deleted | red"}}, "internal/x/x_test.go")
	want := []string{
		focusedWant(h, "TestNewA"),
		focusedWant(h, "TestNewB") + " Named in the implementer's mutation table: `internal/x/x.go:4-5` deleted.",
	}
	if got := focusedTestLines(body); !reflect.DeepEqual(got, want) {
		t.Errorf("focused lines = %q, want %q", got, want)
	}
	lines := implementerMutationLines(body)
	if len(lines) != 1 || !strings.Contains(lines[0], " -run "+ShellWord("TestNewB/case")+" ./internal/x`") {
		t.Errorf("implementer mutation lines = %q", lines)
	}
}

func TestImplementerMutationNumbersAfterTheCheckMutations(t *testing.T) {
	const check = "- Delete internal/x/x.go:4"
	h := reportedHarness(t)
	tmpPlain, plain := mutationSection(t, h, check, "internal/x/x_test.go")
	tmp, body := reportedSection(t, h, "run-numbers", check, []roleReport{{RoleImplementer, "Mutation: TestNewA | internal/x/x.go:3 deleted | red"}}, "internal/x/x_test.go")
	check1, plain1 := mutationLines(body), mutationLines(plain)
	if len(check1) != 1 || len(plain1) != 1 || strings.ReplaceAll(check1[0], tmp, "TMP") != strings.ReplaceAll(plain1[0], tmpPlain, "TMP") {
		t.Fatalf("Check mutation lines = %q, without a report %q", check1, plain1)
	}
	if !strings.Contains(check1[0], ShellWord(filepath.Join(tmp, "overlay-mutation-1.json"))) {
		t.Errorf("Check mutation line does not use overlay 1: %s", check1[0])
	}
	lines := implementerMutationLines(body)
	if len(lines) != 1 || !strings.Contains(lines[0], ShellWord(filepath.Join(tmp, "overlay-mutation-2.json"))) {
		t.Errorf("implementer mutation lines = %q, want one with overlay 2", lines)
	}
	copied, err := os.ReadFile(filepath.Join(tmp, "mutation", "2", "internal", "x", "x.go"))
	if err != nil || strings.Contains(string(copied), "func A() {}") || !strings.Contains(string(copied), "func B() {}") {
		t.Errorf("mutation 2 copy = %q, %v; want line 3 deleted", copied, err)
	}
}

// A reported deletion ork cannot build, or one that does not vet, gives an
// Implementer mutation line with the reason and no command.
func TestImplementerMutationThatCannotBuildOffersNoCommand(t *testing.T) {
	for _, tc := range []struct {
		name    string
		vetExit int
		line    string
		want    string
		vets    int
	}{
		{"file missing", 0, "Mutation: TestNewA | internal/x/gone.go:1 deleted | red",
			"- Implementer mutation `TestNewA`: `internal/x/gone.go:1` the file is not in the worktree; trace it yourself.", 0},
		{"range past the end", 0, "Mutation: TestNewA | internal/x/x.go:5-90 deleted | red",
			"- Implementer mutation `TestNewA`: `internal/x/x.go:5-90` the file has 6 lines; trace it yourself.", 0},
		{"vet fails", 2, "Mutation: TestNewA | internal/x/x.go:3 deleted | red",
			"- Implementer mutation `TestNewA`: `internal/x/x.go:3` does not build with those lines deleted: ", 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := mutationHarness(t, map[string]string{"internal/x/x.go": mutationSix, "internal/x/x_test.go": reportedTestFile}, tc.vetExit, "internal/x/x_test.go")
			_, body := reportedSection(t, h, "run-cannot", "", []roleReport{{RoleImplementer, tc.line}}, "internal/x/x_test.go")
			lines := implementerMutationLines(body)
			if len(lines) != 1 || !strings.HasPrefix(lines[0], tc.want) || !strings.HasSuffix(lines[0], "; trace it yourself.") {
				t.Errorf("implementer mutation lines = %q, want one starting %q", lines, tc.want)
			}
			if strings.Contains(body, " test -overlay ") {
				t.Errorf("a go test command is offered: %s", body)
			}
			if n := mutationVetCalls(h); n != tc.vets {
				t.Errorf("vet calls = %d, want %d", n, tc.vets)
			}
		})
	}
}

func TestImplementerMutationUnparsedLinesAreListedAsWritten(t *testing.T) {
	h := reportedHarness(t)
	_, body := reportedSection(t, h, "run-unparsed", "", []roleReport{{RoleImplementer, "Mutation: TestNewA | flipped the condition | red"}}, "internal/x/x_test.go")
	if lines := implementerMutationLines(body); len(lines) != 0 || strings.Contains(body, implementerMutationIntro) {
		t.Errorf("an implementer mutation was offered: %s", body)
	}
	if got, want := focusedTestLines(body), []string{focusedWant(h, "TestNewA"), focusedWant(h, "TestNewB")}; !reflect.DeepEqual(got, want) {
		t.Errorf("focused lines = %q, want %q", got, want)
	}
	const unparsed = "ork could not build a command for these mutation lines (the shape is `Mutation: TEST | PATH:N-M deleted | red`). Read them as written:\n\n- Mutation: TestNewA | flipped the condition | red\n"
	if !strings.Contains(body, unparsed) || strings.Index(body, overlayTestOnlyWant) < strings.Index(body, unparsed) {
		t.Errorf("unparsed lines not listed before the test-only note: %s", body)
	}
}

// An implementer mutation with two ranges gives one overlay and one -run command
// whose copy lacks both ranges.
func TestImplementerMutationEntriesDeleteEveryRange(t *testing.T) {
	h := reportedHarness(t)
	tmp, body := reportedSection(t, h, "run-ranges", "", []roleReport{{RoleImplementer, "Mutation: TestNewA | internal/x/x.go:3,5 deleted | red"}}, "internal/x/x_test.go")
	lines := implementerMutationLines(body)
	if len(lines) != 1 {
		t.Fatalf("implementer mutation lines = %q, want one", lines)
	}
	t.Logf("checking entry: %s", lines[0])
	command := "go -C " + ShellWord(h.W) + " test -overlay " + ShellWord(filepath.Join(tmp, "overlay-mutation-1.json")) + " -count=1 -run TestNewA ./internal/x"
	if !strings.Contains(lines[0], "`internal/x/x.go:3,5`") || !strings.Contains(lines[0], command) {
		t.Errorf("implementer mutation line = %q, want label internal/x/x.go:3,5 and command %q", lines[0], command)
	}
	copied, err := os.ReadFile(filepath.Join(tmp, "mutation", "1", "internal", "x", "x.go"))
	if err != nil {
		t.Fatal(err)
	}
	if want := "package x\n\nfunc B() {}\nfunc D() {}\n"; string(copied) != want {
		t.Errorf("mutation copy = %q, want %q", copied, want)
	}
}

// TestNoImplementerReportLeavesTheTestOnlySectionUnchanged guards the section
// with no implementer report, or one with no Mutation line.
// ork:passes-on-base
func TestNoImplementerReportLeavesTheTestOnlySectionUnchanged(t *testing.T) {
	const check = "- Delete internal/x/x.go:4"
	h := reportedHarness(t)
	tmpNil, nilRun := mutationSection(t, h, check, "internal/x/x_test.go")
	want := strings.ReplaceAll(nilRun, tmpNil, "TMP")
	for name, reports := range map[string][]roleReport{
		"no report":            nil,
		"no mutation lines":    {{RoleImplementer, "## Mutations\n\n| mutation | test |\n| internal/x/x.go:3 deleted | TestNewA |\n"}},
		"reviewer report only": {{RoleReviewer, "Mutation: TestNewA | internal/x/x.go:3 deleted | red"}},
	} {
		t.Run(name, func(t *testing.T) {
			tmp, body := reportedSection(t, h, "run-"+strings.ReplaceAll(name, " ", "-"), check, reports, "internal/x/x_test.go")
			if got := strings.ReplaceAll(body, tmp, "TMP"); got != want {
				t.Errorf("section changed:\n%s\n--- want:\n%s", got, want)
			}
		})
	}
	if strings.Contains(nilRun, "Implementer mutation") || strings.Contains(nilRun, "Named in the implementer") || strings.Contains(nilRun, "could not build a command") {
		t.Errorf("nil-run section has implementer mutation text: %s", nilRun)
	}
}
