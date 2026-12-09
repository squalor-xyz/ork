// SPDX-License-Identifier: GPL-3.0-or-later

package engine

import (
	"strings"
	"testing"
)

func TestGrokPlanModeBriefNamesNoOrkAPI(t *testing.T) {
	checkGrokAPIBriefs(t, false)
}

// TestGrokPlanModeBriefPreservesOtherRoles guards against over-filtering.
// ork:passes-on-base
func TestGrokPlanModeBriefPreservesOtherRoles(t *testing.T) {
	checkGrokAPIBriefs(t, true)
}

func checkGrokAPIBriefs(t *testing.T, guards bool) {
	t.Helper()
	input := func(role, vendor string) BriefInput {
		in := baseBrief()
		in.Role, in.Vendor, in.ReadOnly = role, vendor, true
		in.Sections = []BriefSection{*diffBaseSection("abc1234"), {
			Title: "Review",
			Body:  "Review the slice's diff in the worktree. Run `ork api changed` before `git diff` or `git show`. It prints the branch's changed files and the changed functions and tests by name and line range. You may not change the tree. The implementer's report is under Earlier reports.",
		}}
		return in
	}
	check := func(t *testing.T, in BriefInput, absent, present []string) {
		t.Helper()
		got, err := BuildBrief(in)
		if err != nil {
			t.Fatal(err)
		}
		for _, text := range absent {
			t.Run("absent/"+text, func(t *testing.T) {
				if strings.Contains(got, text) {
					t.Errorf("brief contains %q", text)
				}
			})
		}
		for _, text := range present {
			t.Run("present/"+text, func(t *testing.T) {
				if !strings.Contains(got, text) {
					t.Errorf("brief lacks %q", text)
				}
			})
		}
	}
	if !guards {
		for _, vendor := range []string{"grok", "grok-local"} {
			for _, role := range []string{RoleReviewer, RoleGate, RoleArchitect} {
				t.Run(vendor+"/"+role, func(t *testing.T) {
					check(t, input(role, vendor),
						[]string{"ork api changed", "ork api outline", "ork api sym"},
						[]string{"so do not run any", "git diff abc1234", "Do not diff against the base branch by name", "If a test run leaves"})
				})
			}
		}
		return
	}
	// These guards pass on the base: other vendors and write roles keep helpers.
	for _, vendor := range []string{"claude", "codex"} {
		for _, role := range []string{RoleReviewer, RoleGate, RoleArchitect} {
			t.Run(vendor+"/"+role, func(t *testing.T) {
				check(t, input(role, vendor), nil, []string{"Run `ork api changed` before", "or run `ork api changed`, which uses the same base"})
			})
		}
	}
	t.Run("grok/implementer", func(t *testing.T) {
		in := input(RoleImplementer, "grok")
		in.ReadOnly = false
		in.Allow = DefaultImplementerAllowlist("go test ./...")
		check(t, in, nil, []string{"ork api outline"})
	})
}
