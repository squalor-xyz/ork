// SPDX-License-Identifier: GPL-3.0-or-later

package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"reflect"
	"slices"
	"strings"
	"testing"
)

// S723 (*proposed*; adj 768, 771; S2098): ork feedback stages an owner's or an
// orchestrator's tool feedback entry through the daemon.

var feedbackArgs = []string{"feedback", "P", "--tool", "slicer", "--kind", "friction", "--proposal", "Print the id", "--evidence", "ran a | b twice", "--by", "Jon", "--item", "S12", "--run", "run-1"}

func TestFeedbackCommandStagesAndPrintsTheKey(t *testing.T) {
	for _, tc := range []struct {
		name, result, want string
		json               bool
	}{
		{"staged", `{"key":"k","project":"slicer","staged":true}`, "staged k for slicer\n", false},
		{"dropped", `{"key":"k","project":"slicer","dropped":true}`, "k is already dropped\n", false},
		{"filed", `{"key":"k","project":"slicer","filed":"S190"}`, "S190 in slicer is already filed\n", false},
		{"asked", `{"key":"k","project":"slicer","asked":12}`, "already asked as adj #12 in slicer\n", false},
		{"json", `{"key":"k","project":"slicer","staged":true}`, "", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			calls := 0
			a := App{Call: func(_ context.Context, method string, params, result any) error {
				calls++
				raw, _ := json.Marshal(params)
				var got map[string]any
				json.Unmarshal(raw, &got)
				want := map[string]any{"project": "P", "tool": "slicer", "kind": "friction", "proposal": "Print the id", "evidence": "ran a | b twice", "by": "Jon", "item": "S12", "run": "run-1"}
				if method != "feedback.file" || !reflect.DeepEqual(got, want) {
					t.Fatalf("call %s %s", method, raw)
				}
				return json.Unmarshal([]byte(tc.result), result)
			}}
			args := append([]string{}, feedbackArgs...)
			if tc.json {
				args = append(args, "--json")
			}
			var out, errout bytes.Buffer
			if code := a.Run(context.Background(), args, &out, &errout); code != 0 || calls != 1 {
				t.Fatalf("code=%d calls=%d err=%s", code, calls, &errout)
			}
			if tc.json {
				var p map[string]any
				if err := json.Unmarshal(out.Bytes(), &p); err != nil || p["staged"] != true || p["project"] != "slicer" || p["key"] != "k" {
					t.Fatalf("json %s", &out)
				}
				return
			}
			if out.String() != tc.want {
				t.Fatalf("output %q, want %q", out.String(), tc.want)
			}
		})
	}
}

func TestFeedbackCommandOmitsItemAndRunWhenUnset(t *testing.T) {
	a := App{Call: func(_ context.Context, _ string, params, result any) error {
		raw, _ := json.Marshal(params)
		if strings.Contains(string(raw), `"item"`) || strings.Contains(string(raw), `"run"`) {
			t.Errorf("params %s carry an unset item or run", raw)
		}
		return json.Unmarshal([]byte(`{"key":"k","project":"P","staged":true}`), result)
	}}
	var out, errout bytes.Buffer
	args := []string{"feedback", "P", "--tool", "ork", "--kind", "feature", "--proposal", "Show it", "--evidence", "e", "--by", "Jon"}
	if code := a.Run(context.Background(), args, &out, &errout); code != 0 {
		t.Fatalf("code=%d err=%s", code, &errout)
	}
}

func TestFeedbackCommandUsage(t *testing.T) {
	calls := 0
	a := App{Call: func(context.Context, string, any, any) error { calls++; return nil }}
	without := func(flag string) []string {
		var out []string
		for i := 0; i < len(feedbackArgs); i++ {
			if feedbackArgs[i] == flag {
				i++
				continue
			}
			out = append(out, feedbackArgs[i])
		}
		return out
	}
	with := func(flag, value string) []string {
		return append(without(flag), flag, value)
	}
	for name, args := range map[string][]string{
		"no project":          {"feedback", "--tool", "t", "--kind", "friction", "--proposal", "p", "--evidence", "e", "--by", "J"},
		"two projects":        append(without("--by"), "Q", "--by", "J"),
		"no tool":             without("--tool"),
		"no kind":             without("--kind"),
		"no proposal":         without("--proposal"),
		"no evidence":         without("--evidence"),
		"no by":               without("--by"),
		"blank by":            with("--by", " "),
		"bug kind":            with("--kind", "bug"),
		"unknown kind":        with("--kind", "wish"),
		"newline in tool":     with("--tool", "a\nb"),
		"newline in proposal": with("--proposal", "a\nb"),
		"newline in evidence": with("--evidence", "a\nb"),
		"pipe in tool":        with("--tool", "a|b"),
		"pipe in proposal":    with("--proposal", "a|b"),
		"unknown flag":        append(without("--by"), "--by", "J", "--nope"),
	} {
		t.Run(name, func(t *testing.T) {
			var out, errout bytes.Buffer
			if code := a.Run(context.Background(), args, &out, &errout); code != 2 || !strings.Contains(errout.String(), "feedback:") || strings.Contains(errout.String(), "unknown command") {
				t.Errorf("args=%v code=%d err=%q", args, code, errout.String())
			}
		})
	}
	if calls != 0 {
		t.Fatalf("usage dialed the daemon %d times", calls)
	}
}

func TestFeedbackCommandNamesTheFieldInItsUsageError(t *testing.T) {
	a := App{Call: func(context.Context, string, any, any) error { t.Fatal("dialed"); return nil }}
	args := append([]string{}, feedbackArgs...)
	args[4], args[5] = "--kind", "bug"
	var out, errout bytes.Buffer
	if code := a.Run(context.Background(), args, &out, &errout); code != 2 || !strings.Contains(errout.String(), "feedback: kind must be friction, feature or deterministic-check") {
		t.Fatalf("code=%d err=%q", code, errout.String())
	}
}

// The guide and the shared entry text both point to the command (S723).
func TestAITextsPointToOrkFeedback(t *testing.T) {
	if !slices.ContainsFunc(guideCommandLines(), func(l string) bool { return strings.HasPrefix(l, "ork feedback P") }) {
		t.Errorf("the guide has no line that starts ork feedback P")
	}
	section := strings.Join(feedbackSection(t, "Where it goes"), "\n")
	if !strings.Contains(section, "ork feedback") {
		t.Errorf("the Where it goes section does not name ork feedback:\n%s", section)
	}
}

func TestFeedbackHelpPrintsItsBlock(t *testing.T) {
	want := wantBlocks(t, "feedback")
	if !strings.HasPrefix(want, "  ork feedback P --tool T --kind K") || !strings.Contains(want, "--by NAME") || !strings.Contains(want, "  ork feedback consolidate P") || !strings.Contains(want, "  ork feedback accept KEY") {
		t.Fatalf("the usage text has no ork feedback block: %q", want)
	}
	for _, args := range [][]string{{"feedback", "-h"}, {"help", "feedback"}} {
		var out, errout bytes.Buffer
		a := App{Call: func(context.Context, string, any, any) error { t.Fatal("dialed"); return nil }}
		if code := a.Run(context.Background(), args, &out, &errout); code != 0 || out.String() != want {
			t.Errorf("%v: code=%d out=%q want=%q err=%q", args, code, out.String(), want, errout.String())
		}
	}
}

// S2098: the inbox lists the staged entries, and says so when there are none.
func TestFeedbackInboxListsStagedEntries(t *testing.T) {
	a := App{Call: func(_ context.Context, method string, _ any, result any) error {
		if method != "feedback.inbox" {
			t.Fatalf("method %s", method)
		}
		return json.Unmarshal([]byte(`{"entries":[{"key":"tool-feedback-slicer-26996c1a","tool":"slicer","kind":"friction","proposal":"Print the id","project":"slicer","title":"Print the id","sources":2,"runs":1,"error":"boom"}]}`), result)
	}}
	var out, errout bytes.Buffer
	if code := a.Run(context.Background(), []string{"feedback", "inbox"}, &out, &errout); code != 0 {
		t.Fatalf("code=%d err=%s", code, &errout)
	}
	if want := "tool-feedback-slicer-26996c1a  slicer  friction  slicer  reports 2  runs 1  Print the id\n  not published: boom\n"; out.String() != want {
		t.Fatalf("output %q, want %q", out.String(), want)
	}
	empty := App{Call: func(_ context.Context, _ string, _ any, result any) error {
		return json.Unmarshal([]byte(`{"entries":[]}`), result)
	}}
	out.Reset()
	if code := empty.Run(context.Background(), []string{"feedback", "inbox"}, &out, &errout); code != 0 || out.String() != "no staged feedback\n" {
		t.Fatalf("empty inbox: code %d, output %q", code, out.String())
	}
}

// S2098: accept needs a terminal, asks before it publishes, and does nothing
// unless the owner answers yes.
func TestFeedbackAcceptNeedsATerminalAndAYes(t *testing.T) {
	const key = "tool-feedback-slicer-26996c1a"
	inbox := `{"entries":[{"key":"` + key + `","tool":"slicer","kind":"friction","proposal":"Print the id","project":"slicer","sources":1,"runs":1}]}`
	// The entry and the question go to stderr, so the owner sees what is published.
	const entry = key + "  slicer  friction  slicer  reports 1  runs 1  Print the id\n"
	for _, tc := range []struct {
		name     string
		terminal bool
		input    string
		methods  []string
		code     int
		out      string
		errOut   string
	}{
		{"no terminal", false, "y\n", nil, ExitFailure, "", ""},
		{"no", true, "n\n", []string{"feedback.inbox"}, ExitOK, "cancelled\n", entry + "publish to slicer? [y/N] "},
		{"yes", true, "y\n", []string{"feedback.inbox", "feedback.accept"}, ExitOK, "filed S190 in slicer\n", entry + "publish to slicer? [y/N] "},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var methods []string
			a := App{
				Terminal: func() bool { return tc.terminal },
				Input:    strings.NewReader(tc.input),
				Call: func(_ context.Context, method string, params, result any) error {
					methods = append(methods, method)
					if method == "feedback.accept" {
						raw, _ := json.Marshal(params)
						if string(raw) != `{"key":"`+key+`"}` {
							t.Errorf("accept params %s", raw)
						}
						return json.Unmarshal([]byte(`{"key":"`+key+`","project":"slicer","outcome":"filed","id":"S190"}`), result)
					}
					return json.Unmarshal([]byte(inbox), result)
				},
			}
			var out, errout bytes.Buffer
			code := a.Run(context.Background(), []string{"feedback", "accept", key}, &out, &errout)
			if code != tc.code || !reflect.DeepEqual(methods, tc.methods) || out.String() != tc.out || (tc.terminal && errout.String() != tc.errOut) {
				t.Fatalf("code %d (want %d), methods %q (want %q), output %q (want %q), err %q", code, tc.code, methods, tc.methods, out.String(), tc.out, errout.String())
			}
		})
	}
}

// S2098: merge and drop send their keys to the daemon and print what changed.
func TestFeedbackMergeAndDropCallTheDaemon(t *testing.T) {
	for _, tc := range []struct {
		args   []string
		method string
		params map[string]any
		result string
		want   string
	}{
		{[]string{"feedback", "merge", "k1", "k2"}, "feedback.merge", map[string]any{"from": "k1", "into": "k2"}, `{"into":"k2"}`, "merged k1 into k2\n"},
		{[]string{"feedback", "drop", "k1"}, "feedback.drop", map[string]any{"key": "k1"}, `{"key":"k1"}`, "dropped k1\n"},
	} {
		t.Run(tc.method, func(t *testing.T) {
			a := App{Call: func(_ context.Context, method string, params, result any) error {
				raw, _ := json.Marshal(params)
				var got map[string]any
				json.Unmarshal(raw, &got)
				if method != tc.method || !reflect.DeepEqual(got, tc.params) {
					t.Fatalf("call %s %s, want %s with %v", method, raw, tc.method, tc.params)
				}
				return json.Unmarshal([]byte(tc.result), result)
			}}
			var out, errout bytes.Buffer
			if code := a.Run(context.Background(), tc.args, &out, &errout); code != 0 || out.String() != tc.want {
				t.Fatalf("code=%d output %q, want %q, err %s", code, out.String(), tc.want, &errout)
			}
		})
	}
}

// S1823 (adj 1226-1230): ork feedback consolidate lists the groups of likely
// duplicate open tool-feedback slices, and --apply KEEPER confirms one group.
func TestFeedbackConsolidateCommandPrintsGroupsAndApplied(t *testing.T) {
	group := `{"keeper":{"id":"S41","title":"Print the id"},"duplicates":[{"id":"S42","title":"Print the id twice"},{"id":"S43","title":"Print it again"}]}`
	for _, tc := range []struct {
		name   string
		args   []string
		result string
		params map[string]any
		want   string
		json   bool
	}{
		{"groups", []string{"feedback", "consolidate", "P"}, `{"project":"P","groups":[` + group + `],"applied":false}`, map[string]any{"project": "P"},
			"keep S41: Print the id\n  retire S42: Print the id twice\n  retire S43: Print it again\nconfirm with: ork feedback consolidate P --apply S41\n", false},
		{"no duplicates", []string{"feedback", "consolidate", "P"}, `{"project":"P","groups":[],"applied":false}`, map[string]any{"project": "P"}, "no likely duplicates in P\n", false},
		{"applied", []string{"feedback", "consolidate", "P", "--apply", "S41"}, `{"project":"P","groups":[` + group + `],"applied":true}`,
			map[string]any{"project": "P", "apply": "S41"}, "retired S42, S43 into S41 in P\n", false},
		{"json", []string{"feedback", "consolidate", "P", "--json"}, `{"project":"P","groups":[],"applied":false}`, map[string]any{"project": "P"}, "", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			calls := 0
			a := App{Call: func(_ context.Context, method string, params, result any) error {
				calls++
				raw, _ := json.Marshal(params)
				var got map[string]any
				json.Unmarshal(raw, &got)
				if method != "feedback.consolidate" || !reflect.DeepEqual(got, tc.params) {
					t.Fatalf("call %s %s, want feedback.consolidate with %v", method, raw, tc.params)
				}
				return json.Unmarshal([]byte(tc.result), result)
			}}
			var out, errout bytes.Buffer
			if code := a.Run(context.Background(), tc.args, &out, &errout); code != 0 || calls != 1 {
				t.Fatalf("code=%d calls=%d err=%s", code, calls, &errout)
			}
			if tc.json {
				var p map[string]any
				if err := json.Unmarshal(out.Bytes(), &p); err != nil || p["project"] != "P" {
					t.Fatalf("json %s", &out)
				}
				return
			}
			if out.String() != tc.want {
				t.Fatalf("output %q, want %q", out.String(), tc.want)
			}
		})
	}
}

func TestFeedbackConsolidateCommandUsage(t *testing.T) {
	calls := 0
	a := App{Call: func(context.Context, string, any, any) error { calls++; return nil }}
	for name, args := range map[string][]string{
		"no project":   {"feedback", "consolidate"},
		"two projects": {"feedback", "consolidate", "P", "Q"},
	} {
		t.Run(name, func(t *testing.T) {
			var out, errout bytes.Buffer
			if code := a.Run(context.Background(), args, &out, &errout); code != 2 || !strings.Contains(errout.String(), "feedback consolidate:") {
				t.Errorf("args=%v code=%d err=%q", args, code, errout.String())
			}
		})
	}
	if calls != 0 {
		t.Fatalf("usage dialed the daemon %d times", calls)
	}
}
