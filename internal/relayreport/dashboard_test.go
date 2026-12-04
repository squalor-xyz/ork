// SPDX-License-Identifier: GPL-3.0-or-later

package relayreport

import (
	"encoding/json"
	"fmt"
	"html/template"
	"os"
	"path/filepath"
	"reflect"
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
	if !strings.Contains(static, `<meta http-equiv="refresh" content="30">`) || strings.Contains(static, "EventSource") {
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
			"<td>alpha</td>", "<td>beta</td>", "<td>unset</td>", "3 over cap",
			"<td>implementer codex gpt-5</td>", "40 stale", "<td>#12</td>", "design.x: Choose X", "run r4 paused: owner question", "Edit launcher",
			"<svg", "<title>alpha: 1 landed, 13:00</title>", "<title>beta: 1 landed, 15:00</title>", "Times in EST.",
		} {
			if !strings.Contains(page, want) {
				t.Errorf("%s page lacks %q", name, want)
			}
		}
		for _, unwanted := range []string{"4 stale", "idle projects not shown", "Not known", "earlier landing"} {
			if strings.Contains(page, unwanted) {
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
	if strings.Contains(page, "<td>gamma</td>") || strings.Contains(page, "<td>delta</td>") {
		t.Error("idle projects are listed")
	}
	if !strings.Contains(page, "2 idle projects not shown") {
		t.Error("page lacks the idle count line")
	}
}

func TestDashboardPageNoLandings(t *testing.T) {
	in, now := dashboardFixture()
	page := dashboardPage(t, in, now.Add(48*time.Hour), false)
	if !strings.Contains(page, "No landings in the last 24 hours.") || strings.Contains(page, "<svg") {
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
	if strings.Contains(page, "No landings in the last 24 hours.") || strings.Contains(page, "<rect") {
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
	if want := "<p>Not known: runs in progress, items that need you and runs landed in the last 24 hours across 2 projects.</p>"; !strings.Contains(page, want) {
		t.Errorf("page lacks the live error lede %q", want)
	}
	for _, unwanted := range []string{"runs landed in the last 24 hours.</p>\n", "No landings in the last 24 hours.", "<svg", `<div class="number">0</div>`} {
		if strings.Contains(page, unwanted) {
			t.Errorf("page holds %q under a live error", unwanted)
		}
	}
	projects := pageSection(t, page, "<h2>Projects</h2>")
	for _, want := range []string{
		"<tr><td>alpha</td><td>Not known</td><td>2</td><td>Not known</td><td>Not known</td></tr>",
		"<tr><td>beta</td><td>Not known</td><td>unset</td><td>Not known</td><td>Not known</td></tr>",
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
		"<td>codex</td><td>gpt-5</td><td>1</td><td>4 attempts</td><td>1</td><td>3</td><td>1</td><td>1000</td><td>$0.50</td><td>40 min</td>",
		"<td>claude</td><td>opus</td><td>0</td><td>1 attempt</td><td>1</td><td>0</td><td>0</td><td>200</td><td>not reported</td><td>10 min</td>",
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
	if want := "<td>codex</td><td>gpt-5</td><td>Not known</td><td>4 attempts</td>"; !strings.Contains(usage, want) {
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
