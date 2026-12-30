// SPDX-License-Identifier: GPL-3.0-or-later

package engine

import (
	"encoding/json"
	"fmt"
	"reflect"
	"strings"
	"testing"

	"github.com/squalor-xyz/ork/internal/clitest"
	"github.com/squalor-xyz/ork/internal/runrec"
)

const untouchedFilesLine = "ork: the branch changes none of the paths in the slice's Files section; no check, review or gate ran. Make the slice's changes in the listed files, or say in your report why the list is wrong."

func untouchedRoutes(W, base string, changed ...string) []clitest.Route {
	return []clitest.Route{
		{Tool: "git", Args: []string{"-C", W, "merge-base", "main", "HEAD"}, Stdout: "base\n"},
		diffRouteExact(W, base, changed...),
		{Tool: "git", Args: []string{"-C", W, "ls-files", "--others", "--exclude-standard", "-z", "--full-name"}},
	}
}

func TestUntouchedFilesRoundSkipsChecksAndReview(t *testing.T) {
	h := filesScopeHarnessWith(t, []string{"internal/engine"}, " M internal/other/b.go\x00", "", func(P, W string) []clitest.Route {
		return untouchedRoutes(W, "base", "internal/other/b.go", ".slicer/index.json")
	})
	rec := h.start().Snapshot()
	if n := len(h.checks.calls); n != 0 {
		t.Fatalf("the round check ran %d times; want none for an untouched round", n)
	}
	var implementer []Request
	for _, req := range h.runner.requests() {
		if req.Role == RoleImplementer {
			implementer = append(implementer, req)
			continue
		}
		t.Errorf("%s round started after an untouched round", req.Role)
	}
	if len(implementer) < 2 {
		t.Fatalf("implementer ran %d times; want a second round with the feedback", len(implementer))
	}
	if !strings.Contains(implementer[1].Brief, "Checks failed") || !strings.Contains(implementer[1].Brief, untouchedFilesLine) {
		t.Errorf("second implementer brief lacks the untouched feedback:\n%s", implementer[1].Brief)
	}
	if log := h.readReport(rec, "checks-1.log"); !strings.Contains(log, untouchedFilesLine) {
		t.Errorf("checks-1.log = %q; want the untouched line", log)
	}
	found := false
	for _, c := range rec.Checks {
		if c.Round != 1 {
			continue
		}
		found = true
		if c.OK || c.Log != "checks-1.log" || c.Command != "ork: no Files path" {
			t.Errorf("round 1 check record = %+v; want OK false, Log checks-1.log, Command %q", c, "ork: no Files path")
		}
	}
	if !found {
		t.Errorf("no check record for round 1: %+v", rec.Checks)
	}
}

func TestUntouchedFilesRoundTwiceAsksTheOwner(t *testing.T) {
	var replies []clitest.Reply
	for i := range 20 {
		replies = append(replies, clitest.Reply{Stdout: fmt.Sprintf("change %d\n", i)})
	}
	h := filesScopeHarnessWith(t, []string{"internal/engine"}, " M internal/other/b.go\x00", "", func(P, W string) []clitest.Route {
		routes := untouchedRoutes(W, "base", "internal/other/b.go", ".slicer/index.json")
		routes = append(routes,
			clitest.Route{Tool: "git", Args: []string{"-C", W, "diff", "HEAD", "--binary", "--no-ext-diff"}, Seq: replies},
			clitest.Route{Tool: "git", Args: []string{"-C", W, "ls-files", "--others", "--exclude-standard", "-z"}},
		)
		return routes
	})
	rec := h.start().Snapshot()
	if rec.Pending == nil {
		t.Fatalf("run is not paused; state %q, roles %v", rec.State, h.runner.roles())
	}
	if rec.Pending.Kind != runrec.PendingRounds || !strings.Contains(rec.Pending.Reason, untouchedFilesLine) {
		t.Errorf("pending = %q (reason %q); want PendingRounds with the untouched line", rec.Pending.Kind, rec.Pending.Reason)
	}
	if got, want := h.runner.roles(), []string{"implementer-1", "implementer-2"}; !reflect.DeepEqual(got, want) {
		t.Errorf("role rounds %v, want %v", got, want)
	}
	if n := len(h.checks.calls); n != 0 {
		t.Errorf("the round check ran %d times; want none for an untouched round", n)
	}
}

// A tracking-only flagged slice in a subfolder of its repository changes
// only prefixed tracking paths; the round check and reviewer still run.
func TestSubfolderTrackingOnlyRunsChecksAndReview(t *testing.T) {
	rawPaths, _ := json.Marshal([]string{"src/a.cs"})
	flagged := strings.Replace(sliceJSON(), `"status":"started"`, `"status":"started","fields":{"flags":["tracking-only"]}`, 1)
	flagged = strings.TrimSuffix(flagged, "}") + `,"paths":` + string(rawPaths) + "}"
	h := newHarness(t, func(o *harnessOpts) {
		o.routesFor = func(P, W string) []clitest.Route {
			cd := subfolderOf(W)
			show := func(root string) clitest.Route {
				return clitest.Route{Tool: "slicer", Args: []string{"show", item, "--json", "--lean", "--root", root}, Stdout: flagged}
			}
			return []clitest.Route{
				{Tool: "git", Args: []string{"-C", P, "rev-parse", "--show-prefix"}, Stdout: monorepoSub + "/\n"},
				show(W),
				show(P),
				show(cd),
				{Tool: "slicer", Args: []string{"config", "--json", "--root", cd}, Stdout: `{"changelog_path":"","changelog_entries_dir":"landed-changed"}`},
				{Tool: "slicer", Args: []string{"check", "--json", "--root", cd}, Stdout: `{"ok":true,"stale_render":[],"stale_sync":[],"problems":[],"warnings":[]}`},
				{Tool: "git", Args: []string{"-C", W, "merge-base", "main", "HEAD"}, Stdout: "base\n"},
				diffRouteExact(W, "base", monorepoSub+"/.slicer/index.json", monorepoSub+"/landed-changed/S04.md"),
				{Tool: "git", Args: []string{"-C", W, "ls-files", "--others", "--exclude-standard", "-z", "--full-name"}},
				{Tool: "git", Args: []string{"-C", W, "status", "--porcelain=v1", "-z", "--untracked-files=all"}, Stdout: " M " + monorepoSub + "/.slicer/index.json\x00"},
			}
		}
	})
	h.deps.GitBin = worktreeAddMakesFolder(t, h.fake.Bin("git"))
	h.start()
	if len(h.checks.calls) == 0 {
		t.Fatal("the round check did not run for a subfolder tracking-only slice")
	}
	for _, req := range h.runner.requests() {
		if req.Role == RoleReviewer {
			return
		}
	}
	t.Fatal("the reviewer did not start for a subfolder tracking-only slice")
}

// ork:passes-on-base
func TestRoundTouchingFilesRunsTheChecks(t *testing.T) {
	for _, tc := range []struct {
		name    string
		paths   []string
		status  string
		changed []string
		prefix  bool
	}{
		{"listed beside unlisted", []string{"internal/engine"}, " M internal/engine/check.go\x00", []string{"internal/engine/check.go", "internal/other/b.go"}, false},
		{"no Files list", nil, " M internal/other/b.go\x00", []string{"internal/other/b.go"}, false},
		{"project prefix", []string{"src/a.cs"}, " M libraries/p/src/a.cs\x00", []string{"libraries/p/src/a.cs"}, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := filesScopeHarnessWith(t, tc.paths, tc.status, "", func(P, W string) []clitest.Route {
				routes := untouchedRoutes(W, "base", tc.changed...)
				if tc.prefix {
					routes = append(routes, clitest.Route{Tool: "git", Args: []string{"-C", P, "rev-parse", "--show-prefix"}, Stdout: "libraries/p/\n"})
				}
				return routes
			})
			if tc.prefix {
				h.deps.GitBin = worktreeAddMakesFolder(t, h.deps.GitBin)
			}
			h.start()
			if len(h.checks.calls) == 0 {
				t.Fatal("the round check did not run")
			}
			reviewer := false
			for _, req := range h.runner.requests() {
				if req.Role == RoleReviewer {
					reviewer = true
				}
			}
			if !reviewer {
				t.Fatal("the reviewer did not start")
			}
		})
	}
}
