// SPDX-License-Identifier: GPL-3.0-or-later

package engine

import (
	"errors"
	"fmt"
	"reflect"
	"strings"
	"testing"

	"github.com/squalor-xyz/ork/internal/clitest"
	"github.com/squalor-xyz/ork/internal/runrec"
)

func TestWhitespaceDriftLines(t *testing.T) {
	cases := []struct {
		name, path, old, new string
		want                 []string
	}{
		{"drift", "a.cs", `x = $"{a}, {b}";`, `x = $"{c},{b}";`, []string{`a.cs: x = $"{c},{b}";`}},
		{"word", "a.cs", "foo bar", "baz bar", nil},
		{"added-return", "a.cs", "\treturn nil", "\treturn x, nil", nil},
		{"added-condition", "a.cs", "if a {", "if a && b {", nil},
		{"indent", "a.cs", "  foo bar", "    foo bar", nil},
		{"unequal", "a.cs", "foo + bar\n-abc def", "foo+ bar", nil},
		{"slicer", ".slicer/a", "foo + bar", "foo+ bar", nil},
		{"test", "a_test.go", "foo + bar", "foo+ bar", nil},
		{"rewrapped-list", "a.go", `u("(--bell, --notify, --auto-land)")`, `u("(--bell, --mute, " +` + "\n" + `+"--notify,--auto-land)")`, []string{`a.go: "--notify,--auto-land)")`}},
		{"added-line-beside", "a.go", `u("(--notify, --auto-land)")`, "// flags\n+" + `u("(--notify,--auto-land)")`, []string{`a.go: u("(--notify,--auto-land)")`}},
		{"tight-before", "a.go", `u("a, b")` + "\n" + `-u("a,b")`, "// c\n+// d\n+" + `u("a,b")`, nil},
		{"other-items", "a.go", `u("a, b")`, "// c\n+" + `u("a, b, c,d")`, nil},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			diff := fmt.Sprintf("diff --git a/%s b/%s\n--- a/%s\n+++ b/%s\n@@ -1 +1 @@\n-%s\n+%s\n", tc.path, tc.path, tc.path, tc.path, tc.old, tc.new)
			if got := whitespaceDriftLines(diff); !reflect.DeepEqual(got, tc.want) {
				t.Errorf("got %q, want %q", got, tc.want)
			}
		})
	}
}

func TestWhitespaceDriftSection(t *testing.T) {
	if got := whitespaceDriftSection("", nil); got != nil {
		t.Errorf("empty = %#v", got)
	}
	diff := "diff --git a/a b/a\n+++ b/a\n@@ -1 +1 @@\n-foo + bar\n+foo+ bar\n"
	want := &BriefSection{Title: "Whitespace drift", Body: "a: foo+ bar\n\nEach line changed its inner spacing, not only its words. Check each spacing change is intended. This check is advisory and does not block the run."}
	if got := whitespaceDriftSection(diff, nil); !reflect.DeepEqual(got, want) {
		t.Errorf("section = %#v, want %#v", got, want)
	}
	if got := whitespaceDriftSection("", errors.New("read")); !reflect.DeepEqual(got, &BriefSection{Title: "Whitespace drift", Body: "Check incomplete: the branch diff against the base could not be read.\n\nThis check is advisory and does not block the run."}) {
		t.Errorf("unreadable = %#v", got)
	}
}

func TestWhitespaceDriftReviewerAndGateBriefs(t *testing.T) {
	h := timedEventsHarness(t, timedReport(), clitest.Route{Stdout: decisionDiff("source.go", "-foo + bar\n+foo+ bar\n")})
	requireState(t, h.start(), runrec.StateAwaitingApproval)
	seen := map[string]bool{}
	for _, req := range h.runner.requests() {
		if req.Role != RoleReviewer && req.Role != RoleGate {
			continue
		}
		seen[string(req.Role)] = true
		if !strings.Contains(req.Brief, "## Whitespace drift\n\nsource.go: foo+ bar") {
			t.Errorf("%s brief lacks whitespace drift finding", req.Role)
		}
	}
	if !seen[string(RoleReviewer)] || !seen[string(RoleGate)] {
		t.Errorf("missing reviewer or gate: %v", seen)
	}
}
