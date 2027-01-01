// SPDX-License-Identifier: GPL-3.0-or-later

package cli

import (
	"context"
	"debug/buildinfo"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime/debug"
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

// apiRefsFixture is apiFixture plus a refs dir that holds python-ref/ids.py and
// lib/lib.go, named by ORK_REFS_DIR through app.Getenv (S1111, adj 988).
func apiRefsFixture(t *testing.T) (*App, string) {
	t.Helper()
	app := apiFixture(t)
	refs := t.TempDir()
	for name, body := range map[string]string{
		"python-ref/ids.py": "def parse():\n    pass\n",
		"lib/lib.go":        "package lib\n\nfunc Draw() {}\n\nfunc Use() { Draw() }\n",
	} {
		p := filepath.Join(refs, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	app.Getenv = func(k string) string {
		if k == "ORK_REFS_DIR" {
			return refs
		}
		return ""
	}
	return app, refs
}

// TestAPIOutlineReadsRefsDirFromEnv checks that api outline reads a file under
// the dir ORK_REFS_DIR names (S1111, adj 988).
func TestAPIOutlineReadsRefsDirFromEnv(t *testing.T) {
	app, refs := apiRefsFixture(t)
	ids := filepath.Join(refs, "python-ref", "ids.py")
	code, stdout, stderr := run(t, app, "api", "outline", ids)
	if code != 0 || !strings.Contains(stdout, "parse") {
		t.Fatalf("exit %d, stdout %q, stderr %q", code, stdout, stderr)
	}
	// adj 1023: a file under the refs dir prints as its absolute path.
	if !strings.HasPrefix(stdout, ids+"  ") {
		t.Fatalf("outline stdout %q does not start with the absolute path %s", stdout, ids)
	}
	code, stdout, stderr = run(t, app, "api", "outline", ids, "--json")
	if code != 0 {
		t.Fatalf("json: exit %d, stdout %q, stderr %q", code, stdout, stderr)
	}
	var doc struct {
		Path string `json:"path"`
	}
	mustJSON(t, stdout, &doc)
	if doc.Path != ids {
		t.Fatalf("json path %q, want %q", doc.Path, ids)
	}
}

// TestAPISymAndRefsReadRefsDirFromEnv checks that api sym and refs read a path
// under the refs dir and print absolute file paths (S1111, adj 988, adj 1023).
func TestAPISymAndRefsReadRefsDirFromEnv(t *testing.T) {
	app, refs := apiRefsFixture(t)
	ids := filepath.Join(refs, "python-ref", "ids.py")
	lib := filepath.Join(refs, "lib", "lib.go")
	code, stdout, stderr := run(t, app, "api", "sym", "parse", filepath.Join(refs, "python-ref"))
	if code != 0 || !strings.Contains(stdout, "parse") || !strings.Contains(stdout, ids+":1-2") {
		t.Fatalf("sym: exit %d, stdout %q, stderr %q, want %s:1-2", code, stdout, stderr, ids)
	}
	code, stdout, stderr = run(t, app, "api", "refs", "Draw", filepath.Join(refs, "lib"))
	if code != 0 || !strings.Contains(stdout, "Use") || !strings.Contains(stdout, lib+":5") {
		t.Fatalf("refs: exit %d, stdout %q, stderr %q, want %s:5", code, stdout, stderr, lib)
	}
	for _, tc := range []struct {
		args []string
		want string
	}{
		{[]string{"api", "sym", "parse", filepath.Join(refs, "python-ref"), "--json"}, ids},
		{[]string{"api", "refs", "Draw", filepath.Join(refs, "lib"), "--json"}, lib},
	} {
		code, stdout, stderr = run(t, app, tc.args...)
		if code != 0 {
			t.Fatalf("%v: exit %d, stdout %q, stderr %q", tc.args, code, stdout, stderr)
		}
		var doc struct {
			Path  string `json:"path"`
			Items []struct {
				Path string `json:"path"`
			} `json:"items"`
		}
		mustJSON(t, stdout, &doc)
		got := doc.Path
		if len(doc.Items) > 0 {
			got = doc.Items[0].Path
		}
		if got != tc.want {
			t.Fatalf("%v: json path %q, want %q (stdout %q)", tc.args, got, tc.want, stdout)
		}
	}
}

// TestAPIRefsDirGuards checks that every path the refs dir does not cover is
// still refused (S1111, adj 988).
// ork:passes-on-base
func TestAPIRefsDirGuards(t *testing.T) {
	app, refs := apiRefsFixture(t)
	other := t.TempDir()
	if err := os.WriteFile(filepath.Join(other, "other.py"), []byte("def other():\n    pass\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(other, "other.py"), filepath.Join(refs, "link.py")); err != nil {
		t.Fatal(err)
	}
	withRefs := app.Getenv
	ids := filepath.Join(refs, "python-ref", "ids.py")
	const want = "is outside the working directory"
	cases := []struct {
		name   string
		getenv func(string) string
		args   []string
	}{
		{"unset", func(string) string { return "" }, []string{"api", "outline", ids}},
		{"relative", func(k string) string {
			if k == "ORK_REFS_DIR" {
				return "refs"
			}
			return ""
		}, []string{"api", "outline", ids}},
		{"sibling", withRefs, []string{"api", "outline", filepath.Join(other, "other.py")}},
		{"dotdot", withRefs, []string{"api", "outline", refs + "/../" + filepath.Base(other) + "/other.py"}},
		{"mixed", withRefs, []string{"api", "sym", "parse", filepath.Join(refs, "python-ref"), other}},
		{"symlink", withRefs, []string{"api", "outline", filepath.Join(refs, "link.py")}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			app.Getenv = c.getenv
			code, stdout, stderr := run(t, app, c.args...)
			if code != 2 || !strings.Contains(stdout+stderr, want) {
				t.Fatalf("exit %d, stdout %q, stderr %q, want exit 2 and %q", code, stdout, stderr, want)
			}
		})
	}
	app.Getenv = withRefs
	code, stdout, stderr := run(t, app, "api", "outline", "sample.go")
	if code != 0 || !strings.Contains(stdout, "Widget") || !strings.HasPrefix(stdout, "sample.go  ") {
		t.Fatalf("worktree outline: exit %d, stdout %q, stderr %q", code, stdout, stderr)
	}
}

// apiCitedFixture is apiFixture plus a cited file, cited/ids.py, and a cited
// dir, lib, both outside the worktree, named by ORK_CITED_PATHS through
// app.Getenv (S1135, adj 1273). lib holds lib.go.
func apiCitedFixture(t *testing.T) (app *App, file, dir string) {
	t.Helper()
	app = apiFixture(t)
	outside := resolvedTemp(t)
	file = filepath.Join(outside, "cited", "ids.py")
	dir = filepath.Join(outside, "lib")
	for name, body := range map[string]string{
		file:                         "def parse():\n    pass\n",
		filepath.Join(dir, "lib.go"): "package lib\n\nfunc Draw() {}\n\nfunc Use() { Draw() }\n",
	} {
		if err := os.MkdirAll(filepath.Dir(name), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(name, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	app.Getenv = func(k string) string {
		if k == "ORK_CITED_PATHS" {
			return file + "\n" + dir
		}
		return ""
	}
	return app, file, dir
}

// TestAPIOutlineReadsCitedPathsFromEnv checks that api outline reads a cited
// file, a file under a cited dir and the cited dir itself, and prints absolute
// paths (S1135, adj 1273).
func TestAPIOutlineReadsCitedPathsFromEnv(t *testing.T) {
	app, file, dir := apiCitedFixture(t)
	lib := filepath.Join(dir, "lib.go")
	for _, path := range []string{file, lib, dir} {
		code, stdout, stderr := run(t, app, "api", "outline", path)
		if code != 0 || stderr != "" || !strings.Contains(stdout, path) {
			t.Fatalf("outline %s: exit %d, stdout %q, stderr %q", path, code, stdout, stderr)
		}
	}
	code, stdout, stderr := run(t, app, "api", "outline", file, "--json")
	if code != 0 {
		t.Fatalf("json: exit %d, stdout %q, stderr %q", code, stdout, stderr)
	}
	var doc struct {
		Path string `json:"path"`
	}
	mustJSON(t, stdout, &doc)
	if doc.Path != file {
		t.Fatalf("json path %q, want %q", doc.Path, file)
	}
}

// TestAPISymAndRefsReadCitedPathsFromEnv checks that api sym and refs find a
// definition in a cited file and a use under a cited dir, and print absolute
// file paths (S1135, adj 1273).
func TestAPISymAndRefsReadCitedPathsFromEnv(t *testing.T) {
	app, file, dir := apiCitedFixture(t)
	lib := filepath.Join(dir, "lib.go")
	code, stdout, stderr := run(t, app, "api", "sym", "parse", file)
	if code != 0 || !strings.Contains(stdout, file+":1-2") {
		t.Fatalf("sym: exit %d, stdout %q, stderr %q, want %s:1-2", code, stdout, stderr, file)
	}
	code, stdout, stderr = run(t, app, "api", "refs", "Draw", dir)
	if code != 0 || !strings.Contains(stdout, "Use") || !strings.Contains(stdout, lib+":5") {
		t.Fatalf("refs: exit %d, stdout %q, stderr %q, want %s:5", code, stdout, stderr, lib)
	}
}

// TestAPICitedPathsGuards checks that every path the cited paths do not cover
// is still refused: an unset variable, a sibling of a cited file, its parent
// dir, a relative path to it, a symlink under a cited dir that leaves it, and a
// sym command whose paths have different roots (S1135, adj 1273).
// ork:passes-on-base
func TestAPICitedPathsGuards(t *testing.T) {
	app, file, dir := apiCitedFixture(t)
	sibling := filepath.Join(filepath.Dir(file), "other.py")
	if err := os.WriteFile(sibling, []byte("def other():\n    pass\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	target := t.TempDir()
	if err := os.WriteFile(filepath.Join(target, "leak.py"), []byte("def leak():\n    pass\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(target, "leak.py"), filepath.Join(dir, "link.py")); err != nil {
		t.Fatal(err)
	}
	worktree, err := app.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	rel, err := filepath.Rel(worktree, file)
	if err != nil {
		t.Fatal(err)
	}
	withCited := app.Getenv
	// top is a cited file whose parent, outside, holds the cited dir: the two
	// paths of one command then have nested roots, which share no one root.
	top := filepath.Join(filepath.Dir(dir), "top.py")
	if err := os.WriteFile(top, []byte("def top():\n    pass\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	withTop := func(k string) string {
		if k == "ORK_CITED_PATHS" {
			return file + "\n" + dir + "\n" + top
		}
		return ""
	}
	const want = "is outside the working directory"
	cases := []struct {
		name   string
		getenv func(string) string
		args   []string
	}{
		{"unset", func(string) string { return "" }, []string{"api", "outline", file}},
		{"sibling", withCited, []string{"api", "outline", sibling}},
		{"parent", withCited, []string{"api", "outline", filepath.Dir(file)}},
		{"relative", withCited, []string{"api", "outline", rel}},
		{"symlink", withCited, []string{"api", "outline", filepath.Join(dir, "link.py")}},
		{"mixed roots", withCited, []string{"api", "sym", "parse", file, dir}},
		{"nested roots, dir first", withTop, []string{"api", "sym", "parse", dir, top}},
		{"nested roots, file first", withTop, []string{"api", "sym", "parse", top, dir}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			app.Getenv = c.getenv
			code, stdout, stderr := run(t, app, c.args...)
			if code != 2 || !strings.Contains(stdout+stderr, want) {
				t.Fatalf("exit %d, stdout %q, stderr %q, want exit 2 and %q", code, stdout, stderr, want)
			}
		})
	}
}

// TestAPICitedSymlinkFileReadsItsTarget checks that a cited file which is a
// symlink is read through the link, from the parent of its target, so outline
// prints the target's absolute path (S1135, adj 1273).
func TestAPICitedSymlinkFileReadsItsTarget(t *testing.T) {
	app := apiFixture(t)
	outside := t.TempDir()
	target := filepath.Join(outside, "real", "x.py")
	link := filepath.Join(outside, "cited", "link.py")
	for _, p := range []string{target, link} {
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(target, []byte("def parse():\n    pass\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, link); err != nil {
		t.Fatal(err)
	}
	app.Getenv = func(k string) string {
		if k == "ORK_CITED_PATHS" {
			return link
		}
		return ""
	}
	resolved, err := filepath.EvalSymlinks(target)
	if err != nil {
		t.Fatal(err)
	}
	code, stdout, stderr := run(t, app, "api", "outline", link)
	if code != 0 || stderr != "" || !strings.HasPrefix(stdout, resolved+"  ") {
		t.Fatalf("exit %d, stdout %q, stderr %q, want a prefix of %s", code, stdout, stderr, resolved)
	}
}

// TestAPIOutlineRepeatedMatch checks that a repeated --match keeps the items
// whose name contains any of the texts, in text and JSON output (S1348).
func TestAPIOutlineRepeatedMatch(t *testing.T) {
	app := apiFixture(t)
	dir, err := app.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	const multi = "package sample\n\nfunc Alpha() {}\n\nfunc Beta() {}\n\nfunc Gamma() {}\n"
	if err := os.WriteFile(filepath.Join(dir, "multi.go"), []byte(multi), 0o644); err != nil {
		t.Fatal(err)
	}
	code, stdout, stderr := run(t, app, "api", "outline", "multi.go", "--match", "Alpha", "--match", "Gamma")
	if code != 0 || stderr != "" {
		t.Fatalf("exit %d, stderr %q", code, stderr)
	}
	if !strings.Contains(stdout, "Alpha") || !strings.Contains(stdout, "Gamma") || strings.Contains(stdout, "Beta") {
		t.Fatalf("text = %q, want Alpha and Gamma and not Beta", stdout)
	}
	code, stdout, stderr = run(t, app, "api", "outline", "multi.go", "--match", "Alpha", "--match", "Gamma", "--json")
	if code != 0 || stderr != "" {
		t.Fatalf("json: exit %d, stderr %q", code, stderr)
	}
	var doc struct {
		Items []struct {
			Name string `json:"name"`
		} `json:"items"`
	}
	mustJSON(t, stdout, &doc)
	if len(doc.Items) != 2 || doc.Items[0].Name != "Alpha" || doc.Items[1].Name != "Gamma" {
		t.Fatalf("json items = %+v, want Alpha and Gamma", doc.Items)
	}
}

func TestAPISymText(t *testing.T) {
	code, stdout, stderr := run(t, apiFixture(t), "api", "sym", "Draw")
	if code != 0 || stderr != "" {
		t.Fatalf("exit %d, stderr %q", code, stderr)
	}
	golden(t, "cli-api-sym.txt", stdout)
}

func TestAPIRefsTextAndJSON(t *testing.T) {
	app := apiFixture(t)
	dir, err := app.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	const use = "package sample\n" +
		"\n" +
		"func Use() {\n" +
		"\tDraw()\n" +
		"}\n"
	if err := os.WriteFile(filepath.Join(dir, "use.go"), []byte(use), 0o644); err != nil {
		t.Fatal(err)
	}
	code, stdout, stderr := run(t, app, "api", "refs", "Draw")
	const want = "use.go:4  Use\n"
	if code != 0 || stderr != "" || stdout != want {
		t.Fatalf("exit %d, stderr %q\n--- got\n%s\n--- want\n%s", code, stderr, stdout, want)
	}
	code, stdout, stderr = run(t, app, "api", "refs", "Draw", "--json")
	if code != 0 || stderr != "" {
		t.Fatalf("json exit %d, stderr %q", code, stderr)
	}
	var doc struct {
		Name  string `json:"name"`
		Items []struct {
			Path string `json:"path"`
			Line int    `json:"line"`
			In   string `json:"in"`
		} `json:"items"`
		Cut int `json:"cut"`
	}
	mustJSON(t, stdout, &doc)
	if doc.Name != "Draw" || doc.Cut != 0 || len(doc.Items) != 1 {
		t.Fatalf("doc %+v", doc)
	}
	if doc.Items[0].Path != "use.go" || doc.Items[0].Line != 4 || doc.Items[0].In != "Use" {
		t.Fatalf("item %+v", doc.Items[0])
	}
}

func TestAPIRefsUsage(t *testing.T) {
	app := apiFixture(t)
	code, stdout, stderr := run(t, app, "api", "refs")
	if code != ExitUsage {
		t.Fatalf("exit %d, want 2", code)
	}
	if stdout != "" || !strings.Contains(stderr, "ork: api refs needs a NAME or PKG.NAME\n") {
		t.Fatalf("stdout %q stderr %q", stdout, stderr)
	}
	if !strings.Contains(stderr, "ork api refs NAME|PKG.NAME [PATH...] [--match TEXT] [--guards] [--json]") {
		t.Fatalf("group usage lacks ork api refs NAME|PKG.NAME\n%s", stderr)
	}
	code, stdout, stderr = run(t, app, "api", "refs", "--json")
	if code != ExitUsage {
		t.Fatalf("json exit %d, want 2", code)
	}
	var e struct {
		Error struct {
			Code    string `json:"code"`
			Message string `json:"message"`
		} `json:"error"`
	}
	mustJSON(t, stdout, &e)
	if e.Error.Code != codeUsage || e.Error.Message != "api refs needs a NAME or PKG.NAME" {
		t.Fatalf("error %+v", e.Error)
	}
	if strings.Contains(stdout, "ork api refs") || strings.Contains(stderr, "ork api refs") {
		t.Fatalf("--json printed the group usage\nstdout %s\nstderr %s", stdout, stderr)
	}
}

func TestAPIRefsGuards(t *testing.T) {
	app := apiFixture(t)
	dir, err := app.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "use.go"), []byte("package sample\nfunc Use() { if ready { Draw() } }\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	code, stdout, stderr := run(t, app, "api", "refs", "Draw", "--guards")
	if code != 0 || stderr != "" || stdout != "use.go:2  Use\n    if ready\n" {
		t.Fatalf("exit %d stderr %q stdout %q", code, stderr, stdout)
	}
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

// TestAPISymMatchSaysUsePath checks that api sym --match (S1633) exits 2 and
// tells the caller to narrow by PATH instead.
func TestAPISymMatchSaysUsePath(t *testing.T) {
	app := apiFixture(t)
	for _, args := range [][]string{
		{"api", "sym", "Draw", "--match", "cli"},
		{"api", "sym", "Draw", "--match=cli"},
	} {
		code, stdout, stderr := run(t, app, args...)
		if code != ExitUsage {
			t.Fatalf("%v exit %d, want 2; stderr %q", args, code, stderr)
		}
		if stdout != "" {
			t.Fatalf("%v stdout %q, want empty", args, stdout)
		}
		if !strings.Contains(stderr, "api sym has no --match") || !strings.Contains(stderr, "ork api sym NAME PATH...") {
			t.Fatalf("%v stderr %q lacks the PATH hint", args, stderr)
		}
	}
	jsonArgs := []string{"api", "sym", "Draw", "--match", "cli", "--json"}
	code, stdout, _ := run(t, app, jsonArgs...)
	if code != ExitUsage {
		t.Fatalf("%v exit %d, want 2", jsonArgs, code)
	}
	var e struct {
		Error struct {
			Message string `json:"message"`
		} `json:"error"`
	}
	mustJSON(t, stdout, &e)
	if !strings.Contains(e.Error.Message, "api sym has no --match") || !strings.Contains(e.Error.Message, "ork api sym NAME PATH...") {
		t.Fatalf("%v message %q lacks the PATH hint", jsonArgs, e.Error.Message)
	}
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
	dir, rev := apiCodemapRepo(t)
	setAPIBuildRevision(t, rev)
	writeAPIChangedCodemap(t, dir)
	dirA := t.TempDir()
	app := apiFilesApp(t, dir, clitest.Route{
		Tool:   "slicer",
		Args:   []string{"show", "S1", "--json", "--lean", "--root", dir},
		Stderr: "no such item\n",
		Exit:   1,
	})
	app.Getenv = func(name string) string {
		if name == "TMPDIR" {
			return dirA
		}
		return ""
	}
	code, stdout, stderr := run(t, app, "api", "files", "S1")
	if code != 1 || stdout != "" || !strings.HasPrefix(stderr, "ork:") {
		t.Fatalf("exit %d, stdout %q, stderr %q", code, stdout, stderr)
	}
	// The failed files call must not consume the stale-codemap note: a
	// subsequent successful call in the same temp directory still prints it.
	_, call := apiCodemapNoteApp(t, dir)
	code, stdout, stderr = call(dirA, "api", "sym", "X")
	if code != 0 || stderr != "" {
		t.Fatalf("sym after failed files: exit %d, stderr %q\n%s", code, stderr, stdout)
	}
	if first, _, _ := strings.Cut(stdout, "\n"); first != apiCodemapNote(rev) {
		t.Fatalf("sym after failed files first line is not the note:\n%s", stdout)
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

// apiSpecDecisionLog marks root as a project with a decision log (S1629), so
// ork api spec runs its adj lookups.
func apiSpecDecisionLog(t *testing.T, root string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(root, ".adjudicate.json"), []byte("{}"), 0o644); err != nil {
		t.Fatal(err)
	}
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
	apiSpecDecisionLog(t, root)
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
	if len(fake.CallsTo("slicer")) != 2 {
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

func TestAPISpecLeavesOutCodeNames(t *testing.T) {
	root := t.TempDir()
	apiSpecDecisionLog(t, root)
	if err := os.MkdirAll(filepath.Join(root, "w"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "w", "w.go"), []byte("package w\n\ntype roleWatch struct{}\n\nfunc (r *roleWatch) touch() {}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	b, err := json.Marshal(map[string]any{
		"id": "S10", "title": "Spec view", "has_slice": true,
		"slice": map[string]any{
			"id": "S10", "title": "Spec view",
			"sections": []map[string]string{{"heading": "Why", "body": "Call `watch.touch`. Missing `storage.missing-key`. Config `id.prefix`. Also `json.dumps`."}},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	notFound := `{"decided":[],"open":[],"closed":[]}`
	fake := clitest.Install(t,
		clitest.Route{Tool: "slicer", Args: []string{"show", "S10", "--json", "--lean", "--root", root}, Stdout: string(b)},
		clitest.Route{Tool: "adj", Args: []string{"check", "watch.touch", "--json", "--root", root}, Stdout: notFound},
		clitest.Route{Tool: "adj", Args: []string{"check", "storage.missing-key", "--json", "--root", root}, Stdout: notFound},
		clitest.Route{Tool: "adj", Args: []string{"check", "id.prefix", "--json", "--root", root}, Stdout: notFound},
		clitest.Route{Tool: "adj", Args: []string{"check", "json.dumps", "--json", "--root", root}, Stdout: notFound},
		clitest.Route{Tool: "adj", Args: []string{"list", "--json", "--root", root}, Stdout: `{"records":[{"id":1,"key":"storage.engine","status":"decided"}]}`},
		clitest.Route{Tool: "slicer", Args: []string{"config", "id.prefix", "--json", "--root", root}, Stdout: `{"value":"S"}`},
		clitest.Route{Tool: "slicer", Args: []string{"config", "storage.missing-key", "--json", "--root", root}, Exit: 2, Stderr: "no such key"},
		clitest.Route{Tool: "slicer", Args: []string{"config", "json.dumps", "--json", "--root", root}, Exit: 2, Stderr: "no such key"},
	)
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
	_, cited, _ := strings.Cut(stdout, "## Cited decisions\n")
	if !strings.Contains(cited, "- storage.missing-key: not found") {
		t.Fatalf("Cited decisions lacks the missing key:\n%s", stdout)
	}
	if strings.Contains(cited, "watch.touch") {
		t.Fatalf("Cited decisions lists the code name watch.touch:\n%s", stdout)
	}
	if strings.Contains(cited, "id.prefix") {
		t.Fatalf("Cited decisions lists the config key id.prefix:\n%s", stdout)
	}
	if strings.Contains(cited, "json.dumps") {
		t.Fatalf("Cited decisions lists the code name json.dumps:\n%s", stdout)
	}
}

func TestAPISpecHasItsOwnIntro(t *testing.T) {
	root := t.TempDir()
	apiSpecDecisionLog(t, root)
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
	intro := "Each line is an adj key or record this slice cites and its status when this command ran."
	if !strings.Contains(stdout, "## Cited decisions\n\n"+intro) {
		t.Fatalf("the Cited decisions section does not open with the command's own intro:\n%s", stdout)
	}
	for _, briefWording := range []string{"Slice JSON above", "The role does not run slicer show", "This check is advisory and does not block the run."} {
		if strings.Contains(stdout, briefWording) {
			t.Fatalf("output holds brief wording %q:\n%s", briefWording, stdout)
		}
	}
	for _, line := range []string{"- adj 7 (open): Open record", "- adj 12 (key changelog.correct-entry, decided): Corrections edit the entry", "- storage.missing-key: not found"} {
		if !strings.Contains(stdout, line) {
			t.Fatalf("output lacks %q:\n%s", line, stdout)
		}
	}
}

// apiSpecRealSliceRaw is one slice shaped like `slicer show S811 --json --lean`:
// Why and Files have bodies, Git has an empty body, and the boundary is the
// caller's text.
func apiSpecRealSliceRaw(t *testing.T, boundary string) string {
	t.Helper()
	doc := map[string]any{
		"id": "S10", "title": "Spec view", "has_slice": true,
		"slice": map[string]any{
			"id": "S10", "title": "Spec view",
			"boundary": boundary,
			"sections": []map[string]string{
				{"heading": "Why", "body": "why body stays."},
				{"heading": "Files", "body": "files body stays."},
				{"heading": "Git", "body": ""},
			},
		},
	}
	b, err := json.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// apiSpecRealSliceApp runs `ork api spec S10` through the same fake slicer and
// adj routes as TestAPISpecKeepsSectionsWhenAKeyCannotBeRead. The slice cites
// no adj key.
func apiSpecRealSliceApp(t *testing.T, raw string) *App {
	t.Helper()
	root := t.TempDir()
	fake := clitest.Install(t,
		clitest.Route{Tool: "slicer", Args: []string{"show", "S10", "--json", "--lean", "--root", root}, Stdout: raw},
		clitest.Route{Tool: "adj", Args: []string{"check", "storage.broken-key", "--json", "--root", root}, Exit: 1, Stderr: "adj: down"},
	)
	return &App{
		Getwd: func() (string, error) { return root, nil },
		Tools: Tools{Slicer: fake.Bin("slicer"), Adj: fake.Bin("adj")},
		Call: func(_ context.Context, method string, _, _ any) error {
			t.Fatalf("daemon Call %s", method)
			return nil
		},
	}
}

func TestAPISpecSaysWhenEverySectionIsEmpty(t *testing.T) {
	raw := `{"id":"S10","has_slice":true,"slice":{"id":"S10","boundary":"**Not in this slice:**","sections":[{"heading":"Why","body":""},{"heading":"Files","body":" \t\n"},{"heading":"Check","body":""}]}}`
	app := apiSpecRealSliceApp(t, raw)
	code, stdout, stderr := run(t, app, "api", "spec", "S10")
	if code != 0 || stderr != "" {
		t.Fatalf("exit %d, stderr %q", code, stderr)
	}
	want := "S10: no section of the slice has text (empty: Why, Files, Check).\n"
	if stdout != want {
		t.Fatalf("empty sections output\n got %q\nwant %q", stdout, want)
	}
}

func TestAPISpecSaysWhenSliceHasNoSections(t *testing.T) {
	for _, tc := range []struct {
		name, raw, want string
	}{
		{"detail ID", `{"id":"S10","slice":{"id":"S11","sections":[]}}`, "S10: the slice has no sections.\n"},
		{"slice ID fallback", `{"slice":{"id":"S10","sections":[]}}`, "S10: the slice has no sections.\n"},
		{"boundary follows", `{"id":"S10","slice":{"id":"S11","sections":[],"boundary":"**Not in this slice:** no daemon work."}}`, "S10: the slice has no sections.\n\n**Not in this slice:** no daemon work.\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			app := apiSpecRealSliceApp(t, tc.raw)
			code, stdout, stderr := run(t, app, "api", "spec", "S10")
			if code != 0 || stderr != "" {
				t.Fatalf("exit %d, stderr %q", code, stderr)
			}
			if stdout != tc.want {
				t.Fatalf("no sections output\n got %q\nwant %q", stdout, tc.want)
			}
		})
	}
}

func TestAPISpecSkipsEmptySections(t *testing.T) {
	app := apiSpecRealSliceApp(t, apiSpecRealSliceRaw(t, "**Not in this slice:**"))
	code, stdout, stderr := run(t, app, "api", "spec", "S10")
	if code != 0 || stderr != "" {
		t.Fatalf("exit %d, stderr %q", code, stderr)
	}
	if strings.Contains(stdout, "## Git") {
		t.Fatalf("empty Git section was printed\n%s", stdout)
	}
	why := "## Why\n\nwhy body stays."
	files := "## Files\n\nfiles body stays."
	if !strings.Contains(stdout, why) || !strings.Contains(stdout, files) {
		t.Fatalf("printed sections\n%s", stdout)
	}
	if !strings.Contains(stdout, why+"\n\n"+files) {
		t.Fatalf("sections are not separated by exactly one blank line\n%s", stdout)
	}
	if strings.Contains(stdout, "\n\n\n") {
		t.Fatalf("output has a run of two blank lines\n%q", stdout)
	}
}

func TestAPISpecOmitsLabelOnlyBoundary(t *testing.T) {
	app := apiSpecRealSliceApp(t, apiSpecRealSliceRaw(t, "**Not in this slice:**"))
	code, stdout, stderr := run(t, app, "api", "spec", "S10")
	if code != 0 || stderr != "" {
		t.Fatalf("exit %d, stderr %q", code, stderr)
	}
	if strings.Contains(stdout, "Not in this slice") {
		t.Fatalf("output holds the label-only boundary\n%s", stdout)
	}
	want := "## Why\n\nwhy body stays.\n\n## Files\n\nfiles body stays.\n"
	if stdout != want {
		t.Fatalf("output does not end after the last printed section\n got %q\nwant %q", stdout, want)
	}
}

func TestAPISpecKeepsBoundaryWithText(t *testing.T) {
	app := apiSpecRealSliceApp(t, apiSpecRealSliceRaw(t, "**Not in this slice:** no daemon work."))
	code, stdout, stderr := run(t, app, "api", "spec", "S10")
	if code != 0 || stderr != "" {
		t.Fatalf("exit %d, stderr %q", code, stderr)
	}
	want := "## Why\n\nwhy body stays.\n\n## Files\n\nfiles body stays.\n\n**Not in this slice:** no daemon work.\n"
	if stdout != want {
		t.Fatalf("boundary is not its own paragraph\n got %q\nwant %q", stdout, want)
	}
}

func TestAPISpecJSONKeepsEmptySectionAndBoundary(t *testing.T) {
	app := apiSpecRealSliceApp(t, apiSpecRealSliceRaw(t, "**Not in this slice:**"))
	code, stdout, stderr := run(t, app, "api", "spec", "S10", "--json")
	if code != 0 || stderr != "" {
		t.Fatalf("exit %d, stderr %q\n%s", code, stderr, stdout)
	}
	var doc struct {
		Boundary string `json:"boundary"`
		Sections []struct {
			Heading string `json:"heading"`
			Body    string `json:"body"`
		} `json:"sections"`
	}
	mustJSON(t, stdout, &doc)
	if doc.Boundary != "**Not in this slice:**" {
		t.Fatalf("boundary %q", doc.Boundary)
	}
	gitBody, found := "", false
	for _, sec := range doc.Sections {
		if sec.Heading == "Git" {
			gitBody, found = sec.Body, true
		}
	}
	if !found || gitBody != "" {
		t.Fatalf("Git section found %v body %q in %+v", found, gitBody, doc.Sections)
	}
}

func TestAPISpecSeparatorIgnoresALeadingEmptySection(t *testing.T) {
	doc := map[string]any{
		"id": "S10", "title": "Spec view", "has_slice": true,
		"slice": map[string]any{
			"id": "S10", "title": "Spec view",
			"boundary": "**Not in this slice:**",
			"sections": []map[string]string{
				{"heading": "Check", "body": ""},
				{"heading": "Why", "body": "why body stays."},
				{"heading": "Files", "body": "files body stays."},
			},
		},
	}
	raw, err := json.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	app := apiSpecRealSliceApp(t, string(raw))
	code, stdout, stderr := run(t, app, "api", "spec", "S10")
	if code != 0 || stderr != "" {
		t.Fatalf("exit %d, stderr %q", code, stderr)
	}
	want := "## Why\n\nwhy body stays.\n\n## Files\n\nfiles body stays.\n"
	if stdout != want {
		t.Fatalf("skipped section counted in the separator\n got %q\nwant %q", stdout, want)
	}
}

func TestAPISpecSkipsWhitespaceOnlySection(t *testing.T) {
	doc := map[string]any{
		"id": "S10", "title": "Spec view", "has_slice": true,
		"slice": map[string]any{
			"id": "S10", "title": "Spec view",
			"boundary": "**Not in this slice:**",
			"sections": []map[string]string{
				{"heading": "Why", "body": "why body stays."},
				{"heading": "Files", "body": "files body stays."},
				{"heading": "Git", "body": " \t"},
			},
		},
	}
	raw, err := json.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	app := apiSpecRealSliceApp(t, string(raw))
	code, stdout, stderr := run(t, app, "api", "spec", "S10")
	if code != 0 || stderr != "" {
		t.Fatalf("exit %d, stderr %q", code, stderr)
	}
	if strings.Contains(stdout, "## Git") {
		t.Fatalf("whitespace-only Git section was printed\n%s", stdout)
	}
}

func TestAPISpecOmitsPaddedLabelOnlyBoundary(t *testing.T) {
	app := apiSpecRealSliceApp(t, apiSpecRealSliceRaw(t, "  **Not in this slice:**  "))
	code, stdout, stderr := run(t, app, "api", "spec", "S10")
	if code != 0 || stderr != "" {
		t.Fatalf("exit %d, stderr %q", code, stderr)
	}
	if strings.Contains(stdout, "Not in this slice") {
		t.Fatalf("output holds the padded label-only boundary\n%s", stdout)
	}
}

func TestAPISpecJSONOmitsDecisionText(t *testing.T) {
	root := t.TempDir()
	apiSpecDecisionLog(t, root)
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

// TestAPISpecListsDependencyDecision is a wiring check (S1184, adj 1298): the
// text and JSON views list an uncited decided record that refs a dependency,
// without its decision text.
func TestAPISpecListsDependencyDecision(t *testing.T) {
	const line = "S10: adj 20 (key storage.one, decided 2026-12-05) refs S1: Uncited one"
	root := t.TempDir()
	apiSpecDecisionLog(t, root)
	raw := `{"id":"S10","title":"Spec view","depends_on":["S1"],"has_slice":true,"slice":{"id":"S10","title":"Spec view","boundary":"Stay inside.","sections":[{"heading":"Why","body":"Nothing cited."}]}}`
	routes := []clitest.Route{
		{Tool: "slicer", Args: []string{"show", "S10", "--json", "--lean", "--root", root}, Stdout: raw},
		{Tool: "slicer", Args: []string{"log", "--item", "S10", "--action", "edit", "--action", "promote", "--limit", "200", "--json", "--lean", "--root", root}, Stdout: `[{"when":"2026-12-05T09:30:00Z","item":"S10","action":"edit","note":"Implement"}]`},
		{Tool: "adj", Args: []string{"list", "--json", "--status", "decided", "--root", root}, Stdout: `{"records":[{"id":20,"key":"storage.one","title":"Uncited one","status":"decided","refs":["S1"],"decided_at":"2026-12-05","decision":"Pick A"}]}`},
	}
	fake := clitest.Install(t, routes...)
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
		t.Fatalf("exit %d, stderr %q\n%s", code, stderr, stdout)
	}
	if n := strings.Count(stdout, "- "+line); n != 1 || strings.Contains(stdout, "Pick A") {
		t.Fatalf("text line count %d, or decision text printed:\n%s", n, stdout)
	}
	code, stdout, stderr = run(t, app, "api", "spec", "S10", "--json")
	if code != 0 || stderr != "" {
		t.Fatalf("--json exit %d, stderr %q\n%s", code, stderr, stdout)
	}
	var doc struct {
		DependencyDecisions []string `json:"dependency_decisions"`
	}
	mustJSON(t, stdout, &doc)
	if len(doc.DependencyDecisions) != 1 || doc.DependencyDecisions[0] != line {
		t.Fatalf("dependency_decisions = %q, want [%q]\n%s", doc.DependencyDecisions, line, stdout)
	}
	if strings.Contains(stdout, "Pick A") {
		t.Fatalf("JSON holds the decision text:\n%s", stdout)
	}
}

func TestAPISpecKeepsSectionsWhenAKeyCannotBeRead(t *testing.T) {
	root := t.TempDir()
	apiSpecDecisionLog(t, root)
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
	if strings.Contains(stdout, "advisory") {
		t.Fatalf("output holds an advisory line:\n%s", stdout)
	}
	if !strings.Contains(stdout, "## Cited decisions\n\nEach line is an adj key or record this slice cites and its status when this command ran.\n\nCheck incomplete: adj key storage.broken-key could not be read.\n") {
		t.Fatalf("the intro and the check-incomplete line are not one blank line apart:\n%q", stdout)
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
	apiSpecDecisionLog(t, root)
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

// TestAPISpecWithoutDecisionLogSkipsAdj covers S1629: a root with no
// .adjudicate.json gets no adj call, no Check incomplete line and one
// no-decision-log line under Cited decisions.
func TestAPISpecWithoutDecisionLogSkipsAdj(t *testing.T) {
	root := t.TempDir()
	doc := map[string]any{
		"id": "S10", "title": "Spec view", "has_slice": true,
		"slice": map[string]any{
			"id": "S10", "title": "Spec view",
			"sections": []map[string]string{
				{"heading": "Why", "body": "See `storage.engine` and adj 7."},
				{"heading": "Files", "body": "The files live here."},
			},
		},
	}
	raw, err := json.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	fake := clitest.Install(t,
		clitest.Route{Tool: "slicer", Args: []string{"show", "S10", "--json", "--lean", "--root", root}, Stdout: string(raw)},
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
		t.Fatalf("exit %d, stderr %q\n%s", code, stderr, stdout)
	}
	want := "## Cited decisions\n\nThis project has no decision log (.adjudicate.json), so cited keys were not looked up.\n"
	if !strings.HasSuffix(stdout, want) {
		t.Fatalf("output does not end with the no-decision-log section:\n%q", stdout)
	}
	for _, heading := range []string{"## Why\n\nSee `storage.engine` and adj 7.", "## Files\n\nThe files live here."} {
		if !strings.Contains(stdout, heading) {
			t.Fatalf("output lacks %q\n%s", heading, stdout)
		}
	}
	if strings.Contains(stdout, "Check incomplete") {
		t.Fatalf("output holds a Check incomplete line:\n%s", stdout)
	}
	if calls := fake.CallsTo("adj"); len(calls) != 0 {
		t.Fatalf("adj calls %v", calls)
	}
	code, stdout, stderr = run(t, app, "api", "spec", "S10", "--json")
	if code != 0 || stderr != "" {
		t.Fatalf("json exit %d, stderr %q\n%s", code, stderr, stdout)
	}
	var view struct {
		NoDecisionLog bool       `json:"no_decision_log"`
		Keys          []struct{} `json:"keys"`
	}
	mustJSON(t, stdout, &view)
	if !view.NoDecisionLog || view.Keys == nil || len(view.Keys) != 0 || !strings.Contains(stdout, `"keys": []`) && !strings.Contains(stdout, `"keys":[]`) {
		t.Fatalf("json view %+v\n%s", view, stdout)
	}
	if calls := fake.CallsTo("adj"); len(calls) != 0 {
		t.Fatalf("adj calls after json %v", calls)
	}
}

// TestAPISpecWithoutDecisionLogSkipsCodeNames covers S1668: with no decision
// log, a slice that names only a Go code name prints no Cited decisions
// section, and a slice that cites a real dotted key still prints the
// no-decision-log line. No adj call runs.
func TestAPISpecWithoutDecisionLogSkipsCodeNames(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "w.go"), []byte("package w\n\nfunc touch() {}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	spec := func(id, why string) string {
		raw, err := json.Marshal(map[string]any{
			"id": id, "title": "Spec view", "has_slice": true,
			"slice": map[string]any{
				"id": id, "title": "Spec view",
				"sections": []map[string]string{{"heading": "Why", "body": why}},
			},
		})
		if err != nil {
			t.Fatal(err)
		}
		return string(raw)
	}
	fake := clitest.Install(t,
		clitest.Route{Tool: "slicer", Args: []string{"show", "S10", "--json", "--lean", "--root", root}, Stdout: spec("S10", "See `watch.touch`.")},
		clitest.Route{Tool: "slicer", Args: []string{"show", "S11", "--json", "--lean", "--root", root}, Stdout: spec("S11", "See `storage.engine`.")},
		clitest.Route{Tool: "slicer", Args: []string{"show", "S12", "--json", "--lean", "--root", root}, Stdout: spec("S12", "See `daemon.info`.")},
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
		t.Fatalf("exit %d, stderr %q\n%s", code, stderr, stdout)
	}
	if strings.Contains(stdout, "## Cited decisions") || strings.Contains(stdout, "not looked up") {
		t.Fatalf("code name counted as a cite:\n%s", stdout)
	}
	code, stdout, stderr = run(t, app, "api", "spec", "S12")
	if code != 0 || stderr != "" || strings.Contains(stdout, "## Cited decisions") {
		t.Fatalf("wire method counted as a cite: exit %d, stderr %q\n%s", code, stderr, stdout)
	}
	code, stdout, stderr = run(t, app, "api", "spec", "S11")
	if code != 0 || stderr != "" {
		t.Fatalf("exit %d, stderr %q\n%s", code, stderr, stdout)
	}
	if !strings.HasSuffix(stdout, "## Cited decisions\n\nThis project has no decision log (.adjudicate.json), so cited keys were not looked up.\n") {
		t.Fatalf("real key lacks the no-decision-log line:\n%q", stdout)
	}
	if calls := fake.CallsTo("adj"); len(calls) != 0 {
		t.Fatalf("adj calls %v", calls)
	}
}

// TestAPISpecWithoutDecisionLogCitingNothingPrintsNoSection covers S1629
// Implement step 2: a slice that cites no key and no number prints no Cited
// decisions section, as before.
func TestAPISpecWithoutDecisionLogCitingNothingPrintsNoSection(t *testing.T) {
	root := t.TempDir()
	doc := map[string]any{
		"id": "S10", "title": "Spec view", "has_slice": true,
		"slice": map[string]any{
			"id": "S10", "title": "Spec view",
			"sections": []map[string]string{{"heading": "Why", "body": "Nothing is cited here."}},
		},
	}
	raw, err := json.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	fake := clitest.Install(t,
		clitest.Route{Tool: "slicer", Args: []string{"show", "S10", "--json", "--lean", "--root", root}, Stdout: string(raw)},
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
	if code != 0 || stderr != "" || strings.Contains(stdout, "Cited decisions") || !strings.Contains(stdout, "Nothing is cited here.") {
		t.Fatalf("exit %d, stderr %q\n%s", code, stderr, stdout)
	}
}

const apiChangedSample = "package sample\n" +
	"\n" +
	"func Keep() {}\n" +
	"\n" +
	"func Draw() {}\n" +
	"\n" +
	"func TestDraw(t *testing.T) {}\n"

func apiGit(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
	cmd.Env = append(os.Environ(),
		"GIT_AUTHOR_NAME=Ork Test",
		"GIT_AUTHOR_EMAIL=ork@example.com",
		"GIT_COMMITTER_NAME=Ork Test",
		"GIT_COMMITTER_EMAIL=ork@example.com",
		"GIT_CONFIG_COUNT=1",
		"GIT_CONFIG_KEY_0=commit.gpgsign",
		"GIT_CONFIG_VALUE_0=false",
	)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git -C %s %v: %v\n%s", dir, args, err, out)
	}
}

func apiChangedApp(t *testing.T, dir string) *App {
	t.Helper()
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

// apiChangedWorktree is a main checkout on branch main with one commit of
// sample.go, and a linked worktree on branch feature at that commit.
func apiChangedWorktree(t *testing.T) (app *App, wt string) {
	t.Helper()
	mainDir := t.TempDir()
	apiGit(t, mainDir, "init", "-b", "main")
	if err := os.WriteFile(filepath.Join(mainDir, "sample.go"), []byte(apiChangedSample), 0o644); err != nil {
		t.Fatal(err)
	}
	apiGit(t, mainDir, "add", "sample.go")
	apiGit(t, mainDir, "commit", "-m", "sample")
	wt = filepath.Join(t.TempDir(), "wt")
	apiGit(t, mainDir, "worktree", "add", "-b", "feature", wt)
	return apiChangedApp(t, wt), wt
}

func apiChangedMergeBase(t *testing.T, wt string) string {
	t.Helper()
	out, err := exec.Command("git", "-C", wt, "merge-base", "main", "HEAD").Output()
	if err != nil {
		t.Fatalf("merge-base: %v\n%s", err, out)
	}
	return strings.TrimSpace(string(out))
}

func TestAPIChangedOverlappingFuncs(t *testing.T) {
	app, wt := apiChangedWorktree(t)
	edited := "package sample\n" +
		"\n" +
		"func Keep() {}\n" +
		"\n" +
		"func Draw() { x := 1 }\n" +
		"\n" +
		"func TestDraw(t *testing.T) { _ = t }\n"
	if err := os.WriteFile(filepath.Join(wt, "sample.go"), []byte(edited), 0o644); err != nil {
		t.Fatal(err)
	}
	code, stdout, stderr := run(t, app, "api", "changed")
	if code != 0 || stderr != "" {
		t.Fatalf("exit %d, stderr %q\n%s", code, stderr, stdout)
	}
	sha := apiChangedMergeBase(t, wt)
	if !strings.HasPrefix(stdout, "base main\nmerge-base "+sha+"\n") {
		t.Fatalf("stdout does not start with base main and the merge-base:\n%s", stdout)
	}
	if !strings.Contains(stdout, "5-5  func  Draw") || !strings.Contains(stdout, "7-7  func  TestDraw") {
		t.Fatalf("stdout lacks the changed funcs:\n%s", stdout)
	}
	if strings.Contains(stdout, "Keep") {
		t.Fatalf("stdout names Keep:\n%s", stdout)
	}
}

func TestAPIChangedDeletedFunc(t *testing.T) {
	app, wt := apiChangedWorktree(t)
	// Drop only line 7. TestDraw contains the letters Draw, so the absent item is the Draw line.
	body := "package sample\n" +
		"\n" +
		"func Keep() {}\n" +
		"\n" +
		"func Draw() {}\n" +
		"\n"
	if err := os.WriteFile(filepath.Join(wt, "sample.go"), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	code, stdout, stderr := run(t, app, "api", "changed")
	if code != 0 || stderr != "" {
		t.Fatalf("exit %d, stderr %q\n%s", code, stderr, stdout)
	}
	if !strings.Contains(stdout, "7-7  func  TestDraw  deleted") {
		t.Fatalf("stdout lacks the deleted func:\n%s", stdout)
	}
	for _, line := range strings.Split(stdout, "\n") {
		if strings.Contains(line, "Keep") || strings.Contains(line, "  Draw") {
			t.Fatalf("stdout names Draw or Keep: %q\n%s", line, stdout)
		}
	}
}

func TestAPIChangedInteriorLine(t *testing.T) {
	mainDir := t.TempDir()
	apiGit(t, mainDir, "init", "-b", "main")
	base := "package sample\n" +
		"\n" +
		"func Keep() {}\n" +
		"\n" +
		"func Draw() {\n" +
		"\tx := 1\n" +
		"}\n" +
		"\n" +
		"func TestDraw(t *testing.T) {}\n"
	if err := os.WriteFile(filepath.Join(mainDir, "sample.go"), []byte(base), 0o644); err != nil {
		t.Fatal(err)
	}
	apiGit(t, mainDir, "add", "sample.go")
	apiGit(t, mainDir, "commit", "-m", "sample")
	wt := filepath.Join(t.TempDir(), "wt")
	apiGit(t, mainDir, "worktree", "add", "-b", "feature", wt)
	edited := "package sample\n" +
		"\n" +
		"func Keep() {}\n" +
		"\n" +
		"func Draw() {\n" +
		"}\n" +
		"\n" +
		"func TestDraw(t *testing.T) {}\n"
	if err := os.WriteFile(filepath.Join(wt, "sample.go"), []byte(edited), 0o644); err != nil {
		t.Fatal(err)
	}
	code, stdout, stderr := run(t, apiChangedApp(t, wt), "api", "changed")
	if code != 0 || stderr != "" {
		t.Fatalf("exit %d, stderr %q\n%s", code, stderr, stdout)
	}
	if !strings.Contains(stdout, "5-6  func  Draw\n") {
		t.Fatalf("stdout lacks the new Draw range:\n%s", stdout)
	}
	if strings.Contains(stdout, "deleted") {
		t.Fatalf("stdout marks a survivor deleted:\n%s", stdout)
	}
	if strings.Contains(stdout, "Keep") || strings.Contains(stdout, "TestDraw") {
		t.Fatalf("stdout names an unchanged func:\n%s", stdout)
	}
}

func TestAPIChangedUntrackedFile(t *testing.T) {
	app, wt := apiChangedWorktree(t)
	body := "package extra\n" +
		"\n" +
		"func New() {}\n"
	if err := os.WriteFile(filepath.Join(wt, "extra.go"), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	code, stdout, stderr := run(t, app, "api", "changed")
	if code != 0 || stderr != "" {
		t.Fatalf("exit %d, stderr %q\n%s", code, stderr, stdout)
	}
	if !strings.Contains(stdout, "extra.go") || !strings.Contains(stdout, "3-3  func  New") {
		t.Fatalf("stdout lacks extra.go or New:\n%s", stdout)
	}
}

func TestAPIChangedNoChanges(t *testing.T) {
	app, wt := apiChangedWorktree(t)
	sha := apiChangedMergeBase(t, wt)
	code, stdout, stderr := run(t, app, "api", "changed")
	if stderr != "" {
		t.Fatalf("stderr %q", stderr)
	}
	if code != 0 {
		t.Fatalf("exit %d\n%s", code, stdout)
	}
	want := "base main\nmerge-base " + sha + "\nno changes\n"
	if stdout != want {
		t.Fatalf("stdout %q, want %q", stdout, want)
	}
}

func TestAPIChangedDetachedMain(t *testing.T) {
	app, wt := apiChangedWorktree(t)
	mainDir := ""
	out, err := exec.Command("git", "-C", wt, "rev-parse", "--git-common-dir").Output()
	if err != nil {
		t.Fatal(err)
	}
	common := strings.TrimSpace(string(out))
	if !filepath.IsAbs(common) {
		common = filepath.Join(wt, common)
	}
	mainDir = filepath.Dir(common)
	apiGit(t, mainDir, "checkout", "--detach")
	edited := strings.Replace(apiChangedSample, "func Draw() {}", "func Draw() { x := 1 }", 1)
	if err := os.WriteFile(filepath.Join(wt, "sample.go"), []byte(edited), 0o644); err != nil {
		t.Fatal(err)
	}
	code, stdout, stderr := run(t, app, "api", "changed")
	if stderr != "" {
		t.Fatalf("stderr %q", stderr)
	}
	if code != 1 {
		t.Fatalf("exit %d\n%s", code, stdout)
	}
	if stdout != "the main checkout is not on a branch\n" {
		t.Fatalf("stdout %q", stdout)
	}
}

func TestAPIChangedUsageExtra(t *testing.T) {
	app := apiFixture(t)
	code, stdout, stderr := run(t, app, "api", "changed", "extra")
	if code != ExitUsage {
		t.Fatalf("exit %d, want 2", code)
	}
	if stdout != "" {
		t.Fatalf("stdout %q", stdout)
	}
	if !strings.Contains(stderr, "ork: api changed takes no arguments") {
		t.Fatalf("stderr %q", stderr)
	}
	if !strings.Contains(stderr, "ork api changed") {
		t.Fatalf("stderr lacks the usage line\n%s", stderr)
	}
	for _, line := range strings.Split(usageText, "\n") {
		if strings.HasPrefix(line, "  ork api changed ") {
			if got := strings.Index(line, "prints"); got != 30 {
				t.Fatalf("description starts at index %d, want 30: %q", got, line)
			}
		}
	}
	code, stdout, stderr = run(t, app, "api", "changed", "extra", "--json")
	if code != ExitUsage {
		t.Fatalf("json exit %d, want 2", code)
	}
	var e struct {
		Error struct {
			Code    string `json:"code"`
			Message string `json:"message"`
		} `json:"error"`
	}
	mustJSON(t, stdout, &e)
	if e.Error.Code != codeUsage || e.Error.Message != "api changed takes no arguments" {
		t.Fatalf("error %+v", e.Error)
	}
	if strings.Contains(stderr, "ork api outline") || strings.Contains(stdout, "ork api outline") {
		t.Fatalf("--json printed the group usage\nstdout %s\nstderr %s", stdout, stderr)
	}
}

func TestAPIChangedJSON(t *testing.T) {
	app, wt := apiChangedWorktree(t)
	edited := "package sample\n" +
		"\n" +
		"func Keep() {}\n" +
		"\n" +
		"func Draw() { x := 1 }\n" +
		"\n" +
		"func TestDraw(t *testing.T) { _ = t }\n"
	if err := os.WriteFile(filepath.Join(wt, "sample.go"), []byte(edited), 0o644); err != nil {
		t.Fatal(err)
	}
	code, stdout, stderr := run(t, app, "api", "changed", "--json")
	if code != 0 || stderr != "" {
		t.Fatalf("exit %d, stderr %q\n%s", code, stderr, stdout)
	}
	var doc struct {
		Base      string `json:"base"`
		MergeBase string `json:"merge_base"`
		Files     []struct {
			Path  string `json:"path"`
			Items []struct {
				Kind    string `json:"kind"`
				Name    string `json:"name"`
				Start   int    `json:"start"`
				End     int    `json:"end"`
				Deleted bool   `json:"deleted"`
			} `json:"items"`
		} `json:"files"`
		Cut int `json:"cut"`
	}
	mustJSON(t, stdout, &doc)
	sha := apiChangedMergeBase(t, wt)
	if doc.Base != "main" || doc.MergeBase != sha || doc.Cut != 0 {
		t.Fatalf("doc base %q merge %q cut %d", doc.Base, doc.MergeBase, doc.Cut)
	}
	if len(doc.Files) != 1 || doc.Files[0].Path != "sample.go" {
		t.Fatalf("files %+v", doc.Files)
	}
	items := doc.Files[0].Items
	if len(items) != 2 {
		t.Fatalf("items %+v", items)
	}
	if items[0].Kind != "func" || items[0].Name != "Draw" || items[0].Start != 5 || items[0].End != 5 || items[0].Deleted {
		t.Fatalf("Draw %+v", items[0])
	}
	if items[1].Kind != "func" || items[1].Name != "TestDraw" || items[1].Start != 7 || items[1].End != 7 || items[1].Deleted {
		t.Fatalf("TestDraw %+v", items[1])
	}
	if strings.Contains(stdout, "Keep") {
		t.Fatalf("json names Keep:\n%s", stdout)
	}
}

func TestAPIChangedOmitsRenderOutline(t *testing.T) {
	mainDir := t.TempDir()
	apiGit(t, mainDir, "init", "-b", "main")
	render := filepath.Join(mainDir, ".slicer", "render")
	if err := os.MkdirAll(render, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(render, "ROADMAP.md"), []byte("# Roadmap\n\n## v1.4\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	apiGit(t, mainDir, "add", ".slicer/render/ROADMAP.md")
	apiGit(t, mainDir, "commit", "-m", "render")
	wt := filepath.Join(t.TempDir(), "wt")
	apiGit(t, mainDir, "worktree", "add", "-b", "feature", wt)
	if err := os.WriteFile(filepath.Join(wt, ".slicer", "render", "ROADMAP.md"), []byte("# Roadmap\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(wt, ".slicer", "render", "slices"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(wt, ".slicer", "render", "slices", "S1.md"), []byte("# S1\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(wt, "sub", ".slicer", "render"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(wt, "sub", ".slicer", "render", "ROADMAP.md"), []byte("# Nested\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(wt, "docs", "render"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(wt, "docs", "render", "notes.md"), []byte("# Notes\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	app := apiChangedApp(t, wt)
	code, stdout, stderr := run(t, app, "api", "changed")
	if code != 0 || stderr != "" {
		t.Fatalf("exit %d, stderr %q\n%s", code, stderr, stdout)
	}
	for _, want := range []string{".slicer/render/ROADMAP.md\n", ".slicer/render/slices/S1.md\n", "sub/.slicer/render/ROADMAP.md\n", "docs/render/notes.md\n", "1-1  h1  Notes\n"} {
		if !strings.Contains(stdout, want) {
			t.Fatalf("stdout lacks %q:\n%s", want, stdout)
		}
	}
	for _, bad := range []string{"Roadmap", "v1.4", "  h1  S1", "  h1  Nested", "deleted"} {
		if strings.Contains(stdout, bad) {
			t.Fatalf("stdout contains %q:\n%s", bad, stdout)
		}
	}
	code, stdout, stderr = run(t, app, "api", "changed", "--json")
	if code != 0 || stderr != "" {
		t.Fatalf("json exit %d, stderr %q\n%s", code, stderr, stdout)
	}
	var doc struct {
		Files []struct {
			Path  string `json:"path"`
			Items []struct {
				Kind string `json:"kind"`
				Name string `json:"name"`
			} `json:"items"`
		} `json:"files"`
	}
	mustJSON(t, stdout, &doc)
	byPath := map[string]int{}
	for _, f := range doc.Files {
		if f.Items == nil {
			t.Fatalf("file %s has nil items: %+v", f.Path, doc.Files)
		}
		byPath[f.Path] = len(f.Items)
	}
	for _, p := range []string{".slicer/render/ROADMAP.md", ".slicer/render/slices/S1.md", "sub/.slicer/render/ROADMAP.md"} {
		n, ok := byPath[p]
		if !ok || n != 0 {
			t.Fatalf("render file %s items=%d present=%v: %+v", p, n, ok, doc.Files)
		}
	}
	if n := byPath["docs/render/notes.md"]; n != 1 {
		t.Fatalf("docs/render/notes.md items=%d, want 1: %+v", n, doc.Files)
	}
	_ = apiChangedMergeBase(t, wt)
}

func TestAPIChangedLineCap(t *testing.T) {
	app, wt := apiChangedWorktree(t)
	var b strings.Builder
	b.WriteString("package big\n")
	for i := 0; i < 200; i++ {
		fmt.Fprintf(&b, "func F%d() {}\n", i)
	}
	if err := os.WriteFile(filepath.Join(wt, "big.go"), []byte(b.String()), 0o644); err != nil {
		t.Fatal(err)
	}
	code, stdout, stderr := run(t, app, "api", "changed")
	if code != 0 || stderr != "" {
		t.Fatalf("exit %d, stderr %q\n%s", code, stderr, stdout)
	}
	lines := strings.Split(strings.TrimSuffix(stdout, "\n"), "\n")
	if len(lines) != 150 {
		t.Fatalf("got %d lines, want 150", len(lines))
	}
	var omitted int
	if _, err := fmt.Sscanf(lines[149], "cut: %d lines omitted", &omitted); err != nil || omitted <= 0 {
		t.Fatalf("last line %q", lines[149])
	}
	code, stdout, stderr = run(t, app, "api", "changed", "--json")
	if code != 0 || stderr != "" {
		t.Fatalf("json exit %d, stderr %q\n%s", code, stderr, stdout)
	}
	var doc struct {
		Cut   int `json:"cut"`
		Files []struct {
			Items []struct {
				Name string `json:"name"`
			} `json:"items"`
		} `json:"files"`
	}
	mustJSON(t, stdout, &doc)
	n := 0
	for _, f := range doc.Files {
		n += len(f.Items)
	}
	if doc.Cut != omitted {
		t.Fatalf("json cut %d, text omitted %d", doc.Cut, omitted)
	}
	if n >= 200 {
		t.Fatalf("json lists %d items", n)
	}
}

func TestAPIChangedOutsideSymlink(t *testing.T) {
	app, wt := apiChangedWorktree(t)
	outside := filepath.Join(t.TempDir(), "outside.go")
	if err := os.WriteFile(outside, []byte("package outside\n\nfunc Secret() {}\n// OUTSIDE-SECRET\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(wt, "leak.go")); err != nil {
		t.Fatal(err)
	}
	code, stdout, stderr := run(t, app, "api", "changed")
	if code != 0 || stderr != "" {
		t.Fatalf("exit %d, stderr %q\n%s", code, stderr, stdout)
	}
	if !strings.Contains(stdout, "leak.go") || !strings.Contains(stdout, "outside the working directory") {
		t.Fatalf("stdout lacks the outside path:\n%s", stdout)
	}
	if strings.Contains(stdout, "OUTSIDE-SECRET") {
		t.Fatalf("stdout contains the outside file:\n%s", stdout)
	}
}

func TestAPIChangedGitFailure(t *testing.T) {
	dir := t.TempDir()
	code, stdout, stderr := run(t, apiChangedApp(t, dir), "api", "changed")
	if stderr != "" {
		t.Fatalf("stderr %q", stderr)
	}
	if code != 1 {
		t.Fatalf("exit %d\n%s", code, stdout)
	}
	if !strings.HasPrefix(stdout, "git worktree list: ") {
		t.Fatalf("stdout %q", stdout)
	}
}

func TestAPIChangedGitShowFailure(t *testing.T) {
	app, wt := apiChangedWorktree(t)
	if err := os.WriteFile(filepath.Join(wt, "sample.go"), []byte(apiChangedSample+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	script := filepath.Join(t.TempDir(), "git")
	body := "#!/bin/sh\nif [ \"$1\" = show ]; then echo boom >&2; exit 1; fi\nexec git \"$@\"\n"
	if err := os.WriteFile(script, []byte(body), 0o755); err != nil {
		t.Fatal(err)
	}
	app.Tools.Git = script
	code, stdout, stderr := run(t, app, "api", "changed")
	if stderr != "" {
		t.Fatalf("stderr %q", stderr)
	}
	if code != 1 {
		t.Fatalf("exit %d\n%s", code, stdout)
	}
	if !strings.HasPrefix(stdout, "git show: ") {
		t.Fatalf("stdout %q", stdout)
	}
}

func TestAPIChangedNonGoFile(t *testing.T) {
	app, wt := apiChangedWorktree(t)
	if err := os.WriteFile(filepath.Join(wt, "notes.txt"), []byte("NOT-GO-MARKER\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	code, stdout, stderr := run(t, app, "api", "changed")
	if code != 0 || stderr != "" {
		t.Fatalf("exit %d, stderr %q\n%s", code, stderr, stdout)
	}
	if !strings.Contains(stdout, "notes.txt") {
		t.Fatalf("stdout lacks notes.txt:\n%s", stdout)
	}
	if strings.Contains(stdout, "NOT-GO-MARKER") {
		t.Fatalf("stdout contains the file body:\n%s", stdout)
	}
}

func TestAPIChangedNoOverlap(t *testing.T) {
	app, wt := apiChangedWorktree(t)
	edited := strings.Replace(apiChangedSample, "package sample\n", "package samplex\n", 1)
	if err := os.WriteFile(filepath.Join(wt, "sample.go"), []byte(edited), 0o644); err != nil {
		t.Fatal(err)
	}
	code, stdout, stderr := run(t, app, "api", "changed")
	if code != 0 || stderr != "" {
		t.Fatalf("exit %d, stderr %q\n%s", code, stderr, stdout)
	}
	if !strings.Contains(stdout, "sample.go") {
		t.Fatalf("stdout lacks sample.go:\n%s", stdout)
	}
	for _, name := range []string{"Keep", "Draw", "TestDraw"} {
		if strings.Contains(stdout, name) {
			t.Fatalf("stdout names %s:\n%s", name, stdout)
		}
	}
}

func TestAPIChangedParseError(t *testing.T) {
	app, wt := apiChangedWorktree(t)
	if err := os.WriteFile(filepath.Join(wt, "broken.go"), []byte("package bad\nfunc () {}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(wt, "ok.go"), []byte("package ok\n\nfunc Ok() {}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	code, stdout, stderr := run(t, app, "api", "changed")
	if stderr != "" {
		t.Fatalf("stderr %q", stderr)
	}
	if code != 1 {
		t.Fatalf("exit %d\n%s", code, stdout)
	}
	if !strings.Contains(stdout, "broken.go") || !strings.Contains(stdout, "ok.go") || !strings.Contains(stdout, "3-3  func  Ok") {
		t.Fatalf("stdout lost a file or Ok:\n%s", stdout)
	}
	if !strings.Contains(stdout, "expected") {
		t.Fatalf("stdout lacks the parse error:\n%s", stdout)
	}
}

// TestAPISubcommandsVarMatchesDispatch keeps apiSubcommands, which ork's briefs
// read to spot a new subcommand (S852), the list the dispatch accepts.
func TestAPISubcommandsVarMatchesDispatch(t *testing.T) {
	if len(apiSubcommands) == 0 {
		t.Fatal("apiSubcommands is empty")
	}
	app := apiFixture(t)
	for _, name := range apiSubcommands {
		_, stdout, stderr := run(t, app, "api", name, "--help")
		if strings.Contains(stdout+stderr, "unknown api subcommand") {
			t.Errorf("ork api %s --help: the dispatch rejects a listed name\nstdout %s\nstderr %s", name, stdout, stderr)
		}
	}
	code, _, stderr := run(t, app, "api", "nosuch")
	if code != ExitUsage || !strings.Contains(stderr, `unknown api subcommand "nosuch"`) {
		t.Errorf("ork api nosuch: exit %d, stderr %q", code, stderr)
	}
}

// TestAPIOutlineHelpNamesJavaScript checks that the usage line names every
// language outline reads (S1538).
func TestAPIOutlineHelpNamesJavaScript(t *testing.T) {
	_, stdout, stderr := run(t, apiFixture(t), "api", "outline", "--help")
	got := strings.Join(strings.Fields(stdout+stderr), " ")
	if want := "print a Go, C#, JavaScript, Python or Markdown outline;"; !strings.Contains(got, want) {
		t.Errorf("ork api outline --help lacks %q:\n%s%s", want, stdout, stderr)
	}
}

// apiCodemapRepo is a git repo with one commit of internal/codemap/codemap.go.
// It returns the directory and the commit's full hash.
func apiCodemapRepo(t *testing.T) (dir, rev string) {
	t.Helper()
	dir = t.TempDir()
	apiGit(t, dir, "init", "-b", "main")
	if err := os.MkdirAll(filepath.Join(dir, "internal", "codemap"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "internal", "codemap", "codemap.go"), []byte("package codemap\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	apiGit(t, dir, "add", "internal/codemap/codemap.go")
	apiGit(t, dir, "commit", "-m", "codemap")
	out, err := exec.Command("git", "-C", dir, "rev-parse", "HEAD").Output()
	if err != nil {
		t.Fatalf("rev-parse: %v\n%s", err, out)
	}
	return dir, strings.TrimSpace(string(out))
}

// setAPIBuildRevision replaces apiBuildRevision for one test.
func setAPIBuildRevision(t *testing.T, rev string) {
	t.Helper()
	old := apiBuildRevision
	t.Cleanup(func() { apiBuildRevision = old })
	apiBuildRevision = func() string { return rev }
}

func apiCodemapNote(rev string) string {
	return "Note: this ork was built at " + rev[:12] + ", and internal/codemap here differs from that commit, so this output may not show this checkout's codemap changes; read the code for them."
}

func TestAPINotesACodemapNewerThanTheBinary(t *testing.T) {
	dir, rev := apiCodemapRepo(t)
	setAPIBuildRevision(t, rev)
	path := filepath.Join(dir, "internal", "codemap", "codemap.go")
	if err := os.WriteFile(path, []byte("package codemap\nfunc X() {}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	app := apiChangedApp(t, dir)
	note := apiCodemapNote(rev)
	app.Getenv = func(name string) string {
		if name == "TMPDIR" {
			return t.TempDir()
		}
		return ""
	}

	code, stdout, stderr := run(t, app, "api", "outline", "internal/codemap/codemap.go")
	if code != 0 || stderr != "" {
		t.Fatalf("exit %d, stderr %q\n%s", code, stderr, stdout)
	}
	first, rest, _ := strings.Cut(stdout, "\n")
	if first != note {
		t.Fatalf("first stdout line is not the note:\n%s", stdout)
	}
	if !strings.Contains(rest, "func  X") {
		t.Fatalf("the outline after the note does not list X:\n%s", stdout)
	}

	code, stdout, stderr = run(t, app, "api", "outline", "internal/codemap/codemap.go", "--json")
	if code != 0 {
		t.Fatalf("--json: exit %d, stderr %q\n%s", code, stderr, stdout)
	}
	var doc any
	if err := json.Unmarshal([]byte(stdout), &doc); err != nil {
		t.Fatalf("--json stdout is not one JSON value: %v\n%s", err, stdout)
	}
	if !strings.Contains(stdout, `"X"`) {
		t.Fatalf("--json outline does not list X:\n%s", stdout)
	}
	if stderr != note+"\n" {
		t.Fatalf("--json stderr is not the note line: %q", stderr)
	}
}

func apiCodemapNoteApp(t *testing.T, dir string) (app *App, call func(tmp string, args ...string) (int, string, string)) {
	t.Helper()
	app = apiChangedApp(t, dir)
	call = func(tmp string, args ...string) (int, string, string) {
		app.Getenv = func(name string) string {
			if name == "TMPDIR" {
				return tmp
			}
			return ""
		}
		return run(t, app, args...)
	}
	return app, call
}

func writeAPIChangedCodemap(t *testing.T, dir string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, "internal", "codemap", "codemap.go"), []byte("package codemap\nfunc X() {}\nfunc Y() { X() }\n"), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestAPICodemapNoteOncePerTempDir(t *testing.T) {
	dir, rev := apiCodemapRepo(t)
	setAPIBuildRevision(t, rev)
	writeAPIChangedCodemap(t, dir)
	_, call := apiCodemapNoteApp(t, dir)
	note := apiCodemapNote(rev)
	dirA, dirB := t.TempDir(), t.TempDir()

	code, stdout, stderr := call(dirA, "api", "outline", "internal/codemap/codemap.go")
	if code != 0 || stderr != "" {
		t.Fatalf("outline: exit %d, stderr %q\n%s", code, stderr, stdout)
	}
	if first, _, _ := strings.Cut(stdout, "\n"); first != note {
		t.Fatalf("first outline line is not the note:\n%s", stdout)
	}

	code, stdout, stderr = call(dirA, "api", "sym", "X")
	if code != 0 || stderr != "" || strings.Contains(stdout, "Note:") || !strings.Contains(stdout, "X") {
		t.Fatalf("second call in A: exit %d, stderr %q\n%s", code, stderr, stdout)
	}

	code, stdout, stderr = call(dirA, "api", "refs", "X", "--json")
	if code != 0 || stderr != "" {
		t.Fatalf("refs --json in A: exit %d, stderr %q\n%s", code, stderr, stdout)
	}
	var doc any
	if err := json.Unmarshal([]byte(stdout), &doc); err != nil {
		t.Fatalf("refs --json stdout is not one JSON value: %v\n%s", err, stdout)
	}

	code, stdout, stderr = call(dirB, "api", "sym", "X", "--json")
	if code != 0 || stderr != note+"\n" {
		t.Fatalf("first call in B: exit %d, stderr %q\n%s", code, stderr, stdout)
	}
	code, stdout, stderr = call(dirB, "api", "sym", "X")
	if code != 0 || stderr != "" || strings.Contains(stdout, "Note:") {
		t.Fatalf("second call in B: exit %d, stderr %q\n%s", code, stderr, stdout)
	}

	dir2 := filepath.Join(t.TempDir(), "clone")
	if out, err := exec.Command("git", "clone", "-q", dir, dir2).CombinedOutput(); err != nil {
		t.Fatalf("git clone: %v\n%s", err, out)
	}
	writeAPIChangedCodemap(t, dir2)
	_, call2 := apiCodemapNoteApp(t, dir2)
	code, stdout, stderr = call2(dirA, "api", "sym", "X")
	if code != 0 || stderr != "" {
		t.Fatalf("second repo in A: exit %d, stderr %q\n%s", code, stderr, stdout)
	}
	if first, _, _ := strings.Cut(stdout, "\n"); first != note {
		t.Fatalf("second repo in A first line is not its note:\n%s", stdout)
	}

	// A second build revision for the same checkout in the same temp
	// directory prints its note on its first call.
	apiGit(t, dir, "add", "internal/codemap/codemap.go")
	apiGit(t, dir, "commit", "-m", "codemap change")
	out, err := exec.Command("git", "-C", dir, "rev-parse", "HEAD").Output()
	if err != nil {
		t.Fatalf("rev-parse: %v\n%s", err, out)
	}
	rev2 := strings.TrimSpace(string(out))
	if err := os.WriteFile(filepath.Join(dir, "internal", "codemap", "codemap.go"), []byte("package codemap\nfunc X() {}\nfunc Y() { X() }\nfunc Z() {}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	setAPIBuildRevision(t, rev2)
	code, stdout, stderr = call(dirA, "api", "sym", "X")
	if code != 0 || stderr != "" {
		t.Fatalf("second build in A: exit %d, stderr %q\n%s", code, stderr, stdout)
	}
	if first, _, _ := strings.Cut(stdout, "\n"); first != apiCodemapNote(rev2) {
		t.Fatalf("second build in A first line is not its note:\n%s", stdout)
	}
}

func TestAPICodemapNoteRepeatsWithoutAUsableTempDir(t *testing.T) {
	dir, rev := apiCodemapRepo(t)
	setAPIBuildRevision(t, rev)
	writeAPIChangedCodemap(t, dir)
	_, call := apiCodemapNoteApp(t, dir)
	note := apiCodemapNote(rev)
	for _, tmp := range []string{"", "rel-tmp", "/nonexistent/x"} {
		for i := 0; i < 2; i++ {
			code, stdout, stderr := call(tmp, "api", "sym", "X")
			if code != 0 || stderr != "" {
				t.Fatalf("TMPDIR %q call %d: exit %d, stderr %q\n%s", tmp, i, code, stderr, stdout)
			}
			if first, _, _ := strings.Cut(stdout, "\n"); first != note {
				t.Fatalf("TMPDIR %q call %d first line is not the note:\n%s", tmp, i, stdout)
			}
		}
	}
}

// TestAPIBuildRevisionReadsTheExecutable checks that apiBuildRevision is the
// vcs.revision setting of the running binary, and "" on an error or when the
// setting is missing (S1045).
func TestAPIBuildRevisionReadsTheExecutable(t *testing.T) {
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	old := readBuildInfo
	t.Cleanup(func() { readBuildInfo = old })
	for _, tc := range []struct {
		name string
		info *buildinfo.BuildInfo
		err  error
		want string
	}{
		{"revision", &debug.BuildInfo{Settings: []debug.BuildSetting{{Key: "vcs.modified", Value: "true"}, {Key: "vcs.revision", Value: "656a7c1deadbeef"}}}, nil, "656a7c1deadbeef"},
		{"no revision", &debug.BuildInfo{Settings: []debug.BuildSetting{{Key: "vcs.modified", Value: "true"}}}, nil, ""},
		{"error", nil, errors.New("not a Go binary"), ""},
	} {
		var asked []string
		readBuildInfo = func(name string) (*buildinfo.BuildInfo, error) {
			asked = append(asked, name)
			return tc.info, tc.err
		}
		if got := apiBuildRevision(); got != tc.want {
			t.Errorf("%s: apiBuildRevision() = %q, want %q", tc.name, got, tc.want)
		}
		if len(asked) != 1 || asked[0] != exe {
			t.Errorf("%s: readBuildInfo asked for %v, want [%s]", tc.name, asked, exe)
		}
	}
}

// TestAPINoCodemapNoteWhenItMatches guards against a note where none is due.
// The no-build-commit and no-internal/codemap cases run a fake git that says
// the directory differs, so only ork's own checks keep the note out.
// ork:passes-on-base
func TestAPINoCodemapNoteWhenItMatches(t *testing.T) {
	dir, rev := apiCodemapRepo(t)
	outline := [][]string{
		{"api", "outline", "internal/codemap/codemap.go"},
		{"api", "outline", "internal/codemap/codemap.go", "--json"},
	}
	noNote := func(t *testing.T, app *App, calls [][]string) {
		t.Helper()
		for _, args := range calls {
			code, stdout, stderr := run(t, app, args...)
			if code != 0 || stderr != "" || strings.Contains(stdout, "Note:") {
				t.Fatalf("%v: exit %d, stderr %q\n%s", args, code, stderr, stdout)
			}
		}
	}
	differs := func(t *testing.T) *clitest.Fake {
		return clitest.Install(t, clitest.Route{Tool: "git", Args: []string{"diff"}, Prefix: true, Exit: 1})
	}
	t.Run("unchanged", func(t *testing.T) {
		setAPIBuildRevision(t, rev)
		noNote(t, apiChangedApp(t, dir), outline)
	})
	t.Run("no build commit", func(t *testing.T) {
		setAPIBuildRevision(t, "")
		fake := differs(t)
		app := apiChangedApp(t, dir)
		app.Tools.Git = fake.Bin("git")
		noNote(t, app, outline)
		if calls := fake.CallsTo("git"); len(calls) != 0 {
			t.Fatalf("git ran with no build commit: %v", calls)
		}
	})
	t.Run("commit the repo lacks", func(t *testing.T) {
		setAPIBuildRevision(t, strings.Repeat("f", 40))
		if err := os.WriteFile(filepath.Join(dir, "internal", "codemap", "codemap.go"), []byte("package codemap\nfunc X() {}\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		noNote(t, apiChangedApp(t, dir), outline)
	})
	t.Run("no internal/codemap", func(t *testing.T) {
		setAPIBuildRevision(t, rev)
		fake := differs(t)
		app := apiFixture(t)
		app.Tools.Git = fake.Bin("git")
		noNote(t, app, [][]string{{"api", "outline", "sample.go"}, {"api", "outline", "sample.go", "--json"}})
		if calls := fake.CallsTo("git"); len(calls) != 0 {
			t.Fatalf("git ran without internal/codemap: %v", calls)
		}
	})
}

// TestAPIConfigText: `ork api config KEY` runs `slicer config KEY --json --root DIR`,
// prints the value: a string unquoted, an array as compact JSON, and exits 0.
func TestAPIConfigText(t *testing.T) {
	dir := t.TempDir()
	routes := []clitest.Route{
		{Tool: "slicer", Args: []string{"config", "changelog_categories", "--json", "--root", dir}, Stdout: `{"key": "changelog_categories", "value": ["Added", "Fixed"]}`},
		{Tool: "slicer", Args: []string{"config", "done_dir", "--json", "--root", dir}, Stdout: `{"key": "done_dir", "value": "landed"}`},
		{Tool: "slicer", Args: []string{"config", "K", "--json", "--root", dir}, Stdout: `{"key": "K", "value": ["Bugs & fixes"]}`},
		{Tool: "slicer", Args: []string{"config", "release.x", "--json", "--root", dir}, Stdout: `{"key": "release.x", "value": null}`},
	}
	app := apiFilesApp(t, dir, routes...)

	// First case: changelog_categories (a list).
	code, stdout, stderr := run(t, app, "api", "config", "changelog_categories")
	if code != 0 || stderr != "" {
		t.Fatalf("exit %d, stderr %q\nstdout: %s", code, stderr, stdout)
	}
	want := `["Added","Fixed"]` + "\n"
	if stdout != want {
		t.Fatalf("stdout %q, want %q", stdout, want)
	}

	// Second case: done_dir (a string).
	code, stdout, stderr = run(t, app, "api", "config", "done_dir")
	if code != 0 || stderr != "" {
		t.Fatalf("exit %d, stderr %q\nstdout: %s", code, stderr, stdout)
	}
	want2 := "landed\n"
	if stdout != want2 {
		t.Fatalf("stdout %q, want %q", stdout, want2)
	}

	// Third case: K (array with ampersand, tests no HTML escaping).
	code, stdout, stderr = run(t, app, "api", "config", "K")
	if code != 0 || stderr != "" {
		t.Fatalf("exit %d, stderr %q\nstdout: %s", code, stderr, stdout)
	}
	want3 := `["Bugs & fixes"]` + "\n"
	if stdout != want3 {
		t.Fatalf("stdout %q, want %q", stdout, want3)
	}

	// Fourth case: an unset key (null) prints null, not an empty line, so it
	// differs from a key set to the empty string.
	code, stdout, stderr = run(t, app, "api", "config", "release.x")
	if code != 0 || stderr != "" {
		t.Fatalf("exit %d, stderr %q\nstdout: %s", code, stderr, stdout)
	}
	if stdout != "null\n" {
		t.Fatalf("stdout %q, want %q", stdout, "null\n")
	}
}

// TestAPIConfigJSON: `ork api config KEY --json` prints {"key": KEY, "value": VALUE}.
func TestAPIConfigJSON(t *testing.T) {
	dir := t.TempDir()
	routes := []clitest.Route{
		{Tool: "slicer", Args: []string{"config", "changelog_categories", "--json", "--root", dir}, Stdout: `{"key": "changelog_categories", "value": ["Added", "Fixed"]}`},
	}
	app := apiFilesApp(t, dir, routes...)

	code, stdout, stderr := run(t, app, "api", "config", "changelog_categories", "--json")
	if code != 0 || stderr != "" {
		t.Fatalf("exit %d, stderr %q\nstdout: %s", code, stderr, stdout)
	}
	var doc struct {
		Key   string          `json:"key"`
		Value json.RawMessage `json:"value"`
	}
	if err := json.Unmarshal([]byte(stdout), &doc); err != nil {
		t.Fatalf("not JSON: %v\n%s", err, stdout)
	}
	if doc.Key != "changelog_categories" {
		t.Fatalf("key %q, want %q", doc.Key, "changelog_categories")
	}
	var arr []string
	if err := json.Unmarshal(doc.Value, &arr); err != nil {
		t.Fatalf("value not array: %v", err)
	}
	if len(arr) != 2 || arr[0] != "Added" || arr[1] != "Fixed" {
		t.Fatalf("value %v, want [\"Added\",\"Fixed\"]", arr)
	}
}

// TestAPIConfigUsage: without routes, usage errors exit 2 without calling slicer.
// The fake slicer has no route, so a call would exit 1 and fail the case.
func TestAPIConfigUsage(t *testing.T) {
	app := apiFilesApp(t, t.TempDir())
	cases := []struct {
		args []string
		msg  string
	}{
		{[]string{"api", "config"}, "api config takes one KEY"},
		{[]string{"api", "config", "a", "b"}, "api config takes one KEY"},
		{[]string{"api", "config", "--", "--unset"}, "api config: bad KEY"},
		{[]string{"api", "config", "a b"}, "api config: bad KEY"},
	}
	for _, tc := range cases {
		code, stdout, stderr := run(t, app, tc.args...)
		if code != ExitUsage {
			t.Fatalf("%v exit %d, want 2", tc.args, code)
		}
		if stdout != "" || !strings.Contains(stderr, "ork: "+tc.msg) {
			t.Fatalf("%v stdout %q stderr %q, want ork: %s", tc.args, stdout, stderr, tc.msg)
		}
	}
	// --unset as a flag to the config command is an unknown flag.
	code, _, stderr := run(t, app, "api", "config", "k", "--unset")
	if code != ExitUsage {
		t.Fatalf("config k --unset exit %d, want 2", code)
	}
	if !strings.Contains(stderr, "flag provided") && !strings.Contains(stderr, "unknown flag") {
		t.Fatalf("config k --unset stderr %q, expected unknown flag", stderr)
	}
}

// TestAPIConfigSlicerFails: a route for a key slicer refuses gives exit 1 with stderr starting with `ork:`.
func TestAPIConfigSlicerFails(t *testing.T) {
	dir := t.TempDir()
	routes := []clitest.Route{
		{Tool: "slicer", Args: []string{"config", "nosuch", "--json", "--root", dir}, Stdout: `{"error": {"code": "usage", "message": "'nosuch' is not a config key"}}`, Exit: 2},
	}
	app := apiFilesApp(t, dir, routes...)

	code, stdout, stderr := run(t, app, "api", "config", "nosuch")
	if code != 1 || stdout != "" || !strings.HasPrefix(stderr, "ork:") {
		t.Fatalf("exit %d, stdout %q, stderr %q", code, stdout, stderr)
	}
}

// S2076: ork api spec and config take --root DIR. DIR must be the worktree or a
// folder inside it, and then slicer is read with that root; any other DIR is a
// usage error that calls no slicer.
func TestApiSpecAndConfigTakeARootInsideTheWorktree(t *testing.T) {
	worktree := t.TempDir()
	sub := filepath.Join(worktree, "libraries", "p")
	if err := os.MkdirAll(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	const raw = `{"id":"S10","title":"Spec view","has_slice":true,"slice":{"id":"S10","title":"Spec view","sections":[{"heading":"Why","body":"why body."}]}}`
	app := apiFilesApp(t, worktree,
		clitest.Route{Tool: "slicer", Args: []string{"show", "S10", "--json", "--lean", "--root", sub}, Stdout: raw},
		clitest.Route{Tool: "slicer", Args: []string{"config", "changelog_categories", "--json", "--root", sub}, Stdout: `{"key": "changelog_categories", "value": ["Added"]}`},
	)
	// A path that goes up and back down names the same folder.
	code, _, stderr := run(t, app, "api", "spec", "S10", "--root", filepath.Join(sub, "..", "p"))
	if code != 0 || stderr != "" {
		t.Fatalf("spec with --root inside the worktree: exit %d, stderr %q", code, stderr)
	}
	code, stdout, stderr := run(t, app, "api", "config", "changelog_categories", "--root", sub)
	if code != 0 || stderr != "" || stdout != "[\"Added\"]\n" {
		t.Fatalf("config with --root inside the worktree: exit %d, stdout %q, stderr %q", code, stdout, stderr)
	}
	for _, outside := range []string{filepath.Dir(worktree), t.TempDir()} {
		for _, args := range [][]string{{"api", "spec", "S10", "--root", outside}, {"api", "config", "changelog_categories", "--root", outside}} {
			code, stdout, stderr := run(t, app, args...)
			if code != ExitUsage || stdout != "" || !strings.HasPrefix(stderr, "ork: ") {
				t.Errorf("%v: exit %d, stdout %q, stderr %q; want a usage error", args, code, stdout, stderr)
			}
		}
	}
}
