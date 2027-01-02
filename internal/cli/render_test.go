// SPDX-License-Identifier: GPL-3.0-or-later

package cli

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/squalor-xyz/ork/internal/adjcli"
	"github.com/squalor-xyz/ork/internal/clitest"
	"github.com/squalor-xyz/ork/internal/daemon"
	"github.com/squalor-xyz/ork/internal/engine"
	"github.com/squalor-xyz/ork/internal/handoff"
	"github.com/squalor-xyz/ork/internal/ipc"
	"github.com/squalor-xyz/ork/internal/registry"
	"github.com/squalor-xyz/ork/internal/relayreport"
	"github.com/squalor-xyz/ork/internal/runrec"
	"github.com/squalor-xyz/ork/internal/slicercli"
	"github.com/squalor-xyz/ork/internal/source"
)

var renders = flag.String("renders", "", "write plain-text CLI views to this directory")

// renderFixture picks the fixtures -renders writes: a comma-separated list of
// names, each written as NAME.txt. With none, -renders writes the five default
// files (adj 542, ui.render-fixture-select).
var renderFixture = flag.String("render-fixture", "", "with -renders, write only these comma-separated fixtures, one NAME.txt each")

// renderView is one fixture: its file name and the real command printer's text.
type renderView struct {
	name    string
	text    func(t *testing.T) string
	general bool // one of the five files -renders writes with no -render-fixture
}

// renderViews lists every fixture, the five default views first.
func renderViews() []renderView {
	return []renderView{
		{name: "status", general: true, text: func(t *testing.T) string {
			status := statusRebuildFixture()
			return renderOK(t, &status, "status")
		}},
		{name: "status-summary", general: true, text: func(t *testing.T) string {
			return renderOK(t, summaryApp(t, summaryFixture(), `{"next":{"id":"S7","title":"First"},"blocked":[{"id":"S8","waiting_on":["S6","S5"]}]}`, `[{"id":"S2","title":"Second"},{"id":"S7","title":"First"}]`), "status", "--summary")
		}},
		{name: "status-summary-long", general: true, text: func(t *testing.T) string {
			return renderOK(t, summaryApp(t, summaryLongFixture(), `{"next":{"id":"S7","title":"Review the complete summary display and its detailed information before starting the next item in the current project"}}`, `[]`), "status", "--summary")
		}},
		{name: "show", general: true, text: func(t *testing.T) string {
			reply := pausedShow()
			reply.Roles[0].Attempt = 2
			reply.Roles[0].Report = "implementer-1-attempt-2.md"
			reply.Roles[0].DeniedReasons = []string{"path \"/etc/x\" is outside worktree", "", "Edit outside worktree"}
			// The failed attempt names its exit log (S1218).
			reply.Roles = append([]daemon.ShowRole{{Role: "implementer", Round: 1, Attempt: 1, Exit: "error", Reason: "local role exceeded 90m: context canceled", ExitLog: "implementer-1-exit.txt"}}, reply.Roles...)
			show := showDouble(reply, map[string]string{"reviewer-3-attempt-3.md": "PENDING REPORT BODY\nline two"})
			return renderOK(t, &App{Call: show.call}, "show", "r1")
		}},
		{name: "help", general: true, text: func(t *testing.T) string {
			return renderOK(t, &App{}, "help")
		}},
		{name: "projects-set", text: renderProjectsSet},
		{name: "projects-set-fields", text: renderProjectsSetFields},
		{name: "projects-set-refusals", text: renderProjectsSetRefusals},
		{name: "projects-show", text: renderProjectsShow},
		{name: "wave-start", text: renderWaveStart},
		{name: "wave-start-finding", text: renderWaveStartFinding},
		{name: "matrix-copy-preview", text: func(t *testing.T) string { return renderMatrixCopy(t, true, false) }},
		{name: "matrix-copy-ask", text: func(t *testing.T) string { return renderMatrixCopy(t, false, false) }},
		{name: "matrix-copy-stale-preview", text: func(t *testing.T) string { return renderMatrixCopy(t, false, true) }},
		{name: "status-queued-held", text: func(t *testing.T) string {
			return renderOK(t, renderStatusApp(t, renderStatusQueuedHeldReply), "status")
		}},
		{name: "status-engine", text: func(t *testing.T) string {
			return renderOK(t, renderStatusApp(t, renderStatusEngineReply), "status")
		}},
		{name: "summary-real", text: func(t *testing.T) string {
			return renderOK(t, summaryApp(t, summaryRealFixture(), `{"next":{"id":"S499","title":"let TestRenderCLIViews render the projects set summary and run error texts from fixtures, so a UI pass can put them on the approval card"},"blocked":[{"id":"S507","waiting_on":["S499","S501"]}]}`, `[{"id":"S501","title":"Show the setup steps of a new project in the dashboard settings pane"},{"id":"S499","title":"let TestRenderCLIViews render the projects set summary and run error texts from fixtures, so a UI pass can put them on the approval card"}]`), "status", "--summary")
		}},
		{name: "projects-setup", text: renderProjectsSetup},
		{name: "fake-reply", text: renderFakeReply},
		{name: "wait-block", text: renderWaitBlock},
		{name: "wait-lines", text: renderWaitLines},
		{name: "wait-stop", text: renderWaitStop},
		{name: "wait-wake", text: renderWaitWake},
		{name: "status-release-target", text: func(t *testing.T) string {
			return renderOK(t, renderStatusApp(t, renderStatusReleaseTargetReply), "status")
		}},
		{name: "summary-release-target", text: func(t *testing.T) string {
			return renderOK(t, summaryApp(t, daemon.ProjectStatus{Name: "ork", Path: "/home/jon/code/squalor-xyz/ork"}, `{"next":{"id":"S12","title":"Show the release target on the approval card","fields":{"release_target":"v1.2","wave":2}}}`, `[{"id":"S13","title":"Name the release target fixtures","fields":{"pass":"v1.1"}},{"id":"S14","title":"Plan the next wave"}]`), "status", "--summary")
		}},
		{name: "spec-draft", text: renderSpecDraft},
		{name: "spec-draft-apply", text: renderSpecDraftApply},
		{name: "stats-friction", text: renderStatsFriction},
		{name: "status-rebuild-building", text: func(t *testing.T) string {
			return renderOK(t, renderStatusApp(t, renderStatusRebuildBuildingReply), "status")
		}},
		{name: "status-rebuild-queued", text: func(t *testing.T) string {
			return renderOK(t, renderStatusApp(t, renderStatusRebuildQueuedReply), "status")
		}},
		{name: "status-rebuild-released", text: func(t *testing.T) string {
			return renderOK(t, renderStatusApp(t, renderStatusRebuildReleasedReply), "status")
		}},
		{name: "status-daemon-path", text: func(t *testing.T) string {
			return renderOK(t, renderStatusApp(t, renderStatusDaemonPathReply), "status")
		}},
		{name: "projects-show-check-tools", text: renderProjectsShowCheckTools},
		{name: "projects-show-no-daemon-path", text: renderProjectsShowNoDaemonPath},
		{name: "refile", text: renderRefile},
		{name: "api", text: renderAPI},
		{name: "api-tests", text: renderAPITests},
		{name: "feedback", text: renderFeedback},
		{name: "stats-usage", text: renderStatsUsage},
		{name: "stats-score", text: renderStatsScore},
		{name: "stats-trial", text: renderStatsTrial},
		{name: "report-html", text: renderReportHTML},
		{name: "report-live", text: renderReportLive},
		{name: "report-text-400", text: func(t *testing.T) string { return pageTextAt(renderReportHTML(t), 400) }},
		{name: "dashboard-html", text: func(t *testing.T) string { return renderDashboardPageNamed(t, false) }},
		{name: "dashboard-live", text: func(t *testing.T) string { return renderDashboardPageNamed(t, true) }},
		{name: "dashboard-text", text: func(t *testing.T) string { return pageText(renderDashboardPage(t, false)) }},
		{name: "dashboard-partial-text", text: func(t *testing.T) string { return pageText(renderDashboardPartialPage(t)) }},
		{name: "dashboard-empty-text", text: func(t *testing.T) string { return pageText(renderDashboardEmptyPage(t)) }},
		{name: "dashboard-text-400", text: func(t *testing.T) string { return pageTextAt(renderDashboardPage(t, false, "--static"), 400) }},
		{name: "dashboard-static", text: func(t *testing.T) string { return renderDashboardPage(t, false, "--static") }},
		{name: "dashboard-run-detail", text: func(t *testing.T) string { return renderDashboardRunDetail() }},
		{name: "dashboard-help", text: func(t *testing.T) string { return renderOK(t, &App{}, "dashboard", "--help") }},
		// ork auto status (S1594): one project on with a pass, one off; a drafted
		// slice and a pages-built line (S1619).
		{name: "auto-status", text: func(t *testing.T) string {
			return renderOK(t, fakeReplyApp(map[string]string{daemon.MethodAutoStatus: `{"every_minutes":10,"projects":[` +
				`{"name":"ork","on":true,"last_pass":"2026-11-25T11:50:00Z","tracking":"committed","push":"ok","started":["S1"],"skipped":[{"item":"S2","reason":"adj 12"}],"retried":["ork-1"],"drafted":["S7"],` +
				`"free":{"cloud":1,"local":2,"slices":[{"item":"S3","reason":"no spec"},{"item":"S4","reason":"adj 12"},{"item":"S5","reason":"later parallel set"},{"item":"S6","reason":"missing Check"},{"item":"S8","reason":"needs-owner"},{"item":"S9","reason":"no_files"}]}},` +
				`{"name":"slicer","on":false}],"publish":{"built_at":"2026-11-25T11:50:00Z","pages":2}}`}, nil), "auto", "status")
		}},
		// ork auto pass (S1646): the status after a pass for a project that is off
		// and started S1, and one that is on with no pass.
		{name: "auto-pass", text: func(t *testing.T) string {
			// The view shows both streams in terminal order, and a refused pass (S1695).
			app := fakeReplyApp(map[string]string{daemon.MethodAutoPass: `{"every_minutes":10,"projects":[` +
				`{"name":"ork","on":false,"last_pass":"2026-11-25T12:00:00Z","tracking":"committed","push":"ok","started":["S1"]},` +
				`{"name":"slicer","on":true}]}`}, nil)
			refused := fakeReplyApp(nil, map[string]error{daemon.MethodAutoPass: &ipc.Error{Code: daemon.CodeRefused, Message: "no project has auto on; name a PROJECT"}})
			return renderScreenSteps(t,
				renderStep{app: app, args: []string{"auto", "pass", "ork"}},
				renderStep{app: refused, args: []string{"auto", "pass"}},
			)
		}},
		// ork handoff resume on a saved snapshot, and ork handoff note (S1620).
		{name: "handoff-resume", text: renderHandoffResume},
		{name: "handoff-note", text: renderHandoffNote},
		{name: "settings", text: renderSettings},
		{name: "daemon-status", text: renderDaemonStatus},
		{name: "api-pyinspect", text: renderAPIPyInspect},
		{name: "api-spec-no-decision-log", text: renderAPISpecNoDecisionLog},
		{name: "dismiss", text: renderDismiss},
		{name: "retry-local-chain", text: renderRetryLocalChain},
		{name: "api-color", text: renderAPIColor},
		// ork handoff save (S1585): the three paths one save prints (adj 1061).
		{name: "handoff-save", text: renderHandoffSave},
		{name: "ai-tick-skill", text: renderAITickSkill},
		{name: "api-refs-guards", text: renderAPIRefsGuards},
		{name: "api-moved", text: renderAPIMoved},
	}
}

func renderAITickSkill(t *testing.T) string {
	t.Helper()
	first := t.TempDir()
	second := t.TempDir()
	app := &App{Getwd: func() (string, error) { return first, nil }}
	other := &App{Getwd: func() (string, error) { return second, nil }}
	path := filepath.Join(second, ".claude", "skills", "ork", "SKILL.md")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("other text\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	text := renderSteps(t,
		renderStep{app: app, args: []string{"ai", "tick"}},
		renderStep{app: app, args: []string{"ai", "skill", "--install"}},
		renderStep{app: app, args: []string{"ai", "skill", "--install"}},
		renderStep{app: other, args: []string{"ai", "skill", "--install"}},
	)
	text = strings.ReplaceAll(text, first, "/projects/ork")
	return strings.ReplaceAll(text, second, "/projects/ork")
}

func renderSettings(t *testing.T) string {
	w := newWorld(t, stubSource{})
	answers := true
	settings := &registry.File{Version: registry.Version, Projects: []registry.Project{}, GlobalCap: 2, DaemonIdleMinutes: 30, Owner: "Jon Robbins", FileAnswers: &answers, DashboardArtifact: "demo", VendorOutMinutes: map[string]int{"codex": 120}}
	if err := registry.Save(w.regPath, settings); err != nil {
		t.Fatal(err)
	}
	app := w.app
	if code, _, stderr := renderRun(app, "settings", "show"); code != ExitOK {
		t.Fatalf("settings fixture daemon: exit %d: %s", code, stderr)
	}
	return renderSteps(t,
		renderStep{app, []string{"settings", "show"}},
		renderStep{app, []string{"settings", "show", "global-cap"}},
		renderStep{app, []string{"settings", "show", "vendor-out-minutes"}},
		renderStep{app, []string{"settings", "decrease", "--global-cap", "5"}},
	)
}

func renderDaemonStatus(t *testing.T) string {
	idle := statusApp(t, statusBuild, daemon.StatusResult{}, nil)
	running := statusApp(t, statusBuild, daemon.StatusResult{RolesRunning: true, Projects: []daemon.ProjectStatus{{SelfHost: true, BehindMain: true}}}, nil)
	idle.Socket, running.Socket = "ork.sock", "ork.sock"
	return renderSteps(t, renderStep{idle, []string{"daemon", "status"}}, renderStep{running, []string{"daemon", "status"}})
}

func renderAPIPyInspect(t *testing.T) string {
	dir := t.TempDir()
	big, err := json.Marshal(pyInspectResult{Name: "big.name", Kind: "function", Signature: "()", Doc: strings.Repeat("A line of documentation.\n", 160)})
	if err != nil {
		t.Fatal(err)
	}
	script := "#!/bin/sh\ncase \"$4\" in\n" +
		"json.dumps) printf '%s\\n' '{\"name\":\"json.dumps\",\"kind\":\"function\",\"signature\":\"(obj)\",\"doc\":\"Encode an object.\\nReturn JSON.\"}' ;;\n" +
		"big.name) printf '%s\\n' '" + string(big) + "' ;;\n" +
		"broken.name) printf '%s\\n' 'Traceback: boom' >&2; exit 1 ;;\nesac\n"
	if err := os.WriteFile(filepath.Join(dir, "python3"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir)
	app := apiFixture(t)
	return renderSteps(t, renderStep{app, []string{"api", "pyinspect", "json.dumps"}}, renderStep{app, []string{"api", "pyinspect", "big.name"}}, renderStep{app, []string{"api", "pyinspect", "broken.name"}}, renderStep{app, []string{"api", "pyinspect", "bad name!"}})
}

func renderAPISpecNoDecisionLog(t *testing.T) string {
	root := t.TempDir()
	spec := `{"id":"S10","title":"Spec view","has_slice":true,"slice":{"id":"S10","title":"Spec view","sections":[{"heading":"Why","body":"See ` + "`storage.engine`" + ` and adj 7."},{"heading":"Files","body":"The files live here."}]}}`
	fake := clitest.Install(t, clitest.Route{Tool: "slicer", Args: []string{"show", "S10", "--json", "--lean", "--root", root}, Stdout: spec})
	app := &App{Getwd: func() (string, error) { return root, nil }, Tools: Tools{Slicer: fake.Bin("slicer"), Adj: fake.Bin("adj")}}
	return renderSteps(t, renderStep{app, []string{"api", "spec", "S10"}})
}

// renderStep is one command of a fixture that shows several: the app that
// answers it and its arguments.
type renderStep struct {
	app  *App
	args []string
}

// echoReader feeds a step's typed answers one line per Read and writes each line
// to out as it returns it, as a terminal echoes what the owner types (S756).
// spec draft reads through a bufio.Reader that fills once per ReadString, so each
// answer is echoed after its prompt and not all at once. At end of input it
// returns io.EOF and writes nothing.
type echoReader struct {
	in  *bufio.Reader
	out io.Writer
	// toStderr sends the echo to the step's stderr, where its question went (S2098).
	toStderr bool
}

func newEchoReader(answers string) *echoReader {
	return &echoReader{in: bufio.NewReader(strings.NewReader(answers))}
}

func (r *echoReader) Read(p []byte) (int, error) {
	line, err := r.in.ReadString('\n')
	if line == "" {
		return 0, err
	}
	n := copy(p, line)
	if n < len(line) {
		// p is too small for the line: fail loudly instead of dropping bytes.
		return n, fmt.Errorf("echoReader: buffer of %d bytes is smaller than the line", len(p))
	}
	if r.out != nil {
		io.WriteString(r.out, line)
	}
	return n, nil
}

// renderRun is run (cli_test.go) for a render step: when the step's Input is an
// echoReader, its echo goes to the step's stdout.
func renderRun(a *App, args ...string) (code int, stdout, stderr string) {
	var out, errb bytes.Buffer
	if echo, ok := a.Input.(*echoReader); ok {
		echo.out = &out
		if echo.toStderr {
			echo.out = &errb
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	code = a.Run(ctx, args, &out, &errb)
	return code, out.String(), errb.String()
}

// renderSteps runs each step and joins what they print, each under a "$ ork
// ARGS" line that also names a non-zero exit. A step may exit non-zero: its
// stderr is part of the view. stdout comes before stderr.
func renderSteps(t *testing.T, steps ...renderStep) string {
	t.Helper()
	return joinRenderSteps(t, steps, func(step renderStep) (int, string) {
		code, out, errs := renderRun(step.app, step.args...)
		return code, out + errs
	})
}

// renderScreenSteps is renderSteps with stdout and stderr in one buffer, so
// a step's text is in the order a terminal shows it.
func renderScreenSteps(t *testing.T, steps ...renderStep) string {
	t.Helper()
	return joinRenderSteps(t, steps, func(step renderStep) (int, string) {
		var out bytes.Buffer
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		code := step.app.Run(ctx, step.args, &out, &out)
		cancel()
		return code, out.String()
	})
}

// joinRenderSteps runs each step with capture, joining each result under a
// "$ ork ARGS" line that also names a non-zero exit, with one blank line
// between steps.
func joinRenderSteps(t *testing.T, steps []renderStep, capture func(renderStep) (int, string)) string {
	t.Helper()
	var b strings.Builder
	for i, step := range steps {
		if i > 0 {
			b.WriteString("\n")
		}
		code, text := capture(step)
		words := make([]string, len(step.args))
		for j, arg := range step.args {
			words[j] = engine.ShellWord(arg)
		}
		fmt.Fprintf(&b, "$ ork %s", strings.Join(words, " "))
		if code != ExitOK {
			fmt.Fprintf(&b, " (exit %d)", code)
		}
		b.WriteString("\n" + text)
	}
	return b.String()
}

// fakeReplyApp answers each daemon method from replies, a JSON text by method,
// or fails it with errs. A method in neither is a test bug and fails loudly. A
// new subcommand is rendered by adding its method and canned reply here.
func fakeReplyApp(replies map[string]string, errs map[string]error) *App {
	return &App{Now: func() time.Time { return time.Date(2026, 11, 25, 12, 0, 0, 0, time.UTC) }, Call: func(_ context.Context, method string, _, result any) error {
		if err := errs[method]; err != nil {
			return err
		}
		reply, ok := replies[method]
		if !ok {
			return fmt.Errorf("fake reply: no reply for method %s", method)
		}
		return json.Unmarshal([]byte(reply), result)
	}}
}

// renderPause is the paused reply of run r1 for a pending kind, with the Next
// the daemon prints for that pause (daemon.PausedNext), so a fixture never shows
// a hint the daemon would not give (S641).
func renderPause(kind, key string) daemon.ShowReply {
	return renderPaused(waitPause(kind, key))
}

// renderQuestion is runQuestion with the Next the daemon prints for a question
// pause; runQuestion in wait_test.go keeps its hand-set hint for the wait tests.
func renderQuestion(id, item, key string) daemon.ShowReply {
	return renderPaused(runQuestion(id, item, key))
}

// renderPaused sets the Next of a paused reply from daemon.PausedNext.
func renderPaused(r daemon.ShowReply) daemon.ShowReply {
	r.Next = daemon.PausedNext(runrec.Record{ID: r.ID, State: runrec.StatePaused, Pending: &runrec.Pending{Kind: r.Pending.Kind, Reason: r.Pending.Reason}})
	return r
}

// renderWaitBlock is the text block of ork wait on one run (S633, adj 629). Each
// step has its own daemon double, because a double serves one list of replies.
func renderWaitBlock(t *testing.T) string {
	question := renderPause("question", "area.topic")
	question.Pending.Ask = &runrec.OwnerQuestion{Title: "Which store should the cache use?"}
	_, questionApp := newWaitFake(t, question)

	shape, shapeApp := newWaitFake(t, waitShow("implement"), renderPause("shape", ""))
	shape.notify = true

	// The run waits for a slot, so its old question is skipped; the wait stops on
	// the new question the run asks once the slot wait is over.
	newQuestion := renderQuestion("r1", "S1", "new.question")
	newQuestion.Pending.Ask = &runrec.OwnerQuestion{Title: "Which store should the cache use now?"}
	slot, slotApp := multiFake(t, map[string][]daemon.ShowReply{
		"r1": {renderQuestion("r1", "S1", "old.question"), newQuestion},
	})
	slot.slotWait = map[string]bool{"r1": true}
	slot.afterRun = func(n int) {
		if n >= 2 {
			slot.mu.Lock()
			delete(slot.slotWait, "r1")
			slot.mu.Unlock()
		}
	}
	return renderSteps(t,
		renderStep{app: questionApp, args: []string{"wait", "r1"}},
		renderStep{app: shapeApp, args: []string{"wait", "r1"}},
		renderStep{app: slotApp, args: []string{"wait", "r1", "--until", "question,stopped,landed"}},
	)
}

// A paused reply a wait fixture builds has the Next that the daemon gives for
// that pending kind: a question pause says ork answer, never ork retry (S641).
func TestRenderWaitPausesUsePausedNext(t *testing.T) {
	for _, tc := range []struct{ kind, want string }{
		{runrec.PendingQuestion, "ork answer r1 TEXT"},
		{runrec.PendingShape, "ork retry r1"},
		{runrec.PendingRounds, "ork retry r1 [--rounds N] or ork stop r1"},
	} {
		t.Run(tc.kind, func(t *testing.T) {
			got := renderPause(tc.kind, "area.topic")
			rec := runrec.Record{ID: "r1", State: runrec.StatePaused, Pending: &runrec.Pending{Kind: tc.kind, Reason: "the reason"}}
			if want := daemon.PausedNext(rec); got.Next != want || got.Next != tc.want {
				t.Errorf("%s pause Next is %q, daemon.PausedNext gives %q, want %q", tc.kind, got.Next, want, tc.want)
			}
			if got.Pending == nil || got.Pending.Kind != tc.kind {
				t.Errorf("pause pending %+v, want kind %s", got.Pending, tc.kind)
			}
		})
	}
	// The question replies of the wait-block slot step and of wait-lines carry
	// the daemon's hint too, for any run ID.
	for _, id := range []string{"r1", "r2"} {
		got := renderQuestion(id, "S1", "cache.store")
		rec := runrec.Record{ID: id, State: runrec.StatePaused, Pending: &runrec.Pending{Kind: runrec.PendingQuestion}}
		if want := daemon.PausedNext(rec); got.Next != want || got.Next != "ork answer "+id+" TEXT" {
			t.Errorf("question reply for %s has Next %q, daemon.PausedNext gives %q", id, got.Next, want)
		}
		if got.Pending == nil || got.Pending.Key != "cache.store" || got.Item != "S1" {
			t.Errorf("question reply for %s lost its key or item: %+v", id, got)
		}
	}
	// The fixtures build their question replies with renderQuestion: the only
	// call to runQuestion in this file is the one inside it, and no reply is
	// hand-set. The needle is split so this test does not count itself.
	src, err := os.ReadFile("render_test.go")
	if err != nil {
		t.Fatal(err)
	}
	if n := strings.Count(string(src), "runQuestion"+"("); n != 1 {
		t.Errorf("render_test.go has %d calls to runQuestion; fixtures must use renderQuestion, so their Next comes from daemon.PausedNext", n)
	}
	// The wait-block fixture shows the question pause's own hint, once.
	text := renderWaitBlock(t)
	if !strings.Contains(text, "ork answer r1 TEXT") {
		t.Errorf("wait-block lacks the question pause's next hint:\n%s", text)
	}
}

// renderWaitLines is ork wait on several runs: one line for each run (S633,
// adj 629).
func renderWaitLines(t *testing.T) string {
	_, changedApp := multiFake(t, map[string][]daemon.ShowReply{
		"r1": {runShow("r1", "S1", "implement"), runLanded("r1", "S1")},
		"r2": {runShow("r2", "S2", "implement"), runApproval("r2", "S2")},
	})
	_, questionApp := multiFake(t, map[string][]daemon.ShowReply{
		"r1": {runShow("r1", "S1", "implement"), runLanded("r1", "S1")},
		"r2": {runShow("r2", "S2", "implement"), renderQuestion("r2", "S2", "cache.store")},
	})
	return renderSteps(t,
		renderStep{app: changedApp, args: []string{"wait", "r1", "r2", "--until", "landed,awaiting-approval"}},
		renderStep{app: questionApp, args: []string{"wait", "r1", "r2", "--until", "landed"}},
	)
}

// renderWaitStop is what ork wait prints when it stops with no state to show:
// a stage end, a timeout and the nothing-active messages (S633, adj 629).
func renderWaitStop(t *testing.T) string {
	_, stageApp := multiFake(t, map[string][]daemon.ShowReply{"r1": {stageReply(false, ""), stageReply(true, "clean")}})
	_, timeoutApp := newWaitFake(t, waitShow("implement"))
	_, committedApp := newWaitFake(t, waitShow("committed"))
	unknown, unknownApp := newWaitFake(t, waitShow("implement"))
	unknown.notFound = true
	idle, idleApp := newWaitFake(t, waitShow("implement"))
	idle.runs = map[string][]string{"p": {"r1:committed", "r2:stopped"}}
	_, finalApp := multiFake(t, map[string][]daemon.ShowReply{
		"r1": {runShow("r1", "S1", "stopped")},
		"r2": {runLanded("r2", "S2")},
	})
	return renderSteps(t,
		renderStep{app: stageApp, args: []string{"wait", "r1", "--stage"}},
		renderStep{app: timeoutApp, args: []string{"wait", "r1", "--timeout", "50ms"}},
		renderStep{app: committedApp, args: []string{"wait", "r1"}},
		renderStep{app: unknownApp, args: []string{"wait", "r9"}},
		renderStep{app: idleApp, args: []string{"wait"}},
		renderStep{app: finalApp, args: []string{"wait", "r1", "r2", "--until", "awaiting-approval"}},
	)
}

// renderWaitWake shows two wake ticks around the wait, with the run paused
// in the after tick (S803, S822, adj 865).
func renderWaitWake(t *testing.T) string {
	f, app := newWaitFake(t, waitShow("paused"))
	f.detail = map[string][]waitStatusRun{"p": {{ID: "r1", Item: "S1", State: "implement"}}}
	f.detailAfter = map[string][]waitStatusRun{"p": {{ID: "r1", Item: "S1", State: "paused"}}}
	return renderSteps(t, renderStep{app: app, args: []string{"wait", "--project", "p", "--wake", "--until", "paused"}})
}

func TestRenderWaitWakeShowsTheTick(t *testing.T) {
	text := renderWaitWake(t)
	for _, want := range []string{"wake p", "push: off", "tracking: off", "  r1 S1 implement", "r1 paused\n\nwake p"} {
		if !strings.Contains(text, want) {
			t.Errorf("wait-wake lacks %q:\n%s", want, text)
		}
	}
	_, after, _ := strings.Cut(text, "r1 paused\n")
	if !strings.Contains(after, "  r1 S1 paused") || strings.Contains(after, "  r1 S1 implement") {
		t.Errorf("after tick does not show the paused run:\n%s", after)
	}
}

func renderProjectsSet(t *testing.T) string {
	bell := false
	updated := daemon.SetProjectResult{
		Project: registry.Project{Name: "demo", Path: "/home/jon/code/squalor-xyz/demo", Push: true, Bell: &bell, Cap: 3, UIDoc: "docs/ui.md",
			UIPassSkills: []string{"frontend-design", "ux-review"},
			Permissions:  map[string]registry.Permission{"implementer": {Allow: []string{"Bash(go test*)", "Bash(go vet*)", "Bash(gofmt *)"}}}},
		Added:         map[string][]string{"implementer": {"Bash(gofmt *)"}},
		AlreadyListed: map[string][]string{"implementer": {"Bash(go vet*)"}},
	}
	cleared := daemon.SetProjectResult{Project: registry.Project{Name: "demo", Path: "/home/jon/code/squalor-xyz/demo"}}
	envLines := []string{"Go 1.27", "Shell: zsh"}
	refBundle := []string{"/home/jon/code/squalor-xyz/slicer/src/slicer/errors.py", "/home/jon/code/squalor-xyz/slicer/src/slicer/cli_track.py"}
	lists := daemon.SetProjectResult{Project: registry.Project{Name: "demo", Path: "/home/jon/code/squalor-xyz/demo", EnvironmentLines: envLines, RefBundle: refBundle}}
	reply := func(r daemon.SetProjectResult) *App {
		b, _ := json.Marshal(r)
		return fakeReplyApp(map[string]string{daemon.MethodProjectsSet: string(b)}, nil)
	}
	return renderSteps(t,
		renderStep{reply(updated), []string{"projects", "set", "demo", "--push", "on", "--bell", "off", "--cap", "3", "--ui-doc", "docs/ui.md", "--ui-pass-skills", "frontend-design,ux-review", "--preset", "go", "--allow", "implementer=Bash(gofmt *)"}},
		renderStep{reply(cleared), []string{"projects", "set", "demo", "--dry-run", "--ui-doc", "", "--ui-pass-skills", "", "--cap", "0"}},
		renderStep{reply(cleared), []string{"projects", "set", "demo", "--unset-vendor-env", "codex:K"}},
		renderStep{reply(lists), []string{"projects", "set", "demo", "--env-line", envLines[0], "--env-line", envLines[1], "--ref-bundle", refBundle[0], "--ref-bundle", refBundle[1]}},
	)
}

func renderProjectsSetFields(t *testing.T) string {
	autoLand := false
	updated := daemon.SetProjectResult{Project: registry.Project{
		Name: "demo", Path: "/home/jon/code/squalor-xyz/demo",
		NotifyCommand: "ntfy-send", WakeCommit: true, FileLater: true, WakeRefile: true, Muted: true,
		AutoLand: &autoLand, AutoAnswer: true, AutoAnswerRoutine: true, AutoRebuild: true,
		HelpCommand: "make help", ReportArtifact: "123e4567-e89b-12d3-a456-426614174000", ReviewerScripts: []string{"check.py"},
		SpecCheckRows: []string{"r16", "r24"}, FeedbackFor: []string{"slicer", "some-cli"}, UIPassRows: []string{"r36", "r14"},
		WorktreePattern: ".worktrees/{id_lower}", BranchPattern: "{id_lower}", CheckCommand: "make test",
		BuildCommand: "make build", RoundCheckCommand: "make fast", ContractProbe: "make contract",
		SlicerCheckCommand: "make slicer-check", CheckMinutes: 9,
		Budgets: registry.Budgets{Minutes: 30, Tokens: 5000}, SpecAheadBuffer: 3,
		LocalTrial:  &registry.LocalTrial{Size: "S", Runs: 3},
		Permissions: map[string]registry.Permission{"reviewer": {Preset: "read-only"}},
		VendorEnv:   map[string]map[string]string{"codex": {"K": "example"}},
	}}
	b, _ := json.Marshal(updated)
	app := fakeReplyApp(map[string]string{daemon.MethodProjectsSet: string(b)}, nil)
	return renderSteps(t,
		renderStep{app, []string{"projects", "set", "demo", "--notify", "ntfy-send", "--wake-commit", "on", "--file-later", "on", "--wake-refile", "on", "--mute", "on", "--auto-land", "off", "--auto-answer", "on", "--auto-answer-routine", "on", "--auto-rebuild", "on"}},
		renderStep{app, []string{"projects", "set", "demo", "--help-command", "make help", "--report-artifact", "123e4567-e89b-12d3-a456-426614174000", "--reviewer-scripts", "check.py", "--spec-check-rows", "r16,r24", "--feedback-for", "slicer,some-cli", "--ui-pass-rows", "r36,r14"}},
		renderStep{app, []string{"projects", "set", "demo", "--worktree-pattern", ".worktrees/{id_lower}", "--branch-pattern", "{id_lower}", "--check", "make test", "--build", "make build", "--round-check", "make fast", "--contract-probe", "make contract", "--slicer-check", "make slicer-check", "--check-minutes", "9"}},
		renderStep{app, []string{"projects", "set", "demo", "--budget-minutes", "30", "--budget-tokens", "5000", "--spec-ahead-buffer", "3", "--local-trial", "S:3"}},
		renderStep{app, []string{"projects", "set", "demo", "--permission", "reviewer=read-only", "--vendor-env", "codex:K=example"}},
	)
}

// renderProjectsShow is ork projects show of a project with environment lines,
// a ref bundle, an allow list and a preset permission, and a vendor_env key
// whose value the text never prints (S1431).
func renderProjectsShow(t *testing.T) string {
	reply, err := json.Marshal(daemon.ProjectsShowResult{
		Project: registry.Project{
			Name: "demo", Path: "/home/jon/code/squalor-xyz/demo", Adj: true, CheckCommand: "go test ./...",
			EnvironmentLines: []string{"Go 1.27", "Shell: zsh"},
			RefBundle:        []string{"/home/jon/code/squalor-xyz/slicer/src/slicer/errors.py", "/home/jon/code/squalor-xyz/slicer/src/slicer/cli_track.py"},
			Permissions: map[string]registry.Permission{
				"implementer": {Allow: []string{"Bash(go test*)"}},
				"reviewer":    {Preset: "read-only"},
			},
			VendorEnv: map[string]map[string]string{"claude": {"ANTHROPIC_BASE_URL": showSecret}},
		},
		Global: showFixture.Global,
		Slicer: daemon.ShowSlicer{Config: json.RawMessage(`{"implement_finish":"done"}`), Errors: []daemon.PartError{}},
		Adj:    daemon.ShowAdj{Enabled: true, ConfigFile: true},
	})
	if err != nil {
		t.Fatal(err)
	}
	app := fakeReplyApp(map[string]string{daemon.MethodProjectsShow: string(reply)}, nil)
	return renderSteps(t, renderStep{app, []string{"projects", "show", "demo"}})
}

// renderSpecDraft is ork spec draft in its default mode (S743, adj 763): it
// prints each section and asks y or n for each one it can apply. The harness
// echoes each typed answer after its prompt (echoReader), as a terminal does, so
// a prompt reads "Apply Why? [y/N] y" and its result is on the next line; the
// command itself does not echo. Three steps: the prompts (Why and Check
// approved, Implement skipped), the --answer notices, and the refusal with no
// terminal.
func renderSpecDraft(t *testing.T) string {
	replies := func(draft string) map[string]string {
		return map[string]string{
			daemon.MethodSpecDraft:      draft,
			daemon.MethodSpecDraftApply: `{"item":"S1","applied":["Why"]}`,
		}
	}
	terminal := func(draft, answers string) *App {
		app := fakeReplyApp(replies(draft), nil)
		app.Input = newEchoReader(answers)
		app.Terminal = func() bool { return true }
		return app
	}
	noTerminal := fakeReplyApp(replies(draftThreeSections), nil)
	noTerminal.Input = strings.NewReader("")
	noTerminal.Terminal = func() bool { return false }
	return renderSteps(t,
		renderStep{terminal(draftThreeSections, "y\nn\ny\n"), []string{"spec", "draft", "ork", "S1"}},
		renderStep{terminal(draftAnsweredTwo, "n\n"), []string{"spec", "draft", "ork", "S1", "--answer", "cache.store=memory"}},
		renderStep{noTerminal, []string{"spec", "draft", "ork", "S1"}},
	)
}

// renderSpecDraftApply is ork spec draft --apply (S743, adj 763): the caller's
// flag is the approval, so no step asks. Seven steps: the sections applied, a
// draft with nothing to apply, a daemon refusal, the --json usage error,
// --apply --check (S808), and --apply --check for two ids, first with S2 held
// on a finding, then with a question on S1 (S847). The nothing-to-apply step
// has no apply reply, so an apply call fails the step.
func renderSpecDraftApply(t *testing.T) string {
	noTerminal := func(replies map[string]string, errs map[string]error) *App {
		app := fakeReplyApp(replies, errs)
		app.Terminal = func() bool { return false }
		return app
	}
	const nothingToApply = `{"item":"S1","sections":[
{"name":"Files","current":"- a.go","text":"- b.go","problems":["b.go is not in the checkout"]},
{"name":"Failing tests","unchanged":true,"current":"- TestA: a."}]}`
	args := []string{"spec", "draft", "ork", "S1", "--apply"}
	const whyS2 = `{"item":"S2","sections":[
{"name":"Why","current":"Old.","text":"New.","command":"slicer edit S2 --section Why --text 'New.' --render"}]}`
	twoIDs := []string{"spec", "draft", "ork", "S1", "S2", "--apply", "--check"}
	heldApp, _ := draftManyApp(t,
		map[string]string{"S1": strings.Replace(draftThreeSections, ",\n\"owner_needed\":\"Question: Which store?\"", "", 1), "S2": whyS2},
		map[string]string{
			"S1": `{"items":[{"item":"S1","ready":true}]}`,
			"S2": `{"items":[{"item":"S2","ready":false,"findings":["the Check section names no command"]}]}`,
		}, nil, nil)
	questionApp, _ := draftManyApp(t,
		map[string]string{"S1": draftThreeSections, "S2": whyS2},
		map[string]string{"S2": `{"items":[{"item":"S2","ready":true}]}`}, nil, nil)
	return renderSteps(t,
		renderStep{noTerminal(map[string]string{
			daemon.MethodSpecDraft:      draftThreeSections,
			daemon.MethodSpecDraftApply: `{"item":"S1","applied":["Why","Implement","Check"]}`,
		}, nil), args},
		renderStep{noTerminal(map[string]string{daemon.MethodSpecDraft: nothingToApply}, nil), args},
		renderStep{noTerminal(map[string]string{daemon.MethodSpecDraft: draftThreeSections},
			map[string]error{daemon.MethodSpecDraftApply: &ipc.Error{Code: daemon.CodeRefused, Message: "spec changed since the draft"}}), args},
		renderStep{noTerminal(map[string]string{daemon.MethodSpecDraft: draftThreeSections}, nil), append(slices.Clone(args), "--json")},
		renderStep{noTerminal(map[string]string{
			daemon.MethodSpecDraft:      strings.Replace(draftThreeSections, ",\n\"owner_needed\":\"Question: Which store?\"", "", 1),
			daemon.MethodSpecDraftApply: `{"item":"S1","applied":["Why","Implement","Check"]}`,
			daemon.MethodSpecCheck:      `{"items":[{"item":"S1","ready":true}]}`,
		}, nil), []string{"spec", "draft", "ork", "S1", "--apply", "--check"}},
		renderStep{heldApp, twoIDs},
		renderStep{questionApp, twoIDs},
	)
}

func renderFeedback(t *testing.T) string {
	args := []string{"feedback", "ork", "--tool", "slicer", "--kind", "friction", "--proposal", "Print the id", "--evidence", "ran it twice", "--by", "Jon"}
	replies := []string{
		`{"key":"k","project":"slicer","staged":true}`,
		`{"key":"k","project":"slicer","filed":"S190"}`,
		`{"key":"k","project":"slicer","asked":12}`,
	}
	var steps []renderStep
	for _, reply := range replies {
		steps = append(steps, renderStep{fakeReplyApp(map[string]string{daemon.MethodFeedbackFile: reply}, nil), args})
	}
	// S2098: the inbox lists the staged entry; the owner accepts it at a terminal
	// with y (the answer is echoed, as a terminal does); a delegate merges and drops.
	inbox := `{"entries":[{"key":"k","tool":"slicer","kind":"friction","proposal":"Print the id","project":"slicer","sources":1,"runs":1}]}`
	accepted := fakeReplyApp(map[string]string{
		daemon.MethodFeedbackInbox:  inbox,
		daemon.MethodFeedbackAccept: `{"key":"k","project":"slicer","outcome":"filed","id":"S190"}`,
	}, nil)
	echo := newEchoReader("y\n")
	echo.toStderr = true
	accepted.Input = echo
	accepted.Terminal = func() bool { return true }
	steps = append(steps,
		renderStep{fakeReplyApp(map[string]string{daemon.MethodFeedbackInbox: inbox}, nil), []string{"feedback", "inbox"}},
		renderStep{accepted, []string{"feedback", "accept", "k"}},
		renderStep{fakeReplyApp(map[string]string{daemon.MethodFeedbackMerge: `{"into":"j"}`}, nil), []string{"feedback", "merge", "k", "j"}},
		renderStep{fakeReplyApp(map[string]string{daemon.MethodFeedbackDrop: `{"key":"k"}`}, nil), []string{"feedback", "drop", "k"}},
	)
	// S1823: ork feedback consolidate lists the groups, and --apply confirms one.
	const group = `{"keeper":{"id":"S41","title":"Print the id"},"duplicates":[{"id":"S42","title":"Print the id twice"},{"id":"S43","title":"Print it once more"}]}`
	listed := `{"project":"ork","groups":[` + group + `],"applied":false}`
	applied := `{"project":"ork","groups":[` + group + `],"applied":true}`
	steps = append(steps,
		renderStep{fakeReplyApp(map[string]string{daemon.MethodFeedbackConsolidate: listed}, nil), []string{"feedback", "consolidate", "ork"}},
		renderStep{fakeReplyApp(map[string]string{daemon.MethodFeedbackConsolidate: applied}, nil), []string{"feedback", "consolidate", "ork", "--apply", "S41"}},
	)
	return renderSteps(t, steps...)
}

// renderDismiss shows ork dismiss on a stopped run whose branch has unmerged
// commits, which the daemon keeps, and with --force, which deletes it (S1857).
// The daemon replies are canned, so no render depends on git or the clock.
func renderDismiss(t *testing.T) string {
	const run = `{"id":"r1","project":"demo","item":"S1","state":"stopped","branch":"ork-r1"`
	kept := run + `,"message":"branch ork-r1 has unmerged commits; ork dismiss r1 --force deletes it"}`
	deleted := run + `,"message":"deleted branch ork-r1 at 3f2a9c81d0b4e7a65c1f0d2b8e9a7c6d5f4e3b21"}`
	return renderSteps(t,
		renderStep{fakeReplyApp(map[string]string{daemon.MethodRunDismiss: kept}, nil), []string{"dismiss", "r1"}},
		renderStep{fakeReplyApp(map[string]string{daemon.MethodRunDismiss: deleted}, nil), []string{"dismiss", "r1", "--force"}},
	)
}

// renderRetryLocalChain shows ork retry --implementer with a chain of only local
// rows, which warns that a local failure has no cloud row to fall back to, and
// with a cloud row, which does not warn (S1857).
func renderRetryLocalChain(t *testing.T) string {
	const queued = `{"id":"r1","project":"demo","item":"S1","state":"queued","branch":"S1"}`
	return renderSteps(t,
		renderStep{fakeReplyApp(map[string]string{daemon.MethodRunRetry: queued}, nil), []string{"retry", "r1", "--implementer", "claude-local:sonnet:high"}},
		renderStep{fakeReplyApp(map[string]string{daemon.MethodRunRetry: queued}, nil), []string{"retry", "r1", "--implementer", "claude:sonnet:high"}},
	)
}

// renderStatsFriction is ork stats --friction (S768, adj 781): the report of the
// fixed friction result of stats_test.go, then the empty report. Each app has its
// own params record, as frictionApp needs one.
func renderStatsFriction(t *testing.T) string {
	args := []string{"stats", "p", "--friction"}
	var gotReport, gotEmpty daemon.FrictionParams
	report := frictionApp(t, frictionFixture(), &gotReport)
	empty := frictionApp(t, frictionResult("p", ""), &gotEmpty)
	return renderSteps(t, renderStep{report, args}, renderStep{empty, args})
}

// renderStatsUsage shows the usage report and its empty report (S901, adj 872).
func renderStatsUsage(t *testing.T) string {
	args := []string{"stats", "p", "--usage"}
	var gotReport, gotEmpty daemon.UsageParams
	report := usageApp(t, usageFixture(), &gotReport)
	empty := usageApp(t, daemon.UsageResult{Project: "p"}, &gotEmpty)
	return renderSteps(t, renderStep{report, args}, renderStep{empty, args})
}

func renderStatsScore(t *testing.T) string {
	args := []string{"stats", "p", "--score"}
	var reportParams, emptyParams daemon.ScoreParams
	report := scoreApp(t, scoreFixture(), &reportParams)
	empty := scoreApp(t, daemon.ScoreResult{Project: "p"}, &emptyParams)
	return renderSteps(t, renderStep{report, args}, renderStep{empty, args})
}

func renderStatsTrial(t *testing.T) string {
	args := []string{"stats", "p", "--trial"}
	ctx := 4500.0
	report := trialApp(t, daemon.TrialResult{Project: "p", Size: "M", Runs: 3, Left: 1, Active: true, Attempts: []daemon.TrialRun{
		{Run: "r1", Item: "S1", Size: "M", State: "committed", Vendor: "claude-local", Model: "qwen", Landed: "yes", FirstPass: true, Minutes: 10, Tokens: 100, Context: 5000, Restarts: 1},
		{Run: "r2", Item: "S2", Size: "M", State: "committed", Vendor: "claude-local", Model: "qwen", Landed: "yes", FirstPass: false, FixRounds: 2, FixFindings: 2, EscalatedTo: "haiku", Minutes: 20, Tokens: 200, Context: 4000},
		{Run: "r3", Item: "S3", Size: "M", State: "paused", Vendor: "claude-local", Model: "qwen", Landed: "open", Minutes: 5, Tokens: 50, Context: 3000},
	}, Groups: []daemon.TrialGroup{
		{Kind: "trial", Size: "M", Tries: 2, Landed: 2, First: 1, FixRounds: 1.0, FixFindings: 1.0, Escalated: 1, Minutes: 15, Tokens: 150, Context: &ctx},
		{Kind: "haiku", Size: "M", Tries: 1, Landed: 1, First: 1, Minutes: 15, Tokens: 300},
	}}, &daemon.TrialParams{})
	empty := trialApp(t, daemon.TrialResult{Project: "p"}, &daemon.TrialParams{})
	return renderSteps(t, renderStep{report, args}, renderStep{empty, args})
}

// renderReportHTML renders the written report page (S1033, adj 913) through
// ork dashboard --project p --html (S1103).
func renderReportHTML(t *testing.T) string {
	t.Helper()
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	app := reportApp(t, "")
	dir := t.TempDir()
	code, _, stderr := run(t, app, "dashboard", "--project", "p", "--html", "--out", dir)
	if code != 0 || stderr != "" {
		t.Fatalf("report HTML: exit %d, stderr %q", code, stderr)
	}
	page, err := os.ReadFile(filepath.Join(dir, "relay-report.html"))
	if err != nil {
		t.Fatal(err)
	}
	return string(page)
}

// renderReportLive renders the page ork dashboard --project p serves (S1033,
// adj 913, S1103), built as the report server builds it.
func renderReportLive(t *testing.T) string {
	t.Helper()
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	app := reportApp(t, "")
	report := func(ctx context.Context) (relayreport.Report, error) {
		return app.buildReport(ctx, "p", "/projects/stats", "", "", io.Discard)
	}
	snapshot := func(context.Context) (source.Snapshot, error) {
		return reportLiveSnapshot(), nil
	}
	_, page, err := serveBuild(context.Background(), report, snapshot, reportClock)
	if err != nil {
		t.Fatal(err)
	}
	return string(page)
}

// dashboardScriptNote is the line that stands for the inlined dashboard.js in
// the dashboard-html and dashboard-live fixtures (S1766).
const dashboardScriptNote = "is inlined here; read internal/relayreport/dashboard.js"

// requireDashboardScriptNamed fails when a dashboard fixture text still holds the
// script or is not under the 64 KiB render cap (S1766).
func requireDashboardScriptNamed(t *testing.T, name, text string) {
	t.Helper()
	if !strings.Contains(text, dashboardScriptNote) {
		t.Errorf("%s does not hold the %q line", name, dashboardScriptNote)
	}
	if len(text) >= 64<<10 {
		t.Errorf("%s is %d bytes, want under 65,536", name, len(text))
	}
}

// renderDashboardPageNamed renders the dashboard page like renderDashboardPage,
// with the text of internal/relayreport/dashboard.js replaced by one line that
// names the file, so the fixture fits the 64 KiB render cap (S1766).
func renderDashboardPageNamed(t *testing.T, live bool) string {
	t.Helper()
	page := renderDashboardPage(t, live)
	// Render subprocesses run outside the package directory, so the path comes
	// from this file, not the working directory.
	_, file, _, _ := runtime.Caller(0)
	script, err := os.ReadFile(filepath.Join(filepath.Dir(file), "..", "relayreport", "dashboard.js"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(page, string(script)) {
		t.Fatal("the dashboard page does not hold the text of internal/relayreport/dashboard.js")
	}
	line := fmt.Sprintf("// dashboard.js (%d bytes) %s", len(script), dashboardScriptNote)
	return strings.Replace(page, string(script), line, 1)
}

// renderDashboardPage renders the all-projects dashboard page (S1100) through
// ork dashboard (S1101) for a fixed daemon status at reportClock: alpha over
// its cap of 2, with a stale run, a paused run whose wait is over 140 runes and
// a decision whose title is over 80 runes, beta with no cap, one landing and
// one held slice, and an idle gamma; the global cap is 4. The static page is
// the one ork dashboard --html --out DIR writes; live picks the served page,
// one build of the server. flags are added to the --html command: --static is
// the page of relayreport.DashboardStaticPage (S1496).
func renderDashboardPage(t *testing.T, live bool, flags ...string) string {
	t.Helper()
	ago := func(minutes int) time.Time { return reportClock.Add(-time.Duration(minutes) * time.Minute) }
	status := daemon.StatusResult{BuildID: "dev", Projects: []daemon.ProjectStatus{
		{Name: "alpha", Path: "/projects/alpha", NeedsYou: 2, EngineRuns: []daemon.EngineRun{
			{ID: "r1", Item: "S1", State: runrec.StateImplement, CreatedAt: ago(60), UpdatedAt: ago(4),
				Roles: []source.EngineRole{{Role: "implementer", Round: 1, Vendor: "codex", Model: "gpt-5", StartedAt: ago(4)}}},
			{ID: "r2", Item: "S2", State: runrec.StateReview, CreatedAt: ago(120), UpdatedAt: ago(41),
				Roles: []source.EngineRole{{Role: "reviewer", Round: 1, Vendor: "claude", Model: "opus", StartedAt: ago(41)}}},
			{ID: "r3", Item: "S3", State: runrec.StateGate, CreatedAt: ago(30), UpdatedAt: ago(2)},
			{ID: "r4", Item: "S4", State: runrec.StatePaused, CreatedAt: ago(200), UpdatedAt: ago(15),
				Wait: "checks red after merging main: go test ./internal/relayreport failed in TestBuildDashboardLandedHours, and the fix round waits for the implementer row that is out until the vendor is back"},
			{ID: "r5", Item: "S5", State: runrec.StateCommitted, CreatedAt: ago(240), UpdatedAt: ago(90)},
			{ID: "r6", Item: "S6", State: runrec.StateCommitted, CreatedAt: ago(600), UpdatedAt: ago(500)},
		}, Open: []daemon.OpenRecord{{ID: 12, Key: "dashboard.layout", Title: "Which sections does the all-projects dashboard show, and in which order?"}}},
		{Name: "beta", Path: "/projects/beta", NeedsYou: 1, EngineRuns: []daemon.EngineRun{
			{ID: "r8", Item: "S8", State: runrec.StateCommitted, CreatedAt: ago(60), UpdatedAt: ago(20)},
		}, Held: []daemon.HeldItem{{ID: "S9", Title: "Edit launcher"}}},
		{Name: "gamma", Path: "/projects/gamma"},
	}, VendorsOut: []daemon.VendorOut{{Vendor: "grok", Reason: "rate limit", Since: ago(20)}},
		Slots: &daemon.SlotUse{CloudUsed: 3, CloudCap: 4, LocalUsed: 1, LocalCap: 2}}
	app, state := dashboardApp(t, status, 4,
		registry.Project{Name: "alpha", Path: "/projects/alpha", Cap: 2},
		registry.Project{Name: "beta", Path: "/projects/beta"},
		registry.Project{Name: "gamma", Path: "/projects/gamma"})
	// The run records of the vendor rows (S1102): alpha's codex gpt-5
	// implementer fails twice and then exits ok (one failure window), claude
	// opus and sonnet reviewers exit ok; codex reports no cost.
	role := func(r, vendor, model, exit string, endedAgo, tokens int, cost float64) runrec.RoleRecord {
		return runrec.RoleRecord{Role: r, Round: 1, Vendor: vendor, Model: model, Exit: exit, StartedAt: ago(endedAgo + 12), EndedAt: ago(endedAgo), Tokens: tokens, CostUSD: cost}
	}
	// Create stamps a record's times from the store clock, so the clock is set
	// to each record's UpdatedAt and the page text stays the same on every run.
	var stamp time.Time
	store := runrec.Store{Dir: filepath.Join(state, "ork", "runs"), Now: func() time.Time { return stamp }}
	// The history records (S1207, S1208), in the shapes of
	// dashboardHistoryFixture: alpha's r5 lands after a claude sonnet
	// implementer, a review and a grok gate, and beta's r8 landed with no roles.
	for _, rec := range []runrec.Record{
		{ID: "a1", Project: "alpha", UpdatedAt: ago(45), Roles: []runrec.RoleRecord{role("implementer", "codex", "gpt-5", "error", 180, 0, 0), role("implementer", "codex", "gpt-5", "lost", 165, 0, 0),
			role("implementer", "codex", "gpt-5", "ok", 60, 1200, 0), role("reviewer", "claude", "sonnet", "ok", 45, 300, 0.4)}},
		{ID: "b1", Project: "beta", UpdatedAt: ago(30), Roles: []runrec.RoleRecord{role("reviewer", "claude", "opus", "ok", 30, 800, 1.25)}},
		{ID: "r5", Project: "alpha", Item: "S5", State: runrec.StateCommitted, UpdatedAt: ago(90), Roles: []runrec.RoleRecord{
			role("implementer", "claude", "sonnet", "ok", 150, 900, 0.3), role("reviewer", "claude", "sonnet", "ok", 120, 200, 0.1), role("gate", "grok", "grok-4", "ok", 95, 0, 0)}},
		{ID: "r8", Project: "beta", Item: "S8", State: runrec.StateCommitted, UpdatedAt: ago(20)},
	} {
		stamp = rec.UpdatedAt
		if _, err := store.Create(rec); err != nil {
			t.Fatal(err)
		}
	}
	if live {
		_, page, err := app.dashboardBuild(context.Background(), io.Discard)
		if err != nil {
			t.Fatal(err)
		}
		return string(page)
	}
	return writeDashboardPage(t, app, flags...)
}

// writeDashboardPage returns the page ork dashboard --html --out writes for app.
func writeDashboardPage(t *testing.T, app *App, flags ...string) string {
	t.Helper()
	dir := t.TempDir()
	renderOK(t, app, append([]string{"dashboard", "--html", "--out", dir}, flags...)...)
	page, err := os.ReadFile(filepath.Join(dir, "dashboard.html"))
	if err != nil {
		t.Fatal(err)
	}
	return string(page)
}

// renderDashboardPartialPage is the page ork dashboard --html writes with no
// daemon (S1188, adj 944), set up as TestDashboardWithoutDaemonIsPartial does.
func renderDashboardPartialPage(t *testing.T) string {
	t.Helper()
	app, state := dashboardApp(t, dashboardTestStatus(), 0)
	app.Call = nil
	app.Start = nil
	// The page names the socket that does not answer, so the path is fixed.
	app.Socket = "/projects/none.sock"
	renderOK(t, app, "dashboard", "--html")
	page, err := os.ReadFile(filepath.Join(state, "ork", "reports", "all", "dashboard.html"))
	if err != nil {
		t.Fatal(err)
	}
	return string(page)
}

// renderDashboardEmptyPage is the dashboard page of the projects alpha and beta
// with no runs, open records, held items or spec questions (S1188, adj 967).
// Both have a cap: the page only counts an idle project that has none.
func renderDashboardEmptyPage(t *testing.T) string {
	t.Helper()
	app, _ := dashboardApp(t, daemon.StatusResult{BuildID: "dev", Projects: []daemon.ProjectStatus{
		{Name: "alpha", Path: "/projects/alpha"},
		{Name: "beta", Path: "/projects/beta"},
	}}, 0,
		registry.Project{Name: "alpha", Path: "/projects/alpha", Cap: 2},
		registry.Project{Name: "beta", Path: "/projects/beta", Cap: 1})
	return writeDashboardPage(t, app)
}

// renderDashboardRunDetail is the run detail panel of the dashboard page as
// text (S1352): the Steps table and the Timeline of one landed run r5, built
// from the dashboard rows at reportClock. It has four steps (an implementer, a
// reviewer, an implementer of round 2 after a gap, and a gate) and a short wait
// before the run's update.
func renderDashboardRunDetail() string {
	ago := func(minutes int) time.Time { return reportClock.Add(-time.Duration(minutes) * time.Minute) }
	step := func(role string, round int, vendor, model string, from, to, tokens int, cost float64) runrec.RoleRecord {
		return runrec.RoleRecord{Role: role, Round: round, Vendor: vendor, Model: model, Exit: "ok", StartedAt: ago(from), EndedAt: ago(to), Tokens: tokens, CostUSD: cost}
	}
	report := relayreport.BuildDashboard(relayreport.DashboardInput{
		Projects: []relayreport.DashboardProject{{Name: "alpha"}},
		Records: []runrec.Record{{ID: "r5", Project: "alpha", Item: "S5", State: runrec.StateCommitted, CreatedAt: ago(120), UpdatedAt: ago(20), Roles: []runrec.RoleRecord{
			step("implementer", 1, "claude", "sonnet", 110, 70, 41200, 1.18),
			step("reviewer", 1, "claude", "opus", 70, 60, 9800, 0.62),
			step("implementer", 2, "claude", "sonnet", 45, 30, 18300, 0.52),
			step("gate", 1, "grok", "grok-4", 30, 26, 0, 0),
		}}},
	}, reportClock)
	return relayreport.RunDetailText(report, "r5")
}

// reportLiveSnapshot supplies every live row kind (S1033, adj 913).
func reportLiveSnapshot() source.Snapshot {
	ago := func(minutes int) time.Time { return reportClock.Add(-time.Duration(minutes) * time.Minute) }
	return source.Snapshot{
		Items: source.Result[[]slicercli.Item]{Value: []slicercli.Item{
			{ID: "S1", Title: "Show the stuck runs, the running roles, the open decisions and the vendors out on the served relay report page"},
			{ID: "S2", Title: "Fix the red checks"},
			{ID: "S3", Title: "Approve the diff"},
			{ID: "S4", Title: "Flagged slice", Fields: slicercli.Fields{Flags: []string{"needs-owner"}}},
		}},
		EngineRuns: []source.EngineRun{
			{ID: "r1", Item: "S1", State: runrec.StateImplement, CreatedAt: ago(40), Roles: []source.EngineRole{{Role: "implementer", Round: 1, Vendor: "claude", Model: "opus", StartedAt: ago(39)}}},
			{ID: "r2", Item: "S2", State: runrec.StatePaused, CreatedAt: ago(70), WaitStartedAt: ago(15), Wait: "checks red after merging main: go test ./internal/relayreport failed in TestLiveStuckRowsSayWhoTheyWaitOn, and the fix round waits for the implementer row that is out until the vendor is back; next: ork retry r2"},
			{ID: "r3", Item: "S3", State: runrec.StateAwaitingApproval, CreatedAt: ago(30), WaitStartedAt: ago(5), Wait: "approve the diff"},
		},
		Open: source.Result[[]adjcli.Record]{Value: []adjcli.Record{
			{ID: 7, Key: "stats.x", Title: "Which stat?", Recommendation: &adjcli.Recommendation{Label: "keep"}, Refs: []string{"S1"}},
			{ID: 8, Key: "tool-feedback.ork.a", Title: "Feedback"},
		}},
		VendorsOut: []source.VendorOut{{Vendor: "grok", Reason: "rate limit", Since: ago(20)}},
	}
}

func TestRenderStatsScoreFixture(t *testing.T) {
	steps := renderStepTexts(t, "stats-score", 2)
	for _, step := range steps {
		if header, _, _ := strings.Cut(step, "\n"); header != "stats p --score" {
			t.Fatalf("step header %q", header)
		}
	}
	requireRender(t, "report", steps[0], false, "implementer score: 3 attempts", "claude-local")
	if _, body, _ := strings.Cut(steps[1], "\n"); body != "no implementer attempts recorded\n" {
		t.Fatalf("empty step %q", body)
	}
}

func TestRenderStatsTrialFixture(t *testing.T) {
	steps := renderStepTexts(t, "stats-trial", 2)
	for _, step := range steps {
		if header, _, _ := strings.Cut(step, "\n"); header != "stats p --trial" {
			t.Fatalf("step header %q", header)
		}
	}
	requireRender(t, "trial", steps[0], false, "local trial: size M, 3 runs, 1 left", "haiku")
	if _, body, _ := strings.Cut(steps[1], "\n"); body != "local trial: off\nno trial runs recorded\n" {
		t.Fatalf("empty step %q", body)
	}
}

func TestRenderReportFixtures(t *testing.T) {
	t.Run("report-html", func(t *testing.T) {
		text := renderViewText(t, "report-html")
		if !strings.HasPrefix(text, "<!doctype html>") {
			t.Error("report-html does not start with <!doctype html>")
		}
		requireRender(t, "report-html", text, false,
			`<meta http-equiv="refresh" content="30">`, `<h2>Progress</h2>`, "What's left for v1.3", `<h2>Slices by release</h2>`,
			"stay zero in the report file")
		requireRender(t, "report-html", text, true, `<h2>Stuck</h2>`, `<h2>Running now</h2>`, "EventSource")
	})
	t.Run("report-live", func(t *testing.T) {
		text := renderViewText(t, "report-live")
		if !strings.HasPrefix(text, "<!doctype html>") {
			t.Error("report-live does not start with <!doctype html>")
		}
		requireRender(t, "report-live", text, false,
			`<h2>Stuck</h2>`, `<h2>Running now</h2>`, `<h2>Needs you</h2>`, `<h2>Vendors out</h2>`,
			`new EventSource("events")`, "What's left for v1.3", `>owner</td>`, `>orchestrator</td>`,
			`; next: ork retry r2`, "grok since", "adj 7 Which stat?",
			"checks red after merging main: go test ./i",
			"Show the stuck runs, the running roles, the open decisions and")
		requireRender(t, "report-live", text, true, `http-equiv="refresh"`, "Live data incomplete", "stay zero in the report file")
	})
	t.Run("dashboard-html", func(t *testing.T) {
		text := renderViewText(t, "dashboard-html")
		if !strings.HasPrefix(text, "<!doctype html>") {
			t.Error("dashboard-html does not start with <!doctype html>")
		}
		requireRender(t, "dashboard-html", text, false,
			`<noscript><meta http-equiv="refresh" content="30"></noscript>`, `setTimeout(function(){location.reload()}, 30000);`,
			`id="dashboard-data"`, `id="filter"`, `class="sortable"`, `data-filter-project="alpha"`, `"key":"step:r5:0"`, `"key":"record:r8"`, `"key":"landed_day:2026-12-03:alpha"`,
			"Relay runs across projects", "3 over cap", "41 stale",
			"1 idle project not shown", "<title>alpha: 1 landed, 10:00</title>", "Times in UTC.",
			"<h2>Vendor availability</h2>", "grok is out until back (since 11:40; rate limit)", "09:00-09:15, 2 exits, error",
			"<h2>Usage by vendor and model, last 24 hours</h2>", `<td>codex</td><td>gpt-5</td><td class="opt">1</td><td>3 attempts</td>`, "not reported", "$1.25",
			// The Roles and models panel (S1209): a1's three codex gpt-5
			// implementer steps, one OK, summed in the 24-hour view.
			`<section class="wide" id="models"><h2>Roles and models</h2>`, `<button type="button" data-range="24h" aria-pressed="true">24 h</button>`,
			`<tr><td class="nw">implementer</td><td class="opt">codex</td><td>gpt-5</td><td class="num" data-sort="3">3</td><td class="num" data-sort="33">33%</td><td class="num" data-sort="0">0</td><td class="num opt" data-sort="1200">1,200</td><td class="num opt" data-sort="-1">not reported</td><td class="num opt" data-sort="2160">0.6</td></tr>`,
			`<td class="nw">reviewer</td><td class="opt">claude</td><td>opus</td><td class="num" data-sort="1">1</td><td class="num" data-sort="100">100%</td><td class="num" data-sort="-1">-</td><td class="num opt" data-sort="800">800</td><td class="num opt" data-sort="1.25">$1.25</td>`,
			// The Trends section (S1210).
			`<section class="wide" id="trends"><h2>Trends</h2>`, `id="trend-landed"`, `id="trend-steps"`, `id="trend-failed"`, `id="trend-tokens"`, `id="trend-cost"`,
			// The Runs section and the run detail panel (S1211): r5 lands with
			// three steps, one gate run and $0.40 reported.
			`<section class="wide" id="runs"><h2>Runs</h2>`, `<table class="sortable" id="run-rows">`, `id="run-detail"`, `<noscript><p>Run detail needs JavaScript.</p></noscript>`,
			`<td class="opt"><button type="button" class="run" data-run="r5">r5</button></td><td>committed</td>`,
			`<td class="num opt" data-sort="3">3</td><td class="num" data-sort="0">0</td><td class="num opt" data-sort="1">1</td><td class="num opt" data-sort="1100">1,100</td><td class="num opt" data-sort="0.40">$0.40</td></tr>`,
			`<td class="opt"><button type="button" class="run" data-run="r1">r1</button></td></tr>`)
		requireRender(t, "dashboard-html", text, true, "EventSource")
		requireDashboardScriptNamed(t, "dashboard-html", text)
	})
	t.Run("dashboard-live", func(t *testing.T) {
		text := renderViewText(t, "dashboard-live")
		if !strings.HasPrefix(text, "<!doctype html>") {
			t.Error("dashboard-live does not start with <!doctype html>")
		}
		requireRender(t, "dashboard-live", text, false, `new EventSource("events")`, "Relay runs across projects", "3 over cap",
			"dashboard.layout: Which sections does the all-projects dashboard", `id="dashboard-data"`, `id="filter"`, `class="sortable"`, `"key":"step:r5:0"`,
			"<h2>Roles and models</h2>", `<td class="nw">implementer</td><td class="opt">claude</td><td>sonnet</td><td class="num" data-sort="1">1</td><td class="num" data-sort="100">100%</td><td class="num" data-sort="1">1</td>`,
			`<section class="wide" id="trends"><h2>Trends</h2>`, `id="trend-landed"`, `id="trend-steps"`, `id="trend-failed"`, `id="trend-tokens"`, `id="trend-cost"`,
			`<section class="wide" id="runs"><h2>Runs</h2>`, `id="run-detail"`, `data-run="r5"`, `data-run="b1"`)
		requireRender(t, "dashboard-live", text, true, `http-equiv="refresh"`, "30000")
		requireDashboardScriptNamed(t, "dashboard-live", text)
	})
	// The static page as text for the UI pass (S1284, adj 977): no markup or
	// script, and under the 64 KiB card limit.
	t.Run("dashboard-text", func(t *testing.T) {
		text := renderViewText(t, "dashboard-text")
		requireRender(t, "dashboard-text", text, false, "Relay runs across projects", "## Vendor availability",
			"grok is out until back (since 11:40; rate limit)",
			"[chart: Landings per hour over the last 24 hours, stacked by project]", "codex | gpt-5")
		requireRender(t, "dashboard-text", text, true, "<", "dashboard-data", "location.reload", "setTimeout")
		if len(text) >= 65536 {
			t.Errorf("dashboard-text is %d bytes, want under 65,536", len(text))
		}
	})
	// The page written with no daemon and the page of two projects with no runs,
	// as text (S1188, adj 944, adj 967): the Not known and empty variants.
	t.Run("dashboard-partial-text", func(t *testing.T) {
		text := renderViewText(t, "dashboard-partial-text")
		// The socket path is fixed, so the text is the same on every run.
		requireRender(t, "dashboard-partial-text", text, false, "Live data incomplete: daemon:", "Not known",
			"no daemon answers at /projects/none.sock ")
		requireRender(t, "dashboard-partial-text", text, true, "<", "dashboard-data")
		if len(text) >= 65536 {
			t.Errorf("dashboard-partial-text is %d bytes, want under 65,536", len(text))
		}
	})
	t.Run("dashboard-empty-text", func(t *testing.T) {
		text := renderViewText(t, "dashboard-empty-text")
		requireRender(t, "dashboard-empty-text", text, false, "Relay runs across projects", "alpha", "beta")
		requireRender(t, "dashboard-empty-text", text, true, "<", "dashboard-data", "Live data incomplete", "Not known")
		if len(text) >= 65536 {
			t.Errorf("dashboard-empty-text is %d bytes, want under 65,536", len(text))
		}
	})
	// The static dashboard page and the relay report page as text at 400 px
	// (S1539, adj 1057): column widths, fit flags and a count line.
	for _, name := range []string{"dashboard-text-400", "report-text-400"} {
		t.Run(name, func(t *testing.T) {
			text := renderViewText(t, name)
			requireRender(t, name, text, false, "[width 400 px:")
			requireRender(t, name, text, true, "<")
			lines := strings.Split(strings.TrimSuffix(text, "\n"), "\n")
			if last := lines[len(lines)-1]; !strings.HasPrefix(last, "[width 400 px: ") || !strings.HasSuffix(last, " fit]") && !strings.HasSuffix(last, " fits]") {
				t.Errorf("%s ends with %q, want a [width 400 px: ...] summary line", name, last)
			}
			if len(text) >= 65536 {
				t.Errorf("%s is %d bytes, want under 65,536", name, len(text))
			}
			if name == "dashboard-text-400" {
				requireRender(t, name, text, false, "Relay runs across projects")
				requireRender(t, name, text, true, "| Tokens")
			}
		})
	}
	// The static page of ork dashboard --html --static (S1496, adj 1033): the
	// same fixture as dashboard-html, with no script.
	t.Run("dashboard-static", func(t *testing.T) {
		text := renderViewText(t, "dashboard-static")
		if !strings.HasPrefix(text, "<!doctype html>") {
			t.Error("dashboard-static does not start with <!doctype html>")
		}
		requireRender(t, "dashboard-static", text, false, "Static copy; it does not refresh.", "Relay runs across projects", "3 over cap",
			"grok is out until back (since 11:40; rate limit)", "<h2>Runs</h2>")
		requireRender(t, "dashboard-static", text, true, "<script")
		if len(text) >= 65536 {
			t.Errorf("dashboard-static is %d bytes, want under 65,536", len(text))
		}
	})
	// The run detail panel as text (S1352): the Steps table, the fix round, the
	// gap between two steps as a wait, and no page markup.
	t.Run("dashboard-run-detail", func(t *testing.T) {
		text := renderViewText(t, "dashboard-run-detail")
		requireRender(t, "dashboard-run-detail", text, false, "Run r5\n", "alpha, S5, committed; created 2026-12-03 10:00, updated 2026-12-03 11:40.",
			"2 (fix round 1)", "Timeline\n", "wait 2026-12-03 11:00 to 2026-12-03 11:15, 15m\n", "wait 2026-12-03 11:34 to 2026-12-03 11:40, 6m\n")
		requireRender(t, "dashboard-run-detail", text, true, "<", "No role steps")
	})
	t.Run("dashboard-help", func(t *testing.T) {
		text := renderViewText(t, "dashboard-help")
		if !strings.HasPrefix(text, "  ork dashboard [--all | --project NAME] [--html [--out DIR]]\n") {
			t.Errorf("dashboard-help does not start with its usage line:\n%s", text)
		}
	})
	t.Run("auto-status", func(t *testing.T) {
		text := renderViewText(t, "auto-status")
		const want = "ork on last pass 11:50 UTC (tracking committed, push ok) started S1; skipped S2 (adj 12); retried ork-1; drafted S7\n  free cloud 1, local 2: S3 (no spec), S4 (adj 12), S5 (later parallel set), S6 (missing Check), S8 (needs-owner), 1 more\nslicer off no pass yet\npass every 10 minutes\npages built 11:50 UTC (2 pages)\n"
		if text != want {
			t.Errorf("auto-status = %q, want %q", text, want)
		}
	})
	t.Run("auto-pass", func(t *testing.T) {
		text := renderViewText(t, "auto-pass")
		const want = "$ ork auto pass ork\n" +
			"running one pass for ork...\n" +
			"ork off last pass 12:00 UTC (tracking committed, push ok) started S1\n" +
			"slicer on no pass yet\n" +
			"pass every 10 minutes\n" +
			"\n" +
			"$ ork auto pass (exit 1)\n" +
			"running one pass for the projects on the autopilot...\n" +
			"ork: no project has auto on; name a PROJECT\n" +
			"no pass ran\n"
		if text != want {
			t.Errorf("auto-pass = %q, want %q", text, want)
		}
	})
	t.Run("handoff-resume", func(t *testing.T) {
		text := renderViewText(t, "handoff-resume")
		requireRender(t, "handoff-resume", text, false, "- #3 2026-12-09 05:30 UTC note number 3\n- 2 more: ork handoff note list --project ork\n",
			"      file: one JSON file beside the snapshot (recommended)\n      adj: a record per note\n",
			"- not read: slicer parallel: exit 1\n", "\nidle: agents, sluice\n", "- 2 commits\n")
		requireRender(t, "handoff-resume", text, true, "note number 2\n", "needs files_section", "## Project agents", "### Held", "vendors out: none")
		// The paused run's two-line question (S1606, owner 2026-12-15): the second line sits under the run.
		requireRender(t, "handoff-resume", text, false, "question: Keep the cap at 10? (key notes.cap)\n      Which unit: notes or days?\n",
			"- codex out until back: out of credits\n")
	})
	t.Run("handoff-note", func(t *testing.T) {
		text := renderViewText(t, "handoff-note")
		want := "$ ork handoff note add --project ork 'check the docs'\nnote 4 added to ork\n\n" +
			"$ ork handoff note list\n#4 2026-12-09 15:30 UTC ork: check the docs\n#3 2026-12-09 14:05 UTC slicer: ask Jon about the cap\n\n" +
			"$ ork handoff note done 9 (exit 1)\nork: no open note 9\n\n" +
			"$ ork handoff note done 3 4\ndone: 3, 4\n\n" +
			"$ ork handoff note list --project ork\nno open notes\n"
		if text != want {
			t.Errorf("handoff-note = %q, want %q", text, want)
		}
	})
	t.Run("handoff-save", func(t *testing.T) {
		text := renderViewText(t, "handoff-save")
		const want = "/projects/state/ork/handoff/handoff.json\n/projects/state/ork/handoff/handoff.md\n/projects/ork/.scratch/handoff-latest.md\n"
		if text != want {
			t.Errorf("handoff-save = %q, want %q", text, want)
		}
	})
}

// renderHandoffResume is ork handoff resume (S1620; adj 1080, 1081, 1082) on a
// saved snapshot with a running run, a paused run with a two-line question
// (S1606), an unlanded run, a vendor out (S1606), a project with twelve notes, a held slice with its linked ask,
// a project whose reads failed, and an idle project.
func renderHandoffResume(t *testing.T) string {
	state := t.TempDir()
	t.Setenv("XDG_STATE_HOME", state)
	saved := time.Date(2026, 12, 9, 15, 30, 0, 0, time.UTC)
	var notes []handoff.Note
	for id := 12; id >= 1; id-- {
		notes = append(notes, handoff.Note{ID: id, Project: "ork", Text: fmt.Sprintf("note number %d", id), AddedAt: saved.Add(-time.Duration(13-id) * time.Hour)})
	}
	snap := handoff.Snapshot{
		Version: handoff.Version, SavedAt: saved, SavedBy: "tick", BuildID: "abc1234",
		Slots:      handoff.Slots{CloudUsed: 2, CloudCap: 3, LocalUsed: 0, LocalCap: 1},
		VendorsOut: []handoff.VendorOut{{Vendor: "codex", Reason: "out of credits", Since: saved.Add(-2 * time.Hour)}},
		Projects: []handoff.Project{
			{
				Name: "ork", Path: "/projects/ork", Unpushed: 2,
				Runs: []handoff.Run{
					{ID: "ork-1", Item: "S1620", State: "running", Role: "implementer", Round: 1},
					{ID: "ork-2", Item: "S1621", State: "paused", Question: "Keep the cap at 10?\nWhich unit: notes or days?", QuestionKey: "notes.cap", Wait: "waiting for the owner" + handoff.NextSuffix + "ork answer ork-2 notes.cap TEXT"},
					{ID: "ork-3", Item: "S1622", State: "committed", Branch: "S1622"},
				},
				Unlanded: []string{"ork-3"},
				Notes:    notes,
				Ready:    []handoff.Ready{{ID: "S1623", Title: "Name the idle line", Wave: 1}},
			},
			{
				Name: "slicer", Path: "/projects/slicer",
				Held: []handoff.Held{{ID: "S88", Title: "Pick the note store", Ask: &handoff.HeldAsk{
					ID: 1090, Key: "notes.store", Title: "Where do notes live?",
					Options:        []handoff.AskOption{{Label: "file", Summary: "one JSON file beside the snapshot"}, {Label: "adj", Summary: "a record per note"}},
					Recommendation: "file",
				}}},
			},
			{
				Name: "adjudicate", Path: "/projects/adjudicate",
				UnpushedError: "git: not a git repository", ReadyError: "slicer parallel: exit 1",
			},
			{Name: "agents", Path: "/projects/agents"},
			{Name: "sluice", Path: "/projects/sluice"},
		},
	}
	if err := handoff.Write(filepath.Join(state, "ork", "handoff"), snap, ""); err != nil {
		t.Fatal(err)
	}
	return renderOK(t, &App{}, "handoff", "resume")
}

// renderHandoffNote is ork handoff note add, list and done (S1620; adj 1080):
// an add, a list of two notes, a done that names a note that is not open, a
// done, and the empty list. The times print in UTC.
func renderHandoffNote(t *testing.T) string {
	old := time.Local
	time.Local = time.UTC
	t.Cleanup(func() { time.Local = old })
	// An empty registry: the list with no --project then names every project.
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	at := "2026-12-09T15:30:00Z"
	two := `{"notes":[{"id":4,"project":"ork","text":"check the docs","added_at":"` + at + `"},{"id":3,"project":"slicer","text":"ask Jon about the cap","added_at":"2026-12-09T14:05:00Z"}]}`
	reply := func(res string) *App {
		return fakeReplyApp(map[string]string{daemon.MethodHandoffNote: res}, nil)
	}
	missing := fakeReplyApp(nil, map[string]error{daemon.MethodHandoffNote: &ipc.Error{Code: daemon.CodeNotFound, Message: "no open note 9"}})
	return renderSteps(t,
		renderStep{reply(`{"notes":[{"id":4,"project":"ork","text":"check the docs","added_at":"` + at + `"}]}`), []string{"handoff", "note", "add", "--project", "ork", "check the docs"}},
		renderStep{reply(two), []string{"handoff", "note", "list"}},
		renderStep{missing, []string{"handoff", "note", "done", "9"}},
		renderStep{reply(two), []string{"handoff", "note", "done", "3", "4"}},
		renderStep{reply(`{"notes":[]}`), []string{"handoff", "note", "list", "--project", "ork"}},
	)
}

// renderHandoffSave is ork handoff save --scratch DIR (S1585; adj 1061): the
// daemon's reply names the JSON, markdown and scratch paths, and the command
// prints each one on its own line.
func renderHandoffSave(t *testing.T) string {
	reply := `{"json":"/projects/state/ork/handoff/handoff.json","markdown":"/projects/state/ork/handoff/handoff.md","scratch":"/projects/ork/.scratch/handoff-latest.md"}`
	app := fakeReplyApp(map[string]string{daemon.MethodHandoffSave: reply}, nil)
	return renderOK(t, app, "handoff", "save", "--scratch", t.TempDir())
}

// renderAPI is ork api outline, sym, files and spec (S832; adj 823, adj 824) on
// one temp directory that holds apiSample. The spec slice is shaped like real
// slicer output, with a label-only boundary and an empty Git section (S834).
// Then ork api config (S983, adj 983; S1375) prints a string, a list, the
// --json form and a key slicer refuses, on the routes of TestAPIConfigText and
// TestAPIConfigSlicerFails. Then ork api refs, changed, moved, run-split and
// worktree (S1841), so every apiSubcommand has a rendered step (adj 1580).
func renderAPI(t *testing.T) string {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "sample.go"), []byte(apiSample), 0o644); err != nil {
		t.Fatal(err)
	}
	// S1629: a project with a decision log, so ork api spec runs its lookups.
	apiSpecDecisionLog(t, dir)
	spec, err := json.Marshal(map[string]any{
		"id": "S10", "title": "Spec view", "has_slice": true,
		"slice": map[string]any{
			"id": "S10", "title": "Spec view",
			"boundary": "**Not in this slice:**",
			"sections": []map[string]string{
				{"heading": "Why", "body": "Keep the cache in memory (`changelog.correct-entry`, adj 12)."},
				{"heading": "Files", "body": "- `sample.go:6`"},
				{"heading": "Git", "body": ""},
			},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	fake := clitest.Install(t,
		filesShowRoute(dir, "S1", "Files", "- `sample.go:6`\n"),
		clitest.Route{Tool: "slicer", Args: []string{"show", "S10", "--json", "--lean", "--root", dir}, Stdout: string(spec)},
		clitest.Route{Tool: "adj", Args: []string{"show", "12", "--json", "--root", dir}, Stdout: apiShow12},
		clitest.Route{Tool: "adj", Args: []string{"check", "changelog.correct-entry", "--json", "--root", dir}, Stdout: apiCheck12},
		clitest.Route{Tool: "slicer", Args: []string{"config", "done_dir", "--json", "--root", dir}, Stdout: `{"key": "done_dir", "value": "landed"}`},
		clitest.Route{Tool: "slicer", Args: []string{"config", "changelog_categories", "--json", "--root", dir}, Stdout: `{"key": "changelog_categories", "value": ["Added", "Fixed"]}`},
		clitest.Route{Tool: "slicer", Args: []string{"config", "nosuch", "--json", "--root", dir}, Stdout: `{"error": {"code": "usage", "message": "'nosuch' is not a config key"}}`, Exit: 2},
	)
	app := &App{
		Getwd: func() (string, error) { return dir, nil },
		Tools: Tools{Slicer: fake.Bin("slicer"), Adj: fake.Bin("adj")},
		Call: func(_ context.Context, method string, _, _ any) error {
			t.Fatalf("daemon Call %s", method)
			return nil
		},
		Start: func(context.Context) error {
			t.Fatal("daemon Start")
			return nil
		},
	}
	first := renderSteps(t,
		renderStep{app, []string{"api", "outline", "sample.go"}},
		renderStep{app, []string{"api", "sym", "Draw"}},
		renderStep{app, []string{"api", "files", "S1"}},
		renderStep{app, []string{"api", "spec", "S10"}},
		renderStep{app, []string{"api", "config", "done_dir"}},
		renderStep{app, []string{"api", "config", "changelog_categories"}},
		renderStep{app, []string{"api", "config", "changelog_categories", "--json"}},
		renderStep{app, []string{"api", "config", "nosuch"}},
		renderStep{app, []string{"api", "spec", "S10", "--root", "/outside"}},
	)
	if err := os.WriteFile(filepath.Join(dir, "sample.go"), []byte(apiSample+"\nfunc Use() {\n\t(&Widget{}).Draw()\n}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	changedApp, wt := apiChangedWorktree(t)
	apiMovedCut(t, wt)
	writeAPIMovedFile(t, filepath.Join(wt, "draw.go"), "package sample\n\nfunc Draw() {}\n\n")
	splitApp := runSplitApp(t, "Bash(echo *)")
	worktreeApp := apiFixture(t)
	goBin, _, _ := fakeGoBuild(t, 1, "sample: build failed\n")
	worktreeApp.Tools.Go = goBin
	return first + "\n" + renderSteps(t,
		renderStep{app, []string{"api", "refs", "Draw"}},
		renderStep{changedApp, []string{"api", "changed"}},
		renderStep{changedApp, []string{"api", "moved"}},
		renderStep{splitApp, []string{"api", "run-split", "echo", "hi"}},
		renderStep{splitApp, []string{"api", "run-split", "touch", "made.txt"}},
		renderStep{worktreeApp, []string{"api", "worktree", "outline", "sample.go"}},
	)
}

// renderAPIMoved is ork api moved with lines out of order, unmatched lines and
// a file not read, its --json form, and a branch with no changes.
func renderAPIMoved(t *testing.T) string {
	app, wt := apiChangedWorktree(t)
	writeAPIMovedFile(t, filepath.Join(wt, "sample.go"), "package sample\n\nfunc TestDraw(t *testing.T) { _ = t }\n")
	writeAPIMovedFile(t, filepath.Join(wt, "draw.go"), "func Draw() {}\n\nfunc Keep() {}\n\n// Draw moved here.\n")
	writeAPIMovedFile(t, filepath.Join(wt, "blob.bin"), "\x00")
	unchanged, _ := apiChangedWorktree(t)
	return renderSteps(t,
		renderStep{app, []string{"api", "moved"}},
		renderStep{app, []string{"api", "moved", "--json"}},
		renderStep{unchanged, []string{"api", "moved"}},
	)
}

// renderAPITests is ork api tests (S1011, adj 909) against the fake go of
// apitests_test.go: passing with a skipped count, a failed test and a failed
// package, an exit with no failure with a stderr tail and with no stderr, and
// the JSON form with stderr_tail, and the CI-like PATH. Each step has its
// own app and fake go.
func renderAPITests(t *testing.T) string {
	withGo := func(stdout string, exit int, stderr ...string) *App {
		app := apiFixture(t)
		app.Tools.Go, _ = fakeGo(t, stdout, exit, stderr...)
		return app
	}
	stderr := "go: downloading example.com/m v1.0.0\ngo: pattern ./nosuch: directory not found\n"
	return renderSteps(t,
		renderStep{withGo(passingTestJSONStream+`{"Action":"skip","Package":"pkg1","Test":"TestC"}`+"\n", 0), []string{"api", "tests", "./internal/a"}},
		renderStep{withGo(testJSONStream+`{"Action":"fail","Package":"pkg3","Elapsed":0.1}`+"\n", 1), []string{"api", "tests"}},
		renderStep{withGo(passingTestJSONStream, 1, stderr), []string{"api", "tests", "./nosuch"}},
		renderStep{withGo(passingTestJSONStream, 2), []string{"api", "tests", "./internal/b"}},
		renderStep{withGo(passingTestJSONStream, 1, stderr), []string{"api", "tests", "./nosuch", "--json"}},
		renderStep{withGo(passingTestJSONStream+`{"Action":"skip","Package":"pkg1","Test":"TestC"}`+"\n", 0), []string{"api", "tests", "--ci-path", "./internal/a"}},
		renderStep{withGo(passingTestJSONStream+`{"Action":"skip","Package":"pkg1","Test":"TestC"}`+"\n", 0), []string{"api", "tests", "--symlink-tmpdir", "./internal/a"}},
	)
}

// renderAPIColor is ork api color (S1228; S1859): a hue and a gray color, the
// --against lines, and a bad HEX that exits with the usage. The command reads no
// files and needs no daemon, so one fixture app serves every step.
func renderAPIColor(t *testing.T) string {
	app := apiFixture(t)
	return renderSteps(t,
		renderStep{app, []string{"api", "color", "#1e66f5", "#808080"}},
		renderStep{app, []string{"api", "color", "--against", "#ffffff", "#1e66f5", "#808080"}},
		renderStep{app, []string{"api", "color", "nothex"}},
	)
}

// renderAPIRefsGuards is ork api refs --guards, as text and as JSON, on
// guards.go: slot under a range and an if, in the else of an if, under a case,
// and under no condition (S1942).
func renderAPIRefsGuards(t *testing.T) string {
	app := apiFixture(t)
	dir, err := app.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	src := "package sample\n" +
		"\n" +
		"func Run(runs []int, ok bool, kind string) {\n" +
		"\tfor _, r := range runs {\n" +
		"\t\tif r < 2 {\n" +
		"\t\t\tslot()\n" +
		"\t\t}\n" +
		"\t}\n" +
		"\tif ok {\n" +
		"\t} else {\n" +
		"\t\tslot()\n" +
		"\t}\n" +
		"\tswitch kind {\n" +
		"\tcase \"a\":\n" +
		"\t\tslot()\n" +
		"\t}\n" +
		"\tslot()\n" +
		"}\n"
	if err := os.WriteFile(filepath.Join(dir, "guards.go"), []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	return renderSteps(t,
		renderStep{app, []string{"api", "refs", "slot", "--guards"}},
		renderStep{app, []string{"api", "refs", "slot", "--guards", "--json"}},
	)
}

// renderProjectsSetRefusals shows the texts a projects set refusal and a run
// error print on stderr: the command's own usage errors, the daemon's refusals,
// the role refusal that starts with its permissions key, and the no-check
// refusal of ork run.
func renderProjectsSetRefusals(t *testing.T) string {
	refused := func(message string) *App {
		return fakeReplyApp(nil, map[string]error{daemon.MethodProjectsSet: &ipc.Error{Code: daemon.CodeRefused, Message: message}})
	}
	// The daemon refuses an unknown role with CodeBadParams (internal/daemon/settings.go);
	// the engine builds the role list, so the text cannot drift from it.
	_, roleErr := engine.ResolvePermission(registry.Project{}, "bogus")
	if roleErr == nil {
		t.Fatal("engine.ResolvePermission accepted the role bogus")
	}
	badRole := fakeReplyApp(nil, map[string]error{daemon.MethodProjectsSet: &ipc.Error{Code: daemon.CodeBadParams, Message: "permissions.bogus: " + roleErr.Error()}})
	noProject := fakeReplyApp(nil, map[string]error{daemon.MethodProjectsSet: &ipc.Error{Code: daemon.CodeNotFound, Message: `no project "nope"`}})
	plan := daemon.RunPlan{Project: registry.Project{Name: "demo"}, Item: "S1", Worktree: "/home/jon/code/squalor-xyz/demo/.worktrees/S1", Branch: "S1", StopAfter: "", Lineup: map[string][]runrec.LineupEntry{
		"implementer": {{Vendor: "claude", Model: "claude-sonnet-5-5", Effort: "medium"}},
		"reviewer":    {{Vendor: "claude", Model: "claude-opus-5-5", Effort: "high"}},
		"gate":        {{Vendor: "claude", Model: "claude-opus-5-5", Effort: "high"}},
	}, Permissions: map[string]engine.Permission{
		"implementer": {Allow: []string{"Read", "Edit", "Write", "Bash(go test*)", "Bash(go vet*)"}},
		"reviewer":    {ReadOnly: true},
		"gate":        {ReadOnly: true},
	}}
	planJSON, _ := json.Marshal(plan)
	runNoCheck := fakeReplyApp(map[string]string{
		daemon.MethodRunPlan:      string(planJSON),
		daemon.MethodProjectsList: `{"projects":[{"name":"demo","path":"/home/jon/code/squalor-xyz/demo"}]}`,
		daemon.MethodItemShow:     `{"detail":{"slice":{"sections":[]}}}`,
	}, nil)
	runBusy := fakeReplyApp(nil, map[string]error{daemon.MethodRunPlan: &ipc.Error{Code: daemon.CodeProjectBusy, Message: "project demo has unfinished runs: ork-20261125-131038-69e9"}})
	return renderSteps(t,
		renderStep{&App{}, []string{"projects", "set", "demo"}},
		renderStep{&App{}, []string{"projects", "set", "demo", "--push", "maybe"}},
		renderStep{&App{}, []string{"projects", "set", "demo", "--cap", "many"}},
		renderStep{refused("round_check_command needs a check_command: the check before the gate and the landing re-check run it; set --check with --round-check, or clear --round-check"), []string{"projects", "set", "demo", "--round-check", "make fast"}},
		renderStep{badRole, []string{"projects", "set", "demo", "--allow", "bogus=Read"}},
		renderStep{noProject, []string{"projects", "set", "nope", "--push", "on"}},
		renderStep{runNoCheck, []string{"run", "demo", "S1", "--yes"}},
		renderStep{runBusy, []string{"run", "demo", "S1", "--yes"}},
	)
}

// renderWaveStart is the wave start of S337: run with no terminal to confirm
// on and no --yes, it prints the plans and stops before the spec check.
func renderWaveStart(t *testing.T) string {
	stub := &specStub{t: t, check: `{"items":[{"item":"S501","ready":true},{"item":"S502","ready":true}]}`}
	app := renderWaveApp(stub, nil)
	text := renderSteps(t, renderStep{app, []string{"wave", "start", "ork", "S501", "S502", "--well-specified", "yes", "--split", "no"}})
	if stub.called("spec.check") || stub.called("wave.start") {
		t.Fatalf("a wave start with no terminal and no --yes made calls %v", stub.calls)
	}
	return text
}

// renderWaveStartFinding is a wave start with --yes where the spec check holds
// S501 on a Check finding and S502 is ready: the view shows the held line and
// the run of S502 only.
func renderWaveStartFinding(t *testing.T) string {
	stub := &specStub{t: t, check: `{"items":[` +
		`{"item":"S501","ready":false,"findings":["Check entry \"q quit\": first word \"q\" is not a runnable command"]},` +
		`{"item":"S502","ready":true}]}`}
	app := renderWaveApp(stub, func(params any) any {
		var items []daemon.WaveItemResult
		for _, item := range params.(daemon.WaveStartParams).Items {
			if item.Item != "S502" {
				t.Fatalf("wave.start was asked to start %s, want S502 only", item.Item)
			}
			items = append(items, daemon.WaveItemResult{Item: item.Item, Run: &runrec.Record{ID: "ork-20261125-131040-71aa", State: runrec.StateQueued}})
		}
		return daemon.WaveResult{Wave: "wave-20261125-ab", Items: items}
	})
	text := renderSteps(t, renderStep{app, []string{"wave", "start", "ork", "S501", "S502", "--well-specified", "yes", "--split", "no", "--yes"}})
	if !stub.called("spec.check") || !stub.called("wave.start") {
		t.Fatalf("a wave start with --yes made calls %v", stub.calls)
	}
	return text
}

// renderWaveApp is the fake daemon of the wave start fixtures: it answers
// run.plan with a plan for the item, wave.start with start when it is set, and
// every other method with stub.
func renderWaveApp(stub *specStub, start func(params any) any) *App {
	plan := func(item string) daemon.RunPlan {
		return daemon.RunPlan{
			Project: registry.Project{Name: "ork"}, Item: item, Worktree: "/home/jon/code/squalor-xyz/ork/.worktrees/" + item, Branch: item,
			CheckCommand: "go vet ./... && go test ./...", CheckSource: "slicer",
			Lineup: map[string][]runrec.LineupEntry{
				"implementer": {{Vendor: "claude", Model: "claude-sonnet-5-5", Effort: "medium"}},
				"reviewer":    {{Vendor: "claude", Model: "claude-opus-5-5", Effort: "high"}},
				"gate":        {{Vendor: "claude", Model: "claude-opus-5-5", Effort: "high"}},
			},
			Permissions: map[string]engine.Permission{
				"implementer": {Allow: []string{"Read", "Edit", "Write", "Bash(go test*)", "Bash(go vet*)"}},
				"reviewer":    {ReadOnly: true},
				"gate":        {ReadOnly: true},
			},
		}
	}
	return &App{Input: strings.NewReader(""), Terminal: func() bool { return false }, Call: func(ctx context.Context, method string, params, result any) error {
		switch {
		case method == daemon.MethodRunPlan:
			stub.calls = append(stub.calls, method)
			*(result.(*daemon.RunPlan)) = plan(params.(daemon.RunParams).Item)
			return nil
		case method == "wave.start" && start != nil:
			stub.calls = append(stub.calls, method)
			b, err := json.Marshal(start(params))
			if err != nil {
				return err
			}
			return json.Unmarshal(b, result)
		}
		return stub.call(ctx, method, params, result)
	}}
}

// renderStatusApp answers a status with raw. It fixes the zone, so the clock
// times in the view do not depend on the machine.
func renderStatusApp(t *testing.T, raw string) *App {
	t.Helper()
	localZone(t)
	return fakeReplyApp(map[string]string{daemon.MethodStatus: raw}, nil)
}

// renderStatusQueuedHeldReply is a status with runs that wait to start (queued
// and paused for a free slot) and items the owner holds.
const renderStatusQueuedHeldReply = `{"build_id":"dev","projects":[{"name":"ork","path":"/home/jon/code/squalor-xyz/ork","needs_you":3,
"open":[{"id":542,"key":"ui.render-fixture-select","title":"How does a UI pass pick the CLI render fixtures?"}],
"held":[{"id":"S512","title":"Rewrite the launcher configuration so a self-host daemon keeps its build"}],
"spec_questions":[{"item":"S514","keys":["#1"],"list":"ork wave start ork S514 --questions"}],
"engine_runs":[
{"id":"ork-20261125-131038-69e9","item":"S499","state":"implement","wave":"wave-20261125-ab","updated_at":"2026-11-25T11:58:00Z"},
{"id":"ork-20261125-131040-71aa","item":"S510","state":"queued","wave":"wave-20261125-ab"},
{"id":"ork-20261125-131041-72bb","item":"S511","state":"queued","wave":"wave-20261125-ab"},
{"id":"ork-20261125-101500-5c1d","item":"S505","state":"paused","resume_waiting":true,"wait_started_at":"2026-11-25T10:15:00Z","wait":"waiting for a free slot to resume; next: ork retry ork-20261125-101500-5c1d"}]}]}`

// renderStatusEngineReply is a status with engine runs at several states, a
// multi-line wait, a denial, findings and a relay row.
const renderStatusEngineReply = `{"build_id":"dev","projects":[{"name":"ork","path":"/home/jon/code/squalor-xyz/ork","needs_you":4,
"active_relays":[{"id":"run-20261125-aa","items":["S261"],"state":"active","steps":5,"running":1,"running_step":{"role":"reviewer","vendor":"claude","model":"claude-opus-5-5","task":"S261 reviewer"},"failed_step":{"role":"implementer","task":"S261 implementer"}}],
"engine_runs":[
{"id":"ork-20261125-120000-aa01","item":"S507","state":"paused","wave":"wave-20261125-ab","wait_started_at":"2026-11-25T10:55:00Z","wait":"Which fixtures does S499 add, and under what names?\n1. confirm list: the eight named fixtures\n2. fewer: only the status fixtures\n3. other: say which; next: ork answer ork-20261125-120000-aa01 TEXT","denials":["Bash(rm -rf build)","Bash(curl https://example.com/install.sh)"]},
{"id":"ork-20261125-120500-bb02","item":"S508","state":"awaiting-approval","wait":"owner approval","wait_started_at":"2026-11-25T11:20:00Z","findings":[{"n":1,"kind":"owner","title":"Pick one of the two table layouts"},{"n":2,"kind":"later","title":"Wrap the long path column"}]},
{"id":"ork-20261125-121000-cc03","item":"S509","state":"checks","updated_at":"2026-11-25T11:57:00Z","last_check":{"round":2,"command":"go vet ./... && go test ./...","ok":false},"working":[{"what":"checks","since":"2026-11-25T11:57:00Z"}]},
{"id":"ork-20261125-121500-dd04","item":"S510","state":"implement","shape_retry":true,"error":"the implementer report had no Outcome line","working":[{"what":"implementer round 3","since":"2026-11-25T11:40:00Z","last_output":"2026-11-25T11:58:00Z"}]},
{"id":"ork-20261125-110000-ee05","item":"S511","state":"committed","findings":[{"n":1,"kind":"later","title":"Name the render fixtures in docs/dashboard.md"}]}]}]}`

// renderStatusReleaseTargetReply is a status with three engine runs of one
// wave: one with a release target and a planned wave, one with a target only
// and one with neither (S673, adj 728).
const renderStatusReleaseTargetReply = `{"build_id":"dev","projects":[{"name":"ork","path":"/home/jon/code/squalor-xyz/ork","needs_you":1,
"engine_runs":[
{"id":"ork-20261125-100000-aa01","item":"S520","state":"implement","wave":"wave-20261125-ab","release_target":"v1.2","planned_wave":2,"updated_at":"2026-11-25T11:58:00Z"},
{"id":"ork-20261125-100100-bb02","item":"S521","state":"queued","wave":"wave-20261125-ab","release_target":"v1.1"},
{"id":"ork-20261125-100200-cc03","item":"S522","state":"paused","wave":"wave-20261125-ab","wait_started_at":"2026-11-25T10:02:00Z","wait":"waiting for a free slot to resume; next: ork retry ork-20261125-100200-cc03"}]}]}`

// renderStatusRebuildBuildingReply is a status whose daemon builds itself before
// it holds role starts (S785).
const renderStatusRebuildBuildingReply = `{"build_id":"dev","projects":[{"name":"ork","path":"/home/jon/code/squalor-xyz/ork",
"rebuild":{"state":"building","message":"rebuild pending: building"}}]}`

// renderStatusRebuildQueuedReply is renderStatusRebuildBuildingReply with one
// queued run that waits for the rebuild (S1655).
const renderStatusRebuildQueuedReply = `{"build_id":"dev","projects":[{"name":"ork","path":"/home/jon/code/squalor-xyz/ork",
"rebuild":{"state":"building","message":"rebuild pending: building"},
"engine_runs":[
{"id":"ork-20261125-131040-71aa","item":"S510","state":"queued","wave":"wave-20261125-ab","wait":"waiting for daemon rebuild"}]}]}`

// renderStatusRebuildReleasedReply is a status whose daemon passed the drain hold
// limit and released role starts while two roles still run (S1400, S1365).
const renderStatusRebuildReleasedReply = `{"build_id":"dev","projects":[{"name":"ork","path":"/home/jon/code/squalor-xyz/ork",
"rebuild":{"state":"released","waiting":2,"message":"rebuild pending: hold released; restarts when no role runs"}}]}`

// renderStatusDaemonPathReply is a status whose daemon reports the PATH it runs
// checks with (S1641).
const renderStatusDaemonPathReply = `{"build_id":"dev","daemon_path":"/home/jon/.local/bin:/usr/local/bin:/usr/bin:/bin","projects":[{"name":"ork","path":"/home/jon/code/squalor-xyz/ork"}]}`

// The status-daemon-path fixture (S1641) prints the daemon PATH line first.
func TestRenderStatusDaemonPathFixture(t *testing.T) {
	text := renderViewText(t, "status-daemon-path")
	want := "daemon PATH: /home/jon/.local/bin:/usr/local/bin:/usr/bin:/bin"
	if !slices.Contains(strings.Split(text, "\n"), want) {
		t.Errorf("no %q line:\n%s", want, text)
	}
	golden(t, "cli-status-daemon-path.txt", text)
}

// renderProjectsShowCheckTools is ork projects show of a project whose check
// command starts with a tool the daemon cannot find (S1641).
func renderProjectsShowCheckTools(t *testing.T) string {
	reply, err := json.Marshal(daemon.ProjectsShowResult{
		Project:    registry.Project{Name: "prism", Path: "/home/jon/code/prism", CheckCommand: "dotnet test"},
		Global:     showFixture.Global,
		Slicer:     daemon.ShowSlicer{Config: json.RawMessage(`{"implement_finish":"done"}`), Errors: []daemon.PartError{}},
		Adj:        daemon.ShowAdj{Enabled: true, ConfigFile: true},
		DaemonPath: "/usr/local/bin:/usr/bin:/bin",
		CheckTools: []string{`"dotnet" not found on PATH (command: dotnet test)`},
	})
	if err != nil {
		t.Fatal(err)
	}
	app := fakeReplyApp(map[string]string{daemon.MethodProjectsShow: string(reply)}, nil)
	return renderSteps(t, renderStep{app, []string{"projects", "show", "prism"}})
}

// The projects-show-check-tools fixture (S1641) prints the daemon block with the
// PATH and one row for the tool that does not resolve.
func TestRenderProjectsShowCheckToolsFixture(t *testing.T) {
	text := renderViewText(t, "projects-show-check-tools")
	var rows [][]string
	for _, line := range strings.Split(text, "\n") {
		rows = append(rows, strings.Fields(line))
	}
	for _, want := range [][]string{
		{"daemon"},
		{"PATH", "/usr/local/bin:/usr/bin:/bin"},
		{"check_command", `"dotnet"`, "not", "found", "on", "PATH", "(command:", "dotnet", "test)"},
	} {
		if !slices.ContainsFunc(rows, func(row []string) bool { return slices.Equal(row, want) }) {
			t.Errorf("no row %q:\n%s", want, text)
		}
	}
	for _, row := range rows {
		if len(row) > 0 && row[0] == "check_tools" {
			t.Errorf("daemon block has a check_tools row %q:\n%s", row, text)
		}
	}
	golden(t, "cli-projects-show-check-tools.txt", text)
}

// renderProjectsShowNoDaemonPath is ork projects show of a project with a check
// command, over a daemon that sent no daemon_path (S1672): an older daemon that
// was not restarted checked nothing.
func renderProjectsShowNoDaemonPath(t *testing.T) string {
	reply, err := json.Marshal(daemon.ProjectsShowResult{
		Project: registry.Project{Name: "prism", Path: "/home/jon/code/prism", CheckCommand: "dotnet test"},
		Global:  showFixture.Global,
		Slicer:  daemon.ShowSlicer{Config: json.RawMessage(`{"implement_finish":"done"}`), Errors: []daemon.PartError{}},
		Adj:     daemon.ShowAdj{Enabled: true, ConfigFile: true},
	})
	if err != nil {
		t.Fatal(err)
	}
	app := fakeReplyApp(map[string]string{daemon.MethodProjectsShow: string(reply)}, nil)
	return renderSteps(t, renderStep{app, []string{"projects", "show", "prism"}})
}

// projectsShowDaemonBlock returns the lines under the daemon heading of a
// projects show text, up to the next blank line (S1641).
func projectsShowDaemonBlock(text string) []string {
	var block []string
	in := false
	for _, line := range strings.Split(text, "\n") {
		switch {
		case line == "daemon":
			in = true
		case in && line == "":
			return block
		case in:
			block = append(block, line)
		}
	}
	return block
}

// renderRefile is the refile fixture (S1821): `ork refile PROJECT` on a main
// that clashes with origin re-files one slice and one ask and commits; a second
// main with two refusal causes changes nothing and exits non-zero.
func renderRefile(t *testing.T) string {
	done := fakeReplyApp(map[string]string{daemon.MethodProjectRefile: `{"clash":true,"backup":"ork-refile-backup-20261216-044722","refiled":[{"old":"S9","new":"S10"}],"asks":[{"old":"adj 2","new":"adj 5"}],"unlinked":["adj 2 names adj 3, which is asked after it"],"hash":"3b1c2d4","subject":"Tracking edits on main: S10; adj 5","files":2}`}, nil)
	refused := fakeReplyApp(map[string]string{daemon.MethodProjectRefile: `{"clash":true,"refused":["local S9 is done; refile re-files only open or parked slices","local adj 2 is decided; refile re-files only open asks, so move this record by hand first"]}`}, nil)
	return renderSteps(t,
		renderStep{done, []string{"refile", "prism"}},
		renderStep{refused, []string{"refile", "prism"}},
	)
}

// TestRefileRender: the refile fixture prints the backup branch, the new IDs and
// the commit (S1821).
func TestRefileRender(t *testing.T) {
	golden(t, "cli-refile.txt", renderViewText(t, "refile"))
}

// TestProjectsShowDaemonBlockWithoutPath: a reply with no daemon_path prints the
// PATH as not reported and no check_command row (S1672, label S1675).
// ork:passes-on-base
func TestProjectsShowDaemonBlockWithoutPath(t *testing.T) {
	text := renderViewText(t, "projects-show-no-daemon-path")
	block := projectsShowDaemonBlock(text)
	want := []string{"PATH", "not", "reported", "(restart", "the", "daemon)"}
	if !slices.ContainsFunc(block, func(line string) bool { return slices.Equal(strings.Fields(line), want) }) {
		t.Errorf("no %q row under daemon:\n%s", strings.Join(want, " "), text)
	}
	for _, line := range block {
		if strings.HasPrefix(line, "check_command") {
			t.Errorf("daemon block has a check_command row %q:\n%s", line, text)
		}
	}
	golden(t, "cli-projects-show-no-daemon-path.txt", text)
}

// TestProjectsShowDaemonBlockWithoutCheckCommand: a reply with a PATH, a project
// with no check command and no check_command prints no check command, not found
// (S1672, label S1675).
func TestProjectsShowDaemonBlockWithoutCheckCommand(t *testing.T) {
	reply, err := json.Marshal(daemon.ProjectsShowResult{
		Project:    registry.Project{Name: "prism", Path: "/home/jon/code/prism"},
		Global:     showFixture.Global,
		Slicer:     daemon.ShowSlicer{Config: json.RawMessage(`{"implement_finish":"done"}`), Errors: []daemon.PartError{}},
		Adj:        daemon.ShowAdj{Enabled: true, ConfigFile: true},
		DaemonPath: "/usr/local/bin:/usr/bin:/bin",
	})
	if err != nil {
		t.Fatal(err)
	}
	app := fakeReplyApp(map[string]string{daemon.MethodProjectsShow: string(reply)}, nil)
	text := renderSteps(t, renderStep{app, []string{"projects", "show", "prism"}})
	want := []string{"check_command", "no", "check", "command"}
	if !slices.ContainsFunc(projectsShowDaemonBlock(text), func(line string) bool { return slices.Equal(strings.Fields(line), want) }) {
		t.Errorf("no %q row under daemon:\n%s", strings.Join(want, " "), text)
	}
}

// TestProjectsShowDaemonBlockWithRoundCheckOnly: a project that sets only a round
// check command is checked by the daemon, so with a PATH and no check_command it
// prints found, not no check command (S1672, label S1675).
func TestProjectsShowDaemonBlockWithRoundCheckOnly(t *testing.T) {
	reply, err := json.Marshal(daemon.ProjectsShowResult{
		Project:    registry.Project{Name: "prism", Path: "/home/jon/code/prism", RoundCheckCommand: "make check"},
		Global:     showFixture.Global,
		Slicer:     daemon.ShowSlicer{Config: json.RawMessage(`{"implement_finish":"done"}`), Errors: []daemon.PartError{}},
		Adj:        daemon.ShowAdj{Enabled: true, ConfigFile: true},
		DaemonPath: "/usr/local/bin:/usr/bin:/bin",
	})
	if err != nil {
		t.Fatal(err)
	}
	app := fakeReplyApp(map[string]string{daemon.MethodProjectsShow: string(reply)}, nil)
	text := renderSteps(t, renderStep{app, []string{"projects", "show", "prism"}})
	want := []string{"check_command", "found"}
	if !slices.ContainsFunc(projectsShowDaemonBlock(text), func(line string) bool { return slices.Equal(strings.Fields(line), want) }) {
		t.Errorf("no %q row under daemon:\n%s", strings.Join(want, " "), text)
	}
}

// The status-rebuild-building fixture (S785) and the status-rebuild-released
// fixture (S1400) print their rebuild line under the project line, indented by
// two spaces, and not the drain line.
func TestRenderStatusRebuildFixtures(t *testing.T) {
	for _, tc := range []struct{ name, fixture, line, word string }{
		{"TestRenderStatusRebuildBuildingFixture", "status-rebuild-building", "  rebuild pending: building", "building"},
		{"TestRenderStatusRebuildReleasedFixture", "status-rebuild-released", "  rebuild pending: hold released; restarts when no role runs", "released"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			text := renderViewText(t, tc.fixture)
			if !slices.Contains(strings.Split(text, "\n"), tc.line) {
				t.Errorf("no indented %s line:\n%s", tc.word, text)
			}
			if strings.Contains(text, "waiting for") {
				t.Errorf("the %s fixture prints a drain line:\n%s", tc.word, text)
			}
		})
	}
}

// The status-rebuild-queued fixture (S1655) prints the wait of a queued run
// while the restart is pending, on the run's own rows.
func TestRenderStatusRebuildQueuedFixture(t *testing.T) {
	text := renderViewText(t, "status-rebuild-queued")
	lines := strings.Split(text, "\n")
	if !slices.Contains(lines, "  rebuild pending: building") {
		t.Errorf("no rebuild line:\n%s", text)
	}
	if !slices.Contains(lines, "  ork-20261125-131040-71aa S510 queued (wait: waiting for daemon rebuild)") {
		t.Errorf("the queued run's row does not say it waits for the daemon rebuild:\n%s", text)
	}
}

// summaryRealFixture is summaryFixture with the ids, titles and paths of a
// real project, so a width problem shows (adj 517).
func summaryRealFixture() daemon.ProjectStatus {
	now := time.Date(2026, 11, 20, 12, 0, 0, 0, time.UTC)
	return daemon.ProjectStatus{Name: "ork", Path: "/home/jon/code/squalor-xyz/ork",
		Open:          []daemon.OpenRecord{{ID: 542, Key: "ui.render-fixture-select", Title: "How does a UI pass pick the CLI render fixtures?"}},
		Held:          []daemon.HeldItem{{ID: "S512", Title: "Rewrite the launcher configuration so a self-host daemon keeps its build"}},
		SpecQuestions: []daemon.SpecQuestions{{Item: "S514", Keys: []string{"render.fixture-names", "#2"}, List: "ork wave start ork S514 --questions"}},
		EngineRuns: []source.EngineRun{
			{ID: "ork-20261120-014727-adb2", Item: "S307", State: "implementing", Working: []source.EngineWork{{What: "implementer round 2", Since: now.Add(-5 * time.Minute)}}, Roles: []source.EngineRole{{Role: "implementer", Vendor: "claude", Round: 2, StartedAt: now.Add(-5 * time.Minute)}}},
			{ID: "ork-20261120-014730-c0de", Item: "S308", State: "awaiting-approval", Card: &runrec.ApprovalCard{HumanChecks: []runrec.HumanCheck{{Text: "Inspect the projects set summary on the approval card at 80 columns", State: runrec.CheckLater}}}},
			{ID: "ork-20261120-014735-f00d", Item: "S309", State: "paused"},
		}}
}

func renderProjectsSetup(t *testing.T) string {
	commands := map[string]string{"slicer-init": "slicer init", "relay-roles-init": "slicer relay-roles init --render", "adj-init": "adj init", "adj-off": "registry: adj off"}
	adj := map[string]*bool{"adj-init": new(bool), "adj-off": new(bool)}
	*adj["adj-init"] = true
	app := func(step string, done bool) *App {
		b, _ := json.Marshal(daemon.ProjectSetupResult{Command: commands[step], Done: done, Adj: adj[step]})
		return fakeReplyApp(map[string]string{daemon.MethodProjectSetup: string(b)}, nil)
	}
	var steps []renderStep
	for _, step := range []string{"slicer-init", "relay-roles-init", "adj-init", "adj-off"} {
		steps = append(steps, renderStep{app(step, false), []string{"projects", "setup", "demo", step, "--dry-run"}})
	}
	for _, step := range []string{"slicer-init", "adj-init", "adj-off"} {
		steps = append(steps, renderStep{app(step, true), []string{"projects", "setup", "demo", step}})
	}
	return renderSteps(t, steps...)
}

// renderFakeReply shows a command whose daemon reply is canned, the way a new
// subcommand renders with no overlay test: add the method and its reply to
// fakeReplyApp's table here.
func renderFakeReply(t *testing.T) string {
	app := fakeReplyApp(map[string]string{daemon.MethodProjectsShow: `{"project":{"name":"demo","path":"/home/jon/code/squalor-xyz/demo","adj":true,"push":true,"cap":2,"check_command":"go vet ./... && go test ./..."},` +
		`"global":{"global_cap":4,"effective_global_cap":4,"daemon_idle_minutes":0,"effective_daemon_idle_minutes":30},` +
		`"slicer":{"config":{"check_command":"go test ./...","implement_finish":"handoff"},"matrix":null,"errors":[{"part":"matrix","code":"unavailable","message":"slicer relay-roles show failed"}]},` +
		`"adj":{"enabled":true,"config_file":true}}`}, nil)
	return renderSteps(t, renderStep{app, []string{"projects", "show", "demo"}})
}

// renderOK runs one command that must exit 0 with an empty stderr and returns
// its stdout.
func renderOK(t *testing.T, app *App, args ...string) string {
	t.Helper()
	code, out, errs := run(t, app, args...)
	if code != ExitOK || errs != "" {
		t.Fatalf("ork %s: exit %d, stderr %q", strings.Join(args, " "), code, errs)
	}
	return out
}

func renderMatrixCopy(t *testing.T, dry, stale bool) string {
	t.Helper()
	a, b := wouldChange("adjudicate"), wouldChange("slicer")
	a.Warnings = []string{noAdapterWarn}
	preview := daemon.MatrixCopyResult{From: "ork", Projects: []daemon.MatrixCopyProject{a, b}}
	written := daemon.MatrixCopyResult{From: "ork", Projects: []daemon.MatrixCopyProject{
		{Project: a.Project, Status: daemon.CopyChanged, Steps: a.Steps},
		{Project: b.Project, Status: daemon.CopyChanged, Steps: b.Steps},
	}}
	if stale {
		written.Partial = true
		written.Projects[0] = daemon.MatrixCopyProject{Project: a.Project, Status: daemon.CopyFailed, Error: &ipc.Error{Code: daemon.CodeStalePreview, Message: "the rows or rules the copy to adjudicate would write differ from the ones the preview showed: preview again, then copy"}}
	}
	var calls []daemon.MatrixCopyParams
	// Closed input shows each question on its own line, as readLine prints the
	// missing terminal newline on EOF. The refusal fixture writes with --yes.
	app := copyApp(t, &calls, preview, written, "")
	args := []string{"roles", "matrix", "copy", "ork", "--all"}
	if dry {
		args = append(args, "--dry-run")
	}
	if stale {
		args = append(args, "--yes")
	}
	code, out, errs := run(t, app, args...)
	want := ExitOK
	if stale {
		want = ExitFailure
	}
	if code != want || errs != "" {
		t.Fatalf("matrix copy render: exit %d, stderr %q", code, errs)
	}
	return out
}

// renderViewText returns the text of the named fixture.
func renderViewText(t *testing.T, name string) string {
	t.Helper()
	var names []string
	for _, view := range renderViews() {
		if view.name == name {
			return view.text(t)
		}
		names = append(names, view.name)
	}
	t.Fatalf("no render fixture %q; the fixtures are %s", name, strings.Join(names, ", "))
	return ""
}

// renderSelected returns the fixtures one render run writes: the ones named by
// -render-fixture, or the five default views when it is empty.
func renderSelected(t *testing.T, spec string) []string {
	t.Helper()
	if strings.TrimSpace(spec) == "" {
		var names []string
		for _, view := range renderViews() {
			if view.general {
				names = append(names, view.name)
			}
		}
		return names
	}
	var names []string
	for _, name := range strings.Split(spec, ",") {
		names = append(names, strings.TrimSpace(name))
	}
	return names
}

// rendersDir returns the directory -renders names. An empty or absolute value is
// used as given. A relative one resolves against the module root, the nearest
// parent of the working directory that holds go.mod, because go test runs the
// binary in the package directory (S770). With no go.mod it stays relative.
func rendersDir() (string, error) {
	if *renders == "" || filepath.IsAbs(*renders) {
		return *renders, nil
	}
	dir, err := os.Getwd()
	if err != nil {
		return "", err
	}
	for {
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			return filepath.Join(dir, *renders), nil
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return *renders, nil
		}
		dir = parent
	}
}

// TestRenderCLIViews runs the real command printers with existing CLI fixtures.
// With no flag it does no work and writes nothing.
func TestRenderCLIViews(t *testing.T) {
	if *renders == "" {
		return
	}
	outDir, err := rendersDir()
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range renderSelected(t, *renderFixture) {
		t.Run(name, func(t *testing.T) {
			text := renderViewText(t, name)
			if err := os.MkdirAll(outDir, 0o700); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(outDir, name+".txt"), []byte(text), 0o600); err != nil {
				t.Fatal(err)
			}
		})
	}
}

// renderFixtureNames are the fixtures that -render-fixture adds beside the five
// default files (adj 542, owner 2026-11-25).
var renderFixtureNames = []string{"projects-set", "projects-set-fields", "projects-set-refusals", "projects-show", "wave-start", "wave-start-finding", "status-queued-held", "status-engine", "summary-real", "projects-setup", "fake-reply", "matrix-copy-preview", "matrix-copy-ask", "matrix-copy-stale-preview", "wait-block", "wait-lines", "wait-stop", "wait-wake", "status-release-target", "summary-release-target", "spec-draft", "spec-draft-apply", "stats-friction", "status-rebuild-building", "status-rebuild-queued", "status-rebuild-released", "api", "api-tests", "feedback", "stats-usage", "stats-score", "stats-trial", "report-html", "report-live", "report-text-400", "dashboard-html", "dashboard-live", "dashboard-text", "dashboard-text-400", "dashboard-static", "dashboard-run-detail", "dashboard-help", "auto-status", "auto-pass", "handoff-resume", "handoff-note", "status-daemon-path", "projects-show-check-tools", "projects-show-no-daemon-path", "refile", "dashboard-partial-text", "dashboard-empty-text", "settings", "daemon-status", "api-pyinspect", "api-spec-no-decision-log", "dismiss", "retry-local-chain", "api-color", "handoff-save", "ai-tick-skill", "api-refs-guards", "api-moved"}

// TestCLIRenderFixtureFilesCoverEveryFixture keeps the engine's table of the
// files each fixture prints in step with renderViews (S678, adj 729): every
// fixture has an entry with a file, every entry names a fixture, and every file
// is a non-test source file of this package or, for the dashboard pages, of
// internal/relayreport (S1100, owner decision 2026-12-04).
func TestCLIRenderFixtureFilesCoverEveryFixture(t *testing.T) {
	fixtures := make(map[string]bool)
	for _, view := range renderViews() {
		fixtures[view.name] = true
	}
	entries := make(map[string][]string)
	for _, entry := range engine.CLIRenderFixtureFiles() {
		if !fixtures[entry.Fixture] {
			t.Errorf("the table names %q, which is not a fixture of renderViews", entry.Fixture)
		}
		if _, dup := entries[entry.Fixture]; dup {
			t.Errorf("the table lists %q twice", entry.Fixture)
		}
		entries[entry.Fixture] = entry.Files
	}
	if !reflect.DeepEqual(entries["stats-usage"], []string{"internal/cli/stats.go"}) {
		t.Errorf("stats-usage files = %v, want [internal/cli/stats.go]", entries["stats-usage"])
	}
	for _, view := range renderViews() {
		files := entries[view.name]
		if len(files) == 0 {
			t.Errorf("fixture %q has no file in the table", view.name)
		}
		for _, file := range files {
			dir, base := filepath.Split(file)
			local := map[string]string{"internal/cli/": base, "internal/relayreport/": filepath.Join("..", "relayreport", base)}[dir]
			if !engine.CLIFixturePathAllowed(file) {
				t.Errorf("fixture %q lists %q, which is not a non-test .go file directly under internal/cli or internal/relayreport", view.name, file)
				continue
			}
			if info, err := os.Stat(local); err != nil || !info.Mode().IsRegular() {
				t.Errorf("fixture %q lists %q, which does not exist: %v", view.name, file, err)
			}
		}
	}
}

func TestUIPassBriefListsEveryRenderFixture(t *testing.T) {
	brief, err := engine.BuildBrief(engine.BriefInput{
		RenderCLI: true,
		Role:      engine.RoleUI, SliceID: "S607", Worktree: "/worktree",
		TempDir: "/temp", ReportPath: "/temp/ui.md", SliceJSON: `{"id":"S607"}`,
	})
	if err != nil {
		t.Fatal(err)
	}
	_, rest, ok := strings.Cut(brief, "The names are the five above (without .txt) and ")
	if !ok {
		t.Fatal("UI brief lacks fixture list opening")
	}
	list, _, ok := strings.Cut(rest, ". ork's approval card lists every `.txt` file in the renders directory")
	if !ok {
		t.Fatal("UI brief lacks fixture list ending")
	}
	names := make(map[string]bool)
	for _, part := range strings.Split(list, ", ") {
		for _, name := range strings.Split(strings.TrimPrefix(part, "and "), " and ") {
			names[name] = true
		}
	}
	for _, name := range renderFixtureNames {
		if !names[name] {
			t.Errorf("UI brief fixture list lacks %q", name)
		}
	}
}

func TestRenderFixtureDocsListEveryFixture(t *testing.T) {
	for _, doc := range []struct {
		name string
		end  string
	}{
		{name: "guide.md", end: "A view of several commands"},
		{name: "design.md", end: "With no flag it writes"},
	} {
		t.Run(doc.name, func(t *testing.T) {
			data, err := os.ReadFile(filepath.Join("..", "..", "docs", doc.name))
			if err != nil {
				t.Fatal(err)
			}
			_, rest, ok := strings.Cut(string(data), "`-render-fixture NAME[,NAME...]`")
			if !ok {
				t.Fatal("render fixture list lacks opening")
			}
			list, _, ok := strings.Cut(rest, doc.end)
			if !ok {
				t.Fatal("render fixture list lacks ending")
			}
			for _, name := range renderFixtureNames {
				t.Run(name, func(t *testing.T) {
					if !strings.Contains(list, "`"+name+"`") {
						t.Errorf("docs/%s render fixture list lacks exact name %q", doc.name, name)
					}
				})
			}
		})
	}
}

func TestCLIRenderFlagWritesFiles(t *testing.T) {
	if flag.Lookup("renders") == nil {
		t.Fatal("missing -renders test flag")
	}
	if flag.Lookup("render-fixture") == nil {
		t.Fatal("missing -render-fixture test flag")
	}
	defaults := []string{"help.txt", "show.txt", "status-summary-long.txt", "status-summary.txt", "status.txt"}
	type renderCase struct {
		name    string
		args    []string
		want    []string
		failure string // text the failing run must print
	}
	cases := []renderCase{
		{name: "unset", want: []string{}},
		{name: "set", args: []string{"-renders"}, want: defaults},
		{name: "two", args: []string{"-renders", "-render-fixture", "wave-start,projects-set"}, want: []string{"projects-set.txt", "wave-start.txt"}},
		{name: "unknown", args: []string{"-renders", "-render-fixture", "nope"}, failure: `no render fixture "nope"`},
		{name: "fixture without renders", args: []string{"-render-fixture", "wave-start"}, want: []string{}},
	}
	for _, name := range renderFixtureNames {
		cases = append(cases, renderCase{name: name, args: []string{"-renders", "-render-fixture", name}, want: []string{name + ".txt"}})
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
			defer cancel()
			args := []string{"-test.run=^TestRenderCLIViews$"}
			for i := 0; i < len(tc.args); i++ {
				args = append(args, tc.args[i])
				if tc.args[i] == "-renders" {
					args = append(args, dir)
				}
			}
			cmd := exec.CommandContext(ctx, os.Args[0], args...)
			cmd.Dir = dir
			out, err := cmd.CombinedOutput()
			if tc.failure != "" {
				if err == nil || !strings.Contains(string(out), tc.failure) {
					t.Fatalf("render command: %v, want it to fail with %q\n%s", err, tc.failure, out)
				}
				return
			}
			if err != nil {
				t.Fatalf("render command: %v\n%s", err, out)
			}
			entries, err := os.ReadDir(dir)
			if err != nil {
				t.Fatal(err)
			}
			names := []string{}
			for _, entry := range entries {
				names = append(names, entry.Name())
			}
			if !reflect.DeepEqual(names, tc.want) {
				t.Fatalf("render files %q, want %q", names, tc.want)
			}
			for _, name := range names {
				text, err := os.ReadFile(filepath.Join(dir, name))
				if err != nil {
					t.Fatal(err)
				}
				if strings.TrimSpace(string(text)) == "" {
					t.Errorf("%s is empty", name)
				}
				if strings.ContainsRune(string(text), '\x1b') {
					t.Errorf("%s contains ANSI escapes", name)
				}
				if name == "status-summary.txt" && !strings.Contains(string(text), "  S7 First\n") {
					t.Errorf("short summary used another fixture: %s", text)
				}
				if name == "status-summary-long.txt" && !strings.Contains(string(text), "  S7 Review the complete summary") {
					t.Errorf("long summary used another fixture: %s", text)
				}
			}
		})
	}
}

// A -renders path that does not exist is created, with its parents (S700, adj 742).
func TestCLIRenderFlagCreatesRendersDir(t *testing.T) {
	work := t.TempDir()
	path := filepath.Join(work, "missing", "r")
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestRenderCLIViews$", "-renders", path, "-render-fixture", "wave-start")
	cmd.Dir = work
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("render command: %v\n%s", err, out)
	}
	entries, err := os.ReadDir(path)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, entry := range entries {
		names = append(names, entry.Name())
	}
	if !reflect.DeepEqual(names, []string{"wave-start.txt"}) {
		t.Fatalf("render files %q, want only wave-start.txt", names)
	}
	text, err := os.ReadFile(filepath.Join(path, "wave-start.txt"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.TrimSpace(string(text)) == "" {
		t.Error("wave-start.txt is empty")
	}
}

// A relative -renders path resolves against the module root, not the package
// directory the test binary runs in (S770, S771, S772).
func TestCLIRenderFlagResolvesRelativeRendersDir(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "go.mod"), []byte("module x\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	pkg := filepath.Join(root, "internal", "pkg")
	if err := os.MkdirAll(pkg, 0o700); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestRenderCLIViews$", "-renders", ".scratch/r", "-render-fixture", "wave-start")
	cmd.Dir = pkg
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("render command: %v\n%s", err, out)
	}
	text, err := os.ReadFile(filepath.Join(root, ".scratch", "r", "wave-start.txt"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.TrimSpace(string(text)) == "" {
		t.Error("wave-start.txt is empty")
	}
	if _, err := os.Stat(filepath.Join(pkg, ".scratch")); !os.IsNotExist(err) {
		t.Errorf("the package directory has a .scratch directory: stat error %v", err)
	}
	// An absolute path is used as given, even below a module root.
	abs := filepath.Join(t.TempDir(), "abs")
	cmd = exec.CommandContext(ctx, os.Args[0], "-test.run=^TestRenderCLIViews$", "-renders", abs, "-render-fixture", "wave-start")
	cmd.Dir = pkg
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("render command with an absolute path: %v\n%s", err, out)
	}
	if _, err := os.Stat(filepath.Join(abs, "wave-start.txt")); err != nil {
		t.Errorf("an absolute -renders path was not used as given: %v", err)
	}
}

// assertRenderLine checks that one fixture's view has the literal line.
func assertRenderLine(t *testing.T, fixture, line string) {
	t.Helper()
	text := renderViewText(t, fixture)
	if !strings.Contains("\n"+text, "\n"+line+"\n") {
		t.Fatalf("%s lacks the line %q:\n%s", fixture, line, text)
	}
}

// The projects-set-fields result lines.
func TestRenderProjectsSetFieldsFixture(t *testing.T) {
	for _, line := range []string{
		`updated demo: notify_command="ntfy-send", wake_commit=on, file_later=on, wake_refile=on, muted=on, auto_land=off, auto_answer=on, auto_answer_routine=on, auto_rebuild=on`,
		`updated demo: help_command="make help", report_artifact=123e4567-e89b-12d3-a456-426614174000, reviewer_scripts="check.py", spec_check_rows="r16,r24", feedback_for="slicer,some-cli", ui_pass_rows="r36,r14"`,
		`updated demo: worktree_pattern=".worktrees/{id_lower}", branch_pattern="{id_lower}", check_command="make test", build_command="make build", round_check_command="make fast", contract_probe="make contract", slicer_check_command="make slicer-check", check_minutes=9`,
		`updated demo: budget_minutes=30, budget_tokens=5000, spec_ahead_buffer=3, local_trial=S:3`,
		`updated demo: permissions=reviewer:read-only, vendor_env=codex:K`,
	} {
		assertRenderLine(t, "projects-set-fields", line)
	}
}

// The projects set summary line.
func TestRenderProjectsSetFixture(t *testing.T) {
	assertRenderLine(t, "projects-set", `updated demo: push=on, bell=off, ui_doc="docs/ui.md", ui_pass_skills="frontend-design,ux-review", cap=3, permissions=implementer: 1 pattern added, 1 already listed (preset go)`)
}

// Each case is the call and the summary line the projects-set fixture holds
// for one flag. The no-keys case is the label an emptied vendor prints (S192);
// the list-flags case is the call with --env-line and --ref-bundle and the
// summary words it prints for them (S1431).
func TestRenderProjectsSetFixtureFlags(t *testing.T) {
	for _, tc := range []struct{ name, call, summary string }{
		{"TestRenderProjectsSetFixtureNoKeysLabel", "$ ork projects set demo --unset-vendor-env 'codex:K'", "updated demo: vendor_env=codex:(no keys)"},
		{"TestRenderProjectsSetFixtureListFlags", "$ ork projects set demo --env-line 'Go 1.27' --env-line 'Shell: zsh' --ref-bundle /home/jon/code/squalor-xyz/slicer/src/slicer/errors.py --ref-bundle /home/jon/code/squalor-xyz/slicer/src/slicer/cli_track.py", "updated demo: environment_lines=2 lines, ref_bundle=2 files"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			assertRenderLine(t, "projects-set", tc.call)
			assertRenderLine(t, "projects-set", tc.summary)
		})
	}
}

// The list rows of projects show (S1431): the ref bundle, environment line and
// permission rows, and no vendor_env value.
func TestRenderProjectsShowFixture(t *testing.T) {
	text := renderViewText(t, "projects-show")
	if first, _, _ := strings.Cut(text, "\n"); first != "$ ork projects show demo" {
		t.Errorf("first line = %q, want the command", first)
	}
	var rows [][]string
	for _, line := range strings.Split(text, "\n") {
		rows = append(rows, strings.Fields(line))
	}
	for _, want := range [][]string{
		{"ref_bundle", "/home/jon/code/squalor-xyz/slicer/src/slicer/errors.py"},
		{"ref_bundle", "/home/jon/code/squalor-xyz/slicer/src/slicer/cli_track.py"},
		{"auto", "off"},
		{"environment_line", "Go", "1.27"},
		{"environment_line", "Shell:", "zsh"},
		{"permission", "implementer:", "allow", "Bash(go", "test*)"},
		{"permission", "reviewer:", "read-only"},
	} {
		if !slices.ContainsFunc(rows, func(row []string) bool { return slices.Equal(row, want) }) {
			t.Errorf("projects-show lacks the row %q:\n%s", want, text)
		}
	}
	if strings.Contains(text, showSecret) {
		t.Errorf("projects-show prints a vendor_env value:\n%s", text)
	}
	// The UI brief reads this list from the worktree.
	if !slices.Contains(renderFixtureNames, "projects-show") {
		t.Error("renderFixtureNames lacks projects-show")
	}
}

// Each case is one line of one fixture. The comment on a case says what the
// line is.
func TestRenderFixtureLine(t *testing.T) {
	for _, tc := range []struct{ name, fixture, line string }{
		// The run error: the no-check refusal of ork run.
		{"TestRenderProjectsSetRefusalsFixture", "projects-set-refusals", "ork: project demo: no check command: ork refuses to start a run (fix: slicer config check_command CMD, ork projects set demo --check CMD, or start with --allow-no-check)"},
		// The S337 line a wave start prints with no terminal and no --yes.
		{"TestRenderWaveStartFixture", "wave-start", "not started: input is not a terminal to confirm on; rerun with --yes, or with --questions to see the spec questions"},
		// A queued run's row.
		{"TestRenderStatusQueuedHeldFixture", "status-queued-held", "  ork-20261125-131040-71aa S510 queued"},
		// A held item with a real-length title, wrapped to its own line.
		{"TestRenderSummaryRealFixture", "summary-real", "  S512 Rewrite the launcher configuration so a self-host daemon keeps its build"},
		// The confirmation line of a projects setup step that ran.
		{"TestRenderProjectsSetupFixture", "projects-setup", "ran: adj init (adj on)"},
		// A line of projects show, which the fake daemon reply made.
		{"TestRenderFakeReplyFixture", "fake-reply", "unavailable  slicer relay-roles show failed (unavailable)"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			assertRenderLine(t, tc.fixture, tc.line)
		})
	}
}

// The daemon's refusal of an unknown role (S192): the call exits 1 and the
// stderr line starts with the permissions key and lists the valid roles.
func TestRenderProjectsSetRefusalsFixturePermissionsKey(t *testing.T) {
	assertRenderLine(t, "projects-set-refusals", "$ ork projects set demo --allow 'bogus=Read' (exit 1)")
	assertRenderLine(t, "projects-set-refusals", `ork: permissions.bogus: unknown role "bogus" (roles: architect, gate, implementer, reviewer, spec-check, spec-draft, ui)`)
}

// The held line of an item the spec check holds on a Check finding, and the
// started line of the item that stays in the wave.
func TestRenderWaveStartFindingFixture(t *testing.T) {
	assertRenderLine(t, "wave-start-finding", `held: S501: Check entry "q quit": first word "q" is not a runnable command`)
	text := renderViewText(t, "wave-start-finding")
	if !strings.Contains(text, "S502 ork-20261125-131040-71aa queued\n") {
		t.Errorf("wave-start-finding does not list S502 as started:\n%s", text)
	}
	if strings.Contains(text, "S501 ork-") {
		t.Errorf("wave-start-finding lists the held S501 as started:\n%s", text)
	}
	if strings.Contains(text, "Start this wave?") {
		t.Errorf("wave-start-finding has a confirm prompt:\n%s", text)
	}
}

// The relay row of the engine fixture.
func TestRenderStatusEngineFixture(t *testing.T) {
	assertRenderLine(t, "status-engine", "  relay run-20261125-aa S261 active (5 steps, 1 running)")
	// The next: command prints in backticks, like the other command hints (S689, adj 704).
	assertRenderLine(t, "status-engine", "    next: `ork answer ork-20261125-120000-aa01 TEXT`")
	// The two slot-wait rows are in the status-queued-held and status-release-target fixtures.
	assertRenderLine(t, "status-queued-held", "    next: `ork retry ork-20261125-101500-5c1d`")
	assertRenderLine(t, "status-release-target", "    next: `ork retry ork-20261125-100200-cc03`")
	for _, name := range []string{"status-engine", "status-queued-held", "status-release-target"} {
		for _, line := range strings.Split(renderViewText(t, name), "\n") {
			if strings.HasPrefix(line, "    next: ork") {
				t.Errorf("%s has a bare next: command: %q", name, line)
			}
		}
	}
}

// ork show prints the next: command in backticks, in the summary and again
// after the pending report (S689, adj 704). ork wait keeps its bare line.
func TestRenderShowFixtureNextIsBackticked(t *testing.T) {
	text := renderViewText(t, "show")
	if n := strings.Count("\n"+text, "\nnext: `ork retry r1`\n"); n != 2 {
		t.Errorf("show has %d lines next: `ork retry r1`, want 2:\n%s", n, text)
	}
	for _, line := range strings.Split(text, "\n") {
		if strings.HasPrefix(line, "next: ork") {
			t.Errorf("show has a bare next: command: %q", line)
		}
	}
}

// The release target line of a run with a target and a planned wave, and of a
// run with a target only. The run with neither prints no such line (S673, adj 728).
func TestRenderStatusReleaseTargetFixture(t *testing.T) {
	assertRenderLine(t, "status-release-target", "    release target: v1.2, planned wave 2")
	assertRenderLine(t, "status-release-target", "    release target: v1.1")
	text := renderViewText(t, "status-release-target")
	if n := strings.Count(text, "release target:"); n != 2 {
		t.Errorf("status-release-target has %d release target lines, want 2:\n%s", n, text)
	}
}

// The Next rows of a summary: a release target and wave, a pass only, and
// neither (S673, adj 728).
func TestRenderSummaryReleaseTargetFixture(t *testing.T) {
	assertRenderLine(t, "summary-release-target", "  S12 Show the release target on the approval card (v1.2, wave 2)")
	assertRenderLine(t, "summary-release-target", "  S13 Name the release target fixtures (v1.1)")
	assertRenderLine(t, "summary-release-target", "  S14 Plan the next wave")
}

// renderStepTexts splits a view into the text of each step, header included.
func renderStepTexts(t *testing.T, fixture string, want int) []string {
	t.Helper()
	text := renderViewText(t, fixture)
	steps := strings.Split("\n"+text, "\n$ ork ")[1:]
	if len(steps) != want {
		t.Fatalf("%s has %d steps, want %d:\n%s", fixture, len(steps), want, text)
	}
	return steps
}

func TestRenderAPIMovedFixture(t *testing.T) {
	steps := renderStepTexts(t, "api-moved", 3)
	for i, want := range []string{"api moved", "api moved --json", "api moved"} {
		if header, _, _ := strings.Cut(steps[i], "\n"); header != want {
			t.Errorf("step %d header %q, want %q", i+1, header, want)
		}
	}
	after := func(step string) string {
		parts := strings.SplitN(step, "\n", 4)
		if len(parts) != 4 {
			t.Fatalf("step has no merge-base line:\n%s", step)
		}
		return parts[3]
	}
	wantText := "counts: removed 5, added 6, matched 4, unmatched removed 1, unmatched added 2\n" +
		"draw.go: order differs, 1 lines out of order\n" +
		"unmatched removed:\n" +
		"sample.go:7  func TestDraw(t *testing.T) {}\n" +
		"unmatched added:\n" +
		"sample.go:3  func TestDraw(t *testing.T) { _ = t }\n" +
		"draw.go:5  // Draw moved here.\n" +
		"not read: blob.bin\n"
	if got := after(steps[0]); got != wantText {
		t.Errorf("step 1 after merge-base = %q, want %q", got, wantText)
	}
	var doc movedDoc
	if _, body, _ := strings.Cut(steps[1], "\n"); true {
		if err := json.Unmarshal([]byte(body), &doc); err != nil {
			t.Fatalf("step 2 is not JSON: %v\n%s", err, steps[1])
		}
	}
	if doc.Removed != 5 || doc.Added != 6 || doc.Matched != 4 || doc.OrderKept || doc.Cut != 0 {
		t.Errorf("step 2 counts = removed %d added %d matched %d order_kept %v cut %d, want 5, 6, 4, false, 0", doc.Removed, doc.Added, doc.Matched, doc.OrderKept, doc.Cut)
	}
	// Presence check: decode the zero-valued keys as pointers so a missing
	// or null order_kept / cut does not pass as the expected zero value.
	var presence struct {
		OrderKept *bool `json:"order_kept"`
		Cut       *int  `json:"cut"`
	}
	if _, body, _ := strings.Cut(steps[1], "\n"); true {
		if err := json.Unmarshal([]byte(body), &presence); err != nil {
			t.Fatalf("step 2 is not JSON: %v\n%s", err, steps[1])
		}
	}
	if presence.OrderKept == nil || *presence.OrderKept {
		t.Errorf("step 2 order_kept = %v, want present and false", presence.OrderKept)
	}
	if presence.Cut == nil || *presence.Cut != 0 {
		t.Errorf("step 2 cut = %v, want present and 0", presence.Cut)
	}
	if !reflect.DeepEqual(doc.OutOfOrder, []movedOrder{{Path: "draw.go", Count: 1}}) {
		t.Errorf("step 2 out_of_order = %v, want one draw.go entry with count 1", doc.OutOfOrder)
	}
	if !reflect.DeepEqual(doc.NotRead, []string{"blob.bin"}) {
		t.Errorf("step 2 not_read = %v, want only blob.bin", doc.NotRead)
	}
	if got := after(steps[2]); got != "no changes\n" {
		t.Errorf("step 3 after merge-base = %q, want %q", got, "no changes\n")
	}
}

// requireRender fails for each string the text lacks (or, with absent set, has).
func requireRender(t *testing.T, label, text string, absent bool, parts ...string) {
	t.Helper()
	for _, part := range parts {
		if strings.Contains(text, part) == absent {
			if absent {
				t.Errorf("%s has %q:\n%s", label, part, text)
			} else {
				t.Errorf("%s lacks %q:\n%s", label, part, text)
			}
		}
	}
}

// The prompt mode of ork spec draft, the --answer notices and the no-terminal
// refusal (S743, adj 763). It uses strings.Contains; the harness echoes each typed
// answer after its prompt, and TestRenderSpecDraftFixtureEchoesAnswers checks it.
func TestRenderSpecDraftFixture(t *testing.T) {
	steps := renderStepTexts(t, "spec-draft", 3)
	prompts, notices, refused := steps[0], steps[1], steps[2]
	for i, step := range steps {
		if !strings.HasPrefix(step, "spec draft ork S1") {
			t.Errorf("step %d has no $ ork spec draft ork S1 header: %q", i+1, step)
		}
	}
	requireRender(t, "prompt step", prompts, false,
		"Spec draft of S1 (nothing is written until you answer y):",
		"== Why ==", "Current:", "New:", "Apply Why? [y/N]",
		"Skipped Implement", "Applied Why (uncommitted)", "Applied Check (uncommitted)",
		"Problem: b.go is not in the checkout", "Files has a problem and cannot be applied.",
		"Owner needed:\n", "Which store?", "2 of 5 sections applied")
	requireRender(t, "prompt step", prompts, true, "Applied Implement", "Apply Files?", "Apply Failing tests?", "(exit")
	failing := strings.Index(prompts, "== Failing tests ==")
	if failing < 0 || !strings.Contains(prompts[failing:], "unchanged") {
		t.Errorf("prompt step lacks unchanged under == Failing tests ==:\n%s", prompts)
	}
	if owner, store := strings.Index(prompts, "Owner needed:"), strings.Index(prompts, "Which store?"); owner < 0 || store < owner {
		t.Errorf("Which store? must follow Owner needed::\n%s", prompts)
	}

	why := strings.Index(notices, "== Why ==")
	if why < 0 {
		t.Fatalf("notice step has no Why section:\n%s", notices)
	}
	for _, notice := range []string{"filed in adj: cache.store (adj 42)", "already decided in adj: cli.flag (adj 77); not changed"} {
		if at := strings.Index(notices, notice); at < 0 || at > why {
			t.Errorf("notice %q must print before == Why == (at %d, Why at %d):\n%s", notice, at, why, notices)
		}
	}

	if header, _, _ := strings.Cut(refused, "\n"); header != "spec draft ork S1 (exit 1)" {
		t.Errorf("no-terminal step header %q, want it to end (exit 1)", header)
	}
	requireRender(t, "no-terminal step", refused, false, "needs a terminal")
	requireRender(t, "no-terminal step", refused, true, "== Why ==", "Applied")
}

// The harness echoes each typed answer after its prompt, as a terminal does
// (S756): the answer shares the prompt's line and the result is on the next.
func TestRenderSpecDraftFixtureEchoesAnswers(t *testing.T) {
	steps := renderStepTexts(t, "spec-draft", 3)
	prompts, notices, refused := steps[0], steps[1], steps[2]
	lines := strings.Split(prompts, "\n")
	lineAfter := func(line string) string {
		for i, l := range lines {
			if l == line {
				if i+1 < len(lines) {
					return lines[i+1]
				}
				return ""
			}
		}
		t.Errorf("prompt step has no line %q:\n%s", line, prompts)
		return ""
	}
	if got := lineAfter("Apply Why? [y/N] y"); got != "Applied Why (uncommitted)" {
		t.Errorf("line after Apply Why? [y/N] y is %q, want Applied Why (uncommitted)", got)
	}
	if got := lineAfter("Apply Implement? [y/N] n"); got != "Skipped Implement" {
		t.Errorf("line after Apply Implement? [y/N] n is %q, want Skipped Implement", got)
	}
	if got := lineAfter("Apply Check? [y/N] y"); !strings.HasPrefix(got, "Applied Check") {
		t.Errorf("line after Apply Check? [y/N] y is %q, want Applied Check", got)
	}
	if !slices.Contains(strings.Split(notices, "\n"), "Apply Why? [y/N] n") {
		t.Errorf("--answer step lacks the line Apply Why? [y/N] n:\n%s", notices)
	}
	requireRender(t, "no-terminal step", refused, true, "Apply")
}

// ork spec draft --apply: the sections applied, nothing to apply, a daemon
// refusal and the --json usage error (S743, adj 763), then --apply --check for
// one id (S808), two ids with one held and two ids with a question (S847).
func TestRenderSpecDraftApplyFixture(t *testing.T) {
	steps := renderStepTexts(t, "spec-draft-apply", 7)
	applied, nothing, refused, usage := steps[0], steps[1], steps[2], steps[3]
	requireRender(t, "applied step", applied, false,
		"Spec draft of S1:", "Failing tests: unchanged",
		"Problem in Files: b.go is not in the checkout", "Files has a problem and cannot be applied.",
		"Applied Why (uncommitted)", "Applied Implement (uncommitted)", "Applied Check (uncommitted)",
		"3 of 5 sections applied", "Owner needed:")
	requireRender(t, "nothing-to-apply step", nothing, false, "0 of 2 sections applied")
	requireRender(t, "nothing-to-apply step", nothing, true, "Applied", "(exit")
	if header, _, _ := strings.Cut(refused, "\n"); !strings.HasSuffix(header, "--apply (exit 1)") {
		t.Errorf("refusal step header %q, want it to end (exit 1)", header)
	}
	requireRender(t, "refusal step", refused, false, "ork: spec changed since the draft")
	requireRender(t, "refusal step", refused, true, "Applied")
	if header, _, _ := strings.Cut(usage, "\n"); !strings.HasSuffix(header, "--apply --json (exit 2)") {
		t.Errorf("usage step header %q, want it to end (exit 2)", header)
	}
	requireRender(t, "usage step", usage, false, "--apply cannot be used with --json")
	checked := steps[4]
	if header, _, _ := strings.Cut(checked, "\n"); header != "spec draft ork S1 --apply --check" {
		t.Errorf("check step header %q", header)
	}
	requireRender(t, "check step", checked, false,
		"Applied Why (uncommitted)", "Applied Implement (uncommitted)", "Applied Check (uncommitted)",
		"3 of 5 sections applied", "S1: ready")
	requireRender(t, "check step", checked, true, "Apply Why? [y/N]")
	held, question := steps[5], steps[6]
	for label, step := range map[string]string{"held step": held, "question step": question} {
		if header, _, _ := strings.Cut(step, "\n"); header != "spec draft ork S1 S2 --apply --check" {
			t.Errorf("%s header %q", label, header)
		}
	}
	requireRender(t, "held step", held, false,
		"S1: ready", "held: S2: the Check section names no command", "S2: held",
		"S1: ready\n\nSpec draft of S2:")
	requireRender(t, "question step", question, false,
		"S1 QUESTION:\n  Question: Which store?\n\nSpec draft of S2:", "S2: ready")
	for i, step := range steps {
		requireRender(t, fmt.Sprintf("step %d", i+1), step, true, "Apply Why? [y/N]")
	}
}

func TestRenderFeedbackFixture(t *testing.T) {
	steps := renderStepTexts(t, "feedback", 9)
	headers := []string{"feedback ork --tool slicer --kind friction", "feedback ork --tool slicer --kind friction", "feedback ork --tool slicer --kind friction",
		"feedback inbox", "feedback accept k", "feedback merge k j", "feedback drop k",
		"feedback consolidate ork", "feedback consolidate ork --apply S41"}
	want := []string{
		"staged k for slicer\n",
		"S190 in slicer is already filed\n",
		"already asked as adj #12 in slicer\n",
		"k  slicer  friction  slicer  reports 1  runs 1  Print the id\n",
		// stdout (the reply) comes before stderr (the entry, the question and the echo) in a render.
		"filed S190 in slicer\nk  slicer  friction  slicer  reports 1  runs 1  Print the id\npublish to slicer? [y/N] y\n",
		"merged k into j\n",
		"dropped k\n",
		"keep S41: Print the id\n  retire S42: Print the id twice\n  retire S43: Print it once more\nconfirm with: ork feedback consolidate ork --apply S41\n",
		"retired S42, S43 into S41 in ork\n",
	}
	for i, step := range steps {
		header, body, _ := strings.Cut(step, "\n")
		if !strings.HasPrefix(header, headers[i]) {
			t.Errorf("step %d header %q, want %q", i+1, header, headers[i])
		}
		if strings.Contains(header, "(exit") {
			t.Errorf("step %d header carries an exit: %s", i+1, header)
		}
		if body != want[i] {
			t.Errorf("step %d body = %q, want %q", i+1, body, want[i])
		}
	}
}

// ork stats --friction: the report with its tables and drafts, and the empty
// report (S768, adj 781).
func TestRenderStatsFrictionFixture(t *testing.T) {
	steps := renderStepTexts(t, "stats-friction", 2)
	report, empty := steps[0], steps[1]
	if header, _, _ := strings.Cut(report, "\n"); header != "stats p --friction" {
		t.Errorf("report step header %q, want stats p --friction", header)
	}
	requireRender(t, "report step", report, false,
		"friction: 4 events in 3 runs, 15.5 minutes", "per day", "per run", "drafts",
		"state: open", "where: Needs you in ork status",
		"key: ", "tool feedback: 1. ork | tool: ork | kind: friction")
	requireRender(t, "report step", report, true, "(exit", "no friction recorded", "drafts (file or drop)")
	if header, _, _ := strings.Cut(empty, "\n"); header != "stats p --friction" {
		t.Errorf("empty step header %q, want stats p --friction", header)
	}
	if _, body, _ := strings.Cut(empty, "\n"); body != "no friction recorded\n" {
		t.Errorf("empty step prints %q, want exactly no friction recorded", body)
	}
	requireRender(t, "empty step", empty, true, "per day", "(exit")
}

func TestRenderStatsUsageFixture(t *testing.T) {
	steps := renderStepTexts(t, "stats-usage", 2)
	for i, step := range steps {
		if header, _, _ := strings.Cut(step, "\n"); header != "stats p --usage" {
			t.Errorf("step %d header %q, want stats p --usage", i+1, header)
		}
	}
	requireRender(t, "report step", steps[0], false,
		"usage: 3 runs", "role", "$1.25", "exits", "out_of_credits",
		"rounds per run", "fix rounds with no fix finding: 1", "findings",
		"local models", "served-x")
	requireRender(t, "report step", steps[0], true, "(exit", "no usage recorded")
	if _, body, _ := strings.Cut(steps[1], "\n"); body != "no usage recorded\n" {
		t.Errorf("empty step prints %q, want exactly no usage recorded", body)
	}
}

// ork api outline, sym, files and spec on one sample file and slice (S832; adj
// 823, adj 824). The first three print their goldens; spec prints the S834 text
// of a real-shaped slice. Then ork api config (S983, adj 983; S1375) prints a
// string, a list, the --json form and a key slicer refuses.
func TestRenderAPIFixture(t *testing.T) {
	steps := renderStepTexts(t, "api", 15)
	headers := []string{"api outline sample.go", "api sym Draw", "api files S1", "api spec S10",
		"api config done_dir", "api config changelog_categories",
		"api config changelog_categories --json", "api config nosuch (exit 1)",
		"api spec S10 --root /outside (exit 2)", "api refs Draw", "api changed", "api moved",
		"api run-split echo hi", "api run-split touch made.txt (exit 1)", "api worktree outline sample.go (exit 1)"}
	bodies := make([]string, len(steps))
	for i, step := range steps {
		header, body, _ := strings.Cut(step, "\n")
		if header != headers[i] {
			t.Errorf("step %d header %q, want %q", i+1, header, headers[i])
		}
		bodies[i] = body
	}
	for i, name := range []string{"cli-api-outline.txt", "cli-api-sym.txt", "cli-api-files.txt"} {
		want, err := os.ReadFile(filepath.Join("..", "..", "testdata", "golden", name))
		if err != nil {
			t.Fatal(err)
		}
		if bodies[i] != string(want) {
			t.Errorf("step %d prints\n%s\nwant %s:\n%s", i+1, bodies[i], name, want)
		}
	}
	requireRender(t, "spec step", bodies[3], false,
		"## Why", "## Files", "## Cited decisions",
		"- adj 12 (key changelog.correct-entry, decided): Corrections edit the entry")
	requireRender(t, "spec step", bodies[3], true, "## Git", "Not in this slice")
	// S2076: a --root outside the worktree is a usage error that names the flag (adj 1330).
	requireRender(t, "usage step", bodies[8], false, ": --root /outside", "is not the worktree or a folder inside it")
	if want := "landed\n"; bodies[4] != want {
		t.Errorf("config done_dir step prints %q, want %q", bodies[4], want)
	}
	if want := "[\"Added\",\"Fixed\"]\n"; bodies[5] != want {
		t.Errorf("config changelog_categories step prints %q, want %q", bodies[5], want)
	}
	requireRender(t, "config --json step", bodies[6], false, `"key": "changelog_categories"`, `"Added"`)
	if !strings.HasPrefix(bodies[7], "ork:") {
		t.Errorf("config nosuch step does not start with ork:\n%s", bodies[7])
	}
	requireRender(t, "config nosuch step", bodies[7], false, "is not a config key")
	requireRender(t, "refs step", bodies[9], false, "sample.go")
	requireRender(t, "changed step", bodies[10], false, "sample.go")
	requireRender(t, "moved step", bodies[11], false, "order kept")
	if want := "stdout:\nhi\nstderr:\nexit: 0\n"; bodies[12] != want {
		t.Errorf("run-split echo step prints %q, want %q", bodies[12], want)
	}
	if !strings.HasPrefix(bodies[13], "not run:") {
		t.Errorf("run-split touch step does not start with not run:;\n%s", bodies[13])
	}
	requireRender(t, "worktree step", bodies[14], false, "go build exited 1", "sample: build failed")
}

// The api-refs-guards fixture renders ork api refs --guards as text and JSON
// on a sample file with a range loop, an if, an else, a case and a use under
// no condition (S1942).
func TestRenderAPIRefsGuardsFixture(t *testing.T) {
	steps := renderStepTexts(t, "api-refs-guards", 2)
	if want := "api refs slot --guards"; !strings.HasPrefix(steps[0], want+"\n") {
		header, _, _ := strings.Cut(steps[0], "\n")
		t.Errorf("step 1 header %q, want %q", header, want)
	}
	if want := "api refs slot --guards --json"; !strings.HasPrefix(steps[1], want+"\n") {
		header, _, _ := strings.Cut(steps[1], "\n")
		t.Errorf("step 2 header %q, want %q", header, want)
	}
	wantBody := "guards.go:6  Run\n    range runs\n    if r < 2\nguards.go:11  Run\n    else of if ok\nguards.go:15  Run\n    case \"a\"\nguards.go:17  Run\n"
	if body, _ := strings.CutPrefix(steps[0], "api refs slot --guards\n"); body != wantBody {
		t.Errorf("first step body = %q, want %q", body, wantBody)
	}
	_, jsonBody, _ := strings.Cut(steps[1], "\n")
	requireRender(t, "json step", jsonBody, false, `"guards"`, "else of if ok")
}

// Every entry of apiSubcommands is shown by the api fixture or an api-* fixture,
// in a step that is not a usage error. The failure names each missing
// subcommand and says to add a step to renderAPI or add an api-* fixture (S1841,
// adj 1580).
func TestRenderAPIFixturesShowEverySubcommand(t *testing.T) {
	covered := map[string]bool{}
	for _, view := range renderViews() {
		if view.name != "api" && !strings.HasPrefix(view.name, "api-") {
			continue
		}
		t.Run(view.name, func(t *testing.T) {
			text := renderViewText(t, view.name)
			for _, step := range strings.Split("\n"+text, "\n$ ork ")[1:] {
				header, _, _ := strings.Cut(step, "\n")
				if strings.HasSuffix(header, "(exit 2)") {
					continue
				}
				fields := strings.Fields(header)
				if len(fields) >= 2 {
					covered[fields[1]] = true
				}
			}
		})
	}
	var missing []string
	for _, sub := range apiSubcommands {
		if !covered[sub] {
			missing = append(missing, sub)
		}
	}
	if len(missing) > 0 {
		t.Errorf("no api fixture renders a non-usage step for ork api subcommand(s) %s; add a step to renderAPI or add an api-* fixture", strings.Join(missing, ", "))
	}
}

// ork api tests passing with a skipped count, with a failed test and a failed
// package, exiting with no failure with and without a stderr tail, and the JSON
// form with stderr_tail (S1011, adj 909), then the CI-like PATH (S976) and the
// symlinked TMPDIR (S2073).
func TestRenderAPITestsFixture(t *testing.T) {
	steps := renderStepTexts(t, "api-tests", 7)
	want := []struct{ header, body string }{
		{"api tests ./internal/a", "Tests: 2 passed, 0 failed\nSkipped: 1\nSkipped test: pkg1 TestC\n"},
		{"api tests (exit 1)", "Tests: 2 passed, 1 failed\nSkipped: 1\nFailed: pkg1 TestB\nPackage failed: pkg3 (no test failed; run go test on it for the output)\nSkipped test: pkg1 TestC\n"},
		{"api tests ./nosuch (exit 1)", "Tests: 2 passed, 0 failed\ngo test exited 1, no failed test or package; last 2 stderr lines:\ngo: downloading example.com/m v1.0.0\ngo: pattern ./nosuch: directory not found\n"},
		{"api tests ./internal/b (exit 1)", "Tests: 2 passed, 0 failed\ngo test exited 2 with no failed test or package and no stderr output.\n"},
	}
	for i, w := range want {
		header, body, _ := strings.Cut(steps[i], "\n")
		if header != w.header {
			t.Errorf("step %d header %q, want %q", i+1, header, w.header)
		}
		if body != w.body {
			t.Errorf("step %d body %q, want %q", i+1, body, w.body)
		}
	}
	header, body, _ := strings.Cut(steps[4], "\n")
	if header != "api tests ./nosuch --json (exit 1)" {
		t.Errorf("step 5 header %q, want %q", header, "api tests ./nosuch --json (exit 1)")
	}
	var got struct {
		Passed     int      `json:"passed"`
		StderrTail []string `json:"stderr_tail"`
	}
	mustJSON(t, body, &got)
	wantTail := []string{"go: downloading example.com/m v1.0.0", "go: pattern ./nosuch: directory not found"}
	if got.Passed != 2 || !reflect.DeepEqual(got.StderrTail, wantTail) {
		t.Errorf("step 5 passed %d, stderr_tail %#v; want 2 and %#v", got.Passed, got.StderrTail, wantTail)
	}
	header, body, _ = strings.Cut(steps[5], "\n")
	if header != "api tests --ci-path ./internal/a" || body != "PATH: CI-like (Go, git and system basics only)\nTests: 2 passed, 0 failed\nSkipped: 1\nSkipped test: pkg1 TestC\n" {
		t.Errorf("step 6 = %q", steps[5])
	}
	header, body, _ = strings.Cut(steps[6], "\n")
	if header != "api tests --symlink-tmpdir ./internal/a" || body != "TMPDIR: symlink to a temporary directory\nTests: 2 passed, 0 failed\nSkipped: 1\nSkipped test: pkg1 TestC\n" {
		t.Errorf("step 7 = %q", steps[6])
	}
}

// The "$ ork ARGS" header quotes an argument that has a space, is empty or has a
// shell metacharacter, so the line is the command that ran.
func TestRenderStepHeaderQuotesArguments(t *testing.T) {
	assertRenderLine(t, "projects-set-refusals", "$ ork projects set demo --round-check 'make fast' (exit 1)")
	assertRenderLine(t, "projects-set", "$ ork projects set demo --dry-run --ui-doc '' --ui-pass-skills '' --cap 0")
	assertRenderLine(t, "projects-set", "$ ork projects set demo --push on --bell off --cap 3 --ui-doc docs/ui.md --ui-pass-skills 'frontend-design,ux-review' --preset go --allow 'implementer=Bash(gofmt *)'")
}

// The text block of one run's wait: a question pause with its decision key, a
// shape pause with none, and the slot-wait run that stops on a new question.
func TestRenderWaitBlockFixture(t *testing.T) {
	assertRenderLine(t, "wait-block", "decision key: area.topic")
	text := renderViewText(t, "wait-block")
	for _, want := range []string{
		"\nr1 paused\nquestion pause, reviewer round 1\nquestion: Which store should the cache use?\ndecision key: area.topic\nnext: ork answer r1 TEXT\n",
		"\nr1 paused\nshape pause, reviewer round 1\nnext: ork retry r1\n",
		"\nquestion: Which store should the cache use now?\ndecision key: new.question\nnext: ork answer r1 TEXT\n",
	} {
		if !strings.Contains("\n"+text, want) {
			t.Errorf("wait-block lacks %q:\n%s", want, text)
		}
	}
	if strings.Contains(text, "old.question") {
		t.Errorf("wait-block shows the skipped slot-wait question:\n%s", text)
	}
	if n := strings.Count(text, "decision key:"); n != 2 {
		t.Errorf("wait-block has %d decision key lines, want 2 (the shape pause has none):\n%s", n, text)
	}
}

// The one line of each run, and a question line with its key that exits 3.
func TestRenderWaitLinesFixture(t *testing.T) {
	assertRenderLine(t, "wait-lines", "r1 S1 landed")
	assertRenderLine(t, "wait-lines", "r2 S2 awaiting-approval next: ork approve r2")
	assertRenderLine(t, "wait-lines", "r2 S2 question key: cache.store next: ork answer r2 TEXT")
	text := renderViewText(t, "wait-lines")
	if !strings.Contains(text, "(exit 3)\n") {
		t.Errorf("wait-lines has no step that exits 3:\n%s", text)
	}
}

func TestRenderAITickSkillFixture(t *testing.T) {
	text := renderViewText(t, "ai-tick-skill")
	steps := strings.Split(text, "\n$ ork ")
	if len(steps) != 4 {
		t.Fatalf("ai-tick-skill has %d steps, want 4:\n%s", len(steps), text)
	}
	if steps[0] != "$ ork ai tick\n"+aiTick {
		t.Errorf("ai-tick-skill step 1 is not exactly the tick guide:\n%s", steps[0])
	}
	var want []string
	for _, dir := range []string{".claude", ".agents", ".grok"} {
		want = append(want, "/projects/ork/"+dir+"/skills/ork/SKILL.md", "/projects/ork/"+dir+"/skills/ork-tick/SKILL.md")
	}
	for i, step := range []string{steps[1], steps[2]} {
		lines := strings.Split(strings.TrimSuffix(step, "\n"), "\n")
		if len(lines) != 7 {
			t.Fatalf("ai-tick-skill step %d has %d lines, want header plus six paths:\n%s", i+2, len(lines), step)
		}
		if lines[0] != "ai skill --install" {
			t.Errorf("ai-tick-skill step %d header = %q, want %q", i+2, lines[0], "ai skill --install")
		}
		for j, path := range want {
			suffix := ""
			if i == 1 {
				suffix = " (unchanged)"
			}
			if lines[j+1] != path+suffix {
				t.Errorf("ai-tick-skill step %d line %d = %q, want %q", i+2, j+1, lines[j+1], path+suffix)
			}
		}
	}
	if !strings.HasPrefix(steps[3], "ai skill --install (exit 1)\n") || strings.SplitN(steps[3], "\n", 2)[0] != "ai skill --install (exit 1)" {
		t.Errorf("ai-tick-skill step 4 header is not exactly ai skill --install (exit 1):\n%s", steps[3])
	}
	if !strings.Contains(steps[3], ".claude/skills/ork/SKILL.md holds different text; --force replaces it") {
		t.Errorf("ai-tick-skill step 4 lacks the refusal:\n%s", steps[3])
	}
	for _, dir := range []string{".agents", ".grok"} {
		if strings.Contains(steps[3], "/"+dir+"/") {
			t.Errorf("ai-tick-skill step 4 names %s, but a refusal writes nothing:\n%s", dir, steps[3])
		}
	}
	var mapped []string
	for _, entry := range engine.CLIRenderFixtureFiles() {
		if entry.Fixture == "ai-tick-skill" {
			mapped = entry.Files
		}
	}
	if !reflect.DeepEqual(mapped, []string{"internal/cli/ai.go"}) {
		t.Errorf("ai-tick-skill files = %v, want [internal/cli/ai.go]", mapped)
	}
	if got := renderViewText(t, "ai-tick-skill"); got != text {
		t.Errorf("second render of ai-tick-skill differs:\n%s\n---\n%s", text, got)
	}
}

// The stage-end line, the timeout message and the nothing-active messages.
func TestRenderWaitStopFixture(t *testing.T) {
	assertRenderLine(t, "wait-stop", "ork: timed out after 50ms; run r1 is still implement")
	assertRenderLine(t, "wait-stop", "r1 S1 stage implementer round 1 ended clean")
	text := renderViewText(t, "wait-stop")
	for _, want := range []string{
		"ork: run r1 is committed, so nothing is active\n",
		"ork: no run r9: it is unknown to the daemon, so nothing is active\n",
		"ork: project p has no unfinished run, so nothing is active\n",
		"ork: nothing is active: r1 stopped, r2 landed\n",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("wait-stop lacks %q:\n%s", want, text)
		}
	}
}
