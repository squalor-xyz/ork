// SPDX-License-Identifier: GPL-3.0-or-later

package relayreport

import (
	"fmt"
	"html/template"
	"slices"
	"strings"
	"time"
)

// The geometry of outageStrip, in SVG units (S1502): the vendor names sit in
// the left margin and the plot takes the rest of the width. Each vendor has a
// lane of stripLane units with stripGap between lanes, and the axis labels sit
// under the lanes in stripAxisH units.
const (
	stripW     = 720
	stripLeft  = 96
	stripLane  = 18
	stripGap   = 6
	stripAxisH = 16
	stripMinW  = 3 // the narrowest bar, so a window with no length still shows
)

// outageWindow is one failure window of the vendor strip (S1502).
type outageWindow struct {
	Vendor, Cause string
	Exits         int
	Start, End    time.Time
}

// outageStrip is the vendor failure strip of a page (S1502): one lane per vendor
// with windows, in name order, and each window a bar over its share of the time
// from axisFrom to axisTo. An out-of-credits window has the class "out credits"
// and is hatched; the others are gold. Each bar is titled with its vendor,
// cause, exits and times in loc, and the axis is labelled with its start, its
// middle and its end in loc. It is empty when there is no window. Every text is
// escaped.
func outageStrip(axisFrom, axisTo time.Time, windows []outageWindow, loc *time.Location) template.HTML {
	if len(windows) == 0 {
		return ""
	}
	var vendors []string
	for _, w := range windows {
		if !slices.Contains(vendors, w.Vendor) {
			vendors = append(vendors, w.Vendor)
		}
	}
	slices.Sort(vendors)
	const plotW = stripW - stripLeft
	span := float64(axisTo.Sub(axisFrom))
	// at is the x of a time: the plot's left edge at axisFrom, its right at axisTo.
	at := func(t time.Time) float64 {
		f := 0.0
		if span > 0 {
			f = min(max(float64(t.Sub(axisFrom))/span, 0), 1)
		}
		return stripLeft + f*plotW
	}
	height := len(vendors)*(stripLane+stripGap) + stripAxisH
	var b strings.Builder
	fmt.Fprintf(&b, `<svg role="img" aria-label="Vendor failure windows, last 24 hours" viewBox="0 0 %d %d">`, stripW, height)
	b.WriteString(`<defs><pattern id="credits-hatch" width="6" height="6" patternUnits="userSpaceOnUse" patternTransform="rotate(45)">`)
	b.WriteString(`<rect width="6" height="6" style="fill:var(--surface2)"></rect>`)
	b.WriteString(`<line x1="0" y1="0" x2="0" y2="6" style="stroke:var(--gold);stroke-width:2"></line></pattern></defs>`)
	for i, v := range vendors {
		fmt.Fprintf(&b, `<text x="0" y="%d">%s</text>`, i*(stripLane+stripGap)+13, template.HTMLEscapeString(v))
	}
	for _, w := range windows {
		top := slices.Index(vendors, w.Vendor) * (stripLane + stripGap)
		x0, x1 := at(w.Start), at(w.End)
		width := max(x1-x0, stripMinW)
		x0 = min(x0, stripW-width)
		class := "out"
		if w.Cause == "out_of_credits" {
			class = "out credits"
		}
		fmt.Fprintf(&b, `<rect class="%s" x="%s" y="%d" width="%s" height="%d"><title>%s</title></rect>`,
			class, barUnits(x0), top, barUnits(width), stripLane, template.HTMLEscapeString(stripTitle(w, loc)))
	}
	base := height - 4
	label := func(x float64, anchor string, t time.Time) {
		fmt.Fprintf(&b, `<text x="%s" y="%d" text-anchor="%s">%s</text>`, barUnits(x), base, anchor, t.In(loc).Format("15:04"))
	}
	label(stripLeft, "start", axisFrom)
	label(stripLeft+plotW/2, "middle", axisFrom.Add(axisTo.Sub(axisFrom)/2))
	label(stripW, "end", axisTo)
	b.WriteString("</svg>")
	return template.HTML(b.String())
}

// stripTitle is the title of a window's bar, as "codex: out_of_credits, 3 exits,
// 06:00-07:00", with the times in loc.
func stripTitle(w outageWindow, loc *time.Location) string {
	exits := fmt.Sprintf("%d exits", w.Exits)
	if w.Exits == 1 {
		exits = "1 exit"
	}
	return fmt.Sprintf("%s: %s, %s, %s-%s", w.Vendor, w.Cause, exits, w.Start.In(loc).Format("15:04"), w.End.In(loc).Format("15:04"))
}
