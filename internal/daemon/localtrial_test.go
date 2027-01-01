// SPDX-License-Identifier: GPL-3.0-or-later

package daemon

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/squalor-xyz/ork/internal/clitest"
	"github.com/squalor-xyz/ork/internal/engine"
	"github.com/squalor-xyz/ork/internal/ipc"
	"github.com/squalor-xyz/ork/internal/registry"
	"github.com/squalor-xyz/ork/internal/runrec"
)

func TestSetProjectLocalTrialStampsSetAtWhileRunsAreUnfinished(t *testing.T) {
	d, store, p := runDaemon(t, nil)
	if _, err := store.Create(runrec.Record{ID: "paused-run", Project: p.Name, State: runrec.StatePaused}); err != nil {
		t.Fatal(err)
	}
	clock := &fakeClock{}
	d.cfg.Clock = clock
	set := func(t *testing.T, raw string) (SetProjectResult, error) {
		t.Helper()
		got, err := d.handle(context.Background(), MethodProjectsSet, json.RawMessage(raw))
		if err != nil {
			return SetProjectResult{}, err
		}
		res, ok := got.(SetProjectResult)
		if !ok {
			t.Fatalf("result: %#v", got)
		}
		return res, nil
	}
	res, err := set(t, `{"name":"p","local_trial":"M:3"}`)
	if err != nil {
		t.Fatal(err)
	}
	if res.Project.LocalTrial == nil || res.Project.LocalTrial.Size != "M" || res.Project.LocalTrial.Runs != 3 || res.Project.LocalTrial.SetAt.IsZero() {
		t.Fatalf("local trial: %+v", res.Project.LocalTrial)
	}
	first := res.Project.LocalTrial.SetAt
	clock.Advance(time.Hour)
	res, err = set(t, `{"name":"p","local_trial":"M:3"}`)
	if err != nil {
		t.Fatal(err)
	}
	if res.Project.LocalTrial == nil || !res.Project.LocalTrial.SetAt.After(first) {
		t.Fatalf("re-set stamp: %+v, first %v", res.Project.LocalTrial, first)
	}
	res, err = set(t, `{"name":"p","local_trial":""}`)
	if err != nil {
		t.Fatal(err)
	}
	if res.Project.LocalTrial != nil {
		t.Fatalf("empty value should clear: %+v", res.Project.LocalTrial)
	}
	loaded, err := registry.Load(d.registryPath())
	if err != nil {
		t.Fatal(err)
	}
	if loaded.Projects[0].LocalTrial != nil {
		t.Fatalf("saved registry should have no local_trial: %+v", loaded.Projects[0].LocalTrial)
	}
	if _, err := set(t, `{"name":"p","local_trial":"M:0"}`); err == nil {
		t.Fatal("bad value accepted")
	} else {
		var re *ipc.Error
		if !errors.As(err, &re) || re.Code != CodeBadParams || !strings.Contains(re.Message, "local_trial") {
			t.Fatalf("bad value: %v", err)
		}
	}
}

const trialMatrixShow = `{"rows":[
{"id":"r40","role":"implementer","when":{"size":["S"],"effort":[1,2]},"agent":"claude-local","vendor":"Local","model":"qwen3.8-27b","reasoning":"low"},
{"id":"r41","role":"implementer","when":{"size":["S"]},"agent":"codex-local","vendor":"Local","model":"qwen3.8-27b","reasoning":"low"},
{"id":"r42","role":"implementer","when":{"sliver":true},"agent":"claude-local","vendor":"Local","model":"sliver-model","reasoning":"low"},
{"id":"r43","role":"implementer","when":{"split":true},"agent":"claude-local","vendor":"Local","model":"split-model","reasoning":"low"},
{"id":"r52","role":"implementer","when":{"size":["M","L"]},"agent":"Claude Code","vendor":"Claude","model":"haiku","reasoning":"high"},
{"id":"r5","role":"reviewer","when":{},"agent":"Claude Code","vendor":"Claude","model":"opus","reasoning":"medium"}],
"rules":[]}`

const trialRecommend = `{"roles":[
{"role":"implementer","row":{"id":"r52","agent":"Claude Code","vendor":"Claude","model":"haiku","reasoning":"high"}},
{"role":"reviewer","row":{"id":"r5","agent":"Claude Code","vendor":"Claude","model":"opus","reasoning":"medium"}},
{"role":"architect","row":null,"alternatives":[]}]}`

// trialDaemon plans S1 of the given size and effort from a show file, with
// children, and the whole-slice local matrix rows limited to size S. When
// trial is set it turns the project trial on through the daemon handler.
func trialDaemon(t *testing.T, launchers bool, show string, children string, trial string) (*Daemon, *runrec.Store) {
	t.Helper()
	if launchers {
		localLaunchers(t)
	}
	dir := t.TempDir()
	showFile := filepath.Join(dir, "show.json")
	if err := os.WriteFile(showFile, []byte(show), 0o644); err != nil {
		t.Fatal(err)
	}
	d, store, _ := runDaemon(t, nil,
		clitest.Route{Tool: "slicer", Args: []string{"relay-roles", "recommend"}, Prefix: true, Stdout: trialRecommend},
		clitest.Route{Tool: "slicer", Args: []string{"relay-roles", "show"}, Prefix: true, Stdout: trialMatrixShow},
		clitest.Route{Tool: "slicer", Args: []string{"show"}, Prefix: true, File: showFile},
		clitest.Route{Tool: "slicer", Args: []string{"list", "--parent"}, Prefix: true, Stdout: children},
	)
	if trial != "" {
		if _, err := d.handle(context.Background(), MethodProjectsSet, json.RawMessage(fmt.Sprintf(`{"name":"p","local_trial":%q}`, trial))); err != nil {
			t.Fatal(err)
		}
	}
	return d, store
}

func trialShow(size string, effort int, paths []string) string {
	pathsJSON, err := json.Marshal(paths)
	if err != nil {
		panic(err)
	}
	return fmt.Sprintf(`{"id":"S1","title":"T","fields":{"size":%q,"effort":%d},"paths":%s}`, size, effort, pathsJSON)
}

func TestPlanLocalTrialPutsLocalRowsFirstForASizeMSlice(t *testing.T) {
	d, _ := trialDaemon(t, true, trialShow("M", 1, []string{"internal/cli/a.go"}), `[]`, "M:3")
	plan, err := d.planRun(context.Background(), RunParams{Project: "p", Item: "S1", WellSpecified: true})
	if err != nil {
		t.Fatal(err)
	}
	chain := plan.Lineup[engine.RoleImplementer]
	if len(chain) != 3 || chain[0].Vendor != "claude-local" || chain[1].Vendor != "codex-local" || chain[2].Vendor != "claude" || chain[2].Model != "haiku" {
		t.Fatalf("implementer chain: %+v", chain)
	}
	for _, e := range chain {
		if e.Model == "sliver-model" || e.Model == "split-model" {
			t.Fatalf("sliver or split row present: %+v", chain)
		}
	}
	if plan.Carve {
		t.Fatal("trial plan carved")
	}
	if plan.LocalTrial != "M" {
		t.Fatalf("LocalTrial: %q", plan.LocalTrial)
	}
	if !strings.Contains(plan.Note, "trial run: size M, 3 of 3 runs left") || !strings.Contains(plan.Note, "S1 goes to the local implementer whole") {
		t.Fatalf("note: %q", plan.Note)
	}
}

// ork:passes-on-base
func TestPlanLocalTrialDoesNotApply(t *testing.T) {
	paths := []string{"internal/cli/a.go"}
	cases := []struct {
		name     string
		show     string
		children string
		params   func() RunParams
	}{
		{"another size", trialShow("S", 1, paths), `[]`, func() RunParams { return RunParams{Project: "p", Item: "S1", WellSpecified: true} }},
		{"effort 3", trialShow("M", 3, paths), `[]`, func() RunParams { return RunParams{Project: "p", Item: "S1", WellSpecified: true} }},
		{"no effort", trialShow("M", 0, paths), `[]`, func() RunParams { return RunParams{Project: "p", Item: "S1", WellSpecified: true} }},
		{"not well specified", trialShow("M", 1, paths), `[]`, func() RunParams { return RunParams{Project: "p", Item: "S1"} }},
		{"no Files paths", trialShow("M", 1, nil), `[]`, func() RunParams { return RunParams{Project: "p", Item: "S1", WellSpecified: true} }},
		{"implementer override", trialShow("M", 1, paths), `[]`, func() RunParams {
			return RunParams{Project: "p", Item: "S1", WellSpecified: true, Lineup: localImplementer}
		}},
		{"split run", trialShow("M", 1, paths), `[]`, func() RunParams { return RunParams{Project: "p", Item: "S1", WellSpecified: true, Split: true} }},
		{"slice has slivers", trialShow("M", 1, paths), `[{"id":"S1.1"}]`, func() RunParams { return RunParams{Project: "p", Item: "S1", WellSpecified: true} }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			d, _ := trialDaemon(t, true, tc.show, tc.children, "M:3")
			plan, err := d.planRun(context.Background(), tc.params())
			if err != nil {
				t.Fatal(err)
			}
			if plan.LocalTrial != "" || strings.Contains(plan.Note, "trial run:") {
				t.Fatalf("trial applied: mark %q note %q", plan.LocalTrial, plan.Note)
			}
		})
	}
	t.Run("no local launcher", func(t *testing.T) {
		t.Setenv("PATH", t.TempDir())
		d, _ := trialDaemon(t, false, trialShow("M", 1, paths), `[]`, "M:3")
		plan, err := d.planRun(context.Background(), RunParams{Project: "p", Item: "S1", WellSpecified: true})
		if err != nil {
			t.Fatal(err)
		}
		if plan.LocalTrial != "" || strings.Contains(plan.Note, "trial run:") {
			t.Fatalf("trial applied: mark %q note %q", plan.LocalTrial, plan.Note)
		}
	})
	t.Run("standalone sliver", func(t *testing.T) {
		localLaunchers(t)
		dir := t.TempDir()
		showFile := filepath.Join(dir, "show.json")
		if err := os.WriteFile(showFile, []byte(trialShow("M", 1, paths)), 0o644); err != nil {
			t.Fatal(err)
		}
		sliverRecommend := strings.Replace(trialRecommend, `{"roles":`, `{"sliver":true,"roles":`, 1)
		d, _, _ := runDaemon(t, nil,
			clitest.Route{Tool: "slicer", Args: []string{"relay-roles", "recommend"}, Prefix: true, Stdout: sliverRecommend},
			clitest.Route{Tool: "slicer", Args: []string{"relay-roles", "show"}, Prefix: true, Stdout: trialMatrixShow},
			clitest.Route{Tool: "slicer", Args: []string{"show"}, Prefix: true, File: showFile},
			clitest.Route{Tool: "slicer", Args: []string{"list", "--parent"}, Prefix: true, Stdout: `[]`},
		)
		if _, err := d.handle(context.Background(), MethodProjectsSet, json.RawMessage(`{"name":"p","local_trial":"M:3"}`)); err != nil {
			t.Fatal(err)
		}
		plan, err := d.planRun(context.Background(), RunParams{Project: "p", Item: "S1", WellSpecified: true})
		if err != nil {
			t.Fatal(err)
		}
		if plan.LocalTrial != "" || strings.Contains(plan.Note, "trial run:") {
			t.Fatalf("trial applied to a sliver: mark %q note %q", plan.LocalTrial, plan.Note)
		}
	})
}

func TestPlanLocalTrialCountsStartedAndPendingRuns(t *testing.T) {
	paths := []string{"internal/cli/a.go"}
	impl := runrec.RoleRecord{Role: string(engine.RoleImplementer), Vendor: "claude-local", Model: "qwen3.8-27b"}
	cases := []struct {
		name string
		rec  runrec.Record
		want bool
	}{
		{"started marked run", runrec.Record{ID: "used", Project: "p", LocalTrial: "M", State: runrec.StateImplement, Roles: []runrec.RoleRecord{impl}}, false},
		{"unfinished marked run without implementer round", runrec.Record{ID: "held", Project: "p", LocalTrial: "M", State: runrec.StatePaused}, false},
		{"stopped before any implementer round", runrec.Record{ID: "stopped", Project: "p", LocalTrial: "M", State: runrec.StateStopped}, true},
		{"created before SetAt", runrec.Record{ID: "old", Project: "p", LocalTrial: "M", State: runrec.StateImplement, Roles: []runrec.RoleRecord{impl}, CreatedAt: time.Date(2000, 1, 1, 0, 0, 0, 0, time.UTC)}, true},
		{"other project", runrec.Record{ID: "other", Project: "elsewhere", LocalTrial: "M", State: runrec.StateImplement, Roles: []runrec.RoleRecord{impl}}, true},
		{"unmarked", runrec.Record{ID: "plain", Project: "p", State: runrec.StateImplement, Roles: []runrec.RoleRecord{impl}}, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			d, store := trialDaemon(t, true, trialShow("M", 1, paths), `[]`, "M:1")
			if _, err := store.Create(tc.rec); err != nil {
				t.Fatal(err)
			}
			if tc.name == "created before SetAt" {
				// Create stamps CreatedAt with now, so re-set the trial after
				// the record to put SetAt after it.
				if _, err := d.handle(context.Background(), MethodProjectsSet, json.RawMessage(`{"name":"p","local_trial":"M:1"}`)); err != nil {
					t.Fatal(err)
				}
			}
			plan, err := d.planRun(context.Background(), RunParams{Project: "p", Item: "S1", WellSpecified: true})
			if err != nil {
				t.Fatal(err)
			}
			if got := plan.LocalTrial == "M"; got != tc.want {
				t.Fatalf("trial applies %v, want %v (mark %q)", got, tc.want, plan.LocalTrial)
			}
		})
	}
}

func TestLocalTrialRunIsMarkedAndTheLastCountIsSpentOnce(t *testing.T) {
	d, store := trialDaemon(t, true, trialShow("M", 1, []string{"internal/cli/a.go"}), `[]`, "M:1")
	ctx := context.Background()
	plans := make([]*RunPlan, 0, 2)
	for _, item := range []string{"S1", "S2"} {
		plan, err := d.planRun(ctx, RunParams{Project: "p", Item: item, WellSpecified: true})
		if err != nil {
			t.Fatal(err)
		}
		if plan.LocalTrial != "M" {
			t.Fatalf("plan for %s not a trial plan: %+v", item, plan)
		}
		plans = append(plans, plan)
	}
	rec, _, _, err := d.admitRun(ctx, plans[0], RunParams{Project: "p", Item: "S1", WellSpecified: true}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if rec.LocalTrial != "M" {
		t.Fatalf("admitted record LocalTrial: %q", rec.LocalTrial)
	}
	// The admitted run holds the last count, so the second admission is refused.
	_, _, _, err = d.admitRun(ctx, plans[1], RunParams{Project: "p", Item: "S2", WellSpecified: true}, nil)
	if err == nil || !strings.Contains(err.Error(), "plan changed") {
		t.Fatalf("second admission: %v", err)
	}
	_ = store
}

func trialImpl(vendor, model string, minutes, tokens, prompt, context int) runrec.RoleRecord {
	r := usageRole("implementer", vendor, model, 1, tokens, 0, 0, 0, "ok", "2026-12-28T10:00:00Z", "", "")
	r.EndedAt = r.StartedAt.Add(time.Duration(minutes) * time.Minute)
	r.PromptTokens = prompt
	r.ContextTokens = context
	return r
}

func TestStatsTrialReport(t *testing.T) {
	root := t.TempDir()
	d, store, _ := runDaemonIn(t, root, nil, listAllRoute(filepath.Join(root, "p"),
		`[{"id":"S1","title":"One","status":"done","fields":{"size":"M"}},{"id":"S2","title":"Two","status":"done","fields":{"size":"M"}},{"id":"S3","title":"Three","status":"open","fields":{"size":"M"}},{"id":"S4","title":"Four","status":"done","fields":{"size":"S"}},{"id":"S5","title":"Five","status":"done","fields":{"size":"M"}}]`))
	if _, err := d.handle(context.Background(), MethodProjectsSet, json.RawMessage(`{"name":"p","local_trial":"M:5"}`)); err != nil {
		t.Fatal(err)
	}
	first := trialImpl("claude-local", "qwen3.8-27b", 10, 100, 5000, 3000)
	first.Restarts = []runrec.SessionRestart{{Tokens: 4000}}
	review := usageRole("reviewer", "claude", "opus", 1, 0, 0, 0, 0, "ok", "", "", usageReview(usageFix, usageFix2, "nothing", "nothing"))
	failed := trialImpl("claude-local", "qwen3.8-27b", 10, 100, 2000, 1000)
	failed.GateFail = true
	retry := trialImpl("claude-local", "qwen3.8-27b", 10, 100, 2000, 1000)
	escalated := trialImpl("claude", "haiku", 20, 200, 0, 0)
	records := []runrec.Record{
		{ID: "t1", Project: "p", Item: "S1", State: runrec.StateCommitted, Round: 1, LocalTrial: "M", Roles: []runrec.RoleRecord{first}},
		{ID: "t2", Project: "p", Item: "S2", State: runrec.StateCommitted, Round: 3, LocalTrial: "M", Roles: []runrec.RoleRecord{failed, retry, escalated, review}},
		{ID: "t3", Project: "p", Item: "S3", State: runrec.StatePaused, Round: 1, LocalTrial: "M", Roles: []runrec.RoleRecord{trialImpl("claude-local", "qwen3.8-27b", 5, 50, 1500, 900)}},
		{ID: "t4", Project: "p", Item: "S3", State: runrec.StateCommitted, Round: 1, LocalTrial: "M", Roles: []runrec.RoleRecord{trialImpl("claude-local", "qwen3.8-27b", 10, 100, 0, 0)}},
		{ID: "h1", Project: "p", Item: "S2", State: runrec.StateCommitted, Round: 1, Roles: []runrec.RoleRecord{trialImpl("claude", "haiku", 15, 300, 0, 0)}},
		{ID: "h2", Project: "p", Item: "S4", State: runrec.StateCommitted, Round: 1, Roles: []runrec.RoleRecord{trialImpl("claude", "haiku", 8, 200, 0, 0)}},
		{ID: "h3", Project: "p", Item: "S5", State: runrec.StatePaused, Round: 1, Roles: []runrec.RoleRecord{trialImpl("claude", "haiku", 3, 100, 0, 0)}},
	}
	for i, r := range records {
		putUsageRun(t, store, r, time.Now().Add(time.Duration(i+1)*time.Hour).UTC().Format(time.RFC3339))
	}
	v, err := d.handle(context.Background(), MethodStatsTrial, json.RawMessage(`{"project":"p"}`))
	if err != nil {
		t.Fatal(err)
	}
	res, ok := v.(TrialResult)
	if !ok {
		t.Fatalf("result: %#v", v)
	}
	if res.Size != "M" || res.Runs != 5 || res.Left != 1 {
		t.Fatalf("header: %+v", res)
	}
	if len(res.Attempts) != 4 {
		t.Fatalf("attempts: %+v", res.Attempts)
	}
	a := res.Attempts[0]
	if a.Run != "t1" || a.Item != "S1" || a.Size != "M" || a.State != runrec.StateCommitted || a.Vendor != "claude-local" || a.Model != "qwen3.8-27b" || a.Landed != "yes" || !a.FirstPass || a.FixRounds != 0 || a.FixFindings != 0 || a.EscalatedTo != "" || a.Minutes != 10 || a.Tokens != 100 || a.Context != 5000 || a.Restarts != 1 {
		t.Fatalf("first-try attempt: %+v", a)
	}
	a = res.Attempts[1]
	if a.Run != "t2" || a.Vendor != "claude-local" || a.Model != "qwen3.8-27b" || a.Landed != "yes" || a.FirstPass || a.FixRounds != 2 || a.FixFindings != 2 || a.EscalatedTo != "haiku" || a.Minutes != 40 || a.Tokens != 400 || a.Context != 2000 || a.Restarts != 0 {
		t.Fatalf("escalated attempt: %+v", a)
	}
	a = res.Attempts[2]
	if a.Run != "t3" || a.Landed != "open" || a.FirstPass || a.Minutes != 5 || a.Tokens != 50 || a.Context != 1500 {
		t.Fatalf("unfinished attempt: %+v", a)
	}
	// Haiku counts only the finished size M run; the size S and unfinished ones are out.
	var trial, haiku *TrialGroup
	for i := range res.Groups {
		switch res.Groups[i].Kind {
		case "trial":
			trial = &res.Groups[i]
		case "haiku":
			haiku = &res.Groups[i]
		}
	}
	if trial == nil || haiku == nil || len(res.Groups) != 2 {
		t.Fatalf("groups: %+v", res.Groups)
	}
	if trial.Size != "M" || trial.Tries != 3 || trial.Landed != 3 || trial.First != 2 || trial.FixRounds != 0.7 || trial.FixFindings != 0.7 || trial.Escalated != 1 || trial.Minutes != 20 || trial.Tokens != 200 || trial.Context == nil || *trial.Context != 3500 {
		t.Fatalf("trial group: %+v", *trial)
	}
	if haiku.Size != "M" || haiku.Tries != 1 || haiku.Landed != 1 || haiku.First != 1 || haiku.Minutes != 15 || haiku.Tokens != 300 || haiku.Context != nil {
		t.Fatalf("haiku group: %+v", *haiku)
	}
}

// Two plans confirmed before either starts: the second start re-plans with a
// lower count in the note, which must not refuse it.
func TestTwoConfirmedTrialPlansBothStart(t *testing.T) {
	d, _ := trialDaemon(t, true, trialShow("M", 1, []string{"internal/cli/a.go"}), `[]`, "M:3")
	ctx := context.Background()
	plans := make([]*RunPlan, 0, 2)
	for _, item := range []string{"S1", "S2"} {
		plan, err := d.planRun(ctx, RunParams{Project: "p", Item: item, WellSpecified: true})
		if err != nil {
			t.Fatal(err)
		}
		if plan.LocalTrial != "M" {
			t.Fatalf("plan for %s not a trial plan: %+v", item, plan)
		}
		plans = append(plans, plan)
	}
	for i, plan := range plans {
		if _, err := d.startRunReply(ctx, RunParams{Project: "p", Item: plan.Item, WellSpecified: true, AllowNoCheck: true, Expected: plan}, ""); err != nil {
			t.Fatalf("start %d: %v", i, err)
		}
	}
}

func TestTrialEscalatedToModelThatAlsoFailsGate(t *testing.T) {
	impl := func(vendor, model string, fail bool) runrec.RoleRecord {
		r := trialImpl(vendor, model, 10, 100, 2000, 1000)
		r.GateFail = fail
		return r
	}
	cases := []struct {
		name  string
		roles []runrec.RoleRecord
		want  string
	}{
		{"escalated model also fails gate", []runrec.RoleRecord{impl("claude-local", "qwen3.8-27b", true), impl("claude", "haiku", true)}, "haiku"},
		{"escalated model fails, then another model", []runrec.RoleRecord{impl("claude-local", "qwen3.8-27b", true), impl("claude", "haiku", true), impl("claude", "sonnet", false)}, "haiku"},
		{"no gate fail, no escalation", []runrec.RoleRecord{impl("claude-local", "qwen3.8-27b", false), impl("claude", "haiku", false)}, ""},
		{"fallback before gate fail, then retry on same row", []runrec.RoleRecord{impl("claude-local", "qwen3.8-27b", false), impl("codex-local", "glimmer15", true), impl("codex-local", "glimmer15", false)}, ""},
		{"fallback to haiku, gate fail, haiku retry", []runrec.RoleRecord{impl("claude-local", "qwen3.8-27b", false), impl("claude", "haiku", true), impl("claude", "haiku", false)}, ""},
	}
	for _, tc := range cases {
		if got := trialEscalatedTo(runrec.Record{Roles: tc.roles}); got != tc.want {
			t.Fatalf("%s: escalated_to %q, want %q", tc.name, got, tc.want)
		}
	}
}

func TestStatsTrialListsHaikuBeforeFirstTrialRunAfterSettingCleared(t *testing.T) {
	root := t.TempDir()
	d, store, _ := runDaemonIn(t, root, nil, listAllRoute(filepath.Join(root, "p"),
		`[{"id":"S1","title":"One","status":"done","fields":{"size":"M"}},{"id":"S2","title":"Two","status":"done","fields":{"size":"M"}}]`))
	records := []runrec.Record{
		{ID: "h1", Project: "p", Item: "S1", State: runrec.StateCommitted, Round: 1, Roles: []runrec.RoleRecord{trialImpl("claude", "haiku", 15, 300, 0, 0)}},
		{ID: "t1", Project: "p", Item: "S2", State: runrec.StateCommitted, Round: 1, LocalTrial: "M", Roles: []runrec.RoleRecord{trialImpl("claude-local", "qwen3.8-27b", 10, 100, 5000, 3000)}},
	}
	for i, r := range records {
		putUsageRun(t, store, r, fmt.Sprintf("2027-01-0%dT09:00:00Z", i+1))
	}
	v, err := d.handle(context.Background(), MethodStatsTrial, json.RawMessage(`{"project":"p"}`))
	if err != nil {
		t.Fatal(err)
	}
	res, ok := v.(TrialResult)
	if !ok {
		t.Fatalf("result: %#v", v)
	}
	if res.Size != "" || res.Runs != 0 || res.Left != 0 || len(res.Attempts) != 1 {
		t.Fatalf("header/attempts: %+v", res)
	}
	var haiku *TrialGroup
	for i := range res.Groups {
		if res.Groups[i].Kind == "haiku" {
			haiku = &res.Groups[i]
		}
	}
	if haiku == nil || haiku.Size != "M" || haiku.Tries != 1 || haiku.Tokens != 300 {
		t.Fatalf("haiku group: %+v (groups %+v)", haiku, res.Groups)
	}
}

func TestStatsTrialBadSinceSaysNotYYYYMMDD(t *testing.T) {
	root := t.TempDir()
	d, _, _ := runDaemonIn(t, root, nil, listAllRoute(filepath.Join(root, "p"), `[]`))
	_, err := d.handle(context.Background(), MethodStatsTrial, json.RawMessage(`{"project":"p","since":"yesterday"}`))
	if err == nil || !strings.Contains(err.Error(), `since "yesterday" is not a YYYY-MM-DD date`) {
		t.Fatalf("err: %v", err)
	}
}

func TestStatsTrialErrorsWhenListAllFails(t *testing.T) {
	root := t.TempDir()
	d, _, _ := runDaemonIn(t, root, nil, clitest.Route{Tool: "slicer", Args: []string{"list", "--all", "--json", "--lean", "--root", filepath.Join(root, "p")}, Exit: 1, Stderr: "boom"})
	_, err := d.handle(context.Background(), MethodStatsTrial, json.RawMessage(`{"project":"p"}`))
	if err == nil {
		t.Fatal("expected error from failing slicer list --all")
	}
}
