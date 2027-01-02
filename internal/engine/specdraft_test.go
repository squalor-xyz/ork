// SPDX-License-Identifier: GPL-3.0-or-later

package engine

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/squalor-xyz/ork/internal/adjcli"
	"github.com/squalor-xyz/ork/internal/clitest"
	"github.com/squalor-xyz/ork/internal/registry"
	"github.com/squalor-xyz/ork/internal/runrec"
)

const draftReport = `## Section Why
Why text, first line.

Second paragraph.

## Section Files
- ` + "`internal/a/a.go` (new)" + `

## Section Failing tests
- ` + "`TestA`" + `: a asserts b.

## Section Implement
1. Do it.

### Detail
A level-three heading stays inside the section.

## Section Check
unchanged

## Owner needed
none
`

func draftNames(secs []SpecDraftSection) []string {
	var out []string
	for _, s := range secs {
		out = append(out, s.Name)
	}
	return out
}

func TestSpecDraftReportParsesOneBlockPerSection(t *testing.T) {
	d, err := ParseSpecDraft(draftReport)
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"Why", "Files", "Failing tests", "Implement", "Check"}; !reflect.DeepEqual(draftNames(d.Sections), want) {
		t.Fatalf("sections %v, want %v", draftNames(d.Sections), want)
	}
	if got := d.Sections[0].Text; got != "Why text, first line.\n\nSecond paragraph." {
		t.Errorf("Why text %q", got)
	}
	if got := d.Sections[3].Text; !strings.Contains(got, "### Detail") || !strings.HasPrefix(got, "1. Do it.") {
		t.Errorf("Implement text %q", got)
	}
	if !d.Sections[4].Unchanged || d.Sections[4].Text != "" {
		t.Errorf("Check should be unchanged: %+v", d.Sections[4])
	}
	if d.Sections[0].Unchanged {
		t.Errorf("Why is not unchanged: %+v", d.Sections[0])
	}
	if d.OwnerNeeded != "" {
		t.Errorf("owner needed %q, want none", d.OwnerNeeded)
	}

	// The section name is read without regard to case, and the Owner needed
	// text of the role comes back for the owner.
	withOwner := strings.Replace(draftReport, "## Section Why", "## Section why", 1)
	withOwner = strings.Replace(withOwner, "## Owner needed\nnone", "## Owner needed\nQuestion: Which?\nOptions:\n1. a: A\n2. b: B\nRecommend: 1 - because", 1)
	d, err = ParseSpecDraft(withOwner)
	if err != nil || d.Sections[0].Name != "Why" || !strings.HasPrefix(d.OwnerNeeded, "Question: Which?") {
		t.Fatalf("case and owner text: %+v, %v", d, err)
	}

	for _, tc := range []struct {
		name, text, want string
	}{
		{"unknown section", strings.Replace(draftReport, "## Section Check", "## Section Checks", 1), "Checks"},
		{"missing block", strings.Replace(draftReport, "## Section Check\nunchanged\n\n", "", 1), "no block for Check"},
		{"two blocks", draftReport + "\n## Section Why\nagain\n", "two blocks for Why"},
		{"no owner needed", strings.Replace(draftReport, "## Owner needed\nnone\n", "", 1), "Owner needed"},
		{"empty block", strings.Replace(draftReport, "- `TestA`: a asserts b.\n", "", 1), "Failing tests: empty"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := ParseSpecDraft(tc.text)
			var shape *ShapeError
			if !errors.As(err, &shape) || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("want a shape error naming %q, got %v", tc.want, err)
			}
		})
	}
}

// TestParseSpecDraftReadsSizeAndEffort: the optional Estimate block gives the
// draft's size and effort. No block gives empty values and no error, and a size
// other than S, M or L, or an effort other than 1, 2 or 3, is a shape problem
// (S2177).
func TestParseSpecDraftReadsSizeAndEffort(t *testing.T) {
	withEstimate := strings.Replace(draftReport, "## Owner needed", "## Estimate\nSize: M\nEffort: 2\n\n## Owner needed", 1)
	d, err := ParseSpecDraft(withEstimate)
	if err != nil {
		t.Fatalf("estimate block: %v", err)
	}
	if d.Size != "M" || d.Effort != 2 {
		t.Errorf("size %q, effort %d; want M and 2", d.Size, d.Effort)
	}
	d, err = ParseSpecDraft(draftReport)
	if err != nil {
		t.Fatalf("no estimate block: %v", err)
	}
	if d.Size != "" || d.Effort != 0 {
		t.Errorf("no block: size %q, effort %d; want empty", d.Size, d.Effort)
	}
	for _, tc := range []struct{ name, block, want string }{
		{"size", "Size: XL\nEffort: 2", "XL"},
		{"effort", "Size: S\nEffort: 4", "4"},
		{"no size line", "Effort: 2", `no "Size:" line`},
		{"no effort line", "Size: S", `no "Effort:" line`},
		{"bullets", "- Size: S\n- Effort: 1", `no "Size:" line`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			text := strings.Replace(draftReport, "## Owner needed", "## Estimate\n"+tc.block+"\n\n## Owner needed", 1)
			_, err := ParseSpecDraft(text)
			var shape *ShapeError
			if !errors.As(err, &shape) || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("want a shape error naming %q, got %v", tc.want, err)
			}
		})
	}
}

// S341: the draft's read-only error names the paths that changed, and still
// is errDraftTreeChanged.
func TestSpecDraftTreeChangeNamesThePaths(t *testing.T) {
	h := specHarnessStatusReads(t, nil, "", "", "?? src/a.py\n")
	h.runner.script = func(Request, int) (Result, error) {
		return Result{Exit: ExitOK, Report: draftReport}, nil
	}
	cfg := SpecDraftConfig{Project: h.proj, Item: "S10", Dir: t.TempDir(), Lineup: []runrec.LineupEntry{{Vendor: "claude", Model: "sonnet", Effort: "high"}}}
	_, err := RunSpecDraft(context.Background(), h.deps, cfg)
	if !errors.Is(err, errDraftTreeChanged) || !strings.HasSuffix(err.Error(), ": changed src/a.py") {
		t.Fatalf("error %v", err)
	}
}

// realRepoDraftConfig is the draft of S10 in the project of a specRepoHarness,
// with one claude row in the lineup.
func realRepoDraftConfig(h *harness, t *testing.T) SpecDraftConfig {
	return SpecDraftConfig{Project: h.proj, Item: "S10", Dir: t.TempDir(), Lineup: []runrec.LineupEntry{{Vendor: "claude", Model: "sonnet", Effort: "high"}}}
}

// S1474 (adj 901, specs.readonly-adj-and-head-change = both): a commit on main
// that touches only the project's tracking files, with the drafted spec
// unchanged, is not main moving, so the draft takes one round.
func TestSpecDraftIgnoresATrackingOnlyCommitOnMain(t *testing.T) {
	h := specAdjRepoHarness(t)
	writeFile(t, filepath.Join(h.P, "b", ".slicer", "log.jsonl"), "{}\n{}\n")
	h.runner.script = func(req Request, n int) (Result, error) {
		if n == 0 {
			writeFile(t, filepath.Join(h.P, "b", "decisions", "0874-y.md"), "# decided\n")
			specRepoCommit(t, h.P, "b/.slicer/log.jsonl", "b/decisions/0874-y.md")
		}
		return Result{Exit: ExitOK, Report: draftReport}, nil
	}
	res, err := RunSpecDraft(context.Background(), h.deps, realRepoDraftConfig(h, t))
	if err != nil || res == nil {
		t.Fatalf("a tracking-only commit failed the draft: %v", err)
	}
	if n := len(h.runner.requests()); n != 1 {
		t.Errorf("%d role rounds, want 1 (no retry)", n)
	}
}

// S1474 (adj 1253): a move of main that is not tracking-only redrafts once on
// the new main, as a fresh request, and the draft is of the spec as it reads then.
func TestSpecDraftRetriesOnceWhenMainMoved(t *testing.T) {
	h := specAdjRepoHarness(t, func(root string) clitest.Route {
		return clitest.Route{Tool: "slicer", Args: []string{"show", "S10", "--json", "--lean", "--root", root},
			Seq: []clitest.Reply{{Stdout: specSliceJSON("S10", "ten")}, {Stdout: specSliceJSON("S10", "ten, edited")}}}
	})
	h.runner.script = func(req Request, n int) (Result, error) {
		if n == 0 {
			writeFile(t, filepath.Join(h.P, "b", "src", "a.go"), "package a\n")
			specRepoCommit(t, h.P, "b/src/a.go")
		}
		return Result{Exit: ExitOK, Session: "sess", Report: draftReport}, nil
	}
	res, err := RunSpecDraft(context.Background(), h.deps, realRepoDraftConfig(h, t))
	if err != nil || res == nil {
		t.Fatalf("the redraft failed: %v", err)
	}
	reqs := h.runner.requests()
	if len(reqs) != 2 {
		t.Fatalf("%d role rounds, want 2", len(reqs))
	}
	if reqs[1].Resume != "" {
		t.Errorf("the redraft resumed %q, want a fresh request", reqs[1].Resume)
	}
	want, err := SpecFingerprint([]byte(specSliceJSON("S10", "ten, edited")))
	if err != nil || res.Fingerprint != want {
		t.Errorf("fingerprint %q, want the edited spec's %q (%v)", res.Fingerprint, want, err)
	}
}

// S1474: a second move of main during the redraft fails the draft, and the
// error still counts as main moving for the spec-ahead step (adj 1253).
func TestSpecDraftStopsWhenMainMovesAgainOnItsRetry(t *testing.T) {
	h := specAdjRepoHarness(t)
	h.runner.script = func(req Request, n int) (Result, error) {
		writeFile(t, filepath.Join(h.P, "b", "src", "a.go"), fmt.Sprintf("package a // %d\n", n))
		specRepoCommit(t, h.P, "b/src/a.go")
		return Result{Exit: ExitOK, Report: draftReport}, nil
	}
	res, err := RunSpecDraft(context.Background(), h.deps, realRepoDraftConfig(h, t))
	if err == nil || res != nil || !IsSpecMainMoved(err) || !strings.Contains(err.Error(), "main moved during the draft of S10 and again on its retry") {
		t.Fatalf("result %+v, error %v", res, err)
	}
	if n := len(h.runner.requests()); n != 2 {
		t.Errorf("%d role rounds, want 2", n)
	}
}

// S1474: a tracking-only commit that changes the drafted spec is main moving,
// so the draft redrafts and returns the edited spec.
func TestSpecDraftRetriesWhenATrackingCommitChangesTheDraftedSpec(t *testing.T) {
	h := specAdjRepoHarness(t, func(root string) clitest.Route {
		return clitest.Route{Tool: "slicer", Args: []string{"show", "S10", "--json", "--lean", "--root", root},
			Seq: []clitest.Reply{{Stdout: specSliceJSON("S10", "ten")}, {Stdout: specSliceJSON("S10", "ten, edited")}}}
	})
	h.runner.script = func(req Request, n int) (Result, error) {
		if n == 0 {
			writeFile(t, filepath.Join(h.P, "b", ".slicer", "log.jsonl"), "{}\n{}\n")
			specRepoCommit(t, h.P, "b/.slicer/log.jsonl")
		}
		return Result{Exit: ExitOK, Report: draftReport}, nil
	}
	res, err := RunSpecDraft(context.Background(), h.deps, realRepoDraftConfig(h, t))
	if err != nil || res == nil {
		t.Fatalf("the redraft failed: %v", err)
	}
	if n := len(h.runner.requests()); n != 2 {
		t.Errorf("%d role rounds, want 2 (the spec changed with the commit)", n)
	}
	want, err := SpecFingerprint([]byte(specSliceJSON("S10", "ten, edited")))
	if err != nil || res.Fingerprint != want {
		t.Errorf("fingerprint %q, want the edited spec's %q (%v)", res.Fingerprint, want, err)
	}
}

// S1474: a tracking-only commit keeps the read-only check. A file the round
// leaves uncommitted outside the tracking folders still fails the draft, and
// the error names it.
func TestSpecDraftTrackingCommitKeepsTheReadOnlyCheck(t *testing.T) {
	h := specAdjRepoHarness(t)
	h.runner.script = func(req Request, n int) (Result, error) {
		if n == 0 {
			writeFile(t, filepath.Join(h.P, "b", ".slicer", "log.jsonl"), "{}\n{}\n")
			specRepoCommit(t, h.P, "b/.slicer/log.jsonl")
			writeFile(t, filepath.Join(h.P, "b", "notes.txt"), "notes\n")
		}
		return Result{Exit: ExitOK, Report: draftReport}, nil
	}
	_, err := RunSpecDraft(context.Background(), h.deps, realRepoDraftConfig(h, t))
	if !errors.Is(err, errDraftTreeChanged) || !strings.HasSuffix(err.Error(), ": changed b/notes.txt") {
		t.Fatalf("error %v", err)
	}
	if n := len(h.runner.requests()); n != 1 {
		t.Errorf("%d role rounds, want 1", n)
	}
}

// S1474: after a tracking-only commit the resume guard still applies, so a
// malformed report resumes the role's own session.
func TestSpecDraftResumesAcrossATrackingOnlyCommit(t *testing.T) {
	h := specAdjRepoHarness(t)
	h.runner.script = func(req Request, n int) (Result, error) {
		if n == 0 {
			writeFile(t, filepath.Join(h.P, "b", "decisions", "0875-z.md"), "# decided\n")
			specRepoCommit(t, h.P, "b/decisions/0875-z.md")
			return Result{Exit: ExitOK, Session: "sess", Report: "Malformed report"}, nil
		}
		return Result{Exit: ExitOK, Session: "sess", Report: draftReport}, nil
	}
	res, err := RunSpecDraft(context.Background(), h.deps, realRepoDraftConfig(h, t))
	if err != nil || res == nil {
		t.Fatalf("resumed draft failed: %v", err)
	}
	reqs := h.runner.requests()
	if len(reqs) != 2 || reqs[1].Resume != "sess" {
		t.Fatalf("%d rounds, second resumes %q; want 2, resuming sess", len(reqs), reqs[len(reqs)-1].Resume)
	}
}

// S1931: a draft whose Files block would leave a slice with no Files text
// empty is a shape error, resumed once and then refused.
func TestSpecDraftRefusesADraftThatLeavesFilesEmpty(t *testing.T) {
	filesReport := func(block string) string {
		return strings.Replace(draftReport, "- `internal/a/a.go` (new)", block, 1)
	}
	run := func(t *testing.T, h *harness, reports ...string) (*SpecDraftResult, error) {
		t.Helper()
		h.runner.script = func(_ Request, n int) (Result, error) {
			report := reports[min(n, len(reports)-1)]
			return Result{Exit: ExitOK, Session: "sess", Report: report}, nil
		}
		return RunSpecDraft(context.Background(), h.deps, SpecDraftConfig{Project: h.proj, Item: "S10", Dir: t.TempDir(), Lineup: []runrec.LineupEntry{{Vendor: "claude", Model: "sonnet", Effort: "high"}}})
	}
	refused := func(t *testing.T, name string, reports ...string) {
		t.Helper()
		h := specHarness(t)
		res, err := run(t, h, reports...)
		if res != nil || err == nil {
			t.Fatalf("%s: res %v err %v, want refusal", name, res, err)
		}
		var shape *ShapeError
		if !errors.As(err, &shape) || !strings.Contains(err.Error(), "Files:") {
			t.Fatalf("%s: want a shape error naming Files, got %v", name, err)
		}
		if n := len(h.runner.requests()); n != 2 {
			t.Fatalf("%s: %d rounds, want 2", name, n)
		}
	}
	refused(t, "unchanged", filesReport("unchanged"))
	refused(t, "no path", filesReport("The files are in the engine."))
	h := specHarness(t)
	res, err := run(t, h, filesReport("- `internal/a/gone.go`"))
	var shape *ShapeError
	if res != nil || !errors.As(err, &shape) || !strings.Contains(err.Error(), "Files:") || !strings.Contains(err.Error(), "internal/a/gone.go") {
		t.Fatalf("gone path: res %v err %v, want a Files shape error naming the path", res, err)
	}
	if n := len(h.runner.requests()); n != 2 {
		t.Fatalf("gone path: %d rounds, want 2", n)
	}

	h = specHarness(t)
	res, err = run(t, h, filesReport("- `internal/a/a.go` (new)\n- internal/a/malformed.go"))
	var malformed *ShapeError
	if res != nil || !errors.As(err, &malformed) || !strings.Contains(err.Error(), "Files:") || !strings.Contains(err.Error(), "internal/a/malformed.go") {
		t.Fatalf("malformed bullet: res %v err %v, want a Files shape error naming the malformed bullet", res, err)
	}
	if n := len(h.runner.requests()); n != 2 {
		t.Fatalf("malformed bullet: %d rounds, want 2", n)
	}

	// A first round refused for unchanged Files passes on the resumed round,
	// and the resume brief names Files.
	h = specHarness(t)
	res, err = run(t, h, filesReport("unchanged"), filesReport("- `internal/a/a.go` (new)"))
	if err != nil || res == nil {
		t.Fatalf("resumed draft: res %v err %v", res, err)
	}
	reqs := h.runner.requests()
	if len(reqs) != 2 || reqs[1].Resume != "sess" || !strings.Contains(reqs[1].Brief, "Files:") {
		t.Fatalf("resume: %+v", reqs)
	}

	// A slice whose Files section already holds text keeps it with unchanged.
	raw := `{"id":"S10","slice":{"id":"S10","sections":[{"heading":"Why","body":"why"},{"heading":"Files","body":"- ` + "`internal/a/a.go`" + `"}]}}`
	h = specHarnessRoutes(t, []clitest.Route{{Tool: "slicer", Args: []string{"show", "S10"}, Prefix: true, Stdout: raw}}, nil, "", "", "")
	res, err = run(t, h, filesReport("unchanged"))
	if err != nil || res == nil {
		t.Fatalf("existing Files: res %v err %v", res, err)
	}
	if n := len(h.runner.requests()); n != 1 {
		t.Fatalf("existing Files: %d rounds, want 1", n)
	}
}

// S1474: the redraft keeps the vendors that ran out of credits out of the
// lineup, also when the round that ran out moved main, and it fails with the
// credits error when no row is left to run. The claude row runs once.
func TestSpecDraftRetrySkipsAVendorOutOfCredits(t *testing.T) {
	for _, tc := range []struct {
		name    string
		vendors []string
		moveOn  string // the vendor whose first round commits a file, moving main
		rounds  int    // role rounds the draft runs
		fails   bool
	}{
		{"a later row moves main", []string{"claude", "codex"}, "codex", 3, false},
		{"the row that ran out moves main", []string{"claude", "codex"}, "claude", 2, false},
		{"no row is left", []string{"claude"}, "claude", 1, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := specAdjRepoHarness(t)
			moved := false
			h.runner.script = func(req Request, n int) (Result, error) {
				if req.Vendor == tc.moveOn && !moved {
					moved = true
					writeFile(t, filepath.Join(h.P, "b", "src", "a.go"), fmt.Sprintf("package a // %d\n", n))
					specRepoCommit(t, h.P, "b/src/a.go")
				}
				if req.Vendor == "claude" {
					return Result{Exit: ExitOutOfCredits}, nil
				}
				return Result{Exit: ExitOK, Report: draftReport}, nil
			}
			cfg := realRepoDraftConfig(h, t)
			cfg.Lineup = nil
			for _, v := range tc.vendors {
				cfg.Lineup = append(cfg.Lineup, runrec.LineupEntry{Vendor: v, Model: "sonnet", Effort: "high"})
			}
			_, err := RunSpecDraft(context.Background(), h.deps, cfg)
			if tc.fails {
				if err == nil || IsSpecMainMoved(err) || !strings.Contains(err.Error(), "out of credits") {
					t.Fatalf("error %v, want the out-of-credits error", err)
				}
			} else if err != nil {
				t.Fatalf("the draft failed: %v", err)
			}
			reqs := h.runner.requests()
			if len(reqs) != tc.rounds {
				t.Fatalf("%d role rounds, want %d", len(reqs), tc.rounds)
			}
			claude := 0
			for _, r := range reqs {
				if r.Vendor == "claude" {
					claude++
				}
			}
			if claude != 1 {
				t.Errorf("the claude row ran %d times, want once", claude)
			}
		})
	}
}

// ork:passes-on-base
// S1474: with HEAD unmoved the draft compares the whole status, the project's
// own .slicer/ included, so an uncommitted tracking change by the role fails it.
func TestSpecDraftKeepsTheFullStatusWhenHeadIsUnmoved(t *testing.T) {
	h := specAdjRepoHarness(t)
	h.runner.script = func(req Request, n int) (Result, error) {
		writeFile(t, filepath.Join(h.P, "b", ".slicer", "log.jsonl"), "{}\n{}\n")
		return Result{Exit: ExitOK, Report: draftReport}, nil
	}
	_, err := RunSpecDraft(context.Background(), h.deps, realRepoDraftConfig(h, t))
	if !errors.Is(err, errDraftTreeChanged) || !strings.HasSuffix(err.Error(), ": changed b/.slicer/log.jsonl") {
		t.Fatalf("error %v", err)
	}
	if n := len(h.runner.requests()); n != 1 {
		t.Errorf("%d role rounds, want 1", n)
	}
}

func TestSpecDraftNamesAnUnclassifiedCause(t *testing.T) {
	h := specHarness(t)
	h.runner.script = func(Request, int) (Result, error) {
		return Result{Exit: ExitUnclassified, Reason: "model missing"}, nil
	}
	cfg := SpecDraftConfig{Project: h.proj, Item: "S10", Dir: t.TempDir(), Lineup: []runrec.LineupEntry{{Vendor: "claude", Model: "sonnet", Effort: "high"}}}
	if _, err := RunSpecDraft(context.Background(), h.deps, cfg); err == nil || !strings.Contains(err.Error(), "exited unclassified: model missing") {
		t.Fatalf("error %v", err)
	}
}

func TestSpecDraftShapeFailureKeepsTheReport(t *testing.T) {
	h := specHarness(t)
	malformed := strings.ReplaceAll(draftReport, "## Section ", "## ")
	h.runner.script = func(req Request, _ int) (Result, error) {
		if err := os.WriteFile(req.ReportPath, []byte(malformed), 0o600); err != nil {
			t.Fatal(err)
		}
		return Result{Exit: ExitOK, Session: "sess"}, nil
	}
	dir := t.TempDir()
	_, err := RunSpecDraft(context.Background(), h.deps, SpecDraftConfig{Project: h.proj, Item: "S10", Dir: dir, Lineup: []runrec.LineupEntry{{Vendor: "claude", Model: "sonnet", Effort: "high"}}})
	var shape *ShapeError
	if !errors.As(err, &shape) {
		t.Errorf("want ShapeError, got %v", err)
	}
	if err == nil || !strings.HasSuffix(err.Error(), "[report kept in "+filepath.Join(dir, "spec-draft-failed-2.md")+"]") {
		t.Errorf("error does not name second kept report: %v", err)
	}
	for _, name := range []string{"spec-draft-failed-1.md", "spec-draft-failed-2.md"} {
		got, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil || string(got) != malformed {
			t.Errorf("%s: report %q, error %v; want %q", name, got, err, malformed)
		}
	}
}

func TestSpecDraftShapeSuccessKeepsNoFailedReport(t *testing.T) {
	h := specHarness(t)
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "spec-draft-failed-1.md"), []byte("stale"), 0o600); err != nil {
		t.Fatal(err)
	}
	h.runner.script = func(Request, int) (Result, error) {
		return Result{Exit: ExitOK, Report: draftReport}, nil
	}
	_, err := RunSpecDraft(context.Background(), h.deps, SpecDraftConfig{Project: h.proj, Item: "S10", Dir: dir, Lineup: []runrec.LineupEntry{{Vendor: "claude", Model: "sonnet", Effort: "high"}}})
	if err != nil {
		t.Fatal(err)
	}
	if files, err := filepath.Glob(filepath.Join(dir, "spec-draft-failed-*.md")); err != nil || len(files) != 0 {
		t.Fatalf("failed reports %v, error %v; want none", files, err)
	}
}

func TestSpecDraftShapeRetryThatPassesKeepsNoFailedReport(t *testing.T) {
	h := specHarness(t)
	dir := t.TempDir()
	h.runner.script = func(req Request, _ int) (Result, error) {
		report := strings.ReplaceAll(draftReport, "## Section ", "## ")
		if req.Resume != "" {
			report = draftReport
		}
		return Result{Exit: ExitOK, Session: "sess", Report: report}, nil
	}
	_, err := RunSpecDraft(context.Background(), h.deps, SpecDraftConfig{Project: h.proj, Item: "S10", Dir: dir, Lineup: []runrec.LineupEntry{{Vendor: "claude", Model: "sonnet", Effort: "high"}}})
	if err != nil {
		t.Fatal(err)
	}
	if files, err := filepath.Glob(filepath.Join(dir, "spec-draft-failed-*.md")); err != nil || len(files) != 0 {
		t.Fatalf("failed reports %v, error %v; want none", files, err)
	}
}

func TestSpecDraftKeepsAValidReportAfterADeniedCommand(t *testing.T) {
	h := specHarness(t)
	h.runner.script = func(Request, int) (Result, error) {
		return Result{Exit: ExitOK, Session: "sess", Report: draftReport, Denials: []runrec.DeniedCommand{{Tool: "Bash", Command: "rg spec | head"}}}, nil
	}
	got, err := RunSpecDraft(context.Background(), h.deps, SpecDraftConfig{Project: h.proj, Item: "S10", Dir: t.TempDir(), Lineup: []runrec.LineupEntry{{Vendor: "claude", Model: "sonnet", Effort: "high"}}})
	if err != nil {
		t.Fatal(err)
	}
	want, err := ParseSpecDraft(draftReport)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got.Draft, want) {
		t.Fatalf("parsed draft %+v, want %+v", got.Draft, want)
	}
	if n := len(h.runner.requests()); n != 1 {
		t.Fatalf("%d rounds, want 1", n)
	}
}

func TestSpecDraftDenialResumeAsksForTheSectionBlocks(t *testing.T) {
	h := specHarness(t)
	h.runner.script = func(_ Request, n int) (Result, error) {
		res := Result{Exit: ExitOK, Session: "sess", Report: draftReport}
		if n == 0 {
			res.Report = strings.ReplaceAll(draftReport, "## Section ", "## ")
			res.Denials = []runrec.DeniedCommand{{Tool: "Bash", Command: "rg spec | head"}}
		}
		return res, nil
	}
	_, err := RunSpecDraft(context.Background(), h.deps, SpecDraftConfig{Project: h.proj, Item: "S10", Dir: t.TempDir(), Lineup: []runrec.LineupEntry{{Vendor: "claude", Model: "sonnet", Effort: "high"}}})
	if err != nil {
		t.Fatal(err)
	}
	reqs := h.runner.requests()
	if len(reqs) != 2 || reqs[1].Resume != "sess" {
		t.Fatalf("want two requests resuming sess: %+v", reqs)
	}
	brief := reqs[1].Brief
	for _, want := range []string{"Bash: rg spec | head", "## Section NAME", "Why, Files, Failing tests, Implement, Check", "## Owner needed"} {
		if !strings.Contains(brief, want) {
			t.Errorf("draft denial nudge lacks %q:\n%s", want, brief)
		}
	}
	for _, unwanted := range []string{"## Slice", "Ready", "Question:"} {
		if strings.Contains(brief, unwanted) {
			t.Errorf("draft denial nudge contains spec-check form %q:\n%s", unwanted, brief)
		}
	}
}

func TestSpecDraftShapeResumeAsksForEverySection(t *testing.T) {
	h := specHarness(t)
	malformed := strings.ReplaceAll(draftReport, "## Section ", "## ")
	h.runner.script = func(_ Request, n int) (Result, error) {
		report := malformed
		if n > 0 {
			report = draftReport
		}
		return Result{Exit: ExitOK, Session: "sess", Report: report}, nil
	}
	_, err := RunSpecDraft(context.Background(), h.deps, SpecDraftConfig{Project: h.proj, Item: "S10", Dir: t.TempDir(), Lineup: []runrec.LineupEntry{{Vendor: "claude", Model: "sonnet", Effort: "high"}}})
	if err != nil {
		t.Fatal(err)
	}
	reqs := h.runner.requests()
	if len(reqs) != 2 {
		t.Fatalf("want two requests, got %d", len(reqs))
	}
	_, shapeErr := ParseSpecDraft(malformed)
	for _, want := range []string{shapeErr.Error(), "every section again", "even when the earlier report was right", "ork reads only the resumed reply", "new text, or `unchanged`", "Why, Files, Failing tests, Implement, Check", "owner questions in the same reply"} {
		if !strings.Contains(reqs[1].Brief, want) {
			t.Errorf("draft shape nudge lacks %q:\n%s", want, reqs[1].Brief)
		}
	}
}

func TestSpecDraftDenialResumeThatSendsTheFullReportPasses(t *testing.T) {
	h := specHarness(t)
	dir := t.TempDir()
	h.runner.script = func(_ Request, n int) (Result, error) {
		res := Result{Exit: ExitOK, Session: "sess", Report: draftReport}
		if n == 0 {
			res.Report = strings.ReplaceAll(draftReport, "## Section ", "## ")
			res.Denials = []runrec.DeniedCommand{{Tool: "Bash", Command: "rg spec | head"}}
		}
		return res, nil
	}
	got, err := RunSpecDraft(context.Background(), h.deps, SpecDraftConfig{Project: h.proj, Item: "S10", Dir: dir, Lineup: []runrec.LineupEntry{{Vendor: "claude", Model: "sonnet", Effort: "high"}}})
	if err != nil {
		t.Fatal(err)
	}
	want, err := ParseSpecDraft(draftReport)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got.Draft, want) {
		t.Errorf("parsed draft %+v, want %+v", got.Draft, want)
	}
	if files, err := filepath.Glob(filepath.Join(dir, "spec-draft-failed-*.md")); err != nil || len(files) != 0 {
		t.Errorf("failed reports %v, error %v; want none", files, err)
	}
}

func TestSpecDraftShapeFailureDropsFailedReportsOfAnOldDraft(t *testing.T) {
	h := specHarness(t)
	dir := t.TempDir()
	stale := filepath.Join(dir, "spec-draft-failed-3.md")
	if err := os.WriteFile(stale, []byte("stale"), 0o600); err != nil {
		t.Fatal(err)
	}
	h.runner.script = func(Request, int) (Result, error) {
		return Result{Exit: ExitOK, Session: "sess", Report: strings.ReplaceAll(draftReport, "## Section ", "## ")}, nil
	}
	_, err := RunSpecDraft(context.Background(), h.deps, SpecDraftConfig{Project: h.proj, Item: "S10", Dir: dir, Lineup: []runrec.LineupEntry{{Vendor: "claude", Model: "sonnet", Effort: "high"}}})
	if err == nil {
		t.Error("want shape failure")
	}
	if _, err := os.Stat(stale); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("stale report remains: %v", err)
	}
}

func TestCheckDraftCheckFlagsAMissingPathArgument(t *testing.T) {
	tree := t.TempDir()
	sections := []SpecDraftSection{{Name: "Check", Text: "- `gofmt -l ./roles`"}}
	want := []SpecDraftProblem{{Section: "Check", Message: `Check entry "gofmt -l ./roles": path argument "./roles" does not exist in the worktree`}}
	if got := CheckDraftCheck(tree, sections, nil); !reflect.DeepEqual(got, want) {
		t.Fatalf("problems %+v, want %+v", got, want)
	}
	sections = append(sections, SpecDraftSection{Name: "Files", Text: "- `roles/x.go` (new)"})
	if got := CheckDraftCheck(tree, sections, nil); len(got) != 0 {
		t.Fatalf("Files parent problems %+v", got)
	}
}

func TestCheckDraftCheckAllowsAMissingRendersPath(t *testing.T) {
	tree := t.TempDir()
	if err := os.MkdirAll(filepath.Join(tree, "internal", "tui"), 0o755); err != nil {
		t.Fatal(err)
	}
	command := "go -C DIR test -run TestRenderTUIViews ./internal/tui -renders DIR/.scratch/renders -render-fixture running-landing-wait"
	t.Run("tui", func(t *testing.T) {
		sections := []SpecDraftSection{{Name: "Check", Text: "- `" + command + "`"}}
		if got := CheckDraftCheck(tree, sections, nil); len(got) != 0 {
			t.Fatalf("problems %+v, want none", got)
		}
	})
	t.Run("render-fixture", func(t *testing.T) {
		fixture := "go test -run TestRenderTUIViews ./internal/tui -render-fixture ./scratch/out"
		sections := []SpecDraftSection{{Name: "Check", Text: "- `" + fixture + "`"}}
		want := []SpecDraftProblem{{Section: "Check", Message: `Check entry "` + fixture + `": path argument "./scratch/out" does not exist in the worktree`}}
		if got := CheckDraftCheck(tree, sections, nil); !reflect.DeepEqual(got, want) {
			t.Fatalf("problems %+v, want %+v", got, want)
		}
	})
}

func TestCheckDraftCheckFlagsASecondCommandOutsideTheBackticks(t *testing.T) {
	tree := t.TempDir()
	sections := []SpecDraftSection{{Name: "Check", Text: "- `go test ./...` exits 0, go vet ./... prints nothing"}}
	want := []SpecDraftProblem{{Section: "Check", Message: `Check entry "go test ./...": text outside the backticks names a second command "go vet"; put each command in its own backticked entry`}}
	if got := CheckDraftCheck(tree, sections, nil); !reflect.DeepEqual(got, want) {
		t.Fatalf("problems %+v, want %+v", got, want)
	}
	split := []SpecDraftSection{{Name: "Check", Text: "- `go test ./...` exits 0\n- `go vet ./...` prints nothing"}}
	if got := CheckDraftCheck(tree, split, nil); len(got) != 0 {
		t.Fatalf("separate entries gave problems %+v", got)
	}
	unchanged := []SpecDraftSection{{Name: "Check", Text: "unchanged"}}
	if got := CheckDraftCheck(tree, unchanged, nil); len(got) != 0 {
		t.Fatalf("unchanged Check gave problems %+v", got)
	}
}

// TestCheckDraftCheckWarnsOnRewrapPhrase: the draft check gives the rewrap
// warning of SliceCheckCommandWarnings for a changed Check entry, and reads the
// Implement text from a changed Implement section, else from the slice (S1312).
func TestCheckDraftCheckWarnsOnRewrapPhrase(t *testing.T) {
	stubCommandsOnPATH(t, "rg")
	tree := t.TempDir()
	if err := os.MkdirAll(filepath.Join(tree, "docs"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(tree, "docs", "design.md"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	const command = "rg -n 'a cited name adj does not find' docs/design.md"
	const rewrap = "Rewrap the paragraph's last lines."
	raw, err := json.Marshal(map[string]any{"slice": map[string]any{"sections": []map[string]string{
		{"heading": "Implement", "body": rewrap}, {"heading": "Check", "body": "- `" + command + "`"},
	}}})
	if err != nil {
		t.Fatal(err)
	}
	check := SpecDraftSection{Name: "Check", Text: "- `" + command + "`"}
	want := []SpecDraftProblem{{Section: "Check", Advisory: true, Message: fmt.Sprintf(`Check entry %q: Implement says to rewrap, and a single-line phrase can split across lines; match one word, or use rg -U with \s+ between the words.`, command)}}
	t.Run("changed Implement", func(t *testing.T) {
		sections := []SpecDraftSection{{Name: "Implement", Text: rewrap}, check}
		if got := CheckDraftCheck(tree, sections, nil); !reflect.DeepEqual(got, want) {
			t.Fatalf("problems %+v, want %+v", got, want)
		}
	})
	t.Run("unchanged Implement uses the slice", func(t *testing.T) {
		sections := []SpecDraftSection{{Name: "Implement", Unchanged: true}, check}
		if got := CheckDraftCheck(tree, sections, raw); !reflect.DeepEqual(got, want) {
			t.Fatalf("problems %+v, want %+v", got, want)
		}
	})
	t.Run("changed Implement without rewrap overrides the slice", func(t *testing.T) {
		sections := []SpecDraftSection{{Name: "Implement", Text: "Run the check."}, check}
		if got := CheckDraftCheck(tree, sections, raw); len(got) != 0 {
			t.Fatalf("problems %+v, want none", got)
		}
	})
}

// TestCheckDraftCheckWarnsOnWrappedCount: a changed Check entry that counts a
// phrase with rg gives the wrapped count warning as an advisory problem (S1424).
func TestCheckDraftCheckWarnsOnWrappedCount(t *testing.T) {
	stubCommandsOnPATH(t, "rg")
	tree := t.TempDir()
	if err := os.MkdirAll(filepath.Join(tree, "docs"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(tree, "docs", "design.md"), []byte("Intro.\nno _, capitals\nor spaces.\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	const command = "rg -c 'no _, capitals or spaces' docs"
	sections := []SpecDraftSection{{Name: "Check", Text: "- `" + command + "`"}}
	want := []SpecDraftProblem{{Section: "Check", Advisory: true, Message: fmt.Sprintf(`Check entry %q: the phrase is wrapped across lines in 1 .md file(s), first docs/design.md:2, so this count misses it there; match one word, or use rg -U with \s+ between the words.`, command)}}
	if got := CheckDraftCheck(tree, sections, nil); !reflect.DeepEqual(got, want) {
		t.Fatalf("problems %+v, want %+v", got, want)
	}
}

func TestSpecDraftRefusesACheckEntryThatIsNotACommand(t *testing.T) {
	for _, tc := range specDraftCheckCases() {
		t.Run(tc.name, func(t *testing.T) {
			got, _, _ := runDraftCheckCase(t, tc)
			assertDraftCheckCase(t, got, tc)
		})
	}
}

func TestSpecDraftRefusesAFilesPathThatDoesNotExist(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "internal", "a"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "internal", "a", "a.go"), []byte("package a\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	files := strings.Join([]string{
		"- `internal/a/a.go`",
		"- `internal/a/a.go:3-9` (an anchor is not part of the path)",
		"- `internal/a/gone.go`",
		"- `internal/a/gone.go:3` (`Gone` (new))",
		"- `internal/a/fresh.go` (new)",
		"- `internal/a/fresh2.go`  (new)",
		"- not a path line",
		"- `../outside.go`",
	}, "\n")
	secs := []SpecDraftSection{
		{Name: "Why", Text: "- `internal/a/missing.go` is a list line, but the Why section is not checked."},
		{Name: "Files", Text: files},
		{Name: "Check", Unchanged: true},
	}
	got := CheckDraftFiles(root, secs)
	want := []SpecDraftProblem{
		{Section: "Files", Message: "`internal/a/gone.go` is not in the checkout; mark a new file `(new)`"},
		{Section: "Files", Message: "`internal/a/gone.go` is not in the checkout; mark a new file `(new)`"},
		{Section: "Files", Message: "`../outside.go` is outside the checkout"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("problems %+v, want %+v", got, want)
	}
	// An unchanged Files section is the slice's own text, so it is not checked.
	secs[1] = SpecDraftSection{Name: "Files", Unchanged: true, Text: "- `internal/a/gone.go`"}
	if got := CheckDraftFiles(root, secs); len(got) != 0 {
		t.Fatalf("unchanged Files: %+v", got)
	}
}

// S730: a draft made with the owner's answers carries them in the role's brief.
func TestSpecDraftBriefCarriesOwnerAnswers(t *testing.T) {
	brief := func(answers []FiledAnswer) string {
		h := specHarness(t)
		h.runner.script = func(Request, int) (Result, error) {
			return Result{Exit: ExitOK, Report: draftReport}, nil
		}
		_, err := RunSpecDraft(context.Background(), h.deps, SpecDraftConfig{Project: h.proj, Item: "S10", Dir: t.TempDir(), Answers: answers,
			Lineup: []runrec.LineupEntry{{Vendor: "claude", Model: "sonnet", Effort: "high"}}})
		if err != nil {
			t.Fatal(err)
		}
		reqs := h.runner.requests()
		if len(reqs) != 1 {
			t.Fatalf("%d role rounds, want 1", len(reqs))
		}
		// The role prompt names the section too; look in the brief after it.
		_, body, ok := strings.Cut(reqs[0].Brief, "\n# Brief\n")
		if !ok {
			t.Fatal("the brief has no # Brief marker")
		}
		return body
	}

	got := brief([]FiledAnswer{
		{Title: "Which store holds the index?", Key: "cache.index-store", Answer: "memory: rebuilt at each start", ID: 42},
		{Title: "What names the flag?", Answer: "--extra"},
		{Title: "Which path?", Key: "cli.path", Answer: "free text"},
	})
	before, section, ok := strings.Cut(got, "\n## Owner answers\n")
	if !ok || !strings.Contains(before, "\n## Spec draft\n") {
		t.Fatalf("the Owner answers section must follow the Spec draft section:\n%s", got)
	}
	section, _, _ = strings.Cut(section, "\n## ")
	for _, want := range []string{
		"Which store holds the index? -> memory: rebuilt at each start [cache.index-store, adj 42]",
		"What names the flag? -> --extra",
		"Which path? -> free text [cli.path]",
		"settled",
	} {
		if !strings.Contains(section, want) {
			t.Errorf("Owner answers lacks %q:\n%s", want, section)
		}
	}
	if strings.Contains(section, "What names the flag? -> --extra [") {
		t.Errorf("an unkeyed answer has no key or record:\n%s", section)
	}

	for name, none := range map[string][]FiledAnswer{"nil": nil, "empty": {}} {
		if b := brief(none); strings.Contains(b, "Owner answers") {
			t.Errorf("%s answers: the brief has an Owner answers section:\n%s", name, b)
		}
	}
}

// S720 (adj 748, adj 749): the draft's Owner needed text is checked against
// adj for each proposed Decision key.

const adjNoRecord = `{"decided":[],"open":[],"closed":[]}`

// adjHolds is what `adj check KEY --json` prints for a key held in state.
func adjHolds(state string, id int, key string) string {
	groups := map[string]string{"decided": "[]", "open": "[]", "closed": "[]"}
	groups[state] = fmt.Sprintf(`[{"id":%d,"key":%q}]`, id, key)
	return `{"decided":` + groups["decided"] + `,"open":` + groups["open"] + `,"closed":` + groups["closed"] + `}`
}

func adjCheckRoute(key, stdout string) clitest.Route {
	return clitest.Route{Tool: "adj", Args: []string{"check", key, "--json"}, Prefix: true, Stdout: stdout}
}

// keyedQuestion is one question block that ends with its Decision key line.
func keyedQuestion(key string) string {
	return "Question: Which flag?\nOptions:\n1. A: first\n2. B: second\nRecommend: 1 - simple\nDecision key: " + key
}

func keyDraftReport(owner string) string {
	return strings.Replace(draftReport, "## Owner needed\nnone\n", "## Owner needed\n"+owner+"\n", 1)
}

func keyDraftHarness(t *testing.T, adj bool, routes ...clitest.Route) *harness {
	t.Helper()
	h := specHarnessRoutes(t, routes, nil, "", "", "")
	h.deps.Adj = adjcli.Client{Bin: h.fake.Bin("adj")}
	h.proj.Adj = adj
	return h
}

func runKeyDraft(t *testing.T, h *harness, owner string) (*SpecDraft, string) {
	t.Helper()
	dir := t.TempDir()
	h.runner.script = func(Request, int) (Result, error) {
		return Result{Exit: ExitOK, Report: keyDraftReport(owner)}, nil
	}
	got, err := RunSpecDraft(context.Background(), h.deps, SpecDraftConfig{Project: h.proj, Item: "S10", Dir: dir, Lineup: []runrec.LineupEntry{{Vendor: "claude", Model: "sonnet", Effort: "high"}}})
	if err != nil {
		t.Fatal(err)
	}
	return got.Draft, dir
}

// adjKeysChecked lists the key of each `adj check` call, in order.
func adjKeysChecked(h *harness) []string {
	var keys []string
	for _, a := range h.calls("adj", "check") {
		keys = append(keys, a[1])
	}
	return keys
}

func TestSpecDraftNamesATakenDecisionKey(t *testing.T) {
	const key = "ui.render-fixture-select"
	for _, tc := range []struct {
		state string
		id    int
	}{{"decided", 542}, {"open", 42}, {"closed", 7}} {
		t.Run(tc.state, func(t *testing.T) {
			h := keyDraftHarness(t, true,
				adjCheckRoute(key, adjHolds(tc.state, tc.id, key)),
				adjCheckRoute(key+"-2", adjNoRecord))
			got, _ := runKeyDraft(t, h, keyedQuestion(key))
			want := keyedQuestion(key+"-2") + fmt.Sprintf("\nadj check %s: %s as adj %d; proposed key %s-2.", key, tc.state, tc.id, key)
			if got.OwnerNeeded != want {
				t.Fatalf("owner text:\n%s\nwant:\n%s", got.OwnerNeeded, want)
			}
		})
	}
}

func TestSpecDraftProposesTheFirstFreeKey(t *testing.T) {
	const key = "ui.render-fixture-select"
	h := keyDraftHarness(t, true,
		adjCheckRoute(key, adjHolds("decided", 542, key)),
		adjCheckRoute(key+"-2", adjHolds("open", 600, key+"-2")),
		adjCheckRoute(key+"-3", adjNoRecord))
	got, _ := runKeyDraft(t, h, keyedQuestion(key))
	if want := keyedQuestion(key+"-3") + "\nadj check " + key + ": decided as adj 542; proposed key " + key + "-3."; got.OwnerNeeded != want {
		t.Fatalf("owner text:\n%s\nwant:\n%s", got.OwnerNeeded, want)
	}
	if want := []string{key, key + "-2", key + "-3"}; !reflect.DeepEqual(adjKeysChecked(h), want) {
		t.Fatalf("adj check calls %v, want %v", adjKeysChecked(h), want)
	}
}

func TestSpecDraftStopsLookingForAFreeKeyAtNine(t *testing.T) {
	const key = "ui.render-fixture-select"
	routes := []clitest.Route{adjCheckRoute(key, adjHolds("decided", 542, key))}
	for n := 2; n <= 10; n++ {
		k := fmt.Sprintf("%s-%d", key, n)
		routes = append(routes, adjCheckRoute(k, adjHolds("decided", 600+n, k)))
	}
	h := keyDraftHarness(t, true, routes...)
	got, _ := runKeyDraft(t, h, keyedQuestion(key))
	want := keyedQuestion(key) + "\nadj check " + key + ": decided as adj 542; no free key was found from " + key + "-2 to " + key + "-9."
	if got.OwnerNeeded != want {
		t.Fatalf("owner text:\n%s\nwant:\n%s", got.OwnerNeeded, want)
	}
	if n := len(adjKeysChecked(h)); n != 9 {
		t.Fatalf("%d adj check calls, want 9: %v", n, adjKeysChecked(h))
	}
}

func TestSpecDraftKeepsAFreeKeyAsWritten(t *testing.T) {
	const key = "ui.brand-new-key"
	h := keyDraftHarness(t, true, adjCheckRoute(key, adjNoRecord))
	owner := "Some context.\n  " + keyedQuestion(key) + "\nTrailing line."
	got, _ := runKeyDraft(t, h, owner)
	if got.OwnerNeeded != owner {
		t.Fatalf("owner text %q, want %q", got.OwnerNeeded, owner)
	}
	if want := []string{key}; !reflect.DeepEqual(adjKeysChecked(h), want) {
		t.Fatalf("adj check calls %v, want %v", adjKeysChecked(h), want)
	}
}

func TestSpecDraftChecksEveryQuestionKey(t *testing.T) {
	const taken, free = "ui.taken-key", "ui.free-key"
	h := keyDraftHarness(t, true,
		adjCheckRoute(taken, adjHolds("decided", 542, taken)),
		adjCheckRoute(taken+"-2", adjNoRecord),
		adjCheckRoute(free, adjNoRecord))
	got, _ := runKeyDraft(t, h, keyedQuestion(free)+"\n\n"+keyedQuestion(taken)+"\n\n"+keyedQuestion(free))
	want := keyedQuestion(free) + "\n\n" + keyedQuestion(taken+"-2") + "\nadj check " + taken + ": decided as adj 542; proposed key " + taken + "-2.\n\n" + keyedQuestion(free)
	if got.OwnerNeeded != want {
		t.Fatalf("owner text:\n%s\nwant:\n%s", got.OwnerNeeded, want)
	}
	// A key that repeats is read from adj once.
	if want := []string{free, taken, taken + "-2"}; !reflect.DeepEqual(adjKeysChecked(h), want) {
		t.Fatalf("adj check calls %v, want %v", adjKeysChecked(h), want)
	}
}

func TestSpecDraftSkipsTheKeyCheckWithoutAdj(t *testing.T) {
	const key = "ui.render-fixture-select"
	h := keyDraftHarness(t, false, adjCheckRoute(key, adjHolds("decided", 542, key)))
	got, _ := runKeyDraft(t, h, keyedQuestion(key))
	if got.OwnerNeeded != keyedQuestion(key) {
		t.Fatalf("owner text %q, want it unchanged", got.OwnerNeeded)
	}
	if n := len(h.fake.CallsTo("adj")); n != 0 {
		t.Fatalf("%d adj calls with adj off", n)
	}
}

func TestSpecDraftKeepsTheTextWhenAdjCheckFails(t *testing.T) {
	const key = "ui.render-fixture-select"
	h := keyDraftHarness(t, true, clitest.Route{Tool: "adj", Args: []string{"check"}, Prefix: true, Stderr: "adj: store locked", Exit: 1})
	got, _ := runKeyDraft(t, h, keyedQuestion(key))
	want := keyedQuestion(key) + "\nadj check " + key + " could not be read"
	if got.OwnerNeeded != want {
		t.Fatalf("owner text:\n%s\nwant:\n%s", got.OwnerNeeded, want)
	}
	if n := strings.Count(got.OwnerNeeded, "could not be read"); n != 1 {
		t.Fatalf("%d could-not-be-read lines, want 1", n)
	}
}

func TestSpecDraftKeyCheckLeavesTheSavedReport(t *testing.T) {
	const key = "ui.render-fixture-select"
	h := keyDraftHarness(t, true,
		adjCheckRoute(key, adjHolds("decided", 542, key)),
		adjCheckRoute(key+"-2", adjNoRecord))
	got, dir := runKeyDraft(t, h, keyedQuestion(key))
	if got.OwnerNeeded == keyedQuestion(key) {
		t.Fatal("the shown text was not adjusted, so this test shows nothing")
	}
	saved, err := os.ReadFile(filepath.Join(dir, "spec-draft.md"))
	if err != nil {
		t.Fatal(err)
	}
	if string(saved) != keyDraftReport(keyedQuestion(key)) {
		t.Fatalf("saved report:\n%s\nwant the role's text", saved)
	}
}

func TestSpecDraftIgnoresNoneAndMarkedKeyLines(t *testing.T) {
	const key = "ui.render-fixture-select"
	marked := "Question: Which flag?\nOptions:\n1. A: first\n2. B: second\nRecommend: 1 - simple\n- Decision key: " + key
	for name, owner := range map[string]string{
		"none":   "none",
		"marked": marked,
		"bad":    keyedQuestion("Not A Key"),
	} {
		t.Run(name, func(t *testing.T) {
			h := keyDraftHarness(t, true, adjCheckRoute(key, adjHolds("decided", 542, key)))
			got, _ := runKeyDraft(t, h, owner)
			want := owner
			if owner == "none" {
				want = ""
			}
			if got.OwnerNeeded != want {
				t.Fatalf("owner text %q, want %q", got.OwnerNeeded, want)
			}
			if n := len(h.fake.CallsTo("adj")); n != 0 {
				t.Fatalf("%d adj calls: %v", n, h.fake.CallsTo("adj"))
			}
		})
	}
}

// The spec draft's role request names its process temp dir, so the claude
// runner can apply the temp-dir write grant (adj 1391).
func TestSpecDraftRequestProcessTempDir(t *testing.T) {
	h := specHarness(t)
	h.runner.script = func(Request, int) (Result, error) {
		return Result{Exit: ExitOK, Report: draftReport}, nil
	}
	if _, err := RunSpecDraft(context.Background(), h.deps, SpecDraftConfig{Project: h.proj, Item: "S10", Dir: t.TempDir(), Lineup: []runrec.LineupEntry{{Vendor: "claude", Model: "sonnet", Effort: "high"}}}); err != nil {
		t.Fatal(err)
	}
	reqs := h.runner.requests()
	if len(reqs) == 0 {
		t.Fatal("the spec draft ran no role")
	}
	for _, req := range reqs {
		if req.TMPDir == "" || req.TMPDir != req.TempDir {
			t.Errorf("TMPDir = %q, want the temp dir %q", req.TMPDir, req.TempDir)
		}
		if !strings.Contains(req.Brief, "python3 -I TMPDIR/SCRIPT.py") {
			t.Error("the brief does not name the temp-dir Python form")
		}
	}
}

func implementDraftReport(implement string) string {
	return strings.Replace(draftReport, "1. Do it.\n\n### Detail\nA level-three heading stays inside the section.", implement, 1)
}

func runImplementDraft(t *testing.T, h *harness, implement string) []SpecDraftProblem {
	t.Helper()
	h.runner.script = func(Request, int) (Result, error) {
		return Result{Exit: ExitOK, Report: implementDraftReport(implement)}, nil
	}
	got, err := RunSpecDraft(context.Background(), h.deps, SpecDraftConfig{Project: h.proj, Item: "S10", Dir: t.TempDir(), Lineup: []runrec.LineupEntry{{Vendor: "claude", Model: "sonnet", Effort: "high"}}})
	if err != nil {
		t.Fatal(err)
	}
	return got.Problems
}

func TestSpecDraftRefusesAnImplementStepThatKeepsADecidedKeyProposed(t *testing.T) {
	const key = "draft.taken-key"
	const line = "Mark both *proposed* until adj records the decision (`draft.taken-key`)"
	want := []SpecDraftProblem{{Section: "Implement", Message: "Implement step says to mark a change proposed until draft.taken-key is decided, but adj check reports it decided (adj 748): " + line}}
	decided := adjCheckRoute(key, adjHolds("decided", 748, key))
	t.Run("decided", func(t *testing.T) {
		h := keyDraftHarness(t, true, decided)
		if got := runImplementDraft(t, h, line); !reflect.DeepEqual(got, want) {
			t.Fatalf("problems %+v, want %+v", got, want)
		}
	})
	t.Run("unchanged", func(t *testing.T) {
		h := keyDraftHarness(t, true, decided)
		if got := runImplementDraft(t, h, "unchanged"); len(got) != 0 {
			t.Fatalf("unchanged Implement: %+v", got)
		}
		secs := []SpecDraftSection{{Name: "Implement", Unchanged: true, Text: line}, {Name: "Check", Text: line}}
		if got := implementDraftProblems(context.Background(), h.deps, h.proj, secs); len(got) != 0 {
			t.Fatalf("unchanged Implement text and a Check section: %+v", got)
		}
	})
	t.Run("no adj", func(t *testing.T) {
		h := keyDraftHarness(t, false, decided)
		if got := runImplementDraft(t, h, line); len(got) != 0 {
			t.Fatalf("problems %+v, want none", got)
		}
		if n := len(h.fake.CallsTo("adj")); n != 0 {
			t.Fatalf("%d adj calls with adj off", n)
		}
	})
	for _, state := range []string{"open", "closed"} {
		t.Run(state, func(t *testing.T) {
			h := keyDraftHarness(t, true, adjCheckRoute(key, adjHolds(state, 12, key)))
			if got := runImplementDraft(t, h, line); len(got) != 0 {
				t.Fatalf("problems %+v, want none", got)
			}
		})
	}
	t.Run("not found", func(t *testing.T) {
		h := keyDraftHarness(t, true, adjCheckRoute(key, adjNoRecord))
		if got := runImplementDraft(t, h, line); len(got) != 0 {
			t.Fatalf("problems %+v, want none", got)
		}
	})
	t.Run("error", func(t *testing.T) {
		h := keyDraftHarness(t, true, clitest.Route{Tool: "adj", Args: []string{"check"}, Prefix: true, Stderr: "adj: store locked", Exit: 1})
		if got := runImplementDraft(t, h, line); len(got) != 0 {
			t.Fatalf("problems %+v, want none", got)
		}
	})
}

func citedSliceJSON(t *testing.T, id, boundary, why string) string {
	t.Helper()
	b, err := json.Marshal(map[string]any{
		"id": id, "title": "T" + id, "status": "ready",
		"slice": map[string]any{
			"id": id, "title": "T" + id, "boundary": boundary,
			"sections": []map[string]string{{"heading": "Why", "body": why}},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func specDraftBriefHarness(t *testing.T, raw string, adj bool, adjRoutes func(string) []clitest.Route) *harness {
	t.Helper()
	h := newHarness(t, func(o *harnessOpts) {
		o.project = func(p *registry.Project) { p.Adj = adj }
		o.routesFor = func(P, W string) []clitest.Route {
			out := []clitest.Route{
				{Tool: "git", Args: []string{"-C", P, "rev-parse", "HEAD"}, Stdout: "abc\n"},
				{Tool: "git", Args: []string{"-C", P, "rev-parse", "--show-prefix"}},
				{Tool: "slicer", Args: []string{"show", "S10", "--json", "--lean", "--root", P}, Stdout: raw},
				{Tool: "git", Args: []string{"-C", P, "status", "--porcelain"}, Prefix: true},
			}
			if adjRoutes != nil {
				out = append(out, adjRoutes(P)...)
			}
			return out
		}
	})
	h.deps.Adj = adjcli.Client{Bin: h.fake.Bin("adj")}
	h.runner.script = func(Request, int) (Result, error) {
		return Result{Exit: ExitOK, Session: "sess", Report: draftReport}, nil
	}
	return h
}

// writeCodeName writes w/w.go, which declares the Go method
// (*roleWatch).touch, under the project root (S993).
func writeCodeName(t *testing.T, root string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Join(root, "w"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "w", "w.go"), []byte("package w\n\ntype roleWatch struct{}\n\nfunc (r *roleWatch) touch() {}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestSpecDraftBriefLeavesOutCodeNames(t *testing.T) {
	raw := citedSliceJSON(t, "S10", "Stay inside.", "Call `watch.touch`. Missing `storage.missing-key`. Config `id.prefix`. Also `json.dumps`.")
	notFound := `{"decided":[],"open":[],"closed":[]}`
	h := specDraftBriefHarness(t, raw, true, func(P string) []clitest.Route {
		return []clitest.Route{
			{Tool: "adj", Args: []string{"check", "watch.touch", "--json", "--root", P}, Stdout: notFound},
			{Tool: "adj", Args: []string{"check", "storage.missing-key", "--json", "--root", P}, Stdout: notFound},
			{Tool: "adj", Args: []string{"check", "id.prefix", "--json", "--root", P}, Stdout: notFound},
			{Tool: "adj", Args: []string{"check", "json.dumps", "--json", "--root", P}, Stdout: notFound},
			{Tool: "adj", Args: []string{"list", "--json", "--root", P}, Stdout: `{"records":[{"id":1,"key":"storage.engine","status":"decided"}]}`},
			{Tool: "slicer", Args: []string{"config", "id.prefix", "--json", "--root", P}, Stdout: `{"value":"S"}`},
			{Tool: "slicer", Args: []string{"config", "storage.missing-key", "--json", "--root", P}, Exit: 2, Stderr: "no such key"},
			{Tool: "slicer", Args: []string{"config", "json.dumps", "--json", "--root", P}, Exit: 2, Stderr: "no such key"},
		}
	})
	writeCodeName(t, h.proj.Path)
	brief := runSpecDraftBrief(t, h)
	_, cited, _ := strings.Cut(brief, "\n## Cited decisions\n")
	cited, _, _ = strings.Cut(cited, "\n## ")
	if !strings.Contains(cited, "- storage.missing-key: not found") {
		t.Fatalf("Cited decisions lacks the missing key:\n%s", cited)
	}
	if strings.Contains(cited, "watch.touch") {
		t.Fatalf("Cited decisions lists the code name watch.touch:\n%s", cited)
	}
	if strings.Contains(cited, "id.prefix") {
		t.Fatalf("Cited decisions lists the config key id.prefix:\n%s", cited)
	}
	if strings.Contains(cited, "json.dumps") {
		t.Fatalf("Cited decisions lists the code name json.dumps:\n%s", cited)
	}
}

func runSpecDraftBrief(t *testing.T, h *harness) string {
	t.Helper()
	if _, err := RunSpecDraft(context.Background(), h.deps, SpecDraftConfig{
		Project: h.proj, Item: "S10", Dir: t.TempDir(),
		Lineup: []runrec.LineupEntry{{Vendor: "claude", Model: "sonnet", Effort: "high"}},
	}); err != nil {
		t.Fatal(err)
	}
	reqs := h.runner.requests()
	if len(reqs) != 1 || reqs[0].Role != RoleSpecDraft {
		t.Fatalf("requests %+v", reqs)
	}
	return reqs[0].Brief
}

func TestSpecDraftBriefCarriesCitedKeyLines(t *testing.T) {
	const why = "See `changelog.correct-entry` and adj 12, then again `changelog.correct-entry` and adj 12. Missing `storage.missing-key`. Unreadable `storage.unreadable-key`."
	raw := citedSliceJSON(t, "S10", "Stay inside.", why)
	h := specDraftBriefHarness(t, raw, true, func(P string) []clitest.Route {
		return []clitest.Route{
			{Tool: "adj", Args: []string{"show", "12", "--json", "--root", P}, Stdout: citedShow12},
			{Tool: "adj", Args: []string{"check", "changelog.correct-entry", "--json", "--root", P}, Stdout: citedCheck},
			{Tool: "adj", Args: []string{"check", "storage.missing-key", "--json", "--root", P}, Stdout: `{"decided":[],"open":[],"closed":[]}`},
			{Tool: "adj", Args: []string{"check", "storage.unreadable-key", "--json", "--root", P}, Exit: 1, Stderr: "adj: down"},
		}
	})
	brief := runSpecDraftBrief(t, h)
	if !strings.Contains(brief, why) || !strings.Contains(brief, "```json\n{") {
		t.Fatal("brief dropped the Slice JSON")
	}
	if strings.Count(brief, "\n## Cited decisions\n") != 1 {
		t.Fatalf("Cited decisions sections: %d", strings.Count(brief, "\n## Cited decisions\n"))
	}
	line := "- adj 12 (key changelog.correct-entry, decided: Edit the entry in place): Corrections edit the entry"
	if strings.Count(brief, line) != 1 {
		t.Fatalf("merged record line count %d", strings.Count(brief, line))
	}
	if strings.Count(brief, "- storage.missing-key: not found") != 1 {
		t.Fatal("missing key line absent")
	}
	if !strings.Contains(brief, "Check incomplete: adj key storage.unreadable-key could not be read.") {
		t.Fatal("unreadable key notice absent")
	}
	if !strings.Contains(brief, "this slice cites") {
		t.Fatal("intro does not name this slice")
	}
	for _, leak := range []string{"Decision:", "Rationale:", "One file per slice"} {
		if strings.Contains(brief, leak) {
			t.Fatalf("brief holds %q", leak)
		}
	}
}

func TestSpecDraftBriefOmitsCitedDecisionsWithoutACitation(t *testing.T) {
	raw := citedSliceJSON(t, "S10", "Stay inside.", "The slice explains itself.")
	h := specDraftBriefHarness(t, raw, true, nil)
	brief := runSpecDraftBrief(t, h)
	if strings.Contains(brief, "\n## Cited decisions\n") {
		t.Fatalf("brief has a cited decisions section:\n%s", brief)
	}
	if n := len(h.fake.CallsTo("adj")); n != 0 {
		t.Fatalf("%d adj calls", n)
	}
}

func TestSpecDraftBriefOmitsCitedDecisionsWhenAdjIsOff(t *testing.T) {
	const why = "See `changelog.correct-entry` and adj 12."
	raw := citedSliceJSON(t, "S10", "Stay inside.", why)
	h := specDraftBriefHarness(t, raw, false, func(P string) []clitest.Route {
		return []clitest.Route{
			{Tool: "adj", Args: []string{"show", "12", "--json", "--root", P}, Stdout: citedShow12},
			{Tool: "adj", Args: []string{"check", "changelog.correct-entry", "--json", "--root", P}, Stdout: citedCheck},
		}
	})
	brief := runSpecDraftBrief(t, h)
	if strings.Contains(brief, "\n## Cited decisions\n") {
		t.Fatalf("brief has a cited decisions section with adj off:\n%s", brief)
	}
	if n := len(h.fake.CallsTo("adj")); n != 0 {
		t.Fatalf("%d adj calls with adj off", n)
	}
}

const (
	checkOpensWithCommand = "Check opens with a command; open it with a plain acceptance line that says what the owner sees when the slice is done"
	failingTestsNoName    = "Failing tests names no test in backticks"
	filesItemNoPath       = "Files item has no backticked path at its start: "
)

func TestCheckDraftShapeFlagsACheckThatOpensWithACommand(t *testing.T) {
	want := []SpecDraftProblem{{Section: "Check", Message: checkOpensWithCommand}}
	for _, tc := range []struct {
		name, text string
		want       []SpecDraftProblem
	}{
		{"command item", "\n- `go test ./...` exits 0\n\nThe view shows it.", want},
		{"star item", "* `go vet ./...`", want},
		{"plus item", "+ `go vet ./...`", want},
		{"human line", "- [HUMAN CHECK] look at the view", want},
		{"after land line", "- [AFTER LAND] run it on main", want},
		{"prose", "The owner sees the new view.\n- `go test ./...`", nil},
		{"acceptance criteria", "Acceptance criteria:\n- `q quit` quits\nCommands:\n- `go test ./...`", nil},
		{"prose item", "- The owner sees `ork status` say so.\n- `go test ./...`", nil},
		{"empty", "", nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := CheckDraftShape([]SpecDraftSection{{Name: "Check", Text: tc.text}})
			if !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("problems %+v, want %+v", got, tc.want)
			}
		})
	}
	unchanged := []SpecDraftSection{{Name: "Check", Unchanged: true, Text: "- `go test ./...`"}}
	if got := CheckDraftShape(unchanged); len(got) != 0 {
		t.Fatalf("unchanged Check: %+v", got)
	}
}

func TestCheckDraftShapeFlagsAFilesItemWithNoBacktickedPath(t *testing.T) {
	files := "The files:\n\n- `internal/engine/round.go` (`runRound`)\n- internal/engine/brief.go, the brief"
	want := []SpecDraftProblem{{Section: "Files", Message: filesItemNoPath + "- internal/engine/brief.go, the brief"}}
	if got := CheckDraftShape([]SpecDraftSection{{Name: "Files", Text: files}}); !reflect.DeepEqual(got, want) {
		t.Fatalf("problems %+v, want %+v", got, want)
	}
	// Each marker and an indented item are list items; a long one is cut to 80
	// characters, not bytes.
	long := "- " + strings.Repeat("é", 100)
	files = "* a.go\n  + b.go\n" + long
	want = []SpecDraftProblem{
		{Section: "Files", Message: filesItemNoPath + "* a.go"},
		{Section: "Files", Message: filesItemNoPath + "+ b.go"},
		{Section: "Files", Message: filesItemNoPath + "- " + strings.Repeat("é", 78)},
	}
	if got := CheckDraftShape([]SpecDraftSection{{Name: "Files", Text: files}}); !reflect.DeepEqual(got, want) {
		t.Fatalf("problems %+v, want %+v", got, want)
	}
	if got := CheckDraftShape([]SpecDraftSection{{Name: "Files", Unchanged: true, Text: "- a.go"}}); len(got) != 0 {
		t.Fatalf("unchanged Files: %+v", got)
	}
}

func TestCheckDraftShapeFlagsFailingTestsWithNoTestName(t *testing.T) {
	want := []SpecDraftProblem{{Section: "Failing tests", Message: failingTestsNoName}}
	for _, tc := range []struct {
		name, text string
		want       []SpecDraftProblem
	}{
		{"no span", "- TestX: x asserts y.", want},
		{"open span", "- `TestX: x asserts y.", want},
		{"named", "- `TestX`: x asserts y.", nil},
		{"empty", "", nil},
		{"blank", "  \n\n", nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := CheckDraftShape([]SpecDraftSection{{Name: "Failing tests", Text: tc.text}})
			if !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("problems %+v, want %+v", got, tc.want)
			}
		})
	}
	unchanged := []SpecDraftSection{{Name: "Failing tests", Unchanged: true, Text: "- TestX"}}
	if got := CheckDraftShape(unchanged); len(got) != 0 {
		t.Fatalf("unchanged Failing tests: %+v", got)
	}
}

func TestRunSpecDraftScoresTheCurrentSpec(t *testing.T) {
	run := func(t *testing.T, sections []map[string]string, report string) *SpecDraftResult {
		t.Helper()
		raw, err := json.Marshal(map[string]any{"id": "S10", "slice": map[string]any{"id": "S10", "sections": sections}})
		if err != nil {
			t.Fatal(err)
		}
		h := specHarnessRoutes(t, []clitest.Route{{Tool: "slicer", Args: []string{"show", "S10"}, Prefix: true, Stdout: string(raw)}}, nil, "", "", "")
		if err := os.MkdirAll(filepath.Join(h.proj.Path, "internal", "a"), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(h.proj.Path, "internal", "a", "a.go"), []byte("package a\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		h.runner.script = func(Request, int) (Result, error) { return Result{Exit: ExitOK, Report: report}, nil }
		got, err := RunSpecDraft(context.Background(), h.deps, SpecDraftConfig{Project: h.proj, Item: "S10", Dir: t.TempDir(), Lineup: []runrec.LineupEntry{{Vendor: "claude", Model: "sonnet", Effort: "high"}}})
		if err != nil {
			t.Fatal(err)
		}
		return got
	}
	t.Run("current problems", func(t *testing.T) {
		got := run(t, []map[string]string{
			{"heading": "Files", "body": "- internal/a/a.go\n- `internal/a/gone.go`"},
			{"heading": "Failing tests", "body": "- TestA: a asserts b."},
			// A span NormalizeDraftCheck would strip: the current text is scored
			// as it stands.
			{"heading": "Check", "body": "- `go test ./...` exits 0, go vet ./... prints nothing\n- `TestFoo`"},
		}, draftReport)
		if len(got.Problems) != 0 {
			t.Fatalf("draft problems %+v, want none", got.Problems)
		}
		want := []SpecDraftProblem{
			{Section: "Files", Message: "`internal/a/gone.go` is not in the checkout; mark a new file `(new)`"},
			{Section: "Check", Message: `Check entry "go test ./...": text outside the backticks names a second command "go vet"; put each command in its own backticked entry`},
			{Section: "Check", Message: `Check entry "TestFoo": first word "TestFoo" is not a runnable command`},
			{Section: "Files", Message: filesItemNoPath + "- internal/a/a.go"},
			{Section: "Failing tests", Message: failingTestsNoName},
			{Section: "Check", Message: checkOpensWithCommand},
		}
		if !reflect.DeepEqual(got.CurrentProblems, want) {
			t.Fatalf("current problems %+v\nwant %+v", got.CurrentProblems, want)
		}
	})
	t.Run("empty current", func(t *testing.T) {
		got := run(t, []map[string]string{{"heading": "Why", "body": "why"}, {"heading": "Check", "body": ""}}, draftReport)
		if len(got.CurrentProblems) != 0 {
			t.Fatalf("current problems %+v, want none", got.CurrentProblems)
		}
	})
	t.Run("draft shape problem", func(t *testing.T) {
		got := run(t, nil, strings.Replace(draftReport, "- `TestA`", "- TestA", 1))
		want := []SpecDraftProblem{{Section: "Failing tests", Message: failingTestsNoName}}
		if !reflect.DeepEqual(got.Problems, want) {
			t.Fatalf("draft problems %+v, want %+v", got.Problems, want)
		}
	})
}

// specDraftCheckCase is one Check body RunSpecDraft normalizes before it
// reports Check problems.
type specDraftCheckCase struct {
	name, check, files, wantText string
	want                         []SpecDraftProblem
}

func specDraftCheckCases() []specDraftCheckCase {
	// A Check that opens with a command, a human line or an after-land line
	// has no acceptance line (S1588).
	opens := []SpecDraftProblem{{Section: "Check", Message: checkOpensWithCommand}}
	return []specDraftCheckCase{
		{"bad entries", "- `go test ./...`\n- `q quit`\n- `TestFoo`", "unchanged", "- q quit\n- TestFoo\n\n- `go test ./...`", nil},
		{"acceptance", "Acceptance criteria:\n- `q quit`\nCommands:\n- `go test ./...`", "unchanged", "Acceptance criteria:\n- `q quit`\nCommands:\n\n- `go test ./...`", nil},
		{"human", "- HUMAN CHECK: `q quit`", "unchanged", "- HUMAN CHECK: `q quit`", opens},
		{"after land", "- [AFTER LAND] `q quit`", "unchanged", "- [AFTER LAND] `q quit`", opens},
		{"unchanged", "unchanged", "unchanged", "", nil},
		{"draft Files", "- `scripts/new-check.sh --x`", "- `scripts/new-check.sh` (new)", "- `scripts/new-check.sh --x`", opens},
		{"current Files", "- `tools/current.sh`", "unchanged", "- `tools/current.sh`", opens},
		{"replaced Files", "- `tools/current.sh`", "- `scripts/new-check.sh` (new)", "- tools/current.sh", nil},
	}
}

func runDraftCheckCase(t *testing.T, tc specDraftCheckCase) (*SpecDraftResult, string, string) {
	t.Helper()
	raw := `{"id":"S10","slice":{"id":"S10","sections":[{"heading":"Files","body":"- ` + "`tools/current.sh`" + `"},{"heading":"Check","body":"- ` + "`q quit`" + `"}]}}`
	h := specHarnessRoutes(t, []clitest.Route{{Tool: "slicer", Args: []string{"show", "S10"}, Prefix: true, Stdout: raw}}, nil, "", "", "")
	report := strings.Replace(draftReport, "- `internal/a/a.go` (new)", tc.files, 1)
	report = strings.Replace(report, "## Section Check\nunchanged", "## Section Check\n"+tc.check, 1)
	h.runner.script = func(Request, int) (Result, error) { return Result{Exit: ExitOK, Report: report}, nil }
	dir := t.TempDir()
	got, err := RunSpecDraft(context.Background(), h.deps, SpecDraftConfig{Project: h.proj, Item: "S10", Dir: dir, Lineup: []runrec.LineupEntry{{Vendor: "claude", Model: "sonnet", Effort: "high"}}})
	if err != nil {
		t.Fatal(err)
	}
	return got, dir, report
}

func assertDraftCheckCase(t *testing.T, got *SpecDraftResult, tc specDraftCheckCase) {
	t.Helper()
	var check SpecDraftSection
	for _, s := range got.Draft.Sections {
		if s.Name == "Check" {
			check = s
		}
	}
	if tc.check == "unchanged" {
		if !check.Unchanged || check.Text != "" {
			t.Fatalf("Check %+v, want unchanged", check)
		}
	} else if check.Text != tc.wantText {
		t.Fatalf("Check text %q, want %q", check.Text, tc.wantText)
	}
	if !reflect.DeepEqual(got.Problems, tc.want) {
		t.Fatalf("problems %+v, want %+v", got.Problems, tc.want)
	}
}

func TestNormalizeDraftCheckStripsUnrunnableSpans(t *testing.T) {
	root := t.TempDir()
	exe := filepath.Join(root, "bin", "run-check")
	if err := os.MkdirAll(filepath.Dir(exe), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(exe, []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(exe, 0o755); err != nil {
		t.Fatal(err)
	}
	plain := filepath.Join(root, "scripts", "plain.sh")
	if err := os.MkdirAll(filepath.Dir(plain), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(plain, []byte("x\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	goAbs, err := exec.LookPath("go")
	if err != nil {
		t.Fatal(err)
	}
	rawFiles := `{"slice":{"sections":[{"heading":"Files","body":"- ` + "`tools/current.sh`" + `"}]}}`
	checkOf := func(check, files string) string {
		t.Helper()
		secs := []SpecDraftSection{{Name: "Check", Text: check}}
		raw := rawFiles
		if files == "unchanged" {
			secs = []SpecDraftSection{{Name: "Files", Unchanged: true}, {Name: "Check", Text: check}}
		} else if files != "" {
			secs = []SpecDraftSection{{Name: "Files", Text: files}, {Name: "Check", Text: check}}
		}
		NormalizeDraftCheck(root, secs, []byte(raw))
		return secs[len(secs)-1].Text
	}
	if got := checkOf("- `q quit`\n- `TestFoo`", ""); got != "- q quit\n- TestFoo" {
		t.Fatalf("unrunnable spans %q", got)
	}
	if got := checkOf("- `gofmt -l .`", ""); got != "- `gofmt -l .`" {
		t.Fatalf("PATH command %q", got)
	}
	if got := checkOf("- `bin/run-check --x`", ""); got != "- `bin/run-check --x`" {
		t.Fatalf("worktree executable %q", got)
	}
	if got := checkOf("- `tools/current.sh`", "unchanged"); got != "- `tools/current.sh`" {
		t.Fatalf("Files path that does not exist %q", got)
	}
	if got := checkOf("- `scripts/new-check.sh --x`", "- `scripts/new-check.sh` (new)"); got != "- `scripts/new-check.sh --x`" {
		t.Fatalf("(new) Files path %q", got)
	}
	if got := checkOf("- `scripts/plain.sh`", "- `scripts/plain.sh`"); strings.Contains(got, "`") {
		t.Fatalf("existing non-executable Files path stayed backticked: %q", got)
	}
	accept := checkOf("Acceptance criteria:\n- `q quit`\nCommands:\n- `go test ./...`", "")
	if strings.Contains(accept, "- q quit") || !strings.Contains(accept, "- `q quit`") {
		t.Fatalf("acceptance span %q", accept)
	}
	if got := checkOf("- HUMAN CHECK: `q quit`", ""); got != "- HUMAN CHECK: `q quit`" {
		t.Fatalf("human span %q", got)
	}
	if got := checkOf("- [AFTER LAND] `TestFoo`", ""); got != "- [AFTER LAND] `TestFoo`" {
		t.Fatalf("after land span %q", got)
	}
	abs := "- `" + goAbs + " version`"
	if got := checkOf(abs, ""); got != abs {
		t.Fatalf("absolute path %q, want %q", got, abs)
	}
	if got := checkOf("- `/no/such/ork-not-a-command arg`", ""); strings.Contains(got, "`") {
		t.Fatalf("missing absolute path stayed backticked: %q", got)
	}
	// checklistEntries skips a blank line and still joins an indented line to
	// the bullet above, so the continuation is read as part of that entry.
	if got, want := checkOf("- see the notes\n- `go vet ./...`\n\n  `TestFoo` belongs to vet", ""),
		"- see the notes\n\n- `go vet ./...` TestFoo belongs to vet"; got != want {
		t.Fatalf("continuation after a blank line %q, want %q", got, want)
	}
	// A body with no bullet is one entry for checklistEntries, so its spans are
	// read and stripped too.
	if got, want := checkOf("Run `q quit` then `go test ./...`", ""), "Run q quit then `go test ./...`"; got != want {
		t.Fatalf("body without bullets %q, want %q", got, want)
	}
	if got, want := checkOf("Acceptance criteria:\n- `q quit`", ""), "Acceptance criteria:\n- `q quit`"; got != want {
		t.Fatalf("acceptance block alone %q, want %q", got, want)
	}
}

func TestNormalizeDraftCheckOrdersProseCommandsThenHuman(t *testing.T) {
	root := t.TempDir()
	goAbs, err := exec.LookPath("go")
	if err != nil {
		t.Fatal(err)
	}
	body := strings.Join([]string{
		"See the notes.",
		"Acceptance criteria:",
		"- `q quit` is prose here",
		"Commands:",
		"- `go test ./...` exits 0",
		"  and lists packages",
		"- `q quit` stays words",
		"- `TestFoo` names a test",
		"- `go test ./...` duplicate",
		"- `" + goAbs + " version`",
		"- `go vet ./...`",
		"- HUMAN CHECK: see `q quit`",
		"- [AFTER LAND] `TestFoo` on main",
		"- trailing note",
	}, "\n")
	want := strings.Join([]string{
		"See the notes.",
		"Acceptance criteria:",
		"- `q quit` is prose here",
		"Commands:",
		"- q quit stays words",
		"- TestFoo names a test",
		"- trailing note",
		"",
		"- `go test ./...` exits 0 and lists packages",
		"- `" + goAbs + " version`",
		"- `go vet ./...`",
		"",
		"- HUMAN CHECK: see `q quit`",
		"- [AFTER LAND] `TestFoo` on main",
	}, "\n")
	secs := []SpecDraftSection{{Name: "Why", Text: "- `q quit`"}, {Name: "Check", Text: body}}
	NormalizeDraftCheck(root, secs, nil)
	if secs[0].Text != "- `q quit`" {
		t.Fatalf("Why was rewritten: %q", secs[0].Text)
	}
	if secs[1].Text != want {
		t.Fatalf("Check\n%s\nwant\n%s", secs[1].Text, want)
	}
	for _, absent := range []string{"gofmt", "slicer check", "adj lint"} {
		if strings.Contains(secs[1].Text, absent) {
			t.Fatalf("added closer %q:\n%s", absent, secs[1].Text)
		}
	}
	unchanged := "- `TestFoo`\n- `go test ./...`\n- [AFTER LAND] `q quit`"
	left := []SpecDraftSection{{Name: "Check", Text: unchanged, Unchanged: true}}
	NormalizeDraftCheck(root, left, nil)
	if !left[0].Unchanged || left[0].Text != unchanged {
		t.Fatalf("unchanged Check %+v", left[0])
	}
}

func TestNormalizeCheckBodyReadsEntriesLikeChecklistEntries(t *testing.T) {
	bt := func(s string) string { return "`" + s + "`" }
	for _, tc := range []struct {
		name string
		body string
	}{
		{"blank-then-indented", "- " + bt("go test ./a") + " runs\n\n  and lists packages"},
		{"tab-continuation", "- " + bt("go test ./a") + "\n\t" + bt("go vet ./a") + " too"},
		{"prose-ends-entry", "- " + bt("go test ./a") + "\nThen read the log.\n- " + bt("go vet ./b")},
		{"two-blank-lines", "- " + bt("go test ./a") + "\n\n\n    -run TestX"},
		{"bulletless", "Run " + bt("go test ./a") + " and " + bt("go vet ./a") + "."},
		{"acceptance-block", "Acceptance criteria:\n- the views match\nCommands:\n- " + bt("go test ./a") + "\n  " + bt("go vet ./a")},
	} {
		t.Run(tc.name, func(t *testing.T) {
			normalized := normalizeCheckBody(tc.body, t.TempDir(), nil)
			want := commandEntries(checklistEntries(tc.body))
			got := commandEntries(checklistEntries(normalized))
			if !reflect.DeepEqual(got, want) {
				t.Fatalf("command entries = %q, want %q\nnormalized body:\n%s", got, want, normalized)
			}
		})
	}
}

func commandEntries(entries []string) []string {
	var commands []string
	for _, entry := range entries {
		if strings.Contains(entry, "`") {
			commands = append(commands, entry)
		}
	}
	return commands
}

func TestRunSpecDraftNormalizesCheckBeforeProblems(t *testing.T) {
	for _, tc := range specDraftCheckCases() {
		t.Run(tc.name, func(t *testing.T) {
			got, dir, report := runDraftCheckCase(t, tc)
			saved, err := os.ReadFile(filepath.Join(dir, "spec-draft.md"))
			if err != nil {
				t.Fatal(err)
			}
			if string(saved) != report {
				t.Fatalf("saved report\n%s\nwant the role report\n%s", saved, report)
			}
			assertDraftCheckCase(t, got, tc)
		})
	}
	t.Run("second command", func(t *testing.T) {
		check := "- `go test ./...` exits 0, go vet ./... prints nothing"
		tc := specDraftCheckCase{
			name: "second command", check: check, files: "unchanged", wantText: check,
			want: []SpecDraftProblem{
				{Section: "Check", Message: `Check entry "go test ./...": text outside the backticks names a second command "go vet"; put each command in its own backticked entry`},
				{Section: "Check", Message: checkOpensWithCommand},
			},
		}
		got, dir, report := runDraftCheckCase(t, tc)
		saved, err := os.ReadFile(filepath.Join(dir, "spec-draft.md"))
		if err != nil {
			t.Fatal(err)
		}
		if string(saved) != report {
			t.Fatalf("saved report\n%s\nwant the role report\n%s", saved, report)
		}
		assertDraftCheckCase(t, got, tc)
	})
}

// S2227 (adj 1490, draft.answer-mark, *proposed*): a mark `{adj #N}` in a section
// is the draft's question N. An answered mark becomes "adj N", or "owner answer"
// when adj holds no record; an unanswered one keeps its token, with the number
// its question has now. Other text does not change.
func TestCiteDraftMarks(t *testing.T) {
	text := "Why {adj #1} and {adj #2}, then {adj #3}. Other {text} stays, and {adj #10} too."
	got := CiteDraftMarks(text, map[int]int{1: 42, 2: 0}, map[int]int{3: 1})
	want := "Why adj 42 and owner answer, then {adj #1}. Other {text} stays, and {adj #10} too."
	if got != want {
		t.Errorf("CiteDraftMarks = %q, want %q", got, want)
	}
}

// S2227 (adj 1490, draft.answer-match, *proposed*): a decision takes every
// recommended option when it has one line for each question, in order, in the
// form "KEY: N - LABEL" (or "#N: N - LABEL" with no key). A single question also
// takes the bare number, the label or "Label: summary". The label matches in any
// case.
func TestRecommendedDecision(t *testing.T) {
	parse := func(body string) []SpecQuestion {
		t.Helper()
		qs, err := ParseOwnerQuestions(body)
		if err != nil {
			t.Fatal(err)
		}
		return qs
	}
	two := parse("Question: Which store?\nOptions:\n1. file: one file\n2. memory: in RAM\nRecommend: 2 - nothing reads it\nDecision key: cache.store\n\n" +
		"Question: Which flag?\nOptions:\n1. short: -x\n2. long: --extra\nRecommend: 2 - spelled out\n")
	one := parse("Question: Which store?\nOptions:\n1. file: one file\n2. memory: in RAM\nRecommend: 2 - nothing reads it\n")
	oneKeyed := parse("Question: Which store?\nOptions:\n1. file: one file\n2. memory: in RAM\nRecommend: 2 - nothing reads it\nDecision key: cache.store\n")
	// The decision RoutineDraft writes for a routine draft: one keyed and one keyless question.
	routineText := "Question: Which store?\nOptions:\n1. file: one file\n2. memory: in RAM\nRecommend: 2 - nothing reads it\nRoutine: yes\nDecision key: cache.store\n\n" +
		"Question: Which flag?\nOptions:\n1. short: -x\n2. long: --extra\nRecommend: 2 - spelled out\nRoutine: yes\n"
	routineDecision, ok := RoutineDraft(routineText)
	if !ok {
		t.Fatal("RoutineDraft refuses the routine text")
	}
	routine := parse(routineText)
	for _, tc := range []struct {
		name     string
		question []SpecQuestion
		decision string
		want     bool
	}{
		{"a line per question, with the key or the number", two, "cache.store: 2 - memory\n#2: 2 - long", true},
		{"the label in any case", two, "cache.store: 2 - MEMORY\n#2: 2 - Long", true},
		{"another option", two, "cache.store: 1 - file\n#2: 2 - long", false},
		{"a missing line", two, "cache.store: 2 - memory", false},
		{"a doubled line", two, "cache.store: 2 - memory\n#2: 2 - long\n#2: 2 - long", false},
		{"a question's line doubled for another", two, "cache.store: 2 - memory\ncache.store: 2 - memory", false},
		{"free text", two, "use memory and long", false},
		{"a bare number with two questions", two, "2\n2", false},
		{"one bare number", one, "2", true},
		{"one label", one, "memory", true},
		{"one Label: summary", one, "memory: in RAM", true},
		{"one key and label", oneKeyed, "cache.store: 2 - memory", true},
		{"one option number", one, "1", false},
		{"one free text", one, "file", false},
		{"the text RoutineDraft writes", routine, routineDecision, true},
	} {
		if got := RecommendedDecision(tc.decision, tc.question); got != tc.want {
			t.Errorf("%s: RecommendedDecision(%q) = %v, want %v", tc.name, tc.decision, got, tc.want)
		}
	}
}
