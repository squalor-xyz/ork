// SPDX-License-Identifier: GPL-3.0-or-later

package engine

import (
	"context"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/squalor-xyz/ork/internal/clitest"
	"github.com/squalor-xyz/ork/internal/runrec"
)

// S2076: in a project that is a subfolder of its repository, the slicer calls
// that read or write the branch's tracking run in the project's folder of the
// worktree (CheckDir). The worktree root has no .slicer, so slicer there would
// find the main checkout's.

// slicerRootOf is the --root value of a slicer call, or "" when it has none.
func slicerRootOf(args []string) string {
	for i := 0; i+1 < len(args); i++ {
		if args[i] == "--root" {
			return args[i+1]
		}
	}
	return ""
}

func TestRoundCheckJudgesTheBranchInASubfolderProject(t *testing.T) {
	const red = `{"ok":false,"stale_render":[],"stale_sync":[],"problems":["ROADMAP.md is out of date"],"warnings":[]}`
	h := monorepoHarnessRoutes(t, true, func(P, W string) []clitest.Route {
		return []clitest.Route{{Tool: "slicer", Args: []string{"check", "--json", "--root", subfolderOf(W)}, Stdout: red, Exit: 1}}
	})
	rec := h.start().Snapshot()
	if len(rec.Checks) == 0 || rec.Checks[0].OK {
		t.Fatalf("the round check is green, want the red from the project folder: %+v", rec.Checks)
	}
	for _, c := range h.calls("slicer", "check") {
		if got := slicerRootOf(c); got == h.W {
			t.Errorf("slicer check ran at the worktree root: %v", c)
		}
	}
	t.Logf("slicer check root = CheckDir")
}

func TestStaleRenderRendersTheBranchFolderInASubfolderProject(t *testing.T) {
	h := monorepoHarnessRoutes(t, true, func(P, W string) []clitest.Route {
		cd := subfolderOf(W)
		return []clitest.Route{redThenGreenSlicerCheck(cd, staleRenderJSON), renderRoute(cd, 0)}
	})
	rec := requireState(t, h.start(), runrec.StateAwaitingApproval)
	if got, want := h.runner.roles(), []string{"implementer-1", "reviewer-1", "gate-1"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("roles %v, want %v: no fix round", got, want)
	}
	// One render from setup, one from the stale round, both in the project folder.
	renders := h.calls("slicer", "render")
	if len(renders) != 2 {
		t.Errorf("slicer render ran %d times, want 2", len(renders))
	}
	for _, c := range renders {
		if got := slicerRootOf(c); got != subfolderOf(h.W) {
			t.Errorf("slicer render ran at %q, want the project folder: %v", got, c)
		}
	}
	if len(rec.Checks) != 2 || rec.Checks[0].OK || !rec.Checks[1].OK {
		t.Fatalf("checks: %+v, want a red stale check then a green re-check", rec.Checks)
	}
}

func TestLandingRenderUsesTheCheckDirInASubfolderProject(t *testing.T) {
	// The project's folder is in the base and so in the worktree, as in a real checkout.
	setup := func(t *testing.T) *landEnv {
		env := newLandEnv(t, subProject(monorepoSub))
		writeFile(t, filepath.Join(env.P, monorepoSub, "README.md"), "p\n")
		gitRun(t, env.P, "add", "-A")
		gitRun(t, env.P, "commit", "-q", "-m", "the project")
		gitRun(t, env.W, "merge", "--ff-only", "main")
		return env
	}
	renders := func(t *testing.T, env *landEnv) {
		t.Helper()
		cd := subfolderOf(env.W)
		var n int
		for _, l := range env.log("slicer.log") {
			if !strings.HasPrefix(l, "render ") {
				continue
			}
			n++
			if !strings.HasSuffix(l, " --root "+cd) {
				t.Errorf("landing render ran elsewhere, want the project folder %q: %s", cd, l)
			}
		}
		if n == 0 {
			t.Error("no landing render ran")
		}
	}
	t.Run("merge in progress", func(t *testing.T) {
		env := setup(t)
		env.moveBase("base.txt", "from main\n") // the base moves, so the landing merges it in
		env.approve()
		requireState(t, env.e, runrec.StateCommitted)
		renders(t, env)
	})
	t.Run("retry after a failed render", func(t *testing.T) {
		env := setup(t)
		env.moveBase("base.txt", "from main\n")
		writeFile(t, filepath.Join(env.fakes, "render-fails"), "")
		env.approve()
		requireState(t, env.e, runrec.StatePaused)
		if err := env.e.Retry(context.Background()); err != nil {
			t.Fatal(err)
		}
		requireState(t, env.e, runrec.StateCommitted)
		renders(t, env)
	})
}

func TestSliceReadsUseTheCheckDirInASubfolderProject(t *testing.T) {
	h := monorepoHarness(t, true, v13)
	outcomeRunner(h, "Verified engine behavior.")
	e := h.start()
	requireState(t, e, runrec.StateAwaitingApproval)
	if err := e.Approve(context.Background()); err != nil {
		t.Fatal(err)
	}
	requireState(t, e, runrec.StateCommitted)
	cd := subfolderOf(h.W)
	reads := []string{"show", "config", "goals", "list", "note", "done", "check"}
	seen := map[string]bool{}
	relay := 0
	for _, c := range h.fake.CallsTo("slicer") {
		if len(c.Args) == 0 {
			continue
		}
		// adj 1330: the relay-run ledger calls keep their current root, not the project folder.
		// RelayAnswerGet does not run in this flow; its root is the same worktree root (ledger.go).
		if c.Args[0] == "relay-run" {
			relay++
			if slicerRootOf(c.Args) == cd {
				t.Errorf("%v runs at the project folder, want the ledger's current root", c.Args)
			}
			continue
		}
		if !slices.Contains(reads, c.Args[0]) {
			continue
		}
		root := slicerRootOf(c.Args)
		if root == h.P {
			continue // ork's cited-paths read stays on the main checkout (adj 1029)
		}
		if root != cd {
			t.Errorf("%v runs at %q, want the project folder %q", c.Args, root, cd)
		}
		seen[c.Args[0]] = true
	}
	if relay == 0 {
		t.Error("no relay-run call ran, so the adj 1330 limit went unchecked")
	}
	for _, sub := range []string{"show", "config", "note", "done", "check"} {
		if !seen[sub] {
			t.Errorf("no slicer %s call ran at the project folder", sub)
		}
	}
}

// S2076 (adj 1305): the finish step ork prints names the project folder in each
// slicer command, because the role runs the printed commands at the worktree root.
func TestFinishStepPrintsTheProjectFolderInASubfolderProject(t *testing.T) {
	for _, mode := range []string{"done", "handoff"} {
		t.Run(mode, func(t *testing.T) {
			h := monorepoHarnessRoutes(t, true, func(P, W string) []clitest.Route {
				return []clitest.Route{{Tool: "slicer", Args: []string{"config", "implement_finish", "--json", "--root", subfolderOf(W)}, Stdout: `{"key":"implement_finish","value":"` + mode + `"}`}}
			})
			e := h.start()
			if err := e.Approve(context.Background()); err != nil {
				t.Fatal(err)
			}
			requireState(t, e, runrec.StateCommitted)
			reqs := h.runner.requests()
			section := finishSection(t, reqs[len(reqs)-1].Brief)
			cd := subfolderOf(h.W)
			want := []string{"`slicer note S04 --root " + cd + " --text \"Describe the verified outcome\" --render`"}
			if mode == "done" {
				want = append(want, "`slicer done S04 --root "+cd+" --note \"Describe the verified outcome\" --render --check`")
			} else {
				want = append(want, "`slicer handoff S04 --root "+cd+" --render --check`")
			}
			for _, line := range want {
				if !strings.Contains(section, line) {
					t.Errorf("finish section lacks %s:\n%s", line, section)
				}
			}
		})
	}
}
