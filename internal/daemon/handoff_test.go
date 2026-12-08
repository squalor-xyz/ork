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
