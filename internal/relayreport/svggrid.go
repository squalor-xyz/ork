// SPDX-License-Identifier: GPL-3.0-or-later

package relayreport

import (
	"fmt"
	"html/template"
	"strings"
	"time"
)

// The geometry of the day-by-hour grid, in SVG units.
const (
	gridW     = 720
	gridLeft  = 72 // room for the day labels
	gridCol   = 26 // one hour, cell and gap
	gridCellW = 24
	gridCellH = 22
	gridRow   = gridCellH + 4
	gridAxisH = 16
)

// hourGrid draws landings as a day-by-hour grid (S1505; adj 1034, 1051): one
// row per day of days ("2006-01-02") and one column per hour.
// counts is keyed by the wall-clock hour, "2006-01-02T15", and from and to are
// the first and last such keys of the window. A cell with a landing writes its
// count in black (adj 1053) and has a title; its class h1 to h4 rises with the
// count (1, 2, 3 or 4, 5 or more). It is drawn even outside the window. A cell
// without one is h0 inside the window and is not drawn outside it (adj 1055).
func hourGrid(days []string, counts map[string]int, from, to string) template.HTML {
	var b strings.Builder
	h := len(days)*gridRow + gridAxisH
	fmt.Fprintf(&b, `<svg role="img" aria-label="Landings per hour over the last 7 days" viewBox="0 0 %d %d">`, gridW, h)
	for i, day := range days {
		y := i * gridRow
		// The phone rule hides opt, so a narrow screen shows the date alone,
		// at the size of the other labels, inside its margin.
		date, weekday := day, ""
		if t, err := time.Parse(time.DateOnly, day); err == nil {
			date, weekday = t.Format("01-02"), `<tspan class="opt"> `+t.Format("Mon")+`</tspan>`
		}
		fmt.Fprintf(&b, "\n"+`<text class="day" x="0" y="%d">%s%s</text>`, y+15, template.HTMLEscapeString(date), weekday)
		for hour := range 24 {
			x := gridLeft + hour*gridCol
			key := fmt.Sprintf("%sT%02d", day, hour)
			n := counts[key]
			if n == 0 {
				if key >= from && key <= to {
					fmt.Fprintf(&b, `<rect class="h0" x="%d" y="%d" width="%d" height="%d"></rect>`, x, y, gridCellW, gridCellH)
				}
				continue
			}
			level := min(n, 3)
			if n >= 5 {
				level = 4
			}
			fmt.Fprintf(&b, `<rect class="h%d" x="%d" y="%d" width="%d" height="%d"><title>%s %02d:00: %d landed</title></rect>`,
				level, x, y, gridCellW, gridCellH, template.HTMLEscapeString(date), hour, n)
			fmt.Fprintf(&b, `<text x="%d" y="%d" text-anchor="middle" pointer-events="none" style="fill:var(--ink)">%d</text>`, x+gridCellW/2, y+15, n)
		}
	}
	b.WriteString("\n")
	for hour := 0; hour < 24; hour += 6 {
		fmt.Fprintf(&b, `<text x="%d" y="%d">%02d</text>`, gridLeft+hour*gridCol, h-4, hour)
	}
	b.WriteString("</svg>")
	return template.HTML(b.String())
}
