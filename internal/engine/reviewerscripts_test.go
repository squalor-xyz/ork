// SPDX-License-Identifier: GPL-3.0-or-later

package engine

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"github.com/squalor-xyz/ork/internal/registry"
)

// S1123 (adj 1266): ReviewerScripts admits python3 -I -B on each named project
// script, alone and with any arguments, and no other command.
func TestReviewerScriptAllowlist(t *testing.T) {
	const script = "parity/drift/extract.py"
	list := ReviewerScripts("/w", []string{script})
	allowed := []string{
		"python3 -I -B /w/parity/drift/extract.py",
		"python3 -I -B /w/parity/drift/extract.py --file a.go --all",
	}
	denied := []string{
		"python3 -B /w/parity/drift/extract.py",
		"python3 -I /w/parity/drift/extract.py",
		"python3 -I -B /w/parity/drift/other.py",
		"python3 -I -B /w/parity/drift/extract.pyc",
		"python3 -I -B parity/drift/extract.py",
		"python3 -c 'print(1)'",
	}
	for _, command := range allowed {
		if got := matchingEntries(list, command); len(got) == 0 {
			t.Errorf("%q matches no reviewer script entry", command)
		}
	}
	for _, command := range denied {
		if got := matchingEntries(list, command); len(got) != 0 {
			t.Errorf("reviewer script entries match %q with %v, want none", command, got)
		}
	}
	if got := ReviewerScripts("/w", nil); len(got) != 0 {
		t.Errorf("an empty script list gives entries %v, want none", got)
	}
	if got := ReviewerScripts("/w c", []string{script}); len(got) != 0 {
		t.Errorf("a worktree that needs quoting gives entries %v, want none", got)
	}
}

// S1123: a reviewer or gate round's request carries the project's
// reviewer_scripts, so the runner can admit them.
func TestRoundRequestCarriesReviewerScripts(t *testing.T) {
	scripts := []string{"parity/drift/extract.py"}
	h := newHarness(t, func(o *harnessOpts) {
		o.project = func(p *registry.Project) { p.ReviewerScripts = scripts }
	})
	h.start()
	seen := 0
	for _, req := range h.runner.requests() {
		if req.Role != RoleReviewer && req.Role != RoleGate {
			continue
		}
		seen++
		if !slices.Equal(req.ReviewerScripts, scripts) {
			t.Errorf("%s request ReviewerScripts = %q, want %q", req.Role, req.ReviewerScripts, scripts)
		}
		if want := "`python3 -I -B " + h.W + "/" + scripts[0] + "`"; !strings.Contains(req.Brief, want) {
			t.Errorf("%s brief names no script command %s", req.Role, want)
		}
	}
	if seen == 0 {
		t.Fatal("no reviewer or gate round ran")
	}
}

// S1123: a claude or claude-local reviewer or gate brief names the absolute
// command of each project script and does not mark a Check line that runs it
// as denied. A codex brief, an architect brief and a project with no scripts
// gain no text.
func TestBriefNamesReviewerScripts(t *testing.T) {
	const script = "parity/drift/extract.py"
	w := baseBrief().Worktree
	command := "python3 -I -B " + w + "/" + script
	raw, _ := json.Marshal(map[string]any{"id": "S04", "slice": map[string]any{"sections": []map[string]string{{"heading": "Check", "body": "- `" + command + " --dir x`"}}}})
	for _, role := range []string{RoleReviewer, RoleGate} {
		for _, vendor := range []string{"claude", "claude-local"} {
			t.Run(role+" "+vendor, func(t *testing.T) {
				in := baseBrief()
				in.Role, in.Vendor, in.ReadOnly = role, vendor, true
				in.ReviewerScripts = []string{script}
				in.Allow = append(ReviewerGateReadOnlyAllowlist(in.Worktree), ReviewerScripts(in.Worktree, in.ReviewerScripts)...)
				in.SliceJSON = string(raw)
				got, err := BuildBrief(in)
				if err != nil {
					t.Fatal(err)
				}
				// The Check line runs the command with arguments, so only the Helpers
				// sentence holds it in backticks with nothing after it.
				if !strings.Contains(got, "`"+command+"`") {
					t.Fatalf("brief names no absolute script command %q in backticks:\n%s", command, got)
				}
				_, runnable, found := strings.Cut(got, "## Implementer-runnable Check commands\n\n")
				runnable, _, _ = strings.Cut(runnable, "\n## ")
				if !found {
					t.Fatalf("no runnable group in the brief:\n%s", got)
				}
				if !strings.Contains(runnable, "- "+command+" --dir x\n") {
					t.Errorf("runnable group lacks the script Check line: %q", runnable)
				}
				if strings.Contains(runnable, "denied in your read-only sandbox") {
					t.Errorf("script Check line is marked as denied: %q", runnable)
				}
			})
		}
	}
	for name, tc := range map[string]struct {
		role, vendor string
		scripts      []string
	}{
		"codex reviewer": {RoleReviewer, "codex", []string{script}},
		"architect":      {RoleArchitect, "claude", []string{script}},
		"no scripts":     {RoleReviewer, "claude", nil},
	} {
		t.Run(name, func(t *testing.T) {
			in := baseBrief()
			in.Role, in.Vendor, in.ReadOnly = tc.role, tc.vendor, true
			in.ReviewerScripts = tc.scripts
			got, err := BuildBrief(in)
			if err != nil {
				t.Fatal(err)
			}
			if strings.Contains(got, "python3 -I -B") {
				t.Errorf("brief names a script command it should not:\n%s", got)
			}
		})
	}
}
