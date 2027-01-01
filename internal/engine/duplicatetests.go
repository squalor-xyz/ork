// SPDX-License-Identifier: GPL-3.0-or-later

package engine

import (
	"context"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/squalor-xyz/ork/internal/runrec"
)

// reportedRedMutationsByTest reads every `Mutation:` line ending in red from a
// report, keyed by top-level test name (the part before the first `/`), in
// first-appearance order per test. A line deletion accepted by
// parseReportedMutationFields is keyed by lineDeletion.label; any other
// three-part line ending in red is keyed by its trimmed middle text. The
// baseOverlayLimit cap of parseReportedMutations does not apply here.
func reportedRedMutationsByTest(report string) map[string][]string {
	out := make(map[string][]string)
	seen := make(map[string]map[string]bool)
	for _, line := range strings.Split(report, "\n") {
		line = strings.TrimSuffix(line, "\r")
		m := reportedMutationLine.FindStringSubmatch(line)
		if m == nil {
			continue
		}
		parts := strings.Split(m[1], "|")
		if len(parts) != 3 || strings.TrimSpace(parts[2]) != "red" {
			continue
		}
		test := strings.TrimSpace(parts[0])
		if test == "" || strings.ContainsAny(test, " \t") {
			continue
		}
		var key string
		if mut, ok := parseReportedMutationFields(m[1]); ok {
			key = lineDeletion{path: mut.Path, ranges: mut.Ranges}.label()
		} else {
			key = strings.TrimSpace(parts[1])
			if key == "" {
				continue
			}
		}
		name := test
		if i := strings.Index(name, "/"); i >= 0 {
			name = name[:i]
		}
		if seen[name] == nil {
			seen[name] = make(map[string]bool)
		}
		if !seen[name][key] {
			seen[name][key] = true
			out[name] = append(out[name], key)
		}
	}
	return out
}

type addedTest struct {
	name string
	file string
}

type duplicateCandidate struct {
	test, cover addedTest
	shared      []string
}

// duplicateTestSection flags a new test whose every red mutation in the
// implementer's mutation table also reddens another new test of the slice
// (S1905, adj 1116, adj 1617). It is advisory: ork did not run the tests or
// check that the table is complete.
func (e *Engine) duplicateTestSection(ctx context.Context, rec runrec.Record, change branchChangeResult) *BriefSection {
	if change.Err != nil {
		return nil
	}
	byTest := reportedRedMutationsByTest(e.mutationReport(rec))
	withRed := 0
	for _, muts := range byTest {
		if len(muts) > 0 {
			withRed++
		}
	}
	if withRed < 2 {
		return nil
	}
	var added []addedTest
	byName := make(map[string]int) // name -> count of files adding it
	for _, f := range change.Paths {
		if !strings.HasSuffix(f, "_test.go") || !filepath.IsLocal(f) || baseOverlayTrackingPath(f) {
			continue
		}
		base, err := e.gitRead(ctx, rec.Worktree, "show", change.MergeBase+":"+f)
		if err != nil && !notInBase(err) {
			continue
		}
		for _, name := range addedTestNames(rec.Worktree, f, base, err == nil) {
			added = append(added, addedTest{name: name, file: f})
			byName[name]++
		}
	}
	// A test added in more than one file is ambiguous; leave it out.
	kept := added[:0]
	for _, t := range added {
		if byName[t.name] == 1 {
			kept = append(kept, t)
		}
	}
	added = kept
	var cands []duplicateCandidate
	for i, t := range added {
		muts := byTest[t.name]
		if len(muts) == 0 {
			continue
		}
		for j, u := range added {
			if j == i {
				continue
			}
			umuts := byTest[u.name]
			if len(umuts) == 0 || !mutationSubset(muts, umuts) {
				continue
			}
			if len(umuts) > len(muts) || j < i {
				cands = append(cands, duplicateCandidate{test: t, cover: u, shared: mutationIntersection(muts, umuts)})
				break
			}
		}
	}
	if len(cands) == 0 {
		return nil
	}
	var b strings.Builder
	b.WriteString("In the implementer's mutation table, no listed mutation is caught only by the named test. ork did not run the tests or check that the table is complete. This section is advisory. Read both tests, and report a `[fix]` to drop or merge one only when it repeats the other (adj 1116).\n")
	shown := cands
	leftOut := 0
	if len(shown) > baseOverlayLimit {
		leftOut = len(shown) - baseOverlayLimit
		shown = shown[:baseOverlayLimit]
	}
	for _, c := range shown {
		b.WriteString("\n- `" + c.test.name + "` in `" + c.test.file + "`, covered by `" + c.cover.name + "` in `" + c.cover.file + "`: shared mutations: " + strings.Join(c.shared, ", ") + ".")
	}
	if leftOut > 0 {
		b.WriteString("\n\nLeft out: " + strconv.Itoa(leftOut) + " more candidate" + plural(leftOut) + ".")
	}
	return &BriefSection{Title: "Possible duplicate tests", Body: strings.TrimRight(b.String(), "\n")}
}

func mutationSubset(sub, sup []string) bool {
	set := make(map[string]bool, len(sup))
	for _, s := range sup {
		set[s] = true
	}
	for _, s := range sub {
		if !set[s] {
			return false
		}
	}
	return true
}

func mutationIntersection(a, b []string) []string {
	set := make(map[string]bool, len(b))
	for _, s := range b {
		set[s] = true
	}
	var out []string
	for _, s := range a {
		if set[s] {
			out = append(out, s)
		}
	}
	return out
}

func plural(n int) string {
	if n == 1 {
		return ""
	}
	return "s"
}
