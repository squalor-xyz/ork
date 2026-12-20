// SPDX-License-Identifier: GPL-3.0-or-later

package engine

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/squalor-xyz/ork/internal/runrec"
)

// testRun is one `Test run: COMMAND` request of an implementer report: a Check
// row the implementer could not run in its sandbox (S1808, adj 1212, adj 1213,
// adj 1214). ork runs it outside the sandbox when it equals a Check row.
type testRun struct{ Command string }

// testRunLimit is the most requests one report may make. A report past it keeps
// the first ones.
const testRunLimit = 5

// testRunLine matches the start of a Test run line, after the optional list
// marker that timedEventLine allows. Group 1 is the command.
var testRunLine = regexp.MustCompile(`^(?:(?:[-*+]|\d+[.)])[ \t]+)?Test run:(.*)$`)

// testRunExitLine matches the exit line that runCheckEnv appends to the output
// of a run that exits nonzero.
var testRunExitLine = regexp.MustCompile(`\nexit (-?\d+)\n$`)

// parseTestRuns reads the Test run lines of a report, in report order. A line
// with an empty command is returned trimmed in unparsed. An exact repeat of a
// command is dropped, and at most testRunLimit requests are kept.
func parseTestRuns(report string) (runs []testRun, unparsed []string) {
	seen := map[string]bool{}
	for _, line := range strings.Split(report, "\n") {
		m := testRunLine.FindStringSubmatch(line)
		if m == nil {
			continue
		}
		command := unwrapCommand(strings.TrimSpace(m[1]))
		if command == "" {
			unparsed = append(unparsed, strings.TrimSpace(line))
			continue
		}
		if seen[command] || len(runs) >= testRunLimit {
			continue
		}
		seen[command] = true
		runs = append(runs, testRun{Command: command})
	}
	return runs, unparsed
}

// unwrapCommand drops one pair of backticks that encloses the whole command, so a
// command the implementer copied from a Check line in backticks still matches.
func unwrapCommand(command string) string {
	if len(command) >= 2 && command[0] == '`' && command[len(command)-1] == '`' {
		if inner := command[1 : len(command)-1]; !strings.Contains(inner, "`") {
			return strings.TrimSpace(inner)
		}
	}
	return command
}

// requestableCommands is the commands a Test run request may name (adj 1213): each
// Check row that ork runs, and each whole Check line that ork runs as written. Both
// have DIR replaced with the worktree path. A line copied from the slice matches
// even where ork splits or rewrites it into rows. cited are the paths a row may
// take outside the worktree (S1206).
func requestableCommands(raw, worktree, dir string, cited ...string) map[string]bool {
	ok := map[string]bool{}
	for _, row := range sliceChecks(raw, worktree, dir, cited...) {
		if row.notRun == "" {
			ok[row.command] = true
		}
	}
	for _, line := range sliceCheckCommands(raw) {
		command := substituteWorktreeDir(line.command, worktree)
		if checkRunByOrk(command, worktree, dir, cited...) {
			ok[command] = true
		}
	}
	return ok
}

// runTestRequests runs the Check rows that the implementer's report asks for,
// outside its sandbox (S1808). A request runs only when it equals a Check row of
// the slice, after the DIR placeholder is replaced with the worktree path; any
// other request is named as not a Check row and does not run. The results go to
// testruns-N.md in the run directory, N being the round. A report with no request
// writes no file.
func (e *Engine) runTestRequests(ctx context.Context, rec runrec.Record, report string) error {
	runs, _ := parseTestRuns(report)
	if len(runs) == 0 {
		return nil
	}
	pause := func(err error) error {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return e.pause(runrec.Pending{Kind: runrec.PendingError, State: runrec.StateImplement, Reason: "test run: " + err.Error()})
	}
	root, err := e.slicerRoot(ctx, rec)
	if err != nil {
		return pause(err)
	}
	raw, err := e.d.Slicer.ShowRaw(ctx, root, rec.Item)
	if err != nil {
		return pause(err)
	}
	if !json.Valid(raw) {
		return pause(errors.New("invalid slicer show JSON"))
	}
	dir, err := e.CheckDir(ctx, e.proj.Path, rec.Worktree)
	if err != nil {
		return pause(err)
	}
	paths, err := e.checkRowPaths(ctx, rec)
	if err != nil {
		return pause(err)
	}
	requestable := requestableCommands(string(raw), rec.Worktree, dir, paths...)
	defer e.beginWork("test-run", nil)()
	timeout := time.Duration(e.proj.CheckMinutes) * sliceCheckMinute
	if timeout <= 0 {
		timeout = 10 * time.Minute
	}
	var b strings.Builder
	for _, run := range runs {
		command := substituteWorktreeDir(run.Command, rec.Worktree)
		fmt.Fprintf(&b, "Command: %s\n", command)
		if !requestable[command] {
			b.WriteString("Result: not a Check row of this slice; not run\n\n")
			continue
		}
		out, err := runCheckEnv(ctx, dir, command, timeout, checkRowEnv(e.proj.Path, nil))
		if err != nil {
			return pause(err)
		}
		result := "exit 0"
		switch {
		case out.TimedOut:
			result = "timed out"
		case !out.OK:
			result = "failed"
			if m := testRunExitLine.FindStringSubmatch(out.Output); m != nil {
				result = "exit " + m[1]
			}
		}
		fmt.Fprintf(&b, "Result: %s\nOutput, last 40 lines:\n%s\n\n", result, lastLines(out.Output, 40))
	}
	if err := os.WriteFile(filepath.Join(e.run.Dir(), fmt.Sprintf("testruns-%d.md", rec.Round)), []byte(b.String()), 0o600); err != nil {
		return pause(err)
	}
	return nil
}

// lastLines keeps the last n lines of s, without its final newline.
func lastLines(s string, n int) string {
	lines := strings.Split(strings.TrimSuffix(s, "\n"), "\n")
	if len(lines) > n {
		lines = lines[len(lines)-n:]
	}
	return strings.Join(lines, "\n")
}

// testRunsSection is the Test runs section of a fix round's brief: the results
// of the Test run requests in the previous round's report (S1808). It is nil when
// that round left no results file.
func (e *Engine) testRunsSection(rec runrec.Record) (*BriefSection, error) {
	b, err := os.ReadFile(filepath.Join(e.run.Dir(), fmt.Sprintf("testruns-%d.md", rec.Round-1)))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &BriefSection{
		Title: "Test runs",
		Body:  "ork ran the Check rows you asked for with a `Test run:` line in your last report, outside your sandbox. The results are below.\n\n" + strings.TrimRight(string(b), "\n"),
	}, nil
}
