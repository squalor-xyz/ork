// SPDX-License-Identifier: GPL-3.0-or-later

package engine

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"

	"github.com/squalor-xyz/ork/internal/runrec"
	"github.com/squalor-xyz/ork/internal/slicercli"
)

// The vendor and model of the gate role record that ork writes itself (S1552,
// *proposed*). They name no lineup row.
const gateInCodeVendor, gateInCodeModel = "ork", "in-code"

const gateInCodeReport = "VERDICT: PASS\n\n" +
	"ork passed this gate in code (S1552): round 1 was clean. The reviewer and the UI pass reported no findings, the ork round check and every slice Check row passed, and the slice has no human check and no owner fix request.\n\n" +
	"Tests: relied on ork round results\n\n" +
	"## Owner needed\n\nnone\n"

// sliverInCodeReport is the gate report of a mid sliver of a batched chain
// (adj 1064).
const sliverInCodeReport = "VERDICT: PASS\n\n" +
	"ork passed this sliver's gate in code because it is a mid sliver of a batched chain (adj 1064): the round check and the sliver's Check rows passed, and the chain's last sliver runs one review and one gate on the combined diff.\n\n" +
	"Tests: relied on ork round results\n\n" +
	"## Owner needed\n\nnone\n"

// cleanFirstRound reports whether ork may pass this gate with no model call
// (S1552, *proposed*): round 1 with no owner fix request; the reviewer report
// of the round came from the vendor `claude` (adj 1476); a reviewer report,
// and a UI pass report when one ran, with no finding; at least one slice Check
// row, all run and passed; no deferred tracking problem on the round check; no
// human check; and no file out of scope. A report or a slice that cannot be
// read keeps the model gate. The out of scope list is advisory (adj 119), so a
// status that cannot be read lists no file.
func (e *Engine) cleanFirstRound(ctx context.Context, rec runrec.Record) bool {
	if rec.Round != 1 || len(rec.Fixes) > 0 {
		return false
	}
	for i := len(rec.Roles) - 1; i >= 0; i-- {
		if r := rec.Roles[i]; r.Role == RoleReviewer && r.Round == rec.Round {
			if r.Vendor != "claude" {
				return false
			}
			break
		}
	}
	for _, role := range []string{RoleReviewer, RoleUI} {
		ran := slices.ContainsFunc(rec.Roles, func(r runrec.RoleRecord) bool { return r.Role == role && r.Round == rec.Round })
		if role == RoleUI && !ran {
			continue
		}
		_, text := e.roundReport(rec, role)
		if text == "" {
			return false
		}
		tri, err := triage(text, true)
		if err != nil || tri.FixCount != 0 || len(tri.Owner) != 0 || len(tri.Later) != 0 {
			return false
		}
	}
	rows := latestSliceChecks(rec.Checks)
	if len(rows) == 0 || slices.ContainsFunc(rows, func(c runrec.CheckRecord) bool { return c.NotRun != "" || !c.OK }) {
		return false
	}
	if deferredSection(rec.Checks, false) != nil {
		return false
	}
	root, err := e.slicerRoot(ctx, rec)
	if err != nil {
		return false
	}
	raw, err := e.d.Slicer.ShowRaw(ctx, root, rec.Item)
	if err != nil {
		return false
	}
	var detail slicercli.Detail
	if json.Unmarshal(raw, &detail) != nil || detail.Slice == nil || len(humanCheckTexts(detail.Slice.Sections)) > 0 {
		return false
	}
	return e.scopeSection(ctx, rec) == nil
}

// passGateInCode records a PASS gate round that no role ran: the report file
// with text, a gate role record and a ledger step that closes with the verdict.
// The clean first round uses it (S1552, *proposed*), and the mid sliver of a
// batched chain (adj 1064).
func (e *Engine) passGateInCode(ctx context.Context, rec runrec.Record, text string) (*Report, error) {
	name := fmt.Sprintf("gate-%d.md", rec.Round)
	started := e.d.now()
	if err := os.WriteFile(filepath.Join(e.run.Dir(), name), []byte(text), 0o600); err != nil {
		return nil, err
	}
	rep, err := CheckReport(RoleGate, false, text)
	if err != nil {
		return nil, err
	}
	r := round{role: RoleGate, n: rec.Round, state: runrec.StateGate, task: rec.Item + " gate (in code)"}
	step := e.stepStart(ctx, rec, r, runrec.LineupEntry{Vendor: gateInCodeVendor, Model: gateInCodeModel})
	// The verdict goes only with a round the engine accepts, as for a role.
	verdict := ""
	defer func() { e.stepEnd(ctx, rec, step, "done", verdict) }()
	err = e.run.Update(func(rr *runrec.Record) {
		rr.Roles = append(rr.Roles, runrec.RoleRecord{
			Role: RoleGate, Round: rec.Round, Vendor: gateInCodeVendor, Model: gateInCodeModel,
			Exit: string(ExitOK), Step: step, Report: name, StartedAt: started, EndedAt: e.d.now(),
		})
	})
	if err != nil {
		return nil, err
	}
	verdict = "pass"
	return rep, nil
}
