// SPDX-License-Identifier: GPL-3.0-or-later

package engine

import (
	"context"
	"strings"
	"testing"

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
