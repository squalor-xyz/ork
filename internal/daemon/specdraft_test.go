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

	"github.com/squalor-xyz/ork/internal/adjcli"
	"github.com/squalor-xyz/ork/internal/clitest"
	"github.com/squalor-xyz/ork/internal/engine"
	"github.com/squalor-xyz/ork/internal/ipc"
	"github.com/squalor-xyz/ork/internal/registry"
)

const draftReportS1 = "## Section Why\nNew why for S1.\n\n" +
	"## Section Files\n- `internal/a.go`\n- `internal/b.go` (new)\n\n" +
	"## Section Failing tests\n- `TestA`: a asserts b.\n\n" +
	"## Section Implement\n1. Do a.\n\n" +
	"## Section Check\nunchanged\n\n" +
	"## Owner needed\nnone\n"

// draftRig is a spec rig whose spec-draft role answers draftReportS1 and whose
// project checkout holds internal/a.go.
func draftRig(t *testing.T, extra ...clitest.Route) *specRig {
	t.Helper()
	rig := newSpecRig(t, rulesJSON(u11), extra...)
	rig.draft = draftReportS1
	reg, err := registry.Load(rig.d.cfg.RegistryPath)
	if err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(reg.Projects[0].Path, "internal")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "a.go"), []byte("package internal\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	return rig
}

func (r *specRig) specDraft(t *testing.T, item string) (*SpecDraftResult, error) {
	t.Helper()
	raw, _ := json.Marshal(SpecDraftParams{Project: "p", Item: item})
	v, err := r.d.handle(context.Background(), MethodSpecDraft, json.RawMessage(raw))
	if err != nil {
		return nil, err
	}
	return v.(*SpecDraftResult), nil
}

func (r *specRig) specDraftApply(item string, sections ...string) (*SpecDraftApplyResult, error) {
	raw, _ := json.Marshal(SpecDraftApplyParams{Project: "p", Item: item, Sections: sections})
	v, err := r.d.handle(context.Background(), MethodSpecDraftApply, json.RawMessage(raw))
	if err != nil {
		return nil, err
	}
	return v.(*SpecDraftApplyResult), nil
}

// edits are the arguments of each `slicer edit` the fake slicer saw.
func (r *specRig) edits() [][]string {
	var out [][]string
	for _, c := range r.fake.CallsTo("slicer") {
		if c.Args[0] == "edit" {
			out = append(out, c.Args)
		}
	}
	return out
}

func draftSection(res *SpecDraftResult, name string) SpecDraftSectionView {
	for _, s := range res.Sections {
		if s.Name == name {
			return s
		}
	}
	return SpecDraftSectionView{}
}

func TestSpecDraftWritesNothingBeforeApproval(t *testing.T) {
	rig := draftRig(t)
	res, err := rig.specDraft(t, "S1")
	if err != nil {
		t.Fatal(err)
	}
	if edits := rig.edits(); len(edits) != 0 {
		t.Fatalf("a draft made slicer edit calls: %v", edits)
	}
	reqs := rig.drafts
	if len(reqs) != 1 || !reqs[0].ReadOnly || !reflect.DeepEqual(reqs[0].Allowlist, engine.SpecTrackerReads()) || reqs[0].Role != engine.RoleSpecDraft {
		t.Fatalf("the draft role is read-only and runs once: %+v", reqs)
	}
	// The row is the spec check row (u11 names r16).
	if reqs[0].Vendor != "claude" || reqs[0].Model != "sonnet-spec" || reqs[0].Effort != "low" {
		t.Errorf("row: %+v", reqs[0])
	}
	if len(rig.requests()) != 0 {
		t.Error("a draft ran the spec-check role")
	}
	if got := []string{res.Sections[0].Name, res.Sections[4].Name}; !reflect.DeepEqual(got, []string{"Why", "Check"}) || len(res.Sections) != 5 {
		t.Fatalf("sections: %+v", res.Sections)
	}
	why := draftSection(res, "Why")
	if why.Current != "why S1" || why.Text != "New why for S1." || why.Unchanged || len(why.Problems) != 0 {
		t.Errorf("Why: %+v", why)
	}
	// The command is the one an approval runs, as the TUI shows it.
	if want := "slicer edit S1 --section Why --text='New why for S1.' --render"; why.Command != want {
		t.Errorf("command %q, want %q", why.Command, want)
	}
	if check := draftSection(res, "Check"); !check.Unchanged || check.Command != "" {
		t.Errorf("Check: %+v", check)
	}
	if res.Item != "S1" || res.OwnerNeeded != "" {
		t.Errorf("item/owner: %+v", res)
	}
	if rs, err := rig.store.List(); err != nil || len(rs) != 0 {
		t.Errorf("a draft is not a run: %v %v", rs, err)
	}
}

const draftRule = "Spec drafting and carving run the Spec draft row (r24)."

func TestSpecDraftRunsOnTheSpecDraftRow(t *testing.T) {
	rig := newSpecRig(t, rulesJSON(u11, draftRule))
	rig.draft = draftReportS1
	reg, err := registry.Load(rig.d.cfg.RegistryPath)
	if err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(reg.Projects[0].Path, "internal")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "a.go"), []byte("package internal\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := rig.specDraft(t, "S1"); err != nil {
		t.Fatal(err)
	}
	if len(rig.drafts) != 1 {
		t.Fatalf("draft rounds: %+v", rig.drafts)
	}
	// r24 is grok-spec/medium on Claude Code.
	if got := rig.drafts[0]; got.Vendor != "claude" || got.Model != "grok-spec" || got.Effort != "medium" {
		t.Errorf("draft row: %+v", got)
	}
	rig.readyReport = true
	if res := rig.check(t, "S1"); rig.item(res, "S1").Item == "" {
		t.Fatalf("spec check result %+v", res)
	}
	if reqs := rig.requests(); len(reqs) != 1 || reqs[0].Model != "sonnet-spec" || reqs[0].Effort != "low" {
		t.Errorf("spec check stays on r16: %+v", reqs)
	}
}

func TestSpecDraftApprovalRunsSlicerEditPerSection(t *testing.T) {
	rig := draftRig(t)
	if _, err := rig.specDraft(t, "S1"); err != nil {
		t.Fatal(err)
	}
	out, err := rig.specDraftApply("S1", "Why", "Implement")
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(out.Applied, []string{"Why", "Implement"}) {
		t.Errorf("applied %v", out.Applied)
	}
	reg, err := registry.Load(rig.d.cfg.RegistryPath)
	if err != nil {
		t.Fatal(err)
	}
	project := reg.Projects[0].Path
	want := [][]string{
		{"edit", "S1", "--section", "Why", "--text=New why for S1.", "--render", "--json", "--lean", "--root", project},
		{"edit", "S1", "--section", "Implement", "--text=1. Do a.", "--render", "--json", "--lean", "--root", project},
	}
	if got := rig.edits(); !reflect.DeepEqual(got, want) {
		t.Fatalf("edits %v, want %v", got, want)
	}
	// The section the owner did not approve was never written.
	for _, e := range rig.edits() {
		if e[3] == "Failing tests" {
			t.Errorf("an unapproved section was edited: %v", e)
		}
	}
	// An applied section is not applied twice.
	if _, err := rig.specDraftApply("S1", "Why"); err == nil || ipc.ErrorOf(err).Code != CodeRefused {
		t.Errorf("a second approval of Why: %v", err)
	}
	if len(rig.edits()) != 2 {
		t.Errorf("a refused approval edited: %v", rig.edits())
	}
	// The third section can still be approved later, on its own.
	if _, err := rig.specDraftApply("S1", "Failing tests"); err != nil || len(rig.edits()) != 3 {
		t.Errorf("the third section: %v, %d edits", err, len(rig.edits()))
	}
}

// The CLI and the TUI approve one section for each call. With real slicer the
// first edit changes `slicer show`, so the second call passes only because the
// first one took the new fingerprint. Here `slicer show S1` answers in turn: the
// spec at the draft, before and after the first edit, and before and after the
// second.
func TestSpecDraftSecondApprovalAfterARealEdit(t *testing.T) {
	spec := func(why string) string {
		return `{"id":"S1","title":"T","slice":{"id":"S1","title":"T","sections":[{"heading":"Why","body":"` + why + `"}]}}`
	}
	seq := []clitest.Reply{{Stdout: spec("v0")}, {Stdout: spec("v0")}, {Stdout: spec("v1")}, {Stdout: spec("v1")}, {Stdout: spec("v2")}}
	rig := draftRig(t, clitest.Route{Tool: "slicer", Args: []string{"show", "S1"}, Prefix: true, Seq: seq})
	if _, err := rig.specDraft(t, "S1"); err != nil {
		t.Fatal(err)
	}
	if _, err := rig.specDraftApply("S1", "Why"); err != nil {
		t.Fatalf("the first approval: %v", err)
	}
	if _, err := rig.specDraftApply("S1", "Failing tests"); err != nil {
		t.Fatalf("the second approval after a real edit: %v", err)
	}
	if edits := rig.edits(); len(edits) != 2 || edits[0][3] != "Why" || edits[1][3] != "Failing tests" {
		t.Fatalf("edits %v", edits)
	}
}

func TestSpecDraftRefusesAChangedSpec(t *testing.T) {
	rig := draftRig(t)
	if _, err := rig.specDraft(t, "S1"); err != nil {
		t.Fatal(err)
	}
	rig.setSpec(t, "S1", "why S1, changed after the draft")
	_, err := rig.specDraftApply("S1", "Why")
	if err == nil || ipc.ErrorOf(err).Code != CodeRefused || !strings.Contains(err.Error(), "spec changed since the draft") {
		t.Fatalf("approval after a spec change: %v", err)
	}
	if edits := rig.edits(); len(edits) != 0 {
		t.Fatalf("a refused approval edited: %v", edits)
	}

	// Nothing to approve before a draft, and nothing for a section the draft
	// left unchanged or that has a problem.
	rig = draftRig(t)
	if _, err := rig.specDraftApply("S1", "Why"); err == nil || ipc.ErrorOf(err).Code != CodeRefused {
		t.Errorf("approval with no draft: %v", err)
	}
	if err := os.WriteFile(filepath.Join(rig.root, "S1.json"), []byte(`{"id":"S1","title":"T","slice":{"id":"S1","title":"T","sections":[{"heading":"Why","body":"why S1"},{"heading":"Files","body":"- `+"`internal/a.go`"+`"}]}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	rig.draft = strings.Replace(draftReportS1, "- `internal/b.go` (new)", "- `internal/gone.go`", 1)
	res, err := rig.specDraft(t, "S1")
	if err != nil {
		t.Fatal(err)
	}
	if files := draftSection(res, "Files"); len(files.Problems) != 1 || !strings.Contains(files.Problems[0], "internal/gone.go") {
		t.Fatalf("Files problems: %+v", files)
	}
	for _, name := range []string{"Files", "Check", "Nope"} {
		if _, err := rig.specDraftApply("S1", name); err == nil || ipc.ErrorOf(err).Code != CodeRefused {
			t.Errorf("approval of %s: %v", name, err)
		}
	}
	if edits := rig.edits(); len(edits) != 0 {
		t.Fatalf("a refused approval edited: %v", edits)
	}
}

// TestSpecDraftRewrapPhraseIsAnAdvisory: a draft whose changed Check holds a
// rewrap phrase warning gives it as a note, not a problem, and the Check section
// still applies (S1312, adj 1375).
func TestSpecDraftRewrapPhraseIsAnAdvisory(t *testing.T) {
	stubGrepOnPATH(t)
	const warning = `Check entry "grep -n 'a b' internal/a.go": Implement says to rewrap, and a single-line phrase can split across lines; match one word, or use rg -U with \s+ between the words.`
	rig := draftRig(t)
	rig.draft = strings.Replace(draftReportS1, "1. Do a.", "Rewrap the paragraph's last lines.", 1)
	rig.draft = strings.Replace(rig.draft, "## Section Check\nunchanged", "## Section Check\nAcceptance: the owner sees the phrase found in the module.\n- `grep -n 'a b' internal/a.go`", 1)
	res, err := rig.specDraft(t, "S1")
	if err != nil {
		t.Fatal(err)
	}
	check := draftSection(res, "Check")
	if len(check.Problems) != 0 || !reflect.DeepEqual(check.Advisories, []string{warning}) {
		t.Fatalf("Check problems %q, advisories %q; want none, and the warning as an advisory", check.Problems, check.Advisories)
	}
	if _, err := rig.specDraftApply("S1", "Check"); err != nil {
		t.Fatalf("approval of a section with only an advisory: %v", err)
	}
	if edits := rig.edits(); len(edits) != 1 || edits[0][3] != "Check" {
		t.Fatalf("edits %v", edits)
	}
}

// The reply scores the current text with the draft's own code checks, so the two
// can be compared. Only a problem of the draft refuses an approval (S1588).
func TestSpecDraftShowsCurrentProblems(t *testing.T) {
	spec := `{"id":"S1","title":"T","slice":{"id":"S1","title":"T","sections":[` +
		`{"heading":"Why","body":"why S1"},` +
		`{"heading":"Files","body":"- internal/a.go, the code"},` +
		`{"heading":"Check","body":"- ` + "`go vet ./...`" + `"}]}}`
	rig := draftRig(t, clitest.Route{Tool: "slicer", Args: []string{"show", "S1"}, Prefix: true, Stdout: spec})
	rig.draft = strings.Replace(draftReportS1, "- `TestA`", "- TestA", 1)
	res, err := rig.specDraft(t, "S1")
	if err != nil {
		t.Fatal(err)
	}
	wire, err := json.Marshal(res)
	if err != nil {
		t.Fatal(err)
	}
	var reply struct {
		Sections []struct {
			Name            string   `json:"name"`
			Problems        []string `json:"problems"`
			CurrentProblems []string `json:"current_problems"`
		} `json:"sections"`
	}
	if err := json.Unmarshal(wire, &reply); err != nil {
		t.Fatal(err)
	}
	current, problems := map[string][]string{}, map[string][]string{}
	for _, s := range reply.Sections {
		if s.CurrentProblems != nil {
			current[s.Name] = s.CurrentProblems
		}
		if s.Problems != nil {
			problems[s.Name] = s.Problems
		}
	}
	// Check is unchanged in the draft and still scored.
	wantCurrent := map[string][]string{
		"Files": {"Files item has no backticked path at its start: - internal/a.go, the code"},
		"Check": {"Check opens with a command; open it with a plain acceptance line that says what the owner sees when the slice is done"},
	}
	if !reflect.DeepEqual(current, wantCurrent) {
		t.Fatalf("current_problems %q, want %q", current, wantCurrent)
	}
	wantProblems := map[string][]string{"Failing tests": {"Failing tests names no test in backticks"}}
	if !reflect.DeepEqual(problems, wantProblems) {
		t.Fatalf("problems %q, want %q", problems, wantProblems)
	}
	if _, err := rig.specDraftApply("S1", "Failing tests"); err == nil || ipc.ErrorOf(err).Code != CodeRefused || !strings.Contains(err.Error(), "names no test in backticks") {
		t.Fatalf("approval of a section with a shape problem: %v", err)
	}
	if edits := rig.edits(); len(edits) != 0 {
		t.Fatalf("a refused approval edited: %v", edits)
	}
	// A problem of the current text never blocks the approval of its draft.
	if _, err := rig.specDraftApply("S1", "Files"); err != nil {
		t.Fatalf("approval of Files, whose current text has a problem: %v", err)
	}
}

// An item with no slice spec has no section to replace; slicer promote makes the
// outline first. The draft is refused, and the role does not run.
func TestSpecDraftRefusesAnItemWithNoSliceSpec(t *testing.T) {
	rig := draftRig(t)
	if err := os.WriteFile(filepath.Join(rig.root, "S2.json"), []byte(`{"id":"S2","title":"T","slice":null}`), 0o644); err != nil {
		t.Fatal(err)
	}
	_, err := rig.specDraft(t, "S2")
	if err == nil || ipc.ErrorOf(err).Code != CodeRefused || !strings.Contains(err.Error(), "slicer promote S2") {
		t.Fatalf("a draft of an item with no spec: %v", err)
	}
	if len(rig.drafts) != 0 {
		t.Errorf("the role ran for an item with no spec: %d rounds", len(rig.drafts))
	}
}

func TestSpecDraftRoleIsReadOnly(t *testing.T) {
	// Script the git calls; HEAD stays unchanged. Each draft makes five: HEAD, the
	// status twice before the role, the status after it, and HEAD again. The first
	// draft is clean; in the second, the status after the role (the 4th call of
	// the draft, the 9th in all) shows a change.
	seq := make([]clitest.Reply, 15)
	seq[8] = clitest.Reply{Stdout: " M a.go\n"}
	rig := draftRig(t, clitest.Route{Tool: "git", Args: []string{"-C"}, Prefix: true, Seq: seq})
	if _, err := rig.specDraft(t, "S1"); err != nil {
		t.Fatalf("the clean draft: %v", err)
	}
	_, err := rig.specDraft(t, "S1")
	if err == nil || !strings.Contains(err.Error(), "changed the tree") {
		t.Fatalf("error %v", err)
	}
	// The stopped draft keeps no proposal, and the proposal of the draft before it
	// is gone too.
	if _, err := rig.specDraftApply("S1", "Why"); err == nil || ipc.ErrorOf(err).Code != CodeRefused {
		t.Errorf("approval after a failed draft: %v", err)
	}
	if edits := rig.edits(); len(edits) != 0 {
		t.Fatalf("edits after a failed draft: %v", edits)
	}
}

// S730 (adj 759, draft.answer-fold): spec.draft with Answers files each answer
// in adj and drafts again with the answers in the role's brief.

const (
	answerKey    = "cache.index-store"
	adjNoRecord  = `{"decided":[],"open":[],"closed":[]}`
	adjDecided77 = `{"decided":[{"id":77,"key":"cache.index-store"}],"open":[],"closed":[]}`
	adjDecided42 = `{"decided":[{"id":42,"key":"cache.index-store"}],"open":[],"closed":[]}`
	askedOwner   = "Question: Which store holds the index?\nOptions:\n1. file: one JSON file\n2. memory: rebuilt at each start\n" +
		"Recommend: 2 - nothing reads it across restarts\nDecision key: cache.index-store\n\n" +
		"Question: What names the flag?\nOptions:\n1. short: -x\n2. long: --extra\nRecommend: 2 - flags are spelled out\n"
)

// askingReport is a draft whose text waits on the owner's answers.
var askingReport = strings.Replace(strings.Replace(draftReportS1, "New why for S1.", "The store is set once the owner answers; see Owner needed.", 1),
	"## Owner needed\nnone\n", "## Owner needed\n"+askedOwner, 1)

// foldedReport is the redraft after the owner chose option memory.
var foldedReport = strings.Replace(draftReportS1, "New why for S1.", "The index lives in memory (option memory, adj 42).", 1)

// answerRig is a draft rig whose project uses adj and whose first draft asks
// two questions, the first with the key cache.index-store. Each `adj check` of
// that key answers the next of checks, and the last one for every call after.
func answerRig(t *testing.T, checks ...string) *specRig {
	t.Helper()
	return answerRigRoutes(t, nil, checks...)
}

// answerRigRoutes is answerRig with extra routes, which match before its own.
func answerRigRoutes(t *testing.T, extra []clitest.Route, checks ...string) *specRig {
	t.Helper()
	seq := make([]clitest.Reply, len(checks))
	for i, c := range checks {
		seq[i] = clitest.Reply{Stdout: c}
	}
	routes := append(append([]clitest.Route{}, extra...),
		clitest.Route{Tool: "adj", Args: []string{"contract", "--json"}, Prefix: true, Stdout: `{"contract":"adj-json v1","version":1,"pinned":null}`},
		clitest.Route{Tool: "adj", Args: []string{"check", answerKey, "--json"}, Prefix: true, Seq: seq},
		clitest.Route{Tool: "adj", Args: []string{"ask"}, Prefix: true, Stdout: "42\n"},
		clitest.Route{Tool: "adj", Args: []string{"decide"}, Prefix: true, Stdout: "42\n"})
	rig := draftRig(t, routes...)
	reg, err := registry.Load(rig.d.cfg.RegistryPath)
	if err != nil {
		t.Fatal(err)
	}
	reg.Projects[0].Adj = true
	if err := registry.Save(rig.d.cfg.RegistryPath, reg); err != nil {
		t.Fatal(err)
	}
	rig.d.runs.deps.Adj = adjcli.Client{Bin: rig.fake.Bin("adj")}
	rig.draft = askingReport
	return rig
}

func (r *specRig) specDraftAnswer(by string, answers ...string) (*SpecDraftResult, error) {
	raw, _ := json.Marshal(SpecDraftParams{Project: "p", Item: "S1", Answers: answers, By: by})
	v, err := r.d.handle(context.Background(), MethodSpecDraft, json.RawMessage(raw))
	if err != nil {
		return nil, err
	}
	return v.(*SpecDraftResult), nil
}

// adjCalls lists each adj call the fake saw, as one line of arguments.
func (r *specRig) adjCalls() []string {
	var out []string
	for _, c := range r.fake.CallsTo("adj") {
		out = append(out, strings.Join(c.Args, " "))
	}
	return out
}

// adjWrites counts the calls that file something in adj.
func (r *specRig) adjWrites() int {
	n := 0
	for _, c := range r.fake.CallsTo("adj") {
		if c.Args[0] == "ask" || c.Args[0] == "decide" {
			n++
		}
	}
	return n
}

func TestSpecDraftAnswerFilesAdjAndDrafts(t *testing.T) {
	rig := answerRig(t, adjNoRecord)
	first, err := rig.specDraft(t, "S1")
	if err != nil || !strings.Contains(first.OwnerNeeded, "Decision key: "+answerKey) {
		t.Fatalf("the first draft: %+v, %v", first, err)
	}
	rig.draft = foldedReport
	// Option 1 is not the recommended one, so the answers redraft (S2227).
	res, err := rig.specDraftAnswer("Jon Test", answerKey+"=1", "#2=1")
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"filed in adj: " + answerKey + " (adj 42)"}; !reflect.DeepEqual(res.Notices, want) {
		t.Errorf("notices %q, want %q", res.Notices, want)
	}
	if got := draftSection(res, "Why").Text; got != "The index lives in memory (option memory, adj 42)." {
		t.Errorf("Why %q: the result is not the redraft", got)
	}
	if res.OwnerNeeded != "" {
		t.Errorf("owner needed %q", res.OwnerNeeded)
	}
	// ask and decide name the owner who answered, and the label picked.
	var asks, decides string
	for _, c := range rig.adjCalls() {
		switch {
		case strings.HasPrefix(c, "ask "):
			asks = c
		case strings.HasPrefix(c, "decide "):
			decides = c
		}
	}
	if !strings.Contains(asks, "--key "+answerKey) || !strings.Contains(asks, "--by Jon Test") || !strings.Contains(asks, "--ref S1") {
		t.Errorf("ask: %q", asks)
	}
	if !strings.Contains(decides, "--text file: one JSON file") || !strings.Contains(decides, "--by Jon Test") {
		t.Errorf("decide: %q", decides)
	}
	// The role ran again, and its brief holds both answers.
	if len(rig.drafts) != 2 {
		t.Fatalf("%d draft rounds, want 2", len(rig.drafts))
	}
	brief := rig.drafts[1].Brief
	for _, want := range []string{"\n## Owner answers\n", "Which store holds the index? -> file: one JSON file [" + answerKey + ", adj 42]", "What names the flag? -> short: -x."} {
		if !strings.Contains(brief, want) {
			t.Errorf("redraft brief lacks %q", want)
		}
	}
	if strings.Contains(rig.drafts[0].Brief, "\n## Owner answers\n") {
		t.Error("the first draft's brief has an Owner answers section")
	}
	// Nothing was written to the spec, and the new draft is the one to approve.
	if edits := rig.edits(); len(edits) != 0 {
		t.Fatalf("answers made slicer edit calls: %v", edits)
	}
	if out, err := rig.specDraftApply("S1", "Why"); err != nil || !reflect.DeepEqual(out.Applied, []string{"Why"}) {
		t.Fatalf("approval of the new draft: %+v, %v", out, err)
	}
	if edits := rig.edits(); len(edits) != 1 || !strings.Contains(strings.Join(edits[0], " "), "--text=The index lives in memory (option memory, adj 42).") {
		t.Errorf("the approval did not apply the new text: %v", edits)
	}
}

func TestSpecDraftAnswerRefusesWhatItCannotMatch(t *testing.T) {
	rig := answerRig(t, adjNoRecord)
	if _, err := rig.specDraft(t, "S1"); err != nil {
		t.Fatal(err)
	}
	before := len(rig.adjCalls())
	for name, answers := range map[string][]string{
		"no equals sign":     {answerKey},
		"empty value":        {answerKey + "="},
		"blank value":        {answerKey + "=  \n"},
		"unknown key":        {"cache.other=1"},
		"a keyed #N":         {"#1=1"},
		"no question at #3":  {"#3=1"},
		"repeated key":       {answerKey + "=1", answerKey + "=2"},
		"range":              {answerKey + "=3"},
		"good then unknown":  {answerKey + "=1", "cache.other=1"},
		"good then no equal": {answerKey + "=1", "#2"},
	} {
		t.Run(name, func(t *testing.T) {
			_, err := rig.specDraftAnswer("Jon Test", answers...)
			if err == nil || ipc.ErrorOf(err).Code != CodeRefused {
				t.Fatalf("answers %q: %v", answers, err)
			}
			if got := len(rig.adjCalls()); got != before {
				t.Errorf("a refused answer made adj calls: %v", rig.adjCalls()[before:])
			}
			if len(rig.drafts) != 1 {
				t.Errorf("a refused answer ran the role: %d rounds", len(rig.drafts))
			}
			if name == "unknown key" && !strings.Contains(err.Error(), "no open question of S1 matches cache.other; accepted keys: cache.index-store, #2") {
				t.Errorf("unknown-key refusal does not list accepted keys: %v", err)
			}
		})
	}
	// The refusals leave the first draft in place.
	if _, err := rig.specDraftApply("S1", "Why"); err != nil {
		t.Errorf("approval after refused answers: %v", err)
	}

	// With no earlier draft there is nothing to answer.
	fresh := answerRig(t, adjNoRecord)
	if _, err := fresh.specDraftAnswer("Jon Test", answerKey+"=1"); err == nil || ipc.ErrorOf(err).Code != CodeRefused || !strings.Contains(err.Error(), "has no spec draft to answer; draft it first") {
		t.Errorf("answers with no draft: %v", err)
	}
	if len(fresh.adjCalls()) != 0 || len(fresh.drafts) != 0 {
		t.Errorf("a refusal with no draft ran %v, %d rounds", fresh.adjCalls(), len(fresh.drafts))
	}
	// A draft with no questions cannot take an answer either.
	none := answerRig(t, adjNoRecord)
	none.draft = draftReportS1
	if _, err := none.specDraft(t, "S1"); err != nil {
		t.Fatal(err)
	}
	if _, err := none.specDraftAnswer("Jon Test", answerKey+"=1"); err == nil || ipc.ErrorOf(err).Code != CodeRefused || !strings.Contains(err.Error(), "has no open questions to answer") || none.adjWrites() != 0 {
		t.Errorf("answers to a draft with no questions: %v", err)
	}
}

func TestSpecDraftAnswerLeavesADecidedKey(t *testing.T) {
	// The first call is the key check of the draft itself; the second is the answer's.
	rig := answerRig(t, adjNoRecord, adjDecided77)
	if _, err := rig.specDraft(t, "S1"); err != nil {
		t.Fatal(err)
	}
	rig.draft = foldedReport
	res, err := rig.specDraftAnswer("Jon Test", answerKey+"=1")
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"already decided in adj: " + answerKey + " (adj 77); not changed"}; !reflect.DeepEqual(res.Notices, want) {
		t.Errorf("notices %q, want %q", res.Notices, want)
	}
	if n := rig.adjWrites(); n != 0 {
		t.Errorf("%d adj writes for a decided key: %v", n, rig.adjCalls())
	}
	// The redraft still gets the answer, with the record that holds the key.
	if len(rig.drafts) != 2 || !strings.Contains(rig.drafts[1].Brief, "Which store holds the index? -> file: one JSON file ["+answerKey+", adj 77]") {
		t.Errorf("%d redraft rounds; the last brief lacks the answer with the record that holds the key", len(rig.drafts))
	}
}

func TestSpecDraftAnswerKeepsTheEarlierDraftWhenRedraftFails(t *testing.T) {
	// checks: the first draft's key check, the first answer, the repeated answer.
	rig := answerRig(t, adjNoRecord, adjNoRecord, adjDecided42)
	first, err := rig.specDraft(t, "S1")
	if err != nil {
		t.Fatal(err)
	}
	rig.draft = "this is not a draft report"
	if _, err := rig.specDraftAnswer("Jon Test", answerKey+"=1"); err == nil {
		t.Fatal("a malformed redraft did not fail")
	}
	if n := rig.adjWrites(); n != 2 {
		t.Fatalf("%d adj writes after the failed redraft, want ask and decide: %v", n, rig.adjCalls())
	}
	// The earlier draft is still there, with its questions: it can be approved,
	// and answered again.
	if got := draftSection(first, "Why").Text; got == "" {
		t.Fatalf("first draft: %+v", first)
	}
	rig.draft = foldedReport
	res, err := rig.specDraftAnswer("Jon Test", answerKey+"=1")
	if err != nil {
		t.Fatalf("repeating the call: %v", err)
	}
	if want := []string{"already decided in adj: " + answerKey + " (adj 42); not changed"}; !reflect.DeepEqual(res.Notices, want) {
		t.Errorf("notices %q, want %q", res.Notices, want)
	}
	if n := rig.adjWrites(); n != 2 {
		t.Errorf("%d adj writes after the repeat, want no more: %v", n, rig.adjCalls())
	}

	// And an earlier draft that is kept can be approved after the failure.
	other := answerRig(t, adjNoRecord, adjNoRecord)
	if _, err := other.specDraft(t, "S1"); err != nil {
		t.Fatal(err)
	}
	other.draft = "this is not a draft report"
	if _, err := other.specDraftAnswer("Jon Test", answerKey+"=1"); err == nil {
		t.Fatal("a malformed redraft did not fail")
	}
	if out, err := other.specDraftApply("S1", "Why"); err != nil || len(out.Applied) != 1 {
		t.Fatalf("approval of the kept draft: %+v, %v", out, err)
	}
	if edits := other.edits(); len(edits) != 1 || !strings.Contains(strings.Join(edits[0], " "), "set once the owner answers") {
		t.Errorf("the kept draft's text was not applied: %v", edits)
	}
}

// The registry's file_answers setting turns filing off, as for a spec check's
// answers; the redraft still gets the answer.
func TestSpecDraftAnswerHonoursFileAnswersOff(t *testing.T) {
	rig := answerRig(t, adjNoRecord)
	reg, err := registry.Load(rig.d.cfg.RegistryPath)
	if err != nil {
		t.Fatal(err)
	}
	off := false
	reg.FileAnswers = &off
	if err := registry.Save(rig.d.cfg.RegistryPath, reg); err != nil {
		t.Fatal(err)
	}
	if _, err := rig.specDraft(t, "S1"); err != nil {
		t.Fatal(err)
	}
	before := len(rig.adjCalls())
	rig.draft = foldedReport
	res, err := rig.specDraftAnswer("Jon Test", answerKey+"=1")
	if err != nil {
		t.Fatal(err)
	}
	if n := len(rig.adjCalls()) - before; n != 0 {
		t.Errorf("%d adj calls with file_answers off: %v", n, rig.adjCalls()[before:])
	}
	if len(res.Notices) != 0 || len(rig.drafts) != 2 || !strings.Contains(rig.drafts[1].Brief, "Which store holds the index? -> file: one JSON file ["+answerKey+"]") {
		t.Errorf("notices %q, %d rounds", res.Notices, len(rig.drafts))
	}
}

// A project without adj files nothing and says so; the redraft still gets the
// answer.
func TestSpecDraftAnswerWithoutAdjFilesNothing(t *testing.T) {
	rig := answerRig(t, adjNoRecord)
	reg, err := registry.Load(rig.d.cfg.RegistryPath)
	if err != nil {
		t.Fatal(err)
	}
	reg.Projects[0].Adj = false
	if err := registry.Save(rig.d.cfg.RegistryPath, reg); err != nil {
		t.Fatal(err)
	}
	if _, err := rig.specDraft(t, "S1"); err != nil {
		t.Fatal(err)
	}
	rig.draft = foldedReport
	res, err := rig.specDraftAnswer("Jon Test", answerKey+"=1")
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"no adj in this project; not filed in adj: " + answerKey}; !reflect.DeepEqual(res.Notices, want) {
		t.Errorf("notices %q, want %q", res.Notices, want)
	}
	if n := len(rig.adjCalls()); n != 0 {
		t.Errorf("%d adj calls: %v", n, rig.adjCalls())
	}
	if len(rig.drafts) != 2 || !strings.Contains(rig.drafts[1].Brief, "Which store holds the index? -> file: one JSON file ["+answerKey+"]") {
		t.Errorf("%d rounds; the redraft brief lacks the answer without a record", len(rig.drafts))
	}
}

// markedReport is a draft whose Why cites question 1 and whose Implement cites
// question 2, as the role marks a part that depends on an open question (S2227,
// adj 1490). Its Owner needed text is askedOwner.
var markedReport = strings.Replace(strings.Replace(strings.Replace(draftReportS1,
	"New why for S1.", "The index lives in memory, as {adj #1} decided.", 1),
	"1. Do a.", "1. Read the flag as {adj #2} sets it.", 1),
	"## Owner needed\nnone\n", "## Owner needed\n"+askedOwner, 1)

// draftFileExists reports whether the saved draft file of S1 is on disk (S2227).
func draftFileExists(rig *specRig) bool {
	_, err := os.Stat(rig.d.draftFile("p", "S1"))
	return err == nil
}

// S2227 (adj 1485, adj 1490, draft.answer-apply): answering every question with its
// recommended option files the decision and cites it in the sections, and no new
// draft runs. A question with no key has no record, so its mark is an owner answer.
func TestSpecDraftAnswerRecommendedRunsNoDraft(t *testing.T) {
	rig := answerRig(t, adjNoRecord)
	rig.draft = markedReport
	if _, err := rig.specDraft(t, "S1"); err != nil {
		t.Fatal(err)
	}
	if !draftFileExists(rig) {
		t.Fatal("the draft with open questions is not saved")
	}
	res, err := rig.specDraftAnswer("Jon Test", answerKey+"=2", "#2=2")
	if err != nil {
		t.Fatal(err)
	}
	if len(rig.drafts) != 1 {
		t.Fatalf("%d draft rounds, want the first only", len(rig.drafts))
	}
	// One ask and one decide: the keyed question. The flag question has no key.
	if n := rig.adjWrites(); n != 2 {
		t.Errorf("%d adj writes, want one ask and one decide: %v", n, rig.adjCalls())
	}
	if want := []string{"filed in adj: " + answerKey + " (adj 42)"}; !reflect.DeepEqual(res.Notices, want) {
		t.Errorf("notices %q, want %q", res.Notices, want)
	}
	if res.OwnerNeeded != "" {
		t.Errorf("owner needed %q, want none", res.OwnerNeeded)
	}
	why, implement := draftSection(res, "Why"), draftSection(res, "Implement")
	if why.Text != "The index lives in memory, as adj 42 decided." || implement.Text != "1. Read the flag as owner answer sets it." {
		t.Fatalf("Why %q, Implement %q: the marks are not cited", why.Text, implement.Text)
	}
	for _, s := range []SpecDraftSectionView{why, implement} {
		if strings.Contains(s.Text, "{adj") || len(s.Problems) != 0 || !strings.Contains(s.Command, s.Text) {
			t.Errorf("%s: text %q, problems %q, command %q", s.Name, s.Text, s.Problems, s.Command)
		}
	}
	if draftFileExists(rig) {
		t.Error("the saved draft is kept after its last question is answered")
	}
	if out, err := rig.specDraftApply("S1", "Why", "Implement"); err != nil || !reflect.DeepEqual(out.Applied, []string{"Why", "Implement"}) {
		t.Fatalf("approval of the cited sections: %+v, %v", out, err)
	}
	edits := rig.edits()
	if len(edits) != 2 || !strings.Contains(strings.Join(edits[0], " "), "--text=The index lives in memory, as adj 42 decided.") || !strings.Contains(strings.Join(edits[1], " "), "--text=1. Read the flag as owner answer sets it.") {
		t.Errorf("the approval did not apply the cited text: %v", edits)
	}
}

// S2227 (adj 1490): a recommended answer to one of two questions runs no draft. The
// other question stays under Owner needed and its mark takes the number it has now.
// A later answer that is not recommended redrafts once, and its brief holds both
// answers.
func TestSpecDraftAnswerPartOfTheQuestions(t *testing.T) {
	rig := answerRig(t, adjNoRecord)
	rig.draft = markedReport
	if _, err := rig.specDraft(t, "S1"); err != nil {
		t.Fatal(err)
	}
	res, err := rig.specDraftAnswer("Jon Test", answerKey+"=2")
	if err != nil {
		t.Fatal(err)
	}
	if len(rig.drafts) != 1 {
		t.Fatalf("%d draft rounds, want the first only", len(rig.drafts))
	}
	if strings.Contains(res.OwnerNeeded, "Which store holds the index?") || !strings.Contains(res.OwnerNeeded, "What names the flag?") {
		t.Fatalf("owner needed %q: want only the flag question", res.OwnerNeeded)
	}
	implement := draftSection(res, "Implement")
	if implement.Text != "1. Read the flag as {adj #1} sets it." || len(implement.Problems) != 1 || !strings.Contains(implement.Problems[0], "What names the flag?") {
		t.Errorf("Implement %q, problems %q: its mark should take number 1", implement.Text, implement.Problems)
	}
	if _, err := rig.specDraftApply("S1", "Implement"); err == nil || ipc.ErrorOf(err).Code != CodeRefused {
		t.Errorf("approval of the section that still waits: %v", err)
	}
	rig.draft = foldedReport
	if _, err := rig.specDraftAnswer("Jon Test", "#1=1"); err != nil {
		t.Fatal(err)
	}
	if len(rig.drafts) != 2 {
		t.Fatalf("%d draft rounds, want one redraft", len(rig.drafts))
	}
	brief := rig.drafts[1].Brief
	for _, want := range []string{"Which store holds the index? -> memory: rebuilt at each start [" + answerKey + ", adj 42]", "What names the flag? -> short: -x."} {
		if !strings.Contains(brief, want) {
			t.Errorf("redraft brief lacks %q", want)
		}
	}
}

// S2227 (adj 1490): a recommended answer redrafts, and cites nothing, when the spec
// changed since the draft, or when adj holds the key with another decision. It cites
// the record, with no redraft, when adj holds the same decision.
func TestSpecDraftAnswerRedraftsWhenItCannotCite(t *testing.T) {
	const cited = "Which store holds the index? -> memory: rebuilt at each start [" + answerKey + ", adj 42]"
	showRoute := func(t *testing.T, decision string) []clitest.Route {
		return []clitest.Route{{Tool: "adj", Args: []string{"show", "42"}, Prefix: true, Stdout: adjShow(t, 42, answerKey, "Which store holds the index?", decision)}}
	}
	t.Run("the spec changed", func(t *testing.T) {
		rig := answerRig(t, adjNoRecord)
		rig.draft = markedReport
		if _, err := rig.specDraft(t, "S1"); err != nil {
			t.Fatal(err)
		}
		rig.setSpec(t, "S1", "why S1, changed after the draft")
		rig.draft = foldedReport
		if _, err := rig.specDraftAnswer("Jon Test", answerKey+"=2", "#2=2"); err != nil {
			t.Fatal(err)
		}
		if len(rig.drafts) != 2 || !strings.Contains(rig.drafts[1].Brief, cited) {
			t.Errorf("%d draft rounds; the redraft brief lacks the recorded answer", len(rig.drafts))
		}
	})
	t.Run("adj holds another decision", func(t *testing.T) {
		rig := answerRigRoutes(t, showRoute(t, "file: one JSON file"), adjNoRecord, adjDecided42)
		rig.draft = markedReport
		if _, err := rig.specDraft(t, "S1"); err != nil {
			t.Fatal(err)
		}
		rig.draft = foldedReport
		if _, err := rig.specDraftAnswer("Jon Test", answerKey+"=2", "#2=2"); err != nil {
			t.Fatal(err)
		}
		if n := rig.adjWrites(); n != 0 || len(rig.drafts) != 2 || !strings.Contains(rig.drafts[1].Brief, cited) {
			t.Errorf("%d adj writes, %d draft rounds; want no write and one redraft: %v", n, len(rig.drafts), rig.adjCalls())
		}
	})
	t.Run("adj holds the same decision", func(t *testing.T) {
		rig := answerRigRoutes(t, showRoute(t, "memory: rebuilt at each start"), adjNoRecord, adjDecided42)
		rig.draft = markedReport
		if _, err := rig.specDraft(t, "S1"); err != nil {
			t.Fatal(err)
		}
		res, err := rig.specDraftAnswer("Jon Test", answerKey+"=2", "#2=2")
		if err != nil {
			t.Fatal(err)
		}
		if n := rig.adjWrites(); n != 0 || len(rig.drafts) != 1 || draftSection(res, "Why").Text != "The index lives in memory, as adj 42 decided." {
			t.Errorf("%d adj writes, %d draft rounds, Why %q; want the record cited with no redraft", n, len(rig.drafts), draftSection(res, "Why").Text)
		}
	})
}

// S2227 (adj 1490): a section with a mark that no answer has replaced is a problem
// that names its question, so spec.draft-apply refuses it and writes nothing. A
// section with no mark still applies.
func TestSpecDraftApplyRefusesAMarkedSection(t *testing.T) {
	rig := answerRig(t, adjNoRecord)
	rig.draft = markedReport
	res, err := rig.specDraft(t, "S1")
	if err != nil {
		t.Fatal(err)
	}
	if why := draftSection(res, "Why"); len(why.Problems) != 1 || !strings.Contains(why.Problems[0], "Which store holds the index?") {
		t.Fatalf("Why problems %q: want the unanswered question named", why.Problems)
	}
	if _, err := rig.specDraftApply("S1", "Why"); err == nil || ipc.ErrorOf(err).Code != CodeRefused || !strings.Contains(err.Error(), "has a problem and cannot be applied") {
		t.Fatalf("approval of a marked section: %v", err)
	}
	if edits := rig.edits(); len(edits) != 0 {
		t.Fatalf("a refused approval edited: %v", edits)
	}
	if _, err := rig.specDraftApply("S1", "Failing tests"); err != nil || len(rig.edits()) != 1 {
		t.Errorf("approval of a section with no mark: %v, %d edits", err, len(rig.edits()))
	}
}

// S2227 (adj 1490, draft.answer-store, *proposed*): a draft that waits for an answer
// is kept in the item's spec folder. With the daemon's memory of drafts cleared, as
// after a restart, a recommended answer still cites the record and runs no draft.
func TestSpecDraftAnswerSurvivesARestart(t *testing.T) {
	rig := answerRig(t, adjNoRecord)
	rig.draft = markedReport
	if _, err := rig.specDraft(t, "S1"); err != nil {
		t.Fatal(err)
	}
	rig.d.runs.mu.Lock()
	rig.d.runs.drafts = map[string]specDraftEntry{}
	rig.d.runs.mu.Unlock()
	res, err := rig.specDraftAnswer("Jon Test", answerKey+"=2", "#2=2")
	if err != nil {
		t.Fatal(err)
	}
	if len(rig.drafts) != 1 || draftSection(res, "Why").Text != "The index lives in memory, as adj 42 decided." {
		t.Errorf("%d draft rounds, Why %q; want the cited answer with no draft", len(rig.drafts), draftSection(res, "Why").Text)
	}
}

// S2227 (adj 1490): a section applied before a recommended answer is not offered
// again. The answer returns that section as unchanged, with the text the owner
// applied as its current text, and the sections still to apply go in one call with
// no refusal.
func TestSpecDraftAnswerAfterAnApplyDoesNotOfferIt(t *testing.T) {
	rig := answerRig(t, adjNoRecord)
	rig.draft = markedReport
	if _, err := rig.specDraft(t, "S1"); err != nil {
		t.Fatal(err)
	}
	if _, err := rig.specDraftApply("S1", "Failing tests"); err != nil {
		t.Fatal(err)
	}
	res, err := rig.specDraftAnswer("Jon Test", answerKey+"=2", "#2=2")
	if err != nil {
		t.Fatal(err)
	}
	if len(rig.drafts) != 1 {
		t.Fatalf("%d draft rounds, want the first only", len(rig.drafts))
	}
	applied := draftSection(res, "Failing tests")
	if !applied.Unchanged || applied.Text != "" || applied.Command != "" || len(applied.Problems) != 0 || applied.Current != "- `TestA`: a asserts b." {
		t.Errorf("the applied section is offered again: %+v", applied)
	}
	if !strings.Contains(strings.Join(res.Notices, "\n"), "already applied: Failing tests") {
		t.Errorf("notices %q lack the applied section", res.Notices)
	}
	var names []string
	for _, s := range res.Sections {
		if !s.Unchanged && len(s.Problems) == 0 {
			names = append(names, s.Name)
		}
	}
	if slices.Contains(names, "Failing tests") || !slices.Contains(names, "Why") || !slices.Contains(names, "Implement") {
		t.Fatalf("sections to apply %q: want Why and Implement, not the applied one", names)
	}
	out, err := rig.specDraftApply("S1", names...)
	if err != nil || !reflect.DeepEqual(out.Applied, names) {
		t.Fatalf("approval of the rest: %+v, %v", out, err)
	}
	if n := len(rig.edits()); n != 1+len(names) {
		t.Errorf("%d slicer edits, want the first apply and each of %q: %v", n, names, rig.edits())
	}
	if _, err := rig.specDraftApply("S1", "Failing tests"); err == nil || !strings.Contains(err.Error(), "already applied") {
		t.Errorf("a second approval of the applied section: %v, want already applied", err)
	}
}
