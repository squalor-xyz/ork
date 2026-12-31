// SPDX-License-Identifier: GPL-3.0-or-later

// Package runrec reads and writes ork's run records: one run.json per slice
// run under ~/.local/state/ork/runs/<run>/ (docs/state.md). Writes are atomic.
// The record also holds writes[], every slicer, adj and git write ork made
// for the run (state.writes). Field names beyond the example in
// docs/state.md are *proposed*.
package runrec

import (
	"slices"
	"time"

	"github.com/squalor-xyz/ork/internal/registry"
)

// Version is the run.json version this package writes and reads.
const Version = 1

// The slice states. paused and stopped are the two rests that need the owner;
// awaiting-approval is checkpoint 2.
const (
	StateSetup            = "setup"
	StateImplement        = "implement"
	StateChecks           = "checks"
	StateReview           = "review"
	StateArchitect        = "architect"
	StateGate             = "gate"
	StateAwaitingApproval = "awaiting-approval"
	StateCommit           = "commit" // the finish step is done; ork commits next
	StateFinish           = "finish" // approved; the implementer runs the finish step
	StateLand             = "land"   // after commit when stop_after is land or empty; merges, re-checks, pushes if set and cleans up (S119)
	StateCommitted        = "committed"
	StatePaused           = "paused"
	StateStopped          = "stopped"
	StateQueued           = "queued" // waits for a slot under the caps; not final
)

// IsFinal reports whether a run in this state is finished.
func IsFinal(state string) bool { return state == StateCommitted || state == StateStopped }

// LineupEntry is one vendor, model and effort for a role. The first entry of
// a role's list is the primary; the rest are its fallback chain (S06). Model is
// the model to run. When the matrix row asked for the newest model of a family
// (FAMILY@latest, S244, *proposed*), Requested holds that text and Model the
// model ork resolved; Requested is empty for a pinned model.
type LineupEntry struct {
	Vendor    string `json:"vendor"`
	Model     string `json:"model"`
	Effort    string `json:"effort"`
	Requested string `json:"requested,omitempty"`
}

// ModelLabel is the model text plans and lineups print for an entry (S245,
// *proposed*): "latest (resolves to MODEL)" when the entry asked for the newest
// model of a family, else the model name.
func ModelLabel(e LineupEntry) string {
	if e.Requested != "" {
		return "latest (resolves to " + e.Model + ")"
	}
	return e.Model
}

// SessionRestart is a fresh local session within the same role round.
type SessionRestart struct {
	At     time.Time `json:"at"`
	Tokens int       `json:"tokens"`
}

// RoleRecord is ork's record of one role round, possibly with fresh sessions.
type RoleRecord struct {
	StartTreeSHA256 string `json:"start_tree_sha256,omitempty"` // proposed: full tree content at read-only round start
	// StartTree is the git tree id of the worktree when an implementer fix round
	// started (S1421, adj 1015 engine.fix-round-overlay), and also at the start
	// of reviewer and gate rounds (S1436).
	StartTree string `json:"start_tree,omitempty"`

	Restarts   []SessionRestart `json:"restarts,omitempty"`
	TreeSHA256 string           `json:"tree_sha256,omitempty"` // proposed: tracked content and untracked names
	Role       string           `json:"role"`
	Round      int              `json:"round"`
	Vendor     string           `json:"vendor"`
	Model      string           `json:"model,omitempty"`
	Effort     string           `json:"effort,omitempty"`
	Session    string           `json:"session,omitempty"`
	PGID       int              `json:"pgid,omitempty"`
	Step       string           `json:"step,omitempty"`
	StartedAt  time.Time        `json:"started_at"`
	EndedAt    time.Time        `json:"ended_at,omitzero"`
	Exit       string           `json:"exit,omitempty"`
	// Reason is the one-line cause of an exit other than ok (S864, *proposed*).
	Reason string `json:"reason,omitempty"`
	// Tokens and CostUSD are this round's own usage. Where a vendor reports a
	// running total for a resumed session (Claude's cost, Codex's tokens), the
	// round holds the total minus the session's last total (S380, *proposed*).
	Tokens  int     `json:"tokens,omitempty"`
	CostUSD float64 `json:"cost_usd,omitempty"`
	// SessionTokens and SessionCostUSD are the vendor's reported session total
	// for Session, as the round ended (S380, *proposed*; adj usage.session-total-fields).
	// The next round of the same session subtracts them. Zero for a vendor whose
	// value is per step, and in a record written before S380.
	SessionTokens  int     `json:"session_tokens,omitempty"`
	SessionCostUSD float64 `json:"session_cost_usd,omitempty"`
	Report         string  `json:"report,omitempty"`
	// ExitLog names the redacted exit log of an implementer or part round
	// that did not exit ok, in the run directory (S1218, *proposed*).
	ExitLog string   `json:"exit_log,omitempty"`
	Denials []string `json:"denials,omitempty"`
	// DeniedCommands holds one entry per denial, in the same order as Denials.
	DeniedCommands []DeniedCommand `json:"denied_commands,omitempty"`

	// PromptTokens is the first context size of a claude-local round's first
	// session: the prompt it started with (S1240, *proposed*). A restart does not
	// change it; a cloud round leaves it zero.
	PromptTokens int `json:"prompt_tokens,omitempty"`

	// ContextTokens is the input-token total of a codex-local round's last
	// turn.completed event (S1634, *proposed*; adj 1094). Other rounds leave it
	// zero.
	ContextTokens int `json:"context_tokens,omitempty"`

	// HaikuRequests and HaikuLongRequests count a cloud haiku round's
	// message_start requests, and those over 100,000 prompt tokens (S2226,
	// *proposed*). Other rounds leave them zero.
	HaikuRequests     int `json:"haiku_requests,omitempty"`
	HaikuLongRequests int `json:"haiku_long_requests,omitempty"`

	// Local is what a local round measured (S2136, *proposed*). A cloud round
	// leaves it nil.
	Local *LocalMetrics `json:"local,omitempty"`

	// ShapeRetry keeps the automatic retry context with its role, including
	// when a concurrent sibling owns Pending (S275, proposed).
	ShapeRetry *Pending `json:"shape_retry,omitempty"`
	// ShapeAccepted is true when the owner kept this report as it is with
	// ork retry --accept-shape (S298, *proposed*): its owner findings without
	// options stay plain findings.
	ShapeAccepted bool `json:"shape_accepted,omitempty"`
	// Part is the id of the split part this round ran (S61, *proposed*); empty
	// for every other round, the lead's included.
	Part string `json:"part,omitempty"`
	// GateFail: S1530 (adj 1058): the gate that judged this implementer round's
	// diff gave FAIL. Only an implementer record carries it.
	GateFail bool `json:"gate_fail,omitempty"`
	// VerdictFail: S1590 (adj 1065): this gate round gave FAIL. Only a gate
	// record carries it.
	VerdictFail bool `json:"verdict_fail,omitempty"`
}

// Part is one part of a split run's plan: the lead's parts list (S61,
// *proposed*). A part changes only its Files, in the slice worktree, and runs
// only its own Tests.
type Part struct {
	ID       string   `json:"id"`
	Files    []string `json:"files"`
	Tests    []string `json:"tests"`
	Done     bool     `json:"done,omitempty"`     // the part's round ended clean and its own check passed
	Attempts int      `json:"attempts,omitempty"` // rounds the part has run
	// HandBack is the findings the lead handed back to this part in a fix round
	// (S61, owner decision, adj 385); the part is not done until it has acted on
	// them. Empty once it has.
	HandBack string `json:"hand_back,omitempty"`
}

// LocalMetrics is one local round's measurements (S2136, *proposed*). The token
// counts are the round's own share; a resumed codex session's earlier rounds are
// taken out.
type LocalMetrics struct {
	// InputTokens counts every input token, cached ones included (S2136, *proposed*).
	InputTokens int `json:"input_tokens,omitempty"`
	// CachedTokens is the part of InputTokens the vendor served from its cache (S2136, *proposed*).
	CachedTokens int `json:"cached_tokens,omitempty"`
	// OutputTokens is the round's output tokens (S2136, *proposed*).
	OutputTokens int `json:"output_tokens,omitempty"`
	// FirstEventMS is the time from the round's start to its first model output,
	// in milliseconds; 0 when the round had none (S2136, *proposed*).
	FirstEventMS int `json:"first_event_ms,omitempty"`
	// OutputTokPerSec is the output tokens over the time from the first model
	// output to the round's end; 0 when either is missing (S2136, *proposed*).
	OutputTokPerSec float64 `json:"output_tok_per_sec,omitempty"`
	// LocalRoles is how many local vendor processes were running when the round
	// started, this one included (S2136, *proposed*).
	LocalRoles int `json:"local_roles,omitempty"`
	// ServedModel is the model id the server reported beside the row model (S2140).
	ServedModel string `json:"served_model,omitempty"`
}

// Running reports whether the role was started and has no end recorded.
func (r RoleRecord) Running() bool { return r.EndedAt.IsZero() }

// DeniedCommand is one tool call the vendor refused. Command is the Bash
// command, or the file path of a file tool, capped at 200 characters
// (claude.Denial.Detail). It can hold secrets (docs/state.md). Reason is the
// approval hook's deny reason for the call, empty when the vendor refused it
// alone (S1731).
type DeniedCommand struct {
	Tool    string `json:"tool"`
	Command string `json:"command,omitempty"`
	Reason  string `json:"reason,omitempty"`
}

// Text is the line status and the TUI show for a denial: "Tool: command", or
// the bare tool name when the call had no detail.
func (d DeniedCommand) Text() string {
	if d.Command == "" {
		return d.Tool
	}
	return d.Tool + ": " + d.Command
}

// CheckRecord is one run of the project's checks.
type CheckRecord struct {
	// Slice rows are proposed (S317); NotRun rows are orchestrator-owned.
	Slice         bool   `json:"slice,omitempty"`
	NotRun        string `json:"not_run,omitempty"`
	Exit          int    `json:"exit,omitempty"`
	ProductSHA256 string `json:"product_sha256,omitempty"`
	LogSHA256     string `json:"log_sha256,omitempty"`
	Round         int    `json:"round"`
	Command       string `json:"command"`
	OK            bool   `json:"ok"`
	Seconds       int    `json:"seconds"`
	Log           string `json:"log,omitempty"`
	// Deferred holds the slicer check problems on other items that did not
	// make this round red: the branch was behind its base, and the landing
	// merge decides them (S279, adj 178).
	Deferred []string `json:"deferred,omitempty"`
	// Attempts is 2 when the project command failed and was run again once
	// (S239), or when a red landing slice row was run again (S1734). It is
	// absent for a round whose first run passed.
	Attempts int `json:"attempts,omitempty"`
	// Flaky is true when the first run failed and the second passed (a project
	// command or a landing slice row, S1734), or when both failed and every
	// failing test passed when run alone (S701).
	Flaky bool `json:"flaky,omitempty"`
	// FlakyTests names the tests that failed in both project runs and passed
	// when run alone (S701). Flaky is true then too.
	FlakyTests []string `json:"flaky_tests,omitempty"`
	// BaseRedProblems holds the landing re-check's slicer check problems that
	// slicer check also reports on the merged base commit (S910): the base was red before the slice.
	BaseRedProblems []string `json:"base_red_problems,omitempty"`
	// BaseRedCommit is the base commit that check ran on (S910).
	BaseRedCommit string `json:"base_red_commit,omitempty"`
	// BaseRed names each test, as NAME in PKG, that stayed red after the S701
	// alone run, has its test file outside the slice Files list, and failed when
	// run alone on the merge base BaseCommit too. BaseLog is that base run's log,
	// set whenever a base run happened, red or green (S865, adj 878).
	BaseRed    []string `json:"base_red,omitempty"`
	BaseCommit string   `json:"base_commit,omitempty"`
	BaseLog    string   `json:"base_log,omitempty"`
	// TreeSHA256 is the tree key the project command ran on, set only when it
	// ran at the worktree root (S1555).
	TreeSHA256 string `json:"tree_sha256,omitempty"`
	// ReusedLog is the log of the green check a slice row reused instead of
	// running (S1555).
	ReusedLog string `json:"reused_log,omitempty"`
}

// Approval is an owner approval.
type Approval struct {
	What string    `json:"what"`
	At   time.Time `json:"at"`
}

// OwnerQuestion is the structured form of an Owner needed block.
type OwnerQuestion struct {
	Title string `json:"title"`
	// Detail is the whole tool input of a permission question (S370). The
	// title carries a short preview only. It is empty for other questions.
	Detail    string   `json:"detail,omitempty"`
	Options   []Option `json:"options"`
	Recommend int      `json:"recommend"` // one-based option number
	Reason    string   `json:"reason"`
	// Routine is the role's mark that the question is routine (S1899). ork may
	// answer a marked question that recommends a keep option, when the project
	// has the auto-answer setting on.
	Routine bool `json:"routine,omitempty"`
}

// AnsweredByOrk is the AnsweredBy value of an answer ork gave itself under the
// project's auto-answer setting (S1899). An empty AnsweredBy is the owner's.
const AnsweredByOrk = "ork"

// Option is one answer the owner can pick. Change says picking it asks for a
// change in the slice, so an owner finding answered with it starts a fix round
// (S1881, adj 1169).
type Option struct {
	Label   string `json:"label"`
	Summary string `json:"summary"`
	Change  bool   `json:"change,omitempty"`
}

// Question is an owner question taken from a role report, and its answer.
type Question struct {
	Ask        *OwnerQuestion `json:"ask,omitempty"`
	Key        string         `json:"key,omitempty"`
	Role       string         `json:"role"`
	Round      int            `json:"round"`
	Text       string         `json:"text"`
	At         time.Time      `json:"at"`
	Answer     string         `json:"answer,omitempty"`
	AnsweredAt time.Time      `json:"answered_at,omitzero"`
	// AnsweredBy is AnsweredByOrk for an answer ork gave (S1899); empty is the owner.
	AnsweredBy string `json:"answered_by,omitempty"`
	// ReadPaths are the paths the owner granted read-only access to with this
	// answer (adj 1274, roles.answer-read-grant). They last for the rest of the run.
	ReadPaths []string `json:"read_paths,omitempty"`
}

// Commit is the commit ork made on the slice branch.
type Commit struct {
	SHA   string    `json:"sha"`
	Title string    `json:"title"`
	At    time.Time `json:"at"`
}

// Pending kinds: why a slice is paused.
const (
	PendingRounds      = "rounds"      // red rounds need the owner's grant
	PendingBudget      = "budget"      // a run limit reached before the next role round
	PendingQuestion    = "question"    // a report's Owner needed section
	PendingShape       = "shape"       // a report failed the shape checks
	PendingLost        = "lost"        // the role's process is gone (engine.restart)
	PendingInterrupted = "interrupted" // ork stopped between roles
	PendingError       = "error"       // a tool call failed and the engine cannot go on
)

// Pending says why a slice is paused and what resumes it. State is the state
// to re-enter; Role and Round name the role to run again.
type Pending struct {
	LedgerQuestion string         `json:"ledger_question,omitempty"`
	Ask            *OwnerQuestion `json:"ask,omitempty"`
	Key            string         `json:"key,omitempty"`
	// AdjID is the adj record of the answer filed for this question (S568,
	// adj 592). It is zero when nothing was filed.
	AdjID    int    `json:"adj_id,omitempty"`
	Kind     string `json:"kind"`
	State    string `json:"state"`
	Role     string `json:"role,omitempty"`
	Round    int    `json:"round,omitempty"`
	Reason   string `json:"reason"`
	Question string `json:"question,omitempty"`
	Part     string `json:"part,omitempty"` // the split part the pause belongs to (S61, *proposed*)
	Answer   string `json:"answer,omitempty"`
	// Note is the owner's text sent with a retry. It goes to the rerun's brief
	// and leaves the record when the round ends (S256, *proposed*).
	Note string `json:"note,omitempty"`
	// Retry is the context of a retry that waits for this question: the first
	// pause (shape, lost, budget or error) of another role, kept while the
	// sibling's queued question is asked first (S159, *proposed*).
	Retry *Pending `json:"retry,omitempty"`

	// AutomaticShapeRetry marks the one automatic shape retry in progress
	// (S275, proposed). An owner pause clears it.
	AutomaticShapeRetry bool `json:"automatic_shape_retry,omitempty"`
	// Asked is true on a shape pause or retry whose refused report also asked
	// the owner: the retry brief then says to keep the question (S287,
	// *proposed*; adj 277).
	Asked bool `json:"asked,omitempty"`

	// The next four fields serve a report-shape pause (S298, *proposed*).
	// ShapePauses counts the consecutive shape pauses of this role and round,
	// the one that has just paused included; the automatic retry has not paused
	// yet and carries 0. At ShapePauseCap a plain retry is refused.
	ShapePauses int `json:"shape_pauses,omitempty"`
	// ShapeError is the plain shape error, without the way past that a capped
	// pause adds to Reason. The retry brief uses it.
	ShapeError string `json:"shape_error,omitempty"`
	// ShapeFinding holds the lines of the findings that failed the check, cut
	// to MaxShapeFindingBytes, for the retry brief.
	ShapeFinding string `json:"shape_finding,omitempty"`
	// AcceptShape is set by ork retry --accept-shape: the round keeps the
	// refused report's owner findings that have no options and runs no role.
	AcceptShape bool `json:"accept_shape,omitempty"`
}

// ShapePauseCap is the number of consecutive shape pauses of one role and
// round after which a plain retry is refused (S298, owner decision 2026-11-05).
const ShapePauseCap = 2

// MaxShapeFindingBytes cuts the finding text kept on a shape pause.
const MaxShapeFindingBytes = 2048

// Resume methods: the owner action a waiting resume carries (S274, *proposed*;
// adj 177).
const (
	ResumeAnswer = "answer"
	ResumeRetry  = "retry"
)

// ResumeRequest is an answer or retry of a paused run that waits for a slot
// under the project cap or the global cap (S274, *proposed*; adj 177). The
// run stays paused and holds no slot. A freed slot starts it ahead of queued
// runs, oldest At first. It lives in the record so a daemon restart keeps it.
type ResumeRequest struct {
	Implementer []LineupEntry `json:"implementer,omitempty"`
	Method      string        `json:"method"` // ResumeAnswer or ResumeRetry
	Text        string        `json:"text,omitempty"`
	Rounds      int           `json:"rounds,omitempty"`
	// AcceptShape and Again are the flags of ork retry at a capped shape pause
	// (S298, *proposed*).
	AcceptShape bool `json:"accept_shape,omitempty"`
	Again       bool `json:"again,omitempty"`
	// Allow is ork retry --allow (S346, *proposed*; adj 479): patterns for the
	// run's implementer, stored in Record.Grants when the retry starts.
	Allow []string `json:"allow,omitempty"`
	// RestartChain is ork retry --restart-chain (adj 706): the retry restarts the
	// role's vendor chain at its first row.
	RestartChain bool `json:"restart_chain,omitempty"`
	// MergeMain is ork retry --merge-main (adj 738, retry.merge-main): the retry
	// fast-forwards the run's branch to the base branch before the checks run.
	MergeMain bool   `json:"merge_main,omitempty"`
	Adj       bool   `json:"adj,omitempty"`
	By        string `json:"by,omitempty"`
	// Read are the owner's read-only path grants of an answer (adj 1274); the
	// resumed answer records them as the question's read_paths.
	Read []string  `json:"read,omitempty"`
	At   time.Time `json:"at"`
}

// Feedback names the file that holds what the next implementer round must
// fix: failing check output, reviewer or architect findings, a gate FAIL
// report, or the owner's note from the approval card. The file is in the run
// directory.
type Feedback struct {
	Kind string `json:"kind"` // "checks", "findings", "architect", "fail", "owner" or "land"
	File string `json:"file"`
}

// Human check states on the approval card. A check starts open (empty).
const (
	CheckTicked = "ticked" // the owner did the check
	CheckLater  = "later"  // the owner marked it to do later
)

// HumanCheck is one [HUMAN CHECK] item of the slice, with the owner's mark.
type HumanCheck struct {
	Text  string `json:"text"`
	State string `json:"state,omitempty"` // "", CheckTicked or CheckLater
}

// Resolved reports whether the owner ticked the check or marked it later.
func (c HumanCheck) Resolved() bool { return c.State == CheckTicked || c.State == CheckLater }

// ApprovalCard is what the owner needs to approve a slice on one screen
// (S118, *proposed*): the gate verdict, its test counts, the diff stat and the
// slice's human checks. The engine builds it when the gate passes. Owner
// findings are in Record.Findings.
type ApprovalCard struct {
	RelianceOnRound bool `json:"reliance_on_round,omitempty"`
	// S1552: ork passed the gate of a clean first round in code, with no model
	// call.
	GateInCode  bool         `json:"gate_in_code,omitempty"`
	Deviations  []string     `json:"deviations,omitempty"`
	Round       int          `json:"round"`
	Verdict     string       `json:"verdict"`
	Passed      int          `json:"passed"`
	Failed      int          `json:"failed"`
	DiffStat    string       `json:"diff_stat,omitempty"` // git diff --stat against HEAD
	Untracked   []string     `json:"untracked,omitempty"` // new files the diff stat does not count
	HumanChecks []HumanCheck `json:"human_checks,omitempty"`
	ChecksError string       `json:"checks_error,omitempty"` // why the slice's human checks could not be read

	// The UI pass's renders (S121, *proposed*; adj 165): the changed views as
	// plain text files, listed by name and size. UIRound is the round of the UI pass they come from, or 0
	// when no UI pass ran for the slice. RendersDropped counts files the card
	// did not keep. RendersError says why the renders directory or a render
	// file could not be read (S147); it is empty when all could be read or
	// there was nothing to read.
	UIRound        int      `json:"ui_round,omitempty"`
	Renders        []Render `json:"renders,omitempty"`
	RendersDropped int      `json:"renders_dropped,omitempty"`
	RendersError   string   `json:"renders_error,omitempty"`

	// Unrendered lists the output strings the diff adds to internal/cli source
	// that no UI-pass render shows (S1831, *proposed*). It is advisory.
	Unrendered []string `json:"unrendered,omitempty"`
}

// Render is one view the UI pass wrote as a text file, for example
// "launch-80x24.txt": its name and the size in bytes of its plain text. The
// text stays in the file and is read on demand (the daemon's run.render), so
// no record or snapshot carries it. ork does not make renders.
type Render struct {
	Name string `json:"name"`
	Size int    `json:"size"`
}

// OwnerFix is a fix the owner asked for from the approval card, with the note
// that went to the fix round.
type OwnerFix struct {
	Round int       `json:"round"` // the implementer round that acts on the note
	Note  string    `json:"note"`
	At    time.Time `json:"at"`
}

// Write is one change ork made through a tool's CLI, or to git's info/exclude
// (state.writes). Retry is 0 for the first attempt and omitted; a locked
// attempt is retried with backoff and each retry is its own entry.
type Write struct {
	At    time.Time `json:"at"`
	Tool  string    `json:"tool"` // "slicer", "adj" or "git"
	Root  string    `json:"root"`
	Argv  []string  `json:"argv"`
	Exit  int       `json:"exit"`
	Code  string    `json:"code,omitempty"`  // the tool's error code, for example "locked"
	Error string    `json:"error,omitempty"` // a failure that is not an exit, for example a timeout
	Retry int       `json:"retry,omitempty"`
	MS    int64     `json:"ms"`
}

// Stop points are per-run inputs; an empty value preserves landing.
const (
	StopAfterLand   = "land"
	StopAfterCommit = "commit"
)

// MaxToolFeedback is the most tool feedback entries a run keeps (relay v12,
// adj 325 relay.tool-feedback).
const MaxToolFeedback = 3

// ToolFeedback is one advisory tool feedback entry that a role ended its
// report with (adj 325). It is not a finding. ork stages each entry in the
// feedback inbox (S2098, *proposed*; adj 1315): Key is its stable filing
// identity and Staged says it is in the inbox. An accepted entry is published
// and Filed holds the id of the item the key was already published as, when a
// later stage finds it published (the inbox keeps the id of an accept), FiledAt
// the time. FileError says why
// staging or publishing failed. An entry that adj already holds is Asked: the
// adj record id (S388, *proposed*; adj 415, 416).
type ToolFeedback struct {
	Role      string    `json:"role"`
	Tool      string    `json:"tool"`
	Kind      string    `json:"kind"` // friction, feature or deterministic-check
	Proposal  string    `json:"proposal"`
	Evidence  string    `json:"evidence"`
	Key       string    `json:"key,omitempty"`
	Staged    bool      `json:"staged,omitempty"` // in the feedback inbox (S2098, *proposed*)
	Filed     string    `json:"filed,omitempty"`
	FiledAt   time.Time `json:"filed_at,omitzero"`
	FileError string    `json:"file_error,omitempty"`
	Asked     int       `json:"asked,omitempty"`
	Near      []string  `json:"near,omitempty"` // possible duplicate item ids (adj 493)
}

// AddToolFeedback appends entries in the order given and keeps the first
// MaxToolFeedback of them in all. An entry whose key the record already holds
// is skipped and does not count against the limit; an entry without a key is
// never a repeat. It returns the entries it added, in order.
func (r *Record) AddToolFeedback(entries []ToolFeedback) []ToolFeedback {
	var added []ToolFeedback
	for _, f := range entries {
		if len(r.ToolFeedback) >= MaxToolFeedback {
			break
		}
		if f.Key != "" && slices.ContainsFunc(r.ToolFeedback, func(h ToolFeedback) bool { return h.Key == f.Key }) {
			continue
		}
		r.ToolFeedback = append(r.ToolFeedback, f)
		added = append(added, f)
	}
	return added
}

// FrictionEvent is one relay friction event of the run, kept so that
// `ork stats --friction` can count it and the minutes it cost (S727,
// *proposed*; adj 772). Kind is one of the engine's friction kinds. A pause-type
// event is recorded when the pause or hold starts with Open set and 0 Seconds;
// Seconds is filled, and Open cleared, when the run leaves that state
// (close-on-resume, owner decision 2026-11-30). An open event keeps 0 seconds.
type FrictionEvent struct {
	Kind    string    `json:"kind"`
	At      time.Time `json:"at"`
	Seconds int       `json:"seconds,omitempty"`
	Open    bool      `json:"open,omitempty"`
}

// The friction kinds that a pause starts. The store closes their open events
// when the run is no longer paused. The rebuild wait is closed by the daemon
// that resumes the run (FrictionRebuildWait).
const (
	FrictionMergeConflict = "merge-conflict"
	FrictionStrayTracking = "stray-tracking"
	FrictionRebuildWait   = "rebuild-wait"
)

// AddFriction appends a closed event that cost seconds.
func (r *Record) AddFriction(kind string, at time.Time, seconds int) {
	r.Friction = append(r.Friction, FrictionEvent{Kind: kind, At: at, Seconds: max(seconds, 0)})
}

// OpenFriction appends an event that is still going on.
func (r *Record) OpenFriction(kind string, at time.Time) {
	r.Friction = append(r.Friction, FrictionEvent{Kind: kind, At: at, Open: true})
}

// CloseFriction closes every open event of one kind at now and returns how
// many it closed. An event that began after now closes at 0 seconds.
func (r *Record) CloseFriction(kind string, now time.Time) int {
	n := 0
	for i := range r.Friction {
		if f := &r.Friction[i]; f.Open && f.Kind == kind {
			f.Open = false
			f.Seconds = max(int(now.Sub(f.At).Seconds()), 0)
			n++
		}
	}
	return n
}

// ReportedTests is one counted "Tests: N passed, M failed" line of a role's
// report, with the role and round that reported it (S1858).
type ReportedTests struct {
	Role   string `json:"role"`
	Round  int    `json:"round"`
	Passed int    `json:"passed"`
	Failed int    `json:"failed"`
}

// Record is the content of run.json.
type Record struct {
	RefutedClaim     string                   `json:"refuted_claim,omitempty"`
	Friction         []FrictionEvent          `json:"friction,omitempty"`       // relay friction events (S727, *proposed*; adj 772)
	RebuildResume    bool                     `json:"rebuild_resume,omitempty"` // held role start to retry once after an auto-rebuild (adj 467)
	RoundLimit       int                      `json:"round_limit,omitempty"`    // proposed: durable owner grant
	ChainFrom        int                      `json:"chain_from,omitempty"`     // proposed (S255): index into Roles; the vendor chain walks the records from here
	GateFrom         int                      `json:"gate_from,omitempty"`      // index into Roles from which gate FAILs count toward escalation (S1542, adj 1074)
	StopAfter        string                   `json:"stop_after,omitempty"`
	Version          int                      `json:"version"`
	ID               string                   `json:"id"`
	Wave             string                   `json:"wave,omitempty"`
	WaveName         string                   `json:"wave_name,omitempty"` // proposed (S215): the saved wave's name, a label and not an id
	After            []string                 `json:"after,omitempty"`     // proposed (S342, adj 477): items of the same wave whose runs must land before this queued run starts
	Split            bool                     `json:"split,omitempty"`     // a lead and parts implement the slice in one worktree (S61, *proposed*)
	Parts            []Part                   `json:"parts,omitempty"`     // the lead's parts list, once the lead round has returned it (S61, *proposed*)
	Decisions        string                   `json:"decisions,omitempty"` // the owner's spec check answers, for every brief (S116)
	Project          string                   `json:"project"`
	Item             string                   `json:"item"`
	Parent           string                   `json:"parent,omitempty"`             // the slice this sliver was carved from (S62)
	Chain            string                   `json:"chain,omitempty"`              // links the slivers of one `ork run PARENT --slivers` (S62); empty for a lone sliver
	SliverIndex      int                      `json:"sliver_index,omitempty"`       // one-based position in the chain
	SliverCount      int                      `json:"sliver_count,omitempty"`       // slivers in the chain
	ReviewEachSliver bool                     `json:"review_each_sliver,omitempty"` // --review-each-sliver: each sliver runs its own review and gate (adj 1066); false is the batched default (adj 1064)
	Worktree         string                   `json:"worktree"`
	Branch           string                   `json:"branch"`
	RelayRun         string                   `json:"relay_run,omitempty"`
	OrchestratorStep string                   `json:"orchestrator_step,omitempty"`
	GateCriteria     []string                 `json:"gate_criteria,omitempty"`
	LedgerRoles      map[string]string        `json:"ledger_roles,omitempty"`
	Contract         int                      `json:"contract"`
	State            string                   `json:"state"`
	Notified         []string                 `json:"notified,omitempty"` // S311: occurrence keys claimed before notification delivery
	Round            int                      `json:"round"`
	Fails            int                      `json:"fails,omitempty"`
	LandFixes        int                      `json:"land_fixes,omitempty"`      // fix rounds that a blocked landing has had (S119)
	LandedAt         time.Time                `json:"landed_at,omitzero"`        // when ork landed the slice on the base branch (S119)
	RecheckSlice     bool                     `json:"recheck_slice,omitempty"`   // proposed (S545, adj checks.red-evidence-retry): ork retry set it; the next slice check reruns a red batch of unchanged product, then clears it
	LandRecheck      bool                     `json:"land_recheck,omitempty"`    // the base branch is merged into the slice branch and no green re-check has followed (S119)
	LandUpstream     string                   `json:"land_upstream,omitempty"`   // the upstream ref (for example origin/main) that a landed slice merges and pushes again after a rejected push (S1989)
	KeptInsertions   []string                 `json:"kept_insertions,omitempty"` // files the landing merge resolved by keeping both insertions, branch first (S716, adj 853)
	CleanedAt        time.Time                `json:"cleaned_at,omitzero"`       // when the worktree and branch were removed (S95)
	CleanedReason    string                   `json:"cleaned_reason,omitempty"`  // why the daemon marked a run cleaned that ork did not clean up: its branch is gone and not merged (S263)
	Reason           string                   `json:"reason,omitempty"`
	Pending          *Pending                 `json:"pending,omitempty"`
	Resume           *ResumeRequest           `json:"resume,omitempty"`           // an answer or retry that waits for a slot (S274, proposed)
	Grants           []string                 `json:"grants,omitempty"`           // tool patterns the owner granted this run's implementer with ork retry --allow, deduplicated, in order (S346, proposed; adj 479)
	QueuedQuestions  []Pending                `json:"queued_questions,omitempty"` // sibling owner questions (S135, proposed)
	Feedback         *Feedback                `json:"feedback,omitempty"`
	Lineup           map[string][]LineupEntry `json:"lineup,omitempty"`
	Roles            []RoleRecord             `json:"roles"`
	Checks           []CheckRecord            `json:"checks"`
	Budgets          registry.Budgets         `json:"budgets,omitzero"`
	Approvals        []Approval               `json:"approvals"`
	Questions        []Question               `json:"questions"`
	Findings         []Finding                `json:"findings,omitempty"`
	ToolFeedback     []ToolFeedback           `json:"tool_feedback,omitempty"`  // advisory, at most MaxToolFeedback, in report order (relay v12, adj 325)
	FilingWarning    string                   `json:"filing_warning,omitempty"` // the last publish warning of the run (S2100)
	EarlierTests     *ReportedTests           `json:"earlier_tests,omitempty"`  // the latest Tests counts a role reported, kept for later rounds' briefs (S1858, Jon 2026-12-12)
	FilesResynced    string                   `json:"files_resynced,omitempty"` // SHA-256 of the trimmed Files body ork last copied from main into the worktree's slice (S1816, adj 1216)
	Card             *ApprovalCard            `json:"card,omitempty"`
	Fixes            []OwnerFix               `json:"fixes,omitempty"`
	Writes           []Write                  `json:"writes"`
	Commit           *Commit                  `json:"commit"`
	DismissedAt      time.Time                `json:"dismissed_at,omitzero"`
	StoppedFrom      string                   `json:"stopped_from,omitempty"` // the state a stop left, for a paused run its pending state (S296, proposed)
	LocalTrial       string                   `json:"local_trial,omitempty"`  // S2211: trial size this run was planned under (adj 1458)
	CreatedAt        time.Time                `json:"created_at"`
	WaitStartedAt    time.Time                `json:"wait_started_at,omitzero"` // entry into awaiting-approval or paused (S138)
	UpdatedAt        time.Time                `json:"updated_at"`
}

// Cleaned reports whether the run has no worktree or branch left to clean up
// (S95). The cleanup key sets CleanedAt, also for a run that was landed with
// `slicer land`, which leaves LandedAt zero. A run that ork landed is cleaned
// when its own cleanup left no reason behind.
func (r Record) Cleaned() bool {
	return !r.CleanedAt.IsZero() || (!r.LandedAt.IsZero() && r.State == StateCommitted && r.Reason == "")
}

// MarkCleaned sets the cleanup time and drops the reason a landed run kept for
// a failed cleanup.
func MarkCleaned(r *Record, at time.Time) { MarkCleanedWith(r, at, "") }

// MarkCleanedWith is MarkCleaned that also records why the run counts as
// cleaned although ork did not clean it up (S263). An empty reason keeps the
// one already recorded.
func MarkCleanedWith(r *Record, at time.Time, reason string) {
	r.CleanedAt = at
	if reason != "" {
		r.CleanedReason = reason
	}
	if !r.LandedAt.IsZero() && r.State == StateCommitted {
		r.Reason = ""
	}
}

// Finding kinds that ork keeps in the record (adj 163, review.finding-kinds).
// A fix finding goes to the fix round and is not kept.
const (
	FindingOwner = "owner" // an owner question that does not block
	FindingLater = "later" // later work offered to the owner as a new slice
)

// FindingScores is a role's proposed slicer ranking, with each value from 1 to 3.
type FindingScores struct {
	Importance int `json:"importance"`
	Urgency    int `json:"urgency"`
	Effort     int `json:"effort"`
}

// Finding is a review finding that is not a fix. An owner finding holds its
// structured question in Ask; a later finding waits for the owner to file it
// as a slice, and Filed holds the new slice's id once ork has. LedgerQuestion
// is the id of the finding's question in the relay ledger, asked without
// --blocker (S223, proposed); it is empty when the ask was not made or failed.
// FixRound is the round an owner finding's change answer started (S1881); it is
// 0 while no fix round has taken the answer.
type Finding struct {
	Scores         *FindingScores `json:"scores,omitempty"`
	Answer         string         `json:"answer,omitempty"`
	AnsweredAt     time.Time      `json:"answered_at,omitzero"`
	AnsweredBy     string         `json:"answered_by,omitempty"` // AnsweredByOrk for an answer ork gave (S1899)
	Kind           string         `json:"kind"`
	Role           string         `json:"role"`
	Round          int            `json:"round"`
	Title          string         `json:"title"`
	Text           string         `json:"text"`
	Ask            *OwnerQuestion `json:"ask,omitempty"`
	Key            string         `json:"key,omitempty"`
	LedgerQuestion string         `json:"ledger_question,omitempty"`
	FixRound       int            `json:"fix_round,omitempty"`
	At             time.Time      `json:"at"`
	Filed          string         `json:"filed,omitempty"`
	FiledAt        time.Time      `json:"filed_at,omitzero"`
}

// AutomaticShapeRetry returns an active automatic retry, including one whose
// concurrent sibling consumed the single pending slot (S275, proposed).
// Only the latest entry of each role can have a retry still in progress.
func (r Record) AutomaticShapeRetry() *Pending {
	if p := r.Pending; p != nil && p.AutomaticShapeRetry && p.State == r.State {
		copy := *p
		return &copy
	}
	seen := map[string]bool{}
	for i := len(r.Roles) - 1; i >= 0; i-- {
		role := r.Roles[i]
		if seen[role.Role] {
			continue
		}
		seen[role.Role] = true
		if p := role.ShapeRetry; p != nil && p.AutomaticShapeRetry && p.State == r.State {
			copy := *p
			return &copy
		}
	}
	return nil
}
