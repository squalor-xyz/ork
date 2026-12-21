// SPDX-License-Identifier: GPL-3.0-or-later

package engine

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/squalor-xyz/ork/internal/clitest"
	"github.com/squalor-xyz/ork/internal/registry"
	"github.com/squalor-xyz/ork/internal/runrec"
	"github.com/squalor-xyz/ork/internal/slicercli"
)

// uiSliceJSON is the harness slice with a Files section.
func uiSliceJSON(files string) string {
	body, _ := json.Marshal(files)
	return `{"id":"S04","title":"Engine","status":"started","slice":{"id":"S04","title":"Engine","size":"M","sections":[` +
		`{"heading":"Why","body":"Because."},{"heading":"Files","body":` + string(body) + `},` +
		`{"heading":"Git","body":"One commit: \"` + gitTitle + `\"."}]}}`
}

// uiHarness is a harness whose slice names the given Files section and whose
// lineup holds a UI pass row.
func uiHarness(t *testing.T, files string) *harness {
	t.Helper()
	h := newHarness(t, func(o *harnessOpts) {
		o.routesFor = func(P, W string) []clitest.Route {
			return []clitest.Route{{Tool: "slicer", Args: []string{"show", item, "--json", "--lean", "--root", W}, Stdout: uiSliceJSON(files)}}
		}
	})
	h.cfg.Lineup[RoleUI] = []runrec.LineupEntry{{Vendor: "claude", Model: "opus", Effort: "medium"}}
	return h
}

// noSections has the Owner needed section but none of the sections (A) to
// (D): a shape error of the findings, not of the shared shape.
const noSections = "Looks fine.\n\n## Owner needed\n\nnone\n"

const tuiFiles = "- `internal/tui/model.go:40`: the pane.\n- `internal/tui/testdata/golden/launch.txt`"

// sortedRoles lists the role requests so far; the reviewer and the UI pass of
// a round run in parallel, so they are put in a fixed order.
func sortedRoles(h *harness) []string {
	got := h.runner.roles()
	if len(got) > 2 && got[1] > got[2] && strings.HasPrefix(got[1], "ui") {
		got[1], got[2] = got[2], got[1]
	}
	return got
}

func TestUIPassBriefDetectsWorktreeRenderTests(t *testing.T) {
	for _, pkg := range []string{"cli", "tui"} {
		t.Run(pkg, func(t *testing.T) {
			h := uiHarness(t, tuiFiles)
			dir := filepath.Join(h.W, "internal", pkg)
			name, heading := "TestRenderCLIViews", "CLI text renders"
			if pkg == "tui" {
				name, heading = "TestRenderTUIViews", "TUI renders"
			}
			h.runner.script = func(req Request, _ int) (Result, error) {
				if req.Role == RoleImplementer {
					if err := os.MkdirAll(dir, 0755); err != nil {
						return Result{}, err
					}
					if err := os.WriteFile(filepath.Join(dir, "render_test.go"), []byte("func "+name+"("), 0644); err != nil {
						return Result{}, err
					}
				}
				return Result{}, nil
			}
			requireState(t, h.start(), runrec.StateAwaitingApproval)
			for _, req := range h.runner.requests() {
				if req.Role != RoleUI {
					continue
				}
				_, body, _ := strings.Cut(req.Brief, "\n# Brief\n")
				if !strings.Contains(body, "\n## "+heading+"\n") {
					t.Errorf("UI round did not detect %s", name)
				}
			}
		})
	}
}

func TestUIPassBriefHasFallbackRendersWithoutRenderTests(t *testing.T) {
	h := uiHarness(t, tuiFiles)
	requireState(t, h.start(), runrec.StateAwaitingApproval)
	saw := false
	for _, req := range h.runner.requests() {
		if req.Role != RoleUI {
			continue
		}
		saw = true
		_, body, _ := strings.Cut(req.Brief, "\n# Brief\n")
		if !strings.Contains(body, "\n## Renders\n") {
			t.Error("UI round brief lacks fallback")
		}
		for _, name := range []string{"CLI text renders", "TUI renders"} {
			if strings.Contains(body, "\n## "+name+"\n") {
				t.Errorf("UI round brief contains %s", name)
			}
		}
	}
	if !saw {
		t.Fatal("no UI request")
	}
}

func TestUIPassRunsWithReviewerOnUISlice(t *testing.T) {
	h := uiHarness(t, tuiFiles)
	// Each of the two roles waits until the other has started. Run one after
	// the other, neither would ever see its peer and both would time out.
	var mu sync.Mutex
	started := map[string]chan struct{}{RoleReviewer: make(chan struct{}), RoleUI: make(chan struct{})}
	waited := map[string]bool{}
	h.runner.script = func(req Request, _ int) (Result, error) {
		peer := map[string]string{RoleReviewer: RoleUI, RoleUI: RoleReviewer}[req.Role]
		if peer == "" {
			return Result{}, nil
		}
		close(started[req.Role])
		select {
		case <-started[peer]:
			mu.Lock()
			waited[req.Role] = true
			mu.Unlock()
		case <-time.After(2 * time.Second):
		}
		return Result{}, nil
	}
	rec := requireState(t, h.start(), runrec.StateAwaitingApproval)
	mu.Lock()
	defer mu.Unlock()
	if !waited[RoleReviewer] || !waited[RoleUI] {
		t.Fatalf("the reviewer and the UI pass did not run at the same time: saw peer %v, roles %v", waited, h.runner.roles())
	}
	want := []string{"implementer-1", "reviewer-1", "ui-1", "gate-1"}
	if got := sortedRoles(h); !reflect.DeepEqual(got, want) {
		t.Fatalf("roles %v, want %v", got, want)
	}
	for _, req := range h.runner.requests() {
		if req.Role != RoleUI {
			continue
		}
		if !req.ReadOnly || len(req.Allowlist) != 0 {
			t.Errorf("the UI pass is not read-only: %+v", req)
		}
		if req.Vendor != "claude" || req.Model != "opus" || req.Effort != "medium" {
			t.Errorf("the UI pass ran %s %s %s, want the lineup's ui row", req.Vendor, req.Model, req.Effort)
		}
		for _, text := range []string{h.W, "ui-1.md", "tmp/ui-1", "80x24"} {
			if !strings.Contains(req.Brief, text) {
				t.Errorf("UI pass brief missing %q", text)
			}
		}
		if strings.Contains(req.Brief, "{{") {
			t.Error("UI pass prompt has an unfilled placeholder")
		}
	}
	var sawUI bool
	for _, r := range rec.Roles {
		if r.Role == RoleUI {
			sawUI = true
			if r.Exit != string(ExitOK) || r.Report != "ui-1.md" {
				t.Errorf("UI role record %+v", r)
			}
		}
	}
	if !sawUI {
		t.Fatalf("no ui role record: %+v", rec.Roles)
	}
}

// The UI pass has its own ledger role, beside the reviewer.
func TestUIPassLedgerStepUsesOwnRole(t *testing.T) {
	h := uiHarness(t, tuiFiles)
	requireState(t, h.start(), runrec.StateAwaitingApproval)
	var tasks []string
	for _, s := range h.steps() {
		if s.Phase == "start" && s.Task != "" && (s.Role == "reviewer" || s.Role == "ui") {
			tasks = append(tasks, s.Task)
		}
		if s.Task == "S04 ui" && s.Role != "ui" {
			t.Errorf("UI task recorded as %s", s.Role)
		}
	}
	sort.Strings(tasks)
	if want := []string{"S04 reviewer", "S04 ui"}; !reflect.DeepEqual(tasks, want) {
		t.Fatalf("reviewer-role steps %v, want %v", tasks, want)
	}
}

func TestUIPassSkippedOnEngineSlice(t *testing.T) {
	h := uiHarness(t, "- `internal/engine/states.go:229` (review round)\n- `docs/design.md:393-425`\n- `internal/roles/roles.go`")
	requireState(t, h.start(), runrec.StateAwaitingApproval)
	want := []string{"implementer-1", "reviewer-1", "gate-1"}
	if got := h.runner.roles(); !reflect.DeepEqual(got, want) {
		t.Fatalf("roles %v, want %v", got, want)
	}
}

func TestUIPassNeedsALineupRow(t *testing.T) {
	h := uiHarness(t, tuiFiles)
	delete(h.cfg.Lineup, RoleUI)
	requireState(t, h.start(), runrec.StateAwaitingApproval)
	want := []string{"implementer-1", "reviewer-1", "gate-1"}
	if got := h.runner.roles(); !reflect.DeepEqual(got, want) {
		t.Fatalf("roles %v, want %v", got, want)
	}
}

func TestUIPassFindingsReachFixRound(t *testing.T) {
	for name, tc := range map[string]struct {
		reviewer, ui string
		want, absent []string
	}{
		"ui only":       {cleanReview, findingsReview("ui-model.go:10 the key hint clips at 80 columns"), []string{"ui-model.go:10 the key hint clips at 80 columns", "### UI pass report (ui-1)"}, []string{"### Reviewer report"}},
		"both":          {findingsReview("states.go:10 reviewer finding"), findingsReview("ui-model.go:10 the key hint clips at 80 columns"), []string{"states.go:10 reviewer finding", "ui-model.go:10 the key hint clips at 80 columns", "### Reviewer report (reviewer-1)", "### UI pass report (ui-1)"}, nil},
		"reviewer only": {findingsReview("states.go:10 reviewer finding"), cleanReview, []string{"states.go:10 reviewer finding"}, []string{"ui-model.go:", "UI pass report"}},
	} {
		t.Run(name, func(t *testing.T) {
			h := uiHarness(t, tuiFiles)
			h.runner.script = func(req Request, _ int) (Result, error) {
				switch req.Role {
				case RoleReviewer:
					return Result{Exit: ExitOK, Session: "review-session", Report: tc.reviewer}, nil
				case RoleUI:
					return Result{Exit: ExitOK, Session: "ui-session", Report: tc.ui}, nil
				}
				return Result{}, nil
			}
			requireState(t, h.start(), runrec.StateAwaitingApproval)
			reqs := h.runner.requests()
			var fix *Request
			for i := range reqs {
				if reqs[i].Role == RoleImplementer && reqs[i].Round == 2 {
					fix = &reqs[i]
				}
			}
			if fix == nil {
				t.Fatalf("no fix round: roles %v", h.runner.roles())
			}
			for _, text := range tc.want {
				if !strings.Contains(fix.Brief, text) {
					t.Errorf("fix brief missing %q:\n%s", text, fix.Brief)
				}
			}
			for _, text := range tc.absent {
				if strings.Contains(fix.Brief, text) {
					t.Errorf("fix brief holds %q", text)
				}
			}
			if !strings.Contains(fix.Brief, "## Review findings") {
				t.Error("fix brief has no Review findings section")
			}
			// The review does not run again: the gate follows the fix round.
			if got := h.runner.roles(); got[len(got)-1] != "gate-3" && got[len(got)-1] != "gate-2" {
				t.Errorf("roles %v do not end in the gate", got)
			}
		})
	}
}

// A role that ended well is not run again when the other role paused the
// review: a retry runs only the role that paused.
func TestUIPassRetryRunsOnlyThePausedRole(t *testing.T) {
	h := uiHarness(t, tuiFiles)
	var mu sync.Mutex
	uiRuns := 0
	h.runner.script = func(req Request, _ int) (Result, error) {
		if req.Role != RoleUI {
			return Result{}, nil
		}
		mu.Lock()
		defer mu.Unlock()
		uiRuns++
		if uiRuns <= 2 {
			return Result{Exit: ExitOK, Report: noSections}, nil
		}
		return Result{Exit: ExitOK, Report: cleanReview}, nil
	}
	e := h.start()
	rec := requireState(t, e, runrec.StatePaused)
	if rec.Pending == nil || rec.Pending.Kind != runrec.PendingShape || rec.Pending.Role != RoleUI {
		t.Fatalf("pending %+v, want a shape pause of the ui role", rec.Pending)
	}
	if err := e.Retry(context.Background()); err != nil {
		t.Fatal(err)
	}
	requireState(t, e, runrec.StateAwaitingApproval)
	count := map[string]int{}
	for _, r := range h.runner.roles() {
		count[r]++
	}
	if count["reviewer-1"] != 1 || count["ui-1"] != 3 {
		t.Fatalf("roles %v: the reviewer must run once and the UI pass three times", h.runner.roles())
	}
}

// When both roles give a report that breaks its shape, the review keeps the
// first pause and a retry runs both again.
func TestUIPassBothPauseKeepsOnePauseAndRerunsBoth(t *testing.T) {
	h := uiHarness(t, tuiFiles)
	var mu sync.Mutex
	runs := map[string]int{}
	refused := map[string]bool{} // the role whose rerun brief carries a shape pause
	h.runner.script = func(req Request, _ int) (Result, error) {
		if req.Role != RoleReviewer && req.Role != RoleUI {
			return Result{}, nil
		}
		mu.Lock()
		defer mu.Unlock()
		runs[req.Role]++
		if strings.Contains(req.Brief, "ork checked your last report and refused it") {
			refused[req.Role] = true
		}
		if runs[req.Role] <= 2 {
			return Result{Exit: ExitOK, Report: noSections}, nil
		}
		return Result{Exit: ExitOK, Report: cleanReview}, nil
	}
	e := h.start()
	rec := requireState(t, e, runrec.StatePaused)
	if rec.Pending == nil || rec.Pending.Kind != runrec.PendingShape {
		t.Fatalf("pending %+v", rec.Pending)
	}
	if err := e.Retry(context.Background()); err != nil {
		t.Fatal(err)
	}
	requireState(t, e, runrec.StateAwaitingApproval)
	if runs[RoleReviewer] != 3 || runs[RoleUI] != 3 {
		t.Fatalf("runs %v, want each role three times", runs)
	}
	// Both roles received their own automatic shape context before the pause.
	if len(refused) != 2 {
		t.Fatalf("shape pause reached the briefs of %v, want both roles", refused)
	}
}

// A UI pass that fails stops the slice, as a failed reviewer does, and a
// reviewer that ended well is not lost from the record.
func TestUIPassFailureStopsTheSlice(t *testing.T) {
	h := uiHarness(t, tuiFiles)
	h.runner.script = func(req Request, _ int) (Result, error) {
		if req.Role == RoleUI {
			return Result{Exit: ExitAuth}, nil
		}
		return Result{}, nil
	}
	rec := requireState(t, h.start(), runrec.StateStopped)
	if !strings.Contains(rec.Reason, "ui round 1 exited auth") {
		t.Fatalf("reason %q", rec.Reason)
	}
	for _, r := range h.runner.roles() {
		if strings.HasPrefix(r, "gate") {
			t.Fatalf("the gate ran after a stopped review: %v", h.runner.roles())
		}
	}
}

func TestUIPassFallsBackThroughItsOwnChain(t *testing.T) {
	h := uiHarness(t, tuiFiles)
	h.cfg.Lineup[RoleUI] = []runrec.LineupEntry{{Vendor: "codex", Model: "gpt", Effort: "high"}, {Vendor: "claude", Model: "opus", Effort: "medium"}}
	h.runner.exits = map[string]ExitClass{"codex": ExitRateLimited}
	rec := requireState(t, h.start(), runrec.StateAwaitingApproval)
	var uis []string
	for _, r := range rec.Roles {
		if r.Role == RoleUI {
			uis = append(uis, r.Vendor+":"+r.Exit)
		}
	}
	if want := []string{"codex:rate_limited", "claude:ok"}; !reflect.DeepEqual(uis, want) {
		t.Fatalf("ui attempts %v, want %v", uis, want)
	}
	reviews := 0
	for _, r := range h.runner.roles() {
		if r == "reviewer-1" {
			reviews++
		}
	}
	if reviews != 1 {
		t.Fatalf("the reviewer ran %d times, want 1: %v", reviews, h.runner.roles())
	}
}

func TestSliceTouchesUI(t *testing.T) {
	for name, tc := range map[string]struct {
		files string
		want  bool
	}{
		"tui file":          {"- `internal/tui/model.go`", true},
		"tui with anchor":   {"- `internal/tui/model.go:40-60` (view)", true},
		"tui directory":     {"- `internal/tui`", true},
		"tui golden":        {"- `internal/tui/testdata/golden/x.txt`", true},
		"dashboard doc":     {"- `docs/dashboard.md:12`", true},
		"tui doc":           {"- `docs/tui.md:12`", true},
		"cli output":        {"- `internal/cli/run.go`", true},
		"adj ui key":        {"- the key `ui.pane-scroll`", true},
		"engine":            {"- `internal/engine/states.go`", false},
		"design doc":        {"- `docs/design.md`", false},
		"lookalike prefix":  {"- `internal/tui2/x.go`, `internal/client/x.go`", false},
		"other doc":         {"- `docs/state.md`", false},
		"tui outside tick":  {"- internal/tui/model.go without backticks", false},
		"non ui adj key":    {"- the key `roles.ui-pass`", false},
		"ui word in a path": {"- `internal/engine/ui.go`", false},
	} {
		t.Run(name, func(t *testing.T) {
			got := sliceTouchesUI([]slicercli.Section{{Heading: "Why", Body: "`internal/tui/model.go`"}, {Heading: "Files", Body: tc.files}})
			if got != tc.want {
				t.Fatalf("sliceTouchesUI(%q) = %v, want %v", tc.files, got, tc.want)
			}
		})
	}
	// Only the Files section counts.
	if sliceTouchesUI([]slicercli.Section{{Heading: "Why", Body: "`internal/tui/model.go`"}}) {
		t.Error("a path outside the Files section made the slice a UI slice")
	}
}

// A slice with no Files section, or one the engine cannot read, is not a UI
// slice; the reviewer still runs.
func TestUIPassSkippedWithoutFilesSection(t *testing.T) {
	h := newHarness(t)
	h.cfg.Lineup[RoleUI] = []runrec.LineupEntry{{Vendor: "claude", Model: "opus", Effort: "medium"}}
	requireState(t, h.start(), runrec.StateAwaitingApproval)
	if got, want := h.runner.roles(), []string{"implementer-1", "reviewer-1", "gate-1"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("roles %v, want %v", got, want)
	}
}

func TestUIPassReportIsKept(t *testing.T) {
	h := uiHarness(t, tuiFiles)
	rec := requireState(t, h.start(), runrec.StateAwaitingApproval)
	if _, err := os.Stat(filepath.Join(h.store.RunDir(rec.ID), "ui-1.md")); err != nil {
		t.Fatal(err)
	}
	if text := h.readReport(rec, "ui-1.md"); !strings.Contains(text, "## Owner needed") {
		t.Fatalf("report %q", text)
	}
}

// The role that ends after the other paused the review does not clear the
// pause: the owner can still retry.
func TestUIPassLateRoleKeepsTheOthersPause(t *testing.T) {
	h := uiHarness(t, tuiFiles)
	e, err := New(context.Background(), h.deps, h.cfg)
	if err != nil {
		t.Fatal(err)
	}
	h.runner.script = func(req Request, _ int) (Result, error) {
		switch req.Role {
		case RoleUI:
			return Result{Exit: ExitOK, Report: "A report with no sections.\n"}, nil
		case RoleReviewer:
			for deadline := time.Now().Add(2 * time.Second); time.Now().Before(deadline); time.Sleep(time.Millisecond) {
				if e.Snapshot().State == runrec.StatePaused {
					break
				}
			}
		}
		return Result{}, nil
	}
	if err := e.Run(context.Background()); err != nil {
		t.Fatal(err)
	}
	rec := requireState(t, e, runrec.StatePaused)
	if rec.Pending == nil || rec.Pending.Role != RoleUI || rec.Pending.Kind != runrec.PendingShape {
		t.Fatalf("pending %+v, want the ui role's shape pause", rec.Pending)
	}
}

// Two failed roles stop the slice once: the first reason stays and the ledger
// run ends once.
func TestUIPassBothFailStopsOnce(t *testing.T) {
	h := uiHarness(t, tuiFiles)
	h.runner.script = func(req Request, _ int) (Result, error) {
		if req.Role == RoleReviewer || req.Role == RoleUI {
			return Result{Exit: ExitAuth}, nil
		}
		return Result{}, nil
	}
	rec := requireState(t, h.start(), runrec.StateStopped)
	if !strings.Contains(rec.Reason, "round 1 exited auth") || strings.Count(rec.Reason, "exited auth") != 1 {
		t.Fatalf("reason %q, want one stop reason", rec.Reason)
	}
	if ends := h.calls("slicer", "relay-run", "end"); len(ends) != 1 {
		t.Fatalf("ledger run ended %d times: %v", len(ends), ends)
	}
}

// The gate resumes the reviewer's session, which never saw the UI pass: its
// brief carries the UI report.
func TestUIPassReportReachesTheGate(t *testing.T) {
	h := uiHarness(t, tuiFiles)
	h.runner.script = func(req Request, _ int) (Result, error) {
		if req.Role == RoleUI {
			return Result{Exit: ExitOK, Report: findingsReview("ui-model.go:10 the key hint clips at 80 columns")}, nil
		}
		return Result{}, nil
	}
	requireState(t, h.start(), runrec.StateAwaitingApproval)
	reqs := h.runner.requests()
	gate := reqs[len(reqs)-1]
	if gate.Role != RoleGate || !strings.Contains(gate.Brief, "## UI pass report (ui-1)") || !strings.Contains(gate.Brief, "ui-model.go:10 the key hint clips at 80 columns") {
		t.Fatalf("gate brief lacks the UI report: %s", gate.Brief)
	}
}

func TestUIRoleIsReadOnly(t *testing.T) {
	h := newHarness(t)
	perm, err := ResolvePermission(h.proj, RoleUI)
	if err != nil || !perm.ReadOnly || len(perm.Allow) != 0 {
		t.Fatalf("permission %+v, %v", perm, err)
	}
	h.proj.Permissions = map[string]registry.Permission{RoleUI: {Allow: []string{"Edit"}}}
	if _, err := ResolvePermission(h.proj, RoleUI); err == nil {
		t.Fatal("a registry allowlist for the read-only ui role was accepted")
	}
}

// A pause from one role does not undo the stop of the other: the slice stays
// stopped.
func TestUIPassStopIsNotUndoneByAPause(t *testing.T) {
	h := uiHarness(t, tuiFiles)
	e, err := New(context.Background(), h.deps, h.cfg)
	if err != nil {
		t.Fatal(err)
	}
	h.runner.script = func(req Request, _ int) (Result, error) {
		switch req.Role {
		case RoleUI:
			return Result{Exit: ExitAuth}, nil
		case RoleReviewer:
			for deadline := time.Now().Add(2 * time.Second); time.Now().Before(deadline); time.Sleep(time.Millisecond) {
				if e.Snapshot().State == runrec.StateStopped {
					break
				}
			}
			return Result{Exit: ExitOK, Report: noSections}, nil
		}
		return Result{}, nil
	}
	if err := e.Run(context.Background()); err != nil {
		t.Fatal(err)
	}
	rec := requireState(t, e, runrec.StateStopped)
	if rec.Pending != nil || !strings.Contains(rec.Reason, "ui round 1 exited auth") {
		t.Fatalf("reason %q, pending %+v", rec.Reason, rec.Pending)
	}
}

// A stop overrides a pause: the reviewer paused the review, then the UI pass
// failed, and the slice ends stopped with no pause context.
func TestUIPassStopOverridesAPause(t *testing.T) {
	h := uiHarness(t, tuiFiles)
	e, err := New(context.Background(), h.deps, h.cfg)
	if err != nil {
		t.Fatal(err)
	}
	h.runner.script = func(req Request, _ int) (Result, error) {
		switch req.Role {
		case RoleReviewer:
			return Result{Exit: ExitOK, Report: noSections}, nil
		case RoleUI:
			for deadline := time.Now().Add(2 * time.Second); time.Now().Before(deadline); time.Sleep(time.Millisecond) {
				if e.Snapshot().State == runrec.StatePaused {
					break
				}
			}
			return Result{Exit: ExitAuth}, nil
		}
		return Result{}, nil
	}
	if err := e.Run(context.Background()); err != nil {
		t.Fatal(err)
	}
	rec := requireState(t, e, runrec.StateStopped)
	if rec.Pending != nil || !strings.Contains(rec.Reason, "ui round 1 exited auth") {
		t.Fatalf("reason %q, pending %+v", rec.Reason, rec.Pending)
	}
}

// contextRunner lets the harness observe cancellation without a vendor process.
type contextRunner struct {
	run func(context.Context, Request) (Result, error)
}

func (r contextRunner) Run(ctx context.Context, req Request) (Result, error) { return r.run(ctx, req) }

func TestStopCancelsSiblingReviewRound(t *testing.T) {
	for _, stopping := range []string{RoleReviewer, RoleUI} {
		t.Run(stopping, func(t *testing.T) {
			h := uiHarness(t, tuiFiles)
			started := make(chan struct{})
			cancelled := make(chan struct{})
			h.deps.Runner = contextRunner{run: func(ctx context.Context, req Request) (Result, error) {
				if req.Role != RoleReviewer && req.Role != RoleUI {
					return defaultResult(req), nil
				}
				if req.Role == stopping {
					<-started
					return Result{Exit: ExitAuth}, nil
				}
				close(started)
				select {
				case <-ctx.Done():
					close(cancelled)
					return Result{}, ctx.Err()
				case <-time.After(2 * time.Second):
					return defaultResult(req), nil
				}
			}}
			e := h.start()
			requireState(t, e, runrec.StateStopped)
			select {
			case <-cancelled:
			default:
				t.Fatal("stopped round did not cancel sibling context")
			}
			for _, r := range e.Snapshot().Roles {
				if r.Running() {
					t.Fatalf("cancelled role still running: %+v", r)
				}
			}
		})
	}
}

func TestParallelRoundsKeepSeparateActivity(t *testing.T) {
	h := uiHarness(t, tuiFiles)
	now := time.Date(2026, 10, 27, 12, 0, 0, 0, time.UTC)
	h.deps.Now = func() time.Time { return now }
	e, err := New(context.Background(), h.deps, h.cfg)
	if err != nil {
		t.Fatal(err)
	}
	reviewerStarted := make(chan struct{})
	uiStarted := make(chan struct{})
	h.runner.script = func(req Request, _ int) (Result, error) {
		switch req.Role {
		case RoleReviewer:
			req.OnEvent()
			req.OnLive(Live{Tokens: 3, Text: "reviewer"})
			close(reviewerStarted)
			<-uiStarted
			// Wait on the UI ring, not on Running(): runRound sets EndedAt
			// (round.go) before endActivity(), so the record can show the
			// role ended while its ring is still active (S758). The deadline
			// only bounds a hang; the pass condition is the ring going inactive.
			for deadline := time.Now().Add(30 * time.Second); e.Activity(now, RoleUI) != nil; time.Sleep(time.Millisecond) {
				if time.Now().After(deadline) {
					t.Errorf("UI ring still active")
					return Result{}, nil
				}
			}
			got := e.Activity(now)
			if len(got) != 10 || got[9] != 1 || e.Live().Tokens != 3 || e.Live().Text != "reviewer" {
				t.Errorf("sibling completion erased reviewer activity: %v %+v", got, e.Live())
			}
		case RoleUI:
			<-reviewerStarted
			req.OnEvent()
			req.OnEvent()
			req.OnLive(Live{Tokens: 5, Text: "ui"})
			close(uiStarted)
			if got := e.Activity(now, RoleReviewer); len(got) != 10 || got[9] != 1 || e.Live(RoleReviewer).Tokens != 3 {
				t.Errorf("reviewer ring: %v %+v", got, e.Live(RoleReviewer))
			}
			if got := e.Activity(now, RoleUI); len(got) != 10 || got[9] != 2 || e.Live(RoleUI).Tokens != 5 {
				t.Errorf("UI ring: %v %+v", got, e.Live(RoleUI))
			}
			if got := e.Activity(now); len(got) != 10 || got[9] != 3 || e.Live().Tokens != 8 {
				t.Errorf("parallel activity lost: %v %+v", got, e.Live())
			}
		}
		return Result{}, nil
	}
	if err := e.Run(context.Background()); err != nil {
		t.Fatal(err)
	}
}

func TestLostPauseNamesEveryLostRole(t *testing.T) {
	h := uiHarness(t, tuiFiles)
	h.seed("parallel-lost", runrec.StateReview, runningRole(RoleReviewer, 111, "2"), runningRole(RoleUI, 222, "3"))
	h.proc.alive[111] = true
	rec := requireState(t, h.recover()["parallel-lost"], runrec.StatePaused)
	for _, name := range []string{"reviewer round 1 lost", "ui round 1 lost", "111", "killed", "gone"} {
		if !strings.Contains(rec.Reason, name) {
			t.Errorf("lost pause omits %q: %s", name, rec.Reason)
		}
	}
}

func TestRestartLostSiblingsBothGetTheLostBriefOnRetry(t *testing.T) {
	h := uiHarness(t, tuiFiles)
	h.seed("parallel-lost", runrec.StateReview, runningRole(RoleReviewer, 111, "2"), runningRole(RoleUI, 222, "3"))
	h.proc.alive[111] = true
	e := h.recover()["parallel-lost"]
	requireState(t, e, runrec.StatePaused)
	if err := e.Retry(context.Background()); err != nil {
		t.Fatal(err)
	}
	seen := map[string]bool{}
	for _, req := range h.runner.requests() {
		if req.Role != RoleReviewer && req.Role != RoleUI {
			continue
		}
		seen[req.Role] = true
		for _, want := range []string{"## Earlier process lost", "reviewer round 1 lost", "ui round 1 lost"} {
			if !strings.Contains(req.Brief, want) {
				t.Errorf("the retry brief of the %s lacks %q", req.Role, want)
			}
		}
	}
	if !seen[RoleReviewer] || !seen[RoleUI] {
		t.Errorf("retry ran the roles %v, want the reviewer and the UI pass", seen)
	}
}

func TestSiblingOwnerQuestionKept(t *testing.T) {
	for _, first := range []string{RoleReviewer, RoleUI} {
		t.Run(first, func(t *testing.T) {
			h := uiHarness(t, tuiFiles)
			e, err := New(context.Background(), h.deps, h.cfg)
			if err != nil {
				t.Fatal(err)
			}
			h.runner.script = func(req Request, _ int) (Result, error) {
				if req.Role != RoleReviewer && req.Role != RoleUI {
					return Result{}, nil
				}
				if strings.Contains(req.Brief, "Owner answer") {
					if !strings.Contains(req.Brief, "answer-"+req.Role) || !strings.Contains(req.Brief, "question-"+req.Role) {
						t.Errorf("wrong answer brief: %s", req.Brief)
					}
					return Result{}, nil
				}
				if req.Role != first {
					for deadline := time.Now().Add(2 * time.Second); time.Now().Before(deadline); time.Sleep(time.Millisecond) {
						if e.Snapshot().State == runrec.StatePaused {
							break
						}
					}
				}
				return Result{Exit: ExitOK, Session: "sess-" + req.Role, Report: strings.Replace(cleanReview, "none", queuedQuestion("question-"+req.Role), 1)}, nil
			}
			if err := e.Run(context.Background()); err != nil {
				t.Fatal(err)
			}
			rec := requireState(t, e, runrec.StatePaused)
			if rec.Pending.Role != first || len(rec.Questions) != 2 || len(rec.QueuedQuestions) != 1 {
				t.Fatalf("questions: %+v pending: %+v", rec.Questions, rec.Pending)
			}
			// Reload before each answer to prove the queue and answer context are durable.
			load := func() {
				run, err := h.store.Open(rec.ID)
				if err != nil {
					t.Fatal(err)
				}
				e = Load(h.deps, h.proj, run)
			}
			load()
			if err := e.Answer(context.Background(), "answer-"+first); err != nil {
				t.Fatal(err)
			}
			rec = requireState(t, e, runrec.StatePaused)
			if rec.Pending.Role == first {
				t.Fatalf("sibling question was dropped: %+v", rec.Pending)
			}
			second := rec.Pending.Role
			if len(h.runner.requests()) != 3 {
				t.Fatal("roles reran before both questions were answered")
			}
			load()
			if err := e.Answer(context.Background(), "answer-"+second); err != nil {
				t.Fatal(err)
			}
			rec = requireState(t, e, runrec.StateAwaitingApproval)
			for _, q := range rec.Questions {
				if q.Answer != "answer-"+q.Role {
					t.Errorf("misassigned answer: %+v", q)
				}
			}
		})
	}
}

// A locked ledger end holds the stopping round open while its sibling exits
// and cancels reviewCtx. Its retry must keep the ledger operation's context.
func TestStopLedgerEndSurvivesSiblingCancellation(t *testing.T) {
	for _, stopping := range []string{RoleReviewer, RoleUI} {
		t.Run(stopping, func(t *testing.T) {
			h := newHarness(t, func(o *harnessOpts) {
				o.routesFor = func(_, W string) []clitest.Route {
					return []clitest.Route{
						{Tool: "slicer", Args: []string{"show", item, "--json", "--lean", "--root", W}, Stdout: uiSliceJSON(tuiFiles)},
						{Tool: "slicer", Args: []string{"relay-run", "end", "run-1"}, Prefix: true, Seq: []clitest.Reply{
							{Exit: 3, Stderr: `{"error":{"code":"locked","message":"busy"}}`},
							{Stdout: `{"run":{"id":"run-1","state":"ended"}}`},
						}},
					}
				}
			})
			h.cfg.Lineup[RoleUI] = []runrec.LineupEntry{{Vendor: "claude", Model: "opus", Effort: "medium"}}
			siblingCtx := make(chan context.Context, 1)
			siblingStarted := make(chan struct{})
			releaseSibling := make(chan struct{})
			h.deps.Runner = contextRunner{run: func(ctx context.Context, req Request) (Result, error) {
				if req.Role != RoleReviewer && req.Role != RoleUI {
					return defaultResult(req), nil
				}
				if req.Role == stopping {
					<-siblingStarted
					return Result{Exit: ExitAuth}, nil
				}
				siblingCtx <- ctx
				close(siblingStarted)
				<-releaseSibling
				return defaultResult(req), nil
			}}
			e, err := New(context.Background(), h.deps, h.cfg)
			if err != nil {
				t.Fatal(err)
			}
			e.wr.Sleep = func(ctx context.Context, _ time.Duration) error {
				reviewCtx := <-siblingCtx
				close(releaseSibling)
				select {
				case <-reviewCtx.Done():
				case <-time.After(2 * time.Second):
					t.Error("sibling did not cancel review context")
				}
				if err := ctx.Err(); err != nil {
					t.Errorf("stop ledger end context cancelled by sibling: %v", err)
				}
				return ctx.Err()
			}
			if err := e.Run(context.Background()); err != nil {
				t.Fatal(err)
			}
			rec := requireState(t, e, runrec.StateStopped)
			if ends := h.calls("slicer", "relay-run", "end"); len(ends) != 2 {
				t.Errorf("ledger end did not complete its retry: %v", ends)
			}
			var last runrec.Write
			for _, w := range rec.Writes {
				if len(w.Argv) > 1 && w.Argv[0] == "relay-run" && w.Argv[1] == "end" {
					last = w
				}
			}
			if last.Exit != 0 || last.Error != "" {
				t.Errorf("ledger end failed: %+v", last)
			}
		})
	}
}

func TestStopClearsQueuedSiblingQuestion(t *testing.T) {
	h := newHarness(t)
	e, err := New(context.Background(), h.deps, h.cfg)
	if err != nil {
		t.Fatal(err)
	}
	for _, role := range []string{RoleReviewer, RoleUI} {
		if err := e.pause(runrec.Pending{Kind: runrec.PendingQuestion, State: runrec.StateReview, Role: role, Round: 1, Question: "question-" + role}); err != nil {
			t.Fatal(err)
		}
	}
	if len(e.Snapshot().QueuedQuestions) != 1 {
		t.Fatal("sibling question was not queued")
	}
	if err := e.Stop(context.Background(), "stop with unanswered questions"); err != nil {
		t.Fatal(err)
	}
	rec := requireState(t, e, runrec.StateStopped)
	loaded, err := h.store.Open(rec.ID)
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range []runrec.Record{rec, loaded.Snapshot()} {
		if len(r.QueuedQuestions) != 0 || r.Pending != nil {
			t.Fatalf("stopped run kept questions: pending=%+v queue=%+v", r.Pending, r.QueuedQuestions)
		}
	}
}

// The engine hands the registry's ui_doc to the UI pass's brief and to no
// other role's (S136).
func TestUIPassBriefCarriesTheRegistryUIDoc(t *testing.T) {
	h := newHarness(t, func(o *harnessOpts) {
		o.project = func(p *registry.Project) { p.UIDoc = "docs/ui.md" }
		o.routesFor = func(P, W string) []clitest.Route {
			return []clitest.Route{{Tool: "slicer", Args: []string{"show", item, "--json", "--lean", "--root", W}, Stdout: uiSliceJSON(tuiFiles)}}
		}
	})
	h.cfg.Lineup[RoleUI] = []runrec.LineupEntry{{Vendor: "claude", Model: "opus", Effort: "medium"}}
	requireState(t, h.start(), runrec.StateAwaitingApproval)
	seen := 0
	for _, req := range h.runner.requests() {
		has := strings.Contains(req.Brief, "The project's UI design doc is `docs/ui.md`.")
		if has != (req.Role == RoleUI) {
			t.Errorf("%s brief names the UI doc: %v", req.Role, has)
		}
		if req.Role == RoleUI {
			seen++
		}
	}
	if seen != 1 {
		t.Fatalf("the UI pass ran %d times", seen)
	}
}

func TestOnlyTUITestFiles(t *testing.T) {
	for name, tc := range map[string]struct {
		paths []string
		want  bool
	}{
		"one tui test":         {[]string{"internal/tui/x_test.go"}, true},
		"two tui tests":        {[]string{"internal/tui/x_test.go", "internal/tui/y_test.go"}, true},
		"tui subfolder test":   {[]string{"internal/tui/sub/x_test.go"}, true},
		"empty list":           {nil, false},
		"tui source":           {[]string{"internal/tui/model.go"}, false},
		"tui golden":           {[]string{"internal/tui/testdata/golden/x.txt"}, false},
		"engine test":          {[]string{"internal/engine/x_test.go"}, false},
		"cli test":             {[]string{"internal/cli/x_test.go"}, false},
		"lookalike prefix":     {[]string{"internal/tui2/x_test.go"}, false},
		"test mixed with code": {[]string{"internal/tui/x_test.go", "internal/tui/model.go"}, false},
		// adj 600: the run's own tracking paths do not count.
		"test with tracking paths":    {[]string{".slicer/index.json", "landed-changed/S1.md", "internal/tui/x_test.go"}, true},
		"tracking paths only":         {[]string{".slicer/index.json", "landed-changed/S1.md"}, false},
		"tracking paths with source":  {[]string{".slicer/index.json", "internal/tui/model.go"}, false},
		"lookalike tracking prefixes": {[]string{".slicerx/a.json", "internal/tui/x_test.go"}, false},
	} {
		t.Run(name, func(t *testing.T) {
			if got := onlyTUITestFiles(tc.paths); got != tc.want {
				t.Fatalf("onlyTUITestFiles(%q) = %v, want %v", tc.paths, got, tc.want)
			}
		})
	}
}

// noRendersHarness is a UI harness whose routed diff lists the run's tracking
// paths, then the given paths, or exits 1 when no paths are given.
func noRendersHarness(t *testing.T, files string, changed ...string) *harness {
	t.Helper()
	h := newHarness(t, func(o *harnessOpts) {
		o.routesFor = func(P, W string) []clitest.Route {
			diff := diffRoute(W, "base", changed...)
			if len(changed) == 0 {
				diff.Stdout, diff.Exit = "", 1
			}
			return []clitest.Route{
				{Tool: "slicer", Args: []string{"show", item, "--json", "--lean", "--root", W}, Stdout: uiSliceJSON(files)},
				{Tool: "git", Args: []string{"-C", W, "merge-base", "main", "HEAD"}, Stdout: "base\n"},
				diff,
				{Tool: "git", Args: []string{"-C", W, "ls-files", "--others", "--exclude-standard", "-z", "--full-name"}},
			}
		}
	})
	h.cfg.Lineup[RoleUI] = []runrec.LineupEntry{{Vendor: "claude", Model: "opus", Effort: "medium"}}
	return h
}

// briefsOf returns the briefs of the reviewer and the UI pass, and how many
// UI rounds ran.
func briefsOf(h *harness) (reviewer, ui string, uiRuns int) {
	for _, req := range h.runner.requests() {
		switch req.Role {
		case RoleReviewer:
			reviewer = req.Brief
		case RoleUI:
			ui = req.Brief
			uiRuns++
		}
	}
	return reviewer, ui, uiRuns
}

func TestUIPassBriefSaysNoRendersWhenOnlyTUITestsChanged(t *testing.T) {
	// The harness supplies the run's tracking paths alongside the test (adj 600).
	h := noRendersHarness(t, "- `internal/tui/scroll_sweep_test.go`", "internal/tui/scroll_sweep_test.go")
	requireState(t, h.start(), runrec.StateAwaitingApproval)
	reviewer, ui, runs := briefsOf(h)
	if runs != 1 {
		t.Fatalf("the UI pass ran %d times", runs)
	}
	for _, want := range []string{"## No renders expected", "No renders are expected: the diff changes only test files under internal/tui. Write no render files and say so in your report.", "internal/tui"} {
		if !strings.Contains(ui, want) {
			t.Errorf("UI brief lacks %q:\n%s", want, ui)
		}
	}
	if strings.Contains(ui, "Produce the required renders") {
		t.Error("UI brief still asks for renders")
	}
	if !strings.Contains(ui, "Complete sections (A)-(D)") {
		t.Error("UI brief lost the rest of the Done-when item")
	}
	for _, text := range []string{"No renders expected", "No renders are expected"} {
		if strings.Contains(reviewer, text) {
			t.Errorf("reviewer brief holds %q", text)
		}
	}
}

func TestUIPassBriefKeepsRendersWhenAViewChanged(t *testing.T) {
	h := noRendersHarness(t, "- `internal/tui/x_test.go`\n- `internal/tui/model.go`", "internal/tui/x_test.go", "internal/tui/model.go")
	requireState(t, h.start(), runrec.StateAwaitingApproval)
	_, ui, runs := briefsOf(h)
	if runs != 1 {
		t.Fatalf("the UI pass ran %d times", runs)
	}
	if strings.Contains(ui, "No renders expected") || strings.Contains(ui, "No renders are expected") {
		t.Errorf("UI brief says no renders are expected:\n%s", ui)
	}
	if !strings.Contains(ui, "Produce the required renders") {
		t.Error("UI brief lost the renders Done-when item")
	}
}

func TestUIPassBriefHasNoRendersNoteWhenTheDiffCannotBeRead(t *testing.T) {
	h := noRendersHarness(t, "- `internal/tui/scroll_sweep_test.go`")
	requireState(t, h.start(), runrec.StateAwaitingApproval)
	_, ui, runs := briefsOf(h)
	if runs != 1 {
		t.Fatalf("the UI pass ran %d times", runs)
	}
	if strings.Contains(ui, "No renders expected") || strings.Contains(ui, "No renders are expected") {
		t.Errorf("UI brief says no renders are expected:\n%s", ui)
	}
	if !strings.Contains(ui, "Produce the required renders") {
		t.Error("UI brief lost the renders Done-when item")
	}
}

func TestOnlyCLITestAndDocFiles(t *testing.T) {
	for name, tc := range map[string]struct {
		paths []string
		want  bool
	}{
		"cli test":          {[]string{"internal/cli/x_test.go"}, true},
		"nested cli test":   {[]string{"internal/cli/sub/x_test.go"}, true},
		"doc":               {[]string{"docs/design.md"}, true},
		"test and doc":      {[]string{"internal/cli/x_test.go", "docs/design.md"}, true},
		"tracking and test": {[]string{".slicer/index.json", "landed-changed/S1.md", "internal/cli/x_test.go"}, true},
		"empty":             {nil, false},
		"tracking only":     {[]string{".slicer/index.json", "landed-changed/S1.md"}, false},
		"source":            {[]string{"internal/cli/status.go"}, false},
		"golden":            {[]string{"internal/cli/testdata/golden/x.txt"}, false},
		"tui test":          {[]string{"internal/tui/x_test.go"}, false},
		"engine test":       {[]string{"internal/engine/x_test.go"}, false},
		"lookalike cli":     {[]string{"internal/cli2/x_test.go"}, false},
		"nested doc":        {[]string{"docs/sub/x.md"}, false},
		"readme":            {[]string{"README.md"}, false},
		"test and source":   {[]string{"internal/cli/x_test.go", "internal/cli/status.go"}, false},
	} {
		t.Run(name, func(t *testing.T) {
			if got := onlyCLITestAndDocFiles(tc.paths); got != tc.want {
				t.Fatalf("onlyCLITestAndDocFiles(%q) = %v, want %v", tc.paths, got, tc.want)
			}
		})
	}
}

func TestCLIOutputOnly(t *testing.T) {
	for name, tc := range map[string]struct {
		paths []string
		want  bool
	}{
		"source":              {[]string{"internal/cli/status.go"}, true},
		"golden":              {[]string{"internal/cli/testdata/golden/x.txt"}, true},
		"source and test":     {[]string{"internal/cli/status.go", "internal/cli/x_test.go"}, true},
		"source and doc":      {[]string{"internal/cli/status.go", "docs/design.md"}, true},
		"source doc tracking": {[]string{"internal/cli/status.go", "docs/design.md", ".slicer/index.json", "landed-changed/S1.md"}, true},
		"empty":               {nil, false},
		"tracking only":       {[]string{".slicer/index.json", "landed-changed/S1.md"}, false},
		"test only":           {[]string{"internal/cli/x_test.go"}, false},
		"doc only":            {[]string{"docs/design.md"}, false},
		"cli and tui":         {[]string{"internal/cli/status.go", "internal/tui/model.go"}, false},
		"cli and engine":      {[]string{"internal/cli/status.go", "internal/engine/x.go"}, false},
		"lookalike cli":       {[]string{"internal/cli2/status.go"}, false},
	} {
		t.Run(name, func(t *testing.T) {
			if got := cliOutputOnly(tc.paths); got != tc.want {
				t.Fatalf("cliOutputOnly(%q) = %v, want %v", tc.paths, got, tc.want)
			}
		})
	}
}

func TestUIPassBriefSaysNoRendersWhenOnlyCLITestsAndDocsChanged(t *testing.T) {
	h := noRendersHarness(t, "- `internal/cli/x_test.go`\n- `docs/design.md`", "internal/cli/x_test.go", "docs/design.md")
	requireState(t, h.start(), runrec.StateAwaitingApproval)
	reviewer, ui, runs := briefsOf(h)
	if runs != 1 {
		t.Fatalf("the UI pass ran %d times", runs)
	}
	for _, want := range []string{
		"## No renders expected for CLI tests and docs",
		"No renders are expected: the diff changes only CLI test files and docs. Write no render files and say so in your report.",
		"Complete sections (A)-(D)",
	} {
		if !strings.Contains(ui, want) {
			t.Errorf("UI brief lacks %q", want)
		}
	}
	if strings.Contains(ui, "Produce the required renders") {
		t.Error("UI brief still asks for renders")
	}
	for _, text := range []string{"No renders expected", "No renders are expected", "Renders are identical at every size"} {
		if strings.Contains(reviewer, text) {
			t.Errorf("reviewer brief holds %q", text)
		}
	}
}

// TestUIPassBriefSaysNoTUIRendersWhenOnlyWebDashboardChanged checks the web
// dashboard section (S1300) over a table of changed-path sets. Each worktree
// holds TestRenderTUIViews, as unchangedHarness writes it.
func TestUIPassBriefSaysNoTUIRendersWhenOnlyWebDashboardChanged(t *testing.T) {
	const (
		webSection       = "\n## Web dashboard only: no TUI renders\n"
		unchangedSection = "\n## TUI views unchanged\n"
		tuiSection       = "\n## TUI renders\n"
	)
	for _, c := range []struct {
		name           string
		changed        []string
		unreadable     bool
		web            bool // the UI brief holds the web dashboard section
		keepsUnchanged bool // the UI brief holds the TUI views unchanged section
	}{
		{name: "dashboard source and doc", changed: []string{"internal/relayreport/dashboard.go", "docs/dashboard.md"}, web: true},
		{name: "dashboard test only", changed: []string{"internal/relayreport/dashboard_test.go"}, web: true},
		{name: "dashboard source and tui source", changed: []string{"internal/relayreport/dashboard.go", "internal/tui/model.go"}},
		{name: "dashboard source and tui doc", changed: []string{"internal/relayreport/dashboard.go", "docs/tui.md"}},
		{name: "cli source only", changed: []string{"internal/cli/status.go"}, keepsUnchanged: true},
		{name: "diff cannot be read", changed: []string{"internal/relayreport/dashboard.go", "docs/dashboard.md"}, unreadable: true},
	} {
		t.Run(c.name, func(t *testing.T) {
			h := unchangedHarness(t, unchangedCase{name: c.name, changed: c.changed, unreadable: c.unreadable})
			requireState(t, h.start(), runrec.StateAwaitingApproval)
			reviewer, ui, runs := briefsOf(h)
			if runs != 1 {
				t.Fatalf("the UI pass ran %d times", runs)
			}
			if got := strings.Contains(ui, webSection); got != c.web {
				t.Fatalf("UI brief holds the web dashboard section = %v, want %v:\n%s", got, c.web, ui)
			}
			if c.web {
				_, body, _ := strings.Cut(ui, webSection)
				body, _, _ = strings.Cut(body, "\n## ")
				for _, want := range []string{"no TUI renders are expected", "NAME-80x24.txt", "dashboard-html"} {
					if !strings.Contains(body, want) {
						t.Errorf("web dashboard section lacks %q:\n%s", want, body)
					}
				}
				if strings.Contains(ui, unchangedSection) {
					t.Errorf("UI brief holds the TUI views unchanged section:\n%s", ui)
				}
				if !strings.Contains(ui, tuiSection) {
					t.Errorf("UI brief lost the TUI renders section:\n%s", ui)
				}
			}
			if c.keepsUnchanged && !strings.Contains(ui, unchangedSection) {
				t.Errorf("UI brief lost the TUI views unchanged section:\n%s", ui)
			}
			if strings.Contains(reviewer, "Web dashboard only") {
				t.Errorf("reviewer brief holds the web dashboard section:\n%s", reviewer)
			}
		})
	}
}

// TestWebDashboardOnly checks the paths the web dashboard section takes (S1300).
// A diff of only docs/*.md files is left to onlyCLITestAndDocFiles, so the
// at-least-one-relayreport-path rule is checked here.
func TestWebDashboardOnly(t *testing.T) {
	for name, tc := range map[string]struct {
		paths []string
		want  bool
	}{
		"source and doc":         {[]string{"internal/relayreport/dashboard.go", "docs/dashboard.md"}, true},
		"test only":              {[]string{"internal/relayreport/dashboard_test.go"}, true},
		"tracking paths skipped": {[]string{".slicer/index.json", "landed-changed/S1.md", "internal/relayreport/dashboard.go"}, true},
		"tracking paths only":    {[]string{".slicer/index.json", "landed-changed/S1.md"}, false},
		"docs only":              {[]string{"docs/dashboard.md"}, false},
		"tui doc excluded":       {[]string{"internal/relayreport/dashboard.go", "docs/tui.md"}, false},
		"tui source":             {[]string{"internal/relayreport/dashboard.go", "internal/tui/model.go"}, false},
		"nested doc":             {[]string{"internal/relayreport/dashboard.go", "docs/sub/x.md"}, false},
		"empty":                  {nil, false},
	} {
		t.Run(name, func(t *testing.T) {
			if got := webDashboardOnly(tc.paths); got != tc.want {
				t.Fatalf("webDashboardOnly(%q) = %v, want %v", tc.paths, got, tc.want)
			}
		})
	}
}

func TestUIPassBriefSaysRendersAreIdenticalWhenOnlyCLIOutputChanged(t *testing.T) {
	h := noRendersHarness(t, "- `internal/cli/status.go`\n- `internal/cli/testdata/golden/status.txt`", "internal/cli/status.go", "internal/cli/testdata/golden/status.txt", "internal/cli/status_test.go")
	requireState(t, h.start(), runrec.StateAwaitingApproval)
	reviewer, ui, runs := briefsOf(h)
	if runs != 1 {
		t.Fatalf("the UI pass ran %d times", runs)
	}
	for _, want := range []string{
		"## Renders are identical at every size",
		"80x24, 120x40 and ascii renders of a view are identical",
		"Write one file per view, `VIEW-80x24.txt`, and no `VIEW-120x40.txt` or `VIEW-ascii.txt`.",
		"Produce the required renders",
	} {
		if !strings.Contains(ui, want) {
			t.Errorf("UI brief lacks %q", want)
		}
	}
	if strings.Contains(ui, "No renders expected") {
		t.Error("UI brief says no renders expected")
	}
	for _, text := range []string{"No renders expected", "No renders are expected", "Renders are identical at every size"} {
		if strings.Contains(reviewer, text) {
			t.Errorf("reviewer brief holds %q", text)
		}
	}
}

func TestUIPassBriefKeepsRendersWhenCLIAndTUIChanged(t *testing.T) {
	h := noRendersHarness(t, "- `internal/cli/status.go`\n- `internal/tui/model.go`", "internal/cli/status.go", "internal/tui/model.go")
	requireState(t, h.start(), runrec.StateAwaitingApproval)
	_, ui, runs := briefsOf(h)
	if runs != 1 {
		t.Fatalf("the UI pass ran %d times", runs)
	}
	for _, text := range []string{"No renders expected", "Renders are identical at every size"} {
		if strings.Contains(ui, text) {
			t.Errorf("UI brief holds %q", text)
		}
	}
	if !strings.Contains(ui, "Produce the required renders") {
		t.Error("UI brief lost the renders Done-when item")
	}
}

func TestUIPassBriefHasNoCLISectionsWhenTheDiffCannotBeRead(t *testing.T) {
	h := noRendersHarness(t, "- `internal/cli/x_test.go`")
	requireState(t, h.start(), runrec.StateAwaitingApproval)
	_, ui, runs := briefsOf(h)
	if runs != 1 {
		t.Fatalf("the UI pass ran %d times", runs)
	}
	for _, text := range []string{"No renders expected", "Renders are identical at every size"} {
		if strings.Contains(ui, text) {
			t.Errorf("UI brief holds %q", text)
		}
	}
	if !strings.Contains(ui, "Produce the required renders") {
		t.Error("UI brief lost the renders Done-when item")
	}
}

func TestOnlyTestAndDocFiles(t *testing.T) {
	s770 := []string{"internal/cli/render_test.go", "internal/tui/render_views_test.go", "docs/guide.md", "docs/design.md"}
	for name, tc := range map[string]struct {
		paths []string
		want  bool
	}{
		"tui test and doc":        {[]string{"internal/tui/x_test.go", "docs/design.md"}, true},
		"cli test and tui test":   {[]string{"internal/cli/x_test.go", "internal/tui/x_test.go"}, true},
		"s770 diff":               {s770, true},
		"s770 diff with tracking": {append([]string{".slicer/index.json", "landed-changed/S1.md"}, s770...), true},
		"tui subfolder test":      {[]string{"internal/tui/sub/x_test.go"}, true},
		"empty":                   {nil, false},
		"tracking only":           {[]string{".slicer/index.json", "landed-changed/S1.md"}, false},
		"tui source":              {[]string{"internal/tui/model.go"}, false},
		"cli source":              {[]string{"internal/cli/status.go"}, false},
		"cli golden":              {[]string{"internal/cli/testdata/golden/x.txt"}, false},
		"tui golden":              {[]string{"internal/tui/testdata/golden/x.txt"}, false},
		"engine test":             {[]string{"internal/engine/x_test.go"}, false},
		"lookalike tui":           {[]string{"internal/tui2/x_test.go"}, false},
		"lookalike cli":           {[]string{"internal/cli2/x_test.go"}, false},
		"nested doc":              {[]string{"docs/sub/x.md"}, false},
		"readme":                  {[]string{"README.md"}, false},
		"tui test with tui code":  {[]string{"internal/tui/x_test.go", "internal/tui/model.go"}, false},
		"cli test with engine":    {[]string{"internal/cli/x_test.go", "internal/engine/x.go"}, false},
	} {
		t.Run(name, func(t *testing.T) {
			if got := onlyTestAndDocFiles(tc.paths); got != tc.want {
				t.Fatalf("onlyTestAndDocFiles(%q) = %v, want %v", tc.paths, got, tc.want)
			}
		})
	}
}

func TestUIPassBriefSaysNoRendersWhenCLIAndTUITestsAndDocsChanged(t *testing.T) {
	files := "- `internal/cli/render_test.go`\n- `internal/tui/render_views_test.go`\n- `docs/guide.md`\n- `docs/design.md`"
	h := noRendersHarness(t, files, "internal/cli/render_test.go", "internal/tui/render_views_test.go", "docs/guide.md", "docs/design.md")
	requireState(t, h.start(), runrec.StateAwaitingApproval)
	reviewer, ui, runs := briefsOf(h)
	if runs != 1 {
		t.Fatalf("the UI pass ran %d times", runs)
	}
	for _, want := range []string{
		"## No renders expected for tests and docs",
		"No renders are expected: the diff changes only CLI and TUI test files and docs. Write no render files and say so in your report.",
		"Complete sections (A)-(D)",
	} {
		if !strings.Contains(ui, want) {
			t.Errorf("UI brief lacks %q", want)
		}
	}
	if strings.Contains(ui, "Produce the required renders") {
		t.Error("UI brief still asks for renders")
	}
	for _, text := range []string{"## No renders expected for CLI tests and docs", "## Renders are identical at every size"} {
		if strings.Contains(ui, text) {
			t.Errorf("UI brief holds %q", text)
		}
	}
	for _, text := range []string{"No renders expected", "No renders are expected", "Renders are identical at every size"} {
		if strings.Contains(reviewer, text) {
			t.Errorf("reviewer brief holds %q", text)
		}
	}
}

func TestUIPassBriefSaysNoRendersWhenTUITestsAndDocsChanged(t *testing.T) {
	h := noRendersHarness(t, "- `internal/tui/x_test.go`\n- `docs/design.md`", "internal/tui/x_test.go", "docs/design.md")
	requireState(t, h.start(), runrec.StateAwaitingApproval)
	reviewer, ui, runs := briefsOf(h)
	if runs != 1 {
		t.Fatalf("the UI pass ran %d times", runs)
	}
	for _, want := range []string{
		"## No renders expected for tests and docs",
		"No renders are expected: the diff changes only CLI and TUI test files and docs. Write no render files and say so in your report.",
	} {
		if !strings.Contains(ui, want) {
			t.Errorf("UI brief lacks %q", want)
		}
	}
	for _, text := range []string{"No renders expected", "No renders are expected"} {
		if strings.Contains(reviewer, text) {
			t.Errorf("reviewer brief holds %q", text)
		}
	}
}

func TestUIPassBriefKeepsRendersWhenATUITestMixesWithCLISource(t *testing.T) {
	h := noRendersHarness(t, "- `internal/tui/x_test.go`\n- `internal/cli/status.go`", "internal/tui/x_test.go", "internal/cli/status.go")
	requireState(t, h.start(), runrec.StateAwaitingApproval)
	_, ui, runs := briefsOf(h)
	if runs != 1 {
		t.Fatalf("the UI pass ran %d times", runs)
	}
	for _, text := range []string{"No renders expected", "No renders are expected", "Renders are identical at every size"} {
		if strings.Contains(ui, text) {
			t.Errorf("UI brief holds %q", text)
		}
	}
	if !strings.Contains(ui, "Produce the required renders") {
		t.Error("UI brief lost the renders Done-when item")
	}
}

func TestSliceCLISourcePaths(t *testing.T) {
	files := strings.Join([]string{
		"- `internal/cli/status.go:40-60` (the rows)",
		"- `./internal/cli/run.go`",
		"- `internal/cli/status.go:12`: again",
		"- `internal/cli/status_test.go`",
		"- `internal/cli/testdata/golden/status.txt`",
		"- `internal/cli/testdata/golden/helper.go`",
		"- `internal/cli/sub/deep.go`",
		"- `internal/cli/ai_instructions.md`",
		"- `internal/cli2/other.go`",
		"- `internal/tui/model.go`",
		"- `internal/engine/states.go`",
		"- `docs/design.md`",
		"- internal/cli/unticked.go without backticks",
	}, "\n")
	sections := []slicercli.Section{
		{Heading: "Why", Body: "`internal/cli/why.go` is named here only."},
		{Heading: "Files", Body: files},
		{Heading: "Implement", Body: "`internal/cli/implement.go`"},
	}
	want := []string{"internal/cli/status.go", "internal/cli/run.go", "internal/cli/sub/deep.go"}
	if got := sliceCLISourcePaths(sections); !reflect.DeepEqual(got, want) {
		t.Fatalf("sliceCLISourcePaths = %v, want %v", got, want)
	}
	if got := sliceCLISourcePaths([]slicercli.Section{{Heading: "Why", Body: "`internal/cli/why.go`"}}); len(got) != 0 {
		t.Errorf("a path outside the Files section was returned: %v", got)
	}
	if got := sliceCLISourcePaths(nil); len(got) != 0 {
		t.Errorf("no sections gave %v", got)
	}
}

const cliFixturesTitleForTest = "CLI render fixtures for the changed output"

// cliFixtureHarness is a UI harness whose Files section is files. When
// renderTest is true the implementer writes a file with TestRenderCLIViews
// into the worktree before the review.
func cliFixtureHarness(t *testing.T, files string, renderTest bool) *harness {
	t.Helper()
	h := uiHarness(t, files)
	h.runner.script = func(req Request, _ int) (Result, error) {
		if renderTest && req.Role == RoleImplementer {
			dir := filepath.Join(h.W, "internal", "cli")
			if err := os.MkdirAll(dir, 0755); err != nil {
				return Result{}, err
			}
			if err := os.WriteFile(filepath.Join(dir, "render_test.go"), []byte("func TestRenderCLIViews("), 0644); err != nil {
				return Result{}, err
			}
		}
		return Result{}, nil
	}
	return h
}

// cliFixtureBriefs returns the UI pass brief after its "# Brief" line, and the
// reviewer's.
func cliFixtureBriefs(t *testing.T, h *harness) (ui, reviewer string) {
	t.Helper()
	rev, uiBrief, runs := briefsOf(h)
	if runs != 1 {
		t.Fatalf("the UI pass ran %d times", runs)
	}
	_, ui, _ = strings.Cut(uiBrief, "\n# Brief\n")
	_, reviewer, _ = strings.Cut(rev, "\n# Brief\n")
	return ui, reviewer
}

func TestUIPassBriefNamesCLIFixturesForTheChangedOutput(t *testing.T) {
	h := cliFixtureHarness(t, "- `internal/cli/status_summary.go:42-60`\n- `internal/cli/wait.go`\n- `internal/cli/status_summary_test.go`", true)
	requireState(t, h.start(), runrec.StateAwaitingApproval)
	ui, reviewer := cliFixtureBriefs(t, h)
	heading := "\n## " + cliFixturesTitleForTest + "\n"
	if !strings.Contains(ui, heading) {
		t.Fatalf("UI brief lacks the section:\n%s", ui)
	}
	_, section, _ := strings.Cut(ui, heading)
	section, _, _ = strings.Cut(section, "\n## ")
	for _, path := range []string{"internal/cli/status_summary.go", "internal/cli/wait.go"} {
		names := cliFixturesFor(cliRenderFixtureFiles, path)
		if len(names) == 0 {
			t.Fatalf("the table maps no fixture to %s", path)
		}
		if line := "- `" + path + "`: " + strings.Join(names, ","); !slices.Contains(strings.Split(section, "\n"), line) {
			t.Errorf("section lacks the line %q:\n%s", line, section)
		}
	}
	// A fixture line pastes into -render-fixture, so it holds no ", ".
	for _, l := range strings.Split(section, "\n") {
		if strings.HasPrefix(l, "- `") && strings.Contains(l, ", ") {
			t.Errorf("fixture line holds a comma and a space: %q", l)
		}
	}
	for _, text := range []string{"-render-fixture NAME[,NAME...]", "changed file", "changed output line"} {
		if !strings.Contains(section, text) {
			t.Errorf("section lacks %q:\n%s", text, section)
		}
	}
	// A test file is not an output path.
	if strings.Contains(section, "status_summary_test.go") {
		t.Errorf("section names a test file:\n%s", section)
	}
	if !strings.Contains(ui, "Produce the required renders") {
		t.Error("UI brief lost the renders Done-when item")
	}
	if strings.Contains(reviewer, cliFixturesTitleForTest) {
		t.Errorf("reviewer brief holds the section:\n%s", reviewer)
	}
}

func TestUIPassBriefFlagsACLIPathNoFixtureShows(t *testing.T) {
	h := cliFixtureHarness(t, "- `internal/cli/status_summary.go`\n- `internal/cli/unmapped.go`", true)
	requireState(t, h.start(), runrec.StateAwaitingApproval)
	ui, reviewer := cliFixtureBriefs(t, h)
	_, section, ok := strings.Cut(ui, "\n## "+cliFixturesTitleForTest+"\n")
	if !ok {
		t.Fatalf("UI brief lacks the section:\n%s", ui)
	}
	section, _, _ = strings.Cut(section, "\n## ")
	var line string
	for _, l := range strings.Split(section, "\n") {
		if strings.HasPrefix(l, "- `internal/cli/unmapped.go`") {
			line = l
		}
	}
	if line == "" {
		t.Fatalf("section has no line for the unmapped path:\n%s", section)
	}
	for _, want := range []string{"`internal/cli/unmapped.go`: none", "No fixture prints this file's output", "names the changed output lines that no render shows in its report", "writes no render for them"} {
		if !strings.Contains(line, want) {
			t.Errorf("line lacks %q: %s", want, line)
		}
	}
	// The mapped path beside it keeps its fixtures.
	if mapped := "- `internal/cli/status_summary.go`: " + strings.Join(cliFixturesFor(cliRenderFixtureFiles, "internal/cli/status_summary.go"), ","); !strings.Contains(section, mapped) {
		t.Errorf("section lacks %q:\n%s", mapped, section)
	}
	if !strings.Contains(ui, "Produce the required renders") {
		t.Error("UI brief lost the renders Done-when item")
	}
	if strings.Contains(reviewer, cliFixturesTitleForTest) {
		t.Error("reviewer brief holds the section")
	}
}

// diffU0Route routes the `git diff -U0` the brief reads for one path to stdout.
func diffU0Route(W, path, stdout string) clitest.Route {
	return clitest.Route{Tool: "git", Args: []string{"-C", W, "diff", "-U0", "--no-renames", "--no-relative", "base", "--", path}, Stdout: stdout}
}

// cliDiffHarness is a UI harness whose Files section is files and whose routed
// name-only diff lists changed. extra adds routes (the -U0 diffs). The
// implementer writes render_test.go, and each file of writes, into the worktree.
func cliDiffHarness(t *testing.T, files string, changed []string, writes map[string]string, extra func(W string) []clitest.Route) *harness {
	t.Helper()
	h := newHarness(t, func(o *harnessOpts) {
		o.routesFor = func(P, W string) []clitest.Route {
			routes := []clitest.Route{
				{Tool: "slicer", Args: []string{"show", item, "--json", "--lean", "--root", W}, Stdout: uiSliceJSON(files)},
				{Tool: "git", Args: []string{"-C", W, "merge-base", "main", "HEAD"}, Stdout: "base\n"},
				diffRoute(W, "base", changed...),
				{Tool: "git", Args: []string{"-C", W, "ls-files", "--others", "--exclude-standard", "-z", "--full-name"}},
			}
			if extra != nil {
				routes = append(routes, extra(W)...)
			}
			return routes
		}
	})
	h.cfg.Lineup[RoleUI] = []runrec.LineupEntry{{Vendor: "claude", Model: "opus", Effort: "medium"}}
	h.runner.script = func(req Request, _ int) (Result, error) {
		if req.Role != RoleImplementer {
			return Result{}, nil
		}
		files := map[string]string{"internal/cli/render_test.go": "func TestRenderCLIViews("}
		for path, text := range writes {
			files[path] = text
		}
		for path, text := range files {
			abs := filepath.Join(h.W, filepath.FromSlash(path))
			if err := os.MkdirAll(filepath.Dir(abs), 0755); err != nil {
				return Result{}, err
			}
			if err := os.WriteFile(abs, []byte(text), 0644); err != nil {
				return Result{}, err
			}
		}
		return Result{}, nil
	}
	return h
}

// cliFixturesSectionOf returns the body of the CLI fixtures section of a UI
// brief, or fails the test.
func cliFixturesSectionOf(t *testing.T, ui string) string {
	t.Helper()
	_, section, ok := strings.Cut(ui, "\n## "+cliFixturesTitleForTest+"\n")
	if !ok {
		t.Fatalf("UI brief lacks the section:\n%s", ui)
	}
	section, _, _ = strings.Cut(section, "\n## ")
	return section
}

func TestUIPassBriefFlagsAddedOutputNoFixtureShows(t *testing.T) {
	h := cliDiffHarness(t, "- `internal/cli/cli.go`", []string{"internal/cli/cli.go"}, nil, func(W string) []clitest.Route {
		return []clitest.Route{diffU0Route(W, "internal/cli/cli.go", s734Diff)}
	})
	requireState(t, h.start(), runrec.StateAwaitingApproval)
	ui, reviewer := cliFixtureBriefs(t, h)
	section := cliFixturesSectionOf(t, ui)
	line := pathLine(section, "internal/cli/cli.go")
	if !strings.HasPrefix(line, "- `internal/cli/cli.go`: none") {
		t.Fatalf("the cli.go line does not start with none: %q\n%s", line, section)
	}
	if want := `"ork: waiting for the daemon to restart"`; !strings.Contains(line, want) {
		t.Errorf("line lacks %s: %s", want, line)
	}
	if strings.Contains(reviewer, cliFixturesTitleForTest) || strings.Contains(reviewer, "ork: waiting for the daemon to restart") {
		t.Errorf("reviewer brief holds the section:\n%s", reviewer)
	}
}

// tuiRenderViewsFile is the worktree's internal/tui/render_views_test.go: the
// TUI render test and one renderViews fixture per name (S1398).
const tuiRenderViewsFile = "package tui\n\nfunc TestRenderTUIViews(t *testing.T) {}\n\nfunc renderViews() []renderView {\n\treturn []renderView{\n\t\t{name: \"rebuild-building\"},\n\t\t{name: \"rebuild-draining\"},\n\t}\n}\n"

func TestUIPassBriefFlagsAddedTUIOutputNoFixtureShows(t *testing.T) {
	const tuiTitle = "TUI render fixtures for the changed output"
	const added = "rebuild pending: hold released"
	diff := "@@ -1,0 +1 @@\n+\tmsg := fmt.Sprintf(\"" + added + "\")\n"
	files := "- `internal/tui/model.go`"
	brief := func(t *testing.T, changed []string) (ui, reviewer string) {
		h := cliDiffHarness(t, files, changed, map[string]string{"internal/tui/render_views_test.go": tuiRenderViewsFile}, func(W string) []clitest.Route {
			return []clitest.Route{diffU0Route(W, "internal/tui/model.go", diff)}
		})
		requireState(t, h.start(), runrec.StateAwaitingApproval)
		return cliFixtureBriefs(t, h)
	}
	t.Run("no fixture shows the output", func(t *testing.T) {
		ui, reviewer := brief(t, []string{"internal/tui/model.go"})
		_, section, ok := strings.Cut(ui, "\n## "+tuiTitle+"\n")
		if !ok {
			t.Fatalf("UI brief lacks the section:\n%s", ui)
		}
		section, _, _ = strings.Cut(section, "\n## ")
		for _, want := range []string{`"` + added + `"`, "rebuild-building,rebuild-draining"} {
			if !strings.Contains(section, want) {
				t.Errorf("section lacks %q:\n%s", want, section)
			}
		}
		if strings.Contains(reviewer, tuiTitle) || strings.Contains(reviewer, added) {
			t.Errorf("reviewer brief holds the section:\n%s", reviewer)
		}
	})
	t.Run("render_views_test.go changed", func(t *testing.T) {
		ui, _ := brief(t, []string{"internal/tui/model.go", "internal/tui/render_views_test.go"})
		if strings.Contains(ui, tuiTitle) {
			t.Errorf("UI brief holds the section when the test file changed:\n%s", ui)
		}
	})
}

func TestUIPassBriefFlagsAddedTUIOutputInANewFile(t *testing.T) {
	// A new file is untracked, so its diff is empty: the brief reads the file.
	src := "package tui\n\nfunc newView() string {\n\treturn fmt.Sprintf(\"rebuild pending: hold released\")\n}\n"
	h := cliDiffHarness(t, "- `internal/tui/newview.go`", []string{"internal/tui/newview.go"}, map[string]string{"internal/tui/newview.go": src, "internal/tui/render_views_test.go": tuiRenderViewsFile}, func(W string) []clitest.Route {
		return []clitest.Route{diffU0Route(W, "internal/tui/newview.go", "")}
	})
	requireState(t, h.start(), runrec.StateAwaitingApproval)
	ui, _ := cliFixtureBriefs(t, h)
	_, section, ok := strings.Cut(ui, "\n## TUI render fixtures for the changed output\n")
	if !ok {
		t.Fatalf("UI brief lacks the section:\n%s", ui)
	}
	if !strings.Contains(section, `"rebuild pending: hold released"`) {
		t.Errorf("section lacks the new file's output string:\n%s", section)
	}
}

func TestUIPassBriefHasNoTUISectionWhenAnyDiffCannotBeRead(t *testing.T) {
	// model.go has no diff route, so its read fails; view.go's diff adds output
	// that the section would flag if the failed read were skipped.
	const viewDiff = "@@ -1,0 +1 @@\n+\tmsg := fmt.Sprintf(\"rebuild pending: hold released\")\n"
	h := cliDiffHarness(t, "- `internal/tui/model.go`", []string{"internal/tui/model.go", "internal/tui/view.go"}, map[string]string{"internal/tui/render_views_test.go": tuiRenderViewsFile}, func(W string) []clitest.Route {
		return []clitest.Route{diffU0Route(W, "internal/tui/view.go", viewDiff)}
	})
	requireState(t, h.start(), runrec.StateAwaitingApproval)
	ui, _ := cliFixtureBriefs(t, h)
	if strings.Contains(ui, "TUI render fixtures for the changed output") {
		t.Errorf("UI brief holds the section although a diff could not be read:\n%s", ui)
	}
}

func TestUIPassBriefNamesTheSlicesNewFixtures(t *testing.T) {
	added := "@@ -40,0 +41 @@\n+\t\t{name: \"daemon-restart\", text: renderDaemonRestart},\n"
	h := cliDiffHarness(t, "- `internal/cli/cli.go`", []string{"internal/cli/cli.go", "internal/cli/render_test.go"}, nil, func(W string) []clitest.Route {
		return []clitest.Route{
			diffU0Route(W, "internal/cli/cli.go", s734Diff),
			diffU0Route(W, "internal/cli/render_test.go", added),
		}
	})
	requireState(t, h.start(), runrec.StateAwaitingApproval)
	ui, reviewer := cliFixtureBriefs(t, h)
	section := cliFixturesSectionOf(t, ui)
	for _, want := range []string{"daemon-restart", "-render-fixture daemon-restart"} {
		if !strings.Contains(section, want) {
			t.Errorf("section lacks %q:\n%s", want, section)
		}
	}
	if line := pathLine(section, "internal/cli/cli.go"); strings.Contains(line, "none") {
		t.Errorf("a path of a slice with a new fixture is flagged none: %s", line)
	}
	if strings.Contains(reviewer, "daemon-restart") {
		t.Errorf("reviewer brief names the fixture:\n%s", reviewer)
	}
}

func TestUIPassBriefCountsEveryFragmentOfANewCLIFile(t *testing.T) {
	// A new file is untracked, so its diff is empty: the brief reads the file.
	src := "package cli\n\nfunc newcmd() {\n\tfmt.Fprintln(os.Stderr, \"ork: a brand new command prints this\")\n\treturn fmt.Errorf(\"the new command failed on %s\", name)\n}\n"
	h := cliDiffHarness(t, "- `internal/cli/newcmd.go`", []string{"internal/cli/newcmd.go"}, map[string]string{"internal/cli/newcmd.go": src}, func(W string) []clitest.Route {
		return []clitest.Route{diffU0Route(W, "internal/cli/newcmd.go", "")}
	})
	requireState(t, h.start(), runrec.StateAwaitingApproval)
	ui, _ := cliFixtureBriefs(t, h)
	line := pathLine(cliFixturesSectionOf(t, ui), "internal/cli/newcmd.go")
	if !strings.HasPrefix(line, "- `internal/cli/newcmd.go`: none") {
		t.Fatalf("the new file is not flagged none: %q", line)
	}
	for _, want := range []string{`"ork: a brand new command prints this"`, `"the new command failed on"`} {
		if !strings.Contains(line, want) {
			t.Errorf("line lacks %s: %s", want, line)
		}
	}
}

func TestUIPassBriefKeepsFixtureLinesWhenTheDiffCannotBeRead(t *testing.T) {
	// No `git diff -U0` route: the call fails.
	h := cliDiffHarness(t, "- `internal/cli/cli.go`\n- `internal/cli/wait.go`", []string{"internal/cli/cli.go", "internal/cli/wait.go"}, nil, nil)
	requireState(t, h.start(), runrec.StateAwaitingApproval)
	ui, _ := cliFixtureBriefs(t, h)
	got := strings.TrimSpace(cliFixturesSectionOf(t, ui))
	want := strings.TrimSpace(cliFixturesSection([]string{"internal/cli/cli.go", "internal/cli/wait.go"}, cliChange{}, cliRenderFixtureFiles).Body)
	if got != want {
		t.Errorf("the section changed when the diff could not be read:\n got: %s\nwant: %s", got, want)
	}
	if strings.Contains(got, ": none") {
		t.Errorf("section flags a path:\n%s", got)
	}
}

// A fixture the slice maps in the worktree's clifixtures.go is named for its
// file, though ork's own table does not list it (S1047).
func TestUIPassBriefMapsFilesFromTheWorktreeTable(t *testing.T) {
	table := "package engine\n\nvar cliRenderFixtureFiles = []CLIFixtureSource{\n\t{\"only-here\", []string{\"internal/cli/newcmd.go\"}},\n}\n"
	h := cliDiffHarness(t, "- `internal/cli/newcmd.go`", []string{"internal/cli/newcmd.go", "internal/engine/clifixtures.go"}, map[string]string{"internal/engine/clifixtures.go": table}, nil)
	requireState(t, h.start(), runrec.StateAwaitingApproval)
	ui, _ := cliFixtureBriefs(t, h)
	if got, want := pathLine(cliFixturesSectionOf(t, ui), "internal/cli/newcmd.go"), "- `internal/cli/newcmd.go`: only-here"; got != want {
		t.Errorf("the line for newcmd.go is %q, want %q", got, want)
	}
}

func TestUIPassBriefHasNoCLIFixtureSectionWithoutCLIPaths(t *testing.T) {
	h := cliFixtureHarness(t, "- `internal/tui/model.go`\n- `internal/cli/x_test.go`\n- `internal/cli/testdata/golden/status.txt`\n- `docs/design.md`", true)
	requireState(t, h.start(), runrec.StateAwaitingApproval)
	ui, _ := cliFixtureBriefs(t, h)
	if strings.Contains(ui, cliFixturesTitleForTest) {
		t.Errorf("UI brief holds the section:\n%s", ui)
	}
	if !strings.Contains(ui, "Produce the required renders") {
		t.Error("UI brief lost the renders Done-when item")
	}
}

func TestUIPassBriefHasNoCLIFixtureSectionWithoutRenderTest(t *testing.T) {
	h := cliFixtureHarness(t, "- `internal/cli/status_summary.go`\n- `internal/cli/unmapped.go`", false)
	requireState(t, h.start(), runrec.StateAwaitingApproval)
	ui, _ := cliFixtureBriefs(t, h)
	if strings.Contains(ui, cliFixturesTitleForTest) {
		t.Errorf("UI brief holds the section:\n%s", ui)
	}
	if !strings.Contains(ui, "\n## Renders\n") {
		t.Errorf("UI brief lost the fallback Renders section:\n%s", ui)
	}
}

// The section does not depend on the diff: a diff that lists only CLI output
// gets it beside the identical-sizes section.
func TestUIPassBriefNamesCLIFixturesBesideTheIdenticalSizesSection(t *testing.T) {
	h := noRendersHarness(t, "- `internal/cli/status_summary.go`", "internal/cli/status_summary.go")
	base := h.runner.script
	h.runner.script = func(req Request, n int) (Result, error) {
		if req.Role == RoleImplementer {
			dir := filepath.Join(h.W, "internal", "cli")
			if err := os.MkdirAll(dir, 0755); err != nil {
				return Result{}, err
			}
			if err := os.WriteFile(filepath.Join(dir, "render_test.go"), []byte("func TestRenderCLIViews("), 0644); err != nil {
				return Result{}, err
			}
		}
		if base != nil {
			return base(req, n)
		}
		return Result{}, nil
	}
	requireState(t, h.start(), runrec.StateAwaitingApproval)
	ui, _ := cliFixtureBriefs(t, h)
	for _, want := range []string{"\n## Renders are identical at every size\n", "\n## " + cliFixturesTitleForTest + "\n"} {
		if !strings.Contains(ui, want) {
			t.Errorf("UI brief lacks %q", want)
		}
	}
}

func TestIdenticalSizesSectionKeepsRenderCommandNames(t *testing.T) {
	h := noRendersHarness(t, "- `internal/cli/status_summary.go`", "internal/cli/status_summary.go")
	base := h.runner.script
	h.runner.script = func(req Request, n int) (Result, error) {
		if req.Role == RoleImplementer {
			dir := filepath.Join(h.W, "internal", "cli")
			if err := os.MkdirAll(dir, 0755); err != nil {
				return Result{}, err
			}
			if err := os.WriteFile(filepath.Join(dir, "render_test.go"), []byte("func TestRenderCLIViews("), 0644); err != nil {
				return Result{}, err
			}
		}
		if base != nil {
			return base(req, n)
		}
		return Result{}, nil
	}
	requireState(t, h.start(), runrec.StateAwaitingApproval)
	ui, _ := cliFixtureBriefs(t, h)
	_, section, found := strings.Cut(ui, "\n## Renders are identical at every size\n")
	if !found {
		t.Fatal("UI brief lacks identical-sizes section")
	}
	section, _, _ = strings.Cut(section, "\n## ")
	for _, want := range []string{
		"The CLI render command writes one `NAME.txt` per fixture; keep those names and write no size variants of them.",
		"Write `VIEW-80x24.txt` only for a changed view that no fixture prints, and no `VIEW-120x40.txt` or `VIEW-ascii.txt`.",
	} {
		if !strings.Contains(section, want) {
			t.Errorf("identical-sizes section lacks %q", want)
		}
	}
	if strings.Contains(section, "Write one file per view, `VIEW-80x24.txt`") {
		t.Error("identical-sizes section keeps unconditional per-view naming")
	}
}

func TestUIPassBriefCarriesRegistrySkillsForItsVendor(t *testing.T) {
	for _, vendor := range []string{"claude", "codex"} {
		t.Run(vendor, func(t *testing.T) {
			h := newHarness(t, func(o *harnessOpts) {
				o.project = func(p *registry.Project) { p.UIPassSkills = []string{"tui-design", "frontend-design"} }
				o.routesFor = func(P, W string) []clitest.Route {
					return []clitest.Route{{Tool: "slicer", Args: []string{"show", item, "--json", "--lean", "--root", W}, Stdout: uiSliceJSON(tuiFiles)}}
				}
			})
			h.cfg.Lineup[RoleUI] = []runrec.LineupEntry{{Vendor: vendor, Model: "test", Effort: "medium"}}
			requireState(t, h.start(), runrec.StateAwaitingApproval)
			seen := 0
			for _, req := range h.runner.requests() {
				has := strings.Contains(req.Brief, "## Skills\n\nLoad these skills for the UI pass: tui-design, frontend-design. If one is not available, say so in your report and go on.\n\n## UI design doc")
				if has != (req.Role == RoleUI && vendor == "claude") {
					t.Errorf("%s skills line: %v", req.Role, has)
				}
				if req.Role == RoleUI {
					seen++
				}
			}
			if seen != 1 {
				t.Fatalf("UI pass ran %d times", seen)
			}
		})
	}
}

func TestUIPassBriefOnAClaudeToCodexFallbackHasNoSkillsLine(t *testing.T) {
	h := newHarness(t, func(o *harnessOpts) {
		o.project = func(p *registry.Project) { p.UIPassSkills = []string{"tui-design"} }
		o.routesFor = func(P, W string) []clitest.Route {
			return []clitest.Route{{Tool: "slicer", Args: []string{"show", item, "--json", "--lean", "--root", W}, Stdout: uiSliceJSON(tuiFiles)}}
		}
	})
	h.cfg.Lineup[RoleUI] = []runrec.LineupEntry{{Vendor: "claude", Model: "test", Effort: "medium"}, {Vendor: "codex", Model: "test", Effort: "medium"}}
	h.runner.script = func(req Request, _ int) (Result, error) {
		if req.Role == RoleUI && req.Vendor == "claude" {
			return Result{Exit: ExitRateLimited}, nil
		}
		return Result{}, nil
	}
	requireState(t, h.start(), runrec.StateAwaitingApproval)
	var briefs []string
	for _, req := range h.runner.requests() {
		if req.Role == RoleUI {
			briefs = append(briefs, req.Brief)
		}
	}
	if len(briefs) != 2 {
		t.Fatalf("UI briefs: %d, want 2", len(briefs))
	}
	if !strings.Contains(briefs[0], "## Skills\n\nLoad these skills for the UI pass: tui-design.") {
		t.Error("claude brief lacks skills line")
	}
	if strings.Contains(briefs[1], "## Skills") || strings.Contains(briefs[1], "tui-design") {
		t.Error("codex fallback brief contains skills")
	}
}
