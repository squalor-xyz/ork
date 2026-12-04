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
