// SPDX-License-Identifier: GPL-3.0-or-later

package daemon

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/squalor-xyz/ork/internal/adjcli"
	"github.com/squalor-xyz/ork/internal/clitest"
	"github.com/squalor-xyz/ork/internal/engine"
	"github.com/squalor-xyz/ork/internal/feedbackinbox"
	"github.com/squalor-xyz/ork/internal/ipc"
	"github.com/squalor-xyz/ork/internal/registry"
	"github.com/squalor-xyz/ork/internal/slicercli"
	"github.com/squalor-xyz/ork/internal/source"
)

// toolFeedbackDaemon is a daemon whose source answers the decided part from a
// stub, and whose slicer files an item S50 in any project.
func toolFeedbackDaemon(t *testing.T) (*Daemon, *stubSource, registry.Project, *clitest.Fake) {
	t.Helper()
	old, _, p := runDaemon(t, nil,
		clitest.Route{Tool: "slicer", Args: []string{"add"}, Prefix: true, Stdout: `{"id":"S50","title":"x","status":"open","existing":false}`},
		clitest.Route{Tool: "slicer", Args: []string{"promote"}, Prefix: true, Stdout: `{"id":"S50"}`},
	)
	src := &stubSource{snaps: map[string]source.Snapshot{}}
	cfg := old.cfg
	cfg.Source = src
	d := New(cfg)
	t.Cleanup(d.cache.Close)
	t.Cleanup(d.closeRuns)
	p.Adj = true // the cache reads no decided part of a project without adj
	return d, src, p, lastFake
}

func decidedPart(records ...adjcli.Record) source.Snapshot {
	return source.Snapshot{Decided: source.Result[[]adjcli.Record]{Value: records}}
}

// refreshDecided reads the decided part of p, then waits for the filing job and
// feedback log pass that the read started (S2175), so the test reads what they wrote.
func refreshDecided(t *testing.T, d *Daemon, p registry.Project) {
	t.Helper()
	if err := d.cache.Refresh(context.Background(), p, source.Decided); err != nil {
		t.Fatal(err)
	}
	d.toolFeedback.jobs.Wait()
}

// fetchDecidedWithin reads the decided part of p without waiting for its filing,
// and reports whether the read returned within limit. The read runs on its own
// goroutine, so a read that waits does not hang the test (S2175).
func fetchDecidedWithin(t *testing.T, d *Daemon, p registry.Project, limit time.Duration) bool {
	t.Helper()
	done := make(chan error, 1)
	go func() { done <- d.cache.Refresh(context.Background(), p, source.Decided) }()
	select {
	case err := <-done:
		if err != nil {
			t.Errorf("decided fetch: %v", err)
		}
		return true
	case <-time.After(limit):
		return false
	}
}

func filingCalls(f *clitest.Fake) (adds, promotes [][]string) {
	for _, c := range f.CallsTo("slicer") {
		switch c.Args[0] {
		case "add":
			adds = append(adds, c.Args)
		case "promote":
			promotes = append(promotes, c.Args)
		}
	}
	return adds, promotes
}

const (
	adjFeedbackKey     = "tool-feedback.ork-1a2b3c4d"
	slicerFeedbackKey  = "tool-feedback-ork-1a2b3c4d"
	feedbackAskContext = "Proposal: Show the run id\nThe reviewer reported it in ork run run-1, project ork, item S04.\nEvidence: had to run ork status"
)

func feedbackRecord(id int, key, decision string) adjcli.Record {
	return adjcli.Record{ID: id, Title: "Tool feedback (feature, ork): Show the run id", Status: "decided", Key: key,
		Decision: decision, Context: feedbackAskContext, DecidedBy: "jon", Rationale: "Answered in ork (tui) on 2026-11-17"}
}

func TestDecidedToolFeedbackDropAndOtherKeysFileNothing(t *testing.T) {
	for name, rec := range map[string]adjcli.Record{
		"drop":      feedbackRecord(20, adjFeedbackKey, "drop"),
		"other key": feedbackRecord(21, "feedback.when", "file"),
		"open":      {ID: 22, Key: adjFeedbackKey, Status: "open", Context: feedbackAskContext},
	} {
		t.Run(name, func(t *testing.T) {
			d, src, p, f := toolFeedbackDaemon(t)
			src.put(p.Name, decidedPart(rec))
			refreshDecided(t, d, p)
			if adds, promotes := filingCalls(f); len(adds)+len(promotes) != 0 {
				t.Fatalf("filed: %q %q", adds, promotes)
			}
			if n := len(f.CallsTo("adj")); n != 0 {
				t.Fatalf("ork ran adj: %v", f.CallsTo("adj"))
			}
		})
	}
}

// feedbackRig is a daemon with two registered projects, p (which has adj) and
// slicer, whose slicer files an item S190 and whose adj finds no record.
type feedbackRig struct {
	d   *Daemon
	p   registry.Project
	sl  registry.Project
	f   *clitest.Fake
	src *stubSource
}

const (
	fbTitle    = "Check the flag order"
	fbEvidence = "it failed twice | on two runs"
	fbNewAdded = `{"id":"S190","title":"x","status":"open","existing":false,"has_slice":false}`
)

// feedbackRig's own routes come after the test's, which win.
func newFeedbackRig(t *testing.T, routes ...clitest.Route) *feedbackRig {
	t.Helper()
	routes = append(routes,
		clitest.Route{Tool: "slicer", Args: []string{"add"}, Prefix: true, Stdout: fbNewAdded},
		clitest.Route{Tool: "slicer", Args: []string{"promote"}, Prefix: true, Stdout: `{"id":"S190"}`},
		clitest.Route{Tool: "slicer", Args: []string{"list"}, Prefix: true, Stdout: `[]`},
		clitest.Route{Tool: "slicer", Args: []string{"note"}, Prefix: true, Stdout: `{}`},
		clitest.Route{Tool: "adj", Args: []string{"check"}, Prefix: true, Stdout: `{}`},
		clitest.Route{Tool: "adj", Args: []string{"ask"}, Prefix: true, Stdout: "12\n"},
	)
	d, _, p := runDaemon(t, nil, routes...)
	d.runs.deps.Adj = adjcli.Client{Bin: lastFake.Bin("adj")}
	p.Adj = true
	sl := registry.Project{Name: "slicer", Path: filepath.Join(filepath.Dir(p.Path), "slicer")}
	if err := registry.Save(d.registryPath(), &registry.File{Version: registry.Version, Projects: []registry.Project{p, sl}}); err != nil {
		t.Fatal(err)
	}
	src := d.cfg.Source.(*stubSource)
	src.snaps = map[string]source.Snapshot{}
	return &feedbackRig{d: d, p: p, sl: sl, f: lastFake, src: src}
}

// call sends one request to the daemon's handler for method.
func (r *feedbackRig) call(t *testing.T, method string, params any) (any, error) {
	t.Helper()
	raw, err := json.Marshal(params)
	if err != nil {
		t.Fatal(err)
	}
	return r.d.handle(context.Background(), method, raw)
}

func (r *feedbackRig) file(t *testing.T, p FeedbackFileParams) (*FeedbackFileResult, error) {
	t.Helper()
	v, err := r.call(t, MethodFeedbackFile, p)
	if err != nil {
		return nil, err
	}
	return v.(*FeedbackFileResult), nil
}

// inbox is the entry of the feedback inbox that key names.
func (r *feedbackRig) inbox(t *testing.T, key string) feedbackinbox.Entry {
	t.Helper()
	e, ok, err := r.d.runs.deps.Inbox.Get(key)
	if err != nil || !ok {
		t.Fatalf("inbox entry %s: found %v, %v", key, ok, err)
	}
	return e
}

func fbParams(tool, kind string) FeedbackFileParams {
	return FeedbackFileParams{Project: "p", Tool: tool, Kind: kind, Proposal: fbTitle, Evidence: fbEvidence, By: "owner"}
}

func (r *feedbackRig) slicerCalls(verb string) [][]string {
	var out [][]string
	for _, c := range r.f.CallsTo("slicer") {
		if c.Args[0] == verb {
			out = append(out, c.Args)
		}
	}
	return out
}

// A feedback entry from outside a run is staged in the inbox, not filed: no slicer
// write and no adj question (S723, S2098, *proposed*).
func TestFeedbackFileIsStagedNotFiled(t *testing.T) {
	r := newFeedbackRig(t)
	key := engine.ToolFeedbackKey("some-cli", "friction", fbTitle)
	res, err := r.file(t, fbParams("some-cli", "friction"))
	if err != nil {
		t.Fatal(err)
	}
	if want := (FeedbackFileResult{Key: key, Project: "p", Staged: true}); !reflect.DeepEqual(*res, want) {
		t.Fatalf("result %+v, want %+v", *res, want)
	}
	if n := len(r.slicerCalls("add")) + len(r.slicerCalls("promote")); n != 0 {
		t.Errorf("slicer wrote %d times, want none", n)
	}
	if n := len(verbCalls(r.f, "adj", "ask")) + len(verbCalls(r.f, "adj", "decide")); n != 0 {
		t.Errorf("adj ask or decide ran %d times, want none", n)
	}
	if e := r.inbox(t, key); e.State != feedbackinbox.StateStaged || len(e.Sources) != 1 || e.Sources[0].Role != "owner" || e.Sources[0].Evidence != fbEvidence {
		t.Errorf("inbox entry %+v", e)
	}
}

// The entry goes to the registered project its tool names.
func TestFeedbackFileRoutesToTheRegisteredToolProject(t *testing.T) {
	r := newFeedbackRig(t)
	res, err := r.file(t, fbParams("slicer", "friction"))
	if err != nil {
		t.Fatal(err)
	}
	if res.Project != "slicer" || !res.Staged {
		t.Fatalf("result %+v, want staged in slicer", res)
	}
	if e := r.inbox(t, res.Key); e.Project != "slicer" {
		t.Errorf("inbox project %q, want slicer", e.Project)
	}
}

// The item and run of an entry are kept as its sources (S723).
func TestFeedbackFileKeepsItsItemAndRun(t *testing.T) {
	r := newFeedbackRig(t)
	p := fbParams("some-cli", "friction")
	p.Item, p.Run = "S5", "run-7"
	res, err := r.file(t, p)
	if err != nil {
		t.Fatal(err)
	}
	if src := r.inbox(t, res.Key).Sources[0]; src.Item != "S5" || src.Run != "run-7" {
		t.Errorf("source %+v, want item S5 and run run-7", src)
	}
}

// A feature entry whose key adj holds names the record and is not staged (adj 415).
func TestFeedbackFileFeatureHeldByAdjNamesTheRecord(t *testing.T) {
	key := engine.ToolFeedbackKey("some-cli", "feature", fbTitle)
	r := newFeedbackRig(t, clitest.Route{Tool: "adj", Args: []string{"list"}, Prefix: true,
		Stdout: adjRecords(t, adjcli.Record{ID: 12, Key: engine.ToolFeedbackAskKey(key), Status: "closed"})})
	res, err := r.file(t, fbParams("some-cli", "feature"))
	if err != nil {
		t.Fatal(err)
	}
	if res.Asked != 12 || res.Staged || res.Key != key {
		t.Fatalf("result %+v, want adj record 12 and nothing staged", res)
	}
	if list, _ := r.d.runs.deps.Inbox.List(); len(list) != 0 {
		t.Errorf("inbox has %d entries, want none", len(list))
	}
}

func TestFeedbackFileRefusals(t *testing.T) {
	for name, tc := range map[string]struct {
		edit func(*FeedbackFileParams)
		code string
	}{
		"blank tool":          {func(p *FeedbackFileParams) { p.Tool = " " }, CodeBadParams},
		"blank proposal":      {func(p *FeedbackFileParams) { p.Proposal = "" }, CodeBadParams},
		"blank evidence":      {func(p *FeedbackFileParams) { p.Evidence = "" }, CodeBadParams},
		"pipe in tool":        {func(p *FeedbackFileParams) { p.Tool = "a|b" }, CodeBadParams},
		"pipe in proposal":    {func(p *FeedbackFileParams) { p.Proposal = "a|b" }, CodeBadParams},
		"newline in evidence": {func(p *FeedbackFileParams) { p.Evidence = "a\nb" }, CodeBadParams},
		"bug kind":            {func(p *FeedbackFileParams) { p.Kind = "bug" }, CodeBadParams},
		"blank kind":          {func(p *FeedbackFileParams) { p.Kind = "" }, CodeBadParams},
		"dash item":           {func(p *FeedbackFileParams) { p.Item = "-S1" }, CodeBadParams},
		"blank by":            {func(p *FeedbackFileParams) { p.By = "  " }, CodeBadParams},
		"newline in run":      {func(p *FeedbackFileParams) { p.Run = "a\nb" }, CodeBadParams},
		"newline in item":     {func(p *FeedbackFileParams) { p.Item = "S1\nS2" }, CodeBadParams},
		"unknown project":     {func(p *FeedbackFileParams) { p.Project = "nope" }, CodeNotFound},
	} {
		t.Run(name, func(t *testing.T) {
			r := newFeedbackRig(t)
			p := fbParams("some-cli", "friction")
			tc.edit(&p)
			if _, err := r.file(t, p); err == nil || ipc.ErrorOf(err).Code != tc.code {
				t.Fatalf("error %v, want code %s", err, tc.code)
			}
			if list, _ := r.d.runs.deps.Inbox.List(); len(list) != 0 {
				t.Errorf("a refused entry was staged: %+v", list)
			}
		})
	}
}

func TestFeedbackInboxCountsRuns(t *testing.T) {
	r := newFeedbackRig(t)
	for _, run := range []string{"r1", "r2", ""} {
		p := fbParams("some-cli", "friction")
		p.Run = run
		if _, err := r.file(t, p); err != nil {
			t.Fatal(err)
		}
	}
	v, err := r.call(t, MethodFeedbackInbox, nil)
	if err != nil {
		t.Fatal(err)
	}
	got := v.(*FeedbackInboxResult).Entries
	if len(got) != 1 || got[0].Sources != 3 || got[0].Runs != 2 {
		t.Fatalf("inbox %+v, want one entry with 3 sources and 2 runs", got)
	}
}

// Merge, drop and inbox are the owner's triage of staged entries (S2098, *proposed*).
// A merged entry keeps its sources under the one it moved into, and a dropped entry
// stays dropped when it is staged again.
func TestFeedbackInboxMergeAndDrop(t *testing.T) {
	r := newFeedbackRig(t)
	a, err := r.file(t, fbParams("some-cli", "friction"))
	if err != nil {
		t.Fatal(err)
	}
	b := fbParams("some-cli", "friction")
	b.Proposal = "Print the run id on start"
	bRes, err := r.file(t, b)
	if err != nil {
		t.Fatal(err)
	}
	v, err := r.call(t, MethodFeedbackInbox, nil)
	if err != nil {
		t.Fatal(err)
	}
	if got := v.(*FeedbackInboxResult).Entries; len(got) != 2 || got[0].Key != a.Key || got[0].Sources != 1 {
		t.Fatalf("inbox %+v, want two entries, first %s with one source", got, a.Key)
	}
	if _, err := r.call(t, MethodFeedbackMerge, FeedbackMergeParams{From: bRes.Key, Into: a.Key}); err != nil {
		t.Fatal(err)
	}
	if list, _ := r.d.runs.deps.Inbox.List(); len(list) != 1 || list[0].Key != a.Key || len(list[0].Aliases) != 1 || list[0].Aliases[0] != bRes.Key {
		t.Fatalf("after merge: %+v, want one entry with %s as an alias", list, bRes.Key)
	}
	if _, err := r.call(t, MethodFeedbackDrop, FeedbackKeyParams{Key: a.Key}); err != nil {
		t.Fatal(err)
	}
	if list, _ := r.d.runs.deps.Inbox.List(); len(list) != 0 {
		t.Fatalf("after drop: %+v, want none staged", list)
	}
	again, err := r.file(t, fbParams("some-cli", "friction"))
	if err != nil {
		t.Fatal(err)
	}
	if !again.Dropped || again.Staged {
		t.Errorf("a dropped entry staged again: %+v", again)
	}
}

// publishCheckout is a checkout of a project on main, with a bare origin that
// holds the same commit, so a publish can fetch and push.
func publishCheckout(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	origin := filepath.Join(root, "origin.git")
	trackingGit(t, root, "init", "-q", "--bare", origin)
	checkout := filepath.Join(root, "p")
	trackingGit(t, root, "init", "-q", "-b", "main", checkout)
	trackingGit(t, checkout, "config", "user.email", "test@example.com")
	trackingGit(t, checkout, "config", "user.name", "Test")
	trackingWrite(t, filepath.Join(checkout, "README.md"), "p\n")
	trackingGit(t, checkout, "add", "README.md")
	trackingGit(t, checkout, "commit", "-q", "-m", "init")
	trackingGit(t, checkout, "remote", "add", "origin", origin)
	trackingGit(t, checkout, "push", "-q", "-u", "origin", "main")
	return checkout
}

// publishRig is a feedbackRig whose project p is a publish checkout.
func publishRig(t *testing.T) *feedbackRig {
	t.Helper()
	r := newFeedbackRig(t)
	setGitBin(r.d, "git") // the rig's git is a fake; a publish runs the real one
	r.p.Path = publishCheckout(t)
	if err := registry.Save(r.d.registryPath(), &registry.File{Version: registry.Version, Projects: []registry.Project{r.p, r.sl}}); err != nil {
		t.Fatal(err)
	}
	return r
}

// Accepting a staged entry publishes it to its project and marks it published with
// the item it became; a second accept is refused (S2098, *proposed*).
func TestFeedbackAcceptPublishesAndMarks(t *testing.T) {
	r := publishRig(t)
	staged, err := r.file(t, fbParams("some-cli", "friction"))
	if err != nil {
		t.Fatal(err)
	}
	v, err := r.call(t, MethodFeedbackAccept, FeedbackKeyParams{Key: staged.Key})
	if err != nil {
		t.Fatal(err)
	}
	res := v.(*FeedbackAcceptResult)
	if res.Outcome != engine.PublishFiled || res.ID != "S190" || res.Project != "p" {
		t.Fatalf("result %+v, want filed as S190 in p", res)
	}
	if e := r.inbox(t, staged.Key); e.State != feedbackinbox.StatePublished || e.PublishedID != "S190" {
		t.Errorf("inbox entry %+v, want published as S190", e)
	}
	if adds := r.slicerCalls("add"); len(adds) != 1 || !containsArg(adds[0], staged.Key) {
		t.Errorf("slicer add calls %q, want one with key %s", adds, staged.Key)
	}
	// The refusal must come before a publish is attempted: the error from the
	// publish path says the item was published, the claim refusal does not.
	_, derr := r.call(t, MethodFeedbackAccept, FeedbackKeyParams{Key: staged.Key})
	if derr == nil || strings.Contains(derr.Error(), "was published as") {
		t.Errorf("a second accept of a published entry was not refused before publishing: %v", derr)
	}
}

// A publish that is not ready keeps its reason on the entry, which stays staged;
// once the checkout is clean, accepting it again publishes it.
func TestFeedbackAcceptFailureKeepsTheReason(t *testing.T) {
	r := publishRig(t)
	staged, err := r.file(t, fbParams("some-cli", "friction"))
	if err != nil {
		t.Fatal(err)
	}
	dirty := filepath.Join(r.p.Path, "untracked.txt")
	trackingWrite(t, dirty, "x\n")
	if _, err := r.call(t, MethodFeedbackAccept, FeedbackKeyParams{Key: staged.Key}); err == nil || !strings.Contains(err.Error(), "uncommitted changes") {
		t.Fatalf("error %v, want the uncommitted changes refusal", err)
	}
	if e := r.inbox(t, staged.Key); e.State != feedbackinbox.StateStaged || !strings.Contains(e.Error, "uncommitted changes") {
		t.Fatalf("inbox entry %+v, want staged with the reason", e)
	}
	if err := os.Remove(dirty); err != nil {
		t.Fatal(err)
	}
	if _, err := r.call(t, MethodFeedbackAccept, FeedbackKeyParams{Key: staged.Key}); err != nil {
		t.Fatal(err)
	}
	if e := r.inbox(t, staged.Key); e.State != feedbackinbox.StatePublished || e.Error != "" {
		t.Errorf("inbox entry %+v, want published with no reason", e)
	}
}

// A decided record that says file is published once, on the fetch that sees it
// (S388, *proposed*; adj 415, 416). A dirty checkout writes nothing and the record
// is tried again on the next fetch; once it is clean, one commit reaches origin
// (S2098, *proposed*).
func TestDecidedToolFeedbackPublishes(t *testing.T) {
	r := publishRig(t)
	bin, log := writingSlicer(t, "")
	r.d.runs.deps.Slicer = slicercli.Client{Bin: bin}
	origin := filepath.Join(filepath.Dir(r.p.Path), "origin.git")
	before := trackingGit(t, origin, "rev-parse", "main")
	rec := feedbackRecord(20, adjFeedbackKey, "file")
	rec.Refs = []string{"S04"}
	r.src.put(r.p.Name, decidedPart(rec))

	dirty := filepath.Join(r.p.Path, "scratch.txt")
	trackingWrite(t, dirty, "x\n")
	refreshDecided(t, r.d, r.p)
	if n := addCount(log); n != 0 || trackingGit(t, origin, "rev-parse", "main") != before {
		t.Fatalf("a dirty checkout published: %d adds, origin moved", n)
	}
	if err := os.Remove(dirty); err != nil {
		t.Fatal(err)
	}

	refreshDecided(t, r.d, r.p)
	after := trackingGit(t, origin, "rev-parse", "main")
	if n := trackingGit(t, origin, "rev-list", "--count", before+".."+after); n != "1" {
		t.Errorf("origin gained %s commits, want 1", n)
	}
	if item := trackingGit(t, origin, "show", "main:items/S1"); !strings.Contains(item, slicerFeedbackKey) {
		t.Errorf("the slice write %q, want the key %s", item, slicerFeedbackKey)
	}
	if n := addCount(log); n != 1 {
		t.Fatalf("slicer add ran %d times, want 1", n)
	}

	// The next fetches see the same decided record and publish nothing.
	refreshDecided(t, r.d, r.p)
	refreshDecided(t, r.d, r.p)
	if n := addCount(log); n != 1 || trackingGit(t, origin, "rev-parse", "main") != after {
		t.Fatalf("a later fetch published again: %d adds", n)
	}
}

// A decided fetch returns without waiting for the filing it starts. The add of the
// record blocks here until the test lets it go, and the fetch returns anyway; the
// record is filed once (S2175).
func TestDecidedFetchDoesNotWaitForFeedbackFiling(t *testing.T) {
	r := publishRig(t)
	bin, log, gate := blockingSlicer(t)
	r.d.runs.deps.Slicer = slicercli.Client{Bin: bin}
	origin := filepath.Join(filepath.Dir(r.p.Path), "origin.git")
	before := trackingGit(t, origin, "rev-parse", "main")
	rec := feedbackRecord(20, adjFeedbackKey, "file")
	rec.Refs = []string{"S04"}
	r.src.put(r.p.Name, decidedPart(rec))

	if !fetchDecidedWithin(t, r.d, r.p, 5*time.Second) {
		t.Fatal("a decided fetch waited for its feedback filing, which is blocked in slicer add")
	}
	openGate(t, gate)
	r.d.toolFeedback.jobs.Wait()
	if n := addCount(log); n != 1 {
		t.Errorf("slicer add ran %d times, want 1", n)
	}
	if n := trackingGit(t, origin, "rev-list", "--count", before+"..main"); n != "1" {
		t.Errorf("origin gained %s commits, want 1", n)
	}
}

// One filing job runs per project. A decided fetch that finds one running starts no
// second job, and the record that only that fetch held is filed by a later fetch
// (S2175).
func TestFeedbackFilingRunsOneJobPerProject(t *testing.T) {
	r := publishRig(t)
	bin, log, gate := blockingSlicer(t)
	r.d.runs.deps.Slicer = slicercli.Client{Bin: bin}
	recA := feedbackRecord(20, adjFeedbackKey, "file")
	recA.Refs = []string{"S04"}
	recB := feedbackRecord(21, "tool-feedback.ork-5e6f7a8b", "file")
	recB.Refs = []string{"S04"}

	r.src.put(r.p.Name, decidedPart(recA))
	if !fetchDecidedWithin(t, r.d, r.p, 5*time.Second) {
		t.Fatal("the first decided fetch waited for its feedback filing")
	}
	r.src.put(r.p.Name, decidedPart(recA, recB))
	if !fetchDecidedWithin(t, r.d, r.p, 5*time.Second) {
		t.Fatal("a decided fetch waited while a filing job for the project ran")
	}
	openGate(t, gate)
	r.d.toolFeedback.jobs.Wait()
	if n := addCount(log); n != 1 {
		t.Fatalf("slicer add ran %d times while the first job ran, want 1 (record 20 only)", n)
	}

	refreshDecided(t, r.d, r.p)
	if n := addCount(log); n != 2 {
		t.Fatalf("a later fetch left slicer add at %d runs, want 2 (record 21 filed)", n)
	}
}

// A checkout that cannot take a write stops the filing job at its first record,
// with one line printed. Both records are tried again by a later fetch (S2175).
func TestFeedbackFilingStopsAtACheckoutThatIsNotReady(t *testing.T) {
	r := publishRig(t)
	bin, log := writingSlicer(t, "")
	r.d.runs.deps.Slicer = slicercli.Client{Bin: bin}
	recA := feedbackRecord(20, adjFeedbackKey, "file")
	recA.Refs = []string{"S04"}
	recB := feedbackRecord(21, "tool-feedback.ork-5e6f7a8b", "file")
	recB.Refs = []string{"S04"}
	dirty := filepath.Join(r.p.Path, "untracked.txt")
	trackingWrite(t, dirty, "x\n")
	stderr := captureStderr(t)

	r.src.put(r.p.Name, decidedPart(recA, recB))
	refreshDecided(t, r.d, r.p)
	if out := stderr(); strings.Count(out, "\n") != 1 {
		t.Fatalf("stderr %q, want one line", out)
	}
	if n := addCount(log); n != 0 {
		t.Fatalf("slicer add ran %d times on a dirty checkout, want 0", n)
	}

	if err := os.Remove(dirty); err != nil {
		t.Fatal(err)
	}
	refreshDecided(t, r.d, r.p)
	if n := addCount(log); n != 2 {
		t.Fatalf("slicer add ran %d times after the checkout was clean, want 2", n)
	}
}

// The daemon's stop waits for the filing job, so no job is left running when Run
// returns (S2175). A job holds its publish worktree until it ends, and removes it
// on every path, so a job left running keeps the worktree.
// ork:passes-on-base
func TestFeedbackFilingEndsWhenTheDaemonStops(t *testing.T) {
	root := shortDir(t)
	d, _, p := runDaemonIn(t, root, nil)
	setGitBin(d, "git")
	p.Path = publishCheckout(t)
	p.Adj = true
	if err := registry.Save(d.registryPath(), &registry.File{Version: registry.Version, Projects: []registry.Project{p}}); err != nil {
		t.Fatal(err)
	}
	bin, log, _ := blockingSlicer(t)
	d.runs.deps.Slicer = slicercli.Client{Bin: bin}
	rec := feedbackRecord(20, adjFeedbackKey, "file")
	rec.Refs = []string{"S04"}
	src := d.cfg.Source.(*stubSource)
	src.snaps = map[string]source.Snapshot{}
	src.put(p.Name, decidedPart(rec))

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan error, 1)
	go func() { done <- d.Run(ctx) }()
	select {
	case <-d.Ready():
	case err := <-done:
		t.Fatalf("daemon stopped before it was ready: %v", err)
	}
	go func() { _ = d.cache.Refresh(context.Background(), p, source.Decided) }()
	waitFor(t, "the add is blocked", func() bool { return addCount(log) == 1 })
	cancel()
	if err := <-done; err != nil {
		t.Fatalf("Run: %v", err)
	}
	if left, _ := filepath.Glob(filepath.Join(d.cfg.Paths.Dir, "publish", "*", "worktree")); len(left) != 0 {
		t.Fatalf("a filing was still running when Run returned: worktree %v", left)
	}
	// A decided fetch that comes after the stop starts no job.
	d.startToolFeedbackFiling(p, []adjcli.Record{rec})
	d.toolFeedback.mu.Lock()
	started := len(d.toolFeedback.running)
	d.toolFeedback.mu.Unlock()
	if started != 0 {
		t.Fatalf("a filing job started after Run returned: %d running", started)
	}
}

// addCount is the number of slicer add calls that the writing slicer in log ran.
func addCount(log string) int {
	b, _ := os.ReadFile(log)
	return strings.Count(string(b), "add\n")
}

// openGate lets the blocked add of a slicer stand-in go on.
func openGate(t *testing.T, gate string) {
	t.Helper()
	if err := os.WriteFile(gate, nil, 0o600); err != nil {
		t.Fatal(err)
	}
}

// captureStderr sends os.Stderr to a file until the test ends. The function it
// returns gives what has been written so far.
func captureStderr(t *testing.T) func() string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "stderr")
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	old := os.Stderr
	os.Stderr = f
	t.Cleanup(func() { os.Stderr = old; f.Close() })
	return func() string {
		b, _ := os.ReadFile(path)
		return string(b)
	}
}

// writingSlicer is a slicer stand-in whose add writes an item under --root, so a
// publish commits a slice write. Its item records the arguments of the add. The
// verb of each call is appended to the returned log, one per line. A non-empty
// gate makes each add wait until the gate file exists.
func writingSlicer(t *testing.T, gate string) (bin, log string) {
	t.Helper()
	dir := t.TempDir()
	bin = filepath.Join(dir, "slicer")
	log = filepath.Join(dir, "slicer.log")
	wait := ""
	if gate != "" {
		wait = `if [ "$1" = add ]; then while [ ! -e "` + gate + `" ]; do sleep 0.01; done; fi`
	}
	script := strings.NewReplacer("@LOG@", log, "@GATE@", wait).Replace(writingSlicerScript)
	if err := os.WriteFile(bin, []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	return bin, log
}

// blockingSlicer is writingSlicer whose add waits for the gate file, which the test
// creates to let the add go on. The cleanup creates it too, so no add is left
// waiting.
func blockingSlicer(t *testing.T) (bin, log, gate string) {
	t.Helper()
	gate = filepath.Join(t.TempDir(), "gate")
	bin, log = writingSlicer(t, gate)
	t.Cleanup(func() { _ = os.WriteFile(gate, nil, 0o600) })
	return bin, log, gate
}

const writingSlicerScript = `#!/bin/sh
root=""
prev=""
for a in "$@"; do
	if [ "$prev" = "--root" ]; then root="$a"; fi
	prev="$a"
done
echo "$1" >> "@LOG@"
@GATE@
case "$1" in
add)
	mkdir -p "$root/items"
	printf '%s\n' "$*" > "$root/items/S1"
	echo '{"id":"S1","existing":false,"has_slice":false}'
	;;
list)
	echo '[]'
	;;
*)
	echo '{}'
	;;
esac
`

// containsArg reports whether args has v as one of its arguments.
func containsArg(args []string, v string) bool {
	return slices.Contains(args, v)
}

// consolidateRows is the slicer list of a project with two groups of likely
// duplicates, one of them with a done slice, and an open slice of another key
// with the title of S10, so it is in no group.
func consolidateRows(t *testing.T) string {
	t.Helper()
	const keyA, keyB = "tool-feedback-some-cli-1a2b3c4d", "tool-feedback-some-cli-5e6f7a8b"
	items := []slicercli.Item{
		{ID: "S10", Title: "Print the run id", Status: "open", Fields: slicercli.Fields{Key: keyA}, Notes: []string{"n1", "n2"}},
		{ID: "S11", Title: "Print the run id twice", Status: "open", Fields: slicercli.Fields{Key: keyA}},
		{ID: "S12", Title: "Print the run id again", Status: "open", Fields: slicercli.Fields{Key: keyA}},
		{ID: "S13", Title: "Print the run id once more", Status: "open", Fields: slicercli.Fields{Key: keyA}},
		{ID: "S20", Title: "Check the flag order", Status: "open", Fields: slicercli.Fields{Key: keyB}},
		{ID: "S21", Title: "Check the flag order twice", Status: "open", Fields: slicercli.Fields{Key: keyB}},
		{ID: "S31", Title: "Print the run id", Status: "done", Fields: slicercli.Fields{Key: keyA}},
	}
	rows, err := json.Marshal(items)
	if err != nil {
		t.Fatal(err)
	}
	return string(rows)
}

// consolidateRig is a feedback rig whose slicer lists consolidateRows and
// retires any slice. routes come first, so a test may answer one call.
func consolidateRig(t *testing.T, routes ...clitest.Route) *feedbackRig {
	t.Helper()
	routes = append(routes,
		clitest.Route{Tool: "slicer", Args: []string{"list"}, Prefix: true, Stdout: consolidateRows(t)},
		clitest.Route{Tool: "slicer", Args: []string{"retire"}, Prefix: true, Stdout: `{}`},
	)
	return newFeedbackRig(t, routes...)
}

func (r *feedbackRig) consolidate(t *testing.T, p FeedbackConsolidateParams) (*FeedbackConsolidateResult, error) {
	t.Helper()
	raw, err := json.Marshal(p)
	if err != nil {
		t.Fatal(err)
	}
	v, err := r.d.handle(context.Background(), MethodFeedbackConsolidate, raw)
	if err != nil {
		return nil, err
	}
	return v.(*FeedbackConsolidateResult), nil
}

func TestFeedbackConsolidateListsWithoutWriting(t *testing.T) {
	r := consolidateRig(t)
	res, err := r.consolidate(t, FeedbackConsolidateParams{Project: "p"})
	if err != nil {
		t.Fatal(err)
	}
	want := []FeedbackSliceGroup{
		{Keeper: FeedbackSlice{ID: "S10", Title: "Print the run id"}, Duplicates: []FeedbackSlice{
			{ID: "S11", Title: "Print the run id twice"}, {ID: "S12", Title: "Print the run id again"}, {ID: "S13", Title: "Print the run id once more"}}},
		{Keeper: FeedbackSlice{ID: "S20", Title: "Check the flag order"}, Duplicates: []FeedbackSlice{{ID: "S21", Title: "Check the flag order twice"}}},
	}
	if !reflect.DeepEqual(res.Groups, want) || res.Applied {
		t.Fatalf("result %+v, want groups %+v, not applied", res, want)
	}
	if n := len(r.slicerCalls("retire")) + len(r.slicerCalls("note")); n != 0 {
		t.Fatalf("listing ran %d slicer retire or note calls: %q", n, r.f.CallsTo("slicer"))
	}
}

func TestFeedbackConsolidateApplyRetiresAndNotesTheKeeper(t *testing.T) {
	r := consolidateRig(t)
	res, err := r.consolidate(t, FeedbackConsolidateParams{Project: "p", Apply: "S10"})
	if err != nil {
		t.Fatal(err)
	}
	if !res.Applied || len(res.Groups) != 1 || res.Groups[0].Keeper.ID != "S10" || len(res.Groups[0].Duplicates) != 3 {
		t.Fatalf("result %+v, want the S10 group applied", res)
	}
	retires := r.slicerCalls("retire")
	if len(retires) != 3 {
		t.Fatalf("retire calls %q, want S11, S12 and S13", retires)
	}
	for i, id := range []string{"S11", "S12", "S13"} {
		if retires[i][1] != id || !strings.Contains(strings.Join(retires[i], " "), "--reason duplicate of S10 (ork feedback consolidate)") {
			t.Errorf("retire call %q, want %s with a reason that names S10", retires[i], id)
		}
	}
	notes := r.slicerCalls("note")
	wantNote := []string{"note", "S10", "--text=absorbed duplicate tool feedback: S11 (Print the run id twice); S12 (Print the run id again); S13 (Print the run id once more)"}
	if len(notes) != 1 || !reflect.DeepEqual(notes[0][:3], wantNote) {
		t.Fatalf("note calls %q, want one note on S10 %q", notes, wantNote)
	}
	if r.src.count("items p") != 1 || r.src.count("deps p") != 1 {
		t.Errorf("project not refreshed after the apply: %v", r.src.calls)
	}
}

func TestFeedbackConsolidateApplyUnknownKeeperWritesNothing(t *testing.T) {
	for _, tc := range []struct{ apply, names string }{
		{"S11", "S11"}, // a duplicate keeps no group
		{"S99", "S99"}, // an unknown ID
		{"-S10", "apply"},
	} {
		t.Run(tc.apply, func(t *testing.T) {
			r := consolidateRig(t)
			if _, err := r.consolidate(t, FeedbackConsolidateParams{Project: "p", Apply: tc.apply}); err == nil || !strings.Contains(err.Error(), tc.names) {
				t.Fatalf("error %v, want one that names %s", err, tc.names)
			}
			if n := len(r.slicerCalls("retire")) + len(r.slicerCalls("note")); n != 0 {
				t.Fatalf("a refused apply ran %d slicer retire or note calls", n)
			}
		})
	}
}

func TestFeedbackConsolidateApplyRetireFailureNotesOnlyTheRetired(t *testing.T) {
	r := consolidateRig(t, clitest.Route{Tool: "slicer", Args: []string{"retire", "S12"}, Prefix: true, Exit: 1, Stdout: `{}`})
	_, err := r.consolidate(t, FeedbackConsolidateParams{Project: "p", Apply: "S10"})
	if err == nil || !strings.Contains(err.Error(), "slicer retire S12: ") || !strings.Contains(err.Error(), "retired S11 into S10") {
		t.Fatalf("error %v, want one that names the failed S12 and the retired S11", err)
	}
	retires := r.slicerCalls("retire")
	if len(retires) != 2 || retires[0][1] != "S11" || retires[1][1] != "S12" {
		t.Fatalf("retire calls %q, want S11 then S12 and no later one", retires)
	}
	notes := r.slicerCalls("note")
	if len(notes) != 1 || notes[0][2] != "--text=absorbed duplicate tool feedback: S11 (Print the run id twice)" {
		t.Fatalf("note calls %q, want one note that lists only S11", notes)
	}
	if r.src.count("items p") != 1 || r.src.count("deps p") != 1 {
		t.Errorf("project not refreshed after the partial apply: %v", r.src.calls)
	}
}
