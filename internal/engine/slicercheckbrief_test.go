// SPDX-License-Identifier: GPL-3.0-or-later

package engine

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/squalor-xyz/ork/internal/clitest"
	"github.com/squalor-xyz/ork/internal/runrec"
)

// S1692 (adj 1129): the item's own slicer check lines come from the last
// `slicer check --json` output of a checks log; the rest are only counted.
func TestSlicerCheckForItem(t *testing.T) {
	problems := []string{"S04: p1", "S09: p2", "S10: p3"}
	warnings := []string{"S04: w0", "s04: w1"}
	for i := 2; i < 200; i++ {
		warnings = append(warnings, fmt.Sprintf("S09: warning text number %d", i))
	}
	raw, err := json.Marshal(map[string]any{"ok": false, "problems": problems, "warnings": warnings})
	if err != nil {
		t.Fatal(err)
	}
	// An earlier block is not the last one, so it must not be read.
	earlier := "\n$ slicer check --json\n{\"ok\": true, \"problems\": [\"S04: stale\"], \"warnings\": []}\n"
	log := earlier + "\n$ go test ./...\nFAIL x\n\n$ slicer check --json\n" + string(raw) + "\n"
	ok, own, otherProblems, otherWarnings, found := slicerCheckForItem(log, "S04")
	if !found || ok {
		t.Fatalf("found %v, ok %v; want found and not ok", found, ok)
	}
	if want := []string{"S04: p1", "S04: w0", "s04: w1"}; !reflect.DeepEqual(own, want) {
		t.Errorf("own lines %q, want %q", own, want)
	}
	if otherProblems != 2 || otherWarnings != 198 {
		t.Errorf("left out %d problems and %d warnings, want 2 and 198", otherProblems, otherWarnings)
	}
	// A log with no slicer check output gives nothing.
	ok, own, otherProblems, otherWarnings, found = slicerCheckForItem("$ go test ./...\nFAIL x\n", "S04")
	if found || ok || own != nil || otherProblems != 0 || otherWarnings != 0 {
		t.Errorf("no output: ok %v, own %q, left out %d and %d, found %v; want nothing", ok, own, otherProblems, otherWarnings, found)
	}
}

// S1692 (adj 1129): a reviewer's and a gate's brief hold the run's own slicer
// check result for the item, and the slice's `slicer check` row is listed as
// run by ork. The implementer's brief does not change.
func TestReviewerBriefListsSlicerCheckForItem(t *testing.T) {
	h := newHarness(t, serialHarness, sliceWith("Check", "Because.", "- `slicer check`"), func(o *harnessOpts) {
		o.routesFor = func(P, w string) []clitest.Route {
			// A problem another item names is deferred to land, so the round is
			// not clean and the gate runs (S1552).
			raw, err := json.Marshal(map[string]any{"ok": false, "stale_render": []string{}, "orphan_render": []string{},
				"stale_sync": []string{}, "problems": []string{outsideProblem},
				"warnings": []string{"S04: own warning", "S09: other warning one", "S10: other warning two"}})
			if err != nil {
				t.Fatal(err)
			}
			return []clitest.Route{
				branchIs(w, true),
				{Tool: "git", Args: []string{"-C", w, "merge", "--ff-only", "main"}},
				{Tool: "slicer", Args: []string{"check", "--json", "--root", w}, Stdout: string(raw), Exit: 1},
				// The slice's own `slicer check` row runs as a slice check in the worktree.
				{Tool: "git", Args: []string{"-C", w, "ls-files", "--cached", "--others", "--exclude-standard", "-z"}, Stdout: "go\u0000"},
				{Tool: "git", Args: []string{"-C", w, "rev-parse", "--show-toplevel"}, Stdout: w},
				{Tool: "git", Args: []string{"-C", w, "symbolic-ref", "--short", "HEAD"}, Stdout: item},
				{Tool: "git", Args: []string{"-C", w, "rev-parse", "--git-common-dir"}, Stdout: filepath.Join(P, ".git")},
				{Tool: "git", Args: []string{"-C", P, "rev-parse", "--git-common-dir"}, Stdout: filepath.Join(P, ".git")},
			}
		}
	})
	// The slice's `slicer check` row runs as a command in the worktree: a stub
	// on PATH answers it.
	writeCheckTool(t, h.W, "slicer", "exit 0")
	t.Setenv("PATH", h.W+string(os.PathListSeparator)+os.Getenv("PATH"))
	e := h.start()
	requireState(t, e, runrec.StateAwaitingApproval)
	roles := h.runner.roles()
	briefs := map[string]string{}
	for i, role := range roles {
		briefs[role] = h.runner.requests()[i].Brief
	}
	const section = "## slicer check for S04\n\nok: false\n\n- S04: own warning\n\n(1 problems and 2 warnings for other items left out)\n"
	const row = "## Check commands ork runs\n\n- slicer check (ork ran it; see the slicer check for S04 section)\n"
	const noneRunnable = "## Implementer-runnable Check commands\n\nnone\n"
	for _, role := range []string{"reviewer-1", "gate-1"} {
		brief, ok := briefs[role]
		if !ok {
			t.Fatalf("no %s brief; roles %v", role, roles)
		}
		if !strings.Contains(brief, section) {
			t.Errorf("%s brief lacks the section %q:\n%s", role, section, brief)
		}
		if !strings.Contains(brief, row) {
			t.Errorf("%s brief lacks the ork-run row %q:\n%s", role, row, brief)
		}
		if !strings.Contains(brief, noneRunnable) {
			t.Errorf("%s brief still lists the row as runnable:\n%s", role, brief)
		}
	}
	if impl := briefs["implementer-1"]; strings.Contains(impl, "slicer check for S04") || strings.Contains(impl, "ork ran it") {
		t.Errorf("the implementer brief names the slicer check result:\n%s", impl)
	}
}

// S1692 (adj 1129): a round check log with no slicer check output adds no
// section, so no Check row is listed as run by ork.
func TestSlicerCheckSectionNeedsSlicerCheckOutput(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "checks-1.log"), "$ go test ./...\nok\n")
	rec := runrec.Record{Item: "S04", Checks: []runrec.CheckRecord{{Round: 1, Command: "go test ./...", Log: "checks-1.log"}}}
	var in BriefInput
	addSlicerCheckForItem(&in, dir, rec)
	if in.SlicerCheckSection || len(in.Sections) != 0 {
		t.Errorf("a log without slicer check output adds a section: %v, flag %v", in.Sections, in.SlicerCheckSection)
	}
}

// S1742: a round check log over the 64 KiB report cap still gives the brief its
// slicer check section, because the `slicer check --json` block is at the end.
func TestSlicerCheckSectionReadsPastTheReportCap(t *testing.T) {
	dir := t.TempDir()
	raw, err := json.Marshal(map[string]any{"ok": false, "problems": []string{"S04: own problem"}, "warnings": []string{}})
	if err != nil {
		t.Fatal(err)
	}
	padding := strings.Repeat("go test output line\n", 4000)
	writeFile(t, filepath.Join(dir, "checks-1.log"), padding+"\n$ slicer check --json\n"+string(raw)+"\n")
	rec := runrec.Record{Item: "S04", Checks: []runrec.CheckRecord{{Round: 1, Command: "slicer check --json", Log: "checks-1.log"}}}
	var in BriefInput
	addSlicerCheckForItem(&in, dir, rec)
	if !in.SlicerCheckSection || len(in.Sections) != 1 {
		t.Fatalf("a log over 64 KiB adds no slicer check section: %v, flag %v", in.Sections, in.SlicerCheckSection)
	}
	if body := in.Sections[0].Body; !strings.Contains(body, "- S04: own problem") {
		t.Errorf("section lacks the item's own problem:\n%s", body)
	}
}

// S1742: readCheckLog reads past the 64 KiB report cap and cuts at 8 MiB at a
// line end with the same cut line.
func TestReadCheckLogCutsAtItsOwnCap(t *testing.T) {
	dir := t.TempDir()
	line := strings.Repeat("x", 99) + "\n"
	whole := strings.Repeat(line, 1000)
	writeFile(t, filepath.Join(dir, "checks-1.log"), whole)
	text, err := readCheckLog(dir, "checks-1.log")
	if err != nil || text != strings.TrimRight(whole, "\n") {
		t.Fatalf("100 KB log read as %d bytes, err %v; want all of it", len(text), err)
	}
	writeFile(t, filepath.Join(dir, "checks-2.log"), strings.Repeat(line, (8<<20)/len(line)+100))
	text, err = readCheckLog(dir, "checks-2.log")
	if err != nil || !strings.HasSuffix(text, "\n(cut: over 8 MiB)") || len(text) > 8<<20+len("\n(cut: over 8 MiB)") {
		t.Fatalf("over 8 MiB read as %d bytes, err %v; want a cut at 8 MiB", len(text), err)
	}
}

// S1692 (adj 1129): the Check lines ork runs as its own slicer check result are
// `slicer check` with only --json, --lean or --root X after it.
func TestSlicerCheckRowWords(t *testing.T) {
	for command, want := range map[string]bool{
		"slicer check":                       true,
		"slicer check --json":                true,
		"slicer check --lean --root /w":      true,
		"slicer check --root":                false,
		"slicer check --root /w --verbose":   false,
		"slicer check --root /w; go test ./": false,
		"slicer show S04":                    false,
		"go test ./...":                      false,
	} {
		if got := slicerCheckRow(command); got != want {
			t.Errorf("slicerCheckRow(%q) = %v, want %v", command, got, want)
		}
	}
}
