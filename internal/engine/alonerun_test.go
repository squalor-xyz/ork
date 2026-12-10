// SPDX-License-Identifier: GPL-3.0-or-later

package engine

import (
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/squalor-xyz/ork/internal/clitest"
	"github.com/squalor-xyz/ork/internal/registry"
	"github.com/squalor-xyz/ork/internal/runrec"
)

// S701: when both full runs of a go test command fail on tests whose package
// the diff does not touch, those tests run once alone before a round is spent.

const aloneCommand = "go test -count=1 -run '^TestSecond$' github.com/x/y/broken"

// aloneHarness routes the branch read that tells which paths the slice changed.
func aloneHarness(t *testing.T, changed ...string) *harness {
	t.Helper()
	return newHarness(t, func(o *harnessOpts) {
		o.routesFor = func(P, W string) []clitest.Route {
			return []clitest.Route{
				{Tool: "git", Args: []string{"-C", W, "merge-base", "main", "HEAD"}, Stdout: "base\n"},
				diffRoute(W, "base", changed...),
				{Tool: "git", Args: []string{"-C", W, "ls-files", "--others", "--exclude-standard", "-z", "--full-name"}},
			}
		}
	})
}

// goListOutput is what `go list -test -deps -f '{{.Dir}}'` prints for dirs
// under the worktree, and a standard library directory.
func goListOutput(h *harness, rel ...string) CheckOutput {
	dirs := []string{"/usr/lib/go/src/fmt"}
	for _, r := range rel {
		dirs = append(dirs, filepath.Join(h.W, r))
	}
	return CheckOutput{OK: true, Output: strings.Join(dirs, "\n") + "\n"}
}

func TestTestsThatFailTwiceAndPassAloneDoNotSpendAFixRound(t *testing.T) {
	h := aloneHarness(t, "internal/other/x.go")
	h.checks.outputs = []CheckOutput{
		{Output: goFailOutput("TestSecond")}, {Output: goFailOutput("TestSecond")},
		goListOutput(h, "internal/broken"),
		{OK: true, Output: "ok  \tgithub.com/x/y/broken\t0.2s\n"},
	}
	rec := requireState(t, h.start(), runrec.StateAwaitingApproval)
	if got, want := h.runner.roles(), []string{"implementer-1", "reviewer-1", "gate-1"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("role rounds %v, want %v", got, want)
	}
	if len(h.checks.calls) != 4 {
		t.Fatalf("calls: %v", h.checks.calls)
	}
	project := h.W + "|go test ./..."
	if c := h.checks.calls; c[0] != project || c[1] != project ||
		!strings.HasPrefix(c[2], h.W+"|go list -test -deps ") || c[3] != h.W+"|"+aloneCommand {
		t.Errorf("calls: %v", h.checks.calls)
	}
	if len(rec.Checks) != 1 {
		t.Fatalf("checks: %+v", rec.Checks)
	}
	if c := rec.Checks[0]; !c.OK || c.Attempts != 2 || !c.Flaky || !reflect.DeepEqual(c.FlakyTests, []string{"TestSecond"}) {
		t.Errorf("checks[0]: %+v", c)
	}
	log := h.readReport(rec, "checks-1.log")
	if want := "\n$ " + aloneCommand + aloneMarker + "\n"; !strings.Contains(log, want) {
		t.Errorf("the log lacks the heading %q:\n%s", want, log)
	}
	if !strings.Contains(log[strings.Index(log, aloneMarker):], "ok  \tgithub.com/x/y/broken\t0.2s") {
		t.Errorf("the third section lacks the focused output:\n%s", log)
	}
	raw := h.readReport(rec, "run.json")
	if at := strings.Index(raw, `"checks"`); at < 0 || !strings.Contains(raw[at:min(at+600, len(raw))], `"flaky_tests": [`) || !strings.Contains(raw[at:min(at+600, len(raw))], `"TestSecond"`) {
		t.Errorf("run.json does not name the test in checks[0]:\n%.1200s", raw[max(strings.Index(raw, `"checks"`), 0):])
	}
}

// packageCall is the whole-package run S746 adds after the focused runs.
const packageCall = "go test -count=1 github.com/x/y/broken"

func TestTouchedPackagePassesAloneAndAsAPackageSoTheRoundGoesOnFlagged(t *testing.T) {
	t.Parallel()
	for name, changed := range map[string]string{
		"a file of the package":      "internal/broken/x.go",
		"a file of an imported dir":  "internal/dep/x.go",
		"testdata under the package": "internal/broken/testdata/golden.txt",
	} {
		t.Run(name, func(t *testing.T) {
			h := aloneHarness(t, changed)
			h.checks.outputs = []CheckOutput{
				{Output: goFailOutput("TestSecond")}, {Output: goFailOutput("TestSecond")},
				goListOutput(h, "internal/broken", "internal/dep"),
				{OK: true, Output: "focused run ok\n"},
				{OK: true, Output: "package run ok\n"},
			}
			rec := requireState(t, h.start(), runrec.StateAwaitingApproval)
			if got, want := h.runner.roles(), []string{"implementer-1", "reviewer-1", "gate-1"}; !reflect.DeepEqual(got, want) {
				t.Fatalf("role rounds %v, want %v", got, want)
			}
			if len(h.checks.calls) != 5 {
				t.Fatalf("calls: %v", h.checks.calls)
			}
			project := h.W + "|go test ./..."
			if c := h.checks.calls; c[0] != project || c[1] != project ||
				!strings.HasPrefix(c[2], h.W+"|go list -test -deps ") || c[3] != h.W+"|"+aloneCommand || c[4] != h.W+"|"+packageCall {
				t.Errorf("calls: %v", h.checks.calls)
			}
			if c := rec.Checks[0]; !c.OK || c.Attempts != 2 || !c.Flaky || !reflect.DeepEqual(c.FlakyTests, []string{"TestSecond"}) {
				t.Errorf("checks[0]: %+v", c)
			}
			log := h.readReport(rec, "checks-1.log")
			focused := "\n$ " + aloneCommand + aloneMarker + "\n"
			whole := "\n$ " + packageCall + packageMarker + "\n"
			fi, wi := strings.Index(log, focused), strings.Index(log, whole)
			if fi < 0 || wi < 0 || wi < fi {
				t.Fatalf("the log lacks the focused section and then the package section:\n%s", log)
			}
			if !strings.Contains(log[fi:wi], "focused run ok") || !strings.Contains(log[wi:], "package run ok") {
				t.Errorf("a section lacks its output:\n%s", log)
			}
		})
	}
}

func TestTouchedPackageThatFailsAsAPackageStaysRed(t *testing.T) {
	h := aloneHarness(t, "internal/broken/x.go")
	h.checks.outputs = []CheckOutput{
		{Output: goFailOutput("TestSecond")}, {Output: goFailOutput("TestSecond")},
		goListOutput(h, "internal/broken"),
		{OK: true, Output: "focused run ok\n"},
		{Output: "--- FAIL: TestOther (0.30s)\n    other_test.go:9: package run only\nFAIL\nFAIL\tgithub.com/x/y/broken\t0.4s\n"},
		{OK: true, Output: "ok\n"},
	}
	rec := requireState(t, h.start(), runrec.StateAwaitingApproval)
	if got, want := h.runner.roles(), []string{"implementer-1", "implementer-2", "reviewer-2", "gate-2"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("role rounds %v, want %v", got, want)
	}
	if len(h.checks.calls) < 5 || h.checks.calls[4] != h.W+"|"+packageCall {
		t.Errorf("calls: %v", h.checks.calls)
	}
	if c := rec.Checks[0]; c.OK || c.Attempts != 2 || c.Flaky || len(c.FlakyTests) != 0 {
		t.Errorf("checks[0]: %+v", c)
	}
	log := h.readReport(rec, "checks-1.log")
	if !strings.Contains(log, aloneMarker) || !strings.Contains(log, "focused run ok") ||
		!strings.Contains(log, packageMarker) || !strings.Contains(log, "other_test.go:9: package run only") {
		t.Errorf("the log lacks a focused or package section:\n%s", log)
	}
	brief := h.runner.requests()[1].Brief
	if !strings.Contains(brief, "second_test.go:12: got 1, want 2") {
		t.Errorf("the fix brief lacks the second full run:\n%s", brief)
	}
	// The end of the output is the tail of the whole log, as for the focused run;
	// the excerpt is read from the second full run alone.
	excerpt := brief[strings.Index(brief, "The failing tests and assertion lines"):strings.Index(brief, "The end of the output:")]
	if strings.Contains(excerpt, "package run only") {
		t.Errorf("the excerpt holds the package run:\n%s", excerpt)
	}
}

func TestTouchedPackageWhoseTestFailsAloneRunsNoPackageRun(t *testing.T) {
	h := aloneHarness(t, "internal/broken/x.go")
	h.checks.outputs = []CheckOutput{
		{Output: goFailOutput("TestSecond")}, {Output: goFailOutput("TestSecond")},
		goListOutput(h, "internal/broken"),
		{Output: "--- FAIL: TestSecond (0.30s)\n    second_test.go:9: fails alone too\nFAIL\nFAIL\tgithub.com/x/y/broken\t0.4s\n"},
		{OK: true, Output: "ok\n"},
	}
	rec := requireState(t, h.start(), runrec.StateAwaitingApproval)
	if got, want := h.runner.roles(), []string{"implementer-1", "implementer-2", "reviewer-2", "gate-2"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("role rounds %v, want %v", got, want)
	}
	for _, call := range h.checks.calls {
		if call == h.W+"|"+packageCall {
			t.Errorf("a package run happened: %v", h.checks.calls)
		}
	}
	if c := rec.Checks[0]; c.OK || c.Attempts != 2 || c.Flaky || len(c.FlakyTests) != 0 {
		t.Errorf("checks[0]: %+v", c)
	}
	log := h.readReport(rec, "checks-1.log")
	if at := strings.Index(log, aloneMarker); at < 0 || !strings.Contains(log[at:], "second_test.go:9: fails alone too") {
		t.Errorf("the log lacks the focused output:\n%s", log)
	}
	if strings.Contains(log, packageMarker) {
		t.Errorf("the log holds a package section:\n%s", log)
	}
}

func TestOneTouchedPackageRunsEveryFailingPackageAlone(t *testing.T) {
	two := "--- FAIL: TestSecond (0.01s)\n    second_test.go:12: got 1, want 2\nFAIL\tgithub.com/x/y/broken\t0.5s\n" +
		"--- FAIL: TestThird (0.01s)\n    third_test.go:5: got 1, want 2\nFAIL\tgithub.com/x/y/other\t0.5s\n"
	h := aloneHarness(t, "internal/broken/x.go")
	h.checks.outputs = []CheckOutput{
		{Output: two}, {Output: two},
		goListOutput(h, "internal/broken"), goListOutput(h, "internal/other"),
		{OK: true, Output: "ok broken alone\n"}, {OK: true, Output: "ok other alone\n"},
		{OK: true, Output: "ok broken package\n"}, {OK: true, Output: "ok other package\n"},
	}
	rec := requireState(t, h.start(), runrec.StateAwaitingApproval)
	if got, want := h.runner.roles(), []string{"implementer-1", "reviewer-1", "gate-1"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("role rounds %v, want %v", got, want)
	}
	want := []string{
		"go test -count=1 -run '^TestSecond$' github.com/x/y/broken",
		"go test -count=1 -run '^TestThird$' github.com/x/y/other",
		"go test -count=1 github.com/x/y/broken",
		"go test -count=1 github.com/x/y/other",
	}
	if len(h.checks.calls) != 8 {
		t.Fatalf("calls: %v", h.checks.calls)
	}
	for i, w := range want {
		if got := h.checks.calls[4+i]; got != h.W+"|"+w {
			t.Errorf("call %d = %q, want %q", 4+i, got, w)
		}
	}
	if c := rec.Checks[0]; !c.OK || c.Attempts != 2 || !c.Flaky || !reflect.DeepEqual(c.FlakyTests, []string{"TestSecond", "TestThird"}) {
		t.Errorf("checks[0]: %+v", c)
	}
}

func TestAChangedModuleFileStillSendsAFixRound(t *testing.T) {
	for name, changed := range map[string]string{
		"the module file":             "go.mod",
		"the module checksums":        "go.sum",
		"the workspace file":          "go.work",
		"a go.mod of a nested module": "internal/broken/go.mod",
	} {
		t.Run(name, func(t *testing.T) {
			h := aloneHarness(t, changed)
			h.checks.outputs = []CheckOutput{
				{Output: goFailOutput("TestSecond")}, {Output: goFailOutput("TestSecond")},
				goListOutput(h, "internal/broken", "internal/dep"),
				{OK: true, Output: "ok\n"},
			}
			rec := requireState(t, h.start(), runrec.StateAwaitingApproval)
			if got, want := h.runner.roles(), []string{"implementer-1", "implementer-2", "reviewer-2", "gate-2"}; !reflect.DeepEqual(got, want) {
				t.Fatalf("role rounds %v, want %v", got, want)
			}
			for _, call := range h.checks.calls {
				if strings.Contains(call, "-run '^") {
					t.Errorf("a focused run happened: %v", h.checks.calls)
				}
			}
			if c := rec.Checks[0]; c.OK || c.Attempts != 2 || c.Flaky || len(c.FlakyTests) != 0 {
				t.Errorf("checks[0]: %+v", c)
			}
		})
	}
}

func TestChangeOutsideTheFailingPackagesIsNotATouch(t *testing.T) {
	// A sibling directory that merely shares a name prefix with a listed one.
	h := aloneHarness(t, "internal/broken2/x.go", "docs/design.md")
	h.checks.outputs = []CheckOutput{
		{Output: goFailOutput("TestSecond")}, {Output: goFailOutput("TestSecond")},
		goListOutput(h, "internal/broken"),
		{OK: true, Output: "ok\n"},
	}
	rec := requireState(t, h.start(), runrec.StateAwaitingApproval)
	if c := rec.Checks[0]; !c.OK || !c.Flaky || len(h.checks.calls) != 4 {
		t.Errorf("checks[0]: %+v, calls %v", c, h.checks.calls)
	}
}

func TestNoFocusedRerunWhenTheBranchCannotBeRead(t *testing.T) {
	// The default harness routes no merge-base, so the changed paths are unknown.
	h := newHarness(t)
	h.checks.outputs = []CheckOutput{
		{Output: goFailOutput("TestSecond")}, {Output: goFailOutput("TestSecond")},
		{OK: true, Output: "ok\n"},
	}
	rec := requireState(t, h.start(), runrec.StateAwaitingApproval)
	if len(h.checks.calls) != 3 || rec.Checks[0].OK || rec.Checks[0].Flaky {
		t.Errorf("checks[0]: %+v, calls %v", rec.Checks[0], h.checks.calls)
	}
}

func TestNoFocusedRerunWhenGoListIsRedOrOutsideTheWorktree(t *testing.T) {
	for name, list := range map[string]func(h *harness) CheckOutput{
		// The red listing still names an untouched directory of the worktree.
		"red": func(h *harness) CheckOutput {
			return CheckOutput{Output: filepath.Join(h.W, "internal/broken") + "\nexit 1\n"}
		},
		"outside":   func(h *harness) CheckOutput { return CheckOutput{OK: true, Output: "/usr/lib/go/src/fmt\n"} },
		"no output": func(h *harness) CheckOutput { return CheckOutput{OK: true} },
	} {
		t.Run(name, func(t *testing.T) {
			h := aloneHarness(t, "internal/other/x.go")
			h.checks.outputs = []CheckOutput{
				{Output: goFailOutput("TestSecond")}, {Output: goFailOutput("TestSecond")},
				list(h),
				{OK: true, Output: "ok\n"},
			}
			rec := requireState(t, h.start(), runrec.StateAwaitingApproval)
			for _, call := range h.checks.calls {
				if strings.Contains(call, "-run '^") {
					t.Errorf("a focused run happened: %v", h.checks.calls)
				}
			}
			if c := rec.Checks[0]; c.OK || c.Flaky || len(c.FlakyTests) != 0 {
				t.Errorf("checks[0]: %+v", c)
			}
		})
	}
}

func TestTestThatStaysRedAloneSendsAFixRound(t *testing.T) {
	h := aloneHarness(t, "internal/other/x.go")
	h.checks.outputs = []CheckOutput{
		{Output: goFailOutput("TestSecond")}, {Output: goFailOutput("TestSecond")},
		goListOutput(h, "internal/broken"),
		{Output: "--- FAIL: TestSecond (0.30s)\n    second_test.go:9: fails alone too\nFAIL\nFAIL\tgithub.com/x/y/broken\t0.4s\n"},
		{OK: true, Output: "ok\n"},
	}
	rec := requireState(t, h.start(), runrec.StateAwaitingApproval)
	if got, want := h.runner.roles(), []string{"implementer-1", "implementer-2", "reviewer-2", "gate-2"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("role rounds %v, want %v", got, want)
	}
	if len(h.checks.calls) < 4 || h.checks.calls[3] != h.W+"|"+aloneCommand {
		t.Errorf("calls: %v", h.checks.calls)
	}
	if c := rec.Checks[0]; c.OK || c.Attempts != 2 || c.Flaky || len(c.FlakyTests) != 0 {
		t.Errorf("checks[0]: %+v", c)
	}
	log := h.readReport(rec, "checks-1.log")
	if at := strings.Index(log, aloneMarker); at < 0 || !strings.Contains(log[at:], "second_test.go:9: fails alone too") {
		t.Errorf("the log lacks the focused output:\n%s", log)
	}
	// The fix round reads the second full run, not the focused one.
	brief := h.runner.requests()[1].Brief
	if !strings.Contains(brief, "failed in both runs") || !strings.Contains(brief, "second_test.go:12: got 1, want 2") {
		t.Errorf("the fix brief:\n%s", brief)
	}
	excerpt := brief[strings.Index(brief, "The failing tests and assertion lines"):strings.Index(brief, "The end of the output:")]
	if strings.Contains(excerpt, "fails alone too") {
		t.Errorf("the excerpt holds the focused run:\n%s", excerpt)
	}
}

func TestNoFocusedRerunWhenAFailureIsNotATest(t *testing.T) {
	for name, second := range map[string]string{
		"panic":       "--- FAIL: TestSecond (0.01s)\npanic: boom\n\tgoroutine 7 [running]\nFAIL\tgithub.com/x/y/broken\t0.5s\n",
		"build error": "--- FAIL: TestSecond (0.01s)\nFAIL\tgithub.com/x/y/broken\t0.5s\nFAIL\tgithub.com/x/y/other [build failed]\n",
	} {
		t.Run(name, func(t *testing.T) {
			h := aloneHarness(t, "internal/other/x.go")
			h.checks.outputs = []CheckOutput{{Output: goFailOutput("TestSecond")}, {Output: second}, {OK: true, Output: "ok\n"}}
			rec := requireState(t, h.start(), runrec.StateAwaitingApproval)
			if got, want := h.runner.roles(), []string{"implementer-1", "implementer-2", "reviewer-2", "gate-2"}; !reflect.DeepEqual(got, want) {
				t.Fatalf("role rounds %v, want %v", got, want)
			}
			// Two project runs for the red round, one for the round after the fix.
			if len(h.checks.calls) != 3 {
				t.Errorf("calls: %v", h.checks.calls)
			}
			if c := rec.Checks[0]; c.OK || c.Attempts != 2 || c.Flaky || len(c.FlakyTests) != 0 {
				t.Errorf("checks[0]: %+v", c)
			}
		})
	}
}

func TestNoFocusedRerunForAnotherCheckCommand(t *testing.T) {
	for _, cmd := range []string{"make test", "go test -timeout 5m ./..."} {
		t.Run(cmd, func(t *testing.T) {
			h := newHarness(t, func(o *harnessOpts) {
				// make is not installed everywhere; the static check of the command is off.
				o.project = func(p *registry.Project) { p.CheckCommand, p.NoVerifyCheck = cmd, true }
				o.routesFor = func(P, W string) []clitest.Route {
					return []clitest.Route{
						{Tool: "git", Args: []string{"-C", W, "merge-base", "main", "HEAD"}, Stdout: "base\n"},
						diffRoute(W, "base", "internal/other/x.go"),
						{Tool: "git", Args: []string{"-C", W, "ls-files", "--others", "--exclude-standard", "-z", "--full-name"}},
					}
				}
			})
			h.checks.outputs = []CheckOutput{{Output: goFailOutput("TestSecond")}, {Output: goFailOutput("TestSecond")}, {OK: true, Output: "ok\n"}}
			rec := requireState(t, h.start(), runrec.StateAwaitingApproval)
			if got, want := h.runner.roles(), []string{"implementer-1", "implementer-2", "reviewer-2", "gate-2"}; !reflect.DeepEqual(got, want) {
				t.Fatalf("role rounds %v, want %v", got, want)
			}
			if len(h.checks.calls) != 3 {
				t.Errorf("calls: %v", h.checks.calls)
			}
			if c := rec.Checks[0]; c.OK || c.Attempts != 2 || c.Flaky || len(c.FlakyTests) != 0 {
				t.Errorf("checks[0]: %+v", c)
			}
		})
	}
}

func TestACheckThatPassesTheFirstTimeRunsNoFocusedRerun(t *testing.T) {
	h := aloneHarness(t, "internal/other/x.go")
	h.checks.outputs = []CheckOutput{{OK: true, Output: "ok\n"}}
	rec := requireState(t, h.start(), runrec.StateAwaitingApproval)
	if len(h.checks.calls) != 1 || rec.Checks[0].Attempts != 0 || rec.Checks[0].Flaky {
		t.Errorf("checks[0]: %+v, calls %v", rec.Checks[0], h.checks.calls)
	}
}

func TestATimedOutSecondRunRunsNoFocusedRerun(t *testing.T) {
	h := aloneHarness(t, "internal/other/x.go")
	h.checks.outputs = []CheckOutput{
		{Output: goFailOutput("TestSecond")},
		{Output: goFailOutput("TestSecond") + "\ntimed out after 10m0s\n", TimedOut: true},
		{OK: true, Output: "ok\n"},
	}
	rec := requireState(t, h.start(), runrec.StateAwaitingApproval)
	for _, call := range h.checks.calls {
		if strings.Contains(call, "go list") || strings.Contains(call, "-run '^") {
			t.Errorf("a focused rerun step ran: %v", h.checks.calls)
		}
	}
	if c := rec.Checks[0]; c.OK || c.Flaky {
		t.Errorf("checks[0]: %+v", c)
	}
}
