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
	usage := fs.Bool("usage", false, "show tokens, cost, exits and findings from run records")
	exitReasons := fs.Bool("exit-reasons", false, "show exit reasons with --usage")
	score := fs.Bool("score", false, "show the 0-100 implementer score per model and slice size")
	trial := fs.Bool("trial", false, "show the counted local size trial runs beside haiku figures")
	// ork stats --report and --serve were removed (S1103, adj 927); ork
	// dashboard --project NAME writes and serves the relay report page. For
	// one release their flags still parse, out of the usage text, only to
	// name the replacement (adj 930); a later release drops them.
	report := fs.Bool("report", false, "removed; see ork dashboard")
	html := fs.Bool("html", false, "removed; see ork dashboard")
	out := fs.String("out", "", "removed; see ork dashboard")
	release := fs.String("release", "", "removed; see ork dashboard")
	serve := fs.Bool("serve", false, "removed; see ork dashboard")
	addr := fs.String("addr", "", "removed; see ork dashboard")
	pos, err := parse(fs, args)
	if err != nil {
		return o.usage("stats: %v", err)
	}
	if *serve || *addr != "" {
		return o.usage("stats: --serve was removed; run ork dashboard --project NAME [--addr HOST:PORT] (ork dashboard serves all projects)")
	}
	if *report || *html || *out != "" || *release != "" {
		return o.usage("stats: --report was removed; run ork dashboard --project NAME --html [--out DIR] [--release KEY] (it writes relay-report.json and the page)")
	}
	if len(pos) > 1 {
		return o.usage("stats takes at most one PROJECT, got %d arguments", len(pos))
	}
	reads := 0
	for _, set := range []bool{*friction, *usage, *score, *trial} {
		if set {
			reads++
		}
	}
	if reads > 1 {
		return o.usage("stats: --friction, --usage, --score and --trial are separate reads")
	}
	if *exitReasons && !*usage {
		return o.usage("stats: --exit-reasons requires --usage")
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
	if *usage {
		return a.statsUsage(ctx, o, project, root, *since, *exitReasons)
	}
	if *score {
		return a.statsScore(ctx, o, project, root, *since)
	}
	if *trial {
		return a.statsTrial(ctx, o, project, root, *since)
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

// statsUsage is `ork stats --usage` (S386, *proposed*). The daemon folds the
// project's run records. This prints that fold and, of slicer's statistics,
// only the spec check's runs and time (S1587). The project is the named one,
// else the registered project at the current directory.
func (a *App) statsUsage(ctx context.Context, o *output, project registry.Project, root, since string, exitReasons bool) int {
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
			return o.fail(ExitFailure, daemon.CodeNotFound, fmt.Sprintf("no registered project at %s; name one: ork stats PROJECT --usage", root))
		}
	}
	var res daemon.UsageResult
	if code := a.call(ctx, o, daemon.MethodStatsUsage, daemon.UsageParams{Project: project.Name, Since: since, ExitReasons: exitReasons}, &res); code != ExitOK {
		return code
	}
	if o.json {
		return o.printJSON(res)
	}
	printUsage(o, res)
	return ExitOK
}

// statsScore prints the finished implementer scorecards (S858; adj 846, 858).
func (a *App) statsScore(ctx context.Context, o *output, project registry.Project, root, since string) int {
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
			return o.fail(ExitFailure, daemon.CodeNotFound, fmt.Sprintf("no registered project at %s; name one: ork stats PROJECT --score", root))
		}
	}
	var res daemon.ScoreResult
	if code := a.call(ctx, o, daemon.MethodStatsScore, daemon.ScoreParams{Project: project.Name, Since: since}, &res); code != ExitOK {
		return code
	}
	if o.json {
		return o.printJSON(res)
	}
	printScore(o, res)
	return ExitOK
}

// statsTrial prints the counted local size trial (S2211; adj 1459): the marked
// runs beside the trial and haiku summaries. The project is resolved as
// statsScore resolves it.
func (a *App) statsTrial(ctx context.Context, o *output, project registry.Project, root, since string) int {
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
			return o.fail(ExitFailure, daemon.CodeNotFound, fmt.Sprintf("no registered project at %s; name one: ork stats PROJECT --trial", root))
		}
	}
	var res daemon.TrialResult
	if code := a.call(ctx, o, daemon.MethodStatsTrial, daemon.TrialParams{Project: project.Name, Since: since}, &res); code != ExitOK {
		return code
	}
	if o.json {
		return o.printJSON(res)
	}
	printTrial(o, res)
	return ExitOK
}

func trialYesNo(v bool) string {
	if v {
		return "yes"
	}
	return "no"
}

func printTrial(o *output, res daemon.TrialResult) {
	if res.Size != "" {
		fmt.Fprintf(o.stdout, "local trial: size %s, %d runs, %d left\n", res.Size, res.Runs, res.Left)
	} else {
		fmt.Fprintln(o.stdout, "local trial: off")
	}
	if len(res.Attempts) == 0 {
		fmt.Fprintln(o.stdout, "no trial runs recorded")
		return
	}
	fmt.Fprintln(o.stdout)
	rows := [][]string{{"item", "size", "vendor", "model", "landed", "first", "rounds", "finds", "esc"}}
	for _, r := range res.Attempts {
		esc := r.EscalatedTo
		if esc == "" {
			esc = "-"
		}
		first := "-"
		if r.Landed != "open" {
			first = trialYesNo(r.FirstPass)
		}
		rows = append(rows, []string{r.Item, r.Size, r.Vendor, r.Model, r.Landed, first, fmt.Sprint(r.FixRounds), fmt.Sprint(r.FixFindings), esc})
	}
	frictionTable(o, fitUsage(rows, 3, 2, 8), 6, 7)
	fmt.Fprintln(o.stdout)
	rows = [][]string{{"item", "minutes", "tokens", "context", "restarts"}}
	for _, r := range res.Attempts {
		ctx := "-"
		if r.Context != 0 {
			ctx = fmt.Sprint(r.Context)
		}
		rows = append(rows, []string{r.Item, fmt.Sprintf("%.1f", r.Minutes), fmt.Sprint(r.Tokens), ctx, fmt.Sprint(r.Restarts)})
	}
	frictionTable(o, rows, 1, 2, 3, 4)
	if len(res.Groups) == 0 {
		return
	}
	fmt.Fprintln(o.stdout)
	rows = [][]string{{"kind", "size", "tries", "landed", "first", "rounds", "finds", "esc"}}
	for _, g := range res.Groups {
		rows = append(rows, []string{g.Kind, g.Size, fmt.Sprint(g.Tries), fmt.Sprint(g.Landed), fmt.Sprint(g.First), fmt.Sprintf("%.1f", g.FixRounds), fmt.Sprintf("%.1f", g.FixFindings), fmt.Sprint(g.Escalated)})
	}
	frictionTable(o, rows, 2, 3, 4, 5, 6, 7)
	fmt.Fprintln(o.stdout)
	rows = [][]string{{"kind", "size", "minutes", "tokens", "context"}}
	for _, g := range res.Groups {
		ctx := "-"
		if g.Context != nil {
			ctx = fmt.Sprintf("%.0f", *g.Context)
		}
		rows = append(rows, []string{g.Kind, g.Size, fmt.Sprintf("%.1f", g.Minutes), fmt.Sprintf("%.0f", g.Tokens), ctx})
	}
	frictionTable(o, rows, 2, 3, 4)
}

func usageCostText(v *float64) string {
	if v == nil {
		return "-"
	}
	return fmt.Sprintf("$%.2f", *v)
}

// fitUsage clips long text columns to fit 80 columns, marking omitted prefixes
// with ~ and keeping suffixes that distinguish related model names.
func fitUsage(rows [][]string, shrink ...int) [][]string {
	out := make([][]string, len(rows))
	for i, row := range rows {
		out[i] = append([]string(nil), row...)
	}
	for usageLineWidth(out) > 80 {
		col, widest := -1, 1
		for _, c := range shrink {
			if w := usageColWidth(out, c); w > widest {
				col, widest = c, w
			}
		}
		if col < 0 {
			break
		}
		limit := widest - 1
		for i := range out {
			if len(out[i][col]) > limit {
				out[i][col] = "~" + out[i][col][len(out[i][col])-limit+1:]
			}
		}
	}
	return out
}

func usageColWidth(rows [][]string, col int) int {
	n := 0
	for _, row := range rows {
		if col < len(row) {
			n = max(n, len(row[col]))
		}
	}
	return n
}

func usageLineWidth(rows [][]string) int {
	if len(rows) == 0 {
		return 0
	}
	widths := make([]int, len(rows[0]))
	for _, row := range rows {
		for i, col := range row {
			if i < len(widths) {
				widths[i] = max(widths[i], len(col))
			}
		}
	}
	n := 0
	for i, w := range widths {
		if i > 0 {
			n += 2
		}
		n += w
	}
	return n
}

func printUsage(o *output, res daemon.UsageResult) {
	if res.Runs == 0 {
		fmt.Fprintln(o.stdout, "no usage recorded")
		// With --since the ledger is read even with no run record (S1587).
		if len(res.Outside) > 0 || res.OutsideError != "" {
			fmt.Fprintln(o.stdout)
			printUsageOutside(o, res)
		}
		return
	}
	fmt.Fprintf(o.stdout, "usage: %d %s\n", res.Runs, plural(res.Runs, "run"))
	if len(res.Rows) > 0 {
		rows := [][]string{{"role", "vendor", "model", "steps", "tokens", "cost", "time"}}
		for _, r := range res.Rows {
			sec := r.Seconds
			rows = append(rows, []string{r.Role, r.Vendor, r.Model, fmt.Sprint(r.Steps), fmt.Sprint(r.Tokens), usageCostText(r.CostUSD), statsSeconds(&sec)})
		}
		frictionTable(o, fitUsage(rows, 2, 1, 0), 3, 4, 5, 6)
	}
	if len(res.LocalModels) > 0 {
		fmt.Fprintln(o.stdout)
		fmt.Fprintln(o.stdout, "local models")
		rows := [][]string{{"role", "vendor", "model", "served", "rounds"}}
		for _, m := range res.LocalModels {
			served := m.Served
			if served == "" {
				served = "-"
			}
			rows = append(rows, []string{m.Role, m.Vendor, m.Model, served, fmt.Sprint(m.Rounds)})
		}
		frictionTable(o, fitUsage(rows, 3, 2, 1, 0), 4)
	}
	fmt.Fprintln(o.stdout)
	if len(res.Exits) == 0 {
		fmt.Fprintln(o.stdout, "exits: none")
	} else {
		fmt.Fprintln(o.stdout, "exits")
		rows := [][]string{{"role", "vendor", "class", "count"}}
		for _, e := range res.Exits {
			rows = append(rows, []string{e.Role, e.Vendor, e.Class, fmt.Sprint(e.Count)})
		}
		frictionTable(o, fitUsage(rows, 2, 1, 0), 3)
	}
	if res.ExitReasons != nil {
		fmt.Fprintln(o.stdout)
		if len(*res.ExitReasons) == 0 {
			fmt.Fprintln(o.stdout, "exit reasons: none")
		} else {
			fmt.Fprintln(o.stdout, "exit reasons")
			rows := [][]string{{"role", "vendor", "class", "count", "reason"}}
			for _, e := range *res.ExitReasons {
				rows = append(rows, []string{e.Role, e.Vendor, e.Class, fmt.Sprint(e.Count), e.Reason})
			}
			frictionTable(o, rows, 3)
		}
	}
	fmt.Fprintln(o.stdout)
	fmt.Fprintln(o.stdout, "rounds per run")
	rows := [][]string{{"rounds", "runs"}}
	for _, r := range res.Rounds {
		rows = append(rows, []string{fmt.Sprint(r.Rounds), fmt.Sprint(r.Runs)})
	}
	frictionTable(o, rows, 0, 1)
	fmt.Fprintln(o.stdout)
	fmt.Fprintf(o.stdout, "fix rounds with no fix finding: %d\n", res.EmptyFixRounds)
	if res.Haiku != nil {
		fmt.Fprintln(o.stdout)
		fmt.Fprintf(o.stdout, "haiku requests over 100,000 prompt tokens: %d of %d\n", res.Haiku.LongRequests, res.Haiku.Requests)
	}
	fmt.Fprintln(o.stdout)
	if len(res.Findings) == 0 {
		fmt.Fprintln(o.stdout, "findings: none")
	} else {
		fmt.Fprintln(o.stdout, "findings")
		rows = [][]string{{"role", "fix", "owner", "later"}}
		for _, f := range res.Findings {
			rows = append(rows, []string{f.Role, fmt.Sprint(f.Fix), fmt.Sprint(f.Owner), fmt.Sprint(f.Later)})
		}
		frictionTable(o, fitUsage(rows, 0), 1, 2, 3)
	}
	fmt.Fprintln(o.stdout)
	printUsageChains(o, res.Chains)
	fmt.Fprintln(o.stdout)
	printUsageOutside(o, res)
}

// printUsageChains prints the sliver chain counts and what the mid slivers'
// review and gate steps cost (S1587).
func printUsageChains(o *output, c daemon.UsageChains) {
	if c.Chains == 0 {
		fmt.Fprintln(o.stdout, "sliver chains: none")
		return
	}
	fmt.Fprintf(o.stdout, "sliver chains: %d %s, %d %s, %d mid %s\n", c.Chains, plural(c.Chains, "chain"), c.Slivers, plural(c.Slivers, "sliver"), c.MidSlivers, plural(c.MidSlivers, "sliver"))
	if c.MidSteps == 0 {
		return
	}
	cost := usageCostText(c.MidCostUSD)
	if c.MidCostUSD != nil && !c.MidCostKnown {
		cost = "~" + cost
	}
	fmt.Fprintf(o.stdout, "mid-sliver review and gate: %d %s, %d %s, %s\n", c.MidSteps, plural(c.MidSteps, "step"), c.MidTokens, plural(c.MidTokens, "token"), cost)
}

// printUsageOutside prints the model calls made outside a run, as slicer's
// ledger records them; it holds no tokens for them (S1587).
func printUsageOutside(o *output, res daemon.UsageResult) {
	switch {
	case res.OutsideError != "":
		for _, line := range wrapLines("outside runs: not read: "+plainLine(res.OutsideError), 80, "  ") {
			fmt.Fprintln(o.stdout, line)
		}
	case len(res.Outside) == 0:
		fmt.Fprintln(o.stdout, "outside runs: none")
	default:
		fmt.Fprintf(o.stdout, "outside runs (slicer ledger since %s)\n", res.OutsideSince)
		rows := [][]string{{"role", "runs", "time", "tokens"}}
		for _, r := range res.Outside {
			sec := r.Seconds
			rows = append(rows, []string{r.Role, fmt.Sprint(r.Runs), statsSeconds(&sec), "-"})
		}
		frictionTable(o, fitUsage(rows, 0), 1, 2, 3)
	}
}

func printScore(o *output, res daemon.ScoreResult) {
	if len(res.Attempts) == 0 {
		fmt.Fprintln(o.stdout, "no implementer attempts recorded")
		return
	}
	fmt.Fprintf(o.stdout, "implementer score: %d %s\n", len(res.Attempts), plural(len(res.Attempts), "attempt"))
	fmt.Fprintln(o.stdout, "weights: landed 30, first pass 25, fix rounds 15, fix findings 10,")
	fmt.Fprintln(o.stdout, "landing fixes 5, error or lost exits 5, shape retries 5, time and cost 5")
	fmt.Fprintln(o.stdout)
	rows := [][]string{{"vendor", "model", "size", "tries", "landed", "first", "rounds", "finds", "score"}}
	for _, g := range res.Groups {
		rows = append(rows, []string{g.Vendor, g.Model, g.Size, fmt.Sprint(g.Attempts), fmt.Sprint(g.Landed), fmt.Sprint(g.FirstPass), fmt.Sprintf("%.1f", g.FixRounds), fmt.Sprintf("%.1f", g.FixFindings), fmt.Sprint(g.Score)})
	}
	frictionTable(o, fitUsage(rows, 1, 0), 3, 4, 5, 6, 7, 8)
	fmt.Fprintln(o.stdout)
	rows = [][]string{{"vendor", "model", "size", "landfix", "errors", "shape", "minutes", "cost"}}
	for _, g := range res.Groups {
		rows = append(rows, []string{g.Vendor, g.Model, g.Size, fmt.Sprint(g.LandFixes), fmt.Sprint(g.ErrorExits), fmt.Sprint(g.ShapeRetries), fmt.Sprintf("%.1f", g.Minutes), usageCostText(g.CostUSD)})
	}
	frictionTable(o, fitUsage(rows, 1, 0), 3, 4, 5, 6, 7)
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
