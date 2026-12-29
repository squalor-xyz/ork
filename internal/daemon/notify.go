// SPDX-License-Identifier: GPL-3.0-or-later

package daemon

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/squalor-xyz/ork/internal/clirun"
	"github.com/squalor-xyz/ork/internal/engine"
	"github.com/squalor-xyz/ork/internal/registry"
	"github.com/squalor-xyz/ork/internal/runrec"
)

// notifier owns notification processes independently of the run manager.
// Its lock serializes admission with shutdown, never command execution.
type notifier struct {
	d      *Daemon
	ctx    context.Context
	cancel context.CancelFunc
	mu     sync.Mutex
	closed bool
	wg     sync.WaitGroup
}

func newNotifier(d *Daemon) *notifier {
	ctx, cancel := context.WithCancel(context.Background())
	return &notifier{d: d, ctx: ctx, cancel: cancel}
}

func notifyEvent(rec runrec.Record) string {
	switch rec.State {
	case runrec.StatePaused:
		if rec.Pending != nil && rec.Pending.Kind == runrec.PendingQuestion {
			return "question"
		}
		return "paused"
	case runrec.StateAwaitingApproval, runrec.StateStopped:
		return rec.State
	case runrec.StateCommitted:
		if !rec.LandedAt.IsZero() {
			return "landed"
		}
	}
	return ""
}

func (n *notifier) changed(run *runrec.Run, before, after runrec.Record) {
	event := notifyEvent(after)
	if event == "" || (event == notifyEvent(before) && !routineDeclined(before, after)) {
		return
	}
	// adj 359: claim each occurrence, using its transition clock rather than
	// metadata updates that happen while the run remains in the same need.
	at := after.WaitStartedAt
	switch event {
	case "stopped":
		at = after.UpdatedAt
	case "landed":
		at = after.LandedAt
	}
	key := event + "@" + at.UTC().Format(time.RFC3339Nano)
	n.mu.Lock()
	defer n.mu.Unlock()
	if n.closed {
		return
	}
	n.wg.Add(1)
	go func() {
		defer n.wg.Done()
		proj, err := n.d.registered(after.Project)
		if err != nil || proj.NotifyCommand == "" {
			return
		}
		// An autopilot project's question waits for the pass, which sends it once
		// work stalls (S1985).
		if event == "question" && proj.Auto {
			return
		}
		// A question ork answers itself sends no notice (S1899).
		if event == "question" && engine.RoutineQuestion(proj, after) {
			return
		}
		n.sendRun(run, after, proj, event, key)
	}()
}

// routineDeclined reports whether after is the paused question of before, still
// unanswered, whose routine mark ork has just cleared because it left the question
// to the owner (S2142). That clearing is a change of the same event, so the notice
// it earns is sent here.
func routineDeclined(before, after runrec.Record) bool {
	b, a := before.Pending, after.Pending
	return b != nil && a != nil && b.Ask != nil && a.Ask != nil && b.Ask.Routine && !a.Ask.Routine && a.Answer == ""
}

// pendingQuestion sends the question notice of a paused run of an autopilot
// project, once, when the pass finds work stalled (S1985). The claim is made on the
// daemon's own run, never on a copy read from disk, and only while the run still
// waits on the question. It uses the claim key that changed uses for the same wait,
// so no question is sent twice.
func (n *notifier) pendingQuestion(run *runrec.Run, proj registry.Project) {
	if proj.NotifyCommand == "" {
		return
	}
	n.d.runs.mu.Lock()
	run = n.d.liveRunLocked(run)
	n.d.runs.mu.Unlock()
	rec := run.Snapshot()
	// A question ork answers itself sends no notice (S1899), as in changed.
	if !questionWait(rec) || engine.RoutineQuestion(proj, rec) {
		return
	}
	key := questionKey(rec)
	n.mu.Lock()
	defer n.mu.Unlock()
	if n.closed {
		return
	}
	n.wg.Add(1)
	go func() {
		defer n.wg.Done()
		// The owner may have answered since the pass read the run.
		cur := run.Snapshot()
		if !questionWait(cur) || questionKey(cur) != key || engine.RoutineQuestion(proj, cur) {
			return
		}
		n.sendRun(run, cur, proj, "question", key)
	}()
}

// questionKey is the claim key of a run's wait for the owner on a question.
func questionKey(rec runrec.Record) string {
	return "question@" + rec.WaitStartedAt.UTC().Format(time.RFC3339Nano)
}

// sendRun claims the notice key of one run event and runs the project's notify
// command with the run's details.
func (n *notifier) sendRun(run *runrec.Run, after runrec.Record, proj registry.Project, event, key string) {
	claimed, err := run.ClaimNotification(key)
	if err != nil {
		n.failure(after.ID, event, err)
		return
	}
	if !claimed {
		return
	}
	next := ""
	reason := after.Reason
	switch after.State {
	case runrec.StatePaused:
		next = pausedNext(after)
		if after.Pending != nil {
			reason = after.Pending.Reason
		}
	case runrec.StateAwaitingApproval:
		next = "ork approve " + after.ID
	case runrec.StateStopped:
		stored, _ := n.d.runs.deps.Store.List()
		next = stoppedNext(after, stored)
	}
	env := append(os.Environ(), "ORK_EVENT="+event, "ORK_PROJECT="+after.Project,
		"ORK_RUN="+after.ID, "ORK_ITEM="+after.Item, "ORK_STATE="+after.State,
		"ORK_REASON="+notifyLine(reason), "ORK_NEXT="+notifyLine(next))
	_, err = clirun.Run(n.ctx, clirun.Call{Bin: notifyCommand(proj), Dir: proj.Path, Env: env, Timeout: 10 * time.Second})
	if err != nil {
		n.failure(after.ID, event, err)
	}
}

// notifyCommand is the project's notify command as run. adj 358: the whole value
// is one executable, and a relative path is taken from the project.
func notifyCommand(proj registry.Project) string {
	command := proj.NotifyCommand
	if strings.ContainsRune(command, os.PathSeparator) && !filepath.IsAbs(command) {
		command = filepath.Join(proj.Path, command)
	}
	return command
}

func notifyLine(s string) string {
	return strings.Join(strings.Fields(runrec.PlainText(s)), " ")
}

func (n *notifier) autoNotify(proj registry.Project, event, reason string) {
	next := "ork auto status"
	if event == "auto-question" {
		next = "ork status --project " + proj.Name
	}
	n.autoSend(proj, proj.Name, event, reason, next)
}

// autoSend runs the project's notify command for an autopilot event. project is
// the ORK_PROJECT value: the project's name, or the names of several that share
// the command in a morning summary (S1985).
func (n *notifier) autoSend(proj registry.Project, project, event, reason, next string) {
	if proj.NotifyCommand == "" {
		return
	}
	n.mu.Lock()
	defer n.mu.Unlock()
	if n.closed {
		return
	}
	n.wg.Add(1)
	go func() {
		defer n.wg.Done()
		env := append(os.Environ(), "ORK_EVENT="+event, "ORK_PROJECT="+project, "ORK_REASON="+notifyLine(reason), "ORK_NEXT="+notifyLine(next))
		if _, err := clirun.Run(n.ctx, clirun.Call{Bin: notifyCommand(proj), Dir: proj.Path, Env: env, Timeout: 10 * time.Second}); err != nil {
			n.failure(project, event, err)
		}
	}()
}

func (n *notifier) failure(id, event string, err error) {
	fmt.Fprintf(os.Stderr, "notify %s %s: %s\n", notifyLine(id), event, notifyLine(err.Error()))
}

func (n *notifier) close() {
	n.mu.Lock()
	n.closed = true
	n.cancel()
	n.mu.Unlock()
	n.wg.Wait()
}
