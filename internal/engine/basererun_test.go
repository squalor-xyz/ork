// SPDX-License-Identifier: GPL-3.0-or-later

package engine

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/squalor-xyz/ork/internal/clitest"
	"github.com/squalor-xyz/ork/internal/runrec"
)

// S865 (adj 878): a test that stays red after the S701 alone run, whose test
// file is outside the slice Files list, runs once on the merge base.

func TestModulePath(t *testing.T) {
	dir := t.TempDir()
	if got, ok := modulePath(dir); got != "" || ok {
		t.Errorf("no go.mod: %q, %v", got, ok)
	}
	writeFile(t, filepath.Join(dir, "go.mod"), "module github.com/x/y\n\ngo 1.27\n")
	if got, ok := modulePath(dir); got != "github.com/x/y" || !ok {
		t.Errorf("go.mod: %q, %v", got, ok)
	}
	writeFile(t, filepath.Join(dir, "go.mod"), "go 1.27\n")
	if got, ok := modulePath(dir); got != "" || ok {
		t.Errorf("no module line: %q, %v", got, ok)
	}
}

func TestTestFileOf(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "a_test.go"), "package y\n\n// func TestB(t *testing.T) {}\nfunc TestA(t *testing.T) {}\n")
	writeFile(t, filepath.Join(dir, "b_test.go"), "package y\n\n// func TestA(\n// func TestD(\nfunc TestB(t *testing.T) {}\n")
	writeFile(t, filepath.Join(dir, "x.go"), "package y\n\nfunc TestC() {}\n")
	for _, c := range []struct {
		name, file string
		ok         bool
	}{
		{"TestA", "a_test.go", true},
		{"TestB", "b_test.go", true},
		{"TestC", "", false},
		{"TestD", "", false},
		{"TestZ", "", false},
	} {
		if got, ok := testFileOf(dir, c.name); got != c.file || ok != c.ok {
			t.Errorf("%s: %q, %v; want %q, %v", c.name, got, ok, c.file, c.ok)
		}
	}
	if got, ok := testFileOf(filepath.Join(dir, "missing"), "TestA"); got != "" || ok {
		t.Errorf("missing dir: %q, %v", got, ok)
	}
}

func TestBaseRedSection(t *testing.T) {
	red := runrec.CheckRecord{Round: 1, OK: false, BaseRed: []string{"TestX in github.com/x/y/broken"}, BaseCommit: "abcdef1234567", BaseLog: "base-rerun-1.log"}
	s := baseRedSection([]runrec.CheckRecord{red, {Round: 2, OK: true}})
	if s == nil {
		t.Fatal("no section")
	}
	if s.Title != "Base already red" {
		t.Errorf("title %q", s.Title)
	}
	for _, want := range []string{"TestX in github.com/x/y/broken", "abcdef123", "round 1", "base-rerun-1.log", "S865, adj 878"} {
		if !strings.Contains(s.Body, want) {
			t.Errorf("the body lacks %q:\n%s", want, s.Body)
		}
	}
	if strings.Contains(s.Body, "abcdef1234") {
		t.Errorf("the commit is not cut to 9 characters:\n%s", s.Body)
	}
	if s := baseRedSection([]runrec.CheckRecord{red, {Round: 2, OK: false}}); s != nil {
		t.Errorf("a red latest round check gives %+v", s)
	}
	if s := baseRedSection([]runrec.CheckRecord{{Round: 1}, {Round: 2, OK: true}}); s != nil {
		t.Errorf("no base_red gives %+v", s)
	}
	if s := baseRedSection(nil); s != nil {
		t.Errorf("no checks give %+v", s)
	}
	if s := baseRedSection([]runrec.CheckRecord{red, {Round: 2, OK: true}, {Round: 2, Slice: true, OK: false}}); s == nil {
		t.Error("a slice row after the green round check hid the section")
	}
	again := runrec.CheckRecord{Round: 2, OK: false, BaseRed: []string{"TestX in github.com/x/y/broken"}, BaseCommit: "abcdef1234567", BaseLog: "base-rerun-2.log"}
	s = baseRedSection([]runrec.CheckRecord{red, again, {Round: 3, OK: true}})
	if s == nil {
		t.Fatal("no section for two red rows")
	}
	if n := strings.Count(s.Body, "TestX in github.com/x/y/broken"); n != 1 {
		t.Errorf("the test is listed %d times:\n%s", n, s.Body)
	}
	if !strings.Contains(s.Body, "round 1") || strings.Contains(s.Body, "round 2") {
		t.Errorf("the test does not keep its first round:\n%s", s.Body)
	}
}

// presentWorktreeRoutes answer the reads that check a worktree that exists
// before the run starts: these tests write the module into it first.
func presentWorktreeRoutes(P, W string) []clitest.Route {
	return []clitest.Route{
		{Tool: "git", Args: []string{"-C", W, "rev-parse", "--show-toplevel"}, Stdout: W + "\n"},
		{Tool: "git", Args: []string{"-C", W, "symbolic-ref", "--short", "HEAD"}, Stdout: item + "\n"},
		{Tool: "git", Args: []string{"-C", W, "rev-parse", "--git-common-dir"}, Stdout: filepath.Join(P, ".git") + "\n"},
	}
}

// baseRedHarness is aloneHarness with a Go module in the worktree, a test
// file that declares TestSecond, and routes for the merge-base checkout.
// files, when not empty, is the slice's Files section.
func baseRedHarness(t *testing.T, files string, addExit int, goMod bool) *harness {
	t.Helper()
	h := newHarness(t, func(o *harnessOpts) {
		o.routesFor = func(P, W string) []clitest.Route {
			routes := []clitest.Route{
				{Tool: "git", Args: []string{"-C", W, "merge-base", "main", "HEAD"}, Stdout: "base\n"},
				diffRoute(W, "base", "internal/other/x.go"),
				{Tool: "git", Args: []string{"-C", W, "ls-files", "--others", "--exclude-standard", "-z", "--full-name"}},
				{Tool: "git", Args: []string{"-C", W, "worktree", "add"}, Prefix: true, Exit: addExit},
				{Tool: "git", Args: []string{"-C", W, "worktree", "remove"}, Prefix: true},
			}
			if files != "" {
				routes = append(routes, clitest.Route{Tool: "slicer", Args: []string{"show", item, "--json", "--lean", "--root", W}, Stdout: uiSliceJSON(files)})
			}
			return append(routes, presentWorktreeRoutes(P, W)...)
		}
	})
	if goMod {
		writeFile(t, filepath.Join(h.W, "go.mod"), "module github.com/x/y\n\ngo 1.27\n")
	}
	writeFile(t, filepath.Join(h.W, "broken", "second_test.go"), "package broken\n\nfunc TestSecond(t *testing.T) {}\n")
	return h
}

// baseRedOutput is the base run that fails TestSecond.
const baseRedOutput = "--- FAIL: TestSecond (0.01s)\nFAIL\nFAIL\tgithub.com/x/y/broken\t0.1s\n"

// aloneRed is the S701 alone run that fails TestSecond.
var aloneRed = CheckOutput{Output: "--- FAIL: TestSecond (0.30s)\n    second_test.go:9: fails alone too\nFAIL\nFAIL\tgithub.com/x/y/broken\t0.4s\n"}

func (h *harness) baseDir(rec runrec.Record) string {
	return filepath.Join(h.store.RunDir(rec.ID), "tmp", "base-rerun-1")
}

func TestBaseRerunNamesATestThatFailsOnTheBase(t *testing.T) {
	h := baseRedHarness(t, "", 0, true)
	h.checks.outputs = []CheckOutput{
		{Output: goFailOutput("TestSecond")}, {Output: goFailOutput("TestSecond")},
		goListOutput(h, "internal/broken"),
		aloneRed,
		{Output: baseRedOutput},
		{OK: true, Output: "ok\n"},
	}
	rec := requireState(t, h.start(), runrec.StateAwaitingApproval)
	if got, want := h.runner.roles(), []string{"implementer-1", "implementer-2", "reviewer-2", "gate-2"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("role rounds %v, want %v", got, want)
	}
	base := h.baseDir(rec)
	if add := h.calls("git", "-C", h.W, "worktree", "add"); len(add) != 1 || !reflect.DeepEqual(add[0], []string{"-C", h.W, "worktree", "add", "--detach", base, "base"}) {
		t.Errorf("worktree add calls: %v", add)
	}
	if rm := h.calls("git", "-C", h.W, "worktree", "remove"); len(rm) != 1 || !reflect.DeepEqual(rm[0], []string{"-C", h.W, "worktree", "remove", "--force", base}) {
		t.Errorf("worktree remove calls: %v", rm)
	}
	if len(h.checks.calls) < 5 || h.checks.calls[4] != base+"|"+aloneCommand {
		t.Errorf("calls: %v", h.checks.calls)
	}
	c := rec.Checks[0]
	if !reflect.DeepEqual(c.BaseRed, []string{"TestSecond in github.com/x/y/broken"}) || c.BaseCommit != "base" || c.BaseLog != "base-rerun-1.log" {
		t.Errorf("checks[0]: %+v", c)
	}
	if c.OK || c.Attempts != 2 || c.Flaky {
		t.Errorf("the base run changed the round check: %+v", c)
	}
	log := h.readReport(rec, "base-rerun-1.log")
	if !strings.Contains(log, "$ "+aloneCommand+" (on the merge base base)\n") || !strings.Contains(log, baseRedOutput) {
		t.Errorf("the base log:\n%s", log)
	}
	if check := h.readReport(rec, "checks-1.log"); strings.Contains(check, "merge base") || strings.Contains(check, "broken\t0.1s") {
		t.Errorf("the check log holds the base run:\n%s", check)
	}
	reqs := h.runner.requests()
	if strings.Contains(reqs[1].Brief, "broken\t0.1s") || strings.Contains(reqs[1].Brief, "Base already red") {
		t.Errorf("the fix brief holds the base run:\n%s", reqs[1].Brief)
	}
	for _, i := range []int{2, 3} {
		if b := reqs[i].Brief; !strings.Contains(b, "## Base already red") || !strings.Contains(b, "TestSecond in github.com/x/y/broken") {
			t.Errorf("%s-%d brief lacks the base section:\n%s", reqs[i].Role, reqs[i].Round, b)
		}
	}
}

func TestBaseRerunRecordsNothingWhenTheBasePasses(t *testing.T) {
	h := baseRedHarness(t, "", 0, true)
	h.checks.outputs = []CheckOutput{
		{Output: goFailOutput("TestSecond")}, {Output: goFailOutput("TestSecond")},
		goListOutput(h, "internal/broken"),
		aloneRed,
		{OK: true, Output: "ok  \tgithub.com/x/y/broken\t0.1s\n"},
		{OK: true, Output: "ok\n"},
	}
	rec := requireState(t, h.start(), runrec.StateAwaitingApproval)
	if len(h.checks.calls) < 5 || h.checks.calls[4] != h.baseDir(rec)+"|"+aloneCommand {
		t.Errorf("calls: %v", h.checks.calls)
	}
	if c := rec.Checks[0]; len(c.BaseRed) != 0 || c.BaseLog != "base-rerun-1.log" || c.BaseCommit != "base" {
		t.Errorf("checks[0]: %+v", c)
	}
	for _, req := range h.runner.requests() {
		if strings.Contains(req.Brief, "Base already red") {
			t.Errorf("%s-%d brief holds the base section", req.Role, req.Round)
		}
	}
}

func TestBaseRerunSkipsATestInFiles(t *testing.T) {
	h := baseRedHarness(t, "- `broken/second_test.go`", 0, true)
	h.checks.outputs = []CheckOutput{
		{Output: goFailOutput("TestSecond")}, {Output: goFailOutput("TestSecond")},
		goListOutput(h, "internal/broken"),
		aloneRed,
		{OK: true, Output: "ok\n"},
	}
	rec := requireState(t, h.start(), runrec.StateAwaitingApproval)
	if add := h.calls("git", "-C", h.W, "worktree", "add"); len(add) != 0 {
		t.Errorf("worktree add calls: %v", add)
	}
	if len(h.checks.calls) < 5 || h.checks.calls[4] != h.W+"|go test ./..." {
		t.Errorf("calls: %v", h.checks.calls)
	}
	if c := rec.Checks[0]; len(c.BaseRed) != 0 || c.BaseLog != "" {
		t.Errorf("checks[0]: %+v", c)
	}
}

func TestBaseRerunSkipsWithoutGoMod(t *testing.T) {
	h := baseRedHarness(t, "", 0, false)
	h.checks.outputs = []CheckOutput{
		{Output: goFailOutput("TestSecond")}, {Output: goFailOutput("TestSecond")},
		goListOutput(h, "internal/broken"),
		aloneRed,
		{OK: true, Output: "ok\n"},
	}
	rec := requireState(t, h.start(), runrec.StateAwaitingApproval)
	if add := h.calls("git", "-C", h.W, "worktree", "add"); len(add) != 0 {
		t.Errorf("worktree add calls: %v", add)
	}
	if c := rec.Checks[0]; len(c.BaseRed) != 0 || c.BaseLog != "" {
		t.Errorf("checks[0]: %+v", c)
	}
}

func TestBaseRerunIsAdvisoryWhenTheCheckoutFails(t *testing.T) {
	h := baseRedHarness(t, "", 1, true)
	h.checks.outputs = []CheckOutput{
		{Output: goFailOutput("TestSecond")}, {Output: goFailOutput("TestSecond")},
		goListOutput(h, "internal/broken"),
		aloneRed,
		{OK: true, Output: "ok\n"},
	}
	rec := requireState(t, h.start(), runrec.StateAwaitingApproval)
	if got, want := h.runner.roles(), []string{"implementer-1", "implementer-2", "reviewer-2", "gate-2"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("role rounds %v, want %v", got, want)
	}
	if add := h.calls("git", "-C", h.W, "worktree", "add"); len(add) != 1 {
		t.Errorf("worktree add calls: %v", add)
	}
	if rm := h.calls("git", "-C", h.W, "worktree", "remove"); len(rm) != 0 {
		t.Errorf("worktree remove after a failed add: %v", rm)
	}
	if len(h.checks.calls) < 5 || h.checks.calls[4] != h.W+"|go test ./..." {
		t.Errorf("calls: %v", h.checks.calls)
	}
	if c := rec.Checks[0]; len(c.BaseRed) != 0 || c.BaseLog != "" || c.BaseCommit != "" {
		t.Errorf("checks[0]: %+v", c)
	}
	if rec.Pending != nil {
		t.Errorf("pending %+v", rec.Pending)
	}
}

func TestBaseRerunNotAfterATimeout(t *testing.T) {
	h := baseRedHarness(t, "", 0, true)
	h.checks.outputs = []CheckOutput{
		{Output: goFailOutput("TestSecond")},
		{Output: goFailOutput("TestSecond") + "\ntimed out after 10m0s\n", TimedOut: true},
		{OK: true, Output: "ok\n"},
	}
	rec := requireState(t, h.start(), runrec.StateAwaitingApproval)
	if add := h.calls("git", "-C", h.W, "worktree", "add"); len(add) != 0 {
		t.Errorf("worktree add calls: %v", add)
	}
	if c := rec.Checks[0]; len(c.BaseRed) != 0 || c.BaseLog != "" {
		t.Errorf("checks[0]: %+v", c)
	}
}

func TestBaseRerunNotInTheReplayCheck(t *testing.T) {
	h := newHarness(t, func(o *harnessOpts) {
		o.routesFor = func(P, W string) []clitest.Route {
			var seq []clitest.Reply
			for n := 1; n <= 12; n++ {
				seq = append(seq, clitest.Reply{Stdout: "diff --git a/a.go b/a.go\n-old\n+value" + strings.Repeat("x", n) + "\n"})
			}
			return append(presentWorktreeRoutes(P, W),
				clitest.Route{Tool: "git", Args: []string{"-C", W, "diff", "HEAD", "--binary", "--no-ext-diff"}, Seq: seq},
				clitest.Route{Tool: "git", Args: []string{"-C", W, "merge-base", "main", "HEAD"}, Stdout: "base\n"},
				diffRoute(W, "base", "internal/other/x.go"),
				clitest.Route{Tool: "git", Args: []string{"-C", W, "ls-files", "--others", "--exclude-standard", "-z", "--full-name"}},
				clitest.Route{Tool: "git", Args: []string{"-C", W, "worktree", "add"}, Prefix: true},
				clitest.Route{Tool: "git", Args: []string{"-C", W, "worktree", "remove"}, Prefix: true},
			)
		}
	})
	writeFile(t, filepath.Join(h.W, "go.mod"), "module github.com/x/y\n\ngo 1.27\n")
	writeFile(t, filepath.Join(h.W, "broken", "second_test.go"), "package broken\n\nfunc TestSecond(t *testing.T) {}\n")
	h.deps.MaxRounds = 2
	// Every call fails the same way: the listing too, so no alone run happens.
	h.checks.outputs = []CheckOutput{{Output: goFailOutput("TestSecond")}}
	r := requireRoundsPause(t, h.start(), 2)
	if len(r.Checks) != 3 || r.Checks[2].Log != "checks-replay-2.log" {
		t.Fatalf("check rows: %+v", r.Checks)
	}
	// One base run for each round check, none for the replay check.
	if add := h.calls("git", "-C", h.W, "worktree", "add"); len(add) != 2 {
		t.Errorf("worktree add calls: %v", add)
	}
	if c := r.Checks[2]; len(c.BaseRed) != 0 || c.BaseLog != "" {
		t.Errorf("replay row: %+v", c)
	}
	if c := r.Checks[1]; c.BaseLog != "base-rerun-2.log" {
		t.Errorf("round 2 row: %+v", c)
	}
}

func TestBaseRerunNotInTheLandingCheck(t *testing.T) {
	env := newLandEnv(t)
	writeFile(t, filepath.Join(env.W, "go.mod"), "module github.com/x/y\n\ngo 1.27\n")
	writeFile(t, filepath.Join(env.W, "broken", "second_test.go"), "package broken\n\nfunc TestSecond(t *testing.T) {}\n")
	env.moveBase("base.txt", "from main\n")
	env.setCheckOutputs(CheckOutput{Output: goFailOutput("TestSecond")}, CheckOutput{Output: goFailOutput("TestSecond")}, CheckOutput{OK: true, Output: "ok\n"})
	env.approve()
	requireState(t, env.e, runrec.StateAwaitingApproval)
	rec := env.e.Snapshot()
	red := false
	for _, c := range rec.Checks {
		if strings.HasPrefix(c.Log, "land-checks-") && !c.OK {
			red = true
		}
		if len(c.BaseRed) != 0 || c.BaseLog != "" {
			t.Errorf("a check row ran a base run: %+v", c)
		}
	}
	if !red {
		t.Fatalf("no red landing re-check: %+v", rec.Checks)
	}
	for _, call := range env.gitCalls() {
		if strings.Contains(call, "worktree add") && strings.HasPrefix(call, "W: ") {
			t.Errorf("a base checkout: %s", call)
		}
	}
	if _, err := os.Stat(filepath.Join(env.store.RunDir(rec.ID), "base-rerun-1.log")); err == nil {
		t.Error("a base log was written")
	}
}
