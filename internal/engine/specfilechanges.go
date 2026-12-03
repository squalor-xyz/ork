// SPDX-License-Identifier: GPL-3.0-or-later

package engine

// The spec-check brief's Files changed after the spec section (S894): per
// slice, each Files path that commits on the base changed after the spec's
// last write (slicer log edit or promote), with those commits. A spec that
// enumerates a struct's fields or line kinds can then be checked against a
// field a later slice added. The section is advisory, so a lookup failure
// (slicer log or git log) skips the slice instead of failing the check.

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/squalor-xyz/ork/internal/clirun"
)

// changedLogFormat is the git log format parseChangedLog reads.
const changedLogFormat = "--format=commit %h %s"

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

// filesChangedFindings is one line per path, in the order of paths, that
// names the path and its first three commits with subjects, and every later
// commit by its short hash (S941).
func filesChangedFindings(paths []string, byPath map[string][]string) []string {
	var out []string
	for _, p := range paths {
		labels := byPath[p]
		if len(labels) == 0 {
			continue
		}
		line := "- `" + p + "`: " + strings.Join(labels[:min(3, len(labels))], "; ")
		if len(labels) > 3 {
			var hashes []string
			for _, label := range labels[3:] {
				hash, _, _ := strings.Cut(label, " ")
				hashes = append(hashes, hash)
			}
			line += fmt.Sprintf("; and %d more: %s", len(labels)-3, strings.Join(hashes, ", "))
		}
		out = append(out, line)
	}
	return out
}

// filesChangedAfterSpec lists the Files paths of the slice in raw that
// commits changed after the spec's last write. Any lookup failure gives nil.
func filesChangedAfterSpec(ctx context.Context, d Deps, root, id string, raw []byte) []string {
	var paths []string
	for p := range checkFilesPaths(filesBodyFromSlice(string(raw))) {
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
		return nil
	}
	slices.Sort(paths)
	wrote, found, err := d.Slicer.LastSpecWrite(ctx, root, id)
	if err != nil || !found {
		return nil
	}
	args := []string{"-C", root, "log", "--since=" + wrote.UTC().Format(time.RFC3339), changedLogFormat, "--name-only", "--relative", "HEAD", "--"}
	res, err := clirun.Run(ctx, clirun.Call{Bin: d.gitBin(), Args: append(args, paths...), Timeout: 30 * time.Second})
	if err != nil {
		return nil
	}
	return filesChangedFindings(paths, parseChangedLog(string(res.Stdout)))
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
