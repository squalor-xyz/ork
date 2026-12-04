// SPDX-License-Identifier: GPL-3.0-or-later

package engine

import (
	"encoding/json"
	"strings"
	"testing"
)

// TestReviewerBriefMarksImplementerCommandsItsSandboxDenies checks that a
// claude or claude-local reviewer or gate brief marks an implementer-runnable
// Check command that the read-only allowlist denies, and that other roles and
// vendors get no mark (S996). Since S1098 (adj 917) a python3 -m unittest
// line is listed with no mark for every role, the claude reviewer included.
func TestReviewerBriefMarksImplementerCommandsItsSandboxDenies(t *testing.T) {
	const suffix = " (denied in your read-only sandbox: do not run it; judge it from the implementer's report and the checks ork runs)"
	raw, _ := json.Marshal(map[string]any{"id": "S04", "slice": map[string]any{"sections": []map[string]string{{"heading": "Check", "body": "- `go vet ./...`\n- `python3 tests/affected.py --run`\n- `python3 -m unittest discover -s tests`"}}}})
	for _, tc := range []struct {
		name, role, vendor string
		readOnly, marked   bool
	}{
		{"claude reviewer", RoleReviewer, "claude", true, true},
		{"claude-local gate", RoleGate, "claude-local", false, true},
		{"codex reviewer", RoleReviewer, "codex", true, false},
		{"claude spec check", RoleSpecCheck, "claude", false, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			in := baseBrief()
			in.Role, in.Vendor, in.ReadOnly = tc.role, tc.vendor, tc.readOnly
			in.Allow = []string{"Bash(go vet*)", "Bash(python3 tests/affected.py*)", "Bash(python3 -m unittest*)"}
			in.SliceJSON = string(raw)
			got, err := BuildBrief(in)
			if err != nil {
				t.Fatal(err)
			}
			_, runnable, found := strings.Cut(got, "## Implementer-runnable Check commands\n\n")
			runnable, _, _ = strings.Cut(runnable, "\n## ")
			if !found {
				t.Fatalf("no runnable group in the brief:\n%s", got)
			}
			if !strings.Contains(runnable, "- go vet ./...\n") {
				t.Errorf("go vet is not listed without a suffix: %q", runnable)
			}
			python := "- python3 tests/affected.py --run"
			if tc.marked {
				if !strings.Contains(runnable, python+suffix+"\n") {
					t.Errorf("python line lacks the denied suffix: %q", runnable)
				}
			} else if !strings.Contains(runnable, python+"\n") {
				t.Errorf("python line is not listed without a suffix: %q", runnable)
			}
			if unittest := "- python3 -m unittest discover -s tests"; !strings.Contains(runnable, unittest+"\n") {
				t.Errorf("unittest line is not listed without a suffix: %q", runnable)
			}
			if !tc.marked && strings.Contains(got, "denied in your read-only sandbox") {
				t.Errorf("brief carries the denied suffix: %q", runnable)
			}
		})
	}
}
