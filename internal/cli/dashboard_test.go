// SPDX-License-Identifier: GPL-3.0-or-later

package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/squalor-xyz/ork/internal/clitest"
	"github.com/squalor-xyz/ork/internal/daemon"
	"github.com/squalor-xyz/ork/internal/registry"
	"github.com/squalor-xyz/ork/internal/relayreport"
	"github.com/squalor-xyz/ork/internal/runrec"
	"github.com/squalor-xyz/ork/internal/source"
)

// dashboardTestStatus is the fake daemon status of the ork dashboard tests:
// alpha with one run in progress and one open decision, beta unavailable with
// one held slice and one item with open spec questions.
func dashboardTestStatus() daemon.StatusResult {
	ago := func(minutes int) time.Time { return reportClock.Add(-time.Duration(minutes) * time.Minute) }
	return daemon.StatusResult{BuildID: "dev", Projects: []daemon.ProjectStatus{
		{Name: "alpha", Path: "/projects/alpha", NeedsYou: 1,
			EngineRuns: []daemon.EngineRun{{ID: "r1", Item: "S1", State: runrec.StateImplement, CreatedAt: ago(60), UpdatedAt: ago(4),
				Roles: []source.EngineRole{{Role: "implementer", Round: 1, Vendor: "codex", Model: "gpt-5", StartedAt: ago(4)}}}},
			Open: []daemon.OpenRecord{{ID: 12, Key: "dashboard.layout", Title: "Which sections?"}}},
		{Name: "beta", Path: "/projects/beta", NeedsYou: 2, Unavailable: true, Held: []daemon.HeldItem{{ID: "S9", Title: "Edit launcher"}},
			SpecQuestions: []daemon.SpecQuestions{{Item: "S10", Keys: []string{"ui.layout"}, List: "ork run beta S10 --questions"}}},
	}}
}

// dashboardRows decodes a dashboard data file into its rows by key.
func dashboardRows(t *testing.T, data []byte) map[string]map[string]any {
	t.Helper()
	var r struct {
		Rows []map[string]any `json:"rows"`
	}
	if err := json.Unmarshal(data, &r); err != nil {
		t.Fatalf("data: %v\n%s", err, data)
	}
	rows := map[string]map[string]any{}
	for _, row := range r.Rows {
		key, _ := row["key"].(string)
		rows[key] = row
	}
	return rows
}

// dashboardApp is an App whose daemon answers status with status, over a temp
// registry of projects (alpha's cap 2 unless projects say otherwise), a temp
// state directory and reportClock. It returns the state directory.
func dashboardApp(t *testing.T, status daemon.StatusResult, globalCap int, projects ...registry.Project) (*App, string) {
	t.Helper()
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	state := t.TempDir()
	t.Setenv("XDG_STATE_HOME", state)
	if len(projects) == 0 {
		projects = []registry.Project{{Name: "alpha", Path: "/projects/alpha", Cap: 2}, {Name: "beta", Path: "/projects/beta"}}
	}
	path, err := registry.DefaultPath()
	if err != nil {
		t.Fatal(err)
	}
	if err := registry.Save(path, &registry.File{Version: registry.Version, GlobalCap: globalCap, Projects: projects}); err != nil {
		t.Fatal(err)
	}
	return &App{
		Now:        func() time.Time { return reportClock },
		ServeToken: func() string { return serveTestToken },
		Socket:     filepath.Join(t.TempDir(), "none.sock"),
		Call: func(_ context.Context, method string, params, result any) error {
			if method != daemon.MethodStatus {
				return fmt.Errorf("unexpected method %s", method)
			}
			if p, ok := params.(daemon.StatusParams); !ok || p.Project != "" {
				return fmt.Errorf("status params %#v, want every project", params)
			}
			b, _ := json.Marshal(status)
			return json.Unmarshal(b, result)
		},
	}, state
}

// S1503 (adj 1034): the dashboard input copies the status's slots.
func TestDashboardInputSlots(t *testing.T) {
	status := dashboardTestStatus()
	status.Slots = &daemon.SlotUse{CloudUsed: 4, CloudCap: 5, LocalUsed: 1, LocalCap: 2}
	app, _ := dashboardApp(t, status, 5)
	in, err := app.dashboardInput(context.Background(), io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	if want := (relayreport.SlotUse{CloudUsed: 4, CloudCap: 5, LocalUsed: 1, LocalCap: 2}); in.Slots == nil || *in.Slots != want {
		t.Errorf("slots = %+v, want %+v", in.Slots, want)
	}
	// A daemon that sends no slots leaves the input without them.
	app, _ = dashboardApp(t, dashboardTestStatus(), 5)
	if in, err = app.dashboardInput(context.Background(), io.Discard); err != nil || in.Slots != nil {
		t.Errorf("without status slots: %+v, %v; want nil", in.Slots, err)
	}
}

func TestDashboardFlagRules(t *testing.T) {
	for _, tc := range []struct {
		args []string
		want string
	}{
		{[]string{"--all", "--project", "p"}, "dashboard: --all and --project are separate"},
		{[]string{"--addr", "127.0.0.1:0", "--html"}, "dashboard: --addr cannot be combined with --html"},
		{[]string{"--out", "D"}, "dashboard: --out requires --html"},
		{[]string{"--static"}, "dashboard: --static requires --html"},
		{[]string{"--static", "--addr", "127.0.0.1:0"}, "dashboard: --static requires --html"},
		{[]string{"--release", "v1"}, "dashboard: --release requires --project"},
		{[]string{"--project", "p", "--release", "v1"}, "dashboard: --release requires --html"},
		{[]string{"--since", "2026-12-01"}, "dashboard: --since requires --project"},
		{[]string{"--json"}, "dashboard: --json is not supported"},
		{[]string{"extra"}, `dashboard takes no arguments, got "extra"`},
		{[]string{"--addr", "0.0.0.0:80"}, "dashboard: --addr must be 127.0.0.1 or localhost"},
	} {
		t.Run(strings.Join(tc.args, " "), func(t *testing.T) {
			app, _ := dashboardApp(t, dashboardTestStatus(), 0)
			ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
			defer cancel()
			var out, errb lockedBuffer
			code := app.Run(ctx, append([]string{"dashboard"}, tc.args...), &out, &errb)
			if code != ExitUsage || !strings.Contains(errb.String()+out.String(), tc.want) {
				t.Errorf("exit %d, stdout %q, stderr %q; want exit 2 naming %q", code, out.String(), errb.String(), tc.want)
			}
		})
	}
}

func TestDashboardHTMLWritesAllProjects(t *testing.T) {
	app, state := dashboardApp(t, dashboardTestStatus(), 5)
	code, out, stderr := run(t, app, "dashboard", "--html")
	dir := filepath.Join(state, "ork", "reports", "all")
	if want := filepath.Join(dir, "dashboard.json") + "\n" + filepath.Join(dir, "dashboard.html") + "\n"; code != ExitOK || out != want {
		t.Fatalf("exit %d, stdout %q, stderr %q; want %q", code, out, stderr, want)
	}
	page, err := os.ReadFile(filepath.Join(dir, "dashboard.html"))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`>alpha</button></td><td>1</td><td>2</td>`, `>beta</button></td><td>0</td><td>unset</td>`} {
		if !strings.Contains(string(page), want) {
			t.Errorf("page lacks %q", want)
		}
	}
	data, err := os.ReadFile(filepath.Join(dir, "dashboard.json"))
	if err != nil {
		t.Fatal(err)
	}
	rows := dashboardRows(t, data)
	for key, want := range map[string]string{
		"need:alpha:decision:#12":     "dashboard.layout: Which sections?",
		"need:beta:held slice:S9":     "Edit launcher",
		"need:beta:spec question:S10": "ork run beta S10 --questions",
	} {
		if got := rows[key]["title"]; got != want {
			t.Errorf("%s title %v, want %q", key, got, want)
		}
	}
	if got := rows["totals"]["needs_you"]; got != float64(3) {
		t.Errorf("needs_you total %v, want the daemon's 1 + 2", got)
	}
	if got := rows["totals"]["global_cap"]; got != float64(5) {
		t.Errorf("global cap %v, want the registry's 5", got)
	}
	if rows["project:beta"]["unavailable"] != true || rows["project:alpha"]["unavailable"] != false {
		t.Errorf("unavailable: alpha %v, beta %v", rows["project:alpha"]["unavailable"], rows["project:beta"]["unavailable"])
	}

	other := t.TempDir()
	code, out, stderr = run(t, app, "dashboard", "--html", "--out", other)
	if want := filepath.Join(other, "dashboard.json") + "\n" + filepath.Join(other, "dashboard.html") + "\n"; code != ExitOK || out != want {
		t.Fatalf("--out: exit %d, stdout %q, stderr %q; want %q", code, out, stderr, want)
	}
	if _, err := os.Stat(filepath.Join(other, "dashboard.html")); err != nil {
		t.Errorf("--out wrote no page: %v", err)
	}
}

func TestDashboardHTMLStatic(t *testing.T) {
	app, state := dashboardApp(t, dashboardTestStatus(), 0)
	code, out, stderr := run(t, app, "dashboard", "--html", "--static")
	dir := filepath.Join(state, "ork", "reports", "all")
	if want := filepath.Join(dir, "dashboard.json") + "\n" + filepath.Join(dir, "dashboard.html") + "\n"; code != ExitOK || out != want {
		t.Fatalf("exit %d, stdout %q, stderr %q; want %q", code, out, stderr, want)
	}
	page, err := os.ReadFile(filepath.Join(dir, "dashboard.html"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(page), "<script") || !strings.Contains(string(page), "<td>alpha</td>") {
		t.Errorf("dashboard.html is not the static page:\n%s", page)
	}
}

// --static changes only the page of one project's relay report (S1498): the
// data file is the same, and the page without it still runs and refreshes.
func TestDashboardHTMLStaticProjectChangesOnlyThePage(t *testing.T) {
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	app := reportApp(t, "")
	plain, static := t.TempDir(), t.TempDir()
	if code, _, stderr := run(t, app, "dashboard", "--project", "p", "--html", "--out", plain); code != ExitOK {
		t.Fatalf("dashboard: exit %d, stderr %q", code, stderr)
	}
	if code, _, stderr := run(t, app, "dashboard", "--project", "p", "--html", "--static", "--out", static); code != ExitOK {
		t.Fatalf("dashboard --static: exit %d, stderr %q", code, stderr)
	}
	read := func(dir, name string) []byte {
		b, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	if !bytes.Equal(read(static, "relay-report.json"), read(plain, "relay-report.json")) {
		t.Error("relay-report.json differs under --static")
	}
	for _, want := range []string{"<script", `http-equiv="refresh"`} {
		if !bytes.Contains(read(plain, "relay-report.html"), []byte(want)) {
			t.Errorf("page without --static missing %q", want)
		}
		if bytes.Contains(read(static, "relay-report.html"), []byte(want)) {
			t.Errorf("page with --static holds %q", want)
		}
	}
}

func TestDashboardHTMLProjectIsTheRelayReport(t *testing.T) {
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	app := reportApp(t, "")
	dash, stats := t.TempDir(), t.TempDir()
	if code, _, stderr := run(t, app, "dashboard", "--project", "p", "--html", "--out", dash); code != ExitOK {
		t.Fatalf("dashboard: exit %d, stderr %q", code, stderr)
	}
	// The relay report of S839, written directly (ork stats --report wrote it
	// until S1103).
	r, err := app.buildReport(context.Background(), "p", "/projects/stats", "", "", io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := relayreport.Write(stats, r, true); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"relay-report.json", "relay-report.html"} {
		got, err := os.ReadFile(filepath.Join(dash, name))
		if err != nil {
			t.Fatal(err)
		}
		want, err := os.ReadFile(filepath.Join(stats, name))
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(got, want) {
			t.Errorf("%s differs from the relay report", name)
		}
	}
}

// serveAndGet runs args on app until its first stdout line, then calls get with
// that line and the command's stderr and ends the server. It returns the exit
// code and both outputs.
func serveAndGet(t *testing.T, app *App, get func(line string, stderr *lockedBuffer), args ...string) (int, string, string) {
	t.Helper()
	stdout := &lineSignal{first: make(chan struct{})}
	stderr := &lockedBuffer{}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	done := make(chan struct{})
	go func() {
		defer close(done)
		defer cancel()
		select {
		case <-stdout.first:
		case <-ctx.Done():
			return
		}
		line, _, _ := strings.Cut(stdout.String(), "\n")
		get(line, stderr)
	}()
	code := app.Run(ctx, args, stdout, stderr)
	<-done
	return code, stdout.String(), stderr.String()
}

// httpGet gets url with host as the Host header and returns the status and body.
func httpGet(t *testing.T, url, host string) (int, string) {
	t.Helper()
	req, err := http.NewRequest("GET", url, nil)
	if err != nil {
		t.Error(err)
		return 0, ""
	}
	if host != "" {
		req.Host = host
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Error(err)
		return 0, ""
	}
	defer resp.Body.Close()
	var b bytes.Buffer
	b.ReadFrom(resp.Body)
	return resp.StatusCode, b.String()
}

func TestDashboardServesAllProjects(t *testing.T) {
	app, _ := dashboardApp(t, dashboardTestStatus(), 0)
	re := regexp.MustCompile(`^serving all projects at (http://(127\.0\.0\.1:[0-9]+)/)` + serveTestToken + `/$`)
	var pageCode, dataCode, wrongToken, wrongHost int
	var page, data string
	lost := false
	code, out, stderr := serveAndGet(t, app, func(line string, stderr *lockedBuffer) {
		m := re.FindStringSubmatch(line)
		if m == nil {
			t.Errorf("line 1 %q", line)
			return
		}
		pageCode, page = httpGet(t, m[1]+serveTestToken+"/", "")
		dataCode, data = httpGet(t, m[1]+serveTestToken+"/report.json", "")
		wrongToken, _ = httpGet(t, m[1]+"wrong/", "")
		_, port, _ := strings.Cut(m[2], ":")
		wrongHost, _ = httpGet(t, m[1]+serveTestToken+"/", "evil.example:"+port)
		// No daemon answers at app.Socket, so the subscribed connection fails
		// and says so once under the command's own label.
		for deadline := time.Now().Add(2 * time.Second); !lost && time.Now().Before(deadline); time.Sleep(5 * time.Millisecond) {
			lost = stderr.String() == "dashboard: daemon connection lost; retrying\n"
		}
	}, "dashboard")
	if !lost {
		t.Errorf("stderr %q, want one dashboard: daemon connection lost line", stderr)
	}
	lines := strings.Split(out, "\n")
	if code != ExitOK || len(lines) < 2 || lines[1] != "press Ctrl-C to stop" {
		t.Fatalf("exit %d, stdout %q, stderr %q", code, out, stderr)
	}
	if pageCode != 200 || !strings.Contains(page, `new EventSource("events")`) || !strings.Contains(page, `>alpha</button></td>`) || !strings.Contains(page, `>beta</button></td>`) {
		t.Errorf("page %d:\n%s", pageCode, page)
	}
	if dataCode != 200 || !strings.Contains(data, `"key": "project:alpha"`) || !strings.Contains(data, `"key": "project:beta"`) {
		t.Errorf("report.json %d:\n%s", dataCode, data)
	}
	if wrongToken != http.StatusNotFound || wrongHost != http.StatusForbidden {
		t.Errorf("wrong token %d, want 404; wrong Host %d, want 403", wrongToken, wrongHost)
	}
}

func TestDashboardServeProjectIsTheRelayPage(t *testing.T) {
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	app := reportApp(t, "")
	app.ServeToken = func() string { return serveTestToken }
	app.Socket = filepath.Join(t.TempDir(), "none.sock")
	re := regexp.MustCompile(`^serving p at http://127\.0\.0\.1:[0-9]+/` + serveTestToken + `/$`)
	lost := false
	get := func(page *string) func(string, *lockedBuffer) {
		return func(line string, stderr *lockedBuffer) {
			if !re.MatchString(line) {
				t.Errorf("line 1 %q", line)
				return
			}
			_, *page = httpGet(t, strings.TrimPrefix(line, "serving p at "), "")
			// No daemon answers at app.Socket: the lost connection is told
			// under the dashboard label, as ork stats --serve told it under its
			// own until S1103.
			for deadline := time.Now().Add(2 * time.Second); !lost && time.Now().Before(deadline); time.Sleep(5 * time.Millisecond) {
				lost = strings.Contains(stderr.String(), "dashboard: daemon connection lost; retrying\n")
			}
		}
	}
	// ork stats p --serve, which this page was compared with, was removed in
	// S1103; the served relay page is its live page with the live rows.
	var dash string
	if code, out, stderr := serveAndGet(t, app, get(&dash), "dashboard", "--project", "p"); code != ExitOK {
		t.Fatalf("dashboard: exit %d, stdout %q, stderr %q", code, out, stderr)
	}
	if !strings.Contains(dash, `new EventSource("events")`) || !strings.Contains(dash, "<h2>Running now</h2>") {
		t.Errorf("dashboard --project p is not the live relay page:\n%s", dash)
	}
	if !lost {
		t.Error("stderr has no dashboard: daemon connection lost line")
	}
}

func TestDashboardWithoutDaemonIsPartial(t *testing.T) {
	app, state := dashboardApp(t, dashboardTestStatus(), 0)
	app.Call = nil
	app.Start = nil
	code, out, stderr := run(t, app, "dashboard", "--html")
	if code != ExitOK {
		t.Fatalf("exit %d, stdout %q, stderr %q", code, out, stderr)
	}
	page, err := os.ReadFile(filepath.Join(state, "ork", "reports", "all", "dashboard.html"))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"Live data incomplete: daemon: ", `>alpha</button></td><td>Not known</td><td>2</td><td>Not known</td><td>Not known</td>`, `>beta</button></td><td>Not known</td><td>unset</td>`} {
		if !strings.Contains(string(page), want) {
			t.Errorf("page lacks %q:\n%s", want, page)
		}
	}
}

// The vendor rows come from the daemon status and every project's run records
// (S1102): alpha's and beta's codex gpt-5 attempts make one usage row, and a
// corrupt record is named on stderr while the page still builds.
func TestDashboardReadsRunStore(t *testing.T) {
	status := dashboardTestStatus()
	status.VendorsOut = []daemon.VendorOut{{Vendor: "grok", Reason: "rate limit", Since: reportClock.Add(-20 * time.Minute)}}
	app, state := dashboardApp(t, status, 0)
	store := runrec.Store{Dir: filepath.Join(state, "ork", "runs")}
	for i, project := range []string{"alpha", "beta"} {
		ended := reportClock.Add(-time.Duration(i+1) * time.Hour)
		role := runrec.RoleRecord{Role: "implementer", Round: 1, Vendor: "codex", Model: "gpt-5", Exit: "ok", StartedAt: ended.Add(-5 * time.Minute), EndedAt: ended, Tokens: 100}
		if _, err := store.Create(runrec.Record{ID: "run-" + project, Project: project, Roles: []runrec.RoleRecord{role}}); err != nil {
			t.Fatal(err)
		}
	}
	bad := filepath.Join(store.Dir, "bad")
	if err := os.MkdirAll(bad, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(bad, "run.json"), []byte("{"), 0600); err != nil {
		t.Fatal(err)
	}
	code, out, stderr := run(t, app, "dashboard", "--html")
	if code != ExitOK {
		t.Fatalf("exit %d, stdout %q, stderr %q", code, out, stderr)
	}
	if !strings.Contains(stderr, "dashboard: run records: ") || !strings.Contains(stderr, "bad") {
		t.Errorf("stderr %q, want the dashboard: run records: line naming the bad record", stderr)
	}
	dir := filepath.Join(state, "ork", "reports", "all")
	page, err := os.ReadFile(filepath.Join(dir, "dashboard.html"))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`<td>codex</td><td>gpt-5</td><td class="opt">1</td><td>2 attempts</td><td class="opt">2</td>`, "grok is out until back (since 11:40; rate limit)"} {
		if !strings.Contains(string(page), want) {
			t.Errorf("page lacks %q", want)
		}
	}
	data, err := os.ReadFile(filepath.Join(dir, "dashboard.json"))
	if err != nil {
		t.Fatal(err)
	}
	if got := dashboardRows(t, data)["usage:codex:gpt-5"]["projects"]; got != float64(2) {
		t.Errorf("codex gpt-5 projects %v, want alpha and beta", got)
	}
}

// The page data carries the history rows of the run store's records (S1207).
func TestDashboardHTMLCarriesHistory(t *testing.T) {
	app, state := dashboardApp(t, dashboardTestStatus(), 0)
	ended := reportClock.Add(-time.Hour)
	// The store stamps the record's times from its own clock.
	store := runrec.Store{Dir: filepath.Join(state, "ork", "runs"), Now: func() time.Time { return ended }}
	role := runrec.RoleRecord{Role: "implementer", Round: 1, Vendor: "codex", Model: "gpt-5", Exit: "ok", StartedAt: ended.Add(-5 * time.Minute), EndedAt: ended, Tokens: 100}
	if _, err := store.Create(runrec.Record{ID: "run-alpha", Project: "alpha", Item: "S1", State: runrec.StateCommitted, Roles: []runrec.RoleRecord{role}}); err != nil {
		t.Fatal(err)
	}
	out := t.TempDir()
	if code, stdout, stderr := run(t, app, "dashboard", "--html", "--out", out); code != ExitOK {
		t.Fatalf("exit %d, stdout %q, stderr %q", code, stdout, stderr)
	}
	data, err := os.ReadFile(filepath.Join(out, "dashboard.json"))
	if err != nil {
		t.Fatal(err)
	}
	rows := dashboardRows(t, data)
	for key, kind := range map[string]string{
		"step:run-alpha:0":                        "dash_step",
		"record:run-alpha":                        "dash_record",
		"day:2026-12-03:alpha:codex":              "dash_day",
		"landed_day:2026-12-03:alpha":             "dash_landed_day",
		"model:24h:alpha:implementer:codex:gpt-5": "dash_model",
	} {
		if got := rows[key]["kind"]; got != kind {
			t.Errorf("%s kind %v, want %s", key, got, kind)
		}
	}
	if got := rows["step:run-alpha:0"]["tokens"]; got != float64(100) {
		t.Errorf("step tokens %v, want 100", got)
	}
	if got := rows["record:run-alpha"]["landed"]; got != true {
		t.Errorf("record landed %v, want true", got)
	}
}

const (
	publishAllSlug     = "0da1130e-cad2-468f-a6fc-5a1b6472695f"
	publishProjectSlug = "777070bd-5fa2-424d-aafc-b79ec2a6210d"
)

// publishApp is a dashboardApp for ork dashboard publish (S1589): dashboard
// is the registry's dashboard_artifact, alpha has the report_artifact report
// and beta has none. The fake slicer answers alpha's report calls, and exits
// statsExit on its relay statistics.
func publishApp(t *testing.T, dashboard, report string, statsExit int) (*App, string) {
	t.Helper()
	app, state := dashboardApp(t, dashboardTestStatus(), 0,
		registry.Project{Name: "alpha", Path: "/projects/alpha", ReportArtifact: report},
		registry.Project{Name: "beta", Path: "/projects/beta"})
	file, err := loadRegistry()
	if err != nil {
		t.Fatal(err)
	}
	file.DashboardArtifact = dashboard
	path, err := registry.DefaultPath()
	if err != nil {
		t.Fatal(err)
	}
	if err := registry.Save(path, file); err != nil {
		t.Fatal(err)
	}
	stats := clitest.Route{Tool: "slicer", Args: []string{"relay-run", "stats", "--json", "--root", "/projects/alpha"}, File: recordedSlicer("relay-run-stats-per-run.json")}
	if statsExit != 0 {
		stats = clitest.Route{Tool: "slicer", Args: stats.Args, Stderr: "stats broke", Exit: statsExit}
	}
	log, ledger := reportLog(), reportLedger()
	log.Args[len(log.Args)-1], log.Stdout = "/projects/alpha", "[]"
	ledger.Args[len(ledger.Args)-1], ledger.Stdout = "/projects/alpha", `{"runs":[]}`
	fake := clitest.Install(t, stats,
		clitest.Route{Tool: "slicer", Args: []string{"list", "--all", "--json", "--lean", "--root", "/projects/alpha"}, File: recordedSlicer("list-all.json")},
		log, ledger)
	app.Tools.Slicer = fake.Bin("slicer")
	return app, state
}

// readPublishList decodes DIR/publish.json as it is written.
func readPublishList(t *testing.T, dir string) map[string]any {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(dir, "publish.json"))
	if err != nil {
		t.Fatal(err)
	}
	var list map[string]any
	if err := json.Unmarshal(data, &list); err != nil {
		t.Fatalf("publish.json: %v\n%s", err, data)
	}
	return list
}

func publishAllPage(dir string) map[string]any {
	return map[string]any{"page": "all", "slug": publishAllSlug, "as": "index.html", "path": filepath.Join(dir, "all", "dashboard.html")}
}

func publishAlphaPage(dir string) map[string]any {
	return map[string]any{"page": "project", "project": "alpha", "slug": publishProjectSlug, "as": "index.html", "path": filepath.Join(dir, "projects", "alpha", "relay-report.html")}
}

// dirNames lists the names in dir.
func dirNames(t *testing.T, dir string) []string {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	names := []string{}
	for _, e := range entries {
		names = append(names, e.Name())
	}
	return names
}

func TestDashboardPublishWritesBothPagesAndTheList(t *testing.T) {
	app, _ := publishApp(t, publishAllSlug, publishProjectSlug, 0)
	// built_at is written in UTC whatever the clock's zone.
	app.Now = func() time.Time { return reportClock.In(time.FixedZone("west", -5*3600)) }
	dir := t.TempDir()
	code, out, stderr := run(t, app, "dashboard", "publish", "--out", dir)
	if want := filepath.Join(dir, "publish.json") + "\n"; code != ExitOK || out != want {
		t.Fatalf("exit %d, stdout %q, stderr %q; want %q", code, out, stderr, want)
	}
	want := map[string]any{"built_at": "2026-12-03T12:00:00Z", "pages": []any{publishAllPage(dir), publishAlphaPage(dir)}}
	if got := readPublishList(t, dir); !reflect.DeepEqual(got, want) {
		t.Errorf("publish.json:\n got %v\nwant %v", got, want)
	}
	info, err := os.Stat(filepath.Join(dir, "publish.json"))
	if err != nil || info.Mode().Perm() != 0o600 {
		t.Errorf("publish.json mode %v, %v; want 0600", info.Mode(), err)
	}
	if got, want := dirNames(t, dir), []string{"all", "projects", "publish.json"}; !reflect.DeepEqual(got, want) {
		t.Errorf("DIR holds %q, want %q", got, want)
	}
	if got, want := dirNames(t, filepath.Join(dir, "projects")), []string{"alpha"}; !reflect.DeepEqual(got, want) {
		t.Errorf("DIR/projects holds %q, want %q", got, want)
	}
	for path, marker := range map[string]string{
		filepath.Join(dir, "all", "dashboard.html"):                  "<td>alpha</td>",
		filepath.Join(dir, "projects", "alpha", "relay-report.html"): "alpha",
	} {
		page, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(page), "<script") || strings.Contains(string(page), `http-equiv="refresh"`) || !strings.Contains(string(page), marker) {
			t.Errorf("%s is not the static page:\n%s", path, page)
		}
	}
}

func TestDashboardPublishSkipsTheAllPageWithoutItsSlug(t *testing.T) {
	app, _ := publishApp(t, "", publishProjectSlug, 0)
	dir := t.TempDir()
	code, out, stderr := run(t, app, "dashboard", "publish", "--out", dir)
	if code != ExitOK {
		t.Fatalf("exit %d, stdout %q, stderr %q", code, out, stderr)
	}
	want := []any{publishAlphaPage(dir)}
	if got := readPublishList(t, dir)["pages"]; !reflect.DeepEqual(got, want) {
		t.Errorf("pages %v, want %v", got, want)
	}
	if got, want := dirNames(t, dir), []string{"projects", "publish.json"}; !reflect.DeepEqual(got, want) {
		t.Errorf("DIR holds %q, want %q", got, want)
	}
}

// With no --out the pages go to reports/publish of ork's state directory, and
// with only the all-projects slug no project page is built (S1589).
func TestDashboardPublishDefaultDirectory(t *testing.T) {
	app, state := publishApp(t, publishAllSlug, "", 0)
	dir := filepath.Join(state, "ork", "reports", "publish")
	code, out, stderr := run(t, app, "dashboard", "publish")
	if want := filepath.Join(dir, "publish.json") + "\n"; code != ExitOK || out != want {
		t.Fatalf("exit %d, stdout %q, stderr %q; want %q", code, out, stderr, want)
	}
	if got, want := readPublishList(t, dir)["pages"], []any{publishAllPage(dir)}; !reflect.DeepEqual(got, want) {
		t.Errorf("pages %v, want %v", got, want)
	}
}

// The paths in publish.json are absolute even when --out is not (S1589).
func TestDashboardPublishRelativeOutIsMadeAbsolute(t *testing.T) {
	app, _ := publishApp(t, publishAllSlug, "", 0)
	work := t.TempDir()
	t.Chdir(work)
	cwd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(cwd, "pub")
	code, out, stderr := run(t, app, "dashboard", "publish", "--out", "pub")
	if want := filepath.Join(dir, "publish.json") + "\n"; code != ExitOK || out != want {
		t.Fatalf("exit %d, stdout %q, stderr %q; want %q", code, out, stderr, want)
	}
	if got, want := readPublishList(t, dir)["pages"], []any{publishAllPage(dir)}; !reflect.DeepEqual(got, want) {
		t.Errorf("pages %v, want %v", got, want)
	}
}

// stalePublishList leaves an older publish.json in dir.
func stalePublishList(t *testing.T, dir string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, "publish.json"), []byte("{}\n"), 0o600); err != nil {
		t.Fatal(err)
	}
}

func assertNoPublishList(t *testing.T, dir string) {
	t.Helper()
	if _, err := os.Stat(filepath.Join(dir, "publish.json")); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("publish.json is left in DIR: %v", err)
	}
}

func TestDashboardPublishNeedsASlug(t *testing.T) {
	app, _ := publishApp(t, "", "", 0)
	dir := t.TempDir()
	stalePublishList(t, dir)
	code, out, stderr := run(t, app, "dashboard", "publish", "--out", dir)
	want := "ork: dashboard publish: no artifact slug is set; set one with ork settings set --dashboard-artifact SLUG or ork projects set NAME --report-artifact SLUG\n"
	if code != ExitFailure || out != "" || stderr != want {
		t.Fatalf("exit %d, stdout %q, stderr %q; want exit 1 and %q", code, out, stderr, want)
	}
	assertNoPublishList(t, dir)
}

func TestDashboardPublishBuildErrorWritesNoList(t *testing.T) {
	app, _ := publishApp(t, publishAllSlug, publishProjectSlug, 1)
	dir := t.TempDir()
	stalePublishList(t, dir)
	code, out, stderr := run(t, app, "dashboard", "publish", "--out", dir)
	if code != ExitFailure || out != "" || !strings.Contains(stderr, "ork: dashboard publish: alpha: ") || !strings.Contains(stderr, "stats broke") {
		t.Fatalf("exit %d, stdout %q, stderr %q; want exit 1 naming alpha", code, out, stderr)
	}
	assertNoPublishList(t, dir)
}

// A failed all-projects page is named "all" and leaves no list (S1589).
func TestDashboardPublishAllPageErrorWritesNoList(t *testing.T) {
	app, _ := publishApp(t, publishAllSlug, publishProjectSlug, 0)
	dir := t.TempDir()
	stalePublishList(t, dir)
	// A file where the page's directory goes makes the write fail.
	if err := os.WriteFile(filepath.Join(dir, "all"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	code, out, stderr := run(t, app, "dashboard", "publish", "--out", dir)
	if code != ExitFailure || out != "" || !strings.Contains(stderr, "ork: dashboard publish: all: ") {
		t.Fatalf("exit %d, stdout %q, stderr %q; want exit 1 naming all", code, out, stderr)
	}
	assertNoPublishList(t, dir)
}

func TestDashboardPublishUsage(t *testing.T) {
	for _, tc := range []struct {
		args []string
		want string
	}{
		{[]string{"extra"}, `dashboard publish takes no arguments, got "extra"`},
		{[]string{"--all"}, "dashboard publish: flag provided but not defined: -all"},
		{[]string{"--project", "alpha"}, "dashboard publish: flag provided but not defined: -project"},
		{[]string{"--html"}, "dashboard publish: flag provided but not defined: -html"},
		{[]string{"--static"}, "dashboard publish: flag provided but not defined: -static"},
		{[]string{"--json"}, "dashboard publish: flag provided but not defined: -json"},
	} {
		t.Run(strings.Join(tc.args, " "), func(t *testing.T) {
			app, _ := publishApp(t, publishAllSlug, publishProjectSlug, 0)
			dir := t.TempDir()
			stalePublishList(t, dir)
			code, out, stderr := run(t, app, append([]string{"dashboard", "publish", "--out", dir}, tc.args...)...)
			if code != ExitUsage || !strings.Contains(stderr+out, tc.want) {
				t.Errorf("exit %d, stdout %q, stderr %q; want exit 2 naming %q", code, out, stderr, tc.want)
			}
			// A usage error touches nothing.
			if got, want := dirNames(t, dir), []string{"publish.json"}; !reflect.DeepEqual(got, want) {
				t.Errorf("DIR holds %q, want %q", got, want)
			}
		})
	}
}

func TestDashboardHelp(t *testing.T) {
	const want = "ork dashboard [--all | --project NAME] [--html [--out DIR]] [--addr HOST:PORT]"
	for _, args := range [][]string{{"dashboard", "--help"}, {"help"}, {"help", "dashboard"}} {
		code, out, _ := run(t, &App{}, args...)
		if code != ExitOK || !strings.Contains(strings.Join(strings.Fields(out), " "), want) {
			t.Errorf("%v: exit %d, output lacks %q:\n%s", args, code, want, out)
		}
	}
	_, out, _ := run(t, &App{}, "dashboard", "--help")
	for _, want := range []string{"--since and --release need --project", "[--addr HOST:PORT] [--since DATE] [--release KEY] [--static]",
		"--static (with --html) writes the small page with no script, data or refresh"} {
		if !strings.Contains(strings.Join(strings.Fields(out), " "), want) {
			t.Errorf("dashboard --help lacks %q:\n%s", want, out)
		}
	}
}
