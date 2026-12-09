// SPDX-License-Identifier: GPL-3.0-or-later

package daemon

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/squalor-xyz/ork/internal/adjcli"
	"github.com/squalor-xyz/ork/internal/clitest"
	"github.com/squalor-xyz/ork/internal/engine"
	"github.com/squalor-xyz/ork/internal/handoff"
	"github.com/squalor-xyz/ork/internal/ipc"
	"github.com/squalor-xyz/ork/internal/registry"
	"github.com/squalor-xyz/ork/internal/runrec"
	"github.com/squalor-xyz/ork/internal/slicercli"
	"github.com/squalor-xyz/ork/internal/source"
)

const handoffPlan = `{"waves":[{"wave":1,"items":[{"id":"S5","title":"Fifth"},{"id":"S6","title":"Sixth"}]},{"wave":2,"items":[{"id":"S7","title":"Seventh"}]}]}`

// handoffRoutes answers the two reads a snapshot makes in project root/p.
func handoffRoutes(root string) []clitest.Route {
	p := filepath.Join(root, "p")
	return []clitest.Route{
		{Tool: "slicer", Args: []string{"plan-parallel", "--json", "--lean", "--root", p}, Stdout: handoffPlan},
		{Tool: "git", Args: []string{"-C", p, "rev-list", "--count", "@{upstream}..HEAD"}, Stdout: "3\n"},
	}
}

func saveHandoff(t *testing.T, d *Daemon, params string) HandoffSaveResult {
	t.Helper()
	var out HandoffSaveResult
	if err := json.Unmarshal(request(t, d, MethodHandoffSave, params), &out); err != nil {
		t.Fatal(err)
	}
	return out
}

func readHandoff(t *testing.T, d *Daemon) *handoff.Snapshot {
	t.Helper()
	s, err := handoff.Read(filepath.Join(d.cfg.Paths.Dir, "handoff"))
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func onlyProject(t *testing.T, s *handoff.Snapshot) handoff.Project {
	t.Helper()
	if len(s.Projects) != 1 {
		t.Fatalf("projects = %+v", s.Projects)
	}
	return s.Projects[0]
}

// useAdj registers the project as one that uses adj, so status reads its asks.
func useAdj(t *testing.T, d *Daemon) {
	t.Helper()
	f, err := registry.Load(d.cfg.RegistryPath)
	if err != nil {
		t.Fatal(err)
	}
	f.Projects[0].Adj = true
	if err := registry.Save(d.cfg.RegistryPath, f); err != nil {
		t.Fatal(err)
	}
}

// handoffRecords stores one record of every kind the snapshot tells apart.
func handoffRecords(t *testing.T, store *runrec.Store) {
	t.Helper()
	at := time.Date(2026, 12, 8, 9, 0, 0, 0, time.UTC)
	add := func(r runrec.Record) {
		t.Helper()
		r.Project = "p"
		r.CreatedAt, r.UpdatedAt = at, at
		if _, err := store.Create(r); err != nil {
			t.Fatal(err)
		}
	}
	add(runrec.Record{ID: "r-running", Item: "S1", State: runrec.StateImplement, Worktree: "/w/S1", Branch: "S1",
		Parent: "S100", SliverIndex: 2, SliverCount: 4,
		Roles: []runrec.RoleRecord{{Role: "implementer", Round: 1}, {Role: "implementer", Round: 2}}})
	add(runrec.Record{ID: "r-paused", Item: "S2", State: runrec.StatePaused, Worktree: "/w/S2", Branch: "S2",
		Roles: []runrec.RoleRecord{{Role: "reviewer", Round: 1}},
		Pending: &runrec.Pending{Kind: runrec.PendingQuestion, Key: "storage.engine", Question: "Which store?",
			Ask: &runrec.OwnerQuestion{Title: "Which store?"}}})
	add(runrec.Record{ID: "r-unlanded", Item: "S3", State: runrec.StateCommitted, Worktree: "/w/S3", Branch: "S3"})
	add(runrec.Record{ID: "r-landed", Item: "S4", State: runrec.StateCommitted, LandedAt: at})
	add(runrec.Record{ID: "r-dismissed", Item: "S8", State: runrec.StateCommitted, DismissedAt: at})
	add(runrec.Record{ID: "r-stopped", Item: "S9", State: runrec.StateStopped})
}

func TestHandoffSaveBuildsFromStatus(t *testing.T) {
	root := t.TempDir()
	d, store, p := runDaemonIn(t, root, nil, handoffRoutes(root)...)
	d.cfg.BuildID = "not-a-revision"
	useAdj(t, d)
	src := d.cfg.Source.(*stubSource)
	src.snaps = map[string]source.Snapshot{}
	src.put("p", source.Snapshot{
		Items: source.Result[[]slicercli.Item]{Value: []slicercli.Item{{ID: "S11", Title: "Held one", Fields: slicercli.Fields{Flags: []string{"needs-owner"}}}}},
		Open:  source.Result[[]adjcli.Record]{Value: []adjcli.Record{{ID: 41, Key: "ui.colour", Title: "Which colour?"}}},
	})
	handoffRecords(t, store)
	d.runs.mu.Lock()
	d.runs.specs[specKey(p.Name, "S1")] = statusSpecEntry(t, specEntry{questions: []engine.SpecQuestion{{Key: "api.shape", Text: "Which shape?"}}})
	d.runs.mu.Unlock()
	until := time.Now().Add(2 * time.Hour).Truncate(time.Second)
	if _, err := d.setVendor(SetVendorParams{Vendor: "codex", Out: true, Reason: "out of credits", Until: until}); err != nil {
		t.Fatal(err)
	}

	out := saveHandoff(t, d, `{"by":"tick"}`)
	dir := filepath.Join(root, "state", "handoff")
	want := HandoffSaveResult{JSON: filepath.Join(dir, "handoff.json"), Markdown: filepath.Join(dir, "handoff.md")}
	if out != want {
		t.Errorf("result = %+v, want %+v", out, want)
	}
	s := readHandoff(t, d)
	if md, err := os.ReadFile(want.Markdown); err != nil || !bytes.Contains(md, []byte("## Project p")) {
		t.Errorf("handoff.md = %q, %v", md, err)
	}
	if s.Version != 1 || s.SavedBy != "tick" || s.BuildID != "not-a-revision" || time.Since(s.SavedAt) > time.Minute {
		t.Errorf("snapshot = version %d, by %q, build %q, at %v", s.Version, s.SavedBy, s.BuildID, s.SavedAt)
	}
	status, err := d.status(context.Background(), StatusParams{})
	if err != nil {
		t.Fatal(err)
	}
	slots := handoff.Slots{CloudUsed: status.Slots.CloudUsed, CloudCap: status.Slots.CloudCap, LocalUsed: status.Slots.LocalUsed, LocalCap: status.Slots.LocalCap}
	if s.Slots != slots || s.Slots.CloudCap == 0 {
		t.Errorf("slots = %+v, want %+v", s.Slots, slots)
	}
	if len(s.VendorsOut) != 1 || s.VendorsOut[0].Vendor != "codex" || s.VendorsOut[0].Reason != "out of credits" ||
		!s.VendorsOut[0].Until.Equal(until) || s.VendorsOut[0].Since.IsZero() {
		t.Errorf("vendors out = %+v", s.VendorsOut)
	}
	got := onlyProject(t, s)
	if got.Name != "p" || got.Path != p.Path || got.BehindMain {
		t.Errorf("project = %q %q behind %v", got.Name, got.Path, got.BehindMain)
	}
	runs := map[string]handoff.Run{}
	for _, r := range got.Runs {
		runs[r.ID] = r
	}
	if len(got.Runs) != 3 {
		t.Fatalf("runs = %+v", got.Runs)
	}
	running := runs["r-running"]
	if running.Item != "S1" || running.State != "implement" || running.Role != "implementer" || running.Round != 2 || running.FixRounds != 1 ||
		running.Worktree != "/w/S1" || running.Branch != "S1" || running.UpdatedAt.IsZero() ||
		running.Parent != "S100" || running.Sliver != "2 of 4" {
		t.Errorf("running = %+v", running)
	}
	paused := runs["r-paused"]
	if paused.State != "paused" || paused.Role != "reviewer" || paused.Round != 1 || paused.FixRounds != 0 ||
		paused.Question != "Which store?" || paused.QuestionKey != "storage.engine" || !strings.Contains(paused.Wait, "next:") {
		t.Errorf("paused = %+v", paused)
	}
	unlanded := runs["r-unlanded"]
	if unlanded.State != "committed" || unlanded.Round != 0 || unlanded.FixRounds != 0 || unlanded.Role != "" {
		t.Errorf("unlanded = %+v", unlanded)
	}
	if !reflect.DeepEqual(got.Unlanded, []string{"r-unlanded"}) {
		t.Errorf("unlanded ids = %q", got.Unlanded)
	}
	if got.Unpushed != 3 || got.UnpushedError != "" {
		t.Errorf("unpushed = %d %q", got.Unpushed, got.UnpushedError)
	}
	if !reflect.DeepEqual(got.OpenAsks, []handoff.Ask{{ID: 41, Key: "ui.colour", Title: "Which colour?"}}) {
		t.Errorf("open asks = %+v", got.OpenAsks)
	}
	if !reflect.DeepEqual(got.Held, []handoff.Held{{ID: "S11", Title: "Held one"}}) {
		t.Errorf("held = %+v", got.Held)
	}
	if !reflect.DeepEqual(got.SpecQuestions, []handoff.SpecQuestion{{Item: "S1", Keys: []string{"api.shape"}}}) {
		t.Errorf("spec questions = %+v", got.SpecQuestions)
	}
	ready := []handoff.Ready{{ID: "S5", Title: "Fifth", Wave: 1}, {ID: "S6", Title: "Sixth", Wave: 1}, {ID: "S7", Title: "Seventh", Wave: 2}}
	if !reflect.DeepEqual(got.Ready, ready) || got.ReadyError != "" {
		t.Errorf("ready = %+v %q", got.Ready, got.ReadyError)
	}
	if len(got.Errors) != 0 {
		t.Errorf("errors = %q", got.Errors)
	}
}

// Implement step 3: a paused question with no options still gives the run's
// question and key. Status holds its text only in the wait.
func TestHandoffSaveKeepsAFreeTextQuestion(t *testing.T) {
	root := t.TempDir()
	d, store, _ := runDaemonIn(t, root, nil, handoffRoutes(root)...)
	const text = "Which store should it use?\nsqlite is there."
	add := func(id string, change func(*runrec.Record)) {
		t.Helper()
		r := runrec.Record{ID: id, Project: "p", Item: "S1", State: runrec.StatePaused,
			Pending: &runrec.Pending{Kind: runrec.PendingQuestion, Key: "storage.engine", Question: text}}
		change(&r)
		if _, err := store.Create(r); err != nil {
			t.Fatal(err)
		}
	}
	add("r-free", func(*runrec.Record) {})
	// An answered run waits for a slot, not for the owner.
	add("r-answered", func(r *runrec.Record) {
		r.Resume = &runrec.ResumeRequest{At: time.Date(2026, 12, 8, 9, 0, 0, 0, time.UTC)}
	})
	// A pause that is no question has none.
	add("r-error", func(r *runrec.Record) {
		r.Pending = &runrec.Pending{Kind: runrec.PendingError, Reason: "the check is red"}
	})
	// A run of a removed project waits for the project, and status says so.
	add("r-removed", func(*runrec.Record) {})
	d.runs.mu.Lock()
	d.runs.runs["r-removed"] = &managedRun{}
	d.runs.mu.Unlock()

	saveHandoff(t, d, `{"by":"tick"}`)
	got := map[string]string{}
	for _, r := range onlyProject(t, readHandoff(t, d)).Runs {
		got[r.ID] = r.Question
	}
	want := map[string]string{"r-free": text, "r-answered": "", "r-error": "", "r-removed": ""}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("questions = %q, want %q", got, want)
	}
	md, err := os.ReadFile(filepath.Join(root, "state", "handoff", "handoff.md"))
	if err != nil || !bytes.Contains(md, []byte("question: Which store should it use? (key storage.engine)")) {
		t.Errorf("handoff.md = %s, %v", md, err)
	}
}

func TestHandoffSaveStoresThePrompt(t *testing.T) {
	root := t.TempDir()
	d, _, _ := runDaemonIn(t, root, nil, handoffRoutes(root)...)
	stored := filepath.Join(root, "state", "handoff", "prompt.md")
	saveHandoff(t, d, `{"by":"tick"}`)
	if _, err := os.Stat(stored); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("a save with no prompt made prompt.md: %v", err)
	}
	if got := readHandoff(t, d).Prompt; got != "" {
		t.Errorf("prompt = %q", got)
	}
	for _, want := range []string{"first tick prompt\n", "second tick prompt\n"} {
		params, err := json.Marshal(HandoffSaveParams{By: "tick", Prompt: &want})
		if err != nil {
			t.Fatal(err)
		}
		saveHandoff(t, d, string(params))
		// A later save without a prompt, the daemon's too, repeats it (adj 1073).
		for _, params := range []string{"", `{"by":"tick"}`, `{"by":"daemon"}`} {
			if params != "" {
				saveHandoff(t, d, params)
			}
			data, err := os.ReadFile(stored)
			if err != nil || string(data) != want {
				t.Errorf("prompt.md = %q, %v; want %q", data, err, want)
			}
			if s := readHandoff(t, d); s.Prompt != want {
				t.Errorf("after %q: prompt = %q, want %q", params, s.Prompt, want)
			}
		}
	}
}

// Implement step 3: a save by neither the tick nor the daemon is refused.
func TestHandoffSaveRefusesAnotherCaller(t *testing.T) {
	root := t.TempDir()
	d, _, _ := runDaemonIn(t, root, nil, handoffRoutes(root)...)
	for _, by := range []string{"", "owner"} {
		_, err := d.handle(context.Background(), MethodHandoffSave, json.RawMessage(`{"by":"`+by+`"}`))
		if err == nil || !strings.Contains(err.Error(), `"tick" or "daemon"`) {
			t.Errorf("by %q: %v", by, err)
		}
	}
	if _, err := os.Stat(filepath.Join(root, "state", "handoff")); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("a refused save wrote: %v", err)
	}
}

func TestHandoffSaveKeepsGoingWhenAReadFails(t *testing.T) {
	root := t.TempDir()
	p := filepath.Join(root, "p")
	d, store, _ := runDaemonIn(t, root, nil,
		clitest.Route{Tool: "slicer", Args: []string{"plan-parallel"}, Prefix: true, Stderr: "slicer: no plan today", Exit: 1},
		clitest.Route{Tool: "git", Args: []string{"-C", p, "rev-list", "--count", "@{upstream}..HEAD"}, Stderr: "fatal: no upstream configured for branch 'main'", Exit: 128})
	useAdj(t, d)
	src := d.cfg.Source.(*stubSource)
	src.snaps = map[string]source.Snapshot{}
	src.put("p", source.Snapshot{
		Items: source.Result[[]slicercli.Item]{Err: errors.New("list broke")},
		Open:  source.Result[[]adjcli.Record]{Err: errors.New("inbox broke")},
	})
	handoffRecords(t, store)
	saveHandoff(t, d, `{"by":"tick"}`)
	got := onlyProject(t, readHandoff(t, d))
	if !strings.Contains(got.ReadyError, "no plan today") || len(got.Ready) != 0 {
		t.Errorf("ready = %+v %q", got.Ready, got.ReadyError)
	}
	if !strings.Contains(got.UnpushedError, "no upstream") || got.Unpushed != 0 {
		t.Errorf("unpushed = %d %q", got.Unpushed, got.UnpushedError)
	}
	if len(got.Errors) != 2 || got.Errors[0] != "items: list broke" || got.Errors[1] != "open: inbox broke" {
		t.Errorf("errors = %q", got.Errors)
	}
	if len(got.Runs) != 3 {
		t.Errorf("runs = %+v", got.Runs)
	}
}

// Implement step 3: the snapshot says when the daemon's build is behind main.
func TestHandoffSaveMarksAProjectBehindMain(t *testing.T) {
	root := t.TempDir()
	d, _, _ := runDaemonIn(t, root, nil, append(handoffRoutes(root),
		clitest.Route{Tool: "git", Args: []string{"-C", filepath.Join(root, "p"), "rev-parse", "HEAD", "--symbolic-full-name", "HEAD"},
			Stdout: strings.Repeat("b", 40) + "\nrefs/heads/main\n"})...)
	d.cfg.BuildID = strings.Repeat("a", 40)
	saveHandoff(t, d, `{"by":"tick"}`)
	if got := onlyProject(t, readHandoff(t, d)); !got.BehindMain {
		t.Errorf("project = %+v", got)
	}
}

// Implement step 3: a count git does not print as a number is an error too.
func TestHandoffSaveReportsAnUnreadableCount(t *testing.T) {
	root := t.TempDir()
	d, _, _ := runDaemonIn(t, root, nil,
		clitest.Route{Tool: "git", Args: []string{"-C", filepath.Join(root, "p"), "rev-list", "--count", "@{upstream}..HEAD"}, Stdout: "many\n"})
	saveHandoff(t, d, `{"by":"tick"}`)
	if got := onlyProject(t, readHandoff(t, d)); got.UnpushedError == "" || got.Unpushed != 0 {
		t.Errorf("unpushed = %d %q", got.Unpushed, got.UnpushedError)
	}
}

// Implement step 3: a project with no checkout keeps its runs and is not read.
func TestHandoffKeepsTheRunsOfAnUnavailableProject(t *testing.T) {
	root := t.TempDir()
	d, store, _ := runDaemonIn(t, root, nil, handoffRoutes(root)...)
	if _, err := store.Create(runrec.Record{ID: "r-gone", Project: "gone", Item: "S1", State: runrec.StatePaused}); err != nil {
		t.Fatal(err)
	}
	// Recovery keeps a run of an unregistered project with no engine.
	d.runs.mu.Lock()
	d.runs.runs["r-gone"] = &managedRun{}
	d.runs.mu.Unlock()
	saveHandoff(t, d, `{"by":"tick"}`)
	s := readHandoff(t, d)
	if len(s.Projects) != 2 {
		t.Fatalf("projects = %+v", s.Projects)
	}
	gone := s.Projects[1]
	if gone.Name != "gone" || len(gone.Runs) != 1 || gone.Runs[0].ID != "r-gone" {
		t.Errorf("gone = %+v", gone)
	}
	if gone.ReadyError != "" || gone.UnpushedError != "" || len(gone.Ready) != 0 {
		t.Errorf("gone was read: %+v", gone)
	}
	for _, call := range lastFake.CallsTo("git") {
		if strings.Contains(strings.Join(call.Args, " "), "rev-list --count @{upstream}..HEAD") && call.Args[1] != filepath.Join(root, "p") {
			t.Errorf("git read for a project with no path: %q", call.Args)
		}
	}
}

// Implement step 3: a shutdown during the reads keeps the last snapshot.
func TestHandoffSaveStoppedByShutdownKeepsTheLastSnapshot(t *testing.T) {
	root := t.TempDir()
	d, _, _ := runDaemonIn(t, root, nil, handoffRoutes(root)...)
	saveHandoff(t, d, `{"by":"tick"}`)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := d.handoffSave(ctx, HandoffSaveParams{By: "daemon"}); !errors.Is(err, context.Canceled) {
		t.Errorf("err = %v", err)
	}
	if got := readHandoff(t, d).SavedBy; got != "tick" {
		t.Errorf("saved by %q", got)
	}
}

func TestRunStateChangeSavesTheHandoff(t *testing.T) {
	root := t.TempDir()
	d, store, _ := runDaemonIn(t, root, nil, handoffRoutes(root)...)
	saved := filepath.Join(root, "state", "handoff", "handoff.json")
	// Create is not a change of state: nothing is saved yet.
	run, err := store.Create(runrec.Record{ID: "r1", Project: "p", Item: "S1", State: runrec.StateImplement})
	if err != nil {
		t.Fatal(err)
	}
	realWrite := d.runs.handoffs.write
	var saves atomic.Int32
	entered, release := make(chan struct{}, 10), make(chan struct{}, 10)
	var block atomic.Bool
	d.runs.handoffs.write = func(ctx context.Context) error {
		saves.Add(1)
		entered <- struct{}{}
		if block.Load() {
			<-release
		}
		return realWrite(ctx)
	}
	update := func(change func(*runrec.Record)) {
		t.Helper()
		if err := run.Update(change); err != nil {
			t.Fatal(err)
		}
	}

	update(func(r *runrec.Record) { r.Reason = "same state" })
	d.runs.handoffs.wg.Wait()
	if n := saves.Load(); n != 0 {
		t.Fatalf("a write that changes no state saved %d times", n)
	}
	if _, err := os.Stat(saved); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("handoff.json: %v", err)
	}

	update(func(r *runrec.Record) { r.State = runrec.StateChecks })
	d.runs.handoffs.wg.Wait()
	if n := saves.Load(); n != 1 {
		t.Fatalf("one state change saved %d times", n)
	}
	s := readHandoff(t, d)
	if s.SavedBy != "daemon" || len(onlyProject(t, s).Runs) != 1 || s.Projects[0].Runs[0].State != "checks" {
		t.Errorf("snapshot = %+v", s)
	}

	// Several changes during one save lead to one more save.
	<-entered
	block.Store(true)
	update(func(r *runrec.Record) { r.State = runrec.StateReview })
	select {
	case <-entered:
	case <-time.After(10 * time.Second):
		t.Fatal("no save started")
	}
	for _, state := range []string{runrec.StateArchitect, runrec.StateGate, runrec.StateFinish} {
		update(func(r *runrec.Record) { r.State = state })
	}
	block.Store(false)
	release <- struct{}{}
	d.runs.handoffs.wg.Wait()
	if n := saves.Load(); n != 3 {
		t.Errorf("saves = %d, want 3", n)
	}
	if got := onlyProject(t, readHandoff(t, d)).Runs[0].State; got != "finish" {
		t.Errorf("last save holds state %q", got)
	}
}

// Implement step 4: a daemon with no state directory has nowhere to save, and
// writes nothing where it stands.
func TestHandoffNeedsAStateDirectory(t *testing.T) {
	root := t.TempDir()
	d, _, _ := runDaemonIn(t, root, nil, handoffRoutes(root)...)
	here := t.TempDir()
	t.Chdir(here)
	d.cfg.Paths.Dir = ""
	if err := d.daemonHandoff(context.Background()); err != nil {
		t.Fatal(err)
	}
	if entries, err := os.ReadDir(here); err != nil || len(entries) != 0 {
		t.Errorf("entries = %v, %v", entries, err)
	}
}

// Implement step 4: a failed daemon save is logged and changes nothing, and a
// closed queue starts no save.
func TestHandoffQueueLogsAndCloses(t *testing.T) {
	var log bytes.Buffer
	var calls atomic.Int32
	q := newHandoffQueue(func(context.Context) error {
		calls.Add(1)
		return errors.New("disk is full")
	}, &log)
	q.request()
	q.wg.Wait()
	if got := log.String(); got != "handoff: disk is full\n" {
		t.Errorf("log = %q", got)
	}
	log.Reset()
	started := make(chan struct{})
	q.write = func(ctx context.Context) error {
		calls.Add(1)
		close(started)
		<-ctx.Done()
		return ctx.Err()
	}
	q.request()
	select {
	case <-started:
	case <-time.After(10 * time.Second):
		t.Fatal("no save started")
	}
	q.request() // folds into a follow-up that close drops
	q.close()   // cancels the save in flight and joins it
	if log.Len() != 0 {
		t.Errorf("a shutdown was logged: %q", log.String())
	}
	q.request()
	q.wg.Wait()
	if n := calls.Load(); n != 2 {
		t.Errorf("calls = %d, want 2", n)
	}
}

// Implement step 4: the queue closes with the run manager.
func TestHandoffQueueClosesWithTheRunManager(t *testing.T) {
	root := t.TempDir()
	d, store, _ := runDaemonIn(t, root, nil, handoffRoutes(root)...)
	run, err := store.Create(runrec.Record{ID: "r1", Project: "p", Item: "S1", State: runrec.StateImplement})
	if err != nil {
		t.Fatal(err)
	}
	d.closeRuns()
	if err := run.Update(func(r *runrec.Record) { r.State = runrec.StateChecks }); err != nil {
		t.Fatal(err)
	}
	d.runs.handoffs.wg.Wait()
	if _, err := os.Stat(filepath.Join(root, "state", "handoff")); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("a closed daemon saved: %v", err)
	}
}

// askRecords are two open adj records: 1090 references S1619 and has options and
// a recommendation, and 1091 references S5.
func askRecords() []adjcli.Record {
	return []adjcli.Record{
		{ID: 1090, Key: "ops.autopilot-home", Title: "Where does autopilot run?", Refs: []string{"S1619"},
			Options: []adjcli.Option{
				{Label: "daemon", Summary: "inside the daemon", Tradeoffs: "more code in the daemon"},
				{Label: "subprocess", Summary: "a child process"}},
			Recommendation: &adjcli.Recommendation{Label: "daemon", Reasoning: "one process"}},
		{ID: 1091, Key: "ui.x", Title: "Other", Refs: []string{"S5"}},
	}
}

// Implement step 4 (S1620): status carries the refs, options and recommendation
// of an open record, and a record with none encodes only id, key and title.
func TestStatusOpenCarriesRefsAndOptions(t *testing.T) {
	root := t.TempDir()
	d, _, _ := runDaemonIn(t, root, nil, handoffRoutes(root)...)
	useAdj(t, d)
	src := d.cfg.Source.(*stubSource)
	src.snaps = map[string]source.Snapshot{}
	records := askRecords()
	records = append(records, adjcli.Record{ID: 1092, Key: "free.text", Title: "Free",
		Recommendation: &adjcli.Recommendation{Text: "ask later"}})
	src.put("p", source.Snapshot{Open: source.Result[[]adjcli.Record]{Value: records}})
	status, err := d.status(context.Background(), StatusParams{})
	if err != nil {
		t.Fatal(err)
	}
	open := status.Projects[0].Open
	if len(open) != 3 {
		t.Fatalf("open = %+v", open)
	}
	want := OpenRecord{ID: 1090, Key: "ops.autopilot-home", Title: "Where does autopilot run?", Refs: []string{"S1619"},
		Options:        []OpenOption{{Label: "daemon", Summary: "inside the daemon"}, {Label: "subprocess", Summary: "a child process"}},
		Recommendation: "daemon"}
	if !reflect.DeepEqual(open[0], want) {
		t.Errorf("open[0] = %+v, want %+v", open[0], want)
	}
	if got, err := json.Marshal(open[1]); err != nil || string(got) != `{"id":1091,"key":"ui.x","title":"Other","refs":["S5"]}` {
		t.Errorf("open[1] = %s, %v", got, err)
	}
	// With no label the recommendation is its text.
	if open[2].Recommendation != "ask later" {
		t.Errorf("open[2] = %+v", open[2])
	}
	bare, err := json.Marshal(projectStatus(registry.Project{Name: "p"}, source.Snapshot{
		Open: source.Result[[]adjcli.Record]{Value: []adjcli.Record{{ID: 7, Key: "k", Title: "T"}}}}, time.Now()).Open)
	if err != nil || string(bare) != `[{"id":7,"key":"k","title":"T"}]` {
		t.Errorf("a bare record = %s, %v", bare, err)
	}
}

// Implement step 5 (S1620, adj 1081): the first open record that references a
// held item is its ask, and every open ask is still in the snapshot.
func TestHandoffSaveLinksTheOpenAskToAHeldSlice(t *testing.T) {
	root := t.TempDir()
	d, _, _ := runDaemonIn(t, root, nil, handoffRoutes(root)...)
	useAdj(t, d)
	src := d.cfg.Source.(*stubSource)
	src.snaps = map[string]source.Snapshot{}
	flagged := slicercli.Fields{Flags: []string{"needs-owner"}}
	records := append(askRecords(), adjcli.Record{ID: 1095, Key: "ops.later", Title: "Later", Refs: []string{"S1619"}})
	src.put("p", source.Snapshot{
		Items: source.Result[[]slicercli.Item]{Value: []slicercli.Item{
			{ID: "S1619", Title: "Autopilot", Fields: flagged}, {ID: "S7", Title: "Seventh", Fields: flagged}}},
		Open: source.Result[[]adjcli.Record]{Value: records},
	})
	saveHandoff(t, d, `{"by":"tick"}`)
	got := onlyProject(t, readHandoff(t, d))
	ask := &handoff.HeldAsk{ID: 1090, Key: "ops.autopilot-home", Title: "Where does autopilot run?",
		Options:        []handoff.AskOption{{Label: "daemon", Summary: "inside the daemon"}, {Label: "subprocess", Summary: "a child process"}},
		Recommendation: "daemon"}
	want := []handoff.Held{{ID: "S1619", Title: "Autopilot", Ask: ask}, {ID: "S7", Title: "Seventh"}}
	if !reflect.DeepEqual(got.Held, want) {
		t.Errorf("held = %+v, want %+v", got.Held, want)
	}
	var ids []int
	for _, a := range got.OpenAsks {
		ids = append(ids, a.ID)
	}
	if !reflect.DeepEqual(ids, []int{1090, 1091, 1095}) {
		t.Errorf("open asks = %v", ids)
	}
	md, err := os.ReadFile(filepath.Join(root, "state", "handoff", "handoff.md"))
	if err != nil || !bytes.Contains(md, []byte("      daemon: inside the daemon (recommended)\n")) || bytes.Count(md, []byte("ask 1090")) != 1 {
		t.Errorf("handoff.md = %s, %v", md, err)
	}
}

// registerNoteProjects makes names the registered projects.
func registerNoteProjects(t *testing.T, d *Daemon, root string, names ...string) {
	t.Helper()
	f := &registry.File{Version: registry.Version}
	for _, name := range names {
		f.Projects = append(f.Projects, registry.Project{Name: name, Path: filepath.Join(root, name)})
	}
	if err := registry.Save(d.cfg.RegistryPath, f); err != nil {
		t.Fatal(err)
	}
}

// noteCall sends one handoff.note and returns its result and error code.
func noteCall(t *testing.T, d *Daemon, p HandoffNoteParams) (HandoffNoteResult, string) {
	t.Helper()
	params, err := json.Marshal(p)
	if err != nil {
		t.Fatal(err)
	}
	v, err := d.handle(context.Background(), MethodHandoffNote, params)
	if err != nil {
		return HandoffNoteResult{}, ipc.ErrorOf(err).Code
	}
	data, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	var out HandoffNoteResult
	if err := json.Unmarshal(data, &out); err != nil {
		t.Fatal(err)
	}
	return out, ""
}

func noteIDs(notes []handoff.Note) []int {
	ids := []int{}
	for _, n := range notes {
		ids = append(ids, n.ID)
	}
	return ids
}

// Implement step 5 (S1620, adj 1080): notes are kept per project in notes.json,
// ids count up across projects, and done removes a note.
func TestHandoffNoteAddListDone(t *testing.T) {
	root := t.TempDir()
	d, _, _ := runDaemonIn(t, root, nil, handoffRoutes(root)...)
	registerNoteProjects(t, d, root, "ork", "slicer")
	d.runs.handoffs.write = func(context.Context) error { return nil }

	for i, c := range []struct{ project, text string }{{"ork", "a"}, {"ork", "b"}, {"slicer", "c"}} {
		res, code := noteCall(t, d, HandoffNoteParams{Op: "add", Project: c.project, Text: c.text})
		if code != "" || len(res.Notes) != 1 || res.Notes[0].ID != i+1 || res.Notes[0].Project != c.project || res.Notes[0].Text != c.text ||
			time.Since(res.Notes[0].AddedAt) > time.Minute || res.Notes[0].AddedAt.IsZero() {
			t.Errorf("add %q: %+v, %q", c.text, res, code)
		}
	}
	if res, code := noteCall(t, d, HandoffNoteParams{Op: "add", Project: "ork", Text: "  d \n"}); code != "" || res.Notes[0].Text != "d" || res.Notes[0].ID != 4 {
		t.Errorf("a padded text: %+v, %q", res, code)
	}
	if res, _ := noteCall(t, d, HandoffNoteParams{Op: "done", IDs: []int{4}}); !reflect.DeepEqual(noteIDs(res.Notes), []int{4}) {
		t.Errorf("done 4: %+v", res)
	}
	if res, _ := noteCall(t, d, HandoffNoteParams{Op: "list", Project: "ork"}); !reflect.DeepEqual(noteIDs(res.Notes), []int{2, 1}) {
		t.Errorf("list ork = %+v", res)
	}
	if res, _ := noteCall(t, d, HandoffNoteParams{Op: "list"}); !reflect.DeepEqual(noteIDs(res.Notes), []int{3, 2, 1}) {
		t.Errorf("list all = %+v", res)
	}
	if res, code := noteCall(t, d, HandoffNoteParams{Op: "done", IDs: []int{1}}); code != "" || !reflect.DeepEqual(noteIDs(res.Notes), []int{1}) {
		t.Errorf("done 1 = %+v, %q", res, code)
	}
	if res, _ := noteCall(t, d, HandoffNoteParams{Op: "list", Project: "ork"}); !reflect.DeepEqual(noteIDs(res.Notes), []int{2}) {
		t.Errorf("list ork after done = %+v", res)
	}
	// One missing id fails the call and removes none.
	if _, code := noteCall(t, d, HandoffNoteParams{Op: "done", IDs: []int{2, 99}}); code != CodeNotFound {
		t.Errorf("done 99 code = %q", code)
	}
	if res, _ := noteCall(t, d, HandoffNoteParams{Op: "list"}); !reflect.DeepEqual(noteIDs(res.Notes), []int{3, 2}) {
		t.Errorf("a failed done removed notes: %+v", res)
	}
	// An id is not reused after its note is done.
	if res, _ := noteCall(t, d, HandoffNoteParams{Op: "add", Project: "slicer", Text: "e"}); res.Notes[0].ID != 5 {
		t.Errorf("next id = %+v", res)
	}
	if _, code := noteCall(t, d, HandoffNoteParams{Op: "add", Project: "nope", Text: "x"}); code != CodeNotFound {
		t.Errorf("add to an unregistered project code = %q", code)
	}
	for _, p := range []HandoffNoteParams{
		{Op: "add", Project: "ork"}, {Op: "add", Project: "ork", Text: " \n\t"}, {Op: "add", Text: "x"}, {Op: "nope"}, {Op: ""},
		{Op: "done"},
	} {
		if _, code := noteCall(t, d, p); code != CodeBadParams {
			t.Errorf("%+v: code = %q", p, code)
		}
	}
	data, err := os.ReadFile(filepath.Join(root, "state", "handoff", handoff.NotesName))
	if err != nil || !strings.Contains(string(data), `"next_id": 6`) {
		t.Errorf("notes.json = %s, %v", data, err)
	}
}

// Implement step 5 (S1620): a note change asks for one daemon save, and a list
// asks for none.
func TestHandoffNoteChangeSavesTheHandoff(t *testing.T) {
	root := t.TempDir()
	d, _, _ := runDaemonIn(t, root, nil, handoffRoutes(root)...)
	realWrite := d.runs.handoffs.write
	var saves atomic.Int32
	d.runs.handoffs.write = func(ctx context.Context) error {
		saves.Add(1)
		return realWrite(ctx)
	}
	saved := filepath.Join(root, "state", "handoff", "handoff.json")

	res, code := noteCall(t, d, HandoffNoteParams{Op: "add", Project: "p", Text: "fix the dashboard publish"})
	if code != "" || len(res.Notes) != 1 {
		t.Fatalf("add: %+v, %q", res, code)
	}
	d.runs.handoffs.wg.Wait()
	if n := saves.Load(); n != 1 {
		t.Fatalf("an add saved %d times", n)
	}
	s := readHandoff(t, d)
	got := onlyProject(t, s)
	if s.SavedBy != "daemon" || len(got.Notes) != 1 || got.Notes[0].Text != "fix the dashboard publish" || got.Notes[0].ID != 1 || got.Notes[0].Project != "p" {
		t.Errorf("snapshot = %+v", s)
	}
	if md, err := os.ReadFile(filepath.Join(root, "state", "handoff", "handoff.md")); err != nil || !bytes.Contains(md, []byte("### Notes")) || !bytes.Contains(md, []byte("fix the dashboard publish")) {
		t.Errorf("handoff.md = %s, %v", md, err)
	}

	if _, code := noteCall(t, d, HandoffNoteParams{Op: "list", Project: "p"}); code != "" {
		t.Fatalf("list code %q", code)
	}
	d.runs.handoffs.wg.Wait()
	if n := saves.Load(); n != 1 {
		t.Errorf("a list saved: %d saves", n)
	}
	// A refused call saves nothing either.
	noteCall(t, d, HandoffNoteParams{Op: "done", IDs: []int{99}})
	noteCall(t, d, HandoffNoteParams{Op: "add", Project: "p", Text: " "})
	d.runs.handoffs.wg.Wait()
	if n := saves.Load(); n != 1 {
		t.Errorf("a refused call saved: %d saves", n)
	}

	if _, code := noteCall(t, d, HandoffNoteParams{Op: "done", IDs: []int{1}}); code != "" {
		t.Fatalf("done code %q", code)
	}
	d.runs.handoffs.wg.Wait()
	if n := saves.Load(); n != 2 {
		t.Errorf("a done saved %d times in all", n)
	}
	if _, err := os.Stat(saved); err != nil {
		t.Fatal(err)
	}
	if got := onlyProject(t, readHandoff(t, d)); len(got.Notes) != 0 {
		t.Errorf("a done note is still in the snapshot: %+v", got.Notes)
	}
}

// Implement step 5 (S1620): a notes file that cannot be read is an error of the
// project, and the save goes on.
func TestHandoffSaveKeepsGoingWhenTheNotesFileIsBroken(t *testing.T) {
	root := t.TempDir()
	d, _, _ := runDaemonIn(t, root, nil, handoffRoutes(root)...)
	dir := filepath.Join(root, "state", "handoff")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, handoff.NotesName), []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	saveHandoff(t, d, `{"by":"tick"}`)
	got := onlyProject(t, readHandoff(t, d))
	if len(got.Errors) != 1 || !strings.HasPrefix(got.Errors[0], "notes: ") || got.Unpushed != 3 {
		t.Errorf("project = %+v", got)
	}
	if _, code := noteCall(t, d, HandoffNoteParams{Op: "add", Project: "p", Text: "x"}); code == "" {
		t.Error("an add over a broken notes file succeeded")
	}
}

func TestHandoffScratchCopyGoesToTheSelfHostCheckout(t *testing.T) {
	root := t.TempDir()
	d, _, p := runDaemonIn(t, root, nil, handoffRoutes(root)...)
	// A build id that is a revision the checkout holds marks the self-host project.
	d.cfg.BuildID = strings.Repeat("a", 40)
	if status, err := d.status(context.Background(), StatusParams{}); err != nil || !status.Projects[0].SelfHost {
		t.Fatalf("the project is not self-host: %+v, %v", status, err)
	}
	copied := filepath.Join(p.Path, ".scratch", "handoff-latest.md")
	if err := os.MkdirAll(p.Path, 0o700); err != nil {
		t.Fatal(err)
	}
	// Without .scratch/ there is no copy, and none is made.
	if err := d.daemonHandoff(context.Background()); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(p.Path, ".scratch")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf(".scratch: %v", err)
	}
	if err := os.Mkdir(filepath.Join(p.Path, ".scratch"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := d.daemonHandoff(context.Background()); err != nil {
		t.Fatal(err)
	}
	md, err := os.ReadFile(filepath.Join(root, "state", "handoff", "handoff.md"))
	if err != nil {
		t.Fatal(err)
	}
	if got, err := os.ReadFile(copied); err != nil || !bytes.Equal(got, md) {
		t.Errorf("copy = %q, %v", got, err)
	}
	if out := saveHandoff(t, d, `{"by":"tick"}`); out.Scratch != copied {
		t.Errorf("scratch = %q, want %q", out.Scratch, copied)
	}
	// A given scratch path is used instead (Implement step 3).
	if err := os.Remove(copied); err != nil {
		t.Fatal(err)
	}
	given := filepath.Join(root, "given.md")
	if out := saveHandoff(t, d, `{"by":"tick","scratch":"`+given+`"}`); out.Scratch != given {
		t.Errorf("scratch = %q, want %q", out.Scratch, given)
	}
	if _, err := os.Stat(given); err != nil {
		t.Error(err)
	}
	if _, err := os.Stat(copied); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("a given path still copied to the checkout: %v", err)
	}
	// Another project's .scratch/ is left alone.
	d.cfg.BuildID = "not-a-revision"
	saveHandoff(t, d, `{"by":"tick"}`)
	if _, err := os.Stat(copied); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("a project that is not self-host got a copy: %v", err)
	}
}
