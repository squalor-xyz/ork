// SPDX-License-Identifier: GPL-3.0-or-later

package engine

import (
	"strings"
	"testing"

	"github.com/squalor-xyz/ork/internal/clitest"
)

// TestBaseOverlayIntroNamesShiftedReplies checks the intro explains shifted
// fake replies immediately after the collateral-reds note (S1078).
func TestBaseOverlayIntroNamesShiftedReplies(t *testing.T) {
	h := overlayVetHarness(t, "internal/x/a.go\x00", false, clitest.Reply{})
	_, body, _ := overlayVetResult(t, h)
	if got := strings.Count(body, baseOverlaySeqNote); got != 1 {
		t.Errorf("want the shifted-replies note once, got %d", got)
	}
	if !strings.Contains(body, baseOverlayCollateralNote+" "+baseOverlaySeqNote) {
		t.Error("want the shifted-replies note immediately after the collateral-reds note with one space")
	}
	if !strings.Contains(body, "a clitest route with Seq") {
		t.Error("want the shifted-replies note to name a clitest route with Seq")
	}
	if !strings.Contains(body, "Read the first failure message") {
		t.Error("want the shifted-replies note to say Read the first failure message")
	}
}

// TestBaseOverlayIntroNamesNilHookReds checks the intro warns that a test can
// fail on the base only because a hook it relies on is nil, immediately after
// the shifted-replies note (S1005).
func TestBaseOverlayIntroNamesNilHookReds(t *testing.T) {
	h := overlayVetHarness(t, "internal/x/a.go\x00", false, clitest.Reply{})
	_, body, _ := overlayVetResult(t, h)
	if got := strings.Count(body, baseOverlayHookNote); got != 1 {
		t.Errorf("want the nil-hook note once, got %d", got)
	}
	if !strings.Contains(body, baseOverlaySeqNote+" "+baseOverlayHookNote) {
		t.Error("want the nil-hook note immediately after the shifted-replies note with one space")
	}
	if !strings.Contains(baseOverlayHookNote, "nil") {
		t.Error("want the nil-hook note to name nil")
	}
	if !strings.Contains(baseOverlayHookNote, "Read the first failure message") {
		t.Error("want the nil-hook note to say Read the first failure message")
	}
}

// TestBaseOverlayIntroNamesFastPasses checks the intro tells the reviewer to
// rerun a very fast fake-subprocess pass, immediately after the nil-hook note
// (S1271).
func TestBaseOverlayIntroNamesFastPasses(t *testing.T) {
	h := overlayVetHarness(t, "internal/x/a.go\x00", false, clitest.Reply{})
	_, body, _ := overlayVetResult(t, h)
	if got := strings.Count(body, baseOverlayFastPassNote); got != 1 {
		t.Errorf("want the fast-pass note once, got %d", got)
	}
	if !strings.Contains(body, baseOverlayHookNote+" "+baseOverlayFastPassNote) {
		t.Error("want the fast-pass note immediately after the nil-hook note with one space")
	}
	if !strings.Contains(baseOverlayFastPassNote, "rerun it with -v") {
		t.Error("want the fast-pass note to say rerun it with -v")
	}
}
