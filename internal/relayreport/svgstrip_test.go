// SPDX-License-Identifier: GPL-3.0-or-later

package relayreport

import (
	"html/template"
	"strings"
	"testing"
	"time"
)

// stripFrom and stripTo are the 24 hours of the strip tests, noon to noon in UTC.
var (
	stripFrom = time.Date(2026, 12, 6, 12, 0, 0, 0, time.UTC)
	stripTo   = time.Date(2026, 12, 7, 12, 0, 0, 0, time.UTC)
)

// TestOutageStripLanes checks the geometry and the titles of the strip (S1502):
// one lane per vendor in name order, a window as a bar over its share of the
// plot, an out-of-credits window with the hatched class, and axis labels for
// the start, the middle and the end.
func TestOutageStripLanes(t *testing.T) {
	windows := []outageWindow{
		{Vendor: "grok", Cause: "error", Exits: 2, Start: time.Date(2026, 12, 7, 9, 0, 0, 0, time.UTC), End: time.Date(2026, 12, 7, 9, 30, 0, 0, time.UTC)},
		{Vendor: "codex", Cause: "out_of_credits", Exits: 3, Start: time.Date(2026, 12, 7, 6, 0, 0, 0, time.UTC), End: time.Date(2026, 12, 7, 7, 0, 0, 0, time.UTC)},
	}
	got := string(outageStrip(stripFrom, stripTo, windows, time.UTC))
	for _, want := range []string{
		`<svg role="img" aria-label="Vendor failure windows, last 24 hours" viewBox="0 0 720 64">`,
		`<text x="0" y="13">codex</text>`,
		`<text x="0" y="37">grok</text>`,
		`<rect class="out credits" x="564" y="0" width="26" height="18"><title>codex: out_of_credits, 3 exits, 06:00-07:00</title></rect>`,
		`<rect class="out" x="642" y="24" width="13" height="18"><title>grok: error, 2 exits, 09:00-09:30</title></rect>`,
		`<text x="96" y="60" text-anchor="start">12:00</text>`,
		`<text x="408" y="60" text-anchor="middle">00:00</text>`,
		`<text x="720" y="60" text-anchor="end">12:00</text>`,
		`<defs><pattern id="credits-hatch" width="6" height="6"`,
	} {
		if !strings.Contains(got, want) {
			t.Errorf("strip lacks %q:\n%s", want, got)
		}
	}
	if n := strings.Count(got, "<svg"); n != 1 {
		t.Errorf("strip has %d svg elements, want 1", n)
	}
}

// TestOutageStripMinWidth checks that a window with the same start and end still
// draws at least 3 units wide (S1502), and that one at the end of the axis is
// moved left to stay inside the strip.
func TestOutageStripMinWidth(t *testing.T) {
	at := time.Date(2026, 12, 7, 0, 0, 0, 0, time.UTC)
	got := string(outageStrip(stripFrom, stripTo, []outageWindow{{Vendor: "codex", Cause: "error", Exits: 1, Start: at, End: at}}, time.UTC))
	if want := `<rect class="out" x="408" y="0" width="3" height="18">`; !strings.Contains(got, want) {
		t.Errorf("strip lacks the minimum-width bar %q:\n%s", want, got)
	}
	got = string(outageStrip(stripFrom, stripTo, []outageWindow{{Vendor: "codex", Cause: "error", Exits: 1, Start: stripTo, End: stripTo}}, time.UTC))
	if want := `<rect class="out" x="717" y="0" width="3" height="18">`; !strings.Contains(got, want) {
		t.Errorf("strip lacks the end-of-axis bar inside the strip %q:\n%s", want, got)
	}
}

// TestOutageStripEmpty checks that a strip with no window is empty, so a page
// without a failure window draws no strip (S1502).
//
// ork:passes-on-base
func TestOutageStripEmpty(t *testing.T) {
	if got := outageStrip(stripFrom, stripTo, nil, time.UTC); got != template.HTML("") {
		t.Errorf("strip without windows = %q, want empty", got)
	}
}

// TestOutageStripEscapes checks that the vendor, the cause and the title of a
// bar are escaped (S1502).
func TestOutageStripEscapes(t *testing.T) {
	at := time.Date(2026, 12, 7, 0, 0, 0, 0, time.UTC)
	got := string(outageStrip(stripFrom, stripTo, []outageWindow{{Vendor: "<v>", Cause: `a"b`, Exits: 1, Start: at, End: at}}, time.UTC))
	if strings.Contains(got, "<v>") || strings.Contains(got, `a"b`) {
		t.Errorf("strip holds an unescaped vendor or cause:\n%s", got)
	}
	if want := "&lt;v&gt;: a&#34;b, 1 exit, 00:00-00:00"; !strings.Contains(got, want) {
		t.Errorf("strip lacks the escaped title %q:\n%s", want, got)
	}
}
