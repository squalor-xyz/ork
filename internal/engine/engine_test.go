// SPDX-License-Identifier: GPL-3.0-or-later

package engine

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/squalor-xyz/ork/internal/adjcli"
	"github.com/squalor-xyz/ork/internal/clirun"
	"github.com/squalor-xyz/ork/internal/clitest"
	"github.com/squalor-xyz/ork/internal/registry"
	"github.com/squalor-xyz/ork/internal/runrec"
)

func TestTreeFullContentSeesAnUntrackedEdit(t *testing.T) {
	h := launchTrackingHarness(t, false)
	e := &Engine{d: h.deps}
	path := filepath.Join(h.P, "new file.txt")
	writeFile(t, path, "before")
	before, err := e.treeFullContent(context.Background(), h.P)
	if err != nil {
		t.Fatal(err)
	}
	writeFile(t, path, "after")
	after, err := e.treeFullContent(context.Background(), h.P)
	if err != nil {
		t.Fatal(err)
	}
	if before == after {
		t.Fatal("untracked content edit did not change full fingerprint")
	}
}

func TestTreeFullContentAcceptsAnUntrackedRepository(t *testing.T) {
	h := launchTrackingHarness(t, false)
	nested := filepath.Join(h.P, "sub")
	writeFile(t, filepath.Join(nested, "new.txt"), "nested")
	gitRun(t, nested, "init", "-q")
	e := &Engine{d: h.deps}
	if _, err := e.treeFullContent(context.Background(), h.P); err != nil {
		t.Fatalf("untracked nested repository prevented fingerprinting: %v", err)
	}
}

// treeScenario shapes resumedTreeBriefWith. Beyond the role's own rounds 2 and
// 3: edit makes the implementer change the tree, legacy clears the round 2
// start fingerprint, fixRound runs an implementer round 3 between them,
// firstRound runs an implementer round 1 before the role's round 2, and a
// non-empty status replaces the fake slicer's status for the slice.
type treeScenario struct {
	edit, legacy, fixRound, firstRound bool
	status                             string
}

func resumedTreeBriefWith(t *testing.T, role string, sc treeScenario) string {
	t.Helper()
	edit, legacy, fixRound, status := sc.edit, sc.legacy, sc.fixRound, sc.status
	var opts []func(*harnessOpts)
	if status != "" {
		opts = append(opts, func(o *harnessOpts) {
			o.routesFor = func(_, W string) []clitest.Route {
				return []clitest.Route{{Tool: "slicer", Args: []string{"show", item, "--json", "--lean", "--root", W}, Stdout: fmt.Sprintf(`{"id":"S04","title":"Engine","status":%q}`, status)}}
			}
		})
	}
	h := launchTrackingHarness(t, false, opts...)
	gitRun(t, h.P, "worktree", "add", h.W, "-b", "brief-test")
	h.cfg.Lineup[RoleArchitect] = h.cfg.Lineup[RoleReviewer]
	e, err := New(context.Background(), h.deps, h.cfg)
	if err != nil {
		t.Fatal(err)
	}
	e.proj = h.proj
	if err := e.run.Update(func(r *runrec.Record) { r.Worktree = h.W; r.State = runrec.StateGate; r.Round = 2 }); err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(h.W, "new.txt"), "before")
	h.runner.script = func(req Request, _ int) (Result, error) {
		if req.Role == RoleImplementer && edit {
			writeFile(t, filepath.Join(h.W, "new.txt"), "after")
		}
		res := defaultResult(req)
		if req.Role == RoleArchitect {
			res.Report = cleanReview
		}
		return res, nil
	}
	run := func(role string, n int, resume bool) {
		t.Helper()
		r := round{role: role, n: n, state: runrec.StateGate}
		if resume {
			r.resumeFrom = []string{role}
		}
		out, err := e.runRound(context.Background(), r, nil)
		if err != nil || !out.ok {
			t.Fatalf("%s round %d: ok=%v err=%v record=%+v", role, n, out.ok, err, e.Snapshot())
		}
	}
	if sc.firstRound {
		run(RoleImplementer, 1, false)
	}
	run(role, 2, false)
	if legacy {
		if err := e.run.Update(func(r *runrec.Record) { r.Roles[len(r.Roles)-1].StartTreeSHA256 = "" }); err != nil {
			t.Fatal(err)
		}
	}
	if fixRound {
		run(RoleImplementer, 3, false)
	}
	run(role, 3, true)
	reqs := h.runner.requests()
	return reqs[len(reqs)-1].Brief
}

const (
	noFixRoundLine = "No fix round has run since then."
	fixRoundLine   = "A fix round ran after that report and left the tree unchanged."
)

// TestResumedBriefTreeLines runs each resumed-brief scenario once and checks
// every line it must and must not hold. A case named for two old tests ran the
// same scenario in both. The firstRound cases add an implementer round before
// the role's last report, which is not a fix round since it.
func TestResumedBriefTreeLines(t *testing.T) {
	const unchanged = "The tree is unchanged since round"
	const unchangedLine = unchanged + " 2, when you last reported."
	for _, tc := range []struct {
		name       string
		role       string
		sc         treeScenario
		has, lacks []string
	}{
		{"TestResumedGateBriefSaysTreeUnchanged and TestResumedGateBriefSaysFixRoundLeftTreeUnchanged/gate", RoleGate, treeScenario{fixRound: true}, []string{unchangedLine, fixRoundLine}, []string{noFixRoundLine}},
		{"TestResumedGateBriefSaysTreeUnchanged/reviewer", RoleReviewer, treeScenario{fixRound: true}, []string{unchangedLine}, nil},
		{"TestResumedGateBriefSaysTreeUnchanged/architect", RoleArchitect, treeScenario{fixRound: true}, []string{unchangedLine}, nil},
		{"TestResumedGateBriefOmitsUnchangedAfterAnEdit and TestResumedGateBriefOmitsFixRoundLineAfterAnEdit", RoleGate, treeScenario{edit: true, fixRound: true}, nil, []string{unchanged, fixRoundLine, noFixRoundLine}},
		{"TestResumedReviewerBriefSaysNoFixRoundRanAfterOwnerAnswer/firstRound=false", RoleReviewer, treeScenario{}, []string{unchanged + " 2", noFixRoundLine}, []string{fixRoundLine}},
		{"TestResumedReviewerBriefSaysNoFixRoundRanAfterOwnerAnswer/firstRound=true", RoleReviewer, treeScenario{firstRound: true}, []string{unchanged + " 2", noFixRoundLine}, []string{fixRoundLine}},
		{"TestResumedGateBriefSaysSliceDoneFromSlicerStatus/done", RoleGate, treeScenario{fixRound: true, status: "done"}, []string{"The slice is marked done."}, nil},
		{"TestResumedGateBriefSaysSliceDoneFromSlicerStatus/started", RoleGate, treeScenario{fixRound: true, status: "started"}, nil, []string{"The slice is marked done."}},
		{"TestResumedBriefWithoutStartFingerprintOmitsUnchanged", RoleGate, treeScenario{legacy: true, fixRound: true}, nil, []string{unchanged}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			brief := resumedTreeBriefWith(t, tc.role, tc.sc)
			for _, want := range tc.has {
				if !strings.Contains(brief, want) {
					t.Errorf("resumed brief lacks %q", want)
				}
			}
			for _, bad := range tc.lacks {
				if strings.Contains(brief, bad) {
					t.Errorf("resumed brief holds %q", bad)
				}
			}
		})
	}
}

// Launch tests use real git so assertions cover the commit and checkout contents.
func launchTrackingHarness(t *testing.T, subfolder bool, extra ...func(*harnessOpts)) *harness {
	t.Helper()
	h := newHarness(t, append([]func(*harnessOpts){func(o *harnessOpts) {
		o.routes = append(o.routes, clitest.Route{Tool: "slicer", Args: []string{"list"}, Prefix: true, Stdout: `[]`})
	}}, extra...)...)
	gitRun(t, h.P, "init", "-q", "-b", "main")
	if subfolder {
		h.proj.Path = filepath.Join(h.P, "project")
	}
	writeFile(t, filepath.Join(h.proj.Path, "seed.txt"), "seed\n")
	gitRun(t, h.P, "add", "-A")
	gitRun(t, h.P, "commit", "-qm", "seed")
	h.deps.GitBin = "git"
	return h
}

func launchTrackingSetup(t *testing.T, h *harness) *Engine {
	t.Helper()
	e, err := New(context.Background(), h.deps, h.cfg)
	if err != nil {
		t.Fatal(err)
	}
	e.proj = h.proj
	if err := e.setup(context.Background()); err != nil {
		t.Fatal(err)
	}
	return e
}

func TestLaunchTrackingItemOnly(t *testing.T) {
	for _, subfolder := range []bool{false, true} {
		t.Run(fmt.Sprint(subfolder), func(t *testing.T) {
			h := launchTrackingHarness(t, subfolder)
			paths := []string{".slicer/index.json", ".slicer/render/slices/S04.md", ".slicer/slices/S04.json"}
			// A promoted spec has never been committed; seed only index and render.
			for _, p := range paths[:2] {
				writeFile(t, filepath.Join(h.proj.Path, p), "old\n")
			}
			gitRun(t, h.P, "add", "-A")
			gitRun(t, h.P, "commit", "-qm", "tracking seed")
			before := gitRun(t, h.P, "rev-parse", "HEAD")
			for _, p := range paths {
				writeFile(t, filepath.Join(h.proj.Path, p), "edited\n")
			}
			for _, p := range []string{".slicer/slices/S05.json", ".slicer/config.json", "notes.txt"} {
				writeFile(t, filepath.Join(h.proj.Path, p), "owner\n")
				gitRun(t, h.proj.Path, "add", "--", p)
			}
			e := launchTrackingSetup(t, h)
			requireState(t, e, runrec.StateImplement)
			if got := gitRun(t, h.P, "log", "--format=%s", before+"..HEAD"); got != "Tracking edits on main before starting S04" {
				t.Errorf("launch commit = %q", got)
			}
			if got := gitRun(t, h.proj.Path, "diff-tree", "--no-commit-id", "--name-only", "-r", "HEAD", "--relative"); got != strings.Join(paths, "\n") {
				t.Errorf("committed paths = %q", got)
			}
			for _, p := range paths {
				base := e.Snapshot().Worktree
				if subfolder {
					base = filepath.Join(base, "project")
				}
				if b, err := os.ReadFile(filepath.Join(base, p)); err != nil || string(b) != "edited\n" {
					t.Errorf("worktree %s = %q, %v", p, b, err)
				}
			}
			if got := gitRun(t, h.proj.Path, "diff", "--cached", "--name-only", "--relative"); got != ".slicer/config.json\n.slicer/slices/S05.json\nnotes.txt" {
				t.Errorf("owner staged paths = %q", got)
			}
		})
	}
}

// A launch with no tracking edit on main commits nothing: main stays where it
// was and the owner's staged file stays staged.
func TestLaunchTrackingLeavesMainAlone(t *testing.T) {
	for _, tc := range []struct {
		name   string
		staged bool
	}{{"TestLaunchTrackingNonTracking", true}, {"TestLaunchTrackingClean", false}} {
		t.Run(tc.name, func(t *testing.T) {
			h := launchTrackingHarness(t, false)
			before := gitRun(t, h.P, "rev-parse", "HEAD")
			want := ""
			if tc.staged {
				writeFile(t, filepath.Join(h.P, "notes.txt"), "owner\n")
				gitRun(t, h.P, "add", "notes.txt")
				want = "A  notes.txt"
			}
			requireState(t, launchTrackingSetup(t, h), runrec.StateImplement)
			if got := gitRun(t, h.P, "rev-parse", "HEAD"); got != before {
				t.Errorf("main moved: %s", got)
			}
			if got := gitRun(t, h.P, "status", "--porcelain"); got != want {
				t.Errorf("owner status = %q, want %q", got, want)
			}
		})
	}
}

func TestLaunchTrackingCommitFailure(t *testing.T) {
	h := launchTrackingHarness(t, false)
	before := gitRun(t, h.P, "rev-parse", "HEAD")
	writeFile(t, filepath.Join(h.P, ".slicer/slices/S04.json"), "edited\n")
	// A local hook fails the real git commit with multiline output.
	hook := filepath.Join(h.P, ".git/hooks/pre-commit")
	writeFile(t, hook, "#!/bin/sh\necho called >> \"$0.calls\"\nprintf 'commit failed\\nsecond line\\n' >&2\nexit 1\n")
	if err := os.Chmod(hook, 0o755); err != nil {
		t.Fatal(err)
	}
	e := launchTrackingSetup(t, h)
	if got := gitRun(t, h.P, "rev-parse", "HEAD"); got != before {
		t.Errorf("failed hook moved HEAD: %s", got)
	}
	if calls, err := os.ReadFile(hook + ".calls"); err != nil || string(calls) != "called\n" {
		t.Errorf("commit hook calls %q, %v; want one", calls, err)
	}
	rec := requireState(t, e, runrec.StatePaused)
	if !strings.Contains(rec.Reason, "second line") {
		t.Errorf("commit hook output missing: %q", rec.Reason)
	}
	if rec.Pending == nil || rec.Pending.State != runrec.StateSetup || !strings.Contains(rec.Reason, "git commit:") || strings.Contains(rec.Reason, "\n") {
		t.Errorf("launch failure: %+v", rec)
	}
	if _, err := os.Stat(rec.Worktree); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("worktree exists after failed commit: %v", err)
	}
}

func TestEngineRecordsWaveName(t *testing.T) {
	h := newHarness(t)
	h.cfg.Wave = "wave-20261101-120000-abcd"
	h.cfg.WaveName = "pair-a"
	e, err := New(context.Background(), h.deps, h.cfg)
	if err != nil {
		t.Fatal(err)
	}
	if rec := e.Snapshot(); rec.WaveName != "pair-a" || rec.Wave != "wave-20261101-120000-abcd" {
		t.Fatalf("wave lost: %+v", rec)
	}
	h2 := newHarness(t)
	e2, err := New(context.Background(), h2.deps, h2.cfg)
	if err != nil {
		t.Fatal(err)
	}
	if e2.Snapshot().WaveName != "" {
		t.Fatal("a run with no wave name got one")
	}
}

func TestGateWalkStartsAtTheReviewersSeedRow(t *testing.T) {
	a := runrec.LineupEntry{Vendor: "claude", Model: "opus", Effort: "high"}
	b := runrec.LineupEntry{Vendor: "codex", Model: "sol", Effort: "medium"}
	chain := []runrec.LineupEntry{a, b, a}
	for _, copied := range []bool{false, true} {
		name := "inherited-lineup"
		if copied {
			name = "copied-lineup"
		}
		t.Run(name, func(t *testing.T) {
			for _, exit := range []ExitClass{ExitOK, ExitRateLimited, ExitError, ExitOutOfCredits} {
				t.Run(string(exit), func(t *testing.T) {
					rec := runrec.Record{
						Lineup: map[string][]runrec.LineupEntry{RoleReviewer: chain},
						Roles: []runrec.RoleRecord{
							{Role: RoleReviewer, Vendor: a.Vendor, Model: a.Model, Effort: a.Effort, Exit: string(ExitRateLimited)},
							{Role: RoleReviewer, Vendor: b.Vendor, Model: b.Model, Effort: b.Effort, Exit: string(ExitRateLimited)},
							{Role: RoleReviewer, Vendor: a.Vendor, Model: a.Model, Effort: a.Effort, Exit: string(ExitOK)},
						},
					}
					if copied {
						rec.Lineup[RoleGate] = append([]runrec.LineupEntry(nil), chain...)
					}
					if got := currentEntry(rec, RoleGate, 1); got != 2 {
						t.Fatalf("gate seed row %d, want 2", got)
					}
					rec.Roles = append(rec.Roles, runrec.RoleRecord{Role: RoleGate, Vendor: a.Vendor, Model: a.Model, Effort: a.Effort, Exit: string(exit)})
					want := 2
					if exit != ExitOK {
						want = len(chain)
					}
					if got := currentEntry(rec, RoleGate, 1); got != want {
						t.Fatalf("gate row after %s = %d, want %d; must not replay rows before the reviewer seed", exit, got, want)
					}
				})
			}
		})
	}
}

func TestHappyPathReachesAwaitingApproval(t *testing.T) {
	h := newHarness(t)
	e := h.start()
	rec := requireState(t, e, runrec.StateAwaitingApproval)

	// setup, implement, checks, review, gate (lite, resumed reviewer)
	if got, want := h.runner.roles(), []string{"implementer-1", "reviewer-1", "gate-1"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("role rounds %v, want %v", got, want)
	}
	reqs := h.runner.requests()
	impl, rev, gate := reqs[0], reqs[1], reqs[2]
	if impl.Resume != "" || impl.ReadOnly || !reflect.DeepEqual(impl.Allowlist, append(PinGitC(DefaultImplementerAllowlist("go test ./..."), h.W), ImplementerGoRun(h.W, impl.TMPDir)...)) {
		t.Errorf("implementer request: %+v", impl)
	}
	// S586 (adj 579): the launch pins the implementer's git -C entries to the
	// run's worktree.
	if !slices.Contains(impl.Allowlist, "Bash(git -C "+h.W+" status*)") || slices.Contains(impl.Allowlist, "Bash(git -C * status*)") {
		t.Errorf("implementer allowlist is not pinned to %s: %q", h.W, impl.Allowlist)
	}
	if !slices.Contains(impl.Allowlist, "Bash(go -C "+h.W+" test*)") {
		t.Errorf("implementer Go allowlist is not pinned to %s: %q", h.W, impl.Allowlist)
	}
	for _, entry := range impl.Allowlist {
		if strings.Contains(entry, "go -C *") {
			t.Errorf("unpinned Go entry %s", entry)
		}
	}
	if rev.Resume != "" || !rev.ReadOnly || len(rev.Allowlist) != 0 {
		t.Errorf("reviewer request: %+v", rev)
	}
	if gate.Resume != "sess-reviewer" || !gate.ReadOnly || len(gate.Allowlist) != 0 {
		t.Errorf("the gate must resume the reviewer's session, read-only: %+v", gate)
	}
	for _, r := range reqs {
		wantTemp := filepath.Join(h.store.RunDir(rec.ID), "tmp", r.Role+"-1")
		if r.TempDir != wantTemp {
			t.Errorf("%s temp dir %q, want %q", r.Role, r.TempDir, wantTemp)
		}
		if info, err := os.Stat(r.TempDir); err != nil || !info.IsDir() {
			t.Errorf("%s temp directory does not exist: %v", r.Role, err)
		}
		if r.Worktree != h.W || r.Round != 1 {
			t.Errorf("%s: worktree %q round %d", r.Role, r.Worktree, r.Round)
		}
		if want := filepath.Join(h.store.RunDir(rec.ID), r.Role+"-1.md"); r.ReportPath != want {
			t.Errorf("%s report path %q, want %q", r.Role, r.ReportPath, want)
		}
		if !strings.HasPrefix(r.Brief, "Role: "+r.Role+". Contract: relay v13\n") || !strings.Contains(r.Brief, `"id":"S04"`) || !strings.Contains(r.Brief, "Shell: zsh on darwin.") {
			t.Errorf("%s brief is missing its parts:\n%.300s", r.Role, r.Brief)
		}
	}
	// A role that is not resumed gets the earlier reports; a resumed one has them.
	if strings.Contains(impl.Brief, "## Earlier reports") || !strings.Contains(rev.Brief, "## Earlier reports\n\n### implementer-1\n\nDiff stat.") {
		t.Errorf("earlier reports: implementer brief has them: %v; reviewer brief lacks the implementer report", strings.Contains(impl.Brief, "## Earlier reports"))
	}
	if strings.Contains(gate.Brief, "## Earlier reports") || !strings.Contains(gate.Brief, "## Gate") || !strings.Contains(gate.Brief, "VERDICT: PASS") {
		t.Errorf("a resumed gate gets the gate criteria and no earlier reports")
	}
	if impl.Vendor != "claude" || impl.Model != "sonnet" || impl.Effort != "high" || rev.Model != "opus" || gate.Model != "opus" {
		t.Errorf("lineup not applied: %+v %+v %+v", impl, rev, gate)
	}
	if rec.Contract != 12 || rec.Item != item || rec.Worktree != h.W || rec.Branch != item || rec.RelayRun != "run-1" || rec.Project != "ork" {
		t.Errorf("record: %+v", rec)
	}
	if len(rec.Roles) != 3 || len(rec.Checks) != 1 || !rec.Checks[0].OK || rec.Checks[0].Command != "go test ./..." {
		t.Errorf("roles %d, checks %+v", len(rec.Roles), rec.Checks)
	}
	if len(h.checks.calls) != 1 || h.checks.calls[0] != h.W+"|go test ./..." {
		t.Errorf("check command calls: %v", h.checks.calls)
	}
	for i, role := range rec.Roles {
		if role.PGID != 4000+i || role.Session == "" || role.Exit != "ok" || role.Running() || role.Tokens != 1000 || role.Report == "" || role.Step == "" {
			t.Errorf("role record %d: %+v", i, role)
		}
	}
	if len(h.calls("slicer", "relay-run", "end")) != 0 || rec.Commit != nil {
		t.Errorf("the run must not end or commit before the owner approves")
	}
	if got := h.readReport(rec, "implementer-1.md"); got != implReport {
		t.Errorf("report file %q", got)
	}
}

func TestSetupRunsGitWorktreeAddAndExcludesTheWorktreeDirectory(t *testing.T) {
	h := newHarness(t)
	h.start()
	git := h.fake.CallsTo("git")
	add := h.calls("git", "-C", h.P, "worktree", "add")
	if len(git) == 0 || join(git[0].Args) != "-C "+h.P+" rev-parse --git-path info/exclude" || len(add) != 1 || join(add[0]) != "-C "+h.P+" worktree add "+h.W+" -b S04" {
		t.Fatalf("git calls: %+v", git)
	}
	b, err := os.ReadFile(filepath.Join(h.P, ".git", "info", "exclude"))
	if err != nil || string(b) != ".worktrees/\n" {
		t.Fatalf("info/exclude: %q, %v", b, err)
	}
	begin := h.calls("slicer", "relay-run", "begin")
	if len(begin) != 1 || join(begin[0]) != "relay-run begin S04 --worktree "+h.W+" --json --root "+h.W {
		t.Fatalf("begin: %v", begin)
	}
}

func TestSetupPatternsAreApplied(t *testing.T) {
	h := newHarness(t, func(o *harnessOpts) {
		o.project = func(p *registry.Project) { p.WorktreePattern = "wt/{id}-x"; p.BranchPattern = "feat/{id}" }
	})
	e := h.start()
	rec := requireState(t, e, runrec.StateAwaitingApproval)
	wt := filepath.Join(h.P, "wt", "S04-x")
	if h.W != wt {
		t.Fatalf("harness worktree %q", h.W)
	}
	add := h.calls("git", "-C", h.P, "worktree")
	if len(add) != 1 || !reflect.DeepEqual(add[0], []string{"-C", h.P, "worktree", "add", wt, "-b", "feat/S04"}) {
		t.Fatalf("worktree add: %v", add)
	}
	if rec.Worktree != wt || rec.Branch != "feat/S04" {
		t.Fatalf("record: %q %q", rec.Worktree, rec.Branch)
	}
	// An absolute pattern is used as it is.
	if got := worktreePath(registry.Project{Path: "/p", WorktreePattern: "/elsewhere/{id}"}, "S04"); got != "/elsewhere/S04" {
		t.Errorf("absolute pattern: %q", got)
	}
	if got := worktreePath(registry.Project{Path: "/p"}, "S04"); got != "/p/.worktrees/S04" {
		t.Errorf("default pattern: %q", got)
	}
	if got := branchName(registry.Project{}, "S04"); got != "S04" {
		t.Errorf("default branch: %q", got)
	}
}

func TestSetupAddsTheExcludeLineOnlyWhenMissing(t *testing.T) {
	for name, tc := range map[string]struct{ before, after string }{
		"no file":             {"", ".worktrees/\n"},
		"empty file":          {"\n", "\n.worktrees/\n"},
		"other lines":         {"*.log\n", "*.log\n.worktrees/\n"},
		"no trailing newline": {"*.log", "*.log\n.worktrees/\n"},
		"already there":       {"a\n.worktrees/\nb\n", "a\n.worktrees/\nb\n"},
		"already, slashed":    {"/.worktrees/\n", "/.worktrees/\n"},
		"already, bare":       {".worktrees\n", ".worktrees\n"},
		"commented":           {"# .worktrees/\n", "# .worktrees/\n.worktrees/\n"},
	} {
		t.Run(name, func(t *testing.T) {
			before := tc.before
			h := newHarness(t, func(o *harnessOpts) {
				if name != "no file" {
					o.exclude = &before
				}
			})
			h.start()
			b, _ := os.ReadFile(filepath.Join(h.P, ".git", "info", "exclude"))
			if string(b) != tc.after {
				t.Fatalf("exclude file %q, want %q", b, tc.after)
			}
			var excludeWrites int
			for _, w := range h.runWrites() {
				if w.Tool == "git" && len(w.Argv) > 0 && w.Argv[0] == "exclude" {
					excludeWrites++
				}
			}
			if want := map[bool]int{true: 1, false: 0}[tc.before != tc.after]; excludeWrites != want {
				t.Fatalf("%d exclude writes in writes[], want %d", excludeWrites, want)
			}
		})
	}
}

func (h *harness) runWrites() []runrec.Write {
	runs, _ := h.store.List()
	if len(runs) == 0 {
		return nil
	}
	return runs[len(runs)-1].Snapshot().Writes
}

func TestEveryRoleRoundIsALedgerStepUnderTheOrchestratorStepOrkOwns(t *testing.T) {
	h := newHarness(t)
	h.start()
	steps := h.steps()
	if len(steps) != 8 {
		t.Fatalf("%d step calls: %+v", len(steps), steps)
	}
	orch := steps[0]
	if orch.Role != "orchestrator" || orch.Agent != "ork" || orch.Vendor != "" || orch.Model != "" || orch.Reasoning != "" || orch.Parent != "" || orch.Phase != "start" || orch.Task != "S04 orchestrator" {
		t.Errorf("orchestrator step: %+v", orch)
	}
	// Step ids are the call ordinals: orchestrator 1, implementer 2 (done is
	// call 3), reviewer 4 (done 5), gate 6 (done 7).
	for i, want := range []struct{ role, task, id string }{
		{"implementer", "S04 implementer", "2"}, {"reviewer", "S04 reviewer", "4"}, {"gate", "S04 gate", "6"},
	} {
		start, done := steps[1+2*i], steps[2+2*i]
		if start.Role != want.role || start.Phase != "start" || start.Parent != "1" || start.Task != want.task || start.Agent == "" {
			t.Errorf("%s start: %+v", want.role, start)
		}
		if done.Phase != "done" || done.Step != want.id || done.Role != "" || done.Parent != "" {
			t.Errorf("%s done: %+v (want phase done on step %s)", want.role, done, want.id)
		}
	}
	if s := steps[1]; s.Vendor != "claude" || s.Model != "sonnet" || s.Reasoning != "high" {
		t.Errorf("implementer step lineup: %+v", s)
	}
	rec := h.engineRecord()
	if rec.OrchestratorStep != "1" || rec.Roles[0].Step != "2" || rec.Roles[1].Step != "4" || rec.Roles[2].Step != "6" {
		t.Errorf("step ids in the record: %q %+v", rec.OrchestratorStep, rec.Roles)
	}
}

func (h *harness) engineRecord() runrec.Record {
	runs, err := h.store.List()
	if err != nil || len(runs) == 0 {
		h.t.Fatalf("no run record: %v", err)
	}
	return runs[len(runs)-1].Snapshot()
}

func TestAFailedRoleStepIsMarkedFail(t *testing.T) {
	h := newHarness(t)
	h.runner.script = func(req Request, n int) (Result, error) {
		return Result{Exit: ExitError, Report: implReport}, nil
	}
	e := h.start()
	requireState(t, e, runrec.StateStopped)
	steps := h.steps()
	last := steps[len(steps)-1]
	if last.Phase != "fail" || last.Step != "2" {
		t.Fatalf("the implementer step must end with phase fail: %+v", steps)
	}
}

func TestLedgerBeginFailureIsAdvisory(t *testing.T) {
	var h *harness
	h = newHarness(t)
	failBegin := clitest.Route{Tool: "slicer", Args: []string{"relay-run", "begin"}, Prefix: true,
		Stdout: `{"error":{"code":"state","message":"no ledger","command":"relay-run"}}`, Exit: 3}
	h = newHarness(t, func(o *harnessOpts) { o.routes = []clitest.Route{failBegin} })
	e := h.start()
	rec := requireState(t, e, runrec.StateAwaitingApproval)
	if rec.RelayRun != "" || len(h.calls("slicer", "relay-run", "step")) != 0 {
		t.Fatalf("without a run id nothing can be recorded: %+v", rec)
	}
	if got := h.runner.roles(); len(got) != 3 {
		t.Fatalf("the relay must go on: %v", got)
	}
	var failed int
	for _, w := range rec.Writes {
		if w.Tool == "slicer" && w.Exit == 3 && w.Code == "state" {
			failed++
		}
	}
	if failed != 1 {
		t.Fatalf("the failed begin must still be in writes[]: %+v", rec.Writes)
	}
}

func TestRedChecksSendTheImplementerBackWithoutSpendingAReview(t *testing.T) {
	h := newHarness(t)
	red := CheckOutput{OK: false, Output: "--- FAIL: TestGate\n    gate_test.go:12: boom\nFAIL\n"}
	h.checks.outputs = []CheckOutput{red, red, {OK: true, Output: "ok\n"}}
	e := h.start()
	rec := requireState(t, e, runrec.StateAwaitingApproval)
	if got, want := h.runner.roles(), []string{"implementer-1", "implementer-2", "reviewer-2", "gate-2"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("role rounds %v, want %v", got, want)
	}
	fix := h.runner.requests()[1]
	if fix.Resume != "sess-implementer" {
		t.Errorf("the fix round resumes the implementer: %+v", fix.Resume)
	}
	if !strings.Contains(fix.Brief, "--- FAIL: TestGate") || !strings.Contains(fix.Brief, "gate_test.go:12: boom") {
		t.Errorf("the failing output is not in the brief:\n%s", fix.Brief)
	}
	if len(rec.Checks) != 2 || rec.Checks[0].OK || !rec.Checks[1].OK || rec.Checks[0].Round != 1 || rec.Checks[1].Round != 2 {
		t.Errorf("checks: %+v", rec.Checks)
	}
	if rec.Checks[0].Log != "checks-1.log" || !strings.Contains(h.readReport(rec, "checks-1.log"), "boom") {
		t.Errorf("check log: %+v", rec.Checks[0])
	}
	if rec.Round != 2 || rec.Fails != 0 {
		t.Errorf("round %d, fails %d", rec.Round, rec.Fails)
	}
	if steps := h.steps(); steps[3].Task != "S04 implementer fix round 1" {
		t.Errorf("fix round task: %+v", steps[3])
	}
}

// roundCheckHarness is a harness whose project names a round check command
// "fast" beside the check command "full" (S285, *proposed*).
func roundCheckHarness(t *testing.T) *harness {
	t.Helper()
	toolsOnPath(t, "full", "fast")
	return newHarness(t, serialHarness, func(o *harnessOpts) {
		o.project = func(p *registry.Project) { p.CheckCommand, p.RoundCheckCommand = "full", "fast" }
	})
}

// toolsOnPath puts an executable of each name on PATH, so a check command that
// is only a name passes the setup verification (S295, *proposed*). The fake
// check function runs in its place, so the tools never run.
func toolsOnPath(t *testing.T, names ...string) {
	t.Helper()
	serial(t)
	dir := t.TempDir()
	for _, name := range names {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("#!/bin/sh\n"), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
}

// ranCommands is the command of each project check call, in order.
func (h *harness) ranCommands() []string {
	var out []string
	for _, c := range h.checks.calls {
		_, command, _ := strings.Cut(c, "|")
		out = append(out, command)
	}
	return out
}

func TestRoundCheckCommandUnsetChangesNothing(t *testing.T) {
	h := newHarness(t)
	red := CheckOutput{OK: false, Output: "--- FAIL: TestGate\nFAIL\n"}
	h.checks.outputs = []CheckOutput{red, red, {OK: true, Output: "ok\n"}}
	e := h.start()
	rec := requireState(t, e, runrec.StateAwaitingApproval)
	// Red twice (the S239 rerun), then green after the fix round: the one
	// command, and no check row or log besides checks-N.log.
	if got, want := h.ranCommands(), []string{"go test ./...", "go test ./...", "go test ./..."}; !reflect.DeepEqual(got, want) {
		t.Errorf("commands %v, want %v", got, want)
	}
	if len(rec.Checks) != 2 {
		t.Fatalf("checks: %+v", rec.Checks)
	}
	for i, c := range rec.Checks {
		if c.Command != "go test ./..." || c.Log != fmt.Sprintf("checks-%d.log", i+1) {
			t.Errorf("check %d: %+v", i, c)
		}
		if log := h.readReport(rec, c.Log); !strings.HasPrefix(log, "$ go test ./...\n") {
			t.Errorf("log %s starts %.40q", c.Log, log)
		}
	}
	if got, want := h.runner.roles(), []string{"implementer-1", "implementer-2", "reviewer-2", "gate-2"}; !reflect.DeepEqual(got, want) {
		t.Errorf("role rounds %v, want %v", got, want)
	}
}

// S1561 (*proposed*): the round check is red when a test the slice's Failing
// tests names is declared nowhere in a Go worktree; the line is in the check
// log and in the next implementer brief. Once the function is written the round
// goes on to review.
func TestRoundCheckFailsOnAMissingNamedTest(t *testing.T) {
	const line = "Failing tests names TestNotWritten, which no _test.go file in the worktree declares."
	h := newHarness(t, func(o *harnessOpts) {
		o.routesFor = func(P, W string) []clitest.Route {
			routes := []clitest.Route{{Tool: "slicer", Args: []string{"show", item, "--json", "--lean", "--root", W},
				Stdout: sectionsSliceJSON(t, item, [2]string{"Failing tests", "- `TestNotWritten` (`x_test.go`, new): fails."})}}
			return append(routes, presentWorktreeRoutes(P, W)...)
		}
	})
	writeFile(t, filepath.Join(h.W, "go.mod"), "module github.com/x/y\n\ngo 1.27\n")
	h.runner.script = func(req Request, n int) (Result, error) {
		if req.Role == RoleImplementer && req.Round == 2 {
			writeFile(t, filepath.Join(h.W, "x_test.go"), "package y\n\nfunc TestNotWritten(t *testing.T) {}\n")
		}
		return Result{}, nil
	}
	rec := requireState(t, h.start(), runrec.StateAwaitingApproval)
	if got, want := h.runner.roles(), []string{"implementer-1", "implementer-2", "reviewer-2", "gate-2"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("role rounds %v, want %v: no review for the round without the test", got, want)
	}
	if len(rec.Checks) < 2 || rec.Checks[0].OK || !rec.Checks[1].OK {
		t.Fatalf("checks: %+v", rec.Checks)
	}
	if log := h.readReport(rec, "checks-1.log"); !strings.HasSuffix(strings.TrimRight(log, "\n"), line) {
		t.Errorf("the round 1 log does not end with %q:\n%s", line, log)
	}
	if log := h.readReport(rec, "checks-2.log"); strings.Contains(log, "Failing tests names") {
		t.Errorf("the round 2 log names a test:\n%s", log)
	}
	if brief := h.runner.requests()[1].Brief; !strings.Contains(brief, line) {
		t.Errorf("the fix brief lacks %q:\n%.3000s", line, brief)
	}
}

// goFmtHarness is a harness whose round changes the paths in changed against the
// merge base. extra, when not nil, gives routes that answer before the defaults.
func goFmtHarness(t *testing.T, extra func(W string) []clitest.Route, changed ...string) *harness {
	t.Helper()
	return goFmtProjectHarness(t, nil, extra, changed...)
}

// goFmtProjectHarness is goFmtHarness with project, when not nil, set on the project.
func goFmtProjectHarness(t *testing.T, project func(*registry.Project), extra func(W string) []clitest.Route, changed ...string) *harness {
	t.Helper()
	return newHarness(t, func(o *harnessOpts) {
		o.project = project
		o.routesFor = func(P, W string) []clitest.Route {
			var routes []clitest.Route
			if extra != nil {
				routes = extra(W)
			}
			routes = append(routes,
				clitest.Route{Tool: "git", Args: []string{"-C", W, "merge-base", "main", "HEAD"}, Stdout: "base\n"},
				diffRouteExact(W, "base", changed...),
				clitest.Route{Tool: "git", Args: []string{"-C", W, "ls-files", "--others", "--exclude-standard", "-z", "--full-name"}},
			)
			return append(routes, presentWorktreeRoutes(P, W)...)
		}
	})
}

// gofmtCalls is the check commands that ran gofmt, in order.
func gofmtCalls(h *harness) []string {
	var out []string
	for _, call := range h.checks.calls {
		if _, command, _ := strings.Cut(call, "|"); strings.HasPrefix(command, "gofmt") {
			out = append(out, command)
		}
	}
	return out
}

// vetCalls is the cross-OS vet commands that ran, in order (S1406).
func vetCalls(h *harness) []string {
	var out []string
	for _, call := range h.checks.calls {
		if _, command, _ := strings.Cut(call, "|"); strings.HasPrefix(command, "GOOS=") {
			out = append(out, command)
		}
	}
	return out
}

// S1388 (*proposed*): a round check in a Go worktree is red when gofmt -l lists a
// changed Go file. The line names the file in the check log and in the next fix
// brief, and the round goes on to review once the file is formatted.
func TestRoundCheckFailsOnAnUnformattedGoFile(t *testing.T) {
	const line = "gofmt -l lists x.go; run gofmt -w on it."
	h := goFmtHarness(t, nil, "x.go")
	writeFile(t, filepath.Join(h.W, "go.mod"), "module github.com/x/y\n\ngo 1.27\n")
	writeFile(t, filepath.Join(h.W, "x.go"), "package y\n")
	h.checks.outputs = []CheckOutput{
		{OK: true, Output: "ok\n"}, {OK: true, Output: "x.go\n"},
		{OK: true, Output: "ok\n"}, {OK: true},
	}
	rec := requireState(t, h.start(), runrec.StateAwaitingApproval)
	if got, want := h.runner.roles(), []string{"implementer-1", "implementer-2", "reviewer-2", "gate-2"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("role rounds %v, want %v", got, want)
	}
	if len(rec.Checks) != 2 || rec.Checks[0].OK || !rec.Checks[1].OK {
		t.Fatalf("checks: %+v", rec.Checks)
	}
	log := h.readReport(rec, "checks-1.log")
	logLines := strings.Split(strings.TrimRight(log, "\n"), "\n")
	if last := logLines[len(logLines)-1]; last != line {
		t.Errorf("the round 1 log does not end with %q:\n%s", line, log)
	} else {
		t.Log(last)
	}
	if brief := h.runner.requests()[1].Brief; !strings.Contains(brief, line) {
		t.Errorf("the fix brief lacks %q:\n%.3000s", line, brief)
	}
}

// S1388 (*proposed*): a worktree without a go.mod file is never asked for gofmt,
// so a changed .go file cannot turn its round check red. The test asserts that
// something does not happen, so it passes on the base.
// ork:passes-on-base
func TestRoundCheckSkipsGofmtOutsideGoWorktrees(t *testing.T) {
	h := goFmtHarness(t, nil, "x.go")
	writeFile(t, filepath.Join(h.W, "x.go"), "package y\n")
	h.checks.outputs = []CheckOutput{{OK: true, Output: "ok\n"}, {OK: true, Output: "x.go\n"}}
	rec := requireState(t, h.start(), runrec.StateAwaitingApproval)
	if calls := gofmtCalls(h); len(calls) != 0 {
		t.Errorf("gofmt ran: %v", calls)
	}
	if len(rec.Checks) != 1 || !rec.Checks[0].OK {
		t.Fatalf("checks: %+v", rec.Checks)
	}
	if log := h.readReport(rec, "checks-1.log"); strings.Contains(log, "gofmt") {
		t.Errorf("the log names gofmt:\n%s", log)
	}
}

// S1388 (*proposed*): a gofmt that cannot run is logged and never pauses the run
// or turns the round red.
func TestRoundCheckGofmtNeverPausesOrTurnsRedWhenItCannotRun(t *testing.T) {
	for _, tc := range []struct {
		name  string
		err   error
		gofmt CheckOutput
		want  string // the log line
	}{
		{"error", errors.New("no gofmt"), CheckOutput{}, "could not run: gofmt: no gofmt"},
		{"timeout", nil, CheckOutput{TimedOut: true}, "could not run: gofmt: timed out"},
		{"missing tool", nil, CheckOutput{MissingTool: "gofmt"}, "could not run: gofmt: missing tool gofmt"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := goFmtHarness(t, nil, "x.go")
			writeFile(t, filepath.Join(h.W, "go.mod"), "module github.com/x/y\n\ngo 1.27\n")
			writeFile(t, filepath.Join(h.W, "x.go"), "package y\n")
			h.checks.outputs = []CheckOutput{{OK: true, Output: "ok\n"}, tc.gofmt}
			if tc.err != nil {
				h.checks.errAt = map[int]error{1: tc.err}
			}
			rec := requireState(t, h.start(), runrec.StateAwaitingApproval)
			if len(rec.Checks) != 1 || !rec.Checks[0].OK {
				t.Fatalf("checks: %+v", rec.Checks)
			}
			if log := h.readReport(rec, "checks-1.log"); !strings.Contains(log, tc.want) {
				t.Errorf("the log lacks %q:\n%s", tc.want, log)
			}
		})
	}
}

// S1388 (*proposed*): gofmt is not asked when the branch's changes cannot be read
// or name no changed Go file, and the round check is not affected. The test
// asserts that gofmt does not run, so it passes on the base.
// ork:passes-on-base
func TestRoundCheckSkipsGofmtWhenThereIsNoChangedGoFileToAsk(t *testing.T) {
	noMergeBase := func(W string) []clitest.Route {
		return []clitest.Route{{Tool: "git", Args: []string{"-C", W, "merge-base", "main", "HEAD"}, Exit: 1}}
	}
	for _, tc := range []struct {
		name    string
		extra   func(W string) []clitest.Route
		changed []string
	}{
		{"changes cannot be read", noMergeBase, []string{"x.go"}},
		{"no changed Go file", nil, []string{"notes.md"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := goFmtHarness(t, tc.extra, tc.changed...)
			writeFile(t, filepath.Join(h.W, "go.mod"), "module github.com/x/y\n\ngo 1.27\n")
			writeFile(t, filepath.Join(h.W, "x.go"), "package y\n")
			h.checks.outputs = []CheckOutput{{OK: true, Output: "ok\n"}, {OK: true, Output: "x.go\n"}}
			rec := requireState(t, h.start(), runrec.StateAwaitingApproval)
			if calls := gofmtCalls(h); len(calls) != 0 {
				t.Errorf("gofmt ran: %v", calls)
			}
			if len(rec.Checks) != 1 || !rec.Checks[0].OK {
				t.Fatalf("checks: %+v", rec.Checks)
			}
			if log := h.readReport(rec, "checks-1.log"); strings.Contains(log, "could not run") {
				t.Errorf("the log says gofmt could not run:\n%s", log)
			}
		})
	}
}

// S1388 (*proposed*): only the round check asks gofmt. The full check that a
// green round check is followed by runs the check command and is not asked.
func TestRoundCheckGofmtIsNotAskedOnTheFullCheck(t *testing.T) {
	h := goFmtProjectHarness(t, func(p *registry.Project) { p.RoundCheckCommand = "go test -short ./..." }, nil, "x.go")
	writeFile(t, filepath.Join(h.W, "go.mod"), "module github.com/x/y\n\ngo 1.27\n")
	writeFile(t, filepath.Join(h.W, "x.go"), "package y\n")
	h.checks.outputs = []CheckOutput{
		{OK: true, Output: "ok\n"}, {OK: true},
		{OK: true, Output: "ok\n"}, {OK: true, Output: "x.go\n"},
	}
	rec := requireState(t, h.start(), runrec.StateAwaitingApproval)
	if calls := gofmtCalls(h); len(calls) != 1 {
		t.Errorf("gofmt ran %d times, want once for the round check: %v", len(calls), calls)
	}
	if c := rec.Checks[len(rec.Checks)-1]; c.Log != "checks-full-1.log" || !c.OK {
		t.Errorf("the full check row %+v", c)
	}
}

// S1388 (*proposed*): a changed path is quoted as one shell word, so a single quote
// in a file name cannot end the word early.
func TestShellQuoteWordKeepsAQuoteInsideTheWord(t *testing.T) {
	for in, want := range map[string]string{"x.go": "'x.go'", "o'brien.go": `'o'"'"'brien.go'`} {
		if got := shellQuoteWord(in); got != want {
			t.Errorf("shellQuoteWord(%q) = %s, want %s", in, got, want)
		}
	}
}

// crossOSCheckout routes the git calls of the merge base checkout that a failing
// cross-OS vet makes (S1406, adj 1398). addExit is the exit status of the checkout.
func crossOSCheckout(addExit int) func(W string) []clitest.Route {
	return func(W string) []clitest.Route {
		return []clitest.Route{
			{Tool: "git", Args: []string{"-C", W, "worktree", "add"}, Prefix: true, Exit: addExit},
			{Tool: "git", Args: []string{"-C", W, "worktree", "remove"}, Prefix: true},
		}
	}
}

// S1406 (*proposed*): a round check in a Go worktree is red when the Windows vet of a
// changed Go file with a //go:build line fails and the same vet passes on the merge
// base (adj 1398). The line names the OS in the check log and in the next fix brief,
// and the round goes on once the vet passes.
func TestRoundCheckFailsWhenCrossOSVetFails(t *testing.T) {
	const line = "GOOS=windows go vet ./... fails; fix the build for that OS."
	h := goFmtHarness(t, crossOSCheckout(0), "x.go")
	writeFile(t, filepath.Join(h.W, "go.mod"), "module github.com/x/y\n\ngo 1.27\n")
	writeFile(t, filepath.Join(h.W, "x.go"), "//go:build !windows\n\npackage y\n")
	h.checks.outputs = []CheckOutput{
		{OK: true, Output: "ok\n"}, {OK: true},
		{OK: false, Output: "x.go:3:1: vet failed\n"}, // windows in the worktree fails
		{OK: true}, // windows on the merge base passes
		{OK: true}, // darwin in the worktree
		{OK: true, Output: "ok\n"}, {OK: true},
		{OK: true}, {OK: true},
	}
	rec := requireState(t, h.start(), runrec.StateAwaitingApproval)
	if len(rec.Checks) != 2 || rec.Checks[0].OK || !rec.Checks[1].OK {
		t.Fatalf("checks: %+v", rec.Checks)
	}
	log := h.readReport(rec, "checks-1.log")
	logLines := strings.Split(strings.TrimRight(log, "\n"), "\n")
	if last := logLines[len(logLines)-1]; last != line {
		t.Errorf("the round 1 log does not end with %q:\n%s", line, log)
	} else {
		t.Log(last)
	}
	if brief := h.runner.requests()[1].Brief; !strings.Contains(brief, line) {
		t.Errorf("the fix brief lacks %q:\n%.3000s", line, brief)
	}
	baseVet := false
	for _, call := range h.checks.calls {
		dir, command, _ := strings.Cut(call, "|")
		baseVet = baseVet || (command == "GOOS=windows go vet ./..." && strings.HasSuffix(dir, filepath.Join("tmp", "cross-os-base-1")))
	}
	if !baseVet {
		t.Errorf("the windows vet did not run in the merge base checkout: %v", h.checks.calls)
	}
	if n := len(h.calls("git", "-C", h.W, "worktree", "add")); n != 1 {
		t.Errorf("the merge base was checked out %d times, want once", n)
	}
	if n := len(h.calls("git", "-C", h.W, "worktree", "remove")); n != 1 {
		t.Errorf("the merge base checkout was removed %d times, want once", n)
	}
}

// S1406 (*proposed*, adj 1398): a failing cross-OS vet is red only when the same vet
// passes on the merge base. A vet that also fails there is logged as advisory, and one
// that cannot run on the merge base is logged and never red.
func TestRoundCheckCrossOSVetAgainstTheMergeBase(t *testing.T) {
	for _, tc := range []struct {
		name    string
		addExit int         // the exit status of the merge base checkout
		base    CheckOutput // the windows vet on the merge base; the darwin reply when there is no base vet
		baseErr error
		want    string // the log line
	}{
		{"base also fails", 0, CheckOutput{OK: false, Output: "x.go:3:1: vet failed\n"}, nil, "advisory: GOOS=windows go vet ./... also fails on the merge base"},
		{"checkout fails", 1, CheckOutput{OK: true}, nil, "could not run: GOOS=windows go vet on the merge base: checkout:"},
		{"base vet errors", 0, CheckOutput{}, errors.New("no go"), "could not run: GOOS=windows go vet on the merge base: no go"},
		{"base vet times out", 0, CheckOutput{TimedOut: true}, nil, "could not run: GOOS=windows go vet on the merge base: timed out"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := goFmtHarness(t, crossOSCheckout(tc.addExit), "x.go")
			writeFile(t, filepath.Join(h.W, "go.mod"), "module github.com/x/y\n\ngo 1.27\n")
			writeFile(t, filepath.Join(h.W, "x.go"), "//go:build !windows\n\npackage y\n")
			h.checks.outputs = []CheckOutput{{OK: true, Output: "ok\n"}, {OK: true}, {OK: false, Output: "x.go:3:1: vet failed\n"}, tc.base, {OK: true}}
			if tc.baseErr != nil {
				h.checks.errAt = map[int]error{3: tc.baseErr}
			}
			rec := requireState(t, h.start(), runrec.StateAwaitingApproval)
			if len(rec.Checks) != 1 || !rec.Checks[0].OK {
				t.Fatalf("checks: %+v", rec.Checks)
			}
			log := h.readReport(rec, "checks-1.log")
			if !strings.Contains(log, tc.want) {
				t.Errorf("the log lacks %q:\n%s", tc.want, log)
			}
			if strings.Contains(log, "fix the build for that OS.") {
				t.Errorf("the log asks for a fix the merge base does not need:\n%s", log)
			}
		})
	}
}

// S1406 (*proposed*): a run cancelled during a cross-OS vet records no check row and
// does not move on to review.
func TestRoundCheckCancelledDuringCrossOSVetRecordsNoCheck(t *testing.T) {
	h := goFmtHarness(t, crossOSCheckout(0), "x.go")
	writeFile(t, filepath.Join(h.W, "go.mod"), "module github.com/x/y\n\ngo 1.27\n")
	writeFile(t, filepath.Join(h.W, "x.go"), "//go:build !windows\n\npackage y\n")
	h.checks.outputs = []CheckOutput{{OK: true, Output: "ok\n"}, {OK: true}, {OK: false, Output: "x.go:3:1: vet failed\n"}, {OK: true}, {OK: true}}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	check := h.checks.Run
	h.deps.Check = func(ctx context.Context, dir, command string, timeout time.Duration) (CheckOutput, error) {
		if command == "GOOS=windows go vet ./..." {
			cancel() // the owner stopped the run during the vet
		}
		return check(ctx, dir, command, timeout)
	}
	e, err := New(ctx, h.deps, h.cfg)
	if err != nil {
		t.Fatal(err)
	}
	if err := e.Run(ctx); !errors.Is(err, context.Canceled) {
		t.Fatalf("Run: %v, want context.Canceled", err)
	}
	if rec := e.run.Snapshot(); rec.State != runrec.StateChecks || len(rec.Checks) != 0 {
		t.Errorf("state %s with check rows %+v, want checks and no check row", rec.State, rec.Checks)
	}
}

// S1406 (*proposed*): the cross-OS vets run only for a changed Go file that still
// exists in a worktree with a go.mod file and is build-constrained, by its name or by
// a //go:build line before its package clause. Two cases run both vets, Windows then
// Darwin, and five run neither.
func TestRoundCheckAsksCrossOSVetOnlyForBuildConstrainedFiles(t *testing.T) {
	both := []string{"GOOS=windows go vet ./...", "GOOS=darwin go vet ./..."}
	for _, tc := range []struct {
		name    string
		changed []string
		files   map[string]string // written in the worktree
		noGoMod bool
		want    []string // the GOOS= commands that run
	}{
		{"build line", []string{"x.go"}, map[string]string{"x.go": "//go:build linux\n\npackage y\n"}, false, both},
		{"GOOS file name", []string{"sync_windows.go"}, map[string]string{"sync_windows.go": "package y\n"}, false, both},
		{"no constraint", []string{"plain.go"}, map[string]string{"plain.go": "package y\n"}, false, nil},
		{"not a Go file", []string{"notes.md"}, map[string]string{"notes.md": "//go:build linux\n\n# notes\n"}, false, nil},
		{"file gone", []string{"gone_windows.go"}, nil, false, nil},
		{"build line after package", []string{"x.go"}, map[string]string{"x.go": "package y\n\n//go:build linux\n"}, false, nil},
		{"no go.mod", []string{"x.go"}, map[string]string{"x.go": "//go:build linux\n\npackage y\n"}, true, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := goFmtHarness(t, nil, tc.changed...)
			if !tc.noGoMod {
				writeFile(t, filepath.Join(h.W, "go.mod"), "module github.com/x/y\n\ngo 1.27\n")
			}
			for path, text := range tc.files {
				writeFile(t, filepath.Join(h.W, path), text)
			}
			h.checks.outputs = []CheckOutput{{OK: true, Output: "ok\n"}, {OK: true}, {OK: true}, {OK: true}}
			requireState(t, h.start(), runrec.StateAwaitingApproval)
			if got := vetCalls(h); !slices.Equal(got, tc.want) {
				t.Errorf("vet calls %v, want %v", got, tc.want)
			}
		})
	}
}

// S1406 (*proposed*): a cross-OS vet that cannot run is logged and never pauses the
// run or turns the round red.
func TestRoundCheckCrossOSVetNeverPausesOrTurnsRedWhenItCannotRun(t *testing.T) {
	for _, tc := range []struct {
		name string
		err  error
		vet  CheckOutput
		want string // the log line
	}{
		{"error", errors.New("no go"), CheckOutput{}, "could not run: GOOS=windows go vet: no go"},
		{"timeout", nil, CheckOutput{TimedOut: true}, "could not run: GOOS=windows go vet: timed out"},
		{"missing tool", nil, CheckOutput{MissingTool: "go"}, "could not run: GOOS=windows go vet: missing tool go"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := goFmtHarness(t, nil, "x.go")
			writeFile(t, filepath.Join(h.W, "go.mod"), "module github.com/x/y\n\ngo 1.27\n")
			writeFile(t, filepath.Join(h.W, "x.go"), "//go:build !windows\n\npackage y\n")
			h.checks.outputs = []CheckOutput{{OK: true, Output: "ok\n"}, {OK: true}, tc.vet, {OK: true}}
			if tc.err != nil {
				h.checks.errAt = map[int]error{2: tc.err}
			}
			rec := requireState(t, h.start(), runrec.StateAwaitingApproval)
			if len(rec.Checks) != 1 || !rec.Checks[0].OK {
				t.Fatalf("checks: %+v", rec.Checks)
			}
			if log := h.readReport(rec, "checks-1.log"); !strings.Contains(log, tc.want) {
				t.Errorf("the log lacks %q:\n%s", tc.want, log)
			}
		})
	}
}

// S1406 (*proposed*): the replay of the round check runs the cross-OS vet too, so a
// round that repeats a red vet after a tree change cannot go on to review on the replay.
func TestReplayOfTheRoundCheckFailsOnACrossOSVet(t *testing.T) {
	const line = "GOOS=windows go vet ./... fails; fix the build for that OS."
	h := goFmtHarness(t, func(W string) []clitest.Route {
		var seq []clitest.Reply
		for n := 1; n <= 12; n++ {
			seq = append(seq, clitest.Reply{Stdout: fmt.Sprintf("diff --git a/x.go b/x.go\n-old\n+value%d\n", n)})
		}
		return append([]clitest.Route{{Tool: "git", Args: []string{"-C", W, "diff", "HEAD", "--binary", "--no-ext-diff"}, Seq: seq}}, crossOSCheckout(0)(W)...)
	}, "x.go")
	writeFile(t, filepath.Join(h.W, "go.mod"), "module github.com/x/y\n\ngo 1.27\n")
	writeFile(t, filepath.Join(h.W, "x.go"), "//go:build !windows\n\npackage y\n")
	vetFails := CheckOutput{OK: false, Output: "x.go:3:1: vet failed\n"}
	passes := CheckOutput{OK: true}
	h.checks.outputs = []CheckOutput{ // per check: test, gofmt, windows, windows on the merge base, darwin
		{OK: true, Output: "ok\n"}, {OK: true}, vetFails, passes, passes,
		{OK: true, Output: "ok\n"}, {OK: true}, vetFails, passes, passes,
		{OK: true, Output: "ok\n"}, {OK: true}, vetFails, passes, passes,
	}
	h.deps.MaxRounds = 2
	r := requireRoundsPause(t, h.start(), 2)
	if len(r.Checks) != 3 || r.Checks[2].Log != "checks-replay-2.log" || r.Checks[2].OK {
		t.Fatalf("check rows: %+v", r.Checks)
	}
	if log := h.readReport(r, "checks-replay-2.log"); !strings.Contains(log, line) {
		t.Errorf("the replay log lacks the line:\n%s", log)
	}
	if !strings.Contains(r.Pending.Reason, "("+line+")") {
		t.Errorf("pause reason %q does not name the vet failure", r.Pending.Reason)
	}
}

// S1406 (*proposed*): the check after a stale render runs the cross-OS vet too, so a
// render that leaves a build-constrained Go file that fails the vet is red, not green.
func TestStaleRenderCheckFailsOnACrossOSVet(t *testing.T) {
	const line = "GOOS=windows go vet ./... fails; fix the build for that OS."
	h := goFmtHarness(t, func(W string) []clitest.Route {
		return append([]clitest.Route{redThenGreenSlicerCheck(W, staleRenderJSON), renderRoute(W, 0)}, crossOSCheckout(0)(W)...)
	}, "x.go")
	writeFile(t, filepath.Join(h.W, "go.mod"), "module github.com/x/y\n\ngo 1.27\n")
	writeFile(t, filepath.Join(h.W, "x.go"), "//go:build !windows\n\npackage y\n")
	h.checks.outputs = []CheckOutput{
		{OK: true, Output: "ok\n"}, {OK: true}, {OK: true}, {OK: true}, // round 1: test, gofmt, windows, darwin
		{OK: true, Output: "ok\n"}, {OK: true}, {OK: false, Output: "x.go:3:1: vet failed\n"}, {OK: true}, {OK: true}, // render: windows fails, the merge base passes, darwin
		{OK: true, Output: "ok\n"}, {OK: true}, {OK: true}, {OK: true}, // round 2
	}
	rec := requireState(t, h.start(), runrec.StateAwaitingApproval)
	if len(rec.Checks) != 3 || rec.Checks[1].Log != "checks-render-1.log" || rec.Checks[1].OK {
		t.Fatalf("checks: %+v", rec.Checks)
	}
	if log := h.readReport(rec, "checks-render-1.log"); !strings.Contains(log, line) {
		t.Errorf("the render check's log lacks the line:\n%s", log)
	}
}

// S1388 (*proposed*): gofmt is asked only about the changed Go files that still
// exist, and only the output lines that name one of them count as unformatted.
func TestRoundCheckGofmtAsksOnlyChangedGoFilesThatExist(t *testing.T) {
	h := goFmtHarness(t, nil, "x.go", "gone.go", "notes.md")
	writeFile(t, filepath.Join(h.W, "go.mod"), "module github.com/x/y\n\ngo 1.27\n")
	writeFile(t, filepath.Join(h.W, "x.go"), "package y\n")
	writeFile(t, filepath.Join(h.W, "notes.md"), "# notes\n")
	h.checks.outputs = []CheckOutput{
		{OK: true, Output: "ok\n"}, {OK: true, Output: "warning: noise\nx.go\n"},
		{OK: true, Output: "ok\n"}, {OK: true},
	}
	rec := requireState(t, h.start(), runrec.StateAwaitingApproval)
	calls := gofmtCalls(h)
	if len(calls) == 0 || !strings.Contains(calls[0], "x.go") || strings.Contains(calls[0], "gone.go") || strings.Contains(calls[0], "notes.md") {
		t.Errorf("gofmt calls %v, want one that names x.go and no other file", calls)
	}
	if len(rec.Checks) != 2 || rec.Checks[0].OK {
		t.Fatalf("checks: %+v", rec.Checks)
	}
	log := h.readReport(rec, "checks-1.log")
	if !strings.Contains(log, "gofmt -l lists x.go; run gofmt -w on it.") || strings.Contains(log, "noise") {
		t.Errorf("the round 1 log:\n%s", log)
	}
}

// S1388 (*proposed*): a gofmt red is not stale-only, so ork does not render for
// it. The red round goes to a fix round like any other red check.
func TestRoundCheckGofmtRedIsNotStaleOnly(t *testing.T) {
	h := goFmtHarness(t, func(W string) []clitest.Route {
		return []clitest.Route{redThenGreenSlicerCheck(W, staleRenderJSON), renderRoute(W, 0)}
	}, "x.go")
	writeFile(t, filepath.Join(h.W, "go.mod"), "module github.com/x/y\n\ngo 1.27\n")
	writeFile(t, filepath.Join(h.W, "x.go"), "package y\n")
	h.checks.outputs = []CheckOutput{
		{OK: true, Output: "ok\n"}, {OK: true, Output: "x.go\n"},
		{OK: true, Output: "ok\n"}, {OK: true},
	}
	rec := requireState(t, h.start(), runrec.StateAwaitingApproval)
	// The round is red on gofmt, not on stale renders, so ork does not render.
	if n := len(h.calls("slicer", "render")); n != 0 {
		t.Errorf("slicer render ran %d times, want 0", n)
	}
	if got, want := h.runner.roles(), []string{"implementer-1", "implementer-2", "reviewer-2", "gate-2"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("role rounds %v, want %v", got, want)
	}
	if len(rec.Checks) != 2 || rec.Checks[0].OK || rec.Checks[0].Log != "checks-1.log" {
		t.Fatalf("checks: %+v", rec.Checks)
	}
}

// S1388 (*proposed*): the replay of the round check asks gofmt too, so a round that
// repeats a red gofmt log after a tree change cannot go on to review on the replay.
func TestReplayOfTheRoundCheckFailsOnAnUnformattedGoFile(t *testing.T) {
	const first = "gofmt -l lists x.go; run gofmt -w on it."
	h := goFmtHarness(t, func(W string) []clitest.Route {
		var seq []clitest.Reply
		for n := 1; n <= 12; n++ {
			seq = append(seq, clitest.Reply{Stdout: fmt.Sprintf("diff --git a/x.go b/x.go\n-old\n+value%d\n", n)})
		}
		return []clitest.Route{{Tool: "git", Args: []string{"-C", W, "diff", "HEAD", "--binary", "--no-ext-diff"}, Seq: seq}}
	}, "x.go", "y.go")
	writeFile(t, filepath.Join(h.W, "go.mod"), "module github.com/x/y\n\ngo 1.27\n")
	writeFile(t, filepath.Join(h.W, "x.go"), "package y\n")
	writeFile(t, filepath.Join(h.W, "y.go"), "package y\n")
	h.checks.outputs = []CheckOutput{
		{OK: true, Output: "ok\n"}, {OK: true, Output: "x.go\ny.go\n"},
		{OK: true, Output: "ok\n"}, {OK: true, Output: "x.go\ny.go\n"},
		{OK: true, Output: "ok\n"}, {OK: true, Output: "x.go\ny.go\n"},
	}
	h.deps.MaxRounds = 2
	r := requireRoundsPause(t, h.start(), 2)
	if len(r.Checks) != 3 || r.Checks[2].Log != "checks-replay-2.log" || r.Checks[2].OK {
		t.Fatalf("check rows: %+v", r.Checks)
	}
	if log := h.readReport(r, "checks-replay-2.log"); !strings.Contains(log, first) {
		t.Errorf("the replay log lacks the line:\n%s", log)
	}
	// The pause names the first unformatted file, as the failure line of the check.
	if !strings.Contains(r.Pending.Reason, "("+first+")") {
		t.Errorf("pause reason %q does not name the first unformatted file", r.Pending.Reason)
	}
}

// S1388 (*proposed*): the check after a stale render asks gofmt too, so a render
// that leaves a changed Go file unformatted is red, not green.
func TestStaleRenderCheckFailsOnAnUnformattedGoFile(t *testing.T) {
	h := goFmtHarness(t, func(W string) []clitest.Route {
		return []clitest.Route{redThenGreenSlicerCheck(W, staleRenderJSON), renderRoute(W, 0)}
	}, "x.go")
	writeFile(t, filepath.Join(h.W, "go.mod"), "module github.com/x/y\n\ngo 1.27\n")
	writeFile(t, filepath.Join(h.W, "x.go"), "package y\n")
	h.checks.outputs = []CheckOutput{
		{OK: true, Output: "ok\n"}, {OK: true},
		{OK: true, Output: "ok\n"}, {OK: true, Output: "x.go\n"},
		{OK: true, Output: "ok\n"}, {OK: true},
	}
	rec := requireState(t, h.start(), runrec.StateAwaitingApproval)
	if got, want := h.runner.roles(), []string{"implementer-1", "implementer-2", "reviewer-2", "gate-2"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("role rounds %v, want %v", got, want)
	}
	if len(rec.Checks) != 3 || rec.Checks[1].Log != "checks-render-1.log" || rec.Checks[1].OK {
		t.Fatalf("checks: %+v", rec.Checks)
	}
	if log := h.readReport(rec, "checks-render-1.log"); !strings.Contains(log, "gofmt -l lists x.go; run gofmt -w on it.") {
		t.Errorf("the render check's log lacks the line:\n%s", log)
	}
}

// S1561 (*proposed*): the replay of the round check asks too, so a round that
// repeats a red log after a tree change cannot go on to review on the replay.
func TestReplayOfTheRoundCheckFailsOnAMissingNamedTest(t *testing.T) {
	h := newHarness(t, func(o *harnessOpts) {
		o.routesFor = func(P, W string) []clitest.Route {
			var seq []clitest.Reply
			for n := 1; n <= 12; n++ {
				seq = append(seq, clitest.Reply{Stdout: fmt.Sprintf("diff --git a/a.go b/a.go\n-old\n+value%d\n", n)})
			}
			return []clitest.Route{
				{Tool: "slicer", Args: []string{"show", item, "--json", "--lean", "--root", W},
					Stdout: sectionsSliceJSON(t, item, [2]string{"Failing tests", "- `TestNotWritten`\n- `TestAlsoMissing`"})},
				{Tool: "git", Args: []string{"-C", W, "diff", "HEAD", "--binary", "--no-ext-diff"}, Seq: seq},
				{Tool: "git", Args: []string{"-C", W, "ls-files", "--others", "--exclude-standard", "-z"}},
				{Tool: "git", Args: []string{"-C", W, "rev-parse", "--show-toplevel"}, Stdout: W + "\n"},
				{Tool: "git", Args: []string{"-C", W, "symbolic-ref", "--short", "HEAD"}, Stdout: item + "\n"},
				{Tool: "git", Args: []string{"-C", W, "rev-parse", "--git-common-dir"}, Stdout: filepath.Join(P, ".git") + "\n"},
			}
		}
	})
	writeFile(t, filepath.Join(h.W, "go.mod"), "module github.com/x/y\n\ngo 1.27\n")
	h.deps.MaxRounds = 2
	r := requireRoundsPause(t, h.start(), 2)
	if len(r.Checks) != 3 || r.Checks[2].Log != "checks-replay-2.log" || r.Checks[2].OK {
		t.Fatalf("check rows: %+v", r.Checks)
	}
	if log := h.readReport(r, "checks-replay-2.log"); !strings.Contains(log, "Failing tests names TestNotWritten, which no _test.go file in the worktree declares.") {
		t.Errorf("the replay log lacks the line:\n%s", log)
	}
	// The pause names the first missing test, as the failure line of the check.
	if !strings.Contains(r.Pending.Reason, "(Failing tests names TestNotWritten, which") {
		t.Errorf("pause reason %q does not name the first missing test", r.Pending.Reason)
	}
}

const slicerCheckSetting = "PYTHONPATH=src python3 -m slicer check --json"

func slicerCheckHarness(t *testing.T) *harness {
	t.Helper()
	return newHarness(t, func(o *harnessOpts) {
		o.project = func(p *registry.Project) { p.SlicerCheckCommand = slicerCheckSetting }
	})
}

// S1197, adj 979: the project's slicer_check_command runs in the worktree right
// after the project command, and its output is logged after the installed slicer check.
func TestRoundCheckLogsTheSlicerCheckCommandBesideTheGate(t *testing.T) {
	h := slicerCheckHarness(t)
	h.checks.outputs = []CheckOutput{{OK: true, Output: "ok project\n"}, {OK: true, Output: "worktree slicer says hi\n"}}
	e := h.start()
	rec := requireState(t, e, runrec.StateAwaitingApproval)
	want := []string{h.W + "|go test ./...", h.W + "|" + slicerCheckSetting}
	if len(h.checks.calls) < 2 || !reflect.DeepEqual(h.checks.calls[:2], want) {
		t.Errorf("check calls %v, want them to start %v", h.checks.calls, want)
	}
	if got := len(h.calls("slicer", "check")); got != len(rec.Checks) {
		t.Errorf("slicer check ran %d times for %d checks", got, len(rec.Checks))
	}
	log := h.readReport(rec, "checks-1.log")
	installed := strings.Index(log, "$ slicer check --json\n")
	heading := "$ " + slicerCheckSetting + " (worktree slicer, logged for the reviewer; the gate is the installed slicer check above)\nworktree slicer says hi\n"
	extra := strings.Index(log, heading)
	if installed < 0 || extra < installed {
		t.Errorf("log lacks the installed check, then %q:\n%s", heading, log)
	}
	if c := rec.Checks[0]; c.Command != "go test ./..." || !c.OK {
		t.Errorf("check row %+v", c)
	}
}

// S1197, adj 979: the command's own result never decides the check, and a command
// that cannot run does not pause the run.
func TestSlicerCheckCommandNeverTurnsTheCheckRed(t *testing.T) {
	for _, tc := range []struct {
		name string
		set  func(*fakeChecks)
		want []string
	}{
		{"red", func(f *fakeChecks) {
			f.outputs = []CheckOutput{{OK: true, Output: "ok\n"}, {OK: false, Output: "warning: new"}, {OK: true, Output: "ok\n"}}
		}, []string{"warning: new", "exit: not zero"}},
		{"cannot run", func(f *fakeChecks) { f.errAt = map[int]error{1: errors.New("no python3")} }, []string{"could not run: no python3"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := slicerCheckHarness(t)
			tc.set(h.checks)
			e := h.start()
			rec := requireState(t, e, runrec.StateAwaitingApproval)
			if slices.Contains(h.runner.roles(), "implementer-2") {
				t.Errorf("a fix round ran: %v", h.runner.roles())
			}
			if c := rec.Checks[0]; !c.OK || c.Command != "go test ./..." {
				t.Errorf("check row %+v", c)
			}
			log := h.readReport(rec, "checks-1.log")
			for _, w := range tc.want {
				if !strings.Contains(log, w) {
					t.Errorf("log lacks %q:\n%s", w, log)
				}
			}
			if n := strings.Count(log, "(worktree slicer"); n != 1 {
				t.Errorf("the command was logged %d times, want 1:\n%s", n, log)
			}
		})
	}
}

// S1197, adj 979: the setting's output ends the check log but is not part of the
// failure the implementer is shown, so a large advisory output cannot push the
// gate's own failure out of the fix brief (the end of the log is what a brief shows).
func TestSlicerCheckCommandOutputDoesNotHideAFailureFromTheFixBrief(t *testing.T) {
	big := CheckOutput{OK: true, Output: strings.Repeat("worktree slicer noise line\n", 1300)} // over 30000 bytes
	if len(big.Output) <= 30000 {
		t.Fatalf("the advisory output is %d bytes, want over 30000", len(big.Output))
	}
	t.Run("installed slicer check red", func(t *testing.T) {
		redJSON := `{"ok":false,"stale_render":[],"orphan_render":["S99.md"],"stale_sync":[],"problems":[],"warnings":[]}`
		green := `{"ok":true,"stale_render":[],"stale_sync":[],"problems":[],"warnings":[]}`
		route := clitest.Route{Tool: "slicer", Args: []string{"check", "--json"}, Prefix: true,
			Seq: []clitest.Reply{{Stdout: redJSON, Exit: 1}, {Stdout: green}}}
		h := newHarness(t, func(o *harnessOpts) {
			o.routes = []clitest.Route{route}
			o.project = func(p *registry.Project) { p.SlicerCheckCommand = slicerCheckSetting }
		})
		h.checks.outputs = []CheckOutput{{OK: true, Output: "ok\n"}, big, {OK: true, Output: "ok\n"}}
		requireState(t, h.start(), runrec.StateAwaitingApproval)
		brief := h.runner.requests()[1].Brief
		if !strings.Contains(brief, "S99.md") {
			t.Errorf("the red installed slicer check is not in the fix brief:\n%.2000s", brief)
		}
		if strings.Contains(brief, "worktree slicer noise line") {
			t.Errorf("the advisory output is in the fix brief")
		}
	})
	t.Run("project command red", func(t *testing.T) {
		red := CheckOutput{TimedOut: true, Output: "FAILED tests/test_x.py::test_a - boom\n"} // a timeout is not rerun
		h := newHarness(t, func(o *harnessOpts) {
			o.project = func(p *registry.Project) { p.SlicerCheckCommand = slicerCheckSetting }
		})
		h.checks.outputs = []CheckOutput{red, big, {OK: true, Output: "ok\n"}}
		requireState(t, h.start(), runrec.StateAwaitingApproval)
		brief := h.runner.requests()[1].Brief
		if !strings.Contains(brief, "tests/test_x.py::test_a - boom") {
			t.Errorf("the project command's failure is not in the fix brief:\n%.2000s", brief)
		}
		if strings.Contains(brief, "worktree slicer noise line") {
			t.Errorf("the advisory output is in the fix brief")
		}
	})
}

// S1412: a gofmt line of the round check stays in the fix brief when the project
// has a slicer_check_command, whose advisory output used to cut the line off.
func TestRoundCheckKeepsOrkCheckLinesBeforeTheAdvisorySection(t *testing.T) {
	const line = "gofmt -l lists x.go; run gofmt -w on it."
	h := goFmtProjectHarness(t, func(p *registry.Project) { p.SlicerCheckCommand = slicerCheckSetting }, nil, "x.go")
	writeFile(t, filepath.Join(h.W, "go.mod"), "module github.com/x/y\n\ngo 1.27\n")
	writeFile(t, filepath.Join(h.W, "x.go"), "package y\n")
	// The round runs the project command, then gofmt, then the advisory command.
	h.checks.outputs = []CheckOutput{
		{OK: true, Output: "ok\n"}, {OK: true, Output: "x.go\n"}, {OK: true, Output: "worktree slicer says hi\n"},
		{OK: true, Output: "ok\n"}, {OK: true}, {OK: true, Output: "worktree slicer says hi\n"},
	}
	requireState(t, h.start(), runrec.StateAwaitingApproval)
	if brief := h.runner.requests()[1].Brief; !strings.Contains(brief, line) {
		t.Errorf("the fix brief lacks %q:\n%.3000s", line, brief)
	}
}

// S1197: with no slicer_check_command a check is what it was.
//
// ork:passes-on-base
func TestChecksWithoutASlicerCheckCommandAreUnchanged(t *testing.T) {
	h := newHarness(t)
	e := h.start()
	rec := requireState(t, e, runrec.StateAwaitingApproval)
	if got, want := h.ranCommands(), []string{"go test ./..."}; !reflect.DeepEqual(got, want) {
		t.Errorf("commands %v, want %v", got, want)
	}
	if log := h.readReport(rec, "checks-1.log"); strings.Contains(log, "(worktree slicer") {
		t.Errorf("the log names a worktree slicer:\n%s", log)
	}
}

func TestRoundChecksRunTheRoundCommand(t *testing.T) {
	h := roundCheckHarness(t)
	e := h.start()
	rec := requireState(t, e, runrec.StateAwaitingApproval)
	if len(rec.Checks) < 1 {
		t.Fatalf("no checks: %+v", rec.Checks)
	}
	first := rec.Checks[0]
	if first.Command != "fast" || first.Log != "checks-1.log" || first.Round != 1 {
		t.Errorf("the round check row: %+v", first)
	}
	if log := h.readReport(rec, first.Log); !strings.HasPrefix(log, "$ fast\n") {
		t.Errorf("the round check log starts %.40q, want it to start \"$ fast\"", log)
	}
	if got := h.ranCommands(); len(got) == 0 || got[0] != "fast" {
		t.Errorf("the first check ran %v, want fast", got)
	}
}

func TestAFullCheckRunsBeforeTheGate(t *testing.T) {
	h := roundCheckHarness(t)
	red := CheckOutput{OK: false, Output: "--- FAIL: TestFullOnly\n    full_test.go:9: boom\nFAIL\n"}
	ok := CheckOutput{OK: true, Output: "ok\n"}
	// Round 1: fast green, full red twice (the S239 rerun). Round 2: both green.
	h.checks.outputs = []CheckOutput{ok, red, red, ok, ok}
	e := h.start()
	rec := requireState(t, e, runrec.StateAwaitingApproval)
	if got, want := h.ranCommands(), []string{"fast", "full", "full", "fast", "full"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("commands %v, want %v", got, want)
	}
	// A red full check sends a fix round, as a red round check does: no review
	// was spent on round 1.
	if got, want := h.runner.roles(), []string{"implementer-1", "implementer-2", "reviewer-2", "gate-2"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("role rounds %v, want %v", got, want)
	}
	if fix := h.runner.requests()[1].Brief; !strings.Contains(fix, "full_test.go:9: boom") || !strings.Contains(fix, "failed in both runs") {
		t.Errorf("the full check's failure is not in the fix brief:\n%s", fix)
	}
	wantRows := []struct {
		command, log string
		ok           bool
	}{{"fast", "checks-1.log", true}, {"full", "checks-full-1.log", false}, {"fast", "checks-2.log", true}, {"full", "checks-full-2.log", true}}
	if len(rec.Checks) != len(wantRows) {
		t.Fatalf("checks: %+v", rec.Checks)
	}
	for i, w := range wantRows {
		if c := rec.Checks[i]; c.Command != w.command || c.Log != w.log || c.OK != w.ok {
			t.Errorf("check %d: %+v, want %+v", i, c, w)
		}
	}
	if log := h.readReport(rec, "checks-full-1.log"); !strings.HasPrefix(log, "$ full\n") {
		t.Errorf("the full check log starts %.40q", log)
	}
}

func TestFailingRoundCommandThenPassingFullCheck(t *testing.T) {
	h := roundCheckHarness(t)
	red := CheckOutput{OK: false, Output: "--- FAIL: TestFast\nFAIL\n"}
	ok := CheckOutput{OK: true, Output: "ok\n"}
	// fast red (and its rerun), a fix round, fast green, full green.
	h.checks.outputs = []CheckOutput{red, red, ok, ok}
	e := h.start()
	rec := requireState(t, e, runrec.StateAwaitingApproval)
	if got, want := h.ranCommands(), []string{"fast", "fast", "fast", "full"}; !reflect.DeepEqual(got, want) {
		t.Errorf("commands %v, want %v", got, want)
	}
	if got, want := h.runner.roles(), []string{"implementer-1", "implementer-2", "reviewer-2", "gate-2"}; !reflect.DeepEqual(got, want) {
		t.Errorf("role rounds %v, want %v: one fix round, then the gate", got, want)
	}
	if rec.Round != 2 || rec.Card == nil || rec.Card.Verdict != "PASS" {
		t.Errorf("round %d, card %+v", rec.Round, rec.Card)
	}
	if len(rec.Checks) != 3 || rec.Checks[0].OK || !rec.Checks[1].OK || rec.Checks[2].Command != "full" || !rec.Checks[2].OK {
		t.Errorf("checks: %+v", rec.Checks)
	}
	// The brief splits the two runs of the round command (S239), so it must
	// know that the row ran fast, not the check command.
	if fix := h.runner.requests()[1].Brief; !strings.Contains(fix, "--- FAIL: TestFast") || !strings.Contains(fix, "failed in both runs") {
		t.Errorf("the round check's failure is not in the fix brief:\n%s", fix)
	}
}

// S1151 (adj 1281): a round command that exits 2 and asks for the check command
// is replaced by one run of the check command, and its result decides the round.
func TestRoundCheckRunsTheCheckCommandWhenAsked(t *testing.T) {
	h := roundCheckHarness(t)
	asked := CheckOutput{OK: false, ExitCode: 2, Output: "affected: not a test module. run full\n"}
	ok := CheckOutput{OK: true, Output: "ok\n"}
	h.checks.outputs = []CheckOutput{asked, ok}
	e := h.start()
	rec := requireState(t, e, runrec.StateAwaitingApproval)
	if got, want := h.ranCommands(), []string{"fast", "full"}; !reflect.DeepEqual(got, want) {
		t.Errorf("commands %v, want %v", got, want)
	}
	if rec.Round != 1 {
		t.Errorf("round %d, want 1: no fix round starts", rec.Round)
	}
	if len(rec.Checks) != 1 {
		t.Fatalf("checks: %+v", rec.Checks)
	}
	if c := rec.Checks[0]; c.Command != "full" || c.Log != "checks-1.log" || !c.OK {
		t.Errorf("the round check row: %+v", c)
	}
	log := h.readReport(rec, "checks-1.log")
	fast, full := strings.Index(log, "$ fast\n"), strings.Index(log, "$ full\n")
	if fast < 0 || full < fast {
		t.Errorf("the log should hold the fast output then the full run:\n%s", log)
	}
}

// S1151: the check command that runs in place of the round command fails the
// run as the first run does: a missing tool pauses it (S1641), and so does a
// run that cannot start.
func TestRoundCheckFallbackRunFailurePausesTheRun(t *testing.T) {
	asked := CheckOutput{OK: false, ExitCode: 2, Output: "run full\n"}
	for _, tc := range []struct {
		name   string
		second CheckOutput
		err    error
		reason string
	}{
		{"missing tool", CheckOutput{Output: "sh: 1: full: not found\nexit 127\n", MissingTool: "full"}, nil, "check command: full was not found on the daemon's PATH"},
		{"run error", CheckOutput{}, errors.New("cannot start"), "check command: cannot start"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := roundCheckHarness(t)
			h.checks.outputs = []CheckOutput{asked, tc.second}
			if tc.err != nil {
				h.checks.errAt = map[int]error{1: tc.err}
			}
			rec := requireState(t, h.start(), runrec.StatePaused)
			if rec.Pending == nil || !strings.HasPrefix(rec.Pending.Reason, tc.reason) {
				t.Fatalf("pending: %+v, want a reason starting %q", rec.Pending, tc.reason)
			}
			if got, want := h.ranCommands(), []string{"fast", "full"}; !reflect.DeepEqual(got, want) {
				t.Errorf("commands %v, want %v: the round command is not run again", got, want)
			}
		})
	}
}

func TestRoundCheckRedFullFallbackSendsAFixRound(t *testing.T) {
	h := roundCheckHarness(t)
	asked := CheckOutput{OK: false, ExitCode: 2, Output: "run full\n"}
	red := CheckOutput{OK: false, Output: "--- FAIL: TestFull\nFAIL\n"}
	ok := CheckOutput{OK: true, Output: "ok\n"}
	// Round 1: fast asks for full, full red twice (the S239 rerun). Round 2: green.
	h.checks.outputs = []CheckOutput{asked, red, red, ok, ok}
	e := h.start()
	rec := requireState(t, e, runrec.StateAwaitingApproval)
	if got, want := h.ranCommands()[:3], []string{"fast", "full", "full"}; !reflect.DeepEqual(got, want) {
		t.Errorf("round 1 commands %v, want %v", got, want)
	}
	if len(rec.Checks) < 1 {
		t.Fatalf("checks: %+v", rec.Checks)
	}
	if c := rec.Checks[0]; c.Command != "full" || c.OK || c.Attempts != 2 || c.Round != 1 {
		t.Errorf("the round 1 check row: %+v", c)
	}
	if fix := h.runner.requests()[1].Brief; !strings.Contains(fix, "--- FAIL: TestFull") {
		t.Errorf("the full run's failure is not in the fix brief:\n%s", fix)
	}
}

// ork:passes-on-base
// S1151: a round command that exits 1, or exits 2 without asking for the check
// command, or asks for a longer command, stays red: fast runs again and full
// does not replace it.
func TestRoundCheckWithoutTheRunMessageStaysRed(t *testing.T) {
	ok := CheckOutput{OK: true, Output: "ok\n"}
	for _, tc := range []struct {
		name  string
		asked CheckOutput
	}{
		{"exit 1 with the run message", CheckOutput{OK: false, ExitCode: 1, Output: "run full\n"}},
		{"exit 2 without the message", CheckOutput{OK: false, ExitCode: 2, Output: "boom\n"}},
		{"exit 2 asking for a longer command", CheckOutput{OK: false, ExitCode: 2, Output: "run full-other\n"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := roundCheckHarness(t)
			red := tc.asked
			h.checks.outputs = []CheckOutput{red, red, ok, ok}
			e := h.start()
			requireState(t, e, runrec.StateAwaitingApproval)
			if got := h.ranCommands(); len(got) < 3 || got[0] != "fast" || got[1] != "fast" || got[2] != "fast" {
				t.Errorf("commands %v, want fast twice in round 1 and fast again in round 2", got)
			}
			if got := h.runner.roles(); len(got) < 2 || got[1] != "implementer-2" {
				t.Errorf("role rounds %v, want a fix round", got)
			}
		})
	}
}

func TestRoundCommandWithoutAFullCommandRunsNoFullCheck(t *testing.T) {
	toolsOnPath(t, "fast")
	h := newHarness(t, func(o *harnessOpts) {
		o.project = func(p *registry.Project) { p.CheckCommand, p.RoundCheckCommand = "", "fast" }
	})
	e := h.start()
	rec := requireState(t, e, runrec.StateAwaitingApproval)
	if got, want := h.ranCommands(), []string{"fast"}; !reflect.DeepEqual(got, want) {
		t.Errorf("commands %v, want %v", got, want)
	}
	if len(rec.Checks) != 1 {
		t.Errorf("checks: %+v", rec.Checks)
	}
}

func TestRedSlicerCheckAlsoSendsTheImplementerBack(t *testing.T) {
	red := clitest.Route{Tool: "slicer", Args: []string{"check", "--json"}, Prefix: true,
		Stdout: `{"ok":false,"stale_render":[],"orphan_render":["S99.md"],"stale_sync":[],"problems":[],"warnings":[]}`, Exit: 1}
	green := clitest.Reply{Stdout: `{"ok":true,"stale_render":[],"stale_sync":[],"problems":[],"warnings":[]}`}
	red.Seq = []clitest.Reply{{Stdout: red.Stdout, Exit: 1}, green}
	red.Stdout = ""
	h := newHarness(t, func(o *harnessOpts) { o.routes = []clitest.Route{red} })
	e := h.start()
	requireState(t, e, runrec.StateAwaitingApproval)
	if got := h.runner.roles(); !reflect.DeepEqual(got, []string{"implementer-1", "implementer-2", "reviewer-2", "gate-2"}) {
		t.Fatalf("roles %v", got)
	}
	if brief := h.runner.requests()[1].Brief; !strings.Contains(brief, "S99.md") || !strings.Contains(brief, "slicer check") {
		t.Errorf("the slicer check output is not in the brief:\n%s", brief)
	}
	if rec := e.Snapshot(); rec.Checks[0].OK {
		t.Errorf("checks[0] must be red: %+v", rec.Checks[0])
	}
}

// outsideProblem is the finding of the 2026-11-04 wave: the tracking text of
// an item that landed on main, checked against code that lacks its flag.
const outsideProblem = "s443 / Why: unknown flag --stdin in `slicer relay-roles apply --stdin`"

// slicerCheckJSON is `slicer check --json` output with the given problems and
// stale-render, stale-sync and orphan-render lists.
func slicerCheckJSON(t *testing.T, problems []any, stale, sync, orphan []string) string {
	t.Helper()
	if stale == nil {
		stale = []string{}
	}
	if sync == nil {
		sync = []string{}
	}
	if orphan == nil {
		orphan = []string{}
	}
	b, err := json.Marshal(map[string]any{"ok": false, "stale_render": stale, "orphan_render": orphan,
		"stale_sync": sync, "problems": problems, "warnings": []string{}})
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// redThenGreenSlicerCheck answers the first `slicer check` with red and the
// rest with green.
func redThenGreenSlicerCheck(W, red string) clitest.Route {
	return clitest.Route{Tool: "slicer", Args: []string{"check", "--json", "--root", W}, Seq: []clitest.Reply{
		{Stdout: red, Exit: 1},
		{Stdout: `{"ok":true,"stale_render":[],"orphan_render":[],"stale_sync":[],"problems":[],"warnings":[]}`},
	}}
}

// branchIs answers the worktree's "is main in my branch" question: behind is
// the branch lacking main, which git says with exit 1.
func branchIs(W string, behind bool) clitest.Route {
	r := clitest.Route{Tool: "git", Args: []string{"-C", W, "merge-base", "--is-ancestor", "main", "HEAD"}}
	if behind {
		r.Exit = 1
	}
	return r
}

func TestOutsideProblemsOnABehindBranchDoNotMakeTheRoundRed(t *testing.T) {
	h := newHarness(t, func(o *harnessOpts) {
		o.routesFor = func(P, w string) []clitest.Route {
			return []clitest.Route{branchIs(w, true), {Tool: "slicer", Args: []string{"check", "--json", "--root", w},
				Stdout: slicerCheckJSON(t, []any{outsideProblem}, nil, nil, nil), Exit: 1}}
		}
	})
	e := h.start()
	rec := requireState(t, e, runrec.StateAwaitingApproval)
	if got, want := h.runner.roles(), []string{"implementer-1", "reviewer-1", "gate-1"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("role rounds %v, want %v (no second implementer round)", got, want)
	}
	if len(rec.Checks) != 1 || !rec.Checks[0].OK || !reflect.DeepEqual(rec.Checks[0].Deferred, []string{outsideProblem}) {
		t.Fatalf("checks: %+v", rec.Checks)
	}
	log := h.readReport(rec, "checks-1.log")
	if want := "deferred to land (branch behind main): " + outsideProblem + "\n"; !strings.Contains(log, want) {
		t.Errorf("the check log lacks the line %q:\n%s", want, log)
	}
	if strings.Index(log, "deferred to land") < strings.Index(log, "$ slicer check --json") {
		t.Errorf("the deferred lines follow the slicer output:\n%s", log)
	}
	if rec.Round != 1 {
		t.Errorf("round %d", rec.Round)
	}
}

func TestADeferralNeverTouchesTheProjectCheck(t *testing.T) {
	h := newHarness(t, func(o *harnessOpts) {
		o.routesFor = func(P, w string) []clitest.Route {
			return []clitest.Route{branchIs(w, true), redThenGreenSlicerCheck(w, slicerCheckJSON(t, []any{outsideProblem}, nil, nil, nil))}
		}
	})
	h.checks.outputs = []CheckOutput{{OK: false, Output: "--- FAIL: TestGate\nFAIL\n"}, {OK: false, Output: "--- FAIL: TestGate\nFAIL\n"}, {OK: true, Output: "ok\n"}}
	e := h.start()
	rec := requireState(t, e, runrec.StateAwaitingApproval)
	if got, want := h.runner.roles(), []string{"implementer-1", "implementer-2", "reviewer-2", "gate-2"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("a red project check still sends the implementer back: %v, want %v", got, want)
	}
	if rec.Checks[0].OK || !reflect.DeepEqual(rec.Checks[0].Deferred, []string{outsideProblem}) {
		t.Errorf("checks[0]: %+v", rec.Checks[0])
	}
}

func TestAProblemOnTheSlicesOwnItemStaysRed(t *testing.T) {
	for name, own := range map[string]string{
		"same-case":  item + ": slice file has no index row",
		"other-case": strings.ToLower(item) + " / Why: unknown flag --x in `slicer y --x`",
	} {
		t.Run(name, func(t *testing.T) {
			h := newHarness(t, func(o *harnessOpts) {
				o.routesFor = func(P, w string) []clitest.Route {
					return []clitest.Route{branchIs(w, true), redThenGreenSlicerCheck(w, slicerCheckJSON(t, []any{own, outsideProblem}, nil, nil, nil))}
				}
			})
			e := h.start()
			rec := requireState(t, e, runrec.StateAwaitingApproval)
			if got, want := h.runner.roles(), []string{"implementer-1", "implementer-2", "reviewer-2", "gate-2"}; !reflect.DeepEqual(got, want) {
				t.Fatalf("role rounds %v, want %v", got, want)
			}
			if rec.Checks[0].OK || len(rec.Checks[0].Deferred) != 0 {
				t.Errorf("checks[0] must be red with nothing deferred: %+v", rec.Checks[0])
			}
			if strings.Contains(h.readReport(rec, "checks-1.log"), "deferred to land") {
				t.Errorf("a red round defers nothing")
			}
		})
	}
}

func TestOutsideProblemsOnAnUpToDateBranchStayRed(t *testing.T) {
	h := newHarness(t, func(o *harnessOpts) {
		o.routesFor = func(P, w string) []clitest.Route {
			return []clitest.Route{branchIs(w, false), redThenGreenSlicerCheck(w, slicerCheckJSON(t, []any{outsideProblem}, nil, nil, nil))}
		}
	})
	e := h.start()
	rec := requireState(t, e, runrec.StateAwaitingApproval)
	if got, want := h.runner.roles(), []string{"implementer-1", "implementer-2", "reviewer-2", "gate-2"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("role rounds %v, want %v", got, want)
	}
	if rec.Checks[0].OK || len(rec.Checks[0].Deferred) != 0 {
		t.Errorf("checks[0]: %+v", rec.Checks[0])
	}
}

func TestAGitErrorOnTheBaseCheckKeepsTheRoundRed(t *testing.T) {
	for name, route := range map[string]func(P, W string) clitest.Route{
		"merge-base": func(P, W string) clitest.Route {
			return clitest.Route{Tool: "git", Args: []string{"-C", W, "merge-base", "--is-ancestor", "main", "HEAD"}, Exit: 128, Stderr: "fatal: Not a valid object name main"}
		},
		"base-branch": func(P, W string) clitest.Route {
			// Stdout is set on purpose: the error alone must keep the round red.
			return clitest.Route{Tool: "git", Args: []string{"-C", P, "symbolic-ref", "--short", "HEAD"}, Stdout: "main\n", Exit: 128, Stderr: "fatal: ref HEAD is not a symbolic ref"}
		},
	} {
		t.Run(name, func(t *testing.T) {
			h := newHarness(t, func(o *harnessOpts) {
				o.routesFor = func(P, w string) []clitest.Route {
					return []clitest.Route{route(P, w), branchIs(w, true), redThenGreenSlicerCheck(w, slicerCheckJSON(t, []any{outsideProblem}, nil, nil, nil))}
				}
			})
			e := h.start()
			rec := requireState(t, e, runrec.StateAwaitingApproval)
			if got, want := h.runner.roles(), []string{"implementer-1", "implementer-2", "reviewer-2", "gate-2"}; !reflect.DeepEqual(got, want) {
				t.Fatalf("role rounds %v, want %v", got, want)
			}
			if rec.Checks[0].OK || len(rec.Checks[0].Deferred) != 0 {
				t.Errorf("checks[0]: %+v", rec.Checks[0])
			}
		})
	}
}

func TestAProblemWithNoItemOrAStaleRenderStaysRed(t *testing.T) {
	cases := map[string]string{
		"no-item":      slicerCheckJSON(t, []any{outsideProblem, "dependency data is unreadable"}, nil, nil, nil),
		"only-no-item": slicerCheckJSON(t, []any{"dependency data is unreadable"}, nil, nil, nil),
		"stale-render": slicerCheckJSON(t, []any{outsideProblem}, []string{"ROADMAP.md"}, nil, nil),
		"stale-sync":   slicerCheckJSON(t, []any{outsideProblem}, nil, []string{"AGENTS.md: out of date"}, nil),
		"orphan":       slicerCheckJSON(t, []any{outsideProblem}, nil, nil, []string{"S99.md"}),
		"not-a-string": slicerCheckJSON(t, []any{outsideProblem, map[string]string{"item": "s443"}}, nil, nil, nil),
		"no-problems":  slicerCheckJSON(t, []any{}, nil, nil, nil),
	}
	for name, red := range cases {
		t.Run(name, func(t *testing.T) {
			h := newHarness(t, func(o *harnessOpts) {
				o.routesFor = func(P, w string) []clitest.Route {
					return []clitest.Route{branchIs(w, true), redThenGreenSlicerCheck(w, red)}
				}
			})
			e := h.start()
			rec := requireState(t, e, runrec.StateAwaitingApproval)
			if got, want := h.runner.roles(), []string{"implementer-1", "implementer-2", "reviewer-2", "gate-2"}; !reflect.DeepEqual(got, want) {
				t.Fatalf("role rounds %v, want %v", got, want)
			}
			if rec.Checks[0].OK || len(rec.Checks[0].Deferred) != 0 {
				t.Errorf("checks[0]: %+v", rec.Checks[0])
			}
			// An implementer round reads the branch twice: once for the empty-round
			// check (S1452), once for the round's own overlay. A reviewer or gate
			// round reads it once. The first round reads it once more for the
			// Committed work section (S1385). The report's own deferral reads nothing.
			implementers, others := 0, 0
			for _, req := range h.runner.requests() {
				switch req.Role {
				case RoleImplementer:
					implementers++
				case RoleReviewer, RoleGate:
					others++
				}
			}
			reads := h.calls("git", "-C", h.P, "symbolic-ref")
			if want := 2*implementers + others + 1; len(reads) != want {
				t.Errorf("git is read for each round: %d reads for %d implementer and %d reviewer or gate rounds, want %d: %v", len(reads), implementers, others, want, reads)
			}
		})
	}
}

func TestTheLandingRecheckDoesNotDefer(t *testing.T) {
	h := newHarness(t, func(o *harnessOpts) {
		o.routesFor = func(P, w string) []clitest.Route {
			return []clitest.Route{branchIs(w, true), {Tool: "slicer", Args: []string{"check", "--json", "--root", w},
				Stdout: slicerCheckJSON(t, []any{outsideProblem}, nil, nil, nil), Exit: 1}}
		}
	})
	e, err := New(context.Background(), h.deps, h.cfg)
	if err != nil {
		t.Fatal(err)
	}
	rec := e.Snapshot()
	rec.Worktree, rec.Item = h.W, item
	run, paused, err := e.runChecks(context.Background(), rec, runrec.StateLand, "land-checks", h.proj.CheckCommand)
	if err != nil || paused {
		t.Fatalf("paused %v, err %v", paused, err)
	}
	if run.ok {
		t.Errorf("the landing re-check decides the problem and never defers it")
	}
	if got := e.Snapshot().Checks; len(got) != 1 || got[0].OK || len(got[0].Deferred) != 0 {
		t.Errorf("checks: %+v", got)
	}
	// The same call as a round check defers: the state is the only difference.
	run, _, err = e.runChecks(context.Background(), rec, runrec.StateChecks, "checks", h.proj.CheckCommand)
	if err != nil || !run.ok {
		t.Errorf("as a round check it defers: ok %v, err %v", run.ok, err)
	}
}

func TestDeferredSectionSkipsSliceRows(t *testing.T) {
	deferred := runrec.CheckRecord{Round: 1, Deferred: []string{"S9: stale"}}
	slice := runrec.CheckRecord{Slice: true, Round: 1, OK: true}
	got := deferredSection([]runrec.CheckRecord{deferred, slice, slice}, false)
	if got == nil || !strings.Contains(got.Body, "S9: stale") {
		t.Errorf("slice rows after the round check hide its deferred problems: %+v", got)
	}
	if got := deferredSection([]runrec.CheckRecord{deferred, {Round: 2}, {Slice: true}}, false); got != nil {
		t.Errorf("the newest round check deferred nothing, got %+v", got)
	}
	if got := deferredSection([]runrec.CheckRecord{slice, slice}, false); got != nil {
		t.Errorf("only slice rows, got %+v", got)
	}
}

// The slice has a Check row, so the gate brief is built after a slice row is
// the last check record (S1573).
func TestReviewerAndGateBriefsNameTheDeferredProblems(t *testing.T) {
	h := newHarness(t, serialHarness, func(o *harnessOpts) {
		o.routes = []clitest.Route{{Tool: "slicer", Args: []string{"show"}, Prefix: true, Stdout: checksSpec("- `go test ./pkg`")}}
		o.routesFor = func(P, w string) []clitest.Route {
			return []clitest.Route{branchIs(w, true), {Tool: "slicer", Args: []string{"check", "--json", "--root", w},
				Stdout: slicerCheckJSON(t, []any{outsideProblem}, nil, nil, nil), Exit: 1},
				{Tool: "git", Args: []string{"-C", w, "ls-files", "--cached", "--others", "--exclude-standard", "-z"}, Stdout: "go\u0000"},
				{Tool: "git", Args: []string{"-C", w, "rev-parse", "--show-toplevel"}, Stdout: w}}
		}
	})
	// The tool appears once the worktree is set up: an existing worktree is a reused one.
	t.Setenv("PATH", h.W+string(os.PathListSeparator)+os.Getenv("PATH"))
	h.runner.script = func(req Request, n int) (Result, error) {
		writeCheckTool(t, h.W, "go", "true")
		return Result{}, nil
	}
	e := h.start()
	requireState(t, e, runrec.StateAwaitingApproval)
	if len(sliceCheckRows(e)) == 0 {
		t.Fatal("the slice's Check row did not run, so the test does not cover the slice rows")
	}
	seen := map[string]bool{}
	for _, req := range h.runner.requests() {
		seen[req.Role] = true
		if req.Role != RoleReviewer && req.Role != RoleGate {
			if strings.Contains(req.Brief, outsideProblem) {
				t.Errorf("the %s brief does not carry the deferred problems", req.Role)
			}
			continue
		}
		if !strings.Contains(req.Brief, outsideProblem) || !strings.Contains(req.Brief, "the landing merge") {
			t.Errorf("the %s brief must name the deferred problem and say the landing merge decides it:\n%s", req.Role, req.Brief)
		}
		if !strings.Contains(req.Brief, "name them in your report as deferred problems, not as findings") {
			t.Errorf("the %s brief must ask for the problems to be named as deferred, not as findings:\n%s", req.Role, req.Brief)
		}
	}
	for _, role := range []string{RoleReviewer, RoleGate} {
		if !seen[role] {
			t.Errorf("no %s round ran, so its brief was not checked", role)
		}
	}
}

func TestTheFinishBriefNamesTheDeferredProblems(t *testing.T) {
	h := newHarness(t, func(o *harnessOpts) {
		o.routesFor = func(P, w string) []clitest.Route {
			return []clitest.Route{branchIs(w, true), {Tool: "slicer", Args: []string{"check", "--json", "--root", w},
				Stdout: slicerCheckJSON(t, []any{outsideProblem}, nil, nil, nil), Exit: 1}}
		}
	})
	e := h.start()
	requireState(t, e, runrec.StateAwaitingApproval)
	_ = e.Approve(context.Background()) // the landing after the finish step is not under test
	var finish *Request
	for _, req := range h.runner.requests() {
		if strings.Contains(req.Brief, "## Finish step") {
			finish = &req
		}
	}
	if finish == nil {
		t.Fatal("no finish round ran")
	}
	for _, want := range []string{outsideProblem, "--check", "expected", "not an Owner needed item"} {
		if !strings.Contains(finish.Brief, want) {
			t.Errorf("the finish brief lacks %q:\n%s", want, finishSection(t, finish.Brief))
		}
	}
}

func TestTheFinishBriefHasNoDeferredSectionWhenNothingIsDeferred(t *testing.T) {
	h := newHarness(t)
	e := h.start()
	requireState(t, e, runrec.StateAwaitingApproval)
	_ = e.Approve(context.Background())
	var finish string
	for _, req := range h.runner.requests() {
		if strings.Contains(req.Brief, "## Finish step") {
			finish = req.Brief
		}
	}
	if finish == "" || strings.Contains(finish, "Deferred tracking problems") {
		t.Errorf("finish brief: %q", finish)
	}
}

func TestABriefWithNoDeferredProblemsHasNoSection(t *testing.T) {
	h := newHarness(t)
	e := h.start()
	requireState(t, e, runrec.StateAwaitingApproval)
	for _, req := range h.runner.requests() {
		if strings.Contains(req.Brief, "the landing merge") {
			t.Errorf("the %s brief has a deferred section with nothing deferred", req.Role)
		}
	}
}

func TestProblemItemReadsTheLeadingID(t *testing.T) {
	for problem, want := range map[string]string{
		"s443 / Why: unknown flag --stdin": "s443",
		"S12: missing the Files section":   "S12",
		"S12 / Files: bad path: x":         "S12",
		"x1.2-b_c: odd id":                 "x1.2-b_c",
		"render is stale":                  "",
		"stale render: ROADMAP.md":         "",
		"":                                 "",
		": no id":                          "",
		"/ Why: x":                         "",
	} {
		if got := problemItem(problem); got != want {
			t.Errorf("problemItem(%q) = %q, want %q", problem, got, want)
		}
	}
}

func TestChecksWithoutACheckCommandRunOnlySlicerCheck(t *testing.T) {
	h := newHarness(t, func(o *harnessOpts) { o.project = func(p *registry.Project) { p.CheckCommand = "" } })
	e := h.start()
	requireState(t, e, runrec.StateAwaitingApproval)
	if len(h.checks.calls) != 0 || len(h.calls("slicer", "check")) != 1 {
		t.Fatalf("check calls %v, slicer check %v", h.checks.calls, h.calls("slicer", "check"))
	}
	if req := h.runner.requests()[0]; len(req.Allowlist) != 38 { // the go preset's 37 and the S1417 go run entry
		t.Errorf("allowlist without a check command: %v", req.Allowlist)
	}
}

func TestReviewFindingsStartAFixRoundAndTheResumedReviewerGatesIt(t *testing.T) {
	h := newHarness(t)
	h.runner.script = func(req Request, n int) (Result, error) {
		if req.Role == RoleReviewer {
			return Result{Exit: ExitOK, Session: "sess-reviewer", Report: findingsReview("1. engine.go:42 drops the error.")}, nil
		}
		return Result{}, nil
	}
	e := h.start()
	rec := requireState(t, e, runrec.StateAwaitingApproval)
	if got, want := h.runner.roles(), []string{"implementer-1", "reviewer-1", "implementer-2", "gate-2"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("role rounds %v, want %v", got, want)
	}
	reqs := h.runner.requests()
	if fix := reqs[2]; fix.Resume != "sess-implementer" || !strings.Contains(fix.Brief, "engine.go:42 drops the error.") {
		t.Errorf("fix round: resume %q\n%s", fix.Resume, fix.Brief)
	}
	if gate := reqs[3]; gate.Resume != "sess-reviewer" || !strings.Contains(gate.Brief, "gate") {
		t.Errorf("a small fix round is reviewed and gated in one pass by the resumed reviewer: %+v", gate.Resume)
	}
	if rec.Fails != 0 || len(h.calls("slicer", "note")) != 0 {
		t.Errorf("review findings are not a gate FAIL: fails %d, notes %v", rec.Fails, h.calls("slicer", "note"))
	}
}

func TestReviewSkipsFixRoundOnNothingProse(t *testing.T) {
	h := newHarness(t)
	prose := "\n\nI traced engine.go:42 to its caller and the error is returned."
	h.runner.script = func(req Request, n int) (Result, error) {
		if req.Role == RoleReviewer {
			return Result{Exit: ExitOK, Session: "sess-reviewer", Report: review("nothing"+prose, "Nothing."+prose, "nothing", "**none**"+prose)}, nil
		}
		return Result{}, nil
	}
	e := h.start()
	rec := requireState(t, e, runrec.StateAwaitingApproval)
	if got, want := h.runner.roles(), []string{"implementer-1", "reviewer-1", "gate-1"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("role rounds %v, want %v", got, want)
	}
	if rec.Round != 1 {
		t.Errorf("round %d, want 1", rec.Round)
	}
}

func TestGateFailIsNotedAndStartsAFixRound(t *testing.T) {
	h := newHarness(t)
	h.runner.script = func(req Request, n int) (Result, error) {
		if req.Role == RoleGate && req.Round == 1 {
			return Result{Exit: ExitOK, Session: "sess-gate", Report: gateFail}, nil
		}
		return Result{}, nil
	}
	e := h.start()
	rec := requireState(t, e, runrec.StateAwaitingApproval)
	if got, want := h.runner.roles(), []string{"implementer-1", "reviewer-1", "gate-1", "implementer-2", "gate-2"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("role rounds %v, want %v", got, want)
	}
	notes := h.calls("slicer", "note")
	if len(notes) != 1 || len(notes[0]) != 7 || notes[0][1] != item || !strings.HasPrefix(notes[0][2], "--text=Review FAIL: ") || !strings.Contains(noteText(notes[0]), "engine.go:10 missing nil check") {
		t.Fatalf("notes: %q", notes)
	}
	if notes[0][3] != "--render" || notes[0][4] != "--json" || notes[0][5] != "--root" || notes[0][6] != h.W {
		t.Errorf("note flags: %q", notes[0])
	}
	reqs := h.runner.requests()
	if fix := reqs[3]; fix.Resume != "sess-implementer" || !strings.Contains(fix.Brief, "engine.go:10 missing nil check") {
		t.Errorf("fix round after FAIL: %+v", fix.Resume)
	}
	if again := reqs[4]; again.Role != RoleGate || again.Resume == "" {
		t.Errorf("the gate runs again after the fix: %+v", again)
	}
	if rec.Fails != 1 {
		t.Errorf("fails %d", rec.Fails)
	}
}

func TestGateFailsStopAtTheSecondOnTheLastRow(t *testing.T) {
	h := newHarness(t)
	h.runner.script = func(req Request, n int) (Result, error) {
		if req.Role == RoleGate {
			return Result{Exit: ExitOK, Session: "sess-gate", Report: gateFail}, nil
		}
		return Result{}, nil
	}
	e := h.start()
	rec := requireState(t, e, runrec.StateStopped)
	if got, want := h.runner.roles(), []string{"implementer-1", "reviewer-1", "gate-1", "implementer-2", "gate-2"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("role rounds %v, want %v", got, want)
	}
	if rec.Fails != 2 || !strings.Contains(rec.Reason, "failed its gate 2 times") {
		t.Errorf("fails %d, reason %q", rec.Fails, rec.Reason)
	}
	if rec.StoppedFrom != runrec.StateGate {
		t.Errorf("stopped from %q, want the gate", rec.StoppedFrom)
	}
	if n := len(h.calls("slicer", "note")); n != 2 {
		t.Errorf("%d notes, want one per FAIL", n)
	}
	end := h.calls("slicer", "relay-run", "end")
	if len(end) != 1 || join(end[0]) != "relay-run end run-1 --outcome stopped --close-steps fail --json --root "+h.W {
		t.Errorf("relay-run end: %v", end)
	}
}

func TestTwoFailsThenPassIsNotAStop(t *testing.T) {
	h := fallbackHarness(t, RoleImplementer)
	h.runner.script = func(req Request, n int) (Result, error) {
		if req.Role == RoleGate && req.Round < 3 {
			return Result{Exit: ExitOK, Session: "sess-gate", Report: gateFail}, nil
		}
		return Result{}, nil
	}
	e := h.start()
	rec := requireState(t, e, runrec.StateAwaitingApproval)
	if rec.Fails != 2 {
		t.Errorf("fails %d", rec.Fails)
	}
	if third := implementerRequests(h)[2]; third.Round != 3 || third.Vendor != "claude" {
		t.Errorf("implementer round %d on %s, want round 3 on claude", third.Round, third.Vendor)
	}
}

// redLoop scripts tracked content and check output independently. The diff
// changes while status remains the same, as for an already modified file.
func redLoop(t *testing.T, changedTree, changedOutput bool) *harness {
	t.Helper()
	h := newHarness(t, func(o *harnessOpts) {
		o.routesFor = func(P, W string) []clitest.Route {
			var seq []clitest.Reply
			for n := 1; n <= 12; n++ {
				content := 1
				if changedTree {
					content = n
				}
				seq = append(seq, clitest.Reply{Stdout: fmt.Sprintf("diff --git a/a.go b/a.go\n-old\n+value%d\n", content)})
			}
			return []clitest.Route{
				{Tool: "git", Args: []string{"-C", W, "diff", "HEAD", "--binary", "--no-ext-diff"}, Seq: seq},
				{Tool: "git", Args: []string{"-C", W, "ls-files", "--others", "--exclude-standard", "-z"}},
			}
		}
	})
	for n := 1; n <= 12; n++ {
		output := "broken\n"
		if changedOutput {
			output = fmt.Sprintf("broken %d\n", n)
		}
		// Each red round is run twice: the rerun gets the same output.
		h.checks.outputs = append(h.checks.outputs, CheckOutput{OK: false, Output: output}, CheckOutput{OK: false, Output: output})
	}
	return h
}

func requireRoundsPause(t *testing.T, e *Engine, n int) runrec.Record {
	t.Helper()
	r := requireState(t, e, runrec.StatePaused)
	if r.Round != n || r.Pending == nil || r.Pending.Kind != "rounds" || r.Pending.State != runrec.StateImplement || r.Feedback == nil || r.Feedback.Kind != "checks" {
		t.Fatalf("round pause: round=%d pending=%+v feedback=%+v", r.Round, r.Pending, r.Feedback)
	}
	return r
}

func TestARedLoopPausesAfterRoundThree(t *testing.T) {
	h := redLoop(t, true, true)
	e := h.start()
	r := requireRoundsPause(t, e, 3)
	if len(h.runner.roles()) != 3 {
		t.Fatalf("roles %v", h.runner.roles())
	}
	for _, text := range []string{"round 3 ended red", "checks failed (broken 3)", "more rounds (2 by default)", "change the check", "or stop"} {
		if !strings.Contains(r.Pending.Reason, text) {
			t.Errorf("reason lacks %q: %s", text, r.Pending.Reason)
		}
	}
	if strings.Contains(r.Pending.Reason, "ork ") {
		t.Errorf("pause reason contains a CLI command: %s", r.Pending.Reason)
	}
	if strings.Contains(r.Pending.Reason, "\n") {
		t.Fatal("multiline pause reason")
	}
}

func TestRoundPauseNamesTheFailedCheckSection(t *testing.T) {
	for _, tc := range []struct {
		name                           string
		commandOK, slicerOK, noCommand bool
		want                           string
	}{
		{"command", false, true, false, "MSB1009: Project file does not exist"},
		{"both", false, false, false, "MSB1009: Project file does not exist"},
		{"slicer", true, false, false, `"tracking render is stale"`},
		{"slicer only", true, false, true, `"tracking render is stale"`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := newHarness(t, func(o *harnessOpts) {
				if tc.noCommand {
					o.project = func(p *registry.Project) { p.CheckCommand = "" }
				}
				if !tc.slicerOK {
					o.routesFor = func(P, W string) []clitest.Route {
						return []clitest.Route{{Tool: "slicer", Args: []string{"check", "--json", "--root", W}, Exit: 1,
							Stdout: "{\n  \"ok\": false,\n  \"problems\": [\n    \"tracking render is stale\"\n  ]\n}\n\n"}}
					}
				}
			})
			h.deps.MaxRounds = 1
			h.checks.outputs = []CheckOutput{{OK: tc.commandOK, Output: "starting\nMSB1009: Project file does not exist\n\n"}}
			r := requireRoundsPause(t, h.start(), 1)
			want := "round 1 ended red: checks failed (" + tc.want + ");"
			if !strings.HasPrefix(r.Pending.Reason, want) {
				t.Fatalf("failure summary: %s; want prefix %s", r.Pending.Reason, want)
			}
		})
	}
}

func TestRedFeedbackPausesAtRoundThree(t *testing.T) {
	for _, tc := range []struct{ kind, step string }{{"checks", "checks"}, {"findings", "review"}, {"architect", "architect"}, {"fail", "gate"}} {
		t.Run(tc.kind, func(t *testing.T) {
			h := newHarness(t)
			e, err := New(context.Background(), h.deps, h.cfg)
			if err != nil {
				t.Fatal(err)
			}
			if err := e.run.Update(func(r *runrec.Record) { r.Round = 3; r.State = tc.step }); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(e.run.Dir(), "feedback.log"), []byte("failure\n"), 0o600); err != nil {
				t.Fatal(err)
			}
			if err := e.bumpRound(context.Background(), runrec.Feedback{Kind: tc.kind, File: "feedback.log"}); err != nil {
				t.Fatal(err)
			}
			r := requireState(t, e, runrec.StatePaused)
			if r.Pending == nil || r.Pending.Kind != "rounds" || r.Pending.State != runrec.StateImplement || r.Round != 3 || r.Feedback == nil || r.Feedback.Kind != tc.kind {
				t.Fatalf("pause lost feedback: %+v", r)
			}
			if !strings.HasPrefix(r.Pending.Reason, "round 3 ended red: "+tc.step+" failed (failure);") {
				t.Fatal(r.Pending.Reason)
			}
		})
	}
}

func TestARedLoopNeverStopsSilently(t *testing.T) {
	h := redLoop(t, true, true)
	e := h.start()
	requireRoundsPause(t, e, 3)
	if err := e.Run(context.Background()); err != nil {
		t.Fatal(err)
	}
	if len(h.runner.roles()) != 3 {
		t.Fatal("round started without owner retry")
	}
	if err := e.Retry(context.Background()); err != nil {
		t.Fatal(err)
	}
	requireRoundsPause(t, e, 5)
	if len(h.runner.roles()) != 5 {
		t.Fatalf("roles %v", h.runner.roles())
	}
}

// The stall pause at round 2 (no change and the same output) is asserted in
// TestStalledRoundWithARerunStillPausesAtOnce; either input alone does not
// pause early.
func TestRedLoopStallNeedsNoChangeAndTheSameOutput(t *testing.T) {
	for _, tc := range []struct {
		name                       string
		changedTree, changedOutput bool
	}{
		{"TestSameOutputButAChangedTreeDoesNotPauseEarly", true, false},
		{"TestNoChangeButDifferentOutputDoesNotPauseEarly", false, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			requireRoundsPause(t, redLoop(t, tc.changedTree, tc.changedOutput).start(), 3)
		})
	}
}

func TestRetryAtTheRoundPauseGrantsRounds(t *testing.T) {
	h := redLoop(t, true, true)
	e := h.start()
	requireRoundsPause(t, e, 3)
	// Reload to exercise the durable grant across daemon restarts.
	if err := e.RetryNote(context.Background(), "continue", 2); err != nil {
		t.Fatal(err)
	}
	requireRoundsPause(t, e, 5)
	saved, err := h.store.Open(e.Snapshot().ID)
	if err != nil {
		t.Fatal(err)
	}
	e = Load(h.deps, h.proj, saved)
	if err := e.RetryNote(context.Background(), "continue", 1); err != nil {
		t.Fatal(err)
	}
	requireRoundsPause(t, e, 6)
	if !strings.Contains(h.runner.requests()[3].Brief, "continue") {
		t.Fatal("retry note lost")
	}
}

// S346 (*proposed*; adj 479): ork retry RUN --allow PATTERN grants a pattern
// to one run's implementer.

// grantBase is the implementer allowlist of the run a grant test builds.
var grantBase = []string{"Read", "Edit", "Bash(go test*)"}

// grantedRedLoop is a red loop at its rounds pause (round 3) whose project
// gives the implementer grantBase, and an implementer that was denied git mv
// in its last round.
func grantedRedLoop(t *testing.T) (*harness, *Engine) {
	t.Helper()
	h := redLoop(t, true, true)
	h.cfg.Project.Permissions = map[string]registry.Permission{RoleImplementer: {Allow: append([]string(nil), grantBase...)}}
	h.proj = h.cfg.Project
	h.runner.script = func(req Request, n int) (Result, error) {
		if req.Role == RoleImplementer && req.Round == 3 {
			res := defaultResult(req)
			res.Denials = []runrec.DeniedCommand{{Tool: "Bash", Command: "git mv a.go b.go"}}
			return res, nil
		}
		return Result{}, nil
	}
	e := h.start()
	requireRoundsPause(t, e, 3)
	return h, e
}

// implementerAllowlists is the allowlist of each implementer request, in order.
func implementerAllowlists(h *harness) [][]string {
	var out [][]string
	for _, req := range h.runner.requests() {
		if req.Role == RoleImplementer {
			out = append(out, req.Allowlist)
		}
	}
	return out
}

func TestRetryAllowGrantsThePatternToThisRunOnly(t *testing.T) {
	h, e := grantedRedLoop(t)
	const pattern = "Bash(git mv*)"
	if err := e.RetryWith(context.Background(), RetryOptions{Rounds: 1, Allow: []string{pattern}}); err != nil {
		t.Fatal(err)
	}
	requireRoundsPause(t, e, 4)
	lists := implementerAllowlists(h)
	if len(lists) != 4 {
		t.Fatalf("implementer rounds %d, want 4", len(lists))
	}
	for i := 0; i < 3; i++ {
		if !reflect.DeepEqual(lists[i], grantBase) {
			t.Errorf("round %d allowlist %v, want the project's %v", i+1, lists[i], grantBase)
		}
	}
	if want := append(append([]string(nil), grantBase...), pattern); !reflect.DeepEqual(lists[3], want) {
		t.Errorf("round 4 allowlist %v, want %v", lists[3], want)
	}
	if got := e.Snapshot().Grants; !reflect.DeepEqual(got, []string{pattern}) {
		t.Errorf("record grants %v, want [%s]", got, pattern)
	}
	saved, err := h.store.Open(e.Snapshot().ID)
	if err != nil {
		t.Fatal(err)
	}
	if got := saved.Snapshot().Grants; !reflect.DeepEqual(got, []string{pattern}) {
		t.Errorf("stored grants %v, want [%s]", got, pattern)
	}
	// The registry project is not written.
	if got := h.cfg.Project.Permissions[RoleImplementer].Allow; !reflect.DeepEqual(got, grantBase) {
		t.Errorf("project allowlist %v, want %v", got, grantBase)
	}
	// The grant lasts: a later retry without --allow keeps it.
	if err := e.RetryWith(context.Background(), RetryOptions{Rounds: 1}); err != nil {
		t.Fatal(err)
	}
	if lists = implementerAllowlists(h); len(lists) != 5 || !slices.Contains(lists[4], pattern) {
		t.Errorf("a later round lost the grant: %v", lists)
	}
}

func TestRetryAllowKeepsGrantsDeduplicatedInOrder(t *testing.T) {
	h, e := grantedRedLoop(t)
	if err := e.RetryWith(context.Background(), RetryOptions{Rounds: 1, Allow: []string{"Bash(git mv*)", "Bash(git rm*)", "Bash(git mv*)"}}); err != nil {
		t.Fatal(err)
	}
	requireRoundsPause(t, e, 4)
	if err := e.RetryWith(context.Background(), RetryOptions{Rounds: 1, Allow: []string{"Bash(git rm*)", "Bash(make*)"}}); err != nil {
		t.Fatal(err)
	}
	requireRoundsPause(t, e, 5)
	want := []string{"Bash(git mv*)", "Bash(git rm*)", "Bash(make*)"}
	if got := e.Snapshot().Grants; !reflect.DeepEqual(got, want) {
		t.Errorf("grants %v, want %v", got, want)
	}
	lists := implementerAllowlists(h)
	if got, wantList := lists[len(lists)-1], append(append([]string(nil), grantBase...), want...); !reflect.DeepEqual(got, wantList) {
		t.Errorf("last allowlist %v, want %v", got, wantList)
	}
}

func TestRetryAllowIsNotGivenToReadOnlyRoles(t *testing.T) {
	h, e := grantedRedLoop(t)
	h.checks.reset(CheckOutput{OK: true, Output: "ok\n"})
	if err := e.RetryWith(context.Background(), RetryOptions{Rounds: 1, Allow: []string{"Bash(git mv*)"}}); err != nil {
		t.Fatal(err)
	}
	requireState(t, e, runrec.StateAwaitingApproval)
	seen := map[string]bool{}
	for _, req := range h.runner.requests() {
		if req.Round != 4 {
			continue
		}
		seen[req.Role] = true
		// The implementer's round 4 allowlist is checked in
		// TestRetryAllowGrantsThePatternToThisRunOnly (lists[3]).
		if req.Role == RoleReviewer || req.Role == RoleGate {
			if !req.ReadOnly || len(req.Allowlist) != 0 {
				t.Errorf("%s round 4: read-only %v allowlist %v, want read-only and no list", req.Role, req.ReadOnly, req.Allowlist)
			}
		}
	}
	if !seen[RoleReviewer] || !seen[RoleGate] {
		t.Fatalf("roles of round 4: %v", h.runner.roles())
	}
}

func TestRetryAllowRefusalsStoreNothing(t *testing.T) {
	for name, tc := range map[string]struct {
		perm  registry.Permission
		allow []string
		want  string
	}{
		"a blank pattern":       {registry.Permission{Allow: grantBase}, []string{"Bash(git mv*)", " "}, "blank pattern"},
		"a newline":             {registry.Permission{Allow: grantBase}, []string{"Bash(git mv*)\nRead"}, "newline"},
		"a read-only implement": {registry.Permission{Preset: "read-only"}, []string{"Bash(git mv*)"}, "read-only"},
	} {
		t.Run(name, func(t *testing.T) {
			h := redLoop(t, true, true)
			h.cfg.Project.Permissions = map[string]registry.Permission{RoleImplementer: tc.perm}
			h.proj = h.cfg.Project
			e := h.start()
			limit := requireRoundsPause(t, e, 3).RoundLimit
			err := e.RetryWith(context.Background(), RetryOptions{Rounds: 1, Allow: tc.allow})
			if !IsRefusal(err) || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("retry error %v, want a refusal naming %q", err, tc.want)
			}
			rec := requireRoundsPause(t, e, 3)
			if len(rec.Grants) != 0 || rec.RoundLimit != limit {
				t.Errorf("a refused retry changed the record: grants %v, round limit %d, was %d", rec.Grants, rec.RoundLimit, limit)
			}
			if len(h.runner.requests()) != 3 {
				t.Errorf("a role ran after the refused retry: %v", h.runner.roles())
			}
		})
	}
}

func TestLockedWritesAreRetriedWithBackoffAndLogged(t *testing.T) {
	locked := clitest.Reply{Stdout: `{"error":{"code":"locked","message":"busy","command":"note"}}`, Exit: 3}
	h := newHarness(t, func(o *harnessOpts) {
		o.routes = []clitest.Route{{Tool: "slicer", Args: []string{"note", item}, Prefix: true,
			Seq: []clitest.Reply{locked, locked, {Stdout: `{"id":"S04","added":true}`}}}}
	})
	h.runner.script = func(req Request, n int) (Result, error) {
		if req.Role == RoleGate && req.Round == 1 {
			return Result{Exit: ExitOK, Session: "sess-gate", Report: gateFail}, nil
		}
		return Result{}, nil
	}
	e := h.start()
	rec := requireState(t, e, runrec.StateAwaitingApproval)
	if n := len(h.calls("slicer", "note")); n != 3 {
		t.Fatalf("%d note calls, want 3", n)
	}
	if !reflect.DeepEqual(h.sleep.delays, h.deps.Backoff[:2]) {
		t.Errorf("delays %v", h.sleep.delays)
	}
	var notes []runrec.Write
	for _, w := range rec.Writes {
		if w.Tool == "slicer" && len(w.Argv) > 0 && w.Argv[0] == "note" {
			notes = append(notes, w)
		}
	}
	if len(notes) != 3 || notes[0].Code != "locked" || notes[0].Retry != 0 || notes[1].Retry != 1 || notes[1].Code != "locked" || notes[2].Retry != 2 || notes[2].Exit != 0 || notes[2].Code != "" {
		t.Fatalf("note writes: %+v", notes)
	}
}

func TestEveryWriteIsInWritesAndNoReadIs(t *testing.T) {
	h := newHarness(t)
	h.runner.script = func(req Request, n int) (Result, error) {
		if req.Role == RoleGate && req.Round == 1 {
			return Result{Exit: ExitOK, Session: "sess-gate", Report: gateFail}, nil
		}
		return Result{}, nil
	}
	e := h.start()
	if err := e.Approve(context.Background()); err != nil {
		t.Fatal(err)
	}
	rec := requireState(t, e, runrec.StateCommitted)

	isWrite := func(tool string, args []string) bool {
		if tool == "git" {
			a := args[2:] // after -C DIR
			switch a[0] {
			case "worktree", "add", "commit", "merge", "branch", "push":
				return true
			}
			return false
		}
		switch args[0] {
		case "note", "land", "render":
			return true
		case "relay-run":
			return args[1] != "list"
		}
		return false
	}
	strip := func(args []string) []string {
		var out []string
		for i := 0; i < len(args); i++ {
			if (args[i] == "--root" || args[i] == "-C") && i+1 < len(args) {
				i++
				continue
			}
			out = append(out, args[i])
		}
		return out
	}
	var want [][]string
	for _, c := range h.fake.Calls() {
		if isWrite(c.Tool, c.Args) {
			want = append(want, append([]string{c.Tool}, strip(c.Args)...))
		}
	}
	var got [][]string
	for _, w := range rec.Writes {
		if w.Tool == "git" && w.Argv[0] == "exclude" {
			continue // ork's own edit of info/exclude, not a git call
		}
		got = append(got, append([]string{w.Tool}, w.Argv...))
		if w.Root == "" || w.At.IsZero() {
			t.Errorf("incomplete write: %+v", w)
		}
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("writes[] differs from the calls that change something\n got: %q\nwant: %q", got, want)
	}
	if len(got) < 14 {
		t.Fatalf("only %d writes: %q", len(got), got)
	}
}

func TestContractCheckAcceptsTheSetAndRefusesOthers(t *testing.T) {
	for line, wantErr := range map[string]string{
		"Contract: relay v7":   "v7",
		"Contract: relay v8":   "v8",
		"Contract: relay v9":   "v9",
		"Contract: relay v10":  "v10",
		"Contract: relay v11":  "v11",
		"Contract: relay v12":  "",
		"Contract: relay v13":  "",
		"Contract: relay v6":   "v6",
		"something else":       "contract line",
		"Contract: relay v7 x": "contract line",
	} {
		h := newHarness(t, func(o *harnessOpts) {
			o.routesFor = func(P, W string) []clitest.Route {
				file, recordedAs := "relay-v13.json", `"contract": "relay v13"`
				raw, err := os.ReadFile(filepath.Join("..", "..", "testdata", "cli", "slicer", file))
				if err != nil {
					t.Fatal(err)
				}
				return []clitest.Route{{Tool: "slicer", Args: []string{"ai", "relay", "--json", "--root", P}, Stdout: strings.Replace(string(raw), recordedAs, `"contract": "`+strings.TrimPrefix(line, "Contract: ")+`"`, 1)}}
			}
		})
		_, err := New(context.Background(), h.deps, h.cfg)
		if wantErr == "" {
			if err != nil {
				t.Errorf("%q: %v", line, err)
			}
			continue
		}
		if err == nil || !strings.Contains(err.Error(), wantErr) {
			t.Errorf("%q: error %v, want one mentioning %q", line, err, wantErr)
		}
		if n := len(h.fake.CallsTo("git")); n != 0 {
			t.Errorf("%q: %d git calls before the contract was accepted", line, n)
		}
		if runs, _ := h.store.List(); len(runs) != 0 {
			t.Errorf("%q: a run record was created", line)
		}
	}
}

// A project pinned to a version other than the one its slicer serves: slicer
// refuses `ai relay` with the recorded contract_mismatch error (exit 2).
func TestNewRefusesAProjectWhoseSlicerReportsContractMismatch(t *testing.T) {
	h := newHarness(t, func(o *harnessOpts) {
		o.routesFor = func(P, W string) []clitest.Route {
			return []clitest.Route{{Tool: "slicer", Args: []string{"ai", "relay", "--json", "--root", P}, File: filepath.Join("..", "..", "testdata", "cli", "slicer", "error-contract-mismatch.json"), Exit: 2}}
		}
	})
	_, err := New(context.Background(), h.deps, h.cfg)
	var tool *clirun.ToolError
	if !errors.As(err, &tool) || tool.Code != "contract_mismatch" || !strings.Contains(err.Error(), "pins relay v11") || !strings.Contains(err.Error(), "serves relay v12") {
		t.Fatalf("error %v, want contract_mismatch naming both versions", err)
	}
	if n := len(h.fake.CallsTo("git")); n != 0 {
		t.Errorf("%d git calls before the contract was accepted", n)
	}
	if runs, _ := h.store.List(); len(runs) != 0 {
		t.Errorf("a run record was created: %d", len(runs))
	}
}

func TestNewRefusesAProjectWhoseAdjPinDoesNotMatch(t *testing.T) {
	h := newHarness(t, func(o *harnessOpts) {
		o.project = func(p *registry.Project) { p.Adj = true }
		o.routesFor = func(P, W string) []clitest.Route {
			return []clitest.Route{{Tool: "adj", Args: []string{"contract", "--json", "--root", P}, Stdout: `{"contract":"adj-json v1","version":1,"pinned":2}`}}
		}
	})
	h.deps.Adj = adjcli.Client{Bin: h.fake.Bin("adj")}
	_, err := New(context.Background(), h.deps, h.cfg)
	if err == nil || !strings.Contains(err.Error(), "v2") || !strings.Contains(err.Error(), "v1") {
		t.Fatalf("error %v, want one naming both versions", err)
	}
	if runs, _ := h.store.List(); len(runs) != 0 {
		t.Fatalf("a run record was created: %d", len(runs))
	}
}

func TestNewRefusesAnAdjContractOutsideTheAcceptedSet(t *testing.T) {
	h := newHarness(t, func(o *harnessOpts) {
		o.project = func(p *registry.Project) { p.Adj = true }
		o.routesFor = func(P, W string) []clitest.Route {
			return []clitest.Route{{Tool: "adj", Args: []string{"contract", "--json", "--root", P}, Stdout: `{"contract":"adj-json v2","version":2,"pinned":null}`}}
		}
	})
	h.deps.Adj = adjcli.Client{Bin: h.fake.Bin("adj")}
	_, err := New(context.Background(), h.deps, h.cfg)
	if err == nil || !strings.Contains(err.Error(), "v2") {
		t.Fatalf("error %v, want a refusal of v2", err)
	}
}

func TestNewSkipsTheAdjCheckWhenAdjIsOff(t *testing.T) {
	h := newHarness(t, func(o *harnessOpts) {
		o.project = func(p *registry.Project) { p.Adj = false }
		o.routesFor = func(P, W string) []clitest.Route {
			return []clitest.Route{{Tool: "adj", Args: []string{"contract", "--json", "--root", P}, Exit: 1, Stdout: `{"error":{"code":"contract_mismatch","message":"pins v2 speaks v1"}}`}}
		}
	})
	h.deps.Adj = adjcli.Client{Bin: h.fake.Bin("adj")}
	if _, err := New(context.Background(), h.deps, h.cfg); err != nil {
		t.Fatal(err)
	}
	if n := len(h.fake.CallsTo("adj")); n != 0 {
		t.Fatalf("%d adj calls at start", n)
	}
}

func TestNewRecordsTheRunAndRefusesBadInput(t *testing.T) {
	h := newHarness(t)
	e, err := New(context.Background(), h.deps, h.cfg)
	if err != nil {
		t.Fatal(err)
	}
	rec := e.Snapshot()
	if rec.ID != "ork-20261019-161201-a1b2" || rec.State != runrec.StateSetup || rec.Contract != 12 || rec.Round != 1 || rec.Item != item {
		t.Fatalf("record: %+v", rec)
	}
	if !reflect.DeepEqual(rec.Lineup, h.cfg.Lineup) || rec.Worktree != h.W || rec.Branch != item {
		t.Fatalf("lineup/worktree: %+v", rec)
	}
	if len(h.fake.CallsTo("git")) != 0 {
		t.Errorf("New must change nothing in the project")
	}

	for name, edit := range map[string]func(*Config){
		"no item":        func(c *Config) { c.Item = "" },
		"no implementer": func(c *Config) { delete(c.Lineup, RoleImplementer) },
		"no reviewer":    func(c *Config) { delete(c.Lineup, RoleReviewer) },
		"reviewer with a list": func(c *Config) {
			c.Project.Permissions = map[string]registry.Permission{"reviewer": {Allow: []string{"Edit"}}}
		},
	} {
		cfg := h.cfg
		cfg.Lineup = map[string][]runrec.LineupEntry{}
		for k, v := range h.cfg.Lineup {
			cfg.Lineup[k] = v
		}
		edit(&cfg)
		if _, err := New(context.Background(), h.deps, cfg); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}

func TestNewRetriesTheRunIDWhenItsDirectoryExists(t *testing.T) {
	h := newHarness(t)
	suffixes := []string{"aaaaaaaa", "bbbbbbbb"}
	calls := 0
	h.deps.RandHex = func() string {
		s := suffixes[min(calls, len(suffixes)-1)]
		calls++
		return s
	}
	if err := os.MkdirAll(h.store.RunDir("ork-20261019-161201-aaaaaaaa"), 0o700); err != nil {
		t.Fatal(err)
	}
	e, err := New(context.Background(), h.deps, h.cfg)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	if got := e.Snapshot().ID; got != "ork-20261019-161201-bbbbbbbb" {
		t.Errorf("ID %q, want the second suffix", got)
	}
	if calls != 2 {
		t.Errorf("RandHex called %d times, want 2", calls)
	}
}

func TestNewGivesUpAfterEightCollidingRunIDs(t *testing.T) {
	h := newHarness(t)
	calls := 0
	h.deps.RandHex = func() string { calls++; return "aaaaaaaa" }
	if err := os.MkdirAll(h.store.RunDir("ork-20261019-161201-aaaaaaaa"), 0o700); err != nil {
		t.Fatal(err)
	}
	_, err := New(context.Background(), h.deps, h.cfg)
	if err == nil || !errors.Is(err, os.ErrExist) {
		t.Fatalf("error %v, want one wrapping os.ErrExist", err)
	}
	if calls != 8 {
		t.Errorf("RandHex called %d times, want 8", calls)
	}
	entries, err := os.ReadDir(h.store.Dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 || entries[0].Name() != "ork-20261019-161201-aaaaaaaa" {
		t.Errorf("run directories: %v, want only the pre-made one", entries)
	}
}

func TestNewRunIDEndsInEightHexDigits(t *testing.T) {
	h := newHarness(t)
	h.deps.RandHex = nil
	e, err := New(context.Background(), h.deps, h.cfg)
	if err != nil {
		t.Fatal(err)
	}
	if id := e.Snapshot().ID; !regexp.MustCompile(`^ork-\d{8}-\d{6}-[0-9a-f]{8}$`).MatchString(id) {
		t.Errorf("ID %q, want ork-DATE-TIME- and eight hex digits", id)
	}
}

func TestNewBudgetsOverrideFallsBackPerField(t *testing.T) {
	for name, tc := range map[string]struct {
		override registry.Budgets
		want     registry.Budgets
	}{
		"unset":   {registry.Budgets{}, registry.Budgets{Minutes: 60, Tokens: 10000}},
		"minutes": {registry.Budgets{Minutes: 90}, registry.Budgets{Minutes: 90, Tokens: 10000}},
		"tokens":  {registry.Budgets{Tokens: 20000}, registry.Budgets{Minutes: 60, Tokens: 20000}},
		"both":    {registry.Budgets{Minutes: 90, Tokens: 20000}, registry.Budgets{Minutes: 90, Tokens: 20000}},
	} {
		t.Run(name, func(t *testing.T) {
			h := newHarness(t)
			h.cfg.Project.Budgets = registry.Budgets{Minutes: 60, Tokens: 10000}
			h.cfg.Budgets = tc.override
			e, err := New(context.Background(), h.deps, h.cfg)
			if err != nil {
				t.Fatal(err)
			}
			run, err := h.store.Open(e.Snapshot().ID)
			if err != nil {
				t.Fatal(err)
			}
			if got := run.Snapshot().Budgets; got != tc.want {
				t.Fatalf("recorded budgets: got %+v, want %+v", got, tc.want)
			}
			if h.cfg.Project.Budgets != (registry.Budgets{Minutes: 60, Tokens: 10000}) {
				t.Fatal("override changed the project budgets")
			}
		})
	}
}

func TestAdjAskRunsInTheMainCheckoutNotTheWorktree(t *testing.T) {
	h := newHarness(t)
	e, err := New(context.Background(), h.deps, h.cfg)
	if err != nil {
		t.Fatal(err)
	}
	if e.AdjRoot() != h.P || e.AdjRoot() == e.Snapshot().Worktree {
		t.Fatalf("AdjRoot %q, project %q, worktree %q", e.AdjRoot(), h.P, e.Snapshot().Worktree)
	}
}

func TestTheRunRecordOnDiskFollowsTheEngine(t *testing.T) {
	h := newHarness(t)
	e := h.start()
	run, err := h.store.Open(e.Snapshot().ID)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(run.Snapshot(), e.Snapshot()) {
		t.Fatalf("disk and memory differ")
	}
}

func TestRunnerErrorIsAnExitOfClassError(t *testing.T) {
	h := newHarness(t)
	h.runner.script = func(req Request, n int) (Result, error) { return Result{}, errors.New("claude: not found") }
	e := h.start()
	rec := requireState(t, e, runrec.StateStopped)
	if !strings.Contains(rec.Reason, "claude: not found") || rec.Roles[0].Exit != "error" || rec.Roles[0].Running() {
		t.Fatalf("reason %q, role %+v", rec.Reason, rec.Roles[0])
	}
	if !strings.Contains(rec.Roles[0].Reason, "claude: not found") {
		t.Fatalf("role cause = %q", rec.Roles[0].Reason)
	}
}

func TestFailedRoleKeepsItsCause(t *testing.T) {
	for _, class := range []ExitClass{ExitError, ExitOK} {
		t.Run(string(class), func(t *testing.T) {
			h := newHarness(t)
			h.runner.script = func(req Request, n int) (Result, error) {
				if req.Role == RoleImplementer {
					return Result{Exit: class, Reason: "local role exceeded 90m", Report: implReport}, nil
				}
				return defaultResult(req), nil
			}
			e := h.start()
			rec := e.Snapshot()
			if class == ExitError {
				rec = requireState(t, e, runrec.StateStopped)
			}
			if got := rec.Roles[0].Exit; got != string(class) {
				t.Errorf("exit = %q, want %q", got, class)
			}
			want := ""
			if class != ExitOK {
				want = "local role exceeded 90m"
			}
			if got := rec.Roles[0].Reason; got != want {
				t.Errorf("role cause = %q, want %q", got, want)
			}
		})
	}
}

func TestFailReasonText(t *testing.T) {
	for _, tc := range []struct {
		name   string
		class  ExitClass
		reason string
		err    error
		want   string
	}{
		{"error", ExitError, "", errors.New("a\n  b"), "error: a b"},
		{"reason", ExitError, "local role exceeded 90m", nil, "local role exceeded 90m"},
		{"class", ExitRateLimited, "", nil, "rate_limited"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := failReason(tc.class, tc.reason, tc.err); got != tc.want {
				t.Errorf("cause = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestChecksLogIsWrittenAt0600EvenOverAnExistingFile(t *testing.T) {
	h := newHarness(t)
	h.checks.outputs = []CheckOutput{{OK: true, Output: "ok\n"}}
	e, err := New(context.Background(), h.deps, h.cfg)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(h.store.RunDir(e.Snapshot().ID), "checks-1.log")
	if err := os.WriteFile(path, []byte("old"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := e.Run(context.Background()); err != nil {
		t.Fatal(err)
	}
	requireState(t, e, runrec.StateAwaitingApproval)
	fi, err := os.Stat(path)
	if err != nil || fi.Mode().Perm() != 0o600 {
		t.Fatalf("checks log mode %v, %v; want 600", fi, err)
	}
	if b, _ := os.ReadFile(path); string(b) == "old" {
		t.Fatalf("the checks log was not rewritten")
	}
}

func TestPatternIdLower(t *testing.T) {
	for _, tc := range []struct{ pattern, want string }{
		{".worktrees/{id_lower}", ".worktrees/s78"},
		{".worktrees/{id}", ".worktrees/S78"},
		{"{id}/{id_lower}/{id_lower}/{other}", "S78/s78/s78/{other}"},
		{"Fixed/{id_lower}", "Fixed/s78"},
	} {
		t.Run(tc.pattern, func(t *testing.T) {
			p := registry.Project{Path: "/project", WorktreePattern: tc.pattern, BranchPattern: tc.pattern}
			if got := worktreePath(p, "S78"); got != filepath.Join(p.Path, tc.want) {
				t.Errorf("worktree = %q, want %q", got, filepath.Join(p.Path, tc.want))
			}
			if got := branchName(p, "S78"); got != tc.want {
				t.Errorf("branch = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestEngineStartReadsTheContractOnce(t *testing.T) {
	h := newHarness(t)
	if _, err := New(context.Background(), h.deps, h.cfg); err != nil {
		t.Fatal(err)
	}
	if n := len(h.calls("slicer", "ai", "relay")); n != 1 {
		t.Fatalf("contract reads = %d, want 1", n)
	}
}

func TestEngineStartKeepsTheContractErrorTexts(t *testing.T) {
	for _, invalid := range []bool{false, true} {
		t.Run(fmt.Sprint(invalid), func(t *testing.T) {
			h := newHarness(t, func(o *harnessOpts) {
				o.routesFor = func(P, W string) []clitest.Route {
					raw, err := os.ReadFile(filepath.Join("..", "..", "testdata", "cli", "slicer", "relay-v12.json"))
					if err != nil {
						t.Fatal(err)
					}
					s := string(raw)
					if invalid {
						s = strings.ReplaceAll(s, `"key": "finding_kinds"`, `"key": "missing"`)
					} else {
						s = strings.Replace(s, `"contract": "relay v12"`, `"contract": "relay v14"`, 1)
					}
					return []clitest.Route{{Tool: "slicer", Args: []string{"ai", "relay", "--json", "--root", P}, Stdout: s}}
				}
			})
			_, err := New(context.Background(), h.deps, h.cfg)
			if err == nil {
				t.Fatal("missing contract error")
			}
			if invalid {
				if !strings.HasPrefix(err.Error(), "slicer ai relay --json: relay conformance missing finding_kinds") {
					t.Fatalf("conformance error: %v", err)
				}
			} else if !strings.Contains(err.Error(), "v14") || strings.HasPrefix(err.Error(), "slicer ai relay --json:") {
				t.Fatalf("version error: %v", err)
			}
		})
	}
}

// S239: a red project check is run again once before a fix round.

func goFailOutput(tests ...string) string {
	var b strings.Builder
	b.WriteString("ok  \tgithub.com/x/y/clean\t0.1s\n")
	for _, name := range tests {
		fmt.Fprintf(&b, "--- FAIL: %s (0.01s)\n    %s_test.go:12: got 1, want 2\n", name, strings.ToLower(name))
	}
	b.WriteString("FAIL\nFAIL\tgithub.com/x/y/broken\t0.5s\n")
	return b.String()
}

func filler(n int) string {
	var b strings.Builder
	for b.Len() < n {
		b.WriteString("goroutine 17 [select]: unrelated dump line that fills the log\n")
	}
	return b.String()
}

func TestRedCheckIsRunAgainOnceBeforeAFixRound(t *testing.T) {
	h := newHarness(t)
	h.checks.outputs = []CheckOutput{{Output: "first run failed: boom\n"}, {OK: true, Output: "second run passed\n"}}
	rec := requireState(t, h.start(), runrec.StateAwaitingApproval)
	if got, want := h.runner.roles(), []string{"implementer-1", "reviewer-1", "gate-1"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("role rounds %v, want %v", got, want)
	}
	if len(h.checks.calls) != 2 {
		t.Errorf("the project command ran %d times, want 2: %v", len(h.checks.calls), h.checks.calls)
	}
	if len(rec.Checks) != 1 || !rec.Checks[0].OK || rec.Checks[0].Attempts != 2 || !rec.Checks[0].Flaky {
		t.Fatalf("checks: %+v", rec.Checks)
	}
	log := h.readReport(rec, "checks-1.log")
	first, second := strings.Index(log, "first run failed: boom"), strings.Index(log, "second run passed")
	if first < 0 || second < first {
		t.Fatalf("the log holds both outputs in order:\n%s", log)
	}
	if head := log[first:second]; !strings.Contains(head, "$ go test ./... (run again once: the first run failed)") {
		t.Errorf("a heading says the second output is a rerun:\n%s", log)
	}
}

func TestCheckThatStaysRedSendsOneFixRoundWithTheFailures(t *testing.T) {
	h := newHarness(t)
	h.checks.outputs = []CheckOutput{{Output: goFailOutput("TestSecond")}, {Output: goFailOutput("TestSecond")}, {OK: true, Output: "ok\n"}}
	rec := requireState(t, h.start(), runrec.StateAwaitingApproval)
	if got, want := h.runner.roles(), []string{"implementer-1", "implementer-2", "reviewer-2", "gate-2"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("role rounds %v, want %v", got, want)
	}
	// Two runs for the red round, one for the round after the fix.
	if len(h.checks.calls) != 3 {
		t.Errorf("project command calls: %v", h.checks.calls)
	}
	if c := rec.Checks[0]; c.OK || c.Attempts != 2 || c.Flaky {
		t.Errorf("checks[0]: %+v", c)
	}
	if c := rec.Checks[1]; !c.OK || c.Attempts != 0 || c.Flaky {
		t.Errorf("checks[1] ran once: %+v", c)
	}
	brief := h.runner.requests()[1].Brief
	list, tailAt := strings.Index(brief, "The failing tests and assertion lines"), strings.Index(brief, "The end of the output:")
	if list < 0 || tailAt < list {
		t.Fatalf("the failing tests come before the tail:\n%s", brief)
	}
	for _, want := range []string{"--- FAIL: TestSecond (0.01s)", "testsecond_test.go:12: got 1, want 2", "FAIL\tgithub.com/x/y/broken"} {
		if !strings.Contains(brief[list:tailAt], want) {
			t.Errorf("the excerpt lacks %q:\n%s", want, brief[list:tailAt])
		}
	}
	if !strings.Contains(brief, "failed in both runs") {
		t.Errorf("the brief does not say the check failed twice:\n%s", brief)
	}
	if strings.Contains(brief, "Failed on the first run only") {
		t.Errorf("both runs failed the same test:\n%s", brief)
	}
}

func fixBriefFor(t *testing.T, output string) string {
	t.Helper()
	h := newHarness(t)
	h.checks.outputs = []CheckOutput{{Output: output}, {Output: output}, {OK: true, Output: "ok\n"}}
	requireState(t, h.start(), runrec.StateAwaitingApproval)
	return h.runner.requests()[1].Brief
}

func TestFixBriefKeepsTheAssertionWhenTheOutputIsLong(t *testing.T) {
	early := "--- FAIL: TestEarly (0.01s)\n    early_test.go:7: got 1, want 2\n"
	baseline := fixBriefFor(t, early)
	long := fixBriefFor(t, early+filler(60000))
	for _, want := range []string{"--- FAIL: TestEarly (0.01s)", "early_test.go:7: got 1, want 2"} {
		if !strings.Contains(long, want) {
			t.Errorf("the brief lost %q:\n%.1500s", want, long)
		}
	}
	// S831 bounds check output growth, so brief text added by other slices does not count.
	growth := len(long) - len(baseline)
	limit := 30000 + 2*excerptLimit + 1000
	if growth > limit {
		t.Errorf("the brief grew by %d bytes over the baseline, want at most %d", growth, limit)
	}
	if growth <= 20000 {
		t.Errorf("the brief grew by only %d bytes; the output tail is missing", growth)
	}
}

func TestFixBriefListsTestsThatFailedOnlyOnTheFirstRun(t *testing.T) {
	h := newHarness(t)
	h.checks.outputs = []CheckOutput{{Output: goFailOutput("TestA", "TestB")}, {Output: goFailOutput("TestB")}, {OK: true, Output: "ok\n"}}
	requireState(t, h.start(), runrec.StateAwaitingApproval)
	brief := h.runner.requests()[1].Brief
	if !strings.Contains(brief, "Failed on the first run only: `TestA`.") {
		t.Errorf("the brief does not name TestA:\n%s", brief)
	}
	if strings.Contains(brief, "TestB.") {
		t.Errorf("TestB failed in both runs:\n%s", brief)
	}
	list, tailAt := strings.Index(brief, "The failing tests and assertion lines"), strings.Index(brief, "The end of the output:")
	if list < 0 || tailAt < list {
		t.Fatalf("no excerpt ahead of the tail:\n%s", brief)
	}
	if strings.Contains(brief[list:tailAt], "--- FAIL: TestA ") || !strings.Contains(brief[list:tailAt], "--- FAIL: TestB ") {
		t.Errorf("the excerpt shows the second run's failures:\n%s", brief[list:tailAt])
	}
}

func TestTimedOutCheckIsNotRunAgain(t *testing.T) {
	h := newHarness(t)
	h.checks.outputs = []CheckOutput{{TimedOut: true, Output: "\ntimed out after 10m0s\n"}, {OK: true, Output: "ok\n"}}
	rec := requireState(t, h.start(), runrec.StateAwaitingApproval)
	if got, want := h.runner.roles(), []string{"implementer-1", "implementer-2", "reviewer-2", "gate-2"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("role rounds %v, want %v", got, want)
	}
	if len(h.checks.calls) != 2 {
		t.Errorf("one call for the timed-out round and one after the fix: %v", h.checks.calls)
	}
	if c := rec.Checks[0]; c.OK || c.Attempts != 0 || c.Flaky {
		t.Errorf("checks[0]: %+v", c)
	}
	if strings.Contains(h.readReport(rec, "checks-1.log"), "run again once") {
		t.Errorf("a timeout is not run again")
	}
}

func TestGreenCheckRunsOnce(t *testing.T) {
	h := newHarness(t)
	rec := requireState(t, h.start(), runrec.StateAwaitingApproval)
	if len(h.checks.calls) != 1 || len(h.calls("slicer", "check")) != 1 {
		t.Errorf("project command %d times, slicer check %d times", len(h.checks.calls), len(h.calls("slicer", "check")))
	}
	if c := rec.Checks[0]; c.Attempts != 0 || c.Flaky {
		t.Errorf("a first-time pass records neither field: %+v", c)
	}
}

func TestRedSlicerCheckIsNotRunAgain(t *testing.T) {
	h := newHarness(t, func(o *harnessOpts) {
		o.routesFor = func(P, W string) []clitest.Route {
			return []clitest.Route{redThenGreenSlicerCheck(W, `{"ok":false,"stale_render":[],"orphan_render":["S99.md"],"stale_sync":[],"problems":[],"warnings":[]}`)}
		}
	})
	rec := requireState(t, h.start(), runrec.StateAwaitingApproval)
	// Round 1 is red on slicer check alone and goes to a fix round: each
	// round runs the project command once and slicer check once.
	if len(h.checks.calls) != 2 || len(h.calls("slicer", "check")) != 2 {
		t.Errorf("project command %d times, slicer check %d times, want 2 and 2", len(h.checks.calls), len(h.calls("slicer", "check")))
	}
	if c := rec.Checks[0]; c.OK || c.Attempts != 0 || c.Flaky {
		t.Errorf("checks[0]: %+v", c)
	}
}

// staleRenderJSON is `slicer check --json` red on a stale render of ROADMAP.md
// and nothing else (S1812).
const staleRenderJSON = `{"ok":false,"stale_render":["ROADMAP.md"],"stale_sync":[],"problems":[],"warnings":[]}`

// renderRoute answers `slicer render --json --root W` with exit (S1812).
func renderRoute(W string, exit int) clitest.Route {
	return clitest.Route{Tool: "slicer", Args: []string{"render", "--json", "--root", W}, Exit: exit}
}

// S1812: a round red only on stale renders is rendered by ork and checked again,
// and goes on to review without a fix round.
func TestStaleRenderOnlyRoundRendersAndRechecksWithoutAFixRound(t *testing.T) {
	h := newHarness(t, func(o *harnessOpts) {
		o.routesFor = func(P, W string) []clitest.Route {
			return []clitest.Route{redThenGreenSlicerCheck(W, staleRenderJSON), renderRoute(W, 0)}
		}
	})
	rec := requireState(t, h.start(), runrec.StateAwaitingApproval)
	if got, want := h.runner.roles(), []string{"implementer-1", "reviewer-1", "gate-1"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("roles %v, want %v: no fix round", got, want)
	}
	// One render from setup, one from the stale round.
	if n := len(h.calls("slicer", "render")); n != 2 {
		t.Errorf("slicer render ran %d times, want 2", n)
	}
	if len(rec.Checks) != 2 || rec.Checks[0].OK || rec.Checks[0].Log != "checks-1.log" || !rec.Checks[1].OK || rec.Checks[1].Log != "checks-render-1.log" {
		t.Fatalf("checks: %+v", rec.Checks)
	}
	if log := h.readReport(rec, "checks-1.log"); !strings.Contains(log, "ROADMAP.md") {
		t.Errorf("the red check's log lost its stale render:\n%s", log)
	}
}

// S1812: a stale render that the render does not clear is checked once more, and
// then goes to a fix round as before.
func TestStaleRenderOnlyRoundThatStaysStaleGoesToAFixRound(t *testing.T) {
	green := `{"ok":true,"stale_render":[],"stale_sync":[],"problems":[],"warnings":[]}`
	h := newHarness(t, func(o *harnessOpts) {
		o.routesFor = func(P, W string) []clitest.Route {
			return []clitest.Route{
				{Tool: "slicer", Args: []string{"check", "--json", "--root", W}, Seq: []clitest.Reply{
					{Stdout: staleRenderJSON, Exit: 1}, {Stdout: staleRenderJSON, Exit: 1}, {Stdout: green}}},
				renderRoute(W, 0),
			}
		}
	})
	requireState(t, h.start(), runrec.StateAwaitingApproval)
	// One render from setup, one from the stale round.
	if n := len(h.calls("slicer", "render")); n != 2 {
		t.Errorf("slicer render ran %d times, want 2", n)
	}
	if got, want := h.runner.roles(), []string{"implementer-1", "implementer-2", "reviewer-2", "gate-2"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("roles %v, want %v", got, want)
	}
	if brief := h.runner.requests()[1].Brief; !strings.Contains(brief, "ROADMAP.md") {
		t.Errorf("the stale render is not in the fix brief:\n%s", brief)
	}
}

// S1812: a red round that is stale renders and also has another failure keeps
// its fix round, and runs no render at the checks; the only render is setup's
// (adj 1306).
func TestStaleRenderWithAnotherFailureDoesNotRender(t *testing.T) {
	red := CheckOutput{Output: "red\n"}
	ok := CheckOutput{OK: true, Output: "ok\n"}
	cases := map[string]struct {
		check string
		cmd   []CheckOutput
	}{
		"project command red": {staleRenderJSON, []CheckOutput{red, red, ok}},
		"stale sync":          {slicerCheckJSON(t, []any{}, []string{"ROADMAP.md"}, []string{"AGENTS.md: out of date"}, nil), nil},
		"orphan render":       {slicerCheckJSON(t, []any{}, []string{"ROADMAP.md"}, nil, []string{"S99.md"}), nil},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			h := newHarness(t, func(o *harnessOpts) {
				o.routesFor = func(P, W string) []clitest.Route {
					return []clitest.Route{redThenGreenSlicerCheck(W, tc.check), renderRoute(W, 0)}
				}
			})
			h.checks.outputs = tc.cmd
			requireState(t, h.start(), runrec.StateAwaitingApproval)
			if got, want := h.runner.roles(), []string{"implementer-1", "implementer-2", "reviewer-2", "gate-2"}; !reflect.DeepEqual(got, want) {
				t.Errorf("role rounds %v, want %v", got, want)
			}
			if n := len(h.calls("slicer", "render")); n != 1 {
				t.Errorf("slicer render ran %d times, want 1: setup's only", n)
			}
		})
	}
}

// S1812: a render that fails pauses the run at checks, and no fix round starts.
func TestStaleRenderFailureOfRenderPausesTheRound(t *testing.T) {
	h := newHarness(t, func(o *harnessOpts) {
		o.routesFor = func(P, W string) []clitest.Route {
			return []clitest.Route{redThenGreenSlicerCheck(W, staleRenderJSON), {Tool: "slicer", Args: []string{"render", "--json", "--root", W}, Seq: []clitest.Reply{{Stdout: "{}"}, {Stderr: "render broke", Exit: 1}}}}
		}
	})
	rec := requireState(t, h.start(), runrec.StatePaused)
	if rec.Pending == nil || rec.Pending.Kind != runrec.PendingError || rec.Pending.State != runrec.StateChecks || !strings.HasPrefix(rec.Pending.Reason, "slicer render: ") {
		t.Fatalf("pending: %+v", rec.Pending)
	}
	if got := h.runner.roles(); !reflect.DeepEqual(got, []string{"implementer-1"}) {
		t.Errorf("roles %v: a failed render starts no fix round", got)
	}
}

// S1812: a round red on stale renders and also on a missing named test is not
// rendered, because the missing test is a failure the implementer must fix (S1561).
//
// ork:passes-on-base
func TestStaleRenderOnlyRoundWithAMissingNamedTestGoesToAFixRound(t *testing.T) {
	h := newHarness(t, func(o *harnessOpts) {
		o.routesFor = func(P, W string) []clitest.Route {
			routes := []clitest.Route{
				{Tool: "slicer", Args: []string{"show", item, "--json", "--lean", "--root", W},
					Stdout: sectionsSliceJSON(t, item, [2]string{"Failing tests", "- `TestNotWritten` (`x_test.go`, new): fails."})},
				redThenGreenSlicerCheck(W, staleRenderJSON),
				renderRoute(W, 0),
			}
			return append(routes, presentWorktreeRoutes(P, W)...)
		}
	})
	writeFile(t, filepath.Join(h.W, "go.mod"), "module github.com/x/y\n\ngo 1.27\n")
	h.runner.script = func(req Request, n int) (Result, error) {
		if req.Role == RoleImplementer && req.Round == 2 {
			writeFile(t, filepath.Join(h.W, "x_test.go"), "package y\n\nfunc TestNotWritten(t *testing.T) {}\n")
		}
		return Result{}, nil
	}
	requireState(t, h.start(), runrec.StateAwaitingApproval)
	if n := len(h.calls("slicer", "render")); n != 0 {
		t.Errorf("slicer render ran %d times, want 0: the round is red on a missing test too", n)
	}
	if got, want := h.runner.roles(), []string{"implementer-1", "implementer-2", "reviewer-2", "gate-2"}; !reflect.DeepEqual(got, want) {
		t.Errorf("role rounds %v, want %v", got, want)
	}
}

// S1812: the check after a render is judged for missing named tests like the
// round check, so a render cannot pass what the round check failed.
func TestStaleRenderCheckIsAlsoJudgedForMissingNamedTests(t *testing.T) {
	h := newHarness(t, func(o *harnessOpts) {
		o.routesFor = func(P, W string) []clitest.Route {
			routes := []clitest.Route{
				// The Files resync (S1816) reads the slice once more before the first
				// round's own read, so the reply for the check after the render (the
				// missing test) is the fourth, not the third.
				{Tool: "slicer", Args: []string{"show", item, "--json", "--lean", "--root", W}, Seq: []clitest.Reply{
					{Stdout: sliceJSON()},
					{Stdout: sliceJSON()},
					{Stdout: sliceJSON()},
					{Stdout: sectionsSliceJSON(t, item, [2]string{"Failing tests", "- `TestNotWritten` (`x_test.go`, new): fails."})},
					{Stdout: sliceJSON()},
				}},
				redThenGreenSlicerCheck(W, staleRenderJSON),
				renderRoute(W, 0),
			}
			return append(routes, presentWorktreeRoutes(P, W)...)
		}
	})
	writeFile(t, filepath.Join(h.W, "go.mod"), "module github.com/x/y\n\ngo 1.27\n")
	rec := requireState(t, h.start(), runrec.StateAwaitingApproval)
	if n := len(h.calls("slicer", "render")); n != 1 {
		t.Errorf("slicer render ran %d times, want 1", n)
	}
	if got, want := h.runner.roles(), []string{"implementer-1", "implementer-2", "reviewer-2", "gate-2"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("role rounds %v, want %v: the render check is red on the missing test", got, want)
	}
	if len(rec.Checks) != 3 || rec.Checks[1].Log != "checks-render-1.log" || rec.Checks[1].OK {
		t.Fatalf("checks: %+v", rec.Checks)
	}
	if log := h.readReport(rec, "checks-render-1.log"); !strings.Contains(log, "Failing tests names TestNotWritten, which no _test.go file in the worktree declares.") {
		t.Errorf("the render check's log lacks the missing test:\n%s", log)
	}
}

// TestSetupRendersTheNewWorktreesProjectFolder checks that a new worktree gets
// its renders from slicer render run in the project's folder of that worktree,
// never in the main checkout (adj 1306).
func TestSetupRendersTheNewWorktreesProjectFolder(t *testing.T) {
	for _, subfolder := range []bool{false, true} {
		t.Run(fmt.Sprint(subfolder), func(t *testing.T) {
			h := launchTrackingHarness(t, subfolder)
			e := launchTrackingSetup(t, h)
			requireState(t, e, runrec.StateImplement)
			want := e.Snapshot().Worktree
			if subfolder {
				want = filepath.Join(want, "project")
			}
			renders := h.calls("slicer", "render")
			if len(renders) != 1 || !reflect.DeepEqual(renders[0], []string{"render", "--json", "--root", want}) {
				t.Errorf("slicer render calls = %q, want one call with --root %s", renders, want)
			}
		})
	}
}

// TestSetupSkipsTheRenderWhenTheProjectFolderIsMissing checks that a project
// folder the new worktree does not hold is left to the checks: setup renders
// nothing and does not pause (adj 1306).
//
// ork:passes-on-base
func TestSetupSkipsTheRenderWhenTheProjectFolderIsMissing(t *testing.T) {
	h := launchTrackingHarness(t, false)
	h.proj.Path = filepath.Join(h.P, "untracked")
	writeFile(t, filepath.Join(h.proj.Path, "x.txt"), "not committed\n")
	e := launchTrackingSetup(t, h)
	requireState(t, e, runrec.StateImplement)
	if n := len(h.calls("slicer", "render")); n != 0 {
		t.Errorf("slicer render ran %d times with no project folder in the worktree, want 0", n)
	}
}

// TestSetupDoesNotRenderAReusedWorktree checks that setup renders nothing when
// the worktree exists before the run: only a worktree this setup creates is
// rendered (adj 1306).
//
// ork:passes-on-base
func TestSetupDoesNotRenderAReusedWorktree(t *testing.T) {
	h := launchTrackingHarness(t, false)
	gitRun(t, h.P, "worktree", "add", h.W, "-b", item)
	e := launchTrackingSetup(t, h)
	requireState(t, e, runrec.StateImplement)
	if n := len(h.calls("slicer", "render")); n != 0 {
		t.Errorf("slicer render ran %d times for a reused worktree, want 0", n)
	}
}

// TestSetupRenderFailurePausesBeforeTheRelayBegins checks that a failed render
// pauses setup before the ledger run begins, and that a retry, which finds the
// worktree, renders nothing and begins the run once (adj 1306).
func TestSetupRenderFailurePausesBeforeTheRelayBegins(t *testing.T) {
	h := launchTrackingHarness(t, false, func(o *harnessOpts) {
		o.routes = append(o.routes, clitest.Route{Tool: "slicer", Args: []string{"render"}, Prefix: true, Stderr: "render broke", Exit: 1})
	})
	e := launchTrackingSetup(t, h)
	rec := requireState(t, e, runrec.StatePaused)
	if rec.Pending == nil || rec.Pending.Kind != runrec.PendingError || rec.Pending.State != runrec.StateSetup || !strings.HasPrefix(rec.Pending.Reason, "slicer render: ") || strings.Contains(rec.Pending.Reason, "\n") {
		t.Fatalf("pending: %+v", rec.Pending)
	}
	if _, err := os.Stat(rec.Worktree); err != nil {
		t.Errorf("worktree does not exist after a failed render: %v", err)
	}
	if n := len(h.calls("slicer", "relay-run", "begin")); n != 0 {
		t.Errorf("relay-run begin ran %d times before the render succeeded, want 0", n)
	}
	if err := e.run.Update(func(r *runrec.Record) { r.State, r.Pending = runrec.StateSetup, nil }); err != nil {
		t.Fatal(err)
	}
	if err := e.setup(context.Background()); err != nil {
		t.Fatal(err)
	}
	requireState(t, e, runrec.StateImplement)
	if n := len(h.calls("slicer", "render")); n != 1 {
		t.Errorf("slicer render ran %d times across the retry, want 1", n)
	}
	if n := len(h.calls("slicer", "relay-run", "begin")); n != 1 {
		t.Errorf("relay-run begin ran %d times, want 1", n)
	}
}

func TestRerunThatCannotRunPausesLikeTheFirstRun(t *testing.T) {
	h := newHarness(t)
	h.checks.outputs = []CheckOutput{{Output: "red\n"}}
	h.checks.errAt = map[int]error{1: errors.New("sh went away")}
	rec := requireState(t, h.start(), runrec.StatePaused)
	if rec.Pending == nil || rec.Pending.Kind != runrec.PendingError || rec.Pending.State != runrec.StateChecks || rec.Pending.Reason != "check command: sh went away" {
		t.Fatalf("pending: %+v", rec.Pending)
	}
	if len(rec.Checks) != 0 || len(h.checks.calls) != 2 {
		t.Errorf("checks %+v, calls %v", rec.Checks, h.checks.calls)
	}
	if got := h.runner.roles(); len(got) != 1 {
		t.Errorf("no fix round starts: %v", got)
	}
}

func TestStalledRoundWithARerunStillPausesAtOnce(t *testing.T) {
	h := redLoop(t, false, false)
	e := h.start()
	r := requireRoundsPause(t, e, 2)
	if !strings.Contains(r.Pending.Reason, "no change in the worktree and the same check output as round 1") {
		t.Fatal(r.Pending.Reason)
	}
	if len(h.checks.calls) != 4 {
		t.Errorf("two rounds with two runs each: %v", h.checks.calls)
	}
	if len(r.Checks) != 2 || r.Checks[0].Attempts != 2 || r.Checks[1].Attempts != 2 || r.Checks[0].LogSHA256 == "" || r.Checks[0].LogSHA256 != r.Checks[1].LogSHA256 {
		t.Errorf("both rounds ran twice and their logs hash the same: %+v", r.Checks)
	}
}

func TestIdenticalRedLogAfterATreeChangeRerunsTheCheckBeforeTheNextRound(t *testing.T) {
	h := redLoop(t, true, false)
	h.deps.MaxRounds = 2
	r := requireRoundsPause(t, h.start(), 2)
	if got := h.runner.roles(); len(got) != 2 || got[0] != "implementer-1" || got[1] != "implementer-2" {
		t.Errorf("roles %v, want implementer-1 and implementer-2 only", got)
	}
	// Rounds 1 and 2 run the project command twice each (S239); the replay rerun twice more.
	if len(h.checks.calls) != 6 {
		t.Errorf("project command %d times, want 6: %v", len(h.checks.calls), h.checks.calls)
	}
	if len(r.Checks) != 3 {
		t.Fatalf("check rows: %+v", r.Checks)
	}
	for i, want := range []struct {
		round int
		log   string
	}{{1, "checks-1.log"}, {2, "checks-2.log"}, {2, "checks-replay-2.log"}} {
		if c := r.Checks[i]; c.Round != want.round || c.Log != want.log {
			t.Errorf("row %d: round %d log %s, want round %d log %s", i, c.Round, c.Log, want.round, want.log)
		}
	}
	if r.Feedback == nil || r.Feedback.File != "checks-replay-2.log" {
		t.Errorf("feedback %+v, want checks-replay-2.log", r.Feedback)
	}
}

func TestReplayRerunThatPassesLetsTheRoundGoOn(t *testing.T) {
	h := redLoop(t, true, false)
	h.checks.outputs = []CheckOutput{{Output: "broken\n"}, {Output: "broken\n"}, {Output: "broken\n"}, {Output: "broken\n"}, {OK: true, Output: "ok\n"}}
	requireState(t, h.start(), runrec.StateAwaitingApproval)
	want := []string{"implementer-1", "implementer-2", "reviewer-2", "gate-2"}
	if got := h.runner.roles(); strings.Join(got, ",") != strings.Join(want, ",") {
		t.Errorf("roles %v, want %v", got, want)
	}
}

func TestReplayRerunWithNewOutputBecomesTheFixFeedback(t *testing.T) {
	h := redLoop(t, true, false)
	h.checks.outputs = []CheckOutput{{Output: "broken\n"}, {Output: "broken\n"}, {Output: "broken\n"}, {Output: "broken\n"}, {Output: "other failure\n"}}
	e, err := New(context.Background(), h.deps, h.cfg)
	if err != nil {
		t.Fatal(err)
	}
	var fb *runrec.Feedback
	h.runner.script = func(req Request, n int) (Result, error) {
		if n == 2 {
			fb = e.Snapshot().Feedback
		}
		return Result{}, nil
	}
	if err := e.Run(context.Background()); err != nil {
		t.Fatal(err)
	}
	if fb == nil || fb.File != "checks-replay-2.log" {
		t.Errorf("feedback of implementer-3: %+v, want checks-replay-2.log", fb)
	}
	reqs := h.runner.requests()
	if len(reqs) < 3 || !strings.Contains(reqs[2].Brief, "other failure") {
		t.Fatalf("implementer-3's brief lacks the rerun's output: %d requests", len(reqs))
	}
	if strings.Contains(reqs[2].Brief, "Possible replay") {
		t.Error("a rerun with new output is not flagged as a replay")
	}
}

func TestRedLogThatDiffersFromThePreviousRoundIsNotRerun(t *testing.T) {
	h := redLoop(t, true, true)
	h.deps.MaxRounds = 2
	r := requireRoundsPause(t, h.start(), 2)
	if len(h.checks.calls) != 4 || len(r.Checks) != 2 {
		t.Errorf("project command %d times and %d check rows, want 4 and 2: %+v", len(h.checks.calls), len(r.Checks), r.Checks)
	}
}

func TestReplayRerunThatCannotRunPausesLikeTheFirstRun(t *testing.T) {
	// The default round limit leaves room for a third round, so a rerun that
	// failed to run but let the round go on would start implementer-3.
	h := redLoop(t, true, false)
	h.checks.errAt = map[int]error{4: errors.New("sh went away")}
	rec := requireState(t, h.start(), runrec.StatePaused)
	if rec.Pending == nil || rec.Pending.Kind != runrec.PendingError || rec.Pending.State != runrec.StateChecks || rec.Pending.Reason != "check command: sh went away" {
		t.Fatalf("pending: %+v", rec.Pending)
	}
	if got := h.runner.roles(); len(got) != 2 {
		t.Errorf("no third implementer starts: %v", got)
	}
}

func TestRepeatedReplayFlagsTheChecksFailedSection(t *testing.T) {
	h := redLoop(t, true, false)
	requireState(t, h.start(), runrec.StatePaused)
	reqs := h.runner.requests()
	if len(reqs) < 3 {
		t.Fatalf("roles %v: the fix round still starts", h.runner.roles())
	}
	for _, text := range []string{"## Checks failed\n\nPossible replay", "Run the failing test yourself", "what you saw"} {
		if !strings.Contains(reqs[2].Brief, text) {
			t.Errorf("implementer-3's brief lacks %q", text)
		}
	}
	// Round 2's own brief follows a first-time red round: no notice.
	if strings.Contains(reqs[1].Brief, "Possible replay") {
		t.Error("implementer-2's brief carries the replay notice")
	}
}

func TestCheckRecordOmitsAttemptsAndFlakyWhenAbsent(t *testing.T) {
	h := newHarness(t)
	rec := requireState(t, h.start(), runrec.StateAwaitingApproval)
	raw := h.readReport(rec, "run.json")
	for _, key := range []string{`"attempts"`, `"flaky"`} {
		if strings.Contains(raw, key) {
			t.Errorf("a first-time pass has no %s key:\n%s", key, raw)
		}
	}
	h = newHarness(t)
	h.checks.outputs = []CheckOutput{{Output: "red\n"}, {OK: true, Output: "ok\n"}}
	rec = requireState(t, h.start(), runrec.StateAwaitingApproval)
	raw = h.readReport(rec, "run.json")
	for _, want := range []string{`"attempts": 2`, `"flaky": true`} {
		if !strings.Contains(raw, want) {
			t.Errorf("a flaky pass records %s:\n%s", want, raw)
		}
	}
}

func TestCancelledRunDoesNotRunAFailedCheckAgain(t *testing.T) {
	h := newHarness(t)
	ctx, cancel := context.WithCancel(context.Background())
	calls := 0
	h.deps.Check = func(context.Context, string, string, time.Duration) (CheckOutput, error) {
		calls++
		cancel() // the owner stopped the run while the check ran
		return CheckOutput{Output: "killed\n"}, nil
	}
	e, err := New(ctx, h.deps, h.cfg)
	if err != nil {
		t.Fatal(err)
	}
	_ = e.Run(ctx)
	if calls != 1 {
		t.Errorf("the project command ran %d times after the run was cancelled, want 1", calls)
	}
}

// S295 (*proposed*): setup verifies the check command where the round check
// will run, before the implementer starts.

func missingFileCheck(p *registry.Project) { p.CheckCommand = "go build App.slnx" }

func relayBegins(h *harness) int { return len(h.calls("slicer", "relay-run", "begin")) }

func TestSetupPausesWhenTheCheckCannotRun(t *testing.T) {
	h := newHarness(t, func(o *harnessOpts) { o.project = missingFileCheck })
	e := h.start()
	rec := requireState(t, e, runrec.StatePaused)
	if rec.Pending == nil || rec.Pending.Kind != runrec.PendingError || rec.Pending.State != runrec.StateImplement {
		t.Fatalf("pending %+v, want an error pause that a retry takes back to implement", rec.Pending)
	}
	for _, part := range []string{
		"check command cannot run in " + h.W, "App.slnx", "(command: go build App.slnx)",
		"ork stop " + rec.ID, "ork projects set ork --check CMD", "ork retry " + rec.ID,
	} {
		if !strings.Contains(rec.Reason, part) {
			t.Errorf("reason %q lacks %q", rec.Reason, part)
		}
	}
	if strings.Contains(rec.Reason, "\n") {
		t.Errorf("reason %q is not one line", rec.Reason)
	}
	if n := strings.Count(rec.Reason, h.W); n != 1 {
		t.Errorf("reason %q names the directory %d times, want once", rec.Reason, n)
	}
	if got := h.runner.roles(); len(got) != 0 {
		t.Errorf("roles ran before round 1: %v", got)
	}
	if len(h.checks.calls) != 0 {
		t.Errorf("the check command ran: %q", h.checks.calls)
	}
	if n := relayBegins(h); n != 1 {
		t.Errorf("RelayBegin called %d times, want 1", n)
	}

	// A retry with the file still missing pauses again, with no new ledger run.
	if err := e.Retry(context.Background()); err != nil {
		t.Fatal(err)
	}
	again := requireState(t, e, runrec.StatePaused)
	if again.Pending == nil || again.Pending.State != runrec.StateImplement || !strings.Contains(again.Reason, "App.slnx") {
		t.Errorf("after a retry: pending %+v reason %q, want the same pause", again.Pending, again.Reason)
	}
	if got := h.runner.roles(); len(got) != 0 || relayBegins(h) != 1 {
		t.Errorf("after a retry: roles %v, RelayBegin %d times, want none and 1", got, relayBegins(h))
	}

	// With the file there, the retry runs round 1.
	h.mkWorktree()
	writeFile(t, filepath.Join(h.W, "App.slnx"), "<Solution/>\n")
	if err := e.Retry(context.Background()); err != nil {
		t.Fatal(err)
	}
	requireState(t, e, runrec.StateAwaitingApproval)
	if got := h.runner.roles(); len(got) == 0 || got[0] != "implementer-1" {
		t.Errorf("roles %v, want implementer round 1 first", got)
	}
	if n := relayBegins(h); n != 1 {
		t.Errorf("RelayBegin called %d times, want 1", n)
	}
}

func TestSetupPauseFixedByStopSetAndRetry(t *testing.T) {
	h := resumeHarness(t, func(o *harnessOpts) { o.project = missingFileCheck })
	h.mkWorktree()
	e := h.start()
	rec := requireState(t, e, runrec.StatePaused)
	if rec.Pending == nil || rec.Pending.State != runrec.StateImplement {
		t.Fatalf("pending %+v, want a pause at implement", rec.Pending)
	}
	if err := e.Stop(context.Background(), "fix the check"); err != nil {
		t.Fatal(err)
	}
	if got := requireState(t, e, runrec.StateStopped).StoppedFrom; got != runrec.StateImplement {
		t.Fatalf("stopped_from %q, want implement", got)
	}

	fixed := h.proj
	fixed.CheckCommand = "go test ./..."
	e3, err := h.resume(rec.ID, fixed, "")
	if err != nil {
		t.Fatalf("resume: %v", err)
	}
	requireState(t, e3, runrec.StateAwaitingApproval)
	if got := h.runner.roles(); len(got) == 0 || got[0] != "implementer-1" {
		t.Errorf("roles %v, want implementer round 1 first (not the checks)", got)
	}
	if len(h.checks.calls) == 0 || !strings.HasSuffix(h.checks.calls[0], "|go test ./...") {
		t.Errorf("check calls %v, want the fixed command", h.checks.calls)
	}
	if n := relayBegins(h); n != 2 {
		t.Errorf("RelayBegin called %d times, want 2 (the resume begins a new ledger run)", n)
	}
}

// A project whose check was stored with --no-verify (owner decision
// 2026-11-10, no_verify_check) is not verified: not at setup, and not in the
// implement step of a retry or a resume.
func TestNoVerifyCheckSkipsTheSetupVerification(t *testing.T) {
	h := newHarness(t, func(o *harnessOpts) {
		o.project = func(p *registry.Project) { missingFileCheck(p); p.NoVerifyCheck = true }
	})
	e := h.start()
	requireState(t, e, runrec.StateAwaitingApproval)
	if got := h.runner.roles(); len(got) == 0 || got[0] != "implementer-1" {
		t.Errorf("roles %v, want implementer round 1 first", got)
	}
}

func TestNoVerifyCheckSkipsTheVerificationOfAResume(t *testing.T) {
	h := resumeHarness(t, func(o *harnessOpts) { o.project = missingFileCheck })
	h.mkWorktree()
	e := h.start()
	rec := requireState(t, e, runrec.StatePaused)
	if err := e.Stop(context.Background(), "store the check with --no-verify"); err != nil {
		t.Fatal(err)
	}
	stored := h.proj
	stored.NoVerifyCheck = true
	e2, err := h.resume(rec.ID, stored, "")
	if err != nil {
		t.Fatalf("resume: %v", err)
	}
	requireState(t, e2, runrec.StateAwaitingApproval)
	if got := h.runner.roles(); len(got) == 0 || got[0] != "implementer-1" {
		t.Errorf("roles %v, want implementer round 1 first", got)
	}
}

// The resume verifies the command it was loaded with: a check that still
// cannot run pauses the resumed run again, before round 1.
func TestSetupPauseResumeWithABadCheckPausesAgain(t *testing.T) {
	h := resumeHarness(t, func(o *harnessOpts) { o.project = missingFileCheck })
	h.mkWorktree()
	e := h.start()
	rec := requireState(t, e, runrec.StatePaused)
	if err := e.Stop(context.Background(), "fix the check"); err != nil {
		t.Fatal(err)
	}
	still := h.proj
	still.CheckCommand = "go build Other.slnx"
	e2, err := h.resume(rec.ID, still, "")
	if err != nil {
		t.Fatalf("resume: %v", err)
	}
	again := requireState(t, e2, runrec.StatePaused)
	if again.Pending == nil || again.Pending.State != runrec.StateImplement || !strings.Contains(again.Reason, "Other.slnx") {
		t.Errorf("pending %+v reason %q, want a pause at implement that names Other.slnx", again.Pending, again.Reason)
	}
	if got := h.runner.roles(); len(got) != 0 {
		t.Errorf("roles ran: %v", got)
	}
}

const rerunHeading = "\n\n$ go test ./..." + rerunMarker + "\n"

func TestCheckLogWithTheRerunMarkerInOutputIsNotSplitThere(t *testing.T) {
	first := "--- FAIL: TestA (0.01s)\n    a_test.go:1: note: (run again once: the first run failed)\n    a_test.go:2: real assertion\na.go:2:3: real build error\nFAIL\n"
	second := "--- FAIL: TestB (0.01s)\n    b_test.go:2: boom\nFAIL\n"
	log := "$ go test ./...\n" + first + "\n" + rerunHeading[1:] + second + "\n\n$ slicer check --json\n{}\n"
	body := checkFailureBody(log, "go test ./...", 2)
	if !strings.Contains(body, "Failed on the first run only: `TestA`.") {
		t.Errorf("the first run is the text before the real heading:\n%s", body)
	}
	list, tailAt := strings.Index(body, "The failing tests and assertion lines"), strings.Index(body, "The end of the output:")
	if list < 0 || tailAt < list || !strings.Contains(body[list:tailAt], "b_test.go:2: boom") || strings.Contains(body[list:tailAt], "TestA") || strings.Contains(body[list:tailAt], "real build error") {
		t.Errorf("the excerpt is of the second run:\n%s", body)
	}
}

func TestCheckFailureBodyLeavesOutSlicerWarnings(t *testing.T) {
	var warnings []string
	for i := 0; i < 500; i++ {
		warnings = append(warnings, fmt.Sprintf("S%d: warning text number %d", 1000+i, i))
	}
	obj := map[string]any{"ok": false, "problems": []string{"S9: bad"}, "warnings": warnings}
	raw, err := json.MarshalIndent(obj, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	log := "$ go test ./...\nFAIL x\n\n$ slicer check --json\n" + string(raw) + "\n"
	body := checkFailureBody(log, "go test ./...", 1)
	if !strings.Contains(body, "S9: bad") {
		t.Errorf("the problems stay:\n%s", body)
	}
	if !strings.Contains(body, "(500 slicer check warnings left out; the check log has them)") {
		t.Errorf("the count of warnings left out is shown:\n%.2000s", body)
	}
	if strings.Contains(body, "warning text number") || strings.Contains(body, `"warnings"`) {
		t.Errorf("no warning is shown:\n%.2000s", body)
	}
	if !strings.Contains(body, "FAIL x") {
		t.Errorf("the failure stays:\n%s", body)
	}

	// Text after the JSON is kept as it was.
	after := checkFailureBody(log+"deferred to land (x)\n", "go test ./...", 1)
	if !strings.Contains(after, "deferred to land (x)") || !strings.Contains(after, "(500 slicer check warnings left out; the check log has them)\ndeferred to land (x)\n") || strings.Contains(after, "warning text number") {
		t.Errorf("the warnings go and the text after the JSON stays:\n%.2000s", after)
	}

	// No warnings key, an empty array, or JSON that does not parse: as before.
	for name, js := range map[string]string{
		"no key":    `{"ok": false, "problems": ["S9: bad"]}`,
		"empty":     `{"ok": false, "warnings": []}`,
		"cut":       `{"ok": false, "warnings": ["a", "b"`,
		"not json":  `warnings: lots`,
		"not array": `{"ok": false, "warnings": "none"}`,
	} {
		l := "$ go test ./...\nFAIL x\n\n$ slicer check --json\n" + js + "\n"
		if got := withoutSlicerWarnings(l); got != l {
			t.Errorf("%s: the log is unchanged, got:\n%s", name, got)
		}
		if strings.Contains(checkFailureBody(l, "go test ./...", 1), "left out") {
			t.Errorf("%s: nothing is left out", name)
		}
	}
}

func TestRedCheckWithLongSlicerCheckJSONLeavesWarningsOut(t *testing.T) {
	var warnings []string
	for i := 0; i < 1000; i++ {
		warnings = append(warnings, fmt.Sprintf("S9999: warning text number %d", i))
	}
	raw, err := json.Marshal(map[string]any{"ok": false, "stale_render": []string{}, "orphan_render": []string{}, "stale_sync": []string{}, "problems": []string{"S04: bad"}, "warnings": warnings})
	if err != nil {
		t.Fatal(err)
	}
	h := newHarness(t, func(o *harnessOpts) {
		o.routesFor = func(P, w string) []clitest.Route {
			return []clitest.Route{branchIs(w, false), redThenGreenSlicerCheck(w, string(raw))}
		}
	})
	e := h.start()
	rec := requireState(t, e, runrec.StateAwaitingApproval)
	brief := h.runner.requests()[1].Brief
	if brief == "" {
		t.Fatalf("no fix-round brief: %v", h.runner.roles())
	}
	if !strings.Contains(brief, "S04: bad") {
		t.Errorf("the brief holds the problem:\n%.2000s", brief)
	}
	if !strings.Contains(brief, "(1000 slicer check warnings left out; the check log has them)") {
		t.Errorf("the brief holds the warning count:\n%.2000s", brief)
	}
	if strings.Contains(brief, "warning text number") {
		t.Errorf("the brief holds no warning text:\n%.2000s", brief)
	}
	log := h.readReport(rec, "checks-1.log")
	if !strings.Contains(log, "warning text number 0") || !strings.Contains(log, "warning text number 999") {
		t.Errorf("the check log keeps the first and last warning")
	}
	if strings.Contains(log, "[...cut...]") {
		t.Errorf("the check log is not cut:\n%.2000s", log)
	}
}

// S1412: a gofmt line of a check log opens the check body, ahead of the log tail,
// and the advisory section of slicer_check_command after it does not hide the
// line. The warnings of the JSON before the line are still left out.
func TestCheckFailureBodyLeadsWithOrkCheckLines(t *testing.T) {
	js := `{"ok": false, "problems": [], "warnings": ["S1: warning text number 1"]}`
	for _, line := range []string{"gofmt -l lists x.go; run gofmt -w on it.", "Failing tests names TestX, which no _test.go file in the worktree declares."} {
		t.Run(line, func(t *testing.T) {
			log := "$ go test ./...\nFAIL x\n\n$ slicer check --json\n" + js + "\n\n" + line + "\n\n$ " + slicerCheckSetting + slicerCheckMarker + "\nworktree slicer noise line\n"
			body := checkFailureBody(log, "go test ./...", 1)
			if !strings.HasPrefix(body, "Failed checks:\n"+line+"\n") {
				t.Errorf("the line does not open the body:\n%.2000s", body)
			}
			if strings.Contains(body, "worktree slicer noise line") {
				t.Errorf("the advisory output is in the body:\n%.2000s", body)
			}
			if strings.Contains(body, "warning text number") || !strings.Contains(body, "(1 slicer check warnings left out") {
				t.Errorf("the warnings are not left out:\n%.2000s", body)
			}
		})
	}
}

func TestSingleRunRedLogWithTheFullHeadingInItsOutputDoesNotSayBothRuns(t *testing.T) {
	spoof := "--- FAIL: TestS (0.01s)\n    s_test.go:1: x\n" + rerunHeading + "--- FAIL: TestSpoof (0s)\n    spoof_test.go:2: y\n"
	// The engine, with a timeout so that there is no rerun.
	h := newHarness(t)
	h.checks.outputs = []CheckOutput{{TimedOut: true, Output: spoof}, {OK: true, Output: "ok\n"}}
	requireState(t, h.start(), runrec.StateAwaitingApproval)
	brief := h.runner.requests()[1].Brief
	if strings.Contains(brief, "failed in both runs") || strings.Contains(brief, "first run only") {
		t.Errorf("a single run is not described as two:\n%s", brief)
	}
	if !strings.Contains(brief, "TestSpoof") || !strings.Contains(brief, "TestS (0.01s)") {
		t.Errorf("both tests show in the excerpt of the one run:\n%s", brief)
	}
	// And the helper alone: one attempt means one run, whatever the text says.
	body := checkFailureBody("$ go test ./...\n"+spoof+"\n\n$ slicer check --json\n{}\n", "go test ./...", 0)
	if strings.Contains(body, "both runs") || strings.Contains(body, "first run only") {
		t.Errorf("attempts 0:\n%s", body)
	}
}

func TestFirstRunOnlyLineIsBoundedAndQuoted(t *testing.T) {
	var firstNames []string
	for i := 1; i <= 30; i++ {
		firstNames = append(firstNames, fmt.Sprintf("TestOld%02d", i))
	}
	// A backtick in a name and a name far longer than a line.
	firstNames = append([]string{"Test`evil`", "TestLong" + strings.Repeat("x", 900)}, firstNames...)
	h := newHarness(t)
	h.checks.outputs = []CheckOutput{{Output: goFailOutput(firstNames...)}, {Output: goFailOutput("TestNew")}, {OK: true, Output: "ok\n"}}
	requireState(t, h.start(), runrec.StateAwaitingApproval)
	brief := h.runner.requests()[1].Brief
	var line string
	for _, l := range strings.Split(brief, "\n") {
		if strings.HasPrefix(l, "Failed on the first run only: ") {
			line = l
		}
	}
	if line == "" {
		t.Fatalf("no first-run-only line:\n%.3000s", brief)
	}
	if !strings.Contains(line, "`Test'evil'`, `TestLong") || !strings.Contains(line, "`TestOld01`, `TestOld02`") || !strings.Contains(line, "`TestOld18`") || strings.Contains(line, "TestOld19") || strings.Contains(line, "`evil`") {
		t.Errorf("20 names are listed, in backticks: %.300s", line)
	}
	if !strings.HasSuffix(line, ", and 12 more.") {
		t.Errorf("the rest are counted: ...%s", line[max(0, len(line)-60):])
	}
	if !strings.Contains(line, strings.Repeat("x", 300)+"...`") || strings.Contains(line, strings.Repeat("x", 500)) {
		t.Errorf("a long name is cut like an excerpt line")
	}
	if strings.Count(line, "`")%2 != 0 || len(line) > 1000 {
		t.Errorf("the line is not bounded or its backticks are unbalanced (%d bytes)", len(line))
	}
}
