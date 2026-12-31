// SPDX-License-Identifier: GPL-3.0-or-later

package engine

import (
	"encoding/json"
	"fmt"
	"path/filepath"
	"strings"
	"testing"

	"github.com/squalor-xyz/ork/internal/runrec"
)

// S1809 (adj 1205, adj 1206): the round check log lists the lines it shares with
// the base round's log.
func TestCheckLogCompareListsLinesInBothRounds(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "checks-1.log"), "Skipped TestA\n\nSkipped TestB\nSkipped TestOld\n")
	writeFile(t, filepath.Join(dir, "checks-2.log"), "Skipped TestB\n\nSkipped TestA\nSkipped TestA\nFAIL TestC\n")
	checks := []runrec.CheckRecord{
		{Round: 1, Command: "go test ./...", Log: "checks-1.log", OK: true},
		{Round: 2, Command: "go test ./...", Log: "checks-2.log"},
	}
	section := checkLogCompareSection(dir, checks)
	if section == nil {
		t.Fatal("no section; want the shared lines")
	}
	if section.Title != "Check log lines also in round 1" {
		t.Errorf("title = %q", section.Title)
	}
	if !strings.Contains(section.Body, "```\nSkipped TestB\nSkipped TestA\n```") {
		t.Errorf("shared lines are not listed in first-seen order without blanks or repeats:\n%s", section.Body)
	}
	if strings.Contains(section.Body, "FAIL TestC") || strings.Contains(section.Body, "Skipped TestOld") {
		t.Errorf("a line that is in one round only is listed:\n%s", section.Body)
	}
	if !strings.Contains(section.Body, "These lines appear in both logs. A slice that changes test output settings should have changed them; judge whether a line that remains means a setting has no effect.") {
		t.Errorf("the section lacks its sentence:\n%s", section.Body)
	}
}

// S1809: timestamps and durations are removed before lines are compared, so
// lines that differ only in them are shared; lines whose text differs are not.
func TestCheckLogCompareIgnoresTimestampsAndDurations(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "checks-1.log"), "2026-12-10T19:49:50Z ok pkg 1.5s\n19:49:50.123 Skipped TestA (0.12s)\nFAIL TestB 34ms\nSkipped TestC\nSkipped Foo [1 ms]\nDuration: 34 ms\n")
	writeFile(t, filepath.Join(dir, "checks-2.log"), "2026-12-11T08:00:01Z ok pkg 2.25s\n08:00:02.5 Skipped TestA (0.9s)\nFAIL TestB 2m3s\nSkipped TestD\nSkipped Foo [< 1 ms]\nDuration: 12 ms\n")
	checks := []runrec.CheckRecord{
		{Round: 1, Command: "go test ./...", Log: "checks-1.log", OK: true},
		{Round: 2, Command: "go test ./...", Log: "checks-2.log"},
	}
	section := checkLogCompareSection(dir, checks)
	if section == nil {
		t.Fatal("no section; want the lines that differ only in timestamps or durations")
	}
	if !strings.Contains(section.Body, "```\nok pkg\nSkipped TestA\nFAIL TestB\nSkipped Foo\nDuration:\n```") {
		t.Errorf("lines that differ only in timestamps or durations are not shared:\n%s", section.Body)
	}
	if strings.Contains(section.Body, "Skipped TestD") || strings.Contains(section.Body, "Skipped TestC") {
		t.Errorf("a line whose text differs is listed:\n%s", section.Body)
	}
}

// S1809: no section without a base round, without a readable log, or without a
// shared line.
//
// ork:passes-on-base
func TestCheckLogCompareOmitsSectionWithoutBaseRound(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "checks-1.log"), "Skipped TestA\n")
	writeFile(t, filepath.Join(dir, "checks-2.log"), "Skipped TestA\n")
	writeFile(t, filepath.Join(dir, "checks-3.log"), "Skipped TestB\n")
	const cmd = "go test ./..."
	for _, tc := range []struct {
		name   string
		checks []runrec.CheckRecord
	}{
		{"only round 1", []runrec.CheckRecord{{Round: 1, Command: cmd, Log: "checks-1.log"}}},
		{"only slice rows in earlier rounds", []runrec.CheckRecord{{Round: 1, Slice: true, Command: cmd, Log: "checks-1.log"}, {Round: 2, Command: cmd, Log: "checks-2.log"}}},
		{"no shared line", []runrec.CheckRecord{{Round: 1, Command: cmd, Log: "checks-1.log"}, {Round: 2, Command: cmd, Log: "checks-3.log"}}},
		{"unreadable base log", []runrec.CheckRecord{{Round: 1, Command: cmd, Log: "missing.log"}, {Round: 2, Command: cmd, Log: "checks-2.log"}}},
		{"unreadable round log", []runrec.CheckRecord{{Round: 1, Command: cmd, Log: "checks-1.log"}, {Round: 2, Command: cmd, Log: "missing.log"}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if section := checkLogCompareSection(dir, tc.checks); section != nil {
				t.Errorf("section added: %+v", *section)
			}
		})
	}
}

// S1809: the base is the newest earlier non-slice round with the same command.
// A record of another command, or of the same round, is not the base.
func TestCheckLogCompareUsesSameCommandOfEarlierRound(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "checks-1.log"), "Skipped TestA\n")
	writeFile(t, filepath.Join(dir, "checks-2.log"), "Skipped TestB\n")
	writeFile(t, filepath.Join(dir, "checks-3b.log"), "Skipped TestB\n")
	writeFile(t, filepath.Join(dir, "checks-3.log"), "Skipped TestA\nSkipped TestB\n")
	checks := []runrec.CheckRecord{
		{Round: 1, Command: "go test ./...", Log: "checks-1.log"},
		{Round: 2, Command: "go vet ./...", Log: "checks-2.log"},
		{Round: 3, Command: "go test ./...", Log: "checks-3b.log"},
		{Round: 3, Command: "go test ./...", Log: "checks-3.log"},
	}
	section := checkLogCompareSection(dir, checks)
	if section == nil {
		t.Fatal("no section; want the comparison with round 1")
	}
	if section.Title != "Check log lines also in round 1" {
		t.Errorf("title = %q; want the comparison with round 1", section.Title)
	}
	if !strings.Contains(section.Body, "```\nSkipped TestA\n```") {
		t.Errorf("the shared line with round 1 is not listed:\n%s", section.Body)
	}
}

// S1809: at most 40 shared lines are listed, and the last line says how many
// more were left out.
func TestCheckLogCompareCapsLines(t *testing.T) {
	dir := t.TempDir()
	var lines strings.Builder
	for i := range 50 {
		fmt.Fprintf(&lines, "Shared line %02d\n", i)
	}
	writeFile(t, filepath.Join(dir, "checks-1.log"), lines.String())
	writeFile(t, filepath.Join(dir, "checks-2.log"), lines.String())
	checks := []runrec.CheckRecord{
		{Round: 1, Command: "go test ./...", Log: "checks-1.log"},
		{Round: 2, Command: "go test ./...", Log: "checks-2.log"},
	}
	section := checkLogCompareSection(dir, checks)
	if section == nil {
		t.Fatal("no section; want the shared lines")
	}
	if got := strings.Count(section.Body, "Shared line "); got != checkLogCompareMax {
		t.Errorf("listed %d lines, want %d", got, checkLogCompareMax)
	}
	if !strings.Contains(section.Body, "\n10 more shared lines left out\n") {
		t.Errorf("the section does not say how many lines were left out:\n%s", section.Body)
	}
}

// S1809: the section reaches the reviewer and gate briefs of a round after the
// first, and a first round's briefs carry none.
func TestCheckLogCompareReachesReviewerAndGateBriefs(t *testing.T) {
	const heading = "## Check log lines also in round 1"
	t.Run("second round", func(t *testing.T) {
		h := newHarness(t)
		// The first round times out, which is not run again, so a fix round follows.
		h.checks.outputs = []CheckOutput{
			{TimedOut: true, Output: "Skipped TestA\n"},
			{OK: true, Output: "Skipped TestA\n"},
		}
		requireState(t, h.start(), runrec.StateAwaitingApproval)
		found := 0
		for _, req := range h.runner.requests() {
			if req.Role != RoleReviewer && req.Role != RoleGate {
				continue
			}
			found++
			_, after, ok := strings.Cut(req.Brief, heading+"\n\n")
			section, _, _ := strings.Cut(after, "\n## ")
			if !ok || !strings.Contains(section, "\nSkipped TestA\n") {
				t.Errorf("%s request lacks the comparison with round 1:\n%s", req.Role, section)
			}
		}
		if found == 0 {
			t.Fatal("no reviewer or gate request")
		}
	})
	t.Run("first round", func(t *testing.T) {
		h := newHarness(t)
		requireState(t, h.start(), runrec.StateAwaitingApproval)
		found := 0
		for _, req := range h.runner.requests() {
			if req.Role != RoleReviewer && req.Role != RoleGate {
				continue
			}
			found++
			if strings.Contains(req.Brief, "## Check log lines also in round") {
				t.Errorf("%s request in the first round carries a comparison", req.Role)
			}
		}
		if found == 0 {
			t.Fatal("no reviewer or gate request")
		}
	})
}

// S1516 (proposed): the comparison filters the slicer check warnings out of
// both logs before comparing, so shared warning lines are not listed.
func TestCheckLogCompareLeavesOutSlicerWarnings(t *testing.T) {
	dir := t.TempDir()
	var warnings []string
	for i := 0; i < 2000; i++ {
		warnings = append(warnings, fmt.Sprintf("S9999: warning text number %d", i))
	}
	obj := map[string]any{"ok": false, "problems": []string{"S04: bad"}, "warnings": warnings}
	raw, err := json.MarshalIndent(obj, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	log := "$ go test ./...\nFAIL x\n\n$ slicer check --json\n" + string(raw) + "\nFailing tests names TestX\n"
	writeFile(t, filepath.Join(dir, "checks-1.log"), log)
	writeFile(t, filepath.Join(dir, "checks-2.log"), log)
	checks := []runrec.CheckRecord{
		{Round: 1, Command: "go test ./...", Log: "checks-1.log"},
		{Round: 2, Command: "go test ./...", Log: "checks-2.log"},
	}
	section := checkLogCompareSection(dir, checks)
	if section == nil {
		t.Fatal("no section; want the shared non-warning lines")
	}
	if strings.Contains(section.Body, "warning text number") {
		t.Errorf("the section holds warning text:\n%.2000s", section.Body)
	}
	if !strings.Contains(section.Body, "Failing tests names TestX") {
		t.Errorf("the section holds the shared trailing line:\n%s", section.Body)
	}
}
