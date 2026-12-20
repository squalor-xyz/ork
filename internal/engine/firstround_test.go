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

func firstRoundBriefForStatus(t *testing.T, status string) string {
	t.Helper()
	h := newHarness(t, func(o *harnessOpts) {
		o.routesFor = func(P, W string) []clitest.Route {
			return []clitest.Route{{Tool: "git", Args: []string{"-C", W, "status", "--untracked-files=normal", "--porcelain=v1", "-z"}, Stdout: status}}
		}
	})
	requireState(t, h.start(), runrec.StateAwaitingApproval)
	for _, req := range h.runner.requests() {
		if req.Role == RoleImplementer {
			_, body, ok := strings.Cut(req.Brief, "## Round\n\n")
			if !ok {
				t.Fatal("missing Round section")
			}
			body, _, _ = strings.Cut(body, "\n\n## ")
			return strings.TrimSpace(body)
		}
	}
	t.Fatal("missing implementer request")
	return ""
}
