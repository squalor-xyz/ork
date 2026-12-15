// SPDX-License-Identifier: GPL-3.0-or-later

package daemon

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/squalor-xyz/ork/internal/agent/claude"
	"github.com/squalor-xyz/ork/internal/agent/codex"
	"github.com/squalor-xyz/ork/internal/agent/grok"
	"github.com/squalor-xyz/ork/internal/engine"
)

// S1829: a claude, codex or grok role's environment has ROOT/.tools/node/bin
// first on PATH when the directory exists.
func TestRoleEnvHasToolsNodeFirst(t *testing.T) {
	t.Setenv("PATH", "/usr/bin:/bin")
	root := t.TempDir()
	node := filepath.Join(root, ".tools", "node", "bin")
	if err := os.MkdirAll(node, 0o755); err != nil {
		t.Fatal(err)
	}
	want := node + string(os.PathListSeparator) + "/usr/bin:/bin"
	req := engine.Request{Vendor: "claude", Brief: "brief", Worktree: root, Model: "model", Effort: "high", ReadOnly: true}

	seen := map[string][]string{}
	claudeRound := func(_ context.Context, s claude.Spec) (claude.Round, error) {
		seen["claude"] = s.Env
		return claude.Round{Class: claude.ClassOK}, nil
	}
	if _, err := (claudeRunner{root: root, round: claudeRound}).Run(context.Background(), req); err != nil {
		t.Fatal(err)
	}
	req.Vendor = "codex"
	codexRound := func(_ context.Context, s codex.Spec) (codex.Round, error) {
		seen["codex"] = s.Env
		return codex.Round{}, nil
	}
	if _, err := (codexRunner{root: root, round: codexRound}).Run(context.Background(), req); err != nil {
		t.Fatal(err)
	}
	req.Vendor = "grok"
	grokRound := func(_ context.Context, s grok.Spec) (grok.Round, error) {
		seen["grok"] = s.Env
		return grok.Round{}, nil
	}
	if _, err := (grokRunner{root: root, round: grokRound}).Run(context.Background(), req); err != nil {
		t.Fatal(err)
	}
	if len(seen) != 3 {
		t.Fatalf("rounds seen %d, want 3", len(seen))
	}
	for name, env := range seen {
		if got := lastPathEntry(env); got != want {
			t.Errorf("%s role PATH = %q, want %q", name, got, want)
		}
	}
}

// S1829: every vendor runner, local ones too, gets the project root that
// ROOT/.tools/node/bin is found under.
func TestRunDepsGivesEveryRoleItsProjectRoot(t *testing.T) {
	d, _, p := runDaemon(t, nil)
	if p.Path == "" {
		t.Fatal("the test project has no path")
	}
	d.runs.deps.Runner = nil
	r, ok := d.runDeps(p).Runner.(vendorRunner)
	if !ok {
		t.Fatal("missing dispatcher")
	}
	for name, root := range map[string]string{
		"claude":       r.claude.(claudeRunner).root,
		"codex":        r.codex.(codexRunner).root,
		"grok":         r.grok.(grokRunner).root,
		"claude-local": r.claudeLocal.(claudeRunner).root,
		"codex-local":  r.codexLocal.(codexRunner).root,
		"grok-local":   r.grokLocal.(grokRunner).root,
	} {
		if root != p.Path {
			t.Errorf("%s root = %q, want the project path %q", name, root, p.Path)
		}
	}
}

// lastPathEntry is the PATH a process gets from env: its last PATH entry.
func lastPathEntry(env []string) string {
	path := ""
	for _, entry := range env {
		if value, ok := strings.CutPrefix(entry, "PATH="); ok {
			path = value
		}
	}
	return path
}
