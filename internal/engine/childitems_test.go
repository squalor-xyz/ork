// SPDX-License-Identifier: GPL-3.0-or-later

package engine

import (
	"reflect"
	"strings"
	"testing"

	"github.com/squalor-xyz/ork/internal/clitest"
	"github.com/squalor-xyz/ork/internal/runrec"
)

func TestRequiresChildItems(t *testing.T) {
	cases := []struct {
		name string
		raw  string
		want bool
	}{
		{"prose parent", sectionsSliceJSON(t, "S81", [2]string{"Check", "- child slices are filed with parent S81"}), true},
		{"flag space", sectionsSliceJSON(t, "S81", [2]string{"Check", "- `slicer list --parent S81 --json --lean`"}), true},
		{"flag equals lowercase", sectionsSliceJSON(t, "S81", [2]string{"Check", "- `slicer list --parent=s81`"}), true},
		{"wrapped newline", sectionsSliceJSON(t, "S81", [2]string{"Check", "- child slices are filed with parent\nS81"}), true},
		{"wrapped tab", sectionsSliceJSON(t, "S81", [2]string{"Check", "- child slices are filed with parent\tS81"}), true},
		{"nonbreaking space", sectionsSliceJSON(t, "S81", [2]string{"Check", "- child slices are filed with parent\u00a0S81"}), true},
		{"longer id", sectionsSliceJSON(t, "S81", [2]string{"Check", "- child slices are filed with parent S810"}), false},
		{"shorter id", sectionsSliceJSON(t, "S81", [2]string{"Check", "- child slices are filed with parent S8"}), false},
		{"no parent id", sectionsSliceJSON(t, "S81", [2]string{"Check", "- `slicer list --json --lean`\n- child slices are filed"}), false},
		{"only in why", sectionsSliceJSON(t, "S81", [2]string{"Why", "parent S81"}, [2]string{"Check", "- go test ./..."}), false},
		{"only in implement", sectionsSliceJSON(t, "S81", [2]string{"Implement", "1. parent S81"}, [2]string{"Check", "- go test ./..."}), false},
		{"not json", "not json", false},
	}
	for _, tc := range cases {
		if got := requiresChildItems(tc.raw, "S81"); got != tc.want {
			t.Errorf("%s: requiresChildItems = %v, want %v", tc.name, got, tc.want)
		}
	}
	if requiresChildItems(cases[0].raw, "") {
		t.Errorf("empty item gives true")
	}
}

// childItemsHarness routes a Check naming item as a parent and a list route
// with the given answers.
func childItemsHarness(t *testing.T, list func(W string) clitest.Route) *harness {
	t.Helper()
	return newHarness(t, func(o *harnessOpts) {
		o.routesFor = func(P, W string) []clitest.Route {
			routes := []clitest.Route{
				{Tool: "slicer", Args: []string{"show", item, "--json", "--lean", "--root", W},
					Stdout: sectionsSliceJSON(t, item, [2]string{"Check", "- child items are filed with parent " + item})},
				list(W),
			}
			return append(routes, presentWorktreeRoutes(P, W)...)
		}
	})
}

func TestRoundCheckFailsOnMissingChildItems(t *testing.T) {
	line := "Check requires child items with parent " + item + ", but slicer list shows none; file them in the worktree with slicer add --parent " + item + "."
	h := childItemsHarness(t, func(W string) clitest.Route {
		return clitest.Route{Tool: "slicer", Args: []string{"list", "--parent", item, "--all", "--json", "--lean", "--root", W}, Seq: []clitest.Reply{{Stdout: "[]"}, {Stdout: `[{"id":"S99"}]`}}}
	})
	rec := requireState(t, h.start(), runrec.StateAwaitingApproval)
	if got, want := h.runner.roles(), []string{"implementer-1", "implementer-2", "reviewer-2", "gate-2"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("role rounds %v, want %v", got, want)
	}
	if len(rec.Checks) < 2 || rec.Checks[0].OK || !rec.Checks[1].OK {
		t.Fatalf("checks: %+v", rec.Checks)
	}
	if log := h.readReport(rec, "checks-1.log"); !strings.Contains(log, "\n"+line+"\n") {
		t.Errorf("checks-1.log lacks the line:\n%s", log)
	}
	if log := h.readReport(rec, "checks-2.log"); strings.Contains(log, line) {
		t.Errorf("checks-2.log holds the line:\n%s", log)
	}
	if brief := h.runner.requests()[1].Brief; !strings.Contains(brief, "Failed checks:\n"+line) {
		t.Errorf("the fix brief lacks the line under Failed checks:\n%.3000s", brief)
	}
}

func TestRoundCheckChildItemsListFailureIsNotRed(t *testing.T) {
	h := childItemsHarness(t, func(W string) clitest.Route {
		return clitest.Route{Tool: "slicer", Args: []string{"list", "--parent", item, "--all", "--json", "--lean", "--root", W}, Exit: 1}
	})
	rec := requireState(t, h.start(), runrec.StateAwaitingApproval)
	if len(rec.Checks) != 1 || !rec.Checks[0].OK {
		t.Fatalf("checks: %+v", rec.Checks)
	}
	log := h.readReport(rec, "checks-1.log")
	if !strings.Contains(log, "could not run: slicer list --parent") {
		t.Errorf("checks-1.log lacks the could not run line:\n%s", log)
	}
	if strings.Contains(log, "Check requires child items") {
		t.Errorf("checks-1.log holds the red line:\n%s", log)
	}
}
