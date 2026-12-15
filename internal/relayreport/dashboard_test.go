// SPDX-License-Identifier: GPL-3.0-or-later

package relayreport

import (
	"encoding/json"
	"fmt"
	"html/template"
	"math"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/squalor-xyz/ork/internal/runrec"
	"github.com/squalor-xyz/ork/internal/source"
)

// dashboardNow is the clock of dashboardFixture (S1100).
var dashboardNow = time.Date(2026, 12, 4, 15, 20, 0, 0, time.FixedZone("EST", -5*3600))

// dashboardFixture is two projects shaped like the daemon status (S1100):
// alpha over its cap with running, paused, landed, old and dismissed runs, and
// beta, adj off, with no cap, one landing and one held slice.
func dashboardFixture() (DashboardInput, time.Time) {
	now := dashboardNow
	ago := func(d time.Duration) time.Time { return now.Add(-d) }
	alpha := DashboardProject{Name: "alpha", Cap: 2, NeedsYou: 3, Runs: []source.EngineRun{
		{ID: "r1", Item: "S1", State: runrec.StateImplement, CreatedAt: ago(time.Hour), UpdatedAt: ago(4 * time.Minute),
			Roles: []source.EngineRole{{Role: "implementer", Round: 1, Vendor: "codex", Model: "gpt-5", StartedAt: ago(4 * time.Minute)}}},
		{ID: "r2", Item: "S2", State: runrec.StateReview, CreatedAt: ago(2 * time.Hour), UpdatedAt: ago(40 * time.Minute)},
		{ID: "r3", Item: "S3", State: runrec.StateGate, CreatedAt: ago(time.Hour), UpdatedAt: ago(2 * time.Minute)},
		{ID: "r4", Item: "S4", State: runrec.StatePaused, Wait: "owner question", CreatedAt: ago(3 * time.Hour), UpdatedAt: ago(10 * time.Minute)},
		{ID: "r5", Item: "S5", State: runrec.StateCommitted, CreatedAt: ago(3 * time.Hour), UpdatedAt: ago(90 * time.Minute)},
		{ID: "r6", Item: "S6", State: runrec.StateCommitted, CreatedAt: ago(31 * time.Hour), UpdatedAt: ago(30 * time.Hour)},
		{ID: "r7", Item: "S7", State: runrec.StateStopped, Dismissed: true, CreatedAt: ago(5 * time.Hour), UpdatedAt: ago(4 * time.Hour)},
	}, Needs: []DashboardNeed{{Kind: "decision", ID: "#12", Title: "design.x: Choose X"}}}
	beta := DashboardProject{Name: "beta", NeedsYou: 1, Runs: []source.EngineRun{
		{ID: "r8", Item: "S8", State: runrec.StateCommitted, CreatedAt: ago(time.Hour), UpdatedAt: ago(20 * time.Minute)},
	}, Needs: []DashboardNeed{{Kind: "held slice", ID: "S9", Title: "Edit launcher"}}}
	return DashboardInput{Projects: []DashboardProject{alpha, beta}, GlobalCap: 4}, now
}

// dashRows returns the rows of r of one kind, in order.
func dashRows(r Report, kind string) []map[string]any {
	var out []map[string]any
	for _, row := range r.Rows {
		if row["kind"] == kind {
			out = append(out, row)
		}
	}
	return out
}

// dashRow returns the row of r with key, failing the test when there is none.
func dashRow(t *testing.T, r Report, key string) map[string]any {
	t.Helper()
	for _, row := range r.Rows {
		if row["key"] == key {
			return row
		}
	}
	t.Fatalf("no row with key %q", key)
	return nil
}

// wantFields fails for each field of row that does not equal want.
func wantFields(t *testing.T, row map[string]any, want map[string]any) {
	t.Helper()
	for field, value := range want {
		if !reflect.DeepEqual(row[field], value) {
			t.Errorf("%v %s = %#v, want %#v", row["key"], field, row[field], value)
		}
	}
}

func TestBuildDashboardTotalsAndProjects(t *testing.T) {
	in, now := dashboardFixture()
	r := BuildDashboard(in, now)
	if r.Version != 1 || r.Project != "" || r.GeneratedAt != "2026-12-04T20:20:00Z" {
		t.Errorf("report head = %d %q %q", r.Version, r.Project, r.GeneratedAt)
	}
	totals := dashRows(r, "dash_totals")
	if len(totals) != 1 {
		t.Fatalf("dash_totals rows = %d, want 1", len(totals))
	}
	wantFields(t, totals[0], map[string]any{"key": "totals", "running": 3, "needs_you": 4, "landed_24h": 2, "active_projects": 1, "projects": 2, "global_cap": 4, "live_error": "", "zone": "EST", "now": "2026-12-04T15:20:00-05:00"})
	wantFields(t, dashRow(t, r, "project:alpha"), map[string]any{"kind": "dash_project", "project": "alpha", "running": 3, "cap": 2, "over_cap": true, "needs_you": 3, "landed_24h": 1, "unavailable": false})
	wantFields(t, dashRow(t, r, "project:beta"), map[string]any{"kind": "dash_project", "project": "beta", "running": 0, "cap": 0, "over_cap": false, "needs_you": 1, "landed_24h": 1})
	var order []string
	for _, row := range dashRows(r, "dash_project") {
		order = append(order, row["project"].(string))
	}
	if !reflect.DeepEqual(order, []string{"alpha", "beta"}) {
		t.Errorf("project order = %v", order)
	}
}

// S1503 (adj 1034): the totals row carries the slots when the daemon status
// gave them, and not under a live error.
func TestBuildDashboardSlots(t *testing.T) {
	in, now := dashboardFixture()
	fields := []string{"cloud_used", "cloud_cap", "local_used", "local_cap"}
	absent := func(name string, in DashboardInput) {
		t.Helper()
		row := dashRow(t, BuildDashboard(in, now), "totals")
		for _, field := range fields {
			if value, ok := row[field]; ok {
				t.Errorf("%s: totals holds %s = %v", name, field, value)
			}
		}
	}
	absent("no slot data", in)
	in.Slots = &SlotUse{CloudUsed: 4, CloudCap: 5, LocalUsed: 1, LocalCap: 2}
	wantFields(t, dashRow(t, BuildDashboard(in, now), "totals"), map[string]any{"cloud_used": 4, "cloud_cap": 5, "local_used": 1, "local_cap": 2})
	in.LiveError = "daemon: connection refused"
	absent("live error", in)
}

// slotPages renders the interactive, live and static pages of in.
func slotPages(t *testing.T, in DashboardInput, now time.Time) map[string]string {
	t.Helper()
	return map[string]string{
		"interactive": dashboardPage(t, in, now, false),
		"live":        dashboardPage(t, in, now, true),
		"static":      staticPage(t, BuildDashboard(in, now)),
	}
}

// The Slots section follows the cards and draws one box per slot of the cap,
// filled when used; over cap is said in words (S1503, adj 1034).
func TestDashboardPageSlotMeters(t *testing.T) {
	const (
		open  = `<section class="wide" id="slots"><h2>Slots</h2>`
		on    = `<span class="slot on"></span>`
		off   = `<span class="slot"></span>`
		blind = `<p class="nofilter" hidden>All projects; this section does not filter by project.</p>`
	)
	in, now := dashboardFixture()
	in.Slots = &SlotUse{CloudUsed: 2, CloudCap: 3, LocalUsed: 1, LocalCap: 2}
	for name, page := range slotPages(t, in, now) {
		section := pageSection(t, page, open)
		for _, want := range []string{
			"Cloud slots: 2 of 3<br>" + on + on + off + "</p>",
			"Local slots: 1 of 2<br>" + on + off + "</p>",
			"<small>Used boxes are filled.</small>",
		} {
			if !strings.Contains(section, want) {
				t.Errorf("%s: slots section lacks %q: %s", name, want, section)
			}
		}
		if strings.Contains(section, "over cap") {
			t.Errorf("%s: slots under the cap say over cap: %s", name, section)
		}
		if got, want := strings.Contains(section, blind), name != "static"; got != want {
			t.Errorf("%s: slots section has the nofilter line = %v, want %v", name, got, want)
		}
		last := strings.Index(page, `<div class="label">Landed 24 h</div>`)
		slots, projects := strings.Index(page, open), strings.Index(page, "<h2>Projects</h2>")
		if last < 0 || slots < last || projects < slots {
			t.Errorf("%s: Slots is not between the cards and Projects: %d %d %d", name, last, slots, projects)
		}
		for _, css := range []string{
			".slot{display:inline-block;width:22px;height:14px;border:1px solid var(--teal);border-radius:3px;margin-right:4px}",
			".slot.on{background:var(--teal)}",
		} {
			if !strings.Contains(page, css) {
				t.Errorf("%s page lacks the style %q", name, css)
			}
		}
	}

	in.Slots = &SlotUse{CloudUsed: 4, CloudCap: 3, LocalUsed: 2, LocalCap: 2}
	for name, page := range slotPages(t, in, now) {
		section := pageSection(t, page, open)
		for _, want := range []string{
			`Cloud slots: <span class="warn">4 of 3, over cap</span><br>` + on + on + on + "</p>",
			"Local slots: 2 of 2<br>" + on + on + "</p>",
		} {
			if !strings.Contains(section, want) {
				t.Errorf("%s: slots section lacks %q: %s", name, want, section)
			}
		}
	}

	failed := DashboardInput{LiveError: "daemon: connection refused", Projects: []DashboardProject{{Name: "alpha"}}, Slots: in.Slots}
	for name, page := range slotPages(t, failed, now) {
		section := pageSection(t, page, open)
		if want := `<p class="warn">Not known: the daemon status could not be read.</p>`; !strings.Contains(section, want) {
			t.Errorf("%s: slots section under a live error lacks %q: %s", name, want, section)
		}
		if strings.Contains(section, "Cloud slots") {
			t.Errorf("%s: slots section under a live error draws a meter: %s", name, section)
		}
	}

	in.Slots = nil
	for name, page := range slotPages(t, in, now) {
		if strings.Contains(page, "<h2>Slots</h2>") {
			t.Errorf("%s page without slot data has the Slots section", name)
		}
	}
}

// A project at its cap is not over it, and a project with no cap is never
// over it, however many runs it has.
func TestBuildDashboardOverCapBoundary(t *testing.T) {
	in, now := dashboardFixture()
	in.Projects[0].Cap = 3
	in.Projects[1].Runs = append(in.Projects[1].Runs, source.EngineRun{ID: "r9", Item: "S10", State: runrec.StateImplement, UpdatedAt: now})
	r := BuildDashboard(in, now)
	wantFields(t, dashRow(t, r, "project:alpha"), map[string]any{"running": 3, "cap": 3, "over_cap": false})
	wantFields(t, dashRow(t, r, "project:beta"), map[string]any{"running": 1, "cap": 0, "over_cap": false})
}

func TestBuildDashboardRunsAndNeeds(t *testing.T) {
	in, now := dashboardFixture()
	r := BuildDashboard(in, now)
	var runs []string
	for _, row := range dashRows(r, "dash_run") {
		runs = append(runs, row["run"].(string)+":"+row["section"].(string))
	}
	if want := []string{"r1:running", "r2:running", "r3:running", "r4:needs"}; !reflect.DeepEqual(runs, want) {
		t.Errorf("dash_run rows = %v, want %v", runs, want)
	}
	wantFields(t, dashRow(t, r, "run:r1"), map[string]any{"project": "alpha", "item": "S1", "state": "implement", "doing": "implementer codex gpt-5", "minutes": 4, "updated": "2026-12-04T15:16:00-05:00", "wait": ""})
	wantFields(t, dashRow(t, r, "run:r2"), map[string]any{"doing": "", "minutes": 40})
	wantFields(t, dashRow(t, r, "run:r4"), map[string]any{"state": "paused", "wait": "owner question"})
	var needs []string
	for _, row := range dashRows(r, "dash_need") {
		needs = append(needs, row["key"].(string))
	}
	if want := []string{"need:alpha:decision:#12", "need:alpha:run:S4", "need:beta:held slice:S9"}; !reflect.DeepEqual(needs, want) {
		t.Errorf("dash_need rows = %v, want %v", needs, want)
	}
	wantFields(t, dashRow(t, r, "need:alpha:decision:#12"), map[string]any{"project": "alpha", "type": "decision", "id": "#12", "title": "design.x: Choose X"})
	wantFields(t, dashRow(t, r, "need:alpha:run:S4"), map[string]any{"project": "alpha", "type": "run", "id": "S4", "title": "run r4 paused: owner question"})
	wantFields(t, dashRow(t, r, "need:beta:held slice:S9"), map[string]any{"project": "beta", "type": "held slice", "id": "S9", "title": "Edit launcher"})
}

// A long wait is cut to 140 runes in the run row and the run need row.
func TestBuildDashboardCutsLongWaits(t *testing.T) {
	in, now := dashboardFixture()
	in.Projects[0].Runs[3].Wait = strings.Repeat("w", 200)
	r := BuildDashboard(in, now)
	if wait := dashRow(t, r, "run:r4")["wait"].(string); len([]rune(wait)) != 140 || !strings.HasSuffix(wait, "...") {
		t.Errorf("run wait = %d runes %q", len([]rune(wait)), wait)
	}
	if title := dashRow(t, r, "need:alpha:run:S4")["title"].(string); len([]rune(title)) != 140 || !strings.HasPrefix(title, "run r4 paused: www") {
		t.Errorf("need title = %d runes %q", len([]rune(title)), title)
	}
}

func TestBuildDashboardLandedHours(t *testing.T) {
	in, now := dashboardFixture()
	r := BuildDashboard(in, now)
	var landed []string
	for _, row := range dashRows(r, "dash_landed") {
		landed = append(landed, row["key"].(string))
	}
	if want := []string{"landed:r5", "landed:r8"}; !reflect.DeepEqual(landed, want) {
		t.Errorf("dash_landed rows = %v, want %v", landed, want)
	}
	wantFields(t, dashRow(t, r, "landed:r5"), map[string]any{"project": "alpha", "item": "S5", "run": "r5", "at": "2026-12-04T13:50:00-05:00"})
	hours := dashRows(r, "dash_hour")
	if len(hours) != 2 {
		t.Fatalf("dash_hour rows = %v, want 2", hours)
	}
	wantFields(t, hours[0], map[string]any{"key": "hour:2026-12-04T13:00:00-05:00:alpha", "hour": "2026-12-04T13:00:00-05:00", "project": "alpha", "count": 1})
	wantFields(t, hours[1], map[string]any{"key": "hour:2026-12-04T15:00:00-05:00:beta", "hour": "2026-12-04T15:00:00-05:00", "project": "beta", "count": 1})
}

// Two landings of one project in one hour make one bucket of count 2, and
// buckets sort by hour, then by project name, not by input order.
func TestBuildDashboardHourBucketsCount(t *testing.T) {
	in, now := dashboardFixture()
	in.Projects[1].Runs = append(in.Projects[1].Runs, source.EngineRun{ID: "r9", Item: "S10", State: runrec.StateCommitted, UpdatedAt: now.Add(-5 * time.Minute)},
		source.EngineRun{ID: "r10", Item: "S11", State: runrec.StateCommitted, UpdatedAt: now.Add(-5 * time.Hour)})
	in.Projects = append(in.Projects, DashboardProject{Name: "aardvark", Runs: []source.EngineRun{{ID: "r11", Item: "S1", State: runrec.StateCommitted, UpdatedAt: now.Add(-time.Minute)}}})
	r := BuildDashboard(in, now)
	var got []string
	for _, row := range dashRows(r, "dash_hour") {
		got = append(got, fmt.Sprintf("%s=%v", row["key"], row["count"]))
	}
	want := []string{"hour:2026-12-04T10:00:00-05:00:beta=1", "hour:2026-12-04T13:00:00-05:00:alpha=1", "hour:2026-12-04T15:00:00-05:00:aardvark=1", "hour:2026-12-04T15:00:00-05:00:beta=2"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("dash_hour = %v, want %v", got, want)
	}
}

// weekNow is the clock of the 7-day tests (S1505): Monday 2026-12-07, 07:38.
var weekNow = time.Date(2026, 12, 7, 7, 38, 0, 0, time.FixedZone("EST", -5*3600))

// weekRuns is n runs of one state, updated at a day and time in weekNow's zone.
func weekRuns(state string, month time.Month, day, hour, minute, n int) []source.EngineRun {
	at := time.Date(2026, month, day, hour, minute, 0, 0, weekNow.Location())
	var runs []source.EngineRun
	for i := range n {
		runs = append(runs, source.EngineRun{ID: fmt.Sprintf("w%02d%02d%02d%02d-%d", month, day, hour, minute, i), Item: "S1", State: state, UpdatedAt: at})
	}
	return runs
}

// weekHourRows is the dash_week_hour rows of r, each as "KEY HOUR=COUNT".
func weekHourRows(r Report) []string {
	var got []string
	for _, row := range dashRows(r, "dash_week_hour") {
		got = append(got, fmt.Sprintf("%v %v=%v", row["key"], row["hour"], row["count"]))
	}
	return got
}

func TestBuildDashboardWeekHours(t *testing.T) {
	var runs []source.EngineRun
	runs = append(runs, weekRuns(runrec.StateCommitted, 12, 7, 7, 10, 1)...)
	runs = append(runs, weekRuns(runrec.StateCommitted, 12, 7, 7, 20, 1)...)
	runs = append(runs, weekRuns(runrec.StateCommitted, 12, 3, 23, 5, 1)...)
	runs = append(runs, weekRuns(runrec.StateCommitted, 11, 30, 6, 30, 1)...)
	in := DashboardInput{Projects: []DashboardProject{{Name: "alpha", Runs: runs}}}
	want := []string{
		"week_hour:2026-12-03T23:00:00-05:00 2026-12-03T23:00:00-05:00=1",
		"week_hour:2026-12-07T07:00:00-05:00 2026-12-07T07:00:00-05:00=2",
	}
	if got := weekHourRows(BuildDashboard(in, weekNow)); !reflect.DeepEqual(got, want) {
		t.Errorf("dash_week_hour = %v, want %v", got, want)
	}
	in.LiveError = "daemon: down"
	if got := weekHourRows(BuildDashboard(in, weekNow)); got != nil {
		t.Errorf("dash_week_hour under a live error = %v, want none", got)
	}
}

// The window is the 168 hours that end at the end of the current hour; only a
// committed run that is not after now counts, and an hour sums every project.
func TestBuildDashboardWeekHoursWindow(t *testing.T) {
	var alpha []source.EngineRun
	alpha = append(alpha, weekRuns(runrec.StateCommitted, 11, 30, 7, 59, 1)...)
	alpha = append(alpha, weekRuns(runrec.StateCommitted, 11, 30, 8, 0, 1)...)
	alpha = append(alpha, weekRuns(runrec.StateCommitted, 12, 7, 7, 39, 1)...)
	alpha = append(alpha, weekRuns(runrec.StateStopped, 12, 6, 9, 0, 1)...)
	alpha = append(alpha, weekRuns(runrec.StateCommitted, 12, 6, 10, 0, 1)...)
	beta := weekRuns(runrec.StateCommitted, 12, 6, 10, 59, 2)
	in := DashboardInput{Projects: []DashboardProject{{Name: "alpha", Runs: alpha}, {Name: "beta", Runs: beta}}}
	want := []string{
		"week_hour:2026-11-30T08:00:00-05:00 2026-11-30T08:00:00-05:00=1",
		"week_hour:2026-12-06T10:00:00-05:00 2026-12-06T10:00:00-05:00=3",
	}
	if got := weekHourRows(BuildDashboard(in, weekNow)); !reflect.DeepEqual(got, want) {
		t.Errorf("dash_week_hour = %v, want %v", got, want)
	}
}

// weekPages is the interactive, live and static pages of in at now.
func weekPages(t *testing.T, in DashboardInput, now time.Time) map[string]string {
	t.Helper()
	return map[string]string{
		"interactive": dashboardPage(t, in, now, false),
		"live":        dashboardPage(t, in, now, true),
		"static":      staticPage(t, BuildDashboard(in, now)),
	}
}

// weekSection is the markup of the 7-day section of a page.
func weekSection(t *testing.T, page string) string {
	t.Helper()
	return pageSection(t, page, `<section class="wide" id="week-hours"><h2>Landings by hour, last 7 days</h2>`)
}

// weekDayLabel finds the day labels of the 7-day grid: the date, then the
// weekday in a span the phone rule hides.
var weekDayLabel = regexp.MustCompile(`>(\d\d-\d\d)<tspan class="opt">( (?:Mon|Tue|Wed|Thu|Fri|Sat|Sun))</tspan></text>`)

func weekDays(section string) []string {
	var days []string
	for _, m := range weekDayLabel.FindAllStringSubmatch(section, -1) {
		days = append(days, m[1]+m[2])
	}
	return days
}

func TestDashboardPageWeekGrid(t *testing.T) {
	var runs []source.EngineRun
	runs = append(runs, weekRuns(runrec.StateCommitted, 11, 30, 8, 30, 1)...)
	runs = append(runs, weekRuns(runrec.StateCommitted, 12, 2, 0, 5, 12)...)
	runs = append(runs, weekRuns(runrec.StateCommitted, 12, 3, 23, 5, 1)...)
	runs = append(runs, weekRuns(runrec.StateCommitted, 12, 5, 14, 15, 3)...)
	runs = append(runs, weekRuns(runrec.StateCommitted, 12, 7, 7, 10, 2)...)
	in := DashboardInput{Projects: []DashboardProject{{Name: "alpha", Runs: runs}}}
	for name, page := range weekPages(t, in, weekNow) {
		section := weekSection(t, page)
		for _, want := range []string{
			`<p>19 landings in the last 7 days: 2.7 a day, 0.1 an hour; busiest hour 12-02 00:00 with 12.</p>`,
			`<svg role="img" aria-label="Landings per hour over the last 7 days" viewBox="0 0 720 224">`,
			`<small>Times in EST. A cell is one hour; its number is the landings in it.</small>`,
			`>00</text>`, `>06</text>`, `>12</text>`, `>18</text>`,
		} {
			if !strings.Contains(section, want) {
				t.Errorf("%s page section lacks %q:\n%s", name, want, section)
			}
		}
		days := []string{"11-30 Mon", "12-01 Tue", "12-02 Wed", "12-03 Thu", "12-04 Fri", "12-05 Sat", "12-06 Sun", "12-07 Mon"}
		if got := weekDays(section); !reflect.DeepEqual(got, days) {
			t.Errorf("%s day rows = %v, want %v", name, got, days)
		}
		for _, cell := range []struct {
			level, count int
			when         string
		}{{1, 1, "11-30 08:00"}, {4, 12, "12-02 00:00"}, {1, 1, "12-03 23:00"}, {3, 3, "12-05 14:00"}, {2, 2, "12-07 07:00"}} {
			re := regexp.MustCompile(fmt.Sprintf(`<rect class="h%d" [^>]*><title>%s: %d landed</title></rect><text [^>]*>%d</text>`, cell.level, cell.when, cell.count, cell.count))
			if !re.MatchString(section) {
				t.Errorf("%s page lacks the cell %v:\n%s", name, cell, section)
			}
		}
		if got := strings.Count(section, "<title>"); got != 5 {
			t.Errorf("%s page has %d titled cells, want 5", name, got)
		}
		// The 168 hours of the window less the 5 with a landing (adj 1055).
		if got := strings.Count(section, `class="h0"`); got != 163 {
			t.Errorf("%s page has %d empty cells, want 163", name, got)
		}
		before, after := strings.Index(page, "<h2>Landings by hour</h2>"), strings.Index(page, "<h2>Roles and models</h2>")
		if at := strings.Index(page, "<h2>Landings by hour, last 7 days</h2>"); before < 0 || at < before || at > after {
			t.Errorf("%s page: section at %d, want between %d and %d", name, at, before, after)
		}
		// The nofilter line is for the script's filter; the static page has none.
		nofilter := `<p class="nofilter" hidden>All projects; this section does not filter by project.</p>`
		if got, want := strings.Contains(section, nofilter), name != "static"; got != want {
			t.Errorf("%s page: nofilter line = %v, want %v", name, got, want)
		}
		css := ".h1{fill:#2b9a88}.h2{fill:#3fb8a5}.h3{fill:var(--teal)}.h4{fill:#a8f1e4}.h0{fill:var(--surface2)}"
		if !strings.Contains(page, css) {
			t.Errorf("%s page lacks the style %q", name, css)
		}
	}

	// In the 23:00 hour the 168 hours touch 7 days (adj 1051).
	late := time.Date(2026, 12, 7, 23, 10, 0, 0, weekNow.Location())
	section := weekSection(t, dashboardPage(t, in, late, false))
	days := []string{"12-01 Tue", "12-02 Wed", "12-03 Thu", "12-04 Fri", "12-05 Sat", "12-06 Sun", "12-07 Mon"}
	if got := weekDays(section); !reflect.DeepEqual(got, days) {
		t.Errorf("day rows in the 23:00 hour = %v, want %v", got, days)
	}

	// A tie for the busiest hour goes to the earliest.
	tie := DashboardInput{Projects: []DashboardProject{{Name: "alpha", Runs: append(weekRuns(runrec.StateCommitted, 12, 6, 9, 0, 2), weekRuns(runrec.StateCommitted, 12, 2, 9, 0, 2)...)}}}
	want := "4 landings in the last 7 days: 0.6 a day, 0.0 an hour; busiest hour 12-02 09:00 with 2."
	if section := weekSection(t, dashboardPage(t, tie, weekNow, false)); !strings.Contains(section, want) {
		t.Errorf("tie section lacks %q:\n%s", want, section)
	}
	one := DashboardInput{Projects: []DashboardProject{{Name: "alpha", Runs: weekRuns(runrec.StateCommitted, 12, 7, 7, 10, 1)}}}
	want = "1 landing in the last 7 days: 0.1 a day, 0.0 an hour; busiest hour 12-07 07:00 with 1."
	if section := weekSection(t, dashboardPage(t, one, weekNow, false)); !strings.Contains(section, want) {
		t.Errorf("one-landing section lacks %q:\n%s", want, section)
	}

	for name, page := range weekPages(t, DashboardInput{Projects: []DashboardProject{{Name: "alpha"}}}, weekNow) {
		section := weekSection(t, page)
		if !strings.Contains(section, "<p>No landings in the last 7 days.</p>") || strings.Contains(section, "<svg") {
			t.Errorf("%s page with no landing: %s", name, section)
		}
	}
	in.LiveError = "daemon: down"
	for name, page := range weekPages(t, in, weekNow) {
		section := weekSection(t, page)
		if !strings.Contains(section, `<p class="warn">Not known: the daemon status could not be read.</p>`) || strings.Contains(section, "<svg") || strings.Contains(section, "No landings") {
			t.Errorf("%s page under a live error: %s", name, section)
		}
	}
}

// Where the page has only the offset of now, an hour of the window can carry a
// day before the one that offset gives across a clock change; it is still drawn.
func TestDashboardPageWeekGridClockChange(t *testing.T) {
	// No real zone has these offsets, so time.Parse cannot hand back the host's
	// zone and apply the clock change itself.
	r := Report{Version: 1, Rows: []map[string]any{
		{"kind": "dash_totals", "key": "totals", "now": "2027-03-16T23:10:00-04:07", "zone": "EDT"},
		{"kind": "dash_week_hour", "key": "week_hour:2027-03-09T23:00:00-05:07", "hour": "2027-03-09T23:00:00-05:07", "count": 1},
	}}
	page, err := DashboardPage(r, false)
	if err != nil {
		t.Fatal(err)
	}
	section := weekSection(t, string(page))
	if days := weekDays(section); len(days) != 8 || days[0] != "03-09 Tue" {
		t.Errorf("day rows = %v, want 8 from 03-09 Tue", days)
	}
	if want := "<title>03-09 23:00: 1 landed</title>"; !strings.Contains(section, want) {
		t.Errorf("section lacks %q:\n%s", want, section)
	}
}

func TestBuildDashboardRowsAreFlat(t *testing.T) {
	in, now := dashboardFixture()
	r := BuildDashboard(in, now)
	if len(r.Rows) == 0 {
		t.Fatal("no rows")
	}
	for _, row := range r.Rows {
		if _, ok := row["kind"].(string); !ok {
			t.Errorf("row %v has no string kind", row)
		}
		if _, ok := row["key"].(string); !ok {
			t.Errorf("row %v has no string key", row)
		}
		for field, value := range row {
			switch value.(type) {
			case nil, string, bool, int, int64, float64:
			default:
				t.Errorf("row %v field %s is %T, not a scalar", row["key"], field, value)
			}
		}
	}
}

// dashboardPage renders the page of in at now, failing the test on an error.
func dashboardPage(t *testing.T, in DashboardInput, now time.Time, live bool) string {
	t.Helper()
	b, err := DashboardPage(BuildDashboard(in, now), live)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// withoutLogo is page without the inline ork mark, an svg that is no chart.
func withoutLogo(page string) string {
	return strings.Replace(page, string(brandLogo), "", 1)
}

// pageSection returns the page text from the first marker to the end of the
// section that holds it.
func pageSection(t *testing.T, page, marker string) string {
	t.Helper()
	_, rest, ok := strings.Cut(page, marker)
	if !ok {
		t.Fatalf("page lacks %q", marker)
	}
	section, _, _ := strings.Cut(rest, "</section>")
	return section
}

func TestDashboardPageStaticAndLive(t *testing.T) {
	in, now := dashboardFixture()
	static := dashboardPage(t, in, now, false)
	live := dashboardPage(t, in, now, true)
	if !strings.Contains(static, `<noscript><meta http-equiv="refresh" content="30"></noscript>`) || strings.Contains(static, "EventSource") {
		t.Error("static page: want the 30 s refresh and no EventSource")
	}
	if !strings.Contains(live, `new EventSource("events")`) || strings.Contains(live, "http-equiv=\"refresh\"") {
		t.Error("live page: want the EventSource and no refresh")
	}
	for name, page := range map[string]string{"static": static, "live": live} {
		if !strings.HasPrefix(page, "<!doctype html>") {
			t.Errorf("%s page does not start with <!doctype html>", name)
		}
		for _, banned := range []string{"<script src", "http://", "https://"} {
			if strings.Contains(page, banned) {
				t.Errorf("%s page holds %q", name, banned)
			}
		}
		for _, want := range []string{
			"<title>Relay runs across projects</title>",
			"3 runs in progress across 2 projects; 4 items need you; 2 runs landed in the last 24 hours.",
			`data-filter-project="alpha">alpha</button>`, `data-filter-project="beta">beta</button>`, "<td>unset</td>", "3 over cap",
			"<td>implementer codex gpt-5</td>", "40 stale", "<td>#12</td>", "design.x: Choose X", "run r4 paused: owner question", "Edit launcher",
			"<svg", "<title>alpha: 1 landed, 13:00</title>", "<title>beta: 1 landed, 15:00</title>", "Times in EST.",
		} {
			if !strings.Contains(page, want) {
				t.Errorf("%s page lacks %q", name, want)
			}
		}
		// The markup, not the script, which writes the undrawn line under a filter.
		markup, _, _ := dashboardDataCut(page)
		for _, unwanted := range []string{"4 stale", "idle projects not shown", "Not known", "earlier landing"} {
			if strings.Contains(markup, unwanted) {
				t.Errorf("%s page holds %q", name, unwanted)
			}
		}
	}
}

// A project with nothing running, nothing that needs the owner, no landing
// and no cap is idle: the table leaves it out and says how many it left out.
func TestDashboardPageHidesIdleProjects(t *testing.T) {
	in, now := dashboardFixture()
	in.Projects = append(in.Projects, DashboardProject{Name: "gamma"}, DashboardProject{Name: "delta"})
	page := dashboardPage(t, in, now, false)
	if markup, _, _ := dashboardDataCut(page); strings.Contains(markup, `data-project="gamma"`) || strings.Contains(markup, `data-project="delta"`) {
		t.Error("idle projects are listed")
	}
	if !strings.Contains(page, "2 idle projects not shown") {
		t.Error("page lacks the idle count line")
	}
}

func TestDashboardPageNoLandings(t *testing.T) {
	in, now := dashboardFixture()
	page := dashboardPage(t, in, now.Add(48*time.Hour), false)
	section := pageSection(t, page, "<h2>Landings by hour</h2>")
	if !strings.Contains(section, "No landings in the last 24 hours.") || strings.Contains(section, "<svg") {
		t.Error("page without landings: want the empty line and no chart")
	}
}

// A landing 23 h 50 min ago is in the last 24 hours but in the hour before
// the first bar: the page draws the chart and says it left the landing out,
// rather than saying there were no landings.
func TestDashboardPageEarlyLandingNotDrawn(t *testing.T) {
	in := DashboardInput{Projects: []DashboardProject{{Name: "alpha", Runs: []source.EngineRun{
		{ID: "r1", Item: "S1", State: runrec.StateCommitted, UpdatedAt: dashboardNow.Add(-23*time.Hour - 50*time.Minute)},
	}}}}
	page := dashboardPage(t, in, dashboardNow, false)
	if !strings.Contains(page, "1 earlier landing (before 16:00) not drawn") {
		t.Error("page lacks the undrawn landing line")
	}
	if section := pageSection(t, page, "<h2>Landings by hour</h2>"); strings.Contains(section, "No landings in the last 24 hours.") || strings.Contains(section, "<rect") {
		t.Error("page says no landings or draws the early landing")
	}
}

func TestDashboardPageLiveError(t *testing.T) {
	in := DashboardInput{LiveError: "daemon: connection refused", Projects: []DashboardProject{{Name: "alpha", Cap: 2}, {Name: "beta"}}}
	page := dashboardPage(t, in, dashboardNow, false)
	if !strings.Contains(page, "Live data incomplete: daemon: connection refused") {
		t.Error("page lacks the live error line")
	}
	// Landings come from the same daemon status, so they are not known either
	// (adj 940): no section may show a false zero.
	for _, marker := range []string{">Running now<", ">Needs you<", ">Landed 24 h<", "<h2>Runs in progress</h2>", "<h2>Needs you</h2>", "<h2>Landings by hour</h2>"} {
		if section := pageSection(t, page, marker); !strings.Contains(section, "Not known") {
			t.Errorf("section %s lacks Not known: %s", marker, section)
		}
	}
	if want := `<p id="lede">Not known: runs in progress, items that need you and runs landed in the last 24 hours across 2 projects.</p>`; !strings.Contains(page, want) {
		t.Errorf("page lacks the live error lede %q", want)
	}
	for _, unwanted := range []string{"runs landed in the last 24 hours.</p>\n", "No landings in the last 24 hours.", "<svg", `<div class="number">0</div>`} {
		if strings.Contains(withoutLogo(page), unwanted) {
			t.Errorf("page holds %q under a live error", unwanted)
		}
	}
	projects := pageSection(t, page, "<h2>Projects</h2>")
	for _, want := range []string{
		`<tr data-project="alpha"><td><button type="button" class="proj" data-filter-project="alpha">alpha</button></td><td>Not known</td><td>2</td><td>Not known</td><td>Not known</td></tr>`,
		`<tr data-project="beta"><td><button type="button" class="proj" data-filter-project="beta">beta</button></td><td>Not known</td><td>unset</td><td>Not known</td><td>Not known</td></tr>`,
	} {
		if !strings.Contains(projects, want) {
			t.Errorf("projects section lacks %q", want)
		}
	}
	if strings.Contains(projects, "idle projects not shown") {
		t.Error("a live error hides projects as idle")
	}
}

func TestDashboardPageEscapes(t *testing.T) {
	in, now := dashboardFixture()
	in.Projects[0].Needs[0].Title = "<script>x</script>"
	page := dashboardPage(t, in, now, true)
	if strings.Contains(page, "<script>x</script>") {
		t.Error("need title is not escaped")
	}
	if !strings.Contains(page, "&lt;script&gt;x&lt;/script&gt;") {
		t.Error("page lacks the escaped need title")
	}
}

// dashboardVendorFixture is dashboardFixture with the run records and the
// vendors out of the vendor rows (S1102): alpha's codex gpt-5 implementer
// fails twice and then exits ok, beta's codex gpt-5 reviewer runs out of
// credits between them, beta's claude opus reviewer exits ok, an alpha claude
// role ended 30 hours ago, and grok is out. alpha's run r1 runs codex gpt-5 now.
func dashboardVendorFixture() (DashboardInput, time.Time) {
	in, now := dashboardFixture()
	ago := func(d time.Duration) time.Time { return now.Add(-d) }
	role := func(r, vendor, model, exit string, ended time.Time, tokens int, cost float64) runrec.RoleRecord {
		return runrec.RoleRecord{Role: r, Round: 1, Vendor: vendor, Model: model, Exit: exit, StartedAt: ended.Add(-10 * time.Minute), EndedAt: ended, Tokens: tokens, CostUSD: cost}
	}
	in.Records = []runrec.Record{
		{ID: "a1", Project: "alpha", Roles: []runrec.RoleRecord{
			role("implementer", "codex", "gpt-5", "error", ago(3*time.Hour), 0, 0),
			role("implementer", "codex", "gpt-5", "error", ago(2*time.Hour+50*time.Minute), 0, 0),
			role("implementer", "codex", "gpt-5", "ok", ago(time.Hour), 1000, 0.5),
		}},
		{ID: "b1", Project: "beta", Roles: []runrec.RoleRecord{
			role("reviewer", "codex", "gpt-5", "out_of_credits", ago(2*time.Hour+45*time.Minute), 0, 0),
			role("reviewer", "claude", "opus", "ok", ago(30*time.Minute), 200, 0),
		}},
		{ID: "a0", Project: "alpha", Roles: []runrec.RoleRecord{
			role("implementer", "claude", "opus", "ok", ago(30*time.Hour), 5000, 2),
		}},
	}
	in.VendorsOut = []source.VendorOut{{Vendor: "grok", Reason: "out of credits", Since: ago(20 * time.Minute), Until: now.Add(40 * time.Minute)}}
	return in, now
}

func TestBuildDashboardVendorAvailability(t *testing.T) {
	in, now := dashboardVendorFixture()
	r := BuildDashboard(in, now)
	var vendors []string
	for _, row := range dashRows(r, "dash_vendor") {
		vendors = append(vendors, row["key"].(string))
	}
	if want := []string{"vendor:claude", "vendor:codex", "vendor:grok"}; !reflect.DeepEqual(vendors, want) {
		t.Errorf("dash_vendor rows = %v, want %v", vendors, want)
	}
	wantFields(t, dashRow(t, r, "vendor:grok"), map[string]any{"vendor": "grok", "out": true, "reason": "out of credits", "sentence": in.VendorsOut[0].SentenceAt(now),
		"since": "2026-12-04T15:00:00-05:00", "until": "2026-12-04T16:00:00-05:00", "windows": 0, "last_failure": ""})
	wantFields(t, dashRow(t, r, "vendor:codex"), map[string]any{"vendor": "codex", "out": false, "sentence": "", "since": "", "until": "", "windows": 1, "last_failure": "2026-12-04T17:35:00Z"})
	wantFields(t, dashRow(t, r, "vendor:claude"), map[string]any{"vendor": "claude", "out": false, "windows": 0})
	outages := dashRows(r, "outage")
	if len(outages) != 1 {
		t.Fatalf("outage rows = %v, want 1", outages)
	}
	wantFields(t, outages[0], map[string]any{"vendor": "codex", "exits": 3, "cause": "error", "start": "2026-12-04T17:20:00Z", "end": "2026-12-04T17:35:00Z"})
	if axis := dashRows(r, "outage_axis"); len(axis) != 1 {
		t.Errorf("outage_axis rows = %v, want 1", axis)
	}
}

func TestBuildDashboardUsage(t *testing.T) {
	in, now := dashboardVendorFixture()
	r := BuildDashboard(in, now)
	var usage []string
	for _, row := range dashRows(r, "dash_usage") {
		usage = append(usage, row["key"].(string))
	}
	if want := []string{"usage:claude:opus", "usage:codex:gpt-5"}; !reflect.DeepEqual(usage, want) {
		t.Errorf("dash_usage rows = %v, want %v", usage, want)
	}
	wantFields(t, dashRow(t, r, "usage:codex:gpt-5"), map[string]any{"vendor": "codex", "model": "gpt-5", "running": 1, "attempts": 4, "ok": 1, "failed": 3, "out_of_credits": 1,
		"tokens": 1000, "cost_usd": 0.5, "cost_known": true, "role_minutes": 40, "projects": 2})
	wantFields(t, dashRow(t, r, "usage:claude:opus"), map[string]any{"vendor": "claude", "model": "opus", "running": 0, "attempts": 1, "ok": 1, "failed": 0, "out_of_credits": 0,
		"tokens": 200, "cost_usd": 0.0, "cost_known": false, "role_minutes": 10, "projects": 1})
}

func TestDashboardPageVendorSections(t *testing.T) {
	in, now := dashboardVendorFixture()
	page := dashboardPage(t, in, now, false)
	vendors := pageSection(t, page, "<h2>Vendor availability</h2>")
	for _, want := range []string{
		`<td>grok</td><td><strong class="warn">out</strong>: ` + template.HTMLEscapeString(in.VendorsOut[0].SentenceAt(now)) + "</td><td>none</td>",
		"<td>codex</td><td>available</td><td>12:20-12:35, 3 exits, error</td>",
		"<td>claude</td><td>available</td><td>none</td>",
	} {
		if !strings.Contains(vendors, want) {
			t.Errorf("vendor section lacks %q:\n%s", want, vendors)
		}
	}
	usage := pageSection(t, page, "<h2>Usage by vendor and model, last 24 hours</h2>")
	for _, want := range []string{
		`<td>codex</td><td>gpt-5</td><td class="opt">1</td><td>4 attempts</td><td class="opt">1</td><td>3</td><td>1</td><td class="opt" data-sort="1000">1,000</td><td class="opt">$0.50</td><td class="opt">40 min</td>`,
		`<td>claude</td><td>opus</td><td class="opt">0</td><td>1 attempt</td><td class="opt">1</td><td>0</td><td>0</td><td class="opt" data-sort="200">200</td><td class="opt">not reported</td><td class="opt">10 min</td>`,
		"Counts cover the runs ork keeps (state.runs-retention).",
	} {
		if !strings.Contains(usage, want) {
			t.Errorf("usage section lacks %q:\n%s", want, usage)
		}
	}

	page = dashboardPage(t, DashboardInput{Projects: []DashboardProject{{Name: "alpha"}}}, now, false)
	for _, want := range []string{"No vendor is out and no failures in the last 24 hours.", "No role ran in the last 24 hours."} {
		if !strings.Contains(page, want) {
			t.Errorf("page without records lacks %q", want)
		}
	}
}

// With the daemon status unknown the out-now and running cells say Not known,
// and the record-based windows and counts still show.
func TestDashboardPageVendorSectionsLiveError(t *testing.T) {
	in, now := dashboardVendorFixture()
	in = DashboardInput{LiveError: "daemon: connection refused", Projects: []DashboardProject{{Name: "alpha"}}, Records: in.Records}
	page := dashboardPage(t, in, now, false)
	vendors := pageSection(t, page, "<h2>Vendor availability</h2>")
	if want := "<td>codex</td><td>Not known</td><td>12:20-12:35, 3 exits, error</td>"; !strings.Contains(vendors, want) {
		t.Errorf("vendor section lacks %q:\n%s", want, vendors)
	}
	usage := pageSection(t, page, "<h2>Usage by vendor and model, last 24 hours</h2>")
	if want := `<td>codex</td><td>gpt-5</td><td class="opt">Not known</td><td>4 attempts</td>`; !strings.Contains(usage, want) {
		t.Errorf("usage section lacks %q:\n%s", want, usage)
	}
	empty := dashboardPage(t, DashboardInput{LiveError: "daemon: connection refused"}, now, false)
	if want := "Not known whether a vendor is out: the daemon status could not be read. No failures in the last 24 hours."; !strings.Contains(empty, want) {
		t.Errorf("empty page under a live error lacks %q", want)
	}
	if strings.Contains(empty, "No vendor is out") {
		t.Error("empty page under a live error says no vendor is out")
	}
}

// TestDashboardPageOutageStrip checks the vendor failure strip (S1502): the
// interactive, live and static pages draw it in Vendor availability above the
// table when there is a failure window, with its hatch defined once, and draw
// none when there is no window.
func TestDashboardPageOutageStrip(t *testing.T) {
	in, now := dashboardVendorFixture()
	// grok runs out of credits 40 minutes ago: a window of its own, hatched.
	in.Records = append(in.Records, runrec.Record{ID: "g1", Project: "beta", Roles: []runrec.RoleRecord{
		{Role: "reviewer", Round: 1, Vendor: "grok", Model: "grok-4", Exit: "out_of_credits", StartedAt: now.Add(-45 * time.Minute), EndedAt: now.Add(-40 * time.Minute)},
	}})
	const marker = `<svg role="img" aria-label="Vendor failure windows, last 24 hours"`
	for name, page := range map[string]string{
		"interactive": dashboardPage(t, in, now, false),
		"live":        dashboardPage(t, in, now, true),
		"static":      staticPage(t, BuildDashboard(in, now)),
	} {
		vendors := pageSection(t, page, "<h2>Vendor availability</h2>")
		strip := strings.Index(vendors, marker)
		if strip < 0 {
			t.Errorf("%s page: vendor section lacks the strip", name)
			continue
		}
		if table := strings.Index(vendors, "<table"); table < strip {
			t.Errorf("%s page: the strip is below the vendor table", name)
		}
		for _, want := range []string{
			`<rect class="out credits" `,
			`<rect class="out" `,
			"<title>grok: out_of_credits, 1 exit, 14:40-14:40</title>",
			"<title>codex: error, 3 exits, 12:20-12:35</title>",
			"Gold bars are failure windows; hatched bars are out of credits.",
		} {
			if !strings.Contains(vendors, want) {
				t.Errorf("%s page: vendor section lacks %q:\n%s", name, want, vendors)
			}
		}
		if n := strings.Count(page, `id="credits-hatch"`); n != 1 {
			t.Errorf("%s page defines the credits hatch %d times, want 1", name, n)
		}
		for _, want := range []string{".out{fill:var(--gold)}", ".out.credits{fill:url(#credits-hatch)}"} {
			if !strings.Contains(page, want) {
				t.Errorf("%s page lacks the strip CSS %q", name, want)
			}
		}
	}

	none := DashboardInput{Projects: []DashboardProject{{Name: "alpha"}}}
	for name, page := range map[string]string{
		"interactive": dashboardPage(t, none, now, false),
		"static":      staticPage(t, BuildDashboard(none, now)),
	} {
		if strings.Contains(page, marker) || strings.Contains(page, `id="credits-hatch"`) || strings.Contains(page, "Gold bars are failure windows") {
			t.Errorf("%s page without a window draws the strip", name)
		}
	}
}

// dashboardHistoryFixture is dashboardFixture with the run records of the
// history rows (S1207): alpha's r5 lands after a failed codex attempt, a claude
// fix round, a review and a gate; alpha's r6 landed 30 hours ago; beta's r8
// landed with no roles; and beta's r9 runs an implementer now, after a review
// 10 days ago and next to one role with no name.
func dashboardHistoryFixture() (DashboardInput, time.Time) {
	in, now := dashboardFixture()
	ago := func(d time.Duration) time.Time { return now.Add(-d) }
	role := func(r string, round int, vendor, model, exit string, start, end time.Time, tokens int, cost float64) runrec.RoleRecord {
		return runrec.RoleRecord{Role: r, Round: round, Vendor: vendor, Model: model, Exit: exit, StartedAt: start, EndedAt: end, Tokens: tokens, CostUSD: cost}
	}
	in.Records = []runrec.Record{
		{ID: "r5", Project: "alpha", Item: "S5", State: runrec.StateCommitted, CreatedAt: ago(3 * time.Hour), UpdatedAt: ago(90 * time.Minute), Roles: []runrec.RoleRecord{
			role("implementer", 1, "codex", "gpt-5", "error", ago(3*time.Hour), ago(2*time.Hour+40*time.Minute), 100, 0),
			role("implementer", 1, "claude", "opus", "ok", ago(2*time.Hour+40*time.Minute), ago(2*time.Hour), 1000, 0.5),
			role("reviewer", 1, "codex", "gpt-5", "ok", ago(2*time.Hour), ago(time.Hour+50*time.Minute), 300, 0),
			role("implementer", 2, "claude", "opus", "ok", ago(time.Hour+50*time.Minute), ago(time.Hour+40*time.Minute), 200, 0.1),
			role("gate", 1, "grok", "grok-4", "ok", ago(time.Hour+40*time.Minute), ago(time.Hour+35*time.Minute), 0, 0),
		}},
		{ID: "r6", Project: "alpha", Item: "S6", State: runrec.StateCommitted, CreatedAt: ago(31 * time.Hour), UpdatedAt: ago(30 * time.Hour), Roles: []runrec.RoleRecord{
			role("implementer", 1, "codex", "gpt-5", "ok", ago(31*time.Hour), ago(30*time.Hour+30*time.Minute), 50, 0),
		}},
		{ID: "r8", Project: "beta", Item: "S8", State: runrec.StateCommitted, UpdatedAt: ago(20 * time.Minute)},
		{ID: "r9", Project: "beta", Item: "S10", State: runrec.StateImplement, CreatedAt: ago(10 * 24 * time.Hour), Roles: []runrec.RoleRecord{
			role("reviewer", 1, "claude", "opus", "ok", ago(10*24*time.Hour), ago(10*24*time.Hour-5*time.Minute), 0, 0),
			role("implementer", 1, "codex", "gpt-5", "", ago(4*time.Minute), time.Time{}, 0, 0),
			role("", 1, "codex", "gpt-5", "ok", ago(3*time.Minute), ago(2*time.Minute), 7, 0),
		}},
	}
	return in, now
}

// dashKeys returns the keys of the rows of r of one kind, in order.
func dashKeys(r Report, kind string) []string {
	var keys []string
	for _, row := range dashRows(r, kind) {
		keys = append(keys, row["key"].(string))
	}
	return keys
}

// dashHistoryKinds are the row kinds of the history rows (S1207).
var dashHistoryKinds = []string{"dash_step", "dash_record", "dash_day", "dash_landed_day", "dash_model"}

func TestBuildDashboardStepRows(t *testing.T) {
	in, now := dashboardHistoryFixture()
	r := BuildDashboard(in, now)
	want := []string{"step:r5:0", "step:r5:1", "step:r5:2", "step:r5:3", "step:r5:4", "step:r6:0", "step:r9:0", "step:r9:1"}
	if got := dashKeys(r, "dash_step"); !reflect.DeepEqual(got, want) {
		t.Errorf("dash_step rows = %v, want %v", got, want)
	}
	wantFields(t, dashRow(t, r, "step:r5:1"), map[string]any{"project": "alpha", "item": "S5", "run": "r5", "i": 1, "role": "implementer", "round": 1, "vendor": "claude", "model": "opus",
		"effort": "", "step": "", "started": "2026-12-04T12:40:00-05:00", "ended": "2026-12-04T13:20:00-05:00", "exit": "ok", "tokens": 1000, "cost_usd": 0.5, "seconds": 2400, "landed": false})
	wantFields(t, dashRow(t, r, "step:r5:3"), map[string]any{"role": "implementer", "round": 2, "landed": true})
	wantFields(t, dashRow(t, r, "step:r9:1"), map[string]any{"role": "implementer", "started": "2026-12-04T15:16:00-05:00", "ended": "", "exit": "", "seconds": 0, "landed": false})
	wantFields(t, dashRow(t, r, "step:r6:0"), map[string]any{"landed": true})
	wantFields(t, dashRow(t, r, "step:r5:0"), map[string]any{"exit": "error", "landed": false})

	// A failed implementer step after the last OK one is not the landed step,
	// and a run that is not committed has none.
	ok := runrec.RoleRecord{Role: "implementer", Round: 1, Vendor: "codex", Exit: "ok", StartedAt: now.Add(-time.Hour), EndedAt: now.Add(-50 * time.Minute)}
	failed := runrec.RoleRecord{Role: "implementer", Round: 2, Vendor: "codex", Exit: "error", StartedAt: now.Add(-40 * time.Minute), EndedAt: now.Add(-30 * time.Minute)}
	in.Records = []runrec.Record{{ID: "r10", Project: "alpha", State: runrec.StateCommitted, Roles: []runrec.RoleRecord{ok, failed}},
		{ID: "r11", Project: "alpha", State: runrec.StateStopped, Roles: []runrec.RoleRecord{ok}}}
	r = BuildDashboard(in, now)
	wantFields(t, dashRow(t, r, "step:r10:0"), map[string]any{"landed": true})
	wantFields(t, dashRow(t, r, "step:r10:1"), map[string]any{"landed": false})
	wantFields(t, dashRow(t, r, "step:r11:0"), map[string]any{"landed": false})
}

func TestBuildDashboardRecordRows(t *testing.T) {
	in, now := dashboardHistoryFixture()
	// A record with no project or no run id is skipped.
	in.Records = append(in.Records, runrec.Record{ID: "r20", State: runrec.StateCommitted, Roles: []runrec.RoleRecord{{Role: "implementer", Exit: "ok", EndedAt: now}}},
		runrec.Record{Project: "alpha", State: runrec.StateCommitted, Roles: []runrec.RoleRecord{{Role: "implementer", Exit: "ok", EndedAt: now}}})
	r := BuildDashboard(in, now)
	if got, want := dashKeys(r, "dash_record"), []string{"record:r5", "record:r6", "record:r8", "record:r9"}; !reflect.DeepEqual(got, want) {
		t.Errorf("dash_record rows = %v, want %v", got, want)
	}
	if got := dashKeys(r, "dash_step"); len(got) != 8 {
		t.Errorf("dash_step rows = %v, want the 8 of the fixture", got)
	}
	wantFields(t, dashRow(t, r, "record:r5"), map[string]any{"project": "alpha", "item": "S5", "run": "r5", "state": "committed", "landed": true,
		"created": "2026-12-04T12:20:00-05:00", "updated": "2026-12-04T13:50:00-05:00", "steps": 5, "fix_rounds": 1, "gate_runs": 1, "tokens": 1600, "cost_usd": 0.6})
	wantFields(t, dashRow(t, r, "record:r9"), map[string]any{"project": "beta", "state": "implement", "landed": false, "steps": 2, "fix_rounds": 0, "gate_runs": 0, "updated": "", "tokens": 0})
	wantFields(t, dashRow(t, r, "record:r8"), map[string]any{"landed": true, "steps": 0, "fix_rounds": 0, "created": "", "updated": "2026-12-04T15:00:00-05:00", "tokens": 0, "cost_usd": 0.0})
	wantFields(t, dashRow(t, r, "record:r6"), map[string]any{"steps": 1, "fix_rounds": 0, "tokens": 50})
}

// A dash_record row is live unless its run is committed, stopped or paused:
// only a live run may have a role still running (S1291).
func TestBuildDashboardRecordLive(t *testing.T) {
	in, now := dashboardHistoryFixture()
	unended := []runrec.RoleRecord{{Role: "implementer", Round: 1, Vendor: "codex", StartedAt: now.Add(-time.Hour)}}
	states := []string{runrec.StateCommitted, runrec.StateStopped, runrec.StatePaused, runrec.StateImplement, runrec.StateQueued}
	in.Records = nil
	for i, state := range states {
		in.Records = append(in.Records, runrec.Record{ID: fmt.Sprintf("q%d", i+1), Project: "alpha", State: state, Roles: unended})
	}
	r := BuildDashboard(in, now)
	for i, live := range []bool{false, false, false, true, true} {
		wantFields(t, dashRow(t, r, fmt.Sprintf("record:q%d", i+1)), map[string]any{"state": states[i], "live": live})
	}
}

func TestBuildDashboardDayRows(t *testing.T) {
	in, now := dashboardHistoryFixture()
	// A stopped run is no landing. gamma's r13 ends and lands at 20:00 EST on
	// 2026-12-03, which is 2026-12-04 in UTC: it counts on 2026-12-03.
	late := now.Add(-19*time.Hour - 20*time.Minute)
	in.Records = append(in.Records, runrec.Record{ID: "r12", Project: "beta", State: runrec.StateStopped, UpdatedAt: now.Add(-time.Minute)},
		runrec.Record{ID: "r13", Project: "gamma", State: runrec.StateCommitted, UpdatedAt: late, Roles: []runrec.RoleRecord{
			{Role: "implementer", Round: 1, Vendor: "local", Exit: "ok", StartedAt: late.Add(-time.Minute), EndedAt: late}}})
	r := BuildDashboard(in, now)
	want := []string{"day:2026-11-24:beta:claude", "day:2026-12-03:alpha:codex", "day:2026-12-03:gamma:local", "day:2026-12-04:alpha:claude", "day:2026-12-04:alpha:codex", "day:2026-12-04:alpha:grok"}
	if got := dashKeys(r, "dash_day"); !reflect.DeepEqual(got, want) {
		t.Errorf("dash_day rows = %v, want %v", got, want)
	}
	wantFields(t, dashRow(t, r, "day:2026-12-04:alpha:claude"), map[string]any{"day": "2026-12-04", "project": "alpha", "vendor": "claude", "steps": 2, "failed": 0, "tokens": 1200, "cost_usd": 0.6})
	wantFields(t, dashRow(t, r, "day:2026-12-04:alpha:codex"), map[string]any{"steps": 2, "failed": 1, "tokens": 400, "cost_usd": 0.0})
	wantFields(t, dashRow(t, r, "day:2026-12-03:alpha:codex"), map[string]any{"steps": 1, "failed": 0, "tokens": 50})
	wantFields(t, dashRow(t, r, "day:2026-11-24:beta:claude"), map[string]any{"steps": 1})
	want = []string{"landed_day:2026-12-03:alpha", "landed_day:2026-12-03:gamma", "landed_day:2026-12-04:alpha", "landed_day:2026-12-04:beta"}
	if got := dashKeys(r, "dash_landed_day"); !reflect.DeepEqual(got, want) {
		t.Errorf("dash_landed_day rows = %v, want %v", got, want)
	}
	wantFields(t, dashRow(t, r, "landed_day:2026-12-04:alpha"), map[string]any{"day": "2026-12-04", "project": "alpha", "landed": 1})
	wantFields(t, dashRow(t, r, "landed_day:2026-12-03:alpha"), map[string]any{"landed": 1})
	wantFields(t, dashRow(t, r, "landed_day:2026-12-04:beta"), map[string]any{"project": "beta", "landed": 1})
}

func TestBuildDashboardModelRows(t *testing.T) {
	in, now := dashboardHistoryFixture()
	r := BuildDashboard(in, now)
	alpha := []string{"alpha:gate:grok:grok-4", "alpha:implementer:claude:opus", "alpha:implementer:codex:gpt-5", "alpha:reviewer:codex:gpt-5"}
	var want []string
	for _, window := range []string{"24h", "7d", "all"} {
		for _, k := range alpha {
			want = append(want, "model:"+window+":"+k)
		}
	}
	want = append(want, "model:all:beta:reviewer:claude:opus")
	if got := dashKeys(r, "dash_model"); !reflect.DeepEqual(got, want) {
		t.Errorf("dash_model rows = %v, want %v", got, want)
	}
	wantFields(t, dashRow(t, r, "model:24h:alpha:implementer:claude:opus"), map[string]any{"window": "24h", "project": "alpha", "role": "implementer", "vendor": "claude", "model": "opus",
		"steps": 2, "ok": 2, "tokens": 1200, "cost_usd": 0.6, "cost_known": true, "seconds": 3000, "landed": 1})
	wantFields(t, dashRow(t, r, "model:24h:alpha:implementer:codex:gpt-5"), map[string]any{"steps": 1, "ok": 0, "tokens": 100, "landed": 0})
	wantFields(t, dashRow(t, r, "model:24h:alpha:reviewer:codex:gpt-5"), map[string]any{"steps": 1, "ok": 1, "cost_known": false, "landed": 0})
	for _, window := range []string{"7d", "all"} {
		wantFields(t, dashRow(t, r, "model:"+window+":alpha:implementer:codex:gpt-5"), map[string]any{"window": window, "steps": 2, "ok": 1, "tokens": 150, "landed": 1})
	}
	wantFields(t, dashRow(t, r, "model:all:beta:reviewer:claude:opus"), map[string]any{"steps": 1, "ok": 1, "seconds": 300, "landed": 0})
}

func TestBuildDashboardHistoryRowsAreFlat(t *testing.T) {
	in, now := dashboardHistoryFixture()
	r := BuildDashboard(in, now)
	for _, kind := range dashHistoryKinds {
		rows := dashRows(r, kind)
		if len(rows) == 0 {
			t.Errorf("no %s rows", kind)
		}
		for _, row := range rows {
			if _, ok := row["key"].(string); !ok {
				t.Errorf("row %v has no string key", row)
			}
			for field, value := range row {
				switch value.(type) {
				case string, bool, int, float64:
				default:
					t.Errorf("row %v field %s is %T, not a string, number or boolean", row["key"], field, value)
				}
			}
		}
	}
}

// An input with no records adds no history row, and the S1100 and S1102 rows
// keep their keys and order.
func TestBuildDashboardNoRecords(t *testing.T) {
	in, now := dashboardFixture()
	r := BuildDashboard(in, now)
	for _, kind := range dashHistoryKinds {
		if rows := dashRows(r, kind); len(rows) != 0 {
			t.Errorf("%s rows = %v, want none", kind, rows)
		}
	}
	var keys []string
	for _, row := range r.Rows {
		keys = append(keys, row["key"].(string))
	}
	want := []string{"totals", "project:alpha", "project:beta", "run:r1", "run:r2", "run:r3", "run:r4", "need:alpha:decision:#12", "need:alpha:run:S4", "need:beta:held slice:S9",
		"landed:r5", "landed:r8", "hour:2026-12-04T13:00:00-05:00:alpha", "hour:2026-12-04T15:00:00-05:00:beta",
		"week_hour:2026-12-03T09:00:00-05:00", "week_hour:2026-12-04T13:00:00-05:00", "week_hour:2026-12-04T15:00:00-05:00", "outage_axis", "vendor:codex", "usage:codex:gpt-5"}
	if !reflect.DeepEqual(keys, want) {
		t.Errorf("rows = %v, want %v", keys, want)
	}
}

// The history rows come after the S1100 and S1102 rows.
func TestBuildDashboardHistoryRowsLast(t *testing.T) {
	in, now := dashboardHistoryFixture()
	r := BuildDashboard(in, now)
	first := slices.IndexFunc(r.Rows, func(row map[string]any) bool { return slices.Contains(dashHistoryKinds, row["kind"].(string)) })
	if first < 0 {
		t.Fatal("no history rows")
	}
	for _, row := range r.Rows[first:] {
		if !slices.Contains(dashHistoryKinds, row["kind"].(string)) {
			t.Errorf("row %v of kind %v follows the history rows", row["key"], row["kind"])
		}
	}
}

// dashboardDataOpen opens the page's data script (S1208).
const dashboardDataOpen = `<script id="dashboard-data" type="application/json">`

// dashboardDataCut splits page into its markup before the data script and the
// data script's content; ok is false when the page has no data script.
func dashboardDataCut(page string) (markup, data string, ok bool) {
	markup, rest, ok := strings.Cut(page, dashboardDataOpen)
	if !ok {
		return page, "", false
	}
	data, _, _ = strings.Cut(rest, "</script>")
	return markup, data, true
}

// dashboardColor matches a hex color of 3 to 8 digits.
var dashboardColor = regexp.MustCompile(`#[0-9a-fA-F]{3,8}\b`)

// brandColors are the squalor core and series colors of adj 945.
var brandColors = []string{"#0f1419", "#ffffff", "#b4c0c8", "#6ee7d2", "#f6c177", "#18242d", "#223542", "#000000",
	"#3fb8a5", "#c99a52", "#a8f1e4", "#fbdcae", "#2b9a88", "#e0a95c"}

// brandSVG matches the inline ork mark of a page, from its opening tag to the
// first closing tag.
var brandSVG = regexp.MustCompile(`(?s)<svg class="brand-logo".*?</svg>`)

// checkBrandLogo checks that brandLogo is the mark of assets/logo.svg: the
// whole file without its XML line and xmlns URL, plus the two attributes the
// pages add.
func checkBrandLogo(t *testing.T) {
	t.Helper()
	file, err := os.ReadFile(filepath.Join("..", "..", "assets", "logo.svg"))
	if err != nil {
		t.Fatal(err)
	}
	_, svg, ok := strings.Cut(string(file), "?>")
	if !ok {
		t.Fatal("logo.svg has no XML line")
	}
	svg = strings.Replace(strings.TrimSpace(svg), ` xmlns="http://www.w3.org/2000/svg"`, "", 1)
	want := strings.Replace(svg, "<svg", `<svg class="brand-logo" focusable="false"`, 1)
	if got := string(brandLogo); got != want {
		t.Errorf("brandLogo is not the inline form of assets/logo.svg:\n%s", got)
	}
	for _, keep := range []string{`role="img"`, `aria-label="ork"`} {
		if !strings.Contains(string(brandLogo), keep) {
			t.Errorf("brandLogo lacks %s", keep)
		}
	}
}

// checkBrandCSS checks that page sizes the mark 28 px high, in a rule after
// any general svg rule, which would otherwise stretch it to full width.
func checkBrandCSS(t *testing.T, name, page string) {
	t.Helper()
	rule := ".brand{display:flex;align-items:center;gap:10px}.brand-logo{width:auto;height:28px;display:inline-block;flex:none}"
	at := strings.Index(page, rule)
	if at < 0 {
		t.Errorf("%s page lacks the brand CSS %q", name, rule)
		return
	}
	if general := strings.Index(page, "\nsvg{"); general > at {
		t.Errorf("%s page puts the brand CSS before the general svg rule", name)
	}
}

// The interactive and the static dashboard page show the ork mark once, inline,
// before the label (adj 1035).
func TestDashboardPageLogo(t *testing.T) {
	checkBrandLogo(t)
	in, now := dashboardHistoryFixture()
	for name, page := range map[string]string{
		"static":    dashboardPage(t, in, now, false),
		"live":      dashboardPage(t, in, now, true),
		"published": staticPage(t, BuildDashboard(in, now)),
	} {
		if n := strings.Count(page, string(brandLogo)); brandLogo == "" || n != 1 {
			t.Errorf("%s page holds the logo %d times, want 1", name, n)
			continue
		}
		if want := `<div class="label brand">` + string(brandLogo) + `<span>SQUALOR / Relay runs</span></div>`; !strings.Contains(page, want) {
			t.Errorf("%s page does not hold the logo in the header label before its text", name)
		}
		checkBrandCSS(t, name, page)
	}
}

func TestDashboardPageBrandPalette(t *testing.T) {
	in, now := dashboardHistoryFixture()
	for _, live := range []bool{false, true} {
		page := dashboardPage(t, in, now, live)
		_, data, _ := dashboardDataCut(page)
		// The mark has its own slice colors (adj 1035), so cut it out first.
		logo := brandSVG.FindString(page)
		if logo == "" || logo != string(brandLogo) {
			t.Errorf("live=%v page logo is not brandLogo: %q", live, logo)
		}
		rest := strings.Replace(strings.Replace(page, data, "", 1), logo, "", 1)
		for _, color := range dashboardColor.FindAllString(rest, -1) {
			if !slices.Contains(brandColors, strings.ToLower(color)) {
				t.Errorf("live=%v page uses %s, which is not a squalor core or series color", live, color)
			}
		}
		for _, want := range []string{`font-family:"Avenir Next", "Segoe UI", "Helvetica Neue", sans-serif`, `letter-spacing:.14em`, `>SQUALOR / Relay runs<`} {
			if !strings.Contains(page, want) {
				t.Errorf("live=%v page lacks %q", live, want)
			}
		}
		for _, banned := range []string{"#8ab4f8", "#c58af9", "#f28b82", "#81c995", "#fdd663", "#ff8bcb", "#a7b0b8", "#f5b14c", "system-ui"} {
			if strings.Contains(page, banned) {
				t.Errorf("live=%v page holds %q", live, banned)
			}
		}
	}
}

// dashboardRGB is the red, green and blue of a #rrggbb color, from 0 to 1.
func dashboardRGB(t *testing.T, color string) [3]float64 {
	t.Helper()
	var rgb [3]int
	if n, err := fmt.Sscanf(color, "#%02x%02x%02x", &rgb[0], &rgb[1], &rgb[2]); n != 3 || err != nil || len(color) != 7 {
		t.Fatalf("color %q is not #rrggbb: %v", color, err)
	}
	return [3]float64{float64(rgb[0]) / 255, float64(rgb[1]) / 255, float64(rgb[2]) / 255}
}

// dashboardLuminance is the WCAG relative luminance of a color.
func dashboardLuminance(t *testing.T, color string) float64 {
	t.Helper()
	var lin [3]float64
	for i, c := range dashboardRGB(t, color) {
		if c <= 0.03928 {
			lin[i] = c / 12.92
		} else {
			lin[i] = math.Pow((c+0.055)/1.055, 2.4)
		}
	}
	return 0.2126*lin[0] + 0.7152*lin[1] + 0.0722*lin[2]
}

// dashboardHue is the HSL hue of a color, in degrees.
func dashboardHue(t *testing.T, color string) float64 {
	t.Helper()
	c := dashboardRGB(t, color)
	r, g, b := c[0], c[1], c[2]
	hi, lo := max(r, g, b), min(r, g, b)
	var h float64
	switch {
	case hi == lo:
		return 0
	case hi == r:
		h = math.Mod((g-b)/(hi-lo), 6)
	case hi == g:
		h = (b-r)/(hi-lo) + 2
	default:
		h = (r-g)/(hi-lo) + 4
	}
	return math.Mod(h*60+360, 360)
}

func TestDashboardSeriesContrast(t *testing.T) {
	if len(dashboardSeries) != dashboardPalette || dashboardPalette != 8 {
		t.Fatalf("%d series colors, palette %d, want 8", len(dashboardSeries), dashboardPalette)
	}
	surface := dashboardLuminance(t, "#18242d")
	teal, gold := dashboardHue(t, "#6ee7d2"), dashboardHue(t, "#f6c177")
	for _, color := range dashboardSeries {
		l := dashboardLuminance(t, color)
		if ratio := (max(l, surface) + 0.05) / (min(l, surface) + 0.05); ratio < 3 {
			t.Errorf("series %s has contrast %.2f against the surface, want at least 3", color, ratio)
		}
		h := dashboardHue(t, color)
		near := func(a, b float64) bool { d := math.Abs(a - b); return min(d, 360-d) <= 12 }
		if !near(h, teal) && !near(h, gold) {
			t.Errorf("series %s has hue %.1f, not within 12 degrees of teal %.1f or gold %.1f", color, h, teal, gold)
		}
	}
	page := dashboardPage(t, DashboardInput{Projects: []DashboardProject{{Name: "alpha"}}}, dashboardNow, false)
	for i, color := range dashboardSeries {
		if want := fmt.Sprintf("--p%d:%s;", i, color); !strings.Contains(page, want) {
			t.Errorf("page lacks %q", want)
		}
	}
}

func TestDashboardPageEmbedsData(t *testing.T) {
	in, now := dashboardHistoryFixture()
	in.Projects[0].Needs[0].Title = "</script><img src=x>"
	r := BuildDashboard(in, now)
	for _, live := range []bool{false, true} {
		b, err := DashboardPage(r, live)
		if err != nil {
			t.Fatal(err)
		}
		page := string(b)
		markup, data, ok := dashboardDataCut(page)
		if !ok {
			t.Fatalf("live=%v page lacks %s", live, dashboardDataOpen)
		}
		var got Report
		if err := json.Unmarshal([]byte(data), &got); err != nil {
			t.Fatalf("live=%v data script: %v", live, err)
		}
		if len(got.Rows) != len(r.Rows) {
			t.Errorf("live=%v data script holds %d rows, want %d", live, len(got.Rows), len(r.Rows))
		}
		keys := map[string]bool{}
		for _, row := range got.Rows {
			keys[fmt.Sprint(row["key"])] = true
		}
		steps := dashKeys(r, "dash_step")
		if len(steps) == 0 {
			t.Fatal("fixture has no dash_step rows")
		}
		for _, key := range steps {
			if !keys[key] {
				t.Errorf("live=%v data script lacks row %s", live, key)
			}
		}
		if title := dashRow(t, got, "need:alpha:decision:#12")["title"]; title != "</script><img src=x>" {
			t.Errorf("live=%v data need title = %q", live, title)
		}
		if strings.Contains(page, "<img src=x>") {
			t.Errorf("live=%v page holds the need title unescaped", live)
		}
		for _, banned := range []string{"<script src", "<link", "http://", "https://"} {
			if strings.Contains(markup, banned) {
				t.Errorf("live=%v page holds %q", live, banned)
			}
			if _, after, _ := strings.Cut(page, dashboardDataOpen+data); strings.Contains(after, banned) {
				t.Errorf("live=%v page after the data holds %q", live, banned)
			}
		}
		if !strings.Contains(page, "window.orkDashboard = ") {
			t.Errorf("live=%v page lacks the dashboard script", live)
		}
	}
}

// dashTaggedRows counts the rows of the tbody of section by their data-project.
func dashTaggedRows(t *testing.T, section string) (rows int, tagged map[string]int) {
	t.Helper()
	_, body, ok := strings.Cut(section, "<tbody>")
	if !ok {
		t.Fatalf("section has no tbody: %s", section)
	}
	tagged = map[string]int{}
	for _, m := range regexp.MustCompile(`<tr data-project="([^"]*)">`).FindAllStringSubmatch(body, -1) {
		tagged[m[1]]++
	}
	return strings.Count(body, "<tr"), tagged
}

func TestDashboardPageProjectFilter(t *testing.T) {
	in, now := dashboardHistoryFixture()
	page, _, _ := dashboardDataCut(dashboardPage(t, in, now, false))
	for marker, want := range map[string]map[string]int{
		"<h2>Projects</h2>":         {"alpha": 1, "beta": 1},
		"<h2>Runs in progress</h2>": {"alpha": 3},
		"<h2>Needs you</h2>":        {"alpha": 2, "beta": 1},
	} {
		rows, tagged := dashTaggedRows(t, pageSection(t, page, marker))
		if rows != want["alpha"]+want["beta"] || !reflect.DeepEqual(tagged, want) {
			t.Errorf("%s: %d rows, tagged %v, want %v", marker, rows, tagged, want)
		}
	}
	projects := pageSection(t, page, "<h2>Projects</h2>")
	for _, name := range []string{"alpha", "beta"} {
		if !regexp.MustCompile(`<td><button type="button"[^>]* data-filter-project="` + name + `"[^>]*>` + name + `</button></td>`).MatchString(projects) {
			t.Errorf("projects table lacks the %s filter button:\n%s", name, projects)
		}
	}
	landings := pageSection(t, page, "<h2>Landings by hour</h2>")
	parts := regexp.MustCompile(`<rect class="p\d" data-project="([^"]*)"`).FindAllStringSubmatch(landings, -1)
	if n := strings.Count(landings, "<rect"); n != 2 || len(parts) != n || parts[0][1] != "alpha" || parts[1][1] != "beta" {
		t.Errorf("landings: %d rects, tagged %v, want alpha then beta", n, parts)
	}
	_, filter, ok := strings.Cut(page, `id="filter"`)
	filter, _, _ = strings.Cut(filter, "</div>")
	if !ok || !strings.Contains(filter, ">All projects<") || !strings.Contains(filter, ">Show all projects</button>") {
		t.Errorf("page lacks the filter bar: %q", filter)
	}
	if lede, _, _ := strings.Cut(page, `id="filter"`); !strings.Contains(lede, `<p id="lede">`) {
		t.Error("the filter bar does not follow the lede")
	}
	for _, marker := range []string{"<h2>Vendor availability</h2>", "<h2>Usage by vendor and model, last 24 hours</h2>"} {
		if section := pageSection(t, page, marker); !strings.Contains(section, `<p class="nofilter" hidden>All projects; this section does not filter by project.</p>`) {
			t.Errorf("section %s lacks the hidden not-filtered line", marker)
		}
	}
}

// Under a filter, a section whose rows the filter hides all of says so, and the
// line of landings not drawn counts the filtered project's (review fix, S1208):
// the page carries a hidden line per filtered table and chart for the script
// to fill, and the undrawn line has an id the script rewrites.
func TestDashboardPageFilterEmptyLines(t *testing.T) {
	in, now := dashboardHistoryFixture()
	// A landing 23 h 50 min ago falls in the hour before the first bar.
	in.Projects[1].Runs = append(in.Projects[1].Runs, source.EngineRun{ID: "r20", Item: "S20", State: runrec.StateCommitted, UpdatedAt: now.Add(-23*time.Hour - 50*time.Minute)})
	page, _, _ := dashboardDataCut(dashboardPage(t, in, now, false))
	for marker, want := range map[string]string{
		"<h2>Runs in progress</h2>": `<p class="filter-empty" hidden data-empty="Nothing running for {project}."></p><table`,
		"<h2>Needs you</h2>":        `<p class="filter-empty" hidden data-empty="Nothing needs you for {project}."></p><table`,
		"<h2>Landings by hour</h2>": `<p class="filter-empty" hidden data-empty="No landings for {project} in the last 24 hours."></p><svg`,
	} {
		if section := pageSection(t, page, marker); !strings.Contains(section, want) {
			t.Errorf("section %s lacks %q", marker, want)
		}
	}
	if want := `<p id="undrawn">1 earlier landing (before 16:00) not drawn; the Landed 24 h count includes them.</p>`; !strings.Contains(page, want) {
		t.Errorf("page lacks %q", want)
	}
	full := dashboardPage(t, in, now, false)
	for _, want := range []string{`querySelectorAll(".filter-empty")`, `getAttribute("data-empty")`, `getElementById("undrawn")`} {
		if !strings.Contains(full, want) {
			t.Errorf("script lacks %q", want)
		}
	}
}

func TestDashboardPageSortableTables(t *testing.T) {
	in, now := dashboardHistoryFixture()
	full := dashboardPage(t, in, now, false)
	page, _, _ := dashboardDataCut(full)
	ids := map[string]bool{}
	for _, marker := range []string{"<h2>Projects</h2>", "<h2>Runs in progress</h2>", "<h2>Needs you</h2>", "<h2>Vendor availability</h2>", "<h2>Usage by vendor and model, last 24 hours</h2>"} {
		section := pageSection(t, page, marker)
		m := regexp.MustCompile(`<table class="sortable" id="([a-z-]+)">`).FindStringSubmatch(section)
		if m == nil || strings.Count(section, "<table") != 1 {
			t.Errorf("%s: want one sortable table with an id:\n%s", marker, section)
			continue
		}
		if ids[m[1]] {
			t.Errorf("table id %s is used twice", m[1])
		}
		ids[m[1]] = true
		heads := regexp.MustCompile(`<th(?: class="[^"]*")?>`).Split(section, -1)[1:]
		if len(heads) < 3 {
			t.Errorf("%s: %d headers", marker, len(heads))
		}
		for _, head := range heads {
			head, _, _ = strings.Cut(head, "</th>")
			if !strings.HasPrefix(head, `<button type="button">`) || !strings.HasSuffix(head, "</button>") {
				t.Errorf("%s: header %q is not a button", marker, head)
			}
		}
	}
	if tag := regexp.MustCompile(`<[^>]*\baria-sort\b[^>]*>`).FindString(page); tag != "" {
		t.Errorf("the static markup sets aria-sort: %s", tag)
	}
	if !strings.Contains(full, `setAttribute("aria-sort"`) {
		t.Error("the script does not set aria-sort")
	}
	if !strings.Contains(full, `th:not([aria-sort]) button::after{content:" \21C5";color:var(--muted)}`) {
		t.Error("the page lacks the muted up-down arrow on unsorted headers")
	}
}

func TestDashboardPageRefreshKeepsState(t *testing.T) {
	in, now := dashboardHistoryFixture()
	static := dashboardPage(t, in, now, false)
	live := dashboardPage(t, in, now, true)
	for _, want := range []string{`<noscript><meta http-equiv="refresh" content="30"></noscript>`, `setTimeout(function(){location.reload()}, 30000);`} {
		if !strings.Contains(static, want) {
			t.Errorf("static page lacks %q", want)
		}
	}
	if n := strings.Count(static, `http-equiv="refresh"`); n != 1 {
		t.Errorf("static page has %d meta refreshes, want the one in noscript", n)
	}
	if strings.Contains(static, "EventSource") {
		t.Error("static page holds an EventSource")
	}
	if !strings.Contains(live, `new EventSource("events").addEventListener("report", function(){ location.reload(); });`) {
		t.Error("live page lacks the EventSource")
	}
	// The live page has no noscript refresh; the Trends day table (S1210) is
	// its one noscript part.
	for _, unwanted := range []string{`http-equiv="refresh"`, "30000", "<noscript><meta"} {
		if strings.Contains(live, unwanted) {
			t.Errorf("live page holds %q", unwanted)
		}
	}
}

func TestWriteDashboard(t *testing.T) {
	in, now := dashboardFixture()
	r := BuildDashboard(in, now)
	dir := filepath.Join(t.TempDir(), "out")
	paths, err := WriteDashboard(dir, r)
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{filepath.Join(dir, "dashboard.json"), filepath.Join(dir, "dashboard.html")}; !reflect.DeepEqual(paths, want) {
		t.Fatalf("paths = %v, want %v", paths, want)
	}
	data, err := os.ReadFile(paths[0])
	if err != nil {
		t.Fatal(err)
	}
	var got Report
	if err := json.Unmarshal(data, &got); err != nil || got.Version != 1 || len(got.Rows) != len(r.Rows) {
		t.Errorf("dashboard.json = version %d, %d rows, err %v", got.Version, len(got.Rows), err)
	}
	if !strings.HasSuffix(string(data), "}\n") {
		t.Error("dashboard.json lacks the trailing newline")
	}
	page, err := os.ReadFile(paths[1])
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(page), `http-equiv="refresh"`) {
		t.Error("dashboard.html is not the static page")
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, entry := range entries {
		names = append(names, entry.Name())
	}
	if want := []string{"dashboard.html", "dashboard.json"}; !reflect.DeepEqual(names, want) {
		t.Errorf("dir holds %v, want %v", names, want)
	}
}

// staticPage renders the static page of r (S1496, adj 1033), failing the test
// on an error.
func staticPage(t *testing.T, r Report) string {
	t.Helper()
	b, err := DashboardStaticPage(r)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestDashboardStaticPageHasNoScriptOrData(t *testing.T) {
	in, now := dashboardHistoryFixture()
	page := staticPage(t, BuildDashboard(in, now))
	if !strings.HasPrefix(page, "<!doctype html>") {
		t.Error("page does not start with <!doctype html>")
	}
	for _, banned := range []string{"<script", "dashboard-data", `http-equiv="refresh"`, "location.reload", "<noscript", "EventSource",
		// Nothing that only the script reads or works.
		"data-", "<button", "<input", "<select", "sortable", "http://", "https://"} {
		if strings.Contains(page, banned) {
			t.Errorf("page holds %q", banned)
		}
	}
	last := 0
	for _, want := range []string{
		"<title>Relay runs across projects</title>", "SQUALOR / Relay runs", "<h1>Relay runs across projects</h1>",
		"3 runs in progress across 2 projects; 4 items need you; 2 runs landed in the last 24 hours.",
		`<div class="label">Running now</div><div class="number">3</div>`,
		`<div class="label">Needs you</div><div class="number">4</div>`,
		`<div class="label">Landed 24 h</div><div class="number">2</div>`,
		"<h2>Projects</h2>", "<td>alpha</td>", "3 over cap", "<td>unset</td>", "Global cap: 4.",
		"<h2>Runs in progress</h2>", "<td>implementer codex gpt-5</td>", `<td class="opt">r1</td></tr>`, "40 stale",
		"<h2>Needs you</h2>", "design.x: Choose X",
		"<h2>Landings by hour</h2>", `id="landings"`, "<title>alpha: 1 landed, 13:00</title>", `<span class="swatch p0"></span>alpha`,
		"<h2>Roles and models</h2>", `<td class="nw">gate</td><td class="opt">grok</td><td>grok-4</td><td class="num">1</td><td class="num">100%</td><td class="num">-</td>`,
		`<td class="nw">implementer</td><td class="opt">claude</td><td>opus</td><td class="num">2</td><td class="num">100%</td><td class="num">1</td><td class="num opt">1,200</td><td class="num opt">$0.60</td><td class="num opt">0.8</td>`,
		"<h2>Trends</h2>", `<table id="trend-days">`, `<td class="nw">2026-11-24</td><td class="num">0</td><td class="num">1</td>`,
		"<h2>Runs</h2>", `<tr><td>alpha</td><td>S5</td><td>committed</td><td>2026-12-04 13:50</td><td class="num">1</td><td class="num opt">1</td><td class="num opt">$0.60</td></tr>`,
		"<h2>Vendor availability</h2>", "<td>codex</td><td>available</td>",
		"<h2>Usage by vendor and model, last 24 hours</h2>", "<td>grok</td><td>grok-4</td>",
	} {
		// In page order, so the sections keep the order of the spec.
		i := strings.Index(page[last:], want)
		if i < 0 {
			t.Errorf("page lacks %q after offset %d", want, last)
			continue
		}
		last += i + len(want)
	}
	if strings.Contains(page, "runs.</p>") {
		t.Error("page with 4 runs says it shows only the newest")
	}
}

// With the daemon status unknown the static page says Not known where the
// interactive page does (S1496).
func TestDashboardStaticPageLiveError(t *testing.T) {
	history, now := dashboardHistoryFixture()
	in := DashboardInput{LiveError: "daemon: connection refused", Projects: []DashboardProject{{Name: "alpha", Cap: 2}}, Records: history.Records}
	page := staticPage(t, BuildDashboard(in, now))
	for _, want := range []string{
		"Not known: runs in progress, items that need you and runs landed in the last 24 hours across 1 project.",
		"Live data incomplete: daemon: connection refused",
		`<div class="number warn">Not known</div>`,
		"<td>alpha</td><td>Not known</td><td>2</td><td>Not known</td><td>Not known</td>",
		`<td class="num">Not known</td>`,
		`<td class="nw">2026-11-24</td><td class="num">Not known</td>`,
		"Not known whether a vendor is out: the daemon status could not be read.",
	} {
		if !strings.Contains(page, want) {
			t.Errorf("page lacks %q", want)
		}
	}
}

func TestDashboardStaticPageGeneratedLine(t *testing.T) {
	now := time.Date(2026, 12, 7, 7, 38, 0, 0, time.FixedZone("EST", -5*3600))
	page := staticPage(t, BuildDashboard(DashboardInput{}, now))
	if want := "<p><small>Generated 2026-12-07 07:38 EST. Static copy; it does not refresh.</small></p>"; !strings.Contains(page, want) {
		t.Errorf("page lacks %q:\n%s", want, page)
	}
}

func TestDashboardStaticPageNewestRuns(t *testing.T) {
	now := dashboardNow
	var in DashboardInput
	// S00 to S39, updated from 40 to 1 minutes ago, given oldest first.
	for i := range 40 {
		in.Records = append(in.Records, runrec.Record{ID: fmt.Sprintf("x%02d", i), Project: "alpha", Item: fmt.Sprintf("S%02d", i), State: runrec.StateStopped, CreatedAt: now.Add(-2 * time.Hour), UpdatedAt: now.Add(time.Duration(i-40) * time.Minute)})
	}
	section := pageSection(t, staticPage(t, BuildDashboard(in, now)), "<h2>Runs</h2>")
	var heads, items, want []string
	for _, m := range regexp.MustCompile(`<th[^>]*>([^<]*)</th>`).FindAllStringSubmatch(section, -1) {
		heads = append(heads, m[1])
	}
	if want := []string{"Project", "Slice", "State", "Updated", "Fix rounds", "Gate runs", "Cost"}; !reflect.DeepEqual(heads, want) {
		t.Errorf("headers = %v, want %v", heads, want)
	}
	for _, m := range regexp.MustCompile(`<tr><td>alpha</td><td>(S[0-9]+)</td>`).FindAllStringSubmatch(section, -1) {
		items = append(items, m[1])
	}
	for i := 39; i >= 25; i-- {
		want = append(want, fmt.Sprintf("S%02d", i))
	}
	if !reflect.DeepEqual(items, want) || strings.Count(section, `<tr><td>alpha</td>`) != 15 {
		t.Errorf("rows = %v (%d), want the newest 15, %v", items, strings.Count(section, `<tr><td>alpha</td>`), want)
	}
	if !strings.Contains(section, "<p>Newest 15 of 40 runs.</p>") {
		t.Errorf("runs section lacks the newest line:\n%s", section)
	}
	if strings.Contains(section, "<button") {
		t.Error("runs section holds a button")
	}

	in.Records = in.Records[:15]
	if section := pageSection(t, staticPage(t, BuildDashboard(in, now)), "<h2>Runs</h2>"); strings.Contains(section, "Newest 15 of") {
		t.Error("runs section with 15 runs says it shows only the newest")
	}
}

func TestDashboardStaticPageNewestDays(t *testing.T) {
	now := dashboardNow
	var in DashboardInput
	// One step on each of 20 days, 2026-11-15 to 2026-12-04.
	for i := range 20 {
		end := now.AddDate(0, 0, -i)
		in.Records = append(in.Records, runrec.Record{ID: fmt.Sprintf("x%02d", i), Project: "alpha", State: runrec.StateStopped, UpdatedAt: end,
			Roles: []runrec.RoleRecord{{Role: "implementer", Round: 1, Vendor: "codex", Model: "gpt-5", Exit: "ok", StartedAt: end.Add(-time.Minute), EndedAt: end}}})
	}
	section := pageSection(t, staticPage(t, BuildDashboard(in, now)), "<h2>Trends</h2>")
	var days, want []string
	for _, m := range regexp.MustCompile(`<tr><td class="nw">([0-9]{4}-[0-9]{2}-[0-9]{2})</td>`).FindAllStringSubmatch(section, -1) {
		days = append(days, m[1])
	}
	for i := range 14 {
		want = append(want, now.AddDate(0, 0, -i).Format("2006-01-02"))
	}
	if !reflect.DeepEqual(days, want) {
		t.Errorf("days = %v, want the newest 14, %v", days, want)
	}
}

// staticTrends returns the Trends section of a static page and each of its
// charts by aria-label (S1497).
func staticTrends(t *testing.T, page string) (string, map[string]string) {
	t.Helper()
	section := pageSection(t, page, "<h2>Trends</h2>")
	charts := map[string]string{}
	for _, m := range regexp.MustCompile(`(?s)<svg [^>]*aria-label="([^"]*)">.*?</svg>`).FindAllStringSubmatch(section, -1) {
		charts[m[1]] = m[0]
	}
	return section, charts
}

// chartParts returns each bar part of svg as "CLASS TITLE".
func chartParts(svg string) []string {
	var parts []string
	for _, rect := range barRects(svg) {
		fields := strings.SplitN(rect, " ", 6)
		parts = append(parts, fields[0]+" "+fields[5])
	}
	return parts
}

const (
	landedChart = "Landings per day, by project"
	stepsChart  = "Role steps per day, by vendor"
	failedChart = "Failed role steps per day"
)

func TestDashboardStaticPageTrendCharts(t *testing.T) {
	in, now := dashboardHistoryFixture()
	page := staticPage(t, BuildDashboard(in, now))
	if strings.Contains(page, "<script") {
		t.Error("page holds a script")
	}
	if want := `<section class="wide" id="trends"><h2>Trends</h2>`; !strings.Contains(page, want) {
		t.Errorf("page lacks %q", want)
	}
	section, charts := staticTrends(t, page)
	if n := strings.Count(section, "<svg"); n != 3 || len(charts) != 3 {
		t.Fatalf("trends has %d svg elements, %d named, want 3:\n%s", n, len(charts), section)
	}
	for label, want := range map[string][]string{
		landedChart: {"p0 alpha: 1, 12-03", "p0 alpha: 1, 12-04", "p1 beta: 1, 12-04"},
		stepsChart:  {"p0 claude: 1, 11-24", "p1 codex: 1, 12-03", "p0 claude: 2, 12-04", "p1 codex: 2, 12-04", "p2 grok: 1, 12-04"},
		failedChart: {"p1 failed: 1, 12-04"},
	} {
		svg := charts[label]
		if got := chartParts(svg); !reflect.DeepEqual(got, want) {
			t.Errorf("%s: parts = %q, want %q", label, got, want)
		}
		// 14 days end on the last day of the history, 12-04, though the history
		// starts 11-24.
		for _, day := range []string{`text-anchor="start">11-21</text>`, `text-anchor="end">12-04</text>`} {
			if !strings.Contains(svg, day) {
				t.Errorf("%s: chart lacks %q", label, day)
			}
		}
	}
	// In order: each chart under its heading, a legend after each stacked
	// chart, the note and then the day table.
	last := 0
	for _, want := range []string{
		`<div class="label">Landings per day, by project</div><svg id="trend-landed" viewBox="0 0 720 150" role="img" aria-label="Landings per day, by project">`,
		`</svg><p><span><span class="swatch p0"></span>alpha </span><span><span class="swatch p1"></span>beta </span></p>`,
		`<div class="label">Role steps per day, by vendor</div><svg id="trend-steps" viewBox="0 0 720 150" role="img" aria-label="Role steps per day, by vendor">`,
		`</svg><p><span><span class="swatch p0"></span>claude </span><span><span class="swatch p1"></span>codex </span><span><span class="swatch p2"></span>grok </span></p>`,
		`<div class="label">Failed role steps per day</div><svg id="trend-failed" viewBox="0 0 720 150" role="img" aria-label="Failed role steps per day">`,
		// The charts run oldest to newest, so the order is the table's (S1497).
		"</svg>\n<p><small>Days in EST; the table is newest first.",
		`<table id="trend-days">`,
		`<td class="nw">2026-11-24</td><td class="num">0</td><td class="num">1</td>`,
	} {
		i := strings.Index(section[last:], want)
		if i < 0 {
			t.Errorf("trends lacks %q after offset %d:\n%s", want, last, section)
			continue
		}
		last += i + len(want)
	}
}

// With the daemon status unknown the landings are not known, and the charts of
// the run records still draw (S1497; adj 940, 942).
func TestDashboardStaticPageTrendChartsLiveError(t *testing.T) {
	history, now := dashboardHistoryFixture()
	in := DashboardInput{LiveError: "daemon: connection refused", Projects: []DashboardProject{{Name: "alpha", Cap: 2}}, Records: history.Records}
	section, charts := staticTrends(t, staticPage(t, BuildDashboard(in, now)))
	if want := `<div class="label">Landings per day, by project</div><p class="warn">Not known: the daemon status could not be read.</p>`; !strings.Contains(section, want) {
		t.Errorf("trends lacks %q:\n%s", want, section)
	}
	if n := strings.Count(section, "<svg"); n != 2 || charts[stepsChart] == "" || charts[failedChart] == "" {
		t.Errorf("trends has %d svg elements, want the steps and failed charts:\n%s", n, section)
	}
	if strings.Contains(section, "</span>alpha ") || strings.Contains(section, "</span>beta ") {
		t.Errorf("trends has a landings legend:\n%s", section)
	}
	if want := `<span class="swatch p2"></span>grok `; !strings.Contains(section, want) {
		t.Errorf("trends lacks the vendor legend entry %q", want)
	}
}

// The charts cover the newest 14 calendar days, with a day of no step left
// empty (S1497).
func TestDashboardStaticPageTrendChartDays(t *testing.T) {
	now := dashboardNow
	var in DashboardInput
	// One failed step on each of the last 20 days but 2 days ago.
	for i := range 20 {
		if i == 2 {
			continue
		}
		end := now.AddDate(0, 0, -i)
		in.Records = append(in.Records, runrec.Record{ID: fmt.Sprintf("x%02d", i), Project: "alpha", State: runrec.StateStopped, UpdatedAt: end,
			Roles: []runrec.RoleRecord{{Role: "implementer", Round: 1, Vendor: "codex", Model: "gpt-5", Exit: "error", StartedAt: end.Add(-time.Minute), EndedAt: end}}})
	}
	_, charts := staticTrends(t, staticPage(t, BuildDashboard(in, now)))
	var steps, failed []string
	for i := 13; i >= 0; i-- {
		if i == 2 {
			continue
		}
		day := now.AddDate(0, 0, -i).Format("01-02")
		steps = append(steps, "p0 codex: 1, "+day)
		failed = append(failed, "p1 failed: 1, "+day)
	}
	if got := chartParts(charts[stepsChart]); !reflect.DeepEqual(got, steps) {
		t.Errorf("steps parts = %q, want %q", got, steps)
	}
	if got := chartParts(charts[failedChart]); !reflect.DeepEqual(got, failed) {
		t.Errorf("failed parts = %q, want %q", got, failed)
	}
}

// A project has the same fill as in Landings by hour, and a vendor the fill of
// its place in all the history, as on the interactive page; a name with
// nothing in the 14 days is not in a legend (S1497).
func TestDashboardStaticPageTrendChartFills(t *testing.T) {
	now := dashboardNow
	landed := func(id, project, vendor string, at time.Time) runrec.Record {
		return runrec.Record{ID: id, Project: project, State: runrec.StateCommitted, UpdatedAt: at,
			Roles: []runrec.RoleRecord{{Role: "implementer", Round: 1, Vendor: vendor, Exit: "ok", StartedAt: at.Add(-time.Minute), EndedAt: at}}}
	}
	// aaa landed before the 14 days and has only a step in them.
	stopped := landed("x3", "aaa", "codex", now.Add(-time.Hour))
	stopped.State = runrec.StateStopped
	in := DashboardInput{Records: []runrec.Record{
		landed("old", "aaa", "aider", now.AddDate(0, 0, -30)),
		// The rows come in project order, so codex is seen before claude.
		landed("x1", "bbb", "codex", now.Add(-time.Hour)),
		landed("x2", "ccc", "claude", now.Add(-time.Hour)),
		stopped,
	}}
	for _, name := range []string{"bbb", "ccc"} {
		in.Projects = append(in.Projects, DashboardProject{Name: name, Runs: []source.EngineRun{{ID: "run-" + name, State: runrec.StateCommitted, UpdatedAt: now.Add(-time.Hour)}}})
	}
	page := staticPage(t, BuildDashboard(in, now))
	hourly := pageSection(t, page, "<h2>Landings by hour</h2>")
	section, charts := staticTrends(t, page)
	for _, want := range []string{`<span class="swatch p1"></span>bbb `, `<span class="swatch p2"></span>ccc `} {
		if !strings.Contains(hourly, want) {
			t.Errorf("landings by hour lacks %q", want)
		}
		if !strings.Contains(section, want) {
			t.Errorf("trends lacks %q", want)
		}
	}
	day := now.Format("01-02")
	if got, want := chartParts(charts[landedChart]), []string{"p1 bbb: 1, " + day, "p2 ccc: 1, " + day}; !reflect.DeepEqual(got, want) {
		t.Errorf("landed parts = %q, want %q", got, want)
	}
	if got, want := chartParts(charts[stepsChart]), []string{"p1 claude: 1, " + day, "p2 codex: 2, " + day}; !reflect.DeepEqual(got, want) {
		t.Errorf("steps parts = %q, want %q", got, want)
	}
	if strings.Contains(section, "</span>aaa ") || strings.Contains(section, "</span>aider ") || strings.Contains(section, "</span>none ") {
		t.Errorf("a legend names a series with nothing drawn:\n%s", section)
	}
}

// With no history the section says so and draws no chart (S1497).
//
// ork:passes-on-base
func TestDashboardStaticPageTrendChartsNoHistory(t *testing.T) {
	section, _ := staticTrends(t, staticPage(t, BuildDashboard(DashboardInput{}, dashboardNow)))
	if !strings.Contains(section, "<p>No run history yet.</p>") || strings.Contains(section, "<svg") {
		t.Errorf("trends = %s, want the no history line and no chart", section)
	}
}

// dashboardSizeFixture is a dashboard of the size S1496 measured: 13 projects,
// 135 run records of 5 role steps each, 10 needs and 6 vendors, with runs in
// progress and landings in the last 24 hours.
func dashboardSizeFixture() (DashboardInput, time.Time) {
	now := dashboardNow
	ago := func(d time.Duration) time.Time { return now.Add(-d) }
	vendors := []struct{ vendor, model string }{{"claude", "claude-opus-5-5"}, {"opencode", "claude-sonnet-5-5"}, {"codex", "gpt-6.1-sol"}, {"grok", "grok-4"}, {"claude-local", "qwen3-coder-30b"}, {"gemini", "gemini-3-pro"}}
	roles := []string{"implementer", "reviewer", "gate", "implementer", "ui"}
	in := DashboardInput{GlobalCap: 4, VendorsOut: []source.VendorOut{{Vendor: "grok", Reason: "out of credits", Since: ago(20 * time.Minute)}}}
	for p := range 13 {
		project := DashboardProject{Name: fmt.Sprintf("project-name-%02d", p), Cap: 2, NeedsYou: 1}
		if p < 10 {
			project.Needs = []DashboardNeed{{Kind: "decision", ID: fmt.Sprintf("#%d", 1000+p), Title: "ui.dashboard-section: " + strings.Repeat("which one? ", 10)}}
		}
		if p < 4 {
			project.Runs = []source.EngineRun{{ID: fmt.Sprintf("ork-20261204-150000-%08d", p), Item: fmt.Sprintf("S%d", 1400+p), State: runrec.StateImplement, CreatedAt: ago(time.Hour), UpdatedAt: ago(time.Minute),
				Roles: []source.EngineRole{{Role: "implementer", Round: 1, Vendor: "codex", Model: "gpt-6.1-sol", StartedAt: ago(time.Minute)}}}}
		}
		for i := range 24 {
			if i%2 == p%2 {
				project.Runs = append(project.Runs, source.EngineRun{ID: fmt.Sprintf("landed-%02d-%02d", p, i), Item: "S1", State: runrec.StateCommitted, UpdatedAt: ago(time.Duration(i) * time.Hour)})
			}
		}
		in.Projects = append(in.Projects, project)
	}
	for i := range 135 {
		updated := ago(time.Duration(i) * 5 * time.Hour)
		rec := runrec.Record{ID: fmt.Sprintf("ork-20261204-120000-%08d", i), Project: fmt.Sprintf("project-name-%02d", i%13), Item: fmt.Sprintf("S%d", 1000+i), State: runrec.StateCommitted, CreatedAt: updated.Add(-time.Hour), UpdatedAt: updated}
		for j, role := range roles {
			v := vendors[(i+j)%len(vendors)]
			exit := "ok"
			if (i+j)%7 == 0 {
				exit = "error"
			}
			end := updated.Add(time.Duration(j-len(roles)) * time.Minute)
			rec.Roles = append(rec.Roles, runrec.RoleRecord{Role: role, Round: 1 + j/3, Vendor: v.vendor, Model: v.model, Effort: "medium", Exit: exit, StartedAt: end.Add(-time.Minute), EndedAt: end, Tokens: 1234567, CostUSD: 1.23})
		}
		in.Records = append(in.Records, rec)
	}
	return in, now
}

func TestDashboardStaticPageSize(t *testing.T) {
	in, now := dashboardSizeFixture()
	r := BuildDashboard(in, now)
	for kind, want := range map[string]int{"dash_project": 13, "dash_record": 135, "dash_step": 675, "dash_vendor": 6} {
		if got := len(dashRows(r, kind)); got != want {
			t.Fatalf("fixture has %d %s rows, want %d", got, kind, want)
		}
	}
	if got := len(dashRows(r, "dash_need")); got != 10 {
		t.Fatalf("fixture has %d dash_need rows, want 10", got)
	}
	// The limit is adj 1037, raised from 40,000 for the Trends charts.
	if page := staticPage(t, r); len(page) >= 100000 {
		t.Errorf("page is %d bytes, want under 100,000", len(page))
	}
}

func TestWriteDashboardStatic(t *testing.T) {
	in, now := dashboardHistoryFixture()
	r := BuildDashboard(in, now)
	dir, other := filepath.Join(t.TempDir(), "out"), t.TempDir()
	paths, err := WriteDashboardStatic(dir, r)
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{filepath.Join(dir, "dashboard.json"), filepath.Join(dir, "dashboard.html")}; !reflect.DeepEqual(paths, want) {
		t.Fatalf("paths = %v, want %v", paths, want)
	}
	interactive, err := WriteDashboard(other, r)
	if err != nil {
		t.Fatal(err)
	}
	read := func(path string) string {
		t.Helper()
		b, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	if got, want := read(paths[0]), read(interactive[0]); got != want {
		t.Errorf("dashboard.json differs from the one WriteDashboard writes:\n%s", got)
	}
	if got, want := read(paths[1]), staticPage(t, r); got != want {
		t.Errorf("dashboard.html is not the static page:\n%s", got)
	}
}

// dashModelsOpen opens the Roles and models section (S1209).
const dashModelsOpen = `<section class="wide" id="models">`

// modelsSection returns the Roles and models section of page's markup.
func modelsSection(t *testing.T, page string) string {
	t.Helper()
	markup, _, _ := dashboardDataCut(page)
	return pageSection(t, markup, dashModelsOpen)
}

// modelCells returns the text of each cell of each row of the section's
// table body, in order.
func modelCells(t *testing.T, section string) [][]string {
	t.Helper()
	_, body, ok := strings.Cut(section, "<tbody>")
	if !ok {
		t.Fatalf("models section has no tbody:\n%s", section)
	}
	body, _, _ = strings.Cut(body, "</tbody>")
	var rows [][]string
	for _, tr := range regexp.MustCompile(`(?s)<tr>(.*?)</tr>`).FindAllStringSubmatch(body, -1) {
		var cells []string
		for _, td := range regexp.MustCompile(`<td[^>]*>([^<]*)</td>`).FindAllStringSubmatch(tr[1], -1) {
			cells = append(cells, td[1])
		}
		rows = append(rows, cells)
	}
	return rows
}

// selectOptions returns the option texts of the select with id in section.
func selectOptions(t *testing.T, section, id string) []string {
	t.Helper()
	_, rest, ok := strings.Cut(section, `<select id="`+id+`">`)
	if !ok {
		t.Fatalf("models section has no select %s:\n%s", id, section)
	}
	rest, _, _ = strings.Cut(rest, "</select>")
	var texts []string
	for _, m := range regexp.MustCompile(`<option[^>]*>([^<]*)</option>`).FindAllStringSubmatch(rest, -1) {
		texts = append(texts, m[1])
	}
	return texts
}

func TestDashboardPageModelPanel(t *testing.T) {
	in, now := dashboardHistoryFixture()
	page := dashboardPage(t, in, now, false)
	markup, _, _ := dashboardDataCut(page)
	landings, models, vendors := strings.Index(markup, "<h2>Landings by hour</h2>"), strings.Index(markup, dashModelsOpen), strings.Index(markup, "<h2>Vendor availability</h2>")
	if models < 0 || landings > models || models > vendors {
		t.Errorf("models section at %d, want after Landings by hour (%d) and before Vendor availability (%d)", models, landings, vendors)
	}
	section := modelsSection(t, page)
	for _, want := range []string{
		"<h2>Roles and models</h2>",
		`<button type="button" data-range="24h" aria-pressed="true">24 h</button>`,
		`<button type="button" data-range="7d" aria-pressed="false">7 d</button>`,
		`<button type="button" data-range="all" aria-pressed="false">All time</button>`,
		`<table class="sortable" id="model-rows">`,
		"Steps count when they end. OK share is steps that exited ok. Landed runs credit a committed run to its last OK implementer step.",
	} {
		if !strings.Contains(section, want) {
			t.Errorf("models section lacks %q:\n%s", want, section)
		}
	}
	if got, want := selectOptions(t, section, "models-project"), []string{"All projects", "alpha", "beta"}; !reflect.DeepEqual(got, want) {
		t.Errorf("project options = %v, want %v", got, want)
	}
	if got, want := selectOptions(t, section, "models-role"), []string{"All roles", "gate", "implementer", "reviewer"}; !reflect.DeepEqual(got, want) {
		t.Errorf("role options = %v, want %v", got, want)
	}
	var heads []string
	for _, m := range regexp.MustCompile(`<th[^>]*><button type="button">([^<]*)</button></th>`).FindAllStringSubmatch(section, -1) {
		heads = append(heads, m[1])
	}
	if want := []string{"Role", "Vendor", "Model", "Steps", "OK share", "Landed runs", "Tokens", "Cost", "Hours"}; !reflect.DeepEqual(heads, want) {
		t.Errorf("headers = %v, want %v", heads, want)
	}

	// zeta's architect step of the last 24 hours comes after alpha's rows and
	// before beta's all-time row; the selects still list names in order.
	in.Records = append(in.Records, runrec.Record{ID: "r31", Project: "zeta", Item: "S31", State: runrec.StateStopped, Roles: []runrec.RoleRecord{
		{Role: "architect", Round: 1, Vendor: "claude", Model: "opus", Exit: "ok", StartedAt: now.Add(-time.Hour), EndedAt: now.Add(-50 * time.Minute)}}})
	section = modelsSection(t, dashboardPage(t, in, now, false))
	if got, want := selectOptions(t, section, "models-project"), []string{"All projects", "alpha", "beta", "zeta"}; !reflect.DeepEqual(got, want) {
		t.Errorf("project options = %v, want %v", got, want)
	}
	if got, want := selectOptions(t, section, "models-role"), []string{"All roles", "architect", "gate", "implementer", "reviewer"}; !reflect.DeepEqual(got, want) {
		t.Errorf("role options = %v, want %v", got, want)
	}
}

func TestDashboardPageModelPanelServerRows(t *testing.T) {
	in, now := dashboardHistoryFixture()
	section := modelsSection(t, dashboardPage(t, in, now, false))
	want := [][]string{
		{"gate", "grok", "grok-4", "1", "100%", "-", "0", "not reported", "0.1"},
		{"implementer", "claude", "opus", "2", "100%", "1", "1,200", "$0.60", "0.8"},
		{"implementer", "codex", "gpt-5", "1", "0%", "0", "100", "not reported", "0.3"},
		{"reviewer", "codex", "gpt-5", "1", "100%", "-", "300", "not reported", "0.2"},
	}
	if got := modelCells(t, section); !reflect.DeepEqual(got, want) {
		t.Errorf("model rows = %v, want %v", got, want)
	}
	// The numbers sort by their data-sort values.
	if row := `<tr><td class="nw">implementer</td><td class="opt">claude</td><td>opus</td><td class="num" data-sort="2">2</td><td class="num" data-sort="100">100%</td><td class="num" data-sort="1">1</td><td class="num opt" data-sort="1200">1,200</td><td class="num opt" data-sort="0.60">$0.60</td><td class="num opt" data-sort="3000">0.8</td></tr>`; !strings.Contains(section, row) {
		t.Errorf("models section lacks %q:\n%s", row, section)
	}
	if row := `<td class="num" data-sort="-1">-</td><td class="num opt" data-sort="300">300</td><td class="num opt" data-sort="-1">not reported</td>`; !strings.Contains(section, row) {
		t.Errorf("models section lacks %q:\n%s", row, section)
	}
	if !strings.Contains(section, `<p id="models-empty" hidden>`) {
		t.Errorf("models section lacks the hidden no-match line:\n%s", section)
	}

	// beta's step in the same 24 hours adds to alpha's in one row: 3 steps, 2 OK.
	in.Records = append(in.Records, runrec.Record{ID: "r30", Project: "beta", Item: "S30", State: runrec.StateStopped, Roles: []runrec.RoleRecord{
		{Role: "implementer", Round: 1, Vendor: "claude", Model: "opus", Exit: "error", StartedAt: now.Add(-time.Hour), EndedAt: now.Add(-30 * time.Minute), Tokens: 34, CostUSD: 0.05}}})
	rows := modelCells(t, modelsSection(t, dashboardPage(t, in, now, false)))
	if got, want := rows[1], []string{"implementer", "claude", "opus", "3", "67%", "1", "1,234", "$0.65", "1.3"}; len(rows) != 4 || !reflect.DeepEqual(got, want) {
		t.Errorf("summed rows = %v, want 4 rows with %v", rows, want)
	}

	// A quarter hour and an eighth of a dollar round half up, as the script's
	// Math.round does: 0.3 hours and $0.13.
	in.Records = append(in.Records, runrec.Record{ID: "r32", Project: "alpha", Item: "S32", State: runrec.StateStopped, Roles: []runrec.RoleRecord{
		{Role: "architect", Round: 1, Vendor: "local", Model: "qwen", Exit: "ok", StartedAt: now.Add(-time.Hour), EndedAt: now.Add(-45 * time.Minute), CostUSD: 0.125}}})
	rows = modelCells(t, modelsSection(t, dashboardPage(t, in, now, false)))
	if got, want := rows[0], []string{"architect", "local", "qwen", "1", "100%", "-", "0", "$0.13", "0.3"}; !reflect.DeepEqual(got, want) {
		t.Errorf("first row = %v, want %v", got, want)
	}
}

func TestDashboardPageModelPanelLiveError(t *testing.T) {
	in, now := dashboardHistoryFixture()
	in.LiveError = "daemon: connection refused"
	section := modelsSection(t, dashboardPage(t, in, now, false))
	if want := "Landed runs are not known: the daemon status could not be read."; !strings.Contains(section, want) {
		t.Errorf("models section lacks %q", want)
	}
	rows := modelCells(t, section)
	if len(rows) != 4 {
		t.Fatalf("model rows = %v, want 4", rows)
	}
	for _, row := range rows {
		if len(row) != 9 || row[5] != "Not known" {
			t.Errorf("row %v: want Not known for landed runs", row)
		}
	}
	if want := []string{"implementer", "claude", "opus", "2", "100%", "Not known", "1,200", "$0.60", "0.8"}; !reflect.DeepEqual(rows[1], want) {
		t.Errorf("row = %v, want %v", rows[1], want)
	}
}

func TestDashboardPageModelPanelEmpty(t *testing.T) {
	in, now := dashboardFixture()
	section := modelsSection(t, dashboardPage(t, in, now, false))
	if !strings.Contains(section, "<h2>Roles and models</h2><p>No role steps recorded.</p>") {
		t.Errorf("models section lacks the empty line:\n%s", section)
	}
	for _, unwanted := range []string{"<table", "data-range", "<select"} {
		if strings.Contains(section, unwanted) {
			t.Errorf("empty models section holds %q", unwanted)
		}
	}
}

// With no step in the last 24 hours but steps before, the panel keeps its
// controls and an empty table, and the no-match line shows.
func TestDashboardPageModelPanelEmptyRange(t *testing.T) {
	in, now := dashboardHistoryFixture()
	section := modelsSection(t, dashboardPage(t, in, now.Add(48*time.Hour), false))
	for _, want := range []string{`<p id="models-empty">No role steps match these filters.</p>`, `data-range="7d"`, `<table class="sortable" id="model-rows" hidden>`} {
		if !strings.Contains(section, want) {
			t.Errorf("models section lacks %q:\n%s", want, section)
		}
	}
	if rows := modelCells(t, section); len(rows) != 0 {
		t.Errorf("model rows = %v, want none", rows)
	}
	if strings.Contains(section, "No role steps recorded.") {
		t.Error("models section says no steps are recorded")
	}
}

// dashTrendsOpen opens the Trends section (S1210).
const dashTrendsOpen = `<section class="wide" id="trends">`

// trendsSection returns the Trends section of page's markup.
func trendsSection(t *testing.T, page string) string {
	t.Helper()
	markup, _, _ := dashboardDataCut(page)
	return pageSection(t, markup, dashTrendsOpen)
}

// trendsNoScript returns the noscript part of the Trends section.
func trendsNoScript(t *testing.T, section string) string {
	t.Helper()
	_, rest, ok := strings.Cut(section, "<noscript>")
	if !ok {
		t.Fatalf("trends section has no noscript:\n%s", section)
	}
	rest, _, _ = strings.Cut(rest, "</noscript>")
	return rest
}

// dashTrendCharts are the ids and labels of the five Trends charts, in order.
var dashTrendCharts = [][2]string{
	{"trend-landed", "Landings per day, by project"},
	{"trend-steps", "Role steps per day, by vendor"},
	{"trend-failed", "Failed role steps per day"},
	{"trend-tokens", "Tokens per day"},
	{"trend-cost", "Cost per day, where reported"},
}

// dashTrendBoxOpen opens the Trends parts only the script can draw (review
// fix, S1210): hidden until drawTrends shows it.
const dashTrendBoxOpen = `<div id="trend-charts" hidden>`

// trendBox returns the inside of the hidden script-only box of section, up to
// its matching </div>, and the rest of the section around it.
func trendBox(t *testing.T, section string) (inside, outside string) {
	t.Helper()
	before, rest, ok := strings.Cut(section, dashTrendBoxOpen)
	if !ok {
		t.Fatalf("trends section lacks %q:\n%s", dashTrendBoxOpen, section)
	}
	depth := 1
	for _, m := range regexp.MustCompile(`</?div\b`).FindAllStringIndex(rest, -1) {
		if rest[m[0]+1] == '/' {
			depth--
		} else {
			depth++
		}
		if depth == 0 {
			return rest[:m[0]], before + rest[m[0]:]
		}
	}
	t.Fatalf("the script-only box is not closed:\n%s", section)
	return "", ""
}

// Without JavaScript the controls, the brush, the readout and the empty
// charts are hidden; the script shows them when it draws (review fix, S1210).
func TestDashboardPageTrendsScriptOnlyHidden(t *testing.T) {
	in, now := dashboardHistoryFixture()
	inside, outside := trendBox(t, trendsSection(t, dashboardPage(t, in, now, false)))
	for _, part := range []string{`id="trend-from"`, `id="trend-to"`, `id="trend-all"`, `id="trend-brush"`, `id="trend-readout"`,
		`id="trend-landed"`, `id="trend-steps"`, `id="trend-failed"`, `id="trend-tokens"`, `id="trend-cost"`, `id="trend-landed-legend"`, `id="trend-steps-legend"`, "Drag across"} {
		if !strings.Contains(inside, part) {
			t.Errorf("the script-only box lacks %s:\n%s", part, inside)
		}
		if strings.Contains(outside, part) {
			t.Errorf("%s shows outside the script-only box", part)
		}
	}
	if !strings.Contains(outside, "<noscript>") {
		t.Error("the day table is not outside the script-only box")
	}
	// Under a live error the landings Not known shows with and without script.
	in.LiveError = "daemon: connection refused"
	inside, outside = trendBox(t, trendsSection(t, dashboardPage(t, in, now, false)))
	if !strings.Contains(outside, `<p class="warn" id="trend-landed">Not known: the daemon status could not be read.</p>`) || strings.Contains(inside, `id="trend-landed"`) {
		t.Errorf("the landings Not known is not outside the script-only box:\n%s", outside)
	}
	if page := dashboardPage(t, in, now, false); !strings.Contains(page, "trendBox.hidden = false") {
		t.Error("script does not show the script-only box")
	}
}

// Trends holds a hidden line the script fills when the project filter names a
// project with no history, outside the script-only box (S1281). It takes no
// filter-empty class: renderEmpty would pair it with the brush.
func TestDashboardPageTrendsFilterEmpty(t *testing.T) {
	in, now := dashboardHistoryFixture()
	page := dashboardPage(t, in, now, false)
	section := trendsSection(t, page)
	const line = `<p id="trend-empty" hidden data-empty="No run history for {project}."></p>`
	at, box := strings.Index(section, line), strings.Index(section, dashTrendBoxOpen)
	if at < 0 || box < 0 || at > box {
		t.Errorf("trends section has %s at %d, want before the script-only box at %d:\n%s", line, at, box, section)
	}
	inside, outside := trendBox(t, section)
	if strings.Contains(inside, `id="trend-empty"`) || !strings.Contains(outside, line) {
		t.Errorf("the empty line is not outside the script-only box:\n%s", section)
	}
	if regexp.MustCompile(`<p [^>]*class="[^"]*filter-empty[^"]*"[^>]*id="trend-empty"|<p id="trend-empty"[^>]*class="[^"]*filter-empty`).MatchString(section) {
		t.Errorf("the trends empty line takes the filter-empty class:\n%s", section)
	}
	if !strings.Contains(page, `getElementById("trend-empty")`) {
		t.Error(`script lacks getElementById("trend-empty")`)
	}
}

// drawTrends shows the Trends empty line, and keeps the script-only box
// hidden, when the filtered project has no dash_day or dash_landed_day row;
// otherwise it hides the line and shows the box (S1281).
func TestDashboardPageTrendsFilterEmptyScript(t *testing.T) {
	in, now := dashboardHistoryFixture()
	page := dashboardPage(t, in, now, false)
	for _, want := range []string{
		`(r.kind === "dash_day" || r.kind === "dash_landed_day") && r.project === project`,
		`trendEmpty.getAttribute("data-empty").replace("{project}", project)`,
		"trendEmpty.hidden = !none;",
		"if (trendBox) { trendBox.hidden = true; }\n      return;",
	} {
		if !strings.Contains(page, want) {
			t.Errorf("script lacks %q", want)
		}
	}
}

// The y-axis peak label fits left of the plot: the tokens and cost axes write
// a large peak in short form, and the plot leaves room for it (review fix,
// S1210).
func TestDashboardPageTrendsAxisLabels(t *testing.T) {
	in, now := dashboardHistoryFixture()
	page := dashboardPage(t, in, now, false)
	for _, want := range []string{"plotLeft = 48", "function axisShort(n)", "function axisMoney(n)", "format: axisShort", "format: axisMoney"} {
		if !strings.Contains(page, want) {
			t.Errorf("script lacks %q", want)
		}
	}
}

func TestDashboardPageTrends(t *testing.T) {
	in, now := dashboardHistoryFixture()
	page := dashboardPage(t, in, now, false)
	markup, _, _ := dashboardDataCut(page)
	models, trends, vendors := strings.Index(markup, dashModelsOpen), strings.Index(markup, dashTrendsOpen), strings.Index(markup, "<h2>Vendor availability</h2>")
	if trends < 0 || models > trends || trends > vendors {
		t.Errorf("trends section at %d, want after Roles and models (%d) and before Vendor availability (%d)", trends, models, vendors)
	}
	section := trendsSection(t, page)
	if !strings.HasPrefix(section, "<h2>Trends</h2>") {
		t.Errorf("trends section does not open with its heading:\n%s", section)
	}
	tags := regexp.MustCompile(`<svg [^>]*>`).FindAllString(section, -1)
	at := -1
	for _, chart := range dashTrendCharts {
		i := slices.IndexFunc(tags, func(tag string) bool { return strings.Contains(tag, `id="`+chart[0]+`"`) })
		if i < 0 {
			t.Errorf("trends section lacks the svg %s:\n%s", chart[0], section)
			continue
		}
		if i < at {
			t.Errorf("svg %s comes before the chart above it", chart[0])
		}
		at = i
		for _, want := range []string{`role="img"`, `aria-label="` + chart[1] + `"`} {
			if !strings.Contains(tags[i], want) {
				t.Errorf("svg %s lacks %s: %s", chart[0], want, tags[i])
			}
		}
		// The visible label says what the aria-label says (review fix).
		if want := `<div class="label">` + chart[1] + `</div><svg id="` + chart[0] + `"`; !strings.Contains(section, want) {
			t.Errorf("trends section lacks %q", want)
		}
	}
	for _, want := range []string{
		`<p id="trend-readout" aria-live="polite">`,
		`<svg id="trend-brush"`,
		`<input type="date" id="trend-from" min="2026-11-24" max="2026-12-04">`,
		`<input type="date" id="trend-to" min="2026-11-24" max="2026-12-04">`,
		`<button type="button" id="trend-all">Whole history</button>`,
	} {
		if !strings.Contains(section, want) {
			t.Errorf("trends section lacks %q:\n%s", want, section)
		}
	}
}

func TestDashboardPageTrendsNoScript(t *testing.T) {
	in, now := dashboardHistoryFixture()
	noscript := trendsNoScript(t, trendsSection(t, dashboardPage(t, in, now, false)))
	var heads []string
	for _, m := range regexp.MustCompile(`<th[^>]*>([^<]*)</th>`).FindAllStringSubmatch(noscript, -1) {
		heads = append(heads, m[1])
	}
	if want := []string{"Day", "Landed", "Steps", "Failed", "Tokens", "Cost"}; !reflect.DeepEqual(heads, want) {
		t.Errorf("headers = %v, want %v", heads, want)
	}
	want := [][]string{
		{"2026-12-04", "2", "5", "1", "1,600", "$0.60"},
		{"2026-12-03", "1", "1", "0", "50", "not reported"},
		{"2026-11-24", "0", "1", "0", "0", "not reported"},
	}
	if got := modelCells(t, noscript); !reflect.DeepEqual(got, want) {
		t.Errorf("day rows = %v, want %v", got, want)
	}
}

func TestDashboardPageTrendsLiveError(t *testing.T) {
	in, now := dashboardHistoryFixture()
	in.LiveError = "daemon: connection refused"
	section := trendsSection(t, dashboardPage(t, in, now, false))
	m := regexp.MustCompile(`id="trend-landed"[^>]*>([^<]*)<`).FindStringSubmatch(section)
	if m == nil || !strings.Contains(m[1], "Not known") {
		t.Errorf("landings chart container = %v, want Not known:\n%s", m, section)
	}
	for _, chart := range dashTrendCharts[1:] {
		if !strings.Contains(section, `<svg id="`+chart[0]+`"`) {
			t.Errorf("trends section lacks the svg %s under a live error", chart[0])
		}
	}
	rows := modelCells(t, trendsNoScript(t, section))
	if len(rows) != 3 {
		t.Fatalf("day rows = %v, want 3", rows)
	}
	for _, row := range rows {
		if len(row) != 6 || row[1] != "Not known" {
			t.Errorf("row %v: want Not known for landed", row)
		}
	}
	if want := []string{"2026-12-04", "Not known", "5", "1", "1,600", "$0.60"}; !reflect.DeepEqual(rows[0], want) {
		t.Errorf("row = %v, want %v", rows[0], want)
	}
}

func TestDashboardPageTrendsEmpty(t *testing.T) {
	in, now := dashboardFixture()
	section := trendsSection(t, dashboardPage(t, in, now, false))
	if !strings.Contains(section, "<h2>Trends</h2><p>No run history yet.</p>") {
		t.Errorf("trends section lacks the empty line:\n%s", section)
	}
	for _, unwanted := range []string{"<svg", "<input", "<noscript>", "Whole history"} {
		if strings.Contains(section, unwanted) {
			t.Errorf("empty trends section holds %q", unwanted)
		}
	}
}

// The script draws the Trends charts from the dash_day and dash_landed_day
// rows of the page-wide project filter, every day from the first to the last,
// with a focusable, titled group per day, the readout, the brush and the range
// in the view state (S1210).
func TestDashboardPageTrendsScript(t *testing.T) {
	in, now := dashboardHistoryFixture()
	page := dashboardPage(t, in, now, false)
	for _, want := range []string{
		`r.kind === "dash_landed_day"`, `r.kind === "dash_day"`, "t += dayMS",
		`getElementById("trend-readout")`, `getElementById("trend-brush")`, `getElementById("trend-from")`, `getElementById("trend-to")`, `getElementById("trend-all")`,
		`"tabindex", "0"`, "title.textContent = trendText(", `addEventListener("pointerover"`, `addEventListener("focusin"`,
		`addEventListener("pointerdown"`, `addEventListener("pointerup"`, "state.from = ", "state.to = ", "delete state.from", "delete state.to",
		"trendSums(state.project", "drawTrends();", "cost not reported",
	} {
		if !strings.Contains(page, want) {
			t.Errorf("script lacks %q", want)
		}
	}
}

// dashboardProjectOrder is the sorted union of the projects of the hour rows
// and the dash_landed_day rows, each once; a dash_day row's project does not
// count (S1280).
func TestDashboardProjectOrder(t *testing.T) {
	hours := []dashViewRow{{Kind: "dash_hour", Project: "beta"}}
	days := []map[string]any{
		{"kind": "dash_landed_day", "project": "beta"},
		{"kind": "dash_landed_day", "project": "alpha"},
		{"kind": "dash_day", "project": "gamma"},
	}
	if got, want := dashboardProjectOrder(hours, days), []string{"alpha", "beta"}; !reflect.DeepEqual(got, want) {
		t.Errorf("dashboardProjectOrder = %q, want %q", got, want)
	}
}

// A project has the same fill in Landings by hour as in Trends, also when
// another project landed in the history but not in the last 24 hours: the
// hour chart numbers its projects in the order of both charts (S1280).
func TestDashboardPageProjectFillsShared(t *testing.T) {
	in, now := dashboardHistoryFixture()
	for i, run := range in.Projects[0].Runs {
		if run.ID == "r5" {
			in.Projects[0].Runs[i].UpdatedAt = now.Add(-30 * time.Hour)
		}
	}
	page := dashboardPage(t, in, now, false)
	landings := pageSection(t, page, "<h2>Landings by hour</h2>")
	if !strings.Contains(landings, `data-project="beta" data-fill="1"`) {
		t.Errorf("Landings by hour legend lacks beta with fill 1, its Trends fill:\n%s", landings)
	}
	if strings.Contains(landings, `<span data-project="alpha"`) {
		t.Error("Landings by hour legend lists alpha, which it does not draw")
	}
	for _, want := range []string{"function projectOrder(", "trendProjects = projectOrder()"} {
		if !strings.Contains(page, want) {
			t.Errorf("script lacks %q", want)
		}
	}
}

// Each Trends chart is one tab stop: trendStop picks the day that holds it, the
// other days get tabindex -1, and a keydown listener moves between days with the
// arrow keys, Home and End (S1278).
func TestDashboardPageTrendsKeyboard(t *testing.T) {
	in, now := dashboardHistoryFixture()
	page := dashboardPage(t, in, now, false)
	for _, want := range []string{
		`"tabindex", "-1"`, `addEventListener("keydown"`, `"ArrowLeft"`, `"ArrowRight"`, `"Home"`, `"End"`, "function trendStop(",
	} {
		if !strings.Contains(page, want) {
			t.Errorf("script lacks %q", want)
		}
	}
	body := func(open, end string) string {
		i := strings.Index(page, open)
		if i < 0 {
			t.Fatalf("script lacks %q", open)
		}
		j := strings.Index(page[i:], end)
		if j < 0 {
			t.Fatalf("script has no end %q after %q", end, open)
		}
		return page[i : i+j]
	}
	if fn := body("function trendStop(days) {", "\n  }\n"); !strings.Contains(fn, "hotDay") || !strings.Contains(fn, "days[days.length - 1]") {
		t.Errorf("trendStop does not pick the marked day, else the last day:\n%s", fn)
	}
	draw := body("function drawTrend(svg, days, chart) {", "\n  }\n")
	for _, want := range []string{"trendStop(days)", `"tabindex", "0"`, `"tabindex", "-1"`} {
		if !strings.Contains(draw, want) {
			t.Errorf("drawTrend lacks %q:\n%s", want, draw)
		}
	}
	keys := body(`trends.addEventListener("keydown"`, "\n    });\n")
	for _, want := range []string{`"ArrowLeft"`, `"ArrowRight"`, `"Home"`, `"End"`, `"tabindex", "-1"`, `"tabindex", "0"`, ".focus()", "preventDefault()"} {
		if !strings.Contains(keys, want) {
			t.Errorf("the keydown listener lacks %q:\n%s", want, keys)
		}
	}
}

// A click on the brush with no drag leaves the range as it was: the pointerup
// listener asks brushRange, which gives no range when the drag starts and ends
// on the same day (S1279).
func TestDashboardPageTrendsBrushClick(t *testing.T) {
	in, now := dashboardHistoryFixture()
	page := dashboardPage(t, in, now, false)
	body := func(open, end string) string {
		i := strings.Index(page, open)
		if i < 0 {
			t.Fatalf("script lacks %q", open)
		}
		j := strings.Index(page[i:], end)
		if j < 0 {
			t.Fatalf("script has no end %q after %q", end, open)
		}
		return page[i : i+j]
	}
	if fn := body("function brushRange(a, b) {", "\n  }\n"); !strings.Contains(fn, "a === b") {
		t.Errorf("brushRange lacks the check a === b:\n%s", fn)
	}
	if up := body(`brush.addEventListener("pointerup"`, "\n    });\n"); !strings.Contains(up, "brushRange(") {
		t.Errorf("the pointerup listener does not call brushRange:\n%s", up)
	}
}

// The script redraws the panel from the dash_model rows of the range,
// project and role in the view state, and keeps the table's sort.
func TestDashboardPageModelPanelScript(t *testing.T) {
	in, now := dashboardHistoryFixture()
	page := dashboardPage(t, in, now, false)
	for _, want := range []string{`r.kind !== "dash_model"`, `state.range || "24h"`, "state.mproject", "state.mrole", `getElementById("model-rows")`, "original.set(modelTable, fresh)", `querySelectorAll("[data-range]")`, "delete state.mproject", "modelTable.hidden = fresh.length === 0"} {
		if !strings.Contains(page, want) {
			t.Errorf("script lacks %q", want)
		}
	}
}

// dashRunsOpen opens the Runs section (S1211).
const dashRunsOpen = `<section class="wide" id="runs">`

// runsSection returns the Runs section of page's markup, up to the end of
// the run detail panel it ends with.
func runsSection(t *testing.T, page string) string {
	t.Helper()
	markup, _, _ := dashboardDataCut(page)
	return pageSection(t, markup, dashRunsOpen)
}

// runButtons returns the data-run ids of the run buttons in text, in order: the
// buttons that read as their id, not the slice buttons (S1500).
func runButtons(text string) []string {
	var ids []string
	for _, m := range regexp.MustCompile(`<button type="button" class="run" data-run="([^"]*)">([^<]*)</button>`).FindAllStringSubmatch(text, -1) {
		if m[1] == m[2] {
			ids = append(ids, m[1])
		}
	}
	return ids
}

func TestDashboardPageRunsTable(t *testing.T) {
	in, now := dashboardHistoryFixture()
	page := dashboardPage(t, in, now, false)
	markup, _, _ := dashboardDataCut(page)
	trends, runs, vendors := strings.Index(markup, dashTrendsOpen), strings.Index(markup, dashRunsOpen), strings.Index(markup, "<h2>Vendor availability</h2>")
	if runs < 0 || trends > runs || runs > vendors {
		t.Errorf("runs section at %d, want after Trends (%d) and before Vendor availability (%d)", runs, trends, vendors)
	}
	section := runsSection(t, page)
	if !strings.HasPrefix(section, "<h2>Runs</h2>") {
		t.Errorf("runs section does not open with its heading:\n%s", section)
	}
	if !strings.Contains(section, `<table class="sortable" id="run-rows">`) || strings.Count(section, "<table") != 1 {
		t.Errorf("runs section lacks its one sortable table:\n%s", section)
	}
	var heads []string
	for _, m := range regexp.MustCompile(`<th[^>]*><button type="button">([^<]*)</button></th>`).FindAllStringSubmatch(section, -1) {
		heads = append(heads, m[1])
	}
	if want := []string{"Project", "Slice", "Run", "State", "Started", "Updated", "Steps", "Fix rounds", "Gate runs", "Tokens", "Cost"}; !reflect.DeepEqual(heads, want) {
		t.Errorf("headers = %v, want %v", heads, want)
	}
	rows, tagged := dashTaggedRows(t, section)
	if want := map[string]int{"alpha": 2, "beta": 2}; rows != 4 || !reflect.DeepEqual(tagged, want) {
		t.Errorf("%d rows, tagged %v, want one per dash_record, %v", rows, tagged, want)
	}
	// Newest update first: r8 (15:00), r5 (13:50), r6 (yesterday), then r9,
	// which has no update and was created 10 days ago.
	if got, want := runButtons(section), []string{"r8", "r5", "r6", "r9"}; !reflect.DeepEqual(got, want) {
		t.Errorf("run buttons = %v, want %v", got, want)
	}
	for _, want := range []string{
		`<tr data-project="alpha"><td>alpha</td><td><button type="button" class="run" data-run="r5">S5</button></td><td class="opt"><button type="button" class="run" data-run="r5">r5</button></td><td>committed</td><td class="opt">2026-12-04 12:20</td><td>2026-12-04 13:50</td>` +
			`<td class="num opt" data-sort="5">5</td><td class="num" data-sort="1">1</td><td class="num opt" data-sort="1">1</td><td class="num opt" data-sort="1600">1,600</td><td class="num opt" data-sort="0.60">$0.60</td></tr>`,
		`<td class="opt"><button type="button" class="run" data-run="r9">r9</button></td><td>implement</td><td class="opt">2026-11-24 15:20</td><td>-</td><td class="num opt" data-sort="2">2</td><td class="num" data-sort="0">0</td><td class="num opt" data-sort="0">0</td><td class="num opt" data-sort="0">0</td><td class="num opt" data-sort="-1">not reported</td></tr>`,
	} {
		if !strings.Contains(section, want) {
			t.Errorf("runs section lacks %q:\n%s", want, section)
		}
	}
	if strings.Contains(section, "Show all") {
		t.Error("runs section offers Show all with 4 runs")
	}

	// A run with no update sorts by its creation: r40, created a minute ago,
	// comes first.
	fresh := in
	fresh.Records = append(slices.Clone(in.Records), runrec.Record{ID: "r40", Project: "beta", State: runrec.StateImplement, CreatedAt: now.Add(-time.Minute)})
	if got, want := runButtons(runsSection(t, dashboardPage(t, fresh, now, false))), []string{"r40", "r8", "r5", "r6", "r9"}; !reflect.DeepEqual(got, want) {
		t.Errorf("run buttons = %v, want %v", got, want)
	}

	// Each Runs in progress row's run cell is a run button.
	if got, want := runButtons(pageSection(t, markup, "<h2>Runs in progress</h2>")), []string{"r1", "r2", "r3"}; !reflect.DeepEqual(got, want) {
		t.Errorf("Runs in progress run buttons = %v, want %v", got, want)
	}

	// With 60 records only the newest 50 show, and a button offers all 60:
	// x00 to x55 are updated from 180 to 125 minutes ago, between r5 (90)
	// and r6 (30 hours).
	for i := range 56 {
		in.Records = append(in.Records, runrec.Record{ID: fmt.Sprintf("x%02d", i), Project: "alpha", State: runrec.StateStopped, CreatedAt: now.Add(-5 * time.Hour), UpdatedAt: now.Add(time.Duration(i-180) * time.Minute)})
	}
	section = runsSection(t, dashboardPage(t, in, now, false))
	if rows, _ := dashTaggedRows(t, section); rows != 50 {
		t.Errorf("%d rows with 60 records, want the newest 50", rows)
	}
	got := runButtons(section)
	if len(got) != 50 || got[0] != "r8" || got[1] != "r5" || got[2] != "x55" || got[49] != "x08" || slices.Contains(got, "x07") || slices.Contains(got, "r6") || slices.Contains(got, "r9") {
		t.Errorf("run buttons = %v, want r8, r5, x55 to x08 (the newest 50)", got)
	}
	if want := `<button type="button" id="runs-all" hidden>Show all 60 runs</button>`; !strings.Contains(section, want) {
		t.Errorf("runs section lacks %q:\n%s", want, section)
	}
	for _, want := range []string{"runsShown = 50", `getElementById("runs-all")`, `state.runs === "all"`, `r.kind === "dash_record"`, "original.set(runTable, fresh)"} {
		if !strings.Contains(dashboardScript, want) {
			t.Errorf("script lacks %q", want)
		}
	}
}

func TestDashboardPageRunDetail(t *testing.T) {
	in, now := dashboardHistoryFixture()
	section := runsSection(t, dashboardPage(t, in, now, false))
	table, noscript, panel := strings.Index(section, "</table>"), strings.Index(section, "<noscript><p>Run detail needs JavaScript.</p></noscript>"), strings.Index(section, `<section id="run-detail" aria-live="polite" hidden>`)
	if table < 0 || noscript < table || panel < noscript {
		t.Errorf("runs section: table end %d, noscript %d, detail panel %d; want the noscript line and the panel under the table:\n%s", table, noscript, panel, section)
	}
	if !strings.HasSuffix(section, `<section id="run-detail" aria-live="polite" hidden>`) {
		t.Errorf("the run detail panel is not empty:\n%s", section)
	}
	for _, want := range []string{`getElementById("run-detail")`, `closest("[data-run]")`, "state.run = ", "delete state.run", `"button", "Close"`, `closest("#run-close")`, "drawRunDetail();"} {
		if !strings.Contains(dashboardScript, want) {
			t.Errorf("script lacks %q", want)
		}
	}
}

// The run detail panel is drawn again only when the chosen run changes, so a
// sort, filter or Show all does not have its live region read it again; the
// check comes before the panel is emptied (S1289).
func TestDashboardScriptRunDetailDrawnOnce(t *testing.T) {
	for _, want := range []string{`var drawnRun = "";`, `id === drawnRun`, `drawnRun = id;`, `drawnRun = "";`} {
		if !strings.Contains(dashboardScript, want) {
			t.Errorf("script lacks %q", want)
		}
	}
	// The declaration holds `drawnRun = "";` too; a run with no record clears it again.
	if n := strings.Count(dashboardScript, `drawnRun = "";`); n < 2 {
		t.Errorf("script sets drawnRun to \"\" %d times, want the declaration and the no-record branch", n)
	}
	check, empty := strings.Index(dashboardScript, "id === drawnRun"), strings.Index(dashboardScript, `detail.textContent = "";`)
	if check < 0 || empty < 0 || check > empty {
		t.Errorf("drawnRun check at %d, panel emptied at %d; want the check before the panel is emptied", check, empty)
	}
}

// The script holds the readings of a wait, a fix round and a gate retry as
// named functions, and the words the timeline labels them with (S1211).
func TestDashboardScriptRunTimeline(t *testing.T) {
	for _, want := range []string{
		"function runSteps(", "function runWaits(", "function stepLabel(", `"fix round "`, `"gate retry "`, `"wait "`,
		`["implementer", "architect", "reviewer", "ui", "gate"]`, `"not reported"`, `"running"`, "run-hatch", `id: "run-readout"`,
	} {
		if !strings.Contains(dashboardScript, want) {
			t.Errorf("script lacks %q", want)
		}
	}
}

// A step with no end is running to now only while its run is live; on a run
// that is not live it has no end, so the timeline and the waits leave it out
// (S1291).
func TestDashboardScriptRunStepLive(t *testing.T) {
	for _, want := range []string{
		"function runSteps(id, now, live)", "var running = !r.ended && live;",
		"end: r.ended ? end : running ? Math.max(now, start) : NaN", "runSteps(id, now, record.live === true)",
	} {
		if !strings.Contains(dashboardScript, want) {
			t.Errorf("script lacks %q", want)
		}
	}
}

// A fix round or gate retry label that would run past the timeline's right
// edge goes before its bar, end-anchored, so the last step's label is not
// clipped (UI pass fix, S1211).
func TestDashboardScriptRunTimelineLabelFits(t *testing.T) {
	for _, want := range []string{"bx + w + 3 + s.label.length * charW > right", `{ x: bx - 3, y: y + barH - drop, "text-anchor": "end" }`} {
		if !strings.Contains(dashboardScript, want) {
			t.Errorf("script lacks %q", want)
		}
	}
}

// A run with no state says "no state" in the detail head, not an empty
// field between commas (UI pass fix, S1211).
func TestDashboardScriptRunHeadNoState(t *testing.T) {
	if want := `[record.project, record.item || "no slice", record.state || "no state"].join(", ")`; !strings.Contains(dashboardScript, want) {
		t.Errorf("script lacks %q", want)
	}
}

// A click on a run with no dash_record row clears it and says so in the Runs
// section, focused so it scrolls into view (UI pass fix, S1211).
func TestDashboardScriptRunMissingNotice(t *testing.T) {
	// A page with no records has no detail panel; its Runs in progress
	// buttons still get the notice.
	for _, want := range []string{`" has no record on this page yet."`, `missingRun = id;`, `missingRun = "";`, `id: "run-notice"`, `role: "status"`, "notice.focus()",
		"var record = id && detail ? "} {
		if !strings.Contains(dashboardScript, want) {
			t.Errorf("script lacks %q", want)
		}
	}
}

// A project filter that leaves out the chosen run's project closes the run
// detail and clears run from the view state, checked after the record lookup
// and before the panel is emptied (S1290).
func TestDashboardScriptRunDetailClosesForOtherProject(t *testing.T) {
	check := "if (record && state.project && record.project !== state.project) {"
	at := strings.Index(dashboardScript, check)
	if at < 0 {
		t.Fatalf("script lacks %q", check)
	}
	if lookup := strings.Index(dashboardScript, "var record = id && detail ? "); lookup < 0 || lookup > at {
		t.Errorf("record lookup at %d, want before the project check at %d", lookup, at)
	}
	if clear := strings.Index(dashboardScript, `detail.textContent = "";`); clear < 0 || clear < at {
		t.Errorf("panel clear at %d, want after the project check at %d", clear, at)
	}
	// The S1289 drawnRun check must not keep a hidden run's panel open.
	if same := strings.Index(dashboardScript, "id === drawnRun"); same < 0 || same < at {
		t.Errorf("drawnRun check at %d, want after the project check at %d", same, at)
	}
}

func TestDashboardPageRunsEmpty(t *testing.T) {
	in, now := dashboardFixture()
	section := runsSection(t, dashboardPage(t, in, now, false))
	if section != "<h2>Runs</h2><p>No runs recorded.</p>" {
		t.Errorf("empty runs section = %q, want the heading and No runs recorded.", section)
	}
}

// phoneBlock is the narrow-screen rule the relay report pages end their style
// block with (S1500).
const phoneBlock = "@media (max-width:600px){body{padding:12px}section{padding:14px}.number{font-size:28px}.opt{display:none}table{font-size:13px}th,td{padding:8px 3px}svg text{font-size:22px}section svg{overflow:visible}}"

// dashPhoneBlock is the narrow-screen rule each dashboard page's style block
// ends with: phoneBlock plus the nw class and the 80 px Role or Day column of
// a table that holds nw cells, so a table-layout fixed table does not paint
// nw text into the next cell (S1536).
const dashPhoneBlock = "@media (max-width:600px){body{padding:12px}section{padding:14px}.number{font-size:28px}.opt{display:none}.nw{white-space:nowrap}table:has(.nw) th:first-child{width:80px}table{font-size:13px}th,td{padding:8px 3px}svg text{font-size:22px}section svg{overflow:visible}}"

// checkPhoneBlock checks that page holds one media rule, block, at the end of
// its style block, where it overrides the wide rules.
func checkPhoneBlock(t *testing.T, name, page, block string) {
	t.Helper()
	if n := strings.Count(page, "@media"); n != 1 {
		t.Errorf("%s page has %d @media blocks, want 1", name, n)
	}
	if !strings.Contains(page, "\n"+block+"\n</style>") {
		t.Errorf("%s page: the style block does not end with %q", name, block)
	}
}

// optColumns returns, for each table of markup with a hidden column, the
// section heading and the names of the columns whose header carries opt
// (S1500). Each cell must carry opt and num as its header does, and no element
// outside those columns may carry opt, but the weekday spans of the 7-day grid
// (S1505).
func optColumns(t *testing.T, name, markup string) map[string][]string {
	t.Helper()
	classes := func(attrs string) (opt, num bool) {
		m := regexp.MustCompile(`class="([^"]*)"`).FindStringSubmatch(attrs)
		if m == nil {
			return false, false
		}
		f := strings.Fields(m[1])
		return slices.Contains(f, "opt"), slices.Contains(f, "num")
	}
	got := map[string][]string{}
	inCells := 0
	for _, at := range regexp.MustCompile(`(?s)<table[^>]*>.*?</table>`).FindAllStringIndex(markup, -1) {
		heads := regexp.MustCompile(`<h2>([^<]*)</h2>`).FindAllStringSubmatch(markup[:at[0]], -1)
		heading := heads[len(heads)-1][1]
		var opts, nums []bool
		var names []string
		hidden, bodyRows := false, 0
		for r, row := range regexp.MustCompile(`(?s)<tr[^>]*>(.*?)</tr>`).FindAllStringSubmatch(markup[at[0]:at[1]], -1) {
			cells := regexp.MustCompile(`(?s)<t[dh](\s[^>]*)?>(.*?)</t[dh]>`).FindAllStringSubmatch(row[1], -1)
			if r > 0 {
				bodyRows++
				if len(cells) != len(opts) {
					t.Errorf("%s %s: row has %d cells, header %d: %s", name, heading, len(cells), len(opts), row[1])
					continue
				}
			}
			for i, c := range cells {
				opt, num := classes(c[1])
				if opt {
					inCells++
				}
				if r == 0 {
					opts, nums = append(opts, opt), append(nums, num)
					if opt {
						hidden = true
						names = append(names, regexp.MustCompile(`<[^>]*>`).ReplaceAllString(c[2], ""))
					}
				} else if opt != opts[i] || num != nums[i] {
					t.Errorf("%s %s: column %d cell %q has opt=%t num=%t, header opt=%t num=%t", name, heading, i, c[0], opt, num, opts[i], nums[i])
				}
			}
		}
		if hidden {
			got[heading] = names
			if bodyRows == 0 {
				t.Errorf("%s %s: no body row to check", name, heading)
			}
		}
	}
	all := 0
	weekdays := regexp.MustCompile(`<tspan class="opt"> (?:Mon|Tue|Wed|Thu|Fri|Sat|Sun)</tspan>`)
	for _, m := range regexp.MustCompile(`\sclass="[^"]*"`).FindAllString(weekdays.ReplaceAllString(markup, ""), -1) {
		if opt, _ := classes(m); opt {
			all++
		}
	}
	if all != inCells {
		t.Errorf("%s page: %d elements carry opt, %d of them table cells", name, all, inCells)
	}
	return got
}

func TestDashboardPagePhoneLayout(t *testing.T) {
	in, now := dashboardHistoryFixture()
	for name, page := range map[string]string{
		"interactive": dashboardPage(t, in, now, false),
		"live":        dashboardPage(t, in, now, true),
		"static":      staticPage(t, BuildDashboard(in, now)),
	} {
		checkPhoneBlock(t, name, page, dashPhoneBlock)
	}
}

func TestDashboardPageOptionalColumns(t *testing.T) {
	in, now := dashboardHistoryFixture()
	for name, tc := range map[string]struct {
		page string
		runs []string
	}{
		"interactive": {dashboardPage(t, in, now, false), []string{"Run", "Started", "Steps", "Gate runs", "Tokens", "Cost"}},
		"live":        {dashboardPage(t, in, now, true), []string{"Run", "Started", "Steps", "Gate runs", "Tokens", "Cost"}},
		"static":      {staticPage(t, BuildDashboard(in, now)), []string{"Gate runs", "Cost"}},
	} {
		markup, _, _ := dashboardDataCut(tc.page)
		want := map[string][]string{
			"Runs in progress": {"Stage", "Run"},
			"Roles and models": {"Vendor", "Tokens", "Cost", "Hours"},
			"Trends":           {"Tokens", "Cost"},
			"Runs":             tc.runs,
			"Usage by vendor and model, last 24 hours": {"Running", "OK", "Tokens", "Cost", "Role time"},
		}
		if got := optColumns(t, name, markup); !reflect.DeepEqual(got, want) {
			t.Errorf("%s page hides %v, want %v", name, got, want)
		}
	}
}

// The Day cell of the Trends day table and the Role cell of Roles and models
// keep one line on a phone, so each page marks them nw, and only table cells
// carry nw (S1536).
func TestDashboardPageNowrapCells(t *testing.T) {
	in, now := dashboardHistoryFixture()
	for name, page := range map[string]string{
		"interactive": dashboardPage(t, in, now, false),
		"live":        dashboardPage(t, in, now, true),
		"static":      staticPage(t, BuildDashboard(in, now)),
	} {
		for _, want := range []string{`<td class="nw">2026-11-24</td>`, `<td class="nw">implementer</td>`} {
			if !strings.Contains(page, want) {
				t.Errorf("%s page lacks %q", name, want)
			}
		}
		for _, m := range regexp.MustCompile(`<([a-z0-9]+)[^>]*class="nw"`).FindAllStringSubmatch(page, -1) {
			if m[1] != "td" {
				t.Errorf("%s page: a %s element carries nw, want only td cells", name, m[1])
			}
		}
	}
}

// A phone hides the Run column, so the Slice cell of a run opens its detail
// too; a run with no slice keeps a plain cell (S1500, adj 1046).
func TestDashboardPageSliceButton(t *testing.T) {
	in, now := dashboardHistoryFixture()
	// r10 is a live run with a record and no slice.
	at := now.Add(-time.Minute)
	in.Projects[1].Runs = append(in.Projects[1].Runs, source.EngineRun{ID: "r10", State: runrec.StateImplement, CreatedAt: at, UpdatedAt: at})
	in.Records = append(in.Records, runrec.Record{ID: "r10", Project: "beta", State: runrec.StateImplement, CreatedAt: at, UpdatedAt: at})
	for name, live := range map[string]bool{"interactive": false, "live": true} {
		page := dashboardPage(t, in, now, live)
		markup, _, _ := dashboardDataCut(page)
		running, runs := pageSection(t, markup, "<h2>Runs in progress</h2>"), runsSection(t, page)
		for _, tc := range []struct{ section, text, want string }{
			{"Runs in progress", running, `<tr data-project="alpha"><td>alpha</td><td><button type="button" class="run" data-run="r1">S1</button></td>`},
			{"Runs in progress", running, `<tr data-project="beta"><td>beta</td><td></td>`},
			{"Runs", runs, `<tr data-project="alpha"><td>alpha</td><td><button type="button" class="run" data-run="r5">S5</button></td>`},
			{"Runs", runs, `<tr data-project="beta"><td>beta</td><td></td><td class="opt"><button type="button" class="run" data-run="r10">r10</button></td>`},
		} {
			if !strings.Contains(tc.text, tc.want) {
				t.Errorf("%s page: %s lacks %q:\n%s", name, tc.section, tc.want, tc.text)
			}
		}
	}
}

// drawRuns draws the Slice cell as the server does (S1500, adj 1046).
func TestDashboardScriptSliceButton(t *testing.T) {
	body := scriptBlock(t, "function drawRuns() {", "\n  }\n")
	if cells := cellList(t, body); len(cells) < 2 || cells[1] != "sliceCell" {
		t.Errorf("drawRuns column 1 is not the slice cell: %q", cells)
	}
	if want := "if (r.item) { sliceCell.appendChild(runButton(r.run, r.item)); }"; !strings.Contains(body, want) {
		t.Errorf("drawRuns lacks %q", want)
	}
	if strings.Contains(body, "sliceCell.className") || strings.Contains(body, "sliceCell.classList") {
		t.Errorf("drawRuns gives the slice cell a class:\n%s", body)
	}
	button := scriptBlock(t, "function runButton(id, text) {", "\n  }\n")
	for _, want := range []string{`button.setAttribute("data-run", id);`, "button.textContent = text || id;"} {
		if !strings.Contains(button, want) {
			t.Errorf("runButton lacks %q", want)
		}
	}
}

// On a phone chart text is 22 units, so the script gives the timeline and day
// labels more room, and draws again when the width crosses 600 px (S1500).
func TestDashboardScriptNarrowLabels(t *testing.T) {
	for _, want := range []string{
		`var phone = window.matchMedia ? window.matchMedia("(max-width:600px)") : null;`,
		"function narrow() { return Boolean(phone && phone.matches); }",
	} {
		if !strings.Contains(dashboardScript, want) {
			t.Errorf("script lacks %q", want)
		}
	}
	days := scriptBlock(t, "function dayLabels(", "\n  }\n")
	for _, want := range []string{"var gap = narrow() ? 96 : 48;", "x - lastX >= gap && endX - x >= gap"} {
		if !strings.Contains(days, want) {
			t.Errorf("dayLabels lacks %q", want)
		}
	}
	timeline := scriptBlock(t, "function drawTimeline(", "\n  }\n")
	for _, want := range []string{
		"var charW = narrow() ? 12 : 6, drop = narrow() ? 0 : 4;",
		"w >= text.length * charW + 6",
		"w >= label.length * charW + 6",
		`x: bx + 3, y: y + barH - drop }`,
		`x: bx + w + 3, y: y + barH - drop }`,
	} {
		if !strings.Contains(timeline, want) {
			t.Errorf("drawTimeline lacks %q", want)
		}
	}
	change := scriptBlock(t, `phone.addEventListener("change", function () {`, "});")
	if clear, draw := strings.Index(change, `drawnRun = "";`), strings.Index(change, "render();"); clear < 0 || draw < clear {
		t.Errorf("the width change does not clear drawnRun and then render:\n%s", change)
	}
}

// scriptBlock returns the script text between the first open and the next
// end, or "" with a test error when the script lacks either.
func scriptBlock(t *testing.T, open, end string) string {
	t.Helper()
	_, rest, ok := strings.Cut(dashboardScript, open)
	block, _, ok2 := strings.Cut(rest, end)
	if !ok || !ok2 {
		t.Errorf("script lacks %q followed by %q", open, end)
		return ""
	}
	return block
}

// cellList splits the array of cells a draw function appends to a row at its
// top-level commas.
func cellList(t *testing.T, body string) []string {
	t.Helper()
	_, rest, ok := strings.Cut(body, "\n      [\n")
	list, _, ok2 := strings.Cut(rest, "].forEach(function (td)")
	if !ok || !ok2 {
		t.Fatalf("no cell list in:\n%s", body)
	}
	var cells []string
	depth, start, quoted := 0, 0, false
	for i, c := range list {
		switch {
		case c == '"':
			quoted = !quoted
		case quoted:
		case c == '(' || c == '[':
			depth++
		case c == ')' || c == ']':
			depth--
		case c == ',' && depth == 0:
			cells = append(cells, strings.TrimSpace(list[start:i]))
			start = i + 1
		}
	}
	return append(cells, strings.TrimSpace(list[start:]))
}

// The cells the script draws are hidden in the same columns as the cells of
// the server-rendered tables, and the run detail Steps table hides Vendor,
// Tokens, Cost, Started and Ended (S1500, owner decision 2026-12-07).
func TestDashboardScriptOptionalColumns(t *testing.T) {
	for _, tc := range []struct {
		draw    string
		columns int
		opt     []int
	}{
		{"drawRuns", 11, []int{2, 4, 6, 8, 9, 10}},
		{"drawModels", 9, []int{1, 6, 7, 8}},
	} {
		body := scriptBlock(t, "function "+tc.draw+"() {", "\n  }\n")
		cells := cellList(t, body)
		if len(cells) != tc.columns {
			t.Fatalf("%s draws %d cells, want %d: %q", tc.draw, len(cells), tc.columns, cells)
		}
		for i, cell := range cells {
			calls, opts := strings.Count(cell, "modelCell("), strings.Count(cell, `"opt"`)
			switch {
			case !slices.Contains(tc.opt, i):
				if opts != 0 || cell == "runCell" && strings.Contains(body, `runCell.className = "opt"`) {
					t.Errorf("%s column %d is opt: %s", tc.draw, i, cell)
				}
			case cell == "runCell":
				if !strings.Contains(body, `runCell.className = "opt";`) {
					t.Errorf("%s: the run cell is not opt", tc.draw)
				}
			case calls == 0 || opts != calls:
				t.Errorf("%s column %d: %d of %d cells are opt: %s", tc.draw, i, opts, calls, cell)
			}
		}
		if tc.draw == "drawModels" && cells[0] != `modelCell(s.role, false, null, "nw")` {
			t.Errorf("drawModels column 0 is %s, want the nw Role cell", cells[0])
		}
	}

	for _, fn := range []string{"function modelCell(text, num, sort, opt) {", "function cellText(tr, text, num, warn, opt) {"} {
		if body := scriptBlock(t, fn, "\n  }\n"); !strings.Contains(body, "if (opt) { td.classList.add(opt); }") {
			t.Errorf("%s does not add the opt class:\n%s", fn, body)
		}
	}

	head := `[["Role", ""], ["Vendor", "opt"], ["Model", ""], ["Round", "num"], ["Exit", ""], ["Tokens", "num opt"], ["Cost", "num opt"], ["Started", "opt"], ["Ended", "opt"], ["Time", "num"]].forEach(function (col) {`
	if !strings.Contains(dashboardScript, head) {
		t.Errorf("script lacks the Steps header %q", head)
	}
	if want := `element(headRow, "th", col[0], col[1] ? { class: col[1] } : {});`; !strings.Contains(dashboardScript, want) {
		t.Errorf("script lacks %q", want)
	}
	var cells []string
	for _, line := range strings.Split(scriptBlock(t, "steps.forEach(function (s) {\n        var tr", "\n      });\n"), "\n") {
		if line = strings.TrimSpace(line); strings.HasPrefix(line, "cellText(tr, ") {
			cells = append(cells, line)
		}
	}
	if len(cells) != 10 {
		t.Fatalf("a Steps row draws %d cells, want 10: %q", len(cells), cells)
	}
	for i, cell := range cells {
		if got, want := strings.HasSuffix(cell, `, "opt");`), slices.Contains([]int{1, 5, 6, 7, 8}, i); got != want {
			t.Errorf("Steps column %d: opt = %t, want %t: %s", i, got, want, cell)
		}
	}
}
