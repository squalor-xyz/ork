// SPDX-License-Identifier: GPL-3.0-or-later

package relayreport

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/squalor-xyz/ork/internal/adjcli"
	"github.com/squalor-xyz/ork/internal/runrec"
	"github.com/squalor-xyz/ork/internal/slicercli"
	"github.com/squalor-xyz/ork/internal/source"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"
)

func recordedSlicer(name string) string {
	return filepath.Join("..", "..", "testdata", "cli", "slicer", name)
}

var reportClock = time.Date(2026, 12, 3, 12, 0, 0, 0, time.UTC)

func TestReportHTMLWithoutTargetOmitsLeftSection(t *testing.T) {
	r := Build("p", "", "", &slicercli.RelayReportStats{}, []slicercli.Item{reportItem("S2", "open", "")}, nil, reportClock)
	b, err := renderReportHTML(r)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(b), "What's left for") {
		t.Fatal("page shows left section without target")
	}
}

func TestReportHTMLShowsEmptyRunSections(t *testing.T) {
	for _, want := range []string{"No failure windows in the last 24 hours.", "No fallbacks."} {
		t.Run(want, func(t *testing.T) {
			b, err := renderReportHTML(runReport(nil, nil))
			if err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(string(b), want) {
				t.Fatalf("visible page missing %q", want)
			}
		})
	}
}

func TestReportHTMLShowsRunSections(t *testing.T) {
	credit := ended("out_of_credits", -20)
	credit.Vendor = "credit-vendor"
	r := runReport([]slicercli.Item{reportItem("S1", "open", "v1.2")}, []runrec.Record{{ID: "html", Roles: []runrec.RoleRecord{attempt("codex", "gpt-x", "error", 1, -60, 5), attempt("claude", "opus-y", "ok", 1, -50, 10), credit}}})
	b, err := renderReportHTML(r)
	if err != nil {
		t.Fatal(err)
	}
	page := string(b)
	for _, want := range []string{"Title S1", "out_of_credits", `<span class="meter-label">codex/gpt-x -&gt; claude/opus-y</span><span class="meter-n">1</span>`, "1 rounds; 1 first failed; 1 fell back (100.0%)", "<th>cloud</th>"} {
		if !strings.Contains(page, want) {
			t.Errorf("visible page missing %q", want)
		}
	}
	for _, want := range []string{"What's left for v1.2", "Vendor availability", "Fallback", "Local trial", `id="snapshot-age" data-generated="` + r.GeneratedAt + `"`, "Date.now()", "age.style.color='#f6c177'", "min old)", "if(minutes>30)"} {
		if !strings.Contains(page, want) {
			t.Errorf("page missing %q", want)
		}
	}
	TestReportHTMLIsSelfContained(t)
}

// TestReportHTMLShortensOutageTimes checks that the Vendor availability table
// shows a window's start and end as MM-DD HH:MM (S960) while the axis line
// keeps the full times.
func TestReportHTMLShortensOutageTimes(t *testing.T) {
	b, err := renderReportHTML(runReport(nil, []runrec.Record{{Roles: []runrec.RoleRecord{ended("error", -60), ended("error", -30)}}}))
	if err != nil {
		t.Fatal(err)
	}
	page := string(b)
	if want := `<td>12-03 11:00</td><td class="opt">12-03 11:30</td><td class="opt">30</td>`; !strings.Contains(page, want) {
		t.Errorf("visible page missing %q", want)
	}
	if bad := "<td>2026-12-03T11:00:00Z"; strings.Contains(page, bad) {
		t.Errorf("visible page holds full time in a cell: %q", bad)
	}
	if want := "<small>2026-12-02T12:00:00Z to 2026-12-03T12:00:00Z</small>"; !strings.Contains(page, want) {
		t.Errorf("visible page missing axis line %q", want)
	}
}

// TestReportOutageStrip checks the vendor failure strip on the relay report
// (S1502): it is drawn in Vendor availability above the table when there is a
// failure window, its titles read UTC times, its hatch is defined once, and no
// strip is drawn without a window.
func TestReportOutageStrip(t *testing.T) {
	credit := ended("out_of_credits", -20)
	credit.Vendor = "credit-vendor"
	r := runReport(nil, []runrec.Record{{Roles: []runrec.RoleRecord{ended("error", -60), ended("error", -30), credit}}})
	b, err := renderReportHTML(r)
	if err != nil {
		t.Fatal(err)
	}
	page := string(b)
	vendors := pageSection(t, page, "<h2>Vendor availability</h2>")
	strip := strings.Index(vendors, `<svg role="img" aria-label="Vendor failure windows, last 24 hours"`)
	if strip < 0 {
		t.Fatalf("vendor section lacks the strip:\n%s", vendors)
	}
	if table := strings.Index(vendors, "<table"); table < strip {
		t.Error("the strip is below the vendor table")
	}
	for _, want := range []string{
		`<rect class="out credits" `,
		`<rect class="out" `,
		"<title>codex: error, 2 exits, 11:00-11:30</title>",
		"<title>credit-vendor: out_of_credits, 1 exit, 11:40-11:40</title>",
		"Gold bars are failure windows; hatched bars are out of credits.",
	} {
		if !strings.Contains(vendors, want) {
			t.Errorf("vendor section lacks %q:\n%s", want, vendors)
		}
	}
	if n := strings.Count(page, `id="credits-hatch"`); n != 1 {
		t.Errorf("page defines the credits hatch %d times, want 1", n)
	}
	for _, want := range []string{".out{fill:var(--gold)}", ".out.credits{fill:url(#credits-hatch)}"} {
		if !strings.Contains(page, want) {
			t.Errorf("page lacks the strip CSS %q", want)
		}
	}

	b, err = renderReportHTML(runReport(nil, nil))
	if err != nil {
		t.Fatal(err)
	}
	if empty := pageSection(t, string(b), "<h2>Vendor availability</h2>"); strings.Contains(empty, "<svg") {
		t.Errorf("report without a window draws a strip:\n%s", empty)
	}
}

func TestReportOutageTimeShortForm(t *testing.T) {
	for in, want := range map[string]string{
		"2026-12-03T11:00:00Z":      "12-03 11:00",
		"2026-12-03T11:00:00-05:00": "12-03 16:00",
		"soon":                      "soon",
	} {
		if got := outageTime(in); got != want {
			t.Errorf("outageTime(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestReportHTMLPutsSlicesByReleaseBesideProgress(t *testing.T) {
	r := runReport([]slicercli.Item{reportItem("S1", "open", "v1.2")}, nil)
	static, err := renderReportHTML(r)
	if err != nil {
		t.Fatal(err)
	}
	AddLive(&r, source.Snapshot{}, reportClock)
	live, err := LivePage(r)
	if err != nil {
		t.Fatal(err)
	}
	for name, b := range map[string][]byte{"static": static, "live": live} {
		t.Run(name, func(t *testing.T) {
			page := string(b)
			progress := strings.Index(page, "<h2>Progress</h2>")
			releases := strings.Index(page, "<h2>Slices by release</h2>")
			left := strings.Index(page, "<h2>What's left for v1.2</h2>")
			if progress < 0 || releases < 0 || left < 0 {
				t.Fatalf("missing section: progress=%d releases=%d left=%d", progress, releases, left)
			}
			if !(progress < releases && releases < left) {
				t.Errorf("section order: progress=%d releases=%d left=%d", progress, releases, left)
			}
			if progress < releases {
				if got := strings.Count(page[progress:releases], "<section"); got != 1 {
					t.Errorf("sections before Slices by release after Progress = %d, want 1", got)
				}
			}
		})
	}
}

func reportInputs(t *testing.T) (slicercli.RelayReportStats, []slicercli.Item) {
	t.Helper()
	var stats slicercli.RelayReportStats
	var items []slicercli.Item
	for name, dst := range map[string]any{"relay-run-stats-per-run.json": &stats, "list-all.json": &items} {
		b, err := os.ReadFile(recordedSlicer(name))
		if err != nil {
			t.Fatal(err)
		}
		if err := json.Unmarshal(b, dst); err != nil {
			t.Fatal(err)
		}
	}
	return stats, items
}

func reportRowOf(t *testing.T, r Report, kind string) map[string]any {
	t.Helper()
	for _, row := range r.Rows {
		if row["kind"] == kind {
			return row
		}
	}
	t.Fatalf("missing %s row: %+v", kind, r)
	return nil
}

func TestReportRowsFromRecordedOutput(t *testing.T) {
	stats, items := reportInputs(t)
	r := Build("p", "2026-12-03", "", &stats, items, nil, reportClock)
	if r.Version != 1 || r.Project != "p" || r.GeneratedAt != "2026-12-03T12:00:00Z" {
		t.Errorf("envelope: %+v", r)
	}
	kinds := map[string]int{}
	for _, row := range r.Rows {
		kinds[row["kind"].(string)]++
	}
	if !reflect.DeepEqual(kinds, map[string]int{"summary": 1, "progress": 1, "release": 1, "effort": 1, "rounds": 3, "day": 1, "hard": 16, "model": 3, "left": 18, "outage_axis": 1, "fallback": 1, "trial": 2}) {
		t.Errorf("row kinds: %v", kinds)
	}
	wantSummary := map[string]any{"kind": "summary", "key": "summary", "generated_at": "2026-12-03T12:00:00Z", "generated_iso": "2026-12-03T12:00:00Z", "active_runs": 0, "needs_you": 0, "behind_main": 0, "roles_running": 0, "queue_open": 0, "models_unavailable": false}
	if summary := reportRowOf(t, r, "summary"); !reflect.DeepEqual(summary, wantSummary) {
		t.Errorf("summary: %v, want %v", summary, wantSummary)
	}
	effort := reportRowOf(t, r, "effort")
	for key, want := range map[string]any{"runs": 40, "slices": 16, "first_pass": 10, "first_pass_runs": 12, "fix_rounds": 2, "avg_rounds": 0.35, "max_rounds": 2, "gate_runs": 12, "reviewer_runs": 0, "ui_runs": 0, "tokens_m": 0, "since": "2026-12-03"} {
		t.Run(key, func(t *testing.T) {
			if !reflect.DeepEqual(effort[key], want) {
				t.Fatalf("%s = %v, want %v", key, effort[key], want)
			}
		})
	}
	if d := reportRowOf(t, r, "day"); d["day"] != "2026-12-03" || d["committed"] != 30 || d["other"] != 10 {
		t.Errorf("day: %v", d)
	}
	if p := reportRowOf(t, r, "progress"); p["open"] != 18 || p["retired"] != 12 || p["done"] != 0 {
		t.Errorf("progress: %v", p)
	}
}

func reportItem(id, status, release string) slicercli.Item {
	return slicercli.Item{ID: id, Title: "Title " + id, Status: status, Fields: slicercli.Fields{ReleaseTarget: release}}
}

func TestReportReleaseProgressExcludesRetired(t *testing.T) {
	items := []slicercli.Item{reportItem("S1", "done", "v1.2"), reportItem("S2", "open", "v1.2"), reportItem("S3", "retired", "v1.2"), reportItem("S4", "done", "v1.10"), reportItem("S5", "started", "v1.10")}
	r := Build("p", "", "", &slicercli.RelayReportStats{}, items, nil, reportClock)
	if p := reportRowOf(t, r, "progress"); p["done"] != 2 || p["open"] != 2 || p["retired"] != 1 || p["scope"] != 4 || p["percent"] != float64(50) {
		t.Errorf("progress: %v", p)
	}
	rel := reportRowOf(t, r, "release")
	if rel["release"] != "v1.2" || rel["done"] != 1 || rel["open"] != 1 || rel["retired"] != 1 || rel["scope"] != 2 || rel["percent"] != float64(50) || rel["target"] != true {
		t.Errorf("release: %v", rel)
	}
	r = Build("p", "", "v1.10", &slicercli.RelayReportStats{}, items, nil, reportClock)
	for _, row := range r.Rows {
		if row["kind"] == "release" && row["target"] != (row["release"] == "v1.10") {
			t.Errorf("explicit target: %v", row)
		}
	}
}

func TestReportFirstPassCountsPassRunsOnly(t *testing.T) {
	base := []slicercli.RelayRunStats{{ID: "r1", Outcome: "pass", ImplementerRounds: 1}, {ID: "r2", Outcome: "pass", ImplementerRounds: 2, FixRounds: 1}}
	for _, extra := range []slicercli.RelayRunStats{{Outcome: "stopped", ImplementerRounds: 1}, {Outcome: "fail", ImplementerRounds: 1}, {Outcome: "pass"}} {
		stats := &slicercli.RelayReportStats{PerRun: append(append([]slicercli.RelayRunStats{}, base...), extra)}
		r := Build("p", "", "", stats, nil, nil, reportClock)
		e := reportRowOf(t, r, "effort")
		if e["first_pass"] != 1 || e["first_pass_runs"] != 2 || e["first_pass_pct"] != float64(50) {
			t.Errorf("%+v: %v", extra, e)
		}
	}
}

func TestReportWithoutByModelOmitsModelRows(t *testing.T) {
	r := Build("p", "", "", &slicercli.RelayReportStats{}, nil, nil, reportClock)
	if reportRowOf(t, r, "summary")["models_unavailable"] != true {
		t.Error("models_unavailable is not true")
	}
	for _, row := range r.Rows {
		if row["kind"] == "model" {
			t.Fatal("unexpected model row")
		}
	}
}

// modelReport is a report whose slicer stats hold an implementer row and a
// gate row of by_model.
func modelReport() Report {
	stats := &slicercli.RelayReportStats{ByModel: []slicercli.RelayModelStats{
		{Role: "implementer", Vendor: "claude", Model: "sonnet", Steps: 4, Done: 3, Fail: 1, Runs: 3, FirstPass: 2, FixRounds: 1},
		{Role: "gate", Vendor: "codex", Model: "gpt-6.1-sol", Steps: 3, Done: 3, GatePass: 2, GateFail: 1, Runs: 3},
	}}
	return Build("p", "", "", stats, nil, nil, reportClock)
}

func TestReportModelRowsFollowByModel(t *testing.T) {
	r := modelReport()
	var got []map[string]any
	for _, row := range r.Rows {
		if row["kind"] == "model" {
			got = append(got, row)
		}
	}
	want := []map[string]any{
		{"kind": "model", "key": "model:implementer:claude:sonnet", "role": "implementer", "vendor": "claude", "model": "sonnet", "steps": 4, "done": 3, "fail": 1, "gate_pass": 0, "gate_fail": 0, "runs": 3, "first_pass": 2, "fix_rounds": 1, "ok_pct": float64(75)},
		{"kind": "model", "key": "model:gate:codex:gpt-6.1-sol", "role": "gate", "vendor": "codex", "model": "gpt-6.1-sol", "steps": 3, "done": 3, "fail": 0, "gate_pass": 2, "gate_fail": 1, "runs": 3, "first_pass": 0, "fix_rounds": 0, "ok_pct": float64(100)},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("model rows:\n got %v\nwant %v", got, want)
	}
	if reportRowOf(t, r, "summary")["models_unavailable"] != false {
		t.Error("models_unavailable is not false with by_model rows")
	}

	empty := Build("p", "", "", &slicercli.RelayReportStats{ByModel: []slicercli.RelayModelStats{}}, nil, nil, reportClock)
	if rows := liveRowsOf(empty, "model"); len(rows) != 0 {
		t.Errorf("model rows for empty by_model: %v", rows)
	}
	if reportRowOf(t, empty, "summary")["models_unavailable"] != false {
		t.Error("models_unavailable is not false with an empty by_model")
	}
}

func TestReportHTMLModelsTable(t *testing.T) {
	dir := t.TempDir()
	if _, err := Write(dir, modelReport(), true); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(filepath.Join(dir, "relay-report.html"))
	if err != nil {
		t.Fatal(err)
	}
	page := string(b)
	start := strings.Index(page, "<h2>Models</h2>")
	if start < 0 {
		t.Fatal("page has no Models section")
	}
	section := page[start:]
	section = section[:strings.Index(section, "</section>")]
	for _, want := range []string{
		"<td>implementer</td>", "<td class=\"opt\">claude</td>", "<td>sonnet</td>", "<td>4</td>", "<td>75%</td>", "<td>0 / 0</td>", "<td>2</td>", "<td>1</td>",
		"<td>gate</td>", "<td class=\"opt\">codex</td>", "<td>gpt-6.1-sol</td>", "<td>3</td>", "<td>100%</td>", "<td>2 / 1</td>",
		"<small>", "slicer relay-run stats",
	} {
		if !strings.Contains(section, want) {
			t.Errorf("Models section missing %q: %s", want, section)
		}
	}
	if strings.Index(page, "<h2>Most fix rounds</h2>") > start {
		t.Error("Models section is not after Most fix rounds")
	}
	for _, banned := range []string{"Models unavailable", "S916"} {
		if strings.Contains(page, banned) {
			t.Errorf("page holds %q", banned)
		}
	}

	dir = t.TempDir()
	if _, err := Write(dir, Build("p", "", "", &slicercli.RelayReportStats{}, nil, nil, reportClock), true); err != nil {
		t.Fatal(err)
	}
	b, err = os.ReadFile(filepath.Join(dir, "relay-report.html"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(b), "<h2>Models</h2>") {
		t.Error("page without by_model has a Models section")
	}
}

func TestReportDayUsesUTCEndAndHardRowsSumBySlice(t *testing.T) {
	stats := &slicercli.RelayReportStats{PerRun: []slicercli.RelayRunStats{
		{ID: "r1", Items: []string{"S1"}, Outcome: "pass", EndedAt: "2026-12-02T23:30:00-02:00", ImplementerRounds: 3, FixRounds: 2},
		{ID: "r2", Items: []string{"S1"}, Outcome: "fail", EndedAt: "2026-12-03T02:00:00Z", ImplementerRounds: 2, FixRounds: 1},
	}}
	r := Build("p", "", "", stats, []slicercli.Item{reportItem("S1", "done", "v1.2")}, nil, reportClock)
	if d := reportRowOf(t, r, "day"); d["day"] != "2026-12-03" || d["committed"] != 1 || d["other"] != 1 {
		t.Errorf("UTC day: %v", d)
	}
	if h := reportRowOf(t, r, "hard"); h["slice"] != "S1" || h["title"] != "Title S1" || h["runs"] != 2 || h["fix_rounds"] != 3 {
		t.Errorf("hard: %v", h)
	}
	rounds := map[int]int{}
	for _, row := range r.Rows {
		if row["kind"] == "rounds" {
			rounds[row["rounds"].(int)] = row["runs"].(int)
		}
	}
	if !reflect.DeepEqual(rounds, map[int]int{2: 1, 3: 1}) {
		t.Errorf("rounds: %v", rounds)
	}
}

func TestReportHTMLIsSelfContained(t *testing.T) {
	stats, items := reportInputs(t)
	r := Build("</script><img src=x>", "", "", &stats, items, nil, reportClock)
	dir := t.TempDir()
	if _, err := Write(dir, r, true); err != nil {
		t.Fatal(err)
	}
	page, err := os.ReadFile(filepath.Join(dir, "relay-report.html"))
	if err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(dir, "relay-report.json"))
	if err != nil {
		t.Fatal(err)
	}
	html := string(page)
	if want := "10 / 12 pass runs with an implementer round"; !strings.Contains(html, want) {
		t.Errorf("page missing %q", want)
	}
	checkSelfContained(t, html, data)
	var file Report
	if err := json.Unmarshal(data, &file); err != nil {
		t.Fatal(err)
	}
	built, err := json.Marshal(r.Rows)
	if err != nil {
		t.Fatal(err)
	}
	var want []map[string]any
	if err := json.Unmarshal(built, &want); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(file.Rows, want) {
		t.Errorf("JSON file rows differ from Build's: %d rows, want %d", len(file.Rows), len(want))
	}
}

func TestReportPageHasNoEmbeddedData(t *testing.T) {
	r := runReport([]slicercli.Item{reportItem("S1", "open", "v1.2")}, nil)
	for name, render := range map[string]func(Report) ([]byte, error){"refresh": renderReportHTML, "live": LivePage} {
		b, err := render(r)
		if err != nil {
			t.Fatal(err)
		}
		for _, bad := range []string{"report-data", "application/json"} {
			if strings.Contains(string(b), bad) {
				t.Errorf("%s page holds %q", name, bad)
			}
		}
	}
}

func TestReportLeftCountsAndFirstTen(t *testing.T) {
	// leftFixture has running slices (the highest ids), needs-owner slices
	// next and ready slices last by id, so row order differs from item order.
	leftFixture := func(ready, owner, running int) Report {
		var items []slicercli.Item
		var runs []runrec.Record
		for i := 1; i <= ready+owner+running; i++ {
			item := reportItem(fmt.Sprintf("S%02d", i), "open", "v1.2")
			item.HasSlice = true
			switch {
			case i > ready+owner:
				runs = append(runs, runrec.Record{ID: "r" + item.ID, Item: item.ID, State: runrec.StateImplement})
			case i > ready:
				item.Fields.Flags = []string{"needs-owner"}
			}
			items = append(items, item)
		}
		return runReport(items, runs)
	}
	section := func(t *testing.T, r Report) string {
		t.Helper()
		b, err := renderReportHTML(r)
		if err != nil {
			t.Fatal(err)
		}
		return liveSection(string(b), "What's left for v1.2")
	}
	ids := func(section string) []string {
		var got []string
		for _, part := range strings.Split(section, "<tr><td>")[1:] {
			id, _, _ := strings.Cut(part, "</td>")
			got = append(got, id)
		}
		return got
	}

	t.Run("more than ten", func(t *testing.T) {
		s := section(t, leftFixture(10, 1, 3))
		count := strings.Index(s, "<p>14 open: 3 running, 1 needs owner, 10 ready.</p>")
		if count < 0 || count > strings.Index(s, "<table>") {
			t.Errorf("count line missing or below the table: %s", s)
		}
		want := []string{"S12", "S13", "S14", "S11", "S01", "S02", "S03", "S04", "S05", "S06"}
		if got := ids(s); !reflect.DeepEqual(got, want) {
			t.Errorf("rows = %v, want %v", got, want)
		}
		if !strings.Contains(s, "</table><p>4 more in relay-report.json.</p>") {
			t.Errorf("more line missing after the table: %s", s)
		}
	})
	t.Run("ten", func(t *testing.T) {
		s := section(t, leftFixture(10, 0, 0))
		if !strings.Contains(s, "<p>10 open: 10 ready.</p>") {
			t.Errorf("count line missing: %s", s)
		}
		if got := ids(s); len(got) != 10 {
			t.Errorf("rows = %v, want 10", got)
		}
		if strings.Contains(s, "more in relay-report.json") {
			t.Errorf("more line with 10 rows: %s", s)
		}
	})
}

func TestReportStaticPage(t *testing.T) {
	b, err := StaticPage(runReport([]slicercli.Item{reportItem("S1", "open", "v1.2")}, nil))
	if err != nil {
		t.Fatal(err)
	}
	page := string(b)
	for _, bad := range []string{"<script", `http-equiv="refresh"`, "sessionStorage", "report-data", "application/json", "snapshot-age", "Refreshes every 30 seconds"} {
		if strings.Contains(page, bad) {
			t.Errorf("static page holds %q", bad)
		}
	}
	for _, want := range []string{"<p>Generated 2026-12-03 12:00 UTC. Static copy; it does not refresh.</p>", "<h2>Progress</h2>", "<h2>Most fix rounds</h2>", "stay zero in the report file", "</main></body></html>"} {
		if !strings.Contains(page, want) {
			t.Errorf("static page missing %q", want)
		}
	}
}

func TestReportPageHasNoBlankLines(t *testing.T) {
	reports := map[string]Report{
		"open target": runReport([]slicercli.Item{
			reportItem("S1", "open", "v1.2"), reportItem("S2", "done", "v1.2"),
			reportItem("S3", "done", "v1.3"), reportItem("S4", "open", "v1.3"),
			reportItem("S5", "done", "v1.1"),
		}, nil),
		"done target": runReport([]slicercli.Item{
			reportItem("S1", "done", "v1.2"), reportItem("S2", "done", "v1.2"),
			reportItem("S3", "done", "v1.3"), reportItem("S4", "open", "v1.3"),
			reportItem("S5", "done", "v1.1"),
		}, nil),
	}
	pages := map[string]func(Report) ([]byte, error){
		"static":     StaticPage,
		"refreshing": renderReportHTML,
		"live":       LivePage,
	}
	for mode, render := range pages {
		for name, r := range reports {
			b, err := render(r)
			if err != nil {
				t.Fatal(err)
			}
			page := strings.TrimSuffix(string(b), "\n")
			for i, line := range strings.Split(page, "\n") {
				if strings.TrimSpace(line) == "" {
					t.Errorf("%s page for %s report: blank line %d", mode, name, i+1)
					break
				}
			}
			for _, want := range []string{"<h2>Progress</h2>", "Target v1.2:"} {
				if !strings.Contains(page, want) {
					t.Errorf("%s page for %s report missing %q", mode, name, want)
				}
			}
		}
	}
}

func TestWriteStatic(t *testing.T) {
	r := runReport([]slicercli.Item{reportItem("S1", "open", "v1.2")}, nil)
	plain, dir := t.TempDir(), filepath.Join(t.TempDir(), "new")
	if _, err := Write(plain, r, true); err != nil {
		t.Fatal(err)
	}
	paths, err := WriteStatic(dir, r)
	if err != nil {
		t.Fatal(err)
	}
	jsonPath, htmlPath := filepath.Join(dir, "relay-report.json"), filepath.Join(dir, "relay-report.html")
	if want := []string{jsonPath, htmlPath}; !reflect.DeepEqual(paths, want) {
		t.Errorf("paths = %v, want %v", paths, want)
	}
	static, err := StaticPage(r)
	if err != nil {
		t.Fatal(err)
	}
	wantData, err := os.ReadFile(filepath.Join(plain, "relay-report.json"))
	if err != nil {
		t.Fatal(err)
	}
	for path, want := range map[string][]byte{jsonPath: wantData, htmlPath: static} {
		got, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(got, want) {
			t.Errorf("%s differs: %s", filepath.Base(path), got)
		}
	}
}

// TestReportPageTicksSnapshotAge checks that the static and the live page
// count the snapshot age again every minute, not only at load (S959).
func TestReportPageTicksSnapshotAge(t *testing.T) {
	static, err := renderReportHTML(runReport([]slicercli.Item{reportItem("S1", "open", "v1.2")}, nil))
	if err != nil {
		t.Fatal(err)
	}
	live, err := LivePage(liveFixture())
	if err != nil {
		t.Fatal(err)
	}
	for name, page := range map[string][]byte{"static": static, "live": live} {
		html := string(page)
		for _, want := range []string{"function showAge(", "setInterval(showAge,60000)", "showAge();", "if(minutes>30)", "min old)", "Date.now()"} {
			if !strings.Contains(html, want) {
				t.Errorf("%s page missing %q", name, want)
			}
		}
	}
}

// checkSelfContained checks that a page loads nothing from outside, escapes
// its content and embeds no copy of the rows, and that data, the file beside
// it, parses as the report.
func checkSelfContained(t *testing.T, html string, data []byte) {
	t.Helper()
	for _, bad := range []string{"<script src", "<link", "http://", "https://", "</script><img src=x>"} {
		if strings.Contains(html, bad) {
			t.Errorf("external or unsafe content %q", bad)
		}
	}
	for _, want := range []string{"#0f1419", "#18242d", "#6ee7d2", "width=device-width", "min-width:0"} {
		if !strings.Contains(html, want) {
			t.Errorf("page missing %q", want)
		}
	}
	if strings.Contains(html, "report-data") {
		t.Error("page embeds report-data")
	}
	var got Report
	if err := json.Unmarshal(data, &got); err != nil {
		t.Fatal(err)
	}
	if got.Version != 1 || len(got.Rows) == 0 {
		t.Errorf("data is not the report: version %d, %d rows", got.Version, len(got.Rows))
	}
}

func TestLivePageShowsLiveSections(t *testing.T) {
	r := liveFixture()
	r.Project = "</script><img src=x>"
	b, err := LivePage(r)
	if err != nil {
		t.Fatal(err)
	}
	data, err := json.Marshal(r)
	if err != nil {
		t.Fatal(err)
	}
	page := string(b)
	checkSelfContained(t, page, data)
	for _, want := range []string{
		"<h2>Stuck</h2>", `<td class="fit">S2</td><td class="fit">owner</td><td>Which option?</td><td class="fit">15</td>`,
		"<h2>Running now</h2>", "S1 Running slice: implement, round 1, up 40 min; implementer claude/opus 39 min",
		"<h2>Needs you</h2>", "adj 7 Which stat? (recommend: keep)", "S4 Flagged slice", "1 tool feedback question open.",
		"<h2>Vendors out</h2>", "grok since 2026-12-03T11:40:00Z until back: rate limit",
		"Rows as of " + r.GeneratedAt, "Served live by ork dashboard --project NAME;",
		"reloads when a run, an open decision or a slice of this project changes.",
		".warn{color:var(--gold);overflow-wrap:anywhere}",
	} {
		if !strings.Contains(page, want) {
			t.Errorf("live page missing %q", want)
		}
	}
	for _, bad := range []string{"Nothing running.", "No vendor is out.", "stay zero in the report file"} {
		if strings.Contains(page, bad) {
			t.Errorf("live page with rows shows %q", bad)
		}
	}
	if i, j := strings.Index(page, "<h2>Stuck</h2>"), strings.Index(page, "<h2>Progress</h2>"); i < 0 || i > j {
		t.Error("live sections do not come before Progress")
	}

	b, err = renderReportHTML(r)
	if err != nil {
		t.Fatal(err)
	}
	static := string(b)
	for _, bad := range []string{"<h2>Stuck</h2>", "<h2>Running now</h2>", "<h2>Needs you</h2>", "<h2>Vendors out</h2>"} {
		if strings.Contains(static, bad) {
			t.Errorf("static page holds the live heading %q", bad)
		}
	}
	if !strings.Contains(static, "Live rows (stuck runs, running now, needs you, vendors out) are on the served page (ork dashboard --project NAME) and stay zero in the report file.") {
		t.Error("static page lost its closing note")
	}

	empty := liveReport()
	AddLive(&empty, source.Snapshot{}, reportClock)
	b, err = LivePage(empty)
	if err != nil {
		t.Fatal(err)
	}
	page = string(b)
	for _, want := range []string{"Nothing running.", "No vendor is out.", "Nothing needs you."} {
		if !strings.Contains(page, want) {
			t.Errorf("empty live page missing %q", want)
		}
	}
	if strings.Contains(page, "<h2>Stuck</h2>") {
		t.Error("empty live page shows a Stuck section")
	}

	errs := liveReport()
	AddLive(&errs, source.Snapshot{EngineRunsError: "run store: bad record"}, reportClock)
	b, err = LivePage(errs)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(b), "Live data incomplete: runs: run store: bad record") {
		t.Error("live page does not show the live_error row")
	}
}

// liveSection is the text of the live page section under heading, empty when
// the page has no such section.
func liveSection(page, heading string) string {
	_, rest, ok := strings.Cut(page, "<h2>"+heading+"</h2>")
	if !ok {
		return ""
	}
	section, _, _ := strings.Cut(rest, "</section>")
	return section
}

func TestLivePageSaysWhatIsNotKnown(t *testing.T) {
	const (
		running = "Nothing running."
		needs   = "Nothing needs you."
		vendors = "No vendor is out."
		count   = "tool feedback question"
	)
	for _, tc := range []struct {
		name string
		add  func(r *Report)
		// want maps a heading to the text its section holds; bad to text it must not hold.
		want, bad map[string][]string
	}{
		{"daemon", func(r *Report) { AddLiveError(r, "daemon", errors.New("no daemon answers")) },
			map[string][]string{"Stuck": {"Not known: daemon could not be read."}, "Running now": {"Not known: daemon could not be read."}, "Needs you": {"Not known: daemon could not be read."}, "Vendors out": {"Not known: daemon could not be read."}},
			map[string][]string{"Running now": {running}, "Needs you": {needs, count}, "Vendors out": {vendors}}},
		{"runs", func(r *Report) { AddLive(r, source.Snapshot{EngineRunsError: "run store: bad record"}, reportClock) },
			map[string][]string{"Stuck": {"Not known: runs could not be read."}, "Running now": {"Not known: runs could not be read."}, "Needs you": {needs, "0 tool feedback questions open."}, "Vendors out": {vendors}},
			map[string][]string{"Running now": {running}}},
		{"open", func(r *Report) {
			AddLive(r, source.Snapshot{Open: source.Result[[]adjcli.Record]{Err: errors.New("adj went away")}}, reportClock)
		},
			map[string][]string{"Running now": {running}, "Needs you": {"Not known: open could not be read."}, "Vendors out": {vendors}},
			map[string][]string{"Needs you": {needs, count}}},
		{"items", func(r *Report) {
			AddLive(r, source.Snapshot{Items: source.Result[[]slicercli.Item]{Err: errors.New("slicer went away")}}, reportClock)
		},
			map[string][]string{"Needs you": {"Not known: items could not be read.", "0 tool feedback questions open."}},
			map[string][]string{"Needs you": {needs}}},
		{"partial runs", func(r *Report) {
			AddLive(r, source.Snapshot{EngineRuns: []source.EngineRun{{ID: "r1", Item: "S1", State: runrec.StateImplement, CreatedAt: reportClock}}, EngineRunsError: "run store: bad record"}, reportClock)
		},
			map[string][]string{"Running now": {"S1: implement", "Not known: runs could not be read."}},
			map[string][]string{"Running now": {running}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := liveReport()
			tc.add(&r)
			b, err := LivePage(r)
			if err != nil {
				t.Fatal(err)
			}
			page := string(b)
			for heading, texts := range tc.want {
				section := liveSection(page, heading)
				for _, text := range texts {
					if !strings.Contains(section, text) {
						t.Errorf("%s section missing %q: %q", heading, text, section)
					}
				}
			}
			for heading, texts := range tc.bad {
				section := liveSection(page, heading)
				for _, text := range texts {
					if strings.Contains(section, text) {
						t.Errorf("%s section holds %q: %q", heading, text, section)
					}
				}
			}
		})
	}
}

func TestReportHTMLRefreshesItself(t *testing.T) {
	r := Build("p", "", "", &slicercli.RelayReportStats{}, nil, nil, reportClock)
	b, err := renderReportHTML(r)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`http-equiv="refresh" content="30"`, "sessionStorage.setItem", "sessionStorage.getItem", "scrollTo", "addEventListener('beforeunload'", "addEventListener('load'"} {
		if !strings.Contains(string(b), want) {
			t.Errorf("refresh missing %q", want)
		}
	}
}

func TestReportReleaseRingShowsProgress(t *testing.T) {
	r := Build("p", "", "", &slicercli.RelayReportStats{}, []slicercli.Item{reportItem("S1", "done", "v1.2"), reportItem("S2", "open", "v1.2")}, nil, reportClock)
	b, err := renderReportHTML(r)
	if err != nil {
		t.Fatal(err)
	}
	page := string(b)
	if !strings.Contains(page, "conic-gradient(var(--teal) 50%,var(--surface2) 0)") {
		t.Fatalf("ring does not show the 50 percent target")
	}
	if strings.Contains(page, "solid var(--teal)") || strings.Contains(page, "solid #6ee7d2") {
		t.Error("ring has a solid accent border that always looks complete")
	}
	if !strings.Contains(page, ".ring span{width:100px;height:100px;border-radius:50%;background:var(--surface);") {
		t.Error("ring number is not on an inner surface disc")
	}
}

// relayPages renders the three forms of the relay report page, by name: the
// refreshing file, the served page and the published static copy (S1498).
func relayPages(t *testing.T) map[string]string {
	t.Helper()
	pages := map[string]string{}
	for name, render := range map[string]func(Report) ([]byte, error){"refreshing": renderReportHTML, "live": LivePage, "static": StaticPage} {
		b, err := render(liveFixture())
		if err != nil {
			t.Fatal(err)
		}
		pages[name] = string(b)
	}
	return pages
}

// The relay report uses the adj 945 palette, as the all-projects page does
// (TestDashboardPageBrandPalette). The inline logo has its own colors (adj
// 1035), so the color scan leaves it out.
func TestReportPageBrandPalette(t *testing.T) {
	for name, page := range relayPages(t) {
		rest := strings.Replace(page, string(brandLogo), "", 1)
		for _, color := range dashboardColor.FindAllString(rest, -1) {
			if !slices.Contains(brandColors, strings.ToLower(color)) {
				t.Errorf("%s page uses %s, which is not a squalor core or series color", name, color)
			}
		}
		for _, want := range []string{
			`font-family:"Avenir Next", "Segoe UI", "Helvetica Neue", sans-serif`, `letter-spacing:.14em`, `>SQUALOR / Relay progress<`,
			`h2{font-size:20px;margin-top:0;color:var(--teal)}`, `progress{width:100%;height:12px;appearance:none;border:0;background:var(--surface2)}`,
			`progress::-webkit-progress-bar{background:var(--surface2)}`, `progress::-webkit-progress-value{background:var(--teal)}`, `progress::-moz-progress-bar{background:var(--teal)}`,
			`border:1px solid var(--surface2)`, `border-bottom:1px solid var(--surface2)`,
		} {
			if !strings.Contains(page, want) {
				t.Errorf("%s page lacks %q", name, want)
			}
		}
		for _, banned := range []string{"#f5b14c", "#31434e", "#bbcad4", "system-ui"} {
			if strings.Contains(page, banned) {
				t.Errorf("%s page holds %q", name, banned)
			}
		}
	}
}

// Every relay report page shows the ork mark once, inline, before the label
// (adj 1035), and the mark loads nothing.
func TestReportPageLogo(t *testing.T) {
	checkBrandLogo(t)
	for name, page := range relayPages(t) {
		if n := strings.Count(page, string(brandLogo)); brandLogo == "" || n != 1 {
			t.Errorf("%s page holds the logo %d times, want 1", name, n)
			continue
		}
		if want := `<div class="label brand">` + string(brandLogo) + `<span>SQUALOR / Relay progress</span></div>`; !strings.Contains(page, want) {
			t.Errorf("%s page does not hold the logo in the header label before its text", name)
		}
		checkBrandCSS(t, name, page)
		for _, banned := range []string{"<?xml", "<image", "href="} {
			if strings.Contains(page, banned) {
				t.Errorf("%s page holds %q", name, banned)
			}
		}
	}
}

// The relay report says nothing of the held S916 model rows; the data file
// still sets models_unavailable.
func TestReportPageNoS916Line(t *testing.T) {
	for name, page := range relayPages(t) {
		for _, banned := range []string{"Models unavailable", "S916"} {
			if strings.Contains(page, banned) {
				t.Errorf("%s page holds %q", name, banned)
			}
		}
	}
	if data, err := json.Marshal(liveFixture()); err != nil || !strings.Contains(string(data), `"models_unavailable":true`) {
		t.Errorf("data lost models_unavailable (err %v)", err)
	}
}

func TestReportHTMLRoundsMeanToOneDecimal(t *testing.T) {
	stats := &slicercli.RelayReportStats{PerRun: []slicercli.RelayRunStats{
		{ID: "r1", Items: []string{"S1"}, Outcome: "pass", ImplementerRounds: 1},
		{ID: "r2", Items: []string{"S2"}, Outcome: "pass", ImplementerRounds: 2},
		{ID: "r3", Items: []string{"S2"}, Outcome: "pass", ImplementerRounds: 2},
	}}
	b, err := renderReportHTML(Build("p", "", "", stats, nil, nil, reportClock))
	if err != nil {
		t.Fatal(err)
	}
	// The data file keeps full precision; only the page rounds.
	page := string(b)
	if !strings.Contains(page, "1.7 mean rounds") || strings.Contains(page, "1.666") {
		t.Errorf("mean rounds not shown to one decimal: %s", page)
	}
}

func TestReportHTMLShowsTopTenHardRows(t *testing.T) {
	stats := &slicercli.RelayReportStats{}
	for i := 1; i <= 12; i++ {
		id := fmt.Sprintf("S%02d", i)
		stats.PerRun = append(stats.PerRun, slicercli.RelayRunStats{ID: "r" + id, Items: []string{id}, Outcome: "pass", ImplementerRounds: i, FixRounds: i - 1})
	}
	r := Build("p", "", "", stats, nil, nil, reportClock)
	hard := 0
	for _, row := range r.Rows {
		if row["kind"] == "hard" {
			hard++
		}
	}
	if hard != 12 {
		t.Fatalf("data rows: %d hard rows, want 12", hard)
	}
	b, err := renderReportHTML(r)
	if err != nil {
		t.Fatal(err)
	}
	_, section, _ := strings.Cut(string(b), "<h2>Most fix rounds</h2>")
	section, _, _ = strings.Cut(section, "</section>")
	if n := strings.Count(section, "<tr><td>S"); n != 10 {
		t.Errorf("page shows %d hard rows, want 10", n)
	}
	if !strings.Contains(section, "<td>S12</td>") || strings.Contains(section, "<td>S02</td>") || strings.Contains(section, "<td>S01</td>") {
		t.Errorf("page does not show the 10 slices with the most fix rounds: %s", section)
	}
	if !strings.Contains(section, "The 10 slices with the most fix rounds, summed across their ended runs. The data file holds every slice.") {
		t.Error("caption does not describe the top 10")
	}
}

// chartSections returns the section under heading on each of the three forms
// of the relay report page of r, by form.
func chartSections(t *testing.T, r Report, heading string) map[string]string {
	t.Helper()
	sections := map[string]string{}
	for name, render := range map[string]func(Report) ([]byte, error){"refreshing": renderReportHTML, "live": LivePage, "static": StaticPage} {
		b, err := render(r)
		if err != nil {
			t.Fatal(err)
		}
		sections[name] = liveSection(string(b), heading)
	}
	return sections
}

// barParts returns each rect of svg as "CLASS TITLE".
func barParts(svg string) []string {
	var parts []string
	for _, rect := range barRects(svg) {
		// CLASS x y width height TITLE
		f := strings.SplitN(rect, " ", 6)
		parts = append(parts, f[0]+" "+f[5])
	}
	return parts
}

func TestReportRunsPerDayChart(t *testing.T) {
	// 21 calendar days from 11-12 with no run on 11-22: 20 day rows. The
	// newest 14 days are 11-19 to 12-02.
	first := time.Date(2026, 11, 12, 10, 0, 0, 0, time.UTC)
	stats := &slicercli.RelayReportStats{}
	run := func(offset int, outcome string) {
		stats.PerRun = append(stats.PerRun, slicercli.RelayRunStats{ID: fmt.Sprintf("r%d", len(stats.PerRun)), Outcome: outcome, EndedAt: first.AddDate(0, 0, offset).Format(time.RFC3339)})
	}
	for offset := range 21 {
		switch offset {
		case 10: // 11-22
		case 8: // 11-20
			run(offset, "fail")
		case 20: // 12-02
			run(offset, "pass")
			run(offset, "pass")
			run(offset, "stopped")
		default:
			run(offset, "pass")
		}
	}
	r := Build("p", "", "", stats, nil, nil, reportClock)
	days := 0
	for _, row := range r.Rows {
		if row["kind"] == "day" {
			days++
		}
	}
	if days != 20 {
		t.Fatalf("%d day rows, want 20", days)
	}
	want := []string{"p0 committed: 1, 11-19", "p1 other: 1, 11-20", "p0 committed: 1, 11-21"}
	for _, day := range []string{"11-23", "11-24", "11-25", "11-26", "11-27", "11-28", "11-29", "11-30", "12-01"} {
		want = append(want, "p0 committed: 1, "+day)
	}
	want = append(want, "p0 committed: 2, 12-02", "p1 other: 1, 12-02")
	for name, s := range chartSections(t, r, "Runs per day") {
		if n := strings.Count(s, "<svg"); n != 1 || !strings.Contains(s, `role="img" aria-label="Runs per day, committed and other">`) {
			t.Errorf("%s: section has %d svg, want the one runs chart: %s", name, n, s)
		}
		if got := barParts(s); !reflect.DeepEqual(got, want) {
			t.Errorf("%s: bar parts = %q, want %q", name, got, want)
		}
		texts := barTexts(s)
		for _, label := range []string{"48 146 start 11-19", "720 146 end 12-02"} {
			if !slices.Contains(texts, label) {
				t.Errorf("%s: texts %q lack %q", name, texts, label)
			}
		}
		if legend := `<span><span class="swatch p0"></span>committed </span><span><span class="swatch p1"></span>other </span>`; !strings.Contains(s, legend) {
			t.Errorf("%s: legend missing: %s", name, s)
		}
		if strings.Contains(s, "<table") {
			t.Errorf("%s: section keeps a table", name)
		}
		if !strings.Contains(s, "Committed counts outcome pass; other counts every other outcome.") {
			t.Errorf("%s: section lost its note", name)
		}
	}

	// A history younger than 14 days keeps the 14 slots, with the older
	// ones empty.
	young := Build("p", "", "", &slicercli.RelayReportStats{PerRun: stats.PerRun[len(stats.PerRun)-3:]}, nil, nil, reportClock)
	for name, s := range chartSections(t, young, "Runs per day") {
		if got, want := barParts(s), []string{"p0 committed: 2, 12-02", "p1 other: 1, 12-02"}; !reflect.DeepEqual(got, want) {
			t.Errorf("%s: one day: bar parts = %q, want %q", name, got, want)
		}
		if texts := barTexts(s); !slices.Contains(texts, "48 146 start 11-19") {
			t.Errorf("%s: one day: texts %q do not start 13 days before it", name, texts)
		}
	}
}

func TestReportRoundsChart(t *testing.T) {
	stats := &slicercli.RelayReportStats{}
	for _, n := range []int{3, 1, 0, 1, 3, 1} {
		stats.PerRun = append(stats.PerRun, slicercli.RelayRunStats{ID: fmt.Sprintf("r%d", len(stats.PerRun)), Outcome: "pass", ImplementerRounds: n})
	}
	for name, s := range chartSections(t, Build("p", "", "", stats, nil, nil, reportClock), "Rounds per run") {
		if n := strings.Count(s, "<svg"); n != 1 || !strings.Contains(s, `role="img" aria-label="Runs by implementer round count">`) {
			t.Errorf("%s: section has %d svg, want the one rounds chart: %s", name, n, s)
		}
		if got, want := barParts(s), []string{"p0 runs: 1, 0", "p0 runs: 3, 1", "p0 runs: 2, 3"}; !reflect.DeepEqual(got, want) {
			t.Errorf("%s: bar parts = %q, want %q", name, got, want)
		}
		var labels []string
		for _, text := range barTexts(s) {
			if f := strings.SplitN(text, " ", 4); f[1] == "146" {
				labels = append(labels, f[3])
			}
		}
		if want := []string{"0", "1", "3"}; !reflect.DeepEqual(labels, want) {
			t.Errorf("%s: labels = %q, want %q", name, labels, want)
		}
		if strings.Contains(s, "<table") {
			t.Errorf("%s: section keeps a table", name)
		}
		if !strings.Contains(s, "Ended runs grouped by implementer round count, including zero.") {
			t.Errorf("%s: section lost its note", name)
		}
	}
}

func TestReportTrialCharts(t *testing.T) {
	report := func(local, cloud map[string]any) Report {
		r := Report{Version: 1, Project: "p", GeneratedAt: "2026-12-03T12:00:00Z"}
		for _, row := range []map[string]any{local, cloud} {
			row["kind"] = "trial"
			r.Rows = append(r.Rows, row)
		}
		return r
	}
	charts := func(t *testing.T, name, s string) (string, string) {
		t.Helper()
		ok := strings.Index(s, `<div class="label">OK share of implementer attempts</div><svg `)
		landed := strings.Index(s, `<div class="label">Landed share of runs</div><svg `)
		table := strings.Index(s, "<table>")
		if ok < 0 || landed < ok || table < landed {
			t.Fatalf("%s: want the OK chart, the landed chart, then the table: %s", name, s)
		}
		if n := strings.Count(s, "<svg"); n != 2 {
			t.Errorf("%s: section has %d svg, want 2", name, n)
		}
		return s[ok:landed], s[landed:table]
	}
	check := func(t *testing.T, name, svg, label string, parts, texts []string) {
		t.Helper()
		if !strings.Contains(svg, `role="img" aria-label="`+label+`">`) {
			t.Errorf("%s: chart is not labelled %q: %s", name, label, svg)
		}
		if got := barParts(svg); !reflect.DeepEqual(got, parts) {
			t.Errorf("%s: %s: bar parts = %q, want %q", name, label, got, parts)
		}
		var got []string
		for _, text := range barTexts(svg) {
			// The y axis texts are anchored "end".
			if f := strings.SplitN(text, " ", 4); f[2] == "middle" {
				got = append(got, f[3])
			}
		}
		if !reflect.DeepEqual(got, texts) {
			t.Errorf("%s: %s: totals and labels = %q, want %q", name, label, got, texts)
		}
	}

	r := report(
		map[string]any{"side": "local", "runs": 23, "landed": 2, "ok_pct": 25.6},
		map[string]any{"side": "cloud", "runs": 69, "landed": 66, "ok_pct": 79.4})
	for name, s := range chartSections(t, r, "Local trial") {
		ok, landed := charts(t, name, s)
		check(t, name, ok, "OK share of implementer attempts", []string{"p0 OK: 26%, local", "p0 OK: 79%, cloud"}, []string{"26%", "79%", "local", "cloud"})
		check(t, name, landed, "Landed share of runs", []string{"p0 landed: 9%, local", "p0 landed: 96%, cloud"}, []string{"9%", "96%", "local", "cloud"})
		if !strings.Contains(s, "<tr><th>Runs</th><td>23</td><td>69</td></tr>") {
			t.Errorf("%s: table lost its rows: %s", name, s)
		}
	}

	// 1 of 8 is 12.5%, rounded half up; a side with no run has no share.
	r = report(
		map[string]any{"side": "local", "runs": 8, "landed": 1, "ok_pct": 12.5},
		map[string]any{"side": "cloud", "runs": 0, "landed": 0, "ok_pct": 0.0})
	for name, s := range chartSections(t, r, "Local trial") {
		ok, landed := charts(t, name, s)
		check(t, name, ok, "OK share of implementer attempts", []string{"p0 OK: 13%, local"}, []string{"13%", "local", "cloud"})
		check(t, name, landed, "Landed share of runs", []string{"p0 landed: 13%, local"}, []string{"13%", "local", "cloud"})
	}
}

func TestReportFallbackMeters(t *testing.T) {
	report := func(paths string) Report {
		return Report{Version: 1, Project: "p", GeneratedAt: "2026-12-03T12:00:00Z", Rows: []map[string]any{
			{"kind": "fallback", "rounds": 9, "first_failed": 8, "fell_back": 7, "pct": 77.8, "paths": paths},
		}}
	}
	const summary = "<p>9 rounds; 8 first failed; 7 fell back (77.8%).</p>"
	meter := func(label string, n, width int) string {
		return fmt.Sprintf(`<div class="meter"><span class="meter-label">%s</span><span class="meter-n">%d</span><span class="meter-track" title="%d"><span class="meter-bar" style="width:%d%%"></span></span></div>`, label, n, n, width)
	}
	// The row's paths are smallest first, so the page has to order them.
	r := report(`[{"path":"c/d -> e/f","n":2},{"path":"a/b -> c/d","n":5}]`)
	for name, s := range chartSections(t, r, "Fallback") {
		if want := summary + meter("a/b -&gt; c/d", 5, 100) + meter("c/d -&gt; e/f", 2, 40); !strings.HasSuffix(s, want) {
			t.Errorf("%s: section does not end with %q: %s", name, want, s)
		}
		if strings.Contains(s, "<ul>") || strings.Contains(s, "No fallbacks.") {
			t.Errorf("%s: section keeps the list or says there is none: %s", name, s)
		}
	}
	for name, s := range chartSections(t, report("[]"), "Fallback") {
		if !strings.HasSuffix(s, summary+"<p>No fallbacks.</p>") {
			t.Errorf("%s: empty section does not say there is none: %s", name, s)
		}
	}
}

func TestReportBurndownChart(t *testing.T) {
	items := burndownItems()
	r := Build("p", "", "v1.4", &slicercli.RelayReportStats{}, items, nil, burndownClock)
	const label = `role="img" aria-label="Open slices of v1.4 at the end of each day">`
	for name, s := range chartSections(t, r, "Progress") {
		if strings.Contains(s, "<svg") || strings.Contains(s, "Open slices of") || strings.Contains(s, "Counted back") {
			t.Errorf("%s: chart without burndown rows: %s", name, s)
		}
	}

	AddBurndown(&r, items, "v1.4", burndownLog(), burndownClock)
	var want []string
	for _, day := range []string{"11-24", "11-25", "11-26", "11-27", "11-28", "11-29", "11-30", "12-01", "12-02", "12-03", "12-04"} {
		want = append(want, "p0 "+day+": 7 open, 0 done")
	}
	want = append(want, "p0 12-05: 8 open, 0 done", "p0 12-06: 6 open, 1 done", "p0 12-07: 5 open, 1 done")
	for name, s := range chartSections(t, r, "Progress") {
		if n := strings.Count(s, "<svg"); n != 1 || !strings.Contains(s, label) {
			t.Errorf("%s: section has %d svg, want the one burndown chart: %s", name, n, s)
		}
		if got := barParts(s); !reflect.DeepEqual(got, want) {
			t.Errorf("%s: bar parts = %q, want %q", name, got, want)
		}
		ring := strings.Index(s, `<div class="ring"`)
		chart := strings.Index(s, "<svg")
		note := strings.Index(s, "Counted back from today: slices whose release target is v1.4 now.")
		if ring < 0 || chart < ring || note < chart {
			t.Errorf("%s: want ring, chart, note in order, got %d, %d, %d", name, ring, chart, note)
		}
		// A visible line says what the bars count. Its bottom margin also holds
		// the total over the tallest bar, which overflows the top of the chart.
		if title := `<p>Open slices of v1.4 at the end of each day (UTC):</p><svg id="burndown" `; !strings.Contains(s, title) {
			t.Errorf("%s: no title right above the chart: %s", name, s)
		}
	}
	// The Progress section is one grid column wide, so the chart takes the
	// text size of a narrow chart.
	b, err := StaticPage(r)
	if err != nil {
		t.Fatal(err)
	}
	if rule := "#burndown{overflow:visible}#burndown text{font-size:22px}"; !strings.Contains(string(b), rule) {
		t.Errorf("page lacks %q", rule)
	}
}

// The page counts spec checks per slice a run names, so the line and the chart
// agree (adj 1049).
func TestReportSpecChurn(t *testing.T) {
	const (
		label  = `role="img" aria-label="Spec checks per day, first checks and re-checks">`
		legend = `<p><span><span class="swatch p0"></span>first checks </span><span><span class="swatch p1"></span>re-checks </span></p>`
		note   = `<p>A spec check is one slice named by a spec-check-only relay run; a re-check names a slice an earlier spec check already named. Days are UTC.</p>`
		empty  = `<p>No spec checks in the last 14 days.</p>`
		head   = `<table><thead><tr><th>Slice</th><th>Title</th><th>Checks</th></tr></thead><tbody>`
	)
	items := []slicercli.Item{reportItem("S1", "open", "v1.4")}
	report := func(runs []slicercli.RelayRun) Report {
		r := Build("p", "", "", &slicercli.RelayReportStats{}, items, nil, specClock)
		AddSpecChurn(&r, runs, map[string]string{"S1": "Title <S1>"}, specClock)
		return r
	}

	for name, s := range chartSections(t, report(specLedger()), "Spec checks") {
		if n := strings.Count(s, "<svg"); n != 1 || !strings.Contains(s, label) {
			t.Errorf("%s: section has %d svg, want the one spec check chart: %s", name, n, s)
		}
		want := []string{"p0 first checks: 1, 12-05", "p0 first checks: 1, 12-06", "p1 re-checks: 1, 12-06", "p1 re-checks: 1, 12-07"}
		if got := barParts(s); !reflect.DeepEqual(got, want) {
			t.Errorf("%s: bar parts = %q, want %q", name, got, want)
		}
		texts := barTexts(s)
		for _, text := range []string{"48 146 start 11-24", "720 146 end 12-07"} {
			if !slices.Contains(texts, text) {
				t.Errorf("%s: texts %q lack %q", name, texts, text)
			}
		}
		for _, text := range []string{legend, `<p>14 days: 4 spec checks, 2 re-checks (50%), 1 failed run.</p>`, head + "\n<tr><td>S1</td><td>Title &lt;S1&gt;</td><td>3</td></tr></tbody></table>", note} {
			if !strings.Contains(s, text) {
				t.Errorf("%s: section lacks %q: %s", name, text, s)
			}
		}
		if strings.Contains(s, empty) {
			t.Errorf("%s: section says there are none", name)
		}
	}

	// The share is rounded, and a count other than 1 of failed runs is plural.
	two := []slicercli.RelayRun{
		specCheck("2026-12-05T09:00:00Z", "fail", "S1"),
		specCheck("2026-12-06T09:00:00Z", "fail", "S1"),
		specCheck("2026-12-07T09:00:00Z", "pass", "S1"),
	}
	for name, s := range chartSections(t, report(two), "Spec checks") {
		if line := `<p>14 days: 3 spec checks, 2 re-checks (67%), 2 failed runs.</p>`; !strings.Contains(s, line) {
			t.Errorf("%s: section lacks %q: %s", name, line, s)
		}
	}

	// With no slice checked twice there is no table.
	once := report([]slicercli.RelayRun{specCheck("2026-12-07T09:00:00Z", "pass", "S1")})
	for name, s := range chartSections(t, once, "Spec checks") {
		if line := `<p>14 days: 1 spec check, 0 re-checks (0%), 0 failed runs.</p>`; !strings.Contains(s, line) || strings.Contains(s, "<table") {
			t.Errorf("%s: want %q and no table: %s", name, line, s)
		}
	}

	pair := report([]slicercli.RelayRun{
		specCheck("2026-12-06T09:00:00Z", "pass", "S1"),
		specCheck("2026-12-07T09:00:00Z", "pass", "S1"),
	})
	for name, s := range chartSections(t, pair, "Spec checks") {
		if line := `<p>14 days: 2 spec checks, 1 re-check (50%), 0 failed runs.</p>`; !strings.Contains(s, line) {
			t.Errorf("%s: section lacks %q: %s", name, line, s)
		}
	}

	// The table holds the 10 slices with the most checks.
	var ids []string
	for i := 1; i <= 12; i++ {
		ids = append(ids, fmt.Sprintf("S%02d", i))
	}
	many := []slicercli.RelayRun{
		specCheck("2026-12-05T09:00:00Z", "pass", ids...),
		specCheck("2026-12-06T09:00:00Z", "pass", ids...),
		specCheck("2026-12-07T09:00:00Z", "pass", "S12"),
	}
	for name, s := range chartSections(t, report(many), "Spec checks") {
		if n := strings.Count(s, "<tr><td>S"); n != 10 {
			t.Errorf("%s: table has %d slices, want 10", name, n)
		}
		first := strings.Index(s, "<td>S12</td>")
		next := strings.Index(s, "<td>S01</td>")
		if first < 0 || next < first || strings.Contains(s, "<td>S10</td>") || strings.Contains(s, "<td>S11</td>") {
			t.Errorf("%s: table does not hold the most checked first: %s", name, s)
		}
	}

	for name, s := range chartSections(t, report(nil), "Spec checks") {
		if !strings.Contains(s, empty) || strings.Contains(s, "<svg") || strings.Contains(s, "<table") || strings.Contains(s, "14 days:") || !strings.Contains(s, note) {
			t.Errorf("%s: want only the empty line and the note: %s", name, s)
		}
	}

	// The section spans the grid, after Most fix rounds.
	b, err := StaticPage(report(specLedger()))
	if err != nil {
		t.Fatal(err)
	}
	page := string(b)
	hard := strings.Index(page, "<h2>Most fix rounds</h2>")
	spec := strings.Index(page, `<section class="wide"><h2>Spec checks</h2>`)
	vendors := strings.Index(page, "<h2>Vendor availability</h2>")
	if hard < 0 || spec < hard || vendors < spec {
		t.Errorf("want Most fix rounds, a wide Spec checks, Vendor availability, got %d, %d, %d", hard, spec, vendors)
	}
}

// A chart is drawn 720 units wide with 10 unit text, so in one grid column its
// labels are too small to read: each section holding one spans the grid. The
// burndown in Progress has larger text instead (TestReportBurndownChart).
func TestReportChartSectionsAreWide(t *testing.T) {
	for name, page := range relayPages(t) {
		for _, heading := range []string{"Rounds per run", "Runs per day", "Local trial"} {
			if want := `<section class="wide"><h2>` + heading + `</h2>`; !strings.Contains(page, want) {
				t.Errorf("%s page lacks %q", name, want)
			}
		}
	}
}

// The charts take their size, fills and meters from the page CSS.
func TestReportChartStyles(t *testing.T) {
	wants := []string{
		"svg{width:100%;height:auto;display:block}svg text{fill:var(--muted);font-size:10px}.axis{stroke:var(--surface2)}",
		".swatch{display:inline-block;width:12px;height:12px;border-radius:3px;margin:0 6px 0 12px;vertical-align:-1px}",
		".meter{display:grid;grid-template-columns:1fr auto;gap:2px 8px;margin:6px 0}",
		".meter-track{grid-column:1/-1;height:8px;background:var(--surface2);border-radius:4px}",
		".meter-bar{display:block;height:8px;background:var(--teal);border-radius:4px}",
	}
	for i, color := range dashboardSeries {
		wants = append(wants, fmt.Sprintf("--p%d:%s;", i, color), fmt.Sprintf(".p%d{fill:var(--p%d);background:var(--p%d)}", i, i, i))
	}
	for name, page := range relayPages(t) {
		for _, want := range wants {
			if !strings.Contains(page, want) {
				t.Errorf("%s page lacks %q", name, want)
			}
		}
	}
}

// The three forms of the relay report page hold the dashboard's phone rule
// and hide Size and Note of What's left and End and Minutes of Vendor
// availability (S1500).
func TestReportPagePhoneLayout(t *testing.T) {
	r := runReport([]slicercli.Item{reportItem("S1", "open", "v1.2")}, []runrec.Record{{Roles: []runrec.RoleRecord{ended("error", -60), ended("error", -30)}}})
	AddLive(&r, source.Snapshot{}, reportClock)
	for name, render := range map[string]func(Report) ([]byte, error){"refreshing": renderReportHTML, "live": LivePage, "static": StaticPage} {
		b, err := render(r)
		if err != nil {
			t.Fatal(err)
		}
		page := string(b)
		checkPhoneBlock(t, name, page, phoneBlock)
		want := map[string][]string{"What's left for v1.2": {"Size", "Note"}, "Vendor availability": {"End", "Minutes"}}
		if got := optColumns(t, name, page); !reflect.DeepEqual(got, want) {
			t.Errorf("%s page hides %v, want %v", name, got, want)
		}
	}
}

// A phone shows four columns of Vendor availability, so the row that says there
// is no failure window spans those, and an opt cell spans the other two
// (S1500).
func TestReportPageEmptyOutagesPhone(t *testing.T) {
	r := runReport([]slicercli.Item{reportItem("S1", "open", "v1.2")}, nil)
	AddLive(&r, source.Snapshot{}, reportClock)
	for name, render := range map[string]func(Report) ([]byte, error){"refreshing": renderReportHTML, "live": LivePage, "static": StaticPage} {
		b, err := render(r)
		if err != nil {
			t.Fatal(err)
		}
		want := `<tbody><tr><td colspan="4">No failure windows in the last 24 hours.</td><td class="opt" colspan="2"></td></tr></tbody>`
		if !strings.Contains(string(b), want) {
			t.Errorf("%s page lacks %q", name, want)
		}
	}
}

func TestReportWriteIsAtomic(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "relay-report.json")
	if err := os.WriteFile(path, []byte("old"), 0600); err != nil {
		t.Fatal(err)
	}
	boom := errors.New("write failed")
	err := atomicReportWrite(path, func(w io.Writer) error {
		if _, err := w.Write([]byte("partial")); err != nil {
			t.Fatal(err)
		}
		b, err := os.ReadFile(path)
		if err != nil || string(b) != "old" {
			t.Errorf("old file changed before rename: %s %v", b, err)
		}
		entries, err := os.ReadDir(dir)
		if err != nil {
			t.Fatal(err)
		}
		if len(entries) != 2 {
			t.Errorf("no temporary file beside destination: %v", entries)
		}
		return boom
	})
	if !errors.Is(err, boom) {
		t.Errorf("write error = %v", err)
	}
	b, err := os.ReadFile(path)
	if err != nil || string(b) != "old" {
		t.Errorf("failed write changed destination: %s %v", b, err)
	}
	entries, err := os.ReadDir(dir)
	if err != nil || len(entries) != 1 {
		t.Errorf("temporary file leak: %v %v", entries, err)
	}
	if err := atomicReportWrite(path, func(w io.Writer) error { _, err := io.Copy(w, bytes.NewBufferString("new")); return err }); err != nil {
		t.Fatal(err)
	}
	b, err = os.ReadFile(path)
	if err != nil || string(b) != "new" {
		t.Errorf("successful rename: %s %v", b, err)
	}
}
