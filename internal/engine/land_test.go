// SPDX-License-Identifier: GPL-3.0-or-later

package engine

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/squalor-xyz/ork/internal/registry"
	"github.com/squalor-xyz/ork/internal/runrec"
	"github.com/squalor-xyz/ork/internal/slicercli"
)

// The landing tests run real git in temp repos. The slicer is a shell fake that
// logs its calls, and the git binary the engine gets is a wrapper that logs
// every call, runs the real git, and never pushes: a push is logged and
// answered with success (or failure, when the test asks).

const fakeSlicerScript = `#!/bin/sh
d=$(dirname "$0")
echo "$@" >> "$d/slicer.log"
root=""; prev=""
for a in "$@"; do [ "$prev" = "--root" ] && root="$a"; prev="$a"; done
case "$1" in
config) echo "{\"key\":\"implement_finish\",\"value\":\"$(cat "$d/finish" 2>/dev/null || echo done)\"}";;
show) cat "$d/show.json";;
render)
	if [ -f "$d/render-fails" ]; then rm "$d/render-fails"; echo "render broke" >&2; exit 1; fi
	echo render >> "$root/rendered.txt";;
check) echo '{"ok":true,"stale_render":[],"stale_sync":[],"problems":[],"warnings":[]}';;
land)
	if [ -f "$d/land-writes" ]; then mkdir -p "$root/.slicer"; echo done >> "$root/.slicer/index.json"; fi
	echo '{}';;
relay-run) if [ "$2" = step ]; then echo '{"step":{"id":"9"}}'; else echo '{"run":{"id":"run-1"}}'; fi;;
*) echo '{}';;
esac
`

const fakeGitScript = `#!/bin/sh
d=$(dirname "$0")
echo "$@" >> "$d/git.log"
if [ "$3" = merge ] && [ "$4" = -m ] && [ -f "$d/merge-fails" ]; then echo "merge broke" >&2; exit 1; fi
if [ "$3" = merge ] && [ "$4" = --ff-only ] && [ -f "$d/ff-fails" ]; then rm "$d/ff-fails"; printf 'fatal: one\nfatal: two\n' >&2; exit 1; fi
if [ "$3" = merge ] && [ "$4" = --ff-only ] && [ -f "$d/ff-moves" ]; then rm "$d/ff-moves"; git -C "$2" commit --allow-empty -qm outside || exit 1; fi
if [ "$3" = status ] && [ -f "$d/status-fails" ] && [ "$2" = "$(cat "$d/status-fails")" ]; then echo "status broke" >&2; exit 1; fi
for op in add commit; do
	if [ "$3" = "$op" ] && [ -f "$d/$op-fails" ]; then rm "$d/$op-fails"; echo "$op broke" >&2; exit 1; fi
done
if [ "$3" = fetch ] && [ -f "$d/fetch-fails" ]; then echo "fetch broke" >&2; exit 1; fi
if [ "$3" = push ]; then
	if [ -f "$d/push-fails" ]; then echo "push refused" >&2; exit 1; fi
	if [ -f "$d/push-rejects" ]; then rm "$d/push-rejects"; echo "rejected: fetch first" >&2; exit 1; fi
	exit 0
fi
exec git "$@"
`

type landEnv struct {
	t       *testing.T
	P, W    string
	fakes   string
	store   *runrec.Store
	runner  *fakeRunner
	checks  *fakeChecks
	deps    Deps
	proj    registry.Project
	e       *Engine
	run     *runrec.Run
	seen    []checkSeen
	baseTip string
	// beforeCheck, when set, runs as the re-check starts (it may block).
	beforeCheck func()
}

// checkSeen is what the check command saw when it ran in the worktree.
type checkSeen struct {
	dir       string
	mainTip   string // the base branch's tip at that moment
	hasBase   bool   // the worktree's HEAD already contains the base tip
	treeClean bool
}

func gitRun(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %s: %v\n%s", strings.Join(args, " "), err, out)
	}
	return strings.TrimSpace(string(out))
}

func writeFile(t *testing.T, path, text string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

// replaceFake gives a test its own script in place of a link to a shared one.
// It writes the script to a temp file beside path and renames that over path,
// which replaces the link without writing through it; writing through the link
// would change the shared script for every later test. The lock is held for
// reading while the temp file is open, so no parallel test can fork and hand a
// child the open descriptor, which would make an exec of the script fail with
// text file busy.
func replaceFake(t *testing.T, path, text string) {
	t.Helper()
	syscall.ForkLock.RLock()
	f, err := os.CreateTemp(filepath.Dir(path), ".fake-*")
	if err != nil {
		syscall.ForkLock.RUnlock()
		t.Fatal(err)
	}
	tmp := f.Name()
	_, err = f.WriteString(text)
	if err == nil {
		err = f.Chmod(0o755)
	}
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	syscall.ForkLock.RUnlock()
	if err == nil {
		err = os.Rename(tmp, path)
	}
	if err != nil {
		_ = os.Remove(tmp)
		t.Fatal(err)
	}
}

func newLandEnv(t *testing.T, opts ...func(*registry.Project)) *landEnv {
	t.Helper()
	parallel(t)
	root := t.TempDir()
	P := filepath.Join(root, "ork")
	W := filepath.Join(P, ".worktrees", item)
	if err := os.MkdirAll(P, 0o755); err != nil {
		t.Fatal(err)
	}
	gitRun(t, P, "init", "-q", "-b", "main")
	writeFile(t, filepath.Join(P, ".git", "info", "exclude"), ".worktrees/\n")
	writeFile(t, filepath.Join(P, "shared.txt"), "one\n")
	gitRun(t, P, "add", "-A")
	gitRun(t, P, "commit", "-q", "-m", "init")
	gitRun(t, P, "worktree", "add", "-q", W, "-b", item)
	writeFile(t, filepath.Join(W, "feature.txt"), "the slice\n")

	fakes := filepath.Join(root, "fakes")
	if err := os.MkdirAll(fakes, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"slicer", "gitw"} {
		if err := os.Symlink(sharedFakes[name], filepath.Join(fakes, name)); err != nil {
			t.Fatal(err)
		}
	}
	writeFile(t, filepath.Join(fakes, "show.json"), sliceJSON())

	// The default is off: these tests rest at approval after a fix round and
	// approve by hand. A test of the automatic landing (S331) sets it to nil.
	noAutoLand := false
	proj := registry.Project{Name: "ork", Path: P, CheckCommand: "go test ./...", CheckMinutes: 10, AutoLand: &noAutoLand}
	for _, o := range opts {
		o(&proj)
	}
	clock := &fakeClock{t: time.Date(2026, 10, 26, 12, 0, 0, 0, time.UTC)}
	env := &landEnv{t: t, P: P, W: W, fakes: fakes, proj: proj, runner: &fakeRunner{}, checks: &fakeChecks{}, baseTip: gitRun(t, P, "rev-parse", "main"),
		store: &runrec.Store{Dir: filepath.Join(root, "state", "runs"), Now: clock.Now}}
	env.deps = Deps{
		Runner: env.runner, Slicer: slicercli.Client{Bin: filepath.Join(fakes, "slicer")}, GitBin: filepath.Join(fakes, "gitw"),
		Store: env.store, Proc: &fakeProc{alive: map[int]bool{}}, Now: clock.Now, Sleep: (&fakeSleep{}).Sleep,
		Backoff: []time.Duration{time.Millisecond}, RandHex: func() string { return "a1b2" }, Landings: &Landings{},
		Check: func(ctx context.Context, dir, command string, timeout time.Duration) (CheckOutput, error) {
			if env.beforeCheck != nil {
				env.beforeCheck()
			}
			env.seen = append(env.seen, checkSeen{
				dir:       dir,
				mainTip:   gitRun(t, P, "rev-parse", "main"),
				hasBase:   exec.Command("git", "-C", dir, "merge-base", "--is-ancestor", "main", "HEAD").Run() == nil,
				treeClean: gitRun(t, dir, "status", "--porcelain") == "",
			})
			return env.checks.Run(ctx, dir, command, timeout)
		},
	}
	run, err := env.store.Create(runrec.Record{
		ID: "ork-20261026-120000-a1b2", Project: "ork", Item: item, Worktree: W, Branch: item, RelayRun: "run-1",
		Contract: 7, State: runrec.StateAwaitingApproval, Round: 1,
		Lineup: map[string][]runrec.LineupEntry{
			RoleImplementer: {{Vendor: "claude", Model: "sonnet", Effort: "high"}},
			RoleReviewer:    {{Vendor: "claude", Model: "opus", Effort: "medium"}},
		},
		Card: &runrec.ApprovalCard{Round: 1, Verdict: "PASS", Passed: 12},
	})
	if err != nil {
		t.Fatal(err)
	}
	env.run = run
	env.e = Load(env.deps, proj, run)
	return env
}

// Two landing environments share the fake scripts but keep their own switches
// and logs, so no test depends on another test's files.
func TestLandFakesStayPerTest(t *testing.T) {
	one, two := newLandEnv(t), newLandEnv(t)
	for _, name := range []string{"slicer", "gitw"} {
		a, errA := filepath.EvalSymlinks(filepath.Join(one.fakes, name))
		b, errB := filepath.EvalSymlinks(filepath.Join(two.fakes, name))
		if errA != nil || errB != nil || a != b {
			t.Errorf("%s: the two environments do not share one script: %q (%v) and %q (%v)", name, a, errA, b, errB)
		}
	}
	// A switch in the first environment's directory stops only the first.
	writeFile(t, filepath.Join(one.fakes, "push-fails"), "")
	if out, err := exec.Command(filepath.Join(one.fakes, "gitw"), "-C", one.P, "push").CombinedOutput(); err == nil || !strings.Contains(string(out), "push refused") {
		t.Errorf("first push: %q, %v; want it refused", out, err)
	}
	if out, err := exec.Command(filepath.Join(two.fakes, "gitw"), "-C", two.P, "push").CombinedOutput(); err != nil {
		t.Errorf("second push: %q, %v; want success", out, err)
	}
	// Each call is logged only in its own directory.
	for env, arg := range map[*landEnv]string{one: "first", two: "second"} {
		if err := exec.Command(filepath.Join(env.fakes, "slicer"), "config", arg).Run(); err != nil {
			t.Fatal(err)
		}
	}
	if got := one.log("slicer.log"); len(got) != 1 || got[0] != "config first" {
		t.Errorf("first slicer.log = %q", got)
	}
	if got := two.log("slicer.log"); len(got) != 1 || got[0] != "config second" {
		t.Errorf("second slicer.log = %q", got)
	}
	if got := one.log("git.log"); len(got) != 1 {
		t.Errorf("first git.log = %q", got)
	}
	if got := two.log("git.log"); len(got) != 1 {
		t.Errorf("second git.log = %q", got)
	}
}

// A test that needs its own script replaces its link and leaves the shared
// script, and so every other test's fake, as it was.
// ork:passes-on-base
func TestLandReplacedFakeLeavesTheSharedScript(t *testing.T) {
	one := newLandEnv(t)
	replaceFake(t, filepath.Join(one.fakes, "gitw"), "#!/bin/sh\nexit 42\n")
	if err := exec.Command(filepath.Join(one.fakes, "gitw"), "-C", one.P, "push").Run(); err == nil {
		t.Error("the replaced fake did not run")
	}
	two := newLandEnv(t)
	if out, err := exec.Command(filepath.Join(two.fakes, "gitw"), "-C", two.P, "push").CombinedOutput(); err != nil {
		t.Errorf("another environment's fake changed: %q, %v", out, err)
	}
	if b, err := os.ReadFile(sharedFakes["gitw"]); err != nil || string(b) != fakeGitScript {
		t.Errorf("the shared script changed: %q, %v", b, err)
	}
}

// secondRun adds a run of another slice (S05) in the same project and main
// checkout: its own worktree and branch, its own engine, the same landing lock.
func (env *landEnv) secondRun() *landEnv {
	t := env.t
	t.Helper()
	W2 := filepath.Join(env.P, ".worktrees", "S05")
	gitRun(t, env.P, "worktree", "add", "-q", W2, "-b", "S05")
	writeFile(t, filepath.Join(W2, "feature2.txt"), "the second slice\n")
	two := &landEnv{t: t, P: env.P, W: W2, fakes: env.fakes, store: env.store, runner: &fakeRunner{}, checks: &fakeChecks{}, proj: env.proj, deps: env.deps}
	two.deps.Runner = two.runner
	two.deps.Check = func(ctx context.Context, dir, command string, timeout time.Duration) (CheckOutput, error) {
		two.seen = append(two.seen, checkSeen{
			dir:       dir,
			mainTip:   gitRun(t, env.P, "rev-parse", "main"),
			hasBase:   exec.Command("git", "-C", dir, "merge-base", "--is-ancestor", "main", "HEAD").Run() == nil,
			treeClean: gitRun(t, dir, "status", "--porcelain") == "",
		})
		return two.checks.Run(ctx, dir, command, timeout)
	}
	run, err := env.store.Create(runrec.Record{
		ID: "ork-20261026-120001-c3d4", Project: "ork", Item: "S05", Worktree: W2, Branch: "S05", RelayRun: "run-2",
		Contract: 7, State: runrec.StateAwaitingApproval, Round: 1,
		Lineup: map[string][]runrec.LineupEntry{
			RoleImplementer: {{Vendor: "claude", Model: "sonnet", Effort: "high"}},
			RoleReviewer:    {{Vendor: "claude", Model: "opus", Effort: "medium"}},
		},
		Card: &runrec.ApprovalCard{Round: 1, Verdict: "PASS", Passed: 12},
	})
	if err != nil {
		t.Fatal(err)
	}
	two.run = run
	two.e = Load(two.deps, env.proj, run)
	return two
}

// moveBase commits a new file on the base branch in the main checkout.
func (env *landEnv) moveBase(name, text string) string {
	env.t.Helper()
	writeFile(env.t, filepath.Join(env.P, name), text)
	gitRun(env.t, env.P, "add", "-A")
	gitRun(env.t, env.P, "commit", "-q", "-m", "base moves: "+name)
	return gitRun(env.t, env.P, "rev-parse", "main")
}

func TestLandPausesWhenTheContractProbePrintsAnUnacceptedVersion(t *testing.T) {
	env := newLandEnv(t, func(p *registry.Project) { p.ContractProbe = "probe relay" })
	answer := "Contract: relay v14\n"
	env.e.d.Check = func(context.Context, string, string, time.Duration) (CheckOutput, error) {
		return CheckOutput{OK: true, Output: answer}, nil
	}
	env.approve()
	r := env.run.Snapshot()
	if r.Pending == nil || r.Pending.Kind != runrec.PendingError || r.Pending.State != runrec.StateLand {
		t.Fatalf("pending: %+v", r.Pending)
	}
	for _, part := range []string{"v14", "v12 or v13", "land it after an ork that accepts relay v14"} {
		if !strings.Contains(r.Pending.Reason, part) {
			t.Errorf("reason %q missing %q", r.Pending.Reason, part)
		}
	}
	if indexOf(env.gitCalls(), "P: merge --ff-only") >= 0 {
		t.Error("fast-forwarded refused contract")
	}
	if got := gitRun(t, env.P, "rev-parse", "main"); got != env.baseTip {
		t.Errorf("main moved: %s", got)
	}
	if r.LandFixes != 0 {
		t.Errorf("probe spent %d fix rounds", r.LandFixes)
	}
	answer = "Contract: relay v12\n"
	if err := env.e.Retry(context.Background()); err != nil {
		t.Fatal(err)
	}
	if got := env.run.Snapshot(); got.State != runrec.StateCommitted || got.Pending != nil || got.LandedAt.IsZero() {
		t.Fatalf("retry: %+v", got)
	}
}

func TestLandProceedsWhenTheContractProbePrintsAnAcceptedVersion(t *testing.T) {
	env := newLandEnv(t, func(p *registry.Project) { p.ContractProbe = "probe relay"; p.CheckMinutes = 3 })
	env.moveBase("other.txt", "base moved\n")
	checked := false
	probeReceipt := filepath.Join(env.fakes, "probe-receipt")
	env.e.d.Check = func(ctx context.Context, dir, command string, timeout time.Duration) (CheckOutput, error) {
		if command != "probe relay" {
			checked = true
			return CheckOutput{OK: true}, nil
		}
		writeFile(t, probeReceipt, "Contract: relay v12\n")
		if dir != env.W || timeout != 3*time.Minute || !checked {
			t.Errorf("probe dir=%q timeout=%s after-check=%v", dir, timeout, checked)
		}
		if indexOf(env.gitCalls(), "P: merge --ff-only") >= 0 {
			t.Error("probe ran after fast-forward")
		}
		return CheckOutput{OK: true, Output: "Contract: relay v12\nother text\n"}, nil
	}
	env.approve()
	if b, err := os.ReadFile(probeReceipt); err != nil || string(b) != "Contract: relay v12\n" {
		t.Errorf("probe receipt %q: %v", b, err)
	}
	if got := env.run.Snapshot(); got.State != runrec.StateCommitted || got.LandedAt.IsZero() {
		t.Fatalf("did not land: %+v", got)
	}
}

func TestLandPausesWhenTheContractProbeFails(t *testing.T) {
	for _, tc := range []struct {
		name   string
		out    CheckOutput
		err    error
		reason string
	}{
		{"exit", CheckOutput{Output: "probe broke"}, nil, "probe broke"},
		{"runner", CheckOutput{}, errors.New("cannot start probe"), "cannot start probe"},
		{"timeout", CheckOutput{TimedOut: true}, nil, "timed out"},
		{"missing", CheckOutput{OK: true, Output: "hello\nContract: relay v12\n"}, nil, "not a contract line"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			env := newLandEnv(t, func(p *registry.Project) { p.ContractProbe = "probe relay" })
			env.e.d.Check = func(context.Context, string, string, time.Duration) (CheckOutput, error) { return tc.out, tc.err }
			env.approve()
			r := env.run.Snapshot()
			if r.Pending == nil || r.Pending.Kind != runrec.PendingError || r.Pending.State != runrec.StateLand || !strings.Contains(r.Pending.Reason, tc.reason) {
				t.Fatalf("pending: %+v, want %q", r.Pending, tc.reason)
			}
			if indexOf(env.gitCalls(), "P: merge --ff-only") >= 0 || gitRun(t, env.P, "rev-parse", "main") != env.baseTip {
				t.Error("fast-forwarded failed probe")
			}
		})
	}
}

func TestLandWithoutAContractProbeIsUnchanged(t *testing.T) {
	env := newLandEnv(t)
	env.e.d.Check = func(context.Context, string, string, time.Duration) (CheckOutput, error) {
		t.Fatal("unexpected probe")
		return CheckOutput{}, nil
	}
	env.approve()
	if got := env.run.Snapshot(); got.State != runrec.StateCommitted || got.LandedAt.IsZero() {
		t.Fatalf("did not land: %+v", got)
	}
}

func (env *landEnv) approve() {
	env.t.Helper()
	if err := env.e.Approve(context.Background()); err != nil {
		env.t.Fatalf("Approve: %v", err)
	}
}

// log reads a fake's call log, one call per entry.
func (env *landEnv) log(name string) []string {
	b, _ := os.ReadFile(filepath.Join(env.fakes, name))
	var out []string
	for _, l := range strings.Split(strings.TrimSpace(string(b)), "\n") {
		if l != "" {
			out = append(out, l)
		}
	}
	return out
}

// gitCalls are the calls the engine made to git, with the directories named P
// (the main checkout) and W (the worktree).
func (env *landEnv) gitCalls() []string {
	var out []string
	for _, l := range env.log("git.log") {
		l = strings.Replace(l, "-C "+env.W+" ", "W: ", 1)
		l = strings.Replace(l, "-C "+env.P+" ", "P: ", 1)
		out = append(out, l)
	}
	return out
}

func indexOf(list []string, prefix string) int {
	for i, l := range list {
		if strings.HasPrefix(l, prefix) {
			return i
		}
	}
	return -1
}

// relayEnds counts the calls that ended the ledger run.
func (env *landEnv) relayEnds() int {
	n := 0
	for _, l := range env.log("slicer.log") {
		if strings.HasPrefix(l, "relay-run end ") {
			n++
		}
	}
	return n
}

func (env *landEnv) setCheckOutputs(o ...CheckOutput) { env.checks.outputs = o }

func (env *landEnv) refOK(ref string) bool {
	return exec.Command("git", "-C", env.P, "rev-parse", "--verify", "-q", ref).Run() == nil
}

func TestLandMergesBaseWhenMoved(t *testing.T) {
	env := newLandEnv(t)
	moved := env.moveBase("base.txt", "from main\n")
	env.approve()
	rec := requireState(t, env.e, runrec.StateCommitted)

	// The base branch took the slice by a fast-forward over the merge.
	if got := gitRun(t, env.P, "rev-parse", "main"); got == moved {
		t.Fatalf("main did not move: %s", got)
	}
	if got := gitRun(t, env.P, "rev-list", "--merges", "--count", "main"); got != "1" {
		t.Errorf("%s merge commits on main, want the one that took the base branch in", got)
	}
	if exec.Command("git", "-C", env.P, "merge-base", "--is-ancestor", moved, "main").Run() != nil {
		t.Errorf("main lacks the base branch's commit %s", moved)
	}
	if got := gitRun(t, env.P, "show", "main:base.txt"); got != "from main" {
		t.Errorf("base.txt on main: %q", got)
	}
	if got := gitRun(t, env.P, "show", "main:feature.txt"); got != "the slice" {
		t.Errorf("feature.txt on main: %q", got)
	}
	// slicer render ran once in the worktree inside the merge, and its output is
	// in the merge commit: no separate render commit (S1647).
	if got := gitRun(t, env.P, "show", "main:rendered.txt"); got != "render" {
		t.Errorf("rendered.txt on main: %q", got)
	}
	if msg := gitRun(t, env.P, "log", "-1", "--format=%s", "main"); msg != "Merge main into "+item {
		t.Errorf("tip commit: %q", msg)
	}
	for _, s := range strings.Split(gitRun(t, env.P, "log", "--format=%s", "main"), "\n") {
		if strings.HasPrefix(s, "Render after merging") {
			t.Errorf("render commit on main: %q", s)
		}
	}
	// The re-check ran once, in the worktree, on the merged and rendered tree,
	// while the base branch had not moved yet.
	if len(env.seen) != 1 {
		t.Fatalf("%d checks, want 1: %+v", len(env.seen), env.seen)
	}
	if s := env.seen[0]; s.dir != env.W || !s.hasBase || !s.treeClean || s.mainTip != moved {
		t.Errorf("check saw %+v (base tip %s)", s, moved)
	}
	slicer := env.log("slicer.log")
	render := indexOf(slicer, "render --json --root "+env.W)
	check := indexOf(slicer[max(render, 0):], "check --json --root "+env.W)
	land := indexOf(slicer, "land "+item)
	if render < 0 || check < 0 || land < render+check {
		t.Errorf("slicer calls out of order: %q", slicer)
	}
	if want := "land " + item + " --branch " + item + " --note Landed " + item + " --json --root " + env.P; land < 0 || slicer[land] != want {
		t.Errorf("land call %q, want %q", slicer[max(land, 0):], want)
	}
	calls := env.gitCalls()
	ff := indexOf(calls, "P: merge --ff-only "+item)
	if mergeIn := indexOf(calls, "W: merge -m "); mergeIn < 0 || ff < mergeIn {
		t.Errorf("git calls out of order: %q", calls)
	}
	if rec.Commit == nil || rec.Commit.Title != gitTitle {
		t.Errorf("commit: %+v", rec.Commit)
	}
}

func TestLandSkipsTheMergeAndRecheckWhenTheBaseDidNotMove(t *testing.T) {
	env := newLandEnv(t)
	env.approve()
	requireState(t, env.e, runrec.StateCommitted)
	if len(env.seen) != 0 {
		t.Errorf("the check command ran %d times after approval, want 0", len(env.seen))
	}
	for _, l := range env.gitCalls() {
		if strings.HasPrefix(l, "W: merge -m ") {
			t.Errorf("merge call %q although the base did not move", l)
		}
	}
	if indexOf(env.log("slicer.log"), "render ") >= 0 {
		t.Errorf("slicer render ran although the base did not move")
	}
	if gitRun(t, env.P, "log", "-1", "--format=%s", "main") != gitTitle {
		t.Errorf("main tip is not the slice's commit")
	}
}

func TestLandStopsOnRedRecheck(t *testing.T) {
	env := newLandEnv(t)
	env.moveBase("base.txt", "from main\n")
	env.runner.script = func(req Request, n int) (Result, error) {
		if req.Role == RoleImplementer && strings.Contains(req.Brief, "## Landing blocked") {
			env.moveBase("later.txt", "main moves again\n") // so the second landing merges again
		}
		return Result{}, nil
	}
	// calls 0 and 1: the re-check after the merge is red, and so is its rerun;
	// call 2: the checks after the fix round are green; calls 3 and 4: the
	// second landing's re-check and its rerun are red.
	red := CheckOutput{Output: "FAIL TestGolden sidebar\n"}
	env.setCheckOutputs(red, red, CheckOutput{OK: true, Output: "ok\n"}, red, red)

	env.approve()
	if indexOf(env.gitCalls(), "W: worktree add --detach") >= 0 {
		t.Error("base checkout for green slicer check")
	}
	// A red re-check gets one implementer fix round, the check, the gate, and
	// back to awaiting approval. Nothing reached main.
	rec := requireState(t, env.e, runrec.StateAwaitingApproval)
	if rec.LandFixes != 1 {
		t.Errorf("land fixes %d, want 1", rec.LandFixes)
	}
	if rec.LandRecheck {
		t.Errorf("the re-check marker stays set although the landing went to the fix round")
	}
	if env.refOK("main") && exec.Command("git", "-C", env.P, "merge-base", "--is-ancestor", item, "main").Run() == nil {
		t.Errorf("the slice branch reached main although the re-check was red")
	}
	if i := indexOf(env.gitCalls(), "P: merge --ff-only"); i >= 0 {
		t.Errorf("ff-merge before the fix round: %q", env.gitCalls())
	}
	var fix *Request
	for _, r := range env.runner.requests() {
		if strings.Contains(r.Brief, "## Landing blocked") {
			fix = &r
		}
	}
	if fix == nil || fix.Role != RoleImplementer {
		t.Fatalf("no implementer fix round with the landing brief: %v", env.runner.roles())
	}
	if !strings.Contains(fix.Brief, "FAIL TestGolden sidebar") {
		t.Errorf("the fix brief lacks the red output:\n%s", fix.Brief)
	}

	// The second landing is red again: stopped in Needs you, worktree kept.
	env.approve()
	rec = requireState(t, env.e, runrec.StateStopped)
	if rec.Reason != "land blocked: checks red after merging main; ork retry "+rec.ID+" re-lands with one more fix round" {
		t.Errorf("reason %q", rec.Reason)
	}
	if indexOf(env.gitCalls(), "P: merge --ff-only") >= 0 {
		t.Errorf("ff-merge although the re-check stayed red: %q", env.gitCalls())
	}
	if exec.Command("git", "-C", env.P, "merge-base", "--is-ancestor", item, "main").Run() == nil {
		t.Errorf("the slice branch reached main")
	}
	if _, err := os.Stat(env.W); err != nil {
		t.Errorf("the worktree is gone: %v", err)
	}
	if !env.refOK(item) {
		t.Errorf("the branch is gone")
	}
	if indexOf(env.log("slicer.log"), "land ") >= 0 {
		t.Errorf("slicer land ran although the landing was blocked")
	}
	// The finish step ended the ledger run once; the fix round and the stop
	// that follow do not end it again.
	if n := env.relayEnds(); n != 1 {
		t.Errorf("%d relay-run end calls, want 1", n)
	}
	// The re-check has its own log, apart from the checks of the rounds.
	if _, err := os.Stat(filepath.Join(env.store.RunDir(rec.ID), "land-checks-1.log")); err != nil {
		t.Errorf("no log of the re-check: %v", err)
	}
}

func TestLandPushesOnlyWhenSet(t *testing.T) {
	for _, tc := range []struct {
		name string
		push bool
	}{{"off by default", false}, {"on", true}} {
		t.Run(tc.name, func(t *testing.T) {
			env := newLandEnv(t, func(p *registry.Project) { p.Push = tc.push })
			env.approve()
			requireState(t, env.e, runrec.StateCommitted)
			calls := env.gitCalls()
			push := indexOf(calls, "P: push")
			if !tc.push {
				if push >= 0 {
					t.Errorf("pushed although the setting is off: %q", calls)
				}
				return
			}
			// One push, in the main checkout, after the fast-forward and before the cleanup.
			if push < 0 {
				t.Fatalf("no push: %q", calls)
			}
			if calls[push] != "P: push" {
				t.Errorf("push call %q", calls[push])
			}
			ff := indexOf(calls, "P: merge --ff-only "+item)
			rm := indexOf(calls, "P: worktree remove")
			if !(ff >= 0 && ff < push && push < rm) {
				t.Errorf("order: ff %d, push %d, remove %d in %q", ff, push, rm, calls)
			}
		})
	}
}

func TestLandPausesWhenThePushFails(t *testing.T) {
	env := newLandEnv(t, func(p *registry.Project) { p.Push = true })
	writeFile(t, filepath.Join(env.fakes, "push-fails"), "")
	env.approve()
	rec := requireState(t, env.e, runrec.StatePaused)
	if rec.Pending == nil || rec.Pending.State != runrec.StateLand || !strings.Contains(rec.Reason, "git push") {
		t.Errorf("pending %+v, reason %q", rec.Pending, rec.Reason)
	}
	// The branch is on main already; the worktree stays until the push is done.
	if gitRun(t, env.P, "rev-parse", "main") != gitRun(t, env.P, "rev-parse", item) {
		t.Errorf("main is not the slice branch")
	}
	if _, err := os.Stat(env.W); err != nil {
		t.Errorf("worktree removed before the push worked: %v", err)
	}
	if err := os.Remove(filepath.Join(env.fakes, "push-fails")); err != nil {
		t.Fatal(err)
	}
	if err := env.e.Retry(context.Background()); err != nil {
		t.Fatal(err)
	}
	requireState(t, env.e, runrec.StateCommitted)
	if _, err := os.Stat(env.W); !os.IsNotExist(err) {
		t.Errorf("worktree kept after a landing that pushed: %v", err)
	}
}

func TestLandCleansUpAfterConfirm(t *testing.T) {
	env := newLandEnv(t)
	// Before the approval nothing is removed and nothing is merged.
	if _, err := os.Stat(env.W); err != nil {
		t.Fatal(err)
	}
	if len(env.log("git.log")) != 0 {
		t.Fatalf("git calls before the approval: %q", env.log("git.log"))
	}
	env.approve()
	requireState(t, env.e, runrec.StateCommitted)

	calls := env.gitCalls()
	rm := indexOf(calls, "P: worktree remove "+env.W)
	del := indexOf(calls, "P: branch -d "+item)
	ff := indexOf(calls, "P: merge --ff-only "+item)
	if !(ff >= 0 && ff < rm && rm < del) {
		t.Fatalf("want ff-merge, worktree remove, branch -d in order: %q", calls)
	}
	for _, c := range calls {
		fields := strings.Fields(c)
		for _, f := range fields {
			if f == "-D" || f == "--force" || f == "-f" || f == "--delete" {
				t.Errorf("forced or unconfirmed removal %q", c)
			}
		}
	}
	if _, err := os.Stat(env.W); !os.IsNotExist(err) {
		t.Errorf("worktree still there: %v", err)
	}
	if env.refOK("refs/heads/" + item) {
		t.Errorf("branch %s still there", item)
	}
	// The cleanup is a git write ork made: it is in writes[].
	var seen []string
	for _, w := range env.e.Snapshot().Writes {
		if w.Tool == "git" {
			seen = append(seen, strings.Join(w.Argv, " "))
		}
	}
	for _, want := range []string{"worktree remove " + env.W, "branch -d " + item, "merge --ff-only " + item} {
		found := false
		for _, s := range seen {
			found = found || s == want
		}
		if !found {
			t.Errorf("writes[] lacks git %q: %q", want, seen)
		}
	}
}

func TestLandKeepsTheRunCommittedWhenTheCleanupFails(t *testing.T) {
	env := newLandEnv(t)
	gitRun(t, env.P, "worktree", "lock", env.W) // git worktree remove refuses a locked worktree
	env.approve()
	rec := requireState(t, env.e, runrec.StateCommitted)
	if !strings.Contains(rec.Reason, "cleanup") {
		t.Errorf("reason %q does not name the cleanup", rec.Reason)
	}
	if gitRun(t, env.P, "rev-parse", "main") != gitRun(t, env.P, "rev-parse", item) {
		t.Errorf("main is not the slice branch")
	}
	if !env.refOK("refs/heads/" + item) {
		t.Errorf("branch deleted although the worktree stayed")
	}
}

func TestLandConflictRunsOneFixRoundThenReturnsToApproval(t *testing.T) {
	env := newLandEnv(t)
	env.moveBase("base.txt", "from main\n")
	// calls 0 and 1: the re-check after the merge is red, and so is its rerun;
	// call 2: the checks after the fix round are green.
	env.setCheckOutputs(CheckOutput{Output: "FAIL TestGolden sidebar\n"}, CheckOutput{Output: "FAIL TestGolden sidebar\n"}, CheckOutput{OK: true, Output: "ok\n"})
	var brief string
	env.runner.script = func(req Request, n int) (Result, error) {
		if req.Role == RoleImplementer && strings.Contains(req.Brief, "## Landing blocked") {
			brief = req.Brief
			// ork merged and committed already: no merge is open in the tree
			if got := gitRun(t, req.Worktree, "diff", "--name-only", "--diff-filter=U"); got != "" {
				t.Errorf("unmerged files at the start of the fix round: %q", got)
			}
			// the role edits and does not commit; ork commits at the approval
			writeFile(t, filepath.Join(req.Worktree, "shared.txt"), "resolved\n")
		}
		return Result{}, nil
	}
	env.approve()
	rec := requireState(t, env.e, runrec.StateAwaitingApproval)
	if rec.LandFixes != 1 {
		t.Errorf("land fixes %d, want 1", rec.LandFixes)
	}
	for _, want := range []string{"## Landing blocked", "checks red after merging main", "FAIL TestGolden sidebar"} {
		if !strings.Contains(brief, want) {
			t.Errorf("fix brief lacks %q:\n%s", want, brief)
		}
	}
	for _, l := range env.gitCalls() {
		if strings.Contains(l, "--abort") || strings.Contains(l, "reset") {
			t.Errorf("ork undid the merge by hand: %q", l)
		}
	}
	if exec.Command("git", "-C", env.P, "merge-base", "--is-ancestor", item, "main").Run() == nil {
		t.Fatalf("the slice reached main before the second approval")
	}
	// The check ran after the fix round (call 0: the checks state). The
	// approval lands: the base did not move again, so no merge is repeated.
	env.approve()
	requireState(t, env.e, runrec.StateCommitted)
	if got := gitRun(t, env.P, "show", "main:shared.txt"); got != "resolved" {
		t.Errorf("shared.txt on main: %q", got)
	}
	if got := gitRun(t, env.P, "show", "main:feature.txt"); got != "the slice" {
		t.Errorf("feature.txt on main: %q", got)
	}
	if n := env.relayEnds(); n != 1 {
		t.Errorf("%d relay-run end calls over two finish steps, want 1", n)
	}
	if got := len(env.runner.requests()); got < 3 {
		t.Errorf("%d role requests", got)
	}
}

// The finish step ends the ledger run. A landing fix round starts after that:
// its rounds run without ledger steps (relay-run would refuse them with
// run_ended), and the engine run record keeps the rounds (S153).
func TestLandFixRoundRecordsNoLedgerStepsAfterTheRunEnded(t *testing.T) {
	env := newLandEnv(t)
	env.moveBase("base.txt", "from main\n")
	env.setCheckOutputs(CheckOutput{Output: "FAIL TestGolden sidebar\n"}, CheckOutput{Output: "FAIL TestGolden sidebar\n"}, CheckOutput{OK: true, Output: "ok\n"})
	env.runner.script = func(req Request, n int) (Result, error) {
		if req.Role == RoleImplementer && strings.Contains(req.Brief, "## Landing blocked") {
			writeFile(t, filepath.Join(req.Worktree, "shared.txt"), "resolved\n")
		}
		return Result{}, nil
	}
	env.approve()
	requireState(t, env.e, runrec.StateAwaitingApproval)
	env.approve()
	rec := requireState(t, env.e, runrec.StateCommitted)
	calls := env.log("slicer.log")
	end := indexOf(calls, "relay-run end ")
	if end < 0 {
		t.Fatalf("the ledger run was never ended: %q", calls)
	}
	for _, l := range calls[end+1:] {
		if strings.HasPrefix(l, "relay-run step ") {
			t.Errorf("a ledger step after the run ended: %q", l)
		}
	}
	// The ledger steps before the end are still recorded.
	if indexOf(calls[:end], "relay-run step ") < 0 {
		t.Errorf("no ledger steps before the run ended: %q", calls[:end])
	}
	// The fix round and the second finish step ran and stay in the run record,
	// without a ledger step id.
	var withStep, withoutStep, fixRound int
	for _, r := range rec.Roles {
		if r.Step != "" {
			withStep++
		} else {
			withoutStep++
		}
		if r.Role == RoleImplementer && r.Round > 0 {
			fixRound++
		}
	}
	if withStep == 0 || withoutStep < 2 || fixRound < 3 {
		t.Errorf("roles in the record: %d with a step, %d without, %d implementer rounds: %+v", withStep, withoutStep, fixRound, rec.Roles)
	}
}

func TestLandConflictTwiceStopsAndKeepsTheWorktree(t *testing.T) {
	env := newLandEnv(t)
	env.moveBase("base.txt", "from main\n")
	red := CheckOutput{Output: "FAIL TestGolden sidebar\n"}
	// red twice after the merge (the rerun too); green after the fix round; red twice again at the second landing
	env.setCheckOutputs(red, red, CheckOutput{OK: true, Output: "ok\n"}, red, red)
	env.runner.script = func(req Request, n int) (Result, error) {
		if req.Role == RoleImplementer && strings.Contains(req.Brief, "## Landing blocked") {
			writeFile(t, filepath.Join(req.Worktree, "shared.txt"), "resolved\n")
			env.moveBase("later.txt", "main moves again\n") // so the second landing merges again
		}
		return Result{}, nil
	}
	env.approve()
	requireState(t, env.e, runrec.StateAwaitingApproval)
	env.approve()
	rec := requireState(t, env.e, runrec.StateStopped)
	if rec.Reason != "land blocked: checks red after merging main; ork retry "+rec.ID+" re-lands with one more fix round" {
		t.Errorf("reason %q", rec.Reason)
	}
	if _, err := os.Stat(env.W); err != nil {
		t.Errorf("the worktree is gone: %v", err)
	}
	if !env.refOK("refs/heads/" + item) {
		t.Errorf("branch gone")
	}
	if indexOf(env.gitCalls(), "P: merge --ff-only") >= 0 || indexOf(env.log("slicer.log"), "land ") >= 0 {
		t.Errorf("landed although the conflict stayed")
	}
	if rec.LandFixes != 1 {
		t.Errorf("land fixes %d, want 1", rec.LandFixes)
	}
	if n := env.relayEnds(); n != 1 {
		t.Errorf("%d relay-run end calls, want 1", n)
	}
}

func TestLandRunsSlicerLandAndCommitsTheTrackingOnTheBase(t *testing.T) {
	env := newLandEnv(t)
	writeFile(t, filepath.Join(env.fakes, "finish"), "handoff")
	writeFile(t, filepath.Join(env.fakes, "land-writes"), "")
	env.approve()
	requireState(t, env.e, runrec.StateCommitted)
	// slicer land marked the item done in the main checkout; ork commits that.
	if got := gitRun(t, env.P, "status", "--porcelain"); got != "" {
		t.Errorf("main checkout left dirty: %q", got)
	}
	if got := gitRun(t, env.P, "log", "-1", "--format=%s", "main"); got != item+" done" {
		t.Errorf("main tip %q, want %q", got, item+" done")
	}
	if got := gitRun(t, env.P, "show", "main:.slicer/index.json"); got != "done" {
		t.Errorf("tracking on main: %q", got)
	}
}

func TestLandPausesWhenTheFastForwardFails(t *testing.T) {
	env := newLandEnv(t)
	// An untracked file in the main checkout that the slice also adds: git
	// would refuse to overwrite it, so the landing stops before the merge
	// (S254) and names it.
	writeFile(t, filepath.Join(env.P, "feature.txt"), "mine\n")
	env.approve()
	rec := requireState(t, env.e, runrec.StatePaused)
	if want := dirtyStop(env.P, "feature.txt"); rec.Pending == nil || rec.Pending.State != runrec.StateLand || rec.Reason != want {
		t.Errorf("pending %+v, reason %q, want %q", rec.Pending, rec.Reason, want)
	}
	if i := indexOf(env.gitCalls(), "P: merge --ff-only"); i >= 0 {
		t.Errorf("the fast-forward ran: %q", env.gitCalls())
	}
	if _, err := os.Stat(env.W); err != nil {
		t.Errorf("worktree removed: %v", err)
	}
	if indexOf(env.log("slicer.log"), "land ") >= 0 {
		t.Errorf("slicer land ran before the merge")
	}
	if err := os.Remove(filepath.Join(env.P, "feature.txt")); err != nil {
		t.Fatal(err)
	}
	if err := env.e.Retry(context.Background()); err != nil {
		t.Fatal(err)
	}
	requireState(t, env.e, runrec.StateCommitted)
}

// A landing that stopped between the merge of the base branch and a green
// re-check must not fast-forward an unchecked tree when it is retried (the
// merge commit is in the branch, so "the base is in" no longer proves a check).
func TestLandRetryAfterAPauseStillRechecksTheMergedTree(t *testing.T) {
	env := newLandEnv(t)
	moved := env.moveBase("base.txt", "from main\n")
	writeFile(t, filepath.Join(env.fakes, "render-fails"), "")
	env.approve()
	rec := requireState(t, env.e, runrec.StatePaused)
	if rec.Pending == nil || rec.Pending.State != runrec.StateLand || !strings.Contains(rec.Reason, "slicer render") {
		t.Fatalf("pending %+v, reason %q", rec.Pending, rec.Reason)
	}
	if indexOf(env.gitCalls(), "P: merge --ff-only") >= 0 || len(env.seen) != 0 {
		t.Fatalf("landed or checked before the render worked: %q", env.gitCalls())
	}
	if err := env.e.Retry(context.Background()); err != nil {
		t.Fatal(err)
	}
	requireState(t, env.e, runrec.StateCommitted)
	if len(env.seen) != 1 {
		t.Fatalf("%d checks after the retry, want 1: %+v", len(env.seen), env.seen)
	}
	if s := env.seen[0]; s.dir != env.W || !s.hasBase || !s.treeClean || s.mainTip != moved {
		t.Errorf("the check saw %+v before the fast-forward (base tip %s)", s, moved)
	}
	if got := gitRun(t, env.P, "show", "main:rendered.txt"); got != "render" {
		t.Errorf("rendered.txt on main: %q", got)
	}
}

// A red re-check is not left pending: after the fix round the next landing,
// with the base unmoved, does not check again, and the marker is gone.
func TestLandRecheckMarkerClearsAfterAGreenCheck(t *testing.T) {
	env := newLandEnv(t)
	env.moveBase("base.txt", "from main\n")
	env.approve()
	rec := requireState(t, env.e, runrec.StateCommitted)
	if rec.LandRecheck {
		t.Errorf("the re-check marker is still set after a landing")
	}
}

// The commit of the tracking change on the base branch takes only .slicer: a
// file the owner staged in the main checkout stays staged and out of it.
func TestLandTrackingCommitLeavesTheOwnersStagedFilesAlone(t *testing.T) {
	env := newLandEnv(t)
	writeFile(t, filepath.Join(env.fakes, "finish"), "handoff")
	writeFile(t, filepath.Join(env.fakes, "land-writes"), "")
	writeFile(t, filepath.Join(env.P, "notes.txt"), "owner work in progress\n")
	gitRun(t, env.P, "add", "notes.txt")
	env.approve()
	requireState(t, env.e, runrec.StateCommitted)
	if got := gitRun(t, env.P, "log", "-1", "--format=%s", "main"); got != item+" done" {
		t.Fatalf("main tip %q", got)
	}
	if files := gitRun(t, env.P, "show", "--name-only", "--format=", "main"); files != ".slicer/index.json" {
		t.Errorf("the done commit holds %q, want only .slicer/index.json", files)
	}
	if got := gitRun(t, env.P, "diff", "--cached", "--name-only"); got != "notes.txt" {
		t.Errorf("staged after landing: %q, want the owner's notes.txt", got)
	}
}

// A crash between setting the re-check marker and the merge leaves the marker
// set with the base not merged. The retry must still merge, then render and
// re-check (the marker is set before the merge, so it never lags the merge).
func TestLandMarkerSetButMergeNotDoneStillMerges(t *testing.T) {
	env := newLandEnv(t)
	moved := env.moveBase("base.txt", "from main\n")
	if err := env.run.Update(func(r *runrec.Record) { r.LandRecheck = true }); err != nil {
		t.Fatal(err)
	}
	env.approve()
	requireState(t, env.e, runrec.StateCommitted)
	if got := gitRun(t, env.P, "rev-list", "--merges", "--count", "main"); got != "1" {
		t.Errorf("%s merge commits on main, want the merge of the base branch", got)
	}
	if len(env.seen) != 1 {
		t.Fatalf("%d checks, want 1: %+v", len(env.seen), env.seen)
	}
	if s := env.seen[0]; !s.hasBase || !s.treeClean || s.mainTip != moved {
		t.Errorf("the check saw %+v (base tip %s)", s, moved)
	}
	if got := gitRun(t, env.P, "show", "main:base.txt"); got != "from main" {
		t.Errorf("base.txt on main: %q", got)
	}
}

// The marker is set before the merge: a merge that fails for a reason other
// than a conflict leaves it set, so the retry resumes in the same place and
// still merges.
func TestLandSetsTheMarkerBeforeTheMerge(t *testing.T) {
	env := newLandEnv(t)
	moved := env.moveBase("base.txt", "from main\n")
	writeFile(t, filepath.Join(env.fakes, "merge-fails"), "")
	env.approve()
	rec := requireState(t, env.e, runrec.StatePaused)
	if !rec.LandRecheck || !strings.Contains(rec.Reason, "git merge main") {
		t.Fatalf("marker %v, reason %q", rec.LandRecheck, rec.Reason)
	}
	if err := os.Remove(filepath.Join(env.fakes, "merge-fails")); err != nil {
		t.Fatal(err)
	}
	if err := env.e.Retry(context.Background()); err != nil {
		t.Fatal(err)
	}
	rec = requireState(t, env.e, runrec.StateCommitted)
	if rec.LandRecheck {
		t.Errorf("marker still set after the landing")
	}
	if len(env.seen) != 1 || !env.seen[0].hasBase || env.seen[0].mainTip != moved {
		t.Errorf("re-check after the retried merge: %+v", env.seen)
	}
	if got := gitRun(t, env.P, "rev-list", "--merges", "--count", "main"); got != "1" {
		t.Errorf("%s merge commits on main", got)
	}
}

// Landings of one project go one at a time; the next waits for the lock and
// merges the base branch the first landing moved.
func TestLandingsOfOneProjectGoOneAtATime(t *testing.T) {
	one := newLandEnv(t)
	moved := one.moveBase("base.txt", "from main\n")
	two := one.secondRun()

	entered, release := make(chan struct{}), make(chan struct{})
	one.beforeCheck = func() { close(entered); <-release }
	done := make(chan error, 2)
	go func() { done <- one.e.Approve(context.Background()) }()
	select {
	case <-entered:
	case <-time.After(30 * time.Second):
		t.Fatal("the first landing never reached its re-check")
	}
	go func() { done <- two.e.Approve(context.Background()) }()
	deadline := time.Now().Add(30 * time.Second)
	for one.deps.Landings.waiters(one.P) != 1 {
		if time.Now().After(deadline) {
			t.Fatal("the second landing is not waiting for the lock")
		}
		time.Sleep(5 * time.Millisecond)
	}
	if len(two.seen) != 0 || exec.Command("git", "-C", one.P, "merge-base", "--is-ancestor", "S05", "main").Run() == nil {
		t.Fatalf("the second landing ran beside the first: %+v", two.seen)
	}
	close(release)
	for i := 0; i < 2; i++ {
		if err := <-done; err != nil {
			t.Fatal(err)
		}
	}
	requireState(t, one.e, runrec.StateCommitted)
	requireState(t, two.e, runrec.StateCommitted)
	for _, f := range []string{"feature.txt", "feature2.txt", "base.txt"} {
		if _, err := os.Stat(filepath.Join(one.P, f)); err != nil {
			t.Errorf("%s is not on main: %v", f, err)
		}
	}
	if len(two.seen) != 1 || !two.seen[0].hasBase || two.seen[0].mainTip == moved {
		t.Errorf("the second landing did not merge the base the first one moved: %+v", two.seen)
	}
	if got := gitRun(t, one.P, "status", "--porcelain"); got != "" {
		t.Errorf("main checkout dirty: %q", got)
	}
}

// A landing that waits for the project's slot reports the wait while it waits
// (S784); a landing that finds the slot free never does.
func TestLandingWaitingForTheSlotIsReported(t *testing.T) {
	one := newLandEnv(t)
	one.moveBase("base.txt", "from main\n")
	two := one.secondRun()

	// The slot is free: the landing runs its re-check and reports no wait.
	reported, checks := false, 0
	one.beforeCheck = func() {
		checks++
		if one.e.WaitsForLanding() {
			reported = true
		}
	}
	one.approve()
	requireState(t, one.e, runrec.StateCommitted)
	if checks == 0 {
		t.Fatal("the landing ran no re-check, so the free slot was not observed")
	}
	if reported || one.e.WaitsForLanding() {
		t.Errorf("a landing that found the slot free reported a wait (during %v, after %v)", reported, one.e.WaitsForLanding())
	}

	// The slot is taken: the landing waits and reports it, still in state land.
	holder, err := one.deps.Landings.Acquire(context.Background(), one.P)
	if err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() { done <- two.e.Approve(context.Background()) }()
	deadline := time.Now().Add(30 * time.Second)
	for !two.e.WaitsForLanding() {
		if time.Now().After(deadline) {
			t.Fatal("the landing never reported that it waits for the slot")
		}
		time.Sleep(5 * time.Millisecond)
	}
	if rec := two.e.Snapshot(); rec.State != runrec.StateLand || len(two.seen) != 0 {
		t.Errorf("the waiting landing is %q with %d checks", rec.State, len(two.seen))
	}
	if one.e.WaitsForLanding() {
		t.Error("the engine of the first landing reports the wait of the second")
	}
	holder()
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	requireState(t, two.e, runrec.StateCommitted)
	if two.e.WaitsForLanding() {
		t.Error("the landing still reports a wait after it landed")
	}
}

// AcquireWait calls back once, only when the slot is busy, and says so (S784).
func TestLandingsAcquireWaitCallsBackOnlyWhenBusy(t *testing.T) {
	var l Landings
	calls := 0
	release, waited, err := l.AcquireWait(context.Background(), "p", func() { calls++ })
	if err != nil || waited || calls != 0 {
		t.Fatalf("a free slot: waited %v, %d calls, err %v", waited, calls, err)
	}
	type result struct {
		waited bool
		err    error
	}
	done := make(chan result, 1)
	called := make(chan struct{})
	go func() {
		rel, waited, err := l.AcquireWait(context.Background(), "p", func() { calls++; close(called) })
		if rel != nil {
			rel()
		}
		done <- result{waited, err}
	}()
	select {
	case <-called:
	case <-time.After(30 * time.Second):
		t.Fatal("a busy slot never called back")
	}
	release()
	if r := <-done; !r.waited || r.err != nil || calls != 1 {
		t.Fatalf("a busy slot: waited %v, %d calls, err %v", r.waited, calls, r.err)
	}
}

// A landing leaves the time it landed in the run record, apart from the
// outcome of its cleanup.
func TestLandRecordsWhenTheRunLanded(t *testing.T) {
	env := newLandEnv(t)
	env.approve()
	rec := requireState(t, env.e, runrec.StateCommitted)
	if rec.LandedAt.IsZero() || rec.Reason != "" {
		t.Errorf("landed at %v, reason %q", rec.LandedAt, rec.Reason)
	}
	// A landing whose cleanup failed is landed too, with the reason kept.
	bad := newLandEnv(t)
	gitRun(t, bad.P, "worktree", "lock", bad.W)
	bad.approve()
	rec = requireState(t, bad.e, runrec.StateCommitted)
	if rec.LandedAt.IsZero() || !strings.Contains(rec.Reason, "cleanup failed") {
		t.Errorf("landed at %v, reason %q", rec.LandedAt, rec.Reason)
	}
}

// A run that stopped before it landed has no landing time.
func TestAStoppedLandingIsNotLanded(t *testing.T) {
	env := newLandEnv(t)
	env.moveBase("base.txt", "from main\n")
	env.setCheckOutputs(CheckOutput{Output: "FAIL\n"})
	env.runner.script = func(req Request, n int) (Result, error) { return Result{}, nil }
	env.setCheckOutputs(CheckOutput{Output: "FAIL\n"}, CheckOutput{Output: "FAIL\n"}, CheckOutput{OK: true}, CheckOutput{Output: "FAIL\n"}, CheckOutput{Output: "FAIL\n"})
	env.approve()
	rec := env.e.Snapshot()
	if !rec.LandedAt.IsZero() {
		t.Errorf("landed at %v although the landing was blocked", rec.LandedAt)
	}
}

// A landing that waits for the project's lock gives up when its context ends:
// nobody waits any more, the slot goes to the next landing, and the cancelled
// run can land later from where it stopped.
func TestLandingWaitingForTheLockGivesUpOnCancel(t *testing.T) {
	one := newLandEnv(t)
	one.moveBase("base.txt", "from main\n")
	two := one.secondRun()
	entered, release := make(chan struct{}), make(chan struct{})
	one.beforeCheck = func() { close(entered); <-release }
	oneDone := make(chan error, 1)
	go func() { oneDone <- one.e.Approve(context.Background()) }()
	<-entered

	ctx, cancel := context.WithCancel(context.Background())
	twoDone := make(chan error, 1)
	go func() { twoDone <- two.e.Approve(ctx) }()
	deadline := time.Now().Add(30 * time.Second)
	for one.deps.Landings.waiters(one.P) != 1 {
		if time.Now().After(deadline) {
			t.Fatal("the second landing is not waiting for the lock")
		}
		time.Sleep(5 * time.Millisecond)
	}
	cancel()
	if err := <-twoDone; !errors.Is(err, context.Canceled) {
		t.Fatalf("the waiting landing returned %v, want the cancellation", err)
	}
	if n := one.deps.Landings.waiters(one.P); n != 0 {
		t.Errorf("%d landings still wait after the cancel", n)
	}
	if two.e.WaitsForLanding() {
		t.Error("the cancelled landing still reports a wait (S784)")
	}
	if rec := two.e.Snapshot(); rec.State != runrec.StateLand || len(two.seen) != 0 {
		t.Errorf("the cancelled landing is %q with %d checks", rec.State, len(two.seen))
	}

	close(release)
	if err := <-oneDone; err != nil {
		t.Fatal(err)
	}
	// The slot is free: the cancelled run lands now.
	if err := two.e.Run(context.Background()); err != nil {
		t.Fatal(err)
	}
	requireState(t, one.e, runrec.StateCommitted)
	requireState(t, two.e, runrec.StateCommitted)
	if _, err := os.Stat(filepath.Join(one.P, "feature2.txt")); err != nil {
		t.Errorf("the second slice did not land: %v", err)
	}
}

// A landing fix round returns the slice to awaiting approval, and the second
// approval must not write the human-checks note again (S148).
func TestSecondApprovalAfterALandingFixRoundRecordsTheChecksOnce(t *testing.T) {
	env := newLandEnv(t)
	writeFile(t, filepath.Join(env.fakes, "show.json"), humanSlice(checkOne))
	if err := env.run.Update(func(r *runrec.Record) {
		r.Card.HumanChecks = []runrec.HumanCheck{{Text: checkOne, State: runrec.CheckTicked}}
	}); err != nil {
		t.Fatal(err)
	}
	env.moveBase("base.txt", "from main\n")
	// calls 0 and 1: the re-check after the merge is red, and so is its rerun;
	// call 2: the checks after the fix round are green.
	env.setCheckOutputs(CheckOutput{Output: "FAIL TestGolden sidebar\n"}, CheckOutput{Output: "FAIL TestGolden sidebar\n"}, CheckOutput{OK: true, Output: "ok\n"})

	env.approve()
	rec := requireState(t, env.e, runrec.StateAwaitingApproval)
	if rec.LandFixes != 1 {
		t.Fatalf("land fixes %d, want 1", rec.LandFixes)
	}
	if rec.Card == nil || len(rec.Card.HumanChecks) != 1 || rec.Card.HumanChecks[0].State != runrec.CheckTicked {
		t.Fatalf("the mark did not carry over the fix round: %+v", rec.Card)
	}
	env.approve()
	requireState(t, env.e, runrec.StateCommitted)

	notes := 0
	for _, l := range env.log("slicer.log") {
		if strings.HasPrefix(l, "note ") {
			notes++
		}
	}
	if notes != 1 {
		t.Errorf("%d human-checks notes after two approvals, want 1:\n%s", notes, strings.Join(env.log("slicer.log"), "\n"))
	}
}

// S239: the landing re-check is run again once, and a red one's brief shows
// the failing tests.

func TestLandRecheckRunsTheFullCommand(t *testing.T) {
	env := newLandEnv(t, func(p *registry.Project) { p.CheckCommand, p.RoundCheckCommand = "full", "fast" })
	env.moveBase("base.txt", "from main\n")
	env.approve()
	rec := requireState(t, env.e, runrec.StateCommitted)
	if len(env.checks.calls) != 1 || !strings.HasSuffix(env.checks.calls[0], "|full") {
		t.Errorf("the re-check ran %v, want the full command once and never fast", env.checks.calls)
	}
	if last := rec.Checks[len(rec.Checks)-1]; last.Command != "full" || last.Log != "land-checks-1.log" {
		t.Errorf("the re-check row: %+v", last)
	}
	b, err := os.ReadFile(filepath.Join(env.store.RunDir(rec.ID), "land-checks-1.log"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(string(b), "$ full\n") {
		t.Errorf("the re-check log starts %.40q", b)
	}
}

func TestLandRecheckIsRunAgainOnceToo(t *testing.T) {
	env := newLandEnv(t)
	env.moveBase("base.txt", "from main\n")
	env.setCheckOutputs(CheckOutput{Output: "first re-check failed\n"}, CheckOutput{OK: true, Output: "second re-check passed\n"})
	env.approve()
	rec := requireState(t, env.e, runrec.StateCommitted)
	if rec.LandFixes != 0 {
		t.Errorf("land fixes %d: the rerun passed, so the landing is not blocked", rec.LandFixes)
	}
	if len(env.checks.calls) != 2 {
		t.Errorf("the re-check ran %d times, want 2: %v", len(env.checks.calls), env.checks.calls)
	}
	b, err := os.ReadFile(filepath.Join(env.store.RunDir(rec.ID), "land-checks-1.log"))
	if err != nil {
		t.Fatal(err)
	}
	log := string(b)
	first, second := strings.Index(log, "first re-check failed"), strings.Index(log, "second re-check passed")
	if first < 0 || second < first || !strings.Contains(log, "(run again once: the first run failed)") {
		t.Errorf("the log holds both outputs in order with a rerun heading:\n%s", log)
	}
	if last := rec.Checks[len(rec.Checks)-1]; !last.OK || last.Attempts != 2 || !last.Flaky {
		t.Errorf("checks: %+v", rec.Checks)
	}
}

func TestLandRedRecheckBriefHasTheFailureExcerpt(t *testing.T) {
	env := newLandEnv(t)
	env.moveBase("base.txt", "from main\n")
	long := "--- FAIL: TestGolden (0.02s)\n    golden_test.go:44: sidebar differs\n" + filler(60000)
	env.setCheckOutputs(CheckOutput{Output: long}, CheckOutput{Output: long}, CheckOutput{OK: true, Output: "ok\n"})
	var brief string
	env.runner.script = func(req Request, n int) (Result, error) {
		if req.Role == RoleImplementer && strings.Contains(req.Brief, "## Landing blocked") {
			brief = req.Brief
		}
		return Result{}, nil
	}
	env.approve()
	requireState(t, env.e, runrec.StateAwaitingApproval)
	list, tailAt := strings.Index(brief, "The failing tests and assertion lines"), strings.Index(brief, "The end of the output:")
	if list < 0 || tailAt < list {
		t.Fatalf("the landing brief has the excerpt ahead of the tail:\n%.2000s", brief)
	}
	for _, want := range []string{"--- FAIL: TestGolden (0.02s)", "golden_test.go:44: sidebar differs"} {
		if !strings.Contains(brief[list:tailAt], want) {
			t.Errorf("the excerpt lacks %q", want)
		}
	}
	if !strings.Contains(brief, "failed in both runs") || !strings.Contains(brief, "checks red after merging main") {
		t.Errorf("brief:\n%.2000s", brief)
	}
}

// S778: the Landing blocked brief of a red project check names the files the
// slice changes and says what to do with a failure outside them.

func TestLandBlockedBriefNamesTheFilesTheSliceChanges(t *testing.T) {
	env := newLandEnv(t)
	env.moveBase("base.txt", "from main\n")
	red := "--- FAIL: TestFriction (0.01s)\n    friction_test.go:9: boom\n"
	env.setCheckOutputs(CheckOutput{Output: red}, CheckOutput{Output: red}, CheckOutput{OK: true, Output: "ok\n"})
	var brief string
	env.runner.script = func(req Request, n int) (Result, error) {
		if req.Role == RoleImplementer && strings.Contains(req.Brief, "## Landing blocked") {
			brief = req.Brief
		}
		return Result{}, nil
	}
	env.approve()
	rec := requireState(t, env.e, runrec.StateAwaitingApproval)
	b, err := os.ReadFile(filepath.Join(env.store.RunDir(rec.ID), "land-1.md"))
	if err != nil {
		t.Fatal(err)
	}
	for name, text := range map[string]string{"brief": brief, "land-1.md": string(b)} {
		for _, want := range []string{
			"The slice changes ",
			" (git diff against the merge base): ",
			"`feature.txt`",
			"A failing test in a package none of these files reach, directly or by import, is outside the diff.",
			"If such a test passes when you run it alone, change nothing for it and say in your report what you saw.",
			"--- FAIL: TestFriction (0.01s)",
			"friction_test.go:9: boom",
		} {
			if !strings.Contains(text, want) {
				t.Errorf("%s lacks %q:\n%.2000s", name, want, text)
			}
		}
	}
	if !strings.Contains(brief, "failed in both runs") {
		t.Errorf("the brief lost the failed-in-both-runs text:\n%.4000s", brief[strings.Index(brief, "## Landing blocked"):])
	}
	if note := strings.Index(brief, "The slice changes"); note < 0 || note > strings.Index(brief, "--- FAIL: TestFriction") {
		t.Errorf("the files note does not come before the check output")
	}
}

func TestLandBlockedSlicesChecksBriefHasNoFilesNote(t *testing.T) {
	env := newLandEnv(t)
	env.moveBase("base.txt", "from main\n")
	writeFile(t, filepath.Join(env.fakes, "show.json"), `{"id":"S04","title":"Engine","status":"started","slice":{"id":"S04","title":"Engine","size":"M","sections":[`+
		`{"heading":"Why","body":"Because."},{"heading":"Check","body":"- `+"`false`"+`"},`+
		`{"heading":"Git","body":"One commit: \"`+gitTitle+`\"."}]}}`)
	env.setCheckOutputs(CheckOutput{OK: true, Output: "ok\n"})
	var brief string
	env.runner.script = func(req Request, n int) (Result, error) {
		if req.Role == RoleImplementer && strings.Contains(req.Brief, "## Landing blocked") {
			brief = req.Brief
		}
		return Result{}, nil
	}
	env.approve()
	rec := env.e.Snapshot()
	if !strings.Contains(brief, "slice checks red after merging main") {
		t.Fatalf("state %q: no slice-checks landing brief:\n%.2000s", rec.State, brief)
	}
	for _, not := range []string{"The slice changes", "feature.txt", "outside the diff"} {
		if strings.Contains(brief, not) {
			t.Errorf("the slice-checks brief holds %q:\n%.2000s", not, brief)
		}
	}
}

func TestLandBlockedSlicesChecksBriefLeadsWithFailingTests(t *testing.T) {
	env := newLandEnv(t)
	env.moveBase("fail.txt", "--- FAIL: TestRow (0.01s)\n    row_test.go:9: boom\n")
	env.moveBase("base.txt", "from main\n")
	writeFile(t, filepath.Join(env.fakes, "show.json"), `{"id":"S04","title":"Engine","status":"started","slice":{"id":"S04","title":"Engine","size":"M","sections":[`+
		`{"heading":"Why","body":"Because."},{"heading":"Check","body":"- `+"`cat fail.txt absent.txt`"+`"},`+
		`{"heading":"Git","body":"One commit: \"`+gitTitle+`\"."}]}}`)
	env.setCheckOutputs(CheckOutput{OK: true, Output: "ok\n"})
	var brief string
	env.runner.script = func(req Request, n int) (Result, error) {
		if req.Role == RoleImplementer && strings.Contains(req.Brief, "## Landing blocked") {
			brief = req.Brief
		}
		return Result{}, nil
	}
	env.approve()
	rec := env.e.Snapshot()
	if !strings.Contains(brief, "slice checks red after merging main") {
		t.Fatalf("state %q: no slice-checks landing brief:\n%.2000s", rec.State, brief)
	}
	if !strings.Contains(brief, "cat fail.txt absent.txt") {
		t.Errorf("the brief names the row command:\n%.2000s", brief)
	}
	head := strings.Index(brief, "The failing tests and assertion lines, cut to fit:")
	fail := strings.Index(brief, "--- FAIL: TestRow")
	end := strings.Index(brief, "The end of the output:")
	if head < 0 || fail < head || fail > end || end < 0 {
		t.Errorf("failing lines before the end of the output (head=%d fail=%d end=%d):\n%.2000s", head, fail, end, brief)
	}
}

func TestChangedFilesNote(t *testing.T) {
	if got := changedFilesNote(nil); got != "" {
		t.Errorf("no paths: %q, want an empty string", got)
	}
	three := changedFilesNote([]string{"a.go", "b/c.go", "d.md"})
	for _, want := range []string{"The slice changes 3 files", "`a.go`, `b/c.go`, `d.md`"} {
		if !strings.Contains(three, want) {
			t.Errorf("3 paths lack %q: %s", want, three)
		}
	}
	if strings.Contains(three, "and ") && strings.Contains(three, " more") {
		t.Errorf("3 paths name a rest: %s", three)
	}
	var paths []string
	for i := 1; i <= 35; i++ {
		paths = append(paths, fmt.Sprintf("f%02d.go", i))
	}
	got := changedFilesNote(paths)
	var named []string
	for _, p := range paths[:30] {
		named = append(named, "`"+p+"`")
	}
	if want := "The slice changes 35 files (git diff against the merge base): " + strings.Join(named, ", ") + ", and 5 more."; !strings.Contains(got, want) {
		t.Errorf("35 paths: want %q in\n%s", want, got)
	}
	if strings.Contains(got, "f31.go") {
		t.Errorf("35 paths name a 31st file: %s", got)
	}
}

// S377: a commit that lands on the base after the merge-in (the tree is clean,
// so the dirty-tracking check does not see it) is merged in once more, and
// the landing fast-forwards.
func TestLandRemergesWhenBaseMovesBeforeFastForward(t *testing.T) {
	env := newLandEnv(t)
	env.moveBase("base.txt", "from main\n")
	var moved string
	n := 0
	env.beforeCheck = func() {
		n++
		if n == 1 {
			moved = env.moveBase("later.txt", "during the landing\n")
		}
	}
	env.approve()
	rec := env.e.Snapshot()
	if rec.State != runrec.StateCommitted {
		t.Errorf("state %q, reason %q", rec.State, rec.Reason)
	}
	if got := gitRun(t, env.P, "show", "main:later.txt"); got != "during the landing" {
		t.Errorf("later.txt on main: %q", got)
	}
	if got := gitRun(t, env.P, "show", "main:feature.txt"); got != "the slice" {
		t.Errorf("feature.txt on main: %q", got)
	}
	if got := gitRun(t, env.P, "rev-list", "--merges", "--count", "main"); got != "2" {
		t.Errorf("%s merge commits on main, want the base move and the commit during the landing", got)
	}
	if len(env.seen) != 2 || !env.seen[1].hasBase || env.seen[1].mainTip != moved {
		t.Errorf("re-checks %+v, want a second one that contains %s", env.seen, moved)
	}
}

// S377, the S206 order: the retry commits a dirty log on main while the
// conflict's merge is still open, so that commit is not in the settlement.
// The landing merges main in again and fast-forwards.
func TestLandAfterConflictRetryCommitsTrackingThenMerges(t *testing.T) {
	env := newLandEnv(t)
	writeFile(t, filepath.Join(env.P, ".slicer", "log.jsonl"), "a\n")
	writeFile(t, filepath.Join(env.P, ".slicer", ".gitattributes"), "log.jsonl merge=union\n")
	gitRun(t, env.P, "add", "-A")
	gitRun(t, env.P, "commit", "-q", "-m", "tracking base")
	gitRun(t, env.W, "merge", "--ff-only", "main")
	appendLine(t, filepath.Join(env.W, ".slicer", "log.jsonl"), "branch\n")
	writeFile(t, filepath.Join(env.W, "shared.txt"), "branch\n")
	env.moveBase("shared.txt", "base\n")
	env.approve()
	requireConflictPause(t, env)
	appendLine(t, filepath.Join(env.P, ".slicer", "log.jsonl"), "owner\n")
	writeFile(t, filepath.Join(env.W, "shared.txt"), "resolved\n")
	if err := env.e.Retry(context.Background()); err != nil {
		t.Fatal(err)
	}
	rec := env.e.Snapshot()
	if rec.State != runrec.StateCommitted {
		t.Errorf("state %q, reason %q", rec.State, rec.Reason)
	}
	commits := trackingCommits(t, env)
	if len(commits) != 1 {
		t.Fatalf("%d tracking commits, want 1", len(commits))
	}
	log := gitRun(t, env.P, "show", "main:.slicer/log.jsonl")
	if strings.Count(log, "owner") != 1 || strings.Count(log, "branch") != 1 {
		t.Errorf("log.jsonl on main: %q, want owner and branch once each", log)
	}
	if got := gitRun(t, env.P, "show", "main:shared.txt"); got != "resolved" {
		t.Errorf("shared.txt on main: %q", got)
	}
	if got := gitRun(t, env.P, "rev-list", "--merges", "--count", "main"); got != "2" {
		t.Errorf("%s merge commits on main, want the settled conflict and the merge after the tracking commit", got)
	}
	if len(env.seen) != 2 || env.seen[0].hasBase || env.seen[0].mainTip != commits[0] || !env.seen[1].hasBase || env.seen[1].mainTip != commits[0] {
		t.Errorf("re-checks %+v, want the settlement to miss %s and the next merge to contain it", env.seen, commits[0])
	}
}

// S377: a base that moves after every merge-in is merged once more, then the
// fast-forward pauses with the same one-line reason as any other failed
// fast-forward.
func TestLandPausesWhenBaseKeepsMoving(t *testing.T) {
	env := newLandEnv(t)
	env.moveBase("base.txt", "from main\n")
	texts := []string{"one\n", "two\n", "three\n", "four\n"}
	n := 0
	env.beforeCheck = func() {
		env.moveBase("later.txt", texts[n%len(texts)])
		n++
	}
	env.approve()
	rec := requireState(t, env.e, runrec.StatePaused)
	if len(env.seen) != 4 {
		t.Errorf("%d re-checks, want 4", len(env.seen))
	}
	if strings.Contains(rec.Reason, "\n") || !strings.HasPrefix(rec.Reason, "git merge --ff-only "+item+": ") || !strings.Contains(rec.Reason, "fatal: Not possible to fast-forward, aborting.") {
		t.Errorf("reason %q", rec.Reason)
	}
	if indexOf(env.gitCalls(), "P: merge --ff-only "+item) < 0 {
		t.Errorf("the fast-forward did not run: %q", env.gitCalls())
	}
	if indexOf(env.log("slicer.log"), "land ") >= 0 {
		t.Errorf("slicer land ran")
	}
	if got := gitRun(t, env.P, "rev-list", "--merges", "--count", item); got != "4" {
		t.Errorf("%s merge commits on %s, want 4", got, item)
	}
}

func TestLandRetriesTheFastForwardOnceWhenMainMoved(t *testing.T) {
	env := newLandEnv(t)
	writeFile(t, filepath.Join(env.fakes, "ff-moves"), "")
	env.approve()
	requireState(t, env.e, runrec.StateCommitted)
	if got := gitRun(t, env.P, "log", "--format=%s", "main"); !strings.Contains(got, "outside") {
		t.Errorf("main lacks outside commit: %s", got)
	}
	if got := gitRun(t, env.P, "show", "main:feature.txt"); got != "the slice" {
		t.Errorf("slice output %q", got)
	}
	if got := gitRun(t, env.P, "rev-list", "--merges", "--count", "main"); got != "1" {
		t.Errorf("merge count %s, want 1", got)
	}
	if len(env.seen) != 1 {
		t.Fatalf("%d re-checks, want 1", len(env.seen))
	}
	if !env.seen[0].hasBase || gitRun(t, env.P, "show", "-s", "--format=%s", env.seen[0].mainTip) != "outside" {
		t.Errorf("re-check missed outside commit: %+v", env.seen[0])
	}
}

func TestLandWaitsForTheMainLock(t *testing.T) {
	env := newLandEnv(t)
	two := env.secondRun()
	two.e.d.Landings = &Landings{}
	checked := make(chan struct{}, 1)
	check := two.e.d.Check
	two.e.d.Check = func(ctx context.Context, dir, command string, timeout time.Duration) (CheckOutput, error) {
		checked <- struct{}{}
		return check(ctx, dir, command, timeout)
	}
	env.moveBase("base.txt", "moved\n")
	tip := gitRun(t, env.P, "rev-parse", "main")
	release, err := lockMainFile(context.Background(), filepath.Join(env.P, ".git", "ork-main.lock"))
	if err != nil {
		t.Fatal(err)
	}
	defer release()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	done := make(chan error, 1)
	go func() { done <- two.e.Approve(ctx) }()
	select {
	case err := <-done:
		t.Fatalf("landing returned while lock held: %v", err)
	case <-time.After(200 * time.Millisecond):
	}
	select {
	case <-checked:
		t.Error("re-check ran while main lock held")
	default:
	}
	if got := gitRun(t, env.P, "rev-parse", "main"); got != tip {
		t.Errorf("main moved while locked: %s", got)
	}
	release()
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	requireState(t, two.e, runrec.StateCommitted)
	if len(two.seen) != 1 {
		t.Errorf("%d re-checks, want 1 after release", len(two.seen))
	}
}

// setOrigin makes a bare repository beside the main checkout its remote
// origin and pushes main to it. track also sets origin/main as main's upstream.
func (env *landEnv) setOrigin(track bool) {
	env.t.Helper()
	gitRun(env.t, filepath.Dir(env.P), "init", "--bare", "-q", "-b", "main", env.originPath())
	gitRun(env.t, env.P, "remote", "add", "origin", env.originPath())
	push := []string{"push", "-q"}
	if track {
		push = append(push, "-u")
	}
	gitRun(env.t, env.P, append(push, "origin", "main")...)
}

// originMoves commits a file on origin's main from a second clone, so origin
// holds a commit the base does not.
func (env *landEnv) originMoves(name, text string) {
	env.t.Helper()
	clone := filepath.Join(filepath.Dir(env.P), "second")
	gitRun(env.t, filepath.Dir(env.P), "clone", "-q", env.originPath(), clone)
	writeFile(env.t, filepath.Join(clone, name), text)
	gitRun(env.t, clone, "add", "-A")
	gitRun(env.t, clone, "commit", "-q", "-m", "origin moves: "+name)
	gitRun(env.t, clone, "push", "-q", "origin", "main")
}

// withOrigin makes origin the upstream of main, moves origin's main with a
// commit of its own, and has the landing's first push refused once, as a push
// is when origin moved.
func (env *landEnv) withOrigin(name, text string) {
	env.t.Helper()
	env.setOrigin(true)
	env.originMoves(name, text)
	writeFile(env.t, filepath.Join(env.fakes, "push-rejects"), "")
}

func (env *landEnv) originPath() string { return filepath.Join(filepath.Dir(env.P), "origin.git") }

// originTip is the tip of origin's main, read from the bare repository.
func (env *landEnv) originTip() string {
	return gitRun(env.t, env.originPath(), "rev-parse", "main")
}

// mainHas reports whether ref is an ancestor of the base branch in the main checkout.
func (env *landEnv) mainHas(ref string) bool {
	return exec.Command("git", "-C", env.P, "merge-base", "--is-ancestor", ref, "main").Run() == nil
}

// indexesOf lists the positions of the calls that start with prefix.
func indexesOf(list []string, prefix string) []int {
	var out []int
	for i, l := range list {
		if strings.HasPrefix(l, prefix) {
			out = append(out, i)
		}
	}
	return out
}

// onOriginConflict approves a landing whose push is refused because origin's
// main adds feature.txt with other text, so merging origin stops on that file.
func onOriginConflict(t *testing.T) *landEnv {
	env := newLandEnv(t, func(p *registry.Project) { p.Push = true })
	env.withOrigin("feature.txt", "other text\n")
	env.approve()
	return env
}

func TestLandMergesOriginAndPushesAgainAfterARejectedPush(t *testing.T) {
	env := newLandEnv(t, func(p *registry.Project) { p.Push = true })
	env.withOrigin("unrelated.txt", "from origin\n")
	origin := env.originTip()
	var onOrigin []bool
	check := env.e.d.Check
	env.e.d.Check = func(ctx context.Context, dir, command string, timeout time.Duration) (CheckOutput, error) {
		onOrigin = append(onOrigin, exec.Command("git", "-C", dir, "merge-base", "--is-ancestor", origin, "HEAD").Run() == nil)
		return check(ctx, dir, command, timeout)
	}
	env.approve()
	rec := requireState(t, env.e, runrec.StateCommitted)
	if got := gitRun(t, env.P, "show", "main:feature.txt"); got != "the slice" {
		t.Errorf("feature.txt on main: %q", got)
	}
	if got := gitRun(t, env.P, "show", "main:unrelated.txt"); got != "from origin" {
		t.Errorf("unrelated.txt on main: %q", got)
	}
	if !env.mainHas(origin) {
		t.Errorf("main lacks origin's commit %s", origin)
	}
	calls := env.gitCalls()
	pushes, fetch := indexesOf(calls, "P: push"), indexOf(calls, "P: fetch")
	if len(pushes) != 2 || fetch < pushes[0] || fetch > pushes[1] {
		t.Errorf("pushes at %v, fetch at %d: want a fetch between two pushes: %q", pushes, fetch, calls)
	}
	if len(env.seen) != 1 || len(onOrigin) != 1 || !onOrigin[0] {
		t.Errorf("re-checks %+v, on origin %v: want one re-check of a tree that holds origin's commit", env.seen, onOrigin)
	}
	slicer := env.log("slicer.log")
	if indexOf(slicer, "render --json --root "+env.W) < 0 {
		t.Errorf("slicer render did not run in the worktree: %q", slicer)
	}
	if n := len(indexesOf(slicer, "land ")); n != 1 {
		t.Errorf("slicer land ran %d times, want 1", n)
	}
	if _, err := os.Stat(env.W); !os.IsNotExist(err) {
		t.Errorf("worktree kept after the landing: %v", err)
	}
	if env.refOK("refs/heads/" + item) {
		t.Errorf("branch %s kept after the landing", item)
	}
	if rec.LandUpstream != "" {
		t.Errorf("land_upstream %q after the landing", rec.LandUpstream)
	}
}

func TestLandPausesWhenMergingOriginConflicts(t *testing.T) {
	env := onOriginConflict(t)
	origin := env.originTip()
	rec := requireState(t, env.e, runrec.StatePaused)
	if rec.Pending == nil || rec.Pending.State != runrec.StateLand || !strings.Contains(rec.Reason, "feature.txt") {
		t.Errorf("pending %+v, reason %q", rec.Pending, rec.Reason)
	}
	if n := len(indexesOf(env.gitCalls(), "P: push")); n != 1 {
		t.Errorf("%d pushes, want 1", n)
	}
	if env.mainHas(origin) {
		t.Errorf("main has origin's commit %s although the merge stopped", origin)
	}
	if _, err := os.Stat(env.W); err != nil {
		t.Errorf("worktree gone while the merge is open: %v", err)
	}
	writeFile(t, filepath.Join(env.W, "feature.txt"), "resolved\n")
	if err := env.e.Retry(context.Background()); err != nil {
		t.Fatal(err)
	}
	requireState(t, env.e, runrec.StateCommitted)
	if !env.mainHas(origin) {
		t.Errorf("main lacks origin's commit %s after the retry", origin)
	}
	if n := len(indexesOf(env.log("slicer.log"), "land ")); n != 1 {
		t.Errorf("slicer land ran %d times, want 1", n)
	}
}

func TestLandPausesWhenTheRecheckAfterMergingOriginIsRed(t *testing.T) {
	env := newLandEnv(t, func(p *registry.Project) { p.Push = true })
	env.withOrigin("unrelated.txt", "from origin\n")
	origin := env.originTip()
	red := CheckOutput{Output: "FAIL TestGolden sidebar\n"}
	env.setCheckOutputs(red, red) // the re-check after the merge, and its rerun
	env.approve()
	rec := requireState(t, env.e, runrec.StatePaused)
	if rec.Pending == nil || rec.Pending.State != runrec.StateLand {
		t.Errorf("pending %+v", rec.Pending)
	}
	if !strings.Contains(rec.Reason, "checks red after merging origin/main") || !strings.Contains(rec.Reason, env.W) {
		t.Errorf("reason %q", rec.Reason)
	}
	if rec.LandFixes != 0 {
		t.Errorf("land fixes %d, want 0: a red re-check after origin's merge is not a fix round", rec.LandFixes)
	}
	if !rec.LandRecheck {
		t.Errorf("the re-check marker is clear although the re-check is red")
	}
	for _, r := range env.runner.requests() {
		if r.Role == RoleImplementer && strings.Contains(r.Brief, "## Landing blocked") {
			t.Errorf("an implementer fix round ran for the red re-check")
		}
	}
	if n := len(indexesOf(env.gitCalls(), "P: push")); n != 1 {
		t.Errorf("%d pushes, want 1", n)
	}
	if env.mainHas(origin) {
		t.Errorf("main has origin's commit %s although the re-check is red", origin)
	}
	// A retry whose re-check is red again still names origin's merge: the
	// merge is already in the slice branch and must not be redone as main's.
	env.setCheckOutputs(red, red)
	if err := env.e.Retry(context.Background()); err != nil {
		t.Fatal(err)
	}
	rec = requireState(t, env.e, runrec.StatePaused)
	if !strings.Contains(rec.Reason, "checks red after merging origin/main") {
		t.Errorf("reason after a second red re-check %q, want it to name origin/main", rec.Reason)
	}
	env.setCheckOutputs(CheckOutput{OK: true, Output: "ok\n"})
	if err := env.e.Retry(context.Background()); err != nil {
		t.Fatal(err)
	}
	requireState(t, env.e, runrec.StateCommitted)
	if !env.mainHas(origin) {
		t.Errorf("main lacks origin's commit %s after the retry", origin)
	}
}

func TestLandPausesWhenTheFetchOnRetryFails(t *testing.T) {
	env := onOriginConflict(t)
	origin := env.originTip()
	writeFile(t, filepath.Join(env.fakes, "fetch-fails"), "")
	if err := env.e.Retry(context.Background()); err != nil {
		t.Fatal(err)
	}
	rec := requireState(t, env.e, runrec.StatePaused)
	if !strings.Contains(rec.Reason, "git fetch") {
		t.Errorf("reason %q, want git fetch", rec.Reason)
	}
	if rec.LandUpstream != "origin/main" {
		t.Errorf("land_upstream %q, want origin/main kept for the next retry", rec.LandUpstream)
	}
	if err := os.Remove(filepath.Join(env.fakes, "fetch-fails")); err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(env.W, "feature.txt"), "resolved\n")
	if err := env.e.Retry(context.Background()); err != nil {
		t.Fatal(err)
	}
	requireState(t, env.e, runrec.StateCommitted)
	if !env.mainHas(origin) {
		t.Errorf("main lacks origin's commit %s after the retry", origin)
	}
}

func TestLandPausesWhenThePushAfterTheMergeFails(t *testing.T) {
	env := newLandEnv(t, func(p *registry.Project) { p.Push = true })
	env.withOrigin("unrelated.txt", "from origin\n")
	origin := env.originTip()
	// The refused push is spent by the time the re-check runs; the push after the
	// merge is refused by push-fails.
	env.beforeCheck = func() { writeFile(env.t, filepath.Join(env.fakes, "push-fails"), "") }
	env.approve()
	rec := requireState(t, env.e, runrec.StatePaused)
	if rec.Pending == nil || rec.Pending.State != runrec.StateLand || !strings.Contains(rec.Reason, "git push") {
		t.Errorf("pending %+v, reason %q", rec.Pending, rec.Reason)
	}
	if rec.LandUpstream != "origin/main" {
		t.Errorf("land_upstream %q, want origin/main", rec.LandUpstream)
	}
	if n := len(indexesOf(env.gitCalls(), "P: push")); n != 2 {
		t.Errorf("%d pushes, want 2", n)
	}
	if !env.mainHas(origin) {
		t.Errorf("main lacks origin's commit %s: the fast-forward did not run", origin)
	}
	if _, err := os.Stat(env.W); err != nil {
		t.Errorf("worktree gone before the push worked: %v", err)
	}
	env.beforeCheck = nil
	if err := os.Remove(filepath.Join(env.fakes, "push-fails")); err != nil {
		t.Fatal(err)
	}
	if err := env.e.Retry(context.Background()); err != nil {
		t.Fatal(err)
	}
	requireState(t, env.e, runrec.StateCommitted)
	if n := len(indexesOf(env.log("slicer.log"), "land ")); n != 1 {
		t.Errorf("slicer land ran %d times, want 1", n)
	}
}

// A push refused for another reason, with no upstream or with an upstream that
// the base already holds, still pauses with git push and changes nothing else.
// ork:passes-on-base
func TestLandPausesWhenAPushIsRefusedWithoutANewUpstream(t *testing.T) {
	for _, tc := range []struct {
		name  string
		track bool
	}{{"no upstream", false}, {"upstream already on the base", true}} {
		t.Run(tc.name, func(t *testing.T) {
			env := newLandEnv(t, func(p *registry.Project) { p.Push = true })
			env.setOrigin(tc.track)
			writeFile(t, filepath.Join(env.fakes, "push-fails"), "")
			env.approve()
			rec := requireState(t, env.e, runrec.StatePaused)
			if rec.Pending == nil || rec.Pending.State != runrec.StateLand || !strings.Contains(rec.Reason, "git push") {
				t.Errorf("pending %+v, reason %q", rec.Pending, rec.Reason)
			}
			if rec.LandUpstream != "" {
				t.Errorf("land_upstream %q, want none", rec.LandUpstream)
			}
			if n := len(indexesOf(env.gitCalls(), "P: push")); n != 1 {
				t.Errorf("%d pushes, want 1", n)
			}
			if _, err := os.Stat(env.W); err != nil {
				t.Errorf("worktree gone: %v", err)
			}
		})
	}
}

func TestLandWaitingForTheMainLockGivesUpOnCancel(t *testing.T) {
	env := newLandEnv(t)
	env.moveBase("base.txt", "moved\n")
	release, err := lockMainFile(context.Background(), filepath.Join(env.P, ".git", "ork-main.lock"))
	if err != nil {
		t.Fatal(err)
	}
	defer release()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	done := make(chan error, 1)
	finished := make(chan struct{})
	go func() {
		defer close(finished)
		done <- env.e.Approve(ctx)
	}()
	defer func() {
		cancel()
		<-finished
	}()
	// Approve finishes and commits before landing. Start the lock-wait
	// interval only once that work is complete, even on a busy machine.
	for env.e.Snapshot().State != runrec.StateLand {
		select {
		case err := <-done:
			t.Fatalf("Approve returned before landing: %v", err)
		case <-ctx.Done():
			t.Fatal("Approve did not reach landing before the deadline")
		case <-time.After(5 * time.Millisecond):
		}
	}
	time.Sleep(200 * time.Millisecond)
	cancel()
	if err := <-done; !errors.Is(err, context.Canceled) {
		t.Fatalf("Approve: %v, want context.Canceled", err)
	}
	requireState(t, env.e, runrec.StateLand)
	if len(env.seen) != 0 {
		t.Errorf("%d checks while locked", len(env.seen))
	}
	release()
	if err := env.e.land(context.Background()); err != nil {
		t.Fatal(err)
	}
	requireState(t, env.e, runrec.StateCommitted)
}
