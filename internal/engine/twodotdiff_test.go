// SPDX-License-Identifier: GPL-3.0-or-later

package engine

import (
	"strings"
	"testing"
)

func TestTwoDotDiffFindings(t *testing.T) {
	cases := []struct {
		name  string
		raw   string
		count int
		holds []string
	}{
		{
			name:  "two revisions after an option",
			raw:   implementSliceJSON(t, "S1", "2. Run `git diff --name-only HEAD BASE`."),
			count: 1,
			holds: []string{"`git diff --name-only HEAD BASE`", "`HEAD...BASE`"},
		},
		{
			name:  "two-dot range before paths",
			raw:   implementSliceJSON(t, "S1", "Run `git diff main..feature -- a.go`."),
			count: 1,
			holds: []string{"`main...feature`"},
		},
		{
			name:  "git -C pair skipped",
			raw:   implementSliceJSON(t, "S1", "Run `git -C DIR diff A B`."),
			count: 1,
			holds: []string{"`A...B`"},
		},
		{
			name:  "check is read",
			raw:   sectionsSliceJSON(t, "S1", [2]string{"Check", "- `git diff A B` exits 0."}),
			count: 1,
			holds: []string{"`git diff A B`"},
		},
		{name: "three-dot", raw: implementSliceJSON(t, "S1", "Run `git diff A...B`.")},
		{name: "one revision then path", raw: implementSliceJSON(t, "S1", "Run `git diff HEAD -- a.go`.")},
		{name: "cached", raw: implementSliceJSON(t, "S1", "Run `git diff --cached`.")},
		{name: "stat one revision", raw: implementSliceJSON(t, "S1", "Run `git diff --stat MB`.")},
		{name: "no-index", raw: implementSliceJSON(t, "S1", "Run `git diff --no-index a b`.")},
		{name: "command substitution then path", raw: implementSliceJSON(t, "S1", "Run `git diff $(git merge-base main HEAD) -- a.go`.")},
		{name: "substitution with stat", raw: implementSliceJSON(t, "S1", "Run `git diff --stat $(git merge-base main HEAD)`.")},
		{name: "substitution and a revision", raw: implementSliceJSON(t, "S1", "Run `git diff $(git merge-base main HEAD) HEAD`.")},
		{name: "git log", raw: implementSliceJSON(t, "S1", "Run `git log A B`.")},
		{name: "not git", raw: implementSliceJSON(t, "S1", "Run `rg -n 'git diff A B' docs`.")},
		{name: "other tool diff", raw: implementSliceJSON(t, "S1", "Run `svn diff A B`.")},
		{name: "failing tests not read", raw: sectionsSliceJSON(t, "S1", [2]string{"Failing tests", "- `git diff A B` exits 0."})},
		{
			name: "same span twice",
			raw: sectionsSliceJSON(t, "S1",
				[2]string{"Implement", "1. Run `git diff A B`."},
				[2]string{"Check", "- `git diff A B` exits 0."}),
			count: 1,
			holds: []string{"`git diff A B`"},
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := twoDotDiffFindings(c.raw)
			if len(got) != c.count {
				t.Fatalf("got %d findings, want %d: %q", len(got), c.count, got)
			}
			for _, want := range c.holds {
				if !strings.Contains(got[0], want) {
					t.Errorf("finding %q does not hold %q", got[0], want)
				}
			}
		})
	}
}

func TestTwoDotDiffSection(t *testing.T) {
	t.Run("text", func(t *testing.T) {
		s := twoDotDiffSection(map[string][]string{"S2": {"- x"}, "S1": {"- y"}})
		if s == nil {
			t.Fatal("nil section")
		}
		if s.Title != "Two-dot git diff" {
			t.Errorf("title %q", s.Title)
		}
		if !strings.HasPrefix(s.Body, "- S1: y\n- S2: x\n") {
			t.Errorf("body prefix: %q", s.Body)
		}
		if !strings.Contains(s.Body, "advisory") {
			t.Errorf("missing advice: %q", s.Body)
		}
		if !strings.Contains(s.Body, "Finding:") {
			t.Errorf("missing Finding: %q", s.Body)
		}
	})
	t.Run("empty map", func(t *testing.T) {
		if s := twoDotDiffSection(map[string][]string{}); s != nil {
			t.Errorf("empty map: %+v", s)
		}
	})
	t.Run("empty lists", func(t *testing.T) {
		if s := twoDotDiffSection(map[string][]string{"S1": nil}); s != nil {
			t.Errorf("empty lists: %+v", s)
		}
	})
}

func TestSpecCheckBriefListsTwoDotDiff(t *testing.T) {
	t.Run("two-dot", func(t *testing.T) {
		brief := absPathSpecCheckBrief(t, "1. Run `git diff HEAD BASE`.")
		_, body, found := strings.Cut(brief, "\n## Two-dot git diff\n")
		if !found {
			t.Fatalf("no Two-dot git diff section:\n%s", brief)
		}
		body, _, _ = strings.Cut(body, "\n## ")
		if !strings.Contains(body, "- S10: ") {
			t.Errorf("missing finding: %s", body)
		}
	})
	t.Run("three-dot", func(t *testing.T) {
		brief := absPathSpecCheckBrief(t, "1. Run `git diff A...B`.")
		if strings.Contains(brief, "## Two-dot git diff") {
			t.Error("three-dot diff got a Two-dot git diff section")
		}
	})
}
