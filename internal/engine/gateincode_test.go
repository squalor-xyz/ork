// SPDX-License-Identifier: GPL-3.0-or-later

package engine

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/squalor-xyz/ork/internal/clitest"
	"github.com/squalor-xyz/ork/internal/runrec"
	"github.com/squalor-xyz/ork/internal/slicercli"
)

// inCodeCheck is a Check section with two rows that ork runs, escaped for a
// JSON string.
const inCodeCheck = "- `go test ./...`\\n- `slicer check`"

// inCodeGateReport is the whole gate report ork writes itself (S1552).
const inCodeGateReport = "VERDICT: PASS\n\n" +
	"ork passed this gate in code (S1552): round 1 was clean. The reviewer and the UI pass reported no findings, the ork round check and every slice Check row passed, and the slice has no human check and no owner fix request.\n\n" +
	"Tests: relied on ork round results\n\n" +
	"## Owner needed\n\nnone\n"

// withShow answers every `slicer show` of the item with stdout. The route of
// the first option that adds one wins.
func withShow(stdout string) func(*harnessOpts) {
	return func(o *harnessOpts) {
		o.routes = append(o.routes, clitest.Route{Tool: "slicer", Args: []string{"show", item}, Prefix: true, Stdout: stdout})
	}
}

// inCodeSliceJSON is the in-code slice with more top-level fields and sections;
// both end with a comma when set.
func inCodeSliceJSON(top, sections string) string {
	return `{"id":"S04","title":"Engine","status":"started",` + top + `"slice":{"id":"S04","title":"Engine","size":"M","sections":[` +
		`{"heading":"Why","body":"Because."},{"heading":"Check","body":"` + inCodeCheck + `"},` + sections +
		`{"heading":"Git","body":"One commit: \"` + gitTitle + `\"."}]}}`
}

// inCodeRoutes answers the git reads of the slice Check rows.
func inCodeRoutes(o *harnessOpts) {
	prev := o.routesFor
	o.routesFor = func(P, W string) []clitest.Route {
		var routes []clitest.Route
		if prev != nil {
			routes = prev(P, W)
		}
		return append(routes,
			clitest.Route{Tool: "git", Args: []string{"-C", W, "ls-files", "--cached", "--others", "--exclude-standard", "-z"}, Stdout: "go\u0000slicer\u0000"},
			clitest.Route{Tool: "git", Args: []string{"-C", W, "rev-parse", "--show-toplevel"}, Stdout: W},
			clitest.Route{Tool: "git", Args: []string{"-C", W, "symbolic-ref", "--short", "HEAD"}, Stdout: item},
			clitest.Route{Tool: "git", Args: []string{"-C", W, "rev-parse", "--git-common-dir"}, Stdout: filepath.Join(P, ".git")},
		)
	}
}

// inCodeHarness is a harness on which a clean first round meets every condition
// of the in-code gate (S1552): two Check rows that ork runs and passes, no
// human check, and the changelog folder off. The routes of opts go first.
func inCodeHarness(t *testing.T, opts ...func(*harnessOpts)) *harness {
	t.Helper()
	all := append(slices.Clone(opts), serialHarness, sliceWith("Check", "Because.", inCodeCheck), inCodeRoutes)
	h := newHarness(t, all...)
	for _, name := range []string{"go", "slicer"} {
		writeCheckTool(t, h.W, name, "exit 0")
	}
	t.Setenv("PATH", h.W+string(os.PathListSeparator)+os.Getenv("PATH"))
	return h
}

func gateRecords(rec runrec.Record) []runrec.RoleRecord {
	var out []runrec.RoleRecord
	for _, r := range rec.Roles {
		if r.Role == RoleGate {
			out = append(out, r)
		}
	}
	return out
}

// requireInCodeGate fails unless the run passed its gate with no role call.
func requireInCodeGate(t *testing.T, h *harness, rec runrec.Record) {
	t.Helper()
	if got, want := h.runner.roles(), []string{"implementer-1", "reviewer-1"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("role rounds %v, want %v (no gate role request)", got, want)
	}
	if rec.Card == nil || !rec.Card.GateInCode {
		t.Fatalf("card %+v, want gate in code", rec.Card)
	}
}

func TestCleanFirstRoundPassesTheGateInCode(t *testing.T) {
	h := inCodeHarness(t)
	e := h.start()
	rec := requireState(t, e, runrec.StateAwaitingApproval)
	requireInCodeGate(t, h, rec)

	if got := h.readReport(rec, "gate-1.md"); got != inCodeGateReport {
		t.Errorf("gate-1.md:\n%q\nwant:\n%q", got, inCodeGateReport)
	}
	gates := gateRecords(rec)
	if len(gates) != 1 {
		t.Fatalf("gate records %+v, want one", gates)
	}
	g := gates[0]
	if g.Round != 1 || g.Vendor != "ork" || g.Model != "in-code" || g.Effort != "" || g.Exit != "ok" || g.Report != "gate-1.md" || g.Running() {
		t.Errorf("gate record %+v", g)
	}
	if g.StartedAt.IsZero() || g.EndedAt.Before(g.StartedAt) {
		t.Errorf("gate record times %v to %v", g.StartedAt, g.EndedAt)
	}
	if rec.Card.Verdict != "PASS" || !rec.Card.RelianceOnRound || rec.Card.Round != 1 {
		t.Errorf("card %+v", rec.Card)
	}
	if b, err := json.Marshal(rec.Card); err != nil || !strings.Contains(string(b), `"gate_in_code":true`) {
		t.Errorf("card JSON %s (%v), want gate_in_code", b, err)
	}

	steps := h.steps()
	start := slices.IndexFunc(steps, func(s stepCall) bool { return s.Role == "gate" && s.Phase == "start" })
	if start < 0 {
		t.Fatalf("no gate ledger step: %+v", steps)
	}
	if s := steps[start]; s.Agent != "ork" || s.Vendor != "ork" || s.Model != "in-code" || s.Task != "S04 gate (in code)" {
		t.Errorf("gate ledger step %+v", s)
	}
	// stepReplies numbers the replies by step call.
	want := fmt.Sprintf("relay-run step run-1 --step %d --phase done --verdict pass --json --root %s", start+1, h.W)
	var calls []string
	for _, a := range h.calls("slicer", "relay-run", "step") {
		calls = append(calls, join(a))
	}
	if !slices.Contains(calls, want) {
		t.Errorf("the gate step does not close with pass; want %q in:\n%s", want, strings.Join(calls, "\n"))
	}
}

// Approval proceeds after the in-code pass exactly as after a model PASS
// (S1552 step 4).
func TestInCodePassIsApprovedWhenTheRunAutoLands(t *testing.T) {
	h := inCodeHarness(t, func(o *harnessOpts) { o.project = onAutoLand })
	e := h.start()
	rec := e.Snapshot()
	// The finish step of an approved run may add an implementer round.
	if slices.ContainsFunc(h.runner.roles(), func(r string) bool { return strings.HasPrefix(r, "gate-") }) {
		t.Fatalf("role rounds %v, want no gate role request", h.runner.roles())
	}
	if rec.Card == nil || !rec.Card.GateInCode {
		t.Fatalf("card %+v, want gate in code", rec.Card)
	}
	if rec.State == runrec.StateAwaitingApproval || rec.Commit == nil {
		t.Fatalf("state %q (reason %q, pending %+v), commit %+v; want an approved run", rec.State, rec.Reason, rec.Pending, rec.Commit)
	}
}

// Every condition of the in-code gate is needed: each change below, made to a
// record that qualifies, keeps the model gate (S1552 step 3).
func TestCleanFirstRoundNeedsEveryConditionInCode(t *testing.T) {
	h := inCodeHarness(t)
	e := h.start()
	base := requireState(t, e, runrec.StateAwaitingApproval)
	requireInCodeGate(t, h, base)
	reviewer := slices.IndexFunc(base.Roles, func(r runrec.RoleRecord) bool { return r.Role == RoleReviewer })
	row := slices.IndexFunc(base.Checks, func(c runrec.CheckRecord) bool { return c.Slice })
	round := slices.IndexFunc(base.Checks, func(c runrec.CheckRecord) bool { return !c.Slice })
	// report adds a report file to the run and returns its name.
	report := func(name, text string) string {
		writeFile(t, filepath.Join(h.store.RunDir(base.ID), name), text)
		return name
	}
	fix := report("fix.md", findingsReview(fixFinding))
	owner := report("owner.md", findingsReview(ownerFinding))
	broken := report("broken.md", noSections)
	cases := []struct {
		name   string
		change func(rec *runrec.Record)
	}{
		{"round 2", func(rec *runrec.Record) {
			rec.Round = 2
			for i := range rec.Roles {
				rec.Roles[i].Round = 2
			}
		}},
		{"owner fix request", func(rec *runrec.Record) { rec.Fixes = []runrec.OwnerFix{{Round: 1, Note: "n"}} }},
		{"no reviewer report", func(rec *runrec.Record) { rec.Roles = nil }},
		{"unreadable reviewer report", func(rec *runrec.Record) { rec.Roles[reviewer].Report = "missing.md" }},
		{"local reviewer", func(rec *runrec.Record) { rec.Roles[reviewer].Vendor = "claude-local" }},
		{"codex review after a failed claude one", func(rec *runrec.Record) {
			rec.Roles = slices.Insert(rec.Roles, reviewer, runrec.RoleRecord{Role: RoleReviewer, Round: 1, Vendor: "claude", Exit: string(ExitRateLimited)})
			rec.Roles[reviewer+1].Vendor = "codex"
		}},
		{"reviewer fix finding", func(rec *runrec.Record) { rec.Roles[reviewer].Report = fix }},
		{"reviewer owner finding", func(rec *runrec.Record) { rec.Roles[reviewer].Report = owner }},
		{"report that does not triage", func(rec *runrec.Record) { rec.Roles[reviewer].Report = broken }},
		{"unreadable UI pass report", func(rec *runrec.Record) {
			rec.Roles = append(rec.Roles, runrec.RoleRecord{Role: RoleUI, Round: 1, Report: "missing.md"})
		}},
		{"no slice check row", func(rec *runrec.Record) { rec.Checks = rec.Checks[:row] }},
		{"red slice check row", func(rec *runrec.Record) { rec.Checks[row].OK = false }},
		{"row not run", func(rec *runrec.Record) { rec.Checks[row].NotRun = "not run" }},
		{"deferred problem", func(rec *runrec.Record) { rec.Checks[round].Deferred = []string{outsideProblem} }},
	}
	if !e.cleanFirstRound(context.Background(), e.Snapshot()) {
		t.Fatal("the unchanged record must qualify")
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			rec := e.Snapshot()
			rec.Roles, rec.Checks = slices.Clone(rec.Roles), slices.Clone(rec.Checks)
			tc.change(&rec)
			if e.cleanFirstRound(context.Background(), rec) {
				t.Error("the record still qualifies")
			}
		})
	}
}

// A gate-1.md that cannot be written pauses the gate, and the retry runs the
// model gate (S1552 step 4).
func TestInCodeGateWriteErrorPausesAndTheRetryRunsTheModelGate(t *testing.T) {
	h := inCodeHarness(t)
	var blocked string
	h.runner.script = func(req Request, n int) (Result, error) {
		if req.Role == RoleReviewer {
			blocked = filepath.Join(filepath.Dir(req.ReportPath), "gate-1.md")
			if err := os.MkdirAll(blocked, 0o755); err != nil {
				return Result{}, err
			}
		}
		return Result{}, nil
	}
	e := h.start()
	rec := requireState(t, e, runrec.StatePaused)
	if p := rec.Pending; p == nil || p.Kind != runrec.PendingError || p.State != runrec.StateGate || !strings.HasPrefix(p.Reason, "gate in code: ") {
		t.Fatalf("pending %+v", rec.Pending)
	}
	if len(gateRecords(rec)) != 0 {
		t.Errorf("a failed pass must record no gate round: %+v", gateRecords(rec))
	}
	if err := os.Remove(blocked); err != nil {
		t.Fatal(err)
	}
	if err := e.Retry(context.Background()); err != nil {
		t.Fatal(err)
	}
	rec = requireState(t, e, runrec.StateAwaitingApproval)
	if !slices.Contains(h.runner.roles(), "gate-1") || rec.Card.GateInCode {
		t.Errorf("role rounds %v, card %+v; want the model gate", h.runner.roles(), rec.Card)
	}
}

type discardWrites struct{}

func (discardWrites) AddWrite(runrec.Write) error { return nil }

// A gate step carries a verdict only when the engine accepts the round (S204):
// a record that cannot be saved closes the in-code step with none (S1552 step 4).
func TestInCodeGateStepHasNoVerdictWhenTheRecordIsNotSaved(t *testing.T) {
	h := inCodeHarness(t)
	e := h.start()
	rec := requireState(t, e, runrec.StateAwaitingApproval)
	// A directory in the place of run.json makes the save fail.
	path := filepath.Join(h.store.RunDir(rec.ID), "run.json")
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(path, 0o755); err != nil {
		t.Fatal(err)
	}
	// The write log would fail on the same file, so the ledger calls go to a
	// sink that always saves.
	e.wr.Sink = discardWrites{}
	before := len(h.calls("slicer", "relay-run", "step"))
	if rep, err := e.passGateInCode(context.Background(), rec, gateInCodeReport); err == nil || rep != nil {
		t.Fatalf("report %+v, error %v; want the save error", rep, err)
	}
	var calls []string
	for _, a := range h.calls("slicer", "relay-run", "step")[before:] {
		calls = append(calls, join(a))
	}
	if len(calls) != 2 || !strings.Contains(calls[1], "--phase done") || strings.Contains(calls[1], "--verdict") {
		t.Errorf("want a start and a done with no verdict:\n%s", strings.Join(calls, "\n"))
	}
}

// The model gate is what ran before this slice, so each case passes on base.
//
// ork:passes-on-base
func TestModelGateRunsWhenNotClean(t *testing.T) {
	// The reviewer's blocker, reported again unmarked once it is answered.
	answered := "- [owner] Drop the old wire field now?\n" +
		"  Options:\n" +
		"  1. drop: remove it\n" +
		"  2. keep: keep one more release\n" +
		"  Recommend: 1 - nothing reads it"
	reviews := func(role, finding string) func(*harness) {
		return func(h *harness) {
			h.runner.script = func(req Request, n int) (Result, error) {
				if req.Role == role {
					return Result{Exit: ExitOK, Session: "sess-" + role, Report: review(finding, "nothing", "nothing", "nothing")}, nil
				}
				return Result{}, nil
			}
		}
	}
	green := func(t *testing.T, rec runrec.Record) {
		t.Helper()
		rows := latestSliceChecks(rec.Checks)
		if len(rows) != 2 || !rows[0].OK || !rows[1].OK {
			t.Fatalf("slice checks %+v, want two green rows", rows)
		}
	}
	cases := []struct {
		name  string
		make  func(t *testing.T) *harness
		setup func(*harness)
		drive func(t *testing.T, h *harness, e *Engine)
		check func(t *testing.T, h *harness, rec runrec.Record) // the case is what it says
	}{
		{name: "reviewer later finding", setup: reviews(RoleReviewer, laterFinding)},
		{
			name: "reviewer owner finding that was answered",
			setup: func(h *harness) {
				h.runner.script = func(req Request, n int) (Result, error) {
					if req.Role != RoleReviewer {
						return Result{}, nil
					}
					finding := blockerFinding
					if strings.Contains(req.Brief, "Owner answer") {
						finding = answered
					}
					return Result{Exit: ExitOK, Session: "sess-reviewer", Report: review(finding, "nothing", "nothing", "nothing")}, nil
				}
			},
			drive: func(t *testing.T, h *harness, e *Engine) {
				requireState(t, e, runrec.StatePaused)
				if err := e.Answer(context.Background(), "drop"); err != nil {
					t.Fatal(err)
				}
			},
		},
		{
			name: "UI pass later finding",
			make: func(t *testing.T) *harness {
				body := `{"heading":"Files","body":"- ` + "`internal/tui/model.go`" + `"},`
				h := inCodeHarness(t, withShow(inCodeSliceJSON("", body)))
				h.cfg.Lineup[RoleUI] = []runrec.LineupEntry{{Vendor: "claude", Model: "opus", Effort: "medium"}}
				return h
			},
			setup: reviews(RoleUI, laterFinding),
			check: func(t *testing.T, h *harness, rec runrec.Record) {
				if !slices.Contains(h.runner.roles(), "ui-1") {
					t.Fatalf("no UI pass ran: %v", h.runner.roles())
				}
			},
		},
		{
			name: "human check",
			make: func(t *testing.T) *harness {
				return inCodeHarness(t, sliceWith("Check", "Because.", inCodeCheck+"\\n- [HUMAN CHECK] "+checkOne))
			},
			check: func(t *testing.T, h *harness, rec runrec.Record) {
				green(t, rec)
				if len(rec.Card.HumanChecks) != 1 {
					t.Fatalf("human checks %+v", rec.Card.HumanChecks)
				}
			},
		},
		{
			name: "no Check rows",
			make: func(t *testing.T) *harness { return newHarness(t) },
			check: func(t *testing.T, h *harness, rec runrec.Record) {
				if rows := latestSliceChecks(rec.Checks); len(rows) != 0 {
					t.Fatalf("slice checks %+v, want none", rows)
				}
			},
		},
		{
			name: "Check row ork cannot run",
			make: func(t *testing.T) *harness {
				return inCodeHarness(t, sliceWith("Check", "Because.", inCodeCheck+"\\n- `go -C / test ./pkg`"))
			},
			check: func(t *testing.T, h *harness, rec runrec.Record) {
				rows := latestSliceChecks(rec.Checks)
				if len(rows) != 3 || rows[2].NotRun == "" {
					t.Fatalf("slice checks %+v, want a row that did not run", rows)
				}
			},
		},
		{
			name: "deferred tracking problem",
			make: func(t *testing.T) *harness {
				return inCodeHarness(t, func(o *harnessOpts) {
					o.routesFor = func(P, W string) []clitest.Route {
						// The Check tools make the worktree before setup, so setup
						// treats it as reused and merges main into it.
						return []clitest.Route{branchIs(W, true), {Tool: "git", Args: []string{"-C", W, "merge", "--ff-only", "main"}},
							{Tool: "slicer", Args: []string{"check", "--json", "--root", W},
								Stdout: slicerCheckJSON(t, []any{outsideProblem}, nil, nil, nil), Exit: 1}}
					}
				})
			},
			check: func(t *testing.T, h *harness, rec runrec.Record) {
				green(t, rec)
				if !slices.ContainsFunc(rec.Checks, func(c runrec.CheckRecord) bool { return len(c.Deferred) > 0 }) {
					t.Fatalf("no deferred problem: %+v", rec.Checks)
				}
			},
		},
		{
			name: "file out of scope",
			make: func(t *testing.T) *harness {
				return inCodeHarness(t, withShow(inCodeSliceJSON(`"paths":["internal/engine/a.go"],`, "")), func(o *harnessOpts) {
					o.routesFor = func(P, W string) []clitest.Route {
						return []clitest.Route{{Tool: "git", Args: []string{"-C", W, "status", "--porcelain=v1", "-z", "--untracked-files=all"}, Stdout: "?? internal/other/b.go\x00"}}
					}
				})
			},
			check: func(t *testing.T, h *harness, rec runrec.Record) {
				green(t, rec)
				reqs := h.runner.requests()
				if brief := reqs[len(reqs)-1].Brief; !strings.Contains(brief, "## Out of scope files") {
					t.Fatalf("the gate brief has no out of scope section:\n%s", brief)
				}
			},
		},
		{
			// The last Check row leaves a mark; the next `slicer show`, which
			// is the gate's, then fails once. The `go test ./...` row cannot
			// leave it: it reuses the project check's result (S1555).
			name: "slicer show failure at the gate",
			setup: func(h *harness) {
				mark := filepath.Join(h.W, "fail-show")
				writeCheckTool(h.t, h.W, "slicer", ": > '"+mark+"'")
				wrapper := filepath.Join(h.t.TempDir(), "slicer")
				writeCheckTool(h.t, filepath.Dir(wrapper), "slicer",
					"if [ \"$1\" = show ] && [ -e '"+mark+"' ]; then mv '"+mark+"' '"+mark+"ed'; echo broken >&2; exit 1; fi\nexec '"+h.fake.Bin("slicer")+"' \"$@\"")
				h.deps.Slicer = slicercli.Client{Bin: wrapper}
			},
			check: func(t *testing.T, h *harness, rec runrec.Record) {
				green(t, rec)
				if _, err := os.Stat(filepath.Join(h.W, "fail-showed")); err != nil {
					t.Fatalf("no show call failed: %v", err)
				}
			},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var h *harness
			if tc.make != nil {
				h = tc.make(t)
			} else {
				h = inCodeHarness(t)
			}
			if tc.setup != nil {
				h.t = t
				tc.setup(h)
			}
			e := h.start()
			if tc.drive != nil {
				tc.drive(t, h, e)
			}
			rec := requireState(t, e, runrec.StateAwaitingApproval)
			if !slices.Contains(h.runner.roles(), "gate-1") {
				t.Fatalf("role rounds %v, want the gate role", h.runner.roles())
			}
			if gates := gateRecords(rec); len(gates) != 1 || gates[0].Vendor != "claude" {
				t.Errorf("gate records %+v, want the model gate only", gates)
			}
			if rec.Card == nil || rec.Card.GateInCode {
				t.Errorf("card %+v, want no gate in code", rec.Card)
			}
			if tc.check != nil {
				tc.check(t, h, rec)
			}
		})
	}
}

// A fix round keeps the model gate, as before this slice.
//
// ork:passes-on-base
func TestModelGateRunsInAFixRound(t *testing.T) {
	cases := []struct {
		name  string
		setup func(h *harness)
		want  []string
	}{
		{"after a reviewer fix finding", func(h *harness) {
			h.runner.script = func(req Request, n int) (Result, error) {
				if req.Role == RoleReviewer && req.Round == 1 {
					return Result{Exit: ExitOK, Session: "sess-reviewer", Report: findingsReview(fixFinding)}, nil
				}
				return Result{}, nil
			}
		}, []string{"implementer-1", "reviewer-1", "implementer-2", "gate-2"}},
		// The first review of the run is then in round 2, and it is clean.
		{"after a red round check", func(h *harness) {
			// Red twice, so that a rerun of a flake does not turn it green.
			h.checks.outputs = []CheckOutput{{OK: false, Output: "FAIL\n"}, {OK: false, Output: "FAIL\n"}, {OK: true}}
		}, []string{"implementer-1", "implementer-2", "reviewer-2", "gate-2"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			h := inCodeHarness(t)
			tc.setup(h)
			e := h.start()
			rec := requireState(t, e, runrec.StateAwaitingApproval)
			if got := h.runner.roles(); !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("role rounds %v, want %v", got, tc.want)
			}
			if rec.Card == nil || rec.Card.GateInCode || rec.Card.Round != 2 {
				t.Errorf("card %+v", rec.Card)
			}
		})
	}
}

func TestOwnerFixAfterAnInCodePassRunsTheModelGate(t *testing.T) {
	h := inCodeHarness(t)
	h.cfg.Lineup[RoleGate] = []runrec.LineupEntry{{Vendor: "claude", Model: "haiku", Effort: "low"}, {Vendor: "claude", Model: "opus", Effort: "low"}}
	e := h.start()
	requireInCodeGate(t, h, requireState(t, e, runrec.StateAwaitingApproval))
	if err := e.Fix(context.Background(), "Rename the flag."); err != nil {
		t.Fatal(err)
	}
	rec := requireState(t, e, runrec.StateAwaitingApproval)
	reqs := h.runner.requests()
	gate := reqs[len(reqs)-1]
	if gate.Role != RoleGate || gate.Round != 2 || gate.Model != "haiku" {
		t.Fatalf("last request %s-%d on %q, want gate-2 on the first Gate entry (%v)", gate.Role, gate.Round, gate.Model, h.runner.roles())
	}
	if !strings.Contains(gate.Brief, "## Owner fix request") || !strings.Contains(gate.Brief, "Rename the flag.") {
		t.Errorf("gate brief lacks the owner fix request:\n%s", gate.Brief)
	}
	if rec.Card == nil || rec.Card.GateInCode || rec.Card.Round != 2 {
		t.Errorf("card %+v", rec.Card)
	}
}

func TestCurrentEntrySkipsTheInCodeGate(t *testing.T) {
	a := runrec.LineupEntry{Vendor: "claude", Model: "opus", Effort: "high"}
	b := runrec.LineupEntry{Vendor: "codex", Model: "sol", Effort: "medium"}
	ran := func(role string, entry runrec.LineupEntry, exit ExitClass) runrec.RoleRecord {
		return runrec.RoleRecord{Role: role, Vendor: entry.Vendor, Model: entry.Model, Effort: entry.Effort, Exit: string(exit)}
	}
	inCode := runrec.RoleRecord{Role: RoleGate, Vendor: "ork", Model: "in-code", Exit: string(ExitOK)}
	// The reviewer reached its third row, which repeats the first.
	seeded := []runrec.RoleRecord{ran(RoleReviewer, a, ExitRateLimited), ran(RoleReviewer, b, ExitRateLimited), ran(RoleReviewer, a, ExitOK)}
	cases := []struct {
		name   string
		lineup map[string][]runrec.LineupEntry
		roles  []runrec.RoleRecord
		want   int
	}{
		{"own gate lineup", map[string][]runrec.LineupEntry{RoleReviewer: {a}, RoleGate: {b, a}}, []runrec.RoleRecord{inCode}, 0},
		{"inherited gate lineup", map[string][]runrec.LineupEntry{RoleReviewer: {a, b, a}}, append(slices.Clone(seeded), inCode), 2},
		{"model gate after the in-code gate", map[string][]runrec.LineupEntry{RoleReviewer: {a, b, a}}, append(slices.Clone(seeded), inCode, ran(RoleGate, a, ExitOK)), 2},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			rec := runrec.Record{Lineup: tc.lineup, Roles: tc.roles}
			before := slices.Clone(tc.roles)
			if got := currentEntry(rec, RoleGate, 1); got != tc.want {
				t.Errorf("gate row %d, want %d", got, tc.want)
			}
			if !reflect.DeepEqual(rec.Roles, before) {
				t.Errorf("currentEntry changed the role records: %+v", rec.Roles)
			}
		})
	}
}
