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
			page, _, _ := strings.Cut(string(b), `<script id="report-data"`)
			if !strings.Contains(page, want) {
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
	page, _, _ := strings.Cut(string(b), `<script id="report-data"`)
	for _, want := range []string{"Title S1", "out_of_credits", "codex/gpt-x -&gt; claude/opus-y: 1", "1 rounds; 1 first failed; 1 fell back (100.0%)", "<th>cloud</th>"} {
		if !strings.Contains(page, want) {
			t.Errorf("visible page missing %q", want)
		}
	}
	page = string(b)
	for _, want := range []string{"What's left for v1.2", "Vendor availability", "Fallback", "Local trial", `id="snapshot-age" data-generated="` + r.GeneratedAt + `"`, "Date.now()", "#f5b14c", "min old)", "if(minutes>30)"} {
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
	page, _, _ := strings.Cut(string(b), `<script id="report-data"`)
	if want := "<td>12-03 11:00</td><td>12-03 11:30</td><td>30</td>"; !strings.Contains(page, want) {
		t.Errorf("visible page missing %q", want)
	}
	if bad := "<td>2026-12-03T11:00:00Z"; strings.Contains(page, bad) {
		t.Errorf("visible page holds full time in a cell: %q", bad)
	}
	if want := "<small>2026-12-02T12:00:00Z to 2026-12-03T12:00:00Z</small>"; !strings.Contains(page, want) {
		t.Errorf("visible page missing axis line %q", want)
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
	if !reflect.DeepEqual(kinds, map[string]int{"summary": 1, "progress": 1, "release": 1, "effort": 1, "rounds": 3, "day": 1, "hard": 16, "left": 18, "outage_axis": 1, "fallback": 1, "trial": 2}) {
		t.Errorf("row kinds: %v", kinds)
	}
	wantSummary := map[string]any{"kind": "summary", "key": "summary", "generated_at": "2026-12-03T12:00:00Z", "generated_iso": "2026-12-03T12:00:00Z", "active_runs": 0, "needs_you": 0, "behind_main": 0, "roles_running": 0, "queue_open": 0, "models_unavailable": true}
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
	for _, want := range []string{"10 / 12 pass runs with an implementer round", "Models unavailable"} {
		if !strings.Contains(html, want) {
			t.Errorf("page missing %q", want)
		}
	}
	checkSelfContained(t, html, data)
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
// its data and embeds the same rows as data.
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
	const start = "<script id=\"report-data\" type=\"application/json\">"
	_, tail, ok := strings.Cut(html, start)
	if !ok {
		t.Fatal("embedded JSON missing")
	}
	embedded, _, ok := strings.Cut(tail, "</script>")
	if !ok {
		t.Fatal("embedded JSON end missing")
	}
	var got, want any
	if err := json.Unmarshal([]byte(embedded), &got); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(data, &want); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, want) {
		t.Error("HTML data differs from JSON file")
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
	html := string(b)
	checkSelfContained(t, html, data)
	page, _, _ := strings.Cut(html, `<script id="report-data"`)
	for _, want := range []string{
		"<h2>Stuck</h2>", `<td class="fit">S2</td><td class="fit">owner</td><td>Which option?</td><td class="fit">15</td>`,
		"<h2>Running now</h2>", "S1 Running slice: implement, round 1, up 40 min; implementer claude/opus 39 min",
		"<h2>Needs you</h2>", "adj 7 Which stat? (recommend: keep)", "S4 Flagged slice", "1 tool feedback question open.",
		"<h2>Vendors out</h2>", "grok since 2026-12-03T11:40:00Z until back: rate limit",
		"Rows as of " + r.GeneratedAt, "Served live by ork dashboard --project NAME;",
		"reloads when a run, an open decision or a slice of this project changes.",
		".warn{color:#f5b14c;overflow-wrap:anywhere}",
		"Models unavailable: model rows are deferred to S916",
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
	page, _, _ = strings.Cut(string(b), `<script id="report-data"`)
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
			page, _, _ := strings.Cut(string(b), `<script id="report-data"`)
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
	if !strings.Contains(page, "conic-gradient(#6ee7d2 50%,#31434e 0)") {
		t.Fatalf("ring does not show the 50 percent target")
	}
	if strings.Contains(page, "solid #6ee7d2") {
		t.Error("ring has a solid accent border that always looks complete")
	}
	if !strings.Contains(page, ".ring span{width:100px;height:100px;border-radius:50%;background:#18242d;") {
		t.Error("ring number is not on an inner surface disc")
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
	// The embedded data keeps full precision; only the visible page rounds.
	page, _, _ := strings.Cut(string(b), `<script id="report-data"`)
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
