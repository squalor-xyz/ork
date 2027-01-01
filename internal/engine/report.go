// SPDX-License-Identifier: GPL-3.0-or-later

package engine

import (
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

	"github.com/squalor-xyz/ork/internal/runrec"
)

// ErrNoReport means the requested report cannot be read.
var ErrNoReport = errors.New("no such report")

const maxReportBytes = 64 << 10

// maxExitLogBytes caps an -exit.txt read by ReadReport (S2137, adj 1426): a
// 256 KiB event stream must print whole in ork show.
const maxExitLogBytes = 512 << 10

// maxCheckLogBytes caps a check log read for a reviewer's or gate's slicer check
// section (S1742). The `slicer check --json` block is at the end of the log, so
// a log over maxReportBytes must still be read.
const maxCheckLogBytes = 8 << 20

// ReadReport reads a regular .md file (a role report), .log file (a check
// log, S297) or -exit.txt file (a role's exit log, S1218) by its plain name in
// the run directory. Links, paths, missing files and failed reads return
// ErrNoReport. Text is sanitized for the terminal and cut at a line end when
// over 64 KiB, or over 512 KiB for an -exit.txt file (S2137, adj 1426), which
// holds a stalled codex-local round's event stream.
func ReadReport(runDir, name string) (string, error) {
	if strings.HasSuffix(name, "-exit.txt") {
		return readRunFile(runDir, name, maxExitLogBytes, "512 KiB")
	}
	return readRunFile(runDir, name, maxReportBytes, "64 KiB")
}

// readCheckLog reads a check log by its plain name in the run directory with the
// same name and file rules as ReadReport. It is cut at a line end when over
// 8 MiB (S1742).
func readCheckLog(runDir, name string) (string, error) {
	return readRunFile(runDir, name, maxCheckLogBytes, "8 MiB")
}

// readCheckLogFull reads a check log whole, with the same name and file rules
// as ReadReport but no byte cap, so roundCheckSection can filter the complete
// slicer check JSON before applying the 64 KiB display cut (S1516, *proposed*).
func readCheckLogFull(runDir, name string) (string, error) {
	return readRunFile(runDir, name, -1, "")
}

// reportSuffixes are the name endings readRunFile accepts (S1264 keeps them in
// one list, so the spec check can name them).
var reportSuffixes = []string{".md", ".log", "-exit.txt"}

// hasReportSuffix reports whether name ends in one of reportSuffixes.
func hasReportSuffix(name string) bool {
	return slices.ContainsFunc(reportSuffixes, func(s string) bool { return strings.HasSuffix(name, s) })
}

// readRunFile applies ReadReport's name and file rules and reads the named file
// with a byte cap of limit; cutLabel names the cap in the cut line.
func readRunFile(runDir, name string, limit int, cutLabel string) (string, error) {
	if filepath.Base(name) != name || !hasReportSuffix(name) {
		return "", ErrNoReport
	}
	entries, err := os.ReadDir(runDir)
	if err != nil {
		return "", ErrNoReport
	}
	for _, ent := range entries {
		if ent.Name() == name {
			if text, ok := readReport(runDir, ent, limit, cutLabel); ok {
				return text, nil
			}
			break
		}
	}
	return "", ErrNoReport
}

func readReport(dir string, ent fs.DirEntry, limit int, cutLabel string) (string, bool) {
	info, err := ent.Info()
	if err != nil || !info.Mode().IsRegular() {
		return "", false
	}
	path := filepath.Join(dir, ent.Name())
	f, err := openNoBlock(path)
	if err != nil {
		return "", false
	}
	defer f.Close()
	opened, err := f.Stat()
	current, err2 := os.Lstat(path)
	// Both the opened file and the name must still be the listed regular file.
	if err != nil || err2 != nil || !opened.Mode().IsRegular() || !current.Mode().IsRegular() || !os.SameFile(info, opened) || !os.SameFile(current, opened) {
		return "", false
	}
	var b []byte
	if limit < 0 {
		b, err = io.ReadAll(f)
	} else {
		b, err = io.ReadAll(io.LimitReader(f, int64(limit)+1))
	}
	if err != nil {
		return "", false
	}
	text := runrec.PlainText(string(b))
	if limit >= 0 && len(b) > limit {
		text = runrec.PlainText(string(b[:limit]))
		if i := strings.LastIndex(text, "\n"); i >= 0 {
			text = text[:i]
		}
		text += "\n(cut: over " + cutLabel + ")"
	}
	return text, true
}

// OwnerQuestion and Option share the persisted question shape.
type OwnerQuestion = runrec.OwnerQuestion
type Option = runrec.Option

// ToolFeedback is one advisory tool feedback line of a report (relay v12).
type ToolFeedback = runrec.ToolFeedback

// Report is what the engine reads from a role's report.
type Report struct {
	Refuted         string // reason the slice premise is false
	Outcome         string // verified outcome for the plain v13 finish step
	Ask             *OwnerQuestion
	Verdict         string // "PASS" or "FAIL" for a gate, else empty
	Passed          int    // from the Tests lines
	Failed          int
	HasTests        bool
	RelianceOnRound bool
	// IntendedRed is the count of the gate's "Intended red: N failed" lines:
	// evidence of a run that fails by design (a base-overlay revert, a Mutation
	// command or another gate probe). It is never added to Passed or Failed.
	IntendedRed int
	Key         string // optional adj decision key
	Question    string // the Owner needed section; empty for none

	ToolFeedback []ToolFeedback // at most 3 well-formed lines, advisory (relay v12)
}

// ShapeError lists every way a report breaks the shape the prompts ask for
// (role.report-shape). The owner sees it.
type ShapeError struct {
	Problems []string
	// Findings holds the lines of each owner or later finding that failed its
	// check, tag line included, as the report wrote them (S298, *proposed*).
	Findings []string
}

func (e *ShapeError) Error() string {
	return "report shape: " + strings.Join(e.Problems, "; ")
}

var decisionKey = regexp.MustCompile(`^[a-z][a-z0-9-]*(\.[a-z][a-z0-9-]*)+$`)

// decisionKeyRule states what decisionKey allows (S1222).
const decisionKeyRule = "two or more parts joined by dots, each a lowercase letter followed by lowercase letters, digits or -, such as area.topic-name (no _, capitals or spaces)"

// badDecisionKey names a key that fails decisionKey and the allowed
// characters (S1222).
func badDecisionKey(key string) string {
	return fmt.Sprintf("Decision key %q is not a lowercase dotted key: use %s", key, decisionKeyRule)
}

var testsLine = regexp.MustCompile(`(?m)^(?:(?:[-*+]|\d+[.)])[ \t]+)?Tests: (\d+) passed, (\d+) failed(?:[ \t]+(\(.*\)))?\r?$`)

// testsLineMatches returns the Tests lines in text whose optional note is
// one balanced parenthesized group: the note's opening parenthesis first
// balances at the end of the line, nested parentheses included, so prose
// between two groups (adj 1546) does not count as a note.
func testsLineMatches(text string) [][]string {
	var out [][]string
	for _, m := range testsLine.FindAllStringSubmatch(text, -1) {
		if len(m) > 3 && m[3] != "" && (len(m[3]) < 3 || !balancedParens(m[3][1:len(m[3])-1])) {
			continue
		}
		out = append(out, m)
	}
	return out
}

func balancedParens(s string) bool {
	depth := 0
	for _, r := range s {
		switch r {
		case '(':
			depth++
		case ')':
			depth--
			if depth < 0 {
				return false
			}
		}
	}
	return depth == 0
}

func hasTestsLine(text string) bool {
	return len(testsLineMatches(text)) > 0
}

// adj 635 and adj 636 allow a gate's reliance line, including a list marker.
var relianceLine = regexp.MustCompile(`(?m)^(?:(?:[-*+]|\d+[.)])[ \t]+)?Tests: relied on ork round results\r?$`)

// adj 658 lets a gate report a base-overlay revert run that fails by design on
// its own line, apart from the Tests line. Same list marker form and strict
// whole-line match, but unlike testsLine it takes no trailing note (adj 636).
var intendedRedLine = regexp.MustCompile(`(?m)^(?:(?:[-*+]|\d+[.)])[ \t]+)?Intended red: (\d+) failed\r?$`)

var outcomeLine = regexp.MustCompile(`(?m)^Outcome:([^\r\n]*)\r?$`)

const ownerHeading = "## Owner needed"

// toolFeedbackPrefix starts a tool feedback line of a role's report (relay v12,
// adj 325 relay.tool-feedback).
const toolFeedbackPrefix = "tool feedback:"

// toolFeedbackLine is one well-formed tool feedback line, in the run report's
// shape: the number and the role come first, every value but evidence holds no
// "|", and evidence is last and takes the rest of the line.
var toolFeedbackLine = regexp.MustCompile(`^tool feedback: \d+\. [a-z][a-z-]*\s*\|\s*tool: ([^|]+)\s*\|\s*kind: (friction|feature|deterministic-check)\s*\|\s*proposal: ([^|]+)\s*\|\s*evidence: (.+)$`)

var toolFeedbackContinuation = regexp.MustCompile(`^\d+\.\s+[a-z][a-z-]*\s*\|\s*tool:`)

// listMarker is a bullet or a number that starts a list item.
var listMarker = regexp.MustCompile(`^(?:[-*+]|\d+[.)])\s+`)

// undressToolFeedback trims a line and takes off a leading list marker and
// surrounding backticks, which a role may put around a tool feedback line.
func undressToolFeedback(line string) string {
	s := strings.TrimSpace(line)
	s = strings.TrimSpace(listMarker.ReplaceAllString(s, ""))
	if strings.HasPrefix(s, "`") {
		s = strings.TrimSpace(strings.Trim(s, "`"))
	}
	return s
}

// splitToolFeedback removes every line that starts with "tool feedback:" from
// a role's report and returns the rest with up to runrec.MaxToolFeedback
// well-formed entries, in report order, each with the reporting role. Tool
// feedback is advisory: it is not a finding and no check reads it, so a
// malformed line, a surplus line and "tool feedback: none" are dropped without
// a shape error.
// A numbered continuation after a feedback line is read as prefixed feedback;
// blank lines do not interrupt that sequence (S955).
func splitToolFeedback(role, text string) (string, []ToolFeedback) {
	if !strings.Contains(text, toolFeedbackPrefix) {
		return text, nil
	}
	var kept []string
	var found []ToolFeedback
	previousFeedback := false
	for _, line := range strings.Split(text, "\n") {
		trimmed := undressToolFeedback(line)
		if previousFeedback && toolFeedbackContinuation.MatchString(strings.TrimSpace(line)) {
			trimmed = toolFeedbackPrefix + " " + strings.TrimSpace(line)
		}
		if !strings.HasPrefix(trimmed, toolFeedbackPrefix) {
			kept = append(kept, line)
			if strings.TrimSpace(line) != "" {
				previousFeedback = false
			}
			continue
		}
		previousFeedback = true
		m := toolFeedbackLine.FindStringSubmatch(runrec.PlainText(trimmed))
		if m == nil || len(found) >= runrec.MaxToolFeedback {
			continue
		}
		f := ToolFeedback{Role: role, Tool: strings.TrimSpace(m[1]), Kind: m[2], Proposal: strings.TrimSpace(m[3]), Evidence: strings.TrimSpace(m[4])}
		if f.Tool != "" && f.Proposal != "" {
			found = append(found, f)
		}
	}
	return strings.Join(kept, "\n"), found
}

// noReportProblem returns the single problem for a Tests-needing role whose
// text holds none of its required lines, or ok false when at least one is
// present. The list names only what the role requires, in verdict, outcome,
// Tests, Owner needed order.
func noReportProblem(role string, finish bool, text string, needsOutcome bool) (string, bool) {
	if !(((role == RoleImplementer || role == RolePart) && !finish) || role == RoleGate) {
		return "", false
	}
	var required []string
	hasRequired := false
	if role == RoleGate {
		required = append(required, `"VERDICT: PASS" or "VERDICT: FAIL"`)
		first, _, _ := strings.Cut(text, "\n")
		if first = strings.TrimSuffix(first, "\r"); first == "VERDICT: PASS" || first == "VERDICT: FAIL" {
			hasRequired = true
		}
	}
	if role == RoleImplementer && !finish && needsOutcome {
		required = append(required, `"Outcome: ..."`)
		if len(outcomeLine.FindAllStringSubmatch(text, -1)) > 0 {
			hasRequired = true
		}
	}
	required = append(required, `"Tests: N passed, M failed"`)
	if len(testsLineMatches(text)) > 0 || (role == RoleGate && relianceLine.MatchString(text)) {
		hasRequired = true
	}
	required = append(required, `"## Owner needed"`)
	if _, found := ownerBody(text); found {
		hasRequired = true
	}
	if hasRequired {
		return "", false
	}
	list := strings.Join(required, ", ")
	var nonBlank []string
	for _, line := range strings.Split(text, "\n") {
		if strings.TrimSpace(line) != "" {
			nonBlank = append(nonBlank, strings.TrimSpace(line))
		}
	}
	if len(nonBlank) == 0 {
		return "no report found: the text ork read is empty, so it has none of the required lines: " + list, true
	}
	return fmt.Sprintf("no report found: the text ork read (non-blank lines: %d, first: %s) has none of the required lines: %s", len(nonBlank), quoteLine(nonBlank[0]), list), true
}

// CheckReport checks a role's report against the shape the prompts ask for:
// the gate's first line, a Tests line from the implementer and the gate, and
// a final Owner needed section from every role. finish is the implementer's
// finish step, which needs no Tests line. The architect needs only the shared
// Owner needed section; its whole report is findings context (adj 150).
// The gate alone may add an "Intended red: N failed" line for a run that fails
// by design (a base-overlay revert, a Mutation command or another gate probe;
// adj 658). It is read into Report.IntendedRed, adds nothing to the Tests counts
// and never refuses a PASS.
// Tool feedback lines are read out of the report first (splitToolFeedback) and
// never count toward the shape. A shape error is a *ShapeError.
// An unstructured body stays a free-text Question here; the role round refuses
// it on the first attempt (adj 905, S956).
// S955 reads every Owner needed section, removes known report and fence lines,
// and recognizes common single-line ways of saying none before parsing questions.
// needsOutcome, when true, requires one non-empty Outcome line from a plain
// v13 implementer. Older contracts, split leads and slivers do not require it.
func CheckReport(role string, finish bool, text string, needsOutcome ...bool) (*Report, error) {
	var rep Report
	var problems []string
	text, rep.ToolFeedback = splitToolFeedback(role, text)
	noReport, isNoReport := "", false
	if len(needsOutcome) > 0 {
		noReport, isNoReport = noReportProblem(role, finish, text, needsOutcome[0])
	} else {
		noReport, isNoReport = noReportProblem(role, finish, text, false)
	}
	if role == RoleImplementer || role == RoleReviewer {
		count := 0
		for _, line := range strings.Split(text, "\n") {
			if strings.HasPrefix(line, "Refuted:") {
				count++
				rep.Refuted = strings.TrimSpace(strings.TrimPrefix(line, "Refuted:"))
			}
		}
		if count > 1 || (count == 1 && rep.Refuted == "") {
			problems = append(problems, "need at most one non-empty Refuted: line")
		}
	}
	if role == RoleImplementer && !finish && len(needsOutcome) > 0 && needsOutcome[0] {
		matches := outcomeLine.FindAllStringSubmatch(text, -1)
		if len(matches) != 1 || strings.TrimSpace(matches[0][1]) == "" {
			if !isNoReport {
				problems = append(problems, "need exactly one non-empty Outcome: line")
			}
		} else {
			rep.Outcome = strings.TrimSpace(matches[0][1])
		}
	}

	if role == RoleGate {
		first, _, _ := strings.Cut(text, "\n")
		switch first = strings.TrimSuffix(first, "\r"); first {
		case "VERDICT: PASS":
			rep.Verdict = "PASS"
		case "VERDICT: FAIL":
			rep.Verdict = "FAIL"
		default:
			if !isNoReport {
				problems = append(problems, `the first line must be exactly "VERDICT: PASS" or "VERDICT: FAIL"`)
			}
		}
	}

	if ((role == RoleImplementer || role == RolePart) && !finish) || role == RoleGate {
		matches := testsLineMatches(text)
		if role == RoleGate && relianceLine.MatchString(text) {
			rep.RelianceOnRound = true
			rep.HasTests = true
		}
		if len(matches) == 0 && !rep.HasTests && !isNoReport {
			problems = append(problems, `missing the required "Tests: N passed, M failed" line`)
		}
		for _, m := range matches {
			p, _ := strconv.Atoi(m[1])
			f, _ := strconv.Atoi(m[2])
			rep.Passed += p
			rep.Failed += f
			rep.HasTests = true
		}
	}

	if role == RoleGate {
		for _, m := range intendedRedLine.FindAllStringSubmatch(text, -1) {
			n, _ := strconv.Atoi(m[1])
			rep.IntendedRed += n
		}
	}

	if role == RoleGate && rep.Verdict == "PASS" && rep.Failed > 0 {
		problems = append(problems, "PASS reports failed tests")
	}
	if body, ok := ownerBody(text); !ok {
		if !isNoReport {
			problems = append(problems, fmt.Sprintf("missing the required %q section", ownerHeading))
		}
	} else if body != "" {
		rep.Question = strings.TrimSpace(body)
		ask, leading, context, err := parseOwnerBlock(body)
		if err != nil {
			problems = append(problems, err.Error())
		} else {
			rep.Ask = ask
			if ask != nil && len(context) > 0 {
				// The pane shows the text above the Question: line, so
				// context inside or after the block goes there (as askBlocker
				// does for a blocker finding).
				rep.Question = strings.Join(append(append(leading, context...), questionText(ask)), "\n")
			}
		}

		for _, line := range strings.Split(body, "\n") {
			line = strings.TrimSpace(line)
			if strings.HasPrefix(line, "Decision key:") {
				key := strings.TrimSpace(strings.TrimPrefix(line, "Decision key:"))
				if rep.Key != "" || !decisionKey.MatchString(key) {
					problem := "Owner needed must have at most one Decision key: area.topic line with a lowercase dotted key"
					if !decisionKey.MatchString(key) {
						problem += "; " + badDecisionKey(key)
					}
					problems = append(problems, problem)
				}
				rep.Key = key
			}
		}
	}

	if isNoReport {
		problems = append([]string{noReport}, problems...)
	}
	if len(problems) > 0 {
		return nil, &ShapeError{Problems: problems}
	}
	return &rep, nil
}

var optionLine = regexp.MustCompile(`^([1-4])\. ([^:]+): (.+)$`)

// optionTag is the bracketed word a label may start with: [change] or [keep]
// (S1881, adj 1169).
var optionTag = regexp.MustCompile(`^\[([^\]]*)\]\s*`)
var recommendLine = regexp.MustCompile(`^Recommend: ([1-4]) [-–—] (.+)$`)

// fenceLine is a code fence line: three or more backticks, then at most one word.
var fenceLine = regexp.MustCompile("^`{3,}[A-Za-z]*$")

// ownerShapeTail ends the shape error of an owner block (an Owner needed block
// or an owner finding), so every refusal names the rules that apply.
const ownerShapeTail = "with no line between the options, no numbered line after Recommend:, and no list marker before Decision key:"

func parseOwnerQuestion(body string) (*OwnerQuestion, error) {
	q, _, _, err := parseOwnerBlock(body)
	return q, err
}

// parseOwnerBlock is parseOwnerQuestion that also returns the context lines:
// the lines before Question: (leading) and the other lines inside or after
// the block (context).
func parseOwnerBlock(body string) (q *OwnerQuestion, leading, context []string, err error) {
	var lines []string
	structured, routine := false, false
	for _, line := range strings.Split(body, "\n") {
		line = strings.TrimSpace(line)
		if fenceLine.MatchString(line) {
			continue // the example in the role prompt is fenced; a copied fence is not context (S256, *proposed*)
		}
		if strings.HasPrefix(line, "Question:") || line == "Options:" || strings.HasPrefix(line, "Recommend:") {
			structured = true
		}
		if line == routineMark {
			routine = true // the mark is taken out of the block, as the Decision key line is (S1899)
			continue
		}
		if line != "" && !strings.HasPrefix(line, "Decision key:") {
			lines = append(lines, line)
		}
	}
	if !structured {
		return nil, nil, nil, nil
	}
	bad := func(cause string) (*OwnerQuestion, []string, []string, error) {
		return nil, nil, nil, &ownerShapeError{Cause: cause}
	}
	// Lines before Question are leading context, outside the block. From
	// Question onward the block is read as an owner finding's body is (S288,
	// *proposed*): one list marker is stripped from Options, the option lines
	// and Recommend, and other lines are context. A line between two options
	// is still a shape error.
	for len(lines) > 0 && !strings.HasPrefix(lines[0], "Question:") {
		leading = append(leading, lines[0])
		lines = lines[1:]
	}
	if len(lines) == 0 {
		return bad("has no Question: line")
	}
	title := strings.TrimSpace(strings.TrimPrefix(lines[0], "Question:"))
	if title == "" {
		return bad("has no title after Question:")
	}
	lines, context, why := ownerBlockLines(title, lines[1:])
	if why != "" {
		return bad(why)
	}
	if len(lines) < 2 || lines[1] != "Options:" {
		return bad("has no Options: line")
	}
	last := lines[len(lines)-1]
	if !strings.HasPrefix(last, "Recommend:") {
		return bad("has no Recommend: line after its options")
	}
	if n := len(lines) - 3; n < 2 || n > 4 {
		return bad(fmt.Sprintf("needs 2 to 4 options, has %d", n))
	}
	q = &OwnerQuestion{Title: title, Routine: routine}
	labels := map[string]bool{}
	for i, line := range lines[2 : len(lines)-1] {
		m := optionLine.FindStringSubmatch(line)
		if m == nil {
			return bad(fmt.Sprintf("option %d, %s, is not N. label: summary", i+1, quoteLine(line)))
		}
		if m[1] != strconv.Itoa(i+1) {
			return bad(fmt.Sprintf("option %d is numbered %s, and %d was expected: %s", i+1, m[1], i+1, quoteLine(line)))
		}
		label, summary := strings.TrimSpace(m[2]), strings.TrimSpace(m[3])
		change := false // an untagged option is a keep option
		if tag := optionTag.FindStringSubmatch(label); tag != nil {
			if tag[1] != "change" && tag[1] != "keep" {
				return bad(fmt.Sprintf("option %d has the tag [%s], which is not [change] or [keep]: %s", i+1, tag[1], quoteLine(line)))
			}
			label, change = strings.TrimPrefix(label, tag[0]), tag[1] == "change"
		}
		if label == "" || summary == "" {
			return bad(fmt.Sprintf("option %d, %s, has an empty label or summary", i+1, quoteLine(line)))
		}
		if labels[label] {
			return bad(fmt.Sprintf("option %d repeats the label %q", i+1, label))
		}
		labels[label] = true
		q.Options = append(q.Options, Option{Label: label, Summary: summary, Change: change})
	}
	m := recommendAnyLine.FindStringSubmatch(last)
	if m == nil {
		return bad(fmt.Sprintf("line %s is not \"Recommend: N - reason\"", quoteLine(last)))
	}
	q.Recommend, _ = strconv.Atoi(m[1])
	q.Reason = strings.TrimSpace(m[2])
	if q.Recommend < 1 || q.Recommend > len(q.Options) {
		return bad(fmt.Sprintf("Recommend: %s names no option; with %d options use 1 to %d", m[1], len(q.Options), len(q.Options)))
	}
	if q.Reason == "" {
		return bad("has an empty reason after Recommend: N -")
	}
	return q, leading, context, nil
}

// ownerShapeError is the refusal of an owner block. Error is the text of the
// Owner needed section; Cause names the rule that failed, for the finding's own
// message (S298, *proposed*).
type ownerShapeError struct{ Cause string }

func (e *ownerShapeError) Error() string {
	return "Owner needed requires Question: title, Options: with 2 to 4 numbered unique labels and summaries, and Recommend: N - reason, " + ownerShapeTail
}

// shapeCause is the cause that parseOwnerQuestion gave, or the error's text.
func shapeCause(err error) string {
	var se *ownerShapeError
	if errors.As(err, &se) {
		return se.Cause
	}
	return err.Error()
}

// recommendAnyLine reads a Recommend: line whatever number it names, so that a
// number out of range is told apart from a line that has no number.
var recommendAnyLine = regexp.MustCompile(`^Recommend: (\d+) [-–—] (.+)$`)

// ParseOwnerQuestions reads every question block of a body: each block starts
// at a line that begins with "Question:" and runs to the next such line. The
// shape of parseOwnerQuestion holds for each block (context lines and list
// markers allowed, S288), which may carry one Decision key line. Lines before
// the first block are context and are dropped. A body without a block, or with a malformed one, is an error that
// names the block.
func ParseOwnerQuestions(body string) ([]SpecQuestion, error) {
	var blocks [][]string
	for _, raw := range strings.Split(body, "\n") {
		line := strings.TrimSpace(raw)
		if strings.HasPrefix(line, "Question:") {
			blocks = append(blocks, nil)
		}
		if len(blocks) == 0 {
			continue
		}
		blocks[len(blocks)-1] = append(blocks[len(blocks)-1], line)
	}
	if len(blocks) == 0 {
		return nil, errors.New("no Question: block")
	}
	var out []SpecQuestion
	for i, lines := range blocks {
		var q SpecQuestion
		for _, line := range lines {
			if !strings.HasPrefix(line, "Decision key:") {
				continue
			}
			key := strings.TrimSpace(strings.TrimPrefix(line, "Decision key:"))
			if q.Key != "" || !decisionKey.MatchString(key) {
				msg := fmt.Sprintf("question %d must have at most one Decision key: area.topic line with a lowercase dotted key", i+1)
				if !decisionKey.MatchString(key) {
					msg += "; " + badDecisionKey(key)
				}
				return nil, errors.New(msg)
			}
			q.Key = key
		}
		ask, err := parseOwnerQuestion(strings.Join(lines, "\n"))
		if err != nil {
			return nil, fmt.Errorf("question %d: %w", i+1, err)
		}
		q.Ask = ask
		q.Text = strings.TrimSpace(strings.Join(lines, "\n"))
		out = append(out, q)
	}
	return out, nil
}

// section returns the lines under the heading, up to the next "## " heading
// or the end of the text.
func section(text, heading string) (string, bool) {
	lines := strings.Split(text, "\n")
	for i, line := range lines {
		if strings.TrimSuffix(line, "\r") != heading {
			continue
		}
		var body []string
		for _, l := range lines[i+1:] {
			if strings.HasPrefix(l, "## ") {
				break
			}
			body = append(body, strings.TrimSuffix(l, "\r"))
		}
		return strings.Join(body, "\n"), true
	}
	return "", false
}

func isOwnerHeading(line string) bool {
	return strings.TrimSuffix(strings.TrimRight(strings.TrimSuffix(line, "\r"), " \t"), ":") == ownerHeading
}

func ownerSections(text string) (bodies []string, found bool) {
	active := false
	var lines []string
	for _, line := range strings.Split(text, "\n") {
		line = strings.TrimSuffix(line, "\r")
		if strings.HasPrefix(line, "## ") {
			if active {
				bodies = append(bodies, strings.Join(lines, "\n"))
			}
			lines = nil
			active = isOwnerHeading(line)
			found = found || active
			continue
		}
		if active {
			lines = append(lines, line)
		}
	}
	if active {
		bodies = append(bodies, strings.Join(lines, "\n"))
	}
	return bodies, found
}

func ownerBody(text string) (body string, found bool) {
	text, _ = splitToolFeedback("", text)
	bodies, found := ownerSections(text)
	var kept []string
	for _, sectionBody := range bodies {
		var lines []string
		for _, line := range strings.Split(sectionBody, "\n") {
			if hasTestsLine(line) || relianceLine.MatchString(line) || intendedRedLine.MatchString(line) || outcomeLine.MatchString(line) || fenceLine.MatchString(strings.TrimSpace(line)) {
				continue
			}
			lines = append(lines, line)
		}
		cleaned := strings.TrimSpace(strings.Join(lines, "\n"))
		if !ownerSaysNone(cleaned) {
			kept = append(kept, cleaned)
		}
	}
	return strings.TrimSpace(strings.Join(kept, "\n\n")), found
}

const ownerFreeTextProblem = `the "## Owner needed" section is free text with no Question: block: if the owner must decide something, write it as a Question:, Options: and Recommend: block as the prompt shows; if not, write none`

func ownerFreeText(text string) bool {
	body, _ := ownerBody(text)
	if body == "" {
		return false
	}
	q, _, _, err := parseOwnerBlock(body)
	return q == nil && err == nil
}

func ownerSaysNone(body string) bool {
	s := strings.TrimSpace(body)
	if s == "" {
		return true
	}
	var lines []string
	for _, line := range strings.Split(s, "\n") {
		if strings.TrimSpace(line) != "" {
			lines = append(lines, strings.TrimSpace(line))
		}
	}
	if len(lines) != 1 {
		return false
	}
	s = strings.TrimSpace(listMarker.ReplaceAllString(lines[0], ""))
	s = strings.ToLower(strings.Trim(s, "*_`()"))
	s = strings.TrimSuffix(s, ".")
	switch s {
	case "none", "nothing", "n/a", "none needed", "nothing needed", "no owner decision needed", "no owner input needed", "no questions":
		return true
	}
	for _, word := range []string{"none", "nothing"} {
		for _, separator := range []string{" - ", " – ", " — ", ": ", ". ", ", "} {
			if rest, ok := strings.CutPrefix(s, word+separator); ok && !strings.Contains(rest, "?") {
				return true
			}
		}
	}
	return false
}

// isNone reports whether an Owner needed body says there is no question.
func isNone(body string) bool {
	s := strings.ToLower(strings.TrimSpace(body))
	s = strings.TrimSpace(strings.TrimRight(s, "."))
	return s == "" || s == "none"
}

// sectionHead matches the line that opens one of the reviewer's sections
// (A) to (D), as a heading, a bullet or bold text.
var sectionHead = regexp.MustCompile(`^\s*(?:#{1,6}\s*|[-*+]\s+|\*\*)*\(([A-D])\)(.*)$`)

type reviewSection struct {
	remainder string
	body      []string
}

// parseSections splits a reviewer or UI pass report into its sections (A) to
// (D).
func parseSections(text string) map[string]*reviewSection {
	sections := map[string]*reviewSection{}
	var cur *reviewSection
	for _, line := range strings.Split(text, "\n") {
		line = strings.TrimSuffix(line, "\r")
		if m := sectionHead.FindStringSubmatch(line); m != nil {
			cur = &reviewSection{remainder: m[2]}
			if _, dup := sections[m[1]]; !dup {
				sections[m[1]] = cur
			}
			continue
		}
		if strings.HasPrefix(line, "## ") {
			cur = nil
			continue
		}
		if cur != nil {
			cur.body = append(cur.body, line)
		}
	}
	return sections
}

// Findings returns the reviewer's fix findings: the text of sections (A), (B)
// and (D) of its report, and the fix-tagged findings of (C), empty when each
// says nothing (*proposed* rule: the prompt asks for "nothing" in an empty
// section). Section (C) holds notes for later and does not start a fix round
// unless a finding in it is tagged fix. A finding tagged owner or later is not
// a fix finding (Triage). A report without sections (A) and (B), or with a
// blank one, is a shape error.
func Findings(text string) (string, error) {
	t, err := Triage(text)
	if err != nil {
		return "", err
	}
	return t.Fix, nil
}

// Triage sorts a reviewer or UI pass report's findings by kind (adj 163,
// review.finding-kinds). A finding is a list item or paragraph that starts
// with a tag in square brackets: [fix], [owner], [owner blocker] or [later].
// Lines indented under the tag line belong to the finding. A finding without
// a tag is a fix finding, so a report without tags is all fix. In a section
// whose only tags are [owner] or [later], an untagged paragraph is evidence
// (adj 1496) and only untagged list items are fix findings. In section (C)
// only tagged findings count. A malformed owner or later finding is a shape
// error, with every other problem of the report.
func Triage(text string) (*Triaged, error) { return triage(text, false) }

// TriageAccepted reads a stored reviewer or UI report using the engine's
// accepted-report rules. Owner findings with malformed options are kept as
// plain findings, including reports accepted with --accept-shape (S298).
func TriageAccepted(text string) (*Triaged, error) { return triage(text, true) }

// triage is Triage; lenient keeps an owner finding whose options are not right
// as a plain finding (S298, *proposed*).
func triage(text string, lenient bool) (*Triaged, error) {
	text, _ = splitToolFeedback("", text)
	sections := parseSections(text)
	t := &Triaged{}
	var problems, shown []string
	var found []string
	for _, letter := range []string{"A", "B", "C", "D"} {
		s, ok := sections[letter]
		if !ok {
			if letter == "A" || letter == "B" {
				problems = append(problems, fmt.Sprintf("no section (%s)", letter))
			}
			continue
		}
		segs := segments(s.body)
		tagged := slices.ContainsFunc(segs, func(g segment) bool { return g.kind != "" })
		if !tagged {
			if letter == "C" {
				continue
			}
			content, blank := s.content()
			switch {
			case blank:
				problems = append(problems, fmt.Sprintf(`section (%s) is blank; the prompt asks for "nothing" in an empty section`, letter))
			case content != "":
				found = append(found, fmt.Sprintf("(%s)%s\n%s", letter, s.remainder, strings.TrimSpace(strings.Join(s.body, "\n"))))
				body := s.body
				if strings.TrimSpace(strings.Join(body, "\n")) == "" {
					body = []string{content}
				}
				t.FixCount += countUntaggedFixes(body)
				t.addFixItems(splitUntaggedFixes(body), false)
			}
			continue
		}
		t.Tagged = true
		nothing := s.opensNothing()
		onlyDeferred := !slices.ContainsFunc(segs, func(g segment) bool { return g.kind == KindFix })
		var keep []string
		for _, g := range segs {
			text := strings.TrimSpace(strings.Join(g.lines, "\n"))
			switch g.kind {
			case "":
				if letter != "C" && !nothing && text != "" && !saysNothing(text) {
					if onlyDeferred {
						var items []string
						for _, item := range splitUntaggedFixes(g.lines) {
							if first, _, _ := strings.Cut(item, "\n"); fixListItem.MatchString(first) {
								items = append(items, item)
							}
						}
						if len(items) > 0 {
							keep = append(keep, strings.Join(items, "\n"))
							t.FixCount += len(items)
							t.addFixItems(items, false)
						}
					} else {
						keep = append(keep, text)
						t.FixCount += countUntaggedFixes(g.lines)
						t.addFixItems(splitUntaggedFixes(g.lines), false)
					}
				}
			case KindFix:
				keep = append(keep, text)
				t.FixCount++
				t.addFixItems([]string{text}, true)
			default:
				f, perr := g.finding(lenient)
				if perr != "" {
					problems = append(problems, perr)
					shown = append(shown, g.text())
				} else if f.Kind == KindOwner {
					t.Owner = append(t.Owner, f)
				} else {
					t.Later = append(t.Later, f)
				}
			}
		}
		if len(keep) > 0 {
			found = append(found, fmt.Sprintf("(%s)%s\n%s", letter, s.remainder, strings.Join(keep, "\n")))
		}
	}
	if len(problems) > 0 {
		return nil, &ShapeError{Problems: problems, Findings: shown}
	}
	t.Fix = strings.TrimSpace(strings.Join(found, "\n\n"))
	return t, nil
}

// TriageGate sorts the tagged findings of a gate report by kind. Only
// tagged findings are findings: the verdict and the lines under it are the
// gate's own. Fix is the report without its owner and later findings, so a
// fix round after a FAIL reads only what must change. A report without tags
// comes back unchanged. The Owner needed section is not scanned.
func TriageGate(text string) (*Triaged, error) { return triageGate(text, false) }

// TriageGateAccepted reads a stored gate report using the same lenient owner
// finding rules as an accepted gate round (S298, --accept-shape).
func TriageGateAccepted(text string) (*Triaged, error) { return triageGate(text, true) }

// triageGate is TriageGate; lenient is as for triage.
func triageGate(text string, lenient bool) (*Triaged, error) {
	text, _ = splitToolFeedback("", text)
	t := &Triaged{Fix: text}
	var problems, shown []string
	var kept []string
	var segs []segment
	skip := false
	var run []string
	flush := func() {
		segs = append(segs, segments(run)...)
		run = nil
	}
	for _, line := range strings.Split(text, "\n") {
		trimmed := strings.TrimSuffix(line, "\r")
		if strings.HasPrefix(trimmed, "## ") {
			flush()
			skip = isOwnerHeading(trimmed)
			if skip {
				segs = append(segs, segment{lines: []string{line}})
				continue
			}
		}
		if skip {
			segs[len(segs)-1].lines = append(segs[len(segs)-1].lines, line)
			continue
		}
		run = append(run, line)
	}
	flush()
	for _, g := range segs {
		switch g.kind {
		case "", KindFix:
			kept = append(kept, g.lines...)
			t.Tagged = t.Tagged || g.kind != ""
			if g.kind == KindFix {
				t.FixCount++
			}
		default:
			t.Tagged = true
			f, perr := g.finding(lenient)
			switch {
			case perr != "":
				problems = append(problems, perr)
				shown = append(shown, g.text())
			case f.Kind == KindOwner:
				t.Owner = append(t.Owner, f)
			default:
				t.Later = append(t.Later, f)
			}
		}
	}
	if len(problems) > 0 {
		return nil, &ShapeError{Problems: problems, Findings: shown}
	}
	if t.Tagged {
		t.Fix = strings.Join(kept, "\n")
	}
	return t, nil
}

// content returns the section's findings text, empty when the section says
// nothing. blank is true when the section holds nothing at all.
func (s *reviewSection) content() (text string, blank bool) {
	if s.opensNothing() {
		return "", false
	}
	body := strings.TrimSpace(strings.Join(s.body, "\n"))
	if body != "" {
		return body, false
	}
	// No body: the heading line may carry the content after a colon.
	if _, after, ok := strings.Cut(s.remainder, ":"); ok && strings.TrimSpace(strings.Trim(after, "*_` ")) != "" {
		return strings.TrimSpace(after), false
	}
	return "", true
}

// nothingSentence matches a line opening with the sentence "nothing." or
// "none." (any case), with optional * _ ` closing marks around the word,
// followed by a space or the end of the line.
var nothingSentence = regexp.MustCompile("(?i)^(nothing|none)[*_`]*\\.[*_`]*(?:[ \\t]|$)")

// opensWithNothingSentence reports whether text opens with the sentence
// "nothing." or "none.", after trimming leading spaces and the marks
// *, _, backtick, -, # and :.
func opensWithNothingSentence(text string) bool {
	return nothingSentence.MatchString(strings.TrimLeft(text, " \t*_`#- :"))
}

// opensNothing reports whether the section opens by saying nothing or none
// (adj 406, review.nothing-section): its heading line ends in the word, the
// heading remainder or the text after its first colon opens with the sentence
// "nothing." or "none.", or the first non-blank line of its body is the word
// on its own or opens with that sentence. Prose after it is evidence, not a
// finding; only a tagged finding after it counts.
func (s *reviewSection) opensNothing() bool {
	if _, after, ok := strings.Cut(s.remainder, ":"); ok && (saysNothing(after) || opensWithNothingSentence(after)) {
		return true
	}
	if opensWithNothingSentence(s.remainder) {
		return true
	}
	words := strings.Fields(strings.ToLower(strings.Trim(s.remainder, "*_`:.- ")))
	if len(words) > 0 {
		if last := strings.Trim(words[len(words)-1], "*_`:.-"); last == "nothing" || last == "none" {
			return true
		}
	}
	for _, line := range s.body {
		if strings.TrimSpace(line) != "" {
			return saysNothing(line) || opensWithNothingSentence(line)
		}
	}
	return false
}

func saysNothing(s string) bool {
	s = strings.ToLower(strings.Trim(strings.TrimSpace(s), "*_`:.-# \n"))
	return s == "nothing" || s == "none"
}
