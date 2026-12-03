// SPDX-License-Identifier: GPL-3.0-or-later

package relayreport

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/squalor-xyz/ork/internal/runrec"
	"github.com/squalor-xyz/ork/internal/slicercli"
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
	for _, bad := range []string{"<script src", "<link", "http://", "https://", "</script><img src=x>"} {
		if strings.Contains(html, bad) {
			t.Errorf("external or unsafe content %q", bad)
		}
	}
	for _, want := range []string{"#0f1419", "#18242d", "#6ee7d2", "width=device-width", "min-width:0", "10 / 12 pass runs with an implementer round", "Models unavailable"} {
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
