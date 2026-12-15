// SPDX-License-Identifier: GPL-3.0-or-later

package daemon

import (
	"context"
	"errors"
	"fmt"

	"github.com/squalor-xyz/ork/internal/engine"
	"github.com/squalor-xyz/ork/internal/registry"
	"github.com/squalor-xyz/ork/internal/runrec"
)

func (d *Daemon) autoLand(ctx context.Context, proj registry.Project) ([]string, error) {
	rows, listErr := d.engineRunsRead(proj.Name)
	stored, storeErr := d.runs.deps.Store.List()
	var errs []error
	errs = append(errs, listErr, storeErr)
	var landed []string
	for _, row := range rows {
		if row.Dismissed || row.Unavailable || row.State != runrec.StateAwaitingApproval || row.Card == nil || row.Card.Verdict != "PASS" {
			continue
		}
		d.runs.mu.Lock()
		m := d.runs.runs[row.ID]
		if m == nil || m.engine == nil {
			d.runs.mu.Unlock()
			continue
		}
		rec := m.engine.Snapshot()
		d.runs.mu.Unlock()
		if storeErr != nil || supersededBy(rec, stored) != "" || !engine.AutoLandReady(proj, rec, rec.Card) {
			continue
		}
		reply, err := d.ownerRunReply(ctx, MethodRunApprove, RunAction{Run: row.ID, NoWait: true, LaterChecks: true})
		if err != nil {
			errs = append(errs, fmt.Errorf("approve %s: %w", row.ID, err))
			continue
		}
		if !reply.Record.LandedAt.IsZero() {
			landed = append(landed, row.ID)
		}
	}
	return landed, errors.Join(errs...)
}
