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
	six := append(slices.Clone(five), "a6 S6: six")
	// 120, 80 and 81 characters.
	long := "abc1234 " + strings.Repeat("x", 112)
	cut := "abc1234 " + strings.Repeat("x", 69) + "..."
	exact := "abc1234 " + strings.Repeat("y", 72)
	// 80 characters in more than 80 bytes, then 81 characters.
	accent := string(rune(0xe9)) // one character, two bytes
	wide := "abc1234 " + strings.Repeat(accent, 72)
	cases := []struct {
		name     string
		paths    []string
		byPath   map[string][]string
		passages map[string][]string
		want     []string
	}{
		{
			name:   "six labels, no passage",
			paths:  []string{"a.go"},
			byPath: map[string][]string{"a.go": six},
			want:   []string{"- `a.go`: a1 S1: one; a2 S2: two; a3 S3: three; a4 S4: four; a5 S5: five; and 1 older commits since the spec, not listed"},
		},
		{
			name:     "passage commits",
			paths:    []string{"a.go"},
			byPath:   map[string][]string{"a.go": five},
			passages: map[string][]string{"a.go": {"a3 S3: three"}},
			want:     []string{"- `a.go` (commits in the passages its Files entry names): a3 S3: three"},
		},
		{
			name:     "six passage commits are all listed",
			paths:    []string{"a.go"},
			byPath:   map[string][]string{"a.go": six},
			passages: map[string][]string{"a.go": six},
			want:     []string{"- `a.go` (commits in the passages its Files entry names): a1 S1: one; a2 S2: two; a3 S3: three; a4 S4: four; a5 S5: five; a6 S6: six"},
		},
		{
			name:     "passage untouched",
			paths:    []string{"a.go"},
			byPath:   map[string][]string{"a.go": five[:2]},
			passages: map[string][]string{"a.go": {}},
			want:     []string{"- `a.go`: 2 commits since the spec, none in the passages its Files entry names"},
		},
		{
			name:   "long subject",
			paths:  []string{"a.go"},
			byPath: map[string][]string{"a.go": {long}},
			want:   []string{"- `a.go`: " + cut},
		},
		{
			name:     "long passage subject",
			paths:    []string{"a.go"},
			byPath:   map[string][]string{"a.go": {long}},
			passages: map[string][]string{"a.go": {long}},
			want:     []string{"- `a.go` (commits in the passages its Files entry names): " + cut},
		},
		{
			name:   "80 characters are kept",
			paths:  []string{"a.go"},
			byPath: map[string][]string{"a.go": {exact}},
			want:   []string{"- `a.go`: " + exact},
		},
		{
			name:   "characters, not bytes",
			paths:  []string{"a.go"},
			byPath: map[string][]string{"a.go": {wide, wide + accent}},
			want:   []string{"- `a.go`: " + wide + "; abc1234 " + strings.Repeat(accent, 69) + "..."},
		},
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
			want:   []string{"- `a.go`: a1 S1: one; a2 S2: two; a3 S3: three; a4 S4: four; a5 S5: five"},
		},
		{
			name:   "four labels",
			paths:  []string{"a.go"},
			byPath: map[string][]string{"a.go": five[:4]},
			want:   []string{"- `a.go`: a1 S1: one; a2 S2: two; a3 S3: three; a4 S4: four"},
		},
		{
			name:   "label without subject",
			paths:  []string{"a.go"},
			byPath: map[string][]string{"a.go": {five[0], five[1], five[2], "a4"}},
			want:   []string{"- `a.go`: a1 S1: one; a2 S2: two; a3 S3: three; a4"},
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
			if got := filesChangedFindings(c.paths, c.byPath, c.passages); !reflect.DeepEqual(got, c.want) {
				t.Fatalf("got %q\nwant %q", got, c.want)
			}
		})
	}
}

func TestFilesPassages(t *testing.T) {
	root := t.TempDir()
	for name, text := range map[string]string{
		"a.go": "package a\n\nfunc Thing() {\n\t_ = 0\n}\n",
		"d.go": "package a\n\n// Other is the second function.\nfunc Other() {}\n\nfunc Thing2() {}\n",
		"b.md": "# B\n\none\ntwo\n",
		"c.go": "package a\n",
		"e.md": "# E\n\nintro\n\n## Second part\n\nbody\n",
	} {
		if err := os.WriteFile(filepath.Join(root, name), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	paths := []string{"a.go", "b.md", "c.go", "d.go", "e.md"}
	cases := []struct {
		name  string
		files string
		want  map[string][][2]int
	}{
		{
			name:  "symbol, anchor and neither",
			files: "- `a.go` (`Thing`)\n- `b.md:4-9` (the intro)\n- `c.go`",
			want:  map[string][][2]int{"a.go": {{3, 5}}, "b.md": {{4, 9}}},
		},
		{
			name:  "the named symbol wins over the line anchor",
			files: "- `a.go:1-2` (`Thing`)",
			want:  map[string][][2]int{"a.go": {{3, 5}}},
		},
		{
			name:  "each path keeps its own note",
			files: "- `a.go` (`Thing`), `d.go` (`Other`)",
			want:  map[string][][2]int{"a.go": {{3, 5}}, "d.go": {{3, 4}}},
		},
		{
			name:  "a note does not reach back to the path before it",
			files: "- `a.go` (no symbol), `d.go` (`Thing`)",
			want:  map[string][][2]int{},
		},
		{
			name:  "every passage once, with a cleaned path and a one-line anchor",
			files: "- `a.go` (`Thing`)\n* `./a.go:3-5`\n- `a.go:20`",
			want:  map[string][][2]int{"a.go": {{3, 5}, {20, 20}}},
		},
		{
			name:  "a line that is not a bullet",
			files: "See `b.md:1-2`.",
			want:  map[string][][2]int{},
		},
		{
			name:  "every symbol a Go note names",
			files: "- `d.go` (`Other`, `Thing2`)",
			want:  map[string][][2]int{"d.go": {{3, 4}, {6, 6}}},
		},
		{
			name:  "a symbol that does not exist yet hides no later one",
			files: "- `d.go:1` (new `Three`; `Thing2`)",
			want:  map[string][][2]int{"d.go": {{6, 6}}},
		},
		{
			name:  "a Markdown note is read whole",
			files: "- `e.md` (the Second part section)",
			want:  map[string][][2]int{"e.md": {{5, 7}}},
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := filesPassages(root, c.files, paths); !reflect.DeepEqual(got, c.want) {
				t.Fatalf("got %v\nwant %v", got, c.want)
			}
		})
	}
	t.Run("a path that is not listed", func(t *testing.T) {
		if got := filesPassages(root, "- `b.md:4-9`", []string{"a.go"}); len(got) != 0 {
			t.Fatalf("got %v, want no entry", got)
		}
	})
}

// filesChangedSpecCheckBrief runs a spec check of S10 and S11 where S10's
// Files section names internal/x.go, which exists in the project, and returns
// the brief and the fake's git log calls. The first git log call prints gitLog;
// with lineLog, each later call gets that reply instead.
func filesChangedSpecCheckBrief(t *testing.T, logJSON, gitLog string, lineLog ...clitest.Reply) (string, []clitest.Call) {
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
				{Tool: "git", Args: []string{"-C", P, "log"}, Prefix: true, Seq: append([]clitest.Reply{{Stdout: gitLog}}, lineLog...)},
				{Tool: "slicer", Args: []string{"log"}, Prefix: true, Stdout: logJSON},
				{Tool: "slicer", Args: []string{"show", "S10"}, Prefix: true, Stdout: sectionsSliceJSON(t, "S10",
					[2]string{"Files", "- `internal/x.go:10-20` (`Thing`)\n- `internal/new.go` (new)\n- `/abs.go`\n- `../ork/internal/x.go`\n- `internal/x.go:30`"},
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
	section := func(t *testing.T, brief string) string {
		t.Helper()
		_, body, found := strings.Cut(brief, "\n## Files changed after the spec\n")
		if !found {
			t.Fatalf("no Files changed after the spec section:\n%s", brief)
		}
		body, _, _ = strings.Cut(body, "\n## ")
		return body
	}
	t.Run("changed", func(t *testing.T) {
		brief, logs := filesChangedSpecCheckBrief(t, wrote, gitLog)
		body := section(t, brief)
		if !strings.Contains(body, "- S10: `internal/x.go` (commits in the passages its Files entry names): abc1234 S881: add a field") {
			t.Errorf("missing finding: %s", body)
		}
		if !strings.Contains(body, "advisory") {
			t.Errorf("missing advisory: %s", body)
		}
		if len(logs) != 2 {
			t.Fatalf("git log calls: %q", logs)
		}
		line := logs[1].Args
		for _, want := range []string{"-s", "--since=2026-11-26T02:00:00Z", changedLogFormat} {
			if !slices.Contains(line, want) {
				t.Errorf("git log -L args lack %s: %q", want, line)
			}
		}
		// One -L per passage.
		wantL := []string{"-L", "10,20:internal/x.go", "-L", "30,30:internal/x.go"}
		if i := slices.Index(line, "-L"); i < 0 || i+len(wantL) > len(line) || !slices.Equal(line[i:i+len(wantL)], wantL) {
			t.Errorf("git log args lack %q: %q", wantL, line)
		}
		if line[len(line)-1] != "HEAD" {
			t.Errorf("git log -L args do not end with HEAD: %q", line)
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
	t.Run("passage untouched", func(t *testing.T) {
		brief, _ := filesChangedSpecCheckBrief(t, wrote, gitLog, clitest.Reply{})
		body := section(t, brief)
		if !strings.Contains(body, "- S10: `internal/x.go`: 1 commits since the spec, none in the passages its Files entry names") {
			t.Errorf("missing finding: %s", body)
		}
	})
	t.Run("line log fails", func(t *testing.T) {
		brief, logs := filesChangedSpecCheckBrief(t, wrote, gitLog, clitest.Reply{Stderr: "fatal: file has only 1 lines", Exit: 128})
		if len(logs) != 2 {
			t.Fatalf("git log calls: %q", logs)
		}
		body := section(t, brief)
		if !strings.Contains(body, "- S10: `internal/x.go`: abc1234 S881: add a field") {
			t.Errorf("missing newest-five finding: %s", body)
		}
	})
	t.Run("no commits", func(t *testing.T) {
		brief, logs := filesChangedSpecCheckBrief(t, wrote, "")
		if strings.Contains(brief, "Files changed after the spec") {
			t.Error("no commits got a Files changed after the spec section")
		}
		if len(logs) != 1 {
			t.Errorf("git log calls without commits, want only the --name-only one: %q", logs)
		}
	})
}
