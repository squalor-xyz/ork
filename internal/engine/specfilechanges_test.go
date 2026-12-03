// SPDX-License-Identifier: GPL-3.0-or-later

package engine

import (
	"context"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/squalor-xyz/ork/internal/clitest"
)

func TestParseChangedLog(t *testing.T) {
	out := strings.Join([]string{
		"commit abc1234 S881: add proposedDecided",
		"internal/engine/citeddecisions.go",
		"docs/design.md",
		"",
		"commit def5678 S885: resolve ranges",
		"internal/engine/citeddecisions.go",
	}, "\n")
	want := map[string][]string{
		"internal/engine/citeddecisions.go": {"abc1234 S881: add proposedDecided", "def5678 S885: resolve ranges"},
		"docs/design.md":                    {"abc1234 S881: add proposedDecided"},
	}
	if got := parseChangedLog(out); !reflect.DeepEqual(got, want) {
		t.Fatalf("got %q\nwant %q", got, want)
	}
	if got := parseChangedLog(""); got == nil || len(got) != 0 {
		t.Fatalf("empty input: got %#v, want an empty map", got)
	}
}

func TestFilesChangedFindings(t *testing.T) {
	five := []string{"a1 S1: one", "a2 S2: two", "a3 S3: three", "a4 S4: four", "a5 S5: five"}
	cases := []struct {
		name   string
		paths  []string
		byPath map[string][]string
		want   []string
	}{
		{
			name:   "one label",
			paths:  []string{"internal/x.go"},
			byPath: map[string][]string{"internal/x.go": {"abc1234 S881: add a field"}},
			want:   []string{"- `internal/x.go`: abc1234 S881: add a field"},
		},
		{
			name:   "five labels",
			paths:  []string{"a.go"},
			byPath: map[string][]string{"a.go": five},
			want:   []string{"- `a.go`: a1 S1: one; a2 S2: two; a3 S3: three; and 2 more: a4, a5"},
		},
		{
			name:   "four labels",
			paths:  []string{"a.go"},
			byPath: map[string][]string{"a.go": five[:4]},
			want:   []string{"- `a.go`: a1 S1: one; a2 S2: two; a3 S3: three; and 1 more: a4"},
		},
		{
			name:   "label without subject",
			paths:  []string{"a.go"},
			byPath: map[string][]string{"a.go": {five[0], five[1], five[2], "a4"}},
			want:   []string{"- `a.go`: a1 S1: one; a2 S2: two; a3 S3: three; and 1 more: a4"},
		},
		{
			name:   "no labels and order",
			paths:  []string{"z.go", "none.go", "a.go"},
			byPath: map[string][]string{"a.go": {"a1 S1: one"}, "z.go": {"z1 S9: nine"}},
			want:   []string{"- `z.go`: z1 S9: nine", "- `a.go`: a1 S1: one"},
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := filesChangedFindings(c.paths, c.byPath); !reflect.DeepEqual(got, c.want) {
				t.Fatalf("got %q\nwant %q", got, c.want)
			}
		})
	}
}

// filesChangedSpecCheckBrief runs a spec check of S10 and S11 where S10's
// Files section names internal/x.go, which exists in the project, and returns
// the brief and the fake's git log calls.
func filesChangedSpecCheckBrief(t *testing.T, logJSON, gitLog string) (string, []clitest.Call) {
	t.Helper()
	h := newHarness(t, func(o *harnessOpts) {
		o.routesFor = func(P, W string) []clitest.Route {
			if err := os.MkdirAll(filepath.Join(P, "internal"), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(P, "internal", "x.go"), []byte("package x\n"), 0o644); err != nil {
				t.Fatal(err)
			}
			// P/abs.go exists, so only the absolute-path rule drops `/abs.go`;
			// `../ork/internal/x.go` resolves to the same existing file.
			if err := os.WriteFile(filepath.Join(P, "abs.go"), []byte("package x\n"), 0o644); err != nil {
				t.Fatal(err)
			}
			return []clitest.Route{
				{Tool: "git", Args: []string{"-C", P, "rev-parse", "HEAD"}, Stdout: "abc"},
				{Tool: "git", Args: []string{"-C", P, "rev-parse", "--show-prefix"}},
				{Tool: "git", Args: []string{"-C", P, "status", "--porcelain"}, Prefix: true},
				{Tool: "git", Args: []string{"-C", P, "log"}, Prefix: true, Stdout: gitLog},
				{Tool: "slicer", Args: []string{"log"}, Prefix: true, Stdout: logJSON},
				{Tool: "slicer", Args: []string{"show", "S10"}, Prefix: true, Stdout: sectionsSliceJSON(t, "S10",
					[2]string{"Files", "- `internal/x.go:10-20` (`Thing`)\n- `internal/new.go` (new)\n- `/abs.go`\n- `../ork/internal/x.go`"},
					[2]string{"Implement", "1. Add a field."})},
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
	var logs []clitest.Call
	for _, c := range h.fake.CallsTo("git") {
		if slices.Contains(c.Args, "log") {
			logs = append(logs, c)
		}
	}
	return brief, logs
}

func TestSpecCheckBriefListsFilesChangedAfterTheSpec(t *testing.T) {
	const wrote = `[{"when":"2026-11-26T02:00:00Z"}]`
	const gitLog = "commit abc1234 S881: add a field\ninternal/x.go\n"
	t.Run("changed", func(t *testing.T) {
		brief, logs := filesChangedSpecCheckBrief(t, wrote, gitLog)
		_, body, found := strings.Cut(brief, "\n## Files changed after the spec\n")
		if !found {
			t.Fatalf("no Files changed after the spec section:\n%s", brief)
		}
		body, _, _ = strings.Cut(body, "\n## ")
		if !strings.Contains(body, "- S10: `internal/x.go`: abc1234 S881: add a field") {
			t.Errorf("missing finding: %s", body)
		}
		if !strings.Contains(body, "advisory") {
			t.Errorf("missing advisory: %s", body)
		}
		if len(logs) != 1 {
			t.Fatalf("git log calls: %q", logs)
		}
		args := logs[0].Args
		if !slices.Contains(args, "--since=2026-11-26T02:00:00Z") {
			t.Errorf("git log args lack --since: %q", args)
		}
		if n := len(args); n < 2 || args[n-2] != "--" || args[n-1] != "internal/x.go" {
			t.Errorf("git log args do not end with -- internal/x.go: %q", args)
		}
		// A new, an absolute and a .. path are not passed to git log.
		if paths := args[slices.Index(args, "--")+1:]; !reflect.DeepEqual(paths, []string{"internal/x.go"}) {
			t.Errorf("git log paths %q, want only internal/x.go", paths)
		}
	})
	t.Run("no spec write", func(t *testing.T) {
		brief, logs := filesChangedSpecCheckBrief(t, `[]`, gitLog)
		if strings.Contains(brief, "Files changed after the spec") {
			t.Error("no spec write got a Files changed after the spec section")
		}
		if len(logs) != 0 {
			t.Errorf("git log calls without a spec write: %q", logs)
		}
	})
	t.Run("no commits", func(t *testing.T) {
		brief, _ := filesChangedSpecCheckBrief(t, wrote, "")
		if strings.Contains(brief, "Files changed after the spec") {
			t.Error("no commits got a Files changed after the spec section")
		}
	})
}
