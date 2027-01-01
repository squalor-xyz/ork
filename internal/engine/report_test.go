// SPDX-License-Identifier: GPL-3.0-or-later

package engine

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/squalor-xyz/ork/internal/roles"
)

const ownerNone = "\n## Owner needed\n\nnone\n"

const s942Feedback = "tool feedback: 1. implementer | tool: slicer| kind: friction | proposal: list just `slicer check` in the allowlist | evidence: `slicer check S942` → unrecognized arguments: S942\n2. implementer | tool: slicer| kind: deterministic-check | proposal: say that slicer check takes no slice argument | evidence: exit code 2, unrecognized arguments: S942\n"
const s942Report = "Outcome: Added the docs/ paragraph insertion rule to AGENTS.md.\n\nTests: 0 passed, 0 failed\n\n## Owner needed\nnone\nTests: 0 passed, 0 failed\n## Owner needed\n"

func TestCheckReportReadsTheS942Report(t *testing.T) {
	for _, feedback := range []string{s942Feedback, ""} {
		t.Run(feedback, func(t *testing.T) {
			r, err := CheckReport(RoleImplementer, false, s942Report+feedback, true)
			if err != nil {
				t.Fatal(err)
			}
			if r.Question != "" {
				t.Errorf("question = %q", r.Question)
			}
			if r.Ask != nil {
				t.Errorf("ask = %+v", r.Ask)
			}
			if !r.HasTests || r.Failed != 0 {
				t.Errorf("tests = %+v", r)
			}
			if r.Outcome != "Added the docs/ paragraph insertion rule to AGENTS.md." {
				t.Errorf("outcome = %q", r.Outcome)
			}
			want := 0
			if feedback != "" {
				want = 2
			}
			if len(r.ToolFeedback) != want {
				t.Fatalf("feedback = %+v", r.ToolFeedback)
			}
			for i, kind := range []string{"friction", "deterministic-check"} {
				if want > 0 && (r.ToolFeedback[i].Tool != "slicer" || r.ToolFeedback[i].Kind != kind) {
					t.Errorf("feedback[%d] = %+v", i, r.ToolFeedback[i])
				}
			}
		})
	}
}

func TestCheckReportOwnerNeededFormatVariants(t *testing.T) {
	bodies := []string{
		"none\nTests: 1 passed, 0 failed\n",
		"none\nOutcome: done\n",
		"None.\n- Tests: 1 passed, 0 failed\n",
		"none\ntool feedback: none\n",
		"```\nnone\n```\n",
		"none\n ``` \n",
		"- none\n", "* None\n", "1. none\n",
		"**none**\n", "_None_\n", "`none`\n", "(none)\n",
		"N/A\n", "n/a.\n", "Nothing\n", "nothing.\n",
		"None needed.\n", "No owner decision needed.\n",
		"No owner input needed\n", "No questions.\n",
		"none - the spec settled every choice\n",
		"None — the spec settled every choice.\n",
		"none: all answered in the spec\n",
		"none\r\nTests: 1 passed, 0 failed\r\n",
	}
	for _, body := range bodies {
		t.Run(body, func(t *testing.T) {
			needsOutcome := strings.Contains(body, "Outcome:")
			r, err := CheckReport(RoleImplementer, false, "Tests: 1 passed, 0 failed\n\n## Owner needed\n"+body, needsOutcome)
			if err != nil {
				t.Fatal(err)
			}
			if r.Question != "" {
				t.Errorf("question = %q", r.Question)
			}
			if needsOutcome && r.Outcome != "done" {
				t.Errorf("outcome = %q", r.Outcome)
			}
		})
	}
	for _, heading := range []string{"## Owner needed:", "## Owner needed  "} {
		t.Run(heading, func(t *testing.T) {
			r, err := CheckReport(RoleImplementer, false, "Tests: 1 passed, 0 failed\n"+heading+"\nnone")
			if err != nil || r.Question != "" {
				t.Fatalf("report = %+v, %v", r, err)
			}
		})
	}
	t.Run("gate", func(t *testing.T) {
		r, err := CheckReport(RoleGate, false, "VERDICT: PASS\n\n## Owner needed\nnone\nTests: relied on ork round results\nIntended red: 2 failed\n")
		if err != nil {
			t.Fatal(err)
		}
		if r.Question != "" || !r.RelianceOnRound || r.IntendedRed != 2 {
			t.Errorf("report = %+v", r)
		}
	})
}

func TestCheckReportOwnerNeededStillAsks(t *testing.T) {
	for _, tc := range []struct {
		body, want string
		structured bool
	}{
		{"none of the options fit\n", "none of the options fit", false},
		{"None - but should the cap be 4 or 8?\n", "None - but should the cap be 4 or 8?", false},
		{"none\nShould we also cover X?\n", "none\nShould we also cover X?", false},
		{"Should the cap be 4 or 8?\nTests: 1 passed, 0 failed\n", "Should the cap be 4 or 8?", false},
		{"none\n## Owner needed\n" + structuredQuestion, structuredQuestion, true},
		{structuredQuestion + "\n## Owner needed\n", structuredQuestion, true},
		{"Pick A or B?\n## Owner needed\nAlso C or D?", "Pick A or B?\n\nAlso C or D?", false},
	} {
		t.Run(tc.body, func(t *testing.T) {
			r, err := CheckReport(RoleImplementer, false, "Tests: 1 passed, 0 failed\n## Owner needed\n"+tc.body)
			if err != nil {
				t.Fatal(err)
			}
			if r.Question != tc.want {
				t.Errorf("question = %q, want %q", r.Question, tc.want)
			}
			if tc.structured && (r.Ask == nil || r.Ask.Title != "Which storage?" || r.Key != "storage.engine") {
				t.Errorf("structured report = %+v", r)
			}
		})
	}
}

func TestReportAsksOwnerMatchesCheckReport(t *testing.T) {
	for _, tc := range []struct {
		text string
		want bool
	}{
		{s942Report + s942Feedback, false},
		{s942Report, false},
		{"## Owner needed\n- none", false},
		{"## Owner needed\nnone - the spec settled every choice", false},
		{"## Owner needed\nnone of the options fit", true},
		{ownerNone + "## Owner needed\n" + structuredQuestion, true},
	} {
		t.Run(tc.text, func(t *testing.T) {
			if got := reportAsksOwner(tc.text); got != tc.want {
				t.Errorf("asks = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestSplitToolFeedbackReadsANumberedContinuation(t *testing.T) {
	text, entries := splitToolFeedback("implementer", s942Feedback)
	if strings.TrimSpace(text) != "" {
		t.Errorf("remaining text = %q", text)
	}
	if len(entries) != 2 {
		t.Errorf("entries = %+v", entries)
	}
	orphan := "2. implementer | tool: x | kind: friction | proposal: p | evidence: e"
	text, entries = splitToolFeedback("implementer", orphan)
	if text != orphan || len(entries) != 0 {
		t.Errorf("orphan = %q, %+v", text, entries)
	}
	t.Run("prose interrupts feedback", func(t *testing.T) {
		prefixed := "tool feedback: 1. implementer | tool: x | kind: friction | proposal: p | evidence: e"
		want := "Some prose\n" + orphan
		text, entries := splitToolFeedback("implementer", prefixed+"\n"+want)
		if text != want {
			t.Errorf("text after prose = %q, want %q", text, want)
		}
		if len(entries) != 1 {
			t.Errorf("feedback entries after prose = %d, want 1", len(entries))
		}
	})
}

// Implement step 8: owner headings must also shield tagged text from gate triage.
func TestTriageGateOwnerHeadingVariants(t *testing.T) {
	for _, heading := range []string{"## Owner needed:", "## Owner needed  "} {
		t.Run(heading, func(t *testing.T) {
			text := "VERDICT: PASS\n" + heading + "\n[owner] Keep this question here\n"
			got, err := TriageGate(text)
			if err != nil {
				t.Fatal(err)
			}
			if got.Fix != text || len(got.Owner) != 0 {
				t.Errorf("triage = %+v", got)
			}
		})
	}
}

func TestCheckReportTestsLineAcceptsListMarker(t *testing.T) {
	for _, role := range []string{RoleImplementer, RoleGate} {
		for _, marker := range []string{"- ", "* ", "+ ", "1. ", "1) ", "12.\t"} {
			t.Run(role+marker, func(t *testing.T) {
				r, err := CheckReport(role, false, "VERDICT: PASS\n"+marker+"Tests: 3 passed, 0 failed\n"+ownerNone)
				if err != nil || !r.HasTests || r.Passed != 3 || r.Failed != 0 {
					t.Fatalf("list counts: %+v, %v", r, err)
				}
			})
		}
		for _, line := range []string{"  - Tests: 1 passed, 0 failed", "- see Tests: 1 passed, 0 failed", "-\n Tests: 1 passed, 0 failed"} {
			t.Run(role+line, func(t *testing.T) {
				_, err := CheckReport(role, false, "VERDICT: PASS\n"+line+"\n"+ownerNone)
				if err == nil {
					t.Fatal("accepted malformed Tests line")
				}
				mustMention(t, shapeProblems(t, err), "Tests:")
			})
		}
	}
}

func TestCheckReportGateAcceptsRelianceLine(t *testing.T) {
	for _, marker := range []string{"", "- ", "* ", "+ ", "1. ", "1) ", "12.\t"} {
		t.Run(marker, func(t *testing.T) {
			r, err := CheckReport(RoleGate, false, "VERDICT: PASS\n"+marker+"Tests: relied on ork round results\r\n"+ownerNone)
			if err != nil {
				t.Fatal(err)
			}
			if !r.HasTests || r.Passed != 0 || r.Failed != 0 || !r.RelianceOnRound {
				t.Fatalf("reliance report: %+v", r)
			}
		})
	}
}

func TestCheckReportRelianceLineKeepsItsShape(t *testing.T) {
	for _, line := range []string{"Tests: relied on ork round results (race)", "Tests: Relied on ork round results", "see Tests: relied on ork round results", "  Tests: relied on ork round results", "Tests: relied on ork round", "-\n Tests: relied on ork round results"} {
		t.Run(line, func(t *testing.T) {
			_, err := CheckReport(RoleGate, false, "VERDICT: PASS\n"+line+"\n"+ownerNone)
			if err == nil {
				t.Fatal("accepted malformed reliance line")
			}
			mustMention(t, shapeProblems(t, err), "Tests:")
		})
	}
	// Prove the valid form first, so the mixed case cannot pass because the
	// reliance line was ignored.
	if _, err := CheckReport(RoleGate, false, "VERDICT: PASS\nTests: relied on ork round results\n"+ownerNone); err != nil {
		t.Fatal(err)
	}
	text := "VERDICT: FAIL\nTests: relied on ork round results\nTests: 2 passed, 1 failed\n" + ownerNone
	r, err := CheckReport(RoleGate, false, text)
	if err != nil {
		t.Fatal(err)
	}
	if r.Passed != 2 || r.Failed != 1 || !r.RelianceOnRound {
		t.Fatalf("lost mixed counts: %+v", r)
	}
	_, err = CheckReport(RoleGate, false, strings.Replace(text, "VERDICT: FAIL", "VERDICT: PASS", 1))
	if err == nil {
		t.Fatal("PASS accepted failed tests")
	}
	mustMention(t, shapeProblems(t, err), "PASS reports failed tests")
}

func TestCheckReportRelianceLineIsGateOnly(t *testing.T) {
	for _, role := range []string{RoleImplementer, RolePart} {
		t.Run(role, func(t *testing.T) {
			_, err := CheckReport(role, false, "Tests: relied on ork round results\n"+ownerNone)
			if err == nil {
				t.Fatal("non-gate accepted reliance")
			}
			mustMention(t, shapeProblems(t, err), "Tests:")
		})
	}
	if _, err := CheckReport(RoleGate, false, "VERDICT: PASS\nTests: relied on ork round results\n"+ownerNone); err != nil {
		t.Fatal(err)
	}
}

func TestCheckReportGateReadsIntendedRedLine(t *testing.T) {
	for _, marker := range []string{"", "- ", "* ", "+ ", "1. ", "1) ", "12.\t"} {
		t.Run(marker, func(t *testing.T) {
			r, err := CheckReport(RoleGate, false, "VERDICT: PASS\nTests: 5 passed, 0 failed\n"+marker+"Intended red: 2 failed\n"+ownerNone)
			if err != nil {
				t.Fatal(err)
			}
			if r.Passed != 5 || r.Failed != 0 || !r.HasTests || r.IntendedRed != 2 {
				t.Fatalf("intended red report: %+v", r)
			}
		})
	}
	t.Run("crlf", func(t *testing.T) {
		r, err := CheckReport(RoleGate, false, "VERDICT: PASS\r\nTests: 5 passed, 0 failed\r\nIntended red: 2 failed\r\n"+ownerNone)
		if err != nil {
			t.Fatal(err)
		}
		if r.Passed != 5 || r.Failed != 0 || !r.HasTests || r.IntendedRed != 2 {
			t.Fatalf("crlf intended red report: %+v", r)
		}
	})
	t.Run("two lines add up", func(t *testing.T) {
		r, err := CheckReport(RoleGate, false, "VERDICT: PASS\nTests: 5 passed, 0 failed\nIntended red: 1 failed\nIntended red: 2 failed\n"+ownerNone)
		if err != nil {
			t.Fatal(err)
		}
		if r.IntendedRed != 3 || r.Passed != 5 || r.Failed != 0 {
			t.Fatalf("summed intended red: %+v", r)
		}
	})
}

func TestCheckReportIntendedRedLineKeepsItsShape(t *testing.T) {
	// Prove the valid form first, so the cases below cannot pass because the
	// line was ignored.
	r, err := CheckReport(RoleGate, false, "VERDICT: PASS\nTests: 5 passed, 0 failed\nIntended red: 1 failed\n"+ownerNone)
	if err != nil {
		t.Fatal(err)
	}
	if r.IntendedRed != 1 {
		t.Fatalf("valid line not read: %+v", r)
	}
	for _, line := range []string{"Intended red: 1 failed (overlay)", "Intended red: one failed", "Intended red: 1 passed", "Intended red: 1 Failed", "see Intended red: 1 failed", "  Intended red: 1 failed", "intended red: 1 failed"} {
		t.Run(line, func(t *testing.T) {
			r, err := CheckReport(RoleGate, false, "VERDICT: PASS\nTests: 5 passed, 0 failed\n"+line+"\n"+ownerNone)
			if err != nil {
				t.Fatal(err)
			}
			if r.IntendedRed != 0 || r.Failed != 0 {
				t.Fatalf("malformed line counted: %+v", r)
			}
		})
	}
}

func TestCheckReportMissingLinesSaySo(t *testing.T) {
	const testsProblem = `missing the required "Tests: N passed, M failed" line`
	ownerProblem := fmt.Sprintf("missing the required %q section", ownerHeading)
	const verdictProblem = `the first line must be exactly "VERDICT: PASS" or "VERDICT: FAIL"`
	cases := []struct {
		name   string
		role   string
		finish bool
		want   []string
	}{
		{"implementer outside finish", RoleImplementer, false, []string{`no report found: the text ork read (non-blank lines: 1, first: "Done.") has none of the required lines: "Tests: N passed, M failed", "## Owner needed"`}},
		{"implementer in finish", RoleImplementer, true, []string{ownerProblem}},
		{"part", RolePart, false, []string{`no report found: the text ork read (non-blank lines: 1, first: "Done.") has none of the required lines: "Tests: N passed, M failed", "## Owner needed"`}},
		{"reviewer", RoleReviewer, false, []string{ownerProblem}},
		{"gate", RoleGate, false, []string{`no report found: the text ork read (non-blank lines: 1, first: "Done.") has none of the required lines: "VERDICT: PASS" or "VERDICT: FAIL", "Tests: N passed, M failed", "## Owner needed"`}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := CheckReport(tc.role, tc.finish, "Done.")
			if err == nil {
				t.Fatal("accepted a report missing required lines")
			}
			if got := shapeProblems(t, err); !slices.Equal(got, tc.want) {
				t.Fatalf("problems = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestCheckReportIntendedRedDoesNotRescueFailedTests(t *testing.T) {
	text := "VERDICT: PASS\nTests: 2 passed, 1 failed\nIntended red: 1 failed\n" + ownerNone
	_, err := CheckReport(RoleGate, false, text)
	if err == nil {
		t.Fatal("PASS accepted failed tests next to an intended red line")
	}
	mustMention(t, shapeProblems(t, err), "PASS reports failed tests")
	r, err := CheckReport(RoleGate, false, strings.Replace(text, "VERDICT: PASS", "VERDICT: FAIL", 1))
	if err != nil {
		t.Fatal(err)
	}
	if r.Passed != 2 || r.Failed != 1 || r.IntendedRed != 1 {
		t.Fatalf("FAIL counts: %+v", r)
	}
	_, err = CheckReport(RoleGate, false, "VERDICT: PASS\nIntended red: 1 failed\n"+ownerNone)
	if err == nil {
		t.Fatal("accepted an intended red line with no Tests line")
	}
	mustMention(t, shapeProblems(t, err), "Tests:")
	r, err = CheckReport(RoleGate, false, "VERDICT: PASS\nTests: relied on ork round results\nIntended red: 1 failed\n"+ownerNone)
	if err != nil {
		t.Fatal(err)
	}
	if !r.RelianceOnRound || r.IntendedRed != 1 {
		t.Fatalf("reliance with intended red: %+v", r)
	}
}

func TestCheckReportIntendedRedLineIsGateOnly(t *testing.T) {
	for _, role := range []string{RoleImplementer, RolePart} {
		t.Run(role, func(t *testing.T) {
			r, err := CheckReport(role, false, "Tests: 3 passed, 0 failed\nIntended red: 2 failed\n"+ownerNone)
			if err != nil {
				t.Fatal(err)
			}
			if r.IntendedRed != 0 || r.Passed != 3 || r.Failed != 0 {
				t.Fatalf("non-gate report: %+v", r)
			}
		})
	}
	t.Run(RoleReviewer, func(t *testing.T) {
		r, err := CheckReport(RoleReviewer, false, "Intended red: 2 failed\n"+ownerNone)
		if err != nil {
			t.Fatal(err)
		}
		if r.IntendedRed != 0 {
			t.Fatalf("reviewer report: %+v", r)
		}
	})
}

func TestImplementerPromptExampleBlockPassesTheShapeCheck(t *testing.T) {
	prompt, err := roles.Prompt("implementer")
	if err != nil {
		t.Fatal(err)
	}
	_, report, ok := strings.Cut(prompt, "## Report\n")
	if !ok {
		t.Fatal("implementer prompt has no Report section")
	}
	_, tail, ok := strings.Cut(report, "```text\n")
	if !ok {
		t.Fatal("implementer report example block does not exist")
	}
	example, _, ok := strings.Cut(tail, "\n```")
	if !ok {
		t.Fatal("implementer report example block is not closed")
	}
	text := strings.ReplaceAll(example, "Tests: N passed, M failed", "Tests: 5 passed, 0 failed")
	rep, err := CheckReport(RoleImplementer, false, text)
	if err != nil {
		t.Fatal(err)
	}
	if rep.Passed != 5 {
		t.Fatalf("Passed = %d, want 5", rep.Passed)
	}
}

func TestReportFileTakesPrecedenceOverVendorResult(t *testing.T) {
	path := filepath.Join(t.TempDir(), "report.md")
	if err := os.WriteFile(path, []byte("file report"), 0o644); err != nil {
		t.Fatal(err)
	}
	text, _ := (&Engine{}).readReport(path, "report.md", "vendor result")
	if text != "file report" {
		t.Fatalf("report text %q, want file report", text)
	}
}

func TestVendorResultIsSavedWhenReportFileIsMissing(t *testing.T) {
	path := filepath.Join(t.TempDir(), "report.md")
	(&Engine{}).readReport(path, "report.md", "vendor result")
	data, err := os.ReadFile(path)
	if err != nil || string(data) != "vendor result" {
		t.Fatalf("saved report %q, %v", data, err)
	}
}

func shapeProblems(t *testing.T, err error) []string {
	t.Helper()
	var se *ShapeError
	if !errors.As(err, &se) {
		t.Fatalf("want a *ShapeError, got %v", err)
	}
	return se.Problems
}

func mustMention(t *testing.T, problems []string, want string) {
	t.Helper()
	for _, p := range problems {
		if strings.Contains(p, want) {
			return
		}
	}
	t.Errorf("no problem mentions %q: %q", want, problems)
}

func TestCheckReportAcceptsAGoodGateReport(t *testing.T) {
	for verdict, want := range map[string]string{"VERDICT: PASS": "PASS", "VERDICT: FAIL": "FAIL"} {
		failed := "0"
		if want == "FAIL" {
			failed = "2"
		}
		r, err := CheckReport(RoleGate, false, verdict+"\n\n- tests\nTests: 87 passed, "+failed+" failed\n"+ownerNone)
		if err != nil {
			t.Fatalf("%s: %v", verdict, err)
		}
		if r.Verdict != want || !r.HasTests || r.Passed != 87 || r.Failed != map[string]int{"PASS": 0, "FAIL": 2}[want] || r.Question != "" {
			t.Errorf("%s: %+v", verdict, r)
		}
	}
}

func TestCheckReportGateFirstLineMustBeExactlyTheVerdict(t *testing.T) {
	tail := "\nTests: 1 passed, 0 failed\n" + ownerNone
	for name, text := range map[string]string{
		"lowercase":           "verdict: pass" + tail,
		"trailing period":     "VERDICT: PASS." + tail,
		"leading blank line":  "\nVERDICT: PASS" + tail,
		"leading space":       " VERDICT: PASS" + tail,
		"text after":          "VERDICT: PASS (with nits)" + tail,
		"role line first":     "Role: gate\nVERDICT: PASS" + tail,
		"unknown verdict":     "VERDICT: MAYBE" + tail,
		"no verdict":          "All good." + tail,
		"verdict on 2nd line": "Report\nVERDICT: PASS" + tail,
		"empty":               "",
	} {
		_, err := CheckReport(RoleGate, false, text)
		if err == nil {
			t.Errorf("%s: accepted", name)
			continue
		}
		mustMention(t, shapeProblems(t, err), "VERDICT")
	}
	if r, err := CheckReport(RoleGate, false, "VERDICT: PASS\r\n"+tail); err != nil || r.Verdict != "PASS" {
		t.Errorf("a CRLF first line is the same line: %+v, %v", r, err)
	}
}

func TestCheckReportOnlyTheGateNeedsAVerdict(t *testing.T) {
	r, err := CheckReport(RoleImplementer, false, "Diff stat.\nTests: 3 passed, 0 failed\n"+ownerNone)
	if err != nil || r.Verdict != "" {
		t.Fatalf("%+v, %v", r, err)
	}
}

func TestCheckReportTestsLine(t *testing.T) {
	good := "VERDICT: PASS\n"
	for _, role := range []string{RoleImplementer, RoleGate} {
		text := "Done.\n" + ownerNone
		if role == RoleGate {
			text = good + ownerNone
		}
		_, err := CheckReport(role, false, text)
		if err == nil {
			t.Errorf("%s without a Tests line was accepted", role)
			continue
		}
		mustMention(t, shapeProblems(t, err), "Tests:")
	}
	for name, line := range map[string]string{
		"no failed count": "Tests: 10 passed",
		"wrong words":     "Tests: ten passed, 0 failed",
		"indented":        "  Tests: 1 passed, 0 failed",
		"inline":          "see Tests: 1 passed, 0 failed",
		"trailing text":   "Tests: 1 passed, 0 failed, race",
	} {
		if _, err := CheckReport(RoleImplementer, false, line+"\n"+ownerNone); err == nil {
			t.Errorf("%s: %q was accepted", name, line)
		}
	}
	// The reviewer runs no suite, and the implementer's finish step is not a
	// report of a run of the suite.
	if _, err := CheckReport(RoleReviewer, false, "(A) nothing\n"+ownerNone); err != nil {
		t.Errorf("reviewer: %v", err)
	}
	if _, err := CheckReport(RoleImplementer, true, "Closed.\n"+ownerNone); err != nil {
		t.Errorf("finish step: %v", err)
	}
}

func TestCheckReportTestsLineTrailingNote(t *testing.T) {
	for _, tc := range []struct {
		name, line string
		crlf       bool
	}{
		{"note", "Tests: 3 passed, 0 failed (race)", false},
		{"list marker and nested note", "- Tests: 3 passed, 0 failed (2 skipped (sandbox))", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			line := tc.line
			if tc.crlf {
				line += "\r"
			}
			r, err := CheckReport(RoleImplementer, false, line+"\n"+ownerNone)
			if err != nil || !r.HasTests || r.Passed != 3 || r.Failed != 0 {
				t.Fatalf("counts: %+v, %v", r, err)
			}
		})
	}
	for _, line := range []string{"Tests: 3 passed, 0 failed, 2 skipped", "Tests: 3 passed, 0 failed(race)", "Tests: 3 passed, 0 failed (race) and more", "Tests: 3 passed, 0 failed (race) and more (sandbox)"} {
		t.Run("refused "+line, func(t *testing.T) {
			_, err := CheckReport(RoleImplementer, false, line+"\n"+ownerNone)
			if err == nil {
				t.Fatal("accepted trailing text")
			}
			mustMention(t, shapeProblems(t, err), "Tests:")
		})
	}
	t.Run("gate PASS with failed tests and note", func(t *testing.T) {
		_, err := CheckReport(RoleGate, false, "VERDICT: PASS\nTests: 3 passed, 1 failed (sandbox)\n"+ownerNone)
		if err == nil || !strings.Contains(err.Error(), "PASS reports failed tests") {
			t.Fatalf("err %v, want PASS reports failed tests", err)
		}
	})
}

// A plain v13 implementer report carries exactly one non-empty Outcome line;
// every other report is unchecked for it (S384).
func TestCheckReportOutcomeLine(t *testing.T) {
	const tests = "Tests: 1 passed, 0 failed\n"
	for _, tc := range []struct {
		name, text string
		role       string
		finish     bool
		need       bool
		want       string // the Outcome kept, or "" for a shape error naming it
		ok         bool
	}{
		{"kept", "Outcome: Verified it.\n" + tests + ownerNone, RoleImplementer, false, true, "Verified it.", true},
		{"trimmed", "Outcome:   spaced out  \n" + tests + ownerNone, RoleImplementer, false, true, "spaced out", true},
		{"missing", tests + ownerNone, RoleImplementer, false, true, "", false},
		{"empty", "Outcome:   \n" + tests + ownerNone, RoleImplementer, false, true, "", false},
		{"twice", "Outcome: one\nOutcome: two\n" + tests + ownerNone, RoleImplementer, false, true, "", false},
		{"mid line is no outcome", "The Outcome: x\n" + tests + ownerNone, RoleImplementer, false, true, "", false},
		{"not needed", tests + ownerNone, RoleImplementer, false, false, "", true},
		{"finish report", "Closed.\n" + ownerNone, RoleImplementer, true, true, "", true},
		{"gate", "VERDICT: PASS\n" + tests + ownerNone, RoleGate, false, true, "", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rep, err := CheckReport(tc.role, tc.finish, tc.text, tc.need)
			if tc.ok {
				if err != nil {
					t.Fatalf("refused: %v", err)
				}
				if rep.Outcome != tc.want {
					t.Fatalf("outcome %q, want %q", rep.Outcome, tc.want)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), "need exactly one non-empty Outcome: line") {
				t.Fatalf("err %v, want the Outcome shape error", err)
			}
		})
	}
}

func TestCheckReportNeedsAnOwnerNeededSection(t *testing.T) {
	for _, role := range []string{RoleImplementer, RoleReviewer, RoleGate} {
		text := "x\nTests: 1 passed, 0 failed\n"
		if role == RoleGate {
			text = "VERDICT: PASS\n" + text
		}
		_, err := CheckReport(role, false, text)
		if err == nil {
			t.Errorf("%s without ## Owner needed was accepted", role)
			continue
		}
		mustMention(t, shapeProblems(t, err), "## Owner needed")
	}
	for name, heading := range map[string]string{
		"wrong level": "### Owner needed",
		"wrong case":  "## Owner Needed",
		"indented":    " ## Owner needed",
		"prefixed":    "x ## Owner needed",
	} {
		if _, err := CheckReport(RoleReviewer, false, "x\n"+heading+"\nsomething\n"); err == nil {
			t.Errorf("%s: %q was accepted", name, heading)
		}
	}
}

func TestCheckReportListsEveryProblem(t *testing.T) {
	_, err := CheckReport(RoleGate, false, "nothing useful\nTests: 1 passed, 0 failed")
	problems := shapeProblems(t, err)
	mustMention(t, problems, "VERDICT")
	mustMention(t, problems, "## Owner needed")
	if len(problems) != 2 {
		t.Errorf("problems: %q", problems)
	}
	if msg := err.Error(); !strings.Contains(msg, "VERDICT") || !strings.Contains(msg, "Owner needed") {
		t.Errorf("the error text must show the owner every problem: %q", msg)
	}
}

func TestCheckReportNamesAReportWithNoRequiredLine(t *testing.T) {
	cases := []struct {
		name         string
		role         string
		text         string
		needsOutcome bool
		want         string
	}{
		{"implementer", RoleImplementer, "Done.", false, `report shape: no report found: the text ork read (non-blank lines: 1, first: "Done.") has none of the required lines: "Tests: N passed, M failed", "## Owner needed"`},
		{"part empty", RolePart, "", false, `report shape: no report found: the text ork read is empty, so it has none of the required lines: "Tests: N passed, M failed", "## Owner needed"`},
		{"gate", RoleGate, "\nWaiting for the tests.\nStill running.", false, `report shape: no report found: the text ork read (non-blank lines: 2, first: "Waiting for the tests.") has none of the required lines: "VERDICT: PASS" or "VERDICT: FAIL", "Tests: N passed, M failed", "## Owner needed"`},
		{"implementer needs outcome", RoleImplementer, "Done.", true, `report shape: no report found: the text ork read (non-blank lines: 1, first: "Done.") has none of the required lines: "Outcome: ...", "Tests: N passed, M failed", "## Owner needed"`},
		{"implementer with owner section", RoleImplementer, "Done.\n\n## Owner needed\n\nnone\n", false, `report shape: missing the required "Tests: N passed, M failed" line`},
		{"reviewer", RoleReviewer, "Done.", false, `report shape: missing the required "## Owner needed" section`},
		{"gate verdict alone", RoleGate, "VERDICT: PASS", false, `report shape: missing the required "Tests: N passed, M failed" line; missing the required "## Owner needed" section`},
		{"gate reliance alone", RoleGate, "Tests: relied on ork round results", false, `report shape: the first line must be exactly "VERDICT: PASS" or "VERDICT: FAIL"; missing the required "## Owner needed" section`},
		{"implementer outcome alone", RoleImplementer, "Outcome: Done.", true, `report shape: missing the required "Tests: N passed, M failed" line; missing the required "## Owner needed" section`},
		{"implementer refuted only", RoleImplementer, "Refuted:", false, `report shape: no report found: the text ork read (non-blank lines: 1, first: "Refuted:") has none of the required lines: "Tests: N passed, M failed", "## Owner needed"; need at most one non-empty Refuted: line`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := CheckReport(tc.role, false, tc.text, tc.needsOutcome)
			if err == nil {
				t.Fatal("accepted a report with no required lines")
			}
			if err.Error() != tc.want {
				t.Fatalf("error = %q, want %q", err.Error(), tc.want)
			}
		})
	}
}

func TestCheckReportOwnerNeeded(t *testing.T) {
	for _, none := range []string{"none", "None", "none.", "  NONE  ", "", "\n\n", "None.\n"} {
		r, err := CheckReport(RoleReviewer, false, "x\n## Owner needed\n\n"+none+"\n")
		if err != nil || r.Question != "" {
			t.Errorf("%q: %+v, %v", none, r, err)
		}
	}
	r, err := CheckReport(RoleReviewer, false, "x\n## Owner needed\n\nShould the cap be 4 or 8?\nOptions: 4, 8.\nI recommend 4.\n\n## Later\nignored\n")
	if err != nil {
		t.Fatal(err)
	}
	if want := "Should the cap be 4 or 8?\nOptions: 4, 8.\nI recommend 4."; r.Question != want {
		t.Errorf("question %q, want %q", r.Question, want)
	}
	// "none" with more after it is a question.
	if r, _ := CheckReport(RoleReviewer, false, "## Owner needed\nnone of the options fit\n"); r.Question == "" {
		t.Errorf("a sentence that starts with none is a question")
	}
}

// ---- Findings ----

func review(a, b, c, d string) string {
	return "Review of S04.\n\n## (A) Correctness\n" + a + "\n\n## (B) Test gaps\n" + b + "\n\n## (C) Direction\n" + c + "\n\n## (D) Doc accuracy\n" + d + "\n\n## Owner needed\n\nnone\n"
}

func TestFindingsNothingMeansNoFindings(t *testing.T) {
	for _, nothing := range []string{"nothing", "Nothing.", "none", "  nothing  "} {
		got, err := Findings(review(nothing, nothing, nothing, nothing))
		if err != nil || got != "" {
			t.Errorf("%q: %q, %v", nothing, got, err)
		}
	}
}

func TestFindingsAreSectionsABAndD(t *testing.T) {
	cases := map[string]string{
		"A": review("1. run.go:10 crashes on nil.", "nothing", "nothing", "nothing"),
		"B": review("nothing", "TestGate does not reach the stop.", "nothing", "nothing"),
		"D": review("nothing", "nothing", "nothing", "docs/state.md names the wrong field."),
	}
	for sec, text := range cases {
		got, err := Findings(text)
		if err != nil || got == "" {
			t.Errorf("(%s): %q, %v", sec, got, err)
		}
	}
	want := map[string]string{"A": "run.go:10", "B": "TestGate", "D": "docs/state.md"}
	for sec, text := range cases {
		got, _ := Findings(text)
		if !strings.Contains(got, want[sec]) {
			t.Errorf("(%s): findings %q lack %q", sec, got, want[sec])
		}
	}
	// (C) Direction holds notes for later, which do not start a fix round.
	if got, err := Findings(review("nothing", "nothing", "Note for later: S06 must undo this.", "nothing")); err != nil || got != "" {
		t.Errorf("(C) only: %q, %v", got, err)
	}
}

func TestFindingsDoNotIncludeTheOwnerNeededSection(t *testing.T) {
	text := review("nothing", "nothing", "nothing", "docs/state.md is wrong.") + "\nShould we?\n"
	got, err := Findings(text)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(got, "Should we?") || strings.Contains(got, "Owner needed") {
		t.Errorf("findings include the Owner needed section: %q", got)
	}
}

func TestFindingsHeadingVariants(t *testing.T) {
	variants := map[string]string{
		"bold":        "**(A) Correctness**\nrun.go:1 bug\n\n**(B) Test gaps**\nnothing\n\n**(D) Doc accuracy**\nnothing\n",
		"bulleted":    "- (A) Correctness, most severe first.\n  run.go:1 bug\n- (B) Test gaps. nothing\n- (D) Doc accuracy: nothing\n",
		"inline none": "(A) Correctness: run.go:1 bug\n(B) Test gaps: nothing\n(D) Doc accuracy: nothing\n",
	}
	for name, text := range variants {
		got, err := Findings(text + "\n## Owner needed\nnone\n")
		if err != nil || !strings.Contains(got, "run.go:1") {
			t.Errorf("%s: %q, %v", name, got, err)
		}
	}
	clean := map[string]string{
		"bold":        "**(A) Correctness**\nnothing\n\n**(B) Test gaps**\nnothing\n\n**(D) Doc accuracy**\nnothing\n",
		"inline none": "(A) Correctness: nothing\n(B) Test gaps: nothing\n(D) Doc accuracy: nothing.\n",
		"bulleted":    "- (A) Correctness, most severe first: nothing\n- (B) Test gaps: nothing\n- (D) Doc accuracy: nothing\n",
	}
	for name, text := range clean {
		got, err := Findings(text + "\n## Owner needed\nnone\n")
		if err != nil || got != "" {
			t.Errorf("%s clean: %q, %v", name, got, err)
		}
	}
}

func TestFindingsErrorsOnAReportWithoutTheSections(t *testing.T) {
	if _, err := Findings("## (A) Correctness\nnothing\n## (B) Test gaps\nnothing\n## (D) Doc accuracy\nnothing\n"); err != nil {
		t.Fatalf("a report with the sections is not an error: %v", err)
	}
	for name, text := range map[string]string{
		"no sections": "Looks fine to me.\n## Owner needed\nnone\n",
		"no (B)":      "## (A) Correctness\nnothing\n## (D) Doc accuracy\nnothing\n",
		"blank (A)":   "## (A) Correctness\n\n## (B) Test gaps\nnothing\n## (D) Doc accuracy\nnothing\n",
	} {
		if got, err := Findings(text); err == nil {
			t.Errorf("%s: accepted, findings %q", name, got)
		}
	}
}

// ---- Triage: a section that opens with nothing (adj 406) ----

const evidence = "I traced engine.go:42 to its caller and the error is returned."

// oneSection is a report whose section letter has the given heading remainder
// and body, and whose other sections say nothing.
func oneSection(letter, head, body string) string {
	sec := func(l, h, b string) string { return "## (" + l + ")" + h + "\n" + b + "\n\n" }
	text := "Review of S04.\n\n"
	for _, l := range []string{"A", "B", "C", "D"} {
		if l == letter {
			text += sec(l, head, body)
		} else {
			text += sec(l, " Section", "nothing")
		}
	}
	return text + "## Owner needed\n\nnone\n"
}

func TestTriageNothingThenProseIsEmpty(t *testing.T) {
	cases := map[string]struct{ head, body string }{
		"nothing":      {" Section", "nothing\n\n" + evidence},
		"Nothing.":     {" Section", "Nothing.\n\n" + evidence},
		"**none**":     {" Section", "**none**\n\n" + evidence},
		"blank first":  {" Section", "\n\nnothing\n" + evidence},
		"heading line": {" Section: nothing", evidence},
	}
	for _, letter := range []string{"A", "B", "D"} {
		for name, c := range cases {
			got, err := Triage(oneSection(letter, c.head, c.body))
			if err != nil || got.Fix != "" {
				t.Errorf("(%s) %s: fix %q, err %v", letter, name, got.Fix, err)
			}
		}
	}
}

func TestTriageNothingSentenceThenSameLineProseIsEmpty(t *testing.T) {
	cases := map[string]struct{ head, body string }{
		"nothing sentence": {" Section", "nothing. I traced the caller."},
		"none sentence":    {" Section", "None. Checked both paths."},
		"bold Nothing":     {" Section", "**Nothing.** I traced it."},
		"bold none":        {" Section", "**none**. I traced it."},
		"heading sentence": {" Section: nothing. I traced it.", evidence},
	}
	for _, letter := range []string{"A", "B", "D"} {
		for name, c := range cases {
			got, err := Triage(oneSection(letter, c.head, c.body))
			if err != nil || got.Fix != "" || got.FixCount != 0 {
				t.Errorf("(%s) %s: fix %q count %d, err %v", letter, name, got.Fix, got.FixCount, err)
			}
		}
	}
}

func TestTriageProseBesideOnlyDeferredFindingsIsNotFix(t *testing.T) {
	const owner = "- [owner] Which one?\n  Options:\n  1. a: one\n  2. b: two\n  Recommend: 1 - a"
	for _, letter := range []string{"A", "B", "D"} {
		got, err := Triage(oneSection(letter, " Section", evidence+"\n\n"+laterFinding))
		if err != nil || got.Fix != "" || got.FixCount != 0 || len(got.Later) != 1 {
			t.Errorf("(%s) later: fix %q count %d later %v, err %v", letter, got.Fix, got.FixCount, got.Later, err)
		}
		got, err = Triage(oneSection(letter, " Section", evidence+"\n\n"+owner))
		if err != nil || got.Fix != "" || got.FixCount != 0 || len(got.Owner) != 1 {
			t.Errorf("(%s) owner: fix %q count %d owner %v, err %v", letter, got.Fix, got.FixCount, got.Owner, err)
		}
		got, err = Triage(oneSection(letter, " Section", "- [later] Add a flag\n\n"+evidence))
		if err != nil || got.Fix != "" || got.FixCount != 0 || len(got.Later) != 1 {
			t.Errorf("(%s) paragraph after later: fix %q count %d later %v, err %v", letter, got.Fix, got.FixCount, got.Later, err)
		}
	}
}

func TestTriageNothingThenTaggedFindingKeepsTheFinding(t *testing.T) {
	for _, letter := range []string{"A", "B", "D"} {
		got, err := Triage(oneSection(letter, " Section", "nothing\n\n"+evidence+"\n\n"+fixFinding))
		if err != nil {
			t.Fatal(err)
		}
		if !got.Tagged || !strings.Contains(got.Fix, "engine.go:42 drops the error.") {
			t.Errorf("(%s): the tagged finding is lost: tagged %v, fix %q", letter, got.Tagged, got.Fix)
		}
		if strings.Contains(got.Fix, "I traced") {
			t.Errorf("(%s): the evidence is a finding: %q", letter, got.Fix)
		}
	}
}

func TestTriageUntaggedFindingIsStillFix(t *testing.T) {
	for _, letter := range []string{"A", "B", "D"} {
		got, err := Triage(oneSection(letter, " Section", "1. run.go:10 crashes on nil.\n\nnothing else was wrong."))
		if err != nil {
			t.Fatal(err)
		}
		if got.Tagged || !strings.Contains(got.Fix, "run.go:10 crashes on nil.") {
			t.Errorf("(%s): tagged %v, fix %q", letter, got.Tagged, got.Fix)
		}
	}
}

func TestTriageNothingAsFirstWordOfASentenceIsAFinding(t *testing.T) {
	for _, letter := range []string{"A", "B", "D"} {
		for _, body := range []string{"Nothing checks the error path.", "Nothing checks the error path.\n\n" + evidence, "nothing blocks a wrong size here", "nothing.go:12 drops the error."} {
			got, err := Triage(oneSection(letter, " Section", body))
			if err != nil || !strings.Contains(got.Fix, body) {
				t.Errorf("(%s) %q: fix %q, err %v", letter, body, got.Fix, err)
			}
		}
	}
}

func TestReviewerAndUIPromptsAllowEvidenceAfterNothing(t *testing.T) {
	for _, role := range []string{"reviewer", "ui"} {
		prompt, err := roles.Prompt(role)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(prompt, `you may add evidence after it`) || !strings.Contains(prompt, "Put no finding after it") {
			t.Errorf("%s prompt does not say that evidence may follow \"nothing\"", role)
		}
	}
}

func TestSavedReportsTriage(t *testing.T) {
	files, err := filepath.Glob(filepath.Join("testdata", "reports", "*.md"))
	if err != nil || len(files) != 6 {
		t.Fatalf("saved reports %v, %v; want 6", files, err)
	}
	for _, file := range files {
		data, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		wantFix := strings.HasPrefix(filepath.Base(file), "fix-")
		got, err := Triage(string(data))
		if err != nil {
			t.Errorf("%s: %v", file, err)
			continue
		}
		if (got.Fix != "") != wantFix {
			t.Errorf("%s: fix %q, want fix %v", file, got.Fix, wantFix)
		}
	}
}

func TestReportFallbackIsWrittenAt0600EvenOverAnExistingFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "report.md")
	if err := os.WriteFile(path, []byte("  \n"), 0o644); err != nil {
		t.Fatal(err)
	}
	(&Engine{}).readReport(path, "report.md", "vendor result")
	fi, err := os.Stat(path)
	if err != nil || fi.Mode().Perm() != 0o600 {
		t.Fatalf("report mode %v, %v; want 600", fi, err)
	}
}

const structuredQuestion = "Question: Which storage?\nOptions:\n1. local: use local storage\n2. remote: use remote storage\nRecommend: 1 - keeps data nearby\nDecision key: storage.engine"

func TestRecommendAcceptsDashes(t *testing.T) {
	for name, dash := range map[string]string{"hyphen": "-", "en dash": "–", "em dash": "—"} {
		t.Run(name, func(t *testing.T) {
			body := strings.Replace(structuredQuestion, "Recommend: 1 - keeps data nearby", "Recommend: 1 "+dash+" r", 1)
			rep, err := CheckReport(RoleReviewer, false, "## Owner needed\n"+body)
			if err != nil {
				t.Fatal(err)
			}
			if rep.Ask == nil || rep.Ask.Recommend != 1 || rep.Ask.Reason != "r" {
				t.Fatalf("ask %+v", rep.Ask)
			}
		})
	}
	for name, line := range map[string]string{"no separator": "Recommend: 1 r", "double hyphen": "Recommend: 1 -- r"} {
		t.Run(name, func(t *testing.T) {
			body := strings.Replace(structuredQuestion, "Recommend: 1 - keeps data nearby", line, 1)
			_, err := CheckReport(RoleReviewer, false, "## Owner needed\n"+body)
			if err == nil {
				t.Fatal("accepted")
			}
			shapeProblems(t, err)
		})
	}
}

func TestCheckReportParsesAStructuredQuestion(t *testing.T) {
	rep, err := CheckReport(RoleReviewer, false, "## Owner needed\n"+structuredQuestion)
	if err != nil {
		t.Fatal(err)
	}
	if rep.Ask == nil || rep.Ask.Title != "Which storage?" || len(rep.Ask.Options) != 2 || rep.Ask.Options[0].Label != "local" || rep.Ask.Options[0].Summary != "use local storage" || rep.Ask.Recommend != 1 || rep.Ask.Reason != "keeps data nearby" || rep.Question != structuredQuestion {
		t.Fatalf("report: %+v", rep)
	}
	for name, body := range map[string]string{
		"one option":             strings.Replace(structuredQuestion, "2. remote: use remote storage\n", "", 1),
		"five options":           strings.Replace(structuredQuestion, "Recommend:", "3. three: third\n4. four: fourth\n5. five: fifth\nRecommend:", 1),
		"unknown recommendation": strings.Replace(structuredQuestion, "Recommend: 1", "Recommend: 3", 1),
		"duplicate label":        strings.Replace(structuredQuestion, "2. remote:", "2. local:", 1),
		"empty title":            strings.Replace(structuredQuestion, "Which storage?", "", 1),
		"empty reason":           strings.Replace(structuredQuestion, "keeps data nearby", "", 1),
		"missing recommendation": strings.Replace(structuredQuestion, "Recommend: 1 - keeps data nearby\n", "", 1),
		"missing question":       strings.Replace(structuredQuestion, "Question: Which storage?\n", "", 1),
		"bad numbering":          strings.Replace(structuredQuestion, "2. remote", "4. remote", 1),
		"empty summary":          strings.Replace(structuredQuestion, "use remote storage", "", 1),
	} {
		t.Run(name, func(t *testing.T) {
			_, err := CheckReport(RoleReviewer, false, "## Owner needed\n"+body)
			if err == nil {
				t.Fatal("malformed structured question accepted")
			}
			shapeProblems(t, err)
		})
	}
}

func TestStructuredQuestionAcceptsLeadingContext(t *testing.T) {
	body := "The storage migration is blocked.\nKeep the existing data intact.\n\n" + structuredQuestion
	rep, err := CheckReport(RoleReviewer, false, "## Owner needed\n"+body)
	if err != nil {
		t.Fatal(err)
	}
	if rep.Question != body || rep.Ask == nil || rep.Ask.Title != "Which storage?" || len(rep.Ask.Options) != 2 || rep.Ask.Recommend != 1 {
		t.Fatalf("context or structured question lost: %+v", rep)
	}
}

// S288 (owner decision 2026-11-07): the Owner needed block gets the same
// leniency as an owner finding. Lines that are not the block are context and
// stay in the raw question, which replaces the S256 rule that refused them.
func TestStructuredQuestionKeepsContextInsideBlock(t *testing.T) {
	for _, after := range []string{"Question: Which storage?", "Recommend: 1 - keeps data nearby"} {
		t.Run(after, func(t *testing.T) {
			body := "Leading context is allowed.\n" + strings.Replace(structuredQuestion, after, after+"\nExtra context inside the block.", 1)
			rep, err := CheckReport(RoleReviewer, false, "## Owner needed\n"+body)
			if err != nil {
				t.Fatal(err)
			}
			if rep.Ask == nil || rep.Ask.Title != "Which storage?" || len(rep.Ask.Options) != 2 || rep.Ask.Recommend != 1 {
				t.Errorf("question lost: %+v", rep.Ask)
			}
			if !strings.Contains(rep.Question, "Extra context inside the block.") || !strings.Contains(rep.Question, "Leading context is allowed.") {
				t.Errorf("context not kept with the question: %q", rep.Question)
			}
		})
	}
}

// S288: context inside or after the block is shown with the question, above
// its block, as a blocker finding's question is (askBlocker).
func TestOwnerNeededShowsTrailingContextBeforeTheBlock(t *testing.T) {
	body := "Leading context.\n" + strings.Replace(structuredQuestion, "Question: Which storage?", "Question: Which storage?\nInside context.", 1) + "\nTrailing context.\n"
	rep, err := CheckReport(RoleReviewer, false, "## Owner needed\n"+body)
	if err != nil {
		t.Fatal(err)
	}
	lead, inside, trail, block := strings.Index(rep.Question, "Leading context."), strings.Index(rep.Question, "Inside context."), strings.Index(rep.Question, "Trailing context."), strings.Index(rep.Question, "Question: Which storage?")
	if lead < 0 || inside < 0 || trail < 0 || block < 0 || !(lead < inside && inside < trail && trail < block) {
		t.Errorf("order wrong (lead %d, inside %d, trail %d, block %d): %q", lead, inside, trail, block, rep.Question)
	}
	if rep.Ask == nil || rep.Key != "storage.engine" {
		t.Errorf("ask %+v, key %q", rep.Ask, rep.Key)
	}
}

func TestStructuredQuestionRefusesMisplacedOrMarkedLines(t *testing.T) {
	base := strings.Replace(structuredQuestion, "\nDecision key: storage.engine", "", 1)
	for name, body := range map[string]string{
		"marked decision key":    base + "\n- Decision key: a.b\n",
		"option after recommend": base + "\n3. other: third\n",
		"paren option":           strings.Replace(base, "Recommend:", "3) other: third\nRecommend:", 1),
		"no space option":        strings.Replace(base, "Recommend:", "3.other: third\nRecommend:", 1),
	} {
		t.Run(name, func(t *testing.T) {
			_, err := CheckReport(RoleReviewer, false, "## Owner needed\n"+body)
			if err == nil {
				t.Fatal("accepted")
			}
			mustMention(t, shapeProblems(t, err), shapeTail)
		})
	}
}

func TestOwnerNeededFreeTextWithRecommendBulletsIsNotAQuestion(t *testing.T) {
	body := "Two ways to go.\n- Recommend: wait for the owner\n- Reason: the API is not final\n"
	rep, err := CheckReport(RoleReviewer, false, "## Owner needed\n"+body)
	if err != nil || rep.Ask != nil || rep.Question != strings.TrimSpace(body) {
		t.Errorf("free text: %+v, %v", rep, err)
	}
}

func TestStructuredQuestionRefusesContextBetweenOptions(t *testing.T) {
	body := strings.Replace(structuredQuestion, "1. local: use local storage", "1. local: use local storage\nExtra context between the options.", 1)
	_, err := CheckReport(RoleReviewer, false, "## Owner needed\n"+body)
	if err == nil {
		t.Fatal("context between the options was accepted")
	}
	shapeProblems(t, err)
}

func TestStructuredQuestionAcceptsListMarkers(t *testing.T) {
	body := "Question: Which storage?\n- Options:\n  - 1. local: use local storage\n  - 2. remote: use remote storage\n* Recommend: 1 - keeps data nearby\n"
	rep, err := CheckReport(RoleReviewer, false, "## Owner needed\n"+body)
	if err != nil || rep.Ask == nil || len(rep.Ask.Options) != 2 || rep.Ask.Options[1].Label != "remote" || rep.Ask.Recommend != 1 || rep.Ask.Reason != "keeps data nearby" {
		t.Fatalf("marked block: %+v, %v", rep, err)
	}
}

func TestVerdictLineIsNeverLenient(t *testing.T) {
	text := "- VERDICT: PASS\n\nTests: 1 passed, 0 failed\n\n## Owner needed\nnone\n"
	_, err := CheckReport(RoleGate, false, text)
	if err == nil {
		t.Fatal("a verdict line behind a list marker was accepted")
	}
	mustMention(t, shapeProblems(t, err), "VERDICT")
}

const fencedQuestionBlock = "Question: ONE LINE TITLE\nOptions:\n1. LABEL: summary\n2. OTHER: another summary\nRecommend: 1 - reason"

func TestStructuredQuestionInsideAFenceIsAccepted(t *testing.T) {
	for _, open := range []string{"```text", "```"} {
		t.Run(open, func(t *testing.T) {
			q, err := parseOwnerQuestion(open + "\n" + fencedQuestionBlock + "\n```\n")
			if err != nil || q == nil {
				t.Fatalf("fenced question: %v, %v", q, err)
			}
			if q.Title != "ONE LINE TITLE" || len(q.Options) != 2 || q.Recommend != 1 {
				t.Errorf("parsed %+v", q)
			}
		})
	}
}

func TestOwnerFreeText(t *testing.T) {
	for name, tc := range map[string]struct {
		text string
		want bool
	}{
		"plain":      {"## Owner needed\nShould the cap be 4 or 8?\n", true},
		"legacy":     {"## Owner needed\n" + question, true},
		"bullets":    {"## Owner needed\nTwo ways to go.\n- Recommend: wait for the owner\n- Reason: the API is not final\n", true},
		"none":       {ownerNone, false},
		"s942":       {s942Report, false},
		"feedback":   {s942Report + s942Feedback, false},
		"structured": {"## Owner needed\n" + structuredQuestion, false},
		"retry":      {"## Owner needed\n" + retryQuestion, false},
		"malformed":  {"## Owner needed\nQuestion: Which?\nOptions:\n1. a: x\n", false},
		"absent":     {"Done.\n", false},
		"finding":    {"[owner] Which scope?\n", false},
	} {
		t.Run(name, func(t *testing.T) {
			if got := ownerFreeText(tc.text); got != tc.want {
				t.Fatalf("ownerFreeText = %v, want %v", got, tc.want)
			}
		})
	}
}

// S1881 (adj 1169): an option may carry a [change] or [keep] tag after its
// number. An untagged option is a keep option, and another tag is a shape error.
func TestOwnerOptionTags(t *testing.T) {
	block := func(option string) string {
		return "Question: Which?\nOptions:\n" + option + "\n2. other: something else\nRecommend: 2 - fine\n"
	}
	for line, want := range map[string]Option{
		"1. [change] cap: limit to 2 lines": {Label: "cap", Summary: "limit to 2 lines", Change: true},
		"1. [keep] as-is: leave it":         {Label: "as-is", Summary: "leave it"},
		"1. cap: limit":                     {Label: "cap", Summary: "limit"},
	} {
		q, err := parseOwnerQuestion(block(line))
		if err != nil || q == nil {
			t.Fatalf("%q: %v, %v", line, q, err)
		}
		if q.Options[0] != want {
			t.Errorf("%q parsed as %+v, want %+v", line, q.Options[0], want)
		}
	}
	if q, err := parseOwnerQuestion(block("1. [other] cap: x")); err == nil {
		t.Errorf("unknown tag accepted: %+v", q.Options)
	} else if cause := shapeCause(err); !strings.Contains(cause, "[other]") {
		t.Errorf("unknown tag: cause %q does not name the tag", cause)
	}
}

// S288: context after the block, even inside a copied fence, is kept as
// context; it no longer refuses the block (it did under S256).
func TestFenceDoesNotHideContextInsideTheBlock(t *testing.T) {
	q, err := parseOwnerQuestion("```text\n" + fencedQuestionBlock + "\nSome context after the block.\n```\n")
	if err != nil || q == nil || q.Title != "ONE LINE TITLE" || len(q.Options) != 2 || q.Recommend != 1 {
		t.Errorf("fenced block with trailing context: %+v, %v", q, err)
	}
	_, err = parseOwnerQuestion("```text\n" + strings.Replace(fencedQuestionBlock, "1. LABEL: summary", "1. LABEL: summary\nSome context between the options.", 1) + "\n```\n")
	if err == nil || !strings.Contains(err.Error(), "Owner needed requires") {
		t.Errorf("context between options inside a fence was accepted: %v", err)
	}
}

// S1899 (adj 1270): a `Routine: yes` line marks a question as routine. Only that
// exact line marks it, and the mark leaves the options, the recommendation and
// the reason as they are.
func TestOwnerRoutineMark(t *testing.T) {
	const plain = "Question: Which store?\nOptions:\n1. a: one\n2. b: two\nRecommend: 1 - cheaper"
	base, err := parseOwnerQuestion(plain)
	if err != nil || base.Routine {
		t.Fatalf("plain block: %+v, %v", base, err)
	}
	for name, body := range map[string]string{
		"after Recommend":  plain + "\nRoutine: yes",
		"before Recommend": "Question: Which store?\nOptions:\n1. a: one\n2. b: two\nRoutine: yes\nRecommend: 1 - cheaper",
	} {
		t.Run("block "+name, func(t *testing.T) {
			q, err := parseOwnerQuestion(body)
			if err != nil || q == nil || !q.Routine {
				t.Fatalf("not routine: %+v, %v", q, err)
			}
			q.Routine = false
			if !reflect.DeepEqual(q, base) {
				t.Errorf("the mark changed the question: %+v, want %+v", q, base)
			}
		})
	}
	for name, body := range map[string]string{
		"Routine: no":     plain + "\nRoutine: no",
		"behind a marker": plain + "\n- Routine: yes",
	} {
		if q, err := parseOwnerQuestion(body); err != nil || q.Routine {
			t.Errorf("block %s: routine %v, %v", name, q != nil && q.Routine, err)
		}
	}

	ownerBody := "- [owner] Which store?\n  Options:\n  1. a: one\n  2. b: two\n  Recommend: 1 - cheaper"
	for name, tc := range map[string]struct {
		body string
		want bool
	}{
		"finding, mark after Recommend":  {ownerBody + "\n  Routine: yes", true},
		"finding, mark before Recommend": {"- [owner] Which store?\n  Options:\n  1. a: one\n  2. b: two\n  Routine: yes\n  Recommend: 1 - cheaper", true},
		"finding, no mark":               {ownerBody, false},
		"finding, Routine: no":           {ownerBody + "\n  Routine: no", false},
		"finding, mark behind a marker":  {ownerBody + "\n  - Routine: yes", false},
	} {
		t.Run(name, func(t *testing.T) {
			got, err := Triage(review(tc.body, "nothing", "nothing", "nothing"))
			if err != nil || len(got.Owner) != 1 || got.Owner[0].Ask == nil {
				t.Fatalf("owner finding: %+v, %v", got, err)
			}
			ask := got.Owner[0].Ask
			if ask.Routine != tc.want {
				t.Errorf("routine %v, want %v", ask.Routine, tc.want)
			}
			if len(ask.Options) != 2 || ask.Options[1].Label != "b" || ask.Recommend != 1 || ask.Reason != "cheaper" {
				t.Errorf("the mark changed the question: %+v", ask)
			}
		})
	}
}
