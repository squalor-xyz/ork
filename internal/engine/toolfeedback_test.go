// SPDX-License-Identifier: GPL-3.0-or-later

package engine

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/squalor-xyz/ork/internal/adjcli"
	"github.com/squalor-xyz/ork/internal/clitest"
	"github.com/squalor-xyz/ork/internal/registry"
	"github.com/squalor-xyz/ork/internal/runrec"
	"github.com/squalor-xyz/ork/internal/slicercli"
)

func nearFeedbackRun(t *testing.T, title string, listExit, noteExit int) (*harness, runrec.Record, string) {
	return nearFeedbackRowsRun(t, title, listExit, noteExit, []slicercli.Item{{ID: "S419", Title: near419, Status: "open"}})
}

func nearFeedbackRowsRun(t *testing.T, title string, listExit, noteExit int, items []slicercli.Item) (*harness, runrec.Record, string) {
	t.Helper()
	root := filepath.Join(t.TempDir(), "target")
	rows, _ := json.Marshal(items)
	h, e := toolFeedbackRun(t, root, func(o *harnessOpts) {
		fileRoutes("S900")(o)
		o.routes = append(o.routes,
			clitest.Route{Tool: "slicer", Args: []string{"list", "--json", "--lean", "--root", root}, Stdout: string(rows), Exit: listExit},
			clitest.Route{Tool: "slicer", Args: []string{"note", "S900"}, Prefix: true, Stdout: `{}`, Exit: noteExit},
		)
	}, "tool feedback: 1. reviewer | tool: slicer | kind: friction | proposal: "+title+" | evidence: measured pair")
	return h, requireState(t, e, runrec.StateAwaitingApproval), root
}

func checkNearFeedback(t *testing.T, h *harness, rec runrec.Record, root string, wantNear bool) {
	t.Helper()
	wantList := []string{"list", "--json", "--lean", "--root", root}
	var found bool
	for _, call := range h.calls("slicer", "list") {
		found = found || reflect.DeepEqual(call, wantList)
	}
	if !found {
		t.Error("missing target slicer list call")
	}
	if len(rec.ToolFeedback) != 1 || rec.ToolFeedback[0].Filed != "S900" {
		t.Errorf("filing lost: %+v", rec.ToolFeedback)
	}
	raw, err := os.ReadFile(filepath.Join(h.store.RunDir(rec.ID), "run.json"))
	var disk struct {
		ToolFeedback []map[string]json.RawMessage `json:"tool_feedback"`
	}
	if err != nil || json.Unmarshal(raw, &disk) != nil || len(disk.ToolFeedback) != 1 {
		t.Fatalf("read persisted feedback: %s, %v", raw, err)
	}
	var gotNear []string
	if rawNear, ok := disk.ToolFeedback[0]["near"]; ok {
		if err := json.Unmarshal(rawNear, &gotNear); err != nil {
			t.Fatal(err)
		}
	}
	var want []string
	if wantNear {
		want = []string{"S419"}
	}
	if !reflect.DeepEqual(gotNear, want) {
		t.Errorf("persisted near = %v, want %v", gotNear, want)
	}
	var notes [][]string
	for _, call := range h.calls("slicer", "note") {
		if len(call) > 1 && call[1] == "S900" {
			notes = append(notes, call)
		}
	}
	if wantNear {
		wantNote := []string{"note", "S900", "--text=possible duplicate of S419", "--render", "--json", "--root", root}
		if !reflect.DeepEqual(notes, [][]string{wantNote}) {
			t.Errorf("notes = %q, want %q", notes, wantNote)
		}
	} else if len(notes) != 0 {
		t.Errorf("unexpected notes: %q", notes)
	}
}

func checkDoneFeedback(t *testing.T, items []slicercli.Item, noteExit int, wantNotes, wantNear []string, wantError bool) {
	t.Helper()
	h, rec, _ := nearFeedbackRowsRun(t, near438, 0, noteExit, items)
	var notes []string
	for _, call := range h.calls("slicer", "note") {
		if len(call) > 1 && call[1] == "S900" {
			notes = append(notes, strings.TrimPrefix(call[2], "--text="))
		}
	}
	if !reflect.DeepEqual(notes, wantNotes) {
		t.Errorf("notes = %q, want %q", notes, wantNotes)
	}
	raw, err := os.ReadFile(filepath.Join(h.store.RunDir(rec.ID), "run.json"))
	if err != nil {
		t.Fatal(err)
	}
	var disk runrec.Record
	if err := json.Unmarshal(raw, &disk); err != nil {
		t.Fatal(err)
	}
	if len(disk.ToolFeedback) != 1 {
		t.Fatalf("feedback = %+v", disk.ToolFeedback)
	}
	f := disk.ToolFeedback[0]
	if f.Filed != "S900" || !reflect.DeepEqual(f.Near, wantNear) {
		t.Errorf("persisted filing = %q, near = %v; want S900, %v", f.Filed, f.Near, wantNear)
	}
	if got := strings.HasPrefix(f.FileError, "near duplicates:"); got != wantError {
		t.Errorf("file_error = %q, want near duplicates error %v", f.FileError, wantError)
	}
}

func TestToolFeedbackDoneNearTitleIsNotedOnTheNewSlice(t *testing.T) {
	checkDoneFeedback(t, []slicercli.Item{{ID: "S419", Title: near419, Status: "done"}}, 0, []string{"possibly covered by done S419"}, nil, false)
}

func TestToolFeedbackOpenAndDoneNearTitlesAddTwoNotes(t *testing.T) {
	checkDoneFeedback(t, []slicercli.Item{{ID: "S419", Title: near419, Status: "open"}, {ID: "S420", Title: near419, Status: "done"}}, 0, []string{"possible duplicate of S419", "possibly covered by done S420"}, []string{"S419"}, false)
}

func TestToolFeedbackRetiredNearTitleAddsNoNote(t *testing.T) {
	checkDoneFeedback(t, []slicercli.Item{{ID: "S419", Title: near419, Status: "retired"}}, 0, nil, nil, false)
}

func TestToolFeedbackDoneNoteFailureStillFiles(t *testing.T) {
	checkDoneFeedback(t, []slicercli.Item{{ID: "S419", Title: near419, Status: "done"}}, 3, []string{"possibly covered by done S419"}, nil, true)
}

func TestToolFeedbackFailedOpenNoteStillAddsDoneNote(t *testing.T) {
	checkDoneFeedback(t, []slicercli.Item{{ID: "S419", Title: near419, Status: "open"}, {ID: "S420", Title: near419, Status: "done"}}, 3, []string{"possible duplicate of S419", "possibly covered by done S420"}, []string{"S419"}, true)
}

func TestToolFeedbackNearDuplicateIsNotedOnTheNewSlice(t *testing.T) {
	h, rec, root := nearFeedbackRun(t, near438, 0, 0)
	checkNearFeedback(t, h, rec, root, true)
}

func TestToolFeedbackWithNoNearDuplicateAddsNoNote(t *testing.T) {
	h, rec, root := nearFeedbackRun(t, "capture dashboard screenshots", 0, 0)
	checkNearFeedback(t, h, rec, root, false)
}

func TestToolFeedbackListFailureStillFiles(t *testing.T) {
	h, rec, root := nearFeedbackRun(t, near438, 3, 0)
	checkNearFeedback(t, h, rec, root, false)
}

func TestToolFeedbackNearDuplicateNoteFailureStillFiles(t *testing.T) {
	h, rec, root := nearFeedbackRun(t, near438, 0, 3)
	checkNearFeedback(t, h, rec, root, true)
}

const (
	tf1 = "tool feedback: 1. reviewer | tool: slicer | kind: friction | proposal: show the Check line in --lean | evidence: ran slicer show S12 --lean twice"
	tf2 = "tool feedback: 2. reviewer | tool: ork | kind: deterministic-check | proposal: reject a report with no Tests line early | evidence: run-20261112 had a retry; the line was a | pipe in the text"
	tf3 = "tool feedback: 3. reviewer | tool: gofmt | kind: feature | proposal: print the diff | evidence: none"
	tf4 = "tool feedback: 4. reviewer | tool: slicer | kind: feature | proposal: a fourth | evidence: dropped"
)

func TestCheckReportParsesToolFeedback(t *testing.T) {
	text := review("nothing", "nothing", "nothing", "nothing") + "\n" + tf1 + "\n" + tf2 + "\n"
	rep, err := CheckReport(RoleReviewer, false, text)
	if err != nil {
		t.Fatalf("tool feedback after Owner needed is a shape error: %v", err)
	}
	want := []ToolFeedback{
		{Role: RoleReviewer, Tool: "slicer", Kind: "friction", Proposal: "show the Check line in --lean", Evidence: "ran slicer show S12 --lean twice"},
		{Role: RoleReviewer, Tool: "ork", Kind: "deterministic-check", Proposal: "reject a report with no Tests line early", Evidence: "run-20261112 had a retry; the line was a | pipe in the text"},
	}
	if !reflect.DeepEqual(rep.ToolFeedback, want) {
		t.Fatalf("tool feedback %+v, want %+v", rep.ToolFeedback, want)
	}
	if rep.Question != "" || rep.Ask != nil {
		t.Fatalf("tool feedback became an owner question: %q", rep.Question)
	}
}

// The role is the one that wrote the report, whatever name the line carries.
func TestCheckReportToolFeedbackRoleIsTheReportingRole(t *testing.T) {
	line := strings.Replace(tf1, "1. reviewer", "1. gate", 1)
	rep, err := CheckReport(RoleReviewer, false, review("nothing", "nothing", "nothing", "nothing")+line+"\n")
	if err != nil || len(rep.ToolFeedback) != 1 || rep.ToolFeedback[0].Role != RoleReviewer {
		t.Fatalf("%+v, %v", rep, err)
	}
}

func TestCheckReportDropsAFourthAndMalformedToolFeedback(t *testing.T) {
	base := review("nothing", "nothing", "nothing", "nothing")
	t.Run("a fourth line", func(t *testing.T) {
		rep, err := CheckReport(RoleReviewer, false, base+tf1+"\n"+tf2+"\n"+tf3+"\n"+tf4+"\n")
		if err != nil || len(rep.ToolFeedback) != 3 || rep.ToolFeedback[2].Tool != "gofmt" {
			t.Fatalf("%+v, %v", rep, err)
		}
	})
	for name, bad := range map[string]string{
		"unknown kind":     "tool feedback: 1. reviewer | tool: slicer | kind: complaint | proposal: p | evidence: e",
		"missing evidence": "tool feedback: 1. reviewer | tool: slicer | kind: friction | proposal: p",
		"fields reordered": "tool feedback: 1. reviewer | kind: friction | tool: slicer | proposal: p | evidence: e",
		"no number":        "tool feedback: reviewer | tool: slicer | kind: friction | proposal: p | evidence: e",
		"blank proposal":   "tool feedback: 1. reviewer | tool: slicer | kind: friction | proposal:    | evidence: e",
		"blank tool":       "tool feedback: 1. reviewer | tool:    | kind: friction | proposal: p | evidence: e",
		"free text":        "tool feedback: the tool is slow",
		"none":             "tool feedback: none",
	} {
		t.Run(name, func(t *testing.T) {
			// The malformed line comes first and between well-formed ones: it is
			// dropped and costs no shape error and no slot.
			rep, err := CheckReport(RoleReviewer, false, base+bad+"\n"+tf1+"\n"+bad+"\n"+tf2+"\n")
			if err != nil {
				t.Fatalf("shape error: %v", err)
			}
			if len(rep.ToolFeedback) != 2 || rep.ToolFeedback[0].Tool != "slicer" || rep.ToolFeedback[1].Tool != "ork" {
				t.Fatalf("%+v", rep.ToolFeedback)
			}
		})
	}
}

// A role may dress the line as a list item or in backticks. It is read the same
// way, and a malformed one is dropped, so it never becomes an owner question.
func TestCheckReportReadsDecoratedToolFeedbackLines(t *testing.T) {
	base := review("nothing", "nothing", "nothing", "nothing")
	for name, dress := range map[string]func(string) string{
		"dash":            func(l string) string { return "- " + l },
		"star":            func(l string) string { return "* " + l },
		"plus":            func(l string) string { return "+ " + l },
		"number":          func(l string) string { return "1. " + l },
		"paren number":    func(l string) string { return "2) " + l },
		"backticks":       func(l string) string { return "`" + l + "`" },
		"dash, backticks": func(l string) string { return "- `" + l + "`" },
		"indented dash":   func(l string) string { return "  - " + l },
	} {
		t.Run(name, func(t *testing.T) {
			rep, err := CheckReport(RoleReviewer, false, base+dress(tf1)+"\n"+dress(tf2)+"\n")
			if err != nil {
				t.Fatalf("shape error: %v", err)
			}
			if rep.Question != "" || rep.Ask != nil {
				t.Fatalf("the line became an owner question: %q", rep.Question)
			}
			if len(rep.ToolFeedback) != 2 || rep.ToolFeedback[0].Tool != "slicer" || rep.ToolFeedback[1].Evidence != "run-20261112 had a retry; the line was a | pipe in the text" {
				t.Fatalf("%+v", rep.ToolFeedback)
			}
			bad := "tool feedback: 1. reviewer | tool: slicer | kind: complaint | proposal: p | evidence: e"
			rep, err = CheckReport(RoleReviewer, false, base+dress(bad)+"\n")
			if err != nil || rep.Question != "" || len(rep.ToolFeedback) != 0 {
				t.Fatalf("a malformed line: %+v, %v", rep, err)
			}
		})
	}
}

func TestCheckReportWithoutToolFeedbackPassesAsBefore(t *testing.T) {
	for _, role := range []string{RoleImplementer, RoleReviewer, RoleGate} {
		text := review("nothing", "nothing", "nothing", "nothing")
		switch role {
		case RoleImplementer:
			text = implReport
		case RoleGate:
			text = gatePass
		}
		rep, err := CheckReport(role, false, text)
		if err != nil || len(rep.ToolFeedback) != 0 {
			t.Errorf("%s: %+v, %v", role, rep, err)
		}
	}
}

// Tool feedback is not a finding: triage reads the same report with or without
// it, and the gate's verdict and fix text do not change (relay v12).
func TestToolFeedbackNeverChangesAGatesVerdictOrFindings(t *testing.T) {
	for name, plain := range map[string]string{"pass": gatePass, "fail": gateFail} {
		t.Run(name, func(t *testing.T) {
			withFeedback := strings.Replace(plain, "- ", tf1+"\n- ", 1) + tf2 + "\n" + tf3 + "\n" + tf4 + "\n" + "tool feedback: garbled\n"
			a, errA := CheckReport(RoleGate, false, plain)
			b, errB := CheckReport(RoleGate, false, withFeedback)
			if errA != nil || errB != nil || a.Verdict != b.Verdict || a.Passed != b.Passed || a.Failed != b.Failed || b.Question != "" {
				t.Fatalf("verdict: %+v %v vs %+v %v", a, errA, b, errB)
			}
			if len(b.ToolFeedback) != 3 {
				t.Fatalf("feedback %+v", b.ToolFeedback)
			}
			ta, errA := TriageGate(plain)
			tb, errB := TriageGate(withFeedback)
			if errA != nil || errB != nil {
				t.Fatalf("%v %v", errA, errB)
			}
			if !reflect.DeepEqual(ta, tb) || strings.Contains(tb.Fix, "tool feedback") {
				t.Fatalf("triage differs:\n%+v\n%+v", ta, tb)
			}
		})
	}
}

func TestToolFeedbackIsNotAReviewFinding(t *testing.T) {
	plain := findingsReview("engine.go:10 drops the error.")
	// The line sits in section (D) and after the Owner needed section.
	withFeedback := strings.Replace(plain, "\n## Owner needed", "\n"+tf1+"\n\n## Owner needed", 1) + tf2 + "\n"
	a, errA := Triage(plain)
	b, errB := Triage(withFeedback)
	if errA != nil || errB != nil || !reflect.DeepEqual(a, b) || strings.Contains(b.Fix, "tool feedback") {
		t.Fatalf("%+v %v vs %+v %v", a, errA, b, errB)
	}
	fa, _ := Findings(plain)
	fb, _ := Findings(withFeedback)
	if fa != fb {
		t.Fatalf("findings differ: %q vs %q", fa, fb)
	}
}

func TestEveryRoleMayEndItsReportWithToolFeedback(t *testing.T) {
	for _, role := range []string{RoleImplementer, RoleReviewer, RoleGate, RoleArchitect, RoleUI} {
		var text string
		switch role {
		case RoleImplementer:
			text = implReport
		case RoleGate:
			text = gatePass
		case RoleArchitect:
			text = "Shape is fine.\n" + ownerNone
		default:
			text = cleanReview
		}
		rep, err := CheckReport(role, false, text+"\n"+tf1+"\n")
		if err != nil || len(rep.ToolFeedback) != 1 || rep.ToolFeedback[0].Role != role {
			t.Errorf("%s: %+v, %v", role, rep, err)
		}
	}
	rep, err := CheckReport(RoleImplementer, true, finishReport+tf1+"\n")
	if err != nil || len(rep.ToolFeedback) != 1 {
		t.Errorf("finish step: %+v, %v", rep, err)
	}
}

// Roles report 5 tool feedback lines in all; the record keeps the first 3, in
// report order, each with its role. The run goes on as before.
func TestRunKeepsAtMostThreeToolFeedbackEntries(t *testing.T) {
	h := newHarness(t)
	h.runner.script = func(req Request, n int) (Result, error) {
		switch req.Role {
		case RoleImplementer:
			return Result{Exit: ExitOK, Session: "sess-impl", Report: implReport + strings.Replace(tf1, "reviewer", "implementer", 1) + "\n" + strings.Replace(tf2, "reviewer", "implementer", 1) + "\n"}, nil
		case RoleReviewer:
			return Result{Exit: ExitOK, Session: "sess-reviewer", Report: cleanReview + tf3 + "\n" + tf4 + "\n"}, nil
		case RoleGate:
			return Result{Exit: ExitOK, Session: "sess-gate", Report: gatePass + "tool feedback: 1. gate | tool: slicer | kind: feature | proposal: fifth | evidence: e\n"}, nil
		}
		return Result{}, nil
	}
	e := h.start()
	rec := requireState(t, e, runrec.StateAwaitingApproval)
	var got []string
	for _, f := range rec.ToolFeedback {
		got = append(got, f.Role+"/"+f.Tool+"/"+f.Kind)
	}
	if want := []string{"implementer/slicer/friction", "implementer/ork/deterministic-check", "reviewer/gofmt/feature"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("recorded tool feedback %v, want %v", got, want)
	}
	if rec.ToolFeedback[0].Proposal != "show the Check line in --lean" || rec.ToolFeedback[0].Evidence == "" {
		t.Fatalf("entry %+v", rec.ToolFeedback[0])
	}
	if len(rec.Findings) != 0 || len(rec.Questions) != 0 {
		t.Fatalf("tool feedback became findings %+v or questions %+v", rec.Findings, rec.Questions)
	}
}

// A gate that passes with tool feedback is still a pass: the ledger step closes
// with the verdict and nothing about the feedback reaches slicer.
func TestAGatesToolFeedbackDoesNotChangeTheRun(t *testing.T) {
	run := func(fail bool, feedback string) (runrec.Record, string) {
		h := newHarness(t)
		h.runner.script = func(req Request, n int) (Result, error) {
			if req.Role == RoleGate {
				report := gatePass
				if fail && req.Round == 1 {
					report = gateFail
				}
				return Result{Exit: ExitOK, Session: "sess-gate", Report: report + feedback}, nil
			}
			return Result{}, nil
		}
		e := h.start()
		var verdicts []string
		for _, c := range h.calls("slicer", "relay-run", "step") {
			s := join(c)
			if i := strings.Index(s, "--verdict "); i >= 0 {
				verdicts = append(verdicts, strings.Fields(s[i:])[1])
			}
			if strings.Contains(s, "feedback") {
				t.Errorf("tool feedback reached slicer: %s", s)
			}
		}
		return e.Snapshot(), strings.Join(verdicts, ",") + " " + strings.Join(h.runner.roles(), ",")
	}
	for _, fail := range []bool{false, true} {
		plainRec, plain := run(fail, "")
		fbRec, with := run(fail, tf1+"\n"+tf2+"\n")
		if plain != with || plainRec.State != fbRec.State || plainRec.Round != fbRec.Round || len(plainRec.Findings) != len(fbRec.Findings) {
			t.Errorf("fail=%v: run differs\n plain %s %s/%d\n with  %s %s/%d", fail, plain, plainRec.State, plainRec.Round, with, fbRec.State, fbRec.Round)
		}
		// The failing gate runs twice with the same 2 lines; the repeat has the
		// same keys (S387, adj 414), so the record keeps 2 either way.
		if len(fbRec.ToolFeedback) != 2 {
			t.Errorf("fail=%v: recorded %d entries, want 2: %+v", fail, len(fbRec.ToolFeedback), fbRec.ToolFeedback)
		}
	}
}

// No later brief carries a role's tool feedback: not the fix round after a
// reviewer's untagged or tagged finding, not the fix round after a failed gate,
// not the earlier reports a later role reads, and not the note on the item.
func TestToolFeedbackIsNotSentBackToARole(t *testing.T) {
	const marker = "show the Check line in --lean" // the proposal of tf1
	for name, tc := range map[string]struct {
		role   string
		report string
		want   string
	}{
		"untagged reviewer finding": {RoleReviewer, findingsReview("engine.go:10 drops the error.") + tf1 + "\n", "engine.go:10 drops the error."},
		"tagged reviewer finding":   {RoleReviewer, review(fixFinding, "nothing", "nothing", "nothing") + tf1 + "\n", "engine.go:42 drops the error."},
		// The line sits near the top so that a summary of the report would hold it.
		"failed gate": {RoleGate, strings.Replace(gateFail, "\n\n", "\n"+tf1+"\n\n", 1), "engine.go:10 missing nil check"},
	} {
		t.Run(name, func(t *testing.T) {
			h := newHarness(t)
			h.runner.script = func(req Request, n int) (Result, error) {
				if req.Role == tc.role && req.Round == 1 {
					return Result{Exit: ExitOK, Session: "sess-" + req.Role, Report: tc.report}, nil
				}
				return Result{}, nil
			}
			h.start()
			var fix int
			for _, r := range h.runner.requests() {
				if r.Role == RoleImplementer && r.Round > 1 {
					fix++
					if !strings.Contains(r.Brief, tc.want) || strings.Contains(r.Brief, marker) {
						t.Errorf("fix brief:\n%s", r.Brief)
					}
				}
			}
			if fix == 0 {
				t.Fatal("no fix round ran")
			}
			for _, c := range h.calls("slicer", "note") {
				if strings.Contains(join(c), marker) {
					t.Errorf("tool feedback reached a slicer note: %s", join(c))
				}
			}
		})
	}
}

func TestEarlierReportsDoNotCarryToolFeedback(t *testing.T) {
	const marker = "show the Check line in --lean"
	h := newHarness(t)
	h.runner.script = func(req Request, n int) (Result, error) {
		if req.Role == RoleImplementer && req.Round == 1 {
			return Result{Exit: ExitOK, Session: "sess-impl", Report: implReport + strings.Replace(tf1, "reviewer", "implementer", 1) + "\n"}, nil
		}
		return Result{}, nil
	}
	h.start()
	var saw bool
	for _, r := range h.runner.requests() {
		if r.Role == RoleReviewer {
			saw = true
			if !strings.Contains(r.Brief, "Earlier reports") || !strings.Contains(r.Brief, "Tests: 12 passed") || strings.Contains(r.Brief, marker) {
				t.Errorf("reviewer brief:\n%s", r.Brief)
			}
		}
	}
	if !saw {
		t.Fatal("no reviewer round")
	}
}

// A spec check has no run to record tool feedback in, but its lines are no
// part of a slice's verdict or of the Owner needed text ork shows.
func TestSpecCheckIgnoresToolFeedbackLines(t *testing.T) {
	line := strings.Replace(tf1, "reviewer", "spec-check", 1)
	report := "## Slice S374\nReady\n" + line + "\n\n## Slice S375\nReady\n\n## Owner needed\n\nnone\n" + line + "\n"
	verdicts, err := ParseSpecCheck(report, []string{"S374", "S375"})
	if err != nil {
		t.Fatalf("error %v", err)
	}
	if len(verdicts) != 2 || !verdicts[0].Ready || !verdicts[1].Ready {
		t.Fatalf("verdicts %+v", verdicts)
	}
	owner, _ := section(report, ownerHeading)
	if got := SpecOwnerText(owner); got != "" {
		t.Fatalf("owner text %q", got)
	}
}

// The Owner needed text a spec check shows leaves the tool feedback out; the
// saved report keeps the line.
func TestSpecCheckOwnerTextLeavesOutToolFeedback(t *testing.T) {
	line := strings.Replace(tf1, "reviewer", "spec-check", 1)
	h := specHarness(t)
	h.runner.script = func(req Request, n int) (Result, error) {
		report := strings.Replace(specReport, "\nnone\n", "\nConfirm the rollout window with the owner.\n"+line+"\n", 1)
		return Result{Exit: ExitOK, Report: report}, nil
	}
	cfg := specConfig(h, t)
	res, err := RunSpecCheck(context.Background(), h.deps, cfg)
	if err != nil {
		t.Fatal(err)
	}
	if res.OwnerNeeded != "Confirm the rollout window with the owner." {
		t.Fatalf("owner text %q", res.OwnerNeeded)
	}
	saved, err := os.ReadFile(filepath.Join(cfg.Dir, "spec-check.md"))
	if err != nil || !strings.Contains(string(saved), line) {
		t.Fatalf("saved report %q, %v", saved, err)
	}
}

const specTFLine = "tool feedback: 1. spec-check | tool: ork | kind: friction | proposal: Name the item in the check outline | evidence: had to read the brief twice"

// specFilingCheck runs a spec check of items whose report ends with lines,
// with `slicer add` answering add. It returns the harness, the result and the
// check's directory.
func specFilingCheck(t *testing.T, add clitest.Route, items []string, report string, lines ...string) (*harness, *SpecCheckResult, string, error) {
	t.Helper()
	add.Tool, add.Args, add.Prefix = "slicer", []string{"add"}, true
	h := specHarnessRoutes(t, []clitest.Route{
		add,
		{Tool: "slicer", Args: []string{"promote"}, Prefix: true, Stdout: `{"id":"S130"}`},
		{Tool: "slicer", Args: []string{"list"}, Prefix: true, Stdout: `[]`},
	}, nil)
	h.deps.Project = registeredProjects(h.proj)
	h.runner.script = func(req Request, n int) (Result, error) {
		if req.Role != RoleSpecCheck {
			return Result{}, nil
		}
		return Result{Exit: ExitOK, Session: "sess", Report: report + strings.Join(lines, "\n") + "\n"}, nil
	}
	cfg := specConfig(h, t)
	cfg.Items = items
	res, err := RunSpecCheck(context.Background(), h.deps, cfg)
	return h, res, cfg.Dir, err
}

const (
	specOneReport = "## Slice S10\nReady\n\n## Owner needed\n\nnone\n"
	specAddNew    = `{"id":"S130","title":"x","status":"open","existing":false}`
)

// A spec check has no run record, so its tool feedback is filed and not kept
// (S389, *proposed*; adj 417): the verdicts are the ones the report gives
// without the line.
func TestSpecCheckFilesItsToolFeedback(t *testing.T) {
	_, base, _, err := specFilingCheck(t, clitest.Route{Stdout: specAddNew}, []string{"S10"}, specOneReport)
	if err != nil {
		t.Fatal(err)
	}
	h, res, dir, err := specFilingCheck(t, clitest.Route{Stdout: specAddNew}, []string{"S10"}, specOneReport, specTFLine)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(res.Verdicts, base.Verdicts) || len(res.Verdicts) != 1 || !res.Verdicts[0].Ready {
		t.Fatalf("verdicts %+v, want %+v", res.Verdicts, base.Verdicts)
	}
	key := ToolFeedbackKey("ork", "friction", "Name the item in the check outline")
	want := []string{"add", "Name the item in the check outline", "--discovered-from", "S10", "--key", key, "--render", "--json", "--lean", "--root", h.P}
	adds := h.calls("slicer", "add")
	if len(adds) != 1 || !reflect.DeepEqual(adds[0], want) {
		t.Fatalf("slicer add calls %q, want %q", adds, want)
	}
	promotes := h.calls("slicer", "promote")
	if len(promotes) != 1 || promotes[0][1] != "S130" {
		t.Fatalf("slicer promote calls %q", promotes)
	}
	outline, err := os.ReadFile(promotes[0][3])
	if err != nil {
		t.Fatal(err)
	}
	if filepath.Dir(promotes[0][3]) != dir {
		t.Errorf("the outline is written in the check's directory, not %s", promotes[0][3])
	}
	for _, want := range []string{"### Why", "spec-check", "spec check of S10", "had to read the brief twice"} {
		if !strings.Contains(string(outline), want) {
			t.Errorf("outline lacks %q:\n%s", want, outline)
		}
	}
	if strings.Contains(string(outline), "ork run") {
		t.Errorf("a spec check has no run:\n%s", outline)
	}
}

// With more than one item the entry has no item to be discovered from, and the
// outline names all of them.
func TestSpecCheckToolFeedbackOfSeveralItemsHasNoDiscoveredFrom(t *testing.T) {
	h, _, _, err := specFilingCheck(t, clitest.Route{Stdout: specAddNew}, []string{"S10", "S11"}, specReport, specTFLine)
	if err != nil {
		t.Fatal(err)
	}
	adds := h.calls("slicer", "add")
	if len(adds) != 1 || slices.Contains(adds[0], "--discovered-from") {
		t.Fatalf("slicer add calls %q", adds)
	}
	promotes := h.calls("slicer", "promote")
	if len(promotes) != 1 {
		t.Fatalf("slicer promote calls %q", promotes)
	}
	if outline, _ := os.ReadFile(promotes[0][3]); !strings.Contains(string(outline), "spec check of S10, S11") {
		t.Errorf("outline:\n%s", outline)
	}
}

// The key is the same on every check, and an item the key already names that
// has its spec is not promoted again, so a retried check files nothing new.
func TestSpecCheckToolFeedbackRepeatFilesNothingNew(t *testing.T) {
	existing := clitest.Route{Stdout: `{"id":"S130","title":"x","status":"open","existing":true,"has_slice":true}`}
	var keys []string
	for range 2 {
		h, _, _, err := specFilingCheck(t, existing, []string{"S10"}, specOneReport, specTFLine)
		if err != nil {
			t.Fatal(err)
		}
		if n := len(h.calls("slicer", "promote")); n != 0 {
			t.Errorf("promote ran %d times", n)
		}
		adds := h.calls("slicer", "add")
		if len(adds) != 1 {
			t.Fatalf("slicer add calls %q", adds)
		}
		keys = append(keys, flagValues(adds[0], "--key")...)
	}
	if len(keys) != 2 || keys[0] != keys[1] {
		t.Errorf("keys %q", keys)
	}
}

// Tool feedback is advisory: a filing that fails leaves the verdicts as they
// were and is no error of the check.
func TestSpecCheckToolFeedbackFailureKeepsTheVerdict(t *testing.T) {
	_, base, _, err := specFilingCheck(t, clitest.Route{Stdout: specAddNew}, []string{"S10"}, specOneReport)
	if err != nil {
		t.Fatal(err)
	}
	h, res, _, err := specFilingCheck(t, clitest.Route{Exit: 3, Stderr: "slicer: broken"}, []string{"S10"}, specOneReport, specTFLine)
	if err != nil {
		t.Fatalf("error %v", err)
	}
	if n := len(h.calls("slicer", "add")); n != 1 {
		t.Fatalf("slicer add ran %d times, want 1", n)
	}
	if !reflect.DeepEqual(res.Verdicts, base.Verdicts) {
		t.Fatalf("verdicts %+v, want %+v", res.Verdicts, base.Verdicts)
	}
}

// registeredProjects answers Deps.Project from a list, by name without regard
// to case, as the daemon does.
func registeredProjects(ps ...registry.Project) func(string) (registry.Project, bool) {
	return func(name string) (registry.Project, bool) {
		for _, p := range ps {
			if strings.EqualFold(p.Name, name) {
				return p, true
			}
		}
		return registry.Project{}, false
	}
}

// The key is stable (S387, proposed; adj 414 feedback.dedupe): the tool and the
// proposal are normalized, the kind is part of it.
func TestToolFeedbackKeyIsStableAndNormalized(t *testing.T) {
	key := regexp.MustCompile(`^tool-feedback-slicer-[0-9a-f]{8}$`)
	a := ToolFeedbackKey("Slicer", "friction", "Add  a --json flag")
	b := ToolFeedbackKey("slicer", "friction", "add a --json flag")
	if !key.MatchString(a) || a != b {
		t.Fatalf("keys %q and %q, want one tool-feedback-slicer-XXXXXXXX", a, b)
	}
	if c := ToolFeedbackKey("slicer", "feature", "add a --json flag"); c == a || !key.MatchString(c) {
		t.Errorf("another kind gives another key: %q vs %q", c, a)
	}
	if c := ToolFeedbackKey("slicer", "friction", "add a --yaml flag"); c == a {
		t.Errorf("another proposal gives another key: %q", c)
	}
	if c := ToolFeedbackKey("my tool", "friction", "p"); !strings.HasPrefix(c, "tool-feedback-my-tool-") {
		t.Errorf("tool `my tool` gives %q, want slug my-tool", c)
	}
	for tool, want := range map[string]string{"Some_CLI v2": "some-cli-v2", "--x--": "x", "!!!": "tool", "Ünï": "n", "go-vet": "go-vet"} {
		if got := ToolFeedbackSlug(tool); got != want {
			t.Errorf("slug of %q = %q, want %q", tool, got, want)
		}
	}
}

// The target is the registered project the tool names, else the run's own
// project with the tool in the title (adj 412 feedback.target).
func TestToolFeedbackTargetIsTheRegisteredToolElseTheRunsProject(t *testing.T) {
	ork := registry.Project{Name: "ork", Path: "/p/ork"}
	slicer := registry.Project{Name: "slicer", Path: "/p/slicer"}
	lookup := registeredProjects(ork, slicer)
	fb := func(tool string) ToolFeedback {
		return ToolFeedback{Role: "reviewer", Tool: tool, Kind: "friction", Proposal: "PROPOSAL", Evidence: "e"}
	}
	for name, tc := range map[string]struct {
		tool, project, title, from string
		lookup                     func(string) (registry.Project, bool)
	}{
		"registered tool":          {"slicer", "slicer", "PROPOSAL", "", lookup},
		"registered, other case":   {"Slicer", "slicer", "PROPOSAL", "", lookup},
		"unregistered tool":        {"some-cli", "ork", "some-cli: PROPOSAL", "S04", lookup},
		"the run's own project":    {"ork", "ork", "PROPOSAL", "S04", lookup},
		"own project, other case":  {"ORK", "ork", "PROPOSAL", "S04", lookup},
		"no registry resolves any": {"slicer", "ork", "slicer: PROPOSAL", "S04", nil},
	} {
		t.Run(name, func(t *testing.T) {
			got := ToolFeedbackTarget(ork, "S04", tc.lookup, fb(tc.tool))
			if got.Project.Name != tc.project || got.Title != tc.title || got.DiscoveredFrom != tc.from {
				t.Errorf("target %+v, want project %s, title %q, discovered-from %q", got, tc.project, tc.title, tc.from)
			}
		})
	}
}

// Harness tools go to ork (S1331, adj 1016): when the tool is a harness tool
// (Bash, Read, Edit, Write, Grep, Glob, adj, sandbox, allowlist) and ork is
// registered but not the run's own project, file in ork with `SLUG: PROPOSAL`
// and no discovered-from.
func TestToolFeedbackTargetFilesHarnessToolsInOrk(t *testing.T) {
	ork := registry.Project{Name: "ork", Path: "/p/ork"}
	slicer := registry.Project{Name: "slicer", Path: "/p/slicer"}
	sgo := registry.Project{Name: "slicer-go", Path: "/p/slicer-go"}
	lookup := registeredProjects(ork, slicer, sgo)
	fb := func(tool string) ToolFeedback {
		return ToolFeedback{Role: "reviewer", Tool: tool, Kind: "friction", Proposal: "PROPOSAL", Evidence: "e"}
	}
	for name, tc := range map[string]struct {
		ownName, tool, project, title, from string
		lookup                              func(string) (registry.Project, bool)
	}{
		"Bash to ork":      {"slicer-go", "Bash", "ork", "bash: PROPOSAL", "", lookup},
		"bash to ork":      {"slicer-go", "bash", "ork", "bash: PROPOSAL", "", lookup},
		"Read to ork":      {"slicer-go", "Read", "ork", "read: PROPOSAL", "", lookup},
		"Edit to ork":      {"slicer-go", "Edit", "ork", "edit: PROPOSAL", "", lookup},
		"Write to ork":     {"slicer-go", "Write", "ork", "write: PROPOSAL", "", lookup},
		"Grep to ork":      {"slicer-go", "Grep", "ork", "grep: PROPOSAL", "", lookup},
		"Glob to ork":      {"slicer-go", "Glob", "ork", "glob: PROPOSAL", "", lookup},
		"adj to ork":       {"slicer-go", "adj", "ork", "adj: PROPOSAL", "", lookup},
		"sandbox to ork":   {"slicer-go", "sandbox", "ork", "sandbox: PROPOSAL", "", lookup},
		"allowlist to ork": {"slicer-go", "allowlist", "ork", "allowlist: PROPOSAL", "", lookup},
	} {
		t.Run(name, func(t *testing.T) {
			own := registry.Project{Name: tc.ownName, Path: "/p/" + tc.ownName}
			got := ToolFeedbackTarget(own, "S04", tc.lookup, fb(tc.tool))
			if got.Project.Name != tc.project || got.Title != tc.title || got.DiscoveredFrom != tc.from {
				t.Errorf("target %+v, want project %s, title %q, discovered-from %q", got, tc.project, tc.title, tc.from)
			}
		})
	}
}

// Guards for the harness rule (S1331, adj 1016): a project's own tool, a
// registered tool, no lookup, ork not registered, ork as the run's project and
// a near-miss slug all keep their target.
//
// ork:passes-on-base
func TestToolFeedbackTargetKeepsOtherToolsInTheRunsProject(t *testing.T) {
	ork := registry.Project{Name: "ork", Path: "/p/ork"}
	slicer := registry.Project{Name: "slicer", Path: "/p/slicer"}
	sgo := registry.Project{Name: "slicer-go", Path: "/p/slicer-go"}
	lookup := registeredProjects(ork, slicer, sgo)
	fb := func(tool string) ToolFeedback {
		return ToolFeedback{Role: "reviewer", Tool: tool, Kind: "friction", Proposal: "PROPOSAL", Evidence: "e"}
	}
	for name, tc := range map[string]struct {
		ownName, tool, project, title, from string
		lookup                              func(string) (registry.Project, bool)
	}{
		"pytest stays sgo":      {"slicer-go", "pytest", "slicer-go", "pytest: PROPOSAL", "S04", lookup},
		"slicer registered":     {"slicer-go", "slicer", "slicer", "PROPOSAL", "", lookup},
		"Bash nil lookup":       {"slicer-go", "Bash", "slicer-go", "bash: PROPOSAL", "S04", nil},
		"Bash ork not reg":      {"slicer-go", "Bash", "slicer-go", "bash: PROPOSAL", "S04", registeredProjects(slicer, sgo)},
		"own ork Bash":          {"ork", "Bash", "ork", "bash: PROPOSAL", "S04", lookup},
		"bash-wrapper no match": {"slicer-go", "bash-wrapper", "slicer-go", "bash-wrapper: PROPOSAL", "S04", lookup},
	} {
		t.Run(name, func(t *testing.T) {
			own := registry.Project{Name: tc.ownName, Path: "/p/" + tc.ownName}
			got := ToolFeedbackTarget(own, "S04", tc.lookup, fb(tc.tool))
			if got.Project.Name != tc.project || got.Title != tc.title || got.DiscoveredFrom != tc.from {
				t.Errorf("target %+v, want project %s, title %q, discovered-from %q", got, tc.project, tc.title, tc.from)
			}
		})
	}
}

// toolFeedbackRun runs a slice to its approval card with the reviewer's
// reports lines at the end of its first report, ork and slicer registered.
func toolFeedbackRun(t *testing.T, slicerPath string, opts func(*harnessOpts), lines ...string) (*harness, *Engine) {
	t.Helper()
	h := newHarness(t, opts)
	h.deps.Project = registeredProjects(h.proj, registry.Project{Name: "slicer", Path: slicerPath})
	reviewerSays(h, cleanReview+strings.Join(lines, "\n")+"\n")
	return h, h.start()
}

const (
	tfFriction = "tool feedback: 1. reviewer | tool: slicer | kind: friction | proposal: Print the run id on start | evidence: had to run ork status"
	tfFeature  = "tool feedback: 1. reviewer | tool: slicer | kind: feature | proposal: Print the run id on start | evidence: had to run ork status"
)

// Implement step 5 (S1644, adj 1110): a failed pull before the run-end filing
// is kept on the run record as filing_warning, and the entry is filed anyway.
func TestToolFeedbackRunEndKeepsThePullWarning(t *testing.T) {
	slicerPath := filepath.Join(t.TempDir(), "slicer")
	h, e := toolFeedbackRun(t, slicerPath, func(o *harnessOpts) {
		fileRoutes("S130")(o)
		o.routes = append(o.routes,
			clitest.Route{Tool: "slicer", Args: []string{"list", "--json", "--lean", "--root", slicerPath}, Stdout: `[]`},
			clitest.Route{Tool: "git", Args: []string{"-C", slicerPath, "symbolic-ref", "--short", "HEAD"}, Stdout: "main\n"},
			clitest.Route{Tool: "git", Args: []string{"-C", slicerPath, "rev-parse", "--abbrev-ref", "--symbolic-full-name", "@{u}"}, Stdout: "origin/main\n"},
			clitest.Route{Tool: "git", Args: []string{"-C", slicerPath, "pull", "--ff-only"}, Exit: 128, Stderr: "fatal: Not possible to fast-forward, aborting.\n"},
		)
	}, tfFriction)
	rec := requireState(t, e, runrec.StateAwaitingApproval)
	if !strings.HasPrefix(rec.FilingWarning, "pull before filing: ") || strings.Contains(rec.FilingWarning, "\n") {
		t.Errorf("FilingWarning = %q", rec.FilingWarning)
	}
	if len(rec.ToolFeedback) != 1 || rec.ToolFeedback[0].Filed != "S130" {
		t.Errorf("the failed pull stopped the filing: %+v", rec.ToolFeedback)
	}
	if n := len(h.calls("git", "-C", slicerPath, "pull")); n != 1 {
		t.Errorf("pull calls = %d, want 1", n)
	}
}

func TestToolFeedbackFrictionIsFiledInTheToolsProject(t *testing.T) {
	slicerPath := filepath.Join(t.TempDir(), "slicer")
	h, e := toolFeedbackRun(t, slicerPath, func(o *harnessOpts) {
		fileRoutes("S130")(o)
		o.routes = append(o.routes, clitest.Route{Tool: "slicer", Args: []string{"list", "--json", "--lean", "--root", slicerPath}, Stdout: `[]`})
	}, tfFriction)
	rec := requireState(t, e, runrec.StateAwaitingApproval)
	adds := h.calls("slicer", "add")
	key := ToolFeedbackKey("slicer", "friction", "Print the run id on start")
	want := []string{"add", "Print the run id on start", "--key", key, "--render", "--json", "--lean", "--root", slicerPath}
	if len(adds) != 1 || !reflect.DeepEqual(adds[0], want) {
		t.Fatalf("slicer add calls %q, want %q", adds, want)
	}
	promotes := h.calls("slicer", "promote")
	if len(promotes) != 1 || len(promotes[0]) != 9 || promotes[0][1] != "S130" || promotes[0][2] != "--file" || promotes[0][8] != slicerPath {
		t.Fatalf("slicer promote calls %q", promotes)
	}
	outline, err := os.ReadFile(promotes[0][3])
	if err != nil {
		t.Fatal(err)
	}
	if filepath.Dir(promotes[0][3]) != h.store.RunDir(rec.ID) {
		t.Errorf("the outline is written in the run directory, not %s", promotes[0][3])
	}
	for _, want := range []string{"## Print the run id on start", "### Why", "reviewer", rec.ID, "ork", item, "had to run ork status"} {
		if !strings.Contains(string(outline), want) {
			t.Errorf("outline lacks %q:\n%s", want, outline)
		}
	}
	if len(rec.ToolFeedback) != 1 {
		t.Fatalf("entries %+v", rec.ToolFeedback)
	}
	if f := rec.ToolFeedback[0]; f.Key != key || f.Filed != "S130" || f.FiledAt.IsZero() || f.FileError != "" {
		t.Errorf("entry %+v", f)
	}
	var logged int
	for _, w := range rec.Writes {
		if w.Tool == "slicer" && (w.Argv[0] == "add" || w.Argv[0] == "promote") && w.Root == slicerPath {
			logged++
		}
	}
	if logged != 2 {
		t.Errorf("writes[] holds %d filing writes in the tool's project, want 2: %+v", logged, rec.Writes)
	}
}

func TestToolFeedbackUnregisteredToolIsFiledInTheRunsProject(t *testing.T) {
	line := "tool feedback: 1. reviewer | tool: some-cli | kind: deterministic-check | proposal: Check the flag order | evidence: it failed twice"
	h, e := toolFeedbackRun(t, "/projects/slicer", fileRoutes("S131"), line)
	rec := requireState(t, e, runrec.StateAwaitingApproval)
	adds := h.calls("slicer", "add")
	key := ToolFeedbackKey("some-cli", "deterministic-check", "Check the flag order")
	want := []string{"add", "some-cli: Check the flag order", "--discovered-from", item, "--key", key, "--render", "--json", "--lean", "--root", h.P}
	if len(adds) != 1 || !reflect.DeepEqual(adds[0], want) {
		t.Fatalf("slicer add calls %q, want %q", adds, want)
	}
	if n := len(h.calls("slicer", "promote")); n != 1 {
		t.Errorf("promote ran %d times", n)
	}
	if f := rec.ToolFeedback[0]; f.Filed != "S131" || f.Key != key {
		t.Errorf("entry %+v", f)
	}
}

// A feature entry is never filed as a slice by the run (S388: it is asked in
// adj, and filed only when the owner answers). Here its target has no adj, so
// the entry only says why nothing was asked.
func TestToolFeedbackFeatureIsNotFiledAsASlice(t *testing.T) {
	h, e := toolFeedbackRun(t, "/projects/slicer", fileRoutes("S130"), tfFeature)
	rec := requireState(t, e, runrec.StateAwaitingApproval)
	if n := len(h.calls("slicer", "add")) + len(h.calls("slicer", "promote")); n != 0 {
		t.Fatalf("a feature entry is not filed; %d filing calls", n)
	}
	if len(rec.ToolFeedback) != 1 {
		t.Fatalf("entries %+v", rec.ToolFeedback)
	}
	if f := rec.ToolFeedback[0]; f.Key != ToolFeedbackKey("slicer", "feature", "Print the run id on start") || f.Filed != "" || f.Asked != 0 {
		t.Errorf("entry %+v", f)
	}
	raw, err := os.ReadFile(filepath.Join(h.store.RunDir(rec.ID), "run.json"))
	var disk struct {
		ToolFeedback []struct {
			Key   string `json:"key"`
			Filed string `json:"filed"`
		} `json:"tool_feedback"`
	}
	if err != nil || json.Unmarshal(raw, &disk) != nil || len(disk.ToolFeedback) != 1 || !strings.HasPrefix(disk.ToolFeedback[0].Key, "tool-feedback-slicer-") || disk.ToolFeedback[0].Filed != "" {
		t.Errorf("run.json tool_feedback %+v (%v), want the entry with its key and no filed", disk.ToolFeedback, err)
	}
}

const tfOrkFeature = "tool feedback: 1. reviewer | tool: ork | kind: feature | proposal: Show the run id | evidence: had to run ork status"

// askedKey is the adj key of an ork feature entry: the filing key with its
// first "-" after "tool-feedback" as ".".
func askedKey(proposal string) string {
	return strings.Replace(ToolFeedbackKey("ork", "feature", proposal), "tool-feedback-", "tool-feedback.", 1)
}

// adjAskRun runs a slice of ork, which has adj, to its approval card with the
// reviewer's lines; adj check answers check, and adj ask answers 12.
func adjAskRun(t *testing.T, adj bool, check string, lines ...string) (*harness, *Engine) {
	t.Helper()
	h := newHarness(t, func(o *harnessOpts) {
		o.project = func(p *registry.Project) { p.Adj = adj }
		o.routes = append(o.routes,
			clitest.Route{Tool: "adj", Args: []string{"contract", "--json"}, Prefix: true, Stdout: `{"contract":"adj-json v1","version":1,"pinned":null}`},
			clitest.Route{Tool: "adj", Args: []string{"check"}, Prefix: true, Stdout: check},
			clitest.Route{Tool: "adj", Args: []string{"ask"}, Prefix: true, Stdout: "12\n"},
		)
	})
	h.deps.Adj = adjcli.Client{Bin: h.fake.Bin("adj")}
	reviewerSays(h, cleanReview+strings.Join(lines, "\n")+"\n")
	return h, h.start()
}

// flagValues returns every value that follows flag in args.
func flagValues(args []string, flag string) []string {
	var out []string
	for i := 0; i+1 < len(args); i++ {
		if args[i] == flag {
			out = append(out, args[i+1])
		}
	}
	return out
}

func TestToolFeedbackFeatureIsAskedInAdj(t *testing.T) {
	h, e := adjAskRun(t, true, `{}`, tfOrkFeature)
	rec := requireState(t, e, runrec.StateAwaitingApproval)
	key := askedKey("Show the run id")
	if !regexp.MustCompile(`^tool-feedback\.ork-[0-9a-f]{8}$`).MatchString(key) {
		t.Fatalf("key %q", key)
	}
	var verbs []string
	for _, c := range h.fake.CallsTo("adj") {
		if c.Args[0] != "contract" {
			verbs = append(verbs, c.Args[0])
		}
	}
	if !reflect.DeepEqual(verbs, []string{"check", "ask"}) {
		t.Fatalf("adj calls %v, want check then ask", verbs)
	}
	check, ask := h.calls("adj", "check")[0], h.calls("adj", "ask")[0]
	if check[1] != key {
		t.Errorf("adj check %q, want key %s", check, key)
	}
	if ask[1] != "Tool feedback (feature, ork): Show the run id" || !reflect.DeepEqual(flagValues(ask, "--key"), []string{key}) {
		t.Errorf("adj ask %q", ask)
	}
	wantOptions := []string{"file:ork files it as a slice in ork", "drop:not acted on"}
	if got := flagValues(ask, "--option"); !reflect.DeepEqual(got, wantOptions) {
		t.Errorf("options %q, want %q", got, wantOptions)
	}
	if got := flagValues(ask, "--recommend"); !reflect.DeepEqual(got, []string{"file"}) {
		t.Errorf("recommend %q", got)
	}
	if got := flagValues(ask, "--reasoning"); !reflect.DeepEqual(got, []string{"A role proposed it; code cannot judge its cost."}) {
		t.Errorf("reasoning %q", got)
	}
	if got := flagValues(ask, "--ref"); !reflect.DeepEqual(got, []string{item}) {
		t.Errorf("refs %q, want the run's item", got)
	}
	ctx := flagValues(ask, "--context")
	if len(ctx) != 1 || !strings.HasPrefix(ctx[0], "Proposal: Show the run id\n") {
		t.Fatalf("context %q", ctx)
	}
	for _, want := range []string{"reviewer", rec.ID, "ork", item, "had to run ork status"} {
		if !strings.Contains(ctx[0], want) {
			t.Errorf("context lacks %q:\n%s", want, ctx[0])
		}
	}
	if n := len(h.calls("slicer", "add")) + len(h.calls("slicer", "promote")); n != 0 {
		t.Errorf("a feature entry is asked, not filed: %d filing calls", n)
	}
	if len(rec.ToolFeedback) != 1 {
		t.Fatalf("entries %+v", rec.ToolFeedback)
	}
	if f := rec.ToolFeedback[0]; f.Asked != 12 || f.Filed != "" || f.FileError != "" || f.Key != ToolFeedbackKey("ork", "feature", "Show the run id") {
		t.Errorf("entry %+v, want asked 12 and the filing key", f)
	}
}

func TestToolFeedbackAskedTwiceIsNotReasked(t *testing.T) {
	key := askedKey("Show the run id")
	h, e := adjAskRun(t, true, `{"open":[{"id":12,"key":"`+key+`"}]}`, tfOrkFeature)
	rec := requireState(t, e, runrec.StateAwaitingApproval)
	if n := len(h.calls("adj", "ask")); n != 0 {
		t.Fatalf("adj ask ran %d times for a key that is open", n)
	}
	if len(rec.ToolFeedback) != 1 {
		t.Fatalf("entries %+v", rec.ToolFeedback)
	}
	if f := rec.ToolFeedback[0]; f.Asked != 0 || !strings.Contains(f.FileError, "#12") {
		t.Errorf("entry %+v, want file_error naming #12", f)
	}
}

func TestToolFeedbackAskSkipsAProjectWithoutAdj(t *testing.T) {
	h, e := adjAskRun(t, false, `{}`, tfOrkFeature)
	rec := requireState(t, e, runrec.StateAwaitingApproval)
	if calls := h.fake.CallsTo("adj"); len(calls) != 0 {
		t.Fatalf("adj was called in a project without adj: %q", calls)
	}
	if f := rec.ToolFeedback[0]; f.Asked != 0 || !strings.Contains(f.FileError, "adj") {
		t.Errorf("entry %+v, want a file_error that says the project has no adj", f)
	}
}

// A filing that fails is advisory: the entry says why, and the run goes on as
// it does without the line.
func TestToolFeedbackFilingFailureDoesNotStopTheRun(t *testing.T) {
	failing := func(o *harnessOpts) {
		o.routes = append(o.routes, clitest.Route{Tool: "slicer", Args: []string{"add"}, Prefix: true, Exit: 3, Stderr: "slicer: broken"})
	}
	plainH := newHarness(t)
	reviewerSays(plainH, cleanReview)
	plain := requireState(t, plainH.start(), runrec.StateAwaitingApproval)

	h, e := toolFeedbackRun(t, "/projects/slicer", failing, tfFriction)
	rec := requireState(t, e, runrec.StateAwaitingApproval)
	if rec.Pending != nil || rec.Round != plain.Round || !reflect.DeepEqual(h.runner.roles(), plainH.runner.roles()) {
		t.Errorf("the run differs: pending %+v, round %d (plain %d), roles %v (plain %v)", rec.Pending, rec.Round, plain.Round, h.runner.roles(), plainH.runner.roles())
	}
	if len(rec.ToolFeedback) != 1 {
		t.Fatalf("entries %+v", rec.ToolFeedback)
	}
	if f := rec.ToolFeedback[0]; f.FileError == "" || !strings.Contains(f.FileError, "slicer add") || f.Filed != "" || f.Key == "" {
		t.Errorf("entry %+v", f)
	}
	if n := len(h.calls("slicer", "promote")); n != 0 {
		t.Errorf("promote ran after a failed add")
	}
}

// The same proposal in a second run carries the same key; slicer returns the
// item it filed before, already specified, so nothing is promoted again.
//
// ork:passes-on-base
// The exact-key repeat keeps its path (adj 414), so it stays green on the base.
func TestToolFeedbackRepeatAcrossRunsReturnsTheSameItem(t *testing.T) {
	const slicerPath = "/projects/slicer"
	h1, e1 := toolFeedbackRun(t, slicerPath, fileRoutes("S130"), tfFriction)
	requireState(t, e1, runrec.StateAwaitingApproval)
	key := ToolFeedbackKey("slicer", "friction", "Print the run id on start")
	again := func(o *harnessOpts) {
		o.routes = append(o.routes,
			clitest.Route{Tool: "slicer", Args: []string{"list", "--all"}, Prefix: true, Stdout: `[{"id":"S130","title":"Print the run id on start","status":"open","fields":{"key":"` + key + `"}}]`},
			clitest.Route{Tool: "slicer", Args: []string{"add"}, Prefix: true, Stdout: `{"id":"S130","existing":true,"has_slice":true}`},
			clitest.Route{Tool: "slicer", Args: []string{"promote"}, Prefix: true, Stdout: `{"id":"S130"}`},
			clitest.Route{Tool: "slicer", Args: []string{"list", "--json", "--lean", "--root", slicerPath}, Stdout: `[{"id":"S419","title":"Print the run id on start","status":"open"}]`},
			clitest.Route{Tool: "slicer", Args: []string{"note", "S130"}, Prefix: true, Stdout: `{}`},
		)
	}
	h2, e2 := toolFeedbackRun(t, slicerPath, again, tfFriction)
	rec := requireState(t, e2, runrec.StateAwaitingApproval)
	first, second := h1.calls("slicer", "add"), h2.calls("slicer", "add")
	if len(first) != 1 || len(second) != 1 || !reflect.DeepEqual(first[0], second[0]) {
		t.Fatalf("the runs send different filings:\n %q\n %q", first, second)
	}
	if n := len(h2.calls("slicer", "promote")); n != 0 {
		t.Errorf("promote ran %d times for an item that has its spec", n)
	}
	for _, call := range h2.calls("slicer", "list") {
		if !slices.Contains(call, "--all") {
			t.Errorf("exact-key repeat listed near duplicates: %q", call)
		}
	}
	if calls := h2.calls("slicer", "note"); len(calls) != 0 {
		t.Errorf("exact-key repeat added a duplicate note: %q", calls)
	}
	if f := rec.ToolFeedback[0]; f.Filed != "S130" {
		t.Errorf("entry %+v", f)
	}
}

// A line a role repeats in one run is kept and filed once.
func TestToolFeedbackRepeatInOneRunIsFiledOnce(t *testing.T) {
	h := newHarness(t, fileRoutes("S130"))
	h.deps.Project = registeredProjects(h.proj, registry.Project{Name: "slicer", Path: "/projects/slicer"})
	h.runner.script = func(req Request, n int) (Result, error) {
		switch req.Role {
		case RoleImplementer:
			return Result{Exit: ExitOK, Session: "sess-impl", Report: implReport + strings.Replace(tfFriction, "reviewer", "implementer", 1) + "\n"}, nil
		case RoleReviewer:
			return Result{Exit: ExitOK, Session: "sess-reviewer", Report: cleanReview + tfFriction + "\n"}, nil
		}
		return Result{}, nil
	}
	rec := requireState(t, h.start(), runrec.StateAwaitingApproval)
	if len(rec.ToolFeedback) != 1 || rec.ToolFeedback[0].Role != "implementer" {
		t.Errorf("entries %+v", rec.ToolFeedback)
	}
	if n := len(h.calls("slicer", "add")); n != 1 {
		t.Errorf("slicer add ran %d times", n)
	}
}

// repeatFake installs the fakes of a direct filing. The project's `slicer list
// --all` answers listAll, `slicer add` files S130, and `slicer note` fails when
// noteFails is set. The returned Deps use the fakes.
func repeatFake(t *testing.T, listAll string, noteFails bool) (*clitest.Fake, Deps) {
	t.Helper()
	parallel(t)
	note := clitest.Route{Tool: "slicer", Args: []string{"note"}, Prefix: true, Stdout: `{}`}
	if noteFails {
		note = clitest.Route{Tool: "slicer", Args: []string{"note"}, Prefix: true, Exit: 3, Stderr: "slicer: broken"}
	}
	f := clitest.InstallParallel(t,
		clitest.Route{Tool: "slicer", Args: []string{"list", "--all"}, Prefix: true, Stdout: listAll},
		clitest.Route{Tool: "slicer", Args: []string{"add"}, Prefix: true, Stdout: `{"id":"S130","title":"x","status":"open","existing":false}`},
		clitest.Route{Tool: "slicer", Args: []string{"promote"}, Prefix: true, Stdout: `{"id":"S130"}`},
		note,
		clitest.Route{Tool: "adj", Args: []string{"check"}, Prefix: true, Stdout: `{}`},
		clitest.Route{Tool: "adj", Args: []string{"ask"}, Prefix: true, Stdout: "12\n"},
	)
	return f, Deps{Slicer: slicercli.Client{Bin: f.Bin("slicer")}, Adj: adjcli.Client{Bin: f.Bin("adj")}, GitBin: f.Bin("git")}
}

// verbCalls returns the arguments of the slicer calls whose verb is verb.
func verbCalls(f *clitest.Fake, verb string) [][]string {
	var out [][]string
	for _, c := range f.CallsTo("slicer") {
		if c.Args[0] == verb {
			out = append(out, c.Args)
		}
	}
	return out
}

// A reworded repeat of an open tool feedback slice of the same tool is noted on
// that slice, and nothing is filed (adj 1159, feedback.dedupe-similar).
func TestToolFeedbackRewordedRepeatIsNotedNotFiled(t *testing.T) {
	const root = "/projects/ork"
	own := registry.Project{Name: "ork", Path: root}
	earlier := ToolFeedbackKey("p", "friction", "An earlier wording of the problem")
	listAll := `[{"id":"S419","title":"p: alpha beta gamma delta","status":"open","fields":{"key":"` + earlier + `"}}]`
	f, d := repeatFake(t, listAll, false)
	entry := ToolFeedback{Role: "reviewer", Tool: "p", Kind: "friction", Proposal: "alpha beta gamma", Evidence: "seen twice"}
	w := runrec.Writer{Now: d.now, Sleep: d.Sleep, Backoff: d.Backoff}
	got := FileToolFeedback(context.Background(), d, w, t.TempDir(), own, "S04", ToolFeedbackSource{RunID: "run-7"}, []ToolFeedback{entry})
	if n := len(verbCalls(f, "add")) + len(verbCalls(f, "promote")); n != 0 {
		t.Errorf("a repeat filed: %d add or promote calls", n)
	}
	want := []string{"note", "S419", "--text=repeat tool feedback (friction) from reviewer in ork run run-7, project ork, item S04: alpha beta gamma. Evidence: seen twice", "--render", "--json", "--root", root}
	if notes := verbCalls(f, "note"); !reflect.DeepEqual(notes, [][]string{want}) {
		t.Errorf("notes %q, want %q", notes, want)
	}
	if res := got[0]; res.Filed != "S419" || !res.Existing || res.Near != nil || res.Covered != nil || res.Err != nil || res.Asked != 0 {
		t.Errorf("result %+v, want S419 existing with no near or covered titles", res)
	}
}

// The match is the same tool, an open slice, a key of that tool and a title
// word overlap of one half or more (adj 1224, feedback.match-bar).
func TestToolFeedbackMatchNeedsSameToolOpenSliceAndHalfOverlap(t *testing.T) {
	own := registry.Project{Name: "ork", Path: "/projects/ork"}
	const proposal = "alpha beta gamma"
	pKey := ToolFeedbackKey("p", "friction", "An earlier wording of the problem")
	item := func(id, title, status, key string) slicercli.Item {
		return slicercli.Item{ID: id, Title: title, Status: status, Fields: slicercli.Fields{Key: key}}
	}
	for name, tc := range map[string]struct {
		tool  string
		items []slicercli.Item
		noted string // the slice the match note goes on; "" when the entry is filed
	}{
		"half the words in common":       {"p", []slicercli.Item{item("S419", "p: alpha beta delta", "open", pKey)}, "S419"},
		"the first of two in list order": {"p", []slicercli.Item{item("S419", "p: alpha beta delta", "open", pKey), item("S420", "p: alpha beta epsilon", "open", pKey)}, "S419"},
		"below half":                     {"p", []slicercli.Item{item("S419", "p: alpha delta epsilon", "open", pKey)}, ""},
		"no key":                         {"p", []slicercli.Item{item("S419", "p: alpha beta delta", "open", "")}, ""},
		"key of another tool":            {"p", []slicercli.Item{item("S419", "p: alpha beta delta", "open", ToolFeedbackKey("q", "friction", "x"))}, ""},
		"key tail is not a hash":         {"p", []slicercli.Item{item("S419", "p: alpha beta delta", "open", "tool-feedback-p-x-abcdef")}, ""},
		"slicer against a slicer-go key": {"slicer", []slicercli.Item{item("S419", "slicer: alpha beta delta", "open", ToolFeedbackKey("slicer-go", "friction", "x"))}, ""},
		"done":                           {"p", []slicercli.Item{item("S419", "p: alpha beta delta", "done", pKey)}, ""},
		"retired":                        {"p", []slicercli.Item{item("S419", "p: alpha beta delta", "retired", pKey)}, ""},
		"exact key on a done slice":      {"p", []slicercli.Item{item("S419", "p: alpha beta delta", "open", pKey), item("S420", "p: alpha beta gamma", "done", ToolFeedbackKey("p", "friction", proposal))}, ""},
	} {
		t.Run(name, func(t *testing.T) {
			listAll, err := json.Marshal(tc.items)
			if err != nil {
				t.Fatal(err)
			}
			f, d := repeatFake(t, string(listAll), false)
			entry := ToolFeedback{Role: "reviewer", Tool: tc.tool, Kind: "friction", Proposal: proposal, Evidence: "seen twice"}
			w := runrec.Writer{Now: d.now, Sleep: d.Sleep, Backoff: d.Backoff}
			FileToolFeedback(context.Background(), d, w, t.TempDir(), own, "S04", ToolFeedbackSource{RunID: "run-7"}, []ToolFeedback{entry})
			adds, notes := verbCalls(f, "add"), verbCalls(f, "note")
			if tc.noted == "" {
				if len(adds) != 1 || len(notes) != 0 {
					t.Errorf("add calls %q, note calls %q: want the entry filed and no note", adds, notes)
				}
				return
			}
			if len(adds) != 0 || len(notes) != 1 || notes[0][1] != tc.noted {
				t.Errorf("add calls %q, note calls %q: want a note on %s and no add", adds, notes, tc.noted)
			}
		})
	}
}

// A feature entry that matches an open tool feedback slice gets the note and no
// adj question (adj 1225, feedback.match-feature), in a project with adj or not.
func TestToolFeedbackMatchingFeatureEntryIsNotedNotAsked(t *testing.T) {
	pKey := ToolFeedbackKey("p", "friction", "An earlier wording of the problem")
	listAll := `[{"id":"S419","title":"p: alpha beta delta","status":"open","fields":{"key":"` + pKey + `"}}]`
	entry := ToolFeedback{Role: "reviewer", Tool: "p", Kind: ToolFeedbackAskKind, Proposal: "alpha beta gamma", Evidence: "seen twice"}
	for name, adj := range map[string]bool{"with adj": true, "without adj": false} {
		t.Run(name, func(t *testing.T) {
			own := registry.Project{Name: "ork", Path: "/projects/ork", Adj: adj}
			f, d := repeatFake(t, listAll, false)
			w := runrec.Writer{Now: d.now, Sleep: d.Sleep, Backoff: d.Backoff}
			got := FileToolFeedback(context.Background(), d, w, t.TempDir(), own, "S04", ToolFeedbackSource{RunID: "run-7"}, []ToolFeedback{entry})
			if calls := f.CallsTo("adj"); len(calls) != 0 {
				t.Errorf("adj ran: %q", calls)
			}
			if notes := verbCalls(f, "note"); len(notes) != 1 || notes[0][1] != "S419" {
				t.Errorf("note calls %q, want one on S419", notes)
			}
			if res := got[0]; res.Filed != "S419" || !res.Existing || res.Asked != 0 || res.Err != nil {
				t.Errorf("result %+v, want S419 existing with nothing asked", res)
			}
		})
	}
}

// When the note on the matched slice fails, the entry says so, and no slice is
// added and no question is asked.
func TestToolFeedbackMatchNoteFailureFilesNothing(t *testing.T) {
	pKey := ToolFeedbackKey("p", "friction", "An earlier wording of the problem")
	listAll := `[{"id":"S419","title":"p: alpha beta delta","status":"open","fields":{"key":"` + pKey + `"}}]`
	own := registry.Project{Name: "ork", Path: "/projects/ork", Adj: true}
	f, d := repeatFake(t, listAll, true)
	entry := ToolFeedback{Role: "reviewer", Tool: "p", Kind: ToolFeedbackAskKind, Proposal: "alpha beta gamma", Evidence: "seen twice"}
	w := runrec.Writer{Now: d.now, Sleep: d.Sleep, Backoff: d.Backoff}
	got := FileToolFeedback(context.Background(), d, w, t.TempDir(), own, "S04", ToolFeedbackSource{RunID: "run-7"}, []ToolFeedback{entry})
	if res := got[0]; res.Err == nil || !strings.Contains(res.Err.Error(), "slicer note") || res.Filed != "" {
		t.Errorf("result %+v, want an error that names slicer note and nothing filed", res)
	}
	if n := len(verbCalls(f, "add")) + len(verbCalls(f, "promote")); n != 0 {
		t.Errorf("%d filing calls ran after the note failed", n)
	}
	if calls := f.CallsTo("adj"); len(calls) != 0 {
		t.Errorf("adj ran after the note failed: %q", calls)
	}
}

// A feature entry pulls its target before it is asked about, as a filing does
// (S1644, adj 1110), so the question sees the slices another clone filed.
func TestToolFeedbackFeatureEntryPullsBeforeAsking(t *testing.T) {
	parallel(t)
	root := filepath.Join(t.TempDir(), "ork")
	f := clitest.InstallParallel(t,
		clitest.Route{Tool: "git", Args: []string{"-C", root, "symbolic-ref", "--short", "HEAD"}, Stdout: "main\n"},
		clitest.Route{Tool: "git", Args: []string{"-C", root, "rev-parse", "--abbrev-ref", "--symbolic-full-name", "@{u}"}, Stdout: "origin/main\n"},
		clitest.Route{Tool: "git", Args: []string{"-C", root, "pull", "--ff-only"}},
		clitest.Route{Tool: "slicer", Args: []string{"list", "--all"}, Prefix: true, Stdout: `[]`},
		clitest.Route{Tool: "adj", Args: []string{"check"}, Prefix: true, Stdout: `{}`},
		clitest.Route{Tool: "adj", Args: []string{"ask"}, Prefix: true, Stdout: "12\n"},
	)
	d := Deps{Slicer: slicercli.Client{Bin: f.Bin("slicer")}, Adj: adjcli.Client{Bin: f.Bin("adj")}, GitBin: f.Bin("git")}
	own := registry.Project{Name: "ork", Path: root, Adj: true}
	entry := ToolFeedback{Role: "reviewer", Tool: "ork", Kind: ToolFeedbackAskKind, Proposal: "Show the run id", Evidence: "seen"}
	w := runrec.Writer{Now: d.now, Sleep: d.Sleep, Backoff: d.Backoff}
	got := FileToolFeedback(context.Background(), d, w, t.TempDir(), own, "S04", ToolFeedbackSource{RunID: "run-7"}, []ToolFeedback{entry})
	pulls := 0
	for _, c := range f.CallsTo("git") {
		if slices.Contains(c.Args, "pull") {
			pulls++
		}
	}
	if pulls != 1 {
		t.Errorf("pulls = %d, want 1 before the question", pulls)
	}
	if got[0].Asked != 12 || got[0].Warning != "" || got[0].Err != nil {
		t.Errorf("result %+v, want the question asked with no warning", got[0])
	}
}

// ValidateToolFeedback refuses what the report line's shape refuses, and names
// the field (S723, *proposed*; adj 768).
func TestValidateToolFeedbackRefusesBadEntries(t *testing.T) {
	good := ToolFeedback{Role: "owner", Tool: "slicer", Kind: "friction", Proposal: "Print the id", Evidence: "ran a | b twice"}
	if err := ValidateToolFeedback(good); err != nil {
		t.Fatalf("valid entry refused: %v", err)
	}
	for _, kind := range []string{"friction", "feature", "deterministic-check"} {
		f := good
		f.Kind = kind
		if err := ValidateToolFeedback(f); err != nil {
			t.Errorf("kind %s refused: %v", kind, err)
		}
	}
	for name, tc := range map[string]struct {
		edit  func(*ToolFeedback)
		field string
	}{
		"blank tool":          {func(f *ToolFeedback) { f.Tool = "  " }, "tool"},
		"blank proposal":      {func(f *ToolFeedback) { f.Proposal = "" }, "proposal"},
		"blank evidence":      {func(f *ToolFeedback) { f.Evidence = " \t" }, "evidence"},
		"pipe in tool":        {func(f *ToolFeedback) { f.Tool = "a|b" }, "tool"},
		"pipe in proposal":    {func(f *ToolFeedback) { f.Proposal = "a | b" }, "proposal"},
		"newline in tool":     {func(f *ToolFeedback) { f.Tool = "a\nb" }, "tool"},
		"newline in proposal": {func(f *ToolFeedback) { f.Proposal = "a\nb" }, "proposal"},
		"newline in evidence": {func(f *ToolFeedback) { f.Evidence = "a\nb" }, "evidence"},
		"newline in kind":     {func(f *ToolFeedback) { f.Kind = "friction\n" }, "kind"},
		"bug kind":            {func(f *ToolFeedback) { f.Kind = "bug" }, "kind"},
		"blank kind":          {func(f *ToolFeedback) { f.Kind = "" }, "kind"},
		"unknown kind":        {func(f *ToolFeedback) { f.Kind = "wish" }, "kind"},
	} {
		t.Run(name, func(t *testing.T) {
			f := good
			tc.edit(&f)
			err := ValidateToolFeedback(f)
			if err == nil {
				t.Fatalf("entry %+v accepted", f)
			}
			if !strings.Contains(err.Error(), tc.field) {
				t.Errorf("error %q does not name %q", err, tc.field)
			}
		})
	}
}

// A source with no run and no spec check is a session outside a run (S723,
// *proposed*); the run and spec-check texts do not change.
func TestToolFeedbackSourceWithoutARunOrSpecCheckNamesNoRun(t *testing.T) {
	for name, tc := range map[string]struct {
		src        ToolFeedbackSource
		where, ctx string
	}{
		"no run":     {ToolFeedbackSource{}, "a session outside a run", "Source: outside a run"},
		"a run":      {ToolFeedbackSource{RunID: "run-7"}, "ork run run-7", "Run: run-7"},
		"spec check": {ToolFeedbackSource{SpecItems: []string{"S1", "S2"}}, "spec check of S1, S2", "Spec check: S1, S2"},
	} {
		t.Run(name, func(t *testing.T) {
			if got := tc.src.where(); got != tc.where {
				t.Errorf("where() = %q, want %q", got, tc.where)
			}
			if got := tc.src.contextLine(); got != tc.ctx {
				t.Errorf("contextLine() = %q, want %q", got, tc.ctx)
			}
		})
	}
	own := registry.Project{Name: "ork", Path: "/p/ork"}
	f := ToolFeedback{Role: "owner", Tool: "ork", Kind: "friction", Proposal: "P", Evidence: "E"}
	t1 := FeedbackTarget{Project: own, Title: "P"}
	if got := toolFeedbackWhy(t1, f, own, "", ToolFeedbackSource{}); !strings.Contains(got, "project ork, no item:") || strings.Contains(got, "item no item") {
		t.Errorf("an outline outside a run does not say no item:\n%s", got)
	}
	if got := toolFeedbackWhy(t1, f, own, "", ToolFeedbackSource{RunID: "run-7"}); !strings.Contains(got, "item :") {
		t.Errorf("a run's outline changed:\n%s", got)
	}
}

func TestToolFeedbackWhyFiledByAPerson(t *testing.T) {
	own := registry.Project{Name: "ork"}
	f := ToolFeedback{Role: "Jon Robbins", Tool: "ork", Kind: "friction", Proposal: "P", Evidence: "E"}
	for _, tc := range []struct {
		name, item, role, sentence string
		src                        ToolFeedbackSource
	}{
		{"outside", "", "Jon Robbins", "Jon Robbins filed this with ork feedback as tool feedback (friction) on ork in a session outside a run, project ork, no item:", ToolFeedbackSource{By: "Jon Robbins"}},
		{"run", "S5", "Jon Robbins", "Jon Robbins filed this with ork feedback as tool feedback (friction) on ork in ork run run-7, project ork, item S5:", ToolFeedbackSource{By: "Jon Robbins", RunID: "run-7"}},
		{"role", "S5", "reviewer", "The reviewer reported this as tool feedback (friction) on ork in ork run run-7, project ork, item S5:", ToolFeedbackSource{RunID: "run-7"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f.Role = tc.role
			got := toolFeedbackWhy(FeedbackTarget{Title: "Title"}, f, own, tc.item, tc.src)
			want := "## Title\n\n### Why\n\n" + tc.sentence + "\n\nP\n\nEvidence: E\n"
			if got != want {
				t.Errorf("Why = %q, want %q", got, want)
			}
		})
	}
}

func TestToolFeedbackAskSpecFiledByAPerson(t *testing.T) {
	own := registry.Project{Name: "ork"}
	f := ToolFeedback{Role: "reviewer", Tool: "ork", Kind: "feature", Proposal: "P", Evidence: "E"}
	for _, tc := range []struct {
		name, by, log, who, reasoning string
	}{
		{"person", "Jon Robbins", "", "Filed by: Jon Robbins", "Filed with ork feedback by Jon Robbins; code cannot judge its cost."},
		{"role", "", "", "Role: reviewer", "A role proposed it; code cannot judge its cost."},
		{"log", "Jon Robbins", "slicer feedback log", "Filed by: Jon Robbins", "Taken from the slicer feedback log; code cannot judge its cost."},
	} {
		t.Run(tc.name, func(t *testing.T) {
			src := ToolFeedbackSource{By: tc.by, Log: tc.log}
			if tc.name == "role" {
				src.RunID = "run-7"
			}
			got := toolFeedbackAskSpec(FeedbackTarget{Project: own}, f, own, "S5", src, "key")
			if got.Reasoning != tc.reasoning {
				t.Errorf("Reasoning = %q, want %q", got.Reasoning, tc.reasoning)
			}
			want := "Proposal: P\n" + tc.who + "\n" + src.contextLine() + "\nProject: ork\nItem: S5\nEvidence: E"
			if got.Context != want {
				t.Errorf("Context = %q, want %q", got.Context, want)
			}
		})
	}
}

// The proposal of a feedback log entry is the first non-empty line of its text
// and the evidence is the rest (S726, *proposed*; adj 780).
func TestFeedbackLogProposalIsTheFirstLine(t *testing.T) {
	for name, tc := range map[string]struct{ text, proposal, evidence string }{
		"one line":        {"Print the run id", "Print the run id", ""},
		"two lines":       {"  Print the run id  \nhad to run ork status", "Print the run id", "had to run ork status"},
		"leading blanks":  {"\n \t\nPrint the run id\nline two\n\nline four\n", "Print the run id", "line two\n\nline four"},
		"only blank text": {" \n\t\n", "", ""},
	} {
		t.Run(name, func(t *testing.T) {
			proposal, evidence := FeedbackLogProposal(tc.text)
			if proposal != tc.proposal || evidence != tc.evidence {
				t.Errorf("FeedbackLogProposal(%q) = %q, %q; want %q, %q", tc.text, proposal, evidence, tc.proposal, tc.evidence)
			}
		})
	}
}

// Kind bug is a friction entry in the key, so a bug and a friction entry of
// the same first line are one filing (S726, *proposed*).
func TestFeedbackLogKeyMapsBugToFriction(t *testing.T) {
	entry := func(kind, text string) slicercli.FeedbackEntry {
		return slicercli.FeedbackEntry{At: "2026-11-30T01:00:00Z", Kind: kind, Text: text}
	}
	bug, ok := FeedbackLogKey(entry("bug", "Same line\nwith more"))
	if !ok {
		t.Fatal("kind bug is not accepted")
	}
	friction, ok := FeedbackLogKey(entry("friction", "Same line"))
	if !ok || bug != friction {
		t.Errorf("bug key %q, friction key %q, want one key", bug, friction)
	}
	if want := ToolFeedbackKey("slicer", "friction", "Same line"); bug != want {
		t.Errorf("bug key %q, want %q", bug, want)
	}
	feature, ok := FeedbackLogKey(entry("feature", "Same line"))
	if !ok || feature != ToolFeedbackKey("slicer", "feature", "Same line") || feature == friction {
		t.Errorf("feature key %q (ok %v), want its own kind in the key", feature, ok)
	}
	check, ok := FeedbackLogKey(entry("deterministic-check", "Same line"))
	if !ok || check != ToolFeedbackKey("slicer", "deterministic-check", "Same line") {
		t.Errorf("deterministic-check key %q (ok %v)", check, ok)
	}
	for name, e := range map[string]slicercli.FeedbackEntry{
		"unknown kind": entry("praise", "Same line"),
		"no kind":      entry("", "Same line"),
		"blank text":   entry("friction", " \n "),
	} {
		if key, ok := FeedbackLogKey(e); ok || key != "" {
			t.Errorf("%s: key %q, ok %v; want not ok", name, key, ok)
		}
	}
}

// feedbackLogRig is a harness whose adj answers list with list, check with
// nothing found, and ask with record 12, and the project slicer. Routes in
// first are answered before these.
func feedbackLogRig(t *testing.T, adj bool, list clitest.Route, first ...clitest.Route) (*harness, registry.Project) {
	t.Helper()
	h := newHarness(t, func(o *harnessOpts) {
		o.routes = append(append(o.routes, first...),
			list,
			clitest.Route{Tool: "adj", Args: []string{"contract", "--json"}, Prefix: true, Stdout: `{"contract":"adj-json v1","version":1,"pinned":null}`},
			clitest.Route{Tool: "adj", Args: []string{"check"}, Prefix: true, Stdout: `{}`},
			clitest.Route{Tool: "adj", Args: []string{"ask"}, Prefix: true, Stdout: "12\n"},
		)
	})
	h.deps.Adj = adjcli.Client{Bin: h.fake.Bin("adj")}
	return h, registry.Project{Name: "slicer", Path: filepath.Join(filepath.Dir(h.P), "slicer"), Adj: adj}
}

// adjList is the route of `adj list --json --root ROOT` that holds records.
func adjList(t *testing.T, records ...adjcli.Record) clitest.Route {
	t.Helper()
	raw, err := json.Marshal(struct {
		Records []adjcli.Record `json:"records"`
	}{records})
	if err != nil {
		t.Fatal(err)
	}
	return clitest.Route{Tool: "adj", Args: []string{"list", "--json"}, Prefix: true, Stdout: string(raw)}
}

func logEntry(kind, text string) slicercli.FeedbackEntry {
	return slicercli.FeedbackEntry{At: "2026-11-30T01:00:00Z", Kind: kind, Text: text}
}

func TestAskFeedbackLogAsksAnEntryWhoseKeyIsNotHeld(t *testing.T) {
	h, p := feedbackLogRig(t, true, adjList(t))
	entry := slicercli.FeedbackEntry{At: "2026-11-30T01:00:00Z", Kind: "friction", Text: "Print the run id\nhad to run ork status", Item: "S10"}
	results, err := AskFeedbackLog(context.Background(), h.deps, p, []slicercli.FeedbackEntry{entry})
	if err != nil {
		t.Fatal(err)
	}
	filing := ToolFeedbackKey("slicer", "friction", "Print the run id")
	if len(results) != 1 || results[0].Key != filing || results[0].Asked != 12 || results[0].Err != nil {
		t.Fatalf("results %+v, want one asked as 12 with key %s", results, filing)
	}
	asks := h.calls("adj", "ask")
	if len(asks) != 1 {
		t.Fatalf("adj ask ran %d times, want 1: %q", len(asks), asks)
	}
	ask := asks[0]
	if !slices.Contains(ask, p.Path) || !reflect.DeepEqual(flagValues(ask, "--root"), []string{p.Path}) {
		t.Errorf("adj ask %q, want --root %s (the slicer project)", ask, p.Path)
	}
	if ask[1] != "Tool feedback (friction, slicer): Print the run id" {
		t.Errorf("title %q", ask[1])
	}
	if got := flagValues(ask, "--key"); !reflect.DeepEqual(got, []string{ToolFeedbackAskKey(filing)}) || !regexp.MustCompile(`^tool-feedback\.slicer-[0-9a-f]{8}$`).MatchString(got[0]) {
		t.Errorf("key %q, want the ask key of %s", got, filing)
	}
	if got := flagValues(ask, "--option"); !reflect.DeepEqual(got, []string{"file:ork files it as a slice in slicer", "drop:not acted on"}) {
		t.Errorf("options %q", got)
	}
	if got := flagValues(ask, "--recommend"); !reflect.DeepEqual(got, []string{"file"}) {
		t.Errorf("recommend %q", got)
	}
	if got := flagValues(ask, "--reasoning"); !reflect.DeepEqual(got, []string{"Taken from the slicer feedback log; code cannot judge its cost."}) {
		t.Errorf("reasoning %q", got)
	}
	if got := flagValues(ask, "--ref"); len(got) != 0 {
		t.Errorf("refs %q, want none: slicer does not look the item up", got)
	}
	ctx := flagValues(ask, "--context")
	if len(ctx) != 1 || !strings.HasPrefix(ctx[0], "Proposal: Print the run id\n") {
		t.Fatalf("context %q", ctx)
	}
	for _, want := range []string{"slicer feedback log", "2026-11-30T01:00:00Z", "S10", "had to run ork status"} {
		if !strings.Contains(ctx[0], want) {
			t.Errorf("context lacks %q:\n%s", want, ctx[0])
		}
	}
	if n := len(h.calls("slicer", "add")) + len(h.calls("slicer", "promote")); n != 0 {
		t.Errorf("an entry is asked, not filed: %d filing calls", n)
	}
}

// An entry whose ask key adj holds is triaged, whatever the record's state
// (adj 778 feedback.triage-state): a drop is never asked again.
func TestAskFeedbackLogSkipsAnEntryWhoseKeyAdjHolds(t *testing.T) {
	entry := logEntry("friction", "Print the run id")
	key, _ := FeedbackLogKey(entry)
	askKey := ToolFeedbackAskKey(key)
	for name, rec := range map[string]adjcli.Record{
		"open":         {ID: 5, Key: askKey, Status: "open"},
		"decided file": {ID: 5, Key: askKey, Status: "decided", Decision: "file"},
		"decided drop": {ID: 5, Key: askKey, Status: "decided", Decision: "drop"},
		"closed":       {ID: 5, Key: askKey, Status: "closed"},
	} {
		t.Run(name, func(t *testing.T) {
			h, p := feedbackLogRig(t, true, adjList(t, rec, adjcli.Record{ID: 6, Key: "feedback.when", Status: "open"}))
			results, err := AskFeedbackLog(context.Background(), h.deps, p, []slicercli.FeedbackEntry{entry})
			if err != nil {
				t.Fatal(err)
			}
			if asks := h.calls("adj", "ask"); len(asks) != 0 {
				t.Fatalf("adj ask ran for a held key: %q", asks)
			}
			if len(results) != 1 || results[0].Asked != 0 || results[0].Err != nil || !results[0].Existing {
				t.Errorf("results %+v, want one that is not asked, has no error and names an existing record", results)
			}
		})
	}
	// Another record's key does not hold this entry.
	h, p := feedbackLogRig(t, true, adjList(t, adjcli.Record{ID: 6, Key: ToolFeedbackAskKey(ToolFeedbackKey("slicer", "feature", "Print the run id")), Status: "open"}))
	if _, err := AskFeedbackLog(context.Background(), h.deps, p, []slicercli.FeedbackEntry{entry}); err != nil {
		t.Fatal(err)
	}
	if asks := h.calls("adj", "ask"); len(asks) != 1 {
		t.Errorf("a record of another kind holds nothing: %d asks, want 1", len(asks))
	}
}

func TestAskFeedbackLogSameFirstLineIsAskedOnce(t *testing.T) {
	h, p := feedbackLogRig(t, true, adjList(t))
	entries := []slicercli.FeedbackEntry{
		logEntry("friction", "Print the run id\nfirst evidence"),
		logEntry("friction", "print  the RUN id\nsecond evidence"),
		logEntry("bug", "Print the run id"),
		logEntry("feature", "Print the run id"),
	}
	results, err := AskFeedbackLog(context.Background(), h.deps, p, entries)
	if err != nil {
		t.Fatal(err)
	}
	asks := h.calls("adj", "ask")
	if len(asks) != 2 {
		t.Fatalf("adj ask ran %d times, want 2 (friction once, feature once): %q", len(asks), asks)
	}
	if len(results) != 4 || results[0].Asked != 12 || results[1].Asked != 0 || results[1].Err != nil || results[2].Asked != 0 || results[3].Asked != 12 {
		t.Errorf("results %+v", results)
	}
}

func TestAskFeedbackLogSkipsUnknownKindAndEmptyText(t *testing.T) {
	h, p := feedbackLogRig(t, true, adjList(t))
	entries := []slicercli.FeedbackEntry{
		logEntry("praise", "Print the run id"),
		logEntry("friction", " \n\t"),
		logEntry("", "Print the run id"),
		logEntry("friction", "Print the run id"),
	}
	results, err := AskFeedbackLog(context.Background(), h.deps, p, entries)
	if err != nil {
		t.Fatal(err)
	}
	if len(results) != 4 {
		t.Fatalf("results %+v, want one per entry", results)
	}
	for i := 0; i < 3; i++ {
		if results[i].Err == nil || results[i].Asked != 0 {
			t.Errorf("entry %d: %+v, want an error and no ask", i, results[i])
		}
	}
	if results[3].Err != nil || results[3].Asked != 12 {
		t.Errorf("the entry after the bad ones: %+v, want asked", results[3])
	}
	if asks := h.calls("adj", "ask"); len(asks) != 1 {
		t.Errorf("adj ask ran %d times, want 1", len(asks))
	}
}

// A failed ask is that entry's result; the entries after it are still asked.
func TestAskFeedbackLogAskFailureDoesNotStopTheNextEntry(t *testing.T) {
	failing := clitest.Route{Tool: "adj", Args: []string{"ask", "Tool feedback (friction, slicer): First"}, Prefix: true, Exit: 3, Stderr: "adj: broken"}
	h, p := feedbackLogRig(t, true, adjList(t), failing)
	entries := []slicercli.FeedbackEntry{logEntry("friction", "First"), logEntry("friction", "Second")}
	results, err := AskFeedbackLog(context.Background(), h.deps, p, entries)
	if err != nil {
		t.Fatal(err)
	}
	if len(results) != 2 || results[0].Err == nil || results[0].Asked != 0 || results[1].Err != nil || results[1].Asked != 12 {
		t.Fatalf("results %+v, want the first failed and the second asked", results)
	}
}

func TestAskFeedbackLogAdjListFailureAsksNothing(t *testing.T) {
	list := clitest.Route{Tool: "adj", Args: []string{"list", "--json"}, Prefix: true, Exit: 3, Stderr: "adj: broken"}
	h, p := feedbackLogRig(t, true, list)
	results, err := AskFeedbackLog(context.Background(), h.deps, p, []slicercli.FeedbackEntry{logEntry("friction", "Print the run id")})
	if err == nil {
		t.Fatalf("no error; results %+v", results)
	}
	if asks := h.calls("adj", "ask"); len(asks) != 0 {
		t.Errorf("adj ask ran after a failed list: %q", asks)
	}
}

func TestAskFeedbackLogProjectWithoutAdjAsksNothing(t *testing.T) {
	h, p := feedbackLogRig(t, false, adjList(t))
	results, err := AskFeedbackLog(context.Background(), h.deps, p, []slicercli.FeedbackEntry{logEntry("friction", "Print the run id")})
	if err != nil || len(results) != 0 {
		t.Fatalf("results %+v, err %v; want none", results, err)
	}
	if calls := h.fake.CallsTo("adj"); len(calls) != 0 {
		t.Errorf("adj was called in a project without adj: %q", calls)
	}
}

// An entry with a stored tool-feedback- key is asked under that key, with its
// stored tool in the title (S1122).
func TestFeedbackLogKeyUsesTheStoredKey(t *testing.T) {
	entry := func(key string) slicercli.FeedbackEntry {
		return slicercli.FeedbackEntry{At: "2026-11-30T01:00:00Z", Kind: "friction", Text: "Same line\nwith more", Key: key}
	}
	// A stored tool-feedback- key wins.
	k, ok := FeedbackLogKey(entry("tool-feedback-ork-0123abcd"))
	if !ok || k != "tool-feedback-ork-0123abcd" {
		t.Fatalf("stored key %q, ok %v; want tool-feedback-ork-0123abcd, true", k, ok)
	}
	// An empty Key falls back to computing as today.
	k, ok = FeedbackLogKey(entry(""))
	if !ok {
		t.Fatal("empty key: not ok; want ok")
	}
	want := ToolFeedbackKey("slicer", "friction", "Same line")
	if k != want {
		t.Errorf("empty key: %q, want %q", k, want)
	}
	// A Key without the tool-feedback- prefix is ignored, the key is computed.
	k, ok = FeedbackLogKey(entry("x"))
	if !ok {
		t.Fatal("unknown key format: not ok; want ok")
	}
	if k == "x" {
		t.Errorf("unknown key format: %q, want computed", k)
	}
	// kind "other" with a stored Key is still not ok.
	if key, ok := FeedbackLogKey(slicercli.FeedbackEntry{At: "2026-11-30T01:00:00Z", Kind: "other", Text: "Same line", Key: "tool-feedback-ork-0123abcd"}); ok || key != "" {
		t.Errorf("kind other with stored key: key %q, ok %v; want not ok", key, ok)
	}
}

// An entry whose Key and Tool slicer stored is asked with that tool in the
// title, under the entry's stored key (S1122).
func TestAskFeedbackLogUsesTheStoredToolAndKey(t *testing.T) {
	h, p := feedbackLogRig(t, true, adjList(t))
	key := ToolFeedbackKey("ork", "friction", "Print the run id")
	entry := slicercli.FeedbackEntry{At: "2026-11-30T01:00:00Z", Kind: "friction", Text: "Print the run id\nhad to run ork status", Item: "S10", Key: key, Tool: "ork"}
	results, err := AskFeedbackLog(context.Background(), h.deps, p, []slicercli.FeedbackEntry{entry})
	if err != nil {
		t.Fatal(err)
	}
	if len(results) != 1 || results[0].Key != key || results[0].Asked != 12 || results[0].Err != nil {
		t.Fatalf("results %+v, want one asked as 12 with key %s", results, key)
	}
	asks := h.calls("adj", "ask")
	if len(asks) != 1 {
		t.Fatalf("adj ask ran %d times, want 1: %q", len(asks), asks)
	}
	ask := asks[0]
	askKey := ToolFeedbackAskKey(key)
	if got := flagValues(ask, "--key"); !reflect.DeepEqual(got, []string{askKey}) || !regexp.MustCompile(`^tool-feedback\.ork-[0-9a-f]{8}$`).MatchString(got[0]) {
		t.Errorf("key %q, want the ask key of %s", got, key)
	}
	if ask[1] != "Tool feedback (friction, ork): Print the run id" {
		t.Errorf("title %q, want 'Tool feedback (friction, ork): Print the run id'", ask[1])
	}
	if got := flagValues(ask, "--context"); len(got) != 1 || !strings.HasPrefix(got[0], "Proposal: Print the run id\n") {
		t.Fatalf("context %q", got)
	}
	// Now test that an entry whose ask key adj holds is Existing.
	h2, p2 := feedbackLogRig(t, true, adjList(t, adjcli.Record{ID: 7, Key: ToolFeedbackAskKey(key), Status: "open"}))
	results2, err := AskFeedbackLog(context.Background(), h2.deps, p2, []slicercli.FeedbackEntry{entry})
	if err != nil {
		t.Fatal(err)
	}
	if asks2 := h2.calls("adj", "ask"); len(asks2) != 0 {
		t.Fatalf("adj ask ran for a held key: %q", asks2)
	}
	if len(results2) != 1 || results2[0].Asked != 0 || results2[0].Err != nil || !results2[0].Existing {
		t.Errorf("results %+v, want one that is not asked, has no error and names an existing record", results2)
	}
}

// A check log is not a role report: a line in it that starts with "tool
// feedback:" stays in the fix round's brief.
func TestChecksFailedBriefKeepsTheLogsToolFeedbackLine(t *testing.T) {
	h := newHarness(t)
	red := CheckOutput{Output: "--- FAIL: TestX\nFAIL\ntool feedback: the log line stays\n"}
	h.checks.outputs = []CheckOutput{red, red, {OK: true, Output: "ok\n"}}
	h.start()
	var fix int
	for _, r := range h.runner.requests() {
		if r.Role == RoleImplementer && r.Round > 1 {
			fix++
			if !strings.Contains(r.Brief, "tool feedback: the log line stays") {
				t.Errorf("checks brief lost the log line:\n%s", r.Brief)
			}
		}
	}
	if fix == 0 {
		t.Fatal("no fix round ran")
	}
}

// S1823 (adj 1226-1230): ConsolidateGroups groups likely duplicate open
// tool-feedback slices of one tool, with one keeper per group.
func TestConsolidateGroupsOnlyOpenSameToolSlices(t *testing.T) {
	const (
		title = "alpha beta gamma"
		key   = "tool-feedback-p-1a2b3c4d"
	)
	item := func(id, status, key string) slicercli.Item {
		return slicercli.Item{ID: id, Title: title, Status: status, Fields: slicercli.Fields{Key: key}}
	}
	if got := ConsolidateGroups([]slicercli.Item{item("S1", "open", key), item("S2", "open", key)}); len(got) != 1 {
		t.Fatalf("two open slices of one tool make %d groups, want 1", len(got))
	}
	for name, pair := range map[string][2]slicercli.Item{
		"no key":                    {item("S1", "open", ""), item("S2", "open", "")},
		"key without tool-feedback": {item("S1", "open", key), item("S2", "open", "design.x-1a2b3c4d")},
		"hash of seven digits":      {item("S1", "open", key), item("S2", "open", "tool-feedback-p-1a2b3c4")},
		"another tool":              {item("S1", "open", key), item("S2", "open", "tool-feedback-q-1a2b3c4d")},
		"slicer against slicer-go":  {item("S1", "open", "tool-feedback-slicer-go-1a2b3c4d"), item("S2", "open", "tool-feedback-slicer-1a2b3c4d")},
		"started":                   {item("S1", "open", key), item("S2", "started", key)},
		"review":                    {item("S1", "open", key), item("S2", "review", key)},
		"done":                      {item("S1", "open", key), item("S2", "done", key)},
		"retired":                   {item("S1", "open", key), item("S2", "retired", key)},
	} {
		t.Run(name, func(t *testing.T) {
			if got := ConsolidateGroups(pair[:]); len(got) != 0 {
				t.Errorf("groups %+v, want none", got)
			}
		})
	}
}

func TestConsolidateGroupsMatchesByEitherTitleRule(t *testing.T) {
	const key = "tool-feedback-p-1a2b3c4d"
	for _, tc := range []struct {
		name, a, b string
		groups     int
	}{
		{"Jaccard rule only", "alpha beta", "alpha beta gamma", 1},
		{"near-title rule only", "alpha beta gamma", "alpha beta gamma delta epsilon zeta eta", 1},
		{"neither rule", "alpha beta gamma", "alpha delta epsilon", 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			items := []slicercli.Item{
				{ID: "S1", Title: tc.a, Status: "open", Fields: slicercli.Fields{Key: key}},
				{ID: "S2", Title: tc.b, Status: "open", Fields: slicercli.Fields{Key: key}},
			}
			if got := ConsolidateGroups(items); len(got) != tc.groups {
				t.Errorf("%q and %q make %d groups, want %d", tc.a, tc.b, len(got), tc.groups)
			}
		})
	}
}

func TestConsolidateGroupsKeeperOrderWithoutChaining(t *testing.T) {
	const key = "tool-feedback-p-1a2b3c4d"
	item := func(id, title string, notes int) slicercli.Item {
		return slicercli.Item{ID: id, Title: title, Status: "open", Fields: slicercli.Fields{Key: key}, Notes: make([]string, notes)}
	}
	if got := ConsolidateGroups([]slicercli.Item{item("S1", "alpha beta gamma", 0), item("S2", "alpha beta gamma", 2)}); len(got) != 1 || got[0].Keeper.ID != "S2" {
		t.Fatalf("the slice with the most notes: groups %+v, want keeper S2", got)
	}
	if got := ConsolidateGroups([]slicercli.Item{item("S100", "alpha beta gamma", 1), item("S99", "alpha beta gamma", 1)}); len(got) != 1 || got[0].Keeper.ID != "S99" {
		t.Fatalf("equal notes: groups %+v, want keeper S99 before S100", got)
	}
	// A matches B and B matches C, but A does not match C: the group is A with
	// B, and C is in none.
	a := item("S1", "alpha beta gamma", 3)
	b := item("S2", "alpha beta gamma delta", 0)
	c := item("S3", "beta gamma delta epsilon", 0)
	got := ConsolidateGroups([]slicercli.Item{b, c, a})
	if len(got) != 1 || got[0].Keeper.ID != "S1" || len(got[0].Duplicates) != 1 || got[0].Duplicates[0].ID != "S2" {
		t.Fatalf("groups %+v, want S1 with S2 only", got)
	}
}
