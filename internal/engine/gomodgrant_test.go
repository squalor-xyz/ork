// SPDX-License-Identifier: GPL-3.0-or-later

package engine

import (
	"slices"
	"strings"
	"testing"

	"github.com/squalor-xyz/ork/internal/registry"
)

func TestGoModGrantNeedsGoModInFiles(t *testing.T) {
	const W = "/p/.worktrees/S04"
	base := "Bash(go test*)"
	want4 := []string{"Bash(go mod download)", "Bash(go mod tidy)", "Bash(go -C " + W + " mod download)", "Bash(go -C " + W + " mod tidy)"}
	rawWith := func(sections ...[2]string) string { return sectionsSliceJSON(t, "S04", sections...) }
	for _, tc := range []struct {
		name, raw, role string
		perm            Permission
		want            []string
	}{
		{"implementer go.mod", rawWith([2]string{"Files", "- `go.mod`\n"}), RoleImplementer, Permission{Allow: []string{base}}, append([]string{base}, want4...)},
		{"part go.mod", rawWith([2]string{"Files", "- `go.mod`\n"}), RolePart, Permission{Allow: []string{base}}, append([]string{base}, want4...)},
		{"sub go.mod new", rawWith([2]string{"Files", "- `sub/go.mod` (new)\n"}), RoleImplementer, Permission{Allow: []string{base}}, append([]string{base}, want4...)},
		{"go.mod anchor", rawWith([2]string{"Files", "- `go.mod:3`\n"}), RoleImplementer, Permission{Allow: []string{base}}, append([]string{base}, want4...)},
		{"go.sum only", rawWith([2]string{"Files", "- `go.sum`\n- `main.go`\n"}), RoleImplementer, Permission{Allow: []string{base}}, []string{base}},
		{"no files", rawWith([2]string{"Implement", "1. Edit `go.mod`.\n"}), RoleImplementer, Permission{Allow: []string{base}}, []string{base}},
		{"reviewer", rawWith([2]string{"Files", "- `go.mod`\n"}), RoleReviewer, Permission{Allow: []string{base}}, []string{base}},
		{"gate", rawWith([2]string{"Files", "- `go.mod`\n"}), RoleGate, Permission{Allow: []string{base}}, []string{base}},
		{"read-only", rawWith([2]string{"Files", "- `go.mod`\n"}), RoleImplementer, Permission{ReadOnly: true, Allow: []string{base}}, []string{base}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// spare capacity so mutation of input would be visible
			allow := make([]string, len(tc.perm.Allow), len(tc.perm.Allow)+4)
			copy(allow, tc.perm.Allow)
			perm := Permission{ReadOnly: tc.perm.ReadOnly, Allow: allow}
			got := withGoMod(perm, tc.role, W, tc.raw)
			if !slices.Equal(got.Allow, tc.want) {
				t.Fatalf("allow %q, want %q", got.Allow, tc.want)
			}
			if !slices.Equal(allow, tc.perm.Allow) {
				t.Fatalf("input changed: %q", allow)
			}
		})
	}
	t.Run("worktree with space", func(t *testing.T) {
		raw := rawWith([2]string{"Files", "- `go.mod`\n"})
		got := withGoMod(Permission{Allow: []string{base}}, RoleImplementer, "/p/my worktrees/S04", raw)
		want := []string{base, "Bash(go mod download)", "Bash(go mod tidy)"}
		if !slices.Equal(got.Allow, want) {
			t.Fatalf("allow %q, want %q", got.Allow, want)
		}
	})
	t.Run("already present", func(t *testing.T) {
		raw := rawWith([2]string{"Files", "- `go.mod`\n"})
		got := withGoMod(Permission{Allow: append([]string{base}, want4...)}, RoleImplementer, W, raw)
		if !slices.Equal(got.Allow, append([]string{base}, want4...)) {
			t.Fatalf("allow %q", got.Allow)
		}
	})
}

func TestGoModRoundGrantsImplementerFromMainSlice(t *testing.T) {
	for _, tc := range []struct {
		name         string
		root, branch string
		wantGrant    bool
		readOnly     bool
	}{
		{
			name:      "main lists go.mod",
			root:      pathsSliceJSON(t, [2]string{"Files", "- `go.mod`\n"}, [2]string{"Check", spans("go mod tidy")}),
			branch:    pathsSliceJSON(t, [2]string{"Files", "- `main.go`\n"}, [2]string{"Check", spans("go mod tidy")}),
			wantGrant: true,
		},
		{
			name:      "only worktree lists go.mod",
			root:      pathsSliceJSON(t, [2]string{"Files", "- `main.go`\n"}, [2]string{"Check", spans("go mod tidy")}),
			branch:    pathsSliceJSON(t, [2]string{"Files", "- `go.mod`\n"}, [2]string{"Check", spans("go mod tidy")}),
			wantGrant: false,
		},
		{
			name:      "read-only implementer lists go.mod",
			root:      pathsSliceJSON(t, [2]string{"Files", "- `go.mod`\n"}, [2]string{"Check", spans("go mod tidy")}),
			branch:    pathsSliceJSON(t, [2]string{"Files", "- `go.mod`\n"}, [2]string{"Check", spans("go mod tidy")}),
			wantGrant: false,
			readOnly:  true,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := pathsHarness(t, tc.root, tc.branch)
			if tc.readOnly {
				h.cfg.Project.Permissions = map[string]registry.Permission{RoleImplementer: {Preset: "read-only"}}
				h.proj = h.cfg.Project
			}
			e := h.start()
			seen := map[string]bool{}
			for _, req := range h.runner.requests() {
				seen[req.Role] = true
				switch req.Role {
				case RoleImplementer:
					for _, entry := range []string{"Bash(go mod download)", "Bash(go mod tidy)", "Bash(go -C " + h.W + " mod download)", "Bash(go -C " + h.W + " mod tidy)"} {
						if slices.Contains(req.Allowlist, entry) != tc.wantGrant {
							t.Errorf("implementer allowlist %q contains %q = %v, want %v", req.Allowlist, entry, slices.Contains(req.Allowlist, entry), tc.wantGrant)
						}
					}
				case RoleReviewer:
					_, runnable, _ := strings.Cut(req.Brief, "## Implementer-runnable Check commands\n")
					runnable, _, _ = strings.Cut(runnable, "\n## ")
					if tc.wantGrant && !strings.Contains(runnable, "- go mod tidy") {
						t.Errorf("reviewer brief runnable %q lacks go mod tidy", runnable)
					}
					if tc.readOnly && strings.Contains(runnable, "- go mod tidy") {
						t.Errorf("reviewer brief runnable %q holds go mod tidy for a read-only implementer", runnable)
					}
				}
			}
			if !seen[RoleImplementer] || !seen[RoleReviewer] {
				t.Fatalf("roles run: %v", seen)
			}
			if rec := e.Snapshot(); len(rec.Grants) != 0 {
				t.Errorf("run grants %q, want none", rec.Grants)
			}
		})
	}
}
