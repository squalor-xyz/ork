// SPDX-License-Identifier: GPL-3.0-or-later

package engine

// The spec-check brief's Files changed after the spec section (S894): per
// slice, each Files path that commits on the base changed after the spec's
// last write (slicer log edit or promote), with those commits. A spec that
// enumerates a struct's fields or line kinds can then be checked against a
// field a later slice added. The section is advisory, so a lookup failure
// (slicer log or git log) skips the slice instead of failing the check.
//
// S1482 (proposed) caps the section. A path whose Files entry names a passage
// lists only the commits git log -L finds in it, any other path lists its
// newest few and a count of the rest, and long labels are cut. A failed
// git log -L call leaves its path to the second rule.

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/squalor-xyz/ork/internal/clirun"
	"github.com/squalor-xyz/ork/internal/codemap"
)

// changedLogFormat is the git log format parseChangedLog and changedLabels read.
const changedLogFormat = "--format=commit %h %s"

const (
	// changedNewest is how many commits a path with no named passage lists.
	changedNewest = 5
	// changedLabelMax is the most characters a commit label keeps.
	changedLabelMax = 80
)

// parseChangedLog reads the output of git log --format="commit %h %s"
// --name-only: each path maps to the labels of the commits that changed it,
// in log order (newest first).
func parseChangedLog(out string) map[string][]string {
	byPath := map[string][]string{}
	label := ""
	for _, line := range strings.Split(out, "\n") {
		if rest, ok := strings.CutPrefix(line, "commit "); ok {
			label = rest
			continue
		}
		path := strings.TrimSpace(line)
		if path == "" || label == "" {
			continue
		}
		byPath[path] = append(byPath[path], label)
	}
	return byPath
}

// changedLabels reads the labels of git log -s output in changedLogFormat, in
// log order. It is empty, not nil, when there are none (S1482, proposed).
func changedLabels(out string) []string {
	labels := []string{}
	for _, line := range strings.Split(out, "\n") {
		if label, ok := strings.CutPrefix(line, "commit "); ok {
			labels = append(labels, label)
		}
	}
	return labels
}

// filesPassages maps each path of paths to the line ranges that the Files
// bullets name for it (S1482, proposed). A path's note is the bullet's text
// from its backticked span to the next span that names one of paths. The ranges
// are the targets codemap.NamedTargets finds in the note (S1492, proposed),
// else the span's own line anchor. A path with neither has no entry.
func filesPassages(root, files string, paths []string) map[string][][2]int {
	out := map[string][][2]int{}
	for _, line := range strings.Split(files, "\n") {
		if !anchorListMarker.MatchString(line) {
			continue
		}
		type entry struct {
			path       string
			start, end int // the backticked span in line
		}
		var entries []entry
		for _, idx := range backticked.FindAllStringIndex(line, -1) {
			named := checkFilesPaths(line[idx[0]:idx[1]])
			for _, p := range paths {
				if named[p] {
					entries = append(entries, entry{p, idx[0], idx[1]})
				}
			}
		}
		for i, e := range entries {
			noteEnd := len(line)
			if i+1 < len(entries) {
				noteEnd = entries[i+1].start
			}
			var ranges [][2]int
			for _, t := range codemap.NamedTargets(root, e.path, line[e.end:noteEnd]) {
				ranges = append(ranges, [2]int{t.Start, t.End})
			}
			if m := anchorSpan.FindStringSubmatch(line[e.start:e.end]); len(ranges) == 0 && m != nil {
				start, _ := strconv.Atoi(m[2])
				end := start
				if m[3] != "" {
					end, _ = strconv.Atoi(m[3])
				}
				ranges = append(ranges, [2]int{start, end})
			}
			for _, r := range ranges {
				if !slices.Contains(out[e.path], r) {
					out[e.path] = append(out[e.path], r)
				}
			}
		}
	}
	return out
}

// shortChangedLabel cuts a commit label longer than changedLabelMax characters
// and ends the cut one with "..." (S1482, proposed).
func shortChangedLabel(label string) string {
	if r := []rune(label); len(r) > changedLabelMax {
		return string(r[:changedLabelMax-3]) + "..."
	}
	return label
}

func joinChangedLabels(labels []string) string {
	short := make([]string, len(labels))
	for i, label := range labels {
		short[i] = shortChangedLabel(label)
	}
	return strings.Join(short, "; ")
}

// filesChangedFindings is one line per path with commits in byPath, in the
// order of paths (S941, S1063). passages has a path whose Files entry names a
// passage, with the commits git log -L found there; its line lists those, or
// says none of byPath's commits is among them. Any other path lists its newest
// changedNewest commits and counts the older ones (S1482, proposed).
func filesChangedFindings(paths []string, byPath, passages map[string][]string) []string {
	var out []string
	for _, p := range paths {
		labels := byPath[p]
		if len(labels) == 0 {
			continue
		}
		line := "- `" + p + "`"
		touched, named := passages[p]
		switch {
		case !named:
			line += ": " + joinChangedLabels(labels[:min(len(labels), changedNewest)])
			if older := len(labels) - changedNewest; older > 0 {
				line += fmt.Sprintf("; and %d older commits since the spec, not listed", older)
			}
		case len(touched) > 0:
			line += " (commits in the passages its Files entry names): " + joinChangedLabels(touched)
		default:
			line += fmt.Sprintf(": %d commits since the spec, none in the passages its Files entry names", len(labels))
		}
		out = append(out, line)
	}
	return out
}

// filesChangedAfterSpec lists the Files paths of the slice in raw that
// commits changed after the spec's last write. For a path whose entry names a
// passage it also asks git log -L for the commits in it (S1482, proposed).
// It also returns the short hashes of those commits, each once, in path order
// (S1171, proposed). A slicer log or --name-only git log failure gives nil.
func filesChangedAfterSpec(ctx context.Context, d Deps, root, id string, raw []byte) ([]string, []string) {
	files := filesBodyFromSlice(string(raw))
	var paths []string
	for p := range checkFilesPaths(files) {
		if filepath.IsAbs(p) || strings.HasPrefix(p, "..") {
			continue
		}
		// A new file has no history.
		if _, err := os.Stat(filepath.Join(root, p)); err != nil {
			continue
		}
		paths = append(paths, p)
	}
	if len(paths) == 0 {
		return nil, nil
	}
	slices.Sort(paths)
	wrote, found, err := d.Slicer.LastSpecWrite(ctx, root, id)
	if err != nil || !found {
		return nil, nil
	}
	since := "--since=" + wrote.UTC().Format(time.RFC3339)
	args := []string{"-C", root, "log", since, changedLogFormat, "--name-only", "--relative", "HEAD", "--"}
	res, err := clirun.Run(ctx, clirun.Call{Bin: d.gitBin(), Args: append(args, paths...), Timeout: 30 * time.Second})
	if err != nil {
		return nil, nil
	}
	byPath := parseChangedLog(string(res.Stdout))
	ranges := filesPassages(root, files, paths)
	passages := map[string][]string{}
	for _, p := range paths {
		if len(ranges[p]) == 0 || len(byPath[p]) == 0 {
			continue
		}
		args := []string{"-C", root, "log", since, "-s", changedLogFormat}
		for _, r := range ranges[p] {
			args = append(args, "-L", fmt.Sprintf("%d,%d:%s", r[0], r[1], p))
		}
		res, err := clirun.Run(ctx, clirun.Call{Bin: d.gitBin(), Args: append(args, "HEAD"), Timeout: 30 * time.Second})
		if err != nil {
			continue
		}
		passages[p] = changedLabels(string(res.Stdout))
	}
	var commits []string
	for _, p := range paths {
		for _, label := range byPath[p] {
			hash, _, _ := strings.Cut(label, " ")
			if !slices.Contains(commits, hash) {
				commits = append(commits, hash)
			}
		}
	}
	return filesChangedFindings(paths, byPath, passages), commits
}

// filesChangedSection is the advisory brief section, or nil when no slice
// has a line.
func filesChangedSection(findings map[string][]string) *BriefSection {
	var ids []string
	for id, list := range findings {
		if len(list) > 0 {
			ids = append(ids, id)
		}
	}
	if len(ids) == 0 {
		return nil
	}
	slices.Sort(ids)
	var b strings.Builder
	for _, id := range ids {
		for _, finding := range findings[id] {
			b.WriteString("- " + id + ": " + strings.TrimPrefix(finding, "- ") + "\n")
		}
	}
	b.WriteString("\nThese Files paths changed on the base after the slice's spec was last written (slicer log, edit or promote). For each, read the listed commit's change to the path and compare it with the slice's Implement and Failing tests: a field, case, line kind or function the change added or renamed that a step lists or enumerates without it is a finding for that slice; name the fix in the slice's section of your report. This list is advisory: a change alone does not make a slice not ready.")
	return &BriefSection{Title: "Files changed after the spec", Body: b.String()}
}
