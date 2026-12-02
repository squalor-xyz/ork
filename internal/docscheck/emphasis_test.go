// SPDX-License-Identifier: GPL-3.0-or-later

package docscheck

import (
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

// parseAddedLines keeps Markdown additions and replacements, excluding deletions.
func parseAddedLines(diff string) []insertion {
	header := regexp.MustCompile(`^@@ -[0-9]+(?:,[0-9]+)? \+([0-9]+)(?:,([0-9]+))? @@`)
	var result []insertion
	var path string
	for _, line := range strings.Split(diff, "\n") {
		if strings.HasPrefix(line, "+++ ") {
			path = strings.TrimPrefix(line, "+++ b/")
			if !strings.HasPrefix(line, "+++ b/") || !strings.HasSuffix(path, ".md") {
				path = ""
			}
			continue
		}
		match := header.FindStringSubmatch(line)
		if path == "" || match == nil {
			continue
		}
		first, err := strconv.Atoi(match[1])
		if err != nil {
			continue
		}
		count := 1
		if match[2] != "" {
			count, err = strconv.Atoi(match[2])
			if err != nil {
				continue
			}
		}
		if count > 0 {
			result = append(result, insertion{path, first, first + count - 1})
		}
	}
	return result
}

var emphasisMarker = regexp.MustCompile(`(^|[\s(])\*[A-Za-z][^*]*[^\s*]\*($|[\s).,:;])`)

// checkFencedEmphasis checks changed lines only. Emphasis in prose, indented
// blocks and fence delimiters is excluded; glob asterisks are not markers.
func checkFencedEmphasis(lines []string, ins insertion) error {
	ids := codeBlocks(lines)
	first := make(map[int]int)
	for i, id := range ids {
		if _, ok := first[id]; !ok {
			first[id] = i
		}
	}
	for n := ins.first; n <= ins.last; n++ {
		id := ids[n-1]
		if id == 0 {
			continue
		}
		if char, _ := fenceRun(lines[first[id]]); char == 0 {
			continue
		}
		if char, _ := fenceRun(lines[n-1]); char != 0 {
			continue
		}
		if emphasisMarker.MatchString(lines[n-1]) {
			return fmt.Errorf("%s:%d: emphasis markers inside a fenced code block render literally; remove the asterisks", ins.path, n)
		}
	}
	return nil
}

func docEmphasisErrors(root string) (errs []error, skip string) {
	diff, errs, skip := docsDiff(root)
	if skip != "" || len(errs) != 0 {
		return errs, skip
	}
	for _, ins := range parseAddedLines(diff) {
		data, err := os.ReadFile(filepath.Join(root, ins.path))
		if err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", ins.path, err))
			continue
		}
		lines := strings.Split(strings.TrimSuffix(string(data), "\n"), "\n")
		if err := checkFencedEmphasis(lines, ins); err != nil {
			errs = append(errs, err)
		}
	}
	return errs, ""
}

func TestParseAddedLinesKeepsModifiedHunks(t *testing.T) {
	diff := "+++ b/docs/a.md\n@@ -5,0 +6,2 @@\n+a\n+b\n@@ -12 +13 @@\n-old\n+new\n@@ -20,2 +19,0 @@\n-a\n-b\n+++ b/docs/a.txt\n@@ -0,0 +1 @@\n+ignored\n+++ /dev/null\n@@ -0,0 +1 @@\n+ignored\n"
	want := []insertion{{"docs/a.md", 6, 7}, {"docs/a.md", 13, 13}}
	if got := parseAddedLines(diff); !reflect.DeepEqual(got, want) {
		t.Fatalf("added lines = %#v; want %#v", got, want)
	}
}

func TestFencedEmphasisIsFlagged(t *testing.T) {
	for _, fence := range []string{"```", "~~~", "```sh", "  ```"} {
		for _, marker := range []string{"*Proposed (S764)*", "usage: ork run *new* ID"} {
			t.Run(fence+"/"+marker, func(t *testing.T) {
				lines := []string{"intro", "", fence, "command", marker, "*later*", "```"}
				err := checkFencedEmphasis(lines, insertion{"docs/a.md", 4, 6})
				want := "docs/a.md:5: emphasis markers inside a fenced code block render literally; remove the asterisks"
				if err == nil || err.Error() != want {
					t.Fatalf("error = %v; want %q", err, want)
				}
			})
		}
	}
}

func TestFencedEmphasisIgnoresProseAndGlobs(t *testing.T) {
	for _, tt := range []struct {
		name        string
		lines       []string
		first, last int
	}{
		{"prose", []string{"*Proposed (S764)*"}, 1, 1},
		{"indented", []string{"", "    *Proposed (S764)*"}, 2, 2},
		{"globs", []string{"```", "ls *.go *.md", "```"}, 2, 2},
		{"testGlob", []string{"```", "*_test.go", "```"}, 2, 2},
		{"multiply", []string{"```", "a * b", "```"}, 2, 2},
		{"single", []string{"```", "*", "```"}, 2, 2},
		{"open", []string{"```sh *Proposed*", "command", "```"}, 1, 1},
		{"close", []string{"```", "command", "``` *Proposed*", "```"}, 3, 3},
		{"unchanged", []string{"```", "*Proposed*", "command", "```"}, 3, 3},
	} {
		t.Run(tt.name, func(t *testing.T) {
			if err := checkFencedEmphasis(tt.lines, insertion{"docs/a.md", tt.first, tt.last}); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestDocEmphasisCheckFlagsAFencedLineInAGitRepo(t *testing.T) {
	root := t.TempDir()
	blanklineGit(t, root, "init", "-b", "main")
	if err := os.Mkdir(filepath.Join(root, "docs"), 0700); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(root, "docs", "a.md")
	write := func(text string) {
		t.Helper()
		if err := os.WriteFile(path, []byte(text), 0600); err != nil {
			t.Fatal(err)
		}
	}
	write("intro\n\n```\ncommand\n```\n")
	blanklineGit(t, root, "add", "docs/a.md")
	blanklineGit(t, root, "commit", "-m", "base")
	for _, tt := range []struct{ name, text, want string }{
		{"modified", "intro\n\n```\ncommand *Proposed*\n```\n", "docs/a.md:4: emphasis markers inside a fenced code block render literally; remove the asterisks"},
		{"inserted", "intro\n\n```\ncommand\n*Proposed*\n```\n", "docs/a.md:5: emphasis markers inside a fenced code block render literally; remove the asterisks"},
		{"prose", "intro *Proposed*\n\n```\ncommand\n```\n", ""},
		{"plain", "intro\n\n```\ncommand new\n```\n", ""},
	} {
		t.Run(tt.name, func(t *testing.T) {
			write(tt.text)
			errs, skip := docEmphasisErrors(root)
			if skip != "" {
				t.Fatalf("unexpected skip: %s", skip)
			}
			if tt.want == "" {
				if len(errs) != 0 {
					t.Fatalf("errors = %v; want none", errs)
				}
			} else if len(errs) != 1 || errs[0].Error() != tt.want {
				t.Fatalf("errors = %v; want %q", errs, tt.want)
			}
		})
	}
}

func TestDocsAddedLinesKeepEmphasisOutOfFences(t *testing.T) {
	errs, skip := docEmphasisErrors(filepath.Join("..", ".."))
	if skip != "" {
		t.Skip(skip)
	}
	for _, err := range errs {
		t.Error(err)
	}
}
