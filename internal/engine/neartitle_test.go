// SPDX-License-Identifier: GPL-3.0-or-later

package engine

import (
	"context"
	"strings"
	"testing"
)

const (
	nearTitleShort = "name every commit in Files changed after the spec"
	nearTitleLong  = "name every post-spec commit in the Files changed list instead of \"and N more\", so each diff can be read"
)

func TestTitleNearlyMatches(t *testing.T) {
	for _, tc := range []struct {
		name, a, b string
		want       bool
	}{
		{"shorter first", nearTitleShort, nearTitleLong, true},
		{"longer first", nearTitleLong, nearTitleShort, true},
		{"equal three words", "alpha beta gamma", "alpha beta gamma", true},
		{"equal two words", "alpha beta", "alpha beta", false},
		{"three of five", "alpha beta gamma delta epsilon", "alpha beta gamma zeta eta", false},
		{"no content words", "the and a", nearTitleShort, false},
		{"no content words reversed", nearTitleShort, "the and a", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := titleNearlyMatches(tc.a, tc.b); got != tc.want {
				t.Fatalf("titleNearlyMatches(%q, %q) = %v, want %v", tc.a, tc.b, got, tc.want)
			}
		})
	}
}

func TestDirectionDigestListsANearTitleAsDuplicate(t *testing.T) {
	items := []directionItem{
		{id: "S383", title: nearTitleShort, status: "started"},
		{id: "S973", title: nearTitleLong, status: "open", noSpec: true},
		{id: "S561", title: "unrelated storage policy work", status: "open", noSpec: true},
	}
	e, rec := directionFixture(t, items, nil, false, "unrelated prose")
	body := e.directionSection(context.Background(), rec).Body
	start, end := strings.Index(body, "Likely duplicates"), strings.Index(body, "Open items that touch")
	if start < 0 || end < start {
		t.Fatalf("missing duplicate group:\n%s", body)
	}
	if !strings.Contains(body[start:end], "- S973 ") || strings.Count(body, "- S973 ") != 1 {
		t.Errorf("S973 must appear once under Likely duplicates:\n%s", body)
	}
	other := strings.Index(body, "Other open items")
	if other < 0 || !strings.Contains(body[other:], "- S561 ") || strings.Contains(body[start:end], "S561") {
		t.Errorf("unrelated S561 must remain under Other open items:\n%s", body)
	}
}
