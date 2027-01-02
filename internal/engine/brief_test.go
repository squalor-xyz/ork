// SPDX-License-Identifier: GPL-3.0-or-later

package engine

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/squalor-xyz/ork/internal/adjcli"
	"github.com/squalor-xyz/ork/internal/clitest"
	"github.com/squalor-xyz/ork/internal/registry"
	"github.com/squalor-xyz/ork/internal/roles"
	"github.com/squalor-xyz/ork/internal/runrec"
	"github.com/squalor-xyz/ork/internal/slicercli"
)

func pathArgumentWarnings(t *testing.T, tree, files string, commands ...string) []string {
	t.Helper()
	var body strings.Builder
	for _, command := range commands {
		fmt.Fprintf(&body, "- `%s`\n", command)
	}
	raw, err := json.Marshal(map[string]any{"slice": map[string]any{"sections": []map[string]string{
		{"heading": "Files", "body": files}, {"heading": "Check", "body": body.String()},
	}}})
	if err != nil {
		t.Fatal(err)
	}
	return SliceCheckCommandWarnings(string(raw), tree)
}

func requirePathWarnings(t *testing.T, got []string, commands, paths []string) {
	t.Helper()
	var want []string
	for i, path := range paths {
		want = append(want, fmt.Sprintf("Check entry %q: path argument %q does not exist in the worktree", commands[i], path))
	}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Fatalf("warnings %q, want %q", got, want)
	}
}

func TestSliceCheckCommandWarningsFlagsAMissingPathArgument(t *testing.T) {
	tree := t.TempDir()
	for _, path := range []string{"internal/ok", "scripts"} {
		if err := os.MkdirAll(filepath.Join(tree, path), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(tree, "scripts/ok.sh"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	commands := []string{"gofmt -l ./roles", "go vet internal/missing", "GOFLAGS=-count=1 go test ./internal/ok", "go vet scripts/ok.sh"}
	requirePathWarnings(t, pathArgumentWarnings(t, tree, "", commands...), commands[:2], []string{"./roles", "internal/missing"})
}

func TestSliceCheckCommandWarningsAllowsAMissingRendersPath(t *testing.T) {
	tree := t.TempDir()
	for _, path := range []string{"internal/tui", "internal/cli"} {
		if err := os.MkdirAll(filepath.Join(tree, path), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	tui := "go -C DIR test -run TestRenderTUIViews ./internal/tui -renders DIR/.scratch/renders -render-fixture running-landing-wait"
	cli := "go test -run TestRenderCLIViews ./internal/cli -renders .scratch/renders"
	t.Run("tui", func(t *testing.T) {
		if got := pathArgumentWarnings(t, tree, "", tui); len(got) != 0 {
			t.Fatalf("warnings %q, want none", got)
		}
	})
	t.Run("cli", func(t *testing.T) {
		if got := pathArgumentWarnings(t, tree, "", cli); len(got) != 0 {
			t.Fatalf("warnings %q, want none", got)
		}
	})
	t.Run("later missing path", func(t *testing.T) {
		withMissing := tui + " ./internal/missing"
		requirePathWarnings(t, pathArgumentWarnings(t, tree, "", withMissing), []string{withMissing}, []string{"./internal/missing"})
	})
	t.Run("render-fixture", func(t *testing.T) {
		fixture := "go test -run TestRenderTUIViews ./internal/tui -render-fixture ./scratch/out"
		requirePathWarnings(t, pathArgumentWarnings(t, tree, "", fixture), []string{fixture}, []string{"./scratch/out"})
	})
}

// stubCommandsOnPATH writes a stub executable for each name into a temp dir
// and puts that dir before the rest of PATH, so a test does not need the real
// tool on the machine (S967).
func stubCommandsOnPATH(t *testing.T, names ...string) {
	t.Helper()
	serial(t)
	dir := t.TempDir()
	for _, name := range names {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("#!/bin/sh\nexit 0\n"), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
}

func TestSliceCheckCommandWarningsSkipsWordsThatAreNotPaths(t *testing.T) {
	stubCommandsOnPATH(t, "rg", "slicer", "curl")
	for _, command := range []string{
		"go test -run TestX ./...", "gofmt -l .", "curl https://example.com/a/b",
		"rg 'a/b' -n", `rg "a/b"`, "ls /nonexistent/abs", "rg --glob=src/x",
		"ls ./internal/*", "ls ../outside/x", "go -C /nonexistent test ./...",
		"slicer show S1 --root /nonexistent", `ls a\/b`, "ls ~/x", "ls $ROOT/x",
		"ls ./a? ./a[bc] ./a{b,c}", "ls > ./redirect/output",
		"go test -run TestX/sub ./...", "go test -bench BenchmarkX/sub ./...",
		"go test -skip TestX/sub ./...", "git show main:internal/engine/brief.go",
		"go test github.com/x/y", "go test charm.land/z",
	} {
		t.Run(command, func(t *testing.T) {
			// Each exclusion is tested beside the same positive control.
			commands := []string{"ls ./missing", command}
			requirePathWarnings(t, pathArgumentWarnings(t, t.TempDir(), "", commands...), commands[:1], []string{"./missing"})
		})
	}
}

func TestSliceCheckCommandWarningsExemptsAFilesPathArgument(t *testing.T) {
	files := "- `scripts/new.sh`\n- `./docs/new.md:3-9`\n- `internal/newpkg/x_test.go` (new)"
	commands := []string{"go vet scripts/new.sh", "go vet ./docs/new.md", "go test internal/newpkg/x_test.go", "ls ./scripts ./docs internal/newpkg", "ls ./other"}
	requirePathWarnings(t, pathArgumentWarnings(t, t.TempDir(), files, commands...), commands[4:], []string{"./other"})
}

func TestSliceCheckCommandWarningsAllowsAPathInANewFilesFolder(t *testing.T) {
	tree := t.TempDir()
	if err := os.Mkdir(filepath.Join(tree, "docs"), 0o755); err != nil {
		t.Fatal(err)
	}
	files := "- `eval/runs/pilot/`\n- `docs/`"
	t.Run("new folder", func(t *testing.T) {
		command := "ls eval/runs/pilot/a eval/runs/pilot/b/c"
		if got := pathArgumentWarnings(t, tree, files, command); len(got) != 0 {
			t.Fatalf("warnings %q, want none", got)
		}
	})
	t.Run("existing folder", func(t *testing.T) {
		command := "ls docs/missing/a"
		requirePathWarnings(t, pathArgumentWarnings(t, tree, files, command), []string{command}, []string{"docs/missing/a"})
	})
	t.Run("sibling of a new folder", func(t *testing.T) {
		command := "ls eval/runs/pilot2/a"
		requirePathWarnings(t, pathArgumentWarnings(t, tree, files, command), []string{command}, []string{"eval/runs/pilot2/a"})
	})
}

func TestSliceCheckCommandWarningsChecksEachPartOfAChain(t *testing.T) {
	for _, command := range []string{"go vet ./... && gofmt -l ./roles", "go vet ./... | gofmt -l ./roles", "go vet ./... && A=1 gofmt -l ./roles"} {
		requirePathWarnings(t, pathArgumentWarnings(t, t.TempDir(), "", command), []string{command}, []string{"./roles"})
	}
}

func TestSliceCheckCommandWarningsReportsOneWarningForEachMissingPath(t *testing.T) {
	command := "ls ./a ./b ./a"
	requirePathWarnings(t, pathArgumentWarnings(t, t.TempDir(), "", command), []string{command, command}, []string{"./a", "./b"})
}

func TestSliceCheckCommandWarningsExemptsAFilesPath(t *testing.T) {
	for _, prefix := range []string{"", "./", "A=1 B=2 "} {
		t.Run(prefix, func(t *testing.T) {
			raw, err := json.Marshal(map[string]any{"slice": map[string]any{"sections": []map[string]string{
				{"heading": "Files", "body": "- `scripts/new-check.sh`\n- `internal/newpkg/gen.go:12-20`\n- `./tools/x.sh`"},
				{"heading": "Check", "body": "- `" + prefix + "scripts/new-check.sh --x`\n- `internal/newpkg/gen.go`\n- `tools/x.sh`\n- `internal/other`"},
			}}})
			if err != nil {
				t.Fatal(err)
			}
			got := SliceCheckCommandWarnings(string(raw), t.TempDir())
			want := `Check entry "internal/other": first word "internal/other" is not a runnable command`
			if len(got) != 1 || got[0] != want {
				t.Fatalf("warnings %q, want only %q", got, want)
			}
		})
	}
}

// TestRewrapPhraseWarnings: a rewrap can split a single-line rg or grep phrase
// across two lines, so an Implement that says rewrap warns about such a Check
// entry unless the entry is multiline or its pattern is one word (S1312).
func TestRewrapPhraseWarnings(t *testing.T) {
	stubCommandsOnPATH(t, "rg", "grep", "go")
	tree := t.TempDir()
	if err := os.MkdirAll(filepath.Join(tree, "docs"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(tree, "docs", "design.md"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	const rewrap = "Rewrap the paragraph's last lines."
	const phrase = "rg -n 'a cited name adj does not find' docs/design.md"
	warning := func(command string) []string {
		return []string{fmt.Sprintf(`Check entry %q: Implement says to rewrap, and a single-line phrase can split across lines; match one word, or use rg -U with \s+ between the words.`, command)}
	}
	cases := []struct {
		name, implement, command string
		want                     []string
	}{
		{"phrase after rewrap", rewrap, phrase, warning(phrase)},
		{"rewrapping", "Rewrapping the lines.", phrase, warning(phrase)},
		{"grep", rewrap, "grep -n 'a cited name adj does not find' docs/design.md", warning("grep -n 'a cited name adj does not find' docs/design.md")},
		{"NAME=value prefix", rewrap, "GOFLAGS=-count=1 " + phrase, warning("GOFLAGS=-count=1 " + phrase)},
		{"-U", rewrap, "rg -U -n 'a cited name adj does not find' docs/design.md", nil},
		{"--multiline", rewrap, "rg --multiline -n 'a cited name adj does not find' docs/design.md", nil},
		{"-z", rewrap, "rg -z -n 'a cited name adj does not find' docs/design.md", nil},
		{"one-word pattern", rewrap, "rg -n 'Symbol' docs/design.md", nil},
		{"no rewrap", "Run the check.", phrase, nil},
		{"go test", rewrap, "go test -run 'TestA B' ./...", nil},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			raw, err := json.Marshal(map[string]any{"slice": map[string]any{"sections": []map[string]string{
				{"heading": "Implement", "body": tc.implement}, {"heading": "Check", "body": "- `" + tc.command + "`"},
			}}})
			if err != nil {
				t.Fatal(err)
			}
			if got := SliceCheckCommandWarnings(string(raw), tree); !slices.Equal(got, tc.want) {
				t.Fatalf("warnings %q, want %q", got, tc.want)
			}
		})
	}
	t.Logf("rewrap warning cases: %d", len(cases))
}

func checkBodyWarnings(t *testing.T, body string) []string {
	t.Helper()
	raw, err := json.Marshal(map[string]any{"slice": map[string]any{"sections": []map[string]string{
		{"heading": "Files", "body": ""}, {"heading": "Check", "body": body},
	}}})
	if err != nil {
		t.Fatal(err)
	}
	return SliceCheckCommandWarnings(string(raw), t.TempDir())
}

// The Check body warning cases of the former
// TestSliceCheckCommandWarningsFlagsASecondCommandOutsideTheBackticks,
// ...AllowsProseOutsideTheBackticks, TestCheckCommandsEntryWithoutBackticks,
// TestCheckCommandsBlockEndsAtAcceptanceCriteria (S1007),
// TestSliceCheckCommandWarningsNamesALaterSpan (S1642) and
// TestSliceCheckCommandWarningsNamesAProseLine: each row is a Check body and
// the warnings it must give. The group is the old test, the row its old case.
func TestSliceCheckCommandWarningsForCheckBodies(t *testing.T) {
	second := func(first, name string) string {
		return fmt.Sprintf("Check entry %q: text outside the backticks names a second command %q; put each command in its own backticked entry", first, name)
	}
	unticked := func(entry string) string {
		return fmt.Sprintf("Check entry %q under Commands: has no backticked command; ork runs only backticked commands, so put the command in backticks", entry)
	}
	later := func(first, span string) string {
		return fmt.Sprintf("Check entry %q: a later span %q does not run, since only a span that starts the row runs; put it in its own entry", first, span)
	}
	prose := func(label, span string) string {
		return fmt.Sprintf("Check line %q: span %q does not run, since it does not start the row; start the row with the command", label, span)
	}
	const goTest = "go test ./..."
	for _, group := range []struct {
		name  string
		cases []checkBodyCase
	}{
		{"FlagsASecondCommandOutsideTheBackticks", []checkBodyCase{
			{"S598", "- `go test ./...` exits 0, go vet ./... prints nothing, and gofmt -l . prints nothing.", []string{second(goTest, "go vet"), second(goTest, "gofmt -l")}},
			{"S606", "- `go vet ./...` reports nothing, and gofmt -l /home/x prints nothing.", []string{second("go vet ./...", "gofmt -l")}},
			{"S622", "- `go test ./...` passes; go vet ./... prints nothing; gofmt -l . prints nothing.", []string{second(goTest, "go vet"), second(goTest, "gofmt -l")}},
			{"sentence end", "- `go test ./...` passes. go vet ./... prints nothing.", []string{second(goTest, "go vet")}},
			{"or", "- `go test ./...` passes or go vet ./... fails", []string{second(goTest, "go vet")}},
			{"git", "- `go test ./...` passes, git status --short prints nothing", []string{second(goTest, "git status")}},
			{"slicer", "- `go test ./...` passes, slicer check --root X exits 0", []string{second(goTest, "slicer check")}},
			{"adj", "- `go test ./...` passes; adj lint exits 0", []string{second(goTest, "adj lint")}},
			{"ork", "- `go test ./...` passes and ork show R exits 0", []string{second(goTest, "ork show")}},
			{"two backticked commands", "- `go test ./...`; go vet ./... prints nothing, `gofmt -l .`", []string{second(goTest, "go vet"), later(goTest, "gofmt -l .")}},
		}},
		{"AllowsProseOutsideTheBackticks", []checkBodyCase{
			{"prose", "- `go test ./...` exits 0 and lists each new test as PASS.", nil},
			{"gofmt", "- `gofmt -l .` prints nothing.", nil},
			{"chain inside", "- `go test ./... && go vet ./...`", nil},
			{"no argument", "- `go test ./...` exits 0, then go.", nil},
			{"clause start without argument", "- `go test ./...` exits 0, and go", nil},
			{"not at a clause start", "- `go test ./...` passes when run with go vet clean", nil},
			{"dotted path ends no clause", "- `go test ./...` runs against ./... go vet is not run, nor against . go vet", nil},
			{"capitalised", "- `go test ./...` exits 0 and Go vet is clean", nil},
			{"human", "- HUMAN CHECK: `go test ./...` passes, go vet ./... prints nothing", nil},
			{"after land", "- [AFTER LAND] `go test ./...`, go vet ./...", nil},
			{"acceptance", "Acceptance criteria:\n- `go test ./...` passes, go vet ./... prints nothing\nCommands:\n- `go test ./...` exits 0", nil},
			{"no backticks", "- go test ./... passes, go vet ./... prints nothing", nil},
		}},
		{"CheckCommandsEntryWithoutBackticks", []checkBodyCase{
			{"S1006", "Acceptance criteria:\n- the race is gone\nCommands:\n- go test -race ./internal/daemon\n- go vet ./...", []string{unticked("go test -race ./internal/daemon"), unticked("go vet ./...")}},
			{"mixed", "Commands:\n- `go test ./...` exits 0.\n- gofmt -l . prints nothing", []string{unticked("gofmt -l . prints nothing")}},
			{"human and after land", "Commands:\n- [HUMAN CHECK] open the page\n- [AFTER LAND] run ork status", nil},
			{"acceptance prose", "Acceptance criteria:\n- the page shows the age\nCommands:\n- `go test ./...` exits 0.", nil},
			{"no Commands line", "- go test ./... passes, go vet ./... prints nothing", nil},
		}},
		{"CheckCommandsBlockEndsAtAcceptanceCriteria", []checkBodyCase{
			{"block", "Commands:\n- `go test ./...` exits 0.\nAcceptance criteria:\n- the page shows the age", nil},
		}},
		{"NamesALaterSpan", []checkBodyCase{
			{"later span", "- `go test ./...` and `go vet ./...` exit 0.", []string{later(goTest, "go vet ./...")}},
			{"each later span", "- `go test ./...`, `go vet ./...` and `gofmt -l .` exit 0.", []string{later(goTest, "go vet ./..."), later(goTest, "gofmt -l .")}},
			{"command inside prose", "- Run `go vet ./...` once.", []string{prose("Run", "go vet ./...")}},
			{"command after prose words", "- go vet ./... is clean when `go test ./...` exits 0", []string{prose("go vet", goTest)}},
			{"prose span", "- Mutation: `TestFoo` fails on the base.", nil},
			{"output span", "- `go test ./...` prints `ok`.", nil},
		}},
		{"NamesAProseLine", []checkBodyCase{
			{"acceptance", "- Acceptance: the `Runner` field is set and `go test ./...` passes", []string{prose("Acceptance:", goTest)}},
			{"ui pass", "- UI pass: render `overview` at 80x24", nil},
			{"one word", "* Note `overview`", nil},
			{"later command", "- Run `go test ./...` and `overview`", []string{prose("Run", goTest)}},
			{"no prose", "- `internal/cli`", []string{`Check entry "internal/cli": first word "internal/cli" is not a runnable command`}},
		}},
	} {
		for _, tc := range group.cases {
			t.Run(group.name+"/"+tc.name, func(t *testing.T) {
				got := checkBodyWarnings(t, tc.body)
				if strings.Join(got, "\n") != strings.Join(tc.want, "\n") {
					t.Fatalf("warnings %q, want %q", got, tc.want)
				}
			})
		}
	}
}

type checkBodyCase struct {
	name, body string
	want       []string
}

// TestCheckBodyCommandWarningsFlagsEntryWithoutBackticks: draft text gets the
// same Commands: warning as a slice (S1007).
func TestCheckBodyCommandWarningsFlagsEntryWithoutBackticks(t *testing.T) {
	got := CheckBodyCommandWarnings("Commands:\n- `go test ./...` exits 0.\n- go vet ./...", "", t.TempDir())
	want := `Check entry "go vet ./..." under Commands: has no backticked command; ork runs only backticked commands, so put the command in backticks`
	if strings.Join(got, "\n") != want {
		t.Fatalf("warnings %q, want %q", got, want)
	}
}

func TestSliceCheckCommandWarningsFlagsAnExistingFilesPathThatDoesNotRun(t *testing.T) {
	tree := t.TempDir()
	for path, mode := range map[string]os.FileMode{"internal/plain.go": 0o644, "scripts/run.sh": 0o755} {
		full := filepath.Join(tree, path)
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte("x\n"), mode); err != nil {
			t.Fatal(err)
		}
		if err := os.Chmod(full, mode); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.MkdirAll(filepath.Join(tree, "internal", "cli"), 0o755); err != nil {
		t.Fatal(err)
	}
	raw, err := json.Marshal(map[string]any{"slice": map[string]any{"sections": []map[string]string{
		{"heading": "Files", "body": "- `internal/cli:12-20`\n- `internal/plain.go`\n- `scripts/run.sh`\n- `scripts/new-check.sh`"},
		{"heading": "Check", "body": "- `internal/cli`\n- `internal/plain.go`\n- `scripts/run.sh`\n- `scripts/new-check.sh --x`"},
	}}})
	if err != nil {
		t.Fatal(err)
	}
	got := SliceCheckCommandWarnings(string(raw), tree)
	want := []string{
		`Check entry "internal/cli": first word "internal/cli" is not a runnable command`,
		`Check entry "internal/plain.go": first word "internal/plain.go" is not a runnable command`,
	}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Fatalf("warnings %q, want %q", got, want)
	}
}

// Former TestReadOnlyBriefsNameTheDeniedForms, ...TheGrepTool, ...TheGrepScope,
// ...TheRunAnchorRule and ...TheRunPipeRule (S692, S745, S1071). The denied-forms
// line holds the -run anchor phrases ("Do not end a `go test -run` pattern with a
// `$` outside single quotes", "`-run NAME`", "no anchor") the anchor-rule test asserted, so the
// phrase checks of that test are that count; its end-anchored-example check stays.
func TestReadOnlyBriefsNameTheirShellRules(t *testing.T) {
	const deniedForms = "Run one plain command per call: no pipes, && or ; chains, redirects, command substitution, shell variables, env prefixes or cd. Use literal absolute paths with git -C and go -C. To search for text that holds a backtick, put the text in single quotes: inside double quotes a backtick is command substitution and the command is denied. Do not end a `go test -run` pattern with a `$` outside single quotes: unquoted, the command is denied because it cannot be checked before it runs; in double quotes, claude-local holds it for approval. Use `-run NAME` with the full test name and no anchor; it also runs any test whose name starts with NAME. " + runPipeRule + " " + verboseRunSentence
	const grepTool = "Search file contents with the Grep tool. `git grep`, `rg` and `grep` are denied in the shell."
	const grepScope = "A Grep over the whole worktree also searches `.slicer/` and `decisions/`. Leave them out with the glob `!**/{.slicer,decisions}/**` (at any depth), or give Grep a `path` inside the code you are searching. Grep takes one glob, so a glob such as `*.md` replaces that exclusion: give such a Grep a `path` instead."
	anchoredExample := regexp.MustCompile("`[^`\n]*-run[ \\t]+[^`\n]*\\$`")
	for _, vendor := range []string{"claude", "claude-local", "codex", "grok"} {
		wantCount := 0
		if vendor == "claude" || vendor == "claude-local" {
			wantCount = 1
		}
		for _, role := range []string{RoleReviewer, RoleGate, RoleArchitect, RoleSpecCheck, RoleSpecDraft, RoleUI} {
			t.Run(vendor+"/"+role, func(t *testing.T) {
				in := baseBrief()
				in.Role, in.Vendor, in.ReadOnly = role, vendor, true
				got, err := BuildBrief(in)
				if err != nil {
					t.Fatal(err)
				}
				if strings.Count(got, deniedForms) != 1 {
					t.Error("brief must have exactly one shared denied-forms line")
				}
				if n := strings.Count(got, grepTool); n != wantCount {
					t.Errorf("brief has the Grep tool line %d times, want %d", n, wantCount)
				}
				if n := strings.Count(got, grepScope); n != wantCount {
					t.Errorf("brief has the Grep scope line %d times, want %d", n, wantCount)
				}
				if wantCount == 1 && !strings.Contains(got, "- [ ] "+grepTool+"\n- [ ] "+grepScope+"\n") {
					t.Error("the Grep scope item does not directly follow the Grep tool item")
				}
				if example := anchoredExample.FindString(got); example != "" {
					t.Errorf("brief gives an end-anchored -run example: %s", example)
				}
				if n := strings.Count(got, runPipeRule); n != 1 {
					t.Errorf("brief has the -run pipe rule %d times, want 1", n)
				}
			})
		}
	}
}

func TestClaudeWriteBriefsNameTheRunAnchorRule(t *testing.T) {
	anchoredExample := regexp.MustCompile("`[^`\n]*-run[ \\t]+[^`\n]*\\$`")
	for _, vendor := range []string{"claude", "claude-local"} {
		for _, role := range []string{RoleImplementer, RolePart} {
			t.Run(vendor+"/"+role, func(t *testing.T) {
				in := baseBrief()
				in.Role, in.Vendor, in.ReadOnly, in.Lead = role, vendor, false, true
				got, err := BuildBrief(in)
				if err != nil {
					t.Fatal(err)
				}
				for _, want := range []string{"Do not end a `go test -run` pattern with a `$` outside single quotes", "in double quotes, claude-local holds it for approval", "`-run NAME`", "no anchor", "Do not join test names in one `-run` pattern with an unquoted `|`", "runs as listed"} {
					if !strings.Contains(got, want) {
						t.Errorf("brief lacks %q", want)
					}
				}
				if example := anchoredExample.FindString(got); example != "" {
					t.Errorf("brief gives an end-anchored -run example: %s", example)
				}
			})
		}
	}
}

func TestBriefsNameTheVerboseRunForm(t *testing.T) {
	const sentence = "A passing `go test` run without `-v` names no test, so `ok` alone does not show that your `-run` tests ran: to check, add `-v` (`go -C DIR test -v -run NAME PKG`) and look for the `--- PASS:` line of each test you expect."
	for _, tc := range []struct {
		name     string
		vendor   string
		role     string
		readOnly bool
		lead     bool
		want     int
	}{
		{"claude reviewer read-only", "claude", RoleReviewer, true, false, 1},
		{"claude-local gate read-only", "claude-local", RoleGate, true, false, 1},
		{"codex reviewer read-only", "codex", RoleReviewer, true, false, 1},
		{"grok gate read-only", "grok", RoleGate, true, false, 1},
		{"claude implementer write", "claude", RoleImplementer, false, false, 1},
		{"claude-local lead implementer write", "claude-local", RoleImplementer, false, true, 1},
		{"claude-local non-lead implementer write", "claude-local", RoleImplementer, false, false, 1},
		{"codex implementer write", "codex", RoleImplementer, false, false, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			in := baseBrief()
			in.Role, in.Vendor, in.ReadOnly, in.Lead = tc.role, tc.vendor, tc.readOnly, tc.lead
			got, err := BuildBrief(in)
			if err != nil {
				t.Fatal(err)
			}
			if n := strings.Count(got, sentence); n != tc.want {
				t.Errorf("brief has the verbose run sentence %d times, want %d", n, tc.want)
			}
		})
	}
}

func TestClaudeWriteBriefsNameTheGrepToolForRg(t *testing.T) {
	const want = "Search file contents with the Grep tool, also for a regex check of lines: it takes a regular expression. A shell `rg` call is denied unless the allowed forms list it."
	for _, tc := range []struct {
		name     string
		vendor   string
		role     string
		lead     bool
		finish   bool
		readOnly bool
		allow    []string
		want     int
	}{
		{"claude implementer default allowlist", "claude", RoleImplementer, false, false, false, nil, 1},
		{"claude-local implementer not lead default allowlist", "claude-local", RoleImplementer, false, false, false, nil, 1},
		{"claude lead implementer", "claude", RoleImplementer, true, false, false, nil, 1},
		{"claude-local part", "claude-local", RolePart, false, false, false, nil, 1},
		{"claude implementer finish brief", "claude", RoleImplementer, false, true, false, nil, 1},
		{"claude implementer wildcard rg", "claude", RoleImplementer, false, false, false, []string{"Bash(rg *)"}, 0},
		{"claude implementer exact rg entry", "claude", RoleImplementer, false, false, false, []string{"Bash(rg -n x docs)"}, 1},
		{"codex implementer", "codex", RoleImplementer, false, false, false, nil, 0},
		{"grok implementer", "grok", RoleImplementer, false, false, false, nil, 0},
		{"claude reviewer read-only", "claude", RoleReviewer, false, false, true, nil, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			in := baseBrief()
			in.Vendor, in.Role, in.Lead, in.Finish, in.ReadOnly = tc.vendor, tc.role, tc.lead, tc.finish, tc.readOnly
			if tc.allow != nil {
				in.Allow = tc.allow
			} else {
				in.Allow = DefaultImplementerAllowlist("")
			}
			if n := strings.Count(checklist(t, in), "- [ ] "+want); n != tc.want {
				t.Errorf("Done when has the Grep tool rg line %d times, want %d", n, tc.want)
			}
		})
	}
}

// ork:passes-on-base
// The absence check uses the prefix shared by the old and new wording, so it
// cannot pass only because the wording changed.
func TestCodexGrokWriteBriefsKeepTheirRules(t *testing.T) {
	for _, vendor := range []string{"codex", "grok"} {
		t.Run(vendor, func(t *testing.T) {
			in := baseBrief()
			in.Vendor, in.Role, in.ReadOnly = vendor, RoleImplementer, false
			got, err := BuildBrief(in)
			if err != nil {
				t.Fatal(err)
			}
			if strings.Contains(got, "Do not end a `go test -run` pattern") {
				t.Error("brief incorrectly includes the Claude -run anchor rule")
			}
		})
	}
}

// runPipeRule is the -run pipe rule as the briefs say it (S1071, adj 1027).
const runPipeRule = "Do not join test names in one `-run` pattern with an unquoted `|`: that command is denied as multiple operations. A Check command your brief lists with the pattern in quotes runs as listed. In a command you write yourself, run one test per command."

// verboseRunSentence follows runPipeRule in goTestRunForms (S1873).
const verboseRunSentence = "A passing `go test` run without `-v` names no test, so `ok` alone does not show that your `-run` tests ran: to check, add `-v` (`go -C DIR test -v -run NAME PKG`) and look for the `--- PASS:` line of each test you expect."

// S1071, adj 1027: a brief that lists a quoted joined -run command as runnable
// must not also say that command is denied.
func TestBriefsScopeTheRunPipeRuleToUnquotedPipes(t *testing.T) {
	const command = `go test -run "TestA|TestB" ./internal/roles`
	raw, err := json.Marshal(map[string]any{"id": "S04", "slice": map[string]any{"sections": []map[string]string{{"heading": "Check", "body": "- `" + command + "`"}}}})
	if err != nil {
		t.Fatal(err)
	}
	for _, vendor := range []string{"claude", "claude-local", "codex", "grok"} {
		roles := []string{RoleReviewer, RoleGate, RoleSpecCheck}
		if vendor == "claude" || vendor == "claude-local" {
			roles = append(roles, RoleImplementer)
		}
		for _, role := range roles {
			t.Run(vendor+"/"+role, func(t *testing.T) {
				in := baseBrief()
				in.Role, in.Vendor, in.ReadOnly = role, vendor, role != RoleImplementer
				in.Allow = DefaultImplementerAllowlist("")
				in.SliceJSON = string(raw)
				got, err := BuildBrief(in)
				if err != nil {
					t.Fatal(err)
				}
				if role == RoleImplementer {
					if want := "- [ ] Run or report blocked: `" + command + "`\n"; !strings.Contains(got, want) {
						t.Errorf("Done-when lacks %q", want)
					}
				} else {
					_, list, found := strings.Cut(got, "## Implementer-runnable Check commands\n\n")
					list, _, _ = strings.Cut(list, "\n## ")
					if !found || !strings.Contains("\n"+list, "\n- "+command+"\n") {
						t.Errorf("the command is not listed as implementer-runnable: %q", list)
					}
				}
				if !strings.Contains(got, runPipeRule) {
					t.Error("brief lacks the scoped -run pipe rule")
				}
				if strings.Contains(got, "with `|`: that command is denied") {
					t.Error("brief still says any joined -run pattern is denied")
				}
			})
		}
	}
}

func TestImplementerBriefNotesSandboxSocketTests(t *testing.T) {
	const want = "Socket-bound tests may fail in sandbox; report as sandbox-limited. ork's round check is the evidence."
	for _, vendor := range []string{"claude", "claude-local", "codex", "grok"} {
		t.Run(vendor, func(t *testing.T) {
			in := baseBrief()
			in.Role, in.Vendor = RoleImplementer, vendor
			got, err := BuildBrief(in)
			if err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(got, want) {
				t.Error("implementer brief lacks sandbox socket-test reporting and round-check evidence")
			}
		})
	}
}

func TestReviewerAndGateBriefsNoteSandboxSocketTests(t *testing.T) {
	const want = "Socket-bound tests may fail in sandbox; report them as sandbox-limited, not as findings. ork's round check is the evidence: its result and captured log, with the failing lines, are in the Ork round check result section; you need not run go test ./...."
	for _, role := range []string{RoleReviewer, RoleGate} {
		t.Run(role, func(t *testing.T) {
			in := baseBrief()
			in.Role, in.ReadOnly = role, true
			got := checklist(t, in)
			if count := strings.Count(got, want); count != 1 {
				t.Errorf("sandbox socket-test line count = %d, want 1", count)
			}
			for _, line := range strings.Split(got, "\n") {
				if !strings.Contains(line, "Socket-bound tests") {
					continue
				}
				for _, path := range []string{"internal/", "./internal"} {
					if strings.Contains(line, path) {
						t.Errorf("sandbox socket-test line names package path %q: %s", path, line)
					}
				}
			}
		})
	}
}

func TestSavedOrientationReachesOnlyLocalImplementer(t *testing.T) {
	for _, vendor := range []string{"claude-local", "claude"} {
		t.Run(vendor, func(t *testing.T) {
			h := newHarness(t)
			h.cfg.Lineup[RoleImplementer] = []runrec.LineupEntry{{Vendor: vendor, Model: "model"}}
			e, err := New(context.Background(), h.deps, h.cfg)
			if err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(h.deps.Store.RunDir(e.Snapshot().ID), "orientation.md"), []byte("quoted function and nearest test"), 0600); err != nil {
				t.Fatal(err)
			}
			if err := e.Run(context.Background()); err != nil {
				t.Fatal(err)
			}
			for _, req := range h.runner.requests() {
				want := vendor == "claude-local" && req.Role == RoleImplementer
				if strings.Contains(req.Brief, "## Orientation\n\nquoted function and nearest test") != want {
					t.Errorf("orientation in %s %s brief: want %v", vendor, req.Role, want)
				}
			}
		})
	}
}

func TestLocalRunWithoutOrientation(t *testing.T) {
	h := newHarness(t)
	h.cfg.Lineup[RoleImplementer] = []runrec.LineupEntry{{Vendor: "claude-local", Model: "model"}}
	requireState(t, h.start(), runrec.StateAwaitingApproval)
	for _, req := range h.runner.requests() {
		if strings.Contains(req.Brief, "## Orientation") {
			t.Fatal("missing pack produced an Orientation section")
		}
	}
}

func TestOrientationBriefSelection(t *testing.T) {
	for _, tc := range []struct {
		role, vendor string
		want         bool
	}{
		{RoleImplementer, "claude-local", true},
		{RoleImplementer, "claude", false},
		{RoleReviewer, "claude-local", false},
	} {
		t.Run(tc.role+"/"+tc.vendor, func(t *testing.T) {
			in := baseBrief()
			in.Role, in.Vendor, in.Orientation = tc.role, tc.vendor, "saved pack"
			got, err := BuildBrief(in)
			if err != nil {
				t.Fatal(err)
			}
			if strings.Contains(got, "## Orientation\n\nsaved pack") != tc.want {
				t.Fatalf("orientation selection: want %v", tc.want)
			}
		})
	}
}

func TestFirstRowBriefIsUnchanged(t *testing.T) {
	h := fallbackHarness(t, RoleImplementer)
	requireState(t, h.start(), runrec.StateAwaitingApproval)
	req := h.runner.requests()[0]
	want, err := BuildBrief(BriefInput{
		Role: req.Role, Vendor: req.Vendor, SliceID: item, Worktree: req.Worktree,
		TempDir: req.TempDir, TMPDir: req.TMPDir, ReportPath: req.ReportPath,
		SliceJSON: sliceJSON(), EnvLines: h.proj.EnvironmentLines,
		CheckCommand: h.proj.CheckCommand,
		Allow:        append(PinGitC(DefaultImplementerAllowlist(h.proj.CheckCommand), req.Worktree), ImplementerGoRun(req.Worktree, req.TMPDir)...),
		Sections:     []BriefSection{{Title: "Round", Body: "This is the first round. The slice is not started: run `slicer start " + item + " --render --strict` first."}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if req.Brief != want || strings.Contains(req.Brief, "## Earlier lineup rows") {
		t.Fatal("first row brief changed")
	}
}

func baseBrief() BriefInput {
	return BriefInput{
		Role: RoleImplementer, SliceID: "S04", Worktree: "/p/.worktrees/S04",
		TempDir: "/state/runs/r1/tmp/implementer-1", ReportPath: "/state/runs/r1/implementer-1.md",
		SliceJSON: `{"id":"S04","title":"Engine"}`,
		EnvLines:  []string{"Shell: zsh on darwin. `timeout` is not installed.", "Go 1.27.2, no cd."},
	}
}

// Former TestResumedBriefUnchangedLine, ...DoneUnchangedLine,
// ...DoneUnchangedAfterFixRoundLine, ...UnchangedNotDoneOmitsDoneLine and
// ...ChangedTreeOmitsNoChangeLines: each row sets the tree fingerprint round,
// the done mark and the fix-round mark, and lists the Resumed session sentences
// that must and must not appear.
func TestResumedBriefSentences(t *testing.T) {
	const (
		unchanged = "The tree is unchanged since round 2, when you last reported."
		done      = "The slice is marked done."
		noFix     = "No fix round has run since then."
		fix       = "A fix round ran after that report and left the tree unchanged."
		gitRerun  = "run git status and git diff"
		reread    = "read again every file you cite"
	)
	for _, tc := range []struct {
		name                string
		unchangedSince      int
		sliceDone, fixRound bool
		want, notWant       []string
	}{
		{"TestResumedBriefUnchangedLine/0", 0, false, false, []string{gitRerun, reread}, []string{"The tree is unchanged since round"}},
		{"TestResumedBriefUnchangedLine/2", 2, false, false, []string{unchanged, reread}, []string{gitRerun}},
		{"TestResumedBriefDoneUnchangedLine", 2, true, false, []string{unchanged, done, noFix, reread}, []string{fix}},
		{"TestResumedBriefDoneUnchangedAfterFixRoundLine", 2, true, true, []string{unchanged, done, fix}, []string{noFix}},
		{"TestResumedBriefUnchangedNotDoneOmitsDoneLine", 2, false, false, []string{unchanged, noFix}, []string{done}},
		{"TestResumedBriefChangedTreeOmitsNoChangeLines", 0, true, false, []string{gitRerun}, []string{"marked done", noFix, fix}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			in := baseBrief()
			in.Resumed = true
			in.TreeUnchangedSince, in.SliceDone, in.FixRoundSince = tc.unchangedSince, tc.sliceDone, tc.fixRound
			got, err := BuildBrief(in)
			if err != nil {
				t.Fatal(err)
			}
			s, _ := section(got, "## Resumed session")
			for _, want := range tc.want {
				if !strings.Contains(s, want) {
					t.Errorf("section lacks %q:\n%s", want, s)
				}
			}
			for _, bad := range tc.notWant {
				if strings.Contains(s, bad) {
					t.Errorf("section contains %q:\n%s", bad, s)
				}
			}
			if tc.unchangedSince != 0 && strings.Contains(got, gitRerun) {
				t.Error("git re-run instruction remains elsewhere in brief")
			}
		})
	}
}

func localImplementerBrief(t *testing.T) string {
	t.Helper()
	in := baseBrief()
	in.Vendor = "claude-local"
	in.ProgressFile = "/state/runs/r1/tmp/progress-implementer.md"
	in.Allow = []string{"Read", "Edit", "Write", "Bash(go test*)"}
	got, err := BuildBrief(in)
	if err != nil {
		t.Fatal(err)
	}
	return got
}

// Former TestLocalImplementerStartsWithToolsAndNote, ...TrustsCheckedAnchors,
// ...OneTestAtATime, ...AnchorLog and ...WorkspaceLimitNamesNote: one brief, one
// subtest for each former test.
func TestLocalImplementerBriefSections(t *testing.T) {
	got := localImplementerBrief(t)
	t.Run("TestLocalImplementerStartsWithToolsAndNote", func(t *testing.T) {
		_, rest, _ := strings.Cut(got, "\n")
		if !strings.HasPrefix(rest, "\n## Tool rules\n\nAllowed forms, verbatim: Read; Edit; Write; Bash(go test*);") {
			t.Error("tool rules are not first after the role line")
		}
		prefix := got[:max(0, strings.Index(got, "Read the project's"))]
		for _, phrase := range []string{"one plain command per call", "no pipes", "An env prefix is allowed only where an allowed form starts with one.", "Write your progress note now", "/state/runs/r1/tmp/progress-implementer.md"} {
			if !strings.Contains(prefix, phrase) {
				t.Errorf("missing early instruction: %s", phrase)
			}
		}
	})
	_, work, _ := strings.Cut(got, "## Work\n")
	work, _, _ = strings.Cut(work, "## Later rounds")
	t.Run("TestLocalImplementerTrustsCheckedAnchors", func(t *testing.T) {
		for _, phrase := range []string{"anchors were checked by the spec check", "trust the symbol names"} {
			if !strings.Contains(work, phrase) {
				t.Errorf("local Work missing: %s", phrase)
			}
		}
		for _, phrase := range []string{"Re-anchor", "slicer edit", "the files the slice names"} {
			if strings.Contains(work, phrase) {
				t.Errorf("local Work still requests %s", phrase)
			}
		}
	})
	t.Run("TestLocalImplementerOneTestAtATime", func(t *testing.T) {
		steps := []string{"write one listed test", "see it fail", "write the code", "see it pass", "update the note", "next test", "After the last test", "mutation-check every new assertion", "full test suite"}
		previous := -1
		for _, phrase := range steps {
			pos := strings.Index(work, phrase)
			if pos < 0 || pos <= previous {
				t.Errorf("missing or out-of-order local step: %s", phrase)
			}
			previous = pos
		}
	})
	t.Run("TestLocalImplementerAnchorLog", func(t *testing.T) {
		for _, phrase := range []string{"Append an anchor log every few reads", "file:line symbol: purpose"} {
			if !strings.Contains(got, phrase) {
				t.Errorf("missing note instruction: %s", phrase)
			}
		}
	})
	t.Run("TestLocalImplementerWorkspaceLimitNamesNote", func(t *testing.T) {
		_, limit, ok := strings.Cut(got, "## Workspace limit\n")
		if !ok {
			t.Fatal("no workspace limit section")
		}
		limit, _, _ = strings.Cut(limit, "\n## ")
		if !strings.Contains(limit, "/state/runs/r1/tmp/progress-implementer.md") {
			t.Error("workspace limit does not name the progress note as a write exception")
		}
	})
}

func TestCloudImplementerByteBaseline(t *testing.T) {
	for _, vendor := range []string{"claude", "codex", "grok"} {
		t.Run(vendor, func(t *testing.T) {
			in := baseBrief()
			in.Vendor = vendor
			in.Allow = []string{"Read", "Edit", "Write", "Bash(go test*)"}
			got, err := BuildBrief(in)
			if err != nil {
				t.Fatal(err)
			}
			// Normalize the contract marker (S432). S384 adds the plain-v13
			// Outcome report guidance to the implementer prompt.
			// S417 adds guidance for reading named run reports with ork show.
			// S505 adds the sandbox socket-test note to the checklist.
			// S511 adds the one-Question-block, one-Decision-key paragraph.
			// S751 single-quotes the changelog text and says why.
			// S769 adds the Timed event report paragraph.
			// S763 adds the step that asks for a test per Implement step.
			// S811 adds the Helpers section to every brief.
			// S804 adds the Files resolution section and the re-anchor sentence.
			// S813 adds the refs sentence to that Helpers section.
			// S826 adds the no --root sentence to the Helpers section.
			// S851 adds the ork api tests sentence to the Helpers section.
			// S976 adds the --ci-path sentence to the Helpers section.
			// S946 adds the go test -run anchor and pipe rule to the Done-when list.
			// S917 adds the passes-on-base marker exception to item 4.
			// S1057 single-quotes the slicer edit body in step 2.
			// S994: this allowlist admits no ork api, so Helpers says they are denied.
			// S949 asks for one Mutation line per mutation in report part 5.
			// S1222 states the allowed Decision key characters.
			// S1071 scopes the -run pipe rule to an unquoted pipe.
			// S1694 adds the refuted-report line to the implementer prompt.
			// S1232 adds the backslash-u escape bullet to the implementer Rules.
			// S1827 adds the whole-slice refutation sentence to the implementer prompt.
			// S1881 adds the [change] and [keep] option tags to the Question block.
			// S1899 adds the Routine: yes mark paragraph after the option tags.
			// S1808 adds the Test run report paragraph and points the sandbox sentence at it.
			// S1308 adds the several-range form of the Mutation line to the mutation table.
			// S1721 says the Outcome line is never a heading in the implementer prompt.
			// S1905 asks for one Mutation line per mutation and test in report part 5.
			got = strings.Replace(got, "Role: implementer. Contract: relay v13\n", "Role: implementer. Contract: relay v12\n", 1)
			var want string
			switch vendor {
			case "claude":
				// S1443: the claude write brief's -run anchor sentence changed.
				// S1873: the -run sentences gain the verbose-form sentence.
				// S1908: the claude write brief gains the Grep tool rg line.
				want = "425fe2b931d49deab681e67464c72f4b93047dfc46ea135ec4aef76c2246478d"
			case "codex":
				// S928: a Codex write role gets the final-message report rule.
				want = "da662478c6c330ad4f6acaf075eb4608ae7303247af612c144fa559f95776932"
			case "grok":
				// S305: a grok implementer's checklist names dontAsk mode.
				want = "b13ecd2e40f7b6492ca549e1fd8022348c5491dc6f3d8fe665a5b72465b6b539"
			default:
				t.Fatalf("no baseline hash for vendor %q", vendor)
			}
			if fmt.Sprintf("%x", sha256.Sum256([]byte(got))) != want {
				t.Fatalf("%s cloud brief changed %x", vendor, sha256.Sum256([]byte(got)))
			}
		})
	}
}

func TestLocalImplementerMutationCheckRunsOnce(t *testing.T) {
	in := baseBrief()
	in.Vendor = "claude-local"
	in.ProgressFile = "/state/runs/r1/tmp/progress-implementer.md"
	in.Allow = []string{"Read", "Edit", "Write", "Bash(go test*)"}
	in.SliceJSON = `{"id":"S04","slice":{"sections":[{"heading":"Failing tests","body":"- ` + "`TestA`" + `: first.\n- ` + "`TestB`" + `: second."}]}}`
	got, err := BuildBrief(in)
	if err != nil {
		t.Fatal(err)
	}
	_, done, ok := strings.Cut(got, "## Done when\n")
	if !ok {
		t.Fatal("no Done when section")
	}
	done, _, _ = strings.Cut(done, "\n## ")
	if n := strings.Count(done, "mutation-check every new assertion"); n != 1 {
		t.Fatalf("Done when names the mutation check %d times, want once", n)
	}
	for _, phrase := range []string{"TestA", "TestB"} {
		if !strings.Contains(done, phrase+"`: first.") && !strings.Contains(done, phrase+"`: second.") {
			t.Fatalf("Done when lost the %s item", phrase)
		}
	}
	if !strings.Contains(done, "After the last listed test, mutation-check every new assertion once") || !strings.Contains(done, "full test suite of each affected project once") {
		t.Fatal("Done when lacks the once-after-the-last-test item")
	}
	cloud := baseBrief()
	cloud.Vendor = "claude"
	cloud.Allow = in.Allow
	cloud.SliceJSON = in.SliceJSON
	cb, err := BuildBrief(cloud)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Count(cb, "mutation-check every new assertion") != 2 {
		t.Fatal("cloud Done when no longer mutation-checks each failing test")
	}
}

func TestLocalImplementerBriefIsShorter(t *testing.T) {
	local := localImplementerBrief(t)
	in := baseBrief()
	in.Vendor = "claude"
	in.ProgressFile = "/state/runs/r1/tmp/progress-implementer.md"
	in.Allow = []string{"Read", "Edit", "Write", "Bash(go test*)"}
	cloud, err := BuildBrief(in)
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("local=%d bytes cloud=%d bytes", len(local), len(cloud))
	if len(local) >= len(cloud) {
		t.Fatal("local implementer brief is not shorter than cloud")
	}
}

func TestReadOnlyProgressBriefException(t *testing.T) {
	in := baseBrief()
	in.Vendor, in.Role, in.ReadOnly = "claude-local", RoleReviewer, true
	in.ProgressFile = "/state/runs/r1/tmp/progress-reviewer.md"
	got, err := BuildBrief(in)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(got, "The sole exception to the read-only and workspace rules above is") || !strings.Contains(got, "After each step") || !strings.Contains(got, in.ProgressFile) {
		t.Fatal("read-only brief lacks its scoped progress exception")
	}
}

// A Claude reviewer, gate or architect with a process temp dir is told it may
// write and copy there (S510, S668, S714, S966, S1456); the runner grants the
// write under the same condition. One table holds the rows of the former
// TestReviewerBriefSaysItMayWriteItsTempDir,
// TestArchitectBriefSaysItMayWriteItsTempDir,
// TestArchitectBriefSaysItMayCopyIntoItsTempDir,
// TestReviewerBriefSaysItMayCopyIntoItsTempDir and
// TestReviewerBriefNamesTheExactCopyForm; every sentence must be present or
// absent together for each row.
func TestBriefTempDirGrantSentences(t *testing.T) {
	const (
		localNote    = "this note and the files in its temp directory are the only files it may change"
		copyPrefix   = "You may copy a file from the worktree into your temp directory"
		copySentence = "You may copy a file from the worktree into your temp directory with `cp WORKTREE/PATH TMPDIR`, then change the copy there, for example to overlay a product file for a revert probe."
		formSentence = "The destination must be exactly the temp directory path printed under \"Your temp directory\", with no trailing slash, no sub-directory and no file name; more than one worktree file may come before it, for example `cp WORKTREE/PATH1 WORKTREE/PATH2 TMPDIR`."
	)
	sentences := []string{
		"You may create and change files under your temp directory with Edit or Write",
		"That is the only place you may write; the tree stays unchanged.",
		copyPrefix, copySentence, formSentence,
	}
	for _, tc := range []struct {
		name, vendor, role, tmp string
		want                    bool
	}{
		{"cloud reviewer", "claude", RoleReviewer, "/state/t/r1/reviewer-1", true},
		{"local reviewer", "claude-local", RoleReviewer, "/state/t/r1/reviewer-1", true},
		{"reviewer without a process temp dir", "claude", RoleReviewer, "", false},
		{"codex reviewer", "codex", RoleReviewer, "/state/t/r1/reviewer-1", false},
		{"grok reviewer", "grok", RoleReviewer, "/state/t/r1/reviewer-1", false},
		{"codex-local reviewer", "codex-local", RoleReviewer, "/state/t/r1/reviewer-1", false},
		{"grok-local reviewer", "grok-local", RoleReviewer, "/state/t/r1/reviewer-1", false},
		{"gate", "claude", RoleGate, "/state/t/r1/gate-1", true},
		{"local gate", "claude-local", RoleGate, "/state/t/r1/gate-1", true},
		{"codex gate", "codex", RoleGate, "/state/t/r1/gate-1", false},
		{"gate without a process temp dir", "claude", RoleGate, "", false},
		{"cloud architect", "claude", RoleArchitect, "/state/t/r1/architect-1", true},
		{"local architect", "claude-local", RoleArchitect, "/state/t/r1/architect-1", true},
		{"architect without TMPDir", "claude", RoleArchitect, "", false},
		{"local architect without TMPDir", "claude-local", RoleArchitect, "", false},
		{"codex architect", "codex", RoleArchitect, "/state/t/r1/architect-1", false},
		{"grok architect", "grok", RoleArchitect, "/state/t/r1/architect-1", false},
		{"codex-local architect", "codex-local", RoleArchitect, "/state/t/r1/architect-1", false},
		{"grok-local architect", "grok-local", RoleArchitect, "/state/t/r1/architect-1", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			in := baseBrief()
			in.Vendor, in.Role, in.ReadOnly, in.TMPDir = tc.vendor, tc.role, true, tc.tmp
			in.ProgressFile = "/state/runs/r1/tmp/progress-reviewer.md"
			got, err := BuildBrief(in)
			if err != nil {
				t.Fatal(err)
			}
			for _, sentence := range sentences {
				if present := strings.Contains(got, sentence); present != tc.want {
					t.Errorf("sentence %q present = %v, want %v", sentence, present, tc.want)
				}
			}
			if present, want := strings.Contains(got, localNote), tc.want && tc.vendor == "claude-local"; present != want {
				t.Errorf("local progress note wording present = %v, want %v", present, want)
			}
			if tc.want && !strings.Contains(got, "with `cp WORKTREE/PATH TMPDIR`, then change the copy there") {
				t.Error("the existing copy sentence is gone")
			}
			example := "For example, `cp " + in.Worktree + "/pkg/file.go " + tc.tmp + "`"
			if present := strings.Contains(got, example); present != tc.want {
				t.Errorf("example %q present = %v, want %v", example, present, tc.want)
			}
			examplePrefix := "For example, `cp " + in.Worktree + "/pkg/file.go"
			if present := strings.Contains(got, examplePrefix); present != tc.want {
				t.Errorf("example prefix %q present = %v, want %v", examplePrefix, present, tc.want)
			}
		})
	}
}

// The cp example in a Claude reviewer brief uses the real worktree and temp
// directory paths and names the resulting copy (S1730); the grant for the
// same paths must admit the example command, and a path the grant refuses
// gives no example.
func TestBriefCopyExampleMatchesGrant(t *testing.T) {
	in := baseBrief()
	in.Vendor, in.Role, in.ReadOnly = "claude", RoleReviewer, true
	in.Worktree, in.TMPDir = "/nonexistent/wt", "/nonexistent/tmp"
	in.ProgressFile = "/state/runs/r1/tmp/progress-reviewer.md"
	got, err := BuildBrief(in)
	if err != nil {
		t.Fatal(err)
	}
	want := "For example, `cp /nonexistent/wt/pkg/file.go /nonexistent/tmp` makes `/nonexistent/tmp/file.go`: the copy keeps its name."
	if !strings.Contains(got, want) {
		t.Errorf("brief lacks the example sentence %q", want)
	}
	if matches := matchingEntries(ReviewerTempCopies(in.Worktree, in.TMPDir), "cp /nonexistent/wt/pkg/file.go /nonexistent/tmp"); len(matches) == 0 {
		t.Error("the grant admits no entry for the example command")
	}
	in.Worktree = "/nonexistent/my tree"
	got, err = BuildBrief(in)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(got, "For example, `cp ") {
		t.Error("brief shows a cp example for a path the grant refuses")
	}
	if !strings.Contains(got, "You may copy a file from the worktree into your temp directory with `cp WORKTREE/PATH TMPDIR`") {
		t.Error("brief lost the placeholder copy sentence")
	}
}

// A Claude reviewer, gate, spec check or spec draft with a process temp dir is
// told it may run its own Python script there in isolated mode (adj 1268, S1130,
// adj 1390, adj 1391). The architect and the other vendors get no such sentence.
func TestBriefTempPythonSentence(t *testing.T) {
	const sentence = "python3 -I TMPDIR/SCRIPT.py"
	for _, tc := range []struct {
		name, vendor, role, tmp string
		want                    bool
	}{
		{"cloud reviewer", "claude", RoleReviewer, "/state/t/r1/reviewer-1", true},
		{"local reviewer", "claude-local", RoleReviewer, "/state/t/r1/reviewer-1", true},
		{"cloud gate", "claude", RoleGate, "/state/t/r1/gate-1", true},
		{"local gate", "claude-local", RoleGate, "/state/t/r1/gate-1", true},
		{"cloud architect", "claude", RoleArchitect, "/state/t/r1/architect-1", false},
		{"reviewer without a process temp dir", "claude", RoleReviewer, "", false},
		{"codex reviewer", "codex", RoleReviewer, "/state/t/r1/reviewer-1", false},
		{"grok gate", "grok", RoleGate, "/state/t/r1/gate-1", false},
		{"cloud spec check", "claude", RoleSpecCheck, "/state/t/r1/spec-check-1", true},
		{"local spec check", "claude-local", RoleSpecCheck, "/state/t/r1/spec-check-1", true},
		{"cloud spec draft", "claude", RoleSpecDraft, "/state/t/r1/spec-draft-1", true},
		{"local spec draft", "claude-local", RoleSpecDraft, "/state/t/r1/spec-draft-1", true},
		{"spec check without a process temp dir", "claude", RoleSpecCheck, "", false},
		{"codex spec check", "codex", RoleSpecCheck, "/state/t/r1/spec-check-1", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			in := baseBrief()
			in.Vendor, in.Role, in.ReadOnly, in.TMPDir = tc.vendor, tc.role, true, tc.tmp
			in.ProgressFile = "/state/runs/r1/tmp/progress-reviewer.md"
			got, err := BuildBrief(in)
			if err != nil {
				t.Fatal(err)
			}
			if present := strings.Contains(got, sentence); present != tc.want {
				t.Errorf("sentence %q present = %v, want %v", sentence, present, tc.want)
			}
		})
	}
}

// A Claude reviewer or gate with a process temp dir is told how to smoke-test
// the worktree's CLI with go run, pinned to its temp dir (S1325, adj 1357). The
// architect and the other vendors and roles get no such sentence.
func TestBriefTempCLIRunSentence(t *testing.T) {
	const worktree = "/work/tree"
	const sentence = "go -C " + worktree + " run ./cmd/NAME ARGS --root TMPDIR"
	// The done-when item of the same brief makes the one env prefix an exception
	// (S1325, adj 1357), so a granted brief does not also forbid it.
	const exception = "The one env prefix allowed is the `go run` smoke-test form under Your files."
	for _, tc := range []struct {
		name, vendor, role, tmp string
		want                    bool
	}{
		{"cloud reviewer", "claude", RoleReviewer, "/state/t/r1/reviewer-1", true},
		{"local reviewer", "claude-local", RoleReviewer, "/state/t/r1/reviewer-1", true},
		{"cloud gate", "claude", RoleGate, "/state/t/r1/gate-1", true},
		{"local gate", "claude-local", RoleGate, "/state/t/r1/gate-1", true},
		{"cloud architect", "claude", RoleArchitect, "/state/t/r1/architect-1", false},
		{"reviewer without a process temp dir", "claude", RoleReviewer, "", false},
		{"codex reviewer", "codex", RoleReviewer, "/state/t/r1/reviewer-1", false},
		{"grok gate", "grok", RoleGate, "/state/t/r1/gate-1", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			in := baseBrief()
			in.Vendor, in.Role, in.ReadOnly, in.TMPDir, in.Worktree = tc.vendor, tc.role, true, tc.tmp, worktree
			in.ProgressFile = "/state/runs/r1/tmp/progress-reviewer.md"
			got, err := BuildBrief(in)
			if err != nil {
				t.Fatal(err)
			}
			if present := strings.Contains(got, sentence); present != tc.want {
				t.Errorf("sentence %q present = %v, want %v", sentence, present, tc.want)
			}
			if present := strings.Contains(got, exception); present != tc.want {
				t.Errorf("exception %q present = %v, want %v", exception, present, tc.want)
			}
		})
	}
}

// A Claude architect, reviewer or gate with a process temp dir is told it may run
// probe.go from that dir with go run (S1263, adj 1329). The spec check, the other
// vendors and a role with no process temp dir get no such sentence.
func TestBriefTempGoRunSentence(t *testing.T) {
	const sentence = "go run TMPDIR/probe.go"
	for _, tc := range []struct {
		name, vendor, role, tmp string
		want                    bool
	}{
		{"cloud reviewer", "claude", RoleReviewer, "/state/t/r1/reviewer-1", true},
		{"local reviewer", "claude-local", RoleReviewer, "/state/t/r1/reviewer-1", true},
		{"cloud gate", "claude", RoleGate, "/state/t/r1/gate-1", true},
		{"local gate", "claude-local", RoleGate, "/state/t/r1/gate-1", true},
		{"cloud architect", "claude", RoleArchitect, "/state/t/r1/architect-1", true},
		{"local architect", "claude-local", RoleArchitect, "/state/t/r1/architect-1", true},
		{"reviewer without a process temp dir", "claude", RoleReviewer, "", false},
		{"codex reviewer", "codex", RoleReviewer, "/state/t/r1/reviewer-1", false},
		{"grok gate", "grok", RoleGate, "/state/t/r1/gate-1", false},
		{"cloud spec check", "claude", RoleSpecCheck, "/state/t/r1/spec-check-1", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			in := baseBrief()
			in.Vendor, in.Role, in.ReadOnly, in.TMPDir = tc.vendor, tc.role, true, tc.tmp
			in.ProgressFile = "/state/runs/r1/tmp/progress-reviewer.md"
			got, err := BuildBrief(in)
			if err != nil {
				t.Fatal(err)
			}
			if present := strings.Contains(got, sentence); present != tc.want {
				t.Errorf("sentence %q present = %v, want %v", sentence, present, tc.want)
			}
		})
	}
}

func TestLocalBriefHasTargetedReads(t *testing.T) {
	for _, vendor := range []string{"claude-local", "codex-local", "grok-local", "claude", "codex", "grok"} {
		for _, role := range []string{RoleImplementer, RoleReviewer, RoleGate, RoleArchitect, RoleSpecCheck, RoleUI} {
			capPhrase := "Never read a whole file over about 500 lines."
			if role == RoleImplementer {
				capPhrase = "Never read a whole file over about 150 lines; Grep for the symbol and Read 150 lines around it."
			}
			for _, phrase := range []string{"Read files in targeted ranges (offset and limit), or grep first.", capPhrase, "Keep reasoning brief."} {
				t.Run(vendor+"/"+role+"/"+phrase, func(t *testing.T) {
					in := baseBrief()
					in.Vendor, in.Role = vendor, role
					got, err := BuildBrief(in)
					if err != nil {
						t.Fatal(err)
					}
					if strings.Contains(got, phrase) != strings.HasSuffix(vendor, "-local") {
						t.Fatalf("brief targeted-read guidance %q: vendor %s", phrase, vendor)
					}
				})
			}
		}
	}
}

func TestLocalBriefKeepsItsAdapterRules(t *testing.T) {
	for _, tc := range []struct {
		vendor, role, want string
		readonly           bool
	}{
		{"claude-local", RoleUI, "Load these skills for the UI pass: tui-design", true},
		{"claude-local", RoleImplementer, "Change files with the Edit and Write tools only", false},
		{"grok-local", RoleReviewer, "Grok plan mode:", true},
	} {
		t.Run(tc.vendor+"/"+tc.role, func(t *testing.T) {
			in := baseBrief()
			in.Role, in.Vendor, in.ReadOnly = tc.role, tc.vendor, tc.readonly
			in.UIPassSkills = []string{"tui-design"}
			in.Allow = DefaultImplementerAllowlist("go test ./...")
			got, err := BuildBrief(in)
			if err != nil || !strings.Contains(got, tc.want) {
				t.Fatalf("local brief missing %q: %v", tc.want, err)
			}
		})
	}
}

var claudeShellRules = []string{
	"Change files with the Edit and Write tools only: no `sed -i`, no scripts (python or others), no heredocs, no redirects into files.",
	"Run one plain command per shell call: no pipes, no `&&` or `;`, no command substitution, no `cd` (use absolute paths, `go -C DIR` and `git -C DIR`).",
	"If a command is denied, use an allowed form; do not retry it another way.",
}

func requireClaudeShellRules(t *testing.T, brief string) {
	t.Helper()
	_, done, ok := strings.Cut(brief, "## Done when\n\n")
	if !ok {
		t.Fatal("missing Done when")
	}
	previous := strings.Index(done, "Allowed forms, verbatim:")
	if previous < 0 {
		t.Fatal("missing resolved allowlist")
	}
	for _, rule := range claudeShellRules {
		pos := strings.Index(done, "- [ ] "+rule+"\n")
		if pos <= previous {
			t.Errorf("missing or misplaced shell rule: %s", rule)
		}
		previous = pos
	}
}

func TestClaudeImplementerBriefHasShellRules(t *testing.T) {
	in := baseBrief()
	in.Vendor = "claude"
	in.Allow = DefaultImplementerAllowlist("go test ./...")
	got, err := BuildBrief(in)
	if err != nil {
		t.Fatal(err)
	}
	requireClaudeShellRules(t, got)
}

func TestShellRulesOnlyForTheClaudeImplementer(t *testing.T) {
	for _, tc := range []struct {
		role, vendor string
		readOnly     bool
	}{
		{RoleImplementer, "codex", false}, {RoleImplementer, "", false},
		{RoleImplementer, "Claude", false}, {RoleImplementer, "claude", true},
		{RoleReviewer, "claude", false}, {RoleGate, "claude", false},
		{RoleArchitect, "claude", false}, {RoleUI, "claude", false},
		{RoleSpecCheck, "claude", false},
	} {
		t.Run(tc.role+"/"+tc.vendor+"/"+fmt.Sprint(tc.readOnly), func(t *testing.T) {
			in := baseBrief()
			in.Role, in.Vendor, in.ReadOnly = tc.role, tc.vendor, tc.readOnly
			got, err := BuildBrief(in)
			if err != nil {
				t.Fatal(err)
			}
			for _, rule := range claudeShellRules {
				if strings.Contains(got, rule) {
					t.Errorf("unexpected shell rule: %s", rule)
				}
			}
		})
	}
}

func TestShellRulesFollowTheRegistryAllowlist(t *testing.T) {
	for _, allow := range [][]string{{"Edit", "Bash(dotnet test*)"}, {"Edit"}, {"Edit", "Bash(check ```\nnext*)"}} {
		in := baseBrief()
		in.Vendor, in.Allow = "claude", allow
		want := "- [ ] Allowed forms, verbatim: " + strings.Join(allow, "; ") + "; any other command is denied; no pipes, no cd, no env prefix unless an entry allows it.\n"
		got, err := BuildBrief(in)
		if err != nil {
			t.Fatal(err)
		}
		requireClaudeShellRules(t, got)
		if strings.Count(got, want) != 1 || strings.Count(got, "Allowed forms, verbatim:") != 1 || strings.Contains(got, "slicer *") || strings.Contains(got, "## Shell commands") {
			t.Error("resolved allowlist changed or duplicated")
		}
	}
}

func TestFinishStepBriefKeepsTheShellRules(t *testing.T) {
	in := baseBrief()
	in.Vendor, in.Finish = "claude", true
	got, err := BuildBrief(in)
	if err != nil {
		t.Fatal(err)
	}
	requireClaudeShellRules(t, got)
}

func TestClaudeFallbackBriefListsTheRealAllowlist(t *testing.T) {
	h := fallbackHarness(t, RoleImplementer)
	h.runner.exits = map[string]ExitClass{"codex": ExitOutOfCredits}
	requireState(t, h.start(), runrec.StateAwaitingApproval)
	var vendors []string
	for _, req := range h.runner.requests() {
		if req.Role != RoleImplementer {
			continue
		}
		vendors = append(vendors, req.Vendor)
		if req.Vendor == "claude" {
			requireClaudeShellRules(t, req.Brief)
			want := "- [ ] Allowed forms, verbatim: " + strings.Join(req.Allowlist, "; ") + "; any other command is denied; no pipes, no cd, no env prefix unless an entry allows it.\n"
			if len(req.Allowlist) == 0 || strings.Count(req.Brief, want) != 1 || strings.Count(req.Brief, "Allowed forms, verbatim:") != 1 {
				t.Error("fallback brief does not list the request's real allowlist exactly once")
			}
		} else {
			for _, rule := range claudeShellRules {
				if strings.Contains(req.Brief, rule) {
					t.Errorf("codex brief has shell rule: %s", rule)
				}
			}
		}
	}
	if strings.Join(vendors, ",") != "codex,claude" {
		t.Fatalf("fallback vendors: %v", vendors)
	}
}

func TestSpecCheckFlagsUnrunnableChecks(t *testing.T) {
	in := baseBrief()
	in.Role = RoleSpecCheck
	raw, _ := json.Marshal([]any{map[string]any{"id": "S04", "slice": map[string]any{"sections": []map[string]string{{"heading": "Check", "body": "- `GOOS=linux go vet ./...`\n- `slicer check --root /old/checkout`"}}}}})
	in.SliceJSON = string(raw)
	got, err := BuildBrief(in)
	if err != nil {
		t.Fatal(err)
	}
	// S406: an env prefix is run by ork; a path outside the worktree is the
	// orchestrator's and is listed without a question.
	for _, want := range []string{"## Check commands ork runs\n\n- GOOS=linux go vet ./...\n", "## Orchestrator-run Check commands\n\n- slicer check --root /old/checkout\n"} {
		if !strings.Contains(got, want) {
			t.Errorf("spec-check brief lacks %q", want)
		}
	}
	if strings.Contains(got, "Orchestrator-only") {
		t.Error("spec-check brief still names Orchestrator-only Check commands")
	}
}

// S406 (adj 454): the brief splits Check lines three ways, in code.
func TestCheckSectionsSplitThreeWays(t *testing.T) {
	in := baseBrief()
	in.Role = RoleSpecCheck
	in.Allow = []string{"Bash(go vet *)"}
	body := "- `go vet ./...`\n- `go test ./internal/x -run 'A|B' -v`\n- `rg -n 'credential' testdata/vendors`\n- `go vet ./... && go test ./...`\n- `go test ./... | tee out`"
	raw, _ := json.Marshal([]any{map[string]any{"id": "S04", "slice": map[string]any{"sections": []map[string]string{{"heading": "Check", "body": body}}}}})
	in.SliceJSON = string(raw)
	got, err := BuildBrief(in)
	if err != nil {
		t.Fatal(err)
	}
	want := "Check command classification for S04:\n\n" +
		"## Implementer-runnable Check commands\n\n- go vet ./...\n\n" +
		"## Check commands ork runs\n\n- go test ./internal/x -run 'A|B' -v\n- rg -n 'credential' testdata/vendors\n- go vet ./... && go test ./...\n\n" +
		"## Orchestrator-run Check commands\n\n- go test ./... | tee out\n\n"
	if !strings.Contains(got, want) {
		_, section, _ := strings.Cut(got, "Check command classification for S04:")
		t.Errorf("check sections are not split three ways; got:\n%s", section)
	}
}

// S1936: list items starting with a backticked span that ork did not parse
// are named under their own heading, or the heading is absent.
func TestCheckSectionsListUnparsedItems(t *testing.T) {
	for _, tc := range []struct {
		name string
		body string
		want []string
	}{
		{"numbered", "1. `go test ./...` passes\n2. `gofmt -l .` prints nothing", []string{"go test ./...", "gofmt -l ."}},
		{"star after prose", "Run these:\n* `go vet ./...` exits 0", []string{"go vet ./..."}},
		{"indented", "- `go vet ./...`\n  - `go test ./...` passes", []string{"go test ./..."}},
		{"acceptance no commands", "Acceptance criteria:\n- `go vet ./...` passes", []string{"go vet ./..."}},
		{"human", "1. `ork tui` [HUMAN CHECK] shows the run", nil},
		{"all parsed", "- `go test ./...` passes\n- `gofmt -l .` prints nothing\n- `go vet ./...` exits 0", nil},
		{"prose item", "1. Run `go vet ./...`", nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			in := baseBrief()
			in.Role = RoleSpecCheck
			raw, _ := json.Marshal([]any{map[string]any{"id": "S04", "slice": map[string]any{"sections": []map[string]string{{"heading": "Check", "body": tc.body}}}}})
			in.SliceJSON = string(raw)
			got, err := BuildBrief(in)
			if err != nil {
				t.Fatal(err)
			}
			const heading = "## Check list items ork did not parse"
			if tc.want == nil {
				if strings.Contains(got, heading) {
					t.Errorf("heading present for %s; got:\n%s", tc.name, got)
				}
				return
			}
			idx := strings.Index(got, heading)
			if idx < 0 {
				t.Fatalf("heading absent for %s; got:\n%s", tc.name, got)
			}
			section := got[idx:]
			if !strings.Contains(section, "ork runs none of these.") {
				t.Errorf("section lacks sentence for %s:\n%s", tc.name, section)
			}
			var bullets []string
			for _, line := range strings.Split(section, "\n")[1:] {
				if line == "" {
					if len(bullets) > 0 {
						break
					}
					continue
				}
				if strings.HasPrefix(line, "- ") {
					bullets = append(bullets, strings.TrimPrefix(line, "- "))
				}
			}
			if strings.Join(bullets, "\x00") != strings.Join(tc.want, "\x00") {
				t.Errorf("unparsed bullets for %s = %q, want %q", tc.name, bullets, tc.want)
			}
			if tc.name == "numbered" {
				for _, group := range []string{"Implementer-runnable Check commands", "Check commands ork runs", "Orchestrator-run Check commands"} {
					if !strings.Contains(got, "## "+group+"\n\nnone\n") {
						t.Errorf("numbered case: group %q does not read none; got:\n%s", group, got)
					}
				}
			}
			if tc.name == "indented" && !strings.Contains(got[:idx], "- go vet ./...\n") {
				t.Errorf("indented case: parsed go vet ./... not listed before the unparsed heading; got:\n%s", got)
			}
		})
	}
}

// S406: only an && outside quotes and escapes splits a line.
func TestSplitAndChain(t *testing.T) {
	for _, tc := range []struct {
		command string
		want    []string
	}{
		{"go vet ./...", []string{"go vet ./..."}},
		{"a && b", []string{"a", "b"}},
		{"a  &&  b&&c", []string{"a", "b", "c"}},
		{"rg 'a && b' docs", []string{"rg 'a && b' docs"}},
		{`rg "a && b" docs`, []string{`rg "a && b" docs`}},
		{`rg "a\" && b" x && y`, []string{`rg "a\" && b" x`, "y"}},
		{"a & b", []string{"a & b"}},
		{"a &&", []string{"a", ""}},
	} {
		if got := splitAndChain(tc.command); strings.Join(got, "\x00") != strings.Join(tc.want, "\x00") {
			t.Errorf("splitAndChain(%q) = %q, want %q", tc.command, got, tc.want)
		}
	}
}

// S406: ork runs a plain && chain, so checkRunByOrk is true for it and false for
// a line with real shell syntax or a part ork would not run.
func TestCheckRunByOrk(t *testing.T) {
	const worktree = "/p/.worktrees/S04"
	for _, tc := range []struct {
		command string
		want    bool
	}{
		{"go vet ./...", true},
		{"GOOS=linux go vet ./...", true},
		{"go test ./x -run 'A|B' -v", true},
		{"rg -n 'a && b' docs", true},
		{"go vet ./... && go test ./...", true},
		{"go vet ./... && GOOS=linux go test ./... && gofmt -l .", true},
		{"go test ./... | tee out", false},
		{"go test ./... ; go vet ./...", false},
		{"go test ./... & go vet ./...", false},
		{"go vet ./... &&", false},
		{"&& go vet ./...", false},
		{"go vet ./... && && go test ./...", false},
		{"go vet ./... && go test /old/checkout", false},
		{"go vet ./... && go test ./... | tee out", false},
		{"go vet ./... && go test $X", false},
		{"go vet ./... && --yes", false},
		{"slicer check --root /old/checkout", false},
		{"--yes", false},
		{`test -z "$(gofmt -l .)"`, true},
		{`test -z "$(gofmt -l internal cmd)"`, true},
		{`test -z "$(gofmt -l ../x)"`, false},
		{`test -z "$(gofmt -l $(ls))"`, false},
		{`test -z "$(gofmt -l  )"`, false},
		{`test -z "$(gofmt -l . && rm x)"`, false},
	} {
		if got := checkRunByOrk(tc.command, worktree, worktree); got != tc.want {
			t.Errorf("checkRunByOrk(%q) = %v, want %v", tc.command, got, tc.want)
		}
	}
}

// S1775: a test -z "$(gofmt -l DIRS)" line runs as gofmt -l DIRS that must print
// nothing.
func TestCheckRowsMapsGofmtTestZ(t *testing.T) {
	const worktree = "/p/.worktrees/S04"
	rows := checkRows(sliceCheckCommand{command: `test -z "$(gofmt -l ./internal)"`}, worktree, worktree, 1)
	if len(rows) != 1 {
		t.Fatalf("checkRows returned %d rows, want 1", len(rows))
	}
	row := rows[0]
	if row.command != "gofmt -l ./internal" || !row.empty || row.notRun != "" {
		t.Errorf("row = command %q, empty %v, notRun %q; want command %q, empty true, notRun \"\"",
			row.command, row.empty, row.notRun, "gofmt -l ./internal")
	}
}

// S524: read-only pipelines run without extending the plain-command allowlist.
func TestCheckRunByOrkRunsAReadOnlyPipeline(t *testing.T) {
	for _, command := range []string{
		"ls testdata/golden | rg 'runtree-fix-round-real'", "ls a | rg b | rg c",
		"rg -n A docs | rg B", "ls . | rg 'a|b'", "ls . | rg x && ls docs | rg y",
	} {
		t.Run(command, func(t *testing.T) {
			if !checkRunByOrk(command, "/p/worktree", "/p/worktree") {
				t.Errorf("read-only pipeline is not ork-run: %s", command)
			}
		})
	}
	for _, command := range []string{
		"go test ./... | tee out", "go test ./... | rg x", "ls . | cat", "ls . | go vet ./...",
		"ls . |", "| rg x", "ls . || rg x", "ls . |& rg x",
		"A=1 ls . | rg x", "ls . | A=1 rg x", "ls /old/checkout | rg x", "ls ../x | rg y",
		"ls . | rg x > out", "ls . | rg $X", "ls . | rg --pre ./x y",
		"ls . | rg --pre=./x y", "ls . | rg --hostname-bin=x y", "ls . | rg --hostname-bin x y",
	} {
		t.Run(command, func(t *testing.T) {
			if checkRunByOrk(command, "/p/worktree", "/p/worktree") {
				t.Errorf("unsupported pipeline is ork-run: %s", command)
			}
		})
	}
}

func TestCheckSectionsListAPipelineAmongTheCommandsOrkRuns(t *testing.T) {
	in := baseBrief()
	in.Role = RoleSpecCheck
	in.Allow = []string{"Bash(go vet *)"}
	raw, _ := json.Marshal([]any{map[string]any{"id": "S04", "slice": map[string]any{"sections": []map[string]string{{"heading": "Check", "body": "- `ls testdata/golden | rg 'runtree-fix-round-real'`\n- `go test ./... | tee out`"}}}}})
	in.SliceJSON = string(raw)
	got, err := BuildBrief(in)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"## Check commands ork runs\n\n- ls testdata/golden | rg 'runtree-fix-round-real'\n",
		"## Orchestrator-run Check commands\n\n- go test ./... | tee out\n",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("brief lacks pipeline classification %q", want)
		}
	}
}

// S1206 (adj 1309): a Check line that runs go run of a worktree package over a
// path in CheckPaths is run by ork for every vendor. The path is classified,
// not granted: the brief names no read for it.
func TestBriefListsCitedGoRunAsOrkRun(t *testing.T) {
	const drift = "go run ./parity/drift --py-src /ref/tree"
	raw, _ := json.Marshal(map[string]any{"id": "S04", "slice": map[string]any{"sections": []map[string]string{{"heading": "Check", "body": "- `" + drift + "`"}}}})
	gate := baseBrief()
	gate.Role, gate.Vendor, gate.SliceJSON, gate.CheckPaths = RoleGate, "codex", string(raw), []string{"/ref/tree"}
	got, err := BuildBrief(gate)
	if err != nil {
		t.Fatal(err)
	}
	if want := "## Check commands ork runs\n\n- " + drift + "\n"; !strings.Contains(got, want) {
		t.Errorf("gate brief lacks %q", want)
	}
	impl := baseBrief()
	impl.Vendor, impl.SliceJSON, impl.Allow = "codex", string(raw), []string{"Bash(go vet *)"}
	control, err := BuildBrief(impl)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(control, "do not run it: `"+drift+"`") {
		t.Errorf("a line with no CheckPaths is run by ork")
	}
	impl.CheckPaths = []string{"/ref/tree"}
	got, err = BuildBrief(impl)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(got, "do not run it: `"+drift+"`") {
		t.Errorf("implementer brief does not leave the line to ork")
	}
}

// S1750: a subfolder project judges a Check row's relative paths from the
// project folder, as runSliceChecks runs it. A ../ path that stays inside the
// worktree is a command ork runs; one that leaves the worktree is not.
func TestCheckSectionsJudgePathsFromTheCheckDir(t *testing.T) {
	worktree := t.TempDir()
	sub := filepath.Join(worktree, "sub")
	if err := os.MkdirAll(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(worktree, "tool.sh"), []byte("#!/bin/sh\nexit 0\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	in := baseBrief()
	in.Role = RoleSpecCheck
	in.Worktree = worktree
	in.CheckDir = sub
	in.Allow = []string{"Bash(go vet *)"}
	raw, _ := json.Marshal([]any{map[string]any{"id": "S04", "slice": map[string]any{"sections": []map[string]string{{"heading": "Check", "body": "- `../tool.sh arg`\n- `../../tool.sh arg`"}}}}})
	in.SliceJSON = string(raw)
	got, err := BuildBrief(in)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"## Check commands ork runs\n\n- ../tool.sh arg\n",
		"## Orchestrator-run Check commands\n\n- ../../tool.sh arg\n",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("brief lacks classification %q", want)
		}
	}
}

// S1800: a role's session starts at the worktree root, so a brief whose Check
// folder is a subfolder names that folder and says how to reach its files.
func TestBriefNamesTheCheckFolderWhenItIsNotTheWorktree(t *testing.T) {
	worktree := t.TempDir()
	sub := filepath.Join(worktree, "libraries", "p")
	if err := os.MkdirAll(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	in := baseBrief()
	in.Worktree = worktree
	in.CheckDir = sub
	got, err := BuildBrief(in)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"## Check folder\n\n",
		"`" + sub + "`",
		"Your session stays at the worktree root",
		"Do not change directory",
		"by its absolute path under this folder",
		"`go -C`",
		"`git -C`",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("brief lacks %q", want)
		}
	}
}

// S2076: in a subfolder project the Check folder section tells the role to pass
// --root with that folder after the subcommand of every slicer command.
func TestBriefTellsTheRoleToPassRootToSlicerInASubfolderProject(t *testing.T) {
	worktree := t.TempDir()
	sub := filepath.Join(worktree, "libraries", "p")
	if err := os.MkdirAll(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	in := baseBrief()
	in.Worktree = worktree
	in.CheckDir = sub
	got, err := BuildBrief(in)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"put `--root " + sub + "` after the subcommand of every slicer command",
		"`slicer show ID --root " + sub + "`",
		"`ork api spec ID --root " + sub + "` and `ork api config KEY --root " + sub + "`",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("brief lacks %q", want)
		}
	}
}

// S1800: with no Check folder, or one equal to the worktree, the brief has no
// Check folder section. ork:passes-on-base
func TestBriefOmitsTheCheckFolderWhenItIsTheWorktree(t *testing.T) {
	worktree := t.TempDir()
	for _, checkDir := range []string{"", worktree} {
		in := baseBrief()
		in.Worktree = worktree
		in.CheckDir = checkDir
		got, err := BuildBrief(in)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(got, "## Check folder") {
			t.Errorf("CheckDir %q: brief has a Check folder section", checkDir)
		}
	}
}

// S1750: the Check lint reads a relative command word from the check folder too.
func TestCheckWordRunnableJoinsRelativeWordsToTheCheckDir(t *testing.T) {
	worktree := t.TempDir()
	sub := filepath.Join(worktree, "sub")
	if err := os.MkdirAll(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(worktree, "tool.sh"), []byte("#!/bin/sh\nexit 0\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	if !checkWordRunnable("../tool.sh", worktree, sub, nil) {
		t.Error("a ../ word that stays inside the worktree is not runnable from the check folder")
	}
	if checkWordRunnable("../../tool.sh", worktree, sub, nil) {
		t.Error("a word that leaves the worktree is runnable")
	}
}

// S407: criteria bullets never reach the spec check as Check commands.
func TestCheckSectionsSkipAcceptanceCriteria(t *testing.T) {
	in := baseBrief()
	in.Role = RoleSpecCheck
	raw, _ := json.Marshal([]any{map[string]any{"id": "S04", "slice": map[string]any{"sections": []map[string]string{{"heading": "Check", "body": "Acceptance criteria:\n- the run prints `friction` once\n\nCommands:\n- `true` exits 0."}}}}})
	in.SliceJSON = string(raw)
	got, err := BuildBrief(in)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(got, "- true\n") {
		t.Error("spec-check brief lacks the command under Commands:")
	}
	if strings.Contains(got, "- friction\n") {
		t.Error("spec-check brief lists a backticked criterion as a Check command")
	}
}

func TestGateBriefSplitsCheckCommands(t *testing.T) {
	t.Run("prose", func(t *testing.T) {
		in := baseBrief()
		in.Role = RoleGate
		const prose = "No internal/tui change; no UI pass."
		raw, _ := json.Marshal(map[string]any{"slice": map[string]any{"sections": []map[string]string{{"heading": "Check", "body": "- " + prose}}}})
		in.SliceJSON = string(raw)
		got, err := BuildBrief(in)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(got, "- "+prose+"\n") {
			t.Error("prose Check bullet appears in a command list")
		}
	})
	for _, tc := range []struct {
		name, command, group string
	}{
		{"test", "go test ./...", "Implementer-runnable"},
		{"env", "GOOS=linux go vet ./...", "Check commands ork runs"},
		{"outside", "slicer check --root /old/checkout", "Orchestrator-run"},
		{"sibling-prefix", "go -C /p/.worktrees/S040 test ./...", "Orchestrator-run"},
		{"inside", "go -C /p/.worktrees/S04 test ./...", "Implementer-runnable"},
		{"unknown", "make check", "Check commands ork runs"},
		{"custom", "custom-check ./...", "Implementer-runnable"},
		{"compound", "go test ./...; make check", "Orchestrator-run"},
		{"and-chain", "make check && make test", "Check commands ork runs"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			in := baseBrief()
			in.Role = RoleGate
			in.Allow = append(DefaultImplementerAllowlist(""), "Bash(custom-check *)")
			raw, _ := json.Marshal(map[string]any{"slice": map[string]any{"sections": []map[string]string{{"heading": "Check", "body": "- `" + tc.command + "`"}}}})
			in.SliceJSON = string(raw)
			got, err := BuildBrief(in)
			if err != nil {
				t.Fatal(err)
			}
			heading := "## " + tc.group + " Check commands\n\n"
			if tc.group == "Check commands ork runs" {
				heading = "## Check commands ork runs\n\n"
			}
			if !strings.Contains(got, heading+"- "+tc.command+"\n") {
				t.Errorf("command classified incorrectly: want %q", heading+"- "+tc.command)
			}
		})
	}
}

func TestCheckCommandRunnableQuotedPipe(t *testing.T) {
	allow, err := ImplementerPreset("go", "")
	if err != nil {
		t.Fatal(err)
	}
	const worktree = "/p/.worktrees/S409"
	for _, tc := range []struct {
		name, command string
		runnable      bool
	}{
		{"single-quoted pipe", "go test ./internal/daemon -run 'MergedSpecCleanup|MergedCommitStopped' -v", true},
		{"double-quoted pipe", `go test ./internal/cli -run "SpecQuestion|PromptWraps" -v`, true},
		{"quoted redirect and semicolon", `go test ./... -run 'A>B;C&D<E'`, true},
		{"quoted dollar in single quotes", `go test ./... -run 'A$'`, true},
		{"dollar in double quotes", `go test ./... -run "A$B"`, false},
		{"backtick in double quotes", "go test ./... -run \"A`x`\"", false},
		{"unquoted pipe", "go test ./... | tee out", false},
		{"unquoted and", "go test ./... && rm -rf x", false},
		{"unquoted semicolon", "go test ./...; make check", false},
		{"unquoted redirect", "go test ./... > out", false},
		{"unquoted dollar", "go test ./... $X", false},
		{"unquoted pipe after quoted pipe", "go test ./... -run 'A|B' | tee out", false},
		{"unterminated quote", "go test ./... -run 'A|B", false},
		{"newline", "go test ./...\nrm -rf x", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := checkCommandRunnable(tc.command, worktree, allow); got != tc.runnable {
				t.Errorf("checkCommandRunnable(%q) = %v, want %v", tc.command, got, tc.runnable)
			}
		})
	}
	// An allowlist form that names the whole compound command still allows it.
	if !checkCommandRunnable("go test ./... | tee out", worktree, []string{"Bash(go test ./... | tee out)"}) {
		t.Error("an explicit whole-command form must allow its compound command")
	}
}

// The owner dropped rg from the presets (launch.allowlist-rg, adj 457): an rg
// Check line stays orchestrator-only, even with a quoted pipe.
func TestCheckCommandRunnableRgStaysOrchestratorOnly(t *testing.T) {
	const worktree = "/p/.worktrees/S409"
	lists := map[string][]string{"default": DefaultImplementerAllowlist("")}
	for _, name := range PresetNames() {
		list, err := ImplementerPreset(name, "")
		if err != nil {
			t.Fatal(err)
		}
		lists["preset "+name] = list
	}
	for name, list := range lists {
		for _, command := range []string{`rg -n "adj 416" docs/boundaries.md`, `rg -n 'a|b' docs`} {
			if checkCommandRunnable(command, worktree, list) {
				t.Errorf("%s: %q is runnable, want orchestrator-only", name, command)
			}
		}
	}
}

func TestGatePromptUsesOrkEvidence(t *testing.T) {
	in := baseBrief()
	in.Role = RoleGate
	got, err := BuildBrief(in)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"must accept ork's round check result", "The slice's own Check rows are required tests-green evidence", "Never fail tests-green solely for an orchestrator-run", "name them from ork's rows", "an earlier part of the chain failed", "Name which Check commands you ran", "Do not attempt commands your read-only mode cannot run"} {
		if !strings.Contains(got, want) {
			t.Errorf("gate brief lacks %q", want)
		}
	}
	if strings.Contains(got, "tests green: run the project's check and test commands yourself") {
		t.Error("gate still requires its own test run")
	}
}

func TestGateBriefClassifiesCheckCommandsAgainstThePinnedImplementerList(t *testing.T) {
	h := newHarness(t, func(o *harnessOpts) {
		o.routesFor = func(p, w string) []clitest.Route {
			raw, err := json.Marshal([]any{map[string]any{"id": "S04", "slice": map[string]any{"sections": []map[string]string{
				{"heading": "Check", "body": "- `go -C " + w + " test ./...`\n- `go -C " + w + "/sub test ./...`"},
			}}}})
			if err != nil {
				t.Fatal(err)
			}
			return []clitest.Route{{Tool: "slicer", Args: []string{"show", "S04", "--json", "--lean", "--root", w}, Stdout: string(raw)}}
		}
	})
	requireState(t, h.start(), runrec.StateAwaitingApproval)
	for _, req := range h.runner.requests() {
		if req.Role != RoleGate {
			continue
		}
		_, section, found := strings.Cut(req.Brief, "## Implementer-runnable Check commands\n\n")
		section, _, _ = strings.Cut(section, "\n## ")
		if !found || !strings.Contains(section, "- go -C "+h.W+" test ./...\n") {
			t.Errorf("gate runnable section lacks worktree test command: %s", section)
		}
		if strings.Contains(section, "go -C "+h.W+"/sub test ./...") {
			t.Errorf("gate classifies subdirectory test as implementer-runnable: %s", section)
		}
		return
	}
	t.Fatal("no gate request")
}

// S526, adj 659: a Check line goes into a brief with an unquoted -run pattern
// that holds | in single quotes, so a read-only role can run it as written.
func TestQuoteRunPipePattern(t *testing.T) {
	for _, tc := range []struct {
		name, command, want string
	}{
		{"separate word", "go test ./internal/cli -run A|B -v", "go test ./internal/cli -run 'A|B' -v"},
		{"equals form", "go test ./internal/cli -run=A|B", "go test ./internal/cli -run='A|B'"},
		{"last word", "go test ./internal/cli -run A|B", "go test ./internal/cli -run 'A|B'"},
		{"three alternatives", "go test ./... -run A|B|C", "go test ./... -run 'A|B|C'"},
		{"whitespace kept", "go  test\t-run   A|B  -v", "go  test\t-run   'A|B'  -v"},
		{"and chain quotes only the pattern", "go test ./... -run A|B && make check", "go test ./... -run 'A|B' && make check"},
		{"no pipe", "go test ./... -run A -v", "go test ./... -run A -v"},
		{"no run flag", "go test ./... -v", "go test ./... -v"},
		{"single quoted", "go test ./... -run 'A|B' -v", "go test ./... -run 'A|B' -v"},
		{"double quoted", `go test ./... -run "A|B" -v`, `go test ./... -run "A|B" -v`},
		{"single quoted equals", "go test ./... -run='A|B'", "go test ./... -run='A|B'"},
		{"semicolon", "go test ./... -run A|B;C", "go test ./... -run A|B;C"},
		{"ampersand", "go test ./... -run A|B&C", "go test ./... -run A|B&C"},
		{"less than", "go test ./... -run A|B<C", "go test ./... -run A|B<C"},
		{"greater than", "go test ./... -run A|B>C", "go test ./... -run A|B>C"},
		{"dollar", "go test ./... -run A|B$", "go test ./... -run A|B$"},
		{"backtick", "go test ./... -run A|B`x`", "go test ./... -run A|B`x`"},
		{"backslash", `go test ./... -run A|B\C`, `go test ./... -run A|B\C`},
		{"pipe first", "go test ./... -run |A", "go test ./... -run |A"},
		{"pipe last", "go test ./... -run A|", "go test ./... -run A|"},
		{"doubled pipe", "go test ./... -run A||B", "go test ./... -run A||B"},
		{"pipe is the word", "go test ./... -run | tee out", "go test ./... -run | tee out"},
		{"real pipe", "go test ./... | tee out", "go test ./... | tee out"},
		{"real pipe after pattern", "go test ./... -run A | tee out", "go test ./... -run A | tee out"},
		{"flag without pattern", "go test ./... -run", "go test ./... -run"},
		{"other flag", "go test ./... -skip A|B", "go test ./... -skip A|B"},
		{"unterminated quote", "go test ./... -run 'A|B", "go test ./... -run 'A|B"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := quoteRunPipe(tc.command); got != tc.want {
				t.Errorf("quoteRunPipe(%q) = %q, want %q", tc.command, got, tc.want)
			}
		})
	}
	t.Run("spans", func(t *testing.T) {
		const entry = "Run `go test ./... -run A|B` then `make check`, and a|b stays; -run C|D outside too."
		const want = "Run `go test ./... -run 'A|B'` then `make check`, and a|b stays; -run C|D outside too."
		if got := quoteRunPipeSpans(entry); got != want {
			t.Errorf("quoteRunPipeSpans = %q, want %q", got, want)
		}
	})
}

// Former TestGateBriefQuotesARunPatternWithAPipe and
// TestSpecCheckBriefQuotesARunPatternWithAPipe.
func TestBriefsQuoteARunPatternWithAPipe(t *testing.T) {
	for _, tc := range []struct {
		role, lead string
		list       bool
	}{
		{RoleGate, "", false},
		{RoleSpecCheck, "Check command classification for S04:\n\n", true},
	} {
		t.Run(tc.role, func(t *testing.T) {
			in := baseBrief()
			in.Role = tc.role
			in.Allow = DefaultImplementerAllowlist("")
			slice := map[string]any{"id": "S04", "slice": map[string]any{"sections": []map[string]string{{"heading": "Check", "body": "- `go test ./internal/cli -run A|B`"}}}}
			var payload any = slice
			if tc.list {
				payload = []any{slice}
			}
			raw, _ := json.Marshal(payload)
			in.SliceJSON = string(raw)
			got, err := BuildBrief(in)
			if err != nil {
				t.Fatal(err)
			}
			_, runnable, found := strings.Cut(got, tc.lead+"## Implementer-runnable Check commands\n\n")
			runnable, _, _ = strings.Cut(runnable, "\n## ")
			if !found || !strings.Contains(runnable, "- go test ./internal/cli -run 'A|B'\n") {
				t.Errorf("runnable list lacks the quoted command: %q", runnable)
			}
			if strings.Contains(got, "\n- go test ./internal/cli -run A|B\n") {
				t.Error("the unquoted command is listed")
			}
			if !tc.list && !strings.Contains(got, "-run A|B") {
				t.Error("the Slice JSON lost the stored text")
			}
		})
	}
}

const rendersTempNote = "A -renders directory in these commands is your temp directory, so the render writes nothing in the tree."

// Former TestReviewerBriefMovesARendersDirToTheTempDir and
// TestGateBriefMovesARendersDirToTheTempDir.
func TestBriefMovesARendersDirToTheTempDir(t *testing.T) {
	for _, role := range []string{RoleReviewer, RoleGate} {
		for _, processTemp := range []string{"", "/process/tmp"} {
			t.Run(role+"/"+processTemp, func(t *testing.T) {
				in := rendersBriefInput(role)
				in.TMPDir = processTemp
				wantTemp := in.TempDir
				if processTemp != "" {
					wantTemp = processTemp
				}
				got, err := BuildBrief(in)
				if err != nil {
					t.Fatal(err)
				}
				want := "## Implementer-runnable Check commands\n\n- go test ./internal/cli -run TestRenderCLIViews -renders " + wantTemp + "/renders -render-fixture show\n"
				if !strings.Contains(got, want) {
					t.Errorf("runnable list lacks rewritten command: want %q", want)
				}
				_, lists, _ := strings.Cut(got, "## Implementer-runnable Check commands\n\n")
				lists, _, _ = strings.Cut(lists, "## Done when")
				if strings.Contains(lists, ".scratch/S864") {
					t.Error("command lists retain stored renders path")
				}
				if !strings.Contains(got, "-renders .scratch/S864") {
					t.Error("Slice JSON lost stored renders path")
				}
				if strings.Count(got, rendersTempNote) != 1 {
					t.Error("want one temp render explanation per slice")
				}
			})
		}
	}
}

func rendersBriefInput(role string) BriefInput {
	in := baseBrief()
	in.Role = role
	in.Allow = DefaultImplementerAllowlist("")
	in.TempDir = "/state/runs/r1/tmp/reviewer-1"
	raw, _ := json.Marshal(map[string]any{"id": "S04", "slice": map[string]any{"sections": []map[string]string{{"heading": "Check", "body": "- `go test ./internal/cli -run TestRenderCLIViews -renders .scratch/S864 -render-fixture show`"}}}})
	in.SliceJSON = string(raw)
	return in
}

func TestSpecCheckBriefKeepsTheStoredRendersDir(t *testing.T) {
	for _, role := range []string{RoleSpecCheck, RoleImplementer} {
		in := rendersBriefInput(role)
		got, err := BuildBrief(in)
		if err != nil {
			t.Fatal(err)
		}
		if role == RoleSpecCheck && !strings.Contains(got, "## Implementer-runnable Check commands\n\n- go test ./internal/cli -run TestRenderCLIViews -renders .scratch/S864 -render-fixture show\n") {
			t.Error("spec check classification lost stored command")
		}
		if !strings.Contains(got, "-renders .scratch/S864") {
			t.Error("stored renders path missing")
		}
		if strings.Contains(got, rendersTempNote) {
			t.Error("unchanged command has temp render explanation")
		}
	}
}

func TestRendersBriefExplanationPerSlice(t *testing.T) {
	in := rendersBriefInput(RoleGate)
	in.SliceJSON = "[" + in.SliceJSON + "," + in.SliceJSON + "]"
	got, err := BuildBrief(in)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Count(got, rendersTempNote) != 2 {
		t.Error("want two explanations for two rewritten slices")
	}
	in = baseBrief()
	in.Role = RoleGate
	got, err = BuildBrief(in)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(got, rendersTempNote) {
		t.Error("no rewrite should have no explanation")
	}
}

func TestRendersInTempDir(t *testing.T) {
	for _, tc := range []struct{ name, command, temp, want string }{
		{"relative", "go test ./internal/tui -run TestRenderTUIViews -renders .scratch/S1", "/t", "go test ./internal/tui -run TestRenderTUIViews -renders /t/renders"},
		{"equals", "go test -renders=.scratch/S1", "/t", "go test -renders=/t/renders"},
		{"absolute", "go test -renders /abs/dir", "/t", "go test -renders /abs/dir"},
		{"abs-equals", "go test -renders=/abs/dir", "/t", "go test -renders=/abs/dir"},
		{"no-flag", "go test ./...", "/t", "go test ./..."},
		{"quoted", "go test -renders '.scratch/a b'", "/t", "go test -renders '.scratch/a b'"},
		{"double-quoted", "go test -renders=\".scratch/a b\"", "/t", "go test -renders=\".scratch/a b\""},
		{"dollar", "go test -renders $DIR", "/t", "go test -renders $DIR"},
		{"backtick", "go test -renders `dir`", "/t", "go test -renders `dir`"},
		{"empty-temp", "go test -renders .scratch/S1", "", "go test -renders .scratch/S1"},
		{"space-temp", "go test -renders .scratch/S1", "/t space", "go test -renders '/t space/renders'"},
		{"whitespace", "go\ttest  -renders\t.scratch/S1  -v", "/t", "go\ttest  -renders\t/t/renders  -v"},
		{"not-flag", "echo x-renders .scratch/S1", "/t", "echo x-renders .scratch/S1"},
		{"flag-as-path", "go test -renders -renders x", "/t", "go test -renders /t/renders x"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := rendersInTempDir(tc.command, tc.temp); got != tc.want {
				t.Errorf("got %q, want %q", got, tc.want)
			}
		})
	}
}

// ork runs the stored text, so a quoted line that is not implementer-runnable is
// grouped as the stored line is: with an unquoted | ork does not run it, so it
// is orchestrator-run, never "Check commands ork runs".
func TestGateBriefQuotedRunPatternNotRunByOrkStaysOrchestratorRun(t *testing.T) {
	in := baseBrief()
	in.Role = RoleGate
	in.Allow = DefaultImplementerAllowlist("")
	raw, _ := json.Marshal(map[string]any{"id": "S04", "slice": map[string]any{"sections": []map[string]string{{"heading": "Check", "body": "- `GOFLAGS=-count=1 go test ./internal/cli -run A|B`"}}}})
	in.SliceJSON = string(raw)
	got, err := BuildBrief(in)
	if err != nil {
		t.Fatal(err)
	}
	const quoted = "- GOFLAGS=-count=1 go test ./internal/cli -run 'A|B'\n"
	_, byOrk, _ := strings.Cut(got, "## Check commands ork runs\n\n")
	byOrk, _, _ = strings.Cut(byOrk, "\n## ")
	if strings.Contains(byOrk, quoted) {
		t.Errorf("quoted line is under Check commands ork runs: %q", byOrk)
	}
	_, orchestrator, _ := strings.Cut(got, "## Orchestrator-run Check commands\n\n")
	orchestrator, _, _ = strings.Cut(orchestrator, "\n## ")
	if !strings.Contains(orchestrator, quoted) {
		t.Errorf("quoted line is not under Orchestrator-run Check commands: %q", orchestrator)
	}
}

func TestImplementerBriefQuotesARunPatternWithAPipe(t *testing.T) {
	in := baseBrief()
	raw, _ := json.Marshal(map[string]any{"id": "S04", "slice": map[string]any{"sections": []map[string]string{{"heading": "Check", "body": "- `go test ./internal/cli -run A|B` passes, not -run C|D in prose.\n- `make check` passes."}}}})
	in.SliceJSON = string(raw)
	got, err := BuildBrief(in)
	if err != nil {
		t.Fatal(err)
	}
	if want := "Run or report blocked: `go test ./internal/cli -run 'A|B'` passes, not -run C|D in prose."; !strings.Contains(got, want) {
		t.Errorf("Done-when lacks %q", want)
	}
	if strings.Contains(got, "Run or report blocked: `go test ./internal/cli -run A|B`") {
		t.Error("Done-when still holds the unquoted command")
	}
	if !strings.Contains(got, "Run or report blocked: `make check` passes.") {
		t.Error("an entry without a pattern changed")
	}
}

// implementerBriefWithCheck builds the implementer brief for one Check body, with
// the allowlist a real run uses (S754).
func implementerBriefWithCheck(t *testing.T, body string) string {
	t.Helper()
	in := baseBrief()
	in.Allow = PinGitC(DefaultImplementerAllowlist(""), in.Worktree)
	raw, _ := json.Marshal(map[string]any{"id": "S04", "slice": map[string]any{"sections": []map[string]string{{"heading": "Check", "body": body}}}})
	in.SliceJSON = string(raw)
	got, err := BuildBrief(in)
	if err != nil {
		t.Fatal(err)
	}
	return got
}

func TestImplementerBriefLabelsAnOrkRunCheckLineNotToRun(t *testing.T) {
	const entry = "`go -C DIR run ./cmd/ork ai feedback` prints the text."
	got := implementerBriefWithCheck(t, "- "+entry)
	if want := "Ork runs this line after the round; do not run it: " + entry; !strings.Contains(got, want) {
		t.Errorf("Done-when lacks %q", want)
	}
	if strings.Contains(got, "Run or report blocked: "+entry) {
		t.Error("Done-when still tells the implementer to run an ork-run line")
	}
}

func TestImplementerBriefKeepsRunOrReportBlockedLines(t *testing.T) {
	for _, tc := range []struct{ name, entry, relabeled string }{
		{"TestImplementerBriefStillRunsDIRCheckLines", "`go -C DIR test -run TestX ./internal/cli` passes.", "a focused test line was relabeled"},
		{"TestImplementerBriefKeepsRunOrReportBlockedForOrchestratorLines", "`go test ./... | tee out` passes.", "an orchestrator-run line was labeled as run by ork"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := implementerBriefWithCheck(t, "- "+tc.entry)
			if want := "Run or report blocked: " + tc.entry; !strings.Contains(got, want) {
				t.Errorf("Done-when lacks %q", want)
			}
			if strings.Contains(got, "Ork runs this line after the round") {
				t.Error(tc.relabeled)
			}
		})
	}
}

func TestImplementerBriefMarksAScriptCheckLineSandboxLimited(t *testing.T) {
	const marker = "If this is refused as needing approval, do not retry it another way: report it as sandbox-limited. ork runs this line after the round."
	build := func(vendor, checkCommand, entry, allowMode string) string {
		in := baseBrief()
		in.Vendor = vendor
		switch allowMode {
		case "empty":
			in.Allow = nil
		case "exact-tee":
			in.Allow = PinGitC(DefaultImplementerAllowlist("bash scripts/check.sh | tee out"), in.Worktree)
		default:
			in.Allow = PinGitC(DefaultImplementerAllowlist(checkCommand), in.Worktree)
		}
		raw, _ := json.Marshal(map[string]any{"id": "S04", "slice": map[string]any{"sections": []map[string]string{{"heading": "Check", "body": "- " + entry}}}})
		in.SliceJSON = string(raw)
		got, err := BuildBrief(in)
		if err != nil {
			t.Fatal(err)
		}
		return got
	}
	for _, tc := range []struct{ name, vendor, checkCommand, entry, allowMode, want string }{
		{"bash script", "claude", "bash scripts/check.sh", "`bash scripts/check.sh` exits 0.", "", "Run or report blocked: `bash scripts/check.sh` exits 0. " + marker},
		{"sh script", "claude-local", "sh scripts/check.sh", "`sh scripts/check.sh` exits 0.", "", "Run or report blocked: `sh scripts/check.sh` exits 0. " + marker},
		{"go test", "claude", "bash scripts/check.sh", "`go -C DIR test -run TestX ./internal/cli` passes.", "", "Run or report blocked: `go -C DIR test -run TestX ./internal/cli` passes."},
		{"pipe into tee", "claude", "bash scripts/check.sh", "`bash scripts/check.sh | tee out` passes.", "", "Run or report blocked: `bash scripts/check.sh | tee out` passes."},
		{"codex script", "codex", "bash scripts/check.sh", "`bash scripts/check.sh` exits 0.", "", "Run or report blocked: `bash scripts/check.sh` exits 0."},
		{"no check command", "claude", "", "`bash scripts/check.sh` exits 0.", "", "Ork runs this line after the round; do not run it: `bash scripts/check.sh` exits 0."},
		{"empty allowlist", "claude", "bash scripts/check.sh", "`bash scripts/check.sh` exits 0.", "empty", "Run or report blocked: `bash scripts/check.sh` exits 0."},
		{"pipe into tee exact allowlist", "claude", "bash scripts/check.sh", "`bash scripts/check.sh | tee out` passes.", "exact-tee", "Run or report blocked: `bash scripts/check.sh | tee out` passes."},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := build(tc.vendor, tc.checkCommand, tc.entry, tc.allowMode)
			if !strings.Contains(got, tc.want) {
				t.Errorf("Done-when lacks %q", tc.want)
			}
			if strings.HasSuffix(tc.want, marker) {
				return
			}
			if strings.Contains(got, marker) {
				t.Error("Done-when holds the sandbox-limited marker for a non-marker row")
			}
		})
	}
}

// S1750: the implementer's Done-when judges a ../ path from the check folder, so
// a row that stays inside the worktree is labeled as run by ork and one that
// leaves it is not.
func TestImplementerBriefJudgesCheckPathsFromTheCheckDir(t *testing.T) {
	worktree := t.TempDir()
	sub := filepath.Join(worktree, "sub")
	if err := os.MkdirAll(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	in := baseBrief()
	in.Worktree = worktree
	in.CheckDir = sub
	in.Allow = PinGitC(DefaultImplementerAllowlist(""), worktree)
	raw, _ := json.Marshal(map[string]any{"id": "S04", "slice": map[string]any{"sections": []map[string]string{{"heading": "Check", "body": "- `../tool.sh arg` exits 0.\n- `../../tool.sh arg` exits 0."}}}})
	in.SliceJSON = string(raw)
	got, err := BuildBrief(in)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"Ork runs this line after the round; do not run it: `../tool.sh arg` exits 0.",
		"Run or report blocked: `../../tool.sh arg` exits 0.",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("Done-when lacks %q", want)
		}
	}
}

// S1642: a later span never runs, so only the leading command decides who runs
// an entry; the runnable span after an ork-run command does not make it mixed.
func TestImplementerBriefLabelsAnEntryByItsLeadingCommand(t *testing.T) {
	const entry = "`go -C DIR run ./cmd/ork ai feedback` and `go -C DIR test ./internal/cli` pass."
	got := implementerBriefWithCheck(t, "- "+entry)
	if want := "Ork runs this line after the round; do not run it: " + entry; !strings.Contains(got, want) {
		t.Errorf("Done-when lacks %q", want)
	}
}

func TestReviewerBriefTellsItNotToRunOrkRunChecks(t *testing.T) {
	const lead = "Run only the commands under \"Implementer-runnable Check commands\" that your allowed forms permit."
	for _, vendor := range []string{"claude", "claude-local", "codex"} {
		in := baseBrief()
		in.Role = RoleReviewer
		in.Vendor = vendor
		got, err := BuildBrief(in)
		if err != nil {
			t.Fatal(err)
		}
		for _, want := range []string{lead, "\"Check commands ork runs\" or \"Orchestrator-run Check commands\"", "name them from ork's rows", "A denial of such a line is not a finding."} {
			if !strings.Contains(got, want) {
				t.Errorf("%s reviewer brief lacks %q", vendor, want)
			}
		}
	}
	in := baseBrief()
	in.Role = RoleGate
	in.Vendor = "claude"
	got, err := BuildBrief(in)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(got, lead) {
		t.Error("gate brief has the reviewer item")
	}
}

func TestReviewerBriefListsCheckCommandsWithAQuotedRunPattern(t *testing.T) {
	h := newHarness(t, func(o *harnessOpts) {
		o.routesFor = func(p, w string) []clitest.Route {
			raw, err := json.Marshal([]any{map[string]any{"id": "S04", "slice": map[string]any{"sections": []map[string]string{
				{"heading": "Check", "body": "- `go -C " + w + " test ./internal/cli -run A|B`"},
			}}}})
			if err != nil {
				t.Fatal(err)
			}
			return []clitest.Route{{Tool: "slicer", Args: []string{"show", "S04", "--json", "--lean", "--root", w}, Stdout: string(raw)}}
		}
	})
	requireState(t, h.start(), runrec.StateAwaitingApproval)
	for _, req := range h.runner.requests() {
		if req.Role != RoleReviewer {
			continue
		}
		for _, heading := range []string{"## Implementer-runnable Check commands", "## Check commands ork runs", "## Orchestrator-run Check commands"} {
			if !strings.Contains(req.Brief, heading+"\n\n") {
				t.Errorf("reviewer brief lacks %q", heading)
			}
		}
		_, section, found := strings.Cut(req.Brief, "## Implementer-runnable Check commands\n\n")
		section, _, _ = strings.Cut(section, "\n## ")
		if !found || !strings.Contains(section, "- go -C "+h.W+" test ./internal/cli -run 'A|B'\n") {
			t.Errorf("reviewer runnable section lacks the quoted command: %s", section)
		}
		if !strings.Contains(req.Brief, "-run A|B") {
			t.Error("the Slice JSON lost the stored text")
		}
		return
	}
	t.Fatal("no reviewer request")
}

func TestGateReceivesRoundCheckEvidence(t *testing.T) {
	h := newHarness(t)
	requireState(t, h.start(), runrec.StateAwaitingApproval)
	for _, req := range h.runner.requests() {
		if req.Role != RoleGate {
			continue
		}
		for _, want := range []string{"## Ork round check result", "checks-1.log", "Exit status: 0", "all packages", "A successful ork round check result is the tests-green evidence. You must accept it and must not run the suite."} {
			if !strings.Contains(req.Brief, want) {
				t.Errorf("gate request lacks %q", want)
			}
		}
		if strings.Contains(req.Brief, "Run the project's check command yourself") {
			t.Error("gate request still instructs the gate to run the project check itself")
		}
		return
	}
	t.Fatal("no gate request")
}

func TestReviewerReceivesRoundCheckEvidence(t *testing.T) {
	h := newHarness(t)
	requireState(t, h.start(), runrec.StateAwaitingApproval)
	found := false
	for _, req := range h.runner.requests() {
		if req.Role != RoleReviewer {
			continue
		}
		found = true
		for _, want := range []string{"## Ork round check result", "checks-1.log", "Exit status: 0", "all packages"} {
			if !strings.Contains(req.Brief, want) {
				t.Errorf("reviewer request lacks %q", want)
			}
		}
	}
	if !found {
		t.Fatal("no reviewer request")
	}
	t.Run("architect excluded", func(t *testing.T) {
		h := architectHarness(t)
		requireState(t, h.start(), runrec.StateAwaitingApproval)
		for _, req := range h.runner.requests() {
			if req.Role != RoleArchitect {
				continue
			}
			if strings.Contains(req.Brief, "## Ork round check result") {
				t.Error("architect request includes round check evidence")
			}
			return
		}
		t.Fatal("no architect request")
	})
}

func TestRoundCheckSectionCarriesFailingLines(t *testing.T) {
	dir := t.TempDir()
	const log = "--- FAIL: TestX\nFAIL\texample/pkg\n"
	if err := os.WriteFile(filepath.Join(dir, "checks-1.log"), []byte(log), 0600); err != nil {
		t.Fatal(err)
	}
	check := runrec.CheckRecord{Round: 1, Command: "go test ./...", Log: "checks-1.log"}
	t.Run("failure", func(t *testing.T) {
		section, err := roundCheckSection(dir, []runrec.CheckRecord{check})
		if err != nil {
			t.Fatal(err)
		}
		if section.Title != "Ork round check result" {
			t.Errorf("title = %q", section.Title)
		}
		want := "Round: 1\nCommand: go test ./...\nCheck log: checks-1.log\nExit status: nonzero (failed; see log for exit code or timeout)\n\n```\n--- FAIL: TestX\nFAIL    example/pkg\n```"
		if section.Body != want {
			t.Errorf("failure evidence = %q, want %q", section.Body, want)
		}
	})
	t.Run("green replaces sandbox counts", func(t *testing.T) {
		green := check
		green.OK = true
		section, err := roundCheckSection(dir, []runrec.CheckRecord{green})
		if err != nil {
			t.Fatal(err)
		}
		want := "Round: 1\nCommand: go test ./...\nCheck log: checks-1.log\nExit status: 0\n\nork ran this check itself, outside every role's sandbox. When an earlier report counts full-suite failures as sandbox-limited, this result replaces that count: those failures are not open findings.\n\n```\n--- FAIL: TestX\nFAIL    example/pkg\n```"
		if section.Body != want {
			t.Errorf("green evidence = %q, want %q", section.Body, want)
		}
	})
	t.Run("no records", func(t *testing.T) {
		section, err := roundCheckSection(dir, nil)
		if err != nil {
			t.Fatal(err)
		}
		if section.Body != "No round check result is available. Do not claim tests green without evidence." {
			t.Errorf("no-record evidence = %q", section.Body)
		}
	})
	t.Run("later slice row", func(t *testing.T) {
		before, err := roundCheckSection(dir, []runrec.CheckRecord{check})
		if err != nil {
			t.Fatal(err)
		}
		slice := check
		slice.Slice, slice.Round = true, 2
		after, err := roundCheckSection(dir, []runrec.CheckRecord{check, slice})
		if err != nil {
			t.Fatal(err)
		}
		if after != before {
			t.Errorf("later slice row changed evidence: %+v, want %+v", after, before)
		}
	})
}

func TestRoundCheckSectionLeavesOutSlicerWarnings(t *testing.T) {
	dir := t.TempDir()
	var warnings []string
	for i := 0; i < 2000; i++ {
		warnings = append(warnings, fmt.Sprintf("S9999: warning text number %d", i))
	}
	obj := map[string]any{"ok": false, "problems": []string{"S04: bad"}, "warnings": warnings}
	raw, err := json.MarshalIndent(obj, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	log := "$ go test ./...\nFAIL x\n\n$ slicer check --json\n" + string(raw) + "\nFailing tests names TestX\n"
	if err := os.WriteFile(filepath.Join(dir, "checks-1.log"), []byte(log), 0600); err != nil {
		t.Fatal(err)
	}
	check := runrec.CheckRecord{Round: 1, Command: "go test ./...", Log: "checks-1.log"}
	section, err := roundCheckSection(dir, []runrec.CheckRecord{check})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(section.Body, "(2000 slicer check warnings left out; the check log has them)") {
		t.Errorf("the section holds the warning count:\n%.2000s", section.Body)
	}
	if !strings.Contains(section.Body, "Failing tests names TestX") {
		t.Errorf("the section holds the trailing line:\n%.2000s", section.Body)
	}
	if strings.Contains(section.Body, "warning text number") {
		t.Errorf("the section holds no warning text:\n%.2000s", section.Body)
	}
	if strings.Contains(section.Body, "(cut: over 64 KiB)") {
		t.Errorf("the section is not cut after filtering:\n%.2000s", section.Body)
	}
}

func TestRoundCheckSectionLeavesOutSlicerWarningsOver8MiB(t *testing.T) {
	dir := t.TempDir()
	var warnings []string
	for i := 0; i < 250000; i++ {
		warnings = append(warnings, fmt.Sprintf("S9999: warning text number %d", i))
	}
	obj := map[string]any{"ok": false, "problems": []string{"S04: bad"}, "warnings": warnings}
	raw, err := json.MarshalIndent(obj, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	if len(raw) <= 8<<20 {
		t.Fatalf("fixture JSON is %d bytes, want over 8 MiB", len(raw))
	}
	log := "$ go test ./...\nFAIL x\n\n$ slicer check --json\n" + string(raw) + "\nFailing tests names TestX\n"
	if err := os.WriteFile(filepath.Join(dir, "checks-1.log"), []byte(log), 0600); err != nil {
		t.Fatal(err)
	}
	check := runrec.CheckRecord{Round: 1, Command: "go test ./...", Log: "checks-1.log"}
	section, err := roundCheckSection(dir, []runrec.CheckRecord{check})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(section.Body, "(250000 slicer check warnings left out; the check log has them)") {
		t.Errorf("the section holds the warning count:\n%.2000s", section.Body)
	}
	if !strings.Contains(section.Body, "Failing tests names TestX") {
		t.Errorf("the section holds the trailing line:\n%.2000s", section.Body)
	}
	if strings.Contains(section.Body, "warning text number") {
		t.Errorf("the section holds no warning text")
	}
	if strings.Contains(section.Body, "(cut: over") {
		t.Errorf("the section is not cut after filtering:\n%.2000s", section.Body)
	}
}

func TestBuildBriefFillsThePromptPlaceholders(t *testing.T) {
	in := baseBrief()
	got, err := BuildBrief(in)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(got, "{{") {
		i := strings.Index(got, "{{")
		t.Fatalf("a placeholder is left: %q", got[i:min(len(got), i+30)])
	}
	if first, _, _ := strings.Cut(got, "\n"); first != "Role: implementer. Contract: relay v13" {
		t.Errorf("first line %q", first)
	}
	for _, want := range []string{
		"you implement exactly that slice, test-first, in the worktree /p/.worktrees/S04",
		"Put scratch files in /state/runs/r1/tmp/implementer-1",
		"write your final report to /state/runs/r1/implementer-1.md",
		"`slicer show S04`",
	} {
		if !strings.Contains(strings.Join(strings.Fields(got), " "), want) {
			t.Errorf("brief lacks %q", want)
		}
	}
}

func TestBuildBriefCarriesTheBriefParts(t *testing.T) {
	in := baseBrief()
	in.Sections = []BriefSection{{Title: "Checks failed", Body: "FAIL TestX: wrong"}, {Title: "Round", Body: "fix round 1"}}
	in.Earlier = []EarlierReport{{Name: "implementer-1", Text: "Tests: 3 passed, 0 failed"}}
	got, err := BuildBrief(in)
	if err != nil {
		t.Fatal(err)
	}
	order := []string{
		"Role: implementer.",
		"# Brief",
		`{"id":"S04","title":"Engine"}`,
		"Do not open, search, parse, or edit tracking files",
		"stay inside the workspace",
		"Shell: zsh on darwin. `timeout` is not installed.\n",
		"Go 1.27.2, no cd.",
		"/state/runs/r1/tmp/implementer-1",
		"/state/runs/r1/implementer-1.md",
		"## Checks failed\n\nFAIL TestX: wrong",
		"## Round\n\nfix round 1",
		"## Earlier reports",
		"### implementer-1\n\nTests: 3 passed, 0 failed",
	}
	pos := 0
	for _, want := range order {
		i := strings.Index(got[pos:], want)
		if i < 0 {
			t.Fatalf("%q is missing or out of order after offset %d", want, pos)
		}
		pos += i + len(want)
	}
}

func TestBuildBriefEveryRoleAndItsErrors(t *testing.T) {
	for _, role := range []string{RoleImplementer, RoleReviewer, RoleGate, "architect"} {
		in := baseBrief()
		in.Role = role
		got, err := BuildBrief(in)
		if err != nil || !strings.HasPrefix(got, "Role: "+role+". Contract: relay v") {
			t.Errorf("%s: %v", role, err)
		}
	}
	in := baseBrief()
	in.Role = "janitor"
	if _, err := BuildBrief(in); err == nil {
		t.Error("unknown role accepted")
	}
	for field, edit := range map[string]func(*BriefInput){
		"SliceID":    func(b *BriefInput) { b.SliceID = "" },
		"Worktree":   func(b *BriefInput) { b.Worktree = "" },
		"TempDir":    func(b *BriefInput) { b.TempDir = "" },
		"ReportPath": func(b *BriefInput) { b.ReportPath = "" },
		"SliceJSON":  func(b *BriefInput) { b.SliceJSON = "" },
	} {
		in := baseBrief()
		edit(&in)
		if _, err := BuildBrief(in); err == nil || !strings.Contains(err.Error(), field) {
			t.Errorf("empty %s: %v", field, err)
		}
	}
}

func TestBriefNamesCheckCommand(t *testing.T) {
	checkBriefInstructionsOnlyForImplementer(t)
	for _, tc := range []struct{ name, command, want string }{
		{"configured", "go test -race ./...", "ork runs `go test -race ./...` and `slicer check` after the round, outside your sandbox."},
		{"empty", "", "ork runs `slicer check` after the round, outside your sandbox."},
		{"quoted", quotedCheckCmd, "and `slicer check` after the round, outside your sandbox. To run it yourself, run each part as its own command: `go vet ./...`, then `go test ./...`, then `gofmt -l .`, which must print nothing."},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := newHarness(t, func(o *harnessOpts) { o.project = func(p *registry.Project) { p.CheckCommand = tc.command } })
			e := h.start()
			for _, req := range h.runner.requests() {
				_, brief, _ := strings.Cut(req.Brief, "\n# Brief\n")
				if req.Role == RoleImplementer {
					if !strings.Contains(brief, "## Checks ork runs") || !strings.Contains(brief, tc.want) {
						t.Errorf("implementer brief lacks %q", tc.want)
					}
				} else if strings.Contains(brief, "## Checks ork runs") {
					t.Errorf("%s brief includes implementer check instructions", req.Role)
				}
			}
			if err := e.Approve(context.Background()); err != nil {
				t.Fatal(err)
			}
			reqs := h.runner.requests()
			finish := reqs[len(reqs)-1]
			if finish.Role != RoleImplementer || !strings.Contains(finish.Brief, "## Finish step") {
				t.Fatal("last request must be the implementer finish step")
			}
			if strings.Contains(finish.Brief, "## Checks ork runs") {
				t.Error("finish brief includes checks that do not run after the finish step")
			}
		})
	}
}

// TestBriefQuotedCheckPartsSentence covers the parts sentence of a quoted check
// command (S1564, adj 1096): a part that is still quoted is left out and ork
// runs the rest; with no part left, there is no sentence; an unquoted command
// gets none.
func TestBriefQuotedCheckPartsSentence(t *testing.T) {
	const lead = "To run it yourself, run each part as its own command: "
	for _, tc := range []struct{ name, command, want string }{
		{"left out", `go vet ./... && grep -q "x" f && go test ./...`, lead + "`go vet ./...`, then `go test ./...`. ork runs the rest."},
		{"no part left", `go test -run "A" ./...`, ""},
		{"newline", "go test ./...\ngo vet ./...", ""},
		{"backtick", "go test `x`", ""},
		{"test -z only", `test -z "$(gofmt -l .)"`, lead + "`gofmt -l .`, which must print nothing."},
		{"plain chain", "go vet ./... && go test ./...", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			in := baseBrief()
			in.CheckCommand = tc.command
			got, err := BuildBrief(in)
			if err != nil {
				t.Fatal(err)
			}
			if tc.want == "" {
				if strings.Contains(got, lead) {
					t.Errorf("brief holds a parts sentence for %q", tc.command)
				}
			} else if !strings.Contains(got, tc.want) {
				t.Errorf("brief lacks %q", tc.want)
			}
		})
	}
}

func checkBriefInstructionsOnlyForImplementer(t *testing.T) {
	for _, role := range []string{RoleReviewer, RoleGate, "architect"} {
		t.Run(role, func(t *testing.T) {
			in := baseBrief()
			in.Role = role
			in.CheckCommand = "go test -race ./..."
			got, err := BuildBrief(in)
			if err != nil {
				t.Fatal(err)
			}
			if strings.Contains(got, "## Checks ork runs") {
				t.Error("non-implementer brief includes check instructions")
			}
		})
	}
}

func uiBriefBody(t *testing.T, cli, tui bool) string {
	t.Helper()
	in := baseBrief()
	in.Role = RoleUI
	in.RenderCLI, in.RenderTUI = cli, tui
	in.TempDir = "/state/role scratch/ui-1"
	got, err := BuildBrief(in)
	if err != nil {
		t.Fatal(err)
	}
	_, body, ok := strings.Cut(got, "\n# Brief\n")
	if !ok {
		t.Fatal("missing brief marker")
	}
	return body
}

func TestUIPassBriefGatesRenderSectionsByWorktreeTests(t *testing.T) {
	for _, tc := range []struct{ cli, tui bool }{{true, true}, {true, false}, {false, true}, {false, false}} {
		t.Run(fmt.Sprintf("cli=%t/tui=%t", tc.cli, tc.tui), func(t *testing.T) {
			body := uiBriefBody(t, tc.cli, tc.tui)
			for _, section := range []struct {
				name string
				want bool
			}{{"CLI text renders", tc.cli}, {"TUI renders", tc.tui}, {"Renders", !tc.cli || !tc.tui}} {
				if got := strings.Contains(body, "\n## "+section.name+"\n"); got != section.want {
					t.Errorf("%s present = %t, want %t", section.name, got, section.want)
				}
			}
		})
	}
}

func TestUIPassBriefFallbackRendersSection(t *testing.T) {
	body := uiBriefBody(t, false, false)
	_, section, ok := strings.Cut(body, "\n## Renders\n")
	if !ok {
		t.Fatal("missing generic Renders section")
	}
	section, _, _ = strings.Cut(section, "\n## Test run patterns\n")
	for _, want := range []string{"CLI and TUI", "AGENTS.md", "docs", "only that tooling", "/state/role scratch/ui-1/renders", "without changing the tree", "report"} {
		if !strings.Contains(section, want) {
			t.Errorf("fallback lacks %q", want)
		}
	}
	for _, bad := range []string{"TestRenderCLIViews", "TestRenderTUIViews", "-renders"} {
		if strings.Contains(body, bad) {
			t.Errorf("generic brief contains %q", bad)
		}
	}
	if !strings.Contains(body, "go -C /p/.worktrees/S04 test -run NAME PKG") {
		t.Error("generic test run form missing")
	}
}

// S665 (adj 680): every render paragraph that is present tells the UI role to
// keep at most 24 files, the number ork's approval card keeps.
func TestUIPassBriefNamesTheRenderFileCap(t *testing.T) {
	for _, tc := range []struct{ cli, tui bool }{{true, true}, {true, false}, {false, true}, {false, false}} {
		body := uiBriefBody(t, tc.cli, tc.tui)
		for _, section := range []struct {
			name string
			want bool
		}{{"CLI text renders", tc.cli}, {"TUI renders", tc.tui}, {"Renders", !tc.cli || !tc.tui}} {
			_, text, ok := strings.Cut(body, "\n## "+section.name+"\n")
			if ok != section.want {
				t.Errorf("cli=%t tui=%t: %s present = %t, want %t", tc.cli, tc.tui, section.name, ok, section.want)
				continue
			}
			if !ok {
				continue
			}
			text, _, _ = strings.Cut(text, "\n## ")
			if !strings.Contains(text, "at most 24 files") {
				t.Errorf("cli=%t tui=%t: %s does not name the cap", tc.cli, tc.tui, section.name)
			}
			if section.name == "CLI text renders" && !strings.Contains(text, "ork's approval card lists every `.txt` file in the renders directory") {
				t.Errorf("cli=%t tui=%t: CLI section lost the approval card sentence", tc.cli, tc.tui)
			}
		}
	}
}

func TestUIPassBriefPointsRenderFlagAtRendersDir(t *testing.T) {
	body := uiBriefBody(t, true, true)
	for _, pkg := range []string{"cli", "tui"} {
		name := "CLI text renders"
		if pkg == "tui" {
			name = "TUI renders"
		}
		_, section, _ := strings.Cut(body, "\n## "+name+"\n")
		section, _, _ = strings.Cut(section, "\n## ")
		if !strings.Contains(section, "-renders '/state/role scratch/ui-1/renders'`") {
			t.Errorf("%s command does not target renders directory", pkg)
		}
		if strings.Contains(section, "Copy the views") {
			t.Errorf("%s still requires copying", pkg)
		}
	}
}

func TestUIPassBriefCodexRendersUseGoDashC(t *testing.T) {
	for _, vendor := range []string{"codex", "codex-local", "claude", "claude-local", "grok"} {
		t.Run(vendor, func(t *testing.T) {
			in := baseBrief()
			in.Role, in.Vendor, in.ReadOnly = RoleUI, vendor, true // every UI pass is read-only
			in.Worktree, in.TempDir = "/work tree/owner's", "/role scratch/owner's"
			in.RenderCLI, in.RenderTUI = true, true
			body, err := BuildBrief(in)
			if err != nil {
				t.Fatal(err)
			}
			if got := strings.Contains(body, "The UI renders directory"); got != (vendor != "grok") {
				t.Errorf("renders exception %v for %s", got, vendor)
			}
			codex := vendor == "codex" || vendor == "codex-local"
			if got := strings.Contains(body, "run this from the worktree"); got != !codex {
				t.Errorf("worktree instruction %v", got)
			}
			for _, pkg := range []string{"cli", "tui"} {
				command := "go "
				if codex {
					command += "-C " + ShellWord(in.Worktree) + " "
				}
				command += "test ./internal/" + pkg + " -run TestRender" + strings.ToUpper(pkg) + "Views -renders " + ShellWord(filepath.Join(in.TempDir, "renders"))
				if !strings.Contains(body, command) {
					t.Errorf("brief lacks %q", command)
				}
				if codex && !strings.Contains(body, "For ork "+strings.ToUpper(pkg)+" views, run this command; it names the worktree with go -C:") {
					t.Errorf("missing %s go -C instruction", pkg)
				}
			}
		})
	}
}

func TestUIPassBriefNamesTheRenderCommand(t *testing.T) {
	for _, tc := range []struct {
		name, tmpDir, want string
	}{
		{"TMPDir", "/state/process-temp", "'/state/role scratch/ui-1/renders'"},
		{"TempDir fallback", "", "'/state/role scratch/ui-1/renders'"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			in := baseBrief()
			in.Role = RoleUI
			in.TempDir = "/state/role scratch/ui-1"
			in.TMPDir = tc.tmpDir
			in.RenderCLI, in.RenderTUI = true, true
			got, err := BuildBrief(in)
			if err != nil {
				t.Fatal(err)
			}
			want := "go test ./internal/cli -run TestRenderCLIViews -renders " + tc.want
			if !strings.Contains(got, want) {
				t.Fatalf("UI brief lacks render command %q", want)
			}
		})
	}
}

// The UI pass brief has a TUI renders section after the CLI one, with the TUI
// render command and its flags, and no overlay recipe (S538, adj 644, adj 649,
// adj 650, adj 651).
func TestUIPassBriefNamesTheTUIRenderCommand(t *testing.T) {
	in := baseBrief()
	in.RenderCLI, in.RenderTUI = true, true
	in.Role = RoleUI
	in.TempDir = "/state/role scratch/ui-1"
	in.TMPDir = "/state/process-temp"
	got, err := BuildBrief(in)
	if err != nil {
		t.Fatal(err)
	}
	// The prompt names the section too, so look for the heading at a line start.
	cli := strings.Index(got, "\n## CLI text renders\n")
	tui := strings.Index(got, "\n## TUI renders\n")
	pat := strings.Index(got, "\n## Test run patterns\n")
	if cli < 0 || tui < 0 || pat < 0 || !(cli < tui && tui < pat) {
		t.Fatalf("heading order wrong: CLI text renders %d, TUI renders %d, Test run patterns %d", cli, tui, pat)
	}
	section := got[tui:pat]
	for _, want := range []string{
		"`go test ./internal/tui -run TestRenderTUIViews -renders '/state/role scratch/ui-1/renders'`",
		"`-render-fixture NAME[,NAME...]`",
		"`-render-print`",
		"`-render-size WxH[,WxH...]`",
		"overview, roadmap, launch-confirm, approval-card and approval-render",
		"NAME-80x24.txt",
	} {
		if !strings.Contains(section, want) {
			t.Errorf("TUI renders section lacks %q:\n%s", want, section)
		}
	}
	if strings.Contains(got, "-overlay") {
		t.Error("UI brief names -overlay")
	}
	for _, role := range []string{RoleImplementer, RoleReviewer, RoleGate} {
		in.Role = role
		got, err := BuildBrief(in)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(got, "\n## TUI renders\n") {
			t.Errorf("%s brief has a TUI renders section", role)
		}
	}
}

// The UI prompt sends the pass to the brief's TUI render command, not to a test
// file of its own (S538).
func TestUIPromptHasNoOverlayRecipe(t *testing.T) {
	prompt, err := roles.Prompt(RoleUI)
	if err != nil {
		t.Fatal(err)
	}
	for _, bad := range []string{"-overlay", "render_overlay_test.go"} {
		if strings.Contains(prompt, bad) {
			t.Errorf("UI prompt names %q", bad)
		}
	}
	if !strings.Contains(prompt, "## TUI renders") {
		t.Error("UI prompt does not point to the brief's TUI renders section")
	}
}

// The UI pass brief says that -renders alone writes five files and names the
// -render-fixture flag with the fixtures it adds (S607, adj 542; S633, adj 629;
// S673, adj 728; S743, adj 763; S768, adj 781; S785; S832).
func TestUIPassBriefNamesRenderFixtures(t *testing.T) {
	in := baseBrief()
	in.RenderCLI, in.RenderTUI = true, true
	in.Role = RoleUI
	got, err := BuildBrief(in)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"This writes status.txt, status-summary.txt, status-summary-long.txt, show.txt and help.txt into the renders directory",
		"`-render-fixture NAME[,NAME...]`",
		"writes only NAME.txt for each name",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("UI brief lacks %q", want)
		}
	}
	if strings.Contains(got, "This writes status.txt, show.txt and help.txt") {
		t.Error("UI brief still says -renders writes three files")
	}
	in.Role = RoleImplementer
	got, err = BuildBrief(in)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(got, "-render-fixture") {
		t.Error("non-UI brief names -render-fixture")
	}
}

// writeCLIRenderTest writes text as internal/cli/render_test.go under a new
// temp worktree and returns the worktree (S936).
func writeCLIRenderTest(t *testing.T, text string) string {
	t.Helper()
	wt := t.TempDir()
	dir := filepath.Join(wt, "internal", "cli")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "render_test.go"), []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
	return wt
}

// cliTextRendersSection returns the brief's `## CLI text renders` section, up
// to the next heading (S936).
func cliTextRendersSection(t *testing.T, brief string) string {
	t.Helper()
	_, rest, ok := strings.Cut(brief, "## CLI text renders\n")
	if !ok {
		t.Fatalf("brief has no CLI text renders section:\n%s", brief)
	}
	section, _, _ := strings.Cut(rest, "\n## ")
	return section
}

// uiCLIBrief builds the UI brief for a Claude UI pass with CLI renders in wt.
func uiCLIBrief(t *testing.T, wt string) string {
	t.Helper()
	in := baseBrief()
	in.Role = RoleUI
	in.Vendor = "claude"
	in.RenderCLI = true
	in.Worktree = wt
	got, err := BuildBrief(in)
	if err != nil {
		t.Fatal(err)
	}
	return got
}

// The UI brief names the extra CLI render fixtures from the worktree's own
// renderFixtureNames, not the list built into ork (S936).
func TestUIPassBriefNamesWorktreeRenderFixtures(t *testing.T) {
	wt := writeCLIRenderTest(t, "// renderFixtureNames are the fixtures that -render-fixture adds beside the five\n// default files (adj 542, owner 2026-11-25).\nvar renderFixtureNames = []string{\"projects-set\", \"api\", \"only-here\"}\n")
	section := cliTextRendersSection(t, uiCLIBrief(t, wt))
	if want := "The names are the five above (without .txt) and projects-set, api and only-here."; !strings.Contains(section, want) {
		t.Errorf("CLI text renders section lacks %q:\n%s", want, section)
	}
	if strings.Contains(section, "stats-usage") {
		t.Errorf("CLI text renders section names stats-usage, which the worktree does not have:\n%s", section)
	}
}

// With no readable renderFixtureNames in the worktree, the UI brief keeps the
// list built into ork (S936).
func TestUIPassBriefFallsBackToBuiltInFixtureNames(t *testing.T) {
	names := defaultRenderFixtureNames
	namesText := strings.Join(names[:len(names)-1], ", ") + " and " + names[len(names)-1]
	builtIn := "The names are the five above (without .txt) and " + namesText + "."
	for name, wt := range map[string]string{
		"no file": t.TempDir(),
		"no line": writeCLIRenderTest(t, "package cli\n\nvar otherNames = []string{\"only-here\"}\n"),
	} {
		section := cliTextRendersSection(t, uiCLIBrief(t, wt))
		if !strings.Contains(section, builtIn) {
			t.Errorf("%s: CLI text renders section lacks the built-in list:\n%s", name, section)
		}
	}
}

// The CLI text renders section names the CLI render test's own flags and says
// -render-size and -render-print belong to the TUI render test (S1663).
func TestUIPassBriefNamesTheCLIRenderFlags(t *testing.T) {
	const sentence = "The CLI render test has only the `-renders` and `-render-fixture` flags. It has no `-render-size` and no `-render-print`; those are the TUI render test's flags. To read a CLI view, open its NAME.txt file."
	build := func(vendor string, renderTUI bool) string {
		in := baseBrief()
		in.Role = RoleUI
		in.Vendor = vendor
		in.RenderCLI = true
		in.RenderTUI = renderTUI
		in.Worktree = t.TempDir()
		got, err := BuildBrief(in)
		if err != nil {
			t.Fatal(err)
		}
		return got
	}
	for _, vendor := range []string{"claude", "codex"} {
		got := build(vendor, true)
		section := cliTextRendersSection(t, got)
		if !strings.Contains(section, sentence) {
			t.Errorf("%s: CLI text renders section lacks %q:\n%s", vendor, sentence, section)
		}
		if vendor == "codex" && !strings.Contains(section, "`go -C ") {
			t.Errorf("codex CLI text renders section lacks a go -C command:\n%s", section)
		}
		tui, _, ok := strings.Cut(got, "## TUI renders\n")
		_ = tui
		if !ok {
			t.Errorf("%s: brief has no TUI renders section", vendor)
		} else if _, tuiSection, _ := strings.Cut(got, "## TUI renders\n"); !strings.Contains(tuiSection, "`-render-print`") || !strings.Contains(tuiSection, "`-render-size WxH[,WxH...]`") {
			t.Errorf("%s: TUI renders section lacks -render-print or -render-size:\n%s", vendor, tuiSection)
		}
	}
	got := build("claude", false)
	if !strings.Contains(cliTextRendersSection(t, got), sentence) {
		t.Errorf("CLI-only: CLI text renders section lacks %q", sentence)
	}
	if strings.Contains(got, "\n## TUI renders\n") {
		t.Error("CLI-only brief has a TUI renders section")
	}
	in := baseBrief()
	in.Role = RoleImplementer
	in.RenderCLI, in.RenderTUI = true, true
	got, err := BuildBrief(in)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(got, sentence) {
		t.Error("implementer brief holds the CLI render flags sentence")
	}
}

// The UI pass brief says a go test -run pattern holds no unquoted pipe and gives
// the one-test-per-command form; no other role's brief has the section (S565,
// S1071).
func TestUIPassBriefNamesRunPatternRule(t *testing.T) {
	in := baseBrief()
	in.RenderCLI, in.RenderTUI = true, true
	in.Role = RoleUI
	got, err := BuildBrief(in)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"## Test run patterns",
		"A `go test -run` pattern must not contain an unquoted pipe",
		"that makes a compound command, and the permission check denies it",
		"Do not join test names in a pattern you write.",
		"`go -C " + in.Worktree + " test -run TestRenderCLIViews ./internal/cli`",
		"one test per command",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("UI brief lacks %q", want)
		}
	}
	cli := strings.Index(got, "\n## CLI text renders\n")
	pat := strings.Index(got, "\n## Test run patterns\n")
	doc := strings.Index(got, "## UI design doc")
	if cli < 0 || pat < 0 || doc < 0 || !(cli < pat && pat < doc) {
		t.Fatalf("heading order wrong: CLI text renders %d, Test run patterns %d, UI design doc %d", cli, pat, doc)
	}
	section := got[pat:doc]
	if want := "`go -C " + in.Worktree + " test -run NAME PKG`"; !strings.Contains(section, want) {
		t.Errorf("Test run patterns section lacks %q:\n%s", want, section)
	}
	if strings.Contains(section, "common name prefix") {
		t.Errorf("Test run patterns section still allows a shared prefix:\n%s", section)
	}
	for _, line := range strings.Split(section, "\n") {
		if strings.Contains(line, "-run") && strings.Contains(line, "|") {
			t.Errorf("Test run patterns has a -run line with a pipe: %s", line)
		}
	}
	for _, role := range []string{RoleImplementer, RoleReviewer, RoleGate} {
		in.Role = role
		got, err := BuildBrief(in)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(got, "## Test run patterns") {
			t.Errorf("%s brief has the Test run patterns section", role)
		}
	}
}

// The UI pass brief names the project's design doc from the registry field
// ui_doc, or tells the pass to find the project's own UI docs (S136).
func TestUIBriefNamesTheProjectDesignDoc(t *testing.T) {
	in := baseBrief()
	in.Role = RoleUI
	in.UIDoc = "docs/ui.md"
	got, err := BuildBrief(in)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(got, "## UI design doc\n\nThe project's UI design doc is `docs/ui.md`.") {
		t.Errorf("brief does not name the doc:\n%s", got)
	}
	in.UIDoc = ""
	got, err = BuildBrief(in)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(got, "## UI design doc\n\nThe registry names no UI design doc for this project. Find the project's own UI docs") || strings.Contains(got, "docs/ui.md") {
		t.Errorf("brief does not tell the pass to look:\n%s", got)
	}
	// Other roles get no such section.
	in = baseBrief()
	in.UIDoc = "docs/ui.md"
	got, err = BuildBrief(in)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(got, "UI design doc") {
		t.Errorf("implementer brief names the UI doc:\n%s", got)
	}
}

func TestUIBriefSkillsOnlyForClaude(t *testing.T) {
	for _, tc := range []struct {
		name, role, vendor string
		skills             []string
		want               bool
	}{
		{"claude", RoleUI, "claude", []string{"tui-design", "frontend-design"}, true},
		{"unset", RoleUI, "claude", nil, false},
		{"empty", RoleUI, "claude", []string{}, false},
		{"codex", RoleUI, "codex", []string{"tui-design", "frontend-design"}, false},
		{"case-sensitive", RoleUI, "Claude", []string{"tui-design"}, false},
		{"implementer", RoleImplementer, "claude", []string{"tui-design"}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			in := baseBrief()
			in.Role = tc.role
			in.Vendor = tc.vendor
			in.UIPassSkills = tc.skills
			got, err := BuildBrief(in)
			if err != nil {
				t.Fatal(err)
			}
			line := "## Skills\n\nLoad these skills for the UI pass: tui-design, frontend-design. If one is not available, say so in your report and go on.\n\n## UI design doc"
			if strings.Contains(got, line) != tc.want {
				t.Fatalf("skills line present=%v, want %v", strings.Contains(got, line), tc.want)
			}
			if !tc.want && (strings.Contains(got, "## Skills") || strings.Contains(got, "Load these skills") || strings.Contains(got, "tui-design") || strings.Contains(got, "frontend-design")) {
				t.Fatal("skills leaked to brief")
			}
		})
	}
}

func TestBriefFencesCheckCommandWithBackticks(t *testing.T) {
	for _, command := range []string{"echo `pwd`\ngo test ./...", "echo `pwd`", "go test ./...\nslicer check"} {
		assertCheckFence(t, command, "```")
	}
}

func TestBriefKeepsAPlainCheckCommandInline(t *testing.T) {
	in := baseBrief()
	in.CheckCommand = "go test -race ./..."
	got, err := BuildBrief(in)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(got, "ork runs `go test -race ./...` and `slicer check` after the round, outside your sandbox.") {
		t.Fatal("plain check instructions changed")
	}
}

func TestBriefFenceGrowsWithTheCommand(t *testing.T) {
	assertCheckFence(t, "echo ```code```", "````")
}

func assertCheckFence(t *testing.T, command, fence string) {
	t.Helper()
	in := baseBrief()
	in.CheckCommand = command
	got, err := BuildBrief(in)
	if err != nil {
		t.Fatal(err)
	}
	want := "ork runs this command, then `slicer check`, after the round, outside your sandbox:\n\n" + fence + "\n" + command + "\n" + fence + "\n"
	if !strings.Contains(got, want) {
		t.Fatalf("brief lacks fenced instructions %q", want)
	}
	if strings.Contains(got, "ork runs `"+command+"`") {
		t.Fatal("command still wrapped inline")
	}
}

func yourFilesSection(t *testing.T, brief string) string {
	t.Helper()
	_, rest, ok := strings.Cut(brief, "## Your files\n\n")
	if !ok {
		t.Fatalf("no Your files section:\n%s", brief)
	}
	section, _, _ := strings.Cut(rest, "\n## ")
	return section
}

// S416: a cloud Claude UI pass runs on an allowlist, so its brief names the
// forms it may run. The list is the one the runner sends (CloudUIAllowlist).
func TestCloudUIPassDoneWhenListsItsAllowedForms(t *testing.T) {
	item := func(t *testing.T, in BriefInput) string {
		t.Helper()
		got, err := BuildBrief(in)
		if err != nil {
			t.Fatal(err)
		}
		_, rest, ok := strings.Cut(got, "## Done when\n")
		if !ok {
			t.Fatalf("no Done when section:\n%s", got)
		}
		done, _, _ := strings.Cut(rest, "\n## ")
		for _, line := range strings.Split(done, "\n") {
			if strings.Contains(line, "Allowed forms") {
				return line
			}
		}
		return ""
	}
	in := baseBrief()
	in.Role, in.Vendor, in.ReadOnly = RoleUI, "claude", true
	line := item(t, in)
	if line == "" {
		t.Fatal("cloud UI pass Done when has no Allowed forms item")
	}
	for _, entry := range CloudUIAllowlist(in.Worktree) {
		if !strings.Contains(line, entry) {
			t.Errorf("Allowed forms lacks %q", entry)
		}
	}
	// S586 (adj 577): the forms are pinned to the worktree; none is a wildcard.
	if strings.Contains(line, "git -C *") {
		t.Errorf("Allowed forms holds an unpinned git -C entry: %s", line)
	}
	if want := "Bash(git -C " + in.Worktree + " status*)"; !strings.Contains(line, want) {
		t.Errorf("Allowed forms lacks %q", want)
	}
	for _, want := range []string{"Skill", "Edit and Write under " + in.TempDir, "any other command is denied", "one plain command"} {
		if !strings.Contains(line, want) {
			t.Errorf("Allowed forms lacks %q", want)
		}
	}
	// No other role or vendor gets it: the reviewer's brief has no such item.
	for _, other := range []struct{ role, vendor string }{{RoleReviewer, "claude"}, {RoleUI, "codex"}, {RoleUI, "claude-local"}} {
		o := baseBrief()
		o.Role, o.Vendor, o.ReadOnly = other.role, other.vendor, true
		if got := item(t, o); got != "" {
			t.Errorf("%s %s brief has an Allowed forms item: %s", other.role, other.vendor, got)
		}
	}
}

func TestClaudeReadOnlyBriefHasNoPlanModeText(t *testing.T) {
	for _, role := range []string{RoleReviewer, RoleGate, RoleArchitect, RoleUI, RoleSpecCheck, RoleSpecDraft} {
		t.Run(role, func(t *testing.T) {
			in := baseBrief()
			in.Vendor, in.Role, in.ReadOnly = "claude", role, true
			got, err := BuildBrief(in)
			if err != nil {
				t.Fatal(err)
			}
			for _, forbidden := range []string{"plan mode", "ExitPlanMode"} {
				if strings.Contains(strings.ToLower(got), strings.ToLower(forbidden)) {
					t.Errorf("Claude brief contains %q", forbidden)
				}
			}
		})
	}
}

func TestReadOnlyReportSentenceRejectsDrift(t *testing.T) {
	got, err := readOnlyReportPrompt(RoleReviewer, "When you finish, write a report elsewhere.")
	if err == nil {
		t.Fatal("drifted report sentence accepted")
	}
	if !strings.Contains(err.Error(), RoleReviewer) {
		t.Errorf("error does not name role: %v", err)
	}
	if got != "" {
		t.Errorf("drift returned a usable prompt: %q", got)
	}
}

func TestSpecRoleBriefClaimsScratchWritesOnlyWhenGranted(t *testing.T) {
	const tmpDir = "/state/runs/r1/tmp/process"
	for _, role := range []string{RoleSpecCheck, RoleSpecDraft} {
		for _, tc := range []struct {
			vendor, tmpDir string
			granted        bool
		}{
			{"claude", tmpDir, true}, {"claude-local", tmpDir, true},
			{"codex", tmpDir, false}, {"codex-local", tmpDir, false},
			{"grok", tmpDir, false}, {"grok-local", tmpDir, false},
			{"claude", "", false},
		} {
			t.Run(role+"/"+tc.vendor+"/"+tc.tmpDir, func(t *testing.T) {
				in := baseBrief()
				in.Role, in.Vendor, in.ReadOnly, in.TMPDir = role, tc.vendor, true, tc.tmpDir
				got, err := BuildBrief(in)
				if err != nil {
					t.Fatal(err)
				}
				if tc.granted {
					if !strings.Contains(got, "The only files you may write are scratch files in "+tmpDir) {
						t.Error("granted brief lacks scratch-write sentence with process temp dir")
					}
					if strings.Contains(got, "You may write no file") {
						t.Error("granted brief says it may write no file")
					}
				} else {
					if !strings.Contains(got, "You may write no file: ork saves your report from your final message.") {
						t.Error("ungranted brief lacks no-file sentence")
					}
					if strings.Contains(got, "The only files you may write") || strings.Contains(got, "scratch files in") {
						t.Error("ungranted brief claims scratch writes")
					}
				}
			})
		}
	}
}

func requireOneReadOnlyReportRule(t *testing.T, in BriefInput) {
	t.Helper()
	got, err := BuildBrief(in)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(got, "write your final report to") {
		t.Error("read-only brief still tells the role to write its report")
	}
	_, report, found := strings.Cut(got, "\n## Report\n")
	if !found {
		t.Fatal("missing Report section")
	}
	report, _, _ = strings.Cut(report, "\n# Brief\n")
	if !strings.Contains(report, "give your whole report as your final message and exit; ork saves it to "+in.ReportPath+".") {
		t.Error("Report section lacks the final-message rule with the report path")
	}
	if n := strings.Count(report, in.ReportPath); n != 1 {
		t.Errorf("Report section names the report path %d times, want 1", n)
	}
}

func TestReadOnlyBriefHasOneReportRule(t *testing.T) {
	for _, role := range []string{RoleReviewer, RoleGate, RoleArchitect, RoleUI, RoleSpecCheck, RoleSpecDraft} {
		t.Run(role, func(t *testing.T) {
			in := baseBrief()
			in.Role, in.ReadOnly = role, true
			requireOneReadOnlyReportRule(t, in)
		})
	}
}

func TestReadOnlyPresetImplementerBriefHasOneReportRule(t *testing.T) {
	in := baseBrief()
	in.ReadOnly = true
	requireOneReadOnlyReportRule(t, in)
}

func TestWriteRoleBriefKeepsTheReportPathRule(t *testing.T) {
	in := baseBrief()
	got, err := BuildBrief(in)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(got, "write your final report to "+in.ReportPath) {
		t.Fatal("write-role brief lost its report-path rule")
	}
}

func TestReadOnlyReportSentenceIsInEveryPrompt(t *testing.T) {
	for _, name := range roles.Names() {
		t.Run(name, func(t *testing.T) {
			prompt, err := roles.Prompt(name)
			if err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(prompt, originalReportSentence) {
				t.Fatal("prompt lacks the exact report sentence replaced for read-only roles")
			}
		})
	}
	t.Run("carve", func(t *testing.T) {
		if !strings.Contains(roles.CarvePrompt(), originalReportSentence) {
			t.Fatal("carve prompt lacks the exact report sentence replaced for read-only roles")
		}
	})
}

func TestReadOnlyBriefSaysTheReportIsTheFinalMessage(t *testing.T) {
	const pathLine = "Your report path: /state/runs/r1/implementer-1.md (ork saves your final message there; you cannot write it)\n"
	const finalLine = "Give your whole report as your final message, as plain text. Do not wrap it or any part of it in a code fence.\n"
	for _, role := range []string{RoleReviewer, RoleGate, RoleArchitect, RoleUI, RoleSpecCheck} {
		t.Run(role, func(t *testing.T) {
			in := baseBrief()
			in.Role = role
			in.ReadOnly = true
			got, err := BuildBrief(in)
			if err != nil {
				t.Fatal(err)
			}
			section := yourFilesSection(t, got)
			if !strings.Contains(section, pathLine) || !strings.Contains(section, finalLine) {
				t.Errorf("Your files section:\n%s", section)
			}
		})
	}
	got, err := BuildBrief(baseBrief())
	if err != nil {
		t.Fatal(err)
	}
	if section := yourFilesSection(t, got); strings.Contains(section, "you cannot write it") || strings.Contains(section, "code fence") || !strings.Contains(section, "Your report path: /state/runs/r1/implementer-1.md\n") {
		t.Errorf("an implementer brief changed:\n%s", section)
	}
}

// A Codex write role's sandbox has no writable root for the run directory,
// so its brief carries the read-only report rule (S928, adj 27 fallback).
func TestCodexWriteRoleBriefSaysTheReportIsTheFinalMessage(t *testing.T) {
	const pathLine = "Your report path: /state/runs/r1/implementer-1.md (ork saves your final message there; you cannot write it)\n"
	const finalLine = "Give your whole report as your final message, as plain text. Do not wrap it or any part of it in a code fence.\n"
	for _, vendor := range []string{"codex", "codex-local"} {
		t.Run(vendor, func(t *testing.T) {
			in := baseBrief()
			in.Vendor = vendor
			requireOneReadOnlyReportRule(t, in)
			got, err := BuildBrief(in)
			if err != nil {
				t.Fatal(err)
			}
			section := yourFilesSection(t, got)
			if !strings.Contains(section, pathLine) || !strings.Contains(section, finalLine) {
				t.Errorf("Your files section:\n%s", section)
			}
		})
	}
}

func TestClaudeWriteRoleBriefKeepsTheReportPathRule(t *testing.T) {
	for _, vendor := range []string{"claude", "claude-local", ""} {
		t.Run("vendor="+vendor, func(t *testing.T) {
			in := baseBrief()
			in.Vendor = vendor
			if vendor == "claude-local" {
				in.ProgressFile = "/state/runs/r1/tmp/progress-implementer.md"
			}
			got, err := BuildBrief(in)
			if err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(got, "write your final report to /state/runs/r1/implementer-1.md") {
				t.Error("write-role brief lost its report-path rule")
			}
			section := yourFilesSection(t, got)
			if strings.Contains(section, "you cannot write it") || !strings.Contains(section, "Your report path: /state/runs/r1/implementer-1.md\n") {
				t.Errorf("Your files section:\n%s", section)
			}
		})
	}
}

func TestResumedBriefAsksToReReadTheTree(t *testing.T) {
	const body = "ork resumed your earlier session. The worktree may have changed since your last report. Before you judge or change anything, run git status and git diff again and read again every file you cite. Do not repeat an earlier finding, verdict or answer without checking it against the tree as it is now."
	in := baseBrief()
	in.Resumed = true
	in.Tree = " M a.go\n?? b.go\n"
	got, err := BuildBrief(in)
	if err != nil {
		t.Fatal(err)
	}
	want := "## Your files\n\nYour temp directory: /state/runs/r1/tmp/implementer-1\nYour report path: /state/runs/r1/implementer-1.md\n\n" +
		"## Resumed session\n\n" + body + "\n\ngit status --porcelain when this round started:\n\n```\n M a.go\n?? b.go\n```\n"
	if !strings.Contains(got, want) {
		t.Errorf("resumed section with a tree:\n%s", got)
	}

	in.Tree = ""
	got, err = BuildBrief(in)
	if err != nil {
		t.Fatal(err)
	}
	want = "## Resumed session\n\n" + body + "\n\nThe tree had no uncommitted changes when this round started.\n"
	if !strings.Contains(got, want) || strings.Contains(got, "git status --porcelain when this round started") {
		t.Errorf("resumed section with a clean tree:\n%s", got)
	}

	// A listing that holds a backtick run gets a longer fence.
	in.Tree = "?? a```b.go\n"
	got, err = BuildBrief(in)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(got, "\n````\n?? a```b.go\n````\n") {
		t.Errorf("fence is not longer than the listing's backticks:\n%s", got)
	}

	// The section sits after Your files and before the round's own sections.
	in.Sections = []BriefSection{{Title: "Round", Body: "fix round 1"}}
	got, err = BuildBrief(in)
	if err != nil {
		t.Fatal(err)
	}
	if files, resumed, round := strings.Index(got, "## Your files"), strings.Index(got, "## Resumed session"), strings.Index(got, "## Round"); files < 0 || files > resumed || resumed > round {
		t.Errorf("section order:\n%s", got)
	}
}

func TestFreshBriefHasNoResumedSection(t *testing.T) {
	for _, role := range []string{RoleImplementer, RoleReviewer, RoleGate, RoleArchitect, RoleUI, RoleSpecCheck} {
		in := baseBrief()
		in.Role = role
		in.Tree = " M a.go\n" // a tree alone does not make a resumed brief
		got, err := BuildBrief(in)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(got, "## Resumed session") || strings.Contains(got, "git status --porcelain when") {
			t.Errorf("%s: a fresh brief has a resumed section", role)
		}
	}
}

// Inspect only the generated checklist, never matching text elsewhere in the prompt.
func checklist(t *testing.T, in BriefInput) string {
	t.Helper()
	got, err := BuildBrief(in)
	if err != nil {
		t.Fatal(err)
	}
	_, rest, ok := strings.Cut(got, "\n## Done when\n\n")
	if !ok {
		t.Fatal("missing Done when section")
	}
	section, _, _ := strings.Cut(rest, "\n\n## ")
	return section
}

func requireChecklistText(t *testing.T, in BriefInput, wants ...string) {
	t.Helper()
	got := checklist(t, in)
	for _, want := range wants {
		if !strings.Contains(got, want) {
			t.Errorf("checklist lacks %q", want)
		}
	}
}

func TestEveryRoleBriefHasADoneWhenSection(t *testing.T) {
	for _, role := range []string{RoleImplementer, RoleReviewer, RoleGate, RoleArchitect, RoleUI, RoleSpecCheck} {
		t.Run(role, func(t *testing.T) {
			in := baseBrief()
			in.Role = role
			got := checklist(t, in)
			if strings.Count(got, "- [ ] ") < 3 {
				t.Fatal("fewer than three checklist items")
			}
			if len(strings.Split(got, "\n")) >= 40 {
				t.Fatal("checklist reaches 40 lines")
			}
		})
	}
}

func TestGrokReadOnlyDoneWhenNamesTheFormsThatRun(t *testing.T) {
	for _, role := range []string{RoleReviewer, RoleGate, RoleArchitect, RoleUI, RoleSpecCheck} {
		t.Run(role, func(t *testing.T) {
			in := baseBrief()
			in.Role, in.Vendor = role, "grok"
			in.Allow = []string{"Bash(unverified *)"}
			requireChecklistText(t, in, "git status --short", "git diff -- PATH", "git diff --check -- PATH", "read_file", "grep", "list_dir", "one command per call", "&&", ";", "pipe", "echo", "redirect", "python3 -c", "needs approval ends the run", "loses the report")
			got := checklist(t, in)
			if !strings.Contains(got, "Use one command per call. Do not use &&, ;, a pipe, echo, a redirect or python3 -c.") {
				t.Error("Grok lacks the single-command restrictions")
			}
			if !strings.Contains(got, "- [ ] "+grokPlanModeContractLine+"\n") {
				t.Errorf("Grok lacks the plan mode contract line:\n%s", got)
			}
			if strings.Contains(got, "Bash(") || strings.Contains(got, "Allowed forms") {
				t.Errorf("Grok got Allow entries: %s", got)
			}
		})
	}
}

// S797: Grok plan mode asks for a plan file and exit_plan_mode; only a
// read-only role on Grok is told the brief, not plan mode, is the contract.
const grokPlanModeContractLine = "Grok plan mode: this brief is the report contract. Do not write plan.md or any plan file and do not call exit_plan_mode; the report is your final message."

func TestGrokPlanModeContractLineOnlyForReadOnlyGrok(t *testing.T) {
	for _, tc := range []struct {
		name, role, vendor string
		readOnly, want     bool
	}{
		{"grok implementer", RoleImplementer, "grok", false, false},
		{"claude reviewer", RoleReviewer, "claude", true, false},
		{"codex spec check", RoleSpecCheck, "codex", true, false},
		{"grok-local reviewer", RoleReviewer, "grok-local", true, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			in := baseBrief()
			in.Role, in.Vendor, in.ReadOnly = tc.role, tc.vendor, tc.readOnly
			if tc.role == RoleImplementer {
				in.Allow = DefaultImplementerAllowlist("go test ./...")
			}
			got := checklist(t, in)
			if has := strings.Contains(got, grokPlanModeContractLine); has != tc.want {
				t.Errorf("plan mode contract line present = %v, want %v:\n%s", has, tc.want, got)
			}
		})
	}
}

// A grok implementer runs in dontAsk mode with allow rules (S305, adj 373): the
// checklist keeps the allowed forms and adds what grok does with them.
func TestGrokWriteDoneWhenNamesTheDontAskLimits(t *testing.T) {
	for _, vendor := range []string{"grok", "grok-local"} {
		t.Run(vendor, func(t *testing.T) {
			in := baseBrief()
			in.Role, in.Vendor, in.ReadOnly = RoleImplementer, vendor, false
			in.Allow = DefaultImplementerAllowlist("go test ./...")
			got := checklist(t, in)
			for _, want := range []string{
				"Allowed forms, verbatim: " + strings.Join(in.Allow, "; "),
				"Grok dontAsk mode: change files with the write and search_replace tools only",
				"Use one command per call. Do not use &&, ;, a pipe, echo, a redirect or python3 -c.",
				"A command that needs approval ends the run",
			} {
				if !strings.Contains(got, want) {
					t.Errorf("Grok write checklist lacks %q:\n%s", want, got)
				}
			}
			for _, bad := range []string{"Grok plan mode", "You may only read the tree", "sed -i"} {
				if strings.Contains(got, bad) {
					t.Errorf("Grok write checklist has %q", bad)
				}
			}
		})
	}
}

func TestSpecCheckDoneWhenNamesTheInstalledSlicer(t *testing.T) {
	line := "- [ ] Your shell allowlist does not admit running slicer from source with `go run`. Run the installed `slicer` command, for example `slicer check`, even where the project's guidance spells it `slicer-go` (adj 1614)."
	for _, tc := range []struct {
		name   string
		vendor string
		role   string
		carve  bool
		want   int
	}{
		{"claude spec check", "claude", RoleSpecCheck, false, 1},
		{"claude-local carve", "claude-local", RoleSpecCheck, true, 1},
		{"claude spec draft", "claude", RoleSpecDraft, false, 0},
		{"claude reviewer", "claude", RoleReviewer, false, 0},
		{"codex spec check", "codex", RoleSpecCheck, false, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			in := baseBrief()
			in.Role, in.Vendor, in.Carve = tc.role, tc.vendor, tc.carve
			if got := strings.Count(checklist(t, in), line); got != tc.want {
				t.Errorf("count of installed-slicer item = %d, want %d", got, tc.want)
			}
		})
	}
}

func TestClaudeAndCodexReadOnlyDoneWhen(t *testing.T) {
	wantByRole := map[string]string{
		RoleReviewer:  "- [ ] You may only read the tree; no git or tracking writes. Give the whole report as your final message when the report path is read-only.\n- [ ] Each [fix] has file:line and a reproduction or a test; each [later] has proposed Importance, Urgency and Effort scores (1 to 3). Apply owner answers and keep findings within the slice.\n- [ ] A tracking step denied to the implementer is a Deviation for the orchestrator, never a [fix]: one untagged line under section (C), not a finding or a reason to start a fix round.\n- [ ] Run only the commands under \"Implementer-runnable Check commands\" that your allowed forms permit. Do not issue the commands under \"Check commands ork runs\" or \"Orchestrator-run Check commands\": name them from ork's rows. A denial of such a line is not a finding.\n- [ ] Complete sections (A)-(D), marking findings CONFIRMED or PLAUSIBLE; end with the exact unnumbered heading ## Owner needed and questions or none. In gate mode use the gate's first line and one evidence line per criterion; put denied tracking in a Deviation for the orchestrator evidence line.\n- [ ] Report blocked checks with the verbatim command and denial text, apart from test counts; never claim an unrun check passed.\n",
		RoleGate:      "- [ ] You may only read the tree; no git or tracking writes. Give the whole report as your final message when the report path is read-only.\n- [ ] Each [fix] has file:line and a reproduction or a test; each [later] has proposed Importance, Urgency and Effort scores (1 to 3). Apply owner answers and keep findings within the slice.\n- [ ] Report first line exactly VERDICT: PASS or VERDICT: FAIL, with nothing else on that line; one evidence line per criterion. PASS requires resolved earlier blockers with proving tests, no [fix], no blocker owner finding, tests green, and docs match the code; otherwise FAIL.\n- [ ] For a tracking step denied to the implementer, add one Deviation for the orchestrator evidence line beside the criterion lines, never a [fix]; it is not a finding and starts no fix round.\n- [ ] Include the exact standalone line Tests: N passed, M failed with integer counts of tests actually run and nothing after the counts, or Tests: relied on ork round results when you ran no tests and relied on ork's round check; either Tests form may start with a list marker. End with the exact unnumbered heading ## Owner needed and questions or none.\n- [ ] Report blocked checks with the verbatim command and denial text, apart from test counts; never claim an unrun check passed.\n",
		RoleArchitect: "- [ ] You may only read the tree; no git or tracking writes. Give the whole report as your final message when the report path is read-only.\n- [ ] Support placement, ownership, rollback, test-shape and direction findings with file:line and CONFIRMED or PLAUSIBLE; separate change-now from later. On second check, mark every earlier finding CONFIRMED-FIXED, PARTIAL or NOT-FIXED with evidence.\n- [ ] End the review with blockers or no blockers, then the exact unnumbered heading ## Owner needed with questions or none; in gate mode use its first line and evidence per criterion.\n- [ ] Name blocked checks and their verbatim command and denial text; do not claim unrun checks.\n",
		RoleUI:        "- [ ] You may only read the tree; no git or tracking writes. Give the whole report as your final message when the report path is read-only.\n- [ ] Complete sections (A)-(D): findings name the view, size, visible defect, file:line, concrete edit and CONFIRMED or PLAUSIBLE. Produce the required renders or explain each blocked view; list the files produced.\n- [ ] End with the exact unnumbered heading ## Owner needed and questions or none; give no verdict. Each [later] has proposed Importance, Urgency and Effort scores (1 to 3).\n- [ ] Name checks or views you could not run or see, with the verbatim command and denial text when blocked.\n",
		RoleSpecCheck: "- [ ] You may only read the tree; no git or tracking writes. Give the whole report as your final message when the report path is read-only.\n- [ ] Give one ## Slice ID section per slice in order, with Ready or structured owner questions. Only an unresolved owner decision is a question; close code-readable gaps yourself and respect settled decisions.\n- [ ] End with the exact unnumbered heading ## Owner needed and none beneath it; questions belong under their slices. Use that final section only for a whole-check blocker.\n- [ ] State any unreadable slice or blocked read with its verbatim command and denial text; never invent readiness.\n",
	}
	for _, vendor := range []string{"claude", "codex"} {
		for _, role := range []string{RoleReviewer, RoleGate, RoleArchitect, RoleUI, RoleSpecCheck} {
			in := baseBrief()
			in.Role, in.Vendor = role, vendor
			in.ReadOnly = role == RoleUI // a real UI pass is read-only
			got := checklist(t, in)
			if vendor == "claude" && role == RoleUI {
				// S416: a cloud Claude UI pass adds one Allowed forms item;
				// TestCloudUIPassDoneWhenListsItsAllowedForms checks its text.
				var kept []string
				for _, line := range strings.SplitAfter(got, "\n") {
					if !strings.HasPrefix(line, "- [ ] Allowed forms, verbatim: ") {
						kept = append(kept, line)
					}
				}
				if len(kept) == strings.Count(got, "\n")+1 {
					t.Error("claude ui checklist lacks the Allowed forms item")
				}
				got = strings.Join(kept, "")
			}
			want := wantByRole[role]
			if vendor == "claude" && role == RoleReviewer {
				want = strings.Replace(want, "- [ ] Run only the commands", "- [ ] Your permission allowlist comes from the ork build that started this run, so a permission this slice adds or changes is not in effect for you. If a command is denied, do not retry it another way: report the verbatim command and denial text as one untagged line under section (C) for the orchestrator to run; it is not a [fix] and does not start a fix round.\n- [ ] Run only the commands", 1)
			}
			if role == RoleReviewer || role == RoleGate {
				want = strings.Replace(want, "\n", "\n- [ ] Socket-bound tests may fail in sandbox; report them as sandbox-limited, not as findings. ork's round check is the evidence: its result and captured log, with the failing lines, are in the Ork round check result section; you need not run go test ./....\n", 1)
			}
			deniedForms := "- [ ] Run one plain command per call: no pipes, && or ; chains, redirects, command substitution, shell variables, env prefixes or cd. Use literal absolute paths with git -C and go -C. To search for text that holds a backtick, put the text in single quotes: inside double quotes a backtick is command substitution and the command is denied. Do not end a `go test -run` pattern with a `$` outside single quotes: unquoted, the command is denied because it cannot be checked before it runs; in double quotes, claude-local holds it for approval. Use `-run NAME` with the full test name and no anchor; it also runs any test whose name starts with NAME. " + runPipeRule + " " + verboseRunSentence + "\n"
			if vendor == "claude" {
				// S650: the Grep tool item follows the denied-forms item directly.
				deniedForms += "- [ ] Search file contents with the Grep tool. `git grep`, `rg` and `grep` are denied in the shell.\n"
				// S692: the Grep scope item follows the Grep tool item directly.
				deniedForms += "- [ ] A Grep over the whole worktree also searches `.slicer/` and `decisions/`. Leave them out with the glob `!**/{.slicer,decisions}/**` (at any depth), or give Grep a `path` inside the code you are searching. Grep takes one glob, so a glob such as `*.md` replaces that exclusion: give such a Grep a `path` instead.\n"
				if role == RoleSpecCheck {
					// S1896: the installed-slicer item follows the Grep scope item.
					deniedForms += "- [ ] Your shell allowlist does not admit running slicer from source with `go run`. Run the installed `slicer` command, for example `slicer check`, even where the project's guidance spells it `slicer-go` (adj 1614).\n"
				}
			}
			want = strings.Replace(want, "\n", "\n"+deniedForms, 1)
			if got != want {
				t.Errorf("%s %s checklist changed", vendor, role)
			}
			if !strings.HasPrefix(got, "- [ ] You may only read the tree; no git or tracking writes. Give the whole report as your final message when the report path is read-only.\n") {
				t.Errorf("read-only instruction changed: %s", got)
			}
		}
	}
}

func TestImplementerDoneWhenListsTheSlicesFailingTestsAndChecks(t *testing.T) {
	in := baseBrief()
	in.SliceJSON = `{"slice":{"sections":[{"heading":"Failing tests","body":"- TestA\n- TestB"},{"heading":"Check","body":"- go test ./alpha\n- go test ./beta\n- [HUMAN CHECK] look"}]}}`
	requireChecklistText(t, in, "TestA: red before the code, green after", "TestB: red before the code, green after", "go test ./alpha", "go test ./beta")
	if strings.Contains(checklist(t, in), "HUMAN CHECK") {
		t.Fatal("human check required in sandbox")
	}
	requireChecklistText(t, baseBrief(), "Failing tests: the slice lists none", "Check: the slice lists none")
}

func TestImplementerDoneWhenShowsTheAllowedCommands(t *testing.T) {
	in := baseBrief()
	in.Allow = DefaultImplementerAllowlist("python3 -m unittest")
	requireChecklistText(t, in, append(in.Allow, "any other command is denied", "no pipes, no cd, no env prefix unless an entry allows it")...)
	in.Allow = []string{"Bash(go  test*)"}
	requireChecklistText(t, in, "Bash(go  test*)")
	in.ReadOnly = true
	requireChecklistText(t, in, "may only read")
}

// S368: an owner answer that changes the slice's text (S241: "tighten" a Check
// line) is applied to the slice before the Check lines run.
func TestImplementerBriefSaysToApplySpecAnswersFirst(t *testing.T) {
	h := newHarness(t)
	h.cfg.Decisions = "Owner decisions (2026-11-16): Check question -> tighten: drop the `--yes` flags from the Check."
	h.start()
	implementers, reviewers := 0, 0
	for _, r := range h.runner.requests() {
		decisions := strings.Index(r.Brief, "## Owner decisions\n\n")
		apply := strings.Index(r.Brief, "## Apply the owner's spec answers first\n\n")
		confirm := strings.Index(r.Brief, "## Confirm the owner's spec answers were applied\n\n")
		switch r.Role {
		case RoleImplementer:
			implementers++
			if apply < 0 || decisions < 0 || apply < decisions {
				t.Errorf("implementer brief: apply heading at %d, decisions at %d", apply, decisions)
				continue
			}
			_, body, _ := strings.Cut(r.Brief[apply:], "\n\n")
			body, _, _ = strings.Cut(body, "\n\n## ")
			for _, want := range []string{"first step", "slicer edit " + item + " --section", "--render --strict", "Spec edits", "dropped backticked flag is recorded as not a command and is not run", "any other dropped command is still run by ork and can pause the run", "--section NAME --text 'Body' --render --strict", "Quote the body with single quotes, never double quotes", "a backtick inside double quotes is command substitution and the command is denied", "A body that holds an apostrophe cannot be single-quoted; write it to a file in your temp directory and pass `--file PATH` instead of `--text`"} {
				if !strings.Contains(body, want) {
					t.Errorf("apply section lacks %q: %s", want, body)
				}
			}
			if strings.Contains(body, "--text \"Body\"") {
				t.Error("apply section shows the double-quoted edit body")
			}
		case RoleReviewer:
			reviewers++
			if confirm < 0 || apply >= 0 {
				t.Errorf("reviewer brief: confirm heading at %d, apply heading at %d", confirm, apply)
			}
		default:
			if apply >= 0 || confirm >= 0 {
				t.Errorf("%s brief has an apply or confirm heading", r.Role)
			}
		}
	}
	if implementers == 0 || reviewers == 0 {
		t.Fatalf("implementer rounds %d, reviewer rounds %d", implementers, reviewers)
	}
}

func TestARunWithoutDecisionsHasNoApplyAnswersSection(t *testing.T) {
	h := newHarness(t)
	h.start()
	for _, r := range h.runner.requests() {
		if strings.Contains(r.Brief, "spec answers") {
			t.Errorf("%s brief names spec answers", r.Role)
		}
	}
}

func TestOwnerDecisionKeyChecksReachBriefs(t *testing.T) {
	for _, state := range []string{"not found", "decided", "open", "closed"} {
		t.Run(state, func(t *testing.T) {
			h := newHarness(t, func(o *harnessOpts) {
				o.project = func(p *registry.Project) { p.Adj = true }
				o.routesFor = func(p, w string) []clitest.Route {
					found := `{}`
					if state != "not found" {
						found = fmt.Sprintf(`{%q:[{"id":42,"key":"brief.target"}]}`, state)
					}
					return []clitest.Route{
						{Tool: "adj", Args: []string{"contract", "--json", "--root", p}, Stdout: `{"contract":"adj-json v1","version":1}`},
						{Tool: "adj", Args: []string{"check", "brief.target", "--json", "--root", p}, Stdout: found},
						{Tool: "adj", Args: []string{"check"}, Prefix: true, Stdout: `{}`},
					}
				}
			})
			h.deps.Adj = adjcli.Client{Bin: h.fake.Bin("adj")}
			h.cfg.Decisions = "Unrelated [brief.outside].\n\nOwner decisions (2026-11-25):\nAlways missing -> x [brief.missing].\nTarget -> y [brief.target].\nReused -> z [brief.reused, adj 7].\n\nOther paragraph [brief.after]."
			h.start()
			for _, r := range h.runner.requests() {
				_, body, ok := strings.Cut(r.Brief, "## Owner decisions\n\n")
				if !ok {
					t.Fatal("brief lacks owner decisions section")
				}
				body, _, _ = strings.Cut(body, "\n\n## ")
				if !strings.Contains(body, "adj check brief.missing: not found") {
					t.Fatal("brief lacks missing-key annotation")
				}
				if got := strings.Contains(body, "adj check brief.target: not found"); got != (state == "not found") {
					t.Fatalf("target annotation = %t for %s", got, state)
				}
				for _, key := range []string{"brief.outside", "brief.reused", "brief.after"} {
					if strings.Contains(body, "adj check "+key+":") {
						t.Fatalf("unexpected annotation for %s", key)
					}
				}
			}
			for _, call := range h.fake.CallsTo("adj") {
				if len(call.Args) > 0 && call.Args[0] == "contract" {
					continue
				}
				// The cited decisions section reads adj 7, which the text cites (S684).
				// It also checks the keys anywhere in the owner decision text; the
				// annotation assertions above still hold the scoping (S684).
				if len(call.Args) > 1 && call.Args[0] == "show" && call.Args[1] == "7" {
					continue
				}
				if len(call.Args) > 1 && call.Args[0] == "check" && slices.Contains([]string{"brief.outside", "brief.reused", "brief.after"}, call.Args[1]) {
					continue
				}
				if len(call.Args) < 2 || (call.Args[1] != "brief.missing" && call.Args[1] != "brief.target") {
					t.Fatalf("unexpected adj call: %v", call.Args)
				}
			}
		})
	}
}

// S1810, adj 1207: a later owner answer for a key marks the earlier line
// superseded and labels the last line current. A key answered once, or twice
// with the same answer, gets no mark.
func TestOwnerDecisionBodyMarksSupersededAnswer(t *testing.T) {
	const decisions = "Owner decisions (2026-12-15):\n" +
		"Which runner? -> runsettings [testing.single-test, adj 197].\n" +
		"Which runner? -> documented-command [testing.single-test].\n" +
		"Which store? -> memory [brief.once].\n" +
		"Which lint? -> golangci [brief.same].\n" +
		"Which lint again? -> golangci [brief.same]."
	const want = "Owner decisions (2026-12-15):\n" +
		"Which runner? -> runsettings [testing.single-test, adj 197]. (superseded by the owner answer below: documented-command)\n" +
		"Which runner? -> documented-command [testing.single-test]. (current)\n" +
		"Which store? -> memory [brief.once].\n" +
		"Which lint? -> golangci [brief.same].\n" +
		"Which lint again? -> golangci [brief.same]."
	h := newHarness(t)
	h.cfg.Decisions = decisions
	h.start()
	requests := h.runner.requests()
	if len(requests) == 0 {
		t.Fatal("no role ran")
	}
	for _, r := range requests {
		if !strings.Contains(r.Brief, "## Owner decisions\n\n"+want) {
			t.Errorf("%s brief lacks the marked owner decisions:\n%s", r.Role, r.Brief)
		}
	}
}

func TestOwnerDecisionBodyMarksRunAnswer(t *testing.T) {
	const line = "Which runner? -> runsettings [testing.single-test]."
	ask := &runrec.OwnerQuestion{Options: []runrec.Option{{Label: "documented-command", Summary: "run it"}}}
	at := time.Date(2026, 12, 16, 10, 0, 0, 0, time.UTC)
	askDouble := &runrec.OwnerQuestion{Options: []runrec.Option{{Label: "documented  command", Summary: ""}}}
	cases := []struct {
		name string
		q    []runrec.Question
		f    []runrec.Finding
		want string
		src  string
	}{
		{"question answer", []runrec.Question{{Key: "testing.single-test", Text: "Which runner?", Answer: "documented-command", AnsweredAt: at}}, nil, line + " (superseded by the owner answer below: documented-command (current))", ""},
		{"option number", []runrec.Question{{Key: "testing.single-test", Text: "Which runner?", Ask: ask, Answer: "1", AnsweredAt: at}}, nil, line + " (superseded by the owner answer below: documented-command: run it (current))", ""},
		{"option label whitespace collapses", []runrec.Question{{Key: "testing.single-test", Text: "Which runner?", Ask: askDouble, Answer: "1", AnsweredAt: at}}, nil, "Which runner? -> documented command [testing.single-test].", "Which runner? -> documented command [testing.single-test]."},
		{"finding answer", nil, []runrec.Finding{{Key: "testing.single-test", Text: "Which runner?", Answer: "documented-command", AnsweredAt: at}}, line + " (superseded by the owner answer below: documented-command (current))", ""},
		{"later by time wins", []runrec.Question{{Key: "testing.single-test", Text: "Which runner?", Answer: "b", AnsweredAt: at}}, []runrec.Finding{{Key: "testing.single-test", Text: "Which runner?", Answer: "a", AnsweredAt: at.Add(-time.Hour)}}, line + " (superseded by the owner answer below: b (current))", ""},
		{"ork answer does not count", []runrec.Question{{Key: "testing.single-test", Text: "Which runner?", Answer: "documented-command", AnsweredAt: at, AnsweredBy: runrec.AnsweredByOrk}}, nil, line, ""},
		{"same answer", []runrec.Question{{Key: "testing.single-test", Text: "Which runner?", Answer: "runsettings", AnsweredAt: at}}, nil, line, ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			src := tc.src
			if src == "" {
				src = line
			}
			h := newHarness(t)
			h.cfg.Decisions = "Owner decisions (2026-12-15):\n" + src
			e, err := New(context.Background(), h.deps, h.cfg)
			if err != nil {
				t.Fatal(err)
			}
			if err := e.run.Update(func(r *runrec.Record) { r.Questions = tc.q; r.Findings = tc.f }); err != nil {
				t.Fatal(err)
			}
			if err := e.Run(context.Background()); err != nil {
				t.Fatal(err)
			}
			for _, r := range h.runner.requests() {
				if !strings.Contains(r.Brief, "## Owner decisions\n\nOwner decisions (2026-12-15):\n"+tc.want) {
					t.Errorf("%s brief lacks marked line:\n%s", r.Role, r.Brief)
				}
				if tc.want == src && strings.Contains(r.Brief, src+" (superseded") {
					t.Errorf("%s brief marks line that should be unmarked:\n%s", r.Role, r.Brief)
				}
			}
		})
	}
}

const ownerDecisionKeyText = "Owner decisions (2026-11-25): Which store? -> memory: rebuilt [brief.target]."

func TestOwnerDecisionKeysAreNotCheckedWhenAdjIsOff(t *testing.T) {
	h := newHarness(t, func(o *harnessOpts) {
		o.project = func(p *registry.Project) { p.Adj = false }
		o.routes = []clitest.Route{{Tool: "adj", Args: []string{"check"}, Prefix: true, Exit: 1}}
	})
	h.deps.Adj = adjcli.Client{Bin: h.fake.Bin("adj")}
	h.cfg.Decisions = ownerDecisionKeyText
	e := h.start()
	requireState(t, e, runrec.StateAwaitingApproval)
	if n := len(h.fake.CallsTo("adj")); n != 0 {
		t.Fatalf("%d adj calls with adj off", n)
	}
	for _, r := range h.runner.requests() {
		if strings.Contains(r.Brief, "adj check brief.target") {
			t.Errorf("%s brief names an adj check", r.Role)
		}
	}
}

func TestAFailedOwnerDecisionKeyCheckAddsASoftLine(t *testing.T) {
	h := newHarness(t, func(o *harnessOpts) {
		o.project = func(p *registry.Project) { p.Adj = true }
		o.routesFor = func(p, w string) []clitest.Route {
			return []clitest.Route{
				{Tool: "adj", Args: []string{"contract", "--json", "--root", p}, Stdout: `{"contract":"adj-json v1","version":1}`},
				{Tool: "adj", Args: []string{"check"}, Prefix: true, Exit: 1},
			}
		}
	})
	h.deps.Adj = adjcli.Client{Bin: h.fake.Bin("adj")}
	h.cfg.Decisions = ownerDecisionKeyText
	e := h.start()
	requireState(t, e, runrec.StateAwaitingApproval)
	reqs := h.runner.requests()
	if len(reqs) == 0 {
		t.Fatal("no role ran")
	}
	for _, r := range reqs {
		if !strings.Contains(r.Brief, "adj check brief.target: could not be read") {
			t.Errorf("%s brief lacks the soft line", r.Role)
		}
		if strings.Contains(r.Brief, "adj check brief.target: not found") {
			t.Errorf("%s brief says not found for an unreadable check", r.Role)
		}
	}
}

func TestFixRoundDoneWhenListsEachFinding(t *testing.T) {
	for _, title := range []string{"Review findings", "Gate FAIL", "Architect findings"} {
		t.Run(title, func(t *testing.T) {
			in := baseBrief()
			in.Sections = []BriefSection{{Title: title, Body: "- [fix] alpha.go:1 loses error\n  Fix: return it\n- [later] polish\n- [fix] beta.go:2 races"}}
			requireChecklistText(t, in, "alpha.go:1 loses error: proving test or a stated reason it needs none", "beta.go:2 races: proving test or a stated reason it needs none")
			if strings.Contains(checklist(t, in), "polish") {
				t.Fatal("later finding included")
			}
		})
	}
}

func TestDoneWhenSeparatesBulletsAcrossProse(t *testing.T) {
	for _, tc := range []struct{ heading, first, second string }{
		{"Failing tests", "- [ ] First item continued: red before the code, green after", "- [ ] Second item: red before the code, green after"},
		{"Check", "- [ ] Run or report blocked: First item continued\n", "- [ ] Run or report blocked: Second item"},
	} {
		t.Run(tc.heading, func(t *testing.T) {
			in := baseBrief()
			raw, err := json.Marshal(map[string]any{"slice": map[string]any{"sections": []map[string]string{{"heading": tc.heading, "body": "- First item\n  continued\nIn other_test.go:\n  Detached prose\n- Second item"}}}})
			if err != nil {
				t.Fatal(err)
			}
			in.SliceJSON = string(raw)
			got := checklist(t, in)
			if !strings.Contains(got, tc.first) {
				t.Errorf("first bullet does not retain only its indented continuation: %s", got)
			}
			if !strings.Contains(got, tc.second) {
				t.Errorf("second bullet missing: %s", got)
			}
			for _, unwanted := range []string{"In other_test.go:", "Detached prose"} {
				if strings.Contains(got, unwanted) {
					t.Errorf("prose leaked into checklist: %q", unwanted)
				}
			}
		})
	}
}

// directionItem is one open item of the direction fixture. Files are the paths
// its `slicer show` lists; an item with no spec (noSpec) has none and is never
// shown.
type directionItem struct {
	id, title, status string
	deps, files       []string
	noSpec            bool
	showFails         bool
}

const directionGoals = `{"records":{"goal":[{"id":"C01","kind":"goal","title":"One clear owner for each relay step","status":"active"},{"id":"C02","kind":"goal","title":"Keep the outer session small","status":"active"}],"non_goal":[{"id":"C05","kind":"non_goal","title":"No unattended runs","status":"active"},{"id":"C06","kind":"non_goal","title":"No tracking state of its own","status":"active"}]}}`

// directionFixture installs fake slicer and git answers for one review of S383
// whose diff changes the given paths, and returns the engine and run record to
// build the Direction section from. With listFails, `slicer list` exits non-zero.
func directionFixture(t *testing.T, items []directionItem, changed []string, listFails bool, why ...string) (*Engine, runrec.Record) {
	t.Helper()
	P := t.TempDir()
	W := filepath.Join(P, ".worktrees", "S383")
	var rows []string
	var routes []clitest.Route
	for _, it := range items {
		rows = append(rows, fmt.Sprintf(`{"id":%q,"title":%q,"status":%q,"has_slice":%t,"depends_on":%s,"fields":{}}`, it.id, it.title, it.status, !it.noSpec, jsonList(it.deps)))
		if it.noSpec || it.id == "S383" {
			continue
		}
		show := clitest.Route{Tool: "slicer", Args: []string{"show", it.id, "--json", "--lean", "--root", W}, Stdout: fmt.Sprintf(`{"id":%q,"title":%q,"status":%q,"paths":%s}`, it.id, it.title, it.status, jsonList(it.files))}
		if it.showFails {
			show.Stdout, show.Exit = "", 1
		}
		routes = append(routes, show)
	}
	body := ""
	if len(why) > 0 {
		body = why[0]
	}
	routes = append(routes, clitest.Route{Tool: "slicer", Args: []string{"show", "S383", "--json", "--lean", "--root", W}, Stdout: fmt.Sprintf(`{"id":"S383","slice":{"sections":[{"heading":"Why","body":%q},{"heading":"Implement","body":"unrelated title must not match"}]}}`, body)})
	list := clitest.Route{Tool: "slicer", Args: []string{"list", "--json", "--lean", "--root", W}, Stdout: "[" + strings.Join(rows, ",") + "]"}
	if listFails {
		list.Stdout, list.Exit = "", 1
	}
	routes = append(routes, list,
		clitest.Route{Tool: "slicer", Args: []string{"goals", "--json", "--lean", "--root", W}, Stdout: directionGoals},
		clitest.Route{Tool: "git", Args: []string{"-C", P, "rev-parse", "--show-prefix"}}, // the project is the repository root (S2076)
		clitest.Route{Tool: "git", Args: []string{"-C", P, "symbolic-ref", "--short", "HEAD"}, Stdout: "main\n"},
		clitest.Route{Tool: "git", Args: []string{"-C", W, "merge-base", "main", "HEAD"}, Stdout: "abc123\n"},
		clitest.Route{Tool: "git", Args: []string{"-C", W, "diff", "--name-only", "-z", "--no-renames", "--no-relative", "abc123"}, Stdout: strings.Join(changed, "\x00") + "\x00"},
		clitest.Route{Tool: "git", Args: []string{"-C", W, "ls-files", "--others", "--exclude-standard", "-z", "--full-name"}},
	)
	fake := clitest.Install(t, routes...)
	e := &Engine{d: Deps{Slicer: slicercli.Client{Bin: fake.Bin("slicer")}, GitBin: fake.Bin("git")}, proj: registry.Project{Path: P}}
	return e, runrec.Record{Item: "S383", Worktree: W}
}

func jsonList(s []string) string {
	if s == nil {
		return "[]"
	}
	b, _ := json.Marshal(s)
	return string(b)
}

func directionFixtureItems() []directionItem {
	return []directionItem{
		{id: "S383", title: "This slice itself", status: "started", files: []string{"internal/engine/brief.go"}},
		{id: "S10", title: "Touch the brief file", status: "open", deps: []string{"S09", "S08"}, files: []string{"internal/engine/brief.go", "docs/x.md"}},
		{id: "S11", title: "Touch the engine directory", status: "started", files: []string{"internal/engine"}},
		{id: "S12", title: "Unrelated tui work", status: "open", files: []string{"internal/tui/model.go"}},
		{id: "S13", title: "Not specified yet", status: "open", noSpec: true},
		{id: "S14", title: "Already done", status: "done", files: []string{"internal/engine/brief.go"}},
		{id: "S15", title: "Already retired", status: "retired", noSpec: true},
		{id: "S16", title: "Files cannot be read", status: "open", showFails: true},
	}
}

// splitDirection cuts a Direction body at the heading of the other open items.
func splitDirection(t *testing.T, body string) (touching, rest string) {
	t.Helper()
	i := strings.Index(body, "Other open items")
	if i < 0 {
		t.Fatalf("no Other open items heading in:\n%s", body)
	}
	return body[:i], body[i:]
}

func TestDirectionDigestNamesOverlappingItems(t *testing.T) {
	e, rec := directionFixture(t, directionFixtureItems(), []string{"internal/engine/brief.go"}, false)
	section := e.directionSection(context.Background(), rec)
	if section.Title != "Direction" {
		t.Fatalf("title %q", section.Title)
	}
	touching, rest := splitDirection(t, section.Body)
	// S10 names the changed file; S11 names its directory.
	for _, want := range []string{"S10", "Touch the brief file", "open", "S09", "S08", "S11", "Touch the engine directory", "started"} {
		if !strings.Contains(touching, want) {
			t.Errorf("touching part lacks %q:\n%s", want, touching)
		}
	}
	for _, id := range []string{"S12", "S13", "S14", "S15", "S16", "S383"} {
		if strings.Contains(touching, id+" ") {
			t.Errorf("touching part names %s:\n%s", id, touching)
		}
	}
	// An item whose Files could not be read is not claimed to overlap, and the
	// digest says so.
	if !strings.Contains(rest, "S16") || !strings.Contains(section.Body, "Files unread for 1 item") {
		t.Errorf("an item with unreadable Files is not reported:\n%s", section.Body)
	}
}

func TestDirectionDigestLikelyDuplicates(t *testing.T) {
	const title = "name -render-fixture and the fixture list in the UI pass brief's CLI text renders section"
	items := []directionItem{
		{id: "S550", title: title, status: "open", noSpec: true},
		{id: "S383", title: "different storage policy", status: "started"},
		{id: "S551", title: title, status: "done"},
		{id: "S552", title: title, status: "retired"},
		{id: "S553", title: "unrelated title must not match", status: "open", noSpec: true},
	}
	for _, tc := range []struct {
		name, why string
		want      bool
	}{
		{"match", "Evidence: S550 \"" + title + "\" duplicates the requested scope. Extra prose does not dilute containment.", true},
		{"below", "fixture unrelated", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e, rec := directionFixture(t, items, nil, false, tc.why)
			body := e.directionSection(context.Background(), rec).Body
			start := strings.Index(body, "Likely duplicates")
			end := strings.Index(body, "Open items that touch")
			if start < 0 || end < start {
				t.Fatalf("missing likely duplicate group:\n%s", body)
			}
			if got := strings.Contains(body[start:end], "- S550 "+title+"\n"); got != tc.want {
				t.Fatalf("likely duplicate S550 = %v, want %v:\n%s", got, tc.want, body)
			}
			if strings.Contains(body[start:end], "S553") || strings.Contains(body, "S383") || strings.Contains(body, "S551") || strings.Contains(body, "S552") {
				t.Fatalf("unmatched or excluded item in duplicate output:\n%s", body)
			}
			if strings.Count(body, "- S550 ") != 1 || !strings.Contains(body, "- S553 unrelated title must not match\n") || !strings.Contains(body, "0 open items left out of 2.") {
				t.Fatalf("items duplicated, lost, or miscounted:\n%s", body)
			}
		})
	}
}

func TestDirectionDigestLikelyDuplicatesMatchByTitle(t *testing.T) {
	items := []directionItem{
		{id: "S383", title: near438, status: "started"},
		{id: "S560", title: near419, status: "open", noSpec: true},
		{id: "S561", title: near423, status: "open", noSpec: true},
		{id: "S562", title: near419, status: "done"},
		{id: "S563", title: near419, status: "retired"},
	}
	e, rec := directionFixture(t, items, nil, false, "unrelated storage policy")
	body := e.directionSection(context.Background(), rec).Body
	start, end := strings.Index(body, "Likely duplicates"), strings.Index(body, "Open items that touch")
	if start < 0 || end < start {
		t.Fatalf("missing duplicate group:\n%s", body)
	}
	if !strings.Contains(body[start:end], "- S560 ") || strings.Count(body, "- S560 ") != 1 || strings.Contains(body[end:], "S560") {
		t.Errorf("S560 must appear once under Likely duplicates:\n%s", body)
	}
	if strings.Contains(body[start:end], "S561") || !strings.Contains(body[strings.Index(body, "Other open items"):], "S561") {
		t.Errorf("unrelated S561 must remain under Other open items:\n%s", body)
	}
	for _, id := range []string{"S383", "S562", "S563"} {
		if strings.Contains(body, id) {
			t.Errorf("excluded %s appears:\n%s", id, body)
		}
	}
	if !strings.Contains(body, "or a title like this slice's") {
		t.Errorf("heading lacks title rule:\n%s", body)
	}
}

func TestDirectionDigestListsTheRestByTitle(t *testing.T) {
	e, rec := directionFixture(t, directionFixtureItems(), []string{"internal/engine/brief.go"}, false)
	section := e.directionSection(context.Background(), rec)
	_, rest := splitDirection(t, section.Body)
	for _, line := range []string{"- S12 Unrelated tui work\n", "- S13 Not specified yet\n"} {
		if !strings.Contains(rest, line) {
			t.Errorf("rest lacks the exact line %q:\n%s", line, rest)
		}
	}
	for _, gone := range []string{"S14", "Already done", "S15", "Already retired"} {
		if strings.Contains(section.Body, gone) {
			t.Errorf("digest holds a done or retired item (%q):\n%s", gone, section.Body)
		}
	}
	// The slice under review is not its own direction.
	if strings.Contains(section.Body, "S383") || strings.Contains(section.Body, "This slice itself") {
		t.Errorf("digest names the slice under review:\n%s", section.Body)
	}
}

func TestDirectionDigestHoldsTheGoals(t *testing.T) {
	e, rec := directionFixture(t, directionFixtureItems(), []string{"internal/engine/brief.go"}, false)
	body := e.directionSection(context.Background(), rec).Body
	for _, title := range []string{"One clear owner for each relay step", "Keep the outer session small", "No unattended runs", "No tracking state of its own"} {
		if !strings.Contains(body, title) {
			t.Errorf("digest lacks goal %q:\n%s", title, body)
		}
	}
}

func TestDirectionDigestIsBounded(t *testing.T) {
	var items []directionItem
	for i := 1; i <= 300; i++ {
		items = append(items, directionItem{id: fmt.Sprintf("S%d", 1000+i), title: fmt.Sprintf("Open item number %d with a title of ordinary length", i), status: "open", noSpec: true})
	}
	e, rec := directionFixture(t, items, []string{"internal/engine/brief.go"}, false)
	body := e.directionSection(context.Background(), rec).Body
	if len(body) >= 8000 {
		t.Fatalf("digest is %d bytes, want under 8000", len(body))
	}
	m := regexp.MustCompile(`(\d+) open items? left out`).FindStringSubmatch(body)
	if m == nil {
		t.Fatalf("no line says how many items were left out:\n%s", body)
	}
	left, _ := strconv.Atoi(m[1])
	listed := strings.Count(body, "\n- S1")
	if left == 0 || listed+left != 300 {
		t.Errorf("%d listed and %d left out, want 300 in all:\n%s", listed, left, body)
	}
}

func TestDirectionDigestFailureKeepsTheOldRead(t *testing.T) {
	e, rec := directionFixture(t, directionFixtureItems(), []string{"internal/engine/brief.go"}, true)
	section := e.directionSection(context.Background(), rec)
	if section.Title != "Direction" {
		t.Fatalf("title %q: the section is not in the brief", section.Title)
	}
	// The failed call's own error text names the command, so look for the
	// instruction, which backticks both commands.
	for _, want := range []string{"run `slicer goals --json --lean` and `slicer list --json --lean`"} {
		if !strings.Contains(section.Body, want) {
			t.Errorf("fallback lacks %q:\n%s", want, section.Body)
		}
	}
	for _, digest := range []string{"One clear owner", "Touch the brief file", "S12"} {
		if strings.Contains(section.Body, digest) {
			t.Errorf("fallback holds digest text %q:\n%s", digest, section.Body)
		}
	}
}

// The reviewer and the architect get the section in a real round; the
// implementer does not (S383, Not in this slice: the gate and implementer briefs).
func TestReviewerAndArchitectBriefsCarryTheDirectionSection(t *testing.T) {
	h := architectHarness(t, func(o *harnessOpts) {
		o.routesFor = func(P, W string) []clitest.Route {
			return []clitest.Route{
				{Tool: "slicer", Args: []string{"goals", "--json", "--lean", "--root", W}, Stdout: directionGoals},
				{Tool: "slicer", Args: []string{"list", "--json", "--lean", "--root", W}, Stdout: `[{"id":"S99","title":"Later work","status":"open","has_slice":false,"fields":{}}]`},
				{Tool: "git", Args: []string{"-C", W, "merge-base", "main", "HEAD"}, Stdout: "abc123\n"},
				{Tool: "git", Args: []string{"-C", W, "diff", "--name-only", "-z", "--no-renames", "--no-relative", "abc123"}, Stdout: "internal/engine/brief.go\x00"},
				{Tool: "git", Args: []string{"-C", W, "ls-files", "--others", "--exclude-standard", "-z", "--full-name"}},
			}
		}
	})
	requireState(t, h.start(), runrec.StateAwaitingApproval)
	seen := map[string]bool{}
	for _, req := range h.runner.requests() {
		carries := strings.Contains(req.Brief, "## Direction\n") && strings.Contains(req.Brief, "No unattended runs") && strings.Contains(req.Brief, "- S99 Later work")
		switch req.Role {
		case RoleReviewer, RoleArchitect:
			seen[req.Role] = true
			if !carries {
				t.Errorf("%s brief lacks the Direction section", req.Role)
			}
		case RoleImplementer:
			if strings.Contains(req.Brief, "## Direction") {
				t.Errorf("%s brief holds a Direction section", req.Role)
			}
		}
	}
	if !seen[RoleReviewer] || !seen[RoleArchitect] {
		t.Fatalf("roles run: %v", h.runner.roles())
	}
}

func TestResumedBriefRepeatsDoneWhen(t *testing.T) {
	in := baseBrief()
	in.Resumed = true
	got, err := BuildBrief(in)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Index(got, "\n## Done when\n") <= strings.Index(got, "\n## Resumed session\n") {
		t.Fatal("Done when missing after Resumed session")
	}
	requireChecklistText(t, in, "First re-run git status and git diff")
}

func TestFinishStepDoneWhen(t *testing.T) {
	in := baseBrief()
	in.Finish = true
	in.Sections = []BriefSection{{Title: "Finish step", Body: "1. `slicer note S04 --text \"outcome\" --render`\n2. `slicer handoff S04 --render --check`"}}
	got := checklist(t, in)
	requireChecklistText(t, in, "slicer note S04", "slicer handoff S04", "in order", "denied", "## Owner needed", "orchestrator", "engine.denials", "not retried")
	if strings.Index(got, "slicer note S04") > strings.Index(got, "slicer handoff S04") {
		t.Fatal("finish commands out of order")
	}
	if strings.Contains(got, "Tests:") {
		t.Fatal("finish checklist requires Tests line")
	}
}

func TestReviewerAndGateDoneWhen(t *testing.T) {
	for _, role := range []string{RoleReviewer, RoleGate} {
		t.Run(role, func(t *testing.T) {
			in := baseBrief()
			in.Role = role
			in.ReadOnly = true
			const evidence = "Socket-bound tests may fail in sandbox; report them as sandbox-limited, not as findings. ork's round check is the evidence: its result and captured log, with the failing lines, are in the Ork round check result section; you need not run go test ./...."
			for _, vendor := range []string{"claude", "codex"} {
				in.Vendor = vendor
				got := checklist(t, in)
				if strings.Count(got, evidence) != 1 {
					t.Errorf("%s checklist must carry round-check evidence line once", vendor)
				}
				if strings.Index(got, evidence) < strings.Index(got, "Run one plain command per call:") {
					t.Errorf("%s evidence line precedes denied-forms instruction", vendor)
				}
			}
			requireChecklistText(t, in, "file:line", "reproduction or a test", "Deviation", "never a [fix]", "Importance", "Urgency", "Effort", "## Owner needed", "may only read")
			if role == RoleReviewer {
				requireChecklistText(t, in, "untagged line under section (C)")
			} else {
				requireChecklistText(t, in, "first line exactly VERDICT: PASS or VERDICT: FAIL", "one evidence line per criterion", "Tests: N passed, M failed", "Deviation for the orchestrator", "no [fix]", "no blocker", "tests green", "docs match")
			}
		})
	}
}

func TestReviewerDoneWhenNamesTheOldAllowlist(t *testing.T) {
	for _, vendor := range []string{"claude", "claude-local"} {
		t.Run(vendor, func(t *testing.T) {
			in := baseBrief()
			in.Role = RoleReviewer
			in.ReadOnly = true
			in.Vendor = vendor
			requireChecklistText(t, in, "- [ ] Your permission allowlist comes from the ork build that started this run, so a permission this slice adds or changes is not in effect for you. If a command is denied, do not retry it another way: report the verbatim command and denial text as one untagged line under section (C) for the orchestrator to run; it is not a [fix] and does not start a fix round.")
			if n := strings.Count(checklist(t, in), "Your permission allowlist comes from"); n != 1 {
				t.Errorf("old-allowlist item appears %d times, want 1", n)
			}
		})
	}
}

func TestReviewerDoneWhenOldAllowlistNoteIsReviewerOnly(t *testing.T) {
	for _, tc := range []struct {
		role   string
		vendor string
	}{
		{RoleGate, "claude"},
		{RoleGate, "claude-local"},
		{RoleImplementer, "claude"},
		{RoleImplementer, "claude-local"},
		{RoleReviewer, "codex"},
		{RoleReviewer, "grok"},
	} {
		t.Run(tc.role+"/"+tc.vendor, func(t *testing.T) {
			in := baseBrief()
			in.Role = RoleReviewer
			in.ReadOnly = true
			in.Vendor = "claude"
			if tc.vendor == "claude-local" {
				in.Vendor = tc.vendor
			}
			// A positive control makes absence meaningful; change only role or vendor.
			requireChecklistText(t, in, "Your permission allowlist comes from")
			in.Role = tc.role
			in.Vendor = tc.vendor
			if strings.Contains(checklist(t, in), "Your permission allowlist comes from") {
				t.Error("old-allowlist item present outside a Claude reviewer brief")
			}
		})
	}
}

func TestBriefNamesAPITests(t *testing.T) {
	for _, tc := range []struct{ name, phrase string }{
		{"TestBriefNamesAPITestsCIPath", "ork api tests --ci-path"},
		{"TestBriefNamesAPITestsSymlinkTMPDIR", "ork api tests --symlink-tmpdir"},
		{"TestBriefNamesAPITestsForCountingRoles", "ork api tests"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			testBriefNamesAPITests(t, tc.phrase)
		})
	}
}

func testBriefNamesAPITests(t *testing.T, phrase string) {
	t.Helper()
	for _, tc := range []struct {
		name, role     string
		lead, readOnly bool
		want           bool
	}{
		{"implementer", RoleImplementer, false, false, true},
		{"lead", RoleImplementer, true, false, true},
		{"part", RolePart, false, false, true},
		{"gate", RoleGate, false, true, true},
		{"reviewer", RoleReviewer, false, true, false},
		{"architect", RoleArchitect, false, true, false},
		{"spec check", RoleSpecCheck, false, true, false},
		{"spec draft", RoleSpecDraft, false, true, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			in := baseBrief()
			in.Role, in.Vendor, in.Lead, in.ReadOnly = tc.role, "claude", tc.lead, tc.readOnly
			got, err := BuildBrief(in)
			if err != nil {
				t.Fatal(err)
			}
			if strings.Contains(got, phrase) != tc.want {
				t.Fatalf("%s brief names %q = %v, want %v", tc.name, phrase, !tc.want, tc.want)
			}
		})
	}
}

func TestBriefNamesAPIRefsForEveryRole(t *testing.T) {
	const phrase = "ork api refs NAME"
	for _, tc := range []struct {
		name, role, vendor    string
		lead, readOnly, carve bool
	}{
		{"implementer", RoleImplementer, "claude", false, false, false},
		{"lead", RoleImplementer, "claude", true, false, false},
		{"part", RolePart, "claude", false, false, false},
		{"reviewer", RoleReviewer, "claude", false, true, false},
		{"gate", RoleGate, "claude", false, true, false},
		{"architect", RoleArchitect, "claude", false, true, false},
		{"ui", RoleUI, "claude", false, true, false},
		{"spec draft", RoleSpecDraft, "claude", false, true, false},
		{"spec check", RoleSpecCheck, "claude", false, true, false},
		{"carve", RoleSpecCheck, "claude", false, true, true},
		{"claude-local implementer", RoleImplementer, "claude-local", false, false, false},
		{"claude-local lead", RoleImplementer, "claude-local", true, false, false},
		{"claude-local part", RolePart, "claude-local", false, false, false},
		{"claude-local reviewer", RoleReviewer, "claude-local", false, true, false},
		{"claude-local gate", RoleGate, "claude-local", false, true, false},
		{"claude-local architect", RoleArchitect, "claude-local", false, true, false},
		{"claude-local ui", RoleUI, "claude-local", false, true, false},
		{"claude-local spec draft", RoleSpecDraft, "claude-local", false, true, false},
		{"claude-local spec check", RoleSpecCheck, "claude-local", false, true, false},
		{"claude-local carve", RoleSpecCheck, "claude-local", false, true, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			in := baseBrief()
			in.Role, in.Vendor, in.Lead, in.ReadOnly, in.Carve = tc.role, tc.vendor, tc.lead, tc.readOnly, tc.carve
			got, err := BuildBrief(in)
			if err != nil {
				t.Fatal(err)
			}
			if strings.Count(got, "\n## Helpers\n") != 1 {
				t.Fatalf("## Helpers count = %d", strings.Count(got, "\n## Helpers\n"))
			}
			body, ok := section(got, "## Helpers")
			if !ok || !strings.Contains(body, phrase) {
				t.Fatalf("helpers section lacks %q\n%s", phrase, body)
			}
		})
	}
}

// TestBriefHelpersSayPhrases checks that every role's Helpers section says
// there is no --root flag, to repeat --match and never to put a pipe in it
// (S1348), and which files ork api outline reads (S1649).
func TestBriefHelpersSayPhrases(t *testing.T) {
	phrases := []struct{ name, phrase string }{
		{"TestBriefHelpersSayNoRoot", "The ork api commands read the current directory, which is the worktree, and take no --root flag, except ork api spec and ork api config: they take --root DIR, the project folder named in the Check folder section when the brief names one; --match works with outline and refs."},
		{"TestBriefHelpersSayNoRoot match help", "`ork api refs NAME --match TEXT` keeps the uses whose enclosing function name contains TEXT."},
		{"TestBriefHelpersSayRepeatMatch", "Repeat --match to keep the items that contain any of the texts. TEXT is plain text, not a pattern: never put `|` in it, because an unquoted `|` is a shell pipe."},
		{"TestBriefHelpersNameOutlineLanguages", "ork api outline reads only Go, C#, JavaScript, Python and Markdown files; for any other file, use Grep and Read in line ranges."},
		{"TestBriefHelpersSaySymHasNoMatch", "`ork api sym NAME PATH...` reads only those files or directories; sym takes no --match."},
	}
	for _, rc := range []struct {
		name, role, vendor string
		lead, readOnly     bool
	}{
		{"cloud implementer", RoleImplementer, "claude", false, false},
		{"lead", RoleImplementer, "claude", true, false},
		{"part", RolePart, "claude", false, false},
		{"reviewer", RoleReviewer, "claude", false, true},
		{"gate", RoleGate, "claude", false, true},
		{"architect", RoleArchitect, "claude", false, true},
		{"ui", RoleUI, "claude", false, true},
		{"claude-local implementer", RoleImplementer, "claude-local", false, false},
		{"spec draft", RoleSpecDraft, "claude", false, true},
		{"spec check", RoleSpecCheck, "claude", false, true},
	} {
		t.Run(rc.name, func(t *testing.T) {
			in := baseBrief()
			in.Role, in.Vendor, in.Lead, in.ReadOnly = rc.role, rc.vendor, rc.lead, rc.readOnly
			got, err := BuildBrief(in)
			if err != nil {
				t.Fatal(err)
			}
			body, _ := section(got, "## Helpers")
			for _, p := range phrases {
				if !strings.Contains(body, p.phrase) {
					t.Errorf("%s: helpers section lacks %q\n%s", p.name, p.phrase, body)
				}
			}
		})
	}
}

// TestLocalBriefSaysHowToRunOrk checks local briefs name the literal ork api
// example and that -C is only for go and git; cloud and temp-start briefs omit it.
func TestLocalBriefSaysHowToRunOrk(t *testing.T) {
	const sentence = "Run ork commands exactly as `ork api outline PATH --match TEXT`: `-C` is only for go and git; ork takes no `-C` and runs in your worktree."
	for _, tc := range []struct {
		name     string
		role     string
		vendor   string
		readOnly bool
		tempDir  string
		allow    []string
		want     int
	}{
		{"claude-local implementer", RoleImplementer, "claude-local", false, "", nil, 1},
		{"claude-local reviewer", RoleReviewer, "claude-local", true, "", nil, 1},
		{"codex-local implementer", RoleImplementer, "codex-local", false, "", nil, 1},
		{"cloud claude implementer", RoleImplementer, "claude", false, "", nil, 0},
		{"codex-local reviewer temp start", RoleReviewer, "codex-local", true, "/tmp/run", nil, 0},
		{"claude-local implementer allowlist denies ork api", RoleImplementer, "claude-local", false, "", []string{"Read", "Grep", "Bash(git diff*)"}, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			in := baseBrief()
			in.Role, in.Vendor, in.ReadOnly, in.Allow = tc.role, tc.vendor, tc.readOnly, tc.allow
			if tc.tempDir != "" {
				in.TempDir = tc.tempDir
			}
			got, err := BuildBrief(in)
			if err != nil {
				t.Fatal(err)
			}
			body, _ := section(got, "## Helpers")
			if n := strings.Count(body, sentence); n != tc.want {
				t.Errorf("Helpers section count of %q = %d, want %d\n%s", sentence, n, tc.want, body)
			}
		})
	}
}

func TestBriefNamesTheHelpersForEveryRole(t *testing.T) {
	const banned = "Never read a whole file over about 150 lines; Grep for the symbol and Read 150 lines around it."
	for _, tc := range []struct {
		name, role, vendor string
		lead, readOnly     bool
		local              bool
	}{
		{"cloud implementer", RoleImplementer, "claude", false, false, false},
		{"lead", RoleImplementer, "claude", true, false, false},
		{"part", RolePart, "claude", false, false, false},
		{"cloud reviewer", RoleReviewer, "claude", false, true, false},
		{"gate", RoleGate, "claude", false, true, false},
		{"architect", RoleArchitect, "claude", false, true, false},
		{"ui", RoleUI, "claude", false, true, false},
		{"claude-local implementer", RoleImplementer, "claude-local", false, false, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			in := baseBrief()
			in.Role, in.Vendor, in.Lead, in.ReadOnly = tc.role, tc.vendor, tc.lead, tc.readOnly
			got, err := BuildBrief(in)
			if err != nil {
				t.Fatal(err)
			}
			if strings.Count(got, "\n## Helpers\n") != 1 {
				t.Fatalf("## Helpers count = %d", strings.Count(got, "\n## Helpers\n"))
			}
			for _, name := range []string{"ork api outline", "ork api sym"} {
				if !strings.Contains(got, name) {
					t.Fatalf("brief lacks %s", name)
				}
			}
			if !tc.local && strings.Contains(got, banned) {
				t.Fatal("cloud brief contains the local read-cap sentence")
			}
		})
	}
}

func TestSpecCheckBriefNamesTheHelpers(t *testing.T) {
	for _, tc := range []struct {
		name, role string
		carve      bool
	}{
		{"spec check", RoleSpecCheck, false},
		{"spec draft", RoleSpecDraft, false},
		{"carve", RoleSpecCheck, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			in := baseBrief()
			in.Role, in.Vendor, in.ReadOnly, in.Carve = tc.role, "claude", true, tc.carve
			got, err := BuildBrief(in)
			if err != nil {
				t.Fatal(err)
			}
			if strings.Count(got, "\n## Helpers\n") != 1 {
				t.Fatalf("## Helpers count = %d", strings.Count(got, "\n## Helpers\n"))
			}
			for _, name := range []string{"ork api outline", "ork api sym"} {
				if !strings.Contains(got, name) {
					t.Fatalf("brief lacks %s", name)
				}
			}
		})
	}
}

const resolveGoFixture = "package p\n" +
	"\n" +
	"// F is a function.\n" +
	"func F() {\n" +
	"}\n" +
	"\n" +
	"func G() {\n" +
	"}\n"

func filesResolutionInput(t *testing.T) BriefInput {
	t.Helper()
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "p.go"), []byte(resolveGoFixture), 0o644); err != nil {
		t.Fatal(err)
	}
	raw, err := json.Marshal(map[string]any{
		"id": "S1",
		"slice": map[string]any{
			"sections": []map[string]string{
				{"heading": "Files", "body": "- `p.go:4-5`\n"},
			},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	in := baseBrief()
	in.SliceID = "S1"
	in.Worktree = root
	in.SliceJSON = string(raw)
	return in
}

func TestFilesResolutionInWorkerBriefs(t *testing.T) {
	const want = "S1\n" +
		"p.go  8 lines\n" +
		"  4-5  func  F  3-5\n"
	cases := []struct {
		name string
		set  func(*BriefInput)
	}{
		{"cloud implementer", func(in *BriefInput) { in.Vendor = "claude" }},
		{"lead", func(in *BriefInput) { in.Vendor = "claude"; in.Lead = true }},
		{"part", func(in *BriefInput) { in.Role = RolePart; in.Vendor = "claude" }},
		{"claude-local implementer", func(in *BriefInput) {
			in.Vendor = "claude-local"
			in.ProgressFile = "/state/runs/r1/tmp/progress-implementer.md"
			in.Allow = []string{"Read", "Edit", "Write", "Bash(go test*)"}
		}},
		{"finish implementer", func(in *BriefInput) { in.Vendor = "claude"; in.Finish = true }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			in := filesResolutionInput(t)
			tc.set(&in)
			got, err := BuildBrief(in)
			if err != nil {
				t.Fatal(err)
			}
			if strings.Count(got, "\n## Files resolution\n") != 1 {
				t.Fatalf("## Files resolution count = %d", strings.Count(got, "\n## Files resolution\n"))
			}
			body, ok := section(got, "## Files resolution")
			if !ok {
				t.Fatal("no Files resolution section")
			}
			if strings.TrimSpace(body) != strings.TrimSpace(want) || !strings.Contains(body, "func  F") {
				t.Fatalf("body\n%s\nwant\n%s", body, want)
			}
		})
	}
}

func TestFilesAnchorsMovedInWorkerBriefs(t *testing.T) {
	const line = "- `p.go:3` is now `p.go:9` (moved down 6 lines since the Files section was written)."
	const sentence = "These Files anchors were written before later commits moved or changed their lines; the current range comes from git diff since the slice's Files section was written. Use the current range, and re-read a changed range before you edit it."
	for _, tc := range []struct {
		name, role               string
		lead, carve, empty, want bool
	}{
		{"implementer", RoleImplementer, false, false, false, true}, {"lead", RoleImplementer, true, false, false, true}, {"part", RolePart, false, false, false, true},
		{"reviewer", RoleReviewer, false, false, false, false}, {"gate", RoleGate, false, false, false, false}, {"spec-check", RoleSpecCheck, false, false, false, false}, {"carve", RoleSpecCheck, false, true, false, false}, {"empty", RoleImplementer, false, false, true, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			in := filesResolutionInput(t)
			in.Role = tc.role
			in.Lead = tc.lead
			in.Carve = tc.carve
			if !tc.empty {
				in.AnchorDrift = []string{line}
			}
			got, err := BuildBrief(in)
			if err != nil {
				t.Fatal(err)
			}
			body, has := section(got, "## Files anchors moved")
			if has != tc.want {
				t.Fatalf("drift section present=%v; want %v", has, tc.want)
			}
			if tc.want {
				if strings.Count(got, "\n## Files anchors moved\n") != 1 || strings.TrimSpace(body) != line+"\n\n"+sentence {
					t.Fatalf("drift body = %q", body)
				}
				_, after, _ := strings.Cut(got, "\n## Files resolution\n")
				_, next, _ := strings.Cut(after, "\n## ")
				if !strings.HasPrefix(next, "Files anchors moved\n") {
					t.Fatalf("drift section does not follow Files resolution: %s", after)
				}
			}
		})
	}
}

func TestFilesResolutionAbsentFromOtherBriefs(t *testing.T) {
	worker := filesResolutionInput(t)
	worker.Vendor = "claude"
	got, err := BuildBrief(worker)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := section(got, "## Files resolution"); !ok {
		t.Fatal("implementer brief has no Files resolution section")
	}
	cases := []struct {
		name  string
		role  string
		carve bool
	}{
		{"reviewer", RoleReviewer, false},
		{"gate", RoleGate, false},
		{"architect", RoleArchitect, false},
		{"ui", RoleUI, false},
		{"spec-check", RoleSpecCheck, false},
		{"spec-draft", RoleSpecDraft, false},
		{"carve", RoleSpecCheck, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			in := filesResolutionInput(t)
			in.Role = tc.role
			in.Vendor = "claude"
			in.ReadOnly = true
			in.Carve = tc.carve
			got, err := BuildBrief(in)
			if err != nil {
				t.Fatal(err)
			}
			if _, ok := section(got, "## Files resolution"); ok {
				t.Fatal("Files resolution section is present")
			}
			if strings.Contains(got, "func  F") {
				t.Fatal("brief contains the resolved symbol")
			}
		})
	}
}

// implementAnchorsInput is filesResolutionInput with an Implement section
// added to the slice JSON (S924).
func implementAnchorsInput(t *testing.T, implement string) BriefInput {
	t.Helper()
	in := filesResolutionInput(t)
	raw, err := json.Marshal(map[string]any{
		"id": "S1",
		"slice": map[string]any{
			"sections": []map[string]string{
				{"heading": "Files", "body": "- `p.go:4-5`\n"},
				{"heading": "Implement", "body": implement},
			},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	in.SliceJSON = string(raw)
	return in
}

const staleImplement = "1. In `p.go:7`, replace `func F() {` with `func F(x int) {`.\n"

func TestImplementAnchorsInReviewerBrief(t *testing.T) {
	for _, role := range []string{RoleImplementer, RolePart, RoleReviewer, RoleGate, RoleUI, RoleArchitect, RoleSpecCheck} {
		for _, carve := range []bool{false, true} {
			if carve && role != RoleSpecCheck {
				continue
			}
			t.Run(fmt.Sprintf("%s/carve=%t", role, carve), func(t *testing.T) {
				in := filesResolutionInput(t)
				raw, err := json.Marshal(map[string]any{"slice": map[string]any{"sections": []map[string]string{
					{"heading": "Files", "body": "- `p.go:7-8` (`G`)"},
					{"heading": "Implement", "body": "1. Change `G` (`p.go:3-5`)."},
				}}})
				if err != nil {
					t.Fatal(err)
				}
				in.SliceJSON, in.Role, in.Carve = string(raw), role, carve
				in.ReadOnly = role != RoleImplementer && role != RolePart
				got, err := BuildBrief(in)
				if err != nil {
					t.Fatal(err)
				}
				want := !carve && (role == RoleImplementer || role == RolePart || role == RoleReviewer || role == RoleGate)
				n := 0
				if want {
					n = 1
				}
				if count := strings.Count(got, "\n## Implement anchors\n"); count != n {
					t.Fatalf("Implement anchors count = %d, want %d", count, n)
				}
				body, _ := section(got, "## Implement anchors")
				if want && !strings.Contains(body, "- Implement cites `p.go:3-5` for `G`; the Files line has `p.go:7-8`.") {
					t.Fatalf("missing mismatch: %s", body)
				}
				if want && (role == RoleReviewer || role == RoleGate) {
					if strings.Contains(got, "\n## Files resolution\n") {
						t.Fatal("read-only brief has Files resolution")
					}
					if !strings.Contains(body, "An Implement anchor that disagrees with its Files line was likely not re-anchored with it; check the step against the Files range.") {
						t.Fatalf("missing reviewer advice: %s", body)
					}
				}
			})
		}
	}
}

func TestImplementAnchorsInWorkerBriefs(t *testing.T) {
	cases := []struct {
		name string
		set  func(*BriefInput)
	}{
		{"cloud implementer", func(in *BriefInput) { in.Vendor = "claude" }},
		{"part", func(in *BriefInput) { in.Role = RolePart; in.Vendor = "claude" }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			in := implementAnchorsInput(t, staleImplement)
			tc.set(&in)
			got, err := BuildBrief(in)
			if err != nil {
				t.Fatal(err)
			}
			if n := strings.Count(got, "\n## Implement anchors\n"); n != 1 {
				t.Fatalf("## Implement anchors count = %d", n)
			}
			// The heading after Files resolution, read line by line.
			next, seen := "", false
			for _, line := range strings.Split(got, "\n") {
				if line == "## Files resolution" {
					seen = true
				} else if seen && strings.HasPrefix(line, "## ") {
					next = line
					break
				}
			}
			if !seen {
				t.Fatal("no Files resolution section")
			}
			if next != "## Implement anchors" {
				t.Fatalf("heading after Files resolution = %q", next)
			}
			body, _ := section(got, "## Implement anchors")
			if !strings.Contains(body, "- `p.go:7` does not hold `func F() {`; it is at line 4.") {
				t.Fatalf("body has no finding\n%s", body)
			}
			if !strings.Contains(body, "Re-anchor each of these steps from the line given before you edit.") {
				t.Fatalf("body has no instruction\n%s", body)
			}
		})
	}
}

func TestImplementAnchorsAbsentWhenAnchorsHold(t *testing.T) {
	in := implementAnchorsInput(t, "1. In `p.go:4`, replace `func F() {` with `x`.\n")
	in.Vendor = "claude"
	got, err := BuildBrief(in)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := section(got, "## Files resolution"); !ok {
		t.Fatal("no Files resolution section")
	}
	if _, ok := section(got, "## Implement anchors"); ok {
		t.Fatal("Implement anchors section is present")
	}
}

func TestImplementAnchorsAbsentFromReadOnlyBriefs(t *testing.T) {
	cases := []struct {
		name  string
		role  string
		carve bool
	}{
		{"architect", RoleArchitect, false},
		{"ui", RoleUI, false},
		{"spec-check", RoleSpecCheck, false},
		{"carve", RoleSpecCheck, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			in := implementAnchorsInput(t, staleImplement)
			in.Role = tc.role
			in.Vendor = "claude"
			in.ReadOnly = true
			in.Carve = tc.carve
			got, err := BuildBrief(in)
			if err != nil {
				t.Fatal(err)
			}
			if _, ok := section(got, "## Implement anchors"); ok {
				t.Fatal("Implement anchors section is present")
			}
		})
	}
}

func TestFilesResolutionKeepsParseError(t *testing.T) {
	root := t.TempDir()
	const src = "package p\n\nfunc Ok() {}\n\nfunc Bad( {\n}\n"
	if err := os.WriteFile(filepath.Join(root, "bad.go"), []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	raw, err := json.Marshal(map[string]any{
		"id": "S1",
		"slice": map[string]any{
			"sections": []map[string]string{
				{"heading": "Files", "body": "- `bad.go:3`\n"},
			},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	in := baseBrief()
	in.SliceID = "S1"
	in.Worktree = root
	in.SliceJSON = string(raw)
	in.Vendor = "claude"
	got, err := BuildBrief(in)
	if err != nil {
		t.Fatal(err)
	}
	body, ok := section(got, "## Files resolution")
	if !ok {
		t.Fatal("no Files resolution section")
	}
	if !strings.Contains(body, "func  Ok") || strings.Contains(body, "func  Bad") {
		t.Fatalf("body\n%s", body)
	}
}

func TestSpecDraftAndSpecCheckBriefsNameTheSpecCommand(t *testing.T) {
	for _, tc := range []struct {
		name, role  string
		carve, want bool
	}{
		{"spec draft", RoleSpecDraft, false, true},
		{"spec check", RoleSpecCheck, false, true},
		{"implementer", RoleImplementer, false, false},
		{"carve", RoleSpecCheck, true, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			in := baseBrief()
			in.Role, in.Vendor, in.ReadOnly, in.Carve = tc.role, "claude", tc.role != RoleImplementer, tc.carve
			got, err := BuildBrief(in)
			if err != nil {
				t.Fatal(err)
			}
			has := strings.Contains(got, "ork api spec ID")
			if has != tc.want {
				t.Fatalf("ork api spec ID present = %v, want %v", has, tc.want)
			}
			for _, sentence := range []string{"no 150-line cap", "does not need the daemon"} {
				if strings.Contains(got, sentence) != tc.want {
					t.Fatalf("%q present = %v, want %v", sentence, !tc.want, tc.want)
				}
			}
		})
	}
}

func TestBriefChangedHelpersForReviewRoles(t *testing.T) {
	for _, role := range []string{RoleReviewer, RoleGate, RoleArchitect} {
		in := baseBrief()
		in.Role = role
		in.ReadOnly = true
		in.Vendor = "claude"
		got, err := BuildBrief(in)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(got, "ork api changed") {
			t.Fatalf("%s brief lacks ork api changed", role)
		}
		if !strings.Contains(got, "at most 150 lines and needs no daemon") {
			t.Fatalf("%s brief lacks the changed helper bound", role)
		}
	}
	for _, role := range []string{RoleImplementer, RoleUI, RoleSpecDraft, RoleSpecCheck} {
		in := baseBrief()
		in.Role = role
		in.Vendor = "claude"
		in.ReadOnly = role != RoleImplementer
		got, err := BuildBrief(in)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(got, "ork api changed") {
			t.Fatalf("%s brief names ork api changed", role)
		}
	}
}

// TestBriefMovedHelperForReviewAndGate covers S1803 adj 1195: only the
// reviewer and gate briefs name ork api moved.
func TestBriefMovedHelperForReviewAndGate(t *testing.T) {
	for _, role := range []string{RoleReviewer, RoleGate} {
		in := baseBrief()
		in.Role = role
		in.ReadOnly = true
		in.Vendor = "claude"
		got, err := BuildBrief(in)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(got, "ork api moved") {
			t.Fatalf("%s brief lacks ork api moved", role)
		}
	}
	for _, role := range []string{RoleArchitect, RoleImplementer, RoleUI, RoleSpecDraft, RoleSpecCheck} {
		in := baseBrief()
		in.Role = role
		in.Vendor = "claude"
		in.ReadOnly = role != RoleImplementer
		got, err := BuildBrief(in)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(got, "ork api moved") {
			t.Fatalf("%s brief names ork api moved", role)
		}
	}
}

func TestReviewerBriefNamesAPIChanged(t *testing.T) {
	h := newHarness(t)
	requireState(t, h.start(), runrec.StateAwaitingApproval)
	var brief string
	for _, req := range h.runner.requests() {
		if req.Role == RoleReviewer {
			brief = req.Brief
		}
	}
	if brief == "" {
		t.Fatal("the harness started no reviewer")
	}
	const want = "Run `ork api changed` before `git diff` or `git show`"
	if !strings.Contains(brief, want) {
		t.Fatalf("reviewer brief lacks %q", want)
	}
	const old = "Use `git status` and `git diff`"
	if strings.Contains(brief, old) {
		t.Fatalf("reviewer brief still says %q", old)
	}
}

func TestGateBriefChecklistNamesTheRelianceLine(t *testing.T) {
	in := baseBrief()
	in.Role = RoleGate
	for name, text := range map[string]string{"checklist": checklist(t, in), "criteria": gateCriteria} {
		for _, want := range []string{"Tests: N passed, M failed", "Tests: relied on ork round results", "ran no tests"} {
			t.Run(name+want, func(t *testing.T) {
				if !strings.Contains(text, want) {
					t.Fatalf("%s lacks %q", name, want)
				}
			})
		}
	}
}

// notCoveredSliceJSON is slice JSON whose optional Not covered section holds
// body (S1403, adj 1005).
func notCoveredSliceJSON(t *testing.T, body string) string {
	t.Helper()
	raw, err := json.Marshal(map[string]any{"slice": map[string]any{
		"sections": []map[string]string{{"heading": "Not covered", "body": body}},
	}})
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

const notCoveredBody = "- `sed -ni 's/a/b/' FILE`: deny\n- `cmd >| FILE`: deny"

func TestReviewerAndGateChecklistProbeNotCoveredForms(t *testing.T) {
	for _, role := range []string{RoleReviewer, RoleGate} {
		t.Run(role, func(t *testing.T) {
			in := baseBrief()
			in.Role = role
			in.SliceJSON = notCoveredSliceJSON(t, notCoveredBody)
			got := checklist(t, in)
			for _, want := range []string{
				"- [ ] Probe: `sed -ni 's/a/b/' FILE`: deny; it is judged as the spec says (a test or a stated reason).",
				"- [ ] Probe: `cmd >| FILE`: deny; it is judged as the spec says (a test or a stated reason).",
			} {
				if !strings.Contains(got, want+"\n") && !strings.HasSuffix(got, want) {
					t.Fatalf("%s checklist lacks row %q:\n%s", role, want, got)
				}
			}
		})
	}
}

// ork:passes-on-base
func TestNotCoveredProbeRowsOnlyForReviewerAndGate(t *testing.T) {
	cases := map[string]BriefInput{}
	for _, role := range []string{RoleImplementer, RoleArchitect} {
		in := baseBrief()
		in.Role = role
		in.SliceJSON = notCoveredSliceJSON(t, notCoveredBody)
		cases[role] = in
	}
	missing := baseBrief()
	missing.Role = RoleReviewer
	cases["reviewer without the section"] = missing
	empty := baseBrief()
	empty.Role = RoleReviewer
	empty.SliceJSON = notCoveredSliceJSON(t, "  \n")
	cases["reviewer with an empty section"] = empty
	for name, in := range cases {
		t.Run(name, func(t *testing.T) {
			if got := checklist(t, in); strings.Contains(got, "Probe:") {
				t.Fatalf("%s checklist has a Probe row:\n%s", name, got)
			}
		})
	}
}

const testRefsDir = "/state/t/0123456789abcdef/refs"

// refsBriefInputs are the briefs that name the run's reference copies
// (S1223, adj 959): implementer (cloud, claude-local and the lead), reviewer
// and architect.
func refsBriefInputs() map[string]BriefInput {
	out := map[string]BriefInput{}
	impl := baseBrief()
	out["implementer"] = impl
	local := baseBrief()
	local.Vendor = "claude-local"
	local.ProgressFile = "/state/runs/r1/tmp/progress-implementer.md"
	local.Allow = []string{"Read", "Edit", "Write", "Bash(go test*)"}
	out["local implementer"] = local
	lead := baseBrief()
	lead.Lead = true
	out["lead"] = lead
	for _, role := range []string{RoleReviewer, RoleArchitect} {
		in := baseBrief()
		in.Role = role
		in.ReadOnly = true
		in.Vendor = "claude"
		in.ReportPath = "/state/runs/r1/" + role + "-1.md"
		out[role] = in
	}
	return out
}

// briefSection returns the body of a brief's ## section, up to the next one.
func briefSection(brief, title string) (string, bool) {
	_, body, ok := strings.Cut(brief, "## "+title+"\n")
	if !ok {
		return "", false
	}
	body, _, _ = strings.Cut(body, "\n## ")
	return body, true
}

const refsLimitWords = "You may also read, but not change, the run's reference copies in"

func TestBriefNamesReferenceCopies(t *testing.T) {
	files := []string{"python-ref/src/slicer/cli_parser.py", "python-ref/src/slicer/ids.py"}
	for name, in := range refsBriefInputs() {
		t.Run(name, func(t *testing.T) {
			in.RefsDir = testRefsDir
			in.RefFiles = files
			got, err := BuildBrief(in)
			if err != nil {
				t.Fatal(err)
			}
			limit, ok := briefSection(got, "Workspace limit")
			if !ok {
				t.Fatal("no Workspace limit section")
			}
			if !strings.Contains(limit, refsLimitWords+" `"+testRefsDir+"`.") {
				t.Fatalf("Workspace limit does not name the refs dir as a read-only exception:\n%s", limit)
			}
			refs, ok := briefSection(got, "Reference copies")
			if !ok {
				t.Fatal("no Reference copies section")
			}
			if !strings.Contains(got, "\n\n## Reference copies\n") || strings.Index(got, "## Reference copies") < strings.Index(got, "## Workspace limit") {
				t.Fatal("Reference copies section is not after the Workspace limit")
			}
			if after, _, _ := strings.Cut(got[strings.Index(got, "## Workspace limit"):], "## Reference copies"); strings.Count(after, "\n## ") != 0 {
				t.Fatalf("a section sits between the Workspace limit and Reference copies:\n%s", after)
			}
			for _, want := range []string{"`" + testRefsDir + "`", "adj 959", "Do not read the original files in sibling repositories", "Do not copy them into the worktree", "ork api outline, sym and refs", "adj 988", "they print the absolute path of each file there (adj 1023)"} {
				if !strings.Contains(refs, want) {
					t.Fatalf("Reference copies lacks %q:\n%s", want, refs)
				}
			}
			for _, f := range files {
				if !strings.Contains(refs, "\n- "+testRefsDir+"/"+f+"\n") {
					t.Fatalf("Reference copies does not list %s:\n%s", f, refs)
				}
			}
		})
	}
	t.Run("at most 60 files", func(t *testing.T) {
		in := baseBrief()
		in.RefsDir = testRefsDir
		for i := range 63 {
			in.RefFiles = append(in.RefFiles, fmt.Sprintf("ref/f%02d.py", i))
		}
		got, err := BuildBrief(in)
		if err != nil {
			t.Fatal(err)
		}
		refs, _ := briefSection(got, "Reference copies")
		if n := strings.Count(refs, "\n- "+testRefsDir+"/ref/"); n != 60 {
			t.Fatalf("listed %d files, want 60:\n%s", n, refs)
		}
		if !strings.Contains(refs, "ref/f59.py\n") || strings.Contains(refs, "ref/f60.py") {
			t.Fatal("the list does not stop after the first 60 files")
		}
		if !strings.Contains(refs, "\n- ... and 3 more\n") {
			t.Fatalf("no overflow line:\n%s", refs)
		}
	})
}

// Only the reviewer's Reference copies section says it may cmp or diff a
// reference copy with a worktree file, after the Read sentence (S1243).
func TestBriefLetsReviewerCompareReferenceCopies(t *testing.T) {
	const sentence = "You may compare a reference copy with a worktree file byte for byte with cmp or diff, the reference copy first and the worktree file second, both as absolute paths."
	for name, in := range refsBriefInputs() {
		t.Run(name, func(t *testing.T) {
			in.RefsDir = testRefsDir
			in.RefFiles = []string{"python-ref/ids.py"}
			got, err := BuildBrief(in)
			if err != nil {
				t.Fatal(err)
			}
			refs, ok := briefSection(got, "Reference copies")
			if !ok {
				t.Fatal("no Reference copies section")
			}
			if has := strings.Contains(refs, sentence); has != (in.Role == RoleReviewer) {
				t.Fatalf("Reference copies has the cmp or diff sentence = %v, want %v:\n%s", has, in.Role == RoleReviewer, refs)
			}
			if in.Role == RoleReviewer && strings.Index(refs, sentence) < strings.Index(refs, "(adj 1023).") {
				t.Fatalf("the cmp or diff sentence sits before the Read sentence:\n%s", refs)
			}
		})
	}
}

// With no refs dir, and on every other role's brief, nothing names the
// reference copies (S1223). It asserts that something does not happen.
// ork:passes-on-base
func TestBriefOmitsReferenceCopiesWhenNoneStaged(t *testing.T) {
	check := func(t *testing.T, in BriefInput) {
		t.Helper()
		got, err := BuildBrief(in)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(got, "## Reference copies") || strings.Contains(got, refsLimitWords) || strings.Contains(got, testRefsDir) {
			t.Fatal("brief names reference copies")
		}
	}
	for name, in := range refsBriefInputs() {
		t.Run(name, func(t *testing.T) {
			in.RefFiles = []string{"python-ref/ids.py"}
			check(t, in)
		})
	}
	for _, role := range []string{RoleGate, RoleUI, RoleSpecCheck, RoleSpecDraft} {
		t.Run(role+" with RefsDir set", func(t *testing.T) {
			in := baseBrief()
			in.Role = role
			in.ReadOnly = true
			in.Vendor = "claude"
			in.RefsDir = testRefsDir
			in.RefFiles = []string{"python-ref/ids.py"}
			check(t, in)
		})
	}
}

// handoffStatus is the worktree's `git status --porcelain` in the S1244 tests:
// one changed and one untracked file.
const handoffStatus = " M internal/engine/engine.go\n?? internal/tui/card.go\n"

// withHandoffStatus answers `git status --porcelain` with handoffStatus.
func withHandoffStatus(o *harnessOpts) {
	prev := o.routesFor
	o.routesFor = func(P, W string) []clitest.Route {
		var routes []clitest.Route
		if prev != nil {
			routes = prev(P, W)
		}
		return append(routes, clitest.Route{Tool: "git", Args: []string{"-C", W, "status", "--porcelain"}, Stdout: handoffStatus})
	}
}

// S1244 (adj 960): a claude-local fix round starts fresh with the handoff and
// the open findings, not the earlier reports.
func TestLocalFixBriefCarriesTheHandoff(t *testing.T) {
	h := newHarness(t, withDiff, withHandoffStatus)
	h.cfg.Lineup[RoleImplementer] = []runrec.LineupEntry{{Vendor: "claude-local", Model: "local"}}
	h.runner.script = func(req Request, n int) (Result, error) {
		if req.Role == RoleReviewer {
			return Result{Exit: ExitOK, Session: "sess-reviewer", Report: findingsReview("1. engine.go:42 drops the error.")}, nil
		}
		return Result{}, nil
	}
	requireState(t, h.start(), runrec.StateAwaitingApproval)
	fix := secondImplementerRequest(t, h)
	handoff, ok := briefSection(fix.Brief, "Handoff")
	if !ok {
		t.Fatalf("fix brief has no Handoff section:\n%s", fix.Brief)
	}
	if fix.ProgressFile == "" {
		t.Fatal("the local fix round has no progress file")
	}
	for _, want := range []string{"Slice: S04\n", strings.TrimRight(stat, "\n"), " M internal/engine/engine.go", "?? internal/tui/card.go", "Progress note: " + fix.ProgressFile + " (read it first)"} {
		if !strings.Contains(handoff, want) {
			t.Errorf("handoff lacks %q:\n%s", want, handoff)
		}
	}
	// The reviewer's report inside the section has its own ## headings.
	_, findings, ok := strings.Cut(fix.Brief, "## Review findings\n")
	if !ok || !strings.Contains(findings, "engine.go:42 drops the error.") {
		t.Errorf("fix brief lost the review findings:\n%s", fix.Brief)
	}
	for _, unwanted := range []string{"## Earlier reports", "## Resumed session"} {
		if strings.Contains(fix.Brief, unwanted) {
			t.Errorf("local fix brief has %q", unwanted)
		}
	}
	slice, hand, review := strings.Index(fix.Brief, "## Slice\n"), strings.Index(fix.Brief, "## Handoff\n"), strings.Index(fix.Brief, "## Review findings\n")
	if !(slice < hand && hand < review) {
		t.Errorf("Handoff at %d, want after the slice (%d) and before the round sections (%d)", hand, slice, review)
	}
}

// S1634 (adj 1095): a codex-local fix round starts fresh with the handoff and
// the open findings, not the earlier reports. It has no progress note.
func TestCodexLocalFixBriefCarriesTheHandoff(t *testing.T) {
	h := newHarness(t, withDiff, withHandoffStatus)
	h.cfg.Lineup[RoleImplementer] = []runrec.LineupEntry{{Vendor: "codex-local", Model: "qwen"}}
	h.runner.script = func(req Request, n int) (Result, error) {
		if req.Role == RoleReviewer {
			return Result{Exit: ExitOK, Session: "sess-reviewer", Report: findingsReview("1. engine.go:42 drops the error.")}, nil
		}
		return Result{}, nil
	}
	requireState(t, h.start(), runrec.StateAwaitingApproval)
	fix := secondImplementerRequest(t, h)
	handoff, ok := briefSection(fix.Brief, "Handoff")
	if !ok {
		t.Fatalf("fix brief has no Handoff section:\n%s", fix.Brief)
	}
	for _, want := range []string{"Slice: S04\n", strings.TrimRight(stat, "\n"), " M internal/engine/engine.go", "?? internal/tui/card.go"} {
		if !strings.Contains(handoff, want) {
			t.Errorf("handoff lacks %q:\n%s", want, handoff)
		}
	}
	if strings.Contains(handoff, "Progress note") {
		t.Errorf("codex-local handoff names a progress note:\n%s", handoff)
	}
	if !strings.Contains(fix.Brief, "engine.go:42 drops the error.") {
		t.Errorf("fix brief lost the review findings:\n%s", fix.Brief)
	}
	for _, unwanted := range []string{"## Earlier reports", "## Resumed session"} {
		if strings.Contains(fix.Brief, unwanted) {
			t.Errorf("local fix brief has %q", unwanted)
		}
	}
}

// S1244 step 2: the handoff reads the worktree once: one `git diff --stat
// HEAD` (also the S841 baseline) and one `git status --porcelain`.
func TestLocalHandoffReadsTheWorktreeOnce(t *testing.T) {
	h := newHarness(t, withHandoffStatus)
	h.cfg.Lineup[RoleImplementer] = []runrec.LineupEntry{{Vendor: "claude-local", Model: "local"}}
	h.runner.script = func(req Request, n int) (Result, error) {
		res := defaultResult(req)
		res.Report = strings.Replace(implReport, "none", retryQuestion, 1)
		return res, nil
	}
	requireState(t, h.start(), runrec.StatePaused)
	if n := len(shapeRequests(h, RoleImplementer)); n != 1 {
		t.Fatalf("implementer calls = %d, want 1", n)
	}
	exact := func(args ...string) int {
		n := 0
		for _, c := range h.calls("git", args...) {
			if len(c) == len(args) {
				n++
			}
		}
		return n
	}
	if stat, status := exact("-C", h.W, "diff", "--stat", "HEAD"), exact("-C", h.W, "status", "--porcelain"); stat != 1 || status != 1 {
		t.Errorf("git diff --stat HEAD read %d times, git status --porcelain %d times; want 1 and 1", stat, status)
	}
}

// S1244: a claude-local part also gets the handoff.
func TestLocalPartBriefCarriesTheHandoff(t *testing.T) {
	h, _ := splitHarness(t, "M", []string{partOne})
	h.cfg.Lineup[RolePart] = []runrec.LineupEntry{{Vendor: "claude-local", Model: "local"}}
	requireState(t, h.start(), runrec.StateAwaitingApproval)
	parts := requestsOf(h, RolePart)
	if len(parts) == 0 {
		t.Fatalf("roles %v, want a part", h.runner.roles())
	}
	handoff, ok := briefSection(parts[0].Brief, "Handoff")
	if !ok || !strings.Contains(handoff, "Slice: S04\n") || !strings.Contains(handoff, "Progress note: "+parts[0].ProgressFile+" (read it first)") {
		t.Fatalf("local part brief lacks the handoff:\n%s", parts[0].Brief)
	}
	// S1454: the part's Your part section points to Earlier reports, which the
	// Handoff replaces, so the heading stays and says why.
	if s, ok := section(parts[0].Brief, "## Earlier reports"); !ok || !strings.Contains(s, "None are in this brief: this round starts from the Handoff section instead.") {
		t.Fatalf("local part brief lacks the Earlier reports sentence:\n%s", parts[0].Brief)
	}
}

// S1454: a round section that points to Earlier reports keeps the heading and
// says why none are in the brief, when there are none.
func TestBuildBriefSaysWhyEarlierReportsAreMissing(t *testing.T) {
	const (
		resumed = "None are in this brief: ork resumed your earlier session and does not repeat them. Reports written since your last round are not here either."
		handoff = "None are in this brief: this round starts from the Handoff section instead."
		none    = "None are in this brief: ork has no earlier report to include."
	)
	cites := []BriefSection{{Title: "Review", Body: "The implementer's report is under Earlier reports.", CitesEarlier: true}}
	for _, tc := range []struct {
		name    string
		in      func(BriefInput) BriefInput
		heading bool
		want    string
	}{
		{"resumed", func(in BriefInput) BriefInput { in.Resumed = true; return in }, true, resumed},
		{"handoff", func(in BriefInput) BriefInput { in.Handoff = &Handoff{}; return in }, true, handoff},
		{"neither", func(in BriefInput) BriefInput { return in }, true, none},
		{"one report", func(in BriefInput) BriefInput {
			in.Earlier = []EarlierReport{{Name: "implementer-1", Text: "Done."}}
			return in
		}, true, ""},
		{"not cited", func(in BriefInput) BriefInput { return in }, false, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			in := tc.in(baseBrief())
			if tc.heading {
				in.Sections = cites
			}
			got, err := BuildBrief(in)
			if err != nil {
				t.Fatal(err)
			}
			s, ok := section(got, "## Earlier reports")
			if ok != tc.heading {
				t.Fatalf("Earlier reports heading present %v, want %v:\n%s", ok, tc.heading, got)
			}
			if tc.want != "" && !strings.Contains(s, tc.want) {
				t.Errorf("Earlier reports section lacks %q:\n%s", tc.want, s)
			}
			if len(in.Earlier) > 0 {
				if !strings.Contains(s, "### implementer-1\n\nDone.") {
					t.Errorf("Earlier reports section does not list the report:\n%s", s)
				}
				for _, sentence := range []string{resumed, handoff, none} {
					if strings.Contains(got, sentence) {
						t.Errorf("brief with a report has the sentence %q", sentence)
					}
				}
			}
		})
	}
}

// S1455: a brief that holds no implementer report says so in its round
// sections instead of pointing to Earlier reports. A brief that holds the
// report keeps the pointer.
func TestBuildBriefSaysWhenNoImplementerReport(t *testing.T) {
	const (
		reviewLead = "Review the slice's diff in the worktree. You may not change the tree. "
		uiLead     = "The slice touches the UI. Check the screens the diff adds or changes. "
		archLead   = "Review the slice's diff after accepted reviewer findings have been addressed. You are read-only. "
		implPtr    = "The implementer's report is under Earlier reports."
		archBody   = archLead + "The implementer and reviewer reports are under Earlier reports. For each reviewer finding under Earlier reports, report whether it was fixed."
		noImpl     = "This brief holds no implementer report."
	)
	part := runrec.Part{ID: "P1", Files: []string{"internal/engine/a.go"}, Tests: []string{"TestA"}}
	reviewer := []EarlierReport{{Name: "reviewer-1", Text: "Done."}}
	implementer := []EarlierReport{{Name: "implementer-1", Text: "Done."}}
	for _, tc := range []struct {
		name     string
		sections []BriefSection
		earlier  []EarlierReport
		resumed  bool
		want     []string
		notWant  []string
	}{
		{
			name:     "review, resumed, no Earlier reports",
			sections: []BriefSection{{Title: "Review", Body: reviewLead + implPtr, CitesEarlier: true}},
			resumed:  true,
			want:     []string{"## Review\n\n" + reviewLead + noImpl + "\n\n"},
			notWant:  []string{"under Earlier reports"},
		},
		{
			name:     "UI pass, no Earlier reports",
			sections: []BriefSection{{Title: "UI pass", Body: uiLead + implPtr, CitesEarlier: true}},
			want:     []string{"## UI pass\n\n" + uiLead + noImpl + "\n\n"},
			notWant:  []string{"under Earlier reports"},
		},
		{
			name:     "split part, no Earlier reports",
			sections: partSections(part, []runrec.Part{part}, ""),
			want:     []string{noImpl},
			notWant:  []string{"under Earlier reports"},
		},
		{
			name:     "architect, reviewer-1 only",
			sections: []BriefSection{{Title: "Architect review", Body: archBody, CitesEarlier: true}},
			earlier:  reviewer,
			want:     []string{noImpl + " The reviewer reports are under Earlier reports. For each reviewer finding under Earlier reports, report whether it was fixed."},
		},
		{
			name:     "architect, no Earlier reports",
			sections: []BriefSection{{Title: "Architect review", Body: archBody, CitesEarlier: true}},
			want:     []string{noImpl + " It holds no reviewer report either. For each earlier reviewer finding, report whether it was fixed."},
			notWant:  []string{"under Earlier reports"},
		},
		{
			name:     "implementer-1 present keeps the pointers",
			sections: []BriefSection{{Title: "Review", Body: reviewLead + implPtr, CitesEarlier: true}, {Title: "Architect review", Body: archBody, CitesEarlier: true}},
			earlier:  implementer,
			want:     []string{"## Review\n\n" + reviewLead + implPtr + "\n\n", archBody + "\n\n"},
			notWant:  []string{noImpl},
		},
		{
			name:     "split lead report present keeps the pointer",
			sections: partSections(part, []runrec.Part{part}, ""),
			earlier:  implementer,
			want:     []string{"The lead's report is under Earlier reports."},
			notWant:  []string{noImpl},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			in := baseBrief()
			in.Sections, in.Earlier, in.Resumed = tc.sections, tc.earlier, tc.resumed
			got, err := BuildBrief(in)
			if err != nil {
				t.Fatal(err)
			}
			for _, w := range tc.want {
				if !strings.Contains(got, w) {
					t.Errorf("brief lacks %q:\n%s", w, got)
				}
			}
			for _, w := range tc.notWant {
				if strings.Contains(got, w) {
					t.Errorf("brief has %q:\n%s", w, got)
				}
			}
		})
	}
}

// S1454: a resumed reviewer or UI pass retry has no Earlier reports, and its
// brief says so. Each role's script decides on its own request, so the two
// rounds may run in parallel.
func TestResumedReviewerAndUIBriefsSayNoEarlierReports(t *testing.T) {
	const resumed = "None are in this brief: ork resumed your earlier session and does not repeat them."
	h := uiHarness(t, tuiFiles)
	h.runner.script = func(req Request, _ int) (Result, error) {
		if (req.Role == RoleReviewer || req.Role == RoleUI) && req.Resume == "" {
			return Result{Exit: ExitOK, Session: "sess-" + req.Role, Report: noSections}, nil
		}
		return Result{}, nil
	}
	// The first shape error makes ork retry the role resumed; a second one would pause.
	requireState(t, h.start(), runrec.StateAwaitingApproval)
	for _, role := range []string{RoleReviewer, RoleUI} {
		req := lastRequest(t, h, role)
		if req.Resume != "sess-"+role {
			t.Fatalf("%s retry resume %q, want its session", role, req.Resume)
		}
		if s, ok := section(req.Brief, "## Earlier reports"); !ok || !strings.Contains(s, resumed) {
			t.Errorf("%s resumed retry lacks the Earlier reports sentence:\n%s", role, req.Brief)
		}
		// S1455: the round section says the brief holds no implementer report.
		if strings.Contains(req.Brief, "under Earlier reports") || !strings.Contains(req.Brief, "This brief holds no implementer report.") {
			t.Errorf("%s resumed retry points to Earlier reports for the implementer report:\n%s", role, req.Brief)
		}
	}
}

// S1244: a shape retry on claude-local carries the refused report when it is
// at most 8 KB; a larger one is named, not shown.
func TestLocalShapeRetryCarriesASmallRefusedReport(t *testing.T) {
	const head, tail = "Done.\nrefused-marker\n", "\n" + ownerNone
	sized := func(n int) string { return head + strings.Repeat("p", n-len(head)-len(tail)) + tail }
	for _, tc := range []struct {
		name    string
		report  string
		carried bool
	}{
		{"small", head + tail, true},
		{"exactly 8 KB", sized(8 << 10), true},
		{"over 8 KB", sized(8<<10 + 1), false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := newHarness(t)
			h.cfg.Lineup[RoleImplementer] = []runrec.LineupEntry{{Vendor: "claude-local", Model: "local"}}
			h.runner.script = func(req Request, n int) (Result, error) {
				res := defaultResult(req)
				if n == 0 {
					res.Report = tc.report
				}
				return res, nil
			}
			requireState(t, h.start(), runrec.StateAwaitingApproval)
			retry := secondImplementerRequest(t, h)
			if retry.Resume != "" || !strings.Contains(retry.Brief, "## Report shape") {
				t.Fatalf("retry resume %q, or no Report shape section", retry.Resume)
			}
			handoff, ok := briefSection(retry.Brief, "Handoff")
			if !ok {
				t.Fatalf("retry brief has no Handoff section:\n%.2000s", retry.Brief)
			}
			if got := strings.Contains(retry.Brief, "refused-marker"); got != tc.carried {
				t.Errorf("refused report text in the brief: %v, want %v", got, tc.carried)
			}
			if over := strings.Contains(handoff, "over 8 KB") && strings.Contains(handoff, "write a new one"); over == tc.carried {
				t.Errorf("handoff names the report as over 8 KB: %v, want %v:\n%s", over, !tc.carried, handoff)
			}
		})
	}
}

// S1244: a cloud implementer that has no session to resume still gets the
// earlier reports in full, and no handoff.
//
// ork:passes-on-base
func TestCloudFreshBriefKeepsEarlierReports(t *testing.T) {
	h := newHarness(t)
	h.runner.script = func(req Request, n int) (Result, error) {
		switch req.Role {
		case RoleReviewer:
			return Result{Exit: ExitOK, Session: "sess-reviewer", Report: findingsReview("1. engine.go:42 drops the error.")}, nil
		case RoleImplementer:
			return Result{Exit: ExitOK, Report: implReport}, nil
		}
		return Result{}, nil
	}
	requireState(t, h.start(), runrec.StateAwaitingApproval)
	fix := secondImplementerRequest(t, h)
	if fix.Resume != "" || !strings.Contains(fix.Brief, "## Earlier reports") || strings.Contains(fix.Brief, "## Handoff") {
		t.Errorf("cloud fresh fix round: resume %q\n%s", fix.Resume, fix.Brief)
	}
}

// S1244: a claude-local read-only role does not resume either, and keeps the
// earlier reports in its fresh brief (no handoff).
func TestClaudeLocalGateNeverResumesTheReviewer(t *testing.T) {
	h := newHarness(t)
	h.cfg.Lineup[RoleReviewer] = []runrec.LineupEntry{{Vendor: "claude-local", Model: "local"}}
	requireState(t, h.start(), runrec.StateAwaitingApproval)
	gate := lastRequest(t, h, RoleGate)
	if gate.Vendor != "claude-local" || gate.Resume != "" {
		t.Fatalf("local gate: vendor %q resume %q, want a fresh session", gate.Vendor, gate.Resume)
	}
	if !strings.Contains(gate.Brief, "## Earlier reports") || strings.Contains(gate.Brief, "## Handoff") {
		t.Errorf("local gate brief: want earlier reports and no handoff\n%s", gate.Brief)
	}
}

// S983: the spec draft and spec check briefs name `ork api config KEY`.
func TestSpecRoleBriefsNameAPIConfig(t *testing.T) {
	for _, tc := range []struct {
		name, role  string
		carve, want bool
	}{
		{"spec draft", RoleSpecDraft, false, true},
		{"spec check", RoleSpecCheck, false, true},
		{"implementer", RoleImplementer, false, false},
		{"reviewer", RoleReviewer, false, false},
		{"carve", RoleSpecCheck, true, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			in := baseBrief()
			in.Role, in.Vendor, in.ReadOnly, in.Carve = tc.role, "claude", tc.role != RoleImplementer, tc.carve
			got, err := BuildBrief(in)
			if err != nil {
				t.Fatal(err)
			}
			has := strings.Contains(got, "Run `ork api config KEY`")
			if has != tc.want {
				t.Fatalf("ork api config KEY present = %v, want %v", has, tc.want)
			}
		})
	}
}

// S1189 (adj 1300): the spec draft and spec check briefs name `ork api pyinspect NAME`.
func TestSpecRoleBriefsNamePyInspect(t *testing.T) {
	for _, tc := range []struct {
		name, role  string
		carve, want bool
	}{
		{"spec draft", RoleSpecDraft, false, true},
		{"spec check", RoleSpecCheck, false, true},
		{"implementer", RoleImplementer, false, false},
		{"reviewer", RoleReviewer, false, false},
		{"carve", RoleSpecCheck, true, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			in := baseBrief()
			in.Role, in.Vendor, in.ReadOnly, in.Carve = tc.role, "claude", tc.role != RoleImplementer, tc.carve
			got, err := BuildBrief(in)
			if err != nil {
				t.Fatal(err)
			}
			has := strings.Contains(got, "Run `ork api pyinspect NAME`")
			if has != tc.want {
				t.Fatalf("ork api pyinspect NAME present = %v, want %v", has, tc.want)
			}
		})
	}
}
