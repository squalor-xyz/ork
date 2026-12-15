// SPDX-License-Identifier: GPL-3.0-or-later

package daemon

import (
	"context"
	"fmt"
	"math"
	"slices"
	"strings"
	"time"

	"github.com/squalor-xyz/ork/internal/engine"
	"github.com/squalor-xyz/ork/internal/runrec"
)

// Fixed weights (adj 858) and normalisation caps (adj 879).
const (
	scoreLanded        = 30
	scoreFirstPass     = 25
	scoreFixRounds     = 15
	scoreFixFindings   = 10
	scoreLandFixes     = 5
	scoreExits         = 5
	scoreShape         = 5
	scoreTimeCost      = 5
	scoreFixRoundCap   = 3
	scoreFixFindingCap = 5
)

// statsScore folds finished implementer attempts from retained records (S858,
// adj 846, 858, 879). It carries no report or record text.
func (d *Daemon) statsScore(ctx context.Context, p ScoreParams) (ScoreResult, error) {
	var since time.Time
	if p.Since != "" {
		t, err := time.Parse("2006-01-02", p.Since)
		if err != nil {
			return ScoreResult{}, badParams(fmt.Errorf("since %q is not a YYYY-MM-DD date", p.Since))
		}
		since = t
	}
	project, err := d.registered(p.Project)
	if err != nil {
		return ScoreResult{}, err
	}
	items, err := d.runs.deps.Slicer.ListAll(ctx, project.Path)
	if err != nil {
		return ScoreResult{}, err
	}
	sizes := map[string]string{}
	for _, item := range items {
		sizes[item.ID] = item.Fields.Size
	}
	stored, err := d.runs.deps.Store.List()
	if err != nil {
		return ScoreResult{}, err
	}
	type datedAttempt struct {
		ScoreAttempt
		created time.Time
	}
	attempts := []datedAttempt{}
	for _, r := range stored {
		rec := r.Snapshot()
		if rec.Project != project.Name || rec.CreatedAt.Before(since) || (rec.State != runrec.StateCommitted && rec.State != runrec.StateStopped) {
			continue
		}
		a := ScoreAttempt{Run: rec.ID, Item: rec.Item, Size: sizes[rec.Item], Landed: rec.State == runrec.StateCommitted, LandFixes: rec.LandFixes, FixRounds: max(0, rec.Round-1-rec.LandFixes-len(rec.Fixes))}
		if a.Size == "" {
			a.Size = "-"
		}
		a.FirstPass = a.Landed && a.FixRounds == 0
		found, known := false, false
		cost := 0.0
		seconds := 0
		for _, role := range rec.Roles {
			fix, _, _ := countUsageFindings(role.Role, findingReportText(r.Dir(), role))
			a.FixFindings += fix
			if role.Role != string(engine.RoleImplementer) {
				continue
			}
			if !found {
				a.Vendor, a.Model = role.Vendor, role.Model
				found = true
			}
			if role.Exit == string(engine.ExitError) || role.Exit == "lost" {
				a.ErrorExits++
			}
			if role.ShapeRetry != nil {
				a.ShapeRetries++
			}
			seconds += usageSeconds(role)
			stepCost, stepKnown := roleCost(role)
			cost += stepCost
			known = known || stepKnown
		}
		if !found {
			continue
		}
		a.CostUSD = usageCostValue(known, cost)
		a.Minutes = float64(seconds) / 60
		attempts = append(attempts, datedAttempt{a, rec.CreatedAt})
	}
	slices.SortFunc(attempts, func(a, b datedAttempt) int {
		if c := a.created.Compare(b.created); c != 0 {
			return c
		}
		return strings.Compare(a.Run, b.Run)
	})
	type measures struct{ minutes, costs []float64 }
	bySize := map[string]*measures{}
	for _, a := range attempts {
		m := bySize[a.Size]
		if m == nil {
			m = &measures{}
			bySize[a.Size] = m
		}
		m.minutes = append(m.minutes, a.Minutes)
		// A local attempt's $0 stays out of the median (owner decision, S1894).
		if a.CostUSD != nil && !localVendor(a.Vendor) {
			m.costs = append(m.costs, *a.CostUSD)
		}
	}
	type medians struct{ minutes, cost float64 }
	med := map[string]medians{}
	for size, m := range bySize {
		med[size] = medians{scoreMedian(m.minutes), scoreMedian(m.costs)}
	}
	res := ScoreResult{Project: project.Name, Since: p.Since, Attempts: []ScoreAttempt{}, Groups: []ScoreGroup{}}
	type key struct{ vendor, model, size string }
	type accumulator struct {
		group ScoreGroup
		cost  float64
		known int
	}
	groups := map[key]*accumulator{}
	for _, entry := range attempts {
		a := entry.ScoreAttempt
		m := med[a.Size]
		timeValue := 1.0
		if a.Minutes > 0 && a.Minutes > m.minutes {
			timeValue = m.minutes / a.Minutes
		}
		timeCost := timeValue
		// Any known cost gets cost marks, so a local attempt's $0 gives full marks even with no cloud cost in its size (S1894).
		if a.CostUSD != nil {
			costValue := 1.0
			if m.cost != 0 && *a.CostUSD > m.cost {
				costValue = m.cost / *a.CostUSD
			}
			timeCost = (timeValue + costValue) / 2
		}
		value := scoreFixRounds*(1-float64(min(a.FixRounds, scoreFixRoundCap))/scoreFixRoundCap) + scoreFixFindings*(1-float64(min(a.FixFindings, scoreFixFindingCap))/scoreFixFindingCap) + scoreTimeCost*timeCost
		if a.Landed {
			value += scoreLanded
		}
		if a.FirstPass {
			value += scoreFirstPass
		}
		if a.LandFixes == 0 {
			value += scoreLandFixes
		}
		if a.ErrorExits == 0 {
			value += scoreExits
		}
		if a.ShapeRetries == 0 {
			value += scoreShape
		}
		a.Score = int(math.Round(value))
		res.Attempts = append(res.Attempts, a)
		for _, size := range []string{a.Size, "all"} {
			k := key{a.Vendor, a.Model, size}
			acc := groups[k]
			if acc == nil {
				acc = &accumulator{group: ScoreGroup{Vendor: a.Vendor, Model: a.Model, Size: size}}
				groups[k] = acc
			}
			g := &acc.group
			g.Attempts++
			if a.Landed {
				g.Landed++
			}
			if a.FirstPass {
				g.FirstPass++
			}
			g.FixRounds += float64(a.FixRounds)
			g.FixFindings += float64(a.FixFindings)
			g.LandFixes += a.LandFixes
			g.ErrorExits += a.ErrorExits
			g.ShapeRetries += a.ShapeRetries
			g.Minutes += a.Minutes
			g.Score += a.Score
			if a.CostUSD != nil {
				acc.cost += *a.CostUSD
				acc.known++
			}
		}
	}
	for _, acc := range groups {
		g := acc.group
		n := float64(g.Attempts)
		g.FixRounds /= n
		g.FixFindings /= n
		g.Minutes /= n
		g.Score = int(math.Round(float64(g.Score) / n))
		if acc.known > 0 {
			g.CostUSD = usageCostValue(true, acc.cost/float64(acc.known))
		}
		res.Groups = append(res.Groups, g)
	}
	slices.SortFunc(res.Groups, func(a, b ScoreGroup) int {
		if c := strings.Compare(a.Vendor, b.Vendor); c != 0 {
			return c
		}
		if c := strings.Compare(a.Model, b.Model); c != 0 {
			return c
		}
		if c := scoreSizeRank(a.Size) - scoreSizeRank(b.Size); c != 0 {
			return c
		}
		return strings.Compare(a.Size, b.Size)
	})
	return res, nil
}

func scoreMedian(values []float64) float64 {
	if len(values) == 0 {
		return 0
	}
	sorted := slices.Clone(values)
	slices.Sort(sorted)
	mid := len(sorted) / 2
	if len(sorted)%2 == 0 {
		return (sorted[mid-1] + sorted[mid]) / 2
	}
	return sorted[mid]
}

func scoreSizeRank(size string) int {
	switch size {
	case "S":
		return 0
	case "M":
		return 1
	case "L":
		return 2
	case "-":
		return 4
	case "all":
		return 5
	default:
		return 3
	}
}
