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

// reportedMutation is one `Mutation:` line of an implementer (or lead) report
// that deletes lines From-To (1-based, inclusive) of a product Go file, with
// the test that went red (S949, adj 904, `report.mutation-lines`).
type reportedMutation struct {
	Test     string
	Path     string
	From, To int
}

// implementerMutationIntro opens the Implementer mutation entries of a
// test-only change's Base overlays section (S949, adj 904).
const implementerMutationIntro = "Each Implementer mutation line reruns a mutation from the implementer's mutation table: the package's named test with those lines deleted from the product file. ork wrote the copy and the overlay under your temp directory and ran go vet on it, not the test. A command changes nothing in the tree."

// implementerMutationUnparsedIntro introduces the Mutation lines ork could not
// turn into a command (S949).
const implementerMutationUnparsedIntro = "ork could not build a command for these mutation lines (the shape is `Mutation: TEST | PATH:N-M deleted | red`). Read them as written:"

var (
	// reportedMutationLine matches the start of a Mutation line, after the
	// optional list marker that timedEventLine allows. Group 1 is the rest.
	reportedMutationLine = regexp.MustCompile(`^(?:(?:[-*+]|\d+[.)])[ \t]+)?Mutation:(.*)$`)
	reportedDeletion     = regexp.MustCompile(`^(\S+\.go):(\d+)(?:-(\d+))? deleted$`)
)

// parseReportedMutations reads the Mutation lines of a report, in report order
// (S949, adj 904). A line `Mutation: TEST | PATH:N-M deleted | red` (or
// `PATH:N`), with a plain relative non-test `.go` path and 1 <= N <= M, gives a
// mutation; an exact duplicate is dropped and at most baseOverlayLimit are
// kept. Any other line that starts with `Mutation:` is returned trimmed in
// unparsed.
func parseReportedMutations(report string) (muts []reportedMutation, unparsed []string) {
	seen := make(map[reportedMutation]bool)
	for _, line := range strings.Split(report, "\n") {
		line = strings.TrimSuffix(line, "\r")
		m := reportedMutationLine.FindStringSubmatch(line)
		if m == nil {
			continue
		}
		mut, ok := parseReportedMutationFields(m[1])
		if !ok {
			unparsed = append(unparsed, strings.TrimSpace(line))
			continue
		}
		if seen[mut] || len(muts) == baseOverlayLimit {
			continue
		}
		seen[mut] = true
		muts = append(muts, mut)
	}
	return muts, unparsed
}

func parseReportedMutationFields(rest string) (reportedMutation, bool) {
	parts := strings.Split(rest, "|")
	if len(parts) != 3 || strings.TrimSpace(parts[2]) != "red" {
		return reportedMutation{}, false
	}
	test := strings.TrimSpace(parts[0])
	if test == "" || strings.ContainsAny(test, " \t") {
		return reportedMutation{}, false
	}
	m := reportedDeletion.FindStringSubmatch(strings.TrimSpace(parts[1]))
	if m == nil {
		return reportedMutation{}, false
	}
	p := strings.TrimPrefix(m[1], "./")
	if strings.HasSuffix(p, "_test.go") || !filepath.IsLocal(p) || hasParentElement(p) {
		return reportedMutation{}, false
	}
	from, err := strconv.Atoi(m[2])
	if err != nil {
		return reportedMutation{}, false
	}
	to := from
	if m[3] != "" {
		if to, err = strconv.Atoi(m[3]); err != nil {
			return reportedMutation{}, false
		}
	}
	if from < 1 || from > to {
		return reportedMutation{}, false
	}
	return reportedMutation{Test: test, Path: p, From: from, To: to}, true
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
	first, overlayFile, problem := e.buildMutationOverlay(ctx, rec, tmpDir, n, d)
	switch {
	case problem != "" && overlayFile != "":
		return "- Mutation: " + label + " " + problem + ". Trace it yourself."
	case problem != "":
		return "- Mutation: Check incomplete: the Check's mutation " + label + " could not be built (" + problem + "); trace it yourself."
	}
	command := fmt.Sprintf("go -C %s test -overlay %s -count=1 %s", ShellWord(rec.Worktree), ShellWord(overlayFile), ShellWord(packageArg(d.path)))
	return "- Mutation: " + label + ", first deleted line `" + first + "`: `" + command + "`"
}

// buildMutationOverlay writes deletion n's copy under tmpDir/mutation/n and the
// overlay tmpDir/overlay-mutation-n.json, then runs go vet on the overlay (S697,
// split out in S949). It returns the first deleted line and the overlay file.
// When the copy or overlay cannot be built, problem holds the reason and
// overlayFile is empty; when go vet fails on the overlay, problem is `does not
// build with those lines deleted: VET` and overlayFile is set. The worktree is
// not written.
func (e *Engine) buildMutationOverlay(ctx context.Context, rec runrec.Record, tmpDir string, n int, d lineDeletion) (first, overlayFile, problem string) {
	source := filepath.Join(rec.Worktree, filepath.FromSlash(d.path))
	info, err := os.Lstat(source)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return "", "", "the file is not in the worktree"
		}
		return "", "", "the file could not be read"
	}
	if !info.Mode().IsRegular() {
		return "", "", "the path is not a regular file"
	}
	data, err := os.ReadFile(source)
	if err != nil {
		return "", "", "the file could not be read"
	}
	lines := strings.SplitAfter(string(data), "\n")
	if lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}
	if d.to > len(lines) {
		return "", "", fmt.Sprintf("the file has %d lines", len(lines))
	}
	first = strings.TrimSpace(lines[d.from-1])
	if runes := []rune(first); len(runes) > 80 {
		first = string(runes[:80])
	}
	first = strings.NewReplacer("`", "'", "|", "/").Replace(first)
	kept := append(append([]string{}, lines[:d.from-1]...), lines[d.to:]...)
	replacement := filepath.Join(tmpDir, "mutation", strconv.Itoa(n), filepath.FromSlash(d.path))
	overlay := filepath.Join(tmpDir, fmt.Sprintf("overlay-mutation-%d.json", n))
	if err := os.MkdirAll(filepath.Dir(replacement), 0o700); err != nil {
		return "", "", "the copy could not be written"
	}
	if err := os.WriteFile(replacement, []byte(strings.Join(kept, "")), 0o600); err != nil {
		return "", "", "the copy could not be written"
	}
	if err := writeOverlayJSON(overlay, map[string]string{overlayKey(rec.Worktree, d.path): replacement}); err != nil {
		return "", "", "the overlay could not be written"
	}
	if output, failed := e.overlayVetOutput(ctx, rec, overlay, packageArg(d.path)); failed {
		return first, overlay, "does not build with those lines deleted: " + vetMessage(output)
	}
	return first, overlay, ""
}

// implementerMutationEntries builds one entry per mutation the implementer's
// (or lead's) mutation table names, numbered from start so the overlays follow
// the Check's own (S949, adj 904). Each is built and vetted as a Check
// mutation is, and the command runs the named test only. ork does not run it.
func (e *Engine) implementerMutationEntries(ctx context.Context, rec runrec.Record, tmpDir string, start int, muts []reportedMutation) []string {
	entries := make([]string, 0, len(muts))
	for i, m := range muts {
		d := lineDeletion{path: m.Path, from: m.From, to: m.To}
		head := "- Implementer mutation `" + m.Test + "`"
		label := "`" + d.label() + "`"
		first, overlayFile, problem := e.buildMutationOverlay(ctx, rec, tmpDir, start+i, d)
		if problem != "" {
			entries = append(entries, head+": "+label+" "+problem+"; trace it yourself.")
			continue
		}
		command := fmt.Sprintf("go -C %s test -overlay %s -count=1 -run %s %s", ShellWord(rec.Worktree), ShellWord(overlayFile), ShellWord(m.Test), ShellWord(packageArg(d.path)))
		entries = append(entries, head+", "+label+", first deleted line `"+first+"`: `"+command+"`")
	}
	return entries
}
