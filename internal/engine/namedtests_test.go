// SPDX-License-Identifier: GPL-3.0-or-later

package engine

import (
	"context"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/squalor-xyz/ork/internal/clitest"
	"github.com/squalor-xyz/ork/internal/runrec"
)

// S1561 (*proposed*): the names a slice's Failing tests section gives.
func TestFailingTestNames(t *testing.T) {
	body := "- `TestA` (`x_test.go`, new): ...\n" +
		"- `TestB/sub case` ...\n" +
		"- `internal/cli/render_test.go`, `TestRenderCLIViews`, subtest `auto-status`\n" +
		"- `helperFn` and `TestA` again"
	got := failingTestNames(sectionsSliceJSON(t, "S1", [2]string{"Failing tests", body}))
	if want := []string{"TestA", "TestB", "TestRenderCLIViews"}; !reflect.DeepEqual(got, want) {
		t.Errorf("failingTestNames = %v, want %v", got, want)
	}
	if got := failingTestNames(sectionsSliceJSON(t, "S1", [2]string{"Files", "- `TestA`"})); got != nil {
		t.Errorf("a slice with no Failing tests section: %v, want nil", got)
	}
	if got := failingTestNames("not json"); got != nil {
		t.Errorf("unreadable slice: %v, want nil", got)
	}
	for _, tc := range []struct {
		body string
		want []string
	}{
		{"- `TestOld` (example)", nil},
		{"- `TestOld/sub case` (example)", nil},
		{"- `TestOld` (example), then `TestNew` on the same line", []string{"TestNew"}},
		{"- `TestOld` (example)\n- `TestOld`", []string{"TestOld"}},
		{"- `TestOld` (`x_test.go`)", []string{"TestOld"}},
		{"- `TestOld` (for example, the stale one)", []string{"TestOld"}},
	} {
		if got := failingTestNames(sectionsSliceJSON(t, "S1", [2]string{"Failing tests", tc.body})); !reflect.DeepEqual(got, tc.want) {
			t.Errorf("failingTestNames(%q) = %v, want %v", tc.body, got, tc.want)
		}
	}
}

// S1687: the Checks failed block of a fix round is read from the checks log, but
// the missing-test lines in it are checked against the slice's current Failing
// tests, so a name the spec dropped after the check ran is not sent again.
func TestChecksFailedDropsNamedTestLinesTheSpecNoLongerNames(t *testing.T) {
	const gone = "Failing tests names TestGone, which no _test.go file in the worktree declares."
	const still = "Failing tests names TestStill, which no _test.go file in the worktree declares."
	const dropped = "ork dropped 1 line the slice's Failing tests no longer names."
	const logBody = "$ go test ./...\nFAIL other output\n\n" + gone + "\n\n" + still + "\n"
	for _, tc := range []struct {
		name        string
		route       func(W string) clitest.Route
		wantGone    bool
		wantStill   bool
		wantDropped bool
	}{
		{"spec names only TestStill", func(W string) clitest.Route {
			return clitest.Route{Tool: "slicer", Args: []string{"show", item, "--json", "--lean", "--root", W},
				Stdout: sectionsSliceJSON(t, item, [2]string{"Failing tests", "- `TestStill`: fails."})}
		}, false, true, true},
		{"spec names both", func(W string) clitest.Route {
			return clitest.Route{Tool: "slicer", Args: []string{"show", item, "--json", "--lean", "--root", W},
				Stdout: sectionsSliceJSON(t, item, [2]string{"Failing tests", "- `TestStill`\n- `TestGone`"})}
		}, true, true, false},
		{"the slice cannot be read", func(W string) clitest.Route {
			return clitest.Route{Tool: "slicer", Args: []string{"show", item, "--json", "--lean", "--root", W},
				Stderr: "slicer: boom", Exit: 1}
		}, true, true, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := newHarness(t, func(o *harnessOpts) {
				o.routesFor = func(P, W string) []clitest.Route { return []clitest.Route{tc.route(W)} }
			})
			e := h.start()
			rec := e.Snapshot()
			writeFile(t, filepath.Join(h.store.RunDir(rec.ID), "checks-1.log"), logBody)
			body := e.feedbackSection(context.Background(), &runrec.Feedback{Kind: "checks", File: "checks-1.log"}).Body
			if got := strings.Contains(body, "TestGone"); got != tc.wantGone {
				t.Errorf("TestGone in the section = %v, want %v:\n%s", got, tc.wantGone, body)
			}
			if got := strings.Contains(body, still); got != tc.wantStill {
				t.Errorf("the TestStill line in the section = %v, want %v:\n%s", got, tc.wantStill, body)
			}
			if got := strings.Contains(body, dropped); got != tc.wantDropped {
				t.Errorf("the dropped sentence in the section = %v, want %v:\n%s", got, tc.wantDropped, body)
			}
			if !strings.Contains(body, "FAIL other output") {
				t.Errorf("other check output was lost:\n%s", body)
			}
		})
	}
}

// S1561 (*proposed*): a name is missing when no _test.go file of a Go worktree
// declares it; vendor, testdata, .git and .worktrees are not searched.
func TestMissingNamedTests(t *testing.T) {
	W := t.TempDir()
	writeFile(t, filepath.Join(W, "go.mod"), "module x\n\ngo 1.27\n")
	writeFile(t, filepath.Join(W, "a", "a_test.go"), "package a\n\nfunc TestA(t *testing.T) {}\n")
	writeFile(t, filepath.Join(W, "vendor", "v", "v_test.go"), "package v\n\nfunc TestV(t *testing.T) {}\n")
	writeFile(t, filepath.Join(W, "a", "testdata", "d_test.go"), "package d\n\nfunc TestD(t *testing.T) {}\n")
	writeFile(t, filepath.Join(W, ".git", "g_test.go"), "package g\n\nfunc TestG(t *testing.T) {}\n")
	writeFile(t, filepath.Join(W, ".worktrees", "w", "w_test.go"), "package w\n\nfunc TestW(t *testing.T) {}\n")
	writeFile(t, filepath.Join(W, "a", "notest.go"), "package a\n\nfunc TestN(t *testing.T) {}\n")
	got := missingNamedTests(W, []string{"TestA", "TestB", "TestV", "TestD", "TestG", "TestW", "TestN"})
	if want := []string{"TestB", "TestV", "TestD", "TestG", "TestW", "TestN"}; !reflect.DeepEqual(got, want) {
		t.Errorf("missingNamedTests = %v, want %v", got, want)
	}
	if got := missingNamedTests(W, nil); got != nil {
		t.Errorf("no names: %v, want nil", got)
	}
	N := t.TempDir()
	writeFile(t, filepath.Join(N, "a_test.go"), "package a\n")
	if got := missingNamedTests(N, []string{"TestA", "TestB"}); got != nil {
		t.Errorf("no go.mod: %v, want nil", got)
	}
}
