// SPDX-License-Identifier: GPL-3.0-or-later

package engine

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"github.com/squalor-xyz/ork/internal/clirun"
	"github.com/squalor-xyz/ork/internal/runrec"
	"github.com/squalor-xyz/ork/internal/slicercli"
)

const heartbeatInterval = 10 * time.Minute

// diffBaseSection names the merge base reviewers and gates should diff against (S1053).
func diffBaseSection(mergeBase string) *BriefSection {
	if mergeBase == "" {
		return nil
	}
	return &BriefSection{
		Title: "Diff base",
		Body:  fmt.Sprintf("This branch left the base branch at %s. Diff against it: `git diff %s` and `git diff --stat %s`, or run `ork api changed`, which uses the same base. `git diff %s` leaves out files the branch adds but has not committed (untracked); list them with `git status --short` (lines starting `??`) or read them in `ork api changed`, which names them. Do not diff against the base branch by name (`git diff main`): that also shows the commits the base branch gained after this branch point, which are not this slice's changes.", mergeBase, mergeBase, mergeBase, mergeBase),
	}
}

// earlierSlivers lists the slivers of rec's chain before its own: the parent's
// children, done ones too, except rec's item and the retired ones.
func (e *Engine) earlierSlivers(ctx context.Context, rec runrec.Record) ([]slicercli.Item, error) {
	root, err := e.slicerRoot(ctx, rec)
	if err != nil {
		return nil, err
	}
	items, err := e.d.Slicer.ListAllChildren(ctx, root, rec.Parent)
	if err != nil {
		return nil, err
	}
	return slices.DeleteFunc(items, func(i slicercli.Item) bool { return i.ID == rec.Item || i.Status == "retired" }), nil
}

// sliverChainSection tells the reviewer, the UI pass and the gate of a batched
// chain's last sliver that the diff holds every sliver (adj 1064). A list that
// cannot be read is named in the section; it does not pause the run. Each
// earlier sliver is listed with its slicer status, and only a sliver marked done
// is said to be committed on this branch (S1604).
func (e *Engine) sliverChainSection(ctx context.Context, rec runrec.Record) *BriefSection {
	if !batchedLast(rec) {
		return nil
	}
	var list strings.Builder
	earlier, err := e.earlierSlivers(ctx, rec)
	if err != nil {
		fmt.Fprintf(&list, "- not listed: %v\n", err)
	}
	for _, i := range earlier {
		status := i.Status
		if status == "" {
			status = "status unknown"
		}
		fmt.Fprintf(&list, "- %s: %s (%s)\n", i.ID, i.Title, status)
	}
	return &BriefSection{
		Title: "Sliver chain",
		Body: fmt.Sprintf("This is sliver %d of %d of %s. The earlier slivers of the chain are listed with their slicer status. Only a sliver marked done was committed on this branch, with the round check and its Check rows only and no review and no gate (adj 1064); a sliver with any other status may have no work on this branch:\n\n%s\nThe diff from the merge base holds every sliver of the chain, not only this one. Judge the whole diff against each sliver's spec (`slicer show ID`).",
			rec.SliverIndex, rec.SliverCount, rec.Parent, list.String()),
	}
}

// otherAnswersSection carries settled answers across roles (S1016, S1023).
func otherAnswersSection(questions []runrec.Question, role string) *BriefSection {
	var entries []string
	for _, q := range questions {
		if q.Answer == "" || q.Role == role {
			continue
		}
		text := strings.ReplaceAll(strings.TrimRight(q.Text, "\n"), "\n", "\n  ")
		answer := strings.ReplaceAll(strings.TrimRight(q.Answer, "\n"), "\n", "\n  ")
		entries = append(entries, fmt.Sprintf("- %s, round %d: %s\n  Owner answered: %s", q.Role, q.Round, text, answer))
	}
	if len(entries) == 0 {
		return nil
	}
	return &BriefSection{
		Title: "Answers the owner gave other roles",
		Body:  "The owner answered these questions of other roles in this run. They are settled: check the work against them, and do not ask them again.\n\n" + strings.Join(entries, "\n"),
	}
}

// sliceStatusDone reports whether the top-level status of `slicer show --json
// --lean` output is "done". A parse failure is false (S455, adj 645, *proposed*).
func sliceStatusDone(raw []byte) bool {
	var s struct {
		Status string `json:"status"`
	}
	return json.Unmarshal(raw, &s) == nil && s.Status == "done"
}

const localFreshTokens = 70000

// localHardTokens is the turn context a claude-local round never goes past: the
// first turn at or over it ends the round as an error exit, with no fresh
// session and no resume (adj 961). ORK_LOCAL_FRESH_TOKENS does not move it.
const localHardTokens = 90000

// localEnd is why ork ended a claude-local session without a fresh one: the
// hard ceiling (adj 961) or a first turn over the fresh threshold (S1240).
type localEnd struct {
	reason  string
	ceiling bool
}

// groupedTokens writes n with thousands commas, as 90,000.
func groupedTokens(n int) string {
	s := strconv.Itoa(n)
	for i := len(s) - 3; i > 0 && s[i-1] != '-'; i -= 3 {
		s = s[:i] + "," + s[i:]
	}
	return s
}

// plus adds two rounds' usage (S2136).
func (u RoundUsage) plus(v RoundUsage) RoundUsage {
	return RoundUsage{Input: u.Input + v.Input, Cached: u.Cached + v.Cached, Output: u.Output + v.Output}
}

// codexShare is a codex-local round's own usage (S2136). Codex reports the
// session's running total, so the same session's earlier rounds hold the part of
// it that they account for: the sum of their Local records. It never goes below 0.
func codexShare(usage RoundUsage, earlier []runrec.RoleRecord, session string) RoundUsage {
	if session == "" {
		return usage
	}
	var prior RoundUsage
	for _, old := range earlier {
		if old.Session == session && old.Local != nil {
			prior.Input += old.Local.InputTokens
			prior.Cached += old.Local.CachedTokens
			prior.Output += old.Local.OutputTokens
		}
	}
	return RoundUsage{
		Input:  max(0, usage.Input-prior.Input),
		Cached: max(0, usage.Cached-prior.Cached),
		Output: max(0, usage.Output-prior.Output),
	}
}

// localRecord is the Local record of a round that ends now (S2136): the round's
// usage, its first model output from its start (0 when it had none) and its
// output rate from that output to its end (0 when either is missing). A cloud
// round has none, so it returns nil.
func localRecord(vendor string, usage RoundUsage, started, ended time.Time, first *time.Time, roles int, servedModel string) *runrec.LocalMetrics {
	if !IsLocalVendor(vendor) {
		return nil
	}
	m := &runrec.LocalMetrics{InputTokens: usage.Input, CachedTokens: usage.Cached, OutputTokens: usage.Output, LocalRoles: roles, ServedModel: servedModel}
	if first == nil {
		return m
	}
	m.FirstEventMS = int(first.Sub(started).Milliseconds())
	if secs := ended.Sub(*first).Seconds(); secs > 0 {
		m.OutputTokPerSec = float64(usage.Output) / secs
	}
	return m
}

// localJunkReportBytes is the size above which a local implementer or part
// report is junk and its round an error exit (S1238, adj 964). Real
// implementer reports are 3-5 KB; the S17 junk report
// (ork-20261205-002140-f5762635) was 380,362 bytes.
const localJunkReportBytes = 64 << 10

// LocalNoOutputReason starts the reason of a local implementer or part round
// that exited ok with no report and no worktree change: a stall, an error exit
// that falls back like a junk report (S1797; owner decision, Jon, 2026-12-15).
const LocalNoOutputReason = "local stall: exited ok with no report and no worktree change"

// LocalStreamStallReason starts the reason a runner gives the connection exit
// of a stalled claude-local stream (S1464).
const LocalStreamStallReason = "local stream stall: "

// sliceStatus reads the top-level tracking status, or an empty string on error.
func sliceStatus(raw []byte) string {
	var s struct {
		Status string `json:"status"`
	}
	if json.Unmarshal(raw, &s) != nil {
		return ""
	}
	return s.Status
}

// localFreshLimit is the context size above which a claude-local session ends
// and restarts fresh (adj 335). ORK_LOCAL_FRESH_TOKENS overrides it so a
// measurement can try another size (S364, *proposed*); it is not a setting, and
// changing adj 335 is the owner's call.
func localFreshLimit() int {
	if n, err := strconv.Atoi(os.Getenv("ORK_LOCAL_FRESH_TOKENS")); err == nil && n > 0 {
		return n
	}
	return localFreshTokens
}

// round is one role round the state machine asks for.
type round struct {
	role         string
	n            int    // the round number, for file names
	state        string // the state the round belongs to; a pause re-enters it
	task         string // the ledger step's label
	finish       bool   // the implementer's finish step
	needsOutcome bool   // plain v13 implementer report
	lead         bool   // the implementer's slot is the lead of a split run (S61, *proposed*)
	part         string // the split part's id, for a RolePart round (S61, *proposed*)
	parent       string // the ledger step the round's step goes under; empty means the orchestrator's
	// concurrent is set for a round that runs at the same time as a sibling. The
	// caller copies Files before the siblings start, so the round does not change
	// the worktree during another round's read-only check (S1816).
	concurrent bool
	sections   []BriefSection
	// resumeFrom lists the roles whose latest session this round resumes. A
	// pause on a question or a shape error also lets the round resume its own
	// role's session.
	resumeFrom []string
}

// outcome is what a finished round gives its state function. ok is false when
// the round stopped, paused, or scheduled an automatic retry.
type outcome struct {
	ok       bool
	text     string
	report   *Report
	findings string // the reviewer's fix findings
	triage   *Triaged
	file     string // the report file name in the run directory
}

// label names the round in file names: the role, then the part's id for a
// part, so parts that run at the same time keep their own files.
func (r round) label() string {
	if r.part == "" {
		return r.role
	}
	return r.role + "-" + r.part
}

// is reports whether a role record is a round of r: the same role, round and
// part.
func (r round) is(old runrec.RoleRecord) bool {
	return old.Role == r.role && old.Round == r.n && old.Part == r.part
}

// freshLocalVendor reports whether a role of this vendor never resumes a
// session and starts from the S1244 handoff instead (S1634, adj 960, adj 1095).
func freshLocalVendor(vendor string) bool {
	return vendor == "claude-local" || vendor == "codex-local"
}

// latestSession returns the newest session id among the roles. A part never
// resumes another part's session.
func latestSession(rec runrec.Record, from []string, vendor, model string, partID ...string) string {
	part := ""
	if len(partID) > 0 {
		part = partID[0]
	}
	for i := len(rec.Roles) - 1; i >= 0; i-- {
		r := rec.Roles[i]
		if r.Part == part && r.Session != "" && contains(from, r.Role) && r.Vendor == vendor && r.Model == model {
			return r.Session
		}
	}
	return ""
}

func contains(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

// denialNames returns the tool name of each denial, or nil when there are none.
func denialNames(denials []runrec.DeniedCommand) []string {
	var names []string
	for _, d := range denials {
		names = append(names, d.Tool)
	}
	return names
}

// denialTexts joins the text of each denial for a stop reason (DeniedCommand.Text).
func denialTexts(denials []runrec.DeniedCommand) string {
	texts := make([]string, 0, len(denials))
	for _, d := range denials {
		texts = append(texts, d.Text())
	}
	return strings.Join(texts, ", ")
}

// git runs `git -C dir ARGS...` as a read.
func (e *Engine) gitRead(ctx context.Context, dir string, argv ...string) (string, error) {
	res, err := clirun.Run(ctx, clirun.Call{Bin: e.d.gitBin(), Args: append([]string{"-C", dir}, argv...), Timeout: 30 * time.Second})
	return string(res.Stdout), err
}

// gitWrite runs `git -C dir ARGS...` as a write: logged in writes[].
func (e *Engine) gitWrite(ctx context.Context, dir string, argv ...string) (clirun.Result, error) {
	return e.wr.Run(ctx, runrec.Cmd{
		Tool: "git", Bin: e.d.gitBin(), Root: dir, Argv: argv,
		Args: append([]string{"-C", dir}, argv...), Timeout: 2 * time.Minute,
	})
}

// treeStatus is the worktree fingerprint of a read-only role: the output of
// `git status --porcelain` (role.readonly-fingerprint).
func (e *Engine) treeStatus(ctx context.Context, worktree string) (string, error) {
	out, err := e.gitRead(ctx, worktree, "status", "--porcelain")
	if err != nil {
		return "", fmt.Errorf("git status: %w", err)
	}
	return out, nil
}

// treeContent fingerprints tracked changes (including staged changes and
// binary files) and untracked names. Read-only role checks keep treeStatus.
func (e *Engine) treeContent(ctx context.Context, worktree string) (string, error) {
	diff, err := e.gitRead(ctx, worktree, "diff", "HEAD", "--binary", "--no-ext-diff")
	if err != nil {
		return "", fmt.Errorf("git diff: %w", err)
	}
	names, err := e.gitRead(ctx, worktree, "ls-files", "--others", "--exclude-standard", "-z")
	if err != nil {
		return "", fmt.Errorf("git ls-files: %w", err)
	}
	return fmt.Sprintf("%x", sha256.Sum256([]byte(diff+"\x00"+names))), nil
}

// treeFullContent includes untracked contents for resumed read-only briefs.
// Keep treeContent's historical format for comparisons with older records.
func (e *Engine) treeFullContent(ctx context.Context, worktree string) (string, error) {
	diff, err := e.gitRead(ctx, worktree, "diff", "HEAD", "--binary", "--no-ext-diff")
	if err != nil {
		return "", fmt.Errorf("git diff: %w", err)
	}
	names, err := e.gitRead(ctx, worktree, "ls-files", "--others", "--exclude-standard", "-z")
	if err != nil {
		return "", fmt.Errorf("git ls-files: %w", err)
	}
	h := sha256.New()
	fmt.Fprintf(h, "%d:%s", len(diff), diff)
	for _, name := range strings.Split(names, "\x00") {
		if name == "" {
			continue
		}
		path := filepath.Join(worktree, name)
		info, err := os.Lstat(path)
		if err != nil {
			return "", fmt.Errorf("untracked %q: %w", name, err)
		}
		var content []byte
		if info.Mode()&os.ModeSymlink != 0 {
			var target string
			target, err = os.Readlink(path)
			content = []byte(target)
		} else if info.Mode().IsRegular() {
			content, err = os.ReadFile(path)
		} else {
			// Git lists an untracked nested repository as a directory entry.
			// Other modes contribute metadata without opening or traversing them.
			fmt.Fprintf(h, "%d:%s:%d\x00", len(name), name, info.Mode())
			continue
		}
		if err != nil {
			return "", fmt.Errorf("untracked %q: %w", name, err)
		}
		fmt.Fprintf(h, "%d:%s%x", len(name), name, sha256.Sum256(content))
	}
	return fmt.Sprintf("%x", h.Sum(nil)), nil
}

// earlierReports reads the reports of the rounds so far.
func (e *Engine) earlierReports(rec runrec.Record) []EarlierReport {
	var out []EarlierReport
	for _, r := range rec.Roles {
		if r.Report == "" {
			continue
		}
		if b, err := clirun.ReadRegularFile(filepath.Join(e.run.Dir(), r.Report)); err == nil {
			// A role's tool feedback is advisory and is not sent on (relay v12).
			text, _ := splitToolFeedback("", string(b))
			out = append(out, EarlierReport{Name: strings.TrimSuffix(r.Report, ".md"), Text: text})
		}
	}
	return out
}

// nextShapePauses is the count of the shape pause that a round of role at round
// is about to make, given the context the round started from: one more than the
// shape pause or automatic retry it reruns, else 1 (S298, *proposed*). A round
// that ends clean clears the context, a round of another role or round does not
// read it, so only consecutive shape pauses of one role and round add up.
func nextShapePauses(pend *runrec.Pending, role string, round int) int {
	if pend != nil && pend.Kind == runrec.PendingShape && pend.Role == role && pend.Round == round {
		return pend.ShapePauses + 1
	}
	return 1
}

// shapeCapped reports whether a pause is a shape pause that repeated: a plain
// retry is refused there (S298, owner decision 2026-11-05).
func shapeCapped(p *runrec.Pending) bool {
	return p != nil && p.Kind == runrec.PendingShape && p.ShapePauses >= runrec.ShapePauseCap
}

// cappedShapeReason is the reason of a capped shape pause: the plain error, the
// refused report and the ways past.
func cappedShapeReason(plain, role, report, runID string, pauses int) string {
	return fmt.Sprintf("%s; the %s's report %s was refused %d times in a row; read it with ork show %s; ork retry %s --accept-shape keeps an owner finding that has no options as it is, ork retry %s --again runs the %s once more, ork stop %s stops the run",
		plain, role, report, pauses, runID, runID, runID, role, runID)
}

// cappedRetryRefusal is the one line that refuses a plain retry at the cap.
func cappedRetryRefusal(id string, pauses int) string {
	return fmt.Sprintf("run %s paused on report shape %d times in a row; read the report with ork show %s, then ork retry %s --accept-shape, ork retry %s --again (one more rerun) or ork stop %s",
		id, pauses, id, id, id, id)
}

// shapeFindingText cuts the offending findings to what a pause keeps.
func shapeFindingText(findings []string) string {
	text := strings.Join(findings, "\n\n")
	if len(text) > runrec.MaxShapeFindingBytes {
		text = strings.ToValidUTF8(text[:runrec.MaxShapeFindingBytes], "") + "\n(cut)"
	}
	return text
}

// pendingSection is what a resumed round tells its role about why it runs
// again. The owner's note, when a retry carried one, follows (S256, *proposed*).
func pendingSection(p *runrec.Pending, othersAnswered bool, r round, vendor string) []BriefSection {
	if p == nil {
		return nil
	}
	sections := pendingKindSection(p, othersAnswered, r, vendor)
	if note := strings.TrimSpace(p.Note); note != "" {
		sections = append(sections, BriefSection{Title: "Owner note", Body: note})
	}
	return sections
}

// reportAsksOwner reports whether a report asks the owner: its Owner needed
// section is not none, or a line opens an [owner] finding. It reads the text
// as it is, so it also answers for a report that failed its shape checks.
func reportAsksOwner(text string) bool {
	if body, _ := ownerBody(text); body != "" {
		return true
	}
	for _, line := range strings.Split(text, "\n") {
		if m := kindTag.FindStringSubmatch(strings.TrimSuffix(line, "\r")); m != nil && strings.HasPrefix(strings.ToLower(m[3]), KindOwner) {
			return true
		}
	}
	return false
}

// shapeRetryBrief is the brief of a shape retry. asked is true when the
// refused report asked the owner: the role then keeps its question (S287,
// *proposed*). othersAnswered is true when the brief also lists the answers the
// owner gave other roles: the role then keeps its question only when no listed
// answer settles it (S1562, *proposed*).
func shapeRetryBrief(reason string, asked, othersAnswered bool) string {
	body := "ork checked your last report and refused it: " + reason + "\n\nWrite the report again so that it has the shape the prompt asks for, and exit."
	switch {
	case asked && othersAnswered:
		body += "\n\nKeep your owner question unless an answer under \"Answers the owner gave other roles\" settles it; then follow that answer, drop the question, and fix only the shape."
	case asked:
		body += "\n\nKeep your owner question as it was; fix only the shape."
	}
	return body
}

// ownerAnswerTitle is the title of the section that carries the owner's
// answer. It names the decision key and the adj record, so a role needs no adj
// check: "Owner answer (adj 42, storage.engine)", "Owner answer
// (storage.engine)" when nothing was filed, "Owner answer" with no key (S568,
// adj 592, adj 597).
func ownerAnswerTitle(p *runrec.Pending) string {
	switch {
	case p.Key == "":
		return "Owner answer"
	case p.AdjID > 0:
		return fmt.Sprintf("Owner answer (adj %d, %s)", p.AdjID, p.Key)
	}
	return "Owner answer (" + p.Key + ")"
}

// reportSkeleton is the fill-in report of a shape retry (S1733): a fenced block
// with one line for each line CheckReport requires of the role's report, under
// the same conditions. The VERDICT and Tests placeholders match no line that
// CheckReport accepts, so a line left unfilled is refused.
func reportSkeleton(role string, finish, needsOutcome bool) string {
	var lines []string
	if role == RoleGate {
		lines = append(lines, "VERDICT: <PASS or FAIL>")
	}
	if role == RoleImplementer && !finish && needsOutcome {
		lines = append(lines, "Outcome: <the verified outcome, in one line>")
	}
	if ((role == RoleImplementer || role == RolePart) && !finish) || role == RoleGate {
		lines = append(lines, "Tests: N passed, M failed")
	}
	lines = append(lines, ownerHeading, "none")
	body := strings.Join(lines, "\n")
	fence := fenceFor(body)
	return fence + "\n" + body + "\n" + fence
}

func pendingKindSection(p *runrec.Pending, othersAnswered bool, r round, vendor string) []BriefSection {
	if p.Answer != "" {
		return []BriefSection{{Title: ownerAnswerTitle(p), Body: fmt.Sprintf("Your report asked the owner:\n\n%s\n\nThe owner answered:\n\n%s", p.Question, p.Answer)}}
	}
	switch p.Kind {
	case runrec.PendingQuestion:
		return []BriefSection{{Title: ownerAnswerTitle(p), Body: fmt.Sprintf("Your report asked the owner:\n\n%s\n\nThe owner answered:\n\n%s", p.Question, p.Answer)}}
	case runrec.PendingShape:
		// The plain error: a capped pause's reason names commands for the owner.
		reason := p.ShapeError
		if reason == "" {
			reason = p.Reason
		}
		body := shapeRetryBrief(reason, p.Asked, othersAnswered)
		if p.ShapeFinding != "" {
			// The role may not resume its session, and then sees only this.
			fence := fenceFor(p.ShapeFinding)
			body += "\n\nThe lines that failed the check, as your report wrote them:\n\n" + fence + "\n" + p.ShapeFinding + "\n" + fence
		}
		sections := []BriefSection{{Title: "Report shape", Body: body}}
		if IsLocalVendor(vendor) {
			// S1733: a small local model copies a fill-in skeleton where it does
			// not act on the shape sentence alone.
			sections = append(sections, BriefSection{Title: "Report skeleton", Body: "Copy this block, fill each line, and write it as your whole report.\n\n" + reportSkeleton(r.role, r.finish, r.needsOutcome)})
		}
		return sections
	case runrec.PendingLost:
		return []BriefSection{lostBrief(p.Reason)}
	}
	return nil
}

// lostBrief is the "Earlier process lost" section of a role that runs again.
func lostBrief(reason string) BriefSection {
	return BriefSection{Title: "Earlier process lost", Body: "The process that ran this role before was lost (" + reason + "). The worktree may hold its partial work. Look at it, then continue from it."}
}

// lostSection is the lost section for a role whose own process was lost or hung
// while the pause names another role: the reviewer and the UI pass of one state
// can both end that way, and the pending slot holds one role (S391, *proposed*).
// It is nil when the round's pending already gave this role the section, or
// when the role's newest record of the round did not end hung or lost.
func lostSection(rec runrec.Record, r round, pend *runrec.Pending) []BriefSection {
	if rec.Pending == nil || rec.Pending.Kind != runrec.PendingLost {
		return nil
	}
	if pend != nil && pend.Kind == runrec.PendingLost {
		return nil
	}
	for i := len(rec.Roles) - 1; i >= 0; i-- {
		if old := rec.Roles[i]; r.is(old) {
			if old.Exit == "hung" || old.Exit == "lost" {
				return []BriefSection{lostBrief(rec.Pending.Reason)}
			}
			return nil
		}
	}
	return nil
}

// sessionTotals reports which of a vendor's usage values are the running total
// of a resumed session, not the step's own (S380, *proposed*). Claude's
// total_cost_usd and Codex's turn token usage grow with the session, in 63 of 63
// and 20 of 20 resumed sequences of the run records read on 2026-11-12, and in
// testdata/vendors/claude/03-resume.stdout and codex/02-resume-by-id.stdout.
// Claude's tokens and Grok's tokens are per step.
func sessionTotals(vendor string) (tokens, cost bool) {
	switch vendor {
	case "codex", "codex-local":
		return true, false
	case "claude", "claude-local":
		return false, true
	}
	return false, false
}

// stepUsage turns the usage a vendor reported for a round into the round's own
// (S380, *proposed*). For each value the vendor reports as a session total,
// SessionTokens or SessionCostUSD keeps that total and Tokens or CostUSD holds
// the total minus the latest nonzero total of the same session in the earlier
// rows (a row that kept no total is skipped). A new
// session id starts from zero, and a total below the last one is taken whole.
// A value the vendor reports per step is left as it is.
func stepUsage(vendor string, earlier []runrec.RoleRecord, res Result) Result {
	totalTokens, totalCost := sessionTotals(vendor)
	var lastTokens int
	var lastCost float64
	if res.Session != "" {
		for i := len(earlier) - 1; i >= 0; i-- {
			old := earlier[i]
			if old.Session != res.Session {
				continue
			}
			// A row that kept no total (an older record, or a round that ended
			// before the vendor reported) does not hide the one before it.
			if lastTokens == 0 {
				lastTokens = old.SessionTokens
			}
			if lastCost == 0 {
				lastCost = old.SessionCostUSD
			}
		}
	}
	if totalTokens {
		res.SessionTokens = res.Tokens
		if res.Tokens >= lastTokens {
			res.Tokens -= lastTokens
		}
	}
	if totalCost {
		res.SessionCostUSD = res.CostUSD
		if res.CostUSD >= lastCost {
			res.CostUSD -= lastCost
		}
	}
	return res
}

// overBudget compares recorded role usage with the run's limits. Only role
// run time counts; time between roles or spent paused does not.
func (e *Engine) overBudget(rec runrec.Record) (string, bool) {
	var tokens int
	var elapsed time.Duration
	for _, role := range rec.Roles {
		tokens += role.Tokens
		if rec.Budgets.Minutes > 0 {
			end := role.EndedAt
			if role.Running() {
				end = e.d.now()
			}
			elapsed += end.Sub(role.StartedAt)
		}
	}
	if rec.Budgets.Tokens > 0 && tokens >= rec.Budgets.Tokens {
		return fmt.Sprintf("token budget %d reached (%d used)", rec.Budgets.Tokens, tokens), true
	}
	if rec.Budgets.Minutes > 0 && elapsed >= time.Duration(rec.Budgets.Minutes)*time.Minute {
		return fmt.Sprintf("time budget %dm reached (%s role run time used)", rec.Budgets.Minutes, elapsed.Round(time.Second)), true
	}
	return "", false
}

func roundCheckSection(runDir string, checks []runrec.CheckRecord) (BriefSection, error) {
	body := "No round check result is available. Do not claim tests green without evidence."
	if len(checks) > 0 {
		check := checks[len(checks)-1]
		for i := len(checks) - 1; i >= 0; i-- {
			if !checks[i].Slice {
				check = checks[i]
				break
			}
		}
		log, err := readCheckLogFull(runDir, check.Log)
		if err != nil {
			return BriefSection{}, fmt.Errorf("round check evidence: %w", err)
		}
		// S1516 (*proposed*): leave the slicer check warnings out first, then
		// cut what is left to 64 KiB at a line end.
		log = withoutSlicerWarnings(log)
		var nodeLines []string
		for _, line := range strings.Split(log, "\n") {
			if strings.HasPrefix(line, "node is on the check PATH") || strings.HasPrefix(line, "node is not on the check PATH") || strings.HasPrefix(line, "could not run: command -v node:") {
				nodeLines = append(nodeLines, line)
			}
		}
		if len(log) > maxReportBytes {
			// Reserve space inside the limit for node lines cut off above,
			// so appending them cannot exceed maxReportBytes.
			reserve := 0
			if len(nodeLines) > 0 {
				reserve = maxReportBytes / 4
			}
			limit := maxReportBytes - reserve - len("\n(cut: over 64 KiB)")
			if limit < 0 {
				limit = 0
			}
			log = log[:limit]
			if i := strings.LastIndex(log, "\n"); i >= 0 {
				log = log[:i]
			}
			log += "\n(cut: over 64 KiB)"
			for _, line := range nodeLines {
				if strings.Contains(log, line) {
					continue
				}
				remaining := maxReportBytes - len(log)
				if remaining < 1 {
					break
				}
				if len(line)+1 <= remaining {
					log += "\n" + line
					continue
				}
				// Keep the status visible; point to the full log for
				// the names that no longer fit.
				suffix := " ... (see " + check.Log + " for the full list)"
				if remaining-1 > len(suffix) {
					log += "\n" + line[:remaining-1-len(suffix)] + suffix
				} else {
					log += "\n" + suffix
				}
			}
		}
		status := "nonzero (failed; see log for exit code or timeout)"
		note := ""
		if check.OK {
			status = "0"
			// S921: a green round check replaces an earlier report's count
			// of sandbox-limited full-suite failures.
			note = "ork ran this check itself, outside every role's sandbox. When an earlier report counts full-suite failures as sandbox-limited, this result replaces that count: those failures are not open findings.\n\n"
		}
		fence := fenceFor(log)
		body = fmt.Sprintf("Round: %d\nCommand: %s\nCheck log: %s\nExit status: %s\n\n%s%s\n%s\n%s", check.Round, check.Command, check.Log, status, note, fence, log, fence)
	}
	return BriefSection{Title: "Ork round check result", Body: body}, nil
}

// listRefFiles returns the regular files under the run's refs dir, relative to
// it, in WalkDir's lexical order (S1223, adj 959). A missing or unreadable dir
// lists nil; an unreadable subdirectory lists none of its files.
func listRefFiles(dir string) []string {
	var files []string
	filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if d.Type().IsRegular() {
			if rel, err := filepath.Rel(dir, path); err == nil {
				files = append(files, rel)
			}
		}
		return nil
	})
	return files
}

// gateEntries is the gate's chain in a round: the gate's own rows, or the
// reviewer's when it has none or a copy of them. After a fix round the rows of
// LineupGateFix go first (adj 1052).
func gateEntries(rec runrec.Record, round int) []runrec.LineupEntry {
	entries := rec.Lineup[RoleGate]
	if len(entries) == 0 || slices.Equal(entries, rec.Lineup[RoleReviewer]) {
		entries = rec.Lineup[RoleReviewer]
	}
	if fix := rec.Lineup[LineupGateFix]; round > 1 && len(fix) > 0 {
		return slices.Concat(fix, entries)
	}
	return entries
}

// runRound runs one role round: brief, ledger step, process, stop rules,
// report checks. When it returns ok false the slice stopped, paused, or has
// an automatic retry ready (or err says why not).
func (e *Engine) runRound(ctx context.Context, r round, pend *runrec.Pending) (outcome, error) {
	rec := e.run.Snapshot()
	r.needsOutcome = orkFinishes(rec)
	// A sibling can own the single pending slot. The latest role record keeps
	// this role's automatic retry durable until its next attempt ends.
	if pend == nil {
		for i := len(rec.Roles) - 1; i >= 0; i-- {
			old := rec.Roles[i]
			if r.is(old) {
				if old.ShapeRetry != nil {
					p := *old.ShapeRetry
					pend = &p
				}
				break
			}
		}
	}
	// The owner kept the refused report as it is (S298, *proposed*): no role
	// runs, so no budget, slot or lineup row is needed.
	if pend != nil && pend.AcceptShape && pend.Kind == runrec.PendingShape && pend.Role == r.role && pend.Round == r.n && pend.Part == r.part {
		return e.acceptShape(ctx, r)
	}
	// A retry of a budget pause grants this round. Its pending context is
	// cleared when the round ends, so the next round checks the limits again.
	// A helper belongs to the local round that already passed the check (S1921).
	if r.role != RoleHelp && (pend == nil || pend.Kind != runrec.PendingBudget) {
		if why, over := e.overBudget(rec); over {
			return outcome{}, e.pause(runrec.Pending{Kind: runrec.PendingBudget, State: r.state, Role: r.role, Round: r.n, Reason: why})
		}
	}
	entries := rec.Lineup[r.role]
	if r.role == RoleGate {
		entries = gateEntries(rec, r.n)
	}
	entryIndex := currentEntry(rec, r.role, r.n)
	if r.role == RoleHelp {
		entries, entryIndex = []runrec.LineupEntry{helpEntry}, 0
	}
	if entryIndex >= len(entries) {
		return outcome{}, e.stop(ctx, fallbackReasons(rec, r.role))
	}
	// The vendor's slot (S169). A vendor that is out is not tried while a later
	// row is on another vendor; the role's records then match that later row
	// going forward. The row is picked before the wait and again after a wait:
	// the vendor may have gone out meanwhile (the holder of the slot hit a
	// limit, or the owner marked it), and then the round takes the other row
	// and frees the slot it got. The wait is before the brief, the ledger step
	// and the role record, so it is neither role run time nor a silent role.
	// The slot is freed when the vendor process ends; a cancelled wait leaves
	// no record.
	first := entryIndex
	var entry runrec.LineupEntry
	var release func()
	waitStep := rec.OrchestratorStep
	if rec.RelayRun == "" || rec.Commit != nil {
		waitStep = ""
	}
	stopWait := e.heartbeat(ctx, rec, waitStep)
	for {
		// A daemon that drains for a rebuild holds every new role start (S431).
		// The check is before the slot, and again after it, so a start that was
		// queued for a slot when the hold began waits too.
		if err := e.waitForHold(ctx); err != nil {
			stopWait()
			return outcome{}, err
		}
		entryIndex = e.skipVendorsOut(entries, first)
		entry = entries[entryIndex]
		rel, waited, err := e.acquireRoleSlot(ctx, entry.Vendor, func() { e.vendorWait.add(entry.Vendor, 1) })
		if waited {
			e.vendorWait.add(entry.Vendor, -1)
		}
		if err != nil {
			stopWait()
			return outcome{}, err
		}
		if e.d.Hold.Held() {
			rel()
			continue
		}
		if waited && e.skipVendorsOut(entries, first) != entryIndex {
			rel()
			continue
		}
		release = rel
		break
	}
	stopWait()
	defer release()
	// A connection attempt stays on its row. Its history bounds the resume
	// to one per row and round, including when a report later needs a retry.
	connectionRetried := false
	for i := len(rec.Roles) - 1; i >= max(rec.ChainFrom, 0); i-- {
		old := rec.Roles[i]
		if old.Role != r.role || old.Part != r.part {
			continue
		}
		if old.Round != r.n || fallbackExit(ExitClass(old.Exit)) || old.Vendor != entry.Vendor || old.Model != entry.Model || old.Effort != entry.Effort {
			break
		}
		if old.Exit == string(ExitConnection) {
			connectionRetried = true
		}
	}
	// The vendor's helper binary must be found before its process starts (adj
	// 1202). A missing one pauses the slice with no vendor process run; a retry
	// re-enters runRound and checks again (adj 1203).
	if bin, missing := e.missingHelper(entry.Vendor); missing {
		return outcome{}, e.pauseError(r, fmt.Sprintf("vendor helper missing: %s needs %s, which was not found; install it, then retry", entry.Vendor, bin))
	}
	perm, err := e.rolePermission(rec, r.role)
	if err != nil {
		return outcome{}, e.pauseError(r, "permissions: "+err.Error())
	}
	fail := func(what string, err error) (outcome, error) {
		return outcome{}, e.pauseError(r, what+": "+err.Error())
	}

	reportName := fmt.Sprintf("%s-%d.md", r.label(), r.n)
	attempt := 1
	for _, old := range rec.Roles {
		if r.is(old) {
			attempt++
		}
	}
	if attempt > 1 {
		reportName = fmt.Sprintf("%s-%d-attempt-%d.md", r.label(), r.n, attempt)
	}
	reportPath := filepath.Join(e.run.Dir(), reportName)
	tempDir := filepath.Join(e.run.Dir(), "tmp", fmt.Sprintf("%s-%d", r.label(), r.n))
	if err := os.MkdirAll(tempDir, 0o700); err != nil {
		return fail("temp directory", err)
	}
	tmpDir := runrec.RoleTMPDir(filepath.Dir(filepath.Dir(e.run.Dir())), rec.ID, r.label(), r.n)
	if err := os.MkdirAll(tmpDir, 0o700); err != nil {
		return fail("process temp directory", err)
	}
	// S1417, adj 1010: the go run entry names this round's worktree and process
	// temp dir, so it is added here, before the brief and the request read
	// perm.Allow.
	perm = withGoRun(perm, r.role, rec.Worktree, tmpDir)
	// The run's read-only reference copies (S1223, adj 959). A role gets the dir
	// only when it holds files: the project's ref bundle that New copied there
	// (S1420, adj 1014) or copies the orchestrator staged by hand.
	refsDir, runRefs := "", ""
	var refFiles []string
	if refsBriefRole(r.role) {
		dir := runrec.RunRefsDir(filepath.Dir(filepath.Dir(e.run.Dir())), rec.ID)
		runRefs = dir
		if refFiles = listRefFiles(dir); len(refFiles) > 0 {
			refsDir = dir
		}
	}
	// The paths the slice cites outside the worktree (adj 1029). A Claude role
	// may read them, and may run the slice's env-prefixed Check lines over them.
	rootJSON, granted, err := runCitedPaths(ctx, e.d.Slicer, e.proj.Path, rec.Item, rec.Worktree, filepath.Dir(filepath.Dir(e.run.Dir())))
	if err != nil {
		return fail("cited paths", err)
	}
	// The owner's read grants of every answer of the run (adj 1274) join the granted
	// paths before the copies, the Claude grant and the admitted Check lines are made.
	citedPaths := granted
	readGrants := e.ownerReadPaths(rec)
	granted = withReadGrants(granted, readGrants)
	// Every role of every vendor gets a copy of each cited file in its temp dir;
	// the copy needs no grant (adj 1079).
	citedCopies, err := stageCitedCopies(tmpDir, granted)
	if err != nil {
		return fail("cited copies", err)
	}
	citedChecks := sliceChecks(string(rootJSON), rec.Worktree, rec.Worktree)
	var cited []string
	if claudeVendor(entry.Vendor) {
		cited = granted
		perm.Allow = append(slices.Clone(perm.Allow), admittedCheckLines(citedChecks, cited, rec.Worktree, perm.Allow)...)
	}
	// The python3 Check lines whose script the base commit holds (S1119, adj
	// 1246). The grant is this run's only: it is not stored in the registry or
	// the run's grants.
	perm, err = e.checkPythonGrants(ctx, rec, r.role, string(rootJSON), perm)
	if err != nil {
		return fail("python3 grants", err)
	}
	perm = withGoMod(perm, r.role, rec.Worktree, string(rootJSON))
	if r.role == RoleUI {
		// A rerun starts with no renders: an earlier attempt's files are not
		// this attempt's views (S121, *proposed*).
		if err := os.RemoveAll(filepath.Join(tempDir, rendersDir)); err != nil {
			return fail("old renders", err)
		}
		// The role writes into the directory without making it (S581).
		if err := os.MkdirAll(filepath.Join(tempDir, rendersDir), 0o700); err != nil {
			return fail("renders directory", err)
		}
	}
	if err := os.Remove(reportPath); err != nil && !errors.Is(err, os.ErrNotExist) {
		return fail("old report", err)
	}

	allowed := r.resumeFrom
	if connectionRetried {
		allowed = append([]string{r.role}, allowed...)
	}
	if pend != nil && (pend.Kind == runrec.PendingQuestion || pend.Kind == runrec.PendingShape) {
		allowed = append([]string{r.role}, allowed...)
	}
	// A claude-local or codex-local role never resumes, in any round or retry:
	// adj 960 and adj 1095 narrow adj 26 for them (S1244, S1634). Cloud roles
	// resume as before.
	session := ""
	if !freshLocalVendor(entry.Vendor) {
		session = latestSession(rec, allowed, entry.Vendor, entry.Model, r.part)
	}

	// S1816, adj 1216: a Files section main changed reaches the brief through the
	// worktree's slice, which is read next. A concurrent round is copied for by
	// its caller before the round starts. The snapshot is taken again so the
	// spec-edits section sees the copy's hash.
	if !r.concurrent {
		e.resyncFiles(ctx, rec)
	}
	rec = e.run.Snapshot()
	root, err := e.slicerRoot(ctx, rec)
	if err != nil {
		return fail("check directory", err)
	}
	sliceJSON, err := e.d.Slicer.ShowRaw(ctx, root, rec.Item)
	if err != nil {
		return fail("slicer show", err)
	}
	// S1336: a later attempt of the same first round on a started slice is
	// told so. Uses the slice JSON read above; no new call.
	sections := r.sections
	if r.role == RoleImplementer && slices.ContainsFunc(rec.Roles, r.is) {
		sections = retriedFirstRound(rec.Item, sliceStatus(sliceJSON), sections)
	}
	// S1562, *proposed*: a shape retry that keeps its question yields to an
	// answer the owner gave another role, which the brief lists.
	othersAnswered := otherAnswersSection(rec.Questions, r.role) != nil
	in := BriefInput{
		Role: r.role, SliceID: rec.Item, Worktree: rec.Worktree, TempDir: tempDir, TMPDir: tmpDir, ReportPath: reportPath,
		SliceJSON: string(sliceJSON), SliceDone: sliceStatusDone(sliceJSON), EnvLines: e.proj.EnvironmentLines,
		CheckCommand: e.proj.CheckCommand,
		CheckDir:     SliceCheckDir(ctx, e.d.gitBin(), e.proj.Path, rec.Worktree),
		Allow:        perm.Allow,
		CitedPaths:   cited,
		ReadGrants:   readGrants,
		CheckPaths:   granted,
		CitedCopies:  citedCopies,
		UIDoc:        e.proj.UIDoc,
		Vendor:       entry.Vendor,
		UIPassSkills: e.proj.UIPassSkills,
		Finish:       r.finish,
		Lead:         r.lead,
		Sections:     append(append(lostSection(rec, r, pend), pendingSection(pend, othersAnswered, r, entry.Vendor)...), sections...),
		// The project's reviewer_scripts, which a claude reviewer or gate may run (S1123, adj 1266).
		ReviewerScripts: e.proj.ReviewerScripts,
	}
	if refsDir != "" {
		in.RefsDir, in.RefFiles = refsDir, refFiles
	}
	// The Python modules the cited sources import that were neither cited nor
	// staged (S1221, adj 1310, adj 1314). A warning only: nothing is copied or granted.
	if refsBriefRole(r.role) {
		if section := portDepsSection(e.proj.Path, runRefs, refFiles, citedPaths, e.proj.RefBundle); section != nil {
			in.Sections = append(in.Sections, *section)
		}
	}
	// The merge base the spec-edits section compares with: the reviewer's and
	// gate's own branch read (adj 937).
	var specBase string
	if r.role == RoleUI {
		if slices.ContainsFunc(rec.Roles, func(r runrec.RoleRecord) bool { return r.Role == RoleUI }) {
			in.Sections = append(in.Sections, BriefSection{
				Title: "Empty renders directory",
				Body:  "ork started this pass with an empty renders directory. Files that an earlier UI pass of this run wrote are not in it, and the approval card lists only the files this pass leaves there. Before you report, write again every render this pass needs, also when you were asked only to fix your report.",
			})
		}
		in.RenderCLI, in.RenderTUI = renderTestsIn(rec.Worktree)
		mergeBase, paths, err := e.branchChange(ctx, rec)
		if section := e.newAPISubcommandsSection(ctx, rec, branchChangeResult{MergeBase: mergeBase, Paths: paths, Err: err}); section != nil {
			in.Sections = append(in.Sections, *section)
		}
		// The earlier slivers' screens are committed, so `git diff` alone does
		// not show them (adj 1064).
		if batchedLast(rec) {
			if section := diffBaseSection(mergeBase); section != nil {
				in.Sections = append(in.Sections, *section)
			}
			if section := e.sliverChainSection(ctx, rec); section != nil {
				in.Sections = append(in.Sections, *section)
			}
		}
	}
	decisionChecker := e.decisionKeyChecker(ctx)
	if r.role == RoleImplementer {
		// Information only: the implementer sees the spec and diff checks
		// before the review (S651, adj 721).
		mergeBase, paths, err := e.branchChange(ctx, rec)
		change := branchChangeResult{MergeBase: mergeBase, Paths: paths, Err: err}
		if e.proj.Adj {
			in.Sections = append(in.Sections, e.decisionAdvisorySections(ctx, rec, sliceJSON, change, decisionChecker)...)
		}
		if err == nil {
			if section := e.bashGlobGrantsSection(ctx, rec, change); section != nil {
				in.Sections = append(in.Sections, *section)
			}
		}
	}
	if r.role == RoleReviewer {
		if section := e.decisionPathsSection(ctx, rec, sliceJSON); section != nil {
			in.Sections = append(in.Sections, *section)
		}
		mergeBase, paths, err := e.branchChange(ctx, rec)
		change := branchChangeResult{MergeBase: mergeBase, Paths: paths, Err: err}
		specBase = mergeBase
		if section := diffBaseSection(mergeBase); section != nil {
			in.Sections = append(in.Sections, *section)
		}
		if section := e.sliverChainSection(ctx, rec); section != nil {
			in.Sections = append(in.Sections, *section)
		}
		in.Sections = append(in.Sections, e.decisionAdvisorySections(ctx, rec, sliceJSON, change, decisionChecker)...)
		lines, unavailable := e.branchDecisionLines(ctx, rec, change)
		if section := formatCharsSection(lines, unavailable); section != nil {
			in.Sections = append(in.Sections, *section)
		}
		if section := e.branchWhitespaceDriftSection(ctx, rec, change); section != nil {
			in.Sections = append(in.Sections, *section)
		}
		if section := e.repeatedCommentSection(ctx, rec, change); section != nil {
			in.Sections = append(in.Sections, *section)
		}
		if section := portedRegexSection(e.proj.Path, rec.Worktree, rootJSON, granted, change); section != nil {
			in.Sections = append(in.Sections, *section)
		}
		if section := duplicateFuncsSection(e.proj.Path, rec.Worktree, rootJSON, granted, change); section != nil {
			in.Sections = append(in.Sections, *section)
		}
		if section := e.baseOverlaySection(ctx, rec, tmpDir, change, sliceChecklistSections(string(sliceJSON))["Check"], failingTestNames(string(sliceJSON))); section != nil {
			in.Sections = append(in.Sections, *section)
		}
		if section := e.roundOverlaySection(ctx, rec, tmpDir); section != nil {
			in.Sections = append(in.Sections, *section)
		}
		if section := e.duplicateTestSection(ctx, rec, change); section != nil {
			in.Sections = append(in.Sections, *section)
		}
		if section := goModuleImportsSection(rec.Worktree); section != nil {
			in.Sections = append(in.Sections, *section)
		}
		if section := e.timedEventsSection(rec); section != nil {
			in.Sections = append(in.Sections, *section)
		} else {
			in.Sections = append(in.Sections, *e.frictionEventSection(ctx, rec, change))
		}
		if section := e.untestedCallSitesSection(ctx, rec, change); section != nil {
			in.Sections = append(in.Sections, *section)
		}
		if section := e.unreachedChangesSection(ctx, rec, tmpDir, change, sliceChecklistSections(string(sliceJSON))["Implement"]); section != nil {
			in.Sections = append(in.Sections, *section)
		}
		if section := e.staleDocsSection(ctx, rec, change); section != nil {
			in.Sections = append(in.Sections, *section)
		}
		if section := e.sharedTreeSection(ctx, rec, change); section != nil {
			in.Sections = append(in.Sections, *section)
		}
		if section := e.otherCallersSection(ctx, rec, change); section != nil {
			in.Sections = append(in.Sections, *section)
		}
		if section := e.bashGlobGrantsSection(ctx, rec, change); section != nil {
			in.Sections = append(in.Sections, *section)
		}
		if section := e.newAPISubcommandsSection(ctx, rec, change); section != nil {
			in.Sections = append(in.Sections, *section)
		}
		if section := e.stateDocsSection(ctx, rec, change); section != nil {
			in.Sections = append(in.Sections, *section)
		}
		section, err := roundCheckSection(e.run.Dir(), rec.Checks)
		if err != nil {
			return fail("reviewer check evidence", err)
		}
		in.Sections = append(in.Sections, section)
		if section := checkLogCompareSection(e.run.Dir(), rec.Checks); section != nil {
			in.Sections = append(in.Sections, *section)
		}
		addSlicerCheckForItem(&in, e.run.Dir(), rec)
		// S865 (adj 878): tests the merge base already failed.
		if s := baseRedSection(rec.Checks); s != nil {
			in.Sections = append(in.Sections, *s)
		}
	}
	if r.role == RoleImplementer && entry.Vendor == "claude-local" {
		pack, err := os.ReadFile(filepath.Join(e.run.Dir(), "orientation.md"))
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			return fail("read orientation", err)
		}
		in.Orientation = string(pack)
	}
	progressFile := ""
	readLog := ""
	if entry.Vendor == "claude-local" {
		progressFile = filepath.Join(e.run.Dir(), "tmp", fmt.Sprintf("progress-%s.md", r.label()))
		in.ProgressFile = progressFile
		// ork keeps the log of what this local role reads (S371). Each attempt
		// starts a new one; a fresh session of the attempt keeps adding to it.
		readLog = filepath.Join(e.run.Dir(), "tmp", fmt.Sprintf("readlog-%s-%d.txt", r.label(), r.n))
		if attempt > 1 {
			readLog = filepath.Join(e.run.Dir(), "tmp", fmt.Sprintf("readlog-%s-%d-attempt-%d.txt", r.label(), r.n, attempt))
		}
		if err := os.Remove(readLog); err != nil && !errors.Is(err, os.ErrNotExist) {
			return fail("old read log", err)
		}
	}
	// A claude-local or codex-local implementer or part starts from a short
	// handoff instead of the earlier reports (S1244, adj 960; S1634, adj 1095):
	// one diff stat and one status read of the worktree, and a shape retry's
	// refused report. A claude-local implementer's stat is also its S841
	// start-of-session baseline; a failed read ends its round below, before any
	// session starts, and a failed `git status` pauses the round (S1275, adj 975).
	// A codex-local implementer has no baseline, so a failed stat read pauses it
	// here like a part's.
	var startStat string
	var startStatErr error
	if freshLocalVendor(entry.Vendor) && (r.role == RoleImplementer || r.role == RolePart) {
		startStat, startStatErr = e.gitRead(ctx, rec.Worktree, "diff", "--stat", "HEAD")
		if startStatErr != nil && (r.role != RoleImplementer || entry.Vendor != "claude-local") {
			return fail("handoff git diff", startStatErr)
		}
		status, err := e.treeStatus(ctx, rec.Worktree)
		if err != nil {
			return fail("handoff", err)
		}
		refused := ""
		if pend != nil && pend.Kind == runrec.PendingShape && pend.Role == r.role && pend.Round == r.n && pend.Part == r.part {
			// An unreadable refused report leaves only the Report shape section.
			refused, _, _ = e.refusedReport(rec, r.role, r.n, r.part)
		}
		in.Handoff = handoffFor(startStat, status, refused)
	}
	if r.role == RoleGate || r.role == RoleReviewer {
		implementerPerm, err := ResolvePermission(e.proj, RoleImplementer)
		if err != nil {
			return fail("implementer permissions", err)
		}
		in.Allow = PinGitC(implementerPerm.Allow, rec.Worktree)
		// The implementer's admitted Check lines are listed here too (adj 1029).
		// They follow the vendor that implemented, not the reader's.
		if claudeVendor(implementedBy(rec)) {
			in.Allow = append(in.Allow, admittedCheckLines(citedChecks, granted, rec.Worktree, in.Allow)...)
		}
		// The implementer's python3 grants (S1119, adj 1246) show in this brief as
		// the implementer has them. Their own allowlists do not change.
		implementerGrants, err := e.checkPythonGrants(ctx, rec, RoleImplementer, string(rootJSON), Permission{ReadOnly: implementerPerm.ReadOnly, Allow: in.Allow})
		if err != nil {
			return fail("implementer python3 grants", err)
		}
		in.Allow = withGoMod(implementerGrants, RoleImplementer, rec.Worktree, string(rootJSON)).Allow
	}
	if r.role == RoleGate {
		mergeBase, paths, err := e.branchChange(ctx, rec)
		change := branchChangeResult{MergeBase: mergeBase, Paths: paths, Err: err}
		specBase = mergeBase
		if section := diffBaseSection(mergeBase); section != nil {
			in.Sections = append(in.Sections, *section)
		}
		if section := e.sliverChainSection(ctx, rec); section != nil {
			in.Sections = append(in.Sections, *section)
		}
		in.Sections = append(in.Sections, e.decisionAdvisorySections(ctx, rec, sliceJSON, change, decisionChecker)...)
		lines, unavailable := e.branchDecisionLines(ctx, rec, change)
		if section := formatCharsSection(lines, unavailable); section != nil {
			in.Sections = append(in.Sections, *section)
		}
		if section := e.branchWhitespaceDriftSection(ctx, rec, change); section != nil {
			in.Sections = append(in.Sections, *section)
		}
		if section := e.repeatedCommentSection(ctx, rec, change); section != nil {
			in.Sections = append(in.Sections, *section)
		}
		if section := portedRegexSection(e.proj.Path, rec.Worktree, rootJSON, granted, change); section != nil {
			in.Sections = append(in.Sections, *section)
		}
		if section := duplicateFuncsSection(e.proj.Path, rec.Worktree, rootJSON, granted, change); section != nil {
			in.Sections = append(in.Sections, *section)
		}
		if section := e.baseOverlaySection(ctx, rec, tmpDir, change, sliceChecklistSections(string(sliceJSON))["Check"], failingTestNames(string(sliceJSON))); section != nil {
			in.Sections = append(in.Sections, *section)
		}
		if section := e.roundOverlaySection(ctx, rec, tmpDir); section != nil {
			in.Sections = append(in.Sections, *section)
		}
		if section := e.changedSinceSection(ctx, rec, session, tmpDir); section != nil {
			in.Sections = append(in.Sections, *section)
		}
		if section := e.staleDocsSection(ctx, rec, change); section != nil {
			in.Sections = append(in.Sections, *section)
		}
		section, err := roundCheckSection(e.run.Dir(), rec.Checks)
		if err != nil {
			return fail("gate check evidence", err)
		}
		in.Sections = append(in.Sections, section)
		if section := checkLogCompareSection(e.run.Dir(), rec.Checks); section != nil {
			in.Sections = append(in.Sections, *section)
		}
		addSlicerCheckForItem(&in, e.run.Dir(), rec)
		if s := baseRedSection(rec.Checks); s != nil {
			in.Sections = append(in.Sections, *s)
		}
	}
	if entryIndex > 0 {
		if section := fallbackSection(rec, r.role, entries[:entryIndex]); section.Body != "" {
			in.Sections = append(in.Sections, section)
		}
	}
	for _, q := range rec.Questions {
		if q.Answer != "" && q.Role == r.role && (pend == nil || q.Text != pend.Question) {
			in.Sections = append(in.Sections, BriefSection{Title: "Owner answer", Body: q.Text + "\n\nOwner answered: " + q.Answer})
		}
	}
	if section := otherAnswersSection(rec.Questions, r.role); section != nil {
		in.Sections = append(in.Sections, *section)
	}
	// S1858 (adj 1155): a resumed implementer gets no Earlier reports, and its
	// sandbox may not run the baseline.
	if t := rec.EarlierTests; r.role == RoleImplementer && r.n > 1 && t != nil {
		in.Sections = append(in.Sections, BriefSection{Title: "Earlier-round test counts", Body: fmt.Sprintf("Round %d %s reported Tests: %d passed, %d failed. These are earlier-round counts, not this round's; use them as the baseline when your sandbox cannot run the tests, and say so in your report.", t.Round, t.Role, t.Passed, t.Failed)})
	}
	var reports []string
	for _, report := range e.earlierReports(rec) {
		reports = append(reports, report.Text)
	}
	runAnswers := runOwnerAnswers(rec)
	citedSection, superseded := e.citedDecisions(ctx, sliceJSON, rec.Decisions, strings.Join(reports, "\n"), decisionChecker, r.role == RoleImplementer || r.role == RolePart, runAnswers)
	if citedSection != nil {
		// A worktree's adj copy lacks records decided on main since the
		// branch was cut (S684, adj 777).
		in.Sections = append(in.Sections, *citedSection)
	}
	if r.role == RoleImplementer || r.role == RoleReviewer {
		// S1651, *proposed*, adj 1112: docs lines that cite a superseded record
		// this slice cites, or a slice in its refs.
		if section := supersededCitationsSection(rec.Worktree, rec.Item, superseded); section != nil {
			in.Sections = append(in.Sections, *section)
		}
		// S1799, adj 1189-1192: guidance lines that still hold a phrase a
		// doc-only slice removes.
		if docOnlySlice(string(sliceJSON)) {
			if phrases := removedPhrases(string(sliceJSON)); phrases != nil {
				if section := removedPhrasesSection(rec.Worktree, phrases); section != nil {
					in.Sections = append(in.Sections, *section)
				}
			}
		}
	}
	if r.role == RoleReviewer || r.role == RoleGate || r.role == RoleArchitect || r.role == RoleUI {
		if r.role == RoleArchitect || r.role == RoleUI {
			// One merge-base read each (adj 937); a failed read leaves it empty.
			specBase, _ = e.mergeBase(ctx, rec)
		}
		if section := e.specEditsBriefSection(ctx, rec, sliceJSON, specBase); section != nil {
			in.Sections = append(in.Sections, *section)
		}
	}
	if rec.Decisions != "" {
		// The worktree's spec lacks the owner's spec check answers (S116).
		first := []BriefSection{{Title: "Owner decisions", Body: e.ownerDecisionBody(ctx, rec.Decisions, runAnswers, decisionChecker)}}
		if s := specAnswersSection(r.role, rec.Item, r.finish); s != nil {
			first = append(first, *s)
		}
		in.Sections = append(first, in.Sections...)
	}
	if session == "" && in.Handoff == nil {
		in.Earlier = e.earlierReports(rec)
	}
	in.ReadOnly = perm.ReadOnly
	in.Resumed = session != ""
	// One git call serves the resumed section and the read-only fingerprint.
	var before string
	var helpSince time.Time // a sibling part that ran after it may have changed the tree (S1921)
	if r.role == RoleHelp {
		helpSince = e.d.now()
	}
	if perm.ReadOnly || in.Resumed {
		if before, err = e.treeStatus(ctx, rec.Worktree); err != nil {
			if perm.ReadOnly {
				return fail("read-only fingerprint", err)
			}
			return fail("resumed session tree", err)
		}
		in.Tree = before
	}
	// S1797: a local implementer or part round that exits ok with no report
	// and no tree change is a stall. The tree content at the round's start,
	// with the contents of untracked files, is read here; a failed read only
	// turns that check off.
	var startContent string
	var startContentErr error
	if IsLocalVendor(entry.Vendor) && (r.role == RoleImplementer || r.role == RolePart) {
		startContent, startContentErr = e.treeFullContent(ctx, rec.Worktree)
	}
	var startTree string
	if r.role == RoleReviewer || r.role == RoleGate || r.role == RoleArchitect {
		startTree, err = e.treeFullContent(ctx, rec.Worktree)
		if err != nil {
			return fail("round start content fingerprint", err)
		}
		if in.Resumed {
			for i := len(rec.Roles) - 1; i >= 0; i-- {
				old := rec.Roles[i]
				if old.Role != r.role || old.Part != r.part {
					continue
				}
				if old.Session == session && old.StartTreeSHA256 != "" && old.StartTreeSHA256 == startTree {
					in.TreeUnchangedSince = old.Round
					// S455, adj 645, *proposed*: say whether a fix round ran since.
					for _, later := range rec.Roles {
						if later.Role == RoleImplementer && later.Round > old.Round {
							in.FixRoundSince = true
						}
					}
				}
				break
			}
		}
	}
	if wantsFilesResolution(in) {
		in.AnchorDrift = fileAnchorDrift(ctx, e.d, briefProjectDir(in), e.proj.Path, rec.Item, filesBodyFromSlice(in.SliceJSON))
		// S1031: the Files paths with uncommitted edits. A failed git status
		// leaves DirtyPaths nil and does not pause the run.
		if in.Tree != "" {
			in.DirtyPaths = uncommittedPaths(in.Tree)
		} else if in.Handoff != nil {
			in.DirtyPaths = uncommittedPaths(in.Handoff.Status)
		} else if status, err := e.treeStatus(ctx, rec.Worktree); err == nil {
			in.DirtyPaths = uncommittedPaths(status)
		}
	}
	if takesHelp(r, entry.Vendor) {
		in.Sections = append(in.Sections, e.helpSection(rec, r))
	}
	// S2142; adj 1410: with the routine setting, the role may mark its questions routine.
	if e.proj.AutoAnswerRoutine {
		in.Sections = append(in.Sections, routineSection())
	}
	brief, err := BuildBrief(in)
	if err != nil {
		return fail("brief", err)
	}

	stepID := e.stepStart(ctx, rec, r, entry)
	stop := e.heartbeat(ctx, rec, stepID)
	defer stop()
	// S1421, adj 1015 (engine.fix-round-overlay = write-tree): the worktree as a
	// git tree at the start of an implementer fix round, so the reviewer and the
	// gate can revert only that round's change. S1436: reviewer and gate rounds
	// also save it, so a resumed gate can list what changed since its session
	// last reported. A failed write leaves it empty: the overlays are advisory
	// and never stop the run.
	var startTreeID string
	if (r.role == RoleImplementer && r.part == "" && !r.finish && r.n > 1) || r.role == RoleReviewer || r.role == RoleGate {
		if id, err := e.worktreeTree(ctx, rec.Worktree, tmpDir); err == nil {
			startTreeID = id
		}
	}
	idx := -1
	err = e.run.Update(func(rr *runrec.Record) {
		// Only the attempt that runs as the automatic retry carries its context;
		// the refused attempt stays as history without the label.
		retry := automaticShapeRetry(pend)
		if retry != nil {
			for i := range rr.Roles {
				if r.is(rr.Roles[i]) {
					rr.Roles[i].ShapeRetry = nil
				}
			}
		}
		rr.Roles = append(rr.Roles, runrec.RoleRecord{
			StartTreeSHA256: startTree, StartTree: startTreeID,
			Role: r.role, Part: r.part, Round: r.n, Vendor: entry.Vendor, Model: entry.Model, Effort: entry.Effort,
			ShapeRetry: retry,
			Step:       stepID, StartedAt: e.d.now(),
		})
		idx = len(rr.Roles) - 1
	})
	if err != nil {
		return outcome{}, err
	}

	onEvent, endActivity := e.startActivity(r.role)
	defer endActivity()
	onLive := e.liveHook(r.role)
	// The watchdog (S182) ends runCtx when the role has been silent for too
	// long; the adapters kill the role's process group when their context ends.
	runCtx, kill := context.WithCancel(ctx)
	defer kill()
	watch, stopWatch, hung := e.watchRole(runCtx, kill, entry.Vendor, func() int { return e.run.Snapshot().Roles[idx].PGID })
	defer stopWatch()
	what := fmt.Sprintf("%s round %d", r.role, r.n)
	if r.part != "" {
		what = fmt.Sprintf("%s %s round %d", r.role, r.part, r.n)
	}
	endWork := e.beginWork(what, watch)
	defer endWork()
	originalBrief := brief
	var res Result
	var runErr error
	var spentTokens int
	var spentCost float64
	var denials []runrec.DeniedCommand
	var approvalDenials int
	// S841, *proposed*: a claude-local implementer keeps the diff stat
	// from the start of each session. A restart that shows the same stat means
	// the session made no tracked edit, so no fresh session starts.
	trackStat := r.role == RoleImplementer && entry.Vendor == "claude-local"
	var statBaseline string
	var startErr error
	if trackStat {
		// The handoff's stat read above (S1244).
		if statBaseline, startErr = startStat, startStatErr; startErr != nil {
			runErr = fmt.Errorf("restart git diff: %w", startErr)
		}
	}
	// promptTokens is the round's first context: its prompt size (S1240).
	var promptTokens atomic.Int64
	// S2136 (adj 1416, 1417): a local round counts its vendor process as running
	// from its first session to its last, and stamps its first model output once,
	// across the sessions it restarts.
	var localRoles int
	var localDone func()
	defer func() {
		if localDone != nil {
			localDone()
		}
	}()
	var firstOutput atomic.Pointer[time.Time]
	var onOutput func()
	var localUsage RoundUsage
	var servedModel string
	if IsLocalVendor(entry.Vendor) {
		onOutput = func() {
			now := e.d.now()
			firstOutput.CompareAndSwap(nil, &now)
		}
	}
	for startErr == nil {
		sessionCtx, endSession := context.WithCancel(runCtx)
		var contextTokens, turns atomic.Int64
		var stopLocal atomic.Pointer[localEnd]
		if localDone == nil && IsLocalVendor(entry.Vendor) {
			localRoles, localDone = e.d.Vendors.StartLocal()
		}
		res, runErr = e.d.Runner.Run(sessionCtx, Request{
			RunID: rec.ID,
			Role:  r.role, Part: r.part, Round: r.n, Vendor: entry.Vendor, Model: entry.Model, Effort: entry.Effort,
			Brief: brief, Worktree: rec.Worktree, TempDir: tempDir, TMPDir: tmpDir, ReportPath: reportPath,
			ProgressFile: progressFile, ReadLog: readLog, RefsDir: refsDir, CitedPaths: cited,
			ReviewerScripts: e.proj.ReviewerScripts,
			OnContext: func(tokens int) {
				if entry.Vendor == "codex-local" {
					// S1634, adj 1094: codex reports usage only at the end of its
					// turn, so the total is recorded and nothing ends the session.
					e.run.Update(func(rr *runrec.Record) { rr.Roles[idx].ContextTokens = tokens })
					return
				}
				if entry.Vendor != "claude-local" {
					return
				}
				first := turns.Add(1) == 1
				if first && promptTokens.CompareAndSwap(0, int64(tokens)) {
					e.run.Update(func(rr *runrec.Record) { rr.Roles[idx].PromptTokens = tokens })
				}
				switch {
				case tokens >= localHardTokens:
					// adj 961: no fresh session, even after a restart was asked for.
					stopLocal.CompareAndSwap(nil, &localEnd{ceiling: true,
						reason: "local turn reached " + groupedTokens(tokens) + " tokens, at or over the " + groupedTokens(localHardTokens) + "-token ceiling"})
					endSession()
				case tokens > localFreshLimit() && first:
					// A fresh session would start from the same prompt (S1240).
					stopLocal.CompareAndSwap(nil, &localEnd{
						reason: "local prompt is " + groupedTokens(tokens) + " tokens, over the " + groupedTokens(localFreshLimit()) + "-token threshold"})
					endSession()
				case tokens > localFreshLimit() && contextTokens.CompareAndSwap(0, int64(tokens)):
					endSession()
				}
			},
			Allowlist: perm.Allow, ReadOnly: perm.ReadOnly, Resume: session,
			OnEvent:  func() { watch.touch(); onEvent() },
			OnLive:   func(l Live) { watch.touch(); onLive(l) },
			OnStart:  func(pgid int) { e.run.Update(func(rr *runrec.Record) { rr.Roles[idx].PGID = pgid }) },
			OnOutput: onOutput,
		})
		endSession()
		localUsage = localUsage.plus(res.Usage)
		if servedModel == "" {
			servedModel = res.ServedModel
		}
		res = stepUsage(entry.Vendor, e.run.Snapshot().Roles[:idx], res)
		res.Tokens += spentTokens
		res.CostUSD += spentCost
		res.Denials = append(denials, res.Denials...)
		res.ApprovalDenials += approvalDenials
		if end := stopLocal.Load(); end != nil && runCtx.Err() == nil {
			runErr = errors.New(end.reason)
			if end.ceiling {
				res.Session = "" // nothing resumes it (adj 961)
			}
			break
		}
		tokens := int(contextTokens.Load())
		if tokens == 0 || runCtx.Err() != nil || !errors.Is(runErr, context.Canceled) {
			break
		}
		// Run has joined the old process and its stream callbacks. The round's
		// slot, heartbeat and watchdog stay alive while only this session ends.
		stat, err := e.gitRead(runCtx, rec.Worktree, "diff", "--stat", "HEAD")
		if err != nil {
			runErr = fmt.Errorf("restart git diff: %w", err)
			break
		}
		if trackStat {
			if stat == statBaseline {
				runErr = errors.New("diff stat unchanged")
				break
			}
			statBaseline = stat
		}
		progress, err := ReadReport(filepath.Dir(progressFile), filepath.Base(progressFile))
		savedProgress := err == nil && strings.TrimSpace(progress) != ""
		if err != nil {
			progress = "No readable progress note is available."
		}
		if err := os.Remove(reportPath); err != nil && !errors.Is(err, os.ErrNotExist) {
			runErr = fmt.Errorf("restart old report: %w", err)
			break
		}
		instruction := "Continue its saved work; do not repeat completed steps."
		if r.role == RoleImplementer {
			instruction = "Read the progress note first; do not reread the files listed in its anchor log. Continue its saved work; do not repeat completed steps."
			if !savedProgress {
				instruction = "No progress was saved; start at step 1 and write the note first."
			}
		}
		read, err := readLogSection(readLog)
		if err != nil {
			runErr = fmt.Errorf("restart read log: %w", err)
			break
		}
		brief = originalBrief + "\n## Fresh local session\n\nThe previous session ended at its context threshold. " + instruction + "\n\nProgress note:\n\n" + progress + "\n\n" + read + "Git diff --stat:\n\n" + stat + "\n"
		session = ""
		spentTokens, spentCost, denials = res.Tokens, res.CostUSD, res.Denials
		approvalDenials = res.ApprovalDenials
		if err := e.run.Update(func(rr *runrec.Record) {
			role := &rr.Roles[idx]
			role.Restarts = append(role.Restarts, runrec.SessionRestart{At: e.d.now(), Tokens: tokens})
			role.PGID = 0
			role.Session = ""
			role.SessionTokens, role.SessionCostUSD = 0, 0
			role.Tokens, role.CostUSD = spentTokens, spentCost
			role.Denials, role.DeniedCommands = denialNames(denials), denials
		}); err != nil {
			return outcome{}, err
		}
	}
	stopWatch()
	if localDone != nil {
		localDone() // the round's last session has ended (S2136)
	}
	// Codex reports its session's running total, so this round's share is the total
	// less what the same session's earlier rounds hold (S2136).
	if entry.Vendor == "codex-local" {
		localUsage = codexShare(localUsage, e.run.Snapshot().Roles[:idx], res.Session)
	}
	if err := ctx.Err(); err != nil {
		release()
		if e.run.Snapshot().State == runrec.StateStopped {
			updateErr := e.run.Update(func(rr *runrec.Record) {
				role := &rr.Roles[idx]
				role.EndedAt = e.d.now()
				role.Exit = "cancelled"
				role.Local = localRecord(entry.Vendor, localUsage, role.StartedAt, role.EndedAt, firstOutput.Load(), localRoles, servedModel)
				if res.Reason != "" {
					role.Reason = failReason("cancelled", res.Reason, nil)
				}
				role.Session = res.Session
				role.Tokens = res.Tokens
				role.CostUSD = res.CostUSD
				role.SessionTokens = res.SessionTokens
				role.SessionCostUSD = res.SessionCostUSD
				role.HaikuRequests = res.HaikuRequests
				role.HaikuLongRequests = res.HaikuLongRequests
			})
			return outcome{}, updateErr
		}
		return outcome{}, err // the role stays running in the record; a restart marks it lost
	}
	// A runner without an error finished by itself; its result is real even
	// when it returned in the tick the watchdog fired.
	if watch != nil && watch.died && runErr != nil {
		release()
		pgid := e.run.Snapshot().Roles[idx].PGID
		reason := fmt.Sprintf("%s round %d died: process group %d is gone", r.role, r.n, pgid)
		if watch.noPGID {
			reason = fmt.Sprintf("%s round %d died: no process group within %s", r.role, r.n, formatLimit(e.d.noPGIDLimit()))
		}
		previous := false
		for _, old := range rec.Roles {
			if r.is(old) && old.Exit == "died" {
				previous = true
			}
		}
		if err := e.run.Update(func(rr *runrec.Record) {
			role := &rr.Roles[idx]
			role.EndedAt, role.Exit, role.Reason = e.d.now(), "died", reason
			role.Local = localRecord(entry.Vendor, localUsage, role.StartedAt, role.EndedAt, firstOutput.Load(), localRoles, servedModel)
			role.Session, role.Tokens, role.CostUSD = res.Session, res.Tokens, res.CostUSD
			role.SessionTokens, role.SessionCostUSD = res.SessionTokens, res.SessionCostUSD
			role.HaikuRequests, role.HaikuLongRequests = res.HaikuRequests, res.HaikuLongRequests
		}); err != nil {
			return outcome{}, err
		}
		stop()
		endWork()
		endActivity()
		e.stepFail(ctx, rec, stepID, "died", reason, nil)
		if previous {
			reason = fmt.Sprintf("%s round %d died twice: process group %d is gone", r.role, r.n, pgid)
			if watch.noPGID {
				reason = fmt.Sprintf("%s round %d died twice: no process group within %s", r.role, r.n, formatLimit(e.d.noPGIDLimit()))
			}
			return outcome{}, e.pause(runrec.Pending{Kind: runrec.PendingLost, State: r.state, Role: r.role, Round: r.n, Reason: reason})
		}
		return e.runRound(ctx, r, pend)
	}
	if hung() && runErr != nil && !IsLocalVendor(entry.Vendor) {
		release()
		limit, _ := e.d.hungLimit()
		return e.endHungRound(ctx, rec, r, idx, stepID, res, limit, stop)
	}
	if hung() && runErr != nil && IsLocalVendor(entry.Vendor) {
		res.Reason = "local role exceeded " + formatLimit(LocalRoleAfter)
		runErr = fmt.Errorf("%s: %w", res.Reason, runErr)
	}
	class := res.Exit
	switch {
	case runErr != nil:
		class = ExitError
	case class == "":
		class = ExitError
		runErr = errors.New("the runner gave no exit class")
	}

	// A rate limit or out of credits ends the vendor's turn for a while: the
	// next rounds, of this run and of others, skip its rows (S169). An error
	// exit does not, and neither does a hung role (it returned above). The mark
	// comes before the slot is freed, so that a round that waits for the slot
	// finds the vendor out when it gets it. The vendor process has ended, so
	// the slot is freed here.
	if class == ExitRateLimited || class == ExitOutOfCredits {
		reason := strings.TrimSpace(res.Reason)
		if reason == "" {
			reason = string(class)
		}
		e.d.Vendors.MarkOut(entry.Vendor, reason, e.d.now())
	}
	release()

	var changed bool
	var statusErr error
	if perm.ReadOnly {
		var after string
		if after, statusErr = e.treeStatus(ctx, rec.Worktree); statusErr == nil {
			changed = after != before && !(r.role == RoleHelp && siblingPartRan(e.run.Snapshot(), r.part, helpSince))
		}
	}

	connectionFailure := class == ExitConnection
	// Once the resume is spent, use error only when another row exists.
	// A last-row connection stays retryable after the owner resumes it.
	if connectionFailure && (connectionRetried || res.Session == "") && nextEntry(entries, entryIndex, ExitError) < len(entries) {
		class = ExitError
	}
	// A denial stops the retry, except that a stalled claude-local round is
	// still retried when its only denials are ork's own approval-hook denials
	// (S1464, adj 1152).
	stallWithHookDenials := strings.HasPrefix(res.Reason, LocalStreamStallReason) && len(res.Denials) == res.ApprovalDenials
	resumeConnection := connectionFailure && !connectionRetried && res.Session != "" && (len(res.Denials) == 0 || stallWithHookDenials) && !changed && statusErr == nil

	text, file := "", ""
	// stalled is set when the S1797 check below flags the round (S2137).
	stalled := false
	if class == ExitOK {
		text, file = e.readReport(reportPath, reportName, res.Report)
		// A local implementer or part report over the cap is junk (S1238, adj
		// 964): an error exit, so the round falls back to the next row, or stops
		// on the last row, with no automatic shape retry on the local row. The
		// report file stays recorded on the role row.
		if IsLocalVendor(entry.Vendor) && (r.role == RoleImplementer || r.role == RolePart) && len(text) > localJunkReportBytes {
			class = ExitError
			runErr = fmt.Errorf("local report is %d bytes, over the 64 KB cap", len(text))
		}
		// S1797 (owner decision, Jon, 2026-12-15): a local implementer or part
		// round with no report and no tree change is a stall. It is an error exit
		// like the junk report, so it falls back or stops with no shape retry, and
		// the reason names the evidence.
		if IsLocalVendor(entry.Vendor) && (r.role == RoleImplementer || r.role == RolePart) && startContentErr == nil && strings.TrimSpace(text) == "" {
			if fresh, err := e.treeFullContent(ctx, rec.Worktree); err == nil && fresh == startContent {
				session := res.Session
				if session == "" {
					session = "none"
				}
				secs := int(e.d.now().Sub(e.run.Snapshot().Roles[idx].StartedAt).Seconds())
				class = ExitError
				stalled = true
				runErr = fmt.Errorf("%s (vendor %s, model %s, %ds, session %s)", LocalNoOutputReason, entry.Vendor, entry.Model, secs, session)
			}
		}
		// A request for help that ork cannot serve is an error exit, so the next
		// row takes the round (S1921, adj 1630).
		if class == ExitOK && takesHelp(r, entry.Vendor) && helpQuestion(text) != "" {
			switch {
			case helpCount(e.run.Snapshot(), r) >= helpLimit:
				class, runErr = ExitError, errors.New("local role asked for help again")
			case e.d.Vendors.IsOut(helpEntry.Vendor):
				class, runErr = ExitError, errors.New("local role asked for help and claude is out")
			}
		}
	}
	// An implementer or part round that did not exit ok keeps its runner's exit
	// tail in an exit log beside its report (S1218, *proposed*). A failed write
	// is named in the cause and does not pause the run.
	exitLog, exitLogErr := "", error(nil)
	// S2137: a stalled round's exit log also holds the redacted raw event stream of
	// its codex-local round, under a header after the exit tail.
	exitText := res.ExitTail
	if stalled && res.Events != "" {
		exitText += "--- raw events (S2137) ---\n" + res.Events
	}
	if class != ExitOK && (r.role == RoleImplementer || r.role == RolePart) && exitText != "" {
		exitLog = strings.TrimSuffix(reportName, ".md") + "-exit.txt"
		if exitLogErr = os.WriteFile(filepath.Join(e.run.Dir(), exitLog), []byte(exitText), 0o600); exitLogErr != nil {
			exitLog = ""
		}
	}
	fallback := fallbackExit(class)
	fallingBack := fallback && len(res.Denials) == res.ApprovalDenials && !changed && statusErr == nil && nextEntry(entries, entryIndex, class) < len(entries)
	err = e.run.Update(func(rr *runrec.Record) {
		// A sibling round of the same state may have paused the slice already;
		// its pause context is not this round's to clear.
		// A helper's pause is the context of the local round it served, which
		// ends it (S1921).
		if !fallingBack && rr.State == r.state && (rr.Pending == nil || rr.Pending.Role == "" || rr.Pending.Role == r.role || rr.Pending.Role == RoleHelp) {
			rr.Pending = nil
		}
		role := &rr.Roles[idx]
		role.EndedAt = e.d.now()
		role.Exit = string(class)
		role.Local = localRecord(entry.Vendor, localUsage, role.StartedAt, role.EndedAt, firstOutput.Load(), localRoles, servedModel)
		if class != ExitOK {
			role.Reason = failReason(class, res.Reason, runErr)
		}
		role.ExitLog = exitLog
		if exitLogErr != nil {
			role.Reason += "; exit log: " + exitLogErr.Error()
		}
		if class == ExitUnclassified {
			// The round's own run time is what the exit cost (S727).
			rr.AddFriction(FrictionUnclassifiedExit, role.EndedAt, int(role.EndedAt.Sub(role.StartedAt).Seconds()))
		}
		role.Session = res.Session
		role.Tokens = res.Tokens
		role.CostUSD = res.CostUSD
		role.SessionTokens = res.SessionTokens
		role.SessionCostUSD = res.SessionCostUSD
		role.HaikuRequests = res.HaikuRequests
		role.HaikuLongRequests = res.HaikuLongRequests
		role.Denials = denialNames(res.Denials)
		role.DeniedCommands = res.Denials
		role.Report = file
		if role.ShapeRetry != nil {
			role.ShapeRetry.AutomaticShapeRetry = false
		}
	})
	if err != nil {
		return outcome{}, err
	}
	endActivity()

	// A helper that did not exit ok fails only its own step: the local round
	// goes on without an answer (S1921).
	if r.role == RoleHelp && class != ExitOK && !changed && statusErr == nil {
		stop()
		e.stepFail(ctx, rec, stepID, class, res.Reason, runErr)
		return outcome{}, nil
	}

	if resumeConnection {
		stop()
		kill()
		endWork()
		e.stepFail(ctx, rec, stepID, class, res.Reason, runErr)
		if e.d.Sleep != nil {
			if err := e.d.Sleep(ctx, 30*time.Second); err != nil {
				return outcome{}, err
			}
		} else {
			timer := time.NewTimer(30 * time.Second)
			defer timer.Stop()
			select {
			case <-ctx.Done():
				return outcome{}, ctx.Err()
			case <-timer.C:
			}
		}
		return e.runRound(ctx, r, pend)
	}

	if fallingBack {
		stop()
		e.stepFail(ctx, rec, stepID, class, res.Reason, runErr)
		return outcome{}, nil
	}

	var stopReason string
	switch {
	case class != ExitOK:
		stopReason = fmt.Sprintf("%s round %d exited %s", r.role, r.n, class)
		if len(res.Denials) > 0 {
			stopReason += ": permission denied: " + denialTexts(res.Denials)
		}
		stopReason = withExitCause(stopReason, class, res.Reason, runErr)
		if fallback {
			stopReason += "; " + fallbackReasons(e.run.Snapshot(), r.role)
		}
	case changed:
		stopReason = fmt.Sprintf("%s round %d changed the tree, and it is a read-only role", r.role, r.n)
	}
	if stopReason != "" {
		stop()
		e.stepFail(ctx, rec, stepID, class, res.Reason, runErr)
		if connectionFailure && len(res.Denials) == 0 && !changed && statusErr == nil {
			reason := strings.Join(strings.Fields(fmt.Sprintf("%s round %d (%s): connection error: %s", r.role, r.n, entry.Vendor, res.Reason)), " ")
			return outcome{}, e.pauseError(r, reason)
		}
		return outcome{}, e.stop(ctx, stopReason)
	}
	stop()
	// A gate round closes with its verdict, which is known only once the
	// report is read (slicer s408), and only when the engine accepts the round:
	// a round that pauses (a shape problem, an owner question, a blocker
	// finding, an error) closes without one, and its rerun is a new step that
	// carries the verdict (S204, *proposed*). Every other round closes here. closeStep closes the step once: the
	// deferred call closes a held gate step on every exit that did not close
	// it with the verdict.
	closed := false
	closeStep := func(verdict string) {
		if closed {
			return
		}
		closed = true
		e.stepEnd(ctx, rec, stepID, "done", verdict)
	}
	if r.role == RoleGate {
		defer closeStep("")
	} else {
		closeStep("")
	}
	if statusErr != nil {
		return fail("read-only fingerprint", statusErr)
	}

	// The helper's answer has no report shape and asks no one (S1921).
	if r.role == RoleHelp {
		return outcome{ok: true, text: text, file: file}, nil
	}
	// A local round that asks for help is not judged for shape: the helper runs,
	// then the local role again.
	if takesHelp(r, entry.Vendor) {
		if question := helpQuestion(text); question != "" {
			endWork() // the local round is over before the helper starts
			return e.askForHelp(ctx, r, question, pend)
		}
	}

	// The report.
	retried := pend != nil && pend.Kind == runrec.PendingShape && pend.Role == r.role && pend.Round == r.n && pend.Part == r.part
	rep, tri, findings, bad, err := judgeReport(r, text, false, !retried)
	if err != nil {
		return outcome{}, err
	}
	// A report with a shape error has no verdict to record.
	verdict := ""
	if rep != nil {
		verdict = strings.ToLower(rep.Verdict)
	}
	if bad != nil {
		plain := bad.Error()
		p := runrec.Pending{
			Kind: runrec.PendingShape, State: r.state, Role: r.role, Part: r.part, Round: r.n,
			Reason: plain, ShapeError: plain, ShapeFinding: shapeFindingText(bad.Findings),
			Asked: reportAsksOwner(text),
		}
		// A report that also asks the owner is retried too (S287, *proposed*):
		// the retry brief tells the role to keep its question. Only the one
		// automatic retry per role and round runs.
		if !retried {
			p.AutomaticShapeRetry = true
			return outcome{}, e.run.Update(func(rr *runrec.Record) {
				rr.Roles[idx].ShapeRetry = &p
				if rr.State == r.state && (rr.Pending == nil || rr.Pending.Role == r.role) {
					rr.Pending = &p
				}
			})
		}
		// A pause: count it, and at the cap name the refused report and the
		// ways past (S298, *proposed*).
		p.ShapePauses = nextShapePauses(pend, r.role, r.n)
		if shapeCapped(&p) {
			p.Reason = cappedShapeReason(plain, r.role, file, rec.ID, p.ShapePauses)
		}
		return outcome{}, e.pauseShape(p)
	}
	out, err := e.routeReport(r, rep, tri, findings, text, file)
	if err != nil || !out.ok {
		return out, err
	}
	closeStep(verdict) // a no-op for a round that closed above
	return out, nil
}

// judgeReport checks a role's report: the shared shape checks, then, for the
// reviewer, UI pass and gate, the findings. A report that breaks the shape comes
// back as bad, with every problem and the lines of each finding that failed.
// With lenient set (the owner accepted the report, S298, *proposed*) an owner
// finding whose options are not right is kept as a plain finding.
func judgeReport(r round, text string, lenient, firstAttempt bool) (rep *Report, tri *Triaged, findings string, bad *ShapeError, err error) {
	rep, err = CheckReport(r.role, r.finish, text, r.needsOutcome)
	var problems, shown []string
	var se *ShapeError
	if errors.As(err, &se) {
		problems = se.Problems
	} else if err != nil {
		return nil, nil, "", nil, err
	}
	if firstAttempt && ownerFreeText(text) {
		problems = append(problems, ownerFreeTextProblem)
	}
	if r.role == RoleReviewer || r.role == RoleUI || r.role == RoleGate {
		var ferr error
		if r.role == RoleGate {
			tri, ferr = triageGate(text, lenient)
		} else {
			tri, ferr = triage(text, lenient)
		}
		if ferr != nil {
			var fse *ShapeError
			if errors.As(ferr, &fse) {
				problems = append(problems, fse.Problems...)
				shown = fse.Findings
			}
		} else if r.role != RoleGate {
			findings = tri.Fix
		}
	}
	if len(problems) > 0 {
		return rep, tri, findings, &ShapeError{Problems: problems, Findings: shown}, nil
	}
	return rep, tri, findings, nil, nil
}

// routeReport acts on a report that passed its checks: an owner question or a
// blocker finding pauses the slice, other findings are kept. The outcome is ok
// when the round goes on.
func (e *Engine) routeReport(r round, rep *Report, tri *Triaged, findings, text, file string) (outcome, error) {
	// Tool feedback is advisory (relay v12, adj 325): the run keeps up to 3
	// entries, and the report goes on without those lines, so no later brief
	// or fix round carries them.
	text, _ = splitToolFeedback(r.role, text)
	if len(rep.ToolFeedback) > 0 {
		// Each entry gets its stable key; an entry whose key the run holds is
		// not added again, so a repeat is filed once (S387, *proposed*).
		entries := make([]ToolFeedback, len(rep.ToolFeedback))
		for i, f := range rep.ToolFeedback {
			f.Key = ToolFeedbackKey(f.Tool, f.Kind, f.Proposal)
			entries[i] = f
		}
		var added []ToolFeedback
		if err := e.run.Update(func(rr *runrec.Record) { added = rr.AddToolFeedback(entries) }); err != nil {
			return outcome{}, err
		}
		// Staging is advisory (S2098) and its failure never reaches the round.
		e.fileToolFeedback(added)
	}
	// Keep a counted Tests line for later implementer briefs (S1858). A gate's
	// reliance line sets HasTests too, but holds no counts.
	if rep.HasTests && hasTestsLine(text) {
		counts := runrec.ReportedTests{Role: r.role, Round: r.n, Passed: rep.Passed, Failed: rep.Failed}
		if err := e.run.Update(func(rr *runrec.Record) { rr.EarlierTests = &counts }); err != nil {
			return outcome{}, err
		}
	}
	if rep.Question != "" {
		err := e.run.Update(func(rr *runrec.Record) {
			rr.Questions = append(rr.Questions, runrec.Question{Ask: rep.Ask, Role: r.role, Round: r.n, Text: rep.Question, Key: rep.Key, At: e.d.now()})
		})
		if err != nil {
			return outcome{}, err
		}
		return outcome{}, e.pause(runrec.Pending{
			Kind: runrec.PendingQuestion, State: r.state, Role: r.role, Part: r.part, Round: r.n,
			Reason:   fmt.Sprintf("%s round %d needs the owner", r.label(), r.n),
			Question: rep.Question, Ask: rep.Ask, Key: rep.Key,
		})
	}
	if tri != nil {
		if err := e.recordFindings(r, tri); err != nil {
			return outcome{}, err
		}
		// An owner finding blocks the gate only when its report marks it.
		if tri.Blocker() != nil {
			for _, f := range tri.Owner {
				if !f.Blocker {
					continue
				}
				for _, q := range e.run.Snapshot().Questions {
					if q.Answer != "" && q.Ask != nil && findingKey(KindOwner, q.Ask.Title) == findingKey(KindOwner, f.Title) {
						return outcome{}, e.pauseError(r, "answered blocker repeated: "+f.Title)
					}
				}
			}
			for _, f := range tri.Owner {
				if f.Blocker {
					if err := e.askBlocker(r, f); err != nil {
						return outcome{}, err
					}
				}
			}
			return outcome{}, nil
		}
	}
	return outcome{ok: true, text: text, report: rep, findings: findings, triage: tri, file: file}, nil
}

// acceptShape is a round that the owner ended with ork retry --accept-shape
// (S298, *proposed*): the refused report is read again with the lenient rule
// for owner findings, and goes on as if the role had given it. No role runs. A
// gate round opens its own ledger step, on the lineup row of the refused
// attempt, and closes it with the verdict once the engine accepts the round (the
// refused attempt's step closed without one, S204).
func (e *Engine) acceptShape(ctx context.Context, r round) (outcome, error) {
	rec := e.run.Snapshot()
	text, file, err := e.refusedReport(rec, r.role, r.n, r.part)
	if err != nil {
		return outcome{}, e.pauseError(r, "accept-shape: "+err.Error())
	}
	rep, tri, findings, bad, err := judgeReport(r, text, true, false)
	if err == nil && bad != nil {
		err = bad
	}
	if err != nil {
		return outcome{}, e.pauseError(r, "accept-shape: "+err.Error())
	}
	var entry runrec.LineupEntry
	for i := len(rec.Roles) - 1; i >= 0; i-- {
		if old := rec.Roles[i]; old.Role == r.role && old.Round == r.n {
			entry = runrec.LineupEntry{Vendor: old.Vendor, Model: old.Model, Effort: old.Effort}
			break
		}
	}
	// The verdict goes only with a round the engine accepts; every other exit
	// closes the step without one.
	verdict := ""
	if r.role == RoleGate {
		if stepID := e.stepStart(ctx, rec, r, entry); stepID != "" {
			defer func() { e.stepEnd(ctx, rec, stepID, "done", verdict) }()
		}
	}
	err = e.run.Update(func(rr *runrec.Record) {
		for i := len(rr.Roles) - 1; i >= 0; i-- {
			if r.is(rr.Roles[i]) {
				rr.Roles[i].ShapeAccepted = true
				rr.Roles[i].ShapeRetry = nil // the counted context is spent
				break
			}
		}
		if rr.State == r.state && (rr.Pending == nil || rr.Pending.Role == "" || rr.Pending.Role == r.role) {
			rr.Pending = nil
		}
	})
	if err != nil {
		return outcome{}, err
	}
	out, err := e.routeReport(r, rep, tri, findings, text, file)
	if err == nil && out.ok {
		verdict = strings.ToLower(rep.Verdict)
	}
	return out, err
}

// refusedReport reads the newest report of the role in the round, the one the
// shape check refused.
func (e *Engine) refusedReport(rec runrec.Record, role string, round int, part string) (text, file string, err error) {
	for i := len(rec.Roles) - 1; i >= 0; i-- {
		if old := rec.Roles[i]; old.Role == role && old.Round == round && old.Part == part {
			file = old.Report
			break
		}
	}
	if file == "" {
		return "", "", errors.New("the refused report is not in the run record")
	}
	b, err := clirun.ReadRegularFile(filepath.Join(e.run.Dir(), file))
	if err != nil {
		return "", "", fmt.Errorf("the refused report cannot be read: %w", err)
	}
	return string(b), file, nil
}

// acceptShapeCheck says whether the report the paused role gave can be
// accepted: only the missing options of an owner finding of a reviewer, UI
// pass or gate can. It returns a refusal otherwise.
func (e *Engine) acceptShapeCheck(rec runrec.Record) error {
	const only = "only an owner finding's missing options can be accepted"
	p := rec.Pending
	if p.Role != RoleReviewer && p.Role != RoleUI && p.Role != RoleGate {
		return refusef("%s; the %s's report has no findings", only, p.Role)
	}
	text, _, err := e.refusedReport(rec, p.Role, p.Round, p.Part)
	if err != nil {
		return refusef("%s: %v", only, err)
	}
	_, _, _, bad, err := judgeReport(round{role: p.Role, n: p.Round}, text, true, false)
	if err != nil {
		return refusef("%s: %v", only, err)
	}
	if bad != nil {
		return refusef("%s; the report also has: %s", only, oneLine(strings.Join(bad.Problems, "; ")))
	}
	return nil
}

// fallbackSection gives the next row the failed attempts of earlier rows of
// this role, including attempts with identical lineup entries.
func fallbackSection(rec runrec.Record, role string, earlier []runrec.LineupEntry) BriefSection {
	var history runrec.Record
	for _, record := range rec.Roles {
		if record.Role != role {
			continue
		}
		for _, entry := range earlier {
			if record.Vendor == entry.Vendor && record.Model == entry.Model && record.Effort == entry.Effort {
				history.Roles = append(history.Roles, record)
				break
			}
		}
	}
	reasons := fallbackReasons(history, role)
	if reasons == "" {
		return BriefSection{}
	}
	return BriefSection{
		Title: "Earlier lineup rows",
		Body:  reasons + ". The worktree may hold partial work. Check `git status` before continuing.",
	}
}

// withExitCause appends the cause of a failed round to msg. A runner error is
// appended as before. An unclassified exit without a runner error appends the
// first line of the result reason, so the stop names its cause (adj 794).
func withExitCause(msg string, class ExitClass, reason string, runErr error) string {
	if runErr != nil {
		return msg + ": " + runErr.Error()
	}
	if class == ExitUnclassified {
		line, _, _ := strings.Cut(strings.TrimSpace(reason), "\n")
		if line = strings.TrimSpace(line); line != "" {
			return msg + ": " + line
		}
	}
	return msg
}

// fallbackReasons preserves the exit and row identity of each failed attempt,
// and names each round the gate failed (S1530).
func fallbackReasons(rec runrec.Record, role string) string {
	var reasons []string
	for _, r := range rec.Roles {
		if r.Role != role {
			continue
		}
		what := ""
		switch {
		case fallbackExit(ExitClass(r.Exit)):
			what = "exited " + r.Exit
		case r.GateFail:
			what = "failed its gate"
		default:
			continue
		}
		reasons = append(reasons, fmt.Sprintf("%s round %d (%s %s %s) %s", role, r.Round, r.Vendor, r.Model, r.Effort, what))
	}
	return strings.Join(reasons, "; ")
}

// readReport returns the role's report: the file at the report path, else the
// vendor's final result text (role.report-io). A report taken from the result
// is saved to the report path. file is the report's name in the run
// directory, empty when there is no report.
func (e *Engine) readReport(path, name, fallback string) (text, file string) {
	if b, err := clirun.ReadRegularFile(path); err == nil && strings.TrimSpace(string(b)) != "" {
		return string(b), name
	}
	if strings.TrimSpace(fallback) == "" {
		return "", ""
	}
	// A role can leave a FIFO or a symlink at the report path: it is no report
	// file, and the write must not block on it or follow it.
	f, err := clirun.OpenNoBlockWrite(path, 0o600)
	if err != nil {
		return fallback, ""
	}
	_, err = f.WriteString(fallback)
	if err == nil {
		err = f.Chmod(0o600)
	}
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return fallback, ""
	}
	return fallback, name
}

// pauseError pauses the slice on a failure the engine cannot go on from. The
// owner retries the state or stops the slice.
func (e *Engine) pauseError(r round, reason string) error {
	return e.pause(runrec.Pending{Kind: runrec.PendingError, State: r.state, Role: r.role, Part: r.part, Round: r.n, Reason: reason})
}

// stepStart records a role round as a ledger step under the orchestrator step
// ork owns, and returns its id. Recording is advisory: it returns "" when the
// call fails. Once the first finish step has ended the ledger run (the run is
// committed), a landing fix round records no steps: relay-run refuses them with
// run_ended, and the engine run record keeps the rounds (S153).
func (e *Engine) stepStart(ctx context.Context, rec runrec.Record, r round, entry runrec.LineupEntry) string {
	if rec.RelayRun == "" || rec.Commit != nil {
		return ""
	}
	role := rec.LedgerRoles[r.role]
	if role == "" {
		role = r.role
	} // records created before the contract snapshot
	// A part is a step under the lead's step (S61, *proposed*).
	parent := rec.OrchestratorStep
	if r.parent != "" {
		parent = r.parent
	}
	step, err := e.d.Slicer.RelayStep(ctx, e.wr, rec.Worktree, rec.RelayRun, slicercli.StepSpec{
		Role: role, Agent: entry.Vendor, Vendor: entry.Vendor, Model: entry.Model, Reasoning: entry.Effort,
		Parent: parent, Phase: "start", Task: r.task,
	})
	if err != nil {
		return ""
	}
	return step.ID
}

// stepEnd sets the phase of a ledger step when its round ends. verdict is
// "pass", "fail" or "": a gate round closes with its verdict.
func (e *Engine) stepEnd(ctx context.Context, rec runrec.Record, id, phase, verdict string) {
	if id == "" || rec.RelayRun == "" {
		return
	}
	e.d.Slicer.RelayStep(ctx, e.wr, rec.Worktree, rec.RelayRun, slicercli.StepSpec{Step: id, Phase: phase, Verdict: verdict})
}

// heartbeat refreshes a running ledger step. Recording is advisory.
// stop cancels in-flight writes and waits before the step may end.
func (e *Engine) heartbeat(ctx context.Context, rec runrec.Record, id string) func() {
	if id == "" {
		return func() {}
	}
	every := e.heartbeatEvery
	if every == 0 {
		every = heartbeatInterval
	}
	ctx, cancel := context.WithCancel(ctx)
	done := make(chan struct{})
	go func() {
		defer close(done)
		ticker := time.NewTicker(every)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				if ctx.Err() != nil {
					return
				}
				e.d.Slicer.RelayStep(ctx, e.wr, rec.Worktree, rec.RelayRun, slicercli.StepSpec{Step: id, Phase: "start"})
			}
		}
	}()
	return func() { cancel(); <-done }
}

// automaticShapeRetry copies the active context so ending a role cannot change
// the brief's pending context or another role record.
func automaticShapeRetry(p *runrec.Pending) *runrec.Pending {
	if p == nil || !p.AutomaticShapeRetry {
		return nil
	}
	copy := *p
	return &copy
}
