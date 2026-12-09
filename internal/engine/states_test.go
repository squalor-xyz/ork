// SPDX-License-Identifier: GPL-3.0-or-later

package engine

import (
	"strings"
	"testing"

	"github.com/squalor-xyz/ork/internal/runrec"
)

// S1641 (*proposed*): a check that cannot find its tool pauses the run and
// spends no round.
func TestRoundCheckPausesOnAMissingTool(t *testing.T) {
	h := newHarness(t)
	h.checks.outputs = []CheckOutput{{Output: "sh: 1: dotnet: not found\nexit 127\n", MissingTool: "dotnet"}}
	rec := requireState(t, h.start(), runrec.StatePaused)
	if rec.Pending == nil || rec.Pending.Kind != runrec.PendingError || rec.Pending.State != runrec.StateChecks {
		t.Fatalf("pending: %+v", rec.Pending)
	}
	if want := "check command: dotnet was not found on the daemon's PATH (exit 127)"; !strings.HasPrefix(rec.Pending.Reason, want) {
		t.Errorf("reason %q does not start %q", rec.Pending.Reason, want)
	}
	if !strings.Contains(rec.Pending.Reason, "ork daemon restart") {
		t.Errorf("reason does not hold the fix: %q", rec.Pending.Reason)
	}
	// adj 1113 (checks.missing-tool-scope): the pause shows the shell's line.
	if !strings.HasSuffix(rec.Pending.Reason, "; output: sh: 1: dotnet: not found") {
		t.Errorf("reason does not end with the shell line: %q", rec.Pending.Reason)
	}
	if rec.Round != 1 || len(rec.Checks) != 0 {
		t.Errorf("the round is not spent: round %d, checks %+v", rec.Round, rec.Checks)
	}
	if len(h.checks.calls) != 1 {
		t.Errorf("the check ran once, no rerun: %v", h.checks.calls)
	}
	if got := h.runner.roles(); len(got) != 1 {
		t.Errorf("no fix round starts: %v", got)
	}
}

// S1641: the rerun of a red check can find the tool missing as well.
func TestRoundCheckRerunPausesOnAMissingTool(t *testing.T) {
	h := newHarness(t)
	h.checks.outputs = []CheckOutput{{Output: "red\n"}, {Output: "sh: 1: dotnet: not found\nexit 127\n", MissingTool: "dotnet"}}
	rec := requireState(t, h.start(), runrec.StatePaused)
	if rec.Pending == nil || !strings.HasPrefix(rec.Pending.Reason, "check command: dotnet was not found on the daemon's PATH") {
		t.Fatalf("pending: %+v", rec.Pending)
	}
	if !strings.HasSuffix(rec.Pending.Reason, "; output: sh: 1: dotnet: not found") {
		t.Errorf("reason does not end with the shell line: %q", rec.Pending.Reason)
	}
	if rec.Round != 1 || len(rec.Checks) != 0 || len(h.checks.calls) != 2 {
		t.Errorf("round %d, checks %+v, calls %v", rec.Round, rec.Checks, h.checks.calls)
	}
}
