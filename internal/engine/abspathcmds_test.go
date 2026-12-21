// SPDX-License-Identifier: GPL-3.0-or-later

package engine

import (
	"context"
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"github.com/squalor-xyz/ork/internal/clitest"
)

// sectionsSliceJSON builds slice JSON as slicer show --json gives it, with
// the given heading and body pairs as its sections.
func sectionsSliceJSON(t *testing.T, id string, sections ...[2]string) string {
	t.Helper()
	var list []map[string]string
	for _, s := range sections {
		list = append(list, map[string]string{"heading": s[0], "body": s[1]})
	}
	b, err := json.Marshal(map[string]any{
		"id": id, "title": "T" + id, "status": "ready",
		"slice": map[string]any{"id": id, "title": "T" + id, "size": "S", "sections": list},
	})
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestAbsPathCommandFindings(t *testing.T) {
	const root = "/home/u/proj"
	cases := []struct {
		name string
		raw  string
		want []string
	}{
		{
			name: "spdx line",
			raw:  implementSliceJSON(t, "S1", "1. Start the file with `// SPDX-License-Identifier: GPL-3.0-or-later`."),
		},
		{
			name: "go comment",
			raw:  sectionsSliceJSON(t, "S1", [2]string{"Failing tests", "- the file holds `// func TestA(` after the edit."}),
		},
		{
			name: "go call",
			raw:  sectionsSliceJSON(t, "S1", [2]string{"Failing tests", "- `matchingEntries(allow, \"git -C /w status\")` admits it."}),
		},
		{
			name: "go call implement",
			raw:  implementSliceJSON(t, "S1", "1. Call `PinGitC(list, \"/w\")`."),
		},
		{
			name: "trailing comment",
			raw:  implementSliceJSON(t, "S1", "1. Add `x := 1 // see /etc/x`."),
		},
		{
			name: "before comment",
			raw:  implementSliceJSON(t, "S1", "1. Run `go test -renders /r/x ./... // why`."),
			want: []string{"- `go test -renders /r/x ./... // why` holds the absolute path `/r/x`, outside the worktree."},
		},
		{
			name: "implement",
			raw:  implementSliceJSON(t, "S1", "3. The list holds `- go test ./internal/cli -run X -renders /state/runs/r1/tmp/reviewer-1/renders -render-fixture show`."),
			want: []string{"- `- go test ./internal/cli -run X -renders /state/runs/r1/tmp/reviewer-1/renders -render-fixture show` holds the absolute path `/state/runs/r1/tmp/reviewer-1/renders`, outside the worktree."},
		},
		{
			name: "check value after equals",
			raw:  sectionsSliceJSON(t, "S1", [2]string{"Check", "- `go test -coverprofile=/tmp/c.out ./...`"}),
			want: []string{"- `go test -coverprofile=/tmp/c.out ./...` holds the absolute path `/tmp/c.out`, outside the worktree."},
		},
		{
			name: "failing tests quotes trimmed",
			raw:  sectionsSliceJSON(t, "S1", [2]string{"Failing tests", "- runs `git -C '/var/x' status` first"}),
			want: []string{"- `git -C '/var/x' status` holds the absolute path `/var/x`, outside the worktree."},
		},
		{
			name: "awk program text",
			raw:  sectionsSliceJSON(t, "S1", [2]string{"Check", "- `awk '/^- \\*\\*Drain\\.\\*\\*/,/^- x/' docs/a.md`"}),
		},
		{
			name: "sed program text",
			raw:  sectionsSliceJSON(t, "S1", [2]string{"Check", "- `sed -n '/a/,/b/p' docs/a.md`"}),
		},
		{
			name: "awk path argument",
			raw:  sectionsSliceJSON(t, "S1", [2]string{"Check", "- `awk '/^- x/' /etc/x`"}),
			want: []string{"- `awk '/^- x/' /etc/x` holds the absolute path `/etc/x`, outside the worktree."},
		},
		{
			name: "sed path after program",
			raw:  sectionsSliceJSON(t, "S1", [2]string{"Check", "- `sed -n '/a/,/b/p' /etc/x`"}),
			want: []string{"- `sed -n '/a/,/b/p' /etc/x` holds the absolute path `/etc/x`, outside the worktree."},
		},
		{
			name: "inside root",
			raw:  implementSliceJSON(t, "S1", "1. Run `git -C /home/u/proj/.worktrees/S1 status`."),
		},
		{
			name: "one word",
			raw:  implementSliceJSON(t, "S1", "1. Read `/usr/lib/go/src/fmt`."),
		},
		{
			name: "relative",
			raw:  sectionsSliceJSON(t, "S1", [2]string{"Check", "- `go test ./...`"}),
		},
		{
			name: "why not read",
			raw:  sectionsSliceJSON(t, "S1", [2]string{"Why", "Run `rg /etc/x` by hand."}),
		},
		{
			name: "same span twice",
			raw: sectionsSliceJSON(t, "S1",
				[2]string{"Implement", "1. Run `go test -renders /r/x ./...`."},
				[2]string{"Check", "- `go test -renders /r/x ./...`"}),
			want: []string{"- `go test -renders /r/x ./...` holds the absolute path `/r/x`, outside the worktree."},
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := absPathCommandFindings(root, c.raw); !reflect.DeepEqual(got, c.want) {
				t.Fatalf("got %q\nwant %q", got, c.want)
			}
		})
	}
}

func TestAbsPathCommandsSection(t *testing.T) {
	t.Run("text", func(t *testing.T) {
		s := absPathCommandsSection(map[string][]string{"S2": {"- x"}, "S1": {"- y"}})
		if s == nil {
			t.Fatal("nil section")
		}
		if s.Title != "Absolute paths in commands" {
			t.Errorf("title %q", s.Title)
		}
		if !strings.HasPrefix(s.Body, "- S1: y\n- S2: x\n") {
			t.Errorf("body prefix: %q", s.Body)
		}
		if !strings.Contains(s.Body, "This list is advisory") {
			t.Errorf("missing advice: %q", s.Body)
		}
		if !strings.Contains(s.Body, "Finding:") {
			t.Errorf("missing Finding: %q", s.Body)
		}
	})
	t.Run("empty map", func(t *testing.T) {
		if s := absPathCommandsSection(map[string][]string{}); s != nil {
			t.Errorf("empty map: %+v", s)
		}
	})
	t.Run("empty lists", func(t *testing.T) {
		if s := absPathCommandsSection(map[string][]string{"S1": nil}); s != nil {
			t.Errorf("empty lists: %+v", s)
		}
	})
}

func absPathSpecCheckBrief(t *testing.T, implement string) string {
	t.Helper()
	h := newHarness(t, func(o *harnessOpts) {
		o.routesFor = func(P, W string) []clitest.Route {
			return []clitest.Route{
				{Tool: "git", Args: []string{"-C", P, "rev-parse", "HEAD"}, Stdout: "abc"},
				{Tool: "git", Args: []string{"-C", P, "rev-parse", "--show-prefix"}},
				{Tool: "git", Args: []string{"-C", P, "status", "--porcelain"}, Prefix: true},
				{Tool: "slicer", Args: []string{"show", "S10"}, Prefix: true, Stdout: implementSliceJSON(t, "S10", implement)},
				{Tool: "slicer", Args: []string{"show", "S11"}, Prefix: true, Stdout: specSliceJSON("S11", "eleven")},
			}
		}
	})
	var brief string
	h.runner.script = func(req Request, _ int) (Result, error) {
		brief = req.Brief
		return Result{Exit: ExitOK, Report: specReport}, nil
	}
	if _, err := RunSpecCheck(context.Background(), h.deps, specConfig(h, t)); err != nil {
		t.Fatal(err)
	}
	return brief
}

func TestSpecCheckBriefListsAbsolutePathCommands(t *testing.T) {
	t.Run("outside", func(t *testing.T) {
		brief := absPathSpecCheckBrief(t, "1. Run `go test ./x -renders /state/r/renders`.")
		_, body, found := strings.Cut(brief, "\n## Absolute paths in commands\n")
		if !found {
			t.Fatalf("no Absolute paths in commands section:\n%s", brief)
		}
		body, _, _ = strings.Cut(body, "\n## ")
		if !strings.Contains(body, "- S10: ") {
			t.Errorf("missing finding: %s", body)
		}
	})
	t.Run("relative", func(t *testing.T) {
		brief := absPathSpecCheckBrief(t, "1. Run `go test ./...`.")
		if strings.Contains(brief, "Absolute paths in commands") {
			t.Error("relative command got an Absolute paths in commands section")
		}
	})
}
