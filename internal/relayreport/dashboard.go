// SPDX-License-Identifier: GPL-3.0-or-later

package relayreport

import (
	"bytes"
	_ "embed"
	"encoding/json"
	"fmt"
	"html/template"
	"io"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/squalor-xyz/ork/internal/runrec"
	"github.com/squalor-xyz/ork/internal/source"
)

// DashboardNeed is one item of a project that needs the owner (S1100,
// *proposed*). The caller fills Kind "decision", "held slice" or "spec
// question"; the builder adds Kind "run" for each run that waits on the owner.
type DashboardNeed struct {
	Kind, ID, Title string
}

// DashboardProject is one registered project as the all-projects dashboard
// reads it: the registry's cap (0 means unset) and the daemon status's
// needs-you count, runs and needs (S1100, *proposed*; adj 925).
type DashboardProject struct {
	Name        string
	Cap         int
	NeedsYou    int
	Unavailable bool
	Runs        []source.EngineRun
	Needs       []DashboardNeed
}

// DashboardInput is what the all-projects dashboard is built from (S1100,
// *proposed*). A non-empty LiveError says the daemon status could not be
// read: Projects then hold only Name and Cap, and the page says the live
// parts are not known. VendorsOut is the daemon status's vendors out and
// Records every project's run records, the sources of the vendor rows (S1102;
// adj 926 decided the scope, the row shape is *proposed*).
type DashboardInput struct {
	Projects   []DashboardProject
	GlobalCap  int
	LiveError  string
	VendorsOut []source.VendorOut
	Records    []runrec.Record
}

// dashboardTextRunes is how many runes a wait or a run need title keeps.
const dashboardTextRunes = 140

// BuildDashboard lays out the all-projects dashboard as flat rows in the
// report shape of adj 827 (S1100, *proposed*; adj 924, 925, 926). It counts
// as ork status does: a run is in progress when its Section is SectionRunning,
// a SectionNeeds run is a need, hidden runs are not listed, and the needs-you
// total sums the daemon's own NeedsYou counts. A landing is a committed run
// updated within the 24 hours before now; hours are read in now's location.
func BuildDashboard(in DashboardInput, now time.Time) Report {
	loc := now.Location()
	var running, needsYou, landedTotal, active int
	var projectRows, runRows, needRows, landedRows []map[string]any
	type bucket struct {
		hour    time.Time
		project string
		count   int
	}
	var buckets []*bucket
	for _, p := range in.Projects {
		var pRunning, pLanded int
		var runNeeds []map[string]any
		for _, run := range p.Runs {
			updated := run.UpdatedAt
			if updated.IsZero() {
				updated = run.CreatedAt
			}
			if run.State == runrec.StateCommitted && !run.UpdatedAt.After(now) && run.UpdatedAt.After(now.Add(-24*time.Hour)) {
				pLanded++
				at := run.UpdatedAt.In(loc)
				landedRows = append(landedRows, map[string]any{"kind": "dash_landed", "key": "landed:" + run.ID, "project": p.Name, "item": run.Item, "run": run.ID, "at": at.Format(time.RFC3339)})
				hour := dashboardHour(at)
				i := slices.IndexFunc(buckets, func(b *bucket) bool { return b.hour.Equal(hour) && b.project == p.Name })
				if i < 0 {
					buckets = append(buckets, &bucket{hour: hour, project: p.Name})
					i = len(buckets) - 1
				}
				buckets[i].count++
			}
			section := run.Section(p.Runs)
			if section == source.SectionHidden {
				continue
			}
			name := "running"
			if section == source.SectionRunning {
				pRunning++
			} else {
				name = "needs"
				title := fmt.Sprintf("run %s %s", run.ID, run.State)
				if run.Wait != "" {
					title += ": " + run.Wait
				}
				runNeeds = append(runNeeds, dashboardNeedRow(p.Name, DashboardNeed{Kind: "run", ID: run.Item, Title: cutRunes(title, dashboardTextRunes)}))
			}
			runRows = append(runRows, map[string]any{"kind": "dash_run", "key": "run:" + run.ID, "project": p.Name, "item": run.Item, "run": run.ID, "state": run.State, "section": name,
				"updated": updated.In(loc).Format(time.RFC3339), "minutes": minutesSince(updated, now), "doing": dashboardDoing(run.Roles), "wait": cutRunes(run.Wait, dashboardTextRunes)})
		}
		for _, need := range p.Needs {
			needRows = append(needRows, dashboardNeedRow(p.Name, need))
		}
		needRows = append(needRows, runNeeds...)
		running += pRunning
		needsYou += p.NeedsYou
		landedTotal += pLanded
		if pRunning > 0 {
			active++
		}
		projectRows = append(projectRows, map[string]any{"kind": "dash_project", "key": "project:" + p.Name, "project": p.Name, "running": pRunning, "cap": p.Cap,
			"over_cap": p.Cap > 0 && pRunning > p.Cap, "needs_you": p.NeedsYou, "landed_24h": pLanded, "unavailable": p.Unavailable})
	}
	slices.SortStableFunc(buckets, func(a, b *bucket) int {
		if c := a.hour.Compare(b.hour); c != 0 {
			return c
		}
		return strings.Compare(a.project, b.project)
	})
	at := now.UTC().Format(time.RFC3339)
	rows := []map[string]any{{"kind": "dash_totals", "key": "totals", "running": running, "needs_you": needsYou, "landed_24h": landedTotal, "active_projects": active,
		"projects": len(in.Projects), "global_cap": in.GlobalCap, "live_error": in.LiveError, "now": now.Format(time.RFC3339), "zone": now.Format("MST")}}
	rows = append(rows, projectRows...)
	rows = append(rows, runRows...)
	rows = append(rows, needRows...)
	rows = append(rows, landedRows...)
	for _, b := range buckets {
		hour := b.hour.Format(time.RFC3339)
		rows = append(rows, map[string]any{"kind": "dash_hour", "key": "hour:" + hour + ":" + b.project, "hour": hour, "project": b.project, "count": b.count})
	}
	return Report{Version: 1, GeneratedAt: at, Project: "", Rows: append(rows, dashboardVendorRows(in, now)...)}
}

// dashboardVendorRows are the vendor rows of the web dashboard (S1102; adj
// 926 decided the scope, the row shape is *proposed*): the outage and outage_axis rows of every project's
// records together, so a failure window spans projects; one dash_vendor row per
// vendor that is out, ended a role in the 24 hours before now or runs one now;
// and one dash_usage row per vendor and model that ended a role in those 24
// hours or runs one now. A role runs now when a status run holds it with a zero
// end.
func dashboardVendorRows(in DashboardInput, now time.Time) []map[string]any {
	loc := now.Location()
	outages := outageRows(in.Records, now)
	type usage struct {
		vendor, model                          string
		running, attempts, ok, failed, credits int
		tokens                                 int
		cost                                   float64
		costKnown                              bool
		spent                                  time.Duration
		projects                               map[string]bool
	}
	seen := map[string]bool{}
	usages := map[[2]string]*usage{}
	use := func(vendor, model string) *usage {
		seen[vendor] = true
		key := [2]string{vendor, model}
		if usages[key] == nil {
			usages[key] = &usage{vendor: vendor, model: model, projects: map[string]bool{}}
		}
		return usages[key]
	}
	for _, rec := range in.Records {
		for _, role := range rec.Roles {
			if !inReportWindow(role.EndedAt, now) {
				continue
			}
			u := use(role.Vendor, role.Model)
			u.attempts++
			switch {
			case role.Exit == "ok":
				u.ok++
			case failedExit(role.Exit):
				u.failed++
			}
			if role.Exit == "out_of_credits" {
				u.credits++
			}
			u.tokens += role.Tokens
			u.cost += role.CostUSD
			u.costKnown = u.costKnown || role.CostUSD > 0
			u.spent += role.EndedAt.Sub(role.StartedAt)
			u.projects[rec.Project] = true
		}
	}
	for _, p := range in.Projects {
		for _, run := range p.Runs {
			for _, role := range run.Roles {
				if role.EndedAt.IsZero() {
					use(role.Vendor, role.Model).running++
				}
			}
		}
	}
	out := map[string]source.VendorOut{}
	for _, v := range in.VendorsOut {
		seen[v.Vendor] = true
		out[v.Vendor] = v
	}
	rows := slices.Clone(outages)
	for _, vendor := range slices.Sorted(maps.Keys(seen)) {
		windows, last := 0, ""
		for _, o := range outages {
			if o["kind"] == "outage" && o["vendor"] == vendor {
				windows++
				last = o["end"].(string)
			}
		}
		row := map[string]any{"kind": "dash_vendor", "key": "vendor:" + vendor, "vendor": vendor, "out": false, "reason": "", "since": "", "until": "", "sentence": "", "windows": windows, "last_failure": last}
		if v, ok := out[vendor]; ok {
			row["out"], row["reason"], row["since"], row["sentence"] = true, v.Reason, v.Since.In(loc).Format(time.RFC3339), v.SentenceAt(now)
			if !v.Until.IsZero() {
				row["until"] = v.Until.In(loc).Format(time.RFC3339)
			}
		}
		rows = append(rows, row)
	}
	keys := slices.SortedFunc(maps.Keys(usages), func(a, b [2]string) int {
		if c := strings.Compare(a[0], b[0]); c != 0 {
			return c
		}
		return strings.Compare(a[1], b[1])
	})
	for _, key := range keys {
		u := usages[key]
		rows = append(rows, map[string]any{"kind": "dash_usage", "key": "usage:" + u.vendor + ":" + u.model, "vendor": u.vendor, "model": u.model, "running": u.running,
			"attempts": u.attempts, "ok": u.ok, "failed": u.failed, "out_of_credits": u.credits, "tokens": u.tokens, "cost_usd": u.cost, "cost_known": u.costKnown,
			"role_minutes": int(u.spent.Minutes()), "projects": len(u.projects)})
	}
	return rows
}

// dashboardHour is t truncated to its hour in its own location.
func dashboardHour(t time.Time) time.Time {
	return time.Date(t.Year(), t.Month(), t.Day(), t.Hour(), 0, 0, 0, t.Location())
}

// dashboardNeedRow is the dash_need row of one need of project. The need's
// kind is the type field, since kind names the row kind.
func dashboardNeedRow(project string, need DashboardNeed) map[string]any {
	return map[string]any{"kind": "dash_need", "key": "need:" + project + ":" + need.Kind + ":" + need.ID, "project": project, "type": need.Kind, "id": need.ID, "title": need.Title}
}

// dashboardDoing is the role, vendor and model of the last role that has not
// ended, space-joined, or "" when every role has ended.
func dashboardDoing(roles []source.EngineRole) string {
	for i := len(roles) - 1; i >= 0; i-- {
		if r := roles[i]; r.EndedAt.IsZero() {
			var parts []string
			for _, part := range []string{r.Role, r.Vendor, r.Model} {
				if part != "" {
					parts = append(parts, part)
				}
			}
			return strings.Join(parts, " ")
		}
	}
	return ""
}

//go:embed dashboard.html
var dashboardHTML string

// dashboardStaleMinutes is the age past which a run in progress is marked stale.
const dashboardStaleMinutes = 30

// dashboardPalette is how many fills the landings chart cycles through.
const dashboardPalette = 8

// dashViewRow is the typed view of the dash_* rows the page reads.
type dashViewRow struct {
	Kind, Key, Project, Item, Run, State, Section, Updated, Doing, Wait string
	Type, ID, Title, At, Hour, Now, Zone                                string
	LiveError                                                           string `json:"live_error"`
	Running, Cap, Minutes, Count, Projects                              int
	NeedsYou                                                            int  `json:"needs_you"`
	Landed24h                                                           int  `json:"landed_24h"`
	ActiveProjects                                                      int  `json:"active_projects"`
	GlobalCap                                                           int  `json:"global_cap"`
	OverCap                                                             bool `json:"over_cap"`
	Unavailable                                                         bool

	// The dash_vendor, dash_usage and outage fields (S1102).
	Vendor, Model, Sentence, Cause, Start, End string
	Out                                        bool
	Attempts, OK, Failed, Tokens, Exits        int
	OutOfCredits                               int     `json:"out_of_credits"`
	CostUSD                                    float64 `json:"cost_usd"`
	CostKnown                                  bool    `json:"cost_known"`
	RoleMinutes                                int     `json:"role_minutes"`

	Stale      bool     `json:"-"` // a run row older than dashboardStaleMinutes
	WindowText []string `json:"-"` // a dash_vendor row's failure windows, "HH:MM-HH:MM, N exits, CAUSE"
}

// dashRect is one stacked part of a landings bar.
type dashRect struct {
	X, Y, W, H int
	Fill       int
	Title      string
}

// dashBar is one hour of the landings chart. Total is printed above the bar,
// at TopY, so the count does not rest on color alone.
type dashBar struct {
	Label       string // HH:00, shown every sixth hour
	X           int
	Total, TopY int
	Rects       []dashRect
}

// dashLegend is one project of the chart legend.
type dashLegend struct {
	Name string
	Fill int
}

// dashboardView is what the template draws.
type dashboardView struct {
	Report              Report
	Live                bool
	Totals              dashViewRow
	Projects            []dashViewRow
	Idle                int
	Running, Needs      []dashViewRow
	Vendors, Usage      []dashViewRow
	Bars                []dashBar
	Legend              []dashLegend
	ChartW, ChartH, Top int
	Undrawn             int    // landings in an hour before the first bar
	FirstHour           string // the first bar's hour, HH:00
}

const (
	dashBarStep  = 30 // width of one hour, in SVG units
	dashBarWidth = 22
	dashChartH   = 120
	dashLabelH   = 14 // room above the tallest bar for its total
	dashAxisH    = 18
)

// DashboardPage renders the all-projects dashboard page from the dash_* rows of
// r (S1100, *proposed*). live picks the page ork dashboard serves: no meta
// refresh and one inline EventSource on the relative events stream that
// reloads on a report event. The static page refreshes every 30 seconds.
func DashboardPage(r Report, live bool) ([]byte, error) {
	view, err := dashboardViewOf(r, live)
	if err != nil {
		return nil, err
	}
	tmpl, err := template.New("dashboard").Funcs(template.FuncMap{
		// count says n with the singular or the plural phrase: "1 run", "3 runs".
		"count": func(n int, one, many string) string {
			if n == 1 {
				return "1 " + one
			}
			return fmt.Sprintf("%d %s", n, many)
		},
		"usd": func(f float64) string { return fmt.Sprintf("$%.2f", f) },
	}).Parse(dashboardHTML)
	if err != nil {
		return nil, err
	}
	var out bytes.Buffer
	if err := tmpl.Execute(&out, view); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}

// dashboardViewOf decodes only the dash_* rows of r, the way renderPage picks
// its kinds (S961), and lays out the tables and the chart.
func dashboardViewOf(r Report, live bool) (dashboardView, error) {
	view := dashboardView{Report: r, Live: live}
	var picked []map[string]any
	for _, row := range r.Rows {
		if kind, _ := row["kind"].(string); strings.HasPrefix(kind, "dash_") || kind == "outage" {
			picked = append(picked, row)
		}
	}
	data, err := json.Marshal(picked)
	if err != nil {
		return view, err
	}
	var rows []dashViewRow
	if err := json.Unmarshal(data, &rows); err != nil {
		return view, err
	}
	var hours, outages []dashViewRow
	for _, row := range rows {
		switch row.Kind {
		case "dash_totals":
			view.Totals = row
		case "dash_project":
			view.Projects = append(view.Projects, row)
		case "dash_run":
			if row.Section == "running" {
				row.Stale = row.Minutes > dashboardStaleMinutes
				view.Running = append(view.Running, row)
			}
		case "dash_need":
			view.Needs = append(view.Needs, row)
		case "dash_hour":
			hours = append(hours, row)
		case "dash_vendor":
			view.Vendors = append(view.Vendors, row)
		case "dash_usage":
			view.Usage = append(view.Usage, row)
		case "outage":
			outages = append(outages, row)
		}
	}
	if len(outages) > 0 {
		if err := view.windows(outages); err != nil {
			return view, err
		}
	}
	if view.Totals.LiveError == "" {
		shown := view.Projects[:0:0]
		for _, p := range view.Projects {
			if p.Running > 0 || p.NeedsYou > 0 || p.Landed24h > 0 || p.Cap > 0 {
				shown = append(shown, p)
			}
		}
		view.Idle = len(view.Projects) - len(shown)
		view.Projects = shown
	}
	if len(hours) > 0 {
		if err := view.chart(hours); err != nil {
			return view, err
		}
	}
	return view, nil
}

// windows sets each vendor row's failure windows from the outage rows, as
// "HH:MM-HH:MM, N exits, CAUSE" in the zone of the totals row's now (S1102).
func (v *dashboardView) windows(outages []dashViewRow) error {
	now, err := time.Parse(time.RFC3339, v.Totals.Now)
	if err != nil {
		return fmt.Errorf("dashboard totals now: %w", err)
	}
	for _, o := range outages {
		var at [2]time.Time
		for i, text := range []string{o.Start, o.End} {
			if at[i], err = time.Parse(time.RFC3339, text); err != nil {
				return fmt.Errorf("dashboard outage %q: %w", o.Key, err)
			}
		}
		exits := fmt.Sprintf("%d exits", o.Exits)
		if o.Exits == 1 {
			exits = "1 exit"
		}
		text := fmt.Sprintf("%s-%s, %s, %s", at[0].In(now.Location()).Format("15:04"), at[1].In(now.Location()).Format("15:04"), exits, o.Cause)
		for i := range v.Vendors {
			if v.Vendors[i].Vendor == o.Vendor {
				v.Vendors[i].WindowText = append(v.Vendors[i].WindowText, text)
			}
		}
	}
	return nil
}

// chart lays out 24 stacked bars for the 24 hours that end at the hour of the
// totals row's now, one fill per project in name order. Hours match by
// instant, so an offset change inside the 24 hours does not drop a bucket.
func (v *dashboardView) chart(hours []dashViewRow) error {
	now, err := time.Parse(time.RFC3339, v.Totals.Now)
	if err != nil {
		return fmt.Errorf("dashboard totals now: %w", err)
	}
	counts := map[int64]map[string]int{}
	for _, h := range hours {
		at, err := time.Parse(time.RFC3339, h.Hour)
		if err != nil {
			return fmt.Errorf("dashboard hour %q: %w", h.Hour, err)
		}
		if counts[at.Unix()] == nil {
			counts[at.Unix()] = map[string]int{}
		}
		counts[at.Unix()][h.Project] += h.Count
		v.Undrawn += h.Count
	}
	last := dashboardHour(now)
	starts := make([]time.Time, 24)
	for i := range starts {
		starts[i] = last.Add(time.Duration(i-23) * time.Hour)
	}
	// The chart's projects, in name order, each with its fill; the tallest bar
	// sets the scale. A landing of the 24 hours before now can fall in the hour
	// before the first bar; it stays in Undrawn.
	var order []string
	peak := 1
	for _, start := range starts {
		total := 0
		for project, n := range counts[start.Unix()] {
			total += n
			if !slices.Contains(order, project) {
				order = append(order, project)
			}
		}
		v.Undrawn -= total
		peak = max(peak, total)
	}
	v.FirstHour = starts[0].Format("15:00")
	slices.Sort(order)
	fills := map[string]int{}
	for i, project := range order {
		fills[project] = i % dashboardPalette
		v.Legend = append(v.Legend, dashLegend{Name: project, Fill: i % dashboardPalette})
	}
	v.ChartW, v.ChartH, v.Top = 24*dashBarStep, dashChartH+dashAxisH, dashChartH
	for i, start := range starts {
		bar := dashBar{X: i * dashBarStep, TopY: dashChartH}
		if start.Hour()%6 == 0 {
			bar.Label = start.Format("15:00")
		}
		for _, project := range order {
			n := counts[start.Unix()][project]
			if n == 0 {
				continue
			}
			h := max(1, n*(dashChartH-dashLabelH)/peak)
			bar.TopY -= h
			bar.Total += n
			bar.Rects = append(bar.Rects, dashRect{X: bar.X, Y: bar.TopY, W: dashBarWidth, H: h, Fill: fills[project], Title: fmt.Sprintf("%s: %d landed, %s", project, n, start.Format("15:00"))})
		}
		v.Bars = append(v.Bars, bar)
	}
	return nil
}

// WriteDashboard writes dashboard.json (indented, with a trailing newline) and
// the static dashboard.html into dir, each through a temporary file and a
// rename, and returns their paths in that order (S1100, *proposed*).
func WriteDashboard(dir string, r Report) ([]string, error) {
	data, err := json.MarshalIndent(r, "", "  ")
	if err != nil {
		return nil, err
	}
	data = append(data, '\n')
	page, err := DashboardPage(r, false)
	if err != nil {
		return nil, err
	}
	if err := os.MkdirAll(dir, 0700); err != nil {
		return nil, err
	}
	var paths []string
	for _, file := range []struct {
		name string
		data []byte
	}{{"dashboard.json", data}, {"dashboard.html", page}} {
		path := filepath.Join(dir, file.name)
		if err := atomicReportWrite(path, func(w io.Writer) error { _, err := w.Write(file.data); return err }); err != nil {
			return paths, err
		}
		paths = append(paths, path)
	}
	return paths, nil
}
