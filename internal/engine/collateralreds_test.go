// SPDX-License-Identifier: GPL-3.0-or-later

package engine

import (
	"strings"
	"testing"

	"github.com/squalor-xyz/ork/internal/clitest"
)

// TestBaseOverlayIntroNamesCollateralReds checks the intro explains collateral
// failures immediately after the first-lines note (S957, S1069).
func TestBaseOverlayIntroNamesCollateralReds(t *testing.T) {
	h := overlayVetHarness(t, "internal/x/a.go\x00", false, clitest.Reply{})
	_, body, _ := overlayVetResult(t, h)
	const note = "A change to a value many tests compare byte for byte, such as a shared constant, a template field or a golden text, makes each of those tests fail with the file reverted, tests older than this slice included, and a test that checks exact bytes fails at every assertion. Match each --- FAIL: test name to the slice's Failing tests; do not count the failures."
	if got := strings.Count(body, note); got != 1 {
		t.Errorf("want the collateral-reds sentence once, got %d", got)
	}
	if !strings.Contains(body, baseOverlayFirstLinesNote+" "+note) {
		t.Error("want the collateral-reds sentence immediately after the first-lines sentence with one space")
	}
}
