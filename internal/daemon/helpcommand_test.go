// SPDX-License-Identifier: GPL-3.0-or-later

package daemon

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/squalor-xyz/ork/internal/agent/claude"
	"github.com/squalor-xyz/ork/internal/engine"
	"github.com/squalor-xyz/ork/internal/ipc"
	"github.com/squalor-xyz/ork/internal/registry"
	"github.com/squalor-xyz/ork/internal/runrec"
)

func TestClaudeRunnerGivesTheSpecCheckTheHelpCommand(t *testing.T) {
	for _, vendor := range []string{"claude", "claude-local"} {
		for _, role := range []string{engine.RoleSpecCheck, engine.RoleReviewer} {
			t.Run(vendor+"/"+role, func(t *testing.T) {
				cmd := "PYTHONPATH=src python3 -m slicer"
				check := func(list []string) {
					for _, entry := range []string{"Bash(" + cmd + " --help)", "Bash(" + cmd + " * --help)"} {
						if slices.Contains(list, entry) != (role == engine.RoleSpecCheck) {
							t.Errorf("%s allowlist has wrong grant for %q", role, entry)
						}
					}
				}
				r := claudeRunner{round: func(_ context.Context, s claude.Spec) (claude.Round, error) {
					check(s.Allowlist)
					return claude.Round{}, nil
				}, approval: func(_ context.Context, _ engine.Request, list []string, _ string) (string, func() []runrec.DeniedCommand, error) {
					check(list)
					return "", func() []runrec.DeniedCommand { return nil }, nil
				}}
				_, err := r.Run(context.Background(), engine.Request{Vendor: vendor, Role: role, ReadOnly: true, HelpCommand: cmd, Worktree: t.TempDir(), TempDir: t.TempDir()})
				if err != nil {
					t.Fatal(err)
				}
			})
		}
	}
}

func TestClaudeRunnerGivesTheSpecCheckGitVersion(t *testing.T) {
	entry := "Bash(git --version)"
	for _, vendor := range []string{"claude", "claude-local"} {
		for _, role := range []string{engine.RoleSpecCheck, engine.RoleReviewer} {
			t.Run(vendor+"/"+role, func(t *testing.T) {
				check := func(list []string) {
					if slices.Contains(list, entry) != (role == engine.RoleSpecCheck) {
						t.Errorf("%s allowlist has wrong grant for %q", role, entry)
					}
				}
				r := claudeRunner{round: func(_ context.Context, s claude.Spec) (claude.Round, error) {
					check(s.Allowlist)
					return claude.Round{}, nil
				}, approval: func(_ context.Context, _ engine.Request, list []string, _ string) (string, func() []runrec.DeniedCommand, error) {
					check(list)
					return "", func() []runrec.DeniedCommand { return nil }, nil
				}}
				_, err := r.Run(context.Background(), engine.Request{Vendor: vendor, Role: role, ReadOnly: true, Worktree: t.TempDir(), TempDir: t.TempDir()})
				if err != nil {
					t.Fatal(err)
				}
			})
		}
	}
}

func TestClaudeRunnerGivesTheSpecCheckWorktreeList(t *testing.T) {
	for _, vendor := range []string{"claude", "claude-local"} {
		for _, role := range []string{engine.RoleSpecCheck, engine.RoleReviewer, engine.RoleSpecDraft} {
			t.Run(vendor+"/"+role, func(t *testing.T) {
				worktree := t.TempDir()
				check := func(list []string) {
					for _, entry := range []string{"Bash(git worktree list*)", "Bash(git -C " + worktree + " worktree list*)"} {
						if slices.Contains(list, entry) != (role == engine.RoleSpecCheck) {
							t.Errorf("%s allowlist has wrong grant for %q", role, entry)
						}
					}
				}
				r := claudeRunner{round: func(_ context.Context, s claude.Spec) (claude.Round, error) {
					check(s.Allowlist)
					return claude.Round{}, nil
				}, approval: func(_ context.Context, _ engine.Request, list []string, _ string) (string, func() []runrec.DeniedCommand, error) {
					check(list)
					return "", func() []runrec.DeniedCommand { return nil }, nil
				}}
				_, err := r.Run(context.Background(), engine.Request{Vendor: vendor, Role: role, ReadOnly: true, Worktree: worktree, TempDir: t.TempDir()})
				if err != nil {
					t.Fatal(err)
				}
			})
		}
	}
}

func TestClaudeRunnerGivesTheSpecCheckSlicerRefs(t *testing.T) {
	root := t.TempDir()
	for _, vendor := range []string{"claude", "claude-local"} {
		for _, role := range []string{engine.RoleSpecCheck, engine.RoleReviewer} {
			t.Run(vendor+"/"+role, func(t *testing.T) {
				var want []string
				if role == engine.RoleSpecCheck {
					want = []string{
						"Bash(slicer refs S1)", "Bash(slicer refs S1 --root " + engine.ShellWord(root) + ")",
						"Bash(slicer refs S2)", "Bash(slicer refs S2 --root " + engine.ShellWord(root) + ")",
					}
				}
				check := func(list []string) {
					for _, entry := range want {
						if !slices.Contains(list, entry) {
							t.Errorf("%s allowlist lacks %q", role, entry)
						}
					}
					for _, entry := range list {
						if strings.HasPrefix(entry, "Bash(slicer refs") && !slices.Contains(want, entry) {
							t.Errorf("%s allowlist grants %q", role, entry)
						}
					}
				}
				r := claudeRunner{round: func(_ context.Context, s claude.Spec) (claude.Round, error) {
					check(s.Allowlist)
					return claude.Round{}, nil
				}, approval: func(_ context.Context, _ engine.Request, list []string, _ string) (string, func() []runrec.DeniedCommand, error) {
					check(list)
					return "", func() []runrec.DeniedCommand { return nil }, nil
				}}
				_, err := r.Run(context.Background(), engine.Request{Vendor: vendor, Role: role, ReadOnly: true, SpecItems: []string{"S1", "S2"}, ProjectRoot: root, Worktree: t.TempDir(), TempDir: t.TempDir()})
				if err != nil {
					t.Fatal(err)
				}
			})
		}
	}
}

func TestProjectsSetHelpCommand(t *testing.T) {
	d, _, _ := runDaemon(t, nil)
	for _, cmd := range []string{"PYTHONPATH=src python3 -m slicer", ""} {
		raw, _ := json.Marshal(map[string]any{"name": "p", "help_command": cmd})
		if _, err := d.handle(context.Background(), MethodProjectsSet, raw); err != nil {
			t.Fatal(err)
		}
		f, err := registry.Load(d.registryPath())
		if err != nil {
			t.Fatal(err)
		}
		if f.Projects[0].HelpCommand != cmd {
			t.Fatalf("stored help_command = %q, want %q", f.Projects[0].HelpCommand, cmd)
		}
	}
	_, err := d.handle(context.Background(), MethodProjectsSet, setParams(t, `{"name":"p","help_command":"a; rm x"}`))
	var re *ipc.Error
	if !errors.As(err, &re) || re.Code != CodeBadParams || !strings.Contains(re.Message, "help_command") {
		t.Fatalf("invalid command: %v", err)
	}
}

func TestHelpCommandIsReadByARun(t *testing.T) {
	cmd := "ork"
	p := SetProjectParams{HelpCommand: &cmd}
	if p.SetsNothing() {
		t.Error("help command sets no field")
	}
	if !slices.Equal(p.fieldsReadByARun(), []string{"--help-command"}) {
		t.Errorf("busy flags = %q", p.fieldsReadByARun())
	}
}
