// SPDX-License-Identifier: GPL-3.0-or-later

package tui

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/squalor-xyz/ork/internal/daemon"
	"github.com/squalor-xyz/ork/internal/ipc"
	"github.com/squalor-xyz/ork/internal/runrec"
	"github.com/squalor-xyz/ork/internal/slicercli"
	"github.com/squalor-xyz/ork/internal/source"
)

// actionLive changes the fake source just as a successful daemon call would.
// A wrong run ID fails instead of accidentally acting on the slice or ledger ID.
type actionLive struct {
	answerRequest daemon.RunAction
	answerNotice  string
	fakeLive
	src *fakeSource
	err error
	// approved is the run record the approve reply carries.
	approved runrec.Record
	// waitOnAnswer makes the answer leave the run paused with its resume
	// waiting for a slot (S274).
	waitOnAnswer bool
}

// waitingRetryLive answers a retry the way the daemon does when the caps leave
// no room: with the notice, the run still paused (S274).
type waitingRetryLive struct {
	*actionLive
	notice string
}

func (l waitingRetryLive) RetryAction(_ context.Context, run string) (string, error) {
	return l.notice, l.waitForSlot(run)
}

func (l *actionLive) action(run, state string) error {
	if l.err != nil {
		return l.err
	}
	s := l.src.Snapshot(context.Background(), proj("ork", false))
	// The daemon and the TUI do not share memory across the wire.
	s.EngineRuns = append([]source.EngineRun(nil), s.EngineRuns...)
	for i := range s.EngineRuns {
		if s.EngineRuns[i].ID == run {
			s.EngineRuns[i].State = state
			s.EngineRuns[i].Wait = ""
			l.src.set(s)
			return nil
		}
	}
	return fmt.Errorf("wrong engine run: %s", run)
}

// waitForSlot changes the fake source as the daemon's snapshot does when the
// answer or retry of a paused run waits for a slot: still paused, marked as
// resume waiting, with the wait text (S274).
func (l *actionLive) waitForSlot(run string) error {
	s := l.src.Snapshot(context.Background(), proj("ork", false))
	s.EngineRuns = append([]source.EngineRun(nil), s.EngineRuns...)
	for i := range s.EngineRuns {
		if s.EngineRuns[i].ID == run {
			s.EngineRuns[i].ResumeWaiting = true
			s.EngineRuns[i].Wait = waitText
			l.src.set(s)
			return nil
		}
	}
	return fmt.Errorf("wrong engine run: %s", run)
}
func (l *actionLive) Approve(_ context.Context, run string) error { return l.action(run, "commit") }
func (l *actionLive) ApproveRecord(_ context.Context, run string) (runrec.Record, error) {
	return l.approved, l.action(run, "commit")
}
func (l *actionLive) Stop(_ context.Context, run string) error  { return l.action(run, "stopped") }
func (l *actionLive) Retry(_ context.Context, run string) error { return l.action(run, "implement") }

func actionHarness(t *testing.T, state, pending string) *harness {
	t.Helper()
	return actionHarnessID(t, "engine", state, pending)
}

// actionHarnessID is actionHarness with the given engine run id, so a test can
// use an id of the real length (S1754).
func actionHarnessID(t *testing.T, id, state, pending string) *harness {
	t.Helper()
	h := newHarness(t, proj("ork", false))
	s := engineSnapshot(t, state, "ledger")
	// Use JSON so the pre-implementation test compiles before pending exists.
	raw := fmt.Sprintf(`{"id":%q,"item":"S22","state":%q,"pending":%q,"relay_run":"ledger","wait":"owner action"}`, id, state, pending)
	var r source.EngineRun
	if err := json.Unmarshal([]byte(raw), &r); err != nil {
		t.Fatal(err)
	}
	s.EngineRuns = []source.EngineRun{r}
	h.src.set(s)
	h.start()
	h.m.cfg.Live = &actionLive{src: h.src}
	h.m.Update(tea.WindowSizeMsg{Width: 100, Height: 30})
	return h
}

// On an Overview row `a` asks first: approval lands the slice and removes its
// worktree and branch (S119, adj 162). The card's own `a` stays one key.
func TestActionApproveAsksBeforeLanding(t *testing.T) {
	h := actionHarness(t, "awaiting-approval", "")
	h.deliver(press("a"))
	want := "ork approve engine\nLand S22, then remove its worktree and branch? [y/N] (Enter is No)"
	if h.m.confirm == nil || h.m.confirm.prompt() != want {
		t.Fatalf("approve must ask first, naming the landing and the cleanup: %+v", h.m.confirm)
	}
	if v := h.view(); !strings.Contains(v, "[y/N] (Enter is No)") || !strings.Contains(v, "Land S22") || strings.Contains(v, "S22  commit") {
		t.Fatalf("the confirmation is not on screen:\n%s", v)
	}
	// Enter is No.
	h.deliver(press("enter"))
	if v := h.view(); strings.Contains(v, "[y/N]") || strings.Contains(v, "S22  commit") || !strings.Contains(v, "Cancelled") {
		t.Fatalf("Enter must cancel the approval:\n%s", v)
	}
	h.deliver(press("a"))
	h.deliver(press("y"))
	if v := h.view(); !strings.Contains(v, "S22  commit") || !strings.Contains(v, "ork approve engine") || strings.Contains(v, "[y/N]") {
		t.Fatalf("y must approve and refresh the engine row:\n%s", v)
	}
}

// The approve confirmation reads like the cleanup one: the command, then the
// question on its own line. Goldens at 80x24.
func TestActionApproveConfirmGoldens(t *testing.T) {
	for _, push := range []bool{false, true} {
		for _, mono := range []bool{false, true} {
			t.Run(fmt.Sprintf("push-%t-mono-%t", push, mono), func(t *testing.T) {
				h := actionHarness(t, "awaiting-approval", "")
				h.m.byName["ork"].reg.Push = push
				h.m.cfg.Theme = NewTheme(mono)
				h.send(tea.WindowSizeMsg{Width: 80, Height: 24})
				h.send(press("a"))
				checkGolden(t, fmt.Sprintf("approve-confirm-80x24-push-%t-mono-%t.txt", push, mono), h.m.View().Content)
			})
		}
	}
}

// The keys stay whole: when the question and the keys do not fit one line the
// keys go on their own line, under the question.
func TestActionApproveConfirmKeepsTheKeysWhole(t *testing.T) {
	h := actionHarness(t, "awaiting-approval", "")
	h.deliver(press("a"))
	a := *h.m.confirm
	if got, want := a.promptWidth(200), "ork approve engine\nLand S22, then remove its worktree and branch? [y/N] (Enter is No)"; got != want {
		t.Errorf("wide prompt %q, want %q", got, want)
	}
	want := "ork approve engine\nLand S22, then remove its worktree and branch?\n[y/N] (Enter is No)"
	if got := a.promptWidth(60); got != want {
		t.Errorf("narrow prompt %q, want %q", got, want)
	}
	a.push = true
	if got := a.promptWidth(60); !strings.HasSuffix(got, "branch?\n[y/N] (Enter is No)") || !strings.Contains(got, "Land and push S22, then remove") {
		t.Errorf("narrow push prompt %q", got)
	}
}

func TestActionApproveConfirmNamesThePushWhenTheProjectPushes(t *testing.T) {
	h := actionHarness(t, "awaiting-approval", "")
	h.m.byName["ork"].reg.Push = true
	h.deliver(press("a"))
	want := "ork approve engine\nLand and push S22, then remove its worktree and branch? [y/N] (Enter is No)"
	if h.m.confirm == nil || h.m.confirm.prompt() != want {
		t.Fatalf("the confirmation is %+v, want %q", h.m.confirm, want)
	}
}

func TestActionApproveWrongState(t *testing.T) {
	for _, state := range []string{"setup", "implement", "checks", "review", "gate", "commit", "finish", "paused", "stopped"} {
		t.Run(state, func(t *testing.T) {
			h := actionHarness(t, state, "")
			_, cmd := h.m.Update(press("a"))
			if v := h.view(); cmd != nil || !strings.Contains(v, "approve needs awaiting approval; run is "+state) {
				t.Fatalf("invalid approve must explain its state without a call:\n%s", v)
			}
		})
	}
}

func TestActionConfirmCommand(t *testing.T) {
	for _, tc := range []struct{ key, verb, state, pending string }{{"x", "stop", "implement", ""}, {"t", "retry", "paused", "shape"}} {
		t.Run(tc.verb, func(t *testing.T) {
			h := actionHarness(t, tc.state, tc.pending)
			_, cmd := h.m.Update(press(tc.key))
			if v := h.view(); cmd != nil || !strings.Contains(v, "ork "+tc.verb+" engine? [y/N] (Enter is No)") {
				t.Fatalf("missing exact command and default-no confirmation:\n%s", v)
			}
		})
	}
}

func TestActionConfirmYesAndRefresh(t *testing.T) {
	for _, tc := range []struct{ key, verb, state, pending, want string }{{"x", "stop", "implement", "", "stopped"}, {"t", "retry", "paused", "shape", "implement"}} {
		t.Run(tc.verb, func(t *testing.T) {
			h := actionHarness(t, tc.state, tc.pending)
			h.deliver(press(tc.key))
			h.deliver(press("y"))
			if v := h.view(); !strings.Contains(v, "S22  "+tc.want) || strings.Contains(v, "[y/N]") {
				t.Fatalf("confirmed action must refresh its row:\n%s", v)
			}
		})
	}
}

func TestActionConfirmNo(t *testing.T) {
	for _, key := range []string{"x", "t"} {
		for _, answer := range []string{"enter", "n", "esc"} {
			t.Run(key+"/"+answer, func(t *testing.T) {
				h := actionHarness(t, "paused", "shape")
				h.deliver(press(key))
				h.deliver(press(answer))
				h.deliver(press("y")) // must not retain a confirmation after declining
				h.deliver(press("r"))
				if v := h.view(); !strings.Contains(v, "S22  paused") || strings.Contains(v, "[y/N]") || !strings.Contains(v, "Cancelled") {
					t.Fatalf("declined action must leave the run unchanged:\n%s", v)
				}
			})
		}
	}
}

func TestActionRefusalsAskForNoConfirmation(t *testing.T) {
	for _, tc := range []struct {
		name, state, pending, key, want, msg string
	}{
		{"TestActionRetryQuestion", "paused", "question", "t", "answer with: ork answer engine TEXT", "question must direct the owner to answer without retry"},
		{"TestActionStopStopped", "stopped", "", "x", "run is already stopped; dismiss removes its worktree:", "stopped run must refuse stop with a reason"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := actionHarness(t, tc.state, tc.pending)
			_, cmd := h.m.Update(press(tc.key))
			if v := h.view(); cmd != nil || !strings.Contains(v, tc.want) || strings.Contains(v, "[y/N]") {
				t.Fatalf("%s:\n%s", tc.msg, v)
			}
		})
	}
}

// The stop refusal of a stopped run puts the dismiss command on its own line, so
// a run id of the real length stays whole next to "ork dismiss" at 80 columns
// (S1754).
func TestActionStopStoppedKeepsDismissCommandWhole(t *testing.T) {
	h := stopRefusalStoppedHarness(t)
	h.m.Update(tea.WindowSizeMsg{Width: 80, Height: 24})
	const want = "ork dismiss " + stopRefusalRunID
	for _, line := range strings.Split(plainView(h.m), "\n") {
		if strings.Contains(line, want) {
			return
		}
	}
	t.Fatalf("no view line holds %q whole at 80 columns:\n%s", want, plainView(h.m))
}

func TestActionRetryOtherPendingKinds(t *testing.T) {
	for _, pending := range []string{"", "shape", "lost", "interrupted", "error"} {
		t.Run(pending, func(t *testing.T) {
			h := actionHarness(t, "paused", pending)
			h.deliver(press("t"))
			h.deliver(press("y"))
			if v := h.view(); !strings.Contains(v, "S22  implement") {
				t.Fatalf("non-question retry failed:\n%s", v)
			}
		})
	}
}

func TestActionRetryWrongState(t *testing.T) {
	h := actionHarness(t, "implement", "shape")
	_, cmd := h.m.Update(press("t"))
	if v := h.view(); cmd != nil || !strings.Contains(v, "retry needs paused; run is implement") {
		t.Fatalf("invalid retry must explain its state:\n%s", v)
	}
}

func TestActionErrorVerbatim(t *testing.T) {
	h := actionHarness(t, "awaiting-approval", "")
	h.m.cfg.Live.(*actionLive).err = &ipc.Error{Code: "run_busy", Message: "Wait: Owner's step failed."}
	h.deliver(press("a"))
	h.deliver(press("y"))
	if v := h.view(); !strings.Contains(v, "run_busy: Wait: Owner's step failed.") || !strings.Contains(v, "S22  awaiting approval") {
		t.Fatalf("failed action must preserve its code, message and row:\n%s", v)
	}
}

func TestActionExternalRows(t *testing.T) {
	for _, k := range []string{"a", "x", "t"} {
		t.Run(k, func(t *testing.T) {
			h := actionHarness(t, "implement", "")
			s := h.src.Snapshot(context.Background(), proj("ork", false))
			s.EngineRuns = nil
			s.Runs.Value = []slicercli.RelayRun{relayWithSteps(slicercli.Step{Role: "implementer", Phase: "start", Task: "Implement S30"})}
			h.m.apply(snapshotMsg{name: "ork", snap: s})
			_, cmd := h.m.Update(press(k))
			if v := h.view(); cmd != nil || !strings.Contains(v, "No engine run on this row; no actions") {
				t.Fatalf("external run offered an action:\n%s", v)
			}
		})
	}
}

func TestActionCursorTarget(t *testing.T) {
	h := actionHarness(t, "awaiting-approval", "")
	s := h.src.Snapshot(context.Background(), proj("ork", false))
	s.EngineRuns = append([]source.EngineRun{{ID: "first", Item: "S1", State: "awaiting-approval"}}, s.EngineRuns...)
	h.src.set(s)
	h.m.apply(snapshotMsg{name: "ork", snap: s})
	h.deliver(press("down"))
	h.deliver(press("a"))
	h.deliver(press("y"))
	if v := h.view(); !strings.Contains(v, "S1  awaiting approval") || !strings.Contains(v, "S22  commit") {
		t.Fatalf("action did not target cursor engine run:\n%s", v)
	}
}

func TestActionHelp(t *testing.T) {
	h := actionHarness(t, "implement", "")
	h.deliver(press("?"))
	for _, want := range []string{"a approve", "x stop", "t retry", "tab next view", "shift+tab previous view", "] next project", "[ previous project", "j/k down/up row"} {
		if v := h.view(); !strings.Contains(v, want) {
			t.Errorf("missing help %q:\n%s", want, v)
		}
	}
}

func TestActionGoldens(t *testing.T) {
	for _, mono := range []bool{false, true} {
		for _, tc := range []struct{ name, key, state, pending string }{{"x", "x", "implement", ""}, {"t", "t", "paused", "shape"}, {"help", "?", "implement", ""}} {
			name := fmt.Sprintf("action-%s-mono-%t.txt", tc.name, mono)
			t.Run(name, func(t *testing.T) {
				h := actionHarness(t, tc.state, tc.pending)
				h.m.cfg.Theme = NewTheme(mono)
				h.m.cfg.Version = "dev"
				h.deliver(press(tc.key))
				want := "ork stop engine?"
				if tc.key == "t" {
					want = "ork retry engine?"
				}
				if tc.key == "?" {
					want = "a approve"
				}
				if v := h.view(); !strings.Contains(v, want) {
					t.Fatalf("action view missing %q:\n%s", want, v)
				}
				checkGolden(t, name, h.m.View().Content)
			})
		}
	}
}

func TestActionDocs(t *testing.T) {
	b, err := os.ReadFile("../../docs/tui.md")
	if err != nil {
		t.Fatal(err)
	}
	if s := string(b); strings.Contains(s, "keys are not implemented in S22") || !strings.Contains(s, "`a` approves") || !strings.Contains(s, "`x` stops") || !strings.Contains(s, "`t` retries") {
		t.Fatal("docs/tui.md still lacks implemented action keys")
	}
}

func TestActionDismissMessage(t *testing.T) {
	h := actionHarness(t, "implement", "")
	h.deliver(press("a"))
	h.deliver(press("esc"))
	v := h.view()
	lines := strings.Split(v, "\n")
	if !strings.Contains(strings.Join(lines[len(lines)-5:len(lines)-3], "\n"), "S22  implement  2 of 6 steps running  2m") {
		t.Fatalf("Escape must restore the cursor row detail:\n%s", v)
	}
}

// blockingActionLive holds the call open while the owner keeps using the UI.
type blockingActionLive struct {
	*actionLive
	started chan struct{}
	release chan struct{}
}

func (l *blockingActionLive) Retry(ctx context.Context, run string) error {
	close(l.started)
	<-l.release
	return l.actionLive.Retry(ctx, run)
}

func blockedRetry(t *testing.T) (*harness, func() tea.Msg) {
	t.Helper()
	h := actionHarness(t, "paused", "shape")
	l := &blockingActionLive{actionLive: h.m.cfg.Live.(*actionLive), started: make(chan struct{}), release: make(chan struct{})}
	h.m.cfg.Live = l
	h.deliver(press("t"))
	_, cmd := h.m.Update(press("y"))
	if cmd == nil {
		t.Fatal("confirmed retry returned no command")
	}
	result := make(chan tea.Msg, 1)
	go func() { result <- cmd() }()
	var once sync.Once
	var msg tea.Msg
	finish := func() tea.Msg {
		once.Do(func() { close(l.release); msg = <-result })
		return msg
	}
	t.Cleanup(func() { finish() })
	select {
	case <-l.started:
	case <-time.After(5 * time.Second):
		t.Fatal("retry did not start")
	}
	return h, finish
}

func TestActionBlockedRetry(t *testing.T) {
	t.Run("stop", func(t *testing.T) {
		h, _ := blockedRetry(t)
		h.deliver(press("x"))
		if v := h.view(); !strings.Contains(v, "ork stop engine? [y/N]") {
			t.Fatalf("stop must remain available during retry:\n%s", v)
		}
	})
	t.Run("duplicate", func(t *testing.T) {
		h, _ := blockedRetry(t)
		h.deliver(press("t"))
		if v := h.view(); !strings.Contains(v, "ork retry engine is pending") {
			t.Fatalf("duplicate retry must explain the pending call:\n%s", v)
		}
	})
	t.Run("escape", func(t *testing.T) {
		h, _ := blockedRetry(t)
		h.deliver(press("esc"))
		if v := h.view(); strings.Contains(v, "ork retry engine") {
			t.Fatalf("Escape must hide the pending message:\n%s", v)
		}
	})
}

func TestActionOtherRunWhileRetryPending(t *testing.T) {
	for _, tc := range []struct{ key, state, want string }{
		{"a", "awaiting-approval", "ork approve other"},
		{"t", "paused", "ork retry other? [y/N]"},
		{"x", "implement", "ork stop other? [y/N]"},
	} {
		t.Run(tc.key, func(t *testing.T) {
			h, _ := blockedRetry(t)
			s := h.src.Snapshot(context.Background(), proj("ork", false))
			s.EngineRuns = append([]source.EngineRun{{ID: "other", Item: "S23", State: tc.state}}, s.EngineRuns...)
			h.src.set(s)
			h.m.apply(snapshotMsg{name: "ork", snap: s})
			needs, running := h.m.rows()
			for i, r := range append(needs, running...) {
				if r.engineID == "other" {
					h.m.cursor = i
					break
				}
			}
			h.deliver(press(tc.key))
			if v := h.view(); !strings.Contains(v, tc.want) {
				t.Fatalf("other run action must remain available:\n%s", v)
			}
		})
	}
}

func TestActionResultsKeepConcurrentStopPending(t *testing.T) {
	h, finishRetry := blockedRetry(t)
	h.deliver(press("x"))
	_, stop := h.m.Update(press("y"))
	if stop == nil {
		t.Fatal("stop must start while retry is pending")
	}
	h.deliver(finishRetry())
	if v := h.view(); !strings.Contains(v, "ork retry engine: done") {
		t.Fatalf("retry result must name the completed command:\n%s", v)
	}
	h.deliver(press("x"))
	if v := h.view(); !strings.Contains(v, "ork stop engine is pending") {
		t.Fatalf("retry result must keep concurrent stop pending:\n%s", v)
	}
	h.deliver(stop())
	if v := h.view(); !strings.Contains(v, "S22  stopped") || !strings.Contains(v, "ork stop engine: done") {
		t.Fatalf("stop result must refresh its row and name its command:\n%s", v)
	}
	h.deliver(press("x"))
	if v := h.view(); !strings.Contains(v, "run is already stopped; dismiss removes its worktree:") {
		t.Fatalf("completed stop must clear only its pending call:\n%s", v)
	}
}

func TestActionErrorRefresh(t *testing.T) {
	h := actionHarness(t, "awaiting-approval", "")
	h.m.cfg.Live.(*actionLive).err = &ipc.Error{Code: "run_busy", Message: "Already advanced"}
	s := h.src.Snapshot(context.Background(), proj("ork", false))
	s.EngineRuns = append([]source.EngineRun(nil), s.EngineRuns...)
	s.EngineRuns[0].State = "implement"
	h.src.set(s) // The daemon advanced before refusing this stale action.
	h.deliver(press("a"))
	h.deliver(press("y"))
	if v := h.view(); !strings.Contains(v, "S22  implement") {
		t.Fatalf("failed action must refresh the row:\n%s", v)
	}
}

func TestActionConfirmKeepsOriginalRun(t *testing.T) {
	h := actionHarness(t, "implement", "")
	h.deliver(press("x"))
	s := h.src.Snapshot(context.Background(), proj("ork", false))
	s.EngineRuns = append([]source.EngineRun{{ID: "other", Item: "S23", State: "implement"}}, s.EngineRuns...)
	h.src.set(s)
	h.m.apply(snapshotMsg{name: "ork", snap: s})
	h.deliver(press("y"))
	if v := h.view(); !strings.Contains(v, "S22  stopped") || !strings.Contains(v, "S23  implement") {
		t.Fatalf("confirmation must stop its original run after rows change:\n%s", v)
	}
}

// Approve lands the slice, so the pending status says that and names the
// slice instead of the ork command (S148). The Overview row and the approval
// card both say it.
func TestActionApprovePendingStatusSaysLanding(t *testing.T) {
	t.Run("overview", func(t *testing.T) {
		h := actionHarness(t, "awaiting-approval", "")
		h.deliver(press("a"))
		_, cmd := h.m.Update(press("y"))
		if cmd == nil {
			t.Fatal("confirmed approve returned no command")
		}
		if got, want := h.m.actionStatus, "landing S22: pending"; got != want {
			t.Fatalf("status %q, want %q", got, want)
		}
	})
	t.Run("card", func(t *testing.T) {
		h := actionHarness(t, "awaiting-approval", "")
		h.deliver(press("enter"))
		if h.m.pane == nil {
			t.Fatal("enter did not open the pane")
		}
		_, cmd := h.m.Update(press("a"))
		if cmd == nil {
			t.Fatal("the card's approve returned no command")
		}
		if got, want := h.m.actionStatus, "landing S22: pending"; got != want {
			t.Fatalf("status %q, want %q", got, want)
		}
	})
}

// The done text says what the approval did: the slice landed, or the landing
// was blocked and went to a fix round (S148), or it committed for the owner
// to land (S177). The reply's run record tells
// which; any other outcome keeps the command's text.
func TestActionApproveDoneTextSaysWhatHappened(t *testing.T) {
	landedAt := time.Date(2026, 10, 27, 12, 0, 0, 0, time.UTC)
	for _, oc := range []struct {
		name string
		rec  runrec.Record
		want string
	}{
		{"landed", runrec.Record{State: runrec.StateCommitted, LandedAt: landedAt}, "landed S22"},
		{"landed, cleanup failed", runrec.Record{State: runrec.StateCommitted, LandedAt: landedAt, Reason: "landed; cleanup failed at git branch -d s22: x"}, "landed S22"},
		{"fix round", runrec.Record{State: runrec.StateAwaitingApproval, LandFixes: 1}, "landing S22 blocked; fix round done, awaiting approval"},
		{"neither", runrec.Record{State: runrec.StatePaused}, "ork approve engine: done"},
		{"committed, not landed", runrec.Record{State: runrec.StateCommitted}, "committed S22; ready to land"},
		{"awaiting approval, no fix round", runrec.Record{State: runrec.StateAwaitingApproval}, "ork approve engine: done"},
	} {
		for _, where := range []string{"overview", "card"} {
			t.Run(oc.name+"/"+where, func(t *testing.T) {
				h := actionHarness(t, "awaiting-approval", "")
				h.m.cfg.Live.(*actionLive).approved = oc.rec
				var cmd tea.Cmd
				if where == "overview" {
					h.deliver(press("a"))
					_, cmd = h.m.Update(press("y"))
				} else {
					h.deliver(press("enter"))
					_, cmd = h.m.Update(press("a"))
				}
				if cmd == nil {
					t.Fatal("approve returned no command")
				}
				h.deliver(cmd())
				if v := h.view(); !strings.Contains(v, oc.want) {
					t.Fatalf("done text lacks %q:\n%s", oc.want, v)
				}
				if oc.want != "ork approve engine: done" && strings.Contains(h.m.actionStatus, "ork approve") {
					t.Fatalf("status %q", h.m.actionStatus)
				}
			})
		}
	}
}

// A failed approval keeps the error text with the command.
func TestActionApproveErrorKeepsTheCommand(t *testing.T) {
	h := actionHarness(t, "awaiting-approval", "")
	h.m.cfg.Live.(*actionLive).err = fmt.Errorf("boom")
	h.deliver(press("a"))
	_, cmd := h.m.Update(press("y"))
	h.deliver(cmd())
	if v := h.view(); !strings.Contains(v, "ork approve engine: boom") {
		t.Fatalf("error text:\n%s", v)
	}
}

// approveOnlyLive is a connection without ApproveRecord: it approves, and the
// reply's run record is not available.
type approveOnlyLive struct {
	*fakeLive
	inner *actionLive
}

func (l approveOnlyLive) Approve(ctx context.Context, run string) error {
	return l.inner.action(run, "commit")
}

// A connection that cannot return the run record keeps the command's done
// text, whatever the outcome was (S148).
func TestActionApproveWithoutRecordKeepsTheCommandDoneText(t *testing.T) {
	for _, where := range []string{"overview", "card"} {
		t.Run(where, func(t *testing.T) {
			h := actionHarness(t, "awaiting-approval", "")
			inner := h.m.cfg.Live.(*actionLive)
			inner.approved = runrec.Record{State: runrec.StateCommitted, LandedAt: time.Date(2026, 10, 27, 12, 0, 0, 0, time.UTC)}
			h.m.cfg.Live = approveOnlyLive{fakeLive: &inner.fakeLive, inner: inner}
			if _, ok := h.m.cfg.Live.(approver); ok {
				t.Fatal("the double must not have ApproveRecord")
			}
			var cmd tea.Cmd
			if where == "overview" {
				h.deliver(press("a"))
				_, cmd = h.m.Update(press("y"))
			} else {
				h.deliver(press("enter"))
				_, cmd = h.m.Update(press("a"))
			}
			if cmd == nil {
				t.Fatal("approve returned no command")
			}
			h.deliver(cmd())
			if v := h.view(); !strings.Contains(v, "ork approve engine: done") || strings.Contains(v, "landed S22") {
				t.Fatalf("done text:\n%s", v)
			}
		})
	}
}
