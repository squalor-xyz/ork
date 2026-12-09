// SPDX-License-Identifier: GPL-3.0-or-later

package engine

import (
	"strings"
	"testing"
)

func TestCodexUIBriefSaysHelpersCannotReadTheWorktree(t *testing.T) {
	for _, vendor := range []string{"codex", "codex-local"} {
		t.Run(vendor, func(t *testing.T) {
			in := baseBrief()
			in.Role, in.Vendor, in.ReadOnly = RoleUI, vendor, true
			brief, err := BuildBrief(in)
			if err != nil {
				t.Fatal(err)
			}
			body, _ := section(brief, "## Helpers")
			for _, want := range []string{
				"This run starts in your renders directory `/state/runs/r1/tmp/implementer-1/renders`, not the worktree",
				"The ork api commands read the current directory and take no --root flag, so they cannot read the worktree in this run.",
				"Read worktree files by absolute path under `/p/.worktrees/S04` instead.",
			} {
				if !strings.Contains(body, want) {
					t.Errorf("Helpers lacks %q: %s", want, body)
				}
			}
			if strings.Contains(body, "which is the worktree") {
				t.Errorf("Helpers falsely says the current directory is the worktree: %s", body)
			}
		})
	}
}

// TestUIHelpersKeepWorktreeForOtherRuns guards against broadening the exception.
// ork:passes-on-base
func TestUIHelpersKeepWorktreeForOtherRuns(t *testing.T) {
	for _, tc := range []struct {
		name, role, vendor string
	}{
		{"claude UI", RoleUI, "claude"},
		{"codex reviewer", RoleReviewer, "codex"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			in := baseBrief()
			in.Role, in.Vendor, in.ReadOnly = tc.role, tc.vendor, true
			brief, err := BuildBrief(in)
			if err != nil {
				t.Fatal(err)
			}
			body, _ := section(brief, "## Helpers")
			if !strings.Contains(body, "which is the worktree") {
				t.Errorf("Helpers lacks the worktree starting directory: %s", body)
			}
			if strings.Contains(body, "renders directory") {
				t.Errorf("Helpers incorrectly names the renders directory: %s", body)
			}
		})
	}
}
