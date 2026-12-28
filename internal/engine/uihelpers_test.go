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

// S2170: a read-only Codex reviewer or gate starts in its temp directory, so its
// Helpers say so and tell it to cd into the worktree, and its Your files section
// says the temp directory is the only place it may write.
func TestCodexReviewerBriefNamesItsStartDirectory(t *testing.T) {
	for _, vendor := range []string{"codex", "codex-local"} {
		for _, role := range []string{RoleReviewer, RoleGate} {
			t.Run(vendor+"/"+role, func(t *testing.T) {
				in := baseBrief()
				in.Role, in.Vendor, in.ReadOnly = role, vendor, true
				brief, err := BuildBrief(in)
				if err != nil {
					t.Fatal(err)
				}
				body, _ := section(brief, "## Helpers")
				for _, want := range []string{
					"This run starts in its temp directory `/state/runs/r1/tmp/implementer-1`, not the worktree.",
					"`cd /p/.worktrees/S04 &&`",
				} {
					if !strings.Contains(body, want) {
						t.Errorf("Helpers lacks %q: %s", want, body)
					}
				}
				if strings.Contains(body, "which is the worktree") {
					t.Errorf("Helpers falsely says the current directory is the worktree: %s", body)
				}
				done, _ := section(brief, "## Done when")
				if want := "The one exception is `cd /p/.worktrees/S04 &&` before a command that runs in the worktree"; !strings.Contains(done, want) {
					t.Errorf("Done when lacks %q: %s", want, done)
				}
				in.CheckDir = "/p/.worktrees/S04/sub"
				checkBrief, err := BuildBrief(in)
				if err != nil {
					t.Fatal(err)
				}
				check, _ := section(checkBrief, "## Check folder")
				for _, want := range []string{"Your session starts in its temp directory, not at the worktree root `/p/.worktrees/S04`", "`cd /p/.worktrees/S04 &&`"} {
					if !strings.Contains(check, want) {
						t.Errorf("Check folder lacks %q: %s", want, check)
					}
				}
				for _, banned := range []string{"stays at the worktree root", "Do not change directory"} {
					if strings.Contains(check, banned) {
						t.Errorf("Check folder still says %q: %s", banned, check)
					}
				}
				files, _ := section(brief, "## Your files")
				for _, want := range []string{"only under your temp directory", "That is the only place you may write"} {
					if !strings.Contains(files, want) {
						t.Errorf("Your files lacks %q: %s", want, files)
					}
				}
				for _, banned := range []string{"Edit or Write", "cp "} {
					if strings.Contains(files, banned) {
						t.Errorf("Your files gives a Claude tool form %q: %s", banned, files)
					}
				}
			})
		}
	}
}

// TestUIHelpersKeepWorktreeForOtherRuns guards against broadening the exception.
// ork:passes-on-base
func TestUIHelpersKeepWorktreeForOtherRuns(t *testing.T) {
	for _, tc := range []struct {
		name, role, vendor string
	}{
		{"claude UI", RoleUI, "claude"},
		{"codex architect", RoleArchitect, "codex"},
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
