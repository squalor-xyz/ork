// SPDX-License-Identifier: GPL-3.0-or-later

package relayreport

import (
	"cmp"
	"fmt"
	"html/template"
	"math"
	"strconv"
	"strings"
	"time"
)

// The geometry of a barChart, in SVG units, as drawTrend in dashboard.js has
// it (S1497; adj 947, 1033): the same width, plot and day labels, so a static
// chart and a script chart match.
const (
	barChartW   = 720 // the script's trendW
	barChartH   = 150 // the height when barChart.Height is not set
	barPlotLeft = 48  // room for the peak label
	barPlotTop  = 8
	barAxisH    = 30 // room under the plot for the day labels
	barHeadroom = 4  // kept free under barPlotTop, so the peak bar's total fits

	barPhoneCharW = 12 // units a character at the phone rule's 22px, as drawTimeline in dashboard.js says
	barPhoneGap   = 96 // between the x of two day labels a phone shows
)

// barSeries is one stacked series of a barChart: one count, 0 or more, for
// each day of the chart, drawn with the fill class pFill.
type barSeries struct {
	Name   string
	Fill   int
	Values []int
}

// barChart is a stacked bar per day or per category, drawn in Go as SVG for a
// page with no script (S1497; adj 1033). Days are consecutive YYYY-MM-DD,
// oldest first; Categories, when set, are the slots instead (S1501). The series
// stack from the first one up. Height 0 is barChartH. Suffix follows the value
// in each title and total. Titles, when set, holds one title for each slot,
// used for every part of its bar (S1504).
type barChart struct {
	ID, Label  string
	Days       []string
	Categories []string
	Series     []barSeries
	Height     int
	Suffix     string
	Titles     []string
}

// SVG is the chart as one svg element. The y axis says 0 and the tallest slot's
// total, each part of a bar is titled "NAME: N, SLOT" (or as Titles says) and
// the total is over the bar; a slot with no value draws nothing and keeps its
// place. SLOT is the category, or the MM-DD of the day. Every category is
// written under the plot; of the days, the first, the last and each Monday 3 or
// more days from another label are. The page CSS sizes the text. Every caller
// string is escaped. A text that would collide only at a phone's larger text
// has the class opt, which the phone rule hides (S1537): a total wider than its
// slot, and a Monday label less than barPhoneGap from the day label a phone
// shows before it or from the x of the last day.
func (c barChart) SVG() template.HTML {
	height := cmp.Or(c.Height, barChartH)
	bottom := height - barAxisH
	slots := c.Categories
	if len(slots) == 0 {
		for _, day := range c.Days {
			slots = append(slots, barDay(day))
		}
	}
	step := float64(barChartW-barPlotLeft) / float64(len(slots))
	width := step * 0.7
	peak := 0
	for i := range slots {
		total := 0
		for _, s := range c.Series {
			total += s.Values[i]
		}
		peak = max(peak, total)
	}
	var b strings.Builder
	text := func(class string, x, y float64, anchor, s string) {
		if class != "" {
			class = ` class="` + class + `"`
		}
		fmt.Fprintf(&b, `<text%s x="%s" y="%s" text-anchor="%s">%s</text>`, class, barUnits(x), barUnits(y), anchor, template.HTMLEscapeString(s))
	}
	fmt.Fprintf(&b, `<svg id="%s" viewBox="0 0 %d %d" role="img" aria-label="%s">`, template.HTMLEscapeString(c.ID), barChartW, height, template.HTMLEscapeString(c.Label))
	fmt.Fprintf(&b, `<line class="axis" x1="%d" y1="%d" x2="%d" y2="%d"></line>`, barPlotLeft, bottom, barChartW, bottom)
	fmt.Fprintf(&b, `<line class="axis" x1="%d" y1="%d" x2="%d" y2="%d"></line>`, barPlotLeft, barPlotTop, barPlotLeft, bottom)
	text("", barPlotLeft-4, float64(bottom), "end", "0")
	if peak > 0 {
		text("", barPlotLeft-4, barPlotTop+8, "end", barAxisCount(peak))
	}
	for i, slot := range slots {
		x := barPlotLeft + float64(i)*step
		y, total := float64(bottom), 0
		for _, s := range c.Series {
			n := s.Values[i]
			if n == 0 {
				continue
			}
			h := max(1, float64(n)*float64(bottom-barPlotTop-barHeadroom)/float64(peak))
			y -= h
			total += n
			title := fmt.Sprintf("%s: %d%s, %s", barName(s.Name), n, c.Suffix, slot)
			if len(c.Titles) > 0 {
				title = c.Titles[i]
			}
			fmt.Fprintf(&b, `<rect class="p%d" x="%s" y="%s" width="%s" height="%s"><title>%s</title></rect>`,
				s.Fill, barUnits(x+(step-width)/2), barUnits(y), barUnits(width), barUnits(h), template.HTMLEscapeString(title))
		}
		if total > 0 {
			label, class := strconv.Itoa(total)+c.Suffix, ""
			if float64(len(label))*barPhoneCharW > step {
				class = "opt"
			}
			text(class, x+step/2, y-3, "middle", label)
		}
	}
	// Mondays are 7 days apart, so on a wide screen only the first and last
	// day can be too close to one.
	last := len(slots) - 1
	lastX := barPlotLeft + float64(last)*step
	phoneX := float64(barPlotLeft) // x of the last day label a phone shows
	for i, slot := range slots {
		x, y := barPlotLeft+float64(i)*step, float64(height-4)
		if len(c.Categories) > 0 {
			text("", x+step/2, y, "middle", slot)
			continue
		}
		at, err := time.Parse(time.DateOnly, c.Days[i])
		switch {
		case i == 0:
			text("", x, y, "start", slot)
		case i == last:
			text("", x+step, y, "end", slot)
		case err == nil && at.Weekday() == time.Monday && i > 2 && last-i > 2:
			mid, class := x+step/2, ""
			if mid-phoneX < barPhoneGap || lastX-mid < barPhoneGap {
				class = "opt"
			} else {
				phoneX = mid
			}
			text(class, mid, y, "middle", slot)
		}
	}
	b.WriteString("</svg>")
	return template.HTML(b.String())
}

// legend is the chart's series, each with its swatch, as the dashboard pages
// write a legend; a chart of one series has none.
func (c barChart) legend() template.HTML {
	if len(c.Series) < 2 {
		return ""
	}
	var b strings.Builder
	for _, s := range c.Series {
		fmt.Fprintf(&b, `<span><span class="swatch p%d"></span>%s </span>`, s.Fill, template.HTMLEscapeString(barName(s.Name)))
	}
	return template.HTML(b.String())
}

// meterItem is one row of meterRows.
type meterItem struct {
	Label string
	N     int
}

// meterRows is one horizontal bar per item, in the given order, each as wide as
// its count is of the largest and titled with it, for a page with no script
// (S1501). The page CSS draws it. The labels are escaped.
func meterRows(items []meterItem) template.HTML {
	peak := 0
	for _, item := range items {
		peak = max(peak, item.N)
	}
	var b strings.Builder
	for _, item := range items {
		fmt.Fprintf(&b, `<div class="meter"><span class="meter-label">%s</span><span class="meter-n">%d</span><span class="meter-track" title="%d"><span class="meter-bar" style="width:%d%%"></span></span></div>`,
			template.HTMLEscapeString(item.Label), item.N, item.N, int(math.Round(reportPercent(item.N, peak))))
	}
	return template.HTML(b.String())
}

// barName is a series name, or "none" for the empty one, as the script says it.
func barName(name string) string { return cmp.Or(name, "none") }

// barDay is the MM-DD of a YYYY-MM-DD day.
func barDay(day string) string { return day[len("2006-"):] }

// barUnits is v as an SVG coordinate, to at most two decimals.
func barUnits(v float64) string { return strconv.FormatFloat(math.Round(v*100)/100, 'f', -1, 64) }

// barAxisCount is a y-axis count as the script's axisShort writes it: 9,999 in
// full, then 45k, then 12.3M, rounded half up.
func barAxisCount(n int) string {
	switch {
	case n >= 1_000_000:
		tenths := (n + 50_000) / 100_000
		if tenths%10 == 0 {
			return fmt.Sprintf("%dM", tenths/10)
		}
		return fmt.Sprintf("%d.%dM", tenths/10, tenths%10)
	case n >= 10_000:
		return fmt.Sprintf("%dk", (n+500)/1000)
	}
	return dashboardThousands(n)
}
