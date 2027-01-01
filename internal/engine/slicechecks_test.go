// SPDX-License-Identifier: GPL-3.0-or-later

package engine

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/squalor-xyz/ork/internal/clitest"
	"github.com/squalor-xyz/ork/internal/runrec"
)

func checksSpec(body string) string {
	var spec map[string]any
	_ = json.Unmarshal([]byte(sliceJSON()), &spec)
	s := spec["slice"].(map[string]any)
	s["sections"] = append(s["sections"].([]any), map[string]string{"heading": "Check", "body": body})
	b, _ := json.Marshal(spec)
	return string(b)
}

func sliceChecksHarness(t *testing.T, body string) *harness {
	return sliceChecksHarnessRoots(t, body, nil)
}

// projectSlice answers the project root's read of the slice with body (S1206).
func projectSlice(body string) func(P string) clitest.Route {
	return func(P string) clitest.Route {
		return clitest.Route{Tool: "slicer", Args: []string{"show", item, "--json", "--lean", "--root", P}, Stdout: checksSpec(body)}
	}
}

// sliceChecksHarnessRoots is sliceChecksHarness with the project root's own read
// of the slice built by projectRoute (S1206). A nil projectRoute reads body there
// too.
func sliceChecksHarnessRoots(t *testing.T, body string, projectRoute func(P string) clitest.Route) *harness {
	t.Helper()
	h := newHarness(t, serialHarness, func(o *harnessOpts) {
		o.routesFor = func(P, W string) []clitest.Route {
			routes := []clitest.Route{}
			if projectRoute != nil {
				routes = append(routes, projectRoute(P))
			}
			return append(routes,
				clitest.Route{Tool: "slicer", Args: []string{"show"}, Prefix: true, Stdout: checksSpec(body)},
				// The round check of a subfolder project reads its folder in the worktree (S2076).
				clitest.Route{Tool: "slicer", Args: []string{"check", "--json", "--root", filepath.Join(W, "sub")}, Stdout: `{"ok":true,"stale_render":[],"stale_sync":[],"problems":[],"warnings":[]}`},
				clitest.Route{Tool: "git", Args: []string{"-C", W, "ls-files", "--cached", "--others", "--exclude-standard", "-z"}, Stdout: "go\u0000gofmt\u0000"},
				clitest.Route{Tool: "git", Args: []string{"-C", W, "rev-parse", "--show-toplevel"}, Stdout: W},
				clitest.Route{Tool: "git", Args: []string{"-C", W, "symbolic-ref", "--short", "HEAD"}, Stdout: item},
				clitest.Route{Tool: "git", Args: []string{"-C", W, "rev-parse", "--git-common-dir"}, Stdout: filepath.Join(P, ".git")},
				clitest.Route{Tool: "git", Args: []string{"-C", P, "rev-parse", "--git-common-dir"}, Stdout: filepath.Join(P, ".git")},
			)
		}
	})
	for _, name := range []string{"go", "gofmt"} {
		writeCheckTool(t, h.W, name, "printf '%s:%s:%s\\n' \"$PWD\" \"$GOOS\" \"$*\"")
	}
	t.Setenv("PATH", h.W+string(os.PathListSeparator)+os.Getenv("PATH"))
	return h
}

func writeCheckTool(t *testing.T, dir, name, body string) {
	t.Helper()
	p := filepath.Join(dir, name)
	writeFile(t, p, "#!/bin/sh\n"+body+"\n")
	if err := os.Chmod(p, 0o755); err != nil {
		t.Fatal(err)
	}
}

func TestSliceChecksRunBeforeGateWithEnvironmentAndEvidence(t *testing.T) {
	h := sliceChecksHarness(t, "- `go test -race ./pkg`\n- `GOOS=linux go vet ./pkg`\n- `gofmt -l .`")
	h.cfg.Lineup[RoleArchitect] = []runrec.LineupEntry{{Vendor: "claude", Model: "opus", Effort: "medium"}}
	for _, name := range []string{"go", "gofmt"} {
		writeCheckTool(t, h.W, name, fmt.Sprintf("[ -f '%s' ] || exit 9\nprintf '%%s:%%s:%%s\\n' \"$PWD\" \"$GOOS\" \"$*\"", filepath.Join(h.W, "architect-reviewed")))
	}
	h.runner.script = func(req Request, n int) (Result, error) {
		if req.Role == RoleArchitect {
			writeFile(t, filepath.Join(h.W, "architect-reviewed"), "reviewed\n")
			return Result{Exit: ExitOK, Report: "No blockers.\n\n## Owner needed\n\nnone\n"}, nil
		}
		return Result{}, nil
	}
	e := h.start()
	rec := requireState(t, e, runrec.StateAwaitingApproval)
	for _, command := range []string{"go test -race ./pkg", "GOOS=linux go vet ./pkg", "gofmt -l ."} {
		found := false
		for _, row := range rec.Checks {
			if row.Command != command {
				continue
			}
			if !row.Slice || !row.OK || row.Exit != 0 {
				t.Fatalf("successful slice row status: %+v", row)
			}
			b, err := os.ReadFile(filepath.Join(e.run.Dir(), row.Log))
			want := h.W + "::" + command
			if strings.HasPrefix(command, "GOOS=") {
				want = h.W + ":linux:go vet ./pkg"
			}
			// The fake prints argv without the executable.
			want = strings.ReplaceAll(strings.ReplaceAll(want, ":go ", ":"), ":gofmt ", ":")
			if err != nil || !strings.Contains(string(b), want) {
				t.Fatalf("%s log = %q, %v; want %q", command, b, err, want)
			}
			for _, req := range h.runner.requests() {
				if req.Role == RoleGate && !strings.Contains(req.Brief, fmt.Sprintf("Command: %s\nCheck log: %s\nExit status: 0", command, row.Log)) {
					t.Fatalf("gate missing row evidence: %s", command)
				}
			}
			found = true
		}
		if !found {
			t.Errorf("missing slice check row: %s", command)
		}
	}
}

func TestSliceChecksFailuresReachFixBrief(t *testing.T) {
	for _, tc := range []struct{ name, command, body string }{
		{"exit", "go test ./pkg", "echo broken-row; exit 7"},
		{"output", "gofmt -l .", "echo unformatted.go"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			entry := "- `" + tc.command + "`"
			if tc.name == "output" {
				entry += " must print nothing."
			}
			h := sliceChecksHarness(t, entry)
			writeCheckTool(t, h.W, strings.Fields(tc.command)[0], tc.body)
			h.runner.script = func(req Request, n int) (Result, error) {
				if req.Role == RoleImplementer && req.Round == 2 {
					want := "broken-row"
					if tc.name == "output" {
						want = "unformatted.go"
					}
					if !strings.Contains(req.Brief, want) || !strings.Contains(req.Brief, tc.command) {
						t.Errorf("fix brief missing row failure %s", want)
					}
					writeCheckTool(t, h.W, strings.Fields(tc.command)[0], "exit 0")
				}
				return Result{}, nil
			}
			e := h.start()
			if rec := requireState(t, e, runrec.StateAwaitingApproval); rec.Round != 2 {
				t.Fatalf("failed slice row did not send a fix round: %d", rec.Round)
			}
			if tc.name == "exit" {
				for _, row := range e.Snapshot().Checks {
					if row.Command == tc.command && row.Round == 1 && row.Exit != 7 {
						t.Fatalf("failure exit = %d, want 7", row.Exit)
					}
				}
			}
		})
	}
}

func TestSliceChecksRecordUnsupportedCommands(t *testing.T) {
	// A chain with a part ork would not run stays one orchestrator row (S406).
	// The outside dir is `/`: a cited path that does not exist fails the launch
	// (adj 1029), and `/` is never granted.
	commands := []string{"go test ./pkg | cat", "go test ./pkg && go -C / test ./pkg", "go -C / test ./pkg", "gofmt ./../../outside", "go test dir/../../other"}
	body := ""
	for _, cmd := range commands {
		body += "- `" + cmd + "`\n"
	}
	h := sliceChecksHarness(t, body+"- HUMAN CHECK: `go test ./human`\n- [AFTER LAND] `go test ./later`")
	trace := filepath.Join(t.TempDir(), "unsupported-output")
	t.Setenv("UNSUPPORTED_TRACE", trace)
	for _, tool := range []string{"go", "gofmt"} {
		writeCheckTool(t, h.W, tool, "printf '%s\\n' \"$*\" >> \"$UNSUPPORTED_TRACE\"")
	}
	e := h.start()
	requireState(t, e, runrec.StateAwaitingApproval)
	for _, cmd := range commands {
		found := false
		for _, row := range e.Snapshot().Checks {
			if row.Command == cmd {
				b, err := os.ReadFile(filepath.Join(e.run.Dir(), row.Log))
				if err != nil || row.NotRun != "not run by ork: orchestrator" || !strings.Contains(string(b), row.NotRun) {
					t.Errorf("unsupported row ran or lost its log: %+v %q %v", row, b, err)
				}
				for _, req := range h.runner.requests() {
					if req.Role == RoleGate {
						_, evidence, _ := strings.Cut(req.Brief, "## Ork slice check results\n\n")
						if !strings.Contains(evidence, fmt.Sprintf("Command: %s\nCheck log: %s\nExit status: not run by ork: orchestrator", cmd, row.Log)) {
							t.Errorf("gate missing orchestrator row: %s", cmd)
						}
					}
				}
				found = true
			}
		}
		if !found {
			t.Errorf("missing unsupported row: %s", cmd)
		}
	}
	for _, row := range e.Snapshot().Checks {
		if strings.Contains(row.Command, "./human") || strings.Contains(row.Command, "./later") {
			t.Errorf("deferred human/landing row was run: %s", row.Command)
		}
	}
	if b, err := os.ReadFile(trace); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("unsupported tool executed: %q, %v", b, err)
	}
}

// S406 (adj 454): a plain && chain is run as its parts, in order. The first
// failure stops the chain; the rest are recorded as not run.
func TestSliceChecksRunAnAndChain(t *testing.T) {
	h := sliceChecksHarness(t, "- `true && false && true`")
	e, err := New(context.Background(), h.deps, h.cfg)
	if err != nil {
		t.Fatal(err)
	}
	run, paused, err := e.runSliceChecks(context.Background(), e.Snapshot(), runrec.StateGate, "slice-checks", false)
	if err != nil || paused {
		t.Fatalf("runSliceChecks: paused=%v err=%v", paused, err)
	}
	if run.ok {
		t.Error("a chain with a failed part must fail the check")
	}
	var rows []runrec.CheckRecord
	for _, c := range e.Snapshot().Checks {
		if c.Slice {
			rows = append(rows, c)
		}
	}
	if len(rows) != 3 {
		t.Fatalf("got %d check records, want 3 (one per part): %+v", len(rows), rows)
	}
	for i, command := range []string{"true", "false", "true"} {
		if rows[i].Command != command {
			t.Errorf("row %d command = %q, want %q", i, rows[i].Command, command)
		}
	}
	if !rows[0].OK || rows[0].Exit != 0 || rows[0].NotRun != "" {
		t.Errorf("first part = %+v, want OK", rows[0])
	}
	if rows[1].OK || rows[1].Exit != 1 || rows[1].NotRun != "" {
		t.Errorf("second part = %+v, want failed with exit 1", rows[1])
	}
	if rows[2].OK || rows[2].NotRun != "not run by ork: an earlier part of the chain failed" {
		t.Errorf("third part = %+v, want NotRun after an earlier failure", rows[2])
	}
	if b, err := os.ReadFile(filepath.Join(e.run.Dir(), rows[2].Log)); err != nil || !strings.Contains(string(b), rows[2].NotRun) {
		t.Errorf("third part log = %q, %v", b, err)
	}
	if run.log != rows[1].Log {
		t.Errorf("failed check log = %q, want the failed part's log %q", run.log, rows[1].Log)
	}
}

// S406 review: "must print nothing" on a chain line binds every part, as it does
// for a shell run of the whole line: output from the first part fails the line.
func TestSliceChecksChainMustPrintNothingBindsEveryPart(t *testing.T) {
	h := sliceChecksHarness(t, "- `echo x && true` must print nothing.")
	e, err := New(context.Background(), h.deps, h.cfg)
	if err != nil {
		t.Fatal(err)
	}
	run, paused, err := e.runSliceChecks(context.Background(), e.Snapshot(), runrec.StateGate, "slice-checks", false)
	if err != nil || paused {
		t.Fatalf("runSliceChecks: paused=%v err=%v", paused, err)
	}
	if run.ok {
		t.Error("output from the first part of a must-print-nothing chain must fail the check")
	}
	var rows []runrec.CheckRecord
	for _, c := range e.Snapshot().Checks {
		if c.Slice {
			rows = append(rows, c)
		}
	}
	if len(rows) != 2 {
		t.Fatalf("got %d check records, want 2: %+v", len(rows), rows)
	}
	if rows[0].Command != "echo x" || rows[0].OK || rows[0].NotRun != "" {
		t.Errorf("first part = %+v, want red from its output", rows[0])
	}
	if b, err := os.ReadFile(filepath.Join(e.run.Dir(), rows[0].Log)); err != nil || !strings.Contains(string(b), "check must print nothing") {
		t.Errorf("first part log = %q, %v", b, err)
	}
	if rows[1].Command != "true" || rows[1].OK || rows[1].NotRun != notRunChainFailed {
		t.Errorf("second part = %+v, want not run after the red first part", rows[1])
	}
}

// printsNothingRow runs the Check body with a fake tool that runs script, and
// returns the one slice check row it records and that row's log (S419).
func printsNothingRow(t *testing.T, body, tool, script string) (runrec.CheckRecord, string) {
	t.Helper()
	h := sliceChecksHarness(t, body)
	writeCheckTool(t, h.W, tool, script)
	e, err := New(context.Background(), h.deps, h.cfg)
	if err != nil {
		t.Fatal(err)
	}
	if _, paused, err := e.runSliceChecks(context.Background(), e.Snapshot(), runrec.StateGate, "slice-checks", false); err != nil || paused {
		t.Fatalf("runSliceChecks: paused=%v err=%v", paused, err)
	}
	var rows []runrec.CheckRecord
	for _, c := range e.Snapshot().Checks {
		if c.Slice {
			rows = append(rows, c)
		}
	}
	if len(rows) != 1 {
		t.Fatalf("got %d check records, want 1: %+v", len(rows), rows)
	}
	b, err := os.ReadFile(filepath.Join(e.run.Dir(), rows[0].Log))
	if err != nil {
		t.Fatal(err)
	}
	return rows[0], string(b)
}

// S419 (adj 468): a "prints nothing" rg that finds nothing exits 1 and passes.
// S1315 (checks.expected-exit, adj 980): a line that says its command exits 1
// is green on exit 1, the S1309 absence check.
func TestPrintsNothingRgNoMatchPasses(t *testing.T) {
	for _, tc := range []struct{ name, body string }{
		{"TestPrintsNothingRgNoMatchPasses", "- `rg -n ZZZ docs` prints nothing."},
		{"TestCheckExpectedExit1Passes", "- `rg -n ZZZ docs` exits 1 (no match)."},
	} {
		t.Run(tc.name, func(t *testing.T) {
			row, log := printsNothingRow(t, tc.body, "rg", "exit 1")
			if !row.OK || row.Exit != 1 || row.NotRun != "" {
				t.Errorf("row = %+v, want OK on the no-match exit 1\n%s", row, log)
			}
		})
	}
}

// The expected-exit forms are red on an exit that breaks the line (S1315).
func TestPrintsNothingRgMatchFails(t *testing.T) {
	for _, tc := range []struct{ name, body, tool, script, want string }{
		{"TestPrintsNothingRgMatchFails", "- `rg -n ZZZ docs` prints nothing.", "rg", "echo docs/a.md:1:ZZZ", "check must print nothing"},
		{"TestCheckExpectedExit1FailsOnExit0", "- `rg -n ZZZ docs` exits 1 (no match).", "rg", "echo docs/a.md:1:ZZZ", "check expects exit 1"},
		{"TestCheckExpectedNonzeroFailsOnExit0", "- `gofmt -l .` exits nonzero.", "gofmt", "true", "check expects a nonzero exit"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			row, log := printsNothingRow(t, tc.body, tc.tool, tc.script)
			if row.OK || !strings.Contains(log, tc.want) {
				t.Errorf("row = %+v, want red with the %q line\n%s", row, tc.want, log)
			}
		})
	}
}

func TestPrintsNothingRgErrorFails(t *testing.T) {
	for _, tc := range []struct {
		name, body, tool, script string
		exit                     int
	}{
		{"TestPrintsNothingRgErrorFails", "- `rg -n ZZZ docs` prints nothing.", "rg", "exit 2", 2},
		{"TestPrintsNothingOtherCommandExit1Fails", "- `gofmt -l .` prints nothing.", "gofmt", "exit 1", 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			row, log := printsNothingRow(t, tc.body, tc.tool, tc.script)
			if row.OK || row.Exit != tc.exit || !strings.Contains(log, fmt.Sprintf("exit %d", tc.exit)) {
				t.Errorf("row = %+v, want red naming exit %d\n%s", row, tc.exit, log)
			}
		})
	}
}

// S1481: go test exits 0 when -run selects nothing, so ork looks for a
// "=== RUN" line that matches every level of the pattern.
func TestGoTestRunNoMatchFails(t *testing.T) {
	for _, tc := range []struct{ name, body, script, pattern string }{
		{"TestGoTestRunNoMatchingSubtestFails", "- `go test -count=1 -run TestParity/merge ./parity`",
			"echo '=== RUN   TestParity'\necho '=== RUN   TestParity/split'\necho '--- PASS: TestParity (0.00s)'\necho 'ok  x/parity 0.01s'", "TestParity/merge"},
		{"TestGoTestRunNoTopLevelTestFails", "- `go test -run TestMissing ./x`",
			"echo 'testing: warning: no tests to run'\necho 'ok  x 0.01s [no tests to run]'", "TestMissing"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			row, log := printsNothingRow(t, tc.body, "go", tc.script)
			if row.OK || row.NotRun != "" || !strings.Contains(log, "check ran no test that matches -run "+tc.pattern+"\n") {
				t.Errorf("row = %+v, want red naming the pattern\n%s", row, log)
			}
		})
	}
}

// A guard against a false red: a matching subtest keeps the row green.
//
// ork:passes-on-base
func TestGoTestRunMatchingSubtestPasses(t *testing.T) {
	row, log := printsNothingRow(t, "- `go test -count=1 -run TestParity/merge ./parity`", "go",
		"echo '=== RUN   TestParity'\necho '=== RUN   TestParity/merge_two'")
	if !row.OK || row.NotRun != "" || strings.Contains(log, "check ran no test") {
		t.Errorf("row = %+v, want OK\n%s", row, log)
	}
}

func TestGoTestRunAddsVerbose(t *testing.T) {
	for _, tc := range []struct{ name, line, args string }{
		{"added", "go -C DIR test -count=1 -run TestA ./x", " test -v -count=1 -run TestA ./x"},
		{"kept", "go -C DIR test -v -count=1 -run TestA ./x", " test -v -count=1 -run TestA ./x"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// The harness picks the worktree, so the fake's ARGS line is the
			// only place that shows where DIR went.
			h := sliceChecksHarness(t, "- `"+tc.line+"`")
			writeCheckTool(t, h.W, "go", "echo \"ARGS $*\"\necho '=== RUN   TestA'")
			e, rows := runSliceCheckRows(t, h)
			if len(rows) != 1 {
				t.Fatalf("got %d rows, want 1: %+v", len(rows), rows)
			}
			if want := strings.Replace(tc.line, "DIR", h.W, 1); rows[0].Command != want || !rows[0].OK {
				t.Errorf("row = %+v, want OK with command %q as written", rows[0], want)
			}
			b, err := os.ReadFile(filepath.Join(e.run.Dir(), rows[0].Log))
			if want := "ARGS -C " + h.W + tc.args + "\n"; err != nil || !strings.Contains(string(b), want) {
				t.Errorf("log = %q, %v; want it to hold %q", b, err, want)
			}
		})
	}
}

// A go test that fails keeps its own failure: ork judges the pattern only after
// exit 0.
//
// ork:passes-on-base
func TestGoTestRunFailedRowKeepsItsError(t *testing.T) {
	row, log := printsNothingRow(t, "- `go test -run TestA ./x`", "go", "echo 'FAIL x [build failed]'\nexit 1")
	if row.OK || row.Exit != 1 || strings.Contains(log, "check ran no test") {
		t.Errorf("row = %+v, want red from exit 1 alone\n%s", row, log)
	}
}

// S1481: a part of an && chain is judged as its own go test row.
func TestGoTestRunInChainIsJudged(t *testing.T) {
	h := sliceChecksHarness(t, "- `go test -run TestMissing ./x && true`")
	_, rows := runSliceCheckRows(t, h)
	if len(rows) != 2 || rows[0].OK || rows[1].NotRun != notRunChainFailed {
		t.Errorf("rows = %+v, want a red first part and the second not run", rows)
	}
}

// S1481: only a row that expects exit 0 is rewritten and judged.
func TestGoTestRunRowGate(t *testing.T) {
	const line = "go test -run X ./a"
	for _, tc := range []struct {
		name    string
		command sliceCheckCommand
		pattern string
	}{
		{"exit 0", sliceCheckCommand{command: line}, "X"},
		{"prints nothing", sliceCheckCommand{command: line, empty: true}, ""},
		{"exits nonzero", sliceCheckCommand{command: line, nonzero: true}, ""},
		{"exits 1", sliceCheckCommand{command: line, exit: 1}, ""},
	} {
		w := t.TempDir()
		row := plainCheckRow(tc.command, w, w)
		want := line
		if tc.pattern != "" {
			want = "go test -v -run X ./a"
		}
		if got := strings.Join(row.argv, " "); row.runPattern != tc.pattern || got != want || row.command != line {
			t.Errorf("%s: runPattern = %q, argv = %q, command = %q; want %q and %q", tc.name, row.runPattern, got, row.command, tc.pattern, want)
		}
	}
}

// S1685: checkStage reads a relative path word from the folder the row runs in
// and requires the result to stay inside the worktree.
func TestCheckStageJudgesPathsFromTheRowFolder(t *testing.T) {
	w := t.TempDir()
	sub := filepath.Join(w, "sub")
	outside := filepath.Join(filepath.Dir(w), "outside.txt")
	const refused = "not run by ork: orchestrator"
	for _, tc := range []struct {
		name    string
		command string
		dir     string
		notRun  string
	}{
		{"one level up inside the worktree", "cat ../shared/x.txt", sub, ""},
		{"two levels up outside the worktree", "cat ../../outside.txt", sub, refused},
		{"absolute path outside the worktree", "cat " + outside, sub, refused},
		{"one level up from the worktree root", "cat ../x", w, refused},
		{"relative path below the row folder", "cat y.txt", sub, ""},
	} {
		if got := checkStage(tc.command, w, tc.dir).notRun; got != tc.notRun {
			t.Errorf("%s: notRun = %q, want %q", tc.name, got, tc.notRun)
		}
	}
}

// S1206 (adj 1309): a go run of a package in the worktree may take a cited path
// outside it. Every other row with an outside word stays not run.
func TestCheckStageAdmitsGoRunCitedPaths(t *testing.T) {
	const worktree, ref, refused = "/p/.worktrees/S04", "/ref/tree", "not run by ork: orchestrator"
	const drift = "go run ./parity/drift --py-src " + ref
	for _, tc := range []struct {
		name, command string
		cited         []string
		notRun        string
	}{
		{"the flag takes the path", drift, []string{ref}, ""},
		{"the equals form", "go run ./parity/drift --py-src=" + ref, []string{ref}, ""},
		{"a path below the cited directory", "go run ./parity/drift --py-src " + ref + "/sub", []string{ref}, ""},
		{"go -C names the worktree", "go -C " + worktree + " run ./parity/drift --py-src " + ref, []string{ref}, ""},
		{"no cited paths", drift, nil, refused},
		{"an outside path that is not cited", "go run ./parity/drift --py-src /other", []string{ref}, refused},
		{"a ../ argument that leaves the worktree", "go run ./parity/drift --py-src ../../../ref/tree", []string{ref}, refused},
		{"a package outside the worktree", "go run " + ref + "/parity/drift --py-src " + ref, []string{ref}, refused},
		{"a .go file as the package word", "go run ./main.go " + ref + "/x.go", []string{ref}, refused},
		{"a flag between run and the package", "go run -exec true ./parity/drift --py-src " + ref, []string{ref}, refused},
		{"a package word with @", "go run ./parity/drift@v1 --py-src " + ref, []string{ref}, refused},
		{"an env word with the path", "PY_SRC=" + ref + " go run ./parity/drift --py-src " + ref, []string{ref}, refused},
		{"cat", "cat " + ref, []string{ref}, refused},
		{"rm", "rm " + ref, []string{ref}, refused},
		{"go test", "go test ./x " + ref, []string{ref}, refused},
		{"a pipeline that holds the drift command", drift + " | cat", []string{ref}, refused},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := checkStage(tc.command, worktree, worktree, tc.cited...).notRun; got != tc.notRun {
				t.Errorf("notRun = %q, want %q", got, tc.notRun)
			}
		})
	}
	// From a subfolder, -C .. is the worktree, but ../z from there is not in it.
	if got := checkStage("go -C .. run ../z --py-src "+ref, worktree, worktree+"/sub", ref).notRun; got != refused {
		t.Errorf("from a subfolder: notRun = %q, want %q", got, refused)
	}
	// Each part of an && chain is judged with the cited paths.
	if rows := checkRows(sliceCheckCommand{command: drift + " && go vet ./x"}, worktree, worktree, 1, ref); len(rows) != 2 || rows[0].notRun != "" || rows[1].notRun != "" {
		t.Errorf("chain rows = %+v, want two rows that run", rows)
	}
}

func TestGoTestRunPattern(t *testing.T) {
	for _, tc := range []struct{ line, pattern, out string }{
		{"go test -run X ./a", "X", "go test -v -run X ./a"},
		{"go test -run=X ./a", "X", "go test -v -run=X ./a"},
		{"go test -test.run=X ./a", "X", "go test -v -test.run=X ./a"},
		{"go test -test.run X ./a", "X", "go test -v -test.run X ./a"},
		{"go -C D test -run A/B", "A/B", "go -C D test -v -run A/B"},
		{"go test -run X -run=Y ./a", "Y", "go test -v -run X -run=Y ./a"},
		{"go test -run X -v ./a", "X", "go test -run X -v ./a"},
		{"go test -run X -test.v ./a", "X", "go test -run X -test.v ./a"},
		{"go test -run X -v=true ./a", "X", "go test -run X -v=true ./a"},
		{"go test -run X -test.v=true ./a", "X", "go test -run X -test.v=true ./a"},
		{"go vet -run X", "", ""},
		{"gotool test -run X", "", ""},
		{"go test ./a", "", ""},
		{"go test ./a -run", "", ""},
		{"go test -run ^$ ./a", "", ""},
		{"go test -json -run X ./a", "", ""},
		{"go test -run X -test.json ./a", "", ""},
		{"go", "", ""},
	} {
		pattern, out, ok := goTestRunPattern(strings.Fields(tc.line))
		if ok != (tc.pattern != "") || ok && (pattern != tc.pattern || strings.Join(out, " ") != tc.out) {
			t.Errorf("%q: pattern = %q, out = %q, ok = %v; want %q and %q", tc.line, pattern, out, ok, tc.pattern, tc.out)
		}
	}
}

func TestGoTestRunMatched(t *testing.T) {
	for _, tc := range []struct {
		pattern, output string
		want            bool
	}{
		{"A/b", "=== RUN   TestA/abc\n", true},
		{"A/b", "=== RUN   TestA\n", false},
		{"A/b", "=== RUN   TestA\n=== RUN   TestA/abc\n", true},
		{"TestA|TestB", "=== RUN   TestB\n", true},
		{"Test(A|B)/c", "=== RUN   TestB/c1\n", true},
		{"Test(A|B)/c", "=== RUN   TestC/c1\n", false},
		{"TestA[/]x/c", "=== RUN   TestA/c\n", false},
		{"A/b/c", "=== RUN   TestA/b\n", false},
		{"A/b/c", "=== RUN   TestA/b/c\n", true},
		{"A", "--- PASS: TestA (0.00s)\n    x_test.go:1: === RUN   TestA\n", false},
		{"A/(", "ok  x 0.01s\n", true},
		// As testing.splitRegexp: a "|" outside brackets separates whole
		// alternatives, each with its own levels, and a space is "_".
		{"TestA/x|TestB/y", "=== RUN   TestB/y\n", true},
		{"TestA/x|TestB/y", "=== RUN   TestB/x\n", false},
		{"TestA/two words", "=== RUN   TestA/two_words\n", true},
		// A closed or unmatched bracket ends its group, a "(" in a class opens
		// none, an escaped "|" splits nothing, and a bad first level counts.
		{"Test[AB]/c", "=== RUN   TestB/c\n", true},
		{"TestA]?/c", "=== RUN   TestA/c\n", true},
		{"Test[(]?A/c", "=== RUN   TestA/c\n", true},
		{`TestA\|TestB`, "=== RUN   TestB\n", false},
		{"*/b", "ok  x 0.01s\n", true},
	} {
		if got := goTestRunMatched(tc.pattern, tc.output); got != tc.want {
			t.Errorf("goTestRunMatched(%q, %q) = %v, want %v", tc.pattern, tc.output, got, tc.want)
		}
	}
}

// Rows S1481 does not judge: another expected exit, no output, and -json.
//
// ork:passes-on-base
func TestGoTestRunLeftAlone(t *testing.T) {
	for _, tc := range []struct {
		name, entry, script string
		logged              bool
	}{
		{"exits 1", "- `go test -run TestNone ./x` exits 1.", "echo \"ARGS $*\"\nexit 1", true},
		{"prints nothing", "- `go test -run TestNone ./x` prints nothing.", "exit 0", false},
		{"json", "- `go test -json -run TestNone ./x`", "echo \"ARGS $*\"", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			row, log := printsNothingRow(t, tc.entry, "go", tc.script)
			if !row.OK || row.NotRun != "" {
				t.Errorf("row = %+v, want OK\n%s", row, log)
			}
			if tc.logged && (!strings.Contains(log, "ARGS test ") || strings.Contains(log, " -v ")) {
				t.Errorf("want the args as written, with no -v\n%s", log)
			}
		})
	}
}

// S1315 (checks.expected-exit, adj 980): only the words right after a command's
// closing backtick set the exit the line expects.
func TestCheckExpectedExitWording(t *testing.T) {
	for _, tc := range []struct {
		entry   string
		exit    int
		nonzero bool
	}{
		{"- `rg -n A f` exits 1 (no match).", 1, false},
		{"- `rg -n A f` Exits 2.", 2, false},
		{"- `rg -n A f` exits nonzero.", 0, true},
		{"- `rg -n A f` exits non-zero.", 0, true},
		{"- `go test ./...` exits 0.", 0, false},
		{"- `go test -run TestHeld ./internal/cli`; it checks that ork run exits 1 when held.", 0, false},
	} {
		got := sliceCheckCommands(checksSpec(tc.entry))
		if len(got) != 1 || got[0].exit != tc.exit || got[0].nonzero != tc.nonzero {
			t.Errorf("%q: commands = %+v, want exit %d nonzero %v", tc.entry, got, tc.exit, tc.nonzero)
		}
	}
}

// TestCheckExpectedExitWrongCodeFails guards that an expected exit 1 does not
// turn every nonzero exit green.
// ork:passes-on-base
func TestCheckExpectedExitWrongCodeFails(t *testing.T) {
	row, log := printsNothingRow(t, "- `rg -n ZZZ docs` exits 1 (no match).", "rg", "exit 2")
	if row.OK || row.Exit != 2 {
		t.Errorf("row = %+v, want red on exit 2\n%s", row, log)
	}
}

func TestCheckExpectedNonzeroPasses(t *testing.T) {
	row, log := printsNothingRow(t, "- `gofmt -l .` exits nonzero.", "gofmt", "echo bad; exit 3")
	if !row.OK || row.Exit != 3 {
		t.Errorf("row = %+v, want OK on a nonzero exit\n%s", row, log)
	}
}

// TestCheckExpectedNonzeroTimeoutFails guards that a timed-out command is red
// even on a line that expects a nonzero exit (S1315, step 5).
// ork:passes-on-base
func TestCheckExpectedNonzeroTimeoutFails(t *testing.T) {
	// The deadline is set at base; the command would start 11 minutes later,
	// past the 10 minute timeout.
	base := time.Date(2026, 12, 5, 12, 0, 0, 0, time.UTC)
	calls := 0
	saved := sliceCheckNow
	sliceCheckNow = func() time.Time {
		calls++
		if calls <= 1 {
			return base
		}
		return base.Add(11 * time.Minute)
	}
	t.Cleanup(func() { sliceCheckNow = saved })
	row, log := printsNothingRow(t, "- `gofmt -l .` exits nonzero.", "gofmt", "exit 3")
	if row.OK || row.Exit != -1 || !strings.Contains(log, "timed out after") {
		t.Errorf("row = %+v, want red on a timeout\n%s", row, log)
	}
}

// TestCheckExpectedExitChainPartsExit0 guards that a chain's parts keep the
// exit-0 rule when the line says "exits 1" (S1315, step 4).
// ork:passes-on-base
func TestCheckExpectedExitChainPartsExit0(t *testing.T) {
	h := sliceChecksHarness(t, "- `false && true` exits 1.")
	e, err := New(context.Background(), h.deps, h.cfg)
	if err != nil {
		t.Fatal(err)
	}
	if _, paused, err := e.runSliceChecks(context.Background(), e.Snapshot(), runrec.StateGate, "slice-checks", false); err != nil || paused {
		t.Fatalf("runSliceChecks: paused=%v err=%v", paused, err)
	}
	rows := sliceCheckRows(e)
	if len(rows) != 2 || rows[0].Command != "false" || rows[0].OK || rows[0].Exit != 1 {
		t.Errorf("rows = %+v, want the first part red on exit 1", rows)
	}
}

// flakyCheck makes the slice's `go test ./pkg` row a fake that counts its runs
// in a file outside the worktree and is green only while a flag file outside
// the worktree exists. Neither file is part of the product fingerprint, so a
// flake is the same product with a different result (S545).
func flakyCheck(t *testing.T, h *harness) (runs func() int, setGreen func(bool)) {
	t.Helper()
	dir := t.TempDir()
	trace, flag := filepath.Join(dir, "runs"), filepath.Join(dir, "green")
	writeCheckTool(t, h.W, "go", "echo run >> '"+trace+"'\n[ -f '"+flag+"' ]")
	runs = func() int {
		b, err := os.ReadFile(trace)
		if errors.Is(err, os.ErrNotExist) {
			return 0
		}
		if err != nil {
			t.Fatal(err)
		}
		return strings.Count(string(b), "run\n")
	}
	setGreen = func(on bool) {
		if on {
			writeFile(t, flag, "green\n")
		} else if err := os.Remove(flag); err != nil && !errors.Is(err, os.ErrNotExist) {
			t.Fatal(err)
		}
	}
	return runs, setGreen
}

// sliceCheckRows are the slice check rows the record holds.
func sliceCheckRows(e *Engine) []runrec.CheckRecord {
	var rows []runrec.CheckRecord
	for _, c := range e.Snapshot().Checks {
		if c.Slice {
			rows = append(rows, c)
		}
	}
	return rows
}

// S545 (adj checks.red-evidence-retry): ork retry reruns a red slice check
// whose product and Check text are unchanged, so a flake cannot pin a run.
func TestSliceChecksRetryRerunsARedBatch(t *testing.T) {
	h := sliceChecksHarness(t, "- `go test ./pkg`")
	runs, setGreen := flakyCheck(t, h)
	e := h.start()
	rec := requireState(t, e, runrec.StatePaused)
	if rec.Pending == nil || rec.Pending.Kind != runrec.PendingRounds {
		t.Fatalf("pending %+v, want a rounds pause", rec.Pending)
	}
	if got := runs(); got != 1 {
		t.Fatalf("check ran %d times before the retry, want 1 (the red batch is reused until the retry)", got)
	}
	setGreen(true) // the flake is gone; the product did not change
	if err := e.RetryWith(context.Background(), RetryOptions{Rounds: 1}); err != nil {
		t.Fatal(err)
	}
	requireState(t, e, runrec.StateAwaitingApproval)
	if got := runs(); got != 2 {
		t.Errorf("check ran %d times, want 2: the retry must rerun the red batch", got)
	}
	rows := sliceCheckRows(e)
	if len(rows) == 0 || !rows[len(rows)-1].OK {
		t.Errorf("last slice row = %+v, want the green rerun", rows)
	}
}

// A retry reruns red only: a green batch with the same product and Check text
// stays cached, and the retry mark is spent by the check that sees it (S545).
func TestSliceChecksRetryKeepsAGreenBatchCached(t *testing.T) {
	h := sliceChecksHarness(t, "- `go test ./pkg`")
	runs, setGreen := flakyCheck(t, h)
	setGreen(true)
	e, err := New(context.Background(), h.deps, h.cfg)
	if err != nil {
		t.Fatal(err)
	}
	call := func() checkRun {
		t.Helper()
		run, paused, err := e.runSliceChecks(context.Background(), e.Snapshot(), runrec.StateGate, "slice-checks", false)
		if err != nil || paused {
			t.Fatalf("runSliceChecks: paused=%v err=%v", paused, err)
		}
		return run
	}
	if !call().ok || runs() != 1 {
		t.Fatalf("first check: runs=%d, want 1 green run", runs())
	}
	if err := e.run.Update(func(r *runrec.Record) { r.RecheckSlice = true }); err != nil {
		t.Fatal(err)
	}
	if !call().ok || runs() != 1 {
		t.Errorf("green batch after a retry: runs=%d, want it reused (1)", runs())
	}
	if e.Snapshot().RecheckSlice {
		t.Error("retry mark still set after a green batch was reused")
	}
}

// Without a retry the red batch is still reused (adj 468's cache), and a retry
// mark is spent by the rerun it causes, so the next unchanged round reuses the
// new red again (S545).
func TestSliceChecksRedBatchReusedUntilARetry(t *testing.T) {
	h := sliceChecksHarness(t, "- `go test ./pkg`")
	runs, _ := flakyCheck(t, h)
	e, err := New(context.Background(), h.deps, h.cfg)
	if err != nil {
		t.Fatal(err)
	}
	call := func() checkRun {
		t.Helper()
		run, paused, err := e.runSliceChecks(context.Background(), e.Snapshot(), runrec.StateGate, "slice-checks", false)
		if err != nil || paused {
			t.Fatalf("runSliceChecks: paused=%v err=%v", paused, err)
		}
		return run
	}
	if first := call(); first.ok || runs() != 1 {
		t.Fatalf("first check: ok=%v runs=%d, want one red run", first.ok, runs())
	}
	if again := call(); again.ok || runs() != 1 || !strings.Contains(again.failure, "remains red") {
		t.Fatalf("second check: ok=%v runs=%d failure=%q, want the red batch reused", again.ok, runs(), again.failure)
	}
	if err := e.run.Update(func(r *runrec.Record) { r.RecheckSlice = true }); err != nil {
		t.Fatal(err)
	}
	if third := call(); third.ok || runs() != 2 {
		t.Fatalf("after a retry: ok=%v runs=%d, want a rerun (2) that is red again", third.ok, runs())
	}
	if e.Snapshot().RecheckSlice {
		t.Error("retry mark still set after the rerun")
	}
	if call(); runs() != 2 {
		t.Errorf("runs=%d, want the new red reused until the next retry", runs())
	}
}

// checkToolRuns counts the runs the fake check tool logged in trace.
func checkToolRuns(t *testing.T, trace string) int {
	t.Helper()
	b, err := os.ReadFile(trace)
	if errors.Is(err, os.ErrNotExist) {
		return 0
	}
	if err != nil {
		t.Fatal(err)
	}
	return strings.Count(string(b), "run\n")
}

// S1734: a landing slice row that is red and did not time out runs once more,
// and the second run decides the row. A row red twice still blocks the landing,
// and a green row is not run again. The fake writes a flag outside the worktree
// on its first run, so a second run sees it.
func TestSliceChecksLandRerunsARedRowOnce(t *testing.T) {
	for _, tc := range []struct {
		name          string
		first, second int // exit codes of the first and the second run
		flaky         bool
	}{
		{"red then green", 1, 0, true},
		{"red twice", 1, 1, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := sliceChecksHarness(t, "- `go test ./pkg`")
			dir := t.TempDir()
			trace, flag := filepath.Join(dir, "runs"), filepath.Join(dir, "flag")
			writeCheckTool(t, h.W, "go", fmt.Sprintf("echo run >> '%s'\nif [ -f '%s' ]; then echo second output; exit %d; fi\n: > '%s'\necho first output\nexit %d", trace, flag, tc.second, flag, tc.first))
			e, err := New(context.Background(), h.deps, h.cfg)
			if err != nil {
				t.Fatal(err)
			}
			run, paused, err := e.runSliceChecks(context.Background(), e.Snapshot(), runrec.StateLand, "land-slice-checks", true)
			if err != nil || paused {
				t.Fatalf("runSliceChecks: paused=%v err=%v", paused, err)
			}
			if got := checkToolRuns(t, trace); got != 2 {
				t.Errorf("check ran %d times, want 2: a red landing row runs once more", got)
			}
			rows := sliceCheckRows(e)
			if len(rows) != 1 {
				t.Fatalf("slice rows = %+v, want one", rows)
			}
			row := rows[0]
			wantOK := tc.second == 0
			if run.ok != wantOK || row.OK != wantOK || row.Exit != tc.second || row.Attempts != 2 || row.Flaky != tc.flaky {
				t.Errorf("batch ok=%v row = %+v, want ok=%v, exit %d, attempts 2 and flaky=%v", run.ok, row, wantOK, tc.second, tc.flaky)
			}
			b, err := os.ReadFile(filepath.Join(e.run.Dir(), row.Log))
			if err != nil {
				t.Fatal(err)
			}
			first, mark, second := strings.Index(string(b), "first output"), strings.Index(string(b), "$ go test ./pkg"+rerunMarker+"\n"), strings.Index(string(b), "second output")
			if first < 0 || mark < first || second < mark {
				t.Errorf("row log = %q, want the first run, the rerun heading, then the second run", b)
			}
		})
	}
}

// ork:passes-on-base
// S1734: a green landing row is run once, as before.
func TestSliceChecksLandGreenRowIsNotRerun(t *testing.T) {
	h := sliceChecksHarness(t, "- `go test ./pkg`")
	trace := filepath.Join(t.TempDir(), "runs")
	writeCheckTool(t, h.W, "go", "echo run >> '"+trace+"'")
	e, err := New(context.Background(), h.deps, h.cfg)
	if err != nil {
		t.Fatal(err)
	}
	run, paused, err := e.runSliceChecks(context.Background(), e.Snapshot(), runrec.StateLand, "land-slice-checks", true)
	if err != nil || paused {
		t.Fatalf("runSliceChecks: paused=%v err=%v", paused, err)
	}
	rows := sliceCheckRows(e)
	if !run.ok || len(rows) != 1 || !rows[0].OK || rows[0].Attempts != 0 || rows[0].Flaky {
		t.Errorf("batch ok=%v rows=%+v, want one green row with attempts 0", run.ok, rows)
	}
	if got := checkToolRuns(t, trace); got != 1 {
		t.Errorf("check ran %d times, want 1: a green landing row is not run again", got)
	}
}

// S1734: a landing rerun whose second run cannot start pauses the run, as the
// first run does.
func TestSliceChecksLandRerunCannotStartPauses(t *testing.T) {
	h := sliceChecksHarness(t, "- `go test ./pkg`")
	// The first run is red and puts a file that cannot start in place of the tool.
	dir := t.TempDir()
	broken := filepath.Join(dir, "go-broken")
	writeFile(t, broken, "#!/no/such/interpreter\n")
	if err := os.Chmod(broken, 0o755); err != nil {
		t.Fatal(err)
	}
	writeCheckTool(t, h.W, "go", fmt.Sprintf("mv '%s' \"$0\"\necho first output\nexit 1", broken))
	e, err := New(context.Background(), h.deps, h.cfg)
	if err != nil {
		t.Fatal(err)
	}
	_, paused, err := e.runSliceChecks(context.Background(), e.Snapshot(), runrec.StateLand, "land-slice-checks", true)
	if err != nil || !paused {
		t.Fatalf("landing rerun paused=%v err=%v, want a pause", paused, err)
	}
	if p := e.Snapshot().Pending; p == nil || p.Kind != runrec.PendingError || p.State != runrec.StateLand {
		t.Errorf("pending = %+v, want a landing error", p)
	}
}

// ork:passes-on-base
// S1734: a landing slice row that times out is red and is not run again.
func TestSliceChecksLandTimeoutIsNotRerun(t *testing.T) {
	saved := sliceCheckMinute
	sliceCheckMinute = 100 * time.Millisecond
	t.Cleanup(func() { sliceCheckMinute = saved })
	h := sliceChecksHarness(t, "- `go test ./pkg`")
	trace := filepath.Join(t.TempDir(), "runs")
	writeCheckTool(t, h.W, "go", "echo run >> '"+trace+"'\nsleep 5")
	e, err := New(context.Background(), h.deps, h.cfg)
	if err != nil {
		t.Fatal(err)
	}
	e.proj.CheckMinutes = 1
	run, paused, err := e.runSliceChecks(context.Background(), e.Snapshot(), runrec.StateLand, "land-slice-checks", true)
	if err != nil || paused {
		t.Fatalf("runSliceChecks: paused=%v err=%v", paused, err)
	}
	rows := sliceCheckRows(e)
	if run.ok || len(rows) != 1 || rows[0].OK || rows[0].Attempts != 0 || rows[0].Flaky {
		t.Fatalf("batch ok=%v rows=%+v, want one red row with attempts 0", run.ok, rows)
	}
	b, err := os.ReadFile(filepath.Join(e.run.Dir(), rows[0].Log))
	if err != nil || !strings.Contains(string(b), "timed out after") {
		t.Errorf("row log = %q, %v, want a timeout", b, err)
	}
	if got := checkToolRuns(t, trace); got != 1 {
		t.Errorf("check ran %d times, want 1: a timed-out row is not run again", got)
	}
}

// A stopped run that ork retry resumes also reruns its red batch (S545).
func TestSliceChecksResumeStoppedSetsTheRetryMark(t *testing.T) {
	h := sliceChecksHarness(t, "- `go test ./pkg`")
	runs, setGreen := flakyCheck(t, h)
	e := h.start()
	requireState(t, e, runrec.StatePaused)
	if err := e.Stop(context.Background(), "test"); err != nil {
		t.Fatal(err)
	}
	requireState(t, e, runrec.StateStopped)
	setGreen(true)
	if err := e.RetryWith(context.Background(), RetryOptions{}); err != nil {
		t.Fatal(err)
	}
	requireState(t, e, runrec.StateAwaitingApproval)
	if got := runs(); got != 2 {
		t.Errorf("check ran %d times, want 2: a resumed run reruns its red batch", got)
	}
}

// The last stage determines the no-match exit rule (S419, S524).
func TestPrintsNothingPipedLineJudgedByLastCommand(t *testing.T) {
	for _, tc := range []struct {
		command string
		exit    int
		output  string
		want    bool
	}{
		{"rg -n A f | rg B", 1, "", true},
		{"rg -n A f | rg B", 1, "x\n", false},
		{"rg -n A f | rg B", 2, "", false},
		{"rg -n A f | gofmt -l", 1, "", false},
		{"gofmt -l . | rg B", 1, "", true},
		{"rg -n 'a|b' f", 1, "", true},
		{"git grep -n A", 1, "", true},
		{"grep -rn A docs", 1, "", true},
		{"rg -n A", 0, "", true},
		{"rg -n A", 0, " \n", true},
		{"rg -n A", 0, "hit\n", false},
		{"gofmt -l .", 1, "", false},
	} {
		if got := printsNothingOK(tc.command, tc.exit, tc.output); got != tc.want {
			t.Errorf("printsNothingOK(%q, %d, %q) = %v, want %v", tc.command, tc.exit, tc.output, got, tc.want)
		}
	}
}

func TestPrintsNothingWordingIsMarked(t *testing.T) {
	for _, tc := range []struct {
		entry string
		want  bool
	}{
		{"- `rg -n A f` prints nothing.", true},
		{"- `rg -n A f` must print nothing.", true},
		{"- `rg -n A f` Prints Nothing.", true},
		{"- `rg -n A f` finds the exception.", false},
	} {
		got := sliceCheckCommands(checksSpec(tc.entry))
		if len(got) != 1 || got[0].empty != tc.want {
			t.Errorf("%q: commands = %+v, want empty = %v", tc.entry, got, tc.want)
		}
	}
}

func TestEmptyOutputWordings(t *testing.T) {
	for _, tc := range []struct {
		wording string
		want    bool
	}{
		{"prints nothing", true},
		{"must print nothing", true},
		{"finds nothing", true},
		{"matches nothing", true},
		{"returns nothing", true},
		{"FiNdS NoThInG", true},
		{"MaTcHeS NoThInG", true},
		{"ReTuRnS NoThInG", true},
		{"finds the exception", false},
	} {
		t.Run(tc.wording, func(t *testing.T) {
			got := sliceCheckCommands(checksSpec("- `rg -n A f` " + tc.wording + "."))
			if len(got) != 1 || got[0].empty != tc.want {
				t.Errorf("commands = %+v, want empty = %v", got, tc.want)
			}
		})
	}
}

func TestEmptyOutputWordingsRgNoMatch(t *testing.T) {
	for _, wording := range []string{"finds nothing", "matches nothing", "returns nothing"} {
		t.Run(wording, func(t *testing.T) {
			row, log := printsNothingRow(t, "- `rg -n ZZZ docs` "+wording+".", "rg", "exit 1")
			if !row.OK || row.Exit != 1 || row.NotRun != "" {
				t.Errorf("row = %+v, want OK on the no-match exit 1\n%s", row, log)
			}
		})
	}
}

// S241: an owner's "tighten" left a backticked `--yes` in the Check. It is not
// a command and does not pause. Since S1642 a span inside prose is not a row at
// all: only the real command is recorded and run.
func TestSliceChecksSkipAFlagOnlyEntry(t *testing.T) {
	h := sliceChecksHarness(t, "- `go vet ./...`\n- Drop the `--yes` flags from the plan check.")
	e := h.start()
	requireState(t, e, runrec.StateAwaitingApproval)
	var goRow *runrec.CheckRecord
	checks := e.Snapshot().Checks
	for i := range checks {
		switch checks[i].Command {
		case "--yes":
			t.Errorf("the prose span has a row: %+v", checks[i])
		case "go vet ./...":
			goRow = &checks[i]
		}
	}
	if goRow == nil || !goRow.OK || goRow.NotRun != "" {
		t.Errorf("the real command did not run: %+v", goRow)
	}
}

// requireCheckCommands starts a run on a slice with the given Check body and
// requires its slice check records to name exactly want, in order, all OK.
func requireCheckCommands(t *testing.T, body string, want ...string) {
	t.Helper()
	h := sliceChecksHarness(t, body)
	e := h.start()
	requireState(t, e, runrec.StateAwaitingApproval)
	var got []string
	for _, c := range e.Snapshot().Checks {
		if !c.Slice {
			continue // the project's own check row
		}
		got = append(got, c.Command)
		if !c.OK {
			t.Errorf("check %q is not OK: %+v", c.Command, c)
		}
	}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("check commands = %q, want %q", got, want)
	}
}

// S407: bullets under "Acceptance criteria:" are prose, never commands.
func TestSliceChecksAcceptanceCriteriaAreProse(t *testing.T) {
	for _, tc := range []struct{ name, body, want string }{
		{"TestSliceChecksSkipAcceptanceCriteria", "Acceptance criteria:\n- the run prints `friction` once\n\nCommands:\n- `true` exits 0.", "true"},
		{"TestSliceChecksCriteriaWithoutCommandsLine", "- `true` exits 0.\n\nAcceptance criteria:\n- the run prints `friction` once\n- and `nothing-here` too", "true"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			requireCheckCommands(t, tc.body, tc.want)
		})
	}
}

func TestSliceChecksWithoutCriteriaUnchanged(t *testing.T) {
	requireCheckCommands(t, "- `true` exits 0.\n- `go vet ./...` exits 0.", "true", "go vet ./...")
}

// S1008: backticked words in a Check line's expected output are not commands.
// The command is not run here (python3 would run for real), so the test reads
// the parsed list.
func TestCheckCommandsSkipBacktickedWordsInExpectedOutput(t *testing.T) {
	entry := "- `PYTHONPATH=src python3 -m slicer ai instructions` prints a Local feedback section that names `--proposal` and `deterministic-check`."
	got := sliceCheckCommands(checksSpec(entry))
	if len(got) != 1 || got[0].command != "PYTHONPATH=src python3 -m slicer ai instructions" {
		t.Errorf("commands = %+v, want only the python3 command", got)
	}
}

// S1642: only a backticked span that starts a Check entry runs. A later span
// and a span inside prose never run, whatever the words around them say.
func TestCheckCommandsRunOnlyALeadingSpan(t *testing.T) {
	for _, tc := range []struct {
		name, body string
		want       []string
	}{
		{"joined list", "- `go test ./x`, `go vet ./...` and `gofmt -l .` exit 0.", []string{"go test ./x"}},
		{"then", "- `go test ./x` then `go vet ./...`.", []string{"go test ./x"}},
		{"after a clause", "- `go test ./x` passes, and `go vet ./...` exits 0.", []string{"go test ./x"}},
		{"prose span", "- Mutation: `TestFoo` fails on the base.", nil},
		{"prose before a command", "- Run `go vet ./...` once.", nil},
		{"output span", "- `go test ./x` prints `ok`.", []string{"go test ./x"}},
		{"no bullet", "`go test ./x`", []string{"go test ./x"}},
		{"star bullet", "* `go test ./x` then `go vet ./...`", []string{"go test ./x"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var got []string
			for _, c := range sliceCheckCommands(checksSpec(tc.body)) {
				got = append(got, c.command)
			}
			if strings.Join(got, "\n") != strings.Join(tc.want, "\n") {
				t.Errorf("commands = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestSliceChecksRepeatOnlyAfterProductChanges(t *testing.T) {
	for _, name := range []string{"docs/guide.md", ".slicer/extra", "product.go", "internal/roles/prompts/gate.md", "CHANGELOG.md", "decisions/example.txt"} {
		t.Run(name, func(t *testing.T) {
			h := sliceChecksHarness(t, "- `go test ./pkg`")
			trace := filepath.Join(t.TempDir(), "check-output")
			t.Setenv("CHECK_TRACE", trace)
			t.Setenv("CHECK_PRODUCT", name)
			writeCheckTool(t, h.W, "go", "if [ -f \"$CHECK_PRODUCT\" ]; then cat \"$CHECK_PRODUCT\"; else printf 'initial\\n'; fi >> \"$CHECK_TRACE\"")
			// A real repository supplies content fingerprints, independently of the fake CLI.
			gitRun(t, h.P, "init", "-q", "-b", "main") // the rows' folder is read from the project's repository (S1642)
			gitRun(t, h.W, "init", "-q", "-b", "main")
			gitRun(t, h.W, "add", "-A")
			gitRun(t, h.W, "-c", "user.name=Test", "-c", "user.email=test@example.invalid", "commit", "-qm", "seed")
			e, err := New(context.Background(), h.deps, h.cfg)
			if err != nil {
				t.Fatal(err)
			}
			e.d.GitBin = "git"
			e.run.Update(func(r *runrec.Record) { r.State = runrec.StateGate })
			h.runner.script = func(req Request, n int) (Result, error) {
				if req.Role == RoleGate && req.Round == 1 {
					return Result{Exit: ExitOK, Report: gateFail}, nil
				}
				return Result{}, nil
			}
			if err := e.gate(context.Background()); err != nil {
				t.Fatal(err)
			}
			writeFile(t, filepath.Join(h.W, name), "changed\n")
			if err := e.gate(context.Background()); err != nil {
				t.Fatal(err)
			}
			want := "initial\n"
			if name != "docs/guide.md" && name != ".slicer/extra" {
				want += "changed\n"
			}
			got, err := os.ReadFile(trace)
			if err != nil || string(got) != want {
				t.Fatalf("%s: check output = %q, %v; want %q", name, got, err, want)
			}
		})
	}
}

func TestSliceChecksCancelledCommandRunsAgain(t *testing.T) {
	h := sliceChecksHarness(t, "- `go test ./pkg`")
	started := filepath.Join(t.TempDir(), "started")
	release := filepath.Join(t.TempDir(), "release")
	t.Setenv("CHECK_STARTED", started)
	t.Setenv("CHECK_RELEASE", release)
	writeCheckTool(t, h.W, "go", "if [ -f \"$CHECK_RELEASE\" ]; then printf 'recovered\\n'; else printf started > \"$CHECK_STARTED\"; while :; do :; done; fi")
	e, err := New(context.Background(), h.deps, h.cfg)
	if err != nil {
		t.Fatal(err)
	}
	if err := e.run.Update(func(r *runrec.Record) { r.State = runrec.StateGate }); err != nil {
		t.Fatal(err)
	}
	before := e.Snapshot()
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- e.gate(ctx) }()
	// Always cancel and join the gate goroutine, even if startup times out.
	joined := false
	defer func() {
		cancel()
		if !joined {
			<-done
		}
	}()
	deadline := time.NewTimer(5 * time.Second)
	defer deadline.Stop()
	tick := time.NewTicker(time.Millisecond)
	defer tick.Stop()
	for {
		if _, err := os.Stat(started); err == nil {
			break
		}
		select {
		case <-deadline.C:
			t.Fatal("slice command did not start")
		case <-tick.C:
		}
	}
	cancel()
	err = <-done
	joined = true
	if !errors.Is(err, context.Canceled) {
		t.Errorf("cancelled gate error = %v, want context canceled", err)
	}
	if rec := e.Snapshot(); rec.Round != before.Round || rec.State != before.State || len(rec.Checks) != 0 {
		t.Errorf("cancellation recorded evidence or spent a round: round=%d state=%s checks=%+v", rec.Round, rec.State, rec.Checks)
	}
	writeFile(t, release, "release\n")
	if err := e.gate(context.Background()); err != nil {
		t.Fatal(err)
	}
	found := false
	for _, row := range e.Snapshot().Checks {
		b, err := os.ReadFile(filepath.Join(e.run.Dir(), row.Log))
		if err == nil && row.OK && strings.Contains(string(b), "recovered") {
			found = true
		}
	}
	if !found {
		t.Error("next live gate did not execute unchanged slice command: no recovered output")
	}
}

// S1641 (*proposed*): a row whose tool is not found, or that exits 127, pauses
// and names the tool and the PATH; it records no red row.
func TestSliceCheckPausesOnAMissingTool(t *testing.T) {
	for _, tc := range []struct {
		name, row, tool, detail string
		// S1674: a command that never started says (not found), not (exit 127).
		exit127 bool
	}{
		{"not on the PATH", "- `no-such-tool-s1641 test`", "no-such-tool-s1641", "; output: no-such-tool-s1641 test: exec: ", false},
		{"exit 127", "- `sh -c 'exit 127'`", "sh", "", true},
		// adj 1113 (checks.missing-tool-scope): the tool is the name on the
		// shell's "not found" line, not the program that started, and the
		// pause shows that line.
		{"a tool the shell could not find", "- `sh -c 'no-such-tool-s1641 x'`", "no-such-tool-s1641", "; output: sh: ", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := sliceChecksHarness(t, tc.row)
			e, err := New(context.Background(), h.deps, h.cfg)
			if err != nil {
				t.Fatal(err)
			}
			if err := e.run.Update(func(r *runrec.Record) { r.State = runrec.StateGate }); err != nil {
				t.Fatal(err)
			}
			before := e.Snapshot().Round
			if err := e.gate(context.Background()); err != nil {
				t.Fatal(err)
			}
			rec := e.Snapshot()
			if rec.State != runrec.StatePaused || rec.Pending == nil || rec.Round != before || len(rec.Checks) != 0 {
				t.Fatalf("must pause without a red row or a spent round: state=%s round=%d pending=%+v checks=%+v", rec.State, rec.Round, rec.Pending, rec.Checks)
			}
			if want := "slice checks: " + tc.tool + " was not found on the daemon's PATH"; !strings.HasPrefix(rec.Pending.Reason, want) {
				t.Errorf("reason %q does not start %q", rec.Pending.Reason, want)
			}
			if !strings.Contains(rec.Pending.Reason, tc.detail) {
				t.Errorf("reason %q does not hold %q", rec.Pending.Reason, tc.detail)
			}
			if got := strings.Contains(rec.Pending.Reason, "(exit 127)"); got != tc.exit127 {
				t.Errorf("reason %q: holds (exit 127) %v, want %v", rec.Pending.Reason, got, tc.exit127)
			}
		})
	}
}

// adj 1113 (checks.missing-tool-scope): a 127 whose missing name is a path, or
// that the row expects, is judged as any exit; only a bare name pauses.
func TestSliceCheckMissingPathIsARedRow(t *testing.T) {
	for _, tc := range []struct {
		name, row string
		wantOK    bool
	}{
		{"a path the shell could not find", "- `sh -c './no-such-s1641'`", false},
		{"a path after a tool that ran", "- `sh -c 'true && ./no-such-s1641 x'`", false},
		{"a row that expects exit 127", "- `sh -c 'no-such-tool-s1641 x'` exits 127.", true},
		{"a row that expects any nonzero exit", "- `sh -c 'no-such-tool-s1641 x'` exits nonzero.", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := sliceChecksHarness(t, tc.row)
			e, err := New(context.Background(), h.deps, h.cfg)
			if err != nil {
				t.Fatal(err)
			}
			if err := e.run.Update(func(r *runrec.Record) { r.State = runrec.StateGate }); err != nil {
				t.Fatal(err)
			}
			if err := e.gate(context.Background()); err != nil {
				t.Fatal(err)
			}
			rec := e.Snapshot()
			if rec.Pending != nil && strings.Contains(rec.Pending.Reason, "was not found on the daemon's PATH") {
				t.Fatalf("must not pause as a missing tool: %q", rec.Pending.Reason)
			}
			var found bool
			for _, row := range rec.Checks {
				if row.Slice && row.Command == strings.Split(tc.row, "`")[1] {
					found = true
					if row.OK != tc.wantOK || row.Exit != 127 {
						t.Errorf("row = %+v, want OK %v and exit 127", row, tc.wantOK)
					}
				}
			}
			if !found {
				t.Errorf("no slice row recorded: %+v", rec.Checks)
			}
		})
	}
}

func TestSliceChecksMissingCommandPauses(t *testing.T) {
	h := sliceChecksHarness(t, "- `ork-missing-slice-check`")
	e, err := New(context.Background(), h.deps, h.cfg)
	if err != nil {
		t.Fatal(err)
	}
	if err := e.run.Update(func(r *runrec.Record) { r.State = runrec.StateGate }); err != nil {
		t.Fatal(err)
	}
	before := e.Snapshot().Round
	if err := e.gate(context.Background()); err != nil {
		t.Fatal(err)
	}
	rec := e.Snapshot()
	if rec.State != runrec.StatePaused || rec.Pending == nil || rec.Pending.State != runrec.StateGate || rec.Round != before || len(rec.Checks) != 0 {
		t.Errorf("missing command must pause without evidence or a spent round: state=%s round=%d pending=%+v checks=%+v", rec.State, rec.Round, rec.Pending, rec.Checks)
	}
}

func TestSliceChecksLandingRechecksMergedTree(t *testing.T) {
	env := newLandEnv(t)
	writeFile(t, filepath.Join(env.fakes, "show.json"), checksSpec("- `git show HEAD:base.txt`"))
	env.moveBase("base.txt", "merged-base-evidence\n")
	env.approve()
	rec := requireState(t, env.e, runrec.StateCommitted)
	for _, row := range rec.Checks {
		if row.Command == "git show HEAD:base.txt" {
			b, err := os.ReadFile(filepath.Join(env.e.run.Dir(), row.Log))
			if err != nil || !strings.Contains(string(b), "merged-base-evidence") {
				t.Fatalf("landing row log = %q, %v", b, err)
			}
			return
		}
	}
	t.Fatal(fmt.Sprintf("landing did not record slice row: %+v", rec.Checks))
}

func pipelineCheck(t *testing.T, wording, first, last string) (runrec.CheckRecord, string) {
	t.Helper()
	h := sliceChecksHarness(t, "- `ls docs | rg zed`"+wording)
	writeCheckTool(t, h.W, "ls", first)
	writeCheckTool(t, h.W, "rg", last)
	e, err := New(context.Background(), h.deps, h.cfg)
	if err != nil {
		t.Fatal(err)
	}
	if _, paused, err := e.runSliceChecks(context.Background(), e.Snapshot(), runrec.StateGate, "slice-checks", false); err != nil || paused {
		t.Fatalf("pipeline paused=%v err=%v", paused, err)
	}
	rows := sliceCheckRows(e)
	if len(rows) != 1 {
		t.Fatalf("pipeline rows = %+v, want one", rows)
	}
	b, err := os.ReadFile(filepath.Join(e.run.Dir(), rows[0].Log))
	if err != nil {
		t.Fatal(err)
	}
	return rows[0], string(b)
}

func TestSliceChecksRunAReadOnlyPipeline(t *testing.T) {
	row, log := pipelineCheck(t, "", "printf 'a.txt\\nzed.txt\\n'", "printf 'args:%s\\n' \"$*\"; cat")
	if row.Command != "ls docs | rg zed" || !row.OK || row.Exit != 0 || row.NotRun != "" {
		t.Errorf("pipeline row = %+v, want whole command, OK, exit 0 and no NotRun", row)
	}
	if log != "$ ls docs | rg zed\nargs:zed\na.txt\nzed.txt\n" {
		t.Errorf("pipeline log = %q, want last-stage arguments and stdin", log)
	}
}

func TestSliceChecksPipelineExitIsTheLastStages(t *testing.T) {
	row, log := pipelineCheck(t, " prints nothing.", "printf 'zed.txt\\n'", "exit 1")
	if !row.OK || row.Exit != 1 || row.NotRun != "" {
		t.Errorf("pipeline row = %+v, want OK with last-stage exit 1\n%s", row, log)
	}
}

func TestSliceChecksPipelineStageErrorOutputFailsAnEmptyCheck(t *testing.T) {
	row, log := pipelineCheck(t, " prints nothing.", "printf 'ls: cannot access\\n' >&2; exit 2", "exit 1")
	if row.OK || row.Exit != 1 || row.NotRun != "" {
		t.Errorf("pipeline row = %+v, want red with last-stage exit 1", row)
	}
	if !strings.Contains(log, "ls: cannot access\n") || !strings.HasSuffix(log, "check must print nothing\n") {
		t.Errorf("pipeline log = %q, want stage stderr and empty-check failure", log)
	}
}

// pipelineEngine builds the harness pipelineCheck uses, without running the
// check, so a test can see a pause (S669).
func pipelineEngine(t *testing.T, first, last string) (*Engine, string) {
	t.Helper()
	h := sliceChecksHarness(t, "- `ls docs | rg zed`")
	writeCheckTool(t, h.W, "ls", first)
	writeCheckTool(t, h.W, "rg", last)
	e, err := New(context.Background(), h.deps, h.cfg)
	if err != nil {
		t.Fatal(err)
	}
	return e, h.W
}

// pipelineTimedOut checks the one red row a timed-out pipeline records and
// that its later stage never ran (S669).
func pipelineTimedOut(t *testing.T, e *Engine, trace, want string) {
	t.Helper()
	rows := sliceCheckRows(e)
	if len(rows) != 1 {
		t.Fatalf("pipeline rows = %+v, want one", rows)
	}
	row := rows[0]
	if row.OK || row.Exit != -1 || row.NotRun != "" {
		t.Errorf("pipeline row = %+v, want red, exit -1 and no NotRun", row)
	}
	b, err := os.ReadFile(filepath.Join(e.run.Dir(), row.Log))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(b), "timed out after") || !strings.Contains(string(b), want) {
		t.Errorf("pipeline log = %q, want a timeout and %q", b, want)
	}
	if _, err := os.Stat(trace); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("later stage ran: trace stat err = %v", err)
	}
}

func TestSliceChecksPipelineDeadlinePassesBetweenStages(t *testing.T) {
	// The clock reads base when the deadline is set and when the first stage
	// starts, then 11 minutes later, past the 10 minute shared timeout.
	base := time.Date(2026, 12, 2, 12, 0, 0, 0, time.UTC)
	calls := 0
	saved := sliceCheckNow
	sliceCheckNow = func() time.Time {
		calls++
		if calls <= 2 {
			return base
		}
		return base.Add(11 * time.Minute)
	}
	t.Cleanup(func() { sliceCheckNow = saved })
	trace := filepath.Join(t.TempDir(), "trace")
	e, _ := pipelineEngine(t, "printf 'zed.txt\\n'", "echo ran >> '"+trace+"'")
	if _, paused, err := e.runSliceChecks(context.Background(), e.Snapshot(), runrec.StateGate, "slice-checks", false); err != nil || paused {
		t.Fatalf("pipeline paused=%v err=%v", paused, err)
	}
	// zed.txt in the log shows the first stage ran before time ran out.
	pipelineTimedOut(t, e, trace, "zed.txt")
}

func TestSliceChecksPipelineStageTimesOut(t *testing.T) {
	saved := sliceCheckMinute
	sliceCheckMinute = 100 * time.Millisecond
	t.Cleanup(func() { sliceCheckMinute = saved })
	trace := filepath.Join(t.TempDir(), "trace")
	e, _ := pipelineEngine(t, "sleep 5", "echo ran >> '"+trace+"'")
	start := time.Now()
	if _, paused, err := e.runSliceChecks(context.Background(), e.Snapshot(), runrec.StateGate, "slice-checks", false); err != nil || paused {
		t.Fatalf("pipeline paused=%v err=%v", paused, err)
	}
	if took := time.Since(start); took >= 4*time.Second {
		t.Errorf("pipeline took %v, want the 1s shared timeout to stop it", took)
	}
	pipelineTimedOut(t, e, trace, "ls docs: timed out after")
}

func TestSliceChecksPipelineLaterStageCannotStartPauses(t *testing.T) {
	e, w := pipelineEngine(t, "printf 'zed.txt\\n'", "exit 0")
	// The tool is found first on PATH but cannot be executed.
	rg := filepath.Join(w, "rg")
	writeFile(t, rg, "#!/no/such/interpreter\n")
	if err := os.Chmod(rg, 0o755); err != nil {
		t.Fatal(err)
	}
	_, paused, err := e.runSliceChecks(context.Background(), e.Snapshot(), runrec.StateGate, "slice-checks", false)
	if err != nil || !paused {
		t.Fatalf("pipeline paused=%v err=%v, want a pause", paused, err)
	}
	p := e.Snapshot().Pending
	if p == nil || p.Kind != runrec.PendingError || p.State != runrec.StateGate || !strings.HasPrefix(p.Reason, "slice checks: ") {
		t.Errorf("pending = %+v, want a gate error starting with slice checks: ", p)
	}
	if rows := sliceCheckRows(e); len(rows) != 0 {
		t.Errorf("slice rows = %+v, want none", rows)
	}
}

func TestSliceChecksRecordUnsupportedPipelines(t *testing.T) {
	commands := []string{"go test ./pkg | rg x", "ls . | cat", "ls . | rg --pre ./x y", "ls / | rg x", "A=1 ls . | rg x"}
	var body string
	for _, command := range commands {
		body += "- `" + command + "`\n"
	}
	h := sliceChecksHarness(t, body)
	trace := filepath.Join(t.TempDir(), "trace")
	for _, tool := range []string{"ls", "rg"} {
		writeCheckTool(t, h.W, tool, "echo ran >> '"+trace+"'")
	}
	e, err := New(context.Background(), h.deps, h.cfg)
	if err != nil {
		t.Fatal(err)
	}
	if _, paused, err := e.runSliceChecks(context.Background(), e.Snapshot(), runrec.StateGate, "slice-checks", false); err != nil || paused {
		t.Fatalf("unsupported pipelines paused=%v err=%v", paused, err)
	}
	rows := sliceCheckRows(e)
	if len(rows) != len(commands) {
		t.Fatalf("got %d rows, want %d", len(rows), len(commands))
	}
	for i, row := range rows {
		if row.Command != commands[i] || row.NotRun != "not run by ork: orchestrator" || row.OK {
			t.Errorf("unsupported pipeline row = %+v", row)
		}
	}
	if _, err := os.Stat(trace); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("unsupported pipeline ran: trace stat = %v", err)
	}
}

// runSliceCheckRows runs the slice checks of body and returns the slice rows.
func runSliceCheckRows(t *testing.T, h *harness) (*Engine, []runrec.CheckRecord) {
	t.Helper()
	e, err := New(context.Background(), h.deps, h.cfg)
	if err != nil {
		t.Fatal(err)
	}
	if _, paused, err := e.runSliceChecks(context.Background(), e.Snapshot(), runrec.StateGate, "slice-checks", false); err != nil || paused {
		t.Fatalf("runSliceChecks: paused=%v err=%v", paused, err)
	}
	return e, sliceCheckRows(e)
}

// S666 (adj 724): an unquoted DIR word in a Check line is the worktree.
func TestSliceChecksSubstituteDIRInPlainCommand(t *testing.T) {
	h := sliceChecksHarness(t, "- `go -C DIR test ./pkg`")
	e, rows := runSliceCheckRows(t, h)
	if len(rows) != 1 {
		t.Fatalf("got %d rows, want 1: %+v", len(rows), rows)
	}
	row := rows[0]
	if want := "go -C " + h.W + " test ./pkg"; row.Command != want || !row.OK || row.NotRun != "" {
		t.Errorf("row = %+v, want command %q, OK and no NotRun", row, want)
	}
	b, err := os.ReadFile(filepath.Join(e.run.Dir(), row.Log))
	if want := "-C " + h.W + " test ./pkg"; err != nil || !strings.Contains(string(b), want) {
		t.Errorf("log = %q, %v; want it to hold %q", b, err, want)
	}
}

func TestSliceChecksSubstituteDIRInChain(t *testing.T) {
	h := sliceChecksHarness(t, "- `go -C DIR vet ./pkg && gofmt -l DIR/internal`")
	_, rows := runSliceCheckRows(t, h)
	want := []string{"go -C " + h.W + " vet ./pkg", "gofmt -l " + h.W + "/internal"}
	if len(rows) != len(want) {
		t.Fatalf("got %d rows, want %d: %+v", len(rows), len(want), rows)
	}
	for i, row := range rows {
		if row.Command != want[i] || !row.OK || row.NotRun != "" {
			t.Errorf("row %d = %+v, want command %q and OK", i, row, want[i])
		}
	}
}

// S1206 (adj 1309): a Check line that runs go run of a worktree package over a
// cited directory is an ork row. The row runs, its log holds the go arguments,
// the gate brief lists the line under the commands ork runs, and a Test run
// request for the line runs it.
func TestSliceChecksRunGoRunOverCitedPath(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	ref := citedMkdir(t, filepath.Join(t.TempDir(), "ref"))
	drift := "go run ./parity/drift --py-src " + ref
	r := newReuseRun(t, reuseProject, "- `"+drift+"`", reuseSetup{})
	if err := r.e.gate(context.Background()); err != nil {
		t.Fatal(err)
	}
	rows := sliceCheckRows(r.e)
	if len(rows) != 1 || !rows[0].OK || rows[0].NotRun != "" || rows[0].Command != drift {
		t.Fatalf("slice rows = %+v, want one OK row for %q with no NotRun", rows, drift)
	}
	if b, err := os.ReadFile(filepath.Join(r.e.run.Dir(), rows[0].Log)); err != nil || !strings.Contains(string(b), "run ./parity/drift --py-src "+ref) {
		t.Errorf("log = %q, %v; want the go arguments", b, err)
	}
	gateBriefs := 0
	for _, req := range r.h.runner.requests() {
		if req.Role == RoleGate {
			gateBriefs++
			if !strings.Contains(req.Brief, "## Check commands ork runs\n\n- "+drift+"\n") {
				t.Errorf("gate brief does not list the line under the commands ork runs")
			}
		}
	}
	if gateBriefs == 0 {
		t.Fatal("no gate brief was sent")
	}
	if err := r.e.runTestRequests(context.Background(), r.e.Snapshot(), "Test run: "+drift); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(filepath.Join(r.e.run.Dir(), fmt.Sprintf("testruns-%d.md", r.e.Snapshot().Round)))
	if err != nil || !strings.Contains(string(b), "Command: "+drift+"\nResult: exit 0\n") {
		t.Errorf("test run result = %q, %v; want exit 0 for the line", b, err)
	}
}

// S1206 (adj 1309): a cited path counts only when the project root's slice cites
// it. The worktree's slice cannot grant one, and a cited path that is missing
// leaves its row not run without a pause.
// ork:passes-on-base
func TestSliceChecksIgnoreWorktreeOnlyCitedPath(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	ref := citedMkdir(t, filepath.Join(t.TempDir(), "ref"))
	gone := filepath.Join(t.TempDir(), "gone")
	for _, tc := range []struct{ name, line, projectBody string }{
		{"the project root does not cite it", "go run ./parity/drift --py-src " + ref, "go test ./pkg"},
		{"the cited path is missing", "go run ./parity/drift --py-src " + gone, "go run ./parity/drift --py-src " + gone},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := sliceChecksHarnessRoots(t, "- `"+tc.line+"`", projectSlice(tc.projectBody))
			trace := filepath.Join(t.TempDir(), "drift-runs")
			t.Setenv("DRIFT_TRACE", trace)
			writeCheckTool(t, h.W, "go", "printf '%s\\n' \"$*\" >> \"$DRIFT_TRACE\"")
			_, rows := runSliceCheckRows(t, h)
			if len(rows) != 1 || rows[0].NotRun != "not run by ork: orchestrator" || rows[0].OK {
				t.Errorf("rows = %+v, want one row not run by ork", rows)
			}
			if got := traceLines(t, trace); got != nil {
				t.Errorf("the drift line ran: %q", got)
			}
		})
	}
}

// S1206: a row that takes a cited path is not reused from a project check of the
// same tree, because the tree key does not cover the reference tree (adj 1309).
func TestSliceRowWithCitedPathNotReusedByTreeKey(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	ref := citedMkdir(t, filepath.Join(t.TempDir(), "ref"))
	drift := "go run ./parity/drift --py-src " + ref
	r := newReuseRun(t, drift, "- `"+drift+"`", reuseSetup{})
	if err := r.e.gate(context.Background()); err != nil {
		t.Fatal(err)
	}
	rows := sliceCheckRows(r.e)
	if len(rows) != 1 || rows[0].ReusedLog != "" || !rows[0].OK {
		t.Fatalf("rows = %+v, want one OK row that ran and reused nothing", rows)
	}
	if got := r.ran(t); len(got) != 1 {
		t.Errorf("slice row tool runs = %q, want the drift line to run once", got)
	}
}

// S1206 (adj 1309; adj 1339, checks.cited-batch-reuse): a batch that holds a cited row is not
// reused whole on an unchanged product, because the product fingerprint does not
// cover the reference tree. A batch of plain rows is still reused.
func TestSliceChecksBatchWithCitedRowNotReused(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	ref := citedMkdir(t, filepath.Join(t.TempDir(), "ref"))
	drift := "go run ./parity/drift --py-src " + ref
	for _, tc := range []struct {
		name, body string
		runs       int
	}{
		{"plain rows reuse the batch", "- `go test ./pkg`", 1},
		{"a cited row runs again", "- `go test ./pkg`\n- `" + drift + "`", 4},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := sliceChecksHarnessRoots(t, tc.body, projectSlice("- `"+drift+"`"))
			trace := filepath.Join(t.TempDir(), "runs")
			t.Setenv("CHECK_TRACE", trace)
			writeCheckTool(t, h.W, "go", "printf '%s\\n' \"$*\" >> \"$CHECK_TRACE\"")
			gitRun(t, h.P, "init", "-q", "-b", "main")
			gitRun(t, h.W, "init", "-q", "-b", "main")
			gitRun(t, h.W, "add", "-A")
			gitRun(t, h.W, "-c", "user.name=Test", "-c", "user.email=test@example.invalid", "commit", "-qm", "seed")
			e, err := New(context.Background(), h.deps, h.cfg)
			if err != nil {
				t.Fatal(err)
			}
			e.d.GitBin = "git"
			for i := 0; i < 2; i++ {
				if _, paused, err := e.runSliceChecks(context.Background(), e.Snapshot(), runrec.StateGate, "slice-checks", false); err != nil || paused {
					t.Fatalf("run %d: paused=%v err=%v", i+1, paused, err)
				}
			}
			if got := traceLines(t, trace); len(got) != tc.runs {
				t.Errorf("tool runs = %q, want %d", got, tc.runs)
			}
		})
	}
}

// S1206: the project root's read of the slice is made only when a row is refused.
// A read error then pauses the run, as the other slice read errors do; a slice
// with no refused row never makes the read.
func TestSliceChecksCitedPathReadErrorPauses(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	ref := citedMkdir(t, filepath.Join(t.TempDir(), "ref"))
	for _, tc := range []struct {
		name, command string
		paused        bool
	}{
		{"a refused row", "go run ./parity/drift --py-src " + ref, true},
		{"no refused row", "go test ./pkg", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			line := "- `" + tc.command + "`"
			// New reads the project root's slice once; the read after it fails.
			h := sliceChecksHarnessRoots(t, line, func(P string) clitest.Route {
				return clitest.Route{Tool: "slicer", Args: []string{"show", item, "--json", "--lean", "--root", P}, Seq: []clitest.Reply{{Stdout: checksSpec(line)}, {Exit: 1}}}
			})
			e, err := New(context.Background(), h.deps, h.cfg)
			if err != nil {
				t.Fatal(err)
			}
			if _, paused, err := e.runSliceChecks(context.Background(), e.Snapshot(), runrec.StateGate, "slice-checks", false); paused != tc.paused || err != nil {
				t.Errorf("runSliceChecks paused=%v err=%v, want paused %v", paused, err, tc.paused)
			}
		})
	}
}

// S1206 (adj 1274): the paths a row may take include the owner's read grants as
// well as the cited ones, so an owner-granted path that a go run row names is
// judged like a cited one.
func TestCheckRowPathsIncludeOwnerGrants(t *testing.T) {
	sib := citedMkdir(t, filepath.Join(t.TempDir(), "sib"))
	dir := citedMkdir(t, filepath.Join(sib, "parity"))
	file := citedFile(t, filepath.Join(sib, "docs", "tui.md"))
	_, e := readGrantRun(t, "codex", dir, nil)
	if err := e.Answer(context.Background(), "use the parity fixtures", dir, file); err != nil {
		t.Fatal(err)
	}
	paths, err := e.checkRowPaths(context.Background(), e.Snapshot())
	if err != nil {
		t.Fatal(err)
	}
	want := []string{dir, file}
	slices.Sort(want)
	if !slices.Equal(paths, want) {
		t.Errorf("checkRowPaths = %q, want %q", paths, want)
	}
}

// childItemsCheckHarness routes the children reply for item through ork's
// slicer client (prefix match on `slicer list --parent S04`).
func childItemsCheckHarness(t *testing.T, body, reply string) *harness {
	t.Helper()
	return sliceChecksHarnessRoots(t, body, func(P string) clitest.Route {
		return clitest.Route{Tool: "slicer", Args: []string{"list", "--parent", item}, Prefix: true, Stdout: reply}
	})
}

func TestCheckChildItemsMissingFailsRow(t *testing.T) {
	for _, body := range []string{
		"- `slicer list --json --lean` shows an item with parent S04.",
		"Acceptance criteria:\n- S04 has a child with parent S04.\n\nCommands:\n- `slicer list --json --lean`",
	} {
		h := childItemsCheckHarness(t, body, "[]")
		writeCheckTool(t, h.W, "slicer", "exit 0")
		e, rows := runSliceCheckRows(t, h)
		if len(rows) != 1 {
			t.Fatalf("got %d rows, want 1: %+v", len(rows), rows)
		}
		if rows[0].OK || rows[0].Exit != 0 {
			t.Errorf("row = %+v, want OK false and Exit 0", rows[0])
		}
		b, err := os.ReadFile(filepath.Join(e.run.Dir(), rows[0].Log))
		if err != nil || !strings.Contains(string(b), "check expects an item with parent S04") {
			t.Errorf("log = %q, %v; want it to hold the parent line", b, err)
		}
	}
}

func TestCheckChildItemsPresentPasses(t *testing.T) {
	h := childItemsCheckHarness(t, "- `slicer list --json --lean` shows an item with parent S04.", `[{"id":"S05"}]`)
	writeCheckTool(t, h.W, "slicer", "exit 0")
	_, rows := runSliceCheckRows(t, h)
	if len(rows) != 1 || !rows[0].OK {
		t.Fatalf("rows = %+v, want one OK row", rows)
	}
}

func TestCheckChildItemsNotJudged(t *testing.T) {
	for _, tc := range []struct {
		name, body, tool, stub string
	}{
		{"no parent wording", "- `slicer list --json --lean`", "slicer", "exit 0"},
		{"other id", "- `slicer list --json --lean` shows an item with parent S040.", "slicer", "exit 0"},
		{"prints nothing", "- `slicer list --parent S04` prints nothing.", "slicer", "exit 0"},
		{"exits 3", "- `slicer list --parent S04` exits 3.", "slicer", "exit 3"},
		{"parent flag other id", "Acceptance criteria:\n- parent S04\n\nCommands:\n- `slicer list --parent S99`", "slicer", "exit 0"},
		{"gofmt row", "Acceptance criteria:\n- parent S04\n\nCommands:\n- `gofmt -l .`", "gofmt", "exit 0"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := childItemsCheckHarness(t, tc.body, "[]")
			writeCheckTool(t, h.W, tc.tool, tc.stub)
			_, rows := runSliceCheckRows(t, h)
			if len(rows) != 1 || !rows[0].OK {
				t.Fatalf("rows = %+v, want one OK row", rows)
			}
			if calls := h.calls("slicer", "list", "--parent"); len(calls) != 0 {
				t.Errorf("children client calls = %v, want none", calls)
			}
		})
	}
}

func TestCheckChildItemsRedBatchReruns(t *testing.T) {
	h := childItemsCheckHarness(t, "- `slicer list --json --lean` shows an item with parent S04.", "[]")
	writeCheckTool(t, h.W, "slicer", "exit 0")
	e, err := New(context.Background(), h.deps, h.cfg)
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 2; i++ {
		if _, paused, err := e.runSliceChecks(context.Background(), e.Snapshot(), runrec.StateGate, "slice-checks", false); err != nil || paused {
			t.Fatalf("runSliceChecks: paused=%v err=%v", paused, err)
		}
	}
	if calls := h.calls("slicer", "list", "--parent"); len(calls) != 2 {
		t.Errorf("children client calls = %d (%v), want 2", len(calls), calls)
	}
}

func TestCheckChildItemsDoesNotReuseGreenProjectCheck(t *testing.T) {
	h := childItemsCheckHarness(t, "- `slicer list --json --lean` shows an item with parent S04.", "[]")
	writeCheckTool(t, h.W, "slicer", "exit 0")
	gitRun(t, h.P, "init", "-q", "-b", "main")
	gitRun(t, h.W, "init", "-q", "-b", "main")
	gitRun(t, h.W, "add", "-A")
	gitRun(t, h.W, "-c", "user.name=Test", "-c", "user.email=test@example.invalid", "commit", "-qm", "seed")
	writeFile(t, filepath.Join(h.W, "internal", "x", "x.go"), "package x\n")
	e, err := New(context.Background(), h.deps, h.cfg)
	if err != nil {
		t.Fatal(err)
	}
	e.d.GitBin = "git"
	key, err := e.checkTreeKey(context.Background(), h.W)
	if err != nil || key == "" {
		t.Fatalf("checkTreeKey = %q, %v", key, err)
	}
	// Seed a green project check for the same command and tree key. The real
	// round check would itself be red on missing children (S1757), so seed
	// the record the S1555 reuse would otherwise take.
	if err := e.run.Update(func(rr *runrec.Record) {
		rr.Checks = append(rr.Checks, runrec.CheckRecord{Round: rr.Round, Command: "slicer list --json --lean", OK: true, TreeSHA256: key, Log: "seeded"})
	}); err != nil {
		t.Fatal(err)
	}
	if _, paused, err := e.runSliceChecks(context.Background(), e.Snapshot(), runrec.StateGate, "slice-checks", false); err != nil || paused {
		t.Fatalf("runSliceChecks: paused=%v err=%v", paused, err)
	}
	rows := sliceCheckRows(e)
	if len(rows) != 1 || rows[0].OK || rows[0].ReusedLog != "" {
		t.Fatalf("rows = %+v, want one red row that ran and did not reuse the project check", rows)
	}
	if calls := h.calls("slicer", "list", "--parent"); len(calls) != 1 {
		t.Errorf("children client calls = %d (%v), want 1", len(calls), calls)
	}
}

func TestSliceChecksKeepDIRInsideWordsAndQuotes(t *testing.T) {
	commands := []string{`go test -run DIRECT ./pkg`, `go test -run "DIR" ./pkg`, `gofmt -l DIRS`}
	var body string
	for _, command := range commands {
		body += "- `" + command + "`\n"
	}
	h := sliceChecksHarness(t, body)
	_, rows := runSliceCheckRows(t, h)
	if len(rows) != len(commands) {
		t.Fatalf("got %d rows, want %d: %+v", len(rows), len(commands), rows)
	}
	for i, row := range rows {
		if row.Command != commands[i] || strings.Contains(row.Command, h.W) {
			t.Errorf("row %d command = %q, want %q unchanged", i, row.Command, commands[i])
		}
	}
}
