// SPDX-License-Identifier: GPL-3.0-or-later

package cli

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"time"

	"github.com/squalor-xyz/ork/internal/daemon"
	"github.com/squalor-xyz/ork/internal/handoff"
	"github.com/squalor-xyz/ork/internal/registry"
	"github.com/squalor-xyz/ork/internal/relayreport"
	"github.com/squalor-xyz/ork/internal/runrec"
)

// dashboard is ork dashboard (S1101, *proposed*; adj 924, 929, 932, 940,
// 942). With no flag it serves the all-projects page live on 127.0.0.1 until
// ctx ends, through the report server (serveReport); --html writes the static
// page and its data instead, and --static with it writes the small page with
// no script (S1496, adj 1033). --project NAME is that project's relay report
// page, served (statsServe) or written (statsReport); it replaced ork stats
// --serve and --report (S1103, adj 927). With --project and --html, --static
// writes that page with no script or refresh (S1498, adj 1033). The word
// publish is its own command (dashboardPublish, S1589).
func (a *App) dashboard(ctx context.Context, o *output, args []string) int {
	if len(args) > 0 && args[0] == "publish" {
		return a.dashboardPublish(ctx, o, args[1:])
	}
	fs := flag.NewFlagSet("dashboard", flag.ContinueOnError)
	all := fs.Bool("all", false, "every registered project (the default)")
	project := fs.String("project", "", "one project's relay report page")
	html := fs.Bool("html", false, "write the static page instead of serving")
	out := fs.String("out", "", "the directory --html writes to")
	static := fs.Bool("static", false, "with --html, write the small page with no script, data or refresh (adj 1033)")
	addr := fs.String("addr", "", "the loopback HOST:PORT to serve on")
	since := fs.String("since", "", "pass the date through to slicer; needs --project")
	release := fs.String("release", "", "the report's target release; needs --project and --html")
	asJSON := fs.Bool("json", false, "not supported")
	pos, err := parse(fs, args)
	if err != nil {
		return o.usage("dashboard: %v", err)
	}
	switch {
	case len(pos) > 0:
		return o.usage("dashboard takes no arguments, got %q", pos[0])
	case *asJSON:
		return o.usage("dashboard: --json is not supported; the page's data is its JSON file")
	case *all && *project != "":
		return o.usage("dashboard: --all and --project are separate")
	case *html && *addr != "":
		return o.usage("dashboard: --addr cannot be combined with --html")
	case !*html && *out != "":
		return o.usage("dashboard: --out requires --html")
	case *static && !*html:
		return o.usage("dashboard: --static requires --html")
	case *project == "" && *since != "":
		return o.usage("dashboard: --since requires --project")
	case *project == "" && *release != "":
		return o.usage("dashboard: --release requires --project")
	case !*html && *release != "":
		return o.usage("dashboard: --release requires --html")
	}
	if *project != "" {
		p, code, ok := a.registeredProject(o, *project)
		if !ok {
			return code
		}
		if *html {
			return a.statsReport(ctx, o, p, p.Path, *since, *release, *out, *static)
		}
		return a.statsServe(ctx, o, p, p.Path, *since, *addr)
	}
	if *html {
		return a.dashboardHTML(ctx, o, *out, *static)
	}
	return a.dashboardServe(ctx, o, *addr)
}

// dashboardNow is the clock of the dashboard pages.
func (a *App) dashboardNow() time.Time {
	if a.Now != nil {
		return a.Now()
	}
	return time.Now()
}

// dashboardHTML writes the static all-projects page and its data into out,
// else into reports/all of ork's state directory (adj 932), and prints each
// path on its own line. static picks the page with no script, data or refresh
// (relayreport.WriteDashboardStatic).
func (a *App) dashboardHTML(ctx context.Context, o *output, out string, static bool) int {
	in, err := a.dashboardInput(ctx, o.stderr)
	if err != nil {
		return o.failErr(err)
	}
	if out == "" {
		paths, err := daemon.DefaultPaths()
		if err != nil {
			return o.failErr(err)
		}
		out = filepath.Join(paths.Dir, "reports", "all")
	}
	write := relayreport.WriteDashboard
	if static {
		write = relayreport.WriteDashboardStatic
	}
	files, err := write(out, relayreport.BuildDashboard(in, a.dashboardNow()))
	if err != nil {
		return o.failErr(err)
	}
	for _, path := range files {
		fmt.Fprintln(o.stdout, path)
	}
	return ExitOK
}

// publishList is publish.json (S1589; adj 1072): when ork built the pages and
// one entry for each page, in build order.
type publishList struct {
	BuiltAt string        `json:"built_at"` // RFC 3339, UTC
	Pages   []publishPage `json:"pages"`
}

// publishPage is one built static page and where the session that reads
// publish.json publishes it (S1589; adj 1072). ork does not publish.
type publishPage struct {
	Page    string `json:"page"`              // "all" or "project"
	Project string `json:"project,omitempty"` // set on a project page
	Slug    string `json:"slug"`              // the artifact to publish to
	As      string `json:"as"`                // the name the artifact serves it as
	Path    string `json:"path"`              // the built page, absolute
}

// dashboardPublish is ork dashboard publish [--out DIR] (S1589; adj 1063,
// 1072): it builds the static all-projects page into DIR/all when
// dashboard_artifact is set, and the static relay report of each project with
// a report_artifact into DIR/projects/NAME, writes DIR/publish.json and prints
// its path. DIR is reports/publish of ork's state directory unless --out names
// one. An older publish.json goes first, so a failed build leaves none.
func (a *App) dashboardPublish(ctx context.Context, o *output, args []string) int {
	fs := flag.NewFlagSet("dashboard publish", flag.ContinueOnError)
	out := fs.String("out", "", "the directory the pages and publish.json go to")
	pos, err := parse(fs, args)
	if err != nil {
		return o.usage("dashboard publish: %v", err)
	}
	if len(pos) > 0 {
		return o.usage("dashboard publish takes no arguments, got %q", pos[0])
	}
	dir := *out
	if dir == "" {
		paths, err := daemon.DefaultPaths()
		if err != nil {
			return o.failErr(err)
		}
		dir = filepath.Join(paths.Dir, "reports", "publish")
	}
	dir, err = filepath.Abs(dir)
	if err != nil {
		return o.failErr(err)
	}
	listPath := filepath.Join(dir, "publish.json")
	if err := os.Remove(listPath); err != nil && !errors.Is(err, os.ErrNotExist) {
		return o.failErr(err)
	}
	file, err := loadRegistry()
	if err != nil {
		return o.failErr(err)
	}
	hasReport := func(p registry.Project) bool { return p.ReportArtifact != "" }
	if file.DashboardArtifact == "" && !slices.ContainsFunc(file.Projects, hasReport) {
		return o.failErr(errors.New("dashboard publish: no artifact slug is set; set one with ork settings set --dashboard-artifact SLUG or ork projects set NAME --report-artifact SLUG"))
	}
	list := publishList{BuiltAt: a.dashboardNow().UTC().Format(time.RFC3339)}
	failed := func(page string, err error) int {
		return o.failErr(fmt.Errorf("dashboard publish: %s: %w", page, err))
	}
	if file.DashboardArtifact != "" {
		in, err := a.dashboardInput(ctx, o.stderr)
		if err != nil {
			return failed("all", err)
		}
		allDir := filepath.Join(dir, "all")
		if _, err := relayreport.WriteDashboardStatic(allDir, relayreport.BuildDashboard(in, a.dashboardNow())); err != nil {
			return failed("all", err)
		}
		list.Pages = append(list.Pages, publishPage{Page: "all", Slug: file.DashboardArtifact, As: "index.html", Path: filepath.Join(allDir, "dashboard.html")})
	}
	for _, p := range file.Projects {
		if !hasReport(p) {
			continue
		}
		projectDir := filepath.Join(dir, "projects", p.Name)
		if _, err := a.writeProjectReport(ctx, p.Name, p.Path, "", "", projectDir, true, o.stderr); err != nil {
			return failed(p.Name, err)
		}
		list.Pages = append(list.Pages, publishPage{Page: "project", Project: p.Name, Slug: p.ReportArtifact, As: "index.html", Path: filepath.Join(projectDir, "relay-report.html")})
	}
	data, err := json.MarshalIndent(list, "", "  ")
	if err != nil {
		return o.failErr(err)
	}
	if err := handoff.WriteFile(listPath, append(data, '\n')); err != nil {
		return o.failErr(err)
	}
	fmt.Fprintln(o.stdout, listPath)
	return ExitOK
}

// dashboardServe serves the all-projects page live (serveReport). It rebuilds
// on a run, open-record or items notice of any project, and its daemon
// connection subscribes to every registered project, read again at each
// connect.
func (a *App) dashboardServe(ctx context.Context, o *output, addr string) int {
	return a.serveReport(ctx, o, serveSpec{
		command: "dashboard",
		label:   "dashboard",
		name:    "all projects",
		addr:    addr,
		focus: func() ([]string, error) {
			file, err := loadRegistry()
			if err != nil {
				return nil, err
			}
			var names []string
			for _, p := range file.Projects {
				names = append(names, p.Name)
			}
			return names, nil
		},
		build: func(ctx context.Context) ([]byte, []byte, error) { return a.dashboardBuild(ctx, o.stderr) },
	})
}

// dashboardBuild is one build of the served all-projects page: its data and
// its live page (relayreport.DashboardPage with live set). A run record that
// cannot be read is named on warnings.
func (a *App) dashboardBuild(ctx context.Context, warnings io.Writer) (data, page []byte, err error) {
	in, err := a.dashboardInput(ctx, warnings)
	if err != nil {
		return nil, nil, err
	}
	r := relayreport.BuildDashboard(in, a.dashboardNow())
	data, err = json.MarshalIndent(r, "", "  ")
	if err != nil {
		return nil, nil, err
	}
	page, err = relayreport.DashboardPage(r, true)
	if err != nil {
		return nil, nil, err
	}
	return append(data, '\n'), page, nil
}

// loadRegistry reads the registry at its default path.
func loadRegistry() (*registry.File, error) {
	path, err := registry.DefaultPath()
	if err != nil {
		return nil, err
	}
	return registry.Load(path)
}

// dashboardStatus reads one status of every project without printing: through
// App.Call when it is set, else on a new daemon connection (App.connect, which
// starts the daemon when none answers; adj 929) that it closes.
func (a *App) dashboardStatus(ctx context.Context) (daemon.StatusResult, error) {
	var res daemon.StatusResult
	if a.Call != nil {
		return res, a.Call(ctx, daemon.MethodStatus, daemon.StatusParams{}, &res)
	}
	c, err := a.connect(ctx)
	if err != nil {
		return res, err
	}
	defer c.Close()
	return res, c.Call(ctx, daemon.MethodStatus, daemon.StatusParams{}, &res)
}

// dashboardInput fills the all-projects dashboard from the registry's caps,
// one daemon status and every project's run records. When the status cannot
// be read the input lists the registry's projects with only Name and Cap and
// carries the error as LiveError, so the page says the live parts are not
// known (adj 929, 940, 942); the run records are read either way (S1102). The
// run store is read once and read-only, as buildReport does; a record that
// cannot be read is named on warnings as "dashboard: run records: ERR" and the
// readable ones stay.
func (a *App) dashboardInput(ctx context.Context, warnings io.Writer) (relayreport.DashboardInput, error) {
	file, err := loadRegistry()
	if err != nil {
		return relayreport.DashboardInput{}, err
	}
	in := relayreport.DashboardInput{GlobalCap: file.GlobalCap}
	paths, err := daemon.DefaultPaths()
	if err != nil {
		return relayreport.DashboardInput{}, err
	}
	stored, err := (&runrec.Store{Dir: filepath.Join(paths.Dir, "runs")}).List()
	if err != nil {
		fmt.Fprintf(warnings, "dashboard: run records: %v\n", err)
	}
	for _, run := range stored {
		in.Records = append(in.Records, run.Snapshot())
	}
	caps := map[string]int{}
	for _, p := range file.Projects {
		caps[p.Name] = p.Cap
	}
	status, err := a.dashboardStatus(ctx)
	if err != nil {
		in.LiveError = "daemon: " + err.Error()
		for _, p := range file.Projects {
			in.Projects = append(in.Projects, relayreport.DashboardProject{Name: p.Name, Cap: p.Cap})
		}
		return in, nil
	}
	in.VendorsOut = status.VendorsOut
	if s := status.Slots; s != nil {
		in.Slots = &relayreport.SlotUse{CloudUsed: s.CloudUsed, CloudCap: s.CloudCap, LocalUsed: s.LocalUsed, LocalCap: s.LocalCap}
	}
	for _, p := range status.Projects {
		dp := relayreport.DashboardProject{Name: p.Name, Cap: caps[p.Name], NeedsYou: p.NeedsYou, Unavailable: p.Unavailable, Runs: p.EngineRuns}
		for _, r := range p.Open {
			dp.Needs = append(dp.Needs, relayreport.DashboardNeed{Kind: "decision", ID: fmt.Sprintf("#%d", r.ID), Title: r.Key + ": " + r.Title})
		}
		for _, h := range p.Held {
			dp.Needs = append(dp.Needs, relayreport.DashboardNeed{Kind: "held slice", ID: h.ID, Title: h.Title})
		}
		for _, q := range p.SpecQuestions {
			dp.Needs = append(dp.Needs, relayreport.DashboardNeed{Kind: "spec question", ID: q.Item, Title: q.List})
		}
		in.Projects = append(in.Projects, dp)
	}
	return in, nil
}
