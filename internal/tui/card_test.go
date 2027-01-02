// SPDX-License-Identifier: GPL-3.0-or-later

package tui

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/squalor-xyz/ork/internal/daemon"
	"github.com/squalor-xyz/ork/internal/engine"
	"github.com/squalor-xyz/ork/internal/ipc"
	"github.com/squalor-xyz/ork/internal/runrec"
	"github.com/squalor-xyz/ork/internal/source"
)

// cardLive is a daemon that takes human-check marks and fix notes: it keeps
// the calls and changes the snapshot the way the daemon's next read would.
type cardLive struct {
	actionLive
	approves int
	marks    []string
	fixes    []string
	markErr  error
	fixErr   error

	renders     map[string]string // run.render: the text of each render by name
	renderErr   error
	renderCalls []string
}

// Render answers run.render from the test's texts.
func (l *cardLive) Render(_ context.Context, run, name string) (string, error) {
	l.renderCalls = append(l.renderCalls, run+"#"+name)
	if l.renderErr != nil {
		return "", l.renderErr
	}
	text, ok := l.renders[name]
	if !ok {
		return "", &ipc.Error{Code: daemon.CodeNotFound, Message: fmt.Sprintf("no render %s", name)}
	}
	return text, nil
}

func (l *cardLive) ApproveRecord(ctx context.Context, run string) (runrec.Record, error) {
	l.approves++
	return l.actionLive.ApproveRecord(ctx, run)
}

func (l *cardLive) Approve(ctx context.Context, run string) error {
	l.approves++
	return l.actionLive.Approve(ctx, run)
}

func (l *cardLive) MarkCheck(_ context.Context, run string, n int, state string) error {
	l.marks = append(l.marks, fmt.Sprintf("%s#%d=%s", run, n, state))
	if l.markErr != nil {
		return l.markErr
	}
	s := l.src.Snapshot(context.Background(), proj("ork", false))
	s.EngineRuns = append([]source.EngineRun(nil), s.EngineRuns...)
	card := *s.EngineRuns[0].Card
	card.HumanChecks = append([]runrec.HumanCheck(nil), card.HumanChecks...)
	card.HumanChecks[n-1].State = state
	s.EngineRuns[0].Card = &card
	l.src.set(s)
	return nil
}

func (l *cardLive) FileLater(_ context.Context, run string, n int) (string, error) {
	return "filed as S130", nil
}

func (l *cardLive) Fix(_ context.Context, run, note string) error {
	l.fixes = append(l.fixes, run+": "+note)
	return l.fixErr
}

const (
	humanOne   = "Open the pane on a running relay and see it move on."
	humanTwo   = "Resize to 80x24 and read the card."
	humanThree = "Press F, type a note and send it."
)

func approvalCard(checks ...runrec.HumanCheck) *runrec.ApprovalCard {
	return &runrec.ApprovalCard{
		Round: 1, Verdict: "PASS", Passed: 12, Failed: 0,
		DiffStat:  " internal/engine/engine.go | 12 ++++++++----\n internal/tui/pane.go       | 40 ++++++++++++++++++++++++++++++++++++++++\n 2 files changed, 48 insertions(+), 4 deletions(-)",
		Untracked: []string{"internal/tui/card.go"}, HumanChecks: checks,
	}
}

func openChecksThree() []runrec.HumanCheck {
	return []runrec.HumanCheck{{Text: humanOne}, {Text: humanTwo}, {Text: humanThree}}
}

// cardHarness opens the pane on an awaiting-approval run with an approval card.
func cardHarness(t *testing.T, card *runrec.ApprovalCard, fs ...source.EngineFinding) *harness {
	t.Helper()
	return cardHarnessID(t, "engine", card, fs...)
}

// cardHarnessID is cardHarness with the given engine run id, so a fixture can
// draw the card on a run with an id of the real length (S1947).
func cardHarnessID(t *testing.T, id string, card *runrec.ApprovalCard, fs ...source.EngineFinding) *harness {
	t.Helper()
	h := actionHarnessID(t, id, "awaiting-approval", "")
	s := h.src.Snapshot(context.Background(), proj("ork", false))
	s.EngineRuns = append([]source.EngineRun(nil), s.EngineRuns...)
	s.EngineRuns[0].Findings, s.EngineRuns[0].Card = fs, card
	h.src.set(s)
	h.m.byName["ork"].snap.EngineRuns[0].Findings = fs
	h.m.byName["ork"].snap.EngineRuns[0].Card = card
	h.m.cfg.Live = &cardLive{actionLive: actionLive{src: h.src}}
	h.deliver(press("enter"))
	if v := h.view(); !strings.Contains(v, "Run "+id) {
		t.Fatalf("Enter must open the pane:\n%s", v)
	}
	return h
}

func (h *harness) live() *cardLive { return h.m.cfg.Live.(*cardLive) }

func TestCardLandCheckIgnoresOldReplies(t *testing.T) {
	h := landWarningHarness(t, approvalCard())
	old := exec(h.m.fetchLandCheck())
	h.live().landCheck.Blockers = []string{"latest.go"}
	h.deliver(noticeMsg{project: "ork"})
	for _, msg := range old {
		h.deliver(msg)
	}
	if !strings.Contains(h.view(), "latest.go") {
		t.Fatal("old refresh replaced latest warning")
	}
	h.deliver(press("esc"))
	_, command := h.m.Update(press("enter"))
	closed := exec(command)
	h.deliver(press("esc"))
	h.live().landCheck.Blockers = []string{"reopened.go"}
	h.deliver(press("enter"))
	for _, msg := range closed {
		h.deliver(msg)
	}
	if !strings.Contains(h.view(), "reopened.go") {
		t.Fatal("closed pane reply replaced reopened pane warning")
	}
}

func landWarningHarness(t *testing.T, card *runrec.ApprovalCard) *harness {
	t.Helper()
	h := cardHarness(t, card)
	h.deliver(press("esc"))
	h.live().landCheck = engine.LandCheck{Base: "main", Blockers: []string{"a.go", "b.go"}}
	h.live().landCalls = nil
	h.deliver(press("enter"))
	return h
}

func TestCardShowsLandWarningWithBlockers(t *testing.T) {
	h := landWarningHarness(t, approvalCard())
	v := h.view()
	warning, approve := strings.Index(v, "Landing will stop:"), strings.Index(v, "a approve")
	// Styled hint text is stripped by view.
	if warning < 0 || !strings.Contains(v, "a.go, b.go") || approve < warning {
		t.Fatalf("missing warning before approve: %s", v)
	}
	h.deliver(press("a"))
	if h.live().approves != 1 {
		t.Fatal("landing warning blocked approval")
	}
}

func TestCardLandWarningTruncatesLongLists(t *testing.T) {
	h := landWarningHarness(t, approvalCard())
	h.live().landCheck.Blockers = []string{"a.go", "b.go", "c.go", "fourth-file.go", "e.go"}
	h.deliver(noticeMsg{project: "ork"})
	v := strings.Join(strings.Fields(strings.ReplaceAll(h.view(), "\u2502", " ")), " ")
	if !strings.Contains(v, "a.go, b.go, c.go (+2 more)") || strings.Contains(v, "fourth-file.go") {
		t.Fatalf("warning list not truncated: %s", v)
	}
}

func TestCardWithoutBlockersLooksAsBefore(t *testing.T) {
	h := cardHarness(t, approvalCard())
	before := h.view()
	h.live().landCheck.Blockers = []string{"a.go"}
	h.deliver(noticeMsg{project: "ork"})
	if !strings.Contains(h.view(), "Landing will stop:") {
		t.Fatal("refresh never displayed blocker")
	}
	h.live().landCheck.Blockers = nil
	h.deliver(noticeMsg{project: "ork"})
	if got := h.view(); got != before {
		t.Fatalf("clean card changed:\n%s", got)
	}
}

func TestCardLandWarningOutlastsTheLandNoteAt80x24(t *testing.T) {
	checks := openChecksThree()
	// Extra checks leave room for the warning only when the land note drops.
	checks = append(checks, runrec.HumanCheck{Text: "Check four."}, runrec.HumanCheck{Text: "Check five."}, runrec.HumanCheck{Text: "Check six."})
	h := landWarningHarness(t, approvalCard(checks...))
	h.m.Update(tea.WindowSizeMsg{Width: 80, Height: 24})
	v := plainView(h.m)
	if !strings.Contains(v, "Landing will stop:") || strings.Contains(v, "Approve lands it") {
		t.Fatalf("land note should drop before warning: %s", v)
	}
}

func TestCardLandWarningStaysOrDropsWhole(t *testing.T) {
	for height := 1; height <= 30; height++ {
		t.Run(fmt.Sprint(height), func(t *testing.T) {
			checks := openChecksThree()
			for len(checks) < 9 {
				checks = append(checks, runrec.HumanCheck{Text: "Another human check."})
			}
			h := landWarningHarness(t, approvalCard(checks...))
			// The 60-column pane is the content area of an 80-column terminal.
			lines := h.m.paneLines(60, height, "")
			view := strings.Join(strings.Fields(sgr.ReplaceAllString(strings.Join(lines, "\n"), "")), " ")
			const warning = "Landing will stop: main has uncommitted changes to a.go, b.go. Commit, stash or remove them first."
			if height == 20 && !strings.Contains(view, warning) {
				t.Fatalf("roomy pane should show the whole warning: %s", view)
			}
			if strings.Contains(view, "Landing will stop:") && !strings.Contains(view, warning) {
				t.Fatalf("height %d shows a partial landing warning: %s", height, view)
			}
		})
	}
}

func TestCardChecksLandingWhenThePaneOpensAndOnEachRefresh(t *testing.T) {
	h := landWarningHarness(t, approvalCard())
	if len(h.live().landCalls) != 1 || h.live().landCalls[0] != "engine" || !strings.Contains(h.view(), "Landing will stop:") {
		t.Fatal("pane open did not fetch the run's landing warning")
	}
	h.m.View()
	h.m.Update(tea.WindowSizeMsg{Width: 80, Height: 24})
	if len(h.live().landCalls) != 1 {
		t.Fatal("redraw fetched landing check")
	}
	other := proj("elsewhere", false)
	h.m.byName[other.Name] = &projectState{reg: other, snap: source.Snapshot{Project: other}}
	h.deliver(snapshotMsg{name: other.Name, snap: source.Snapshot{Project: other}})
	if len(h.live().landCalls) != 1 {
		t.Fatal("unrelated notice fetched landing check")
	}
	h.live().landCheck.Blockers = []string{"refreshed.go"}
	h.deliver(noticeMsg{project: "ork"})
	if len(h.live().landCalls) != 2 || !strings.Contains(h.view(), "refreshed.go") {
		t.Fatal("matching notice did not refresh warning")
	}
	h.deliver(press("esc"))
	h.live().landCheck.Blockers = []string{"reopened.go"}
	h.deliver(press("enter"))
	if len(h.live().landCalls) != 3 || !strings.Contains(h.view(), "reopened.go") {
		t.Fatal("reopened pane kept a stale warning")
	}
	h.live().action("engine", runrec.StateImplement)
	h.deliver(noticeMsg{project: "ork"})
	if len(h.live().landCalls) != 3 || strings.Contains(h.view(), "Landing will stop:") {
		t.Fatal("run leaving approval kept warning or fetched git")
	}
	// Return to approval before the new read finishes: an old card's warning
	// must not reappear while that command is pending.
	snap := h.src.Snapshot(context.Background(), proj("ork", false))
	snap.EngineRuns = append([]source.EngineRun(nil), snap.EngineRuns...)
	snap.EngineRuns[0].State = runrec.StateAwaitingApproval
	h.m.Update(snapshotMsg{name: "ork", snap: snap})
	if strings.Contains(h.view(), "Landing will stop:") {
		t.Fatal("old warning returned before new approval check finished")
	}
}

func TestCardShowsNothingWhenTheCheckErrors(t *testing.T) {
	for _, callError := range []bool{false, true} {
		t.Run(fmt.Sprint(callError), func(t *testing.T) {
			h := landWarningHarness(t, approvalCard())
			if !strings.Contains(h.view(), "Landing will stop:") {
				t.Fatal("warning never loaded")
			}
			if callError {
				h.live().landErr = errors.New("git unavailable")
			} else {
				h.live().landCheck.Error = "git unavailable"
			}
			h.deliver(noticeMsg{project: "ork"})
			v := h.view()
			if strings.Contains(v, "Landing will stop:") || strings.Contains(v, "git unavailable") {
				t.Fatalf("failed check displayed a warning: %s", v)
			}
		})
	}
}

func TestCardShowsLandingBranchReason(t *testing.T) {
	h := landWarningHarness(t, approvalCard())
	h.live().landCheck = engine.LandCheck{Reason: "the main checkout is on the slice branch S217"}
	h.deliver(noticeMsg{project: "ork"})
	if v := strings.Join(strings.Fields(h.view()), " "); !strings.Contains(v, "Landing will stop: the main checkout is on the slice branch S217") {
		t.Fatalf("missing branch warning: %s", v)
	}
}

func TestCardLandWarningGoldens(t *testing.T) {
	for _, size := range []struct{ w, h int }{{80, 24}, {100, 30}} {
		t.Run(fmt.Sprintf("%dx%d", size.w, size.h), func(t *testing.T) {
			h := landWarningHarness(t, approvalCard(openChecksThree()...))
			h.m.cfg.Theme = NewTheme(true)
			h.m.Update(tea.WindowSizeMsg{Width: size.w, Height: size.h})
			checkGolden(t, fmt.Sprintf("pane-approval-card-landwarn-%dx%d-mono.txt", size.w, size.h), h.m.View().Content)
		})
	}
}

func TestApprovalCardShowsVerdictTestsDiffstat(t *testing.T) {
	h := cardHarness(t, approvalCard(openChecksThree()...))
	v := h.view()
	for _, want := range []string{
		"Gate PASS (round 1)", "Tests: 12 passed, 0 failed",
		"Diff: 2 files, +48 -4, 1 new file",
	} {
		if !strings.Contains(v, want) {
			t.Errorf("the card lacks %q:\n%s", want, v)
		}
	}
	// The per-file lines fill the room above the footer on a tall terminal.
	h.m.Update(tea.WindowSizeMsg{Width: 120, Height: 40})
	if v := plainView(h.m); !strings.Contains(v, "internal/tui/pane.go") || !strings.Contains(v, "internal/tui/card.go      | (new)") {
		t.Errorf("the per-file diff stat is missing at 120x40:\n%s", v)
	}
}

// The card names the output strings no render shows, in the warning style
// (S1831).
func TestCardRendersLineNamesUnrendered(t *testing.T) {
	const want = `No render shows: "alpha line", "beta line"`
	card := rendersCard()
	card.Unrendered = []string{"alpha line", "beta line"}
	h := cardHarness(t, card)
	if v := h.at(120, 40); !strings.Contains(v, want) {
		t.Errorf("the card lacks %q:\n%s", want, v)
	}
	th := h.m.cfg.Theme
	if th.Warn.Render(want) == th.Dim.Render(want) {
		t.Fatal("the harness theme cannot tell Warn from Dim")
	}
	if lines := h.m.rendersLine(card, 80); len(lines) != 2 || lines[1] != th.Warn.Render(want) {
		t.Errorf("renders lines = %q, want the warning in the Warn style second", lines)
	}
	if v := cardHarness(t, rendersCard()).at(120, 40); strings.Contains(v, "No render shows") {
		t.Errorf("a card with nothing unrendered shows the line:\n%s", v)
	}
}

// S1879: the warning takes at most two wrapped lines, then a count of the
// output strings it leaves out.
func TestCardUnrenderedCapped(t *testing.T) {
	var long []string
	for i := range 10 {
		long = append(long, fmt.Sprintf("output string %d that no render shows in the card", i))
	}
	card := rendersCard()
	card.Unrendered = long
	h := cardHarness(t, card)
	lines := h.m.rendersLine(card, 60)
	if len(lines) != 4 {
		t.Fatalf("renders lines = %d, want the renders line and three warning lines:\n%q", len(lines), lines)
	}
	warn := lines[1:]
	plain := make([]string, len(warn))
	for i, l := range warn {
		plain[i] = stripANSI(l)
		if want := h.m.cfg.Theme.Warn.Render(plain[i]); l != want {
			t.Errorf("warning line %d is not in the Warn style: %q", i, l)
		}
	}
	if !strings.HasPrefix(plain[0], "No render shows: ") || strings.Contains(plain[1], "No render shows") {
		t.Fatalf("the warning does not open with the two wrapped lines:\n%q", plain)
	}
	body := plain[0] + " " + plain[1]
	shown := 0
	for shown < len(long) && strings.Contains(body, fmt.Sprintf("%q", long[shown])) {
		shown++
	}
	if shown == 0 || shown == len(long) {
		t.Fatalf("the two lines show %d of %d strings, want some and not all:\n%q", shown, len(long), plain)
	}
	if want := fmt.Sprintf("+%d more; see the gate brief", len(long)-shown); plain[2] != want {
		t.Errorf("marker line = %q, want %q", plain[2], want)
	}
	// Two short strings fit in one line, with no marker.
	short := rendersCard()
	short.Unrendered = []string{"alpha line", "beta line"}
	if lines := cardHarness(t, short).m.rendersLine(short, 60); len(lines) != 2 || stripANSI(lines[1]) != `No render shows: "alpha line", "beta line"` {
		t.Errorf("two short strings render as %q, want one warning line and no marker", lines)
	}
}

func TestApprovalCardPrintsRelianceLine(t *testing.T) {
	c := approvalCard(openChecksThree()...)
	c.Passed = 0
	c.RelianceOnRound = true
	h := cardHarness(t, c)
	h.m.Update(tea.WindowSizeMsg{Width: 120, Height: 40})
	v := plainView(h.m)
	if !strings.Contains(v, "Gate PASS (round 1)  Tests: relied on ork round results") || strings.Contains(v, "0 passed, 0 failed") {
		t.Fatalf("reliance summary missing or shows zero counts:\n%s", v)
	}
}

func TestCardSummaryGateInCode(t *testing.T) {
	c := approvalCard()
	c.Passed = 0
	c.RelianceOnRound = true
	c.GateInCode = true
	got := cardHarness(t, c).m.cardSummary(c, 120)
	if want := "Gate PASS in code (round 1)  Tests: relied on ork round results"; len(got) == 0 || sgr.ReplaceAllString(got[0], "") != want {
		t.Fatalf("first card line %q, want %q", got, want)
	}
}

// Approval is the owner's confirm of the whole landing, so the card says what
// it does before the owner presses a (S119, adj 162, adj 152).
func TestApprovalCardSaysApprovalLandsAndCleansUp(t *testing.T) {
	h := cardHarness(t, approvalCard(openChecksThree()...))
	v := h.view()
	if !strings.Contains(v, "Approve lands it, then removes its worktree and branch.") {
		t.Errorf("the card does not say what approval does:\n%s", v)
	}
	// It sits between the human checks and the key line.
	if i, j, k := strings.Index(v, "Human checks"), strings.Index(v, "Approve lands"), strings.Index(v, "esc close pane"); !(i < j && j < k) {
		t.Errorf("order: checks %d, landing note %d, keys %d:\n%s", i, j, k, v)
	}
}

// With the project's push setting on, the line says the landing pushes too.
func TestApprovalCardSaysApprovalPushesWhenTheProjectPushes(t *testing.T) {
	h := cardHarness(t, approvalCard(openChecksThree()...))
	h.m.byName["ork"].reg.Push = true
	v := h.view()
	if !strings.Contains(v, "Approve lands and pushes it, then removes its worktree and branch.") {
		t.Errorf("the card does not say it pushes:\n%s", v)
	}
	if strings.Contains(v, "Approve lands it, then") {
		t.Errorf("the card keeps the no-push line:\n%s", v)
	}
	for _, size := range []struct{ w, h int }{{80, 24}, {120, 40}} {
		h.m.Update(tea.WindowSizeMsg{Width: size.w, Height: size.h})
		checkGolden(t, fmt.Sprintf("pane-approval-card-push-%dx%d-mono-false.txt", size.w, size.h), h.m.View().Content)
	}
}

func TestApprovalCardIsOnlyForARunAwaitingApprovalWithACard(t *testing.T) {
	for name, tc := range map[string]struct {
		state string
		card  *runrec.ApprovalCard
	}{
		"no card":   {"awaiting-approval", nil},
		"implement": {"implement", approvalCard(openChecksThree()...)},
		"paused":    {"paused", approvalCard(openChecksThree()...)},
		"stopped":   {"stopped", approvalCard(openChecksThree()...)},
	} {
		t.Run(name, func(t *testing.T) {
			h := actionHarness(t, tc.state, "")
			s := h.src.Snapshot(context.Background(), proj("ork", false))
			s.EngineRuns = append([]source.EngineRun(nil), s.EngineRuns...)
			s.EngineRuns[0].Card = tc.card
			h.src.set(s)
			h.m.byName["ork"].snap.EngineRuns[0].Card = tc.card
			h.deliver(press("enter"))
			v := h.view()
			for _, not := range []string{"Gate PASS", "Human checks", "F fix"} {
				if strings.Contains(v, not) {
					t.Errorf("shows %q:\n%s", not, v)
				}
			}
		})
	}
}

func TestApprovalCardListsOwnerFindingsAndHumanChecks(t *testing.T) {
	checks := openChecksThree()
	checks[0].State = runrec.CheckTicked
	checks[1].State = runrec.CheckLater
	h := cardHarness(t, approvalCard(checks...), laterOne, ownerNote)
	v := h.view()
	for _, want := range []string{
		"Owner question, not blocking: Should the cache be shared?", "Recommended: per-project.",
		"Human checks (1 of 3 open)",
		"1 [x] " + humanOne,
		"2 [~] " + humanTwo + " (later)",
		"3 [ ] " + humanThree,
	} {
		if !strings.Contains(v, want) {
			t.Errorf("the card lacks %q:\n%s", want, v)
		}
	}
	// The owner finding comes before the human checks, and both after the verdict.
	at := func(s string) int { return strings.Index(v, s) }
	if !(at("Gate PASS") < at("Owner question") && at("Owner question") < at("Human checks")) {
		t.Errorf("order of verdict, owner findings, human checks:\n%s", v)
	}
}

func TestApprovalCardWithoutHumanChecks(t *testing.T) {
	h := cardHarness(t, approvalCard())
	v := h.view()
	if !strings.Contains(v, "Human checks: none") || !strings.Contains(v, "a approve") {
		t.Errorf("a card without checks:\n%s", v)
	}
	h.deliver(press("a"))
	if h.live().approves != 1 {
		t.Error("a card without human checks approves at once")
	}
}

func TestApprovalCardNamesChecksItCouldNotRead(t *testing.T) {
	card := approvalCard()
	card.ChecksError = "slicer show: locked"
	h := cardHarness(t, card)
	if v := h.view(); !strings.Contains(v, "Human checks: not read (slicer show: locked)") {
		t.Errorf("unreadable checks:\n%s", v)
	}
}

func TestApprovalCardDigitsMarkHumanChecks(t *testing.T) {
	h := cardHarness(t, approvalCard(openChecksThree()...))
	live := h.live()
	// Each press moves the check on: ticked, later, open again.
	h.deliver(press("2"))
	if v := h.view(); !strings.Contains(v, "2 [x] "+humanTwo) || !strings.Contains(v, "Human checks (2 of 3 open)") {
		t.Fatalf("first press:\n%s", v)
	}
	h.deliver(press("2"))
	if v := h.view(); !strings.Contains(v, "2 [~] "+humanTwo+" (later)") {
		t.Fatalf("second press:\n%s", v)
	}
	h.deliver(press("2"))
	if v := h.view(); !strings.Contains(v, "2 [ ] "+humanTwo) {
		t.Fatalf("third press:\n%s", v)
	}
	if got := strings.Join(live.marks, " "); got != "engine#2=ticked engine#2=later engine#2=" {
		t.Errorf("calls %q", got)
	}
	// A digit beyond the last check does nothing.
	h.deliver(press("4"))
	h.deliver(press("9"))
	if len(live.marks) != 3 {
		t.Errorf("calls %q", live.marks)
	}
}

func TestApprovalCardMarkErrorIsShown(t *testing.T) {
	h := cardHarness(t, approvalCard(openChecksThree()...))
	h.live().markErr = fmt.Errorf("the slice is gate, not awaiting approval")
	h.deliver(press("1"))
	if v := h.view(); !strings.Contains(v, "not awaiting approval") || !strings.Contains(v, "1 [ ] "+humanOne) {
		t.Errorf("mark error:\n%s", v)
	}
}

// wideView is the view at 120x40, where the status line does not wrap.
func wideView(h *harness) string {
	h.m.Update(tea.WindowSizeMsg{Width: 120, Height: 40})
	return plainView(h.m)
}

func TestApproveNeedsEveryHumanCheckTickedOrLater(t *testing.T) {
	h := cardHarness(t, approvalCard(openChecksThree()...))
	live := h.live()
	h.deliver(press("a"))
	if v := wideView(h); live.approves != 0 || !strings.Contains(v, "Approve needs every human check marked; open: 1, 2, 3 (press the number)") {
		t.Fatalf("approve with all open (calls %d):\n%s", live.approves, v)
	}
	h.deliver(press("1"))
	h.deliver(press("2"))
	h.deliver(press("2"))
	h.deliver(press("a"))
	if v := wideView(h); live.approves != 0 || !strings.Contains(v, "Approve needs every human check marked; open: 3 (press the number)") {
		t.Fatalf("approve with one open (calls %d):\n%s", live.approves, v)
	}
	h.deliver(press("3"))
	h.deliver(press("a"))
	if live.approves != 1 {
		t.Fatalf("approve with every check resolved made %d calls", live.approves)
	}
}

func TestApproveFromTheOverviewAlsoNeedsTheChecks(t *testing.T) {
	h := cardHarness(t, approvalCard(openChecksThree()...))
	h.deliver(press("esc"))
	h.deliver(press("a"))
	if v := wideView(h); h.live().approves != 0 || !strings.Contains(v, "Approve needs every human check marked; 3 open; enter opens the card") {
		t.Fatalf("approve on the row (calls %d):\n%s", h.live().approves, v)
	}
}

func TestFixKeyOpensANoteFieldAndSendsIt(t *testing.T) {
	h := cardHarness(t, approvalCard(openChecksThree()...))
	live := h.live()
	h.deliver(press("F"))
	v := h.view()
	if !strings.Contains(v, "Fix note: ") || !strings.Contains(v, "enter sends the note to a fix round; esc back to card") {
		t.Fatalf("F must open the note field:\n%s", v)
	}
	// The field owns the keys, the action letters and digits included.
	typeAnswer(h, "tidy 2 and a")
	if h.m.pane.input.Value() != "tidy 2 and a" || len(live.marks) != 0 || live.approves != 0 || len(live.fixes) != 0 {
		t.Fatalf("typing reached the card: field %q, marks %v, approves %d", h.m.pane.input.Value(), live.marks, live.approves)
	}
	if v := h.view(); !strings.Contains(v, "Fix note: tidy 2 and a") {
		t.Errorf("the field shows the text:\n%s", v)
	}
	h.deliver(press("enter"))
	if len(live.fixes) != 1 || live.fixes[0] != "engine: tidy 2 and a" {
		t.Fatalf("fixes %q", live.fixes)
	}
	if h.m.pane == nil || h.m.pane.fixing || h.m.pane.input.Value() != "" {
		t.Errorf("the field must close once the note is sent: %+v", h.m.pane)
	}
}

func TestFixNoteMustNotBeEmptyAndEscGoesBack(t *testing.T) {
	h := cardHarness(t, approvalCard(openChecksThree()...))
	live := h.live()
	h.deliver(press("F"))
	h.deliver(press("enter"))
	if v := h.view(); len(live.fixes) != 0 || !strings.Contains(v, "Fix note must not be empty") || !strings.Contains(v, "Fix note: ") {
		t.Fatalf("empty note:\n%s", v)
	}
	typeAnswer(h, "x")
	h.deliver(press("esc"))
	if h.m.pane == nil || h.m.pane.fixing || h.m.pane.input.Value() != "" {
		t.Fatalf("esc must close the field and keep the pane: %+v", h.m.pane)
	}
	if v := h.view(); !strings.Contains(v, "Gate PASS") || strings.Contains(v, "Fix note:") {
		t.Errorf("back on the card:\n%s", v)
	}
	h.deliver(press("esc"))
	if h.m.pane != nil {
		t.Error("a second esc closes the pane")
	}
}

func TestFixFailureKeepsTheNote(t *testing.T) {
	h := cardHarness(t, approvalCard(openChecksThree()...))
	h.live().fixErr = fmt.Errorf("the round limit of 8 implementer rounds was reached")
	h.deliver(press("F"))
	typeAnswer(h, "one more")
	h.deliver(press("enter"))
	v := h.view()
	if !strings.Contains(v, "round limit") || !strings.Contains(v, "Fix note: one more") {
		t.Errorf("a failed fix keeps the field and its text:\n%s", v)
	}
}

func TestFixKeyNeedsADaemonThatTakesFixes(t *testing.T) {
	h := cardHarness(t, approvalCard(openChecksThree()...))
	h.m.cfg.Live = &actionLive{src: h.src}
	h.deliver(press("F"))
	if v := h.view(); !strings.Contains(v, "cannot send fixes") || strings.Contains(v, "Fix note:") {
		t.Errorf("a connection without fixes:\n%s", v)
	}
}

func TestFixKeyDoesNotTakeOverFileSlice(t *testing.T) {
	h := cardHarness(t, approvalCard(), laterOne)
	v := h.view()
	if hint := wideHint(h); !strings.Contains(hint, "F fix round") || !strings.Contains(hint, "f file slice") {
		t.Errorf("the key line:\n%s", v)
	}
	h.deliver(press("f"))
	if v := h.view(); !strings.Contains(v, "slicer add 'Add a --json flag to ork status'") || h.m.pane.fixing {
		t.Errorf("f still files a later finding:\n%s", v)
	}
}

func TestCardMarksWaitForAnyPendingCheck(t *testing.T) {
	h := cardHarness(t, approvalCard(openChecksThree()...))
	// Hold the first call: it has started and not returned. The daemon takes
	// one mark at a time (the run is busy while it applies one).
	_, first := h.m.Update(press("1"))
	if first == nil {
		t.Fatal("the first mark made no call")
	}
	for _, key := range []string{"1", "2"} {
		if _, again := h.m.Update(press(key)); again != nil {
			t.Errorf("a mark of check %s went out while the first is pending", key)
		}
		if v := h.view(); !strings.Contains(v, "mark of check 1 is pending") {
			t.Errorf("the status names the pending mark after %s:\n%s", key, v)
		}
	}
	// Once the first call returns, the next mark goes out.
	h.deliver(first())
	if _, next := h.m.Update(press("2")); next == nil {
		t.Error("a mark waited after the first returned")
	}
}

func TestApprovalCardGoldens(t *testing.T) {
	checks := openChecksThree()
	checks[0].State = runrec.CheckTicked
	checks[1].State = runrec.CheckLater
	for _, size := range []struct{ w, h int }{{80, 24}, {120, 40}} {
		for _, mono := range []bool{false, true} {
			t.Run(fmt.Sprintf("%dx%d-mono-%t", size.w, size.h, mono), func(t *testing.T) {
				h := cardHarness(t, approvalCard(checks...), laterOne, ownerNote)
				h.m.cfg.Theme = NewTheme(mono)
				h.m.Update(tea.WindowSizeMsg{Width: size.w, Height: size.h})
				got := h.m.View().Content
				checkGolden(t, fmt.Sprintf("pane-approval-card-%dx%d-mono-%t.txt", size.w, size.h, mono), got)
				// The card's whole footer fits: verdict, owner finding, checks, keys.
				plain := sgr.ReplaceAllString(got, "")
				requireOwnerFindingWhole(t, plain)
				// A finding line is shown whole or dropped whole: no line is cut inside a quote.
				for _, line := range strings.Split(plain, "\n") {
					if strings.Count(line, `"`)%2 == 1 {
						t.Errorf("%dx%d: a line ends in an unclosed quote: %q", size.w, size.h, line)
					}
				}
				for _, want := range []string{"Run engine", "Gate PASS", "Owner question, not blocking", "Recommended: per-project.", "Human checks (1 of 3 open)", "[~] " + humanTwo, "o answer", "f file slice", "esc close pane"} {
					if !strings.Contains(plain, want) {
						t.Errorf("%dx%d lacks %q:\n%s", size.w, size.h, want, plain)
					}
				}
			})
		}
	}
}

// The live connection sends fixes and marks through the daemon's run.fix and
// run.check.
func TestDaemonFixAndCheckWire(t *testing.T) {
	var _ cardActor = (*Daemon)(nil)
	var seen []daemon.RunAction
	var methods []string
	d, _, _, _ := requestServer(t, func(_ context.Context, method string, params json.RawMessage) (any, error) {
		var a daemon.RunAction
		if err := json.Unmarshal(params, &a); err != nil {
			return nil, err
		}
		methods, seen = append(methods, method), append(seen, a)
		return daemon.RunReply{}, nil
	})
	if err := d.Fix(context.Background(), "engine", "Rename it."); err != nil {
		t.Fatal(err)
	}
	if err := d.MarkCheck(context.Background(), "engine", 2, "later"); err != nil {
		t.Fatal(err)
	}
	if err := d.MarkCheck(context.Background(), "engine", 2, ""); err != nil {
		t.Fatal(err)
	}
	if strings.Join(methods, " ") != "run.fix run.check run.check" ||
		!reflect.DeepEqual(seen[0], daemon.RunAction{Run: "engine", Text: "Rename it."}) ||
		!reflect.DeepEqual(seen[1], daemon.RunAction{Run: "engine", Check: 2, State: "later"}) ||
		!reflect.DeepEqual(seen[2], daemon.RunAction{Run: "engine", Check: 2}) {
		t.Errorf("requests %v %+v", methods, seen)
	}
}

// The live connection reads a render through run.render and preserves the
// missing-file code. Action formatting retains that code; viewers omit it.
func TestDaemonRenderWire(t *testing.T) {
	var _ renderReader = (*Daemon)(nil)
	var methods []string
	var seen []daemon.RunAction
	d, _, _, _ := requestServer(t, func(_ context.Context, method string, params json.RawMessage) (any, error) {
		var a daemon.RunAction
		if err := json.Unmarshal(params, &a); err != nil {
			return nil, err
		}
		methods, seen = append(methods, method), append(seen, a)
		if a.Name == "gone-80x24.txt" {
			return nil, &ipc.Error{Code: daemon.CodeNotFound, Message: "no render gone-80x24.txt for run engine"}
		}
		return daemon.RenderReply{Name: a.Name, Text: "Run engine\nGate PASS"}, nil
	})
	text, err := d.Render(context.Background(), "engine", "x-80x24.txt")
	if err != nil || text != "Run engine\nGate PASS" {
		t.Fatalf("render: %q, %v", text, err)
	}
	_, err = d.Render(context.Background(), "engine", "gone-80x24.txt")
	var wire *ipc.Error
	if !errors.As(err, &wire) || wire.Code != daemon.CodeNotFound {
		t.Fatalf("a refused render: %v", err)
	}
	if got := actionError(err); got != daemon.CodeNotFound+": no render gone-80x24.txt for run engine" {
		t.Errorf("action error %q", got)
	}
	if strings.Join(methods, " ") != "run.render run.render" ||
		!reflect.DeepEqual(seen[0], daemon.RunAction{Run: "engine", Name: "x-80x24.txt"}) ||
		!reflect.DeepEqual(seen[1], daemon.RunAction{Run: "engine", Name: "gone-80x24.txt"}) {
		t.Errorf("requests %v %+v", methods, seen)
	}
}

// The refusal at the narrowest standard size: the status line sits in the
// card's footer and the checks stay visible beside it.
// An owner finding drops whole when the pane is short: its question never
// shows without the recommendation that ends it.
func requireOwnerFindingWhole(t *testing.T, plain string) {
	t.Helper()
	if strings.Contains(plain, "Should the cache be") && !strings.Contains(plain, "Recommended: per-project.") {
		t.Errorf("an owner finding is cut off:\n%s", plain)
	}
}

func TestApprovalRefusedGolden(t *testing.T) {
	for _, mono := range []bool{false, true} {
		t.Run(fmt.Sprint(mono), func(t *testing.T) {
			checks := openChecksThree()
			checks[0].State = runrec.CheckTicked
			h := cardHarness(t, approvalCard(checks...), ownerNote)
			h.m.cfg.Theme = NewTheme(mono)
			h.deliver(press("a"))
			h.m.Update(tea.WindowSizeMsg{Width: 80, Height: 24})
			got := h.m.View().Content
			checkGolden(t, fmt.Sprintf("pane-approval-refused-80x24-mono-%t.txt", mono), got)
			plain := sgr.ReplaceAllString(got, "")
			if !strings.Contains(plain, "Approve needs every human check marked; open: 2, 3") {
				t.Errorf("the refusal is not in the footer:\n%s", plain)
			}
			requireOwnerFindingWhole(t, plain)
		})
	}
}

func TestWrappedHumanCheckHangsUnderItsText(t *testing.T) {
	long := "Open the pane on a running relay, let it finish, and see the pane move on to the next running run within a couple of seconds."
	h := cardHarness(t, approvalCard())
	lines := h.m.cardChecks(approvalCard(runrec.HumanCheck{Text: long, State: runrec.CheckLater}), 40)
	lines = lines[1:] // the heading
	if len(lines) < 3 {
		t.Fatalf("the check should wrap over several lines: %q", lines)
	}
	for i, l := range lines {
		plain := sgr.ReplaceAllString(l, "")
		if len(plain) > 40 {
			t.Errorf("line %d is %d wide: %q", i, len(plain), plain)
		}
		if i == 0 && !strings.HasPrefix(plain, "1 [~] Open the pane") {
			t.Errorf("first line %q", plain)
		}
		if i > 0 && (!strings.HasPrefix(plain, "      ") || strings.HasPrefix(plain, "       ")) {
			t.Errorf("line %d does not start its text at column 6: %q", i, plain)
		}
	}
	if last := sgr.ReplaceAllString(lines[len(lines)-1], ""); !strings.HasSuffix(last, "(later)") {
		t.Errorf("the later mark ends the last line: %q", last)
	}
}

func TestHumanChecksLabelIsAHeadingWhateverTheCase(t *testing.T) {
	for name, card := range map[string]*runrec.ApprovalCard{
		"none":     approvalCard(),
		"not read": func() *runrec.ApprovalCard { c := approvalCard(); c.ChecksError = "slicer show: locked"; return c }(),
		"open":     approvalCard(openChecksThree()...),
	} {
		t.Run(name, func(t *testing.T) {
			h := cardHarness(t, card)
			h.m.cfg.Theme = NewTheme(false)
			want := NewTheme(false).Heading.Render("Human checks")
			if got := h.m.View().Content; !strings.Contains(got, want) {
				t.Errorf("the label is not a heading; want %q in the view", want)
			}
		})
	}
}

func TestFixKeyIsShiftFAndNothingElse(t *testing.T) {
	// A terminal that reports the text of the shifted key, and one that does not.
	for name, msg := range map[string]tea.KeyPressMsg{
		"text":   {Code: 'f', Mod: tea.ModShift, Text: "F"},
		"legacy": {Code: 'f', Mod: tea.ModShift},
		"plain":  press("F"),
	} {
		t.Run(name, func(t *testing.T) {
			h := cardHarness(t, approvalCard(openChecksThree()...))
			h.deliver(msg)
			if !h.m.pane.fixing {
				t.Errorf("shift-f did not open the note field:\n%s", h.view())
			}
		})
	}
	for _, k := range []string{"e", "f", "E"} {
		t.Run("not "+k, func(t *testing.T) {
			h := cardHarness(t, approvalCard(openChecksThree()...))
			h.deliver(press(k))
			if h.m.pane.fixing || h.m.confirm != nil {
				t.Errorf("%s opened a fix note or a confirmation", k)
			}
		})
	}
}

func TestDiffLineIsOneShortLine(t *testing.T) {
	for stat, want := range map[string]string{
		" a.go | 2 +-\n 2 files changed, 48 insertions(+), 4 deletions(-)": "2 files, +48 -4",
		" 1 file changed, 1 insertion(+)":                                  "1 file, +1 -0",
		" 1 file changed, 3 deletions(-)":                                  "1 file, +0 -3",
		"":                                                                 "none",
		" something unexpected":                                            "none",
	} {
		if got := diffLine(stat); got != want {
			t.Errorf("diffLine(%q) = %q, want %q", stat, got, want)
		}
	}
}

// At 80x24 the card leaves a line for the header that names the run.
func TestApprovalCardKeepsTheRunHeaderAt80x24(t *testing.T) {
	checks := openChecksThree()
	checks[1].State = runrec.CheckLater
	for _, fs := range [][]source.EngineFinding{nil, {laterOne, ownerNote}} {
		h := cardHarness(t, approvalCard(checks...), fs...)
		h.m.Update(tea.WindowSizeMsg{Width: 80, Height: 24})
		v := plainView(h.m)
		if lines := strings.Split(v, "\n"); len(lines) > 24 {
			t.Errorf("%d lines at 80x24", len(lines))
		}
		for _, want := range []string{"Run engine", "Gate PASS", "Diff: 2 files, +48 -4, 1 new file", "Human checks", "close pane"} {
			if !strings.Contains(v, want) {
				t.Errorf("findings %d: 80x24 lacks %q:\n%s", len(fs), want, v)
			}
		}
		if rowsWith(v, "Diff:") != 1 {
			t.Errorf("the diff summary must be one line:\n%s", v)
		}
	}
}

// The card's calls are described in words, not as commands: there is no ork
// command for them.
func TestCardStatusWords(t *testing.T) {
	h := cardHarness(t, approvalCard(openChecksThree()...))
	for _, step := range []struct{ key, pending, done string }{
		{"2", "marking check 2 done", "check 2 marked done"},
		{"2", "marking check 2 for later", "check 2 marked for later"},
		{"2", "reopening check 2", "check 2 reopened"},
	} {
		_, cmd := h.m.Update(press(step.key))
		if v := h.view(); !strings.Contains(v, step.pending) {
			t.Fatalf("pending status %q:\n%s", step.pending, v)
		}
		h.deliver(cmd())
		if v := h.view(); !strings.Contains(v, step.done) || strings.Contains(v, "check engine") {
			t.Fatalf("done status %q:\n%s", step.done, v)
		}
	}
	h.deliver(press("F"))
	typeAnswer(h, "tidy")
	_, cmd := h.m.Update(press("enter"))
	if v := h.view(); !strings.Contains(v, "fix note sent; fix round running") || strings.Contains(v, "fix engine") {
		t.Fatalf("pending fix:\n%s", v)
	}
	h.deliver(cmd())
	if v := h.view(); !strings.Contains(v, "fix round finished") || strings.Contains(v, "fix engine") {
		t.Fatalf("done fix:\n%s", v)
	}
}

// Whatever the height, the footer of a card leaves a line for the run header.
func TestApprovalCardKeepsTheRunHeaderAtEveryHeight(t *testing.T) {
	checks := openChecksThree()
	checks[1].State = runrec.CheckLater
	for height := 16; height <= 60; height++ {
		h := cardHarness(t, approvalCard(checks...), laterOne, laterTwo, ownerNote)
		h.m.Update(tea.WindowSizeMsg{Width: 80, Height: height})
		if v := plainView(h.m); !strings.Contains(v, "Run engine") {
			t.Errorf("no run header at 80x%d:\n%s", height, v)
		}
	}
}
