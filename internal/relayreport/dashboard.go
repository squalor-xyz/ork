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
	"math"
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
// adj 926 decided the scope, the row shape is *proposed*). Slots is the daemon
// status's slots, nil when it sent none (S1503, *proposed*; adj 1034).
type DashboardInput struct {
	Projects   []DashboardProject
	GlobalCap  int
	LiveError  string
	VendorsOut []source.VendorOut
	Records    []runrec.Record
	Slots      *SlotUse
}

// SlotUse is the cloud and local slots in use and their caps, as the daemon
// counts them. relayreport does not import the daemon, so it has its own.
type SlotUse struct {
	CloudUsed, CloudCap, LocalUsed, LocalCap int
}

// dashboardTextRunes is how many runes a wait or a run need title keeps.
const dashboardTextRunes = 140

// BuildDashboard lays out the all-projects dashboard as flat rows in the
// report shape of adj 827 (S1100, *proposed*; adj 924, 925, 926). It counts
// as ork status does: a run is in progress when its Section is SectionRunning,
// a SectionNeeds run is a need, hidden runs are not listed, and the needs-you
// total sums the daemon's own NeedsYou counts. A landing is a committed run
// updated within the 24 hours before now; hours are read in now's location.
// The dash_week_hour rows count the committed runs of the 168 hours that end
// with the current hour, summed over projects (S1505; adj 1034).
func BuildDashboard(in DashboardInput, now time.Time) Report {
	loc := now.Location()
	weekStart := dashboardWeekStart(now)
	var week []time.Time // the hour of each landing from weekStart on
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
			if in.LiveError == "" && run.State == runrec.StateCommitted && !run.UpdatedAt.After(now) && !run.UpdatedAt.Before(weekStart) {
				week = append(week, dashboardHour(run.UpdatedAt.In(loc)))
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
	if s := in.Slots; s != nil && in.LiveError == "" {
		rows[0]["cloud_used"], rows[0]["cloud_cap"] = s.CloudUsed, s.CloudCap
		rows[0]["local_used"], rows[0]["local_cap"] = s.LocalUsed, s.LocalCap
	}
	rows = append(rows, projectRows...)
	rows = append(rows, runRows...)
	rows = append(rows, needRows...)
	rows = append(rows, landedRows...)
	for _, b := range buckets {
		hour := b.hour.Format(time.RFC3339)
		rows = append(rows, map[string]any{"kind": "dash_hour", "key": "hour:" + hour + ":" + b.project, "hour": hour, "project": b.project, "count": b.count})
	}
	slices.SortFunc(week, time.Time.Compare)
	for i := 0; i < len(week); {
		n := 1
		for i+n < len(week) && week[i+n].Equal(week[i]) {
			n++
		}
		hour := week[i].Format(time.RFC3339)
		rows = append(rows, map[string]any{"kind": "dash_week_hour", "key": "week_hour:" + hour, "hour": hour, "count": n})
		i += n
	}
	rows = append(rows, dashboardVendorRows(in, now)...)
	return Report{Version: 1, GeneratedAt: at, Project: "", Rows: append(rows, dashboardHistoryRows(in, now)...)}
}

// dashboardTime is t as RFC3339 in loc, or "" for the zero time.
func dashboardTime(t time.Time, loc *time.Location) string {
	if t.IsZero() {
		return ""
	}
	return t.In(loc).Format(time.RFC3339)
}

// dashboardHistoryRows are the history rows of the web dashboard's deep dives
// (S1207, *proposed*; adj 946, 948 decided the views and the history): one
// dash_step row per role record with a role name and one dash_record row per
// run record, then the ended steps by day (dash_day), landings by day
// (dash_landed_day) and steps by model for the 24 h, 7 d and all-time windows
// (dash_model). A step counts once it has ended, at its end; it is OK when its
// exit is ok. A landing is a committed run, on the day of its UpdatedAt, and
// its landed step is the run's last OK implementer step. Days and times are in
// now's location. Records with no project or run id are skipped.
func dashboardHistoryRows(in DashboardInput, now time.Time) []map[string]any {
	loc := now.Location()
	type dayKey struct{ day, project, vendor string }
	type day struct {
		steps, failed, tokens int
		cost                  float64
	}
	type modelKey struct {
		window                       int
		project, role, vendor, model string
	}
	type model struct {
		steps, ok, tokens, landed int
		cost                      float64
		costKnown                 bool
		seconds                   int
	}
	windows := []struct {
		name string
		span time.Duration // 0 is all time
	}{{"24h", 24 * time.Hour}, {"7d", 7 * 24 * time.Hour}, {"all", 0}}
	days := map[dayKey]*day{}
	landedDays := map[[2]string]int{}
	models := map[modelKey]*model{}
	var stepRows, recordRows []map[string]any
	for _, rec := range in.Records {
		if rec.Project == "" || rec.ID == "" {
			continue
		}
		landedStep := -1
		if rec.State == runrec.StateCommitted {
			for i, role := range rec.Roles {
				if role.Role == "implementer" && role.Exit == "ok" {
					landedStep = i
				}
			}
			if !rec.UpdatedAt.IsZero() {
				landedDays[[2]string{rec.UpdatedAt.In(loc).Format("2006-01-02"), rec.Project}]++
			}
		}
		var steps, maxImplRound, gates, tokens int
		var cost float64
		for i, role := range rec.Roles {
			if role.Role == "" {
				continue
			}
			ended := !role.EndedAt.IsZero()
			seconds := 0
			if ended {
				seconds = int(role.EndedAt.Sub(role.StartedAt).Seconds())
			}
			stepRows = append(stepRows, map[string]any{"kind": "dash_step", "key": fmt.Sprintf("step:%s:%d", rec.ID, i), "project": rec.Project, "item": rec.Item, "run": rec.ID, "i": i,
				"role": role.Role, "round": role.Round, "vendor": role.Vendor, "model": role.Model, "effort": role.Effort, "step": role.Step,
				"started": dashboardTime(role.StartedAt, loc), "ended": dashboardTime(role.EndedAt, loc), "exit": role.Exit, "tokens": role.Tokens, "cost_usd": role.CostUSD,
				"seconds": seconds, "landed": i == landedStep})
			steps++
			tokens += role.Tokens
			cost += role.CostUSD
			if role.Role == "implementer" {
				maxImplRound = max(maxImplRound, role.Round)
			}
			if role.Role == "gate" {
				gates++
			}
			if !ended {
				continue
			}
			dk := dayKey{role.EndedAt.In(loc).Format("2006-01-02"), rec.Project, role.Vendor}
			if days[dk] == nil {
				days[dk] = &day{}
			}
			d := days[dk]
			d.steps++
			if role.Exit != "ok" {
				d.failed++
			}
			d.tokens += role.Tokens
			d.cost += role.CostUSD
			for w, window := range windows {
				if window.span > 0 && (role.EndedAt.Before(now.Add(-window.span)) || role.EndedAt.After(now)) {
					continue
				}
				mk := modelKey{w, rec.Project, role.Role, role.Vendor, role.Model}
				if models[mk] == nil {
					models[mk] = &model{}
				}
				m := models[mk]
				m.steps++
				if role.Exit == "ok" {
					m.ok++
				}
				m.tokens += role.Tokens
				m.cost += role.CostUSD
				m.costKnown = m.costKnown || role.CostUSD > 0
				m.seconds += seconds
				if i == landedStep {
					m.landed++
				}
			}
		}
		// A live run may have a role still running; a step with no end on a
		// run that is not live is not running (S1291).
		recordRows = append(recordRows, map[string]any{"kind": "dash_record", "key": "record:" + rec.ID, "project": rec.Project, "item": rec.Item, "run": rec.ID, "state": rec.State,
			"created": dashboardTime(rec.CreatedAt, loc), "updated": dashboardTime(rec.UpdatedAt, loc), "landed": rec.State == runrec.StateCommitted,
			"live": !runrec.IsFinal(rec.State) && rec.State != runrec.StatePaused, "steps": steps, "fix_rounds": max(maxImplRound-1, 0), "gate_runs": gates, "tokens": tokens, "cost_usd": cost})
	}
	rows := append(stepRows, recordRows...)
	dayKeys := slices.SortedFunc(maps.Keys(days), func(a, b dayKey) int {
		return slices.Compare([]string{a.day, a.project, a.vendor}, []string{b.day, b.project, b.vendor})
	})
	for _, k := range dayKeys {
		d := days[k]
		rows = append(rows, map[string]any{"kind": "dash_day", "key": "day:" + k.day + ":" + k.project + ":" + k.vendor, "day": k.day, "project": k.project, "vendor": k.vendor,
			"steps": d.steps, "failed": d.failed, "tokens": d.tokens, "cost_usd": d.cost})
	}
	landedKeys := slices.SortedFunc(maps.Keys(landedDays), func(a, b [2]string) int { return slices.Compare(a[:], b[:]) })
	for _, k := range landedKeys {
		rows = append(rows, map[string]any{"kind": "dash_landed_day", "key": "landed_day:" + k[0] + ":" + k[1], "day": k[0], "project": k[1], "landed": landedDays[k]})
	}
	modelKeys := slices.SortedFunc(maps.Keys(models), func(a, b modelKey) int {
		if a.window != b.window {
			return a.window - b.window
		}
		return slices.Compare([]string{a.project, a.role, a.vendor, a.model}, []string{b.project, b.role, b.vendor, b.model})
	})
	for _, k := range modelKeys {
		m := models[k]
		window := windows[k.window].name
		rows = append(rows, map[string]any{"kind": "dash_model", "key": "model:" + window + ":" + k.project + ":" + k.role + ":" + k.vendor + ":" + k.model, "window": window,
			"project": k.project, "role": k.role, "vendor": k.vendor, "model": k.model, "steps": m.steps, "ok": m.ok, "tokens": m.tokens, "cost_usd": m.cost,
			"cost_known": m.costKnown, "seconds": m.seconds, "landed": m.landed})
	}
	return rows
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

// dashboardWeekStart is the first of the 168 hours that end with the hour of
// now.
func dashboardWeekStart(now time.Time) time.Time {
	return dashboardHour(now).Add(-167 * time.Hour)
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

//go:embed dashboard_static.html
var dashboardStaticHTML string

// dashboardScript is the page's one script (S1208, *proposed*; adj 947 decided plain JavaScript): plain
// JavaScript that reads the embedded rows and runs the project filter and the
// table sort, with the view state in the URL hash.
//
//go:embed dashboard.js
var dashboardScript string

// dashboardStaleMinutes is the age past which a run in progress is marked stale.
const dashboardStaleMinutes = 30

// dashboardRunsShown is how many runs the Runs table shows until Show all is
// pressed (S1211); the script's runsShown is the same number.
const dashboardRunsShown = 50

// dashboardStaticRuns and dashboardStaticDays are how many runs and how many
// Trends days the static page shows (S1496, adj 1033).
const (
	dashboardStaticRuns = 15
	dashboardStaticDays = 14
)

// dashboardSeries are the chart fills, --p0 to --p7 (S1208, *proposed*; adj
// 945): squalor teal and gold, then their shades and tints, each at least 3:1
// against the surface #18242d.
var dashboardSeries = []string{"#6ee7d2", "#f6c177", "#3fb8a5", "#c99a52", "#a8f1e4", "#fbdcae", "#2b9a88", "#e0a95c"}

// dashboardPalette is how many fills the landings chart cycles through.
var dashboardPalette = len(dashboardSeries)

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

	// The dash_totals slot fields (S1503), absent when not known.
	CloudUsed int `json:"cloud_used"`
	CloudCap  int `json:"cloud_cap"`
	LocalUsed int `json:"local_used"`
	LocalCap  int `json:"local_cap"`

	// The dash_vendor, dash_usage and outage fields (S1102).
	Vendor, Model, Sentence, Cause, Start, End string
	Out                                        bool
	Attempts, OK, Failed, Tokens, Exits        int
	OutOfCredits                               int     `json:"out_of_credits"`
	CostUSD                                    float64 `json:"cost_usd"`
	CostKnown                                  bool    `json:"cost_known"`
	RoleMinutes                                int     `json:"role_minutes"`

	// The outage_axis fields (S1502): the first and the last time of the axis.
	From, To string

	// The dash_record fields (S1211).
	Created            string
	Steps              int
	FixRounds          int    `json:"fix_rounds"`
	GateRuns           int    `json:"gate_runs"`
	CostText, CostSort string `json:"-"` // "$N.NN" or "not reported", and its sort value ("-1" when not reported)

	Stale      bool     `json:"-"` // a run row older than dashboardStaleMinutes
	WindowText []string `json:"-"` // a dash_vendor row's failure windows, "HH:MM-HH:MM, N exits, CAUSE"
}

// dashRect is one stacked part of a landings bar.
type dashRect struct {
	X, Y, W, H int
	Fill       int
	Project    string
	Title      string
}

// dashBar is one hour of the landings chart. Total is printed above the bar,
// at TopY, so the count does not rest on color alone.
type dashBar struct {
	Label       string // HH:00, shown every sixth hour
	Hour        string // the hour's start, RFC3339, for the script's redraw
	X           int
	Total, TopY int
	Rects       []dashRect
}

// dashLegend is one project of the chart legend.
type dashLegend struct {
	Name string
	Fill int
}

// dashModelRow is one dash_model row, or a sum of them per role, vendor and
// model: one line of the Roles and models table (S1209, *proposed*; adj 946).
// Share is OK steps over steps, a whole percent; Hours is Seconds in hours, to
// one decimal; Cost is "$N.NN", or "not reported" when no step reported a cost
// (Spent is then "-1", so it sorts below every cost).
type dashModelRow struct {
	Window, Project, Role, Vendor, Model string
	Steps, OK, Tokens, Seconds, Landed   int
	CostUSD                              float64 `json:"cost_usd"`
	CostKnown                            bool    `json:"cost_known"`

	Share              int    `json:"-"`
	Hours, Cost, Spent string `json:"-"` // Spent is CostUSD to two decimals, the cost's sort value
}

// dashDayRow is one dash_day or dash_landed_day row, or a sum of them per
// day: one line of the Trends no-script table (S1210, *proposed*; adj 946).
// A sum has no Project and no Vendor. Cost is "$N.NN", or "not reported" when
// no step of the day reported a cost.
type dashDayRow struct {
	Day, Project, Vendor          string
	Landed, Steps, Failed, Tokens int
	CostUSD                       float64 `json:"cost_usd"`

	Cost string `json:"-"`
}

// slotMeter is one meter of the Slots section: one box per slot of the cap,
// true when used (S1503, *proposed*; adj 1034).
type slotMeter struct {
	Label     string
	Used, Cap int
	Boxes     []bool
	Over      bool
}

func newSlotMeter(label string, used, limit int) slotMeter {
	m := slotMeter{Label: label, Used: used, Cap: limit, Boxes: make([]bool, limit), Over: used > limit}
	for i := range min(used, limit) {
		m.Boxes[i] = true
	}
	return m
}

// dashboardView is what the template draws.
type dashboardView struct {
	Report              Report
	Live                bool
	Logo                template.HTML // the ork mark beside the header label (adj 1035)
	Totals              dashViewRow
	SlotMeters          []slotMeter // empty when the totals carry no slots
	Projects            []dashViewRow
	Idle                int
	Running, Needs      []dashViewRow
	Vendors, Usage      []dashViewRow
	Bars                []dashBar
	Legend              []dashLegend
	ChartW, ChartH, Top int
	Undrawn             int    // landings in an hour before the first bar
	FirstHour           string // the first bar's hour, HH:00
	LabelH, BarW        int    // room above the tallest bar and a bar's width, for the script's redraw

	// The vendor strip (S1502), drawn above the Vendor availability table; empty
	// with no failure window.
	OutageStrip template.HTML

	// The landings of the last 7 days (S1505): the rate line and the day-by-hour
	// grid; both empty with no landing.
	WeekRate string
	WeekGrid template.HTML

	// The Roles and models panel (S1209): Models are the 24h dash_model rows
	// summed over projects, the no-script view; ModelProjects and ModelRoles
	// are the projects and roles of every dash_model row, in name order.
	Models                    []dashModelRow
	ModelProjects, ModelRoles []string

	// The Trends section (S1210): Days are the dash_day and dash_landed_day
	// rows summed per day over projects and vendors, newest first, the
	// no-script table; FirstDay and LastDay bound the date inputs.
	Days              []dashDayRow
	FirstDay, LastDay string

	// The Runs section (S1211): Records are the newest dashboardRunsShown
	// dash_record rows, newest update first, the no-script table; RecordCount
	// counts every dash_record row, for the Show all button.
	Records     []dashViewRow
	RecordCount int

	// The page data and script (S1208): JSON is the report as json.Marshal
	// writes it, which escapes <, > and &, script terminators too; Script is
	// dashboard.js; Series the chart fills. The static page has no JSON and no
	// Script.
	JSON   template.JS
	Script template.JS
	Series []string

	// The static page only (S1496): RecordsShown is how many Records it kept,
	// and Generated is its time, "YYYY-MM-DD HH:MM ZONE".
	RecordsShown int
	Generated    string

	// The static page's Trends charts and the legends of the stacked ones
	// (S1497), drawn by trendCharts from dayRows, the dash_day and
	// dash_landed_day rows as decoded, with the project fills of projectOrder.
	LandedChart, LandedLegend template.HTML
	StepsChart, StepsLegend   template.HTML
	FailedChart               template.HTML
	dayRows                   []dashDayRow
	projectOrder              []string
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
// refresh and an EventSource on the relative events stream that reloads on a
// report event. The static page reloads every 30 seconds from its script, or
// by a meta refresh in noscript without JavaScript. The page embeds r as JSON
// and one script that filters by project and sorts the tables, with its view
// state in the URL hash so a reload keeps it (S1208, *proposed*).
func DashboardPage(r Report, live bool) ([]byte, error) {
	view, err := dashboardViewOf(r, live)
	if err != nil {
		return nil, err
	}
	all, err := json.Marshal(r)
	if err != nil {
		return nil, err
	}
	view.JSON, view.Script = template.JS(all), template.JS(dashboardScript)
	return dashboardExecute(dashboardHTML, view)
}

// DashboardStaticPage renders the all-projects dashboard page for published
// copies (S1496; adj 1033). It has no script, no data and no reload, so it is
// the size of what it draws: the sections of DashboardPage as that page shows
// them without JavaScript, the newest dashboardStaticRuns runs and the newest
// dashboardStaticDays days of Trends, and the time of r's totals. Trends also
// has the charts of trendCharts (S1497).
func DashboardStaticPage(r Report) ([]byte, error) {
	view, err := dashboardViewOf(r, false)
	if err != nil {
		return nil, err
	}
	if err := view.trendCharts(); err != nil {
		return nil, err
	}
	view.Records = view.Records[:min(len(view.Records), dashboardStaticRuns)]
	view.RecordsShown = len(view.Records)
	view.Days = view.Days[:min(len(view.Days), dashboardStaticDays)]
	view.Generated = dashboardWhen(view.Totals.Now) + " " + view.Totals.Zone
	return dashboardExecute(dashboardStaticHTML, view)
}

// dashboardExecute executes the page template text on view, with the functions
// both dashboard pages use.
func dashboardExecute(text string, view dashboardView) ([]byte, error) {
	tmpl, err := template.New("dashboard").Funcs(template.FuncMap{
		// count says n with the singular or the plural phrase: "1 run", "3 runs".
		"count": func(n int, one, many string) string {
			if n == 1 {
				return "1 " + one
			}
			return fmt.Sprintf("%d %s", n, many)
		},
		"usd":       func(f float64) string { return fmt.Sprintf("$%.2f", f) },
		"thousands": dashboardThousands,
		"when":      dashboardWhen,
	}).Parse(text)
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
	view := dashboardView{Report: r, Live: live, Logo: brandLogo, Series: dashboardSeries, LabelH: dashLabelH, BarW: dashBarWidth}
	var picked, modelRows, dayRows []map[string]any
	for _, row := range r.Rows {
		if kind, _ := row["kind"].(string); strings.HasPrefix(kind, "dash_") || kind == "outage" || kind == "outage_axis" {
			picked = append(picked, row)
		}
		switch row["kind"] {
		case "dash_model":
			modelRows = append(modelRows, row)
		case "dash_day", "dash_landed_day":
			dayRows = append(dayRows, row)
		}
	}
	if err := view.models(modelRows); err != nil {
		return view, err
	}
	if err := view.days(dayRows); err != nil {
		return view, err
	}
	data, err := json.Marshal(picked)
	if err != nil {
		return view, err
	}
	var rows []dashViewRow
	if err := json.Unmarshal(data, &rows); err != nil {
		return view, err
	}
	var hours, weekHours, outages []dashViewRow
	var axis *dashViewRow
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
		case "dash_week_hour":
			weekHours = append(weekHours, row)
		case "dash_vendor":
			view.Vendors = append(view.Vendors, row)
		case "dash_usage":
			view.Usage = append(view.Usage, row)
		case "outage":
			outages = append(outages, row)
		case "outage_axis":
			axis = &row
		case "dash_record":
			row.CostText, row.CostSort = "not reported", "-1"
			if row.CostUSD > 0 {
				cents := int(math.Round(row.CostUSD * 100))
				row.CostSort = fmt.Sprintf("%d.%02d", cents/100, cents%100)
				row.CostText = "$" + row.CostSort
			}
			view.Records = append(view.Records, row)
		}
	}
	// A daemon that counts slots always has caps above zero.
	if t := view.Totals; t.CloudCap > 0 {
		view.SlotMeters = []slotMeter{newSlotMeter("Cloud slots", t.CloudUsed, t.CloudCap), newSlotMeter("Local slots", t.LocalUsed, t.LocalCap)}
	}
	view.RecordCount = len(view.Records)
	slices.SortStableFunc(view.Records, func(a, b dashViewRow) int {
		if c := dashboardRecordTime(b).Compare(dashboardRecordTime(a)); c != 0 {
			return c
		}
		return strings.Compare(a.Run, b.Run)
	})
	view.Records = view.Records[:min(len(view.Records), dashboardRunsShown)]
	if len(outages) > 0 {
		if err := view.windows(outages); err != nil {
			return view, err
		}
		if axis != nil {
			if err := view.strip(outages, *axis); err != nil {
				return view, err
			}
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
	view.projectOrder = dashboardProjectOrder(hours, dayRows)
	if len(hours) > 0 {
		if err := view.chart(hours, view.projectOrder); err != nil {
			return view, err
		}
	}
	if len(weekHours) > 0 {
		if err := view.week(weekHours); err != nil {
			return view, err
		}
	}
	return view, nil
}

// week sets the rate line and the grid of the last 7 days from the
// dash_week_hour rows, which are in hour order (S1505, *proposed*). The grid
// has one row for each day the 168-hour window touches, oldest first (adj
// 1051). The rates divide by the 7 days and 168 hours of the window, and a tie
// for the busiest hour goes to the earliest.
func (v *dashboardView) week(rows []dashViewRow) error {
	now, err := time.Parse(time.RFC3339, v.Totals.Now)
	if err != nil {
		return fmt.Errorf("dash_totals now: %w", err)
	}
	counts := map[string]int{}
	var total, most int
	var busiest time.Time
	// Parsing now gives clock-change rules only when its offset is the host's
	// own, so the first row can be a day before the start computed here.
	first := dashboardWeekStart(now).Format(time.DateOnly)
	for _, row := range rows {
		at, err := time.Parse(time.RFC3339, row.Hour)
		if err != nil {
			return fmt.Errorf("dash_week_hour hour: %w", err)
		}
		first = min(first, at.Format(time.DateOnly))
		key := at.Format("2006-01-02T15")
		counts[key] += row.Count
		total += row.Count
		if counts[key] > most {
			most, busiest = counts[key], at
		}
	}
	var days []string
	day, err := time.Parse(time.DateOnly, first)
	if err != nil {
		return err
	}
	for ; day.Format(time.DateOnly) <= now.Format(time.DateOnly); day = day.AddDate(0, 0, 1) {
		days = append(days, day.Format(time.DateOnly))
	}
	landings := "landings"
	if total == 1 {
		landings = "landing"
	}
	v.WeekRate = fmt.Sprintf("%d %s in the last 7 days: %.1f a day, %.1f an hour; busiest hour %s with %d.",
		total, landings, float64(total)/7, float64(total)/168, busiest.Format("01-02 15:04"), most)
	v.WeekGrid = hourGrid(days, counts, dashboardWeekStart(now).Format("2006-01-02T15"), now.Format("2006-01-02T15"))
	return nil
}

// models sets the Roles and models panel from the dash_model rows (S1209): the
// rows of window 24h summed over projects per role, vendor and model, sorted
// by role, vendor and model, and the projects and roles of every window. The
// script sums the same rows for its filters and formats them the same way.
func (v *dashboardView) models(raw []map[string]any) error {
	if len(raw) == 0 {
		return nil
	}
	data, err := json.Marshal(raw)
	if err != nil {
		return err
	}
	var rows []dashModelRow
	if err := json.Unmarshal(data, &rows); err != nil {
		return err
	}
	sums := map[[3]string]*dashModelRow{}
	for _, row := range rows {
		if !slices.Contains(v.ModelProjects, row.Project) {
			v.ModelProjects = append(v.ModelProjects, row.Project)
		}
		if !slices.Contains(v.ModelRoles, row.Role) {
			v.ModelRoles = append(v.ModelRoles, row.Role)
		}
		if row.Window != "24h" {
			continue
		}
		key := [3]string{row.Role, row.Vendor, row.Model}
		s := sums[key]
		if s == nil {
			s = &dashModelRow{Window: row.Window, Role: row.Role, Vendor: row.Vendor, Model: row.Model}
			sums[key] = s
		}
		s.Steps += row.Steps
		s.OK += row.OK
		s.Tokens += row.Tokens
		s.Seconds += row.Seconds
		s.Landed += row.Landed
		s.CostUSD += row.CostUSD
		s.CostKnown = s.CostKnown || row.CostKnown
	}
	slices.Sort(v.ModelProjects)
	slices.Sort(v.ModelRoles)
	for _, key := range slices.SortedFunc(maps.Keys(sums), func(a, b [3]string) int { return slices.Compare(a[:], b[:]) }) {
		s := sums[key]
		if s.Steps > 0 {
			s.Share = int(math.Round(float64(s.OK*100) / float64(s.Steps)))
		}
		// Hours and cost round half up in whole tenths and cents, as the
		// script's Math.round does, so the two views print the same text.
		tenths := (s.Seconds + 180) / 360
		s.Hours = fmt.Sprintf("%d.%d", tenths/10, tenths%10)
		s.Cost, s.Spent = "not reported", "-1"
		if s.CostKnown {
			cents := int(math.Round(s.CostUSD * 100))
			s.Spent = fmt.Sprintf("%d.%02d", cents/100, cents%100)
			s.Cost = "$" + s.Spent
		}
		v.Models = append(v.Models, *s)
	}
	return nil
}

// days sets the Trends no-script table from the dash_day and dash_landed_day
// rows (S1210): one row per day that has a row, summed over projects and
// vendors, newest first, and the first and last of those days. The cost
// rounds half up in whole cents, as the script's Math.round does.
func (v *dashboardView) days(raw []map[string]any) error {
	if len(raw) == 0 {
		return nil
	}
	data, err := json.Marshal(raw)
	if err != nil {
		return err
	}
	var rows []dashDayRow
	if err := json.Unmarshal(data, &rows); err != nil {
		return err
	}
	v.dayRows = rows
	sums := map[string]*dashDayRow{}
	for _, row := range rows {
		s := sums[row.Day]
		if s == nil {
			s = &dashDayRow{Day: row.Day}
			sums[row.Day] = s
		}
		s.Landed += row.Landed
		s.Steps += row.Steps
		s.Failed += row.Failed
		s.Tokens += row.Tokens
		s.CostUSD += row.CostUSD
	}
	days := slices.Sorted(maps.Keys(sums))
	v.FirstDay, v.LastDay = days[0], days[len(days)-1]
	for _, day := range slices.Backward(days) {
		s := sums[day]
		s.Cost = "not reported"
		if s.CostUSD > 0 {
			cents := int(math.Round(s.CostUSD * 100))
			s.Cost = fmt.Sprintf("$%d.%02d", cents/100, cents%100)
		}
		v.Days = append(v.Days, *s)
	}
	return nil
}

// trendCharts sets the static page's Trends charts (S1497; adj 946, 947,
// 1033): landings by project, role steps by vendor and failed role steps over
// dashboardStaticDays calendar days that end at LastDay, a day with no row
// left at zero. A project has the fill of its place in projectOrder, as in
// Landings by hour, and a vendor the fill of its place among all the history's
// vendors in name order, as the script has it. A name with nothing in those
// days is not a series.
func (v *dashboardView) trendCharts() error {
	if v.LastDay == "" {
		return nil
	}
	last, err := time.Parse(time.DateOnly, v.LastDay)
	if err != nil {
		return fmt.Errorf("dashboard day %q: %w", v.LastDay, err)
	}
	days := make([]string, dashboardStaticDays)
	index := map[string]int{}
	for i := range days {
		days[i] = last.AddDate(0, 0, i+1-len(days)).Format(time.DateOnly)
		index[days[i]] = i
	}
	landed, steps := map[string][]int{}, map[string][]int{}
	failed := make([]int, len(days))
	add := func(sums map[string][]int, name string, i, n int) {
		if n == 0 {
			return
		}
		if sums[name] == nil {
			sums[name] = make([]int, len(days))
		}
		sums[name][i] += n
	}
	var vendors []string
	for _, row := range v.dayRows {
		// Only a dash_day row has steps and a vendor.
		if row.Steps > 0 && !slices.Contains(vendors, row.Vendor) {
			vendors = append(vendors, row.Vendor)
		}
		i, ok := index[row.Day]
		if !ok {
			continue
		}
		add(landed, row.Project, i, row.Landed)
		add(steps, row.Vendor, i, row.Steps)
		failed[i] += row.Failed
	}
	slices.Sort(vendors)
	series := func(names []string, sums map[string][]int) []barSeries {
		var out []barSeries
		for i, name := range names {
			if sums[name] != nil {
				out = append(out, barSeries{Name: name, Fill: i % dashboardPalette, Values: sums[name]})
			}
		}
		return out
	}
	byProject := barChart{ID: "trend-landed", Label: "Landings per day, by project", Days: days, Series: series(v.projectOrder, landed)}
	byVendor := barChart{ID: "trend-steps", Label: "Role steps per day, by vendor", Days: days, Series: series(vendors, steps)}
	// Fill 1, as the script draws the failed steps.
	failures := barChart{ID: "trend-failed", Label: "Failed role steps per day", Days: days, Series: []barSeries{{Name: "failed", Fill: 1, Values: failed}}}
	v.LandedChart, v.LandedLegend = byProject.SVG(), byProject.legend()
	v.StepsChart, v.StepsLegend = byVendor.SVG(), byVendor.legend()
	v.FailedChart = failures.SVG()
	return nil
}

// dashboardRecordTime is the time a dash_record row sorts by in the Runs
// table (S1211): its update, or its creation when the update is not set, or
// the zero time. The script's recordTime reads the row the same way.
func dashboardRecordTime(row dashViewRow) time.Time {
	for _, text := range []string{row.Updated, row.Created} {
		if at, err := time.Parse(time.RFC3339, text); err == nil {
			return at
		}
	}
	return time.Time{}
}

// dashboardWhen is an RFC3339 time as "YYYY-MM-DD HH:MM" in the zone it was
// written in, as the script's fmtWhen writes it, or "-" when it is not set.
func dashboardWhen(iso string) string {
	if len(iso) < 16 {
		return "-"
	}
	return iso[:10] + " " + iso[11:16]
}

// dashboardThousands is n with a comma between each group of three digits, as
// the script's thousands writes it: 1200 is "1,200".
func dashboardThousands(n int) string {
	s := fmt.Sprint(n)
	sign := ""
	if strings.HasPrefix(s, "-") {
		sign, s = "-", s[1:]
	}
	for i := len(s) - 3; i > 0; i -= 3 {
		s = s[:i] + "," + s[i:]
	}
	return sign + s
}

// strip sets the page's vendor strip (S1502) from the outage rows and the
// outage_axis row, in the zone of the totals row's now, as windows reads them.
func (v *dashboardView) strip(outages []dashViewRow, axis dashViewRow) error {
	now, err := time.Parse(time.RFC3339, v.Totals.Now)
	if err != nil {
		return fmt.Errorf("dashboard totals now: %w", err)
	}
	from, err := time.Parse(time.RFC3339, axis.From)
	if err != nil {
		return fmt.Errorf("dashboard outage axis from: %w", err)
	}
	to, err := time.Parse(time.RFC3339, axis.To)
	if err != nil {
		return fmt.Errorf("dashboard outage axis to: %w", err)
	}
	windows := make([]outageWindow, 0, len(outages))
	for _, o := range outages {
		var at [2]time.Time
		for i, text := range []string{o.Start, o.End} {
			if at[i], err = time.Parse(time.RFC3339, text); err != nil {
				return fmt.Errorf("dashboard outage %q: %w", o.Key, err)
			}
		}
		windows = append(windows, outageWindow{Vendor: o.Vendor, Cause: o.Cause, Exits: o.Exits, Start: at[0], End: at[1]})
	}
	v.OutageStrip = outageStrip(from, to, windows, now.Location())
	return nil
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

// dashboardProjectOrder is the project names of the dash_hour rows and of the
// dash_landed_day rows, each once, in name order: the order both the landings
// chart and the Trends landings chart take their fills from, so a project has
// the same fill in each (S1280, *proposed*). The script's projectOrder builds
// the same list.
func dashboardProjectOrder(hours []dashViewRow, dayRows []map[string]any) []string {
	order := []string{}
	add := func(project string) {
		if !slices.Contains(order, project) {
			order = append(order, project)
		}
	}
	for _, h := range hours {
		add(h.Project)
	}
	for _, row := range dayRows {
		if row["kind"] != "dash_landed_day" {
			continue
		}
		if project, ok := row["project"].(string); ok {
			add(project)
		}
	}
	slices.Sort(order)
	return order
}

// chart lays out 24 stacked bars for the 24 hours that end at the hour of the
// totals row's now. Each project's fill is its index in projects (see
// dashboardProjectOrder); the legend lists the projects the chart draws, in
// name order. Hours match by instant, so an offset change inside the 24 hours
// does not drop a bucket.
func (v *dashboardView) chart(hours []dashViewRow, projects []string) error {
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
	for _, project := range order {
		fills[project] = max(0, slices.Index(projects, project)) % dashboardPalette
		v.Legend = append(v.Legend, dashLegend{Name: project, Fill: fills[project]})
	}
	v.ChartW, v.ChartH, v.Top = 24*dashBarStep, dashChartH+dashAxisH, dashChartH
	for i, start := range starts {
		bar := dashBar{X: i * dashBarStep, TopY: dashChartH, Hour: start.Format(time.RFC3339)}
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
			bar.Rects = append(bar.Rects, dashRect{X: bar.X, Y: bar.TopY, W: dashBarWidth, H: h, Fill: fills[project], Project: project, Title: fmt.Sprintf("%s: %d landed, %s", project, n, start.Format("15:00"))})
		}
		v.Bars = append(v.Bars, bar)
	}
	return nil
}

// WriteDashboard writes dashboard.json (indented, with a trailing newline) and
// the static dashboard.html into dir, each through a temporary file and a
// rename, and returns their paths in that order (S1100, *proposed*).
func WriteDashboard(dir string, r Report) ([]string, error) {
	page, err := DashboardPage(r, false)
	if err != nil {
		return nil, err
	}
	return writeDashboardFiles(dir, r, page)
}

// WriteDashboardStatic is WriteDashboard with the page of DashboardStaticPage
// as dashboard.html (S1496; adj 1033).
func WriteDashboardStatic(dir string, r Report) ([]string, error) {
	page, err := DashboardStaticPage(r)
	if err != nil {
		return nil, err
	}
	return writeDashboardFiles(dir, r, page)
}

// writeDashboardFiles writes r as dashboard.json and page as dashboard.html
// into dir and returns the paths written, in that order.
func writeDashboardFiles(dir string, r Report, page []byte) ([]string, error) {
	data, err := json.MarshalIndent(r, "", "  ")
	if err != nil {
		return nil, err
	}
	data = append(data, '\n')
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
