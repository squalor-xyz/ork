// SPDX-License-Identifier: GPL-3.0-or-later

package daemon

import (
	"context"
	"slices"
	"testing"

	"github.com/squalor-xyz/ork/internal/registry"
	"github.com/squalor-xyz/ork/internal/runrec"
)

func TestAutoLandApprovesPassingRuns(t *testing.T) {
	rig := newWaveApproveRig(t, twoHumanChecks, "", plainItems("S1"), nil)
	on := true
	autoEdit(t, rig.d, func(f *registry.File) {
		f.Projects[0].Auto = true
		f.Projects[0].AutoLand = &on
	})
	rig.d.autoPass(context.Background())
	if rec := rig.record(t, "S1"); rec.State != runrec.StateCommitted || rec.LandedAt.IsZero() {
		t.Fatalf("run was not landed: state=%s landed=%v", rec.State, rec.LandedAt)
	}
	if got := autoReport(t, rig.d).Projects[0].Landed; !slices.Contains(got, rig.ids["S1"]) {
		t.Fatalf("status landed = %v, want %s", got, rig.ids["S1"])
	}
}

// TestAutoLandRespectsProjectOptOut guards against approving an opted-out run.
// ork:passes-on-base
func TestAutoLandRespectsProjectOptOut(t *testing.T) {
	rig := newWaveApproveRig(t, twoHumanChecks, "", plainItems("S1"), nil)
	autoEdit(t, rig.d, func(f *registry.File) { f.Projects[0].Auto = true })
	rig.d.autoPass(context.Background())
	if rec := rig.record(t, "S1"); rec.State != runrec.StateAwaitingApproval {
		t.Fatalf("opted-out run state = %s", rec.State)
	}
}
