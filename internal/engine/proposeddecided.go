// SPDX-License-Identifier: GPL-3.0-or-later

package engine

import (
	"context"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"

	"github.com/squalor-xyz/ork/internal/adjcli"
)

var proposedWord = regexp.MustCompile(`(?i)\bproposed\b`)

// The backticked text a step replaces or adds after or before is the old text,
// so a record it cites is not cited by the new text (S927).
//
// S1381: starts, ends, remove, drop and delete also locate or name old text,
// and an optional "the" may stand between the keyword and the backtick.
var insertionQuote = regexp.MustCompile("(?i)\\b(?:replace|change|after|before|starts|ends|remove|drop|delete)\\s+(?:the\\s+)?`[^`]*`")

// S1381: a double-quoted span right after these words is existing text the step
// locates or replaces, so a record it cites is not cited by the new text.
// S1360: such as, for example, for instance and e.g. introduce an example, which
// is not new text either; an optional comma or colon may follow the keyword.
var anchorQuote = regexp.MustCompile(`(?i)\b(?:(?:starts|ends|replace|change|after|before|remove|drop|delete)(?:\s+with)?|(?:such\s+as|for\s+example|for\s+instance|e\.g\.)[,:]?)\s+"[^"]*"`)

// S1381: "No *Proposed* marker" says the text is not proposed.
// S1360: a step that removes or deletes the marker ("Drop the *Proposed* marker")
// does not say proposed either.
var negatedProposed = regexp.MustCompile(`(?i)\b(?:(?:no|not|without)\s+|(?:remove|removes|drop|drops|delete|deletes)\s+(?:the\s+)?)\*?proposed\b`)

var sliceMarkerID = regexp.MustCompile(`\bS[0-9]+\b`)
var sliceMarkerAdj = regexp.MustCompile(`(?i)\badj\b`)
var sliceMarkerDecision = regexp.MustCompile(`(?i)\bdecision\b`)

// S1219: A parenthesized group that names a slice and says proposed but
// cites no record (adj/decision) is a marker that the *proposed* slice
// named is proposed, not the record cited elsewhere in the sentence.
var sliceMarkerGroup = regexp.MustCompile(`\([^()]*\)`)

// withoutSliceMarkers replaces every parenthesized group (no nesting) that
// names a slice id, says proposed, and cites neither adj nor decision with
// a space (S1219, proposed).
func withoutSliceMarkers(text string) string {
	return sliceMarkerGroup.ReplaceAllStringFunc(text, func(match string) string {
		if proposedWord.MatchString(match) && sliceMarkerID.MatchString(match) && !sliceMarkerAdj.MatchString(match) && !sliceMarkerDecision.MatchString(match) {
			return " "
		}
		return match
	})
}

func withoutInsertionQuotes(text string) string {
	text = insertionQuote.ReplaceAllStringFunc(text, func(match string) string {
		before, _, _ := strings.Cut(match, "`")
		return before
	})
	return anchorQuote.ReplaceAllStringFunc(text, func(match string) string {
		before, _, _ := strings.Cut(match, `"`)
		return before
	})
}

// proposedCite is an added line that says proposed and cites adj records, by
// id (adj N, decision N) or by key (adj KEY).
type proposedCite struct {
	path, text string
	ids        []int
	keys       []string
}

// withoutCitedKeys drops the key from each citation, so a word inside a key
// (adj a.proposed-key) is not read as the word on the line.
func withoutCitedKeys(text string) string {
	var b strings.Builder
	last := 0
	for _, m := range decisionCitation.FindAllStringSubmatchIndex(text, -1) {
		b.WriteString(text[last:m[2]])
		last = m[3]
	}
	b.WriteString(text[last:])
	return decisionPathKey.ReplaceAllString(b.String(), "")
}

// proposedSentences keeps sentences that say proposed outside cited keys (S944),
// and outside slice markers removed by withoutSliceMarkers (S1219).
// A sentence ends at '.', '!' or '?' followed by whitespace; keep the mark.
func proposedSentences(text string) []string {
	var out []string
	keep := func(sentence string) {
		if proposedWord.MatchString(negatedProposed.ReplaceAllString(withoutSliceMarkers(withoutCitedKeys(sentence)), "")) {
			out = append(out, sentence)
		}
	}
	start := 0
	for i, r := range text {
		if i > start && unicode.IsSpace(r) && strings.ContainsRune(".!?", rune(text[i-1])) {
			keep(text[start:i])
			start = i
		}
	}
	keep(text[start:])
	return out
}

// proposedCitedLines reads citations only from sentences that say proposed
// (S944), keeping whole lines that cite at least one record id or key.
func proposedCitedLines(lines []decisionLine) []proposedCite {
	var out []proposedCite
	for _, line := range lines {
		sentences := proposedSentences(withoutInsertionQuotes(line.text))
		if len(sentences) == 0 {
			continue
		}
		cite := proposedCite{path: line.path, text: line.text}
		for _, sentence := range sentences {
			for _, num := range decisionIDs(sentence) {
				id, err := strconv.Atoi(num)
				if err == nil && id > 0 && !slices.Contains(cite.ids, id) {
					cite.ids = append(cite.ids, id)
				}
			}
			for _, m := range decisionCitation.FindAllStringSubmatch(sentence, -1) {
				cite.keys = append(cite.keys, m[1])
			}
		}
		slices.Sort(cite.keys)
		cite.keys = slices.Compact(cite.keys)
		if len(cite.ids)+len(cite.keys) > 0 {
			out = append(out, cite)
		}
	}
	return out
}

// proposedStepCites reads the citations of a whole Implement step that says
// proposed (S1273), so a step that marks text proposed and cites a decided
// record in another sentence is flagged.
// S1360: citations are read from the step without its quoted anchors, as the
// proposed check already does, so an old paragraph's citation is not the step's.
func proposedStepCites(lines []decisionLine) []proposedCite {
	var out []proposedCite
	for _, line := range lines {
		stripped := withoutInsertionQuotes(line.text)
		if len(proposedSentences(stripped)) == 0 {
			continue
		}
		cite := proposedCite{path: line.path, text: line.text}
		for _, num := range decisionIDs(stripped) {
			id, err := strconv.Atoi(num)
			if err == nil && id > 0 && !slices.Contains(cite.ids, id) {
				cite.ids = append(cite.ids, id)
			}
		}
		for _, m := range decisionCitation.FindAllStringSubmatch(stripped, -1) {
			cite.keys = append(cite.keys, m[1])
		}
		slices.Sort(cite.keys)
		cite.keys = slices.Compact(cite.keys)
		if len(cite.ids)+len(cite.keys) > 0 {
			out = append(out, cite)
		}
	}
	return out
}

// proposedDecisionLabel is the first line of a decision, trimmed and cut to
// 80 runes with "..." when longer (S1043).
func proposedDecisionLabel(decision string) string {
	first, _, _ := strings.Cut(decision, "\n")
	first = strings.TrimSpace(first)
	if runes := []rune(first); len(runes) > 80 {
		return string(runes[:80]) + "..."
	}
	return first
}

// proposedDecidedSection flags added lines that say proposed while citing an
// adj record that adj reports decided (S738). Unavailable evidence is advisory
// and never pauses a run.
func (e *Engine) proposedDecidedSection(ctx context.Context, lines []decisionLine, unavailable []string, check func(string) decisionKeyResult) *BriefSection {
	if !e.proj.Adj {
		return nil
	}
	const title = "Proposed text cites a decided record"
	type shown struct {
		record *adjcli.Record
		err    error
	}
	shows := map[int]shown{}
	failedKeys := map[string]bool{}
	notices := slices.Clone(unavailable)
	var hits []string
	for _, cite := range proposedCitedLines(lines) {
		type flagged struct {
			id     int
			key    string
			record *adjcli.Record
		}
		var found []flagged
		for _, id := range cite.ids {
			s, ok := shows[id]
			if !ok {
				s.record, s.err = e.d.Adj.Show(ctx, e.AdjRoot(), id)
				shows[id] = s
				if s.err != nil && !adjRecordNotFound(s.err) {
					notices = append(notices, fmt.Sprintf("adj %d could not be read", id))
				}
			}
			if s.err == nil && s.record != nil && s.record.Status == "decided" {
				found = append(found, flagged{id, s.record.Key, s.record})
			}
		}
		for _, key := range cite.keys {
			r := check(key)
			if r.err != nil {
				if !failedKeys[key] {
					failedKeys[key] = true
					notices = append(notices, "adj check "+key+" could not be read")
				}
			} else if r.state == "decided" && r.record != nil {
				found = append(found, flagged{r.record.ID, key, r.record})
			}
		}
		seen := map[int]bool{}
		for _, f := range found {
			if seen[f.id] {
				continue
			}
			seen[f.id] = true
			label := fmt.Sprintf("adj %d", f.id)
			if f.key != "" {
				label += ", key " + f.key
			}
			label += ", decided"
			if decision := proposedDecisionLabel(f.record.Decision); decision != "" {
				label += ": " + decision
			}
			hit := fmt.Sprintf("- `%s`: %s (%s)", cite.path, strings.TrimSpace(cite.text), label)
			if strings.HasPrefix(f.record.Key, "tool-feedback.") {
				hit += " This tool-feedback record only files the need as a slice; it does not decide the form this line proposes, so the Proposed marker may stay."
			}
			hits = append(hits, hit)
		}
	}
	if len(hits) > 0 {
		hits = append([]string{"These added lines say proposed but cite an adj record that adj reports decided. A decided record is no longer proposed; check whether each line should state the decision instead. The decided option is shown; a tool-feedback record only decides to file the need.\n"}, hits...)
	}
	return decisionKeysSection(title, hits, notices)
}
