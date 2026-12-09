// SPDX-License-Identifier: GPL-3.0-or-later

package engine

import (
	"reflect"
	"strings"
	"testing"

	"github.com/squalor-xyz/ork/internal/clitest"
	"github.com/squalor-xyz/ork/internal/runrec"
)

func TestAPISubcommandsIn(t *testing.T) {
	src := "package cli\n\nvar apiSubcommands = []string{\"outline\", \"sym\", \"refs\"}\n"
	got, ok := apiSubcommandsIn([]byte(src))
	if !ok || !reflect.DeepEqual(got, []string{"outline", "sym", "refs"}) {
		t.Errorf("apiSubcommandsIn = %q, %v; want [outline sym refs], true", got, ok)
	}
	for name, src := range map[string]string{
		"no variable":    "package cli\n\nvar other = []string{\"outline\"}\n",
		"does not parse": "package cli\n\nvar apiSubcommands = []string{\"outline\"\n",
	} {
		got, ok := apiSubcommandsIn([]byte(src))
		if ok || got != nil {
			t.Errorf("%s: apiSubcommandsIn = %q, %v; want nil, false", name, got, ok)
		}
	}
}

// apiSource is Go source of internal/cli/api.go whose apiSubcommands holds names.
func apiSource(names ...string) string {
	return "package cli\n\nvar apiSubcommands = []string{\"" + strings.Join(names, "\", \"") + "\"}\n"
}

// apiSectionBody returns the body of the brief's New ork api subcommands section.
func apiSectionBody(brief string) (string, bool) {
	_, body, found := strings.Cut(brief, "## New ork api subcommands\n\n")
	if !found {
		return "", false
	}
	body, _, _ = strings.Cut(body, "\n## ")
	return body, true
}

// apiBranchHarness is the branch of the first harness test: the worktree's
// api.go lists outline, sym and refs and the base lists outline and sym.
func apiBranchHarness(t *testing.T, extra ...func(W string) clitest.Route) *harness {
	t.Helper()
	base := func(W string) clitest.Route { return baseOverlayShow(W, apiSourcePath, apiSource("outline", "sym")) }
	return globGrantHarness(t, map[string]string{apiSourcePath: apiSource("outline", "sym", "refs")}, apiSourcePath+"\x00", append(extra, base)...)
}

// requireAPISection checks that a brief names the new refs command, says the
// installed ork lacks it, and does not name sym.
func requireAPISection(t *testing.T, role, brief string) {
	t.Helper()
	body, found := apiSectionBody(brief)
	if !found {
		t.Fatalf("%s brief lacks the New ork api subcommands section", role)
	}
	for _, want := range []string{"`ork api refs`", "unknown api subcommand"} {
		if !strings.Contains(body, want) {
			t.Errorf("%s section lacks %q:\n%s", role, want, body)
		}
	}
	if strings.Contains(body, "`ork api sym`") {
		t.Errorf("%s section names sym, which the base has:\n%s", role, body)
	}
}

func TestNewAPISubcommandSectionNamesTheNewCommand(t *testing.T) {
	h := apiBranchHarness(t)
	rec := requireState(t, h.start(), runrec.StateAwaitingApproval)
	if rec.Pending != nil {
		t.Errorf("the run paused: %+v", rec.Pending)
	}
	requireAPISection(t, RoleReviewer, baseOverlayReviewer(t, h).Brief)
}

func TestNewAPISubcommandSectionAbsent(t *testing.T) {
	for name, tc := range map[string]struct {
		changed string
		work    string
		base    string
	}{
		"api.go not changed": {"internal/x/other.go\x00", apiSource("outline", "sym", "refs"), apiSource("outline", "sym")},
		"lists equal":        {apiSourcePath + "\x00", apiSource("outline", "sym"), apiSource("outline", "sym")},
		"base has no list":   {apiSourcePath + "\x00", apiSource("outline", "sym", "refs"), "package cli\n"},
	} {
		t.Run(name, func(t *testing.T) {
			h := globGrantHarness(t, map[string]string{apiSourcePath: tc.work}, tc.changed,
				func(W string) clitest.Route { return baseOverlayShow(W, apiSourcePath, tc.base) })
			rec := requireState(t, h.start(), runrec.StateAwaitingApproval)
			if rec.Pending != nil {
				t.Errorf("the run paused: %+v", rec.Pending)
			}
			if body, found := apiSectionBody(baseOverlayReviewer(t, h).Brief); found {
				t.Errorf("brief has a New ork api subcommands section:\n%s", body)
			}
		})
	}
}

func TestNewAPISubcommandSectionInUIBrief(t *testing.T) {
	h := apiBranchHarness(t, func(W string) clitest.Route {
		return clitest.Route{Tool: "slicer", Args: []string{"show", item, "--json", "--lean", "--root", W}, Stdout: uiSliceJSON(tuiFiles)}
	})
	h.cfg.Lineup[RoleUI] = []runrec.LineupEntry{{Vendor: "claude", Model: "opus", Effort: "medium"}}
	rec := requireState(t, h.start(), runrec.StateAwaitingApproval)
	if rec.Pending != nil {
		t.Errorf("the run paused: %+v", rec.Pending)
	}
	seen := false
	for _, req := range h.runner.requests() {
		if req.Role == RoleUI {
			seen = true
			requireAPISection(t, RoleUI, req.Brief)
		}
	}
	if !seen {
		t.Fatalf("the UI pass did not run: %v", h.runner.roles())
	}
}
