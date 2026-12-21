// SPDX-License-Identifier: GPL-3.0-or-later

package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// runSplitApp is apiFixture with ORK_ALLOWLIST set to allowlist, one entry per
// line (S1380, adj 1379).
func runSplitApp(t *testing.T, allowlist string) *App {
	t.Helper()
	app := apiFixture(t)
	app.Getenv = func(k string) string {
		if k == "ORK_ALLOWLIST" {
			return allowlist
		}
		return ""
	}
	return app
}

// TestAPIRunSplitAdmitted checks that a command the role's allowlist admits runs
// and prints its stdout, its stderr and its exit code under labels, exiting 0
// (S1380, adj 1381).
func TestAPIRunSplitAdmitted(t *testing.T) {
	app := runSplitApp(t, "Read\nBash(echo *)")
	code, stdout, stderr := run(t, app, "api", "run-split", "echo", "hi")
	if code != ExitOK || stderr != "" {
		t.Fatalf("exit %d, stderr %q", code, stderr)
	}
	if want := "stdout:\nhi\nstderr:\nexit: 0\n"; stdout != want {
		t.Fatalf("stdout %q, want %q", stdout, want)
	}
}

// TestAPIRunSplitStreams checks that the stdout and the stderr of a command that
// writes to both are printed under their own labels, never mixed (S1380).
func TestAPIRunSplitStreams(t *testing.T) {
	app := runSplitApp(t, "Bash(sh -c *)")
	code, stdout, stderr := run(t, app, "api", "run-split", "sh", "-c", "echo out1; echo err1 >&2; echo out2")
	if code != ExitOK || stderr != "" {
		t.Fatalf("exit %d, stderr %q", code, stderr)
	}
	if want := "stdout:\nout1\nout2\nstderr:\nerr1\nexit: 0\n"; stdout != want {
		t.Fatalf("stdout %q, want %q", stdout, want)
	}
}

// TestAPIRunSplitExitCode checks that a command that exits 3, or is killed by a
// signal, keeps its stdout, prints its exit code and makes ork api run-split exit
// 1 (S1380).
func TestAPIRunSplitExitCode(t *testing.T) {
	for _, tc := range []struct{ name, script, exit string }{
		{"exit 3", "echo out; exit 3", "exit: 3"},
		{"killed by signal", "echo out; kill -9 $$", "exit: -1"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			app := runSplitApp(t, "Bash(sh -c *)")
			code, stdout, _ := run(t, app, "api", "run-split", "sh", "-c", tc.script)
			if code != ExitFailure {
				t.Fatalf("exit %d, want %d", code, ExitFailure)
			}
			if want := "stdout:\nout\nstderr:\n" + tc.exit + "\n"; stdout != want {
				t.Fatalf("stdout %q, want %q", stdout, want)
			}
		})
	}
}

// TestAPIRunSplitTimeout checks that a command that passes its deadline keeps the
// stdout it printed, prints the timeout line before the streams in text mode and
// exits 1 (S1380).
func TestAPIRunSplitTimeout(t *testing.T) {
	saved := apiRunSplitTimeout
	apiRunSplitTimeout = 300 * time.Millisecond
	t.Cleanup(func() { apiRunSplitTimeout = saved })
	app := runSplitApp(t, "Bash(sh -c *)")
	code, stdout, _ := run(t, app, "api", "run-split", "sh", "-c", "echo out; sleep 30")
	if code != ExitFailure || !strings.HasPrefix(stdout, "run-split: ") || !strings.HasSuffix(stdout, "timed out after 300ms\nstdout:\nout\nstderr:\nexit: -1\n") {
		t.Fatalf("exit %d, stdout %q; want exit %d, the timeout line and the streams", code, stdout, ExitFailure)
	}
}

// TestAPIRunSplitJSON checks that --json prints one object with stdout, stderr
// and exit (S1380, adj 1381).
func TestAPIRunSplitJSON(t *testing.T) {
	app := runSplitApp(t, "Bash(sh -c *)")
	code, stdout, stderr := run(t, app, "api", "run-split", "--json", "sh", "-c", "echo out; echo err >&2")
	if code != ExitOK || stderr != "" {
		t.Fatalf("exit %d, stderr %q", code, stderr)
	}
	var doc struct {
		Stdout string `json:"stdout"`
		Stderr string `json:"stderr"`
		Exit   int    `json:"exit"`
	}
	mustJSON(t, stdout, &doc)
	if doc.Stdout != "out\n" || doc.Stderr != "err\n" || doc.Exit != 0 {
		t.Fatalf("doc %+v", doc)
	}
	// A --json after CMD belongs to CMD: the output stays labeled text (S1380).
	code, stdout, stderr = run(t, runSplitApp(t, "Bash(echo *)"), "api", "run-split", "echo", "hi", "--json")
	if code != ExitOK || stderr != "" || stdout != "stdout:\nhi --json\nstderr:\nexit: 0\n" {
		t.Fatalf("exit %d, stdout %q, stderr %q; want labeled text with the flag passed to echo", code, stdout, stderr)
	}
}

// TestAPIRunSplitDenied checks that a command the allowlist does not admit is not
// run: it prints the reason and exits 1, and the file it would change is left as
// it was (S1380, adj 1379). An unset allowlist admits nothing.
func TestAPIRunSplitDenied(t *testing.T) {
	for _, tc := range []struct {
		name, allowlist string
		args            []string
	}{
		{"not admitted", "Bash(echo *)", []string{"touch", "made.txt"}},
		{"unset", "", []string{"touch", "made.txt"}},
		{"rm not admitted", "Bash(echo *)", []string{"rm", "victim.txt"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			app := runSplitApp(t, tc.allowlist)
			dir, err := app.Getwd()
			if err != nil {
				t.Fatal(err)
			}
			victim := filepath.Join(dir, "victim.txt")
			if err := os.WriteFile(victim, []byte("keep"), 0o644); err != nil {
				t.Fatal(err)
			}
			code, stdout, _ := run(t, app, append([]string{"api", "run-split"}, tc.args...)...)
			if code != ExitFailure || !strings.HasPrefix(stdout, "not run: ") {
				t.Fatalf("exit %d, stdout %q; want exit %d and a not run reason", code, stdout, ExitFailure)
			}
			if _, err := os.Stat(filepath.Join(dir, "made.txt")); !os.IsNotExist(err) {
				t.Fatalf("the denied command created made.txt: %v", err)
			}
			if got, err := os.ReadFile(victim); err != nil || string(got) != "keep" {
				t.Fatalf("victim.txt = %q, %v; the denied command changed it", got, err)
			}
		})
	}
}

// TestAPIRunSplitNoShell checks that an argument such as ; or > reaches the
// command as a literal word: no second command runs and no redirect is made
// (S1380).
func TestAPIRunSplitNoShell(t *testing.T) {
	app := runSplitApp(t, "Bash(echo *)")
	dir, err := app.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	code, stdout, stderr := run(t, app, "api", "run-split", "echo", "hi", ";", "touch", "made.txt", ">", "made2.txt")
	if code != ExitOK || stderr != "" {
		t.Fatalf("exit %d, stderr %q", code, stderr)
	}
	if want := "stdout:\nhi ; touch made.txt > made2.txt\nstderr:\nexit: 0\n"; stdout != want {
		t.Fatalf("stdout %q, want %q", stdout, want)
	}
	for _, name := range []string{"made.txt", "made2.txt"} {
		if _, err := os.Stat(filepath.Join(dir, name)); !os.IsNotExist(err) {
			t.Fatalf("%s exists: %v", name, err)
		}
	}
}

// TestAPIRunSplitCannotStart checks that a command the allowlist admits but that
// does not exist prints the error and exits 1 (S1380).
func TestAPIRunSplitCannotStart(t *testing.T) {
	app := runSplitApp(t, "Bash(no-such-command-s1380)")
	code, stdout, _ := run(t, app, "api", "run-split", "no-such-command-s1380")
	if code != ExitFailure || !strings.Contains(stdout, "no-such-command-s1380") {
		t.Fatalf("exit %d, stdout %q; want exit %d and the error", code, stdout, ExitFailure)
	}
}

// TestAPIRunSplitNeedsCmd checks that api run-split with no CMD is a usage error
// (S1380).
func TestAPIRunSplitNeedsCmd(t *testing.T) {
	app := runSplitApp(t, "Bash(echo *)")
	code, _, stderr := run(t, app, "api", "run-split")
	if code != ExitUsage || !strings.Contains(stderr, "api run-split needs a CMD") {
		t.Fatalf("exit %d, stderr %q; want exit %d with the usage message", code, stderr, ExitUsage)
	}
}
