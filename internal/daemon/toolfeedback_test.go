// SPDX-License-Identifier: GPL-3.0-or-later

package daemon

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/squalor-xyz/ork/internal/adjcli"
	"github.com/squalor-xyz/ork/internal/clitest"
	"github.com/squalor-xyz/ork/internal/engine"
	"github.com/squalor-xyz/ork/internal/ipc"
	"github.com/squalor-xyz/ork/internal/registry"
	"github.com/squalor-xyz/ork/internal/runrec"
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

func refreshDecided(t *testing.T, d *Daemon, p registry.Project) {
	t.Helper()
	if err := d.cache.Refresh(context.Background(), p, source.Decided); err != nil {
		t.Fatal(err)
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

func TestDecidedToolFeedbackFileIsFiledOnce(t *testing.T) {
	d, src, p, f := toolFeedbackDaemon(t)
	rec := feedbackRecord(20, adjFeedbackKey, "file")
	rec.Refs = []string{"S04"}
	src.put(p.Name, decidedPart(rec))
	refreshDecided(t, d, p)
	adds, promotes := filingCalls(f)
	want := []string{"add", "Show the run id", "--discovered-from", "S04", "--key", slicerFeedbackKey, "--render", "--json", "--lean", "--root", p.Path}
	if len(adds) != 1 || !reflect.DeepEqual(adds[0], want) {
		t.Fatalf("slicer add calls %q, want %q", adds, want)
	}
	if len(promotes) != 1 || promotes[0][1] != "S50" {
		t.Fatalf("slicer promote calls %q", promotes)
	}
	// The next fetch sees the same decided record and files nothing.
	refreshDecided(t, d, p)
	refreshDecided(t, d, p)
	if adds, promotes = filingCalls(f); len(adds) != 1 || len(promotes) != 1 {
		t.Fatalf("a second fetch filed again: %d adds, %d promotes", len(adds), len(promotes))
	}
}

func TestDecidedToolFeedbackWhyNamesItsSource(t *testing.T) {
	for _, tc := range []struct{ name, context, sentence string }{
		{"person", "  Filed by:   Jon Robbins  \nLog: slicer feedback log", "Filed with ork feedback by Jon Robbins"},
		{"log", "Log: slicer feedback log", "Taken from the slicer feedback log"},
		{"role", "Role: reviewer", "A role proposed this as tool feedback"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			d, src, p, f := toolFeedbackDaemon(t)
			rec := feedbackRecord(20, adjFeedbackKey, "file")
			rec.Context = "Proposal: Show the run id\n" + tc.context
			src.put(p.Name, decidedPart(rec))
			refreshDecided(t, d, p)
			_, promotes := filingCalls(f)
			if len(promotes) != 1 {
				t.Fatalf("promotes = %q", promotes)
			}
			got, err := os.ReadFile(promotes[0][3])
			if err != nil {
				t.Fatal(err)
			}
			want := "## Show the run id\n\n### Why\n\n" + tc.sentence + ", and adj #20 was decided to file it:\n\n" + rec.Context + "\n"
			if string(got) != want {
				t.Errorf("outline = %q, want %q", got, want)
			}
		})
	}
}

func TestDecidedToolFeedbackWithoutARefIsFiledWithoutDiscoveredFrom(t *testing.T) {
	d, src, p, f := toolFeedbackDaemon(t)
	src.put(p.Name, decidedPart(feedbackRecord(20, adjFeedbackKey, "file")))
	refreshDecided(t, d, p)
	adds, _ := filingCalls(f)
	want := []string{"add", "Show the run id", "--key", slicerFeedbackKey, "--render", "--json", "--lean", "--root", p.Path}
	if len(adds) != 1 || !reflect.DeepEqual(adds[0], want) {
		t.Fatalf("slicer add calls %q, want %q", adds, want)
	}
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
	fbTitle      = "Check the flag order"
	fbEvidence   = "it failed twice | on two runs"
	fbNewAdded   = `{"id":"S190","title":"x","status":"open","existing":false,"has_slice":false}`
	fbOldAdded   = `{"id":"S190","title":"x","status":"open","existing":true,"has_slice":true}`
	fbAskedLabel = "Tool feedback (feature, some-cli): " + fbTitle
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

func (r *feedbackRig) file(t *testing.T, p FeedbackFileParams) (*FeedbackFileResult, error) {
	t.Helper()
	raw, err := json.Marshal(p)
	if err != nil {
		t.Fatal(err)
	}
	v, err := r.d.handle(context.Background(), MethodFeedbackFile, raw)
	if err != nil {
		return nil, err
	}
	return v.(*FeedbackFileResult), nil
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

func TestFeedbackFileFilesFrictionInTheOwnProject(t *testing.T) {
	r := newFeedbackRig(t)
	res, err := r.file(t, fbParams("some-cli", "friction"))
	if err != nil {
		t.Fatal(err)
	}
	key := engine.ToolFeedbackKey("some-cli", "friction", fbTitle)
	wantAdd := []string{"add", "some-cli: " + fbTitle, "--key", key, "--render", "--json", "--lean", "--root", r.p.Path}
	if adds := r.slicerCalls("add"); len(adds) != 1 || !reflect.DeepEqual(adds[0], wantAdd) {
		t.Fatalf("slicer add calls %q, want %q", adds, wantAdd)
	}
	promotes := r.slicerCalls("promote")
	if len(promotes) != 1 || len(promotes[0]) != 9 || promotes[0][1] != "S190" || promotes[0][2] != "--file" || promotes[0][8] != r.p.Path {
		t.Fatalf("slicer promote calls %q", promotes)
	}
	if got := filepath.Dir(promotes[0][3]); got != r.d.toolFeedbackDir() {
		t.Errorf("outline written in %s, want %s", got, r.d.toolFeedbackDir())
	}
	outline, err := os.ReadFile(promotes[0][3])
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"## some-cli: " + fbTitle, "### Why", "owner filed this with ork feedback", "some-cli", "outside a run", "no item", fbTitle, "Evidence: " + fbEvidence} {
		if !strings.Contains(string(outline), want) {
			t.Errorf("outline lacks %q:\n%s", want, outline)
		}
	}
	if strings.Contains(string(outline), "The owner reported this") {
		t.Errorf("outline uses role wording: %s", outline)
	}
	if want := (FeedbackFileResult{Key: key, Project: "p", Filed: "S190"}); !reflect.DeepEqual(*res, want) {
		t.Errorf("result %+v, want %+v", *res, want)
	}
}

func TestFeedbackFileRoutesToTheRegisteredToolProject(t *testing.T) {
	r := newFeedbackRig(t)
	p := fbParams("slicer", "deterministic-check")
	p.Item = "S5"
	res, err := r.file(t, p)
	if err != nil {
		t.Fatal(err)
	}
	key := engine.ToolFeedbackKey("slicer", "deterministic-check", fbTitle)
	wantAdd := []string{"add", fbTitle, "--key", key, "--render", "--json", "--lean", "--root", r.sl.Path}
	if adds := r.slicerCalls("add"); len(adds) != 1 || !reflect.DeepEqual(adds[0], wantAdd) {
		t.Fatalf("slicer add calls %q, want %q (no --discovered-from in another project)", adds, wantAdd)
	}
	if promotes := r.slicerCalls("promote"); len(promotes) != 1 || promotes[0][len(promotes[0])-1] != r.sl.Path {
		t.Errorf("slicer promote calls %q, want one in %s", promotes, r.sl.Path)
	}
	if res.Project != "slicer" || res.Filed != "S190" {
		t.Errorf("result %+v", *res)
	}
}

func TestFeedbackFilePassesItemAndRunToTheFiledText(t *testing.T) {
	r := newFeedbackRig(t)
	p := fbParams("p", "friction")
	p.Item, p.Run = "S5", "run-9"
	if _, err := r.file(t, p); err != nil {
		t.Fatal(err)
	}
	key := engine.ToolFeedbackKey("p", "friction", fbTitle)
	wantAdd := []string{"add", fbTitle, "--discovered-from", "S5", "--key", key, "--render", "--json", "--lean", "--root", r.p.Path}
	if adds := r.slicerCalls("add"); len(adds) != 1 || !reflect.DeepEqual(adds[0], wantAdd) {
		t.Fatalf("slicer add calls %q, want %q", adds, wantAdd)
	}
	promotes := r.slicerCalls("promote")
	if len(promotes) != 1 {
		t.Fatalf("slicer promote calls %q", promotes)
	}
	outline, err := os.ReadFile(promotes[0][3])
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"ork run run-9", "item S5"} {
		if !strings.Contains(string(outline), want) {
			t.Errorf("outline lacks %q:\n%s", want, outline)
		}
	}
	if strings.Contains(string(outline), "outside a run") {
		t.Errorf("outline with a run still says outside a run:\n%s", outline)
	}
}

// ork:passes-on-base
// The exact-key repeat keeps its path (adj 414), so it stays green on the base.
func TestFeedbackFileRepeatReturnsTheSameItem(t *testing.T) {
	key := engine.ToolFeedbackKey("some-cli", "friction", fbTitle)
	listed := `[{"id":"S190","title":"some-cli: ` + fbTitle + `","status":"open","fields":{"key":"` + key + `"}}]`
	r := newFeedbackRig(t,
		clitest.Route{Tool: "slicer", Args: []string{"list", "--all"}, Prefix: true, Stdout: listed},
		clitest.Route{Tool: "slicer", Args: []string{"add"}, Prefix: true, Stdout: fbOldAdded})
	res, err := r.file(t, fbParams("some-cli", "friction"))
	if err != nil {
		t.Fatal(err)
	}
	if !res.Existing || res.Filed != "S190" {
		t.Errorf("result %+v, want existing S190", *res)
	}
	if n := len(r.slicerCalls("promote")) + len(r.slicerCalls("note")); n != 0 {
		t.Errorf("a repeat promoted or noted: %v", r.f.CallsTo("slicer"))
	}
}

func TestFeedbackFileNotesPossibleDuplicates(t *testing.T) {
	title := "some-cli: " + fbTitle
	list := `[{"id":"S190","title":"` + title + `","status":"open"},{"id":"S41","title":"` + title + `","status":"open"},{"id":"S12","title":"` + title + `","status":"done"}]`
	r := newFeedbackRig(t, clitest.Route{Tool: "slicer", Args: []string{"list"}, Prefix: true, Stdout: list})
	res, err := r.file(t, fbParams("some-cli", "friction"))
	if err != nil {
		t.Fatal(err)
	}
	var texts []string
	for _, n := range r.slicerCalls("note") {
		if n[1] != "S190" {
			t.Errorf("note on %s, want S190", n[1])
		}
		texts = append(texts, strings.TrimPrefix(n[2], "--text="))
	}
	if want := []string{"possible duplicate of S41", "possibly covered by done S12"}; !reflect.DeepEqual(texts, want) {
		t.Errorf("notes %q, want %q", texts, want)
	}
	if !reflect.DeepEqual(res.Near, []string{"S41"}) || res.Filed != "S190" || res.Existing {
		t.Errorf("result %+v, want near [S41]", *res)
	}
	if !reflect.DeepEqual(res.Covered, []string{"S12"}) {
		t.Errorf("covered %v, want [S12] in list order", res.Covered)
	}
}

// S765 (*proposed*), implement step 1: Covered is the done-title list even when
// the slicer note that names those ids fails. Near stays the open ids (none here).
func TestFileToolFeedbackCoveredWhenDoneNoteFails(t *testing.T) {
	root := filepath.Join(t.TempDir(), "target")
	title := "Show the run id"
	list := `[{"id":"S190","title":"` + title + `","status":"open"},{"id":"S12","title":"` + title + `","status":"done"},{"id":"S13","title":"` + title + `","status":"done"}]`
	fake := clitest.Install(t,
		clitest.Route{Tool: "slicer", Args: []string{"add"}, Prefix: true, Stdout: `{"id":"S190","existing":false,"has_slice":false}`},
		clitest.Route{Tool: "slicer", Args: []string{"promote"}, Prefix: true, Stdout: `{"id":"S190"}`},
		clitest.Route{Tool: "slicer", Args: []string{"list"}, Prefix: true, Stdout: list},
		clitest.Route{Tool: "slicer", Args: []string{"note"}, Prefix: true, Stdout: `{}`, Exit: 3},
	)
	got := engine.FileToolFeedback(context.Background(), engine.Deps{Slicer: slicercli.Client{Bin: fake.Bin("slicer")}}, runrec.Writer{Backoff: []time.Duration{}}, t.TempDir(), registry.Project{Name: "p", Path: root}, "", engine.ToolFeedbackSource{}, []runrec.ToolFeedback{{
		Role: "owner", Tool: "p", Kind: "friction", Proposal: title, Evidence: "e",
	}})
	if len(got) != 1 {
		t.Fatalf("results %d", len(got))
	}
	if got[0].Err == nil {
		t.Fatal("done note succeeded, want a failure")
	}
	if !reflect.DeepEqual(got[0].Covered, []string{"S12", "S13"}) {
		t.Errorf("covered %v, want [S12 S13] in list order", got[0].Covered)
	}
	if len(got[0].Near) != 0 {
		t.Errorf("near %v, want none: done ids stay out of near", got[0].Near)
	}
}

func TestFeedbackFileFeatureIsAskedInAdj(t *testing.T) {
	r := newFeedbackRig(t)
	res, err := r.file(t, fbParams("some-cli", "feature"))
	if err != nil {
		t.Fatal(err)
	}
	var verbs []string
	for _, c := range r.f.CallsTo("adj") {
		if c.Args[0] != "contract" {
			verbs = append(verbs, c.Args[0])
		}
	}
	if !reflect.DeepEqual(verbs, []string{"check", "ask"}) {
		t.Fatalf("adj calls %v, want check then ask", verbs)
	}
	key := engine.ToolFeedbackAskKey(engine.ToolFeedbackKey("some-cli", "feature", fbTitle))
	if !regexp.MustCompile(`^tool-feedback\.some-cli-[0-9a-f]{8}$`).MatchString(key) {
		t.Fatalf("key %q", key)
	}
	var check, ask []string
	for _, c := range r.f.CallsTo("adj") {
		switch c.Args[0] {
		case "check":
			check = c.Args
		case "ask":
			ask = c.Args
		}
	}
	if check[1] != key {
		t.Errorf("adj check %q, want key %s", check, key)
	}
	if !reflect.DeepEqual(flagValuesOf(ask, "--key"), []string{key}) || ask[1] != fbAskedLabel {
		t.Errorf("adj ask %q", ask)
	}
	if got, want := flagValuesOf(ask, "--option"), []string{"file:ork files it as a slice in p", "drop:not acted on"}; !reflect.DeepEqual(got, want) {
		t.Errorf("options %q, want %q", got, want)
	}
	if got := flagValuesOf(ask, "--recommend"); !reflect.DeepEqual(got, []string{"file"}) {
		t.Errorf("recommend %q", got)
	}
	ctx := flagValuesOf(ask, "--context")
	if len(ctx) != 1 || !strings.HasPrefix(ctx[0], "Proposal: "+fbTitle+"\n") || !strings.Contains(ctx[0], "Source: outside a run") || !strings.Contains(ctx[0], "\nFiled by: owner\n") || strings.Contains(ctx[0], "\nRole: ") {
		t.Errorf("context %q", ctx)
	}
	if got := flagValuesOf(ask, "--reasoning"); !reflect.DeepEqual(got, []string{"Filed with ork feedback by owner; code cannot judge its cost."}) {
		t.Errorf("reasoning %q", got)
	}
	if n := len(r.slicerCalls("add")) + len(r.slicerCalls("promote")); n != 0 {
		t.Errorf("a feature entry is asked, not filed: %d filing calls", n)
	}
	if res.Asked != 12 || res.Filed != "" || res.Project != "p" || res.Key != engine.ToolFeedbackKey("some-cli", "feature", fbTitle) {
		t.Errorf("result %+v, want asked 12", *res)
	}
}

func TestFeedbackFileFeatureWithAKeyAdjHoldsNamesTheRecord(t *testing.T) {
	key := engine.ToolFeedbackAskKey(engine.ToolFeedbackKey("some-cli", "feature", fbTitle))
	r := newFeedbackRig(t, clitest.Route{Tool: "adj", Args: []string{"check"}, Prefix: true, Stdout: `{"open":[{"id":12,"key":"` + key + `"}]}`})
	_, err := r.file(t, fbParams("some-cli", "feature"))
	if err == nil || !strings.Contains(err.Error(), "#12") {
		t.Fatalf("error %v, want one that names #12", err)
	}
	for _, c := range r.f.CallsTo("adj") {
		if c.Args[0] == "ask" {
			t.Errorf("adj ask ran for a key adj holds: %v", c.Args)
		}
	}
}

func TestFeedbackFileRefusals(t *testing.T) {
	r := newFeedbackRig(t)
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
			p := fbParams("some-cli", "friction")
			tc.edit(&p)
			_, err := r.file(t, p)
			if e := ipc.ErrorOf(err); err == nil || e.Code != tc.code {
				t.Fatalf("error %v, want code %s", err, tc.code)
			}
		})
	}
	if calls := r.f.Calls(); len(calls) != 0 {
		t.Fatalf("a refused entry ran %v", calls)
	}
}

func TestFeedbackFileNearDuplicateFailureNamesTheFiledItem(t *testing.T) {
	for _, verb := range []string{"list", "note"} {
		t.Run(verb, func(t *testing.T) {
			routes := []clitest.Route{{Tool: "slicer", Args: []string{verb}, Prefix: true, Exit: 3, Stderr: "slicer: broken"}}
			if verb == "note" {
				routes = append(routes, clitest.Route{Tool: "slicer", Args: []string{"list"}, Prefix: true, Stdout: `[{"id":"S41","title":"some-cli: ` + fbTitle + `","status":"open"}]`})
			}
			r := newFeedbackRig(t, routes...)
			_, err := r.file(t, fbParams("some-cli", "friction"))
			if err == nil {
				t.Fatal("want an error after filing")
			}
			message := ipc.ErrorOf(err).Message
			if want := "filed S190 in p, but near duplicates: slicer " + verb + " in p:"; !strings.HasPrefix(message, want) {
				t.Errorf("message %q, want prefix %q", message, want)
			}
			if want := "; running ork feedback again is safe"; !strings.HasSuffix(message, want) {
				t.Errorf("message %q, want suffix %q", message, want)
			}
		})
	}
}

func TestFeedbackFileFailureNamesTheItem(t *testing.T) {
	r := newFeedbackRig(t, clitest.Route{Tool: "slicer", Args: []string{"promote"}, Prefix: true, Exit: 3, Stdout: `{"error":{"code":"broken","message":"slicer: broken"}}`, Stderr: "slicer: broken"})
	_, err := r.file(t, fbParams("some-cli", "friction"))
	if err == nil || !strings.Contains(ipc.ErrorOf(err).Message, "S190") {
		t.Fatalf("error %v, want one that names the filed S190", err)
	}
	r = newFeedbackRig(t, clitest.Route{Tool: "slicer", Args: []string{"add"}, Prefix: true, Stdout: `{"error":{"code":"no_such_item","message":"missing"}}`, Exit: 2})
	_, err = r.file(t, fbParams("some-cli", "friction"))
	if e := ipc.ErrorOf(err); err == nil || e.Code != "no_such_item" {
		t.Fatalf("error %v, want the code no_such_item", err)
	}
	if n := len(r.slicerCalls("promote")); n != 0 {
		t.Errorf("promote ran after a failed add")
	}
}

func TestFeedbackFileRefreshesTheTargetsItems(t *testing.T) {
	r := newFeedbackRig(t)
	if _, err := r.file(t, fbParams("slicer", "friction")); err != nil {
		t.Fatal(err)
	}
	for _, part := range []string{"items slicer", "deps slicer"} {
		if r.src.count(part) != 1 {
			t.Errorf("%s read %d times, want 1 (%v)", part, r.src.count(part), r.src.calls)
		}
	}
	if r.src.count("items p")+r.src.count("deps p") != 0 {
		t.Errorf("the run's own project was refreshed: %v", r.src.calls)
	}
	if _, err := r.file(t, fbParams("some-cli", "friction")); err != nil {
		t.Fatal(err)
	}
	if r.src.count("items p") != 1 || r.src.count("deps p") != 1 {
		t.Errorf("own project not refreshed: %v", r.src.calls)
	}
	// A failed refresh is not an error.
	r.d.cache.Close()
	if res, err := r.file(t, fbParams("some-cli", "deterministic-check")); err != nil || res.Filed != "S190" {
		t.Errorf("filing failed with the refresh: %+v, %v", res, err)
	}
}

// flagValuesOf returns every value that follows flag in args.
func flagValuesOf(args []string, flag string) []string {
	var out []string
	for i := 0; i+1 < len(args); i++ {
		if args[i] == flag {
			out = append(out, args[i+1])
		}
	}
	return out
}

// A record that the owner's delegate decided outside ork, with `adj decide`, is
// first seen on a later refresh and filed like one answered in ork.
func TestDecidedToolFeedbackByDelegateIsFiled(t *testing.T) {
	d, src, p, f := toolFeedbackDaemon(t)
	src.put(p.Name, decidedPart())
	refreshDecided(t, d, p)
	if adds, _ := filingCalls(f); len(adds) != 0 {
		t.Fatalf("filed before any decision: %q", adds)
	}
	rec := feedbackRecord(20, adjFeedbackKey, "file")
	rec.DecidedBy = "Jon"
	rec.Rationale = "Decided in relay session 8d711f67 as the owner's delegate: file."
	src.put(p.Name, decidedPart(rec))
	refreshDecided(t, d, p)
	adds, promotes := filingCalls(f)
	if len(adds) != 1 || adds[0][1] != "Show the run id" || len(promotes) != 1 {
		t.Fatalf("slicer add %q, promote %q", adds, promotes)
	}
}

// consolidateRows is slicer's list for the consolidate tests: two groups of
// open tool-feedback slices of tool some-cli. S10 has two notes, so it keeps
// S11, S12 and S13. S20 keeps S21, the lower number on equal notes. S31 is done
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
