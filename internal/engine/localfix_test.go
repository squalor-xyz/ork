// SPDX-License-Identifier: GPL-3.0-or-later

package engine

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/squalor-xyz/ork/internal/runrec"
)

const threeFindings = "1. a.go:1 first finding.\n2. b.go:2 second finding.\n3. c.go:3 third finding."

const twoFindings = "1. a.go:1 first finding.\n2. b.go:2 second finding."

// allFindingsNote ends the findings file of a local fix round that took more
// than one finding (adj 1435).
const allFindingsNote = "Fix every finding above (adj 1435). The reviewer reviews the whole diff again after this round."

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

func TestLocalImplementerFixRoundTakesAllFindings(t *testing.T) {
	for _, tc := range []struct{ name, vendor string }{
		{"TestLocalImplementerFixRoundTakesAllFindings", "claude-local"},
		{"TestCodexLocalFixRoundTakesAllFindings", "codex-local"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, brief := fixRoundBrief(t, tc.vendor, threeFindings)
			for _, want := range []string{"## Review findings", "first finding", "second finding", "third finding"} {
				if !strings.Contains(brief, want) {
					t.Errorf("fix round brief lacks %q:\n%s", want, findingsOf(brief))
				}
			}
			// The note is the last line of the findings, and the next section follows it.
			if !strings.Contains(brief, allFindingsNote+"\n\n## ") {
				t.Errorf("fix round brief does not end with the note:\n%s", findingsOf(brief))
			}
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

// Both reports' fix findings go in the one fix round (adj 1435).
func TestLocalImplementerGetsReviewerAndUIFindings(t *testing.T) {
	brief := localUIFixBrief(t, "- [fix] a.go:1 first finding.\n- [fix] b.go:2 second finding.", "- [fix] model.go:10 the hint clips")
	for _, want := range []string{
		"### Reviewer report (reviewer-1)\n\n(A) Correctness\n- [fix] a.go:1 first finding.\n- [fix] b.go:2 second finding.",
		"### UI pass report (ui-1)\n\n(A) Correctness\n- [fix] model.go:10 the hint clips",
	} {
		if !strings.Contains(brief, want) {
			t.Errorf("fix round brief lacks %q:\n%s", want, findingsOf(brief))
		}
	}
}

// The round's count of findings decides whether the review runs again (adj
// 1435). Prose beside a [fix] finding is not a finding, so one [fix] finding
// with an intro line goes to the gate. Untagged findings beside a tag of
// another kind are findings, so two of them are reviewed again.
func TestLocalImplementerCountsFixFindings(t *testing.T) {
	for _, tc := range []struct {
		name, findings string
		want           []string
	}{
		{
			name:     "an intro line beside one tagged finding",
			findings: "Most severe first.\n\n- [fix] a.go:1 one",
			want:     []string{"implementer-1", "reviewer-1", "implementer-2", "gate-2"},
		},
		{
			name:     "two untagged findings beside a later tag",
			findings: "1. a.go:1 first finding.\n2. b.go:2 second finding.\n\n- [later] Add a flag\n  Reason.",
			want:     []string{"implementer-1", "reviewer-1", "implementer-2", "reviewer-2", "gate-2"},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := newHarness(t)
			useImplementer(h, "claude-local")
			reviewerSays(h, findingsReview(tc.findings))
			requireState(t, h.start(), runrec.StateAwaitingApproval)
			if got := h.runner.roles(); !reflect.DeepEqual(got, tc.want) {
				t.Errorf("role rounds %v, want %v", got, tc.want)
			}
		})
	}
}

// A fix round that took more than one finding goes back to review after green
// checks, also after a red check round and before an architect. A round that
// took one finding goes on as today.
func TestLocalImplementerFixRoundIsReviewedAgain(t *testing.T) {
	t.Run("with the UI pass, after a red check round", func(t *testing.T) {
		h := uiHarness(t, tuiFiles)
		useImplementer(h, "claude-local")
		reviewerSays(h, findingsReview(twoFindings))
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
		if brief := implementerBrief(t, h, 2); !strings.Contains(brief, "first finding") || !strings.Contains(brief, "second finding") {
			t.Errorf("round 2 does not take both findings:\n%s", findingsOf(brief))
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
				findings := twoFindings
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
		if brief := implementerBrief(t, h, 2); !strings.Contains(brief, "first finding") || !strings.Contains(brief, "second finding") {
			t.Errorf("round 2 does not take both findings:\n%s", findingsOf(brief))
		}
	})

	t.Run("before the architect", func(t *testing.T) {
		h := newHarness(t)
		useImplementer(h, "claude-local")
		h.cfg.Lineup[RoleArchitect] = []runrec.LineupEntry{{Vendor: "claude", Model: "opus", Effort: "medium"}}
		h.runner.script = func(req Request, _ int) (Result, error) {
			switch {
			case req.Role == RoleReviewer && req.Round == 1:
				return Result{Exit: ExitOK, Session: "sess-reviewer", Report: findingsReview(twoFindings)}, nil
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
		if brief := implementerBrief(t, h, 2); !strings.Contains(brief, "first finding") || !strings.Contains(brief, "second finding") {
			t.Errorf("round 2 does not take both findings:\n%s", findingsOf(brief))
		}
	})
}

// A findings file that ends with the note of the one-finding round of adj 1085
// is still a round that took more than one finding, so the review runs again
// (adj 1098). Without this, a run in such a round at a daemon restart goes on
// to the gate.
//
// ork:passes-on-base
func TestLocalImplementerOldNoteIsStillReviewed(t *testing.T) {
	h := newHarness(t)
	useImplementer(h, "claude-local")
	reviewerSays(h, findingsReview(twoFindings))
	e := h.start()
	// The run's own record ends on reviewer round 2, which wrote no findings
	// file; the check is about the round 1 review.
	rec := runrec.Record{Roles: []runrec.RoleRecord{{Role: RoleReviewer, Round: 1, Exit: string(ExitOK)}}}
	name := filepath.Join(e.run.Dir(), findingsFile(1))
	for _, tc := range []struct {
		name, body string
		want       bool
	}{
		{"the adj 1085 note", "Finding 1 of 2 (adj 1085): fix this one only. The reviewer reviews the whole diff again after this round.\n", true},
		{"no note", "1. a.go:1 first finding.\n", false},
	} {
		if err := os.WriteFile(name, []byte(tc.body), 0o600); err != nil {
			t.Fatal(err)
		}
		if got := e.localFixSinceReview(rec); got != tc.want {
			t.Errorf("%s: review again = %v, want %v", tc.name, got, tc.want)
		}
	}
}
