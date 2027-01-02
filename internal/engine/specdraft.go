// SPDX-License-Identifier: GPL-3.0-or-later

package engine

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/squalor-xyz/ork/internal/adjcli"
	"github.com/squalor-xyz/ork/internal/codemap"
	"github.com/squalor-xyz/ork/internal/registry"
	"github.com/squalor-xyz/ork/internal/runrec"
)

// The spec draft (S179, scope.spec-drafting, roles.spec-draft-empty). A
// read-only role proposes the text of one slice's spec sections in the project
// checkout, under the read-only fingerprint of the spec check. ork writes
// nothing: the daemon applies a section only after the owner approves it.

// DraftSections are the spec sections a draft may propose, in slicer's order.
// Not in this slice is a boundary, not a section, and the draft leaves it.
var DraftSections = []string{"Why", "Files", "Failing tests", "Implement", "Check"}

// unchangedWord is the body of a block for a section the role leaves as it is.
const unchangedWord = "unchanged"

// SpecDraftSection is the draft's block for one section: the whole new text
// that replaces the section, or Unchanged when the role leaves it.
type SpecDraftSection struct {
	Name      string `json:"name"`
	Text      string `json:"text,omitempty"`
	Unchanged bool   `json:"unchanged,omitempty"`
}

// SpecDraft is a parsed draft report: one block for each section, in the order
// of DraftSections, and the Owner needed text the role wrote (empty for none).
type SpecDraft struct {
	Sections    []SpecDraftSection
	OwnerNeeded string
	Size        string
	Effort      int
}

// SpecDraftProblem is a problem with a proposed section, which the owner sees
// beside it. The daemon refuses to apply a section that has one. An advisory
// problem is a note that never refuses an apply (S1312, adj 1375).
type SpecDraftProblem struct {
	Section  string `json:"section"`
	Message  string `json:"message"`
	Advisory bool   `json:"advisory,omitempty"`
}

var sectionBlockHeading = regexp.MustCompile(`^## Section (.+?)\s*$`)

// draftSizes and draftEfforts are the values a draft's Estimate block may give
// (S2177).
var (
	draftSizes   = []string{"S", "M", "L"}
	draftEfforts = []int{1, 2, 3}
)

// parseEstimate reads the optional `## Estimate` block of a draft (S2177). A
// report with no block has no estimate and no problem. A block must hold one
// `Size:` line and one `Effort:` line, with the exact labels; a line it cannot
// read is a missing line, which is a problem. A value that is not S, M or L, or
// not 1, 2 or 3, is a problem too.
func parseEstimate(text string) (size string, effort int, problems []string) {
	body, ok := section(text, "## Estimate")
	if !ok {
		return "", 0, nil
	}
	var hasSize, hasEffort bool
	for _, line := range strings.Split(body, "\n") {
		label, value, found := strings.Cut(line, ":")
		if !found {
			continue
		}
		value = strings.TrimSpace(value)
		switch strings.TrimSpace(label) {
		case "Size":
			hasSize = true
			if !slices.Contains(draftSizes, value) {
				problems = append(problems, fmt.Sprintf("Estimate: size %q is not S, M or L", value))
				continue
			}
			size = value
		case "Effort":
			hasEffort = true
			n, err := strconv.Atoi(value)
			if err != nil || !slices.Contains(draftEfforts, n) {
				problems = append(problems, fmt.Sprintf("Estimate: effort %q is not 1, 2 or 3", value))
				continue
			}
			effort = n
		}
	}
	if !hasEffort {
		problems = append(problems, `Estimate: no "Effort:" line`)
	}
	if !hasSize {
		problems = append(problems, `Estimate: no "Size:" line`)
	}
	return size, effort, problems
}

// ParseSpecDraft reads a draft report: one `## Section NAME` block for each of
// DraftSections, holding the section's new text or the word unchanged, the
// optional `## Estimate` block, and the `## Owner needed` section. Every way the
// report breaks the shape is listed in the *ShapeError: an unknown section name,
// a missing or a doubled block, an empty block, a size or effort the Estimate
// block does not allow, and no Owner needed ending.
func ParseSpecDraft(text string) (*SpecDraft, error) {
	text, _ = splitToolFeedback("", text) // advisory, no part of a draft
	var problems []string
	type block struct {
		name  string
		lines []string
	}
	var blocks []*block
	var cur *block
	for _, line := range strings.Split(text, "\n") {
		line = strings.TrimSuffix(line, "\r")
		if m := sectionBlockHeading.FindStringSubmatch(line); m != nil {
			cur = nil
			i := slices.IndexFunc(DraftSections, func(s string) bool { return strings.EqualFold(s, m[1]) })
			switch {
			case i < 0:
				problems = append(problems, fmt.Sprintf("a block for %s, which is not one of %s", m[1], strings.Join(DraftSections, ", ")))
			case slices.ContainsFunc(blocks, func(b *block) bool { return b.name == DraftSections[i] }):
				problems = append(problems, fmt.Sprintf("two blocks for %s", DraftSections[i]))
			default:
				cur = &block{name: DraftSections[i]}
				blocks = append(blocks, cur)
			}
			continue
		}
		if strings.HasPrefix(line, "## ") {
			cur = nil
			continue
		}
		if cur != nil {
			cur.lines = append(cur.lines, line)
		}
	}
	owner, hasOwner := section(text, ownerHeading)
	if !hasOwner {
		problems = append(problems, fmt.Sprintf("no %q section", ownerHeading))
	}
	out := &SpecDraft{OwnerNeeded: SpecOwnerText(owner)}
	size, effort, estimate := parseEstimate(text)
	out.Size, out.Effort = size, effort
	problems = append(problems, estimate...)
	for _, name := range DraftSections {
		i := slices.IndexFunc(blocks, func(b *block) bool { return b.name == name })
		if i < 0 {
			problems = append(problems, "no block for "+name)
			continue
		}
		body := strings.TrimSpace(strings.Join(blocks[i].lines, "\n"))
		switch {
		case body == "":
			problems = append(problems, name+": empty; write the new text, or "+unchangedWord)
		case strings.EqualFold(strings.TrimRight(body, "."), unchangedWord):
			out.Sections = append(out.Sections, SpecDraftSection{Name: name, Unchanged: true})
		default:
			out.Sections = append(out.Sections, SpecDraftSection{Name: name, Text: body})
		}
	}
	if len(problems) > 0 {
		return nil, &ShapeError{Problems: problems}
	}
	return out, nil
}

// filesLine is a Files list item that starts with a backticked path. A
// `(new)` mark comes right after the path, with nothing but spaces or tabs
// between them; the rest of the line may hold a note.
var filesLine = regexp.MustCompile("^\\s*[-*+]\\s+`([^`]+)`(.*)$")

// CheckDraftFiles reports each path a proposed Files section names that is not
// in the checkout at root. A line marked `(new)` names a file the slice
// creates, so it is not checked, and a path that leaves the checkout is
// refused. An unchanged section is the slice's own text and is not checked.
func CheckDraftFiles(root string, secs []SpecDraftSection) []SpecDraftProblem {
	var out []SpecDraftProblem
	for _, s := range secs {
		if s.Name != "Files" || s.Unchanged {
			continue
		}
		for _, line := range strings.Split(s.Text, "\n") {
			m := filesLine.FindStringSubmatch(line)
			if m == nil {
				continue
			}
			path := lineAnchor.ReplaceAllString(m[1], "")
			if codemap.MarkedNew(m[2]) {
				continue
			}
			clean := filepath.Clean(path)
			if filepath.IsAbs(clean) || clean == ".." || strings.HasPrefix(clean, ".."+string(filepath.Separator)) {
				out = append(out, SpecDraftProblem{Section: s.Name, Message: fmt.Sprintf("`%s` is outside the checkout", path)})
				continue
			}
			if _, err := os.Stat(filepath.Join(root, clean)); err != nil {
				out = append(out, SpecDraftProblem{Section: s.Name, Message: fmt.Sprintf("`%s` is not in the checkout; mark a new file `(new)`", path)})
			}
		}
	}
	return out
}

// emptyFilesProblem reports a *ShapeError when the slice has no Files text and
// the draft's Files block would not fill it: the block is unchanged, names no
// path, or carries a Files problem from CheckDraftFiles or CheckDraftShape
// (adj 1636). A {adj #N} mark is not a reason to refuse.
func emptyFilesProblem(root string, draft *SpecDraft, raw []byte) error {
	if strings.TrimSpace(sliceChecklistSections(string(raw))["Files"]) != "" {
		return nil
	}
	var files *SpecDraftSection
	for i := range draft.Sections {
		if draft.Sections[i].Name == "Files" {
			files = &draft.Sections[i]
			break
		}
	}
	if files == nil {
		return nil
	}
	if files.Unchanged {
		return &ShapeError{Problems: []string{"Files: unchanged, but the slice has no Files text to keep; list the files the slice touches"}}
	}
	hasPath := false
	for _, line := range strings.Split(files.Text, "\n") {
		if filesLine.MatchString(line) {
			hasPath = true
			break
		}
	}
	if !hasPath {
		return &ShapeError{Problems: []string{"Files: names no path; list each file the slice touches as a backticked path"}}
	}
	for _, p := range append(CheckDraftFiles(root, draft.Sections), CheckDraftShape(draft.Sections)...) {
		if p.Section == "Files" {
			return &ShapeError{Problems: []string{"Files: " + p.Message}}
		}
	}
	return nil
}

// NormalizeDraftCheck rewrites a changed Check section. An unchanged one is
// left as it is. On every entry checkBodyCommands would read, a backtick span
// whose first word is not runnable loses its backticks and keeps its words.
// Spans in an Acceptance criteria block, a [HUMAN CHECK] line or an
// [AFTER LAND] line stay. The section is then the prose lines in the drafter's
// order, a blank line, the command entries in that order, a blank line, then
// the [HUMAN CHECK] and [AFTER LAND] lines. A blank line separates only
// non-empty groups. A command entry whose backtick spans equal an earlier
// command entry's is dropped. No command is added, and a command that is kept
// is not rewritten. Changed Files replace the current slice's Files list.
func NormalizeDraftCheck(root string, secs []SpecDraftSection, raw []byte) {
	files := sliceChecklistSections(string(raw))["Files"]
	for _, s := range secs {
		if s.Name == "Files" && !s.Unchanged {
			files = s.Text
		}
	}
	paths := checkFilesPaths(files)
	for i := range secs {
		if secs[i].Name != "Check" || secs[i].Unchanged {
			continue
		}
		secs[i].Text = normalizeCheckBody(secs[i].Text, root, paths)
	}
}

// normalizeCheckBody regroups one changed Check body.
// TestNormalizeCheckBodyReadsEntriesLikeChecklistEntries keeps its entry reading equal to checklistEntries (S846).
func normalizeCheckBody(body, worktree string, paths map[string]bool) string {
	lines := stripBulletlessBody(strings.Split(body, "\n"), worktree, paths)
	var prose, commands, human []string
	seen := map[string]bool{}
	inAccept := false
	for i := 0; i < len(lines); {
		line := lines[i]
		if strings.TrimSpace(line) == "" {
			i++
			continue
		}
		trimmed := strings.TrimSpace(line)
		if trimmed == "Acceptance criteria:" {
			inAccept = true
			prose = append(prose, line)
			i++
			continue
		}
		if inAccept && trimmed == "Commands:" {
			inAccept = false
			prose = append(prose, line)
			i++
			continue
		}
		bullet := strings.HasPrefix(line, "- ")
		var text string
		if bullet {
			text, i = joinCheckBullet(lines, i)
		} else {
			text = line
			i++
		}
		written := text
		if bullet {
			written = "- " + text
		}
		if inAccept {
			prose = append(prose, written)
			continue
		}
		if strings.Contains(text, "HUMAN CHECK") || strings.Contains(text, "[AFTER LAND]") {
			human = append(human, written)
			continue
		}
		if !bullet {
			prose = append(prose, written)
			continue
		}
		stripped := stripUnrunnableSpans(text, worktree, paths)
		if !strings.Contains(stripped, "`") {
			prose = append(prose, "- "+stripped)
			continue
		}
		key := strings.Join(closedBacktickSpans(stripped), "\n")
		if seen[key] {
			continue
		}
		seen[key] = true
		commands = append(commands, "- "+stripped)
	}
	var groups []string
	if len(prose) > 0 {
		groups = append(groups, strings.Join(prose, "\n"))
	}
	if len(commands) > 0 {
		groups = append(groups, strings.Join(commands, "\n"))
	}
	if len(human) > 0 {
		groups = append(groups, strings.Join(human, "\n"))
	}
	return strings.Join(groups, "\n\n")
}

// stripBulletlessBody strips the unrunnable spans of a body that has no "- "
// bullet outside an Acceptance criteria block. checklistEntries reads such a
// body as one entry, so the spans of its lines outside that block are read
// together, and a span can cross a line break. A body with a [HUMAN CHECK] or
// [AFTER LAND] line is one skipped entry and comes back unchanged. The lines
// keep their order and count.
func stripBulletlessBody(lines []string, worktree string, paths map[string]bool) []string {
	var at []int
	inAccept := false
	for i, line := range lines {
		trimmed := strings.TrimSpace(line)
		switch {
		case trimmed == "Acceptance criteria:":
			inAccept = true
		case inAccept && trimmed == "Commands:":
			inAccept = false
		case inAccept:
		case strings.HasPrefix(line, "- "), strings.Contains(line, "HUMAN CHECK"), strings.Contains(line, "[AFTER LAND]"):
			return lines
		default:
			at = append(at, i)
		}
	}
	if len(at) == 0 {
		return lines
	}
	entry := make([]string, len(at))
	for k, i := range at {
		entry[k] = lines[i]
	}
	stripped := strings.Split(stripUnrunnableSpans(strings.Join(entry, "\n"), worktree, paths), "\n")
	out := append([]string(nil), lines...)
	for k, i := range at {
		out[i] = stripped[k]
	}
	return out
}

// joinCheckBullet returns the bullet at lines[i] with indented continuation
// lines joined by a space, and the index of the next line. Blank lines before
// an indented line are skipped, as checklistEntries skips them.
func joinCheckBullet(lines []string, i int) (string, int) {
	entry := strings.TrimPrefix(lines[i], "- ")
	i++
	for {
		j := i
		for j < len(lines) && strings.TrimSpace(lines[j]) == "" {
			j++
		}
		if j >= len(lines) || !(strings.HasPrefix(lines[j], " ") || strings.HasPrefix(lines[j], "\t")) {
			return entry, i
		}
		entry += " " + strings.TrimSpace(lines[j])
		i = j + 1
	}
}

// stripUnrunnableSpans drops the backticks around a span whose first word
// checkWordRunnable rejects, and leaves every other byte as written.
func stripUnrunnableSpans(entry, worktree string, paths map[string]bool) string {
	parts := strings.Split(entry, "`")
	var b strings.Builder
	for i, part := range parts {
		closed := i%2 == 1 && i < len(parts)-1
		command := strings.TrimSpace(part)
		if !closed || command == "" || checkWordRunnable(leadingCommandWord(command), worktree, worktree, paths) {
			if closed {
				b.WriteByte('`')
				b.WriteString(part)
				b.WriteByte('`')
			} else {
				b.WriteString(part)
			}
			continue
		}
		b.WriteString(part)
	}
	return b.String()
}

// closedBacktickSpans returns the text of each closed backtick span, in order.
func closedBacktickSpans(entry string) []string {
	parts := strings.Split(entry, "`")
	var spans []string
	for i := 1; i < len(parts)-1; i += 2 {
		spans = append(spans, parts[i])
	}
	return spans
}

// CheckDraftCheck reports non-command entries in a changed Check section.
// Changed Files replace the current slice's exemptions, including new paths.
func CheckDraftCheck(root string, secs []SpecDraftSection, raw []byte) []SpecDraftProblem {
	sections := sliceChecklistSections(string(raw))
	files, implement := sections["Files"], sections["Implement"]
	for _, s := range secs {
		if s.Name == "Files" && !s.Unchanged {
			files = s.Text
		}
		if s.Name == "Implement" && !s.Unchanged {
			implement = s.Text
		}
	}
	var out []SpecDraftProblem
	for _, s := range secs {
		if s.Name == "Check" && !s.Unchanged {
			for _, warning := range CheckBodyCommandWarnings(s.Text, files, root) {
				out = append(out, SpecDraftProblem{Section: "Check", Message: warning})
			}
			for _, warning := range rewrapPhraseWarnings(implement, checkBodyEntries(s.Text)) {
				out = append(out, SpecDraftProblem{Section: "Check", Advisory: true, Message: warning})
			}
			for _, warning := range wrappedCountWarnings(checkBodyEntries(s.Text), root) {
				out = append(out, SpecDraftProblem{Section: "Check", Advisory: true, Message: warning})
			}
		}
	}
	return out
}

// draftListItem is a Markdown list item, at any depth.
var draftListItem = regexp.MustCompile(`^\s*[-*+]\s`)

// maxQuotedFilesItem is how many characters of a Files item a problem quotes.
const maxQuotedFilesItem = 80

// CheckDraftShape reports the shape the spec draft prompt asks for and the other
// code checks do not read (S1588). It mirrors step 3 (each Files path is in
// backticks at the start of its list item; CheckDraftFiles skips such an item)
// and step 4 (Check opens with its acceptance line; each failing test has a
// name, read here as a backticked span). An unchanged section is the slice's own
// text and is not checked.
func CheckDraftShape(secs []SpecDraftSection) []SpecDraftProblem {
	var out []SpecDraftProblem
	add := func(section, message string) {
		out = append(out, SpecDraftProblem{Section: section, Message: message})
	}
	for _, s := range secs {
		if s.Unchanged {
			continue
		}
		switch s.Name {
		case "Check":
			first, _, _ := strings.Cut(strings.TrimSpace(s.Text), "\n")
			// filesLine also reads a Check item that starts with a backtick span.
			if filesLine.MatchString(first) || strings.Contains(first, "HUMAN CHECK") || strings.Contains(first, "[AFTER LAND]") {
				add(s.Name, "Check opens with a command; open it with a plain acceptance line that says what the owner sees when the slice is done")
			}
		case "Files":
			for _, line := range strings.Split(s.Text, "\n") {
				if !draftListItem.MatchString(line) || filesLine.MatchString(line) {
					continue
				}
				item := []rune(strings.TrimSpace(line))
				if len(item) > maxQuotedFilesItem {
					item = item[:maxQuotedFilesItem]
				}
				add(s.Name, "Files item has no backticked path at its start: "+string(item))
			}
		case "Failing tests":
			if strings.TrimSpace(s.Text) != "" && len(closedBacktickSpans(s.Text)) == 0 {
				add(s.Name, "Failing tests names no test in backticks")
			}
		}
	}
	return out
}

// draftMark is one `{adj #N}` mark in a draft's section text: the draft's question N
// that the section's words depend on (S2227, adj 1490, *proposed*).
var draftMark = regexp.MustCompile(`\{adj #(\d+)\}`)

// DraftMarks returns the question numbers of the marks in text, in order (S2227).
func DraftMarks(text string) []int {
	var out []int
	for _, m := range draftMark.FindAllStringSubmatch(text, -1) {
		if n, err := strconv.Atoi(m[1]); err == nil {
			out = append(out, n)
		}
	}
	return out
}

// CiteDraftMarks replaces each mark whose question is a key of cited: "adj N" for
// the record N, or "owner answer" when cited holds 0 (S2227, adj 1490, *proposed*).
// A mark whose question is a key of renumber takes that new number, and any other
// mark stays as it is. Text outside the marks does not change.
func CiteDraftMarks(text string, cited map[int]int, renumber map[int]int) string {
	return draftMark.ReplaceAllStringFunc(text, func(m string) string {
		n, err := strconv.Atoi(draftMark.FindStringSubmatch(m)[1])
		if err != nil {
			return m
		}
		if id, ok := cited[n]; ok {
			if id > 0 {
				return fmt.Sprintf("adj %d", id)
			}
			return "owner answer"
		}
		if to, ok := renumber[n]; ok {
			return fmt.Sprintf("{adj #%d}", to)
		}
		return m
	})
}

// DropOwnerQuestions removes the question blocks numbered in drop (from 1) from an
// Owner needed text and keeps the rest in order (S2227, *proposed*). Text before the
// first block stays while a block does. It returns "" when no block is left.
func DropOwnerQuestions(body string, drop map[int]bool) string {
	var head []string
	var blocks [][]string
	for _, line := range strings.Split(body, "\n") {
		if strings.HasPrefix(strings.TrimSpace(line), "Question:") {
			blocks = append(blocks, []string{line})
			continue
		}
		if len(blocks) == 0 {
			head = append(head, line)
			continue
		}
		blocks[len(blocks)-1] = append(blocks[len(blocks)-1], line)
	}
	var parts []string
	for i, b := range blocks {
		if !drop[i+1] {
			parts = append(parts, strings.Join(b, "\n"))
		}
	}
	if len(parts) == 0 {
		return ""
	}
	if len(head) > 0 {
		parts = append([]string{strings.Join(head, "\n")}, parts...)
	}
	return strings.TrimSpace(strings.Join(parts, "\n"))
}

// collapseSpace joins the words of s with single spaces.
func collapseSpace(s string) string { return strings.Join(strings.Fields(s), " ") }

// IsRecommendedAnswer reports whether answer, as ResolveSpecAnswer records it, is
// the recommended option of q, in the "Label: summary" form (S2227, adj 1490,
// *proposed*).
func IsRecommendedAnswer(q SpecQuestion, answer string) bool {
	if q.Ask == nil || q.Ask.Recommend < 1 || q.Ask.Recommend > len(q.Ask.Options) {
		return false
	}
	o := q.Ask.Options[q.Ask.Recommend-1]
	return answer == collapseSpace(o.Label+": "+o.Summary)
}

// RecommendedDecision reports whether decision takes every question's recommended
// option (S2227, adj 1490, *proposed*). It has one line for each question, in order,
// and each line is "KEY: N - LABEL": the question's key, or "#N" when it has none,
// then the recommended option's number and its label. A single question also takes
// the number alone, the label, or "Label: summary". The label matches in any case.
func RecommendedDecision(decision string, questions []SpecQuestion) bool {
	lines := strings.Split(strings.TrimSpace(decision), "\n")
	if len(questions) == 0 || len(lines) != len(questions) {
		return false
	}
	for i, q := range questions {
		if q.Ask == nil || q.Ask.Recommend < 1 || q.Ask.Recommend > len(q.Ask.Options) {
			return false
		}
		o := q.Ask.Options[q.Ask.Recommend-1]
		who := q.Key
		if who == "" {
			who = fmt.Sprintf("#%d", i+1)
		}
		forms := []string{fmt.Sprintf("%s: %d - %s", who, q.Ask.Recommend, o.Label)}
		if len(questions) == 1 {
			forms = append(forms, strconv.Itoa(q.Ask.Recommend), o.Label, o.Label+": "+o.Summary)
		}
		line := collapseSpace(lines[i])
		if !slices.ContainsFunc(forms, func(f string) bool { return strings.EqualFold(collapseSpace(f), line) }) {
			return false
		}
	}
	return true
}

// currentDraftProblems runs the code checks of a draft on the slice's current
// text, as it stands, so a draft can be compared with the spec it would replace
// (S1588). An empty section adds nothing.
func currentDraftProblems(root string, raw []byte) []SpecDraftProblem {
	current := sliceChecklistSections(string(raw))
	var secs []SpecDraftSection
	for _, name := range DraftSections {
		secs = append(secs, SpecDraftSection{Name: name, Text: current[name]})
	}
	problems := append(CheckDraftFiles(root, secs), CheckDraftCheck(root, secs, raw)...)
	return append(problems, CheckDraftShape(secs)...)
}

// SpecDraftConfig describes one spec draft: one slice, drafted in one
// read-only pass of the spec draft row's chain (S2229, adj 1484, adj 1493;
// the spec check row's chain when no rule names a draft row).
type SpecDraftConfig struct {
	Project registry.Project
	Item    string
	Lineup  []runrec.LineupEntry   // the spec draft row, then its fallbacks
	Dir     string                 // holds the role's temp directory and its report; the caller owns it
	Answers []FiledAnswer          // the owner's answers to the questions of an earlier draft (S730)
	Decided []DecidedDraftQuestion // the decided draft questions of an earlier draft, for a spec-ahead redraft (S1954)
}

// DecidedDraftQuestion is one decided adj record of an item's earlier draft
// question (S1954, adj 1234). Context and Decision are adj's text, given to the
// redraft as they are.
type DecidedDraftQuestion struct {
	ID       int
	Key      string
	Context  string
	Decision string
}

// IsSpecMainMoved reports whether a spec draft or check stopped because main
// moved while it ran (S1954 keeps no redraft count for that stop).
func IsSpecMainMoved(err error) bool { return errors.Is(err, errSpecMainMoved) }

// SpecDraftResult is the draft: the sections the role proposed, the problems
// ork found in them, the Owner needed text, and the fingerprint of the spec
// that the draft was made against. Advisory problems are marked in Problems and
// never block an apply (S1312, adj 1375).
type SpecDraftResult struct {
	Draft       *SpecDraft
	Problems    []SpecDraftProblem
	Fingerprint string
	// Raw is `slicer show ID --json --lean` as the draft read it, so that the
	// caller can show each section's current text.
	Raw []byte
	// CurrentProblems are what the code checks of the draft find in the current
	// text (S1588). They are for comparison and never block an approval.
	CurrentProblems []SpecDraftProblem
}

var errDraftTreeChanged = errors.New("spec-draft changed the tree, and it is a read-only role")

// draftRun is what the attempts of one draft share (S1474): the vendors that ran
// out of credits, which a redraft does not try again, and the failed reports
// kept so far, which keep counting across attempts.
type draftRun struct {
	exhausted map[string]bool
	failed    int
}

// specDraftMovedAgain is the error of a draft whose redraft also stopped because
// main moved (S1474, adj 1253). It unwraps to errSpecMainMoved, so IsSpecMainMoved
// still holds and the spec-ahead step does not count the stop.
type specDraftMovedAgain struct{ Item string }

func (e *specDraftMovedAgain) Error() string {
	return "main moved during the draft of " + e.Item + " and again on its retry. Draft again; a failed draft writes nothing, so a rerun is safe."
}

func (e *specDraftMovedAgain) Unwrap() error { return errSpecMainMoved }

// draftTrackingMove reports whether a move of HEAD from head to afterHead is one
// a draft may ignore (S1474): specHeadMoveIgnored for the drafted item with its
// fingerprint fp. When it is, it also returns the project's tracking folders. Any
// error says no.
func draftTrackingMove(ctx context.Context, d Deps, root, head, afterHead, item, fp string) ([]string, bool) {
	prefix, err := projectPrefixWith(ctx, d.gitBin(), root)
	if err != nil {
		return nil, false
	}
	tracking, err := trackingPrefixes(root, prefix)
	if err != nil {
		return nil, false
	}
	if !specHeadMoveIgnored(ctx, d, root, tracking, head, afterHead, []string{item}, map[string]string{item: fp}) {
		return nil, false
	}
	return tracking, true
}

// removeFailedDraftReports deletes the failed reports of the previous draft.
func removeFailedDraftReports(dir string) {
	old, _ := filepath.Glob(filepath.Join(dir, "spec-draft-failed-*.md"))
	for _, path := range old {
		os.Remove(path)
	}
}

// keepFailedDraftReport preserves a shape failure and names its path. If the
// write fails or err is not a shape error, it returns err unchanged.
func keepFailedDraftReport(dir string, n int, text string, err error) error {
	var shape *ShapeError
	if !errors.As(err, &shape) {
		return err
	}
	path := filepath.Join(dir, fmt.Sprintf("spec-draft-failed-%d.md", n))
	if werr := os.WriteFile(path, []byte(text), 0o600); werr != nil {
		return err
	}
	return &specShapeKept{Cause: shape, Path: path}
}

// specDraftFormat requires a complete replacement report: only the resumed
// reply is parsed, so sections from the earlier report cannot be omitted.
func specDraftFormat(item string) string {
	return "Write the whole report for " + item + " again as your final message, as plain text with no code fence: " +
		"one `## Section NAME` block for each of " + strings.Join(DraftSections, ", ") + ", in this order, holding the new text, or `unchanged`. " +
		"Send every section again, even when the earlier report was right, because ork reads only the resumed reply. " +
		"Then include `## Estimate` with `Size: S`, `M` or `L` and `Effort: 1`, `2` or `3`, and `## Owner needed` with the owner questions in the same reply, or `none` when nothing is open.\n"
}

// specDraftDenialNudge keeps the draft's section format after denied commands;
// the spec check's denial nudge has a different report form.
func specDraftDenialNudge(denials []runrec.DeniedCommand, item string) string {
	var b strings.Builder
	b.WriteString("These commands were denied and did not run:\n\n")
	const shown = 10
	for i, d := range denials {
		if i == shown {
			fmt.Fprintf(&b, "- and %d more\n", len(denials)-shown)
			break
		}
		b.WriteString("- " + d.Text() + "\n")
	}
	b.WriteString("\nYou may only read the tree. Use one command per call: no pipe, no `&&`, no `;`, no redirect, no subshell. " +
		"Do not repeat a denied command; use the built-in read, search and list tools, or a plainer single command. " +
		"Read what you still need, then give the whole report.\n\n")
	b.WriteString(specDraftFormat(item))
	return b.String()
}

// draftBriefSections is the draft's own part of the role's brief: the Spec
// draft section and, after an owner's answers (S730, adj 759), an Owner answers
// section that lists each one as "title -> Label: summary [KEY, adj N]." and
// says the decisions are settled. After decided draft questions (S1954, adj
// 1234), a Decided questions section gives each record's key, adj number,
// context and decision as adj holds them.
func draftBriefSections(cfg SpecDraftConfig) []BriefSection {
	sections := []BriefSection{{Title: "Spec draft", Body: "Draft the spec sections of " + cfg.Item + ". Report one `## Section NAME` block for each of " + strings.Join(DraftSections, ", ") + ", in this order. The slice may have no sections yet: draft them from its title. The project checkout is your working directory; you may not change it."}}
	if cfg.Project.AutoAnswerRoutine { // S2142; adj 1410
		sections = append(sections, routineSection())
	}
	if len(cfg.Decided) > 0 {
		var b strings.Builder
		b.WriteString("The owner decided these questions of an earlier draft. The decisions are settled: write every section to follow them, cite the adj number where a choice depends on one, and do not ask them again.\n")
		for _, q := range cfg.Decided {
			fmt.Fprintf(&b, "\n%s, adj %d\nContext: %s\nDecision: %s\n", q.Key, q.ID, q.Context, q.Decision)
		}
		sections = append(sections, BriefSection{Title: "Decided questions", Body: b.String()})
	}
	if len(cfg.Answers) == 0 {
		return sections
	}
	var b strings.Builder
	b.WriteString("The owner answered these questions of the earlier draft. The decisions are settled: write every section to follow them, do not ask them again, and list under Owner needed only the questions that are still open.\n")
	for _, a := range cfg.Answers {
		fmt.Fprintf(&b, "\n%s -> %s", a.Title, a.Answer)
		switch {
		case a.Key != "" && a.ID > 0:
			fmt.Fprintf(&b, " [%s, adj %d]", a.Key, a.ID)
		case a.Key != "":
			fmt.Fprintf(&b, " [%s]", a.Key)
		}
		b.WriteString(".")
	}
	return append(sections, BriefSection{Title: "Owner answers", Body: b.String()})
}

// RunSpecDraft drafts the item's spec read-only. It runs the role once per
// lineup entry until one finishes, as the spec check does. A change in the
// checkout while the role ran fails the draft and keeps nothing. A move of HEAD
// whose commits touch only the tracking folders is ignored when the drafted
// spec is unchanged (S1474, adj 901). Any other move of HEAD redrafts once on
// the new main (adj 1253), and a second move fails the draft. A malformed
// report or a denied command resumes the role's own session once with the
// error; a second one fails the draft.
func RunSpecDraft(ctx context.Context, d Deps, cfg SpecDraftConfig) (*SpecDraftResult, error) {
	if cfg.Item == "" {
		return nil, errors.New("spec draft needs an item")
	}
	if len(cfg.Lineup) == 0 {
		return nil, errors.New("the lineup has no spec-check row")
	}
	if d.Runner == nil {
		return nil, errors.New("spec draft needs a runner")
	}
	removeFailedDraftReports(cfg.Dir)
	run := &draftRun{exhausted: map[string]bool{}}
	res, err := runSpecDraftOnce(ctx, d, cfg, run)
	if !errors.Is(err, errSpecMainMoved) || ctx.Err() != nil {
		return res, err
	}
	res, err = runSpecDraftOnce(ctx, d, cfg, run)
	if errors.Is(err, errSpecMainMoved) {
		return nil, &specDraftMovedAgain{Item: cfg.Item}
	}
	return res, err
}

// runSpecDraftOnce is one attempt at the draft. It reads HEAD, the status, the
// slice, its fingerprint and the brief again, so a redraft starts from the new
// main. run holds what the attempts share: the vendors that ran out of credits
// and the failed reports kept so far.
func runSpecDraftOnce(ctx context.Context, d Deps, cfg SpecDraftConfig, run *draftRun) (*SpecDraftResult, error) {
	perm, err := ResolvePermission(cfg.Project, RoleSpecDraft)
	if err != nil {
		return nil, err
	}
	implementerPerm, err := ResolvePermission(cfg.Project, RoleImplementer)
	if err != nil {
		return nil, err
	}
	root := cfg.Project.Path
	head, err := specHeadAt(ctx, d, root)
	if err != nil {
		return nil, err
	}
	baseline, err := gitStatusAt(ctx, d, root)
	if err != nil {
		return nil, fmt.Errorf("read-only fingerprint: %w", err)
	}
	raw, err := d.Slicer.ShowRaw(ctx, root, cfg.Item)
	if err != nil {
		return nil, fmt.Errorf("slicer show %s: %w", cfg.Item, err)
	}
	fp, err := SpecFingerprint(raw)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", cfg.Item, err)
	}
	granted, err := roleCitedPaths([][]byte{raw}, root, d)
	if err != nil {
		return nil, err
	}
	tempDir := filepath.Join(cfg.Dir, "tmp")
	if err := os.MkdirAll(tempDir, 0o700); err != nil {
		return nil, fmt.Errorf("temp directory: %w", err)
	}
	reportPath := filepath.Join(cfg.Dir, "spec-draft.md")
	before, err := gitStatusAt(ctx, d, root)
	if err != nil {
		return nil, fmt.Errorf("read-only fingerprint: %w", err)
	}
	if before != baseline {
		return nil, errSpecStatusChanged
	}
	resumed := false
	ran := false // a row ran a round; false at the end means every row was out of credits
	var text string
entries:
	for i, entry := range cfg.Lineup {
		if run.exhausted[entry.Vendor] {
			continue
		}
		if err := os.Remove(reportPath); err != nil && !errors.Is(err, os.ErrNotExist) {
			return nil, fmt.Errorf("old report: %w", err)
		}
		ran = true
		sections := draftBriefSections(cfg)
		if s := vendorStepsSection(map[string][]string{cfg.Item: vendorCommandLines(ImplementBody(string(raw)))}); s != nil {
			sections = append(sections, *s)
		}
		if cfg.Project.Adj {
			w := runrec.Writer{Now: d.Now, Sleep: d.Sleep, Backoff: d.Backoff}
			check := SkipUnknownAreas(ctx, d.Adj, root, SkipConfigKeys(ctx, d.Slicer, root, SkipCodeNames(root, func(key string) (string, *adjcli.Record, error) {
				return d.Adj.CheckRecord(ctx, w, root, key)
			})))
			show := func(id int) (*adjcli.Record, error) {
				return d.Adj.Show(ctx, root, id)
			}
			if s := SpecCitedDecisions(raw, check, show, NewSpecDependencyReads(ctx, d.Adj, d.Slicer, root)); s != nil {
				sections = append(sections, *s)
			}
		} else {
			sections = append(sections, BriefSection{Title: "No decision log", Body: noAdjBody})
		}
		cited, copies, err := roleCitedGrant(entry.Vendor, granted, tempDir)
		if err != nil {
			return nil, err
		}
		brief, err := BuildBrief(BriefInput{
			Allow: implementerPerm.Allow,
			Role:  RoleSpecDraft, Vendor: entry.Vendor, ReadOnly: true, SliceID: cfg.Item, Worktree: root, TempDir: tempDir, TMPDir: tempDir, ReportPath: reportPath,
			SliceJSON: strings.TrimSpace(string(raw)), EnvLines: cfg.Project.EnvironmentLines,
			Sections:   sections,
			CitedPaths: cited, CitedCopies: copies,
		})
		if err != nil {
			return nil, err
		}
		req := Request{
			SpecProject: cfg.Project.Name, SpecItems: []string{cfg.Item}, ProjectRoot: root,
			Role: RoleSpecDraft, Round: 1, Vendor: entry.Vendor, Model: entry.Model, Effort: entry.Effort,
			Brief: brief, Worktree: root, TempDir: tempDir, TMPDir: tempDir, ReportPath: reportPath,
			Allowlist: perm.Allow, ReadOnly: perm.ReadOnly, CitedPaths: cited,
		}
		for {
			res, runErr := d.runSpecRole(ctx, req)
			class := res.Exit
			if runErr != nil || class == "" {
				class = ExitError
			}
			// Recorded before the checks below, which can stop the draft for a
			// move of main in the same round (S1474).
			if class == ExitOutOfCredits {
				run.exhausted[entry.Vendor] = true
			}
			var problem error
			var nudge string
			switch {
			case len(res.Denials) > 0 && (class != ExitOK || func() bool { _, perr := ParseSpecDraft(readSpecReport(reportPath, res.Report)); return perr != nil }()):
				problem = &specDenialError{text: denialTexts(res.Denials)}
				nudge = specDraftDenialNudge(res.Denials, cfg.Item)
			case class == ExitOK:
				report := readSpecReport(reportPath, res.Report)
				draft, perr := ParseSpecDraft(report)
				if perr == nil {
					perr = emptyFilesProblem(root, draft, raw)
				}
				if perr != nil {
					problem = keepFailedDraftReport(cfg.Dir, run.failed+1, report, perr)
					if _, ok := problem.(*specShapeKept); ok {
						run.failed++
					}
					nudge = "ork checked your report and refused it: " + perr.Error() + "\n\n" + specDraftFormat(cfg.Item) +
						"You may only read the tree. Do not start the draft over; fix the report from what you already read.\n"
				}
			}
			if err := ctx.Err(); err != nil {
				return nil, err
			}
			after, statusErr := gitStatusAt(ctx, d, root)
			if statusErr != nil {
				return nil, fmt.Errorf("read-only fingerprint: %w", statusErr)
			}
			afterHead, err := specHeadAt(ctx, d, root)
			if err != nil {
				return nil, err
			}
			// A move whose commits touch only the tracking folders, with the
			// drafted spec unchanged, is not main moving (S1474). The statuses
			// are then compared without the tracking lines, and the new HEAD
			// and the new status are the baseline for the next checks.
			if afterHead != head {
				if tracking, ok := draftTrackingMove(ctx, d, root, head, afterHead, cfg.Item, fp); ok {
					head = afterHead
					if withoutTrackingLines(before, tracking) == withoutTrackingLines(after, tracking) {
						before = after
					}
				}
			}
			resumable := class == ExitOK || class == ExitError
			if problem != nil && resumable && !resumed && res.Session != "" && afterHead == head && after == before {
				resumed = true
				if err := os.Remove(reportPath); err != nil && !errors.Is(err, os.ErrNotExist) {
					return nil, fmt.Errorf("old report: %w", err)
				}
				req.Resume, req.Brief = res.Session, nudge
				continue
			}
			if afterHead != head {
				return nil, errSpecMainMoved
			}
			if after != before {
				return nil, treeChangedError(errDraftTreeChanged, before, after)
			}
			if problem != nil {
				return nil, problem
			}
			if class == ExitOK {
				text = readSpecReport(reportPath, res.Report)
				if len(res.Denials) > 0 {
					fmt.Fprintf(os.Stderr, "ork: spec-draft %s finished with denied commands: %s\n", cfg.Item, denialTexts(res.Denials))
				}
				break entries
			}
			next := i + 1
			for next < len(cfg.Lineup) && run.exhausted[cfg.Lineup[next].Vendor] {
				next++
			}
			if fallbackExit(class) && next < len(cfg.Lineup) {
				continue entries
			}
			msg := fmt.Sprintf("spec-draft (%s %s %s) exited %s", entry.Vendor, entry.Model, entry.Effort, class)
			return nil, errors.New(withExitCause(msg, class, res.Reason, runErr))
		}
	}
	// Every row was skipped as out of credits: a redraft with no row left runs
	// no round, so there is no text to parse (S1474).
	if !ran {
		return nil, errors.New("spec draft: every row of the lineup is out of credits")
	}
	draft, err := ParseSpecDraft(text)
	if err != nil {
		return nil, err
	}
	removeFailedDraftReports(cfg.Dir)
	if err := os.WriteFile(reportPath, []byte(text), 0o600); err != nil {
		return nil, fmt.Errorf("save spec draft: %w", err)
	}
	// The saved report keeps the role's own text; only the text ork shows is
	// checked against adj (S720, adj 748, adj 749).
	draft.OwnerNeeded = checkDraftKeys(ctx, d, cfg.Project, draft.OwnerNeeded)
	// Normalize before the Check problems, so the text the owner sees is the
	// text CheckDraftCheck judges (adj 833, adj 841).
	NormalizeDraftCheck(root, draft.Sections, raw)
	problems := append(CheckDraftFiles(root, draft.Sections), CheckDraftCheck(root, draft.Sections, raw)...)
	problems = append(problems, CheckDraftShape(draft.Sections)...)
	problems = append(problems, implementDraftProblems(ctx, d, cfg.Project, draft.Sections)...)
	return &SpecDraftResult{Draft: draft, Problems: problems, Fingerprint: fp, Raw: raw, CurrentProblems: currentDraftProblems(root, raw)}, nil
}

// implementDraftProblems flags a changed Implement section that says to keep a
// change proposed until an adj key that adj already reports decided (S735).
// An unchanged Implement section is the slice's own text and is not checked.
// A project without adj, and an adj check that cannot be read, add nothing.
func implementDraftProblems(ctx context.Context, d Deps, project registry.Project, secs []SpecDraftSection) []SpecDraftProblem {
	if !project.Adj {
		return nil
	}
	w := runrec.Writer{Now: d.now, Sleep: d.Sleep, Backoff: d.Backoff}
	var out []SpecDraftProblem
	for _, s := range secs {
		if s.Name != "Implement" || s.Unchanged {
			continue
		}
		for _, finding := range ProposedUntilDecidedFindings(s.Text, func(key string) (string, int, error) {
			return d.Adj.Check(ctx, w, project.Path, key)
		}) {
			out = append(out, SpecDraftProblem{Section: "Implement", Message: finding})
		}
	}
	return out
}

// lastDraftKeyTry is the highest suffix checkDraftKeys tries for a free key.
const lastDraftKeyTry = 9

// draftKeyLookup is one `adj check` answer, kept for a key that repeats.
type draftKeyLookup struct {
	state  string
	record *adjcli.Record
	err    error
}

// checkDraftKeys looks up each Decision key the draft's Owner needed text
// proposes (S720, adj 748, adj 749, *proposed*). A key adj holds in any state is
// replaced by the first free KEY-2 to KEY-9, and a line after it names the
// taken key, its state and record. A key adj does not know stays as written,
// and so does every key when adj cannot be read; the lookup never fails the
// draft. A project without adj gets its text back unchanged.
func checkDraftKeys(ctx context.Context, d Deps, project registry.Project, ownerNeeded string) string {
	if !project.Adj || ownerNeeded == "" {
		return ownerNeeded
	}
	w := runrec.Writer{Now: d.now, Sleep: d.Sleep, Backoff: d.Backoff}
	seen := map[string]draftKeyLookup{}
	lookup := func(key string) draftKeyLookup {
		if l, ok := seen[key]; ok {
			return l
		}
		state, record, err := d.Adj.CheckRecord(ctx, w, project.Path, key)
		seen[key] = draftKeyLookup{state, record, err}
		return seen[key]
	}
	var out []string
	for _, line := range strings.Split(ownerNeeded, "\n") {
		trimmed := strings.TrimSpace(line)
		if !strings.HasPrefix(trimmed, "Decision key:") {
			out = append(out, line)
			continue
		}
		key := strings.TrimSpace(strings.TrimPrefix(trimmed, "Decision key:"))
		if !decisionKey.MatchString(key) {
			out = append(out, line)
			continue
		}
		l := lookup(key)
		if l.err != nil {
			out = append(out, line, "adj check "+key+" could not be read")
			continue
		}
		if l.record == nil || l.state == "not found" {
			out = append(out, line)
			continue
		}
		taken := fmt.Sprintf("adj check %s: %s as adj %d", key, l.state, l.record.ID)
		free, readErr := "", ""
		for n := 2; n <= lastDraftKeyTry && free == "" && readErr == ""; n++ {
			cand := fmt.Sprintf("%s-%d", key, n)
			c := lookup(cand)
			switch {
			case c.err != nil:
				readErr = cand
			case c.record == nil || c.state == "not found":
				free = cand
			}
		}
		switch {
		case free != "":
			out = append(out, line[:strings.Index(line, "Decision key:")]+"Decision key: "+free, taken+"; proposed key "+free+".")
		case readErr != "":
			out = append(out, line, taken+"; adj check "+readErr+" could not be read, so no free key is proposed.")
		default:
			out = append(out, line, fmt.Sprintf("%s; no free key was found from %s-2 to %s-%d.", taken, key, key, lastDraftKeyTry))
		}
	}
	return strings.Join(out, "\n")
}
