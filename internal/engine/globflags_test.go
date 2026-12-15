// SPDX-License-Identifier: GPL-3.0-or-later

package engine

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/squalor-xyz/ork/internal/clitest"
	"github.com/squalor-xyz/ork/internal/runrec"
)

func TestGlobHelpText(t *testing.T) {
	for _, tc := range []struct {
		name, stdout, stderr, want string
		exit                       int
	}{
		{"stdout", "out", "", "out", 0},
		{"stderr", "", "err", "err", 0},
		{"both", "out", "err", "out\nerr", 0},
		{"nonzero", "out", "", "out", 129},
		{"empty", "", "", "Help from `git grep -h` could not be read.", 0},
		{"bound", strings.Repeat("line\n", 151), "", strings.Repeat("line\n", 150) + "Help text cut after 150 lines.", 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			fake := clitest.Install(t, clitest.Route{Tool: "git", Args: []string{"grep", "-h"}, Stdout: tc.stdout, Stderr: tc.stderr, Exit: tc.exit})
			e := &Engine{d: Deps{GitBin: fake.Bin("git")}}
			if got := e.globHelpText(context.Background(), []string{"git", "grep", "-h"}); got != tc.want {
				t.Errorf("help = %q, want %q", got, tc.want)
			}
		})
	}
	t.Run("failed start", func(t *testing.T) {
		e := &Engine{d: Deps{GitBin: filepath.Join(t.TempDir(), "absent")}}
		if got := e.globHelpText(context.Background(), []string{"git", "-h"}); got != "Help from `git -h` could not be read." {
			t.Errorf("failed start help = %q", got)
		}
	})
	t.Run("cancelled", func(t *testing.T) {
		fake := clitest.Install(t, clitest.Route{Tool: "git", Args: []string{"-h"}, Stdout: "help"})
		e := &Engine{d: Deps{GitBin: fake.Bin("git")}}
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		if got := e.globHelpText(ctx, []string{"git", "-h"}); got != "Help from `git -h` could not be read." {
			t.Errorf("cancelled help = %q", got)
		}
	})
	t.Run("path and pagers", func(t *testing.T) {
		dir := t.TempDir()
		if err := os.WriteFile(filepath.Join(dir, "help-fixture"), []byte("#!/bin/sh\nprintf '%s %s %s' \"$GIT_PAGER\" \"$PAGER\" \"$1\"\n"), 0o700); err != nil {
			t.Fatal(err)
		}
		t.Setenv("PATH", dir)
		t.Setenv("GIT_PAGER", "wrong")
		t.Setenv("PAGER", "wrong")
		e := &Engine{}
		if got := e.globHelpText(context.Background(), []string{"help-fixture", "-h"}); got != "cat cat -h" {
			t.Errorf("path help = %q, want cat cat -h", got)
		}
	})
}

func TestGlobGrantHelpLists(t *testing.T) {
	src := "package x\nvar g = []string{\"Bash(git -C * status*)\", \"Bash(git -C * grep*)\", \"Bash(git -C * grep *)\", \"Bash(git path/unsafe *)\"}\n"
	h := globGrantHarness(t, map[string]string{globGrantPath: src}, globGrantPath+"\x00",
		func(W string) clitest.Route { return baseOverlayNotInBase(W, globGrantPath) },
		func(W string) clitest.Route {
			return clitest.Route{Tool: "git", Args: []string{"grep", "-h"}, Stdout: "grep help"}
		},
		func(W string) clitest.Route {
			return clitest.Route{Tool: "git", Args: []string{"status", "-h"}, Stdout: "status help"}
		})
	requireState(t, h.start(), runrec.StateAwaitingApproval)
	body, _ := globGrantBody(baseOverlayReviewer(t, h).Brief)
	want := "  Help from `git grep -h`:\n    grep help\n  Help from `git status -h`:\n    status help"
	if !strings.HasSuffix(strings.TrimRight(body, "\n"), want) || strings.Count(body, "Help from") != 2 {
		t.Errorf("help lists are not unique, sorted and safe:\n%s", body)
	}
}

func TestGlobHelpArgs(t *testing.T) {
	for _, tc := range []struct {
		text string
		want []string
	}{
		{`Bash(git -C * grep*)`, []string{"git", "grep", "-h"}},
		{`Bash(git -C * grep *)`, []string{"git", "grep", "-h"}},
		{`Bash(zzz *)`, []string{"zzz", "-h"}},
		{`Bash(./tool *)`, nil},
		{`Bash(tool sub/path *)`, nil},
		{`Bash(tool sub\path *)`, nil},
		{`Bash(*suffix -x)`, nil},
		{`Bash()`, nil},
		{`not a grant`, nil},
		{`Bash(git`, nil},
	} {
		t.Run(tc.text, func(t *testing.T) {
			if got := globHelpArgs(tc.text); !reflect.DeepEqual(got, tc.want) {
				t.Errorf("globHelpArgs(%q) = %q, want %q", tc.text, got, tc.want)
			}
		})
	}
}

func TestTrimHelpText(t *testing.T) {
	lines := make([]string, 151)
	for i := range lines {
		lines[i] = fmt.Sprintf("line %d", i+1)
	}
	first := strings.Join(lines[:150], "\n")
	for _, tc := range []struct{ name, input, want string }{
		{"150 lines", first, first},
		{"151 lines", strings.Join(lines, "\n"), first + "\nHelp text cut after 150 lines."},
		{"empty", "", ""},
		{"trailing whitespace", "help \t\n", "help"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := trimHelpText(tc.input); got != tc.want {
				t.Errorf("trimHelpText = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestGlobGrantHelpText(t *testing.T) {
	h := architectHarness(t, func(o *harnessOpts) {
		o.routesFor = func(P, W string) []clitest.Route {
			routes := baseOverlayRoutes(W, globGrantPath+"\x00", "", baseOverlayNotInBase(W, globGrantPath))
			routes = append(routes, clitest.Route{Tool: "git", Args: []string{"grep", "-h"}, Exit: 129, Stdout: "--no-index\n"})
			return append(routes, ucsWorktree(P, W)...)
		}
	})
	ucsWrite(t, h, map[string]string{globGrantPath: "package x\nvar g = \"Bash(git -C * grep*)\"\n"})
	rec := requireState(t, h.start(), runrec.StateAwaitingApproval)
	if rec.Pending != nil {
		t.Errorf("the run paused: %+v", rec.Pending)
	}
	for _, req := range h.runner.requests() {
		body, has := globGrantBody(req.Brief)
		want := req.Role == RoleImplementer || req.Role == RoleReviewer
		if has != want {
			t.Errorf("%s help section = %v, want %v", req.Role, has, want)
		}
		if want {
			for _, text := range []string{"  Help from `git grep -h`:", "    --no-index"} {
				if !strings.Contains(body, text) {
					t.Errorf("%s section lacks %q:\n%s", req.Role, text, body)
				}
			}
		}
	}
}

func TestGlobGrantHelpMissing(t *testing.T) {
	h := globGrantHarness(t, map[string]string{globGrantPath: "package x\nvar g = \"Bash(zzz *)\"\n"}, globGrantPath+"\x00",
		func(W string) clitest.Route { return baseOverlayNotInBase(W, globGrantPath) })
	rec := requireState(t, h.start(), runrec.StateAwaitingApproval)
	if rec.Pending != nil {
		t.Errorf("the run paused: %+v", rec.Pending)
	}
	for _, req := range h.runner.requests() {
		if req.Role != RoleImplementer && req.Role != RoleReviewer {
			continue
		}
		body, _ := globGrantBody(req.Brief)
		for _, want := range []string{"no flag table for zzz", "list the flags", "  Help from `zzz -h`:\n    Help from `zzz -h` could not be read."} {
			if !strings.Contains(body, want) {
				t.Errorf("%s section lacks %q:\n%s", req.Role, want, body)
			}
		}
	}
}

// cpFlags are the flags the feedback of S668 names for cp (S699, adj 744).
var cpFlags = []string{"-t", "--target-directory", "-l", "--link", "-s", "--symbolic-link"}

func TestGlobFlagRisksListCpFlags(t *testing.T) {
	risks := globFlagsFor("cp")
	var got []string
	for _, risk := range risks {
		got = append(got, risk.Flags...)
		if strings.TrimSpace(risk.Effect) == "" {
			t.Errorf("the entry for %q has no effect text", risk.Flags)
		}
	}
	for _, want := range cpFlags {
		found := false
		for _, have := range got {
			found = found || have == want
		}
		if !found {
			t.Errorf("the cp table lacks %q: %q", want, got)
		}
	}
	if len(got) != len(cpFlags) {
		t.Errorf("the cp table lists %q, want exactly %q", got, cpFlags)
	}
	if none := globFlagsFor("no-such-binary"); len(none) != 0 {
		t.Errorf("a binary with no entry returns %+v, want none", none)
	}
	// Each call returns its own slice.
	first := globFlagsFor("cp")
	if len(first) == 0 {
		return
	}
	first[0].Effect = "changed"
	if globFlagsFor("cp")[0].Effect == "changed" {
		t.Errorf("globFlagsFor returns the table's own slice")
	}
}

func TestGlobFlagRisksListGofmtFlags(t *testing.T) {
	risks := globFlagsFor("gofmt")
	if len(risks) != 2 {
		t.Fatalf("globFlagsFor(\"gofmt\") = %d risks, want 2 in order: %+v", len(risks), risks)
	}
	if !reflect.DeepEqual(risks[0].Flags, []string{"-w"}) {
		t.Errorf("first flag list = %q, want exactly [-w]", risks[0].Flags)
	}
	if risks[0].Effect != "formats the file in place" {
		t.Errorf("first effect = %q, want %q", risks[0].Effect, "formats the file in place")
	}
	if !reflect.DeepEqual(risks[1].Flags, []string{"-cpuprofile"}) {
		t.Errorf("second flag list = %q, want exactly [-cpuprofile]", risks[1].Flags)
	}
	if risks[1].Effect != "writes a CPU profile to any path" {
		t.Errorf("second effect = %q, want %q", risks[1].Effect, "writes a CPU profile to any path")
	}
}

// diffFlags are the diff flags that read a named file, which the S1243 compare
// grant's `*` admits (S1243, adj 744, decision roles.glob-grant-diff-flags).
var diffFlags = []string{"--from-file", "--to-file", "-X", "--exclude-from"}

func TestGlobFlagRisksListDiffFlags(t *testing.T) {
	var got []string
	for _, risk := range globFlagsFor("diff") {
		got = append(got, risk.Flags...)
		if strings.TrimSpace(risk.Effect) == "" {
			t.Errorf("the entry for %q has no effect text", risk.Flags)
		}
	}
	if !reflect.DeepEqual(got, diffFlags) {
		t.Errorf("the diff table lists %q, want exactly %q", got, diffFlags)
	}
}

func TestGlobGrantLiterals(t *testing.T) {
	for _, tc := range []struct {
		name string
		line string
		want []globLiteral
	}{
		{"cp with the star in a later literal",
			`return []string{"Bash(cp " + worktree + "/* " + tmpDir + ")"}`,
			[]globLiteral{{Bin: "cp", Star: true}}},
		{"star mid pattern", `"Bash(slicer * --help)",`, []globLiteral{{Bin: "slicer", Star: true}}},
		{"star after a flag", `"Bash(go -C * test*)",`, []globLiteral{{Bin: "go", Star: true}}},
		{"star right after the binary", `"Bash(ls*)",`, []globLiteral{{Bin: "ls", Star: true}}},
		{"no star", `"Bash(git status)",`, []globLiteral{{Bin: "git", Star: false}}},
		{"star belongs to the next entry", `"Bash(git status)", "Bash(git diff*)",`,
			[]globLiteral{{Bin: "git", Star: false}, {Bin: "git", Star: true}}},
		{"Read only", `"Read",`, nil},
		{"star without a Bash literal", `x := "a*"`, nil},
		{"Bash in a comment without a quote", `// Bash(cp WORKTREE/* TMPDIR)`, nil},
		{"empty", ``, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var got []globLiteral
			for _, lit := range bashGlobLiterals(tc.line) {
				got = append(got, globLiteral{Bin: lit.Bin, Star: lit.Star})
			}
			if !reflect.DeepEqual(got, tc.want) {
				t.Errorf("bashGlobLiterals(%q) = %+v, want %+v", tc.line, got, tc.want)
			}
		})
	}
}

// The reader goes by text, so a comment in globflags.go that quotes a Bash
// literal would list a false grant in this very slice's reviewer brief. The
// file's own comments write such literals without the opening double quote.
func TestGlobFlagsSourceHoldsNoGrant(t *testing.T) {
	src, err := os.ReadFile("globflags.go")
	if err != nil {
		t.Fatal(err)
	}
	if got := globGrantTexts(string(src)); len(got) != 0 {
		t.Errorf("globflags.go reads as holding glob grants: %+v", got)
	}
}

const (
	globGrantPath = "internal/x/grant.go"
	globGrantCp   = "package x\n\nfunc Grant(w, t string) []string {\n\treturn []string{\"Bash(cp \" + w + \"/* \" + t + \")\"}\n}\n"
)

// globGrantBody returns the body of the brief's Bash glob grants section.
func globGrantBody(brief string) (string, bool) {
	_, body, found := strings.Cut(brief, "## Bash glob grants\n\n")
	if !found {
		return "", false
	}
	body, _, _ = strings.Cut(body, "\n## ")
	return body, true
}

// globGrantHarness runs a round whose changed paths are changed (NUL ended) and
// whose worktree holds files; the base routes answer `git show`.
func globGrantHarness(t *testing.T, files map[string]string, changed string, base ...func(W string) clitest.Route) *harness {
	t.Helper()
	return ucsReviewerHarness(t, files, changed, func(W string) []clitest.Route {
		var routes []clitest.Route
		for _, f := range base {
			routes = append(routes, f(W))
		}
		return routes
	})
}

func TestGlobGrantSectionListsNewGrant(t *testing.T) {
	changed := globGrantPath + "\x00"
	notInBase := func(W string) clitest.Route { return baseOverlayNotInBase(W, globGrantPath) }

	t.Run("cp lists its flags", func(t *testing.T) {
		h := globGrantHarness(t, map[string]string{globGrantPath: globGrantCp}, changed, notInBase)
		rec := requireState(t, h.start(), runrec.StateAwaitingApproval)
		if rec.Pending != nil {
			t.Errorf("the run paused: %+v", rec.Pending)
		}
		body, found := globGrantBody(baseOverlayReviewer(t, h).Brief)
		if !found {
			t.Fatalf("reviewer brief lacks the Bash glob grants section")
		}
		if !strings.Contains(body, "`cp`") || !strings.Contains(body, globGrantPath) {
			t.Errorf("section does not name cp and %s:\n%s", globGrantPath, body)
		}
		for _, flag := range cpFlags {
			if !strings.Contains(body, "`"+flag+"`") {
				t.Errorf("section lacks flag %q:\n%s", flag, body)
			}
		}
		for _, risk := range globFlagsFor("cp") {
			if !strings.Contains(body, risk.Effect) {
				t.Errorf("section lacks the effect %q:\n%s", risk.Effect, body)
			}
		}
		for _, want := range []string{"residual-risk comment", "advisory"} {
			if !strings.Contains(body, want) {
				t.Errorf("section lacks %q:\n%s", want, body)
			}
		}
		if strings.Contains(body, "no flag table for") || strings.Contains(body, "Check incomplete") || strings.Contains(body, "Help from") {
			t.Errorf("section for cp reports a missing table or an incomplete check:\n%s", body)
		}
	})

	t.Run("binary with no table entry", func(t *testing.T) {
		src := "package x\n\nvar g = \"Bash(zzz *)\"\n"
		h := globGrantHarness(t, map[string]string{globGrantPath: src}, changed, notInBase)
		requireState(t, h.start(), runrec.StateAwaitingApproval)
		body, found := globGrantBody(baseOverlayReviewer(t, h).Brief)
		if !found {
			t.Fatalf("reviewer brief lacks the Bash glob grants section")
		}
		for _, want := range []string{"no flag table for zzz", "list the flags"} {
			if !strings.Contains(body, want) {
				t.Errorf("section lacks %q:\n%s", want, body)
			}
		}
	})

	t.Run("literal also in the base", func(t *testing.T) {
		h := globGrantHarness(t, map[string]string{globGrantPath: globGrantCp}, changed,
			func(W string) clitest.Route { return baseOverlayShow(W, globGrantPath, globGrantCp) })
		requireState(t, h.start(), runrec.StateAwaitingApproval)
		if body, found := globGrantBody(baseOverlayReviewer(t, h).Brief); found {
			t.Errorf("a grant the base already holds gives a section:\n%s", body)
		}
	})

	t.Run("second grant in a file that has one", func(t *testing.T) {
		both := globGrantCp + "\nvar g = \"Bash(zzz *)\"\n"
		h := globGrantHarness(t, map[string]string{globGrantPath: both}, changed,
			func(W string) clitest.Route { return baseOverlayShow(W, globGrantPath, globGrantCp) })
		requireState(t, h.start(), runrec.StateAwaitingApproval)
		body, found := globGrantBody(baseOverlayReviewer(t, h).Brief)
		if !found || !strings.Contains(body, "no flag table for zzz") || strings.Contains(body, "`cp`") {
			t.Errorf("section must hold only the new zzz grant (found %v):\n%s", found, body)
		}
	})

	t.Run("changed test file", func(t *testing.T) {
		p := "internal/x/grant_test.go"
		h := globGrantHarness(t, map[string]string{p: globGrantCp}, p+"\x00")
		requireState(t, h.start(), runrec.StateAwaitingApproval)
		if body, found := globGrantBody(baseOverlayReviewer(t, h).Brief); found {
			t.Errorf("a changed _test.go file gives a section:\n%s", body)
		}
	})

	t.Run("changed file with no grant", func(t *testing.T) {
		h := globGrantHarness(t, map[string]string{globGrantPath: "package x\n"}, changed)
		requireState(t, h.start(), runrec.StateAwaitingApproval)
		if body, found := globGrantBody(baseOverlayReviewer(t, h).Brief); found {
			t.Errorf("a file with no grant gives a section:\n%s", body)
		}
	})

	t.Run("base read fails", func(t *testing.T) {
		h := globGrantHarness(t, map[string]string{globGrantPath: globGrantCp}, changed,
			func(W string) clitest.Route {
				return clitest.Route{Tool: "git", Args: []string{"-C", W, "show", "base:" + globGrantPath}, Exit: 1, Stderr: "fatal: boom\n"}
			})
		rec := requireState(t, h.start(), runrec.StateAwaitingApproval)
		if rec.Pending != nil {
			t.Errorf("the run paused: %+v", rec.Pending)
		}
		body, found := globGrantBody(baseOverlayReviewer(t, h).Brief)
		if !found {
			t.Fatalf("reviewer brief lacks the Bash glob grants section")
		}
		for _, want := range []string{"Check incomplete", globGrantPath, "does not block the run"} {
			if !strings.Contains(body, want) {
				t.Errorf("section lacks %q:\n%s", want, body)
			}
		}
	})

	t.Run("branch read fails", func(t *testing.T) {
		h := newHarness(t, func(o *harnessOpts) {
			o.routesFor = func(P, W string) []clitest.Route {
				routes := baseOverlayRoutes(W, changed, "")
				routes[0].Exit = 1
				return append(routes, ucsWorktree(P, W)...)
			}
		})
		rec := requireState(t, h.start(), runrec.StateAwaitingApproval)
		if rec.Pending != nil {
			t.Errorf("the run paused: %+v", rec.Pending)
		}
		body, found := globGrantBody(baseOverlayReviewer(t, h).Brief)
		if !found || !strings.Contains(body, "Check incomplete") || !strings.Contains(body, "does not block the run") {
			t.Errorf("section does not report the incomplete check (found %v):\n%s", found, body)
		}
		for _, req := range h.runner.requests() {
			if req.Role == RoleImplementer {
				if body, found := globGrantBody(req.Brief); found {
					t.Errorf("failed branch read adds an implementer section:\n%s", body)
				}
			}
		}
	})
}

func TestGlobGrantSectionListsGofmtFlags(t *testing.T) {
	changed := globGrantPath + "\x00"
	notInBase := func(W string) clitest.Route { return baseOverlayNotInBase(W, globGrantPath) }
	src := "package x\n\nvar g = \"Bash(gofmt -d*)\"\n"
	h := globGrantHarness(t, map[string]string{globGrantPath: src}, changed, notInBase)
	rec := requireState(t, h.start(), runrec.StateAwaitingApproval)
	if rec.Pending != nil {
		t.Errorf("the run paused: %+v", rec.Pending)
	}
	body, found := globGrantBody(baseOverlayReviewer(t, h).Brief)
	if !found {
		t.Fatalf("reviewer brief lacks the Bash glob grants section")
	}
	for _, want := range []string{"`-w`", "`-cpuprofile`", "formats the file in place", "writes a CPU profile to any path"} {
		if !strings.Contains(body, want) {
			t.Errorf("section lacks %q:\n%s", want, body)
		}
	}
	if strings.Contains(body, "no flag table for gofmt") {
		t.Errorf("section contains %q:\n%s", "no flag table for gofmt", body)
	}
}

func TestGlobGrantSectionReviewerOnly(t *testing.T) {
	h := architectHarness(t, func(o *harnessOpts) {
		o.routesFor = func(P, W string) []clitest.Route {
			return append(baseOverlayRoutes(W, globGrantPath+"\x00", "", baseOverlayNotInBase(W, globGrantPath)), ucsWorktree(P, W)...)
		}
	})
	ucsWrite(t, h, map[string]string{globGrantPath: globGrantCp})
	requireState(t, h.start(), runrec.StateAwaitingApproval)
	seen := map[string]bool{}
	for _, req := range h.runner.requests() {
		seen[req.Role] = true
		body, has := globGrantBody(req.Brief)
		if want := req.Role == RoleReviewer || req.Role == RoleImplementer; has != want {
			t.Errorf("%s brief holds a Bash glob grants section = %v, want %v:\n%s", req.Role, has, want, body)
		}
	}
	for _, role := range []string{RoleImplementer, RoleReviewer, RoleArchitect, RoleGate} {
		if !seen[role] {
			t.Fatalf("role %s did not run: %v", role, h.runner.roles())
		}
	}
}
