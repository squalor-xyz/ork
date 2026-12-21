// SPDX-License-Identifier: GPL-3.0-or-later

package engine

import (
	"context"
	"fmt"
	"reflect"
	"strings"
	"testing"

	"github.com/squalor-xyz/ork/internal/clitest"
	"github.com/squalor-xyz/ork/internal/registry"
	"github.com/squalor-xyz/ork/internal/runrec"
)

const cleanFirstRound = "This is the first round. The slice is not started: run `slicer start S04 --render --strict` first."

func TestFirstRoundBody(t *testing.T) {
	paths := []string{"internal/engine/brief.go", "internal/engine/new.go"}
	long := make([]string, 25)
	for i := range long {
		long[i] = fmt.Sprintf("path-%02d", i)
	}
	for _, status := range []string{"", "open", "started", "review"} {
		t.Run("clean/"+status, func(t *testing.T) {
			if got := firstRoundBody(item, status, nil); got != cleanFirstRound {
				t.Fatalf("clean body = %q, want %q", got, cleanFirstRound)
			}
		})
	}
	for _, tc := range []struct {
		name, status, sentence, listing string
		paths                           []string
	}{
		{"started", "started", "The slice is already started; do not start it again.", strings.Join(paths, "\n"), paths},
		{"open", "open", "The slice is not started: run `slicer start S04 --render --strict` first.", strings.Join(paths, "\n"), paths},
		{"unknown", "", "Run `slicer show S04` to see whether the slice is started; start it with `slicer start S04 --render --strict` only if it is not.", strings.Join(paths, "\n"), paths},
		{"review", "review", "Run `slicer show S04` to see whether the slice is started; start it with `slicer start S04 --render --strict` only if it is not.", strings.Join(paths, "\n"), paths},
		{"limited", "started", "The slice is already started; do not start it again.", strings.Join(long[:20], "\n") + "\n... and 5 more", long},
	} {
		t.Run(tc.name, func(t *testing.T) {
			want := "This is the first round of this run, but the worktree already holds uncommitted changes from an earlier attempt:\n\n```\n" + tc.listing + "\n```\n\n" + tc.sentence + " Read `git diff HEAD` and the files above before you change anything; keep what fits the spec and finish the slice."
			if got := firstRoundBody(item, tc.status, tc.paths); got != want {
				t.Fatalf("leftover body = %q, want %q", got, want)
			}
		})
	}
}

func TestLeftoverProductPaths(t *testing.T) {
	for _, tc := range []struct {
		name     string
		in, want []string
	}{
		{"mixed", []string{".slicer/index.json", "internal/x.go", "sub/.slicer/log.jsonl", "landed-changed/S04.md", "new/"}, []string{"internal/x.go", "landed-changed/S04.md", "new/"}},
		{"tracking", []string{".slicer/index.json", "sub/.slicer/log.jsonl", ".slicer"}, nil},
		{"similar", []string{".slicer-other/x", "sub/.slicer-other/x"}, []string{".slicer-other/x", "sub/.slicer-other/x"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := leftoverProductPaths(tc.in); !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("product paths = %v, want %v", got, tc.want)
			}
		})
	}
}

// Step 2: failed reads are advisory and never discard known product paths.
func TestFirstRoundLeftoverReadFailures(t *testing.T) {
	for _, tc := range []struct {
		name, raw, status string
		gitExit, showExit int
		want              []string
	}{
		{"git", sliceJSON(), "", 1, 0, nil},
		{"show", sliceJSON(), "", 0, 1, []string{"internal/x.go"}},
		{"parse", "{", "", 0, 0, []string{"internal/x.go"}},
		{"open", `{"status":"open","slice":{"status":"started"}}`, "open", 0, 0, []string{"internal/x.go"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := newHarness(t, func(o *harnessOpts) {
				o.routesFor = func(P, W string) []clitest.Route {
					return []clitest.Route{
						{Tool: "git", Args: []string{"-C", P, "rev-parse", "--show-prefix"}}, // the project is the repository root (S2076)
						{Tool: "git", Args: []string{"-C", W, "status", "--untracked-files=normal", "--porcelain=v1", "-z"}, Stdout: " M internal/x.go\x00", Exit: tc.gitExit},
						{Tool: "slicer", Args: []string{"show", item, "--json", "--lean", "--root", W}, Stdout: tc.raw, Exit: tc.showExit},
					}
				}
			})
			e := &Engine{d: h.deps, proj: registry.Project{Path: h.P}}
			status, paths := e.leftoverChanges(context.Background(), runrec.Record{Worktree: h.W, Item: item})
			if status != tc.status || !reflect.DeepEqual(paths, tc.want) {
				t.Fatalf("leftovers = %q %v, want %q %v", status, paths, tc.status, tc.want)
			}
		})
	}
}

func TestFirstRoundBriefNamesLeftoverChanges(t *testing.T) {
	body := firstRoundBriefForStatus(t, " M internal/engine/brief.go\x00?? internal/engine/new.go\x00 M .slicer/index.json\x00")
	want := "This is the first round of this run, but the worktree already holds uncommitted changes from an earlier attempt:\n\n```\ninternal/engine/brief.go\ninternal/engine/new.go\n```\n\nThe slice is already started; do not start it again. Read `git diff HEAD` and the files above before you change anything; keep what fits the spec and finish the slice."
	if body != want {
		t.Fatalf("leftover Round body = %q, want %q", body, want)
	}
}

func TestFirstRoundBriefIgnoresTrackingOnlyChanges(t *testing.T) {
	if got := firstRoundBriefForStatus(t, " M .slicer/index.json\x00?? .slicer/slices/S04.json\x00"); got != cleanFirstRound {
		t.Fatalf("tracking-only Round body = %q, want %q", got, cleanFirstRound)
	}
}

// S1336: a later attempt of the same first round, on a started slice, is told
// an earlier attempt started it.
func TestRetriedFirstRound(t *testing.T) {
	clean := []BriefSection{{Title: "Round", Body: firstRoundBody(item, "", nil)}}
	leftover := []BriefSection{{Title: "Round", Body: firstRoundBody(item, "started", []string{"internal/x.go"})}}
	fix := []BriefSection{{Title: "Round", Body: "This is fix round 2. Apply the findings."}}
	other := []BriefSection{{Title: "Findings", Body: firstRoundBody(item, "", nil)}}
	for _, tc := range []struct {
		name, status string
		in, want     []BriefSection
	}{
		{"started", "started", clean, []BriefSection{{Title: "Round", Body: startedRetryBody}}},
		{"open", "open", clean, clean},
		{"review", "review", clean, clean},
		{"unknown", "", clean, clean},
		{"leftover", "started", leftover, leftover},
		{"fix", "started", fix, fix},
		{"no round", "started", other, other},
		{"none", "started", nil, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			before := append([]BriefSection(nil), tc.in...)
			got := retriedFirstRound(item, tc.status, tc.in)
			if !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("sections = %+v, want %+v", got, tc.want)
			}
			if !reflect.DeepEqual(append([]BriefSection(nil), tc.in...), before) {
				t.Fatalf("input changed: %+v, was %+v", tc.in, before)
			}
		})
	}
}

func TestFallbackFirstRoundSaysStarted(t *testing.T) {
	h := fallbackHarness(t, RoleImplementer)
	h.runner.exits = map[string]ExitClass{"codex": ExitRateLimited}
	requireState(t, h.start(), runrec.StateAwaitingApproval)
	var impl []Request
	for _, req := range h.runner.requests() {
		if req.Role == RoleImplementer {
			impl = append(impl, req)
		}
	}
	if len(impl) < 2 {
		t.Fatalf("implementer requests = %d, want at least 2", len(impl))
	}
	if !strings.Contains(impl[0].Brief, cleanFirstRound) {
		t.Fatalf("attempt 1 brief lacks the clean first round:\n%s", impl[0].Brief)
	}
	if !strings.Contains(impl[1].Brief, startedRetryBody) || strings.Contains(impl[1].Brief, "The slice is not started") {
		t.Fatalf("attempt 2 brief does not say the slice is started:\n%s", impl[1].Brief)
	}
}

// firstImplementerBrief runs the harness to its first rest and returns the
// implementer's brief.
func firstImplementerBrief(t *testing.T, routesFor func(P, W string) []clitest.Route) string {
	t.Helper()
	h := newHarness(t, func(o *harnessOpts) { o.routesFor = routesFor })
	requireState(t, h.start(), runrec.StateAwaitingApproval)
	for _, req := range h.runner.requests() {
		if req.Role == RoleImplementer {
			return req.Brief
		}
	}
	t.Fatal("missing implementer request")
	return ""
}

func firstRoundBriefForStatus(t *testing.T, status string) string {
	t.Helper()
	brief := firstImplementerBrief(t, func(P, W string) []clitest.Route {
		return []clitest.Route{{Tool: "git", Args: []string{"-C", W, "status", "--untracked-files=normal", "--porcelain=v1", "-z"}, Stdout: status}}
	})
	body, ok := briefSection(brief, "Round")
	if !ok {
		t.Fatal("missing Round section")
	}
	return strings.TrimSpace(body)
}

// S1385: the body names the product paths an earlier run committed on the slice
// branch, drops tracking paths, and caps the listing.
func TestCommittedBranchBody(t *testing.T) {
	long := make([]string, 25)
	for i := range long {
		long[i] = fmt.Sprintf("path-%02d", i)
	}
	want := func(listing string) string {
		return "Earlier commits on this slice branch already change these paths:\n\n```\n" + listing + "```\n\nRead them with `git diff` against the merge base before you write tests. Some of the failing tests may already pass, so run them first, and write only the tests and code still missing."
	}
	for _, tc := range []struct {
		name  string
		paths []string
		want  string
	}{
		{"none", nil, ""},
		{"tracking only", []string{".slicer/index.json", "sub/.slicer/log.jsonl"}, ""},
		{"one", []string{".slicer/index.json", "internal/engine/pretool.go"}, want("internal/engine/pretool.go\n")},
		{"limited", long, want(strings.Join(long[:20], "\n") + "\n... and 5 more\n")},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := committedBranchBody(tc.paths); got != tc.want {
				t.Fatalf("committed body = %q, want %q", got, tc.want)
			}
		})
	}
}

// S1385: earlier commits on the slice branch are named in their own section,
// and the Round body stays the clean first-round text.
func TestFirstRoundBriefNamesCommittedWork(t *testing.T) {
	brief := firstImplementerBrief(t, func(P, W string) []clitest.Route {
		return []clitest.Route{
			{Tool: "git", Args: []string{"-C", W, "merge-base", "main", "HEAD"}, Stdout: "base\n"},
			{Tool: "git", Args: []string{"-C", W, "diff", "--name-only", "-z", "--no-renames", "base", "HEAD"}, Stdout: "internal/engine/pretool.go\x00"},
		}
	})
	if round, ok := briefSection(brief, "Round"); !ok || strings.TrimSpace(round) != cleanFirstRound {
		t.Fatalf("Round body = %q, want %q", round, cleanFirstRound)
	}
	committed, ok := briefSection(brief, "Committed work")
	if !ok {
		t.Fatalf("brief lacks Committed work:\n%s", brief)
	}
	if !strings.Contains(committed, "```\ninternal/engine/pretool.go\n```") {
		t.Fatalf("Committed work does not list the path:\n%s", committed)
	}
}

// ork:passes-on-base
// S1385: with no committed product paths, or a failed git read, the first-round
// brief has no Committed work section.
func TestFirstRoundBriefOmitsCommittedWorkWhenNone(t *testing.T) {
	for _, tc := range []struct {
		name, mergeBaseOut, diffOut string
		mergeBaseExit, diffExit     int
	}{
		{"none", "base\n", "", 0, 0},
		{"tracking only", "base\n", ".slicer/index.json\x00", 0, 0},
		{"merge base fails", "", "", 1, 0},
		{"diff fails", "base\n", "internal/engine/pretool.go\x00", 0, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			brief := firstImplementerBrief(t, func(P, W string) []clitest.Route {
				return []clitest.Route{
					{Tool: "git", Args: []string{"-C", W, "merge-base", "main", "HEAD"}, Stdout: tc.mergeBaseOut, Exit: tc.mergeBaseExit},
					{Tool: "git", Args: []string{"-C", W, "diff", "--name-only", "-z", "--no-renames", "base", "HEAD"}, Stdout: tc.diffOut, Exit: tc.diffExit},
				}
			})
			if strings.Contains(brief, "## Committed work") {
				t.Fatalf("brief has a Committed work section:\n%s", brief)
			}
		})
	}
}
