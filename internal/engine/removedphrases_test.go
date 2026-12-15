// SPDX-License-Identifier: GPL-3.0-or-later

package engine

import (
	"fmt"
	"strings"
	"testing"

	"github.com/squalor-xyz/ork/internal/clitest"
	"github.com/squalor-xyz/ork/internal/runrec"
)

const removedIntro = "These guidance lines still contain phrases this slice removes; check that each is updated or still correct after the slice; rewrite a line that states the removed concept."

// removedSlice is the slice JSON slicer show gives for a slice whose Files
// section is files and whose Implement section is implement.
func removedSlice(t *testing.T, files, implement string) string {
	t.Helper()
	return sectionsSliceJSON(t, item, [2]string{"Why", "Because."}, [2]string{"Files", files}, [2]string{"Implement", implement})
}

// removedHarness starts a harness whose slice is raw, with the docs written into
// the worktree before the run. The architect runs too, so every role can be checked.
func removedHarness(t *testing.T, raw string, docs map[string]string) *harness {
	t.Helper()
	h := architectHarness(t, func(o *harnessOpts) {
		o.routesFor = func(P, W string) []clitest.Route {
			return append(presentWorktreeRoutes(P, W), clitest.Route{Tool: "slicer", Args: []string{"show", item, "--json", "--lean", "--root", W}, Stdout: raw})
		}
	})
	h.mkWorktree()
	writeDocs(t, h, docs)
	requireState(t, h.start(), runrec.StateAwaitingApproval)
	return h
}

// removedBodies returns the Removed phrases section body of each brief ("" when
// it has none), keyed by role, and fails when a listed role did not run.
func removedBodies(t *testing.T, h *harness, roles ...string) map[string][]string {
	t.Helper()
	out := map[string][]string{}
	for _, req := range h.runner.requests() {
		body := ""
		if _, rest, ok := strings.Cut(req.Brief, "## Removed phrases\n\n"); ok {
			body, _, _ = strings.Cut(rest, "\n## ")
		}
		out[req.Role] = append(out[req.Role], strings.TrimRight(body, "\n"))
	}
	for _, role := range roles {
		if len(out[role]) == 0 {
			t.Fatalf("role %s did not run: %v", role, h.runner.roles())
		}
	}
	return out
}

func TestRemovedPhrasesListGuidanceLines(t *testing.T) {
	// The padded phrase must be trimmed: untrimmed, it misses the line that ends in a full stop.
	raw := removedSlice(t, "- `docs/design.md`", `Removed phrases: "open question", " design.md section 10 ", ""`)
	h := removedHarness(t, raw, map[string]string{
		"AGENTS.md":            "Keep the design.md section 10 note.\nRecord Open Questions in adj.\n",
		"internal/x/CLAUDE.md": "Nothing here.\nSee design.md section 10.\n",
		"docs/guide.md":        "An open question stays open.\n",
		"docs/sub/a.md":        "Design.md Section 10 is gone.\n",
		// The walk visits docs/a/ before docs/a-b.md, so the list must sort by path.
		"docs/a-b.md": "An open question in a-b.\n",
		"docs/a/z.md": "See design.md section 10 in z.\n",
		// Outside the guidance files: never listed.
		"README.md":           "open question\n",
		"internal/x/notes.md": "open question\n",
		// Skipped folders: never listed, even under a guidance file name.
		".worktrees/S9/AGENTS.md":  "open question\n",
		".git/AGENTS.md":           "open question\n",
		".slicer/AGENTS.md":        "open question\n",
		"decisions/AGENTS.md":      "open question\n",
		"landed-changed/CLAUDE.md": "open question\n",
	})
	want := removedIntro + "\n\n" +
		"AGENTS.md:1: Keep the design.md section 10 note.\n" +
		"AGENTS.md:2: Record Open Questions in adj.\n" +
		"docs/a-b.md:1: An open question in a-b.\n" +
		"docs/a/z.md:1: See design.md section 10 in z.\n" +
		"docs/guide.md:1: An open question stays open.\n" +
		"docs/sub/a.md:1: Design.md Section 10 is gone.\n" +
		"internal/x/CLAUDE.md:2: See design.md section 10."
	for role, bodies := range removedBodies(t, h, RoleImplementer, RoleReviewer) {
		if role != RoleImplementer && role != RoleReviewer {
			continue
		}
		for _, body := range bodies {
			if body != want {
				t.Errorf("%s section =\n%s\nwant\n%s", role, body, want)
			}
		}
	}
}

func TestRemovedPhrasesOnlyDocOnlySlices(t *testing.T) {
	cases := []struct {
		name, files string
		want        bool
	}{
		{"a go file", "- `docs/guide.md`\n- `internal/engine/x.go`", false},
		{"only a changelog fragment", "- `landed-changed/S1799.md`", false},
		{"a changelog fragment beside a doc", "- `docs/guide.md`\n- `landed-changed/S1799.md`", true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			h := removedHarness(t, removedSlice(t, c.files, `Removed phrases: "open question"`), map[string]string{
				"docs/guide.md": "An open question stays open.\n",
			})
			for _, body := range removedBodies(t, h, RoleImplementer)[RoleImplementer] {
				if (body != "") != c.want {
					t.Errorf("section present = %v, want %v:\n%s", body != "", c.want, body)
				}
			}
		})
	}
}

func TestRemovedPhrasesOnlyImplementerAndReviewer(t *testing.T) {
	h := removedHarness(t, removedSlice(t, "- `docs/guide.md`", `Removed phrases: "open question"`), map[string]string{
		"docs/guide.md": "An open question stays open.\n",
	})
	bodies := removedBodies(t, h, RoleImplementer, RoleReviewer, RoleGate, RoleArchitect)
	for _, role := range []string{RoleImplementer, RoleReviewer} {
		for _, body := range bodies[role] {
			if body == "" {
				t.Errorf("%s brief lacks the section", role)
			}
		}
	}
	for _, role := range []string{RoleGate, RoleArchitect} {
		for _, body := range bodies[role] {
			if body != "" {
				t.Errorf("%s brief has a removed phrases section:\n%s", role, body)
			}
		}
	}
}

// ork:passes-on-base
// Guards against over-listing: with no marked line, or no matching line, the
// brief has no section and does not name it.
func TestRemovedPhrasesOmittedWithoutMarkerOrHits(t *testing.T) {
	cases := []struct {
		name, implement, doc string
	}{
		// The doc holds the phrase when no marker names it, so a fallback shows.
		{"no marked line", "Nothing to remove.", "An open question stays open.\n"},
		{"no matching line", `Removed phrases: "open question"`, "Nothing here.\n"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			h := removedHarness(t, removedSlice(t, "- `docs/guide.md`", c.implement), map[string]string{"docs/guide.md": c.doc})
			for _, body := range removedBodies(t, h, RoleImplementer, RoleReviewer)[RoleImplementer] {
				if body != "" {
					t.Errorf("implementer brief has a removed phrases section:\n%s", body)
				}
			}
			for _, req := range h.runner.requests() {
				if strings.Contains(req.Brief, "## Removed phrases") {
					t.Errorf("%s brief names the section", req.Role)
				}
			}
		})
	}
}

func TestRemovedPhrasesCapAt40Lines(t *testing.T) {
	long := "open question " + strings.Repeat("é", 300)
	var guide strings.Builder
	guide.WriteString(long + "\n")
	for i := 2; i <= 45; i++ {
		fmt.Fprintf(&guide, "Line %d has an open question.\n", i)
	}
	h := removedHarness(t, removedSlice(t, "- `docs/guide.md`", `Removed phrases: "open question"`), map[string]string{"docs/guide.md": guide.String()})
	cut := string([]rune(long)[:160])
	for _, body := range removedBodies(t, h, RoleImplementer)[RoleImplementer] {
		listed := 0
		for _, line := range strings.Split(body, "\n") {
			if strings.HasPrefix(line, "docs/guide.md:") {
				listed++
			}
		}
		if listed != 40 {
			t.Errorf("%d lines listed, want 40:\n%s", listed, body)
		}
		if !strings.Contains(body, "\ndocs/guide.md:1: "+cut+"\n") {
			t.Errorf("section lacks the first line cut to 160 characters:\n%s", body)
		}
		if !strings.Contains(body, "\ndocs/guide.md:40: Line 40 has an open question.\n") || strings.Contains(body, "docs/guide.md:41:") {
			t.Errorf("section does not stop after line 40:\n%s", body)
		}
		if !strings.HasSuffix(body, "\n5 more lines are not listed; search AGENTS.md, CLAUDE.md and docs/ for the removed phrases.") {
			t.Errorf("section lacks the count line:\n%s", body)
		}
	}
}
