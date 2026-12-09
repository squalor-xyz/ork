// SPDX-License-Identifier: GPL-3.0-or-later

package daemon

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/squalor-xyz/ork/internal/engine"
	"github.com/squalor-xyz/ork/internal/handoff"
	"github.com/squalor-xyz/ork/internal/ipc"
	"github.com/squalor-xyz/ork/internal/registry"
	"github.com/squalor-xyz/ork/internal/runrec"
)

// The autopilot recovery (S1618, *proposed*; adj 1070, adj 1086): each pass
// retries once a run that an infra error stopped or paused, and a run that a
// rate limit or out of credits stopped once its vendor's out mark has ended,
// within the caps. It is the retry of ork retry, made by the autopilot.

// Recover kinds, by recoverKind.
const (
	recoverInfra = "infra" // a stop on a connection or unclassified exit, or a lost, interrupted or error pause
	recoverUsage = "usage" // a stop on rate_limited or out_of_credits, the vendor back
)

// autoRetriedFile is the file that keeps the ids of the runs the autopilot has
// retried, in the daemon's state directory.
const autoRetriedFile = "auto-retried.json"

// ownerStopReason starts the reason of every stop the owner makes: ork stop
// gives engine.Stop the text "CLI stop" (run.stop in ownerRunReply), and Stop
// adds this prefix.
const ownerStopReason = "stopped by the owner"

// recoverKind says whether the autopilot may retry the run: "infra", "usage" or
// "" (adj 1086). The last exit is the Exit of the last role of the record. A run
// the owner stopped, a run that waits on the owner (question, rounds, budget or
// shape) and a run that ork retry would refuse are never retried. A usage stop
// is retried only when its vendor is no longer out.
func recoverKind(rec runrec.Record, vendors *engine.Vendors) string {
	switch rec.State {
	case runrec.StateStopped:
		if strings.HasPrefix(rec.Reason, ownerStopReason) || len(rec.Roles) == 0 || engine.NotResumable(rec) != "" {
			return ""
		}
		last := rec.Roles[len(rec.Roles)-1]
		switch engine.ExitClass(last.Exit) {
		case engine.ExitConnection, engine.ExitUnclassified:
			return recoverInfra
		case engine.ExitRateLimited, engine.ExitOutOfCredits:
			if !vendors.IsOut(last.Vendor) {
				return recoverUsage
			}
		}
	case runrec.StatePaused:
		if rec.Pending == nil {
			return ""
		}
		switch rec.Pending.Kind {
		case runrec.PendingLost, runrec.PendingInterrupted, runrec.PendingError:
			return recoverInfra
		}
	}
	return ""
}

// loadAutoRetried reads the retried-run file. A missing file is an empty set;
// a file that cannot be read is reported and also gives an empty set.
func loadAutoRetried(dir string) map[string]bool {
	out := map[string]bool{}
	if dir == "" {
		return out
	}
	b, err := os.ReadFile(filepath.Join(dir, autoRetriedFile))
	if errors.Is(err, os.ErrNotExist) {
		return out
	}
	var ids []string
	if err == nil {
		err = json.Unmarshal(b, &ids)
	}
	if err != nil {
		fmt.Fprintf(os.Stderr, "autopilot retried runs: %v\n", err)
		return out
	}
	for _, id := range ids {
		out[id] = true
	}
	return out
}

// autoRetriedHas reports whether the autopilot has retried the run.
func (d *Daemon) autoRetriedHas(id string) bool {
	d.auto.mu.Lock()
	defer d.auto.mu.Unlock()
	return d.auto.retried[id]
}

// autoRetriedAdd records the run as retried and writes the file, keeping the
// ids of runs that still exist. When the file cannot be written the id is not
// recorded and the error is returned, so no retry goes ahead unrecorded.
func (d *Daemon) autoRetriedAdd(id string) error {
	d.auto.mu.Lock()
	defer d.auto.mu.Unlock()
	next := maps.Clone(d.auto.retried)
	if next == nil {
		next = map[string]bool{}
	}
	next[id] = true
	for old := range next {
		if old == id {
			continue
		}
		if _, err := d.runs.deps.Store.Open(old); errors.Is(err, os.ErrNotExist) {
			delete(next, old)
		}
	}
	if dir := d.cfg.Paths.Dir; dir != "" {
		if err := ipc.MkdirPrivate(dir); err != nil {
			return err
		}
		ids := slices.Sorted(maps.Keys(next))
		b, err := json.Marshal(ids)
		if err != nil {
			return err
		}
		if err := handoff.WriteFile(filepath.Join(dir, autoRetriedFile), append(b, '\n')); err != nil {
			return fmt.Errorf("record the retry of %s: %w", id, err)
		}
	}
	d.auto.retried = next
	return nil
}

// autoRecoverable lists, oldest first, the runs of the project that the pass may
// retry. A stopped run needs a free slot in its pool and takes it from the count,
// because ork retry of a stopped run bypasses the caps (adj 122) and the
// autopilot keeps them (adj 1070). A paused run holds no slot: its retry waits
// for one as any resume does.
func (d *Daemon) autoRecoverable(proj registry.Project, f *registry.File) []string {
	d.auto.mu.Lock()
	done := maps.Clone(d.auto.retried)
	d.auto.mu.Unlock()
	stored, err := d.runs.deps.Store.List()
	if err != nil {
		stored = nil
	}
	d.runs.mu.Lock()
	defer d.runs.mu.Unlock()
	use := d.slotUseLocked(f)
	cloudFree, localFree := use.CloudCap-use.CloudUsed, use.LocalCap-use.LocalUsed
	type found struct {
		id string
		at runrec.Record
	}
	// eligible leaves out what ork retry would refuse, so a refusal does not
	// spend the one retry: a run a newer run of the item has superseded, a run
	// with a resume already waiting for a slot, and for a stopped run one with
	// no worktree and one whose item has another unfinished run (stoppedNext,
	// resumableProjectLocked). It also leaves out a stopped run the owner
	// dismissed: the owner closed it.
	eligible := func(rec runrec.Record) bool {
		if rec.Project != proj.Name || done[rec.ID] || rec.Resume != nil || recoverKind(rec, d.runs.deps.Vendors) == "" || supersededBy(rec, stored) != "" {
			return false
		}
		if rec.State != runrec.StateStopped {
			return true
		}
		if !rec.DismissedAt.IsZero() {
			return false
		}
		if info, err := os.Stat(rec.Worktree); err != nil || !info.IsDir() {
			return false
		}
		other, err := d.unfinishedOfItemLocked(rec.Project, rec.Item, rec.ID)
		return err == nil && other == ""
	}
	var list []found
	for id, m := range d.runs.runs {
		if m.engine == nil || m.busy || m.stopping || m.filing {
			continue
		}
		if rec := m.engine.Snapshot(); eligible(rec) {
			list = append(list, found{id, rec})
		}
	}
	// A daemon restart leaves a stopped run out of the manager (recoverRuns
	// loads no final run); prepareResume adds it again, so the pass reads
	// those from the store.
	for _, r := range stored {
		rec := r.Snapshot()
		if d.runs.runs[rec.ID] == nil && rec.State == runrec.StateStopped && eligible(rec) {
			list = append(list, found{rec.ID, rec})
		}
	}
	slices.SortFunc(list, func(a, b found) int {
		if c := a.at.CreatedAt.Compare(b.at.CreatedAt); c != 0 {
			return c
		}
		return strings.Compare(a.id, b.id)
	})
	var out []string
	for _, it := range list {
		if it.at.State == runrec.StateStopped {
			free := &cloudFree
			if engine.IsLocalRun(it.at.Lineup) {
				free = &localFree
			}
			if *free <= 0 {
				continue
			}
			*free--
		}
		out = append(out, it.id)
	}
	return out
}

// autoRecover retries the runs of an auto-on project that recoverKind allows and
// that the autopilot has not retried before. It returns the runs it retried. A
// run is recorded before its retry, so a retry that fails is not tried again;
// the errors of the retries are joined. The pass loop runs it on one goroutine.
func (d *Daemon) autoRecover(ctx context.Context, proj registry.Project) (retried []string, err error) {
	f, err := d.loadRegistry()
	if err != nil {
		return nil, err
	}
	var errs []error
	for _, id := range d.autoRecoverable(proj, f) {
		if err := d.autoRetriedAdd(id); err != nil {
			errs = append(errs, err)
			continue
		}
		act := RunAction{Run: id, By: "ork autopilot", NoWait: true}
		rerr := d.prepareResume(ctx, act)
		if rerr == nil {
			_, rerr = d.ownerRunReply(ctx, MethodRunRetry, act)
		}
		if rerr != nil {
			errs = append(errs, fmt.Errorf("retry %s: %w", id, rerr))
			continue
		}
		retried = append(retried, id)
	}
	return retried, errors.Join(errs...)
}
