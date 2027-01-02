// SPDX-License-Identifier: GPL-3.0-or-later

package engine

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/squalor-xyz/ork/internal/adjcli"
	"github.com/squalor-xyz/ork/internal/clirun"
	"github.com/squalor-xyz/ork/internal/slicercli"
)

const proposedReminderLine = "When you write text that cites a record listed here as decided, do not mark it proposed; it is decided."

// citedDecisionsSection puts the adj records that the slice, the owner
// decisions or earlier role reports cite into the brief (S684, adj 777; S925).
// A role runs adj in its worktree, whose own decisions copy lacks a record
// decided on main after the branch was cut. ork reads the records in the
// project's main checkout instead.
// Unavailable evidence is advisory and never pauses a run.
func (e *Engine) citedDecisionsSection(ctx context.Context, sliceJSON []byte, decisions string, reports string, check func(string) decisionKeyResult, remindProposed bool) *BriefSection {
	section, _ := e.citedDecisions(ctx, sliceJSON, decisions, reports, check, remindProposed, nil)
	return section
}

// adjRecordNotFound reports whether err is adj's not_found answer for a
// record id, decided by error code only (adj 1639, S1937).
func adjRecordNotFound(err error) bool {
	var toolErr *clirun.ToolError
	return errors.As(err, &toolErr) && toolErr.Code == "not_found"
}

// citedDecisions builds the Cited decisions section and also returns the cited
// records whose status is superseded, in id order, with their refs (S1651,
// *proposed*, adj 1112). A record that cannot be read is left out.
func (e *Engine) citedDecisions(ctx context.Context, sliceJSON []byte, decisions string, reports string, check func(string) decisionKeyResult, remindProposed bool, run []ownerAnswer) (*BriefSection, []adjcli.Record) {
	if !e.proj.Adj {
		return nil, nil
	}
	var unavailable []string
	var absent []int
	var sliceText strings.Builder
	var detail slicercli.Detail
	if json.Unmarshal(sliceJSON, &detail) != nil || detail.Slice == nil {
		unavailable = append(unavailable, "slice text could not be read")
	} else {
		sliceText.WriteString(strings.Join(detail.Slice.Lead, "\n"))
		sliceText.WriteString("\n" + detail.Slice.Boundary)
		for _, section := range detail.Slice.Sections {
			sliceText.WriteString("\n" + section.Body)
		}
	}
	var text strings.Builder
	text.WriteString(sliceText.String())
	text.WriteString("\n" + decisions)
	text.WriteString("\n" + reports)
	// An adj id named only inside backticks or fenced code of the slice, such as
	// a test fixture id, is not read; the owner decisions and reports are
	// scanned as they are, and keys are read from the full text (S1061, adj 989).
	idText := outsideCodeSpans(sliceText.String()) + "\n" + decisions + "\n" + reports

	type entry struct{ key, status, title, decision, rationale string }
	entries := map[int]entry{}
	add := func(id int, e entry) {
		if old, ok := entries[id]; ok {
			if old.key == "" {
				old.key = e.key
			}
			e = old
		}
		entries[id] = e
	}
	superseded := map[int]adjcli.Record{}
	seen := map[int]bool{}
	for _, num := range decisionIDs(idText) {
		id, _ := strconv.Atoi(num)
		if id <= 0 || seen[id] {
			continue
		}
		seen[id] = true
		r, err := e.d.Adj.Show(ctx, e.AdjRoot(), id)
		if err != nil {
			if adjRecordNotFound(err) {
				absent = append(absent, id)
				continue
			}
			unavailable = append(unavailable, "adj "+num+" could not be read")
			continue
		}
		add(id, entry{r.Key, r.Status, r.Title, r.Decision, r.Rationale})
		if r.Status == "superseded" {
			superseded[id] = *r
		}
	}
	seenKeys := map[string]bool{}
	for _, match := range pathKeyMatches(text.String()) {
		key := match[1]
		if seenKeys[key] || !adjKeyCandidate(key) {
			continue
		}
		seenKeys[key] = true
		r := check(key)
		if r.err != nil {
			unavailable = append(unavailable, "adj key "+key+" could not be read")
		} else if r.record != nil {
			add(r.record.ID, entry{key, r.state, r.record.Title, r.record.Decision, r.record.Rationale})
			if r.record.Status == "superseded" && !seen[r.record.ID] {
				// The check answer lacks the refs; read the record once by its id.
				seen[r.record.ID] = true
				if full, err := e.d.Adj.Show(ctx, e.AdjRoot(), r.record.ID); err == nil && full.Status == "superseded" {
					superseded[r.record.ID] = *full
				}
			}
		}
	}
	if len(entries) == 0 && len(unavailable) == 0 && len(absent) == 0 {
		return nil, nil
	}

	ids := make([]int, 0, len(entries))
	for id := range entries {
		ids = append(ids, id)
	}
	slices.Sort(ids)
	current := currentOwnerAnswers(append(slices.Clone(ownerAnswers(decisions)), run...))
	hits := []string{"These records are cited in the slice, the owner decisions or an earlier role report. ork read them in the project's main checkout; the worktree's own copy may not hold them, so adj check in the worktree can say not found for them.\n"}
	for _, id := range ids {
		en := entries[id]
		label := en.status
		if en.key != "" {
			label = "key " + en.key + ", " + en.status
		}
		hit := fmt.Sprintf("- adj %d (%s): %s", id, label, en.title)
		// A later owner answer for the key supersedes the record unless it cites
		// the record's id or repeats its decision (a record filed from the answer).
		// When the owner line's own record is superseded too, the record that
		// replaced it is the current answer, so it is not marked (S1810 review).
		a, named := current[en.key]
		lineID, _ := strconv.Atoi(a.adjID)
		lineSuperseded := entries[lineID].status == "superseded"
		_, _, isOlder := currentAnswerOlderThanRecord(a, check)
		if named && !lineSuperseded && !isOlder && a.adjID != strconv.Itoa(id) && !a.sameAnswer(en.decision) {
			hit += " (superseded by the owner answer below: " + a.answer + " (current))"
		}
		if en.status == "decided" {
			hit += "\n  Decision: " + indentContinuation(en.decision) + "\n  Rationale: " + indentContinuation(en.rationale)
		}
		hits = append(hits, hit)
	}
	slices.Sort(absent)
	for _, id := range absent {
		hits = append(hits, fmt.Sprintf("- adj %d: not found in this project's decision log", id))
	}
	if remindProposed {
		for _, en := range entries {
			if en.status == "decided" {
				hits = append(hits, proposedReminderLine)
				break
			}
		}
	}
	recs := make([]adjcli.Record, 0, len(superseded))
	for _, id := range ids {
		if r, ok := superseded[id]; ok {
			recs = append(recs, r)
		}
	}
	return decisionKeysSection("Cited decisions", hits, unavailable), recs
}

const (
	supersededCitationsIntro = "These docs lines cite a superseded decision that this slice cites, or a slice in its refs (S1651, adj 1112). Check that each still holds after this slice; rewrite a line that states the old decision."
	supersededCitationsCap   = 40
	supersededLineChars      = 160
)

var supersededSliceID = regexp.MustCompile(`^S[0-9]+$`)

// supersededCitationsSection lists the lines of the .md files under the
// worktree's docs/ that cite a superseded adj record in recs or a slice in its
// refs, other than item (S1651, *proposed*, adj 1112). Matching is by whole
// word: "adj 797" does not match "adj 7970", "S777" does not match "S7770".
// It lists at most supersededCitationsCap lines and counts the rest. A file
// that cannot be read is left out. It returns nil when no line matches.
func supersededCitationsSection(worktree, item string, recs []adjcli.Record) *BriefSection {
	var tokens []string
	var patterns []*regexp.Regexp
	addToken := func(token, pattern string) {
		if slices.Contains(tokens, token) {
			return
		}
		tokens = append(tokens, token)
		patterns = append(patterns, regexp.MustCompile(pattern))
	}
	for _, rec := range recs {
		addToken(fmt.Sprintf("adj %d", rec.ID), fmt.Sprintf(`adj %d\b`, rec.ID))
		for _, ref := range rec.Refs {
			if supersededSliceID.MatchString(ref) && ref != item {
				addToken(ref, `\b`+regexp.QuoteMeta(ref)+`\b`)
			}
		}
	}
	if len(tokens) == 0 {
		return nil
	}
	root := filepath.Join(worktree, "docs")
	var files []string
	_ = filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err == nil && d.Type().IsRegular() && strings.HasSuffix(path, ".md") {
			files = append(files, path)
		}
		return nil
	})
	rel := func(path string) string {
		r, err := filepath.Rel(worktree, path)
		if err != nil {
			return filepath.ToSlash(path)
		}
		return filepath.ToSlash(r)
	}
	slices.SortFunc(files, func(a, b string) int { return strings.Compare(rel(a), rel(b)) })
	var lines []string
	for _, file := range files {
		text, err := readDecisionKeyFile(file)
		if err != nil {
			continue
		}
		for n, line := range strings.Split(text, "\n") {
			if !slices.ContainsFunc(patterns, func(p *regexp.Regexp) bool { return p.MatchString(line) }) {
				continue
			}
			line = strings.TrimSpace(line)
			if r := []rune(line); len(r) > supersededLineChars {
				line = string(r[:supersededLineChars])
			}
			lines = append(lines, fmt.Sprintf("%s:%d: %s", rel(file), n+1, line))
		}
	}
	if len(lines) == 0 {
		return nil
	}
	body := supersededCitationsIntro + "\n\n"
	if len(lines) > supersededCitationsCap {
		more := len(lines) - supersededCitationsCap
		lines = append(lines[:supersededCitationsCap], fmt.Sprintf("%d more lines are not listed; search docs/ for %s.", more, strings.Join(tokens, " and ")))
	}
	return &BriefSection{Title: "Superseded citations", Body: body + strings.Join(lines, "\n")}
}

// indentContinuation keeps a multi-line value under its list entry.
func indentContinuation(s string) string {
	return strings.ReplaceAll(strings.TrimSpace(s), "\n", "\n  ")
}

// SpecKey is one adj record a slice cites, without its decision or rationale
// (S805, adj 822, roles.spec-view-brief). resolveSpecCites fills its
// unexported decision field from the record, so specResolved.lines can use it
// when building spec briefs (S1390, adj 1002).
type SpecKey struct {
	ID       int    `json:"id"`
	Key      string `json:"key"`
	Status   string `json:"status"`
	Title    string `json:"title"`
	decision string
}

// SpecView is one slice's sections and the status of every adj key they cite.
// It has no decision field and no rationale field.
type SpecView struct {
	ID         string              `json:"id"`
	Title      string              `json:"title"`
	Sections   []slicercli.Section `json:"sections"`
	Boundary   string              `json:"boundary"`
	Keys       []SpecKey           `json:"keys"`
	Missing    []string            `json:"missing,omitempty"`
	Unreadable []string            `json:"unreadable,omitempty"`
	// ProposedDecided lists Implement lines that say proposed (S881) or held
	// (S982) while citing a decided record.
	ProposedDecided []string `json:"proposed_decided,omitempty"`
	// DependencyDecisions lists the uncited decided records that ref a direct
	// dependency of the slice (S1184, adj 1298), without their decision text.
	DependencyDecisions []string `json:"dependency_decisions,omitempty"`
	// NoDecisionLog is true when no lookup ran because the project has no
	// decision log (S1629, *proposed*): Keys is then empty.
	NoDecisionLog bool `json:"no_decision_log,omitempty"`
}

// specResolved is the citation scan shared by the brief section and the spec view.
type specResolved struct {
	plural          bool
	keys            []SpecKey
	missing         []string
	unreadable      []string
	proposedDecided []string // S881: advisory Implement-line findings.
	dependency      []dependencyDecision
}

// SpecCitedDecisions is the key-status section for a spec draft or spec check
// brief (S805, adj 822). raw is one slicer show object or an array of them.
// A found record is one line, with no decision and no rationale. A failed read
// stays advisory. It returns nil when the text cites nothing, no dependency
// decision qualifies and every read worked.
func SpecCitedDecisions(raw []byte, check func(string) (string, *adjcli.Record, error), show func(int) (*adjcli.Record, error), reads ...SpecDependencyReads) *BriefSection {
	resolved, _, err := resolveSpecCites(raw, check, show, reads...)
	if err != nil {
		return decisionKeysSection("Cited decisions", []string{specCiteIntro(false)}, []string{"slice text could not be read"})
	}
	return resolved.section()
}

// SpecViewOf reads one slice from raw and resolves the keys it cites. A nil
// check and show mean the project has no decision log: no lookup runs, Keys is
// empty and NoDecisionLog is true (S1629, *proposed*).
func SpecViewOf(raw []byte, check func(string) (string, *adjcli.Record, error), show func(int) (*adjcli.Record, error), reads ...SpecDependencyReads) (SpecView, error) {
	detail, err := specOne(raw)
	if err != nil {
		return SpecView{}, err
	}
	sections := detail.Slice.Sections
	if sections == nil {
		sections = []slicercli.Section{}
	}
	if check == nil && show == nil {
		return SpecView{
			ID: detail.Slice.ID, Title: detail.Slice.Title,
			Sections: sections, Boundary: detail.Slice.Boundary,
			Keys: []SpecKey{}, NoDecisionLog: true,
		}, nil
	}
	resolved, _, err := resolveSpecCites(raw, check, show, reads...)
	if err != nil {
		return SpecView{}, err
	}
	keys := resolved.keys
	if keys == nil {
		keys = []SpecKey{}
	}
	return SpecView{
		ID: detail.Slice.ID, Title: detail.Slice.Title,
		Sections: sections, Boundary: detail.Slice.Boundary,
		Keys: keys, Missing: resolved.missing, Unreadable: resolved.unreadable,
		ProposedDecided:     resolved.proposedDecided,
		DependencyDecisions: resolved.dependencyLines(false),
	}, nil
}

// SpecText prints one slice's sections, a boundary that holds more than its
// label, and the cited-key lines. It skips a section with an empty body and a
// boundary that holds only the label. There is no line cap.
// S974 reports when every section is empty or the slice has no sections.
func SpecText(root string, raw []byte, check func(string) (string, *adjcli.Record, error), show func(int) (*adjcli.Record, error), reads ...SpecDependencyReads) (string, error) {
	detail, err := specOne(raw)
	if err != nil {
		return "", err
	}
	var b strings.Builder
	for _, sec := range detail.Slice.Sections {
		if strings.TrimSpace(sec.Body) == "" {
			continue
		}
		if b.Len() > 0 {
			b.WriteByte('\n')
		}
		fmt.Fprintf(&b, "## %s\n\n%s\n", sec.Heading, strings.TrimSpace(sec.Body))
	}
	if b.Len() == 0 {
		id := detail.ID
		if id == "" {
			id = detail.Slice.ID
		}
		if len(detail.Slice.Sections) == 0 {
			fmt.Fprintf(&b, "%s: the slice has no sections.\n", id)
		} else {
			headings := make([]string, 0, len(detail.Slice.Sections))
			for _, sec := range detail.Slice.Sections {
				headings = append(headings, sec.Heading)
			}
			fmt.Fprintf(&b, "%s: no section of the slice has text (empty: %s).\n", id, strings.Join(headings, ", "))
		}
	}
	if specBoundaryText(detail.Slice.Boundary) != "" {
		if b.Len() > 0 {
			b.WriteByte('\n')
		}
		b.WriteString(strings.TrimSpace(detail.Slice.Boundary))
		b.WriteByte('\n')
	}
	if cited := specTextCited(root, raw, check, show, reads...); cited != "" {
		if b.Len() > 0 {
			b.WriteByte('\n')
		}
		b.WriteString(cited)
	}
	return b.String(), nil
}

// specTextIntro is the ork api spec command's own one-line intro (S835,
// adj 863, api.spec-intro), in place of the brief's specCiteIntro.
const specTextIntro = "Each line is an adj key or record this slice cites and its status when this command ran.\n"

// specTextCited is the Cited decisions section of the ork api spec text view
// (S835, adj 863). It opens with specTextIntro, and the advisory sentence
// precedes only the dependency lines; check-incomplete lines stay. It returns ""
// when the slice cites nothing, no dependency decision qualifies and every read
// worked.
func specTextCited(root string, raw []byte, check func(string) (string, *adjcli.Record, error), show func(int) (*adjcli.Record, error), reads ...SpecDependencyReads) string {
	if check == nil && show == nil {
		return specTextNoLog(root, raw)
	}
	resolved, _, err := resolveSpecCites(raw, check, show, reads...)
	if err != nil {
		return "## Cited decisions\n\n" + specTextIntro + "\nCheck incomplete: slice text could not be read.\n"
	}
	if len(resolved.keys) == 0 && len(resolved.missing) == 0 && len(resolved.unreadable) == 0 && len(resolved.dependency) == 0 {
		return ""
	}
	var b strings.Builder
	b.WriteString("## Cited decisions\n\n")
	b.WriteString(specTextIntro)
	for _, line := range resolved.lines(false) {
		b.WriteString(line + "\n")
	}
	for _, item := range resolved.unreadable {
		b.WriteString("\nCheck incomplete: " + item + ".\n")
	}
	if len(resolved.dependency) > 0 {
		b.WriteString("\n" + dependencyDecisionIntro + "\n")
		for _, line := range resolved.dependencyLines(false) {
			b.WriteString("- " + line + "\n")
		}
	}
	return b.String()
}

// specTextNoLog is the Cited decisions section of the ork api spec text view
// in a project with no decision log (S1629, *proposed*). It runs the citation
// scan of resolveSpecCites with no lookups and returns "" when the slice cites
// no key and no number. A key match that is a Go code name under root or a
// wire method name is not a cite, as in the lookup path (S1668, *proposed*).
func specTextNoLog(root string, raw []byte) string {
	details, err := specDetails(raw)
	if err != nil {
		return ""
	}
	text := specCitationText(details)
	cites := false
	for _, num := range decisionIDs(outsideCodeSpans(text)) {
		if id, _ := strconv.Atoi(num); id > 0 {
			cites = true
			break
		}
	}
	if !cites {
		for _, match := range pathKeyMatches(text) {
			if adjKeyCandidate(match[1]) && !codeName(root, match[1]) && !IsWireMethod(match[1]) {
				cites = true
				break
			}
		}
	}
	if !cites {
		return ""
	}
	return "## Cited decisions\n\nThis project has no decision log (.adjudicate.json), so cited keys were not looked up.\n"
}

// specBoundaryText returns boundary with a leading "**Not in this slice:**"
// label removed. It trims space, removes that label, and trims again. A
// boundary with no label is returned unchanged apart from the trim.
func specBoundaryText(boundary string) string {
	text := strings.TrimSpace(boundary)
	text = strings.TrimPrefix(text, "**Not in this slice:**")
	return strings.TrimSpace(text)
}

func specCiteIntro(plural bool) string {
	subject := "this slice cites"
	if plural {
		subject = "these slices cite"
	}
	return "These lines are the status of every adj key " + subject + ". The section text is in the Slice JSON above. The role does not run slicer show for a listed slice or adj check or adj show for a listed key or record.\n"
}

// decisionLabel returns the first line of the trimmed decision, cut to 200
// runes with "..." appended when it was longer (S1390, adj 1002, brief-line).
// It returns "" when the decision is empty.
func decisionLabel(decision string) string {
	trimmed := strings.TrimSpace(decision)
	if trimmed == "" {
		return ""
	}
	lines := strings.SplitN(trimmed, "\n", 2)
	first := lines[0]
	if runes := []rune(first); len(runes) > 200 {
		return string(runes[:200]) + "..."
	}
	return first
}

// lines returns the one line per resolved key and per missing key, in order,
// with no intro and no advisory. When withDecision is true and the record
// is decided with a non-empty decision, the status part reads
// "decided: LABEL" (S1390, adj 1002).
func (r specResolved) lines(withDecision bool) []string {
	var out []string
	for _, key := range r.keys {
		status := key.Status
		if withDecision && key.Status == "decided" {
			if label := decisionLabel(key.decision); label != "" {
				status = "decided: " + label
			}
		}
		if key.Key != "" {
			out = append(out, fmt.Sprintf("- adj %d (key %s, %s): %s", key.ID, key.Key, status, key.Title))
			continue
		}
		out = append(out, fmt.Sprintf("- adj %d (%s): %s", key.ID, status, key.Title))
	}
	for _, key := range r.missing {
		out = append(out, "- "+key+": not found")
	}
	return out
}

// dependencyLines returns the dependency-decision lines in order. withLabel
// adds the decision's first line, which only the brief shows.
func (r specResolved) dependencyLines(withLabel bool) []string {
	var out []string
	for _, d := range r.dependency {
		out = append(out, d.line(withLabel))
	}
	return out
}

func (r specResolved) section() *BriefSection {
	if len(r.keys) == 0 && len(r.missing) == 0 && len(r.unreadable) == 0 && len(r.proposedDecided) == 0 && len(r.dependency) == 0 {
		return nil
	}
	hits := append([]string{specCiteIntro(r.plural)}, r.lines(true)...)
	for _, line := range r.proposedDecided {
		hits = append(hits, "- "+line)
	}
	if len(r.dependency) > 0 {
		// A leading newline sets the sentence apart from the bullet above it;
		// the intro line before the first bullet already ends with one.
		sentence := dependencyDecisionIntro
		if len(hits) > 1 {
			sentence = "\n" + sentence
		}
		hits = append(hits, sentence)
		for _, line := range r.dependencyLines(true) {
			hits = append(hits, "- "+line)
		}
	}
	return decisionKeysSection("Cited decisions", hits, r.unreadable)
}

func specDetails(raw []byte) ([]slicercli.Detail, error) {
	raw = bytes.TrimSpace(raw)
	if len(raw) == 0 {
		return nil, fmt.Errorf("slicer show: invalid JSON")
	}
	if raw[0] == '[' {
		var details []slicercli.Detail
		if err := json.Unmarshal(raw, &details); err != nil {
			return nil, fmt.Errorf("slicer show: invalid JSON")
		}
		return details, nil
	}
	var detail slicercli.Detail
	if err := json.Unmarshal(raw, &detail); err != nil {
		return nil, fmt.Errorf("slicer show: invalid JSON")
	}
	return []slicercli.Detail{detail}, nil
}

func specOne(raw []byte) (slicercli.Detail, error) {
	details, err := specDetails(raw)
	if err != nil {
		return slicercli.Detail{}, err
	}
	if len(details) != 1 || details[0].Slice == nil {
		id := "item"
		if len(details) == 1 && details[0].ID != "" {
			id = details[0].ID
		}
		return slicercli.Detail{}, fmt.Errorf("%s has no slice", id)
	}
	return details[0], nil
}

func specCitationText(details []slicercli.Detail) string {
	var b strings.Builder
	for _, detail := range details {
		if detail.Slice == nil {
			continue
		}
		b.WriteString(strings.Join(detail.Slice.Lead, "\n"))
		b.WriteString("\n" + detail.Slice.Boundary)
		for _, section := range detail.Slice.Sections {
			b.WriteString("\n" + section.Body)
		}
	}
	return b.String()
}

func resolveSpecCites(raw []byte, check func(string) (string, *adjcli.Record, error), show func(int) (*adjcli.Record, error), reads ...SpecDependencyReads) (specResolved, []slicercli.Detail, error) {
	details, err := specDetails(raw)
	if err != nil {
		return specResolved{}, nil, err
	}
	text := specCitationText(details)
	entries := map[int]SpecKey{}
	var unreadable []string
	var absent []string
	seen := map[int]bool{}
	// Ids inside backticks are fixture text and not read; keys use the full text (S1061, adj 989).
	for _, num := range decisionIDs(outsideCodeSpans(text)) {
		id, _ := strconv.Atoi(num)
		if id <= 0 || seen[id] {
			continue
		}
		seen[id] = true
		record, err := show(id)
		if err != nil {
			if adjRecordNotFound(err) {
				absent = append(absent, "adj "+num)
				continue
			}
			unreadable = append(unreadable, "adj "+num+" could not be read")
			continue
		}
		if record == nil {
			unreadable = append(unreadable, "adj "+num+" could not be read")
			continue
		}
		if record.ID > 0 {
			id = record.ID
		}
		entries[id] = SpecKey{ID: id, Key: record.Key, Status: record.Status, Title: record.Title, decision: record.Decision}
	}
	var cited []string
	seenKeys := map[string]bool{}
	for _, match := range pathKeyMatches(text) {
		key := match[1]
		if seenKeys[key] || !adjKeyCandidate(key) {
			continue
		}
		seenKeys[key] = true
		state, record, err := check(key)
		if errors.Is(err, ErrCodeName) {
			// A code name such as watch.touch is not a missing key (S993).
			continue
		}
		if err == nil && record == nil && IsWireMethod(key) {
			// A wire method name adj does not find is not a missing key (adj 861).
			continue
		}
		cited = append(cited, key)
		if err != nil {
			unreadable = append(unreadable, "adj key "+key+" could not be read")
			continue
		}
		if record == nil {
			continue
		}
		id := record.ID
		keyName := record.Key
		if keyName == "" {
			keyName = key
		}
		status := record.Status
		if status == "" {
			status = state
		}
		if old, ok := entries[id]; ok {
			if old.Key == "" {
				old.Key = keyName
			}
			if old.Status == "" {
				old.Status = status
			}
			if old.Title == "" {
				old.Title = record.Title
			}
			if old.decision == "" {
				old.decision = record.Decision
			}
			entries[id] = old
			continue
		}
		entries[id] = SpecKey{ID: id, Key: keyName, Status: status, Title: record.Title, decision: record.Decision}
	}
	onRecord := map[string]bool{}
	for _, key := range entries {
		if key.Key != "" {
			onRecord[key.Key] = true
		}
	}
	var missing []string
	for _, key := range cited {
		if !onRecord[key] && !slices.Contains(unreadable, "adj key "+key+" could not be read") {
			missing = append(missing, key)
		}
	}
	missing = append(missing, absent...)
	ids := make([]int, 0, len(entries))
	for id := range entries {
		ids = append(ids, id)
	}
	slices.Sort(ids)
	keys := make([]SpecKey, 0, len(ids))
	for _, id := range ids {
		keys = append(keys, entries[id])
	}
	var lines []decisionLine
	for _, detail := range details {
		if detail.Slice == nil {
			continue
		}
		for _, section := range detail.Slice.Sections {
			if section.Heading != "Implement" {
				continue
			}
			for _, line := range strings.Split(section.Body, "\n") {
				if text := strings.TrimSpace(line); text != "" {
					lines = append(lines, decisionLine{path: detail.Slice.ID + " Implement", text: text})
				}
			}
		}
	}
	var proposedDecided []string
	flagCite := func(prefix string, cite proposedCite) {
		seen := map[int]bool{}
		flag := func(entry SpecKey) {
			if entry.Status != "decided" || seen[entry.ID] {
				return
			}
			seen[entry.ID] = true
			label := "no key"
			if entry.Key != "" {
				label = "key " + entry.Key
			}
			text := cite.text
			if runes := []rune(text); len(runes) > 200 {
				text = string(runes[:200]) + "..."
			}
			proposedDecided = append(proposedDecided, fmt.Sprintf("%s text cites decided adj %d (%s) in %s: %s", prefix, entry.ID, label, cite.path, text))
		}
		for _, id := range cite.ids {
			flag(entries[id])
		}
		for _, key := range cite.keys {
			for _, entry := range keys {
				if entry.Key == key {
					flag(entry)
				}
			}
		}
	}
	for _, cite := range proposedStepCites(lines) {
		flagCite("Proposed", cite)
	}
	for _, cite := range heldCitedLines(lines) {
		flagCite("Held", cite)
	}
	var dependency []dependencyDecision
	if len(reads) > 0 {
		// A record the section lists, or cites and could not read, is not listed
		// as uncited: a number cite is in seen, and a key cite is in cited.
		listed := func(r adjcli.Record) bool {
			return seen[r.ID] || (r.Key != "" && slices.Contains(cited, r.Key))
		}
		var depUnreadable []string
		dependency, depUnreadable = dependencyDecisions(details, listed, reads[0])
		unreadable = append(unreadable, depUnreadable...)
	}
	return specResolved{plural: len(details) > 1, keys: keys, missing: missing, unreadable: unreadable, proposedDecided: proposedDecided, dependency: dependency}, details, nil
}
