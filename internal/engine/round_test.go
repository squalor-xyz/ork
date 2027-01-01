// SPDX-License-Identifier: GPL-3.0-or-later

package engine

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/squalor-xyz/ork/internal/clitest"
	"github.com/squalor-xyz/ork/internal/runrec"
)

// The section that carries the owner's answer names the decision key and the
// adj record, so a role needs no adj check (S568, adj 592, adj 597).
func TestPendingSectionNamesTheKeyAndAdjID(t *testing.T) {
	pend := func(key string, adjID int) *runrec.Pending {
		return &runrec.Pending{Kind: runrec.PendingQuestion, Question: "Which library?", Answer: "use stdlib", Key: key, AdjID: adjID}
	}
	one := func(p *runrec.Pending) BriefSection {
		t.Helper()
		got := pendingSection(p, false, round{}, "claude")
		if len(got) != 1 {
			t.Fatalf("sections: %+v", got)
		}
		return got[0]
	}
	s := one(pend("storage.engine", 42))
	if !strings.Contains(s.Title, "(adj 42, storage.engine)") {
		t.Errorf("title %q lacks the key and the id", s.Title)
	}
	if !strings.Contains(s.Body, "Which library?") || !strings.Contains(s.Body, "use stdlib") {
		t.Errorf("body lost the question or the answer: %q", s.Body)
	}
	if s := one(pend("storage.engine", 0)); !strings.Contains(s.Title, "(storage.engine)") || strings.Contains(s.Title, "adj") {
		t.Errorf("key without an id: title %q", s.Title)
	}
	if s := one(pend("", 0)); s.Title != "Owner answer" {
		t.Errorf("no key: title %q, want Owner answer", s.Title)
	}
}

func TestRoleTMPDIRLeavesRoomForASocket(t *testing.T) {
	const root = "/home/jon/.local/state/ork"
	const run = "ork-20261118-130342-787e"
	for _, label := range []string{RoleImplementer, RoleReviewer, RoleGate, RoleArchitect, RoleUI, RoleSpecCheck, RolePart + "-backend"} {
		t.Run(label, func(t *testing.T) {
			dir := runrec.RoleTMPDir(root, run, label, 1)
			if !strings.HasPrefix(dir, filepath.Join(root, "t")+string(filepath.Separator)) {
				t.Errorf("TMPDIR %s is not under state-root/t", dir)
			}
			for _, other := range []string{
				runrec.RoleTMPDir(root, run+"-other", label, 1),
				runrec.RoleTMPDir(root, run, label+"-other", 1),
				runrec.RoleTMPDir(root, run, label, 2),
			} {
				if dir == other {
					t.Error("distinct role rounds share TMPDIR")
				}
			}
			path := filepath.Join(dir, "ork1234567890", "state", "ork", "ork.sock")
			if len(path) > 100 {
				t.Errorf("socket path has %d bytes, want <=100: %s", len(path), path)
			}
		})
	}
}

func TestRoleTMPDIRCreatedBeforeRunner(t *testing.T) {
	h := newHarness(t)
	var mu sync.Mutex
	h.runner.script = func(req Request, _ int) (Result, error) {
		mu.Lock()
		defer mu.Unlock()
		want := runrec.RoleTMPDir(filepath.Dir(h.store.Dir), req.RunID, req.Role, req.Round)
		if req.TMPDir != want {
			t.Errorf("process TMPDIR %q, want %q", req.TMPDir, want)
		}
		if info, err := os.Stat(want); err != nil {
			t.Errorf("process TMPDIR missing before runner: %v", err)
		} else if !info.IsDir() || info.Mode().Perm() != 0o700 {
			t.Errorf("process TMPDIR mode %v, want directory 0700", info.Mode())
		}
		if err := os.WriteFile(filepath.Join(want, "role-output"), []byte("ok"), 0o600); err != nil {
			t.Errorf("role cannot write process TMPDIR: %v", err)
		}
		if !strings.Contains(req.Brief, "ork sets TMPDIR to "+want+" for Claude and Codex roles") {
			t.Error("brief does not name process TMPDIR")
		}
		return Result{}, nil
	}
	requireState(t, h.start(), runrec.StateAwaitingApproval)
}

// A round gets the run's refs dir only when it holds a file, and only for a
// role whose brief names it; ork never creates the dir (S1223, adj 959). The
// implementer stages the dir after its own round, so the reviewer sees it.
func TestRoundPassesRefsDirOnlyWhenStaged(t *testing.T) {
	for _, tc := range []struct {
		name          string
		mkdir, staged bool
	}{
		{"missing", false, false},
		{"empty", true, false},
		{"staged", true, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := newHarness(t)
			var mu sync.Mutex
			var refs string
			roles := map[string]bool{}
			h.runner.script = func(req Request, _ int) (Result, error) {
				mu.Lock()
				defer mu.Unlock()
				roles[req.Role] = true
				refs = runrec.RunRefsDir(filepath.Dir(h.store.Dir), req.RunID)
				switch req.Role {
				case RoleImplementer:
					if req.RefsDir != "" || strings.Contains(req.Brief, "## Reference copies") {
						t.Errorf("implementer before staging: RefsDir %q", req.RefsDir)
					}
					if tc.mkdir {
						if err := os.MkdirAll(filepath.Join(refs, "python-ref", "src"), 0o700); err != nil {
							t.Error(err)
						}
					}
					if tc.staged {
						if err := os.WriteFile(filepath.Join(refs, "python-ref", "src", "ids.py"), []byte("x = 1\n"), 0o600); err != nil {
							t.Error(err)
						}
					}
				case RoleReviewer:
					want := ""
					if tc.staged {
						want = refs
					}
					if req.RefsDir != want {
						t.Errorf("reviewer RefsDir %q, want %q", req.RefsDir, want)
					}
					named := strings.Contains(req.Brief, "## Reference copies") && strings.Contains(req.Brief, "- "+filepath.Join(refs, "python-ref", "src", "ids.py")+"\n")
					if named != tc.staged {
						t.Errorf("reviewer brief names the staged file: %v, want %v", named, tc.staged)
					}
				default:
					if req.RefsDir != "" || strings.Contains(req.Brief, "## Reference copies") {
						t.Errorf("%s gets the refs dir %q", req.Role, req.RefsDir)
					}
				}
				return Result{}, nil
			}
			requireState(t, h.start(), runrec.StateAwaitingApproval)
			if !roles[RoleImplementer] || !roles[RoleReviewer] {
				t.Fatalf("roles run: %v", roles)
			}
			if _, err := os.Stat(refs); tc.mkdir == (err != nil) {
				t.Fatalf("refs dir exists = %v, want %v (ork never creates it)", err == nil, tc.mkdir)
			}
		})
	}
}

// S1420 (adj 1014, roles.reference-bundle): New copies the project's ref bundle
// into the run's refs dir, read-only and flat under the base names; the
// implementer and reviewer briefs name the files beside one staged by hand.
func TestLaunchCopiesTheRefBundle(t *testing.T) {
	h := newHarness(t)
	src := t.TempDir()
	a, b := filepath.Join(src, "cli_track.py"), filepath.Join(src, "errors.py")
	if err := os.WriteFile(a, []byte("x = 1\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(b, []byte("class StateError(Exception): pass\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	h.cfg.Project.RefBundle = []string{a, b}
	e, err := New(context.Background(), h.deps, h.cfg)
	if err != nil {
		t.Fatal(err)
	}
	id := e.Snapshot().ID
	refs := runrec.RunRefsDir(filepath.Dir(h.store.Dir), id)
	for path, want := range map[string]string{filepath.Join(refs, "cli_track.py"): "x = 1\n", filepath.Join(refs, "errors.py"): "class StateError(Exception): pass\n"} {
		got, err := os.ReadFile(path)
		if err != nil || string(got) != want {
			t.Fatalf("%s: %q, %v, want %q", path, got, err, want)
		}
		if info, _ := os.Stat(path); info.Mode().Perm() != 0o444 {
			t.Errorf("%s mode %v, want 0444", path, info.Mode().Perm())
		}
	}

	seen := map[string]bool{}
	h.runner.script = func(req Request, _ int) (Result, error) {
		if req.Role != RoleImplementer && req.Role != RoleReviewer {
			return Result{}, nil
		}
		seen[req.Role] = true
		if req.RefsDir != refs {
			t.Errorf("%s RefsDir %q, want %q", req.Role, req.RefsDir, refs)
		}
		names := []string{filepath.Join(refs, "cli_track.py"), filepath.Join(refs, "errors.py")}
		if req.Role == RoleImplementer {
			staged := filepath.Join(refs, "python-ref", "src")
			if err := os.MkdirAll(staged, 0o700); err != nil {
				t.Error(err)
			}
			if err := os.WriteFile(filepath.Join(staged, "ids.py"), []byte("y = 2\n"), 0o600); err != nil {
				t.Error(err)
			}
		} else {
			names = append(names, filepath.Join(refs, "python-ref", "src", "ids.py"))
		}
		if !strings.Contains(req.Brief, "## Reference copies") {
			t.Errorf("%s brief has no Reference copies section", req.Role)
		}
		for _, name := range names {
			if !strings.Contains(req.Brief, "- "+name+"\n") {
				t.Errorf("%s brief does not name %s", req.Role, name)
			}
		}
		return Result{}, nil
	}
	if err := e.Run(context.Background()); err != nil {
		t.Fatal(err)
	}
	requireState(t, e, runrec.StateAwaitingApproval)
	if !seen[RoleImplementer] || !seen[RoleReviewer] {
		t.Fatalf("roles run: %v", seen)
	}
}

func TestLaunchFailsWhenARefBundleFileIsMissing(t *testing.T) {
	h := newHarness(t)
	src := t.TempDir()
	ok, missing := filepath.Join(src, "errors.py"), filepath.Join(src, "gone.py")
	if err := os.WriteFile(ok, []byte("x\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	h.cfg.Project.RefBundle = []string{ok, missing}
	_, err := New(context.Background(), h.deps, h.cfg)
	if err == nil || !strings.Contains(err.Error(), missing) {
		t.Fatalf("New: %v, want an error naming %s", err, missing)
	}
	runs, lerr := h.store.List()
	if lerr != nil || len(runs) != 0 {
		t.Fatalf("store holds %d runs (%v), want none", len(runs), lerr)
	}
	if _, serr := os.Stat(runrec.RunRefsDir(filepath.Dir(h.store.Dir), "ork-20261019-161200-a1b2")); serr == nil {
		t.Error("a refs dir was created")
	}
}

// S1221 (adj 1310): a slice that cites a Python file outside the worktree gets a
// section naming the modules that file imports from its folder, which are neither
// cited nor staged. The implementer and reviewer briefs have it; the gate's does
// not. The refs dir is empty, and ork never creates it.
func TestRoundNamesUnstagedPortModules(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	h := newHarness(t, func(o *harnessOpts) {
		o.serial = true
		o.routesFor = func(P, W string) []clitest.Route {
			beside := filepath.Dir(P)
			portFile(t, filepath.Join(beside, "sib", "render.py"), "from . import model\n")
			portFile(t, filepath.Join(beside, "sib", "model.py"), "x = 1\n")
			raw := pathsSliceJSON(t, [2]string{"Why", spans("../sib/render.py")})
			return []clitest.Route{
				{Tool: "slicer", Args: []string{"show", item, "--json", "--lean", "--root", P}, Stdout: raw},
				{Tool: "slicer", Args: []string{"show", item, "--json", "--lean", "--root", W}, Stdout: raw},
			}
		}
	})
	requireState(t, h.start(), runrec.StateAwaitingApproval)
	const section = "## Port modules not staged"
	seen := map[string]bool{}
	for _, req := range h.runner.requests() {
		seen[req.Role] = true
		want := req.Role == RoleImplementer || req.Role == RoleReviewer
		if has := strings.Contains(req.Brief, section); has != want {
			t.Errorf("%s brief has the section: %v, want %v", req.Role, has, want)
		}
		if want && !strings.Contains(req.Brief, "- sib/model.py: imported by sib/render.py") {
			t.Errorf("%s brief does not name sib/model.py", req.Role)
		}
	}
	for _, role := range []string{RoleImplementer, RoleReviewer, RoleGate} {
		if !seen[role] {
			t.Errorf("%s did not run", role)
		}
	}
}

// S1221 (Implement step 9): a Python file that an owner answer grants is not a
// cited source, so its imports are not named. The granted file still reaches a
// later round, which proves the test ran over a granted round.
func TestRoundIgnoresOwnerGrantedPortFiles(t *testing.T) {
	sib := citedMkdir(t, filepath.Join(t.TempDir(), "sib"))
	file := portFile(t, filepath.Join(sib, "render.py"), "from . import model\n")
	portFile(t, filepath.Join(sib, "model.py"), "x = 1\n")
	dir := citedMkdir(t, filepath.Join(sib, "parity"))
	h, e := readGrantRun(t, "claude", dir, nil)
	if err := e.Answer(context.Background(), "use the render module", dir, file); err != nil {
		t.Fatal(err)
	}
	requireState(t, e, runrec.StateAwaitingApproval)
	granted := false
	for _, req := range h.runner.requests() {
		if strings.Contains(req.Brief, "## Port modules not staged") {
			t.Errorf("%s brief names unstaged modules of an owner grant", req.Role)
		}
		granted = granted || slices.Contains(req.CitedPaths, file)
	}
	if !granted {
		t.Fatal("no round had the owner grant")
	}
}

func TestApprovalDenialTimeoutFallback(t *testing.T) {
	for _, tc := range []struct {
		name                     string
		approval, restart, mixed bool
	}{
		{"approval", true, false, false},
		{"allowlist", false, false, false},
		{"approval-restart", true, true, false},
		{"mixed", true, false, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			clock := newVendorClock()
			h := newHarness(t, withChangedFirstStat, withDiff)
			h.deps.Now = clock.Now
			h.deps.HungAfter = 4 * time.Millisecond
			h.cfg.Lineup[RoleImplementer] = []runrec.LineupEntry{{Vendor: "claude-local", Model: "local"}, {Vendor: "claude", Model: "sonnet"}}
			session := 0
			h.deps.Runner = &hangRunner{silent: func(req Request) bool { return req.Vendor == "claude-local" }, script: func(ctx context.Context, req Request) (Result, error) {
				session++
				res := Result{}
				if session == 1 {
					res.Denials = []runrec.DeniedCommand{{Tool: "Read", Command: "long.go"}}
					if tc.approval {
						res.ApprovalDenials = 1
					}
					if tc.mixed {
						res.Denials = append(res.Denials, runrec.DeniedCommand{Tool: "Bash", Command: "unlisted"})
					}
				}
				if tc.restart && session == 1 {
					req.OnContext(firstTurnTokens)
					req.OnContext(70001)
				} else {
					clock.Advance(91 * time.Minute)
				}
				select {
				case <-ctx.Done():
					return res, ctx.Err()
				case <-time.After(time.Second):
					t.Error("local session was not canceled")
					return res, context.DeadlineExceeded
				}
			}}
			e := h.start()
			rec := e.Snapshot()
			if tc.approval && !tc.mixed {
				if rec.State != runrec.StateAwaitingApproval || len(rec.Roles) < 2 || h.readReport(rec, rec.Roles[1].Report) != implReport {
					t.Fatalf("approval denial blocked fallback report: state=%s reason=%s", rec.State, rec.Reason)
				}
			} else if rec.State != runrec.StateStopped || len(rec.Roles) != 1 || !strings.Contains(rec.Reason, "permission denied") {
				t.Fatalf("allowlist denial did not stop round: state=%s roles=%+v reason=%s", rec.State, rec.Roles, rec.Reason)
			}
		})
	}
}

// S1218: an implementer round that ends with an error keeps its runner's exit
// tail in an exit log named after its report, mode 0600, and the role record
// names it. An error round with no exit tail and an ok round write none.
func TestImplementerErrorExitWritesTheExitLog(t *testing.T) {
	h := newHarness(t)
	h.cfg.Lineup[RoleImplementer] = []runrec.LineupEntry{
		{Vendor: "claude", Model: "sonnet", Effort: "high"},
		{Vendor: "claude-local", Model: "local"},
		{Vendor: "claude", Model: "opus", Effort: "high"},
		{Vendor: "codex", Model: "sol", Effort: "high"},
	}
	h.runner.script = func(req Request, n int) (Result, error) {
		if req.Role != RoleImplementer {
			return Result{}, nil
		}
		switch n {
		case 0:
			return Result{ExitTail: "stderr:\nfirst boom\n"}, fmt.Errorf("exit status 1")
		case 1:
			return Result{ExitTail: "stderr:\nsecond boom\n"}, fmt.Errorf("exit status 1")
		case 2:
			return Result{}, fmt.Errorf("exit status 1")
		case 3:
			// An ok round writes no exit log, even with an exit tail.
			res := defaultResult(req)
			res.ExitTail = "stderr:\nnot an error\n"
			return res, nil
		}
		return Result{}, nil
	}
	rec := h.start().Snapshot()
	if len(rec.Roles) < 4 {
		t.Fatalf("roles = %+v, want three error rounds and an ok one", rec.Roles)
	}
	dir := h.store.RunDir(rec.ID)
	for i, want := range []struct{ log, text string }{
		{"implementer-1-exit.txt", "first boom"},
		{"implementer-1-attempt-2-exit.txt", "second boom"},
	} {
		if rec.Roles[i].Exit != string(ExitError) || rec.Roles[i].ExitLog != want.log {
			t.Fatalf("role %d = %+v, want an error exit with exit log %s", i, rec.Roles[i], want.log)
		}
		info, err := os.Stat(filepath.Join(dir, want.log))
		if err != nil {
			t.Fatal(err)
		}
		if info.Mode().Perm() != 0o600 {
			t.Errorf("%s mode %v, want 0600", want.log, info.Mode().Perm())
		}
		if b, _ := os.ReadFile(filepath.Join(dir, want.log)); !strings.Contains(string(b), want.text) {
			t.Errorf("%s = %q, want %q", want.log, b, want.text)
		}
	}
	for i := 2; i < 4; i++ {
		if rec.Roles[i].ExitLog != "" {
			t.Errorf("role %d exit log %q, want none", i, rec.Roles[i].ExitLog)
		}
	}
	if rec.Roles[2].Exit != string(ExitError) || rec.Roles[3].Exit != string(ExitOK) {
		t.Fatalf("roles 2 and 3 exit %q and %q, want error and ok", rec.Roles[2].Exit, rec.Roles[3].Exit)
	}
	for _, name := range []string{"implementer-1-attempt-3-exit.txt", "implementer-1-attempt-4-exit.txt"} {
		if _, err := os.Stat(filepath.Join(dir, name)); !os.IsNotExist(err) {
			t.Errorf("%s exists (%v), want no exit log", name, err)
		}
	}
}

// codexLocalStallHarness is a stallHarness whose only row is codex-local, and
// whose first implementer round returns res (S2137).
func codexLocalStallHarness(t *testing.T, res Result) *harness {
	t.Helper()
	h := stallHarness(t, nil, runrec.LineupEntry{Vendor: "codex-local", Model: "qwen", Effort: "low"})
	h.runner.script = func(req Request, n int) (Result, error) {
		if req.Role == RoleImplementer && n == 0 {
			return res, nil
		}
		return Result{}, nil
	}
	return h
}

// S2137: a codex-local implementer round flagged as a stall (S1797) keeps its
// raw event stream in its exit log, named on its role row.
func TestLocalStallExitLogHoldsTheEventStream(t *testing.T) {
	h := codexLocalStallHarness(t, Result{Exit: ExitOK, Session: "stall-codex-local", Events: "E"})
	rec := requireState(t, h.start(), runrec.StateStopped)
	role := rec.Roles[0]
	if role.Exit != string(ExitError) || !strings.Contains(role.Reason, LocalNoOutputReason) || role.ExitLog != "implementer-1-exit.txt" {
		t.Fatalf("role %+v, want a stall with the exit log implementer-1-exit.txt", role)
	}
	if b, _ := os.ReadFile(filepath.Join(h.store.RunDir(rec.ID), role.ExitLog)); !strings.Contains(string(b), "--- raw events (S2137) ---\nE") {
		t.Fatalf("exit log %q, want the raw events header followed by E", b)
	}
}

// ork:passes-on-base
// S2137: a stall with no events writes no exit log, as today, and a round that
// is not a stall writes none, whatever its events hold.
func TestLocalNoEventsOrNoStallWritesNoEventLog(t *testing.T) {
	check := func(t *testing.T, h *harness, rec runrec.Record) {
		t.Helper()
		if rec.Roles[0].ExitLog != "" {
			t.Fatalf("exit log %q, want none", rec.Roles[0].ExitLog)
		}
		if _, err := os.Stat(filepath.Join(h.store.RunDir(rec.ID), "implementer-1-exit.txt")); !os.IsNotExist(err) {
			t.Fatalf("exit log exists (%v), want none", err)
		}
	}
	t.Run("a stall with no events", func(t *testing.T) {
		h := codexLocalStallHarness(t, Result{Exit: ExitOK, Session: "stall-codex-local"})
		rec := requireState(t, h.start(), runrec.StateStopped)
		check(t, h, rec)
	})
	t.Run("a failed round that is not a stall keeps its exit tail alone", func(t *testing.T) {
		h := codexLocalStallHarness(t, Result{Exit: ExitError, Session: "fail-codex-local", ExitTail: "stderr:\nboom\n", Events: "E"})
		rec := requireState(t, h.start(), runrec.StateStopped)
		b, _ := os.ReadFile(filepath.Join(h.store.RunDir(rec.ID), "implementer-1-exit.txt"))
		if rec.Roles[0].ExitLog != "implementer-1-exit.txt" || string(b) != "stderr:\nboom\n" {
			t.Fatalf("exit log %q for %q, want the exit tail alone", rec.Roles[0].ExitLog, b)
		}
	})
	t.Run("a round that is not a stall", func(t *testing.T) {
		h := newHarness(t)
		h.cfg.Lineup[RoleImplementer] = []runrec.LineupEntry{{Vendor: "codex-local", Model: "qwen", Effort: "low"}}
		h.runner.script = func(req Request, n int) (Result, error) {
			res := defaultResult(req)
			res.Events = "E"
			return res, nil
		}
		check(t, h, h.start().Snapshot())
	})
}

// S1218 step 4: a part round keeps an exit log too, named after its own
// report; a reviewer round that ends with an error keeps none.
func TestExitLogIsKeptForAPartAndNotForAReviewer(t *testing.T) {
	t.Run("part", func(t *testing.T) {
		h, _ := splitHarness(t, "M", []string{partOne})
		lead := h.runner.script
		h.runner.script = func(req Request, n int) (Result, error) {
			if req.Role == RolePart {
				return Result{ExitTail: "stderr:\npart boom\n"}, fmt.Errorf("exit status 1")
			}
			return lead(req, n)
		}
		rec := h.start().Snapshot()
		i := slices.IndexFunc(rec.Roles, func(r runrec.RoleRecord) bool { return r.Role == RolePart })
		if i < 0 || rec.Roles[i].ExitLog != "part-P1-1-exit.txt" {
			t.Fatalf("roles = %+v, want the part's exit log part-P1-1-exit.txt", rec.Roles)
		}
		if b, err := os.ReadFile(filepath.Join(h.store.RunDir(rec.ID), "part-P1-1-exit.txt")); err != nil || !strings.Contains(string(b), "part boom") {
			t.Fatalf("part exit log %q, %v", b, err)
		}
	})
	t.Run("reviewer", func(t *testing.T) {
		h := newHarness(t, withDiff)
		h.runner.script = func(req Request, n int) (Result, error) {
			if req.Role == RoleReviewer {
				return Result{ExitTail: "stderr:\nreviewer boom\n"}, fmt.Errorf("exit status 1")
			}
			return Result{}, nil
		}
		rec := h.start().Snapshot()
		i := slices.IndexFunc(rec.Roles, func(r runrec.RoleRecord) bool { return r.Role == RoleReviewer })
		if i < 0 || rec.Roles[i].Exit != string(ExitError) || rec.Roles[i].ExitLog != "" {
			t.Fatalf("roles = %+v, want a reviewer error with no exit log", rec.Roles)
		}
		if _, err := os.Stat(filepath.Join(h.store.RunDir(rec.ID), "reviewer-1-exit.txt")); !os.IsNotExist(err) {
			t.Fatalf("reviewer exit log exists (%v), want none", err)
		}
	})
}

// S1218 step 4: an exit log that cannot be written is named in the role's
// cause after the exit cause, and the run goes on to the next row.
func TestExitLogWriteErrorGoesIntoTheCause(t *testing.T) {
	h := fallbackHarness(t, RoleImplementer)
	h.runner.script = func(req Request, n int) (Result, error) {
		if n != 0 {
			return Result{}, nil
		}
		// A directory in the exit log's place makes its write fail.
		if err := os.Mkdir(filepath.Join(filepath.Dir(req.ReportPath), "implementer-1-exit.txt"), 0o700); err != nil {
			t.Error(err)
		}
		return Result{ExitTail: "stderr:\nboom\n"}, fmt.Errorf("exit status 1")
	}
	rec := requireState(t, h.start(), runrec.StateAwaitingApproval)
	role := rec.Roles[0]
	if role.ExitLog != "" || !strings.HasPrefix(role.Reason, "error: exit status 1; exit log: ") {
		t.Fatalf("role = %+v, want no exit log and the write error after the cause", role)
	}
	if rec.Roles[1].Exit != string(ExitOK) {
		t.Fatalf("roles = %+v, want the next row to run", rec.Roles)
	}
}

// changedStat is the first answer of withChangedFirstStat (S841).
const changedStat = " internal/engine/round.go | 3 +++\n 1 file changed, 3 insertions(+)\n"

// withChangedFirstStat answers the first `git diff --stat HEAD` with changedStat
// and every later one with stat, so a claude-local implementer's start-of-session
// stat differs from the one read at its restart (S841). Pass it before withDiff.
func withChangedFirstStat(o *harnessOpts) {
	prev := o.routesFor
	o.routesFor = func(P, W string) []clitest.Route {
		var routes []clitest.Route
		if prev != nil {
			routes = prev(P, W)
		}
		return append(routes, clitest.Route{Tool: "git", Args: []string{"-C", W, "diff", "--stat", "HEAD"}, Seq: []clitest.Reply{{Stdout: changedStat}, {Stdout: stat}}})
	}
}

// crossesTheLimit is a session that passes the fresh-session limit on its
// second turn and then waits for its context to end, as a local role does when
// ork cancels it. Its first turn is under the limit: a first turn over it is a
// prompt too large to restart (S1240).
func crossesTheLimit(ctx context.Context, req Request) (Result, error) {
	req.OnContext(firstTurnTokens)
	req.OnContext(localFreshLimit() + 1)
	select {
	case <-ctx.Done():
		return Result{}, ctx.Err()
	case <-time.After(time.Second):
		return Result{Exit: ExitError, Reason: "threshold did not cancel"}, nil
	}
}

// S841: an implementer session that passes the limit with the stat it started
// with made no tracked edit, so it gets no fresh session. A restart that
// follows a changed stat is kept; the next session that passes the limit with
// the stat it started with ends the round.
func TestUnchangedDiffStatEndsTheImplementerRound(t *testing.T) {
	for _, tc := range []struct {
		name     string
		opts     []func(*harnessOpts)
		restarts int
	}{
		{"TestUnchangedDiffStatEndsTheImplementerRound", []func(*harnessOpts){withDiff}, 0},
		{"TestLaterUnchangedDiffStatEndsTheImplementerRound", []func(*harnessOpts){withChangedFirstStat, withDiff}, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := newHarness(t, tc.opts...)
			h.cfg.Lineup[RoleImplementer] = []runrec.LineupEntry{{Vendor: "claude-local", Model: "local"}}
			hr := &hangRunner{silent: onlyRole(RoleImplementer), script: crossesTheLimit}
			h.deps.Runner = hr
			rec := h.start().Snapshot()
			if rec.State != runrec.StateStopped || !strings.Contains(rec.Reason, "diff stat unchanged") {
				t.Fatalf("state %q reason %q, want stopped with diff stat unchanged", rec.State, rec.Reason)
			}
			if len(rec.Roles) != 1 || rec.Roles[0].Exit != "error" || len(rec.Roles[0].Restarts) != tc.restarts {
				t.Fatalf("roles = %+v, want one error role with %d restarts", rec.Roles, tc.restarts)
			}
			if n := len(hr.requests()); n != tc.restarts+1 {
				t.Fatalf("%d sessions started, want %d", n, tc.restarts+1)
			}
		})
	}
}

// S841: the unchanged-stat round ends on the error path, so a later row runs.
func TestUnchangedDiffStatFallsBackToTheNextRow(t *testing.T) {
	h := newHarness(t, withDiff)
	h.cfg.Lineup[RoleImplementer] = []runrec.LineupEntry{{Vendor: "claude-local", Model: "local"}, {Vendor: "claude", Model: "sonnet"}}
	hr := &hangRunner{silent: func(req Request) bool { return req.Vendor == "claude-local" }, script: crossesTheLimit}
	h.deps.Runner = hr
	rec := h.start().Snapshot()
	if rec.State == runrec.StateStopped {
		t.Fatalf("run stopped: %s", rec.Reason)
	}
	if len(rec.Roles) < 2 || rec.Roles[0].Exit != "error" || len(rec.Roles[0].Restarts) != 0 || rec.Roles[1].Vendor != "claude" {
		t.Fatalf("roles = %+v, want a restartless claude-local error then a claude row", rec.Roles)
	}
}

// S841 step 3: a failed start-of-session stat read ends the round before any
// session starts, with the restart git diff wrap.
func TestUnreadableStartStatDoesNotStartTheImplementer(t *testing.T) {
	h := newHarness(t, func(o *harnessOpts) {
		o.routesFor = func(P, W string) []clitest.Route {
			return []clitest.Route{{Tool: "git", Args: []string{"-C", W, "diff", "--stat", "HEAD"}, Exit: 1}}
		}
	})
	h.cfg.Lineup[RoleImplementer] = []runrec.LineupEntry{{Vendor: "claude-local", Model: "local"}}
	hr := &hangRunner{silent: onlyRole(RoleImplementer), script: crossesTheLimit}
	h.deps.Runner = hr
	rec := h.start().Snapshot()
	if rec.State != runrec.StateStopped || !strings.Contains(rec.Reason, "restart git diff") {
		t.Fatalf("state %q reason %q, want stopped with restart git diff", rec.State, rec.Reason)
	}
	if n := len(hr.requests()); n != 0 {
		t.Fatalf("%d sessions started, want 0", n)
	}
}

// S1634 step 2: a codex-local implementer has no stat baseline, so an unreadable
// start stat fails the round at the handoff, before any session starts, rather
// than handing it an empty stat.
func TestUnreadableStartStatDoesNotStartTheCodexLocalImplementer(t *testing.T) {
	h := newHarness(t, func(o *harnessOpts) {
		o.routesFor = func(P, W string) []clitest.Route {
			return []clitest.Route{{Tool: "git", Args: []string{"-C", W, "diff", "--stat", "HEAD"}, Exit: 1}}
		}
	})
	h.cfg.Lineup[RoleImplementer] = []runrec.LineupEntry{{Vendor: "codex-local", Model: "qwen"}}
	hr := localTurnsRunner()
	h.deps.Runner = hr
	rec := h.start().Snapshot()
	if !strings.Contains(rec.Reason, "handoff git diff") {
		t.Fatalf("state %q reason %q, want the handoff git diff failure", rec.State, rec.Reason)
	}
	if n := len(hr.requests()); n != 0 {
		t.Fatalf("%d sessions started, want 0", n)
	}
}

// S1275, adj 975: a failed git status at the handoff of a claude-local
// implementer or part round pauses before any session starts.
func TestUnreadableHandoffStatusPausesTheLocalRound(t *testing.T) {
	// The implementer's round is the first to read the worktree status, so a
	// plain failing route fails only the handoff read. In the part case the lead
	// is a cloud implementer: its round reads `git status --porcelain` only for
	// DirtyPaths (S1031), which leaves it nil on a failure and does not pause.
	// Every read fails, so the first read that matters is the part's handoff
	// read, the one that pauses. The second case is S1275's claude-local part
	// round.
	failingStatus := func(o *harnessOpts) {
		o.routesFor = func(P, W string) []clitest.Route {
			return []clitest.Route{
				{Tool: "git", Args: []string{"-C", W, "status", "--porcelain"}, Exit: 1},
				{Tool: "git", Args: []string{"-C", W, "diff", "--stat", "HEAD"}, Stdout: stat},
			}
		}
	}
	for _, tc := range []struct {
		name  string
		role  string
		setup func(t *testing.T) (*harness, func() int)
	}{
		{"TestUnreadableHandoffStatusPausesTheLocalRound", RoleImplementer, func(t *testing.T) (*harness, func() int) {
			h := newHarness(t, failingStatus)
			h.cfg.Lineup[RoleImplementer] = []runrec.LineupEntry{{Vendor: "claude-local", Model: "local"}}
			hr := &hangRunner{silent: onlyRole(RoleImplementer), script: crossesTheLimit}
			h.deps.Runner = hr
			return h, func() int { return len(hr.requests()) }
		}},
		{"TestUnreadableHandoffStatusPausesTheLocalPart", RolePart, func(t *testing.T) (*harness, func() int) {
			h, _ := splitHarness(t, "M", []string{partOne}, failingStatus)
			h.cfg.Lineup[RolePart] = []runrec.LineupEntry{{Vendor: "claude-local", Model: "local"}}
			return h, func() int { return len(requestsOf(h, RolePart)) }
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h, sessions := tc.setup(t)
			rec := h.start().Snapshot()
			if rec.State != runrec.StatePaused {
				t.Fatalf("state %q, want paused", rec.State)
			}
			if rec.Pending == nil || rec.Pending.Kind != runrec.PendingError {
				t.Fatalf("pending: %+v, want PendingError", rec.Pending)
			}
			if rec.Pending.Role != tc.role {
				t.Fatalf("pending.Role %q, want %q", rec.Pending.Role, tc.role)
			}
			if !strings.Contains(rec.Pending.Reason, "handoff: git status") {
				t.Fatalf("pending.Reason %q, want \"handoff: git status\"", rec.Pending.Reason)
			}
			if n := sessions(); n != 0 {
				t.Fatalf("%d sessions started, want 0", n)
			}
		})
	}
}

// S841: only the implementer ends on an unchanged stat; a reviewer still gets
// its fresh session and the restart is recorded.
func TestFreshLocalReviewerRestartsOnUnchangedDiffStat(t *testing.T) {
	h := newHarness(t, withDiff)
	h.cfg.Lineup[RoleReviewer] = []runrec.LineupEntry{{Vendor: "claude-local", Model: "local"}}
	n := 0
	hr := &hangRunner{silent: onlyRole(RoleReviewer)}
	hr.script = func(ctx context.Context, req Request) (Result, error) {
		n++
		if n == 1 {
			return crossesTheLimit(ctx, req)
		}
		return defaultResult(req), nil
	}
	h.deps.Runner = hr
	rec := h.start().Snapshot()
	var restarts, sessions int
	for _, role := range rec.Roles {
		if role.Role == RoleReviewer {
			restarts += len(role.Restarts)
		}
	}
	for _, req := range hr.requests() {
		if req.Role == RoleReviewer {
			sessions++
		}
	}
	if restarts != 1 || sessions != 2 {
		t.Fatalf("reviewer restarts=%d sessions=%d, want 1 and 2 (state %q reason %q)", restarts, sessions, rec.State, rec.Reason)
	}
}

// freshSessionRound uses the real round state machine and a cancelling runner.
// Its first request resumes an older session, so forgetting to clear Resume
// cannot accidentally pass the fresh-session assertion.
func freshSessionRound(t *testing.T, vendor string, tokens int, stale ...bool) (*Engine, *harness, []Request, outcome) {
	t.Helper()
	return freshSessionRoundWith(t, vendor, tokens, nil, stale...)
}

// freshSessionRoundWith runs onFirst in the first session, as the approval
// point does while a role works.
func freshSessionRoundWith(t *testing.T, vendor string, tokens int, onFirst func(Request), stale ...bool) (*Engine, *harness, []Request, outcome) {
	t.Helper()
	h := newHarness(t, withChangedFirstStat, withDiff)
	h.cfg.Lineup[RoleImplementer] = []runrec.LineupEntry{{Vendor: vendor, Model: "local", Effort: "medium"}}
	at := time.Date(2026, 11, 13, 0, 0, 0, 0, time.UTC)
	h.deps.Now = func() time.Time { return at }
	h.store.Now = h.deps.Now
	var requests []Request
	hr := &hangRunner{silent: onlyRole(RoleImplementer)}
	hr.script = func(ctx context.Context, req Request) (Result, error) {
		requests = append(requests, req)
		if len(requests) == 1 {
			if onFirst != nil {
				onFirst(req)
			}
			if len(stale) > 0 && stale[0] {
				if err := os.WriteFile(req.ReportPath, []byte("interrupted report"), 0600); err != nil {
					t.Fatal(err)
				}
			}
			if req.ProgressFile != "" && !(len(stale) > 1 && stale[1]) {
				note := "Done: edits saved. Next: run narrow checks."
				if len(stale) > 2 && stale[2] {
					note = " \n"
				}
				if err := os.WriteFile(req.ProgressFile, []byte(note), 0600); err != nil {
					t.Fatal(err)
				}
			}
			if req.OnContext != nil {
				req.OnContext(firstTurnTokens)
				req.OnContext(tokens)
			}
			if vendor == "claude" || tokens <= localFreshLimit() {
				if ctx.Err() != nil {
					return Result{}, ctx.Err()
				}
				return defaultResult(req), nil
			}
			select {
			case <-ctx.Done():
				return Result{Tokens: 123, CostUSD: 0.1}, ctx.Err()
			case <-time.After(100 * time.Millisecond):
				return Result{Exit: ExitError, Reason: "threshold did not cancel"}, nil
			}
		}
		return defaultResult(req), nil
	}
	h.deps.Runner = hr
	e, err := New(context.Background(), h.deps, h.cfg)
	if err != nil {
		t.Fatal(err)
	}
	if err = e.run.Update(func(r *runrec.Record) {
		r.State = runrec.StateImplement
		r.Roles = append(r.Roles, runrec.RoleRecord{Role: RoleImplementer, Vendor: vendor, Model: "local", Effort: "medium", Session: "older", StartedAt: at, EndedAt: at, Exit: "ok"})
	}); err != nil {
		t.Fatal(err)
	}
	out, err := e.runRound(context.Background(), round{role: RoleImplementer, n: 1, state: runrec.StateImplement, resumeFrom: []string{RoleImplementer}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	return e, h, requests, out
}

func appendReadLog(t *testing.T, req Request, entries ...string) {
	t.Helper()
	for _, entry := range entries {
		if err := AppendReadLog(req.ReadLog, entry); err != nil {
			t.Fatal(err)
		}
	}
}

// S371, *proposed*: ork keeps the log of what a local role read; the model's
// own note does not have to.
func TestRestartBriefCarriesTheReadLog(t *testing.T) {
	_, _, requests, _ := freshSessionRoundWith(t, "claude-local", 70001, func(req Request) {
		appendReadLog(t, req, "internal/daemon/runs.go:1-500", "runs_test.go:1-40", "internal/daemon/runs.go:1-500", "func Start in internal")
	})
	_, fresh, _ := strings.Cut(requests[1].Brief, "## Fresh local session")
	note := strings.Index(fresh, "Done: edits saved. Next: run narrow checks.")
	read := strings.Index(fresh, "## Already read")
	stat := strings.Index(fresh, "Git diff --stat:")
	if note < 0 || read < note || stat < read {
		t.Fatalf("want the progress note, then ## Already read, then the diff stat; got note=%d read=%d stat=%d in %q", note, read, stat, fresh)
	}
	section := fresh[read:stat]
	want := "## Already read\n\nYou already read these; do not read them again unless you are about to edit that range.\n\nruns_test.go:1-40\ninternal/daemon/runs.go:1-500\nfunc Start in internal\n"
	if strings.TrimSpace(section) != strings.TrimSpace(want) {
		t.Fatalf("read log section:\n%q\nwant:\n%q", section, want)
	}
}

// A new attempt of the round starts a new log: its fresh session has not read
// what the earlier attempt read.
func TestNewAttemptStartsANewReadLog(t *testing.T) {
	e, h, requests, _ := freshSessionRoundWith(t, "claude-local", 70001, func(req Request) { appendReadLog(t, req, "a.go:1-500") })
	var secondPath string
	h.deps.Runner.(*hangRunner).script = func(ctx context.Context, req Request) (Result, error) {
		secondPath = req.ReadLog
		appendReadLog(t, req, "b.go:1-20")
		return defaultResult(req), nil
	}
	if got, _ := ReadReadLog(requests[0].ReadLog); len(got) != 1 {
		t.Fatalf("first attempt log = %q", got)
	}
	if _, err := e.runRound(context.Background(), round{role: RoleImplementer, n: 1, state: runrec.StateImplement, resumeFrom: []string{RoleImplementer}}, nil); err != nil {
		t.Fatal(err)
	}
	firstPath := requests[0].ReadLog
	if secondPath == firstPath || filepath.Base(secondPath) != "readlog-implementer-1-attempt-2.txt" {
		t.Errorf("second path = %q, first = %q", secondPath, firstPath)
	}
	if filepath.Base(firstPath) != "readlog-implementer-1.txt" {
		t.Errorf("first log = %q", firstPath)
	}
	if got, err := ReadReadLog(firstPath); err != nil || !reflect.DeepEqual(got, []string{"a.go:1-500"}) {
		t.Errorf("preserved first log = %q, %v", got, err)
	}
	if got, err := ReadReadLog(secondPath); err != nil || !reflect.DeepEqual(got, []string{"b.go:1-20"}) {
		t.Errorf("second log = %q, %v", got, err)
	}
}

func TestReadLogMergesRepeatedRanges(t *testing.T) {
	path := filepath.Join(t.TempDir(), "readlog.txt")
	for _, entry := range []string{"a.go:1-500", "b.go:1-20", "a.go:1-500", "a.go:501-600"} {
		if err := AppendReadLog(path, entry); err != nil {
			t.Fatal(err)
		}
	}
	got, err := ReadReadLog(path)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"b.go:1-20", "a.go:1-500", "a.go:501-600"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("merged log = %q, want %q", got, want)
	}
}

func TestReadLogKeepsTheNewest80(t *testing.T) {
	path := filepath.Join(t.TempDir(), "readlog.txt")
	for i := 1; i <= 100; i++ {
		if err := AppendReadLog(path, fmt.Sprintf("f%d.go:1-10", i)); err != nil {
			t.Fatal(err)
		}
	}
	got, err := ReadReadLog(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 80 || got[0] != "f21.go:1-10" || got[79] != "f100.go:1-10" {
		t.Fatalf("log has %d entries: %q", len(got), got)
	}
}

func TestMissingReadLogIsEmpty(t *testing.T) {
	got, err := ReadReadLog(filepath.Join(t.TempDir(), "none.txt"))
	if err != nil || len(got) != 0 {
		t.Fatalf("missing log = %q, %v", got, err)
	}
}

func TestCloudRoleHasNoReadLog(t *testing.T) {
	var logPath string
	e, _, requests, out := freshSessionRoundWith(t, "claude", 70001, func(req Request) { logPath = req.ReadLog })
	if !out.ok || len(requests) != 1 {
		t.Fatalf("cloud round: requests=%d outcome=%+v", len(requests), out)
	}
	if logPath != "" || requests[0].ReadLog != "" {
		t.Fatalf("cloud request names a read log: %q", requests[0].ReadLog)
	}
	if strings.Contains(requests[0].Brief, "Already read") {
		t.Fatal("cloud brief mentions a read log")
	}
	found, err := filepath.Glob(filepath.Join(e.run.Dir(), "tmp", "*readlog*"))
	if err != nil || len(found) != 0 {
		t.Fatalf("cloud run dir holds read logs: %q, %v", found, err)
	}
	_, _, local, _ := freshSessionRound(t, "claude-local", 70001)
	if local[0].ReadLog == "" {
		t.Fatal("local request names no read log")
	}
}

func TestFreshLocalImplementerWithoutSavedProgress(t *testing.T) {
	for _, missing := range []bool{true, false} {
		for _, part := range []string{"start", "no-continue"} {
			t.Run(fmt.Sprintf("missing=%t/%s", missing, part), func(t *testing.T) {
				_, _, requests, _ := freshSessionRound(t, "claude-local", 70001, false, missing, !missing)
				_, fresh, _ := strings.Cut(requests[1].Brief, "## Fresh local session")
				if part == "start" {
					if !strings.Contains(fresh, "No progress was saved; start at step 1 and write the note first") {
						t.Fatal("restart without a note does not start at step 1")
					}
				} else if strings.Contains(fresh, "Continue its saved work") {
					t.Fatal("restart without a note claims saved work")
				}
			})
		}
	}
}

func TestFreshSessionRestoresTheBrief(t *testing.T) {
	// The last two parts are the old TestFreshLocalImplementerReadsNoteInsteadOfAnchors
	// and TestRestartBriefOmitsAnEmptyReadLog, which ran this scenario too.
	for _, part := range []string{"original", "progress", "stat", "resume", "instructions", "no-project-scratch", "no-scratch-permission", "accounting", "TestFreshLocalImplementerReadsNoteInsteadOfAnchors", "TestRestartBriefOmitsAnEmptyReadLog"} {
		t.Run(part, func(t *testing.T) {
			e, h, requests, out := freshSessionRound(t, "claude-local", 70001)
			if !out.ok || len(requests) != 2 {
				t.Fatalf("local stream did not restart with a valid report: requests=%d outcome=%+v reason=%s", len(requests), out, e.Snapshot().Reason)
			}
			switch part {
			case "original":
				if !strings.HasPrefix(requests[1].Brief, requests[0].Brief) {
					t.Fatal("restart lost original brief")
				}
			case "progress":
				if !strings.Contains(requests[1].Brief, "Done: edits saved. Next: run narrow checks.") {
					t.Fatal("restart lost progress note")
				}
			case "stat":
				if !strings.Contains(requests[1].Brief, stat) {
					t.Fatal("restart lost git diff --stat")
				}
			case "resume":
				if requests[1].Resume != "" {
					t.Fatalf("fresh request resumed %q", requests[1].Resume)
				}
			case "instructions":
				want := filepath.Join(e.run.Dir(), "tmp", "progress-implementer.md")
				if requests[0].ProgressFile != want || !strings.Contains(requests[0].Brief, "After each step") || !strings.Contains(requests[0].Brief, want) {
					t.Fatal("missing progress-file instructions or exact path")
				}
			case "no-project-scratch":
				if _, err := os.Stat(filepath.Join(h.P, ".scratch")); !os.IsNotExist(err) {
					t.Fatalf("project .scratch exists or stat failed: %v", err)
				}
			case "no-scratch-permission":
				if requests[0].ProjectRoot != "" {
					t.Fatalf("slice round grants project scratch: ProjectRoot=%q", requests[0].ProjectRoot)
				}
			case "accounting":
				role := e.Snapshot().Roles[1]
				if role.Tokens != 1123 || role.CostUSD != 0.6 {
					t.Fatalf("session usage was lost: %+v", role)
				}
			case "TestFreshLocalImplementerReadsNoteInsteadOfAnchors":
				_, fresh, _ := strings.Cut(requests[1].Brief, "## Fresh local session")
				if !strings.Contains(fresh, "Read the progress note first; do not reread the files listed in its anchor log") {
					t.Fatal("restart does not use the note instead of rereading anchors")
				}
			case "TestRestartBriefOmitsAnEmptyReadLog":
				if strings.Contains(requests[1].Brief, "## Already read") {
					t.Fatal("restart brief holds a read log section for a role that read nothing")
				}
			}
		})
	}
}

func TestFreshSessionRestartIsPersistedOnOneRole(t *testing.T) {
	e, h, _, out := freshSessionRound(t, "claude-local", 70001)
	if !out.ok {
		t.Fatal("local restart did not finish")
	}
	r, err := h.store.Open(e.Snapshot().ID)
	if err != nil {
		t.Fatal(err)
	}
	b, err := json.Marshal(r.Snapshot().Roles)
	if err != nil {
		t.Fatal(err)
	}
	var got []struct {
		Restarts []struct {
			At     time.Time
			Tokens int
		}
	}
	if err = json.Unmarshal(b, &got); err != nil {
		t.Fatal(err)
	}
	want := []struct {
		Restarts []struct {
			At     time.Time
			Tokens int
		}
	}{
		{}, {Restarts: []struct {
			At     time.Time
			Tokens int
		}{{At: time.Date(2026, 11, 13, 0, 0, 0, 0, time.UTC), Tokens: 70001}}},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("persisted role restarts = %s", b)
	}
}

func TestCloudContextDoesNotRestart(t *testing.T) {
	_, _, local, localOut := freshSessionRound(t, "claude-local", 70001)
	_, _, cloud, cloudOut := freshSessionRound(t, "claude", 70001)
	if !localOut.ok || len(local) != 2 || !cloudOut.ok || len(cloud) != 1 || cloudOut.text != localOut.text {
		t.Fatalf("local/cloud differential: requests=%d/%d reports=%+v/%+v", len(local), len(cloud), localOut, cloudOut)
	}
}

func TestFreshSessionThresholdIsStrict(t *testing.T) {
	_, _, over, overOut := freshSessionRound(t, "claude-local", 70001)
	_, _, at, atOut := freshSessionRound(t, "claude-local", 70000)
	if !overOut.ok || len(over) != 2 || !atOut.ok || len(at) != 1 || atOut.text != overOut.text {
		t.Fatalf("threshold differential: requests=%d/%d reports=%+v/%+v", len(over), len(at), overOut, atOut)
	}
}

// ORK_LOCAL_FRESH_TOKENS moves the threshold for a measurement only (S364,
// *proposed*); an unset or unusable value leaves 70,000 (adj 335). The value
// stays under the 90,000-token ceiling, which it does not move (adj 961).
func TestFreshSessionThresholdEnvOverride(t *testing.T) {
	serial(t)
	t.Setenv("ORK_LOCAL_FRESH_TOKENS", "80000")
	_, _, below, belowOut := freshSessionRound(t, "claude-local", 80000)
	_, _, over, overOut := freshSessionRound(t, "claude-local", 80001)
	if !belowOut.ok || len(below) != 1 || !overOut.ok || len(over) != 2 || belowOut.text != overOut.text {
		t.Fatalf("override differential: requests=%d/%d reports=%+v/%+v", len(below), len(over), belowOut, overOut)
	}
	for _, bad := range []string{"", "abc", "0", "-5"} {
		t.Setenv("ORK_LOCAL_FRESH_TOKENS", bad)
		if got := localFreshLimit(); got != 70000 {
			t.Errorf("ORK_LOCAL_FRESH_TOKENS=%q gives %d, want 70000", bad, got)
		}
	}
}

func TestFreshSessionDiscardsInterruptedReport(t *testing.T) {
	_, _, _, out := freshSessionRound(t, "claude-local", 70001, true)
	if !out.ok || out.text != implReport {
		t.Fatalf("fresh session used the interrupted report: %+v", out)
	}
}

// firstTurnTokens is a first turn under every local threshold (S1240).
const firstTurnTokens = 20000

// localTurnsRunner is a claude-local implementer whose session i reports the
// turn contexts sessions[i] in order and then finishes with the default
// report. A session that ork ends returns its session id and the cancel error,
// as the adapter does.
func localTurnsRunner(sessions ...[]int) *hangRunner {
	hr := &hangRunner{silent: onlyRole(RoleImplementer)}
	n := 0
	hr.script = func(ctx context.Context, req Request) (Result, error) {
		n++
		if n <= len(sessions) {
			for _, tokens := range sessions[n-1] {
				req.OnContext(tokens)
				if ctx.Err() != nil {
					return Result{Session: "local-session"}, ctx.Err()
				}
			}
		}
		return defaultResult(req), nil
	}
	return hr
}

// harnessOpt is one newHarness option.
type harnessOpt = func(*harnessOpts)

// localTurnsHarness runs a whole slice with a claude-local implementer whose
// sessions report the given turns.
func localTurnsHarness(t *testing.T, opts []harnessOpt, sessions ...[]int) (runrec.Record, int) {
	t.Helper()
	h := newHarness(t, opts...)
	h.cfg.Lineup[RoleImplementer] = []runrec.LineupEntry{{Vendor: "claude-local", Model: "local"}}
	hr := localTurnsRunner(sessions...)
	h.deps.Runner = hr
	rec := h.start().Snapshot()
	n := 0
	for _, req := range hr.requests() {
		if req.Role == RoleImplementer {
			n++
		}
	}
	return rec, n
}

// S1240, adj 961: a claude-local turn at or over 90,000 context tokens ends
// the round on the error path, with no restart, no fresh session and no
// session kept to resume. A turn just under it restarts fresh as before.
func TestLocalHardCeilingEndsTheRound(t *testing.T) {
	for _, tc := range []struct {
		name, shown string
		turn        int
	}{
		{"jump", "95,000", 95000},
		{"at", "90,000", 90000},
		{"under", "", 89999},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rec, sessions := localTurnsHarness(t, []harnessOpt{withChangedFirstStat, withDiff}, []int{40000, tc.turn})
			role := rec.Roles[0]
			if tc.shown == "" {
				if len(role.Restarts) != 1 || sessions != 2 {
					t.Fatalf("restarts %+v, sessions %d; want one fresh restart under the ceiling", role.Restarts, sessions)
				}
				return
			}
			want := "local turn reached " + tc.shown + " tokens, at or over the 90,000-token ceiling"
			if rec.State != runrec.StateStopped || !strings.Contains(rec.Reason, want) {
				t.Fatalf("state %q reason %q, want stopped with %q", rec.State, rec.Reason, want)
			}
			if role.Exit != string(ExitError) || !strings.Contains(role.Reason, want) {
				t.Fatalf("role = %+v, want an error exit with %q", role, want)
			}
			if len(role.Restarts) != 0 || sessions != 1 {
				t.Fatalf("restarts %+v, sessions %d; want no restart and one session", role.Restarts, sessions)
			}
			if role.Session != "" {
				t.Fatalf("role keeps session %q to resume, want none", role.Session)
			}
		})
	}
}

// S1240, adj 335: the fresh threshold stays at 70,000 under the ceiling: a
// later turn of 70,001 restarts fresh and 70,000 does not.
//
// ork:passes-on-base
func TestLocalFreshThresholdStaysAt70000(t *testing.T) {
	over, overSessions := localTurnsHarness(t, []harnessOpt{withChangedFirstStat, withDiff}, []int{firstTurnTokens, 70001})
	if r := over.Roles[0].Restarts; len(r) != 1 || r[0].Tokens != 70001 || overSessions != 2 {
		t.Fatalf("70,001: restarts %+v, sessions %d; want one restart at 70001", r, overSessions)
	}
	at, atSessions := localTurnsHarness(t, []harnessOpt{withChangedFirstStat, withDiff}, []int{firstTurnTokens, 70000})
	if r := at.Roles[0].Restarts; len(r) != 0 || atSessions != 1 || at.Roles[0].Exit != string(ExitOK) {
		t.Fatalf("70,000: restarts %+v, sessions %d, exit %q; want no restart", r, atSessions, at.Roles[0].Exit)
	}
}

// S1240: a session whose first turn is already over the fresh threshold has a
// prompt too large to restart; the round ends with its size, not with the
// unchanged diff stat a restart would read. A first turn at the threshold runs.
func TestLocalPromptOverTheThresholdEndsTheRoundWithItsSize(t *testing.T) {
	rec, sessions := localTurnsHarness(t, []harnessOpt{withDiff}, []int{75000})
	want := "local prompt is 75,000 tokens, over the 70,000-token threshold"
	if rec.State != runrec.StateStopped || !strings.Contains(rec.Reason, want) || strings.Contains(rec.Reason, "diff stat unchanged") {
		t.Fatalf("state %q reason %q, want stopped with %q", rec.State, rec.Reason, want)
	}
	role := rec.Roles[0]
	if role.Exit != string(ExitError) || len(role.Restarts) != 0 || sessions != 1 {
		t.Fatalf("role = %+v, sessions %d; want one error session with no restart", role, sessions)
	}
	at, atSessions := localTurnsHarness(t, []harnessOpt{withDiff}, []int{70000})
	if at.Roles[0].Exit != string(ExitOK) || atSessions != 1 {
		t.Fatalf("first turn at the threshold: role = %+v, sessions %d; want ok", at.Roles[0], atSessions)
	}
}

// S1240: the first context of the round's first session is its prompt size,
// kept as roles[].prompt_tokens; a restart does not change it, and a cloud
// round records none.
func TestLocalRoundRecordsItsPromptTokens(t *testing.T) {
	rec, sessions := localTurnsHarness(t, []harnessOpt{withChangedFirstStat, withDiff}, []int{30000, 70001}, []int{25000})
	role := rec.Roles[0]
	if sessions != 2 || len(role.Restarts) != 1 || role.PromptTokens != 30000 {
		t.Fatalf("role = %+v, sessions %d; want prompt tokens 30000 after one restart", role, sessions)
	}
	b, err := json.Marshal(role)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(b), `"prompt_tokens":30000`) {
		t.Fatalf("role JSON %s, want prompt_tokens 30000", b)
	}
	e, _, _, out := freshSessionRound(t, "claude", 70001)
	cloud := e.Snapshot().Roles[1]
	if b, _ := json.Marshal(cloud); !out.ok || cloud.PromptTokens != 0 || strings.Contains(string(b), "prompt_tokens") {
		t.Fatalf("cloud role %s, want no prompt_tokens", b)
	}
}

// S1240, S1244: the fresh session after the 70K restart starts from the
// handoff, with the progress note and the read log after it.
//
// ork:passes-on-base
func TestLocalRestartBriefUsesTheHandoff(t *testing.T) {
	_, _, requests, _ := freshSessionRoundWith(t, "claude-local", 70001, func(req Request) { appendReadLog(t, req, "a.go:1-50") })
	if len(requests) != 2 {
		t.Fatalf("%d sessions, want a restart", len(requests))
	}
	brief := requests[1].Brief
	handoff := strings.Index(brief, "## Handoff\n")
	fresh := strings.Index(brief, "## Fresh local session")
	if handoff < 0 || fresh < handoff {
		t.Fatalf("handoff at %d, fresh session at %d; want the handoff before the restart section", handoff, fresh)
	}
	rest := brief[fresh:]
	if !strings.Contains(rest, "Done: edits saved. Next: run narrow checks.") || !strings.Contains(rest, "## Already read") || !strings.Contains(rest, "a.go:1-50") {
		t.Fatalf("restart section %q lacks the progress note or the read log", rest)
	}
}

// S1240, adj 962: the daemon's stream cap result is an error exit, so the next
// row runs (S1238 fallback).
//
// ork:passes-on-base
func TestLocalStreamCapIsAnErrorExit(t *testing.T) {
	h := newHarness(t, withDiff)
	h.cfg.Lineup[RoleImplementer] = []runrec.LineupEntry{{Vendor: "claude-local", Model: "local"}, {Vendor: "claude", Model: "sonnet"}}
	h.deps.Runner = &hangRunner{silent: func(req Request) bool { return req.Vendor == "claude-local" }, script: func(ctx context.Context, req Request) (Result, error) {
		return Result{Exit: ExitError, Reason: "local message streamed over 64 KB"}, nil
	}}
	rec := h.start().Snapshot()
	if rec.State == runrec.StateStopped {
		t.Fatalf("run stopped: %s", rec.Reason)
	}
	if len(rec.Roles) < 2 || rec.Roles[0].Exit != string(ExitError) || !strings.Contains(rec.Roles[0].Reason, "local message streamed over 64 KB") || rec.Roles[1].Vendor != "claude" {
		t.Fatalf("roles = %+v, want a claude-local error exit with the stream cap reason, then the claude row", rec.Roles)
	}
}

func requireDirectoryMode0700(t *testing.T, path string) {
	t.Helper()
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if !info.IsDir() || info.Mode().Perm() != 0o700 {
		t.Errorf("%s mode %s, want directory 0700", path, info.Mode())
	}
}

func TestRunDirectoriesAre0700(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("requires Unix modes")
	}
	h := newHarness(t)
	e := h.start()
	rec := requireState(t, e, runrec.StateAwaitingApproval)
	requireDirectoryMode0700(t, h.store.Dir)
	requireDirectoryMode0700(t, h.store.RunDir(rec.ID))
	reqs := h.runner.requests()
	if len(reqs) == 0 {
		t.Fatal("no role requests")
	}
	for _, req := range reqs {
		requireDirectoryMode0700(t, filepath.Dir(req.TempDir))
		requireDirectoryMode0700(t, req.TempDir)
	}
}

func TestPermissionCancelledGrokReviewerFallsBackToTheNextRow(t *testing.T) {
	h := newHarness(t)
	h.deps.Vendors = NewVendors(nil).WithClock(h.deps.Now)
	h.cfg.Lineup[RoleReviewer] = append([]runrec.LineupEntry{{Vendor: "grok", Model: "grok-4.7", Effort: "medium"}}, h.cfg.Lineup[RoleReviewer]...)
	h.runner.script = func(req Request, n int) (Result, error) {
		if req.Vendor == "grok" {
			return Result{Exit: ExitError, Reason: "grok: cancelled on a permission prompt: refused command"}, nil
		}
		return defaultResult(req), nil
	}
	rec := requireState(t, h.start(), runrec.StateAwaitingApproval)
	reqs := shapeRequests(h, RoleReviewer)
	if len(reqs) != 2 {
		t.Fatalf("reviewer requests = %d, want 2", len(reqs))
	}
	if reqs[0].Vendor != "grok" || reqs[1].Vendor != "claude" || reqs[0].Round != reqs[1].Round {
		t.Errorf("fallback requests = %+v", reqs)
	}
	if h.deps.Vendors.IsOut("grok") {
		t.Error("permission cancellation marked Grok out")
	}
	foundReport := false
	for _, role := range rec.Roles {
		if role.Role == RoleReviewer && role.Vendor == "claude" {
			foundReport = true
			b, err := os.ReadFile(filepath.Join(h.store.RunDir(rec.ID), role.Report))
			if err != nil || string(b) != defaultResult(reqs[1]).Report {
				t.Errorf("fallback report = %q, err=%v", b, err)
			}
		}
	}
	if !foundReport {
		t.Fatal("no Claude reviewer report recorded")
	}
}

func TestSpecCheckTempDirectoryIs0700(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("requires Unix modes")
	}
	h := specHarness(t)
	cfg := specConfig(h, t)
	if _, err := RunSpecCheck(context.Background(), h.deps, cfg); err != nil {
		t.Fatal(err)
	}
	requireDirectoryMode0700(t, filepath.Join(cfg.Dir, "tmp"))
}

func TestVendorReportModeIsLeftAlone(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("requires Unix modes")
	}
	h := newHarness(t)
	h.runner.script = func(req Request, n int) (Result, error) {
		result := defaultResult(req)
		if err := os.WriteFile(req.ReportPath, []byte(result.Report), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.Chmod(req.ReportPath, 0o644); err != nil {
			t.Fatal(err)
		}
		return result, nil
	}
	e := h.start()
	requireState(t, e, runrec.StateAwaitingApproval)
	for _, req := range h.runner.requests() {
		info, err := os.Stat(req.ReportPath)
		if err != nil {
			t.Fatal(err)
		}
		if info.Mode().Perm() != 0o644 {
			t.Errorf("%s mode %04o, want 0644", req.ReportPath, info.Mode().Perm())
		}
		data, err := os.ReadFile(req.ReportPath)
		if err != nil {
			t.Fatal(err)
		}
		if string(data) != defaultResult(req).Report {
			t.Errorf("vendor report changed: %q", data)
		}
	}
}

// shapeRequests selects one role without depending on concurrent sibling ordering.
func shapeRequests(h *harness, role string) []Request {
	var out []Request
	for _, req := range h.runner.requests() {
		if req.Role == role {
			out = append(out, req)
		}
	}
	return out
}

func TestShapeProblemRetriesOnceOnItsOwn(t *testing.T) {
	h := newHarness(t)
	h.runner.script = func(req Request, n int) (Result, error) {
		res := defaultResult(req)
		if n == 0 {
			res.Report = "Done.\n" + ownerNone
		}
		return res, nil
	}
	rec := requireState(t, h.start(), runrec.StateAwaitingApproval)
	// Both old tests ran this one scenario.
	t.Run("TestShapeProblemRetriesOnceOnItsOwn", func(t *testing.T) {
		reqs := shapeRequests(h, RoleImplementer)
		if len(reqs) != 2 {
			t.Fatalf("implementer calls = %d, want 2", len(reqs))
		}
		if reqs[0].Round != reqs[1].Round || reqs[1].Resume != "sess-implementer" {
			t.Fatalf("retry changed round or session: %+v", reqs[1])
		}
		for _, want := range []string{"## Report shape", `missing the required "Tests: N passed, M failed" line`} {
			if !strings.Contains(reqs[1].Brief, want) {
				t.Errorf("retry brief missing %q", want)
			}
		}
		if strings.Contains(reqs[1].Brief, "## Owner note") {
			t.Error("automatic retry attached an owner note")
		}
	})
	t.Run("TestShapeRetryLabelsOnlyTheRetryAttempt", func(t *testing.T) {
		var attempts []runrec.RoleRecord
		for _, role := range rec.Roles {
			if role.Role == RoleImplementer && role.Round == 1 {
				attempts = append(attempts, role)
			}
		}
		if len(attempts) != 2 {
			t.Fatalf("implementer attempts = %d, want 2", len(attempts))
		}
		if attempts[0].ShapeRetry != nil {
			t.Fatalf("the refused attempt carries the retry label: %+v", attempts[0].ShapeRetry)
		}
		if attempts[1].ShapeRetry == nil {
			t.Fatal("the retry attempt lost its retry label")
		}
	})
}

func TestShapeProblemPausesWhenTheRetryIsStillWrong(t *testing.T) {
	h := newHarness(t)
	h.runner.script = func(req Request, n int) (Result, error) {
		res := defaultResult(req)
		if n < 2 {
			res.Report = "Done.\n" + ownerNone
		}
		return res, nil
	}
	e := h.start()
	rec := requireState(t, e, runrec.StatePaused)
	if got := len(h.runner.requests()); got != 2 {
		t.Fatalf("calls = %d, want 2 before pause", got)
	}
	if rec.Pending == nil || rec.Pending.Kind != runrec.PendingShape {
		t.Fatalf("pending = %+v", rec.Pending)
	}
	b, _ := json.Marshal(rec.Pending)
	if strings.Contains(string(b), `"automatic_shape_retry":true`) {
		t.Fatal("automatic retry marker remained on owner pause")
	}
	if err := e.Retry(context.Background()); err != nil {
		t.Fatal(err)
	}
	requireState(t, e, runrec.StateAwaitingApproval)
	if got := len(shapeRequests(h, RoleImplementer)); got != 3 {
		t.Fatalf("implementer calls = %d, want 3 after owner retry", got)
	}
}

func TestAutomaticShapeRetryDoesNotUseARound(t *testing.T) {
	h := newHarness(t)
	h.deps.MaxRounds = 1
	h.runner.script = func(req Request, n int) (Result, error) {
		res := defaultResult(req)
		if n == 0 {
			res.Report = "Done.\n" + ownerNone
		}
		return res, nil
	}
	rec := requireState(t, h.start(), runrec.StateAwaitingApproval)
	if rec.Round != 1 {
		t.Fatalf("round = %d, want 1", rec.Round)
	}
	if got := shapeRequests(h, RoleReviewer); len(got) != 1 || got[0].Round != 1 {
		t.Fatalf("reviewer requests = %+v", got)
	}
}

// Every reporting role gets the automatic retry for a report with no Owner
// needed section (the shape case) and for a free-text Owner needed section.
func TestShapeRetryAppliesToEveryReportingRole(t *testing.T) {
	for _, kind := range []struct {
		name    string
		roles   []string
		corrupt func(report string) string
		freeTxt bool
	}{
		{"TestShapeRetryAppliesToEveryReportingRole", []string{RoleReviewer, RoleGate, RoleArchitect, RoleUI},
			func(r string) string { return strings.Split(r, ownerHeading)[0] }, false},
		{"TestFreeTextOwnerNeededRetriesForEveryReportingRole", []string{RoleReviewer, RoleGate, RoleUI, RoleArchitect},
			func(r string) string { return strings.Replace(r, "none\n", question+"\n", 1) }, true},
	} {
		for _, role := range kind.roles {
			t.Run(kind.name+"/"+role, func(t *testing.T) {
				h := newHarness(t)
				if role == RoleUI {
					h = uiHarness(t, tuiFiles)
				}
				if role == RoleArchitect {
					h.cfg.Lineup[role] = h.cfg.Lineup[RoleReviewer]
				}
				calls := 0
				h.runner.script = func(req Request, n int) (Result, error) {
					res := defaultResult(req)
					if req.Role == RoleArchitect {
						res.Report = architectReport
					}
					if req.Role == role {
						calls++
						if calls == 1 {
							res.Report = kind.corrupt(res.Report)
						}
					}
					return res, nil
				}
				rec := requireState(t, h.start(), runrec.StateAwaitingApproval)
				reqs := shapeRequests(h, role)
				if len(reqs) != 2 {
					t.Fatalf("%s calls = %d, want 2", role, len(reqs))
				}
				if kind.freeTxt {
					if len(rec.Questions) != 0 {
						t.Fatalf("questions: %+v", rec.Questions)
					}
				} else if reqs[0].Round != reqs[1].Round || reqs[1].Resume != "sess-"+role || !strings.Contains(reqs[1].Brief, "## Report shape") {
					t.Fatalf("%s retry lost round/session/brief", role)
				}
			})
		}
	}
}

// misnumbered is an owner finding whose second option is numbered 3.
const misnumbered = "- [owner] Which format?\n  Options:\n  1. json: machine readable\n  3. text: human readable\n  Recommend: 1 - tools read it"

// noOptions is an owner finding that gives a detail and no options.
const noOptions = "- [owner] Which format?\n  Needs a call from the owner; no options yet."

// reviewerReports makes the reviewer give each report in turn, and the last one
// for every later call. The session is sess.
func reviewerReports(h *harness, sess string, reports ...string) {
	calls := 0
	h.runner.script = func(req Request, n int) (Result, error) {
		if req.Role != RoleReviewer {
			return Result{}, nil
		}
		i := min(calls, len(reports)-1)
		calls++
		return Result{Exit: ExitOK, Session: sess, Report: reports[i]}, nil
	}
}

// The vendor gave no session id in the second case, so the retry resumes
// nothing. A brief with no session also lists the earlier reports, the refused
// one whole, so only the section itself shows what the check fix is for.
func TestShapeRetryBriefCarriesTheCauseAndTheFindingText(t *testing.T) {
	for _, tc := range []struct{ name, session string }{
		{"TestShapeRetryBriefCarriesTheCauseAndTheFindingText", "sess-reviewer"},
		{"TestShapeRetryBriefHoldsWithoutAResumableSession", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := newHarness(t)
			reviewerReports(h, tc.session, review(misnumbered, "nothing", "nothing", "nothing"), cleanReview)
			requireState(t, h.start(), runrec.StateAwaitingApproval)
			reqs := shapeRequests(h, RoleReviewer)
			if len(reqs) != 2 || (tc.session == "" && reqs[1].Resume != "") {
				t.Fatalf("reviewer requests %+v, want 2 and, without a session, no resumed session", reqs)
			}
			section := shapeSection(reqs[1].Brief)
			for _, want := range []string{"option 2 is numbered 3", "[owner] Which format?", "1. json: machine readable", "3. text: human readable", "Recommend: 1 - tools read it"} {
				if !strings.Contains(section, want) {
					t.Errorf("Report shape section lacks %q:\n%s", want, section)
				}
			}
		})
	}
}

// shapeSection is the "Report shape" section of a brief.
func shapeSection(brief string) string {
	_, rest, _ := strings.Cut(brief, "## Report shape\n")
	body, _, _ := strings.Cut(rest, "\n## ")
	return body
}

func TestShapeFindingTextIsCutTo2KiB(t *testing.T) {
	if got := shapeFindingText([]string{"- [owner] a", "- [owner] b"}); got != "- [owner] a\n\n- [owner] b" {
		t.Errorf("short findings %q", got)
	}
	got := shapeFindingText([]string{strings.Repeat("é", 3000)})
	if !strings.HasSuffix(got, "\n(cut)") || len(got) > runrec.MaxShapeFindingBytes+len("\n(cut)") || strings.ContainsRune(got, '�') {
		t.Errorf("long finding: %d bytes, suffix %q", len(got), got[max(0, len(got)-8):])
	}
}

func TestNextShapePauses(t *testing.T) {
	shape := func(role string, round, n int) *runrec.Pending {
		return &runrec.Pending{Kind: runrec.PendingShape, Role: role, Round: round, ShapePauses: n}
	}
	for name, tc := range map[string]struct {
		pend *runrec.Pending
		want int
	}{
		"no context":                 {nil, 1},
		"after the automatic retry":  {shape(RoleReviewer, 1, 0), 1},
		"after one pause":            {shape(RoleReviewer, 1, 1), 2},
		"after two pauses":           {shape(RoleReviewer, 1, 2), 3},
		"another role":               {shape(RoleGate, 1, 1), 1},
		"another round":              {shape(RoleReviewer, 2, 1), 1},
		"another kind of pause":      {&runrec.Pending{Kind: runrec.PendingBudget, Role: RoleReviewer, Round: 1, ShapePauses: 1}, 1},
		"an answered owner question": {&runrec.Pending{Kind: runrec.PendingQuestion, Role: RoleReviewer, Round: 1}, 1},
	} {
		if got := nextShapePauses(tc.pend, RoleReviewer, 1); got != tc.want {
			t.Errorf("%s: %d, want %d", name, got, tc.want)
		}
	}
}

func TestShapePauseCounterCountsConsecutivePausesOfOneRoleAndRound(t *testing.T) {
	bad := review(misnumbered, "nothing", "nothing", "nothing")
	t.Run("two pauses in a row", func(t *testing.T) {
		h := newHarness(t)
		reviewerReports(h, "sess-reviewer", bad)
		e := h.start()
		rec := requireState(t, e, runrec.StatePaused)
		if rec.Pending.Kind != runrec.PendingShape || rec.Pending.ShapePauses != 1 {
			t.Fatalf("first pause %+v, want shape count 1", rec.Pending)
		}
		if err := e.RetryNote(context.Background(), ""); err != nil {
			t.Fatal(err)
		}
		rec = requireState(t, e, runrec.StatePaused)
		if rec.Pending.Kind != runrec.PendingShape || rec.Pending.ShapePauses != 2 {
			t.Fatalf("second pause %+v, want shape count 2", rec.Pending)
		}
	})
	t.Run("a clean report ends the count", func(t *testing.T) {
		h := newHarness(t)
		reviewerReports(h, "sess-reviewer", bad, bad, cleanReview)
		e := h.start()
		requireState(t, e, runrec.StatePaused)
		if err := e.RetryNote(context.Background(), ""); err != nil {
			t.Fatal(err)
		}
		if rec := requireState(t, e, runrec.StateAwaitingApproval); rec.Pending != nil {
			t.Fatalf("pending %+v after a clean round", rec.Pending)
		}
	})
	t.Run("another role starts again", func(t *testing.T) {
		h := newHarness(t)
		impl := 0
		h.runner.script = func(req Request, n int) (Result, error) {
			switch req.Role {
			case RoleImplementer:
				impl++
				if impl <= 2 {
					return Result{Exit: ExitOK, Session: "sess-implementer", Report: "Done.\n" + ownerNone}, nil
				}
			case RoleReviewer:
				return Result{Exit: ExitOK, Session: "sess-reviewer", Report: bad}, nil
			}
			return Result{}, nil
		}
		e := h.start()
		rec := requireState(t, e, runrec.StatePaused)
		if rec.Pending.Role != RoleImplementer || rec.Pending.ShapePauses != 1 {
			t.Fatalf("implementer pause %+v", rec.Pending)
		}
		if err := e.RetryNote(context.Background(), ""); err != nil {
			t.Fatal(err)
		}
		rec = requireState(t, e, runrec.StatePaused)
		if rec.Pending.Role != RoleReviewer || rec.Pending.ShapePauses != 1 {
			t.Fatalf("reviewer pause %+v, want its own count 1", rec.Pending)
		}
	})
}

// cappedReviewer runs a reviewer that always gives report to its second shape
// pause, and returns the engine there.
func cappedReviewer(t *testing.T, h *harness, report string) (*Engine, runrec.Record) {
	t.Helper()
	reviewerReports(h, "sess-reviewer", report)
	e := h.start()
	requireState(t, e, runrec.StatePaused)
	if err := e.RetryNote(context.Background(), ""); err != nil {
		t.Fatal(err)
	}
	return e, requireState(t, e, runrec.StatePaused)
}

func TestSecondShapePauseNamesTheReportAndTheWayPast(t *testing.T) {
	h := newHarness(t)
	_, rec := cappedReviewer(t, h, review(misnumbered, "nothing", "nothing", "nothing"))
	for _, want := range []string{
		"option 2 is numbered 3", "reviewer-1-attempt-3.md",
		"ork show " + rec.ID, "ork retry " + rec.ID + " --accept-shape",
	} {
		if !strings.Contains(rec.Reason, want) || !strings.Contains(rec.Pending.Reason, want) {
			t.Errorf("reason %q lacks %q", rec.Reason, want)
		}
	}
	// The role's brief must not carry the owner's commands.
	if strings.Contains(rec.Pending.ShapeError, "ork retry") || !strings.Contains(rec.Pending.ShapeError, "option 2 is numbered 3") {
		t.Errorf("plain shape error %q", rec.Pending.ShapeError)
	}
}

func TestFirstShapePauseIsUnchanged(t *testing.T) {
	h := newHarness(t)
	reviewerReports(h, "sess-reviewer", review(misnumbered, "nothing", "nothing", "nothing"))
	rec := requireState(t, h.start(), runrec.StatePaused)
	if !strings.HasPrefix(rec.Reason, "report shape: ") || !strings.Contains(rec.Reason, "option 2 is numbered 3") {
		t.Errorf("reason %q", rec.Reason)
	}
	for _, not := range []string{"--accept-shape", "ork show", "ork retry"} {
		if strings.Contains(rec.Reason, not) {
			t.Errorf("first pause reason %q names %q", rec.Reason, not)
		}
	}
}

func TestPlainRetryAtTheShapeCapIsRefused(t *testing.T) {
	h := newHarness(t)
	e, rec := cappedReviewer(t, h, review(misnumbered, "nothing", "nothing", "nothing"))
	before := len(h.runner.requests())
	err := e.RetryNote(context.Background(), "go on")
	if !IsRefusal(err) {
		t.Fatalf("err %v, want a refusal", err)
	}
	for _, want := range []string{"ork show " + rec.ID, "ork retry " + rec.ID + " --accept-shape", "ork retry " + rec.ID + " --again", "ork stop " + rec.ID} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("refusal %q lacks %q", err, want)
		}
	}
	if strings.Contains(err.Error(), "\n") {
		t.Errorf("refusal %q is not one line", err)
	}
	if got := len(h.runner.requests()); got != before {
		t.Errorf("a refused retry ran a role: %d requests, want %d", got, before)
	}
	requireState(t, e, runrec.StatePaused)
}

func TestRetryAgainAtTheShapeCapRerunsTheRoleOnce(t *testing.T) {
	h := newHarness(t)
	e, _ := cappedReviewer(t, h, review(misnumbered, "nothing", "nothing", "nothing"))
	before := len(h.runner.requests())
	if err := e.RetryWith(context.Background(), RetryOptions{Again: true}); err != nil {
		t.Fatal(err)
	}
	if got := len(h.runner.requests()); got != before+1 {
		t.Fatalf("requests %d, want %d: --again runs the role once", got, before+1)
	}
	rec := requireState(t, e, runrec.StatePaused)
	if rec.Pending.ShapePauses != 3 || !strings.Contains(rec.Reason, "--accept-shape") {
		t.Errorf("pending %+v: a further failure must pause capped again", rec.Pending)
	}
	if err := e.RetryNote(context.Background(), ""); !IsRefusal(err) {
		t.Errorf("a plain retry after --again: err %v, want a refusal", err)
	}
}

func TestAcceptShapeKeepsAnOwnerFindingWithoutOptions(t *testing.T) {
	h := newHarness(t)
	e, _ := cappedReviewer(t, h, review(noOptions, "nothing", "nothing", "nothing"))
	before := len(shapeRequests(h, RoleReviewer))
	if err := e.RetryWith(context.Background(), RetryOptions{AcceptShape: true}); err != nil {
		t.Fatal(err)
	}
	if got := len(shapeRequests(h, RoleReviewer)); got != before {
		t.Fatalf("reviewer requests %d, want %d: accepting runs no role", got, before)
	}
	rec := requireState(t, e, runrec.StateAwaitingApproval)
	if len(rec.Findings) != 1 {
		t.Fatalf("findings %+v", rec.Findings)
	}
	f := rec.Findings[0]
	if f.Kind != runrec.FindingOwner || f.Ask != nil || f.Title != "Which format?" || !strings.Contains(f.Text, "no options yet") {
		t.Errorf("finding %+v, want an owner finding with its text and no ask", f)
	}
	var accepted bool
	for _, role := range rec.Roles {
		if role.Role == RoleReviewer {
			accepted = role.ShapeAccepted
		}
	}
	if !accepted {
		t.Error("the reviewer's role record does not say the report was accepted")
	}
	// The run went on: the gate ran.
	if got := len(shapeRequests(h, RoleGate)); got != 1 {
		t.Errorf("gate requests %d, want 1", got)
	}
}

func TestAcceptShapeKeepsTheFixFindingsOfTheReport(t *testing.T) {
	h := newHarness(t)
	e, _ := cappedReviewer(t, h, review(fixFinding+"\n"+noOptions, "nothing", "nothing", "nothing"))
	if err := e.RetryWith(context.Background(), RetryOptions{AcceptShape: true}); err != nil {
		t.Fatal(err)
	}
	// The fix finding starts round 2; the reviewer of that round gives the same
	// report again, so the run pauses there.
	rec := e.Snapshot()
	if rec.Round != 2 || len(shapeRequests(h, RoleImplementer)) != 2 {
		t.Fatalf("round %d with %d implementer rounds: the fix finding did not start a fix round", rec.Round, len(shapeRequests(h, RoleImplementer)))
	}
	b, err := os.ReadFile(filepath.Join(e.run.Dir(), "findings-1.md"))
	if err != nil || !strings.Contains(string(b), "engine.go:42 drops the error.") {
		t.Errorf("findings file %q, %v", b, err)
	}
}

func TestAcceptShapeOfABlockerAsksAFreeTextQuestion(t *testing.T) {
	h := newHarness(t)
	blocker := "- [owner blocker] Which format?\n  Needs a call from the owner; no options yet."
	reviewerAsked := 0
	h.runner.script = func(req Request, n int) (Result, error) {
		if req.Role != RoleReviewer {
			return Result{}, nil
		}
		reviewerAsked++
		if strings.Contains(req.Brief, "Owner answer") {
			return Result{Exit: ExitOK, Session: "sess-reviewer", Report: cleanReview}, nil
		}
		return Result{Exit: ExitOK, Session: "sess-reviewer", Report: review(blocker, "nothing", "nothing", "nothing")}, nil
	}
	e := h.start()
	requireState(t, e, runrec.StatePaused)
	if err := e.RetryNote(context.Background(), ""); err != nil {
		t.Fatal(err)
	}
	requireState(t, e, runrec.StatePaused)
	ran := reviewerAsked
	if err := e.RetryWith(context.Background(), RetryOptions{AcceptShape: true}); err != nil {
		t.Fatal(err)
	}
	if reviewerAsked != ran {
		t.Fatalf("accepting ran the reviewer")
	}
	rec := requireState(t, e, runrec.StatePaused)
	p := rec.Pending
	if p == nil || p.Kind != runrec.PendingQuestion || p.Ask != nil || p.Role != RoleReviewer || !strings.Contains(p.Question, "Which format?") || !strings.Contains(p.Question, "no options yet") {
		t.Fatalf("pending %+v, want a free-text question with the finding text", p)
	}
	if len(rec.Questions) != 1 || rec.Questions[0].Ask != nil {
		t.Fatalf("questions %+v", rec.Questions)
	}
	if err := e.Answer(context.Background(), "json"); err != nil {
		t.Fatal(err)
	}
	requireState(t, e, runrec.StateAwaitingApproval)
}

func TestAcceptShapeRefusesOtherProblems(t *testing.T) {
	const want = "only an owner finding's missing options can be accepted"
	noSection := strings.Split(cleanReview, ownerHeading)[0]
	t.Run("no Owner needed section", func(t *testing.T) {
		h := newHarness(t)
		e, _ := cappedReviewer(t, h, noSection)
		before := len(h.runner.requests())
		err := e.RetryWith(context.Background(), RetryOptions{AcceptShape: true})
		if !IsRefusal(err) || !strings.Contains(err.Error(), want) || strings.Contains(err.Error(), "\n") {
			t.Fatalf("err %v, want a one-line refusal saying %q", err, want)
		}
		if len(h.runner.requests()) != before {
			t.Error("a refused accept ran a role")
		}
		requireState(t, e, runrec.StatePaused)
	})
	t.Run("a missing section beside an owner finding without options", func(t *testing.T) {
		h := newHarness(t)
		e, _ := cappedReviewer(t, h, strings.Split(review(noOptions, "nothing", "nothing", "nothing"), ownerHeading)[0])
		if err := e.RetryWith(context.Background(), RetryOptions{AcceptShape: true}); !IsRefusal(err) || !strings.Contains(err.Error(), want) {
			t.Fatalf("err %v, want a refusal saying %q", err, want)
		}
	})
	t.Run("a gate with no verdict", func(t *testing.T) {
		h := newHarness(t)
		h.runner.script = func(req Request, n int) (Result, error) {
			if req.Role == RoleGate {
				return Result{Exit: ExitOK, Session: "sess-gate", Report: "No verdict.\nTests: 12 passed, 0 failed\n" + ownerNone}, nil
			}
			return Result{}, nil
		}
		e := h.start()
		requireState(t, e, runrec.StatePaused)
		if err := e.RetryNote(context.Background(), ""); err != nil {
			t.Fatal(err)
		}
		rec := requireState(t, e, runrec.StatePaused)
		if rec.Pending.Role != RoleGate || rec.Pending.ShapePauses != 2 {
			t.Fatalf("pending %+v", rec.Pending)
		}
		if err := e.RetryWith(context.Background(), RetryOptions{AcceptShape: true}); !IsRefusal(err) || !strings.Contains(err.Error(), want) {
			t.Fatalf("err %v, want a refusal saying %q", err, want)
		}
		requireState(t, e, runrec.StatePaused)
	})
	t.Run("before the cap", func(t *testing.T) {
		h := newHarness(t)
		reviewerReports(h, "sess-reviewer", review(noOptions, "nothing", "nothing", "nothing"))
		e := h.start()
		requireState(t, e, runrec.StatePaused)
		if err := e.RetryWith(context.Background(), RetryOptions{AcceptShape: true}); !IsRefusal(err) {
			t.Fatalf("err %v, want a refusal at the first shape pause", err)
		}
	})
	t.Run("both flags", func(t *testing.T) {
		h := newHarness(t)
		e, _ := cappedReviewer(t, h, review(noOptions, "nothing", "nothing", "nothing"))
		if err := e.RetryWith(context.Background(), RetryOptions{AcceptShape: true, Again: true}); !IsRefusal(err) {
			t.Fatalf("err %v, want a refusal", err)
		}
	})
}

// shapeCount is the shape-pause count a role holds: in the pause when the role
// owns the single pending slot, else on its newest role record.
func shapeCount(rec runrec.Record, role string) int {
	if p := rec.Pending; p != nil && p.Kind == runrec.PendingShape && p.Role == role {
		return p.ShapePauses
	}
	for i := len(rec.Roles) - 1; i >= 0; i-- {
		if r := rec.Roles[i]; r.Role == role && r.Round == rec.Round {
			if r.ShapeRetry != nil {
				return r.ShapeRetry.ShapePauses
			}
			return 0
		}
	}
	return 0
}

func TestTwoRolesKeepTheirOwnShapePauseCount(t *testing.T) {
	h := uiHarness(t, tuiFiles)
	bad := review(misnumbered, "nothing", "nothing", "nothing")
	h.runner.script = func(req Request, n int) (Result, error) {
		if req.Role == RoleReviewer || req.Role == RoleUI {
			return Result{Exit: ExitOK, Session: "sess-" + req.Role, Report: bad}, nil
		}
		return Result{}, nil
	}
	e := h.start()
	rec := requireState(t, e, runrec.StatePaused)
	for _, role := range []string{RoleReviewer, RoleUI} {
		if got := shapeCount(rec, role); got != 1 {
			t.Fatalf("after the first pause the %s holds count %d, want 1 (pending %+v)", role, got, rec.Pending)
		}
	}
	if err := e.RetryNote(context.Background(), ""); err != nil {
		t.Fatal(err)
	}
	rec = requireState(t, e, runrec.StatePaused)
	for _, role := range []string{RoleReviewer, RoleUI} {
		if got := shapeCount(rec, role); got != runrec.ShapePauseCap {
			t.Errorf("after the second pause the %s holds count %d, want %d", role, got, runrec.ShapePauseCap)
		}
	}
	// Both roles are at the cap: a plain retry starts neither of them.
	before := len(h.runner.requests())
	if err := e.RetryNote(context.Background(), ""); !IsRefusal(err) {
		t.Fatalf("a plain retry with both roles at the cap: err %v, want a refusal", err)
	}
	if got := len(h.runner.requests()); got != before {
		t.Errorf("a refused retry started %d role runs", got-before)
	}
}

func TestACappedRoleTakesThePauseFromALowerCount(t *testing.T) {
	h := uiHarness(t, tuiFiles)
	e, err := New(context.Background(), h.deps, h.cfg)
	if err != nil {
		t.Fatal(err)
	}
	at := time.Date(2026, 11, 11, 12, 0, 0, 0, time.UTC)
	if err := e.run.Update(func(rec *runrec.Record) {
		rec.State = runrec.StateReview
		rec.Roles = []runrec.RoleRecord{
			{Role: RoleReviewer, Round: 1, StartedAt: at, EndedAt: at},
			{Role: RoleUI, Round: 1, StartedAt: at, EndedAt: at},
		}
	}); err != nil {
		t.Fatal(err)
	}
	pending := func(role string, n int) runrec.Pending {
		return runrec.Pending{Kind: runrec.PendingShape, State: runrec.StateReview, Role: role, Round: 1, Reason: role, ShapePauses: n}
	}
	if err := e.pauseShape(pending(RoleReviewer, 1)); err != nil {
		t.Fatal(err)
	}
	if err := e.pauseShape(pending(RoleUI, 1)); err != nil { // equal: the first keeps the slot
		t.Fatal(err)
	}
	rec := requireState(t, e, runrec.StatePaused)
	if rec.Pending.Role != RoleReviewer || shapeCount(rec, RoleUI) != 1 {
		t.Fatalf("pending %+v, ui count %d: the first pause keeps the slot and the other keeps its count", rec.Pending, shapeCount(rec, RoleUI))
	}
	if err := e.pauseShape(pending(RoleUI, 2)); err != nil {
		t.Fatal(err)
	}
	rec = e.Snapshot()
	if rec.Pending.Role != RoleUI || rec.Pending.ShapePauses != 2 || rec.Reason != RoleUI {
		t.Fatalf("pending %+v reason %q: the capped role takes the slot", rec.Pending, rec.Reason)
	}
	if got := shapeCount(rec, RoleReviewer); got != 1 {
		t.Errorf("the displaced reviewer keeps count %d on its record, want 1", got)
	}
}

func TestAcceptedGateReportClosesANewLedgerStepWithItsVerdict(t *testing.T) {
	h := newHarness(t, func(o *harnessOpts) { o.contract = 12 })
	h.runner.script = func(req Request, n int) (Result, error) {
		if req.Role == RoleGate {
			return Result{Exit: ExitOK, Session: "sess-gate", Report: "VERDICT: PASS\n\n" + noOptions + "\nTests: 12 passed, 0 failed\n\n## Owner needed\n\nnone\n"}, nil
		}
		return Result{}, nil
	}
	e := h.start()
	requireState(t, e, runrec.StatePaused)
	if err := e.RetryNote(context.Background(), ""); err != nil {
		t.Fatal(err)
	}
	rec := requireState(t, e, runrec.StatePaused)
	if rec.Pending.Role != RoleGate || rec.Pending.ShapePauses != 2 {
		t.Fatalf("pending %+v", rec.Pending)
	}
	if _, verdicts := gateLedger(h); len(verdicts) != 0 {
		t.Fatalf("a refused gate round closed with a verdict: %v", verdicts)
	}
	gateRuns := len(shapeRequests(h, RoleGate))
	if err := e.RetryWith(context.Background(), RetryOptions{AcceptShape: true}); err != nil {
		t.Fatal(err)
	}
	requireState(t, e, runrec.StateAwaitingApproval)
	if got := len(shapeRequests(h, RoleGate)); got != gateRuns {
		t.Fatalf("accepting ran the gate: %d requests, want %d", got, gateRuns)
	}
	steps, verdicts := gateLedger(h)
	if len(steps) != gateRuns+1 {
		t.Fatalf("%d gate steps, want one more than the %d attempts: the accepted round opens its own", len(steps), gateRuns)
	}
	last := steps[len(steps)-1]
	if len(verdicts) != 1 || verdicts[0].verdict != "pass" || verdicts[0].step != last.id {
		t.Fatalf("verdicts %v, want one pass on the accepted round's step %s", verdicts, last.id)
	}
	// The step carries the lineup row of the refused attempt.
	var started stepCall
	for _, s := range h.steps() {
		if s.Role == "gate" {
			started = s
		}
	}
	if started.Vendor != "claude" || started.Model != "opus" {
		t.Errorf("accepted gate step %+v, want the refused attempt's row", started)
	}
}

// retryQuestion is a well-formed Owner needed block.
const retryQuestion = "Question: Which format?\nOptions:\n1. json: machine readable\n2. text: human readable\nRecommend: 1 - tools read it\n"

const freeTextProblemWant = `the "## Owner needed" section is free text with no Question: block: if the owner must decide something, write it as a Question:, Options: and Recommend: block as the prompt shows; if not, write none`

func TestFreeTextOwnerNeededRetriesFirst(t *testing.T) {
	h := newHarness(t)
	h.runner.script = func(req Request, n int) (Result, error) {
		res := defaultResult(req)
		if req.Role == RoleImplementer && n == 0 {
			res.Report = withQuestion(implReport)
		}
		return res, nil
	}
	rec := requireState(t, h.start(), runrec.StateAwaitingApproval)
	reqs := shapeRequests(h, RoleImplementer)
	if len(reqs) != 2 {
		t.Fatalf("implementer calls = %d, want 2", len(reqs))
	}
	if reqs[0].Round != 1 || reqs[1].Round != 1 || reqs[1].Resume != "sess-implementer" {
		t.Fatalf("retry rounds = %d/%d, resume = %q", reqs[0].Round, reqs[1].Round, reqs[1].Resume)
	}
	for _, want := range []string{"## Report shape", freeTextProblemWant, "Keep your owner question"} {
		if !strings.Contains(reqs[1].Brief, want) {
			t.Errorf("retry brief missing %q", want)
		}
	}
	if len(rec.Questions) != 0 {
		t.Fatalf("unexpected questions: %+v", rec.Questions)
	}
}

func TestFreeTextOwnerNeededPausesAfterTheRetry(t *testing.T) {
	h := newHarness(t)
	h.runner.script = func(req Request, n int) (Result, error) {
		res := defaultResult(req)
		if req.Role == RoleImplementer && n < 2 {
			res.Report = withQuestion(implReport)
		}
		return res, nil
	}
	e := h.start()
	rec := requireState(t, e, runrec.StatePaused)
	if got := len(shapeRequests(h, RoleImplementer)); got != 2 {
		t.Fatalf("implementer calls = %d, want 2", got)
	}
	if rec.Pending == nil || rec.Pending.Kind != runrec.PendingQuestion || rec.Pending.Question != question || rec.Pending.Ask != nil {
		t.Fatalf("free-text pending: %+v", rec.Pending)
	}
	if len(rec.Questions) != 1 {
		t.Fatalf("questions = %+v", rec.Questions)
	}
	if err := e.Answer(context.Background(), "8"); err != nil {
		t.Fatal(err)
	}
	requireState(t, e, runrec.StateAwaitingApproval)
	reqs := shapeRequests(h, RoleImplementer)
	if len(reqs) != 3 || reqs[2].Resume != "sess-implementer" || !strings.Contains(reqs[2].Brief, question) || !strings.Contains(reqs[2].Brief, "\n8\n") {
		t.Fatalf("answer resume lost its attempt, session, question or answer")
	}
}

func TestFreeTextOwnerNeededRetryMayAskStructured(t *testing.T) {
	h := newHarness(t)
	h.runner.script = func(req Request, n int) (Result, error) {
		res := defaultResult(req)
		if req.Role == RoleImplementer {
			res.Report = withQuestion(implReport)
			if n > 0 {
				res.Report = strings.Replace(implReport, "none", retryQuestion, 1)
			}
		}
		return res, nil
	}
	rec := requireState(t, h.start(), runrec.StatePaused)
	if rec.Pending == nil || rec.Pending.Kind != runrec.PendingQuestion || rec.Pending.Ask == nil || rec.Pending.Ask.Title != "Which format?" {
		t.Fatalf("structured pending: %+v", rec.Pending)
	}
	if len(rec.Questions) != 1 {
		t.Fatalf("questions = %+v", rec.Questions)
	}
}

func TestFreeTextOwnerNeededWithAnotherShapeProblem(t *testing.T) {
	h := newHarness(t)
	h.runner.script = func(req Request, n int) (Result, error) {
		res := defaultResult(req)
		if req.Role == RoleImplementer {
			res.Report = withQuestion(implReport)
			if n == 0 {
				res.Report = "Done.\n\n## Owner needed\n" + question
			}
		}
		return res, nil
	}
	rec := requireState(t, h.start(), runrec.StatePaused)
	reqs := shapeRequests(h, RoleImplementer)
	if len(reqs) != 2 {
		t.Fatalf("calls = %d", len(reqs))
	}
	for _, want := range []string{freeTextProblemWant, `missing the required "Tests: N passed, M failed" line`} {
		if !strings.Contains(reqs[1].Brief, want) {
			t.Errorf("retry brief missing %q", want)
		}
	}
	if rec.Pending == nil || rec.Pending.Kind != runrec.PendingQuestion || rec.Pending.Question != question || rec.Pending.Ask != nil {
		t.Fatalf("pending: %+v", rec.Pending)
	}
}

func TestFreeTextOwnerNeededAfterAShapePauseIsAccepted(t *testing.T) {
	h := newHarness(t)
	h.runner.script = func(req Request, n int) (Result, error) {
		res := defaultResult(req)
		if req.Role == RoleImplementer {
			res.Report = withQuestion(implReport)
			if n < 2 {
				res.Report = "Done.\n\n## Owner needed\n" + question
			}
		}
		return res, nil
	}
	e := h.start()
	rec := requireState(t, e, runrec.StatePaused)
	if rec.Pending == nil || rec.Pending.Kind != runrec.PendingShape {
		t.Fatalf("shape pending: %+v", rec.Pending)
	}
	reqs := shapeRequests(h, RoleImplementer)
	if len(reqs) != 2 || !strings.Contains(reqs[1].Brief, freeTextProblemWant) {
		t.Errorf("shape retry brief missing free-text problem")
	}
	if err := e.Retry(context.Background()); err != nil {
		t.Fatal(err)
	}
	rec = requireState(t, e, runrec.StatePaused)
	if rec.Pending == nil || rec.Pending.Kind != runrec.PendingQuestion || rec.Pending.Question != question {
		t.Fatalf("pending after retry: %+v", rec.Pending)
	}
	if got := len(shapeRequests(h, RoleImplementer)); got != 3 {
		t.Fatalf("calls = %d, want 3", got)
	}
}

// askingWithoutTestsFirst is a runner script: the implementer asks the owner
// and leaves out the Tests line in its first report, then adds the line.
func askingWithoutTestsFirst(req Request, n int) (Result, error) {
	res := defaultResult(req)
	if req.Role == RoleImplementer {
		res.Report = "Diff stat.\n\n## Owner needed\n\n" + retryQuestion
		if n > 0 {
			res.Report = "Diff stat.\n\nTests: 12 passed, 0 failed\n\n## Owner needed\n\n" + retryQuestion
		}
	}
	return res, nil
}

func TestShapeProblemWithAQuestionRetriesOnce(t *testing.T) {
	h := newHarness(t)
	h.runner.script = askingWithoutTestsFirst
	rec := requireState(t, h.start(), runrec.StatePaused)
	reqs := shapeRequests(h, RoleImplementer)
	if len(reqs) != 2 {
		t.Fatalf("implementer calls = %d, want 2", len(reqs))
	}
	if reqs[0].Round != reqs[1].Round || reqs[1].Resume != "sess-implementer" {
		t.Fatalf("retry changed round or session: %+v", reqs[1])
	}
	for _, want := range []string{"## Report shape", `missing the required "Tests: N passed, M failed" line`, "Keep your owner question"} {
		if !strings.Contains(reqs[1].Brief, want) {
			t.Errorf("retry brief missing %q:\n%s", want, reqs[1].Brief)
		}
	}
	if rec.Pending == nil || rec.Pending.Kind != runrec.PendingQuestion {
		t.Fatalf("pending = %+v", rec.Pending)
	}
	if len(rec.Questions) != 1 || rec.Questions[0].Role != RoleImplementer {
		t.Fatalf("questions = %+v, want the one question once", rec.Questions)
	}
}

// A shape retry whose report asked the owner, in a run where the owner answered
// another role's question, does not tell the role to keep its question as it was
// (S1562, *proposed*; Implement step 2).
func TestShapeRetryWithOtherRolesAnswersYieldsToThem(t *testing.T) {
	h := newHarness(t)
	h.runner.script = askingWithoutTestsFirst
	e, err := New(context.Background(), h.deps, h.cfg)
	if err != nil {
		t.Fatal(err)
	}
	if err := e.run.Update(func(r *runrec.Record) {
		r.Questions = []runrec.Question{{Role: RoleGate, Round: 1, Text: "Changelog entry needed?", Answer: "yes"}}
	}); err != nil {
		t.Fatal(err)
	}
	if err := e.Run(context.Background()); err != nil {
		t.Fatal(err)
	}
	reqs := shapeRequests(h, RoleImplementer)
	if len(reqs) != 2 {
		t.Fatalf("implementer calls = %d, want 2", len(reqs))
	}
	brief := reqs[1].Brief
	if strings.Contains(brief, "Keep your owner question as it was") {
		t.Errorf("retry brief keeps the question as it was beside the other answers:\n%s", brief)
	}
	for _, want := range []string{"## Answers the owner gave other roles", "Keep your owner question unless an answer under \"Answers the owner gave other roles\" settles it"} {
		if !strings.Contains(brief, want) {
			t.Errorf("retry brief missing %q:\n%s", want, brief)
		}
	}
}

func TestShapeProblemWithAQuestionPausesAfterTheRetry(t *testing.T) {
	h := newHarness(t)
	h.runner.script = func(req Request, n int) (Result, error) {
		res := defaultResult(req)
		if req.Role == RoleImplementer {
			res.Report = "Diff stat.\n\n## Owner needed\n\n" + retryQuestion
		}
		return res, nil
	}
	rec := requireState(t, h.start(), runrec.StatePaused)
	if got := len(shapeRequests(h, RoleImplementer)); got != 2 {
		t.Fatalf("implementer calls = %d, want 2 before the pause", got)
	}
	if rec.Pending == nil || rec.Pending.Kind != runrec.PendingShape {
		t.Fatalf("pending = %+v", rec.Pending)
	}
	if rec.AutomaticShapeRetry() != nil {
		t.Fatal("automatic retry marker remained on the pause")
	}
	if len(rec.Questions) != 0 {
		t.Fatalf("a refused report's question was recorded: %+v", rec.Questions)
	}
	if !rec.Pending.Asked {
		t.Fatalf("the pause lost the note that the report asked: %+v", rec.Pending)
	}
}

func TestShapeRetryBriefSaysKeepTheQuestion(t *testing.T) {
	const reason = `report shape: missing the required "Tests: N passed, M failed" line`
	plain := shapeRetryBrief(reason, false, false)
	want := "ork checked your last report and refused it: " + reason + "\n\nWrite the report again so that it has the shape the prompt asks for, and exit."
	if plain != want {
		t.Fatalf("brief without a question changed:\n got %q\nwant %q", plain, want)
	}
	if got := shapeRetryBrief(reason, false, true); got != want {
		t.Fatalf("brief without a question, others answered, changed:\n got %q\nwant %q", got, want)
	}
	asked := shapeRetryBrief(reason, true, false)
	if !strings.HasPrefix(asked, plain) || !strings.HasSuffix(asked, "Keep your owner question as it was; fix only the shape.") {
		t.Fatalf("brief with a question = %q", asked)
	}
	// S1562, *proposed*: with other roles' answers listed, the keep sentence
	// does not contradict them.
	settled := shapeRetryBrief(reason, true, true)
	if !strings.HasPrefix(settled, plain) || strings.Contains(settled, "Keep your owner question as it was") {
		t.Fatalf("brief with a question and other answers = %q", settled)
	}
	const wantEnd = `Keep your owner question unless an answer under "Answers the owner gave other roles" settles it; then follow that answer, drop the question, and fix only the shape.`
	if !strings.HasSuffix(settled, wantEnd) {
		t.Fatalf("brief with a question and other answers = %q, want it to end with %q", settled, wantEnd)
	}
}

// A shape retry of a local vendor's role holds a fill-in report skeleton whose
// filled lines pass CheckReport, and a cloud vendor's shape retry brief does not
// change (S1733).
func TestShapeRetryBriefLocalSkeleton(t *testing.T) {
	const reason = "report shape: need exactly one non-empty Outcome: line"
	shape := &runrec.Pending{Kind: runrec.PendingShape, Reason: reason, ShapeError: reason}
	cases := []struct {
		name                                string
		r                                   round
		wantOutcome, wantTests, wantVerdict bool
	}{
		{"implementer", round{role: RoleImplementer, needsOutcome: true}, true, true, false},
		{"implementer-no-outcome", round{role: RoleImplementer}, false, true, false},
		{"implementer-finish", round{role: RoleImplementer, finish: true, needsOutcome: true}, false, false, false},
		{"part", round{role: RolePart}, false, true, false},
		{"reviewer", round{role: RoleReviewer}, false, false, false},
		{"gate", round{role: RoleGate}, false, true, true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			for _, vendor := range []string{"claude-local", "codex-local", "grok-local"} {
				sections := pendingKindSection(shape, false, c.r, vendor)
				if len(sections) != 2 || sections[0].Title != "Report shape" || sections[1].Title != "Report skeleton" {
					t.Fatalf("%s: sections = %+v, want Report shape then Report skeleton", vendor, sections)
				}
				lines := fencedLines(t, sections[1].Body)
				if !slices.Contains(lines, "## Owner needed") {
					t.Fatalf("%s: skeleton lacks the Owner needed heading: %q", vendor, lines)
				}
				hasPrefix := func(prefix string) bool {
					for _, line := range lines {
						if strings.HasPrefix(line, prefix) {
							return true
						}
					}
					return false
				}
				if got := hasPrefix("Outcome: "); got != c.wantOutcome {
					t.Fatalf("%s: skeleton has Outcome line %v, want %v: %q", vendor, got, c.wantOutcome, lines)
				}
				if got := hasPrefix("Tests: "); got != c.wantTests {
					t.Fatalf("%s: skeleton has Tests line %v, want %v: %q", vendor, got, c.wantTests, lines)
				}
				if got := hasPrefix("VERDICT: "); got != c.wantVerdict {
					t.Fatalf("%s: skeleton has VERDICT line %v, want %v: %q", vendor, got, c.wantVerdict, lines)
				}
				filled := make([]string, len(lines))
				for i, line := range lines {
					switch {
					case strings.HasPrefix(line, "Outcome: "):
						line = "Outcome: the slice is done"
					case strings.HasPrefix(line, "Tests: "):
						line = "Tests: 3 passed, 0 failed"
					case strings.HasPrefix(line, "VERDICT: "):
						line = "VERDICT: PASS"
					}
					filled[i] = line
				}
				report := strings.Join(filled, "\n") + "\n"
				if _, err := CheckReport(c.r.role, c.r.finish, report, c.r.needsOutcome); err != nil {
					t.Fatalf("%s: filled skeleton fails the shape check: %v\n%s", vendor, err, report)
				}
			}
		})
	}
	for _, vendor := range []string{"claude", "codex", "grok"} {
		sections := pendingKindSection(shape, false, round{role: RoleImplementer, needsOutcome: true}, vendor)
		want := shapeRetryBrief(reason, false, false)
		if len(sections) != 1 || sections[0].Title != "Report shape" || sections[0].Body != want {
			t.Fatalf("%s: cloud shape retry brief changed: %+v, want one Report shape section with %q", vendor, sections, want)
		}
	}
}

// fencedLines returns the lines of the first fenced block in text.
func fencedLines(t *testing.T, text string) []string {
	t.Helper()
	var lines []string
	inside := false
	for _, line := range strings.Split(text, "\n") {
		if strings.HasPrefix(line, "```") {
			if inside {
				return lines
			}
			inside = true
			continue
		}
		if inside {
			lines = append(lines, line)
		}
	}
	t.Fatalf("no fenced block in %q", text)
	return nil
}

func TestShapeRetryIsRecorded(t *testing.T) {
	for _, roleOnly := range []bool{false, true} {
		t.Run(map[bool]string{false: "pending", true: "role-only"}[roleOnly], func(t *testing.T) {
			h := newHarness(t)
			e, err := New(context.Background(), h.deps, h.cfg)
			if err != nil {
				t.Fatal(err)
			}
			if err := e.run.Update(func(rec *runrec.Record) { rec.State = runrec.StateImplement }); err != nil {
				t.Fatal(err)
			}
			h.runner.script = func(req Request, n int) (Result, error) {
				report := "Done.\n" + ownerNone
				if n > 0 {
					report = "Still bad.\n" + ownerNone
				}
				return Result{Exit: ExitOK, Session: "first-session", Report: report}, nil
			}
			r := round{role: RoleImplementer, n: 1, state: runrec.StateImplement, task: "implementer"}
			if _, err := e.runRound(context.Background(), r, nil); err != nil {
				t.Fatal(err)
			}
			rec := requireState(t, e, runrec.StateImplement)
			if rec.Pending == nil {
				t.Fatal("automatic retry not recorded")
			}
			data, _ := json.Marshal(rec.Pending)
			if !strings.Contains(string(data), `"automatic_shape_retry":true`) {
				t.Fatalf("missing automatic retry marker: %s", data)
			}
			refused, err := os.ReadFile(filepath.Join(e.run.Dir(), rec.Roles[0].Report))
			if err != nil {
				t.Fatal(err)
			}
			// A concurrent sibling can finish and consume the single pending slot.
			if roleOnly {
				if err := e.run.Update(func(rr *runrec.Record) { rr.Pending = nil }); err != nil {
					t.Fatal(err)
				}
			}
			loaded, err := h.store.Open(rec.ID)
			if err != nil {
				t.Fatal(err)
			}
			e = Load(h.deps, h.proj, loaded)
			if err := e.Reconcile(context.Background()); err != nil {
				t.Fatal(err)
			}
			// Nothing relaunches a run the daemon finds active, so it must rest:
			// paused on shape, with no automatic marker left anywhere.
			rec = requireState(t, e, runrec.StatePaused)
			if rec.Pending == nil || rec.Pending.Kind != runrec.PendingShape ||
				rec.Pending.Role != RoleImplementer || rec.Pending.Round != 1 {
				t.Fatalf("pending after restart = %+v", rec.Pending)
			}
			if rec.AutomaticShapeRetry() != nil {
				t.Fatal("automatic marker survived the restart pause")
			}
			if got := len(h.runner.requests()); got != 1 {
				t.Fatalf("calls = %d before the owner retry, want 1", got)
			}
			if err := e.Retry(context.Background()); err != nil {
				t.Fatal(err)
			}
			rec = requireState(t, e, runrec.StatePaused)
			if got := len(h.runner.requests()); got != 2 {
				t.Fatalf("calls = %d after reload, want 2", got)
			}
			if h.runner.requests()[1].Resume != "first-session" {
				t.Fatal("reload lost refused session")
			}
			again, err := os.ReadFile(filepath.Join(e.run.Dir(), rec.Roles[0].Report))
			if err != nil || string(again) != string(refused) {
				t.Fatal("refused report was overwritten")
			}
			if rec.Roles[0].Report == rec.Roles[1].Report {
				t.Fatal("attempt reports share a file")
			}
		})
	}
}

// resumeHistory is one way an implementer runs again after a round that kept a
// session: run drives the harness and returns the implementer's second request.
type resumeHistory struct {
	name string
	run  func(t *testing.T, h *harness) Request
}

// resumeHistories are the S1244 histories: a fix round after review findings,
// an automatic shape retry, an answered owner question and a connection retry.
func resumeHistories() []resumeHistory {
	return []resumeHistory{
		{"fix round", func(t *testing.T, h *harness) Request {
			h.runner.script = func(req Request, n int) (Result, error) {
				if req.Role == RoleReviewer {
					return Result{Exit: ExitOK, Session: "sess-reviewer", Report: findingsReview("1. engine.go:42 drops the error.")}, nil
				}
				return Result{}, nil
			}
			requireState(t, h.start(), runrec.StateAwaitingApproval)
			return secondImplementerRequest(t, h)
		}},
		{"shape retry", func(t *testing.T, h *harness) Request {
			h.runner.script = func(req Request, n int) (Result, error) {
				res := defaultResult(req)
				if n == 0 {
					res.Report = "Done.\n" + ownerNone
				}
				return res, nil
			}
			requireState(t, h.start(), runrec.StateAwaitingApproval)
			return secondImplementerRequest(t, h)
		}},
		{"answered question", func(t *testing.T, h *harness) Request {
			h.runner.script = func(req Request, n int) (Result, error) {
				res := defaultResult(req)
				if req.Role == RoleImplementer && n == 0 {
					res.Report = strings.Replace(implReport, "none", retryQuestion, 1)
				}
				return res, nil
			}
			e := h.start()
			requireState(t, e, runrec.StatePaused)
			if err := e.Answer(context.Background(), "1"); err != nil {
				t.Fatal(err)
			}
			requireState(t, e, runrec.StateAwaitingApproval)
			return secondImplementerRequest(t, h)
		}},
		{"connection retry", func(t *testing.T, h *harness) Request {
			h.runner.script = func(req Request, n int) (Result, error) {
				if req.Role == RoleImplementer && n == 0 {
					return Result{Exit: ExitConnection, Session: "sess-implementer", Reason: "api_error connection_failed"}, nil
				}
				return Result{}, nil
			}
			requireState(t, h.start(), runrec.StateAwaitingApproval)
			return secondImplementerRequest(t, h)
		}},
	}
}

func secondImplementerRequest(t *testing.T, h *harness) Request {
	t.Helper()
	reqs := shapeRequests(h, RoleImplementer)
	if len(reqs) < 2 {
		t.Fatalf("implementer calls = %d, want at least 2", len(reqs))
	}
	return reqs[1]
}

// S1244 (adj 960): a claude-local round never resumes. Fix rounds, automatic
// shape retries and answered questions all start a fresh session.
// S1634 (adj 1095): a codex-local round never resumes either. Fix rounds,
// automatic shape retries, answered questions and connection retries all start
// a fresh session.
func TestLocalRoundNeverResumes(t *testing.T) {
	for _, tc := range []struct{ name, vendor, model string }{
		{"TestClaudeLocalRoundNeverResumes", "claude-local", "local"},
		{"TestCodexLocalRoundNeverResumes", "codex-local", "qwen"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			for _, hist := range resumeHistories() {
				t.Run(hist.name, func(t *testing.T) {
					h := newHarness(t)
					h.cfg.Lineup[RoleImplementer] = []runrec.LineupEntry{{Vendor: tc.vendor, Model: tc.model}}
					again := hist.run(t, h)
					if again.Vendor != tc.vendor || again.Resume != "" {
						t.Fatalf("second %s implementer: vendor %q resume %q, want a fresh session", tc.vendor, again.Vendor, again.Resume)
					}
				})
			}
		})
	}
}

// S1464 (adj 1152): a stalled claude-local round whose only denials are ork's
// approval-hook denials is retried once. A vendor denial still stops it, and
// hook denials still block the retry of any other connection failure.
func TestStalledLocalRoundWithHookDenialsIsRetriedOnce(t *testing.T) {
	const stall = "local stream stall: API Error: Request timed out"
	hook := runrec.DeniedCommand{Tool: "Read", Command: "long.go"}
	vendor := runrec.DeniedCommand{Tool: "Bash", Command: "unlisted"}
	for _, tc := range []struct {
		name, reason string
		denials      []runrec.DeniedCommand
		calls        int
	}{
		{"hook-only", stall, []runrec.DeniedCommand{hook}, 2},
		{"vendor-denial", stall, []runrec.DeniedCommand{hook, vendor}, 1},
		{"other-connection", "api_error connection_failed", []runrec.DeniedCommand{hook}, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := newHarness(t)
			h.cfg.Lineup[RoleImplementer] = []runrec.LineupEntry{{Vendor: "claude-local", Model: "local"}}
			h.runner.script = func(req Request, n int) (Result, error) {
				return Result{Exit: ExitConnection, Session: "sess-implementer", Reason: tc.reason, Denials: tc.denials, ApprovalDenials: 1}, nil
			}
			requireState(t, h.start(), runrec.StateStopped)
			if got := len(shapeRequests(h, RoleImplementer)); got != tc.calls {
				t.Fatalf("implementer calls = %d, want %d", got, tc.calls)
			}
		})
	}
}

// S1634 (adj 1094): a codex-local round records its end-of-turn context as
// context_tokens and is never ended for it; a claude-local round given the same
// call still ends at the 90,000 ceiling.
func TestCodexLocalRecordsTheTurnContext(t *testing.T) {
	h := newHarness(t)
	h.cfg.Lineup[RoleImplementer] = []runrec.LineupEntry{{Vendor: "codex-local", Model: "qwen"}}
	hr := localTurnsRunner([]int{95000})
	h.deps.Runner = hr
	rec := h.start().Snapshot()
	role := rec.Roles[0]
	if role.Role != RoleImplementer || role.Vendor != "codex-local" {
		t.Fatalf("first role = %s %s, want the codex-local implementer", role.Role, role.Vendor)
	}
	if role.ContextTokens != 95000 || role.PromptTokens != 0 {
		t.Errorf("context_tokens %d prompt_tokens %d, want 95000 and 0", role.ContextTokens, role.PromptTokens)
	}
	if role.Exit != string(ExitOK) || len(role.Restarts) != 0 || strings.Contains(role.Reason, "ceiling") || strings.Contains(rec.Reason, "ceiling") {
		t.Errorf("codex-local round was ended: exit %q reason %q run reason %q restarts %+v", role.Exit, role.Reason, rec.Reason, role.Restarts)
	}
	if rec.State == runrec.StateStopped {
		t.Errorf("run stopped: %q", rec.Reason)
	}
	sessions := 0
	for _, req := range hr.requests() {
		if req.Role == RoleImplementer {
			sessions++
		}
	}
	if sessions != 1 {
		t.Errorf("implementer sessions = %d, want 1", sessions)
	}

	claude, _ := localTurnsHarness(t, nil, []int{95000})
	if want := "at or over the 90,000-token ceiling"; claude.State != runrec.StateStopped || !strings.Contains(claude.Reason, want) || claude.Roles[0].ContextTokens != 0 {
		t.Errorf("claude-local: state %q reason %q context_tokens %d, want stopped at the ceiling and no context_tokens", claude.State, claude.Reason, claude.Roles[0].ContextTokens)
	}
}

// S1634: the last value of a codex-local round's turns wins.
func TestCodexLocalContextTokensKeepTheLastTurn(t *testing.T) {
	h := newHarness(t)
	h.cfg.Lineup[RoleImplementer] = []runrec.LineupEntry{{Vendor: "codex-local", Model: "qwen"}}
	h.deps.Runner = localTurnsRunner([]int{20000, 40000})
	rec := h.start().Snapshot()
	if got := rec.Roles[0].ContextTokens; got != 40000 {
		t.Errorf("context_tokens = %d, want the last turn, 40000", got)
	}
}

// metricsEpoch is the start of the clock a round-metrics test moves.
var metricsEpoch = time.Date(2026, 12, 27, 12, 0, 0, 0, time.UTC)

// roundClock is a clock the test moves by hand, so a round's events land at the
// times the test sets.
type roundClock struct {
	mu sync.Mutex
	t  time.Time
}

func (c *roundClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.t
}

// at sets the clock to d after metricsEpoch.
func (c *roundClock) at(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.t = metricsEpoch.Add(d)
}

// S2136 (adj 1416, 1417): a local round records its usage split, the time from
// its start to its first model output, its output rate and the local roles
// running when it started. A cloud round records none of it.
// S2136: a codex-local round keeps its own share of its session's running total,
// which is the total less what the session's earlier rounds already hold.
func TestCodexShareSumsTheEarlierRoundsOfTheSession(t *testing.T) {
	earlier := []runrec.RoleRecord{
		{Session: "s", Local: &runrec.LocalMetrics{InputTokens: 1000, CachedTokens: 600, OutputTokens: 50}},
		{Session: "s", Local: &runrec.LocalMetrics{InputTokens: 500, CachedTokens: 100, OutputTokens: 30}},
		{Session: "other", Local: &runrec.LocalMetrics{InputTokens: 9000, CachedTokens: 9000, OutputTokens: 9000}},
		{Session: "s"},
	}
	for _, tc := range []struct {
		name  string
		total RoundUsage
		want  RoundUsage
	}{
		{"third round keeps its own share", RoundUsage{Input: 1800, Cached: 750, Output: 90}, RoundUsage{Input: 300, Cached: 50, Output: 10}},
		{"a total below the earlier rounds is 0", RoundUsage{Input: 100}, RoundUsage{}},
	} {
		if got := codexShare(tc.total, earlier, "s"); got != tc.want {
			t.Errorf("%s: codexShare = %+v, want %+v", tc.name, got, tc.want)
		}
	}
}

func TestLocalRoundRecordsItsMetrics(t *testing.T) {
	t.Run("codex-local round", func(t *testing.T) {
		h := newHarness(t)
		clock := &roundClock{t: metricsEpoch}
		h.deps.Now = clock.Now
		h.deps.Vendors = NewVendors(nil)
		_, endOther := h.deps.Vendors.StartLocal() // another local role running at the start
		defer endOther()
		release, ok := h.deps.Vendors.TryAcquire("codex-local") // a slot held with no process running
		if !ok {
			t.Fatal("TryAcquire refused the first local slot")
		}
		defer release()
		h.cfg.Lineup[RoleImplementer] = []runrec.LineupEntry{{Vendor: "codex-local", Model: "qwen"}}
		h.runner.script = func(req Request, n int) (Result, error) {
			if req.Role != RoleImplementer {
				return Result{}, nil
			}
			clock.at(time.Second)
			req.OnEvent()
			clock.at(2 * time.Second)
			req.OnOutput()
			clock.at(12 * time.Second)
			res := defaultResult(req)
			res.Usage = RoundUsage{Input: 1000, Cached: 600, Output: 50}
			return res, nil
		}
		rec := h.start().Snapshot()
		want := runrec.LocalMetrics{InputTokens: 1000, CachedTokens: 600, OutputTokens: 50, FirstEventMS: 2000, OutputTokPerSec: 5, LocalRoles: 2}
		if got := rec.Roles[0].Local; got == nil || *got != want {
			t.Fatalf("local = %+v, want %+v", got, want)
		}
		// The round has given its own count back: only the other role and this probe run.
		n, done := h.deps.Vendors.StartLocal()
		done()
		if n != 2 {
			t.Errorf("local roles after the round = %d, want 2: the other role and this probe", n)
		}
	})

	t.Run("resumed codex session stores its own share", func(t *testing.T) {
		h := newHarness(t)
		h.cfg.Lineup[RoleImplementer] = []runrec.LineupEntry{{Vendor: "codex-local", Model: "qwen"}}
		// Codex reports the session's running total on each round (S380).
		totals := []RoundUsage{{Input: 1000, Cached: 600, Output: 50}, {Input: 1500, Cached: 700, Output: 80}}
		reviews, rounds := 0, 0
		h.runner.script = func(req Request, n int) (Result, error) {
			switch req.Role {
			case RoleReviewer:
				if reviews++; reviews == 1 {
					return Result{Exit: ExitOK, Session: "sess-reviewer", Report: findingsReview("1. engine.go:42 drops the error.")}, nil
				}
			case RoleImplementer:
				res := defaultResult(req)
				res.Session = "codex-session"
				res.Usage = totals[min(rounds, len(totals)-1)]
				rounds++
				return res, nil
			}
			return Result{}, nil
		}
		e := h.start()
		requireState(t, e, runrec.StateAwaitingApproval)
		var impl []runrec.RoleRecord
		for _, r := range e.Snapshot().Roles {
			if r.Role == RoleImplementer {
				impl = append(impl, r)
			}
		}
		if len(impl) != 2 {
			t.Fatalf("implementer rounds = %d, want 2", len(impl))
		}
		if got, want := impl[1].Local, (runrec.LocalMetrics{InputTokens: 500, CachedTokens: 100, OutputTokens: 30, LocalRoles: 1}); got == nil || *got != want {
			t.Errorf("fix round local = %+v, want its share %+v", got, want)
		}
	})

	t.Run("claude-local round that restarts its session", func(t *testing.T) {
		h := newHarness(t, withChangedFirstStat, withDiff)
		clock := &roundClock{t: metricsEpoch}
		h.deps.Now = clock.Now
		h.cfg.Lineup[RoleImplementer] = []runrec.LineupEntry{{Vendor: "claude-local", Model: "local"}}
		hr := &hangRunner{silent: onlyRole(RoleImplementer)}
		sessions := 0
		hr.script = func(ctx context.Context, req Request) (Result, error) {
			sessions++
			if sessions == 1 {
				clock.at(2 * time.Second)
				req.OnOutput()
				req.OnContext(30000)
				req.OnContext(70001) // over the fresh-session threshold, so ork ends this session
				return Result{Session: "local-session", Usage: RoundUsage{Input: 100, Cached: 40, Output: 10}, ServedModel: "served-first"}, ctx.Err()
			}
			clock.at(5 * time.Second)
			req.OnOutput()
			clock.at(12 * time.Second)
			res := defaultResult(req)
			res.Usage = RoundUsage{Input: 200, Cached: 10, Output: 20}
			res.ServedModel = "served-second"
			return res, nil
		}
		h.deps.Runner = hr
		rec := h.start().Snapshot()
		// The sum of both sessions, and the first model output of the round, which
		// the second session does not move: 30 tokens over the 10 s from 2 s to 12 s.
		want := runrec.LocalMetrics{InputTokens: 300, CachedTokens: 50, OutputTokens: 30, FirstEventMS: 2000, OutputTokPerSec: 3, LocalRoles: 1, ServedModel: "served-first"}
		if role := rec.Roles[0]; len(role.Restarts) != 1 || role.Local == nil || *role.Local != want {
			t.Fatalf("restarts %d, local %+v; want one restart and local %+v", len(role.Restarts), role.Local, want)
		}
	})

	t.Run("round with no model output", func(t *testing.T) {
		h := newHarness(t)
		h.cfg.Lineup[RoleImplementer] = []runrec.LineupEntry{{Vendor: "codex-local", Model: "qwen"}}
		h.runner.script = func(req Request, n int) (Result, error) {
			if req.Role != RoleImplementer {
				return Result{}, nil
			}
			res := defaultResult(req)
			res.Usage = RoundUsage{Input: 1000, Cached: 600, Output: 50}
			return res, nil
		}
		rec := h.start().Snapshot()
		want := runrec.LocalMetrics{InputTokens: 1000, CachedTokens: 600, OutputTokens: 50, LocalRoles: 1}
		if got := rec.Roles[0].Local; got == nil || *got != want {
			t.Errorf("local = %+v, want %+v with first event 0 and 0 tok/s", got, want)
		}
	})

	t.Run("cloud round", func(t *testing.T) {
		h := newHarness(t)
		h.runner.script = func(req Request, n int) (Result, error) {
			res := defaultResult(req)
			res.Usage = RoundUsage{Input: 1000, Cached: 600, Output: 50}
			return res, nil
		}
		if rec := h.start().Snapshot(); rec.Roles[0].Local != nil {
			t.Errorf("cloud round local = %+v, want none", rec.Roles[0].Local)
		}
	})
}

func TestLocalRoundRecordsTheServedModel(t *testing.T) {
	h := newHarness(t)
	h.cfg.Lineup[RoleImplementer] = []runrec.LineupEntry{{Vendor: "claude-local", Model: "local"}}
	h.runner.script = func(req Request, n int) (Result, error) {
		if req.Role != RoleImplementer {
			return Result{}, nil
		}
		res := defaultResult(req)
		res.ServedModel = "served-x"
		return res, nil
	}
	rec := h.start().Snapshot()
	if role := rec.Roles[0]; role.Local == nil || role.Local.ServedModel != "served-x" || role.Model != "local" {
		t.Fatalf("role = %+v local = %+v, want ServedModel served-x and Model local", role, role.Local)
	}
	h2 := newHarness(t)
	h2.cfg.Lineup[RoleImplementer] = []runrec.LineupEntry{{Vendor: "claude-local", Model: "local"}}
	h2.runner.script = func(req Request, n int) (Result, error) {
		if req.Role != RoleImplementer {
			return Result{}, nil
		}
		return defaultResult(req), nil
	}
	if role := h2.start().Snapshot().Roles[0]; role.Local == nil || role.Local.ServedModel != "" {
		t.Fatalf("no-id local = %+v, want empty ServedModel", role.Local)
	}
}

// S1417 (adj 1010, temp-home): the implementer round of a go-preset project
// gets the one go run entry, with its own worktree and process TMPDIR, in the
// runner's allowlist and in its brief. The read-only reviewer gets none.
func TestImplementerRoundGetsGoRunEntry(t *testing.T) {
	h := newHarness(t)
	h.start()
	var impl, rev *Request
	reqs := h.runner.requests()
	for i := range reqs {
		switch reqs[i].Role {
		case RoleImplementer:
			if impl == nil {
				impl = &reqs[i]
			}
		case RoleReviewer:
			if rev == nil {
				rev = &reqs[i]
			}
		}
	}
	if impl == nil || rev == nil {
		t.Fatalf("roles run: %v", h.runner.roles())
	}
	want := ImplementerGoRun(impl.Worktree, impl.TMPDir)
	if len(want) != 1 {
		t.Fatalf("no go run entry for %q and %q", impl.Worktree, impl.TMPDir)
	}
	if n := strings.Count(strings.Join(impl.Allowlist, "\n"), want[0]); n != 1 {
		t.Errorf("implementer allowlist holds %q %d times: %q", want[0], n, impl.Allowlist)
	}
	if !strings.Contains(impl.Brief, want[0]) {
		t.Errorf("implementer brief does not list %q", want[0])
	}
	// The entry names the role's own TMPDIR, so the reviewer's would differ from
	// the implementer's: check its own entry, and any go run entry at all.
	revEntry := ImplementerGoRun(rev.Worktree, rev.TMPDir)
	if len(revEntry) != 1 || revEntry[0] == want[0] {
		t.Fatalf("the reviewer's own entry %q proves nothing against %q", revEntry, want)
	}
	for _, entry := range rev.Allowlist {
		if strings.Contains(entry, " run ./cmd/") {
			t.Errorf("the reviewer's allowlist holds a go run entry: %q", entry)
		}
	}
	if strings.Contains(rev.Brief, revEntry[0]) || strings.Contains(rev.Brief, want[0]) {
		t.Errorf("the reviewer brief lists a go run entry")
	}
}

// The entry goes to an implementer or a part that holds the go preset's pinned
// test entry, and to no other role or list (S1417, step 3).
func TestWithGoRunGrantsOnlyTheGoPresetRoles(t *testing.T) {
	goList := PinGitC(DefaultImplementerAllowlist(""), "/w")
	entry := ImplementerGoRun("/w", "/t")[0]
	for _, tc := range []struct {
		name string
		perm Permission
		role string
		want bool
	}{
		{"implementer", Permission{Allow: goList}, RoleImplementer, true},
		{"part", Permission{Allow: goList}, RolePart, true},
		{"reviewer", Permission{Allow: goList}, RoleReviewer, false},
		{"read-only implementer", Permission{ReadOnly: true, Allow: goList}, RoleImplementer, false},
		{"custom list without go test", Permission{Allow: []string{"Read", "Bash(make test*)"}}, RoleImplementer, false},
		{"python preset", Permission{Allow: PinGitC(mustPreset(t, "python"), "/w")}, RoleImplementer, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// The input has spare capacity, so an append that shares its backing
			// array writes into the slot after its last entry.
			tc.perm.Allow = slices.Grow(slices.Clone(tc.perm.Allow), 2)
			before := slices.Clone(tc.perm.Allow)
			got := withGoRun(tc.perm, tc.role, "/w", "/t")
			if spare := tc.perm.Allow[:len(before)+1][len(before)]; spare != "" {
				t.Errorf("the append wrote %q into the input's backing array", spare)
			}
			if has := slices.Contains(got.Allow, entry); has != tc.want {
				t.Errorf("holds the entry = %v, want %v: %q", has, tc.want, got.Allow)
			}
			if !tc.want && !slices.Equal(got.Allow, before) {
				t.Errorf("allowlist changed: %q", got.Allow)
			}
			if !slices.Equal(tc.perm.Allow, before) {
				t.Errorf("the input allowlist was changed: %q", tc.perm.Allow)
			}
		})
	}
	// An unsafe path adds nothing.
	if got := withGoRun(Permission{Allow: goList}, RoleImplementer, "/w", "/a b"); !slices.Equal(got.Allow, goList) {
		t.Errorf("unsafe temp dir changed the list: %q", got.Allow)
	}
}

func mustPreset(t *testing.T, name string) []string {
	t.Helper()
	list, err := ImplementerPreset(name, "")
	if err != nil {
		t.Fatal(err)
	}
	return list
}

// S1858 (adj 1155): the run record keeps the latest Tests counts a role
// reported. A report without a counted line leaves them as they are.
func TestEarlierRoundTestCountsAreStored(t *testing.T) {
	const failing = "Diff stat.\n\nTests: 12 passed, 1 failed\n\n## Owner needed\n\nnone\n"
	const reliance = "VERDICT: PASS\n\nTests: relied on ork round results\n\n## Owner needed\n\nnone\n"
	const counted = "VERDICT: PASS\n\nTests: 20 passed, 0 failed\n\n## Owner needed\n\nnone\n"
	const both = "VERDICT: PASS\n\nTests: relied on ork round results\nTests: 7 passed, 0 failed\n\n## Owner needed\n\nnone\n"
	first := runrec.ReportedTests{Role: RoleImplementer, Round: 1, Passed: 12, Failed: 1}
	// The implementer reports 12 and 1. The reviewer and then the gate run next.
	// ork counts no Tests line of a reviewer.
	uncounted := strings.Replace(cleanReview, ownerHeading, "Tests: 5 passed, 0 failed\n\n"+ownerHeading, 1)
	for _, tc := range []struct {
		name, review, gate string
		want               runrec.ReportedTests
	}{
		{"no Tests line, then the reliance line", cleanReview, reliance, first},
		{"a Tests line ork does not count", uncounted, reliance, first},
		{"a later counted line wins", cleanReview, counted, runrec.ReportedTests{Role: RoleGate, Round: 1, Passed: 20}},
		{"a counted line beside the reliance line", cleanReview, both, runrec.ReportedTests{Role: RoleGate, Round: 1, Passed: 7}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := newHarness(t)
			h.runner.script = func(req Request, n int) (Result, error) {
				res := defaultResult(req)
				switch req.Role {
				case RoleImplementer:
					res.Report = failing
				case RoleReviewer:
					res.Report = tc.review
				case RoleGate:
					res.Report = tc.gate
				}
				return res, nil
			}
			rec := requireState(t, h.start(), runrec.StateAwaitingApproval)
			if rec.EarlierTests == nil || *rec.EarlierTests != tc.want {
				t.Fatalf("earlier_tests = %+v, want %+v", rec.EarlierTests, tc.want)
			}
		})
	}
	t.Run("a fix round", func(t *testing.T) {
		h := newHarness(t)
		h.runner.script = func(req Request, n int) (Result, error) {
			res := defaultResult(req)
			switch {
			case req.Role == RoleReviewer && req.Round == 1:
				res.Report = findingsReview("1. engine.go:42 drops the error.")
			case req.Role == RoleImplementer && req.Round == 2:
				res.Report = "Diff stat.\n\nTests: 30 passed, 2 failed\n\n## Owner needed\n\nnone\n"
			case req.Role == RoleGate:
				res.Report = reliance
			}
			return res, nil
		}
		rec := requireState(t, h.start(), runrec.StateAwaitingApproval)
		want := runrec.ReportedTests{Role: RoleImplementer, Round: 2, Passed: 30, Failed: 2}
		if rec.EarlierTests == nil || *rec.EarlierTests != want {
			t.Fatalf("earlier_tests = %+v, want %+v", rec.EarlierTests, want)
		}
	})
	// The counts are kept when the same report asks the owner, the case where an
	// answer widens the next round.
	t.Run("a report that asks the owner", func(t *testing.T) {
		h := newHarness(t)
		h.runner.script = func(req Request, n int) (Result, error) {
			res := defaultResult(req)
			if req.Role == RoleImplementer {
				res.Report = strings.Replace(failing, "none", retryQuestion, 1)
			}
			return res, nil
		}
		rec := requireState(t, h.start(), runrec.StatePaused)
		if rec.EarlierTests == nil || *rec.EarlierTests != first {
			t.Fatalf("earlier_tests = %+v, want %+v", rec.EarlierTests, first)
		}
	})
	// The gate's counts are not stored while ork refuses its report for a
	// misnumbered owner finding.
	t.Run("a refused report", func(t *testing.T) {
		h := newHarness(t)
		h.runner.script = func(req Request, n int) (Result, error) {
			res := defaultResult(req)
			switch req.Role {
			case RoleImplementer:
				res.Report = failing
			case RoleGate:
				res.Report = strings.Replace(counted, ownerHeading, misnumbered+"\n\n"+ownerHeading, 1)
			}
			return res, nil
		}
		rec := requireState(t, h.start(), runrec.StatePaused)
		if rec.Pending == nil || rec.Pending.Kind != runrec.PendingShape || rec.Pending.Role != RoleGate {
			t.Fatalf("pending = %+v, want the gate's shape pause", rec.Pending)
		}
		if rec.EarlierTests == nil || *rec.EarlierTests != first {
			t.Fatalf("earlier_tests = %+v, want %+v", rec.EarlierTests, first)
		}
	})
}

// S1858: a record written before the counts were stored adds no section.
//
// ork:passes-on-base
func TestImplementerBriefWithoutStoredTestCountsHasNoSection(t *testing.T) {
	h := newHarness(t)
	var e *Engine
	h.runner.script = func(req Request, n int) (Result, error) {
		res := defaultResult(req)
		if req.Role == RoleReviewer && req.Round == 1 {
			if err := e.run.Update(func(r *runrec.Record) { r.EarlierTests = nil }); err != nil {
				return res, err
			}
			res.Report = findingsReview("1. engine.go:42 drops the error.")
		}
		return res, nil
	}
	e, err := New(context.Background(), h.deps, h.cfg)
	if err != nil {
		t.Fatal(err)
	}
	if err := e.Run(context.Background()); err != nil {
		t.Fatal(err)
	}
	requireState(t, e, runrec.StateAwaitingApproval)
	again := secondImplementerRequest(t, h)
	if body, ok := briefSection(again.Brief, "Earlier-round test counts"); ok {
		t.Errorf("round %d brief has the section: %q", again.Round, body)
	}
}

// S1858 (adj 1155): a later implementer round, resumed or fresh, is told the
// Tests counts an earlier round reported, labelled as earlier-round counts.
func TestImplementerBriefShowsEarlierRoundTestCounts(t *testing.T) {
	const title = "Earlier-round test counts"
	const gateCounts = "VERDICT: FAIL\n\n- engine.go:10 missing nil check\nTests: 20 passed, 3 failed\n\n## Owner needed\n\nnone\n"
	const want = "Round 1 gate reported Tests: 20 passed, 3 failed. These are earlier-round counts, not this round's; use them as the baseline when your sandbox cannot run the tests, and say so in your report."
	// The gate fails round 1, so its counts are the latest ones and the role
	// the section names differs from the role that reads it.
	gateFailsOnce := func(h *harness) {
		h.cfg.Lineup[RoleGate] = []runrec.LineupEntry{{Vendor: "claude", Model: "opus"}}
		h.runner.script = func(req Request, n int) (Result, error) {
			res := defaultResult(req)
			if req.Role == RoleGate && req.Round == 1 {
				res.Report = gateCounts
			}
			return res, nil
		}
	}
	for _, tc := range []struct {
		name, vendor, model, resume string
	}{
		{"resumed", "claude", "sonnet", "sess-implementer"},
		{"fresh", "claude-local", "local", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := newHarness(t)
			gateFailsOnce(h)
			h.cfg.Lineup[RoleImplementer] = []runrec.LineupEntry{{Vendor: tc.vendor, Model: tc.model}}
			requireState(t, h.start(), runrec.StateAwaitingApproval)
			reqs := shapeRequests(h, RoleImplementer)
			if len(reqs) != 2 || reqs[1].Round != 2 || reqs[1].Resume != tc.resume {
				t.Fatalf("implementer requests = %d, want a round 2 with resume %q", len(reqs), tc.resume)
			}
			if body, ok := briefSection(reqs[1].Brief, title); !ok || strings.TrimSpace(body) != want {
				t.Errorf("round 2 section = %q (found %v), want %q", body, ok, want)
			}
			if _, ok := briefSection(reqs[0].Brief, title); ok {
				t.Error("the round 1 implementer brief has the section")
			}
			// The round 2 gate reads the same round and record, and gets none.
			laterOther := false
			for _, req := range h.runner.requests() {
				if req.Role == RoleImplementer {
					continue
				}
				laterOther = laterOther || req.Round == 2
				if _, ok := briefSection(req.Brief, title); ok {
					t.Errorf("the round %d %s brief has the section", req.Round, req.Role)
				}
			}
			if !laterOther {
				t.Error("no round 2 brief for another role ran")
			}
		})
	}
	// A round 1 rerun after an owner answer holds counts from its own first
	// attempt, and still gets no section.
	t.Run("round 1 rerun", func(t *testing.T) {
		h := newHarness(t)
		again := resumeHistoryNamed(t, "answered question").run(t, h)
		if again.Round != 1 {
			t.Fatalf("round = %d, want 1", again.Round)
		}
		if _, ok := briefSection(again.Brief, title); ok {
			t.Errorf("a round 1 implementer brief has the section:\n%s", again.Brief)
		}
	})
}

// resumeHistoryNamed picks one of the resume histories.
func resumeHistoryNamed(t *testing.T, name string) resumeHistory {
	t.Helper()
	for _, hist := range resumeHistories() {
		if hist.name == name {
			return hist
		}
	}
	t.Fatalf("no resume history %q", name)
	return resumeHistory{}
}

func TestHaikuRequestCountsReachTheRoleRecord(t *testing.T) {
	h := newHarness(t)
	h.runner.script = func(req Request, n int) (Result, error) {
		res := defaultResult(req)
		res.HaikuRequests, res.HaikuLongRequests = 3, 1
		return res, nil
	}
	e, err := New(context.Background(), h.deps, h.cfg)
	if err != nil {
		t.Fatal(err)
	}
	if err := e.Run(context.Background()); err != nil {
		t.Fatal(err)
	}
	role := e.Snapshot().Roles[0]
	if role.HaikuRequests != 3 || role.HaikuLongRequests != 1 {
		t.Fatalf("role counts %d/%d, want 3/1", role.HaikuRequests, role.HaikuLongRequests)
	}
	raw, err := json.Marshal(role)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(raw), `"haiku_requests":3`) || !strings.Contains(string(raw), `"haiku_long_requests":1`) {
		t.Fatalf("role JSON %s, want haiku_requests and haiku_long_requests", raw)
	}
}

// S1244: the same histories on a cloud row resume the stored session (adj 26).
//
// ork:passes-on-base
func TestCloudFixRoundStillResumes(t *testing.T) {
	for _, hist := range resumeHistories() {
		t.Run(hist.name, func(t *testing.T) {
			h := newHarness(t)
			again := hist.run(t, h)
			if again.Vendor != "claude" || again.Resume != "sess-implementer" {
				t.Fatalf("second claude implementer: vendor %q resume %q, want sess-implementer", again.Vendor, again.Resume)
			}
		})
	}
}
