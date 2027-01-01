// SPDX-License-Identifier: GPL-3.0-or-later

package engine

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestParseTestRuns(t *testing.T) {
	for _, tc := range []struct {
		name     string
		report   string
		runs     []testRun
		unparsed []string
	}{
		{"one request", "Test run: go -C DIR test -run TestA ./...", []testRun{{"go -C DIR test -run TestA ./..."}}, nil},
		{"list markers", "- Test run: go vet ./...\n1. Test run: gofmt -l .\n", []testRun{{"go vet ./..."}, {"gofmt -l ."}}, nil},
		{"carriage return", "Test run: go vet ./...\r\n", []testRun{{"go vet ./..."}}, nil},
		{"duplicate dropped, order kept", "Test run: go vet ./...\nTest run: go test ./...\nTest run: go vet ./...\n", []testRun{{"go vet ./..."}, {"go test ./..."}}, nil},
		{"empty command unparsed", "Test run:   \n", nil, []string{"Test run:"}},
		{"backticks around the command", "Test run: `go test ./other`\n", []testRun{{"go test ./other"}}, nil},
		{"empty backticks unparsed", "Test run: ``\n", nil, []string{"Test run: ``"}},
		{"inner backticks kept", "Test run: `a` `b`\n", []testRun{{"`a` `b`"}}, nil},
		{"not at the start", "The check failed; Test run: go vet ./... was not run.\n", nil, nil},
		{"limit keeps the first", "Test run: a\nTest run: b\nTest run: c\nTest run: d\nTest run: e\nTest run: f\n", []testRun{{"a"}, {"b"}, {"c"}, {"d"}, {"e"}}, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			runs, unparsed := parseTestRuns(tc.report)
			if !reflect.DeepEqual(runs, tc.runs) || !reflect.DeepEqual(unparsed, tc.unparsed) {
				t.Errorf("parseTestRuns = %+v, %q; want %+v, %q", runs, unparsed, tc.runs, tc.unparsed)
			}
		})
	}
}

// TestRunTestRequestsRunsOnlyCheckRows: a requested line that equals a Check row
// runs in the worktree, a DIR placeholder matches its worktree path, and any
// other line is named as not a Check row and does not run.
func TestRunTestRequestsRunsOnlyCheckRows(t *testing.T) {
	h := sliceChecksHarness(t, "- `go test ./pkg`\n- `go -C DIR vet ./...`\n- `go vet ./pkg && go test ./pkg`\n- `test -z \"$(gofmt -l .)\"`")
	writeFile(t, filepath.Join(h.W, "keep.txt"), "kept\n")
	e, err := New(context.Background(), h.deps, h.cfg)
	if err != nil {
		t.Fatal(err)
	}
	rec := e.Snapshot()
	report := strings.Join([]string{
		"Test run: rm -rf .",
		"Test run: rm keep.txt",
		"Test run: go -C DIR vet ./...",
		"Test run: go vet ./pkg && go test ./pkg",
		"Test run: test -z \"$(gofmt -l .)\"",
	}, "\n")
	if err := e.runTestRequests(context.Background(), rec, report); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(filepath.Join(e.run.Dir(), fmt.Sprintf("testruns-%d.md", rec.Round)))
	if err != nil {
		t.Fatal(err)
	}
	got := string(b)
	for _, want := range []string{
		"Command: go -C " + h.W + " vet ./...\nResult: exit 0\n",
		h.W + "::-C " + h.W + " vet ./...",
		"Command: rm -rf .\nResult: not a Check row of this slice; not run\n",
		"Command: rm keep.txt\nResult: not a Check row of this slice; not run\n",
		"Command: go vet ./pkg && go test ./pkg\nResult: exit 0\n",
		"Command: test -z \"$(gofmt -l .)\"\nResult: exit 1\n",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("result file lacks %q:\n%s", want, got)
		}
	}
	if _, err := os.Stat(filepath.Join(h.W, "keep.txt")); err != nil {
		t.Errorf("a line that is not a Check row ran: %v", err)
	}
}

// TestRunTestRequestsRefusesALineOrkDoesNotRun: a Check line that ork does not
// run itself is not a Check row, even when the request copies it as written
// (adj 1213). The line here pipes into tee, which ork does not run.
//
// ork:passes-on-base
func TestRunTestRequestsRefusesALineOrkDoesNotRun(t *testing.T) {
	h := sliceChecksHarness(t, "- `go test ./pkg | tee log`")
	e, err := New(context.Background(), h.deps, h.cfg)
	if err != nil {
		t.Fatal(err)
	}
	rec := e.Snapshot()
	if err := e.runTestRequests(context.Background(), rec, "Test run: go test ./pkg | tee log\n"); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(filepath.Join(e.run.Dir(), fmt.Sprintf("testruns-%d.md", rec.Round)))
	if err != nil {
		t.Fatal(err)
	}
	if want := "Command: go test ./pkg | tee log\nResult: not a Check row of this slice; not run\n"; !strings.Contains(string(b), want) {
		t.Errorf("result file lacks %q:\n%s", want, b)
	}
}

// TestRunTestRequestsRecordsANonzeroExit: a requested row that exits nonzero is
// recorded with its exit status and the output it printed.
func TestRunTestRequestsRecordsANonzeroExit(t *testing.T) {
	h := sliceChecksHarness(t, "- `go vet ./pkg`")
	writeCheckTool(t, h.W, "go", "echo boom\nexit 3")
	e, err := New(context.Background(), h.deps, h.cfg)
	if err != nil {
		t.Fatal(err)
	}
	rec := e.Snapshot()
	if err := e.runTestRequests(context.Background(), rec, "Test run: go vet ./pkg\n"); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(filepath.Join(e.run.Dir(), fmt.Sprintf("testruns-%d.md", rec.Round)))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"Command: go vet ./pkg\nResult: exit 3\n", "boom\n"} {
		if !strings.Contains(string(b), want) {
			t.Errorf("result file lacks %q:\n%s", want, b)
		}
	}
}

// TestSplitLeadReportIsNotReadForTestRuns: a split run's lead report is not read,
// so its Test run line runs nothing and writes no results file (S1808).
func TestSplitLeadReportIsNotReadForTestRuns(t *testing.T) {
	h, run := splitHarness(t, "M", []string{partOne, partTwo})
	run.leadReport = "Test run: go test ./pkg\n" + run.leadReport
	e := h.start()
	if _, err := os.Stat(filepath.Join(e.run.Dir(), "testruns-1.md")); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("the lead's Test run line wrote a results file: %v", err)
	}
}

// TestImplementFixRoundBriefCarriesTestRunResults: a round whose report has a
// Test run line gives the next fix round a Test runs section with the result;
// a round without one gives no such section.
func TestImplementFixRoundBriefCarriesTestRunResults(t *testing.T) {
	for _, tc := range []struct {
		name, report string
		want         bool
	}{
		{"requested", "Diff stat.\n\nTest run: go test ./pkg\n\nTests: 12 passed, 0 failed\n\n## Owner needed\n\nnone\n", true},
		{"not requested", implReport, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := sliceChecksHarness(t, "- `go test ./pkg`")
			implemented, reviewed := false, false
			h.runner.script = func(req Request, n int) (Result, error) {
				if req.Role == RoleImplementer && !implemented {
					implemented = true
					res := defaultResult(req)
					res.Report = tc.report
					return res, nil
				}
				if req.Role == RoleReviewer && !reviewed {
					reviewed = true
					return Result{Exit: ExitOK, Session: "sess-reviewer", Report: findingsReview("1. engine.go:42 drops the error.")}, nil
				}
				return Result{}, nil
			}
			h.start()
			fix := secondImplementerRequest(t, h)
			body, found := briefSection(fix.Brief, "Test runs")
			if found != tc.want {
				t.Fatalf("fix-round brief has Test runs section = %v, want %v:\n%s", found, tc.want, fix.Brief)
			}
			if tc.want && !strings.Contains(body, "Command: go test ./pkg\nResult: exit 0") {
				t.Errorf("Test runs section lacks the result:\n%s", body)
			}
		})
	}
}

// TestGofmtTestZSubstitutesDIR: in a whole test -z "$(gofmt -l DIRS)" Check line,
// DIR and a DIR/ prefix in DIRS are replaced by the worktree (S1788, adj 1566),
// both for the row ork runs and for the whole line as a Test run request.
func TestGofmtTestZSubstitutesDIR(t *testing.T) {
	const wt = "/p/.worktrees/S04"
	for _, tc := range []struct {
		name string
		line string
		want map[string]bool
	}{
		{"DIR", `test -z "$(gofmt -l DIR)"`, map[string]bool{"gofmt -l " + wt: true, `test -z "$(gofmt -l ` + wt + `)"`: true}},
		{"DIR prefix", `test -z "$(gofmt -l DIR/internal cmd)"`, map[string]bool{"gofmt -l " + wt + "/internal cmd": true, `test -z "$(gofmt -l ` + wt + `/internal cmd)"`: true}},
		{"DIRS is not the placeholder", `test -z "$(gofmt -l DIRS)"`, map[string]bool{"gofmt -l DIRS": true, `test -z "$(gofmt -l DIRS)"`: true}},
		{"leaves the worktree", `test -z "$(gofmt -l DIR/../x)"`, map[string]bool{}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := requestableCommands(checksSpec("- `"+tc.line+"`"), wt, wt)
			if !reflect.DeepEqual(got, tc.want) {
				t.Errorf("requestableCommands(%q) = %v; want %v", tc.line, got, tc.want)
			}
		})
	}
}
