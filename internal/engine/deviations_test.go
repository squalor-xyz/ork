// SPDX-License-Identifier: GPL-3.0-or-later

package engine

import (
	"strings"
	"testing"

	"github.com/squalor-xyz/ork/internal/runrec"
)

// deviationsLead is the fixed text before the implementer's deviations (S1824).
const deviationsLead = "The implementer's report states these deviations from the slice or the brief. Check each one against the spec step it departs from, and report a finding when it leaves the slice's stated outcome undone.\n\n"

func TestDeviationsSection(t *testing.T) {
	for _, tc := range []struct {
		name, report, want string
	}{
		{"bullets before owner needed", "## Deviations\n\n- first\n- second\n\n## Owner needed\n\nnone\n", deviationsLead + "- first\n- second"},
		{"level three heading", "### Deviations from the slice\n\n- first\n\n## Owner needed\n\nnone\n", deviationsLead + "- first"},
		{"last heading keeps the lines to the end", "## Owner needed\n\nnone\n\n## Deviations\n\n- first\n- second\n", deviationsLead + "- first\n- second"},
		{"none", "## Deviations\n\nnone\n\n## Owner needed\n\nnone\n", ""},
		{"dash none with period", "## Deviations\n\n- None.\n\n## Owner needed\n\nnone\n", ""},
		{"empty body", "## Deviations\n\n## Owner needed\n\nnone\n", ""},
		{"no heading", "## Tests\n\nTests: 1 passed, 0 failed\n\n## Owner needed\n\nnone\n", ""},
		{"numbered item", "2. Deviations:\n\n- first\n- second\n\n3. Owner needed\n\nnone\n", deviationsLead + "- first\n- second"},
		{"numbered none", "2. Deviations: none.\n\n3. Owner needed\n\nnone\n", ""},
		{"bold label", "**Deviations**\n\n- first\n\n**Owner needed**\n\nnone\n", deviationsLead + "- first"},
		{"bold none", "**Deviations:** none\n\n**Owner needed**\n\nnone\n", ""},
		{"bold label text on its line", "**Deviations:** used X instead of Y\n\n## Owner needed\n\nnone\n", deviationsLead + "used X instead of Y"},
		{"bold label with more words", "**Deviations and notes**\n\nnone\n\n## Owner needed\n\nnone\n", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := deviationsSection(tc.report)
			if tc.want == "" {
				if got != nil {
					t.Fatalf("section = %+v; want nil", *got)
				}
				return
			}
			want := BriefSection{Title: "Implementer deviations", Body: tc.want}
			if got == nil || *got != want {
				t.Fatalf("section = %+v; want %+v", got, want)
			}
		})
	}
}

// deviationsBody returns the body of the brief's Implementer deviations section.
func deviationsBody(brief string) (string, bool) {
	_, body, found := strings.Cut(brief, "## Implementer deviations\n\n")
	body, _, _ = strings.Cut(body, "\n## ")
	return strings.TrimSpace(body), found
}

func TestReviewerBriefHasImplementerDeviations(t *testing.T) {
	h := timedEventsHarness(t, "Diff stat.\n\nTests: 12 passed, 0 failed\n\n## Deviations\n\n- The oldJSON exclusion is left out.\n\n## Owner needed\n\nnone\n")
	requireState(t, h.start(), runrec.StateAwaitingApproval)
	body, found := deviationsBody(baseOverlayReviewer(t, h).Brief)
	if want := deviationsLead + "- The oldJSON exclusion is left out."; !found || body != want {
		t.Errorf("reviewer brief: found=%v body=%q; want %q", found, body, want)
	}
}

// TestReviewerBriefHasNoImplementerDeviationsSectionWhenNone asserts that no section is added, so it passes on the base.
// ork:passes-on-base
func TestReviewerBriefHasNoImplementerDeviationsSectionWhenNone(t *testing.T) {
	for _, report := range []string{
		"Diff stat.\n\nTests: 12 passed, 0 failed\n\n## Owner needed\n\nnone\n",
		"Diff stat.\n\nTests: 12 passed, 0 failed\n\n## Deviations\n\nnone\n\n## Owner needed\n\nnone\n",
	} {
		h := timedEventsHarness(t, report)
		requireState(t, h.start(), runrec.StateAwaitingApproval)
		if _, found := deviationsBody(baseOverlayReviewer(t, h).Brief); found {
			t.Errorf("report %q gave an Implementer deviations section", report)
		}
	}
}
