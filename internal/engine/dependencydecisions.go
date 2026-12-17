// SPDX-License-Identifier: GPL-3.0-or-later

package engine

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/squalor-xyz/ork/internal/adjcli"
	"github.com/squalor-xyz/ork/internal/slicercli"
)

// dependencyDecisionIntro is printed once before the dependency-decision lines.
const dependencyDecisionIntro = "Not cited here: each record below refs a slice this spec depends on and was decided on or after the day Implement was last written. Check that no Implement step contradicts it."

// SpecDependencyReads supplies the two reads behind the dependency-decision
// lines (S1184, adj 1298). Decided lists the decided adj records, and Written
// returns a slice's newest Implement write, where a promote counts. Each is
// called only when a slice needs it.
type SpecDependencyReads struct {
	Decided func() ([]adjcli.Record, error)
	Written func(id string) (time.Time, bool, error)
}

// NewSpecDependencyReads reads through the adj and slicer clients for the
// project at root.
func NewSpecDependencyReads(ctx context.Context, adj adjcli.Client, slicer slicercli.Client, root string) SpecDependencyReads {
	return SpecDependencyReads{
		Decided: func() ([]adjcli.Record, error) { return adj.List(ctx, root, "decided") },
		Written: func(id string) (time.Time, bool, error) {
			return slicer.LastSectionWrite(ctx, root, id, "Implement")
		},
	}
}

// dependencyDecision is one uncited decided record that refs a direct
// dependency of a slice and was decided on or after that slice's newest
// Implement write (S1184, adj 1298). refs holds the dependencies it refs.
type dependencyDecision struct {
	slice, key, date, label, title string
	id                             int
	refs                           []string
}

// line is one dependency-decision line. The label is the decision's first
// line; the views leave it out (adj 863).
func (d dependencyDecision) line(withLabel bool) string {
	status := "decided " + d.date
	if withLabel && d.label != "" {
		status += ": " + d.label
	}
	key := ""
	if d.key != "" {
		key = "key " + d.key + ", "
	}
	return fmt.Sprintf("%s: adj %d (%s%s) refs %s: %s", d.slice, d.id, key, status, strings.Join(d.refs, ", "), d.title)
}

// dependencyDecisions returns the records that qualify for each slice in
// details, in slice order and then record id. listed reports whether the
// section already lists a record as cited, or cites it and could not read it;
// such a record is never listed here. A slice with no dependency, or with no
// Implement write, reads no decided list. A failed read is returned as an
// unreadable item and stops nothing.
func dependencyDecisions(details []slicercli.Detail, listed func(adjcli.Record) bool, reads SpecDependencyReads) ([]dependencyDecision, []string) {
	if reads.Decided == nil || reads.Written == nil {
		return nil, nil
	}
	type dated struct {
		slice string
		deps  []string
		day   string
	}
	var unreadable []string
	var todo []dated
	for _, detail := range details {
		if len(detail.DependsOn) == 0 {
			continue
		}
		id := detail.ID
		if id == "" && detail.Slice != nil {
			id = detail.Slice.ID
		}
		at, ok, err := reads.Written(id)
		if err != nil {
			unreadable = append(unreadable, "Implement write time of "+id+" could not be read")
			continue
		}
		if ok {
			todo = append(todo, dated{id, detail.DependsOn, at.UTC().Format("2006-01-02")})
		}
	}
	if len(todo) == 0 {
		return nil, unreadable
	}
	records, err := reads.Decided()
	if err != nil {
		return nil, append(unreadable, "adj decided records could not be read")
	}
	records = slices.Clone(records)
	slices.SortFunc(records, func(a, b adjcli.Record) int { return a.ID - b.ID })
	var out []dependencyDecision
	for _, s := range todo {
		for _, r := range records {
			if r.Status != "decided" || listed(r) || r.DecidedAt < s.day {
				continue
			}
			var refs []string
			for _, dep := range s.deps {
				if slices.Contains(r.Refs, dep) && !slices.Contains(refs, dep) {
					refs = append(refs, dep)
				}
			}
			if len(refs) == 0 {
				continue
			}
			out = append(out, dependencyDecision{slice: s.slice, id: r.ID, key: r.Key, date: r.DecidedAt, label: decisionLabel(r.Decision), refs: refs, title: r.Title})
		}
	}
	return out, unreadable
}
