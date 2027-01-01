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

	"github.com/squalor-xyz/ork/internal/clitest"
	"github.com/squalor-xyz/ork/internal/runrec"
)

func TestParseCoverProfile(t *testing.T) {
	profile := "mode: set\n" +
		"example.com/m/internal/x/x.go:3.20,5.2 1 1\n" +
		"example.com/m/internal/x/x.go:6.12,8.3 2 0\n" +
		"example.com/m/internal/x/x.go:6.12,8.3 2 1\n" +
		"example.com/m/internal/x/x.go:9.2,9.10 1 0\n" +
		"other.org/y/y.go:1.1,2.2 1 0\n" +
		// The reached copy first, then the unreached one: still reached.
		"example.com/m/internal/x/x.go:12.1,13.2 1 1\n" +
		"example.com/m/internal/x/x.go:12.1,13.2 1 0\n"
	got := parseCoverProfile(profile, "example.com/m")
	want := map[string][]coverBlock{
		"internal/x/x.go": {{3, 5, true}, {6, 8, true}, {9, 9, false}, {12, 13, true}},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("parseCoverProfile = %+v, want %+v", got, want)
	}
}

func TestAddedNewLines(t *testing.T) {
	diff := "diff --git a/x.go b/x.go\n" +
		"--- a/x.go\n+++ b/x.go\n" +
		"@@ -10,0 +11,2 @@ func A() {\n+a\n+b\n" +
		"@@ -20 +22 @@ func B() {\n-c\n+d\n" +
		"@@ -30,3 +33,0 @@ func C() {\n-e\n-f\n-g\n"
	if got, want := addedNewLines(diff), []int{11, 12, 22}; !reflect.DeepEqual(got, want) {
		t.Errorf("addedNewLines = %v, want %v", got, want)
	}
}

func TestUnreachedRangesKeepsOnlyChangedUnreachedBlocks(t *testing.T) {
	blocks := []coverBlock{{3, 5, true}, {6, 8, false}, {9, 9, false}, {12, 14, false}}
	got := unreachedRanges(blocks, []int{7, 9, 20})
	if want := []lineRange{{6, 9}}; !reflect.DeepEqual(got, want) {
		t.Errorf("unreachedRanges = %+v, want %+v", got, want)
	}
	// An added line in a reached block does not list it.
	got = unreachedRanges(blocks, []int{4, 7, 9, 20})
	if want := []lineRange{{6, 9}}; !reflect.DeepEqual(got, want) {
		t.Errorf("unreachedRanges with line 4 added = %+v, want %+v", got, want)
	}
}

// unreachedProduct holds the guard the test does not reach on lines 6-8.
const unreachedProduct = "package x\n\nfunc A(b bool) int {\n\tif !b { return 0 }\n\t_ = b\n\tif guard := b; guard {\n\t\treturn 2\n\t}\n\treturn 1\n}\n"

const unreachedBaseTest = "package x\n\nimport \"testing\"\n\nfunc TestOld(t *testing.T) {}\n"

const unreachedTest = unreachedBaseTest + "\nfunc TestNew(t *testing.T) { A(false) }\n"

// unreachedHarness makes a worktree with go.mod, a changed product file and a
// changed test file adding TestNew, and routes the base read, the diff and the
// coverage run (exiting goExit) for TMP, the temp directory the test passes.
// The diff read exits diffExit.
func unreachedHarness(t *testing.T, tmp string, goExit, diffExit int) *harness {
	t.Helper()
	return unreachedHarnessFor(t, tmp, goExit, diffExit, unreachedTest, "TestNew")
}

// unreachedHarnessFor is unreachedHarness with the worktree test file and the
// -run names (joined as the section joins them) given (S1416).
func unreachedHarnessFor(t *testing.T, tmp string, goExit, diffExit int, testSource, run string) *harness {
	t.Helper()
	return unreachedHarnessBase(t, tmp, goExit, diffExit, unreachedBaseTest, testSource, run)
}

// unreachedHarnessBase is unreachedHarnessFor with the base's test file given
// (S1741).
func unreachedHarnessBase(t *testing.T, tmp string, goExit, diffExit int, baseTest, testSource, run string) *harness {
	t.Helper()
	h := newHarness(t, func(o *harnessOpts) {
		o.routesFor = func(P, W string) []clitest.Route {
			return []clitest.Route{
				baseOverlayShow(W, "internal/x/x_test.go", baseTest),
				{Tool: "git", Args: []string{"-C", W, "show", "base:internal/y/y_test.go"}, Exit: 128,
					Stderr: "fatal: path 'internal/y/y_test.go' does not exist in 'base'\n"},
				{Tool: "git", Args: []string{"-C", W, "diff", "-U0", "--no-renames", "base", "--", "internal/x/x.go"},
					Stdout: "diff --git a/internal/x/x.go b/internal/x/x.go\n@@ -5,0 +6,3 @@\n+a\n+b\n+c\n", Exit: diffExit},
				{Tool: "go", Args: []string{"-C", W, "test", "-count=1", "-run", "^(" + run + ")$", "-covermode=set",
					"-coverprofile=" + filepath.Join(tmp, "unreached-1.out"), "./internal/x"}, Exit: goExit},
			}
		}
	})
	ucsWrite(t, h, map[string]string{
		"go.mod":               "module example.com/m\n\ngo 1.27\n",
		"internal/x/x.go":      unreachedProduct,
		"internal/x/x_test.go": testSource,
	})
	if err := os.WriteFile(filepath.Join(tmp, "unreached-1.out"), []byte("mode: set\nexample.com/m/internal/x/x.go:6.2,8.3 1 0\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	return h
}

// unreachedSection runs the section for the paths, with implement as the slice's
// Implement text (S1374).
func unreachedSection(t *testing.T, h *harness, tmp, implement string, paths ...string) *BriefSection {
	t.Helper()
	e := &Engine{d: h.deps, proj: h.proj}
	return e.unreachedChangesSection(context.Background(), runrec.Record{Worktree: h.W}, tmp, branchChangeResult{MergeBase: "base", Paths: paths}, implement)
}

func TestUnreachedChangesSectionListsTheGuard(t *testing.T) {
	tmp := t.TempDir()
	h := unreachedHarness(t, tmp, 0, 0)
	section := unreachedSection(t, h, tmp, "", "internal/x/x.go", "internal/x/x_test.go")
	if section == nil {
		t.Fatal("no Unreached changes section")
	}
	if section.Title != "Unreached changes" {
		t.Errorf("title = %q", section.Title)
	}
	if !strings.HasPrefix(section.Body, unreachedIntro) {
		t.Errorf("body does not open with the intro:\n%s", section.Body)
	}
	if !strings.Contains(unreachedIntro, "by any path") {
		t.Errorf("intro does not say an older test reaching a range by any path is not counted:\n%s", unreachedIntro)
	}
	want := "- `internal/x/x.go:6-8` (first line `if guard := b; guard {`): no test this slice added or changed in ./internal/x reaches it (older tests, by any path, are not counted)."
	if lines := unreachedLines(section.Body); !reflect.DeepEqual(lines, []string{want}) {
		t.Errorf("lines = %q, want %q", lines, want)
	}
}

// TestUnreachedChangesSectionSaysReindentedLinesAreNotNew: when a second
// `git diff -b` adds no line inside an unreached range, its line says the
// changed lines were only re-indented or re-spaced, not new (S1700). A `-b`
// diff that adds a line inside the range, or that fails, leaves the line as
// before and adds no Check incomplete line.
func TestUnreachedChangesSectionSaysReindentedLinesAreNotNew(t *testing.T) {
	plain := "- `internal/x/x.go:6-8` (first line `if guard := b; guard {`): no test this slice added or changed in ./internal/x reaches it (older tests, by any path, are not counted)."
	noted := "- `internal/x/x.go:6-8` (first line `if guard := b; guard {`; changed lines only re-indented or re-spaced, not new): no test this slice added or changed in ./internal/x reaches it (older tests, by any path, are not counted)."
	cases := []struct {
		name  string
		bDiff string
		bExit int
		want  string
	}{
		{name: "empty -b diff", bDiff: "", bExit: 0, want: noted},
		{name: "-b diff adds only a line outside the range", bDiff: "@@ -3,0 +4 @@\n+if x {\n", bExit: 0, want: noted},
		{name: "-b diff adds a line inside the range", bDiff: "@@ -5,0 +7 @@\n+return 2\n", bExit: 0, want: plain},
		{name: "-b diff fails", bDiff: "", bExit: 128, want: plain},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			tmp := t.TempDir()
			h := newHarness(t, func(o *harnessOpts) {
				o.routesFor = func(P, W string) []clitest.Route {
					return []clitest.Route{
						baseOverlayShow(W, "internal/x/x_test.go", unreachedBaseTest),
						{Tool: "git", Args: []string{"-C", W, "diff", "-U0", "--no-renames", "base", "--", "internal/x/x.go"},
							Stdout: "diff --git a/internal/x/x.go b/internal/x/x.go\n@@ -5,0 +6,3 @@\n+a\n+b\n+c\n", Exit: 0},
						{Tool: "git", Args: []string{"-C", W, "diff", "-U0", "--no-renames", "-b", "base", "--", "internal/x/x.go"},
							Stdout: tc.bDiff, Exit: tc.bExit},
						{Tool: "go", Args: []string{"-C", W, "test", "-count=1", "-run", "^(TestNew)$", "-covermode=set",
							"-coverprofile=" + filepath.Join(tmp, "unreached-1.out"), "./internal/x"}, Exit: 0},
					}
				}
			})
			ucsWrite(t, h, map[string]string{
				"go.mod":               "module example.com/m\n\ngo 1.27\n",
				"internal/x/x.go":      unreachedProduct,
				"internal/x/x_test.go": unreachedTest,
			})
			if err := os.WriteFile(filepath.Join(tmp, "unreached-1.out"), []byte("mode: set\nexample.com/m/internal/x/x.go:6.2,8.3 1 0\n"), 0o600); err != nil {
				t.Fatal(err)
			}
			section := unreachedSection(t, h, tmp, "", "internal/x/x.go", "internal/x/x_test.go")
			if section == nil {
				t.Fatal("no Unreached changes section")
			}
			if strings.Contains(section.Body, "Check incomplete") {
				t.Errorf("body has a Check incomplete line:\n%s", section.Body)
			}
			if lines := unreachedLines(section.Body); !reflect.DeepEqual(lines, []string{tc.want}) {
				t.Errorf("lines = %q, want %q", lines, tc.want)
			}
		})
	}
}

// TestUnreachedChangesSectionCountsAChangedTest: a test the slice changed
// (same name, new body) and none it added still runs with coverage (S1416).
func TestUnreachedChangesSectionCountsAChangedTest(t *testing.T) {
	tmp := t.TempDir()
	changed := "package x\n\nimport \"testing\"\n\nfunc TestOld(t *testing.T) { A(false) }\n"
	h := unreachedHarnessFor(t, tmp, 0, 0, changed, "TestOld")
	section := unreachedSection(t, h, tmp, "", "internal/x/x.go", "internal/x/x_test.go")
	if section == nil {
		t.Fatal("no Unreached changes section")
	}
	want := "- `internal/x/x.go:6-8` (first line `if guard := b; guard {`): no test this slice added or changed in ./internal/x reaches it (older tests, by any path, are not counted)."
	if lines := unreachedLines(section.Body); !reflect.DeepEqual(lines, []string{want}) {
		t.Errorf("lines = %q, want %q", lines, want)
	}
}

// TestUnreachedChangesSectionNamesAnOlderCaller: an older test the slice did
// not change, that calls the function holding a listed range, is named on the
// range's line; a range in a function no older test names keeps its text (S1741).
func TestUnreachedChangesSectionNamesAnOlderCaller(t *testing.T) {
	plain := "- `internal/x/x.go:6-8` (first line `if guard := b; guard {`): no test this slice added or changed in ./internal/x reaches it (older tests, by any path, are not counted)."
	for _, tc := range []struct {
		name, oldBody, want string
	}{
		{"calls the function", "A(true)", strings.TrimSuffix(plain, ".") + "; older test `TestOld` calls `A`, so it may reach it."},
		{"calls it through a selector", "o.A(true)", strings.TrimSuffix(plain, ".") + "; older test `TestOld` calls `A`, so it may reach it."},
		{"calls another function", "B(true)", plain},
		{"calls nothing", "", plain},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tmp := t.TempDir()
			base := "package x\n\nimport \"testing\"\n\nfunc TestOld(t *testing.T) { " + tc.oldBody + " }\n"
			h := unreachedHarnessBase(t, tmp, 0, 0, base, base+"\nfunc TestNew(t *testing.T) { A(false) }\n", "TestNew")
			section := unreachedSection(t, h, tmp, "", "internal/x/x.go", "internal/x/x_test.go")
			if section == nil {
				t.Fatal("no Unreached changes section")
			}
			if lines := unreachedLines(section.Body); !reflect.DeepEqual(lines, []string{tc.want}) {
				t.Errorf("lines = %q, want %q", lines, tc.want)
			}
		})
	}
}

func TestSliceTestNames(t *testing.T) {
	base := "package x\n\nimport \"testing\"\n\nfunc TestA(t *testing.T) {}\n\nfunc TestB(t *testing.T) {}\n"
	head := "package x\n\nimport \"testing\"\n\n"
	for _, tc := range []struct {
		name      string
		source    string
		baseKnown bool
		want      []string
	}{
		{"changed and added", head + "func TestA(t *testing.T) {}\n\nfunc TestB(t *testing.T) { t.Log(1) }\n\nfunc TestC(t *testing.T) {}\n", true, []string{"TestB", "TestC"}},
		{"base unknown", head + "func TestA(t *testing.T) {}\n\nfunc TestB(t *testing.T) { t.Log(1) }\n\nfunc TestC(t *testing.T) {}\n", false, []string{"TestA", "TestB", "TestC"}},
		{"doc comment only", head + "// TestA has a doc comment now.\nfunc TestA(t *testing.T) {}\n\nfunc TestB(t *testing.T) {}\n", true, nil},
		{"helper changed", head + "func helper() int { return 1 }\n\nfunc TestA(t *testing.T) {}\n\nfunc TestB(t *testing.T) {}\n", true, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			if err := os.WriteFile(filepath.Join(dir, "x_test.go"), []byte(tc.source), 0o600); err != nil {
				t.Fatal(err)
			}
			if got := sliceTestNames(dir, "x_test.go", base, tc.baseKnown); !reflect.DeepEqual(got, tc.want) {
				t.Errorf("sliceTestNames = %v, want %v", got, tc.want)
			}
		})
	}
	// A helper whose body changed against a base that holds it is not listed.
	dir := t.TempDir()
	withHelper := func(n int) string {
		return head + "func helper() int { return " + string(rune('0'+n)) + " }\n\nfunc TestA(t *testing.T) {}\n"
	}
	if err := os.WriteFile(filepath.Join(dir, "x_test.go"), []byte(withHelper(2)), 0o600); err != nil {
		t.Fatal(err)
	}
	if got := sliceTestNames(dir, "x_test.go", withHelper(1), true); got != nil {
		t.Errorf("sliceTestNames with a changed helper = %v, want none", got)
	}
}

func TestUnreachedChangesSectionIncomplete(t *testing.T) {
	for _, tc := range []struct {
		name               string
		testExit, diffExit int
		want               string
	}{
		{"TestUnreachedChangesSectionIncompleteWhenTheTestsFail", 1, 0, "Check incomplete for ./internal/x: the added or changed tests did not pass with coverage; trace it yourself."},
		{"TestUnreachedChangesSectionIncompleteWhenTheDiffFails", 0, 1, "Check incomplete for internal/x/x.go: its diff could not be read."},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tmp := t.TempDir()
			h := unreachedHarness(t, tmp, tc.testExit, tc.diffExit)
			section := unreachedSection(t, h, tmp, "", "internal/x/x.go", "internal/x/x_test.go")
			if section == nil {
				t.Fatal("no Unreached changes section")
			}
			if lines := unreachedLines(section.Body); !reflect.DeepEqual(lines, []string{tc.want}) {
				t.Errorf("lines = %q, want %q", lines, tc.want)
			}
		})
	}
}

// TestUnreachedChangesSectionNilWithoutAddedTestsInThePackage guards against a
// coverage run for a package with no test the slice added.
//
// ork:passes-on-base
func TestUnreachedChangesSectionNilWithoutAddedTestsInThePackage(t *testing.T) {
	tmp := t.TempDir()
	h := unreachedHarness(t, tmp, 0, 0)
	ucsWrite(t, h, map[string]string{"internal/y/y_test.go": unreachedTest})
	section := unreachedSection(t, h, tmp, "", "internal/x/x.go", "internal/y/y_test.go")
	if section != nil {
		t.Errorf("section = %+v, want nil", section)
	}
	for _, call := range h.fake.CallsTo("go") {
		if len(call.Args) > 2 && call.Args[2] == "test" {
			t.Errorf("go test call %v, want none", call.Args)
		}
	}
}

func TestUnreachedChangesSectionIncompleteWithoutGoMod(t *testing.T) {
	tmp := t.TempDir()
	h := unreachedHarness(t, tmp, 0, 0)
	if err := os.Remove(filepath.Join(h.W, "go.mod")); err != nil {
		t.Fatal(err)
	}
	section := unreachedSection(t, h, tmp, "", "internal/x/x.go", "internal/x/x_test.go")
	if section == nil || section.Body != "Check incomplete: go.mod could not be read; trace it yourself." {
		t.Errorf("section = %+v, want the go.mod Check incomplete line", section)
	}
}

// TestUnreachedChangesSectionCountsAnUntrackedFileAsAllAdded covers a new
// product file the slice has not committed: git diff against the base prints
// nothing for it, so every line of the worktree file counts as added.
func TestUnreachedChangesSectionCountsAnUntrackedFileAsAllAdded(t *testing.T) {
	tmp := t.TempDir()
	h := newHarness(t, func(o *harnessOpts) {
		o.routesFor = func(P, W string) []clitest.Route {
			return []clitest.Route{
				baseOverlayShow(W, "internal/x/x_test.go", unreachedBaseTest),
				{Tool: "git", Args: []string{"-C", W, "diff", "-U0", "--no-renames", "base", "--", "internal/x/x.go"}},
				{Tool: "go", Args: []string{"-C", W, "test", "-count=1", "-run", "^(TestNew)$", "-covermode=set",
					"-coverprofile=" + filepath.Join(tmp, "unreached-1.out"), "./internal/x"}},
			}
		}
	})
	ucsWrite(t, h, map[string]string{
		"go.mod":               "module example.com/m\n",
		"internal/x/x.go":      unreachedProduct,
		"internal/x/x_test.go": unreachedTest,
	})
	if err := os.WriteFile(filepath.Join(tmp, "unreached-1.out"), []byte("mode: set\nexample.com/m/internal/x/x.go:3.20,5.2 1 1\nexample.com/m/internal/x/x.go:6.2,8.3 1 0\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	section := unreachedSection(t, h, tmp, "", "internal/x/x.go", "internal/x/x_test.go")
	if section == nil {
		t.Fatal("no Unreached changes section for an untracked product file")
	}
	want := "- `internal/x/x.go:6-8` (first line `if guard := b; guard {`): no test this slice added or changed in ./internal/x reaches it (older tests, by any path, are not counted)."
	if lines := unreachedLines(section.Body); !reflect.DeepEqual(lines, []string{want}) {
		t.Errorf("lines = %q, want %q", lines, want)
	}
}

func TestAllLineNumbers(t *testing.T) {
	for text, want := range map[string][]int{
		"":       {},
		"a\nb\n": {1, 2},
		"a\nb":   {1, 2},
		"\n":     {1},
	} {
		if got := allLineNumbers(text); !reflect.DeepEqual(got, want) {
			t.Errorf("allLineNumbers(%q) = %v, want %v", text, got, want)
		}
	}
}

func TestUnreachedChangesSectionIncompleteWhenAnUntrackedFileCannotBeRead(t *testing.T) {
	tmp := t.TempDir()
	h := newHarness(t, func(o *harnessOpts) {
		o.routesFor = func(P, W string) []clitest.Route {
			return []clitest.Route{
				baseOverlayShow(W, "internal/x/x_test.go", unreachedBaseTest),
				{Tool: "git", Args: []string{"-C", W, "diff", "-U0", "--no-renames", "base", "--", "internal/x/x.go"}},
				{Tool: "go", Args: []string{"-C", W, "test"}, Prefix: true},
			}
		}
	})
	// The changed product file is not in the worktree.
	ucsWrite(t, h, map[string]string{"go.mod": "module example.com/m\n", "internal/x/x_test.go": unreachedTest})
	if err := os.WriteFile(filepath.Join(tmp, "unreached-1.out"), []byte("mode: set\nexample.com/m/internal/x/x.go:6.2,8.3 1 0\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	section := unreachedSection(t, h, tmp, "", "internal/x/x.go", "internal/x/x_test.go")
	if section == nil {
		t.Fatal("no Unreached changes section")
	}
	want := "Check incomplete for internal/x/x.go: its diff could not be read."
	if lines := unreachedLines(section.Body); !reflect.DeepEqual(lines, []string{want}) {
		t.Errorf("lines = %q, want %q", lines, want)
	}
}

func TestUnreachedChangesSectionCapsRangesAndNamesSingleLines(t *testing.T) {
	tmp := t.TempDir()
	var product, profile strings.Builder
	product.WriteString("package x\n")
	profile.WriteString("mode: set\n")
	for n := 2; n <= 50; n++ {
		if n == 4 {
			// A long line, cut to 80 runes in the first-line text.
			product.WriteString("var v4 = \"" + strings.Repeat("a", 100) + "\"\n")
			continue
		}
		fmt.Fprintf(&product, "var v%d = \"`%d`\"\n", n, n)
	}
	// 22 unreached one-line blocks on even lines 2-44, none touching.
	for n := 2; n <= 44; n += 2 {
		fmt.Fprintf(&profile, "example.com/m/internal/x/x.go:%d.1,%d.9 1 0\n", n, n)
	}
	h := newHarness(t, func(o *harnessOpts) {
		o.routesFor = func(P, W string) []clitest.Route {
			return []clitest.Route{
				baseOverlayShow(W, "internal/x/x_test.go", unreachedBaseTest),
				{Tool: "git", Args: []string{"-C", W, "diff", "-U0"}, Prefix: true, Stdout: "@@ -0,0 +1,50 @@\n"},
				{Tool: "go", Args: []string{"-C", W, "test"}, Prefix: true},
			}
		}
	})
	ucsWrite(t, h, map[string]string{
		"go.mod":               "module example.com/m\n",
		"internal/x/x.go":      product.String(),
		"internal/x/x_test.go": unreachedTest,
	})
	if err := os.WriteFile(filepath.Join(tmp, "unreached-1.out"), []byte(profile.String()), 0o600); err != nil {
		t.Fatal(err)
	}
	section := unreachedSection(t, h, tmp, "", "internal/x/x.go", "internal/x/x_test.go")
	if section == nil {
		t.Fatal("no Unreached changes section")
	}
	lines := unreachedLines(section.Body)
	if len(lines) != baseOverlayLimit+1 {
		t.Fatalf("lines = %d, want %d:\n%s", len(lines), baseOverlayLimit+1, section.Body)
	}
	if want := "- `internal/x/x.go:2` (first line `var v2 = \"'2'\"`): no test this slice added or changed in ./internal/x reaches it (older tests, by any path, are not counted)."; lines[0] != want {
		t.Errorf("first line = %q, want %q", lines[0], want)
	}
	if want := "- `internal/x/x.go:4` (first line `var v4 = \"" + strings.Repeat("a", 70) + "`): no test this slice added or changed in ./internal/x reaches it (older tests, by any path, are not counted)."; lines[1] != want {
		t.Errorf("long line = %q, want %q", lines[1], want)
	}
	if want := "- `internal/x/x.go:40` (first line `var v40 = \"'40'\"`): no test this slice added or changed in ./internal/x reaches it (older tests, by any path, are not counted)."; lines[baseOverlayLimit-1] != want {
		t.Errorf("last range line = %q, want %q", lines[baseOverlayLimit-1], want)
	}
	if want := "2 more ranges were left out (ork lists at most 20)."; lines[baseOverlayLimit] != want {
		t.Errorf("cut line = %q, want %q", lines[baseOverlayLimit], want)
	}
}

// TestChangedNote covers the note for a range wider than its changed lines: a
// range whose lines all changed has none, one changed line is quoted when its
// text reads, and more than five are listed then cut with a count (S1828).
func TestChangedNote(t *testing.T) {
	dir := t.TempDir()
	var product strings.Builder
	for n := 1; n <= 12; n++ {
		fmt.Fprintf(&product, "var v%d = %d\n", n, n)
	}
	if err := os.WriteFile(filepath.Join(dir, "x.go"), []byte(product.String()), 0o600); err != nil {
		t.Fatal(err)
	}
	longLine1 := `var s = append(append(lostSection(rec, r, pend), pendingSection(pend, othersAnswered, r, entry.Vendor)...), sections...)`
	longLine2 := `var w = "` + strings.Repeat("a", 300) + `"`
	long := longLine1 + "\n" + longLine2 + "\nvar z = 1\n"
	if err := os.WriteFile(filepath.Join(dir, "long.go"), []byte(long), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name    string
		file    string
		r       lineRange
		changed []int
		want    string
	}{
		{"every line changed", "x.go", lineRange{2, 4}, []int{2, 3, 4}, ""},
		{"one line quoted", "x.go", lineRange{2, 6}, []int{4}, "changed line 4 `var v4 = 4`"},
		{"one line without text", "missing.go", lineRange{2, 6}, []int{4}, "changed line 4"},
		{"two lines", "x.go", lineRange{1, 12}, []int{2, 3}, "changed lines 2, 3"},
		{"five lines listed whole", "x.go", lineRange{1, 12}, []int{1, 2, 3, 4, 5}, "changed lines 1, 2, 3, 4, 5"},
		{"more than five cut", "x.go", lineRange{1, 12}, []int{1, 2, 3, 4, 5, 6, 7}, "changed lines 1, 2, 3, 4, 5 and 2 more"},
		{"argument past 80 runes is quoted", "long.go", lineRange{1, 3}, []int{1}, "changed line 1 `" + longLine1 + "`"},
		{"quote cut at 200 runes", "long.go", lineRange{1, 3}, []int{2}, "changed line 2 `var w = \"" + strings.Repeat("a", 191) + "`"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := changedNote(dir, tc.file, tc.r, tc.changed); got != tc.want {
				t.Errorf("changedNote = %q, want %q", got, tc.want)
			}
		})
	}
}

// TestUnreachedChangesSectionNamesTheChangedLine: a listed range wider than the
// lines the slice changed names the changed line and quotes its text (S1828).
func TestUnreachedChangesSectionNamesTheChangedLine(t *testing.T) {
	tmp := t.TempDir()
	var product strings.Builder
	product.WriteString("package x\n")
	for n := 2; n <= 6; n++ {
		fmt.Fprintf(&product, "var v%d = %d\n", n, n)
	}
	h := newHarness(t, func(o *harnessOpts) {
		o.routesFor = func(P, W string) []clitest.Route {
			return []clitest.Route{
				baseOverlayShow(W, "internal/x/x_test.go", unreachedBaseTest),
				{Tool: "git", Args: []string{"-C", W, "diff", "-U0"}, Prefix: true, Stdout: "@@ -4 +4 @@\n"},
				{Tool: "go", Args: []string{"-C", W, "test"}, Prefix: true},
			}
		}
	})
	ucsWrite(t, h, map[string]string{
		"go.mod":               "module example.com/m\n",
		"internal/x/x.go":      product.String(),
		"internal/x/x_test.go": unreachedTest,
	})
	if err := os.WriteFile(filepath.Join(tmp, "unreached-1.out"), []byte("mode: set\nexample.com/m/internal/x/x.go:2.1,6.9 1 0\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	section := unreachedSection(t, h, tmp, "", "internal/x/x.go", "internal/x/x_test.go")
	if section == nil {
		t.Fatal("no Unreached changes section")
	}
	want := "- `internal/x/x.go:2-6` (first line `var v2 = 2`; changed line 4 `var v4 = 4`): no test this slice added or changed in ./internal/x reaches it (older tests, by any path, are not counted)."
	if lines := unreachedLines(section.Body); !reflect.DeepEqual(lines, []string{want}) {
		t.Errorf("lines = %q, want %q", lines, want)
	}
}

// specNamedProduct holds guard.Check on line 7, inside the range 6-8 the harness
// profile leaves unreached (S1374).
const specNamedProduct = "package x\n\nfunc A(b bool) int {\n\tif !b { return 0 }\n\t_ = b\n\tif guard := b; guard {\n\t\treturn guard.Check(b)\n\t}\n\treturn 1\n}\n"

// specLineAfterProduct holds guard.Check on line 9, the line after the range 6-8
// (S1374).
const specLineAfterProduct = "package x\n\nfunc A(b bool) int {\n\tif !b { return 0 }\n\t_ = b\n\tif guard := b; guard {\n\t\treturn 2\n\t}\n\treturn guard.Check(b)\n}\n"

// implementNamesCheck is a slice Implement text that names guard.Check in
// backticks (S1374).
const implementNamesCheck = "1. Call `guard.Check` before the branch."

// TestUnreachedChangesSectionFlagsASpecNamedRange runs a whole slice whose
// Implement names guard.Check in backticks, and checks that the reviewer brief
// holds the unreached range line that says the spec names it. The brief
// reaching the line proves the wiring from the Implement section (S1374).
func TestUnreachedChangesSectionFlagsASpecNamedRange(t *testing.T) {
	implSlice := sectionsSliceJSON(t, item, [2]string{"Implement", implementNamesCheck})
	h := newHarness(t, func(o *harnessOpts) {
		o.routesFor = func(P, W string) []clitest.Route {
			more := []clitest.Route{
				{Tool: "slicer", Args: []string{"show", item, "--json", "--lean", "--root", W}, Stdout: implSlice},
				{Tool: "slicer", Args: []string{"show", item, "--json", "--lean", "--root", P}, Stdout: implSlice},
				baseOverlayShow(W, "internal/x/x.go", "package x\n"),
				baseOverlayShow(W, "internal/x/x_test.go", unreachedBaseTest),
				{Tool: "git", Args: []string{"-C", W, "diff", "-U0", "--no-renames", "base", "--", "internal/x/x.go"}, Stdout: "@@ -5,0 +6,3 @@\n+a\n+b\n+c\n"},
				{Tool: "git", Args: []string{"-C", W, "diff", "--no-color", "--no-ext-diff", "--no-renames", "--unified=0", "base"}},
				{Tool: "go", Args: []string{"-C", W, "test", "-count=1", "-run", "^(TestNew)$"}, Prefix: true},
			}
			return append(baseOverlayRoutes(W, "internal/x/x.go\x00internal/x/x_test.go\x00", "", more...), ucsWorktree(P, W)...)
		}
	})
	ucsWrite(t, h, map[string]string{
		"go.mod":               "module example.com/m\n",
		"internal/x/x.go":      specNamedProduct,
		"internal/x/x_test.go": unreachedTest,
	})
	// The implementer round runs before the reviewer round, and the engine does
	// not clear the reviewer's process temp directory, so the coverage profile
	// the reviewer's go test would write is put there first.
	h.runner.script = func(req Request, _ int) (Result, error) {
		if req.Role == RoleImplementer {
			dir := runrec.RoleTMPDir(filepath.Dir(h.store.Dir), req.RunID, RoleReviewer, 1)
			if err := os.MkdirAll(dir, 0o700); err != nil {
				t.Error(err)
			}
			if err := os.WriteFile(filepath.Join(dir, "unreached-1.out"), []byte("mode: set\nexample.com/m/internal/x/x.go:6.2,8.3 1 0\n"), 0o600); err != nil {
				t.Error(err)
			}
		}
		return Result{}, nil
	}
	requireState(t, h.start(), runrec.StateAwaitingApproval)
	want := "- `internal/x/x.go:6-8` (first line `if guard := b; guard {`; the spec's Implement names `guard.Check`, which this range holds): no test this slice added or changed in ./internal/x reaches it (older tests, by any path, are not counted)."
	if brief := baseOverlayReviewer(t, h).Brief; !strings.Contains(brief, want) {
		t.Errorf("reviewer brief lacks the flagged range line %q:\n%s", want, brief)
	}
}

// TestUnreachedChangesSectionSpecNameNeedsTheRangeLines: the note comes only when
// the named token is on the range's own lines, and an empty Implement keeps the
// line as it was (S1374).
func TestUnreachedChangesSectionSpecNameNeedsTheRangeLines(t *testing.T) {
	const plain = "- `internal/x/x.go:6-8` (first line `if guard := b; guard {`): no test this slice added or changed in ./internal/x reaches it (older tests, by any path, are not counted)."
	const named = "- `internal/x/x.go:6-8` (first line `if guard := b; guard {`; the spec's Implement names `guard.Check`, which this range holds): no test this slice added or changed in ./internal/x reaches it (older tests, by any path, are not counted)."
	const bare = "- `internal/x/x.go:6-8`: no test this slice added or changed in ./internal/x reaches it (older tests, by any path, are not counted)."
	for _, tc := range []struct {
		name, product, implement string
		missing                  bool
		want                     string
	}{
		{"token on the range lines", specNamedProduct, implementNamesCheck, false, named},
		{"no token in the range", unreachedProduct, implementNamesCheck, false, plain},
		{"token only on the line after", specLineAfterProduct, implementNamesCheck, false, plain},
		{"empty Implement", specNamedProduct, "", false, plain},
		{"file cannot be read", specNamedProduct, implementNamesCheck, true, bare},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tmp := t.TempDir()
			h := unreachedHarness(t, tmp, 0, 0)
			ucsWrite(t, h, map[string]string{"internal/x/x.go": tc.product})
			if tc.missing {
				if err := os.Remove(filepath.Join(h.W, "internal", "x", "x.go")); err != nil {
					t.Fatal(err)
				}
			}
			section := unreachedSection(t, h, tmp, tc.implement, "internal/x/x.go", "internal/x/x_test.go")
			if section == nil {
				t.Fatal("no Unreached changes section")
			}
			if lines := unreachedLines(section.Body); !reflect.DeepEqual(lines, []string{tc.want}) {
				t.Errorf("lines = %q, want %q", lines, tc.want)
			}
		})
	}
}

// TestSpecNamedTokens: only a backticked pkg.Name counts, duplicates collapse, and
// the tokens keep their source order (S1374).
func TestSpecNamedTokens(t *testing.T) {
	for _, tc := range []struct {
		name, implement string
		want            []string
	}{
		{"backticked token", "Call `guard.Check` first.", []string{"guard.Check"}},
		{"bare token is not named", "Call guard.Check first.", nil},
		{"bare token between code spans is not named", "`a.Run`guard.Check`b.Stop`", []string{"a.Run", "b.Stop"}},
		{"backticked non-tokens", "`a b`, `x.go`, `Foo.bar`, `internal/x.go`", nil},
		{"duplicates collapse", "`guard.Check` then `guard.Check` again.", []string{"guard.Check"}},
		{"source order", "`b.Second`, then `a.First`.", []string{"b.Second", "a.First"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := specNamedTokens(tc.implement); !reflect.DeepEqual(got, tc.want) {
				t.Errorf("specNamedTokens = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestUnreachedChangesSectionRunsAtMostThreePackages(t *testing.T) {
	tmp := t.TempDir()
	pkgs := []string{"a", "b", "c", "d"}
	files := map[string]string{"go.mod": "module example.com/m\n"}
	var paths []string
	for k, p := range pkgs {
		files["internal/"+p+"/"+p+".go"] = "package " + p + "\n\nvar V = 1\n"
		files["internal/"+p+"/"+p+"_test.go"] = "package " + p + "\n\nimport \"testing\"\n\nfunc TestNew(t *testing.T) {}\n"
		paths = append(paths, "internal/"+p+"/"+p+".go", "internal/"+p+"/"+p+"_test.go")
		profile := fmt.Sprintf("mode: set\nexample.com/m/internal/%s/%s.go:3.1,3.10 1 0\n", p, p)
		if err := os.WriteFile(filepath.Join(tmp, fmt.Sprintf("unreached-%d.out", k+1)), []byte(profile), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	h := newHarness(t, func(o *harnessOpts) {
		o.routesFor = func(P, W string) []clitest.Route {
			return []clitest.Route{
				{Tool: "git", Args: []string{"-C", W, "show"}, Prefix: true, Exit: 128, Stderr: "fatal: path does not exist in 'base'\n"},
				{Tool: "git", Args: []string{"-C", W, "diff", "-U0"}, Prefix: true, Stdout: "@@ -0,0 +1,3 @@\n"},
				{Tool: "go", Args: []string{"-C", W, "list", "-e", "-json", "./..."}, Stdout: importerJSON("internal/a", "") + importerJSON("internal/b", "") + importerJSON("internal/c", "") + importerJSON("internal/d", "")},
				{Tool: "go", Args: []string{"-C", W, "test"}, Prefix: true},
			}
		}
	})
	ucsWrite(t, h, files)
	section := unreachedSection(t, h, tmp, "", paths...)
	if section == nil {
		t.Fatal("no Unreached changes section")
	}
	var want []string
	for _, p := range pkgs[:3] {
		want = append(want, "- `internal/"+p+"/"+p+".go:3` (first line `var V = 1`): no test this slice added or changed in ./internal/"+p+" reaches it (older tests, by any path, are not counted).")
	}
	want = append(want, "1 more packages were not run (ork runs at most 3).")
	if lines := unreachedLines(section.Body); !reflect.DeepEqual(lines, want) {
		t.Errorf("lines = %q, want %q", lines, want)
	}
	var runs []string
	for _, call := range h.fake.CallsTo("go") {
		if len(call.Args) > 2 && call.Args[2] == "test" {
			runs = append(runs, call.Args[len(call.Args)-1])
		}
	}
	if want := []string{"./internal/a", "./internal/b", "./internal/c"}; !reflect.DeepEqual(runs, want) {
		t.Errorf("go test packages = %v, want %v", runs, want)
	}
}

// TestUnreachedChangesSectionNotesAnImporterTest: a slice test in an
// importing package reaching a listed range notes it on the range's line.
func TestUnreachedChangesSectionNotesAnImporterTest(t *testing.T) {
	const baseLINE = "- `internal/x/x.go:6-8` (first line `if guard := b; guard {`): no test this slice added or changed in ./internal/x reaches it (older tests, by any path, are not counted)"
	both := "mode: set\nexample.com/m/internal/x/x.go:6.2,7.2 1 1\nexample.com/m/internal/x/x.go:8.2,8.3 1 1\n"
	partial := "mode: set\nexample.com/m/internal/x/x.go:6.2,7.2 1 1\nexample.com/m/internal/x/x.go:8.2,8.3 1 0\n"
	neither := "mode: set\nexample.com/m/internal/x/x.go:6.2,7.2 1 0\nexample.com/m/internal/x/x.go:8.2,8.3 1 0\n"
	only8 := "mode: set\nexample.com/m/internal/x/x.go:6.2,7.2 1 0\nexample.com/m/internal/x/x.go:8.2,8.3 1 1\n"
	type importer struct{ pkg, test, profile string }
	cases := []struct {
		name      string
		listed    string
		listExit  int
		importers []importer
		goExit    int // exit for importer go test runs, when any
		baseTest  string
		test      string
		want      []string
		noCliTest bool
		checkArgs bool
	}{
		{name: "FullReach", listed: importerJSON("internal/x", "") + importerJSON("internal/cli", "TestImports", "m/internal/x"), importers: []importer{{"internal/cli", "TestCLI", both}}, want: []string{baseLINE + "; a test this slice added or changed in the importing package ./internal/cli reaches it."}, checkArgs: true},
		{name: "PartialReach", listed: importerJSON("internal/x", "") + importerJSON("internal/cli", "TestImports", "m/internal/x"), importers: []importer{{"internal/cli", "TestCLI", partial}}, want: []string{baseLINE + "; a test this slice added or changed in the importing package ./internal/cli reaches part of it."}},
		{name: "NoReach", listed: importerJSON("internal/x", "") + importerJSON("internal/cli", "TestImports", "m/internal/x"), importers: []importer{{"internal/cli", "TestCLI", neither}}, want: []string{baseLINE + "."}},
		{name: "TwoImporters", listed: importerJSON("internal/x", "") + importerJSON("internal/cli", "TestImports", "m/internal/x") + importerJSON("internal/web", "TestImports", "m/internal/x"), importers: []importer{{"internal/cli", "TestCLI", partial}, {"internal/web", "TestWeb", only8}}, want: []string{baseLINE + "; tests this slice added or changed in the importing packages ./internal/cli, ./internal/web reach it."}},
		{name: "OlderCallerAfterImporter", listed: importerJSON("internal/x", "") + importerJSON("internal/cli", "TestImports", "m/internal/x"), importers: []importer{{"internal/cli", "TestCLI", both}}, baseTest: "package x\n\nimport \"testing\"\n\nfunc TestOld(t *testing.T) { A(false) }\n", test: "package x\n\nimport \"testing\"\n\nfunc TestOld(t *testing.T) { A(false) }\n\nfunc TestNew(t *testing.T) { A(false) }\n", want: []string{baseLINE + "; a test this slice added or changed in the importing package ./internal/cli reaches it; older test `TestOld` calls `A`, so it may reach it."}},
		{name: "NotAnImporter", listed: importerJSON("internal/x", "") + importerJSON("internal/cli", ""), importers: []importer{{"internal/cli", "TestCLI", both}}, want: []string{baseLINE + "."}, noCliTest: true},
		{name: "ImporterRunFails", listed: importerJSON("internal/x", "") + importerJSON("internal/cli", "TestImports", "m/internal/x"), importers: []importer{{"internal/cli", "TestCLI", both}}, goExit: 1, want: []string{baseLINE + ".", "Check incomplete for ./internal/cli: its added or changed tests did not pass with coverage, so what they reach is unknown."}},
		{name: "GoListFails", listed: "", listExit: 1, importers: []importer{{"internal/cli", "TestCLI", both}}, want: []string{baseLINE + ".", "Check incomplete: go list failed, so tests in importing packages were not run."}},
		{name: "FourImporters", listed: importerJSON("internal/x", "") + importerJSON("internal/a", "TestImports", "m/internal/x") + importerJSON("internal/b", "TestImports", "m/internal/x") + importerJSON("internal/c", "TestImports", "m/internal/x") + importerJSON("internal/d", "TestImports", "m/internal/x"), importers: []importer{{"internal/a", "TestA", both}, {"internal/b", "TestB", both}, {"internal/c", "TestC", both}, {"internal/d", "TestD", both}}, want: []string{baseLINE + "; tests this slice added or changed in the importing packages ./internal/a, ./internal/b, ./internal/c reach it.", "1 more importing packages were not run (ork runs at most 3)."}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			tmp := t.TempDir()
			if tc.baseTest == "" {
				tc.baseTest = unreachedBaseTest
			}
			if tc.test == "" {
				tc.test = unreachedTest
			}
			files := map[string]string{"go.mod": "module example.com/m\n\ngo 1.27\n", "internal/x/x.go": unreachedProduct, "internal/x/x_test.go": tc.test}
			var paths []string
			paths = append(paths, "internal/x/x.go", "internal/x/x_test.go")
			for idx, im := range tc.importers {
				dir := im.pkg
				fname := dir[strings.LastIndex(dir, "/")+1:] + "_test.go"
				src := "package " + dir[strings.LastIndex(dir, "/")+1:] + "\n\nimport \"testing\"\n\nfunc " + im.test + "(t *testing.T) {}\n"
				files[dir+"/"+fname] = src
				paths = append(paths, dir+"/"+fname)
				if err := os.WriteFile(filepath.Join(tmp, fmt.Sprintf("unreached-importer-%d.out", idx+1)), []byte(im.profile), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			h := newHarness(t, func(o *harnessOpts) {
				o.routesFor = func(P, W string) []clitest.Route {
					routes := []clitest.Route{
						baseOverlayShow(W, "internal/x/x_test.go", tc.baseTest),
						{Tool: "git", Args: []string{"-C", W, "show"}, Prefix: true, Exit: 128, Stderr: "fatal: path does not exist in 'base'\n"},
						{Tool: "git", Args: []string{"-C", W, "diff", "-U0"}, Prefix: true, Stdout: "@@ -5,0 +6,3 @@\n+a\n+b\n+c\n"},
						{Tool: "go", Args: []string{"-C", W, "test", "-count=1", "-run", "^(TestNew)$", "-covermode=set", "-coverprofile=" + filepath.Join(tmp, "unreached-1.out"), "./internal/x"}},
						{Tool: "go", Args: []string{"-C", W, "list", "-e", "-json", "./..."}, Stdout: tc.listed, Exit: tc.listExit},
					}
					for i, im := range tc.importers {
						routes = append(routes, clitest.Route{Tool: "go", Args: []string{"-C", W, "test", "-count=1", "-run", "^(" + im.test + ")$", "-covermode=set", "-coverpkg=./internal/x", "-coverprofile=" + filepath.Join(tmp, fmt.Sprintf("unreached-importer-%d.out", i+1)), "./" + im.pkg}, Exit: tc.goExit})
					}
					return routes
				}
			})
			ucsWrite(t, h, files)
			if err := os.WriteFile(filepath.Join(tmp, "unreached-1.out"), []byte("mode: set\nexample.com/m/internal/x/x.go:6.2,7.2 1 0\nexample.com/m/internal/x/x.go:8.2,8.3 1 0\n"), 0o600); err != nil {
				t.Fatal(err)
			}
			section := unreachedSection(t, h, tmp, "", paths...)
			if section == nil {
				t.Fatal("no Unreached changes section")
			}
			if lines := unreachedLines(section.Body); !reflect.DeepEqual(lines, tc.want) {
				t.Errorf("lines = %q, want %q\nbody:\n%s", lines, tc.want, section.Body)
			}
			if tc.noCliTest {
				for _, call := range h.fake.CallsTo("go") {
					if len(call.Args) > 0 && call.Args[len(call.Args)-1] == "./internal/cli" {
						t.Errorf("unexpected go test for ./internal/cli: %v", call.Args)
					}
				}
			}
			if tc.checkArgs {
				for _, call := range h.fake.CallsTo("go") {
					if len(call.Args) > 2 && call.Args[2] == "test" && call.Args[len(call.Args)-1] == "./internal/cli" {
						want := []string{"test", "-count=1", "-run", "^(TestCLI)$", "-covermode=set", "-coverpkg=./internal/x", "-coverprofile=" + filepath.Join(tmp, "unreached-importer-1.out"), "./internal/cli"}
						if !reflect.DeepEqual(call.Args[2:], want) {
							t.Errorf("importer go test args = %v, want %v", call.Args[2:], want)
						}
					}
				}
			}
		})
	}
}

// TestUnreachedChangesSectionOnlyInTheReviewerBrief runs a whole slice: the
// reviewer brief gets the section from ork's own coverage run, which fails
// here, and no other role's brief does.
func TestUnreachedChangesSectionOnlyInTheReviewerBrief(t *testing.T) {
	h := ucsReviewerHarness(t, map[string]string{
		"go.mod":               "module example.com/m\n",
		"internal/x/x.go":      unreachedProduct,
		"internal/x/x_test.go": unreachedTest,
	}, "internal/x/x.go\x00internal/x/x_test.go\x00", func(W string) []clitest.Route {
		return []clitest.Route{
			baseOverlayShow(W, "internal/x/x.go", "package x\n"),
			baseOverlayShow(W, "internal/x/x_test.go", unreachedBaseTest),
			{Tool: "go", Args: []string{"-C", W, "test", "-count=1", "-run", "^(TestNew)$"}, Prefix: true, Exit: 1},
		}
	})
	requireState(t, h.start(), runrec.StateAwaitingApproval)
	seen := map[string]bool{}
	for _, req := range h.runner.requests() {
		seen[req.Role] = true
		has := strings.Contains(req.Brief, "## Unreached changes\n\n"+unreachedIntro)
		if want := req.Role == RoleReviewer; has != want {
			t.Errorf("%s brief holds an Unreached changes section = %v, want %v", req.Role, has, want)
		}
		if req.Role == RoleReviewer && !strings.Contains(req.Brief, "Check incomplete for ./internal/x: the added or changed tests did not pass with coverage; trace it yourself.") {
			t.Errorf("reviewer brief lacks the coverage run's Check incomplete line:\n%s", req.Brief)
		}
	}
	for _, role := range []string{RoleReviewer, RoleGate} {
		if !seen[role] {
			t.Fatalf("role %s did not run: %v", role, h.runner.roles())
		}
	}
}

// unreachedLines returns the body lines after the intro.
func unreachedLines(body string) []string {
	var lines []string
	for _, line := range strings.Split(strings.TrimPrefix(body, unreachedIntro), "\n") {
		if strings.TrimSpace(line) != "" {
			lines = append(lines, line)
		}
	}
	return lines
}
