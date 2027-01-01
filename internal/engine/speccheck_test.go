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
	"strings"
	"testing"
	"time"

	"github.com/squalor-xyz/ork/internal/adjcli"
	"github.com/squalor-xyz/ork/internal/clitest"
	"github.com/squalor-xyz/ork/internal/registry"
	"github.com/squalor-xyz/ork/internal/roles"
	"github.com/squalor-xyz/ork/internal/runrec"
)

// specReport is a spec check report: S10 is ready, S11 has two questions, and
// only the first holds a Decision key.
const specReport = `## Slice S10
Ready

## Slice S11
Question: Which store holds the index?
Options:
1. file: one JSON file
2. memory: rebuilt at each start
Recommend: 2 - nothing reads it across restarts
Decision key: cache.index-store

Question: What names the flag?
Options:
1. short: -x
2. long: --extra
3. none: no flag
Recommend: 2 - flags are spelled out

## Owner needed

none
`

func specSliceJSON(id, why string) string {
	return `{"id":"` + id + `","title":"T` + id + `","status":"ready","slice":{"id":"` + id + `","title":"T` + id + `","size":"M","sections":[{"heading":"Why","body":"` + why + `"}]}}`
}

// specHarness answers `slicer show` for S10 and S11 in the project checkout
// and git status in it with the given replies (one per call).
func specHarness(t *testing.T, status ...string) *harness {
	return specHarnessHead(t, nil, status...)
}

func specHarnessHead(t *testing.T, heads []clitest.Reply, status ...string) *harness {
	var reads []string
	for i := 0; i < len(status); i += 2 {
		after := status[i]
		if i+1 < len(status) {
			after = status[i+1]
		}
		reads = append(reads, status[i], status[i], after)
	}
	return specHarnessStatusReads(t, heads, reads...)
}

func specHarnessStatusReads(t *testing.T, heads []clitest.Reply, status ...string) *harness {
	t.Helper()
	return specHarnessRoutes(t, nil, heads, status...)
}

// specHarnessRoutes is specHarnessStatusReads with extra routes, answered
// before the rest.
func specHarnessRoutes(t *testing.T, extra []clitest.Route, heads []clitest.Reply, status ...string) *harness {
	t.Helper()
	h := newHarness(t, func(o *harnessOpts) {
		o.routes = append(o.routes, extra...)
		o.routesFor = func(P, W string) []clitest.Route {
			if len(heads) == 0 {
				heads = []clitest.Reply{{Stdout: "abc\n"}}
			}
			var seq []clitest.Reply
			for _, s := range status {
				seq = append(seq, clitest.Reply{Stdout: s})
			}
			if len(seq) == 0 {
				seq = []clitest.Reply{{}}
			}
			return []clitest.Route{
				{Tool: "git", Args: []string{"-C", P, "rev-parse", "HEAD"}, Seq: heads},
				{Tool: "git", Args: []string{"-C", P, "rev-parse", "--show-prefix"}},
				{Tool: "slicer", Args: []string{"show", "S10", "--json", "--lean", "--root", P}, Stdout: specSliceJSON("S10", "ten")},
				{Tool: "slicer", Args: []string{"show", "S11", "--json", "--lean", "--root", P}, Stdout: specSliceJSON("S11", "eleven")},
				{Tool: "git", Args: []string{"-C", P, "status", "--porcelain"}, Prefix: true, Seq: seq},
			}
		}
	})
	h.runner.script = func(req Request, n int) (Result, error) {
		if req.Role != RoleSpecCheck {
			return Result{}, nil
		}
		return Result{Exit: ExitOK, Session: "sess", Report: specReport}, nil
	}
	return h
}

func specConfig(h *harness, t *testing.T) SpecCheckConfig {
	return SpecCheckConfig{
		Project: h.proj, Items: []string{"S10", "S11"}, Dir: t.TempDir(),
		Lineup: []runrec.LineupEntry{{Vendor: "claude", Model: "sonnet", Effort: "medium"}},
	}
}

func checkNotesBrief(t *testing.T, wrote string, flagged bool) {
	t.Helper()
	h := newHarness(t, func(o *harnessOpts) {
		o.routesFor = func(P, W string) []clitest.Route {
			return []clitest.Route{
				{Tool: "git", Args: []string{"-C", P, "rev-parse", "HEAD"}, Stdout: "abc"},
				{Tool: "git", Args: []string{"-C", P, "rev-parse", "--show-prefix"}},
				{Tool: "git", Args: []string{"-C", P, "status", "--porcelain"}, Prefix: true},
				{Tool: "slicer", Args: []string{"show", "S10"}, Prefix: true, Stdout: strings.TrimSuffix(specSliceJSON("S10", "ten"), "}") + `,"note_records":[` + laterNote + `]}`},
				{Tool: "slicer", Args: []string{"show", "S11"}, Prefix: true, Stdout: specSliceJSON("S11", "eleven")},
				{Tool: "slicer", Args: []string{"log"}, Prefix: true, Stdout: `[{"when":"` + wrote + `"}]`},
			}
		}
	})
	h.runner.script = func(req Request, _ int) (Result, error) {
		_, body, found := strings.Cut(req.Brief, "## Notes recorded after the spec\n")
		if found != flagged {
			t.Errorf("notes section present = %v; want %v", found, flagged)
		}
		if flagged {
			body, _, _ = strings.Cut(body, "\n## ")
			for _, want := range []string{"S10", "late", "2026-11-26T03:00:00Z", "Jon", "decision", "list each path"} {
				if !strings.Contains(body, want) {
					t.Errorf("notes section missing %q: %s", want, body)
				}
			}
			if strings.Contains(body, "S11") {
				t.Errorf("unflagged item in notes section: %s", body)
			}
		}
		return Result{Exit: ExitOK, Report: specReport}, nil
	}
	if _, err := RunSpecCheck(context.Background(), h.deps, specConfig(h, t)); err != nil {
		t.Fatal(err)
	}
}

func TestSpecCheckBriefListsNotesRecordedAfterTheSpec(t *testing.T) {
	checkNotesBrief(t, "2026-11-26T02:00:00Z", true)
}

func TestSpecCheckBriefHasNoNotesSectionWhenNoneAreFlagged(t *testing.T) {
	checkNotesBrief(t, "2026-11-26T02:00:00Z", true)
	checkNotesBrief(t, "2026-11-26T04:00:00Z", false)
}

func TestSpecOrientationRequest(t *testing.T) {
	for _, local := range []bool{false, true} {
		t.Run(fmt.Sprint(local), func(t *testing.T) {
			h := specHarness(t)
			cfg := specConfig(h, t)
			if local {
				cfg.LocalItems = []string{"S10"}
			}
			h.runner.script = func(req Request, _ int) (Result, error) {
				if strings.Contains(req.Brief, "Write `## Orientation S10`") != local {
					t.Error("orientation request does not match planned implementer")
				}
				return Result{Exit: ExitOK, Report: specReport}, nil
			}
			if _, err := RunSpecCheck(context.Background(), h.deps, cfg); err != nil {
				t.Fatal(err)
			}
		})
	}
}

// The spec check's role request names its process temp dir, so the claude
// runner can apply the temp-dir write grant (adj 1390).
func TestSpecRolesRequestProcessTempDir(t *testing.T) {
	h := specHarness(t)
	if _, err := RunSpecCheck(context.Background(), h.deps, specConfig(h, t)); err != nil {
		t.Fatal(err)
	}
	reqs := h.runner.requests()
	if len(reqs) == 0 {
		t.Fatal("the spec check ran no role")
	}
	for _, req := range reqs {
		if req.TMPDir == "" || req.TMPDir != req.TempDir {
			t.Errorf("TMPDir = %q, want the temp dir %q", req.TMPDir, req.TempDir)
		}
		if !strings.Contains(req.Brief, "python3 -I TMPDIR/SCRIPT.py") {
			t.Error("the brief does not name the temp-dir Python form")
		}
	}
}

func TestSpecOrientationPacks(t *testing.T) {
	h := specHarness(t)
	cfg := specConfig(h, t)
	cfg.LocalItems = []string{"S10", "S11"}
	h.runner.script = func(Request, int) (Result, error) {
		return Result{Exit: ExitOK, Report: specReport + "\n## Orientation S10\nfirst pack\n\n## Orientation S11\nsecond pack\n"}, nil
	}
	res, err := RunSpecCheck(context.Background(), h.deps, cfg)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(res.Orientations, map[string]string{"S10": "first pack", "S11": "second pack"}) {
		t.Fatalf("orientation packs: %#v", res.Orientations)
	}
	for _, tc := range []struct{ name, heading string }{
		{"case", "## Orientation s10"},
		{"trailing space", "## Orientation S10 "},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := specHarness(t)
			cfg := specConfig(h, t)
			cfg.LocalItems = []string{"S10"}
			h.runner.script = func(Request, int) (Result, error) {
				return Result{Exit: ExitOK, Report: specReport + "\n" + tc.heading + "\nquoted pack\n"}, nil
			}
			res, err := RunSpecCheck(context.Background(), h.deps, cfg)
			if err != nil {
				t.Fatal(err)
			}
			if got := res.Orientations["S10"]; got != "quoted pack" {
				t.Fatalf("orientation pack: got %q, want quoted pack", got)
			}
		})
	}
}

func TestSpecOrientationResumeRequest(t *testing.T) {
	h := specHarness(t)
	cfg := specConfig(h, t)
	cfg.LocalItems = []string{"S10"}
	h.runner.script = func(req Request, _ int) (Result, error) {
		if req.Resume == "" {
			return Result{Exit: ExitOK, Session: "session", Report: "malformed"}, nil
		}
		if !strings.Contains(req.Brief, "Write `## Orientation S10`") {
			t.Error("resumed spec check lost orientation request")
		}
		return Result{Exit: ExitOK, Report: specReport}, nil
	}
	if _, err := RunSpecCheck(context.Background(), h.deps, cfg); err != nil {
		t.Fatal(err)
	}
}

func TestSpecOrientationLimits(t *testing.T) {
	for _, tc := range []struct{ name, pack, want string }{
		{"lines", strings.Repeat("x\n", 301), strings.Repeat("x\n", 299) + "[Orientation truncated.]"},
		{"characters", strings.Repeat("界", 12001), strings.Repeat("界", 12000-len("\n[Orientation truncated.]")) + "\n[Orientation truncated.]"},
		{"boundary", strings.Repeat("x\n", 299) + "x", strings.Repeat("x\n", 299) + "x"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := specHarness(t)
			cfg := specConfig(h, t)
			cfg.LocalItems = []string{"S10"}
			h.runner.script = func(Request, int) (Result, error) {
				return Result{Exit: ExitOK, Report: specReport + "\n## Orientation S10\n" + tc.pack}, nil
			}
			res, err := RunSpecCheck(context.Background(), h.deps, cfg)
			if err != nil {
				t.Fatal(err)
			}
			if res.Orientations["S10"] != tc.want {
				t.Fatalf("orientation limit %s: got %d characters, want %d", tc.name, len([]rune(res.Orientations["S10"])), len([]rune(tc.want)))
			}
		})
	}
}

func TestLocalSpecCheckSharesTheRolePool(t *testing.T) {
	for _, vendor := range []string{"claude-local", "codex-local", "grok-local"} {
		t.Run(vendor, func(t *testing.T) {
			h := specHarness(t)
			h.deps.Vendors = NewVendors(nil)
			ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
			defer cancel()
			var holders []func()
			for range DefaultLocalSlotCap {
				release, _, err := h.deps.Vendors.Acquire(ctx, "claude-local")
				if err != nil {
					t.Fatal(err)
				}
				holders = append(holders, release)
			}
			defer func() {
				for _, release := range holders {
					release()
				}
			}()
			started := make(chan struct{}, 1)
			h.runner.script = func(Request, int) (Result, error) {
				started <- struct{}{}
				return Result{Exit: ExitOK, Report: specReport}, nil
			}
			cfg := specConfig(h, t)
			cfg.Lineup[0].Vendor = vendor
			done, result := make(chan struct{}), make(chan error, 1)
			go func() { defer close(done); _, err := RunSpecCheck(ctx, h.deps, cfg); result <- err }()
			defer func() { cancel(); <-done }()
			select {
			case <-started:
				t.Fatal("local spec check started over the shared cap")
			case <-time.After(60 * time.Millisecond):
			}
			holders[0]()
			if err := <-result; err != nil {
				t.Fatal(err)
			}
			b, err := os.ReadFile(filepath.Join(cfg.Dir, "spec-check.md"))
			if err != nil || string(b) != specReport {
				t.Fatalf("local spec report: %q, %v", b, err)
			}
		})
	}
}

func TestLocalSpecCheckTimeoutFallsBackWithAReport(t *testing.T) {
	for _, vendor := range []string{"claude-local", "codex-local", "grok-local"} {
		t.Run(vendor, func(t *testing.T) {
			h := specHarness(t)
			clock := newVendorClock()
			h.deps.Now, h.deps.HungAfter = clock.Now, 4*time.Millisecond
			h.deps.Runner = contextRunner{run: func(ctx context.Context, req Request) (Result, error) {
				if req.Vendor != vendor {
					return Result{Exit: ExitOK, Report: specReport}, nil
				}
				clock.Advance(89 * time.Minute)
				if req.OnEvent != nil {
					req.OnEvent()
				}
				clock.Advance(2 * time.Minute)
				select {
				case <-ctx.Done():
					return Result{}, ctx.Err()
				case <-time.After(time.Second):
					t.Error("local spec check was not cancelled after 90 minutes")
					return Result{}, errors.New("local timeout did not cancel")
				}
			}}
			cfg := specConfig(h, t)
			cfg.Lineup = append([]runrec.LineupEntry{{Vendor: vendor, Model: "latest", Effort: "medium"}}, cfg.Lineup...)
			_, err := RunSpecCheck(context.Background(), h.deps, cfg)
			b, readErr := os.ReadFile(filepath.Join(cfg.Dir, "spec-check.md"))
			if err != nil || readErr != nil || string(b) != specReport {
				t.Fatalf("spec fallback report: %q, %v, %v", b, err, readErr)
			}
			var failedSteps []string
			for _, args := range h.calls("slicer", "relay-run", "step") {
				if call := join(args); strings.Contains(call, "--phase fail") {
					failedSteps = append(failedSteps, call)
				}
			}
			if !strings.Contains(strings.Join(failedSteps, "\n"), "--reason local role exceeded 90m:") {
				t.Fatalf("local spec timeout ledger reason: %q", failedSteps)
			}
		})
	}
}

func TestSpecCheckFingerprintIsScopedToTheProject(t *testing.T) {
	h := specHarness(t)
	if _, err := RunSpecCheck(context.Background(), h.deps, specConfig(h, t)); err != nil {
		t.Fatal(err)
	}
	want := []string{"-C", h.P, "status", "--porcelain", "--", "."}
	for _, args := range h.calls("git", "-C", h.P, "status") {
		if !reflect.DeepEqual(args, want) {
			t.Errorf("fingerprint args %q, want %q", args, want)
		}
	}
}

// Use real git for the fingerprint and HEAD, but keep slicer and the role fake.
// Reports and fake CLI state live outside the repository being fingerprinted.
// extra routes, built from the project root, are answered before the rest.
func specRepoHarness(t *testing.T, project string, extra ...func(root string) clitest.Route) *harness {
	t.Helper()
	h := newHarness(t, func(o *harnessOpts) {
		o.routesFor = func(P, W string) []clitest.Route {
			root := filepath.Join(P, project)
			var routes []clitest.Route
			for _, e := range extra {
				routes = append(routes, e(root))
			}
			return append(routes, []clitest.Route{
				{Tool: "slicer", Args: []string{"ai", "relay", "--json", "--root", root}, File: filepath.Join("..", "..", "testdata", "cli", "slicer", "relay-v12.json")},
				{Tool: "slicer", Args: []string{"show", "S10", "--json", "--lean", "--root", root}, Stdout: specSliceJSON("S10", "ten")},
				{Tool: "slicer", Args: []string{"show", "S11", "--json", "--lean", "--root", root}, Stdout: specSliceJSON("S11", "eleven")},
			}...)
		}
	})
	gitRun(t, h.P, "init")
	for _, p := range []string{"a", "b"} {
		writeFile(t, filepath.Join(h.P, p, ".slicer", "log.jsonl"), "{}\n")
	}
	gitRun(t, h.P, "add", ".")
	gitRun(t, h.P, "-c", "user.name=Test", "-c", "user.email=test@example.invalid", "-c", "commit.gpgsign=false", "commit", "-m", "fixture")
	h.proj.Path = filepath.Join(h.P, project)
	h.deps.GitBin = "git"
	return h
}

func TestSpecCheckIgnoresASiblingProjectsWrite(t *testing.T) {
	for _, path := range []string{"a/.slicer/log.jsonl", "a/.slicer/slices/X.json"} {
		t.Run(path, func(t *testing.T) {
			h := specRepoHarness(t, "b")
			h.runner.script = func(req Request, n int) (Result, error) {
				writeFile(t, filepath.Join(h.P, path), "{}\n{}\n")
				return Result{Exit: ExitOK, Report: specReport}, nil
			}
			_, err := RunSpecCheck(context.Background(), h.deps, specConfig(h, t))
			if err != nil {
				t.Fatalf("sibling write failed spec check: %v", err)
			}
		})
	}
}

func TestSpecCheckStillCatchesAWriteInItsOwnProject(t *testing.T) {
	// The project's own .slicer/ is not here: adj 476 leaves it out of the
	// fingerprint (TestSpecCheckIgnoresItsOwnProjectsSlicerDirInASubdirectory).
	for _, path := range []string{"b/notes.txt", "b/sub/.slicer/log.jsonl"} {
		t.Run(path, func(t *testing.T) {
			h := specRepoHarness(t, "b")
			h.runner.script = func(req Request, n int) (Result, error) {
				writeFile(t, filepath.Join(h.P, path), "{}\n{}\n")
				return Result{Exit: ExitOK, Report: specReport}, nil
			}
			_, err := RunSpecCheck(context.Background(), h.deps, specConfig(h, t))
			if err == nil || !strings.Contains(err.Error(), "changed the tree") || !strings.Contains(err.Error(), "read-only") {
				t.Fatalf("own write error: %v", err)
			}
		})
	}
}

func TestSpecCheckAtTheRepoRootIsUnchanged(t *testing.T) {
	for _, dirty := range []bool{false, true} {
		t.Run(fmt.Sprint(dirty), func(t *testing.T) {
			h := specRepoHarness(t, ".")
			h.runner.script = func(req Request, n int) (Result, error) {
				if dirty {
					writeFile(t, filepath.Join(h.P, "notes.txt"), "notes\n")
				}
				return Result{Exit: ExitOK, Report: specReport}, nil
			}
			_, err := RunSpecCheck(context.Background(), h.deps, specConfig(h, t))
			if dirty {
				if err == nil || !strings.Contains(err.Error(), "changed the tree") || !strings.Contains(err.Error(), "read-only") {
					t.Fatalf("root write error: %v", err)
				}
			} else if err != nil {
				t.Fatalf("unchanged root: %v", err)
			}
		})
	}
}

func TestProjectPrefix(t *testing.T) {
	serial(t) // a subtest sets GIT_CEILING_DIRECTORIES
	h := specRepoHarness(t, "b")
	for _, tc := range []struct{ dir, want string }{
		{h.P, ""},
		{h.proj.Path, "b/"},
	} {
		t.Run(tc.want, func(t *testing.T) {
			got, err := projectPrefixWith(context.Background(), "git", tc.dir)
			if err != nil {
				t.Fatal(err)
			}
			if got != tc.want {
				t.Fatalf("project prefix %q, want %q", got, tc.want)
			}
		})
	}
	t.Run("not a repository", func(t *testing.T) {
		// Reproduce TMPDIR pointing inside a checkout, as
		// internal/docscheck/blankline_test.go does.
		outer := t.TempDir()
		gitRun(t, outer, "init", "-q")
		plain := filepath.Join(outer, "plain")
		if err := os.Mkdir(plain, 0o700); err != nil {
			t.Fatal(err)
		}
		t.Setenv("GIT_CEILING_DIRECTORIES", outer)
		if _, err := projectPrefixWith(context.Background(), "git", plain); err == nil {
			t.Fatal("project prefix outside a repository succeeded")
		}
	})
}

func TestSpecCheckMarksReadyAndQuestions(t *testing.T) {
	h := specHarness(t)
	res, err := RunSpecCheck(context.Background(), h.deps, specConfig(h, t))
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Verdicts) != 2 {
		t.Fatalf("verdicts: %+v", res.Verdicts)
	}
	ready, asked := res.Verdicts[0], res.Verdicts[1]
	if ready.Item != "S10" || !ready.Ready || len(ready.Questions) != 0 {
		t.Errorf("S10: %+v", ready)
	}
	if asked.Item != "S11" || asked.Ready || len(asked.Questions) != 2 {
		t.Fatalf("S11: %+v", asked)
	}
	first, second := asked.Questions[0], asked.Questions[1]
	if first.Ask == nil || first.Ask.Title != "Which store holds the index?" || len(first.Ask.Options) != 2 || first.Ask.Recommend != 2 || first.Key != "cache.index-store" {
		t.Errorf("first question: %+v", first)
	}
	if second.Ask == nil || second.Ask.Title != "What names the flag?" || len(second.Ask.Options) != 3 || second.Key != "" {
		t.Errorf("second question: %+v", second)
	}
	for _, q := range asked.Questions {
		if !strings.HasPrefix(q.Text, "Question: ") {
			t.Errorf("raw block %q", q.Text)
		}
	}
	// One role round for the whole batch, read-only, in the project checkout.
	reqs := h.runner.requests()
	if len(reqs) != 1 {
		t.Fatalf("%d role rounds, want 1", len(reqs))
	}
	req := reqs[0]
	if req.Role != RoleSpecCheck || !req.ReadOnly || !reflect.DeepEqual(req.Allowlist, SpecTrackerReads()) || req.Worktree != h.P {
		t.Errorf("request: %+v", req)
	}
	for _, want := range []string{"Role: spec-check", "S10, S11", `"body":"eleven"`, `"id":"S11"`, "(ork saves your final message there; you cannot write it)"} {
		if !strings.Contains(req.Brief, want) {
			t.Errorf("brief lacks %q", want)
		}
	}
	// The fingerprints identify the specs that were checked.
	if res.Specs["S10"] == "" || res.Specs["S10"] == res.Specs["S11"] {
		t.Errorf("fingerprints: %+v", res.Specs)
	}
}

func TestSpecCheckIsReadOnly(t *testing.T) {
	for name, status := range map[string][]string{
		"edits a file": {"", " M internal/engine/engine.go\n"},
		"adds a file":  {"", "?? notes.txt\n"},
		"changes dirt": {" M a.go\n", " M a.go\n M b.go\n"},
	} {
		t.Run(name, func(t *testing.T) {
			h := specHarness(t, status...)
			res, err := RunSpecCheck(context.Background(), h.deps, specConfig(h, t))
			if err == nil || !strings.Contains(err.Error(), "changed the tree") || !strings.Contains(err.Error(), "read-only") {
				t.Fatalf("error %v", err)
			}
			if res != nil {
				t.Errorf("a stopped check returned verdicts: %+v", res)
			}
		})
	}
}

func TestSpecCheckOnADirtyButUnchangedTreeIsFine(t *testing.T) {
	h := specHarness(t, " M a.go\n?? b.txt\n")
	if _, err := RunSpecCheck(context.Background(), h.deps, specConfig(h, t)); err != nil {
		t.Fatal(err)
	}
}

// S341: the read-only error names the paths whose status line changed.

func TestStatusChangedPaths(t *testing.T) {
	before := " M .slicer/log.jsonl\n"
	after := " M .slicer/log.jsonl\n?? .slicer/slices/s459.json\n M src/a.py\n"
	if got, want := statusChangedPaths(before, after), []string{".slicer/slices/s459.json", "src/a.py"}; !reflect.DeepEqual(got, want) {
		t.Errorf("added lines: %q, want %q", got, want)
	}
	// A line that went away is listed too; a line in both is not.
	if got, want := statusChangedPaths(" M a.go\n M b.go\n", " M b.go\n"), []string{"a.go"}; !reflect.DeepEqual(got, want) {
		t.Errorf("removed line: %q, want %q", got, want)
	}
	// The same path with a different status is one path, listed once.
	if got, want := statusChangedPaths(" M a.go\n", "MM a.go\n"), []string{"a.go"}; !reflect.DeepEqual(got, want) {
		t.Errorf("changed status: %q, want %q", got, want)
	}
	if got := statusChangedPaths(" M a.go\n", " M a.go\n"); len(got) != 0 {
		t.Errorf("unchanged: %q", got)
	}
}

func TestTreeChangedErrorCapsTheListAtFivePaths(t *testing.T) {
	base := errors.New("changed the tree")
	var after string
	for _, p := range []string{"g", "f", "e", "d", "c", "b", "a"} {
		after += "?? " + p + "\n"
	}
	err := treeChangedError(base, "", after)
	if !errors.Is(err, base) || !strings.HasSuffix(err.Error(), ": changed a, b, c, d, e and 2 more") {
		t.Fatalf("error %q", err)
	}
	if got := treeChangedError(base, "", "?? a\n?? b\n").Error(); !strings.HasSuffix(got, ": changed a, b") {
		t.Fatalf("two paths: %q", got)
	}
}

func TestSpecCheckTreeChangeNamesThePaths(t *testing.T) {
	h := specHarnessStatusReads(t, nil, "", "", "?? src/a.py\n")
	_, err := RunSpecCheck(context.Background(), h.deps, specConfig(h, t))
	if err == nil || !strings.Contains(err.Error(), "spec-check changed the tree, and it is a read-only role") || !strings.HasSuffix(err.Error(), ": changed src/a.py") {
		t.Fatalf("error %v", err)
	}
}

// adj 476 (specs.readonly-tracking-change = ignore): the project's own
// .slicer/ is left out of the spec check's fingerprint, so another session
// filing a slice while the role runs is neither blamed on the role nor retried.
func TestSpecCheckIgnoresProjectSlicerChanges(t *testing.T) {
	h := specHarnessStatusReads(t, nil, "", "", "?? .slicer/slices/s459.json\n M .slicer/log.jsonl\n")
	res, err := RunSpecCheck(context.Background(), h.deps, specConfig(h, t))
	if err != nil || res == nil {
		t.Fatalf("a tracking change failed the spec check: %v", err)
	}
	if n := len(h.runner.requests()); n != 1 {
		t.Errorf("%d role rounds, want 1 (no retry)", n)
	}
}

func TestSpecCheckIgnoresItsOwnProjectsSlicerDirInASubdirectory(t *testing.T) {
	for _, path := range []string{"b/.slicer/log.jsonl", "b/.slicer/slices/X.json"} {
		t.Run(path, func(t *testing.T) {
			h := specRepoHarness(t, "b")
			h.runner.script = func(req Request, n int) (Result, error) {
				writeFile(t, filepath.Join(h.P, path), "{}\n{}\n")
				return Result{Exit: ExitOK, Report: specReport}, nil
			}
			if _, err := RunSpecCheck(context.Background(), h.deps, specConfig(h, t)); err != nil {
				t.Fatalf("own tracking write failed the spec check: %v", err)
			}
		})
	}
}

func TestSpecCheckFingerprintKeepsOtherSlicerDirs(t *testing.T) {
	h := specHarnessStatusReads(t, nil, "", "", "?? sub/.slicer/x.json\n")
	_, err := RunSpecCheck(context.Background(), h.deps, specConfig(h, t))
	if err == nil || !strings.Contains(err.Error(), "read-only role") || !strings.HasSuffix(err.Error(), ": changed sub/.slicer/x.json") {
		t.Fatalf("error %v", err)
	}
}

func TestSpecCheckNonTrackingChangeStillFails(t *testing.T) {
	h := specHarnessStatusReads(t, nil, "", "", "?? src/a.py\n?? .slicer/x.json\n")
	_, err := RunSpecCheck(context.Background(), h.deps, specConfig(h, t))
	if err == nil || !strings.Contains(err.Error(), "read-only role") || !strings.HasSuffix(err.Error(), ": changed src/a.py") {
		t.Fatalf("error %v", err)
	}
	if n := len(h.runner.requests()); n != 1 {
		t.Errorf("%d role rounds: the change fails at once, without a retry", n)
	}
}

// S933 (adj 901, specs.readonly-adj-and-head-change = both): the project's
// adj store is left out of the fingerprint, and a commit on main that touches
// only the project's tracking files does not count as main moving, unless a
// checked item's spec changed with it.

// specAdjRepoHarness is specRepoHarness on project b with an adj store
// "decisions" named in b/.adjudicate.json, committed.
func specAdjRepoHarness(t *testing.T, extra ...func(root string) clitest.Route) *harness {
	t.Helper()
	h := specRepoHarness(t, "b", extra...)
	writeFile(t, filepath.Join(h.P, "b", ".adjudicate.json"), `{"store":"decisions"}`+"\n")
	specRepoCommit(t, h.P, "b/.adjudicate.json")
	return h
}

// specRepoCommit commits paths in the repository at dir.
func specRepoCommit(t *testing.T, dir string, paths ...string) {
	t.Helper()
	gitRun(t, dir, append([]string{"add", "--"}, paths...)...)
	gitRun(t, dir, "-c", "user.name=Test", "-c", "user.email=test@example.invalid", "-c", "commit.gpgsign=false", "commit", "-m", "change")
}

func TestSpecCheckIgnoresProjectAdjStoreChanges(t *testing.T) {
	h := specAdjRepoHarness(t)
	h.runner.script = func(req Request, n int) (Result, error) {
		writeFile(t, filepath.Join(h.P, "b", "decisions", "0873-x.md"), "# decided\n")
		return Result{Exit: ExitOK, Report: specReport}, nil
	}
	res, err := RunSpecCheck(context.Background(), h.deps, specConfig(h, t))
	if err != nil || res == nil {
		t.Fatalf("an adj store write failed the spec check: %v", err)
	}
	if n := len(h.runner.requests()); n != 1 {
		t.Errorf("%d role rounds, want 1", n)
	}
}

func TestSpecCheckIgnoresATrackingOnlyCommitOnMain(t *testing.T) {
	h := specAdjRepoHarness(t)
	h.runner.script = func(req Request, n int) (Result, error) {
		if n == 0 {
			writeFile(t, filepath.Join(h.P, "b", ".slicer", "log.jsonl"), "{}\n{}\n")
			writeFile(t, filepath.Join(h.P, "b", "decisions", "0874-y.md"), "# decided\n")
			specRepoCommit(t, h.P, "b/.slicer/log.jsonl", "b/decisions/0874-y.md")
		}
		return Result{Exit: ExitOK, Report: specReport}, nil
	}
	res, err := RunSpecCheck(context.Background(), h.deps, specConfig(h, t))
	if err != nil || res == nil {
		t.Fatalf("a tracking-only commit failed the spec check: %v", err)
	}
	if n := len(h.runner.requests()); n != 1 {
		t.Errorf("%d role rounds, want 1 (no retry)", n)
	}
}

func TestSpecCheckStillRetriesACommitOutsideTracking(t *testing.T) {
	for _, again := range []bool{false, true} {
		t.Run(fmt.Sprint(again), func(t *testing.T) {
			h := specAdjRepoHarness(t)
			h.runner.script = func(req Request, n int) (Result, error) {
				if n == 0 || again {
					writeFile(t, filepath.Join(h.P, "b", "src", "a.go"), fmt.Sprintf("package a // %d\n", n))
					specRepoCommit(t, h.P, "b/src/a.go")
				}
				return Result{Exit: ExitOK, Report: specReport}, nil
			}
			res, err := RunSpecCheck(context.Background(), h.deps, specConfig(h, t))
			if again {
				if err == nil || res != nil || !strings.Contains(err.Error(), "main moved during the check of S10, S11 and again on its retry") {
					t.Fatalf("result %+v, error %v", res, err)
				}
			} else if err != nil || res == nil {
				t.Fatalf("retry failed: %v", err)
			}
			if n := len(h.runner.requests()); n != 2 {
				t.Errorf("%d role rounds, want 2", n)
			}
		})
	}
}

// A file moved from outside into the tracking folders is not tracking-only:
// its old path counts too.
func TestSpecCheckCountsARenameIntoTrackingAsAMove(t *testing.T) {
	h := specAdjRepoHarness(t)
	writeFile(t, filepath.Join(h.P, "b", "src", "a.go"), "package a\n")
	specRepoCommit(t, h.P, "b/src/a.go")
	h.runner.script = func(req Request, n int) (Result, error) {
		if n == 0 {
			gitRun(t, h.P, "mv", "b/src/a.go", "b/.slicer/a.go")
			gitRun(t, h.P, "-c", "user.name=Test", "-c", "user.email=test@example.invalid", "-c", "commit.gpgsign=false", "commit", "-m", "move")
		}
		return Result{Exit: ExitOK, Report: specReport}, nil
	}
	if res, err := RunSpecCheck(context.Background(), h.deps, specConfig(h, t)); err != nil || res == nil {
		t.Fatalf("retry failed: %v", err)
	}
	if n := len(h.runner.requests()); n != 2 {
		t.Errorf("%d role rounds, want 2 (the rename moved main)", n)
	}
}

func TestSpecCheckRetriesWhenATrackingCommitChangesACheckedSpec(t *testing.T) {
	h := specAdjRepoHarness(t, func(root string) clitest.Route {
		return clitest.Route{Tool: "slicer", Args: []string{"show", "S10", "--json", "--lean", "--root", root},
			Seq: []clitest.Reply{{Stdout: specSliceJSON("S10", "ten")}, {Stdout: specSliceJSON("S10", "ten, edited")}}}
	})
	h.runner.script = func(req Request, n int) (Result, error) {
		if n == 0 {
			writeFile(t, filepath.Join(h.P, "b", ".slicer", "log.jsonl"), "{}\n{}\n")
			specRepoCommit(t, h.P, "b/.slicer/log.jsonl")
		}
		return Result{Exit: ExitOK, Report: specReport}, nil
	}
	res, err := RunSpecCheck(context.Background(), h.deps, specConfig(h, t))
	if err != nil || res == nil {
		t.Fatalf("retry failed: %v", err)
	}
	if n := len(h.runner.requests()); n != 2 {
		t.Errorf("%d role rounds, want 2 (the spec changed with the commit)", n)
	}
}

// The resume guard follows the same rule: a tracking-only commit during a
// round with a malformed report still resumes the role's own session.
func TestSpecCheckResumesAcrossATrackingOnlyCommit(t *testing.T) {
	h := specAdjRepoHarness(t)
	h.runner.script = func(req Request, n int) (Result, error) {
		if n == 0 {
			writeFile(t, filepath.Join(h.P, "b", "decisions", "0875-z.md"), "# decided\n")
			specRepoCommit(t, h.P, "b/decisions/0875-z.md")
			return Result{Exit: ExitOK, Session: "sess", Report: "Malformed report"}, nil
		}
		return Result{Exit: ExitOK, Session: "sess", Report: specReport}, nil
	}
	res, err := RunSpecCheck(context.Background(), h.deps, specConfig(h, t))
	if err != nil || res == nil {
		t.Fatalf("resumed check failed: %v", err)
	}
	reqs := h.runner.requests()
	if len(reqs) != 2 || reqs[1].Resume != "sess" {
		t.Fatalf("%d rounds, second resumes %q; want 2, resuming sess", len(reqs), reqs[len(reqs)-1].Resume)
	}
}

func TestSpecCheckStopsOnPermissionDenials(t *testing.T) {
	h := specHarness(t)
	h.runner.script = func(req Request, n int) (Result, error) {
		return Result{Exit: ExitError, Denials: []runrec.DeniedCommand{{Tool: "Bash", Command: "rm -rf /"}}}, nil
	}
	cfg := specConfig(h, t)
	cfg.Lineup = append(cfg.Lineup, runrec.LineupEntry{Vendor: "codex", Model: "gpt", Effort: "high"})
	_, err := RunSpecCheck(context.Background(), h.deps, cfg)
	if err == nil || !strings.Contains(err.Error(), "Bash: rm -rf /") {
		t.Fatalf("error %v", err)
	}
	if n := len(h.runner.requests()); n != 1 {
		t.Errorf("%d rounds: a denial must not fall back", n)
	}
}

func TestSpecCheckFallsBackOnRateLimit(t *testing.T) {
	h := specHarness(t)
	h.runner.script = func(req Request, n int) (Result, error) {
		if req.Vendor == "claude" {
			return Result{Exit: ExitRateLimited}, nil
		}
		return Result{Exit: ExitOK, Report: specReport}, nil
	}
	cfg := specConfig(h, t)
	cfg.Lineup = append(cfg.Lineup, runrec.LineupEntry{Vendor: "codex", Model: "gpt", Effort: "high"})
	res, err := RunSpecCheck(context.Background(), h.deps, cfg)
	if err != nil || len(res.Verdicts) != 2 {
		t.Fatalf("%v %+v", err, res)
	}
	reqs := h.runner.requests()
	if len(reqs) != 2 || reqs[1].Vendor != "codex" {
		t.Errorf("rounds: %+v", reqs)
	}
}

// silentSpecHarness is a spec-check harness on the real clock with the hung
// limit testHungAfter, whose grok round sends nothing and blocks until its
// context ends (S934). Every other round answers with specReport.
func silentSpecHarness(t *testing.T, grok func(context.Context, Request) (Result, error)) (*harness, *hangRunner) {
	t.Helper()
	h := specHarness(t)
	hr := &hangRunner{silent: func(Request) bool { return true }, script: func(ctx context.Context, req Request) (Result, error) {
		if req.Vendor == "grok" {
			return grok(ctx, req)
		}
		return Result{Exit: ExitOK, Report: specReport}, nil
	}}
	h.deps.Now, h.deps.HungAfter, h.deps.Runner = time.Now, testHungAfter, hr
	h.deps.Vendors = NewVendors(nil)
	return h, hr
}

// specVendors lists the vendor of each request, in order.
func specVendors(reqs []Request) []string {
	var vendors []string
	for _, req := range reqs {
		vendors = append(vendors, req.Vendor)
	}
	return vendors
}

func TestSpecCheckSilentCloudRoleFallsBack(t *testing.T) {
	ended := make(chan struct{})
	h, hr := silentSpecHarness(t, blockUntilKilled(ended))
	cfg := specConfig(h, t)
	cfg.Lineup = append([]runrec.LineupEntry{{Vendor: "grok", Model: "grok-4.7", Effort: "medium"}}, cfg.Lineup...)
	begin := time.Now()
	res, err := RunSpecCheck(context.Background(), h.deps, cfg)
	if took := time.Since(begin); took >= safetyStop {
		t.Errorf("the check took %s; the watchdog did not end the silent round", took)
	}
	if err != nil || res == nil || len(res.Verdicts) != 2 {
		t.Fatalf("%v %+v", err, res)
	}
	select {
	case <-ended:
	default:
		t.Error("the silent grok round's context did not end")
	}
	reqs := hr.requests()
	if len(reqs) != 2 || reqs[0].Vendor != "grok" || reqs[1].Vendor != "claude" {
		t.Fatalf("rounds: %v", specVendors(reqs))
	}
	var failed []string
	for _, args := range h.calls("slicer", "relay-run", "step") {
		if call := join(args); strings.Contains(call, "--phase fail") {
			failed = append(failed, call)
		}
	}
	if len(failed) != 1 || !strings.Contains(failed[0], "--reason spec-check hung: no output for 250ms") {
		t.Errorf("failed steps: %q", failed)
	}
	if h.deps.Vendors.IsOut("grok") {
		t.Error("a hung spec check marked grok out")
	}
}

func TestSpecCheckLivelyCloudRoleIsNotKilled(t *testing.T) {
	var cancelled bool
	h, hr := silentSpecHarness(t, func(ctx context.Context, req Request) (Result, error) {
		if req.OnEvent == nil {
			return Result{}, errors.New("the cloud spec-check round has no event hook")
		}
		deadline := time.Now().Add(testWakeHungAfter * 3 / 2)
		for time.Now().Before(deadline) {
			select {
			case <-ctx.Done():
				cancelled = true
				return Result{}, ctx.Err()
			case <-time.After(testEventEvery):
			}
			req.OnEvent()
		}
		return Result{Exit: ExitOK, Report: specReport}, nil
	})
	h.deps.HungAfter = testWakeHungAfter
	cfg := specConfig(h, t)
	cfg.Lineup = []runrec.LineupEntry{{Vendor: "grok", Model: "grok-4.7", Effort: "medium"}, cfg.Lineup[0]}
	res, err := RunSpecCheck(context.Background(), h.deps, cfg)
	if err != nil || res == nil || len(res.Verdicts) != 2 {
		t.Fatalf("%v %+v", err, res)
	}
	if cancelled {
		t.Error("a spec-check round that sends events was cancelled")
	}
	if reqs := hr.requests(); len(reqs) != 1 || reqs[0].Vendor != "grok" {
		t.Errorf("rounds: %v", specVendors(reqs))
	}
}

func TestSpecCheckSilentLastRowFails(t *testing.T) {
	h, hr := silentSpecHarness(t, blockUntilKilled(make(chan struct{})))
	cfg := specConfig(h, t)
	cfg.Lineup = []runrec.LineupEntry{{Vendor: "grok", Model: "grok-4.7", Effort: "medium"}}
	_, err := RunSpecCheck(context.Background(), h.deps, cfg)
	if err == nil || !strings.Contains(err.Error(), "spec-check (grok") || !strings.Contains(err.Error(), "hung: no output for 250ms") {
		t.Fatalf("error: %v", err)
	}
	if h.deps.Vendors.IsOut("grok") {
		t.Error("a hung spec check marked grok out")
	}
	if n := len(hr.requests()); n != 1 {
		t.Errorf("%d rounds, want 1", n)
	}
}

// The watchdog wraps the event hooks a caller set on a cloud spec-check
// request; it does not replace them (S934).
func TestSpecRoleKeepsTheCallersEventHooks(t *testing.T) {
	h := specHarness(t)
	h.deps.Now, h.deps.HungAfter = time.Now, testHungAfter
	h.deps.Runner = contextRunner{run: func(ctx context.Context, req Request) (Result, error) {
		req.OnEvent()
		req.OnLive(Live{Text: "thinking"})
		return Result{Exit: ExitOK}, nil
	}}
	var events, lives int
	req := Request{Role: RoleSpecCheck, Vendor: "grok", OnEvent: func() { events++ }, OnLive: func(Live) { lives++ }}
	if _, err := h.deps.runSpecRole(context.Background(), req); err != nil {
		t.Fatal(err)
	}
	if events != 1 || lives != 1 {
		t.Errorf("caller hooks: %d events, %d live, want 1 each", events, lives)
	}
}

// TestSpecCheckStepReasonNamesTheCancelCause checks that a spec check whose
// context ends with a cause fails its spec-check step with the cause's text,
// not "context canceled" (S1261).
func TestSpecCheckStepReasonNamesTheCancelCause(t *testing.T) {
	h := specHarness(t)
	ctx, cancel := context.WithCancelCause(context.Background())
	defer cancel(nil)
	h.deps.Runner = contextRunner{run: func(ctx context.Context, req Request) (Result, error) {
		cancel(errors.New("the ork command that started it exited"))
		<-ctx.Done()
		return Result{}, ctx.Err()
	}}
	if _, err := RunSpecCheck(ctx, h.deps, specConfig(h, t)); err == nil {
		t.Fatal("a cancelled spec check returned no error")
	}
	var failed []string
	for _, args := range h.calls("slicer", "relay-run", "step") {
		if call := join(args); strings.Contains(call, "--phase fail") {
			failed = append(failed, call)
		}
	}
	if len(failed) != 1 || !strings.Contains(failed[0], "--reason the ork command that started it exited") {
		t.Errorf("failed steps: %q", failed)
	}
}

func TestSpecCheckBriefNamesTheRowsVendorLimits(t *testing.T) {
	h := specHarness(t)
	h.runner.script = func(req Request, n int) (Result, error) {
		if req.Vendor == "grok" {
			return Result{Exit: ExitError}, nil
		}
		return Result{Exit: ExitOK, Report: specReport}, nil
	}
	cfg := specConfig(h, t)
	cfg.Lineup = append([]runrec.LineupEntry{{Vendor: "grok", Model: "grok-4.7", Effort: "medium"}}, cfg.Lineup...)
	if _, err := RunSpecCheck(context.Background(), h.deps, cfg); err != nil {
		t.Fatal(err)
	}
	reqs := h.runner.requests()
	if len(reqs) != 2 {
		t.Fatalf("got %d requests", len(reqs))
	}
	for _, form := range []string{"git status --short", "git diff -- PATH", "git diff --check -- PATH"} {
		if !strings.Contains(reqs[0].Brief, form) {
			t.Errorf("Grok brief lacks %q", form)
		}
		if strings.Contains(reqs[1].Brief, form) {
			t.Errorf("Claude brief got Grok limit %q", form)
		}
	}
	if !strings.Contains(reqs[1].Brief, "You may only read the tree; no git or tracking writes.") {
		t.Error("Claude lost read-only instruction")
	}
}

func TestSpecCheckRefusesAnEmptyLineupAndNoItems(t *testing.T) {
	h := specHarness(t)
	cfg := specConfig(h, t)
	cfg.Lineup = nil
	if _, err := RunSpecCheck(context.Background(), h.deps, cfg); err == nil || !strings.Contains(err.Error(), "lineup") {
		t.Errorf("empty lineup: %v", err)
	}
	cfg = specConfig(h, t)
	cfg.Items = nil
	if _, err := RunSpecCheck(context.Background(), h.deps, cfg); err == nil {
		t.Error("no items")
	}
	if n := len(h.runner.requests()); n != 0 {
		t.Errorf("%d rounds ran", n)
	}
}

// S494: a report that fails its shape stays on disk beside the check's files,
// and the error names it and quotes the offending section's first line.
func TestSpecCheckShapeFailureKeepsTheReport(t *testing.T) {
	const report = "## Slice S10\nReady, with one note\n\n## Slice S11\nReady\n\n## Owner needed\n\nnone\n"
	h := specHarness(t)
	h.runner.script = func(Request, int) (Result, error) {
		return Result{Exit: ExitOK, Report: report}, nil
	}
	cfg := specConfig(h, t)
	res, err := RunSpecCheck(context.Background(), h.deps, cfg)
	var se *ShapeError
	if res != nil || !errors.As(err, &se) {
		t.Fatalf("result %+v, error %v", res, err)
	}
	if n := len(h.runner.requests()); n != 2 {
		t.Fatalf("%d rounds, want the first and its retry", n)
	}
	kept := filepath.Join(cfg.Dir, "spec-check-failed-2.md")
	if !strings.Contains(err.Error(), kept) {
		t.Errorf("the error does not name %s: %v", kept, err)
	}
	if !strings.Contains(err.Error(), `S10 begins "Ready, with one note"`) {
		t.Errorf("the error does not quote the first line of the S10 section: %v", err)
	}
	if strings.Contains(err.Error(), "S11 begins") {
		t.Errorf("the error quotes a section that is well formed: %v", err)
	}
	for _, name := range []string{"spec-check-failed-1.md", "spec-check-failed-2.md"} {
		b, rerr := os.ReadFile(filepath.Join(cfg.Dir, name))
		if rerr != nil || string(b) != report {
			t.Errorf("%s: %q, %v; want the report the role wrote", name, b, rerr)
		}
	}
}

func TestSpecCheckShapeSuccessKeepsNoFailedReport(t *testing.T) {
	h := specHarness(t)
	h.runner.script = func(Request, int) (Result, error) {
		return Result{Exit: ExitOK, Report: specReport}, nil
	}
	cfg := specConfig(h, t)
	// A failed report an earlier check of the same items left behind.
	if err := os.WriteFile(filepath.Join(cfg.Dir, "spec-check-failed-1.md"), []byte("old"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := RunSpecCheck(context.Background(), h.deps, cfg); err != nil {
		t.Fatal(err)
	}
	failed, err := filepath.Glob(filepath.Join(cfg.Dir, "spec-check-failed-*"))
	if err != nil || len(failed) != 0 {
		t.Errorf("failed reports %v, %v; want none", failed, err)
	}
}

func TestSpecCheckShapeRetryThatPassesKeepsNoFailedReport(t *testing.T) {
	h := specHarness(t)
	h.runner.script = func(_ Request, n int) (Result, error) {
		if n == 0 {
			return Result{Exit: ExitOK, Report: "Looks fine."}, nil
		}
		return Result{Exit: ExitOK, Report: specReport}, nil
	}
	cfg := specConfig(h, t)
	if _, err := RunSpecCheck(context.Background(), h.deps, cfg); err != nil {
		t.Fatal(err)
	}
	if n := len(h.runner.requests()); n != 2 {
		t.Fatalf("%d rounds, want a failed first and a passing retry", n)
	}
	failed, err := filepath.Glob(filepath.Join(cfg.Dir, "spec-check-failed-*"))
	if err != nil || len(failed) != 0 {
		t.Errorf("failed reports %v, %v; want none", failed, err)
	}
}

func TestSpecCheckShapeFailureDropsFailedReportsOfAnOldCheck(t *testing.T) {
	h := specHarness(t)
	h.runner.script = func(Request, int) (Result, error) {
		return Result{Exit: ExitOK, Report: "Looks fine."}, nil
	}
	cfg := specConfig(h, t)
	stale := filepath.Join(cfg.Dir, "spec-check-failed-3.md")
	if err := os.WriteFile(stale, []byte("old"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := RunSpecCheck(context.Background(), h.deps, cfg); err == nil {
		t.Fatal("a malformed report passed")
	}
	if _, err := os.Stat(stale); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("the failed report of an old check stayed: %v", err)
	}
}

func TestSpecCheckShapeErrorsAreReported(t *testing.T) {
	for name, report := range map[string]string{
		"missing slice":  "## Slice S10\nReady\n\n## Owner needed\n\nnone\n",
		"no owner":       "## Slice S10\nReady\n\n## Slice S11\nReady\n",
		"neither":        "## Slice S10\nReady\n\n## Slice S11\nLooks fine to me.\n\n## Owner needed\n\nnone\n",
		"bad block":      "## Slice S10\nReady\n\n## Slice S11\nQuestion: T\nOptions:\n1. a: A\nRecommend: 1 - x\n\n## Owner needed\n\nnone\n",
		"unknown slice":  "## Slice S10\nReady\n\n## Slice S11\nReady\n\n## Slice S99\nReady\n\n## Owner needed\n\nnone\n",
		"duplicate":      "## Slice S10\nReady\n\n## Slice S10\nReady\n\n## Slice S11\nReady\n\n## Owner needed\n\nnone\n",
		"ready and ask":  "## Slice S10\nReady\n\n## Slice S11\nReady\nQuestion: T\nOptions:\n1. a: A\n2. b: B\nRecommend: 1 - x\n\n## Owner needed\n\nnone\n",
		"empty report":   "",
		"free text only": "All good.\n",
	} {
		t.Run(name, func(t *testing.T) {
			h := specHarness(t)
			h.runner.script = func(req Request, n int) (Result, error) {
				return Result{Exit: ExitOK, Report: report}, nil
			}
			res, err := RunSpecCheck(context.Background(), h.deps, specConfig(h, t))
			var se *ShapeError
			if !errors.As(err, &se) || res != nil {
				t.Fatalf("error %v, result %+v", err, res)
			}
		})
	}
}

// TestParseSpecCheckKeepsFindingsUnderReady keeps the findings of a Ready slice
// and refuses a Finding line that is not part of a section that is Ready or
// starts with a question block. Its guard cases pass on the base by design.
// ork:passes-on-base
func TestParseSpecCheckKeepsFindingsUnderReady(t *testing.T) {
	cases := []struct {
		name, body, problem string
		findings            []string
	}{
		{name: "findings", body: "Ready\nFinding: drop the *Proposed* marker in step 6; adj 863 is decided\n- Finding: anchor :40 is now :41", findings: []string{"drop the *Proposed* marker in step 6; adj 863 is decided", "anchor :40 is now :41"}},
		{name: "dot", body: "Ready.\nFinding: x", findings: []string{"x"}},
		{name: "blank lines", body: "Ready\n\nFinding: x\n\n* Finding:  y  ", findings: []string{"x", "y"}},
		{name: "plain ready", body: "Ready"},
		{name: "case", body: "rEaDy\nFinding: x", findings: []string{"x"}},
		{name: "prose", body: "Ready\nthe anchor is stale\nother prose", problem: "S1: write Ready, then only lines that start with Finding:"},
		{name: "empty finding", body: "Ready\nFinding:  ", problem: "S1: write Ready, then only lines that start with Finding:"},
		{name: "missing ready", body: "Finding: x", problem: "S1: write Ready, or question blocks that start with Question:"},
		{name: "finding, prose, then block", body: "Finding: x\nthe anchor is stale\nQuestion: Which store holds the index?\nOptions:\n1. file: one JSON file\n2. memory: rebuilt at start\nRecommend: 2 - nothing reads it later", problem: "S1: write Ready, or question blocks that start with Question:"},
		{name: "finding ahead of ready", body: "Finding: x\nReady", problem: "S1: write Ready, or question blocks that start with Question:"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			report := "## Slice S1\n" + c.body + "\n\n## Slice S2\nReady\n\n## Owner needed\n\nnone\n"
			got, err := ParseSpecCheck(report, []string{"S1", "S2"})
			if c.problem != "" {
				var shape *ShapeError
				if !errors.As(err, &shape) || !reflect.DeepEqual(shape.Problems, []string{c.problem}) {
					t.Fatalf("error %v, want one shape problem %q", err, c.problem)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			// Compare the serialized verdict too: findings must cross the engine boundary.
			wantVerdicts := []SpecVerdict{{Item: "S1", Ready: true, Findings: c.findings}, {Item: "S2", Ready: true}}
			if !reflect.DeepEqual(got, wantVerdicts) {
				t.Fatalf("verdicts %+v, want %+v", got, wantVerdicts)
			}
			data, err := json.Marshal(got)
			if err != nil {
				t.Fatal(err)
			}
			var actual []map[string]any
			if err := json.Unmarshal(data, &actual); err != nil {
				t.Fatal(err)
			}
			want := []map[string]any{{"item": "S1", "ready": true}, {"item": "S2", "ready": true}}
			if c.findings != nil {
				values := make([]any, len(c.findings))
				for i, f := range c.findings {
					values[i] = f
				}
				want[0]["findings"] = values
			}
			if !reflect.DeepEqual(actual, want) {
				t.Fatalf("verdicts %s, want %+v", data, want)
			}
		})
	}
}

func TestParseSpecCheckKeepsFindingsUnderQuestions(t *testing.T) {
	const head = "Question: Which store holds the index?\nOptions:\n1. file: one JSON file\n2. memory: rebuilt at start\nRecommend: 2 - nothing reads it later"
	const key = "Decision key: cache.index-store"
	const block = head + "\n" + key
	const second = "Question: Which format?\nOptions:\n1. json: as now\n2. text: lines\nRecommend: 1 - no change"
	cases := []struct {
		name      string
		body      string
		plain     string // the body as it reads without its findings
		questions int
		findings  []string
	}{
		{name: "before a block", body: "Finding: anchor :40 is now :41\n" + block, plain: block, questions: 1, findings: []string{"anchor :40 is now :41"}},
		{name: "before and after a block", body: "- Finding: x\n\n* Finding: y\n\n" + block + "\nFinding: z", plain: block, questions: 1, findings: []string{"x", "y", "z"}},
		{name: "after a block", body: block + "\nFinding: anchor :40 is now :41", plain: block, questions: 1, findings: []string{"anchor :40 is now :41"}},
		{name: "markers inside and after a block", body: head + "\n  - Finding:  x  \n" + key + "\n\n* Finding: y", plain: block, questions: 1, findings: []string{"x", "y"}},
		{name: "between two blocks", body: block + "\n\nFinding: x\n" + second, plain: block + "\n\n" + second, questions: 2, findings: []string{"x"}},
		{name: "empty finding", body: block + "\nFinding:  ", plain: block + "\nFinding:  ", questions: 1},
	}
	parse := func(t *testing.T, body string) SpecVerdict {
		t.Helper()
		report := "## Slice S1\n" + body + "\n\n## Slice S2\nReady\n\n## Owner needed\n\nnone\n"
		got, err := ParseSpecCheck(report, []string{"S1", "S2"})
		if err != nil {
			t.Fatal(err)
		}
		return got[0]
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := parse(t, c.body)
			if got.Ready || len(got.Questions) != c.questions {
				t.Fatalf("ready %t with %d questions, want not ready with %d", got.Ready, len(got.Questions), c.questions)
			}
			if !reflect.DeepEqual(got.Findings, c.findings) {
				t.Fatalf("findings %q, want %q", got.Findings, c.findings)
			}
			// Text and Ask (title, options, recommendation) and Key all match.
			if want := parse(t, c.plain).Questions; !reflect.DeepEqual(got.Questions, want) {
				t.Fatalf("questions %+v, want %+v", got.Questions, want)
			}
			q := got.Questions[0]
			if q.Key != "cache.index-store" || q.Ask.Title != "Which store holds the index?" || len(q.Ask.Options) != 2 {
				t.Fatalf("question %+v, ask %+v", q, q.Ask)
			}
			for _, q := range got.Questions {
				if len(c.findings) > 0 && strings.Contains(q.Text, "Finding:") {
					t.Fatalf("question text holds a finding: %q", q.Text)
				}
				if len(c.findings) == 0 && !strings.HasSuffix(q.Text, "\nFinding:") {
					t.Fatalf("question text lost the empty finding line: %q", q.Text)
				}
			}
		})
	}
}

func TestSpecNudgesSayFindingLinesMayComeBeforeQuestionBlocks(t *testing.T) {
	const want = "`Finding:` lines may come before, between or after the question blocks"
	for name, c := range map[string]struct{ body, want string }{
		"shape":  {specShapeNudge(errors.New("x"), []string{"S1"}), want},
		"denial": {specDenialNudge(nil, []string{"S1"}), want},
	} {
		t.Run(name, func(t *testing.T) {
			if !strings.Contains(c.body, c.want) {
				t.Fatalf("nudge lacks %q: %s", c.want, c.body)
			}
		})
	}
}

func TestSpecShapeNudgeNamesFindingLines(t *testing.T) {
	for name, body := range map[string]string{"shape": specShapeNudge(errors.New("x"), []string{"S1"}), "denial": specDenialNudge(nil, []string{"S1"})} {
		t.Run(name, func(t *testing.T) {
			if !strings.Contains(body, "Finding:") {
				t.Fatalf("nudge lacks Finding: %s", body)
			}
		})
	}
}

func TestParseSpecCheckMatchesAnIdIgnoringCase(t *testing.T) {
	report := "## Slice S374\nReady\n\n## Slice s375\nReady\n\n## Owner needed\n\nnone\n"
	verdicts, err := ParseSpecCheck(report, []string{"s374", "S375"})
	if err != nil {
		t.Fatalf("error %v", err)
	}
	if len(verdicts) != 2 || verdicts[0].Item != "s374" || verdicts[1].Item != "S375" {
		t.Errorf("verdicts %+v", verdicts)
	}
	dup := "## Slice S374\nReady\n\n## Slice s374\nReady\n\n## Owner needed\n\nnone\n"
	if _, err := ParseSpecCheck(dup, []string{"s374"}); err == nil {
		t.Error("two sections for one id in different case were accepted")
	}
}

// S406: the orchestrator-run list is a section of its own; it is no question and
// no part of a slice's verdict.
func TestParseSpecCheckIgnoresTheOrchestratorRunSection(t *testing.T) {
	report := "## Slice S374\nReady\n\n## Slice S375\nReady\n\n## Orchestrator-run Check commands\n\n- S374: go test ./... | tee out\n\n## Owner needed\n\nnone\n"
	verdicts, err := ParseSpecCheck(report, []string{"S374", "S375"})
	if err != nil {
		t.Fatalf("error %v", err)
	}
	if len(verdicts) != 2 || !verdicts[0].Ready || !verdicts[1].Ready {
		t.Errorf("verdicts %+v, want both Ready", verdicts)
	}
}

func TestParseOwnerQuestionsReadsEveryBlock(t *testing.T) {
	body := `Some context.

Question: One?
Options:
1. a: A
2. b: B
Recommend: 1 - because
Decision key: area.one

Question: Two?
Options:
1. c: C
2. d: D
Recommend: 2 - since
`
	blocks, err := ParseOwnerQuestions(body)
	if err != nil {
		t.Fatal(err)
	}
	if len(blocks) != 2 {
		t.Fatalf("blocks: %+v", blocks)
	}
	if blocks[0].Key != "area.one" || blocks[0].Ask.Title != "One?" || blocks[1].Key != "" || blocks[1].Ask.Title != "Two?" || blocks[1].Ask.Recommend != 2 {
		t.Errorf("blocks: %+v", blocks)
	}
	if strings.Contains(blocks[0].Text, "Two?") || strings.Contains(blocks[0].Text, "Some context") || !strings.Contains(blocks[0].Text, "Decision key: area.one") {
		t.Errorf("raw text of block 0: %q", blocks[0].Text)
	}
}

func TestSpecCheckCriteriaExampleBlockParses(t *testing.T) {
	p, err := roles.Prompt("spec-check")
	if err != nil {
		t.Fatal(err)
	}
	_, report, _ := strings.Cut(p, "\n## Report\n")
	var example string
	for _, part := range strings.Split(report, "```text\n")[1:] {
		block, _, _ := strings.Cut(part, "```")
		if strings.Contains(block, "1. tighten:") {
			example = block
			break
		}
	}
	if example == "" {
		t.Fatal("spec-check report has no worked vague-Check question block")
	}
	blocks, err := ParseOwnerQuestions(example)
	if err != nil {
		t.Fatal(err)
	}
	if len(blocks) != 1 {
		t.Fatalf("got %d questions, want one", len(blocks))
	}
	q := blocks[0]
	if q.Key != "" {
		t.Errorf("slice criteria question has decision key %q", q.Key)
	}
	want := &OwnerQuestion{
		Title: "How should this slice's vague Check say when it is done?",
		Options: []Option{
			{Label: "tighten", Summary: "replace \"works\" with `go test ./...`; done when it exits 0 with all tests passing"},
			{Label: "human check", Summary: "mark the item [HUMAN CHECK] and state what the owner looks at and what they should see"},
			{Label: "as written", Summary: "accept the Check as written"},
		},
		Recommend: 1,
		Reason:    "the proposed command and expected result make done verifiable",
	}
	if !reflect.DeepEqual(q.Ask, want) {
		t.Errorf("criteria question = %+v, want %+v", q.Ask, want)
	}
}

// S288 (owner decision 2026-11-07): spec-check question blocks get the same
// leniency as an owner finding.
func TestParseOwnerQuestionsKeepsContextAndMarkers(t *testing.T) {
	body := `Question: One?
The first reason.
- Options:
  - 1. a: A
  - 2. b: B
- Recommend: 1 - because
A closing remark.
Decision key: area.one

Question: Two?
Options:
1. c: C
2. d: D
Recommend: 2 - since
`
	blocks, err := ParseOwnerQuestions(body)
	if err != nil || len(blocks) != 2 {
		t.Fatalf("blocks: %+v, %v", blocks, err)
	}
	q := blocks[0]
	if q.Key != "area.one" || q.Ask.Title != "One?" || len(q.Ask.Options) != 2 || q.Ask.Options[1].Label != "b" || q.Ask.Reason != "because" {
		t.Errorf("block 0: %+v", q)
	}
	for _, want := range []string{"The first reason.", "A closing remark."} {
		if !strings.Contains(q.Text, want) {
			t.Errorf("block 0 text lacks %q: %q", want, q.Text)
		}
	}
	if strings.Contains(q.Text, "Two?") || blocks[1].Ask.Recommend != 2 {
		t.Errorf("blocks bled into each other: %+v", blocks)
	}
	if _, err := ParseOwnerQuestions("Question: One?\nOptions:\n1. a: A\nIn between.\n2. b: B\nRecommend: 1 - x\n"); err == nil {
		t.Error("context between options accepted")
	}
}

func TestParseOwnerQuestionsRefusals(t *testing.T) {
	good := "Question: One?\nOptions:\n1. a: A\n2. b: B\nRecommend: 1 - x\n"
	for name, body := range map[string]string{
		"none":              "none",
		"no block":          "just words",
		"dup key":           good + "Decision key: a.b\nDecision key: a.c\n",
		"bad key":           good + "Decision key: Not A Key\n",
		"one bad of two":    good + "\nQuestion: Two?\nOptions:\n1. a: A\nRecommend: 1 - x\n",
		"duplicate labels":  "Question: T\nOptions:\n1. a: A\n2. a: B\nRecommend: 1 - x\n",
		"recommend too big": "Question: T\nOptions:\n1. a: A\n2. b: B\nRecommend: 3 - x\n",
	} {
		if _, err := ParseOwnerQuestions(body); err == nil {
			t.Errorf("%s: no error", name)
		}
	}
	if blocks, err := ParseOwnerQuestions(good); err != nil || len(blocks) != 1 {
		t.Errorf("good: %v %+v", err, blocks)
	}
}

func TestSpecFingerprintFollowsTheSpecOnly(t *testing.T) {
	a := specSliceJSON("S10", "ten")
	sameSpec := strings.Replace(a, `"status":"ready"`, `"status":"started","claim":{"owner":"x"}`, 1)
	otherSpec := specSliceJSON("S10", "ten, changed")
	fa, err := SpecFingerprint([]byte(a))
	if err != nil {
		t.Fatal(err)
	}
	fs, _ := SpecFingerprint([]byte(sameSpec))
	fo, _ := SpecFingerprint([]byte(otherSpec))
	if fa != fs {
		t.Error("a change of status or claim changed the fingerprint")
	}
	if fa == fo {
		t.Error("a change of a section did not change the fingerprint")
	}
	if _, err := SpecFingerprint([]byte(`{"id":"S10"}`)); err == nil {
		t.Error("an item without a slice has no spec to fingerprint")
	}
	if _, err := SpecFingerprint([]byte(`nope`)); err == nil {
		t.Error("bad JSON")
	}
}

func TestSpecFingerprintNoSpecIsASentinel(t *testing.T) {
	for _, raw := range []string{`{"id":"S10","slice":null}`, `{"id":"S10"}`} {
		if _, err := SpecFingerprint([]byte(raw)); !errors.Is(err, ErrNoSpec) {
			t.Errorf("%s: error %v, want ErrNoSpec", raw, err)
		}
	}
	for _, raw := range []string{`nope`, `{"slice":`} {
		_, err := SpecFingerprint([]byte(raw))
		if err == nil || errors.Is(err, ErrNoSpec) {
			t.Errorf("%s: error %v, want a malformed JSON error that is not ErrNoSpec", raw, err)
		}
	}
}

func TestSpecCheckIsAReadOnlyRole(t *testing.T) {
	p, err := ResolvePermission(registry.Project{}, RoleSpecCheck)
	if err != nil || !p.ReadOnly || !reflect.DeepEqual(p.Allow, SpecTrackerReads()) {
		t.Fatalf("%+v %v", p, err)
	}
	_, err = ResolvePermission(registry.Project{Permissions: map[string]registry.Permission{RoleSpecCheck: {Allow: []string{"Bash(rm *)"}}}}, RoleSpecCheck)
	if err == nil {
		t.Error("a registry allowlist for the spec check must be refused")
	}
}

// answerHarness answers the slicer edit and the adj calls of a recording.
func answerHarness(t *testing.T, editExit int) *harness {
	t.Helper()
	h := newHarness(t, func(o *harnessOpts) {
		o.routesFor = func(P, W string) []clitest.Route {
			edit := clitest.Route{Tool: "slicer", Args: []string{"edit", "S11"}, Prefix: true, Stdout: `{"id":"S11"}`}
			if editExit != 0 {
				edit.Stdout, edit.Stderr, edit.Exit = "", `{"error":{"code":"usage","message":"no such section"}}`, editExit
			}
			return []clitest.Route{
				edit,
				{Tool: "adj", Args: []string{"check"}, Prefix: true, Stdout: `{"result":"not found"}`},
				{Tool: "adj", Args: []string{"ask"}, Prefix: true, Stdout: "42\n"},
				{Tool: "adj", Args: []string{"decide"}, Prefix: true, Stdout: "42\n"},
			}
		}
	})
	h.deps.Adj = adjcli.Client{Bin: h.fake.Bin("adj")}
	return h
}

func answerConfig(h *harness, adj bool, by string) SpecAnswerConfig {
	_, rest, _ := strings.Cut(specReport, "## Slice S11\n")
	body, _, _ := strings.Cut(rest, "## Owner needed")
	qs, err := ParseOwnerQuestions(body)
	if err != nil {
		panic(err)
	}
	return SpecAnswerConfig{Project: h.proj, Item: "S11", Questions: qs, Adj: adj, By: by,
		Answers: []string{"memory: rebuilt at each start", "  --extra\n"}}
}

func TestRecordSpecAnswersAppendsToTheImplementSection(t *testing.T) {
	h := answerHarness(t, 0)
	para, notices, err := RecordSpecAnswers(context.Background(), h.deps, answerConfig(h, false, ""))
	if err != nil || len(notices) != 0 {
		t.Fatalf("%v %v", notices, err)
	}
	wantPara := "Owner decisions (2026-10-19):\nWhich store holds the index? -> memory: rebuilt at each start [cache.index-store].\nWhat names the flag? -> --extra."
	if para != wantPara {
		t.Errorf("paragraph %q, want %q", para, wantPara)
	}
	edits := h.calls("slicer", "edit")
	if len(edits) != 1 {
		t.Fatalf("edits: %v", edits)
	}
	want := []string{"edit", "S11", "--section", "Implement", "--append",
		"--text=Owner decisions (2026-10-19):\nWhich store holds the index? -> memory: rebuilt at each start [cache.index-store].\nWhat names the flag? -> --extra.",
		"--render", "--json", "--lean", "--root", h.P}
	if !reflect.DeepEqual(edits[0], want) {
		t.Errorf("edit args:\n%q\nwant\n%q", edits[0], want)
	}
	if n := len(h.fake.CallsTo("adj")); n != 0 {
		t.Errorf("%d adj calls with filing off", n)
	}
}

func TestRecordSpecAnswersFilesOnlyKeyedQuestionsInAdj(t *testing.T) {
	h := answerHarness(t, 0)
	_, notices, err := RecordSpecAnswers(context.Background(), h.deps, answerConfig(h, true, "jon"))
	if err != nil {
		t.Fatal(err)
	}
	if len(notices) != 1 || notices[0] != "filed in adj: cache.index-store (adj 42)" {
		t.Errorf("notices: %v", notices)
	}
	var verbs []string
	for _, c := range h.fake.CallsTo("adj") {
		verbs = append(verbs, c.Args[0])
	}
	if !reflect.DeepEqual(verbs, []string{"check", "ask", "decide"}) {
		t.Errorf("adj calls: %v", verbs)
	}
	decide := h.calls("adj", "decide")[0]
	if !strings.Contains(join(decide), "--text memory: rebuilt at each start") || !strings.Contains(join(decide), "--by jon") {
		t.Errorf("decide: %v", decide)
	}
	// The why names the date and the slice the question came from.
	if !strings.Contains(join(decide), "--why Answered in ork on 2026-10-19: Which store holds the index? (S11)") {
		t.Errorf("decide why: %v", decide)
	}
	ask := h.calls("adj", "ask")[0]
	if !strings.Contains(join(ask), "--ref S11") || !strings.Contains(join(ask), "--key cache.index-store") {
		t.Errorf("ask: %v", ask)
	}
	// The slice is edited before anything goes to adj.
	all := h.fake.Calls()
	if all[len(all)-4].Tool != "slicer" {
		t.Errorf("order: %+v", all)
	}
}

func TestRecordSpecAnswersWithoutAnAuthorKeepsTheSliceEditAndSaysWhy(t *testing.T) {
	h := answerHarness(t, 0)
	_, notices, err := RecordSpecAnswers(context.Background(), h.deps, answerConfig(h, true, " "))
	if err != nil {
		t.Fatal(err)
	}
	if len(notices) != 1 || !strings.Contains(notices[0], "no owner set; run ork settings set --owner NAME") || len(h.fake.CallsTo("adj")) != 0 || len(h.calls("slicer", "edit")) != 1 {
		t.Errorf("notices %v, adj calls %v", notices, h.fake.CallsTo("adj"))
	}
}

// With two keyed questions and no owner there is one notice, not one for each
// key, and it names both keys (S314, *proposed*).
func TestRecordSpecAnswersWithoutAnOwnerSaysItOnceForAllKeys(t *testing.T) {
	h := answerHarness(t, 0)
	cfg := answerConfig(h, true, "")
	cfg.Questions[1].Key = "cli.flag-name"
	_, notices, err := RecordSpecAnswers(context.Background(), h.deps, cfg)
	if err != nil {
		t.Fatal(err)
	}
	if len(notices) != 1 || !strings.Contains(notices[0], "cache.index-store") || !strings.Contains(notices[0], "cli.flag-name") {
		t.Errorf("notices: %q", notices)
	}
	if len(h.fake.CallsTo("adj")) != 0 || len(h.calls("slicer", "edit")) != 1 {
		t.Errorf("adj calls %v, slicer edits %v", h.fake.CallsTo("adj"), h.calls("slicer", "edit"))
	}
}

// Only an option the owner picked is filed: free text on a keyed question is
// recorded in the slice and not filed as an option decision (S314, *proposed*).
func TestRecordSpecAnswersDoesNotFileFreeText(t *testing.T) {
	h := answerHarness(t, 0)
	cfg := answerConfig(h, true, "jon")
	cfg.Answers[0] = "keep it in a sqlite file"
	_, notices, err := RecordSpecAnswers(context.Background(), h.deps, cfg)
	if err != nil {
		t.Fatal(err)
	}
	if n := len(h.fake.CallsTo("adj")); n != 0 {
		t.Errorf("%d adj calls for a free-text answer: %v", n, h.fake.CallsTo("adj"))
	}
	if len(notices) != 1 || !strings.Contains(notices[0], "not filed in adj: cache.index-store") || !strings.Contains(notices[0], "free text") {
		t.Errorf("notices: %q", notices)
	}
	if edits := h.calls("slicer", "edit"); len(edits) != 1 || !strings.Contains(join(edits[0]), "keep it in a sqlite file") {
		t.Errorf("the answer is not recorded in the slice: %v", edits)
	}
}

func TestResolveOwnerPrefersTheEnvironmentThenTheSetting(t *testing.T) {
	for _, tc := range []struct{ env, setting, want string }{
		{"Env Owner", "Set Owner", "Env Owner"},
		{"  ", "Set Owner", "Set Owner"},
		{"", " Set Owner ", "Set Owner"},
		{"", "", ""},
		{" ", " ", ""},
	} {
		if got := ResolveOwner(tc.env, tc.setting); got != tc.want {
			t.Errorf("ResolveOwner(%q, %q) = %q, want %q", tc.env, tc.setting, got, tc.want)
		}
	}
}

func TestRecordSpecAnswersStopsAtASliceEditFailure(t *testing.T) {
	h := answerHarness(t, 2)
	_, _, err := RecordSpecAnswers(context.Background(), h.deps, answerConfig(h, true, "jon"))
	if err == nil || !strings.Contains(err.Error(), "no such section") {
		t.Fatalf("error %v", err)
	}
	if n := len(h.fake.CallsTo("adj")); n != 0 {
		t.Errorf("%d adj calls after a failed edit", n)
	}
}

func TestRecordSpecAnswersNeedsOneAnswerForEachQuestion(t *testing.T) {
	h := answerHarness(t, 0)
	for name, answers := range map[string][]string{"short": {"x"}, "long": {"x", "y", "z"}, "blank": {"x", "  "}} {
		cfg := answerConfig(h, false, "")
		cfg.Answers = answers
		if _, _, err := RecordSpecAnswers(context.Background(), h.deps, cfg); err == nil {
			t.Errorf("%s: no error", name)
		}
	}
	if n := len(h.fake.Calls()); n != 0 {
		t.Errorf("%d calls for refused answers", n)
	}
}

// S730: the value rules of an answer are one function, shared by the run's
// --answer and the spec draft's.
func TestResolveSpecAnswer(t *testing.T) {
	qs := answerConfig(answerHarness(t, 0), false, "").Questions
	withOptions, plain := qs[0], SpecQuestion{Text: "Which?"}
	for _, tc := range []struct{ value, want string }{
		{"2", "memory: rebuilt at each start"},
		{" 1 ", "file: one JSON file"},
		{"memory", "memory: rebuilt at each start"},
		{"FILE", "file: one JSON file"},
		{"  Memory ", "memory: rebuilt at each start"},
		{"keep it   in sqlite", "keep it in sqlite"},
	} {
		got, err := ResolveSpecAnswer(withOptions, tc.value)
		if err != nil || got != tc.want {
			t.Errorf("ResolveSpecAnswer(%q) = %q, %v; want %q", tc.value, got, err, tc.want)
		}
	}
	for _, value := range []string{"0", "3", "-1", "99999999999999999999999999"} {
		_, err := ResolveSpecAnswer(withOptions, value)
		var rangeErr *AnswerRangeError
		if !errors.As(err, &rangeErr) || rangeErr.Max != 2 || err.Error() != "answer must be 1-2 or text" {
			t.Errorf("ResolveSpecAnswer(%q) error %v, want a range error for 1-2", value, err)
		}
	}
	for _, q := range []SpecQuestion{withOptions, plain} {
		for _, value := range []string{"", "  \n "} {
			if _, err := ResolveSpecAnswer(q, value); !errors.Is(err, ErrEmptyAnswer) {
				t.Errorf("ResolveSpecAnswer(%q) error %v, want ErrEmptyAnswer", value, err)
			}
		}
	}
	// A question with no options takes the text as it is, digits included.
	for value, want := range map[string]string{" free   text ": "free text", "2": "2", "0": "0"} {
		if got, err := ResolveSpecAnswer(plain, value); err != nil || got != want {
			t.Errorf("ResolveSpecAnswer(plain, %q) = %q, %v; want %q", value, got, err, want)
		}
	}
}

// decidedAnswerHarness is answerHarness with adj already holding the key as
// decided.
func decidedAnswerHarness(t *testing.T) *harness {
	t.Helper()
	h := newHarness(t, func(o *harnessOpts) {
		o.routes = []clitest.Route{adjCheckRoute("cache.index-store", adjHolds("decided", 77, "cache.index-store"))}
		o.routesFor = func(P, W string) []clitest.Route {
			return []clitest.Route{
				{Tool: "adj", Args: []string{"ask"}, Prefix: true, Stdout: "42\n"},
				{Tool: "adj", Args: []string{"decide"}, Prefix: true, Stdout: "42\n"},
			}
		}
	})
	h.deps.Adj = adjcli.Client{Bin: h.fake.Bin("adj")}
	return h
}

func adjVerbs(h *harness) []string {
	var verbs []string
	for _, c := range h.fake.CallsTo("adj") {
		verbs = append(verbs, c.Args[0])
	}
	return verbs
}

func TestFileSpecAnswersFilesPickedOptions(t *testing.T) {
	ctx := context.Background()
	picked := FiledAnswer{Title: "Which store holds the index?", Key: "cache.index-store", Answer: "memory: rebuilt at each start"}
	flag := FiledAnswer{Title: "What names the flag?", Answer: "--extra"}

	h := answerHarness(t, 0)
	filed, notices := FileSpecAnswers(ctx, h.deps, answerConfig(h, true, "jon"))
	picked.ID = 42
	if want := []FiledAnswer{picked, flag}; !reflect.DeepEqual(filed, want) {
		t.Errorf("filed %+v, want %+v", filed, want)
	}
	if want := []string{"filed in adj: cache.index-store (adj 42)"}; !reflect.DeepEqual(notices, want) {
		t.Errorf("notices %q, want %q", notices, want)
	}
	if want := []string{"check", "ask", "decide"}; !reflect.DeepEqual(adjVerbs(h), want) {
		t.Errorf("adj calls %v, want %v", adjVerbs(h), want)
	}
	decide, ask := join(h.calls("adj", "decide")[0]), join(h.calls("adj", "ask")[0])
	for _, want := range []string{"--text memory: rebuilt at each start", "--by jon", "--why Answered in ork on 2026-10-19: Which store holds the index? (S11)"} {
		if !strings.Contains(decide, want) {
			t.Errorf("decide lacks %q: %s", want, decide)
		}
	}
	if !strings.Contains(ask, "--ref S11") || !strings.Contains(ask, "--key cache.index-store") || !strings.Contains(ask, "--by jon") {
		t.Errorf("ask: %s", ask)
	}
	// It files and writes nothing to the spec.
	if edits := h.calls("slicer", "edit"); len(edits) != 0 {
		t.Errorf("slicer edits: %v", edits)
	}

	t.Run("decided key is not changed", func(t *testing.T) {
		h := decidedAnswerHarness(t)
		filed, notices := FileSpecAnswers(ctx, h.deps, answerConfig(h, true, "jon"))
		picked.ID = 77
		// The key was already decided, so the answer is marked Already (S2227).
		decided := picked
		decided.Already = true
		if want := []FiledAnswer{decided, flag}; !reflect.DeepEqual(filed, want) {
			t.Errorf("filed %+v, want %+v", filed, want)
		}
		if want := []string{"already decided in adj: cache.index-store (adj 77); not changed"}; !reflect.DeepEqual(notices, want) {
			t.Errorf("notices %q, want %q", notices, want)
		}
		if want := []string{"check"}; !reflect.DeepEqual(adjVerbs(h), want) {
			t.Errorf("adj calls %v, want %v", adjVerbs(h), want)
		}
	})
	t.Run("free text is not filed", func(t *testing.T) {
		h := answerHarness(t, 0)
		cfg := answerConfig(h, true, "jon")
		cfg.Answers[0] = "keep it in a sqlite file"
		filed, notices := FileSpecAnswers(ctx, h.deps, cfg)
		if filed[0].ID != 0 || filed[0].Answer != "keep it in a sqlite file" || filed[0].Key != "cache.index-store" {
			t.Errorf("filed %+v", filed[0])
		}
		if want := []string{"not filed in adj: cache.index-store (free text answer, not one of the options)"}; !reflect.DeepEqual(notices, want) {
			t.Errorf("notices %q, want %q", notices, want)
		}
		if n := len(h.fake.CallsTo("adj")); n != 0 {
			t.Errorf("%d adj calls for free text", n)
		}
	})
	t.Run("no owner", func(t *testing.T) {
		h := answerHarness(t, 0)
		filed, notices := FileSpecAnswers(ctx, h.deps, answerConfig(h, true, " "))
		if filed[0].ID != 0 || filed[0].Answer != "memory: rebuilt at each start" {
			t.Errorf("filed %+v", filed[0])
		}
		if len(notices) != 1 || !strings.Contains(notices[0], "no owner set; run ork settings set --owner NAME (not filed in adj: cache.index-store)") {
			t.Errorf("notices %q", notices)
		}
		if n := len(h.fake.CallsTo("adj")); n != 0 {
			t.Errorf("%d adj calls with no owner", n)
		}
	})
	t.Run("adj off", func(t *testing.T) {
		h := answerHarness(t, 0)
		filed, notices := FileSpecAnswers(ctx, h.deps, answerConfig(h, false, "jon"))
		if len(filed) != 2 || filed[0].ID != 0 || len(notices) != 0 || len(h.fake.CallsTo("adj")) != 0 {
			t.Errorf("filed %+v, notices %q, adj calls %v", filed, notices, h.fake.CallsTo("adj"))
		}
	})
	t.Run("adj failure", func(t *testing.T) {
		h := newHarness(t, func(o *harnessOpts) {
			o.routes = []clitest.Route{{Tool: "adj", Args: []string{"check"}, Prefix: true, Stderr: "adj: store locked", Exit: 1}}
		})
		h.deps.Adj = adjcli.Client{Bin: h.fake.Bin("adj")}
		filed, notices := FileSpecAnswers(ctx, h.deps, answerConfig(h, true, "jon"))
		if filed[0].ID != 0 || len(notices) != 1 || !strings.Contains(notices[0], "not filed in adj: cache.index-store: ") || !strings.Contains(notices[0], "store locked") {
			t.Errorf("filed %+v, notices %q", filed, notices)
		}
	})
}

// The owner's decisions reach every role of a run: the worktree's own copy of
// the spec lacks the paragraph that the main checkout got (S116).
func TestOwnerDecisionsReachEveryRoleBrief(t *testing.T) {
	h := newHarness(t)
	h.cfg.Decisions = "Owner decisions (2026-10-26): Which store? -> memory: rebuilt [cache.index-store]."
	e := h.start()
	rec := requireState(t, e, runrec.StateAwaitingApproval)
	if rec.Decisions != h.cfg.Decisions {
		t.Errorf("record decisions %q", rec.Decisions)
	}
	reqs := h.runner.requests()
	if len(reqs) < 3 {
		t.Fatalf("%d role rounds", len(reqs))
	}
	for _, r := range reqs {
		if !strings.Contains(r.Brief, "## Owner decisions\n\n"+h.cfg.Decisions) {
			t.Errorf("%s brief lacks the decisions section", r.Role)
		}
	}
}

func TestARunWithoutDecisionsHasNoDecisionsSection(t *testing.T) {
	h := newHarness(t)
	h.start()
	for _, r := range h.runner.requests() {
		if strings.Contains(r.Brief, "Owner decisions") {
			t.Errorf("%s brief has a decisions section", r.Role)
		}
	}
}

func TestCheckRerunsOnceWhenMainMovesDuringTheCheck(t *testing.T) {
	for _, keepsMoving := range []bool{false, true} {
		t.Run(fmt.Sprint(keepsMoving), func(t *testing.T) {
			heads := []clitest.Reply{{Stdout: "a"}, {Stdout: "b"}, {Stdout: "b"}, {Stdout: "b"}}
			if keepsMoving {
				heads[3].Stdout = "c"
			}
			h := specHarnessHead(t, heads, "", " M a.go\n", "", "")
			res, err := RunSpecCheck(context.Background(), h.deps, specConfig(h, t))
			if keepsMoving {
				if err == nil || !strings.Contains(err.Error(), "main moved") || res != nil {
					t.Fatalf("result %+v, error %v", res, err)
				}
			} else if err != nil || res == nil {
				t.Fatalf("retry failed: %v", err)
			}
			if n := len(h.runner.requests()); n != 2 {
				t.Fatalf("%d attempts, want 2", n)
			}
		})
	}
}

func TestCheckRerunsOnceOnAShapeError(t *testing.T) {
	for _, alwaysBad := range []bool{false, true} {
		t.Run(fmt.Sprint(alwaysBad), func(t *testing.T) {
			h := specHarness(t)
			h.runner.script = func(req Request, n int) (Result, error) {
				report := specReport
				if n == 0 || alwaysBad {
					report = "Malformed report"
				}
				return Result{Exit: ExitOK, Report: report}, nil
			}
			res, err := RunSpecCheck(context.Background(), h.deps, specConfig(h, t))
			if alwaysBad {
				var se *ShapeError
				if !errors.As(err, &se) || res != nil {
					t.Fatalf("result %+v, error %v", res, err)
				}
			} else if err != nil || res == nil {
				t.Fatalf("retry failed: %v", err)
			}
			if n := len(h.runner.requests()); n != 2 {
				t.Fatalf("%d attempts, want 2", n)
			}
		})
	}
}

func TestOwnerNeededTextIsKept(t *testing.T) {
	h := specHarness(t)
	h.runner.script = func(req Request, n int) (Result, error) {
		return Result{Exit: ExitOK, Report: strings.Replace(specReport, "\nnone\n", "\nConfirm the rollout window with the owner.\n", 1)}, nil
	}
	res, err := RunSpecCheck(context.Background(), h.deps, specConfig(h, t))
	if err != nil {
		t.Fatal(err)
	}
	b, err := json.Marshal(res)
	if err != nil || !strings.Contains(string(b), "Confirm the rollout window with the owner.") {
		t.Fatalf("owner text dropped: %s %v", b, err)
	}
}

func TestSpecOwnerText(t *testing.T) {
	const fence = "```"
	for _, tc := range []struct {
		name string
		body []string
		want string
	}{
		{"none then fence and prose", []string{"none", fence, "", "Reading the code closed these gaps."}, ""},
		{"fenced None.", []string{fence + "text", "None.", fence}, ""},
		{"text then fence", []string{"Slice S2 could not be read.", fence}, "Slice S2 could not be read."},
		{"plain text", []string{"Confirm the rollout window with the owner."}, "Confirm the rollout window with the owner."},
		{"empty", nil, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := SpecOwnerText(strings.Join(tc.body, "\n")); got != tc.want {
				t.Errorf("SpecOwnerText(%q) = %q, want %q", tc.body, got, tc.want)
			}
		})
	}
}

func TestSpecOwnerNeededNoneWithTrailingTextIsNone(t *testing.T) {
	h := specHarness(t)
	h.runner.script = func(req Request, n int) (Result, error) {
		return Result{Exit: ExitOK, Report: strings.Replace(specReport, "\nnone\n", "\nnone\n```\n\nReading the code closed these gaps. None needs an owner decision.\n", 1)}, nil
	}
	cfg := specConfig(h, t)
	res, err := RunSpecCheck(context.Background(), h.deps, cfg)
	if err != nil {
		t.Fatal(err)
	}
	if res.OwnerNeeded != "" {
		t.Fatalf("owner text %q, want none", res.OwnerNeeded)
	}
	saved, err := os.ReadFile(filepath.Join(cfg.Dir, "spec-check.md"))
	if err != nil || !strings.Contains(string(saved), "Reading the code closed these gaps.") {
		t.Fatalf("saved report lost the prose: %q %v", saved, err)
	}
}

func TestMovingMainDoesNotRetryAPermissionDenial(t *testing.T) {
	h := specHarnessHead(t, []clitest.Reply{{Stdout: "a"}, {Stdout: "b"}})
	h.runner.script = func(req Request, n int) (Result, error) {
		return Result{Exit: ExitError, Denials: []runrec.DeniedCommand{{Tool: "Bash", Command: "blocked command"}}}, nil
	}
	_, err := RunSpecCheck(context.Background(), h.deps, specConfig(h, t))
	if err == nil || !strings.Contains(err.Error(), "permission denied") || len(h.runner.requests()) != 1 {
		t.Fatalf("denial retried: %v (%d attempts)", err, len(h.runner.requests()))
	}
}

func TestSpecCheckRetriesStatusChangesOutsideTheRole(t *testing.T) {
	for _, again := range []bool{false, true} {
		t.Run(fmt.Sprint(again), func(t *testing.T) {
			statuses := []string{"", " M outside.go\n", " M outside.go\n", " M outside.go\n", " M outside.go\n"}
			if again {
				statuses[3] = " M another.go\n"
			}
			h := specHarnessStatusReads(t, nil, statuses...)
			res, err := RunSpecCheck(context.Background(), h.deps, specConfig(h, t))
			if again {
				if err == nil || !strings.Contains(err.Error(), "retry") || !strings.Contains(err.Error(), "Check again") || !strings.Contains(err.Error(), "the main checkout changed outside the check of S10, S11") {
					t.Fatalf("second change: %v", err)
				}
			} else if err != nil || res == nil {
				t.Fatalf("external status change failed: %v", err)
			}
		})
	}
}

func TestSpecCheckRetryFailureExplainsRecovery(t *testing.T) {
	for _, shape := range []bool{false, true} {
		t.Run(fmt.Sprint(shape), func(t *testing.T) {
			h := specHarnessHead(t, []clitest.Reply{{Stdout: "a"}, {Stdout: "b"}, {Stdout: "b"}, {Stdout: "c"}})
			if shape {
				h = specHarness(t)
				h.runner.script = func(Request, int) (Result, error) { return Result{Exit: ExitOK, Report: "bad shape"}, nil }
			}
			_, err := RunSpecCheck(context.Background(), h.deps, specConfig(h, t))
			if err == nil || !strings.Contains(err.Error(), "retry") || !strings.Contains(err.Error(), "Check again") {
				t.Fatalf("unhelpful retry failure: %v", err)
			}
		})
	}
}

// S266: a report-shape failure or a denied read command resumes the spec
// check's own session once, with the error and the expected forms, before the
// check gives up.

// resumeScript answers the first round with first and every later round with
// the good report; it records nothing itself (the harness keeps the requests).
func resumeScript(first Result) func(Request, int) (Result, error) {
	return func(req Request, n int) (Result, error) {
		if n == 0 {
			return first, nil
		}
		return Result{Exit: ExitOK, Session: "sess-2", Report: specReport}, nil
	}
}

func TestSpecCheckResumesTheSameSessionOnAShapeError(t *testing.T) {
	h := specHarness(t)
	h.runner.script = resumeScript(Result{Exit: ExitOK, Session: "sess-1", Report: "## Slice S10\nReady\n\n## Slice S11\nLooks fine to me.\n\n## Owner needed\n\nnone\n"})
	res, err := RunSpecCheck(context.Background(), h.deps, specConfig(h, t))
	if err != nil || res == nil || len(res.Verdicts) != 2 {
		t.Fatalf("result %+v, error %v", res, err)
	}
	reqs := h.runner.requests()
	if len(reqs) != 2 {
		t.Fatalf("%d rounds, want the first and one resume", len(reqs))
	}
	first, second := reqs[0], reqs[1]
	if first.Resume != "" {
		t.Errorf("the first round resumed %q", first.Resume)
	}
	if second.Resume != "sess-1" {
		t.Errorf("the second round resumed %q, want sess-1", second.Resume)
	}
	if second.Role != RoleSpecCheck || !second.ReadOnly || !reflect.DeepEqual(second.Allowlist, SpecTrackerReads()) || second.Worktree != h.P {
		t.Errorf("resumed request: %+v", second)
	}
	if second.Vendor != first.Vendor || second.Model != first.Model || second.Effort != first.Effort {
		t.Errorf("the resume changed the row: %+v vs %+v", second, first)
	}
	for _, want := range []string{"S11: write Ready, or question blocks that start with Question:", "Ready", "Question:", "## Owner needed", "final message"} {
		if !strings.Contains(second.Brief, want) {
			t.Errorf("nudge lacks %q:\n%s", want, second.Brief)
		}
	}
	if second.ReportPath != first.ReportPath {
		t.Errorf("report paths differ: %q vs %q", second.ReportPath, first.ReportPath)
	}
}

func TestSpecCheckShapeErrorAfterTheResumeFailsWithoutAStartOver(t *testing.T) {
	h := specHarness(t)
	h.runner.script = func(req Request, n int) (Result, error) {
		if n >= 6 {
			return Result{Exit: ExitError}, nil // a runaway resume loop ends here
		}
		return Result{Exit: ExitOK, Session: fmt.Sprintf("sess-%d", n), Report: "Malformed report"}, nil
	}
	res, err := RunSpecCheck(context.Background(), h.deps, specConfig(h, t))
	var se *ShapeError
	var retried *SpecCheckRetryError
	if res != nil || !errors.As(err, &se) || !errors.As(err, &retried) {
		t.Fatalf("result %+v, error %v", res, err)
	}
	if n := len(h.runner.requests()); n != 2 {
		t.Fatalf("%d rounds, want the first and one resume (no start over)", n)
	}
	msg := err.Error()
	for _, want := range []string{"S10, S11 failed again after ork gave the role its error once: report shape: ", "Check again; the check changes nothing, so a rerun is safe."} {
		if !strings.Contains(msg, want) {
			t.Errorf("message lacks %q: %s", want, msg)
		}
	}
	for _, not := range []string{"spec check", "session", "resumed"} {
		if strings.Contains(msg, not) {
			t.Errorf("message has %q (the CLI prefix already says spec check): %s", not, msg)
		}
	}
}

func TestSpecCheckResumesTheSameSessionOnADeniedCommand(t *testing.T) {
	for _, exit := range []ExitClass{ExitOK, ExitError} {
		t.Run(string(exit), func(t *testing.T) {
			h := specHarness(t)
			h.runner.script = resumeScript(Result{Exit: exit, Session: "sess-1", Denials: []runrec.DeniedCommand{{Tool: "Bash", Command: "rg -n spec | head -20"}}})
			res, err := RunSpecCheck(context.Background(), h.deps, specConfig(h, t))
			if err != nil || res == nil || len(res.Verdicts) != 2 {
				t.Fatalf("result %+v, error %v", res, err)
			}
			reqs := h.runner.requests()
			if len(reqs) != 2 || reqs[1].Resume != "sess-1" || !reqs[1].ReadOnly {
				t.Fatalf("rounds: %+v", reqs)
			}
			for _, want := range []string{"Bash: rg -n spec | head -20", "denied", "one command", "pipe", "final message"} {
				if !strings.Contains(reqs[1].Brief, want) {
					t.Errorf("nudge lacks %q:\n%s", want, reqs[1].Brief)
				}
			}
		})
	}
}

func TestSpecCheckKeepsAValidReportAfterADeniedCommand(t *testing.T) {
	h := specHarness(t)
	h.runner.script = func(Request, int) (Result, error) {
		return Result{Exit: ExitOK, Session: "sess", Report: specReport, Denials: []runrec.DeniedCommand{{Tool: "Bash", Command: "rg x | head"}}}, nil
	}
	res, err := RunSpecCheck(context.Background(), h.deps, specConfig(h, t))
	if err != nil || res == nil || len(res.Verdicts) != 2 {
		t.Fatalf("result %+v, error %v", res, err)
	}
	if n := len(h.runner.requests()); n != 1 {
		t.Fatalf("%d rounds, want 1", n)
	}
	var ends []string
	for _, a := range h.calls("slicer", "relay-run", "step") {
		if j := join(a); strings.Contains(j, "--phase fail") || strings.Contains(j, "--phase done") {
			ends = append(ends, j)
		}
	}
	if len(ends) != 1 || !strings.Contains(ends[0], "--phase done") {
		t.Fatalf("step ends: %q", ends)
	}
}

func TestSpecCheckDeniedAgainAfterTheResumeFails(t *testing.T) {
	h := specHarness(t)
	h.runner.script = func(req Request, n int) (Result, error) {
		if n >= 6 {
			return Result{Exit: ExitError}, nil // a runaway resume loop ends here
		}
		return Result{Exit: ExitOK, Session: fmt.Sprintf("sess-%d", n), Report: "Malformed report", Denials: []runrec.DeniedCommand{{Tool: "Bash", Command: fmt.Sprintf("denied %d", n)}}}, nil
	}
	res, err := RunSpecCheck(context.Background(), h.deps, specConfig(h, t))
	var retried *SpecCheckRetryError
	if res != nil || !errors.As(err, &retried) {
		t.Fatalf("result %+v, error %v", res, err)
	}
	if n := len(h.runner.requests()); n != 2 {
		t.Fatalf("%d rounds, want the first and one resume", n)
	}
	for _, want := range []string{"S10, S11 failed again after ork gave the role its error once: permission denied: Bash: denied 1", "kept using a denied command, such as a pipe", "Check again; the check changes nothing, so a rerun is safe."} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("message lacks %q: %v", want, err)
		}
	}
	if strings.Contains(err.Error(), "exited") || strings.Contains(err.Error(), "spec check") {
		t.Errorf("message keeps jargon: %v", err)
	}
}

func TestSpecCheckResumesOnlyOncePerCheck(t *testing.T) {
	// Round 1 is malformed and is resumed. Round 2 is good, but main moved, so
	// the check starts over. Round 3 is malformed again: the one resume is
	// spent, so the check fails there with no fourth round.
	h := specHarnessHead(t, []clitest.Reply{{Stdout: "a"}, {Stdout: "a"}, {Stdout: "b"}, {Stdout: "b"}, {Stdout: "b"}})
	h.runner.script = func(req Request, n int) (Result, error) {
		report := "Malformed report"
		if n == 1 {
			report = specReport
		}
		return Result{Exit: ExitOK, Session: fmt.Sprintf("sess-%d", n), Report: report}, nil
	}
	res, err := RunSpecCheck(context.Background(), h.deps, specConfig(h, t))
	var se *ShapeError
	if res != nil || !errors.As(err, &se) {
		t.Fatalf("result %+v, error %v", res, err)
	}
	reqs := h.runner.requests()
	if len(reqs) != 3 {
		t.Fatalf("%d rounds, want 3", len(reqs))
	}
	if reqs[0].Resume != "" || reqs[1].Resume != "sess-0" || reqs[2].Resume != "" {
		t.Errorf("resumes: %q %q %q", reqs[0].Resume, reqs[1].Resume, reqs[2].Resume)
	}
}

// Without a session id there is nothing to resume: a shape error starts the
// check over as before, and a denial fails at once.
func TestSpecCheckWithoutASessionCannotResume(t *testing.T) {
	h := specHarness(t)
	h.runner.script = func(req Request, n int) (Result, error) {
		return Result{Exit: ExitOK, Report: "Malformed report"}, nil
	}
	if _, err := RunSpecCheck(context.Background(), h.deps, specConfig(h, t)); err == nil {
		t.Fatal("no error")
	}
	for _, r := range h.runner.requests() {
		if r.Resume != "" || !strings.Contains(r.Brief, "Role: spec-check") {
			t.Errorf("round resumed %q with no session, or sent a nudge in place of the brief", r.Resume)
		}
	}
	if n := len(h.runner.requests()); n != 2 {
		t.Errorf("%d rounds, want the start-over pair", n)
	}
}

// A role that changed the tree is not given another turn (guard: the tree
// check stays ahead of the resume).
func TestSpecCheckDoesNotResumeARoleThatChangedTheTree(t *testing.T) {
	for name, report := range map[string]string{"shape": "Malformed report", "denial": specReport} {
		t.Run(name, func(t *testing.T) {
			h := specHarness(t, "", " M edited.go\n")
			h.runner.script = func(req Request, n int) (Result, error) {
				res := Result{Exit: ExitOK, Session: "sess", Report: report}
				if name == "denial" {
					res.Denials = []runrec.DeniedCommand{{Tool: "Bash", Command: "touch x"}}
				}
				return res, nil
			}
			_, err := RunSpecCheck(context.Background(), h.deps, specConfig(h, t))
			if err == nil {
				t.Fatal("no error")
			}
			if n := len(h.runner.requests()); n != 1 {
				t.Errorf("%d rounds, want 1: %v", n, err)
			}
		})
	}
}

func TestSpecCheckResumeRecordsItsOwnLedgerStep(t *testing.T) {
	h := specHarness(t)
	h.runner.script = resumeScript(Result{Exit: ExitOK, Session: "sess-1", Report: "Malformed report"})
	if _, err := RunSpecCheck(context.Background(), h.deps, specConfig(h, t)); err != nil {
		t.Fatal(err)
	}
	var tasks []string
	for _, s := range h.steps() {
		if s.Role == RoleSpecCheck && s.Phase == "start" {
			tasks = append(tasks, s.Task)
		}
	}
	want := []string{"S10, S11 spec-check", "S10, S11 spec-check resumed with error"}
	if !reflect.DeepEqual(tasks, want) {
		t.Errorf("spec-check steps %q, want %q", tasks, want)
	}
}

// A vendor limit, an auth failure or an unclassified exit is not a malformed
// report or a denied command to talk the role out of: the session is not
// resumed (adj 23: an unclassified exit stops).
func TestSpecCheckDoesNotResumeAnExitThatIsNotAnAnswer(t *testing.T) {
	for _, exit := range []ExitClass{ExitRateLimited, ExitOutOfCredits, ExitAuth, ExitUnclassified} {
		t.Run(string(exit), func(t *testing.T) {
			h := specHarness(t)
			h.runner.script = func(req Request, n int) (Result, error) {
				if n >= 6 {
					return Result{Exit: ExitError}, nil
				}
				return Result{Exit: exit, Session: "sess", Denials: []runrec.DeniedCommand{{Tool: "Bash", Command: "rg x | head"}}}, nil
			}
			if _, err := RunSpecCheck(context.Background(), h.deps, specConfig(h, t)); err == nil {
				t.Fatal("no error")
			}
			for _, r := range h.runner.requests() {
				if r.Resume != "" {
					t.Errorf("resumed %q after exit %s", r.Resume, exit)
				}
			}
			if n := len(h.runner.requests()); n != 1 {
				t.Errorf("%d rounds, want 1", n)
			}
		})
	}
}

func TestSpecCheckNamesAnUnclassifiedCause(t *testing.T) {
	h := specHarness(t)
	h.runner.script = func(Request, int) (Result, error) {
		return Result{Exit: ExitUnclassified, Reason: "model missing"}, nil
	}
	if _, err := RunSpecCheck(context.Background(), h.deps, specConfig(h, t)); err == nil || !strings.Contains(err.Error(), "exited unclassified: model missing") {
		t.Fatalf("error %v", err)
	}
}

// The HEAD guard: a role whose round saw main move is not resumed against the
// stale specs. A malformed report starts the check over (and main moving again
// fails it); a denial still stops at once, as TestMovingMainDoesNotRetryAPermissionDenial
// pins for a role with no session.
func TestSpecCheckDoesNotResumeWhileMainMoves(t *testing.T) {
	for name, tc := range map[string]struct {
		res    Result
		err    string
		rounds int
	}{
		"shape":  {Result{Exit: ExitOK, Session: "sess", Report: "Malformed report"}, "main moved", 2},
		"denial": {Result{Exit: ExitOK, Session: "sess", Report: "Malformed report", Denials: []runrec.DeniedCommand{{Tool: "Bash", Command: "rg x | head"}}}, "permission denied", 1},
	} {
		t.Run(name, func(t *testing.T) {
			h := specHarnessHead(t, []clitest.Reply{{Stdout: "a"}, {Stdout: "b"}, {Stdout: "c"}, {Stdout: "d"}})
			h.runner.script = func(req Request, n int) (Result, error) { return tc.res, nil }
			_, err := RunSpecCheck(context.Background(), h.deps, specConfig(h, t))
			if err == nil || !strings.Contains(err.Error(), tc.err) {
				t.Fatalf("error %v, want %q", err, tc.err)
			}
			reqs := h.runner.requests()
			if len(reqs) != tc.rounds {
				t.Fatalf("%d rounds, want %d", len(reqs), tc.rounds)
			}
			for _, r := range reqs {
				if r.Resume != "" {
					t.Errorf("resumed %q while main moved", r.Resume)
				}
			}
		})
	}
}

// A long list of denied commands is cut in the prompt.
func TestSpecDenialNudgeCapsTheList(t *testing.T) {
	var denials []runrec.DeniedCommand
	for i := 0; i < 13; i++ {
		denials = append(denials, runrec.DeniedCommand{Tool: "Bash", Command: fmt.Sprintf("cmd%02d | head", i)})
	}
	nudge := specDenialNudge(denials, []string{"S10"})
	if !strings.Contains(nudge, "cmd09 | head") || strings.Contains(nudge, "cmd10 | head") || !strings.Contains(nudge, "and 3 more") {
		t.Errorf("nudge:\n%s", nudge)
	}
}

// The refused first round is a failed ledger step with a short reason, so the
// run tree explains the second spec-check row.
func TestSpecCheckRecordsTheRefusedRoundAsAFailedStep(t *testing.T) {
	for name, tc := range map[string]struct {
		first Result
		want  string
	}{
		"shape":                     {Result{Exit: ExitOK, Session: "sess-1", Report: "Malformed report"}, "report shape"},
		"denial":                    {Result{Exit: ExitOK, Session: "sess-1", Report: "Malformed report", Denials: []runrec.DeniedCommand{{Tool: "Bash", Command: "rg x | head"}}}, "denied: Bash: rg x | head"},
		"denial with an error exit": {Result{Exit: ExitError, Session: "sess-1", Denials: []runrec.DeniedCommand{{Tool: "Bash", Command: "rg x | head"}}}, "denied: Bash: rg x | head"},
		"long denial":               {Result{Exit: ExitOK, Session: "sess-1", Report: "Malformed report", Denials: []runrec.DeniedCommand{{Tool: "Bash", Command: strings.Repeat("a", 200)}}}, "denied: Bash: " + strings.Repeat("a", 63) + "..."},
	} {
		t.Run(name, func(t *testing.T) {
			h := specHarness(t)
			h.runner.script = resumeScript(tc.first)
			if _, err := RunSpecCheck(context.Background(), h.deps, specConfig(h, t)); err != nil {
				t.Fatal(err)
			}
			var ends []string
			for _, a := range h.calls("slicer", "relay-run", "step") {
				if j := join(a); strings.Contains(j, "--phase fail") || strings.Contains(j, "--phase done") {
					ends = append(ends, j)
				}
			}
			if len(ends) != 2 || !strings.Contains(ends[0], "--phase fail") || !strings.Contains(ends[0]+" ", "--reason "+tc.want+" ") || !strings.Contains(ends[1], "--phase done") {
				t.Errorf("step ends: %q", ends)
			}
		})
	}
}

// S1121: the spec-check brief names the one slicer refs form a sitting may run.
func TestSpecCheckBriefNamesTheSlicerRefsForm(t *testing.T) {
	h := specHarness(t)
	if _, err := RunSpecCheck(context.Background(), h.deps, specConfig(h, t)); err != nil {
		t.Fatal(err)
	}
	reqs := h.runner.requests()
	if len(reqs) != 1 {
		t.Fatalf("got %d requests", len(reqs))
	}
	const want = "To find drifted anchors, run `slicer refs ID --root ROOT` for a slice you check, in exactly that form, with ROOT the project checkout; no other flag is allowed."
	if !strings.Contains(reqs[0].Brief, want) {
		t.Error("spec-check brief does not name the slicer refs form")
	}
}

func TestSpecCheckBriefLeavesOutCodeNames(t *testing.T) {
	s10 := citedSliceJSON(t, "S10", "Stay inside.", "Call `watch.touch`. Missing `storage.missing-key`. Config `id.prefix`. Also `json.dumps`.")
	s11 := citedSliceJSON(t, "S11", "Stay inside.", "Nothing cited.")
	notFound := `{"decided":[],"open":[],"closed":[]}`
	h := newHarness(t, func(o *harnessOpts) {
		o.project = func(p *registry.Project) { p.Adj = true }
		o.routesFor = func(P, W string) []clitest.Route {
			return []clitest.Route{
				{Tool: "git", Args: []string{"-C", P, "rev-parse", "HEAD"}, Stdout: "abc\n"},
				{Tool: "git", Args: []string{"-C", P, "rev-parse", "--show-prefix"}},
				{Tool: "slicer", Args: []string{"show", "S10", "--json", "--lean", "--root", P}, Stdout: s10},
				{Tool: "slicer", Args: []string{"show", "S11", "--json", "--lean", "--root", P}, Stdout: s11},
				{Tool: "git", Args: []string{"-C", P, "status", "--porcelain"}, Prefix: true},
				{Tool: "adj", Args: []string{"check", "watch.touch", "--json", "--root", P}, Stdout: notFound},
				{Tool: "adj", Args: []string{"check", "storage.missing-key", "--json", "--root", P}, Stdout: notFound},
				{Tool: "adj", Args: []string{"check", "id.prefix", "--json", "--root", P}, Stdout: notFound},
				{Tool: "adj", Args: []string{"check", "json.dumps", "--json", "--root", P}, Stdout: notFound},
				{Tool: "adj", Args: []string{"list", "--json", "--root", P}, Stdout: `{"records":[{"id":1,"key":"storage.engine","status":"decided"}]}`},
				{Tool: "slicer", Args: []string{"config", "id.prefix", "--json", "--root", P}, Stdout: `{"value":"S"}`},
				{Tool: "slicer", Args: []string{"config", "storage.missing-key", "--json", "--root", P}, Exit: 2, Stderr: "no such key"},
				{Tool: "slicer", Args: []string{"config", "json.dumps", "--json", "--root", P}, Exit: 2, Stderr: "no such key"},
			}
		}
	})
	h.deps.Adj = adjcli.Client{Bin: h.fake.Bin("adj")}
	h.runner.script = func(Request, int) (Result, error) {
		return Result{Exit: ExitOK, Session: "sess", Report: specReport}, nil
	}
	writeCodeName(t, h.proj.Path)
	if _, err := RunSpecCheck(context.Background(), h.deps, specConfig(h, t)); err != nil {
		t.Fatal(err)
	}
	reqs := h.runner.requests()
	if len(reqs) != 1 {
		t.Fatalf("requests %d", len(reqs))
	}
	_, cited, _ := strings.Cut(reqs[0].Brief, "\n## Cited decisions\n")
	cited, _, _ = strings.Cut(cited, "\n## ")
	if !strings.Contains(cited, "- storage.missing-key: not found") {
		t.Fatalf("Cited decisions lacks the missing key:\n%s", cited)
	}
	if strings.Contains(cited, "watch.touch") {
		t.Fatalf("Cited decisions lists the code name watch.touch:\n%s", cited)
	}
	if strings.Contains(cited, "id.prefix") {
		t.Fatalf("Cited decisions lists the config key id.prefix:\n%s", cited)
	}
	if strings.Contains(cited, "json.dumps") {
		t.Fatalf("Cited decisions lists the code name json.dumps:\n%s", cited)
	}
}

func TestSpecCheckBriefCarriesCitedKeyLines(t *testing.T) {
	const why10 = "Both slices cite `changelog.correct-entry` and adj 12."
	const why11 = "Again adj 12, and only here `storage.only-second`."
	s10 := citedSliceJSON(t, "S10", "Stay inside.", why10)
	s11 := citedSliceJSON(t, "S11", "Stay inside.", why11)
	h := newHarness(t, func(o *harnessOpts) {
		o.project = func(p *registry.Project) { p.Adj = true }
		o.routesFor = func(P, W string) []clitest.Route {
			return []clitest.Route{
				{Tool: "git", Args: []string{"-C", P, "rev-parse", "HEAD"}, Stdout: "abc\n"},
				{Tool: "git", Args: []string{"-C", P, "rev-parse", "--show-prefix"}},
				{Tool: "slicer", Args: []string{"show", "S10", "--json", "--lean", "--root", P}, Stdout: s10},
				{Tool: "slicer", Args: []string{"show", "S11", "--json", "--lean", "--root", P}, Stdout: s11},
				{Tool: "git", Args: []string{"-C", P, "status", "--porcelain"}, Prefix: true},
				{Tool: "adj", Args: []string{"show", "12", "--json", "--root", P}, Stdout: citedShow12},
				{Tool: "adj", Args: []string{"check", "changelog.correct-entry", "--json", "--root", P}, Stdout: citedCheck},
				{Tool: "adj", Args: []string{"check", "storage.only-second", "--json", "--root", P}, Stdout: `{"decided":[{"id":20,"key":"storage.only-second","title":"Second slice key","status":"decided","decision":"LEAK-DECISION","rationale":"LEAK-RATIONALE"}]}`},
			}
		}
	})
	h.deps.Adj = adjcli.Client{Bin: h.fake.Bin("adj")}
	h.runner.script = func(Request, int) (Result, error) {
		return Result{Exit: ExitOK, Session: "sess", Report: specReport}, nil
	}
	if _, err := RunSpecCheck(context.Background(), h.deps, specConfig(h, t)); err != nil {
		t.Fatal(err)
	}
	reqs := h.runner.requests()
	if len(reqs) != 1 {
		t.Fatalf("requests %d", len(reqs))
	}
	brief := reqs[0].Brief
	if !strings.Contains(brief, "```json\n[") || !strings.Contains(brief, why10) || !strings.Contains(brief, why11) {
		t.Fatal("brief dropped the Slice JSON array")
	}
	if strings.Count(brief, "\n## Cited decisions\n") != 1 {
		t.Fatalf("Cited decisions sections: %d", strings.Count(brief, "\n## Cited decisions\n"))
	}
	if strings.Count(brief, "- adj 12 (key changelog.correct-entry, decided: Edit the entry in place): Corrections edit the entry") != 1 {
		t.Fatal("shared record is not one line")
	}
	if strings.Count(brief, "- adj 20 (key storage.only-second, decided: LEAK-DECISION): Second slice key") != 1 {
		t.Fatal("second slice key is not one line")
	}
	if !strings.Contains(brief, "these slices cite") {
		t.Fatal("intro does not name these slices")
	}
	for _, leak := range []string{"LEAK-RATIONALE", "Decision:", "Rationale:"} {
		if strings.Contains(brief, leak) {
			t.Fatalf("brief holds %q", leak)
		}
	}
}
