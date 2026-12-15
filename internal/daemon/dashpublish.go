// SPDX-License-Identifier: GPL-3.0-or-later

package daemon

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"time"

	"github.com/squalor-xyz/ork/internal/handoff"
	"github.com/squalor-xyz/ork/internal/registry"
	"github.com/squalor-xyz/ork/internal/relayreport"
	"github.com/squalor-xyz/ork/internal/runrec"
	"github.com/squalor-xyz/ork/internal/slicercli"
)

// PublishList is publish.json (S1589; adj 1072): when ork built the pages and
// one entry for each page, in build order. The daemon builds the pages in each
// autopilot pass (S1619, *proposed*; adj 1083).
type PublishList struct {
	BuiltAt string        `json:"built_at"` // RFC 3339, UTC
	Pages   []PublishPage `json:"pages"`
}

// PublishPage is one built static page and where the session that reads
// publish.json publishes it (S1589; adj 1072). ork does not publish (adj 1063).
type PublishPage struct {
	Page    string `json:"page"`              // "all" or "project"
	Project string `json:"project,omitempty"` // set on a project page
	Slug    string `json:"slug"`              // the artifact to publish to
	As      string `json:"as"`                // the name the artifact serves it as
	Path    string `json:"path"`              // the built page, absolute
}

// ReportConfig is what the report builders read (S1619, *proposed*): the daemon
// fills it from its own state and the CLI from the tools and files of its host.
// Registry reads the registry, Store holds the run records, Status reads one
// status of every project, and Now is the clock. A warning that leaves a page
// whole, such as a run record that cannot be read, goes to Warnings.
type ReportConfig struct {
	Slicer   slicercli.Client
	Store    *runrec.Store
	Registry func() (*registry.File, error)
	Status   func(context.Context) (StatusResult, error)
	Now      func() time.Time
	Warnings io.Writer
}

// DashboardInput fills the all-projects dashboard from the registry's caps, one
// daemon status and every project's run records (S1101; adj 929, 940, 942).
// When the status cannot be read the input lists the registry's projects with
// only Name and Cap and carries the error as LiveError, so the page says the
// live parts are not known; the run records are read either way (S1102). The
// run store is read once and read-only; a record that cannot be read is named on
// the warnings as "dashboard: run records: ERR" and the readable ones stay.
func DashboardInput(ctx context.Context, cfg ReportConfig) (relayreport.DashboardInput, error) {
	file, err := cfg.Registry()
	if err != nil {
		return relayreport.DashboardInput{}, err
	}
	in := relayreport.DashboardInput{GlobalCap: file.GlobalCap}
	stored, err := cfg.Store.List()
	if err != nil {
		fmt.Fprintf(cfg.Warnings, "dashboard: run records: %v\n", err)
	}
	for _, run := range stored {
		in.Records = append(in.Records, run.Snapshot())
	}
	caps := map[string]int{}
	for _, p := range file.Projects {
		caps[p.Name] = p.Cap
	}
	status, err := cfg.Status(ctx)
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
		dp := relayreport.DashboardProject{Name: p.Name, Cap: caps[p.Name], NeedsYou: p.ShownNeedsYou(), Unavailable: p.Unavailable, Runs: p.EngineRuns}
		// A muted project's asks stay off the Needs you table (S1204; adj 1161).
		if p.Muted {
			in.Projects = append(in.Projects, dp)
			continue
		}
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

// BuildReport reads slicer's per-run statistics and every item of the project at
// root and lays out the report rows (S1619, *proposed*; moved from the CLI).
func BuildReport(ctx context.Context, cfg ReportConfig, identity, root, since, release string) (relayreport.Report, error) {
	stats, err := cfg.Slicer.RelayStatsPerRun(ctx, root, since)
	if err != nil {
		return relayreport.Report{}, err
	}
	items, err := cfg.Slicer.ListAll(ctx, root)
	if err != nil {
		return relayreport.Report{}, err
	}
	now := cfg.Now()
	stored, err := cfg.Store.List()
	if err != nil && len(stored) == 0 {
		return relayreport.Report{}, err
	}
	if err != nil {
		fmt.Fprintf(cfg.Warnings, "relay report run records: %v\n", err)
	}
	var runs []runrec.Record
	for _, run := range stored {
		rec := run.Snapshot()
		if rec.Project == identity {
			runs = append(runs, rec)
		}
	}
	r := relayreport.Build(identity, since, release, stats, items, runs, now)
	// The burndown is extra: a failed log call leaves the report without it.
	log, err := cfg.Slicer.StatusLog(ctx, root, now.AddDate(0, 0, -14))
	if err != nil {
		fmt.Fprintf(cfg.Warnings, "relay report burndown: %v\n", err)
	} else {
		relayreport.AddBurndown(&r, items, relayreport.Target(r), log, now)
	}
	// So are the spec checks: a failed ledger read leaves them out.
	ledger, err := cfg.Slicer.RelayRuns(ctx, root, false)
	if err != nil {
		fmt.Fprintf(cfg.Warnings, "relay report spec checks: %v\n", err)
	} else {
		relayreport.AddSpecChurn(&r, ledger, relayreport.Titles(items), now)
	}
	return r, nil
}

// WriteProjectReport builds one project's relay report and writes it into out,
// and returns the paths written. static picks the page with no script or
// refresh.
func WriteProjectReport(ctx context.Context, cfg ReportConfig, identity, root, since, release, out string, static bool) ([]string, error) {
	r, err := BuildReport(ctx, cfg, identity, root, since, release)
	if err != nil {
		return nil, err
	}
	if static {
		return relayreport.WriteStatic(out, r)
	}
	return relayreport.Write(out, r, true)
}

// BuildPublish builds the static all-projects page into DIR/all when
// dashboard_artifact is set, and the static relay report of each project with a
// report_artifact into DIR/projects/NAME, and writes DIR/publish.json (S1589;
// adj 1063, adj 1072). An older publish.json goes first, so a failed build
// leaves none. With no artifact slug set it writes nothing and returns no list.
// A page that fails to build names itself in the error as "dashboard publish:
// PAGE: ERR". It does not publish: a session does (adj 1063).
func BuildPublish(ctx context.Context, cfg ReportConfig, dir string) (*PublishList, error) {
	dir, err := filepath.Abs(dir)
	if err != nil {
		return nil, err
	}
	listPath := filepath.Join(dir, "publish.json")
	if err := os.Remove(listPath); err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	file, err := cfg.Registry()
	if err != nil {
		return nil, err
	}
	hasReport := func(p registry.Project) bool { return p.ReportArtifact != "" }
	if file.DashboardArtifact == "" && !slices.ContainsFunc(file.Projects, hasReport) {
		return nil, nil
	}
	list := &PublishList{BuiltAt: cfg.Now().UTC().Format(time.RFC3339)}
	failed := func(page string, err error) error {
		return fmt.Errorf("dashboard publish: %s: %w", page, err)
	}
	if file.DashboardArtifact != "" {
		in, err := DashboardInput(ctx, cfg)
		if err != nil {
			return nil, failed("all", err)
		}
		allDir := filepath.Join(dir, "all")
		if _, err := relayreport.WriteDashboardStatic(allDir, relayreport.BuildDashboard(in, cfg.Now())); err != nil {
			return nil, failed("all", err)
		}
		list.Pages = append(list.Pages, PublishPage{Page: "all", Slug: file.DashboardArtifact, As: "index.html", Path: filepath.Join(allDir, "dashboard.html")})
	}
	for _, p := range file.Projects {
		if !hasReport(p) {
			continue
		}
		projectDir := filepath.Join(dir, "projects", p.Name)
		if _, err := WriteProjectReport(ctx, cfg, p.Name, p.Path, "", "", projectDir, true); err != nil {
			return nil, failed(p.Name, err)
		}
		list.Pages = append(list.Pages, PublishPage{Page: "project", Project: p.Name, Slug: p.ReportArtifact, As: "index.html", Path: filepath.Join(projectDir, "relay-report.html")})
	}
	data, err := json.MarshalIndent(list, "", "  ")
	if err != nil {
		return nil, err
	}
	if err := handoff.WriteFile(listPath, append(data, '\n')); err != nil {
		return nil, err
	}
	return list, nil
}

// dashboardPublish builds the publish pages inside the daemon (S1619,
// *proposed*; adj 1083): BuildPublish with the daemon's own registry, run store,
// slicer and status. Warnings go to the daemon log.
func (d *Daemon) dashboardPublish(ctx context.Context, dir string) (*PublishList, error) {
	return BuildPublish(ctx, ReportConfig{
		Slicer:   d.runs.deps.Slicer,
		Store:    d.runs.deps.Store,
		Registry: d.loadRegistry,
		Status: func(ctx context.Context) (StatusResult, error) {
			res, err := d.status(ctx, StatusParams{})
			if err != nil {
				return StatusResult{}, err
			}
			return *res, nil
		},
		Now:      d.cfg.Clock.Now,
		Warnings: os.Stderr,
	}, dir)
}
