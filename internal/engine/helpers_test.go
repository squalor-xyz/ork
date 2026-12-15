// SPDX-License-Identifier: GPL-3.0-or-later

package engine

import (
	"context"
	"errors"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/squalor-xyz/ork/internal/runrec"
)

// lookPathMissing returns a LookPath that finds every name except missing.
func lookPathMissing(missing ...string) func(string) (string, error) {
	return func(name string) (string, error) {
		if slices.Contains(missing, name) {
			return "", errors.New("not found")
		}
		return "/fake/bin/" + name, nil
	}
}

func TestMissingVendorHelperPausesTheRoundBeforeItRuns(t *testing.T) {
	h := fallbackHarness(t, RoleImplementer)
	h.deps.LookPath = lookPathMissing("codex-code-mode-host")
	rec := requireState(t, h.start(), runrec.StatePaused)
	if rec.Pending == nil || rec.Pending.Kind != runrec.PendingError {
		t.Fatalf("pending = %+v, want an error pause", rec.Pending)
	}
	for _, want := range []string{"codex", "codex-code-mode-host"} {
		if !strings.Contains(rec.Pending.Reason, want) {
			t.Errorf("reason %q lacks %q", rec.Pending.Reason, want)
		}
	}
	if n := len(h.runner.requests()); n != 0 {
		t.Fatalf("runner got %d requests, want none", n)
	}
}

func TestRetryAfterAMissingVendorHelperRunsThePreflightAgain(t *testing.T) {
	h := fallbackHarness(t, RoleImplementer)
	found := false
	h.deps.LookPath = func(name string) (string, error) {
		if !found {
			return "", errors.New("not found")
		}
		return "/fake/bin/" + name, nil
	}
	e := h.start()
	requireState(t, e, runrec.StatePaused)
	found = true
	if err := e.Retry(context.Background()); err != nil {
		t.Fatalf("Retry: %v", err)
	}
	requireState(t, e, runrec.StateAwaitingApproval)
}

func TestVendorHelpersTable(t *testing.T) {
	if got := vendorHelpers("codex"); !reflect.DeepEqual(got, []string{"codex-code-mode-host"}) {
		t.Fatalf("vendorHelpers(codex) = %q", got)
	}
	if got := vendorHelpers("claude"); len(got) != 0 {
		t.Fatalf("vendorHelpers(claude) = %q, want none", got)
	}
}
