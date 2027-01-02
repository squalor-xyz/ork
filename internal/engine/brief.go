// SPDX-License-Identifier: GPL-3.0-or-later

package engine

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/squalor-xyz/ork/internal/codemap"
	"github.com/squalor-xyz/ork/internal/roles"
	"github.com/squalor-xyz/ork/internal/runrec"
	"github.com/squalor-xyz/ork/internal/slicercli"
)

// BriefSection is one headed part of a brief that is specific to the round.
// CitesEarlier says the body points the role to Earlier reports (S1454).
type BriefSection struct {
	Title, Body  string
	CitesEarlier bool
}

var blankLine = regexp.MustCompile(`\n[ \t]*\n`)

// readOnlyHelpersAllowed clarifies the read-only Claude helper grant (S1082).
const readOnlyHelpersAllowed = "This run's shell allowlist admits each ork api command named here (Bash(ork api *)) as one plain command, so the Done when rules that ban pipes, chains, rg and grep do not stop you from running them."

// ownerDecisionParagraphs returns the paragraphs of text, split on blank lines,
// that start with the "Owner decisions (" header RecordSpecAnswers writes. A
// paragraph holds the header line and one line for each question.
func ownerDecisionParagraphs(text string) []string {
	var out []string
	for _, paragraph := range blankLine.Split(text, -1) {
		if strings.HasPrefix(strings.TrimSpace(paragraph), "Owner decisions (") {
			out = append(out, paragraph)
		}
	}
	return out
}

// ownerKeyMarker is the "[key]" or "[key, adj N]" marker of an owner answer.
var ownerKeyMarker = regexp.MustCompile(`\[([a-z][a-z0-9_-]*(?:\.[a-z0-9_-]+)+)(, adj [0-9]+)?\]`)

// ownerAnswerLine is an answer line, "title -> answer [key]." (RecordSpecAnswers).
// Its groups are the title, the answer, the key and the ", adj N" part.
var ownerAnswerLine = regexp.MustCompile(`^(.*?) -> (.*) ` + ownerKeyMarker.String() + `\.?$`)

// ownerAnswer is one owner answer: a line of an owner decisions paragraph
// (line >= 0) or a run answer from rec.Questions/rec.Findings (line -1). date
// is YYYY-MM-DD; raw and label hold other texts that mean the same run answer.
type ownerAnswer struct {
	line        int
	key, answer string
	adjID, date string
	raw, label  string
}

var ownerDecisionsHeader = regexp.MustCompile(`^Owner decisions \((\d{4}-\d{2}-\d{2})\)`)

func collapseWS(s string) string { return strings.Join(strings.Fields(s), " ") }

// sameAnswer reports whether text says the same answer, whitespace collapsed:
// the answer itself, and for a run answer also its raw text and option label.
func (a ownerAnswer) sameAnswer(text string) bool {
	if collapseWS(text) == collapseWS(a.answer) {
		return true
	}
	if a.line == -1 {
		if a.raw != "" && collapseWS(text) == collapseWS(a.raw) {
			return true
		}
		if a.label != "" && strings.EqualFold(collapseWS(text), collapseWS(a.label)) {
			return true
		}
	}
	return false
}

// ownerAnswers returns the answer lines of the owner decisions paragraphs of
// text, in order. Paragraphs are split as ownerDecisionParagraphs splits them.
func ownerAnswers(text string) []ownerAnswer {
	var out []ownerAnswer
	inOwner, start := false, true
	date := ""
	for i, line := range strings.Split(text, "\n") {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" {
			inOwner, start = false, true
			continue
		}
		if start {
			inOwner = strings.HasPrefix(trimmed, "Owner decisions (")
			if m := ownerDecisionsHeader.FindStringSubmatch(trimmed); m != nil {
				date = m[1]
			} else {
				date = ""
			}
		}
		start = false
		if !inOwner {
			continue
		}
		if m := ownerAnswerLine.FindStringSubmatch(trimmed); m != nil {
			out = append(out, ownerAnswer{line: i, key: m[3], answer: m[2], adjID: strings.TrimPrefix(m[4], ", adj "), date: date, raw: m[2]})
		}
	}
	return out
}

func runOwnerAnswer(key string, ask *runrec.OwnerQuestion, answer string, at time.Time) ownerAnswer {
	a := ownerAnswer{line: -1, key: key, raw: collapseWS(answer)}
	if !at.IsZero() {
		a.date = at.Format("2006-01-02")
	}
	if ask != nil {
		if o := chosenOption(ask, answer); o != nil {
			a.answer = collapseWS(o.Label + ": " + o.Summary)
			a.label = o.Label
			return a
		}
	}
	a.answer = collapseWS(answer)
	return a
}

// runOwnerAnswers returns the owner's run answers from rec.Questions and
// rec.Findings, ordered by AnsweredAt. Ork's own answers do not count.
func runOwnerAnswers(rec runrec.Record) []ownerAnswer {
	type item struct {
		answer ownerAnswer
		at     time.Time
	}
	var items []item
	for _, q := range rec.Questions {
		if q.Key != "" && q.Answer != "" && q.AnsweredBy != runrec.AnsweredByOrk {
			items = append(items, item{runOwnerAnswer(q.Key, q.Ask, q.Answer, q.AnsweredAt), q.AnsweredAt})
		}
	}
	for _, f := range rec.Findings {
		if f.Key != "" && f.Answer != "" && f.AnsweredBy != runrec.AnsweredByOrk {
			items = append(items, item{runOwnerAnswer(f.Key, f.Ask, f.Answer, f.AnsweredAt), f.AnsweredAt})
		}
	}
	slices.SortStableFunc(items, func(x, y item) int { return x.at.Compare(y.at) })
	out := make([]ownerAnswer, len(items))
	for i, it := range items {
		out[i] = it.answer
	}
	return out
}

// currentAnswerOlderThanRecord reports whether the current answer names no adj
// id and a decided record for its key was decided on a later day (adj 1656).
func currentAnswerOlderThanRecord(a ownerAnswer, check func(string) decisionKeyResult) (int, string, bool) {
	if check == nil || a.adjID != "" || a.date == "" {
		return 0, "", false
	}
	r := check(a.key)
	if r.err != nil || r.record == nil || r.state != "decided" || r.record.DecidedAt == "" || r.record.DecidedAt <= a.date {
		return 0, "", false
	}
	if a.sameAnswer(r.record.Decision) {
		return 0, "", false
	}
	return r.record.ID, r.record.DecidedAt, true
}

// currentOwnerAnswers returns the last answer line for each key.
func currentOwnerAnswers(answers []ownerAnswer) map[string]ownerAnswer {
	current := map[string]ownerAnswer{}
	for _, a := range answers {
		current[a.key] = a
	}
	return current
}

// markSupersededOwnerAnswers keeps every owner answer line of text. An earlier
// line for a key that a later line answers differently is marked as superseded
// by the owner answer below, and the last line for that key is marked current.
// A key answered once, or with the same answer each time, gets no mark (S1810,
// adj 1207).
func markSupersededOwnerAnswers(text string, run []ownerAnswer, check func(string) decisionKeyResult) string {
	lineAnswers := ownerAnswers(text)
	answers := append(slices.Clone(lineAnswers), run...)
	current := currentOwnerAnswers(answers)
	lines := strings.Split(text, "\n")
	older := map[string][2]string{}
	for _, a := range lineAnswers {
		if id, d, ok := currentAnswerOlderThanRecord(current[a.key], check); ok {
			older[a.key] = [2]string{strconv.Itoa(id), d}
		}
	}
	marked := map[string]bool{}
	for _, a := range lineAnswers {
		cur := current[a.key]
		if a.line == cur.line || cur.sameAnswer(a.answer) {
			continue
		}
		marked[a.key] = true
		mark := " (superseded by the owner answer below: " + cur.answer
		if _, isOlder := older[a.key]; cur.line == -1 && !isOlder {
			mark += " (current)"
		}
		lines[a.line] += mark + ")"
	}
	for _, a := range lineAnswers {
		cur := current[a.key]
		if a.line != cur.line || cur.line == -1 {
			continue
		}
		if o, ok := older[a.key]; ok {
			lines[cur.line] += " (superseded by adj " + o[0] + ", decided " + o[1] + ")"
		} else if marked[a.key] {
			lines[cur.line] += " (current)"
		}
	}
	return strings.Join(lines, "\n")
}

// ownerDecisionBody marks superseded owner answers (see markSupersededOwnerAnswers)
// and checks only markers in RecordSpecAnswers' paragraphs.
// An adj id already identifies a record; other keys may never have been filed.
// A project without adj is not checked, and a failed check adds a soft line:
// it never fails the round.
func (e *Engine) ownerDecisionBody(ctx context.Context, text string, run []ownerAnswer, check func(string) decisionKeyResult) string {
	body := markSupersededOwnerAnswers(text, run, check)
	if !e.proj.Adj {
		return body
	}
	seen := map[string]bool{}
	for _, paragraph := range ownerDecisionParagraphs(text) {
		for _, match := range ownerKeyMarker.FindAllStringSubmatch(paragraph, -1) {
			key := match[1]
			if match[2] != "" || seen[key] {
				continue
			}
			seen[key] = true
			state, _, err := e.d.Adj.Check(ctx, e.wr, e.AdjRoot(), key)
			if err != nil {
				body += "\nadj check " + key + ": could not be read"
			} else if state == "not found" {
				body += "\nadj check " + key + ": not found"
			}
		}
	}
	return body
}

// EarlierReport is a report of an earlier round, given to a role that is not
// resumed.
type EarlierReport struct{ Name, Text string }

// maxHandoffReport is the largest refused report a claude-local or codex-local
// handoff carries (S1244, S1634).
const maxHandoffReport = 8 << 10

// Handoff is what a claude-local or codex-local implementer or part round
// starts from in place of the earlier reports (S1244, adj 960; S1634, adj
// 1095): the worktree's change so far
// and, on a shape retry, the refused report.
type Handoff struct {
	DiffStat    string // `git diff --stat HEAD` when the round started
	Status      string // `git status --porcelain` when the round started: changed and untracked files
	Refused     string // the refused report of a shape retry, at most maxHandoffReport bytes
	RefusedOver bool   // the refused report was over maxHandoffReport bytes and is not shown
}

// handoffFor is the handoff of a round: diffStat and status are the worktree
// reads, refused the refused report of a shape retry (empty otherwise).
func handoffFor(diffStat, status, refused string) *Handoff {
	h := &Handoff{DiffStat: diffStat, Status: status}
	if len(refused) > maxHandoffReport {
		h.RefusedOver = true
	} else {
		h.Refused = refused
	}
	return h
}

// checkDir is the folder slice Check rows run in: CheckDir, or Worktree when
// it is empty (S1750).
func (in BriefInput) checkDir() string {
	if in.CheckDir == "" {
		return in.Worktree
	}
	return in.CheckDir
}

// briefProjectDir is the folder slice paths resolve against: CheckDir when
// it lies inside the worktree (a project subfolder in a monorepo), else
// Worktree, so a brief never resolves against the main checkout (S1802).
func briefProjectDir(in BriefInput) string {
	if in.CheckDir == "" || in.Worktree == "" {
		return in.Worktree
	}
	rel, err := filepath.Rel(in.Worktree, in.CheckDir)
	if err != nil || !filepath.IsLocal(rel) {
		return in.Worktree
	}
	return in.CheckDir
}

// BriefInput is what a brief is built from (docs/design.md, Roles).
type BriefInput struct {
	RenderCLI          bool // the worktree has TestRenderCLIViews
	RenderTUI          bool // the worktree has TestRenderTUIViews
	TreeUnchangedSince int  // previous read-only round with the same full-content fingerprint
	SliceDone          bool // the slice's tracking status is done (S455, adj 645, *proposed*)
	FixRoundSince      bool // an implementer round ran after the role's last report (S455, adj 645, *proposed*)

	AnchorDrift []string // Files anchors later commits moved or changed, from git diff (S950, S954)
	DirtyPaths  []string // worktree paths with uncommitted changes when the round started (S1031)

	Orientation  string   // saved spec-check pack, shown only to a claude-local implementer
	ProgressFile string   // exact file the local role may write outside its worktree
	Allow        []string // resolved sandbox command forms, verbatim
	Finish       bool     // the finish step has no checks after its round
	CheckCommand string   // the project check command; empty means only slicer check
	Role         string
	Vendor       string   // the selected lineup vendor
	UIPassSkills []string // skills advised only for a Claude UI pass
	UIDoc        string   // the project's UI design doc (registry ui_doc); only the UI pass's brief names it
	SliceID      string
	Worktree     string
	CheckDir     string // the folder slice Check rows run in (SliceCheckDir, S1750); empty means Worktree
	TempDir      string // the run's asset directory for this round (runs/RUN/tmp/LABEL-N); the UI renders directory is under it. A path the role sees is TMPDir, not this (S1074)
	TMPDir       string // process temp directory: "Your temp directory", {{temp_dir}} and the sandbox grant use it; empty uses TempDir
	ReportPath   string
	SliceJSON    string   // `slicer show ID --json --lean`
	EnvLines     []string // the project's environment lines, verbatim
	Sections     []BriefSection
	Earlier      []EarlierReport
	ReadOnly     bool   // the role cannot write its report path: it reports in its final message (S256, *proposed*)
	Resumed      bool   // ork resumed the role's earlier session (S256, *proposed*)
	Tree         string // `git status --porcelain` when the round started; read only for a resumed round
	Lead         bool   // the implementer's slot is the lead of a split run: the lead's prompt (S61, *proposed*)
	Carve        bool   // the spec-check role carves the slice into slivers: the carve prompt and its checklist (S359, *proposed*)
	// Findings are the spec check's findings on the item, which a carve brief names
	// under its own heading, so that the slivers cover them (S2187).
	Findings []string
	// ReviewerScripts are the project's reviewer_scripts (S1123, adj 1266). A
	// claude or claude-local reviewer or gate is told to run each one, and its
	// Check lines that run one are not marked as denied.
	ReviewerScripts []string
	// RefsDir is the run's absolute refs dir of read-only reference copies;
	// empty means none is staged. RefFiles are its files, relative to RefsDir
	// and sorted. Only the implementer, reviewer and architect briefs name them
	// (S1223, adj 959).
	RefsDir  string
	RefFiles []string
	// CitedPaths are the paths outside the worktree the slice cites, which a
	// Claude role may read but not change; empty for every other vendor (adj
	// 1029).
	CitedPaths []string
	// ReadGrants are the paths the owner granted read-only access to in an answer of
	// this run (adj 1274). They are also in CitedPaths for a Claude role; the brief
	// names them as owner grants, not as paths the slice cites.
	ReadGrants []string
	// CheckPaths are the paths outside the worktree that a Check row may take
	// (S1206, adj 1309). They only classify Check commands: they grant no read,
	// and the brief does not name them.
	CheckPaths []string
	// CitedCopies are the cited files ork copied into the role's process temp
	// dir for this round, sorted by original, for every vendor (adj 1079).
	CitedCopies []citedCopy
	// Handoff is a claude-local or codex-local implementer or part round's
	// handoff (S1244, adj 960; S1634, adj 1095); nil for every other round.
	Handoff *Handoff
	// SlicerCheckSection says Sections holds the run's own slicer check result
	// for the item (addSlicerCheckForItem, S1692, adj 1129). A slicer check row
	// is then listed as run by ork, not left for the role to run.
	SlicerCheckSection bool
}

// testEmptyPart is a check part of the form test -z "$(X)"; X is group 1.
var testEmptyPart = regexp.MustCompile(`^test -z "\$\((.+)\)"$`)

// quotedCheckParts is the sentence of the Checks ork runs section that names
// the parts of a quoted check command to run one at a time (S1564,
// *proposed*; adj 1096). A part test -z "$(X)" is shown as X, which must
// print nothing. A part that is still quoted is left out, and the sentence
// then ends with "ork runs the rest.". It is empty for a command that is not
// quoted and when no part is left.
func quotedCheckParts(command string) string {
	if !quotedCommand(command) {
		return ""
	}
	var items []string
	leftOut := false
	for _, part := range chainParts(command) {
		note := ""
		if m := testEmptyPart.FindStringSubmatch(part); m != nil {
			part, note = m[1], ", which must print nothing"
		}
		if quotedCommand(part) {
			leftOut = true
			continue
		}
		items = append(items, "`"+part+"`"+note)
	}
	if len(items) == 0 {
		return ""
	}
	s := "To run it yourself, run each part as its own command: " + strings.Join(items, ", then ") + "."
	if leftOut {
		s += " ork runs the rest."
	}
	return s
}

// fenceFor returns a code fence longer than any backtick run in text.
func fenceFor(text string) string {
	longest, run := 0, 0
	for _, c := range text {
		if c == '`' {
			run++
			longest = max(longest, run)
		} else {
			run = 0
		}
	}
	return strings.Repeat("`", max(3, longest+1))
}

const trackingRule = "Do not open, search, parse, or edit tracking files; use the slicer commands."

const originalReportSentence = "write your final report to {{report_path}} and exit. If you cannot\nwrite that file, put the whole report in your final message instead."

const specScratchWriteSentence = "The only files you may write are scratch files in {{temp_dir}}. ork saves your report from your final message."
const specNoWriteSentence = "You may write no file: ork saves your report from your final message."

func readOnlyReportPrompt(role, prompt string) (string, error) {
	if !strings.Contains(prompt, originalReportSentence) {
		return "", fmt.Errorf("brief for %s: prompt is missing the report sentence", role)
	}
	return strings.Replace(prompt, originalReportSentence, "give your whole report as your final message and exit; ork saves it to {{report_path}}.", 1), nil
}

// finalMessageReport reports whether the role hands back its report as its
// final message instead of writing the report path. A read-only role cannot
// write the report path (S256), and a Codex write role's sandbox has no
// writable root for the run directory (S928), so ork saves the final message
// there (adj 27, role.report-io, fallback).
func finalMessageReport(in BriefInput) bool {
	return in.ReadOnly || in.Vendor == "codex" || in.Vendor == "codex-local"
}

// tempCLIRunBrief reports whether the brief gives a claude or claude-local reviewer
// or gate the go run smoke-test form (S1325, adj 1357): a final-message report with
// a process temp dir. The sentence under Your files and the done-when exception
// both follow it.
func tempCLIRunBrief(in BriefInput) bool {
	return finalMessageReport(in) && in.ReadOnly && (in.Role == RoleReviewer || in.Role == RoleGate) && in.TMPDir != "" && (in.Vendor == "claude" || in.Vendor == "claude-local")
}

// codexTempStartBrief reports whether a read-only Codex reviewer or gate starts in
// its temp directory with workspace-write (S2170, adj 1406), as codexRunner.Run
// grants it. The brief then says where the run starts and that only the temp
// directory is writable.
func codexTempStartBrief(in BriefInput) bool {
	return in.ReadOnly && (in.Role == RoleReviewer || in.Role == RoleGate) && (in.Vendor == "codex" || in.Vendor == "codex-local") && in.TempDir != ""
}

// maxRefFiles caps the files a Reference copies section lists (S1223).
const maxRefFiles = 60

// refsBriefRole reports whether a role's brief names the run's reference
// copies (S1223, adj 959): the implementer (the lead too, which runs in the
// implementer's slot), the reviewer and the architect.
func refsBriefRole(role string) bool {
	return role == RoleImplementer || role == RoleReviewer || role == RoleArchitect
}

const goTestRunForms = "Do not end a `go test -run` pattern with a `$` outside single quotes: unquoted, the command is denied because it cannot be checked before it runs; in double quotes, claude-local holds it for approval. Use `-run NAME` with the full test name and no anchor; it also runs any test whose name starts with NAME. Do not join test names in one `-run` pattern with an unquoted `|`: that command is denied as multiple operations. A Check command your brief lists with the pattern in quotes runs as listed. In a command you write yourself, run one test per command. A passing `go test` run without `-v` names no test, so `ok` alone does not show that your `-run` tests ran: to check, add `-v` (`go -C DIR test -v -run NAME PKG`) and look for the `--- PASS:` line of each test you expect."

const deniedCommandForms = "Run one plain command per call: no pipes, && or ; chains, redirects, command substitution, shell variables, env prefixes or cd. Use literal absolute paths with git -C and go -C. To search for text that holds a backtick, put the text in single quotes: inside double quotes a backtick is command substitution and the command is denied." + " " + goTestRunForms

// tempCLIRunException is the one env prefix a brief excepts from deniedCommandForms,
// for the go run smoke-test form the brief names under Your files (S1325, adj 1357).
const tempCLIRunException = "The one env prefix allowed is the `go run` smoke-test form under Your files."

// grepToolLine tells a read-only Claude role how to search (S650, S662, S677).
// adj 594 (roles.reviewer-git-grep) decided no allowlist change: `git grep -O`
// can run a program, so the shell forms stay denied and the Grep tool is the way.
const grepToolLine = "Search file contents with the Grep tool. `git grep`, `rg` and `grep` are denied in the shell."

// grepWriteLine tells a Claude implementer or part how to search for a regex
// line check (S1908, adj 457): the presets grant no wildcard rg entry, so a
// shell rg call is denied and the Grep tool is the way.
const grepWriteLine = "Search file contents with the Grep tool, also for a regex check of lines: it takes a regular expression. A shell `rg` call is denied unless the allowed forms list it."

// grepScopeLine tells a read-only Claude role that a Grep over the whole
// worktree also searches the tracking and decision directories, and how to
// leave them out (S692). Same vendors as grepToolLine.
// (S1269: a second glob replaces the exclusion)
const grepScopeLine = "A Grep over the whole worktree also searches `.slicer/` and `decisions/`. Leave them out with the glob `!**/{.slicer,decisions}/**` (at any depth), or give Grep a `path` inside the code you are searching. Grep takes one glob, so a glob such as `*.md` replaces that exclusion: give such a Grep a `path` instead."

// specCheckSlicerLine tells a Claude spec check (S1896) to run the installed
// slicer rather than from source; adj 504 admits `slicer check` read-only.
const specCheckSlicerLine = "Your shell allowlist does not admit running slicer from source with `go run`. Run the installed `slicer` command, for example `slicer check`, even where the project's guidance spells it `slicer-go` (adj 1614)."

// S1080: omit these instructions in Grok plan mode; adj 486 forbids allow rules.
const (
	apiChangedSentence  = "Run `ork api changed` before `git diff` or `git show`. It prints the branch's changed files and the changed functions and tests by name and line range. "
	apiChangedDiffBase  = ", or run `ork api changed`, which uses the same base"
	apiChangedUntracked = " or read them in `ork api changed`, which names them"
)

// BuildBrief returns the brief for a role: the role prompt with its
// placeholders filled, then the slice, the tracking rule, the workspace
// limit, the environment lines, the role's temp directory and report path,
// the implementer's check instructions, the round's own sections and any earlier reports.
func BuildBrief(in BriefInput) (string, error) {
	grokPlan := (in.ReadOnly || readOnlyRole(in.Role)) && (in.Vendor == "grok" || in.Vendor == "grok-local")
	for _, f := range []struct{ name, val string }{
		{"SliceID", in.SliceID}, {"Worktree", in.Worktree}, {"TempDir", in.TempDir},
		{"ReportPath", in.ReportPath}, {"SliceJSON", in.SliceJSON},
	} {
		if f.val == "" {
			return "", fmt.Errorf("brief for %s: %s is empty", in.Role, f.name)
		}
	}
	promptName := in.Role
	if in.Lead && in.Role == RoleImplementer {
		promptName = RoleLead // the implementer's slot in a split run, with the lead's prompt (S61)
	}
	var prompt string
	var err error
	if in.Role == RoleHelp {
		prompt = roles.HelpPrompt() // no role of roles.Names, like the carve prompt (S1921)
	} else if prompt, err = roles.Prompt(promptName); err != nil {
		return "", err
	}
	if in.Carve {
		if in.Role != RoleSpecCheck {
			return "", fmt.Errorf("brief for %s: only the spec-check role carves", in.Role)
		}
		prompt = roles.CarvePrompt()
	}
	localImplementer := in.Role == RoleImplementer && !in.Lead && in.Vendor == "claude-local"
	if localImplementer {
		prompt, err = roles.LocalImplementerPrompt()
		if err != nil {
			return "", err
		}
		line, rest, _ := strings.Cut(prompt, "\n")
		prompt = line + "\n\n## Tool rules\n\nAllowed forms, verbatim: " + strings.Join(in.Allow, "; ") + "; any other command is denied. " + deniedCommandForms + " An env prefix is allowed only where an allowed form starts with one. Change files with the Edit and Write tools only.\n\n## Note first\n\nWrite your progress note now to `" + in.ProgressFile + "` with Edit or Write, before reading any file. This exact file is an exception to the workspace limit. Record done, next and open problems, even when nothing is done yet. After each step, update the note. Append an anchor log every few reads (`file:line symbol: purpose`); keep existing anchors when updating the note. ork may start a fresh session past 70,000 context tokens; the note preserves your work.\n" + rest
	}
	if finalMessageReport(in) {
		prompt, err = readOnlyReportPrompt(in.Role, prompt)
		if err != nil {
			return "", err
		}
	}
	processTemp := in.TMPDir
	if processTemp == "" {
		processTemp = in.TempDir
	}
	// A reviewer, architect, gate, spec check or spec draft may write its own
	// process temp dir (S510, S931, S966, adj 541, 895, 982, 1390 and 1391); the
	// daemon's claude runner grants it under the same condition. A Codex reviewer
	// or gate writes only under its temp directory (S2170, codexTempStartBrief),
	// which Your files says in its own sentence. Other Codex and Grok roles get
	// no write grant, so their brief must not say they may write.
	writesTMP := in.ReadOnly && (in.Role == RoleReviewer || in.Role == RoleArchitect || in.Role == RoleGate || in.Role == RoleSpecCheck || in.Role == RoleSpecDraft) && in.TMPDir != "" && (in.Vendor == "claude" || in.Vendor == "claude-local")
	if (in.Role == RoleSpecCheck || in.Role == RoleSpecDraft) && !in.Carve && !writesTMP {
		if !strings.Contains(prompt, specScratchWriteSentence) {
			return "", fmt.Errorf("brief for %s: prompt is missing the scratch-write sentence", in.Role)
		}
		prompt = strings.Replace(prompt, specScratchWriteSentence, specNoWriteSentence, 1)
	}
	prompt = strings.NewReplacer(
		"{{slice_id}}", in.SliceID,
		"{{worktree}}", in.Worktree,
		"{{temp_dir}}", processTemp,
		"{{renders_dir}}", filepath.Join(in.TempDir, "renders"),
		"{{report_path}}", in.ReportPath,
	).Replace(prompt)
	if grokPlan {
		prompt = strings.ReplaceAll(prompt, apiChangedSentence, "")
	}
	if i := strings.Index(prompt, "{{"); i >= 0 {
		return "", fmt.Errorf("brief for %s: prompt keeps a placeholder near %q", in.Role, prompt[i:min(len(prompt), i+24)])
	}

	var b strings.Builder
	b.WriteString(strings.TrimRight(prompt, "\n"))
	b.WriteString("\n\n# Brief\n\n")
	fmt.Fprintf(&b, "Slice: %s\nWorktree: %s\n\n", in.SliceID, in.Worktree)
	fmt.Fprintf(&b, "## Slice\n\n```json\n%s\n```\n\n", strings.TrimSpace(in.SliceJSON))
	// S2187: a carve gets the findings the spec check raised on this same spec, so
	// that its slivers cover them.
	if in.Carve && len(in.Findings) > 0 {
		b.WriteString("## Spec check findings\n\nThe spec check of this same spec raised these findings. Each one is a finding on the spec as it stands; cover each in the sliver it affects.\n\n")
		for _, f := range in.Findings {
			fmt.Fprintf(&b, "- %s\n", f)
		}
		b.WriteString("\n")
	}
	// The Check folder is named only when it is a folder inside the worktree
	// (S1800, adj 1193): the role's session stays at the worktree root, or for a
	// Codex reviewer or gate at its temp directory (S2170). A
	// folder outside it, such as the main checkout that SliceCheckDir falls back
	// to, is not named, because the role may not reach it.
	if strings.HasPrefix(in.CheckDir, in.Worktree+string(filepath.Separator)) {
		// S2170: a Codex reviewer or gate starts in its temp directory, so the sentence
		// about its session says so and names the cd that Helpers gives.
		session := fmt.Sprintf("Your session stays at the worktree root, `%s`. Do not change directory.", in.Worktree)
		if codexTempStartBrief(in) {
			session = fmt.Sprintf("Your session starts in its temp directory, not at the worktree root `%s`. Begin each command that runs in the worktree with `cd %s &&`, as Helpers says.", in.Worktree, ShellWord(in.Worktree))
		}
		// S2076: slicer finds no .slicer at the worktree root, so the role passes
		// the folder to every slicer command as its --root.
		fmt.Fprintf(&b, "## Check folder\n\nThe slice's Check commands resolve project-relative paths from `%s`, the project folder. %s Reach a project file by its absolute path under this folder, or pass the folder to a tool with the tool's own directory flag, such as `go -C` or `git -C`. The project's own .slicer is in this folder, so put `--root %s` after the subcommand of every slicer command, for example `slicer show ID --root %s`. The ork api spec and ork api config commands take the same flag: `ork api spec ID --root %s` and `ork api config KEY --root %s`.\n\n", in.CheckDir, session, in.CheckDir, in.CheckDir, in.CheckDir, in.CheckDir)
	}
	if localImplementer && strings.TrimSpace(in.Orientation) != "" {
		fmt.Fprintf(&b, "## Orientation\n\n%s\n\n", strings.TrimSpace(in.Orientation))
	}
	if in.Handoff != nil {
		writeHandoff(&b, in)
	}
	fmt.Fprintf(&b, "## Tracking rule\n\n%s\n\n", trackingRule)
	// The run's reference copies (S1223, adj 959): only the implementer,
	// reviewer and architect briefs name them, and only when some are staged.
	refs := in.RefsDir != "" && refsBriefRole(in.Role)
	refsWords := ""
	if refs {
		refsWords = fmt.Sprintf(" You may also read, but not change, the run's reference copies in `%s`.", in.RefsDir)
	}
	originals := "Do not read the original files in sibling repositories: the sandbox denies those paths."
	if len(in.CitedPaths) > 0 {
		if cited := citedOnly(in.CitedPaths, in.ReadGrants); len(cited) > 0 {
			refsWords += fmt.Sprintf(" You may also read, but not change, these paths the slice cites (adj 1029): `%s`.", strings.Join(cited, "`, `"))
		}
		citedAbove := "the cited paths above"
		if len(in.ReadGrants) > 0 {
			citedAbove = "the cited and owner-granted paths above" // adj 1274
		}
		originals = "Do not read other original files in sibling repositories: the sandbox denies every path outside the worktree except " + citedAbove + "."
	}
	// The owner's read grants (adj 1274) are named for a Claude role, which can read
	// them; other vendors get copies, which the Cited reference copies section names.
	if claudeVendor(in.Vendor) && len(in.ReadGrants) > 0 {
		refsWords += fmt.Sprintf(" The owner granted you read-only access to these paths in an answer of this run (adj 1274): `%s`.", strings.Join(in.ReadGrants, "`, `"))
	}
	if localImplementer && in.ProgressFile != "" {
		fmt.Fprintf(&b, "## Workspace limit\n\nWork only in %s and stay inside the workspace: do not read or write outside it, except your temp directory, your report path and your progress note `%s`.%s\n\n", in.Worktree, in.ProgressFile, refsWords)
	} else {
		fmt.Fprintf(&b, "## Workspace limit\n\nWork only in %s and stay inside the workspace: do not read or write outside it, except your temp directory and your report path.%s\n\n", in.Worktree, refsWords)
	}
	if refs {
		// A reviewer may compare a reference copy with a worktree file (S1243).
		compare := ""
		if in.Role == RoleReviewer {
			compare = " You may compare a reference copy with a worktree file byte for byte with cmp or diff, the reference copy first and the worktree file second, both as absolute paths."
		}
		fmt.Fprintf(&b, "## Reference copies\n\nThe owner staged read-only copies of reference source for this run in `%s` (adj 959). Read them there, with Read, Grep or Glob and the absolute path, or with ork api outline, sym and refs and the absolute path (adj 988); they print the absolute path of each file there (adj 1023).%s %s Do not copy them into the worktree. Files:\n\n", in.RefsDir, compare, originals)
		for i, f := range in.RefFiles {
			if i == maxRefFiles {
				fmt.Fprintf(&b, "- ... and %d more\n", len(in.RefFiles)-maxRefFiles)
				break
			}
			fmt.Fprintf(&b, "- %s\n", filepath.Join(in.RefsDir, f))
		}
		b.WriteString("\n")
	}
	if len(in.CitedCopies) > 0 {
		from := "the slice cites"
		if len(in.ReadGrants) > 0 {
			from = "the slice cites or the owner granted" // adj 1274
		}
		fmt.Fprintf(&b, "## Cited reference copies\n\nork copied these files %s into your temp directory before this round (adj 1079). Read the copy, not the original; the copy is read-only. Line anchors in the slice apply to the copy.\n\n", from)
		for _, c := range in.CitedCopies {
			fmt.Fprintf(&b, "- %s: %s\n", c.Original, c.Copy)
		}
		b.WriteString("\n")
	}
	// A spec may name .scratch/ paths, which the workspace limit forbids for a
	// write role; name the role's temp directory instead (S1054). It is the
	// process temp dir, the one "Your temp directory" prints and the sandbox grants.
	if (in.Role == RoleImplementer || in.Role == RolePart) && in.TempDir != "" && strings.Contains(in.SliceJSON, ".scratch/") {
		fmt.Fprintf(&b, "## Scratch paths\n\nThis slice names `.scratch/` paths. Write each of them under your temp directory `%s` instead (for example `-renders %s/NAME`), not in the worktree or the main checkout. Such files are not part of the slice.\n\n", processTemp, processTemp)
	}
	if in.ProgressFile != "" && in.Vendor == "claude-local" && !localImplementer {
		exception, only := "The sole exception", "this note is the only file it may change"
		if writesTMP {
			exception, only = "Besides your temp directory, the sole exception", "this note and the files in its temp directory are the only files it may change"
		}
		fmt.Fprintf(&b, "## Local progress note\n\n%s to the read-only and workspace rules above is `%s`. After each step, replace this short note with what is done, what is next, and any open problems. Update the note with Edit or Write. For a read-only role, %s. ork may end this session when its context passes 70,000 tokens and start a fresh session with the same brief and this note. Keep the note current.\n\n", exception, in.ProgressFile, only)
	}
	if IsLocalVendor(in.Vendor) {
		if in.Role == RoleImplementer {
			b.WriteString("## Local role\n\nRead files in targeted ranges (offset and limit), or grep first. Never read a whole file over about 150 lines; Grep for the symbol and Read 150 lines around it. Keep reasoning brief.\n\n")
		} else {
			b.WriteString("## Local role\n\nRead files in targeted ranges (offset and limit), or grep first. Never read a whole file over about 500 lines. Keep reasoning brief.\n\n")
		}
	}
	// Every role, local and cloud, gets a helper section (S811, adj 817).
	// Spec draft and spec check also name ork api spec (S805, adj 822), ork api config
	// and ork api pyinspect (S1189, adj 1300). Carve does not.
	// It says --match repeats and is plain text, never a `|` pattern (S1348).
	// It says outline reads only Go, C#, JavaScript, Python and Markdown files (S1649, S1798).
	helpers := "Run `ork api outline PATH` before reading a long file, and `ork api sym NAME` instead of searching for a definition. `ork api outline PATH --match TEXT` keeps the items whose name contains TEXT. Repeat --match to keep the items that contain any of the texts. TEXT is plain text, not a pattern: never put `|` in it, because an unquoted `|` is a shell pipe. Each command prints at most 150 lines. ork api outline reads only Go, C#, JavaScript, Python and Markdown files; for any other file, use Grep and Read in line ranges. Run `ork api refs NAME` instead of `git grep` to find where a Go identifier is used, as path:line with the enclosing function. It prints at most 150 lines."
	helpers += " `ork api refs NAME --match TEXT` keeps the uses whose enclosing function name contains TEXT."
	// S2170: a Codex reviewer or gate starts in its temp directory, not the worktree.
	cwd := "which is the worktree"
	if codexTempStartBrief(in) {
		cwd = "which is your temp directory in this run"
		helpers += fmt.Sprintf(" This run starts in its temp directory `%s`, not the worktree. The worktree is read-only for you: begin each command that runs in the worktree, `ork api` included, with `cd %s &&`.", in.TempDir, ShellWord(in.Worktree))
	}
	helpers += " The ork api commands read the current directory, " + cwd + ", and take no --root flag, except ork api spec and ork api config: they take --root DIR, the project folder named in the Check folder section when the brief names one; --match works with outline and refs. `ork api sym NAME PATH...` reads only those files or directories; sym takes no --match."
	if IsLocalVendor(in.Vendor) && !codexTempStartBrief(in) {
		helpers += " Run ork commands exactly as `ork api outline PATH --match TEXT`: `-C` is only for go and git; ork takes no `-C` and runs in your worktree."
	}
	// S1135 (adj 1273): with cited paths, outline, sym and refs also read them.
	// The role overrides below replace the whole helpers text, so they drop it.
	if len(in.CitedPaths) > 0 {
		what := "the paths the slice cites"
		if len(in.ReadGrants) > 0 {
			what = "the paths the slice cites or the owner granted" // adj 1274
		}
		helpers += " `ork api outline`, `sym` and `refs` also read " + what + ", given as absolute paths (adj 1273)."
	}
	if in.Role == RoleSpecDraft || (in.Role == RoleSpecCheck && !in.Carve) {
		helpers += " Run `ork api spec ID` to print that slice's sections and the status of every adj key they cite again. Unlike outline and sym, it has no 150-line cap, and it does not need the daemon."
		helpers += " Run `ork api config KEY` to print one slicer config value of the project, such as `changelog_categories`, to confirm a value a spec cites; it is read-only."
		helpers += " Run `ork api pyinspect NAME` to check a claim about the Python standard library that a spec cites: it prints the signature and doc of one name, or its source with --source."
	}
	if in.Role == RoleReviewer || in.Role == RoleGate || in.Role == RoleArchitect {
		helpers += " Run `ork api changed` before `git diff` or `git show`. It prints the branch's changed files and the changed functions and tests by name and line range. It prints at most 150 lines and needs no daemon."
	}
	// S1803 (adj 1195): reviewer and gate only. It lists new package, import and
	// license lines of a split file for the reviewer to judge. Grok plan mode
	// replaces the whole helpers text, so this sentence is stripped there too.
	if in.Role == RoleReviewer || in.Role == RoleGate {
		helpers += " For a refactor or move slice, run `ork api moved` to see whether every removed line came back as an added line in the same order. It lists new package, import and license lines for the reviewer to judge. It prints at most 150 lines and needs no daemon."
	}
	// The roles that give a Tests line also name ork api tests (S851, adj 867).
	if in.Role == RoleImplementer || in.Role == RolePart || in.Role == RoleGate {
		helpers += " Run `ork api tests [PKG...]` to count a go test run instead of reading its output: it prints the Tests: N passed, M failed line and the failed names, at most 150 lines."
		helpers += " Run `ork api tests --ci-path [PKG...]` to see what CI sees: PATH then holds only Go, git and system basics, with no claude, codex, grok, slicer or rg."
		helpers += " Run `ork api tests --symlink-tmpdir [PKG...]` to reproduce a failure that needs a symlinked TMPDIR, as on macOS; ork makes the link and removes it."
	}
	// S1123 (adj 1266): a claude or claude-local reviewer or gate is told the
	// project scripts it may run, each as the one command ReviewerScripts admits.
	if (in.Role == RoleReviewer || in.Role == RoleGate) && (in.Vendor == "claude" || in.Vendor == "claude-local") {
		if commands := reviewerScriptCommands(in.Worktree, in.ReviewerScripts); len(commands) > 0 {
			helpers += " The project allows these scripts for this role: run each as one plain command, with any arguments: `" + strings.Join(commands, "`, `") + "`."
		}
	}
	// S1082: LocalReadOnlyAllowlist admits the helpers for read-only Claude roles.
	if (in.ReadOnly || readOnlyRole(in.Role)) && (in.Vendor == "claude" || in.Vendor == "claude-local") {
		helpers += " " + readOnlyHelpersAllowed
	}
	// An implementer or part whose allowlist admits no ork api command is told
	// so instead (S994). The section stays in every brief (adj 817).
	if (in.Role == RoleImplementer || in.Role == RolePart) && len(in.Allow) > 0 && !checkCommandRunnable("ork api outline README.md", in.Worktree, in.Allow) {
		helpers = "This project's implementer allowlist does not admit `ork api`, so the ork api helpers are denied in this run. Use Grep to find a symbol and Read in line ranges instead."
	}
	// S964: codexRunner.Run starts a read-only Codex UI pass in the renders directory.
	if in.ReadOnly && in.Role == RoleUI && (in.Vendor == "codex" || in.Vendor == "codex-local") && in.TempDir != "" {
		helpers = fmt.Sprintf("This run starts in your renders directory `%s`, not the worktree. The ork api commands read the current directory and take no --root flag, so they cannot read the worktree in this run. Read worktree files by absolute path under `%s` instead.", filepath.Join(in.TempDir, "renders"), in.Worktree)
	}
	if grokPlan {
		helpers = "Grok plan mode asks for approval before an `ork api` command, and a prompt ends this run (S1080), so do not run any `ork api` command. Find a definition or a use with the grep tool, read files with read_file in line ranges, and see the change with git diff."
	}
	b.WriteString("## Helpers\n\n" + helpers + "\n\n")
	// The implementer, lead, part and finish briefs carry the resolved Files
	// list (S804). A parse error still inserts the text. Other roles, including
	// a carve brief, get no section. The command stays out of the Helpers paragraph.
	// S924 adds the Implement anchors section after it: each Implement step whose
	// line anchor does not hold the text it quotes or names, with the line where
	// that text is now in the worktree (the spec check's Citation anchors rule).
	// S954 puts the Files anchors moved section between them: in.AnchorDrift, the
	// Files anchors later commits moved or changed (runRound fills it).
	// S1031 adds a paragraph to Files resolution, before that section, naming
	// each Files path in in.DirtyPaths: its ranges are read from the changed file.
	if wantsFilesResolution(in) {
		filesBody := filesBodyFromSlice(in.SliceJSON)
		_, text, _ := codemap.ResolveFiles(briefProjectDir(in), in.SliceID, filesBody)
		b.WriteString("## Files resolution\n\n")
		b.WriteString(text)
		if !strings.HasSuffix(text, "\n") {
			b.WriteByte('\n')
		}
		b.WriteByte('\n')
		if note := filesDirtyNote(filesBody, projectDirtyPaths(in)); note != "" {
			b.WriteString(note + "\n\n")
		}
		if note := filesLineCountNote(filesBody); note != "" {
			b.WriteString(note + "\n\n")
		}
		if note := testdataLockNote(briefProjectDir(in), filesBody); note != "" {
			b.WriteString(note + "\n\n")
		}
		if note := specSymbolNote(briefProjectDir(in), in.SliceJSON); note != "" {
			b.WriteString(note + "\n\n")
		}
		if len(in.AnchorDrift) > 0 {
			b.WriteString("## Files anchors moved\n\n")
			for _, line := range in.AnchorDrift {
				b.WriteString(line + "\n")
			}
			b.WriteString("\nThese Files anchors were written before later commits moved or changed their lines; the current range comes from git diff since the slice's Files section was written. Use the current range, and re-read a changed range before you edit it.\n\n")
		}
	}
	if wantsFilesResolution(in) || (!in.Carve && (in.Role == RoleReviewer || in.Role == RoleGate)) {
		filesBody := filesBodyFromSlice(in.SliceJSON)
		findings := anchorQuoteFindings(briefProjectDir(in), ImplementBody(in.SliceJSON), filesBody)
		findings = append(findings, implementFilesMismatches(ImplementBody(in.SliceJSON), filesBody)...)
		if len(findings) > 0 {
			b.WriteString("## Implement anchors\n\n")
			for _, f := range findings {
				b.WriteString(f + "\n")
			}
			b.WriteString("\nThese Implement steps cite a line anchor whose lines do not hold the text the step quotes or names, or whose range disagrees with its Files line. ")
			if in.Role == RoleReviewer || in.Role == RoleGate {
				b.WriteString("An Implement anchor that disagrees with its Files line was likely not re-anchored with it; check the step against the Files range.\n\n")
			} else {
				b.WriteString("Re-anchor each of these steps from the line given before you edit.\n\n")
			}
		}
	}
	// S1081: surface named exclusions for reviewer and gate call-site checks.
	if !in.Carve && (in.Role == RoleReviewer || in.Role == RoleGate) {
		if clauses := withoutClauses(ImplementBody(in.SliceJSON)); len(clauses) > 0 {
			b.WriteString("## Implement exclusions\n\n")
			for _, clause := range clauses {
				b.WriteString(clause + "\n")
			}
			b.WriteString("\n" + implementExclusionsNote + "\n\n")
		}
	}
	if len(in.EnvLines) > 0 {
		b.WriteString("## Environment\n\n")
		for _, l := range in.EnvLines {
			b.WriteString(l + "\n")
		}
		b.WriteString("\n")
	}
	if in.Role == RoleUI {
		// Only vendors whose runners grant the write show it: Claude (S667)
		// and Codex (S670, probe 13; adj 685, 851, 852). Grok is deferred (adj 686).
		codexRenders := in.Vendor == "codex" || in.Vendor == "codex-local"
		if in.ReadOnly && (in.Vendor == "claude" || in.Vendor == "claude-local" || codexRenders) {
			fmt.Fprintf(&b, "The UI renders directory `%s` is also an exception to the workspace limit. Keep renders there, separately from TMPDIR.\n\n", filepath.Join(in.TempDir, "renders"))
		}
		renders := filepath.Join(in.TempDir, "renders")
		if in.RenderCLI {
			if codexRenders {
				b.WriteString("## CLI text renders\n\nFor ork CLI views, run this command; it names the worktree with go -C:\n\n")
				fmt.Fprintf(&b, "`go -C %s test ./internal/cli -run TestRenderCLIViews -renders %s`\n\n", ShellWord(in.Worktree), ShellWord(renders))
			} else {
				b.WriteString("## CLI text renders\n\nFor ork CLI views, run this from the worktree with the test flag:\n\n")
				fmt.Fprintf(&b, "`go test ./internal/cli -run TestRenderCLIViews -renders %s`\n\n", ShellWord(renders))
			}
			// The worktree's own renderFixtureNames, else ork's built-in list (S936).
			names := worktreeRenderFixtureNames(in.Worktree)
			if len(names) == 0 {
				names = defaultRenderFixtureNames
			}
			namesText := names[len(names)-1]
			if n := len(names); n > 1 {
				namesText = strings.Join(names[:n-1], ", ") + " and " + names[n-1]
			}
			b.WriteString("This writes status.txt, status-summary.txt, status-summary-long.txt, show.txt and help.txt into the renders directory, exactly as printed, without changing the tree. To write other views, add `-render-fixture NAME[,NAME...]` after `-renders`; it writes only NAME.txt for each name. The names are the five above (without .txt) and " + namesText + ". ork's approval card lists every `.txt` file in the renders directory. Keep at most 24 files in the renders directory in all, counting the TUI renders; the card drops the rest, so pick fixtures that keep the total at 24 or fewer. The CLI render test has only the `-renders` and `-render-fixture` flags. It has no `-render-size` and no `-render-print`; those are the TUI render test's flags. To read a CLI view, open its NAME.txt file.\n\n")
		}
		if in.RenderTUI {
			if codexRenders {
				b.WriteString("## TUI renders\n\nFor ork TUI views, run this command; it names the worktree with go -C:\n\n")
				fmt.Fprintf(&b, "`go -C %s test ./internal/tui -run TestRenderTUIViews -renders %s`\n\n", ShellWord(in.Worktree), ShellWord(renders))
			} else {
				b.WriteString("## TUI renders\n\nFor ork TUI views, run this from the worktree with the test flag:\n\n")
				fmt.Fprintf(&b, "`go test ./internal/tui -run TestRenderTUIViews -renders %s`\n\n", ShellWord(renders))
			}
			b.WriteString("This writes NAME-80x24.txt, NAME-120x40.txt and NAME-ascii.txt for each default fixture into the renders directory, as plain text, without changing the tree. The default fixtures are overview, roadmap, launch-confirm, approval-card and approval-render. To write others, add `-render-fixture NAME[,NAME...]`; it writes only those fixtures. To write another size, add `-render-size WxH[,WxH...]`; it writes one more NAME-WxH.txt for each size. To read a view without writing a file, add `-render-print` and `-v`; it prints each text to stdout under a `## NAME-SIZE` line. A TUI view with no fixture is not rendered: say so in your report. The default fixtures write 15 files. Keep at most 24 files in the renders directory in all, counting the CLI renders; the card drops the rest, so pick fixtures and sizes that keep the total at 24 or fewer.\n\n")
		}
		if !in.RenderCLI || !in.RenderTUI {
			missing := "CLI and TUI"
			if in.RenderCLI {
				missing = "TUI"
			} else if in.RenderTUI {
				missing = "CLI"
			}
			fmt.Fprintf(&b, "## Renders\n\nork's render test for the %s views is not in this worktree. Find how the project renders its views in its `AGENTS.md` and docs, and use only that tooling. Write the files into the renders directory `%s`. A view that tooling cannot render without changing the tree gets no file: say so in your report. Keep at most 24 files in the renders directory in all; the card drops the rest.\n\n", missing, renders)
		}
		fmt.Fprintf(&b, "## Test run patterns\n\nRun one test per command: `go -C %s test -run NAME PKG`", in.Worktree)
		if in.RenderCLI {
			fmt.Fprintf(&b, ", for example `go -C %s test -run TestRenderCLIViews ./internal/cli`", in.Worktree)
		}
		b.WriteString(", then the next test in its own command. A `go test -run` pattern must not contain an unquoted pipe: that makes a compound command, and the permission check denies it as multiple operations. Do not join test names in a pattern you write.\n\n")
		if (in.Vendor == "claude" || in.Vendor == "claude-local") && len(in.UIPassSkills) > 0 {
			fmt.Fprintf(&b, "## Skills\n\nLoad these skills for the UI pass: %s. If one is not available, say so in your report and go on.\n\n", strings.Join(in.UIPassSkills, ", "))
		}
		b.WriteString("## UI design doc\n\n")
		if in.UIDoc != "" {
			fmt.Fprintf(&b, "The project's UI design doc is `%s`. It is a path in the worktree. Judge the screens against it.\n\n", in.UIDoc)
		} else {
			b.WriteString("The registry names no UI design doc for this project. Find the project's own UI docs (start with its `AGENTS.md` and its docs directory) and its own view snapshots, and judge the screens against them.\n\n")
		}
	}
	if finalMessageReport(in) {
		// A read-only role, or a Codex write role (S928), cannot write the
		// report path; ork saves its final message there (adj 27,
		// role.report-io; S256, *proposed*).
		fmt.Fprintf(&b, "## Your files\n\nYour temp directory: %s\nYour report path: %s (ork saves your final message there; you cannot write it)\nGive your whole report as your final message, as plain text. Do not wrap it or any part of it in a code fence.\n\n", processTemp, in.ReportPath)
		if writesTMP {
			b.WriteString("You may create and change files under your temp directory with Edit or Write (for example a probe test). That is the only place you may write; the tree stays unchanged.")
			if in.Role == RoleReviewer || in.Role == RoleGate || in.Role == RoleArchitect {
				b.WriteString(" You may copy a file from the worktree into your temp directory with `cp WORKTREE/PATH TMPDIR`, then change the copy there, for example to overlay a product file for a revert probe. The destination must be exactly the temp directory path printed under \"Your temp directory\", with no trailing slash, no sub-directory and no file name; more than one worktree file may come before it, for example `cp WORKTREE/PATH1 WORKTREE/PATH2 TMPDIR`.")
				if len(ReviewerTempCopies(in.Worktree, in.TMPDir)) > 0 {
					fmt.Fprintf(&b, " For example, `cp %s/pkg/file.go %s` makes `%s/file.go`: the copy keeps its name.", in.Worktree, in.TMPDir, in.TMPDir)
				}
			}
			if in.Role == RoleReviewer || in.Role == RoleGate || in.Role == RoleSpecCheck || in.Role == RoleSpecDraft {
				b.WriteString(" You may run your own Python script from your temp directory with `python3 -I TMPDIR/SCRIPT.py ARGS`, where TMPDIR is the temp directory path printed under \"Your temp directory\". The arguments may name reference and cited paths. The command may hold no `..`.")
			}
			if tempCLIRunBrief(in) {
				fmt.Fprintf(&b, " To smoke-test the worktree's CLI you may run `HOME=TMPDIR XDG_CONFIG_HOME=TMPDIR XDG_STATE_HOME=TMPDIR go -C %s run ./cmd/NAME ARGS --root TMPDIR`, where TMPDIR is the temp directory path printed under \"Your temp directory\". The command must end in `--root` and that path.", in.Worktree)
			}
			if in.Role == RoleReviewer || in.Role == RoleGate || in.Role == RoleArchitect {
				b.WriteString(" To probe how Go behaves, you may write `probe.go` in your temp directory and run it with `go run TMPDIR/probe.go`, where TMPDIR is the temp directory path printed under \"Your temp directory\". The command must be exactly that: no other file name, no second file, no flags and no program arguments.")
			}
			b.WriteString("\n\n")
		} else if codexTempStartBrief(in) {
			// S2170, adj 1406: the Codex sandbox grants the temp directory only.
			b.WriteString("You may create and change files only under your temp directory, for example a probe test. That is the only place you may write; the worktree stays unchanged.\n\n")
		}
	} else {
		fmt.Fprintf(&b, "## Your files\n\nYour temp directory: %s\nYour report path: %s\n\n", processTemp, in.ReportPath)
	}
	if in.Resumed {
		if in.TreeUnchangedSince > 0 {
			// The status and fix-round sentences say what happened since the
			// role's last report (S455, adj 645, *proposed*).
			since := " No fix round has run since then."
			if in.FixRoundSince {
				since = " A fix round ran after that report and left the tree unchanged."
			}
			done := ""
			if in.SliceDone {
				done = " The slice is marked done."
			}
			fmt.Fprintf(&b, "## Resumed session\n\nork resumed your earlier session. The tree is unchanged since round %d, when you last reported.%s%s Before you judge or change anything, read again every file you cite. Do not repeat an earlier finding, verdict or answer without checking it against the tree as it is now.\n\n", in.TreeUnchangedSince, done, since)
		} else {
			b.WriteString("## Resumed session\n\nork resumed your earlier session. The worktree may have changed since your last report. Before you judge or change anything, run git status and git diff again and read again every file you cite. Do not repeat an earlier finding, verdict or answer without checking it against the tree as it is now.\n\n")
		}
		if tree := strings.TrimRight(in.Tree, "\n"); tree != "" {
			fence := fenceFor(tree)
			fmt.Fprintf(&b, "git status --porcelain when this round started:\n\n%s\n%s\n%s\n\n", fence, tree, fence)
		} else {
			b.WriteString("The tree had no uncommitted changes when this round started.\n\n")
		}
	}
	if in.Role == RoleImplementer && !in.Finish {
		b.WriteString("## Checks ork runs\n\n")
		if strings.ContainsAny(in.CheckCommand, "`\n") {
			fence := fenceFor(in.CheckCommand)
			fmt.Fprintf(&b, "ork runs this command, then `slicer check`, after the round, outside your sandbox:\n\n%s\n%s\n%s\n\n", fence, in.CheckCommand, fence)
		} else {
			b.WriteString("ork runs ")
			if in.CheckCommand != "" {
				fmt.Fprintf(&b, "`%s` and ", in.CheckCommand)
			}
			b.WriteString("`slicer check` after the round, outside your sandbox.")
			if s := quotedCheckParts(in.CheckCommand); s != "" {
				b.WriteString(" " + s)
			}
			b.WriteString("\n\n")
		}
	}
	if in.Role == RoleGate || in.Role == RoleReviewer || (in.Role == RoleSpecCheck && !in.Carve) {
		b.WriteString(checkCommandSections(in))
	}
	b.WriteString(doneWhen(in))
	for _, s := range in.Sections {
		body := earlierPointers(in, s.Title, s.Body)
		if grokPlan {
			body = strings.ReplaceAll(body, apiChangedSentence, "")
			body = strings.ReplaceAll(body, apiChangedDiffBase, "")
			body = strings.ReplaceAll(body, apiChangedUntracked, "")
		}
		fmt.Fprintf(&b, "## %s\n\n%s\n\n", s.Title, strings.TrimSpace(body))
	}
	if len(in.Earlier) > 0 {
		b.WriteString("## Earlier reports\n\n")
		for _, r := range in.Earlier {
			fmt.Fprintf(&b, "### %s\n\n%s\n\n", r.Name, strings.TrimSpace(r.Text))
		}
	} else if citesEarlier(in.Sections) {
		fmt.Fprintf(&b, "## Earlier reports\n\n%s\n\n", noEarlierReports(in))
	}
	return strings.TrimRight(b.String(), "\n") + "\n", nil
}

// The sentences that point a round section to the implementer's report under
// Earlier reports (S1455). states.go and split.go write them, and
// earlierPointers rewrites them when the brief holds no implementer report.
const (
	implementerReportPointer      = "The implementer's report is under Earlier reports."
	leadReportPointer             = "The lead's report is under Earlier reports."
	implementerAndReviewerPointer = "The implementer and reviewer reports are under Earlier reports."
	reviewerFindingPointer        = "For each reviewer finding under Earlier reports"
)

// The replacements for the pointers when the brief holds no implementer report
// (S1455; the wording is *proposed*, S1455).
const (
	noImplementerReport    = "This brief holds no implementer report."
	reviewerReportsPointer = "The reviewer reports are under Earlier reports."
	noReviewerReport       = "It holds no reviewer report either."
	earlierReviewerFinding = "For each earlier reviewer finding"
)

// earlierPointers returns the body of a round section with its pointers to
// Earlier reports (S1455) changed when the brief holds no implementer report.
// It acts only on the Review, UI pass, Architect review and Your part sections.
// A brief with an implementer report entry (a split lead's report included)
// keeps the pointers.
func earlierPointers(in BriefInput, title, body string) string {
	switch title {
	case "Review", "UI pass", "Architect review", "Your part":
	default:
		return body
	}
	if hasEarlierReport(in.Earlier, RoleImplementer) {
		return body
	}
	body = strings.ReplaceAll(body, implementerReportPointer, noImplementerReport)
	body = strings.ReplaceAll(body, leadReportPointer, noImplementerReport)
	if hasEarlierReport(in.Earlier, RoleReviewer) {
		return strings.ReplaceAll(body, implementerAndReviewerPointer, noImplementerReport+" "+reviewerReportsPointer)
	}
	body = strings.ReplaceAll(body, implementerAndReviewerPointer, noImplementerReport+" "+noReviewerReport)
	return strings.ReplaceAll(body, reviewerFindingPointer, earlierReviewerFinding)
}

// hasEarlierReport reports whether an earlier report is one of the role's
// (S1455): its name is the role, a dash and a number.
func hasEarlierReport(earlier []EarlierReport, role string) bool {
	return slices.ContainsFunc(earlier, func(r EarlierReport) bool { return strings.HasPrefix(r.Name, role+"-") })
}

// citesEarlier reports whether a round section points the role to Earlier
// reports (S1454).
func citesEarlier(sections []BriefSection) bool {
	return slices.ContainsFunc(sections, func(s BriefSection) bool { return s.CitesEarlier })
}

// noEarlierReports says why a brief that points to Earlier reports has none
// (S1454): a resumed session does not repeat them, a Handoff replaces them, and
// otherwise no earlier report could be read.
func noEarlierReports(in BriefInput) string {
	switch {
	case in.Resumed:
		return "None are in this brief: ork resumed your earlier session and does not repeat them. Reports written since your last round are not here either."
	case in.Handoff != nil:
		return "None are in this brief: this round starts from the Handoff section instead."
	default:
		return "None are in this brief: ork has no earlier report to include."
	}
}

// writeHandoff writes the Handoff section of a claude-local or codex-local
// implementer or part round (S1244, S1634). The open findings are the round's own Review findings
// or Checks failed section.
func writeHandoff(b *strings.Builder, in BriefInput) {
	h := in.Handoff
	b.WriteString("## Handoff\n\nork started a fresh session for this round; it does not resume an earlier one. Start from this handoff and the round sections below.\n\n")
	fmt.Fprintf(b, "Slice: %s\n\nChanged so far:\n\n", in.SliceID)
	stat, status := strings.TrimRight(h.DiffStat, "\n"), strings.TrimRight(h.Status, "\n")
	if stat == "" && status == "" {
		b.WriteString("No changes yet.\n\n")
	}
	if stat != "" {
		fence := fenceFor(stat)
		fmt.Fprintf(b, "git diff --stat HEAD:\n\n%s\n%s\n%s\n\n", fence, stat, fence)
	}
	if status != "" {
		fence := fenceFor(status)
		fmt.Fprintf(b, "Changed and untracked files (git status --porcelain):\n\n%s\n%s\n%s\n\n", fence, status, fence)
	}
	if in.ProgressFile != "" {
		fmt.Fprintf(b, "Progress note: %s (read it first)\n\n", in.ProgressFile)
	}
	switch {
	case h.RefusedOver:
		b.WriteString("Refused report: your last report was over 8 KB, so it is not shown here; write a new one.\n\n")
	case strings.TrimSpace(h.Refused) != "":
		refused := strings.TrimRight(h.Refused, "\n")
		fence := fenceFor(refused)
		fmt.Fprintf(b, "Refused report, as you wrote it:\n\n%s\n%s\n%s\n\n", fence, refused, fence)
	}
}

// specAnswersSection tells the implementer to apply the owner's spec-check
// answers to the slice's own text as its first step, and the reviewer to
// confirm that it did (S368). It is nil for the other roles and for the finish
// step, which edits no spec. The worktree's spec lacks the owner's answers, so
// a Check line or test name that an answer changed stays stale until then.
func specAnswersSection(role, slice string, finish bool) *BriefSection {
	if finish {
		return nil
	}
	switch role {
	case RoleImplementer:
		return &BriefSection{Title: "Apply the owner's spec answers first", Body: "As your first step, before any other work, apply every Owner decision above that changes the slice's own text (a Check line, a Failing test name, a Files entry) to the slice. Use `slicer edit " + slice + " --section NAME --text 'Body' --render --strict`. Quote the body with single quotes, never double quotes: a backtick inside double quotes is command substitution and the command is denied. A body that holds an apostrophe cannot be single-quoted; write it to a file in your temp directory and pass `--file PATH` instead of `--text`. ork runs a slice's backticked Check entries as commands. A dropped backticked flag is recorded as not a command and is not run, but any other dropped command is still run by ork and can pause the run. List each change under `Spec edits:` in report part 6. If no decision changes the slice's text, change nothing."}
	case RoleReviewer:
		return &BriefSection{Title: "Confirm the owner's spec answers were applied", Body: "Check that the slice's text (`slicer show " + slice + "`) matches every Owner decision above that changes it, and that the implementer listed those changes under `Spec edits:`. A decision that changed the slice's text and is missing from it is a [fix]."}
	}
	return nil
}

// deferredSection tells a role about the slicer check problems the newest
// round check deferred (adj 178, S279), not counting the slice's own Check
// rows, which are recorded after it (S1573). It is nil when that check deferred
// nothing. The reviewer and the gate name the problems in their reports as
// deferred, not as findings. The finish step's `--check` runs in the same
// behind worktree, so the implementer is told it may be red on exactly these.
func deferredSection(checks []runrec.CheckRecord, finish bool) *BriefSection {
	i := len(checks)
	for i > 0 && checks[i-1].Slice {
		i--
	}
	if i == 0 || len(checks[i-1].Deferred) == 0 {
		return nil
	}
	last := checks[i-1]
	body := "`slicer check` is red on the problems below. They name tracked items other than this slice, and the branch is behind its base branch, so main's code may be what fixes them. ork did not count them against this round. They are not findings against this diff: the landing merge and its re-check decide them.\n\n- " +
		strings.Join(last.Deferred, "\n- ") + "\n\n"
	if finish {
		body += "The `--check` in the finish step runs in the same worktree and may be red on exactly these problems and nothing else. That is expected: it is not an Owner needed item. If it is red on anything else, report that."
	} else {
		body += "If you mention them, name them in your report as deferred problems, not as findings. Do not fail the slice for them."
	}
	return &BriefSection{Title: "Deferred tracking problems", Body: body}
}

// uiNoRendersTitle titles the UI round's section for a diff that changes only
// test files under internal/tui, where no view changed (S584).
const uiNoRendersTitle = "No renders expected"

const uiNoRendersCLITitle = "No renders expected for CLI tests and docs"

// uiWebDashboardTitle titles the UI round's section for a diff that changes only
// the web dashboard (internal/relayreport and direct docs), where no TUI view
// changed (S1300).
const uiWebDashboardTitle = "Web dashboard only: no TUI renders"
const uiWebDashboardBody = "The diff changes only the web dashboard (`internal/relayreport` and docs), so no TUI view changed and no TUI renders are expected.\n\nWrite none of the `NAME-80x24.txt`, `NAME-120x40.txt` or `NAME-ascii.txt` files. To look at the page, run the CLI render command with `-render-fixture dashboard-html` (`go test ./internal/cli -run TestRenderCLIViews -renders DIR -render-fixture dashboard-html`, with DIR the renders directory); `dashboard-text` gives the page as text.\n\nSay so in your report."

// uiNoRendersTestsTitle titles the section for a diff of only CLI and TUI test
// files and docs that matches neither shape above (S774).
const uiNoRendersTestsTitle = "No renders expected for tests and docs"
const uiIdenticalRendersTitle = "Renders are identical at every size"
const uiIdenticalRendersBody = "The diff changes only CLI output, which does not depend on terminal width, so the 80x24, 120x40 and ascii renders of a view are identical.\n\nWrite one file per view, `VIEW-80x24.txt`, and no `VIEW-120x40.txt` or `VIEW-ascii.txt`.\n\nSay in your report that the sizes are identical."
const uiIdenticalRendersCLIBody = "The diff changes only CLI output, which does not depend on terminal width, so the 80x24, 120x40 and ascii renders of a view are identical.\n\nThe CLI render command writes one `NAME.txt` per fixture; keep those names and write no size variants of them. Write `VIEW-80x24.txt` only for a changed view that no fixture prints, and no `VIEW-120x40.txt` or `VIEW-ascii.txt`.\n\nSay in your report that the sizes are identical."

// uiCLIFixturesTitle titles the UI round's section that names the CLI render
// fixtures that print a changed internal/cli file (S678).
const uiCLIFixturesTitle = "CLI render fixtures for the changed output"

// doneWhen adds acceptance criteria without replacing any role's report format.
func doneWhen(in BriefInput) string {
	var items []string
	add := func(text string) { items = append(items, strings.Join(strings.Fields(text), " ")) }
	isGrok := in.Vendor == "grok" || in.Vendor == "grok-local"
	if in.Resumed {
		if in.TreeUnchangedSince > 0 {
			add("First re-read every cited file before judging or changing anything.")
		} else {
			add("First re-run git status and git diff and re-read every cited file before judging or changing anything.")
		}
	}
	if in.ReadOnly || readOnlyRole(in.Role) {
		add("You may only read the tree; no git or tracking writes. Give the whole report as your final message when the report path is read-only.")
		denied := deniedCommandForms
		if tempCLIRunBrief(in) {
			denied += " " + tempCLIRunException
		}
		if codexTempStartBrief(in) {
			// S2170: a Codex reviewer or gate starts in its temp directory, so Helpers has it
			// begin each worktree command with this cd; the denied forms allow only that prefix.
			denied += fmt.Sprintf(" The one exception is `cd %s &&` before a command that runs in the worktree, as Helpers says.", ShellWord(in.Worktree))
		}
		add(denied)
		if in.Vendor == "claude" || in.Vendor == "claude-local" {
			add(grepToolLine)
			add(grepScopeLine)
			if in.Role == RoleSpecCheck {
				add(specCheckSlicerLine)
			}
		}
		if in.ReadOnly && in.Role == RoleUI && in.Vendor == "claude" {
			// S416: a cloud UI pass runs on an allowlist, not plan mode (adj 372),
			// so it is told the forms it may run. Same list the runner sends.
			items = append(items, "Allowed forms, verbatim: "+strings.Join(CloudUIAllowlist(in.Worktree), "; ")+"; Edit and Write under "+in.TempDir+"; any other command is denied; run one plain command per shell call.")
		}
		if isGrok {
			add("Grok plan mode: the fixtures show git status --short, git diff -- PATH and git diff --check -- PATH running, plus the built-in file tools read_file, grep and list_dir. rg, slicer and test commands remain unverified.")
			add("Grok plan mode: this brief is the report contract. Do not write plan.md or any plan file and do not call exit_plan_mode; the report is your final message.")
			add("Use one command per call. Do not use &&, ;, a pipe, echo, a redirect or python3 -c.")
			add("A command that needs approval ends the run and loses the report unless a finished report was already produced. Do not issue one. Give the complete report as your final message.")
		}
	} else if !(in.Role == RoleImplementer && !in.Lead && in.Vendor == "claude-local") {
		items = append(items, "Allowed forms, verbatim: "+strings.Join(in.Allow, "; ")+"; any other command is denied; no pipes, no cd, no env prefix unless an entry allows it.")
		// S946: Claude write roles need the same -run guidance as read-only roles.
		if in.Vendor == "claude" || in.Vendor == "claude-local" {
			add(goTestRunForms)
		}
		if isGrok {
			// S305, adj 373: dontAsk mode with allow rules. A compound command is
			// denied (probe p2, 2026-11-07) and a denied command may end the run.
			add("Grok dontAsk mode: change files with the write and search_replace tools only (the Edit and Write entries above), never with a shell redirect, sed or a script.")
			add("Use one command per call. Do not use &&, ;, a pipe, echo, a redirect or python3 -c.")
			add("A command that needs approval ends the run and loses the report unless a finished report was already produced. Do not issue one. Give the complete report as your final message.")
		}
	}
	if (in.Role == RoleImplementer || in.Role == RolePart) && in.Vendor == "claude" && !in.ReadOnly {
		add("Change files with the Edit and Write tools only: no `sed -i`, no scripts (python or others), no heredocs, no redirects into files.")
		add("Run one plain command per shell call: no pipes, no `&&` or `;`, no command substitution, no `cd` (use absolute paths, `go -C DIR` and `git -C DIR`).")
		add("If a command is denied, use an allowed form; do not retry it another way.")
	}
	if (in.Role == RoleImplementer || in.Role == RolePart) && claudeVendor(in.Vendor) && !in.ReadOnly {
		rgWildcard := false
		for _, entry := range in.Allow {
			if strings.HasPrefix(entry, "Bash(rg") && strings.Contains(entry, "*") {
				rgWildcard = true
			}
		}
		if !rgWildcard {
			add(grepWriteLine)
		}
	}
	if in.Finish {
		for _, section := range in.Sections {
			if section.Title == "Finish step" {
				for _, line := range strings.Split(section.Body, "\n") {
					if strings.HasPrefix(line, "1. ") || strings.HasPrefix(line, "2. ") {
						add("Run in order: " + line)
					}
				}
			}
		}
		add("A denied finish command is not retried; report its verbatim command and denial under ## Owner needed as the orchestrator's to run (decision 93, engine.denials).")
		add("End the report with the exact heading ## Owner needed, or none beneath it when no question is open. Do not commit.")
	} else {
		switch in.Role {
		case RolePart:
			add("Change only your part's files, listed under Your part; run no slicer command that writes; run only your own tests, not the full suite.")
			add("Complete the report parts in the prompt in their stated order; self-check concurrency and handle lifetime, docs and mutation evidence for your files.")
			add("Item 4 has the literal line Tests: N passed, M failed, with integer counts of your own tests actually run; nothing may follow the counts. End with the exact unnumbered heading ## Owner needed. Both lines stand alone; skipped tests go under item 6.")
			add("Each test of your part is red before the code and green after; mutation-check every new assertion.")
		case RoleImplementer:
			add("Socket-bound tests may fail in sandbox; report as sandbox-limited. ork's round check is the evidence.")
			if in.Lead {
				add("In a first round, list every part under `## Parts`, before `## Owner needed`, one `- ID: files PATH, PATH; tests NAME, NAME` line each, or write `none`. In a fix round or the finish step, write no `## Parts` section. In a fix round you may hand a file's findings back to its part under `## Hand back` (or write `none`).")
			}
			add("Complete the report parts in the prompt in their stated order; docs updated with code in the same diff; self-check concurrency and handle lifetime, docs and mutation evidence.")
			add("Item 4 has the literal line Tests: N passed, M failed, with integer counts of tests actually run; nothing may follow the counts. End with the exact unnumbered heading ## Owner needed. Both lines stand alone; skipped tests go under item 6.")
			add("A denied or impossible check goes under item 6 with the verbatim command and denial text; never a made-up zero. Try allowed command forms; ork re-runs the checks outside the sandbox. Sandbox-limited checks are not owner questions.")
			sections := sliceChecklistSections(in.SliceJSON)
			for _, heading := range []string{"Failing tests", "Check"} {
				entries := checklistEntries(sections[heading])
				if len(entries) == 0 {
					add(heading + ": the slice lists none")
				}
				for _, entry := range entries {
					if heading == "Failing tests" {
						if in.Vendor == "claude-local" {
							add(entry + ": red before the code, green after.")
						} else {
							add(entry + ": red before the code, green after; mutation-check every new assertion.")
						}
					} else if !strings.Contains(entry, "HUMAN CHECK") {
						if onlyOrkRunsCheckEntry(entry, in) {
							add("Ork runs this line after the round; do not run it: " + quoteRunPipeSpans(entry))
						} else {
							item := "Run or report blocked: " + quoteRunPipeSpans(entry)
							if scriptCheckSandboxLimited(entry, in) {
								item += " " + scriptCheckMarker
							}
							add(item)
						}
					}
				}
				if heading == "Failing tests" && in.Vendor == "claude-local" && len(entries) > 0 {
					add("After the last listed test, mutation-check every new assertion once: break the product, see that assertion fail for the right reason, restore it, then run the full test suite of each affected project once.")
				}
			}
			for _, section := range in.Sections {
				switch section.Title {
				case "Review findings", "Gate FAIL", "Architect findings":
				default:
					continue
				}
				for _, line := range strings.Split(section.Body, "\n") {
					line = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(line), "- "))
					if finding, ok := strings.CutPrefix(line, "[fix] "); ok {
						add(finding + ": proving test or a stated reason it needs none; apply only this finding or explain with evidence why it is wrong.")
					}
				}
			}
		case RoleReviewer, RoleGate:
			add("Socket-bound tests may fail in sandbox; report them as sandbox-limited, not as findings. ork's round check is the evidence: its result and captured log, with the failing lines, are in the Ork round check result section; you need not run go test ./....")
			add("Each [fix] has file:line and a reproduction or a test; each [later] has proposed Importance, Urgency and Effort scores (1 to 3). Apply owner answers and keep findings within the slice.")
			// S1403, adj 1005 (brief.deny-probe-rows = spec-list): one probe row per
			// bullet of the slice's optional Not covered section. An empty or
			// missing section adds nothing.
			sections := sliceChecklistSections(in.SliceJSON)
			if strings.TrimSpace(sections["Not covered"]) != "" {
				for _, entry := range checklistEntries(sections["Not covered"]) {
					add("Probe: " + entry + "; it is judged as the spec says (a test or a stated reason).")
				}
			}
			if in.Role == RoleReviewer {
				add("A tracking step denied to the implementer is a Deviation for the orchestrator, never a [fix]: one untagged line under section (C), not a finding or a reason to start a fix round.")
				if in.Vendor == "claude" || in.Vendor == "claude-local" {
					add("Your permission allowlist comes from the ork build that started this run, so a permission this slice adds or changes is not in effect for you. If a command is denied, do not retry it another way: report the verbatim command and denial text as one untagged line under section (C) for the orchestrator to run; it is not a [fix] and does not start a fix round.")
				}
				add("Run only the commands under \"Implementer-runnable Check commands\" that your allowed forms permit. Do not issue the commands under \"Check commands ork runs\" or \"Orchestrator-run Check commands\": name them from ork's rows. A denial of such a line is not a finding.")
				add("Complete sections (A)-(D), marking findings CONFIRMED or PLAUSIBLE; end with the exact unnumbered heading ## Owner needed and questions or none. In gate mode use the gate's first line and one evidence line per criterion; put denied tracking in a Deviation for the orchestrator evidence line.")
			} else {
				add("Report first line exactly VERDICT: PASS or VERDICT: FAIL, with nothing else on that line; one evidence line per criterion. PASS requires resolved earlier blockers with proving tests, no [fix], no blocker owner finding, tests green, and docs match the code; otherwise FAIL.")
				add("For a tracking step denied to the implementer, add one Deviation for the orchestrator evidence line beside the criterion lines, never a [fix]; it is not a finding and starts no fix round.")
				add("Include the exact standalone line Tests: N passed, M failed with integer counts of tests actually run and nothing after the counts, or Tests: relied on ork round results when you ran no tests and relied on ork's round check; either Tests form may start with a list marker. End with the exact unnumbered heading ## Owner needed and questions or none.")
			}
			add("Report blocked checks with the verbatim command and denial text, apart from test counts; never claim an unrun check passed.")
		case RoleArchitect:
			add("Support placement, ownership, rollback, test-shape and direction findings with file:line and CONFIRMED or PLAUSIBLE; separate change-now from later. On second check, mark every earlier finding CONFIRMED-FIXED, PARTIAL or NOT-FIXED with evidence.")
			add("End the review with blockers or no blockers, then the exact unnumbered heading ## Owner needed with questions or none; in gate mode use its first line and evidence per criterion.")
			add("Name blocked checks and their verbatim command and denial text; do not claim unrun checks.")
		case RoleUI:
			renders := "Produce the required renders or explain each blocked view; list the files produced."
			for _, section := range in.Sections {
				if section.Title == uiNoRendersTitle {
					renders = "No renders are expected: the diff changes only test files under internal/tui. Write no render files and say so in your report."
				}
				if section.Title == uiNoRendersCLITitle {
					renders = "No renders are expected: the diff changes only CLI test files and docs. Write no render files and say so in your report."
				}
				if section.Title == uiNoRendersTestsTitle {
					renders = "No renders are expected: the diff changes only CLI and TUI test files and docs. Write no render files and say so in your report."
				}
			}
			add("Complete sections (A)-(D): findings name the view, size, visible defect, file:line, concrete edit and CONFIRMED or PLAUSIBLE. " + renders)
			add("End with the exact unnumbered heading ## Owner needed and questions or none; give no verdict. Each [later] has proposed Importance, Urgency and Effort scores (1 to 3).")
			add("Name checks or views you could not run or see, with the verbatim command and denial text when blocked.")
		case RoleSpecCheck:
			if in.Carve {
				add("Give a ## Slivers section with one ### N. Title block per sliver, in the order they run. Each has Files (one or two backticked paths), Failing tests and Check lists. Cut the slice so that every sliver is size S and effort 1; read the files the slice names so that each sliver names real files.")
				add("End with the exact unnumbered heading ## Owner needed and none beneath it when you carved the slice. When you cannot carve it into slivers of one or two files each, write no ## Slivers section and say why there.")
				add("State any unreadable slice or blocked read with its verbatim command and denial text; never invent a sliver.")
				break
			}
			add("Give one ## Slice ID section per slice in order, with Ready or structured owner questions. Only an unresolved owner decision is a question; close code-readable gaps yourself and respect settled decisions.")
			add("End with the exact unnumbered heading ## Owner needed and none beneath it; questions belong under their slices. Use that final section only for a whole-check blocker.")
			add("State any unreadable slice or blocked read with its verbatim command and denial text; never invent readiness.")
		case RoleSpecDraft:
			add("Give one ## Section NAME block for each of Why, Files, Failing tests, Implement and Check, in that order, holding the section's whole new text or the word unchanged. Every path under Files exists in the checkout or its line says (new).")
			add("End with the exact unnumbered heading ## Owner needed and none beneath it, or one structured question for each decision that is the owner's.")
			add("State any unreadable file or blocked read with its verbatim command and denial text; never invent a path.")
		}
	}
	// Keep even large slice sections below 40 physical lines without dropping items.
	if len(items) > 36 {
		items = append(items[:35], strings.Join(items[35:], " | "))
	}
	return "## Done when\n\n- [ ] " + strings.Join(items, "\n- [ ] ") + "\n\n"
}

const (
	directionBudget        = 8000 // bytes, the most a Direction section holds (S383)
	directionFooter        = 400  // bytes kept free for the closing lines
	directionTitle         = 120  // bytes of one title in the digest
	directionWorkers       = 8    // `slicer show` calls at the same time
	briefTitleDuplicateMin = 0.5
)

// directionSection is the Direction section of the reviewer's and the
// architect's brief (S383, *proposed*). ork reads the goals, the open items and
// the diff's paths once and gives the role the part that matters. When it
// cannot, the section tells the role to read the two sources itself, and the
// run goes on.
func (e *Engine) directionSection(ctx context.Context, rec runrec.Record) BriefSection {
	body, err := e.directionDigest(ctx, rec)
	if err != nil {
		return BriefSection{Title: "Direction", Body: "ork could not build the direction digest. Read the direction sources yourself: run `slicer goals --json --lean` and `slicer list --json --lean`, and `slicer show ID --json --lean` for an item that needs detail."}
	}
	return BriefSection{Title: "Direction", Body: body}
}

// directionEntry is one open item of the digest.
type directionEntry struct {
	item  slicercli.Item
	files []string
}

func (e *Engine) directionDigest(ctx context.Context, rec runrec.Record) (string, error) {
	root, err := e.slicerRoot(ctx, rec)
	if err != nil {
		return "", err
	}
	goals, err := e.d.Slicer.GoalsLean(ctx, root)
	if err != nil {
		return "", err
	}
	items, err := e.d.Slicer.List(ctx, root)
	if err != nil {
		return "", err
	}
	changed, err := e.branchPaths(ctx, rec)
	if err != nil {
		return "", err
	}
	current, err := e.d.Slicer.Show(ctx, root, rec.Item)
	if err != nil {
		return "", err
	}
	var why string
	if current.Slice != nil {
		for _, section := range current.Slice.Sections {
			if section.Heading == "Why" {
				why = section.Body
			}
		}
	}
	var open []directionEntry
	var selfTitle string
	for _, it := range items {
		if it.ID == rec.Item {
			selfTitle = it.Title
		}
		if it.ID != rec.Item && it.Status != "done" && it.Status != "retired" {
			open = append(open, directionEntry{item: it})
		}
	}
	// An item's Files come from its own `slicer show`; the list holds none.
	unread := make([]bool, len(open))
	var wg sync.WaitGroup
	slots := make(chan struct{}, directionWorkers)
	for i := range open {
		if !open[i].item.HasSlice {
			continue
		}
		wg.Add(1)
		slots <- struct{}{}
		go func() {
			defer func() { <-slots; wg.Done() }()
			detail, err := e.d.Slicer.Show(ctx, root, open[i].item.ID)
			if err != nil {
				unread[i] = true
				return
			}
			open[i].files = detail.Paths
		}()
	}
	wg.Wait()
	var duplicates, touching, rest []directionEntry
	unreadCount := 0
	for i, entry := range open {
		if unread[i] {
			unreadCount++
		}
		if whyContainsTitle(why, entry.item.Title) || similarTitles(selfTitle, entry.item.Title, briefTitleDuplicateMin) || titleNearlyMatches(selfTitle, entry.item.Title) {
			duplicates = append(duplicates, entry)
		} else if touchesPaths(entry.files, changed) {
			touching = append(touching, entry)
		} else {
			rest = append(rest, entry)
		}
	}
	return formatDirection(goals, duplicates, touching, rest, unreadCount), nil
}

// branchPaths lists the paths the slice changed against the base branch: the
// tracked changes since the merge base, which include the worktree's own, and
// the untracked files. The base is the main checkout's branch, as for a landing.
func (e *Engine) branchPaths(ctx context.Context, rec runrec.Record) ([]string, error) {
	_, paths, err := e.branchChange(ctx, rec)
	return paths, err
}

// branchChangeResult shares one branch read between reviewer sections.
type branchChangeResult struct {
	MergeBase string
	Paths     []string
	Err       error
}

// mergeBase reads the merge base of the worktree's HEAD and the main
// checkout's branch, the base a landing merges into.
func (e *Engine) mergeBase(ctx context.Context, rec runrec.Record) (string, error) {
	base, err := e.gitRead(ctx, e.proj.Path, "symbolic-ref", "--short", "HEAD")
	if err != nil {
		return "", fmt.Errorf("git symbolic-ref: %w", err)
	}
	base = strings.TrimSpace(base)
	if base == "" {
		return "", errors.New("the main checkout is not on a branch")
	}
	mergeBase, err := e.gitRead(ctx, rec.Worktree, "merge-base", base, "HEAD")
	if err != nil {
		return "", fmt.Errorf("git merge-base: %w", err)
	}
	return strings.TrimSpace(mergeBase), nil
}

// branchChange is branchPaths with the merge base the paths are measured from.
func (e *Engine) branchChange(ctx context.Context, rec runrec.Record) (string, []string, error) {
	mergeBase, err := e.mergeBase(ctx, rec)
	if err != nil {
		return "", nil, err
	}
	changed, err := e.gitRead(ctx, rec.Worktree, "diff", "--name-only", "-z", "--no-renames", "--no-relative", mergeBase)
	if err != nil {
		return "", nil, fmt.Errorf("git diff: %w", err)
	}
	untracked, err := e.gitRead(ctx, rec.Worktree, "ls-files", "--others", "--exclude-standard", "-z", "--full-name")
	if err != nil {
		return "", nil, fmt.Errorf("git ls-files: %w", err)
	}
	var paths []string
	for _, p := range strings.Split(changed+untracked, "\x00") {
		if p != "" {
			paths = append(paths, p)
		}
	}
	return mergeBase, paths, nil
}

// touchesPaths reports whether a path of files equals a changed path or is a
// directory that holds one.
func touchesPaths(files, changed []string) bool {
	for _, f := range files {
		f = strings.TrimSuffix(strings.TrimSpace(f), "/")
		if f == "" {
			continue
		}
		for _, c := range changed {
			if c == f || strings.HasPrefix(c, f+"/") {
				return true
			}
		}
	}
	return false
}

// cutTitle keeps a title on one line and under directionTitle bytes.
func cutTitle(title string) string {
	title = strings.Join(strings.Fields(title), " ")
	if len(title) <= directionTitle {
		return title
	}
	n := directionTitle - 3
	for n > 0 && !utf8.RuneStart(title[n]) {
		n--
	}
	return title[:n] + "..."
}

// formatDirection writes the digest: the goals, likely duplicates, items that touch the diff,
// then the others by id and title, in slicer's order, until the budget is used.
// It names how many open items it left out.
func formatDirection(goals *slicercli.Goals, duplicates, touching, rest []directionEntry, unread int) string {
	var b strings.Builder
	room := func(line string) bool { return b.Len()+len(line)+1 <= directionBudget-directionFooter }
	line := func(s string) bool {
		if !room(s) {
			return false
		}
		b.WriteString(s + "\n")
		return true
	}
	leftGoals := 0
	for _, group := range []struct {
		heading string
		records []slicercli.GoalRecord
	}{{"Goals:", goals.Records.Goal}, {"Non-goals:", goals.Records.NonGoal}} {
		line(group.heading)
		for _, r := range group.records {
			if r.Status != "" && r.Status != "active" {
				continue
			}
			if !line("- " + r.ID + " " + cutTitle(r.Title)) {
				leftGoals++
			}
		}
	}
	listed := 0
	line("\nLikely duplicates (at least 60% of title content words in this slice's Why, or a title like this slice's):")
	if len(duplicates) == 0 {
		line("- none")
	}
	for _, d := range duplicates {
		if line("- " + d.item.ID + " " + cutTitle(d.item.Title)) {
			listed++
		}
	}
	line("\nOpen items that touch this diff's files (id, title, status, dependencies):")
	if len(touching) == 0 {
		line("- none")
	}
	for _, t := range touching {
		deps := "no dependencies"
		if len(t.item.DependsOn) > 0 {
			deps = "depends on " + strings.Join(t.item.DependsOn, ", ")
		}
		if line("- " + t.item.ID + " " + cutTitle(t.item.Title) + " (" + t.item.Status + "; " + deps + ")") {
			listed++
		}
	}
	line("\nOther open items (id and title):")
	if len(rest) == 0 {
		line("- none")
	}
	for _, r := range rest {
		if line("- " + r.item.ID + " " + cutTitle(r.item.Title)) {
			listed++
		}
	}
	b.WriteString("\n")
	if unread > 0 {
		noun := "items"
		if unread == 1 {
			noun = "item"
		}
		fmt.Fprintf(&b, "Files unread for %d %s: ork could not read their Files, so they are not matched against the diff.\n", unread, noun)
	}
	if leftGoals > 0 {
		fmt.Fprintf(&b, "%d goals left out; run `slicer goals --json --lean` for all.\n", leftGoals)
	}
	total := len(duplicates) + len(touching) + len(rest)
	noun := "items"
	if total-listed == 1 {
		noun = "item"
	}
	fmt.Fprintf(&b, "%d open %s left out of %d. Read one with `slicer show ID --json --lean`.", total-listed, noun, total)
	return b.String()
}

// addSlicerCheckForItem adds the "slicer check for ITEM" section to a reviewer's
// or gate's brief (S1692, adj 1129): ork's own `slicer check --json` result for
// the run's item, from the run's newest check log that is not a slice row. It
// lists the item's problems and warnings and counts the others. It sets
// in.SlicerCheckSection when it adds the section; a log that cannot be read or
// has no such output adds nothing.
func addSlicerCheckForItem(in *BriefInput, runDir string, rec runrec.Record) {
	var check *runrec.CheckRecord
	for i := len(rec.Checks) - 1; i >= 0; i-- {
		if !rec.Checks[i].Slice {
			check = &rec.Checks[i]
			break
		}
	}
	if check == nil {
		return
	}
	text, err := readCheckLog(runDir, check.Log)
	if err != nil {
		return
	}
	ok, own, otherProblems, otherWarnings, found := slicerCheckForItem(text, rec.Item)
	if !found {
		return
	}
	var b strings.Builder
	fmt.Fprintf(&b, "ok: %t\n\n", ok)
	for _, line := range own {
		fmt.Fprintf(&b, "- %s\n", line)
	}
	if len(own) > 0 {
		b.WriteString("\n")
	}
	fmt.Fprintf(&b, "(%d problems and %d warnings for other items left out)", otherProblems, otherWarnings)
	in.Sections = append(in.Sections, BriefSection{Title: "slicer check for " + rec.Item, Body: b.String()})
	in.SlicerCheckSection = true
}

// slicerCheckRow says a Check line is `slicer check`, with optional --json,
// --lean or --root X (S1692, adj 1129).
func slicerCheckRow(command string) bool {
	words := strings.Fields(command)
	if len(words) < 2 || words[0] != "slicer" || words[1] != "check" {
		return false
	}
	for i := 2; i < len(words); i++ {
		switch words[i] {
		case "--json", "--lean":
		case "--root":
			i++
			if i == len(words) {
				return false
			}
		default:
			return false
		}
	}
	return true
}

// checkCommandSections uses the implementer's resolved allowlist, not the gate's.
func checkCommandSections(in BriefInput) string {
	var specs []json.RawMessage
	if json.Unmarshal([]byte(in.SliceJSON), &specs) != nil {
		specs = []json.RawMessage{json.RawMessage(in.SliceJSON)}
	}
	var b strings.Builder
	for _, raw := range specs {
		var spec struct{ ID string }
		_ = json.Unmarshal(raw, &spec)
		// The first group that fits: the implementer's allowlist, a line ork
		// runs itself outside the sandbox, else the orchestrator (S406, adj 454).
		var runnable, byOrk, orchestrator []string
		rewritten := false
		for _, entry := range sliceCheckCommands(string(raw)) {
			// List a -run pattern with | in single quotes, and judge the allowlist
			// on that form (S526, adj 659). ork runs the stored text, so the "ork
			// runs" group is judged on it too.
			command := quoteRunPipe(entry.command)
			// A Check line the allowlist holds under its DIR-substituted form (the
			// python3 grant, S1119, adj 1246) is judged and listed as that form.
			if sub := substituteWorktreeDir(command, in.Worktree); slices.Contains(in.Allow, "Bash("+sub+")") {
				command = sub
			}
			isRunnable := checkCommandRunnable(command, in.Worktree, in.Allow)
			// A claude or claude-local reviewer or gate runs on its read-only
			// allowlist, so an implementer-runnable command it does not admit
			// is marked as denied there (S996). It is the list the runner sends
			// (S1041).
			sandboxDenied := isRunnable && (in.Role == RoleReviewer || in.Role == RoleGate) &&
				(in.Vendor == "claude" || in.Vendor == "claude-local") &&
				!checkCommandRunnable(command, in.Worktree, append(ReviewerGateReadOnlyAllowlist(in.Worktree), ReviewerScripts(in.Worktree, in.ReviewerScripts)...))
			if in.Role == RoleReviewer || in.Role == RoleGate {
				processTemp := in.TMPDir
				if processTemp == "" {
					processTemp = in.TempDir
				}
				display := rendersInTempDir(command, processTemp)
				rewritten = rewritten || display != command
				command = display
			}
			switch {
			case in.SlicerCheckSection && slicerCheckRow(entry.command):
				// S1692: ork ran this `slicer check`; the slicer check for ITEM section holds its result.
				byOrk = append(byOrk, command+" (ork ran it; see the slicer check for "+in.SliceID+" section)")
			case isRunnable:
				if sandboxDenied {
					command += " (denied in your read-only sandbox: do not run it; judge it from the implementer's report and the checks ork runs)"
				}
				runnable = append(runnable, command)
			case checkRunByOrk(entry.command, in.Worktree, in.checkDir(), in.CheckPaths...):
				byOrk = append(byOrk, command)
			default:
				orchestrator = append(orchestrator, command)
			}
		}
		if in.Role == RoleSpecCheck {
			fmt.Fprintf(&b, "Check command classification for %s:\n\n", spec.ID)
		}
		for _, group := range []struct {
			title    string
			commands []string
		}{{"Implementer-runnable Check commands", runnable}, {"Check commands ork runs", byOrk}, {"Orchestrator-run Check commands", orchestrator}} {
			fmt.Fprintf(&b, "## %s\n\n", group.title)
			if len(group.commands) == 0 {
				b.WriteString("none\n")
			}
			for _, command := range group.commands {
				fmt.Fprintf(&b, "- %s\n", command)
			}
			b.WriteString("\n")
		}
		if rewritten {
			b.WriteString("A -renders directory in these commands is your temp directory, so the render writes nothing in the tree.\n\n")
		}
		if unparsed := unparsedCheckItems(sliceChecklistSections(string(raw))["Check"]); len(unparsed) > 0 {
			b.WriteString("## Check list items ork did not parse\n\n")
			b.WriteString("ork runs none of these. It parses a command from the leading backticked span of an entry, after stripping a leading \"- \" or \"* \" bullet; a body with no unindented \"- \" item stays one entry, and an Acceptance criteria block is dropped unless a \"Commands:\" line restores what follows it.\n\n")
			for _, span := range unparsed {
				fmt.Fprintf(&b, "- %s\n", span)
			}
			b.WriteString("\n")
		}
	}
	return b.String()
}

// unparsedCheckItems lists, in order, the backticked spans that start a Check
// list item (any marker) but are the command of no checkBodyCommands result (S1936).
func unparsedCheckItems(body string) []string {
	parsed := map[string]bool{}
	for _, cmd := range checkBodyCommands(body) {
		parsed[cmd.command] = true
	}
	var out []string
	for _, line := range strings.Split(body, "\n") {
		if strings.Contains(line, "HUMAN CHECK") || strings.Contains(line, "[AFTER LAND]") {
			continue
		}
		rest := strings.TrimLeft(line, " \t")
		// Consume list marker.
		if rest == "" || (rest[0] != '-' && rest[0] != '*' && rest[0] != '+' && !(rest[0] >= '0' && rest[0] <= '9')) {
			continue
		}
		i := 0
		if rest[0] >= '0' && rest[0] <= '9' {
			for i < len(rest) && rest[i] >= '0' && rest[i] <= '9' {
				i++
			}
			if i >= len(rest) || (rest[i] != '.' && rest[i] != ')') {
				continue
			}
			i++
		} else {
			i = 1
		}
		if i >= len(rest) || (rest[i] != ' ' && rest[i] != '\t') {
			continue
		}
		rest = strings.TrimLeft(rest[i:], " \t")
		if !strings.HasPrefix(rest, "`") {
			continue
		}
		end := strings.IndexByte(rest[1:], '`')
		if end < 0 {
			continue
		}
		span := strings.TrimSpace(rest[1 : 1+end])
		if span == "" || parsed[span] {
			continue
		}
		out = append(out, span)
	}
	return out
}

// onlyOrkRunsCheckEntry reports whether a Check entry holds commands that only
// ork runs (S754, adj 790): the implementer's allowlist is set, the
// entry has at least one command, no command is implementer-runnable and every
// command is run by ork. DIR is replaced by the worktree before the judgment.
func onlyOrkRunsCheckEntry(entry string, in BriefInput) bool {
	if len(in.Allow) == 0 {
		return false
	}
	commands := checkBodyCommands("- " + entry)
	if len(commands) == 0 {
		return false
	}
	for _, command := range commands {
		text := substituteWorktreeDir(command.command, in.Worktree)
		if checkCommandRunnable(quoteRunPipe(text), in.Worktree, in.Allow) || !checkRunByOrk(text, in.Worktree, in.checkDir(), in.CheckPaths...) {
			return false
		}
	}
	return true
}

const scriptCheckMarker = "If this is refused as needing approval, do not retry it another way: report it as sandbox-limited. ork runs this line after the round."

// scriptCheckSandboxLimited reports whether a Check entry is a bash or sh
// script line a Claude implementer may run (its allowlist admits it) and ork
// also runs after the round, so a refusal is reported as sandbox-limited.
func scriptCheckSandboxLimited(entry string, in BriefInput) bool {
	if !claudeVendor(in.Vendor) {
		return false
	}
	commands := checkBodyCommands("- " + entry)
	if len(commands) == 0 {
		return false
	}
	command := commands[0].command
	word := leadingCommandWord(command)
	if word != "bash" && word != "sh" {
		return false
	}
	text := substituteWorktreeDir(command, in.Worktree)
	if !checkCommandRunnable(quoteRunPipe(text), in.Worktree, in.Allow) {
		return false
	}
	return checkRunByOrk(text, in.Worktree, in.checkDir(), in.CheckPaths...)
}

// quoteRunPipe wraps an unquoted -run pattern that holds | in single quotes, so
// a read-only role can run the command as written: the permission check scans
// an unquoted | as a second operation (S526, adj 659). The command splits into
// words on whitespace outside quotes. A word -run is followed by the pattern
// word, or the word is -run=PATTERN. The pattern is left alone when its | is
// first, last or doubled, or when it holds a quote, a backslash, $, a backtick,
// ;, &, < or >. Every other word and all whitespace stay byte for byte.
func quoteRunPipe(command string) string {
	type word struct{ start, end int }
	var words []word
	var quote byte
	start := -1
	for i := 0; i < len(command); i++ {
		c := command[i]
		space := quote == 0 && (c == ' ' || c == '\t' || c == '\n' || c == '\r')
		if space {
			if start >= 0 {
				words = append(words, word{start, i})
				start = -1
			}
			continue
		}
		if start < 0 {
			start = i
		}
		switch {
		case quote == 0 && (c == '\'' || c == '"'):
			quote = c
		case c == quote:
			quote = 0
		}
	}
	if start >= 0 {
		words = append(words, word{start, len(command)})
	}
	var b strings.Builder
	last := 0
	wrap := func(from, to int) {
		pattern := command[from:to]
		if from < last || !quotablePipePattern(pattern) {
			return
		}
		b.WriteString(command[last:from])
		b.WriteString("'" + pattern + "'")
		last = to
	}
	for i, w := range words {
		text := command[w.start:w.end]
		switch {
		case text == "-run" && i+1 < len(words):
			wrap(words[i+1].start, words[i+1].end)
		case strings.HasPrefix(text, "-run="):
			wrap(w.start+len("-run="), w.end)
		}
	}
	b.WriteString(command[last:])
	return b.String()
}

// rendersInTempDir moves a relative -renders path to the role's process temp
// directory (S887). Only an unquoted, literal path word is replaced; every
// other byte, including whitespace, stays as written.
func rendersInTempDir(command, tempDir string) string {
	if tempDir == "" {
		return command
	}
	type word struct{ start, end int }
	var words []word
	var quote byte
	start := -1
	for i := 0; i < len(command); i++ {
		c := command[i]
		if quote == 0 && strings.ContainsRune(" \t\n\r", rune(c)) {
			if start >= 0 {
				words = append(words, word{start, i})
				start = -1
			}
			continue
		}
		if start < 0 {
			start = i
		}
		switch {
		case quote == 0 && (c == '\'' || c == '"'):
			quote = c
		case c == quote:
			quote = 0
		}
	}
	if start >= 0 {
		words = append(words, word{start, len(command)})
	}
	var b strings.Builder
	last := 0
	for i, w := range words {
		if w.start < last {
			continue // already replaced as the path of the word before
		}
		text := command[w.start:w.end]
		switch {
		case text == "-renders" && i+1 < len(words):
			w = words[i+1]
		case strings.HasPrefix(text, "-renders="):
			w.start += len("-renders=")
		default:
			continue
		}
		path := command[w.start:w.end]
		if path == "" || filepath.IsAbs(path) || strings.ContainsAny(path, "'\"$`") {
			continue
		}
		b.WriteString(command[last:w.start])
		b.WriteString(ShellWord(filepath.Join(tempDir, "renders")))
		last = w.end
	}
	b.WriteString(command[last:])
	return b.String()
}

func quotablePipePattern(pattern string) bool {
	return strings.Contains(pattern, "|") && !strings.HasPrefix(pattern, "|") && !strings.HasSuffix(pattern, "|") &&
		!strings.Contains(pattern, "||") && !strings.ContainsAny(pattern, "'\"\\$`;&<>\n")
}

// quoteRunPipeSpans applies quoteRunPipe to the backtick spans of a Check entry
// and leaves the text outside the backticks as written.
func quoteRunPipeSpans(entry string) string {
	parts := strings.Split(entry, "`")
	for i := 1; i < len(parts); i += 2 {
		parts[i] = quoteRunPipe(parts[i])
	}
	return strings.Join(parts, "`")
}

var envAssignment = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*=`)

// gofmtTestZ matches a whole Check line test -z "$(gofmt -l DIRS)" (S1775).
var gofmtTestZ = regexp.MustCompile(`^test -z "\$\(gofmt -l ([^"$()\\]+)\)"$`)

type sliceCheckCommand struct {
	command string
	empty   bool
	// outside is the entry's text outside the backticks, so an entry warns once
	// about a second command.
	outside string
	// exit is the exit code the line expects, from "exits N" right after the
	// command's closing backtick; 0 when it says none (S1315,
	// checks.expected-exit).
	exit int
	// nonzero is set when the words right after the command are "exits
	// nonzero" or "exits non-zero": the line expects any exit but 0 (S1315,
	// checks.expected-exit).
	nonzero bool
}

// expectedExit matches the words right after a command's closing backtick that
// state the exit the line expects (S1315, checks.expected-exit, adj 980).
var expectedExit = regexp.MustCompile(`(?i)^\s*exits\s+(non-?zero|\d+)\b`)

// proseStart is how a prose warning quotes a lead: its first two words, or up
// to and including the first word that ends in ":" (S935).
func proseStart(lead string) string {
	words := strings.Fields(lead)
	n := 0
	for n < len(words) && n < 2 {
		n++
		if strings.HasSuffix(words[n-1], ":") {
			break
		}
	}
	return strings.Join(words[:n], " ")
}

// SliceCheckDir is the folder a slice Check row runs in and is validated in
// (S1642, *proposed*): the project folder inside the worktree, the folder the
// project check runs in (CheckDir). The project's path relative to its
// repository (git's --show-prefix) is joined to the worktree. It returns
// projectPath, the same project folder in the main checkout, when the
// worktree or that folder does not exist yet or git cannot name the prefix.
// gitBin is the git binary; empty means "git".
func SliceCheckDir(ctx context.Context, gitBin, projectPath, worktree string) string {
	if gitBin == "" {
		gitBin = "git"
	}
	if info, err := os.Stat(worktree); err != nil || !info.IsDir() {
		return projectPath
	}
	prefix, err := projectPrefixWith(ctx, gitBin, projectPath)
	if err != nil {
		return projectPath
	}
	if prefix == "" {
		return worktree
	}
	dir := filepath.Join(worktree, filepath.FromSlash(prefix))
	if info, err := os.Stat(dir); err != nil || !info.IsDir() {
		return projectPath
	}
	return dir
}

// SliceCheckCommandWarnings flags unrunnable commands and missing path arguments,
// and the advisory rewrap phrase warnings (S1312) and wrapped count warnings
// (S1424). The caller supplies the worktree, or the checkout before that tree
// exists.
// A first word that names a Files path is exempt only while that path does not
// exist there.
func SliceCheckCommandWarnings(raw, worktree string) []string {
	return append(SliceCheckBlockingWarnings(raw, worktree), SliceCheckAdvisoryWarnings(raw, worktree)...)
}

// SliceCheckBlockingWarnings is SliceCheckCommandWarnings without the advisory
// warnings. These refuse a run start and hold a spec check (S1312).
func SliceCheckBlockingWarnings(raw, worktree string) []string {
	sections := sliceChecklistSections(raw)
	warnings := checkCommandWarnings(checkBodyEntries(sections["Check"]), sections["Files"], worktree, worktree)
	return append(warnings, untickedCommandWarnings(sections["Check"])...)
}

// SliceCheckAdvisoryWarnings returns the warnings that only inform. They appear
// in the run plan and never refuse a run start or hold a spec check (S1312,
// adj 1370). dir is the folder the Check rows run in; the wrapped count
// warnings read the Markdown files there (S1424).
func SliceCheckAdvisoryWarnings(raw, dir string) []string {
	sections := sliceChecklistSections(raw)
	entries := checkBodyEntries(sections["Check"])
	return append(rewrapPhraseWarnings(sections["Implement"], entries), wrappedCountWarnings(entries, dir)...)
}

// rewrapPhraseWarnings warns about each Check entry that runs rg or grep with a
// phrase holding a space and no multiline flag, when implement says to rewrap:
// a rewrap can split a single-line phrase across two lines (S1312). It gives one
// warning per such entry.
func rewrapPhraseWarnings(implement string, entries []checkEntry) []string {
	if !strings.Contains(strings.ToLower(implement), "rewrap") {
		return nil
	}
	var warnings []string
	for _, entry := range entries {
		if entry.leading && rewrapPhraseCommand(entry.command.command) {
			warnings = append(warnings, fmt.Sprintf(`Check entry %q: Implement says to rewrap, and a single-line phrase can split across lines; match one word, or use rg -U with \s+ between the words.`, entry.command.command))
		}
	}
	return warnings
}

// rewrapPhraseCommand reports whether command has a simple rg or grep command
// with a non-flag word that holds a space, and no -U, --multiline or -z flag.
func rewrapPhraseCommand(command string) bool {
	for _, words := range simpleCommands(command) {
		i := 0
		for i < len(words) && envAssignment.MatchString(words[i].text) {
			i++
		}
		if i >= len(words) || words[i].text != "rg" && words[i].text != "grep" {
			continue
		}
		args := words[i+1:]
		multiline := slices.ContainsFunc(args, func(w shellWord) bool {
			return w.text == "-U" || w.text == "--multiline" || w.text == "-z"
		})
		if multiline {
			continue
		}
		for _, w := range args {
			if !strings.HasPrefix(w.text, "-") && strings.Contains(w.text, " ") {
				return true
			}
		}
	}
	return false
}

// CheckBodyCommandWarnings checks draft text using the slice-check parser.
func CheckBodyCommandWarnings(body, files, worktree string) []string {
	warnings := checkCommandWarnings(checkBodyEntries(body), files, worktree, worktree)
	return append(warnings, untickedCommandWarnings(body)...)
}

// untickedCommandWarnings flags each entry after a "Commands:" line, up to an
// "Acceptance criteria:" line, that has no backticked span (S1007).
// checkBodyCommands reads only backticked spans, so such an entry would add no
// command. Human and after-land entries are skipped as checkBodyCommands skips
// them. A body with no "Commands:" line gives none.
func untickedCommandWarnings(body string) []string {
	var block []string
	in := false
	for _, line := range strings.Split(body, "\n") {
		switch strings.TrimSpace(line) {
		case "Commands:":
			in = true
		case "Acceptance criteria:":
			in = false
		default:
			if in {
				block = append(block, line)
			}
		}
	}
	var warnings []string
	for _, entry := range checklistEntries(strings.Join(block, "\n")) {
		text := strings.TrimSpace(entry)
		if text == "" || strings.Contains(entry, "`") || strings.Contains(entry, "HUMAN CHECK") || strings.Contains(entry, "[AFTER LAND]") {
			continue
		}
		warnings = append(warnings, fmt.Sprintf("Check entry %q under Commands: has no backticked command; ork runs only backticked commands, so put the command in backticks", text))
	}
	return warnings
}

// filesPathNotYet reports whether a relative path inside the worktree does not
// exist yet. Any other Lstat result, or a path outside the worktree, is false.
func filesPathNotYet(path, worktree string) bool {
	if filepath.IsAbs(path) {
		return false
	}
	full := filepath.Join(worktree, path)
	rel, err := filepath.Rel(worktree, full)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return false
	}
	_, err = os.Lstat(full)
	return errors.Is(err, fs.ErrNotExist)
}

func isPathArgument(w shellWord) bool {
	first, _, _ := strings.Cut(w.text, "/")
	if strings.Contains(first, ":") || first != "." && first != ".." && strings.Contains(first, ".") {
		return false
	}
	return !w.quoted && !w.dynamic && !strings.HasPrefix(w.text, "-") &&
		!filepath.IsAbs(w.text) && strings.Contains(w.text, "/") &&
		!strings.Contains(w.text, "://") && !strings.HasSuffix(w.text, "...")
}

func missingPathArguments(command string, paths map[string]bool, worktree string) []string {
	var missing []string
	seen := map[string]bool{}
	for _, words := range simpleCommands(command) {
		i := 0
		for i < len(words) && envAssignment.MatchString(words[i].text) {
			i++
		}
		for i++; i < len(words); i++ {
			w := words[i]
			switch w.text {
			case "-run", "-bench", "-skip":
				i++ // The next word is a test pattern, not a path.
				continue
			case "-renders":
				i++ // The next word is the directory the render tests create.
				continue
			}
			if !isPathArgument(w) || seen[w.text] || !filesPathNotYet(w.text, worktree) {
				continue
			}
			path := filepath.Clean(strings.TrimPrefix(w.text, "./"))
			exempt := paths[path]
			for file := range paths {
				if strings.HasPrefix(file, path+string(filepath.Separator)) {
					exempt = true
					break
				}
			}
			// A path below a Files folder that the slice creates is exempt too.
			for file := range paths {
				if strings.HasPrefix(path, file+string(filepath.Separator)) && filesPathNotYet(file, worktree) {
					exempt = true
					break
				}
			}
			if !exempt {
				missing = append(missing, w.text)
				seen[w.text] = true
			}
		}
	}
	return missing
}

// checkCommandWarnings skips a command word that names a Files path only while
// that path does not exist; an existing one must be on PATH or be an
// executable regular file in the worktree.
//
// Only a span that starts an entry runs (S1642, *proposed*). A later span that
// the S1008 rule would have run, and a span inside prose whose first word is
// runnable, warn that they do not run; a prose span whose first word is not
// runnable is prose and gives no warning.
func checkCommandWarnings(entries []checkEntry, files, worktree, dir string) []string {
	paths := checkFilesPaths(files)
	var warnings []string
	for _, entry := range entries {
		if !entry.leading {
			for _, span := range entry.spans {
				if checkWordRunnable(leadingCommandWord(span), worktree, dir, paths) {
					warnings = append(warnings, fmt.Sprintf("Check line %q: span %q does not run, since it does not start the row; start the row with the command", entry.lead, span))
				}
			}
			continue
		}
		command := entry.command
		for _, name := range secondCommands(command.outside) {
			warnings = append(warnings, fmt.Sprintf("Check entry %q: text outside the backticks names a second command %q; put each command in its own backticked entry", command.command, name))
		}
		for _, span := range entry.later {
			warnings = append(warnings, fmt.Sprintf("Check entry %q: a later span %q does not run, since only a span that starts the row runs; put it in its own entry", command.command, span))
		}
		// Leading NAME=value words are environment, as plainCheckRow reads them.
		word := leadingCommandWord(command.command)
		if !checkWordRunnable(word, worktree, dir, paths) {
			warnings = append(warnings, fmt.Sprintf("Check entry %q: first word %q is not a runnable command", command.command, word))
			continue
		}
		for _, path := range missingPathArguments(command.command, paths, worktree) {
			warnings = append(warnings, fmt.Sprintf("Check entry %q: path argument %q does not exist in the worktree", command.command, path))
		}
	}
	return warnings
}

// checkFilesPaths is the set of paths a Files section names, with a line
// anchor and a leading ./ removed. Changed Files replace the current list
// before this runs, as CheckDraftCheck already does.
func checkFilesPaths(files string) map[string]bool {
	paths := map[string]bool{}
	for _, m := range backticked.FindAllStringSubmatch(files, -1) {
		paths[filepath.Clean(strings.TrimPrefix(lineAnchor.ReplaceAllString(strings.TrimSpace(m[1]), ""), "./"))] = true
	}
	return paths
}

// leadingCommandWord is the first word of command after leading NAME=value
// words, as checkCommandWarnings reads it.
func leadingCommandWord(command string) string {
	word, end := scanWord(command, 0)
	for envAssignment.MatchString(word.text) && end < len(command) {
		start := end
		for start < len(command) && (command[start] == ' ' || command[start] == '\t') {
			start++
		}
		next, nextEnd := scanWord(command, start)
		if nextEnd <= start {
			break
		}
		word, end = next, nextEnd
	}
	return word.text
}

// checkWordRunnable reports whether word is a command the Check lint would
// run. A word is runnable when it is on PATH, or it is an executable regular
// file inside the worktree, or it is a Files path that does not exist yet. A
// relative word is read from dir, the folder the row runs in, and must stay
// inside worktree (S1750).
func checkWordRunnable(word, worktree, dir string, paths map[string]bool) bool {
	runnable := paths[filepath.Clean(strings.TrimPrefix(word, "./"))] && filesPathNotYet(word, worktree)
	if filepath.IsAbs(word) || !strings.ContainsRune(word, filepath.Separator) {
		if _, err := exec.LookPath(word); err == nil {
			runnable = true
		}
	}
	// os/exec finds a bare name only on PATH, never in the worktree.
	if filepath.IsAbs(word) || strings.ContainsRune(word, filepath.Separator) {
		path := word
		if !filepath.IsAbs(path) {
			path = filepath.Join(dir, path)
		}
		rel, err := filepath.Rel(worktree, path)
		if err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
			if info, err := os.Stat(path); err == nil && info.Mode().IsRegular() && info.Mode().Perm()&0o111 != 0 {
				runnable = true
			}
		}
	}
	return runnable
}

// sliceCheckCommands shares the backtick splitter with the role briefs.
// Human and after-land checks remain owned by their existing workflows.
// Entries after an "Acceptance criteria:" line, up to a "Commands:" line or the
// end of the section, are prose and add no command (S407, adj 448).
func sliceCheckCommands(raw string) []sliceCheckCommand {
	return checkBodyCommands(sliceChecklistSections(raw)["Check"])
}

func checkBodyCommands(body string) []sliceCheckCommand {
	var commands []sliceCheckCommand
	for _, entry := range checkBodyEntries(body) {
		if entry.leading {
			commands = append(commands, entry.command)
		}
	}
	return commands
}

// checkEntry is one Check entry as the spec check reads it (S1642, *proposed*).
// Only a backticked span that starts the entry runs; a later span, or a span
// inside prose, never runs.
type checkEntry struct {
	// leading is set when a span starts the entry; command is then the command.
	leading bool
	command sliceCheckCommand
	// later are the spans after a leading command that the S1008 joining rule
	// would have run as commands: the entry's own wording joins them to it.
	later []string
	// lead is the prose that starts an entry with no leading span, quoted as
	// proseStart quotes it; spans are every non-empty span of such an entry.
	lead  string
	spans []string
}

// checkEntryBullet is text with a leading "- " or "* " bullet removed.
func checkEntryBullet(text string) string {
	text = strings.TrimSpace(text)
	for _, bullet := range []string{"-", "*"} {
		if text == bullet || strings.HasPrefix(text, bullet+" ") {
			return strings.TrimSpace(strings.TrimPrefix(text, bullet))
		}
	}
	return text
}

// checkBodyEntries reads each Check entry of body that ork does not skip as a
// human or after-land check, in order.
func checkBodyEntries(body string) []checkEntry {
	var entries []checkEntry
	for _, entry := range checklistEntries(withoutAcceptanceCriteria(body)) {
		if strings.Contains(entry, "HUMAN CHECK") || strings.Contains(entry, "[AFTER LAND]") {
			continue
		}
		parts := strings.Split(entry, "`")
		var outside []string
		for i := 0; i < len(parts); i += 2 {
			outside = append(outside, parts[i])
		}
		lead := checkEntryBullet(parts[0])
		var e checkEntry
		if lead == "" && len(parts) > 2 && strings.TrimSpace(parts[1]) != "" {
			// These wordings share the empty-output rule (S419, S525, adj 468).
			lower := strings.ToLower(entry)
			empty := strings.Contains(lower, "prints nothing") || strings.Contains(lower, "must print nothing") ||
				strings.Contains(lower, "finds nothing") || strings.Contains(lower, "matches nothing") || strings.Contains(lower, "returns nothing")
			e.leading = true
			e.command = sliceCheckCommand{command: strings.TrimSpace(parts[1]), empty: empty, outside: strings.Join(outside, " ")}
			// Only the words right after the closing backtick state an
			// expected exit (S1315, checks.expected-exit).
			if m := expectedExit.FindStringSubmatch(parts[2]); m != nil {
				if n, err := strconv.Atoi(m[1]); err == nil {
					e.command.exit = n
				} else if strings.HasPrefix(strings.ToLower(m[1]), "non") {
					e.command.nonzero = true
				}
			}
			prevJoined, between := true, ""
			for i := 3; i+1 < len(parts); i += 2 {
				between += parts[i-1]
				span := strings.TrimSpace(parts[i])
				if span == "" {
					continue
				}
				joined := prevJoined && joinsCommand(between)
				prevJoined, between = joined, ""
				if joined {
					e.later = append(e.later, span)
				}
			}
		} else {
			e.lead = proseStart(lead)
			for i := 1; i+1 < len(parts); i += 2 {
				if span := strings.TrimSpace(parts[i]); span != "" {
					e.spans = append(e.spans, span)
				}
			}
		}
		entries = append(entries, e)
	}
	return entries
}

// secondCommands returns "NAME ARG" for each clause-leading listed command word
// in the text outside an entry's backticks, in text order (adj 628,
// spec.check-second-command). A clause starts after a word that ends in "," or
// ";", or in "." right after a letter or digit, and after the words "and" and
// "or". The first word is not a clause start.
func secondCommands(outside string) []string {
	words := strings.Fields(outside)
	var found []string
	for i := 1; i+1 < len(words); i++ {
		if !clauseEnd(words[i-1]) {
			continue
		}
		switch words[i] {
		case "go", "gofmt", "git", "slicer", "adj", "ork":
			found = append(found, words[i]+" "+strings.TrimRight(words[i+1], ",;."))
		}
	}
	return found
}

func clauseEnd(word string) bool {
	if word == "and" || word == "or" || strings.HasSuffix(word, ",") || strings.HasSuffix(word, ";") {
		return true
	}
	if !strings.HasSuffix(word, ".") || len(word) < 2 {
		return false
	}
	c := word[len(word)-2]
	return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9'
}

// joinsCommand reports whether the text between a Check entry's command span
// and the next backticked span joins that span to the command (S1008): the
// text is empty, or its last word ends a clause (clauseEnd) or is "then".
// Otherwise the span is expected output, such as `--proposal` after "names".
// Since S1642 (*proposed*) a joined span no longer runs: checkBodyEntries uses
// the rule to find the later spans the spec check warns about.
func joinsCommand(between string) bool {
	words := strings.Fields(between)
	if len(words) == 0 {
		return true
	}
	last := words[len(words)-1]
	return clauseEnd(last) || last == "then"
}

// withoutAcceptanceCriteria drops the lines from an "Acceptance criteria:" line
// up to the next "Commands:" line (or the end), and the marker lines themselves.
// A body without the marker comes back unchanged.
func withoutAcceptanceCriteria(body string) string {
	var kept []string
	skip := false
	for _, line := range strings.Split(body, "\n") {
		switch strings.TrimSpace(line) {
		case "Acceptance criteria:":
			skip = true
		case "Commands:":
			skip = false
		default:
			if !skip {
				kept = append(kept, line)
			}
		}
	}
	return strings.Join(kept, "\n")
}

type sliceCheck struct {
	sliceCheckCommand
	env, argv []string
	pipe      [][]string // stages after argv, executed without a shell (S524)
	notRun    string
	chain     int // nonzero for a part of an && chain: the parts of one line share it (S406)
	// cited is set when the row takes a path outside the worktree that the slice
	// cites (S1206, adj 1309). Such a row never reuses a project check by tree key.
	cited bool
	// runPattern is the -run pattern of a go test row that must have run a
	// matching test (S1481); empty for every other row.
	runPattern string
}

// goTestRunPattern reports the -run pattern of a go test command and the argv
// to run it with: argv with -v added after "test" unless it is there, so the
// output names each test that ran (S1481). The last -run wins, as in go test.
// ok is false with no -run, with the run-nothing pattern ^$, and with -json,
// whose output has no "=== RUN" lines.
func goTestRunPattern(argv []string) (pattern string, out []string, ok bool) {
	if len(argv) == 0 || argv[0] != "go" {
		return "", nil, false
	}
	test := 1
	for test < len(argv) && strings.HasPrefix(argv[test], "-") {
		if argv[test] == "-C" {
			test++
		}
		test++
	}
	if test >= len(argv) || argv[test] != "test" {
		return "", nil, false
	}
	verbose := false
	for i := test + 1; i < len(argv); i++ {
		name, value, hasValue := strings.Cut(argv[i], "=")
		switch name {
		case "-run", "-test.run":
			if !hasValue && i+1 < len(argv) {
				i++
				value, hasValue = argv[i], true
			}
			if hasValue {
				pattern, ok = value, true
			}
		case "-v", "-test.v":
			verbose = true
		case "-json", "-test.json":
			return "", nil, false
		}
	}
	if !ok || pattern == "^$" {
		return "", nil, false
	}
	if verbose {
		return pattern, argv, true
	}
	return pattern, slices.Insert(slices.Clone(argv), test+1, "-v"), true
}

// notRunChainFailed is the record of a chain part that follows a failed one.
const notRunChainFailed = "not run by ork: an earlier part of the chain failed"

// sliceChecks is the rows for a slice's Check section. dir is the folder the
// rows run in (S1685): relative paths are read from it and must stay inside
// worktree. DIR still stands for worktree (adj 724).
func sliceChecks(raw, worktree, dir string, cited ...string) []sliceCheck {
	var rows []sliceCheck
	for i, command := range sliceCheckCommands(raw) {
		command.command = substituteWorktreeDir(command.command, worktree)
		rows = append(rows, checkRows(command, worktree, dir, i+1, cited...)...)
	}
	return rows
}

// childItemsRow reports whether a sliceCheck row is judged on the run item
// having children (S1758, checks.child-items-trigger, adj 1553): a plain
// `slicer list` row expecting exit 0, with no --parent flag naming another
// item.
func childItemsRow(row sliceCheck, item string) bool {
	if len(row.argv) < 2 || row.argv[0] != "slicer" || row.argv[1] != "list" ||
		row.notRun != "" || row.empty || row.nonzero || row.exit != 0 {
		return false
	}
	for i := 2; i < len(row.argv); i++ {
		if row.argv[i] == "--parent" && i+1 < len(row.argv) && row.argv[i+1] != item {
			return false
		}
		if v, ok := strings.CutPrefix(row.argv[i], "--parent="); ok && v != item {
			return false
		}
	}
	return true
}

// substituteWorktreeDir replaces the placeholder DIR in a Check line with the
// worktree path (S666, adj 724). An unquoted word that is exactly DIR becomes
// worktree, and one that starts with DIR/ becomes worktree plus the rest of the
// word. Every other word stays as written: DIRECT, a quoted "DIR", NAME=DIR.
// The DIRS of a whole test -z "$(gofmt -l DIRS)" line are read as unquoted
// words (S1788). A word ends at whitespace, & or | outside quotes. The quote
// and escape rules are those of splitPipeline.
func substituteWorktreeDir(command, worktree string) string {
	if m := gofmtTestZ.FindStringSubmatch(command); m != nil {
		return `test -z "$(gofmt -l ` + substituteWorktreeDir(m[1], worktree) + `)"`
	}
	var out strings.Builder
	var quote byte
	start := 0 // start of the current word, or -1 between words
	flush := func(end int) {
		word := command[start:end]
		if word == "DIR" || strings.HasPrefix(word, "DIR/") {
			word = worktree + word[len("DIR"):]
		}
		out.WriteString(word)
	}
	for i := 0; i < len(command); i++ {
		c := command[i]
		if quote == 0 && (c == ' ' || c == '\t' || c == '\r' || c == '\n' || c == '&' || c == '|') {
			if start >= 0 {
				flush(i)
				start = -1
			}
			out.WriteByte(c)
			continue
		}
		if start < 0 {
			start = i
		}
		switch {
		case c == '\\' && quote != '\'':
			i++
		case c == quote:
			quote = 0
		case quote != 0:
		case c == '\'' || c == '"':
			quote = c
		}
	}
	if start >= 0 {
		flush(len(command))
	}
	return out.String()
}

// checkRows is the rows ork runs for one Check line. A plain line is one row. A
// chain of plain commands joined by && outside quotes is one row for each part,
// all with the chain number chain. When any part is not a plain command ork
// would run, the line stays one row marked not run (S406, adj 454).
func checkRows(command sliceCheckCommand, worktree, dir string, chain int, cited ...string) []sliceCheck {
	// A test -z "$(gofmt -l DIRS)" line runs as gofmt -l DIRS that must print nothing (S1775).
	if m := gofmtTestZ.FindStringSubmatch(command.command); m != nil {
		if dirs := strings.TrimSpace(m[1]); dirs != "" && plainCheckSyntax(dirs) {
			command.command, command.empty = "gofmt -l "+dirs, true
		}
	}
	if parts := splitAndChain(command.command); len(parts) > 1 {
		rows := make([]sliceCheck, 0, len(parts))
		for _, part := range parts {
			// The line's "must print nothing" binds every part, as it does for a
			// shell run of the whole line.
			row := plainCheckRow(sliceCheckCommand{command: part, empty: command.empty}, worktree, dir, cited...)
			if row.notRun != "" {
				rows = nil
				break
			}
			row.chain = chain
			rows = append(rows, row)
		}
		if rows != nil {
			return rows
		}
	}
	return []sliceCheck{plainCheckRow(command, worktree, dir, cited...)}
}

// checkRunByOrk reports whether ork runs the Check line itself: a plain
// command, a read-only pipeline, or an && chain of those (S406, S524). dir is
// the folder the rows run in; relative paths are read from it and must stay
// inside worktree (S1750).
func checkRunByOrk(command, worktree, dir string, cited ...string) bool {
	for _, row := range checkRows(sliceCheckCommand{command: command}, worktree, dir, 1, cited...) {
		if row.notRun != "" {
			return false
		}
	}
	return true
}

// splitAndChain splits command at each && outside quotes. A command without
// one comes back as the only part. The quote rules are those of
// shellSyntaxOutsideQuotes.
func splitAndChain(command string) []string {
	var parts []string
	var quote byte
	start := 0
	for i := 0; i < len(command); i++ {
		c := command[i]
		switch {
		case c == '\\' && quote != '\'':
			i++
		case c == quote:
			quote = 0
		case quote != 0:
		case c == '\'' || c == '"':
			quote = c
		case c == '&' && i+1 < len(command) && command[i+1] == '&':
			parts = append(parts, strings.TrimSpace(command[start:i]))
			i++
			start = i + 1
		}
	}
	return append(parts, strings.TrimSpace(command[start:]))
}

// plainCheckRow is the row for one command with no && in it.
func plainCheckRow(command sliceCheckCommand, worktree, dir string, cited ...string) sliceCheck {
	parts := splitPipeline(command.command)
	row := checkStage(parts[0], worktree, dir, cited...)
	row.sliceCheckCommand = command
	if len(parts) == 1 {
		// S1481: only a row that expects exit 0 must have run a matching test.
		// row.command stays as written, for the check cache and the gate.
		if row.notRun == "" && !command.empty && !command.nonzero && command.exit == 0 {
			if pattern, argv, ok := goTestRunPattern(row.argv); ok {
				row.runPattern, row.argv = pattern, argv
			}
		}
		return row
	}
	for i, part := range parts {
		stage := checkStage(part, worktree, dir, cited...)
		if stage.notRun != "" || len(stage.env) != 0 || len(stage.argv) == 0 || (stage.argv[0] != "ls" && stage.argv[0] != "rg") {
			row.notRun = "not run by ork: orchestrator"
			return row
		}
		if stage.argv[0] == "rg" {
			for _, arg := range stage.argv[1:] {
				if arg == "--pre" || strings.HasPrefix(arg, "--pre=") || arg == "--hostname-bin" || strings.HasPrefix(arg, "--hostname-bin=") {
					row.notRun = "not run by ork: orchestrator"
					return row
				}
			}
		}
		if i > 0 {
			row.pipe = append(row.pipe, stage.argv)
		}
	}
	return row
}

// splitPipeline uses the same quote and escape rules as splitAndChain.
func splitPipeline(command string) []string {
	var parts []string
	var quote byte
	start := 0
	for i := 0; i < len(command); i++ {
		c := command[i]
		switch {
		case c == '\\' && quote != '\'':
			i++
		case c == quote:
			quote = 0
		case quote != 0:
		case c == '\'' || c == '"':
			quote = c
		case c == '|':
			parts = append(parts, strings.TrimSpace(command[start:i]))
			start = i + 1
		}
	}
	return append(parts, strings.TrimSpace(command[start:]))
}

// checkStage parses one stage; plain commands retain their existing rules. A
// relative path word is read from dir, the folder the row runs in, and the
// result must stay inside worktree (S1685), unless the row is a go run of a
// worktree package over cited paths (S1206, adj 1309; goRunCitedPaths).
func checkStage(text, worktree, dir string, cited ...string) sliceCheck {
	command := sliceCheckCommand{command: text}
	row := sliceCheck{sliceCheckCommand: command}
	// No shell runs these commands. Reject shell syntax rather than changing
	// its meaning. scanWord handles literal quotes and escaped spaces.
	if !plainCheckSyntax(command.command) {
		row.notRun = "not run by ork: orchestrator"
		return row
	}
	// leaving holds the argv index of each word that leaves the worktree, and
	// escaped says that a word did, an env word included (S1206).
	var leaving []int
	escaped := false
	for i := 0; i < len(command.command); {
		if command.command[i] == ' ' || command.command[i] == '\t' {
			i++
			continue
		}
		word, end := scanWord(command.command, i)
		if end <= i {
			row.notRun = "not run by ork: orchestrator"
			break
		}
		i = end
		value := word.text
		if _, v, ok := strings.Cut(value, "="); ok {
			value = v
		}
		path := value
		if !filepath.IsAbs(path) {
			path = filepath.Join(dir, path)
		}
		rel, err := filepath.Rel(worktree, filepath.Clean(path))
		outside := err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator))
		escaped = escaped || outside
		if len(row.argv) == 0 && envAssignment.MatchString(word.text) {
			row.env = append(row.env, word.text)
		} else {
			if outside {
				leaving = append(leaving, len(row.argv))
			}
			row.argv = append(row.argv, word.text)
		}
	}
	// A word outside the worktree is judged only for a go run of a worktree
	// package over cited paths (S1206, adj 1309). Any other row stays not run.
	if escaped && row.notRun == "" {
		if !goRunCitedPaths(row.argv, row.env, leaving, cited, worktree, dir) {
			row.notRun = "not run by ork: orchestrator"
		} else {
			row.cited = true
		}
	}
	if len(row.argv) == 0 {
		row.notRun = "not run by ork: orchestrator"
	} else if strings.HasPrefix(row.argv[0], "-") {
		// A backticked flag, such as a spec answer left in the Check
		// ("drop the `--yes` flags"), is not a command (S368).
		row.notRun = "not run by ork: not a command (starts with -): " + row.argv[0]
	}
	return row
}

// goRunCitedPaths reports whether a row with words outside the worktree is a go
// run of a package in the worktree over cited paths (S1206, adj 1309). The argv
// is `go run PKG ARGS...` or `go -C DIR run PKG ARGS...`, with no env word. PKG
// is ., ./ or ../ relative, or absolute; it does not end in .go and holds no @;
// and it resolves inside the worktree from DIR. Each word outside the worktree
// is one of ARGS, and is or holds after its = an absolute path that a cited path
// holds. leaving is the argv index of each such word.
func goRunCitedPaths(argv, env []string, leaving []int, cited []string, worktree, dir string) bool {
	if len(env) > 0 || len(argv) < 3 || argv[0] != "go" {
		return false
	}
	base, run := dir, 1
	if argv[1] == "-C" {
		base, run = folderPath(dir, argv[2]), 3
	}
	if len(argv) <= run+1 || argv[run] != "run" {
		return false
	}
	pkg := argv[run+1]
	if !(pkg == "." || strings.HasPrefix(pkg, "./") || strings.HasPrefix(pkg, "../") || filepath.IsAbs(pkg)) || strings.HasSuffix(pkg, ".go") || strings.Contains(pkg, "@") {
		return false
	}
	if !pathUnder(worktree, base) || !pathUnder(worktree, folderPath(base, pkg)) {
		return false
	}
	for _, i := range leaving {
		value := argv[i]
		if _, v, ok := strings.Cut(value, "="); ok {
			value = v
		}
		if i <= run+1 || !filepath.IsAbs(value) || !slices.ContainsFunc(cited, func(c string) bool { return pathUnder(c, value) }) {
			return false
		}
	}
	return true
}

// folderPath is word as a clean path: word itself when absolute, else word
// joined to folder.
func folderPath(folder, word string) string {
	if filepath.IsAbs(word) {
		return filepath.Clean(word)
	}
	return filepath.Join(folder, word)
}

func plainCheckSyntax(command string) bool {
	return !shellSyntaxOutsideQuotes(command, "&;<>(){}*?[]~#")
}

// shellSyntaxOutsideQuotes reports whether command holds shell syntax: a
// newline, an unquoted character of unquoted, a `$` or backtick outside single
// quotes, an unterminated quote or a trailing backslash. Single quotes are
// literal; inside double quotes only `$` and a backtick count. A backslash
// escapes the next character outside single quotes.
func shellSyntaxOutsideQuotes(command, unquoted string) bool {
	var quote byte
	for i := 0; i < len(command); i++ {
		c := command[i]
		if c == '\n' || c == '\r' {
			return true
		}
		if c == '\\' && quote != '\'' {
			i++
			if i == len(command) {
				return true
			}
			continue
		}
		if c == quote {
			quote = 0
			continue
		}
		if quote == '\'' {
			continue
		}
		if c == '$' || c == '`' {
			return true
		}
		if quote == '"' {
			continue
		}
		if c == '\'' || c == '"' {
			quote = c
			continue
		}
		if strings.ContainsRune(unquoted, rune(c)) {
			return true
		}
	}
	return quote != 0
}

func checkCommandRunnable(command, worktree string, allow []string) bool {
	// adj 1029: an admitted Check line has its own exact entry.
	if slices.Contains(allow, "Bash("+command+")") {
		return true
	}
	if regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*=`).MatchString(command) {
		return false
	}
	for _, word := range strings.Fields(command) {
		word = strings.Trim(word, "\"'")
		if _, value, ok := strings.Cut(word, "="); ok {
			word = strings.Trim(value, "\"'")
		}
		if filepath.IsAbs(word) {
			rel, err := filepath.Rel(worktree, filepath.Clean(word))
			if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
				return false
			}
		}
	}
	// A quoted ;|&<> is an argument, not shell syntax (S409).
	compound := shellSyntaxOutsideQuotes(command, ";|&<>")
	for _, form := range allow {
		pattern, ok := strings.CutPrefix(form, "Bash(")
		if !ok || !strings.HasSuffix(pattern, ")") {
			continue
		}
		pattern = strings.TrimSuffix(pattern, ")")
		// A compound command needs an explicit whole-command allowlist form.
		if compound && !strings.HasPrefix(command, strings.TrimSuffix(pattern, "*")) {
			continue
		}
		if compound && !strings.ContainsAny(pattern, ";|&<>\n`$") {
			continue
		}
		expr := "^" + strings.ReplaceAll(regexp.QuoteMeta(pattern), `\*`, ".*") + "$"
		if regexp.MustCompile(expr).MatchString(command) {
			return true
		}
	}
	return false
}

// wantsFilesResolution reports whether this brief carries the resolved Files
// list: the implementer (cloud, local, lead or finish) and a part.
func wantsFilesResolution(in BriefInput) bool {
	if in.Carve {
		return false
	}
	return in.Role == RoleImplementer || in.Role == RolePart
}

// filesBodyFromSlice reads the Files section the way sliceChecklistSections
// does, matching the heading without regard to case.
func filesBodyFromSlice(raw string) string {
	var detail struct {
		Slice struct {
			Sections []struct{ Heading, Body string }
		}
	}
	if json.Unmarshal([]byte(raw), &detail) != nil {
		return ""
	}
	body := ""
	for _, s := range detail.Slice.Sections {
		if strings.EqualFold(s.Heading, "Files") {
			body = s.Body
		}
	}
	return body
}

func sliceChecklistSections(raw string) map[string]string {
	var detail struct {
		Slice struct {
			Sections []struct{ Heading, Body string }
		}
	}
	sections := make(map[string]string)
	if json.Unmarshal([]byte(raw), &detail) == nil {
		for _, section := range detail.Slice.Sections {
			sections[section.Heading] = section.Body
		}
	}
	return sections
}

// checklistEntries keeps continuation lines with their bullet, including commands
// on indented lines. Unindented prose ends the current entry. Sections without
// bullets remain one item rather than disappearing.
func checklistEntries(body string) []string {
	var entries []string
	active := false
	for _, line := range strings.Split(body, "\n") {
		if strings.HasPrefix(line, "- ") {
			entries = append(entries, strings.TrimPrefix(line, "- "))
			active = true
		} else if strings.TrimSpace(line) == "" {
			continue
		} else if active && (strings.HasPrefix(line, " ") || strings.HasPrefix(line, "\t")) {
			entries[len(entries)-1] += " " + strings.TrimSpace(line)
		} else {
			active = false
		}
	}
	if len(entries) == 0 && strings.TrimSpace(body) != "" {
		entries = append(entries, body)
	}
	return entries
}
