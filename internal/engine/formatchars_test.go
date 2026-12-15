// SPDX-License-Identifier: GPL-3.0-or-later

package engine

import (
	"fmt"
	"reflect"
	"strings"
	"testing"

	"github.com/squalor-xyz/ork/internal/clitest"
	"github.com/squalor-xyz/ork/internal/runrec"
)

func TestFormatCharLines(t *testing.T) {
	lines := []decisionLine{{"a.go", "a\u202eb\u2066"}, {"b.go", "x\u2066"}, {"c.go", "ascii"}, {"d.go", "caf\u00e9"}}
	want := []string{"a.go: U+202E, U+2066: a<U+202E>b<U+2066>", "b.go: U+2066: x<U+2066>"}
	if got := formatCharLines(lines); !reflect.DeepEqual(got, want) {
		t.Errorf("formatCharLines = %q, want %q", got, want)
	}
	many := make([]decisionLine, 21)
	for i := range many {
		many[i] = decisionLine{fmt.Sprint(i), "\u202e"}
	}
	if got := formatCharLines(many); len(got) != 20 || got[19] != "19: U+202E: <U+202E>" {
		t.Errorf("limit = %q, want first 20 findings", got)
	}
}

func TestFormatCharsSection(t *testing.T) {
	if got := formatCharsSection(nil, nil); got != nil {
		t.Errorf("empty section = %#v", got)
	}
	got := formatCharsSection([]decisionLine{{"a.go", "x\u202e"}}, nil)
	want := &BriefSection{Title: "Format characters", Body: "a.go: U+202E: x<U+202E>\n\nInvisible format and bidi control characters change how code reads without changing what tests see. Check each one is intended. This check is advisory and does not block the run."}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("section = %#v, want %#v", got, want)
	}
	got = formatCharsSection(nil, []string{"unavailable"})
	if got == nil || got.Title != "Format characters" || !strings.Contains(got.Body, "Check incomplete: the branch diff against the base could not be read.") {
		t.Errorf("unavailable section = %#v", got)
	}
}

func TestFormatCharsReviewerAndGateBriefs(t *testing.T) {
	h := timedEventsHarness(t, timedReport(), clitest.Route{Stdout: decisionDiff("source.go", "+a\u202e\n")})
	requireState(t, h.start(), runrec.StateAwaitingApproval)
	seen := map[string]bool{}
	for _, req := range h.runner.requests() {
		if req.Role != RoleReviewer && req.Role != RoleGate {
			continue
		}
		seen[string(req.Role)] = true
		if !strings.Contains(req.Brief, "## Format characters\n\nsource.go: U+202E: a<U+202E>") {
			t.Errorf("%s brief lacks format character finding", req.Role)
		}
	}
	if !seen[string(RoleReviewer)] || !seen[string(RoleGate)] {
		t.Errorf("missing reviewer or gate: %v", seen)
	}
}
