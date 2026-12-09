// SPDX-License-Identifier: GPL-3.0-or-later

package engine

import (
	"strings"
	"testing"
)

func TestReadOnlyClaudeHelpersSayOrkAPIIsAllowed(t *testing.T) {
	for _, vendor := range []string{"claude", "claude-local"} {
		for _, role := range []string{RoleReviewer, RoleGate, RoleArchitect, RoleUI, RoleSpecCheck, RoleSpecDraft} {
			for _, readOnly := range []bool{true, false} {
				name := vendor + "/" + role + "/role-derived"
				if readOnly {
					name = vendor + "/" + role + "/explicit"
				}
				t.Run(name, func(t *testing.T) {
					in := baseBrief()
					in.Role, in.Vendor, in.ReadOnly = role, vendor, readOnly
					brief, err := BuildBrief(in)
					if err != nil {
						t.Fatal(err)
					}
					helpers, _ := section(brief, "## Helpers")
					if n := strings.Count(helpers, readOnlyHelpersAllowed); n != 1 {
						t.Fatalf("allowed helper sentence count = %d, want 1", n)
					}
				})
			}
		}
	}
}

// TestClaudeHelpersExcluded guards briefs outside S1082.
// ork:passes-on-base
func TestClaudeHelpersExcluded(t *testing.T) {
	for _, tc := range []struct{ role, vendor string }{
		{RoleImplementer, "claude"},
		{RoleReviewer, "codex"},
		{RoleReviewer, "grok"},
	} {
		t.Run(tc.vendor+"/"+tc.role, func(t *testing.T) {
			in := baseBrief()
			in.Role, in.Vendor = tc.role, tc.vendor
			in.ReadOnly = tc.role != RoleImplementer
			brief, err := BuildBrief(in)
			if err != nil {
				t.Fatal(err)
			}
			helpers, _ := section(brief, "## Helpers")
			if strings.Contains(helpers, readOnlyHelpersAllowed) {
				t.Fatal("excluded brief contains allowed helper sentence")
			}
		})
	}
}
