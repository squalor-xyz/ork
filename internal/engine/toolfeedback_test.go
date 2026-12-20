// SPDX-License-Identifier: GPL-3.0-or-later

package engine

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"strings"
	"testing"

	"github.com/squalor-xyz/ork/internal/adjcli"
	"github.com/squalor-xyz/ork/internal/clitest"
	"github.com/squalor-xyz/ork/internal/registry"
	"github.com/squalor-xyz/ork/internal/runrec"
	"github.com/squalor-xyz/ork/internal/slicercli"
)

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

// specStageCheck runs a spec check of items whose report ends with lines. It
// returns the harness, the result and the check's directory.
func specStageCheck(t *testing.T, items []string, report string, lines ...string) (*harness, *SpecCheckResult, string, error) {
	t.Helper()
	h := specHarnessRoutes(t, nil, nil)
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

const specOneReport = "## Slice S10\nReady\n\n## Owner needed\n\nnone\n"

// A spec check has no run record, so its tool feedback is staged with the item
// it names, and the verdicts are the ones the report gives without the line
// (S389, *proposed*; adj 417; S2098).
func TestSpecCheckStagesItsToolFeedback(t *testing.T) {
	_, base, _, err := specStageCheck(t, []string{"S10"}, specOneReport)
	if err != nil {
		t.Fatal(err)
	}
	h, res, _, err := specStageCheck(t, []string{"S10"}, specOneReport, specTFLine)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(res.Verdicts, base.Verdicts) || len(res.Verdicts) != 1 || !res.Verdicts[0].Ready {
		t.Fatalf("verdicts %+v, want %+v", res.Verdicts, base.Verdicts)
	}
	if n := len(h.calls("slicer", "add")) + len(h.calls("slicer", "promote")); n != 0 {
		t.Fatalf("a spec check wrote to slicer %d times; staging writes nothing", n)
	}
	list, err := h.deps.Inbox.List()
	if err != nil || len(list) != 1 {
		t.Fatalf("inbox %+v, %v: want one staged entry", list, err)
	}
	if list[0].Key != ToolFeedbackKey("ork", "friction", "Name the item in the check outline") || len(list[0].Sources) != 1 {
		t.Fatalf("staged entry %+v", list[0])
	}
	if src := list[0].Sources[0]; src.Item != "S10" || !reflect.DeepEqual(src.SpecItems, []string{"S10"}) || src.Evidence != "had to read the brief twice" {
		t.Errorf("source %+v, want item S10 and the spec check's items", src)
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
	tfFeature  = "tool feedback: 2. reviewer | tool: slicer | kind: feature | proposal: Add a --lean flag to status | evidence: had to run ork status"
	tfCheck    = "tool feedback: 3. reviewer | tool: ork | kind: deterministic-check | proposal: Check the flag order | evidence: it failed twice"
)

// A run stages each entry of its three kinds: it writes nothing to slicer and
// asks adj nothing, and each entry is marked staged (S2098, *proposed*; adj 1316).
func TestToolFeedbackIsStagedNotFiled(t *testing.T) {
	h, e := toolFeedbackRun(t, "/projects/slicer", func(*harnessOpts) {}, tfFriction, tfFeature, tfCheck)
	rec := requireState(t, e, runrec.StateAwaitingApproval)
	if len(rec.ToolFeedback) != 3 {
		t.Fatalf("entries %+v, want three", rec.ToolFeedback)
	}
	for _, f := range rec.ToolFeedback {
		if !f.Staged || f.FileError != "" || f.Filed != "" || f.Asked != 0 {
			t.Errorf("entry %+v, want staged and nothing else", f)
		}
	}
	if n := len(h.calls("slicer", "add")) + len(h.calls("slicer", "promote")); n != 0 {
		t.Errorf("%d slicer write calls, want none", n)
	}
	if n := len(h.calls("adj", "ask")); n != 0 {
		t.Errorf("%d adj ask calls, want none", n)
	}
	if list, err := h.deps.Inbox.List(); err != nil || len(list) != 3 {
		t.Errorf("inbox %+v, %v: want three staged entries", list, err)
	}
}

// An entry whose ask key the target's adj holds is not staged: its result names
// the adj record (S2098, *proposed*; adj 415).
func TestToolFeedbackHeldByAdjIsNotStaged(t *testing.T) {
	const line = "tool feedback: 1. reviewer | tool: ork | kind: feature | proposal: Show the run id | evidence: had to run ork status"
	key := ToolFeedbackKey("ork", "feature", "Show the run id")
	h := newHarness(t, func(o *harnessOpts) {
		o.project = func(p *registry.Project) { p.Adj = true }
		o.routes = append(o.routes,
			clitest.Route{Tool: "adj", Args: []string{"contract", "--json"}, Prefix: true, Stdout: `{"contract":"adj-json v1","version":1,"pinned":null}`},
			adjList(t, adjcli.Record{ID: 9, Key: ToolFeedbackAskKey(key), Status: "closed"}),
		)
	})
	h.deps.Adj = adjcli.Client{Bin: h.fake.Bin("adj")}
	reviewerSays(h, cleanReview+line+"\n")
	rec := requireState(t, h.start(), runrec.StateAwaitingApproval)
	if len(rec.ToolFeedback) != 1 {
		t.Fatalf("entries %+v", rec.ToolFeedback)
	}
	if f := rec.ToolFeedback[0]; f.Staged || f.Asked != 9 || f.FileError != "" {
		t.Errorf("entry %+v, want adj record 9 and nothing staged", f)
	}
	if list, err := h.deps.Inbox.List(); err != nil || len(list) != 0 {
		t.Errorf("inbox %+v, %v: want nothing staged", list, err)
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
		src   ToolFeedbackSource
		where string
	}{
		"no run":     {ToolFeedbackSource{}, "a session outside a run"},
		"a run":      {ToolFeedbackSource{RunID: "run-7"}, "ork run run-7"},
		"spec check": {ToolFeedbackSource{SpecItems: []string{"S1", "S2"}}, "spec check of S1, S2"},
	} {
		t.Run(name, func(t *testing.T) {
			if got := tc.src.where(); got != tc.where {
				t.Errorf("where() = %q, want %q", got, tc.where)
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

// An entry of slicer's log is staged without an adj ask, and an entry whose key
// adj holds is not staged: its result names the record (S726, *proposed*; S2098).
func TestStageFeedbackLogSkipsKeysAdjHolds(t *testing.T) {
	heldKey := ToolFeedbackKey("slicer", "friction", "Held line")
	h, p := feedbackLogRig(t, true, adjList(t, adjcli.Record{ID: 7, Key: ToolFeedbackAskKey(heldKey), Status: "closed"}))
	res, err := StageFeedbackLog(context.Background(), h.deps, p, []slicercli.FeedbackEntry{logEntry("bug", "Fresh line\nwith evidence"), logEntry("friction", "Held line")})
	if err != nil {
		t.Fatal(err)
	}
	if len(res) != 2 || res[0].Err != nil || !res[0].Staged || res[1].Staged || res[1].Asked != 7 {
		t.Fatalf("results %+v, want the new entry staged and the held one naming record 7", res)
	}
	if n := len(h.calls("adj", "ask")); n != 0 {
		t.Errorf("%d adj ask calls, want none", n)
	}
	list, err := h.deps.Inbox.List()
	if err != nil || len(list) != 1 || list[0].Title != "Fresh line" {
		t.Errorf("inbox %+v, %v: want only the new entry", list, err)
	}
}

// An entry whose Key and Tool slicer stored is staged under that key, with that
// tool (S1122; S2098).
func TestStageFeedbackLogUsesTheStoredToolAndKey(t *testing.T) {
	h, p := feedbackLogRig(t, true, adjList(t))
	key := ToolFeedbackKey("ork", "friction", "Print the run id")
	entry := slicercli.FeedbackEntry{At: "2026-11-30T01:00:00Z", Kind: "friction", Text: "Print the run id\nhad to run ork status", Item: "S10", Key: key, Tool: "ork"}
	res, err := StageFeedbackLog(context.Background(), h.deps, p, []slicercli.FeedbackEntry{entry})
	if err != nil || len(res) != 1 || !res[0].Staged || res[0].Key != key {
		t.Fatalf("results %+v, %v: want the stored key staged", res, err)
	}
	list, err := h.deps.Inbox.List()
	if err != nil || len(list) != 1 || list[0].Key != key || list[0].Tool != "ork" || list[0].Sources[0].Item != "S10" {
		t.Errorf("inbox %+v, %v: want the stored key and tool, from item S10", list, err)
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
