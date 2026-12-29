// SPDX-License-Identifier: GPL-3.0-or-later

package cli

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"github.com/squalor-xyz/ork/internal/clitest"
	"github.com/squalor-xyz/ork/internal/relayreport"
	"github.com/squalor-xyz/ork/internal/runrec"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

var reportClock = time.Date(2026, 12, 3, 12, 0, 0, 0, time.UTC)

func TestStatsReportReadsRunStore(t *testing.T) {
	for _, mode := range []string{"records", "missing", "partial", "broken"} {
		t.Run(mode, func(t *testing.T) {
			state := t.TempDir()
			t.Setenv("XDG_STATE_HOME", state)
			app := reportApp(t, "")
			store := runrec.Store{Dir: filepath.Join(state, "ork", "runs")}
			if mode == "records" || mode == "partial" {
				for _, p := range []string{"p", "other"} {
					if _, err := store.Create(runrec.Record{ID: p, Project: p, Roles: []runrec.RoleRecord{{Role: "implementer", Vendor: "codex"}}}); err != nil {
						t.Fatal(err)
					}
				}
			}
			if mode == "partial" || mode == "broken" {
				dir := filepath.Join(store.Dir, "bad")
				if err := os.MkdirAll(dir, 0700); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(filepath.Join(dir, "run.json"), []byte("{"), 0600); err != nil {
					t.Fatal(err)
				}
			}
			code, out, stderr := run(t, app, "dashboard", "--project", "p", "--html")
			if mode == "broken" {
				if code == 0 || !strings.Contains(stderr, "bad") {
					t.Fatalf("broken store: %d %q", code, stderr)
				}
				return
			}
			if code != 0 {
				t.Fatalf("report: %d %s", code, stderr)
			}
			if (mode == "partial") != strings.Contains(stderr, "bad") {
				t.Fatalf("partial warning: %q", stderr)
			}
			data, err := os.ReadFile(strings.Split(out, "\n")[0])
			if err != nil {
				t.Fatal(err)
			}
			var r relayreport.Report
			if err := json.Unmarshal(data, &r); err != nil {
				t.Fatal(err)
			}
			for _, row := range r.Rows {
				if row["key"] == "trial:cloud" {
					want := float64(1)
					if mode == "missing" {
						want = 0
					}
					if row["runs"] != want {
						t.Fatalf("cloud runs = %v, want %v", row["runs"], want)
					}
					return
				}
			}
			t.Fatal("missing trial row")
		})
	}
}

// reportLog is the slicer log call of a report built at reportClock, with no
// reply set.
func reportLog() clitest.Route {
	return clitest.Route{Tool: "slicer", Args: []string{"log", "--action", "status", "--action", "add", "--action", "retire", "--since", "2026-11-19T12:00:00Z", "--limit", "100000", "--json", "--lean", "--root", "/projects/stats"}}
}

func TestBuildReportBurndown(t *testing.T) {
	for _, tc := range []struct {
		name, body string
		exit       int
		days       int
	}{
		{"log", `[{"when":"2026-12-02T09:00:00Z","item":"S863","action":"add","to":"open"}]`, 0, 14},
		{"failed", `{"error":{"code":"not_found","message":"no history"}}`, 2, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("XDG_STATE_HOME", t.TempDir())
			log := reportLog()
			log.Stdout, log.Exit = tc.body, tc.exit
			app := reportAppLog(t, "", log)
			var warnings strings.Builder
			r, err := app.buildReport(context.Background(), "p", "/projects/stats", "", "", &warnings)
			if err != nil {
				t.Fatal(err)
			}
			open := map[string]any{}
			for _, row := range r.Rows {
				if row["kind"] == "burndown" {
					open[row["day"].(string)] = row["open"]
				}
			}
			if len(open) != tc.days {
				t.Fatalf("%d burndown rows, want %d (warnings %q)", len(open), tc.days, warnings.String())
			}
			if tc.exit != 0 {
				if got := warnings.String(); !strings.HasPrefix(got, "relay report burndown: ") || !strings.Contains(got, "no history") {
					t.Errorf("warnings = %q", got)
				}
				return
			}
			if warnings.Len() != 0 {
				t.Errorf("warnings = %q", warnings.String())
			}
			if open["2026-12-03"] != 18 || open["2026-12-02"] != 18 || open["2026-12-01"] != 17 {
				t.Errorf("open = %v", open)
			}
		})
	}
}

// reportLedger is the slicer relay-run list call of a report, with no reply set.
func reportLedger() clitest.Route {
	return clitest.Route{Tool: "slicer", Args: []string{"relay-run", "list", "--json", "--lean", "--root", "/projects/stats"}}
}

// The ledger's spec checks become rows titled from the items, and a failed
// ledger read leaves them out and warns (S1506).
func TestBuildReportSpecChurn(t *testing.T) {
	const title = "Wave spec-ahead: keep a buffer of ready slices by drafting specs at low priority"
	for _, tc := range []struct {
		name, body string
		exit       int
		want       []map[string]any
	}{
		{"ledger", `{"runs":[
			{"id":"r1","items":["S863"],"begun_at":"2026-12-02T09:00:00Z","outcome":"pass","steps":[{"role":"spec-check"}]},
			{"id":"r2","items":["S863"],"begun_at":"2026-12-03T09:00:00Z","outcome":"fail","steps":[{"role":"spec-check"}]}]}`, 0, []map[string]any{
			{"kind": "spec_day", "key": "spec_day:2026-12-02", "day": "2026-12-02", "first": 1, "recheck": 0, "failed": 0},
			{"kind": "spec_day", "key": "spec_day:2026-12-03", "day": "2026-12-03", "first": 0, "recheck": 1, "failed": 1},
			{"kind": "spec_slice", "key": "spec_slice:S863", "slice": "S863", "title": title, "checks": 2},
		}},
		{"failed", `{"error":{"code":"not_found","message":"no ledger"}}`, 2, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("XDG_STATE_HOME", t.TempDir())
			log, ledger := reportLog(), reportLedger()
			log.Stdout = "[]"
			ledger.Stdout, ledger.Exit = tc.body, tc.exit
			app := reportAppLog(t, "", log, ledger)
			var warnings strings.Builder
			r, err := app.buildReport(context.Background(), "p", "/projects/stats", "", "", &warnings)
			if err != nil {
				t.Fatal(err)
			}
			var got []map[string]any
			for _, row := range r.Rows {
				if row["kind"] == "spec_day" || row["kind"] == "spec_slice" {
					got = append(got, row)
				}
			}
			if !reflect.DeepEqual(got, tc.want) {
				t.Errorf("rows = %v, want %v (warnings %q)", got, tc.want, warnings.String())
			}
			if tc.exit == 0 {
				if warnings.Len() != 0 {
					t.Errorf("warnings = %q", warnings.String())
				}
				return
			}
			if got := warnings.String(); !strings.HasPrefix(got, "relay report spec checks: ") || !strings.Contains(got, "no ledger") {
				t.Errorf("warnings = %q", got)
			}
		})
	}
}

func reportApp(t *testing.T, since string) *App {
	t.Helper()
	log := reportLog()
	log.Stdout = "[]"
	return reportAppLog(t, since, log)
}

// reportAppLog is reportApp with log as the reply of slicer log. A route in
// extra answers before the empty ledger.
func reportAppLog(t *testing.T, since string, log clitest.Route, extra ...clitest.Route) *App {
	t.Helper()
	app := statsApp(t, "relay-run-stats-per-run.json", since)
	args := []string{"relay-run", "stats", "--json"}
	if since != "" {
		args = append(args, "--since", since)
	}
	args = append(args, "--root", "/projects/stats")
	ledger := reportLedger()
	ledger.Stdout = `{"runs":[]}`
	routes := append([]clitest.Route{
		{Tool: "slicer", Args: args, File: recordedSlicer("relay-run-stats-per-run.json")},
		{Tool: "slicer", Args: []string{"list", "--all", "--json", "--lean", "--root", "/projects/stats"}, File: recordedSlicer("list-all.json")},
		log}, extra...)
	fake := clitest.Install(t, append(routes, ledger)...)
	app.Tools.Slicer = fake.Bin("slicer")
	app.Now = func() time.Time { return reportClock }
	return app
}

func TestStatsReportWritesFilesAndPrintsPaths(t *testing.T) {
	// ork dashboard --project NAME --html (S1103 moved these from ork stats
	// --report) always writes the JSON and the page.
	for _, tc := range []struct {
		name  string
		flags []string
	}{{"html", nil}, {"out", []string{"--out"}}, {"release", []string{"--release", "v9.0"}}} {
		t.Run(tc.name, func(t *testing.T) {
			state := t.TempDir()
			t.Setenv("XDG_STATE_HOME", state)
			app := reportApp(t, "2026-12-03")
			dir := filepath.Join(state, "ork", "reports", fmt.Sprintf("%x", sha256.Sum256([]byte("p"))))
			flags := append([]string{}, tc.flags...)
			if tc.name == "out" {
				dir = t.TempDir()
				flags = append(flags, dir)
			}
			args := append([]string{"dashboard", "--project", "p", "--html", "--since", "2026-12-03"}, flags...)
			code, out, stderr := run(t, app, args...)
			want := filepath.Join(dir, "relay-report.json") + "\n" + filepath.Join(dir, "relay-report.html") + "\n"
			if code != 0 || stderr != "" || out != want {
				t.Fatalf("exit %d, stdout %q, stderr %q; want %q", code, out, stderr, want)
			}
			b, err := os.ReadFile(filepath.Join(dir, "relay-report.json"))
			if err != nil {
				t.Fatal(err)
			}
			var r relayreport.Report
			if err := json.Unmarshal(b, &r); err != nil {
				t.Fatal(err)
			}
			if r.Version != 1 || r.Project != "p" || r.GeneratedAt != "2026-12-03T12:00:00Z" {
				t.Errorf("file: %+v", r)
			}
			for _, row := range r.Rows {
				if row["kind"] == "release" && row["target"] != (tc.name != "release") {
					t.Errorf("release flag in file: %v", row)
				}
			}
			if _, err := os.Stat(filepath.Join(dir, "relay-report.html")); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestDashboardProjectHTMLStatic(t *testing.T) {
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	app := reportApp(t, "")
	dir := t.TempDir()
	code, out, stderr := run(t, app, "dashboard", "--project", "p", "--html", "--static", "--out", dir)
	want := filepath.Join(dir, "relay-report.json") + "\n" + filepath.Join(dir, "relay-report.html") + "\n"
	if code != ExitOK || stderr != "" || out != want {
		t.Fatalf("exit %d, stdout %q, stderr %q; want %q", code, out, stderr, want)
	}
	page, err := os.ReadFile(filepath.Join(dir, "relay-report.html"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(page), "<script") || !strings.Contains(string(page), "Static copy; it does not refresh.") {
		t.Errorf("not the static page:\n%s", page)
	}
	code, _, stderr = run(t, app, "dashboard", "--project", "p", "--static")
	if code != ExitUsage || !strings.Contains(stderr, "dashboard: --static requires --html") {
		t.Errorf("--static without --html: exit %d, stderr %q", code, stderr)
	}
}

func TestStatsWithoutReportIsUnchanged(t *testing.T) {
	TestStatsPrintsTheLinesSlicerPrints(t)
	TestStatsJSONIsSlicersOutputWithoutPerRun(t)
}

func TestReportHelpNamesOptions(t *testing.T) {
	code, out, stderr := run(t, &App{}, "dashboard", "--help")
	if code != 0 || stderr != "" {
		t.Fatalf("help: %d %s", code, stderr)
	}
	for _, flag := range []string{"--project", "--html", "--out", "--release"} {
		if !strings.Contains(out, flag) {
			t.Errorf("help missing %s", flag)
		}
	}
	for _, want := range []string{
		"ork dashboard [--all | --project NAME] [--html [--out DIR]]\n                              [--addr HOST:PORT] [--since DATE] [--release KEY]\n",
		"project's relay report page; --since and\n",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("help missing %q", want)
		}
	}
	for _, line := range strings.Split(out, "\n") {
		if len(line) > 80 {
			t.Errorf("help line over 80 columns: %q", line)
		}
	}
	// ork stats --report was removed (S1103): its help names no report flag.
	code, out, stderr = run(t, &App{}, "stats", "--help")
	if code != 0 || stderr != "" {
		t.Fatalf("stats help: %d %s", code, stderr)
	}
	for _, flag := range []string{"--report", "--html", "--out", "--release"} {
		if strings.Contains(out, flag) {
			t.Errorf("stats help still names %s", flag)
		}
	}
	if !strings.Contains(out, "beside the haiku figures for the trial size\n") {
		t.Errorf("stats help lost its last line:\n%s", out)
	}
}

func TestReportFlagsRequireReport(t *testing.T) {
	// The dashboard reads every project's run records from the state directory:
	// keep the owner's real runs out of this test.
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	app := reportApp(t, "")
	code, out, stderr := run(t, app, "dashboard", "--project", "p", "--html", "--out", t.TempDir())
	if code != ExitOK || !strings.Contains(out, "relay-report.json") || stderr != "" {
		t.Fatalf("valid report flags: %d %q %q", code, out, stderr)
	}
	for _, flags := range [][]string{{"--out", "elsewhere"}, {"--release", "v1.2"}, {"--html", "--usage"}, {"--html", "--friction"}, {"--html", "--json"}} {
		app := reportApp(t, "")
		code, _, _ := run(t, app, append([]string{"dashboard", "--project", "p"}, flags...)...)
		if code != ExitUsage {
			t.Errorf("%v exit %d, want usage", flags, code)
		}
	}
}
