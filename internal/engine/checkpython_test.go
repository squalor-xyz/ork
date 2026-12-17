// SPDX-License-Identifier: GPL-3.0-or-later

package engine

import (
	"context"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/squalor-xyz/ork/internal/clitest"
	"github.com/squalor-xyz/ork/internal/registry"
	"github.com/squalor-xyz/ork/internal/runrec"
)

// The python3 grant (S1119, adj 1246) of a Check line. The table is the Check
// section text; each run names its command with DIR replaced and its script.
func TestCheckPythonCommandsSelectsScriptRuns(t *testing.T) {
	const W = "/p/.worktrees/S04"
	for _, tc := range []struct {
		name, body string
		want       []pythonRun
	}{
		{"script", spans("python3 gen.py"), []pythonRun{{"python3 gen.py", "gen.py"}}},
		{"flags and DIR", spans("python3 -B DIR/tools/gen.py --out testdata"), []pythonRun{{"python3 -B " + W + "/tools/gen.py --out testdata", "tools/gen.py"}}},
		{"more flags", spans("python3 -I -u gen.py"), []pythonRun{{"python3 -I -u gen.py", "gen.py"}}},
		{"-c", spans("python3 -c print"), nil},
		{"-m", spans("python3 -m unittest"), nil},
		{"stdin", spans("python3 - gen.py"), nil},
		{"python", spans("python gen.py"), nil},
		{"env prefix", spans("GEN=1 python3 gen.py"), nil},
		{"and chain", spans("python3 gen.py && go test ./..."), nil},
		{"pipe", spans("python3 gen.py | tee out.txt"), nil},
		{"redirect", spans("python3 gen.py > out.txt"), nil},
		{"quoted", spans("python3 'gen.py'"), nil},
		{"star", spans("python3 gen*.py"), nil},
		{"comma", spans("python3 gen.py,x"), nil},
		{"parenthesis", spans("python3 (gen.py)"), nil},
		{"script outside", spans("python3 ../gen.py"), nil},
		{"absolute script outside", spans("python3 /tmp/gen.py"), nil},
		{"argument outside", spans("python3 gen.py --out /tmp/x"), nil},
		{"no script", spans("python3 -B"), nil},
		{"human check", "- [HUMAN CHECK] `python3 gen.py`\n", nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			raw := sectionsSliceJSON(t, "S04", [2]string{"Check", tc.body})
			if got := pythonScriptRuns(raw, W); !slices.Equal(got, tc.want) {
				t.Fatalf("runs %+v, want %+v", got, tc.want)
			}
		})
	}
}

// The grant holds only the scripts the base commit holds as regular files. The
// fake git answers the base's ls-tree for each script.
func TestCheckPythonGrantsOnlyScriptsInTheBase(t *testing.T) {
	const P, W = "/p", "/p/.worktrees/S04"
	fake := clitest.InstallParallel(t,
		clitest.Route{Tool: "git", Args: []string{"-C", P, "symbolic-ref", "--short", "HEAD"}, Stdout: "main\n"},
		clitest.Route{Tool: "git", Args: []string{"-C", W, "merge-base", "main", "HEAD"}, Stdout: "base123\n"},
		clitest.Route{Tool: "git", Args: []string{"-C", W, "ls-tree", "base123", "--", "gen.py"}, Stdout: "100644 blob 1\tgen.py\n"},
		clitest.Route{Tool: "git", Args: []string{"-C", W, "ls-tree", "base123", "--", "new.py"}},
		clitest.Route{Tool: "git", Args: []string{"-C", W, "ls-tree", "base123", "--", "link.py"}, Stdout: "120000 blob 2\tlink.py\n"},
		clitest.Route{Tool: "git", Args: []string{"-C", W, "ls-tree", "base123", "--", "exec.py"}, Stdout: "100755 blob 3\texec.py\n"},
		clitest.Route{Tool: "git", Args: []string{"-C", W, "ls-tree", "base123", "--", "broken.py"}, Exit: 128, Stderr: "fatal: broken\n"},
	)
	e := &Engine{d: Deps{GitBin: fake.Bin("git")}, proj: registry.Project{Path: P}}
	rec := runrec.Record{Worktree: W}
	ctx := context.Background()
	const base = "Bash(go test*)"
	for _, tc := range []struct {
		name, body string
		want       []string
		wantErr    bool
	}{
		{"regular file and absent file", spans("python3 gen.py", "python3 new.py"), []string{"Bash(python3 gen.py)"}, false},
		{"symlink", spans("python3 link.py"), nil, false},
		{"executable file", spans("python3 exec.py"), []string{"Bash(python3 exec.py)"}, false},
		{"listed twice", spans("python3 gen.py", "python3 gen.py"), []string{"Bash(python3 gen.py)"}, false},
		{"git error", spans("python3 broken.py"), nil, true},
	} {
		for _, role := range []string{RoleImplementer, RolePart} {
			t.Run(tc.name+" "+role, func(t *testing.T) {
				// Spare capacity shows whether the grant is appended to the list it was given.
				allow := make([]string, 1, 8)
				allow[0] = base
				raw := sectionsSliceJSON(t, "S04", [2]string{"Check", tc.body})
				got, err := e.checkPythonGrants(ctx, rec, role, raw, Permission{Allow: allow})
				if (err != nil) != tc.wantErr {
					t.Fatalf("error %v, want error %v", err, tc.wantErr)
				}
				if want := append([]string{base}, tc.want...); !tc.wantErr && !slices.Equal(got.Allow, want) {
					t.Fatalf("allowlist %q, want %q", got.Allow, want)
				}
				if !slices.Equal(allow, []string{base}) || allow[:cap(allow)][1] != "" {
					t.Fatalf("the permission passed in changed: %q", allow[:cap(allow)])
				}
			})
		}
	}
	t.Run("roles that get no grant", func(t *testing.T) {
		raw := sectionsSliceJSON(t, "S04", [2]string{"Check", spans("python3 gen.py")})
		for _, tc := range []struct {
			name, role string
			perm       Permission
		}{
			{"reviewer", RoleReviewer, Permission{Allow: []string{base}}},
			{"gate", RoleGate, Permission{Allow: []string{base}}},
			{"read-only implementer", RoleImplementer, Permission{ReadOnly: true}},
		} {
			got, err := e.checkPythonGrants(ctx, rec, tc.role, raw, tc.perm)
			if err != nil || !slices.Equal(got.Allow, tc.perm.Allow) || got.ReadOnly != tc.perm.ReadOnly {
				t.Errorf("%s: permission %+v, err %v; want %+v unchanged", tc.name, got, err, tc.perm)
			}
		}
	})
	t.Run("base cannot be read", func(t *testing.T) {
		absent := &Engine{d: Deps{GitBin: filepath.Join(t.TempDir(), "absent")}, proj: registry.Project{Path: P}}
		raw := sectionsSliceJSON(t, "S04", [2]string{"Check", spans("python3 gen.py")})
		if _, err := absent.checkPythonGrants(ctx, rec, RoleImplementer, raw, Permission{Allow: []string{base}}); err == nil {
			t.Error("no error when the base commit cannot be read")
		}
	})
	t.Run("no candidate makes no git call", func(t *testing.T) {
		none := &Engine{d: Deps{GitBin: filepath.Join(t.TempDir(), "absent")}, proj: registry.Project{Path: P}}
		raw := sectionsSliceJSON(t, "S04", [2]string{"Check", spans("go test ./...")})
		got, err := none.checkPythonGrants(ctx, rec, RoleImplementer, raw, Permission{Allow: []string{base}})
		if err != nil || !slices.Equal(got.Allow, []string{base}) {
			t.Fatalf("permission %+v, err %v; want unchanged", got, err)
		}
	})
}

// pythonHarness is a harness whose branch slice is branch and whose main
// checkout's slice is root. The git answers are the base's ls-tree of gen.py
// and extra.py, both regular files.
func pythonHarness(t *testing.T, root, branch string) *harness {
	t.Helper()
	return newHarness(t, serialHarness, func(o *harnessOpts) {
		o.routesFor = func(P, W string) []clitest.Route {
			return []clitest.Route{
				{Tool: "slicer", Args: []string{"show", item, "--json", "--lean", "--root", P}, Stdout: root},
				{Tool: "slicer", Args: []string{"show", item, "--json", "--lean", "--root", W}, Stdout: branch},
				{Tool: "git", Args: []string{"-C", W, "merge-base", "main", "HEAD"}, Stdout: "base123\n"},
				{Tool: "git", Args: []string{"-C", W, "ls-tree", "base123", "--", "gen.py"}, Stdout: "100644 blob 1\tgen.py\n"},
				{Tool: "git", Args: []string{"-C", W, "ls-tree", "base123", "--", "extra.py"}, Stdout: "100644 blob 2\textra.py\n"},
			}
		}
	})
}

// The main checkout's slice grants gen.py to the implementer; the worktree's
// slice also names extra.py, which gets no grant. The grant lasts for the run.
func TestCheckPythonRoundGrantsImplementerFromMainSlice(t *testing.T) {
	const gen, extra = "python3 gen.py", "python3 extra.py"
	h := pythonHarness(t,
		pathsSliceJSON(t, [2]string{"Check", spans(gen)}),
		pathsSliceJSON(t, [2]string{"Check", spans(gen, extra)}))
	e := h.start()
	seen := map[string]bool{}
	for _, req := range h.runner.requests() {
		seen[req.Role] = true
		switch req.Role {
		case RoleImplementer:
			if !slices.Contains(req.Allowlist, "Bash(python3 gen.py)") {
				t.Errorf("implementer allowlist %q lacks the python3 grant", req.Allowlist)
			}
			if slices.ContainsFunc(req.Allowlist, func(s string) bool { return strings.Contains(s, "extra.py") }) {
				t.Errorf("implementer allowlist %q grants extra.py", req.Allowlist)
			}
		case RoleReviewer:
			_, runnable, _ := strings.Cut(req.Brief, "## Implementer-runnable Check commands\n")
			runnable, _, _ = strings.Cut(runnable, "\n## ")
			if !strings.Contains(runnable, "- python3 gen.py") {
				t.Errorf("reviewer brief does not list gen.py as runnable: %q", runnable)
			}
			if strings.Contains(runnable, "extra.py") {
				t.Errorf("reviewer brief lists extra.py as runnable: %q", runnable)
			}
		}
	}
	if !seen[RoleImplementer] || !seen[RoleReviewer] {
		t.Fatalf("roles run: %v", seen)
	}
	if rec := e.Snapshot(); len(rec.Grants) != 0 {
		t.Errorf("run grants %q, want none", rec.Grants)
	}
}

// A python3 Check line whose DIR form the implementer's allowlist holds is
// listed as runnable under its worktree path, not as a command ork runs. The
// Check lists are the reviewer's and gate's briefs (checkCommandSections).
func TestCheckPythonBriefListsDIRLineAsRunnable(t *testing.T) {
	in := baseBrief()
	in.Role = RoleReviewer
	const command = "python3 /p/.worktrees/S04/gen.py"
	in.Allow = []string{"Bash(" + command + ")"}
	in.SliceJSON = sectionsSliceJSON(t, "S04", [2]string{"Check", spans("python3 DIR/gen.py")})
	got, err := BuildBrief(in)
	if err != nil {
		t.Fatal(err)
	}
	_, runnable, found := strings.Cut(got, "## Implementer-runnable Check commands\n\n")
	runnable, _, _ = strings.Cut(runnable, "\n## ")
	if !found || !strings.Contains(runnable, "- "+command+"\n") {
		t.Errorf("runnable list %q lacks %q", runnable, command)
	}
	_, byOrk, _ := strings.Cut(got, "## Check commands ork runs\n\n")
	byOrk, _, _ = strings.Cut(byOrk, "\n## ")
	if strings.Contains(byOrk, "python3 ") {
		t.Errorf("ork-run list %q holds the python3 line", byOrk)
	}
}
