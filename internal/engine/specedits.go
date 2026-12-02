// SPDX-License-Identifier: GPL-3.0-or-later

package engine

import (
	"context"
	"encoding/json"
	"strings"

	"github.com/squalor-xyz/ork/internal/runrec"
	"github.com/squalor-xyz/ork/internal/slicercli"
)

// specEditsSection compares slice bodies read through slicer, in worktree order.
// The notice is advisory: missing or unreadable specs produce no section.
func specEditsSection(worktree, main []byte) *BriefSection {
	var work, base slicercli.Detail
	if json.Unmarshal(worktree, &work) != nil || json.Unmarshal(main, &base) != nil || work.Slice == nil || base.Slice == nil {
		return nil
	}
	pairs := func(spec *slicercli.Spec) []slicercli.Section {
		return append([]slicercli.Section{
			{Heading: "Lead", Body: strings.Join(spec.Lead, "\n")},
			{Heading: "Boundary", Body: spec.Boundary},
		}, spec.Sections...)
	}
	mainBodies := map[string]string{}
	for _, section := range pairs(base.Slice) {
		mainBodies[section.Heading] = strings.TrimSpace(section.Body)
	}
	var changed []string
	for _, section := range pairs(work.Slice) {
		body, exists := mainBodies[section.Heading]
		if !exists || strings.TrimSpace(section.Body) != body {
			changed = append(changed, section.Heading)
		}
	}
	if len(changed) == 0 {
		return nil
	}
	return &BriefSection{
		Title: "Spec edited on this branch",
		Body: "The implementer changed these sections of the slice on this branch: " + strings.Join(changed, ", ") + ".\n" +
			"The Slice JSON above is the current text. An earlier report may describe the old text; where they disagree, the Slice JSON wins.",
	}
}

func (e *Engine) specEditsBriefSection(ctx context.Context, rec runrec.Record, worktreeJSON []byte) *BriefSection {
	mainJSON, err := e.d.Slicer.ShowRaw(ctx, e.proj.Path, rec.Item)
	if err != nil {
		return nil
	}
	return specEditsSection(worktreeJSON, mainJSON)
}
