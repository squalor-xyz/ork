// SPDX-License-Identifier: GPL-3.0-or-later

package daemon

import (
	"context"
	"slices"
	"testing"

	"github.com/squalor-xyz/ork/internal/agent/claude"
	"github.com/squalor-xyz/ork/internal/engine"
	"github.com/squalor-xyz/ork/internal/runrec"
)

// A claude or claude-local reviewer and gate get one extra read-only entry; the
// other read-only roles do not. S1041 (adj 919): read-only git check-ignore
// pinned to the worktree. S1098 (adj 917): python3 -m unittest.
func TestClaudeRunnerGivesReviewerAndGateReadOnlyEntries(t *testing.T) {
	for _, tc := range []struct{ name, entry string }{
		{"TestClaudeRunnerGivesReviewerAndGateCheckIgnore", "Bash(git -C /work/tree check-ignore*)"},
		{"TestClaudeRunnerGivesReviewerAndGatePythonUnittest", "Bash(python3 -m unittest*)"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			assertReviewerAndGateOnlyEntry(t, tc.entry)
		})
	}
}

// assertReviewerAndGateOnlyEntry checks that a read-only claude or
// claude-local reviewer and gate get entry in the Spec allowlist (and the
// claude-local hook), and that the architect, spec check and UI pass do not.
func assertReviewerAndGateOnlyEntry(t *testing.T, entry string) {
	t.Helper()
	for _, vendor := range []string{"claude", "claude-local"} {
		for _, tc := range []struct {
			name, role string
			want       bool
		}{
			{"reviewer", engine.RoleReviewer, true},
			{"gate", engine.RoleGate, true},
			{"architect", engine.RoleArchitect, false},
			{"spec check", engine.RoleSpecCheck, false},
			{"UI pass", engine.RoleUI, false},
		} {
			t.Run(vendor+"/"+tc.name, func(t *testing.T) {
				var spec claude.Spec
				var hook []string
				r := claudeRunner{
					approval: func(_ context.Context, _ engine.Request, allow []string, _ string) (string, func() []runrec.DeniedCommand, error) {
						hook = slices.Clone(allow)
						return "hook", func() []runrec.DeniedCommand { return nil }, nil
					},
					round: func(_ context.Context, s claude.Spec) (claude.Round, error) {
						spec = s
						return claude.Round{Class: claude.ClassOK}, nil
					},
				}
				if _, err := r.Run(context.Background(), engine.Request{Vendor: vendor, Role: tc.role, ReadOnly: true, Worktree: "/work/tree", TempDir: t.TempDir(), TMPDir: "/state/t/run/role-1", Brief: "brief"}); err != nil {
					t.Fatal(err)
				}
				if got := slices.Contains(spec.Allowlist, entry); got != tc.want {
					t.Errorf("Spec contains %s = %v, want %v", entry, got, tc.want)
				}
				if got, want := slices.Contains(hook, entry), tc.want && vendor == "claude-local"; got != want {
					t.Errorf("hook contains %s = %v, want %v", entry, got, want)
				}
			})
		}
	}
}
