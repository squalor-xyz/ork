// SPDX-License-Identifier: GPL-3.0-or-later

package engine

// S950 and S954 map Files anchors through later commits for spec-check and
// worker briefs. All history lookups are advisory.

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/squalor-xyz/ork/internal/clirun"
	"github.com/squalor-xyz/ork/internal/codemap"
)

type diffHunk struct{ oldStart, oldCount, newStart, newCount int }

var zeroContextHeader = regexp.MustCompile(`^@@ -([0-9]+)(?:,([0-9]+))? \+([0-9]+)(?:,([0-9]+))? @@`)
var anchorListMarker = regexp.MustCompile(`^\s*[-*+]\s+`)

func parseZeroContextHunks(diff string) []diffHunk {
	var out []diffHunk
	for _, line := range strings.Split(diff, "\n") {
		m := zeroContextHeader.FindStringSubmatch(line)
		if m == nil {
			continue
		}
		values := [4]int{}
		for i, s := range m[1:] {
			if s == "" {
				values[i] = 1
			} else {
				values[i], _ = strconv.Atoi(s)
			}
		}
		out = append(out, diffHunk{values[0], values[1], values[2], values[3]})
	}
	return out
}

func shiftRange(hunks []diffHunk, start, end int) (newStart, newEnd int, changed bool) {
	delta := 0
	for _, h := range hunks {
		if h.oldCount > 0 {
			last := h.oldStart + h.oldCount - 1
			if h.oldStart <= end && last >= start {
				return start, end, true
			}
			if last < start {
				delta += h.newCount - h.oldCount
			}
		} else {
			if start <= h.oldStart && h.oldStart < end {
				return start, end, true
			}
			if h.oldStart < start {
				delta += h.newCount
			}
		}
	}
	return start + delta, end + delta, false
}

type namedTargetFunc func(path, note string) []codemap.Target

type rangeTargetFunc func(path string, start, end int) []codemap.Target

func anchorDriftFindings(files string, diffs map[string]string, lookup namedTargetFunc, rangeLookup rangeTargetFunc) []string {
	var out []string
	for _, line := range strings.Split(files, "\n") {
		if !anchorListMarker.MatchString(line) {
			continue
		}
		// S1179: every anchor on a line is mapped, not only the first.
		spans := anchorSpan.FindAllStringSubmatchIndex(line, -1)
		for k, idx := range spans {
			m := make([]string, 4)
			for i := range m {
				if idx[2*i] >= 0 {
					m[i] = line[idx[2*i]:idx[2*i+1]]
				}
			}
			if diffs[m[1]] == "" {
				continue
			}
			start, _ := strconv.Atoi(m[2])
			end := start
			if m[3] != "" {
				end, _ = strconv.Atoi(m[3])
			}
			a, b, changed := shiftRange(parseZeroContextHunks(diffs[m[1]]), start, end)
			targetNote := ""
			var named []codemap.Target
			if lookup != nil && (changed || a != start) {
				noteEnd := len(line)
				if k+1 < len(spans) {
					noteEnd = spans[k+1][0]
				}
				note := line[idx[1]:noteEnd]
				// S1492 (proposed): a sentence for each target, in note order.
				named = lookup(m[1], note)
				for _, t := range named {
					if !changed && t.Start >= a && t.End <= b {
						continue
					}
					anchor := fmt.Sprintf("%s:%d", m[1], t.Start)
					if t.End != t.Start {
						anchor += fmt.Sprintf("-%d", t.End)
					}
					targetNote += fmt.Sprintf(" The bullet names %s `%s`, now at `%s`", t.Kind, t.Name, anchor)
					if !changed {
						targetNote += "; the moved range does not hold all of it"
					}
					targetNote += "."
				}
			}
			if changed {
				out = append(out, "- "+m[0]+": commits since the Files section was written changed lines in this range; read it again."+targetNote)
				continue
			}
			delta := a - start
			if delta == 0 {
				continue
			}
			if len(named) == 0 && rangeLookup != nil {
				if targets := rangeLookup(m[1], start, end); len(targets) > 0 {
					parts := make([]string, 0, 4)
					for _, t := range targets[:min(3, len(targets))] {
						anchor := fmt.Sprintf("%s:%d", m[1], t.Start)
						if t.End != t.Start {
							anchor += fmt.Sprintf("-%d", t.End)
						}
						parts = append(parts, fmt.Sprintf("%s `%s` at `%s`", t.Kind, t.Name, anchor))
					}
					if len(targets) > 3 {
						parts = append(parts, fmt.Sprintf("and %d more", len(targets)-3))
					}
					targetNote += fmt.Sprintf(" At the written range the checkout now has %s.", strings.Join(parts, ", "))
				}
			}
			direction := "down"
			if delta < 0 {
				direction = "up"
				delta = -delta
			}
			current := fmt.Sprintf("%s:%d", m[1], a)
			if m[3] != "" {
				current += fmt.Sprintf("-%d", b)
			}
			out = append(out, fmt.Sprintf("- %s is now `%s` (moved %s %d lines since the Files section was written).", m[0], current, direction, delta)+targetNote)
		}
	}
	return out
}

var headReflogEntry = regexp.MustCompile(`^([^\t]+)\tHEAD@\{([0-9]+)\}$`)

// anchorBase returns the commit the checkout's HEAD held at wrote, from its
// reflog, whose entry times say when a commit arrived, if root's HEAD contains
// it. A Files section written in a worktree can be newer than a landing on main
// that the worktree does not hold, and a diff from that commit would count its
// lines as removed. Then, and when the reflog does not reach back, it returns
// root's newest commit dated before wrote. It returns "" when neither lookup
// finds one.
func anchorBase(ctx context.Context, d Deps, root, checkout string, wrote time.Time) string {
	res, err := clirun.Run(ctx, clirun.Call{Bin: d.gitBin(), Args: []string{"-C", checkout, "log", "-g", "--date=unix", "--format=%H%x09%gd", "HEAD"}, Timeout: 30 * time.Second})
	if err == nil {
		// Newest first.
		for _, line := range strings.Split(string(res.Stdout), "\n") {
			m := headReflogEntry.FindStringSubmatch(line)
			if m == nil {
				continue
			}
			if at, err := strconv.ParseInt(m[2], 10, 64); err == nil && at <= wrote.Unix() {
				if _, err := clirun.Run(ctx, clirun.Call{Bin: d.gitBin(), Args: []string{"-C", root, "merge-base", "--is-ancestor", m[1], "HEAD"}, Timeout: 30 * time.Second}); err == nil {
					return m[1]
				}
				break
			}
		}
	}
	res, err = clirun.Run(ctx, clirun.Call{Bin: d.gitBin(), Args: []string{"-C", root, "rev-list", "-1", "--before=" + wrote.UTC().Format(time.RFC3339), "HEAD"}, Timeout: 30 * time.Second})
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(res.Stdout))
}

// fileAnchorDrift maps the Files anchors of slice id from the base anchorBase
// finds to root's HEAD. checkout is the main checkout. Commit dates alone cannot
// give the base: a slice commit is dated before it lands, so one dated before
// the Files write can reach the checkout after it.
func fileAnchorDrift(ctx context.Context, d Deps, root, checkout, id, files string) []string {
	paths := map[string]bool{}
	for _, line := range strings.Split(files, "\n") {
		if !anchorListMarker.MatchString(line) {
			continue
		}
		// S1179: every anchored path on the line, not only the first.
		for _, m := range anchorSpan.FindAllStringSubmatch(line, -1) {
			if !filepath.IsLocal(m[1]) {
				continue
			}
			if _, err := os.Stat(filepath.Join(root, m[1])); err == nil {
				paths[m[1]] = true
			}
		}
	}
	if len(paths) == 0 {
		return nil
	}
	wrote, found, err := d.Slicer.LastSectionWrite(ctx, root, id, "Files")
	if err != nil || !found {
		return nil
	}
	base := anchorBase(ctx, d, root, checkout, wrote)
	if base == "" {
		return nil
	}
	ordered := make([]string, 0, len(paths))
	for p := range paths {
		ordered = append(ordered, p)
	}
	slices.Sort(ordered)
	diffs := map[string]string{}
	for _, p := range ordered {
		res, err := clirun.Run(ctx, clirun.Call{Bin: d.gitBin(), Args: []string{"-C", root, "diff", "-U0", base, "HEAD", "--", p}, Timeout: 30 * time.Second})
		if err == nil {
			diffs[p] = string(res.Stdout)
		}
	}
	return anchorDriftFindings(files, diffs, func(path, note string) []codemap.Target {
		return codemap.NamedTargets(root, path, note)
	}, func(path string, start, end int) []codemap.Target {
		return codemap.RangeTargets(root, path, start, end)
	})
}

func fileAnchorDriftSection(findings map[string][]string) *BriefSection {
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
		for _, line := range findings[id] {
			b.WriteString("- " + id + ": " + strings.TrimPrefix(line, "- ") + "\n")
		}
	}
	b.WriteString("\nThese Files anchors were written before later commits on the base moved or changed their lines; the current range comes from git diff since the slice's Files section was last written. After the slice's `Ready`, write a `Finding:` line with the corrected anchor for each, so the spec is fixed before the implementer copies it. This list is advisory: a moved anchor alone does not make a slice not ready.")
	return &BriefSection{Title: "Files anchors moved after the spec", Body: b.String()}
}
