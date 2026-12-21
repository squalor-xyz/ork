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

func TestCheckLineDeletionsReadsAnchoredDeleteEntries(t *testing.T) {
	for _, tc := range []struct {
		name, body string
		want       []lineDeletion
	}{
		{"plain path", "- Mutation check: with internal/daemon/runner.go:86-88 deleted, go test fails",
			[]lineDeletion{{"internal/daemon/runner.go", []lineRange{{86, 88}}}}},
		{"backticks", "- With `internal/x/a.go:5-7` deleted, the tests go red",
			[]lineDeletion{{"internal/x/a.go", []lineRange{{5, 7}}}}},
		{"single line", "- Delete internal/x/a.go:9 and run the tests",
			[]lineDeletion{{"internal/x/a.go", []lineRange{{9, 9}}}}},
		{"leading dot slash", "- With `./internal/x/a.go:3` deleted, the tests go red",
			[]lineDeletion{{"internal/x/a.go", []lineRange{{3, 3}}}}},
		{"continuation line", "- Mutation check: run the tests with\n  internal/x/a.go:2-3 deleted\n- Other entry",
			[]lineDeletion{{"internal/x/a.go", []lineRange{{2, 3}}}}},
		{"same path and range twice", "- Delete internal/x/a.go:1-2, then delete internal/x/a.go:1-2 again\n- Deleting `internal/x/a.go:1-2` shows it",
			[]lineDeletion{{"internal/x/a.go", []lineRange{{1, 2}}}}},
		{"same path other range", "- Delete internal/x/a.go:1-2 and internal/x/a.go:4",
			[]lineDeletion{{"internal/x/a.go", []lineRange{{1, 2}}}, {"internal/x/a.go", []lineRange{{4, 4}}}}},
		{"two ranges in order", "- Deletes internal/x/b.go:7 and internal/x/a.go:1-2",
			[]lineDeletion{{"internal/x/b.go", []lineRange{{7, 7}}}, {"internal/x/a.go", []lineRange{{1, 2}}}}},
		{"each delete word form", "- DELETING a.go:1\n- deletes b.go:2\n- Deleted c.go:3",
			[]lineDeletion{{"a.go", []lineRange{{1, 1}}}, {"b.go", []lineRange{{2, 2}}}, {"c.go", []lineRange{{3, 3}}}}},
		{"trailing punctuation", "- With (internal/x/a.go:5-6), deleted.",
			[]lineDeletion{{"internal/x/a.go", []lineRange{{5, 6}}}}},
		{"list of single lines", "- Delete internal/x/a.go:5,9",
			[]lineDeletion{{"internal/x/a.go", []lineRange{{5, 5}, {9, 9}}}}},
		{"list of ranges", "- Delete internal/x/a.go:5-6,9-10",
			[]lineDeletion{{"internal/x/a.go", []lineRange{{5, 6}, {9, 10}}}}},
		{"same list twice", "- Delete internal/x/a.go:5-6,9-10, then delete internal/x/a.go:5-6,9-10 again",
			[]lineDeletion{{"internal/x/a.go", []lineRange{{5, 6}, {9, 10}}}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := checkLineDeletions(tc.body); !reflect.DeepEqual(got, tc.want) {
				t.Errorf("checkLineDeletions = %+v, want %+v", got, tc.want)
			}
		})
	}
}

func TestCheckLineDeletionsIgnoresOtherEntries(t *testing.T) {
	for name, body := range map[string]string{
		"no delete word":         "- Mutation check: with internal/x/a.go:5-7 removed, go test fails",
		"delete as part of word": "- The undeleted internal/x/a.go:5-7 stays",
		"no anchor":              "- Delete internal/x/a.go and run go test",
		"test file":              "- Delete internal/x/a_test.go:5-7",
		"non-go file":            "- Delete docs/design.md:5-7",
		"absolute path":          "- Delete /home/u/internal/x/a.go:5-7",
		"parent path":            "- Delete ../x/a.go:5-7",
		"inner parent path":      "- Delete internal/../x/a.go:5-7",
		"from after to":          "- Delete internal/x/a.go:7-5",
		"from zero":              "- Delete internal/x/a.go:0-5",
		"single line zero":       "- Delete internal/x/a.go:0",
		"list out of order":      "- Delete internal/x/a.go:9,5",
		"list overlapping":       "- Delete internal/x/a.go:5-7,6",
		"list from after to":     "- Delete internal/x/a.go:5,9-7",
		"empty":                  "",
	} {
		t.Run(name, func(t *testing.T) {
			if got := checkLineDeletions(body); len(got) != 0 {
				t.Errorf("checkLineDeletions(%q) = %+v, want none", body, got)
			}
		})
	}
}

func TestCheckLineDeletionsStopsAtTheLimit(t *testing.T) {
	var body strings.Builder
	for i := 1; i <= baseOverlayLimit+5; i++ {
		fmt.Fprintf(&body, "- Delete internal/x/a.go:%d\n", i)
	}
	got := checkLineDeletions(body.String())
	if len(got) != baseOverlayLimit || got[len(got)-1].ranges[0].from != baseOverlayLimit {
		t.Errorf("deletions = %d, last %+v; want %d ending at line %d", len(got), got[len(got)-1], baseOverlayLimit, baseOverlayLimit)
	}
}

const mutationSix = "package x\n\nfunc A() {}\nfunc B() {}\nfunc C() {}\nfunc D() {}\n"

// mutationHarness makes a worktree holding files and routes the base read of
// each changed path. A vetExit other than 0 makes every go vet fail.
func mutationHarness(t *testing.T, files map[string]string, vetExit int, changed ...string) *harness {
	t.Helper()
	h := newHarness(t, func(o *harnessOpts) {
		o.routesFor = func(P, W string) []clitest.Route {
			var routes []clitest.Route
			if vetExit != 0 {
				routes = append(routes, clitest.Route{Tool: "go", Args: []string{"-C", W, "vet"}, Prefix: true, Exit: vetExit, Stderr: "internal/x/x.go:3:1: undefined: y\n"})
			}
			for _, p := range changed {
				routes = append(routes, baseOverlayShow(W, p, "package x\n"))
			}
			return routes
		}
	})
	ucsWrite(t, h, files)
	return h
}

// mutationSection calls baseOverlaySection directly and returns the temp
// directory it was given with the body.
func mutationSection(t *testing.T, h *harness, check string, changed ...string) (string, string) {
	t.Helper()
	e := &Engine{d: h.deps, proj: h.proj}
	tmp := t.TempDir()
	section := e.baseOverlaySection(context.Background(), runrec.Record{Worktree: h.W}, tmp, branchChangeResult{MergeBase: "base", Paths: changed}, check, nil)
	if section == nil {
		t.Fatal("no Base overlays section")
	}
	return tmp, section.Body
}

func mutationLines(body string) []string {
	var out []string
	for _, line := range strings.Split(body, "\n") {
		if strings.HasPrefix(line, "- Mutation: ") {
			out = append(out, line)
		}
	}
	return out
}

func mutationVetCalls(h *harness) int {
	n := 0
	for _, call := range h.fake.CallsTo("go") {
		if len(call.Args) > 2 && call.Args[2] == "vet" {
			n++
		}
	}
	return n
}

func TestBaseOverlayMutationNeedsTestOnlyChange(t *testing.T) {
	const check = "- Mutation check: with internal/x/x.go:3-4 deleted, go test fails"
	files := map[string]string{"internal/x/x.go": mutationSix}
	t.Run("product file changed", func(t *testing.T) {
		h := mutationHarness(t, files, 0, "internal/x/x.go", "internal/x/x_test.go")
		tmp, with := mutationSection(t, h, check, "internal/x/x.go", "internal/x/x_test.go")
		tmp2, without := mutationSection(t, h, "", "internal/x/x.go", "internal/x/x_test.go")
		if len(mutationLines(with)) != 0 || strings.ReplaceAll(with, tmp, "TMP") != strings.ReplaceAll(without, tmp2, "TMP") {
			t.Errorf("section changed with a product file in the change:\n%s\n--- without the Check:\n%s", with, without)
		}
		if _, err := os.Stat(filepath.Join(tmp, "overlay-mutation-1.json")); err == nil {
			t.Error("a mutation overlay was written")
		}
	})
	for name, body := range map[string]string{
		"no check body":        "",
		"no deletion in check": "- Run the tests with internal/x/x.go:3-4 changed",
	} {
		t.Run(name, func(t *testing.T) {
			h := mutationHarness(t, files, 0, "internal/x/x_test.go")
			tmp, got := mutationSection(t, h, body, "internal/x/x_test.go")
			if len(mutationLines(got)) != 0 {
				t.Errorf("body has a mutation entry: %s", got)
			}
			if !strings.Contains(got, overlayTestOnlyWant) {
				t.Errorf("test-only paragraph missing: %s", got)
			}
			if _, err := os.Stat(filepath.Join(tmp, "overlay-mutation-1.json")); err == nil {
				t.Error("a mutation overlay was written")
			}
		})
	}
}

func TestBaseOverlayMutationRangeOutsideFileSaysIncomplete(t *testing.T) {
	for _, tc := range []struct {
		name  string
		files map[string]string
		dir   bool
		link  bool
		check string
	}{
		{"range past the end", map[string]string{"internal/x/x.go": mutationSix}, false, false, "- Delete `internal/x/x.go:5-90`"},
		{"file missing", map[string]string{}, false, false, "- Delete `internal/x/x.go:3-4`"},
		{"file unreadable", map[string]string{}, true, false, "- Delete `internal/x/x.go:3-4`"},
		{"file is a symlink", map[string]string{"internal/x/real.go": mutationSix}, false, true, "- Delete `internal/x/x.go:3-4`"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := mutationHarness(t, tc.files, 0, "internal/x/x_test.go")
			if tc.dir {
				if err := os.MkdirAll(filepath.Join(h.W, "internal", "x", "x.go"), 0o755); err != nil {
					t.Fatal(err)
				}
			}
			if tc.link {
				if err := os.Symlink("real.go", filepath.Join(h.W, "internal", "x", "x.go")); err != nil {
					t.Fatal(err)
				}
			}
			tmp, body := mutationSection(t, h, tc.check, "internal/x/x_test.go")
			lines := mutationLines(body)
			if len(lines) != 1 || !strings.Contains(lines[0], "Check incomplete") || !strings.Contains(lines[0], "could not be built") || !strings.Contains(lines[0], "`internal/x/x.go:") {
				t.Errorf("mutation lines = %q", lines)
			}
			if strings.Contains(body, " test -overlay ") {
				t.Errorf("a go test command is offered: %s", body)
			}
			if n := mutationVetCalls(h); n != 0 {
				t.Errorf("vet ran %d times for a mutation that was not built", n)
			}
			for _, name := range []string{"overlay-mutation-1.json", "mutation"} {
				if _, err := os.Stat(filepath.Join(tmp, name)); err == nil {
					t.Errorf("%s was written", name)
				}
			}
		})
	}
}

func TestBaseOverlayMutationVetFailureOffersNoCommand(t *testing.T) {
	h := mutationHarness(t, map[string]string{"internal/x/x.go": mutationSix}, 2, "internal/x/x_test.go")
	_, body := mutationSection(t, h, "- Delete internal/x/x.go:3-4", "internal/x/x_test.go")
	lines := mutationLines(body)
	if len(lines) != 1 || !strings.Contains(lines[0], "`internal/x/x.go:3-4`") || !strings.Contains(lines[0], "does not build with those lines deleted") {
		t.Fatalf("mutation lines = %q", lines)
	}
	if strings.Contains(body, " test -overlay ") {
		t.Errorf("a go test command is offered: %s", body)
	}
	if n := mutationVetCalls(h); n != 1 {
		t.Errorf("vet calls = %d, want 1", n)
	}
}

// A Check mutation with two ranges gives one entry and one overlay whose copy
// lacks both ranges.
func TestMutationEntryDeletesEveryRange(t *testing.T) {
	const check = "- Delete internal/x/x.go:3,5"
	h := mutationHarness(t, map[string]string{"internal/x/x.go": mutationSix}, 0, "internal/x/x_test.go")
	tmp, body := mutationSection(t, h, check, "internal/x/x_test.go")
	lines := mutationLines(body)
	if len(lines) != 1 || !strings.Contains(lines[0], "`internal/x/x.go:3,5`") || strings.Count(lines[0], " test -overlay ") != 1 {
		t.Fatalf("mutation lines = %q, want one with label internal/x/x.go:3,5 and one go test -overlay command", lines)
	}
	copied, err := os.ReadFile(filepath.Join(tmp, "mutation", "1", "internal", "x", "x.go"))
	if err != nil {
		t.Fatal(err)
	}
	if want := "package x\n\nfunc B() {}\nfunc D() {}\n"; string(copied) != want {
		t.Errorf("mutation copy = %q, want %q", copied, want)
	}
}

// The reviewer and the gate each get the entry through the engine's own call
// sites, with the slice's Check section read by `slicer show`.
func TestReviewerAndGateBriefsCarryTheMutationOverlay(t *testing.T) {
	// The path is not in backticks: the engine runs a backticked Check entry as a command.
	const check = "- Mutation check: with internal/x/x.go:3-4 deleted, the new tests go red"
	h := ucsReviewerHarness(t, map[string]string{"internal/x/x.go": mutationSix}, "internal/x/x_test.go\x00", func(W string) []clitest.Route {
		return []clitest.Route{
			{Tool: "slicer", Args: []string{"show", item, "--json", "--lean", "--root", W}, Stdout: fmt.Sprintf(`{"id":"S04","title":"Engine","status":"started","slice":{"id":"S04","title":"Engine","sections":[{"heading":"Check","body":%q}]}}`, check)},
			baseOverlayShow(W, "internal/x/x_test.go", "package x\n")}
	})
	requireState(t, h.start(), runrec.StateAwaitingApproval)
	seen := map[string]bool{}
	for _, req := range h.runner.requests() {
		if req.Role != RoleReviewer && req.Role != RoleGate {
			continue
		}
		body, found := baseOverlayBody(req.Brief)
		lines := mutationLines(body)
		want := fmt.Sprintf("go -C %s test -overlay %s -count=1 ./internal/x", ShellWord(h.W), ShellWord(filepath.Join(req.TMPDir, "overlay-mutation-1.json")))
		if !found || len(lines) != 1 || !strings.Contains(lines[0], want) || !strings.Contains(lines[0], "`internal/x/x.go:3-4`") {
			t.Errorf("%s brief: Mutation lines = %q, want one with %q", req.Role, lines, want)
		}
		seen[string(req.Role)] = true
	}
	if !seen[string(RoleReviewer)] || !seen[string(RoleGate)] {
		t.Errorf("roles seen = %v, want reviewer and gate", seen)
	}
}
