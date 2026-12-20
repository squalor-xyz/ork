// SPDX-License-Identifier: GPL-3.0-or-later

package engine

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/squalor-xyz/ork/internal/clitest"
	"github.com/squalor-xyz/ork/internal/registry"
	"github.com/squalor-xyz/ork/internal/runrec"
)

// The check command runs in the project's own folder of the worktree (S293,
// *proposed*): a project that lives in a subfolder of its repository (the
// prism-ui case, libraries/prism-ui in the platforms repo) has its worktree
// rooted at the repository top, not at the project's folder.

const monorepoSub = "libraries/p"

// realMonorepo makes a git repository R with the project at R/libraries/p and
// a worktree W of it.
func realMonorepo(t *testing.T) (R, P, W string) {
	t.Helper()
	parallel(t)
	root := t.TempDir()
	R = filepath.Join(root, "repo")
	P = filepath.Join(R, filepath.FromSlash(monorepoSub))
	W = filepath.Join(R, ".worktrees", item)
	writeFile(t, filepath.Join(P, "README.md"), "p\n")
	gitRun(t, R, "init", "-q", "-b", "main")
	gitRun(t, R, "add", "-A")
	gitRun(t, R, "commit", "-q", "-m", "init")
	gitRun(t, R, "worktree", "add", "-q", W, "-b", item)
	return R, P, W
}

func TestCheckDirIsTheProjectFolderInAMonorepo(t *testing.T) {
	_, P, W := realMonorepo(t)
	if got := gitRun(t, P, "rev-parse", "--show-prefix"); got != monorepoSub+"/" {
		t.Fatalf("git's prefix of the project is %q, want %q", got, monorepoSub+"/")
	}
	e := &Engine{}
	got, err := e.CheckDir(context.Background(), P, W)
	if err != nil {
		t.Fatalf("CheckDir: %v", err)
	}
	if want := filepath.Join(W, "libraries", "p"); got != want {
		t.Errorf("CheckDir = %q, want %q", got, want)
	}
}

func TestCheckDirIsTheWorktreeRootWhenTheProjectIsTheRepoRoot(t *testing.T) {
	R, _, W := realMonorepo(t)
	if got := gitRun(t, R, "rev-parse", "--show-prefix"); got != "" {
		t.Fatalf("git's prefix at the repository root is %q, want empty", got)
	}
	e := &Engine{}
	got, err := e.CheckDir(context.Background(), R, W)
	if err != nil {
		t.Fatalf("CheckDir: %v", err)
	}
	if got != W {
		t.Errorf("CheckDir = %q, want the worktree %q", got, W)
	}
}

// monorepoHarness is the fake-git harness for a project whose folder is
// libraries/p of its repository. The worktree is not on disk until the
// implementer's first round (the fake git creates nothing), so the runner
// makes the project's folder there, as a real checkout has it.
func monorepoHarness(t *testing.T, mkdir bool, opts ...func(*harnessOpts)) *harness {
	t.Helper()
	return monorepoHarnessRoutes(t, mkdir, nil, opts...)
}

// subfolderOf is the project's folder in the worktree W (CheckDir, S2076).
func subfolderOf(W string) string { return filepath.Join(W, filepath.FromSlash(monorepoSub)) }

// monorepoHarnessRoutes is monorepoHarness with extra routes answered before the
// defaults. The defaults answer the slicer reads that a subfolder project sends
// to its folder in the worktree (S2076), as the worktree root answers them in
// newHarness.
func monorepoHarnessRoutes(t *testing.T, mkdir bool, extra func(P, W string) []clitest.Route, opts ...func(*harnessOpts)) *harness {
	t.Helper()
	all := append([]func(*harnessOpts){func(o *harnessOpts) {
		o.routesFor = func(P, W string) []clitest.Route {
			routes := []clitest.Route{{Tool: "git", Args: []string{"-C", P, "rev-parse", "--show-prefix"}, Stdout: monorepoSub + "/\n"}}
			if extra != nil {
				routes = append(routes, extra(P, W)...)
			}
			cd := subfolderOf(W)
			return append(routes,
				clitest.Route{Tool: "slicer", Args: []string{"show", item, "--json", "--lean", "--root", cd}, Stdout: sliceJSON()},
				clitest.Route{Tool: "slicer", Args: []string{"config", "implement_finish", "--json", "--root", cd}, Stdout: `{"key":"implement_finish","value":"done"}`},
				clitest.Route{Tool: "slicer", Args: []string{"config", "--json", "--root", cd}, Stdout: `{"changelog_path":"","changelog_entries_dir":"landed-changed"}`},
				clitest.Route{Tool: "slicer", Args: []string{"check", "--json", "--root", cd}, Stdout: `{"ok":true,"stale_render":[],"stale_sync":[],"problems":[],"warnings":[]}`},
			)
		}
	}}, opts...)
	h := newHarness(t, all...)
	if mkdir {
		h.runner.script = func(req Request, n int) (Result, error) {
			if err := os.MkdirAll(filepath.Join(h.W, "libraries", "p"), 0o755); err != nil {
				return Result{}, err
			}
			return Result{}, nil
		}
		// A real `git worktree add` checks the project's folder out too, and a
		// round reads slicer there before its role runs (S2076).
		h.deps.GitBin = worktreeAddMakesFolder(t, h.fake.Bin("git"))
	}
	return h
}

// worktreeAddMakesFolder is a git script that makes the project's folder when it
// runs `git -C P worktree add W ...`, then runs the fake git with the same arguments.
func worktreeAddMakesFolder(t *testing.T, fakeGit string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "git")
	replaceFake(t, path, "#!/bin/sh\nif [ \"$3\" = worktree ] && [ \"$4\" = add ]; then mkdir -p \"$5/"+monorepoSub+"\" || exit 1; fi\nexec '"+fakeGit+"' \"$@\"\n")
	return path
}

// pwdCheck is a check command that records its directory in log and is red
// until it has run twice, so that the S239 rerun runs it again.
func pwdCheck(log string) string {
	return fmt.Sprintf("pwd >> '%s'; test \"$(wc -l < '%s')\" -ge 2", log, log)
}

// requirePwdLog asserts that the command ran twice, both times in want.
func requirePwdLog(t *testing.T, log, want string) {
	t.Helper()
	b, err := os.ReadFile(log)
	if err != nil {
		t.Fatalf("the check command did not run: %v", err)
	}
	// The worktree is gone after a landing, so the paths are compared as
	// written: the shell's pwd keeps the PWD that Go sets from the command's dir.
	for i, line := range strings.Split(strings.TrimSpace(string(b)), "\n") {
		if line != want {
			t.Errorf("run %d was in %q, want %q", i+1, line, want)
		}
	}
	if n := strings.Count(string(b), "\n"); n != 2 {
		t.Errorf("the command ran %d times, want 2 (the run and the S239 rerun): %q", n, b)
	}
}

func TestRunChecksRunsTheCommandInTheProjectFolder(t *testing.T) {
	t.Run("round check and its rerun", func(t *testing.T) {
		log := filepath.Join(t.TempDir(), "pwd.log")
		h := monorepoHarness(t, true, func(o *harnessOpts) {
			o.project = func(p *registry.Project) { p.CheckCommand = pwdCheck(log) }
		})
		h.deps.Check = RunCheck
		e := h.start()
		rec := requireState(t, e, runrec.StateAwaitingApproval)
		if len(rec.Checks) != 1 || !rec.Checks[0].OK || rec.Checks[0].Attempts != 2 {
			t.Fatalf("checks: %+v, want one green check run twice", rec.Checks)
		}
		requirePwdLog(t, log, filepath.Join(h.W, "libraries", "p"))
	})

	t.Run("landing re-check", func(t *testing.T) {
		log := filepath.Join(t.TempDir(), "pwd.log")
		env := newLandEnv(t, subProject(monorepoSub), func(p *registry.Project) { p.CheckCommand = pwdCheck(log) })
		// The project's folder is in the base and so in the worktree.
		writeFile(t, filepath.Join(env.P, "libraries", "p", "README.md"), "p\n")
		gitRun(t, env.P, "add", "-A")
		gitRun(t, env.P, "commit", "-q", "-m", "the project")
		gitRun(t, env.W, "merge", "--ff-only", "main")
		env.moveBase("base.txt", "from main\n") // the base moves, so the landing merges and re-checks
		env.deps.Check = RunCheck
		env.e = Load(env.deps, env.proj, env.run)
		env.approve()
		rec := requireState(t, env.e, runrec.StateCommitted)
		requirePwdLog(t, log, filepath.Join(env.W, "libraries", "p"))
		if _, err := os.Stat(filepath.Join(env.store.RunDir(rec.ID), "land-checks-1.log")); err != nil {
			t.Errorf("no log of the re-check: %v", err)
		}
	})
}

// requireChecksPause checks the run paused on an error, before round 1, whose
// reason holds every part, and that neither a role nor the project command ran.
// The first round reads the slice in the project folder before its role starts
// (S2076), so a missing or unreadable folder pauses at implement.
func requireChecksPause(t *testing.T, h *harness, e *Engine, parts ...string) {
	t.Helper()
	rec := requireState(t, e, runrec.StatePaused)
	if rec.Pending == nil || rec.Pending.Kind != runrec.PendingError || rec.Pending.State != runrec.StateImplement {
		t.Errorf("pending %+v, want an error pause at implement", rec.Pending)
	}
	if got := h.runner.roles(); len(got) != 0 {
		t.Errorf("roles %v ran, want none", got)
	}
	for _, part := range parts {
		if !strings.Contains(rec.Reason, part) {
			t.Errorf("reason %q lacks %q", rec.Reason, part)
		}
	}
	if len(h.checks.calls) != 0 {
		t.Errorf("the check command ran: %q", h.checks.calls)
	}
}

func TestCheckDirMissingInTheWorktreePausesWithAReason(t *testing.T) {
	h := monorepoHarness(t, false)
	e := h.start()
	requireChecksPause(t, h, e, filepath.Join(h.W, "libraries", "p"))
}

func TestCheckDirReadErrorPausesWithAReason(t *testing.T) {
	h := newHarness(t, func(o *harnessOpts) {
		o.routesFor = func(P, W string) []clitest.Route {
			return []clitest.Route{{Tool: "git", Args: []string{"-C", P, "rev-parse", "--show-prefix"}, Exit: 128, Stderr: "fatal: not a git repository\n"}}
		}
	})
	e := h.start()
	requireChecksPause(t, h, e, "fatal: not a git repository")
}

// S295 (*proposed*): the static check of a check command. It runs `sh -n`
// only, so nothing executes.

func TestVerifyCheckMissingNamedFile(t *testing.T) {
	const cmd = "dotnet build App.slnx -c Release"
	dir := t.TempDir()
	// dotnet itself need not be installed: the first word is looked up on PATH,
	// so a fake one stands in for it.
	bin := t.TempDir()
	writeFile(t, filepath.Join(bin, "dotnet"), "#!/bin/sh\n")
	if err := os.Chmod(filepath.Join(bin, "dotnet"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))

	problems := VerifyCheck(context.Background(), dir, cmd)
	if len(problems) != 1 {
		t.Fatalf("problems %q, want one", problems)
	}
	for _, part := range []string{"App.slnx", dir, cmd} {
		if !strings.Contains(problems[0], part) {
			t.Errorf("problem %q lacks %q", problems[0], part)
		}
	}
	if strings.Contains(problems[0], "\n") {
		t.Errorf("problem %q is not one line", problems[0])
	}

	sub := filepath.Join(dir, "sub")
	writeFile(t, filepath.Join(sub, "App.slnx"), "<Solution/>\n")
	if got := VerifyCheck(context.Background(), sub, cmd); len(got) != 0 {
		t.Errorf("with sub/App.slnx and dir sub: problems %q, want none", got)
	}
	if got := VerifyCheck(context.Background(), dir, cmd); len(got) != 1 {
		t.Errorf("the file in sub does not satisfy the parent directory: problems %q, want one", got)
	}
}

// A named file before an unquoted command substitution or a here-document is
// still checked, and a substitution does not end the parse (review finding).
func TestVerifyCheckKeepsWordsBeforeSubstitutionsAndHeredocs(t *testing.T) {
	dir := t.TempDir()
	for _, cmd := range []string{
		"go build App.slnx $(true)",
		"go build App.slnx $(echo \"a b\") -c Release",
		"go build App.slnx <<'EOF'\nbody\nEOF",
		"go build App.slnx <<EOF\nbody\nEOF",
	} {
		t.Run(cmd, func(t *testing.T) {
			got := VerifyCheck(context.Background(), dir, cmd)
			if len(got) != 1 || !strings.Contains(got[0], `"App.slnx"`) {
				t.Errorf("problems %q, want one naming App.slnx", got)
			}
		})
	}
	got := VerifyCheck(context.Background(), dir, "go build ./... && nosuchtool $(true)")
	if len(got) != 1 || !strings.Contains(got[0], `"nosuchtool" not found on PATH`) {
		t.Errorf("a later command after a substitution: problems %q", got)
	}
	got = VerifyCheck(context.Background(), dir, "go build ./... && nosuchtool $(true) && nosuchtool2 test")
	if len(got) != 2 {
		t.Errorf("commands after a substitution: problems %q, want both tools", got)
	}
	// A real subshell still ends the parse.
	if got := VerifyCheck(context.Background(), dir, "go build ./... && (nosuchtool test)"); len(got) != 0 {
		t.Errorf("a subshell: problems %q, want none", got)
	}
}

func TestVerifyCheckFirstWordNotFound(t *testing.T) {
	dir := t.TempDir()
	got := VerifyCheck(context.Background(), dir, "nosuchtool test")
	if len(got) != 1 || !strings.Contains(got[0], `"nosuchtool" not found on PATH`) {
		t.Errorf("problems %q, want %q not found on PATH", got, "nosuchtool")
	}
	got = VerifyCheck(context.Background(), dir, "./run-tests.sh")
	if len(got) != 1 || !strings.Contains(got[0], `"./run-tests.sh" not found in `+dir) {
		t.Errorf("problems %q, want ./run-tests.sh not found in %s", got, dir)
	}
	writeFile(t, filepath.Join(dir, "run-tests.sh"), "#!/bin/sh\n")
	got = VerifyCheck(context.Background(), dir, "./run-tests.sh")
	if len(got) != 1 || !strings.Contains(got[0], `"./run-tests.sh" not executable`) {
		t.Errorf("a file that is not executable: problems %q", got)
	}
	if err := os.Chmod(filepath.Join(dir, "run-tests.sh"), 0o755); err != nil {
		t.Fatal(err)
	}
	if got := VerifyCheck(context.Background(), dir, "./run-tests.sh"); len(got) != 0 {
		t.Errorf("an executable script: problems %q, want none", got)
	}
}

func TestVerifyCheckLaterCommands(t *testing.T) {
	dir := t.TempDir()
	// A later command's word is looked up on PATH...
	got := VerifyCheck(context.Background(), dir, "go vet ./... && nosuchtool test")
	if len(got) != 1 || !strings.Contains(got[0], `"nosuchtool" not found on PATH`) {
		t.Errorf("a later command: problems %q", got)
	}
	// ...but a path may be built by an earlier step, so it is not looked for.
	if got := VerifyCheck(context.Background(), dir, "go build ./... && ./bin/app"); len(got) != 0 {
		t.Errorf("a path after an earlier command: problems %q, want none", got)
	}
}

func TestVerifyCheckIgnoresFlagsGlobsAndModules(t *testing.T) {
	dir := t.TempDir()
	for _, cmd := range []string{
		"python3 -m unittest discover -s tests -p 'test*.py'",
		"go test ./...",
		"go test ./internal/... -run TestA/sub",
		"python3 -m unittest tests.test_x",
		"python3 -m unittest tests.unit.deep",
		"git diff origin/main",
		"go test --filter FullyQualifiedName~A.B.C -p:Configuration=Release",
		"go build -o bin/app ./...",
		"go test -coverprofile cover.out ./...",
		"echo done > out.log 2>&1",
		"go test ./... 2>&1",
		"go test ./... &> out.log",
		"go test ./...  # see notes.md",
		"MODE=test.cfg go test ./...",
		"PATH=./bin:$PATH nosuchtool test",
		"go test $PKGS",
		`go test "$(pwd)/x.go"`,
		"mkdir -p build.d && touch build.d/x.log",
	} {
		t.Run(cmd, func(t *testing.T) {
			if got := VerifyCheck(context.Background(), dir, cmd); len(got) != 0 {
				t.Errorf("problems %q, want none", got)
			}
		})
	}
}

// The shell words that start a command that is not a program (moved from the
// doctor's test of its first-word parser): they are never looked up.
func TestVerifyCheckSkipsShellWords(t *testing.T) {
	words := strings.Fields("! { } case do done elif else esac fi for if in then until while . : break continue eval exec exit export readonly return set shift times trap unset cd command time")
	words = append(words, "$TOOL", "${TOOL}", "$(printf tool)", "`printf tool`", "~/bin/check", "~someone/bin/check")
	for _, word := range words {
		t.Run(word, func(t *testing.T) {
			if got := VerifyCheck(context.Background(), t.TempDir(), "MODE=test "+word); len(got) != 0 {
				t.Fatalf("shell word %q must skip lookup, got %q", word, got)
			}
		})
	}
	for _, command := range []string{"if :; then :; fi", "{ :; }", ". ./missing-script", "cd /missing-dir", "command missing-check-tool", `"$TOOL"`, "`printf tool`", "~/bin/check", "cd sub && ./missing", "(cd sub && ./missing)", "cat <<EOF\nEOF"} {
		t.Run(command, func(t *testing.T) {
			if got := VerifyCheck(context.Background(), t.TempDir(), command); len(got) != 0 {
				t.Fatalf("problems %q, want none", got)
			}
		})
	}
}

func TestVerifyCheckShellSyntax(t *testing.T) {
	got := VerifyCheck(context.Background(), t.TempDir(), "go test (")
	if len(got) != 1 || !strings.Contains(strings.ToLower(got[0]), "syntax") || !strings.Contains(got[0], "(command: go test ()") {
		t.Errorf("problems %q, want one syntax problem naming the command", got)
	}
}

func TestVerifyCheckRunsNothing(t *testing.T) {
	dir := t.TempDir()
	// The check runs in dir, and so would a command that ran by mistake.
	t.Chdir(dir)
	VerifyCheck(context.Background(), dir, "touch MARK && false")
	VerifyCheck(context.Background(), dir, "touch MARK2 $(touch MARK3) `touch MARK4`")
	for _, name := range []string{"MARK", "MARK2", "MARK3", "MARK4"} {
		if _, err := os.Stat(filepath.Join(dir, name)); err == nil {
			t.Errorf("%s exists: the command ran", name)
		}
	}
}

func TestCheckLogNamesTheDirectory(t *testing.T) {
	const cmd = "go test ./..."
	t.Run("in a subfolder", func(t *testing.T) {
		h := monorepoHarness(t, true)
		h.checks.outputs = []CheckOutput{{Output: "FAIL one\n"}, {OK: true, Output: "ok\n"}}
		e := h.start()
		rec := requireState(t, e, runrec.StateAwaitingApproval)
		log := h.readReport(rec, "checks-1.log")
		if want := "$ " + cmd + "\n(in libraries/p)\nFAIL one\n"; !strings.HasPrefix(log, want) {
			t.Errorf("the log starts %q, want %q", log[:min(len(log), len(want))], want)
		}
		if want := "\n\n$ " + cmd + rerunMarker + "\n(in libraries/p)\nok\n"; !strings.Contains(log, want) {
			t.Errorf("the rerun heading is not followed by the directory:\n%s", log)
		}
	})
	t.Run("at the repository root", func(t *testing.T) {
		h := newHarness(t)
		e := h.start()
		rec := requireState(t, e, runrec.StateAwaitingApproval)
		log := h.readReport(rec, "checks-1.log")
		if want := "$ " + cmd + "\nok  \tall packages\n"; !strings.HasPrefix(log, want) {
			t.Errorf("the log starts %q, want %q", log[:min(len(log), len(want))], want)
		}
		if strings.Contains(log, "(in ") {
			t.Errorf("the log names a directory for a project at the repository root:\n%s", log)
		}
	})
}

// S1641 (*proposed*): a check that exits 127 names the tool it could not find.
func TestRunCheckNamesAMissingTool(t *testing.T) {
	dir := t.TempDir()
	res, err := RunCheck(context.Background(), dir, "no-such-tool-s1641 build", time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	if res.OK || res.MissingTool != "no-such-tool-s1641" {
		t.Errorf("a missing tool: OK %v, MissingTool %q", res.OK, res.MissingTool)
	}
	res, err = RunCheck(context.Background(), dir, "sh -c 'exit 1'", time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	if res.OK || res.MissingTool != "" {
		t.Errorf("an ordinary red check: OK %v, MissingTool %q", res.OK, res.MissingTool)
	}
	// adj 1113 (checks.missing-tool-scope): a name with a slash is a path, not
	// a tool the PATH could supply. It stays an ordinary red result.
	res, err = RunCheck(context.Background(), dir, "./no-such-s1641", time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	if res.OK || res.MissingTool != "" {
		t.Errorf("a missing path: OK %v, MissingTool %q", res.OK, res.MissingTool)
	}
	res, err = RunCheck(context.Background(), dir, "true && ./no-such-s1641 x", time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	if res.OK || res.MissingTool != "" {
		t.Errorf("a missing path after another command: OK %v, MissingTool %q", res.OK, res.MissingTool)
	}
	for _, tc := range []struct{ name, command, output, want string }{
		{"dash path", "make && ./x.sh", "sh: 1: ./x.sh: not found\n", "./x.sh"},
		{"bash path", "make && ./x.sh", "sh: ./x.sh: No such file or directory\n", "./x.sh"},
		{"bash path with a line", "make && ./x.sh", "sh: line 1: ./x.sh: No such file or directory\n", "./x.sh"},
		{"dash", "make && dotnet build", "sh: 1: dotnet: not found\n", "dotnet"},
		{"bash", "make && dotnet build", "sh: dotnet: command not found\n", "dotnet"},
		{"bash with a line", "make && dotnet build", "sh: line 1: dotnet: command not found\n", "dotnet"},
		{"later line", "make && dotnet build", "building\nsh: 1: dotnet: not found\n", "dotnet"},
		{"no line", "dotnet build", "boom\n", "dotnet"},
		{"no line, other tool", "make test", "sh: 1: dotnet: not found extra\n", "make"},
	} {
		if got := missingToolName(tc.command, tc.output); got != tc.want {
			t.Errorf("%s: missingToolName = %q, want %q", tc.name, got, tc.want)
		}
	}
}

// S1151 (*proposed*): a check result carries the exit status of a red command,
// so a round can tell an exit 2 that asks for the check command from any other.
func TestRunCheckReportsTheExitCode(t *testing.T) {
	dir := t.TempDir()
	res, err := RunCheck(context.Background(), dir, "sh -c 'exit 2'", time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	if res.OK || res.ExitCode != 2 {
		t.Errorf("an exit 2 check: OK %v, ExitCode %d", res.OK, res.ExitCode)
	}
	res, err = RunCheck(context.Background(), dir, "sh -c 'exit 0'", time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	if !res.OK || res.ExitCode != 0 {
		t.Errorf("an exit 0 check: OK %v, ExitCode %d", res.OK, res.ExitCode)
	}
}

// adj 1113 (checks.missing-tool-scope): the pause shows the shell's "not found"
// line, else the end of the output.
func TestMissingToolDetail(t *testing.T) {
	if got := missingToolDetail("building\nsh: 1: dotnet: not found\nexit 127\n"); got != "sh: 1: dotnet: not found" {
		t.Errorf("the shell line: %q", got)
	}
	if got := missingToolDetail("boom\nwent  wrong\nexit 127\n"); got != "boom went wrong exit 127" {
		t.Errorf("no shell line, the output on one line: %q", got)
	}
	long := strings.Repeat("x", 2000) + "END"
	if got := missingToolDetail(long); !strings.HasSuffix(got, "END") || len(got) > 400 {
		t.Errorf("a long output keeps its end: %d bytes", len(got))
	}
	if got := missingToolDetail("\n"); got != "" {
		t.Errorf("no output: %q", got)
	}
	if got := MissingToolReason("dotnet", "sh: 1: dotnet: not found"); !strings.HasSuffix(got, "; output: sh: 1: dotnet: not found") {
		t.Errorf("reason: %q", got)
	}
	if got := MissingToolReason("dotnet", ""); strings.Contains(got, "output:") {
		t.Errorf("no detail, no output clause: %q", got)
	}
}

// S1674 (*proposed*): a command that never started says (not found), not
// (exit 127), since no exit code happened.
func TestNotStartedReasonSaysNotFound(t *testing.T) {
	got := NotStartedReason("dotnet", "")
	if !strings.HasPrefix(got, "dotnet was not found on the daemon's PATH (not found)") {
		t.Errorf("reason: %q", got)
	}
	if strings.Contains(got, "exit 127") {
		t.Errorf("a command that never started has no exit code: %q", got)
	}
	if !strings.Contains(got, "ork daemon restart") {
		t.Errorf("reason lost the fix: %q", got)
	}
}
