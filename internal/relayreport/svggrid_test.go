// SPDX-License-Identifier: GPL-3.0-or-later

package relayreport

import (
	"fmt"
	"strings"
	"testing"
)

func TestHourGridLevels(t *testing.T) {
	cells := []struct{ hour, count, level int }{{0, 1, 1}, {1, 2, 2}, {2, 3, 3}, {3, 4, 3}, {4, 5, 4}, {5, 17, 4}}
	counts := map[string]int{}
	for _, c := range cells {
		counts[fmt.Sprintf("2026-12-06T%02d", c.hour)] = c.count
	}
	got := string(hourGrid([]string{"2026-12-06", "2026-12-07"}, counts, "2026-12-06T00", "2026-12-07T23"))
	if want := `<svg role="img" aria-label="Landings per hour over the last 7 days" viewBox="0 0 720 68">`; !strings.HasPrefix(got, want) {
		t.Errorf("grid does not start with %q:\n%s", want, got)
	}
	// The number lets the pointer through, so the cell title shows under it. It
	// is black on every fill (adj 1053).
	for _, c := range cells {
		x := 72 + c.hour*26
		want := fmt.Sprintf(`<rect class="h%d" x="%d" y="0" width="24" height="22"><title>12-06 %02d:00: %d landed</title></rect><text x="%d" y="15" text-anchor="middle" pointer-events="none" style="fill:var(--ink)">%d</text>`,
			c.level, x, c.hour, c.count, x+12, c.count)
		if !strings.Contains(got, want) {
			t.Errorf("grid lacks %q:\n%s", want, got)
		}
	}
	// A cell with no landing is only its faint background.
	for _, want := range []string{
		`<rect class="h0" x="228" y="0" width="24" height="22"></rect>`,
		`<rect class="h0" x="72" y="26" width="24" height="22"></rect>`,
		// The weekday is a span the phone rule hides, so the date fits.
		`<text class="day" x="0" y="15">12-06<tspan class="opt"> Sun</tspan></text>`,
		`<text class="day" x="0" y="41">12-07<tspan class="opt"> Mon</tspan></text>`,
		`<text x="72" y="64">00</text>`, `<text x="228" y="64">06</text>`, `<text x="384" y="64">12</text>`, `<text x="540" y="64">18</text>`,
	} {
		if !strings.Contains(got, want) {
			t.Errorf("grid lacks %q:\n%s", want, got)
		}
	}
	if n := strings.Count(got, `class="h0"`); n != 48-len(cells) {
		t.Errorf("grid has %d empty cells, want %d", n, 48-len(cells))
	}
	// 2 day labels, 6 counts and 4 hour labels.
	if n := strings.Count(got, "<text"); n != 12 {
		t.Errorf("grid has %d texts, want 12", n)
	}
}

// An hour outside the window has no cell (adj 1055).
func TestHourGridOutsideWindow(t *testing.T) {
	got := string(hourGrid([]string{"2026-12-06", "2026-12-07"}, nil, "2026-12-06T08", "2026-12-07T07"))
	if n := strings.Count(got, `class="h0"`); n != 24 {
		t.Errorf("grid has %d empty cells, want 24:\n%s", n, got)
	}
	for _, c := range []struct {
		x, y  int
		drawn bool
	}{{280, 0, true}, {254, 0, false}, {254, 26, true}, {280, 26, false}} {
		cell := fmt.Sprintf(`<rect class="h0" x="%d" y="%d" width="24" height="22"></rect>`, c.x, c.y)
		if drawn := strings.Contains(got, cell); drawn != c.drawn {
			t.Errorf("cell at x %d y %d drawn = %v, want %v:\n%s", c.x, c.y, drawn, c.drawn, got)
		}
	}
}

func TestHourGridEscapes(t *testing.T) {
	got := string(hourGrid([]string{`<b>&"day`}, map[string]int{`<b>&"dayT00`: 1}, "", ""))
	for _, want := range []string{`>&lt;b&gt;&amp;&#34;day</text>`, `<title>&lt;b&gt;&amp;&#34;day 00:00: 1 landed</title>`} {
		if !strings.Contains(got, want) {
			t.Errorf("label not escaped, want %q:\n%s", want, got)
		}
	}
	if strings.Contains(got, "<b>") {
		t.Errorf("raw label in the grid:\n%s", got)
	}
}
