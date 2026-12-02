// SPDX-License-Identifier: GPL-3.0-or-later

package engine

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"github.com/squalor-xyz/ork/internal/runrec"
)

// lineDeletion is a range of lines (1-based, inclusive) of a non-test Go file
// that an entry of the slice's Check says to delete (S697, adj 743).
type lineDeletion struct {
	path     string
	from, to int
}

// mutationIntro opens the Mutation entries of a test-only change's Base
// overlays section.
const mutationIntro = "Each `Mutation` command runs one package's tests with the lines the slice's Check says to delete removed from a product file that the slice did not change. To run one test, add `-run NAME` before the package, one test per command, and never join test names in one `-run` pattern. A command changes nothing in the tree."

var (
	deleteWord    = regexp.MustCompile(`(?i)\bdelet(e|es|ed|ing)\b`)
	deletedAnchor = regexp.MustCompile("([^\\s`'\"(),;:]+\\.go):(\\d+)(?:-(\\d+))?")
)

// checkLineDeletions reads the anchored non-test Go paths of the Check entries
// that say delete. An entry is a bullet with its indented continuation lines.
// A path counts with or without backticks, in order of appearance, once per
// path and range, up to baseOverlayLimit. A path that is not a plain relative
// `.go` path, a `_test.go` path or a range other than 1 <= from <= to is left
// out.
func checkLineDeletions(checkBody string) []lineDeletion {
	var out []lineDeletion
	seen := make(map[lineDeletion]bool)
	for _, entry := range checklistEntries(checkBody) {
		if !deleteWord.MatchString(entry) {
			continue
		}
		for _, m := range deletedAnchor.FindAllStringSubmatch(entry, -1) {
			p := strings.TrimPrefix(m[1], "./")
			if strings.HasSuffix(p, "_test.go") || !filepath.IsLocal(p) || hasParentElement(p) {
				continue
			}
			from, err := strconv.Atoi(m[2])
			if err != nil {
				continue
			}
			to := from
			if m[3] != "" {
				if to, err = strconv.Atoi(m[3]); err != nil {
					continue
				}
			}
			d := lineDeletion{path: p, from: from, to: to}
			if from < 1 || from > to || seen[d] {
				continue
			}
			seen[d] = true
			if out = append(out, d); len(out) == baseOverlayLimit {
				return out
			}
		}
	}
	return out
}

// hasParentElement reports whether a slash path has a ".." element.
func hasParentElement(p string) bool {
	for _, element := range strings.Split(p, "/") {
		if element == ".." {
			return true
		}
	}
	return false
}

// label is the path and range as the Check names them, without backticks.
func (d lineDeletion) label() string {
	if d.from == d.to {
		return fmt.Sprintf("%s:%d", d.path, d.from)
	}
	return fmt.Sprintf("%s:%d-%d", d.path, d.from, d.to)
}

// mutationEntries builds one entry per deletion (S697). For deletion n it
// writes tmpDir/mutation/n/PATH, a copy of the worktree file without the
// lines, and tmpDir/overlay-mutation-n.json mapping the worktree file to that
// copy. When go vet passes on the overlay, the entry holds the go test
// command; ork does not run the tests. A deletion ork cannot build, or one
// that does not vet, gives an entry with no command. The worktree is not
// written.
func (e *Engine) mutationEntries(ctx context.Context, rec runrec.Record, tmpDir string, deletions []lineDeletion) []string {
	entries := make([]string, 0, len(deletions))
	for i, d := range deletions {
		entries = append(entries, e.mutationEntry(ctx, rec, tmpDir, i+1, d))
	}
	return entries
}

func (e *Engine) mutationEntry(ctx context.Context, rec runrec.Record, tmpDir string, n int, d lineDeletion) string {
	label := "`" + d.label() + "`"
	incomplete := func(reason string) string {
		return "- Mutation: Check incomplete: the Check's mutation " + label + " could not be built (" + reason + "); trace it yourself."
	}
	source := filepath.Join(rec.Worktree, filepath.FromSlash(d.path))
	info, err := os.Lstat(source)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return incomplete("the file is not in the worktree")
		}
		return incomplete("the file could not be read")
	}
	if !info.Mode().IsRegular() {
		return incomplete("the path is not a regular file")
	}
	data, err := os.ReadFile(source)
	if err != nil {
		return incomplete("the file could not be read")
	}
	lines := strings.SplitAfter(string(data), "\n")
	if lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}
	if d.to > len(lines) {
		return incomplete(fmt.Sprintf("the file has %d lines", len(lines)))
	}
	first := strings.TrimSpace(lines[d.from-1])
	if runes := []rune(first); len(runes) > 80 {
		first = string(runes[:80])
	}
	first = strings.NewReplacer("`", "'", "|", "/").Replace(first)
	kept := append(append([]string{}, lines[:d.from-1]...), lines[d.to:]...)
	replacement := filepath.Join(tmpDir, "mutation", strconv.Itoa(n), filepath.FromSlash(d.path))
	overlayFile := filepath.Join(tmpDir, fmt.Sprintf("overlay-mutation-%d.json", n))
	if err := os.MkdirAll(filepath.Dir(replacement), 0o700); err != nil {
		return incomplete("the copy could not be written")
	}
	if err := os.WriteFile(replacement, []byte(strings.Join(kept, "")), 0o600); err != nil {
		return incomplete("the copy could not be written")
	}
	if err := writeOverlayJSON(overlayFile, map[string]string{source: replacement}); err != nil {
		return incomplete("the overlay could not be written")
	}
	if output, failed := e.overlayVetOutput(ctx, rec, overlayFile, packageArg(d.path)); failed {
		return "- Mutation: " + label + " does not build with those lines deleted: " + vetMessage(output) + ". Trace it yourself."
	}
	command := fmt.Sprintf("go -C %s test -overlay %s -count=1 %s", ShellWord(rec.Worktree), ShellWord(overlayFile), ShellWord(packageArg(d.path)))
	return "- Mutation: " + label + ", first deleted line `" + first + "`: `" + command + "`"
}
