// SPDX-License-Identifier: GPL-3.0-or-later

package daemon

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/squalor-xyz/ork/internal/clitest"
	"github.com/squalor-xyz/ork/internal/registry"
	"github.com/squalor-xyz/ork/internal/relayreport"
	"github.com/squalor-xyz/ork/internal/runrec"
	"github.com/squalor-xyz/ork/internal/slicercli"
)

var slicerEmpty slicercli.RelayReportStats

const reportList = `[{"id":"S1","title":"One","status":"done","fields":{"release_target":"v1.2"}},{"id":"S2","title":"Two","status":"open","fields":{"release_target":"v1.2"}}]`

func TestDaemonReportIncludesRunRows(t *testing.T) {
	for _, mode := range []string{"records", "partial", "broken"} {
		t.Run(mode, func(t *testing.T) {
			d, store, _ := reportDaemon(t)
			var log bytes.Buffer
			d.runs.reports.log = &log
			if mode != "broken" {
				for _, p := range []string{"p", "other"} {
					if _, err := store.Create(runrec.Record{ID: p, Project: p, Roles: []runrec.RoleRecord{{Role: "implementer", Vendor: "codex", StartedAt: d.cfg.Clock.Now(), Exit: "ok"}}}); err != nil {
						t.Fatal(err)
					}
				}
			}
			if mode != "records" {
				dir := filepath.Join(store.Dir, "bad")
				if err := os.MkdirAll(dir, 0700); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(filepath.Join(dir, "run.json"), []byte("{"), 0600); err != nil {
					t.Fatal(err)
				}
			}
			err := d.rewriteReport(context.Background(), "p")
			if mode == "broken" {
				if err == nil || !strings.Contains(err.Error(), "bad") {
					t.Fatalf("broken store: %v", err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if (mode == "partial") != strings.Contains(log.String(), "bad") {
				t.Fatalf("partial warning: %q", log.String())
			}
			r := reportFile(t, filepath.Join(relayreport.Dir(d.cfg.Paths.Dir, "p"), "relay-report.json"))
			if got := reportField(t, r, "fallback", "rounds"); got != float64(1) {
				t.Errorf("rounds = %v, want 1", got)
			}
			for _, row := range r.Rows {
				if row["key"] == "trial:cloud" {
					if row["runs"] != float64(1) {
						t.Fatalf("cloud runs = %v, want 1", row["runs"])
					}
					return
				}
			}
			t.Fatal("missing cloud trial")
		})
	}
}

// The daemon's report holds the burndown rows too, and a failed slicer log
// leaves them out and goes to the daemon's log (S1504).
func TestDaemonReportBurndown(t *testing.T) {
	for _, tc := range []struct {
		name, body string
		exit       int
		days       int
	}{
		{"log", `[]`, 0, 14},
		{"failed", `{"error":{"code":"not_found","message":"no history"}}`, 2, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			d, _, p := reportDaemon(t)
			d.cfg.Clock = &fakeClock{}
			var log bytes.Buffer
			d.runs.reports.log = &log
			fake := clitest.Install(t,
				clitest.Route{Tool: "slicer", Args: []string{"relay-run", "stats"}, Prefix: true, Stdout: reportStats(1)},
				clitest.Route{Tool: "slicer", Args: []string{"list"}, Prefix: true, Stdout: reportList},
				clitest.Route{Tool: "slicer", Args: []string{"log"}, Prefix: true, Stdout: tc.body, Exit: tc.exit},
				clitest.Route{Tool: "slicer", Args: []string{"relay-run", "list"}, Prefix: true, Stdout: `{"runs":[]}`})
			d.runs.deps.Slicer.Bin = fake.Bin("slicer")
			if err := d.rewriteReport(context.Background(), "p"); err != nil {
				t.Fatal(err)
			}
			r := reportFile(t, filepath.Join(relayreport.Dir(d.cfg.Paths.Dir, "p"), "relay-report.json"))
			days := 0
			for _, row := range r.Rows {
				if row["kind"] == "burndown" {
					days++
				}
			}
			if days != tc.days {
				t.Fatalf("%d burndown rows, want %d (log %q)", days, tc.days, log.String())
			}
			var args []string
			for _, call := range fake.CallsTo("slicer") {
				if call.Args[0] == "log" {
					args = call.Args
				}
			}
			since := d.cfg.Clock.Now().AddDate(0, 0, -14).UTC().Format(time.RFC3339)
			want := []string{"log", "--action", "status", "--action", "add", "--action", "retire", "--since", since, "--limit", "100000", "--json", "--lean", "--root", p.Path}
			if !reflect.DeepEqual(args, want) {
				t.Errorf("log call = %q, want %q", args, want)
			}
			if tc.exit == 0 {
				if log.Len() != 0 {
					t.Errorf("log = %q", log.String())
				}
				return
			}
			if got := log.String(); !strings.HasPrefix(got, "relay report p burndown: ") || !strings.Contains(got, "no history") {
				t.Errorf("log = %q", got)
			}
		})
	}
}

// The daemon's report holds the spec check rows too, titled from the items,
// and a failed ledger read leaves them out and goes to the daemon's log (S1506).
func TestDaemonReportSpecChurn(t *testing.T) {
	for _, tc := range []struct {
		name, body string
		exit       int
		want       []map[string]any
	}{
		{"ledger", `{"runs":[
			{"id":"r1","items":["S1"],"begun_at":%[1]q,"outcome":"pass","steps":[{"role":"spec-check"}]},
			{"id":"r2","items":["S1"],"begun_at":%[1]q,"outcome":"fail","steps":[{"role":"spec-check"}]}]}`, 0, []map[string]any{
			{"kind": "spec_day", "first": 1.0, "recheck": 1.0, "failed": 1.0},
			{"kind": "spec_slice", "slice": "S1", "title": "One", "checks": 2.0},
		}},
		{"failed", `{"error":{"code":"not_found","message":"no ledger"}}`, 2, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			d, _, p := reportDaemon(t)
			d.cfg.Clock = &fakeClock{}
			var log bytes.Buffer
			d.runs.reports.log = &log
			body := tc.body
			if tc.exit == 0 {
				body = fmt.Sprintf(body, d.cfg.Clock.Now().UTC().Format(time.RFC3339))
			}
			fake := clitest.Install(t,
				clitest.Route{Tool: "slicer", Args: []string{"relay-run", "stats"}, Prefix: true, Stdout: reportStats(1)},
				clitest.Route{Tool: "slicer", Args: []string{"list"}, Prefix: true, Stdout: reportList},
				clitest.Route{Tool: "slicer", Args: []string{"log"}, Prefix: true, Stdout: "[]"},
				clitest.Route{Tool: "slicer", Args: []string{"relay-run", "list", "--json", "--lean", "--root", p.Path}, Stdout: body, Exit: tc.exit})
			d.runs.deps.Slicer.Bin = fake.Bin("slicer")
			if err := d.rewriteReport(context.Background(), "p"); err != nil {
				t.Fatal(err)
			}
			r := reportFile(t, filepath.Join(relayreport.Dir(d.cfg.Paths.Dir, "p"), "relay-report.json"))
			var got []map[string]any
			for _, row := range r.Rows {
				if row["kind"] == "spec_day" || row["kind"] == "spec_slice" {
					delete(row, "key")
					delete(row, "day")
					got = append(got, row)
				}
			}
			if !reflect.DeepEqual(got, tc.want) {
				t.Errorf("rows = %v, want %v (log %q)", got, tc.want, log.String())
			}
			if tc.exit == 0 {
				if log.Len() != 0 {
					t.Errorf("log = %q", log.String())
				}
				return
			}
			if got := log.String(); !strings.HasPrefix(got, "relay report p spec checks: ") || !strings.Contains(got, "no ledger") {
				t.Errorf("log = %q", got)
			}
		})
	}
}

// ledgerCanceled reads as canceled once the fake slicer was asked for the
// ledger, the last read of rewriteReport.
type ledgerCanceled struct {
	context.Context
	fake *clitest.Fake
}

func (c ledgerCanceled) Err() error {
	for _, call := range c.fake.CallsTo("slicer") {
		if len(call.Args) > 1 && call.Args[0] == "relay-run" && call.Args[1] == "list" {
			return context.Canceled
		}
	}
	return nil
}

// A shutdown during the ledger read keeps the old report and logs nothing
// (S1506).
func TestDaemonReportSpecChurnShutdown(t *testing.T) {
	d, _, _ := reportDaemon(t)
	var log bytes.Buffer
	d.runs.reports.log = &log
	fake := clitest.Install(t,
		clitest.Route{Tool: "slicer", Args: []string{"relay-run", "stats"}, Prefix: true, Stdout: reportStats(1)},
		clitest.Route{Tool: "slicer", Args: []string{"list"}, Prefix: true, Stdout: reportList},
		clitest.Route{Tool: "slicer", Args: []string{"log"}, Prefix: true, Stdout: "[]"},
		clitest.Route{Tool: "slicer", Args: []string{"relay-run", "list"}, Prefix: true, Stdout: `{"runs":[]}`})
	d.runs.deps.Slicer.Bin = fake.Bin("slicer")
	if err := d.rewriteReport(ledgerCanceled{context.Background(), fake}, "p"); !errors.Is(err, context.Canceled) {
		t.Errorf("rewrite = %v, want context.Canceled", err)
	}
	if _, err := os.Stat(filepath.Join(relayreport.Dir(d.cfg.Paths.Dir, "p"), "relay-report.json")); !os.IsNotExist(err) {
		t.Errorf("report written after cancel: %v", err)
	}
	if log.Len() != 0 {
		t.Errorf("log = %q", log.String())
	}
}

// cancelingClock cancels as it is read, which rewriteReport does between the
// list call and the log call.
type cancelingClock struct {
	*fakeClock
	cancel context.CancelFunc
}

func (c cancelingClock) Now() time.Time { c.cancel(); return c.fakeClock.Now() }

// A shutdown during the log call is not a failed log: the old report stays and
// nothing is logged (S1504).
func TestDaemonReportBurndownShutdown(t *testing.T) {
	d, _, _ := reportDaemon(t)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	d.cfg.Clock = cancelingClock{fakeClock: &fakeClock{}, cancel: cancel}
	var log bytes.Buffer
	d.runs.reports.log = &log
	if err := d.rewriteReport(ctx, "p"); !errors.Is(err, context.Canceled) {
		t.Errorf("rewrite = %v, want context.Canceled", err)
	}
	if _, err := os.Stat(filepath.Join(relayreport.Dir(d.cfg.Paths.Dir, "p"), "relay-report.json")); !os.IsNotExist(err) {
		t.Errorf("report written after cancel: %v", err)
	}
	if log.Len() != 0 {
		t.Errorf("log = %q", log.String())
	}
}

func reportStats(round int) string {
	return fmt.Sprintf(`{"per_run":[{"id":"r1","items":["S1"],"outcome":"pass","ended_at":"2026-12-03T12:00:00Z","implementer_rounds":%d,"fix_rounds":%d,"gate_rounds":1}]}`, round, round-1)
}

func reportDaemon(t *testing.T, replies ...clitest.Reply) (*Daemon, *runrec.Store, registry.Project) {
	t.Helper()
	root := t.TempDir()
	if len(replies) == 0 {
		replies = []clitest.Reply{{Stdout: reportStats(1)}}
	}
	return runDaemonIn(t, root, nil,
		clitest.Route{Tool: "slicer", Args: []string{"relay-run", "stats", "--json", "--root", filepath.Join(root, "p")}, Seq: replies},
		clitest.Route{Tool: "slicer", Args: []string{"list", "--all", "--json", "--lean", "--root", filepath.Join(root, "p")}, Stdout: reportList})
}

func statsReportRun(t *testing.T, s *runrec.Store, id string) *runrec.Run {
	t.Helper()
	run, err := s.Create(runrec.Record{ID: id, Project: "p", Item: "S1", State: runrec.StateImplement})
	if err != nil {
		t.Fatal(err)
	}
	return run
}

func reportFile(t *testing.T, path string) relayreport.Report {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var r relayreport.Report
	if err := json.Unmarshal(b, &r); err != nil {
		t.Fatal(err)
	}
	return r
}

func reportField(t *testing.T, r relayreport.Report, kind, key string) any {
	t.Helper()
	for _, row := range r.Rows {
		if row["kind"] == kind {
			return row[key]
		}
	}
	t.Fatalf("missing %s row", kind)
	return nil
}

func waitReportSignal(t *testing.T, ch <-chan struct{}, name string) {
	t.Helper()
	select {
	case <-ch:
	case <-time.After(2 * time.Second):
		t.Fatalf("%s did not happen", name)
	}
}

func TestDaemonRewritesReportWhenARunEnds(t *testing.T) {
	for _, state := range []string{"landed", "stopped", "failed", "round", "committed", "already-stopped", "already-landed"} {
		for _, html := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s/html=%t", state, html), func(t *testing.T) {
				d, s, _ := reportDaemon(t)
				run := statsReportRun(t, s, "end")
				dir := relayreport.Dir(d.cfg.Paths.Dir, "p")
				path := filepath.Join(dir, "relay-report.json")
				stale := relayreport.Build("stale", "", "", &slicerEmpty, nil, nil, time.Unix(0, 0))
				// One stopped case starts with no files: run ends create reports too.
				seed := state != "stopped" || html
				if seed {
					if _, err := relayreport.Write(dir, stale, html); err != nil {
						t.Fatal(err)
					}
				}
				if state == "already-stopped" || state == "already-landed" {
					// Set the starting state without scheduling a report.
					cb := s.OnChange
					s.OnChange = nil
					if err := run.Update(func(r *runrec.Record) { r.State = runrec.StateStopped }); err != nil {
						t.Fatal(err)
					}
					if state == "already-landed" {
						if err := run.Update(func(r *runrec.Record) { r.State = runrec.StateCommitted; r.LandedAt = time.Unix(1, 0) }); err != nil {
							t.Fatal(err)
						}
					}
					s.OnChange = cb
				}
				before := run.Snapshot()
				if err := run.Update(func(r *runrec.Record) {
					switch state {
					case "landed":
						r.State = runrec.StateCommitted
						r.LandedAt = time.Unix(1, 0)
					case "stopped":
						r.State = runrec.StateStopped
					case "failed":
						r.State = runrec.StateStopped
						r.Reason = "role failed"
						r.Fails = 1
					case "committed":
						r.State = runrec.StateCommitted
					default:
						r.Round++
					}
				}); err != nil {
					t.Fatal(err)
				}
				d.runs.reports.wg.Wait()
				noEnd := state == "round" || state == "committed" || state == "already-stopped" || state == "already-landed"
				r := reportFile(t, path)
				if noEnd {
					if r.Project != "stale" {
						t.Fatalf("non-end rewrote report: %s -> %s", before.State, run.Snapshot().State)
					}
					return
				}
				if r.Version != 1 || r.Project != "p" || reportField(t, r, "progress", "done") != float64(1) || reportField(t, r, "effort", "runs") != float64(1) {
					t.Fatalf("run end left stale report: %+v", r)
				}
				page, err := os.ReadFile(filepath.Join(dir, "relay-report.html"))
				if !html {
					if !os.IsNotExist(err) {
						t.Fatalf("JSON-only report gained HTML: %v", err)
					}
					return
				}
				if err != nil {
					t.Fatal(err)
				}
				if !bytes.Contains(page, []byte("<h1>p</h1>")) {
					t.Fatal("run end left stale HTML")
				}
			})
		}
	}
	t.Run("coalesced and serial", func(t *testing.T) {
		d, s, _ := reportDaemon(t, clitest.Reply{Stdout: reportStats(1)}, clitest.Reply{Stdout: reportStats(2)}, clitest.Reply{Stdout: reportStats(3)})
		first := make(chan struct{})
		release := make(chan struct{})
		second := make(chan struct{}, 3)
		var once sync.Once
		var releaseOnce sync.Once
		unblock := func() { releaseOnce.Do(func() { close(release) }) }
		defer func() { unblock(); d.runs.reports.wg.Wait() }()
		realWrite := d.runs.reports.write
		d.runs.reports.write = func(ctx context.Context, project string) error {
			initial := false
			once.Do(func() { initial = true; close(first) })
			if initial {
				select {
				case <-release:
				case <-ctx.Done():
					return ctx.Err()
				}
			} else {
				second <- struct{}{}
			}
			return realWrite(ctx, project)
		}
		run := statsReportRun(t, s, "one")
		if err := run.Update(func(r *runrec.Record) { r.State = runrec.StateStopped }); err != nil {
			t.Fatal(err)
		}
		waitReportSignal(t, first, "first report write")
		for _, id := range []string{"two", "three"} {
			run := statsReportRun(t, s, id)
			if err := run.Update(func(r *runrec.Record) { r.State = runrec.StateStopped }); err != nil {
				t.Fatal(err)
			}
		}
		select {
		case <-second:
			t.Error("two report writes overlapped")
		case <-time.After(20 * time.Millisecond):
		}
		unblock()
		d.runs.reports.wg.Wait()
		r := reportFile(t, filepath.Join(relayreport.Dir(d.cfg.Paths.Dir, "p"), "relay-report.json"))
		if n := reportField(t, r, "effort", "fix_rounds"); n != float64(1) {
			t.Fatalf("pending ends did not coalesce into one follow-up artifact: fix_rounds=%v", n)
		}
	})
}

func TestDaemonReportFailureIsLoggedAndLeavesRunUnchanged(t *testing.T) {
	d, s, _ := reportDaemon(t, clitest.Reply{Stdout: `{"error":{"code":"not_found","message":"report source unavailable"}}`, Exit: 2})
	var log bytes.Buffer
	d.runs.reports.log = &log
	release := make(chan struct{})
	var once sync.Once
	unblock := func() { once.Do(func() { close(release) }) }
	defer unblock()
	realWrite := d.runs.reports.write
	d.runs.reports.write = func(ctx context.Context, project string) error {
		select {
		case <-release:
		case <-ctx.Done():
			return ctx.Err()
		}
		return realWrite(ctx, project)
	}
	run := statsReportRun(t, s, "failed-report")
	dir := relayreport.Dir(d.cfg.Paths.Dir, "p")
	if _, err := relayreport.Write(dir, relayreport.Build("stale", "", "", &slicerEmpty, nil, nil, time.Unix(0, 0)), false); err != nil {
		t.Fatal(err)
	}
	if err := run.Update(func(r *runrec.Record) { r.State = runrec.StateStopped }); err != nil {
		t.Fatal(err)
	}
	after := run.Snapshot()
	unblock()
	d.runs.reports.wg.Wait()
	if got := log.String(); !strings.Contains(got, "relay report p:") || !strings.Contains(got, "report source unavailable") {
		t.Fatalf("report failure not logged: %q", got)
	}
	if !reflect.DeepEqual(after, run.Snapshot()) {
		t.Fatal("report failure changed run")
	}
	stored, err := s.Open(after.ID)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(after, stored.Snapshot()) {
		t.Fatal("report failure changed persisted run")
	}
	if r := reportFile(t, filepath.Join(dir, "relay-report.json")); r.Project != "stale" {
		t.Fatal("report failure replaced old file")
	}
}

func TestDaemonReportShutdownCancelsAndJoinsWriter(t *testing.T) {
	d, s, _ := reportDaemon(t)
	var log bytes.Buffer
	d.runs.reports.log = &log
	entered, canceled, exited, release := make(chan struct{}), make(chan struct{}), make(chan struct{}), make(chan struct{})
	var once sync.Once
	unblock := func() { once.Do(func() { close(release) }) }
	defer unblock()
	d.runs.reports.write = func(ctx context.Context, _ string) error {
		close(entered)
		defer close(exited)
		select {
		case <-ctx.Done():
			close(canceled)
		case <-release:
			return nil
		}
		<-release
		return ctx.Err()
	}
	run := statsReportRun(t, s, "shutdown")
	if err := run.Update(func(r *runrec.Record) { r.State = runrec.StateStopped }); err != nil {
		t.Fatal(err)
	}
	waitReportSignal(t, entered, "writer start")
	closed := make(chan struct{})
	go func() { d.closeRuns(); close(closed) }()
	waitReportSignal(t, canceled, "writer cancellation")
	select {
	case <-closed:
		t.Error("closeRuns returned before writer exited")
	case <-time.After(20 * time.Millisecond):
	}
	unblock()
	waitReportSignal(t, closed, "closeRuns join")
	select {
	case <-exited:
	default:
		t.Fatal("writer still running after closeRuns")
	}
	if log.Len() != 0 {
		t.Fatalf("shutdown cancellation logged as a report failure: %s", log.String())
	}
}

func TestDaemonReportProjectsWriteIndependently(t *testing.T) {

	d, s, p := reportDaemon(t)
	q := p
	q.Name = "q"
	q.Path = p.Path + "-q"
	if err := registry.Save(d.cfg.RegistryPath, &registry.File{Version: registry.Version, Projects: []registry.Project{p, q}}); err != nil {
		t.Fatal(err)
	}
	// Both projects have the same fixture data; the generated project identifies the file.
	fake := clitest.Install(t,
		clitest.Route{Tool: "slicer", Args: []string{"relay-run", "stats"}, Prefix: true, Stdout: reportStats(1)},
		clitest.Route{Tool: "slicer", Args: []string{"list"}, Prefix: true, Stdout: reportList})
	d.runs.deps.Slicer.Bin = fake.Bin("slicer")
	entered, release := make(chan struct{}), make(chan struct{})
	var once sync.Once
	var enteredOnce sync.Once
	unblock := func() { once.Do(func() { close(release) }) }
	defer func() { unblock(); d.runs.reports.wg.Wait() }()
	realWrite := d.runs.reports.write
	d.runs.reports.write = func(ctx context.Context, project string) error {
		if project == "p" {
			enteredOnce.Do(func() { close(entered) })
			select {
			case <-release:
			case <-ctx.Done():
				return ctx.Err()
			}
		}
		return realWrite(ctx, project)
	}
	one := statsReportRun(t, s, "p-run")
	if err := one.Update(func(r *runrec.Record) { r.State = runrec.StateStopped }); err != nil {
		t.Fatal(err)
	}
	waitReportSignal(t, entered, "p report start")
	two, err := s.Create(runrec.Record{ID: "q-run", Project: "q", Item: "S1", State: runrec.StateImplement})
	if err != nil {
		t.Fatal(err)
	}
	if err := two.Update(func(r *runrec.Record) { r.State = runrec.StateStopped }); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(relayreport.Dir(d.cfg.Paths.Dir, "q"), "relay-report.json")
	deadline := time.After(2 * time.Second)
	for {
		if _, err := os.Stat(path); err == nil {
			break
		}
		select {
		case <-deadline:
			t.Fatal("q report waited for blocked p report")
		case <-time.After(time.Millisecond):
		}
	}
	if r := reportFile(t, path); r.Project != "q" {
		t.Fatalf("q artifact = %+v", r)
	}
}
func TestDaemonReportRefreshesAfterLedgerEnd(t *testing.T) {
	for _, tc := range []struct {
		name, tool string
		args       []string
		exit       int
		want       float64
	}{
		{"ledger-end", "slicer", []string{"relay-run", "end", "relay-1"}, 0, 1},
		{"other-command", "slicer", []string{"relay-run", "step", "relay-1"}, 0, 0},
		{"other-tool", "git", []string{"relay-run", "end", "relay-1"}, 0, 0},
		{"failed-command", "slicer", []string{"relay-run", "end", "relay-1"}, 1, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			d, s, _ := reportDaemon(t, clitest.Reply{Stdout: reportStats(1)}, clitest.Reply{Stdout: reportStats(2)})
			run := statsReportRun(t, s, "ledger-end")
			if err := run.Update(func(r *runrec.Record) { r.State = runrec.StateStopped }); err != nil {
				t.Fatal(err)
			}
			d.runs.reports.wg.Wait()
			if err := run.AddWrite(runrec.Write{Tool: tc.tool, Argv: tc.args, Exit: tc.exit}); err != nil {
				t.Fatal(err)
			}
			d.runs.reports.wg.Wait()
			r := reportFile(t, filepath.Join(relayreport.Dir(d.cfg.Paths.Dir, "p"), "relay-report.json"))
			if got := reportField(t, r, "effort", "fix_rounds"); got != tc.want {
				t.Fatalf("ledger end report fix_rounds=%v, want %v", got, tc.want)
			}
		})
	}
}
