// SPDX-License-Identifier: GPL-3.0-or-later

package daemon

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/squalor-xyz/ork/internal/clirun"
	"github.com/squalor-xyz/ork/internal/clitest"
	"github.com/squalor-xyz/ork/internal/ipc"
	"github.com/squalor-xyz/ork/internal/registry"
	"github.com/squalor-xyz/ork/internal/runrec"
	"github.com/squalor-xyz/ork/internal/source"
)

func TestPruneRequestRemovesOldFinalTmp(t *testing.T) {
	d, store, _ := runDaemon(t, nil)
	_, err := store.Create(runrec.Record{ID: "old", State: runrec.StateStopped})
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(store.RunDir("old"), "tmp", "asset")
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("data"), 0600); err != nil {
		t.Fatal(err)
	}
	result, err := d.handle(context.Background(), "run.prune", json.RawMessage(`{"before":"2100-01-01T00:00:00Z"}`))
	if err != nil {
		t.Fatal(err)
	}
	b, err := json.Marshal(result)
	if err != nil {
		t.Fatal(err)
	}
	if string(b) != `[{"id":"old","bytes":4}]` {
		t.Errorf("result %s", b)
	}
	if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("asset still exists: %v", err)
	}
}

type landingSource struct {
	stubSource
	git string
}

func (s *landingSource) Fetch(ctx context.Context, p registry.Project, part source.Part) (any, error) {
	if part != source.Head {
		return s.stubSource.Fetch(ctx, p, part)
	}
	r, e := clirun.Run(ctx, clirun.Call{Bin: s.git, Args: []string{"-C", p.Path, "rev-parse", "HEAD"}})
	return strings.TrimSpace(string(r.Stdout)), e
}
func landingDaemon(t *testing.T, exit int, branchError string) (*Daemon, *runrec.Store, registry.Project, *clitest.Fake) {
	t.Helper()
	old, store, p := runDaemon(t, nil)
	// The run's worktree exists, as it does until a cleanup removes it.
	if err := os.MkdirAll(p.Path+"/.worktrees/s63", 0o755); err != nil {
		t.Fatal(err)
	}
	fake := clitest.Install(t,
		clitest.Route{Tool: "git", Args: []string{"-C", p.Path, "rev-parse", "HEAD"}, Seq: []clitest.Reply{{Stdout: "h1"}, {Stdout: "h1"}, {Stdout: "h2"}, {Stdout: "h2"}}},
		clitest.Route{Tool: "git", Args: []string{"-C", p.Path, "merge-base", "--is-ancestor", "s63", "HEAD"}, Exit: exit},
		clitest.Route{Tool: "git", Args: []string{"-C", p.Path, "worktree", "remove", p.Path + "/.worktrees/s63"}},
		clitest.Route{Tool: "git", Args: []string{"-C", p.Path, "branch", "-d", "s63"}, Exit: map[bool]int{true: 1}[branchError != ""], Stderr: branchError},
		// The relay report after a landing reads the stats from the fake (S967).
		clitest.Route{Tool: "slicer", Args: []string{"relay-run", "stats"}, Prefix: true, File: filepath.Join("..", "..", "testdata", "cli", "slicer", "relay-run-stats-empty.json")})
	cfg := old.cfg
	deps := *cfg.Engine
	deps.GitBin = fake.Bin("git")
	cfg.Engine = &deps
	cfg.Source = &landingSource{git: fake.Bin("git")}
	d := New(cfg)
	t.Cleanup(d.cache.Close)
	t.Cleanup(d.closeRuns)
	return d, store, p, fake
}

// setGitBin and setMerged write the manager's state under its lock: the cache
// of a live daemon reads both from its own goroutines.
func setGitBin(d *Daemon, bin string) {
	d.runs.mu.Lock()
	defer d.runs.mu.Unlock()
	d.runs.deps.GitBin = bin
}
func setMerged(d *Daemon, id string, merged *bool) {
	d.runs.mu.Lock()
	defer d.runs.mu.Unlock()
	d.runs.merged[id] = merged
}

// commitAt is the time committedRun records on the run's commit.
var commitAt = time.Date(2026, 11, 17, 15, 0, 0, 0, time.UTC)

func committedRun(t *testing.T, store *runrec.Store, p registry.Project, id, state string) {
	t.Helper()
	_, e := store.Create(runrec.Record{
		ID: id, Project: p.Name, Item: "S63", State: state, Branch: "s63", Worktree: p.Path + "/.worktrees/s63",
		Commit: &runrec.Commit{SHA: "c1", At: commitAt},
	})
	if e != nil {
		t.Fatal(e)
	}
}
func refreshHead(t *testing.T, d *Daemon, p registry.Project) {
	t.Helper()
	if e := d.cache.Refresh(context.Background(), p, source.Head); e != nil {
		t.Fatal(e)
	}
}
func mergeCalls(f *clitest.Fake) int {
	n := 0
	for _, c := range f.CallsTo("git") {
		if len(c.Args) > 2 && c.Args[2] == "merge-base" {
			n++
		}
	}
	return n
}
func TestMergeCheckRunsOnlyWhenHeadChanged(t *testing.T) {
	d, s, p, f := landingDaemon(t, 0, "")
	committedRun(t, s, p, "run", "committed")
	for i, want := range []int{1, 1, 2, 2} {
		refreshHead(t, d, p)
		if n := mergeCalls(f); n != want {
			t.Fatalf("refresh %d merge checks=%d, want %d", i, n, want)
		}
	}
}
func TestLandedIsTrueOnlyForAMergedBranch(t *testing.T) {
	for _, exit := range []int{0, 1, 2} {
		t.Run(fmt.Sprint(exit), func(t *testing.T) {
			d, s, p, _ := landingDaemon(t, exit, "")
			committedRun(t, s, p, "run", "committed")
			refreshHead(t, d, p)
			r := d.engineRuns(p.Name)[0]
			if exit == 2 {
				if r.Merged != nil {
					t.Fatal("git error must leave merge state unknown")
				}
				return
			}
			if r.Merged == nil || *r.Merged != (exit == 0) {
				t.Fatalf("merged=%v, exit=%d", r.Merged, exit)
			}
		})
	}
}
func TestMergedBranchIsOfferedNotRemoved(t *testing.T) {
	d, s, p, f := landingDaemon(t, 0, "")
	committedRun(t, s, p, "run", "committed")
	refreshHead(t, d, p)
	r := d.engineRuns(p.Name)[0]
	if r.Merged == nil || !*r.Merged {
		t.Fatal("merged cleanup offer missing")
	}
	for _, c := range f.CallsTo("git") {
		if c.Args[2] != "rev-parse" && c.Args[2] != "merge-base" {
			t.Fatalf("unconfirmed write: %v", c)
		}
	}
	if _, e := s.Open("run"); e != nil {
		t.Fatal(e)
	}
}

// specCheckDirOfCommittedRun gives a committed run's item (S63) a stored spec
// check and a remembered entry, as a spec check of that item left them.
func specCheckDirOfCommittedRun(t *testing.T, d *Daemon, p registry.Project) string {
	t.Helper()
	dir := d.specDir(p.Name, "S63")
	if err := writeSpecJSON(filepath.Join(dir, "answers.json"), storedSpecAnswers{Fingerprint: "f", Decisions: "d"}); err != nil {
		t.Fatal(err)
	}
	// Every file the helper writes is dated before the run's commit, so an
	// existing removal test still sees an old spec check (S402).
	dateSpecFiles(t, dir, commitAt.Add(-time.Hour))
	rememberSpecEntry(d, p)
	return dir
}

// dateSpecFiles sets the modification time of every file under dir.
func dateSpecFiles(t *testing.T, dir string, at time.Time) {
	t.Helper()
	err := filepath.WalkDir(dir, func(path string, ent os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if ent.IsDir() {
			return nil
		}
		return os.Chtimes(path, at, at)
	})
	if err != nil {
		t.Fatal(err)
	}
}

func rememberSpecEntry(d *Daemon, p registry.Project) {
	d.runs.mu.Lock()
	d.runs.specs[specKey(p.Name, "S63")] = specEntry{fingerprint: "f", ready: true, decisions: "d"}
	d.runs.mu.Unlock()
}
func specCheckState(d *Daemon, p registry.Project, dir string) (dirKept, entryKept bool) {
	_, err := os.Stat(dir)
	d.runs.mu.Lock()
	defer d.runs.mu.Unlock()
	_, entryKept = d.runs.specs[specKey(p.Name, "S63")]
	return err == nil, entryKept
}

// A run stopped after commit never lands through ork: the owner merges its
// branch. The merge check finds that out and drops the item's spec-check
// directory then (S229, *proposed*).
func TestMergedCommitStoppedRunDropsItsSpecCheckDir(t *testing.T) {
	d, s, p, _ := landingDaemon(t, 0, "")
	committedRun(t, s, p, "run", "committed")
	dir := specCheckDirOfCommittedRun(t, d, p)
	refreshHead(t, d, p)
	if dirKept, entryKept := specCheckState(d, p, dir); dirKept || entryKept {
		t.Errorf("after the merge was found: directory kept %v, entry kept %v; want both gone", dirKept, entryKept)
	}
	// Only the pass that finds the merge removes: a later HEAD check that
	// finds it merged again leaves a directory made since.
	dir = specCheckDirOfCommittedRun(t, d, p)
	refreshHead(t, d, p) // the same HEAD: no check
	refreshHead(t, d, p) // a new HEAD: the branch is found merged again
	if dirKept, _ := specCheckState(d, p, dir); !dirKept {
		t.Error("a merge that was already known removed a directory made later")
	}
}

// Not merged, and merge state unknown (a git error), remove nothing.
func TestUnmergedOrUnknownCommitStoppedRunKeepsItsSpecCheckDir(t *testing.T) {
	for _, exit := range []int{1, 2} {
		t.Run(fmt.Sprint(exit), func(t *testing.T) {
			d, s, p, _ := landingDaemon(t, exit, "")
			committedRun(t, s, p, "run", "committed")
			dir := specCheckDirOfCommittedRun(t, d, p)
			refreshHead(t, d, p)
			if dirKept, entryKept := specCheckState(d, p, dir); !dirKept || !entryKept {
				t.Errorf("exit %d: directory kept %v, entry kept %v; want both kept", exit, dirKept, entryKept)
			}
		})
	}
}

// A spec check dated after the merged run's commit stays, including on a new
// daemon whose merge memory is empty (S402).
func TestMergedSpecCleanupKeepsALaterSpecCheckAfterARestart(t *testing.T) {
	d, s, p, _ := landingDaemon(t, 0, "")
	committedRun(t, s, p, "run", "committed")
	dir := specCheckDirOfCommittedRun(t, d, p)
	dateSpecFiles(t, dir, commitAt.Add(time.Hour))
	refreshHead(t, d, p)
	if dirKept, entryKept := specCheckState(d, p, dir); !dirKept || !entryKept {
		t.Fatalf("first daemon: directory kept %v, entry kept %v; want both kept", dirKept, entryKept)
	}
	d2 := New(d.cfg)
	t.Cleanup(d2.cache.Close)
	t.Cleanup(d2.closeRuns)
	rememberSpecEntry(d2, p)
	refreshHead(t, d2, p)
	if dirKept, entryKept := specCheckState(d2, p, dir); !dirKept || !entryKept {
		t.Fatalf("restart: directory kept %v, entry kept %v; want both kept", dirKept, entryKept)
	}
}

// A newer spec check written after a git error stays when a later pass finds
// the merge again (S402). The first pass still removes an older check.
func TestMergedSpecCleanupKeepsALaterSpecCheckAfterAGitError(t *testing.T) {
	d, s, p, _ := landingDaemon(t, 0, "")
	committedRun(t, s, p, "run", "committed")
	dir := specCheckDirOfCommittedRun(t, d, p)
	mergeErrorGit(t, d, p, clitest.Reply{Exit: 0}, clitest.Reply{Exit: 2}, clitest.Reply{Exit: 0})
	refreshHead(t, d, p)
	if dirKept, entryKept := specCheckState(d, p, dir); dirKept || entryKept {
		t.Fatalf("first pass: directory kept %v, entry kept %v; want both gone", dirKept, entryKept)
	}
	dir = specCheckDirOfCommittedRun(t, d, p)
	dateSpecFiles(t, dir, commitAt.Add(time.Hour))
	refreshHead(t, d, p)
	if dirKept, entryKept := specCheckState(d, p, dir); !dirKept || !entryKept {
		t.Fatalf("git error: directory kept %v, entry kept %v; want both kept", dirKept, entryKept)
	}
	refreshHead(t, d, p)
	if dirKept, entryKept := specCheckState(d, p, dir); !dirKept || !entryKept {
		t.Fatalf("third pass: directory kept %v, entry kept %v; want both kept", dirKept, entryKept)
	}
}

// A branch first seen unmerged, then merged, removes its older spec check once.
func TestMergedSpecCleanupOnAFalseToTrueTransition(t *testing.T) {
	d, s, p, _ := landingDaemon(t, 1, "")
	committedRun(t, s, p, "run", "committed")
	dir := specCheckDirOfCommittedRun(t, d, p)
	mergeErrorGit(t, d, p, clitest.Reply{Exit: 1}, clitest.Reply{Exit: 0})
	refreshHead(t, d, p)
	if dirKept, entryKept := specCheckState(d, p, dir); !dirKept || !entryKept {
		t.Fatalf("not merged: directory kept %v, entry kept %v; want both kept", dirKept, entryKept)
	}
	refreshHead(t, d, p)
	if dirKept, entryKept := specCheckState(d, p, dir); dirKept || entryKept {
		t.Fatalf("merged: directory kept %v, entry kept %v; want both gone", dirKept, entryKept)
	}
}

// A run cleaned while git ran is not newly merged, so its spec check stays.
// The directory is older than the commit, so only that skip keeps it (S402).
// There is no earlier HEAD refresh: that pass would itself be the finding pass
// and would remove this directory before the in-flight one.
func TestMergedSpecCleanupSkipsARunCleanedWhileGitRan(t *testing.T) {
	d, s, p, _ := landingDaemon(t, 0, "")
	committedRun(t, s, p, "run", "committed")
	dir := specCheckDirOfCommittedRun(t, d, p)
	blockDir, release := blockedGit(t, d)
	pass := make(chan struct{})
	go func() { d.checkMerged(context.Background(), p, "changed"); close(pass) }()
	waitFor(t, "the merge check started", func() bool {
		_, err := os.Stat(filepath.Join(blockDir, "started"))
		return err == nil
	})
	if err := d.markCleaned("run"); err != nil {
		t.Fatal(err)
	}
	release()
	<-pass
	if dirKept, entryKept := specCheckState(d, p, dir); !dirKept || !entryKept {
		t.Fatalf("cleaned while git ran: directory kept %v, entry kept %v; want both kept", dirKept, entryKept)
	}
}

// A committed run with no commit time is not a signal to remove the spec check.
func TestMergedSpecCleanupNeedsACommitTime(t *testing.T) {
	d, s, p, _ := landingDaemon(t, 0, "")
	if _, err := s.Create(runrec.Record{
		ID: "run", Project: p.Name, Item: "S63", State: runrec.StateCommitted,
		Branch: "s63", Worktree: p.Path + "/.worktrees/s63",
	}); err != nil {
		t.Fatal(err)
	}
	dir := specCheckDirOfCommittedRun(t, d, p)
	refreshHead(t, d, p)
	if dirKept, entryKept := specCheckState(d, p, dir); !dirKept || !entryKept {
		t.Fatalf("no commit time: directory kept %v, entry kept %v; want both kept", dirKept, entryKept)
	}
}

// The merge check takes specStateMu, never the role's specMu, so a spec check
// that is running does not hold up the cache's refresh.
func TestMergeCheckSpecCleanupDoesNotWaitForSpecMu(t *testing.T) {
	d, s, p, _ := landingDaemon(t, 0, "")
	committedRun(t, s, p, "run", "committed")
	dir := specCheckDirOfCommittedRun(t, d, p)
	assertSpecMuDoesNotBlock(t, d, func() error { return d.cache.Refresh(context.Background(), p, source.Head) })
	if dirKept, _ := specCheckState(d, p, dir); dirKept {
		t.Error("the directory was not removed")
	}
}

func cleanupRequest(d *Daemon) error {
	_, e := d.handle(context.Background(), "run.cleanup", json.RawMessage(`{"run":"run"}`))
	return e
}
func TestCleanupRemovesWorktreeThenBranch(t *testing.T) {
	d, s, p, f := landingDaemon(t, 0, "")
	committedRun(t, s, p, "run", "committed")
	refreshHead(t, d, p)
	before := len(f.CallsTo("git"))
	if e := cleanupRequest(d); e != nil {
		t.Fatal(e)
	}
	got := f.CallsTo("git")[before:]
	want := []clitest.Call{{Tool: "git", Args: []string{"-C", p.Path, "worktree", "remove", p.Path + "/.worktrees/s63"}}, {Tool: "git", Args: []string{"-C", p.Path, "branch", "-d", "s63"}}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("cleanup calls=%v, want %v", got, want)
	}
}
func TestCleanupRefusesUnmergedOrActiveRuns(t *testing.T) {
	for _, state := range []string{"committed", "implement", "stopped"} {
		t.Run(state, func(t *testing.T) {
			d, s, p, f := landingDaemon(t, 1, "")
			committedRun(t, s, p, "run", state)
			refreshHead(t, d, p)
			before := len(f.CallsTo("git"))
			e := cleanupRequest(d)
			wire, ok := e.(*ipc.Error)
			if !ok || wire.Code != CodeBadParams {
				t.Fatalf("error=%v, want bad_params", e)
			}
			if len(f.CallsTo("git")) != before {
				t.Fatal("refused cleanup ran git")
			}
		})
	}
}
func TestCleanupSurfacesGitErrorVerbatim(t *testing.T) {
	const message = "error: branch is checked out elsewhere\n"
	d, s, p, _ := landingDaemon(t, 0, message)
	committedRun(t, s, p, "run", "committed")
	refreshHead(t, d, p)
	if e := cleanupRequest(d); e == nil || e.Error() != message {
		t.Fatalf("error=%q, want %q", e, message)
	}
	if _, e := s.Open("run"); e != nil {
		t.Fatal("failed cleanup lost run record", e)
	}
}

// agedRuns dates the store's next writes past the retention age (adj 1050), so
// pruning may remove those runs. The returned func restores the real clock.
func agedRuns(s *runrec.Store) func() {
	s.Now = func() time.Time { return time.Now().Add(-keepRunsFor - time.Hour) }
	return func() { s.Now = nil }
}

func TestPruneNeverRemovesUnlandedOrActiveRuns(t *testing.T) {
	d, s, p, _ := landingDaemon(t, 1, "")
	now := agedRuns(s)
	committedRun(t, s, p, "active", "implement")
	for i := 0; i < 102; i++ {
		committedRun(t, s, p, fmt.Sprintf("run%03d", i), "committed")
	}
	now()
	refreshHead(t, d, p)
	all, e := s.List()
	if e != nil || len(all) != 103 {
		t.Fatalf("unlanded/active runs pruned: count=%d err=%v", len(all), e)
	}
}
func TestPruneAfterMergeCheckKeepsLatestHundred(t *testing.T) {
	d, s, p, _ := landingDaemon(t, 0, "")
	now := agedRuns(s)
	for i := 0; i < 102; i++ {
		committedRun(t, s, p, fmt.Sprintf("run%03d", i), "committed")
	}
	now()
	refreshHead(t, d, p)
	all, e := s.List()
	if e != nil || len(all) != 100 {
		t.Fatalf("finished runs=%d err=%v, want 100", len(all), e)
	}
	if all[0].Snapshot().ID != "run002" {
		t.Fatal("did not prune oldest runs")
	}
}

// Beside the latest 100, retention keeps every finished run updated in the
// last 8 days (adj 1050).
func TestPruneKeepsFinishedRunsOfTheLastEightDays(t *testing.T) {
	d, s, p, _ := landingDaemon(t, 0, "")
	for i := 0; i < 102; i++ {
		committedRun(t, s, p, fmt.Sprintf("run%03d", i), "committed")
	}
	s.Now = func() time.Time { return time.Now().Add(8*24*time.Hour - time.Hour) }
	refreshHead(t, d, p)
	all, err := s.List()
	if err != nil || len(all) != 102 {
		t.Fatalf("runs updated within 8 days: kept=%d err=%v, want 102", len(all), err)
	}
	s.Now = func() time.Time { return time.Now().Add(8*24*time.Hour + time.Hour) }
	d.runs.mu.Lock()
	d.pruneRunsLocked()
	d.runs.mu.Unlock()
	all, err = s.List()
	if err != nil || len(all) != 100 {
		t.Fatalf("runs older than 8 days: kept=%d err=%v, want 100", len(all), err)
	}
}

func TestRefreshReadsOnlyHeadPerProject(t *testing.T) {
	d, s, p, f := landingDaemon(t, 0, "")
	committedRun(t, s, p, "run", "committed")
	refreshHead(t, d, p)
	before := len(f.CallsTo("git"))
	if _, err := d.refresh(context.Background(), RefreshParams{Project: p.Name}); err != nil {
		t.Fatal(err)
	}
	got := f.CallsTo("git")[before:]
	want := []clitest.Call{{Tool: "git", Args: []string{"-C", p.Path, "rev-parse", "HEAD"}}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("unchanged refresh git calls=%v, want %v", got, want)
	}
}
func TestPruneAfterRecoveryKeepsUnknownBranches(t *testing.T) {
	d, s, p, _ := landingDaemon(t, 0, "")
	now := agedRuns(s)
	for i := 0; i < 102; i++ {
		committedRun(t, s, p, fmt.Sprintf("run%03d", i), "committed")
	}
	now()
	if err := d.recoverRuns(context.Background()); err != nil {
		t.Fatal(err)
	}
	all, err := s.List()
	if err != nil || len(all) != 102 {
		t.Fatalf("unknown branches after recovery=%d err=%v", len(all), err)
	}
}
func TestMergeDetectionScopesCommittedRunsToProject(t *testing.T) {
	d, s, p, f := landingDaemon(t, 0, "")
	committedRun(t, s, p, "run", "committed")
	committedRun(t, s, p, "active", "implement")
	other := registry.Project{Name: "other", Path: p.Path + "/other"}
	committedRun(t, s, other, "other", "committed")
	refreshHead(t, d, p)
	if mergeCalls(f) != 1 {
		t.Fatalf("merge checks=%d, want one committed run in this project", mergeCalls(f))
	}
	r := d.engineRuns(p.Name)[0]
	if r.Worktree != p.Path+"/.worktrees/s63" {
		t.Fatalf("worktree missing from display: %+v", r)
	}
	if d.engineRuns(other.Name)[0].Merged != nil {
		t.Fatal("other project merge state changed")
	}
}
func TestCleanupStopsAfterWorktreeError(t *testing.T) {
	d, s, p, _ := landingDaemon(t, 0, "")
	committedRun(t, s, p, "run", "committed")
	refreshHead(t, d, p)
	const message = "fatal: worktree contains modified files\n"
	fake := clitest.Install(t, clitest.Route{Tool: "git", Args: []string{"-C", p.Path, "worktree", "remove", p.Path + "/.worktrees/s63"}, Exit: 128, Stderr: message})
	setGitBin(d, fake.Bin("git"))
	if err := cleanupRequest(d); err == nil || err.Error() != message {
		t.Fatalf("error=%q, want %q", err, message)
	}
	if len(fake.CallsTo("git")) != 1 {
		t.Fatalf("cleanup continued after worktree error: %v", fake.CallsTo("git"))
	}
	if _, err := s.Open("run"); err != nil {
		t.Fatal(err)
	}
}

// blockedGitMain runs only in a fake git helper process, before clitest.Main.
func blockedGitMain() {
	if filepath.Base(os.Args[0]) != "blocked-git" {
		return
	}
	dir := os.Getenv("ORK_BLOCKED_GIT")
	if err := os.WriteFile(filepath.Join(dir, "started"), []byte("started"), 0600); err != nil {
		os.Exit(2)
	}
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		if _, err := os.Stat(filepath.Join(dir, "release")); err == nil {
			os.Exit(0)
		}
		time.Sleep(5 * time.Millisecond)
	}
	os.Exit(2)
}
func blockedGit(t *testing.T, d *Daemon) (string, func()) {
	t.Helper()
	dir := t.TempDir()
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	bin := filepath.Join(dir, "blocked-git")
	if err := os.Symlink(exe, bin); err != nil {
		t.Fatal(err)
	}
	t.Setenv("ORK_BLOCKED_GIT", dir)
	setGitBin(d, bin)
	release := func() {
		if err := os.WriteFile(filepath.Join(dir, "release"), nil, 0600); err != nil {
			t.Error(err)
		}
	}
	t.Cleanup(release)
	return dir, release
}
func TestLandingGitDoesNotBlockSnapshots(t *testing.T) {
	for _, operation := range []string{"detect", "cleanup"} {
		t.Run(operation, func(t *testing.T) {
			d, s, p, _ := landingDaemon(t, 0, "")
			committedRun(t, s, p, "run", "committed")
			if operation == "cleanup" {
				refreshHead(t, d, p)
			}
			dir, release := blockedGit(t, d)
			done := make(chan error, 1)
			go func() {
				if operation == "cleanup" {
					done <- cleanupRequest(d)
				} else {
					d.checkMerged(context.Background(), p, "changed")
					done <- nil
				}
			}()
			defer func() {
				release()
				if err := <-done; err != nil {
					t.Error(err)
				}
			}()
			waitFor(t, "blocked git started", func() bool { _, err := os.Stat(filepath.Join(dir, "started")); return err == nil })
			snapshots := make(chan struct{})
			go func() { d.engineRuns(p.Name); close(snapshots) }()
			select {
			case <-snapshots:
			case <-time.After(300 * time.Millisecond):
				release()
				<-snapshots
				t.Error("snapshot blocked behind git")
			}
		})
	}
}
func TestConcurrentCleanupIsRefused(t *testing.T) {
	d, s, p, _ := landingDaemon(t, 0, "")
	committedRun(t, s, p, "run", "committed")
	refreshHead(t, d, p)
	dir, release := blockedGit(t, d)
	first := make(chan error, 1)
	go func() { first <- cleanupRequest(d) }()
	defer func() {
		release()
		if err := <-first; err != nil {
			t.Error(err)
		}
	}()
	waitFor(t, "cleanup started", func() bool { _, err := os.Stat(filepath.Join(dir, "started")); return err == nil })
	second := make(chan error, 1)
	go func() { second <- cleanupRequest(d) }()
	select {
	case err := <-second:
		if err == nil {
			t.Error("concurrent cleanup was accepted")
		}
	case <-time.After(300 * time.Millisecond):
		release()
		<-second
		t.Error("concurrent cleanup waited for git instead of being refused")
	}
}
func TestLandingRefusesOptionLikeArguments(t *testing.T) {
	for _, field := range []string{"branch", "worktree"} {
		t.Run(field, func(t *testing.T) {
			d, s, p, f := landingDaemon(t, 0, "")
			committedRun(t, s, p, "run", "committed")
			run, err := s.Open("run")
			if err != nil {
				t.Fatal(err)
			}
			if err := run.Update(func(r *runrec.Record) {
				if field == "branch" {
					r.Branch = "--help"
				} else {
					r.Worktree = "--force"
				}
			}); err != nil {
				t.Fatal(err)
			}
			merged, err := d.landed(context.Background(), p, run.Snapshot())
			if err != nil || merged != nil || len(f.CallsTo("git")) != 0 {
				t.Errorf("unsafe detection: merged=%v err=%v calls=%v", merged, err, f.CallsTo("git"))
			}
			yes := true
			setMerged(d, "run", &yes)
			before := len(f.CallsTo("git"))
			err = cleanupRequest(d)
			wire, ok := err.(*ipc.Error)
			if !ok || wire.Code != CodeBadParams {
				t.Errorf("cleanup error=%v, want bad_params", err)
			}
			if len(f.CallsTo("git")) != before {
				t.Error("unsafe cleanup ran git")
			}
		})
	}
}
func TestCleanupRefusesUnknownMergeState(t *testing.T) {
	d, s, p, f := landingDaemon(t, 0, "")
	committedRun(t, s, p, "run", "committed")
	err := cleanupRequest(d)
	wire, ok := err.(*ipc.Error)
	if !ok || wire.Code != CodeBadParams || len(f.CallsTo("git")) != 0 {
		t.Fatalf("unknown cleanup: %v calls=%v", err, f.CallsTo("git"))
	}
}
func TestPruneMergedRunsKeepsActiveRun(t *testing.T) {
	d, s, p, _ := landingDaemon(t, 0, "")
	now := agedRuns(s)
	committedRun(t, s, p, "active", "implement")
	yes := true
	setMerged(d, "active", &yes)
	for i := 0; i < 102; i++ {
		committedRun(t, s, p, fmt.Sprintf("run%03d", i), "committed")
	}
	now()
	refreshHead(t, d, p)
	if _, err := s.Open("active"); err != nil {
		t.Fatalf("active run removed: %v", err)
	}
	all, err := s.List()
	if err != nil || len(all) != 101 {
		t.Fatalf("retained=%d err=%v, want active plus 100", len(all), err)
	}
}

func landedRun(t *testing.T, store *runrec.Store, p registry.Project, id, reason string) {
	t.Helper()
	_, e := store.Create(runrec.Record{ID: id, Project: p.Name, Item: "S63", State: runrec.StateCommitted, Branch: "s63", Worktree: p.Path + "/.worktrees/s63",
		LandedAt: time.Date(2026, 10, 26, 12, 0, 0, 0, time.UTC), Reason: reason})
	if e != nil {
		t.Fatal(e)
	}
}

// A run that ork landed says so on the wire; one whose cleanup failed carries
// the reason, and a committed run that ork did not land says neither (S119).
func TestLandedRunsAreMarkedOnTheWire(t *testing.T) {
	d, s, p, _ := landingDaemon(t, 0, "")
	committedRun(t, s, p, "plain", "committed")
	landedRun(t, s, p, "clean", "")
	landedRun(t, s, p, "dirty", "landed; cleanup failed at git worktree remove X: locked")
	got := map[string]source.EngineRun{}
	for _, r := range d.engineRuns(p.Name) {
		got[r.ID] = r
	}
	if r := got["plain"]; r.Landed || r.CleanupFailed != "" {
		t.Errorf("plain committed run: %+v", r)
	}
	if r := got["clean"]; !r.Landed || r.CleanupFailed != "" {
		t.Errorf("landed run: %+v", r)
	}
	if r := got["dirty"]; !r.Landed || r.CleanupFailed != "landed; cleanup failed at git worktree remove X: locked" {
		t.Errorf("landed run with a failed cleanup: %+v", r)
	}
	wire, _ := json.Marshal(got["dirty"])
	if !strings.Contains(string(wire), `"landed":true`) || !strings.Contains(string(wire), `"cleanup_failed":`) {
		t.Errorf("wire: %s", wire)
	}
}

// The cleanup key that removes what a failed landing cleanup left behind
// also clears the reason, so the row leaves Ready to land.
func TestCleanupClearsTheReasonOfALandedRun(t *testing.T) {
	d, s, p, _ := landingDaemon(t, 0, "")
	landedRun(t, s, p, "run", "landed; cleanup failed at git worktree remove X: locked")
	refreshHead(t, d, p)
	if e := cleanupRequest(d); e != nil {
		t.Fatal(e)
	}
	r, e := s.Open("run")
	if e != nil {
		t.Fatal(e)
	}
	if rec := r.Snapshot(); rec.Reason != "" || rec.LandedAt.IsZero() {
		t.Errorf("reason %q, landed at %v", rec.Reason, rec.LandedAt)
	}
	for _, row := range d.engineRuns(p.Name) {
		if row.CleanupFailed != "" {
			t.Errorf("the wire still says the cleanup failed: %+v", row)
		}
	}
}

func runRecord(t *testing.T, s *runrec.Store, id string) runrec.Record {
	t.Helper()
	r, err := s.Open(id)
	if err != nil {
		t.Fatal(err)
	}
	return r.Snapshot()
}

// A successful cleanup marks the record cleaned: the wire says so, so Ready
// hides the row, and a second cleanup is refused with a reason and no git
// (S95). The run was not landed by ork (the S31 case: slicer land, then c), so
// LandedAt cannot be what marks it.
func TestCleanupMarksTheRunCleaned(t *testing.T) {
	d, s, p, f := landingDaemon(t, 0, "")
	committedRun(t, s, p, "run", "committed")
	refreshHead(t, d, p)
	if r := d.engineRuns(p.Name)[0]; r.Cleaned {
		t.Fatalf("cleaned before the cleanup: %+v", r)
	}
	if err := cleanupRequest(d); err != nil {
		t.Fatal(err)
	}
	if rec := runRecord(t, s, "run"); rec.CleanedAt.IsZero() || !rec.LandedAt.IsZero() || rec.State != runrec.StateCommitted {
		t.Errorf("cleaned at %v, landed at %v, state %s", rec.CleanedAt, rec.LandedAt, rec.State)
	}
	row := d.engineRuns(p.Name)[0]
	if !row.Cleaned {
		t.Errorf("the wire does not say cleaned: %+v", row)
	}
	if wire, _ := json.Marshal(row); !strings.Contains(string(wire), `"cleaned":true`) {
		t.Errorf("wire: %s", wire)
	}
	before := len(f.CallsTo("git"))
	err := cleanupRequest(d)
	wire, ok := err.(*ipc.Error)
	if !ok || wire.Code != CodeBadParams || !strings.Contains(wire.Message, "already cleaned") {
		t.Errorf("second cleanup: %v, want bad_params that says already cleaned", err)
	}
	if len(f.CallsTo("git")) != before {
		t.Errorf("the refused cleanup ran git: %v", f.CallsTo("git")[before:])
	}
}

// A run that ork landed with a clean cleanup is cleaned too: its branch is gone
// and there is nothing for the cleanup key to do.
func TestALandedRunWithACleanCleanupIsCleaned(t *testing.T) {
	d, s, p, f := landingDaemon(t, 0, "")
	landedRun(t, s, p, "run", "")
	if r := d.engineRuns(p.Name)[0]; !r.Cleaned || !r.Landed {
		t.Errorf("landed run: %+v", r)
	}
	if err := cleanupRequest(d); err == nil || len(f.CallsTo("git")) != 0 {
		t.Errorf("cleanup of a cleaned run: %v, git %v", err, f.CallsTo("git"))
	}
	// Its branch is gone, so the merge check must not read it again.
	refreshHead(t, d, p)
	if mergeCalls(f) != 0 {
		t.Errorf("merge checks=%d for a cleaned run", mergeCalls(f))
	}
	if r := d.engineRuns(p.Name)[0]; r.Merged != nil {
		t.Errorf("merged %v for a cleaned run", *r.Merged)
	}
}

// A cleanup that removed the worktree and then failed at branch -d leaves the
// worktree path gone. The retry must not run worktree remove again, which fails
// with "is not a working tree"; it runs branch -d.
func TestCleanupRetryAfterHalfDone(t *testing.T) {
	d, s, p, _ := landingDaemon(t, 0, "error: the branch is checked out\n")
	committedRun(t, s, p, "run", "committed")
	refreshHead(t, d, p)
	err := cleanupRequest(d)
	if err == nil || !strings.Contains(err.Error(), "checked out") {
		t.Fatalf("first cleanup: %v", err)
	}
	if rec := runRecord(t, s, "run"); !rec.CleanedAt.IsZero() {
		t.Fatal("a half-done cleanup marked the run cleaned")
	}
	// The fake git cannot remove a directory; do what git worktree remove did.
	if err := os.RemoveAll(p.Path + "/.worktrees/s63"); err != nil {
		t.Fatal(err)
	}
	// The retry fakes no worktree remove: a call to it exits 97 and fails.
	retry := clitest.Install(t, clitest.Route{Tool: "git", Args: []string{"-C", p.Path, "branch", "-d", "s63"}})
	setGitBin(d, retry.Bin("git"))
	if err := cleanupRequest(d); err != nil {
		t.Fatalf("retry: %v", err)
	}
	want := []clitest.Call{{Tool: "git", Args: []string{"-C", p.Path, "branch", "-d", "s63"}}}
	if got := retry.CallsTo("git"); !reflect.DeepEqual(got, want) {
		t.Errorf("retry calls=%v, want %v", got, want)
	}
	if rec := runRecord(t, s, "run"); rec.CleanedAt.IsZero() {
		t.Error("the retry did not mark the run cleaned")
	}
}

func TestCleanupRetryOfLandedRunAfterHalfDone(t *testing.T) {
	d, s, p, _ := landingDaemon(t, 0, "error: the branch is checked out\n")
	landedRun(t, s, p, "run", "landed; cleanup failed at git branch -d s63: checked out")
	refreshHead(t, d, p)
	if err := os.RemoveAll(p.Path + "/.worktrees/s63"); err != nil {
		t.Fatal(err)
	}
	retry := clitest.Install(t, clitest.Route{Tool: "git", Args: []string{"-C", p.Path, "branch", "-d", "s63"}})
	setGitBin(d, retry.Bin("git"))
	if err := cleanupRequest(d); err != nil {
		t.Fatalf("retry of landed cleanup: %v", err)
	}
	want := []clitest.Call{{Tool: "git", Args: []string{"-C", p.Path, "branch", "-d", "s63"}}}
	if got := retry.CallsTo("git"); !reflect.DeepEqual(got, want) {
		t.Errorf("retry calls=%v, want %v", got, want)
	}
	if rec := runRecord(t, s, "run"); !rec.Cleaned() || rec.Reason != "" || rec.LandedAt.IsZero() {
		t.Errorf("landed cleanup did not finish: %+v", rec)
	}
	if row := d.engineRuns(p.Name)[0]; !row.Cleaned || row.CleanupFailed != "" {
		t.Errorf("landed cleanup is still offered: %+v", row)
	}
}

// While a merge check runs, the previous merged value stays on the wire and
// the cleanup key still works for a run whose value is known.
func TestMergedValueSurvivesAPass(t *testing.T) {
	d, s, p, _ := landingDaemon(t, 0, "")
	committedRun(t, s, p, "run", "committed")
	refreshHead(t, d, p)
	if r := d.engineRuns(p.Name)[0]; r.Merged == nil || !*r.Merged {
		t.Fatalf("merged before the pass: %+v", r.Merged)
	}
	dir, release := blockedGit(t, d)
	pass := make(chan struct{})
	go func() { d.checkMerged(context.Background(), p, "changed"); close(pass) }()
	waitFor(t, "the merge check started", func() bool { _, err := os.Stat(filepath.Join(dir, "started")); return err == nil })
	if r := d.engineRuns(p.Name)[0]; r.Merged == nil || !*r.Merged {
		t.Errorf("the pass cleared the merged value: %v", r.Merged)
	}
	cleanup := make(chan error, 1)
	go func() { cleanup <- cleanupRequest(d) }()
	var early error
	select {
	case early = <-cleanup:
		if early == nil {
			early = errors.New("cleanup finished before git was released")
		}
		t.Errorf("cleanup during a pass returned at once: %v (a known value must not be refused)", early)
	case <-time.After(300 * time.Millisecond):
		// It is waiting on git, as an accepted cleanup does.
	}
	release()
	if early == nil {
		if err := <-cleanup; err != nil {
			t.Errorf("cleanup: %v", err)
		}
	}
	<-pass
}

// Retention counts a cleaned run as done with: it is pruned beyond the keep
// limit although its branch is gone and its merge state is not known.
func TestPruneRemovesACleanedFinishedRunBeyondTheKeepLimit(t *testing.T) {
	d, s, p, f := landingDaemon(t, 1, "")
	now := agedRuns(s)
	for i := 0; i < 102; i++ {
		id := fmt.Sprintf("run%03d", i)
		committedRun(t, s, p, id, "committed")
		r, err := s.Open(id)
		if err != nil {
			t.Fatal(err)
		}
		at := time.Date(2026, 10, 26, 12, 0, 0, 0, time.UTC)
		switch i {
		case 0, 50: // marked by the cleanup key
			err = r.Update(func(rec *runrec.Record) { rec.CleanedAt = at })
		case 1: // landed by ork with a clean cleanup
			err = r.Update(func(rec *runrec.Record) { rec.LandedAt = at })
		}
		if err != nil {
			t.Fatal(err)
		}
	}
	now()
	refreshHead(t, d, p)
	all, err := s.List()
	if err != nil || len(all) != 100 {
		t.Fatalf("finished runs=%d err=%v, want 100", len(all), err)
	}
	if all[0].Snapshot().ID != "run002" {
		t.Errorf("oldest kept run %s, want run002", all[0].Snapshot().ID)
	}
	// Only the two cleaned runs went: the 100 unmerged runs stay.
	if _, err := s.Open("run050"); err != nil {
		t.Errorf("a cleaned run inside the keep limit was removed: %v", err)
	}
	if n := mergeCalls(f); n != 99 {
		t.Errorf("merge checks=%d, want 99 (cleaned runs are not checked)", n)
	}
}

// staleRun is a run from before S95: committed, its branch and worktree
// gone, never marked cleaned. sha is the commit ork made on the slice branch;
// "none" records no commit at all.
func staleRun(t *testing.T, store *runrec.Store, p registry.Project, sha string) {
	t.Helper()
	rec := runrec.Record{ID: "run", Project: p.Name, Item: "S63", State: runrec.StateCommitted, Branch: "s63", Worktree: p.Path + "/.worktrees/s63"}
	if sha != "none" {
		rec.Commit = &runrec.Commit{SHA: sha, Title: "S63: work"}
	}
	if _, err := store.Create(rec); err != nil {
		t.Fatal(err)
	}
}

// staleGit fakes git for the merge pass of a run whose branch may be gone:
// the branch merge check fails as git does for a missing branch (exit 128),
// rev-parse says whether the branch still exists, and the commit check says
// whether the commit is in HEAD.
func staleGit(t *testing.T, d *Daemon, p registry.Project, branchExit, shaExit int) *clitest.Fake {
	t.Helper()
	// The fake routes are process-wide: the HEAD read of the cache needs its own.
	f := clitest.Install(t,
		clitest.Route{Tool: "git", Args: []string{"-C", p.Path, "rev-parse", "HEAD"}, Seq: []clitest.Reply{{Stdout: "h1"}, {Stdout: "h2"}, {Stdout: "h3"}}},
		clitest.Route{Tool: "git", Args: []string{"-C", p.Path, "merge-base", "--is-ancestor", "s63", "HEAD"}, Exit: 128},
		clitest.Route{Tool: "git", Args: []string{"-C", p.Path, "rev-parse", "--verify", "--quiet", "refs/heads/s63"}, Exit: branchExit},
		clitest.Route{Tool: "git", Args: []string{"-C", p.Path, "merge-base", "--is-ancestor", "abc123", "HEAD"}, Exit: shaExit},
		// An empty commit must not be asked about; if it were, git would say yes.
		clitest.Route{Tool: "git", Args: []string{"-C", p.Path, "merge-base", "--is-ancestor", "", "HEAD"}},
		clitest.Route{Tool: "git", Args: []string{"-C", p.Path, "merge-base", "--is-ancestor", "--x", "HEAD"}})
	setGitBin(d, f.Bin("git"))
	return f
}

// removeWorktree does what the old cleanup did to the run's worktree.
func removeWorktree(t *testing.T, p registry.Project) {
	t.Helper()
	if err := os.RemoveAll(p.Path + "/.worktrees/s63"); err != nil {
		t.Fatal(err)
	}
}

// A committed run whose branch and worktree are gone and whose commit is in
// HEAD is cleaned up already: it leaves Ready, is not offered the cleanup key, and git writes
// nothing (S153, owner decision 2026-10-26).
func TestStaleRunWithGoneBranchAndMergedCommitIsCleaned(t *testing.T) {
	d, s, p, _ := landingDaemon(t, 128, "")
	staleRun(t, s, p, "abc123")
	removeWorktree(t, p)
	f := staleGit(t, d, p, 1, 0)
	refreshHead(t, d, p)
	if rec := runRecord(t, s, "run"); rec.CleanedAt.IsZero() || !rec.Cleaned() || rec.State != runrec.StateCommitted {
		t.Errorf("the stale run is not marked cleaned: %+v", rec)
	}
	if row := d.engineRuns(p.Name)[0]; !row.Cleaned {
		t.Errorf("the wire does not say cleaned: %+v", row)
	}
	for _, c := range f.CallsTo("git") {
		if c.Args[2] != "merge-base" && c.Args[2] != "rev-parse" {
			t.Errorf("git wrote: %v", c)
		}
	}
	if err := cleanupRequest(d); err == nil || !strings.Contains(err.Error(), "already cleaned") {
		t.Errorf("cleanup of the stale run: %v, want already cleaned", err)
	}
}

// A run is left as it was unless its branch and worktree are gone and git can
// say whether the commit is in HEAD: one variable at a time. A gone branch
// whose commit is not in HEAD is the other outcome (S263, adj 205).
func TestStaleRunIsNotCleanedUnlessAllHold(t *testing.T) {
	for _, tc := range []struct {
		name                string
		sha                 string
		branchExit, shaExit int
		keepWorktree        bool
	}{
		{"the branch still exists", "abc123", 0, 0, false},
		{"the worktree is still there", "abc123", 1, 0, true},
		{"git fails reading the commit", "abc123", 1, 2, false},
		{"git fails reading the branch", "abc123", 2, 0, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			d, s, p, _ := landingDaemon(t, 128, "")
			staleRun(t, s, p, tc.sha)
			if !tc.keepWorktree {
				removeWorktree(t, p)
			}
			f := staleGit(t, d, p, tc.branchExit, tc.shaExit)
			refreshHead(t, d, p)
			if mergeCalls(f) == 0 {
				t.Fatal("the merge pass did not run")
			}
			if rec := runRecord(t, s, "run"); !rec.CleanedAt.IsZero() || rec.Cleaned() {
				t.Errorf("marked cleaned: %+v", rec)
			}
			if row := d.engineRuns(p.Name)[0]; row.Cleaned || row.Merged != nil {
				t.Errorf("row %+v, want not cleaned and merge state unknown", row)
			}
		})
	}
}

// A run whose branch and worktree are gone and whose work is not in HEAD has
// nothing left to merge or clean: it is marked cleaned with a reason, whatever
// commit is recorded. The state stays committed and no merge state is shown
// (S263, adj 204 and 205).
func TestGoneUnmergedBranchIsMarkedCleanedWithAReason(t *testing.T) {
	d, s, p, _ := landingDaemon(t, 128, "")
	staleRun(t, s, p, "abc123")
	removeWorktree(t, p)
	staleGit(t, d, p, 1, 1)
	refreshHead(t, d, p)
	rec := runRecord(t, s, "run")
	if rec.CleanedAt.IsZero() || !rec.Cleaned() || rec.State != runrec.StateCommitted {
		t.Errorf("the gone unmerged run is not marked cleaned: %+v", rec)
	}
	if !strings.Contains(rec.CleanedReason, "s63") || !strings.Contains(rec.CleanedReason, "not merged") {
		t.Errorf("cleaned reason %q does not name the branch and say not merged", rec.CleanedReason)
	}
	if rec.Reason != "" {
		t.Errorf("the reason of a landed run was used: %q", rec.Reason)
	}
	if row := d.engineRuns(p.Name)[0]; !row.Cleaned || row.Merged != nil {
		t.Errorf("row %+v, want cleaned and merge state unknown", row)
	}
}

// The recorded commit does not matter once the branch and worktree are gone
// (adj 205): a missing, empty or option-like commit is not asked about in git.
func TestGoneUnmergedRunIsCleanedWhateverTheCommit(t *testing.T) {
	for _, tc := range []struct{ name, sha string }{
		{"the commit is not in HEAD", "abc123"},
		{"no commit is recorded", "none"},
		{"the commit has no sha", ""},
		{"the commit looks like an option", "--x"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			d, s, p, _ := landingDaemon(t, 128, "")
			staleRun(t, s, p, tc.sha)
			removeWorktree(t, p)
			f := staleGit(t, d, p, 1, 1)
			refreshHead(t, d, p)
			if rec := runRecord(t, s, "run"); rec.CleanedAt.IsZero() || !strings.Contains(rec.CleanedReason, "not merged") {
				t.Errorf("not marked cleaned with a reason: %+v", rec)
			}
			for _, c := range f.CallsTo("git") {
				if len(c.Args) > 4 && c.Args[2] == "merge-base" && (c.Args[4] == "" || strings.HasPrefix(c.Args[4], "-")) {
					t.Errorf("git was asked about an unusable commit: %v", c)
				}
			}
		})
	}
}

// With the worktree still there the work may be unmerged and still wanted: the
// run is left as it was, and the error is logged once (S263, adj 205).
func TestGoneUnmergedRunWithTheWorktreeStillThereIsNotCleaned(t *testing.T) {
	d, s, p, _ := landingDaemon(t, 128, "")
	staleRun(t, s, p, "abc123")
	staleGit(t, d, p, 1, 1)
	out := captureRunErrors(t, func() { refreshHead(t, d, p); refreshHead(t, d, p) })
	if rec := runRecord(t, s, "run"); rec.Cleaned() || rec.CleanedReason != "" {
		t.Errorf("marked cleaned: %+v", rec)
	}
	if n := strings.Count(out, "merge detection run:"); n != 1 {
		t.Errorf("logged %d times, want once: %q", n, out)
	}
}

// The mark is a record write: git only reads (S153).
func TestGoneUnmergedMarkWritesNothingToGit(t *testing.T) {
	d, s, p, _ := landingDaemon(t, 128, "")
	staleRun(t, s, p, "abc123")
	removeWorktree(t, p)
	f := staleGit(t, d, p, 1, 1)
	refreshHead(t, d, p)
	if rec := runRecord(t, s, "run"); rec.CleanedAt.IsZero() {
		t.Fatalf("not marked cleaned: %+v", rec)
	}
	for _, c := range f.CallsTo("git") {
		if c.Args[2] != "merge-base" && c.Args[2] != "rev-parse" {
			t.Errorf("git wrote: %v", c)
		}
	}
}

// mergeErrorGit fakes git for a run whose branch exists and whose merge check
// answers with replies, one per pass; each pass sees a new HEAD.
func mergeErrorGit(t *testing.T, d *Daemon, p registry.Project, replies ...clitest.Reply) {
	t.Helper()
	f := clitest.Install(t,
		clitest.Route{Tool: "git", Args: []string{"-C", p.Path, "rev-parse", "HEAD"}, Seq: []clitest.Reply{{Stdout: "h1"}, {Stdout: "h2"}, {Stdout: "h3"}, {Stdout: "h4"}}},
		clitest.Route{Tool: "git", Args: []string{"-C", p.Path, "merge-base", "--is-ancestor", "s63", "HEAD"}, Seq: replies},
		clitest.Route{Tool: "git", Args: []string{"-C", p.Path, "rev-parse", "--verify", "--quiet", "refs/heads/s63"}})
	setGitBin(d, f.Bin("git"))
}

func mergeErrorLines(out string) int { return strings.Count(out, "merge detection run:") }

// The same error for the same run is not printed on every HEAD change.
func TestMergeDetectionErrorIsLoggedOncePerRun(t *testing.T) {
	d, s, p, _ := landingDaemon(t, 128, "")
	committedRun(t, s, p, "run", "committed")
	mergeErrorGit(t, d, p, clitest.Reply{Exit: 128, Stderr: "fatal: bad object"})
	out := captureRunErrors(t, func() { refreshHead(t, d, p); refreshHead(t, d, p); refreshHead(t, d, p) })
	if n := mergeErrorLines(out); n != 1 {
		t.Errorf("logged %d lines, want 1: %q", n, out)
	}
	if !strings.Contains(out, "exit 128: fatal: bad object") {
		t.Errorf("the error text changed: %q", out)
	}
}

func TestMergeDetectionLogsAgainWhenTheErrorChanges(t *testing.T) {
	d, s, p, _ := landingDaemon(t, 128, "")
	committedRun(t, s, p, "run", "committed")
	mergeErrorGit(t, d, p, clitest.Reply{Exit: 128, Stderr: "fatal: first"}, clitest.Reply{Exit: 128, Stderr: "fatal: second"})
	out := captureRunErrors(t, func() { refreshHead(t, d, p); refreshHead(t, d, p) })
	if n := mergeErrorLines(out); n != 2 {
		t.Errorf("logged %d lines, want 2: %q", n, out)
	}
}

// A pass that works forgets the error, so the same failure later is news again.
func TestMergeDetectionLogsAgainAfterTheRunRecovers(t *testing.T) {
	d, s, p, _ := landingDaemon(t, 128, "")
	committedRun(t, s, p, "run", "committed")
	mergeErrorGit(t, d, p, clitest.Reply{Exit: 128, Stderr: "fatal: bad"}, clitest.Reply{Exit: 1}, clitest.Reply{Exit: 128, Stderr: "fatal: bad"})
	out := captureRunErrors(t, func() { refreshHead(t, d, p); refreshHead(t, d, p); refreshHead(t, d, p) })
	if n := mergeErrorLines(out); n != 2 {
		t.Errorf("logged %d lines, want 2: %q", n, out)
	}
}

// Two runs with the same error each log once: the memory is per run.
func TestMergeDetectionOnceIsPerRun(t *testing.T) {
	d, s, p, _ := landingDaemon(t, 128, "")
	committedRun(t, s, p, "run", "committed")
	committedRun(t, s, p, "run2", "committed")
	mergeErrorGit(t, d, p, clitest.Reply{Exit: 128, Stderr: "fatal: bad"})
	out := captureRunErrors(t, func() { refreshHead(t, d, p); refreshHead(t, d, p) })
	if n := strings.Count(out, "merge detection run:") + strings.Count(out, "merge detection run2:"); n != 2 {
		t.Errorf("logged %d lines, want 2: %q", n, out)
	}
}

// A pruned run drops its memory of the logged error.
func TestPruneDropsTheLoggedMergeError(t *testing.T) {
	d, s, p, _ := landingDaemon(t, 1, "")
	now := agedRuns(s)
	for i := 0; i < 101; i++ {
		committedRun(t, s, p, fmt.Sprintf("run%03d", i), "committed")
	}
	r, err := s.Open("run000")
	if err != nil {
		t.Fatal(err)
	}
	if err := r.Update(func(rec *runrec.Record) { rec.CleanedAt = time.Date(2026, 10, 26, 12, 0, 0, 0, time.UTC) }); err != nil {
		t.Fatal(err)
	}
	d.runs.mu.Lock()
	d.runs.mergeLogged["run000"] = "old error"
	d.runs.mu.Unlock()
	now()
	refreshHead(t, d, p)
	if _, err := s.Open("run000"); err == nil {
		t.Fatal("the cleaned run was not pruned")
	}
	d.runs.mu.Lock()
	defer d.runs.mu.Unlock()
	if _, ok := d.runs.mergeLogged["run000"]; ok {
		t.Error("the pruned run still has a logged error")
	}
}

// A cleaned stale run is pruned like any cleaned run beyond the keep limit.
// The mark is an update, so the run stays for the retention age first.
func TestStaleCleanedRunIsPruned(t *testing.T) {
	d, s, p, _ := landingDaemon(t, 128, "")
	now := agedRuns(s)
	staleRun(t, s, p, "abc123")
	removeWorktree(t, p)
	for i := 0; i < 100; i++ {
		committedRun(t, s, p, fmt.Sprintf("zlater%03d", i), "committed")
	}
	now()
	staleGit(t, d, p, 1, 0)
	refreshHead(t, d, p)
	if rec := runRecord(t, s, "run"); !rec.Cleaned() {
		t.Fatalf("the stale run was not marked cleaned: %+v", rec)
	}
	s.Now = func() time.Time { return time.Now().Add(keepRunsFor + time.Hour) }
	d.runs.mu.Lock()
	d.pruneRunsLocked()
	d.runs.mu.Unlock()
	if _, err := s.Open("run"); err == nil {
		t.Error("the stale cleaned run was not pruned")
	}
}

func TestWorktreeGoneIsProposedOnTheRow(t *testing.T) {
	d, s, p, _ := landingDaemon(t, 0, "")
	committedRun(t, s, p, "run", "committed")
	row := d.engineRuns(p.Name)[0]
	if row.WorktreeGone {
		t.Errorf("worktree there, flag set: %+v", row)
	}
	if wire, _ := json.Marshal(row); strings.Contains(string(wire), "worktree_gone") {
		t.Errorf("wire: %s", wire)
	}
	if err := os.RemoveAll(p.Path + "/.worktrees/s63"); err != nil {
		t.Fatal(err)
	}
	row = d.engineRuns(p.Name)[0]
	if !row.WorktreeGone {
		t.Errorf("worktree gone, flag unset: %+v", row)
	}
	if wire, _ := json.Marshal(row); !strings.Contains(string(wire), `"worktree_gone":true`) {
		t.Errorf("wire: %s", wire)
	}
}

// Only a committed run that is not cleaned yet has a cleanup to adjust: a
// cleaned run, or one still running, never carries the flag.
func TestWorktreeGoneOnlyForUncleanedCommittedRuns(t *testing.T) {
	d, s, p, _ := landingDaemon(t, 0, "")
	landedRun(t, s, p, "cleaned", "")
	committedRun(t, s, p, "running", "implement")
	if err := os.RemoveAll(p.Path + "/.worktrees/s63"); err != nil {
		t.Fatal(err)
	}
	for _, row := range d.engineRuns(p.Name) {
		if row.WorktreeGone {
			t.Errorf("flag set on %s (cleaned %v, state %s)", row.ID, row.Cleaned, row.State)
		}
	}
}

// A run without a worktree path has no worktree to be gone.
func TestWorktreeGoneNeedsAWorktreePath(t *testing.T) {
	d, s, p, _ := landingDaemon(t, 0, "")
	if _, err := s.Create(runrec.Record{ID: "run", Project: p.Name, Item: "S63", State: runrec.StateCommitted, Branch: "s63"}); err != nil {
		t.Fatal(err)
	}
	if row := d.engineRuns(p.Name)[0]; row.WorktreeGone {
		t.Errorf("flag set without a worktree path: %+v", row)
	}
}

// A cleanup that finishes while a merge pass is in flight must not let the
// pass write a merged value for the cleaned run.
func TestAPassDoesNotWriteMergedForARunCleanedMeanwhile(t *testing.T) {
	d, s, p, _ := landingDaemon(t, 0, "")
	committedRun(t, s, p, "run", "committed")
	refreshHead(t, d, p)
	dir, release := blockedGit(t, d)
	pass := make(chan struct{})
	go func() { d.checkMerged(context.Background(), p, "changed"); close(pass) }()
	waitFor(t, "the merge check started", func() bool { _, err := os.Stat(filepath.Join(dir, "started")); return err == nil })
	if err := d.markCleaned("run"); err != nil {
		t.Fatal(err)
	}
	release()
	<-pass
	d.runs.mu.Lock()
	_, has := d.runs.merged["run"]
	d.runs.mu.Unlock()
	if has {
		t.Error("the pass wrote a merged value for a run cleaned meanwhile")
	}
}
