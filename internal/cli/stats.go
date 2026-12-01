// SPDX-License-Identifier: GPL-3.0-or-later

package cli

import (
	"context"
	"flag"
	"fmt"
	"os"
	"slices"
	"strings"

	"github.com/squalor-xyz/ork/internal/daemon"
	"github.com/squalor-xyz/ork/internal/registry"
	"github.com/squalor-xyz/ork/internal/slicercli"
)

// stats displays slicer's aggregates directly, without a daemon or local ledger.
func (a *App) stats(ctx context.Context, o *output, args []string) int {
	fs := flag.NewFlagSet("stats", flag.ContinueOnError)
	fs.BoolVar(&o.json, "json", o.json, "print JSON")
	since := fs.String("since", "", "pass the date through to slicer")
	friction := fs.Bool("friction", false, "show ork's relay friction instead of slicer's statistics")
	pos, err := parse(fs, args)
	if err != nil {
		return o.usage("stats: %v", err)
	}
	if len(pos) > 1 {
		return o.usage("stats takes at most one PROJECT, got %d arguments", len(pos))
	}
	var root string
	var project registry.Project
	if len(pos) == 1 {
		p, code, ok := a.registeredProject(o, pos[0])
		if !ok {
			return code
		}
		root, project = p.Path, p
	} else {
		getwd := a.Getwd
		if getwd == nil {
			getwd = os.Getwd
		}
		root, err = getwd()
		if err != nil {
			return o.failErr(err)
		}
	}
	if *friction {
		return a.statsFriction(ctx, o, project, root, *since)
	}
	stats, err := (slicercli.Client{Bin: a.Tools.Slicer}).RelayStats(ctx, root, *since)
	if err != nil {
		return o.failErr(err)
	}
	if o.json {
		return o.printJSON(stats)
	}
	printStats(o, stats)
	return ExitOK
}

// statsFriction is `ork stats --friction` (S727, *proposed*; adj 772-775): the
// daemon folds the friction events of the project's run records, and this
// prints the fold. It prints nothing of slicer's statistics. The project is
// the named one, else the registered project at the current directory.
func (a *App) statsFriction(ctx context.Context, o *output, project registry.Project, root, since string) int {
	if project.Name == "" {
		path, err := registry.DefaultPath()
		if err != nil {
			return o.fail(ExitFailure, "registry", err.Error())
		}
		file, err := registry.Load(path)
		if err != nil {
			return o.fail(ExitFailure, "registry", err.Error())
		}
		for _, p := range file.Projects {
			if p.Path == root {
				project = p
				break
			}
		}
		if project.Name == "" {
			return o.fail(ExitFailure, daemon.CodeNotFound, fmt.Sprintf("no registered project at %s; name one: ork stats PROJECT --friction", root))
		}
	}
	var res daemon.FrictionResult
	if code := a.call(ctx, o, daemon.MethodStatsFriction, daemon.FrictionParams{Project: project.Name, Since: since}, &res); code != ExitOK {
		return code
	}
	if o.json {
		return o.printJSON(res)
	}
	printFriction(o, res)
	return ExitOK
}

// frictionTable prints rows (the first is the header) with the columns in
// right set right-aligned and the others left-aligned, two spaces apart.
func frictionTable(o *output, rows [][]string, right ...int) {
	widths := make([]int, len(rows[0]))
	for _, row := range rows {
		for i, col := range row {
			widths[i] = max(widths[i], len(col))
		}
	}
	for _, row := range rows {
		var line strings.Builder
		for i, col := range row {
			if i > 0 {
				line.WriteString("  ")
			}
			if slices.Contains(right, i) {
				fmt.Fprintf(&line, "%*s", widths[i], col)
			} else if i < len(row)-1 {
				fmt.Fprintf(&line, "%-*s", widths[i], col)
			} else {
				line.WriteString(col)
			}
		}
		fmt.Fprintln(o.stdout, line.String())
	}
}

func printFriction(o *output, res daemon.FrictionResult) {
	if len(res.Events) == 0 {
		fmt.Fprintln(o.stdout, "no friction recorded")
		return
	}
	var seconds int
	for _, t := range res.Totals {
		seconds += t.Seconds
	}
	runs := map[string]bool{}
	for _, ev := range res.Events {
		runs[ev.Run] = true
	}
	fmt.Fprintf(o.stdout, "friction: %d %s in %d %s, %.1f minutes\n", len(res.Events), plural(len(res.Events), "event"), len(runs), plural(len(runs), "run"), float64(seconds)/60)
	rows := [][]string{{"kind", "events", "minutes"}}
	for _, t := range res.Totals {
		rows = append(rows, []string{t.Kind, fmt.Sprint(t.Count), fmt.Sprintf("%.1f", t.Minutes)})
	}
	frictionTable(o, rows, 1, 2)
	fmt.Fprintln(o.stdout, "\nper day")
	rows = [][]string{{"day", "kind", "events", "minutes"}}
	for _, d := range res.Days {
		rows = append(rows, []string{d.Day, d.Kind, fmt.Sprint(d.Count), fmt.Sprintf("%.1f", d.Minutes)})
	}
	frictionTable(o, rows, 2, 3)
	fmt.Fprintln(o.stdout, "\nper run")
	rows = [][]string{{"run", "item", "kind", "events", "minutes"}}
	for _, r := range res.Runs {
		rows = append(rows, []string{r.Run, r.Item, r.Kind, fmt.Sprint(r.Count), fmt.Sprintf("%.1f", r.Minutes)})
	}
	frictionTable(o, rows, 3, 4)
	if len(res.Drafts) == 0 {
		return
	}
	fmt.Fprintln(o.stdout, "\ndrafts")
	for i, d := range res.Drafts {
		fmt.Fprintf(o.stdout, "tool feedback: %d. ork | tool: %s | kind: %s | proposal: %s | evidence: %s\n", i+1, d.Tool, d.Kind, d.Proposal, d.Evidence)
		fmt.Fprintf(o.stdout, "key: %s\n", d.Key)
		fmt.Fprintf(o.stdout, "state: %s\n", d.State)
		if d.Where != "" {
			fmt.Fprintf(o.stdout, "where: %s\n", d.Where)
		}
	}
}

// statsSeconds uses slicer's text units, including truncation below hours.
func statsSeconds(seconds *int) string {
	if seconds == nil {
		return "-"
	}
	s := *seconds
	if s >= 3600 {
		return fmt.Sprintf("%dh%02dm", s/3600, s%3600/60)
	}
	if s >= 60 {
		return fmt.Sprintf("%dm%02ds", s/60, s%60)
	}
	return fmt.Sprintf("%ds", s)
}

func printStats(o *output, s *slicercli.RelayStats) {
	fmt.Fprintf(o.stdout, "relay runs: %d (%d pass, %d fail, %d stopped, %d unended); %d measured\n", s.Runs.Total, s.Runs.Pass, s.Runs.Fail, s.Runs.Stopped, s.Runs.Unended, s.Measured)
	fmt.Fprintf(o.stdout, "wall time: median %s, longest %s\n", statsSeconds(s.WallSeconds.Median), statsSeconds(s.WallSeconds.Max))
	fmt.Fprintf(o.stdout, "fix rounds: %d (%d runs with any, %d with two or more)\n", s.FixRounds.Total, s.FixRounds.RunsWithAny, s.FixRounds.RunsWithTwoOrMore)
	fmt.Fprintf(o.stdout, "gates: %d rounds, %d FAIL; %d had a recorded verdict, %d counted by proxy\n", s.Gates.Rounds, s.Gates.Fails, s.Gates.WithVerdict, s.Gates.ByProxy)
	fmt.Fprintf(o.stdout, "owner wait: %d runs with a recorded wait, %s in all, median %s, longest %s\n", s.OwnerWait.RunsWithWait, statsSeconds(&s.OwnerWait.TotalSeconds), statsSeconds(s.OwnerWait.MedianSeconds), statsSeconds(s.OwnerWait.MaxSeconds))
	if len(s.Roles) == 0 {
		return
	}
	// Keep slicer's standard role order; append any new names deterministically.
	order := []string{"implementer", "reviewer", "gate", "architect", "orchestrator", "ui", "ui-pass"}
	var extra []string
	for name := range s.Roles {
		if !slices.Contains(order, name) {
			extra = append(extra, name)
		}
	}
	slices.Sort(extra)
	order = append(order, extra...)
	rows := [][]string{{"role", "steps", "total", "median"}}
	for _, name := range order {
		if role, ok := s.Roles[name]; ok {
			rows = append(rows, []string{name, fmt.Sprint(role.Steps), statsSeconds(&role.TotalSeconds), statsSeconds(role.MedianSeconds)})
		}
	}
	widths := make([]int, 4)
	for _, row := range rows {
		for i, col := range row {
			widths[i] = max(widths[i], len(col))
		}
	}
	for _, row := range rows {
		fmt.Fprintf(o.stdout, "%-*s  %*s  %*s  %*s\n", widths[0], row[0], widths[1], row[1], widths[2], row[2], widths[3], row[3])
	}
}
