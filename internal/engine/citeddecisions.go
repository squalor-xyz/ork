// SPDX-License-Identifier: GPL-3.0-or-later

package engine

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/squalor-xyz/ork/internal/slicercli"
)

// citedDecisionsSection puts the adj records that the slice or the owner
// decisions cite into the brief (S684, adj 777). A role runs adj in its
// worktree, whose own decisions copy lacks a record decided on main after the
// branch was cut. ork reads the records in the project's main checkout instead.
// Unavailable evidence is advisory and never pauses a run.
func (e *Engine) citedDecisionsSection(ctx context.Context, sliceJSON []byte, decisions string, check func(string) decisionKeyResult) *BriefSection {
	if !e.proj.Adj {
		return nil
	}
	var unavailable []string
	var text strings.Builder
	var detail slicercli.Detail
	if json.Unmarshal(sliceJSON, &detail) != nil || detail.Slice == nil {
		unavailable = append(unavailable, "slice text could not be read")
	} else {
		text.WriteString(strings.Join(detail.Slice.Lead, "\n"))
		text.WriteString("\n" + detail.Slice.Boundary)
		for _, section := range detail.Slice.Sections {
			text.WriteString("\n" + section.Body)
		}
	}
	text.WriteString("\n" + decisions)

	type entry struct{ key, status, title, decision, rationale string }
	entries := map[int]entry{}
	add := func(id int, e entry) {
		if old, ok := entries[id]; ok {
			if old.key == "" {
				old.key = e.key
			}
			e = old
		}
		entries[id] = e
	}
	seen := map[int]bool{}
	for _, match := range decisionNumber.FindAllStringSubmatch(text.String(), -1) {
		id, _ := strconv.Atoi(match[1])
		if id <= 0 || seen[id] {
			continue
		}
		seen[id] = true
		r, err := e.d.Adj.Show(ctx, e.AdjRoot(), id)
		if err != nil {
			unavailable = append(unavailable, "adj "+match[1]+" could not be read")
			continue
		}
		add(id, entry{r.Key, r.Status, r.Title, r.Decision, r.Rationale})
	}
	seenKeys := map[string]bool{}
	for _, match := range decisionPathKey.FindAllStringSubmatch(text.String(), -1) {
		key := match[1]
		if seenKeys[key] {
			continue
		}
		seenKeys[key] = true
		r := check(key)
		if r.err != nil {
			unavailable = append(unavailable, "adj key "+key+" could not be read")
		} else if r.record != nil {
			add(r.record.ID, entry{key, r.state, r.record.Title, r.record.Decision, r.record.Rationale})
		}
	}
	if len(entries) == 0 && len(unavailable) == 0 {
		return nil
	}

	ids := make([]int, 0, len(entries))
	for id := range entries {
		ids = append(ids, id)
	}
	slices.Sort(ids)
	hits := []string{"These records are cited in the slice or the owner decisions. ork read them in the project's main checkout; the worktree's own copy may not hold them.\n"}
	for _, id := range ids {
		en := entries[id]
		label := en.status
		if en.key != "" {
			label = "key " + en.key + ", " + en.status
		}
		hit := fmt.Sprintf("- adj %d (%s): %s", id, label, en.title)
		if en.status == "decided" {
			hit += "\n  Decision: " + indentContinuation(en.decision) + "\n  Rationale: " + indentContinuation(en.rationale)
		}
		hits = append(hits, hit)
	}
	return decisionKeysSection("Cited decisions", hits, unavailable)
}

// indentContinuation keeps a multi-line value under its list entry.
func indentContinuation(s string) string {
	return strings.ReplaceAll(strings.TrimSpace(s), "\n", "\n  ")
}
