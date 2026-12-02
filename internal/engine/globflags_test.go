// SPDX-License-Identifier: GPL-3.0-or-later

package engine

import (
	"os"
	"reflect"
	"strings"
	"testing"

	"github.com/squalor-xyz/ork/internal/clitest"
	"github.com/squalor-xyz/ork/internal/runrec"
)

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
		if strings.Contains(body, "no flag table for") || strings.Contains(body, "Check incomplete") {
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
		if want := req.Role == RoleReviewer; has != want {
			t.Errorf("%s brief holds a Bash glob grants section = %v, want %v:\n%s", req.Role, has, want, body)
		}
	}
	for _, role := range []string{RoleImplementer, RoleReviewer, RoleArchitect, RoleGate} {
		if !seen[role] {
			t.Fatalf("role %s did not run: %v", role, h.runner.roles())
		}
	}
}
