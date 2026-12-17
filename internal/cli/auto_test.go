// SPDX-License-Identifier: GPL-3.0-or-later

package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"testing"

	"github.com/squalor-xyz/ork/internal/daemon"
)

// autoApp records the calls and answers auto.status with status.
func autoApp(t *testing.T, sent *[]daemon.AutoSetParams, status *daemon.AutoStatusResult) *App {
	return &App{
		Socket: "/nonexistent/ork-auto.sock",
		Start:  func(context.Context) error { t.Error("a daemon was started"); return nil },
		Call: func(_ context.Context, method string, params, result any) error {
			switch method {
			case "auto.set":
				p := params.(daemon.AutoSetParams)
				*sent = append(*sent, p)
				*result.(*daemon.AutoProject) = daemon.AutoProject{Name: p.Project, On: p.On}
			case "auto.status":
				*result.(*daemon.AutoStatusResult) = *status
			default:
				t.Errorf("method = %q", method)
			}
			return nil
		},
	}
}

func TestAutoOnOffStatus(t *testing.T) {
	var sent []daemon.AutoSetParams
	status := &daemon.AutoStatusResult{EveryMinutes: 10, Projects: []daemon.AutoProject{
		{Name: "ork", On: true, LastPass: "2026-12-08T14:07:30Z", Tracking: "committed", Push: "ok", Started: []string{"S1", "S2"}, Skipped: []daemon.AutoSkip{{Item: "S3", Reason: "adj 12"}}, Retried: []string{"ork-1"}, Drafted: []string{"S7"}},
		{Name: "slicer", On: false},
		{Name: "waiting", On: true},
	}, Publish: &daemon.AutoPublish{BuiltAt: "2026-11-25T11:50:00Z", Pages: 2}}
	app := autoApp(t, &sent, status)

	code, stdout, stderr := run(t, app, "auto", "on", "p")
	if code != 0 || stderr != "" || stdout != "auto on: p\n" {
		t.Errorf("on: exit %d, stdout %q, stderr %q", code, stdout, stderr)
	}
	code, stdout, stderr = run(t, app, "auto", "off", "p")
	if code != 0 || stderr != "" || stdout != "auto off: p\n" {
		t.Errorf("off: exit %d, stdout %q, stderr %q", code, stdout, stderr)
	}
	if want := []daemon.AutoSetParams{{Project: "p", On: true}, {Project: "p", On: false}}; !reflect.DeepEqual(sent, want) {
		t.Errorf("sent = %+v", sent)
	}

	code, stdout, stderr = run(t, app, "auto", "status")
	const want = "ork on last pass 14:07 UTC (tracking committed, push ok) started S1, S2; skipped S3 (adj 12); retried ork-1; drafted S7\n" +
		"slicer off no pass yet\n" +
		"waiting on no pass yet\n" +
		"pass every 10 minutes\n" +
		"pages built 11:50 UTC (2 pages)\n"
	if code != 0 || stderr != "" || stdout != want {
		t.Errorf("status: exit %d, stdout:\n%s\nstderr %q\nwant:\n%s", code, stdout, stderr, want)
	}

	code, stdout, stderr = run(t, app, "auto", "status", "--json")
	var got daemon.AutoStatusResult
	if err := json.Unmarshal([]byte(stdout), &got); err != nil {
		t.Fatalf("json: exit %d, stdout %q, stderr %q: %v", code, stdout, stderr, err)
	}
	if code != 0 || !reflect.DeepEqual(got, *status) {
		t.Errorf("json: exit %d, result %+v", code, got)
	}

	sent = nil
	for _, args := range [][]string{
		{"auto"},
		{"auto", "on"},
		{"auto", "off"},
		{"auto", "on", "p", "q"},
		{"auto", "status", "p"},
		{"auto", "nonsense"},
	} {
		code, stdout, stderr := run(t, app, args...)
		if code != 2 || stdout != "" || !strings.Contains(stderr, "auto") {
			t.Errorf("%q: exit %d, stdout %q, stderr %q", args, code, stdout, stderr)
		}
	}
	if len(sent) != 0 {
		t.Errorf("a usage error sent %+v", sent)
	}
}

// S1984 (adj 1250): a project with free slots left after a pass prints one line
// under it: the counts, the first 5 slices with their reasons, then the rest. With
// no slice left it says so, and a project with no free field prints no line.
func TestAutoStatusShowsFreeSlotReasons(t *testing.T) {
	var slices []daemon.AutoSkip
	for i := 1; i <= 7; i++ {
		slices = append(slices, daemon.AutoSkip{Item: fmt.Sprintf("S%d", i), Reason: fmt.Sprintf("reason %d", i)})
	}
	const pass = "2026-12-08T14:07:30Z"
	status := &daemon.AutoStatusResult{EveryMinutes: 10, Projects: []daemon.AutoProject{
		{Name: "ork", On: true, LastPass: pass, Free: &daemon.AutoFree{Cloud: 1, Local: 2, Slices: slices}},
		{Name: "slicer", On: true, LastPass: pass, Free: &daemon.AutoFree{Cloud: 0, Local: 1}},
		{Name: "waiting", On: true, LastPass: pass},
	}}
	var sent []daemon.AutoSetParams
	code, stdout, stderr := run(t, autoApp(t, &sent, status), "auto", "status")
	const want = "ork on last pass 14:07 UTC\n" +
		"  free cloud 1, local 2: S1 (reason 1), S2 (reason 2), S3 (reason 3), S4 (reason 4), S5 (reason 5), 2 more\n" +
		"slicer on last pass 14:07 UTC\n" +
		"  free cloud 0, local 1: nothing left to start\n" +
		"waiting on last pass 14:07 UTC\n" +
		"pass every 10 minutes\n"
	if code != 0 || stderr != "" || stdout != want {
		t.Errorf("status: exit %d, stdout:\n%s\nstderr %q\nwant:\n%s", code, stdout, stderr, want)
	}
}

// S1929 (adj 1271): a project in a pass that is running says so with the pass's
// start time, before its last pass when it has one. A project with neither says no pass yet.
func TestAutoStatusShowsPassInProgress(t *testing.T) {
	var sent []daemon.AutoSetParams
	status := &daemon.AutoStatusResult{EveryMinutes: 10, Projects: []daemon.AutoProject{
		{Name: "a", On: true, PassStarted: "2026-12-08T12:00:00Z"},
		{Name: "b", On: true, PassStarted: "2026-12-08T12:00:00Z", LastPass: "2026-12-08T11:50:00Z", Tracking: "committed", Push: "ok"},
		{Name: "c", On: true},
	}}
	code, stdout, stderr := run(t, autoApp(t, &sent, status), "auto", "status")
	const want = "a on pass in progress since 12:00 UTC\n" +
		"b on pass in progress since 12:00 UTC; last pass 11:50 UTC (tracking committed, push ok)\n" +
		"c on no pass yet\n" +
		"pass every 10 minutes\n"
	if code != 0 || stderr != "" || stdout != want {
		t.Errorf("status: exit %d, stdout:\n%s\nstderr %q\nwant:\n%s", code, stdout, stderr, want)
	}
}

// S1680: ork auto pass says on stderr which pass it runs before it waits on the
// daemon, and stays silent on stderr with --json.
func TestAutoPassSaysWhatItRuns(t *testing.T) {
	app := fakeReplyApp(map[string]string{daemon.MethodAutoPass: `{"every_minutes":10,"projects":[{"name":"ork","on":true}]}`}, nil)
	const wantOut = "ork on no pass yet\npass every 10 minutes\n"

	code, stdout, stderr := run(t, app, "auto", "pass", "ork")
	if code != 0 || stdout != wantOut || stderr != "running one pass for ork...\n" {
		t.Errorf("pass ork: exit %d, stdout %q, stderr %q", code, stdout, stderr)
	}
	code, stdout, stderr = run(t, app, "auto", "pass")
	if code != 0 || stdout != wantOut || stderr != "running one pass for the projects on the autopilot...\n" {
		t.Errorf("pass: exit %d, stdout %q, stderr %q", code, stdout, stderr)
	}
	code, stdout, stderr = run(t, app, "auto", "pass", "ork", "--json")
	if code != 0 || stderr != "" || !strings.HasPrefix(stdout, "{") {
		t.Errorf("pass --json: exit %d, stdout %q, stderr %q", code, stdout, stderr)
	}
}

// S1690: when the daemon refuses the pass, stderr says after the error that no
// pass ran; a pass that ran and --json add no such line.
func TestAutoPassSaysNoPassRanOnRefusal(t *testing.T) {
	failing := &App{Call: func(context.Context, string, any, any) error {
		return errors.New("no project has auto on; name a PROJECT")
	}}
	code, stdout, stderr := run(t, failing, "auto", "pass")
	const want = "running one pass for the projects on the autopilot...\n" +
		"ork: no project has auto on; name a PROJECT\n" +
		"no pass ran\n"
	if code != 1 || stdout != "" || stderr != want {
		t.Errorf("refused: exit %d, stdout %q, stderr %q, want %q", code, stdout, stderr, want)
	}

	code, stdout, stderr = run(t, failing, "auto", "pass", "--json")
	if code != 1 || !strings.Contains(stdout, "no project has auto on") || stderr != "" {
		t.Errorf("refused --json: exit %d, stdout %q, stderr %q", code, stdout, stderr)
	}

	ok := fakeReplyApp(map[string]string{daemon.MethodAutoPass: `{"every_minutes":10,"projects":[{"name":"ork","on":true}]}`}, nil)
	code, _, stderr = run(t, ok, "auto", "pass", "ork")
	if code != 0 || strings.Contains(stderr, "no pass ran") {
		t.Errorf("ran: exit %d, stderr %q", code, stderr)
	}
}

// S1690 (owner answer to finding 1): when the command is cancelled, the pass may
// still run in the daemon, so the cancel error shows alone, with no `no pass ran`.
func TestAutoPassCancelSaysNoNoPassRan(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	app := &App{Call: func(context.Context, string, any, any) error {
		cancel()
		return context.Canceled
	}}
	var out, errb bytes.Buffer
	code := app.Run(ctx, []string{"auto", "pass"}, &out, &errb)
	if code != 1 || out.String() != "" || !strings.Contains(errb.String(), "canceled") || strings.Contains(errb.String(), "no pass ran") {
		t.Errorf("cancelled: exit %d, stdout %q, stderr %q", code, out.String(), errb.String())
	}
}

// S1646 (adj 1111): ork auto pass sends auto.pass with the named project (none
// when no project is named) and prints what ork auto status prints for the reply.
func TestAutoPassCommand(t *testing.T) {
	status := daemon.AutoStatusResult{EveryMinutes: 10, Projects: []daemon.AutoProject{
		{Name: "a", On: true},
		{Name: "b", LastPass: "2026-12-08T14:07:30Z", Tracking: "committed", Push: "ok", Started: []string{"S1"}},
	}}
	var sent []string
	app := &App{
		Socket: "/nonexistent/ork-auto.sock",
		Start:  func(context.Context) error { t.Error("a daemon was started"); return nil },
		Call: func(_ context.Context, method string, params, result any) error {
			if method != "auto.pass" {
				t.Errorf("method = %q", method)
				return nil
			}
			data, err := json.Marshal(params)
			if err != nil {
				t.Fatal(err)
			}
			sent = append(sent, string(data))
			*result.(*daemon.AutoStatusResult) = status
			return nil
		},
	}
	const want = "a on no pass yet\n" +
		"b off last pass 14:07 UTC (tracking committed, push ok) started S1\n" +
		"pass every 10 minutes\n"

	code, stdout, stderr := run(t, app, "auto", "pass", "b")
	if code != 0 || stderr != "running one pass for b...\n" || stdout != want {
		t.Errorf("pass b: exit %d, stdout:\n%s\nstderr %q\nwant:\n%s", code, stdout, stderr, want)
	}
	code, stdout, stderr = run(t, app, "auto", "pass")
	if code != 0 || stderr != "running one pass for the projects on the autopilot...\n" || stdout != want {
		t.Errorf("pass: exit %d, stdout:\n%s\nstderr %q", code, stdout, stderr)
	}
	if wantSent := []string{`{"project":"b"}`, `{}`}; !reflect.DeepEqual(sent, wantSent) {
		t.Errorf("sent = %q, want %q", sent, wantSent)
	}

	code, stdout, stderr = run(t, app, "auto", "pass", "b", "--json")
	var got daemon.AutoStatusResult
	if err := json.Unmarshal([]byte(stdout), &got); err != nil {
		t.Fatalf("json: exit %d, stdout %q, stderr %q: %v", code, stdout, stderr, err)
	}
	if code != 0 || !reflect.DeepEqual(got, status) {
		t.Errorf("json: exit %d, result %+v", code, got)
	}

	sent = nil
	code, stdout, stderr = run(t, app, "auto", "pass", "a", "b")
	if code != 2 || stdout != "" || !strings.Contains(stderr, "auto pass takes at most one PROJECT") {
		t.Errorf("two projects: exit %d, stdout %q, stderr %q", code, stdout, stderr)
	}
	if len(sent) != 0 {
		t.Errorf("a usage error sent %q", sent)
	}

	failing := &App{Call: func(context.Context, string, any, any) error {
		return errors.New("no project has auto on; name a PROJECT")
	}}
	code, stdout, stderr = run(t, failing, "auto", "pass")
	if code != 1 || stdout != "" || !strings.Contains(stderr, "no project has auto on") {
		t.Errorf("refused: exit %d, stdout %q, stderr %q", code, stdout, stderr)
	}
}

// Implement step 7: a time that is not UTC prints in UTC, a pass that failed
// says why on the project's line, a failed call has no step states, and a failed
// handoff save has its own line. Daemon text never adds a line.
func TestAutoStatusShowsErrors(t *testing.T) {
	var sent []daemon.AutoSetParams
	status := &daemon.AutoStatusResult{EveryMinutes: 10, Error: "handoff:\nno space", Projects: []daemon.AutoProject{
		{Name: "a", On: true, LastPass: "2026-12-08T09:05:00-05:00", Tracking: "off", Push: "error", Error: "git push: exit 128:\nfatal: no remote\x1b[31m"},
		{Name: "b", On: true, LastPass: "2026-12-08T14:05:00Z", Error: "registry broken"},
	}}
	code, stdout, stderr := run(t, autoApp(t, &sent, status), "auto", "status")
	const want = "a on last pass 14:05 UTC (tracking off, push error) error: git push: exit 128: fatal: no remote\n" +
		"b on last pass 14:05 UTC error: registry broken\n" +
		"pass every 10 minutes\n" +
		"handoff error: handoff: no space\n"
	if code != 0 || stderr != "" || stdout != want {
		t.Errorf("exit %d, stdout:\n%q\nstderr %q\nwant:\n%q", code, stdout, stderr, want)
	}
}

// S1619: a failed page build has its own line, after the last good build's line
// when there is one, and is never labelled as a handoff error.
func TestAutoStatusShowsAPageBuildError(t *testing.T) {
	projects := []daemon.AutoProject{{Name: "a", On: true, LastPass: "2026-12-08T14:05:00Z"}}
	for _, tc := range []struct {
		name    string
		publish daemon.AutoPublish
		want    string
	}{
		{"after a good build", daemon.AutoPublish{BuiltAt: "2026-11-25T11:50:00Z", Pages: 2, Error: "dashboard publish: all:\nno space"},
			"pages built 11:50 UTC (2 pages)\npages build error: dashboard publish: all: no space\n"},
		{"before the first", daemon.AutoPublish{Error: "dashboard publish: all: no space"},
			"pages build error: dashboard publish: all: no space\n"},
	} {
		var sent []daemon.AutoSetParams
		status := &daemon.AutoStatusResult{EveryMinutes: 10, Projects: projects, Publish: &tc.publish}
		code, stdout, stderr := run(t, autoApp(t, &sent, status), "auto", "status")
		want := "a on last pass 14:05 UTC\npass every 10 minutes\n" + tc.want
		if code != 0 || stderr != "" || stdout != want {
			t.Errorf("%s: exit %d, stdout:\n%q\nstderr %q\nwant:\n%q", tc.name, code, stdout, stderr, want)
		}
	}
}

// Implement step 7: with no registered project, status says how to add one, and
// a daemon error exits 1.
func TestAutoStatusWithNoProjectsAndOnError(t *testing.T) {
	var sent []daemon.AutoSetParams
	code, stdout, stderr := run(t, autoApp(t, &sent, &daemon.AutoStatusResult{EveryMinutes: 10}), "auto", "status")
	if code != 0 || stderr != "" || stdout != daemon.NoProjectsGuide+"\n" {
		t.Errorf("no projects: exit %d, stdout %q, stderr %q", code, stdout, stderr)
	}

	app := &App{Call: func(context.Context, string, any, any) error { return errors.New("disk is full") }}
	for _, args := range [][]string{{"auto", "on", "p"}, {"auto", "status"}} {
		code, stdout, stderr := run(t, app, args...)
		if code != 1 || stdout != "" || !strings.Contains(stderr, "disk is full") {
			t.Errorf("%q: exit %d, stdout %q, stderr %q", args, code, stdout, stderr)
		}
	}
}

// Implement step 7: both usage blocks answer ork auto --help.
func TestAutoHelp(t *testing.T) {
	want := wantBlocks(t, "auto")
	for _, entry := range []string{"  ork auto on|off PROJECT ", "  ork auto status ", "  ork auto pass [PROJECT] [--json]\n"} {
		if !strings.Contains(want, entry) {
			t.Errorf("no usage entry %q:\n%s", entry, want)
		}
	}
	flat := strings.Join(strings.Fields(want), " ")
	for _, text := range []string{
		"put the project on the autopilot allowlist or take it off; every 10 minutes the daemon runs the wake steps (tracking commit, push, as the project's settings say) for each project on it and saves the handoff",
		"show each project's switch and its last pass",
		"run one autopilot pass now, for every project on it or for PROJECT even when off, then show the status",
	} {
		if !strings.Contains(flat, text) {
			t.Errorf("usage lacks %q:\n%s", text, want)
		}
	}
	for _, c := range []struct {
		args []string
		want string
	}{
		{[]string{"auto", "--help"}, want},
		{[]string{"auto", "-h"}, want},
		{[]string{"auto", "on", "--help"}, want},
		{[]string{"auto", "status", "--help"}, wantBlocks(t, "auto", "status")},
		{[]string{"auto", "pass", "--help"}, wantBlocks(t, "auto", "pass")},
	} {
		code, stdout, stderr := run(t, helpApp(t), c.args...)
		if code != 0 || stderr != "" || stdout != c.want {
			t.Errorf("%q: exit %d, stdout:\n%s\nstderr %q\nwant:\n%s", c.args, code, stdout, stderr, c.want)
		}
	}
}
