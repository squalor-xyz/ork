// SPDX-License-Identifier: GPL-3.0-or-later

package daemon

import (
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sync"

	"github.com/squalor-xyz/ork/internal/relayreport"
	"github.com/squalor-xyz/ork/internal/runrec"
)

// reportQueue has its own lock: Store.OnChange can run under runs.mu.
// One worker per project folds all ends during a write into one follow-up.
type reportQueue struct {
	mu      sync.Mutex
	pending map[string]bool
	running map[string]bool
	closed  bool
	ctx     context.Context
	cancel  context.CancelFunc
	wg      sync.WaitGroup
	write   func(context.Context, string) error
	log     io.Writer
}

func newReportQueue(write func(context.Context, string) error, log io.Writer) *reportQueue {
	ctx, cancel := context.WithCancel(context.Background())
	return &reportQueue{ctx: ctx, cancel: cancel, pending: map[string]bool{}, running: map[string]bool{}, write: write, log: log}
}

func reportEnd(before, after runrec.Record) bool {
	if (before.LandedAt.IsZero() && !after.LandedAt.IsZero()) ||
		(before.State != runrec.StateStopped && after.State == runrec.StateStopped) {
		return true
	}
	// Engine.stop records stopped before endRelay closes slicer's ledger.
	// Observe the successful tool write as well, so a fast first snapshot
	// cannot leave the final run out of the report.
	if after.State == runrec.StateStopped && len(after.Writes) > len(before.Writes) {
		for _, w := range after.Writes[len(before.Writes):] {
			if w.Tool == "slicer" && w.Exit == 0 && len(w.Argv) >= 3 &&
				w.Argv[0] == "relay-run" && w.Argv[1] == "end" {
				return true
			}
		}
	}
	return false
}

func (q *reportQueue) request(project string) {
	q.mu.Lock()
	defer q.mu.Unlock()
	if q.closed {
		return
	}
	if q.running[project] {
		q.pending[project] = true
		return
	}
	q.running[project] = true
	q.wg.Add(1)
	go q.run(project)
}

func (q *reportQueue) run(project string) {
	defer q.wg.Done()
	for {
		if err := q.write(q.ctx, project); err != nil && q.ctx.Err() == nil {
			fmt.Fprintf(q.log, "relay report %s: %v\n", project, err)
		}
		q.mu.Lock()
		if !q.closed && q.pending[project] {
			delete(q.pending, project)
			q.mu.Unlock()
			continue
		}
		delete(q.pending, project)
		delete(q.running, project)
		q.mu.Unlock()
		return
	}
}

func (q *reportQueue) close() {
	q.mu.Lock()
	q.closed = true
	q.cancel()
	q.mu.Unlock()
	// No request can add to wg after closed is set under the same lock.
	q.wg.Wait()
}

func (d *Daemon) rewriteReport(ctx context.Context, project string) error {
	file, err := d.loadRegistry()
	if err != nil {
		return err
	}
	p, ok := find(file, project)
	if !ok {
		return fmt.Errorf("project %q is not registered", project)
	}
	stats, err := d.runs.deps.Slicer.RelayStatsPerRun(ctx, p.Path, "")
	if err != nil {
		return err
	}
	items, err := d.runs.deps.Slicer.ListAll(ctx, p.Path)
	if err != nil {
		return err
	}
	stored, err := d.runs.deps.Store.List()
	if err != nil && len(stored) == 0 {
		return err
	}
	if err != nil {
		fmt.Fprintf(d.runs.reports.log, "relay report %s run records: %v\n", project, err)
	}
	var runs []runrec.Record
	for _, run := range stored {
		rec := run.Snapshot()
		if rec.Project == project {
			runs = append(runs, rec)
		}
	}
	now := d.cfg.Clock.Now()
	r := relayreport.Build(project, "", "", stats, items, runs, now)
	// The burndown is extra: a failed log call leaves the report without it.
	log, err := d.runs.deps.Slicer.StatusLog(ctx, p.Path, now.AddDate(0, 0, -14))
	if ctx.Err() != nil {
		return ctx.Err() // a shutdown, not a failed log: keep the old report
	}
	if err != nil {
		fmt.Fprintf(d.runs.reports.log, "relay report %s burndown: %v\n", project, err)
	} else {
		relayreport.AddBurndown(&r, items, relayreport.Target(r), log, now)
	}
	// So are the spec checks: a failed ledger read leaves them out.
	ledger, err := d.runs.deps.Slicer.RelayRuns(ctx, p.Path, false)
	if ctx.Err() != nil {
		return ctx.Err() // a shutdown, not a failed read: keep the old report
	}
	if err != nil {
		fmt.Fprintf(d.runs.reports.log, "relay report %s spec checks: %v\n", project, err)
	} else {
		relayreport.AddSpecChurn(&r, ledger, relayreport.Titles(items), now)
	}
	dir := relayreport.Dir(d.cfg.Paths.Dir, project)
	_, err = os.Stat(filepath.Join(dir, "relay-report.html"))
	html := err == nil
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	_, err = relayreport.Write(dir, r, html)
	return err
}
