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

// S1123 (adj 1266): a claude or claude-local reviewer or gate gets the
// project's script entries in its Spec allowlist, and claude-local's approval
// hook gets them too. No other role gets them, read-only or not.
func TestClaudeRunnerGivesReviewerAndGateTheProjectScripts(t *testing.T) {
	entries := []string{
		"Bash(python3 -I -B /work/tree/parity/drift/extract.py)",
		"Bash(python3 -I -B /work/tree/parity/drift/extract.py *)",
	}
	for _, vendor := range []string{"claude", "claude-local"} {
		for _, tc := range []struct {
			name string
			req  engine.Request
			want bool
		}{
			{"reviewer", engine.Request{Role: engine.RoleReviewer, ReadOnly: true}, true},
			{"gate", engine.Request{Role: engine.RoleGate, ReadOnly: true}, true},
			{"architect", engine.Request{Role: engine.RoleArchitect, ReadOnly: true}, false},
			{"UI pass", engine.Request{Role: engine.RoleUI, ReadOnly: true}, false},
			{"spec check", engine.Request{Role: engine.RoleSpecCheck, ReadOnly: true}, false},
			{"spec draft", engine.Request{Role: engine.RoleSpecDraft, ReadOnly: true}, false},
			{"write role", engine.Request{Role: engine.RoleImplementer, Allowlist: []string{"Read"}}, false},
		} {
			t.Run(vendor+"/"+tc.name, func(t *testing.T) {
				var spec claude.Spec
				var hook []string
				r := claudeRunner{
					approval: func(_ context.Context, _ engine.Request, allow []string, _ string) (string, func() []runrec.DeniedCommand, error) {
						hook = slices.Clone(allow)
						return "hook", func() []runrec.DeniedCommand { return nil }, nil
					},
					round: func(_ context.Context, s claude.Spec) (claude.Round, error) {
						spec = s
						return claude.Round{Class: claude.ClassOK}, nil
					},
				}
				req := tc.req
				req.Vendor, req.Worktree, req.Brief = vendor, "/work/tree", "brief"
				req.TempDir, req.TMPDir = t.TempDir(), "/state/t/run/role-1"
				req.ReviewerScripts = []string{"parity/drift/extract.py"}
				if _, err := r.Run(context.Background(), req); err != nil {
					t.Fatal(err)
				}
				for _, entry := range entries {
					if got := slices.Contains(spec.Allowlist, entry); got != tc.want {
						t.Errorf("Spec contains %s = %v, want %v", entry, got, tc.want)
					}
					if got, want := slices.Contains(hook, entry), tc.want && vendor == "claude-local"; got != want {
						t.Errorf("hook contains %s = %v, want %v", entry, got, want)
					}
				}
			})
		}
	}
}

// S1123: projects.set stores reviewer_scripts, an empty list clears it, a bad
// item is refused as bad_params naming the field and saves nothing, and a set
// is among the fields a started run reads.
func TestProjectsSetReviewerScripts(t *testing.T) {
	d, _, _ := runDaemon(t, nil)
	if _, err := d.handle(context.Background(), MethodProjectsSet, setParams(t, `{"name":"p","reviewer_scripts":["parity/drift/extract.py","b/c.py"]}`)); err != nil {
		t.Fatal(err)
	}
	f, err := registry.Load(d.registryPath())
	if err != nil {
		t.Fatal(err)
	}
	if got := f.Projects[0].ReviewerScripts; !slices.Equal(got, []string{"parity/drift/extract.py", "b/c.py"}) {
		t.Fatalf("stored reviewer_scripts = %q", got)
	}

	before, err := json.Marshal(f)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := d.handle(context.Background(), MethodProjectsSet, setParams(t, `{"name":"p","reviewer_scripts":["/abs/a.py"]}`)); err == nil {
		t.Fatal("an absolute reviewer script was accepted")
	} else {
		var re *ipc.Error
		if !errors.As(err, &re) || re.Code != CodeBadParams || !strings.Contains(re.Message, "reviewer_scripts") {
			t.Fatalf("bad item error = %v, want bad_params naming reviewer_scripts", err)
		}
	}
	f, err = registry.Load(d.registryPath())
	if err != nil {
		t.Fatal(err)
	}
	after, err := json.Marshal(f)
	if err != nil {
		t.Fatal(err)
	}
	if string(before) != string(after) {
		t.Fatalf("a refused reviewer_scripts changed the registry:\n%s", after)
	}

	if _, err := d.handle(context.Background(), MethodProjectsSet, setParams(t, `{"name":"p","reviewer_scripts":[]}`)); err != nil {
		t.Fatal(err)
	}
	f, err = registry.Load(d.registryPath())
	if err != nil {
		t.Fatal(err)
	}
	if got := f.Projects[0].ReviewerScripts; len(got) != 0 {
		t.Fatalf("an empty list left reviewer_scripts %q", got)
	}

	scripts := []string{"a.py"}
	if got := (SetProjectParams{Name: "p", ReviewerScripts: &scripts}).fieldsReadByARun(); !slices.Contains(got, "--reviewer-scripts") {
		t.Fatalf("fieldsReadByARun = %q, want --reviewer-scripts", got)
	}
}
