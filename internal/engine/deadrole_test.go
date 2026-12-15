// SPDX-License-Identifier: GPL-3.0-or-later

package engine

import (
	"context"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/squalor-xyz/ork/internal/runrec"
)

func setProcessAlive(t *testing.T, d *Deps, f func(int) bool) {
	t.Helper()
	field := reflect.ValueOf(d).Elem().FieldByName("ProcessAlive")
	if !field.IsValid() {
		return
	}
	field.Set(reflect.ValueOf(f))
}

func TestDeadRoleRerunsOnce(t *testing.T) {
	n := 0
	hr := &hangRunner{silent: onlyRole(RoleImplementer)}
	hr.script = func(ctx context.Context, req Request) (Result, error) {
		n++
		if n == 1 {
			select {
			case <-ctx.Done():
				return Result{}, ctx.Err()
			case <-time.After(200 * time.Millisecond):
				return Result{Exit: ExitError, Reason: "dead process was not detected"}, nil
			}
		}
		return defaultResult(req), nil
	}
	h := hungHarness(t, 40*time.Millisecond, hr)
	h.cfg.Lineup[RoleImplementer] = []runrec.LineupEntry{{Vendor: "codex-local", Model: "local"}}
	setProcessAlive(t, &h.deps, func(pgid int) bool { return pgid != 4000 })
	e := h.start()
	rec := e.Snapshot()
	if len(rec.Roles) < 2 || rec.Roles[0].Exit != "died" || !strings.Contains(rec.Roles[0].Reason, "implementer round 1 died: process group 4000 is gone") {
		t.Fatalf("dead role record: %+v", rec.Roles)
	}
	if rec.Roles[1].Role != rec.Roles[0].Role || rec.Roles[1].Round != rec.Roles[0].Round || rec.Roles[1].Vendor != rec.Roles[0].Vendor || rec.Roles[1].Model != rec.Roles[0].Model || rec.Roles[1].Effort != rec.Roles[0].Effort || rec.Pending != nil {
		t.Fatalf("retry: roles=%+v pending=%+v", rec.Roles, rec.Pending)
	}
	foundFail := false
	for _, args := range h.calls("slicer", "relay-run", "step") {
		call := join(args)
		if strings.Contains(call, "--phase fail") && strings.Contains(call, "process group 4000 is gone") {
			foundFail = true
		}
	}
	if !foundFail {
		t.Fatal("dead role ledger step did not fail with its reason")
	}
}

func TestDeadRoleTwicePauses(t *testing.T) {
	hr := &hangRunner{silent: onlyRole(RoleImplementer), script: blockUntilKilled(make(chan struct{}))}
	h := hungHarness(t, 40*time.Millisecond, hr)
	h.cfg.Lineup[RoleImplementer] = []runrec.LineupEntry{{Vendor: "codex-local", Model: "local"}}
	setProcessAlive(t, &h.deps, func(int) bool { return false })
	e := h.start()
	rec := e.Snapshot()
	if rec.Pending == nil || rec.Pending.Kind != runrec.PendingLost || rec.Pending.Reason != "implementer round 1 died twice: process group 4001 is gone" {
		t.Fatalf("dead twice pending: %+v", rec.Pending)
	}
}

// ork:passes-on-base
func TestDeadRoleNotBeforePGID(t *testing.T) {
	// The watchdog must not cancel a role whose group is alive.
	hr := &hangRunner{silent: onlyRole(RoleImplementer), script: func(ctx context.Context, req Request) (Result, error) {
		select {
		case <-ctx.Done():
			t.Error("live process cancelled")
			return Result{}, ctx.Err()
		case <-time.After(30 * time.Millisecond):
			return defaultResult(req), nil
		}
	}}
	h := hungHarness(t, 4*time.Millisecond, hr)
	h.cfg.Lineup[RoleImplementer] = []runrec.LineupEntry{{Vendor: "codex-local", Model: "local"}}
	setProcessAlive(t, &h.deps, func(int) bool { return true })
	e := h.start()
	if e.Snapshot().Roles[0].Exit != "ok" {
		t.Fatalf("live role: %+v", e.Snapshot().Roles[0])
	}

	h2 := hungHarness(t, 4*time.Millisecond, hr)
	h2.cfg.Lineup[RoleImplementer] = []runrec.LineupEntry{{Vendor: "codex-local", Model: "local"}}
	h2.deps.Runner = noPGIDRunner{hr}
	setProcessAlive(t, &h2.deps, func(int) bool { return false })
	e2 := h2.start()
	if e2.Snapshot().Roles[0].Exit != "ok" {
		t.Fatalf("role without process group: %+v", e2.Snapshot().Roles[0])
	}
}

type noPGIDRunner struct{ inner Runner }

func (r noPGIDRunner) Run(ctx context.Context, req Request) (Result, error) {
	req.OnStart = nil
	return r.inner.Run(ctx, req)
}

func setNoPGIDAfter(d *Deps, limit time.Duration) {
	field := reflect.ValueOf(d).Elem().FieldByName("NoPGIDAfter")
	if field.IsValid() {
		field.SetInt(int64(limit))
	}
}

func TestNoPGIDRoundDiesAndReruns(t *testing.T) {
	hr := &hangRunner{silent: onlyRole(RoleImplementer), script: func(ctx context.Context, req Request) (Result, error) {
		select {
		case <-ctx.Done():
			return Result{}, ctx.Err()
		case <-time.After(200 * time.Millisecond):
			return Result{Exit: ExitError, Reason: "no PGID was not detected"}, nil
		}
	}}
	h := hungHarness(t, -1, hr)
	h.deps.Runner = noPGIDRunner{hr}
	setNoPGIDAfter(&h.deps, 20*time.Millisecond)
	e := h.start()
	rec := e.Snapshot()
	if len(rec.Roles) < 2 {
		t.Fatalf("missing retry: roles=%+v pending=%+v", rec.Roles, rec.Pending)
	}
	if rec.Roles[0].Exit != "died" || rec.Roles[0].Reason != "implementer round 1 died: no process group within 20ms" {
		t.Errorf("first role: %+v", rec.Roles[0])
	}
	if rec.Roles[1].Role != rec.Roles[0].Role || rec.Roles[1].Round != rec.Roles[0].Round || rec.Roles[1].Vendor != rec.Roles[0].Vendor || rec.Roles[1].Model != rec.Roles[0].Model || rec.Roles[1].Effort != rec.Roles[0].Effort {
		t.Errorf("retry row: %+v", rec.Roles[1])
	}
	if rec.Roles[1].Exit != "died" {
		t.Errorf("second role: %+v", rec.Roles[1])
	}
	if rec.Pending == nil || rec.Pending.Kind != runrec.PendingLost || rec.Pending.Reason != "implementer round 1 died twice: no process group within 20ms" {
		t.Errorf("pending: %+v", rec.Pending)
	}
}

// ork:passes-on-base
func TestNoPGIDRoundFinishingInTimeIsKept(t *testing.T) {
	hr := &hangRunner{silent: onlyRole(RoleImplementer), script: func(ctx context.Context, req Request) (Result, error) {
		return defaultResult(req), nil
	}}
	h := hungHarness(t, -1, hr)
	h.deps.Runner = noPGIDRunner{hr}
	setNoPGIDAfter(&h.deps, time.Second)
	e := h.start()
	if e.Snapshot().Roles[0].Exit != "ok" {
		t.Fatalf("finished role: %+v", e.Snapshot().Roles[0])
	}
}

// ork:passes-on-base
func TestDeadRoleOneMissingCheckDoesNotKill(t *testing.T) {
	hr := &hangRunner{silent: onlyRole(RoleImplementer), script: func(ctx context.Context, req Request) (Result, error) {
		select {
		case <-ctx.Done():
			return Result{}, ctx.Err()
		case <-time.After(30 * time.Millisecond):
			return defaultResult(req), nil
		}
	}}
	h := hungHarness(t, 4*time.Millisecond, hr)
	h.cfg.Lineup[RoleImplementer] = []runrec.LineupEntry{{Vendor: "codex-local", Model: "local"}}
	first := true
	setProcessAlive(t, &h.deps, func(int) bool {
		if first {
			first = false
			return false
		}
		return true
	})
	e := h.start()
	if e.Snapshot().Roles[0].Exit != "ok" {
		t.Fatalf("one missing observation killed role: %+v", e.Snapshot().Roles[0])
	}
}
