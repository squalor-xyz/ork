// SPDX-License-Identifier: GPL-3.0-or-later

package engine

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/squalor-xyz/ork/internal/runrec"
)

// reuseSetup is what a reuse test varies before the round check runs.
type reuseSetup struct {
	noCommit  bool // the worktree has no HEAD, so it has no tree key
	subfolder bool // the project is a subfolder of the repository
	tools     map[string]string
}

// reuseRun is a run whose round check just ran command, in a real repository so
// that the tree key follows the files. The project check is the fake of the
// harness; the slice rows run fake tools that write their calls to trace.
type reuseRun struct {
	h     *harness
	e     *Engine
	trace string
}

func newReuseRun(t *testing.T, command, body string, s reuseSetup) reuseRun {
	t.Helper()
	h := sliceChecksHarness(t, body)
	r := reuseRun{h: h, trace: filepath.Join(t.TempDir(), "trace")}
	tools := map[string]string{"go": "", "gofmt": ""}
	for name, tail := range s.tools {
		tools[name] = tail
	}
	for name, tail := range tools {
		writeCheckTool(t, h.W, name, "echo \""+name+" $*\" >> '"+r.trace+"'\n"+tail)
	}
	gitRun(t, h.P, "init", "-q", "-b", "main")
	gitRun(t, h.W, "init", "-q", "-b", "main")
	if !s.noCommit {
		gitRun(t, h.W, "add", "-A")
		gitRun(t, h.W, "-c", "user.name=Test", "-c", "user.email=test@example.invalid", "commit", "-qm", "seed")
	}
	// An untracked product file makes the round non-empty, so its checks run (S1452).
	writeFile(t, filepath.Join(h.W, "internal", "x", "x.go"), "package x\n")
	e, err := New(context.Background(), h.deps, h.cfg)
	if err != nil {
		t.Fatal(err)
	}
	e.d.GitBin = "git"
	e.proj.CheckCommand = command
	if s.subfolder {
		for _, root := range []string{h.P, h.W} {
			if err := os.MkdirAll(filepath.Join(root, "sub"), 0o755); err != nil {
				t.Fatal(err)
			}
		}
		e.proj.Path = filepath.Join(h.P, "sub")
	}
	if err := e.run.Update(func(rr *runrec.Record) { rr.State = runrec.StateChecks }); err != nil {
		t.Fatal(err)
	}
	if err := e.checks(context.Background()); err != nil {
		t.Fatal(err)
	}
	if rec := e.Snapshot(); rec.State == runrec.StatePaused || len(rec.Checks) == 0 {
		t.Fatalf("round check: state %s, pending %+v, checks %+v", rec.State, rec.Pending, rec.Checks)
	}
	r.e = e
	return r
}

func (r reuseRun) sliceRows(t *testing.T) []runrec.CheckRecord {
	t.Helper()
	if _, paused, err := r.e.runSliceChecks(context.Background(), r.e.Snapshot(), runrec.StateGate, "slice-checks", false); err != nil || paused {
		t.Fatalf("runSliceChecks: paused=%v err=%v", paused, err)
	}
	return sliceCheckRows(r.e)
}

// ran is the slice row commands that ran a tool.
func (r reuseRun) ran(t *testing.T) []string {
	t.Helper()
	return traceLines(t, r.trace)
}

func traceLines(t *testing.T, path string) []string {
	t.Helper()
	b, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		t.Fatal(err)
	}
	return strings.Split(strings.TrimSuffix(string(b), "\n"), "\n")
}

// requireRan says the one slice row ran its tool and reused nothing.
func (r reuseRun) requireRan(t *testing.T) {
	t.Helper()
	rows := r.sliceRows(t)
	if len(rows) != 1 || rows[0].ReusedLog != "" || rows[0].NotRun != "" {
		t.Errorf("rows = %+v, want one row that ran", rows)
	}
	if got := r.ran(t); len(got) == 0 {
		t.Errorf("the slice row did not run: rows %+v", rows)
	}
}

const reuseProject = "go vet ./... && go test ./..."

func TestChainParts(t *testing.T) {
	whole := func(c string) []string { return []string{c} }
	type chainCase struct {
		command string
		want    []string
	}
	cases := []chainCase{
		{`go vet ./... && go test ./... && test -z "$(gofmt -l .)"`, []string{"go vet ./...", "go test ./...", `test -z "$(gofmt -l .)"`}},
		{"go test ./...", whole("go test ./...")},
		{"  go vet ./...   &&    go test ./...  ", []string{"go vet ./...", "go test ./..."}},
		{`test -z "$(ls | wc -l; true)" && go test ./...`, []string{`test -z "$(ls | wc -l; true)"`, "go test ./..."}},
		{"x=$(a && b) c && go test ./...", []string{"x=$(a && b) c", "go test ./..."}},
		{"x=$( (a) && b ) c && go vet", []string{"x=$( (a) && b ) c", "go vet"}},
		{`echo 'a && go test ./... && b'`, whole(`echo 'a && go test ./... && b'`)},
		{`echo ")" "$(echo ")" && true)" && go vet`, []string{`echo ")" "$(echo ")" && true)"`, "go vet"}},
		{`echo \; && go vet`, []string{`echo \;`, "go vet"}},
		{"CGO_ENABLED=0 go build ./... && go vet", []string{"CGO_ENABLED=0 go build ./...", "go vet"}},
	}
	// Each of these may leave a part not run, or run it somewhere else.
	for _, command := range []string{
		"go vet ./... || go test ./...",
		"true || go vet ./... && go test ./...",
		"go vet ./...; go test ./...",
		"go vet ./... && false; go test ./... && true",
		"go test ./... | tee log && go vet ./...",
		"go vet ./... &&\ngo test ./...",
		"go vet ./... && go test ./... &",
		"true # && go test ./...",
		"true && (cd sub && go test ./...)",
		"cd sub && go test ./...",
		"export GOFLAGS=-short && go test ./...",
		"GOFLAGS=-short && go test ./...",
		`GOFLAGS="-short -race" && go test ./...`,
		"exit 0 && go test ./...",
		"pushd sub && go test ./...",
		"popd && go test ./...",
		"unset GOFLAGS && go test ./...",
		"set -n && go test ./...",
		"source env.sh && go test ./...",
		". ./env.sh && go test ./...",
		"eval $SETUP && go test ./...",
		"exec true && go test ./...",
		"return 0 && go test ./...",
		"test -d x && `true && go test ./...`",
		"go vet ./... && echo 'open",
		"go vet ./... &&",
		// The command word is behind a prefix, or is not written plainly.
		"CDPATH= cd sub && go test ./...",
		"command cd sub && go test ./...",
		"X=1 exec true && go test ./...",
		"readonly GOFLAGS=-short && go test ./...",
		"builtin cd sub && go test ./...",
		"time cd sub && go test ./...",
		"! exec true && go test ./...",
		">log cd sub && go test ./...",
		`\cd sub && go test ./...`,
		`"cd" sub && go test ./...`,
		"$SETUP && go test ./...",
	} {
		cases = append(cases, chainCase{command, whole(command)})
	}
	for _, tc := range cases {
		if got := chainParts(tc.command); !reflect.DeepEqual(got, tc.want) {
			t.Errorf("chainParts(%q) = %q, want %q", tc.command, got, tc.want)
		}
	}
}

func TestReusePicksTheNewestGreenRow(t *testing.T) {
	green := runrec.CheckRecord{Round: 2, Command: reuseProject, OK: true, TreeSHA256: "key", Log: "checks-2.log"}
	newer := green
	newer.Log = "checks-full-2.log"
	got, ok := reusableCheck([]runrec.CheckRecord{green, newer}, 2, "key", "go test ./...")
	if !ok || got.Log != "checks-full-2.log" {
		t.Errorf("reusableCheck = %q, %v; want the newest row", got.Log, ok)
	}
	if _, ok := reusableCheck([]runrec.CheckRecord{green}, 2, "key", reuseProject); !ok {
		t.Error("the whole command was not matched")
	}
	for name, change := range map[string]func(*runrec.CheckRecord){
		"slice row":   func(c *runrec.CheckRecord) { c.Slice = true },
		"other round": func(c *runrec.CheckRecord) { c.Round = 1 },
		"red":         func(c *runrec.CheckRecord) { c.OK = false },
		"flaky":       func(c *runrec.CheckRecord) { c.Flaky = true },
		"not run":     func(c *runrec.CheckRecord) { c.NotRun = "not run" },
		"other tree":  func(c *runrec.CheckRecord) { c.TreeSHA256 = "other" },
		"other command": func(c *runrec.CheckRecord) {
			c.Command = "go vet ./..."
		},
	} {
		row := green
		change(&row)
		if got, ok := reusableCheck([]runrec.CheckRecord{row}, 2, "key", "go test ./..."); ok {
			t.Errorf("%s: reused %+v", name, got)
		}
	}
	keyless := green
	keyless.TreeSHA256 = ""
	if _, ok := reusableCheck([]runrec.CheckRecord{keyless}, 2, "", "go test ./..."); ok {
		t.Error("a row with no tree key was reused")
	}
}

func TestCheckTreeKeyRerunsOnHeadOrContent(t *testing.T) {
	r := newReuseRun(t, reuseProject, "- `go test ./...`", reuseSetup{})
	key := func() string {
		t.Helper()
		k, err := r.e.checkTreeKey(context.Background(), r.h.W)
		if err != nil || k == "" {
			t.Fatalf("checkTreeKey = %q, %v", k, err)
		}
		return k
	}
	first := key()
	if again := key(); again != first {
		t.Errorf("the key of an unchanged tree moved: %s, %s", first, again)
	}
	gitRun(t, r.h.W, "-c", "user.name=Test", "-c", "user.email=test@example.invalid", "commit", "--allow-empty", "-qm", "head moves")
	moved := key()
	if moved == first {
		t.Error("a new HEAD with the same content kept the key")
	}
	writeFile(t, filepath.Join(r.h.W, "docs", "new.md"), "untracked\n")
	if key() == moved {
		t.Error("an untracked file under docs/ kept the key")
	}
}

func TestGateSliceRowReusesTheGreenRoundCheck(t *testing.T) {
	r := newReuseRun(t, reuseProject, "- `go test ./...`\n- `go vet ./...`", reuseSetup{})
	if err := r.e.gate(context.Background()); err != nil {
		t.Fatal(err)
	}
	if got := r.h.ranCommands(); !reflect.DeepEqual(got, []string{reuseProject}) {
		t.Errorf("project check calls = %q, want one", got)
	}
	if got := r.ran(t); got != nil {
		t.Errorf("slice rows ran: %q", got)
	}
	if got := r.e.Snapshot().Checks[0].TreeSHA256; got == "" {
		t.Error("the round check row has no tree key")
	}
	rows := sliceCheckRows(r.e)
	if len(rows) != 2 {
		t.Fatalf("slice rows = %+v, want two", rows)
	}
	var gate string
	for _, req := range r.h.runner.requests() {
		if req.Role == RoleGate {
			gate = req.Brief
		}
	}
	for i, command := range []string{"go test ./...", "go vet ./..."} {
		row := rows[i]
		if row.Command != command || !row.OK || row.Exit != 0 || row.Seconds != 0 || row.ReusedLog != "checks-1.log" || row.ProductSHA256 == "" {
			t.Errorf("row = %+v, want %q reused from checks-1.log", row, command)
		}
		want := "$ " + command + "\nreused: passed in checks-1.log on the same tree (S1555)\n"
		if got := r.h.readReport(r.e.Snapshot(), row.Log); got != want {
			t.Errorf("log %s = %q, want %q", row.Log, got, want)
		}
		if !strings.Contains(gate, want) {
			t.Errorf("gate brief lacks the log of %q", command)
		}
	}
}

// A reused row is no failed chain part, so the next part of its line runs.
func TestSliceRowReusedKeepsItsChainGoing(t *testing.T) {
	r := newReuseRun(t, reuseProject, "- `go vet ./... && go test ./pkg`", reuseSetup{})
	rows := r.sliceRows(t)
	if len(rows) != 2 || rows[0].ReusedLog != "checks-1.log" || rows[1].ReusedLog != "" || !rows[1].OK || rows[1].NotRun != "" {
		t.Errorf("rows = %+v, want one reused and one run", rows)
	}
	if got := r.ran(t); !reflect.DeepEqual(got, []string{"go test ./pkg"}) {
		t.Errorf("ran = %q, want only the second part", got)
	}
}

// A row that writes the tree moves the key, so the rows after it run.
//
// ork:passes-on-base
func TestSliceRowNotReusedAfterARowWritesTheTree(t *testing.T) {
	r := newReuseRun(t, reuseProject, "- `gofmt -w .`\n- `go test ./...`", reuseSetup{tools: map[string]string{"gofmt": "echo 'package x' > written.go"}})
	rows := r.sliceRows(t)
	if len(rows) != 2 || !rows[1].OK || rows[1].ReusedLog != "" {
		t.Errorf("rows = %+v, want the second row run", rows)
	}
	if got := r.ran(t); !reflect.DeepEqual(got, []string{"gofmt -w .", "go test ./..."}) {
		t.Errorf("ran = %q, want both rows", got)
	}
}

// A row that ran and wrote nothing leaves the key, so a later row is reused.
func TestSliceRowReusedAfterARowThatWritesNothing(t *testing.T) {
	r := newReuseRun(t, reuseProject, "- `go test ./pkg`\n- `go test ./...`", reuseSetup{})
	rows := r.sliceRows(t)
	if len(rows) != 2 || rows[0].ReusedLog != "" || rows[1].ReusedLog != "checks-1.log" {
		t.Errorf("rows = %+v, want one run and one reused", rows)
	}
	if got := r.ran(t); !reflect.DeepEqual(got, []string{"go test ./pkg"}) {
		t.Errorf("ran = %q, want only the first row", got)
	}
}

// ork:passes-on-base
func TestSliceRowAfterAFailedChainPartIsNotReused(t *testing.T) {
	r := newReuseRun(t, reuseProject, "- `gofmt -d . && go test ./...`", reuseSetup{tools: map[string]string{"gofmt": "exit 1"}})
	rows := r.sliceRows(t)
	if len(rows) != 2 || rows[1].NotRun != notRunChainFailed || rows[1].ReusedLog != "" || rows[1].OK {
		t.Errorf("rows = %+v, want the second part not run", rows)
	}
}

// ork:passes-on-base
func TestSliceRowRerunsWhenTheTreeChanged(t *testing.T) {
	for name, path := range map[string]string{"tracked": "gofmt", "untracked": "new.go", "docs": "docs/guide.md"} {
		t.Run(name, func(t *testing.T) {
			r := newReuseRun(t, reuseProject, "- `go test ./...`", reuseSetup{})
			full := filepath.Join(r.h.W, path)
			if path == "gofmt" {
				writeCheckTool(t, r.h.W, "gofmt", "true")
			} else {
				writeFile(t, full, "written by a role\n")
			}
			r.requireRan(t)
		})
	}
}

// ork:passes-on-base
func TestSliceRowRerunsWhenTheCommandDiffers(t *testing.T) {
	r := newReuseRun(t, "go test ./...", "- `go test -count=1 ./...`", reuseSetup{})
	r.requireRan(t)
}

// ork:passes-on-base
func TestSliceRowRerunsWhenTheTreeHasNoKey(t *testing.T) {
	r := newReuseRun(t, "go test ./...", "- `go test ./...`", reuseSetup{noCommit: true})
	if got := r.e.Snapshot().Checks[0].TreeSHA256; got != "" {
		t.Errorf("tree key without a HEAD = %q", got)
	}
	r.requireRan(t)
}

// ork:passes-on-base
func TestSliceRowNotReusedFromARedOrFlakyCheck(t *testing.T) {
	for name, change := range map[string]func(*runrec.CheckRecord){
		"red":   func(c *runrec.CheckRecord) { c.OK = false },
		"flaky": func(c *runrec.CheckRecord) { c.Flaky = true },
	} {
		t.Run(name, func(t *testing.T) {
			r := newReuseRun(t, reuseProject, "- `go test ./...`", reuseSetup{})
			if err := r.e.run.Update(func(rr *runrec.Record) { change(&rr.Checks[0]) }); err != nil {
				t.Fatal(err)
			}
			r.requireRan(t)
		})
	}
}

// Each project command is the row's own command, so only the row's kind keeps
// it from being reused.
//
// ork:passes-on-base
func TestSliceRowNotReusedWithEnvPipeOrExpectedExit(t *testing.T) {
	for _, tc := range []struct {
		name, command, wording string
		tools                  map[string]string
	}{
		{"env", "GOOS=linux go vet ./...", "", nil},
		{"pipe", "ls . | rg go", "", map[string]string{"ls": "echo go", "rg": "cat"}},
		{"prints nothing", "gofmt -l .", " prints nothing.", nil},
		{"nonzero", "go vet ./...", " exits nonzero.", map[string]string{"go": "exit 1"}},
		{"exit N", "go vet ./...", " exits 3.", map[string]string{"go": "exit 3"}},
		{"run pattern", "go test -run TestX ./...", "", map[string]string{"go": "echo '=== RUN   TestX'"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := newReuseRun(t, tc.command, "- `"+tc.command+"`"+tc.wording, reuseSetup{tools: tc.tools})
			r.requireRan(t)
			if rows := sliceCheckRows(r.e); !rows[0].OK {
				t.Errorf("row = %+v, want green", rows[0])
			}
		})
	}
}

// ork:passes-on-base
func TestSliceRowNotReusedFromASubfolderCheck(t *testing.T) {
	r := newReuseRun(t, reuseProject, "- `go test ./...`", reuseSetup{subfolder: true})
	if got := r.h.checks.calls; len(got) != 1 || !strings.HasPrefix(got[0], filepath.Join(r.h.W, "sub")+"|") {
		t.Fatalf("check calls = %q, want one in the subfolder", got)
	}
	if got := r.e.Snapshot().Checks[0].TreeSHA256; got != "" {
		t.Errorf("subfolder check row has the tree key %q", got)
	}
	r.requireRan(t)
}

// S1642: a slice Check row runs in the project folder inside the worktree, the
// folder the project check runs in. A project at the repository root has the
// worktree root as before.
func TestSliceChecksRunFromTheProjectFolder(t *testing.T) {
	for _, tc := range []struct {
		name      string
		subfolder bool
		marker    string // the marker's folder under the worktree
	}{
		{"subfolder", true, "sub"},
		{"repository root", false, "."},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := newReuseRun(t, reuseProject, "- `cat marker.txt`", reuseSetup{subfolder: tc.subfolder})
			writeFile(t, filepath.Join(r.h.W, tc.marker, "marker.txt"), "marker in "+tc.name+"\n")
			rows := r.sliceRows(t)
			if len(rows) != 1 || !rows[0].OK || rows[0].NotRun != "" || rows[0].ReusedLog != "" {
				t.Fatalf("rows = %+v, want one green row that ran", rows)
			}
			if got := r.h.readReport(r.e.Snapshot(), rows[0].Log); !strings.Contains(got, "marker in "+tc.name) {
				t.Errorf("log = %q, want the marker's content", got)
			}
		})
	}
}

// S1685: a relative path in a row is read from the project folder, so a
// parent-relative path that stays inside the worktree runs. The row starts the
// path with ./ because the cited-path check (adj 1029) resolves a word that starts
// with the parent folder against the project root and reports a file missing
// there, where the row means the one in the worktree.
func TestSliceChecksRunParentPathsInsideTheWorktree(t *testing.T) {
	r := newReuseRun(t, reuseProject, "- `cat ./../shared/x.txt`", reuseSetup{subfolder: true})
	writeFile(t, filepath.Join(r.h.W, "shared", "x.txt"), "shared content\n")
	rows := r.sliceRows(t)
	if len(rows) != 1 || !rows[0].OK || rows[0].NotRun != "" {
		t.Fatalf("rows = %+v, want one green row that ran", rows)
	}
	if got := r.h.readReport(r.e.Snapshot(), rows[0].Log); !strings.Contains(got, "shared content") {
		t.Errorf("log = %q, want the file's content", got)
	}
}

// A row keyed on a clean tree at the base's old HEAD stands for a round check
// from before the merge: only HEAD separates it from the merged worktree.
func TestLandSliceRowReusesTheLandingCheck(t *testing.T) {
	for name, flaky := range map[string]bool{"green": false, "flaky landing check": true} {
		t.Run(name, func(t *testing.T) {
			env := newLandEnv(t)
			trace := filepath.Join(t.TempDir(), "trace")
			writeCheckTool(t, env.fakes, "go", "echo \"go $*\" >> '"+trace+"'")
			t.Setenv("PATH", env.fakes+string(os.PathListSeparator)+os.Getenv("PATH"))
			writeFile(t, filepath.Join(env.fakes, "show.json"), checksSpec("- `go test ./...`"))
			env.moveBase("base.txt", "moved\n")
			before, err := env.e.checkTreeKey(context.Background(), env.P)
			if err != nil {
				t.Fatal(err)
			}
			if err := env.e.run.Update(func(r *runrec.Record) {
				r.Checks = append(r.Checks, runrec.CheckRecord{Round: 1, Command: "go test ./...", OK: true, TreeSHA256: before, Log: "checks-1.log"})
			}); err != nil {
				t.Fatal(err)
			}
			if flaky {
				env.checks.outputs = []CheckOutput{{Output: "FAIL\n"}, {OK: true, Output: "ok\n"}}
			}
			env.approve()
			rec := requireState(t, env.e, runrec.StateCommitted)
			rows := sliceCheckRows(env.e)
			if len(rows) != 1 || !rows[0].OK || rows[0].Log != "land-slice-checks-1-1.log" {
				t.Fatalf("slice rows = %+v of %+v", rows, rec.Checks)
			}
			want, ran := "land-checks-1.log", []string(nil)
			if flaky {
				want, ran = "", []string{"go test ./..."}
			}
			if rows[0].ReusedLog != want {
				t.Errorf("ReusedLog = %q, want %q", rows[0].ReusedLog, want)
			}
			if got := traceLines(t, trace); !reflect.DeepEqual(got, ran) {
				t.Errorf("ran = %q, want %q", got, ran)
			}
		})
	}
}
