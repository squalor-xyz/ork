// SPDX-License-Identifier: GPL-3.0-or-later

package daemon

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"slices"
	"strings"
	"time"

	"github.com/squalor-xyz/ork/internal/engine"
	"github.com/squalor-xyz/ork/internal/registry"
	"github.com/squalor-xyz/ork/internal/runrec"
	"github.com/squalor-xyz/ork/internal/slicercli"
)

// liveRecord returns a stored run's snapshot, replaced by the managed run's
// live snapshot when one is running. Callers must hold d.runs.mu.
func (d *Daemon) liveRecord(r *runrec.Run) runrec.Record {
	if m := d.runs.runs[r.Snapshot().ID]; m != nil && m.engine != nil {
		return m.engine.Snapshot()
	}
	return r.Snapshot()
}

// trialRunsLeft acquires d.runs.mu, then counts.
func (d *Daemon) trialRunsLeft(project string, trial *registry.LocalTrial) (int, error) {
	d.runs.mu.Lock()
	defer d.runs.mu.Unlock()
	return d.trialRunsLeftLocked(project, trial)
}

func hasImplementerRound(rec runrec.Record) bool {
	return slices.ContainsFunc(rec.Roles, func(r runrec.RoleRecord) bool {
		return string(r.Role) == engine.RoleImplementer
	})
}

// trialRunsLeft counts a trial's remaining runs from marked records of the
// project created at or after SetAt. A record with an implementer round has
// used one count; an unfinished record without one holds a count; a final
// record without one counts for nothing.
func (d *Daemon) trialRunsLeftLocked(project string, trial *registry.LocalTrial) (int, error) {
	if trial == nil {
		return 0, nil
	}
	stored, err := d.runs.deps.Store.List()
	if err != nil {
		return 0, err
	}
	used, held := 0, 0
	for _, r := range stored {
		rec := d.liveRecord(r)
		if rec.Project != project || rec.LocalTrial != trial.Size || rec.CreatedAt.Before(trial.SetAt) {
			continue
		}
		switch {
		case hasImplementerRound(rec):
			used++
		case !runrec.IsFinal(rec.State):
			held++
		}
	}
	left := trial.Runs - used - held
	if left < 0 {
		left = 0
	}
	return left, nil
}

func trialRowFits(row slicercli.Row, effort int) bool {
	if !isLocalRow(row) {
		return false
	}
	vendor := matrixAdapters[strings.ToLower(row.Agent)]
	if vendor == "" {
		return false
	}
	var when map[string]json.RawMessage
	if len(row.When) > 0 {
		if err := json.Unmarshal(row.When, &when); err != nil {
			return false
		}
	}
	for _, key := range []string{"sliver", "split"} {
		if raw, ok := when[key]; ok {
			var b bool
			if err := json.Unmarshal(raw, &b); err == nil && b {
				return false
			}
		}
	}
	if raw, ok := when["well_specified"]; ok {
		var b bool
		if err := json.Unmarshal(raw, &b); err == nil && !b {
			return false
		}
	}
	if raw, ok := when["effort"]; ok {
		var efforts []int
		if err := json.Unmarshal(raw, &efforts); err == nil && len(efforts) > 0 && !slices.Contains(efforts, effort) {
			return false
		}
	}
	return true
}

// trialRows returns the matrix's whole-slice local implementer rows for the
// slice's effort, in matrix order. The row's size condition is ignored: the
// trial itself names the size.
func trialRows(matrix *slicercli.Matrix, effort int) []chainEntry {
	if matrix == nil {
		return nil
	}
	var out []chainEntry
	for _, row := range matrix.Rows {
		if row.Role != engine.RoleImplementer || !trialRowFits(row, effort) {
			continue
		}
		entry := runrec.LineupEntry{Vendor: matrixAdapters[strings.ToLower(row.Agent)], Model: row.Model, Effort: row.Reasoning}
		out = appendChain(out, chainEntry{entry, true})
	}
	return out
}

// planLocalTrial reports whether the trial applies to this plan, the whole-slice
// local rows to put first, and the runs left including this run.
func (d *Daemon) planLocalTrial(ctx context.Context, p RunParams, proj registry.Project, matrix *slicercli.Matrix, sliver bool) ([]chainEntry, int, bool) {
	trial := proj.LocalTrial
	if trial == nil || !p.WellSpecified || p.Split || p.chained || sliver {
		return nil, 0, false
	}
	if _, overridden := p.Lineup[engine.RoleImplementer]; overridden {
		return nil, 0, false
	}
	detail, err := d.runs.deps.Slicer.Show(ctx, proj.Path, p.Item)
	if err != nil {
		return nil, 0, false
	}
	size := detail.Fields.Size
	if size == "" && detail.Slice != nil {
		size = detail.Slice.Size
	}
	if size != trial.Size || (detail.Fields.Effort != 1 && detail.Fields.Effort != 2) || len(detail.Paths) == 0 {
		return nil, 0, false
	}
	children, err := d.runs.deps.Slicer.ListChildren(ctx, proj.Path, p.Item)
	if err != nil || len(children) > 0 {
		return nil, 0, false
	}
	rows := trialRows(matrix, detail.Fields.Effort)
	if len(rows) == 0 {
		return nil, 0, false
	}
	left, err := d.trialRunsLeft(proj.Name, trial)
	if err != nil || left <= 0 {
		return nil, 0, false
	}
	return rows, left, true
}

func trialFixRounds(rec runrec.Record) int {
	return max(0, rec.Round-1-rec.LandFixes-len(rec.Fixes))
}

func trialFirstImplementer(rec runrec.Record) (vendor, model string) {
	for _, r := range rec.Roles {
		if string(r.Role) == engine.RoleImplementer {
			return r.Vendor, r.Model
		}
	}
	return "", ""
}

func trialEscalatedTo(rec runrec.Record) string {
	var failVendor, failModel string
	seenFail := false
	for _, r := range rec.Roles {
		if string(r.Role) != engine.RoleImplementer {
			continue
		}
		if seenFail && (r.Vendor != failVendor || r.Model != failModel) {
			return r.Model
		}
		if r.GateFail {
			seenFail = true
			failVendor, failModel = r.Vendor, r.Model
		}
	}
	return ""
}

func trialMinutesTokens(rec runrec.Record) (float64, int64) {
	var minutes float64
	var tokens int64
	for _, r := range rec.Roles {
		if string(r.Role) != engine.RoleImplementer {
			continue
		}
		minutes += float64(usageSeconds(r)) / 60
		tokens += int64(r.Tokens)
	}
	return minutes, tokens
}

func trialContextRestarts(rec runrec.Record) (int64, int) {
	var ctx int64
	restarts := 0
	for _, r := range rec.Roles {
		if string(r.Role) != engine.RoleImplementer || !engine.IsLocalVendor(r.Vendor) {
			continue
		}
		ctx = max(ctx, int64(r.PromptTokens), int64(r.ContextTokens))
		for _, restart := range r.Restarts {
			ctx = max(ctx, int64(restart.Tokens))
			restarts++
		}
	}
	return ctx, restarts
}

func trialFixFindings(dir string, rec runrec.Record) int {
	total := 0
	for _, r := range rec.Roles {
		fix, _, _ := countUsageFindings(r.Role, findingReportText(dir, r))
		total += fix
	}
	return total
}

func trialLanded(rec runrec.Record) string {
	switch rec.State {
	case runrec.StateCommitted:
		return "yes"
	case runrec.StateStopped:
		return "no"
	default:
		return "open"
	}
}

// statsTrial builds the trial report from run records, with slice sizes
// from slicer (S2211, adj 1459).
func (d *Daemon) statsTrial(ctx context.Context, params TrialParams) (TrialResult, error) {
	var since time.Time
	if params.Since != "" {
		var err error
		since, err = time.Parse("2006-01-02", params.Since)
		if err != nil {
			return TrialResult{}, badParams(fmt.Errorf("since %q is not a YYYY-MM-DD date", params.Since))
		}
	}
	proj, err := d.registered(params.Project)
	if err != nil {
		return TrialResult{}, err
	}
	res := TrialResult{Project: proj.Name, Since: params.Since, Attempts: []TrialRun{}, Groups: []TrialGroup{}}
	if proj.LocalTrial != nil {
		res.Size = proj.LocalTrial.Size
		res.Runs = proj.LocalTrial.Runs
		res.Left, err = d.trialRunsLeft(proj.Name, proj.LocalTrial)
		if err != nil {
			return TrialResult{}, err
		}
		res.Active = true
	}
	stored, err := d.runs.deps.Store.List()
	if err != nil {
		return TrialResult{}, err
	}
	all, err := d.runs.deps.Slicer.ListAll(ctx, proj.Path)
	if err != nil {
		return TrialResult{}, err
	}
	allSizes := map[string]string{}
	for _, item := range all {
		if item.Fields.Size != "" {
			allSizes[item.ID] = item.Fields.Size
		}
	}
	type snapEntry struct {
		rec runrec.Record
		dir string
	}
	d.runs.mu.Lock()
	snaps := make([]snapEntry, 0, len(stored))
	for _, r := range stored {
		snaps = append(snaps, snapEntry{rec: d.liveRecord(r), dir: r.Dir()})
	}
	d.runs.mu.Unlock()
	type groupAcc struct {
		tries, landed, first, escalated, ctxCount        int
		fixRounds, fixFindings, minutes, tokens, context float64
	}
	groups := map[string]*groupAcc{}
	getGroup := func(kind, size string) *groupAcc {
		key := kind + "\x00" + size
		if groups[key] == nil {
			groups[key] = &groupAcc{}
		}
		return groups[key]
	}
	sizes := map[string]bool{}
	if res.Size != "" {
		sizes[res.Size] = true
	}
	// First pass: collect trial sizes from marked runs, so haiku runs older
	// than the first trial run are included regardless of order.
	for _, s := range snaps {
		if s.rec.Project == proj.Name && s.rec.LocalTrial != "" && hasImplementerRound(s.rec) {
			sizes[s.rec.LocalTrial] = true
		}
	}
	for _, s := range snaps {
		rec := s.rec
		if rec.Project != proj.Name || (!since.IsZero() && rec.CreatedAt.Before(since)) {
			continue
		}
		if rec.LocalTrial != "" && hasImplementerRound(rec) {
			sizes[rec.LocalTrial] = true
			vendor, model := trialFirstImplementer(rec)
			minutes, tokens := trialMinutesTokens(rec)
			ctxTokens, restarts := trialContextRestarts(rec)
			fixRounds := trialFixRounds(rec)
			run := TrialRun{
				Run: rec.ID, Item: rec.Item, Size: rec.LocalTrial, State: rec.State,
				Vendor: vendor, Model: model, Landed: trialLanded(rec),
				FirstPass: trialLanded(rec) == "yes" && fixRounds == 0,
				FixRounds: fixRounds, FixFindings: trialFixFindings(s.dir, rec),
				EscalatedTo: trialEscalatedTo(rec), Minutes: minutes, Tokens: tokens,
				Context: ctxTokens, Restarts: restarts,
			}
			res.Attempts = append(res.Attempts, run)
			if runrec.IsFinal(rec.State) {
				g := getGroup("trial", rec.LocalTrial)
				g.tries++
				if run.Landed == "yes" {
					g.landed++
				}
				if run.FirstPass {
					g.first++
				}
				g.fixRounds += float64(fixRounds)
				g.fixFindings += float64(run.FixFindings)
				if run.EscalatedTo != "" {
					g.escalated++
				}
				g.minutes += minutes
				g.tokens += float64(tokens)
				if ctxTokens > 0 {
					g.context += float64(ctxTokens)
					g.ctxCount++
				}
			}
			continue
		}
		if !runrec.IsFinal(rec.State) || rec.LocalTrial != "" {
			continue
		}
		vendor, model := trialFirstImplementer(rec)
		if vendor != "claude" || !strings.Contains(strings.ToLower(model), "haiku") {
			continue
		}
		size := allSizes[rec.Item]
		if size == "" || !sizes[size] {
			continue
		}
		g := getGroup("haiku", size)
		minutes, tokens := trialMinutesTokens(rec)
		fixRounds := trialFixRounds(rec)
		g.tries++
		if rec.State == runrec.StateCommitted {
			g.landed++
		}
		if rec.State == runrec.StateCommitted && fixRounds == 0 {
			g.first++
		}
		g.fixRounds += float64(fixRounds)
		g.fixFindings += float64(trialFixFindings(s.dir, rec))
		g.minutes += minutes
		g.tokens += float64(tokens)
	}
	order := []string{"S", "M", "L"}
	sortedSizes := make([]string, 0, len(sizes))
	for size := range sizes {
		sortedSizes = append(sortedSizes, size)
	}
	slices.SortFunc(sortedSizes, func(a, b string) int {
		return slices.Index(order, a) - slices.Index(order, b)
	})
	for _, size := range sortedSizes {
		for _, kind := range []string{"trial", "haiku"} {
			g := groups[kind+"\x00"+size]
			if g == nil || g.tries == 0 {
				continue
			}
			group := TrialGroup{Kind: kind, Size: size, Tries: g.tries, Landed: g.landed, First: g.first, Escalated: g.escalated}
			group.FixRounds = math.Round(g.fixRounds/float64(g.tries)*10) / 10
			group.FixFindings = math.Round(g.fixFindings/float64(g.tries)*10) / 10
			group.Minutes = math.Round(g.minutes/float64(g.tries)*10) / 10
			group.Tokens = math.Round(g.tokens/float64(g.tries)*10) / 10
			if g.ctxCount > 0 {
				v := math.Round(g.context/float64(g.ctxCount)*10) / 10
				group.Context = &v
			}
			res.Groups = append(res.Groups, group)
		}
	}
	return res, nil
}
