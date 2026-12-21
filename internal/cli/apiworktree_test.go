// SPDX-License-Identifier: GPL-3.0-or-later

package cli

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// fakeGoBuild writes a go that logs its directory and arguments, copies a stub
// binary to the -o path it is given, prints stderr and exits with exit. The
// stub prints "worktree binary ok", each of its arguments and its directory,
// touches mark and exits 3. It returns the go, the log path and the mark path.
func fakeGoBuild(t *testing.T, exit int, stderr string) (bin, log, mark string) {
	t.Helper()
	dir := t.TempDir()
	log = filepath.Join(dir, "calls")
	mark = filepath.Join(dir, "ran")
	stub := filepath.Join(dir, "stub")
	stubScript := fmt.Sprintf("#!/bin/sh\necho 'worktree binary ok'\nfor a in \"$@\"; do echo \"arg $a\"; done\npwd -P\ntouch '%s'\nexit 3\n", mark)
	if err := os.WriteFile(stub, []byte(stubScript), 0o755); err != nil {
		t.Fatal(err)
	}
	errout := filepath.Join(dir, "stderr")
	if err := os.WriteFile(errout, []byte(stderr), 0o644); err != nil {
		t.Fatal(err)
	}
	bin = filepath.Join(dir, "go")
	script := fmt.Sprintf("#!/bin/sh\npwd -P > '%s'\nfor a in \"$@\"; do printf '%%s\\n' \"$a\" >> '%s'; done\ncp '%s' \"$3\"\nchmod +x \"$3\"\ncat '%s' >&2\nexit %d\n", log, log, stub, errout, exit)
	if err := os.WriteFile(bin, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	return bin, log, mark
}

// stubOutput is what the stub from fakeGoBuild prints when it runs in dir with
// the inner arguments.
func stubOutput(dir string, inner ...string) string {
	out := "worktree binary ok\n"
	for _, a := range append([]string{"api"}, inner...) {
		out += "arg " + a + "\n"
	}
	return out + dir + "\n"
}

// TestAPIWorktreeRunsBuiltBinary checks that ork api worktree builds the
// worktree's cmd/ork, runs the built binary with api outline in the worktree,
// returns its exit code and removes the temporary directory (S1303, adj 1351).
func TestAPIWorktreeRunsBuiltBinary(t *testing.T) {
	app := apiFixture(t)
	bin, log, mark := fakeGoBuild(t, 0, "")
	app.Tools.Go = bin
	dir, err := app.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	wantDir, err := filepath.EvalSymlinks(dir)
	if err != nil {
		t.Fatal(err)
	}
	code, stdout, stderr := run(t, app, "api", "worktree", "outline", "sample.go")
	if code != 3 {
		t.Fatalf("exit %d, want the inner exit code 3; stdout %q stderr %q", code, stdout, stderr)
	}
	if want := stubOutput(wantDir, "outline", "sample.go"); stdout != want {
		t.Fatalf("stdout %q, want %q", stdout, want)
	}
	if _, err := os.Stat(mark); err != nil {
		t.Fatalf("the built binary did not run: %v", err)
	}
	gotDir, args := fakeGoCall(t, log)
	if gotDir != wantDir {
		t.Fatalf("go ran in %q, want %q", gotDir, wantDir)
	}
	if len(args) != 4 || args[0] != "build" || args[1] != "-o" || args[3] != "./cmd/ork" {
		t.Fatalf("go args = %q, want build -o DIR/ork ./cmd/ork", args)
	}
	if _, err := os.Stat(filepath.Dir(args[2])); !os.IsNotExist(err) {
		t.Errorf("the temporary directory remains: %v", err)
	}
}

// TestAPIWorktreeRejectsDisallowedSub checks that only the read-only subcommands
// are built and run: tests, worktree, no argument and an unknown name exit 2
// with the usage, and go is never called (S1303, adj 1351).
func TestAPIWorktreeRejectsDisallowedSub(t *testing.T) {
	for _, args := range [][]string{
		{"api", "worktree", "tests"},
		{"api", "worktree", "worktree"},
		{"api", "worktree"},
		{"api", "worktree", "nosuch"},
	} {
		t.Run(strings.Join(args, " "), func(t *testing.T) {
			app := apiFixture(t)
			bin, log, _ := fakeGoBuild(t, 0, "")
			app.Tools.Go = bin
			code, stdout, stderr := run(t, app, args...)
			if code != ExitUsage || !strings.Contains(stderr, "api worktree") {
				t.Fatalf("exit %d, stdout %q stderr %q; want exit %d with a usage message", code, stdout, stderr, ExitUsage)
			}
			if _, err := os.Stat(log); !os.IsNotExist(err) {
				t.Fatalf("go was called for a disallowed subcommand: %v", err)
			}
		})
	}
}

// TestAPIWorktreeRefusesRunSplit checks that run-split is refused as not a
// read-only subcommand: a usage error, and go is never called (S1380).
// ork:passes-on-base
func TestAPIWorktreeRefusesRunSplit(t *testing.T) {
	app := apiFixture(t)
	bin, log, _ := fakeGoBuild(t, 0, "")
	app.Tools.Go = bin
	code, _, stderr := run(t, app, "api", "worktree", "run-split", "echo", "hi")
	if code != ExitUsage || !strings.Contains(stderr, `"run-split" is not a read-only subcommand`) {
		t.Fatalf("exit %d, stderr %q; want exit %d with a usage message", code, stderr, ExitUsage)
	}
	if _, err := os.Stat(log); !os.IsNotExist(err) {
		t.Fatalf("go was called for run-split: %v", err)
	}
}

// TestAPIWorktreeBuildFailure checks that a failed build exits 1, prints the
// last 20 lines of its stderr (or says it printed none), does not run the inner
// command, and that a go that cannot start also exits 1 (S1303, adj 1351).
func TestAPIWorktreeBuildFailure(t *testing.T) {
	var long strings.Builder
	want := "go build exited 1; last 20 stderr lines:\n"
	for i := 1; i <= 25; i++ {
		fmt.Fprintf(&long, "line %02d\n", i)
		if i >= 7 {
			want += fmt.Sprintf("line %02d\n", i)
		}
	}
	long.WriteString("main.go:3: undefined: x\n")
	want += "main.go:3: undefined: x\n"
	for _, tc := range []struct{ name, stderr, want string }{
		{"stderr tail", long.String(), want},
		{"no stderr", "", "go build exited 1 with no stderr output.\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			app := apiFixture(t)
			bin, _, mark := fakeGoBuild(t, 1, tc.stderr)
			app.Tools.Go = bin
			code, stdout, stderr := run(t, app, "api", "worktree", "outline", "sample.go")
			if code != ExitFailure || stdout != tc.want {
				t.Fatalf("exit %d, stdout %q, want exit %d and stdout %q; stderr %q", code, stdout, ExitFailure, tc.want, stderr)
			}
			if _, err := os.Stat(mark); !os.IsNotExist(err) {
				t.Errorf("the inner command ran after a failed build: %v", err)
			}
		})
	}

	t.Run("missing go", func(t *testing.T) {
		app := apiFixture(t)
		app.Tools.Go = filepath.Join(t.TempDir(), "nosuch-go")
		code, stdout, _ := run(t, app, "api", "worktree", "outline", "sample.go")
		if code != ExitFailure || !strings.HasPrefix(stdout, "go build: ") {
			t.Fatalf("exit %d, stdout %q; want exit %d and a line that starts go build:", code, stdout, ExitFailure)
		}
	})
}

// TestAPIWorktreeUsageNamesIt checks that the ork api usage, printed with a
// refused ork api worktree call, lists the command (S1303, adj 1351).
func TestAPIWorktreeUsageNamesIt(t *testing.T) {
	_, _, stderr := run(t, apiFixture(t), "api", "worktree", "tests")
	if !strings.Contains(stderr, "  ork api worktree SUB ARGS") {
		t.Fatalf("usage lacks the worktree line:\n%s", stderr)
	}
}

// TestAPIWorktreePassesFlagsThrough checks that flags after the subcommand are
// not parsed by ork but passed to the built binary unchanged (S1303, adj 1351).
func TestAPIWorktreePassesFlagsThrough(t *testing.T) {
	for _, tc := range []struct {
		name  string
		args  []string
		inner []string
	}{
		{"match", []string{"outline", "--match", "X", "f.go"}, []string{"outline", "--match", "X", "f.go"}},
		{"json", []string{"outline", "--json", "sample.go"}, []string{"outline", "--json", "sample.go"}},
		{"json before SUB", []string{"--json", "outline", "sample.go"}, []string{"outline", "sample.go", "--json"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			app := apiFixture(t)
			bin, _, _ := fakeGoBuild(t, 0, "")
			app.Tools.Go = bin
			dir, err := app.Getwd()
			if err != nil {
				t.Fatal(err)
			}
			wantDir, err := filepath.EvalSymlinks(dir)
			if err != nil {
				t.Fatal(err)
			}
			_, stdout, stderr := run(t, app, append([]string{"api", "worktree"}, tc.args...)...)
			if want := stubOutput(wantDir, tc.inner...); stdout != want {
				t.Fatalf("stdout %q, want %q; stderr %q", stdout, want, stderr)
			}
		})
	}
}
