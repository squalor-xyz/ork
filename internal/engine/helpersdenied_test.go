// SPDX-License-Identifier: GPL-3.0-or-later

package engine

import (
	"strings"
	"testing"
)

// TestBriefHelpersWhenTheAllowlistDeniesOrkAPI: an implementer or part brief
// whose allowlist admits no ork api command says the helpers are denied and
// points to Grep and ranged Read; other briefs keep the helper text (S994).
func TestBriefHelpersWhenTheAllowlistDeniesOrkAPI(t *testing.T) {
	const denied = "This project's implementer allowlist does not admit `ork api`, so the ork api helpers are denied in this run. Use Grep to find a symbol and Read in line ranges instead."
	const outline = "Run `ork api outline PATH`"
	noAPI := []string{"Read", "Grep", "Bash(git diff*)", "Bash(python3 -m unittest*)"}
	for _, tc := range []struct {
		name, role string
		allow      []string
		readOnly   bool
		wantDenied bool
	}{
		{"implementer without ork api", RoleImplementer, noAPI, false, true},
		{"part without ork api", RolePart, noAPI, false, true},
		{"implementer default allowlist", RoleImplementer, DefaultImplementerAllowlist(""), false, false},
		{"implementer empty allowlist", RoleImplementer, nil, false, false},
		{"read-only reviewer", RoleReviewer, noAPI, true, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			in := baseBrief()
			in.Role, in.Vendor, in.Allow, in.ReadOnly = tc.role, "claude", tc.allow, tc.readOnly
			got, err := BuildBrief(in)
			if err != nil {
				t.Fatal(err)
			}
			if n := strings.Count(got, "\n## Helpers\n"); n != 1 {
				t.Fatalf("## Helpers count = %d", n)
			}
			body, _ := section(got, "## Helpers")
			body = strings.TrimSpace(body)
			if tc.wantDenied {
				if body != denied {
					t.Fatalf("helpers section = %q, want %q", body, denied)
				}
				if strings.Contains(body, "ork api outline PATH") {
					t.Fatalf("helpers section names ork api outline PATH:\n%s", body)
				}
				return
			}
			if !strings.Contains(body, outline) {
				t.Fatalf("helpers section lacks %q\n%s", outline, body)
			}
			if strings.Contains(body, denied) {
				t.Fatalf("helpers section holds the denied sentence:\n%s", body)
			}
		})
	}
}
