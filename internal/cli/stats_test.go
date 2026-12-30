// SPDX-License-Identifier: GPL-3.0-or-later

package cli

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/squalor-xyz/ork/internal/clitest"
	"github.com/squalor-xyz/ork/internal/daemon"
	"github.com/squalor-xyz/ork/internal/engine"
	"github.com/squalor-xyz/ork/internal/registry"
)

func TestPruneCommand(t *testing.T) {
	app := &App{Call: func(_ context.Context, method string, params, result any) error {
		if method != "run.prune" {
			t.Fatalf("method = %s", method)
		}
		b, _ := json.Marshal(params)
		if !strings.Contains(string(b), `"dry_run":true`) {
			t.Errorf("params = %s", b)
		}
		return json.Unmarshal([]byte(`[{"id":"old","bytes":5}]`), result)
	}}
	code, out, stderr := run(t, app, "prune", "--older-than", "14d", "--dry-run")
	if code != 0 || out != "old 5\ntotal 5\n" || stderr != "" {
		t.Fatalf("exit %d out %q stderr %q", code, out, stderr)
	}
}

// TestPruneCommandRejectsInvalidAge guards against accepting invalid input.
// ork:passes-on-base
func TestPruneCommandRejectsInvalidAge(t *testing.T) {
	for _, args := range [][]string{{"prune"}, {"prune", "--older-than", "0d"}, {"prune", "--older-than", "-1h"}, {"prune", "--older-than", "1.5d"}} {
		code, _, _ := run(t, &App{}, args...)
		if code != ExitUsage {
			t.Errorf("%v: exit %d, want usage", args, code)
		}
	}
}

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

// TestStatsRemovedFlagsNameDashboard: ork stats --report and --serve were
// removed (S1103, adj 927); for one release their flags still parse and only
// name the ork dashboard replacement (adj 930).
func TestStatsRemovedFlagsNameDashboard(t *testing.T) {
	report := "stats: --report was removed; run ork dashboard --project NAME --html [--out DIR] [--release KEY] (it writes relay-report.json and the page)"
	serve := "stats: --serve was removed; run ork dashboard --project NAME [--addr HOST:PORT] (ork dashboard serves all projects)"
	for _, tc := range []struct {
		args []string
		want string
	}{
		{[]string{"stats", "p", "--report"}, report},
		{[]string{"stats", "p", "--report", "--html", "--out", "D"}, report},
		{[]string{"stats", "--release", "v1", "--report"}, report},
		{[]string{"stats", "p", "--serve"}, serve},
		{[]string{"stats", "p", "--serve", "--addr", "127.0.0.1:0"}, serve},
		// Each removed flag alone is refused too.
		{[]string{"stats", "p", "--html"}, report},
		{[]string{"stats", "p", "--out", "D"}, report},
		{[]string{"stats", "p", "--release", "v1"}, report},
		{[]string{"stats", "p", "--addr", "127.0.0.1:0"}, serve},
	} {
		t.Run(strings.Join(tc.args[1:], " "), func(t *testing.T) {
			state := t.TempDir()
			t.Setenv("XDG_STATE_HOME", state)
			app := statsWorld(t, clitest.Route{})
			fake := clitest.Install(t)
			app.Tools.Slicer = fake.Bin("slicer")
			app.Getwd = func() (string, error) { return "/projects/stats", nil }
			app.Socket = filepath.Join(t.TempDir(), "none.sock")
			out := t.TempDir()
			args := slices.Clone(tc.args)
			if i := slices.Index(args, "D"); i >= 0 {
				args[i] = out
			}
			// A short context bounds a server that would wrongly start.
			ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
			defer cancel()
			var stdout, stderr lockedBuffer
			code := app.Run(ctx, args, &stdout, &stderr)
			if code != ExitUsage || stdout.String() != "" {
				t.Errorf("exit %d, stdout %q; want %d and no output", code, stdout.String(), ExitUsage)
			}
			if want := "ork: " + tc.want + "\nRun `ork help` for usage.\n"; stderr.String() != want {
				t.Errorf("stderr %q, want %q", stderr.String(), want)
			}
			for _, phrase := range []string{"was removed", "ork dashboard --project NAME"} {
				if !strings.Contains(stderr.String(), phrase) {
					t.Errorf("stderr %q does not name %q", stderr.String(), phrase)
				}
			}
			if tc.want == serve && !strings.Contains(stderr.String(), "ork dashboard serves all projects") {
				t.Errorf("stderr %q does not say ork dashboard serves all projects", stderr.String())
			}
			for _, dir := range []string{state, out} {
				filepath.WalkDir(dir, func(path string, d os.DirEntry, err error) error {
					if err == nil && !d.IsDir() {
						t.Errorf("wrote %s", path)
					}
					return nil
				})
			}
			if calls := fake.Calls(); len(calls) != 0 {
				t.Errorf("ran %v", calls)
			}
		})
	}
}

func TestStatsEmptyLedgerText(t *testing.T) {
	app := statsApp(t, "relay-run-stats-empty.json", "2099-01-01")
	code, out, stderr := run(t, app, "stats", "--since", "2099-01-01")
	if code != 0 || !strings.Contains(out, "wall time: median -, longest -") || !strings.Contains(out, "owner wait: 0 runs with a recorded wait, 0s in all, median -, longest -") {
		t.Fatalf("exit %d: %q %q", code, out, stderr)
	}
}

func usd(v float64) *float64 { return &v }

func scoreApp(t *testing.T, res daemon.ScoreResult, got *daemon.ScoreParams) *App {
	t.Helper()
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	path, err := registry.DefaultPath()
	if err != nil {
		t.Fatal(err)
	}
	if err := registry.Save(path, &registry.File{Version: registry.Version, Projects: []registry.Project{{Name: "p", Path: "/projects/stats"}}}); err != nil {
		t.Fatal(err)
	}
	return &App{Getwd: func() (string, error) { return "/projects/stats", nil }, Call: func(_ context.Context, method string, params, result any) error {
		if method != daemon.MethodStatsScore {
			t.Fatalf("method %s", method)
		}
		*got = params.(daemon.ScoreParams)
		b, _ := json.Marshal(res)
		return json.Unmarshal(b, result)
	}}
}

func scoreFixture() daemon.ScoreResult {
	return daemon.ScoreResult{Project: "p", Attempts: []daemon.ScoreAttempt{{Run: "r1", Score: 100}, {Run: "r2", Score: 54}, {Run: "r3", Score: 45}}, Groups: []daemon.ScoreGroup{
		{Vendor: "claude", Model: "sonnet", Size: "all", Attempts: 2, Landed: 1, FirstPass: 1, Minutes: 7.5, CostUSD: usd(.75), Score: 73},
		{Vendor: "claude-local", Model: "qwen3.8-27b", Size: "S", Attempts: 1, Landed: 1, FixRounds: 1, FixFindings: 2, ErrorExits: 1, ShapeRetries: 1, Minutes: 30, Score: 54},
	}}
}

func TestStatsScoreText(t *testing.T) {
	var got daemon.ScoreParams
	code, out, stderr := run(t, scoreApp(t, scoreFixture(), &got), "stats", "p", "--score")
	want := "implementer score: 3 attempts\nweights: landed 30, first pass 25, fix rounds 15, fix findings 10,\nlanding fixes 5, error or lost exits 5, shape retries 5, time and cost 5\n\n" + usageAligned([][]string{
		{"vendor", "model", "size", "tries", "landed", "first", "rounds", "finds", "score"},
		{"claude", "sonnet", "all", "2", "1", "1", "0.0", "0.0", "73"},
		{"claude-local", "qwen3.8-27b", "S", "1", "1", "0", "1.0", "2.0", "54"},
	}, 3, 4, 5, 6, 7, 8) + "\n" + usageAligned([][]string{
		{"vendor", "model", "size", "landfix", "errors", "shape", "minutes", "cost"},
		{"claude", "sonnet", "all", "0", "0", "0", "7.5", "$0.75"},
		{"claude-local", "qwen3.8-27b", "S", "0", "1", "1", "30.0", "-"},
	}, 3, 4, 5, 6, 7)
	if code != 0 || stderr != "" || out != want {
		t.Fatalf("score text exit %d stderr %q\ngot:\n%swant:\n%s", code, stderr, out, want)
	}
	if got.Project != "p" {
		t.Fatalf("params %+v", got)
	}
	assertUsageWidth(t, out)
}

func TestStatsScoreJSON(t *testing.T) {
	var params daemon.ScoreParams
	res := scoreFixture()
	code, out, stderr := run(t, scoreApp(t, res, &params), "stats", "p", "--score", "--json")
	var got daemon.ScoreResult
	if err := json.Unmarshal([]byte(out), &got); err != nil {
		t.Fatal(err)
	}
	if code != 0 || stderr != "" || !reflect.DeepEqual(got, res) {
		t.Fatalf("JSON: exit %d stderr %q result %+v", code, stderr, got)
	}
}

func TestStatsScoreEmpty(t *testing.T) {
	var got daemon.ScoreParams
	code, out, stderr := run(t, scoreApp(t, daemon.ScoreResult{}, &got), "stats", "p", "--score")
	if code != 0 || stderr != "" || out != "no implementer attempts recorded\n" {
		t.Fatalf("empty: %d %q %q", code, out, stderr)
	}
}

func TestStatsScoreSeparateReads(t *testing.T) {
	for _, other := range []string{"--usage", "--friction"} {
		t.Run(other, func(t *testing.T) {
			code, out, stderr := run(t, &App{}, "stats", "--score", other)
			if code != 2 || out != "" || !strings.Contains(stderr, "separate reads") {
				t.Fatalf("separate reads: %d %q %q", code, out, stderr)
			}
		})
	}
}

func TestStatsScoreHelpNamesTheFlag(t *testing.T) {
	for _, args := range [][]string{{"stats", "--help"}, {"help", "stats"}} {
		t.Run(strings.Join(args, "/"), func(t *testing.T) {
			code, out, _ := run(t, &App{}, args...)
			if code != 0 || !strings.Contains(out, "[--score]") || !strings.Contains(out, "0-100 implementer score") {
				t.Fatalf("help %v: %d %q", args, code, out)
			}
		})
	}
}

func TestStatsScoreCurrentProjectAndSince(t *testing.T) {
	var got daemon.ScoreParams
	code, _, stderr := run(t, scoreApp(t, scoreFixture(), &got), "stats", "--score", "--since", "2026-11-21")
	if code != 0 || stderr != "" || got.Project != "p" || got.Since != "2026-11-21" {
		t.Fatalf("params: %d %q %+v", code, stderr, got)
	}
}

func TestStatsScoreUnregisteredHint(t *testing.T) {
	var got daemon.ScoreParams
	app := scoreApp(t, scoreFixture(), &got)
	app.Getwd = func() (string, error) { return "/unregistered", nil }
	code, out, stderr := run(t, app, "stats", "--score")
	if code != 1 || out != "" || !strings.Contains(stderr, "name one: ork stats PROJECT --score") {
		t.Fatalf("hint: %d %q %q", code, out, stderr)
	}
}

func TestStatsScoreLongNames(t *testing.T) {
	for _, column := range []string{"vendor", "model"} {
		t.Run(column, func(t *testing.T) {
			var got daemon.ScoreParams
			res := scoreFixture()
			if column == "vendor" {
				res.Groups[0].Vendor = strings.Repeat("v", 80)
			} else {
				res.Groups[0].Model = strings.Repeat("m", 80) + "-suffix"
			}
			code, out, stderr := run(t, scoreApp(t, res, &got), "stats", "p", "--score")
			if code != 0 || stderr != "" || !strings.Contains(out, "~") {
				t.Fatalf("long names: %d %q %q", code, out, stderr)
			}
			if column == "model" && !strings.Contains(out, "-suffix") {
				t.Fatalf("model suffix lost: %q", out)
			}
			assertUsageWidth(t, out)
		})
	}
}

func usageApp(t *testing.T, res daemon.UsageResult, got *daemon.UsageParams) *App {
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
			if method != daemon.MethodStatsUsage {
				t.Fatalf("method %s", method)
			}
			*got = params.(daemon.UsageParams)
			b, _ := json.Marshal(res)
			return json.Unmarshal(b, result)
		},
	}
}

func usageFixture() daemon.UsageResult {
	return daemon.UsageResult{
		Project: "p", Runs: 3, EmptyFixRounds: 1,
		Rows: []daemon.UsageRow{
			{Role: "implementer", Vendor: "claude", Model: "sonnet", Steps: 2, Tokens: 150, CostUSD: usd(1.25), Seconds: 90},
			{Role: "reviewer", Vendor: "codex", Model: "gpt-5", Steps: 1, Tokens: 80, Seconds: 90},
		},
		Exits:    []daemon.UsageExit{{Role: "implementer", Vendor: "codex", Class: "out_of_credits", Count: 2}},
		Rounds:   []daemon.UsageRounds{{Rounds: 1, Runs: 2}, {Rounds: 2, Runs: 1}},
		Findings: []daemon.UsageFinding{{Role: "reviewer", Fix: 2, Owner: 1, Later: 0}},
		LocalModels: []daemon.UsageLocalModel{
			{Role: "implementer", Vendor: "claude-local", Model: "local", Served: "served-x", Rounds: 1},
		},
	}
}

// usageNoChainsOrOutside ends the usage text of a reply with no sliver chain
// and no ledger row (S1587).
const usageNoChainsOrOutside = "\nsliver chains: none\n\noutside runs: none\n"

func usageWidths(rows [][]string) []int {
	widths := make([]int, len(rows[0]))
	for _, row := range rows {
		for i, col := range row {
			widths[i] = max(widths[i], len(col))
		}
	}
	return widths
}

func usageAligned(rows [][]string, right ...int) string {
	widths := usageWidths(rows)
	var b strings.Builder
	for _, row := range rows {
		for i, col := range row {
			if i > 0 {
				b.WriteString("  ")
			}
			if slicesContains(right, i) {
				fmt.Fprintf(&b, "%*s", widths[i], col)
			} else if i < len(row)-1 {
				fmt.Fprintf(&b, "%-*s", widths[i], col)
			} else {
				b.WriteString(col)
			}
		}
		b.WriteByte('\n')
	}
	return b.String()
}

func slicesContains(xs []int, v int) bool {
	for _, x := range xs {
		if x == v {
			return true
		}
	}
	return false
}

func assertUsageWidth(t *testing.T, out string) {
	t.Helper()
	for _, line := range strings.Split(strings.TrimSuffix(out, "\n"), "\n") {
		if len(line) > 80 {
			t.Errorf("line longer than 80 columns (%d): %q", len(line), line)
		}
	}
}

func TestStatsUsagePerRoleAndModel(t *testing.T) {
	res := daemon.UsageResult{
		Project: "p", Runs: 3,
		Rows: []daemon.UsageRow{
			{Role: "implementer", Vendor: "claude", Model: "sonnet", Steps: 2, Tokens: 150, CostUSD: usd(1.25), Seconds: 90},
			{Role: "implementer", Vendor: "grok", Model: "grok-2", Steps: 1, Tokens: 10, CostUSD: usd(2), Seconds: 10},
			{Role: "reviewer", Vendor: "claude", Model: "sonnet", Steps: 1, Tokens: 40, CostUSD: usd(0.5), Seconds: 120},
			{Role: "reviewer", Vendor: "codex", Model: "gpt-5", Steps: 1, Tokens: 80, Seconds: 90},
		},
		Exits: []daemon.UsageExit{}, Rounds: []daemon.UsageRounds{{Rounds: 1, Runs: 3}}, Findings: []daemon.UsageFinding{},
	}
	var got daemon.UsageParams
	app := usageApp(t, res, &got)
	code, out, stderr := run(t, app, "stats", "p", "--usage")
	table := usageAligned([][]string{
		{"role", "vendor", "model", "steps", "tokens", "cost", "time"},
		{"implementer", "claude", "sonnet", "2", "150", "$1.25", "1m30s"},
		{"implementer", "grok", "grok-2", "1", "10", "$2.00", "10s"},
		{"reviewer", "claude", "sonnet", "1", "40", "$0.50", "2m00s"},
		{"reviewer", "codex", "gpt-5", "1", "80", "-", "1m30s"},
	}, 3, 4, 5, 6)
	rounds := usageAligned([][]string{{"rounds", "runs"}, {"1", "3"}}, 0, 1)
	want := "usage: 3 runs\n" + table + "\nexits: none\n\nrounds per run\n" + rounds + "\nfix rounds with no fix finding: 0\n\nfindings: none\n" + usageNoChainsOrOutside
	if code != 0 || stderr != "" || out != want || got.Project != "p" || got.Since != "" {
		t.Fatalf("exit %d stderr %q params %+v\nstdout:\n%s\nwant:\n%s", code, stderr, got, out, want)
	}
	assertUsageWidth(t, out)

	long := res
	long.Rows = append(append([]daemon.UsageRow{}, res.Rows...), daemon.UsageRow{
		Role: "implementer", Vendor: "claude", Model: strings.Repeat("m", 100), Steps: 1, Tokens: 7, CostUSD: usd(3), Seconds: 4,
	})
	app = usageApp(t, long, &got)
	code, out, stderr = run(t, app, "stats", "--usage")
	if code != 0 || stderr != "" || got.Project != "p" {
		t.Fatalf("long model: exit %d %s params %+v", code, stderr, got)
	}
	assertUsageWidth(t, out)
	if strings.Contains(out, strings.Repeat("m", 100)) || !strings.Contains(out, "$3.00") || !strings.Contains(out, "7") {
		t.Fatalf("clipped row lost its numbers or kept the whole model:\n%s", out)
	}

	t.Run("shared_prefix", func(t *testing.T) {
		models := []string{"qwen3-coder-30b-a3b-instruct-q4_k_m-128k", "qwen3-coder-30b-a3b-instruct-q8_0-128k"}
		res := daemon.UsageResult{Runs: 1, Rows: []daemon.UsageRow{
			{Role: "implementer", Vendor: "claude-local", Model: models[0], Steps: 17, Tokens: 111, CostUSD: usd(1.23), Seconds: 65},
			{Role: "implementer", Vendor: "claude-local", Model: models[1], Steps: 23, Tokens: 222, CostUSD: usd(4.56), Seconds: 130},
		}}
		var params daemon.UsageParams
		app := usageApp(t, res, &params)
		code, out, stderr := run(t, app, "stats", "p", "--usage")
		if code != ExitOK || stderr != "" {
			t.Fatalf("exit %d stderr %q", code, stderr)
		}
		var rows [][]string
		for _, line := range strings.Split(out, "\n") {
			fields := strings.Fields(line)
			if len(fields) == 7 && fields[0] == "implementer" && fields[1] == "claude-local" {
				rows = append(rows, fields)
			}
		}
		if len(rows) != 2 {
			t.Fatalf("model rows %+v\n%s", rows, out)
		}
		for i, suffix := range []string{"q4_k_m-128k", "q8_0-128k"} {
			if !strings.HasPrefix(rows[i][2], "~") {
				t.Errorf("row %d shortened model has no marker: %q", i, rows[i][2])
			}
			if !strings.HasSuffix(rows[i][2], suffix) {
				t.Errorf("row %d model lost distinguishing suffix: %q", i, rows[i][2])
			}
		}
		for i, want := range []string{"17 111 $1.23 1m05s", "23 222 $4.56 2m10s"} {
			if strings.Join(rows[i][3:], " ") != want {
				t.Errorf("row %d numeric values %v, want %s", i, rows[i][3:], want)
			}
		}
		assertUsageWidth(t, out)
		code, out, stderr = run(t, app, "stats", "p", "--usage", "--json")
		if code != ExitOK || stderr != "" {
			t.Fatalf("JSON exit %d stderr %q", code, stderr)
		}
		var back daemon.UsageResult
		mustJSON(t, out, &back)
		if len(back.Rows) != 2 {
			t.Fatalf("JSON model rows %+v", back.Rows)
		}
		for i, model := range models {
			if back.Rows[i].Model != model {
				t.Errorf("JSON model %d %q, want full name %q", i, back.Rows[i].Model, model)
			}
		}
	})
}

func TestStatsUsagePrintsServedModels(t *testing.T) {
	res := daemon.UsageResult{
		Project: "p", Runs: 3,
		Rows: []daemon.UsageRow{
			{Role: "implementer", Vendor: "claude", Model: "sonnet", Steps: 2, Tokens: 150, Seconds: 90},
			{Role: "implementer", Vendor: "claude-local", Model: strings.Repeat("m", 60), Steps: 2, Tokens: 10, Seconds: 10},
		},
		LocalModels: []daemon.UsageLocalModel{
			{Role: "implementer", Vendor: "claude-local", Model: strings.Repeat("m", 60), Served: strings.Repeat("s", 60), Rounds: 2},
			{Role: "implementer", Vendor: "claude-local", Model: "local", Served: "", Rounds: 1},
		},
		Exits: []daemon.UsageExit{}, Rounds: []daemon.UsageRounds{{Rounds: 1, Runs: 3}}, Findings: []daemon.UsageFinding{},
	}
	var got daemon.UsageParams
	code, out, stderr := run(t, usageApp(t, res, &got), "stats", "p", "--usage")
	if code != ExitOK || stderr != "" {
		t.Fatalf("exit %d stderr %q", code, stderr)
	}
	if !strings.Contains(out, "\nlocal models\n") {
		t.Fatalf("no local models table:\n%s", out)
	}
	if !strings.Contains(out, "served") {
		t.Fatalf("local models table has no served column:\n%s", out)
	}
	dash := false
	for _, line := range strings.Split(out, "\n") {
		if f := strings.Fields(line); len(f) == 5 && f[3] == "-" && f[4] == "1" {
			dash = true
		}
	}
	if !dash {
		t.Fatalf("empty served id not shown as -:\n%s", out)
	}
	// The local-models table sits between the main table and the exits block.
	mainIdx := strings.Index(out, "usage: 3 runs")
	localIdx := strings.Index(out, "local models")
	exitsIdx := strings.Index(out, "exits: none")
	if !(mainIdx < localIdx && localIdx < exitsIdx) {
		t.Fatalf("local models out of order: main %d local %d exits %d:\n%s", mainIdx, localIdx, exitsIdx, out)
	}
	// Round counts survive clipping of the long model and served ids.
	for _, want := range []string{"  2\n", "  1\n"} {
		if !strings.Contains(out, want) {
			t.Fatalf("round count %q lost after clipping:\n%s", want, out)
		}
	}
	assertUsageWidth(t, out)

	code, out, stderr = run(t, usageApp(t, res, &got), "stats", "p", "--usage", "--json")
	if code != ExitOK || stderr != "" {
		t.Fatalf("JSON exit %d stderr %q", code, stderr)
	}
	var back daemon.UsageResult
	mustJSON(t, out, &back)
	if len(back.LocalModels) != 2 || back.LocalModels[0].Served != strings.Repeat("s", 60) {
		t.Fatalf("JSON local models %+v", back.LocalModels)
	}
}

func TestStatsUsageCountsExits(t *testing.T) {
	res := daemon.UsageResult{
		Project: "p", Runs: 2,
		Rows:     []daemon.UsageRow{{Role: "implementer", Vendor: "codex", Model: "gpt-5", Steps: 2, Tokens: 2, Seconds: 2}},
		Exits:    []daemon.UsageExit{{Role: "implementer", Vendor: "codex", Class: "out_of_credits", Count: 2}, {Role: "reviewer", Vendor: "claude", Class: "error", Count: 1}, {Role: "reviewer", Vendor: "claude", Class: "unclassified", Count: 1}},
		Rounds:   []daemon.UsageRounds{{Rounds: 1, Runs: 2}},
		Findings: []daemon.UsageFinding{},
	}
	var got daemon.UsageParams
	code, out, stderr := run(t, usageApp(t, res, &got), "stats", "p", "--usage")
	exits := usageAligned([][]string{
		{"role", "vendor", "class", "count"},
		{"implementer", "codex", "out_of_credits", "2"},
		{"reviewer", "claude", "error", "1"},
		{"reviewer", "claude", "unclassified", "1"},
	}, 3)
	if code != 0 || stderr != "" || !strings.Contains(out, "\nexits\n"+exits+"\nrounds per run\n") {
		t.Fatalf("exit %d stderr %q\n%s", code, stderr, out)
	}
	assertUsageWidth(t, out)
}

func TestStatsUsageExitReasonsText(t *testing.T) {
	var res daemon.UsageResult
	if err := json.Unmarshal([]byte(`{"project":"p","runs":1,"exit_reasons":[{"role":"implementer","vendor":"codex-local","class":"error","count":2,"reason":"`+strings.Repeat("x", 90)+`"}]}`), &res); err != nil {
		t.Fatal(err)
	}
	var got daemon.UsageParams
	code, out, stderr := run(t, usageApp(t, res, &got), "stats", "p", "--usage", "--exit-reasons")
	params, _ := json.Marshal(got)
	want := usageAligned([][]string{{"role", "vendor", "class", "count", "reason"}, {"implementer", "codex-local", "error", "2", strings.Repeat("x", 90)}}, 3)
	if code != 0 || stderr != "" || !strings.Contains(string(params), `"exit_reasons":true`) || !strings.Contains(out, "\nexit reasons\n"+want+"\nrounds per run\n") {
		t.Fatalf("exit %d stderr %q params %s output %s", code, stderr, params, out)
	}
}

func TestStatsUsageExitReasonsEmpty(t *testing.T) {
	reasons := []daemon.UsageExitReason{}
	res := daemon.UsageResult{Project: "p", Runs: 1, ExitReasons: &reasons}
	var got daemon.UsageParams
	code, out, stderr := run(t, usageApp(t, res, &got), "stats", "p", "--usage", "--exit-reasons")
	if code != 0 || stderr != "" || !strings.Contains(out, "\nexits: none\n\nexit reasons: none\n\nrounds per run\n") {
		t.Fatalf("exit %d stderr %q output %s", code, stderr, out)
	}
}

func TestStatsUsageCountsEmptyFixRounds(t *testing.T) {
	res := daemon.UsageResult{
		Project: "p", Runs: 5, EmptyFixRounds: 1,
		Rows:     []daemon.UsageRow{},
		Exits:    []daemon.UsageExit{},
		Rounds:   []daemon.UsageRounds{{Rounds: 1, Runs: 1}, {Rounds: 2, Runs: 4}},
		Findings: []daemon.UsageFinding{},
	}
	var got daemon.UsageParams
	code, out, stderr := run(t, usageApp(t, res, &got), "stats", "p", "--usage")
	if code != 0 || stderr != "" || !strings.Contains(out, "fix rounds with no fix finding: 1\n") || strings.Contains(out, "fix rounds with no fix finding: 0") || strings.Contains(out, "fix rounds with no fix finding: 4") {
		t.Fatalf("exit %d stderr %q\n%s", code, stderr, out)
	}
	assertUsageWidth(t, out)
}

func TestStatsUsageCountsFindingKinds(t *testing.T) {
	res := daemon.UsageResult{
		Project: "p", Runs: 1,
		Rows:   []daemon.UsageRow{},
		Exits:  []daemon.UsageExit{},
		Rounds: []daemon.UsageRounds{{Rounds: 1, Runs: 1}},
		Findings: []daemon.UsageFinding{
			{Role: "reviewer", Fix: 2, Owner: 1, Later: 2},
			{Role: "gate", Fix: 1, Owner: 0, Later: 1},
			{Role: "ui", Fix: 0, Owner: 1, Later: 0},
		},
	}
	var got daemon.UsageParams
	code, out, stderr := run(t, usageApp(t, res, &got), "stats", "p", "--usage")
	findings := usageAligned([][]string{
		{"role", "fix", "owner", "later"},
		{"reviewer", "2", "1", "2"},
		{"gate", "1", "0", "1"},
		{"ui", "0", "1", "0"},
	}, 1, 2, 3)
	if code != 0 || stderr != "" || !strings.HasSuffix(out, "\nfindings\n"+findings+usageNoChainsOrOutside) {
		t.Fatalf("exit %d stderr %q\n%s\nwant findings:\n%s", code, stderr, out, findings)
	}
	assertUsageWidth(t, out)
}

func TestStatsUsagePrintsChainsAndOutsideRuns(t *testing.T) {
	findings := "\nfindings\n" + usageAligned([][]string{{"role", "fix", "owner", "later"}, {"reviewer", "2", "1", "0"}}, 1, 2, 3)
	table := usageAligned([][]string{{"role", "runs", "time", "tokens"}, {"spec-check", "2", "1m30s", "-"}}, 1, 2, 3)
	chains := daemon.UsageChains{Chains: 2, Slivers: 5, MidSlivers: 3, MidSteps: 3, MidTokens: 160, MidCostUSD: usd(0.75)}
	known := chains
	known.MidCostKnown = true
	for _, tc := range []struct {
		name string
		set  func(*daemon.UsageResult)
		want string
	}{
		{"chains and outside", func(r *daemon.UsageResult) {
			r.Chains, r.OutsideSince = chains, "2026-12-01"
			r.Outside = []daemon.UsageOutside{{Role: "spec-check", Runs: 2, Seconds: 90}}
		}, findings + "\nsliver chains: 2 chains, 5 slivers, 3 mid slivers\n" +
			"mid-sliver review and gate: 3 steps, 160 tokens, ~$0.75\n" +
			"\noutside runs (slicer ledger since 2026-12-01)\n" + table},
		{"known cost and error", func(r *daemon.UsageResult) {
			r.Chains, r.OutsideSince, r.OutsideError = known, "2026-12-01", "slicer: boom"
		}, findings + "\nsliver chains: 2 chains, 5 slivers, 3 mid slivers\n" +
			"mid-sliver review and gate: 3 steps, 160 tokens, $0.75\n" +
			"\noutside runs: not read: slicer: boom\n"},
		{"no mid cost", func(r *daemon.UsageResult) {
			r.Chains = daemon.UsageChains{Chains: 1, Slivers: 2, MidSlivers: 1, MidSteps: 2, MidTokens: 40}
		}, findings + "\nsliver chains: 1 chain, 2 slivers, 1 mid sliver\n" +
			"mid-sliver review and gate: 2 steps, 40 tokens, -\n" +
			"\noutside runs: none\n"},
		{"no mid steps", func(r *daemon.UsageResult) {
			r.Chains = daemon.UsageChains{Chains: 1, Slivers: 1, MidCostKnown: true}
		}, findings + "\nsliver chains: 1 chain, 1 sliver, 0 mid slivers\n\noutside runs: none\n"},
		{"nothing", func(r *daemon.UsageResult) {},
			findings + "\nsliver chains: none\n\noutside runs: none\n"},
		{"no findings", func(r *daemon.UsageResult) { r.Findings = nil },
			"\nfindings: none\n\nsliver chains: none\n\noutside runs: none\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			res := usageFixture()
			tc.set(&res)
			var got daemon.UsageParams
			code, out, stderr := run(t, usageApp(t, res, &got), "stats", "p", "--usage")
			if code != 0 || stderr != "" || !strings.HasSuffix(out, tc.want) {
				t.Fatalf("exit %d stderr %q\n%s\nwant suffix:\n%s", code, stderr, out, tc.want)
			}
			assertUsageWidth(t, out)
		})
	}

	t.Run("long error", func(t *testing.T) {
		res := usageFixture()
		res.OutsideError = "slicer relay-run stats: exit 1:\n" + strings.Repeat("broken ", 30) + "end"
		var got daemon.UsageParams
		code, out, stderr := run(t, usageApp(t, res, &got), "stats", "p", "--usage")
		_, after, found := strings.Cut(out, "outside runs: not read: ")
		if code != 0 || stderr != "" || !found || strings.Join(strings.Fields(after), " ") != strings.Join(strings.Fields(res.OutsideError), " ") {
			t.Fatalf("exit %d stderr %q\n%s", code, stderr, out)
		}
		assertUsageWidth(t, out)
	})
}

// With --since the daemon reads the ledger even when no run record is in the
// window, so the text must show what it read (S1587).
func TestStatsUsageNoRunsStillPrintsOutsideRuns(t *testing.T) {
	table := usageAligned([][]string{{"role", "runs", "time", "tokens"}, {"spec-check", "2", "1m30s", "-"}}, 1, 2, 3)
	for _, tc := range []struct {
		name string
		res  daemon.UsageResult
		want string
	}{
		{"row", daemon.UsageResult{Outside: []daemon.UsageOutside{{Role: "spec-check", Runs: 2, Seconds: 90}}, OutsideSince: "2026-12-08"},
			"no usage recorded\n\noutside runs (slicer ledger since 2026-12-08)\n" + table},
		{"error", daemon.UsageResult{OutsideSince: "2026-12-08", OutsideError: "slicer: boom"},
			"no usage recorded\n\noutside runs: not read: slicer: boom\n"},
		{"nothing", daemon.UsageResult{OutsideSince: "2026-12-08"}, "no usage recorded\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var got daemon.UsageParams
			code, out, stderr := run(t, usageApp(t, tc.res, &got), "stats", "p", "--usage", "--since", "2026-12-08")
			if code != 0 || stderr != "" || out != tc.want {
				t.Fatalf("exit %d stderr %q\n%s\nwant:\n%s", code, stderr, out, tc.want)
			}
		})
	}
}

func TestStatsUsageJSON(t *testing.T) {
	res := daemon.UsageResult{
		Project: "p", Runs: 3, EmptyFixRounds: 1,
		Rows: []daemon.UsageRow{
			{Role: "implementer", Vendor: "claude", Model: "sonnet", Steps: 2, Tokens: 150, CostUSD: usd(1.25), Seconds: 90},
			{Role: "reviewer", Vendor: "codex", Model: "gpt-5", Steps: 1, Tokens: 80, Seconds: 90},
		},
		Exits:    []daemon.UsageExit{{Role: "implementer", Vendor: "codex", Class: "out_of_credits", Count: 2}},
		Rounds:   []daemon.UsageRounds{{Rounds: 1, Runs: 2}, {Rounds: 2, Runs: 1}},
		Findings: []daemon.UsageFinding{{Role: "reviewer", Fix: 2, Owner: 1, Later: 0}},
		Chains:   daemon.UsageChains{Chains: 2, Slivers: 5, MidSlivers: 3, MidSteps: 3, MidTokens: 160, MidCostUSD: usd(0.75)},
		Outside:  []daemon.UsageOutside{{Role: "spec-check", Runs: 2, Seconds: 90}}, OutsideSince: "2026-12-01",
	}
	var got daemon.UsageParams
	code, out, stderr := run(t, usageApp(t, res, &got), "stats", "p", "--usage", "--json")
	if code != 0 || stderr != "" {
		t.Fatalf("exit %d %s", code, stderr)
	}
	var back daemon.UsageResult
	mustJSON(t, out, &back)
	if !reflect.DeepEqual(back, res) {
		t.Fatalf("json %s\nwant %+v", out, res)
	}
	if !strings.Contains(out, `"chains": {`) || !strings.Contains(out, `"outside": [`) {
		t.Fatalf("json has no chains or outside: %s", out)
	}
	if strings.Contains(out, "relay runs") || strings.Contains(out, "per_run") || !strings.Contains(out, `"cost_usd": null`) || !strings.Contains(out, "1.25") || !strings.Contains(out, `"seconds": 90`) || !strings.Contains(out, `"empty_fix_rounds": 1`) {
		t.Fatalf("json missed a number the text shows: %s", out)
	}
}

func TestStatsUsageSince(t *testing.T) {
	res := daemon.UsageResult{
		Project: "p", Since: "2026-11-15", Runs: 1,
		Rows:     []daemon.UsageRow{{Role: "implementer", Vendor: "claude", Model: "sonnet", Steps: 1, Tokens: 222, CostUSD: usd(2), Seconds: 60}},
		Exits:    []daemon.UsageExit{},
		Rounds:   []daemon.UsageRounds{{Rounds: 1, Runs: 1}},
		Findings: []daemon.UsageFinding{},
	}
	var got daemon.UsageParams
	code, out, stderr := run(t, usageApp(t, res, &got), "stats", "--since", "2026-11-15", "p", "--usage")
	if code != 0 || stderr != "" || got.Since != "2026-11-15" || got.Project != "p" {
		t.Fatalf("exit %d %s params %+v", code, stderr, got)
	}
	if !strings.Contains(out, "222") || strings.Contains(out, "111") || !strings.Contains(out, "usage: 1 run\n") {
		t.Fatalf("output %s", out)
	}
	assertUsageWidth(t, out)
}

func TestStatsUsageUnknownCostIsADash(t *testing.T) {
	res := daemon.UsageResult{
		Project: "p", Runs: 1,
		Rows: []daemon.UsageRow{
			{Role: "implementer", Vendor: "codex", Model: "gpt-5", Steps: 1, Tokens: 10, Seconds: 60},
			{Role: "implementer", Vendor: "claude", Model: "sonnet", Steps: 1, Tokens: 10, CostUSD: usd(0), Seconds: 60},
		},
		Exits: []daemon.UsageExit{}, Rounds: []daemon.UsageRounds{{Rounds: 1, Runs: 1}}, Findings: []daemon.UsageFinding{},
	}
	var got daemon.UsageParams
	code, out, stderr := run(t, usageApp(t, res, &got), "stats", "p", "--usage")
	if code != 0 || stderr != "" {
		t.Fatalf("exit %d %s\n%s", code, stderr, out)
	}
	var codex, claude string
	for _, line := range strings.Split(out, "\n") {
		if strings.Contains(line, "codex") {
			codex = line
		}
		if strings.Contains(line, "claude") && strings.Contains(line, "sonnet") {
			claude = line
		}
	}
	codexFields, claudeFields := strings.Fields(codex), strings.Fields(claude)
	if len(codexFields) != 7 || codexFields[5] != "-" || len(claudeFields) != 7 || claudeFields[5] != "$0.00" {
		t.Fatalf("codex %q claude %q\n%s", codex, claude, out)
	}
	assertUsageWidth(t, out)
}

func TestStatsUsageRejectsFrictionTogether(t *testing.T) {
	code, out, stderr := run(t, &App{}, "stats", "--usage", "--friction")
	if code != 2 || !strings.Contains(stderr, "separate reads") || out != "" {
		t.Fatalf("exit %d %q %q", code, out, stderr)
	}
}

func TestStatsUsageHelpNamesTheFlag(t *testing.T) {
	for _, args := range [][]string{{"stats", "--help"}, {"help", "stats"}} {
		code, out, stderr := run(t, &App{}, args...)
		if code != 0 || !strings.Contains(out, "[--usage]") || !strings.Contains(out, "fix rounds that followed no fix finding") || stderr != "" {
			t.Fatalf("%v: exit %d %q %q", args, code, out, stderr)
		}
	}
}

func trialApp(t *testing.T, res daemon.TrialResult, got *daemon.TrialParams) *App {
	t.Helper()
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	path, err := registry.DefaultPath()
	if err != nil {
		t.Fatal(err)
	}
	if err := registry.Save(path, &registry.File{Version: registry.Version, Projects: []registry.Project{{Name: "p", Path: "/projects/stats"}}}); err != nil {
		t.Fatal(err)
	}
	return &App{Getwd: func() (string, error) { return "/projects/stats", nil }, Call: func(_ context.Context, method string, params, result any) error {
		if method != daemon.MethodStatsTrial {
			t.Fatalf("method %s", method)
		}
		*got = params.(daemon.TrialParams)
		b, _ := json.Marshal(res)
		return json.Unmarshal(b, result)
	}}
}

func TestStatsTrialText(t *testing.T) {
	ctx := 61000.0
	res := daemon.TrialResult{Project: "p", Size: "M", Runs: 3, Left: 1, Active: true, Attempts: []daemon.TrialRun{
		{Run: "r1", Item: "S1", Size: "M", State: "committed", Vendor: "claude-local", Model: "glimmer15", Landed: "yes", FirstPass: true, Minutes: 10, Tokens: 1234567, Context: 61000, Restarts: 1},
		{Run: "r2", Item: "S2100", Size: "M", State: "running", Vendor: "claude-local", Model: "glimmer15", Landed: "open", FixRounds: 2, FixFindings: 2, EscalatedTo: "claude-haiku-5-5", Minutes: 40, Tokens: 400},
	}, Groups: []daemon.TrialGroup{
		{Kind: "trial", Size: "M", Tries: 2, Landed: 2, First: 1, FixRounds: 1, FixFindings: 1, Escalated: 1, Minutes: 25, Tokens: 1234567, Context: &ctx},
		{Kind: "haiku", Size: "M", Tries: 1, Landed: 1, First: 1, Minutes: 15, Tokens: 300},
	}}
	var got daemon.TrialParams
	code, out, stderr := run(t, trialApp(t, res, &got), "stats", "p", "--trial")
	want := "local trial: size M, 3 runs, 1 left\n\n" + usageAligned([][]string{
		{"item", "size", "vendor", "model", "landed", "first", "rounds", "finds", "esc"},
		{"S1", "M", "claude-local", "glimmer15", "yes", "yes", "0", "0", "-"},
		{"S2100", "M", "claude-local", "glimmer15", "open", "-", "2", "2", "~e-haiku-5-5"},
	}, 6, 7) + "\n" + usageAligned([][]string{
		{"item", "minutes", "tokens", "context", "restarts"},
		{"S1", "10.0", "1234567", "61000", "1"},
		{"S2100", "40.0", "400", "-", "0"},
	}, 1, 2, 3, 4) + "\n" + usageAligned([][]string{
		{"kind", "size", "tries", "landed", "first", "rounds", "finds", "esc"},
		{"trial", "M", "2", "2", "1", "1.0", "1.0", "1"},
		{"haiku", "M", "1", "1", "1", "0.0", "0.0", "0"},
	}, 2, 3, 4, 5, 6, 7) + "\n" + usageAligned([][]string{
		{"kind", "size", "minutes", "tokens", "context"},
		{"trial", "M", "25.0", "1234567", "61000"},
		{"haiku", "M", "15.0", "300", "-"},
	}, 2, 3, 4)
	if code != 0 || stderr != "" || out != want {
		t.Fatalf("trial text exit %d stderr %q\ngot:\n%swant:\n%s", code, stderr, out, want)
	}
	if got.Project != "p" {
		t.Fatalf("params %+v", got)
	}
	assertUsageWidth(t, out)

	var spent daemon.TrialParams
	code, out, stderr = run(t, trialApp(t, daemon.TrialResult{Project: "p", Size: "M", Runs: 3, Left: 0}, &spent), "stats", "p", "--trial")
	if code != 0 || stderr != "" || out != "local trial: size M, 3 runs, 0 left\nno trial runs recorded\n" {
		t.Fatalf("spent trial exit %d stderr %q out %q", code, stderr, out)
	}

	var empty daemon.TrialParams
	code, out, stderr = run(t, trialApp(t, daemon.TrialResult{Project: "p"}, &empty), "stats", "p", "--trial")
	if code != 0 || stderr != "" || out != "local trial: off\nno trial runs recorded\n" {
		t.Fatalf("empty trial exit %d stderr %q out %q", code, stderr, out)
	}

	code, out, stderr = run(t, &App{}, "stats", "--trial", "--score")
	if code != 2 || !strings.Contains(stderr, "separate reads") || out != "" {
		t.Fatalf("trial+score exit %d %q %q", code, out, stderr)
	}
}

func TestStatsUsagePrintsHaikuLongRequests(t *testing.T) {
	res := usageFixture()
	res.Haiku = &daemon.UsageHaiku{Requests: 40, LongRequests: 1}
	var got daemon.UsageParams
	code, out, stderr := run(t, usageApp(t, res, &got), "stats", "p", "--usage")
	if code != 0 || stderr != "" {
		t.Fatalf("exit %d stderr %q\n%s", code, stderr, out)
	}
	if !strings.Contains(out, "\nhaiku requests over 100,000 prompt tokens: 1 of 40\n") {
		t.Fatalf("missing haiku line:\n%s", out)
	}
	assertUsageWidth(t, out)
	res.Haiku = nil
	code, out, stderr = run(t, usageApp(t, res, &got), "stats", "p", "--usage")
	if code != 0 || stderr != "" || strings.Contains(out, "haiku requests over") {
		t.Fatalf("nil haiku exit %d stderr %q:\n%s", code, stderr, out)
	}
}

func TestStatsUsageLongFindingRoleKeepsCounts(t *testing.T) {
	res := daemon.UsageResult{Runs: 1, Findings: []daemon.UsageFinding{{Role: strings.Repeat("r", 100), Fix: 123, Owner: 456, Later: 789}}}
	var got daemon.UsageParams
	code, out, stderr := run(t, usageApp(t, res, &got), "stats", "p", "--usage")
	lines := strings.Split(strings.TrimSpace(strings.TrimSuffix(out, usageNoChainsOrOutside)), "\n")
	fields := strings.Fields(lines[len(lines)-1])
	if code != 0 || stderr != "" || len(fields) != 4 || strings.Join(fields[1:], " ") != "123 456 789" {
		t.Fatalf("finding counts clipped: exit %d stderr %q\n%s", code, stderr, out)
	}
	assertUsageWidth(t, out)
}
