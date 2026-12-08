// SPDX-License-Identifier: GPL-3.0-or-later

package relayreport

import (
	"fmt"
	"reflect"
	"regexp"
	"strings"
	"testing"
	"time"
)

// barRects returns each rect of svg as "CLASS x y width height TITLE".
func barRects(svg string) []string {
	var rects []string
	for _, m := range regexp.MustCompile(`<rect class="(p[0-9])" x="([^"]*)" y="([^"]*)" width="([^"]*)" height="([^"]*)"><title>([^<]*)</title></rect>`).FindAllStringSubmatch(svg, -1) {
		rects = append(rects, strings.Join(m[1:], " "))
	}
	return rects
}

// barTexts returns each text of svg that has no class as "x y anchor TEXT".
func barTexts(svg string) []string {
	var texts []string
	for _, m := range regexp.MustCompile(`<text x="([^"]*)" y="([^"]*)" text-anchor="([^"]*)">([^<]*)</text>`).FindAllStringSubmatch(svg, -1) {
		texts = append(texts, strings.Join(m[1:], " "))
	}
	return texts
}

// barOptTexts returns each text of svg that a phone hides as "x y anchor TEXT".
func barOptTexts(svg string) []string {
	var texts []string
	for _, m := range regexp.MustCompile(`<text class="opt" x="([^"]*)" y="([^"]*)" text-anchor="([^"]*)">([^<]*)</text>`).FindAllStringSubmatch(svg, -1) {
		texts = append(texts, strings.Join(m[1:], " "))
	}
	return texts
}

// barDays is n days from first, as YYYY-MM-DD.
func barDays(t *testing.T, first string, n int) []string {
	t.Helper()
	at, err := time.Parse("2006-01-02", first)
	if err != nil {
		t.Fatal(err)
	}
	days := make([]string, n)
	for i := range days {
		days[i] = at.AddDate(0, 0, i).Format("2006-01-02")
	}
	return days
}

func TestBarChartStacksSeries(t *testing.T) {
	svg := string(barChart{ID: "things", Label: "Things per day", Days: []string{"2026-12-01", "2026-12-02"}, Series: []barSeries{
		{Name: "alpha", Fill: 0, Values: []int{1, 0}},
		{Name: "beta", Fill: 1, Values: []int{2, 3}},
	}}.SVG())
	if want := `<svg id="things" viewBox="0 0 720 150" role="img" aria-label="Things per day">`; !strings.HasPrefix(svg, want) {
		t.Errorf("svg does not start with %q:\n%s", want, svg)
	}
	if !strings.HasSuffix(svg, "</svg>") {
		t.Errorf("svg does not end with </svg>:\n%s", svg)
	}
	for _, want := range []string{
		`<line class="axis" x1="48" y1="120" x2="720" y2="120"></line>`,
		`<line class="axis" x1="48" y1="8" x2="48" y2="120"></line>`,
	} {
		if !strings.Contains(svg, want) {
			t.Errorf("svg lacks %q", want)
		}
	}
	// Two slots of 336 units, bars 70% of a slot, stacked up from 120; the
	// peak bar stops at 12 so that its total fits above it.
	if got, want := barRects(svg), []string{
		"p0 98.4 84 235.2 36 alpha: 1, 12-01",
		"p1 98.4 12 235.2 72 beta: 2, 12-01",
		"p1 434.4 12 235.2 108 beta: 3, 12-02",
	}; !reflect.DeepEqual(got, want) {
		t.Errorf("rects = %q, want %q", got, want)
	}
	if got, want := barTexts(svg), []string{
		"44 120 end 0",
		"44 16 end 3",
		"216 9 middle 3",
		"552 9 middle 3",
		"48 146 start 12-01",
		"720 146 end 12-02",
	}; !reflect.DeepEqual(got, want) {
		t.Errorf("texts = %q, want %q", got, want)
	}
	if strings.Contains(svg, "font-size") {
		t.Error("svg sets a font size; the page CSS does")
	}
}

func TestBarChartEmptyDays(t *testing.T) {
	svg := string(barChart{Days: barDays(t, "2026-12-01", 3), Series: []barSeries{{Name: "alpha", Values: []int{2, 0, 1}}}}.SVG())
	if got, want := barRects(svg), []string{
		"p0 81.6 12 156.8 108 alpha: 2, 12-01",
		"p0 529.6 66 156.8 54 alpha: 1, 12-03",
	}; !reflect.DeepEqual(got, want) {
		t.Errorf("rects = %q, want %q", got, want)
	}
	if n := strings.Count(svg, "<rect"); n != 2 {
		t.Errorf("svg has %d rects, want 2", n)
	}
	if got, want := barTexts(svg), []string{
		"44 120 end 0",
		"44 16 end 2",
		"160 9 middle 2",
		"608 63 middle 1",
		"48 146 start 12-01",
		"720 146 end 12-03",
	}; !reflect.DeepEqual(got, want) {
		t.Errorf("texts = %q, want %q", got, want)
	}

	// With no value at all there is no peak to write.
	svg = string(barChart{Days: barDays(t, "2026-12-01", 2), Series: []barSeries{{Name: "alpha", Values: []int{0, 0}}}}.SVG())
	if got, want := barTexts(svg), []string{"44 120 end 0", "48 146 start 12-01", "720 146 end 12-02"}; !reflect.DeepEqual(got, want) {
		t.Errorf("texts of an empty chart = %q, want %q", got, want)
	}
	if strings.Contains(svg, "<rect") {
		t.Error("empty chart has a rect")
	}
}

func TestBarChartLabels(t *testing.T) {
	// With no values the texts under the plot are the day labels alone.
	for _, tc := range []struct {
		first string
		want  []string
	}{
		// A Tuesday: Mondays in slot 6 and in the last slot.
		{"2026-12-01", []string{"48 146 start 12-01", "360 146 middle 12-07", "720 146 end 12-14"}},
		// A Wednesday: the second Monday is 1 slot from the last day.
		{"2026-12-02", []string{"48 146 start 12-02", "312 146 middle 12-07", "720 146 end 12-15"}},
		// A Thursday: the second Monday is 2 slots from the last day.
		{"2026-12-03", []string{"48 146 start 12-03", "264 146 middle 12-07", "720 146 end 12-16"}},
		// A Friday: both Mondays are 3 slots from an end.
		{"2026-12-04", []string{"48 146 start 12-04", "216 146 middle 12-07", "552 146 middle 12-14", "720 146 end 12-17"}},
		// A Saturday: the first Monday is 2 slots from the first day.
		{"2026-12-05", []string{"48 146 start 12-05", "504 146 middle 12-14", "720 146 end 12-18"}},
	} {
		texts := barTexts(string(barChart{Days: barDays(t, tc.first, 14)}.SVG()))
		if want := append([]string{"44 120 end 0"}, tc.want...); !reflect.DeepEqual(texts, want) {
			t.Errorf("from %s: texts = %q, want %q", tc.first, texts, want)
		}
	}
	// One day is labeled once.
	if got, want := barTexts(string(barChart{Days: []string{"2026-12-07"}}.SVG())), []string{"44 120 end 0", "48 146 start 12-07"}; !reflect.DeepEqual(got, want) {
		t.Errorf("one day: texts = %q, want %q", got, want)
	}
}

// barHundreds is a chart of n days from 2026-12-04, each with the value v.
func barHundreds(t *testing.T, n, v int, suffix string) string {
	t.Helper()
	values := make([]int, n)
	for i := range values {
		values[i] = v
	}
	return string(barChart{Days: barDays(t, "2026-12-04", n), Series: []barSeries{{Name: "runs", Values: values}}, Suffix: suffix}.SVG())
}

// barTotals counts the texts that are the total text over a bar.
func barTotals(texts []string, total string) int {
	n := 0
	for _, text := range texts {
		if strings.HasSuffix(text, " middle "+total) {
			n++
		}
	}
	return n
}

func TestBarChartPhoneTotals(t *testing.T) {
	// 30 slots of 22.4 units: "100" needs 36 on a phone.
	svg := barHundreds(t, 30, 100, "")
	if got := barTotals(barOptTexts(svg), "100"); got != 30 {
		t.Errorf("30 days: %d totals are opt, want 30", got)
	}
	if got := barTotals(barTexts(svg), "100"); got != 0 {
		t.Errorf("30 days: %d totals have no class, want 0", got)
	}
	// 14 slots of 48 units hold it.
	svg = barHundreds(t, 14, 100, "")
	if got := barTotals(barTexts(svg), "100"); got != 14 {
		t.Errorf("14 days: %d totals have no class, want 14", got)
	}
	if got := barOptTexts(svg); len(got) != 0 {
		t.Errorf("14 days: opt texts = %q, want none", got)
	}
}

func TestBarChartPhoneTotalWidth(t *testing.T) {
	// 28 slots of 24 units: "10" is exactly as wide, so it stays.
	if got := barTotals(barTexts(barHundreds(t, 28, 10, "")), "10"); got != 28 {
		t.Errorf("a total as wide as its slot: %d shown, want 28", got)
	}
	// The suffix counts: "10%" is 36 units and no longer fits.
	if got := barTotals(barOptTexts(barHundreds(t, 28, 10, "%")), "10%"); got != 28 {
		t.Errorf("a total with a suffix: %d opt, want 28", got)
	}
}

func TestBarChartPhoneDayLabels(t *testing.T) {
	// A Friday: Mondays in slots 3, 10, 17 and 24, slots of 22.4 units. Slot 3
	// is too close to the first label for a phone.
	svg := string(barChart{Days: barDays(t, "2026-12-04", 30)}.SVG())
	if got, want := barTexts(svg), []string{
		"44 120 end 0",
		"48 146 start 12-04",
		"283.2 146 middle 12-14",
		"440 146 middle 12-21",
		"596.8 146 middle 12-28",
		"720 146 end 01-02",
	}; !reflect.DeepEqual(got, want) {
		t.Errorf("texts = %q, want %q", got, want)
	}
	if got, want := barOptTexts(svg), []string{"126.4 146 middle 12-07"}; !reflect.DeepEqual(got, want) {
		t.Errorf("opt texts = %q, want %q", got, want)
	}
}

func TestBarChartPhoneWeekSpacing(t *testing.T) {
	// 70 slots of 9.6 units put Mondays 67.2 apart, so a phone shows every
	// other one. The last Monday is clear of the one before it, but 24 units
	// from the last day.
	svg := string(barChart{Days: barDays(t, "2026-12-04", 70)}.SVG())
	if got, want := barTexts(svg), []string{
		"44 120 end 0",
		"48 146 start 12-04",
		"148.8 146 middle 12-14",
		"283.2 146 middle 12-28",
		"417.6 146 middle 01-11",
		"552 146 middle 01-25",
		"720 146 end 02-11",
	}; !reflect.DeepEqual(got, want) {
		t.Errorf("texts = %q, want %q", got, want)
	}
	if got, want := barOptTexts(svg), []string{
		"81.6 146 middle 12-07",
		"216 146 middle 12-21",
		"350.4 146 middle 01-04",
		"484.8 146 middle 01-18",
		"619.2 146 middle 02-01",
		"686.4 146 middle 02-08",
	}; !reflect.DeepEqual(got, want) {
		t.Errorf("opt texts = %q, want %q", got, want)
	}
}

func TestBarChartEscapes(t *testing.T) {
	chart := barChart{ID: `a"b`, Label: `<i> "x"`, Days: []string{"2026-12-01"}, Series: []barSeries{
		{Name: "<b>", Fill: 0, Values: []int{1}},
		{Name: "beta", Fill: 1, Values: []int{1}},
	}}
	svg, legend := string(chart.SVG()), string(chart.legend())
	for _, want := range []string{`id="a&#34;b"`, `aria-label="&lt;i&gt; &#34;x&#34;"`, "<title>&lt;b&gt;: 1, 12-01</title>"} {
		if !strings.Contains(svg, want) {
			t.Errorf("svg lacks %q:\n%s", want, svg)
		}
	}
	if want := `<span class="swatch p0"></span>&lt;b&gt; </span>`; !strings.Contains(legend, want) {
		t.Errorf("legend lacks %q:\n%s", want, legend)
	}
	for _, text := range []string{svg, legend} {
		if strings.Contains(text, "<b>") || strings.Contains(text, "<i>") {
			t.Errorf("a caller string reaches the page raw:\n%s", text)
		}
	}
}

func TestBarChartLegend(t *testing.T) {
	one := barChart{Days: []string{"2026-12-01"}, Series: []barSeries{{Name: "alpha", Values: []int{1}}}}
	if got := one.legend(); got != "" {
		t.Errorf("legend of one series = %q, want none", got)
	}
	two := barChart{Days: []string{"2026-12-01"}, Series: []barSeries{{Name: "", Fill: 2, Values: []int{1}}, {Name: "beta", Fill: 5, Values: []int{2}}}}
	if got, want := string(two.legend()), `<span><span class="swatch p2"></span>none </span><span><span class="swatch p5"></span>beta </span>`; got != want {
		t.Errorf("legend = %q, want %q", got, want)
	}
	// A series with no name is "none" in its title too, as in the script.
	if svg := string(two.SVG()); !strings.Contains(svg, "<title>none: 1, 12-01</title>") {
		t.Errorf("svg lacks the none title:\n%s", svg)
	}
}

func TestBarChartPeakShortened(t *testing.T) {
	for _, tc := range []struct {
		peak int
		want string
	}{{9999, "9,999"}, {10000, "10k"}, {12499, "12k"}, {12500, "13k"}, {1234567, "1.2M"}, {1250000, "1.3M"}, {2000000, "2M"}} {
		svg := string(barChart{Days: []string{"2026-12-01", "2026-12-02"}, Series: []barSeries{{Name: "tokens", Values: []int{tc.peak, 1}}}}.SVG())
		texts := barTexts(svg)
		if want := "44 16 end " + tc.want; len(texts) < 2 || texts[1] != want {
			t.Errorf("peak %d: texts = %q, want the second %q", tc.peak, texts, want)
		}
		// The titles keep the full number, and a small part stays visible.
		if want := fmt.Sprintf("<title>tokens: %d, 12-01</title>", tc.peak); !strings.Contains(svg, want) {
			t.Errorf("peak %d: svg lacks %q", tc.peak, want)
		}
		if rects := barRects(svg); len(rects) != 2 || rects[1] != "p0 434.4 119 235.2 1 tokens: 1, 12-02" {
			t.Errorf("peak %d: rects = %q, want a 1-unit part on 12-02", tc.peak, rects)
		}
	}
}

func TestBarChartCategories(t *testing.T) {
	svg := string(barChart{Categories: []string{"0", "1", "2"}, Series: []barSeries{{Name: "runs", Values: []int{1, 0, 2}}}}.SVG())
	if got, want := barRects(svg), []string{
		"p0 81.6 66 156.8 54 runs: 1, 0",
		"p0 529.6 12 156.8 108 runs: 2, 2",
	}; !reflect.DeepEqual(got, want) {
		t.Errorf("rects = %q, want %q", got, want)
	}
	if got, want := barTexts(svg), []string{
		"44 120 end 0",
		"44 16 end 2",
		"160 63 middle 1",
		"608 9 middle 2",
		"160 146 middle 0",
		"384 146 middle 1",
		"608 146 middle 2",
	}; !reflect.DeepEqual(got, want) {
		t.Errorf("texts = %q, want %q", got, want)
	}

	// A category that looks like a day is not read as one.
	svg = string(barChart{Categories: []string{"2026-12-07", "<b>"}, Series: []barSeries{{Name: "runs", Values: []int{1, 1}}}}.SVG())
	if got, want := barTexts(svg)[4:], []string{"216 146 middle 2026-12-07", "552 146 middle &lt;b&gt;"}; !reflect.DeepEqual(got, want) {
		t.Errorf("labels = %q, want %q", got, want)
	}
	for _, want := range []string{"<title>runs: 1, 2026-12-07</title>", "<title>runs: 1, &lt;b&gt;</title>"} {
		if !strings.Contains(svg, want) {
			t.Errorf("svg lacks %q:\n%s", want, svg)
		}
	}
}

func TestBarChartSuffix(t *testing.T) {
	svg := string(barChart{Suffix: "%", Categories: []string{"local", "cloud"}, Series: []barSeries{{Name: "OK", Values: []int{26, 79}}}}.SVG())
	var titles []string
	for _, m := range regexp.MustCompile(`<title>([^<]*)</title>`).FindAllStringSubmatch(svg, -1) {
		titles = append(titles, m[1])
	}
	if want := []string{"OK: 26%, local", "OK: 79%, cloud"}; !reflect.DeepEqual(titles, want) {
		t.Errorf("titles = %q, want %q", titles, want)
	}
	// The y axis stays a bare count; the totals carry the suffix.
	texts := barTexts(svg)
	for i := range texts {
		texts[i] = strings.SplitN(texts[i], " ", 4)[3]
	}
	if want := []string{"0", "79", "26%", "79%", "local", "cloud"}; !reflect.DeepEqual(texts, want) {
		t.Errorf("texts = %q, want %q", texts, want)
	}
}

func TestMeterRows(t *testing.T) {
	// The track's title is the bar's: every bar says its value.
	row := func(label string, n, width int) string {
		return fmt.Sprintf(`<div class="meter"><span class="meter-label">%s</span><span class="meter-n">%d</span><span class="meter-track" title="%d"><span class="meter-bar" style="width:%d%%"></span></span></div>`, label, n, n, width)
	}
	if got, want := string(meterRows([]meterItem{{Label: "a -> b", N: 5}, {Label: "c -> d", N: 4}})), row("a -&gt; b", 5, 100)+row("c -&gt; d", 4, 80); got != want {
		t.Errorf("rows = %q, want %q", got, want)
	}
	// The largest count need not come first; 12.5% rounds to 13.
	if got, want := string(meterRows([]meterItem{{Label: "<b>", N: 1}, {Label: "x", N: 8}})), row("&lt;b&gt;", 1, 13)+row("x", 8, 100); got != want {
		t.Errorf("rows = %q, want %q", got, want)
	}
	if got := meterRows(nil); got != "" {
		t.Errorf("rows of nothing = %q, want none", got)
	}
}

func TestBarChartHeight(t *testing.T) {
	svg := string(barChart{Height: 200, Days: []string{"2026-12-01"}, Series: []barSeries{{Name: "alpha", Values: []int{1}}}}.SVG())
	for _, want := range []string{`viewBox="0 0 720 200"`, `x1="48" y1="170" x2="720" y2="170"`, `x1="48" y1="8" x2="48" y2="170"`} {
		if !strings.Contains(svg, want) {
			t.Errorf("svg lacks %q:\n%s", want, svg)
		}
	}
	if got, want := barTexts(svg), []string{"44 170 end 0", "44 16 end 1", "384 9 middle 1", "48 196 start 12-01"}; !reflect.DeepEqual(got, want) {
		t.Errorf("texts = %q, want %q", got, want)
	}
}
