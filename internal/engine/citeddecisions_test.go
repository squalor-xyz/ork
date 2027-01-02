// SPDX-License-Identifier: GPL-3.0-or-later

package engine

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/squalor-xyz/ork/internal/adjcli"
	"github.com/squalor-xyz/ork/internal/clitest"
	"github.com/squalor-xyz/ork/internal/registry"
	"github.com/squalor-xyz/ork/internal/runrec"
)

const (
	citedShow12 = `{"id":12,"title":"Corrections edit the entry","status":"decided","key":"changelog.correct-entry","decision":"Edit the entry in place","rationale":"One file per slice"}`
	citedCheck  = `{"decided":[{"id":12,"key":"changelog.correct-entry","title":"Corrections edit the entry","status":"decided","decision":"Edit the entry in place","rationale":"One file per slice"}]}`
	citedOwner  = "Owner decisions (2026-11-25):\nWhich entry? -> edit it [changelog.correct-entry, adj 12]."
)

// citedHarness starts a harness whose slice Why holds why. The adj fakes answer
// only for the main checkout P; a call with the worktree as root is unrouted.
func citedHarness(t *testing.T, why string, adj bool, adjRoutes func(P string) []clitest.Route) (*harness, string) {
	t.Helper()
	raw := strings.Replace(sliceJSON(), "Because.", why, 1)
	h := newHarness(t, func(o *harnessOpts) {
		o.project = func(p *registry.Project) { p.Adj = adj }
		o.routesFor = func(P, W string) []clitest.Route {
			routes := []clitest.Route{
				{Tool: "slicer", Args: []string{"show", item, "--json", "--lean", "--root", W}, Stdout: raw},
				{Tool: "adj", Args: []string{"contract", "--json", "--root", P}, Stdout: `{"contract":"adj-json v1","version":1}`},
			}
			if adjRoutes != nil {
				routes = append(routes, adjRoutes(P)...)
			}
			return routes
		}
	})
	h.deps.Adj = adjcli.Client{Bin: h.fake.Bin("adj")}
	return h, raw
}

func citedRoutes(P string) []clitest.Route {
	return []clitest.Route{
		{Tool: "adj", Args: []string{"show", "12", "--json", "--root", P}, Stdout: citedShow12},
		{Tool: "adj", Args: []string{"check", "changelog.correct-entry", "--json", "--root", P}, Stdout: citedCheck},
	}
}

// citedBodies returns the Cited decisions section of each role's brief ("" when
// a brief has none), keyed by role, and fails when a role did not run.
func citedBodies(t *testing.T, h *harness, roles ...string) map[string][]string {
	t.Helper()
	out := map[string][]string{}
	for _, req := range h.runner.requests() {
		body := ""
		if _, rest, ok := strings.Cut(req.Brief, "## Cited decisions\n\n"); ok {
			body, _, _ = strings.Cut(rest, "\n## ")
		}
		out[req.Role] = append(out[req.Role], body)
	}
	for _, role := range roles {
		if len(out[role]) == 0 {
			t.Fatalf("role %s did not run: %v", role, h.runner.roles())
		}
	}
	return out
}

func citedAdjReads(h *harness) [][]string {
	var out [][]string
	for _, c := range h.fake.CallsTo("adj") {
		if len(c.Args) > 0 && c.Args[0] != "contract" {
			out = append(out, c.Args)
		}
	}
	return out
}

func TestCitedDecisionsImplementerGetsProposedReminder(t *testing.T) {
	h, _ := citedHarness(t, "Because (adj 12).", true, citedRoutes)
	h.cfg.Lineup[RoleArchitect] = []runrec.LineupEntry{{Vendor: "claude", Model: "opus", Effort: "high"}}
	h.runner.script = func(req Request, _ int) (Result, error) {
		if req.Role == RoleArchitect {
			return Result{Exit: ExitOK, Report: architectReport}, nil
		}
		return Result{}, nil
	}
	requireState(t, h.start(), runrec.StateAwaitingApproval)
	for role, bodies := range citedBodies(t, h, RoleImplementer, RoleReviewer, RoleGate, RoleArchitect) {
		for _, body := range bodies {
			if role == RoleImplementer {
				want := "When you write text that cites a record listed here as decided, do not mark it proposed; it is decided.\n\nThis check is advisory and does not block the run."
				if !strings.HasSuffix(strings.TrimSpace(body), want) {
					t.Errorf("%s section lacks reminder followed by advisory:\n%s", role, body)
				}
			} else if strings.Contains(body, "do not mark it proposed") {
				t.Errorf("%s section has implementer reminder:\n%s", role, body)
			}
		}
	}
}

func TestCitedDecisionsNoReminderWithoutADecidedRecord(t *testing.T) {
	for _, status := range []string{"decided", "open"} {
		t.Run(status, func(t *testing.T) {
			h, _ := citedHarness(t, "Because (adj 12).", true, func(P string) []clitest.Route {
				routes := citedRoutes(P)
				// Keep all other fields identical; an open record has no decision.
				routes[0].Stdout = strings.Replace(citedShow12, `"status":"decided"`, `"status":"`+status+`"`, 1)
				routes[0].Stdout = strings.Replace(routes[0].Stdout, `,"decision":"Edit the entry in place"`, "", 1)
				return routes
			})
			requireState(t, h.start(), runrec.StateAwaitingApproval)
			for _, body := range citedBodies(t, h, RoleImplementer)[RoleImplementer] {
				if got, want := strings.Contains(body, "do not mark it proposed"), status == "decided"; got != want {
					t.Errorf("%s record reminder = %v, want %v:\n%s", status, got, want, body)
				}
			}
		})
	}
}

func TestCitedDecisionsPartGetsProposedReminder(t *testing.T) {
	h, _ := splitHarness(t, "M", []string{partOne}, func(o *harnessOpts) {
		o.project = func(p *registry.Project) { p.Adj = true }
		splitSlice("M")(o)
		o.routes[0].Stdout = strings.Replace(o.routes[0].Stdout, "Because.", "Because (adj 12).", 1)
		o.routes = append(o.routes,
			clitest.Route{Tool: "adj", Args: []string{"contract"}, Prefix: true, Stdout: `{"contract":"adj-json v1","version":1}`},
			clitest.Route{Tool: "adj", Args: []string{"show", "12"}, Prefix: true, Stdout: citedShow12})
	})
	h.deps.Adj = adjcli.Client{Bin: h.fake.Bin("adj")}
	requireState(t, h.start(), runrec.StateAwaitingApproval)
	for _, body := range citedBodies(t, h, RolePart)[RolePart] {
		want := "When you write text that cites a record listed here as decided, do not mark it proposed; it is decided.\n\nThis check is advisory and does not block the run."
		if !strings.HasSuffix(strings.TrimSpace(body), want) {
			t.Errorf("part section lacks reminder followed by advisory:\n%s", body)
		}
	}
}

func TestCitedDecisionsBriefNumber(t *testing.T) {
	h, _ := citedHarness(t, "Because (adj 12).", true, citedRoutes)
	requireState(t, h.start(), runrec.StateAwaitingApproval)
	for role, bodies := range citedBodies(t, h, RoleImplementer, RoleReviewer, RoleGate) {
		for _, body := range bodies {
			for _, want := range []string{"adj 12", "Corrections edit the entry", "Decision: Edit the entry in place", "Rationale: One file per slice"} {
				if !strings.Contains(body, want) {
					t.Errorf("%s brief section lacks %q:\n%s", role, want, body)
				}
			}
		}
	}
	reads := citedAdjReads(h)
	if len(reads) == 0 {
		t.Fatal("no adj read")
	}
	for _, args := range reads {
		if n := len(args); n < 2 || args[n-2] != "--root" || args[n-1] != h.P {
			t.Errorf("adj read not rooted at the main checkout: %v", args)
		}
	}
}

func TestCitedDecisionsBriefKey(t *testing.T) {
	h, _ := citedHarness(t, "Because [changelog.correct-entry].", true, citedRoutes)
	requireState(t, h.start(), runrec.StateAwaitingApproval)
	for role, bodies := range citedBodies(t, h, RoleImplementer, RoleReviewer, RoleGate) {
		for _, body := range bodies {
			for _, want := range []string{"changelog.correct-entry", "adj 12", "Decision: Edit the entry in place"} {
				if !strings.Contains(body, want) {
					t.Errorf("%s brief section lacks %q:\n%s", role, want, body)
				}
			}
		}
	}
	for _, args := range citedAdjReads(h) {
		if n := len(args); n < 2 || args[n-1] != h.P {
			t.Errorf("adj read not rooted at the main checkout: %v", args)
		}
	}
}

func TestCitedDecisionsBriefEarlierReport(t *testing.T) {
	h, _ := citedHarness(t, "Because.", true, citedRoutes)
	h.runner.script = func(req Request, _ int) (Result, error) {
		res := defaultResult(req)
		if req.Role == RoleImplementer {
			res.Report = "Diff stat. Per adj 12.\n\nTests: 12 passed, 0 failed\n\n## Owner needed\n\nnone\n"
		}
		return res, nil
	}
	requireState(t, h.start(), runrec.StateAwaitingApproval)
	bodies := citedBodies(t, h, RoleImplementer, RoleReviewer, RoleGate)
	if body := bodies[RoleImplementer][0]; body != "" {
		t.Errorf("first implementer brief has cited decisions before any report: %s", body)
	}
	for _, role := range []string{RoleReviewer, RoleGate} {
		for _, body := range bodies[role] {
			for _, want := range []string{"- adj 12 ", "Decision: Edit the entry in place", "These records are cited in the slice, the owner decisions or an earlier role report. ork read them in the project's main checkout; the worktree's own copy may not hold them, so adj check in the worktree can say not found for them."} {
				if !strings.Contains(body, want) {
					t.Errorf("%s brief section lacks %q:\n%s", role, want, body)
				}
			}
		}
	}
	for _, args := range citedAdjReads(h) {
		if n := len(args); n < 2 || args[n-2] != "--root" || args[n-1] != h.P {
			t.Errorf("adj read not rooted at the main checkout: %v", args)
		}
	}
}

func TestCitedDecisionsBriefOwnerDecisions(t *testing.T) {
	h, _ := citedHarness(t, "Because.", true, citedRoutes)
	h.cfg.Decisions = citedOwner
	requireState(t, h.start(), runrec.StateAwaitingApproval)
	for role, bodies := range citedBodies(t, h, RoleImplementer, RoleReviewer, RoleGate) {
		for _, body := range bodies {
			if !strings.Contains(body, "- adj 12 ") || !strings.Contains(body, "Decision: Edit the entry in place") {
				t.Errorf("%s brief section lacks adj 12:\n%s", role, body)
			}
		}
	}
}

// S1810, adj 1207: a later owner answer for the record's key marks the record
// superseded and shows the new answer as current. An answer that cites the
// record's own id, or that repeats its decision (a new record filed from the
// answer), is not marked.
func TestCitedDecisionsMarksRecordSupersededByOwnerAnswer(t *testing.T) {
	const (
		show197  = `{"id":197,"title":"Local timeout","status":"decided","key":"testing.single-test","decision":"S301: add a step","rationale":"Keep the timer"}`
		check197 = `{"decided":[{"id":197,"key":"testing.single-test","title":"Local timeout","status":"decided","decision":"S301: add a step","rationale":"Keep the timer"}]}`
		marked   = "superseded by the owner answer below: documented-command (current)"
	)
	routes := func(P string) []clitest.Route {
		return []clitest.Route{
			{Tool: "adj", Args: []string{"show", "197", "--json", "--root", P}, Stdout: show197},
			{Tool: "adj", Args: []string{"check", "testing.single-test", "--json", "--root", P}, Stdout: check197},
		}
	}
	// Adj 197 was superseded by adj 300, which is decided with another answer.
	// The owner line still names 197, so 300 is the current answer and is not marked.
	replaced := func(P string) []clitest.Route {
		return []clitest.Route{
			{Tool: "adj", Args: []string{"show", "197", "--json", "--root", P}, Stdout: `{"id":197,"title":"Local timeout","status":"superseded","key":"testing.single-test","decision":"S301: add a step","rationale":"Keep the timer"}`},
			{Tool: "adj", Args: []string{"check", "testing.single-test", "--json", "--root", P}, Stdout: `{"decided":[{"id":300,"key":"testing.single-test","title":"Newer runner","status":"decided","decision":"documented-command","rationale":"Owner picked it"}]}`},
		}
	}
	const cites197 = "Owner decisions (2026-12-15):\nWhich runner? -> runsettings [testing.single-test, adj 197]."
	for _, tc := range []struct {
		name, decisions, want string
		routes                func(P string) []clitest.Route
		lines                 []string
	}{
		{"later answer", "Owner decisions (2026-12-15):\nWhich runner? -> documented-command [testing.single-test].", marked, routes, []string{"- adj 197 ", "Decision: S301: add a step"}},
		{"answer cites the record", cites197, "", routes, []string{"- adj 197 ", "Decision: S301: add a step"}},
		{"answer is the record decision", "Owner decisions (2026-12-15):\nWhich runner? -> S301: add a step [testing.single-test].", "", routes, []string{"- adj 197 ", "Decision: S301: add a step"}},
		{"newer record replaces the one cited", cites197, "", replaced, []string{"- adj 300 (key testing.single-test, decided)", "Decision: documented-command"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h, _ := citedHarness(t, "Because (adj 197).", true, tc.routes)
			h.cfg.Decisions = tc.decisions
			requireState(t, h.start(), runrec.StateAwaitingApproval)
			for role, bodies := range citedBodies(t, h, RoleImplementer, RoleReviewer, RoleGate) {
				for _, body := range bodies {
					for _, want := range tc.lines {
						if !strings.Contains(body, want) {
							t.Errorf("%s brief section lacks %q:\n%s", role, want, body)
						}
					}
					if tc.want == "" {
						if strings.Contains(body, "superseded by the owner answer below") {
							t.Errorf("%s brief marks a cited record superseded:\n%s", role, body)
						}
					} else if !strings.Contains(body, tc.want) {
						t.Errorf("%s brief lacks %q:\n%s", role, tc.want, body)
					}
				}
			}
		})
	}
}

func runAnswerHarness(t *testing.T, h *harness, q []runrec.Question, f []runrec.Finding) {
	t.Helper()
	e, err := New(context.Background(), h.deps, h.cfg)
	if err != nil {
		t.Fatal(err)
	}
	if err := e.run.Update(func(r *runrec.Record) { r.Questions = q; r.Findings = f }); err != nil {
		t.Fatal(err)
	}
	if err := e.Run(context.Background()); err != nil {
		t.Fatal(err)
	}
}

func TestCitedDecisionsMarksRecordSupersededByRunAnswer(t *testing.T) {
	const show197 = `{"id":197,"title":"Local timeout","status":"decided","key":"testing.single-test","decision":"S301: add a step","rationale":"Keep the timer"}`
	const check197 = `{"decided":[{"id":197,"key":"testing.single-test","title":"Local timeout","status":"decided","decision":"S301: add a step","rationale":"Keep the timer"}]}`
	routes := func(P string) []clitest.Route {
		return []clitest.Route{
			{Tool: "adj", Args: []string{"show", "197", "--json", "--root", P}, Stdout: show197},
			{Tool: "adj", Args: []string{"check", "testing.single-test", "--json", "--root", P}, Stdout: check197},
		}
	}
	at := time.Date(2026, 12, 16, 10, 0, 0, 0, time.UTC)
	ask := &runrec.OwnerQuestion{Options: []runrec.Option{{Label: "S301", Summary: "add a step"}}}
	cases := []struct {
		name string
		q    []runrec.Question
		want string
	}{
		{"different answer", []runrec.Question{{Key: "testing.single-test", Text: "Which runner?", Answer: "documented-command", AnsweredAt: at}}, "superseded by the owner answer below: documented-command (current)"},
		{"same as decision", []runrec.Question{{Key: "testing.single-test", Text: "Which runner?", Answer: "S301: add a step", AnsweredAt: at}}, ""},
		{"option expands to decision", []runrec.Question{{Key: "testing.single-test", Text: "Which runner?", Ask: ask, Answer: "1", AnsweredAt: at}}, ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			h, _ := citedHarness(t, "Because (adj 197).", true, routes)
			h.cfg.Decisions = ""
			runAnswerHarness(t, h, tc.q, nil)
			for role, bodies := range citedBodies(t, h, RoleImplementer, RoleReviewer, RoleGate) {
				for _, body := range bodies {
					if !strings.Contains(body, "- adj 197 ") || !strings.Contains(body, "Decision: S301: add a step") {
						t.Errorf("%s brief lacks adj 197 entry:\n%s", role, body)
					}
					if tc.want == "" {
						if strings.Contains(body, "superseded by the owner answer below") {
							t.Errorf("%s brief marks record:\n%s", role, body)
						}
					} else if !strings.Contains(body, tc.want) {
						t.Errorf("%s brief lacks %q:\n%s", role, tc.want, body)
					}
				}
			}
		})
	}
}

func TestNewerRecordBeatsOlderOwnerAnswer(t *testing.T) {
	mk := func(decided string) func(P string) []clitest.Route {
		return func(P string) []clitest.Route {
			return []clitest.Route{
				{Tool: "adj", Args: []string{"show", "197", "--json", "--root", P}, Stdout: fmt.Sprintf(`{"id":197,"title":"Local timeout","status":"decided","key":"testing.single-test","decision":"S301: add a step","rationale":"Keep the timer","decided_at":%q}`, decided)},
				{Tool: "adj", Args: []string{"check", "testing.single-test", "--json", "--root", P}, Stdout: fmt.Sprintf(`{"decided":[{"id":197,"key":"testing.single-test","title":"Local timeout","status":"decided","decision":"S301: add a step","rationale":"Keep the timer","decided_at":%q}]}`, decided)},
			}
		}
	}
	const decisions = "Owner decisions (2026-12-15):\nWhich runner? -> documented-command [testing.single-test]."
	at := time.Date(2026, 12, 15, 10, 0, 0, 0, time.UTC)
	// Line current, record later: no record mark; owner line marked by adj.
	h, _ := citedHarness(t, "Because (adj 197).", true, mk("2026-12-20"))
	h.cfg.Decisions = decisions
	runAnswerHarness(t, h, nil, nil)
	bodies := citedBodies(t, h, RoleImplementer)[RoleImplementer]
	if len(bodies) == 0 {
		t.Fatal("no implementer briefs")
	}
	for _, body := range bodies {
		if !strings.Contains(body, "- adj 197 ") || !strings.Contains(body, "Decision: S301: add a step") {
			t.Errorf("newer-record brief lacks adj 197 entry:\n%s", body)
		}
		if strings.Contains(body, "superseded by the owner answer below") {
			t.Errorf("newer record marked superseded:\n%s", body)
		}
	}
	for _, r := range h.runner.requests() {
		mark := "Which runner? -> documented-command [testing.single-test]. (superseded by adj 197, decided 2026-12-20)"
		if !strings.Contains(r.Brief, mark) {
			t.Errorf("%s brief lacks newer-record mark:\n%s", r.Role, r.Brief)
		}
		if strings.Contains(r.Brief, mark+" (current)") {
			t.Errorf("%s brief adds (current) to newer-record mark:\n%s", r.Role, r.Brief)
		}
	}
	// Same day: record marked as today.
	h, _ = citedHarness(t, "Because (adj 197).", true, mk("2026-12-15"))
	h.cfg.Decisions = decisions
	runAnswerHarness(t, h, nil, nil)
	found := false
	for _, body := range citedBodies(t, h, RoleImplementer)[RoleImplementer] {
		if strings.Contains(body, "superseded by the owner answer below: documented-command (current)") {
			found = true
		}
	}
	if !found {
		t.Errorf("same-day record not marked")
	}
	// Run answer older than record: no record mark.
	h, _ = citedHarness(t, "Because (adj 197).", true, mk("2026-12-20"))
	h.cfg.Decisions = ""
	runAnswerHarness(t, h, []runrec.Question{{Key: "testing.single-test", Text: "Which runner?", Answer: "documented-command", AnsweredAt: at}}, nil)
	bodies = citedBodies(t, h, RoleImplementer)[RoleImplementer]
	if len(bodies) == 0 {
		t.Fatal("no implementer briefs")
	}
	for _, body := range bodies {
		if !strings.Contains(body, "- adj 197 ") || !strings.Contains(body, "Decision: S301: add a step") {
			t.Errorf("older-run-answer brief lacks adj 197 entry:\n%s", body)
		}
		if strings.Contains(body, "superseded by the owner answer below") {
			t.Errorf("older run answer marked record:\n%s", body)
		}
	}
}

func TestCitedDecisionsBriefDedupes(t *testing.T) {
	h, raw := citedHarness(t, "Because (adj 12) [changelog.correct-entry].", true, citedRoutes)
	h.cfg.Decisions = citedOwner
	e := h.start()
	requireState(t, e, runrec.StateAwaitingApproval)
	for role, bodies := range citedBodies(t, h, RoleImplementer, RoleReviewer, RoleGate) {
		for _, body := range bodies {
			if n := citedEntries(body); n != 1 {
				t.Errorf("%s brief lists %d entries, want 1:\n%s", role, n, body)
			}
			if !strings.Contains(body, "- adj 12 (key changelog.correct-entry, decided): ") {
				t.Errorf("%s brief lacks the adj 12 entry:\n%s", role, body)
			}
		}
	}
	// One section build reads the record once, though three citations name it.
	ctx := context.Background()
	shows := func() int { return len(h.calls("adj", "show", "12")) }
	checks := func() int { return len(h.calls("adj", "check", "changelog.correct-entry")) }
	showsBefore, checksBefore := shows(), checks()
	section := e.citedDecisionsSection(ctx, []byte(raw), h.cfg.Decisions, "", e.decisionKeyChecker(ctx), false)
	if section == nil {
		t.Fatal("no section")
	}
	if n := shows() - showsBefore; n != 1 {
		t.Errorf("adj show 12 called %d times, want 1", n)
	}
	if n := checks() - checksBefore; n != 1 {
		t.Errorf("adj check of the key called %d times, want 1", n)
	}
	if n := citedEntries(section.Body); n != 1 {
		t.Errorf("section lists %d entries, want 1:\n%s", n, section.Body)
	}
}

// citedEntries counts the entry lines of a Cited decisions section body.
func citedEntries(body string) int {
	n := 0
	for _, line := range strings.Split(body, "\n") {
		if strings.HasPrefix(line, "- adj ") {
			n++
		}
	}
	return n
}

func TestCitedDecisionsBriefOrdersByID(t *testing.T) {
	h, _ := citedHarness(t, "Because (adj 20) and (adj 12).", true, func(P string) []clitest.Route {
		return []clitest.Route{
			{Tool: "adj", Args: []string{"show", "12", "--json", "--root", P}, Stdout: citedShow12},
			{Tool: "adj", Args: []string{"show", "20", "--json", "--root", P}, Stdout: `{"id":20,"title":"Later","status":"open"}`},
		}
	})
	requireState(t, h.start(), runrec.StateAwaitingApproval)
	for role, bodies := range citedBodies(t, h, RoleImplementer) {
		for _, body := range bodies {
			first, second := strings.Index(body, "- adj 12 "), strings.Index(body, "- adj 20 ")
			if first < 0 || second < 0 || first > second {
				t.Errorf("%s brief entries not in id order:\n%s", role, body)
			}
		}
	}
}

func TestCitedDecisionsBriefOpenRecord(t *testing.T) {
	h, _ := citedHarness(t, "Because (adj 12).", true, func(P string) []clitest.Route {
		return []clitest.Route{{Tool: "adj", Args: []string{"show", "12", "--json", "--root", P},
			Stdout: `{"id":12,"title":"Which entry","status":"open","decision":"LEAK-DECISION","rationale":"LEAK-RATIONALE"}`}}
	})
	requireState(t, h.start(), runrec.StateAwaitingApproval)
	for role, bodies := range citedBodies(t, h, RoleImplementer, RoleReviewer, RoleGate) {
		for _, body := range bodies {
			if !strings.Contains(body, "- adj 12 (open): Which entry") {
				t.Errorf("%s brief section lacks the open record:\n%s", role, body)
			}
			for _, leak := range []string{"LEAK-DECISION", "LEAK-RATIONALE", "Decision:", "Rationale:"} {
				if strings.Contains(body, leak) {
					t.Errorf("%s brief section holds %q for an open record:\n%s", role, leak, body)
				}
			}
		}
	}
}

func TestCitedDecisionsBriefUnreadable(t *testing.T) {
	h, _ := citedHarness(t, "Because (adj 12).", true, func(P string) []clitest.Route {
		return []clitest.Route{{Tool: "adj", Args: []string{"show", "12", "--json", "--root", P}, Exit: 1}}
	})
	requireState(t, h.start(), runrec.StateAwaitingApproval)
	for role, bodies := range citedBodies(t, h, RoleImplementer, RoleReviewer, RoleGate) {
		for _, body := range bodies {
			if !strings.Contains(body, "Check incomplete: adj 12 could not be read") {
				t.Errorf("%s brief section lacks the notice:\n%s", role, body)
			}
			if !strings.Contains(body, "This check is advisory and does not block the run.") {
				t.Errorf("%s brief section lacks the advisory line:\n%s", role, body)
			}
		}
	}
}

func TestCitedDecisionsBriefAbsentRecord(t *testing.T) {
	h, _ := citedHarness(t, "Because (adj 12).", true, func(P string) []clitest.Route {
		return []clitest.Route{{Tool: "adj", Args: []string{"show", "12", "--json", "--root", P}, Exit: 1, Stdout: `{"error":{"code":"not_found","message":"record not found: id 12","command":"show"}}`}}
	})
	requireState(t, h.start(), runrec.StateAwaitingApproval)
	for role, bodies := range citedBodies(t, h, RoleImplementer, RoleReviewer, RoleGate) {
		for _, body := range bodies {
			if !strings.Contains(body, "- adj 12: not found in this project's decision log") {
				t.Errorf("%s brief section lacks not-found line:\n%s", role, body)
			}
			if strings.Contains(body, "Check incomplete") {
				t.Errorf("%s brief section has Check incomplete for an absent record:\n%s", role, body)
			}
			if !strings.Contains(body, "This check is advisory and does not block the run.") {
				t.Errorf("%s brief section lacks the advisory line:\n%s", role, body)
			}
		}
	}
}

func TestCitedDecisionsBriefNoAdj(t *testing.T) {
	h, _ := citedHarness(t, "Because (adj 12) [changelog.correct-entry].", false, citedRoutes)
	h.cfg.Decisions = citedOwner
	requireState(t, h.start(), runrec.StateAwaitingApproval)
	for role, bodies := range citedBodies(t, h, RoleImplementer, RoleReviewer) {
		for _, body := range bodies {
			if body != "" {
				t.Errorf("%s brief has a cited decisions section with adj off:\n%s", role, body)
			}
		}
	}
	for _, req := range h.runner.requests() {
		if strings.Contains(req.Brief, "Cited decisions") {
			t.Errorf("%s brief names the section with adj off", req.Role)
		}
	}
	if n := len(h.fake.CallsTo("adj")); n != 0 {
		t.Fatalf("%d adj calls with adj off", n)
	}
}

// TestCitedDecisionsBriefSkipsBacktickedIDs verifies that an adj id appearing
// only inside backticked spans in the slice text is not read (S1061, adj 989).
func TestCitedDecisionsBriefSkipsBacktickedIDs(t *testing.T) {
	h, _ := citedHarness(t, "Fake route `adj 46`; see adj 12.", true, citedRoutes)
	requireState(t, h.start(), runrec.StateAwaitingApproval)
	for _, body := range citedBodies(t, h, RoleImplementer)[RoleImplementer] {
		if body == "" {
			continue
		}
		if strings.Contains(body, "adj 46") {
			t.Errorf("implementer brief lists adj 46, should not (backticked):\n%s", body)
		}
		if !strings.Contains(body, "- adj 12 ") {
			t.Errorf("implementer brief lacks adj 12:\n%s", body)
		}
	}
	// The decision paths section of each reviewer brief still reads every id of
	// the slice, as the slice leaves it unchanged (Not in this slice). Any other
	// read of 46 comes from the Cited decisions section.
	reviewers := 0
	for _, req := range h.runner.requests() {
		if req.Role == RoleReviewer {
			reviewers++
		}
	}
	reads := 0
	for _, args := range citedAdjReads(h) {
		if len(args) >= 2 && args[0] == "show" && args[1] == "46" {
			reads++
		}
	}
	if reads != reviewers {
		t.Errorf("adj show 46 called %d times, want %d (one per reviewer brief, from decision paths only): %v", reads, reviewers, citedAdjReads(h))
	}
}

func TestCitedDecisionsBriefSkipsDatesAndCodeNames(t *testing.T) {
	h, _ := citedHarness(t, "decision 2026-11-17 and adj 12; call `e.stop` in `a.go`.", true, citedRoutes)
	requireState(t, h.start(), runrec.StateAwaitingApproval)
	for _, body := range citedBodies(t, h, RoleImplementer)[RoleImplementer] {
		if !strings.Contains(body, "- adj 12 ") {
			t.Errorf("implementer brief lacks adj 12:\n%s", body)
		}
		if strings.Contains(body, "could not be read") {
			t.Errorf("implementer brief has an unreadable line:\n%s", body)
		}
	}
	for _, args := range citedAdjReads(h) {
		if len(args) < 2 {
			continue
		}
		switch {
		case args[0] == "show" && args[1] == "2026":
			t.Errorf("adj read a date as a record: %v", args)
		case args[0] == "check" && (args[1] == "e.stop" || args[1] == "a.go"):
			t.Errorf("adj checked a code name as a key: %v", args)
		}
	}
}

func TestCitedDecisionsBriefNoCitations(t *testing.T) {
	h, _ := citedHarness(t, "Because.", true, citedRoutes)
	requireState(t, h.start(), runrec.StateAwaitingApproval)
	for role, bodies := range citedBodies(t, h, RoleImplementer, RoleReviewer) {
		for _, body := range bodies {
			if body != "" {
				t.Errorf("%s brief has a cited decisions section without citations:\n%s", role, body)
			}
		}
	}
	for _, req := range h.runner.requests() {
		if strings.Contains(req.Brief, "Cited decisions") {
			t.Errorf("%s brief names the section without citations", req.Role)
		}
	}
	if reads := citedAdjReads(h); len(reads) != 0 {
		t.Fatalf("adj reads without citations: %v", reads)
	}
}

const supersededIntro = "These docs lines cite a superseded decision that this slice cites, or a slice in its refs (S1651, adj 1112). Check that each still holds after this slice; rewrite a line that states the old decision."

// supersededHarness starts a harness whose slice cites adj 797, which adj
// answers with status and refs. docs maps a path under the worktree to its text.
func supersededHarness(t *testing.T, status, refs string, docs map[string]string) *harness {
	t.Helper()
	h := supersededCited(t, "Because (adj 797).", func(P string) []clitest.Route {
		show := fmt.Sprintf(`{"id":797,"title":"When does the hold start","status":%q,"key":"selfhost.rebuild-hold-timing","refs":%s}`, status, refs)
		return []clitest.Route{{Tool: "adj", Args: []string{"show", "797", "--json", "--root", P}, Stdout: show}}
	})
	writeDocs(t, h, docs)
	requireState(t, h.start(), runrec.StateAwaitingApproval)
	return h
}

// supersededCited is citedHarness with a worktree that already exists, so the
// docs files written into it are read.
func supersededCited(t *testing.T, why string, adjRoutes func(P string) []clitest.Route) *harness {
	t.Helper()
	h, _ := citedHarness(t, why, true, func(P string) []clitest.Route {
		return append(presentWorktreeRoutes(P, filepath.Join(P, ".worktrees", item)), adjRoutes(P)...)
	})
	h.mkWorktree()
	return h
}

func writeDocs(t *testing.T, h *harness, docs map[string]string) {
	t.Helper()
	for path, text := range docs {
		full := filepath.Join(h.W, filepath.FromSlash(path))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

// supersededBodies returns the Superseded citations section body of each brief
// ("" when it has none), keyed by role.
func supersededBodies(t *testing.T, h *harness, roles ...string) map[string][]string {
	t.Helper()
	out := map[string][]string{}
	for _, req := range h.runner.requests() {
		body := ""
		if _, rest, ok := strings.Cut(req.Brief, "## Superseded citations\n\n"); ok {
			body, _, _ = strings.Cut(rest, "\n## ")
		}
		out[req.Role] = append(out[req.Role], strings.TrimRight(body, "\n"))
	}
	for _, role := range roles {
		if len(out[role]) == 0 {
			t.Fatalf("role %s did not run: %v", role, h.runner.roles())
		}
	}
	return out
}

const supersededGuide = "# Guide\n" +
	"The hold starts after the build (adj 797).\n" +
	"Build-first timing came from S777.\n" +
	"Another slice, S7770, is not it.\n" +
	"Nor is adj 7970.\n"

func TestSupersededCitationsListDocsLines(t *testing.T) {
	h := supersededHarness(t, "superseded", `["S777"]`, map[string]string{
		"docs/guide.md": supersededGuide,
		// Only .md files under docs/ are read.
		"docs/notes.txt": "adj 797 in a text file\n",
		"README.md":      "adj 797 outside docs\n",
	})
	want := supersededIntro + "\n\n" +
		"docs/guide.md:2: The hold starts after the build (adj 797).\n" +
		"docs/guide.md:3: Build-first timing came from S777."
	for role, bodies := range supersededBodies(t, h, RoleImplementer, RoleReviewer) {
		if role != RoleImplementer && role != RoleReviewer {
			continue
		}
		for _, body := range bodies {
			if body != want {
				t.Errorf("%s section =\n%s\nwant\n%s", role, body, want)
			}
		}
	}
}

func TestSupersededCitationsOrderByPathThenLine(t *testing.T) {
	h := supersededHarness(t, "superseded", `["S777"]`, map[string]string{
		"docs/b.md":     "x\nS777 in b\n",
		"docs/a/z.md":   "adj 797 in a/z\n",
		"docs/a-b.md":   "S777 in a-b\n",
		"docs/guide.md": "adj 797 first\nS777 second\n",
	})
	want := supersededIntro + "\n\n" +
		"docs/a-b.md:1: S777 in a-b\n" +
		"docs/a/z.md:1: adj 797 in a/z\n" +
		"docs/b.md:2: S777 in b\n" +
		"docs/guide.md:1: adj 797 first\n" +
		"docs/guide.md:2: S777 second"
	for _, body := range supersededBodies(t, h, RoleImplementer)[RoleImplementer] {
		if body != want {
			t.Errorf("section =\n%s\nwant\n%s", body, want)
		}
	}
}

func TestSupersededCitationsCutLongLines(t *testing.T) {
	long := "  adj 797 " + strings.Repeat("é", 300) + "  "
	h := supersededHarness(t, "superseded", `[]`, map[string]string{"docs/guide.md": long + "\n"})
	want := "docs/guide.md:1: " + string([]rune("adj 797 " + strings.Repeat("é", 300))[:160])
	for _, body := range supersededBodies(t, h, RoleImplementer)[RoleImplementer] {
		if !strings.HasSuffix(body, want) {
			t.Errorf("section does not end with the line cut to 160 characters:\n%s", body)
		}
	}
}

// ork:passes-on-base
// A decided record lists nothing: the test asserts that no section appears.
func TestSupersededCitationsOmittedWhenNothingIsSuperseded(t *testing.T) {
	h := supersededHarness(t, "decided", `["S777"]`, map[string]string{"docs/guide.md": supersededGuide})
	for role, bodies := range supersededBodies(t, h, RoleImplementer, RoleReviewer, RoleGate) {
		for _, body := range bodies {
			if body != "" {
				t.Errorf("%s brief has a superseded citations section:\n%s", role, body)
			}
		}
	}
	for _, req := range h.runner.requests() {
		if strings.Contains(req.Brief, "Superseded citations") {
			t.Errorf("%s brief names the section", req.Role)
		}
	}
}

// ork:passes-on-base
// Guards against a section with an intro and no lines.
func TestSupersededCitationsOmittedWhenNoLineMatches(t *testing.T) {
	h := supersededHarness(t, "superseded", `["S777"]`, map[string]string{"docs/guide.md": "Nothing here.\nadj 7970 and S7770.\n"})
	for _, req := range h.runner.requests() {
		if strings.Contains(req.Brief, "Superseded citations") {
			t.Errorf("%s brief names the section", req.Role)
		}
	}
}

func TestSupersededCitationsOnlyForImplementerAndReviewer(t *testing.T) {
	h := supersededHarness(t, "superseded", `["S777"]`, map[string]string{"docs/guide.md": supersededGuide})
	bodies := supersededBodies(t, h, RoleImplementer, RoleReviewer, RoleGate)
	for _, role := range []string{RoleImplementer, RoleReviewer} {
		for _, body := range bodies[role] {
			if body == "" {
				t.Errorf("%s brief lacks the section", role)
			}
		}
	}
	for _, body := range bodies[RoleGate] {
		if body != "" {
			t.Errorf("gate brief has a superseded citations section:\n%s", body)
		}
	}
	for _, req := range h.runner.requests() {
		if req.Role == RoleGate && strings.Contains(req.Brief, "Superseded citations") {
			t.Errorf("gate brief names the section")
		}
	}
}

func TestSupersededCitationsCapAt40Lines(t *testing.T) {
	var guide strings.Builder
	for i := 1; i <= 45; i++ {
		fmt.Fprintf(&guide, "Line %d cites adj 797.\n", i)
	}
	h := supersededHarness(t, "superseded", `["S777"]`, map[string]string{"docs/guide.md": guide.String()})
	for _, body := range supersededBodies(t, h, RoleImplementer, RoleReviewer)[RoleImplementer] {
		listed := 0
		for _, line := range strings.Split(body, "\n") {
			if strings.HasPrefix(line, "docs/guide.md:") {
				listed++
			}
		}
		if listed != 40 {
			t.Errorf("%d lines listed, want 40:\n%s", listed, body)
		}
		if !strings.HasSuffix(body, "\n5 more lines are not listed; search docs/ for adj 797 and S777.") {
			t.Errorf("section lacks the count line:\n%s", body)
		}
		if !strings.Contains(body, "docs/guide.md:40: Line 40 cites adj 797.") || strings.Contains(body, "docs/guide.md:41:") {
			t.Errorf("section does not stop after line 40:\n%s", body)
		}
	}
}

func TestSupersededCitationsSkipTheSliceItself(t *testing.T) {
	h := supersededHarness(t, "superseded", `["S777", "`+item+`"]`, map[string]string{
		"docs/guide.md": "adj 797 here\nS777 here\n" + item + " is this run\n",
	})
	want := supersededIntro + "\n\n" +
		"docs/guide.md:1: adj 797 here\n" +
		"docs/guide.md:2: S777 here"
	for _, body := range supersededBodies(t, h, RoleImplementer, RoleReviewer)[RoleImplementer] {
		if body != want {
			t.Errorf("section =\n%s\nwant\n%s", body, want)
		}
	}
}

// TestSupersededCitationsReadKeyOnlyRecordByID covers a record the slice cites
// only by key: the check answer lacks its refs, so ork reads it by id.
func TestSupersededCitationsReadKeyOnlyRecordByID(t *testing.T) {
	h := supersededCited(t, "Because [selfhost.rebuild-hold-timing].", func(P string) []clitest.Route {
		rec := `{"id":797,"title":"When","status":"superseded","key":"selfhost.rebuild-hold-timing"}`
		return []clitest.Route{
			{Tool: "adj", Args: []string{"check", "selfhost.rebuild-hold-timing", "--json", "--root", P}, Stdout: `{"closed":[` + rec + `]}`},
			{Tool: "adj", Args: []string{"show", "797", "--json", "--root", P}, Stdout: `{"id":797,"title":"When","status":"superseded","key":"selfhost.rebuild-hold-timing","refs":["S777"]}`},
		}
	})
	writeDocs(t, h, map[string]string{"docs/guide.md": "S777 timing\n"})
	requireState(t, h.start(), runrec.StateAwaitingApproval)
	for _, body := range supersededBodies(t, h, RoleImplementer)[RoleImplementer] {
		if !strings.HasSuffix(body, "docs/guide.md:1: S777 timing") {
			t.Errorf("section lacks the S777 line:\n%s", body)
		}
	}
}

// TestSpecCitedDecisionsKeepsTheBriefIntro pins the brief output S835 leaves
// unchanged: the brief section keeps specCiteIntro and the advisory line.
func TestSpecCitedDecisionsKeepsTheBriefIntro(t *testing.T) {
	check, show, _, _ := citeKeysFakes(map[string]*adjcli.Record{"changelog.correct-entry": citeKeysEntry})
	sec := SpecCitedDecisions(citeKeysSlice(t, "See `changelog.correct-entry` (adj 12)."), check, show)
	if sec == nil {
		t.Fatal("no section")
	}
	if !strings.HasPrefix(sec.Body, "These lines are the status of every adj key this slice cites. The section text is in the Slice JSON above.") {
		t.Fatalf("body does not open with the brief intro:\n%s", sec.Body)
	}
	if !strings.HasSuffix(sec.Body, "This check is advisory and does not block the run.") {
		t.Fatalf("body does not end with the advisory line:\n%s", sec.Body)
	}
}
