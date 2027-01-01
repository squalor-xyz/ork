// SPDX-License-Identifier: GPL-3.0-or-later

package engine

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/squalor-xyz/ork/internal/clitest"
	"github.com/squalor-xyz/ork/internal/registry"
	"github.com/squalor-xyz/ork/internal/runrec"
)

const apiBase900 = "package x\n\nimport \"fmt\"\n\nfunc Show(n int) string { return fmt.Sprint(n) }\n"
const apiBranch900 = "package x\n\nimport (\n\t\"fmt\"\n\t\"strings\"\n)\n\nconst prefix = \"n\"\n\n// label is new.\nfunc label(n int) string { return prefix + strings.Repeat(\"!\", n) }\n\nfunc Show(n int) string { return label(n) + fmt.Sprint(n) }\n"
const fixtureBase900 = "package x\n\nimport \"testing\"\n\nvar names = []string{\"a\"}\n\nfunc views() []string { return []string{\"a\"} }\n\nfunc TestOld(t *testing.T) {}\n"
const fixtureBranch900 = "package x\n\nimport \"testing\"\n\nvar names = []string{\"a\", \"b\"}\n\nfunc views() []string { return []string{\"a\", \"b\"} }\n\nfunc render() string { return \"b\" }\n\nfunc TestOld(t *testing.T) { _ = render() }\n\nfunc TestNew(t *testing.T) { _ = render() }\n"
const apiIntro900 = "A \"Base bodies, this slice's API kept\" line reverts every function body of the file to the base but keeps the declarations this slice added and the signatures it changed, so tests that call a new helper or a changed signature still build, and a test of the new behavior or of a new call should fail. Add -run NAME before the package to run one test. It reverts this file only: every other changed file stays as on the branch, so a test whose new behavior lives in another changed file still passes under it; use that file's own entry. A function this slice added keeps its branch body, so a test that calls only an entirely new function still passes under it; such a test turns red only under the plain revert command."

func TestBaseOverlayAddedTestsComeFirst(t *testing.T)                   { checkAddedFirst900(t, false) }
func TestBaseOverlayAddedTestsKeepSourceOrderWithoutABase(t *testing.T) { checkAddedFirst900(t, true) }
func checkAddedFirst900(t *testing.T, unreadable bool) {
	t.Helper()
	base := "package x\n"
	for i := range 25 {
		base += fmt.Sprintf("func Test%02d(t *T) {}\n", i)
	}
	branch := base + "func TestNew(t *T) {}\n"
	if unreadable {
		base = overlayBaseUnreadable
	}
	h := overlayBaseSourceHarness(t, map[string]string{"internal/x/a_test.go": branch}, map[string]string{"internal/x/a_test.go": base}, "internal/x/a.go\x00internal/x/a_test.go\x00", false, clitest.Reply{})
	req, body, _ := overlayVetResult(t, h)
	var want []string
	if !unreadable {
		want = append(want, wantOverlayTestLine(h, req, "TestNew", 1))
	}
	for i := range 20 {
		want = append(want, wantOverlayTestLine(h, req, fmt.Sprintf("Test%02d", i), 1))
	}
	if got := overlayTestLines(body); !reflect.DeepEqual(got, want) {
		t.Errorf("added-first lines = %q, want %q", got, want)
	}
	left := 5
	if unreadable {
		left = 6
	}
	if !strings.Contains(body, fmt.Sprintf("%d more test lines were left out (ork lists at most 20).", left)) {
		t.Error("missing left-out count")
	}
	note := "Test lines for tests this slice added come first and have their own cap of 20."
	if strings.Contains(body, note) == unreadable {
		t.Error("added-first intro does not match listed tests")
	}
}

func apiHarness900(t *testing.T, replies ...clitest.Reply) *harness {
	t.Helper()
	return overlayBaseSourceHarness(t, map[string]string{"internal/x/a.go": apiBranch900, "internal/x/a_test.go": "package x\nfunc TestOne(t *T) {}\n"}, map[string]string{"internal/x/a.go": apiBase900}, "internal/x/a.go\x00internal/x/a_test.go\x00", false, replies...)
}

func TestBaseOverlayAPIKeptLine(t *testing.T) {
	h := apiHarness900(t, clitest.Reply{})
	req, body, _ := overlayVetResult(t, h)
	file := filepath.Join(req.TMPDir, "overlay-1-api.json")
	command := "go -C " + ShellWord(h.W) + " test -overlay " + ShellWord(file) + " -count=1 ./internal/x"
	want := "  - Base bodies, this slice's API kept (`prefix`, `label` from the branch; every function body of this file from the base, so the slice's new behavior and new calls in this file are off): `" + command + "`. New functions keep their branch body here (`label`), so a test that calls only them still passes; run the plain revert command above for such a test."
	if !strings.Contains(body, wantOverlayTestLine(h, req, "TestOne", 1)+"\n"+want+"\n") {
		t.Errorf("missing consecutive API sub-line: %s", body)
	}
	if strings.Count(body, apiIntro900) != 1 {
		t.Error("API intro not listed once")
	}
	if strings.Contains(body, baseOverlayAPIKeptFailHint) {
		t.Error("API line that builds carries the failure hint")
	}
	merged := filepath.Join(req.TMPDir, "api", "internal/x/a.go")
	if got, want := baseOverlayReplace(t, file), map[string]string{wantOverlayKey(h.W, "internal/x/a.go"): merged}; !reflect.DeepEqual(got, want) {
		t.Errorf("API Replace = %v, want %v", got, want)
	}
	got, err := os.ReadFile(merged)
	if err != nil {
		t.Fatal(err)
	}
	// The expected merge is independently specified here; the pure merge tests
	// also compare each declaration and import.
	wantSource := []byte("package x\n\nimport (\n\t\"fmt\"\n\t\"strings\"\n)\n\nfunc Show(n int) string { return fmt.Sprint(n) }\n\nconst prefix = \"n\"\n\n// label is new.\nfunc label(n int) string { return prefix + strings.Repeat(\"!\", n) }\n")
	if !bytes.Equal(got, wantSource) {
		t.Errorf("API source = %s, want %s", got, wantSource)
	}
	calls := baseOverlayVetCalls(h)
	if len(calls) == 0 || calls[len(calls)-1].Args[4] != file {
		t.Errorf("last vet did not use API overlay: %v", calls)
	}
	if got := len(h.calls("git", "-C", h.W, "show", "base:internal/x/a.go")); got != 3 {
		t.Errorf("API overlay reread the product base: %d reads, want 3", got)
	}
	for _, call := range baseOverlayReviewerGoCalls(h) {
		if slices.Contains(call.Args, file) && call.Args[2] != "vet" {
			t.Errorf("API tests ran automatically: %v", call)
		}
	}
}

func TestBaseOverlayAPIKeptLineWhenTheEntryDoesNotBuild(t *testing.T) {
	h := apiHarness900(t, clitest.Reply{Exit: 1, Stderr: "internal/x/c.go:1:1: undefined: helper"}, clitest.Reply{})
	_, body, entries := overlayVetResult(t, h)
	if len(entries) != 1 || !strings.HasPrefix(entries[0], "- `internal/x/a.go`: does not build:") || !strings.Contains(body, entries[0]+"\n  - Base bodies, this slice's API kept") {
		t.Errorf("API line missing after failed entry: %s", body)
	}
	if !strings.Contains(body, "overlay-1-api.json") || strings.Count(body, apiIntro900) != 1 {
		t.Error("failed entry lost API command or intro")
	}
}

func TestBaseOverlayAPIKeptIntroNamesUnwiredSeams(t *testing.T) {
	h := apiHarness900(t, clitest.Reply{})
	_, body, _ := overlayVetResult(t, h)
	if got := strings.Count(body, baseOverlayAPIKeptIntro); got != 1 {
		t.Errorf("API intro count = %d, want 1: %s", got, body)
	}
	for _, words := range []string{"seam", "call count above zero"} {
		if !strings.Contains(baseOverlayAPIKeptIntro, words) {
			t.Errorf("API intro does not name %q", words)
		}
	}
}

func TestBaseOverlayAPIKeptLineThatDoesNotBuild(t *testing.T) {
	plain := apiHarness900(t, clitest.Reply{})
	overlayVetResult(t, plain)
	seq := make([]clitest.Reply, len(baseOverlayVetCalls(plain)))
	seq[len(seq)-1] = clitest.Reply{Exit: 1, Stderr: "internal/x/a.go:3:2: undefined: gone"}
	h := apiHarness900(t, seq...)
	_, body, _ := overlayVetResult(t, h)
	want := "  - Base bodies, this slice's API kept (`prefix`, `label` from the branch): does not build: internal/x/a.go:3:2: undefined: gone."
	if !strings.Contains(body, want) {
		t.Errorf("missing API failure: %s", body)
	}
	if strings.Count(body, want+baseOverlayAPIKeptFailHint) != 1 {
		t.Errorf("API failure lacks the hint once, right after it: %s", body)
	}
	if strings.Contains(body, "overlay-1-api.json") || strings.Contains(body, apiIntro900) {
		t.Error("failed API overlay offered command or intro")
	}
	if strings.Contains(body, "Sample of a real `go vet` failure") {
		t.Error("API vet supplied the main overlay failure sample")
	}
}

func TestBaseOverlayNoAPIKeptLineWhenOnlyBodiesChange(t *testing.T) {
	h := overlayBaseSourceHarness(t, map[string]string{"internal/x/a.go": "package x\nfunc f() int { return 2 }\n"}, map[string]string{"internal/x/a.go": "package x\nfunc f() int { return 1 }\n"}, "internal/x/a.go\x00", false, clitest.Reply{})
	req, body, _ := overlayVetResult(t, h)
	if strings.Contains(body, "Base bodies") || strings.Contains(body, apiIntro900) {
		t.Error("body-only change got API text")
	}
	file := filepath.Join(req.TMPDir, "overlay-1-api.json")
	if _, err := os.Stat(file); !os.IsNotExist(err) {
		t.Errorf("unexpected API file: %v", err)
	}
	for _, call := range baseOverlayVetCalls(h) {
		if slices.Contains(call.Args, file) {
			t.Error("body-only API vet")
		}
	}
}

func TestBaseOverlayNoAPIKeptLineForANewOrMissingProductFile(t *testing.T) {
	for _, isNew := range []bool{true, false} {
		t.Run(fmt.Sprint(isNew), func(t *testing.T) {
			files := map[string]string{}
			if isNew {
				files["internal/x/a.go"] = apiBranch900
			}
			h := overlayBaseSourceHarness(t, files, nil, "internal/x/a.go\x00", isNew, clitest.Reply{})
			_, body, _ := overlayVetResult(t, h)
			if strings.Contains(body, "Base bodies") {
				t.Error("new or missing product got API line")
			}
			// Existing implementer, reviewer and gate reads; no additional API git read.
			if got := len(h.calls("git", "-C", h.W, "show", "base:internal/x/a.go")); got != 3 {
				t.Errorf("product git shows = %d, want 3", got)
			}
		})
	}
}

func fixtureHarness900(t *testing.T, changed, file string, replies ...clitest.Reply) *harness {
	t.Helper()
	return overlayBaseSourceHarness(t, map[string]string{file: fixtureBranch900}, map[string]string{file: fixtureBase900}, changed, false, replies...)
}

func TestBaseOverlayFixtureRevertForATestFileWithoutAProductEntry(t *testing.T) {
	h := fixtureHarness900(t, "internal/x/a.go\x00internal/y/y_test.go\x00", "internal/y/y_test.go", clitest.Reply{})
	req, body, _ := overlayVetResult(t, h)
	file := filepath.Join(req.TMPDir, "overlay-fixture-1.json")
	command := "go -C " + ShellWord(h.W) + " test -overlay " + ShellWord(file) + " -count=1"
	want := "- Fixture revert `internal/y/y_test.go`: `" + command + " ./internal/y`. It reverts `names`, `views` to the base and keeps every Test function and every declaration this slice added, so a test that needs a fixture the slice changed should fail.\n  - Test `TestNew`: `" + command + " -run TestNew ./internal/y`"
	if !strings.Contains(body, want) {
		t.Errorf("missing fixture lines: %s", body)
	}
	merged := filepath.Join(req.TMPDir, "fixture", "internal/y/y_test.go")
	if got, want := baseOverlayReplace(t, file), map[string]string{wantOverlayKey(h.W, "internal/y/y_test.go"): merged}; !reflect.DeepEqual(got, want) {
		t.Errorf("fixture Replace = %v, want %v", got, want)
	}
	got, err := os.ReadFile(merged)
	if err != nil {
		t.Fatal(err)
	}
	wantSource, _, err := fixtureRevertSource("internal/y/y_test.go", []byte(fixtureBase900), []byte(fixtureBranch900))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, wantSource) {
		t.Errorf("fixture source = %s, want %s", got, wantSource)
	}
	calls := baseOverlayVetCalls(h)
	if len(calls) == 0 || calls[len(calls)-1].Args[4] != file {
		t.Errorf("last vet did not use fixture overlay: %v", calls)
	}
	for _, call := range baseOverlayReviewerGoCalls(h) {
		if slices.Contains(call.Args, file) && call.Args[2] != "vet" {
			t.Errorf("fixture tests ran automatically: %v", call)
		}
	}
}

func TestBaseOverlayFixtureRevertInATestOnlyChange(t *testing.T) {
	h := fixtureHarness900(t, "internal/y/y_test.go\x00", "internal/y/y_test.go", clitest.Reply{})
	_, body, _ := overlayVetResult(t, h)
	pos := strings.Index(body, "- Fixture revert")
	if pos < 0 || pos >= strings.Index(body, overlayTestOnlyWant) {
		t.Errorf("fixture line missing before test-only note: %s", body)
	}
	want := "- Focused test `TestNew` (`internal/y/y_test.go`): `go -C " + ShellWord(h.W) + " test -count=1 -run TestNew ./internal/y`"
	if got := focusedTestLines(body); !reflect.DeepEqual(got, []string{want}) {
		t.Errorf("focused lines = %q", got)
	}
}

func TestBaseOverlayNoFixtureRevertWhenThePackageHasAProductEntry(t *testing.T) {
	h := fixtureHarness900(t, "internal/x/a.go\x00internal/x/a_test.go\x00", "internal/x/a_test.go", clitest.Reply{})
	_, body, _ := overlayVetResult(t, h)
	if strings.Contains(body, "Fixture revert") {
		t.Error("fixture overlay offered for product package")
	}
}

func TestBaseOverlayFixtureRevertThatDoesNotBuild(t *testing.T) {
	h := fixtureHarness900(t, "internal/y/y_test.go\x00", "internal/y/y_test.go", clitest.Reply{Exit: 1, Stderr: "internal/y/y_test.go:4:2: undefined: z"})
	_, body, _ := overlayVetResult(t, h)
	want := "- Fixture revert `internal/y/y_test.go`: does not build: internal/y/y_test.go:4:2: undefined: z."
	if !strings.Contains(body, want) {
		t.Errorf("missing fixture failure: %s", body)
	}
	if len(overlayTestLines(body)) != 0 || strings.Contains(body, "overlay-fixture-1.json") {
		t.Error("failed fixture offered Test line or command")
	}
}

func TestBaseOverlayFixtureRevertCaps(t *testing.T) {
	for _, count := range []int{21, 22} {
		t.Run(fmt.Sprint(count), func(t *testing.T) {
			files, bases := map[string]string{}, map[string]string{}
			changed := ""
			for i := range count {
				f := fmt.Sprintf("internal/y/f%02d_test.go", i)
				files[f], bases[f] = fixtureBranch900, fixtureBase900
				changed += f + "\x00"
			}
			h := overlayBaseSourceHarness(t, files, bases, changed, false, clitest.Reply{})
			req, body, _ := overlayVetResult(t, h)
			if got := strings.Count(body, "- Fixture revert `"); got != 20 {
				t.Errorf("fixture lines = %d, want 20", got)
			}
			noun := "lines were"
			if count == 21 {
				noun = "line was"
			}
			if !strings.Contains(body, fmt.Sprintf("%d more fixture revert %s left out (ork lists at most 20).", count-20, noun)) {
				t.Error("missing fixture cap notice")
			}
			if _, err := os.Stat(filepath.Join(req.TMPDir, "overlay-fixture-21.json")); !os.IsNotExist(err) {
				t.Errorf("fixture beyond cap written: %v", err)
			}
		})
	}
}

// TestBaseOverlayFixtureRevertTestCap: the changed TestOld takes a place in the
// shared cap of 20 after the added tests, so 20 added tests leave out 1 line and
// 21 leave out 2 (adj 1294).
func TestBaseOverlayFixtureRevertTestCap(t *testing.T) {
	for _, count := range []int{20, 21} {
		t.Run(fmt.Sprint(count), func(t *testing.T) {
			branch := fixtureBranch900
			for i := 1; i < count; i++ {
				branch += fmt.Sprintf("\nfunc Test%02d(t *testing.T) {}\n", i)
			}
			h := overlayBaseSourceHarness(t, map[string]string{"internal/y/y_test.go": branch}, map[string]string{"internal/y/y_test.go": fixtureBase900}, "internal/y/y_test.go\x00", false, clitest.Reply{})
			req, body, _ := overlayVetResult(t, h)
			var want []string
			for i := range 20 {
				name := fmt.Sprintf("Test%02d", i)
				if i == 0 {
					name = "TestNew"
				}
				want = append(want, "  - Test `"+name+"`: `go -C "+ShellWord(h.W)+" test -overlay "+ShellWord(filepath.Join(req.TMPDir, "overlay-fixture-1.json"))+" -count=1 -run "+name+" ./internal/y`")
			}
			if got := overlayTestLines(body); !reflect.DeepEqual(got, want) {
				t.Errorf("fixture test lines = %q, want %q", got, want)
			}
			left := count - 19
			noun := "lines were"
			if left == 1 {
				noun = "line was"
			}
			if !strings.Contains(body, fmt.Sprintf("%d more fixture test %s left out (ork lists at most 20).", left, noun)) {
				t.Error("missing fixture test cap notice")
			}
		})
	}
}

// TestBaseOverlayNamedTestsDropUnrelated: a candidate the slice names narrows the
// entry to the added and named tests, in that order, and counts the rest (adj 1294).
func TestBaseOverlayNamedTestsDropUnrelated(t *testing.T) {
	base := "package x\nfunc TestPlainOne(t *T) {}\nfunc TestNamed(t *T) {}\nfunc TestPlainTwo(t *T) {}\n"
	branch := base + "func TestAdded(t *T) {}\n"
	h := overlaySliceHarness(t, map[string]string{"internal/x/a_test.go": branch}, map[string]string{"internal/x/a_test.go": base}, "internal/x/a.go\x00internal/x/a_test.go\x00", false, "- `TestNamed` checks the named path.", clitest.Reply{})
	req, body, _ := overlayVetResult(t, h)
	want := []string{wantOverlayTestLine(h, req, "TestAdded", 1), wantOverlayTestLine(h, req, "TestNamed", 1)}
	if got := overlayTestLines(body); !reflect.DeepEqual(got, want) {
		t.Fatalf("test lines = %q, want %q", got, want)
	}
	if !strings.Contains(body, "2 other tests were left out") {
		t.Fatalf("missing left-out sentence: %s", body)
	}
}

// TestBaseOverlayDiskReadCountsATestNarrowedOut: a test the narrowing leaves out
// still counts for the disk-read sentence, so the passing entry does not say the
// package passes in full (S715, adj 1294).
func TestBaseOverlayDiskReadCountsATestNarrowedOut(t *testing.T) {
	source := "package x\nfunc TestNamed(t *T) {}\nfunc TestReadsA(t *T) { _, _ = os.ReadFile(\"a.go\") }\n"
	h := ucsReviewerHarness(t, map[string]string{"internal/x/a_test.go": source}, overlayDiskReadChanged, func(W string) []clitest.Route {
		return []clitest.Route{
			{Tool: "slicer", Args: []string{"show", item, "--json", "--lean", "--root", W}, Stdout: sectionsSliceJSON(t, item, [2]string{"Failing tests", "- `TestNamed` checks the named path."})},
			{Tool: "go", Args: []string{"-C", W, "vet"}, Prefix: true, Seq: []clitest.Reply{{}}},
			{Tool: "go", Args: []string{"-C", W, "test"}, Prefix: true, Seq: []clitest.Reply{{}}},
			baseOverlayShow(W, "internal/x/a.go", "package x\n"),
			baseOverlayShow(W, "internal/x/a_test.go", source),
		}
	})
	req, body, entries := overlayVetResult(t, h)
	if want := []string{overlayDiskReadHead(h, req, "internal/x/a.go", 1) + ". " + overlayDiskReadEntryNote}; !reflect.DeepEqual(entries, want) {
		t.Fatalf("entries = %q, want %q", entries, want)
	}
	if got, want := overlayTestLines(body), []string{wantOverlayTestLine(h, req, "TestNamed", 1)}; !reflect.DeepEqual(got, want) {
		t.Fatalf("test lines = %q, want %q", got, want)
	}
}

// TestBaseOverlayChangedTestListedWithoutAName: with no named test, an existing
// test whose body differs from the base is listed and the unchanged one is not
// (adj 1294).
func TestBaseOverlayChangedTestListedWithoutAName(t *testing.T) {
	base := "package x\nfunc TestChanged(t *T) {}\nfunc TestSame(t *T) {}\n"
	branch := "package x\nfunc TestChanged(t *T) { _ = 1 }\nfunc TestSame(t *T) {}\n"
	h := overlayBaseSourceHarness(t, map[string]string{"internal/x/a_test.go": branch}, map[string]string{"internal/x/a_test.go": base}, "internal/x/a.go\x00internal/x/a_test.go\x00", false, clitest.Reply{})
	req, body, _ := overlayVetResult(t, h)
	if got, want := overlayTestLines(body), []string{wantOverlayTestLine(h, req, "TestChanged", 1)}; !reflect.DeepEqual(got, want) {
		t.Fatalf("test lines = %q, want %q", got, want)
	}
	if !strings.Contains(body, "1 other test was left out") {
		t.Fatalf("missing singular left-out sentence: %s", body)
	}
}

// ork:passes-on-base
// TestBaseOverlayNoNamedOrChangedTestKeepsAllLines: a named test outside the
// package's candidate files and no changed body list every test as before.
func TestBaseOverlayNoNamedOrChangedTestKeepsAllLines(t *testing.T) {
	source := "package x\nfunc TestOne(t *T) {}\nfunc TestTwo(t *T) {}\n"
	h := overlaySliceHarness(t, map[string]string{"internal/x/a_test.go": source}, map[string]string{"internal/x/a_test.go": source}, "internal/x/a.go\x00internal/x/a_test.go\x00", false, "- `TestElsewhere` (`internal/y/y_test.go`): checks the other package.", clitest.Reply{})
	req, body, _ := overlayVetResult(t, h)
	want := []string{wantOverlayTestLine(h, req, "TestOne", 1), wantOverlayTestLine(h, req, "TestTwo", 1)}
	if got := overlayTestLines(body); !reflect.DeepEqual(got, want) {
		t.Fatalf("test lines = %q, want %q", got, want)
	}
	if strings.Contains(body, "left out: the slice's Failing tests") {
		t.Fatalf("left-out sentence without a named or changed test: %s", body)
	}
}

// TestBaseOverlayFixtureRevertListsNamedAndChangedTests: a fixture revert lists
// the added test, then the existing named and changed tests, and counts the
// other existing test (adj 1294).
func TestBaseOverlayFixtureRevertListsNamedAndChangedTests(t *testing.T) {
	base := "package x\nimport \"testing\"\n\nvar names = []string{\"a\"}\n\nfunc TestNamed(t *testing.T) {}\n\nfunc TestChanged(t *testing.T) {}\n\nfunc TestOther(t *testing.T) {}\n"
	branch := "package x\nimport \"testing\"\n\nvar names = []string{\"a\", \"b\"}\n\nfunc TestNamed(t *testing.T) {}\n\nfunc TestChanged(t *testing.T) { _ = names }\n\nfunc TestOther(t *testing.T) {}\n\nfunc TestAdded(t *testing.T) {}\n"
	h := overlaySliceHarness(t, map[string]string{"internal/y/y_test.go": branch}, map[string]string{"internal/y/y_test.go": base}, "internal/y/y_test.go\x00", false, "- `TestNamed` checks the base path.", clitest.Reply{})
	req, body, _ := overlayVetResult(t, h)
	command := "go -C " + ShellWord(h.W) + " test -overlay " + ShellWord(filepath.Join(req.TMPDir, "overlay-fixture-1.json")) + " -count=1"
	var want []string
	for _, name := range []string{"TestAdded", "TestNamed", "TestChanged"} {
		want = append(want, "  - Test `"+name+"`: `"+command+" -run "+name+" ./internal/y`")
	}
	if got := overlayTestLines(body); !reflect.DeepEqual(got, want) {
		t.Fatalf("fixture test lines = %q, want %q", got, want)
	}
	if !strings.Contains(body, "1 other test was left out") {
		t.Fatalf("missing left-out sentence: %s", body)
	}
}

// TestBaseOverlayReviewerBriefUsesTheSliceFailingTests: the reviewer's Base
// overlays entry names the test the slice's Failing tests section names and
// leaves out an unchanged, unnamed one (adj 1294).
func TestBaseOverlayReviewerBriefUsesTheSliceFailingTests(t *testing.T) {
	source := "package x\nfunc TestNamed(t *T) {}\nfunc TestUnnamed(t *T) {}\n"
	h := overlaySliceHarness(t, map[string]string{"internal/x/a_test.go": source}, map[string]string{"internal/x/a_test.go": source}, "internal/x/a.go\x00internal/x/a_test.go\x00", false, "- `TestNamed` checks the path.", clitest.Reply{})
	req, body, _ := overlayVetResult(t, h)
	if got, want := overlayTestLines(body), []string{wantOverlayTestLine(h, req, "TestNamed", 1)}; !reflect.DeepEqual(got, want) {
		t.Fatalf("test lines = %q, want %q", got, want)
	}
	if !strings.Contains(body, "1 other test was left out") {
		t.Fatalf("missing left-out sentence: %s", body)
	}
}

const testFileBase943 = "package x\nimport \"testing\"\nfunc TestOld(t *testing.T) {}\n"
const testFileBranch943 = "package x\nimport \"testing\"\nfunc TestRenamed(t *testing.T) {}\n"
const testFileGuard943 = "package x\nimport \"testing\"\nfunc TestGuard(t *testing.T) {}\n"

func testFileHarness943(t *testing.T, reply clitest.Reply) *harness {
	t.Helper()
	return overlayBaseSourceHarness(t, map[string]string{"internal/x/a_test.go": testFileBranch943, "internal/x/guard_test.go": testFileGuard943}, map[string]string{"internal/x/a_test.go": testFileBase943, "internal/x/guard_test.go": overlayBaseAbsent}, "internal/x/a_test.go\x00internal/x/guard_test.go\x00", false, reply)
}

func testFileLines943(body string) []string {
	var lines []string
	for _, line := range strings.Split(body, "\n") {
		if strings.HasPrefix(line, "- Test file revert `") {
			lines = append(lines, line)
		}
	}
	return lines
}

func TestBaseOverlayTestFileRevertForAGuardInAnotherFile(t *testing.T) {
	h := testFileHarness943(t, clitest.Reply{})
	req, body, _ := overlayVetResult(t, h)
	file := filepath.Join(req.TMPDir, "overlay-testfile-1.json")
	command := "go -C " + ShellWord(h.W) + " test -overlay " + ShellWord(file) + " -count=1"
	want := "- Test file revert `internal/x/a_test.go`: `" + command + " ./internal/x`. It puts the base version of `internal/x/a_test.go` back while every other file stays as on the branch, so a test this slice added elsewhere in the package that guards `internal/x/a_test.go` should fail."
	if got := testFileLines943(body); !reflect.DeepEqual(got, []string{want}) {
		t.Fatalf("test file revert lines = %q, want %q", got, want)
	}
	if !strings.Contains(body, want+"\n  - Test `TestGuard`: `"+command+" -run TestGuard ./internal/x`") {
		t.Error("missing guard sub-line")
	}
	copy := filepath.Join(req.TMPDir, "testfile", "internal/x/a_test.go")
	if got := baseOverlayReplace(t, file); !reflect.DeepEqual(got, map[string]string{wantOverlayKey(h.W, "internal/x/a_test.go"): copy}) {
		t.Errorf("test file Replace = %v", got)
	}
	if got, err := os.ReadFile(copy); err != nil || string(got) != testFileBase943 {
		t.Errorf("base copy = %q, %v", got, err)
	}
	if strings.Index(body, want) > strings.Index(body, overlayTestOnlyWant) {
		t.Error("test file revert follows closing test-only note")
	}
	for _, call := range baseOverlayReviewerGoCalls(h) {
		if !reflect.DeepEqual(call.Args, []string{"-C", h.W, "vet", "-overlay", file, "./internal/x"}) {
			t.Errorf("unexpected Go call: %v", call.Args)
		}
	}
	if len(baseOverlayVetCalls(h)) != 1 {
		t.Error("missing single test file vet")
	}
}

func TestBaseOverlayTestFileRevertNeedsAnAddedTestElsewhere(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct{ name, other, base, aBase, changed string }{
		{"qualifying", testFileGuard943, overlayBaseAbsent, testFileBase943, "internal/x/a_test.go\x00internal/x/guard_test.go\x00"},
		{"unchanged tests", testFileGuard943, testFileGuard943, testFileBase943, "internal/x/a_test.go\x00internal/x/guard_test.go\x00"},
		{"other package", testFileGuard943, overlayBaseAbsent, testFileBase943, "internal/x/a_test.go\x00internal/y/guard_test.go\x00"},
		{"product change", testFileGuard943, overlayBaseAbsent, testFileBase943, "internal/x/a_test.go\x00internal/x/guard_test.go\x00internal/z/a.go\x00"},
		{"not in base", testFileGuard943, overlayBaseAbsent, overlayBaseAbsent, "internal/x/a_test.go\x00internal/x/guard_test.go\x00"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			other := "internal/x/guard_test.go"
			if tc.name == "other package" {
				other = "internal/y/guard_test.go"
			}
			h := overlayBaseSourceHarness(t, map[string]string{"internal/x/a_test.go": testFileBase943, other: tc.other}, map[string]string{"internal/x/a_test.go": tc.aBase, other: tc.base}, tc.changed, false, clitest.Reply{})
			_, body, _ := overlayVetResult(t, h)
			want := 0
			if tc.name == "qualifying" {
				want = 1
			}
			if got := len(testFileLines943(body)); got != want {
				t.Errorf("test file revert count = %d, want %d", got, want)
			}
		})
	}
}

func TestBaseOverlayTestFileRevertVetFailure(t *testing.T) {
	h := testFileHarness943(t, clitest.Reply{Exit: 1, Stderr: "undefined: old"})
	_, body, _ := overlayVetResult(t, h)
	if got := testFileLines943(body); !reflect.DeepEqual(got, []string{"- Test file revert `internal/x/a_test.go`: does not build: undefined: old."}) {
		t.Fatalf("test file failure lines = %q", got)
	}
	if strings.Contains(body, "overlay-testfile-1.json") || len(overlayTestLines(body)) != 0 {
		t.Error("failed test file overlay offered command or sub-line")
	}
}

func TestBaseOverlayTestFileRevertCapped(t *testing.T) {
	for _, count := range []int{21, 22} {
		t.Run(fmt.Sprint(count), func(t *testing.T) {
			files, bases := map[string]string{}, map[string]string{}
			changed := "internal/x/guard_test.go\x00"
			guard := "package x\nimport \"testing\"\n"
			for i := range count {
				guard += fmt.Sprintf("func TestGuard%02d(t *testing.T) {}\n", i)
			}
			files["internal/x/guard_test.go"], bases["internal/x/guard_test.go"] = guard, overlayBaseAbsent
			for i := range count {
				f := fmt.Sprintf("internal/x/f%02d_test.go", i)
				files[f], bases[f] = testFileBase943, testFileBase943
				changed += f + "\x00"
			}
			h := overlayBaseSourceHarness(t, files, bases, changed, false, clitest.Reply{})
			req, body, _ := overlayVetResult(t, h)
			if got := len(testFileLines943(body)); got != 20 {
				t.Fatalf("test file revert lines = %d, want 20", got)
			}
			noun := "lines were"
			if count == 21 {
				noun = "line was"
			}
			if !strings.Contains(body, fmt.Sprintf("%d more test file revert %s left out (ork lists at most 20).", count-20, noun)) {
				t.Error("missing revert cap notice")
			}
			var want []string
			for i := range 20 {
				want = append(want, fmt.Sprintf("  - Test `TestGuard%02d`: `go -C %s test -overlay %s -count=1 -run TestGuard%02d ./internal/x`", i, ShellWord(h.W), ShellWord(filepath.Join(req.TMPDir, "overlay-testfile-1.json")), i))
			}
			if got := overlayTestLines(body); !reflect.DeepEqual(got, want) {
				t.Errorf("test file sub-lines = %q, want %q", got, want)
			}
			if !strings.Contains(body, fmt.Sprintf("%d more test file test lines were left out (ork lists at most 20).", 20*count-20)) {
				t.Error("missing test cap notice")
			}
			if _, err := os.Stat(filepath.Join(req.TMPDir, "overlay-testfile-21.json")); !os.IsNotExist(err) {
				t.Errorf("overlay beyond cap written: %v", err)
			}
		})
	}
}

const olderBinaryNote = "Note: an ork binary older than this slice's code made this list, so it may offer commands that do not build."

func behindFunc(v bool) func(context.Context, registry.Project) bool {
	return func(context.Context, registry.Project) bool { return v }
}

// baseOverlayRoutes answers the three git reads that list the slice's changed
// paths against the merge base "base".
func baseOverlayRoutes(W, changed, untracked string, extra ...clitest.Route) []clitest.Route {
	return append([]clitest.Route{
		{Tool: "git", Args: []string{"-C", W, "merge-base", "main", "HEAD"}, Stdout: "base\n"},
		{Tool: "git", Args: []string{"-C", W, "diff", "--name-only", "-z", "--no-renames", "--no-relative", "base"}, Stdout: changed},
		{Tool: "git", Args: []string{"-C", W, "ls-files", "--others", "--exclude-standard", "-z", "--full-name"}, Stdout: untracked},
	}, extra...)
}

func TestBaseOverlayAndUntestedCallSitesShareOneBranchRead(t *testing.T) {
	h := ucsReviewerHarness(t, ucsReviewerFiles, "internal/x/x.go\x00", ucsXRoutes)
	requireState(t, h.start(), runrec.StateAwaitingApproval)
	implementers, reviewers, gates := 0, 0, 0
	for _, req := range h.runner.requests() {
		if req.Role == RoleImplementer {
			implementers++
		}
		if req.Role == RoleGate {
			gates++
		}
		if req.Role != RoleReviewer {
			continue
		}
		reviewers++
		base, hasBase := baseOverlayBody(req.Brief)
		ucs, hasUCS := ucsBody(req.Brief)
		if !hasBase || !strings.Contains(base, "overlay-1.json") || !hasUCS || !strings.Contains(ucs, "- `Helper`") {
			t.Errorf("reviewer sections missing: base = %q, call sites = %q", base, ucs)
		}
	}
	for _, args := range [][]string{
		{"-C", h.P, "symbolic-ref", "--short", "HEAD"},
		{"-C", h.W, "merge-base", "main", "HEAD"},
		{"-C", h.W, "diff", "--name-only"},
		{"-C", h.W, "ls-files", "--others", "--exclude-standard", "-z", "--full-name"},
	} {
		// Each implementer round reads the branch once more than before: the round
		// check reads it (S1452). Each reviewer and gate round shares one branch read.
		want := 2*implementers + reviewers + gates
		if args[2] == "symbolic-ref" {
			// Reused setup also reads the base branch before roles (S1021).
			want++
		}
		if args[2] != "ls-files" {
			// The first round reads the merge base and the branch for the Committed
			// work section (S1385). It reads no untracked files.
			want++
		}
		if reads := h.calls("git", args...); len(reads) != want {
			t.Errorf("git %v: %d reads for %d implementer, %d reviewer and %d gate rounds, want %d including setup", args, len(reads), implementers, reviewers, gates, want)
		}
	}
}

func baseOverlayShow(W, path, stdout string) clitest.Route {
	return clitest.Route{Tool: "git", Args: []string{"-C", W, "show", "base:" + path}, Stdout: stdout}
}

// baseOverlayNotInBase is the answer git gives for a path the base lacks.
func baseOverlayNotInBase(W, path string) clitest.Route {
	return clitest.Route{Tool: "git", Args: []string{"-C", W, "show", "base:" + path}, Exit: 128, Stderr: fmt.Sprintf("fatal: path '%s' does not exist in 'base'\n", path)}
}

// baseOverlayReviewer returns the reviewer's request of a finished run.
func baseOverlayReviewer(t *testing.T, h *harness) Request {
	t.Helper()
	for _, req := range h.runner.requests() {
		if req.Role == RoleReviewer {
			return req
		}
	}
	t.Fatalf("no reviewer ran: %v", h.runner.roles())
	return Request{}
}

// baseOverlayBody returns the body of the brief's Base overlays section.
func baseOverlayBody(brief string) (string, bool) {
	_, body, found := strings.Cut(brief, "## Base overlays\n\n")
	if !found {
		return "", false
	}
	body, _, _ = strings.Cut(body, "\n## ")
	return body, true
}

// baseOverlayEntries returns the entry lines of the section body.
func baseOverlayEntries(body string) []string {
	var out []string
	for _, line := range strings.Split(body, "\n") {
		if strings.HasPrefix(line, "- `") {
			out = append(out, line)
		}
	}
	return out
}

func baseOverlayReplace(t *testing.T, file string) map[string]string {
	t.Helper()
	raw, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	var doc struct{ Replace map[string]string }
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatalf("%s: %v", file, err)
	}
	return doc.Replace
}

func baseOverlayCommand(W, tmp string, n int, dir string) string {
	return fmt.Sprintf("go -C %s test -overlay %s -count=1 ./%s", ShellWord(W), ShellWord(filepath.Join(tmp, fmt.Sprintf("overlay-%d.json", n))), dir)
}

func baseOverlayVetCalls(h *harness) []clitest.Call {
	var calls []clitest.Call
	for _, call := range baseOverlayReviewerGoCalls(h) {
		if len(call.Args) > 2 && call.Args[2] == "vet" {
			calls = append(calls, call)
		}
	}
	return calls
}

// baseOverlayReviewerGoCalls excludes the gate's fresh overlay probes. List
// calls have no overlay argument, so select those between reviewer and gate vet.
func baseOverlayReviewerGoCalls(h *harness) []clitest.Call {
	var tmp string
	for _, req := range h.runner.requests() {
		if req.Role == RoleReviewer {
			tmp = req.TMPDir
			break
		}
	}
	var calls []clitest.Call
	for _, call := range h.fake.CallsTo("go") {
		if len(call.Args) > 4 && call.Args[3] == "-overlay" && !strings.HasPrefix(call.Args[4], tmp+string(filepath.Separator)) {
			break
		}
		calls = append(calls, call)
	}
	return calls
}

func baseOverlayReviewerCalls(h *harness, args ...string) [][]string {
	var calls [][]string
	for _, call := range baseOverlayReviewerGoCalls(h) {
		if len(call.Args) >= len(args) && reflect.DeepEqual(call.Args[:len(args)], args) {
			calls = append(calls, call.Args)
		}
	}
	return calls
}

func TestBaseOverlayOtherFilesSkipTrackingPaths(t *testing.T) {
	tracking := []string{".slicer/index.json", ".slicer/config.json", ".slicer/slices/S04.json", "landed-changed/S04.md"}
	h := newHarness(t, func(o *harnessOpts) {
		o.routesFor = func(P, W string) []clitest.Route {
			return baseOverlayRoutes(W, "internal/x/x.go\x00README.md\x00docs/landed-changed/notes.md\x00"+strings.Join(tracking, "\x00")+"\x00", "",
				baseOverlayShow(W, "internal/x/x.go", "package x\n"), baseOverlayShow(W, "README.md", "readme"), baseOverlayShow(W, "docs/landed-changed/notes.md", "notes"))
		}
	})
	req, body, entries := overlayVetResult(t, h)
	requireOtherFileLines(t, body, h.W, []string{"README.md", "docs/landed-changed/notes.md"})
	want := []string{"- `internal/x/x.go`: `" + baseOverlayCommand(h.W, req.TMPDir, 1, "internal/x") + "`"}
	if !reflect.DeepEqual(entries, want) {
		t.Errorf("Go entries = %q, want %q", entries, want)
	}
	for _, p := range tracking {
		if strings.Contains(body, p) || len(h.calls("git", "-C", h.W, "show", "base:"+p)) != 0 {
			t.Errorf("tracking path read or shown: %s", p)
		}
	}
}

func TestBaseOverlayTrackingPathsDoNotCountTowardOtherFileLimit(t *testing.T) {
	h := newHarness(t, func(o *harnessOpts) {
		o.routesFor = func(P, W string) []clitest.Route {
			changed := ".slicer/index.json\x00.slicer/slices/S04.json\x00landed-changed/S04.md\x00"
			var extra []clitest.Route
			for i := 25; i >= 1; i-- {
				p := fmt.Sprintf("docs/f%02d.md", i)
				changed += p + "\x00"
				extra = append(extra, baseOverlayShow(W, p, "doc"))
			}
			return baseOverlayRoutes(W, changed, "", extra...)
		}
	})
	_, body, _ := overlayVetResult(t, h)
	var want []string
	for i := 1; i <= 20; i++ {
		want = append(want, fmt.Sprintf("docs/f%02d.md", i))
	}
	requireOtherFileLines(t, body, h.W, want)
	if !strings.Contains(body, "5 more changed other files were left out") || strings.Contains(body, ".slicer/") || strings.Contains(body, "landed-changed/") {
		t.Errorf("wrong limit notice or tracking paths: %s", body)
	}
}

// A tracking-only or empty diff is an empty round (S1452): no reviewer starts,
// so the overlay reads no base file. The cases are NoSectionForTrackingOnlyDiff
// (false, true) and NoSectionWithoutChangedFiles (empty).
func TestBaseOverlayNoSectionForTrackingOnlyDiff(t *testing.T) {
	const paths = ".slicer/index.json\x00landed-changed/S04.md\x00"
	for _, tc := range []struct{ name, changed, untracked string }{
		{"false", paths, ""},
		{"true", "", paths},
		{"empty", "", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := newHarness(t, func(o *harnessOpts) {
				o.routesFor = func(P, W string) []clitest.Route { return baseOverlayRoutes(W, tc.changed, tc.untracked) }
			})
			h.start()
			for _, req := range h.runner.requests() {
				if req.Role == RoleReviewer {
					t.Errorf("reviewer started for a tracking-only diff")
				}
			}
			if calls := h.calls("git", "-C", h.W, "show"); len(calls) != 0 {
				t.Errorf("tracking-only git show calls: %v", calls)
			}
		})
	}
}

// importerJSON emits the same concatenated object stream as go list.
func importerJSON(pkg, field string, imports ...string) string {
	doc := map[string]any{"ImportPath": "m/" + pkg, "Module": map[string]string{"Path": "m"}}
	if pkg == "." {
		doc["ImportPath"] = "m"
	}
	if field != "" {
		doc[field] = imports
	}
	data, _ := json.Marshal(doc)
	return string(data) + "\n"
}

func importerHarness(t *testing.T, changed, listed string, listExit int, vet ...clitest.Reply) *harness {
	t.Helper()
	return newHarness(t, func(o *harnessOpts) {
		o.routesFor = func(P, W string) []clitest.Route {
			extra := []clitest.Route{
				{Tool: "go", Args: []string{"-C", W, "list", "-e", "-json", "./..."}, Stdout: listed, Exit: listExit},
				{Tool: "go", Args: []string{"-C", W, "vet"}, Prefix: true, Seq: vet},
			}
			for _, p := range strings.Split(strings.TrimSuffix(changed, "\x00"), "\x00") {
				extra = append(extra, baseOverlayShow(W, p, "package x\n"))
			}
			return baseOverlayRoutes(W, changed, "", extra...)
		}
	})
}

func importerLines(body string) []string {
	var lines []string
	for _, line := range strings.Split(body, "\n") {
		if strings.HasPrefix(line, "- Importer ") {
			lines = append(lines, line)
		}
	}
	return lines
}

func importerLine(W, tmp, file string, n int, pkg string) string {
	return "- Importer `./" + pkg + "` of `" + file + "`: `" + baseOverlayCommand(W, tmp, n, pkg) + "`"
}

func TestBaseOverlayListsDirectImporterPackages(t *testing.T) {
	listed := importerJSON("internal/x", "Imports", "m/internal/x") +
		importerJSON("internal/tui", "TestImports", "m/internal/x", "m/internal/x") +
		importerJSON("internal/cli", "Imports", "m/internal/x") +
		importerJSON("internal/ext", "XTestImports", "m/internal/x") +
		importerJSON("internal/far", "Imports", "m/internal/cli") + importerJSON("internal/z", "")
	h := importerHarness(t, "internal/x/x.go\x00", listed, 0, clitest.Reply{})
	req, body, entries := overlayVetResult(t, h)
	var want []string
	for _, pkg := range []string{"internal/cli", "internal/ext", "internal/tui"} {
		want = append(want, importerLine(h.W, req.TMPDir, "internal/x/x.go", 1, pkg))
		calls := h.calls("go", "-C", h.W, "vet", "-overlay", filepath.Join(req.TMPDir, "overlay-1.json"), "./"+pkg)
		if len(calls) != 1 {
			t.Errorf("importer %s vet calls = %v", pkg, calls)
		}
	}
	if got := importerLines(body); !reflect.DeepEqual(got, want) {
		t.Errorf("importer lines = %q, want %q", got, want)
	}
	if len(entries) != 1 || strings.Index(body, want[0]) < strings.Index(body, entries[0]) {
		t.Errorf("Go entry count or importer order: %s", body)
	}
	if calls := baseOverlayReviewerCalls(h, "-C", h.W, "list"); !reflect.DeepEqual(calls, [][]string{{"-C", h.W, "list", "-e", "-json", "./..."}}) {
		t.Errorf("list calls = %v", calls)
	}
}

func TestBaseOverlayImporterLinePerRevertedFile(t *testing.T) {
	listed := importerJSON("internal/x", "") + importerJSON("internal/y", "") + importerJSON("internal/cli", "Imports", "m/internal/x", "m/internal/y")
	h := importerHarness(t, "internal/y/b.go\x00internal/x/a.go\x00", listed, 0, clitest.Reply{})
	req, body, _ := overlayVetResult(t, h)
	want := []string{importerLine(h.W, req.TMPDir, "internal/x/a.go", 1, "internal/cli"), importerLine(h.W, req.TMPDir, "internal/y/b.go", 2, "internal/cli")}
	if got := importerLines(body); !reflect.DeepEqual(got, want) {
		t.Errorf("per-file importer lines = %q, want %q", got, want)
	}
	if calls := baseOverlayReviewerCalls(h, "-C", h.W, "list"); len(calls) != 1 {
		t.Errorf("list calls = %v", calls)
	}
}

func TestBaseOverlayImporterThatDoesNotBuildIsReported(t *testing.T) {
	listed := importerJSON("internal/x", "") + importerJSON("internal/cli", "Imports", "m/internal/x") + importerJSON("internal/tui", "Imports", "m/internal/x")
	h := importerHarness(t, "internal/x/x.go\x00", listed, 0, clitest.Reply{}, clitest.Reply{Exit: 1, Stderr: "undefined helper"}, clitest.Reply{})
	req, body, _ := overlayVetResult(t, h)
	want := []string{"- Importer `./internal/cli` of `internal/x/x.go`: does not build: undefined helper.", importerLine(h.W, req.TMPDir, "internal/x/x.go", 1, "internal/tui")}
	if got := importerLines(body); !reflect.DeepEqual(got, want) {
		t.Errorf("importer build results = %q, want %q", got, want)
	}
}

func TestBaseOverlayImporterListFailureIsAdvisory(t *testing.T) {
	for _, mode := range []string{"exit", "json"} {
		t.Run(mode, func(t *testing.T) {
			exit, listed := 1, ""
			if mode == "json" {
				exit, listed = 0, "{invalid"
			}
			h := importerHarness(t, "internal/x/x.go\x00", listed, exit, clitest.Reply{})
			req, body, entries := overlayVetResult(t, h)
			if len(entries) != 1 || !strings.Contains(entries[0], baseOverlayCommand(h.W, req.TMPDir, 1, "internal/x")) || len(importerLines(body)) != 0 || strings.Count(body, "Check incomplete: the packages that import the reverted files could not be listed") != 1 {
				t.Errorf("missing advisory list failure with own command: %s", body)
			}
		})
	}
}

func TestBaseOverlayNoImporterListWhenNoOverlayBuilds(t *testing.T) {
	for _, builds := range []bool{true, false} {
		t.Run(fmt.Sprint(builds), func(t *testing.T) {
			vet := clitest.Reply{}
			if !builds {
				vet = clitest.Reply{Exit: 1, Stderr: "undefined helper"}
			}
			h := importerHarness(t, "internal/x/x.go\x00", importerJSON("internal/x", "")+importerJSON("internal/cli", "Imports", "m/internal/x"), 0, vet)
			_, body, _ := overlayVetResult(t, h)
			want := 0
			if builds {
				want = 1
			}
			if len(importerLines(body)) != want || len(baseOverlayReviewerCalls(h, "-C", h.W, "list")) != want {
				t.Errorf("builds %v: wrong importer lines or list calls: %s", builds, body)
			}
		})
	}
}

func TestBaseOverlayImporterListLimit(t *testing.T) {
	listed := importerJSON("internal/x", "") + importerJSON("internal/y", "")
	for i := 12; i >= 1; i-- {
		listed += importerJSON(fmt.Sprintf("internal/c%02d", i), "Imports", "m/internal/x", "m/internal/y")
	}
	h := importerHarness(t, "internal/y/b.go\x00internal/x/a.go\x00", listed, 0, clitest.Reply{})
	req, body, _ := overlayVetResult(t, h)
	var want []string
	for i := 1; i <= 12; i++ {
		want = append(want, importerLine(h.W, req.TMPDir, "internal/x/a.go", 1, fmt.Sprintf("internal/c%02d", i)))
	}
	for i := 1; i <= 8; i++ {
		want = append(want, importerLine(h.W, req.TMPDir, "internal/y/b.go", 2, fmt.Sprintf("internal/c%02d", i)))
	}
	if got := importerLines(body); !reflect.DeepEqual(got, want) || !strings.Contains(body, "4 more importer lines were left out (ork lists at most 20).") {
		t.Errorf("wrong capped importer list: %q; body: %s", got, body)
	}
}

func overlayVetHarness(t *testing.T, changed string, isNew bool, replies ...clitest.Reply) *harness {
	t.Helper()
	return newHarness(t, func(o *harnessOpts) {
		o.routesFor = func(P, W string) []clitest.Route {
			extra := []clitest.Route{{Tool: "go", Args: []string{"-C", W, "vet"}, Prefix: true, Seq: replies}}
			for _, p := range strings.Split(strings.TrimRight(changed, "\x00"), "\x00") {
				if isNew {
					extra = append(extra, baseOverlayNotInBase(W, p))
				} else {
					extra = append(extra, baseOverlayShow(W, p, "package x\n"))
				}
			}
			return baseOverlayRoutes(W, changed, "", extra...)
		}
	})
}

func overlayVetResult(t *testing.T, h *harness) (Request, string, []string) {
	t.Helper()
	requireState(t, h.start(), runrec.StateAwaitingApproval)
	req := baseOverlayReviewer(t, h)
	body, found := baseOverlayBody(req.Brief)
	if !found {
		t.Fatal("missing Base overlays section")
	}
	return req, body, baseOverlayEntries(body)
}

const overlayPassWant = "Passes in full with this file reverted: no test in the package fails for this change, so no test in this package covers it."
const overlayPointerWant = "A test in a package that imports this one may still cover it: see the importer lines below."
const overlayTestOnlyWant = "Every changed Go file is a test file, so a base overlay cannot isolate the product change: the tests are part of the change. Read each file's base version with `git show` instead."

func overlayPassHarness(t *testing.T, changed string, isNew bool, vet clitest.Reply, tests ...clitest.Reply) *harness {
	t.Helper()
	return overlayPassHarnessStep(t, 0, changed, isNew, vet, tests...)
}

// overlayPassHarnessStep is overlayPassHarness with a Deps.Now clock that moves
// by step on each call (zero means one second).
func overlayPassHarnessStep(t *testing.T, step time.Duration, changed string, isNew bool, vet clitest.Reply, tests ...clitest.Reply) *harness {
	t.Helper()
	return newHarness(t, func(o *harnessOpts) {
		o.clockStep = step
		o.routesFor = func(P, W string) []clitest.Route {
			extra := []clitest.Route{
				{Tool: "go", Args: []string{"-C", W, "vet"}, Prefix: true, Seq: []clitest.Reply{vet}},
				{Tool: "go", Args: []string{"-C", W, "test"}, Prefix: true, Seq: tests},
			}
			for _, p := range strings.Split(strings.TrimRight(changed, "\x00"), "\x00") {
				if isNew {
					extra = append(extra, baseOverlayNotInBase(W, p))
				} else {
					extra = append(extra, baseOverlayShow(W, p, "package x\n"))
				}
			}
			return baseOverlayRoutes(W, changed, "", extra...)
		}
	})
}

func TestBaseOverlayMarksPackagePassWithFileReverted(t *testing.T) {
	h := overlayPassHarness(t, "internal/x/a.go\x00internal/x/b.go\x00", false, clitest.Reply{}, clitest.Reply{}, clitest.Reply{Exit: 1})
	req, _, entries := overlayVetResult(t, h)
	want := []string{
		"- `internal/x/a.go`: `" + baseOverlayCommand(h.W, req.TMPDir, 1, "internal/x") + "`. " + overlayPassWant,
		"- `internal/x/b.go`: `" + baseOverlayCommand(h.W, req.TMPDir, 2, "internal/x") + "`",
	}
	if !reflect.DeepEqual(entries, want) {
		t.Errorf("entries = %q, want %q", entries, want)
	}
	var wantCalls []clitest.Call
	for i := 1; i <= 2; i++ {
		for _, verb := range []string{"vet", "test"} {
			args := []string{"-C", h.W, verb, "-overlay", filepath.Join(req.TMPDir, fmt.Sprintf("overlay-%d.json", i))}
			if verb == "test" {
				args = append(args, "-count=1")
			}
			wantCalls = append(wantCalls, clitest.Call{Tool: "go", Args: append(args, "./internal/x")})
		}
	}
	wantCalls = append(wantCalls, clitest.Call{Tool: "go", Args: []string{"-C", h.W, "list", "-e", "-json", "./..."}})
	if got := baseOverlayReviewerGoCalls(h); !reflect.DeepEqual(got, wantCalls) {
		t.Errorf("go calls = %v, want %v", got, wantCalls)
	}
}

// TestCheckTestCount: the -count a slice's Check runs a package with, for the
// automatic base-overlay pass run (S1693, Implement 1).
func TestCheckTestCount(t *testing.T) {
	for _, tc := range []struct {
		name, check, pkg string
		want             int
	}{
		{"no go test line", "- `go vet ./...` exits 0.", "./internal/cli", 1},
		{"empty body", "", "./internal/cli", 1},
		{"named package", "- `go test -count=20 -run TestX ./internal/cli` exits 0.", "./internal/cli", 20},
		{"other package", "- `go test -count=20 -run TestX ./internal/cli` exits 0.", "./internal/engine", 1},
		{"all packages", "- `go test -count=5 ./...` exits 0.", "./internal/engine", 5},
		{"largest of two", "- `go test -count=3 ./internal/x` exits 0.\n- `go test -count=7 ./internal/x` exits 0.", "./internal/x", 7},
		{"with -C", "- `go -C /w test -count=4 ./internal/x` exits 0.", "./internal/x", 4},
		{"capped", "- `go test -count=500 ./internal/x` exits 0.", "./internal/x", 20},
		{"zero", "- `go test -count=0 ./internal/x` exits 0.", "./internal/x", 1},
		{"not a number", "- `go test -count=x ./internal/x` exits 0.", "./internal/x", 1},
		{"one", "- `go test -count=1 ./internal/x` exits 0.", "./internal/x", 1},
		{"not go test", "- `go vet -count=9 ./internal/x` exits 0.", "./internal/x", 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := checkTestCount(tc.check, tc.pkg); got != tc.want {
				t.Errorf("checkTestCount(%q, %q) = %d, want %d", tc.check, tc.pkg, got, tc.want)
			}
		})
	}
}

// TestBaseOverlayPassRunUsesTheCheckCount: the automatic pass run carries the
// -count the Check runs the package with, and the pass note names it (S1693,
// Implement 2-4).
func TestBaseOverlayPassRunUsesTheCheckCount(t *testing.T) {
	const check = "- `go test -count=20 -run TestA ./internal/x` exits 0."
	h := overlayPassHarness(t, "internal/x/a.go\x00", false, clitest.Reply{}, clitest.Reply{})
	e := &Engine{d: h.deps, proj: h.proj}
	tmp := t.TempDir()
	section := e.baseOverlaySection(context.Background(), runrec.Record{Worktree: h.W}, tmp, branchChangeResult{MergeBase: "base", Paths: []string{"internal/x/a.go"}}, check, nil)
	if section == nil {
		t.Fatal("no Base overlays section")
	}
	want := "- `internal/x/a.go`: `" + baseOverlayCommand(h.W, tmp, 1, "internal/x") + "`. " +
		"Passes in full with this file reverted (run 20 times, as the Check runs it): " + strings.TrimPrefix(overlayPassWant, "Passes in full with this file reverted: ")
	if got := baseOverlayEntries(section.Body); !reflect.DeepEqual(got, []string{want}) {
		t.Errorf("entries = %q, want %q", got, []string{want})
	}
	tests := baseOverlayReviewerCalls(h, "-C", h.W, "test")
	wantTests := [][]string{{"-C", h.W, "test", "-overlay", filepath.Join(tmp, "overlay-1.json"), "-count=20", "./internal/x"}}
	if !reflect.DeepEqual(tests, wantTests) {
		t.Errorf("test calls = %v, want %v", tests, wantTests)
	}
}

// TestBaseOverlayFlagsASlowPackageRun: an entry whose automatic package run took
// a minute or more says so and points to -run NAME (S1684, Implement 1-3).
func TestBaseOverlayFlagsASlowPackageRun(t *testing.T) {
	const slow = " The full package run took 90s; add -run NAME before the package to run one test."
	for _, tc := range []struct {
		name string
		step time.Duration
		test clitest.Reply
		tail func(command string) string
	}{
		{"slow pass", 90 * time.Second, clitest.Reply{}, func(c string) string { return "`" + c + "`. " + overlayPassWant + slow }},
		{"fast pass", 10 * time.Second, clitest.Reply{}, func(c string) string { return "`" + c + "`. " + overlayPassWant }},
		{"slow fail", 90 * time.Second, clitest.Reply{Exit: 1}, func(c string) string { return "`" + c + "`." + slow }},
		{"fast fail", 10 * time.Second, clitest.Reply{Exit: 1}, func(c string) string { return "`" + c + "`" }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := overlayPassHarnessStep(t, tc.step, "internal/x/a.go\x00", false, clitest.Reply{}, tc.test)
			req, _, entries := overlayVetResult(t, h)
			want := "- `internal/x/a.go`: " + tc.tail(baseOverlayCommand(h.W, req.TMPDir, 1, "internal/x"))
			if !reflect.DeepEqual(entries, []string{want}) {
				t.Errorf("entries = %q, want %q", entries, []string{want})
			}
		})
	}
}

func TestBaseOverlayNoPassNoteWhenVetFails(t *testing.T) {
	for _, fails := range []bool{false, true} {
		t.Run(fmt.Sprint(fails), func(t *testing.T) {
			vet := clitest.Reply{}
			if fails {
				vet = clitest.Reply{Exit: 1, Stderr: "undefined helper"}
			}
			h := overlayPassHarness(t, "internal/x/a.go\x00", false, vet, clitest.Reply{})
			req, _, entries := overlayVetResult(t, h)
			want := "- `internal/x/a.go`: `" + baseOverlayCommand(h.W, req.TMPDir, 1, "internal/x") + "`. " + overlayPassWant
			if fails {
				want = "- `internal/x/a.go`: does not build: undefined helper. Trace its base version with `git -C " + ShellWord(h.W) + " show " + ShellWord("base:internal/x/a.go") + "` instead."
			}
			if !reflect.DeepEqual(entries, []string{want}) {
				t.Errorf("entries = %q, want %q", entries, want)
			}
			wantCalls := 1
			if fails {
				wantCalls = 0
			}
			if calls := baseOverlayReviewerCalls(h, "-C", h.W, "test"); len(calls) != wantCalls {
				t.Errorf("test calls = %v, vet fails = %v", calls, fails)
			}
		})
	}
}

func TestBaseOverlayPassNoteNeedsAnExitZeroTestRun(t *testing.T) {
	for _, mode := range []string{"pass", "fail", "missing", "timeout"} {
		t.Run(mode, func(t *testing.T) {
			reply := clitest.Reply{}
			if mode == "fail" {
				reply.Exit = 1
			}
			h := overlayPassHarness(t, "internal/x/a.go\x00", false, clitest.Reply{}, reply)
			ctx, cancel := context.WithTimeout(context.Background(), time.Second)
			defer cancel()
			if mode == "missing" {
				h.deps.GoBin = filepath.Join(h.W, "missing-go")
			}
			if mode == "timeout" {
				// Vet succeeds, then the test process runs until its parent deadline.
				bin := filepath.Join(t.TempDir(), "go")
				if err := os.WriteFile(bin, []byte("#!/bin/sh\nif [ \"$3\" = vet ]; then exit 0; fi\nwhile :; do :; done\n"), 0700); err != nil {
					t.Fatal(err)
				}
				h.deps.GoBin = bin
			}
			e := &Engine{d: h.deps, proj: h.proj}
			section := e.baseOverlaySection(ctx, runrec.Record{Worktree: h.W}, t.TempDir(), branchChangeResult{MergeBase: "base", Paths: []string{"internal/x/a.go"}}, "", nil)
			entries := baseOverlayEntries(section.Body)
			if len(entries) != 1 {
				t.Fatalf("entries = %q", entries)
			}
			wantSuffix := "`"
			if mode == "pass" {
				wantSuffix += ". " + overlayPassWant
			}
			if !strings.Contains(entries[0], " test -overlay ") || !strings.HasSuffix(entries[0], wantSuffix) {
				t.Errorf("%s entry = %q, want command ending %q", mode, entries[0], wantSuffix)
			}
			if mode == "timeout" && ctx.Err() != context.DeadlineExceeded {
				t.Error("test run did not reach its deadline")
			}
		})
	}
}

func TestBaseOverlayPassRunSetsNoEditor(t *testing.T) {
	serial(t)
	t.Setenv("EDITOR", "vi")
	t.Setenv("VISUAL", "vi")
	h := overlayPassHarness(t, "internal/x/a.go\x00", false, clitest.Reply{}, clitest.Reply{})
	bin := filepath.Join(t.TempDir(), "go")
	script := "#!/bin/sh\nif [ \"$3\" = vet ]; then exit 0; fi\nif [ \"$3\" = test ]; then if [ \"$EDITOR\" = false ] && [ \"$VISUAL\" = false ]; then exit 0; fi; exit 1; fi\nexit 0\n"
	if err := os.WriteFile(bin, []byte(script), 0700); err != nil {
		t.Fatal(err)
	}
	h.deps.GoBin = bin
	e := &Engine{d: h.deps, proj: h.proj}
	section := e.baseOverlaySection(context.Background(), runrec.Record{Worktree: h.W}, t.TempDir(), branchChangeResult{MergeBase: "base", Paths: []string{"internal/x/a.go"}}, "", nil)
	entries := baseOverlayEntries(section.Body)
	if len(entries) != 1 {
		t.Fatalf("entries = %q", entries)
	}
	if !strings.HasSuffix(entries[0], "`. "+overlayPassWant) {
		t.Errorf("entry = %q, want pass note suffix", entries[0])
	}
}

func TestBaseOverlayPassNoteOnNewFile(t *testing.T) {
	h := overlayPassHarness(t, "internal/x/new.go\x00", true, clitest.Reply{}, clitest.Reply{})
	req, _, entries := overlayVetResult(t, h)
	want := "- `internal/x/new.go` (new in this slice; the overlay hides it): `" + baseOverlayCommand(h.W, req.TMPDir, 1, "internal/x") + "`. " + overlayPassWant
	if !reflect.DeepEqual(entries, []string{want}) {
		t.Errorf("entries = %q, want %q", entries, want)
	}
}

// TestBaseOverlayNewFileFirst: a Go file new in the slice is listed and numbered
// before the changed files the base holds, and each base copy is read once.
func TestBaseOverlayNewFileFirst(t *testing.T) {
	h := newHarness(t, func(o *harnessOpts) {
		o.routesFor = func(P, W string) []clitest.Route {
			return baseOverlayRoutes(W, "internal/x/a.go\x00internal/x/z.go\x00", "",
				clitest.Route{Tool: "go", Args: []string{"-C", W, "vet"}, Prefix: true, Seq: []clitest.Reply{{}}},
				clitest.Route{Tool: "go", Args: []string{"-C", W, "test"}, Prefix: true, Seq: []clitest.Reply{{}}},
				baseOverlayShow(W, "internal/x/a.go", "package x\n"), baseOverlayNotInBase(W, "internal/x/z.go"))
		}
	})
	req, _, entries := overlayVetResult(t, h)
	want := []string{
		"- `internal/x/z.go` (new in this slice; the overlay hides it): `" + baseOverlayCommand(h.W, req.TMPDir, 1, "internal/x") + "`",
		"- `internal/x/a.go`: `" + baseOverlayCommand(h.W, req.TMPDir, 2, "internal/x") + "`",
	}
	// An entry may carry a pass note after its command, so compare prefixes.
	if len(entries) != len(want) {
		t.Fatalf("entries = %q, want %q", entries, want)
	}
	for i := range want {
		if !strings.HasPrefix(entries[i], want[i]) {
			t.Errorf("entry %d = %q, want prefix %q", i+1, entries[i], want[i])
		}
	}
	for i, file := range []string{"internal/x/z.go", "internal/x/a.go"} {
		replace := baseOverlayReplace(t, filepath.Join(req.TMPDir, fmt.Sprintf("overlay-%d.json", i+1)))
		if got, ok := replace[overlayKey(h.W, file)]; !ok || len(replace) != 1 || (file == "internal/x/z.go") != (got == "") {
			t.Errorf("overlay-%d.json = %v, want one entry for %s", i+1, replace, file)
		}
	}
	// Each build of the section vets overlay-1.json once and reads each base copy
	// once; the untested call sites section reads each file once more.
	sections := 0
	for _, call := range h.fake.CallsTo("go") {
		if len(call.Args) > 4 && call.Args[2] == "vet" && call.Args[3] == "-overlay" && filepath.Base(call.Args[4]) == "overlay-1.json" {
			sections++
		}
	}
	for _, file := range []string{"internal/x/a.go", "internal/x/z.go"} {
		if shows := h.calls("git", "-C", h.W, "show", "base:"+file); sections == 0 || len(shows) != sections+1 {
			t.Errorf("git show base:%s ran %d times for %d sections, want one per section and one for call sites", file, len(shows), sections)
		}
	}
}

// overlayImporterPassHarness routes go list, go vet (replies in call order: each
// file's own vet, then each importer's) and go test, with the base reads.
func overlayImporterPassHarness(t *testing.T, changed, listed string, listExit int, vets, tests []clitest.Reply) *harness {
	t.Helper()
	return newHarness(t, func(o *harnessOpts) {
		o.routesFor = func(P, W string) []clitest.Route {
			extra := []clitest.Route{
				{Tool: "go", Args: []string{"-C", W, "list", "-e", "-json", "./..."}, Stdout: listed, Exit: listExit},
				{Tool: "go", Args: []string{"-C", W, "vet"}, Prefix: true, Seq: vets},
				{Tool: "go", Args: []string{"-C", W, "test"}, Prefix: true, Seq: tests},
			}
			for _, p := range strings.Split(strings.TrimSuffix(changed, "\x00"), "\x00") {
				extra = append(extra, baseOverlayShow(W, p, "package x\n"))
			}
			return baseOverlayRoutes(W, changed, "", extra...)
		}
	})
}

// TestBaseOverlayPassNoteImporters: each case is one old test; the importer
// lines of NamesImporterThatDoesNotBuild are asserted by
// TestBaseOverlayImporterThatDoesNotBuildIsReported (same listing and vet
// replies).
func TestBaseOverlayPassNoteImporters(t *testing.T) {
	x, cli := importerJSON("internal/x", ""), importerJSON("internal/cli", "Imports", "m/internal/x")
	ptr := " " + overlayPointerWant
	noBuild := func(pkg string) string {
		return " `./" + pkg + "` does not build with this file reverted, so code or a test there uses it."
	}
	fail := clitest.Reply{Exit: 1, Stderr: "undefined helper"}
	far := x + importerJSON("internal/far", "Imports", "m/internal/cli")
	one := []string{"internal/x/x.go"}
	for _, tc := range []struct {
		name, listed string
		listExit     int
		vets         []clitest.Reply
		files, tails []string
	}{
		{"NamesImporterThatDoesNotBuild", x + cli + importerJSON("internal/tui", "Imports", "m/internal/x"), 0, []clitest.Reply{{}, fail, {}}, one, []string{ptr + noBuild("internal/cli")}},
		{"PointsToImporterLines", x + cli + importerJSON("internal/tui", "TestImports", "m/internal/x"), 0, []clitest.Reply{{}}, one, []string{ptr}},
		{"NamesOnlyThatFilesImporters", importerJSON("internal/a", "") + importerJSON("internal/b", "") + importerJSON("internal/ca", "Imports", "m/internal/a") + importerJSON("internal/cb", "Imports", "m/internal/b"),
			0, []clitest.Reply{{}, {}, fail, {}}, []string{"internal/a/a.go", "internal/b/b.go"}, []string{ptr + noBuild("internal/ca"), ptr}},
		{"HasNoImporterSentenceWithoutImporters/none", far, 0, []clitest.Reply{{}}, one, []string{""}},
		{"HasNoImporterSentenceWithoutImporters/exit", "", 1, []clitest.Reply{{}}, one, []string{""}},
		{"HasNoImporterSentenceWithoutImporters/json", "{invalid", 0, []clitest.Reply{{}}, one, []string{""}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := overlayImporterPassHarness(t, strings.Join(tc.files, "\x00")+"\x00", tc.listed, tc.listExit, tc.vets, []clitest.Reply{{}})
			req, _, entries := overlayVetResult(t, h)
			var want []string
			for i, f := range tc.files {
				want = append(want, "- `"+f+"`: `"+baseOverlayCommand(h.W, req.TMPDir, i+1, filepath.Dir(f))+"`. "+overlayPassWant+tc.tails[i])
			}
			if !reflect.DeepEqual(entries, want) {
				t.Errorf("entries = %q, want %q", entries, want)
			}
		})
	}
}

func TestBaseOverlayPassNoteIgnoresImportersCutByTheCap(t *testing.T) {
	listed := importerJSON("internal/x", "") + importerJSON("internal/y", "")
	for i := 20; i >= 1; i-- {
		listed += importerJSON(fmt.Sprintf("internal/c%02d", i), "Imports", "m/internal/x")
	}
	for i := 2; i >= 1; i-- {
		listed += importerJSON(fmt.Sprintf("internal/d%02d", i), "Imports", "m/internal/y")
	}
	vets := make([]clitest.Reply, 22) // Two files, then the 20 listed importers.
	vets = append(vets, clitest.Reply{Exit: 1, Stderr: "undefined helper"}, clitest.Reply{Exit: 1, Stderr: "undefined helper"})
	h := overlayImporterPassHarness(t, "internal/y/b.go\x00internal/x/a.go\x00", listed, 0, vets, []clitest.Reply{{}, {}})
	req, body, entries := overlayVetResult(t, h)
	want := []string{
		"- `internal/x/a.go`: `" + baseOverlayCommand(h.W, req.TMPDir, 1, "internal/x") + "`. " + overlayPassWant + " " + overlayPointerWant,
		"- `internal/y/b.go`: `" + baseOverlayCommand(h.W, req.TMPDir, 2, "internal/y") + "`. " + overlayPassWant,
	}
	if !reflect.DeepEqual(entries, want) {
		t.Errorf("entries = %q, want %q", entries, want)
	}
	var wantImporters []string
	for i := 1; i <= 20; i++ {
		wantImporters = append(wantImporters, importerLine(h.W, req.TMPDir, "internal/x/a.go", 1, fmt.Sprintf("internal/c%02d", i)))
	}
	if got := importerLines(body); !reflect.DeepEqual(got, wantImporters) {
		t.Errorf("importer lines = %q, want %q", got, wantImporters)
	}
	if !strings.Contains(body, "2 more importer lines were left out (ork lists at most 20).") {
		t.Errorf("missing capped importer count: %s", body)
	}
	for _, pkg := range []string{"./internal/d01", "./internal/d02"} {
		if calls := h.calls("go", "-C", h.W, "vet", "-overlay", filepath.Join(req.TMPDir, "overlay-2.json"), pkg); len(calls) != 0 {
			t.Errorf("capped importer %s vet calls = %v", pkg, calls)
		}
	}
}

func TestBaseOverlayTestOnlyChangeSaysOverlayCannotIsolate(t *testing.T) {
	h := overlayPassHarness(t, "internal/x/x_test.go\x00README.md\x00", false, clitest.Reply{})
	_, body, _ := overlayVetResult(t, h)
	if strings.Count(body, overlayTestOnlyWant) != 1 || !strings.Contains(body, overlayTestOnlyWant+"\n\nThe overlays cover non-test Go files only") {
		t.Errorf("missing single test-only paragraph before closing guidance: %s", body)
	}
	if len(focusedTestLines(body)) != 0 || strings.Contains(body, focusedIntroWant) {
		t.Errorf("missing test file lists focused tests: %s", body)
	}
	if calls := h.fake.CallsTo("go"); len(calls) != 0 {
		t.Errorf("unexpected Go calls: %v", calls)
	}
}

const focusedIntroWant = "Each Focused test line runs one test function this slice added to a changed test file, on the worktree as it is, so a test the implementer's mutation table names can be rerun in one plain command. A command changes nothing in the tree."

func focusedTestLines(body string) []string {
	var lines []string
	for _, line := range strings.Split(body, "\n") {
		if strings.HasPrefix(line, "- Focused test ") {
			lines = append(lines, line)
		}
	}
	return lines
}

func TestBaseOverlayTestOnlyListsFocusedTestsTheSliceAdded(t *testing.T) {
	const file = "internal/x/x_test.go"
	h := newHarness(t, func(o *harnessOpts) {
		o.routesFor = func(P, W string) []clitest.Route {
			return []clitest.Route{baseOverlayShow(W, file, "package x\n\nimport \"testing\"\n\nfunc TestOld(t *testing.T) {}\n")}
		}
	})
	ucsWrite(t, h, map[string]string{file: "package x\n\nimport \"testing\"\n\nfunc TestOld(t *testing.T) {}\n\nfunc TestNewA(t *testing.T) {}\n\nfunc TestNewB(t *testing.T) {}\n\nfunc helper() {}\n"})
	_, body := mutationSection(t, h, "", file)
	want := []string{
		"- Focused test `TestNewA` (`internal/x/x_test.go`): `go -C " + ShellWord(h.W) + " test -count=1 -run TestNewA ./internal/x`",
		"- Focused test `TestNewB` (`internal/x/x_test.go`): `go -C " + ShellWord(h.W) + " test -count=1 -run TestNewB ./internal/x`",
	}
	if got := focusedTestLines(body); !reflect.DeepEqual(got, want) {
		t.Errorf("focused lines = %q, want %q", got, want)
	}
	if strings.Count(body, focusedIntroWant) != 1 || strings.Index(body, focusedIntroWant) > strings.Index(body, want[0]) {
		t.Errorf("missing single focused intro before lines: %s", body)
	}
	if strings.Count(body, overlayTestOnlyWant) != 1 || strings.Index(body, overlayTestOnlyWant) < strings.Index(body, want[1]) {
		t.Errorf("missing single test-only note after focused lines: %s", body)
	}
}

func TestBaseOverlayTestOnlyFocusedTestsForANewTestFile(t *testing.T) {
	const file = "internal/y/y_test.go"
	h := newHarness(t, func(o *harnessOpts) {
		o.routesFor = func(P, W string) []clitest.Route { return []clitest.Route{baseOverlayNotInBase(W, file)} }
	})
	ucsWrite(t, h, map[string]string{file: "package y\nimport \"testing\"\nfunc TestOne(t *testing.T) {}\nfunc TestTwo(t *testing.T) {}\n"})
	_, body := mutationSection(t, h, "", file)
	want := []string{
		"- Focused test `TestOne` (`internal/y/y_test.go`): `go -C " + ShellWord(h.W) + " test -count=1 -run TestOne ./internal/y`",
		"- Focused test `TestTwo` (`internal/y/y_test.go`): `go -C " + ShellWord(h.W) + " test -count=1 -run TestTwo ./internal/y`",
	}
	if got := focusedTestLines(body); !reflect.DeepEqual(got, want) {
		t.Errorf("new-file focused lines = %q, want %q", got, want)
	}
}

func TestBaseOverlayTestOnlyFocusedTestsCapped(t *testing.T) {
	for _, count := range []int{21, 22} {
		t.Run(fmt.Sprint(count), func(t *testing.T) {
			var source strings.Builder
			source.WriteString("package x\nimport \"testing\"\n")
			for i := 0; i < count; i++ {
				fmt.Fprintf(&source, "func Test%02d(t *testing.T) {}\n", i)
			}
			const file = "internal/x/x_test.go"
			h := newHarness(t, func(o *harnessOpts) {
				o.routesFor = func(P, W string) []clitest.Route { return []clitest.Route{baseOverlayNotInBase(W, file)} }
			})
			ucsWrite(t, h, map[string]string{file: source.String()})
			_, body := mutationSection(t, h, "", file)
			var want []string
			for i := 0; i < 20; i++ {
				want = append(want, fmt.Sprintf("- Focused test `Test%02d` (`%s`): `go -C %s test -count=1 -run Test%02d ./internal/x`", i, file, ShellWord(h.W), i))
			}
			if got := focusedTestLines(body); !reflect.DeepEqual(got, want) {
				t.Errorf("capped focused lines = %q, want %q", got, want)
			}
			noun := "lines were"
			if count == 21 {
				noun = "line was"
			}
			if !strings.Contains(body, fmt.Sprintf("%d more focused test %s left out (ork lists at most 20).", count-20, noun)) {
				t.Errorf("missing focused overflow count: %s", body)
			}
		})
	}
}

func TestBaseOverlayFocusedTestsOnlyWhenTestOnly(t *testing.T) {
	const file = "internal/x/x_test.go"
	h := mutationHarness(t, map[string]string{file: "package x\nimport \"testing\"\nfunc TestOne(t *testing.T) {}\n", "internal/x/x.go": "package x\n"}, 0, file, "internal/x/x.go")
	_, only := mutationSection(t, h, "", file)
	if len(focusedTestLines(only)) != 1 || !strings.Contains(only, focusedIntroWant) {
		t.Errorf("test-only positive control lacks focused test: %s", only)
	}
	_, mixed := mutationSection(t, h, "", file, "internal/x/x.go")
	if len(focusedTestLines(mixed)) != 0 || strings.Contains(mixed, focusedIntroWant) {
		t.Errorf("mixed change lists focused tests: %s", mixed)
	}
}

func TestBaseOverlayTestOnlyFocusedTestDiscovery(t *testing.T) {
	const file = "internal/z/z_test.go"
	const source = "package z\nimport \"testing\"\nfunc TestOne(t *testing.T) {}\n"
	for _, tc := range []struct {
		name, path, source, base string
		baseError, wantTest      bool
	}{
		{name: "valid", path: file, source: source, base: "package z\n", wantTest: true},
		{name: "missing", path: file, base: "package z\n"},
		{name: "invalid-worktree", path: file, source: "package", base: "package z\n"},
		{name: "invalid-base", path: file, source: source, base: "package", wantTest: true},
		{name: "unreadable-base", path: file, source: source, baseError: true},
		{name: "unchanged-test", path: file, source: source, base: source},
		{name: "nonlocal", path: "../z_test.go", source: source, base: "package z\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			const control = "internal/a/a_test.go"
			h := newHarness(t, func(o *harnessOpts) {
				o.routesFor = func(P, W string) []clitest.Route {
					route := baseOverlayShow(W, tc.path, tc.base)
					if tc.baseError {
						route.Exit, route.Stderr = 1, "base read failed"
					}
					return []clitest.Route{route, baseOverlayShow(W, control, "package a\n")}
				}
			})
			files := map[string]string{control: "package a\nimport \"testing\"\nfunc TestControl(t *testing.T) {}\n"}
			if tc.source != "" {
				files[tc.path] = tc.source
			}
			ucsWrite(t, h, files)
			// Reverse path order also checks that the section sorts files.
			_, body := mutationSection(t, h, "", tc.path, control)
			want := []string{"- Focused test `TestControl` (`internal/a/a_test.go`): `go -C " + ShellWord(h.W) + " test -count=1 -run TestControl ./internal/a`"}
			if tc.wantTest {
				want = append(want, "- Focused test `TestOne` (`internal/z/z_test.go`): `go -C "+ShellWord(h.W)+" test -count=1 -run TestOne ./internal/z`")
			}
			if got := focusedTestLines(body); !reflect.DeepEqual(got, want) {
				t.Errorf("discovered focused lines = %q, want %q", got, want)
			}
			if !tc.wantTest && strings.Count(body, focusedIntroWant) != 1 {
				t.Errorf("missing single control intro: %s", body)
			}
		})
	}
}

func TestBaseOverlayTestOnlyFocusedTestNameRules(t *testing.T) {
	const file = "internal/x/x_test.go"
	source := `package x
import "testing"
type X struct{}
func Test(t *testing.T) {}
func TestGood(t *testing.T) {}
func Testlower(t *testing.T) {}
func TestMain(t *testing.M) {}
func (x X) TestMethod(t *testing.T) {}
func TestResult(t *testing.T) int { return 0 }
func TestNoParams() {}
func TestTwoParams(t *testing.T, n int) {}
func helper(t *testing.T) {}
func Helper(t *testing.T) {}
`
	h := mutationHarness(t, map[string]string{file: source}, 0, file)
	_, body := mutationSection(t, h, "", file)
	want := []string{
		"- Focused test `Test` (`internal/x/x_test.go`): `go -C " + ShellWord(h.W) + " test -count=1 -run Test ./internal/x`",
		"- Focused test `TestGood` (`internal/x/x_test.go`): `go -C " + ShellWord(h.W) + " test -count=1 -run TestGood ./internal/x`",
	}
	if got := focusedTestLines(body); !reflect.DeepEqual(got, want) {
		t.Errorf("run-test focused lines = %q, want %q", got, want)
	}
}

func TestBaseOverlayTestOnlyOffersMutationOverlay(t *testing.T) {
	h := mutationHarness(t, map[string]string{"internal/x/x.go": mutationSix}, 0, "internal/x/x_test.go")
	tmp, body := mutationSection(t, h, "- Mutation check: with internal/x/x.go:3-4 deleted, go test fails", "internal/x/x_test.go")
	overlay := filepath.Join(tmp, "overlay-mutation-1.json")
	want := fmt.Sprintf("go -C %s test -overlay %s -count=1 ./internal/x", ShellWord(h.W), ShellWord(overlay))
	lines := mutationLines(body)
	if len(lines) != 1 || !strings.Contains(lines[0], "`internal/x/x.go:3-4`") || !strings.Contains(lines[0], "`"+want+"`") || !strings.Contains(lines[0], "first deleted line `func A() {}`") {
		t.Fatalf("mutation lines = %q, want one with %q", lines, want)
	}
	copyPath := filepath.Join(tmp, "mutation", "1", "internal", "x", "x.go")
	if got, wantReplace := baseOverlayReplace(t, overlay), map[string]string{wantOverlayKey(h.W, "internal", "x", "x.go"): copyPath}; !reflect.DeepEqual(got, wantReplace) {
		t.Errorf("overlay Replace = %v, want %v", got, wantReplace)
	}
	if got, err := os.ReadFile(copyPath); err != nil || string(got) != "package x\n\nfunc C() {}\nfunc D() {}\n" {
		t.Errorf("mutated copy = %q, %v; want lines 1, 2, 5 and 6 of the original", got, err)
	}
	if got, err := os.ReadFile(filepath.Join(h.W, "internal", "x", "x.go")); err != nil || string(got) != mutationSix {
		t.Errorf("worktree file changed: %q, %v", got, err)
	}
	vets := baseOverlayVetCalls(h)
	if len(vets) != 1 || !reflect.DeepEqual(vets[0].Args, []string{"-C", h.W, "vet", "-overlay", overlay, "./internal/x"}) {
		t.Errorf("vet calls = %v, want one on the mutation overlay", vets)
	}
	if calls := baseOverlayReviewerCalls(h, "-C", h.W, "test"); len(calls) != 0 {
		t.Errorf("ork ran go test: %v", calls)
	}
	if strings.Count(body, overlayTestOnlyWant) != 1 {
		t.Errorf("test-only paragraph count != 1: %s", body)
	}
	if strings.Index(body, "- Mutation: ") > strings.Index(body, overlayTestOnlyWant) {
		t.Errorf("mutation entry comes after the test-only paragraph: %s", body)
	}
}

func TestBaseOverlayNoTestOnlyNoteWithProductFile(t *testing.T) {
	for _, changed := range []string{"internal/x/a_test.go\x00", "internal/x/a.go\x00internal/x/a_test.go\x00", "README.md\x00"} {
		t.Run(changed, func(t *testing.T) {
			h := overlayPassHarness(t, changed, false, clitest.Reply{}, clitest.Reply{Exit: 1})
			_, body, _ := overlayVetResult(t, h)
			want := changed == "internal/x/a_test.go\x00"
			if got := strings.Contains(body, overlayTestOnlyWant); got != want {
				t.Errorf("test-only note = %v, want %v: %s", got, want, body)
			}
		})
	}
}

func TestBaseOverlayVetsEachOverlayFirst(t *testing.T) {
	h := overlayVetHarness(t, "internal/x/b.go\x00internal/x/a.go\x00", false, clitest.Reply{}, clitest.Reply{})
	req, _, entries := overlayVetResult(t, h)
	calls := baseOverlayVetCalls(h)
	if len(calls) != 2 {
		t.Fatalf("go calls = %v, want exactly two vet calls", calls)
	}
	if len(entries) != 2 {
		t.Fatalf("entries = %q, want two", entries)
	}
	for i, p := range []string{"a.go", "b.go"} {
		want := []string{"-C", h.W, "vet", "-overlay", filepath.Join(req.TMPDir, fmt.Sprintf("overlay-%d.json", i+1)), "./internal/x"}
		if !reflect.DeepEqual(calls[i].Args, want) {
			t.Errorf("vet args = %q, want %q", calls[i], want)
		}
		if !strings.Contains(entries[i], "internal/x/"+p) || !strings.Contains(entries[i], baseOverlayCommand(h.W, req.TMPDir, i+1, "internal/x")) {
			t.Errorf("sorted command entry = %q", entries[i])
		}
	}
}

const sliceChangeNote = "Note: this slice changes `internal/engine/baseoverlay.go`, which builds this section, and the ork binary that ran this round predates that change. Lines the slice adds to this section, such as a new kind of line, are not in this list. Read the slice's diff of that file for them."

const overlayCodeChanged = "internal/engine/baseoverlay.go\x00internal/engine/baseoverlay_test.go\x00"

// TestBaseOverlayNotes merges NotesOlderBinary, NotesSliceChangedOverlayCode and
// SliceChangeNoteFollowsOlderBinaryNote.
func TestBaseOverlayNotes(t *testing.T) {
	const intro = "Each command runs one package's tests"
	for _, tc := range []struct {
		name, changed, prefix, entryFile string
		behind, slice                    bool
	}{
		{"NotesOlderBinary", "internal/x/a.go\x00", olderBinaryNote + "\n\n", "internal/x/a.go", true, false},
		{"NotesSliceChangedOverlayCode", overlayCodeChanged, sliceChangeNote + "\n\n" + intro, "internal/engine/baseoverlay.go", false, true},
		{"SliceChangeNoteFollowsOlderBinaryNote", overlayCodeChanged, olderBinaryNote + "\n\n" + sliceChangeNote + "\n\n" + intro, "", true, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := overlayVetHarness(t, tc.changed, false, clitest.Reply{})
			if tc.behind {
				h.deps.Behind = behindFunc(true)
			}
			req, body, entries := overlayVetResult(t, h)
			if !strings.HasPrefix(body, tc.prefix) {
				t.Errorf("body does not start with %q: %q", tc.prefix, body)
			}
			if got := strings.Count(body, "older than this slice's code") == 1; got != tc.behind {
				t.Errorf("older-binary note once = %v, want %v: %q", got, tc.behind, body)
			}
			if got := strings.Count(body, "this slice changes `internal/engine/baseoverlay.go`") == 1; got != tc.slice {
				t.Errorf("slice-change note once = %v, want %v: %q", got, tc.slice, body)
			}
			if tc.entryFile != "" {
				if want := "- `" + tc.entryFile + "`: `" + baseOverlayCommand(h.W, req.TMPDir, 1, filepath.Dir(tc.entryFile)) + "`"; len(entries) != 1 || entries[0] != want {
					t.Errorf("entries = %q, want [%q]", entries, want)
				}
			}
		})
	}
}

// TestBaseOverlayNoSliceChangeNoteForOtherFiles guards against over-triggering
// the slice-change note.
// ork:passes-on-base
func TestBaseOverlayNoSliceChangeNoteForOtherFiles(t *testing.T) {
	for _, tc := range []struct{ name, changed string }{
		{"other package file", "internal/x/a.go\x00"},
		{"other engine file", "internal/engine/other.go\x00"},
		{"test file with another file", "internal/engine/baseoverlay_test.go\x00internal/x/a.go\x00"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := overlayVetHarness(t, tc.changed, false, clitest.Reply{})
			_, body, _ := overlayVetResult(t, h)
			if strings.Contains(body, "this slice changes `internal/engine/baseoverlay.go`") {
				t.Errorf("slice-change note present: %q", body)
			}
			if !strings.HasPrefix(body, "Each command runs one package's tests") {
				t.Errorf("first line is not the intro: %q", body)
			}
		})
	}
}

func TestBaseOverlayNoNoteWhenBinaryCurrent(t *testing.T) {
	for _, tc := range []struct {
		name   string
		behind func(context.Context, registry.Project) bool
	}{{"nil", nil}, {"false", behindFunc(false)}} {
		t.Run(tc.name, func(t *testing.T) {
			h := overlayVetHarness(t, "internal/x/a.go\x00", false, clitest.Reply{})
			h.deps.Behind = tc.behind
			_, body, _ := overlayVetResult(t, h)
			if strings.Contains(body, "older than this slice's code") {
				t.Errorf("note present with the binary current: %q", body)
			}
			if !strings.HasPrefix(body, "Each command runs one package's tests") {
				t.Errorf("first line is not the intro: %q", body)
			}
		})
	}
}

func TestBaseOverlayNoNoteWithoutGoFiles(t *testing.T) {
	h := newHarness(t, func(o *harnessOpts) {
		o.routesFor = func(P, W string) []clitest.Route {
			return baseOverlayRoutes(W, "internal/x/x_test.go\x00README.md\x00", "",
				baseOverlayShow(W, "internal/x/x_test.go", "package x\n"), baseOverlayShow(W, "README.md", "readme"))
		}
	})
	h.deps.Behind = behindFunc(true)
	requireState(t, h.start(), runrec.StateAwaitingApproval)
	req := baseOverlayReviewer(t, h)
	if body, found := baseOverlayBody(req.Brief); !found || strings.Contains(body, "older than this slice's code") {
		t.Errorf("want a section without the older-binary note: found %v, body %q", found, body)
	}
	if strings.Contains(req.Brief, "older than this slice's code") {
		t.Errorf("the note stands alone in the brief")
	}
}

func TestBaseOverlayBuildFailureReplacesCommand(t *testing.T) {
	const diagnostic = "internal/x/b.go:12:5: not enough arguments in call to engine.LocalReadOnlyAllowlist"
	h := overlayVetHarness(t, "internal/x/b.go\x00internal/x/a.go\x00", false, clitest.Reply{}, clitest.Reply{Exit: 1, Stderr: "# pkg\n" + diagnostic})
	req, body, entries := overlayVetResult(t, h)
	if len(entries) != 2 {
		t.Fatalf("entries = %q, want two", entries)
	}
	want := "- `internal/x/b.go`: does not build: # pkg; " + diagnostic + ". Trace its base version with `git -C " + ShellWord(h.W) + " show " + ShellWord("base:internal/x/b.go") + "` instead."
	if entries[1] != want {
		t.Errorf("failed entry = %q, want %q", entries[1], want)
	}
	if !strings.Contains(entries[0], baseOverlayCommand(h.W, req.TMPDir, 1, "internal/x")) {
		t.Errorf("first entry lost command: %s", entries[0])
	}
	// S1071, adj 1027: the intro denies only an unquoted pipe.
	for _, want := range []string{"reverted to the base version", "reverted too", "-run NAME", "one test per command", "never join test names in one `-run` pattern you write: an unquoted pipe makes the command compound"} {
		if !strings.Contains(body, want) {
			t.Errorf("intro lacks %q: %s", want, body)
		}
	}
	// Even a rejected overlay remains available for inspection.
	baseOverlayReplace(t, filepath.Join(req.TMPDir, "overlay-2.json"))
}

// TestBaseOverlayNothingBuilds merges NoteWhenNothingBuilds (older binary),
// NoIntroWhenNothingBuilds and NoDirectoryListingNoteWhenNothingBuilds (same
// input, the os.ReadDir check joins the "gone" list).
func TestBaseOverlayNothingBuilds(t *testing.T) {
	for _, behind := range []bool{false, true} {
		t.Run(map[bool]string{false: "NoIntroWhenNothingBuilds", true: "NoteWhenNothingBuilds"}[behind], func(t *testing.T) {
			h := overlayVetHarness(t, "internal/x/a.go\x00internal/x/b.go\x00", false, clitest.Reply{Exit: 1, Stderr: "undefined helper"})
			if behind {
				h.deps.Behind = behindFunc(true)
			}
			_, body, entries := overlayVetResult(t, h)
			if behind && !strings.HasPrefix(body, olderBinaryNote+"\n\n- `internal/x/a.go`: does not build:") {
				t.Errorf("body does not start with the note then the first entry: %q", body)
			}
			// Two single-file failures, then the combined overlay's entry (it
			// follows when no single-file overlay builds).
			if len(entries) != 2 || strings.Count(body, "does not build: undefined helper") != 3 {
				t.Errorf("want three build failures: %s", body)
			}
			for _, gone := range []string{"go -C", "-run NAME", "Each command runs", "os.ReadDir"} {
				if strings.Contains(body, gone) {
					t.Errorf("failed-only section contains %q: %s", gone, body)
				}
			}
		})
	}
}

func TestBaseOverlayIntro(t *testing.T) {
	h := overlayVetHarness(t, "internal/x/a.go\x00", false, clitest.Reply{})
	_, body, entries := overlayVetResult(t, h)
	t.Run("NamesAFailureByItsFirstLines", func(t *testing.T) {
		if !strings.HasPrefix(body, "Each command runs one package's tests") {
			t.Errorf("first line is not the intro: %q", body)
		}
		const note = "A failed run is named by its first lines: the --- FAIL: line with the test name and the file:line of the first message. Output cut off after them still shows the run is red; do not run it again to see the rest."
		if strings.Count(body, note) != 1 {
			t.Errorf("want the first-lines sentence once: %q", body)
		}
	})
	t.Run("SaysADirectoryListingTestDoesNotSeeAnOverlay", func(t *testing.T) {
		if len(entries) != 1 || !strings.Contains(entries[0], "go -C") {
			t.Fatalf("want one offered command: %q", entries)
		}
		for _, phrase := range []string{`os.ReadDir(".")`, "does not see", "swap the source"} {
			if !strings.Contains(body, phrase) {
				t.Errorf("intro lacks %q:\n%s", phrase, body)
			}
		}
		if n := strings.Count(body, "os.ReadDir"); n != 1 {
			t.Errorf("os.ReadDir appears %d times, want once (intro only):\n%s", n, body)
		}
	})
}

func TestBaseOverlayBuildErrorIsOneShortLine(t *testing.T) {
	var lines []string
	var wantLines []string
	for i := range 10 {
		line := fmt.Sprintf("line%d|", i) + strings.Repeat("x", 310)
		lines = append(lines, line)
		if i < 3 {
			wantLines = append(wantLines, strings.ReplaceAll(line, "|", "/")[:200])
		}
	}
	h := overlayVetHarness(t, "internal/x/a.go\x00", false, clitest.Reply{Exit: 1, Stderr: "\n" + strings.Join(lines, "\n\n")})
	_, body, entries := overlayVetResult(t, h)
	want := "- `internal/x/a.go`: does not build: " + strings.Join(wantLines, "; ") + ". Trace its base version with `git -C " + ShellWord(h.W) + " show " + ShellWord("base:internal/x/a.go") + "` instead."
	want += "\n\nSample of a real `go vet` failure from these overlays: `" + wantLines[0] + "`"
	if len(entries) != 1 || strings.TrimSpace(body) != want {
		t.Errorf("short one-line section = %q, want %q", body, want)
	}
}

func TestBaseOverlayNewFileBuildFailureKeepsNote(t *testing.T) {
	h := overlayVetHarness(t, "internal/x/new.go\x00", true, clitest.Reply{Exit: 1, Stderr: "undefined helper"})
	_, _, entries := overlayVetResult(t, h)
	want := "- `internal/x/new.go` (new in this slice; the overlay hides it): does not build: undefined helper. Trace its base version with `git -C " + ShellWord(h.W) + " show " + ShellWord("base:internal/x/new.go") + "` instead."
	if len(entries) != 1 || entries[0] != want {
		t.Errorf("new-file failure = %q, want %q", entries, want)
	}
}

func baseOverlayAllEntry(body string) string {
	for _, line := range strings.Split(body, "\n") {
		if strings.HasPrefix(line, "- All changed Go files at once") {
			return line
		}
	}
	return ""
}

func TestBaseOverlayAllTogetherWhenEverySingleFileFails(t *testing.T) {
	fail := clitest.Reply{Exit: 1, Stderr: "undefined helper"}
	h := overlayVetHarness(t, "internal/y/b.go\x00internal/x/a.go\x00", false, fail, fail, clitest.Reply{})
	req, body, entries := overlayVetResult(t, h)
	overlay := filepath.Join(req.TMPDir, "overlay-all.json")
	calls := baseOverlayVetCalls(h)
	if len(calls) != 3 {
		t.Fatalf("vet calls = %d, want three", len(calls))
	}
	wantArgs := []string{"-C", h.W, "vet", "-overlay", overlay, "./internal/x", "./internal/y"}
	if !reflect.DeepEqual(calls[2].Args, wantArgs) {
		t.Errorf("combined vet args = %q, want %q", calls[2].Args, wantArgs)
	}
	wantReplace := map[string]string{}
	for _, p := range []string{"internal/x/a.go", "internal/y/b.go"} {
		wantReplace[wantOverlayKey(h.W, p)] = filepath.Join(req.TMPDir, "base", p)
	}
	if got := baseOverlayReplace(t, overlay); !reflect.DeepEqual(got, wantReplace) {
		t.Errorf("combined Replace = %v, want %v", got, wantReplace)
	}
	if len(entries) != 2 {
		t.Fatalf("per-file entries = %q, want two", entries)
	}
	for _, entry := range entries {
		if !strings.Contains(entry, "does not build: undefined helper") || strings.Contains(entry, " test -overlay ") {
			t.Errorf("per-file failure = %s", entry)
		}
	}
	entry := baseOverlayAllEntry(body)
	command := "go -C " + ShellWord(h.W) + " test -overlay " + ShellWord(overlay) + " -count=1 ./internal/x ./internal/y"
	for _, want := range []string{"(2 files)", command, "no single-file overlay builds", "reverts every file listed above together", "-run NAME", "before the package list", "one test per command", "never join test names"} {
		if !strings.Contains(entry, want) {
			t.Errorf("combined entry lacks %q: %s", want, entry)
		}
	}
	if strings.Contains(body, "|") || strings.Contains(body, "Each command runs one package's tests") {
		t.Errorf("combined-only guidance contains pipe or single-file intro: %s", body)
	}
	if strings.TrimSpace(body) != strings.Join(append(entries, entry), "\n")+"\n\nSample of a real `go vet` failure from these overlays: `undefined helper`" {
		t.Errorf("combined entry is not last: %s", body)
	}
}

// TestBaseOverlayAllTogetherOffered merges NotOfferedWhenOneFileBuilds (builds=false
// and builds=true) and NeedsTwoFiles (two=true and two=false).
func TestBaseOverlayAllTogetherOffered(t *testing.T) {
	fail := clitest.Reply{Exit: 1, Stderr: "undefined helper"}
	two, one := "internal/x/a.go\x00internal/x/b.go\x00", "internal/x/a.go\x00"
	for _, tc := range []struct {
		name, changed string
		replies       []clitest.Reply
		wantCalls     int
		offered       bool
	}{
		{"NotOfferedWhenOneFileBuilds/builds=false", two, []clitest.Reply{fail, fail, {}}, 3, true},
		{"NotOfferedWhenOneFileBuilds/builds=true", two, []clitest.Reply{fail, {}, {}}, 2, false},
		{"NeedsTwoFiles/two=true", two, []clitest.Reply{fail}, 3, true},
		{"NeedsTwoFiles/two=false", one, []clitest.Reply{fail}, 1, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := overlayVetHarness(t, tc.changed, false, tc.replies...)
			req, body, _ := overlayVetResult(t, h)
			if got := len(baseOverlayVetCalls(h)); got != tc.wantCalls {
				t.Errorf("vet calls = %d, want %d", got, tc.wantCalls)
			}
			_, err := os.Stat(filepath.Join(req.TMPDir, "overlay-all.json"))
			if tc.offered && err != nil || !tc.offered && !errors.Is(err, os.ErrNotExist) {
				t.Errorf("combined overlay stat = %v, offered = %v", err, tc.offered)
			}
			if got := baseOverlayAllEntry(body) != ""; got != tc.offered {
				t.Errorf("combined entry present = %v, offered = %v", got, tc.offered)
			}
		})
	}
}

func TestBaseOverlayAllTogetherThatDoesNotBuildIsReported(t *testing.T) {
	diagnostic := strings.Repeat("x", 210) + "|tail\nsecond|line\nthird\nfourth"
	h := overlayVetHarness(t, "internal/x/a.go\x00internal/x/b.go\x00", false, clitest.Reply{Exit: 1, Stderr: diagnostic})
	req, body, _ := overlayVetResult(t, h)
	want := "- All changed Go files at once (2 files): does not build: " + strings.Repeat("x", 200) + "; second/line; third. Trace the base versions with `git show` instead."
	if got := baseOverlayAllEntry(body); got != want {
		t.Errorf("combined failure = %q, want %q", got, want)
	}
	baseOverlayReplace(t, filepath.Join(req.TMPDir, "overlay-all.json"))
}

func TestBaseOverlayAllTogetherMapsNewFileToEmpty(t *testing.T) {
	h := newHarness(t, func(o *harnessOpts) {
		o.routesFor = func(P, W string) []clitest.Route {
			fail := clitest.Reply{Exit: 1, Stderr: "undefined helper"}
			return baseOverlayRoutes(W, "internal/x/a.go\x00internal/x/new.go\x00", "",
				clitest.Route{Tool: "go", Args: []string{"-C", W, "vet"}, Prefix: true, Seq: []clitest.Reply{fail, fail, {}}},
				baseOverlayShow(W, "internal/x/a.go", "package x\n"), baseOverlayNotInBase(W, "internal/x/new.go"))
		}
	})
	req, body, _ := overlayVetResult(t, h)
	want := map[string]string{wantOverlayKey(h.W, "internal/x/a.go"): filepath.Join(req.TMPDir, "base/internal/x/a.go"), wantOverlayKey(h.W, "internal/x/new.go"): ""}
	if got := baseOverlayReplace(t, filepath.Join(req.TMPDir, "overlay-all.json")); !reflect.DeepEqual(got, want) {
		t.Errorf("mixed Replace = %v, want %v", got, want)
	}
	if _, err := os.Stat(filepath.Join(req.TMPDir, "base/internal/x/new.go")); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("new base copy stat = %v, want absent", err)
	}
	entry := baseOverlayAllEntry(body)
	wantCommand := "go -C " + ShellWord(h.W) + " test -overlay " + ShellWord(filepath.Join(req.TMPDir, "overlay-all.json")) + " -count=1 ./internal/x"
	if !strings.Contains(entry, "`"+wantCommand+"`") {
		t.Errorf("mixed entry lacks deduplicated command: %s", entry)
	}
}

func TestBaseOverlayVetCannotRunKeepsCommand(t *testing.T) {
	// The control proves vet is wired before checking that an unavailable tool
	// is advisory. Only the GoBin path differs between the two cases.
	for _, unavailable := range []bool{false, true} {
		t.Run(fmt.Sprintf("unavailable=%v", unavailable), func(t *testing.T) {
			h := overlayVetHarness(t, "internal/x/a.go\x00", false, clitest.Reply{Exit: 1, Stderr: "undefined helper"})
			if unavailable {
				h.deps.GoBin = filepath.Join(h.W, "missing-go")
			}
			req, body, _ := overlayVetResult(t, h)
			if got := strings.Contains(body, baseOverlayCommand(h.W, req.TMPDir, 1, "internal/x")); got != unavailable {
				t.Errorf("test command present = %v, want %v: %s", got, unavailable, body)
			}
			if got := strings.Contains(body, "does not build:"); got == unavailable {
				t.Errorf("build diagnostic present = %v, unavailable = %v: %s", got, unavailable, body)
			}
		})
	}
}

func TestBaseOverlaySectionForChangedGoFile(t *testing.T) {
	const source = "package x\n\nfunc Old() int { return 1 }\n"
	h := newHarness(t, func(o *harnessOpts) {
		o.routesFor = func(P, W string) []clitest.Route {
			return baseOverlayRoutes(W, "internal/x/x.go\x00", "",
				baseOverlayShow(W, "internal/x/x.go", source))
		}
	})
	requireState(t, h.start(), runrec.StateAwaitingApproval)
	req := baseOverlayReviewer(t, h)
	body, found := baseOverlayBody(req.Brief)
	if !found {
		t.Fatalf("reviewer brief lacks the Base overlays section")
	}
	entries := baseOverlayEntries(body)
	if len(entries) != 1 || !strings.Contains(entries[0], "internal/x/x.go") {
		t.Fatalf("entries %q, want one for internal/x/x.go", entries)
	}
	if want := baseOverlayCommand(h.W, req.TMPDir, 1, "internal/x"); !strings.Contains(entries[0], want) {
		t.Errorf("entry lacks the command %q:\n%s", want, entries[0])
	}
	got, err := os.ReadFile(filepath.Join(req.TMPDir, "base", "internal", "x", "x.go"))
	if err != nil || string(got) != source {
		t.Errorf("base copy = %q, %v; want %q", got, err, source)
	}
	want := map[string]string{wantOverlayKey(h.W, "internal/x/x.go"): filepath.Join(req.TMPDir, "base", "internal/x/x.go")}
	if replace := baseOverlayReplace(t, filepath.Join(req.TMPDir, "overlay-1.json")); !reflect.DeepEqual(replace, want) {
		t.Errorf("overlay-1.json Replace = %v, want %v", replace, want)
	}
	if _, err := os.Stat(filepath.Join(req.TMPDir, "overlay-2.json")); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("overlay-2.json: %v, want it absent", err)
	}
	for _, line := range []string{"reverted to the base version", "reverted too", "-run NAME", "one test per command", "never join test names in one `-run` pattern"} {
		if !strings.Contains(body, line) {
			t.Errorf("section lacks %q:\n%s", line, body)
		}
	}
	for _, line := range strings.Split(body, "\n") {
		if strings.Contains(line, "-run") && strings.Contains(line, "|") {
			t.Errorf("section has a -run line with a pipe: %s", line)
		}
	}
	for _, entry := range entries {
		if strings.Contains(entry, "|") {
			t.Errorf("entry holds a pipe: %s", entry)
		}
	}
}

func TestBaseOverlayNamesGitShowForNonGoFiles(t *testing.T) {
	h := newHarness(t, func(o *harnessOpts) {
		o.routesFor = func(P, W string) []clitest.Route {
			return baseOverlayRoutes(W, "internal/x/x.go\x00internal/x/x_test.go\x00internal/roles/prompts/reviewer.md\x00README.md\x00", "",
				baseOverlayShow(W, "internal/x/x.go", "package x\n"),
				baseOverlayShow(W, "internal/x/x_test.go", "package x\n"),
				baseOverlayShow(W, "internal/roles/prompts/reviewer.md", "review"), baseOverlayShow(W, "README.md", "readme"))
		}
	})
	requireState(t, h.start(), runrec.StateAwaitingApproval)
	body, found := baseOverlayBody(baseOverlayReviewer(t, h).Brief)
	if !found {
		t.Fatal("reviewer brief lacks the Base overlays section")
	}
	if entries := baseOverlayEntries(body); len(entries) != 1 || !strings.Contains(entries[0], "internal/x/x.go") {
		t.Errorf("entries = %q, want one for internal/x/x.go", entries)
	}
	requireOtherFileLines(t, body, h.W, []string{"README.md", "internal/roles/prompts/reviewer.md", "internal/x/x_test.go"})
	for _, want := range []string{"not overlaid", "`git grep` is not available"} {
		if !strings.Contains(body, want) {
			t.Errorf("section lacks %q:\n%s", want, body)
		}
	}
}

func TestBaseOverlayNoNonGoNoteForGoOnlyDiff(t *testing.T) {
	h := overlayVetHarness(t, "internal/x/a.go\x00internal/x/b.go\x00", false, clitest.Reply{}, clitest.Reply{})
	_, body, entries := overlayVetResult(t, h)
	if len(entries) != 2 {
		t.Fatalf("entries = %q, want two", entries)
	}
	for _, gone := range []string{"git grep", "base:PATH", "not overlaid"} {
		if strings.Contains(body, gone) {
			t.Errorf("Go-only section contains %q:\n%s", gone, body)
		}
	}
}

func TestBaseOverlayUnreadableDiffNamesEveryChangedFile(t *testing.T) {
	h := newHarness(t, func(o *harnessOpts) {
		o.routesFor = func(P, W string) []clitest.Route {
			routes := baseOverlayRoutes(W, "internal/x/x.go\x00", "")
			routes[1].Exit = 1
			return routes
		}
	})
	requireState(t, h.start(), runrec.StateAwaitingApproval)
	body, found := baseOverlayBody(baseOverlayReviewer(t, h).Brief)
	if !found {
		t.Fatal("reviewer brief lacks the Base overlays section")
	}
	for _, want := range []string{"incomplete", "git show", "each changed file"} {
		if !strings.Contains(body, want) {
			t.Errorf("section lacks %q:\n%s", want, body)
		}
	}
	if strings.Contains(body, "changed Go file") {
		t.Errorf("section still limits the notice to Go files:\n%s", body)
	}
}

func TestBaseOverlayNewFileMapsToEmpty(t *testing.T) {
	h := newHarness(t, func(o *harnessOpts) {
		o.routesFor = func(P, W string) []clitest.Route {
			return baseOverlayRoutes(W, "", "internal/x/new.go\x00", baseOverlayNotInBase(W, "internal/x/new.go"))
		}
	})
	requireState(t, h.start(), runrec.StateAwaitingApproval)
	req := baseOverlayReviewer(t, h)
	body, found := baseOverlayBody(req.Brief)
	if !found {
		t.Fatalf("reviewer brief lacks the Base overlays section")
	}
	for _, want := range []string{"new in this slice", "hides", baseOverlayCommand(h.W, req.TMPDir, 1, "internal/x")} {
		if !strings.Contains(body, want) {
			t.Errorf("section lacks %q:\n%s", want, body)
		}
	}
	if strings.Contains(body, "incomplete") {
		t.Errorf("a new file is not an incomplete check:\n%s", body)
	}
	replace := baseOverlayReplace(t, filepath.Join(req.TMPDir, "overlay-1.json"))
	if value, ok := replace[wantOverlayKey(h.W, "internal/x/new.go")]; !ok || value != "" || len(replace) != 1 {
		t.Errorf("overlay-1.json Replace = %q, want the new file mapped to the empty string", replace)
	}
	if _, err := os.Stat(filepath.Join(req.TMPDir, "base")); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("a base copy was written for a new file: %v", err)
	}
}

func TestBaseOverlayPromptOnlyDiffGetsHint(t *testing.T) {
	h := newHarness(t, func(o *harnessOpts) {
		o.routesFor = func(P, W string) []clitest.Route {
			return baseOverlayRoutes(W, "internal/x/x_test.go\x00README.md\x00docs/a.go.md\x00", "",
				baseOverlayShow(W, "internal/x/x_test.go", "package x\n"),
				baseOverlayShow(W, "README.md", "readme"), baseOverlayShow(W, "docs/a.go.md", "doc"))
		}
	})
	requireState(t, h.start(), runrec.StateAwaitingApproval)
	req := baseOverlayReviewer(t, h)
	body, found := baseOverlayBody(req.Brief)
	if !found {
		t.Error("missing Base overlays section")
	}
	requireOtherFileLines(t, body, h.W, []string{"README.md", "docs/a.go.md", "internal/x/x_test.go"})
	if !strings.Contains(body, "not overlaid") || strings.Contains(body, "Each command runs") {
		t.Errorf("wrong prompt-only guidance: %q", body)
	}
	var paths []string
	for _, call := range h.calls("git", "-C", h.W, "show") {
		paths = append(paths, call[3])
	}
	// Both reviewer and gate read the other files for their own sections.
	wantPaths := []string{"base:README.md", "base:docs/a.go.md", "base:internal/x/x_test.go"}
	wantPaths = append(wantPaths, wantPaths...)
	if !reflect.DeepEqual(paths, wantPaths) {
		t.Errorf("git show paths = %q", paths)
	}
	if calls := h.fake.CallsTo("go"); len(calls) != 0 {
		t.Errorf("unexpected Go calls: %v", calls)
	}
	if _, err := os.Stat(filepath.Join(req.TMPDir, "base")); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("base directory: %v, want it absent", err)
	}
	if overlays, _ := filepath.Glob(filepath.Join(req.TMPDir, "overlay-*.json")); len(overlays) != 0 {
		t.Errorf("overlay files written: %v", overlays)
	}
}

func TestBaseOverlayDotNetSaysNoRevert(t *testing.T) {
	var docs []string
	for i := range 20 {
		docs = append(docs, fmt.Sprintf("docs/a%02d.md", i))
	}
	cases := []struct {
		name    string
		changed []string
		listed  []string
	}{
		{"product and test files", []string{"src/App/Program.cs", "tests/AppTests.cs"}, []string{"src/App/Program.cs", "tests/AppTests.cs"}},
		{"project file", []string{"src/App/App.csproj"}, []string{"src/App/App.csproj"}},
		{"past the list cap", append(docs, "src/App.cs"), nil},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			h := newHarness(t, func(o *harnessOpts) {
				o.routesFor = func(P, W string) []clitest.Route {
					var extra []clitest.Route
					for _, p := range c.changed {
						extra = append(extra, baseOverlayShow(W, p, "x"))
					}
					return baseOverlayRoutes(W, strings.Join(c.changed, "\x00")+"\x00", "", extra...)
				}
			})
			requireState(t, h.start(), runrec.StateAwaitingApproval)
			body, found := baseOverlayBody(baseOverlayReviewer(t, h).Brief)
			if !found {
				t.Fatal("reviewer brief lacks the Base overlays section")
			}
			for _, want := range []string{"A .NET slice has no overlay or revert command.", "`git -C " + ShellWord(h.W) + " show base:PATH`"} {
				if !strings.Contains(body, want) {
					t.Errorf("section lacks %q:\n%s", want, body)
				}
			}
			for _, gone := range []string{"The overlays cover", "not overlaid"} {
				if strings.Contains(body, gone) {
					t.Errorf("a .NET section holds %q:\n%s", gone, body)
				}
			}
			if c.listed != nil {
				requireOtherFileLines(t, body, h.W, c.listed)
			}
		})
	}
}

// ork:passes-on-base
func TestBaseOverlayGoAndCSharpKeepsOverlayNote(t *testing.T) {
	h := newHarness(t, func(o *harnessOpts) {
		o.routesFor = func(P, W string) []clitest.Route {
			return baseOverlayRoutes(W, "internal/x/x.go\x00src/App.cs\x00", "",
				baseOverlayShow(W, "internal/x/x.go", "package x\n"),
				baseOverlayShow(W, "src/App.cs", "class App {}\n"))
		}
	})
	requireState(t, h.start(), runrec.StateAwaitingApproval)
	body, found := baseOverlayBody(baseOverlayReviewer(t, h).Brief)
	if !found {
		t.Fatal("reviewer brief lacks the Base overlays section")
	}
	if entries := baseOverlayEntries(body); len(entries) != 1 || !strings.Contains(entries[0], "internal/x/x.go") {
		t.Errorf("entries = %q, want one for internal/x/x.go", entries)
	}
	requireOtherFileLines(t, body, h.W, []string{"src/App.cs"})
	if !strings.Contains(body, "The overlays cover non-test Go files only") {
		t.Errorf("a Go and .NET section lacks the Go-only sentence:\n%s", body)
	}
	if strings.Contains(body, "A .NET slice") {
		t.Errorf("a section with a Go file holds the .NET sentence:\n%s", body)
	}
}

func otherFileLines(body string) []string {
	var lines []string
	for _, line := range strings.Split(body, "\n") {
		if strings.HasPrefix(line, "- Other file") {
			lines = append(lines, line)
		}
	}
	return lines
}

func requireOtherFileLines(t *testing.T, body, W string, paths []string) {
	t.Helper()
	var want []string
	for _, p := range paths {
		want = append(want, "- Other file `"+p+"`: `git -C "+ShellWord(W)+" show "+ShellWord("base:"+p)+"`")
	}
	if got := otherFileLines(body); !reflect.DeepEqual(got, want) {
		t.Errorf("other-file lines = %q, want %q", got, want)
	}
}

func TestBaseOverlayOtherFileNewInSlice(t *testing.T) {
	h := newHarness(t, func(o *harnessOpts) {
		o.routesFor = func(P, W string) []clitest.Route {
			return baseOverlayRoutes(W, "", "docs/new.md\x00", baseOverlayNotInBase(W, "docs/new.md"))
		}
	})
	_, body, _ := overlayVetResult(t, h)
	if got := otherFileLines(body); !reflect.DeepEqual(got, []string{"- Other file `docs/new.md`: new in this slice, no base version"}) {
		t.Errorf("new-file line = %q", got)
	}
	if strings.Contains(body, "base:docs/new.md") || strings.Contains(body, "incomplete") {
		t.Errorf("new file has a command or incomplete notice: %q", body)
	}
}

func TestBaseOverlayOtherFileListLimit(t *testing.T) {
	h := newHarness(t, func(o *harnessOpts) {
		o.routesFor = func(P, W string) []clitest.Route {
			changed := "internal/x/x.go\x00"
			extra := []clitest.Route{baseOverlayShow(W, "internal/x/x.go", "package x\n")}
			for i := 25; i >= 1; i-- {
				p := fmt.Sprintf("docs/f%02d.md", i)
				changed += p + "\x00"
				extra = append(extra, baseOverlayShow(W, p, "doc"))
			}
			return baseOverlayRoutes(W, changed, "", extra...)
		}
	})
	_, body, entries := overlayVetResult(t, h)
	var paths []string
	for i := 1; i <= 20; i++ {
		paths = append(paths, fmt.Sprintf("docs/f%02d.md", i))
	}
	requireOtherFileLines(t, body, h.W, paths)
	if !strings.Contains(body, "5 more changed other files were left out") || strings.Contains(body, "f21.md") {
		t.Errorf("wrong limit notice: %q", body)
	}
	if len(entries) != 1 || !strings.Contains(entries[0], "internal/x/x.go") {
		t.Errorf("Go entries changed: %q", entries)
	}
}

func TestBaseOverlayOtherFileUnreadable(t *testing.T) {
	h := newHarness(t, func(o *harnessOpts) {
		o.routesFor = func(P, W string) []clitest.Route {
			route := baseOverlayShow(W, "README.md", "")
			route.Exit, route.Stderr = 128, "fatal: bad object base"
			return baseOverlayRoutes(W, "README.md\x00", "", route)
		}
	})
	_, body, _ := overlayVetResult(t, h)
	if !strings.Contains(body, "Check incomplete: the base version of `README.md` could not be read. Trace it yourself with `git show`") {
		t.Errorf("missing unreadable notice: %q", body)
	}
	if lines := otherFileLines(body); len(lines) != 0 {
		t.Errorf("unreadable file has command lines: %q", lines)
	}
}

func TestBaseOverlayAdvisory(t *testing.T) {
	for _, tc := range []struct {
		name   string
		routes func(W string) []clitest.Route
	}{
		{"changed paths unreadable", func(W string) []clitest.Route {
			routes := baseOverlayRoutes(W, "internal/x/x.go\x00", "")
			routes[1].Exit = 1
			return routes
		}},
		{"git show fails", func(W string) []clitest.Route {
			return baseOverlayRoutes(W, "internal/x/x.go\x00", "",
				clitest.Route{Tool: "git", Args: []string{"-C", W, "show", "base:internal/x/x.go"}, Exit: 128, Stderr: "fatal: bad object base\n"})
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := newHarness(t, func(o *harnessOpts) {
				o.routesFor = func(P, W string) []clitest.Route { return tc.routes(W) }
			})
			requireState(t, h.start(), runrec.StateAwaitingApproval)
			req := baseOverlayReviewer(t, h)
			body, found := baseOverlayBody(req.Brief)
			if !found {
				t.Fatalf("reviewer brief lacks the Base overlays section")
			}
			for _, want := range []string{"incomplete", "git show"} {
				if !strings.Contains(body, want) {
					t.Errorf("section lacks %q:\n%s", want, body)
				}
			}
			if overlays, _ := filepath.Glob(filepath.Join(req.TMPDir, "overlay-*.json")); len(overlays) != 0 {
				t.Errorf("overlay files written for an unreadable base: %v", overlays)
			}
		})
	}
}

// A path that is absolute or climbs out with .. is never read or written: the
// base copy goes under TMPDIR/base only. The cases are RejectsEscapingOtherFiles
// and RejectsEscapingPaths.
func TestBaseOverlayRejectsEscaping(t *testing.T) {
	for _, tc := range []struct{ name, changed string }{
		{"OtherFiles", "../evil.md\x00/abs/evil.md\x00"},
		{"Paths", "../evil.go\x00/abs/evil.go\x00internal/../../evil2.go\x00"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := newHarness(t, func(o *harnessOpts) {
				o.routesFor = func(P, W string) []clitest.Route { return baseOverlayRoutes(W, tc.changed, "") }
			})
			req, body, entries := overlayVetResult(t, h)
			if !strings.Contains(body, "incomplete") {
				t.Errorf("missing incomplete notice: %q", body)
			}
			if lines := otherFileLines(body); len(lines) != 0 {
				t.Errorf("rejected paths listed: %q", lines)
			}
			if len(entries) != 0 {
				t.Errorf("entries for rejected paths: %q", entries)
			}
			if shown := h.calls("git", "-C", h.W, "show"); len(shown) != 0 {
				t.Errorf("git show ran for a rejected path: %v", shown)
			}
			for _, p := range []string{filepath.Join(req.TMPDir, "..", "evil.go"), filepath.Join(req.TMPDir, "base"), filepath.Join(req.TMPDir, "overlay-1.json")} {
				if _, err := os.Stat(p); !errors.Is(err, os.ErrNotExist) {
					t.Errorf("%s: %v, want it absent", p, err)
				}
			}
		})
	}
}

func TestBaseOverlayListLimit(t *testing.T) {
	var changed strings.Builder
	var extra []clitest.Route
	h := newHarness(t, func(o *harnessOpts) {
		o.routesFor = func(P, W string) []clitest.Route {
			for i := 25; i >= 1; i-- {
				path := fmt.Sprintf("internal/p/f%02d.go", i)
				changed.WriteString(path + "\x00")
				extra = append(extra, baseOverlayShow(W, path, "package p\n"))
			}
			return baseOverlayRoutes(W, changed.String(), "", extra...)
		}
	})
	requireState(t, h.start(), runrec.StateAwaitingApproval)
	req := baseOverlayReviewer(t, h)
	body, found := baseOverlayBody(req.Brief)
	if !found {
		t.Fatalf("reviewer brief lacks the Base overlays section")
	}
	entries := baseOverlayEntries(body)
	if len(entries) != 20 {
		t.Fatalf("%d entries, want 20", len(entries))
	}
	if !strings.Contains(entries[0], "f01.go") || !strings.Contains(entries[19], "f20.go") {
		t.Errorf("entries are not the first 20 in order: %q ... %q", entries[0], entries[19])
	}
	if !strings.Contains(body, "5 more changed Go files were left out") {
		t.Errorf("section does not say 5 were left out:\n%s", body)
	}
	for n, want := range map[int]bool{20: true, 21: false} {
		_, err := os.Stat(filepath.Join(req.TMPDir, fmt.Sprintf("overlay-%d.json", n)))
		if (err == nil) != want {
			t.Errorf("overlay-%d.json exists = %v, want %v", n, err == nil, want)
		}
	}
}

// namedVetHarness is overlayVetHarness with vet replies that may name the
// worktree, which the harness picks.
func namedVetHarness(t *testing.T, changed string, isNew func(p string) bool, replies func(W string) []clitest.Reply) *harness {
	t.Helper()
	return newHarness(t, func(o *harnessOpts) {
		o.routesFor = func(P, W string) []clitest.Route {
			extra := []clitest.Route{{Tool: "go", Args: []string{"-C", W, "vet"}, Prefix: true, Seq: replies(W)}}
			for _, p := range strings.Split(strings.TrimRight(changed, "\x00"), "\x00") {
				if isNew(p) {
					extra = append(extra, baseOverlayNotInBase(W, p))
				} else {
					extra = append(extra, baseOverlayShow(W, p, "package x\n"))
				}
			}
			return baseOverlayRoutes(W, changed, "", extra...)
		}
	})
}

func namedVetReplies(replies ...clitest.Reply) func(string) []clitest.Reply {
	return func(string) []clitest.Reply { return replies }
}

// wantOverlayKey is the Replace key an overlay holds for a file of the
// worktree w: the symlink-resolved worktree path (macOS t.TempDir() is under
// /var, a link to /private/var), joined with parts.
func wantOverlayKey(w string, parts ...string) string {
	if resolved, err := filepath.EvalSymlinks(w); err == nil {
		w = resolved
	}
	return filepath.Join(append([]string{w}, parts...)...)
}

func baseOverlayWantReplace(h *harness, tmp string, files ...string) map[string]string {
	want := map[string]string{}
	for _, p := range files {
		want[wantOverlayKey(h.W, p)] = filepath.Join(tmp, "base", p)
	}
	return want
}

func TestBaseOverlayRevertsANamedChangedFileToo(t *testing.T) {
	fail := clitest.Reply{Exit: 1, Stderr: "# pkg\ninternal/x/b.go:20:12: w.quoted undefined"}
	h := overlayVetHarness(t, "internal/x/a.go\x00internal/x/b.go\x00", false, fail, clitest.Reply{}, clitest.Reply{})
	req, body, entries := overlayVetResult(t, h)
	t.Run("IntroSaysRerevertedTooRevertsMoreThanOneFile", func(t *testing.T) {
		const sentence = `An entry marked "(with ... reverted too)" reverts more than one file: the listed file and each file named after "with", all together in one overlay.`
		if !strings.Contains(body, sentence) {
			t.Errorf("intro lacks %q:\n%s", sentence, body)
		}
		if strings.Contains(body, "only that file reverted") {
			t.Errorf("intro still says only one file is reverted:\n%s", body)
		}
	})
	want := []string{
		"- `internal/x/a.go` (with `internal/x/b.go` reverted too): `" + baseOverlayCommand(h.W, req.TMPDir, 1, "internal/x") + "`",
		"- `internal/x/b.go`: `" + baseOverlayCommand(h.W, req.TMPDir, 2, "internal/x") + "`",
	}
	if !reflect.DeepEqual(entries, want) {
		t.Errorf("entries = %q, want %q", entries, want)
	}
	if got, want := baseOverlayReplace(t, filepath.Join(req.TMPDir, "overlay-1.json")), baseOverlayWantReplace(h, req.TMPDir, "internal/x/a.go", "internal/x/b.go"); !reflect.DeepEqual(got, want) {
		t.Errorf("overlay-1 = %v, want %v", got, want)
	}
	if got, want := baseOverlayReplace(t, filepath.Join(req.TMPDir, "overlay-2.json")), baseOverlayWantReplace(h, req.TMPDir, "internal/x/b.go"); !reflect.DeepEqual(got, want) {
		t.Errorf("overlay-2 = %v, want %v", got, want)
	}
	calls := baseOverlayVetCalls(h)
	if len(calls) != 3 {
		t.Fatalf("vet calls = %v, want three", calls)
	}
	for i, n := range []int{1, 1, 2} {
		wantArgs := []string{"-C", h.W, "vet", "-overlay", filepath.Join(req.TMPDir, fmt.Sprintf("overlay-%d.json", n)), "./internal/x"}
		if !reflect.DeepEqual(calls[i].Args, wantArgs) {
			t.Errorf("vet call %d args = %q, want %q", i, calls[i].Args, wantArgs)
		}
	}
	if baseOverlayAllEntry(body) != "" {
		t.Errorf("unexpected all-files entry: %s", body)
	}
}

func TestBaseOverlayNamedFileClosureRepeatsUntilItBuilds(t *testing.T) {
	h := overlayVetHarness(t, "internal/x/a.go\x00internal/x/b.go\x00internal/x/c.go\x00", false,
		clitest.Reply{Exit: 1, Stderr: "internal/x/b.go:1:1: undefined"},
		clitest.Reply{Exit: 1, Stderr: "internal/x/c.go:1:1: undefined"},
		clitest.Reply{}, clitest.Reply{}, clitest.Reply{})
	req, _, entries := overlayVetResult(t, h)
	if len(entries) != 3 {
		t.Fatalf("entries = %q, want three", entries)
	}
	want := "- `internal/x/a.go` (with `internal/x/b.go`, `internal/x/c.go` reverted too): `" + baseOverlayCommand(h.W, req.TMPDir, 1, "internal/x") + "`"
	if entries[0] != want {
		t.Errorf("entry 1 = %q, want %q", entries[0], want)
	}
	if got, want := baseOverlayReplace(t, filepath.Join(req.TMPDir, "overlay-1.json")), baseOverlayWantReplace(h, req.TMPDir, "internal/x/a.go", "internal/x/b.go", "internal/x/c.go"); !reflect.DeepEqual(got, want) {
		t.Errorf("overlay-1 = %v, want %v", got, want)
	}
	if calls := baseOverlayVetCalls(h); len(calls) != 5 {
		t.Errorf("vet calls = %d, want five", len(calls))
	}
}

func TestBaseOverlayNamedFileClosureAcceptsPackageRelativeAndAbsoluteNames(t *testing.T) {
	for _, tc := range []struct{ name, line string }{
		{"bare", "b.go:20:12: w.quoted undefined"},
		{"dot", "./b.go:20:12: w.quoted undefined"},
		{"dot-full", "./internal/x/b.go:20:12: w.quoted undefined"},
		{"indented", "vet: internal/x/b.go:20:12: w.quoted undefined"},
		{"absolute", "WORKTREE/internal/x/b.go:20:12: w.quoted undefined"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := namedVetHarness(t, "internal/x/a.go\x00internal/x/b.go\x00", func(string) bool { return false }, func(W string) []clitest.Reply {
				line := strings.ReplaceAll(tc.line, "WORKTREE", W)
				return []clitest.Reply{{Exit: 1, Stderr: "# pkg\ninternal/x/zzz.go:1:1: control\n" + line}, {}, {}}
			})
			req, _, entries := overlayVetResult(t, h)
			if len(entries) != 2 {
				t.Fatalf("entries = %q, want two", entries)
			}
			want := "- `internal/x/a.go` (with `internal/x/b.go` reverted too): `" + baseOverlayCommand(h.W, req.TMPDir, 1, "internal/x") + "`"
			if entries[0] != want {
				t.Errorf("entry 1 = %q, want %q", entries[0], want)
			}
			if got, want := baseOverlayReplace(t, filepath.Join(req.TMPDir, "overlay-1.json")), baseOverlayWantReplace(h, req.TMPDir, "internal/x/a.go", "internal/x/b.go"); !reflect.DeepEqual(got, want) {
				t.Errorf("overlay-1 = %v, want %v", got, want)
			}
		})
	}
}

func TestBaseOverlayNamedFileClosureStopsWhenNoNewFileIsNamed(t *testing.T) {
	output := "# pkg\ninternal/x/a.go:1:1: self\ninternal/x/other.go:2:2: unchanged\ninternal/x/a_test.go:3:3: test"
	h := newHarness(t, func(o *harnessOpts) {
		o.routesFor = func(P, W string) []clitest.Route {
			return baseOverlayRoutes(W, "internal/x/a.go\x00", "",
				baseOverlayShow(W, "internal/x/a.go", "package x\n"),
				baseOverlayShow(W, "internal/x/other.go", "package x\n"),
				baseOverlayShow(W, "internal/x/a_test.go", "package x\n"),
				clitest.Route{Tool: "go", Args: []string{"-C", W, "vet"}, Prefix: true, Stderr: output, Exit: 1})
		}
	})
	req, _, entries := overlayVetResult(t, h)
	if len(entries) != 1 {
		t.Fatalf("entries = %q, want one", entries)
	}
	want := "- `internal/x/a.go`: does not build: # pkg; internal/x/a.go:1:1: self; internal/x/other.go:2:2: unchanged. Trace its base version with `git -C " + ShellWord(h.W) + " show " + ShellWord("base:internal/x/a.go") + "` instead."
	if entries[0] != want {
		t.Errorf("entry = %q, want %q", entries[0], want)
	}
	if calls := baseOverlayVetCalls(h); len(calls) != 1 {
		t.Errorf("vet calls = %v, want one", calls)
	}
	if got, want := baseOverlayReplace(t, filepath.Join(req.TMPDir, "overlay-1.json")), baseOverlayWantReplace(h, req.TMPDir, "internal/x/a.go"); !reflect.DeepEqual(got, want) {
		t.Errorf("overlay-1 = %v, want %v", got, want)
	}
}

func TestBaseOverlayNamedFileClosureIgnoresASameNamedFileInAnotherDirectory(t *testing.T) {
	h := overlayVetHarness(t, "internal/x/a.go\x00internal/x/b.go\x00", false, clitest.Reply{Exit: 1, Stderr: "internal/y/b.go:1:1: other package\nfoo/b.go:2:2: other"})
	req, _, entries := overlayVetResult(t, h)
	if len(entries) != 2 || strings.Contains(entries[0], "reverted too") {
		t.Errorf("entries = %q, want a.go without a reverted-too note", entries)
	}
	if got, want := baseOverlayReplace(t, filepath.Join(req.TMPDir, "overlay-1.json")), baseOverlayWantReplace(h, req.TMPDir, "internal/x/a.go"); !reflect.DeepEqual(got, want) {
		t.Errorf("overlay-1 = %v, want %v", got, want)
	}
}

func TestBaseOverlayNamedFileClosureThatStillFailsReportsTheFinalError(t *testing.T) {
	h := overlayVetHarness(t, "internal/x/a.go\x00internal/x/b.go\x00", false,
		clitest.Reply{Exit: 1, Stderr: "internal/x/b.go:20:12: w.quoted undefined"},
		clitest.Reply{Exit: 1, Stderr: "undefined helper"})
	_, body, entries := overlayVetResult(t, h)
	want := "- `internal/x/a.go` (with `internal/x/b.go` reverted too): does not build: undefined helper. Trace its base version with `git -C " + ShellWord(h.W) + " show " + ShellWord("base:internal/x/a.go") + "` instead."
	if len(entries) != 2 || entries[0] != want {
		t.Errorf("entries = %q, want first %q", entries, want)
	}
	if strings.Contains(entries[0], "go -C "+ShellWord(h.W)+" test") {
		t.Errorf("a failing entry carries a test command: %s", entries[0])
	}
	if baseOverlayAllEntry(body) == "" {
		t.Errorf("the all-files fallback is missing: %s", body)
	}
	if calls := h.calls("go", "-C", h.W, "test"); len(calls) != 0 {
		t.Errorf("test calls = %v, want none", calls)
	}
}

func TestBaseOverlayNamedFileClosureReadsTheWholeVetOutput(t *testing.T) {
	output := "# pkg\nx.go:1:1: one\nx.go:2:2: two\nx.go:3:3: three\ninternal/x/b.go:20:12: w.quoted undefined"
	h := overlayVetHarness(t, "internal/x/a.go\x00internal/x/b.go\x00", false,
		clitest.Reply{Exit: 1, Stderr: output}, clitest.Reply{Exit: 1, Stderr: output})
	req, _, entries := overlayVetResult(t, h)
	// The first three lines are all the entry shows; b.go is only in the fifth.
	want := "- `internal/x/a.go` (with `internal/x/b.go` reverted too): does not build: # pkg; x.go:1:1: one; x.go:2:2: two. Trace its base version with `git -C " + ShellWord(h.W) + " show " + ShellWord("base:internal/x/a.go") + "` instead."
	if len(entries) < 1 || entries[0] != want {
		t.Errorf("entries = %q, want first %q", entries, want)
	}
	if got, want := baseOverlayReplace(t, filepath.Join(req.TMPDir, "overlay-1.json")), baseOverlayWantReplace(h, req.TMPDir, "internal/x/a.go", "internal/x/b.go"); !reflect.DeepEqual(got, want) {
		t.Errorf("overlay-1 = %v, want %v", got, want)
	}
}

func TestBaseOverlayNamedFileClosureKeepsNewFileNote(t *testing.T) {
	// b.go has a base version here; a.go does not.
	h := namedVetHarness(t, "internal/x/a.go\x00internal/x/b.go\x00", func(p string) bool { return p == "internal/x/a.go" }, namedVetReplies(
		clitest.Reply{Exit: 1, Stderr: "internal/x/b.go:20:12: w.quoted undefined"}, clitest.Reply{}, clitest.Reply{}))
	req, _, entries := overlayVetResult(t, h)
	want := "- `internal/x/a.go` (new in this slice; the overlay hides it) (with `internal/x/b.go` reverted too): `" + baseOverlayCommand(h.W, req.TMPDir, 1, "internal/x") + "`"
	if len(entries) < 1 || entries[0] != want {
		t.Errorf("entries = %q, want first %q", entries, want)
	}
	wantReplace := map[string]string{
		wantOverlayKey(h.W, "internal/x/a.go"): "",
		wantOverlayKey(h.W, "internal/x/b.go"): filepath.Join(req.TMPDir, "base", "internal/x/b.go"),
	}
	if got := baseOverlayReplace(t, filepath.Join(req.TMPDir, "overlay-1.json")); !reflect.DeepEqual(got, wantReplace) {
		t.Errorf("overlay-1 = %v, want %v", got, wantReplace)
	}
}

func TestBaseOverlayRevertsANamedTestFileToo(t *testing.T) {
	for _, name := range []string{"internal/x/a_test.go", "./a_test.go", "WORKTREE/internal/x/a_test.go"} {
		t.Run(name, func(t *testing.T) {
			h := namedVetHarness(t, "internal/x/a.go\x00internal/x/a_test.go\x00", func(string) bool { return false }, func(W string) []clitest.Reply {
				return []clitest.Reply{{Exit: 1, Stderr: strings.ReplaceAll(name, "WORKTREE", W) + ":201:12: pane.page undefined"}, {}}
			})
			req, body, entries := overlayVetResult(t, h)
			want := "- `internal/x/a.go` (with `internal/x/a_test.go` reverted too): `" + baseOverlayCommand(h.W, req.TMPDir, 1, "internal/x") + "`. Tests this slice added in `internal/x/a_test.go` do not run."
			if !reflect.DeepEqual(entries, []string{want}) {
				t.Errorf("entries = %q, want %q", entries, want)
			}
			if got, want := baseOverlayReplace(t, filepath.Join(req.TMPDir, "overlay-1.json")), baseOverlayWantReplace(h, req.TMPDir, "internal/x/a.go", "internal/x/a_test.go"); !reflect.DeepEqual(got, want) {
				t.Errorf("overlay-1 = %v, want %v", got, want)
			}
			if calls := baseOverlayVetCalls(h); len(calls) != 2 {
				t.Errorf("vet calls = %d, want two", len(calls))
			}
			if baseOverlayAllEntry(body) != "" {
				t.Errorf("unexpected all-files entry: %s", body)
			}
			requireOtherFileLines(t, body, h.W, []string{"internal/x/a_test.go"})
		})
	}
}

func TestBaseOverlayTestFileClosureHidesANewTestFile(t *testing.T) {
	h := namedVetHarness(t, "internal/x/a.go\x00internal/x/a_test.go\x00", func(p string) bool { return strings.HasSuffix(p, "_test.go") }, namedVetReplies(
		clitest.Reply{Exit: 1, Stderr: "internal/x/a_test.go:201:12: pane.page undefined"}, clitest.Reply{}))
	req, _, entries := overlayVetResult(t, h)
	want := baseOverlayWantReplace(h, req.TMPDir, "internal/x/a.go")
	want[wantOverlayKey(h.W, "internal/x/a_test.go")] = ""
	if got := baseOverlayReplace(t, filepath.Join(req.TMPDir, "overlay-1.json")); !reflect.DeepEqual(got, want) {
		t.Errorf("overlay-1 = %v, want %v", got, want)
	}
	if len(entries) != 1 || !strings.HasSuffix(entries[0], ". Tests this slice added in `internal/x/a_test.go` do not run.") {
		t.Errorf("missing reverted-test note: %q", entries)
	}
}

func TestBaseOverlayTestFileClosureRepeatsAcrossFileKinds(t *testing.T) {
	h := overlayVetHarness(t, "internal/x/a.go\x00internal/x/b.go\x00internal/x/a_test.go\x00", false,
		clitest.Reply{Exit: 1, Stderr: "internal/x/a_test.go:201:12: pane.page undefined"},
		clitest.Reply{Exit: 1, Stderr: "internal/x/b.go:1:1: undefined"}, clitest.Reply{}, clitest.Reply{})
	req, _, entries := overlayVetResult(t, h)
	want := []string{
		"- `internal/x/a.go` (with `internal/x/a_test.go`, `internal/x/b.go` reverted too): `" + baseOverlayCommand(h.W, req.TMPDir, 1, "internal/x") + "`. Tests this slice added in `internal/x/a_test.go` do not run.",
		"- `internal/x/b.go`: `" + baseOverlayCommand(h.W, req.TMPDir, 2, "internal/x") + "`",
	}
	if !reflect.DeepEqual(entries, want) {
		t.Errorf("entries = %q, want %q", entries, want)
	}
	if got, want := baseOverlayReplace(t, filepath.Join(req.TMPDir, "overlay-1.json")), baseOverlayWantReplace(h, req.TMPDir, "internal/x/a.go", "internal/x/a_test.go", "internal/x/b.go"); !reflect.DeepEqual(got, want) {
		t.Errorf("overlay-1 = %v, want %v", got, want)
	}
	if calls := baseOverlayVetCalls(h); len(calls) != 4 {
		t.Errorf("vet calls = %d, want four", len(calls))
	}
}

func TestBaseOverlayRevertedTestFileGetsNoPassRun(t *testing.T) {
	// A successful test reply would wrongly claim coverage if the probe ran.
	h := newHarness(t, func(o *harnessOpts) {
		o.routesFor = func(P, W string) []clitest.Route {
			return baseOverlayRoutes(W, "internal/x/a.go\x00internal/x/a_test.go\x00", "",
				baseOverlayShow(W, "internal/x/a.go", "package x\n"),
				baseOverlayShow(W, "internal/x/a_test.go", "package x\n"),
				clitest.Route{Tool: "go", Args: []string{"-C", W, "vet"}, Prefix: true, Seq: []clitest.Reply{{Exit: 1, Stderr: "internal/x/a_test.go:201:12: pane.page undefined"}, {}}},
				clitest.Route{Tool: "go", Args: []string{"-C", W, "test"}, Prefix: true})
		}
	})
	req, _, entries := overlayVetResult(t, h)
	if len(baseOverlayVetCalls(h)) != 2 || len(entries) != 1 || strings.Contains(entries[0], "does not build") {
		t.Errorf("closure did not build: %q", entries)
	}
	if len(entries) != 1 || strings.Contains(entries[0], "Passes in full") {
		t.Errorf("reverted tests got a pass note: %q", entries)
	}
	if calls := h.calls("go", "-C", h.W, "test", "-overlay", filepath.Join(req.TMPDir, "overlay-1.json")); len(calls) != 0 {
		t.Errorf("reverted tests got a pass run: %v", calls)
	}
}

func TestBaseOverlayGateBriefHasItsOwnSection(t *testing.T) {
	h := overlayVetHarness(t, "internal/x/a.go\x00", false, clitest.Reply{})
	reviewer, _, _ := overlayVetResult(t, h)
	seen := false
	for _, gate := range h.runner.requests() {
		if gate.Role != RoleGate {
			continue
		}
		seen = true
		body, found := baseOverlayBody(gate.Brief)
		if !found {
			t.Error("gate missing Base overlays section")
			continue
		}
		want := []string{"- `internal/x/a.go`: `" + baseOverlayCommand(h.W, gate.TMPDir, 1, "internal/x") + "`"}
		if got := baseOverlayEntries(body); !reflect.DeepEqual(got, want) {
			t.Errorf("gate entries = %q, want %q", got, want)
		}
		if gate.TMPDir == reviewer.TMPDir {
			t.Error("gate reused reviewer temp directory")
		}
		overlay := filepath.Join(gate.TMPDir, "overlay-1.json")
		if got, want := baseOverlayReplace(t, overlay), baseOverlayWantReplace(h, gate.TMPDir, "internal/x/a.go"); !reflect.DeepEqual(got, want) {
			t.Errorf("gate overlay = %v, want %v", got, want)
		}
		if calls := h.calls("go", "-C", h.W, "vet", "-overlay", overlay, "./internal/x"); len(calls) != 1 {
			t.Errorf("gate vet calls = %v, want one", calls)
		}
	}
	if !seen {
		t.Fatal("no gate ran")
	}
}

func TestBaseOverlayOnlyForReviewerAndGate(t *testing.T) {
	h := architectHarness(t, func(o *harnessOpts) {
		o.routesFor = func(P, W string) []clitest.Route {
			return baseOverlayRoutes(W, "internal/x/x.go\x00", "", baseOverlayShow(W, "internal/x/x.go", "package x\n"))
		}
	})
	requireState(t, h.start(), runrec.StateAwaitingApproval)
	seen := map[string]bool{}
	for _, req := range h.runner.requests() {
		seen[req.Role] = true
		_, has := baseOverlayBody(req.Brief)
		if want := req.Role == RoleReviewer || req.Role == RoleGate; has != want {
			t.Errorf("%s brief holds a Base overlays section = %v, want %v", req.Role, has, want)
		}
	}
	for _, role := range []string{RoleReviewer, RoleArchitect, RoleGate} {
		if !seen[role] {
			t.Fatalf("role %s did not run: %v", role, h.runner.roles())
		}
	}
}

// overlaySourceHarness keeps the changed test sources on disk while routing vet.
func overlaySourceHarness(t *testing.T, files map[string]string, changed string, newProduct bool, replies ...clitest.Reply) *harness {
	t.Helper()
	return overlayBaseSourceHarness(t, files, nil, changed, newProduct, replies...)
}

// overlayBaseAbsent marks a path in the bases map of overlayBaseSourceHarness
// that the base lacks.
const overlayBaseAbsent = "\x00absent"

// overlayBaseUnreadable marks a path whose base read fails for another reason.
const overlayBaseUnreadable = "\x00unreadable"

// overlayBaseSourceHarness is overlaySourceHarness with the base version of
// chosen paths: bases maps a path to its base source or to overlayBaseAbsent.
// Every other changed path has the base source "package x\n".
func overlayBaseSourceHarness(t *testing.T, files, bases map[string]string, changed string, newProduct bool, replies ...clitest.Reply) *harness {
	t.Helper()
	return overlaySliceHarness(t, files, bases, changed, newProduct, "", replies...)
}

// overlaySliceHarness is overlayBaseSourceHarness for a slice whose Failing
// tests section is failing (adj 1294). An empty failing keeps the default slice.
func overlaySliceHarness(t *testing.T, files, bases map[string]string, changed string, newProduct bool, failing string, replies ...clitest.Reply) *harness {
	t.Helper()
	return ucsReviewerHarness(t, files, changed, func(W string) []clitest.Route {
		var routes []clitest.Route
		if failing != "" {
			routes = append(routes, clitest.Route{Tool: "slicer", Args: []string{"show", item, "--json", "--lean", "--root", W}, Stdout: sectionsSliceJSON(t, item, [2]string{"Failing tests", failing})})
		}
		routes = append(routes, clitest.Route{Tool: "go", Args: []string{"-C", W, "vet"}, Prefix: true, Seq: replies})
		for _, p := range strings.Split(strings.TrimSuffix(changed, "\x00"), "\x00") {
			base, custom := bases[p]
			switch {
			case custom && base == overlayBaseAbsent, !custom && newProduct && p == "internal/x/a.go":
				routes = append(routes, baseOverlayNotInBase(W, p))
			case custom && base == overlayBaseUnreadable:
				routes = append(routes, clitest.Route{Tool: "git", Args: []string{"-C", W, "show", "base:" + p}, Exit: 1, Stderr: "fatal: unreadable\n"})
			case custom:
				routes = append(routes, baseOverlayShow(W, p, base))
			default:
				routes = append(routes, baseOverlayShow(W, p, "package x\n"))
			}
		}
		return routes
	})
}

func overlayTestLines(body string) []string {
	var lines []string
	for _, line := range strings.Split(body, "\n") {
		if strings.HasPrefix(line, "  - Test `") {
			lines = append(lines, line)
		}
	}
	return lines
}

func wantOverlayTestLine(h *harness, req Request, name string, n int) string {
	return "  - Test `" + name + "`: `go -C " + ShellWord(h.W) + " test -overlay " + ShellWord(filepath.Join(req.TMPDir, fmt.Sprintf("overlay-%d.json", n))) + " -count=1 -run " + name + " ./internal/x`"
}

func TestBaseOverlayPerTestLines(t *testing.T) {
	for _, tc := range []struct {
		name    string
		files   map[string]string
		changed string
		replies []clitest.Reply
		want    []string
	}{
		{
			name:    "PerTestLines",
			files:   map[string]string{"internal/x/a_test.go": "package x\nfunc TestOne(t *T) {}\nfunc helper() {}\nfunc TestMain(m *M) {}\nfunc BenchmarkX(b *B) {}\nfunc (r R) TestM(t *T) {}\nfunc Testlower(t *T) {}\nfunc TestResult(t *T) int {return 0}\nfunc TestZero() {}\nfunc TestMany(a, b *T) {}\nfunc TestTwo(t *T) {}\n"},
			changed: "internal/x/a.go\x00internal/x/a_test.go\x00",
			replies: []clitest.Reply{{}},
			want:    []string{"TestOne", "TestTwo"},
		},
		{
			name:    "OnlySamePackage",
			files:   map[string]string{"internal/x/a_test.go": "package x\nfunc TestOne(t *T) {}", "internal/y/b_test.go": "package y\nfunc TestOther(t *T) {}"},
			changed: "internal/x/a.go\x00internal/x/a_test.go\x00internal/y/b_test.go\x00",
			replies: []clitest.Reply{{}},
			want:    []string{"TestOne"},
		},
		{
			name:    "SkipRevertedTestFile",
			files:   map[string]string{"internal/x/a_test.go": "package x\nfunc TestReverted(t *T) {}", "internal/x/b_test.go": "package x\nfunc TestKept(t *T) {}"},
			changed: "internal/x/a.go\x00internal/x/a_test.go\x00internal/x/b_test.go\x00",
			replies: []clitest.Reply{{Exit: 1, Stderr: "internal/x/a_test.go:1:1: undefined"}, {}},
			want:    []string{"TestKept"},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := overlaySourceHarness(t, tc.files, tc.changed, false, tc.replies...)
			req, body, _ := overlayVetResult(t, h)
			var want []string
			for _, name := range tc.want {
				want = append(want, wantOverlayTestLine(h, req, name, 1))
			}
			if got := overlayTestLines(body); !reflect.DeepEqual(got, want) {
				t.Fatalf("per-test lines = %q, want %q", got, want)
			}
			if !strings.Contains(body, "\n"+strings.Join(want, "\n")) {
				t.Fatal("per-test lines are not consecutive entry sub-lines")
			}
		})
	}
}

func TestBaseOverlayPerTestLinesUnreadableFileIsSilent(t *testing.T) {
	for _, source := range []string{"", "package x\nfunc TestBroken("} {
		t.Run(fmt.Sprintf("source-%d", len(source)), func(t *testing.T) {
			files := map[string]string{"internal/x/a_test.go": "package x\nfunc TestOne(t *T) {}"}
			if source != "" {
				files["internal/x/b_test.go"] = source
			}
			h := overlaySourceHarness(t, files, "internal/x/a.go\x00internal/x/a_test.go\x00internal/x/b_test.go\x00", false, clitest.Reply{})
			req, body, entries := overlayVetResult(t, h)
			if got, want := overlayTestLines(body), []string{wantOverlayTestLine(h, req, "TestOne", 1)}; !reflect.DeepEqual(got, want) {
				t.Fatalf("readable-test lines = %q, want %q", got, want)
			}
			if strings.Contains(body, "Check incomplete") || len(entries) != 1 || entries[0] != "- `internal/x/a.go`: `"+baseOverlayCommand(h.W, req.TMPDir, 1, "internal/x")+"`" {
				t.Fatalf("unreadable source changed entry: %s", body)
			}
		})
	}
}

func TestBaseOverlayPerTestLinesLimit(t *testing.T)   { checkOverlayTestLimit(t, 2, 13) }
func TestBaseOverlayPerTestLinesCapAt20(t *testing.T) { checkOverlayTestLimit(t, 1, 25) }

func checkOverlayTestLimit(t *testing.T, products, tests int) {
	t.Helper()
	source := "package x\n"
	for i := range tests {
		source += fmt.Sprintf("func Test%02d(t *T) {}\n", i)
	}
	changed := "internal/x/a.go\x00internal/x/a_test.go\x00"
	if products == 2 {
		changed += "internal/x/b.go\x00"
	}
	h := overlaySourceHarness(t, map[string]string{"internal/x/a_test.go": source}, changed, false, clitest.Reply{})
	req, body, _ := overlayVetResult(t, h)
	var want []string
	for n := 1; n <= products; n++ {
		for i := 0; i < tests && len(want) < 20; i++ {
			want = append(want, wantOverlayTestLine(h, req, fmt.Sprintf("Test%02d", i), n))
		}
	}
	if got := overlayTestLines(body); !reflect.DeepEqual(got, want) {
		t.Fatalf("capped lines = %q, want %q", got, want)
	}
	wantNotice := fmt.Sprintf("%d more test lines were left out (ork lists at most 20).", products*tests-20)
	if !strings.Contains(body, wantNotice) {
		t.Fatalf("missing %q", wantNotice)
	}
}

// The guard marker, note and intro sentence of S682 (adj 732); the note also
// covers a negative-only test (S775, adj 801) and a guard against a bug only
// this slice's own new code could add (S1039, adj 911).
const (
	overlayGuardMarker = "// ork:passes-on-base\n"
	overlayGuardNote   = "Passes on the base by design: it guards against over-skipping, asserts that something does not happen, or guards against a bug only this slice's own new code could add, so green with the file reverted is expected."
	overlayGuardIntro  = "A `Test` line that ends with the guard note is meant to stay green with the file reverted."
)

func TestBaseOverlayMarksATestThatPassesOnBaseByDesign(t *testing.T) {
	source := "package x\n" + overlayGuardMarker + "func TestOne(t *T) {}\nfunc TestTwo(t *T) {}\n"
	h := overlaySourceHarness(t, map[string]string{"internal/x/a_test.go": source}, "internal/x/a.go\x00internal/x/a_test.go\x00", false, clitest.Reply{})
	req, body, _ := overlayVetResult(t, h)
	want := []string{wantOverlayTestLine(h, req, "TestOne", 1) + ". " + overlayGuardNote, wantOverlayTestLine(h, req, "TestTwo", 1)}
	if got := overlayTestLines(body); !reflect.DeepEqual(got, want) {
		t.Fatalf("per-test lines = %q, want %q", got, want)
	}
}

func TestBaseOverlayGuardMarkOnlyCountsOnATestFunction(t *testing.T) {
	source := "package x\n" +
		overlayGuardMarker + "func helper() {}\n" +
		overlayGuardMarker + "func (r R) TestM(t *T) {}\n" +
		overlayGuardMarker + "func Testlower(t *T) {}\n" +
		overlayGuardMarker + "\nfunc TestDetached(t *T) {}\n" +
		"func TestInBody(t *T) {\n\t" + overlayGuardMarker + "\t_ = 1\n}\n" +
		"func TestPlain(t *T) {}\n" +
		"// TestProse has a doc comment without the marker.\nfunc TestProse(t *T) {}\n" +
		"// ork:passes-on-base later\nfunc TestNearMiss(t *T) {}\n" +
		"// TestMulti has more doc lines.\n" + overlayGuardMarker + "func TestMulti(t *T) {}\n" +
		overlayGuardMarker + "func TestMarked(t *T) {}\n"
	h := overlaySourceHarness(t, map[string]string{"internal/x/a_test.go": source}, "internal/x/a.go\x00internal/x/a_test.go\x00", false, clitest.Reply{})
	req, body, _ := overlayVetResult(t, h)
	want := []string{
		wantOverlayTestLine(h, req, "TestDetached", 1),
		wantOverlayTestLine(h, req, "TestInBody", 1),
		wantOverlayTestLine(h, req, "TestPlain", 1),
		wantOverlayTestLine(h, req, "TestProse", 1),
		wantOverlayTestLine(h, req, "TestNearMiss", 1),
		wantOverlayTestLine(h, req, "TestMulti", 1) + ". " + overlayGuardNote,
		wantOverlayTestLine(h, req, "TestMarked", 1) + ". " + overlayGuardNote,
	}
	if got := overlayTestLines(body); !reflect.DeepEqual(got, want) {
		t.Fatalf("per-test lines = %q, want %q", got, want)
	}
	if n := strings.Count(body, overlayGuardNote); n != 2 {
		t.Fatalf("guard note appears %d times, want 2: %s", n, body)
	}
}

func TestBaseOverlayGuardNoteSurvivesTheLineLimit(t *testing.T) {
	build := func(marked int) string {
		source := "package x\n"
		for i := range 25 {
			if i == marked {
				source += overlayGuardMarker
			}
			source += fmt.Sprintf("func Test%02d(t *T) {}\n", i)
		}
		return source
	}
	run := func(t *testing.T, marked int) (*harness, Request, string) {
		h := overlaySourceHarness(t, map[string]string{"internal/x/a_test.go": build(marked)}, "internal/x/a.go\x00internal/x/a_test.go\x00", false, clitest.Reply{})
		req, body, _ := overlayVetResult(t, h)
		return h, req, body
	}
	t.Run("listed", func(t *testing.T) {
		h, req, body := run(t, 19)
		lines := overlayTestLines(body)
		if len(lines) != 20 {
			t.Fatalf("listed %d test lines, want 20", len(lines))
		}
		if want := wantOverlayTestLine(h, req, "Test19", 1) + ". " + overlayGuardNote; lines[19] != want {
			t.Fatalf("last line = %q, want %q", lines[19], want)
		}
		if !strings.Contains(body, "5 more test lines were left out (ork lists at most 20).") {
			t.Fatalf("missing left-out count: %s", body)
		}
	})
	t.Run("left out", func(t *testing.T) {
		h, req, body := run(t, 20)
		lines := overlayTestLines(body)
		if len(lines) != 20 || lines[19] != wantOverlayTestLine(h, req, "Test19", 1) {
			t.Fatalf("test lines = %q", lines)
		}
		if strings.Contains(body, overlayGuardNote) || strings.Contains(body, overlayGuardIntro) {
			t.Fatalf("a marked test left out by the cap added a guard text: %s", body)
		}
		if !strings.Contains(body, "5 more test lines were left out (ork lists at most 20).") {
			t.Fatalf("missing left-out count: %s", body)
		}
	})
}

func TestBaseOverlayIntroNamesGuardLinesOnlyWhenListed(t *testing.T) {
	const anchor = "A test this slice added for that file should fail with the file reverted. "
	for _, tc := range []struct {
		name   string
		source string
		want   bool
	}{
		{"marked", "package x\n" + overlayGuardMarker + "func TestOne(t *T) {}\nfunc TestTwo(t *T) {}\n", true},
		{"unmarked", "package x\nfunc TestOne(t *T) {}\nfunc TestTwo(t *T) {}\n", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := overlaySourceHarness(t, map[string]string{"internal/x/a_test.go": tc.source}, "internal/x/a.go\x00internal/x/a_test.go\x00", false, clitest.Reply{})
			_, body, _ := overlayVetResult(t, h)
			if n := strings.Count(body, overlayGuardIntro); (n == 1) != tc.want || n > 1 {
				t.Fatalf("intro holds the guard sentence %d times, want present = %v: %s", n, tc.want, body)
			}
			wantIntro := anchor + "An entry marked"
			if tc.want {
				wantIntro = anchor + overlayGuardIntro + " An entry marked"
			}
			if !strings.Contains(body, wantIntro) {
				t.Fatalf("intro does not hold %q: %s", wantIntro, body)
			}
		})
	}
}

func TestBaseOverlayMarkedTestInRevertedFileGetsNoLine(t *testing.T) {
	changed := "internal/x/a.go\x00internal/x/a_test.go\x00internal/x/b_test.go\x00"
	vet := []clitest.Reply{{Exit: 1, Stderr: "internal/x/a_test.go:1:1: undefined"}, {}}
	t.Run("only the reverted file is marked", func(t *testing.T) {
		files := map[string]string{
			"internal/x/a_test.go": "package x\n" + overlayGuardMarker + "func TestReverted(t *T) {}\n",
			"internal/x/b_test.go": "package x\nfunc TestKept(t *T) {}\n",
		}
		h := overlaySourceHarness(t, files, changed, false, vet...)
		req, body, _ := overlayVetResult(t, h)
		if got, want := overlayTestLines(body), []string{wantOverlayTestLine(h, req, "TestKept", 1)}; !reflect.DeepEqual(got, want) {
			t.Fatalf("test lines = %q, want %q", got, want)
		}
		if strings.Contains(body, overlayGuardNote) || strings.Contains(body, overlayGuardIntro) {
			t.Fatalf("a marked test in a reverted file added a guard text: %s", body)
		}
	})
	t.Run("the kept file is marked too", func(t *testing.T) {
		files := map[string]string{
			"internal/x/a_test.go": "package x\n" + overlayGuardMarker + "func TestReverted(t *T) {}\n",
			"internal/x/b_test.go": "package x\n" + overlayGuardMarker + "func TestKept(t *T) {}\n",
		}
		h := overlaySourceHarness(t, files, changed, false, vet...)
		req, body, _ := overlayVetResult(t, h)
		if got, want := overlayTestLines(body), []string{wantOverlayTestLine(h, req, "TestKept", 1) + ". " + overlayGuardNote}; !reflect.DeepEqual(got, want) {
			t.Fatalf("test lines = %q, want %q", got, want)
		}
		if strings.Contains(body, "TestReverted") {
			t.Fatalf("the reverted file's test is listed: %s", body)
		}
		if n := strings.Count(body, overlayGuardIntro); n != 1 {
			t.Fatalf("intro holds the guard sentence %d times, want 1", n)
		}
	})
}

// TestTestsBuildThemselves: a package whose test files run go build, go run or
// go install reports true (S1636); other packages, and an unreadable directory,
// report false.
func TestTestsBuildThemselves(t *testing.T) {
	for _, tc := range []struct {
		name, file, source string
		want               bool
	}{
		// The sources are interpreted strings, so the quotes around go and the
		// verb are escaped in this file; the test writes the real text to disk.
		{"build", "a_test.go", "exec.Command(\"go\", \"build\", \"./cmd/x\")", true},
		{"run", "a_test.go", "exec.Command(\"go\", \"run\", \"./cmd/x\")", true},
		{"install", "a_test.go", "exec.Command(\"go\", \"install\", \"./cmd/x\")", true},
		{"command context", "a_test.go", "exec.CommandContext(ctx, \"go\", \"install\", \"./cmd/x\")", true},
		{"no space after comma", "a_test.go", "exec.Command(\"go\",\"build\")", true},
		{"vet only", "a_test.go", "exec.Command(\"go\", \"vet\", \"./...\")", false},
		{"no subprocess", "a_test.go", "func TestX(t *testing.T) {}", false},
		{"non-test file", "a.go", "exec.Command(\"go\", \"build\")", false},
		{"subdirectory", "sub/a_test.go", "exec.Command(\"go\", \"build\")", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			full := filepath.Join(dir, filepath.FromSlash(tc.file))
			if err := os.MkdirAll(filepath.Dir(full), 0o700); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(full, []byte(tc.source+"\n"), 0o600); err != nil {
				t.Fatal(err)
			}
			if got := testsBuildThemselves(dir); got != tc.want {
				t.Errorf("testsBuildThemselves = %v, want %v", got, tc.want)
			}
		})
	}
	if testsBuildThemselves(filepath.Join(t.TempDir(), "missing")) {
		t.Error("testsBuildThemselves of a missing directory = true, want false")
	}
	// The engine package has no test that runs go build, so its base overlay
	// entries must not carry the Inconclusive line; a fixture written as a literal
	// in a test file here would make every internal/engine entry wrong.
	if testsBuildThemselves(".") {
		t.Error("testsBuildThemselves(\".\") = true for internal/engine: a test file here holds the go build pattern, so its base overlay entries would wrongly carry the Inconclusive line")
	}
}

// overlayInnerBuildWant is the Inconclusive line a changed non-test Go file gets
// when its package's tests run go build themselves (S1636).
const overlayInnerBuildWant = "  - Inconclusive here: this package's tests run go build themselves, and that inner build ignores -overlay, so a pass under this overlay does not show the test misses the change."

// TestBaseOverlayMarksInnerGoBuildInconclusive: the changed non-test file of a
// package whose tests run go build gets the Inconclusive line after its overlay
// lines, and a file of a package without such tests gets none (S1636).
func TestBaseOverlayMarksInnerGoBuildInconclusive(t *testing.T) {
	files := map[string]string{
		"internal/x/a_test.go": "package x\nimport \"os/exec\"\nfunc TestBuild(t *T) { exec.Command(\"go\", \"build\", \"./cmd/x\") }\n",
		"internal/y/b_test.go": "package y\nfunc TestPlain(t *T) {}\n",
	}
	changed := "internal/x/a.go\x00internal/y/b.go\x00internal/x/a_test.go\x00internal/y/b_test.go\x00"
	h := overlaySourceHarness(t, files, changed, false, clitest.Reply{}, clitest.Reply{})
	_, body, _ := overlayVetResult(t, h)
	if n := strings.Count(body, overlayInnerBuildWant); n != 1 {
		t.Fatalf("Inconclusive lines = %d, want 1: %s", n, body)
	}
	x := strings.Index(body, "- `internal/x/a.go`")
	y := strings.Index(body, "- `internal/y/b.go`")
	at := strings.Index(body, overlayInnerBuildWant)
	if x < 0 || y < 0 || at <= x || at >= y {
		t.Fatalf("Inconclusive line is not in the internal/x/a.go entry (entries at %d and %d, line at %d): %s", x, y, at, body)
	}
}

// TestBaseOverlayInnerBuildDropsThePassNote: a passing entry for a package
// whose tests run go build themselves shows the Inconclusive line and makes no
// pass-note claim that no test covers the file (S1639).
func TestBaseOverlayInnerBuildDropsThePassNote(t *testing.T) {
	h := overlayPassHarness(t, "internal/x/a.go\x00", false, clitest.Reply{}, clitest.Reply{})
	if err := os.MkdirAll(filepath.Join(h.W, "internal/x"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(h.W, "internal/x/a_test.go"), []byte("package x\nimport \"os/exec\"\nfunc TestBuild(t *T) { exec.Command(\"go\", \"build\", \"./cmd/x\") }\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	e := &Engine{d: h.deps, proj: h.proj}
	tmp := t.TempDir()
	section := e.baseOverlaySection(context.Background(), runrec.Record{Worktree: h.W}, tmp, branchChangeResult{MergeBase: "base", Paths: []string{"internal/x/a.go"}}, "", nil)
	if section == nil {
		t.Fatal("no Base overlays section")
	}
	if !strings.Contains(section.Body, overlayInnerBuildWant) {
		t.Fatalf("Inconclusive line missing: %s", section.Body)
	}
	for _, want := range []string{"Passes in full with this file reverted", "no test in this package covers it"} {
		if strings.Contains(section.Body, want) {
			t.Fatalf("body holds pass-note claim %q: %s", want, section.Body)
		}
	}
}

// TestBaseOverlayInnerBuildLineEndsTheEntry: the Inconclusive line comes after
// the API-kept line of its entry, and no sub-line of that entry follows it (S1636).
func TestBaseOverlayInnerBuildLineEndsTheEntry(t *testing.T) {
	h := overlayBaseSourceHarness(t, map[string]string{"internal/x/a.go": apiBranch900, "internal/x/a_test.go": "package x\nimport \"os/exec\"\nfunc TestOne(t *T) { exec.Command(\"go\", \"build\", \"./cmd/x\") }\n"}, map[string]string{"internal/x/a.go": apiBase900}, "internal/x/a.go\x00internal/x/a_test.go\x00", false, clitest.Reply{})
	_, body, _ := overlayVetResult(t, h)
	api := strings.Index(body, "  - Base bodies, this slice's API kept (")
	at := strings.Index(body, overlayInnerBuildWant)
	if api < 0 || at < 0 || at < api {
		t.Fatalf("API-kept line at %d and Inconclusive line at %d, want the API-kept line first: %s", api, at, body)
	}
	next, _, _ := strings.Cut(strings.TrimPrefix(body[at+len(overlayInnerBuildWant):], "\n"), "\n")
	if strings.HasPrefix(next, "  ") {
		t.Fatalf("a sub-line of the entry follows the Inconclusive line: %q", next)
	}
}

// overlayFakecliWant is the fakecli line a changed internal/clitest/clitest.go
// entry gets (S1722).
const overlayFakecliWant = "  - Inconclusive for fake calls: the fakecli binary that clitest's fakes run is built at runtime without -overlay, so no overlay of this file, importer lines included, changes what a fake call does. A pass does not show that a test misses a change to that code."

// TestBaseOverlayMarksClitestOverlayUnreached: a passing clitest.go entry gets
// the fakecli line and no pass note, while another file's entry keeps its note
// (S1722).
func TestBaseOverlayMarksClitestOverlayUnreached(t *testing.T) {
	h := overlayPassHarness(t, "internal/clitest/clitest.go\x00internal/y/b.go\x00", false, clitest.Reply{}, clitest.Reply{}, clitest.Reply{})
	_, body, _ := overlayVetResult(t, h)
	if n := strings.Count(body, overlayFakecliWant); n != 1 {
		t.Fatalf("fakecli lines = %d, want 1: %s", n, body)
	}
	if n := strings.Count(body, overlayPassWant); n != 1 {
		t.Fatalf("Passes in full notes = %d, want 1: %s", n, body)
	}
	clitestEntry := strings.Index(body, "- `internal/clitest/clitest.go`")
	yEntry := strings.Index(body, "- `internal/y/b.go`")
	at := strings.Index(body, overlayFakecliWant)
	if clitestEntry < 0 || yEntry < 0 || at <= clitestEntry || at >= yEntry {
		t.Fatalf("fakecli line is not in the clitest.go entry (entries at %d and %d, line at %d): %s", clitestEntry, yEntry, at, body)
	}
	if strings.Contains(body[clitestEntry:yEntry], overlayPassWant) {
		t.Fatalf("clitest.go entry holds a pass-note claim: %s", body)
	}
	if !strings.Contains(body[yEntry:], overlayPassWant) {
		t.Fatalf("internal/y/b.go entry lost its pass note: %s", body)
	}
}

// TestBaseOverlayClitestLineFollowsTheAPIKeptLine: when the plain revert of
// clitest.go does not build but the API-kept overlay does, the entry still gets
// the fakecli line after the API-kept line, with no sub-line after it (S1722).
func TestBaseOverlayClitestLineFollowsTheAPIKeptLine(t *testing.T) {
	h := overlayBaseSourceHarness(t, map[string]string{"internal/clitest/clitest.go": apiBranch900}, map[string]string{"internal/clitest/clitest.go": apiBase900}, "internal/clitest/clitest.go\x00", false, clitest.Reply{Exit: 1, Stderr: "internal/clitest/clitest.go:1:1: undefined: helper"}, clitest.Reply{})
	_, body, _ := overlayVetResult(t, h)
	broken := strings.Index(body, "- `internal/clitest/clitest.go`: does not build")
	api := strings.Index(body, "  - Base bodies, this slice's API kept (")
	at := strings.Index(body, overlayFakecliWant)
	if broken < 0 || api < 0 || at < 0 || at < api || api < broken {
		t.Fatalf("does-not-build at %d, API-kept at %d, fakecli at %d, want that order: %s", broken, api, at, body)
	}
	next, _, _ := strings.Cut(strings.TrimPrefix(body[at+len(overlayFakecliWant):], "\n"), "\n")
	if strings.HasPrefix(next, "  ") {
		t.Fatalf("a sub-line of the entry follows the fakecli line: %q", next)
	}
}

// overlayHelperLines returns the section's helper lines (S675).
func overlayHelperLines(body string) []string {
	var lines []string
	for _, line := range strings.Split(body, "\n") {
		if strings.Contains(line, "Helper `") {
			lines = append(lines, line)
		}
	}
	return lines
}

func wantOverlayHelperLine(name, file string, line int, signature string) string {
	return fmt.Sprintf("  - Helper `%s` (`%s:%d`): `%s`", name, file, line, signature)
}

const overlayHelperChanged = "internal/x/a.go\x00internal/x/a_test.go\x00"

func TestBaseOverlayListsHelpersTheSliceAdds(t *testing.T) {
	source := "package x\nfunc TestOne(t *T) {}\nfunc ownerMarks(names ...string) []string {\n\treturn nil\n}\n\nfunc vendorModel(w, h int) *Model {\n\treturn nil\n}\n"
	h := overlaySourceHarness(t, map[string]string{"internal/x/a_test.go": source}, overlayHelperChanged, false, clitest.Reply{})
	_, body, _ := overlayVetResult(t, h)
	want := []string{
		wantOverlayHelperLine("ownerMarks", "internal/x/a_test.go", 3, "func ownerMarks(names ...string) []string"),
		wantOverlayHelperLine("vendorModel", "internal/x/a_test.go", 7, "func vendorModel(w, h int) *Model"),
	}
	if got := overlayHelperLines(body); !reflect.DeepEqual(got, want) {
		t.Fatalf("helper lines = %q, want %q", got, want)
	}
	if !strings.Contains(body, "\n  - Test `TestOne`") || strings.Index(body, "  - Test `TestOne`") > strings.Index(body, want[0]) {
		t.Fatalf("helper lines do not follow the test lines: %s", body)
	}
}

// TestBaseOverlayHelperLines holds the helper-line cases that differ only in
// the changed sources, the base versions and the vet replies.
func TestBaseOverlayHelperLines(t *testing.T) {
	const a, b = "internal/x/a_test.go", "internal/x/b_test.go"
	const oldNew = "package x\nfunc oldHelper() {}\nfunc newHelper() {}\n"
	for _, tc := range []struct {
		name    string
		files   map[string]string
		bases   map[string]string
		changed string
		replies []clitest.Reply
		want    []string
	}{
		{
			name:    "HelperSignatureJoinsLines",
			files:   map[string]string{a: "package x\nfunc wide(\n\ta int,\n\tb string,\n) (\n\tint, error,\n) {\n\treturn 0, nil\n}\n"},
			changed: overlayHelperChanged,
			replies: []clitest.Reply{{}},
			want:    []string{wantOverlayHelperLine("wide", a, 2, "func wide( a int, b string, ) ( int, error, )")},
		},
		{
			name:    "HelpersSkipFunctionsAlreadyInBase",
			files:   map[string]string{a: oldNew},
			bases:   map[string]string{a: "package x\nfunc oldHelper() {}\n"},
			changed: overlayHelperChanged,
			replies: []clitest.Reply{{}},
			want:    []string{wantOverlayHelperLine("newHelper", a, 3, "func newHelper()")},
		},
		{
			name:    "HelpersOfNewTestFileAreAllNew",
			files:   map[string]string{a: oldNew},
			bases:   map[string]string{a: overlayBaseAbsent},
			changed: overlayHelperChanged,
			replies: []clitest.Reply{{}},
			want:    []string{wantOverlayHelperLine("oldHelper", a, 2, "func oldHelper()"), wantOverlayHelperLine("newHelper", a, 3, "func newHelper()")},
		},
		{
			name:    "HelpersExcludeTestsMethodsAndSpecialNames",
			files:   map[string]string{a: "package x\nfunc TestMain(m *M) {}\nfunc BenchmarkX(b *B) {}\nfunc FuzzX(f *F) {}\nfunc ExampleX() {}\nfunc (r R) helper() {}\nfunc Testlower(t *T) {}\nfunc build() {}\nfunc init() {}\n"},
			changed: overlayHelperChanged,
			replies: []clitest.Reply{{}},
			want:    []string{wantOverlayHelperLine("Testlower", a, 7, "func Testlower(t *T)"), wantOverlayHelperLine("build", a, 8, "func build()")},
		},
		{
			name:    "HelpersOnlySamePackage",
			files:   map[string]string{a: "package x\nfunc mine() {}\n", "internal/y/b_test.go": "package y\nfunc other() {}\n"},
			changed: overlayHelperChanged + "internal/y/b_test.go\x00",
			replies: []clitest.Reply{{}},
			want:    []string{wantOverlayHelperLine("mine", a, 2, "func mine()")},
		},
		{
			name:    "HelpersSkipRevertedTestFile",
			files:   map[string]string{a: "package x\nfunc revertedHelper() {}\n", b: "package x\nfunc keptHelper() {}\n"},
			changed: overlayHelperChanged + b + "\x00",
			replies: []clitest.Reply{{Exit: 1, Stderr: "internal/x/a_test.go:1:1: undefined"}, {}},
			want:    []string{wantOverlayHelperLine("keptHelper", b, 2, "func keptHelper()")},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := overlayBaseSourceHarness(t, tc.files, tc.bases, tc.changed, false, tc.replies...)
			_, body, _ := overlayVetResult(t, h)
			if got := overlayHelperLines(body); !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("helper lines = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestBaseOverlayHelpersUnreadableFileIsSilent(t *testing.T) {
	for _, source := range []string{"", "package x\nfunc broken("} {
		t.Run(fmt.Sprintf("source-%d", len(source)), func(t *testing.T) {
			files := map[string]string{"internal/x/a_test.go": "package x\nfunc readable() {}\n"}
			if source != "" {
				files["internal/x/b_test.go"] = source
			}
			h := overlaySourceHarness(t, files, overlayHelperChanged+"internal/x/b_test.go\x00", false, clitest.Reply{})
			req, body, entries := overlayVetResult(t, h)
			want := []string{wantOverlayHelperLine("readable", "internal/x/a_test.go", 2, "func readable()")}
			if got := overlayHelperLines(body); !reflect.DeepEqual(got, want) {
				t.Fatalf("readable-file helper lines = %q, want %q", got, want)
			}
			if strings.Contains(body, "Check incomplete") || len(entries) != 1 || entries[0] != "- `internal/x/a.go`: `"+baseOverlayCommand(h.W, req.TMPDir, 1, "internal/x")+"`" {
				t.Fatalf("unreadable source changed entry: %s", body)
			}
		})
	}
}

func TestBaseOverlayHelpersUnreadableBaseIsSilent(t *testing.T) {
	for name, base := range map[string]string{"read-error": overlayBaseUnreadable, "unparseable": "package x\nfunc broken("} {
		t.Run(name, func(t *testing.T) {
			h := overlayBaseSourceHarness(t, map[string]string{"internal/x/a_test.go": "package x\nfunc newHelper() {}\n"}, map[string]string{"internal/x/a_test.go": base}, overlayHelperChanged, false, clitest.Reply{})
			req, body, entries := overlayVetResult(t, h)
			if got := overlayHelperLines(body); len(got) != 0 {
				t.Fatalf("helper lines = %q, want none", got)
			}
			if len(entries) != 1 || entries[0] != "- `internal/x/a.go`: `"+baseOverlayCommand(h.W, req.TMPDir, 1, "internal/x")+"`" {
				t.Fatalf("unreadable base changed entry: %s", body)
			}
			// The other-file lines already report a base that git cannot read; the
			// helper lines add no notice of their own.
			if got, want := strings.Count(body, "Check incomplete"), map[string]int{"read-error": 1, "unparseable": 0}[name]; got != want {
				t.Fatalf("%d Check incomplete notices, want %d: %s", got, want, body)
			}
		})
	}
}

func TestBaseOverlayHelpersReadEachBaseOnce(t *testing.T) {
	h := overlaySourceHarness(t, map[string]string{"internal/x/a_test.go": "package x\nfunc newHelper() {}\n"}, overlayHelperChanged+"internal/x/b.go\x00", false, clitest.Reply{})
	_, body, _ := overlayVetResult(t, h)
	if got := len(overlayHelperLines(body)); got != 2 {
		t.Fatalf("helper lines = %d, want one under each of the two entries: %s", got, body)
	}
	// Two reads in all, with the Base overlays section sharing one read between
	// both entries and its other-file line; a separate read for any of them adds
	// to the count.
	if reads := h.calls("git", "-C", h.W, "show", "base:internal/x/a_test.go"); len(reads) != 2 {
		t.Fatalf("%d reads of the test file's base version, want 2", len(reads))
	}
}

func TestBaseOverlayHelpersLimit(t *testing.T) {
	source := "package x\n"
	for i := range 22 {
		source += fmt.Sprintf("func Test%02d(t *T) {}\n", i)
	}
	for i := range 25 {
		source += fmt.Sprintf("func helper%02d() {}\n", i)
	}
	h := overlaySourceHarness(t, map[string]string{"internal/x/a_test.go": source}, overlayHelperChanged, false, clitest.Reply{})
	_, body, _ := overlayVetResult(t, h)
	var want []string
	for i := range 20 {
		want = append(want, wantOverlayHelperLine(fmt.Sprintf("helper%02d", i), "internal/x/a_test.go", 24+i, fmt.Sprintf("func helper%02d()", i)))
	}
	if got := overlayHelperLines(body); !reflect.DeepEqual(got, want) {
		t.Fatalf("capped helper lines = %q, want %q", got, want)
	}
	if got := len(overlayTestLines(body)); got != 20 {
		t.Fatalf("test lines = %d, want 20 (the helper lines must not share their cap): %s", got, body)
	}
	testNotice := "2 more test lines were left out (ork lists at most 20)."
	helperNotice := "5 more helper lines were left out (ork lists at most 20)."
	if !strings.Contains(body, testNotice) || strings.Index(body, helperNotice) < strings.Index(body, testNotice) {
		t.Fatalf("want %q then %q in: %s", testNotice, helperNotice, body)
	}
}

func TestBaseOverlayNoHelperLinesWhenNoneAdded(t *testing.T) {
	h := overlaySourceHarness(t, map[string]string{"internal/x/a_test.go": "package x\nfunc TestOne(t *T) {}\nfunc TestTwo(t *T) {}\n"}, overlayHelperChanged, false, clitest.Reply{})
	_, body, _ := overlayVetResult(t, h)
	if strings.Contains(body, "Helper `") || strings.Contains(body, "helper lines were left out") {
		t.Fatalf("helper text without a helper: %s", body)
	}
}

func TestBaseOverlayProductOnlyOverlayWhenTestFileReverted(t *testing.T) {
	checkProductOverlay(t, false)
}
func TestBaseOverlayProductOnlyOverlayMapsNewProductFileToEmpty(t *testing.T) {
	checkProductOverlay(t, true)
}
func checkProductOverlay(t *testing.T, newProduct bool) {
	t.Helper()
	h := overlaySourceHarness(t, map[string]string{"internal/x/a_test.go": "package x\nfunc TestOne(t *T) {}"}, "internal/x/a.go\x00internal/x/a_test.go\x00internal/x/b.go\x00", newProduct,
		clitest.Reply{Exit: 1, Stderr: "internal/x/a_test.go:1:1: undefined\ninternal/x/b.go:1:1: undefined"}, clitest.Reply{}, clitest.Reply{})
	req, body, _ := overlayVetResult(t, h)
	file := filepath.Join(req.TMPDir, "overlay-1-product.json")
	want := baseOverlayWantReplace(h, req.TMPDir, "internal/x/a.go")
	if newProduct {
		want[wantOverlayKey(h.W, "internal/x/a.go")] = ""
	}
	if got := baseOverlayReplace(t, file); !reflect.DeepEqual(got, want) {
		t.Fatalf("product Replace = %v, want %v", got, want)
	}
	command := "go -C " + ShellWord(h.W) + " test -overlay " + ShellWord(file) + " -count=1 ./internal/x"
	wantLine := "  - Product file only, with this slice's tests kept (a test that needs a new symbol fails to build, which shows it is red): `" + command + "`"
	if !strings.Contains(body, "\n"+wantLine+"\n") {
		t.Fatalf("missing product command: %s", body)
	}
	for _, call := range baseOverlayReviewerGoCalls(h) {
		if slices.Contains(call.Args, file) {
			t.Fatalf("product overlay ran automatically: %v", call.Args)
		}
	}
}

func TestBaseOverlayNoProductOnlyOverlayWithoutRevertedTest(t *testing.T) {
	h := overlaySourceHarness(t, map[string]string{"internal/x/a_test.go": "package x\nfunc TestOne(t *T) {}"}, "internal/x/a.go\x00internal/x/a_test.go\x00", false, clitest.Reply{})
	req, body, _ := overlayVetResult(t, h)
	if !strings.Contains(body, wantOverlayTestLine(h, req, "TestOne", 1)) {
		t.Fatal("missing kept-test command")
	}
	if _, err := os.Stat(filepath.Join(req.TMPDir, "overlay-1-product.json")); !os.IsNotExist(err) {
		t.Fatalf("unexpected product overlay: %v", err)
	}
	if strings.Contains(body, "Product file only") {
		t.Fatal("unexpected product line")
	}
}

func TestBaseOverlayNoProductOnlyOverlayWhenEntryDoesNotBuild(t *testing.T) {
	h := overlaySourceHarness(t, map[string]string{"internal/y/b_test.go": "package y\nfunc TestOne(t *T) {}"}, "internal/x/a.go\x00internal/x/a_test.go\x00internal/y/b.go\x00internal/y/b_test.go\x00", false,
		clitest.Reply{Exit: 1, Stderr: "internal/x/a_test.go:1:1: undefined"}, clitest.Reply{Exit: 1, Stderr: "undefined helper"}, clitest.Reply{})
	req, body, _ := overlayVetResult(t, h)
	// The second entry supplies a positive control while the first cannot build.
	if !strings.Contains(body, "  - Test `TestOne`:") {
		t.Fatal("missing built-entry test command")
	}
	if _, err := os.Stat(filepath.Join(req.TMPDir, "overlay-1-product.json")); !os.IsNotExist(err) {
		t.Fatalf("unexpected failed-entry product overlay: %v", err)
	}
	if strings.Contains(body, "Product file only") {
		t.Fatal("failed entry has product line")
	}
}

func overlaySample(body string) string {
	for _, line := range strings.Split(body, "\n") {
		if strings.HasPrefix(line, "Sample of a real `go vet`") {
			return line
		}
	}
	return ""
}
func requireOverlaySample(t *testing.T, body, line string) {
	t.Helper()
	want := "Sample of a real `go vet` failure from these overlays: `" + line + "`"
	if got := overlaySample(body); got != want {
		t.Fatalf("sample = %q, want %q", got, want)
	}
}
func TestBaseOverlayVetSample(t *testing.T) {
	for _, tc := range []struct {
		name    string
		harness func(t *testing.T) *harness
		want    string
	}{
		{"QuotesFirstFailureLine", func(t *testing.T) *harness {
			return overlaySourceHarness(t, nil, "internal/x/a.go\x00", false, clitest.Reply{Exit: 1, Stderr: "# pkg\ninternal/x/b.go:20:12: w.quoted undefined\nsecond error"})
		}, "internal/x/b.go:20:12: w.quoted undefined"},
		{"IsTheFirstFailureOfTheSection", func(t *testing.T) *harness {
			return overlaySourceHarness(t, nil, "internal/x/a.go\x00internal/x/b.go\x00", false, clitest.Reply{Exit: 1, Stderr: "internal/x/b.go:1:1: first"}, clitest.Reply{}, clitest.Reply{Exit: 1, Stderr: "later error"})
		}, "internal/x/b.go:1:1: first"},
		{"FromImporterFailure", func(t *testing.T) *harness {
			return importerHarness(t, "internal/x/a.go\x00", importerJSON("internal/x", "")+importerJSON("internal/y", "Imports", "m/internal/x"), 0, clitest.Reply{}, clitest.Reply{Exit: 1, Stderr: "# importer\ninternal/y/b.go:1:1: importer error"})
		}, "internal/y/b.go:1:1: importer error"},
		{"IsOneSafeLine", func(t *testing.T) *harness {
			line := "error|`" + strings.Repeat("界", 293)
			return overlaySourceHarness(t, nil, "internal/x/a.go\x00", false, clitest.Reply{Exit: 1, Stderr: "# pkg\n\n" + line + "\nsecond"})
		}, "error/'" + strings.Repeat("界", 193)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, body, _ := overlayVetResult(t, tc.harness(t))
			requireOverlaySample(t, body, tc.want)
		})
	}
}
func TestBaseOverlayNoVetSampleWhenNoVetFails(t *testing.T) { checkNoOverlaySample(t, clitest.Reply{}) }
func TestBaseOverlayVetSampleSkipsExitCodeFallback(t *testing.T) {
	checkNoOverlaySample(t, clitest.Reply{Exit: 1})
}
func checkNoOverlaySample(t *testing.T, reply clitest.Reply) {
	t.Helper()
	h := overlaySourceHarness(t, map[string]string{"internal/x/a_test.go": "package x\nfunc TestOne(t *T) {}"}, "internal/x/a.go\x00internal/x/a_test.go\x00internal/y/b.go\x00", false, clitest.Reply{}, reply)
	req, body, _ := overlayVetResult(t, h)
	if !strings.Contains(body, wantOverlayTestLine(h, req, "TestOne", 1)) {
		t.Fatal("missing test command")
	}
	if got := overlaySample(body); got != "" {
		t.Fatalf("unexpected sample: %s", got)
	}
}

// The os.ReadFile marks of S715: a test that reads the reverted file from disk
// is unaffected by an overlay, which replaces a file for the compiler only.
const (
	overlayDiskReadLineNote  = "Unaffected by overlays: it reads this file from disk with os.ReadFile, so the overlay does not change what it sees."
	overlayDiskReadEntryNote = "A test reads this file from disk with os.ReadFile and is unaffected by the overlay, so this entry does not say the package passes in full."
	overlayDiskReadIntro     = "When a test reads the reverted file from disk with `os.ReadFile`, it is unaffected by the overlay, and the entry does not say the package passes in full."
	overlayDiskReadAnchor    = "A test this slice added for that file should fail with the file reverted. "
)

// overlayDiskReadHarness keeps the changed test sources on disk and routes go
// list (no importers), go vet and go test in call order. A product file the
// base lacks is internal/x/a.go when newProduct is set.
func overlayDiskReadHarness(t *testing.T, files map[string]string, changed string, newProduct bool, listed string, vets, tests []clitest.Reply) *harness {
	t.Helper()
	if listed == "" {
		listed = importerJSON("internal/x", "")
	}
	return ucsReviewerHarness(t, files, changed, func(W string) []clitest.Route {
		routes := []clitest.Route{
			{Tool: "go", Args: []string{"-C", W, "list", "-e", "-json", "./..."}, Stdout: listed},
			{Tool: "go", Args: []string{"-C", W, "vet"}, Prefix: true, Seq: vets},
			{Tool: "go", Args: []string{"-C", W, "test"}, Prefix: true, Seq: tests},
		}
		for _, p := range strings.Split(strings.TrimSuffix(changed, "\x00"), "\x00") {
			if newProduct && p == "internal/x/a.go" {
				routes = append(routes, baseOverlayNotInBase(W, p))
			} else {
				routes = append(routes, baseOverlayShow(W, p, "package x\n"))
			}
		}
		return routes
	})
}

const overlayDiskReadChanged = "internal/x/a.go\x00internal/x/a_test.go\x00"

func overlayDiskReadHead(h *harness, req Request, file string, n int) string {
	return "- `" + file + "`: `" + baseOverlayCommand(h.W, req.TMPDir, n, "internal/x") + "`"
}

func TestBaseOverlayMarksATestThatReadsItsSourceWithOsReadFile(t *testing.T) {
	t.Parallel()
	t.Run("marked", func(t *testing.T) {
		source := "package x\n" +
			"func TestReadsA(t *T) { _, _ = os.ReadFile(\"a.go\") }\n" +
			"func TestReadsDotA(t *T) { _, _ = os.ReadFile(\"./a.go\") }\n" +
			"func TestReadsRaw(t *T) { _, _ = os.ReadFile(`a.go`) }\n" +
			"func TestNested(t *T) {\n\tt.Run(\"s\", func(t *T) {\n\t\t_, _ = os.ReadFile(\"a.go\")\n\t})\n}\n" +
			"func TestPlain(t *T) {}\n"
		h := overlayDiskReadHarness(t, map[string]string{"internal/x/a_test.go": source}, overlayDiskReadChanged, false, "", []clitest.Reply{{}}, []clitest.Reply{{}})
		req, body, entries := overlayVetResult(t, h)
		wantLines := []string{
			wantOverlayTestLine(h, req, "TestReadsA", 1) + ". " + overlayDiskReadLineNote,
			wantOverlayTestLine(h, req, "TestReadsDotA", 1) + ". " + overlayDiskReadLineNote,
			wantOverlayTestLine(h, req, "TestReadsRaw", 1) + ". " + overlayDiskReadLineNote,
			wantOverlayTestLine(h, req, "TestNested", 1) + ". " + overlayDiskReadLineNote,
			wantOverlayTestLine(h, req, "TestPlain", 1),
		}
		if got := overlayTestLines(body); !reflect.DeepEqual(got, wantLines) {
			t.Errorf("test lines = %q, want %q", got, wantLines)
		}
		if want := []string{overlayDiskReadHead(h, req, "internal/x/a.go", 1) + ". " + overlayDiskReadEntryNote}; !reflect.DeepEqual(entries, want) {
			t.Errorf("entries = %q, want %q", entries, want)
		}
		if strings.Contains(body, overlayPassWant) {
			t.Errorf("the body says the package passes in full: %s", body)
		}
		if !strings.Contains(body, overlayDiskReadAnchor+overlayDiskReadIntro+" An entry marked") {
			t.Errorf("the intro lacks the disk-read sentence: %s", body)
		}
		if calls := baseOverlayReviewerCalls(h, "-C", h.W, "test"); len(calls) != 1 {
			t.Errorf("go test calls = %v, want one", calls)
		}
	})
	for _, tc := range []struct{ name, body, changed string }{
		{"another file", "_, _ = os.ReadFile(\"b.go\")", overlayDiskReadChanged},
		{"a path with a directory", "_, _ = os.ReadFile(\"x/a.go\")", overlayDiskReadChanged},
		{"through a helper", "readSource()", overlayDiskReadChanged},
		{"a non-literal", "name := \"a.go\"\n\t_, _ = os.ReadFile(name)", overlayDiskReadChanged},
		{"a concatenation", "_, _ = os.ReadFile(\"a\" + \".go\")", overlayDiskReadChanged},
		{"two arguments", "_, _ = os.ReadFile(\"a.go\", 1)", overlayDiskReadChanged},
		{"another package", "_, _ = ioutil.ReadFile(\"a.go\")", overlayDiskReadChanged},
		{"another os function", "_, _ = os.ReadDir(\"a.go\")", overlayDiskReadChanged},
		{"a method", "_, _ = r.ReadFile(\"a.go\")", overlayDiskReadChanged},
		{"a comment", "// os.ReadFile(\"a.go\")\n\t/* os.ReadFile(\"a.go\") */", overlayDiskReadChanged},
	} {
		t.Run("unmarked: "+tc.name, func(t *testing.T) {
			source := "package x\nfunc TestReads(t *T) {\n\t" + tc.body + "\n}\nfunc readSource() { _, _ = os.ReadFile(\"a.go\") }\n"
			h := overlayDiskReadHarness(t, map[string]string{"internal/x/a_test.go": source}, tc.changed, false, "", []clitest.Reply{{}}, []clitest.Reply{{}})
			req, body, entries := overlayVetResult(t, h)
			if got, want := overlayTestLines(body), []string{wantOverlayTestLine(h, req, "TestReads", 1)}; !reflect.DeepEqual(got, want) {
				t.Errorf("test lines = %q, want %q", got, want)
			}
			if want := []string{overlayDiskReadHead(h, req, "internal/x/a.go", 1) + ". " + overlayPassWant}; !reflect.DeepEqual(entries, want) {
				t.Errorf("entries = %q, want %q", entries, want)
			}
			if strings.Contains(body, overlayDiskReadEntryNote) || strings.Contains(body, overlayDiskReadIntro) {
				t.Errorf("an unmarked test added a disk-read sentence: %s", body)
			}
		})
	}
	t.Run("a test function without a body", func(t *testing.T) {
		source := "package x\nfunc TestNoBody(t *T)\nfunc TestReadsA(t *T) { _, _ = os.ReadFile(\"a.go\") }\n"
		h := overlayDiskReadHarness(t, map[string]string{"internal/x/a_test.go": source}, overlayDiskReadChanged, false, "", []clitest.Reply{{}}, []clitest.Reply{{}})
		req, body, _ := overlayVetResult(t, h)
		wantLines := []string{wantOverlayTestLine(h, req, "TestNoBody", 1), wantOverlayTestLine(h, req, "TestReadsA", 1) + ". " + overlayDiskReadLineNote}
		if got := overlayTestLines(body); !reflect.DeepEqual(got, wantLines) {
			t.Errorf("test lines = %q, want %q", got, wantLines)
		}
	})
	t.Run("a test file of another directory", func(t *testing.T) {
		files := map[string]string{"internal/y/b_test.go": "package y\nfunc TestElsewhere(t *T) { _, _ = os.ReadFile(\"a.go\") }\n"}
		h := overlayDiskReadHarness(t, files, "internal/x/a.go\x00internal/y/b_test.go\x00", false, "", []clitest.Reply{{}}, []clitest.Reply{{}})
		req, body, entries := overlayVetResult(t, h)
		if want := []string{overlayDiskReadHead(h, req, "internal/x/a.go", 1) + ". " + overlayPassWant}; !reflect.DeepEqual(entries, want) {
			t.Errorf("entries = %q, want %q", entries, want)
		}
		if strings.Contains(body, overlayDiskReadEntryNote) || strings.Contains(body, overlayDiskReadIntro) || len(overlayTestLines(body)) != 0 {
			t.Errorf("a test file of another directory counted: %s", body)
		}
	})
	t.Run("go test exits non-zero", func(t *testing.T) {
		source := "package x\nfunc TestReadsA(t *T) { _, _ = os.ReadFile(\"a.go\") }\nfunc TestPlain(t *T) {}\n"
		h := overlayDiskReadHarness(t, map[string]string{"internal/x/a_test.go": source}, overlayDiskReadChanged, false, "", []clitest.Reply{{}}, []clitest.Reply{{Exit: 1}})
		req, body, entries := overlayVetResult(t, h)
		wantLines := []string{wantOverlayTestLine(h, req, "TestReadsA", 1) + ". " + overlayDiskReadLineNote, wantOverlayTestLine(h, req, "TestPlain", 1)}
		if got := overlayTestLines(body); !reflect.DeepEqual(got, wantLines) {
			t.Errorf("test lines = %q, want %q", got, wantLines)
		}
		if want := []string{overlayDiskReadHead(h, req, "internal/x/a.go", 1)}; !reflect.DeepEqual(entries, want) {
			t.Errorf("entries = %q, want %q", entries, want)
		}
		if strings.Contains(body, overlayPassWant) || strings.Contains(body, overlayDiskReadEntryNote) {
			t.Errorf("a failed run added a sentence about passing: %s", body)
		}
	})
	t.Run("the reverted file is new", func(t *testing.T) {
		source := "package x\nfunc TestReadsA(t *T) { _, _ = os.ReadFile(\"a.go\") }\n"
		h := overlayDiskReadHarness(t, map[string]string{"internal/x/a_test.go": source}, overlayDiskReadChanged, true, "", []clitest.Reply{{}}, []clitest.Reply{{}})
		req, body, entries := overlayVetResult(t, h)
		want := "- `internal/x/a.go` (new in this slice; the overlay hides it): `" + baseOverlayCommand(h.W, req.TMPDir, 1, "internal/x") + "`. " + overlayDiskReadEntryNote
		if !reflect.DeepEqual(entries, []string{want}) {
			t.Errorf("entries = %q, want %q", entries, want)
		}
		if got, wantLine := overlayTestLines(body), []string{wantOverlayTestLine(h, req, "TestReadsA", 1) + ". " + overlayDiskReadLineNote}; !reflect.DeepEqual(got, wantLine) {
			t.Errorf("test lines = %q, want %q", got, wantLine)
		}
	})
}

func TestBaseOverlayDiskReadNoteComesBeforeTheGuardNote(t *testing.T) {
	source := "package x\n" + overlayGuardMarker + "func TestGuardRead(t *T) { _, _ = os.ReadFile(\"a.go\") }\n" + overlayGuardMarker + "func TestGuardOnly(t *T) {}\n"
	h := overlayDiskReadHarness(t, map[string]string{"internal/x/a_test.go": source}, overlayDiskReadChanged, false, "", []clitest.Reply{{}}, []clitest.Reply{{}})
	req, body, _ := overlayVetResult(t, h)
	want := []string{
		wantOverlayTestLine(h, req, "TestGuardRead", 1) + ". " + overlayDiskReadLineNote + " " + overlayGuardNote,
		wantOverlayTestLine(h, req, "TestGuardOnly", 1) + ". " + overlayGuardNote,
	}
	if got := overlayTestLines(body); !reflect.DeepEqual(got, want) {
		t.Errorf("test lines = %q, want %q", got, want)
	}
	if !strings.Contains(body, overlayDiskReadAnchor+overlayGuardIntro+" "+overlayDiskReadIntro+" An entry marked") {
		t.Errorf("the intro does not hold the guard sentence then the disk-read sentence: %s", body)
	}
}

func TestBaseOverlayDiskReadIsPerFile(t *testing.T) {
	source := "package x\nfunc TestReadsA(t *T) { _, _ = os.ReadFile(\"a.go\") }\n"
	changed := "internal/x/a.go\x00internal/x/a_test.go\x00internal/x/b.go\x00"
	h := overlayDiskReadHarness(t, map[string]string{"internal/x/a_test.go": source}, changed, false, "", []clitest.Reply{{}}, []clitest.Reply{{}})
	req, body, entries := overlayVetResult(t, h)
	wantEntries := []string{
		overlayDiskReadHead(h, req, "internal/x/a.go", 1) + ". " + overlayDiskReadEntryNote,
		overlayDiskReadHead(h, req, "internal/x/b.go", 2) + ". " + overlayPassWant,
	}
	if !reflect.DeepEqual(entries, wantEntries) {
		t.Errorf("entries = %q, want %q", entries, wantEntries)
	}
	wantLines := []string{
		wantOverlayTestLine(h, req, "TestReadsA", 1) + ". " + overlayDiskReadLineNote,
		wantOverlayTestLine(h, req, "TestReadsA", 2),
	}
	if got := overlayTestLines(body); !reflect.DeepEqual(got, wantLines) {
		t.Errorf("test lines = %q, want %q", got, wantLines)
	}
	if calls := baseOverlayReviewerCalls(h, "-C", h.W, "test"); len(calls) != 2 {
		t.Errorf("go test calls = %v, want two", calls)
	}
}

func TestBaseOverlayDiskReadPastTheCapDropsThePassNote(t *testing.T) {
	source := "package x\n"
	for i := range 20 {
		source += fmt.Sprintf("func Test%02d(t *T) {}\n", i)
	}
	source += "func Test20(t *T) { _, _ = os.ReadFile(\"a.go\") }\n"
	h := overlayDiskReadHarness(t, map[string]string{"internal/x/a_test.go": source}, overlayDiskReadChanged, false, "", []clitest.Reply{{}}, []clitest.Reply{{}})
	req, body, entries := overlayVetResult(t, h)
	var wantLines []string
	for i := range 20 {
		wantLines = append(wantLines, wantOverlayTestLine(h, req, fmt.Sprintf("Test%02d", i), 1))
	}
	if got := overlayTestLines(body); !reflect.DeepEqual(got, wantLines) {
		t.Errorf("test lines = %q, want %q", got, wantLines)
	}
	if strings.Contains(body, overlayDiskReadLineNote) || strings.Contains(body, "Test20") {
		t.Errorf("a test left out by the cap is listed or marked: %s", body)
	}
	if want := []string{overlayDiskReadHead(h, req, "internal/x/a.go", 1) + ". " + overlayDiskReadEntryNote}; !reflect.DeepEqual(entries, want) {
		t.Errorf("entries = %q, want %q", entries, want)
	}
	if !strings.Contains(body, "1 more test lines were left out (ork lists at most 20).") {
		t.Errorf("missing the left-out count: %s", body)
	}
	if !strings.Contains(body, overlayDiskReadAnchor+overlayDiskReadIntro+" An entry marked") {
		t.Errorf("the intro lacks the disk-read sentence: %s", body)
	}
}

func TestBaseOverlayDiskReadOmitsImporterPassSentences(t *testing.T) {
	source := "package x\nfunc TestReadsA(t *T) { _, _ = os.ReadFile(\"a.go\") }\n"
	listed := importerJSON("internal/x", "") + importerJSON("internal/cli", "Imports", "m/internal/x") + importerJSON("internal/tui", "Imports", "m/internal/x")
	vets := []clitest.Reply{{}, {Exit: 1, Stderr: "undefined helper"}, {}}
	h := overlayDiskReadHarness(t, map[string]string{"internal/x/a_test.go": source}, overlayDiskReadChanged, false, listed, vets, []clitest.Reply{{}})
	req, body, entries := overlayVetResult(t, h)
	if want := []string{overlayDiskReadHead(h, req, "internal/x/a.go", 1) + ". " + overlayDiskReadEntryNote}; !reflect.DeepEqual(entries, want) {
		t.Errorf("entries = %q, want %q", entries, want)
	}
	for _, text := range []string{overlayPassWant, overlayPointerWant, "does not build with this file reverted"} {
		if strings.Contains(body, text) {
			t.Errorf("the body holds %q: %s", text, body)
		}
	}
	wantImporters := []string{"- Importer `./internal/cli` of `internal/x/a.go`: does not build: undefined helper.", importerLine(h.W, req.TMPDir, "internal/x/a.go", 1, "internal/tui")}
	if got := importerLines(body); !reflect.DeepEqual(got, wantImporters) {
		t.Errorf("importer lines = %q, want %q", got, wantImporters)
	}
}

// S1270, adj 978: the Fast fake-process block.
const fastFakeIntroWant = "Fast tests that launch a fake process: ork ran each test below with go test -v on the worktree. It passed in under 5 ms although it starts a fake subprocess, which can mean the assertions never reached the fake. Read the test and confirm it checks the fake's output or its exit, then rerun the command if in doubt."

const fastFakeHelperSource = "package x\n\nimport \"os\"\n\nfunc TestFake(t *testing.T) { writeFake(t) }\n\nfunc writeFake(t *testing.T) { os.WriteFile(\"f\", []byte(\"#!/bin/sh\\nexit 0\\n\"), 0o700) }\n"

// fastFakeHarness keeps a_test.go on disk beside a changed a.go and answers
// go test -v with vReply; the other go calls exit 0.
func fastFakeHarness(t *testing.T, testSource string, vReply clitest.Reply) *harness {
	t.Helper()
	return ucsReviewerHarness(t, map[string]string{"internal/x/a.go": "package x\n", "internal/x/a_test.go": testSource}, "internal/x/a.go\x00internal/x/a_test.go\x00", func(W string) []clitest.Route {
		return []clitest.Route{
			{Tool: "go", Args: []string{"-C", W, "vet"}, Prefix: true, Seq: []clitest.Reply{{}}},
			{Tool: "go", Args: []string{"-C", W, "test", "-v"}, Prefix: true, Seq: []clitest.Reply{vReply}},
			{Tool: "go", Args: []string{"-C", W, "test"}, Prefix: true},
			baseOverlayShow(W, "internal/x/a.go", "package x\n"),
			baseOverlayShow(W, "internal/x/a_test.go", "package x\n"),
		}
	})
}

func fastFakeLines(body string) []string {
	var lines []string
	for _, line := range strings.Split(body, "\n") {
		if strings.Contains(line, " while it launches a fake process (") {
			lines = append(lines, line)
		}
	}
	return lines
}

func fastFakeVCalls(h *harness) [][]string {
	return baseOverlayReviewerCalls(h, "-C", h.W, "test", "-v")
}

func TestBaseOverlayFlagsAFastTestThatLaunchesAFake(t *testing.T) {
	h := fastFakeHarness(t, fastFakeHelperSource, clitest.Reply{Stdout: "=== RUN   TestFake\n--- PASS: TestFake (0.00s)\nPASS\n"})
	_, body, _ := overlayVetResult(t, h)
	want := "- `TestFake` (`internal/x/a_test.go`): `--- PASS: TestFake (0.00s)` while it launches a fake process (`#!/` in helper `writeFake`). Rerun: `go -C " + ShellWord(h.W) + " test -v -count=1 -run '^TestFake$' ./internal/x`"
	if !strings.Contains(body, "\n\n"+fastFakeIntroWant+"\n\n"+want+"\n") {
		t.Errorf("body lacks the intro and the line %q:\n%s", want, body)
	}
	wantCall := []string{"-C", h.W, "test", "-v", "-count=1", "-run", "^TestFake$", "./internal/x"}
	if got := fastFakeVCalls(h); !reflect.DeepEqual(got, [][]string{wantCall}) {
		t.Errorf("go test -v calls = %v, want %v", got, [][]string{wantCall})
	}
}

// TestBaseOverlayFastFakeLineNamesAMarkerInTheTestBody covers the marker with no helper (Implement step 3).
func TestBaseOverlayFastFakeLineNamesAMarkerInTheTestBody(t *testing.T) {
	source := "package x\n\nimport \"os/exec\"\n\nfunc TestFake(t *testing.T) { exec.Command(\"sh\") }\n"
	h := fastFakeHarness(t, source, clitest.Reply{Stdout: "--- PASS: TestFake (0.00s)\n"})
	_, body, _ := overlayVetResult(t, h)
	want := "- `TestFake` (`internal/x/a_test.go`): `--- PASS: TestFake (0.00s)` while it launches a fake process (`exec.Command`). Rerun: "
	if got := fastFakeLines(body); len(got) != 1 || !strings.HasPrefix(got[0], want) {
		t.Errorf("fast fake lines = %q, want one starting %q", got, want)
	}
}

// fastFakeSevenSource has seven added tests that each launch a fake, and
// fastFakeSevenReply a -v reply that holds a fast PASS line for each of them.
func fastFakeSevenSource() (source, reply string) {
	source = "package x\n\nimport \"os/exec\"\n\n"
	for i := 1; i <= 7; i++ {
		source += fmt.Sprintf("func TestFake%d(t *testing.T) { exec.Command(\"sh\") }\n\n", i)
		reply += fmt.Sprintf("--- PASS: TestFake%d (0.00s)\n", i)
	}
	return source, reply
}

// fastFakeTimedOutSection runs the section with a go whose -v run never ends,
// under a two-second deadline, and returns the section and the context.
func fastFakeTimedOutSection(t *testing.T) (*BriefSection, context.Context) {
	t.Helper()
	h := fastFakeHarness(t, fastFakeHelperSource, clitest.Reply{})
	bin := filepath.Join(t.TempDir(), "go")
	script := "#!/bin/sh\ncase \"$*\" in *\" -v \"*) while :; do :; done;; esac\nexit 0\n"
	if err := os.WriteFile(bin, []byte(script), 0700); err != nil {
		t.Fatal(err)
	}
	h.deps.GoBin = bin
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	t.Cleanup(cancel)
	e := &Engine{d: h.deps, proj: h.proj}
	return e.baseOverlaySection(ctx, runrec.Record{Worktree: h.W}, t.TempDir(), branchChangeResult{MergeBase: "base", Paths: []string{"internal/x/a.go", "internal/x/a_test.go"}}, "", nil), ctx
}

// TestBaseOverlayNoFastFakeLine is a guard: nothing is flagged. A slower pass,
// a skip and a failure each run the test once and add nothing; a -v run that
// ends only at the deadline adds no fast fake block either. The cases fold in
// FastFakeQuietRunsStillRun (slower pass, skip, exit 1 with an exact call
// count) and FastFakeTimeoutAddsNothing (the deadline check).
// ork:passes-on-base
func TestBaseOverlayNoFastFakeLine(t *testing.T) {
	t.Parallel()
	fast := clitest.Reply{Stdout: "--- PASS: TestFake (0.00s)\n"}
	cases := []struct {
		name, source string
		reply        clitest.Reply
		calls        int
	}{
		{"launches nothing", "package x\n\nfunc TestFake(t *testing.T) {}\n", fast, 0},
		{"slower pass", fastFakeHelperSource, clitest.Reply{Stdout: "--- PASS: TestFake (0.02s)\n"}, 1},
		{"skip", fastFakeHelperSource, clitest.Reply{Stdout: "--- SKIP: TestFake (0.00s)\n"}, 1},
		{"exit 1", fastFakeHelperSource, clitest.Reply{Stdout: "--- PASS: TestFake (0.00s)\n", Exit: 1}, 1},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			h := fastFakeHarness(t, tc.source, tc.reply)
			_, body, _ := overlayVetResult(t, h)
			if got := fastFakeLines(body); len(got) != 0 || strings.Contains(body, "Fast tests that launch a fake process") {
				t.Errorf("unexpected fast fake block: %q\n%s", got, body)
			}
			if got := fastFakeVCalls(h); len(got) != tc.calls {
				t.Errorf("go test -v calls = %v, want %d", got, tc.calls)
			}
		})
	}
	t.Run("timeout", func(t *testing.T) {
		section, ctx := fastFakeTimedOutSection(t)
		if ctx.Err() != context.DeadlineExceeded {
			t.Error("the -v run did not reach its deadline")
		}
		if section == nil || strings.Contains(section.Body, "launches a fake process") {
			t.Errorf("section after a timed-out run = %v", section)
		}
	})
}

// TestBaseOverlayFastFakeRunsEachCandidateOnceUpToFive covers the cap and the
// rerun of every candidate that stays quiet (Implement step 2).
func TestBaseOverlayFastFakeRunsEachCandidateOnceUpToFive(t *testing.T) {
	source, reply := fastFakeSevenSource()
	h := fastFakeHarness(t, source, clitest.Reply{Stdout: reply})
	_, body, _ := overlayVetResult(t, h)
	var names []string
	for _, call := range fastFakeVCalls(h) {
		names = append(names, call[6])
	}
	if want := []string{"^TestFake1$", "^TestFake2$", "^TestFake3$", "^TestFake4$", "^TestFake5$"}; !reflect.DeepEqual(names, want) {
		t.Errorf("go test -v runs = %q, want %q", names, want)
	}
	if got := fastFakeLines(body); len(got) != 5 {
		t.Errorf("fast fake lines = %q, want 5", got)
	}
}
