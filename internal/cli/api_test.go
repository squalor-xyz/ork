// SPDX-License-Identifier: GPL-3.0-or-later

package cli

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const apiSample = "package sample\n" +
	"\n" +
	"// Widget is a widget.\n" +
	"type Widget struct{}\n" +
	"\n" +
	"func (w *Widget) Draw() {}\n"

func apiFixture(t *testing.T) *App {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "sample.go"), []byte(apiSample), 0o644); err != nil {
		t.Fatal(err)
	}
	return &App{
		Getwd: func() (string, error) { return dir, nil },
		Call: func(_ context.Context, method string, _, _ any) error {
			t.Fatalf("daemon Call %s", method)
			return nil
		},
		Start: func(context.Context) error {
			t.Fatal("daemon Start")
			return nil
		},
	}
}

func TestAPIOutlineText(t *testing.T) {
	code, stdout, stderr := run(t, apiFixture(t), "api", "outline", "sample.go")
	if code != 0 || stderr != "" {
		t.Fatalf("exit %d, stderr %q", code, stderr)
	}
	golden(t, "cli-api-outline.txt", stdout)
}

func TestAPIOutlineJSON(t *testing.T) {
	code, stdout, stderr := run(t, apiFixture(t), "api", "outline", "sample.go", "--json")
	if code != 0 || stderr != "" {
		t.Fatalf("exit %d, stderr %q", code, stderr)
	}
	var doc struct {
		Path  string `json:"path"`
		Lines int    `json:"lines"`
		Items []struct {
			Kind  string `json:"kind"`
			Name  string `json:"name"`
			Start int    `json:"start"`
			End   int    `json:"end"`
		} `json:"items"`
		Cut int `json:"cut"`
	}
	mustJSON(t, stdout, &doc)
	if doc.Path != "sample.go" || doc.Lines != 6 || doc.Cut != 0 || len(doc.Items) != 2 {
		t.Fatalf("doc %+v", doc)
	}
	if doc.Items[0].Kind != "type" || doc.Items[0].Name != "Widget" || doc.Items[0].Start != 3 || doc.Items[0].End != 4 {
		t.Fatalf("type item %+v", doc.Items[0])
	}
	if doc.Items[1].Kind != "method" || doc.Items[1].Name != "(*Widget) Draw" || doc.Items[1].Start != 6 || doc.Items[1].End != 6 {
		t.Fatalf("method item %+v", doc.Items[1])
	}
	golden(t, "cli-api-outline.json", stdout)
}

func TestAPISymText(t *testing.T) {
	code, stdout, stderr := run(t, apiFixture(t), "api", "sym", "Draw")
	if code != 0 || stderr != "" {
		t.Fatalf("exit %d, stderr %q", code, stderr)
	}
	golden(t, "cli-api-sym.txt", stdout)
}

func TestAPISymJSON(t *testing.T) {
	code, stdout, stderr := run(t, apiFixture(t), "api", "sym", "Draw", "--json")
	if code != 0 || stderr != "" {
		t.Fatalf("exit %d, stderr %q", code, stderr)
	}
	var doc struct {
		Path  string `json:"path"`
		Kind  string `json:"kind"`
		Name  string `json:"name"`
		Start int    `json:"start"`
		End   int    `json:"end"`
		Lines []struct {
			N    int    `json:"n"`
			Text string `json:"text"`
		} `json:"lines"`
		Cut int `json:"cut"`
	}
	mustJSON(t, stdout, &doc)
	if doc.Path != "sample.go" || doc.Kind != "method" || doc.Name != "(*Widget) Draw" || doc.Start != 6 || doc.End != 6 || doc.Cut != 0 {
		t.Fatalf("doc %+v", doc)
	}
	if len(doc.Lines) != 1 || doc.Lines[0].N != 6 || doc.Lines[0].Text != "func (w *Widget) Draw() {}" {
		t.Fatalf("lines %+v", doc.Lines)
	}
	golden(t, "cli-api-sym.json", stdout)
}

func TestAPINeedsNoDaemon(t *testing.T) {
	app := apiFixture(t)
	for _, args := range [][]string{
		{"api", "outline", "sample.go"},
		{"api", "sym", "Draw"},
	} {
		code, stdout, stderr := run(t, app, args...)
		if code != 0 {
			t.Fatalf("%v exit %d, want 0; stderr %q", args, code, stderr)
		}
		if strings.Contains(stdout+stderr, "stale daemon") {
			t.Fatalf("%v printed a stale daemon warning\n%s%s", args, stdout, stderr)
		}
		if !strings.Contains(stdout, "(*Widget) Draw") {
			t.Fatalf("%v stdout lacks the declaration:\n%s", args, stdout)
		}
	}
}

func TestAPIUsage(t *testing.T) {
	app := apiFixture(t)
	cases := []struct {
		args []string
		msg  string
	}{
		{[]string{"api"}, "api needs a subcommand"},
		{[]string{"api", "nosuch"}, `unknown api subcommand "nosuch"`},
		{[]string{"api", "outline"}, "api outline takes one PATH"},
		{[]string{"api", "outline", "a.go", "b.go"}, "api outline takes one PATH"},
		{[]string{"api", "sym"}, "api sym needs a NAME"},
	}
	for _, tc := range cases {
		code, stdout, stderr := run(t, app, tc.args...)
		if code != ExitUsage {
			t.Fatalf("%v exit %d, want 2", tc.args, code)
		}
		if stdout != "" || !strings.Contains(stderr, "ork: "+tc.msg) {
			t.Fatalf("%v stdout %q stderr %q, want ork: %s", tc.args, stdout, stderr, tc.msg)
		}
		if !strings.Contains(stderr, "ork api outline") || !strings.Contains(stderr, "ork api sym") {
			t.Fatalf("%v did not print the group usage\n%s", tc.args, stderr)
		}

		jsonArgs := append(append([]string{}, tc.args...), "--json")
		code, stdout, stderr = run(t, app, jsonArgs...)
		if code != ExitUsage {
			t.Fatalf("%v exit %d, want 2", jsonArgs, code)
		}
		var e struct {
			Error struct {
				Code    string `json:"code"`
				Message string `json:"message"`
			} `json:"error"`
		}
		mustJSON(t, stdout, &e)
		if e.Error.Code != codeUsage || e.Error.Message != tc.msg {
			t.Fatalf("%v error %+v, want usage %q", jsonArgs, e.Error, tc.msg)
		}
		if strings.Contains(stderr, "ork api outline") {
			t.Fatalf("%v --json printed the group usage\n%s", jsonArgs, stderr)
		}
	}
}
