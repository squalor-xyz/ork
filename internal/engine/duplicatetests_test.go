// SPDX-License-Identifier: GPL-3.0-or-later

package engine

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/squalor-xyz/ork/internal/clitest"
	"github.com/squalor-xyz/ork/internal/runrec"
)

const duplicateTestFile = "package x\n\nimport \"testing\"\n\nfunc TestOld(t *testing.T) {}\n\nfunc TestNewA(t *testing.T) {}\n\nfunc TestNewB(t *testing.T) {}\n\nfunc TestNewC(t *testing.T) {}\n"
const duplicateTestBase = "package x\n\nimport \"testing\"\n\nfunc TestOld(t *testing.T) {}\n"

func duplicateHarness(t *testing.T) *harness {
	t.Helper()
	h := newHarness(t, func(o *harnessOpts) {
		o.routesFor = func(P, W string) []clitest.Route {
			return []clitest.Route{
				baseOverlayShow(W, "internal/x/x.go", "package x\n"),
				baseOverlayShow(W, "internal/x/x_test.go", duplicateTestBase),
			}
		}
	})
	ucsWrite(t, h, map[string]string{"internal/x/x.go": "package x\n\nfunc A() {}\nfunc B() {}\n", "internal/x/x_test.go": duplicateTestFile})
	return h
}

func duplicateSection(t *testing.T, h *harness, report string) *BriefSection {
	t.Helper()
	roles := []runrec.RoleRecord{{Role: RoleImplementer, Round: 1, Report: "implementer-1.md"}}
	run, err := h.store.Create(runrec.Record{ID: "run-dup", Project: "p", Item: item, State: runrec.StateReview, Worktree: h.W, Roles: roles})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(run.Dir(), "implementer-1.md"), []byte(report), 0o600); err != nil {
		t.Fatal(err)
	}
	e := Load(h.deps, h.proj, run)
	return e.duplicateTestSection(context.Background(), run.Snapshot(), branchChangeResult{MergeBase: "base", Paths: []string{"internal/x/x.go", "internal/x/x_test.go"}})
}

func dupMut(test string, lines ...int) string {
	var parts []string
	for _, n := range lines {
		parts = append(parts, fmt.Sprintf("Mutation: %s | internal/x/x.go:%d deleted | red", test, n))
	}
	return strings.Join(parts, "\n")
}

func dupCandidates(body string) []string {
	var out []string
	for _, line := range strings.Split(body, "\n") {
		if strings.HasPrefix(line, "- `TestNew") {
			out = append(out, line)
		}
	}
	return out
}

func dupCandidateWants(line, cand, cover string) bool {
	return strings.HasPrefix(line, "- `"+cand+"` in `") && strings.Contains(line, "covered by `"+cover+"` in `")
}

func TestDuplicateTestsCandidates(t *testing.T) {
	for _, tc := range []struct {
		name      string
		report    string
		want      []string // candidate, cover pairs in order; nil means no section
		noGitShow bool
	}{
		{"subset covered by larger", dupMut("TestNewA", 3) + "\n" + dupMut("TestNewB", 3, 4), []string{"TestNewA", "TestNewB"}, false},
		{"each covered by union holder", dupMut("TestNewA", 3, 5) + "\n" + dupMut("TestNewB", 3) + "\n" + dupMut("TestNewC", 5), []string{"TestNewB", "TestNewA", "TestNewC", "TestNewA"}, false},
		{"equal sets first covers second", dupMut("TestNewA", 3) + "\n" + dupMut("TestNewB", 3), []string{"TestNewB", "TestNewA"}, false},
		{"non-deletion mutation ignored for cover", dupMut("TestNewA", 3) + "\nMutation: TestNewA | flipped the condition | red\n" + dupMut("TestNewB", 3), []string{"TestNewB", "TestNewA"}, false},
		{"equal non-deletion sets first covers second", "Mutation: TestNewA | flipped the condition | red\nMutation: TestNewB | flipped the condition | red", []string{"TestNewB", "TestNewA"}, false},
		{"no red mutation no candidate", dupMut("TestNewB", 3), nil, true},
		{"green only no candidate", "Mutation: TestNewA | internal/x/x.go:3 deleted | green\n" + dupMut("TestNewB", 3), nil, false},
		{"old test not compared", dupMut("TestOld", 3) + "\n" + dupMut("TestNewA", 3), nil, false},
		{"subtest counts for top level", dupMut("TestNewA/one", 3) + "\n" + dupMut("TestNewB", 3), []string{"TestNewB", "TestNewA"}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := duplicateHarness(t)
			sec := duplicateSection(t, h, tc.report)
			if tc.want == nil {
				if sec != nil {
					t.Fatalf("section = %+v, want nil", sec)
				}
				if tc.noGitShow {
					if shows := h.calls("git", "-C", h.W, "show"); len(shows) != 0 {
						t.Errorf("git show calls = %v, want none before the early return", shows)
					}
				}
				return
			}
			if sec == nil {
				t.Fatal("no section")
			}
			if sec.Title != "Possible duplicate tests" {
				t.Errorf("title = %q", sec.Title)
			}
			cands := dupCandidates(sec.Body)
			if len(cands) != len(tc.want)/2 {
				t.Fatalf("candidates = %q\n%s", cands, sec.Body)
			}
			for i, c := range cands {
				if !dupCandidateWants(c, tc.want[2*i], tc.want[2*i+1]) {
					t.Errorf("candidate %d = %q, want %q covered by %q", i, c, tc.want[2*i], tc.want[2*i+1])
				}
			}
		})
	}
}

func TestDuplicateTestsCandidatesBeyondOverlayLimit(t *testing.T) {
	var a, b []int
	for i := 1; i <= 25; i++ {
		a = append(a, i)
	}
	for i := 1; i <= 20; i++ {
		b = append(b, i)
	}
	h := duplicateHarness(t)
	sec := duplicateSection(t, h, dupMut("TestNewA", a...)+"\n"+dupMut("TestNewB", b...))
	if sec == nil {
		t.Fatal("no section")
	}
	cands := dupCandidates(sec.Body)
	if len(cands) != 1 || !dupCandidateWants(cands[0], "TestNewB", "TestNewA") {
		t.Fatalf("candidates = %q\n%s", cands, sec.Body)
	}
}

func TestDuplicateTestsSectionInReviewerBrief(t *testing.T) {
	h := ucsReviewerHarness(t, map[string]string{
		"internal/x/x.go":      "package x\n\nfunc A() int { return 1 }\n",
		"internal/x/x_test.go": "package x\n\nimport \"testing\"\n\nfunc TestOld(t *testing.T) {}\n\nfunc TestNewA(t *testing.T) {}\n\nfunc TestNewB(t *testing.T) {}\n",
	}, "internal/x/x.go\x00internal/x/x_test.go\x00", func(W string) []clitest.Route {
		return []clitest.Route{
			baseOverlayShow(W, "internal/x/x.go", "package x\n"),
			baseOverlayShow(W, "internal/x/x_test.go", "package x\n\nimport \"testing\"\n\nfunc TestOld(t *testing.T) {}\n"),
		}
	})
	h.runner.script = func(req Request, n int) (Result, error) {
		if req.Role == RoleImplementer {
			report := strings.Replace(implReport, "\n## Owner needed", "\n"+dupMut("TestNewA", 3)+"\n"+dupMut("TestNewB", 3, 4)+"\n## Owner needed", 1)
			return Result{Exit: ExitOK, Session: "sess-impl", Report: report}, nil
		}
		return Result{}, nil
	}
	requireState(t, h.start(), runrec.StateAwaitingApproval)
	seen := false
	for _, req := range h.runner.requests() {
		if strings.Contains(req.Brief, "## Possible duplicate tests") {
			if req.Role != RoleReviewer {
				t.Errorf("%s brief holds Possible duplicate tests", req.Role)
			}
			seen = true
			if !strings.Contains(req.Brief, "TestNewA") || !strings.Contains(req.Brief, "TestNewB") {
				t.Errorf("reviewer brief lacks test names:\n%s", req.Brief)
			}
		}
	}
	if !seen {
		t.Fatal("no brief holds Possible duplicate tests")
	}
}
