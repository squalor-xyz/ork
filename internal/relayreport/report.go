// SPDX-License-Identifier: GPL-3.0-or-later

// Package relayreport lays out slicer data as local JSON and HTML reports.
package relayreport

import (
	"bytes"
	"crypto/sha256"
	_ "embed"
	"encoding/json"
	"fmt"
	"html/template"
	"io"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/squalor-xyz/ork/internal/runrec"
	"github.com/squalor-xyz/ork/internal/slicercli"
)

type Report struct {
	Version     int              `json:"version"`
	GeneratedAt string           `json:"generated_at"`
	Project     string           `json:"project"`
	Rows        []map[string]any `json:"rows"`
}

type reportProgress struct{ done, open, retired int }

func (p reportProgress) row(kind, key string) map[string]any {
	scope := p.done + p.open
	return map[string]any{"kind": kind, "key": key, "done": p.done, "open": p.open, "retired": p.retired, "scope": scope, "percent": reportPercent(p.done, scope)}
}

func reportPercent(n, d int) float64 {
	if d == 0 {
		return 0
	}
	return 100 * float64(n) / float64(d)
}

// Build lays out slicer's rows and, from the run records the caller passes,
// ork's own run rows (S915). Rows stay flat: scalars only, lists as JSON
// strings, because the artifact loader drops nested values.
func Build(project, since, release string, stats *slicercli.RelayReportStats, items []slicercli.Item, runs []runrec.Record, now time.Time) Report {
	at := now.UTC().Format(time.RFC3339)
	r := Report{Version: 1, GeneratedAt: at, Project: project, Rows: []map[string]any{
		{"kind": "summary", "key": "summary", "generated_at": at, "generated_iso": at, "active_runs": 0, "needs_you": 0, "behind_main": 0, "roles_running": 0, "queue_open": 0, "models_unavailable": stats.ByModel == nil},
	}}
	var total reportProgress
	releases := map[string]reportProgress{}
	titles := map[string]string{}
	for _, item := range items {
		titles[item.ID] = item.Title
		p := releases[item.Fields.Target()]
		switch item.Status {
		case "done":
			total.done++
			p.done++
		case "retired":
			total.retired++
			p.retired++
		default:
			total.open++
			p.open++
		}
		releases[item.Fields.Target()] = p
	}
	r.Rows = append(r.Rows, total.row("progress", "progress"))
	keys := make([]string, 0, len(releases))
	for key := range releases {
		keys = append(keys, key)
	}
	slices.SortFunc(keys, compareReportRelease)
	target := release
	if target == "" {
		for _, key := range keys {
			if key != "" && releases[key].open > 0 {
				target = key
				break
			}
		}
	}
	for _, key := range keys {
		row := releases[key].row("release", "release:"+key)
		row["release"] = key
		row["target"] = key != "" && key == target
		r.Rows = append(r.Rows, row)
	}
	distinct := map[string]bool{}
	hard := map[string]map[string]any{}
	rounds := map[int]int{}
	days := map[string]map[string]any{}
	var first, eligible, fix, sum, maxRounds, gates int
	for _, run := range stats.PerRun {
		rounds[run.ImplementerRounds]++
		sum += run.ImplementerRounds
		fix += run.FixRounds
		if run.ImplementerRounds > maxRounds {
			maxRounds = run.ImplementerRounds
		}
		if run.GateRounds > 0 {
			gates++
		}
		if run.Outcome == "pass" && run.ImplementerRounds >= 1 {
			eligible++
			if run.FixRounds == 0 {
				first++
			}
		}
		for _, id := range run.Items {
			distinct[id] = true
			h := hard[id]
			if h == nil {
				h = map[string]any{"kind": "hard", "key": "hard:" + id, "slice": id, "title": titles[id], "runs": 0, "fix_rounds": 0}
				hard[id] = h
			}
			h["runs"] = h["runs"].(int) + 1
			h["fix_rounds"] = h["fix_rounds"].(int) + run.FixRounds
		}
		if ended, err := time.Parse(time.RFC3339, run.EndedAt); err == nil {
			day := ended.UTC().Format("2006-01-02")
			d := days[day]
			if d == nil {
				d = map[string]any{"kind": "day", "key": "day:" + day, "day": day, "committed": 0, "other": 0}
				days[day] = d
			}
			field := "other"
			if run.Outcome == "pass" {
				field = "committed"
			}
			d[field] = d[field].(int) + 1
		}
	}
	avg := float64(0)
	if len(stats.PerRun) > 0 {
		avg = float64(sum) / float64(len(stats.PerRun))
	}
	r.Rows = append(r.Rows, map[string]any{"kind": "effort", "key": "effort", "runs": len(stats.PerRun), "slices": len(distinct), "first_pass": first, "first_pass_runs": eligible, "first_pass_pct": reportPercent(first, eligible), "fix_rounds": fix, "avg_rounds": avg, "max_rounds": maxRounds, "reviewer_runs": 0, "gate_runs": gates, "ui_runs": 0, "tokens_m": 0, "since": since})
	roundKeys := make([]int, 0, len(rounds))
	for n := range rounds {
		roundKeys = append(roundKeys, n)
	}
	slices.Sort(roundKeys)
	for _, n := range roundKeys {
		r.Rows = append(r.Rows, map[string]any{"kind": "rounds", "key": fmt.Sprintf("rounds:%d", n), "rounds": n, "label": fmt.Sprintf("%d rounds", n), "runs": rounds[n]})
	}
	dayKeys := make([]string, 0, len(days))
	for key := range days {
		dayKeys = append(dayKeys, key)
	}
	slices.Sort(dayKeys)
	for _, key := range dayKeys {
		r.Rows = append(r.Rows, days[key])
	}
	hardKeys := make([]string, 0, len(hard))
	for key := range hard {
		hardKeys = append(hardKeys, key)
	}
	slices.SortFunc(hardKeys, func(a, b string) int {
		if delta := hard[b]["fix_rounds"].(int) - hard[a]["fix_rounds"].(int); delta != 0 {
			return delta
		}
		return strings.Compare(a, b)
	})
	for _, key := range hardKeys {
		r.Rows = append(r.Rows, hard[key])
	}
	// The model rows lay out slicer's by_model rows as they come (S916).
	for _, m := range stats.ByModel {
		r.Rows = append(r.Rows, map[string]any{"kind": "model", "key": "model:" + m.Role + ":" + m.Vendor + ":" + m.Model, "role": m.Role, "vendor": m.Vendor, "model": m.Model, "steps": m.Steps, "done": m.Done, "fail": m.Fail, "gate_pass": m.GatePass, "gate_fail": m.GateFail, "runs": m.Runs, "first_pass": m.FirstPass, "fix_rounds": m.FixRounds, "ok_pct": reportPercent(m.Done, m.Steps)})
	}
	r.Rows = append(r.Rows, leftRows(items, target, runs)...)
	r.Rows = append(r.Rows, outageRows(runs, now)...)
	r.Rows = append(r.Rows, fallbackRow(runs, now))
	r.Rows = append(r.Rows, trialRows(runs)...)
	return r
}

// Compare digit groups numerically so v1.2 precedes v1.10.
func compareReportRelease(a, b string) int {
	for a != "" && b != "" {
		if a[0] >= '0' && a[0] <= '9' && b[0] >= '0' && b[0] <= '9' {
			i, j := 0, 0
			for i < len(a) && a[i] >= '0' && a[i] <= '9' {
				i++
			}
			for j < len(b) && b[j] >= '0' && b[j] <= '9' {
				j++
			}
			x, y := strings.TrimLeft(a[:i], "0"), strings.TrimLeft(b[:j], "0")
			if len(x) != len(y) {
				return len(x) - len(y)
			}
			if c := strings.Compare(x, y); c != 0 {
				return c
			}
			a, b = a[i:], b[j:]
		} else {
			if a[0] != b[0] {
				return int(a[0]) - int(b[0])
			}
			a, b = a[1:], b[1:]
		}
	}
	return strings.Compare(a, b)
}

//go:embed report.html
var reportHTML string

// pageHardRows is how many hard rows the page shows (adj 893).
const pageHardRows = 10

// pageLeftRows is how many left rows the page shows (S1498); the data file
// keeps every row.
const pageLeftRows = 10

// pageSpecRows is how many spec_slice rows the page shows (S1506); the data
// file keeps every row.
const pageSpecRows = 10

// pageMode picks the form of the relay report page.
type pageMode int

const (
	pageStatic  pageMode = iota // no script and no refresh (adj 1033)
	pageRefresh                 // the written file that refreshes itself
	pageLive                    // the served page
)

// reportRunRow is the typed template view of the flat run-derived rows.
type reportRunRow struct {
	Kind, Slice, Title, Size, State, Note string
	Vendor, Cause, Start, End             string
	Exits, Minutes                        int
	From, To, Vendors                     string
	Rounds                                int
	FirstFailed                           int `json:"first_failed"`
	FellBack                              int `json:"fell_back"`
	Pct                                   float64
	Paths, Side                           string
	Runs, Stopped, Attempts, OK           int
	OKPct                                 float64 `json:"ok_pct"`
	MedianMin                             float64 `json:"median_min"`
	FixRounds                             int     `json:"fix_rounds"`
	Landed                                int
	FirstReviewMin                        float64 `json:"first_review_min"`
	FirstReviewN                          int     `json:"first_review_n"`
	Day                                   string
	Committed, Other                      int
	Open, Done                            int
	First, Recheck, Failed, Checks        int
	Role, Model                           string
	Steps, Fail                           int
	GatePass                              int `json:"gate_pass"`
	GateFail                              int `json:"gate_fail"`
	FirstPass                             int `json:"first_pass"`
}

// liveRow is the typed template view of the flat rows AddLive adds (S892).
type liveRow struct {
	Kind, Key, Slice, Title, Run, State string
	Round                               int
	UpMin                               int `json:"up_min"`
	Roles                               string
	WaitsOn                             string `json:"waits_on"`
	Reason, Next                        string
	WaitMin                             int `json:"wait_min"`
	Group, Recommend, Refs              string
	Vendor, Since, Until                string
	Part, Error                         string

	ID       string     `json:"-"` // the key after its colon
	RoleList []liveRole `json:"-"` // Roles decoded, so the page needs no script
}

// liveRows are the live sections of the served page. RunsErr, NeedsErr and
// VendorsErr name the parts a section could not read, so the section says
// "Not known" instead of its empty state; FeedbackUnknown drops the count line.
type liveRows struct {
	Stuck, Active, Decisions, Slices, VendorsOut, Errors []liveRow
	Feedback                                             int
	RunsErr, NeedsErr, VendorsErr                        string
	FeedbackUnknown                                      bool
}

// liveView decodes the live rows of r, if it has any.
func liveView(r Report) (liveRows, error) {
	var picked []map[string]any
	for _, row := range r.Rows {
		switch row["kind"] {
		case "stuck", "active", "question", "vendor_out", "live_error":
			picked = append(picked, row)
		}
	}
	var v liveRows
	if len(picked) == 0 {
		return v, nil
	}
	data, err := json.Marshal(picked)
	if err != nil {
		return v, err
	}
	var rows []liveRow
	if err := json.Unmarshal(data, &rows); err != nil {
		return v, err
	}
	for _, row := range rows {
		_, row.ID, _ = strings.Cut(row.Key, ":")
		switch row.Kind {
		case "stuck":
			v.Stuck = append(v.Stuck, row)
		case "active":
			if err := json.Unmarshal([]byte(row.Roles), &row.RoleList); err != nil {
				return v, err
			}
			v.Active = append(v.Active, row)
		case "question":
			switch row.Group {
			case "slice":
				v.Slices = append(v.Slices, row)
			case "feedback":
				v.Feedback++
			default:
				v.Decisions = append(v.Decisions, row)
			}
		case "vendor_out":
			v.VendorsOut = append(v.VendorsOut, row)
		case "live_error":
			v.Errors = append(v.Errors, row)
		}
	}
	var runs, needs, vendors []string
	for _, e := range v.Errors {
		switch e.Part {
		case "daemon":
			runs, needs, vendors = append(runs, e.Part), append(needs, e.Part), append(vendors, e.Part)
			v.FeedbackUnknown = true
		case "runs":
			runs = append(runs, e.Part)
		case "open":
			needs = append(needs, e.Part)
			v.FeedbackUnknown = true
		case "items":
			needs = append(needs, e.Part)
		}
	}
	v.RunsErr, v.NeedsErr, v.VendorsErr = strings.Join(runs, ", "), strings.Join(needs, ", "), strings.Join(vendors, ", ")
	return v, nil
}

func renderReportHTML(r Report) ([]byte, error) {
	return renderPage(r, pageRefresh)
}

// StaticPage renders the page for published copies (S1498, adj 1033): no
// script, no refresh and a fixed generated-at line.
func StaticPage(r Report) ([]byte, error) {
	return renderPage(r, pageStatic)
}

// LivePage renders the page that ork dashboard --project NAME serves (S859,
// adj 859, adj 880, S1103): no meta refresh, and an inline EventSource on the relative
// "events" stream that reloads the page when the server sends a report event.
// The static file Write produces stays the refreshing page.
func LivePage(r Report) ([]byte, error) {
	return renderPage(r, pageLive)
}

// outageTime shortens an RFC 3339 time to MM-DD HH:MM in UTC (S960): the page
// shows a failure window's start and end short; the rows keep the full time.
// A string that does not parse comes back unchanged.
func outageTime(s string) string {
	t, err := time.Parse(time.RFC3339, s)
	if err != nil {
		return s
	}
	return t.UTC().Format("01-02 15:04")
}

// pageRunDays is how many calendar days Runs per day draws (S1501); the data
// file keeps every day.
const pageRunDays = 14

// runsPerDayChart draws the pageRunDays days that end at the newest of the day
// rows, committed under other, a day with no row left at zero.
func runsPerDayChart(rows []reportRunRow) (barChart, error) {
	chart := barChart{ID: "runs-per-day", Label: "Runs per day, committed and other"}
	newest := ""
	for _, row := range rows {
		newest = max(newest, row.Day)
	}
	if newest == "" {
		return chart, nil
	}
	last, err := time.Parse(time.DateOnly, newest)
	if err != nil {
		return chart, fmt.Errorf("report day %q: %w", newest, err)
	}
	committed, other := make([]int, pageRunDays), make([]int, pageRunDays)
	index := map[string]int{}
	for i := range pageRunDays {
		day := last.AddDate(0, 0, i+1-pageRunDays).Format(time.DateOnly)
		chart.Days = append(chart.Days, day)
		index[day] = i
	}
	for _, row := range rows {
		if i, ok := index[row.Day]; ok {
			committed[i], other[i] = row.Committed, row.Other
		}
	}
	chart.Series = []barSeries{{Name: "committed", Fill: 0, Values: committed}, {Name: "other", Fill: 1, Values: other}}
	return chart, nil
}

// burndownChart draws the open count of each burndown row, in row order, each
// bar titled with its day, open and done (S1504). With no rows there is none.
func burndownChart(release string, rows []reportRunRow) template.HTML {
	if len(rows) == 0 {
		return ""
	}
	chart := barChart{ID: "burndown", Label: "Open slices of " + release + " at the end of each day"}
	var open []int
	for _, row := range rows {
		chart.Days = append(chart.Days, row.Day)
		open = append(open, row.Open)
		chart.Titles = append(chart.Titles, fmt.Sprintf("%s: %d open, %d done", barDay(row.Day), row.Open, row.Done))
	}
	chart.Series = []barSeries{{Name: "open", Fill: 0, Values: open}}
	return chart.SVG()
}

// specView is the Spec checks section (S1506). With no spec_day row Chart is
// empty.
type specView struct {
	Chart, Legend template.HTML
	Line          string
	Slices        []reportRunRow
}

// specChecksView draws the specDays days that end on the day of generated,
// re-checks over first checks, a day with no row left at zero. The line counts
// what the chart draws: one spec check for each slice a run names (adj 1049).
// slices is the spec_slice rows, most checked first.
func specChecksView(generated string, days, slices []reportRunRow) (specView, error) {
	if len(days) == 0 {
		return specView{}, nil
	}
	at, err := time.Parse(time.RFC3339, generated)
	if err != nil {
		return specView{}, fmt.Errorf("report time %q: %w", generated, err)
	}
	chart := barChart{ID: "spec-checks", Label: "Spec checks per day, first checks and re-checks"}
	first, recheck := make([]int, specDays), make([]int, specDays)
	index := map[string]int{}
	for i := range specDays {
		day := at.UTC().AddDate(0, 0, i+1-specDays).Format(time.DateOnly)
		chart.Days = append(chart.Days, day)
		index[day] = i
	}
	var checks, rechecks, failed int
	for _, row := range days {
		if i, ok := index[row.Day]; ok {
			first[i], recheck[i] = row.First, row.Recheck
			checks += row.First + row.Recheck
			rechecks += row.Recheck
			failed += row.Failed
		}
	}
	chart.Series = []barSeries{{Name: "first checks", Fill: 0, Values: first}, {Name: "re-checks", Fill: 1, Values: recheck}}
	count := func(n int, noun string) string {
		if n == 1 {
			return "1 " + noun
		}
		return fmt.Sprintf("%d %ss", n, noun)
	}
	line := fmt.Sprintf("%d days: %s, %s (%d%%), %s.", specDays, count(checks, "spec check"), count(rechecks, "re-check"),
		int(math.Round(reportPercent(rechecks, checks))), count(failed, "failed run"))
	return specView{chart.SVG(), chart.legend(), line, slices[:min(len(slices), pageSpecRows)]}, nil
}

// roundsChart draws one bar for each rounds row, in row order.
func roundsChart(rows []reportRunRow) barChart {
	var labels []string
	var runs []int
	for _, row := range rows {
		labels = append(labels, strconv.Itoa(row.Rounds))
		runs = append(runs, row.Runs)
	}
	return barChart{ID: "rounds-per-run", Label: "Runs by implementer round count", Categories: labels, Series: []barSeries{{Name: "runs", Values: runs}}}
}

// trialChart draws the share of each trial side, in whole percent rounded half
// up.
func trialChart(id, label, series string, rows []reportRunRow, share func(reportRunRow) float64) template.HTML {
	var sides []string
	var values []int
	for _, row := range rows {
		sides = append(sides, row.Side)
		values = append(values, int(math.Round(share(row))))
	}
	return barChart{ID: id, Label: label, Categories: sides, Series: []barSeries{{Name: series, Values: values}}, Suffix: "%"}.SVG()
}

func renderPage(r Report, mode pageMode) ([]byte, error) {
	tmpl, err := template.New("report").Funcs(template.FuncMap{
		"percent":      func(v any) string { return strconv.FormatFloat(v.(float64), 'f', 1, 64) },
		"wholePercent": func(v float64) string { return strconv.FormatFloat(v, 'f', 0, 64) },
		"outageTime":   outageTime,
	}).Parse(reportHTML)
	if err != nil {
		return nil, err
	}
	// The page shows the hardest slices; the data file keeps every hard row.
	var hard []map[string]any
	var left, outage, trial, rounds, days, burndown, specDay, specSlice, models []reportRunRow
	var axis, fallback *reportRunRow
	var paths []fallbackPath
	var vendors []string
	target := Target(r)
	for _, row := range r.Rows {
		if row["kind"] == "hard" && len(hard) < pageHardRows {
			hard = append(hard, row)
		}
	}
	// Decode only the run-derived rows the switch reads, the way liveView
	// picks its rows, so a row of another kind whose same-named key has
	// another JSON type cannot break the page (S961).
	var picked []map[string]any
	for _, row := range r.Rows {
		switch row["kind"] {
		case "left", "outage", "trial", "outage_axis", "fallback", "rounds", "day", "burndown", "spec_day", "spec_slice", "model":
			picked = append(picked, row)
		}
	}
	pickedData, err := json.Marshal(picked)
	if err != nil {
		return nil, err
	}
	var typed []reportRunRow
	if err := json.Unmarshal(pickedData, &typed); err != nil {
		return nil, err
	}
	for _, row := range typed {
		switch row.Kind {
		case "left":
			left = append(left, row)
		case "outage":
			outage = append(outage, row)
		case "trial":
			trial = append(trial, row)
		case "rounds":
			rounds = append(rounds, row)
		case "day":
			days = append(days, row)
		case "burndown":
			burndown = append(burndown, row)
		case "spec_day":
			specDay = append(specDay, row)
		case "spec_slice":
			specSlice = append(specSlice, row)
		case "model":
			models = append(models, row)
		case "outage_axis":
			axis = &row
			if err := json.Unmarshal([]byte(row.Vendors), &vendors); err != nil {
				return nil, err
			}
		case "fallback":
			fallback = &row
			if err := json.Unmarshal([]byte(row.Paths), &paths); err != nil {
				return nil, err
			}
		}
	}
	// The vendor strip (S1502): the outage rows drawn over the outage_axis row's
	// times, in UTC; no strip without a failure window.
	var strip template.HTML
	if axis != nil && len(outage) > 0 {
		from, err := time.Parse(time.RFC3339, axis.From)
		if err != nil {
			return nil, err
		}
		to, err := time.Parse(time.RFC3339, axis.To)
		if err != nil {
			return nil, err
		}
		windows := make([]outageWindow, 0, len(outage))
		for _, row := range outage {
			start, err := time.Parse(time.RFC3339, row.Start)
			if err != nil {
				return nil, err
			}
			end, err := time.Parse(time.RFC3339, row.End)
			if err != nil {
				return nil, err
			}
			windows = append(windows, outageWindow{Vendor: row.Vendor, Cause: row.Cause, Exits: row.Exits, Start: start, End: end})
		}
		strip = outageStrip(from, to, windows, time.UTC)
	}
	lv, err := liveView(r)
	if err != nil {
		return nil, err
	}
	// The left rows come ordered by state, so the states are counted in
	// leftRows' order and a state with no row has no count.
	var states []string
	byState := map[string]int{}
	for _, row := range left {
		if byState[row.State] == 0 {
			states = append(states, row.State)
		}
		byState[row.State]++
	}
	counts := make([]string, 0, len(states))
	for _, state := range states {
		counts = append(counts, fmt.Sprintf("%d %s", byState[state], state))
	}
	shown := left[:min(len(left), pageLeftRows)]
	generated := r.GeneratedAt
	if at, err := time.Parse(time.RFC3339, generated); err == nil {
		generated = at.UTC().Format("2006-01-02 15:04 UTC")
	}
	perDay, err := runsPerDayChart(days)
	if err != nil {
		return nil, err
	}
	spec, err := specChecksView(r.GeneratedAt, specDay, specSlice)
	if err != nil {
		return nil, err
	}
	slices.SortStableFunc(paths, func(a, b fallbackPath) int { return b.N - a.N })
	var meters []meterItem
	for _, p := range paths {
		meters = append(meters, meterItem{Label: p.Path, N: p.N})
	}
	view := struct {
		Report              Report
		Hard                []map[string]any
		Live, Static        bool
		Generated           string
		LeftShown           []reportRunRow
		LeftTotal, LeftMore int
		LeftCounts          string
		Outage, Trial       []reportRunRow
		Models              []reportRunRow
		Axis, Fallback      *reportRunRow
		Vendors             []string
		Target              string
		LiveRows            liveRows
		Logo                template.HTML
		Series              []string
		Spec                specView

		RunsPerDay, RunsPerDayLegend, RoundsChart, TrialOK, TrialLanded, FallbackMeters, Burndown, OutageStrip template.HTML
	}{r, hard, mode == pageLive, mode == pageStatic, generated, shown, len(left), len(left) - len(shown), strings.Join(counts, ", "), outage, trial, models, axis, fallback, vendors, target, lv, brandLogo, dashboardSeries, spec,
		perDay.SVG(), perDay.legend(), roundsChart(rounds).SVG(),
		trialChart("trial-ok", "OK share of implementer attempts", "OK", trial, func(row reportRunRow) float64 { return row.OKPct }),
		trialChart("trial-landed", "Landed share of runs", "landed", trial, func(row reportRunRow) float64 { return reportPercent(row.Landed, row.Runs) }),
		meterRows(meters), burndownChart(target, burndown), strip}
	var out bytes.Buffer
	if err := tmpl.Execute(&out, view); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}

func atomicReportWrite(path string, write func(io.Writer) error) error {
	f, err := os.CreateTemp(filepath.Dir(path), ".relay-report-*")
	if err != nil {
		return err
	}
	name := f.Name()
	defer os.Remove(name)
	defer f.Close()
	if err := write(f); err != nil {
		return err
	}
	if err := f.Sync(); err != nil {
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	return os.Rename(name, path)
}

// Write writes the data file into dir and, with html, the page that refreshes
// itself.
func Write(dir string, r Report, html bool) ([]string, error) {
	var page []byte
	if html {
		var err error
		page, err = renderReportHTML(r)
		if err != nil {
			return nil, err
		}
	}
	return writeFiles(dir, r, page)
}

// WriteStatic is Write with the static page (S1498, adj 1033).
func WriteStatic(dir string, r Report) ([]string, error) {
	page, err := StaticPage(r)
	if err != nil {
		return nil, err
	}
	return writeFiles(dir, r, page)
}

// writeFiles writes the data file and, when page is not nil, the page.
func writeFiles(dir string, r Report, page []byte) ([]string, error) {
	data, err := json.MarshalIndent(r, "", "  ")
	if err != nil {
		return nil, err
	}
	data = append(data, '\n')
	if err := os.MkdirAll(dir, 0700); err != nil {
		return nil, err
	}
	paths := []string{}
	for _, file := range []struct {
		name string
		data []byte
	}{{"relay-report.json", data}, {"relay-report.html", page}} {
		if file.data == nil {
			continue
		}
		path := filepath.Join(dir, file.name)
		if err := atomicReportWrite(path, func(w io.Writer) error { _, err := w.Write(file.data); return err }); err != nil {
			return paths, err
		}
		paths = append(paths, path)
	}
	return paths, nil
}

// Dir hashes project identities so names never become path components.
func Dir(stateDir, project string) string {
	key := sha256.Sum256([]byte(project))
	return filepath.Join(stateDir, "reports", fmt.Sprintf("%x", key))
}
