// SPDX-License-Identifier: GPL-3.0-or-later

package cli

import (
	"context"
	"encoding/json"
	"fmt"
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
		{[]string{"api", "spec"}, "api spec takes one ID"},
		{[]string{"api", "spec", "S10", "S11"}, "api spec takes one ID"},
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
		if !strings.Contains(stderr, "ork api outline") || !strings.Contains(stderr, "ork api sym") || !strings.Contains(stderr, "ork api spec") {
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

const (
	apiShow12  = `{"id":12,"title":"Corrections edit the entry","status":"decided","key":"changelog.correct-entry","decision":"Edit the entry in place","rationale":"One file per slice"}`
	apiCheck12 = `{"decided":[{"id":12,"key":"changelog.correct-entry","title":"Corrections edit the entry","status":"decided","decision":"Edit the entry in place","rationale":"One file per slice"}]}`
	apiShow7   = `{"id":7,"title":"Open record","status":"open","decision":"LEAK-DECISION","rationale":"LEAK-RATIONALE"}`
)

// apiSpecRaw is one slice whose Why is 200 lines. The lead cites adj 7, the
// boundary cites a key adj does not hold, and the Why cites one record twice.
func apiSpecRaw(t *testing.T) string {
	t.Helper()
	lines := []string{"See `changelog.correct-entry` and adj 12, then again `changelog.correct-entry` and adj 12."}
	for i := 2; i <= 200; i++ {
		lines = append(lines, fmt.Sprintf("why line %d", i))
	}
	doc := map[string]any{
		"id": "S10", "title": "Spec view", "has_slice": true,
		"slice": map[string]any{
			"id": "S10", "title": "Spec view",
			"lead":     []string{"Lead cites adj 7."},
			"boundary": "Boundary cites `storage.missing-key`.",
			"sections": []map[string]string{
				{"heading": "Why", "body": strings.Join(lines, "\n")},
				{"heading": "Files", "body": "The files live here."},
			},
		},
	}
	b, err := json.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func apiSpecRoutes(root string) []clitest.Route {
	return []clitest.Route{
		{Tool: "adj", Args: []string{"show", "7", "--json", "--root", root}, Stdout: apiShow7},
		{Tool: "adj", Args: []string{"show", "12", "--json", "--root", root}, Stdout: apiShow12},
		{Tool: "adj", Args: []string{"check", "changelog.correct-entry", "--json", "--root", root}, Stdout: apiCheck12},
		{Tool: "adj", Args: []string{"check", "storage.missing-key", "--json", "--root", root}, Stdout: `{"decided":[],"open":[],"closed":[]}`},
	}
}

func TestAPISpecPrintsSectionsAndKeyLines(t *testing.T) {
	root := t.TempDir()
	raw := apiSpecRaw(t)
	routes := append([]clitest.Route{{Tool: "slicer", Args: []string{"show", "S10", "--json", "--lean", "--root", root}, Stdout: raw}}, apiSpecRoutes(root)...)
	fake := clitest.Install(t, routes...)
	app := &App{
		Getwd: func() (string, error) { return root, nil },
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
	code, stdout, stderr := run(t, app, "api", "spec", "S10")
	if code != 0 || stderr != "" {
		t.Fatalf("exit %d, stderr %q", code, stderr)
	}
	if strings.Count(stdout, "\n") <= 150 {
		t.Fatalf("output has %d lines, want more than 150", strings.Count(stdout, "\n"))
	}
	if !strings.Contains(stdout, "why line 200") {
		t.Fatal("the 200-line Why body was not printed whole")
	}
	for _, heading := range []string{"## Why\n\nSee `changelog.correct-entry`", "## Files\n\nThe files live here."} {
		if !strings.Contains(stdout, heading) {
			t.Fatalf("output lacks %q\n%s", heading, stdout)
		}
	}
	if !strings.Contains(stdout, "\nBoundary cites `storage.missing-key`.\n") {
		t.Fatal("boundary is not its own paragraph")
	}
	line := "- adj 12 (key changelog.correct-entry, decided): Corrections edit the entry"
	if strings.Count(stdout, line) != 1 {
		t.Fatalf("merged record line count %d\n%s", strings.Count(stdout, line), stdout)
	}
	openLine := "- adj 7 (open): Open record"
	if strings.Count(stdout, openLine) != 1 || strings.Index(stdout, openLine) > strings.Index(stdout, line) {
		t.Fatalf("records are not one line each in id order\n%s", stdout)
	}
	missing := "- storage.missing-key: not found"
	if strings.Count(stdout, missing) != 1 || strings.Index(stdout, missing) < strings.Index(stdout, line) {
		t.Fatalf("missing key line\n%s", stdout)
	}
	for _, leak := range []string{"Decision:", "Rationale:", "Edit the entry in place", "One file per slice", "LEAK-DECISION", "LEAK-RATIONALE"} {
		if strings.Contains(stdout, leak) {
			t.Fatalf("output holds %q\n%s", leak, stdout)
		}
	}
	if len(fake.CallsTo("slicer")) != 1 {
		t.Fatalf("slicer calls %v", fake.CallsTo("slicer"))
	}
	for _, tool := range []string{"show", "check"} {
		n := 0
		for _, c := range fake.CallsTo("adj") {
			if len(c.Args) > 0 && c.Args[0] == tool {
				n++
			}
		}
		if tool == "show" && n != 2 || tool == "check" && n != 2 {
			t.Fatalf("adj %s calls %d, want 2: %v", tool, n, fake.CallsTo("adj"))
		}
	}
	golden(t, "cli-api-spec.txt", stdout)
}

func TestAPISpecJSONOmitsDecisionText(t *testing.T) {
	root := t.TempDir()
	raw := apiSpecRaw(t)
	routes := append([]clitest.Route{{Tool: "slicer", Args: []string{"show", "S10", "--json", "--lean", "--root", root}, Stdout: raw}}, apiSpecRoutes(root)...)
	fake := clitest.Install(t, routes...)
	app := &App{
		Getwd: func() (string, error) { return root, nil },
		Tools: Tools{Slicer: fake.Bin("slicer"), Adj: fake.Bin("adj")},
		Call: func(_ context.Context, method string, _, _ any) error {
			t.Fatalf("daemon Call %s", method)
			return nil
		},
	}
	code, stdout, stderr := run(t, app, "api", "spec", "S10", "--json")
	if code != 0 || stderr != "" {
		t.Fatalf("exit %d, stderr %q\n%s", code, stderr, stdout)
	}
	var doc struct {
		ID       string `json:"id"`
		Title    string `json:"title"`
		Boundary string `json:"boundary"`
		Sections []struct {
			Heading string `json:"heading"`
			Body    string `json:"body"`
		} `json:"sections"`
		Keys []struct {
			ID     int    `json:"id"`
			Key    string `json:"key"`
			Status string `json:"status"`
			Title  string `json:"title"`
		} `json:"keys"`
		Missing    []string `json:"missing"`
		Unreadable []string `json:"unreadable"`
	}
	mustJSON(t, stdout, &doc)
	if doc.ID != "S10" || doc.Title != "Spec view" || doc.Boundary != "Boundary cites `storage.missing-key`." || len(doc.Sections) != 2 {
		t.Fatalf("doc id %s title %s boundary %q sections %d", doc.ID, doc.Title, doc.Boundary, len(doc.Sections))
	}
	if doc.Sections[0].Heading != "Why" || !strings.Contains(doc.Sections[0].Body, "why line 200") || doc.Sections[1].Heading != "Files" {
		t.Fatalf("sections %+v", doc.Sections)
	}
	if len(doc.Keys) != 2 || doc.Keys[0].ID != 7 || doc.Keys[0].Key != "" || doc.Keys[0].Status != "open" || doc.Keys[0].Title != "Open record" {
		t.Fatalf("keys %+v", doc.Keys)
	}
	if doc.Keys[1].ID != 12 || doc.Keys[1].Key != "changelog.correct-entry" || doc.Keys[1].Status != "decided" || doc.Keys[1].Title != "Corrections edit the entry" {
		t.Fatalf("merged key %+v", doc.Keys[1])
	}
	if len(doc.Missing) != 1 || doc.Missing[0] != "storage.missing-key" {
		t.Fatalf("missing %+v", doc.Missing)
	}
	if doc.Unreadable != nil || strings.Contains(stdout, `"unreadable"`) {
		t.Fatalf("empty unreadable list was not omitted:\n%s", stdout)
	}
	for _, leak := range []string{`"decision"`, `"rationale"`, "Edit the entry in place", "One file per slice", "LEAK-DECISION", "LEAK-RATIONALE"} {
		if strings.Contains(stdout, leak) {
			t.Fatalf("JSON holds %q\n%s", leak, stdout)
		}
	}
	golden(t, "cli-api-spec.json", stdout)
}

func TestAPISpecKeepsSectionsWhenAKeyCannotBeRead(t *testing.T) {
	root := t.TempDir()
	doc := map[string]any{
		"id": "S10", "title": "Spec view",
		"slice": map[string]any{
			"id": "S10", "title": "Spec view", "boundary": "Stay inside.",
			"sections": []map[string]string{{"heading": "Why", "body": "See `storage.broken-key`."}},
		},
	}
	raw, err := json.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	fake := clitest.Install(t,
		clitest.Route{Tool: "slicer", Args: []string{"show", "S10", "--json", "--lean", "--root", root}, Stdout: string(raw)},
		clitest.Route{Tool: "adj", Args: []string{"check", "storage.broken-key", "--json", "--root", root}, Exit: 1, Stderr: "adj: down"},
	)
	app := &App{
		Getwd: func() (string, error) { return root, nil },
		Tools: Tools{Slicer: fake.Bin("slicer"), Adj: fake.Bin("adj")},
		Call: func(_ context.Context, method string, _, _ any) error {
			t.Fatalf("daemon Call %s", method)
			return nil
		},
	}
	code, stdout, stderr := run(t, app, "api", "spec", "S10")
	if code != 0 || stderr != "" {
		t.Fatalf("exit %d, stderr %q", code, stderr)
	}
	if !strings.Contains(stdout, "## Why\n\nSee `storage.broken-key`.") || !strings.Contains(stdout, "Check incomplete: adj key storage.broken-key could not be read.") {
		t.Fatalf("output:\n%s", stdout)
	}
}

func TestAPISpecFailsWhenTheSliceCannotBeRead(t *testing.T) {
	root := t.TempDir()
	show := []string{"show", "S10", "--json", "--lean", "--root", root}
	for _, tc := range []struct {
		name  string
		route clitest.Route
	}{
		{"show fails", clitest.Route{Tool: "slicer", Args: show, Exit: 1, Stderr: "no such item"}},
		{"invalid json", clitest.Route{Tool: "slicer", Args: show, Stdout: "not-json"}},
		{"no slice", clitest.Route{Tool: "slicer", Args: show, Stdout: `{"id":"S10","title":"Bare"}`}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			fake := clitest.Install(t, tc.route)
			app := &App{
				Getwd: func() (string, error) { return root, nil },
				Tools: Tools{Slicer: fake.Bin("slicer"), Adj: fake.Bin("adj")},
				Call: func(_ context.Context, method string, _, _ any) error {
					t.Fatalf("daemon Call %s", method)
					return nil
				},
			}
			code, stdout, stderr := run(t, app, "api", "spec", "S10")
			if code != ExitFailure || stdout != "" || !strings.HasPrefix(stderr, "ork:") {
				t.Fatalf("exit %d stdout %q stderr %q", code, stdout, stderr)
			}
			code, stdout, stderr = run(t, app, "api", "spec", "S10", "--json")
			if code != ExitFailure || stderr != "" {
				t.Fatalf("json exit %d stderr %q stdout %s", code, stderr, stdout)
			}
			var e struct {
				Error struct {
					Code    string `json:"code"`
					Message string `json:"message"`
				} `json:"error"`
			}
			mustJSON(t, stdout, &e)
			if e.Error.Code == "" || e.Error.Message == "" {
				t.Fatalf("error object %+v", e.Error)
			}
		})
	}
}

func TestAPISpecNeedsNoDaemon(t *testing.T) {
	root := t.TempDir()
	raw := apiSpecRaw(t)
	routes := append([]clitest.Route{{Tool: "slicer", Args: []string{"show", "S10", "--json", "--lean", "--root", root}, Stdout: raw}}, apiSpecRoutes(root)...)
	fake := clitest.Install(t, routes...)
	app := &App{
		Getwd: func() (string, error) { return root, nil },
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
	code, stdout, stderr := run(t, app, "api", "spec", "S10")
	if code != 0 || stderr != "" || !strings.Contains(stdout, "- adj 12 (key changelog.correct-entry, decided): Corrections edit the entry") {
		t.Fatalf("exit %d stderr %q\n%s", code, stderr, stdout)
	}
}
