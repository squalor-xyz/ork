// SPDX-License-Identifier: GPL-3.0-or-later

package cli

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/squalor-xyz/ork/internal/clitest"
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

func filesShowRoute(dir, id, heading, body string) clitest.Route {
	raw, _ := json.Marshal(map[string]any{
		"slice": map[string]any{
			"sections": []map[string]string{{"heading": heading, "body": body}},
		},
	})
	return clitest.Route{
		Tool:   "slicer",
		Args:   []string{"show", id, "--json", "--lean", "--root", dir},
		Stdout: string(raw),
	}
}

func apiFilesApp(t *testing.T, dir string, routes ...clitest.Route) *App {
	t.Helper()
	fake := clitest.Install(t, routes...)
	return &App{
		Getwd: func() (string, error) { return dir, nil },
		Tools: Tools{Slicer: fake.Bin("slicer")},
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

func TestAPIFilesText(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "sample.go"), []byte(apiSample), 0o644); err != nil {
		t.Fatal(err)
	}
	app := apiFilesApp(t, dir, filesShowRoute(dir, "S1", "files", "- `sample.go:6`\n"))
	code, stdout, stderr := run(t, app, "api", "files", "S1")
	if code != 0 || stderr != "" {
		t.Fatalf("exit %d, stderr %q\n%s", code, stderr, stdout)
	}
	golden(t, "cli-api-files.txt", stdout)
}

func TestAPIFilesJSON(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "sample.go"), []byte(apiSample), 0o644); err != nil {
		t.Fatal(err)
	}
	app := apiFilesApp(t, dir, filesShowRoute(dir, "S1", "Files", "- `sample.go:6`\n"))
	code, stdout, stderr := run(t, app, "api", "files", "S1", "--json")
	if code != 0 || stderr != "" {
		t.Fatalf("exit %d, stderr %q\n%s", code, stderr, stdout)
	}
	var doc struct {
		ID    string `json:"id"`
		Files []struct {
			Path    string `json:"path"`
			Lines   int    `json:"lines"`
			Anchors []struct {
				Start       int    `json:"start"`
				End         int    `json:"end"`
				Kind        string `json:"kind"`
				Name        string `json:"name"`
				SymbolStart int    `json:"symbol_start"`
				SymbolEnd   int    `json:"symbol_end"`
			} `json:"anchors"`
		} `json:"files"`
		Cut int `json:"cut"`
	}
	mustJSON(t, stdout, &doc)
	if doc.ID != "S1" || doc.Cut != 0 || len(doc.Files) != 1 || doc.Files[0].Path != "sample.go" || doc.Files[0].Lines != 6 {
		t.Fatalf("doc %+v", doc)
	}
	if len(doc.Files[0].Anchors) != 1 {
		t.Fatalf("anchors %+v", doc.Files[0].Anchors)
	}
	a := doc.Files[0].Anchors[0]
	if a.Kind != "method" || a.Name != "(*Widget) Draw" || a.Start != 6 || a.End != 6 || a.SymbolStart != 6 || a.SymbolEnd != 6 {
		t.Fatalf("anchor %+v", a)
	}
	golden(t, "cli-api-files.json", stdout)
}

func TestAPIFilesUsage(t *testing.T) {
	app := apiFixture(t)
	cases := []struct {
		args []string
		msg  string
	}{
		{[]string{"api", "files"}, "api files needs an ID"},
		{[]string{"api", "files", "S1", "extra"}, "api files takes one ID"},
	}
	for _, tc := range cases {
		code, stdout, stderr := run(t, app, tc.args...)
		if code != ExitUsage {
			t.Fatalf("%v exit %d, want 2", tc.args, code)
		}
		if stdout != "" || !strings.Contains(stderr, "ork: "+tc.msg) {
			t.Fatalf("%v stdout %q stderr %q, want ork: %s", tc.args, stdout, stderr, tc.msg)
		}
		if !strings.Contains(stderr, "ork api outline") || !strings.Contains(stderr, "ork api sym") || !strings.Contains(stderr, "ork api files ID") {
			t.Fatalf("%v did not print the group usage\n%s", tc.args, stderr)
		}
		// The files description starts with the same imperative as the other
		// api lines ("print"), not "prints".
		if !strings.Contains(stderr, "print each Files path") {
			t.Fatalf("%v usage verb, want %q\n%s", tc.args, "print each Files path", stderr)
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
		if strings.Contains(stdout, "ork api outline") || strings.Contains(stderr, "ork api outline") {
			t.Fatalf("%v --json printed the group usage\nstdout %s\nstderr %s", jsonArgs, stdout, stderr)
		}
	}
}

func TestAPIFilesSlicerFails(t *testing.T) {
	dir := t.TempDir()
	app := apiFilesApp(t, dir, clitest.Route{
		Tool:   "slicer",
		Args:   []string{"show", "S1", "--json", "--lean", "--root", dir},
		Stderr: "no such item\n",
		Exit:   1,
	})
	code, stdout, stderr := run(t, app, "api", "files", "S1")
	if code != 1 || stdout != "" || !strings.HasPrefix(stderr, "ork:") {
		t.Fatalf("exit %d, stdout %q, stderr %q", code, stdout, stderr)
	}
}

func TestAPIFilesBrokenExit(t *testing.T) {
	dir := t.TempDir()
	const src = "package p\n" +
		"\n" +
		"func Ok() {}\n" +
		"\n" +
		"func Bad( {\n" +
		"}\n"
	if err := os.WriteFile(filepath.Join(dir, "bad.go"), []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	app := apiFilesApp(t, dir, filesShowRoute(dir, "S1", "Files", "- `bad.go:3`\n"))
	code, stdout, stderr := run(t, app, "api", "files", "S1")
	if code != 1 || stderr != "" || !strings.Contains(stdout, "func  Ok") || strings.Contains(stdout, "func  Bad") {
		t.Fatalf("exit %d, stderr %q\n%s", code, stderr, stdout)
	}
	code, stdout, stderr = run(t, app, "api", "files", "S1", "--json")
	if code != 1 || stderr != "" || strings.HasPrefix(strings.TrimSpace(stdout), "{") || !strings.Contains(stdout, "func  Ok") {
		t.Fatalf("--json exit %d, stderr %q\n%s", code, stderr, stdout)
	}
}
