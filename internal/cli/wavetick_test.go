// SPDX-License-Identifier: GPL-3.0-or-later

package cli

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/squalor-xyz/ork/internal/clitest"
	"github.com/squalor-xyz/ork/internal/daemon"
	"github.com/squalor-xyz/ork/internal/registry"
	"github.com/squalor-xyz/ork/internal/runrec"
)

const tickCI = `[{"status":"completed","conclusion":"success","headSha":"abc","url":"https://example.test/run/1"}]`
const tickPlan = `{"waves":[{"items":[{"id":"S1"},{"id":"S2"},{"id":"S3"},{"id":"S4"},{"id":"S5"}]}]}`
const tickExpected = `{"projects":[{
 "project":"p",
 "landable":[{"id":"ork-land","item":"S1"}],
 "slots":{"running":2,"cap":3,"free":1,"cloud_used":2,"cloud_cap":6,"local_used":1,"local_cap":2},
 "ready":{"count":5,"threshold":8,"below":true},
 "daemon_behind_main":true,"roles_running":false,
 "ci":{"status":"completed","conclusion":"success","sha":"abc","url":"https://example.test/run/1"},
 "tool_feedback":[],"owner_questions":{"adj":[],"spec_check":[]},
 "next":[
  {"action":"land","reason":"gate passed for S1","command":"ork approve ork-land"},
  {"action":"refill","reason":"1 free project slots and 5 ready slices","command":"ork wave start p --next"},
  {"action":"spec-ahead","reason":"5 ready slices below threshold 8","command":"ork wave spec-ahead p --buffer 8"},
  {"action":"rebuild-daemon","reason":"daemon behind main and roles idle","command":"ork daemon restart --rebuild"}
 ]}]}`

type tickFixture struct {
	projects daemon.ProjectsResult
	status   daemon.StatusResult
	plan     string
	ci       string
	ciExit   int
	missing  bool
}

func newTickFixture(t *testing.T) *tickFixture {
	t.Helper()
	return &tickFixture{
		projects: daemon.ProjectsResult{Projects: []registry.Project{{Name: "p", Path: t.TempDir(), Cap: 3}}},
		status: daemon.StatusResult{Slots: &daemon.SlotUse{CloudUsed: 2, CloudCap: 6, LocalUsed: 1, LocalCap: 2}, Projects: []daemon.ProjectStatus{{
			Name: "p", SelfHost: true, BehindMain: true,
			EngineRuns: []daemon.EngineRun{
				{ID: "ork-land", Item: "S1", State: runrec.StateAwaitingApproval, Card: &runrec.ApprovalCard{Verdict: "PASS"}},
				{ID: "ork-a", State: runrec.StateImplement}, {ID: "ork-b", State: runrec.StateReview},
				{ID: "ork-queued", State: runrec.StateQueued}, {ID: "ork-stopped", State: runrec.StateStopped},
				{ID: "ork-paused", State: runrec.StatePaused}, {ID: "ork-done", State: runrec.StateCommitted},
				{ID: "ork-no-gate", State: runrec.StateAwaitingApproval},
			},
		}}}, plan: tickPlan, ci: tickCI,
	}
}

// app installs only read routes. The gh script records its actual directory
// and arguments so the report cannot accidentally query the launch checkout.
func (f *tickFixture) app(t *testing.T) (*App, *clitest.Fake, string) {
	t.Helper()
	fake := clitest.Install(t, clitest.Route{Tool: "slicer", Args: []string{"plan-parallel", "--json", "--lean", "--root", clitest.AnyArg}, Stdout: f.plan})
	binDir := t.TempDir()
	log := filepath.Join(binDir, "gh.log")
	t.Setenv("PATH", binDir)
	t.Setenv("WAVE_TICK_GH_LOG", log)
	if !f.missing {
		script := "#!/bin/sh\nprintf '%s\\n' \"$PWD\" \"$@\" >> \"$WAVE_TICK_GH_LOG\"\nprintf '%s\\n' '" + f.ci + "'\nexit " + fmt.Sprint(f.ciExit) + "\n"
		if err := os.WriteFile(filepath.Join(binDir, "gh"), []byte(script), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	app := &App{Tools: Tools{Slicer: fake.Bin("slicer"), Adj: fake.Bin("adj"), Git: fake.Bin("git")},
		Start: func(context.Context) error { t.Fatal("tick started a daemon"); return nil },
		Call: func(_ context.Context, method string, params, result any) error {
			var value any
			switch method {
			case daemon.MethodStatus:
				value = f.status
			case daemon.MethodProjectsList:
				value = f.projects
			default:
				t.Fatalf("tick made a non-read daemon call: %s", method)
			}
			b, err := json.Marshal(value)
			if err != nil {
				return err
			}
			return json.Unmarshal(b, result)
		}}
	return app, fake, log
}

func decodeWaveTick(t *testing.T, s string) map[string]any {
	t.Helper()
	var v map[string]any
	if err := json.Unmarshal([]byte(s), &v); err != nil {
		t.Fatalf("invalid tick JSON: %s: %v", s, err)
	}
	return v
}

func tickProject(v map[string]any) map[string]any { return v["projects"].([]any)[0].(map[string]any) }
func tickRemoveNext(p map[string]any, action string) {
	next := []any{}
	for _, n := range p["next"].([]any) {
		if n.(map[string]any)["action"] != action {
			next = append(next, n)
		}
	}
	p["next"] = next
}

func TestWaveTickReportsFacts(t *testing.T) {
	cases := []struct {
		name string
		args []string
		edit func(*tickFixture, map[string]any)
	}{
		{name: "facts"},
		{name: "roles running", edit: func(f *tickFixture, p map[string]any) {
			f.status.RolesRunning = true
			p["roles_running"] = true
			tickRemoveNext(p, "rebuild-daemon")
		}},
		{name: "current daemon", edit: func(f *tickFixture, p map[string]any) {
			f.status.Projects[0].BehindMain = false
			p["daemon_behind_main"] = false
			tickRemoveNext(p, "rebuild-daemon")
		}},
		{name: "non self host", edit: func(f *tickFixture, p map[string]any) {
			f.status.Projects[0].SelfHost = false
			p["daemon_behind_main"] = false
			tickRemoveNext(p, "rebuild-daemon")
		}},
		{name: "unset cap", edit: func(f *tickFixture, p map[string]any) {
			f.projects.Projects[0].Cap = 0
			p["slots"].(map[string]any)["cap"], p["slots"].(map[string]any)["free"] = float64(6), float64(4)
			p["next"].([]any)[1].(map[string]any)["reason"] = "4 free project slots and 5 ready slices"
		}},
		{name: "over cap", edit: func(f *tickFixture, p map[string]any) {
			f.projects.Projects[0].Cap = 1
			p["slots"].(map[string]any)["cap"], p["slots"].(map[string]any)["free"] = float64(1), float64(0)
			tickRemoveNext(p, "refill")
		}},
		{name: "buffer boundary", args: []string{"--buffer", "5"}, edit: func(f *tickFixture, p map[string]any) {
			p["ready"].(map[string]any)["threshold"], p["ready"].(map[string]any)["below"] = float64(5), false
			tickRemoveNext(p, "spec-ahead")
		}},
		{name: "failed gate", edit: func(f *tickFixture, p map[string]any) {
			f.status.Projects[0].EngineRuns[0].Card.Verdict = "FAIL"
			p["landable"] = []any{}
			tickRemoveNext(p, "land")
		}},
		{name: "questions", edit: func(f *tickFixture, p map[string]any) {
			f.status.Projects[0].Open = []daemon.OpenRecord{{ID: 7, Key: "design.x", Title: "Choose X"}, {ID: 8, Key: "tool-feedback.slicer-a", Title: "Improve slicer"}}
			f.status.Projects[0].SpecQuestions = []daemon.SpecQuestions{{Item: "S9", Keys: []string{"shape.x"}, List: "ork run p S9 --questions"}}
			p["tool_feedback"] = []any{map[string]any{"id": float64(8), "key": "tool-feedback.slicer-a", "title": "Improve slicer"}}
			p["owner_questions"] = map[string]any{"adj": []any{map[string]any{"id": float64(7), "key": "design.x", "title": "Choose X"}}, "spec_check": []any{map[string]any{"item": "S9", "keys": []any{"shape.x"}, "list": "ork run p S9 --questions"}}}
			next := p["next"].([]any)
			p["next"] = append(append(append([]any{}, next[:1]...),
				map[string]any{"action": "answer", "reason": "open adj question #7: design.x", "command": "ork status --project p"},
				map[string]any{"action": "answer", "reason": "open spec-check questions for S9", "command": "ork run p S9 --questions"}), next[1:]...)
			p["next"] = append(p["next"].([]any), map[string]any{"action": "file-feedback", "reason": "open tool-feedback ask #8: tool-feedback.slicer-a", "command": "ork status --project p"})
		}},
		{name: "nothing due", args: []string{"--buffer", "5"}, edit: func(f *tickFixture, p map[string]any) {
			f.status.Projects[0].EngineRuns[0].Card.Verdict = "FAIL"
			f.status.Projects[0].BehindMain = false
			f.projects.Projects[0].Cap = 2
			p["landable"], p["daemon_behind_main"], p["next"] = []any{}, false, []any{}
			p["slots"].(map[string]any)["cap"], p["slots"].(map[string]any)["free"] = float64(2), float64(0)
			p["ready"].(map[string]any)["threshold"], p["ready"].(map[string]any)["below"] = float64(5), false
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f := newTickFixture(t)
			want := decodeWaveTick(t, tickExpected)
			if tc.edit != nil {
				tc.edit(f, tickProject(want))
			}
			app, _, _ := f.app(t)
			args := append([]string{"wave", "tick", "p", "--json"}, tc.args...)
			code, out, errs := runCLI(app, args...)
			if code != ExitOK {
				t.Fatalf("tick exit %d: %s %s", code, out, errs)
			}
			if got := decodeWaveTick(t, out); !reflect.DeepEqual(got, want) {
				t.Fatalf("tick report\ngot: %s\nwant: %v", out, want)
			}
		})
	}

	t.Run("all projects", func(t *testing.T) {
		f := newTickFixture(t)
		f.projects.Projects = append(f.projects.Projects, registry.Project{Name: "q", Path: t.TempDir(), Cap: 3})
		q := f.status.Projects[0]
		q.Name = "q"
		q.EngineRuns = nil
		f.status.Projects = append(f.status.Projects, q)
		app, _, _ := f.app(t)
		code, out, errs := runCLI(app, "wave", "tick", "--json")
		if code != ExitOK {
			t.Fatalf("all-project tick exit %d: %s %s", code, out, errs)
		}
		want := decodeWaveTick(t, tickExpected)
		qp := tickProject(decodeWaveTick(t, tickExpected))
		qp["project"], qp["landable"] = "q", []any{}
		qp["slots"].(map[string]any)["running"], qp["slots"].(map[string]any)["free"] = float64(0), float64(3)
		tickRemoveNext(qp, "land")
		next := qp["next"].([]any)
		next[0].(map[string]any)["command"], next[0].(map[string]any)["reason"] = "ork wave start q --next", "3 free project slots and 5 ready slices"
		next[1].(map[string]any)["command"] = "ork wave spec-ahead q --buffer 8"
		want["projects"] = append(want["projects"].([]any), qp)
		if !reflect.DeepEqual(decodeWaveTick(t, out), want) {
			t.Fatalf("project isolation: %s", out)
		}
		code, out, errs = runCLI(app, "wave", "tick", "q", "--json")
		want["projects"] = []any{qp}
		if code != ExitOK || !reflect.DeepEqual(decodeWaveTick(t, out), want) {
			t.Fatalf("named project: %d %s %s", code, out, errs)
		}
	})

	t.Run("text", func(t *testing.T) {
		f := newTickFixture(t)
		app, _, _ := f.app(t)
		code, out, errs := runCLI(app, "wave", "tick", "p")
		want := "project: p\nlandable: ork-land S1\nslots: running 2 cap 3 free 1 cloud 2/6 local 1/2\nready: 5 threshold 8 below true\ndaemon_behind_main: true roles_running: false\nci: completed success abc https://example.test/run/1\ntool_feedback: 0\nowner_questions: 0 adj, 0 spec-check\nnext:\n  land: gate passed for S1; ork approve ork-land\n  refill: 1 free project slots and 5 ready slices; ork wave start p --next\n  spec-ahead: 5 ready slices below threshold 8; ork wave spec-ahead p --buffer 8\n  rebuild-daemon: daemon behind main and roles idle; ork daemon restart --rebuild\n"
		if code != ExitOK || out != want {
			t.Fatalf("text tick: %d\ngot: %s\nwant: %s\n%s", code, out, want, errs)
		}
	})

	// The text view prints a count and one short line per record, not the
	// records as JSON (one short line per fact).
	t.Run("text questions", func(t *testing.T) {
		f := newTickFixture(t)
		f.status.Projects[0].Open = []daemon.OpenRecord{{ID: 7, Key: "design.x", Title: "Choose X", Recommendation: "1 - a long recommendation that stays in JSON"}, {ID: 8, Key: "tool-feedback.slicer-a", Title: "Improve slicer"}}
		f.status.Projects[0].SpecQuestions = []daemon.SpecQuestions{{Item: "S9", Keys: []string{"shape.x", "#2"}, List: "ork run p S9 --questions"}, {Item: "S10", Keys: []string{"shape.y"}, List: "ork run p S10 --questions"}}
		app, _, _ := f.app(t)
		code, out, errs := runCLI(app, "wave", "tick", "p")
		want := "tool_feedback: 1\n  #8 tool-feedback.slicer-a: Improve slicer\nowner_questions: 1 adj, 2 spec-check\n  #7 design.x: Choose X\n  S9: 2 questions (ork run p S9 --questions)\n  S10: 1 question (ork run p S10 --questions)\nnext:\n"
		if code != ExitOK || !strings.Contains(out, want) {
			t.Fatalf("text tick questions: %d\ngot: %s\nwant to contain: %s\n%s", code, out, want, errs)
		}
		for _, line := range strings.Split(out, "\n") {
			if len(line) > 100 {
				t.Fatalf("text line is not short (%d columns): %s", len(line), line)
			}
		}
	})
}

// S1985: for an auto-on project the tick's records carry blocker only on blockers,
// the text prints the two groups apart, and an answer action is only for a blocker.
func TestWaveTickSplitsHeldQuestions(t *testing.T) {
	f := newTickFixture(t)
	f.status.Projects[0].OwnerHold = true
	f.status.Projects[0].Open = []daemon.OpenRecord{{ID: 42, Key: "cli.index", Title: "Index", Blocker: true}, {ID: 43, Key: "cli.other", Title: "Other"}}
	f.status.Projects[0].SpecQuestions = []daemon.SpecQuestions{{Item: "S2", Keys: []string{"q"}, List: "L2"}, {Item: "S3", Keys: []string{"q3"}, List: "L3", Blocker: true}}
	app, _, _ := f.app(t)

	code, out, errs := runCLI(app, "wave", "tick", "p", "--json")
	if code != ExitOK || errs != "" {
		t.Fatalf("exit %d stderr %q", code, errs)
	}
	p := tickProject(decodeWaveTick(t, out))
	questions := p["owner_questions"].(map[string]any)
	adj := questions["adj"].([]any)
	if adj[0].(map[string]any)["blocker"] != true || adj[1].(map[string]any)["blocker"] != nil {
		t.Errorf("adj records = %v, want blocker on #42 only", adj)
	}
	specs := questions["spec_check"].([]any)
	if held, blocker := specs[0].(map[string]any), specs[1].(map[string]any); held["blocker"] != nil || blocker["blocker"] != true {
		t.Errorf("spec questions = %v, want blocker on S3 and none on S2", specs)
	}
	var answers []string
	for _, n := range p["next"].([]any) {
		if action := n.(map[string]any); action["action"] == "answer" {
			answers = append(answers, action["reason"].(string))
		}
	}
	if want := []string{"open adj question #42: cli.index", "open spec-check questions for S3"}; !reflect.DeepEqual(answers, want) {
		t.Errorf("answer actions = %q, want %q", answers, want)
	}

	code, text, errs := runCLI(app, "wave", "tick", "p")
	if code != ExitOK || errs != "" {
		t.Fatalf("text exit %d stderr %q", code, errs)
	}
	for _, want := range []string{"  blockers:\n    #42 cli.index: Index\n    S3: 1 question (L3)\n", "  held:\n    #43 cli.other: Other\n    S2: 1 question (L2)\n"} {
		if !strings.Contains(text, want) {
			t.Errorf("tick text lacks %q:\n%s", want, text)
		}
	}
}

func TestWaveTickCI(t *testing.T) {
	for _, tc := range []struct {
		name, body, status, conclusion string
		exit                           int
		missing                        bool
	}{
		{name: "missing", missing: true}, {name: "failed command", body: "[]", exit: 1},
		{name: "no runs", body: "[]"}, {name: "malformed", body: "broken"},
		{name: "red", body: `[{"status":"completed","conclusion":"failure","headSha":"def","url":"https://example.test/red"}]`, status: "completed", conclusion: "failure"},
		{name: "pending", body: `[{"status":"in_progress","conclusion":"","headSha":"def","url":"https://example.test/red"}]`, status: "in_progress"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newTickFixture(t)
			f.ci, f.ciExit, f.missing = tc.body, tc.exit, tc.missing
			app, _, _ := f.app(t)
			code, out, errs := runCLI(app, "wave", "tick", "p", "--json")
			if code != ExitOK {
				t.Fatalf("CI fallback exit %d: %s %s", code, out, errs)
			}
			want := decodeWaveTick(t, tickExpected)
			wp := tickProject(want)
			got := decodeWaveTick(t, out)
			ci := tickProject(got)["ci"].(map[string]any)
			if tc.status == "" {
				reason, _ := ci["reason"].(string)
				if reason == "" {
					t.Fatalf("CI unavailable needs reason: %s", out)
				}
				wp["ci"] = map[string]any{"status": "unavailable", "conclusion": "", "sha": "", "url": "", "reason": reason}
			} else {
				wp["ci"] = map[string]any{"status": tc.status, "conclusion": tc.conclusion, "sha": "def", "url": "https://example.test/red"}
			}
			wp["next"] = append(wp["next"].([]any), map[string]any{"action": "check-ci", "reason": "latest main CI is not successful", "command": "gh run list --branch main --limit 1 --json status,conclusion,headSha,url"})
			if !reflect.DeepEqual(got, want) {
				t.Fatalf("CI report: %s", out)
			}
		})
	}
}

func TestWaveTickChangesNothing(t *testing.T) {
	f := newTickFixture(t)
	app, fake, ghLog := f.app(t)
	code, out, errs := runCLI(app, "wave", "tick", "p", "--json")
	if code != ExitOK {
		t.Fatalf("read-only tick exit %d: %s %s", code, out, errs)
	}
	// Assert the real report as well as the strict read-only boundary above.
	if !reflect.DeepEqual(decodeWaveTick(t, out), decodeWaveTick(t, tickExpected)) {
		t.Fatalf("read-only report: %s", out)
	}
	for _, call := range fake.Calls() {
		want := []string{"plan-parallel", "--json", "--lean", "--root", f.projects.Projects[0].Path}
		if call.Tool != "slicer" || !reflect.DeepEqual(call.Args, want) {
			t.Fatalf("write or unexpected tool command: %+v", call)
		}
	}
	log, err := os.ReadFile(ghLog)
	want := f.projects.Projects[0].Path + "\nrun\nlist\n--branch\nmain\n--limit\n1\n--json\nstatus,conclusion,headSha,url\n"
	if err != nil || string(log) != want {
		t.Fatalf("gh read command: %q, %v; want %q", log, err, want)
	}
}

func TestWaveTickExitsAndUsage(t *testing.T) {
	for _, tc := range []struct {
		name        string
		args        []string
		empty, down bool
		code        int
		want        string
	}{
		{name: "unknown", args: []string{"missing", "--json"}, code: ExitFailure, want: `"not_found"`},
		{name: "none", empty: true, code: ExitOK, want: "no registered projects"},
		{name: "empty JSON", empty: true, args: []string{"--json"}, code: ExitOK, want: `"projects": []`},
		{name: "daemon down", down: true, code: ExitFailure, want: "daemon"},
		{name: "bad buffer", args: []string{"p", "--buffer", "0"}, code: ExitUsage, want: "positive"},
		{name: "extra project", args: []string{"p", "q"}, code: ExitUsage, want: "at most one"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newTickFixture(t)
			if tc.empty {
				f.projects.Projects = nil
			}
			app, _, _ := f.app(t)
			if tc.down {
				app.Call = nil
				app.Socket = filepath.Join(t.TempDir(), "missing.sock")
			}
			code, out, errs := runCLI(app, append([]string{"wave", "tick"}, tc.args...)...)
			if code != tc.code || !strings.Contains(out+errs, tc.want) {
				t.Fatalf("exit: %d %s %s; want %d %q", code, out, errs, tc.code, tc.want)
			}
		})
	}
}
