// SPDX-License-Identifier: GPL-3.0-or-later

package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/squalor-xyz/ork/internal/daemon"
	"github.com/squalor-xyz/ork/internal/ipc"
	"github.com/squalor-xyz/ork/internal/runrec"
)

type findingCall struct {
	method string
	params daemon.RunAction
}

// findingApp is an App whose daemon double records every call and answers
// run.show with show and run.answer with reply (or answerErr).
func findingApp(calls *[]findingCall, show daemon.ShowReply, reply daemon.RunReply, answerErr error, env map[string]string) *App {
	return &App{
		Getenv: func(k string) string { return env[k] },
		Call: func(_ context.Context, method string, params, result any) error {
			p, _ := params.(daemon.RunAction)
			*calls = append(*calls, findingCall{method, p})
			switch method {
			case daemon.MethodRunShow:
				*result.(*daemon.ShowReply) = show
			case daemon.MethodRunAnswer:
				if answerErr != nil {
					return answerErr
				}
				*result.(*daemon.RunReply) = reply
			}
			return nil
		},
	}
}

func runFinding(a *App, args ...string) (int, string, string) {
	var out, errout bytes.Buffer
	code := a.Run(context.Background(), append([]string{"finding"}, args...), &out, &errout)
	return code, out.String(), errout.String()
}

func TestFindingCommandAnswersWithText(t *testing.T) {
	var calls []findingCall
	a := findingApp(&calls, daemon.ShowReply{}, daemon.RunReply{Message: "answered finding 2"}, nil, map[string]string{"ADJ_DECIDED_BY": "Jon"})
	code, out, errs := runFinding(a, "run-1", "2", "Use the second option")
	if code != ExitOK || out != "answered finding 2\n" {
		t.Fatalf("code %d out %q err %q", code, out, errs)
	}
	if len(calls) != 1 || calls[0].method != daemon.MethodRunAnswer {
		t.Fatalf("calls %+v", calls)
	}
	want := daemon.RunAction{Run: "run-1", Finding: 2, Text: "Use the second option", By: "Jon"}
	if calls[0].params.Run != want.Run || calls[0].params.Finding != want.Finding || calls[0].params.Text != want.Text || calls[0].params.By != want.By {
		t.Fatalf("params %+v, want %+v", calls[0].params, want)
	}
	if calls[0].params.NoWait || calls[0].params.WaitQueued {
		t.Fatalf("a finding answer sets no wait flag: %+v", calls[0].params)
	}
}

func ownerFinding(n int, answer string, ask *runrec.OwnerQuestion) daemon.ShowFinding {
	return daemon.ShowFinding{N: n, Kind: runrec.FindingOwner, Title: "Pick one", Answer: answer, Ask: ask}
}

func TestFindingCommandAcceptRecordsTheRecommendedOption(t *testing.T) {
	for _, tc := range []struct {
		name    string
		options []runrec.Option
		want    string
	}{
		{"label and summary", []runrec.Option{{Label: "A", Summary: "first"}, {Label: "B", Summary: "second"}}, "A: first"},
		{"empty summary", []runrec.Option{{Label: "A", Summary: "first"}, {Label: "B", Summary: ""}}, "B"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			recommend := 1
			if tc.name == "empty summary" {
				recommend = 2
			}
			show := daemon.ShowReply{Findings: []daemon.ShowFinding{
				ownerFinding(1, "", &runrec.OwnerQuestion{Options: []runrec.Option{{Label: "X", Summary: "other"}}, Recommend: 1}),
				ownerFinding(2, "", &runrec.OwnerQuestion{Options: tc.options, Recommend: recommend}),
			}}
			var calls []findingCall
			a := findingApp(&calls, show, daemon.RunReply{Message: "ok"}, nil, map[string]string{"ADJ_DECIDED_BY": "Jon"})
			code, out, errs := runFinding(a, "run-1", "2", "accept")
			if code != ExitOK || out != "ok\n" {
				t.Fatalf("code %d out %q err %q", code, out, errs)
			}
			if len(calls) != 2 || calls[0].method != daemon.MethodRunShow || calls[0].params.Run != "run-1" || calls[1].method != daemon.MethodRunAnswer {
				t.Fatalf("calls %+v", calls)
			}
			got := calls[1].params
			if got.Run != "run-1" || got.Finding != 2 || got.Text != tc.want || got.By != "Jon" {
				t.Fatalf("answer params %+v, want text %q", got, tc.want)
			}
		})
	}
}

func TestFindingCommandAcceptRefusesWithoutRecommendation(t *testing.T) {
	opts := []runrec.Option{{Label: "A", Summary: "first"}, {Label: "B", Summary: "second"}}
	for _, tc := range []struct {
		name    string
		finding daemon.ShowFinding
		reason  string
	}{
		{"missing", ownerFinding(3, "", &runrec.OwnerQuestion{Options: opts, Recommend: 1}), "does not exist"},
		{"not owner", daemon.ShowFinding{N: 2, Kind: runrec.FindingLater, Title: "T", Ask: &runrec.OwnerQuestion{Options: opts, Recommend: 1}}, "not an owner finding"},
		{"answered", ownerFinding(2, "yes", &runrec.OwnerQuestion{Options: opts, Recommend: 1}), "already answered"},
		{"no ask", ownerFinding(2, "", nil), "no recommended option"},
		{"recommend zero", ownerFinding(2, "", &runrec.OwnerQuestion{Options: opts, Recommend: 0}), "no recommended option"},
		{"recommend past options", ownerFinding(2, "", &runrec.OwnerQuestion{Options: opts, Recommend: 3}), "no recommended option"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var calls []findingCall
			a := findingApp(&calls, daemon.ShowReply{Findings: []daemon.ShowFinding{tc.finding}}, daemon.RunReply{}, nil, nil)
			code, out, errs := runFinding(a, "run-1", "2", "accept")
			if code == ExitOK || out != "" || !strings.Contains(errs, tc.reason) {
				t.Fatalf("code %d out %q err %q, want reason %q", code, out, errs, tc.reason)
			}
			for _, c := range calls {
				if c.method == daemon.MethodRunAnswer {
					t.Fatalf("run.answer was sent: %+v", calls)
				}
			}
		})
	}
}

func TestFindingCommandUsageErrors(t *testing.T) {
	const usage = "finding takes RUN N (accept | TEXT)"
	for _, args := range [][]string{
		{},
		{"run-1"},
		{"run-1", "2"},
		{"run-1", "0", "x"},
		{"run-1", "no", "x"},
		{"run-1", "-2", "x"},
		{"run-1", "2", ""},
		{"run-1", "2", "   "},
	} {
		var calls []findingCall
		a := findingApp(&calls, daemon.ShowReply{}, daemon.RunReply{}, nil, nil)
		code, _, errs := runFinding(a, args...)
		if code != ExitUsage || !strings.Contains(errs, usage) {
			t.Errorf("%q: code %d err %q", args, code, errs)
		}
		if len(calls) != 0 {
			t.Errorf("%q: reached the daemon: %+v", args, calls)
		}
	}
}

func TestFindingCommandJSON(t *testing.T) {
	var calls []findingCall
	reply := daemon.RunReply{Message: "answered finding 2"}
	reply.ID = "run-1"
	a := findingApp(&calls, daemon.ShowReply{}, reply, nil, nil)
	code, out, errs := runFinding(a, "run-1", "2", "yes", "--json")
	if code != ExitOK || errs != "" {
		t.Fatalf("code %d out %q err %q", code, out, errs)
	}
	var got daemon.RunReply
	if err := json.Unmarshal([]byte(out), &got); err != nil {
		t.Fatalf("not JSON: %v\n%s", err, out)
	}
	if got.Message != "answered finding 2" || got.ID != "run-1" {
		t.Fatalf("reply %+v", got)
	}
}

func TestFindingCommandReportsADaemonRefusal(t *testing.T) {
	const message = "finding 2 is already answered"
	var calls []findingCall
	a := findingApp(&calls, daemon.ShowReply{}, daemon.RunReply{}, &ipc.Error{Code: daemon.CodeRefused, Message: message}, nil)
	code, out, errs := runFinding(a, "run-1", "2", "yes")
	if code == ExitOK || out != "" || !strings.Contains(errs, message) {
		t.Fatalf("code %d out %q err %q", code, out, errs)
	}
}
