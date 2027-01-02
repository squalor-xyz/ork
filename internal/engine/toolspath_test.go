// SPDX-License-Identifier: GPL-3.0-or-later

package engine

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/squalor-xyz/ork/internal/registry"
	"github.com/squalor-xyz/ork/internal/runrec"
)

// effectivePath is the PATH a command gets from env: the value of its last PATH
// entry, which is the one exec uses.
func effectivePath(env []string) string {
	path := ""
	for _, entry := range env {
		if value, ok := strings.CutPrefix(entry, "PATH="); ok {
			path = value
		}
	}
	return path
}

// TestToolsNodePathFirst: with ROOT/.tools/node/bin present, the env of a check
// row and the env of a role start PATH with that directory, and the rest of PATH
// follows it unchanged. Without the directory PATH is unchanged, and a check row
// that sets its own PATH= keeps it.
func TestToolsNodePathFirst(t *testing.T) {
	const before = "/usr/bin:/bin"
	t.Setenv("PATH", before)
	root := t.TempDir()
	node := filepath.Join(root, ".tools", "node", "bin")
	first := node + string(os.PathListSeparator) + before
	role := []string{"HOME=/home/x", "PATH=" + before}

	if got := effectivePath(checkRowEnv(root, nil)); got != before {
		t.Errorf("check row PATH without %s = %q, want %q", node, got, before)
	}
	if got := ToolsPathEnv(root, role); !slices.Equal(got, role) {
		t.Errorf("role env without %s = %q, want %q", node, got, role)
	}

	if err := os.MkdirAll(node, 0o755); err != nil {
		t.Fatal(err)
	}
	if got := effectivePath(checkRowEnv(root, nil)); got != first {
		t.Errorf("check row PATH = %q, want %q", got, first)
	}
	if got := effectivePath(ToolsPathEnv(root, role)); got != first {
		t.Errorf("role PATH = %q, want %q", got, first)
	}
	if got := effectivePath(ToolsPathEnv(root, nil)); got != first {
		t.Errorf("role with nil env PATH = %q, want %q", got, first)
	}
	if !slices.Equal(role, []string{"HOME=/home/x", "PATH=" + before}) {
		t.Errorf("ToolsPathEnv changed its input: %q", role)
	}
	if got := effectivePath(checkRowEnv(root, []string{"PATH=/custom/bin"})); got != "/custom/bin" {
		t.Errorf("check row with its own PATH= = %q, want /custom/bin", got)
	}
}

// TestRunChecksWiresToolsNodeFirst: the round check runChecks runs with the
// project's ROOT/.tools/node/bin first on PATH (S1829).
func TestRunChecksWiresToolsNodeFirst(t *testing.T) {
	log := filepath.Join(t.TempDir(), "path.log")
	h := newHarness(t, func(o *harnessOpts) {
		o.project = func(p *registry.Project) {
			p.CheckCommand = `printf '%s' "$PATH" > '` + log + `'`
		}
	})
	before := os.Getenv("PATH")
	if err := os.MkdirAll(filepath.Join(h.P, ".tools", "node", "bin"), 0o755); err != nil {
		t.Fatal(err)
	}
	// The round runs in the worktree, whose root the default add route makes.
	h.runner.script = func(req Request, n int) (Result, error) {
		return Result{}, os.MkdirAll(h.W, 0o755)
	}
	h.deps.Check = nil // the default round check runner
	e := h.start()
	requireState(t, e, runrec.StateAwaitingApproval)
	got, err := os.ReadFile(log)
	if err != nil {
		t.Fatalf("the check command did not run: %v", err)
	}
	if want := filepath.Join(h.P, ".tools", "node", "bin") + string(os.PathListSeparator) + before; string(got) != want {
		t.Errorf("round check PATH = %q, want %q", got, want)
	}
}

// TestSliceCheckRowRunsWithToolsNodeFirst: a slice check row runs with the
// project's ROOT/.tools/node/bin first on PATH (S1829).
func TestSliceCheckRowRunsWithToolsNodeFirst(t *testing.T) {
	h := sliceChecksHarness(t, "- `pathprobe`")
	writeCheckTool(t, h.W, "pathprobe", `printf '%s' "$PATH"`)
	node := filepath.Join(h.P, ".tools", "node", "bin")
	if err := os.MkdirAll(node, 0o755); err != nil {
		t.Fatal(err)
	}
	e := h.start()
	requireState(t, e, runrec.StateAwaitingApproval)
	for _, row := range sliceCheckRows(e) {
		if row.Command != "pathprobe" {
			continue
		}
		b, err := os.ReadFile(filepath.Join(e.run.Dir(), row.Log))
		if want := node + string(os.PathListSeparator) + os.Getenv("PATH"); err != nil || !strings.Contains(string(b), want) {
			t.Fatalf("pathprobe log = %q, %v; want it to hold %q", b, err, want)
		}
		return
	}
	t.Fatal("missing slice check row: pathprobe")
}

// TestContractProbeRunsWithToolsNodeFirst: the landing contract probe runs with
// the project's ROOT/.tools/node/bin first on PATH (S1829).
func TestContractProbeRunsWithToolsNodeFirst(t *testing.T) {
	log := filepath.Join(t.TempDir(), "probe-path.log")
	env := newLandEnv(t, func(p *registry.Project) {
		p.ContractProbe = `printf '%s' "$PATH" > '` + log + `'; echo "Contract: relay v12"`
	})
	node := filepath.Join(env.P, ".tools", "node", "bin")
	if err := os.MkdirAll(node, 0o755); err != nil {
		t.Fatal(err)
	}
	env.e.d.Check = nil // the default check runner
	env.e.probeContract(context.Background(), env.W)
	got, err := os.ReadFile(log)
	if err != nil {
		t.Fatalf("the probe did not run: %v", err)
	}
	if want := node + string(os.PathListSeparator) + os.Getenv("PATH"); string(got) != want {
		t.Errorf("probe PATH = %q, want %q", got, want)
	}
}

// TestToolsPathEnvEmptyRootChangesNothing: an empty root never looks for
// .tools under the working directory (S1829).
// ork:passes-on-base
func TestToolsPathEnvEmptyRootChangesNothing(t *testing.T) {
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, ".tools", "node", "bin"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Chdir(dir)
	env := []string{"PATH=/usr/bin:/bin"}
	if got := ToolsPathEnv("", env); !slices.Equal(got, env) {
		t.Errorf("empty root env = %q, want %q", got, env)
	}
}
