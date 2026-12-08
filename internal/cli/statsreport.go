// SPDX-License-Identifier: GPL-3.0-or-later

package cli

import (
	"context"
	"fmt"
	"github.com/squalor-xyz/ork/internal/daemon"
	"github.com/squalor-xyz/ork/internal/registry"
	"github.com/squalor-xyz/ork/internal/relayreport"
	"github.com/squalor-xyz/ork/internal/runrec"
	"github.com/squalor-xyz/ork/internal/slicercli"
	"io"
	"path/filepath"
	"time"
)

// statsReport writes one project's relay report and its page: ork dashboard
// --project NAME --html (S1101), which replaced ork stats --report (S1103,
// adj 927). static writes the page with no script or refresh (--static, S1498,
// adj 1033).
func (a *App) statsReport(ctx context.Context, o *output, project registry.Project, root, since, release, out string, static bool) int {
	// The registry name is the identity used by the daemon; unregistered cwd
	// reports use the absolute path, so unrelated checkouts cannot collide.
	identity := project.Name
	if identity == "" {
		path, err := registry.DefaultPath()
		if err != nil {
			return o.failErr(err)
		}
		file, err := registry.Load(path)
		if err != nil {
			return o.failErr(err)
		}
		for _, p := range file.Projects {
			if p.Path == root {
				identity = p.Name
				break
			}
		}
		if identity == "" {
			identity = root
		}
	}
	if out == "" {
		paths, err := daemon.DefaultPaths()
		if err != nil {
			return o.failErr(err)
		}
		out = relayreport.Dir(paths.Dir, identity)
	}
	files, err := a.writeProjectReport(ctx, identity, root, since, release, out, static, o.stderr)
	if err != nil {
		return o.failErr(err)
	}
	for _, path := range files {
		fmt.Fprintln(o.stdout, path)
	}
	return ExitOK
}

// writeProjectReport builds one project's relay report and writes it into out,
// and returns the paths written. static picks the page with no script or
// refresh. statsReport and dashboardPublish (S1589) share it.
func (a *App) writeProjectReport(ctx context.Context, identity, root, since, release, out string, static bool, warnings io.Writer) ([]string, error) {
	r, err := a.buildReport(ctx, identity, root, since, release, warnings)
	if err != nil {
		return nil, err
	}
	if static {
		return relayreport.WriteStatic(out, r)
	}
	return relayreport.Write(out, r, true)
}

// buildReport reads slicer's per-run statistics and every item and lays out
// the report rows. ork dashboard --project NAME --html writes them (statsReport);
// ork dashboard --project NAME serves them (statsServe).
func (a *App) buildReport(ctx context.Context, identity, root, since, release string, warnings io.Writer) (relayreport.Report, error) {
	client := slicercli.Client{Bin: a.Tools.Slicer}
	stats, err := client.RelayStatsPerRun(ctx, root, since)
	if err != nil {
		return relayreport.Report{}, err
	}
	items, err := client.ListAll(ctx, root)
	if err != nil {
		return relayreport.Report{}, err
	}
	now := time.Now()
	if a.Now != nil {
		now = a.Now()
	}
	paths, err := daemon.DefaultPaths()
	if err != nil {
		return relayreport.Report{}, err
	}
	store := runrec.Store{Dir: filepath.Join(paths.Dir, "runs")}
	stored, err := store.List()
	if err != nil && len(stored) == 0 {
		return relayreport.Report{}, err
	}
	if err != nil {
		fmt.Fprintf(warnings, "relay report run records: %v\n", err)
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
	log, err := client.StatusLog(ctx, root, now.AddDate(0, 0, -14))
	if err != nil {
		fmt.Fprintf(warnings, "relay report burndown: %v\n", err)
	} else {
		relayreport.AddBurndown(&r, items, relayreport.Target(r), log, now)
	}
	// So are the spec checks: a failed ledger read leaves them out.
	ledger, err := client.RelayRuns(ctx, root, false)
	if err != nil {
		fmt.Fprintf(warnings, "relay report spec checks: %v\n", err)
	} else {
		relayreport.AddSpecChurn(&r, ledger, relayreport.Titles(items), now)
	}
	return r, nil
}
