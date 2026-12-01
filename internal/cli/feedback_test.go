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

// S723 (*proposed*; adj 768, 771): ork feedback files an owner's or an
// orchestrator's tool feedback entry through the daemon.

var feedbackArgs = []string{"feedback", "P", "--tool", "slicer", "--kind", "friction", "--proposal", "Print the id", "--evidence", "ran a | b twice", "--by", "Jon", "--item", "S12", "--run", "run-1"}

func TestFeedbackCommandFilesAndPrintsTheItem(t *testing.T) {
	for _, tc := range []struct {
		name, result, want string
		json               bool
	}{
		{"filed", `{"key":"k","project":"slicer","filed":"S190"}`, "filed S190 in slicer\n", false},
		{"existing", `{"key":"k","project":"slicer","filed":"S190","existing":true}`, "S190 in slicer is already filed\n", false},
		{"asked", `{"key":"k","project":"slicer","asked":12}`, "asked adj #12 in slicer\n", false},
		{"near", `{"key":"k","project":"slicer","filed":"S190","near":["S41","S42"]}`, "filed S190 in slicer\npossible duplicate of S41, S42\n", false},
		{"json", `{"key":"k","project":"slicer","filed":"S190"}`, "", true},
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
				if err := json.Unmarshal(out.Bytes(), &p); err != nil || p["filed"] != "S190" || p["project"] != "slicer" || p["key"] != "k" {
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

// S765 (*proposed*): a newly filed entry prints done-title matches after the
// filed line and after any possible-duplicate line. --json carries them as covered.
func TestFeedbackCommandPrintsCoveredByDone(t *testing.T) {
	for _, tc := range []struct {
		name, result, want string
		json               bool
	}{
		{
			name:   "near and covered",
			result: `{"key":"k","project":"slicer","filed":"S190","near":["S41"],"covered":["S12","S13"]}`,
			want:   "filed S190 in slicer\npossible duplicate of S41\npossibly covered by done S12, S13\n",
		},
		{
			name:   "covered only",
			result: `{"key":"k","project":"slicer","filed":"S190","covered":["S12"]}`,
			want:   "filed S190 in slicer\npossibly covered by done S12\n",
		},
		{
			name:   "json",
			result: `{"key":"k","project":"slicer","filed":"S190","covered":["S12"]}`,
			json:   true,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a := App{Call: func(_ context.Context, method string, _ any, result any) error {
				if method != "feedback.file" {
					t.Fatalf("method %s", method)
				}
				return json.Unmarshal([]byte(tc.result), result)
			}}
			args := []string{"feedback", "P", "--tool", "slicer", "--kind", "friction", "--proposal", "Print the id", "--evidence", "e", "--by", "Jon"}
			if tc.json {
				args = append(args, "--json")
			}
			var out, errout bytes.Buffer
			if code := a.Run(context.Background(), args, &out, &errout); code != 0 {
				t.Fatalf("code=%d err=%s", code, &errout)
			}
			if tc.json {
				var p map[string]any
				if err := json.Unmarshal(out.Bytes(), &p); err != nil {
					t.Fatal(err)
				}
				got, _ := p["covered"].([]any)
				if len(got) != 1 || got[0] != "S12" {
					t.Fatalf("json covered %#v, want [S12]: %s", p["covered"], &out)
				}
				return
			}
			if tc.name == "covered only" && strings.Contains(out.String(), "possible duplicate") {
				t.Fatalf("output %q has a possible-duplicate line", out.String())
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
		return json.Unmarshal([]byte(`{"key":"k","project":"P","filed":"S190"}`), result)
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
	section := strings.Join(feedbackSection(t, "Where it is filed"), "\n")
	if !strings.Contains(section, "ork feedback") {
		t.Errorf("the Where it is filed section does not name ork feedback:\n%s", section)
	}
}

func TestFeedbackHelpPrintsItsBlock(t *testing.T) {
	var want string
	for _, b := range usageBlocks(t) {
		if reflect.DeepEqual(b.words, []string{"feedback"}) {
			want += b.text
		}
	}
	if !strings.HasPrefix(want, "  ork feedback P --tool T --kind K") || !strings.Contains(want, "--by NAME") {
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
