// SPDX-License-Identifier: GPL-3.0-or-later

package daemon

import (
	"encoding/json"
	"strings"
	"time"

	"github.com/squalor-xyz/ork/internal/adjcli"
	"github.com/squalor-xyz/ork/internal/engine"
	"github.com/squalor-xyz/ork/internal/ipc"
	"github.com/squalor-xyz/ork/internal/registry"
	"github.com/squalor-xyz/ork/internal/slicercli"
	"github.com/squalor-xyz/ork/internal/source"
)

// The methods a client can call.
const (
	MethodRelayAnswer    = "relay.answer"    // proposed (S112)
	MethodAdjAnswer      = "adj.answer"      // proposed; params AdjAnswerParams, result AdjAnswerResult
	MethodAdjAsk         = "adj.ask"         // proposed; params AdjAskParams, result AdjAskResult
	MethodTrackingCommit = "tracking.commit" // proposed (S405); params TrackingCommitParams, result TrackingCommitResult
	MethodProjectWake    = "project.wake"    // proposed (S803); params WakeParams, result WakeResult
	MethodProjectRefile  = "project.refile"  // S1821 (adj 1158); params RefileParams, result RefileResult
	MethodWaveStart      = "wave.start"      // params WaveStartParams (run.launch-wire), proposed result shape WaveResult
	MethodWaveStop       = "wave.stop"       // proposed wire; params WaveAction, result WaveResult
	MethodWaveApprove    = "wave.approve"    // proposed wire (S222); params WaveAction, result WaveApproveResult
	MethodWaveSuggest    = "wave.suggest"    // proposed wire; params WaveSuggestParams, result slicercli.ParallelPlan
	MethodWaveOverlap    = "wave.overlap"    // proposed wire; params WaveOverlapParams, result slicercli.Overlap
	MethodWaveDefine     = "wave.define"     // proposed wire (S215); params WaveDefineParams, result SavedWave
	MethodWaveList       = "wave.list"       // proposed wire (S215); params WaveListParams, result WaveListResult
	MethodWaveRm         = "wave.rm"         // proposed wire (S215); params WaveRmParams, result SavedWave (the one removed)
	MethodRolesMatrix    = "roles.matrix"    // proposed (S168); params RolesMatrixParams, result RolesMatrixResult
	MethodMatrixApply    = "matrix.apply"    // proposed (S250); params MatrixApplyParams, result MatrixApplyResult
	MethodMatrixEdit     = "matrix.edit"     // proposed (S173); params MatrixEditParams, result MatrixEditResult
	MethodMatrixCopy     = "matrix.copy"     // proposed (S261); params MatrixCopyParams, result MatrixCopyResult
	MethodMatrixSetPin   = "matrix.set-pin"  // S2210 (adj 1455, adj 1457); params MatrixSetPinParams, result MatrixSetPinResult
	MethodMatrixResync   = "matrix.resync"   // S2210 (adj 1457); params MatrixResyncParams, result MatrixResyncResult
	MethodDaemonInfo     = "daemon.info"     // no params, result DaemonInfoResult
	MethodDaemonStop     = "daemon.stop"     // params StopParams, result StopResult
	MethodDaemonDrain    = "daemon.drain"    // no params, result DrainResult
	MethodStatus         = "status"          // params StatusParams, result StatusResult
	MethodItemNew        = "item.new"        // proposed; params ItemNewParams, result ItemNewResult
	MethodFeedbackFile   = "feedback.file"   // proposed (S723); params FeedbackFileParams, result FeedbackFileResult
	MethodItemPark       = "item.park"       // proposed; params ItemParkParams, result ItemParkResult
	MethodItemUnpark     = "item.unpark"     // proposed; params ItemParkParams, result ItemParkResult
	MethodItemMove       = "item.move"       // proposed; params ItemMoveParams, result ItemMoveResult
	MethodItemNote       = "item.note"       // proposed; params ItemNoteParams, result ItemNoteResult
	MethodItemShow       = "item.show"       // proposed; params ItemShowParams, result ItemShowResult
	MethodSnapshot       = "snapshot"        // params SnapshotParams, result SnapshotResult
	MethodProjectsList   = "projects.list"   // no params, result ProjectsResult
	MethodProjectsAdd    = "projects.add"    // params AddProjectParams, result registry.Project
	MethodProjectsRm     = "projects.rm"     // params RemoveProjectParams, no result
	MethodProjectsSet    = "projects.set"    // proposed (S161, S307); params SetProjectParams, result SetProjectResult
	MethodProjectSetup   = "project.setup"   // proposed (S249); params ProjectSetupParams, result ProjectSetupResult
	MethodProjectsShow   = "projects.show"   // proposed (S247); params ProjectsShowParams, result ProjectsShowResult
	MethodSettingsGet    = "settings.get"    // proposed (S174); no params, result SettingsResult
	MethodSettingsSet    = "settings.set"    // proposed (S174); params SetSettingsParams, result SettingsResult
	MethodVendorsList    = "vendors.list"    // proposed (S169); no params, result VendorsResult
	MethodVendorsSet     = "vendors.set"     // proposed (S169); params SetVendorParams, result VendorsResult
	MethodStatsFriction  = "stats.friction"  // proposed (S727); params FrictionParams, result FrictionResult
	MethodStatsUsage     = "stats.usage"     // proposed (S386); params UsageParams, result UsageResult
	MethodStatsScore     = "stats.score"     // proposed (S858); params ScoreParams, result ScoreResult
	MethodStatsTrial     = "stats.trial"     // proposed (S2211); params TrialParams, result TrialResult
	MethodSubscribe      = "subscribe"       // params SubscribeParams, no result
	MethodRefresh        = "refresh"         // params RefreshParams, no result
)

// MethodSnapshotChanged is the notice a subscribed connection gets when a part
// of a project changes. The daemon sends it without an id; params are
// SnapshotChanged.
const MethodSnapshotChanged = "snapshot.changed"

// MethodFeedbackConsolidate lists the groups of likely duplicate open tool
// feedback slices of a project, or confirms one with apply (S1823, *proposed*;
// adj 1226). Params FeedbackConsolidateParams, result FeedbackConsolidateResult.
const MethodFeedbackConsolidate = "feedback.consolidate"

// The feedback inbox methods (S2098, *proposed*). Inbox takes no params and returns
// FeedbackInboxResult; accept and drop take FeedbackKeyParams; merge takes
// FeedbackMergeParams. Accept returns FeedbackAcceptResult, merge
// FeedbackMergeResult and drop FeedbackDropResult.
const (
	MethodFeedbackInbox  = "feedback.inbox"
	MethodFeedbackAccept = "feedback.accept"
	MethodFeedbackMerge  = "feedback.merge"
	MethodFeedbackDrop   = "feedback.drop"
)

// Error codes the handlers add to the protocol's own (ipc.CodeBadRequest,
// ipc.CodeInternal).
const (
	CodeUnknownMethod = "unknown_method"
	CodeBadParams     = "bad_params"
	CodeNotFound      = "not_found"
	CodeDuplicateName = "duplicate_name"
	CodeInvalidPath   = "invalid_path"
	CodeRegistry      = "registry"
	CodeProjectBusy   = "project_busy" // proposed
	CodeRefused       = "refused"      // proposed: an owner action the engine refused before it changed anything (S141)

	// CodeNothingToCommit is a tracking commit that found no uncommitted tracking
	// files (S405, *proposed*).
	CodeNothingToCommit = "nothing_to_commit"

	// CodeNoSpecCheckRow is a spec check that has no row to run on (S258,
	// *proposed*, owner decision 2026-11-07). The message gives the fix.
	CodeNoSpecCheckRow = "no_spec_check_row"

	// CodeCopyConflict is a matrix copy that cannot keep a copied rule true: the
	// rule names a source row that the copy does not copy (S261, *proposed*,
	// owner decision 2026-11-25, matrix.copy-keep).
	CodeCopyConflict = "copy_conflict"

	// CodeCapFull is a proposed code: a spec-ahead call found global_cap full (S1780).
	CodeCapFull = "cap_full"
)

// FrictionParams selects the runs of a friction read (S727, *proposed*). An
// empty Project means every project's runs. Since is a YYYY-MM-DD date: events
// before 00:00 UTC of it are left out.
type FrictionParams struct {
	Project string `json:"project,omitempty"`
	Since   string `json:"since,omitempty"`
}

// FrictionResult is what `ork stats --friction --json` prints (S727,
// *proposed*): the recorded events, oldest first, and their fold. It carries no
// report or record text.
type FrictionResult struct {
	Project string                 `json:"project"`
	Since   string                 `json:"since,omitempty"`
	Events  []engine.FrictionEvent `json:"events"`
	engine.FrictionReport
}

// UsageParams selects the runs of a usage read (S386, *proposed*). An empty
// Project means every project's runs. Since is a YYYY-MM-DD date: runs created
// before 00:00 UTC of it are left out.
type UsageParams struct {
	Project     string `json:"project,omitempty"`
	Since       string `json:"since,omitempty"`
	ExitReasons bool   `json:"exit_reasons,omitempty"`
}

// UsageResult is what `ork stats --usage --json` prints (S386, *proposed*).
// A nil cost is a vendor that reported none. Exit reasons are included only
// when requested; report text is not included.
type UsageResult struct {
	Project        string             `json:"project"`
	Since          string             `json:"since,omitempty"`
	Runs           int                `json:"runs"`
	Rows           []UsageRow         `json:"rows"`
	Exits          []UsageExit        `json:"exits"`
	ExitReasons    *[]UsageExitReason `json:"exit_reasons,omitempty"`
	Rounds         []UsageRounds      `json:"rounds"`
	EmptyFixRounds int                `json:"empty_fix_rounds"`
	Findings       []UsageFinding     `json:"findings"`
	// Chains counts the sliver chains among the counted runs (S1587).
	Chains UsageChains `json:"chains"`
	// LocalModels counts local rounds by role, vendor, row model and the
	// served model id the vendor's stream reported (S2140).
	LocalModels []UsageLocalModel `json:"local_models"`
	// Outside holds the model calls made outside a run, as slicer's ledger
	// records them since OutsideSince. OutsideError says why the ledger was
	// not read (S1587).
	Outside      []UsageOutside `json:"outside"`
	OutsideSince string         `json:"outside_since,omitempty"`
	OutsideError string         `json:"outside_error,omitempty"`
	// Haiku counts haiku requests over 100,000 prompt tokens (S2226,
	// *proposed*); nil when no counted record holds haiku requests.
	Haiku *UsageHaiku `json:"haiku,omitempty"`
}

// UsageHaiku is haiku requests and those over 100,000 prompt tokens (S2226,
// *proposed*). LongRequests is present even when it is zero.
type UsageHaiku struct {
	Requests     int `json:"requests"`
	LongRequests int `json:"long_requests"`
}

// UsageChains counts sliver chains, their slivers and the mid slivers, with the
// reviewer, UI pass, architect and model gate steps of the mid slivers (S1587).
// MidCostKnown is false when any of those steps has no cost.
type UsageChains struct {
	Chains       int      `json:"chains"`
	Slivers      int      `json:"slivers"`
	MidSlivers   int      `json:"mid_slivers"`
	MidSteps     int      `json:"mid_steps"`
	MidTokens    int      `json:"mid_tokens"`
	MidCostUSD   *float64 `json:"mid_cost_usd"`
	MidCostKnown bool     `json:"mid_cost_known"`
}

// UsageOutside is one ledger role that runs outside a run: the ledger runs
// that have it and its role time. No tokens are recorded for these (S1587).
type UsageOutside struct {
	Role    string `json:"role"`
	Runs    int    `json:"runs"`
	Seconds int    `json:"seconds"`
}

// UsageLocalModel is local rounds grouped by role, vendor, row model and
// the served model id (S2140); Rounds counts the role records.
type UsageLocalModel struct {
	Role   string `json:"role"`
	Vendor string `json:"vendor"`
	Model  string `json:"model"`
	Served string `json:"served"`
	Rounds int    `json:"rounds"`
}

// UsageRow is one role, vendor and model: the steps, their own tokens and
// cost, and the role time in seconds.
type UsageRow struct {
	Role    string   `json:"role"`
	Vendor  string   `json:"vendor"`
	Model   string   `json:"model"`
	Steps   int      `json:"steps"`
	Tokens  int      `json:"tokens"`
	CostUSD *float64 `json:"cost_usd"`
	Seconds int      `json:"seconds"`
}

// UsageExit is non-ok exits of one role, vendor and exit class.
type UsageExit struct {
	Role   string `json:"role"`
	Vendor string `json:"vendor"`
	Class  string `json:"class"`
	Count  int    `json:"count"`
}

// UsageExitReason counts non-ok exits with the same reason.
type UsageExitReason struct {
	Role   string `json:"role"`
	Vendor string `json:"vendor"`
	Class  string `json:"class"`
	Count  int    `json:"count"`
	Reason string `json:"reason"`
}

// UsageRounds is how many runs recorded this round count.
type UsageRounds struct {
	Rounds int `json:"rounds"`
	Runs   int `json:"runs"`
}

// UsageFinding is fix, owner and later findings parsed from one role's reports.
type UsageFinding struct {
	Role  string `json:"role"`
	Fix   int    `json:"fix"`
	Owner int    `json:"owner"`
	Later int    `json:"later"`
}

// ScoreParams selects a project's finished implementer attempts (S858; adj 846, 858).
type ScoreParams struct {
	Project string `json:"project,omitempty"`
	Since   string `json:"since,omitempty"`
}

// ScoreResult holds scorecards without record or report text (S858; adj 846, 858).
type ScoreResult struct {
	Project  string         `json:"project"`
	Since    string         `json:"since,omitempty"`
	Attempts []ScoreAttempt `json:"attempts"`
	Groups   []ScoreGroup   `json:"groups"`
}

// ScoreAttempt scores one finished run (S858; adj 846, 858).
type ScoreAttempt struct {
	Run          string   `json:"run"`
	Item         string   `json:"item"`
	Size         string   `json:"size"`
	Vendor       string   `json:"vendor"`
	Model        string   `json:"model"`
	Landed       bool     `json:"landed"`
	FirstPass    bool     `json:"first_pass"`
	FixRounds    int      `json:"fix_rounds"`
	FixFindings  int      `json:"fix_findings"`
	LandFixes    int      `json:"land_fixes"`
	ErrorExits   int      `json:"error_exits"`
	ShapeRetries int      `json:"shape_retries"`
	Minutes      float64  `json:"minutes"`
	CostUSD      *float64 `json:"cost_usd"`
	Score        int      `json:"score"`
}

// ScoreGroup folds one vendor, model and size (S858; adj 846, 858).
type ScoreGroup struct {
	Vendor       string   `json:"vendor"`
	Model        string   `json:"model"`
	Size         string   `json:"size"`
	Attempts     int      `json:"attempts"`
	Landed       int      `json:"landed"`
	FirstPass    int      `json:"first_pass"`
	FixRounds    float64  `json:"fix_rounds"`
	FixFindings  float64  `json:"fix_findings"`
	LandFixes    int      `json:"land_fixes"`
	ErrorExits   int      `json:"error_exits"`
	ShapeRetries int      `json:"shape_retries"`
	Minutes      float64  `json:"minutes"`
	CostUSD      *float64 `json:"cost_usd"`
	Score        int      `json:"score"`
}

// TrialParams selects a project's local size trial report (S2211; adj 1458, 1459).
type TrialParams struct {
	Project string `json:"project,omitempty"`
	Since   string `json:"since,omitempty"`
}

// TrialResult holds the trial setting, its runs left, the marked runs and the
// trial and haiku summaries by size (S2211; adj 1459).
type TrialResult struct {
	Project  string       `json:"project"`
	Since    string       `json:"since,omitempty"`
	Size     string       `json:"size,omitempty"`
	Runs     int          `json:"runs,omitempty"`
	Left     int          `json:"left"`
	Active   bool         `json:"active"`
	Attempts []TrialRun   `json:"attempts"`
	Groups   []TrialGroup `json:"groups"`
}

// TrialRun reports one marked trial run with an implementer round (S2211).
type TrialRun struct {
	Run         string  `json:"run"`
	Item        string  `json:"item"`
	Size        string  `json:"size"`
	State       string  `json:"state"`
	Vendor      string  `json:"vendor"`
	Model       string  `json:"model"`
	Landed      string  `json:"landed"`
	FirstPass   bool    `json:"first_pass"`
	FixRounds   int     `json:"fix_rounds"`
	FixFindings int     `json:"fix_findings"`
	EscalatedTo string  `json:"escalated_to,omitempty"`
	Minutes     float64 `json:"minutes"`
	Tokens      int64   `json:"tokens"`
	Context     int64   `json:"context,omitempty"`
	Restarts    int     `json:"restarts"`
}

// TrialGroup folds finished runs of one kind for one size (S2211).
type TrialGroup struct {
	Kind        string   `json:"kind"`
	Size        string   `json:"size"`
	Tries       int      `json:"tries"`
	Landed      int      `json:"landed"`
	First       int      `json:"first"`
	FixRounds   float64  `json:"fix_rounds"`
	FixFindings float64  `json:"fix_findings"`
	Escalated   int      `json:"escalated"`
	Minutes     float64  `json:"minutes"`
	Tokens      float64  `json:"tokens"`
	Context     *float64 `json:"context,omitempty"`
}

// StatusParams selects the projects of a status call. An empty Project means
// every registered project.
type StatusParams struct {
	Project string `json:"project,omitempty"`
}

// StatusResult is what `ork status --json` prints.
type StatusResult struct {
	BuildID      string          `json:"build_id"`
	RolesRunning bool            `json:"roles_running"`
	VendorsOut   []VendorOut     `json:"vendors_out,omitempty"` // proposed (S169): the vendors the daemon remembers as out
	Slots        *SlotUse        `json:"slots,omitempty"`       // proposed (S1503; adj 1034): the slots held now, as admission counts them
	Projects     []ProjectStatus `json:"projects"`
	DaemonPath   string          `json:"daemon_path,omitempty"` // proposed (S1641): the PATH the daemon runs checks with
}

// SlotUse is the cap slots held now and the caps: cloud slots against the
// global cap, local slots against the local pool (S1503; adj 1034).
type SlotUse struct {
	CloudUsed int `json:"cloud_used"`
	CloudCap  int `json:"cloud_cap"`
	LocalUsed int `json:"local_used"`
	LocalCap  int `json:"local_cap"`
}

// DaemonInfoResult identifies the daemon without reading registry or project data.
type DaemonInfoResult struct {
	BuildID string `json:"build_id"`
}

// StopParams requests daemon shutdown. Force permits cancelling active work.
type StopParams struct {
	Force bool `json:"force,omitempty"`
}

type StopResult struct {
	Stopped bool `json:"stopped"`
}

type DrainResult struct {
	Started bool   `json:"started"`
	Message string `json:"message"`
}

// ProjectStatus is one project in a status. NeedsYou counts the project's
// open adj questions, needs-owner items, Needs-section engine runs and open
// spec-check questions.
// Parts holds each part's age and state.
type ProjectStatus struct {
	BuildCommand  string               `json:"build_command,omitempty"`  // proposed
	SelfHost      bool                 `json:"self_host"`                // proposed
	BehindMain    bool                 `json:"behind_main"`              // proposed
	Rebuild       *RebuildStatus       `json:"rebuild,omitempty"`        // S431, *proposed*: the daemon's own rebuild of this project, while it drains or after it failed
	Unavailable   bool                 `json:"unavailable,omitempty"`    // proposed: display only, not registered
	Open          []OpenRecord         `json:"open,omitempty"`           // proposed
	Held          []HeldItem           `json:"held,omitempty"`           // proposed
	SpecQuestions []SpecQuestions      `json:"spec_questions,omitempty"` // S340, adj 475: items with open spec-check questions
	EngineRuns    []EngineRun          `json:"engine_runs"`
	Name          string               `json:"name"`
	Path          string               `json:"path"`
	Adj           bool                 `json:"adj"`
	NeedsYou      int                  `json:"needs_you"`
	ActiveRelays  []Relay              `json:"active_relays"`
	Parts         map[string]PartState `json:"parts,omitempty"`
	Errors        []PartError          `json:"errors,omitempty"`
	Muted         bool                 `json:"muted,omitempty"`      // S1204, *proposed*: the project's asks are not shown
	OwnerHold     bool                 `json:"owner_hold,omitempty"` // S1985, *proposed*: an auto-on project holds its questions until work stalls
	// MatrixPin is "unpinned" or "drifted" when the project's role matrix is not
	// synced from ork, and empty otherwise (S2210, adj 1455).
	MatrixPin string `json:"matrix_pin,omitempty"`
}

// ShownNeedsYou is NeedsYou as ork status and the web dashboard show it
// (S1204, adj 1161): a muted project's open records, held items and spec
// questions are not counted.
func (p ProjectStatus) ShownNeedsYou() int {
	if !p.Muted {
		return p.NeedsYou
	}
	n := p.NeedsYou - len(p.Open) - len(p.Held)
	for _, q := range p.SpecQuestions {
		n -= len(q.Keys)
	}
	return max(n, 0)
}

// OpenRecord is a proposed status wire summary of an open adj record. Refs,
// Options and Recommendation are the record's own (S1620, *proposed*; adj
// 1081): Recommendation is the label of the recommended option, or the
// recommendation's text when it has no label.
type OpenRecord struct {
	ID             int          `json:"id"`
	Key            string       `json:"key"`
	Title          string       `json:"title"`
	Refs           []string     `json:"refs,omitempty"`
	Options        []OpenOption `json:"options,omitempty"`
	Recommendation string       `json:"recommendation,omitempty"`
	Blocker        bool         `json:"blocker,omitempty"` // S1985, *proposed*: the question holds work while work has stalled
}

// OpenOption is one answer an open record offers.
type OpenOption struct {
	Label   string `json:"label"`
	Summary string `json:"summary,omitempty"`
}

// HeldItem is a proposed status wire summary of a needs-owner item.
type HeldItem struct {
	ID    string `json:"id"`
	Title string `json:"title"`
}

// SpecQuestions is the status summary of one item's open spec-check questions
// (S340, adj 475). Keys has one entry per question: its key, or "#N" for a
// question with none, as `ork wave start` addresses it. List is the command
// that prints the questions; the owner answers with `ork wave start --answer`
// or `ork run --answer`.
type SpecQuestions struct {
	Item    string   `json:"item"`
	Keys    []string `json:"keys"`
	List    string   `json:"list"`
	Blocker bool     `json:"blocker,omitempty"` // S1985, *proposed*: the item holds work while work has stalled
}

// PartState is one part's age and state as the cache holds it. AgeMs is the
// value's age in ms; a part that was never read has AgeMs 0 and an Error.
type PartState struct {
	AgeMs int64      `json:"age_ms"`
	Stale bool       `json:"stale,omitempty"`
	Error *ipc.Error `json:"error,omitempty"`
}

// Relay is one active slicer relay run.
type Relay struct {
	ID        string   `json:"id"`
	Items     []string `json:"items"`
	State     string   `json:"state"`
	Worktree  string   `json:"worktree"`
	BeganAt   string   `json:"begun_at"`
	UpdatedAt string   `json:"updated_at"`
	Steps     int      `json:"steps"`
	Running   int      `json:"running"`
	// Proposed role details for the last start and fail steps in ledger order.
	RunningStep *RelayStep `json:"running_step,omitempty"`
	FailedStep  *RelayStep `json:"failed_step,omitempty"`
}

// RelayStep is a proposed summary of a relay's running or failed step.
type RelayStep struct {
	Role   string `json:"role"`
	Vendor string `json:"vendor"`
	Model  string `json:"model"`
	Task   string `json:"task"`
	Phase  string `json:"phase"`
}

// FormatRelayStep renders the proposed running or failed wording on one line.
// Empty vendor, model and task fields leave no separators behind.
func FormatRelayStep(label string, step RelayStep) string {
	text := label + ": " + step.Role
	if label == "running" {
		model := step.Vendor
		if step.Model != "" {
			if model != "" {
				model += "/"
			}
			model += step.Model
		}
		if model != "" {
			text += " " + model
		}
	}
	if step.Task != "" {
		task := strings.NewReplacer("\r\n", " ", "\n", " ", "\r", " ").Replace(step.Task)
		text += ": " + task
	}
	return text
}

// PartError is a failed part of a project's status: Part is one of "items",
// "goals", "runs", "open" and "decided". Code and Message are the tool
// error's own when slicer or adj printed one.
type PartError struct {
	Part    string `json:"part"`
	Code    string `json:"code"`
	Message string `json:"message"`
}

// SnapshotParams names the project of a snapshot call.
type SnapshotParams struct {
	Project string `json:"project"`
}

// Part is one part of a snapshot over the wire. Value is the last good value,
// and ReadAt says when it was read. Error is the last call's error, if any; a
// part with an Error and a ReadAt is stale, and AgeMs is then the value's age.
// A slicer or adj tool error keeps its code.
type Part[T any] struct {
	Value  T          `json:"value"`
	ReadAt *time.Time `json:"read_at,omitempty"`
	AgeMs  int64      `json:"age_ms"`
	Stale  bool       `json:"stale,omitempty"`
	Error  *ipc.Error `json:"error,omitempty"`
}

func partOf[T any](r source.Result[T], now time.Time) Part[T] {
	p := Part[T]{Value: r.Value, Stale: r.Stale()}
	if !r.ReadAt.IsZero() {
		at := r.ReadAt
		p.ReadAt = &at
		p.AgeMs = now.Sub(at).Milliseconds()
	}
	if r.Err != nil {
		p.Error = ipc.ErrorOf(r.Err)
	}
	return p
}

func (p Part[T]) result() source.Result[T] {
	r := source.Result[T]{Value: p.Value}
	if p.ReadAt != nil {
		r.ReadAt = *p.ReadAt
	}
	if p.Error != nil {
		r.Err = p.Error
	}
	return r
}

// SnapshotResult is source.Snapshot over the wire.
type SnapshotResult struct {
	DaemonBuild     string                     `json:"daemon_build,omitempty"` // proposed
	SelfHost        bool                       `json:"self_host"`              // proposed
	BehindMain      bool                       `json:"behind_main"`            // proposed
	Rebuild         *RebuildStatus             `json:"rebuild,omitempty"`      // S431, *proposed*: as in status
	RolesRunning    bool                       `json:"roles_running"`          // global activity, as in status
	VendorsOut      []VendorOut                `json:"vendors_out,omitempty"`  // proposed (S169): as in status
	Unavailable     bool                       `json:"unavailable,omitempty"`  // proposed: stored runs only
	BoardRuns       Part[[]slicercli.RelayRun] `json:"board_runs"`             // proposed: stale and recently ended runs
	EngineRuns      []EngineRun                `json:"engine_runs"`
	EngineRunsError string                     `json:"engine_runs_error,omitempty"` // S234, *proposed* (adj 703): the text of a failed run-store read
	Project         registry.Project           `json:"project"`
	Items           Part[[]slicercli.Item]     `json:"items"`
	Deps            Part[[]slicercli.Item]     `json:"deps"`
	Goals           Part[*slicercli.Goals]     `json:"goals"`
	Runs            Part[[]slicercli.RelayRun] `json:"runs"`
	Open            Part[[]adjcli.Record]      `json:"open"`
	Decided         Part[[]adjcli.Record]      `json:"decided"`
}

// AddProjectParams is a projects.add call. An empty Name means the base name
// of Path.
type AddProjectParams struct {
	Path string `json:"path"`
	Name string `json:"name,omitempty"`
}

// RemoveProjectParams is a projects.rm call.
type RemoveProjectParams struct {
	Name string `json:"name"`
}

// ProjectSetupParams previews or runs one owning tool's setup step (S249,
// proposed), in a registered project's main checkout.
type ProjectSetupParams struct {
	Project string `json:"project"`
	Step    string `json:"step"`
	Preview bool   `json:"preview,omitempty"`
}

// ProjectSetupResult carries the confirmation line and whether the step ran.
// Adj is the current registry flag, present only for the two adj steps.
type ProjectSetupResult struct {
	Command string `json:"command"`
	Done    bool   `json:"done"`
	Adj     *bool  `json:"adj,omitempty"`
}

// SetProjectParams is a projects.set call (S161, *proposed*). Name picks the
// project. Every other field is a pointer or a map: nil leaves the registry
// value as it is, and a pointer to "" or 0 clears it (a zero value means
// unset). The daemon refuses a call that sets no field.
//
// S174 (*proposed*) adds three groups. EnvironmentLines replaces the list; a
// pointer to an empty list clears it. Permissions changes one role at a time:
// a non-nil entry sets the role's permission, and a nil entry (JSON null)
// removes it, so the default applies. VendorEnv changes one key at a time: a
// non-nil value sets the key, and a nil value removes it; a vendor with no
// keys left is removed.
//
// S265 (*proposed*) adds two. AllowAdd adds patterns to a role's list, from
// its current list or, with no entry, from the built-in default, and skips
// patterns already there (adj 190, cli.allow-adds). Preset (implementer_preset)
// sets the implementer's list to a language preset, built with the check
// command as saved by the same call; AllowAdd then follows it. Neither may
// name a role that Permissions also names.
type SetProjectParams struct {
	Name               string                          `json:"name"`
	Push               *bool                           `json:"push,omitempty"`
	WakeCommit         *bool                           `json:"wake_commit,omitempty"`         // S803; adj 806 (decided): true or false; a started run does not read it
	FileLater          *bool                           `json:"file_later,omitempty"`          // S809; adj 808 (decided): true or false; a started run does not read it, and a relay wake does
	WakeRefile         *bool                           `json:"wake_refile,omitempty"`         // S1821; adj 1220 (filing.refile-trigger): true or false, off by default; a relay wake re-files after a clash when on, and only reports it when off; no run reads it
	Bell               *bool                           `json:"bell,omitempty"`                // S224, *proposed*: true or false; a started run does not read it
	NotifyCommand      *string                         `json:"notify_command,omitempty"`      // S311, proposed; empty clears it
	Muted              *bool                           `json:"muted,omitempty"`               // S1204, *proposed*: true or false; no run reads it
	AutoLand           *bool                           `json:"auto_land,omitempty"`           // S331, *proposed*; adj 281: false opts the project out of automatic landing; a started run reads it at its gate
	AutoAnswer         *bool                           `json:"auto_answer,omitempty"`         // S1899; adj 1270: true lets ork answer a routine question that recommends a keep option; a started run reads it when a question pauses it
	AutoAnswerRoutine  *bool                           `json:"auto_answer_routine,omitempty"` // S2142; adj 1410: true lets ork answer a routine question under the owner's standing delegation; a started run reads it when a question pauses it
	UIDoc              *string                         `json:"ui_doc,omitempty"`
	HelpCommand        *string                         `json:"help_command,omitempty"`
	UIPassSkills       *[]string                       `json:"ui_pass_skills,omitempty"`
	ReviewerScripts    *[]string                       `json:"reviewer_scripts,omitempty"`
	SpecCheckRows      *[]string                       `json:"spec_check_rows,omitempty"` // S258, *proposed*: the whole ordered list; [] clears it
	UIPassRows         *[]string                       `json:"ui_pass_rows,omitempty"`    // S344: ordered list; [] clears it
	FeedbackFor        *[]string                       `json:"feedback_for,omitempty"`    // S1763, *proposed*: the tool names whose tool feedback the project receives; [] clears it
	WorktreePattern    *string                         `json:"worktree_pattern,omitempty"`
	BranchPattern      *string                         `json:"branch_pattern,omitempty"`
	CheckCommand       *string                         `json:"check_command,omitempty"`
	ContractProbe      *string                         `json:"contract_probe,omitempty"`
	SlicerCheckCommand *string                         `json:"slicer_check_command,omitempty"` // S1197, adj 979; empty clears it
	BuildCommand       *string                         `json:"build_command,omitempty"`        // S315, proposed
	AutoRebuild        *bool                           `json:"auto_rebuild,omitempty"`         // S431, *proposed*; adj 464: true lets a self-host daemon rebuild and restart itself after a landing; needs a build command
	RoundCheckCommand  *string                         `json:"round_check_command,omitempty"`  // S285, *proposed*: needs a check command; "" clears it
	CheckMinutes       *int                            `json:"check_minutes,omitempty"`
	Cap                *int                            `json:"cap,omitempty"`
	BudgetMinutes      *int                            `json:"budget_minutes,omitempty"`
	BudgetTokens       *int                            `json:"budget_tokens,omitempty"`
	EnvironmentLines   *[]string                       `json:"environment_lines,omitempty"`
	RefBundle          *[]string                       `json:"ref_bundle,omitempty"`        // S1420; adj 1014 (roles.reference-bundle): the whole list of absolute file paths; [] clears it; copied at run launch and not again; a started run reads only its base names, for the Port modules not staged warning (S1221)
	ReportArtifact     *string                         `json:"report_artifact,omitempty"`   // S1589; adj 1072: the slug of the published relay report; empty clears it; no run reads it
	SpecAheadBuffer    *int                            `json:"spec_ahead_buffer,omitempty"` // S1898; adj 1175: the ready slices the autopilot keeps specced ahead; 0 clears it to 8; no run reads it
	LocalTrial         *string                         `json:"local_trial,omitempty"`       // S2211; adj 1458, 1459: SIZE:N; empty clears; a run reads it at plan time, so setting it while runs are unfinished is allowed
	Permissions        map[string]*registry.Permission `json:"permissions,omitempty"`
	Preset             *string                         `json:"implementer_preset,omitempty"` // S265, *proposed*: go or python
	AllowAdd           map[string][]string             `json:"allow_add,omitempty"`          // S265, *proposed*
	VendorEnv          map[string]map[string]*string   `json:"vendor_env,omitempty"`
	NoVerify           bool                            `json:"no_verify,omitempty"` // S295, *proposed*: store a check command that failed the static check; not a field
	DryRun             bool                            `json:"dry_run,omitempty"`   // S248, *proposed*: run every check and return the result without saving; not a field
}

// SetProjectResult carries the saved (or dry-run) project and transient allow_add
// changes. Pattern lists are grouped by role and never saved in the registry.
type SetProjectResult struct {
	Project       registry.Project    `json:"project"`
	Added         map[string][]string `json:"added,omitempty"`
	AlreadyListed map[string][]string `json:"already_listed,omitempty"`
}

// SetsNothing reports whether the call sets no field. The struct holds maps,
// so it cannot be compared with ==. The daemon and the command line both use it.
func (p SetProjectParams) SetsNothing() bool {
	return p.Push == nil && p.WakeCommit == nil && p.FileLater == nil && p.WakeRefile == nil && p.Bell == nil && p.Muted == nil && p.NotifyCommand == nil && p.AutoLand == nil && p.AutoAnswer == nil && p.AutoAnswerRoutine == nil && p.UIDoc == nil && p.HelpCommand == nil && p.UIPassSkills == nil && p.ReviewerScripts == nil && p.SpecCheckRows == nil && p.UIPassRows == nil && p.FeedbackFor == nil && p.WorktreePattern == nil && p.BranchPattern == nil &&
		p.CheckCommand == nil && p.ContractProbe == nil && p.SlicerCheckCommand == nil && p.BuildCommand == nil && p.AutoRebuild == nil && p.RoundCheckCommand == nil && p.CheckMinutes == nil && p.Cap == nil && p.BudgetMinutes == nil &&
		p.BudgetTokens == nil && p.EnvironmentLines == nil && p.RefBundle == nil && p.ReportArtifact == nil && p.SpecAheadBuffer == nil && p.LocalTrial == nil && len(p.Permissions) == 0 && p.Preset == nil && len(p.AllowAdd) == 0 && len(p.VendorEnv) == 0
}

// fieldsReadByARun names, as command line flags, the fields p sets that a
// started run reads, in the order of the struct (S265, *proposed*). The cap,
// the budgets, the worktree and branch patterns, the bell, the mute (no run
// reads it), wake_commit and file_later are not among them: the cap is read at
// each admission, the
// budgets are copied into the run record at start, the patterns are used only
// when a run is planned, the TUI reads the bell at its start (S224, owner
// 2026-11-11), and wake_commit and file_later are read only by a relay wake
// (S803; adj 806, decided; S809; adj 808, decided) and on an autopilot pass
// (S1594, proposed). The ref bundle is not among
// them either: like the budgets, it is copied only when a run starts (S1420;
// adj 1014). No run reads report_artifact (S1589; adj 1072). Feedback_for is
// not among them: like the cap, a run reads it each time it files a tool
// feedback entry (S1763; adj 1146, decided).
// Auto-land is among them: a started run reads it at its gate (S331, *proposed*).
// Auto-answer is among them too: a started run reads it when a question pauses it
// (S1899). Auto-answer-routine is among them too (S2142).
func (p SetProjectParams) fieldsReadByARun() []string {
	var names []string
	for _, f := range []struct {
		flag string
		set  bool
	}{
		{"--push", p.Push != nil}, {"--auto-land", p.AutoLand != nil}, {"--auto-answer", p.AutoAnswer != nil}, {"--auto-answer-routine", p.AutoAnswerRoutine != nil}, {"--ui-doc", p.UIDoc != nil},
		{"--help-command", p.HelpCommand != nil}, {"--ui-pass-skills", p.UIPassSkills != nil},
		{"--reviewer-scripts", p.ReviewerScripts != nil},
		{"--spec-check-rows", p.SpecCheckRows != nil}, {"--ui-pass-rows", p.UIPassRows != nil}, {"--check", p.CheckCommand != nil},
		{"--round-check", p.RoundCheckCommand != nil}, {"--check-minutes", p.CheckMinutes != nil}, {"--env-line", p.EnvironmentLines != nil},
		{"--contract-probe", p.ContractProbe != nil}, {"--slicer-check", p.SlicerCheckCommand != nil}, {"--permission", len(p.Permissions) != 0}, {"--preset", p.Preset != nil},
		{"--allow", len(p.AllowAdd) != 0}, {"--vendor-env", len(p.VendorEnv) != 0},
	} {
		if f.set {
			names = append(names, f.flag)
		}
	}
	return names
}

// SetSettingsParams is a settings.set call (S174, *proposed*). Each field is a
// pointer: nil leaves the registry value as it is, and a pointer to 0 clears
// it (zero means unset). The daemon refuses a call that sets no field and a
// negative number.
//
// S314 (*proposed*) adds Owner and FileAnswers. A pointer to "" clears the
// owner; a pointer to true clears file_answers (on is the default). The daemon
// refuses an owner that is not one line.
type SetSettingsParams struct {
	GlobalCap         *int    `json:"global_cap,omitempty"`
	DaemonIdleMinutes *int    `json:"daemon_idle_minutes,omitempty"`
	LocalSlotCap      *int    `json:"local_slot_cap,omitempty"` // S2138; adj 1342: 0 clears it
	Owner             *string `json:"owner,omitempty"`
	FileAnswers       *bool   `json:"file_answers,omitempty"`
	DashboardArtifact *string `json:"dashboard_artifact,omitempty"` // S1589; adj 1072: empty clears it

	// VendorOutMinutes merges into the stored length of an automatic out mark
	// by vendor (S1533; adj 1043): a key with 0 removes it. The daemon refuses
	// a vendor it does not know and a negative number.
	VendorOutMinutes map[string]int `json:"vendor_out_minutes,omitempty"`
}

// SettingsResult is the registry's file-level settings (S174, *proposed*):
// the stored values (0 means unset) and the values the daemon uses. Owner is
// the stored owner name (empty means unset) and FileAnswers says whether ork
// files answers in adj (true when the key is absent; S314, *proposed*).
type SettingsResult struct {
	GlobalCap                  int    `json:"global_cap"`
	DaemonIdleMinutes          int    `json:"daemon_idle_minutes"`
	EffectiveGlobalCap         int    `json:"effective_global_cap"`
	EffectiveDaemonIdleMinutes int    `json:"effective_daemon_idle_minutes"`
	LocalSlotCap               int    `json:"local_slot_cap"`
	EffectiveLocalSlotCap      int    `json:"effective_local_slot_cap"`
	Owner                      string `json:"owner,omitempty"`
	FileAnswers                bool   `json:"file_answers"`
	DashboardArtifact          string `json:"dashboard_artifact,omitempty"` // S1589; adj 1072: empty means unset

	// VendorOutMinutes is the stored length of an automatic out mark by vendor,
	// and EffectiveVendorOutMinutes the length the daemon uses for every
	// supported vendor (S1533; adj 1043).
	VendorOutMinutes          map[string]int `json:"vendor_out_minutes,omitempty"`
	EffectiveVendorOutMinutes map[string]int `json:"effective_vendor_out_minutes"`
}

// ProjectsResult is the registered projects, in registry order.
type ProjectsResult struct {
	Unavailable []ProjectStatus    `json:"unavailable,omitempty"` // proposed: display-only groups
	Projects    []registry.Project `json:"projects"`
}

// ProjectsShowParams names the project whose settings projects.show reads
// (S247, *proposed*).
type ProjectsShowParams struct {
	Name string `json:"name"`
}

// ProjectsShowResult is every setting of one project, by owner (S247,
// *proposed*): ork's registry entry as projects.list prints it, ork's global
// settings as settings.get returns them, slicer's config and role matrix, and
// adj's state. Every part is present.
type ProjectsShowResult struct {
	Project registry.Project `json:"project"`
	Global  SettingsResult   `json:"global"`
	Slicer  ShowSlicer       `json:"slicer"`
	Adj     ShowAdj          `json:"adj"`
	// DaemonPath is the PATH the daemon runs checks with, and CheckTools the
	// problems of the check commands' first words on it (S1641, *proposed*).
	DaemonPath string   `json:"daemon_path,omitempty"`
	CheckTools []string `json:"check_tools,omitempty"`
}

// ShowSlicer is what slicer holds for the project. A part that slicer could
// not read is null, and Errors says why, with slicer's own code and message.
// Config is the object `slicer config --json` prints, unchanged.
type ShowSlicer struct {
	Config json.RawMessage `json:"config"`
	Matrix *ShowMatrix     `json:"matrix"`
	Errors []PartError     `json:"errors"`
}

// ShowMatrix is the project's role matrix: the rows with what ork does with
// each, slicer's rules, and the revision slicer printed, if it printed one.
type ShowMatrix struct {
	Rows     []MatrixRow      `json:"rows"`
	Rules    []slicercli.Rule `json:"rules"`
	Revision string           `json:"revision,omitempty"`
}

// ShowAdj is adj's state for the project: the registry's adj flag, and whether
// the repo has a regular .adjudicate.json (a stat; the file is not read).
type ShowAdj struct {
	Enabled    bool `json:"enabled"`
	ConfigFile bool `json:"config_file"`
}

// SubscribeParams names the projects this connection shows. Their items, deps,
// runs and open records refresh every 5 s, the others every 30 s. Opening a project reads its
// goals and decided records now. Focus replaces the connection's earlier list.
type SubscribeParams struct {
	Focus []string `json:"focus"`
}

// RefreshParams names the project to read again now, every part of it.
type RefreshParams struct {
	Project string `json:"project"`
}

// SnapshotChanged is the notice for the parts of a project whose value changed.
// For part runs, Runs names the run records whose state, pending question or
// ended role count changed (S403, *proposed*; adj 451, cli.wait-signal). It is
// absent for every other notice, and an older client ignores it.
type SnapshotChanged struct {
	Project string    `json:"project"`
	Parts   []string  `json:"parts"`
	Runs    []string  `json:"runs,omitempty"`
	At      time.Time `json:"at"`
}

// ItemShowParams selects one item's detail. Proposed wire fields.
type ItemShowParams struct {
	Project string `json:"project"`
	ID      string `json:"id"`
}

// ItemShowResult wraps slicer's detail. Proposed wire field.
type ItemShowResult struct {
	Detail *slicercli.Detail `json:"detail"`
}

// ItemNoteParams adds owner text to a registered project's item. Proposed wire fields.
type ItemNoteParams struct {
	Project string `json:"project"`
	Item    string `json:"item"`
	Text    string `json:"text"`
}

// ItemNoteResult names the item noted. Proposed wire field.
type ItemNoteResult struct {
	Item string `json:"item"`
}

// WaveSuggestParams names the project whose plan-parallel waves are read.
// Proposed wire field.
type WaveSuggestParams struct {
	Project       string `json:"project"`
	Next          bool   `json:"next,omitempty"`
	ReleaseTarget string `json:"release_target,omitempty"`
	Wave          int    `json:"wave,omitempty"`
}

// WaveOverlapParams names the project and the items whose shared paths are
// read. Items needs at least two. Proposed wire fields.
type WaveOverlapParams struct {
	Project string   `json:"project"`
	Items   []string `json:"items"`
}

// ItemNewParams files an owner request. Proposed wire fields.
type ItemNewParams struct {
	Project    string `json:"project"`
	Title      string `json:"title"`
	Why        string `json:"why,omitempty"`
	From       string `json:"from,omitempty"`
	FromNote   int    `json:"from_note,omitempty"`
	Size       string `json:"size,omitempty"`
	Importance int    `json:"importance,omitempty"`
	Urgency    int    `json:"urgency,omitempty"`
	Effort     int    `json:"effort,omitempty"`
}

// ItemNewResult names the slice filed. Proposed wire fields.
type ItemNewResult struct {
	ID       string `json:"id"`
	Existing bool   `json:"existing"`
	Warning  string `json:"warning,omitempty"`
}

// FeedbackFileParams is one tool feedback entry from outside a run: an owner or
// an orchestrator. By names who reports it (adj 771). Item is the entry's item
// and Run names an ork run in the filed text and also counts toward the
// entry's runs. Proposed wire fields (S723).
type FeedbackFileParams struct {
	Project  string `json:"project"`
	Tool     string `json:"tool"`
	Kind     string `json:"kind"`
	Proposal string `json:"proposal"`
	Evidence string `json:"evidence"`
	By       string `json:"by"`
	Item     string `json:"item,omitempty"`
	Run      string `json:"run,omitempty"`
}

// FeedbackFileResult says what became of the entry: its key, the project it
// belongs to, whether it is staged in the feedback inbox (Staged) or names an
// entry that was dropped (Dropped), the published item its key already names
// (Filed), and the adj record that already holds its key (Asked). Proposed wire
// fields (S723; S2098, *proposed*).
type FeedbackFileResult struct {
	Key     string `json:"key"`
	Project string `json:"project"`
	Staged  bool   `json:"staged,omitempty"`
	Dropped bool   `json:"dropped,omitempty"`
	Filed   string `json:"filed,omitempty"`
	Asked   int    `json:"asked,omitempty"`
}

// FeedbackInboxEntry is one staged entry of the feedback inbox: its key, its tool,
// kind and proposal, the project and title it will be published with, how many
// reports staged it (Sources), and the reason its last publish failed (Error).
// Proposed wire fields (S2098).
type FeedbackInboxEntry struct {
	Key      string `json:"key"`
	Tool     string `json:"tool"`
	Kind     string `json:"kind"`
	Proposal string `json:"proposal"`
	Project  string `json:"project"`
	Title    string `json:"title"`
	Sources  int    `json:"sources"`
	Runs     int    `json:"runs"` // number of different runs that reported the entry
	Error    string `json:"error,omitempty"`
}

// FeedbackInboxResult lists the staged entries of the feedback inbox. Proposed wire
// fields (S2098).
type FeedbackInboxResult struct {
	Entries []FeedbackInboxEntry `json:"entries"`
}

// FeedbackKeyParams names one entry of the feedback inbox by its key or an alias.
// Proposed wire fields (S2098).
type FeedbackKeyParams struct {
	Key string `json:"key"`
}

// FeedbackAcceptResult says what publishing an entry came to: the project, the
// outcome (filed, noted or held), the item id, whether a commit was pushed, the
// open items that look like it (Near), the done items with a similar title
// (Covered), and a warning when the pull after the push did not fast-forward.
// Proposed wire fields (S2098).
type FeedbackAcceptResult struct {
	Key       string   `json:"key"`
	Project   string   `json:"project"`
	Outcome   string   `json:"outcome"`
	ID        string   `json:"id,omitempty"`
	Committed bool     `json:"committed,omitempty"`
	Near      []string `json:"near,omitempty"`
	Covered   []string `json:"covered,omitempty"`
	Warning   string   `json:"warning,omitempty"`
}

// FeedbackMergeParams moves the staged entry From into the staged entry Into.
// Proposed wire fields (S2098).
type FeedbackMergeParams struct {
	From string `json:"from"`
	Into string `json:"into"`
}

// FeedbackMergeResult names the entry the sources of From were moved into. Proposed
// wire fields (S2098).
type FeedbackMergeResult struct {
	Into string `json:"into"`
}

// FeedbackDropResult names the entry that was dropped. Proposed wire fields (S2098).
type FeedbackDropResult struct {
	Key string `json:"key"`
}

// FeedbackConsolidateParams names the project to consolidate. Apply, when set,
// is the keeper of the one group to confirm: its duplicates are retired into it
// (S1823, *proposed*; adj 1226). Proposed wire fields.
type FeedbackConsolidateParams struct {
	Project string `json:"project"`
	Apply   string `json:"apply,omitempty"`
}

// FeedbackSlice is a slice that a consolidate group names: its ID and title.
type FeedbackSlice struct {
	ID    string `json:"id"`
	Title string `json:"title"`
}

// FeedbackSliceGroup is one keeper and the likely duplicates it absorbs.
type FeedbackSliceGroup struct {
	Keeper     FeedbackSlice   `json:"keeper"`
	Duplicates []FeedbackSlice `json:"duplicates"`
}

// FeedbackConsolidateResult lists the groups of a project, or with apply, the
// one group that was confirmed (Applied). Proposed wire fields (S1823).
type FeedbackConsolidateResult struct {
	Project string               `json:"project"`
	Groups  []FeedbackSliceGroup `json:"groups"`
	Applied bool                 `json:"applied"`
}

// AdjAnswerParams records the answer explicitly confirmed by the owner.
// Proposed wire fields (S172); Via is cli or tui.
type AdjAnswerParams struct {
	Project string `json:"project"`
	ID      int    `json:"id"`
	Option  string `json:"option,omitempty"`
	Text    string `json:"text,omitempty"`
	By      string `json:"by"`
	Via     string `json:"via"`
}

// AdjAnswerResult is the adj notice after deciding. Proposed wire field.
type AdjAnswerResult struct {
	Message string `json:"message"`
}

// AdjAskParams files an owner question. Proposed wire fields (S172).
type AdjAskParams struct {
	Project   string             `json:"project"`
	Title     string             `json:"title"`
	Key       string             `json:"key,omitempty"`
	Context   string             `json:"context,omitempty"`
	Options   []adjcli.AskOption `json:"options,omitempty"`
	Recommend string             `json:"recommend,omitempty"`
	Reasoning string             `json:"reasoning,omitempty"`
	Refs      []string           `json:"refs,omitempty"`
	Tags      []string           `json:"tags,omitempty"`
	By        string             `json:"by,omitempty"`
}

// AdjAskResult is the new adj record id. Proposed wire field.
type AdjAskResult struct {
	ID int `json:"id"`
}

// TrackingCommitParams commits a project's uncommitted tracking files on its
// base branch (S405, *proposed*; adj 453, adj 461). Base is the branch the main
// checkout must be on; empty means main. Leave names project-relative tracking
// paths to keep out of the commit.
type TrackingCommitParams struct {
	Project string   `json:"project"`
	Base    string   `json:"base,omitempty"`
	Leave   []string `json:"leave,omitempty"`
}

// TrackingCommitResult is the commit: its short hash, its subject and how many
// files it holds. Proposed wire fields (S405).
type TrackingCommitResult struct {
	Hash    string `json:"hash"`
	Subject string `json:"subject"`
	Files   int    `json:"files"`
}

// WakeParams is a project.wake call (S803, *proposed*). The project is the
// registered name. A wake has no run and no base branch of its own.
type WakeParams struct {
	Project string `json:"project"`
}

// WakeStep is one step of a wake. State is off, ok, nothing_to_commit,
// committed, nothing_to_file, filed, clash, refiled, refused or error. The last
// four are the refile step (S1821). Empty fields are omitted. Files is present
// for committed and refiled. IDs is present only for a file step that
// filed at least one slice. Warning is present only for a file step whose pull
// before filing failed or was skipped for a landing (S1644, adj 1110); the
// slices were filed anyway. Warning is also present for a clash, which names
// the ork refile command (S1821).
type WakeStep struct {
	State   string   `json:"state"`
	Hash    string   `json:"hash,omitempty"`
	Subject string   `json:"subject,omitempty"`
	Files   int      `json:"files,omitempty"`
	IDs     []string `json:"ids,omitempty"`
	Error   string   `json:"error,omitempty"`
	Warning string   `json:"warning,omitempty"`
}

// WakeResult is the push, tracking, file and refile steps of a wake. A registered
// project always returns all four, including when a step fails. Refile is the
// step after the tracking commit (S1821): its state is off, clash, refiled,
// refused or error, and the state is off when no clash was found.
type WakeResult struct {
	Push     WakeStep `json:"push"`
	Tracking WakeStep `json:"tracking"`
	File     WakeStep `json:"file"`
	Refile   WakeStep `json:"refile"`
}

// RefileParams is a project.refile call (S1821, adj 1158). The project is the
// registered name. It works whether the wake_refile switch is on or off.
type RefileParams struct {
	Project string `json:"project"`
}

// RefileItem is one local ID and the ID it has on origin now. Existing is true
// when origin already held the item's filing key, so nothing was filed.
type RefileItem struct {
	Old      string `json:"old"`
	New      string `json:"new"`
	Existing bool   `json:"existing,omitempty"`
}

// RefileResult is what a project.refile call did (S1821). Clash is false when
// the main checkout has no clash to re-file. Refused lists the causes that stopped
// the refile, and then nothing changed. Otherwise Backup names the branch that
// holds the old main, Refiled and Asks list each old and new ID, Unlinked names
// the references that could not be rewritten, and Hash, Subject and Files
// describe the tracking commit.
type RefileResult struct {
	Clash    bool         `json:"clash"`
	Refused  []string     `json:"refused,omitempty"`
	Backup   string       `json:"backup,omitempty"`
	Refiled  []RefileItem `json:"refiled,omitempty"`
	Asks     []RefileItem `json:"asks,omitempty"`
	Unlinked []string     `json:"unlinked,omitempty"`
	Hash     string       `json:"hash,omitempty"`
	Subject  string       `json:"subject,omitempty"`
	Files    int          `json:"files,omitempty"`
}

// AutoSetParams is an auto.set call: it puts a registered project on the
// autopilot allowlist or takes it off (S1594, *proposed*; adj 1069, adj 1070).
type AutoSetParams struct {
	Project string `json:"project"`
	On      bool   `json:"on"`
}

// AutoPassParams is an auto.pass call (S1646, *proposed*; adj 1111): it runs one
// autopilot pass now. An empty Project runs every project with the switch on; a
// name runs that project alone, whatever its switch.
type AutoPassParams struct {
	Project string `json:"project,omitempty"`
}

// AutoStatusResult is the pass interval and every registered project in registry
// order. Error is the last pass's failure to save the handoff (S1594,
// *proposed*), and only that. Publish is the last build of the dashboard pages
// (S1619, *proposed*; adj 1083), nil before the first build or failed build of
// this daemon.
type AutoStatusResult struct {
	EveryMinutes int           `json:"every_minutes"`
	Projects     []AutoProject `json:"projects"`
	Error        string        `json:"error,omitempty"`
	Publish      *AutoPublish  `json:"publish,omitempty"`
}

// AutoPublish is when the autopilot pass last built the dashboard publish pages
// and how many (S1619, *proposed*; adj 1083). BuiltAt is RFC 3339 UTC and empty
// before the first good build. Error is the last build's failure, empty when it
// built; BuiltAt and Pages then still name the last good build.
type AutoPublish struct {
	BuiltAt string `json:"built_at"`
	Pages   int    `json:"pages"`
	Error   string `json:"error,omitempty"`
}

// AutoProject is a project's switch and its last autopilot pass; auto.set
// returns the switch alone. LastPass is RFC 3339 UTC and is empty before the
// first pass of this daemon. Tracking and Push are WakeStep states, empty when
// the wake call failed outright. Error holds the pass's error text (S1594,
// *proposed*). Started lists the slices the last pass started and Skipped the
// slices it left out, each with its reason (S1617, *proposed*; adj 1068, adj
// 1071). Retried lists the runs the last pass retried or resumed (S1618,
// *proposed*; adj 1070, adj 1086). Drafted lists the slices the spec-ahead step
// applied a draft to (S1619, *proposed*; adj 1083). Free is what the last pass
// left free and why the slices it did not start waited (S1984; adj 1250), nil
// when the pass left no slot free or its refill step returned an error.
// PassStarted is set while a running pass includes the project and has no result
// for it yet, and it is the time that whole pass started, RFC 3339 UTC (S1929;
// adj 1271). The last-pass fields keep the earlier pass's values meanwhile.
type AutoProject struct {
	Name        string     `json:"name"`
	On          bool       `json:"on"`
	LastPass    string     `json:"last_pass,omitempty"`
	PassStarted string     `json:"pass_started,omitempty"`
	Tracking    string     `json:"tracking,omitempty"`
	Push        string     `json:"push,omitempty"`
	Error       string     `json:"error,omitempty"`
	Started     []string   `json:"started,omitempty"`
	Landed      []string   `json:"landed,omitempty"`
	Skipped     []AutoSkip `json:"skipped,omitempty"`
	Retried     []string   `json:"retried,omitempty"`
	Drafted     []string   `json:"drafted,omitempty"`
	Free        *AutoFree  `json:"free,omitempty"`
}

// AutoFree is a project's free cloud and local slots after the last autopilot
// refill, and every slice that did not start with its reason, in walk order
// (S1984; adj 1250).
type AutoFree struct {
	Cloud  int        `json:"cloud"`
	Local  int        `json:"local"`
	Slices []AutoSkip `json:"slices,omitempty"`
}

// AutoSkip is a slice the autopilot pass did not start and why (S1617,
// *proposed*). Findings holds the spec check's findings when the reason is
// `finding` (adj 1454).
type AutoSkip struct {
	filed    []int
	Item     string   `json:"item"`
	Reason   string   `json:"reason"`
	Findings []string `json:"findings,omitempty"`
}

// RelayAnswerParams is an explicitly confirmed external ledger answer. Proposed.
type RelayAnswerParams struct {
	Adj      int    `json:"adj,omitempty"`
	Project  string `json:"project"`
	Run      string `json:"run"`
	Question string `json:"question"`
	Option   string `json:"option,omitempty"`
	Text     string `json:"text,omitempty"`
	By       string `json:"by"`
	Via      string `json:"via"`
}

// RelayAnswerResult preserves ledger success if a secondary adj write fails.
type RelayAnswerResult struct {
	Message string `json:"message"`
}

// ItemParkParams parks or unparks a registered project's item. Proposed wire fields.
type ItemParkParams struct {
	Project string `json:"project"`
	Item    string `json:"item"`
}

// ItemParkResult names the item parked or unparked. Proposed wire field.
type ItemParkResult struct {
	Item string `json:"item"`
}

// ItemMoveParams moves an item before or after another. Proposed wire fields.
type ItemMoveParams struct {
	Project  string `json:"project"`
	Item     string `json:"item"`
	Other    string `json:"other"`
	Position string `json:"position"`
}

// ItemMoveResult reports whether the item's displayed list index changed.
// Proposed wire fields.
type ItemMoveResult struct {
	Item    string `json:"item"`
	Changed bool   `json:"changed"`
}
