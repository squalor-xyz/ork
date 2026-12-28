// SPDX-License-Identifier: GPL-3.0-or-later

package engine

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/squalor-xyz/ork/internal/clitest"
	"github.com/squalor-xyz/ork/internal/registry"
	"github.com/squalor-xyz/ork/internal/runrec"
)

const carveReport = "## Slivers\n\n" +
	"### 1. Add the Parent field\n\nFiles:\n- `internal/slicercli/write.go`\n- `internal/slicercli/add_test.go:89`\n\nFailing tests:\n- TestAddItemArguments names --parent\n\nCheck:\n- `go test ./internal/slicercli`\n\n" +
	"### 2) Wire the carve step\n\nFiles:\n- `internal/daemon/runs.go`\n\nFailing tests:\n- a local run files its slivers\n- a cloud run is not slivered\n\nCheck:\n- `go test ./internal/daemon`\n- `gofmt -l .`\n\n" +
	"## Owner needed\nnone\n"

func TestParseCarveReadsEachSliversTitleFilesTestsAndChecks(t *testing.T) {
	got, err := ParseCarve(carveReport)
	if err != nil {
		t.Fatal(err)
	}
	want := []CarvedSliver{
		{Title: "Add the Parent field", Effort: 1, Files: []string{"internal/slicercli/write.go", "internal/slicercli/add_test.go:89"}, Tests: []string{"TestAddItemArguments names --parent"}, Checks: []string{"`go test ./internal/slicercli`"}},
		{Title: "Wire the carve step", Effort: 1, Files: []string{"internal/daemon/runs.go"}, Tests: []string{"a local run files its slivers", "a cloud run is not slivered"}, Checks: []string{"`go test ./internal/daemon`", "`gofmt -l .`"}},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %+v\nwant %+v", got, want)
	}
}

// A Files bullet is the first backticked path, with an anchor that follows the
// closing backtick; text around it is not part of the path.
func TestParseCarveTakesThePathFromAFilesBullet(t *testing.T) {
	text := "## Slivers\n\n### 1. Paths\n\nFiles:\n- `internal/a.go` (add the flag)\n- `internal/b.go`:12-14\n\nFailing tests:\n- t\n\nCheck:\n- c\n\n### 2. Bare\n\nFiles:\n- internal/c.go\n\nFailing tests:\n- t\n\nCheck:\n- c\n\n## Owner needed\nnone\n"
	got, err := ParseCarve(text)
	if err != nil || len(got) != 2 {
		t.Fatalf("%+v, %v", got, err)
	}
	if want := []string{"internal/a.go", "internal/b.go:12-14"}; !reflect.DeepEqual(got[0].Files, want) {
		t.Errorf("files %q, want %q", got[0].Files, want)
	}
	if want := []string{"internal/c.go"}; !reflect.DeepEqual(got[1].Files, want) {
		t.Errorf("files %q, want %q", got[1].Files, want)
	}
	// A role that lists several ranges leaves a path slicer cannot read: the
	// list is cut off, so the path alone is filed.
	for _, tc := range []struct{ bullet, want string }{
		{"`a/b.go:30-46,185-290`", "a/b.go"},
		{"`a/b.go`:30-46,185-290", "a/b.go"},
		{"a/b.go:30-46,185-290", "a/b.go"},
		{"`a/b.go:30-46`", "a/b.go:30-46"},
		{"`a/b.go:12`", "a/b.go:12"},
	} {
		text := "## Slivers\n\n### 1. Span\n\nFiles:\n- " + tc.bullet + "\n\nFailing tests:\n- t\n\nCheck:\n- c\n\n## Owner needed\nnone\n"
		got, err := ParseCarve(text)
		if err != nil || len(got) != 1 || !reflect.DeepEqual(got[0].Files, []string{tc.want}) {
			t.Errorf("bullet %s: got %+v, %v; want files %q", tc.bullet, got, err, tc.want)
		}
	}
}

func TestParseCarveRefusesAReportThatBreaksTheShape(t *testing.T) {
	one := "### 1. Only\n\nFiles:\n- `a.go`\n\nFailing tests:\n- t\n\nCheck:\n- c\n\n"
	for _, tc := range []struct{ name, text, want string }{
		{"no section", "## Owner needed\nnone\n", "## Slivers"},
		{"no slivers", "## Slivers\n\nnothing\n\n## Owner needed\nnone\n", "no sliver"},
		{"no owner section", "## Slivers\n\n" + one, "## Owner needed"},
		{"owner question", "## Slivers\n\n" + one + "## Owner needed\nQuestion: which file?\n", "which file?"},
		{"three files", "## Slivers\n\n### 1. Big\n\nFiles:\n- `a.go`\n- `b.go`\n- `c.go`\n\nFailing tests:\n- t\n\nCheck:\n- c\n\n## Owner needed\nnone\n", "one or two files"},
		{"no files", "## Slivers\n\n### 1. Bare\n\nFailing tests:\n- t\n\nCheck:\n- c\n\n## Owner needed\nnone\n", "Files"},
		{"no tests", "## Slivers\n\n### 1. Bare\n\nFiles:\n- `a.go`\n\nCheck:\n- c\n\n## Owner needed\nnone\n", "Failing tests"},
		{"no check", "## Slivers\n\n### 1. Bare\n\nFiles:\n- `a.go`\n\nFailing tests:\n- t\n\n## Owner needed\nnone\n", "Check"},
		{"no title", "## Slivers\n\n### 1.\n\nFiles:\n- `a.go`\n\nFailing tests:\n- t\n\nCheck:\n- c\n\n## Owner needed\nnone\n", "title"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := ParseCarve(tc.text)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("got %+v, %v; want an error naming %q", got, err, tc.want)
			}
		})
	}
}

// carveBlock is one sliver block with the given extra lines before its Files
// list (S1544).
func carveBlock(n, title, extra string) string {
	return "### " + n + ". " + title + "\n\n" + extra + "Files:\n- `a.go`\n\nFailing tests:\n- t\n\nCheck:\n- c\n\n"
}

// Each sliver states its effort (rule u6; S1544): an `Effort: 2` line is read, and
// a block with none is effort 1, so a report written before this slice parses.
func TestParseCarveReadsEachSliversEffort(t *testing.T) {
	text := "## Slivers\n\n" + carveBlock("1", "One", "Effort: 1\n\n") + carveBlock("2", "Two", "effort: 2\n\n") + carveBlock("3", "Three", "") + "## Owner needed\nnone\n"
	got, err := ParseCarve(text)
	if err != nil || len(got) != 3 {
		t.Fatalf("%+v, %v", got, err)
	}
	for i, want := range []int{1, 2, 1} {
		if got[i].Effort != want {
			t.Errorf("sliver %d effort %d, want %d", i+1, got[i].Effort, want)
		}
	}
	old, err := ParseCarve(carveReport)
	if err != nil || old[0].Effort != 1 || old[1].Effort != 1 {
		t.Fatalf("a report with no Effort lines: %+v, %v", old, err)
	}
}

func TestParseCarveRefusesABadEffort(t *testing.T) {
	for _, bad := range []string{"3", "x", "0", ""} {
		t.Run("Effort "+bad, func(t *testing.T) {
			text := "## Slivers\n\n" + carveBlock("1", "Fine", "") + carveBlock("2", "Heavy", "Effort: "+bad+"\n\n") + "## Owner needed\nnone\n"
			got, err := ParseCarve(text)
			if err == nil || !strings.Contains(err.Error(), "sliver 2 (Heavy)") || !strings.Contains(err.Error(), "Effort") {
				t.Fatalf("got %+v, %v; want an error naming sliver 2 (Heavy) and its Effort", got, err)
			}
		})
	}
}

func TestCarveEffortCheckKeepsAllEffortOne(t *testing.T) {
	ones := []CarvedSliver{{Title: "A", Effort: 1}, {Title: "B", Effort: 1}}
	if err := CarveEffortCheck("S9", ones); err != nil {
		t.Fatalf("every sliver is effort 1: %v", err)
	}
	err := CarveEffortCheck("S9", []CarvedSliver{{Title: "A", Effort: 1}, {Title: "B", Effort: 2}})
	want := "S9 cannot be carved for a local implementer: sliver 2 (B) is effort 2; rule u6 keeps slivers only when every sliver is effort 1 (adj 1087). Pick a cloud implementer for it."
	if !errors.Is(err, ErrCarveEffort) || err.Error() != want {
		t.Fatalf("one effort 2 sliver: %v", err)
	}
	err = CarveEffortCheck("S9", []CarvedSliver{{Title: "A", Effort: 2}, {Title: "B", Effort: 1}, {Title: "C", Effort: 2}})
	if !errors.Is(err, ErrCarveEffort) || !strings.Contains(err.Error(), "sliver 1 (A)") || !strings.Contains(err.Error(), "sliver 3 (C)") || strings.Contains(err.Error(), "sliver 2") {
		t.Fatalf("two effort 2 slivers: %v", err)
	}
}

func TestParseCarveIgnoresToolFeedbackLines(t *testing.T) {
	text := strings.Replace(carveReport, "## Owner needed\nnone\n", "## Owner needed\nnone\n\ntool feedback: 1. spec-check | tool: slicer | kind: friction | proposal: x | evidence: y\n", 1)
	if got, err := ParseCarve(text); err != nil || len(got) != 2 {
		t.Fatalf("%+v, %v", got, err)
	}
}

func carveConfig(h *harness, t *testing.T) CarveConfig {
	return CarveConfig{
		Project: h.proj, Item: "S10", Dir: t.TempDir(),
		Lineup: []runrec.LineupEntry{{Vendor: "claude", Model: "sonnet", Effort: "high"}, {Vendor: "codex", Model: "terra", Effort: "high"}},
	}
}

func carveScript(report string) func(Request, int) (Result, error) {
	return func(req Request, _ int) (Result, error) { return Result{Exit: ExitOK, Report: report}, nil }
}

func TestRunCarveIsOneReadOnlyPassOfTheSpecCheckRow(t *testing.T) {
	h := specHarnessStatusReads(t, nil, "")
	h.runner.script = carveScript(carveReport)
	cfg := carveConfig(h, t)
	got, err := RunCarve(context.Background(), h.deps, cfg)
	if err != nil || len(got) != 2 || got[0].Title != "Add the Parent field" {
		t.Fatalf("%+v, %v", got, err)
	}
	reqs := h.runner.requests()
	if len(reqs) != 1 || reqs[0].Role != RoleSpecCheck || !reqs[0].ReadOnly || reqs[0].Model != "sonnet" || reqs[0].Worktree != h.proj.Path {
		t.Fatalf("requests: %+v", reqs)
	}
	for _, want := range []string{"Role: carve.", "## Slivers", "one or two files", "Give a ## Slivers section"} {
		if !strings.Contains(reqs[0].Brief, want) {
			t.Errorf("brief lacks %q", want)
		}
	}
	for _, bad := range []string{"Role: spec-check", "## Slice ID", "Check command classification"} {
		if strings.Contains(reqs[0].Brief, bad) {
			t.Errorf("the carve brief holds the spec check's %q", bad)
		}
	}
	if b, err := os.ReadFile(filepath.Join(cfg.Dir, "carve.md")); err != nil || string(b) != carveReport {
		t.Errorf("saved report: %q, %v", b, err)
	}
}

// The spec check's findings on the slice reach the carve brief under their own
// heading; a carve with none has no such heading (S2187).
func TestRunCarveBriefNamesTheSpecCheckFindings(t *testing.T) {
	const first, second = "commit the promoted files when the draft ends early", "do not let a skipped pick use up a project's turn"
	h := specHarnessStatusReads(t, nil, "")
	h.runner.script = carveScript(carveReport)
	cfg := carveConfig(h, t)
	cfg.Findings = []string{first, second}
	if _, err := RunCarve(context.Background(), h.deps, cfg); err != nil {
		t.Fatal(err)
	}
	reqs := h.runner.requests()
	if len(reqs) != 1 {
		t.Fatalf("%d rounds, want 1", len(reqs))
	}
	// The prompt itself names the heading inside backticks, so the heading is
	// matched as a line of the brief.
	const heading = "\n## Spec check findings\n"
	for _, want := range []string{heading, first, second} {
		if !strings.Contains(reqs[0].Brief, want) {
			t.Errorf("the carve brief lacks %q", want)
		}
	}
	h = specHarnessStatusReads(t, nil, "")
	h.runner.script = carveScript(carveReport)
	if _, err := RunCarve(context.Background(), h.deps, carveConfig(h, t)); err != nil {
		t.Fatal(err)
	}
	if reqs := h.runner.requests(); len(reqs) != 1 || strings.Contains(reqs[0].Brief, heading) {
		t.Errorf("a carve with no findings names a findings section")
	}
}

func TestRunCarveRefusesARoleThatChangedTheTree(t *testing.T) {
	h := specHarnessStatusReads(t, nil, "", " M edited.go\n")
	h.runner.script = carveScript(carveReport)
	if got, err := RunCarve(context.Background(), h.deps, carveConfig(h, t)); !errors.Is(err, errCarveStatusChanged) || !strings.HasSuffix(err.Error(), ": changed edited.go") {
		t.Fatalf("a carve that changed the checkout: %+v, %v", got, err)
	}
}

func TestRunCarveKeepsAValidReportAfterADeniedCommand(t *testing.T) {
	denial := []runrec.DeniedCommand{{Tool: "Bash", Command: "slicer import --skeleton"}}
	h := specHarnessStatusReads(t, nil, "")
	h.runner.script = func(Request, int) (Result, error) {
		return Result{Exit: ExitOK, Report: carveReport, Denials: denial}, nil
	}
	got, err := RunCarve(context.Background(), h.deps, carveConfig(h, t))
	if err != nil || len(got) != 2 {
		t.Fatalf("%+v, %v", got, err)
	}
	if n := len(h.runner.requests()); n != 1 {
		t.Fatalf("%d rounds, want 1", n)
	}
	h = specHarnessStatusReads(t, nil, "")
	h.runner.script = func(Request, int) (Result, error) {
		return Result{Exit: ExitOK, Report: "Malformed report", Denials: denial}, nil
	}
	if _, err := RunCarve(context.Background(), h.deps, carveConfig(h, t)); err == nil || !strings.Contains(err.Error(), "permission denied: Bash: slicer import --skeleton") {
		t.Fatalf("malformed report error %v", err)
	}
	h = specHarnessStatusReads(t, nil, "")
	h.runner.script = func(Request, int) (Result, error) {
		return Result{Exit: ExitError, Report: carveReport, Denials: denial}, nil
	}
	if _, err := RunCarve(context.Background(), h.deps, carveConfig(h, t)); err == nil || !strings.Contains(err.Error(), "permission denied: Bash: slicer import --skeleton") {
		t.Fatalf("error exit error %v", err)
	}
	h = specHarnessStatusReads(t, nil, "", " M edited.go\n")
	h.runner.script = func(Request, int) (Result, error) {
		return Result{Exit: ExitOK, Report: carveReport, Denials: denial}, nil
	}
	if _, err := RunCarve(context.Background(), h.deps, carveConfig(h, t)); !errors.Is(err, errCarveStatusChanged) {
		t.Fatalf("changed tree error %v", err)
	}
}

func TestRunCarveRefusesAMovingHead(t *testing.T) {
	h := specHarnessHead(t, []clitest.Reply{{Stdout: "abc\n"}, {Stdout: "def\n"}})
	h.runner.script = carveScript(carveReport)
	if got, err := RunCarve(context.Background(), h.deps, carveConfig(h, t)); !errors.Is(err, errSpecMainMoved) {
		t.Fatalf("a carve while main moved: %+v, %v", got, err)
	}
}

func TestRunCarveFallsBackToTheNextRowWhenCreditsRunOut(t *testing.T) {
	h := specHarnessStatusReads(t, nil, "")
	h.runner.script = func(req Request, n int) (Result, error) {
		if req.Vendor == "claude" {
			return Result{Exit: ExitOutOfCredits}, nil
		}
		return Result{Exit: ExitOK, Report: carveReport}, nil
	}
	got, err := RunCarve(context.Background(), h.deps, carveConfig(h, t))
	if err != nil || len(got) != 2 {
		t.Fatalf("%+v, %v", got, err)
	}
	if reqs := h.runner.requests(); len(reqs) != 2 || reqs[1].Vendor != "codex" {
		t.Fatalf("requests: %+v", reqs)
	}
}

func TestCarveNamesAnUnclassifiedCause(t *testing.T) {
	h := specHarnessStatusReads(t, nil, "")
	h.runner.script = func(Request, int) (Result, error) {
		return Result{Exit: ExitUnclassified, Reason: "model missing"}, nil
	}
	if _, err := RunCarve(context.Background(), h.deps, carveConfig(h, t)); err == nil || !strings.Contains(err.Error(), "exited unclassified: model missing") {
		t.Fatalf("error %v", err)
	}
}

// FileSliver files one carved sliver under its parent at size S and effort 1
// (rule u6), then gives it the Files, Failing tests and Check sections.
func TestFileSliverAddsItUnderTheParentAtSizeSEffortOne(t *testing.T) {
	d, c, p := newSliceCapture(t)
	sl := CarvedSliver{Title: "Add the Parent field", Files: []string{"internal/a.go"}, Tests: []string{"a test"}, Checks: []string{"`go test ./...`"}}
	id, err := FileSliver(context.Background(), d, registry.Project{Name: "p", Path: c.Project.Path}, "S9", 1, sl, c.TempDir)
	if err != nil || id != "S184" {
		t.Fatalf("%q, %v", id, err)
	}
	calls, _ := os.ReadFile(p + ".calls")
	lines := strings.Split(strings.TrimSpace(string(calls)), "\n")
	if len(lines) != 2 || !strings.HasPrefix(lines[0], "add Add the Parent field --parent S9 ") || !strings.Contains(lines[0], "--size S") || !strings.Contains(lines[0], "--effort 1") || !strings.HasPrefix(lines[1], "promote S184 --file ") {
		t.Fatalf("calls: %q", lines)
	}
	b, _ := os.ReadFile(p)
	for _, want := range []string{"## Add the Parent field\n", "### Why\n\nA sliver of S9", "### Files\n\n- `internal/a.go`\n", "### Failing tests\n\n- a test\n", "### Check\n\n- `go test ./...`\n"} {
		if !strings.Contains(string(b), want) {
			t.Errorf("outline lacks %q:\n%s", want, b)
		}
	}
}
