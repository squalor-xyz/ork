// SPDX-License-Identifier: GPL-3.0-or-later

package engine

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

// writeWrappedCountTree lays out the tree of TestWrappedCountWarnings (S1424).
// docs/a.md has the phrase on one line; docs/b.md and docs/c.md wrap it. quiet
// holds the files a walk must not warn about: a blank-line split, a non-.md
// file, dot-named files and folders, and a dangling symlink.
func writeWrappedCountTree(t *testing.T) string {
	t.Helper()
	tree := t.TempDir()
	files := map[string]string{
		"docs/a.md":          "# Title\n\nThe no _, capitals or spaces phrase is on one line.\n",
		"docs/b.md":          "# Title\n\nSome text.\nWords: no _, capitals\nor spaces here.\n",
		"docs/c.md":          "Intro.\nno _, capitals\nor spaces.\n",
		"quiet/blank.md":     "no _, capitals\n\nor spaces\n",
		"quiet/notes.txt":    "no _, capitals\nor spaces\n",
		"quiet/.dotted.md":   "no _, capitals\nor spaces\n",
		"quiet/.hidden/h.md": "Intro.\nno _, capitals\nor spaces.\n",
		"quiet/meta.md":      "Use (a+b)\nor c+d here.\n",
	}
	for name, body := range files {
		path := filepath.Join(tree, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Symlink(filepath.Join(tree, "missing.md"), filepath.Join(tree, "quiet", "broken.md")); err != nil {
		t.Fatal(err)
	}
	return tree
}

// TestWrappedCountWarnings: an rg count of a literal phrase misses a wrapped
// occurrence, so a Check entry that counts one warns once and names the files
// that wrap it. The cases that warn about nothing assert that nothing is
// warned (S1424).
func TestWrappedCountWarnings(t *testing.T) {
	stubCommandsOnPATH(t, "rg")
	tree := writeWrappedCountTree(t)
	outside := t.TempDir()
	if err := os.WriteFile(filepath.Join(outside, "out.md"), []byte("no _, capitals\nor spaces\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(outside, "out.md"), filepath.Join(tree, "quiet", "linked.md")); err != nil {
		t.Fatal(err)
	}
	wrapped := func(command string, files int, first string) []string {
		return []string{fmt.Sprintf(`Check entry %q: the phrase is wrapped across lines in %d .md file(s), first %s, so this count misses it there; match one word, or use rg -U with \s+ between the words.`, command, files, first)}
	}
	cases := []struct {
		name, command string
		files         int // 0 means no warning
		first         string
	}{
		{"directory", "rg -c 'no _, capitals or spaces' docs", 2, "docs/b.md:4"},
		{"no path", "rg -c 'no _, capitals or spaces'", 2, "docs/b.md:4"},
		{"-cF", "rg -cF 'no _, capitals or spaces' docs", 2, "docs/b.md:4"},
		{"--count", "rg --count 'no _, capitals or spaces' docs", 2, "docs/b.md:4"},
		{"--count-matches", "rg --count-matches 'no _, capitals or spaces' docs", 2, "docs/b.md:4"},
		{"DIR path", "rg -c 'no _, capitals or spaces' DIR", 2, "docs/b.md:4"},
		{"-e value", "rg -c -e 'no _, capitals or spaces' docs", 2, "docs/b.md:4"},
		{"--regexp value", "rg -c --regexp 'no _, capitals or spaces' docs", 2, "docs/b.md:4"},
		{"-A value is not the pattern", "rg -c -A 1 'no _, capitals or spaces' docs", 2, "docs/b.md:4"},
		{"-ci", "rg -ci 'NO _, CAPITALS OR SPACES' docs", 2, "docs/b.md:4"},
		{"--ignore-case", "rg -c --ignore-case 'NO _, CAPITALS OR SPACES' docs", 2, "docs/b.md:4"},
		{"-t md", "rg -c -t md 'no _, capitals or spaces' docs", 2, "docs/b.md:4"},
		{"NAME=value prefix", "GOFLAGS=-count=1 rg -c 'no _, capitals or spaces' docs", 2, "docs/b.md:4"},
		{"chain counts each file once", "rg -c 'no _, capitals or spaces' docs/c.md && rg -c 'no _, capitals or spaces' docs", 2, "docs/c.md:2"},
		{"one wrapped file", "rg -c 'no _, capitals or spaces' docs/c.md", 1, "docs/c.md:2"},
		{"literal dot", "rg -c 'no _, capitals or spaces.' docs", 1, "docs/c.md:2"},
		{"--hidden", "rg -c --hidden 'no _, capitals or spaces' quiet", 2, "quiet/.dotted.md:1"},
		{"-. hidden", "rg -c -. 'no _, capitals or spaces' quiet", 2, "quiet/.dotted.md:1"},
		{"-F literal metacharacters", "rg -cF '(a+b) or c+d' quiet", 1, "quiet/meta.md:1"},
		{"long value is not the pattern", "rg -c --after-context 1 'no _, capitals or spaces' docs", 2, "docs/b.md:4"},
		{"no count flag", "rg 'no _, capitals or spaces' docs", 0, ""},
		{"-U", "rg -c -U 'no _, capitals or spaces' docs", 0, ""},
		{"--multiline", "rg -c --multiline 'no _, capitals or spaces' docs", 0, ""},
		{"one-word pattern", "rg -c capitals docs", 0, ""},
		{"regular expression", "rg -c 'capitals|or spaces' docs", 0, ""},
		{"metacharacters without -F", "rg -c '(a+b) or c+d' quiet", 0, ""},
		{"pattern file", "rg -c -f list.txt 'no _, capitals or spaces' docs", 0, ""},
		{"unwrapped file only", "rg -c 'no _, capitals or spaces' docs/a.md", 0, ""},
		{"words split by a blank line", "rg -c 'no _, capitals or spaces' quiet/blank.md", 0, ""},
		{"walk skips non-md, hidden and symlinks", "rg -c 'no _, capitals or spaces' quiet", 0, ""},
		{"named non-md file", "rg -c 'no _, capitals or spaces' quiet/notes.txt", 0, ""},
		{"dangling symlink named", "rg -c 'no _, capitals or spaces' quiet/broken.md", 0, ""},
		{"named symlink to a file outside the folder", "rg -c 'no _, capitals or spaces' quiet/linked.md", 0, ""},
		{"-g include names the one file", "rg -c -g 'b.md' 'no _, capitals or spaces' docs", 1, "docs/b.md:4"},
		{"-g with a slash is not applied", "rg -c -g 'docs/c.md' 'no _, capitals or spaces' docs", 2, "docs/b.md:4"},
		{"-g with ** is not applied", "rg -c -g 'docs/**' 'no _, capitals or spaces' docs", 2, "docs/b.md:4"},
		{"-g with braces is not applied", "rg -c -g '*.{md,txt}' 'no _, capitals or spaces' docs", 2, "docs/b.md:4"},
		{"--ignore-file value is not the pattern", "rg -c --ignore-file .rgignore 'no _, capitals or spaces' docs", 2, "docs/b.md:4"},
		{"-g excludes the wrapped files", "rg -c -g '!b.md' -g '!c.md' 'no _, capitals or spaces' docs", 0, ""},
		{"--glob excludes the wrapped files", "rg -c --glob '!b.md' --glob '!c.md' 'no _, capitals or spaces' docs", 0, ""},
		{"-t go", "rg -c -t go 'no _, capitals or spaces' docs", 0, ""},
		{"path outside the tree", "rg -c 'no _, capitals or spaces' " + outside, 0, ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var want []string
			if tc.files > 0 {
				want = wrapped(tc.command, tc.files, tc.first)
			}
			if got := pathArgumentWarnings(t, tree, "", tc.command); !slices.Equal(got, want) {
				t.Fatalf("warnings %q, want %q", got, want)
			}
		})
	}
}
