// SPDX-License-Identifier: GPL-3.0-or-later

// Package engine runs one slice through ork's state machine: setup,
// implement, checks, review, architect, gate, awaiting approval, commit and
// the finish step, with the slicer ledger and a run record (docs/design.md). It starts
// roles through the Runner interface and calls slicer and git through their
// CLIs, so it can be tested with no vendor and no real CLI.
package engine

import (
	"context"

	"github.com/squalor-xyz/ork/internal/runrec"
)

// Role names.
const (
	RoleImplementer = "implementer"
	// RoleLead is the lead of a split run (S61, *proposed*). It is the
	// implementer's slot in the state machine (same lineup chain, records, fix
	// rounds and finish step) and differs in its prompt; the ledger records it as
	// an implementer, because slicer's contract has no lead role.
	RoleLead = "lead"
	// RolePart is one part of a split run (S61, *proposed*). Parts run in the
	// slice worktree, change only their own files and run no slicer write.
	RolePart      = "part"
	RoleReviewer  = "reviewer"
	RoleArchitect = "architect"
	RoleGate      = "gate"
	RoleUI        = "ui"         // the UI pass, beside the reviewer on a slice that touches the UI
	RoleSpecCheck = "spec-check" // the batch readiness check before a wave (adj 164)
	// RoleSpecDraft is the read-only role that proposes a slice's spec sections
	// for the owner to approve (S179, scope.spec-drafting). It runs on the spec
	// check row, outside any run, and the contract has no ledger role for it.
	RoleSpecDraft = "spec-draft"
	// RoleHelp is the read-only role that answers the one question of a local
	// implementer or part round (S1921, adj 1630). The ledger records it as the
	// implementer, as the contract has no help role.
	RoleHelp = "help"
)

// LineupGateFix is the lineup key of the gate's chain after a fix round (adj
// 1052). It is no role and no ledger role, and it has no permission of its own:
// the gate's applies.
const LineupGateFix = "gate-fix"

// ExitClass is how a vendor adapter classifies a role process's exit
// (docs/design.md, Vendors).
type ExitClass string

const (
	ExitOK           ExitClass = "ok"
	ExitOutOfCredits ExitClass = "out_of_credits"
	ExitRateLimited  ExitClass = "rate_limited"
	ExitAuth         ExitClass = "auth"
	ExitError        ExitClass = "error"
	ExitConnection   ExitClass = "connection"
	ExitUnclassified ExitClass = "unclassified"
)

// Request is one role round for a Runner. It names no vendor mechanics: the
// adapter turns Vendor, Model and Effort, Allowlist or ReadOnly, and Resume
// into its own command line.
type Request struct {
	SpecProject  string    // active spec-check project, before an ork run exists
	SpecItems    []string  // items in this spec-check sitting
	RunID        string    // ork run identity for live local permission questions
	ProjectRoot  string    // main checkout, for spec-check path permissions
	ProgressFile string    // sole progress-note write exception for a local role
	ReadLog      string    // file the approval point appends the role's Read and Grep calls to (S371); empty for a cloud role
	OnContext    func(int) // current context input tokens, including cached input
	Role         string
	Part         string // the split part's id when Role is RolePart (S61, *proposed*)
	Round        int
	Vendor       string
	Model        string
	Effort       string
	Brief        string   // the whole prompt for the role
	TempDir      string   // the run's asset directory for this round; the UI renders directory is under it (S1074)
	TMPDir       string   // the role's process temp directory, the one its brief names; empty keeps TempDir for callers without a run
	RefsDir      string   // the run's read-only reference copies dir; empty when none is staged (adj 959)
	CitedPaths   []string // paths outside the worktree the slice cites, readable only; Claude vendors only (adj 1029)
	Worktree     string   // the role's working directory
	ReportPath   string   // where the role writes its final report
	Allowlist    []string // tools the role may use; empty when ReadOnly
	ReadOnly     bool     // run in the vendor's read-only mode
	HelpCommand  string   // project's help_command; only the spec check reads it
	Resume       string   // a session id to resume; empty starts a fresh session
	// ReviewerScripts are the project's reviewer_scripts (S1123, adj 1266). A
	// claude or claude-local reviewer or gate admits each one as python3 -I -B.
	ReviewerScripts []string
	// OnStart is called once, with the role process's group id, as soon as
	// the process runs. The engine records it so a restart can find the
	// process (engine.restart).
	OnStart func(pgid int)
	// OnEvent counts one vendor stream event without exposing vendor payloads.
	OnEvent func()
	// OnLive carries assistant text and token increments for this role attempt.
	OnLive func(Live)
	// OnOutput is called for each vendor event that carries model output (S2136,
	// adj 1417); nil is allowed. codex reports whole items, so the first output
	// it gives, and the output rate after it, are approximate.
	OnOutput func()
}

// Live is transient role output. Tokens is an increment, not a cumulative count.
type Live struct {
	UsageKnown    bool // a usage event arrived, including a reported zero
	TailTruncated bool // older text exceeded the memory cap
	Text          string
	Tokens        int
}

// Result is what a role round produced.
type Result struct {
	Reason          string // classified vendor failure message, when available
	Exit            ExitClass
	Session         string                 // the vendor session id, for a later resume
	Report          string                 // the final result text; the report file takes precedence
	Tokens          int                    // tokens used; the vendor's value at first, the round's own after stepUsage
	CostUSD         float64                // cost, when the vendor reports one; likewise
	SessionTokens   int                    // the vendor's session total, when Tokens is one (set by stepUsage, S380)
	SessionCostUSD  float64                // the vendor's session total, when CostUSD is one (set by stepUsage, S380)
	Denials         []runrec.DeniedCommand // permission denials, one per denied call
	ApprovalDenials int                    // denials from ork's approval point, included in Denials; not persisted
	// ExitTail is the redacted end of the vendor's stderr and streamed text for
	// a round that did not exit ok (S1218, *proposed*). It is not persisted in
	// run.json; only its exit log file is.
	ExitTail string
	// Events is the redacted, bounded raw vendor event stream of a codex-local
	// round, kept for the exit log of a round flagged as a no-output stall (S2137,
	// *proposed*). It is not persisted in run.json.
	Events string
	// Usage is the round's input, cached and output tokens, filled by a local
	// vendor (S2136, *proposed*). It is not persisted; the engine keeps the round's
	// share as RoleRecord.Local.
	Usage RoundUsage
	// ServedModel is the model id a local vendor's stream reported (S2140);
	// empty when it reported none. Not persisted here; the engine keeps it
	// in RoleRecord.Local.ServedModel.
	ServedModel string
	// HaikuRequests and HaikuLongRequests count a cloud haiku round's
	// message_start requests, and those over 100,000 prompt tokens (S2226,
	// *proposed*).
	HaikuRequests     int
	HaikuLongRequests int
}

// RoundUsage is a local round's token counts (S2136, *proposed*). Input counts
// every input token, cached ones included; Cached is the part of Input that the
// vendor served from its cache.
type RoundUsage struct {
	Input, Cached, Output int
}

// Runner runs one role round to its end. A non-nil error means the round did
// not run to an exit; the engine treats it as an exit of class error.
type Runner interface {
	Run(ctx context.Context, req Request) (Result, error)
}
