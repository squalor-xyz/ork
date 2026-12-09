// SPDX-License-Identifier: GPL-3.0-or-later

package engine

import (
	"strings"
	"testing"

	"github.com/squalor-xyz/ork/internal/clitest"
)

func TestBaseOverlayAPIKeptIntroNamesItsScope(t *testing.T) {
	h := apiHarness900(t, clitest.Reply{})
	_, body, _ := overlayVetResult(t, h)
	for _, sentence := range []string{
		"It reverts this file only: every other changed file stays as on the branch, so a test whose new behavior lives in another changed file still passes under it; use that file's own entry.",
		"A function this slice added keeps its branch body, so a test that calls only an entirely new function still passes under it; such a test turns red only under the plain revert command.",
	} {
		if got := strings.Count(body, sentence); got != 1 {
			t.Errorf("scope sentence count = %d, want 1: %s", got, sentence)
		}
	}
	if !strings.Contains(apiKeptLine1046(body), "every function body of this file from the base") {
		t.Error("API-kept line does not name this file")
	}
}

func TestBaseOverlayAPIKeptFailPointsToThePlainRevert(t *testing.T) {
	checkAPIKeptFailure1046(t, true)
}

// TestBaseOverlayAPIKeptFailPointsToThePlainRevertNeitherBuilds guards against
// a pointer to an unusable command.
// ork:passes-on-base
func TestBaseOverlayAPIKeptFailPointsToThePlainRevertNeitherBuilds(t *testing.T) {
	checkAPIKeptFailure1046(t, false)
}

func checkAPIKeptFailure1046(t *testing.T, entryBuilds bool) {
	t.Helper()
	plain := apiHarness900(t, clitest.Reply{})
	overlayVetResult(t, plain)
	seq := make([]clitest.Reply, len(baseOverlayVetCalls(plain)))
	for i := range seq {
		if !entryBuilds || i == len(seq)-1 {
			seq[i] = clitest.Reply{Exit: 1, Stderr: "internal/x/a.go:3:2: undefined: gone"}
		}
	}
	h := apiHarness900(t, seq...)
	_, body, _ := overlayVetResult(t, h)
	line := apiKeptLine1046(body)
	want := "does not build: internal/x/a.go:3:2: undefined: gone."
	if entryBuilds {
		want += " Use this file's plain revert command above instead."
	}
	if !strings.HasSuffix(line, want) {
		t.Errorf("API-kept failure line = %q, want suffix %q", line, want)
	}
	if !entryBuilds && strings.Contains(line, "Use this file's plain revert") {
		t.Error("failed entry got a plain revert pointer")
	}
}

func apiKeptLine1046(body string) string {
	for _, line := range strings.Split(body, "\n") {
		if strings.HasPrefix(line, "  - Base bodies, this slice's API kept (") {
			return line
		}
	}
	return ""
}
