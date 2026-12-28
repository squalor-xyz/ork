// SPDX-License-Identifier: GPL-3.0-or-later

package slicercli

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/squalor-xyz/ork/internal/clirun"
	"github.com/squalor-xyz/ork/internal/clitest"
)

func TestMain(m *testing.M) {
	clitest.Main()
	os.Exit(clitest.Run(m))
}

const root = "/projects/ork"

func TestLastSpecWriteReadsTheNewestEditOrPromote(t *testing.T) {
	for _, tc := range []struct {
		name, body, code string
		exit             int
		found            bool
	}{
		{"write", `[{"when":"2026-11-26T01:00:00Z","item":"S10","action":"edit","note":"Implement","by":"Jon"}]`, "", 0, true},
		{"empty", `[]`, "", 0, false},
		{"error", `{"error":{"code":"not_found","message":"missing"}}`, "not_found", 2, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c, _ := client(t, clitest.Route{Tool: "slicer", Args: []string{"log", "--item", "S10", "--action", "edit", "--action", "promote", "--limit", "1", "--json", "--lean", "--root", root}, Stdout: tc.body, Exit: tc.exit})
			got, found, err := c.LastSpecWrite(context.Background(), root, "S10")
			if tc.code != "" {
				var tool *clirun.ToolError
				if !errors.As(err, &tool) || tool.Code != tc.code {
					t.Fatalf("error = %v", err)
				}
				return
			}
			if err != nil || found != tc.found {
				t.Fatalf("write = %v, %v, %v", got, found, err)
			}
			if found && got.Format(time.RFC3339) != "2026-11-26T01:00:00Z" {
				t.Fatalf("write time = %v", got)
			}
		})
	}
}

func TestLastSectionWrite(t *testing.T) {
	for _, tc := range []struct {
		name, body, want string
		exit             int
	}{
		{"Files", `[{"action":"edit","note":"Implement","when":"2026-11-26T03:00:00Z"},{"action":"edit","note":"fIlEs","when":"2026-11-26T02:00:00Z"},{"action":"promote","when":"2026-11-26T01:00:00Z"}]`, "2026-11-26T02:00:00Z", 0},
		{"promote", `[{"action":"edit","note":"Why","when":"2026-11-26T03:00:00Z"},{"action":"promote","when":"2026-11-26T01:00:00Z"}]`, "2026-11-26T01:00:00Z", 0},
		{"absent", `[{"action":"edit","note":"Why","when":"2026-11-26T03:00:00Z"}]`, "", 0},
		{"error", `{"error":{"code":"not_found","message":"missing"}}`, "", 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c, _ := client(t, clitest.Route{Tool: "slicer", Args: []string{"log", "--item", "S10", "--action", "edit", "--action", "promote", "--limit", "200", "--json", "--lean", "--root", root}, Stdout: tc.body, Exit: tc.exit})
			got, found, err := c.LastSectionWrite(context.Background(), root, "S10", "Files")
			if tc.exit != 0 {
				var tool *clirun.ToolError
				if !errors.As(err, &tool) || tool.Code != "not_found" {
					t.Fatalf("error = %v", err)
				}
				return
			}
			if err != nil || found != (tc.want != "") || (found && got.Format(time.RFC3339) != tc.want) {
				t.Fatalf("write = %v, %v, %v; want %s", got, found, err, tc.want)
			}
		})
	}
}

func TestStatusLog(t *testing.T) {
	args := []string{"log", "--action", "status", "--action", "add", "--action", "retire", "--since", "2026-11-23T12:00:00Z", "--limit", "100000", "--json", "--lean", "--root", root}
	// The same instant in another zone: slicer gets it in UTC.
	since := time.Date(2026, 11, 23, 7, 0, 0, 0, time.FixedZone("EST", -5*60*60))
	c, _ := client(t, clitest.Route{Tool: "slicer", Args: args, Stdout: `[{"when":"2026-12-07T01:00:00Z","item":"S10","action":"status","from":"started","to":"done"}]`})
	got, err := c.StatusLog(context.Background(), root, since)
	if err != nil {
		t.Fatal(err)
	}
	want := []LogEntry{{When: "2026-12-07T01:00:00Z", Item: "S10", Action: "status", To: "done"}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("entries = %+v, want %+v", got, want)
	}

	c, _ = client(t, clitest.Route{Tool: "slicer", Args: args, Stdout: `{"error":{"code":"not_found","message":"missing"}}`, Exit: 2})
	got, err = c.StatusLog(context.Background(), root, since)
	var tool *clirun.ToolError
	if !errors.As(err, &tool) || tool.Code != "not_found" || got != nil {
		t.Fatalf("failed log = %+v, %v", got, err)
	}
}

func recorded(name string) string {
	return filepath.Join("..", "..", "testdata", "cli", "slicer", name)
}
func TestRelayPerRunDecodesTheRecordedOutput(t *testing.T) {
	c, _ := client(t, route("relay-run-stats-per-run.json", "relay-run", "stats", "--json", "--since", "2026-12-03", "--root", root))
	got, err := c.RelayStatsPerRun(context.Background(), root, "2026-12-03")
	if err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(recorded("relay-run-stats-per-run.json"))
	if err != nil {
		t.Fatal(err)
	}
	var want struct {
		PerRun []map[string]any `json:"per_run"`
	}
	if err := json.Unmarshal(raw, &want); err != nil {
		t.Fatal(err)
	}
	data, err := json.Marshal(got.PerRun)
	if err != nil {
		t.Fatal(err)
	}
	var actual []map[string]any
	if err := json.Unmarshal(data, &actual); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(actual, want.PerRun) {
		t.Fatalf("per_run fields differ: got %s", data)
	}
}

func TestRelayPerRunDecodesByModel(t *testing.T) {
	c, _ := client(t, route("relay-run-stats-per-run.json", "relay-run", "stats", "--json", "--since", "2026-12-03", "--root", root))
	got, err := c.RelayStatsPerRun(context.Background(), root, "2026-12-03")
	if err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(recorded("relay-run-stats-per-run.json"))
	if err != nil {
		t.Fatal(err)
	}
	var want struct {
		ByModel []map[string]any `json:"by_model"`
	}
	if err := json.Unmarshal(raw, &want); err != nil {
		t.Fatal(err)
	}
	if len(want.ByModel) == 0 {
		t.Fatal("recorded file has no by_model rows")
	}
	data, err := json.Marshal(got.ByModel)
	if err != nil {
		t.Fatal(err)
	}
	var actual []map[string]any
	if err := json.Unmarshal(data, &actual); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(actual, want.ByModel) {
		t.Fatalf("by_model fields differ: got %s", data)
	}

	for _, tc := range []struct {
		name, body string
		wantNil    bool
	}{
		{"absent", `{"per_run":[]}`, true},
		{"empty", `{"per_run":[],"by_model":[]}`, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c, _ := client(t, clitest.Route{Tool: "slicer", Args: []string{"relay-run", "stats", "--json", "--root", root}, Stdout: tc.body})
			got, err := c.RelayStatsPerRun(context.Background(), root, "")
			if err != nil {
				t.Fatal(err)
			}
			if (got.ByModel == nil) != tc.wantNil || len(got.ByModel) != 0 {
				t.Fatalf("ByModel = %#v, want nil=%v and empty", got.ByModel, tc.wantNil)
			}
		})
	}
}

func TestRelayRunStepDecodesVerdict(t *testing.T) {
	var run RelayRun
	if err := json.Unmarshal([]byte(`{"steps":[{"role":"gate","verdict":"PASS"},{"role":"reviewer"}]}`), &run); err != nil {
		t.Fatal(err)
	}
	if run.Steps[0].Verdict != "PASS" {
		t.Fatalf("gate verdict = %q", run.Steps[0].Verdict)
	}
	if run.Steps[1].Verdict != "" {
		t.Fatalf("reviewer verdict = %q", run.Steps[1].Verdict)
	}
}

func client(t *testing.T, routes ...clitest.Route) (Client, *clitest.Fake) {
	t.Helper()
	fake := clitest.Install(t, routes...)
	return Client{Bin: fake.Bin("slicer")}, fake
}

func route(file string, args ...string) clitest.Route {
	return clitest.Route{Tool: "slicer", Args: args, File: recorded(file)}
}

func TestRelayStatsDecodesTheRecordedOutput(t *testing.T) {
	raw, err := os.ReadFile(recorded("relay-run-stats.json"))
	if err != nil {
		t.Fatal(err)
	}
	// An unknown per-run shape must not affect aggregate decoding.
	body := strings.TrimSuffix(strings.TrimSpace(string(raw)), "}") + `,"per_run":{"unknown":"ignored"}}`
	c, _ := client(t, clitest.Route{Tool: "slicer", Args: []string{"relay-run", "stats", "--json", "--root", root}, Stdout: body})
	got, err := c.RelayStats(context.Background(), root, "")
	if err != nil {
		t.Fatal(err)
	}
	encoded, err := json.Marshal(got)
	if err != nil {
		t.Fatal(err)
	}
	var want, actual any
	if err := json.Unmarshal(raw, &want); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(encoded, &actual); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(actual, want) {
		t.Fatalf("stats JSON = %s; want %s", encoded, raw)
	}
}

func TestRelayStatsNullMediansDecodeAsAbsent(t *testing.T) {
	c, _ := client(t, route("relay-run-stats-empty.json", "relay-run", "stats", "--json", "--since", "2099-01-01", "--root", root))
	got, err := c.RelayStats(context.Background(), root, "2099-01-01")
	if err != nil {
		t.Fatal(err)
	}
	if got.WallSeconds.Median != nil || got.WallSeconds.Max != nil || got.OwnerWait.MedianSeconds != nil || got.OwnerWait.MaxSeconds != nil || len(got.Roles) != 0 || got.Since == nil || *got.Since != "2099-01-01T00:00:00Z" {
		t.Fatalf("null stats: %+v", got)
	}
	var zero RelayStats
	if err := json.Unmarshal([]byte(`{"wall_seconds":{"median":0,"max":0},"owner_wait":{"median_seconds":0,"max_seconds":0}}`), &zero); err != nil {
		t.Fatal(err)
	}
	for _, p := range []*int{zero.WallSeconds.Median, zero.WallSeconds.Max, zero.OwnerWait.MedianSeconds, zero.OwnerWait.MaxSeconds} {
		if p == nil || *p != 0 {
			t.Fatalf("zero was lost: %v", p)
		}
	}
}

func TestRelayStatsPassesSinceAndRoot(t *testing.T) {
	for _, since := range []string{"", "2026-10-23"} {
		t.Run(since, func(t *testing.T) {
			args := []string{"relay-run", "stats", "--json"}
			if since != "" {
				args = append(args, "--since", since)
			}
			args = append(args, "--root", root)
			c, _ := client(t, route("relay-run-stats.json", args...))
			got, err := c.RelayStats(context.Background(), root, since)
			if err != nil {
				t.Fatal(err)
			}
			if got.Runs.Total != 174 {
				t.Fatalf("runs = %d", got.Runs.Total)
			}
		})
	}
}

func TestRelayStatsKeepsSlicersErrorCode(t *testing.T) {
	for _, code := range []string{"usage", "not_found"} {
		t.Run(code, func(t *testing.T) {
			body := `{"error":{"code":"` + code + `","message":"slicer diagnostic"}}`
			c, _ := client(t, clitest.Route{Tool: "slicer", Args: []string{"relay-run", "stats", "--json", "--root", root}, Stdout: body, Exit: 2})
			_, err := c.RelayStats(context.Background(), root, "")
			var tool *clirun.ToolError
			if !errors.As(err, &tool) || tool.Code != code || tool.Message != "slicer diagnostic" {
				t.Fatalf("error = %v", err)
			}
		})
	}
}

func TestItemFieldsReadReleaseTargetAndWave(t *testing.T) {
	var item Item
	if err := json.Unmarshal([]byte(`{"fields":{"release_target":"v1.2","wave":2}}`), &item); err != nil {
		t.Fatal(err)
	}
	if item.Fields.Target() != "v1.2" || item.Fields.Wave != 2 {
		t.Fatalf("fields: %+v", item.Fields)
	}
}

func TestItemFieldsFallBackToPassWhenOnlyPassIsPresent(t *testing.T) {
	for _, tc := range []struct{ raw, want string }{
		{`{"fields":{"pass":"v1.1"}}`, "v1.1"},
		{`{"fields":{"pass":"old","release_target":"v1.2","wave":null}}`, "v1.2"},
	} {
		var item Item
		if err := json.Unmarshal([]byte(tc.raw), &item); err != nil {
			t.Fatal(err)
		}
		if item.Fields.Target() != tc.want || item.Fields.Wave != 0 {
			t.Fatalf("fields: %+v, want %s without wave", item.Fields, tc.want)
		}
	}
}

func TestItemReadsItsParentFromFields(t *testing.T) {
	for _, tc := range []struct{ raw, want string }{
		{`{"fields":{"parent":"S1"}}`, "S1"},
		{`{"parent":"S1"}`, "S1"},
		{`{}`, ""},
	} {
		var item Item
		if err := json.Unmarshal([]byte(tc.raw), &item); err != nil {
			t.Fatal(err)
		}
		if got := item.ParentID(); got != tc.want {
			t.Fatalf("ParentID: got %q, want %q for %s", got, tc.want, tc.raw)
		}
	}
}

func TestList(t *testing.T) {
	c, fake := client(t, route("list.json", "list", "--json", "--lean", "--root", root))
	items, err := c.List(context.Background(), root)
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 11 {
		t.Fatalf("got %d items", len(items))
	}
	s02 := items[0]
	if s02.ID != "S02" || s02.Title != "Core: registry and CLI adapters" || s02.ShortTitle != "Core and adapters" ||
		s02.Status != "started" || !s02.HasSlice {
		t.Fatalf("S02: %+v", s02)
	}
	if s02.Claim == nil || s02.Claim.Owner != "Jon R" || s02.Claim.At != "2026-10-19T02:42:36Z" {
		t.Fatalf("S02 claim: %+v", s02.Claim)
	}
	want := Fields{Size: "M", Key: "v1.core", Pass: "v1", Importance: 3, Urgency: 3, Effort: 2, Attempts: 1}
	if !reflect.DeepEqual(s02.Fields, want) {
		t.Fatalf("S02 fields: %+v", s02.Fields)
	}
	if s10 := items[1]; s10.ID != "S10" || !reflect.DeepEqual(s10.DependsOn, []string{"S01"}) || s10.Claim != nil {
		t.Fatalf("S10: %+v", s10)
	}
	withNotes := 0
	for _, it := range items {
		if len(it.Notes) > 0 {
			withNotes++
		}
	}
	if withNotes == 0 {
		t.Fatal("no item kept its notes")
	}
	if calls := fake.CallsTo("slicer"); len(calls) != 1 {
		t.Fatalf("calls: %+v", calls)
	}
}

func TestShow(t *testing.T) {
	c, _ := client(t, route("show-S02.json", "show", "S02", "--json", "--lean", "--root", root))
	d, err := c.Show(context.Background(), root, "S02")
	if err != nil {
		t.Fatal(err)
	}
	if d.ID != "S02" || d.Status != "started" || d.Fields.Effort != 2 {
		t.Fatalf("detail: %+v", d.Item)
	}
	if d.Slice == nil {
		t.Fatal("no slice spec")
	}
	if d.Slice.Size != "M" || !strings.HasPrefix(d.Slice.Boundary, "**Not in this slice:**") || len(d.Slice.Lead) != 1 {
		t.Fatalf("spec: %+v", d.Slice)
	}
	var headings []string
	for _, s := range d.Slice.Sections {
		headings = append(headings, s.Heading)
	}
	if !reflect.DeepEqual(headings, []string{"Why", "Files", "Failing tests", "Implement", "Check", "Git"}) {
		t.Fatalf("headings: %v", headings)
	}
	if !strings.Contains(d.Slice.Sections[0].Body, "the\nregistry") {
		t.Fatalf("Why body: %q", d.Slice.Sections[0].Body)
	}
}

func TestGoals(t *testing.T) {
	c, _ := client(t, route("goals.json", "goals", "--json", "--root", root))
	g, err := c.Goals(context.Background(), root)
	if err != nil {
		t.Fatal(err)
	}
	if len(g.Records.Goal) == 0 || len(g.Records.NonGoal) == 0 {
		t.Fatalf("goal records: %d goals, %d non-goals", len(g.Records.Goal), len(g.Records.NonGoal))
	}
	first := g.Records.Goal[0]
	if first.ID != "C01" || first.Kind != "goal" || first.Status != "active" ||
		first.Title != "One clear owner for each relay step; no step lives in two tools" {
		t.Fatalf("first goal: %+v", first)
	}
	if ng := g.Records.NonGoal[0]; ng.ID != "C05" || ng.Kind != "non_goal" {
		t.Fatalf("non-goal kind: %+v", ng)
	}
}

func TestRelayRuns(t *testing.T) {
	c, _ := client(t, route("relay-run-list.json", "relay-run", "list", "--json", "--lean", "--root", root))
	runs, err := c.RelayRuns(context.Background(), root, false)
	if err != nil {
		t.Fatal(err)
	}
	if len(runs) != 3 {
		t.Fatalf("got %d runs", len(runs))
	}
	ended, active := runs[0], runs[1]
	if ended.ID != "run-20261019-004308-40d4" || ended.State != "ended" || ended.Outcome != "pass" ||
		!reflect.DeepEqual(ended.Items, []string{"S01"}) || ended.Worktree != "s01" ||
		ended.BeganAt != "2026-10-19T00:43:08Z" || len(ended.Steps) != 6 {
		t.Fatalf("ended run: %+v", ended)
	}
	if st := ended.Steps[1]; st.Role != "implementer" || st.Vendor != "claude" || st.Model != "haiku" ||
		st.Reasoning != "xhigh" || st.Phase != "done" || st.Parent != "1" {
		t.Fatalf("ended step 2: %+v", st)
	}
	if active.State != "active" || active.Counts.Running != 2 || active.Counts.Subagents != 1 ||
		active.Counts.Roles["orchestrator"] != 1 {
		t.Fatalf("active run: %+v", active)
	}
}

func TestRelayRunsActiveOnlyPassesFlag(t *testing.T) {
	c, _ := client(t, route("relay-run-list.json", "relay-run", "list", "--json", "--lean", "--active", "--root", root))
	if _, err := c.RelayRuns(context.Background(), root, true); err != nil {
		t.Fatal(err)
	}
}

func TestSnapshotPassesRootsPartsAndDecodesTheRecordedReply(t *testing.T) {
	c, fake := client(t, route("snapshot.json", "snapshot", "--json", "--lean", "--parts", "items,goals,runs", "--root", root))
	reply, err := c.Snapshot(context.Background(), []string{root}, []string{"items", "goals", "runs"})
	if err != nil {
		t.Fatal(err)
	}
	if calls := fake.CallsTo("slicer"); len(calls) != 1 {
		t.Fatalf("calls: %+v", calls)
	}
	if len(reply.Projects) != 1 || reply.Projects[0].Root != root || reply.Projects[0].Error != nil {
		t.Fatalf("projects: %+v", reply.Projects)
	}
	parts := reply.Projects[0].Parts
	if parts["items"].Revision != "a3f90c1b7e52" || parts["goals"].Revision != "7be2d4410c8f" || parts["runs"].Revision != "c90b3a6e18d5" {
		t.Fatalf("revisions: %+v", parts)
	}
	items, err := parts["items"].Items()
	if err != nil || len(items) != 11 || items[0].Title != "Core: registry and CLI adapters" || items[1].DependsOn[0] != "S01" {
		t.Fatalf("items: %d, %v", len(items), err)
	}
	goals, err := parts["goals"].Goals()
	if err != nil || len(goals.Records.Goal) != 11 || len(goals.Records.NonGoal) != 7 {
		t.Fatalf("goals: %+v, %v", goals, err)
	}
	runs, err := parts["runs"].RelayRuns()
	if err != nil || len(runs) != 3 || runs[1].Steps[1].Vendor != "claude" || runs[1].Steps[1].BeganAt != "2026-10-19T02:42:11Z" {
		t.Fatalf("runs: %+v, %v", runs, err)
	}
}

func TestSnapshotKeepsTheOtherProjectsWhenOneFails(t *testing.T) {
	// slicer prints every project and exits non-zero when one has an error.
	reply := `{"snapshot":2,"slicer":"1.22.1","contract":12,"projects":[` +
		`{"root":"/a","revision":"r","parts":{"runs":{"revision":"x","fingerprint":null,"value":{"runs":[]}}},"error":null},` +
		`{"root":"/b","revision":null,"parts":{},"error":{"code":"io","message":"cannot read","command":"snapshot"}}]}`
	c, _ := client(t, clitest.Route{Tool: "slicer", Args: []string{"snapshot", "--json", "--lean", "--parts", "runs", "--root", "/a", "--root", "/b"}, Stdout: reply, Exit: 3})
	got, err := c.Snapshot(context.Background(), []string{"/a", "/b"}, []string{"runs"})
	if err != nil {
		t.Fatal(err)
	}
	if got.Projects[0].Error != nil || got.Projects[0].Parts["runs"].Revision != "x" {
		t.Fatalf("first project: %+v", got.Projects[0])
	}
	if e := got.Projects[1].Error; e == nil || e.Code != "io" || len(got.Projects[1].Parts) != 0 {
		t.Fatalf("second project: %+v", got.Projects[1])
	}
}

func TestSnapshotUsageErrorKeepsItsCode(t *testing.T) {
	c, _ := client(t, clitest.Route{Tool: "slicer", Args: []string{"snapshot", "--json", "--lean", "--parts", "bogus", "--root", root},
		Stdout: `{"error":{"code":"usage","message":"unknown snapshot part(s) bogus","command":"snapshot"}}`, Exit: 2})
	_, err := c.Snapshot(context.Background(), []string{root}, []string{"bogus"})
	var te *clirun.ToolError
	if !errors.As(err, &te) || te.Code != "usage" {
		t.Fatalf("error: %v", err)
	}
}

func TestSnapshotOfAnOtherSchemaOrProjectCountIsAnError(t *testing.T) {
	for name, reply := range map[string]string{
		"schema 1":      `{"snapshot":1,"projects":[{"root":"/projects/ork","parts":{},"error":null}]}`,
		"missing":       `{"projects":[{"root":"/projects/ork","parts":{},"error":null}]}`,
		"fewer results": `{"snapshot":2,"projects":[]}`,
	} {
		t.Run(name, func(t *testing.T) {
			c, _ := client(t, clitest.Route{Tool: "slicer", Args: []string{"snapshot", "--json", "--lean", "--parts", "items", "--root", root}, Stdout: reply})
			if got, err := c.Snapshot(context.Background(), []string{root}, []string{"items"}); err == nil {
				t.Fatalf("decoded without an error: %+v", got)
			}
		})
	}
}

func TestListReadsFlags(t *testing.T) {
	c, _ := client(t, clitest.Route{Tool: "slicer", Args: []string{"list", "--json", "--lean", "--root", root},
		Stdout: `[{"id":"X1","title":"t","status":"open","has_slice":false,"fields":{"flags":["needs-owner","other"]}},` +
			`{"id":"X2","title":"u","status":"open","has_slice":false,"fields":{"size":"S"}}]`})
	items, err := c.List(context.Background(), root)
	if err != nil || len(items) != 2 {
		t.Fatalf("List: %+v, %v", items, err)
	}
	if !reflect.DeepEqual(items[0].Fields.Flags, []string{"needs-owner", "other"}) || len(items[1].Fields.Flags) != 0 {
		t.Fatalf("flags: %+v, %+v", items[0].Fields.Flags, items[1].Fields.Flags)
	}
}

func TestListAllPassesAllFlag(t *testing.T) {
	c, fake := client(t, clitest.Route{Tool: "slicer", Args: []string{"list", "--all", "--json", "--lean", "--root", root},
		Stdout: `[{"id":"X1","title":"open one","status":"open","has_slice":false},` +
			`{"id":"X2","title":"finished","status":"done","has_slice":true}]`})
	items, err := c.ListAll(context.Background(), root)
	if err != nil || len(items) != 2 {
		t.Fatalf("ListAll: %+v, %v", items, err)
	}
	if items[1].ID != "X2" || items[1].Status != "done" {
		t.Fatalf("done item: %+v", items[1])
	}
	if calls := fake.CallsTo("slicer"); len(calls) != 1 {
		t.Fatalf("calls: %+v", calls)
	}
}

func TestUnknownFieldsAreIgnored(t *testing.T) {
	c, _ := client(t,
		clitest.Route{Tool: "slicer", Args: []string{"list", "--json", "--lean", "--root", root},
			Stdout: `[{"id":"X1","title":"t","status":"open","has_slice":false,"zzz":{"a":1},"fields":{"size":"S","brand_new":"q"},"claim":{"owner":"o","at":"a","extra":1}}]`},
		clitest.Route{Tool: "slicer", Args: []string{"goals", "--json", "--root", root},
			Stdout: `{"goals":"g","non_goals":"","later":[1],"records":{"goal":[{"id":"C1","new":true}],"other":[]}}`},
		clitest.Route{Tool: "slicer", Args: []string{"relay-run", "list", "--json", "--lean", "--root", root},
			Stdout: `{"runs":[{"id":"r1","novel":1,"steps":[{"id":"1","role":"x","novel":2}]}],"page":2}`},
		clitest.Route{Tool: "slicer", Args: []string{"show", "X1", "--json", "--lean", "--root", root},
			Stdout: `{"id":"X1","title":"t","status":"open","has_slice":true,"zzz":[1],"fields":{"size":"S","brand_new":"q"},"slice":{"id":"X1","size":"S","novel":{"a":1},"sections":[{"heading":"Why","body":"b","extra":true}]},"also":"new"}`},
	)
	items, err := c.List(context.Background(), root)
	if err != nil || len(items) != 1 || items[0].ID != "X1" || items[0].Fields.Size != "S" {
		t.Fatalf("List: %+v, %v", items, err)
	}
	d, err := c.Show(context.Background(), root, "X1")
	if err != nil || d.ID != "X1" || d.Fields.Size != "S" || d.Slice == nil || d.Slice.Size != "S" ||
		len(d.Slice.Sections) != 1 || d.Slice.Sections[0].Heading != "Why" {
		t.Fatalf("Show: %+v, %v", d, err)
	}
	g, err := c.Goals(context.Background(), root)
	if err != nil || g.Goals != "g" || len(g.Records.Goal) != 1 {
		t.Fatalf("Goals: %+v, %v", g, err)
	}
	runs, err := c.RelayRuns(context.Background(), root, false)
	if err != nil || len(runs) != 1 || runs[0].Steps[0].Role != "x" {
		t.Fatalf("RelayRuns: %+v, %v", runs, err)
	}
}

func TestToolErrorKeepsItsCode(t *testing.T) {
	c, _ := client(t, clitest.Route{Tool: "slicer", Args: []string{"show", "NOPE", "--json", "--lean", "--root", root},
		File: recorded("error-no-such-item.json"), Exit: 2})
	_, err := c.Show(context.Background(), root, "NOPE")
	var te *clirun.ToolError
	if !errors.As(err, &te) || te.Code != "no_such_item" || te.Command != "show" {
		t.Fatalf("error: %v", err)
	}
}

func TestMalformedOutputIsAnError(t *testing.T) {
	c, _ := client(t, clitest.Route{Tool: "slicer", Args: []string{"list", "--json", "--lean", "--root", root}, Stdout: "{"})
	_, err := c.List(context.Background(), root)
	if err == nil || !strings.Contains(err.Error(), "decode") {
		t.Fatalf("error: %v", err)
	}
}

func TestDeps(t *testing.T) {
	c, fake := client(t, route("deps.json", "deps", "--json", "--lean", "--root", root))
	got, err := c.Deps(context.Background(), root)
	if err != nil {
		t.Fatal(err)
	}
	var want []Item
	raw, err := os.ReadFile(recorded("deps.json"))
	if err != nil {
		t.Fatal(err)
	}
	if err = json.Unmarshal(raw, &want); err != nil {
		t.Fatal(err)
	}
	if len(got) != 26 || got[0].ID != "S55" || got[25].ID != "S39" || !reflect.DeepEqual(got, want) {
		t.Fatalf("deps: %+v, want %+v", got, want)
	}
	if calls := fake.CallsTo("slicer"); len(calls) != 1 {
		t.Fatalf("calls: %+v", calls)
	}
}

func TestPlanParallel(t *testing.T) {
	c, fake := client(t, route("plan-parallel.json", "plan-parallel", "--json", "--lean", "--root", root))
	plan, err := c.PlanParallel(context.Background(), root)
	if err != nil {
		t.Fatal(err)
	}
	if plan.Width != 4 || len(plan.Waves) != 14 || plan.Waves[0].Wave != 1 || plan.Waves[0].Items[0].ID != "S55" || plan.Waves[1].Items[0].Reason != "shares: S55 docs/dashboard.md" || len(plan.InFlight) != 0 || plan.Unplaced[0].Reason != "no_files" || plan.Blocked[0].WaitingOn[0] != "S48" || plan.Held[0].Flags[0] != "needs-owner" || plan.Unspecified[0].Missing[0] != "Implement" {
		t.Fatalf("plan: %+v", plan)
	}
	if calls := fake.CallsTo("slicer"); len(calls) != 1 {
		t.Fatalf("calls: %+v", calls)
	}
}

func TestPlanParallelToolError(t *testing.T) {
	r := route("plan-parallel-error.json", "plan-parallel", "--json", "--lean", "--root", root)
	r.Exit = 2
	c, _ := client(t, r)
	_, err := c.PlanParallel(context.Background(), root)
	var te *clirun.ToolError
	if !errors.As(err, &te) || te.Code != "usage" || te.Command != "plan-parallel" || !strings.Contains(te.Message, "files_section") {
		t.Fatalf("error: %v", err)
	}
}

// Exit 2 with a plan on stdout is slicer's empty plan (S1941). Exit 2 without
// a plan, and any other exit with a plan, stay errors.
func TestPlanParallelEmptyPlanExitsTwo(t *testing.T) {
	const plan = `{"width":4,"waves":[],"unplaced":[{"id":"S1","reason":"no_files"}],"unspecified":[{"id":"S2","missing":["Implement"]}]}`
	for _, tc := range []struct {
		name, stdout, stderr string
		exit                 int
		empty                bool
	}{
		{"exit 2 with a plan is an empty plan", plan, "", 2, true},
		{"exit 2 without a plan is an error", "", "boom", 2, false},
		{"exit 1 with a plan is an error", plan, "", 1, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c, _ := client(t, clitest.Route{Tool: "slicer", Args: []string{"plan-parallel", "--json", "--lean", "--root", root}, Stdout: tc.stdout, Stderr: tc.stderr, Exit: tc.exit})
			got, err := c.PlanParallel(context.Background(), root)
			if !tc.empty {
				var exit *clirun.ExitError
				if !errors.As(err, &exit) || exit.Tool != nil || exit.Result.ExitCode != tc.exit {
					t.Fatalf("error = %v", err)
				}
				return
			}
			if err != nil || len(got.Waves) != 0 || got.Unplaced[0].ID != "S1" || got.Unspecified[0].ID != "S2" {
				t.Fatalf("plan = %+v, %v", got, err)
			}
		})
	}
}

func TestDepsOverlapParsesFixture(t *testing.T) {
	c, fake := client(t, route("deps-overlap.json", "deps", "--overlap", "S60", "S52", "--json", "--lean", "--root", root))
	got, err := c.DepsOverlap(context.Background(), root, "S60", "S52")
	if err != nil {
		t.Fatal(err)
	}
	want := []OverlapPair{{A: "S60", B: "S52", Shared: []string{"internal/cli/run.go", "docs/dashboard.md"}}}
	if !reflect.DeepEqual(got.Overlap, want) {
		t.Fatalf("overlap: %+v, want %+v", got.Overlap, want)
	}
	if calls := fake.CallsTo("slicer"); len(calls) != 1 {
		t.Fatalf("calls: %+v", calls)
	}
}

// With --lean, slicer leaves "shared" out of a pair that shares nothing. The
// JSON below is what `slicer deps --overlap S80 S79 --json --lean` printed.
func TestDepsOverlapPairWithoutSharedPaths(t *testing.T) {
	r := clitest.Route{Tool: "slicer", Args: []string{"deps", "--overlap", "S80", "S79", "--json", "--lean", "--root", root}, Stdout: `{"overlap":[{"a":"S80","b":"S79"}]}`}
	c, _ := client(t, r)
	got, err := c.DepsOverlap(context.Background(), root, "S80", "S79")
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Overlap) != 1 || got.Overlap[0].A != "S80" || got.Overlap[0].B != "S79" || got.Overlap[0].Shared != nil {
		t.Fatalf("overlap: %+v", got.Overlap)
	}
}

func TestItemDepsReadsBlockedBy(t *testing.T) {
	for _, body := range []string{`{"id":"S2","waits_on":["S1"],"blocked_by":["S1"],"dependents":["S3"]}`, `{"id":"S2"}`} {
		t.Run(body, func(t *testing.T) {
			c, fake := client(t, clitest.Route{Tool: "slicer", Args: []string{"deps", "S2", "--json", "--lean", "--root", root}, Stdout: body})
			got, err := c.ItemDeps(context.Background(), root, "S2")
			if err != nil {
				t.Fatal(err)
			}
			if got.ID != "S2" {
				t.Fatalf("deps: %+v", got)
			}
			if strings.Contains(body, "blocked_by") {
				if !reflect.DeepEqual(got.BlockedBy, []string{"S1"}) || !reflect.DeepEqual(got.WaitsOn, []string{"S1"}) || !reflect.DeepEqual(got.Dependents, []string{"S3"}) {
					t.Fatalf("deps: %+v", got)
				}
			} else if len(got.BlockedBy)+len(got.WaitsOn)+len(got.Dependents) != 0 {
				t.Fatalf("lean deps: %+v", got)
			}
			if len(fake.CallsTo("slicer")) != 1 {
				t.Fatal("expected one deps call")
			}
		})
	}
}

func TestShowReadsFilesPaths(t *testing.T) {
	for _, file := range []string{"show-paths.json", "show-S02.json"} {
		t.Run(file, func(t *testing.T) {
			c, _ := client(t, route(file, "show", "S02", "--json", "--lean", "--root", root))
			got, err := c.Show(context.Background(), root, "S02")
			if err != nil {
				t.Fatal(err)
			}
			var want []string
			if file == "show-paths.json" {
				want = []string{"internal/engine", "docs/design.md", "internal/slicercli/"}
			}
			if !reflect.DeepEqual(got.Paths, want) {
				t.Fatalf("paths %v, want %v", got.Paths, want)
			}
		})
	}
}
