// SPDX-License-Identifier: GPL-3.0-or-later

package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/squalor-xyz/ork/internal/daemon"
)

func TestRetryCallsDaemon(t *testing.T) {
	for _, format := range []string{"text", "json"} {
		t.Run(format, func(t *testing.T) {
			var out, errs bytes.Buffer
			app := &App{Call: func(_ context.Context, method string, params, result any) error {
				b, err := json.Marshal(params)
				if err != nil || method != "run.retry" || string(b) != `{"run":"r1","no_wait":true}` {
					t.Fatalf("retry request: %s %s (%v)", method, b, err)
				}
				return json.Unmarshal([]byte(`{"id":"r1","state":"awaiting-approval"}`), result)
			}}
			args := []string{"retry", "r1"}
			want := "r1 awaiting-approval\n"
			if format == "json" {
				args = append(args, "--json")
				want = `"state": "awaiting-approval"`
			}
			if code := app.Run(context.Background(), args, &out, &errs); code != ExitOK || !strings.Contains(out.String(), want) {
				t.Fatalf("retry result: code %d, stdout %q, stderr %q", code, &out, &errs)
			}
		})
	}
}

func TestRetrySendsRoundGrant(t *testing.T) {
	calls, code, _, stderr := ownerCalls(t, "retry", "r1", "--rounds", "4")
	if code != ExitOK || len(calls) != 1 || calls[0] != `run.retry {"run":"r1","rounds":4,"no_wait":true}` {
		t.Fatalf("code %d calls %v stderr %s", code, calls, stderr)
	}
	for _, n := range []string{"0", "-1", "many"} {
		calls, code, _, _ := ownerCalls(t, "retry", "r1", "--rounds", n)
		if code != ExitUsage || len(calls) != 0 {
			t.Errorf("accepted rounds %q", n)
		}
	}
}

func TestRetryAcceptShapeFlag(t *testing.T) {
	for _, tc := range []struct {
		args []string
		want string
	}{
		{[]string{"retry", "r1", "--accept-shape"}, `run.retry {"run":"r1","accept_shape":true,"no_wait":true}`},
		{[]string{"retry", "--accept-shape", "r1"}, `run.retry {"run":"r1","accept_shape":true,"no_wait":true}`},
		{[]string{"retry", "r1", "keep it", "--accept-shape"}, `run.retry {"run":"r1","text":"keep it","accept_shape":true,"no_wait":true}`},
		{[]string{"retry", "r1", "--accept-shape", "--wait"}, `run.retry {"run":"r1","accept_shape":true,"wait_queued":true}`},
	} {
		calls, code, _, stderr := ownerCalls(t, tc.args...)
		if code != ExitOK || len(calls) != 1 || calls[0] != tc.want {
			t.Errorf("%v: code %d, stderr %q, calls %q, want %q", tc.args, code, stderr, calls, tc.want)
		}
	}
	// Only retry takes it.
	if calls, code, _, _ := ownerCalls(t, "answer", "r1", "text", "--accept-shape"); code != ExitUsage || len(calls) != 0 {
		t.Errorf("answer --accept-shape: code %d, calls %q, want a usage error", code, calls)
	}
}

func TestRetryAgainFlag(t *testing.T) {
	calls, code, _, stderr := ownerCalls(t, "retry", "r1", "--again")
	if want := `run.retry {"run":"r1","again":true,"no_wait":true}`; code != ExitOK || len(calls) != 1 || calls[0] != want {
		t.Errorf("retry --again: code %d, stderr %q, calls %q, want %q", code, stderr, calls, want)
	}
	calls, code, _, stderr = ownerCalls(t, "retry", "r1", "--again", "--accept-shape")
	if code != ExitUsage || len(calls) != 0 || !strings.Contains(stderr, "--again") || !strings.Contains(stderr, "--accept-shape") {
		t.Errorf("both flags: code %d, stderr %q, calls %q, want a usage error naming both", code, stderr, calls)
	}
	if calls, code, _, _ := ownerCalls(t, "stop", "r1", "--again"); code != ExitUsage || len(calls) != 0 {
		t.Errorf("stop --again: code %d, calls %q, want a usage error", code, calls)
	}
}

// adj 706 (retry.vendor-after-fallback): --restart-chain restarts the role's
// chain at its first row. Only retry takes it, and the help lists it.
func TestRetryFlagRestartChainSendsIt(t *testing.T) {
	for _, tc := range []struct {
		args []string
		want string
	}{
		{[]string{"retry", "r1", "--restart-chain"}, `run.retry {"run":"r1","no_wait":true,"restart_chain":true}`},
		{[]string{"retry", "--restart-chain", "r1"}, `run.retry {"run":"r1","no_wait":true,"restart_chain":true}`},
		{[]string{"retry", "r1", "--restart-chain", "--wait"}, `run.retry {"run":"r1","wait_queued":true,"restart_chain":true}`},
	} {
		calls, code, _, stderr := ownerCalls(t, tc.args...)
		if code != ExitOK || len(calls) != 1 || calls[0] != tc.want {
			t.Errorf("%v: code %d, stderr %q, calls %q, want %q", tc.args, code, stderr, calls, tc.want)
		}
	}
	if calls, code, _, _ := ownerCalls(t, "answer", "r1", "text", "--restart-chain"); code != ExitUsage || len(calls) != 0 {
		t.Errorf("answer --restart-chain: code %d, calls %q, want a usage error", code, calls)
	}
	var out, errs bytes.Buffer
	(&App{}).Run(context.Background(), []string{"help"}, &out, &errs)
	listed := false
	for _, line := range strings.Split(out.String(), "\n") {
		if strings.Contains(line, "--restart-chain") {
			listed = true
			if len(line) > 80 {
				t.Errorf("help line over 80 columns: %q", line)
			}
		}
	}
	if !listed {
		t.Errorf("help does not list --restart-chain:\n%s", &out)
	}
}

// adj 738 (retry.merge-main): --merge-main merges main into the run's branch
// before the checks run again. Only retry takes it, and the help lists it.
func TestRetryFlagMergeMainSendsIt(t *testing.T) {
	for _, tc := range []struct {
		args []string
		want string
	}{
		{[]string{"retry", "r1", "--merge-main"}, `run.retry {"run":"r1","no_wait":true,"merge_main":true}`},
		{[]string{"retry", "--merge-main", "r1"}, `run.retry {"run":"r1","no_wait":true,"merge_main":true}`},
		{[]string{"retry", "r1", "--merge-main", "--wait"}, `run.retry {"run":"r1","wait_queued":true,"merge_main":true}`},
	} {
		calls, code, _, stderr := ownerCalls(t, tc.args...)
		if code != ExitOK || len(calls) != 1 || calls[0] != tc.want {
			t.Errorf("%v: code %d, stderr %q, calls %q, want %q", tc.args, code, stderr, calls, tc.want)
		}
	}
	if calls, code, _, _ := ownerCalls(t, "answer", "r1", "text", "--merge-main"); code != ExitUsage || len(calls) != 0 {
		t.Errorf("answer --merge-main: code %d, calls %q, want a usage error", code, calls)
	}
	var out, errs bytes.Buffer
	(&App{}).Run(context.Background(), []string{"help"}, &out, &errs)
	listed := false
	for _, line := range strings.Split(out.String(), "\n") {
		if strings.Contains(line, "--merge-main") {
			listed = true
			if len(line) > 80 {
				t.Errorf("help line over 80 columns: %q", line)
			}
		}
	}
	if !listed {
		t.Errorf("help does not list --merge-main:\n%s", &out)
	}
}

// adj 740 (retry.merge-main-checks-first): at a rounds pause the checks run
// before the next implementer round, so --merge-main takes no TEXT there. The
// help and the agent guide say so.
func TestRetryHelpSaysMergeMainTakesNoTextAtARoundsPause(t *testing.T) {
	const phrase = "takes no TEXT at a rounds pause"
	var out, errs bytes.Buffer
	(&App{}).Run(context.Background(), []string{"help"}, &out, &errs)
	if help := strings.Join(strings.Fields(out.String()), " "); !strings.Contains(help, phrase) {
		t.Errorf("help does not say %q:\n%s", phrase, &out)
	}
	if guide := strings.Join(strings.Fields(aiGuide), " "); !strings.Contains(guide, phrase) {
		t.Errorf("agent guide does not say %q", phrase)
	}
}

// TestAnswerReadFlagSendsPaths: answer --read sends each path, in order, in the
// run.answer call. An answer without the flag sends the same call as before, and
// retry takes no --read (adj 1274, roles.answer-read-grant).
func TestAnswerReadFlagSendsPaths(t *testing.T) {
	calls, code, _, stderr := ownerCalls(t, "answer", "r1", "text", "--read", "../slicer", "--read", "../agents")
	if want := `run.answer {"run":"r1","text":"text","read":["../slicer","../agents"],"no_wait":true}`; code != ExitOK || len(calls) != 1 || calls[0] != want {
		t.Fatalf("answer --read: code %d, stderr %q, calls %q, want %q", code, stderr, calls, want)
	}
	calls, code, _, stderr = ownerCalls(t, "answer", "r1", "text")
	if want := `run.answer {"run":"r1","text":"text","no_wait":true}`; code != ExitOK || len(calls) != 1 || calls[0] != want {
		t.Fatalf("answer without --read: code %d, stderr %q, calls %q, want %q", code, stderr, calls, want)
	}
	calls, code, _, _ = ownerCalls(t, "retry", "r1", "--read", "../slicer")
	if code != ExitUsage || len(calls) != 0 {
		t.Errorf("retry --read: code %d, calls %q, want a usage error and no call", code, calls)
	}
}

// ownerCalls runs the command against a fake daemon that answers every call
// with a run in state implement, and returns the calls it saw as
// "method params" and the CLI result.
func ownerCalls(t *testing.T, args ...string) (calls []string, code int, stdout, stderr string) {
	t.Helper()
	app := &App{Getenv: func(string) string { return "" }, Call: func(_ context.Context, method string, params, result any) error {
		b, err := json.Marshal(params)
		if err != nil {
			t.Fatal(err)
		}
		calls = append(calls, method+" "+string(b))
		return json.Unmarshal([]byte(`{"id":"r1","state":"implement"}`), result)
	}}
	code, stdout, stderr = run(t, app, args...)
	return calls, code, stdout, stderr
}

func TestAnswerSendsCallersDecidedBy(t *testing.T) {
	for _, tc := range []struct {
		by        string
		args      []string
		want      string
		nilGetenv bool
	}{
		{"Claude (standing rule)", []string{"answer", "r1", "1"}, `run.answer {"by":"Claude (standing rule)","run":"r1","text":"1","no_wait":true}`, false},
		{"", []string{"answer", "r1", "1"}, `run.answer {"run":"r1","text":"1","no_wait":true}`, false},
		{"Claude (standing rule)", []string{"retry", "r1"}, `run.retry {"run":"r1","no_wait":true}`, false},
		{"Claude (standing rule)", []string{"answer", "r1", "1"}, `run.answer {"by":"Claude (standing rule)","run":"r1","text":"1","no_wait":true}`, true},
	} {
		t.Run(tc.want, func(t *testing.T) {
			var calls []string
			var getenv func(string) string
			if tc.nilGetenv {
				t.Setenv("ADJ_DECIDED_BY", tc.by)
			} else {
				getenv = func(k string) string {
					if k == "ADJ_DECIDED_BY" {
						return tc.by
					}
					return ""
				}
			}
			app := &App{Getenv: getenv, Call: func(_ context.Context, method string, params, result any) error {
				b, err := json.Marshal(params)
				if err != nil {
					t.Fatal(err)
				}
				calls = append(calls, method+" "+string(b))
				return json.Unmarshal([]byte(`{"id":"r1","state":"implement"}`), result)
			}}
			var out, errs bytes.Buffer
			if code := app.Run(context.Background(), tc.args, &out, &errs); code != ExitOK || len(calls) != 1 || calls[0] != tc.want {
				t.Errorf("by %q args %v: code %d, stderr %q, calls %q, want %q", tc.by, tc.args, code, errs.String(), calls, tc.want)
			}
		})
	}
}

func TestAnswerAndRetrySendNoWaitByDefault(t *testing.T) {
	for _, tc := range []struct {
		args []string
		want string
	}{
		{[]string{"answer", "r1", "text"}, `run.answer {"run":"r1","text":"text","no_wait":true}`},
		{[]string{"retry", "r1"}, `run.retry {"run":"r1","no_wait":true}`},
	} {
		calls, code, stdout, stderr := ownerCalls(t, tc.args...)
		if code != ExitOK || stdout != "r1 implement\n" || len(calls) != 1 || calls[0] != tc.want {
			t.Errorf("%v: code %d, stdout %q, stderr %q, calls %q, want %q", tc.args, code, stdout, stderr, calls, tc.want)
		}
	}
}

func TestAnswerAndRetryWaitFlagOmitsNoWait(t *testing.T) {
	for _, tc := range []struct {
		args []string
		want string
	}{
		{[]string{"answer", "r1", "text", "--wait"}, `run.answer {"run":"r1","text":"text","wait_queued":true}`},
		{[]string{"answer", "--wait", "r1", "text"}, `run.answer {"run":"r1","text":"text","wait_queued":true}`},
		{[]string{"retry", "r1", "--wait"}, `run.retry {"run":"r1","wait_queued":true}`},
		{[]string{"retry", "--wait", "r1"}, `run.retry {"run":"r1","wait_queued":true}`},
	} {
		calls, code, _, stderr := ownerCalls(t, tc.args...)
		if code != ExitOK || len(calls) != 1 || calls[0] != tc.want {
			t.Errorf("%v: code %d, stderr %q, calls %q, want %q", tc.args, code, stderr, calls, tc.want)
		}
	}
}

func TestApproveFixCheckAndStopAreUnchanged(t *testing.T) {
	for _, tc := range []struct {
		args []string
		want string
	}{
		{[]string{"approve", "r1"}, `run.approve {"run":"r1"}`},
		{[]string{"stop", "r1"}, `run.stop {"run":"r1"}`},
		{[]string{"fix", "r1", "tidy"}, `run.fix {"run":"r1","text":"tidy"}`},
		{[]string{"check", "r1", "2"}, `run.check {"check":2,"state":"ticked","run":"r1"}`},
	} {
		calls, code, _, stderr := ownerCalls(t, tc.args...)
		if code != ExitOK || len(calls) != 1 || calls[0] != tc.want {
			t.Errorf("%v: code %d, stderr %q, calls %q, want %q", tc.args, code, stderr, calls, tc.want)
		}
	}
	// --wait belongs to answer and retry only.
	for _, cmd := range []string{"approve", "stop"} {
		calls, code, _, _ := ownerCalls(t, cmd, "r1", "--wait")
		if code != ExitUsage || len(calls) != 0 {
			t.Errorf("%s --wait: code %d, calls %q, want a usage error", cmd, code, calls)
		}
	}
}

func TestAnswerEarlyReplyJSON(t *testing.T) {
	_, code, stdout, stderr := ownerCalls(t, "answer", "r1", "text", "--json")
	var rec struct{ ID, State string }
	if err := json.Unmarshal([]byte(stdout), &rec); code != ExitOK || err != nil || rec.ID != "r1" || rec.State != "implement" {
		t.Fatalf("code %d, stdout %q, stderr %q, err %v", code, stdout, stderr, err)
	}
}

func TestRetryTakesOneRun(t *testing.T) {
	for _, args := range [][]string{{"retry"}, {"retry", "r1", "a", "b"}} {
		t.Run(strings.Join(args, "-"), func(t *testing.T) {
			var out, errs bytes.Buffer
			code := (&App{}).Run(context.Background(), args, &out, &errs)
			if code != ExitUsage || !strings.Contains(errs.String(), "retry takes RUN [TEXT]") {
				t.Fatalf("retry usage: code %d, stderr %q", code, &errs)
			}
		})
	}
}

func TestRetryTakesAnOptionalNote(t *testing.T) {
	calls, code, _, stderr := ownerCalls(t, "retry", "r1", "re-read testdata")
	if want := `run.retry {"run":"r1","text":"re-read testdata","no_wait":true}`; code != ExitOK || len(calls) != 1 || calls[0] != want {
		t.Errorf("retry with a note: code %d, stderr %q, calls %q, want %q", code, stderr, calls, want)
	}
	calls, code, _, stderr = ownerCalls(t, "retry", "r1", "re-read testdata", "--wait")
	if want := `run.retry {"run":"r1","text":"re-read testdata","wait_queued":true}`; code != ExitOK || len(calls) != 1 || calls[0] != want {
		t.Errorf("retry with a note and --wait: code %d, stderr %q, calls %q, want %q", code, stderr, calls, want)
	}
	calls, code, _, stderr = ownerCalls(t, "retry", "r1")
	if want := `run.retry {"run":"r1","no_wait":true}`; code != ExitOK || len(calls) != 1 || calls[0] != want {
		t.Errorf("retry without a note: code %d, stderr %q, calls %q, want %q", code, stderr, calls, want)
	}
	calls, code, _, stderr = ownerCalls(t, "retry", "r1", "  ")
	if code != ExitUsage || len(calls) != 0 || !strings.Contains(stderr, "retry TEXT is empty") {
		t.Errorf("retry with a blank note: code %d, stderr %q, calls %q", code, stderr, calls)
	}
}

// TestAnswerPrintsItsReplyMessage: an answer prints the message of its reply, so
// an answer queued while another role runs says so, in text and in JSON (S1861).
// A message that already carries the slot-wait note prints that note once.
func TestAnswerPrintsItsReplyMessage(t *testing.T) {
	queued := "answer queued; ork applies it when reviewer ends"
	slotWait := "no owner set; run ork settings set --owner NAME (answer not filed in adj); " + daemon.ResumeWaitNote
	for _, tc := range []struct{ name, reply, message, want string }{
		{"queued", `{"id":"r1","state":"paused","message":"` + queued + `"}`, queued, "r1 paused\n" + queued + "\n"},
		{"slot wait", `{"id":"r1","state":"paused","resume":{"method":"answer","at":"2026-11-07T10:00:00Z"},"message":"` + slotWait + `"}`, slotWait, "r1 paused\n" + slotWait + "\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			app := &App{Call: func(_ context.Context, _ string, _, result any) error {
				return json.Unmarshal([]byte(tc.reply), result)
			}}
			code, stdout, stderr := run(t, app, "answer", "r1", "text")
			if code != ExitOK || stdout != tc.want {
				t.Errorf("text: code %d, stdout %q, stderr %q, want %q", code, stdout, stderr, tc.want)
			}
			code, stdout, stderr = run(t, app, "answer", "r1", "text", "--json")
			var reply daemon.RunReply
			if err := json.Unmarshal([]byte(stdout), &reply); code != ExitOK || err != nil || reply.Message != tc.message {
				t.Errorf("json: code %d, message %q (%v), stderr %q, want message %q", code, reply.Message, err, stderr, tc.message)
			}
		})
	}
}

// A resume that waits for a slot leaves the run paused with resume set; the
// owner commands say so instead of printing a bare state (S274, *proposed*).
func TestRetryAndAnswerSayWhenTheResumeWaits(t *testing.T) {
	for _, args := range [][]string{{"retry", "r1"}, {"answer", "r1", "text"}} {
		app := &App{Call: func(_ context.Context, _ string, _, result any) error {
			return json.Unmarshal([]byte(`{"id":"r1","state":"paused","resume":{"method":"retry","at":"2026-11-07T10:00:00Z"}}`), result)
		}}
		code, stdout, stderr := run(t, app, args...)
		want := "r1 paused\nresume waits for a slot; it starts before queued runs\n"
		if code != ExitOK || stdout != want {
			t.Errorf("%v: code %d, stdout %q, stderr %q, want %q", args, code, stdout, stderr, want)
		}
	}
}
