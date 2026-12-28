// SPDX-License-Identifier: GPL-3.0-or-later

package slicercli

import (
	"encoding/json"
	"fmt"

	"github.com/squalor-xyz/ork/internal/clirun"
	"github.com/squalor-xyz/ork/internal/runrec"
)

// LogEntry is one entry from slicer log --json --lean.
type LogEntry struct {
	When   string `json:"when"`
	Item   string `json:"item"`
	Action string `json:"action"`
	To     string `json:"to,omitempty"` // the new status of a status, add or retire entry
	Note   string `json:"note"`
	By     string `json:"by"`
}

// ParallelItem is an item in a plan-parallel wave or its unplaced list.
type ParallelItem struct {
	ReleaseTarget string `json:"release_target,omitempty"`
	PlannedWave   int    `json:"planned_wave,omitempty"`
	ID            string `json:"id"`
	Title         string `json:"title"`
	Reason        string `json:"reason,omitempty"`
}

// ParallelPlan follows the recorded plan-parallel output. InFlight elements
// are left raw: the recorded fixture has no elements to establish their shape.
type ParallelPlan struct {
	Next  *NextWave `json:"next,omitempty"`
	Width int       `json:"width"`
	Waves []struct {
		Wave  int            `json:"wave"`
		Items []ParallelItem `json:"items"`
	} `json:"waves"`
	InFlight []json.RawMessage `json:"in_flight"`
	Unplaced []ParallelItem    `json:"unplaced"`
	Blocked  []struct {
		ID        string   `json:"id"`
		WaitingOn []string `json:"waiting_on"`
	} `json:"blocked"`
	Held []struct {
		ID    string   `json:"id"`
		Title string   `json:"title"`
		Flags []string `json:"flags"`
	} `json:"held"`
	Unspecified []struct {
		ID      string   `json:"id"`
		Missing []string `json:"missing"`
	} `json:"unspecified"`
}

// NextWave describes the planned wave selected from slicer's current items.
type NextWave struct {
	ReleaseTarget string         `json:"release_target"`
	Wave          int            `json:"wave"`
	Cap           int            `json:"cap"`
	Deferred      []ParallelItem `json:"deferred"`
}

// ItemDeps is the dependency state from `slicer deps ID --json --lean`.
type ItemDeps struct {
	ID         string   `json:"id"`
	WaitsOn    []string `json:"waits_on"`
	BlockedBy  []string `json:"blocked_by"`
	Dependents []string `json:"dependents"`
}

// OverlapPair is one pair in `slicer deps --overlap`. Shared lists the paths
// both items' files sections name. With --lean, slicer leaves "shared" out of
// a pair that shares nothing, so Shared is nil for that pair.
type OverlapPair struct {
	A      string   `json:"a"`
	B      string   `json:"b"`
	Shared []string `json:"shared,omitempty"`
}

// Overlap is the output of `slicer deps --overlap ID ID... --json --lean`.
type Overlap struct {
	Overlap []OverlapPair `json:"overlap"`
}

// Claim says who started an item.
type Claim struct {
	Owner string `json:"owner"`
	At    string `json:"at"`
}

// Fields are the scored fields of an item. A field the project does not use
// is the zero value. Flags holds the item's flags, among them any hold flag
// such as "needs-owner".
type Fields struct {
	ReleaseTarget string   `json:"release_target"`
	Wave          int      `json:"wave"`
	Flags         []string `json:"flags"`
	Size          string   `json:"size"`
	Key           string   `json:"key"`
	Pass          string   `json:"pass"`
	Importance    int      `json:"importance"`
	Urgency       int      `json:"urgency"`
	Effort        int      `json:"effort"`
	Attempts      int      `json:"attempts"`
	// DiscoveredFrom is the existing item this one was found while working on (S1821).
	DiscoveredFrom string `json:"discovered_from"`
	// Parent is the slice this sliver was carved from, as slicer prints it
	// under fields (S1475).
	Parent string `json:"parent"`
	// Other holds the keys of the fields object that the fields above do not
	// decode, such as trees or cites. Only UnmarshalJSON sets it (S1821).
	Other map[string]json.RawMessage `json:"-"`
}

// fieldKeys are the keys of a fields object that Fields decodes.
var fieldKeys = map[string]bool{"release_target": true, "wave": true, "flags": true, "size": true, "key": true, "pass": true,
	"importance": true, "urgency": true, "effort": true, "attempts": true, "discovered_from": true, "parent": true}

// UnmarshalJSON decodes a fields object into Fields and keeps the keys it does
// not decode in Other (S1821).
func (f *Fields) UnmarshalJSON(b []byte) error {
	type plain Fields
	var decoded plain
	if err := json.Unmarshal(b, &decoded); err != nil {
		return err
	}
	var all map[string]json.RawMessage
	if err := json.Unmarshal(b, &all); err != nil {
		return err
	}
	*f = Fields(decoded)
	f.Other = nil
	for k, v := range all {
		if fieldKeys[k] {
			continue
		}
		if f.Other == nil {
			f.Other = map[string]json.RawMessage{}
		}
		f.Other[k] = v
	}
	return nil
}

// Target reads the release target, falling back to slicer's deprecated pass.
func (f Fields) Target() string {
	if f.ReleaseTarget != "" {
		return f.ReleaseTarget
	}
	return f.Pass
}

// ParentID reads the parent, falling back to the top-level key slicer does
// not print, as Fields.Target does for the release target (S1475).
func (it Item) ParentID() string {
	if it.Fields.Parent != "" {
		return it.Fields.Parent
	}
	return it.Parent
}

// Item is one row of `slicer list --json --lean`.
type Item struct {
	ID         string   `json:"id"`
	Title      string   `json:"title"`
	ShortTitle string   `json:"short_title"`
	Status     string   `json:"status"`
	HasSlice   bool     `json:"has_slice"`
	DependsOn  []string `json:"depends_on"`
	Claim      *Claim   `json:"claim"`
	Fields     Fields   `json:"fields"`
	Notes      []string `json:"notes"`
	Parent     string   `json:"parent,omitempty"` // the slice this sliver was carved from (S62)
}

// FeedbackEntry is one entry of `slicer feedback --json --lean` (S726,
// *proposed*). Item is empty when the entry was taken without an item. Key
// and Tool are the filing key and tool slicer stores (slicer 1.23.0, `_entry`
// in slicer's feedback.py); empty from an older slicer (S1122).
type FeedbackEntry struct {
	At   string `json:"at"`
	Kind string `json:"kind"`
	Text string `json:"text"`
	Item string `json:"item,omitempty"`
	Key  string `json:"key,omitempty"`
	Tool string `json:"tool,omitempty"`
}

// Section is one headed part of a slice spec.
type Section struct {
	Heading string `json:"heading"`
	Body    string `json:"body"`
}

// Spec is the slice spec inside `slicer show ID --json --lean`.
type Spec struct {
	ID          string    `json:"id"`
	Title       string    `json:"title"`
	Lead        []string  `json:"lead"`
	Size        string    `json:"size"`
	TreesPlural bool      `json:"trees_plural"`
	Boundary    string    `json:"boundary"`
	Sections    []Section `json:"sections"`
}

// Detail is the output of `slicer show ID --json --lean`. Spec is nil for an
// item without a slice.
type Detail struct {
	Item
	Slice *Spec    `json:"slice"`
	Paths []string `json:"paths,omitempty"`
}

// GoalRecord is one goal or non-goal.
type GoalRecord struct {
	ID        string `json:"id"`
	Kind      string `json:"kind"`
	Title     string `json:"title"`
	Body      string `json:"body"`
	Status    string `json:"status"`
	Reason    string `json:"reason"`
	Successor string `json:"successor"`
}

// Goals is the output of `slicer goals --json`.
type Goals struct {
	Goals    string `json:"goals"`
	NonGoals string `json:"non_goals"`
	Records  struct {
		Goal    []GoalRecord `json:"goal"`
		NonGoal []GoalRecord `json:"non_goal"`
	} `json:"records"`
}

// Step is one role or subagent step of a relay run.
type Step struct {
	Verdict   string          `json:"verdict,omitempty"`
	WaitingOn string          `json:"waiting_on"`
	Reason    string          `json:"reason"`
	Question  *LedgerQuestion `json:"question"`
	ID        string          `json:"id"`
	Role      string          `json:"role"`
	Agent     string          `json:"agent"`
	Vendor    string          `json:"vendor"`
	Model     string          `json:"model"`
	Reasoning string          `json:"reasoning"`
	Phase     string          `json:"phase"`
	Task      string          `json:"task"`
	Parent    string          `json:"parent"`
	BeganAt   string          `json:"begun_at"`
	UpdatedAt string          `json:"updated_at"`
}

// Counts summarizes a run's steps.
type Counts struct {
	Waiting   int            `json:"waiting"`
	Steps     int            `json:"steps"`
	Running   int            `json:"running"`
	Subagents int            `json:"subagents"`
	Roles     map[string]int `json:"roles"` // counts lane steps only (relay v11); ork does not read it
}

// RelayRun is one run of `slicer relay-run list --json --lean`. Times are
// the RFC 3339 strings slicer prints.
type RelayRun struct {
	ID        string   `json:"id"`
	Items     []string `json:"items"`
	Worktree  string   `json:"worktree"`
	BeganAt   string   `json:"begun_at"`
	UpdatedAt string   `json:"updated_at"`
	State     string   `json:"state"`
	Outcome   string   `json:"outcome"`
	Counts    Counts   `json:"counts"`
	Steps     []Step   `json:"steps"`
}

// SnapshotSchema is the one `slicer snapshot` schema version Snapshot reads.
// Version 2 gives the items, goals and runs parts the shapes of `list --json
// --lean`, `goals --json` and `relay-run list --json --active` (slicer s459).
const SnapshotSchema = 2

// SnapshotPart is one part of one project in a snapshot reply. Value is kept
// raw, so a caller that holds the part's Revision decodes nothing for a part
// that did not change.
type SnapshotPart struct {
	Revision string          `json:"revision"`
	Value    json.RawMessage `json:"value"`
}

// Items decodes an items part, the rows of `slicer list --json --lean`.
func (p SnapshotPart) Items() ([]Item, error) {
	var items []Item
	if err := json.Unmarshal(p.Value, &items); err != nil {
		return nil, fmt.Errorf("snapshot items: decode: %w", err)
	}
	return items, nil
}

// Goals decodes a goals part, the output of `slicer goals --json`.
func (p SnapshotPart) Goals() (*Goals, error) {
	var g Goals
	if err := json.Unmarshal(p.Value, &g); err != nil {
		return nil, fmt.Errorf("snapshot goals: decode: %w", err)
	}
	return &g, nil
}

// RelayRuns decodes a runs part, the output of `slicer relay-run list --json
// --active`.
func (p SnapshotPart) RelayRuns() ([]RelayRun, error) {
	var out struct {
		Runs []RelayRun `json:"runs"`
	}
	if err := json.Unmarshal(p.Value, &out); err != nil {
		return nil, fmt.Errorf("snapshot runs: decode: %w", err)
	}
	return out.Runs, nil
}

// SnapshotProject is one project's answer. Error is set, and Parts is empty,
// when slicer could not read that project.
type SnapshotProject struct {
	Root     string                  `json:"root"`
	Revision string                  `json:"revision"`
	Parts    map[string]SnapshotPart `json:"parts"`
	Error    *clirun.ToolError       `json:"error"`
}

// SnapshotReply is `slicer snapshot --json`. Projects are in the order of the
// roots the call named.
type SnapshotReply struct {
	Schema   int               `json:"snapshot"`
	Slicer   string            `json:"slicer"`
	Contract int               `json:"contract"`
	Projects []SnapshotProject `json:"projects"`
}

// RelayStats is slicer's aggregate output. per_run is deliberately omitted.
// Nullable seconds remain pointers so an absent measurement differs from zero.
type RelayStats struct {
	Since       *string             `json:"since"`
	Runs        RunOutcomes         `json:"runs"`
	Measured    int                 `json:"measured"`
	WallSeconds MedianMax           `json:"wall_seconds"`
	FixRounds   FixRounds           `json:"fix_rounds"`
	Gates       GateStats           `json:"gates"`
	Roles       map[string]RoleTime `json:"roles"`
	OwnerWait   OwnerWait           `json:"owner_wait"`
}

// RelayReportStats keeps the per-run rows separately from the stable stats API.
type RelayReportStats struct {
	RelayStats
	PerRun []RelayRunStats `json:"per_run"`
	// ByModel is nil when slicer prints no by_model key.
	ByModel []RelayModelStats `json:"by_model"`
}

// RelayModelStats is one by_model row of slicer relay-run stats (s518).
type RelayModelStats struct {
	Role      string `json:"role"`
	Vendor    string `json:"vendor"`
	Model     string `json:"model"`
	Steps     int    `json:"steps"`
	Done      int    `json:"done"`
	Fail      int    `json:"fail"`
	GatePass  int    `json:"gate_pass"`
	GateFail  int    `json:"gate_fail"`
	Runs      int    `json:"runs"`
	FirstPass int    `json:"first_pass"`
	FixRounds int    `json:"fix_rounds"`
}

// RelayRunStats is one ended run in slicer relay-run stats.
type RelayRunStats struct {
	ID                string         `json:"id"`
	Items             []string       `json:"items"`
	Worktree          string         `json:"worktree"`
	Outcome           string         `json:"outcome"`
	BeganAt           string         `json:"begun_at"`
	EndedAt           string         `json:"ended_at"`
	WallSeconds       int            `json:"wall_seconds"`
	ImplementerRounds int            `json:"implementer_rounds"`
	FixRounds         int            `json:"fix_rounds"`
	GateRounds        int            `json:"gate_rounds"`
	GateFails         int            `json:"gate_fails"`
	WaitSeconds       int            `json:"wait_seconds"`
	RoleSeconds       map[string]int `json:"role_seconds"`
}

type RunOutcomes struct {
	Total   int `json:"total"`
	Pass    int `json:"pass"`
	Fail    int `json:"fail"`
	Stopped int `json:"stopped"`
	Unended int `json:"unended"`
}

type MedianMax struct {
	Median *int `json:"median"`
	Max    *int `json:"max"`
}

type FixRounds struct {
	Total             int `json:"total"`
	RunsWithAny       int `json:"runs_with_any"`
	RunsWithTwoOrMore int `json:"runs_with_two_or_more"`
}

type GateStats struct {
	Rounds      int `json:"rounds"`
	Fails       int `json:"fails"`
	WithVerdict int `json:"with_verdict"`
	ByProxy     int `json:"by_proxy"`
}

type RoleTime struct {
	Steps         int  `json:"steps"`
	TotalSeconds  int  `json:"total_seconds"`
	MedianSeconds *int `json:"median_seconds"`
}

type OwnerWait struct {
	RunsWithWait  int            `json:"runs_with_wait"`
	TotalSeconds  int            `json:"total_seconds"`
	MedianSeconds *int           `json:"median_seconds"`
	MaxSeconds    *int           `json:"max_seconds"`
	ByWaitingOn   map[string]int `json:"by_waiting_on"`
}

// StepSpec is one `slicer relay-run step` call. Step set updates that step
// of the run; empty it adds a new one. A field left empty is not passed.
type StepSpec struct {
	Step      string
	Role      string
	Agent     string
	Vendor    string
	Model     string
	Reasoning string
	Phase     string // start, wait, done or fail
	WaitingOn string
	Reason    string
	Verdict   string          // pass or fail; with Phase done on a gate step (relay v11)
	Question  *LedgerQuestion // question metadata; use RelayAsk to write it (step has no question flag)
	Task      string
	Parent    string
}

// CheckResult is `slicer check --json`. Problems and Warnings are kept as
// printed. Output is the whole stdout.
type CheckResult struct {
	OK           bool              `json:"ok"`
	StaleRender  []string          `json:"stale_render"`
	OrphanRender []string          `json:"orphan_render"`
	StaleSync    []string          `json:"stale_sync"`
	Problems     []json.RawMessage `json:"problems"`
	Warnings     []json.RawMessage `json:"warnings"`
	Output       string            `json:"-"`
}

// Row is one row of the relay roles matrix. When is the row's condition object
// (size, effort, importance, urgency, well_specified, split, sliver) kept as
// slicer prints it (S261, *proposed*); only a matrix copy reads it.
type Row struct {
	ID        string          `json:"id"`
	Role      string          `json:"role"`
	When      json.RawMessage `json:"when,omitempty"`
	Agent     string          `json:"agent"`
	Vendor    string          `json:"vendor"`
	Model     string          `json:"model"`
	Reasoning string          `json:"reasoning"`
	Note      string          `json:"note"`
}

// RoleChoice is the matrix row `relay-roles recommend` resolved for a role.
// Row is nil for a role no row matches (SelectedBy "unmatched").
type RoleChoice struct {
	Role         string `json:"role"`
	Row          *Row   `json:"row"`
	Alternatives []Row  `json:"alternatives"`
	SelectedBy   string `json:"selected_by"`
}

// Recommendation is `slicer relay-roles recommend ID --json`.
type Recommendation struct {
	ID            string       `json:"id"`
	WellSpecified bool         `json:"well_specified"`
	Split         bool         `json:"split"`
	Sliver        bool         `json:"sliver"`
	Unmatched     []string     `json:"unmatched"`
	Roles         []RoleChoice `json:"roles"`
}

// LedgerQuestion is the latest owner question on a ledger step.
type LedgerQuestion struct {
	ID         string            `json:"id"`
	Title      string            `json:"title"`
	Options    []runrec.Option   `json:"options"`
	Recommend  string            `json:"recommend"`
	Blocker    bool              `json:"blocker"`
	Key        string            `json:"key"`
	Reasoning  string            `json:"reasoning"`
	AskedAt    string            `json:"asked_at"`
	AnsweredAt string            `json:"answered_at"`
	Answer     map[string]string `json:"answer"`
}
