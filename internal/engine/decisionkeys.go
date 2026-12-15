// SPDX-License-Identifier: GPL-3.0-or-later

package engine

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/squalor-xyz/ork/internal/adjcli"
	"github.com/squalor-xyz/ork/internal/runrec"
	"github.com/squalor-xyz/ork/internal/slicercli"
)

var decisionCitation = regexp.MustCompile("(?i)\\b(?:owner\\s+[0-9]{4}-[0-9]{2}-[0-9]{2}|adj(?:\\s+[0-9]+)?)\\b\\s*[:,]?\\s*[`\\[(]?(?-i:([a-z][a-z0-9_-]*(?:\\.[a-z][a-z0-9_-]*)+))\\b")
var specOpenWord = regexp.MustCompile(`(?i)\b(?:open|undecided|not\s+decided)\b`)

type decisionKeyResult struct {
	state  string
	record *adjcli.Record
	err    error
}

// Each role round shares a cache between the two advisory sections. It also
// retains failed checks so unavailable evidence is not repeatedly requested.
func (e *Engine) decisionKeyChecker(ctx context.Context) func(string) decisionKeyResult {
	cache := map[string]decisionKeyResult{}
	return func(key string) decisionKeyResult {
		if !e.proj.Adj {
			return decisionKeyResult{}
		}
		if r, ok := cache[key]; ok {
			return r
		}
		state, record, err := e.d.Adj.CheckRecord(ctx, e.wr, e.AdjRoot(), key)
		r := decisionKeyResult{state, record, err}
		cache[key] = r
		return r
	}
}

// Go test files hold citation-shaped fixtures, not owner-decision citations
// (S652, narrows review.decision-key-citation).
func skipDecisionKeyPath(path string) bool {
	if strings.HasSuffix(path, "_test.go") {
		return true
	}
	for _, prefix := range []string{".slicer/", "decisions/", "landed-changed/"} {
		if strings.HasPrefix(path, prefix) {
			return true
		}
	}
	return false
}

// decisionLine is one scanned line and the path it comes from.
type decisionLine struct{ path, text string }

// decisionDiffLines keeps hunk additions and the paths with new-side headers.
// Header state matters: an added source line itself may start with "+++".
func decisionDiffLines(diff string) ([]decisionLine, map[string]bool) {
	var lines []decisionLine
	paths := map[string]bool{}
	path := ""
	hunk := false
	for _, line := range strings.Split(diff, "\n") {
		switch {
		case strings.HasPrefix(line, "diff --git "):
			path = ""
			hunk = false
		case !hunk && strings.HasPrefix(line, "+++ "):
			path = strings.TrimPrefix(line, "+++ ")
			if strings.HasPrefix(path, "\"") {
				if p, err := strconv.Unquote(path); err == nil {
					path = p
				}
			}
			path = strings.TrimPrefix(path, "b/")
			paths[path] = true
		case strings.HasPrefix(line, "@@"):
			hunk = true
		case hunk && path != "" && !skipDecisionKeyPath(path) && strings.HasPrefix(line, "+"):
			lines = append(lines, decisionLine{path, line[1:]})
		}
	}
	return lines, paths
}

func citedDecisionKeys(lines []decisionLine) []string {
	var keys []string
	for _, line := range lines {
		for _, m := range decisionCitation.FindAllStringSubmatch(line.text, -1) {
			keys = append(keys, m[1])
		}
	}
	slices.Sort(keys)
	return slices.Compact(keys)
}

const decisionKeysOlderBinaryNote = "Note: an ork binary older than this slice's code made this list. If the slice changes how this check works, a key listed here may be one the slice's own code would skip. The files after each key show where it is cited."

// decisionCitationPaths maps each cited key to the sorted, unique paths of the
// lines that cite it (S657).
func decisionCitationPaths(lines []decisionLine) map[string][]string {
	out := map[string][]string{}
	for _, line := range lines {
		for _, m := range decisionCitation.FindAllStringSubmatch(line.text, -1) {
			out[m[1]] = append(out[m[1]], line.path)
		}
	}
	for key, paths := range out {
		slices.Sort(paths)
		out[key] = slices.Compact(paths)
	}
	return out
}

func diffCitedKeys(diff string) []string {
	lines, _ := decisionDiffLines(diff)
	return citedDecisionKeys(lines)
}

func specOpenLines(text string) []string {
	var keys []string
	for _, line := range strings.Split(text, "\n") {
		if !specOpenWord.MatchString(decisionPathKey.ReplaceAllString(line, "")) {
			continue
		}
		for _, m := range pathKeyMatches(line) {
			keys = append(keys, m[1])
		}
	}
	slices.Sort(keys)
	return slices.Compact(keys)
}

var (
	untilWord   = regexp.MustCompile(`(?i)\buntil\b`)
	decidedWord = regexp.MustCompile(`(?i)\b(?:decided|decision)\b`)
)

// proposedUntilLine is one Implement line that says to keep a change proposed
// until an adj key is decided. Keys are the line's bracketed or backticked
// keys, sorted and unique (S735, review.spec-open-key).
type proposedUntilLine struct {
	text string
	keys []string
}

// proposedUntilDecidedLines scans one Implement section body. A line matches
// when proposed, until, and decided or decision are words outside any cited
// key, and the original line cites a bracketed or backticked key.
func proposedUntilDecidedLines(body string) []proposedUntilLine {
	var out []proposedUntilLine
	for _, line := range strings.Split(body, "\n") {
		stripped := withoutCitedKeys(line)
		if !proposedWord.MatchString(stripped) || !untilWord.MatchString(stripped) || !decidedWord.MatchString(stripped) {
			continue
		}
		var keys []string
		for _, m := range pathKeyMatches(line) {
			keys = append(keys, m[1])
		}
		if len(keys) == 0 {
			continue
		}
		slices.Sort(keys)
		out = append(out, proposedUntilLine{text: strings.TrimSpace(line), keys: slices.Compact(keys)})
	}
	return out
}

// ImplementBody is the Implement section of a slicer show document.
func ImplementBody(raw string) string {
	return sliceChecklistSections(raw)["Implement"]
}

// ProposedUntilDecidedFindings reports each Implement line that says to keep a
// change proposed until an adj key is decided, when check reports that key
// decided with a record id. Open, closed, not found, a decided result with no
// id, and an error add nothing. Each distinct key is checked once (S735).
func ProposedUntilDecidedFindings(body string, check func(string) (string, int, error)) []string {
	type answer struct {
		state string
		id    int
		err   error
	}
	seen := map[string]answer{}
	var out []string
	for _, line := range proposedUntilDecidedLines(body) {
		for _, key := range line.keys {
			res, ok := seen[key]
			if !ok {
				res.state, res.id, res.err = check(key)
				seen[key] = res
			}
			if res.err != nil || res.state != "decided" || res.id <= 0 {
				continue
			}
			out = append(out, fmt.Sprintf("Implement step says to mark a change proposed until %s is decided, but adj check reports it decided (adj %d): %s", key, res.id, line.text))
		}
	}
	return out
}

func decisionKeysSection(title string, hits, unavailable []string) *BriefSection {
	if len(hits) == 0 && len(unavailable) == 0 {
		return nil
	}
	body := strings.Join(hits, "\n")
	for _, item := range unavailable {
		if body != "" {
			body += "\n\n"
		}
		body += "Check incomplete: " + item + "."
	}
	body += "\n\nThis check is advisory and does not block the run."
	return &BriefSection{Title: title, Body: body}
}

// readDecisionKeyFile bounds reads even when a file grows after Stat. Lstat
// excludes symlinks and special files before opening them.
func readDecisionKeyFile(path string) (string, error) {
	const limit = 1 << 20
	info, err := os.Lstat(path)
	if err != nil {
		return "", err
	}
	if !info.Mode().IsRegular() || info.Size() > limit {
		return "", nil
	}
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, limit+1))
	if err != nil {
		return "", err
	}
	if len(data) > limit || strings.ContainsRune(string(data), 0) {
		return "", nil
	}
	return string(data), nil
}

// branchDecisionLines gathers the lines the branch-diff advisory sections scan:
// the added diff lines, plus the full lines of changed paths that have no diff
// header (untracked files). It also returns the unavailable notices. A failed
// branch or diff read gives the single notice and no lines.
func (e *Engine) branchDecisionLines(ctx context.Context, rec runrec.Record, change branchChangeResult) ([]decisionLine, []string) {
	unreadable := []string{"the branch diff against the base could not be read"}
	if change.Err != nil || change.MergeBase == "" {
		return nil, unreadable
	}
	diff, err := e.gitRead(ctx, rec.Worktree, "diff", "--no-color", "--no-ext-diff", "--no-renames", "--unified=0", change.MergeBase)
	if err != nil {
		return nil, unreadable
	}
	lines, paths := decisionDiffLines(diff)
	var unavailable []string
	for _, path := range change.Paths {
		if paths[path] || skipDecisionKeyPath(path) {
			continue
		}
		if !filepath.IsLocal(path) {
			unavailable = append(unavailable, path+" could not be read")
			continue
		}
		src, err := readDecisionKeyFile(filepath.Join(rec.Worktree, filepath.FromSlash(path)))
		if errors.Is(err, fs.ErrNotExist) {
			// Deleted or renamed away: its added lines, if any, are already in the diff.
			continue
		}
		if err != nil {
			unavailable = append(unavailable, path+" could not be read")
			continue
		}
		for _, text := range strings.Split(src, "\n") {
			lines = append(lines, decisionLine{path, text})
		}
	}
	return lines, unavailable
}

func (e *Engine) unfoundDecisionKeysSection(ctx context.Context, lines []decisionLine, unavailable []string, check func(string) decisionKeyResult) *BriefSection {
	if !e.proj.Adj {
		return nil
	}
	const title = "Decision keys not found"
	cited := decisionCitationPaths(lines)
	behind, behindKnown := false, false
	var hits []string
	for _, key := range citedDecisionKeys(lines) {
		r := check(key)
		if r.err != nil {
			unavailable = append(unavailable, "adj check "+key+" could not be read")
		} else if r.state == "not found" {
			if !behindKnown {
				behind, behindKnown = e.d.behind(ctx, e.proj), true
			}
			hit := "- `" + key + "`"
			if behind {
				hit += " (cited in `" + strings.Join(cited[key], "`, `") + "`)"
			}
			hits = append(hits, hit)
		}
	}
	if len(hits) > 0 {
		hits = append([]string{"These keys are cited as owner decisions but are not in adj. Check that each decision exists.\n"}, hits...)
		if behind {
			hits = append([]string{decisionKeysOlderBinaryNote + "\n"}, hits...)
		}
	}
	return decisionKeysSection(title, hits, unavailable)
}

// decisionAdvisorySections returns the advisory decision sections that the
// implementer, reviewer and gate briefs share (S651, adj 721). It adds no rule.
// The two branch-diff sections share one branch read (S738).
func (e *Engine) decisionAdvisorySections(ctx context.Context, rec runrec.Record, sliceJSON []byte, change branchChangeResult, check func(string) decisionKeyResult) []BriefSection {
	var lines []decisionLine
	var unavailable []string
	if e.proj.Adj {
		lines, unavailable = e.branchDecisionLines(ctx, rec, change)
	}
	var sections []BriefSection
	if section := e.unfoundDecisionKeysSection(ctx, lines, unavailable, check); section != nil {
		sections = append(sections, *section)
	}
	if section := e.specOpenKeysSection(ctx, sliceJSON, check); section != nil {
		sections = append(sections, *section)
	}
	if section := e.proposedDecidedSection(ctx, lines, unavailable, check); section != nil {
		sections = append(sections, *section)
	}
	return sections
}

func (e *Engine) specOpenKeysSection(ctx context.Context, raw []byte, check func(string) decisionKeyResult) *BriefSection {
	if !e.proj.Adj {
		return nil
	}
	const title = "Spec text calls a decided key open"
	var detail slicercli.Detail
	if json.Unmarshal(raw, &detail) != nil || detail.Slice == nil {
		return decisionKeysSection(title, nil, []string{"slice spec could not be read"})
	}
	sections := []slicercli.Section{{Heading: "Lead", Body: strings.Join(detail.Slice.Lead, "\n")}, {Heading: "Boundary", Body: detail.Slice.Boundary}}
	sections = append(sections, detail.Slice.Sections...)
	var hits, unavailable []string
	failed := map[string]bool{}
	for _, section := range sections {
		for _, line := range strings.Split(section.Body, "\n") {
			for _, key := range specOpenLines(line) {
				r := check(key)
				if r.err != nil {
					if !failed[key] {
						unavailable = append(unavailable, "adj check "+key+" could not be read")
						failed[key] = true
					}
				} else if r.state == "decided" && r.record != nil {
					hits = append(hits, fmt.Sprintf("- %s: %s (key `%s`, adj %d)", section.Heading, line, key, r.record.ID))
				}
			}
		}
	}
	return decisionKeysSection(title, hits, unavailable)
}
