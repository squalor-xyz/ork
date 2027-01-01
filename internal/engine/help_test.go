// SPDX-License-Identifier: GPL-3.0-or-later

package engine

import (
	"context"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/squalor-xyz/ork/internal/runrec"
)

const (
	helpQ = "Which function parses the flag?"
	// helpAsk is the report of a local role that asks for help and nothing else.
	helpAsk = "## Help needed\n\n" + helpQ + "\n\n## Owner needed\n\nnone\n"
	// offerTitle is the title line of the brief section that offers help.
	offerTitle = "## Help\n\n"
)

var helpAnswer = Result{Exit: ExitOK, Session: "sess-help", Report: "Use parseFlag in a.go."}

// askingScript answers the first asks local implementer rounds with a help
// request, and every help round with helper. Every other round is a good one.
func askingScript(asks int, helper Result) func(Request, int) (Result, error) {
	var mu sync.Mutex
	asked := 0
	return func(req Request, _ int) (Result, error) {
		switch {
		case req.Role == RoleHelp:
			return helper, nil
		case req.Role == RoleImplementer && IsLocalVendor(req.Vendor):
			mu.Lock()
			defer mu.Unlock()
			if asked < asks {
				asked++
				return Result{Exit: ExitOK, Session: "sess-ask", Report: helpAsk}, nil
			}
		}
		return Result{}, nil
	}
}

// helpStep is the id of the helper's ledger step and its start call. The fake
// slicer numbers the step calls, so the id is the call's position.
func helpStep(t *testing.T, h *harness) (string, stepCall) {
	t.Helper()
	for i, s := range h.steps() {
		if s.Phase == "start" && s.Model == "haiku" {
			return strconv.Itoa(i + 1), s
		}
	}
	t.Fatalf("no ledger step for the helper: %+v", h.steps())
	return "", stepCall{}
}

func TestHelpQuestionReadsTheHelpSection(t *testing.T) {
	for _, tc := range []struct{ name, text, want string }{
		{"question", helpAsk, helpQ},
		{"none", "## Help needed\n\nnone\n\n## Owner needed\n\nnone\n", ""},
		{"none with a period", "## Help needed\n\nNone.\n\n## Owner needed\n\nnone\n", ""},
		{"no section", implReport, ""},
		{"the owner question wins", "## Help needed\n\n" + helpQ + "\n\n## Owner needed\n\nQuestion: Which format?\nOptions:\n1. [change] json: write JSON\n2. [keep] text: keep text\nRecommend: 2 - it is there\n", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := helpQuestion(tc.text); got != tc.want {
				t.Fatalf("helpQuestion = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestLocalHelpAnswerFeedsTheSameRound(t *testing.T) {
	h := newHarness(t)
	h.cfg.Lineup[RoleImplementer] = []runrec.LineupEntry{localRow}
	h.runner.script = askingScript(1, helpAnswer)
	rec := requireState(t, h.start(), runrec.StateAwaitingApproval)
	if rec.Round != 1 {
		t.Fatalf("round %d, want 1", rec.Round)
	}
	want := []runrec.RoleRecord{
		{Role: RoleImplementer, Vendor: "claude-local", Model: "qwen", Effort: "low", Round: 1},
		{Role: RoleHelp, Vendor: "claude", Model: "haiku", Effort: "high", Round: 1},
		{Role: RoleImplementer, Vendor: "claude-local", Model: "qwen", Effort: "low", Round: 1},
	}
	for i, w := range want {
		if i >= len(rec.Roles) {
			t.Fatalf("%d role records, want at least %d: %+v", len(rec.Roles), len(want), rec.Roles)
		}
		got := rec.Roles[i]
		if got.Role != w.Role || got.Vendor != w.Vendor || got.Model != w.Model || got.Effort != w.Effort || got.Round != w.Round || got.Exit != string(ExitOK) {
			t.Fatalf("role record %d = %+v, want %+v with exit ok", i, got, w)
		}
	}
	if rec.Roles[2].Report != "implementer-1-attempt-2.md" || rec.Roles[2].ShapeRetry != nil {
		t.Errorf("second local record %+v, want the attempt 2 report and no shape retry", rec.Roles[2])
	}
	reqs := h.runner.requests()
	help, second := reqs[1], reqs[2]
	if help.Role != RoleHelp || !help.ReadOnly || !strings.HasPrefix(help.Brief, "Role: help.") || !strings.Contains(help.Brief, "## Question\n\n"+helpQ) {
		t.Errorf("help request read-only %v, brief:\n%s", help.ReadOnly, help.Brief)
	}
	for _, part := range []string{"## Help answer\n\n", helpQ, helpAnswer.Report} {
		if !strings.Contains(second.Brief, part) {
			t.Errorf("second implementer brief lacks %q", part)
		}
	}
	if strings.Contains(second.Brief, offerTitle) || strings.Contains(second.Brief, "## Help needed") {
		t.Errorf("second implementer brief offers help again:\n%s", second.Brief)
	}
	id, start := helpStep(t, h)
	if start.Role != "implementer" {
		t.Errorf("help step %s has ledger role %q, want the implementer's", id, start.Role)
	}
}

// The helper's report is an answer for the local role: ork neither judges its
// shape nor routes a question in it to the owner.
func TestLocalHelpReportAsksNoOne(t *testing.T) {
	h := newHarness(t)
	h.cfg.Lineup[RoleImplementer] = []runrec.LineupEntry{localRow}
	answer := helpAnswer
	answer.Report = "Which file?\n\n## Owner needed\n\nQuestion: Which format?\nOptions:\n1. [change] json: write JSON\n2. [keep] text: keep text\nRecommend: 2 - it is there\n"
	h.runner.script = askingScript(1, answer)
	rec := requireState(t, h.start(), runrec.StateAwaitingApproval)
	if len(rec.Questions) != 0 {
		t.Errorf("the helper's question reached the owner: %+v", rec.Questions)
	}
	if got := rec.Roles[1]; got.Role != RoleHelp || got.ShapeRetry != nil {
		t.Errorf("help record %+v, want no shape retry", got)
	}
}

func TestLocalHelpIsOfferedOnlyToLocalRows(t *testing.T) {
	full := "Diff stat.\n\nTests: 12 passed, 0 failed\n\n## Help needed\n\n" + helpQ + "\n\n## Owner needed\n\nnone\n"
	for _, tc := range []struct {
		name    string
		row     runrec.LineupEntry
		offered bool
	}{
		{"claude-local", localRow, true},
		{"codex-local", runrec.LineupEntry{Vendor: "codex-local", Model: "qwen", Effort: "low"}, true},
		{"claude sonnet", cloudRow, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := newHarness(t)
			h.cfg.Lineup[RoleImplementer] = []runrec.LineupEntry{tc.row}
			h.runner.script = func(req Request, n int) (Result, error) {
				if req.Role == RoleImplementer && n == 0 {
					return Result{Exit: ExitOK, Session: "sess-ask", Report: full}, nil
				}
				if req.Role == RoleHelp {
					return helpAnswer, nil
				}
				return Result{}, nil
			}
			requireState(t, h.start(), runrec.StateAwaitingApproval)
			brief := implementerRequests(h)[0].Brief
			if got := strings.Contains(brief, offerTitle) && strings.Contains(brief, "## Help needed"); got != tc.offered {
				t.Errorf("first brief holds the help instructions: %v, want %v", got, tc.offered)
			}
			if !tc.offered && strings.Contains(brief, "## Help needed") {
				t.Error("a cloud brief names the help section")
			}
			want := 0
			if tc.offered {
				want = 1
			}
			if got := len(requestsOf(h, RoleHelp)); got != want {
				t.Errorf("%d help requests, want %d", got, want)
			}
		})
	}
}

func TestLocalSecondHelpRequestFallsBack(t *testing.T) {
	h := newHarness(t)
	h.cfg.Lineup[RoleImplementer] = []runrec.LineupEntry{localRow, cloudRow}
	h.runner.script = askingScript(2, helpAnswer)
	rec := requireState(t, h.start(), runrec.StateAwaitingApproval)
	want := []struct {
		role, vendor string
		exit         ExitClass
	}{
		{RoleImplementer, "claude-local", ExitOK},
		{RoleHelp, "claude", ExitOK},
		{RoleImplementer, "claude-local", ExitError},
		{RoleImplementer, "claude", ExitOK},
	}
	for i, w := range want {
		if i >= len(rec.Roles) {
			t.Fatalf("%d role records, want at least %d: %+v", len(rec.Roles), len(want), rec.Roles)
		}
		got := rec.Roles[i]
		if got.Role != w.role || got.Vendor != w.vendor || got.Exit != string(w.exit) || got.Round != 1 {
			t.Fatalf("role record %d = %+v, want %+v in round 1", i, got, w)
		}
	}
	if !strings.Contains(rec.Roles[2].Reason, "local role asked for help again") {
		t.Errorf("second local reason %q", rec.Roles[2].Reason)
	}
	if got := len(requestsOf(h, RoleHelp)); got != 1 {
		t.Errorf("%d help requests, want 1", got)
	}
}

// A second local row sees the question the helper answered, not the later one
// that ended the first row and that no one answered.
func TestLocalHelpAnswerKeepsItsOwnQuestion(t *testing.T) {
	h := newHarness(t)
	second := runrec.LineupEntry{Vendor: "codex-local", Model: "qwen", Effort: "low"}
	h.cfg.Lineup[RoleImplementer] = []runrec.LineupEntry{localRow, second, cloudRow}
	var mu sync.Mutex
	asked := 0
	h.runner.script = func(req Request, _ int) (Result, error) {
		mu.Lock()
		defer mu.Unlock()
		switch {
		case req.Role == RoleHelp:
			return helpAnswer, nil
		case req.Role == RoleImplementer && req.Vendor == "claude-local" && asked < 2:
			report := helpAsk
			if asked++; asked > 1 {
				report = "## Help needed\n\nWhere is the second thing?\n\n## Owner needed\n\nnone\n"
			}
			return Result{Exit: ExitOK, Session: "sess-ask", Report: report}, nil
		}
		return Result{}, nil
	}
	requireState(t, h.start(), runrec.StateAwaitingApproval)
	impl := implementerRequests(h)
	if len(impl) != 3 || impl[2].Vendor != "codex-local" {
		t.Fatalf("requests %v, want the third implementer on codex-local", h.runner.roles())
	}
	brief := impl[2].Brief
	if !strings.Contains(brief, "## Help answer\n\n") || !strings.Contains(brief, helpQ) || strings.Contains(brief, "Where is the second thing?") {
		_, sections, _ := strings.Cut(brief, "## Help answer")
		t.Errorf("the second local row's help section does not hold the answered question:%s", sections)
	}
}

func TestLocalHelpFailureRerunsTheLocalRound(t *testing.T) {
	for _, tc := range []struct {
		name   string
		helper Result
		phase  string // how the helper's ledger step ends
		out    bool   // claude is marked out
	}{
		{"error", Result{Exit: ExitError}, "fail", false},
		{"ok with an empty report", Result{Exit: ExitOK, Session: "sess-help"}, "done", false},
		{"rate limited", Result{Exit: ExitRateLimited, Reason: "slow down"}, "fail", true},
		{"connection lost", Result{Exit: ExitConnection, Session: "sess-help"}, "fail", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := newHarness(t)
			h.deps.Vendors = NewVendors(nil).WithClock(h.deps.Now)
			h.cfg.Lineup[RoleImplementer] = []runrec.LineupEntry{localRow}
			h.runner.script = askingScript(1, tc.helper)
			rec := requireState(t, h.start(), runrec.StateAwaitingApproval)
			impl := implementerRequests(h)
			if len(impl) != 2 || impl[1].Vendor != "claude-local" || len(requestsOf(h, RoleHelp)) != 1 {
				t.Fatalf("requests %v, want one help round and then claude-local again", h.runner.roles())
			}
			if !strings.Contains(impl[1].Brief, "## Help answer\n\n") || !strings.Contains(impl[1].Brief, "No answer is available") {
				t.Errorf("second local brief does not say that no answer is available:\n%s", impl[1].Brief)
			}
			id, _ := helpStep(t, h)
			var phase string
			for _, s := range h.steps() {
				if s.Step == id && s.Phase != "start" {
					phase = s.Phase
				}
			}
			if phase != tc.phase {
				t.Errorf("help step ended %q, want %q", phase, tc.phase)
			}
			if got := h.deps.Vendors.IsOut("claude"); got != tc.out {
				t.Errorf("claude out: %v, want %v", got, tc.out)
			}
			if rec.Pending != nil {
				t.Errorf("pending %+v, want none", rec.Pending)
			}
		})
	}
}

// A hung helper pauses the run with its own role on the pending slot. The local
// round that runs after the retry clears it, so a later bad report shape pauses
// the run as it does without a helper.
func TestLocalHelpHungHelperThenBadShapePauses(t *testing.T) {
	var mu sync.Mutex
	reports := 0
	blocked := blockUntilKilled(make(chan struct{}))
	hr := &hangRunner{silent: onlyRole(RoleHelp, RoleImplementer), script: func(ctx context.Context, req Request) (Result, error) {
		if req.Role == RoleHelp {
			return blocked(ctx, req)
		}
		mu.Lock()
		defer mu.Unlock()
		res := defaultResult(req)
		// The first report asks for help. The bad ones stop after a few, so a
		// run that never pauses still ends.
		switch reports++; {
		case reports == 1:
			res.Report = helpAsk
		case reports < 6:
			res.Report = "bad shape\n\n## Owner needed\n\nnone\n"
		}
		return res, nil
	}}
	h := hungHarness(t, testHungAfter, hr)
	h.cfg.Lineup[RoleImplementer] = []runrec.LineupEntry{localRow}
	e := h.start()
	if rec := requireState(t, e, runrec.StatePaused); rec.Pending.Kind != runrec.PendingLost {
		t.Fatalf("pending %+v, want the hung helper's lost pause", rec.Pending)
	}
	if err := e.Retry(context.Background()); err != nil {
		t.Fatal(err)
	}
	var impl []Request
	for _, req := range hr.requests() {
		if req.Role == RoleImplementer {
			impl = append(impl, req)
		}
	}
	if len(impl) != 3 {
		t.Fatalf("%d implementer requests, want 3: the ask, the rerun and one shape retry", len(impl))
	}
	for _, part := range []string{"## Earlier process lost", "No answer is available"} {
		if !strings.Contains(impl[1].Brief, part) {
			t.Errorf("the rerun after the retry lacks %q", part)
		}
	}
	if !strings.Contains(impl[2].Brief, "## Report shape") {
		t.Error("the shape retry brief lacks the shape section")
	}
	if rec := requireState(t, e, runrec.StatePaused); rec.Pending.Kind != runrec.PendingShape {
		t.Errorf("pending %+v, want a shape pause", rec.Pending)
	}
}

func TestLocalHelpIsSkippedWhenClaudeIsOut(t *testing.T) {
	h := newHarness(t)
	h.deps.Vendors = NewVendors(nil).WithClock(h.deps.Now)
	h.deps.Vendors.MarkOut("claude", "out of credits", h.deps.Now())
	h.cfg.Lineup[RoleImplementer] = []runrec.LineupEntry{localRow}
	h.runner.script = askingScript(1, helpAnswer)
	rec := requireState(t, h.start(), runrec.StateStopped)
	if !strings.Contains(rec.Reason, "local role asked for help and claude is out") {
		t.Errorf("stop reason %q", rec.Reason)
	}
	if got := len(requestsOf(h, RoleHelp)); got != 0 {
		t.Errorf("%d help requests, want 0", got)
	}
}

// A fix round is another round, so it has its own help.
func TestLocalHelpIsCountedPerRound(t *testing.T) {
	h := newHarness(t)
	h.cfg.Lineup[RoleImplementer] = []runrec.LineupEntry{localRow}
	var mu sync.Mutex
	asked := map[int]bool{}
	reviews := 0
	h.runner.script = func(req Request, _ int) (Result, error) {
		mu.Lock()
		defer mu.Unlock()
		switch {
		case req.Role == RoleHelp:
			return helpAnswer, nil
		case req.Role == RoleImplementer && !asked[req.Round]:
			asked[req.Round] = true
			return Result{Exit: ExitOK, Session: "sess-ask", Report: helpAsk}, nil
		case req.Role == RoleReviewer:
			if reviews++; reviews == 1 {
				return Result{Exit: ExitOK, Session: "sess-reviewer", Report: findingsReview("1. engine.go:42 drops the error.")}, nil
			}
		}
		return Result{}, nil
	}
	requireState(t, h.start(), runrec.StateAwaitingApproval)
	var rounds []int
	for _, r := range requestsOf(h, RoleHelp) {
		rounds = append(rounds, r.Round)
	}
	if len(rounds) != 2 || rounds[0] != 1 || rounds[1] != 2 {
		t.Fatalf("help rounds %v, want 1 and 2 (requests %v)", rounds, h.runner.roles())
	}
}

// Each part of a split run has its own help, and its helper's step is under the
// lead's. P3 shares a file with P1, so it starts after P1 has used its help.
func TestLocalHelpIsCountedPerPart(t *testing.T) {
	h, _ := splitHarness(t, "M", []string{partOne, partAlsoA})
	h.cfg.Lineup[RolePart] = []runrec.LineupEntry{localRow}
	split := h.runner.script
	var mu sync.Mutex
	asked := false
	h.runner.script = func(req Request, n int) (Result, error) {
		mu.Lock()
		defer mu.Unlock()
		if req.Role == RoleHelp {
			return helpAnswer, nil
		}
		if req.Role == RolePart && req.Part == "P1" && !asked {
			asked = true
			return Result{Exit: ExitOK, Session: "sess-ask", Report: helpAsk}, nil
		}
		return split(req, n)
	}
	rec := requireState(t, h.start(), runrec.StateAwaitingApproval)
	var helps []string
	for _, r := range rec.Roles {
		if r.Role == RoleHelp {
			helps = append(helps, r.Part)
		}
	}
	if len(helps) != 1 || helps[0] != "P1" {
		t.Fatalf("help records for parts %v, want P1", helps)
	}
	var third []Request
	for _, r := range requestsOf(h, RolePart) {
		if r.Part == "P3" {
			third = append(third, r)
		}
	}
	if len(third) != 1 || !strings.Contains(third[0].Brief, offerTitle) || strings.Contains(third[0].Brief, "## Help answer") {
		t.Fatalf("%d P3 requests, want one that is offered help and holds no answer", len(third))
	}
	var lead string
	for i, s := range h.steps() {
		if s.Task == item+" lead" {
			lead = strconv.Itoa(i + 1)
		}
	}
	if _, start := helpStep(t, h); lead == "" || start.Parent != lead {
		t.Errorf("help step parent %q, want the lead's step %q", start.Parent, lead)
	}
}

// A sibling part writes the shared worktree while the helper runs, so a changed
// tree is not the helper's doing and does not stop the run.
func TestLocalHelpForAPartIgnoresASiblingsChanges(t *testing.T) {
	h, _ := splitHarness(t, "M", []string{partOne, partTwo}, statusRoute("a", "b", "c", "d", "e", ""))
	h.cfg.Lineup[RolePart] = []runrec.LineupEntry{localRow}
	split := h.runner.script
	siblingIn, helperRan := make(chan struct{}), make(chan struct{})
	wait := func(c chan struct{}, what string) {
		select {
		case <-c:
		case <-time.After(meetTimeout):
			t.Errorf("timed out waiting for %s", what)
		}
	}
	var mu sync.Mutex
	asked := false
	h.runner.script = func(req Request, n int) (Result, error) {
		switch {
		case req.Role == RoleHelp:
			wait(siblingIn, "the sibling part")
			close(helperRan)
			return helpAnswer, nil
		case req.Role == RolePart && req.Part == "P2":
			close(siblingIn)
			wait(helperRan, "the helper")
		case req.Role == RolePart && req.Part == "P1":
			mu.Lock()
			first := !asked
			asked = true
			mu.Unlock()
			if first {
				return Result{Exit: ExitOK, Session: "sess-ask", Report: helpAsk}, nil
			}
		}
		return split(req, n)
	}
	requireState(t, h.start(), runrec.StateAwaitingApproval)
	if got := len(requestsOf(h, RolePart)); got != 3 {
		t.Fatalf("%d part requests, want 3", got)
	}
}

func TestSiblingPartRanSinceTheHelper(t *testing.T) {
	since := time.Date(2026, 10, 19, 16, 0, 0, 0, time.UTC)
	before, after := since.Add(-time.Second), since.Add(time.Second)
	for _, tc := range []struct {
		name string
		role runrec.RoleRecord
		want bool
	}{
		{"a sibling still running", runrec.RoleRecord{Role: RolePart, Part: "P2", StartedAt: before}, true},
		{"a sibling that ended after", runrec.RoleRecord{Role: RolePart, Part: "P2", StartedAt: before, EndedAt: after, Exit: "ok"}, true},
		{"a sibling that ended before", runrec.RoleRecord{Role: RolePart, Part: "P2", StartedAt: before, EndedAt: before, Exit: "ok"}, false},
		{"the part itself", runrec.RoleRecord{Role: RolePart, Part: "P1", StartedAt: before, EndedAt: after, Exit: "ok"}, false},
		{"a role that is no part", runrec.RoleRecord{Role: RoleHelp, Part: "P2", StartedAt: before}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := siblingPartRan(runrec.Record{Roles: []runrec.RoleRecord{tc.role}}, "P1", since); got != tc.want {
				t.Fatalf("siblingPartRan = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestLocalHelpThatChangesTheTreeStopsTheRun(t *testing.T) {
	t.Run("the implementer's helper", func(t *testing.T) {
		// git status is read once for the local handoff, then before and after
		// the helper.
		h := newHarness(t, statusRoute("", "", " M a.go\n"))
		h.cfg.Lineup[RoleImplementer] = []runrec.LineupEntry{localRow}
		h.runner.script = askingScript(1, helpAnswer)
		rec := requireState(t, h.start(), runrec.StateStopped)
		if !strings.Contains(rec.Reason, "help round 1 changed the tree") {
			t.Errorf("stop reason %q", rec.Reason)
		}
		if got := len(implementerRequests(h)); got != 1 {
			t.Errorf("%d implementer requests, want no local round after the stop", got)
		}
	})
	t.Run("a part's helper after its sibling ended", func(t *testing.T) {
		// git status is read for the lead, then the two parts' handoffs (P3 runs
		// after P1), then before and after P3's helper.
		h, _ := splitHarness(t, "M", []string{partOne, partAlsoA}, statusRoute("", "", "", "", " M a.go\n"))
		h.cfg.Lineup[RolePart] = []runrec.LineupEntry{localRow}
		split := h.runner.script
		var mu sync.Mutex
		asked := false
		h.runner.script = func(req Request, n int) (Result, error) {
			mu.Lock()
			defer mu.Unlock()
			if req.Role == RoleHelp {
				return helpAnswer, nil
			}
			if req.Role == RolePart && req.Part == "P3" && !asked {
				asked = true
				return Result{Exit: ExitOK, Session: "sess-ask", Report: helpAsk}, nil
			}
			return split(req, n)
		}
		rec := requireState(t, h.start(), runrec.StateStopped)
		if !strings.Contains(rec.Reason, "help round 1 changed the tree") {
			t.Errorf("stop reason %q", rec.Reason)
		}
	})
}

// The helper belongs to the round that already passed the budget check, and the
// local round that follows it keeps that round's budget grant.
func TestLocalHelpKeepsTheRoundsBudgetGrant(t *testing.T) {
	h := newHarness(t)
	h.cfg.Budgets.Tokens = 500
	h.cfg.Lineup[RoleImplementer] = []runrec.LineupEntry{localRow}
	var mu sync.Mutex
	calls := 0
	h.runner.script = func(req Request, _ int) (Result, error) {
		switch req.Role {
		case RoleHelp:
			return helpAnswer, nil
		case RoleImplementer:
			mu.Lock()
			defer mu.Unlock()
			res := defaultResult(req)
			switch calls++; calls {
			case 1:
				res.Report = "bad shape\n\n## Owner needed\n\nnone\n"
			case 2:
				res.Report = helpAsk
			}
			return res, nil
		}
		return Result{}, nil
	}
	e := h.start()
	requireBudgetPause(t, e, RoleImplementer, runrec.StateImplement, 1)
	if err := e.Retry(context.Background()); err != nil {
		t.Fatal(err)
	}
	if got, helps := len(implementerRequests(h)), len(requestsOf(h, RoleHelp)); got != 3 || helps != 1 {
		t.Fatalf("%d implementer and %d help requests, want 3 and 1 (pending %+v)", got, helps, e.Snapshot().Pending)
	}
}

// ork:passes-on-base
// The finish step runs no code that a helper could explain, so it is offered none.
func TestLocalHelpIsNotOfferedToTheFinishStep(t *testing.T) {
	h := newHarness(t)
	h.cfg.Lineup[RoleImplementer] = []runrec.LineupEntry{localRow}
	h.runner.script = func(req Request, _ int) (Result, error) {
		if req.Role == RoleImplementer && strings.Contains(req.Brief, "## Finish step") {
			res := defaultResult(req)
			res.Report = "Closed S04.\n\n## Help needed\n\n" + helpQ + "\n\n## Owner needed\n\nnone\n"
			return res, nil
		}
		return Result{}, nil
	}
	e := h.start()
	if err := e.Approve(context.Background()); err != nil {
		t.Fatal(err)
	}
	requireState(t, e, runrec.StateCommitted)
	impl := implementerRequests(h)
	finish := impl[len(impl)-1].Brief
	if !strings.Contains(finish, "## Finish step") || strings.Contains(finish, offerTitle) {
		t.Errorf("finish brief offers help:\n%s", finish)
	}
	if got := len(requestsOf(h, RoleHelp)); got != 0 {
		t.Errorf("%d help requests, want 0", got)
	}
}
