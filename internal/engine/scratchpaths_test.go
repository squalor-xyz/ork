// SPDX-License-Identifier: GPL-3.0-or-later

package engine

import (
	"strings"
	"testing"
)

// TestImplementerBriefRedirectsScratchPaths checks that an implementer or
// part brief whose slice names .scratch/ paths tells the role to write them
// under its temp directory, right after the Workspace limit (S1054).
func TestImplementerBriefRedirectsScratchPaths(t *testing.T) {
	const scratchSlice = `{"id":"S04","title":"Engine","slice":{"sections":[{"heading":"Implement","body":"Render with -renders .scratch/S04."}]}}`
	const tmp = "/state/runs/r1/tmp/implementer-1"
	wantSection := "## Scratch paths\n\nThis slice names `.scratch/` paths. Write each of them under your temp directory `" + tmp + "` instead (for example `-renders " + tmp + "/NAME`), not in the worktree or the main checkout. Such files are not part of the slice.\n\n"

	build := func(t *testing.T, in BriefInput) string {
		t.Helper()
		got, err := BuildBrief(in)
		if err != nil {
			t.Fatal(err)
		}
		return got
	}

	for _, role := range []string{RoleImplementer, RolePart} {
		t.Run(role+"/scratch", func(t *testing.T) {
			in := baseBrief()
			in.Role, in.SliceJSON = role, scratchSlice
			got := build(t, in)
			i := strings.Index(got, "## Workspace limit\n\n")
			if i < 0 {
				t.Fatal("brief has no Workspace limit section")
			}
			rest := got[i+len("## Workspace limit\n\n"):]
			end := strings.Index(rest, "\n\n")
			if end < 0 {
				t.Fatal("Workspace limit section has no end")
			}
			after := rest[end+2:]
			if !strings.HasPrefix(after, wantSection) {
				t.Errorf("section after the Workspace limit is not Scratch paths:\n%.400s", after)
			}
			if strings.Count(got, "## Scratch paths") != 1 {
				t.Errorf("brief has %d Scratch paths sections, want 1", strings.Count(got, "## Scratch paths"))
			}
		})
	}

	t.Run("no scratch", func(t *testing.T) {
		in := baseBrief()
		if got := build(t, in); strings.Contains(got, "## Scratch paths") {
			t.Error("brief for a slice without .scratch/ has a Scratch paths section")
		}
	})

	// BuildBrief refuses an empty TempDir, so such a brief has no section either.
	t.Run("no temp dir", func(t *testing.T) {
		in := baseBrief()
		in.SliceJSON, in.TempDir = scratchSlice, ""
		got, err := BuildBrief(in)
		if err == nil && strings.Contains(got, "## Scratch paths") {
			t.Error("brief without a temp directory has a Scratch paths section")
		}
	})

	// The section names the process temp dir, the one "Your temp directory"
	// prints, when ork sets one apart from TempDir.
	t.Run("process temp dir", func(t *testing.T) {
		in := baseBrief()
		in.SliceJSON, in.TMPDir = scratchSlice, "/state/t/abc"
		got := build(t, in)
		if !strings.Contains(got, "## Scratch paths\n\nThis slice names `.scratch/` paths. Write each of them under your temp directory `/state/t/abc` instead (for example `-renders /state/t/abc/NAME`)") {
			t.Error("Scratch paths section does not name the process temp dir")
		}
		if !strings.Contains(got, "Your temp directory: /state/t/abc\n") {
			t.Error("Your files names another temp dir")
		}
	})

	t.Run("reviewer", func(t *testing.T) {
		in := baseBrief()
		in.Role, in.ReadOnly, in.SliceJSON = RoleReviewer, true, scratchSlice
		if got := build(t, in); strings.Contains(got, "## Scratch paths") {
			t.Error("reviewer brief has a Scratch paths section")
		}
	})
}
