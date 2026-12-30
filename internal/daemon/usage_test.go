// SPDX-License-Identifier: GPL-3.0-or-later

package daemon

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/squalor-xyz/ork/internal/clitest"
	"github.com/squalor-xyz/ork/internal/ipc"
	"github.com/squalor-xyz/ork/internal/runrec"
)

const usageSecret = "REPORT TEXT THAT MUST NOT TRAVEL"

func usageReview(a, b, c, d string) string {
	return "Review of S1.\n\n## (A) Correctness\n" + a + "\n\n## (B) Test gaps\n" + b + "\n\n## (C) Direction\n" + c + "\n\n## (D) Doc accuracy\n" + d + "\n\n## Owner needed\n\nnone\n"
}

func usageGate(body string) string {
	return "VERDICT: FAIL\n\n" + body + "\n\nTests: 1 passed, 0 failed\n\n## Owner needed\n\nnone\n"
}

const (
	usageFix   = "- [fix] engine.go:42 drops the error."
	usageFix2  = "- [fix] TestGate does not reach the stop."
	usageOwner = "- [owner] Should the cache be shared across projects?\n" +
		"  Options:\n" +
		"  1. shared: one cache for all\n" +
		"  2. per-project: one cache each\n" +
		"  Recommend: 2 - isolation is simpler"
	usageLater = "- [later] Add a stats page"
)

func usageRole(role, vendor, model string, round, tokens int, cost, sessionCost float64, sessionTokens int, exit, start, end, report string) runrec.RoleRecord {
	rr := runrec.RoleRecord{
		Role: role, Vendor: vendor, Model: model, Round: round,
		Tokens: tokens, CostUSD: cost, SessionCostUSD: sessionCost, SessionTokens: sessionTokens,
		Exit: exit, Report: report,
	}
	if start != "" {
		rr.StartedAt = at(start)
	}
	if end != "" {
		rr.EndedAt = at(end)
	}
	return rr
}

// putUsageRun stores a run. Each role record's Report holds the report text
// here; the text is written to a file in the run directory, and the record
// names that file, as a real run does (S1554).
func putUsageRun(t *testing.T, store *runrec.Store, rec runrec.Record, created string) {
	t.Helper()
	if rec.Reason == "" {
		rec.Reason = usageSecret
	}
	files := map[string]string{}
	rec.Roles = slices.Clone(rec.Roles)
	for i, role := range rec.Roles {
		if role.Report == "" {
			continue
		}
		key := fmt.Sprintf("%s-%d", role.Role, role.Round)
		name := key + ".md"
		for n := 2; files[name] != ""; n++ {
			name = fmt.Sprintf("%s-attempt-%d.md", key, n)
		}
		files[name] = role.Report
		rec.Roles[i].Report = name
	}
	run, err := store.Create(rec)
	if err != nil {
		t.Fatal(err)
	}
	for name, text := range files {
		if err := os.WriteFile(filepath.Join(run.Dir(), name), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if created == "" {
		return
	}
	if err := run.Update(func(r *runrec.Record) { r.CreatedAt = at(created) }); err != nil {
		t.Fatal(err)
	}
}

// putUsageFileRun stores a round-2 run whose round-1 reviewer record names
// reviewer-1.md. A non-empty text is written to that file in the run directory;
// an empty text leaves the named file missing (S1554).
func putUsageFileRun(t *testing.T, store *runrec.Store, id, project, text string) {
	t.Helper()
	run, err := store.Create(runrec.Record{
		ID: id, Project: project, Item: "S1", State: runrec.StateCommitted, Round: 2, Reason: usageSecret,
		Roles: []runrec.RoleRecord{usageRole("reviewer", "claude", "sonnet", 1, 1, 0.1, 0.1, 0, "ok", "2026-11-20T10:00:00Z", "2026-11-20T10:01:00Z", "reviewer-1.md")},
	})
	if err != nil {
		t.Fatal(err)
	}
	if text == "" {
		return
	}
	if err := os.WriteFile(filepath.Join(run.Dir(), "reviewer-1.md"), []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestStatsUsageReadsReportFiles(t *testing.T) {
	d, store, p := runDaemon(t, nil)
	putUsageFileRun(t, store, "fix", p.Name, usageReview(usageFix, "nothing", "nothing", "nothing"))
	putUsageFileRun(t, store, "clean", p.Name, usageReview("nothing", "nothing", "nothing", "nothing"))
	got := usageRead(t, d, `{"project":"p"}`)
	if got.EmptyFixRounds != 1 {
		t.Fatalf("empty fix rounds %d, want 1: only the run whose report has no fix", got.EmptyFixRounds)
	}
	if len(got.Findings) != 1 || got.Findings[0] != (usageFinding{Role: "reviewer", Fix: 1}) {
		t.Fatalf("findings %+v, want one reviewer row with fix 1", got.Findings)
	}
}

// ork:passes-on-base
// A round-1 reviewer record that wrote no report is skipped, so the run counts
// as empty; this guards against the read making such a run uncounted (S1554).
func TestStatsUsageRoundWithoutReportIsEmpty(t *testing.T) {
	d, store, p := runDaemon(t, nil)
	putUsageRun(t, store, runrec.Record{ID: "silent", Project: p.Name, Round: 2,
		Roles: []runrec.RoleRecord{{Role: "reviewer", Round: 1}}}, "2026-11-20T09:00:00Z")
	got := usageRead(t, d, `{"project":"p"}`)
	if got.EmptyFixRounds != 1 {
		t.Fatalf("empty fix rounds %d, want 1: the round-1 record wrote no report", got.EmptyFixRounds)
	}
}

func TestStatsUsageUnreadableReportIsNotEmpty(t *testing.T) {
	d, store, p := runDaemon(t, nil)
	putUsageFileRun(t, store, "missing", p.Name, "")
	got := usageRead(t, d, `{"project":"p"}`)
	if got.EmptyFixRounds != 0 {
		t.Fatalf("empty fix rounds %d, want 0: the round-1 report cannot be read", got.EmptyFixRounds)
	}
	if len(got.Findings) != 0 {
		t.Fatalf("findings %+v, want none", got.Findings)
	}
}

type usageRow struct {
	Role    string   `json:"role"`
	Vendor  string   `json:"vendor"`
	Model   string   `json:"model"`
	Steps   int      `json:"steps"`
	Tokens  int      `json:"tokens"`
	CostUSD *float64 `json:"cost_usd"`
	Seconds int      `json:"seconds"`
}

type usageExit struct {
	Role   string `json:"role"`
	Vendor string `json:"vendor"`
	Class  string `json:"class"`
	Count  int    `json:"count"`
}

type usageRounds struct {
	Rounds int `json:"rounds"`
	Runs   int `json:"runs"`
}

type usageFinding struct {
	Role  string `json:"role"`
	Fix   int    `json:"fix"`
	Owner int    `json:"owner"`
	Later int    `json:"later"`
}

type usageChains struct {
	Chains       int      `json:"chains"`
	Slivers      int      `json:"slivers"`
	MidSlivers   int      `json:"mid_slivers"`
	MidSteps     int      `json:"mid_steps"`
	MidTokens    int      `json:"mid_tokens"`
	MidCostUSD   *float64 `json:"mid_cost_usd"`
	MidCostKnown bool     `json:"mid_cost_known"`
}

type usageOutside struct {
	Role    string `json:"role"`
	Runs    int    `json:"runs"`
	Seconds int    `json:"seconds"`
}

type usageLocalModel struct {
	Role   string `json:"role"`
	Vendor string `json:"vendor"`
	Model  string `json:"model"`
	Served string `json:"served"`
	Rounds int    `json:"rounds"`
}

type usageBody struct {
	Project        string            `json:"project"`
	Since          string            `json:"since"`
	Runs           int               `json:"runs"`
	Rows           []usageRow        `json:"rows"`
	Exits          []usageExit       `json:"exits"`
	Rounds         []usageRounds     `json:"rounds"`
	EmptyFixRounds int               `json:"empty_fix_rounds"`
	Findings       []usageFinding    `json:"findings"`
	Chains         usageChains       `json:"chains"`
	LocalModels    []usageLocalModel `json:"local_models"`
	Outside        []usageOutside    `json:"outside"`
	OutsideSince   string            `json:"outside_since"`
	OutsideError   string            `json:"outside_error"`
}

// putSliver stores one run of a sliver chain, or a lone sliver when chain is
// empty (S1587).
func putSliver(t *testing.T, store *runrec.Store, project, id, chain string, index, count int, roles ...runrec.RoleRecord) {
	t.Helper()
	putUsageRun(t, store, runrec.Record{
		ID: id, Project: project, Item: "S1", State: runrec.StateCommitted, Round: 1,
		Parent: "S0", Chain: chain, SliverIndex: index, SliverCount: count, Roles: roles,
	}, "2026-11-20T09:00:00Z")
}

func usageStep(role, vendor string, tokens int, cost float64) runrec.RoleRecord {
	return usageRole(role, vendor, "m", 1, tokens, cost, cost, 0, "ok", "", "", "")
}

// putChains stores two sliver chains, a lone sliver and a plain run (S1587).
func putChains(t *testing.T, store *runrec.Store, project string) {
	t.Helper()
	putSliver(t, store, project, "a1", "c1", 1, 2, usageStep("reviewer", "claude", 100, 0.5), usageStep("gate", "claude", 50, 0.25))
	putSliver(t, store, project, "a2", "c1", 2, 2, usageStep("reviewer", "claude", 1000, 4))
	putSliver(t, store, project, "b1", "c2", 1, 3, usageStep("ui", "claude", 10, 0), usageStep("gate", "ork", 0, 0))
	putSliver(t, store, project, "b2", "c2", 2, 3, usageStep("implementer", "claude", 2000, 8))
	putSliver(t, store, project, "b3", "c2", 3, 3, usageStep("gate", "claude", 3000, 8))
	putSliver(t, store, project, "l", "", 1, 2, usageStep("reviewer", "claude", 4000, 8))
	putUsageRun(t, store, runrec.Record{ID: "p", Project: project, Item: "S2", State: runrec.StateCommitted, Round: 1,
		Roles: []runrec.RoleRecord{usageStep("reviewer", "claude", 5000, 8)}}, "2026-11-20T09:00:00Z")
}

func checkPutChains(t *testing.T, got usageChains) {
	t.Helper()
	if got.Chains != 2 || got.Slivers != 5 || got.MidSlivers != 3 {
		t.Fatalf("chains %+v, want 2 chains, 5 slivers, 3 mid slivers", got)
	}
	if got.MidSteps != 3 || got.MidTokens != 160 {
		t.Fatalf("chains %+v, want 3 mid steps and 160 mid tokens", got)
	}
	if got.MidCostUSD == nil || *got.MidCostUSD != 0.75 || got.MidCostKnown {
		t.Fatalf("chains %+v, want a known cost of 0.75 and mid_cost_known false", got)
	}
}

func TestStatsUsageCountsSliverChains(t *testing.T) {
	d, store, p := runDaemon(t, nil)
	putChains(t, store, p.Name)
	checkPutChains(t, usageRead(t, d, `{"project":"p"}`).Chains)
}

func TestStatsUsageCountsAMidSliverArchitectWithKnownCost(t *testing.T) {
	d, store, p := runDaemon(t, nil)
	putSliver(t, store, p.Name, "a1", "c1", 1, 2, usageStep("architect", "claude", 7, 0.5), usageStep("reviewer", "claude", 3, 0.25))
	got := usageRead(t, d, `{"project":"p"}`).Chains
	if got.MidSteps != 2 || got.MidTokens != 10 || got.MidCostUSD == nil || *got.MidCostUSD != 0.75 || !got.MidCostKnown {
		t.Fatalf("chains %+v, want 2 mid steps, 10 tokens, cost 0.75 and mid_cost_known true", got)
	}
}

const usageLedger = `{"per_run":[
	{"id":"a","role_seconds":{"spec-check":60}},
	{"id":"b","role_seconds":{"spec-check":30,"implementer":5}},
	{"id":"c","role_seconds":{"implementer":100}}]}`

func ledgerRoute(stdout string) clitest.Route {
	return clitest.Route{Tool: "slicer", Args: []string{"relay-run", "stats"}, Prefix: true, Stdout: stdout}
}

// ledgerCalls returns the argument lists of the ledger statistics reads.
func ledgerCalls() [][]string {
	var calls [][]string
	for _, c := range lastFake.CallsTo("slicer") {
		if len(c.Args) > 1 && c.Args[0] == "relay-run" && c.Args[1] == "stats" {
			calls = append(calls, c.Args)
		}
	}
	return calls
}

func TestStatsUsageReadsSpecChecksFromTheLedger(t *testing.T) {
	d, store, p := runDaemon(t, nil, ledgerRoute(usageLedger))
	putUsageRun(t, store, runrec.Record{ID: "later", Project: p.Name, Round: 1}, "2026-11-22T09:00:00Z")
	// 23:30 at -02:00 is the next day in UTC.
	putUsageRun(t, store, runrec.Record{ID: "first", Project: p.Name, Round: 1}, "2026-11-20T23:30:00-02:00")
	putUsageRun(t, store, runrec.Record{ID: "other", Project: "q", Round: 1}, "2026-01-01T09:00:00Z")

	want := []usageOutside{{Role: "spec-check", Runs: 2, Seconds: 90}}
	for i, tc := range []struct{ params, since string }{
		{`{"project":"p","since":"2026-11-01"}`, "2026-11-01"},
		{`{"project":"p"}`, "2026-11-21"},
	} {
		got := usageRead(t, d, tc.params)
		if !slices.Equal(got.Outside, want) || got.OutsideSince != tc.since || got.OutsideError != "" {
			t.Fatalf("%s: outside %+v since %q error %q, want %+v since %s", tc.params, got.Outside, got.OutsideSince, got.OutsideError, want, tc.since)
		}
		calls := ledgerCalls()
		args := []string{"relay-run", "stats", "--json", "--since", tc.since, "--root", p.Path}
		if len(calls) != i+1 || !slices.Equal(calls[i], args) {
			t.Fatalf("%s: ledger calls %q, want call %d to be %q", tc.params, calls, i+1, args)
		}
	}
}

func TestStatsUsageNoSpecCheckInTheLedgerGivesNoRow(t *testing.T) {
	d, store, p := runDaemon(t, nil, ledgerRoute(`{"per_run":[{"id":"c","role_seconds":{"implementer":100}}]}`))
	putUsageRun(t, store, runrec.Record{ID: "r", Project: p.Name, Round: 1}, "2026-11-20T09:00:00Z")
	got := usageRead(t, d, `{"project":"p"}`)
	if len(got.Outside) != 0 || got.OutsideSince != "2026-11-20" || got.OutsideError != "" {
		t.Fatalf("outside %+v since %q error %q, want no row since 2026-11-20", got.Outside, got.OutsideSince, got.OutsideError)
	}
}

// ork:passes-on-base
// The ledger belongs to one registered project and one window: with no project,
// an unregistered one, or no counted record and no since, there is no read.
func TestStatsUsageSkipsTheLedgerWithoutProjectOrWindow(t *testing.T) {
	d, store, _ := runDaemon(t, nil, ledgerRoute(usageLedger))
	for _, params := range []string{`{"project":"p"}`, `{}`, `{"project":"q"}`} {
		got := usageRead(t, d, params)
		if len(got.Outside) != 0 || got.OutsideSince != "" || got.OutsideError != "" {
			t.Fatalf("%s: outside %+v since %q error %q, want none", params, got.Outside, got.OutsideSince, got.OutsideError)
		}
		if params == `{"project":"p"}` {
			// From here on the store has a record of an unregistered project.
			putUsageRun(t, store, runrec.Record{ID: "other", Project: "q", Round: 1}, "2026-11-20T09:00:00Z")
		}
	}
	if calls := ledgerCalls(); len(calls) != 0 {
		t.Fatalf("ledger calls %q, want none", calls)
	}
}

func TestStatsUsageLedgerErrorKeepsTheRest(t *testing.T) {
	d, store, p := runDaemon(t, nil, clitest.Route{Tool: "slicer", Args: []string{"relay-run", "stats"}, Prefix: true, Stderr: "ledger broke", Exit: 1})
	putChains(t, store, p.Name)
	got := usageRead(t, d, `{"project":"p"}`)
	if len(got.Outside) != 0 || !strings.Contains(got.OutsideError, "ledger broke") {
		t.Fatalf("outside %+v error %q, want no row and the slicer error", got.Outside, got.OutsideError)
	}
	checkPutChains(t, got.Chains)
	row := usageRowOf(got.Rows, "reviewer", "claude", "m")
	if got.Runs != 7 || row.Steps != 4 || row.Tokens != 10100 || len(got.Exits) != 0 || len(got.Rounds) != 1 {
		t.Fatalf("runs %d reviewer row %+v exits %+v rounds %+v, want the fold without the ledger", got.Runs, row, got.Exits, got.Rounds)
	}
}

func usageRead(t *testing.T, d *Daemon, params string) usageBody {
	t.Helper()
	v, err := d.handle(context.Background(), "stats.usage", json.RawMessage(params))
	if err != nil {
		t.Fatal(err)
	}
	raw, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(raw), usageSecret) {
		t.Fatalf("the reply carries record text: %s", raw)
	}
	var got usageBody
	if err := json.Unmarshal(raw, &got); err != nil {
		t.Fatal(err)
	}
	return got
}

func usageRowOf(rows []usageRow, role, vendor, model string) usageRow {
	for _, row := range rows {
		if row.Role == role && row.Vendor == vendor && row.Model == model {
			return row
		}
	}
	return usageRow{}
}

// A gate that ork passed in code is a role record like any other, so the usage
// rows count it with no change to the daemon (S1552).
//
// ork:passes-on-base
func TestStatsUsageCountsGatesPassedInCode(t *testing.T) {
	d, store, p := runDaemon(t, nil)
	putUsageRun(t, store, runrec.Record{
		ID: "r1", Project: p.Name, Item: "S1", State: runrec.StateCommitted, Round: 1,
		Roles: []runrec.RoleRecord{
			usageRole("gate", "ork", "in-code", 1, 0, 0, 0, 0, "ok", "2026-11-20T10:05:00Z", "2026-11-20T10:05:00Z", ""),
		},
	}, "2026-11-20T09:00:00Z")
	got := usageRead(t, d, `{"project":"p"}`)
	row := usageRowOf(got.Rows, "gate", "ork", "in-code")
	if row.Steps != 1 || row.Tokens != 0 || row.CostUSD != nil {
		t.Fatalf("in-code gate row %+v (rows %+v), want 1 step, 0 tokens, no cost", row, got.Rows)
	}
}

func TestStatsUsagePerRoleAndModel(t *testing.T) {
	d, store, p := runDaemon(t, nil)
	putUsageRun(t, store, runrec.Record{
		ID: "r1", Project: p.Name, Item: "S1", State: runrec.StateCommitted, Round: 1,
		Roles: []runrec.RoleRecord{
			usageRole("implementer", "claude", "sonnet", 1, 100, 1.00, 1.00, 1000000, "ok", "2026-11-20T10:00:00Z", "2026-11-20T10:01:00Z", usageSecret),
			usageRole("reviewer", "claude", "sonnet", 1, 40, 0.50, 0.50, 0, "ok", "2026-11-20T10:02:00Z", "2026-11-20T10:04:00Z", usageReview("nothing", "nothing", "nothing", "nothing")),
		},
	}, "2026-11-20T09:00:00Z")
	putUsageRun(t, store, runrec.Record{
		ID: "r2", Project: p.Name, Item: "S2", State: runrec.StateCommitted, Round: 1,
		Roles: []runrec.RoleRecord{
			usageRole("implementer", "claude", "sonnet", 1, 50, 0.25, 1.25, 500000, "ok", "2026-11-21T10:00:00Z", "2026-11-21T10:00:30Z", ""),
			usageRole("reviewer", "codex", "gpt-5", 1, 80, 0, 0, 900000, "ok", "2026-11-21T11:00:00Z", "2026-11-21T11:01:30Z", ""),
		},
	}, "2026-11-21T09:00:00Z")
	putUsageRun(t, store, runrec.Record{
		ID: "r3", Project: p.Name, Item: "S3", State: runrec.StateCommitted, Round: 1,
		Roles: []runrec.RoleRecord{
			usageRole("implementer", "grok", "grok-2", 1, 10, 2, 2, 0, "ok", "2026-11-22T10:00:00Z", "2026-11-22T10:00:10Z", ""),
			usageRole("implementer", "claude", "opus", 1, 20, 3, 3, 0, "ok", "2026-11-22T11:00:00Z", "2026-11-22T11:00:20Z", ""),
		},
	}, "2026-11-22T09:00:00Z")
	putUsageRun(t, store, runrec.Record{
		ID: "r-other", Project: "elsewhere", Item: "S9", State: runrec.StateCommitted, Round: 1,
		Roles: []runrec.RoleRecord{
			usageRole("implementer", "claude", "sonnet", 1, 9999, 9, 9, 0, "ok", "2026-11-22T12:00:00Z", "2026-11-22T12:01:00Z", ""),
		},
	}, "2026-11-22T12:00:00Z")

	got := usageRead(t, d, `{"project":"p"}`)
	if got.Project != "p" || got.Runs != 3 || got.Since != "" {
		t.Fatalf("project %q runs %d since %q", got.Project, got.Runs, got.Since)
	}
	impl := usageRowOf(got.Rows, "implementer", "claude", "sonnet")
	if impl.Steps != 2 || impl.Tokens != 150 || impl.CostUSD == nil || *impl.CostUSD != 1.25 || impl.Seconds != 90 {
		t.Fatalf("implementer claude %+v", impl)
	}
	grok := usageRowOf(got.Rows, "implementer", "grok", "grok-2")
	if grok.Steps != 1 || grok.Tokens != 10 || grok.CostUSD == nil || *grok.CostUSD != 2 || grok.Seconds != 10 {
		t.Fatalf("implementer grok %+v", grok)
	}
	rev := usageRowOf(got.Rows, "reviewer", "claude", "sonnet")
	if rev.Steps != 1 || rev.Tokens != 40 || rev.CostUSD == nil || *rev.CostUSD != 0.5 || rev.Seconds != 120 {
		t.Fatalf("reviewer claude %+v", rev)
	}
	codex := usageRowOf(got.Rows, "reviewer", "codex", "gpt-5")
	if codex.Steps != 1 || codex.Tokens != 80 || codex.CostUSD != nil || codex.Seconds != 90 {
		t.Fatalf("reviewer codex %+v", codex)
	}
	opus := usageRowOf(got.Rows, "implementer", "claude", "opus")
	if opus.Steps != 1 || opus.Tokens != 20 || opus.CostUSD == nil || *opus.CostUSD != 3 || opus.Seconds != 20 {
		t.Fatalf("implementer opus %+v", opus)
	}
	if len(got.Rows) != 5 {
		t.Fatalf("rows %+v", got.Rows)
	}
	if got.Rows[0].Role != "implementer" || got.Rows[0].Vendor != "claude" || got.Rows[0].Model != "opus" || got.Rows[1].Model != "sonnet" || got.Rows[2].Vendor != "grok" || got.Rows[3].Role != "reviewer" {
		t.Fatalf("order %+v", got.Rows)
	}
	if len(got.Rounds) != 1 || got.Rounds[0].Rounds != 1 || got.Rounds[0].Runs != 3 {
		t.Fatalf("rounds %+v", got.Rounds)
	}
}

func TestStatsUsageSplitsLocalModelsByServedID(t *testing.T) {
	d, store, p := runDaemon(t, nil)
	local := func(served string, hasLocal bool) runrec.RoleRecord {
		r := usageRole("implementer", "claude-local", "local", 1, 10, 0, 0, 0, "ok", "2026-11-20T10:00:00Z", "2026-11-20T10:01:00Z", "")
		if hasLocal {
			r.Local = &runrec.LocalMetrics{ServedModel: served}
		}
		return r
	}
	putUsageRun(t, store, runrec.Record{ID: "l1", Project: p.Name, Item: "S1", State: runrec.StateCommitted, Round: 1,
		Roles: []runrec.RoleRecord{local("served-b", true)}}, "2026-11-20T09:00:00Z")
	putUsageRun(t, store, runrec.Record{ID: "l2", Project: p.Name, Item: "S2", State: runrec.StateCommitted, Round: 1,
		Roles: []runrec.RoleRecord{local("served-a", true), local("served-a", true)}}, "2026-11-21T09:00:00Z")
	putUsageRun(t, store, runrec.Record{ID: "l3", Project: p.Name, Item: "S3", State: runrec.StateCommitted, Round: 1,
		Roles: []runrec.RoleRecord{local("", false)}}, "2026-11-22T09:00:00Z")
	putUsageRun(t, store, runrec.Record{ID: "c1", Project: p.Name, Item: "S4", State: runrec.StateCommitted, Round: 1,
		Roles: []runrec.RoleRecord{usageRole("implementer", "claude", "sonnet", 1, 10, 1, 1, 0, "ok", "2026-11-22T10:00:00Z", "2026-11-22T10:01:00Z", "")}}, "2026-11-22T09:00:00Z")
	got := usageRead(t, d, `{"project":"p"}`)
	want := []usageLocalModel{
		{Role: "implementer", Vendor: "claude-local", Model: "local", Served: "", Rounds: 1},
		{Role: "implementer", Vendor: "claude-local", Model: "local", Served: "served-a", Rounds: 2},
		{Role: "implementer", Vendor: "claude-local", Model: "local", Served: "served-b", Rounds: 1},
	}
	if len(got.LocalModels) != len(want) {
		t.Fatalf("local models %+v, want %+v", got.LocalModels, want)
	}
	for i := range want {
		if got.LocalModels[i] != want[i] {
			t.Fatalf("local models %+v, want %+v", got.LocalModels, want)
		}
	}
	if row := usageRowOf(got.Rows, "implementer", "claude-local", "local"); row.Steps != 4 {
		t.Fatalf("main local row %+v, want 4 steps", row)
	}
}

func TestStatsUsageCountsExits(t *testing.T) {
	d, store, p := runDaemon(t, nil)
	putUsageRun(t, store, runrec.Record{
		ID: "r1", Project: p.Name, Item: "S1", State: runrec.StateCommitted, Round: 1,
		Roles: []runrec.RoleRecord{
			usageRole("implementer", "codex", "gpt-5", 1, 1, 0, 0, 0, "out_of_credits", "2026-11-20T10:00:00Z", "2026-11-20T10:00:01Z", ""),
			usageRole("implementer", "claude", "sonnet", 1, 1, 0.1, 0.1, 0, "ok", "2026-11-20T10:00:02Z", "2026-11-20T10:00:03Z", ""),
			usageRole("reviewer", "claude", "sonnet", 1, 1, 0.1, 0.1, 0, "error", "2026-11-20T10:01:00Z", "2026-11-20T10:02:00Z", ""),
		},
	}, "2026-11-20T09:00:00Z")
	putUsageRun(t, store, runrec.Record{
		ID: "r2", Project: p.Name, Item: "S2", State: runrec.StateStopped, Round: 1,
		Roles: []runrec.RoleRecord{
			usageRole("implementer", "codex", "gpt-5", 1, 1, 0, 0, 0, "out_of_credits", "2026-11-21T10:00:00Z", "2026-11-21T10:00:01Z", ""),
			usageRole("reviewer", "claude", "sonnet", 1, 1, 0.1, 0.1, 0, "unclassified", "2026-11-21T10:01:00Z", "2026-11-21T10:01:30Z", ""),
			usageRole("gate", "claude", "sonnet", 1, 1, 0.1, 0.1, 0, "", "2026-11-21T10:02:00Z", "", ""),
		},
	}, "2026-11-21T09:00:00Z")
	putUsageRun(t, store, runrec.Record{
		ID: "r-other", Project: "elsewhere", Item: "S9", State: runrec.StateStopped, Round: 1,
		Roles: []runrec.RoleRecord{
			usageRole("implementer", "codex", "gpt-5", 1, 1, 0, 0, 0, "error", "2026-11-21T10:00:00Z", "2026-11-21T10:00:01Z", ""),
		},
	}, "2026-11-21T09:00:00Z")

	got := usageRead(t, d, `{"project":"p"}`)
	want := []usageExit{
		{"implementer", "codex", "out_of_credits", 2},
		{"reviewer", "claude", "error", 1},
		{"reviewer", "claude", "unclassified", 1},
	}
	if len(got.Exits) != len(want) {
		t.Fatalf("exits %+v", got.Exits)
	}
	for i := range want {
		if got.Exits[i] != want[i] {
			t.Fatalf("exits %+v, want %+v", got.Exits, want)
		}
	}
}

func TestStatsUsageExitReasons(t *testing.T) {
	d, store, p := runDaemon(t, nil)
	putUsageRun(t, store, runrec.Record{ID: "reasons", Project: p.Name, Roles: []runrec.RoleRecord{
		{Role: "implementer", Vendor: "codex-local", Exit: "error", Reason: "  same  \nignored"},
		{Role: "implementer", Vendor: "codex-local", Exit: "error", Reason: "same"},
		{Role: "implementer", Vendor: "codex-local", Exit: "error", Reason: "other"},
		{Role: "implementer", Vendor: "codex-local", Exit: "lost"},
		{Role: "implementer", Vendor: "codex-local", Exit: "ok", Reason: "ignored"},
	}}, "")
	v, err := d.handle(context.Background(), "stats.usage", json.RawMessage(`{"project":"p","exit_reasons":true}`))
	if err != nil {
		t.Fatal(err)
	}
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	var got struct {
		ExitReasons []struct {
			Role, Vendor, Class, Reason string
			Count                       int
		} `json:"exit_reasons"`
	}
	if err := json.Unmarshal(b, &got); err != nil {
		t.Fatal(err)
	}
	want := `[{"Role":"implementer","Vendor":"codex-local","Class":"error","Reason":"same","Count":2},{"Role":"implementer","Vendor":"codex-local","Class":"lost","Reason":"(none)","Count":1},{"Role":"implementer","Vendor":"codex-local","Class":"error","Reason":"other","Count":1}]`
	actual, _ := json.Marshal(got.ExitReasons)
	if string(actual) != want {
		t.Fatalf("exit reasons %s, want %s", actual, want)
	}
}

func TestStatsUsageExitReasonsTruncate(t *testing.T) {
	d, store, p := runDaemon(t, nil)
	putUsageRun(t, store, runrec.Record{ID: "long", Project: p.Name, Roles: []runrec.RoleRecord{{Role: "implementer", Vendor: "codex-local", Exit: "error", Reason: strings.Repeat("x", 91) + "\nignored"}}}, "")
	v, err := d.handle(context.Background(), "stats.usage", json.RawMessage(`{"project":"p","exit_reasons":true}`))
	if err != nil {
		t.Fatal(err)
	}
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	var got struct {
		ExitReasons []struct{ Reason string } `json:"exit_reasons"`
	}
	if err := json.Unmarshal(b, &got); err != nil {
		t.Fatal(err)
	}
	if len(got.ExitReasons) != 1 || got.ExitReasons[0].Reason != strings.Repeat("x", 90) {
		t.Fatalf("exit reasons: %+v", got.ExitReasons)
	}
}

func TestStatsUsageCountsEmptyFixRounds(t *testing.T) {
	d, store, p := runDaemon(t, nil)
	nothing := usageReview("nothing", "nothing", "nothing", "nothing")
	putUsageRun(t, store, runrec.Record{
		ID: "empty", Project: p.Name, Item: "S1", State: runrec.StateCommitted, Round: 2,
		Roles: []runrec.RoleRecord{
			usageRole("reviewer", "claude", "sonnet", 1, 1, 0.1, 0.1, 0, "ok", "2026-11-20T10:00:00Z", "2026-11-20T10:01:00Z", nothing),
			usageRole("gate", "claude", "sonnet", 1, 1, 0.1, 0.1, 0, "ok", "2026-11-20T10:02:00Z", "2026-11-20T10:02:30Z", usageGate("The checks failed.")),
			usageRole("implementer", "claude", "sonnet", 2, 1, 0.1, 0.1, 0, "ok", "2026-11-20T11:00:00Z", "2026-11-20T11:01:00Z", usageSecret+"\n- [fix] quoted in the implementer report"),
		},
	}, "2026-11-20T09:00:00Z")
	putUsageRun(t, store, runrec.Record{
		ID: "had-fix", Project: p.Name, Item: "S2", State: runrec.StateCommitted, Round: 2,
		Roles: []runrec.RoleRecord{
			usageRole("reviewer", "claude", "sonnet", 1, 1, 0.1, 0.1, 0, "ok", "2026-11-21T10:00:00Z", "2026-11-21T10:01:00Z", usageReview(usageFix, "nothing", "nothing", "nothing")),
		},
	}, "2026-11-21T09:00:00Z")
	putUsageRun(t, store, runrec.Record{
		ID: "stayed", Project: p.Name, Item: "S3", State: runrec.StateCommitted, Round: 1,
		Roles: []runrec.RoleRecord{
			usageRole("reviewer", "claude", "sonnet", 1, 1, 0.1, 0.1, 0, "ok", "2026-11-22T10:00:00Z", "2026-11-22T10:01:00Z", nothing),
		},
	}, "2026-11-22T09:00:00Z")
	putUsageRun(t, store, runrec.Record{
		ID: "gate-fix", Project: p.Name, Item: "S4", State: runrec.StateCommitted, Round: 2,
		Roles: []runrec.RoleRecord{
			usageRole("reviewer", "claude", "sonnet", 1, 1, 0.1, 0.1, 0, "ok", "2026-11-23T10:00:00Z", "2026-11-23T10:01:00Z", nothing),
			usageRole("gate", "claude", "sonnet", 1, 1, 0.1, 0.1, 0, "ok", "2026-11-23T10:02:00Z", "2026-11-23T10:02:30Z", usageGate(usageFix)),
		},
	}, "2026-11-23T09:00:00Z")
	putUsageRun(t, store, runrec.Record{
		ID: "untagged", Project: p.Name, Item: "S5", State: runrec.StateCommitted, Round: 2,
		Roles: []runrec.RoleRecord{
			usageRole("reviewer", "claude", "sonnet", 1, 1, 0.1, 0.1, 0, "ok", "2026-11-24T10:00:00Z", "2026-11-24T10:01:00Z", usageReview("1. run.go:10 crashes on nil.", "nothing", "nothing", "nothing")),
		},
	}, "2026-11-24T09:00:00Z")
	putUsageRun(t, store, runrec.Record{
		ID: "other-empty", Project: "elsewhere", Item: "S9", State: runrec.StateCommitted, Round: 2,
		Roles: []runrec.RoleRecord{
			usageRole("reviewer", "claude", "sonnet", 1, 1, 0.1, 0.1, 0, "ok", "2026-11-24T10:00:00Z", "2026-11-24T10:01:00Z", nothing),
		},
	}, "2026-11-24T09:00:00Z")

	got := usageRead(t, d, `{"project":"p"}`)
	if got.EmptyFixRounds != 1 {
		t.Fatalf("empty fix rounds %d, want 1", got.EmptyFixRounds)
	}
	if len(got.Rounds) != 2 || got.Rounds[0].Rounds != 1 || got.Rounds[0].Runs != 1 || got.Rounds[1].Rounds != 2 || got.Rounds[1].Runs != 4 {
		t.Fatalf("rounds %+v", got.Rounds)
	}
}

func TestStatsUsageCountsFindingKinds(t *testing.T) {
	d, store, p := runDaemon(t, nil)
	putUsageRun(t, store, runrec.Record{
		ID: "r1", Project: p.Name, Item: "S1", State: runrec.StateCommitted, Round: 1,
		Findings: []runrec.Finding{{
			Kind: "later", Role: "reviewer", Title: "stored only", Text: usageSecret, At: at("2026-11-20T12:00:00Z"),
		}},
		Roles: []runrec.RoleRecord{
			usageRole("implementer", "claude", "sonnet", 1, 1, 0.1, 0.1, 0, "ok", "2026-11-20T10:00:00Z", "2026-11-20T10:01:00Z", usageSecret+"\n- [fix] not a review finding"),
			usageRole("reviewer", "claude", "sonnet", 1, 1, 0.1, 0.1, 0, "ok", "2026-11-20T10:02:00Z", "2026-11-20T10:03:00Z", usageReview(usageFix+"\n"+usageOwner, usageFix2, usageLater, "nothing")),
			usageRole("gate", "claude", "sonnet", 1, 1, 0.1, 0.1, 0, "ok", "2026-11-20T10:04:00Z", "2026-11-20T10:05:00Z", usageGate(usageFix+"\n"+usageLater)),
			usageRole("ui", "claude", "sonnet", 1, 1, 0.1, 0.1, 0, "ok", "2026-11-20T10:06:00Z", "2026-11-20T10:07:00Z", usageReview(usageOwner, "nothing", "nothing", "nothing")),
			usageRole("reviewer", "claude", "sonnet", 2, 1, 0.1, 0.1, 0, "ok", "2026-11-20T11:00:00Z", "2026-11-20T11:01:00Z", usageReview("nothing", "nothing", usageLater, "nothing")),
		},
	}, "2026-11-20T09:00:00Z")

	got := usageRead(t, d, `{"project":"p"}`)
	want := []usageFinding{
		{"reviewer", 2, 1, 2},
		{"gate", 1, 0, 1},
		{"ui", 0, 1, 0},
	}
	if len(got.Findings) != len(want) {
		t.Fatalf("findings %+v", got.Findings)
	}
	for i := range want {
		if got.Findings[i] != want[i] {
			t.Fatalf("findings %+v, want %+v", got.Findings, want)
		}
	}
}

func TestStatsUsageSince(t *testing.T) {
	d, store, p := runDaemon(t, nil)
	putUsageRun(t, store, runrec.Record{
		ID: "early", Project: p.Name, Item: "S1", State: runrec.StateCommitted, Round: 1,
		Roles: []runrec.RoleRecord{
			usageRole("implementer", "claude", "sonnet", 1, 111, 1, 1, 0, "ok", "2026-11-01T10:00:00Z", "2026-11-01T10:01:00Z", ""),
		},
	}, "2026-11-01T09:00:00Z")
	putUsageRun(t, store, runrec.Record{
		ID: "late", Project: p.Name, Item: "S2", State: runrec.StateCommitted, Round: 1,
		Roles: []runrec.RoleRecord{
			usageRole("implementer", "claude", "sonnet", 1, 222, 2, 2, 0, "ok", "2026-11-30T10:00:00Z", "2026-11-30T10:01:00Z", ""),
		},
	}, "2026-11-30T09:00:00Z")
	putUsageRun(t, store, runrec.Record{
		ID: "other", Project: "elsewhere", Item: "S9", State: runrec.StateCommitted, Round: 1,
		Roles: []runrec.RoleRecord{
			usageRole("implementer", "claude", "sonnet", 1, 333, 3, 3, 0, "ok", "2026-11-30T10:00:00Z", "2026-11-30T10:01:00Z", ""),
		},
	}, "2026-11-30T09:00:00Z")

	got := usageRead(t, d, `{"project":"p","since":"2026-11-15"}`)
	if got.Since != "2026-11-15" || got.Runs != 1 || len(got.Rows) != 1 || got.Rows[0].Tokens != 222 {
		t.Fatalf("since filter %+v", got)
	}
	_, err := d.handle(context.Background(), "stats.usage", json.RawMessage(`{"since":"yesterday"}`))
	if err == nil || ipc.ErrorOf(err).Code != CodeBadParams {
		t.Fatalf("bad date %v", err)
	}
}

func TestStatsUsageUnknownCostIsADash(t *testing.T) {
	d, store, p := runDaemon(t, nil)
	putUsageRun(t, store, runrec.Record{
		ID: "r1", Project: p.Name, Item: "S1", State: runrec.StateCommitted, Round: 1,
		Roles: []runrec.RoleRecord{
			usageRole("implementer", "codex", "gpt-5", 1, 10, 0, 0, 0, "ok", "2026-11-20T10:00:00Z", "2026-11-20T10:01:00Z", ""),
			usageRole("implementer", "claude", "sonnet", 1, 10, 0, 1.5, 0, "ok", "2026-11-20T11:00:00Z", "2026-11-20T11:01:00Z", ""),
			usageRole("reviewer", "grok", "grok-2", 1, 10, 1.25, 4, 0, "ok", "2026-11-20T12:00:00Z", "2026-11-20T12:01:00Z", ""),
		},
	}, "2026-11-20T09:00:00Z")
	got := usageRead(t, d, `{"project":"p"}`)
	codex := usageRowOf(got.Rows, "implementer", "codex", "gpt-5")
	if codex.CostUSD != nil {
		t.Fatalf("codex cost %+v, want none", codex.CostUSD)
	}
	claude := usageRowOf(got.Rows, "implementer", "claude", "sonnet")
	if claude.CostUSD == nil || *claude.CostUSD != 0 {
		t.Fatalf("claude step cost %+v, want 0", claude.CostUSD)
	}
	grok := usageRowOf(got.Rows, "reviewer", "grok", "grok-2")
	if grok.CostUSD == nil || *grok.CostUSD != 1.25 {
		t.Fatalf("grok cost %+v, want the step cost 1.25", grok.CostUSD)
	}
}

func TestStatsUsageLocalVendorCostsZero(t *testing.T) {
	d, store, p := runDaemon(t, nil)
	putUsageRun(t, store, runrec.Record{
		ID: "r1", Project: p.Name, Item: "S1", State: runrec.StateCommitted, Round: 1,
		Roles: []runrec.RoleRecord{
			usageRole("implementer", "claude-local", "qwen", 1, 10, 12.5, 12.5, 0, "ok", "2026-11-20T10:00:00Z", "2026-11-20T10:01:00Z", ""),
			usageRole("implementer", "codex-local", "qwen", 1, 10, 0, 0, 0, "ok", "2026-11-20T11:00:00Z", "2026-11-20T11:01:00Z", ""),
			usageRole("implementer", "claude", "sonnet", 1, 10, 1.5, 1.5, 0, "ok", "2026-11-20T12:00:00Z", "2026-11-20T12:01:00Z", ""),
		},
	}, "2026-11-20T09:00:00Z")
	got := usageRead(t, d, `{"project":"p"}`)
	for _, vendor := range []string{"claude-local", "codex-local"} {
		row := usageRowOf(got.Rows, "implementer", vendor, "qwen")
		if row.CostUSD == nil || *row.CostUSD != 0 {
			t.Errorf("%s cost %+v, want a known cost of 0", vendor, row.CostUSD)
		}
	}
	claude := usageRowOf(got.Rows, "implementer", "claude", "sonnet")
	if claude.CostUSD == nil || *claude.CostUSD != 1.5 {
		t.Errorf("claude cost %+v, want the recorded 1.5", claude.CostUSD)
	}
}

func TestStatsUsageLocalMidSliverCostIsZero(t *testing.T) {
	d, store, p := runDaemon(t, nil)
	putSliver(t, store, p.Name, "a1", "c1", 1, 2, usageStep("reviewer", "claude-local", 7, 12.5))
	got := usageRead(t, d, `{"project":"p"}`).Chains
	if got.MidSteps != 1 || got.MidCostUSD == nil || *got.MidCostUSD != 0 || !got.MidCostKnown {
		t.Fatalf("chains %+v, want 1 mid step with a known mid cost of 0", got)
	}
}

func TestStatsUsageIgnoresFixTagsOutsideFindings(t *testing.T) {
	for _, role := range []string{"reviewer", "gate"} {
		t.Run(role, func(t *testing.T) {
			d, store, p := runDaemon(t, nil)
			body := usageReview(usageOwner+"\n  The question mentions [fix] as an example.", "nothing", "nothing", "nothing")
			if role == "gate" {
				body = usageGate(usageOwner + "\n  The question mentions [fix] as an example.")
			}
			putUsageRun(t, store, runrec.Record{ID: "quoted", Project: p.Name, Round: 2,
				Roles: []runrec.RoleRecord{{Role: role, Round: 1, Report: body}},
			}, "2026-11-20T09:00:00Z")
			got := usageRead(t, d, `{"project":"p"}`)
			if len(got.Findings) != 1 || got.Findings[0].Fix != 0 || got.Findings[0].Owner != 1 || got.EmptyFixRounds != 1 {
				t.Fatalf("quoted tag counted as a fix: %+v", got)
			}
		})
	}
}

func TestStatsUsageCountsBoldFixTags(t *testing.T) {
	for _, role := range []string{"reviewer", "gate"} {
		t.Run(role, func(t *testing.T) {
			d, store, p := runDaemon(t, nil)
			fixes := "- **[fix]** engine.go:42 drops the error.\n- __[fix]__ engine.go:50 drops another error."
			body := usageReview(fixes, "nothing", "nothing", "nothing")
			if role == "gate" {
				body = usageGate(fixes)
			}
			putUsageRun(t, store, runrec.Record{ID: "bold", Project: p.Name, Round: 2,
				Roles: []runrec.RoleRecord{{Role: role, Round: 1, Report: body}},
			}, "2026-11-20T09:00:00Z")
			got := usageRead(t, d, `{"project":"p"}`)
			if len(got.Findings) != 1 || got.Findings[0].Fix != 2 || got.EmptyFixRounds != 0 {
				t.Fatalf("bold fixes not counted: %+v", got)
			}
		})
	}
}

func TestStatsUsageCountsIndividualFixFindings(t *testing.T) {
	cases := []struct {
		name       string
		a, b, c, d string
		want       int
	}{
		{"bullets", "- first fix\n* second fix\n+ third fix", "nothing", "nothing", "nothing", 3},
		{"numbered", "1. first fix\n2) second fix\n3. third fix", "nothing", "nothing", "nothing", 3},
		{"paragraphs", "first fix\nwrapped evidence\n\nsecond fix\n\nthird fix", "nothing", "nothing", "nothing", 3},
		{"mixed", usageFix + "\nuntagged first fix\n\nuntagged second fix\n\n- third untagged fix\n" + usageFix2, "nothing", "nothing", "nothing", 5},
		{"plain_tag_then_paragraphs", "[fix] tagged fix\n\nfirst untagged fix\n\nsecond untagged fix", "nothing", "nothing", "nothing", 3},
		{"sections", "first fix\n\nsecond fix", "- third fix\n- fourth fix", "untagged direction is not a fix", "fifth fix", 5},
		{"continuations", "- first fix\nwrapped evidence\n\n  indented evidence\n  ### Evidence heading\n  more indented evidence\n- second fix", "nothing", "nothing", "nothing", 2},
		{"nested_items", "- first fix\n  - nested fix\n\n  indented evidence for the first item\n- final fix", "nothing", "nothing", "nothing", 3},
		{"code_example", "first fix\n\n```text\n- example only\n1. example only\n```\n\nsecond fix", "nothing", "nothing", "nothing", 2},
		{"hash_paragraphs", "### Evidence\n\n#123 loses state\n\n### Another area\n\nsecond fix", "nothing", "nothing", "nothing", 2},
	}
	for _, role := range []string{"reviewer", "architect", "ui", "ui-pass"} {
		for _, tc := range cases {
			t.Run(role+"/"+tc.name, func(t *testing.T) {
				d, store, p := runDaemon(t, nil)
				putUsageRun(t, store, runrec.Record{ID: "individual", Project: p.Name, Round: 2,
					Roles: []runrec.RoleRecord{{Role: role, Round: 1, Report: usageReview(tc.a, tc.b, tc.c, tc.d)}},
				}, "2026-11-20T09:00:00Z")
				got := usageRead(t, d, `{"project":"p"}`)
				if len(got.Findings) != 1 {
					t.Fatalf("findings %+v, want one role row", got.Findings)
				}
				if got.Findings[0].Fix != tc.want {
					t.Fatalf("individual fixes %d, want %d", got.Findings[0].Fix, tc.want)
				}
			})
		}
	}
}

func TestStatsUsageSumsHaikuLongRequests(t *testing.T) {
	d, store, p := runDaemon(t, nil)
	haiku := func(id string, req, long int) runrec.RoleRecord {
		r := usageStep("implementer", "claude", 10, 0.5)
		r.Model, r.HaikuRequests, r.HaikuLongRequests = "haiku", req, long
		return r
	}
	putUsageRun(t, store, runrec.Record{ID: "a", Project: p.Name, State: runrec.StateCommitted, Round: 1,
		Roles: []runrec.RoleRecord{haiku("a", 20, 1), haiku("a", 20, 0)}}, "2026-11-20T09:00:00Z")
	putUsageRun(t, store, runrec.Record{ID: "b", Project: p.Name, State: runrec.StateCommitted, Round: 1,
		Roles: []runrec.RoleRecord{haiku("b", 5, 0)}}, "2026-11-20T09:00:00Z")
	v, err := d.handle(context.Background(), "stats.usage", json.RawMessage(`{"project":"p"}`))
	if err != nil {
		t.Fatal(err)
	}
	raw, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	var body struct {
		Haiku *struct {
			Requests     int `json:"requests"`
			LongRequests int `json:"long_requests"`
		} `json:"haiku"`
	}
	if err := json.Unmarshal(raw, &body); err != nil {
		t.Fatal(err)
	}
	if body.Haiku == nil || body.Haiku.Requests != 45 || body.Haiku.LongRequests != 1 {
		t.Fatalf("haiku %+v, want 45 requests and 1 long in %s", body.Haiku, raw)
	}
	// A zero long count with requests present still serializes long_requests.
	putUsageRun(t, store, runrec.Record{ID: "zero", Project: "z", State: runrec.StateCommitted, Round: 1,
		Roles: []runrec.RoleRecord{haiku("zero", 2, 0)}}, "2026-11-20T09:00:00Z")
	v, err = d.handle(context.Background(), "stats.usage", json.RawMessage(`{"project":"z"}`))
	if err != nil {
		t.Fatal(err)
	}
	raw, err = json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(raw), `"haiku":{"requests":2,"long_requests":0}`) {
		t.Fatalf("zero-long haiku JSON %s, want requests 2 and long_requests 0", raw)
	}
	putUsageRun(t, store, runrec.Record{ID: "q", Project: "q", State: runrec.StateCommitted, Round: 1,
		Roles: []runrec.RoleRecord{usageStep("implementer", "claude", 10, 0.5)}}, "2026-11-20T09:00:00Z")
	v, err = d.handle(context.Background(), "stats.usage", json.RawMessage(`{"project":"q"}`))
	if err != nil {
		t.Fatal(err)
	}
	raw, err = json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(raw), `"haiku"`) {
		t.Fatalf("no-haiku project carries haiku: %s", raw)
	}
}

func TestStatsUsageCountsAcceptedReports(t *testing.T) {
	for _, role := range []string{"reviewer", "architect", "ui", "ui-pass", "gate"} {
		t.Run(role, func(t *testing.T) {
			d, store, p := runDaemon(t, nil)
			owner := "- [owner] Should we share the cache?"
			body := usageReview(usageFix+"\n"+owner, usageFix2, usageLater, "nothing")
			if role == "gate" {
				body = usageGate(usageFix + "\n" + owner + "\n" + usageFix2 + "\n" + usageLater)
			}
			putUsageRun(t, store, runrec.Record{ID: "accepted", Project: p.Name, State: runrec.StateCommitted, Round: 2,
				Roles: []runrec.RoleRecord{{Role: role, Round: 1, Report: body, ShapeAccepted: true}},
			}, "2026-11-20T09:00:00Z")
			got := usageRead(t, d, `{"project":"p"}`)
			want := usageFinding{Role: role, Fix: 2, Owner: 1, Later: 1}
			if len(got.Findings) != 1 || got.Findings[0] != want {
				t.Errorf("accepted findings %+v, want %+v", got.Findings, want)
			}
			if got.EmptyFixRounds != 0 {
				t.Errorf("accepted report empty fix rounds %d, want 0", got.EmptyFixRounds)
			}
		})
	}
}
