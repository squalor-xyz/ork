// SPDX-License-Identifier: GPL-3.0-or-later

package cli

import (
	"context"
	"encoding/json"
	"os"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/squalor-xyz/ork/internal/clitest"
	"github.com/squalor-xyz/ork/internal/daemon"
	"github.com/squalor-xyz/ork/internal/engine"
	"github.com/squalor-xyz/ork/internal/registry"
)

func frictionEvent(kind, run, item, at string, seconds int) engine.FrictionEvent {
	t, err := time.Parse(time.RFC3339, at)
	if err != nil {
		panic(err)
	}
	return engine.FrictionEvent{Kind: kind, Run: run, Item: item, At: t, Seconds: seconds}
}

func frictionResult(project, since string, events ...engine.FrictionEvent) daemon.FrictionResult {
	if events == nil {
		events = []engine.FrictionEvent{}
	}
	return daemon.FrictionResult{Project: project, Since: since, Events: events, FrictionReport: engine.FoldFriction(events)}
}

// frictionApp is an app whose daemon answers the friction read with res and
// records the params it was called with. The registry holds project p at
// /projects/stats.
func frictionApp(t *testing.T, res daemon.FrictionResult, got *daemon.FrictionParams) *App {
	t.Helper()
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	path, err := registry.DefaultPath()
	if err != nil {
		t.Fatal(err)
	}
	if err := registry.Save(path, &registry.File{Version: registry.Version, Projects: []registry.Project{{Name: "p", Path: "/projects/stats"}}}); err != nil {
		t.Fatal(err)
	}
	return &App{
		Getwd: func() (string, error) { return "/projects/stats", nil },
		Call: func(_ context.Context, method string, params, result any) error {
			if method != daemon.MethodStatsFriction {
				t.Fatalf("method %s", method)
			}
			*got = params.(daemon.FrictionParams)
			b, _ := json.Marshal(res)
			return json.Unmarshal(b, result)
		},
	}
}

func frictionFixture() daemon.FrictionResult {
	res := frictionResult("p", "",
		frictionEvent(engine.FrictionMergeConflict, "r1", "S1", "2026-11-29T10:00:00Z", 600),
		frictionEvent(engine.FrictionMergeConflict, "r2", "S2", "2026-11-29T11:00:00Z", 300),
		frictionEvent(engine.FrictionFlakyRetry, "r2", "S2", "2026-11-30T09:00:00Z", 30),
		frictionEvent(engine.FrictionRebuildWait, "r3", "S3", "2026-11-30T10:00:00Z", 0),
	)
	res.Drafts[0].State = "open"
	res.Drafts[0].Where = "Needs you in ork status, adj inbox --root /projects/stats, key " + engine.ToolFeedbackAskKey(res.Drafts[0].Key)
	return res
}

func TestStatsFrictionPrintsCountsMinutesAndDrafts(t *testing.T) {
	res := frictionFixture()
	if len(res.Drafts) != 1 {
		t.Fatalf("fixture drafts %+v", res.Drafts)
	}
	d := res.Drafts[0]
	var got daemon.FrictionParams
	app := frictionApp(t, res, &got)
	code, out, stderr := run(t, app, "stats", "p", "--friction")
	want := "friction: 4 events in 3 runs, 15.5 minutes\n" +
		"kind            events  minutes\n" +
		"merge-conflict       2     15.0\n" +
		"rebuild-wait         1      0.0\n" +
		"flaky-retry          1      0.5\n" +
		"\n" +
		"per day\n" +
		"day         kind            events  minutes\n" +
		"2026-11-29  merge-conflict       2     15.0\n" +
		"2026-11-30  rebuild-wait         1      0.0\n" +
		"2026-11-30  flaky-retry          1      0.5\n" +
		"\n" +
		"per run\n" +
		"run  item  kind            events  minutes\n" +
		"r1   S1    merge-conflict       1     10.0\n" +
		"r2   S2    merge-conflict       1      5.0\n" +
		"r2   S2    flaky-retry          1      0.5\n" +
		"r3   S3    rebuild-wait         1      0.0\n" +
		"\n" +
		"drafts\n" +
		"tool feedback: 1. ork | tool: ork | kind: friction | proposal: " + d.Proposal + " | evidence: " + d.Evidence + "\n" +
		"key: " + d.Key + "\n" +
		"state: open\n" +
		"where: " + d.Where + "\n"
	if code != 0 || out != want || stderr != "" {
		t.Fatalf("exit %d stderr %q\nstdout:\n%s\nwant:\n%s", code, stderr, out, want)
	}
	if got.Project != "p" || got.Since != "" {
		t.Errorf("params %+v", got)
	}
	if !strings.Contains(out, "r1, r2") {
		t.Errorf("the draft does not name its run ids: %s", out)
	}
	if strings.Contains(out, "drafts (file or drop)") {
		t.Errorf("the old draft heading is still there:\n%s", out)
	}
}

func TestStatsFrictionPrintsAFiledDraftWithoutAWhereLine(t *testing.T) {
	res := frictionFixture()
	res.Drafts[0].State = "filed"
	res.Drafts[0].Where = ""
	var got daemon.FrictionParams
	app := frictionApp(t, res, &got)
	code, out, stderr := run(t, app, "stats", "p", "--friction")
	if code != 0 || stderr != "" {
		t.Fatalf("exit %d stderr %q\n%s", code, stderr, out)
	}
	if !strings.Contains(out, "\ndrafts\n") || strings.Contains(out, "drafts (file or drop)") {
		t.Errorf("heading:\n%s", out)
	}
	if !strings.Contains(out, "state: filed\n") {
		t.Errorf("state line missing:\n%s", out)
	}
	if strings.Contains(out, "where:") {
		t.Errorf("a filed draft printed a where line:\n%s", out)
	}
}

func TestStatsFrictionDefaultsToTheCurrentProject(t *testing.T) {
	var got daemon.FrictionParams
	app := frictionApp(t, frictionFixture(), &got)
	if code, _, stderr := run(t, app, "stats", "--friction"); code != 0 || got.Project != "p" {
		t.Fatalf("exit %d %s, params %+v", code, stderr, got)
	}
	app.Getwd = func() (string, error) { return "/somewhere/else", nil }
	got = daemon.FrictionParams{}
	if code, out, _ := run(t, app, "stats", "--friction", "--json"); code != 1 || !strings.Contains(out, "not_found") || got.Project != "" {
		t.Fatalf("an unregistered directory: exit %d %s, params %+v", code, out, got)
	}
}

func TestStatsFrictionJSON(t *testing.T) {
	res := frictionFixture()
	var got daemon.FrictionParams
	app := frictionApp(t, res, &got)
	code, out, stderr := run(t, app, "stats", "p", "--friction", "--json")
	if code != 0 || stderr != "" {
		t.Fatalf("exit %d %s", code, stderr)
	}
	var back, want daemon.FrictionResult
	mustJSON(t, out, &back)
	b, _ := json.Marshal(res)
	mustJSON(t, string(b), &want)
	if !reflect.DeepEqual(back, want) {
		t.Fatalf("json %s\nwant %+v", out, want)
	}
	if len(back.Totals) != 3 || back.Totals[0].Minutes != 15 || len(back.Days) != 3 || len(back.Runs) != 4 || len(back.Drafts) != 1 || len(back.Drafts[0].Runs) != 2 || back.Drafts[0].Key == "" || len(back.Events) != 4 {
		t.Errorf("the numbers the text shows are not all in the JSON: %s", out)
	}
	if back.Drafts[0].State != res.Drafts[0].State || back.Drafts[0].Where != res.Drafts[0].Where {
		t.Errorf("draft state %q where %q, want %q %q", back.Drafts[0].State, back.Drafts[0].Where, res.Drafts[0].State, res.Drafts[0].Where)
	}
	if strings.Contains(out, "relay runs") {
		t.Errorf("slicer's statistics came with it: %s", out)
	}
}

func TestStatsFrictionSince(t *testing.T) {
	res := frictionResult("p", "2026-11-30",
		frictionEvent(engine.FrictionFlakyRetry, "r2", "S2", "2026-11-30T09:00:00Z", 30),
	)
	var got daemon.FrictionParams
	app := frictionApp(t, res, &got)
	code, out, stderr := run(t, app, "stats", "--since", "2026-11-30", "p", "--friction")
	if code != 0 || stderr != "" || got.Since != "2026-11-30" || got.Project != "p" {
		t.Fatalf("exit %d %s, params %+v", code, stderr, got)
	}
	if !strings.HasPrefix(out, "friction: 1 event in 1 run, 0.5 minutes\n") || strings.Contains(out, "2026-11-29") || strings.Contains(out, "merge-conflict") {
		t.Errorf("output %q", out)
	}
}

func TestStatsFrictionEmpty(t *testing.T) {
	var got daemon.FrictionParams
	app := frictionApp(t, frictionResult("p", ""), &got)
	code, out, stderr := run(t, app, "stats", "p", "--friction")
	if code != 0 || out != "no friction recorded\n" || stderr != "" {
		t.Fatalf("exit %d out %q err %q", code, out, stderr)
	}
}

func TestStatsFrictionUsage(t *testing.T) {
	for _, args := range [][]string{{"stats", "--help"}, {"help", "stats"}} {
		code, out, stderr := run(t, &App{}, args...)
		if code != 0 || !strings.Contains(out, "ork stats [PROJECT] [--since DATE] [--friction]") || !strings.Contains(out, "--friction") || stderr != "" {
			t.Fatalf("%v: exit %d %q %q", args, code, out, stderr)
		}
	}
	src, err := os.ReadFile("cli.go")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(src), "ork stats [PROJECT] [--since DATE] [--friction]") {
		t.Error("the usage block in cli.go does not name --friction")
	}
}

func statsApp(t *testing.T, file, since string) *App {
	t.Helper()
	args := []string{"relay-run", "stats", "--json"}
	if since != "" {
		args = append(args, "--since", since)
	}
	args = append(args, "--root", "/projects/stats")
	app := statsWorld(t, clitest.Route{Tool: "slicer", Args: args, File: recordedSlicer(file)})
	app.Getwd = func() (string, error) { return "/projects/stats", nil }
	return app
}

func statsWorld(t *testing.T, route clitest.Route) *App {
	t.Helper()
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	path, err := registry.DefaultPath()
	if err != nil {
		t.Fatal(err)
	}
	if err := registry.Save(path, &registry.File{Version: registry.Version, Projects: []registry.Project{{Name: "p", Path: "/projects/stats"}}}); err != nil {
		t.Fatal(err)
	}
	fake := clitest.Install(t, route)
	return &App{Tools: Tools{Slicer: fake.Bin("slicer")}}
}

func TestStatsPrintsTheLinesSlicerPrints(t *testing.T) {
	app := statsApp(t, "relay-run-stats.json", "")
	code, out, stderr := run(t, app, "stats", "p")
	want := "relay runs: 174 (160 pass, 0 fail, 10 stopped, 4 unended); 61 measured\n" +
		"wall time: median 37m32s, longest 11h30m\n" +
		"fix rounds: 61 (53 runs with any, 5 with two or more)\n" +
		"gates: 62 rounds, 5 FAIL; 59 had a recorded verdict, 3 counted by proxy\n" +
		"owner wait: 48 runs with a recorded wait, 42h01m in all, median 3m32s, longest 11h05m\n" +
		"role          steps   total  median\n" +
		"implementer     220  18h10m   2m37s\n" +
		"reviewer         60  10h37m   9m53s\n" +
		"gate             62   1h50m   1m20s\n" +
		"orchestrator     60  41h40m  30m08s\n" +
		"ui               45   1h24m   1m04s\n"
	if code != 0 || out != want || stderr != "" {
		t.Fatalf("exit %d stdout %q stderr %q; want %q", code, out, stderr, want)
	}
}

func TestStatsJSONIsSlicersOutputWithoutPerRun(t *testing.T) {
	for _, file := range []string{"relay-run-stats.json", "relay-run-stats-empty.json"} {
		t.Run(file, func(t *testing.T) {
			app := statsApp(t, file, "")
			code, out, stderr := run(t, app, "stats", "--json")
			raw, err := os.ReadFile(recordedSlicer(file))
			if err != nil {
				t.Fatal(err)
			}
			var want, got map[string]any
			mustJSON(t, string(raw), &want)
			delete(want, "per_run")
			mustJSON(t, out, &got)
			if code != 0 || !reflect.DeepEqual(got, want) || stderr != "" {
				t.Fatalf("exit %d stdout %s stderr %s; want %s", code, out, stderr, raw)
			}
		})
	}
}

func TestStatsSinceFlagIsPassedThrough(t *testing.T) {
	app := statsApp(t, "relay-run-stats-empty.json", "2099-01-01")
	code, out, stderr := run(t, app, "stats", "--since", "2099-01-01", "p", "--json")
	var got map[string]any
	mustJSON(t, out, &got)
	if code != 0 || got["since"] != "2099-01-01T00:00:00Z" || stderr != "" {
		t.Fatalf("exit %d: %s %s", code, out, stderr)
	}
}

func TestStatsUnknownProjectIsNotFound(t *testing.T) {
	app := statsApp(t, "relay-run-stats.json", "")
	code, out, _ := run(t, app, "stats", "missing", "--json")
	var got struct {
		Error struct{ Code, Message string }
	}
	mustJSON(t, out, &got)
	if code != 1 || got.Error.Code != "not_found" || !strings.Contains(got.Error.Message, `no project named "missing"`) {
		t.Fatalf("exit %d: %s", code, out)
	}
}

func TestStatsOlderSlicerPrintsSlicersError(t *testing.T) {
	for _, mode := range []string{"text", "json"} {
		t.Run(mode, func(t *testing.T) {
			app := statsWorld(t, clitest.Route{Tool: "slicer", Args: []string{"relay-run", "stats", "--json", "--root", "/projects/stats"}, Stdout: `{"error":{"code":"usage","message":"unknown command stats"}}`, Exit: 2})
			args := []string{"stats", "p"}
			if mode == "json" {
				args = append(args, "--json")
			}
			code, out, stderr := run(t, app, args...)
			wantOut, wantErr := "", "ork: unknown command stats\n"
			if mode == "json" {
				var got any
				mustJSON(t, out, &got)
				wantOut = "{\n  \"error\": {\n    \"code\": \"usage\",\n    \"message\": \"unknown command stats\"\n  }\n}\n"
				wantErr = ""
			}
			if code != 1 || out != wantOut || stderr != wantErr {
				t.Fatalf("exit %d: %q %q", code, out, stderr)
			}
		})
	}
}

func TestStatsUsage(t *testing.T) {
	for _, args := range [][]string{{"stats", "a", "b"}, {"stats", "--since"}, {"stats", "--unknown"}} {
		code, _, stderr := run(t, &App{}, args...)
		if code != 2 || !strings.Contains(stderr, "stats") {
			t.Fatalf("%v: exit %d %s", args, code, stderr)
		}
	}
	for _, args := range [][]string{{"stats", "--help"}, {"help", "stats"}} {
		code, out, stderr := run(t, &App{}, args...)
		if code != 0 || !strings.Contains(out, "ork stats [PROJECT] [--since DATE]") || stderr != "" {
			t.Fatalf("%v: exit %d %q %q", args, code, out, stderr)
		}
	}
}

func TestStatsEmptyLedgerText(t *testing.T) {
	app := statsApp(t, "relay-run-stats-empty.json", "2099-01-01")
	code, out, stderr := run(t, app, "stats", "--since", "2099-01-01")
	if code != 0 || !strings.Contains(out, "wall time: median -, longest -") || !strings.Contains(out, "owner wait: 0 runs with a recorded wait, 0s in all, median -, longest -") {
		t.Fatalf("exit %d: %q %q", code, out, stderr)
	}
}
