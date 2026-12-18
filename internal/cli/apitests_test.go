// SPDX-License-Identifier: GPL-3.0-or-later

package cli

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

// testJSONStream is a go test -json stream of two packages. TestB/sub is a
// subtest, so it is not counted, and the line that is not JSON is ignored.
const testJSONStream = `{"Action":"start","Package":"pkg1"}
{"Action":"run","Package":"pkg1","Test":"TestA"}
{"Action":"output","Package":"pkg1","Test":"TestA","Output":"=== RUN   TestA\n"}
{"Action":"pass","Package":"pkg1","Test":"TestA","Elapsed":0}
{"Action":"run","Package":"pkg1","Test":"TestB"}
{"Action":"run","Package":"pkg1","Test":"TestB/sub"}
{"Action":"fail","Package":"pkg1","Test":"TestB/sub","Elapsed":0}
{"Action":"fail","Package":"pkg1","Test":"TestB","Elapsed":0}
{"Action":"skip","Package":"pkg1","Test":"TestC","Elapsed":0}
not json {"Action":"pass","Package":"pkg1","Test":"TestZ"}
{"Action":"pass","Package":"pkg1","Test":"TestQ"
{"Action":"fail","Package":"pkg1","Elapsed":0.1}
{"Action":"run","Package":"pkg2","Test":"TestD"}
{"Action":"pass","Package":"pkg2","Test":"TestD","Elapsed":0}
{"Action":"pass","Package":"pkg2","Elapsed":0.1}
`

func TestCountTestEvents(t *testing.T) {
	got := countTestEvents(strings.NewReader(testJSONStream))
	want := testCounts{Passed: 2, Failed: 1, Skipped: 1, FailedTests: []failedTest{{Package: "pkg1", Test: "TestB"}}}
	if got.Passed != want.Passed || got.Failed != want.Failed || got.Skipped != want.Skipped {
		t.Fatalf("counts = %d passed, %d failed, %d skipped; want 2, 1, 1", got.Passed, got.Failed, got.Skipped)
	}
	if !reflect.DeepEqual(got.FailedTests, want.FailedTests) {
		t.Fatalf("failed tests = %#v, want %#v", got.FailedTests, want.FailedTests)
	}
	if len(got.FailedPackages) != 0 {
		t.Fatalf("failed packages = %#v, want none", got.FailedPackages)
	}
	if want := []skippedTest{{Package: "pkg1", Test: "TestC"}}; !reflect.DeepEqual(got.SkippedTests, want) {
		t.Fatalf("skipped tests = %#v, want %#v", got.SkippedTests, want)
	}

	t.Run("skipped subtest is not listed", func(t *testing.T) {
		stream := testJSONStream + `{"Action":"skip","Package":"pkg1","Test":"TestC/sub","Elapsed":0}
`
		got := countTestEvents(strings.NewReader(stream))
		if want := []skippedTest{{Package: "pkg1", Test: "TestC"}}; !reflect.DeepEqual(got.SkippedTests, want) {
			t.Fatalf("skipped tests = %#v, want %#v", got.SkippedTests, want)
		}
	})

	t.Run("package fail with no failed test", func(t *testing.T) {
		stream := testJSONStream + `{"Action":"start","Package":"pkg3"}
{"Action":"output","Package":"pkg3","Output":"panic: boom\n"}
{"Action":"fail","Package":"pkg3","Elapsed":0.1}
{"Action":"fail","Package":"pkg4","Elapsed":0.1}
`
		got := countTestEvents(strings.NewReader(stream))
		if !reflect.DeepEqual(got.FailedPackages, []string{"pkg3", "pkg4"}) {
			t.Fatalf("failed packages = %#v, want [pkg3 pkg4]", got.FailedPackages)
		}
		if got.Failed != 1 || len(got.FailedTests) != 1 {
			t.Fatalf("a package fail counted as a test: %+v", got)
		}
	})

	t.Run("long output line", func(t *testing.T) {
		out, _ := json.Marshal(strings.Repeat("x", 1<<20))
		stream := `{"Action":"output","Package":"pkg1","Test":"TestA","Output":` + string(out) + `}
{"Action":"pass","Package":"pkg1","Test":"TestA","Elapsed":0}
`
		if got := countTestEvents(strings.NewReader(stream)); got.Passed != 1 {
			t.Fatalf("passed = %d after a 1 MiB output line, want 1", got.Passed)
		}
	})
}

func TestAPITestsText(t *testing.T) {
	c := testCounts{Passed: 2, Failed: 1, Skipped: 1, FailedTests: []failedTest{{Package: "pkg1", Test: "TestB"}}, FailedPackages: []string{"pkg2"}, SkippedTests: []skippedTest{{Package: "pkg1", Test: "TestC"}}}
	want := "Tests: 2 passed, 1 failed\n" +
		"Skipped: 1\n" +
		"Failed: pkg1 TestB\n" +
		"Package failed: pkg2 (no test failed; run go test on it for the output)\n" +
		"Skipped test: pkg1 TestC\n"
	if got := apiTestsText(c); got != want {
		t.Fatalf("text =\n%s\nwant\n%s", got, want)
	}

	t.Run("no skipped line when none skipped", func(t *testing.T) {
		got := apiTestsText(testCounts{Passed: 3})
		if got != "Tests: 3 passed, 0 failed\n" {
			t.Fatalf("text = %q", got)
		}
	})

	t.Run("cut at 150 lines", func(t *testing.T) {
		var c testCounts
		for i := range 200 {
			c.FailedTests = append(c.FailedTests, failedTest{Package: "pkg", Test: fmt.Sprintf("Test%03d", i)})
		}
		c.Failed = len(c.FailedTests)
		got := apiTestsText(c)
		lines := strings.Split(strings.TrimSuffix(got, "\n"), "\n")
		if len(lines) != 150 {
			t.Fatalf("text has %d lines, want 150", len(lines))
		}
		if lines[0] != "Tests: 0 passed, 200 failed" {
			t.Fatalf("first line = %q", lines[0])
		}
		if lines[148] != "Failed: pkg Test147" {
			t.Fatalf("line 149 = %q, want the 148th failed test", lines[148])
		}
		if lines[149] != "Output cut after 150 lines." {
			t.Fatalf("last line = %q", lines[149])
		}
	})
}

// TestAPITestsSkippedNamesCutFirst checks that the 150-line cap cuts the
// skipped names before the failed names (S1233).
func TestAPITestsSkippedNamesCutFirst(t *testing.T) {
	var c testCounts
	for i := range 140 {
		c.FailedTests = append(c.FailedTests, failedTest{Package: "pkg", Test: fmt.Sprintf("TestF%03d", i)})
	}
	for i := range 20 {
		c.SkippedTests = append(c.SkippedTests, skippedTest{Package: "pkg", Test: fmt.Sprintf("TestS%03d", i)})
	}
	c.Failed, c.Skipped = len(c.FailedTests), len(c.SkippedTests)
	lines := strings.Split(strings.TrimSuffix(apiTestsText(c), "\n"), "\n")
	if len(lines) != 150 {
		t.Fatalf("text has %d lines, want 150", len(lines))
	}
	if lines[149] != "Output cut after 150 lines." {
		t.Fatalf("last line = %q", lines[149])
	}
	var failed, skipped []string
	for _, line := range lines {
		if strings.HasPrefix(line, "Failed: ") {
			failed = append(failed, line)
		}
		if strings.HasPrefix(line, "Skipped test: ") {
			skipped = append(skipped, line)
		}
	}
	if len(failed) != 140 {
		t.Fatalf("%d Failed lines kept, want 140", len(failed))
	}
	var wantSkipped []string
	for i := range 7 {
		wantSkipped = append(wantSkipped, fmt.Sprintf("Skipped test: pkg TestS%03d", i))
	}
	if !reflect.DeepEqual(skipped, wantSkipped) {
		t.Fatalf("Skipped test lines = %q, want %q", skipped, wantSkipped)
	}
}

// fakeGo writes a go script that logs its directory and arguments, prints
// stdout and optional stderr and exits with exit. It returns the script and
// the log path.
func fakeGo(t *testing.T, stdout string, exit int, stderr ...string) (bin, log string) {
	t.Helper()
	dir := t.TempDir()
	out := filepath.Join(dir, "stdout")
	if err := os.WriteFile(out, []byte(stdout), 0o644); err != nil {
		t.Fatal(err)
	}
	errout := filepath.Join(dir, "stderr")
	if err := os.WriteFile(errout, []byte(strings.Join(stderr, "")), 0o644); err != nil {
		t.Fatal(err)
	}
	log = filepath.Join(dir, "calls")
	bin = filepath.Join(dir, "go")
	script := fmt.Sprintf("#!/bin/sh\npwd -P > '%s'\nfor a in \"$@\"; do printf '%%s\\n' \"$a\" >> '%s'; done\ncat '%s'\ncat '%s' >&2\nexit %d\n", log, log, out, errout, exit)
	if err := os.WriteFile(bin, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	return bin, log
}

const passingTestJSONStream = `{"Action":"pass","Package":"pkg1","Test":"TestA"}
{"Action":"pass","Package":"pkg1","Test":"TestB"}
`

func apiTestsStderrFixture() (stderr string, tail []string) {
	for i := 1; i <= 30; i++ {
		line := fmt.Sprintf("line %d", i)
		if i == 30 {
			line += " go: pattern ./nosuch: directory not found"
		}
		stderr += line + "\n"
		if i > 10 {
			tail = append(tail, line)
		}
	}
	return stderr, tail
}

func TestAPITestsExplainsAnExitWithNoFailure(t *testing.T) {
	stderr, tail := apiTestsStderrFixture()
	app := apiFixture(t)
	app.Tools.Go, _ = fakeGo(t, passingTestJSONStream, 1, stderr)
	code, stdout, _ := run(t, app, "api", "tests", "./nosuch")
	want := "Tests: 2 passed, 0 failed\ngo test exited 1, no failed test or package; last 20 stderr lines:\n" + strings.Join(tail, "\n") + "\n"
	if code != ExitFailure || stdout != want {
		t.Fatalf("exit %d, stdout %q; want exit 1, stdout %q", code, stdout, want)
	}
}

func TestAPITestsJSONCarriesStderrTail(t *testing.T) {
	stderr, tail := apiTestsStderrFixture()
	app := apiFixture(t)
	app.Tools.Go, _ = fakeGo(t, passingTestJSONStream, 1, stderr)
	code, stdout, _ := run(t, app, "api", "tests", "./nosuch", "--json")
	var got struct {
		StderrTail []string `json:"stderr_tail"`
	}
	mustJSON(t, stdout, &got)
	if code != ExitFailure || !reflect.DeepEqual(got.StderrTail, tail) {
		t.Fatalf("exit %d, stderr_tail = %#v, want exit 1 and %#v", code, got.StderrTail, tail)
	}
}

func TestAPITestsNoTailWhenSomethingFailed(t *testing.T) {
	for _, tc := range []struct {
		name, stream string
		exit         int
	}{
		{"test failed", testJSONStream, 1},
		{"package failed", passingTestJSONStream + "{\"Action\":\"fail\",\"Package\":\"pkg2\"}\n", 1},
		{"passed", passingTestJSONStream, 0},
	} {
		for _, jsonOutput := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s/json=%v", tc.name, jsonOutput), func(t *testing.T) {
				app := apiFixture(t)
				app.Tools.Go, _ = fakeGo(t, tc.stream, tc.exit, "stderr message\n")
				args := []string{"api", "tests"}
				if jsonOutput {
					args = append(args, "--json")
				}
				_, stdout, _ := run(t, app, args...)
				if jsonOutput {
					var got map[string]json.RawMessage
					mustJSON(t, stdout, &got)
					if _, ok := got["stderr_tail"]; ok {
						t.Fatalf("unexpected stderr_tail: %s", stdout)
					}
				} else if strings.Contains(stdout, "go test exited") || strings.Contains(stdout, "stderr message") {
					t.Fatalf("unexpected diagnostic: %s", stdout)
				}
			})
		}
	}
}

func TestAPITestsShortOrEmptyStderr(t *testing.T) {
	for _, tc := range []struct{ name, stderr, diagnostic string }{
		{"short", " first \n\nlast\n\n", "go test exited 7, no failed test or package; last 2 stderr lines:\n first \nlast\n"},
		{"one line", "\n only \n\n", "go test exited 7, no failed test or package; last stderr line:\n only \n"},
		{"empty", "", "go test exited 7 with no failed test or package and no stderr output.\n"},
		{"blank", "\n\n", "go test exited 7 with no failed test or package and no stderr output.\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			app := apiFixture(t)
			app.Tools.Go, _ = fakeGo(t, passingTestJSONStream, 7, tc.stderr)
			_, stdout, _ := run(t, app, "api", "tests")
			if want := "Tests: 2 passed, 0 failed\n" + tc.diagnostic; stdout != want {
				t.Fatalf("stdout %q, want %q", stdout, want)
			}
		})
	}
}

func TestAPITestsExplanationFitsEightyColumns(t *testing.T) {
	for _, count := range []int{20, 1} {
		t.Run(fmt.Sprintf("%d lines", count), func(t *testing.T) {
			tail := strings.Split(strings.Repeat("stderr\n", count), "\n")[:count]
			text := apiTestsText(testCounts{ExitCode: 255, StderrTail: tail})
			lines := strings.Split(strings.TrimSuffix(text, "\n"), "\n")
			for _, line := range lines[:len(lines)-count] {
				if width := len([]rune(line)); width > 80 {
					t.Errorf("line has %d runes, want at most 80: %q", width, line)
				}
			}
		})
	}
}

// fakeGoCall is the directory and arguments the fake go was run with.
func fakeGoCall(t *testing.T, log string) (dir string, args []string) {
	t.Helper()
	data, err := os.ReadFile(log)
	if err != nil {
		t.Fatalf("the fake go did not run: %v", err)
	}
	lines := strings.Split(strings.TrimSuffix(string(data), "\n"), "\n")
	return lines[0], lines[1:]
}

func TestAPITestsRunsGoTestJSON(t *testing.T) {
	for _, tc := range []struct {
		name     string
		args     []string
		exit     int
		wantArgs []string
	}{
		{"run and package, go test fails", []string{"-run", "TestX", "./internal/a"}, 1, []string{"test", "-json", "-run", "TestX", "./internal/a"}},
		{"run and package, go test passes", []string{"-run", "TestX", "./internal/a"}, 0, []string{"test", "-json", "-run", "TestX", "./internal/a"}},
		{"no package", nil, 0, []string{"test", "-json", "./..."}},
		{"count", []string{"-count", "1", "./internal/a", "./internal/b"}, 0, []string{"test", "-json", "-count", "1", "./internal/a", "./internal/b"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			app := apiFixture(t)
			dir, err := app.Getwd()
			if err != nil {
				t.Fatal(err)
			}
			bin, log := fakeGo(t, testJSONStream, tc.exit)
			app.Tools.Go = bin
			code, stdout, stderr := run(t, app, append([]string{"api", "tests"}, tc.args...)...)
			if code != tc.exit {
				t.Fatalf("exit %d, want %d; stdout %q stderr %q", code, tc.exit, stdout, stderr)
			}
			gotDir, gotArgs := fakeGoCall(t, log)
			wantDir, err := filepath.EvalSymlinks(dir)
			if err != nil {
				t.Fatal(err)
			}
			if gotDir != wantDir {
				t.Fatalf("go ran in %q, want %q", gotDir, wantDir)
			}
			if !reflect.DeepEqual(gotArgs, tc.wantArgs) {
				t.Fatalf("go args = %q, want %q", gotArgs, tc.wantArgs)
			}
			if first, _, _ := strings.Cut(stdout, "\n"); first != "Tests: 2 passed, 1 failed" {
				t.Fatalf("stdout =\n%s", stdout)
			}
		})
	}

	t.Run("json", func(t *testing.T) {
		app := apiFixture(t)
		bin, _ := fakeGo(t, testJSONStream, 1)
		app.Tools.Go = bin
		code, stdout, stderr := run(t, app, "api", "tests", "--json")
		if code != ExitFailure {
			t.Fatalf("exit %d, stderr %q", code, stderr)
		}
		var raw map[string]json.RawMessage
		mustJSON(t, stdout, &raw)
		want := map[string]string{
			"passed":          `2`,
			"failed":          `1`,
			"skipped":         `1`,
			"failed_tests":    `[{"package":"pkg1","test":"TestB"}]`,
			"failed_packages": `[]`,
			"skipped_tests":   `[{"package":"pkg1","test":"TestC"}]`,
		}
		if len(raw) != len(want) {
			t.Fatalf("keys = %v, want %v", raw, want)
		}
		for k, v := range want {
			var compact bytes.Buffer
			if err := json.Compact(&compact, raw[k]); err != nil {
				t.Fatalf("%s: %v", k, err)
			}
			if compact.String() != v {
				t.Fatalf("%s = %s, want %s", k, compact.String(), v)
			}
		}
	})
}

func TestAPITestsUsage(t *testing.T) {
	code, stdout, stderr := run(t, apiFixture(t), "api", "tests", "--bogus")
	if code != ExitUsage {
		t.Fatalf("exit %d, stdout %q stderr %q", code, stdout, stderr)
	}
	if !strings.Contains(stderr, "flag provided but not defined: -bogus") {
		t.Fatalf("stderr lacks the flag error:\n%s", stderr)
	}
	if !strings.Contains(stderr, "  ork api tests [-run RE] [-count N] [--ci-path] [--symlink-tmpdir]") {
		t.Fatalf("stderr lacks the api usage:\n%s", stderr)
	}
	// The entry describes what apiTestsText prints: a skipped count and the
	// skipped names (S1233), and what --symlink-tmpdir does (S2073).
	words := strings.Join(strings.Fields(stderr), " ")
	const desc = "ork api tests [-run RE] [-count N] [--ci-path] [--symlink-tmpdir] [PKG...] [--json] run go test -json and print the Tests: N passed, M failed line, the skipped count, the failed names and the skipped names; at most 150 lines; needs no daemon; --ci-path runs it with only Go, git and system basics on PATH; --symlink-tmpdir runs it with TMPDIR set to a symlink, as on macOS"
	if !strings.Contains(words, desc) {
		t.Fatalf("usage entry does not say %q:\n%s", desc, stderr)
	}

	t.Run("missing go", func(t *testing.T) {
		app := apiFixture(t)
		app.Tools.Go = filepath.Join(t.TempDir(), "nosuch-go")
		code, stdout, stderr := run(t, app, "api", "tests")
		if code != ExitFailure {
			t.Fatalf("exit %d, stdout %q stderr %q", code, stdout, stderr)
		}
		if !strings.HasPrefix(stdout, "go test: ") {
			t.Fatalf("stdout = %q, want a line that starts go test:", stdout)
		}
	})
}

// fakeGoPATH logs PATH, arguments and the names visible in its single PATH
// directory using only shell builtins.
func fakeGoPATH(t *testing.T) (bin, log string) {
	t.Helper()
	dir := t.TempDir()
	bin, log = filepath.Join(dir, "go"), filepath.Join(dir, "calls")
	script := fmt.Sprintf("#!/bin/sh\n{ printf '%%s\\n' \"$PATH\"; printf '%%s\\n' \"$*\"; for f in \"$PATH\"/*; do printf '%%s\\n' \"${f##*/}\"; done; } > '%s'\nprintf '%%s\\n' '{\"Action\":\"pass\",\"Package\":\"pkg\",\"Test\":\"TestX\"}'\n", log)
	if err := os.WriteFile(bin, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	return bin, log
}

func TestAPITestsCIPath(t *testing.T) {
	dir := t.TempDir()
	for _, name := range []string{"slicer", "rg", "claude-local", "claude", "codex", "grok"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("#!/bin/sh\nexit 0\n"), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	app := apiFixture(t)
	bin, log := fakeGoPATH(t)
	app.Tools.Go = bin
	code, stdout, stderr := run(t, app, "api", "tests", "--ci-path", "-run", "TestX", "./internal/a")
	if code != ExitOK {
		t.Fatalf("exit %d: %s %s", code, stdout, stderr)
	}
	data, err := os.ReadFile(log)
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSpace(string(data)), "\n")
	path := lines[0]
	if strings.Contains(path, ":") || !strings.HasPrefix(filepath.Base(path), "ork-ci-path-") {
		t.Errorf("PATH = %q", path)
	}
	if lines[1] != "test -json -run TestX ./internal/a" {
		t.Errorf("args = %q", lines[1])
	}
	// Keep this independent of the product list so an accidental addition is caught.
	allowed := strings.Fields("go gofmt git sh bash env cat ls cp mv rm rmdir mkdir ln chmod touch true false echo printf test grep sed awk find xargs sort uniq head tail wc tr cut tee date sleep dirname basename readlink realpath mktemp diff cmp ps kill pgrep setsid uname id whoami tar gzip curl make jq perl python3 gcc cc ld as ar")
	seen := map[string]bool{}
	for _, name := range lines[2:] {
		seen[name] = true
		ok := false
		for _, tool := range allowed {
			if tool == name {
				ok = true
			}
		}
		if !ok {
			t.Errorf("unexpected PATH tool %q", name)
		}
	}
	for _, name := range []string{"go", "sh"} {
		if !seen[name] {
			t.Errorf("PATH lacks %s", name)
		}
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Errorf("PATH directory remains: %v", err)
	}
	if stdout != "PATH: CI-like (Go, git and system basics only)\nTests: 1 passed, 0 failed\n" {
		t.Errorf("stdout = %q", stdout)
	}
}

// TestAPITestsWithoutCIPathKeepsPATH guards the unchanged default.
// ork:passes-on-base
func TestAPITestsWithoutCIPathKeepsPATH(t *testing.T) {
	app := apiFixture(t)
	bin, log := fakeGoPATH(t)
	app.Tools.Go = bin
	code, stdout, _ := run(t, app, "api", "tests")
	data, err := os.ReadFile(log)
	if err != nil {
		t.Fatal(err)
	}
	path, _, _ := strings.Cut(string(data), "\n")
	if code != ExitOK || path != os.Getenv("PATH") || stdout != "Tests: 1 passed, 0 failed\n" {
		t.Fatalf("exit %d PATH %q stdout %q", code, path, stdout)
	}
}

func TestAPITestsCIPathJSON(t *testing.T) {
	app := apiFixture(t)
	app.Tools.Go, _ = fakeGoPATH(t)
	code, stdout, stderr := run(t, app, "api", "tests", "--ci-path", "--json")
	if code != ExitOK {
		t.Fatalf("exit %d: %s %s", code, stdout, stderr)
	}
	var got map[string]json.RawMessage
	mustJSON(t, stdout, &got)
	if string(got["ci_path"]) != "true" {
		t.Fatalf("ci_path = %s", got["ci_path"])
	}
}

func TestAPITestsCIPathTextCap(t *testing.T) {
	var c testCounts
	mustJSON(t, `{"ci_path":true}`, &c)
	for i := range 200 {
		c.FailedTests = append(c.FailedTests, failedTest{Package: "pkg", Test: fmt.Sprintf("Test%03d", i)})
	}
	lines := strings.Split(strings.TrimSuffix(apiTestsText(c), "\n"), "\n")
	if len(lines) != 150 || lines[0] != "PATH: CI-like (Go, git and system basics only)" || lines[148] != "Failed: pkg Test146" || lines[149] != "Output cut after 150 lines." {
		t.Fatalf("CI text cap: length %d first %q line149 %q last %q", len(lines), lines[0], lines[148], lines[len(lines)-1])
	}
}

func TestAPITestsCIPathMissingGo(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv("TMPDIR", tmp)
	app := apiFixture(t)
	app.Tools.Go = filepath.Join(tmp, "missing-go")
	code, stdout, _ := run(t, app, "api", "tests", "--ci-path")
	if code != ExitFailure || !strings.HasPrefix(stdout, "go test: ") {
		t.Errorf("exit %d stdout %q", code, stdout)
	}
	entries, err := os.ReadDir(tmp)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 0 {
		t.Errorf("temporary files remain: %v", entries)
	}
}

// fakeGoTMPDIR writes a go script that logs its TMPDIR, whether TMPDIR is a
// symlink to a directory, whether GOTMPDIR is set, its PATH and its arguments,
// then prints stdout. It uses only shell builtins and cat. It returns the
// script and the log path.
func fakeGoTMPDIR(t *testing.T, stdout string) (bin, log string) {
	t.Helper()
	dir := t.TempDir()
	out := filepath.Join(dir, "stdout")
	if err := os.WriteFile(out, []byte(stdout), 0o644); err != nil {
		t.Fatal(err)
	}
	log = filepath.Join(dir, "calls")
	bin = filepath.Join(dir, "go")
	script := fmt.Sprintf("#!/bin/sh\n{ printf 'TMPDIR=%%s\\n' \"$TMPDIR\"; if [ -L \"$TMPDIR\" ] && [ -d \"$TMPDIR\" ]; then printf 'SYMLINK=yes\\n'; else printf 'SYMLINK=no\\n'; fi; if [ -n \"${GOTMPDIR+set}\" ]; then printf 'GOTMPDIR=set\\n'; else printf 'GOTMPDIR=unset\\n'; fi; printf 'PATH=%%s\\n' \"$PATH\"; for a in \"$@\"; do printf '%%s\\n' \"$a\"; done; } > '%s'\ncat '%s'\n", log, out)
	if err := os.WriteFile(bin, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	return bin, log
}

// tmpdirCall reads the log of fakeGoTMPDIR: the four KEY=value lines as a map,
// then the arguments go was run with.
func tmpdirCall(t *testing.T, log string) (env map[string]string, args []string) {
	t.Helper()
	data, err := os.ReadFile(log)
	if err != nil {
		t.Fatalf("the fake go did not run: %v", err)
	}
	lines := strings.Split(strings.TrimSuffix(string(data), "\n"), "\n")
	env = map[string]string{}
	for _, line := range lines[:4] {
		k, v, _ := strings.Cut(line, "=")
		env[k] = v
	}
	return env, lines[4:]
}

// TestAPITestsSymlinkTMPDIR checks that --symlink-tmpdir runs go test with
// TMPDIR set to a symlink to a directory under the caller's TMPDIR, with
// GOTMPDIR unset, and removes both afterwards (S2073, adj 1299).
func TestAPITestsSymlinkTMPDIR(t *testing.T) {
	// Every t.TempDir call comes before the Setenv calls, so no test directory
	// is made inside a caller TMPDIR that the test checks for leftovers.
	callerTMP, gotmp, missingTMP := t.TempDir(), t.TempDir(), t.TempDir()
	app := apiFixture(t)
	bin, log := fakeGoTMPDIR(t, passingTestJSONStream)
	app.Tools.Go = bin
	missingApp := apiFixture(t)
	missingApp.Tools.Go = filepath.Join(t.TempDir(), "nosuch-go")
	t.Setenv("TMPDIR", callerTMP)
	t.Setenv("GOTMPDIR", gotmp)
	code, stdout, stderr := run(t, app, "api", "tests", "--symlink-tmpdir", "-run", "TestX", "./internal/a")
	if code != ExitOK {
		t.Fatalf("exit %d: %s %s", code, stdout, stderr)
	}
	env, args := tmpdirCall(t, log)
	if env["SYMLINK"] != "yes" || !strings.HasPrefix(env["TMPDIR"], callerTMP+string(os.PathSeparator)) {
		t.Errorf("child TMPDIR %q, symlink %s; want a symlink under %q", env["TMPDIR"], env["SYMLINK"], callerTMP)
	}
	if env["GOTMPDIR"] != "unset" {
		t.Errorf("child GOTMPDIR is %s, want unset", env["GOTMPDIR"])
	}
	if want := []string{"test", "-json", "-run", "TestX", "./internal/a"}; !reflect.DeepEqual(args, want) {
		t.Errorf("go args = %q, want %q", args, want)
	}
	if want := "TMPDIR: symlink to a temporary directory\nTests: 2 passed, 0 failed\n"; stdout != want {
		t.Errorf("stdout = %q, want %q", stdout, want)
	}
	entries, err := os.ReadDir(callerTMP)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 0 {
		t.Errorf("temporary files remain: %v", entries)
	}

	t.Run("missing go", func(t *testing.T) {
		t.Setenv("TMPDIR", missingTMP)
		code, stdout, stderr := run(t, missingApp, "api", "tests", "--symlink-tmpdir")
		if code != ExitFailure || !strings.HasPrefix(stdout, "go test: ") {
			t.Errorf("exit %d stdout %q stderr %q", code, stdout, stderr)
		}
		entries, err := os.ReadDir(missingTMP)
		if err != nil {
			t.Fatal(err)
		}
		if len(entries) != 0 {
			t.Errorf("temporary files remain: %v", entries)
		}
	})
}

// TestAPITestsSymlinkTMPDIRJSON checks that --json reports symlink_tmpdir.
func TestAPITestsSymlinkTMPDIRJSON(t *testing.T) {
	app := apiFixture(t)
	bin, _ := fakeGoTMPDIR(t, passingTestJSONStream)
	app.Tools.Go = bin
	code, stdout, stderr := run(t, app, "api", "tests", "--symlink-tmpdir", "--json")
	if code != ExitOK {
		t.Fatalf("exit %d: %s %s", code, stdout, stderr)
	}
	var got map[string]json.RawMessage
	mustJSON(t, stdout, &got)
	if string(got["symlink_tmpdir"]) != "true" {
		t.Fatalf("symlink_tmpdir = %s", got["symlink_tmpdir"])
	}
}

// TestAPITestsSymlinkTMPDIRWithCIPath checks that --ci-path and --symlink-tmpdir
// apply together: PATH is the one CI-like directory and TMPDIR is the symlink.
func TestAPITestsSymlinkTMPDIRWithCIPath(t *testing.T) {
	callerTMP := t.TempDir()
	app := apiFixture(t)
	bin, log := fakeGoTMPDIR(t, passingTestJSONStream)
	app.Tools.Go = bin
	t.Setenv("TMPDIR", callerTMP)
	code, stdout, stderr := run(t, app, "api", "tests", "--ci-path", "--symlink-tmpdir")
	if code != ExitOK {
		t.Fatalf("exit %d: %s %s", code, stdout, stderr)
	}
	env, _ := tmpdirCall(t, log)
	if strings.Contains(env["PATH"], ":") || !strings.HasPrefix(filepath.Base(env["PATH"]), "ork-ci-path-") {
		t.Errorf("PATH = %q, want one ork-ci-path- directory", env["PATH"])
	}
	if env["SYMLINK"] != "yes" || !strings.HasPrefix(env["TMPDIR"], callerTMP+string(os.PathSeparator)) {
		t.Errorf("child TMPDIR %q, symlink %s; want a symlink under %q", env["TMPDIR"], env["SYMLINK"], callerTMP)
	}
	if want := "PATH: CI-like (Go, git and system basics only)\nTMPDIR: symlink to a temporary directory\nTests: 2 passed, 0 failed\n"; stdout != want {
		t.Errorf("stdout = %q, want %q", stdout, want)
	}
	entries, err := os.ReadDir(callerTMP)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 0 {
		t.Errorf("temporary files remain: %v", entries)
	}
}
