// SPDX-License-Identifier: GPL-3.0-or-later

package daemon

import (
	"context"
	"encoding/json"
	"fmt"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/squalor-xyz/ork/internal/ipc"
	"github.com/squalor-xyz/ork/internal/runrec"
)

type scoreAttemptBody struct {
	Run          string   `json:"run"`
	Item         string   `json:"item"`
	Size         string   `json:"size"`
	Vendor       string   `json:"vendor"`
	Model        string   `json:"model"`
	Landed       bool     `json:"landed"`
	FirstPass    bool     `json:"first_pass"`
	FixRounds    int      `json:"fix_rounds"`
	FixFindings  int      `json:"fix_findings"`
	LandFixes    int      `json:"land_fixes"`
	ErrorExits   int      `json:"error_exits"`
	ShapeRetries int      `json:"shape_retries"`
	Minutes      float64  `json:"minutes"`
	CostUSD      *float64 `json:"cost_usd"`
	Score        int      `json:"score"`
}

type scoreGroupBody struct {
	Vendor       string   `json:"vendor"`
	Model        string   `json:"model"`
	Size         string   `json:"size"`
	Attempts     int      `json:"attempts"`
	Landed       int      `json:"landed"`
	FirstPass    int      `json:"first_pass"`
	FixRounds    float64  `json:"fix_rounds"`
	FixFindings  float64  `json:"fix_findings"`
	LandFixes    int      `json:"land_fixes"`
	ErrorExits   int      `json:"error_exits"`
	ShapeRetries int      `json:"shape_retries"`
	Minutes      float64  `json:"minutes"`
	CostUSD      *float64 `json:"cost_usd"`
	Score        int      `json:"score"`
}

type scoreBody struct {
	Project  string             `json:"project"`
	Since    string             `json:"since"`
	Attempts []scoreAttemptBody `json:"attempts"`
	Groups   []scoreGroupBody   `json:"groups"`
}

func scoreRead(t *testing.T, d *Daemon, params string) scoreBody {
	t.Helper()
	v, err := d.handle(context.Background(), "stats.score", json.RawMessage(params))
	if err != nil {
		t.Fatal(err)
	}
	raw, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(raw), usageSecret) {
		t.Fatalf("reply carries record text: %s", raw)
	}
	var got scoreBody
	if err := json.Unmarshal(raw, &got); err != nil {
		t.Fatal(err)
	}
	return got
}

func scoreDaemon(t *testing.T) (*Daemon, *runrec.Store) {
	t.Helper()
	root := t.TempDir()
	d, store, _ := runDaemonIn(t, root, nil, listAllRoute(filepath.Join(root, "p"), `[{"id":"S1","title":"One","status":"done","fields":{"size":"S"}},{"id":"S2","title":"Two","status":"done","fields":{"size":"S"}},{"id":"S3","title":"Three","status":"open","fields":{"size":"M"}}]`))
	return d, store
}

func scoreRole(model, exit string, minutes int, cost float64) runrec.RoleRecord {
	r := usageRole("implementer", "claude", model, 1, 0, cost, cost, 0, exit, "2026-11-20T10:00:00Z", "2026-11-20T10:00:00Z", usageSecret)
	r.EndedAt = r.StartedAt.Add(time.Duration(minutes) * time.Minute)
	return r
}

func scoreScenario(t *testing.T) *Daemon {
	t.Helper()
	d, store := scoreDaemon(t)
	retry := scoreRole("qwen3.8-27b", "ok", 10, 0)
	retry.Vendor = "claude-local"
	retry.ShapeRetry = &runrec.Pending{}
	failed, fixed := retry, retry
	failed.Exit, failed.ShapeRetry = "error", nil
	fixed.Round, fixed.ShapeRetry = 2, nil
	fixed.Vendor, fixed.Model = "other", "other"
	review := usageRole("reviewer", "claude", "sonnet", 1, 0, 9, 9, 0, "error", "", "", usageReview("nothing", "nothing", "nothing", "nothing"))
	fixReview := review
	fixReview.Report = usageReview(usageFix, usageFix2, "nothing", "nothing")
	records := []runrec.Record{
		{ID: "r1", Project: "p", Item: "S1", State: runrec.StateCommitted, Round: 1, Roles: []runrec.RoleRecord{scoreRole("sonnet", "ok", 10, 1), review}},
		{ID: "r2", Project: "p", Item: "S2", State: runrec.StateCommitted, Round: 2, Roles: []runrec.RoleRecord{failed, retry, fixReview, fixed, review}},
		{ID: "r3", Project: "p", Item: "S3", State: runrec.StateStopped, Round: 1, Roles: []runrec.RoleRecord{scoreRole("sonnet", "ok", 5, .5)}},
		{ID: "r4", Project: "p", Item: "S1", State: runrec.StatePaused, Roles: []runrec.RoleRecord{scoreRole("sonnet", "ok", 1, 1)}},
		{ID: "r5", Project: "elsewhere", Item: "S1", State: runrec.StateCommitted, Roles: []runrec.RoleRecord{scoreRole("sonnet", "ok", 1, 1)}},
		{ID: "r6", Project: "p", Item: "S2", State: runrec.StateCommitted, Roles: []runrec.RoleRecord{review}},
	}
	for i, r := range records {
		putUsageRun(t, store, r, fmt.Sprintf("2026-11-%02dT09:00:00Z", 20+i))
	}
	return d
}

func scoreUSD(v float64) *float64 { return &v }

func TestStatsScoreComposite(t *testing.T) {
	got := scoreRead(t, scoreScenario(t), `{"project":"p"}`)
	want := []scoreAttemptBody{
		{Run: "r1", Item: "S1", Size: "S", Vendor: "claude", Model: "sonnet", Landed: true, FirstPass: true, Minutes: 10, CostUSD: scoreUSD(1), Score: 100},
		{Run: "r2", Item: "S2", Size: "S", Vendor: "claude-local", Model: "qwen3.8-27b", Landed: true, FixRounds: 1, FixFindings: 2, ErrorExits: 1, ShapeRetries: 1, Minutes: 30, CostUSD: scoreUSD(0), Score: 55},
		{Run: "r3", Item: "S3", Size: "M", Vendor: "claude", Model: "sonnet", Minutes: 5, CostUSD: scoreUSD(.5), Score: 45},
	}
	if got.Project != "p" || !reflect.DeepEqual(got.Attempts, want) {
		t.Fatalf("attempts %+v, want %+v", got, want)
	}
}

func TestStatsScoreGroups(t *testing.T) {
	got := scoreRead(t, scoreScenario(t), `{"project":"p"}`)
	want := []scoreGroupBody{
		{Vendor: "claude", Model: "sonnet", Size: "S", Attempts: 1, Landed: 1, FirstPass: 1, Minutes: 10, CostUSD: scoreUSD(1), Score: 100},
		{Vendor: "claude", Model: "sonnet", Size: "M", Attempts: 1, Minutes: 5, CostUSD: scoreUSD(.5), Score: 45},
		{Vendor: "claude", Model: "sonnet", Size: "all", Attempts: 2, Landed: 1, FirstPass: 1, Minutes: 7.5, CostUSD: scoreUSD(.75), Score: 73},
		{Vendor: "claude-local", Model: "qwen3.8-27b", Size: "S", Attempts: 1, Landed: 1, FixRounds: 1, FixFindings: 2, ErrorExits: 1, ShapeRetries: 1, Minutes: 30, CostUSD: scoreUSD(0), Score: 55},
		{Vendor: "claude-local", Model: "qwen3.8-27b", Size: "all", Attempts: 1, Landed: 1, FixRounds: 1, FixFindings: 2, ErrorExits: 1, ShapeRetries: 1, Minutes: 30, CostUSD: scoreUSD(0), Score: 55},
	}
	if !reflect.DeepEqual(got.Groups, want) {
		t.Fatalf("groups %+v, want %+v", got.Groups, want)
	}
	t.Run("mixed-costs", func(t *testing.T) {
		d := scoreScenario(t)
		role := scoreRole("sonnet", "lost", 0, 0)
		role.ShapeRetry = &runrec.Pending{}
		other := role
		other.Exit = "error"
		review := runrec.RoleRecord{Role: "reviewer", Report: usageReview(usageFix, usageFix2, "nothing", "nothing")}
		putUsageRun(t, d.runs.deps.Store, runrec.Record{ID: "extra", Project: "p", Item: "S1", State: runrec.StateCommitted, Round: 3, LandFixes: 1, Roles: []runrec.RoleRecord{role, other, review}}, "2026-11-26T00:00:00Z")
		groups := scoreRead(t, d, `{"project":"p"}`).Groups
		wantS := scoreGroupBody{Vendor: "claude", Model: "sonnet", Size: "S", Attempts: 2, Landed: 2, FirstPass: 1, FixRounds: .5, FixFindings: 1, LandFixes: 1, ErrorExits: 2, ShapeRetries: 2, Minutes: 5, CostUSD: scoreUSD(1), Score: 76}
		wantAll := scoreGroupBody{Vendor: "claude", Model: "sonnet", Size: "all", Attempts: 3, Landed: 2, FirstPass: 1, FixRounds: 1.0 / 3, FixFindings: 2.0 / 3, LandFixes: 1, ErrorExits: 2, ShapeRetries: 2, Minutes: 5, CostUSD: scoreUSD(.75), Score: 65}
		if !reflect.DeepEqual(groups[0], wantS) || !reflect.DeepEqual(groups[2], wantAll) {
			t.Fatalf("mixed means: %+v", groups)
		}
	})
}

func TestStatsScoreFixRoundsLeaveOutLandAndOwnerFixes(t *testing.T) {
	d, store := scoreDaemon(t)
	putUsageRun(t, store, runrec.Record{ID: "r", Project: "p", Item: "S1", State: runrec.StateCommitted, Round: 3, LandFixes: 1, Fixes: []runrec.OwnerFix{{}}, Roles: []runrec.RoleRecord{scoreRole("sonnet", "ok", 0, 0)}}, "")
	a := scoreRead(t, d, `{"project":"p"}`).Attempts[0]
	if a.FixRounds != 0 || !a.FirstPass || a.LandFixes != 1 || a.Score != 95 {
		t.Fatalf("land/owner corrections: %+v", a)
	}
}

func TestStatsScoreCapsFixRoundsAndFindings(t *testing.T) {
	d, store := scoreDaemon(t)
	review := runrec.RoleRecord{Role: "reviewer", Report: usageReview(strings.Repeat(usageFix+"\n", 6), "nothing", "nothing", "nothing")}
	putUsageRun(t, store, runrec.Record{ID: "r", Project: "p", Item: "S1", State: runrec.StateCommitted, Round: 5, Roles: []runrec.RoleRecord{scoreRole("sonnet", "ok", 0, 0), review}}, "")
	a := scoreRead(t, d, `{"project":"p"}`).Attempts[0]
	if a.FixRounds != 4 || a.FixFindings != 6 || a.FirstPass || a.Score != 50 {
		t.Fatalf("caps: %+v", a)
	}
}

func TestStatsScoreCountsLostExits(t *testing.T) {
	d, store := scoreDaemon(t)
	putUsageRun(t, store, runrec.Record{ID: "r", Project: "p", Item: "S1", State: runrec.StateStopped, Round: 1, Roles: []runrec.RoleRecord{scoreRole("sonnet", "lost", 0, 0)}}, "")
	a := scoreRead(t, d, `{"project":"p"}`).Attempts[0]
	if a.ErrorExits != 1 || a.Score != 40 {
		t.Fatalf("lost exit: %+v", a)
	}
}

func TestStatsScoreUnknownSize(t *testing.T) {
	d, store := scoreDaemon(t)
	putUsageRun(t, store, runrec.Record{ID: "r", Project: "p", Item: "S9", State: runrec.StateCommitted, Round: 1, Roles: []runrec.RoleRecord{scoreRole("sonnet", "ok", 0, 0)}}, "")
	got := scoreRead(t, d, `{"project":"p"}`)
	if got.Attempts[0].Size != "-" || got.Groups[0].Size != "-" {
		t.Fatalf("unknown size: %+v", got)
	}
}

func TestStatsScoreSince(t *testing.T) {
	got := scoreRead(t, scoreScenario(t), `{"project":"p","since":"2026-11-21"}`)
	if got.Since != "2026-11-21" || len(got.Attempts) != 2 || got.Attempts[0].Run != "r2" {
		t.Fatalf("since: %+v", got)
	}
}

func TestStatsScoreBadSince(t *testing.T) {
	d, _ := scoreDaemon(t)
	_, err := d.handle(context.Background(), "stats.score", json.RawMessage(`{"project":"p","since":"bad"}`))
	e, ok := err.(*ipc.Error)
	if !ok || e.Code != CodeBadParams || !strings.Contains(e.Message, "since") {
		t.Fatalf("bad since: %v", err)
	}
}

func TestStatsScoreEmpty(t *testing.T) {
	d, _ := scoreDaemon(t)
	got := scoreRead(t, d, `{"project":"p"}`)
	if got.Attempts == nil || got.Groups == nil || len(got.Attempts) != 0 || len(got.Groups) != 0 {
		t.Fatalf("empty: %+v", got)
	}
}

func TestStatsScoreTimeCostMedians(t *testing.T) {
	d, store := scoreDaemon(t)
	for i, v := range []struct {
		minutes int
		cost    float64
		score   int
	}{{0, 0, 100}, {10, 1, 100}, {30, 9, 96}} {
		role := scoreRole("sonnet", "ok", v.minutes, v.cost)
		role.SessionCostUSD = 1 // A recorded zero own cost remains known.
		putUsageRun(t, store, runrec.Record{ID: fmt.Sprint(i), Project: "p", Item: "S1", State: runrec.StateCommitted, Round: 1, Roles: []runrec.RoleRecord{role}}, fmt.Sprintf("2026-11-%02dT00:00:00Z", 20+i))
	}
	got := scoreRead(t, d, `{"project":"p"}`)
	for i, want := range []int{100, 100, 96} {
		if got.Attempts[i].Score != want {
			t.Errorf("attempt %d score %d want %d", i, got.Attempts[i].Score, want)
		}
	}
	if got.Attempts[0].CostUSD == nil || *got.Attempts[0].CostUSD != 0 {
		t.Errorf("reported zero cost: %+v", got.Attempts[0])
	}
	if g := got.Groups[0]; g.Score != 99 || g.Minutes != 40.0/3 || g.CostUSD == nil || *g.CostUSD != 10.0/3 {
		t.Fatalf("means: %+v", g)
	}
}

func TestStatsScoreEvenCostMedian(t *testing.T) {
	d, store := scoreDaemon(t)
	for i, cost := range []float64{1, 9} {
		putUsageRun(t, store, runrec.Record{ID: fmt.Sprint(i), Project: "p", Item: "S1", State: runrec.StateCommitted, Round: 1, Roles: []runrec.RoleRecord{scoreRole("sonnet", "ok", 10, cost)}}, fmt.Sprintf("2026-11-%02dT00:00:00Z", 20+i))
	}
	got := scoreRead(t, d, `{"project":"p"}`)
	if got.Attempts[1].Score != 99 {
		t.Fatalf("even cost median: %+v", got.Attempts)
	}
}

func TestStatsScoreZeroMedianCost(t *testing.T) {
	d, store := scoreDaemon(t)
	for i, cost := range []float64{0, 0, 9} {
		role := scoreRole("sonnet", "ok", 0, cost)
		role.SessionCostUSD = 1
		putUsageRun(t, store, runrec.Record{ID: fmt.Sprint(i), Project: "p", Item: "S1", State: runrec.StateCommitted, Round: 1, Roles: []runrec.RoleRecord{role}}, fmt.Sprintf("2026-11-%02dT00:00:00Z", 20+i))
	}
	got := scoreRead(t, d, `{"project":"p"}`)
	if got.Attempts[2].Score != 100 {
		t.Fatalf("zero median cost: %+v", got.Attempts[2])
	}
}

// A local attempt's recorded cost stays out of the S median: the cloud attempt
// costing 9 is 5/9 of full cost marks (median of 1 and 9), not 1/9 (median of
// 0.5, 1 and 9), so its score is 99, not 98.
func TestStatsScoreLocalVendorCostsZero(t *testing.T) {
	d, store := scoreDaemon(t)
	local := scoreRole("qwen3.8-27b", "ok", 10, 0.5)
	local.Vendor = "claude-local"
	records := []runrec.Record{
		{ID: "cheap", Project: "p", Item: "S1", State: runrec.StateCommitted, Round: 1, Roles: []runrec.RoleRecord{scoreRole("sonnet", "ok", 10, 1)}},
		{ID: "dear", Project: "p", Item: "S1", State: runrec.StateCommitted, Round: 1, Roles: []runrec.RoleRecord{scoreRole("sonnet", "ok", 10, 9)}},
		{ID: "local", Project: "p", Item: "S1", State: runrec.StateCommitted, Round: 1, Roles: []runrec.RoleRecord{local}},
	}
	for i, r := range records {
		putUsageRun(t, store, r, fmt.Sprintf("2026-11-%02dT09:00:00Z", 20+i))
	}
	got := scoreRead(t, d, `{"project":"p"}`)
	if a := got.Attempts[2]; a.CostUSD == nil || *a.CostUSD != 0 {
		t.Fatalf("local attempt cost %+v, want a known cost of 0", a)
	}
	if a := got.Attempts[1]; a.Score != 99 {
		t.Fatalf("cloud attempt score %d, want 99: the local cost must not move the median", a.Score)
	}
	// M has no cloud cost, so the local attempts' $0 gives full cost marks: the
	// 30-minute attempt is 20/30 of full time marks, averaged with full cost marks.
	for i, minutes := range []int{10, 30} {
		local := scoreRole("qwen3.8-27b", "ok", minutes, 0)
		local.Vendor = "claude-local"
		putUsageRun(t, store, runrec.Record{ID: fmt.Sprint("m", i), Project: "p", Item: "S3", State: runrec.StateCommitted, Round: 1, Roles: []runrec.RoleRecord{local}}, fmt.Sprintf("2026-11-%02dT09:00:00Z", 23+i))
	}
	if a := scoreRead(t, d, `{"project":"p"}`).Attempts[4]; a.Score != 99 {
		t.Fatalf("local-only size score %d, want 99: full cost marks for a local attempt", a.Score)
	}
}

func TestStatsScoreClampFixRounds(t *testing.T) {
	d, store := scoreDaemon(t)
	putUsageRun(t, store, runrec.Record{ID: "r", Project: "p", Item: "S1", State: runrec.StateCommitted, Round: 1, LandFixes: 1, Roles: []runrec.RoleRecord{scoreRole("sonnet", "ok", 0, 0)}}, "")
	a := scoreRead(t, d, `{"project":"p"}`).Attempts[0]
	if a.FixRounds != 0 || !a.FirstPass || a.Score != 95 {
		t.Fatalf("clamped: %+v", a)
	}
}

func TestStatsScoreSort(t *testing.T) {
	root := t.TempDir()
	d, store, _ := runDaemonIn(t, root, nil, listAllRoute(filepath.Join(root, "p"), `[{"id":"S","fields":{"size":"S"}},{"id":"M","fields":{"size":"M"}},{"id":"L","fields":{"size":"L"}},{"id":"X","fields":{"size":"X"}},{"id":"A","fields":{"size":"A"}}]`))
	for i, item := range []string{"S", "M", "L", "X", "A", "missing"} {
		created := "2026-11-21T00:00:00Z"
		if i == 5 {
			created = "2026-11-20T00:00:00Z"
		}
		putUsageRun(t, store, runrec.Record{ID: fmt.Sprint(i), Project: "p", Item: item, State: runrec.StateCommitted, Round: 1, Roles: []runrec.RoleRecord{scoreRole("sonnet", "ok", 0, 0)}}, created)
	}
	for _, model := range []string{"aaa", "zzz"} {
		putUsageRun(t, store, runrec.Record{ID: "extra-" + model, Project: "p", Item: "S", State: runrec.StateCommitted, Round: 1, Roles: []runrec.RoleRecord{scoreRole(model, "ok", 0, 0)}}, "2026-11-22T00:00:00Z")
	}
	got := scoreRead(t, d, `{"project":"p"}`)
	var ids, sizes []string
	for _, a := range got.Attempts {
		ids = append(ids, a.Run)
	}
	for _, g := range got.Groups {
		sizes = append(sizes, g.Model+"/"+g.Size)
	}
	if !reflect.DeepEqual(ids, []string{"5", "0", "1", "2", "3", "4", "extra-aaa", "extra-zzz"}) {
		t.Fatalf("attempt order %v", ids)
	}
	if !reflect.DeepEqual(sizes, []string{"aaa/S", "aaa/all", "sonnet/S", "sonnet/M", "sonnet/L", "sonnet/A", "sonnet/X", "sonnet/-", "sonnet/all", "zzz/S", "zzz/all"}) {
		t.Fatalf("size order %v", sizes)
	}
}

func TestStatsScoreReadsReportFiles(t *testing.T) {
	d, store := scoreDaemon(t)
	review := runrec.RoleRecord{Role: "reviewer", Round: 1, Report: usageReview(usageFix, "nothing", "nothing", "nothing")}
	putUsageRun(t, store, runrec.Record{ID: "r", Project: "p", Item: "S1", State: runrec.StateCommitted, Round: 2, Roles: []runrec.RoleRecord{scoreRole("sonnet", "ok", 0, 0), review}}, "")
	a := scoreRead(t, d, `{"project":"p"}`).Attempts[0]
	if a.FixFindings != 1 {
		t.Fatalf("fix findings %d, want 1 read from the report file: %+v", a.FixFindings, a)
	}
}

func TestStatsScoreFractionalMinutes(t *testing.T) {
	d, store := scoreDaemon(t)
	role := scoreRole("sonnet", "ok", 0, 0)
	role.EndedAt = role.StartedAt.Add(time.Second)
	roles := []runrec.RoleRecord{role, role, role, role, role, role, role}
	putUsageRun(t, store, runrec.Record{ID: "r", Project: "p", Item: "S1", State: runrec.StateCommitted, Round: 1, Roles: roles}, "")
	a := scoreRead(t, d, `{"project":"p"}`).Attempts[0]
	if a.Minutes != 7.0/60 {
		t.Fatalf("minutes %.17g, want %.17g", a.Minutes, 7.0/60)
	}
}
