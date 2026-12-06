// SPDX-License-Identifier: GPL-3.0-or-later

package engine

import (
	"strings"
	"testing"

	"github.com/squalor-xyz/ork/internal/runrec"
)

func TestReportDecisionKey(t *testing.T) {
	for _, tc := range []struct {
		body, key string
		bad       bool
	}{
		{"Which?\nDecision key: storage.engine", "storage.engine", false},
		{"Decision key: storage.engine\nWhich?", "storage.engine", false},
		{"Which?", "", false},
		{"none", "", false},
		{"Which?\nDecision key: Storage.engine", "", true},
		{"Which?\nDecision key: storage", "", true},
		{"Which?\nDecision key: storage.engine.extra", "storage.engine.extra", false},
		{"Which?\nDecision key: storage.engine\nDecision key: storage.other", "", true},
	} {
		t.Run(tc.body, func(t *testing.T) {
			rep, err := CheckReport(RoleReviewer, false, "## Owner needed\n"+tc.body)
			if (err != nil) != tc.bad {
				t.Fatalf("report = %+v, %v", rep, err)
			}
			if !tc.bad && rep.Key != tc.key {
				t.Fatalf("key = %q, want %q", rep.Key, tc.key)
			}
		})
	}
}

// S1222: a malformed key is named in the shape problem, with the allowed
// characters; a second valid key keeps the old message.
func TestDecisionKeyProblemNamesTheRule(t *testing.T) {
	const key = `"render.relay_roles" is not a lowercase dotted key`
	const rule = "no _, capitals or spaces"
	_, reportErr := CheckReport(RoleReviewer, false, "## Owner needed\nWhich?\nDecision key: render.relay_roles")
	_, questionErr := ParseOwnerQuestions("Question: Which?\nOptions:\n1. A: first\n2. B: second\nRecommend: 1 - simple\nDecision key: render.relay_roles")
	_, findingErr := triage(review("- [owner] Q?\n  Decision key: render.relay_roles", "nothing", "nothing", "nothing"), true)
	for name, err := range map[string]error{"report": reportErr, "question": questionErr, "finding": findingErr} {
		if err == nil {
			t.Errorf("%s: no error", name)
			continue
		}
		for _, want := range []string{key, rule} {
			if !strings.Contains(err.Error(), want) {
				t.Errorf("%s: error %q does not hold %q", name, err, want)
			}
		}
	}

	// Guard: a second valid key is refused without the malformed-key text.
	_, err := CheckReport(RoleReviewer, false, "## Owner needed\nWhich?\nDecision key: storage.engine\nDecision key: storage.other")
	if err == nil {
		t.Fatal("two valid keys: no error")
	}
	if strings.Contains(err.Error(), "is not a lowercase dotted key") {
		t.Fatalf("two valid keys: error %q names a malformed key", err)
	}
}

func TestQuestionTitle(t *testing.T) {
	if got := questionTitle("Decision key: area.topic\n\n" + strings.Repeat("é", 105) + "\nNext"); got != strings.Repeat("é", 100) {
		t.Fatalf("title: %q", got)
	}
}

func TestMalformedDecisionKeyPausesForShape(t *testing.T) {
	h := newHarness(t)
	h.runner.script = func(Request, int) (Result, error) {
		return Result{Exit: ExitOK, Report: withQuestion(implReport) + "\nDecision key: BAD"}, nil
	}
	e := h.start()
	rec := requireState(t, e, runrec.StatePaused)
	if rec.Pending == nil || rec.Pending.Kind != runrec.PendingShape || !strings.Contains(rec.Pending.Reason, "Decision key") || len(rec.Questions) != 0 {
		t.Fatalf("record: %+v", rec)
	}
}

func TestQuestionTitleMarkdown(t *testing.T) {
	for _, tc := range []struct{ body, want string }{
		{"- Which library?\nDecision key: a.b", "Which library?"},
		{"  * Which library?", "Which library?"},
		{"### Which library?", "Which library?"},
		{"> - Which library?", "Which library?"},
		{"- * # >  \nDecision key: a.b\nNext question", "Next question"},
		{"- * # >  \nDecision key: a.b", "Owner question"},
	} {
		t.Run(tc.body, func(t *testing.T) {
			if got := questionTitle(tc.body); got != tc.want {
				t.Fatalf("title = %q; want %q", got, tc.want)
			}
		})
	}
}
