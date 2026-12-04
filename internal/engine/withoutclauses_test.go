// SPDX-License-Identifier: GPL-3.0-or-later

package engine

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"
)

const exclusionImplement = "1. Call `f` (`a.go:3`).\n2. Call `resolve` with the closure, without `entry.file`.\n3. Build it without `x` and without `y`.\n4. Without `z`, run it."

var exclusionLines = []string{
	"- `entry.file`: 2. Call `resolve` with the closure, without `entry.file`.",
	"- `x`: 3. Build it without `x` and without `y`.",
	"- `y`: 3. Build it without `x` and without `y`.",
	"- `z`: 4. Without `z`, run it.",
}

func TestWithoutClauses(t *testing.T) {
	cases := []struct {
		name, text string
		want       []string
	}{
		{"ordered", exclusionImplement, exclusionLines},
		{"no span", "Run it without the file.", nil},
		{"empty", "", nil},
		{"duplicate", "Run without `x` and without `x`.", []string{"- `x`: Run without `x` and without `x`."}},
		{"trim and reset", "  without `x`  \n\twithout `x`\t", []string{"- `x`: without `x`", "- `x`: without `x`"}},
		{"boundary", "notwithout `x`", nil},
		{"multiline span", "without `x\ny`", nil},
		{"whitespace", "WITHOUT\t`x`", []string{"- `x`: WITHOUT\t`x`"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := withoutClauses(tc.text); !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("got %q; want %q", got, tc.want)
			}
		})
	}
}

func exclusionBriefInput(t *testing.T, role string, implement string) BriefInput {
	t.Helper()
	in := baseBrief()
	in.Role, in.Vendor, in.ReadOnly = role, "claude", role != RoleImplementer
	raw, err := json.Marshal(map[string]any{"slice": map[string]any{"sections": []map[string]string{{"heading": "Implement", "body": implement}}}})
	if err != nil {
		t.Fatal(err)
	}
	in.SliceJSON = string(raw)
	return in
}

func TestReviewerBriefListsImplementExclusions(t *testing.T) {
	for _, role := range []string{RoleReviewer, RoleGate} {
		t.Run(role, func(t *testing.T) {
			brief, err := BuildBrief(exclusionBriefInput(t, role, exclusionImplement))
			if err != nil {
				t.Fatal(err)
			}
			const heading = "\n## Implement exclusions\n"
			if got := strings.Count(brief, heading); got != 1 {
				t.Fatalf("Implement exclusions section count = %d; want 1", got)
			}
			_, section, _ := strings.Cut(brief, heading)
			section, _, _ = strings.Cut(section, "## ")
			const note = "Each line above is an Implement step that says to do something without a named value. At each place the change does it, check that no argument, variable or struct passed there still holds that value, for example a list built earlier that includes it."
			want := "\n" + strings.Join(exclusionLines, "\n") + "\n\n" + note + "\n\n"
			if section != want {
				t.Fatalf("section = %q; want %q", section, want)
			}
		})
	}
}

// TestImplementExclusionsAbsent guards roles and inputs that must stay unchanged.
// ork:passes-on-base
func TestImplementExclusionsAbsent(t *testing.T) {
	for _, tc := range []struct {
		name, role, implement string
		carve                 bool
	}{
		{"implementer", RoleImplementer, exclusionImplement, false},
		{"ui", RoleUI, exclusionImplement, false},
		{"spec-check", RoleSpecCheck, exclusionImplement, false},
		{"carve", RoleSpecCheck, exclusionImplement, true},
		{"no clauses", RoleReviewer, "Run without the file.", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			in := exclusionBriefInput(t, tc.role, tc.implement)
			in.Carve = tc.carve
			brief, err := BuildBrief(in)
			if err != nil {
				t.Fatal(err)
			}
			if strings.Contains(brief, "\n## Implement exclusions\n") {
				t.Fatal("unexpected Implement exclusions section")
			}
		})
	}
}
