// SPDX-License-Identifier: GPL-3.0-or-later

package engine

import (
	"reflect"
	"strings"
	"testing"

	"github.com/squalor-xyz/ork/internal/runrec"
)

const threeFindings = "1. a.go:1 first finding.\n2. b.go:2 second finding.\n3. c.go:3 third finding."

const oneOfThree = "Finding 1 of 3 (adj 1085): fix this one only. The reviewer reviews the whole diff again after this round."

func useImplementer(h *harness, vendor string) {
	h.cfg.Lineup[RoleImplementer] = []runrec.LineupEntry{{Vendor: vendor, Model: "model"}}
}

// implementerBrief returns the brief of the implementer's round n.
func implementerBrief(t *testing.T, h *harness, n int) string {
	t.Helper()
	for _, req := range h.runner.requests() {
		if req.Role == RoleImplementer && req.Round == n {
			return req.Brief
		}
	}
	t.Fatalf("no implementer round %d in %v", n, h.runner.roles())
	return ""
}

// fixRoundBrief runs a slice whose reviewer reports findings once, with the
// implementer on vendor, and returns the first fix round's brief.
func fixRoundBrief(t *testing.T, vendor, findings string) (*harness, string) {
	t.Helper()
	h := newHarness(t)
	useImplementer(h, vendor)
	reviewerSays(h, findingsReview(findings))
	requireState(t, h.start(), runrec.StateAwaitingApproval)
	return h, implementerBrief(t, h, 2)
}

// findingsOf cuts a brief to its Review findings section, for a short failure.
func findingsOf(brief string) string {
	_, rest, ok := strings.Cut(brief, "\n## Review findings\n")
	if !ok {
		return "(no Review findings section)"
	}
	section, _, _ := strings.Cut(rest, "\n## Tracking")
	return section[:min(len(section), 700)]
}

func requireOneFinding(t *testing.T, brief string) {
	t.Helper()
	for _, want := range []string{"## Review findings", "### Reviewer report (reviewer-1)\n\n1. a.go:1 first finding.\n\n" + oneOfThree} {
		if !strings.Contains(brief, want) {
			t.Errorf("fix round brief lacks %q:\n%s", want, findingsOf(brief))
		}
	}
	for _, not := range []string{"second finding", "third finding"} {
		if strings.Contains(brief, not) {
			t.Errorf("fix round brief carries %q", not)
		}
	}
}

func requireAllFindings(t *testing.T, brief string) {
	t.Helper()
	for _, want := range []string{"## Review findings", "The reviewer's report is below.", "first finding", "second finding", "third finding"} {
		if !strings.Contains(brief, want) {
			t.Errorf("fix round brief lacks %q:\n%s", want, findingsOf(brief))
		}
	}
	if strings.Contains(brief, "Finding 1 of") {
		t.Errorf("fix round brief takes one finding:\n%s", findingsOf(brief))
	}
}

func TestLocalImplementerFixRoundTakesOneFinding(t *testing.T) {
	for _, tc := range []struct{ name, vendor string }{
		{"TestLocalImplementerFixRoundTakesOneFinding", "claude-local"},
		{"TestCodexLocalFixRoundTakesOneFinding", "codex-local"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, brief := fixRoundBrief(t, tc.vendor, threeFindings)
			requireOneFinding(t, brief)
		})
	}
}

// ork:passes-on-base
func TestCloudImplementerFixRoundTakesAllFindings(t *testing.T) {
	h, brief := fixRoundBrief(t, "claude", threeFindings)
	requireAllFindings(t, brief)
	if got, want := h.runner.roles(), []string{"implementer-1", "reviewer-1", "implementer-2", "gate-2"}; !reflect.DeepEqual(got, want) {
		t.Errorf("role rounds %v, want %v", got, want)
	}
}

// ork:passes-on-base
func TestGrokLocalFixRoundTakesAllFindings(t *testing.T) {
	_, brief := fixRoundBrief(t, "grok-local", threeFindings)
	requireAllFindings(t, brief)
}

// ork:passes-on-base
func TestLocalImplementerSingleFindingIsUnchanged(t *testing.T) {
	h, brief := fixRoundBrief(t, "claude-local", "1. a.go:1 first finding.")
	for _, want := range []string{"The reviewer's report is below.", "## (A) Correctness\n1. a.go:1 first finding."} {
		if !strings.Contains(brief, want) {
			t.Errorf("fix round brief lacks %q:\n%s", want, findingsOf(brief))
		}
	}
	if strings.Contains(brief, "Finding 1 of") {
		t.Errorf("a single finding is not split:\n%s", findingsOf(brief))
	}
	if got, want := h.runner.roles(), []string{"implementer-1", "reviewer-1", "implementer-2", "gate-2"}; !reflect.DeepEqual(got, want) {
		t.Errorf("role rounds %v, want %v", got, want)
	}
}

// localUIFixBrief runs a slice with a UI pass and a claude-local implementer
// whose reviewer and UI pass report once, and returns the fix round's brief.
func localUIFixBrief(t *testing.T, reviewer, ui string) string {
	t.Helper()
	h := uiHarness(t, tuiFiles)
	useImplementer(h, "claude-local")
	h.runner.script = func(req Request, _ int) (Result, error) {
		if req.Round == 1 {
			switch req.Role {
			case RoleReviewer:
				return Result{Exit: ExitOK, Session: "sess-reviewer", Report: findingsReview(reviewer)}, nil
			case RoleUI:
				return Result{Exit: ExitOK, Session: "sess-ui", Report: findingsReview(ui)}, nil
			}
		}
		return Result{}, nil
	}
	requireState(t, h.start(), runrec.StateAwaitingApproval)
	return implementerBrief(t, h, 2)
}

func TestLocalImplementerUIAndReviewerFindingsTakeOne(t *testing.T) {
	t.Run("the reviewer first", func(t *testing.T) {
		// Both reports tag their findings, so the reviewer's goes first (adj 1099).
		brief := localUIFixBrief(t, "- [fix] a.go:1 first finding.\n- [fix] b.go:2 second finding.", "- [fix] model.go:10 the hint clips")
		want := "### Reviewer report (reviewer-1)\n\n- [fix] a.go:1 first finding.\n\n" + oneOfThree
		if !strings.Contains(brief, want) {
			t.Errorf("fix round brief lacks %q:\n%s", want, findingsOf(brief))
		}
		for _, not := range []string{"second finding", "the hint clips", "### UI pass report"} {
			if strings.Contains(brief, not) {
				t.Errorf("fix round brief carries %q", not)
			}
		}
	})
	t.Run("the UI pass alone", func(t *testing.T) {
		brief := localUIFixBrief(t, "nothing", "- [fix] model.go:10 the hint clips\n- [fix] model.go:20 the title wraps")
		want := "### UI pass report (ui-1)\n\n- [fix] model.go:10 the hint clips\n\nFinding 1 of 2 (adj 1085): fix this one only."
		if !strings.Contains(brief, want) || strings.Contains(brief, "the title wraps") || strings.Contains(brief, "### Reviewer report") {
			t.Errorf("fix round brief:\n%s", findingsOf(brief))
		}
	})
}

// The one finding is the first [fix] tagged one, not an untagged intro line
// ahead of it (S1226; adj 1099).
func TestLocalImplementerFixRoundPrefersATaggedFinding(t *testing.T) {
	t.Run("an intro line before tagged items", func(t *testing.T) {
		_, brief := fixRoundBrief(t, "claude-local", "Most severe first.\n\n- [fix] a.go:1 one\n- [fix] a.go:2 two")
		want := "### Reviewer report (reviewer-1)\n\n- [fix] a.go:1 one\n\nFinding 1 of 3 (adj 1085): fix this one only."
		if !strings.Contains(brief, want) || strings.Contains(brief, "Most severe first.") || strings.Contains(brief, "a.go:2") {
			t.Errorf("fix round brief:\n%s", findingsOf(brief))
		}
	})
	t.Run("a tagged UI finding before untagged reviewer text", func(t *testing.T) {
		brief := localUIFixBrief(t, "1. a.go:1 first finding.\n2. b.go:2 second finding.", "- [fix] model.go:10 the hint clips")
		want := "### UI pass report (ui-1)\n\n- [fix] model.go:10 the hint clips\n\nFinding 1 of 3 (adj 1085): fix this one only."
		if !strings.Contains(brief, want) || strings.Contains(brief, "first finding") || strings.Contains(brief, "### Reviewer report") {
			t.Errorf("fix round brief:\n%s", findingsOf(brief))
		}
	})
}

// A findings file that holds both reports whole is not a one-finding round.
//
// ork:passes-on-base
func TestCloudImplementerFixRoundWithAUIPassGoesToTheGate(t *testing.T) {
	h := uiHarness(t, tuiFiles)
	h.runner.script = func(req Request, _ int) (Result, error) {
		if req.Round == 1 && (req.Role == RoleReviewer || req.Role == RoleUI) {
			return Result{Exit: ExitOK, Session: "sess-" + req.Role, Report: findingsReview(threeFindings)}, nil
		}
		return Result{}, nil
	}
	requireState(t, h.start(), runrec.StateAwaitingApproval)
	if got, want := sortedRoles(h), []string{"implementer-1", "reviewer-1", "ui-1", "implementer-2", "gate-2"}; !reflect.DeepEqual(got, want) {
		t.Errorf("role rounds %v, want %v", got, want)
	}
}

func TestLocalImplementerOneFindingRoundIsReviewedAgain(t *testing.T) {
	two := "1. a.go:1 first finding.\n2. b.go:2 second finding."

	t.Run("with the UI pass, after a red check round", func(t *testing.T) {
		h := uiHarness(t, tuiFiles)
		useImplementer(h, "claude-local")
		reviewerSays(h, findingsReview(two))
		green := CheckOutput{OK: true, Output: "ok\n"}
		red := CheckOutput{OK: false, Output: "FAIL one\n"}
		// Round 2's check is red twice: ork retries a red check once.
		h.checks.outputs = []CheckOutput{green, red, red, green}
		requireState(t, h.start(), runrec.StateAwaitingApproval)
		want := []string{"implementer-1", "reviewer-1", "ui-1", "implementer-2", "implementer-3", "reviewer-3", "ui-3", "gate-3"}
		// The reviewer and the UI pass of a round run in parallel, in any order.
		got := h.runner.roles()
		for i := 1; i < len(got); i++ {
			if strings.HasPrefix(got[i-1], "ui-") && strings.HasPrefix(got[i], "reviewer-") {
				got[i-1], got[i] = got[i], got[i-1]
			}
		}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("role rounds %v, want %v", got, want)
		}
		if brief := implementerBrief(t, h, 3); !strings.Contains(brief, "## Checks failed") {
			t.Errorf("round 3 does not fix the checks")
		}
	})

	t.Run("until one finding is left", func(t *testing.T) {
		h := newHarness(t)
		useImplementer(h, "claude-local")
		h.runner.script = func(req Request, _ int) (Result, error) {
			if req.Role == RoleReviewer {
				findings := two
				if req.Round > 1 {
					findings = "1. b.go:2 second finding."
				}
				return Result{Exit: ExitOK, Session: "sess-reviewer", Report: findingsReview(findings)}, nil
			}
			return Result{}, nil
		}
		requireState(t, h.start(), runrec.StateAwaitingApproval)
		want := []string{"implementer-1", "reviewer-1", "implementer-2", "reviewer-2", "implementer-3", "gate-3"}
		if got := h.runner.roles(); !reflect.DeepEqual(got, want) {
			t.Errorf("role rounds %v, want %v", got, want)
		}
	})

	t.Run("before the architect", func(t *testing.T) {
		h := newHarness(t)
		useImplementer(h, "claude-local")
		h.cfg.Lineup[RoleArchitect] = []runrec.LineupEntry{{Vendor: "claude", Model: "opus", Effort: "medium"}}
		h.runner.script = func(req Request, _ int) (Result, error) {
			switch {
			case req.Role == RoleReviewer && req.Round == 1:
				return Result{Exit: ExitOK, Session: "sess-reviewer", Report: findingsReview(two)}, nil
			case req.Role == RoleArchitect:
				return Result{Exit: ExitOK, Session: "sess-architect", Report: "No change-now findings.\n\n## Owner needed\n\nnone\n"}, nil
			}
			return Result{}, nil
		}
		requireState(t, h.start(), runrec.StateAwaitingApproval)
		want := []string{"implementer-1", "reviewer-1", "implementer-2", "reviewer-2", "architect-2", "implementer-3", "gate-3"}
		if got := h.runner.roles(); !reflect.DeepEqual(got, want) {
			t.Errorf("role rounds %v, want %v", got, want)
		}
	})
}
