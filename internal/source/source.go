// SPDX-License-Identifier: GPL-3.0-or-later

// Package source is the one interface the TUI, and later the daemon, read
// slicer and adj state through. Direct implements it over the CLI adapters;
// S03 moves the same interface behind the daemon socket.
package source

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/squalor-xyz/ork/internal/adjcli"
	"github.com/squalor-xyz/ork/internal/clirun"
	"github.com/squalor-xyz/ork/internal/registry"
	"github.com/squalor-xyz/ork/internal/runrec"
	"github.com/squalor-xyz/ork/internal/slicercli"
)

// Part names one part of a project's state. Every part is one CLI call,
// except Head, which is one git call.
type Part string

// The parts of a project. Head is the commit HEAD points at, read with
// `git -C PATH rev-parse HEAD` (boundary.git-head).
const (
	Items   Part = "items"
	Deps    Part = "deps"
	Goals   Part = "goals"
	Runs    Part = "runs"
	Open    Part = "open"
	Decided Part = "decided"
	Head    Part = "head"
)

// Fetcher makes the one call a part needs and returns the part's value, typed
// as the matching Snapshot field (Head: a string). A failed call returns an
// error and no value.
type Fetcher interface {
	Fetch(ctx context.Context, p registry.Project, part Part) (any, error)
}

// BatchRequest asks for some parts of one project in a batched read. Have holds
// the revision of the caller's last good value of a part, if it has one.
type BatchRequest struct {
	Project registry.Project
	Parts   []Part
	Have    map[Part]string
}

// BatchPart is one part of one project from a batched read. Revision is the
// part's content revision. Unchanged means Revision equals the one in Have: Value
// is nil and was not decoded. Value is typed as Fetch types it.
type BatchPart struct {
	Value     any
	Err       error
	Revision  string
	Unchanged bool
}

// BatchResult is one project's answer. A non-nil Err fails every part of the
// project, and Parts is then empty.
type BatchResult struct {
	Err   error
	Parts map[Part]BatchPart
}

// Batcher is an optional interface of a Fetcher: it reads several parts of
// several projects with one call (poll.batch-shape, adj 306). The cache finds
// it by type assertion, and a Fetcher without it is read part by part. Only
// Items, Goals and Runs can be batched (poll.snapshot-parts, adj 299). The
// results are in the order of reqs. An error means the whole call failed, and the
// caller reads each part on its own (poll.snapshot-errors, adj 300).
type Batcher interface {
	FetchBatch(ctx context.Context, reqs []BatchRequest) ([]BatchResult, error)
}

// Result is one call's value and its own error. A failed call leaves Value at
// its zero value. ReadAt is when Value was read: a failed call after a good
// read keeps that value and its ReadAt, which makes the result stale.
type Result[T any] struct {
	Value  T
	ReadAt time.Time // zero when no value was ever read
	Err    error
}

// Stale reports a failed call that keeps an earlier good value.
func (r Result[T]) Stale() bool { return r.Err != nil && !r.ReadAt.IsZero() }

func result[T any](v T, err error) Result[T] {
	if err != nil {
		var zero T
		return Result[T]{Value: zero, Err: err}
	}
	return Result[T]{Value: v}
}

// Rebuild is the daemon's own rebuild of a self-host project that opted in
// (S431, *proposed*; adj 464): State is "draining", "released" (S1365), "building" or "failed".
type Rebuild struct {
	State   string   `json:"state"`
	Waiting int      `json:"waiting,omitempty"` // roles and checks that still run
	Held    int      `json:"held,omitempty"`    // runs and spec checks whose next role start is held
	Message string   `json:"message"`           // "rebuild pending: waiting for N roles", or "daemon not rebuilt: ..."
	Output  []string `json:"output,omitempty"`  // a failed build's last lines
}

// Snapshot is what ork shows for one project. Each part has its own error, so
// one failed call does not blank the others. Open and Decided stay empty, with
// no error, for a project whose registry entry has adj false.
type Snapshot struct {
	DaemonBuild  string      // proposed: daemon build from the latest refresh
	SelfHost     bool        // proposed: running build revision exists in the project
	BehindMain   bool        // proposed: local main descends from the running build
	Rebuild      *Rebuild    // S431, *proposed*: the daemon's rebuild of this project while it drains, or after it failed
	RolesRunning bool        // global daemon activity, for the idle restart notice
	VendorsOut   []VendorOut // proposed: vendors the daemon remembers as out (S169); global, not per project
	Unavailable  bool        // proposed: display group for runs without a registered project
	EngineRuns   []EngineRun
	// EngineRunsError is the text of a failed run-store read (adj 703, S234,
	// *proposed*). It is empty when the read worked. EngineRuns then holds what
	// the daemon could list, and a reader does not treat it as a full list.
	EngineRunsError string
	Project         registry.Project
	Items           Result[[]slicercli.Item]
	Deps            Result[[]slicercli.Item]
	Goals           Result[*slicercli.Goals]
	Runs            Result[[]slicercli.RelayRun] // active runs only
	BoardRuns       Result[[]slicercli.RelayRun] // proposed: stale and recently ended runs
	Open            Result[[]adjcli.Record]
	Decided         Result[[]adjcli.Record]
}

// Source reads the state of registered projects.
type Source interface {
	Snapshot(ctx context.Context, p registry.Project) Snapshot
}

// Direct implements Source by calling the adapters.
type Direct struct {
	Slicer slicercli.Client
	Adj    adjcli.Client
	Git    string // git binary; empty means "git" found on PATH
}

// NewDirect returns a Source that calls the given clients.
func NewDirect(s slicercli.Client, a adjcli.Client) *Direct {
	return &Direct{Slicer: s, Adj: a}
}

// Fetch makes the one call part needs and returns its value.
func (d *Direct) Fetch(ctx context.Context, p registry.Project, part Part) (any, error) {
	switch part {
	case Items:
		return d.Slicer.List(ctx, p.Path)
	case Deps:
		return d.Slicer.Deps(ctx, p.Path)
	case Goals:
		return d.Slicer.Goals(ctx, p.Path)
	case Runs:
		return d.Slicer.RelayRuns(ctx, p.Path, true)
	case Open:
		return d.Adj.Inbox(ctx, p.Path)
	case Decided:
		return d.Adj.List(ctx, p.Path, "decided")
	case Head:
		return d.head(ctx, p.Path)
	}
	return nil, fmt.Errorf("unknown part %q", part)
}

// batchParts are the parts one `slicer snapshot` call reads, with the name
// slicer gives each, in the order the call names them.
var batchParts = []struct {
	part Part
	name string
}{{Items, "items"}, {Goals, "goals"}, {Runs, "runs"}}

// FetchBatch reads the requested parts of every project with one `slicer
// snapshot` call. A part whose revision equals the request's Have is not decoded.
func (d *Direct) FetchBatch(ctx context.Context, reqs []BatchRequest) ([]BatchResult, error) {
	asked := map[Part]bool{}
	roots := make([]string, len(reqs))
	for i, r := range reqs {
		roots[i] = r.Project.Path
		for _, part := range r.Parts {
			if snapshotName(part) == "" {
				return nil, fmt.Errorf("part %q cannot be read in a batch", part)
			}
			asked[part] = true
		}
	}
	var names []string
	for _, bp := range batchParts {
		if asked[bp.part] {
			names = append(names, bp.name)
		}
	}
	if len(names) == 0 {
		return make([]BatchResult, len(reqs)), nil
	}
	reply, err := d.Slicer.Snapshot(ctx, roots, names)
	if err != nil {
		return nil, err
	}
	out := make([]BatchResult, len(reqs))
	for i, r := range reqs {
		proj := reply.Projects[i]
		if proj.Error != nil {
			out[i] = BatchResult{Err: proj.Error}
			continue
		}
		res := BatchResult{Parts: make(map[Part]BatchPart, len(r.Parts))}
		for _, part := range r.Parts {
			res.Parts[part] = batchPart(proj, part, r.Have[part])
		}
		out[i] = res
	}
	return out, nil
}

func snapshotName(part Part) string {
	for _, bp := range batchParts {
		if bp.part == part {
			return bp.name
		}
	}
	return ""
}

// batchPart reads one part of a project's snapshot. It decodes the value only
// when its revision differs from have.
func batchPart(proj slicercli.SnapshotProject, part Part, have string) BatchPart {
	name := snapshotName(part)
	sp, ok := proj.Parts[name]
	if !ok {
		return BatchPart{Err: fmt.Errorf("slicer snapshot of %s has no %s part", proj.Root, name)}
	}
	if have != "" && sp.Revision == have {
		return BatchPart{Revision: sp.Revision, Unchanged: true}
	}
	var v any
	var err error
	switch part {
	case Items:
		v, err = sp.Items()
	case Goals:
		v, err = sp.Goals()
	case Runs:
		v, err = sp.RelayRuns()
	}
	if err != nil {
		return BatchPart{Err: err}
	}
	return BatchPart{Value: v, Revision: sp.Revision}
}

// head returns the commit HEAD points at (boundary.git-head). The daemon
// checks committed branches only when this signal changes (landing.merge-detect).
func (d *Direct) head(ctx context.Context, path string) (string, error) {
	bin := d.Git
	if bin == "" {
		bin = "git"
	}
	res, err := clirun.Run(ctx, clirun.Call{Bin: bin, Args: []string{"-C", path, "rev-parse", "HEAD"}})
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(string(res.Stdout)), nil
}

// Snapshot makes the calls at the same time, so a slow call does not delay
// the others, and never fails as a whole. Each call writes only its own field.
func (d *Direct) Snapshot(ctx context.Context, p registry.Project) Snapshot {
	s := Snapshot{Project: p}
	calls := []func(){
		func() { s.Items = result(d.Slicer.List(ctx, p.Path)) },
		func() { s.Deps = result(d.Slicer.Deps(ctx, p.Path)) },
		func() { s.Goals = result(d.Slicer.Goals(ctx, p.Path)) },
		func() { s.Runs = result(d.Slicer.RelayRuns(ctx, p.Path, true)) },
		func() { s.BoardRuns = d.BoardRuns(ctx, p) },
	}
	if p.Adj {
		calls = append(calls,
			func() { s.Open = result(d.Adj.Inbox(ctx, p.Path)) },
			func() { s.Decided = result(d.Adj.List(ctx, p.Path, "decided")) },
		)
	}
	var wg sync.WaitGroup
	for _, call := range calls {
		wg.Add(1)
		go func() {
			defer wg.Done()
			call()
		}()
	}
	wg.Wait()
	return s
}

// EngineRole is the display subset of a role record. Wire fields are proposed.
type EngineRole struct {
	Report    string    `json:"report,omitempty"`   // proposed (S176)
	Tokens    int       `json:"tokens,omitempty"`   // proposed
	CostUSD   float64   `json:"cost_usd,omitempty"` // proposed
	Role      string    `json:"role"`
	Part      string    `json:"part,omitempty"` // proposed (S61): the split part's id, for a part's round
	Round     int       `json:"round"`
	Vendor    string    `json:"vendor"`
	Model     string    `json:"model,omitempty"`
	Effort    string    `json:"effort,omitempty"`
	Step      string    `json:"step,omitempty"`
	StartedAt time.Time `json:"started_at"`
	EndedAt   time.Time `json:"ended_at,omitzero"`
	Exit      string    `json:"exit,omitempty"`

	ShapeRetry bool `json:"shape_retry,omitempty"` // proposed (S275)
}

// EngineFinding is a review finding that is not a fix, as the daemon shows
// it: an owner question that does not block, or later work to offer as a
// slice. N is its one-based place in the run's findings, which the file
// action names. Filed is the id of the slice ork filed from it. Proposed wire
// fields (adj 163).
type EngineFinding struct {
	Scores *runrec.FindingScores `json:"scores,omitempty"`
	Answer string                `json:"answer,omitempty"`
	Key    string                `json:"key,omitempty"`
	N      int                   `json:"n"`
	Kind   string                `json:"kind"`
	Title  string                `json:"title"`
	Ask    *runrec.OwnerQuestion `json:"ask,omitempty"`
	Filed  string                `json:"filed,omitempty"`
}

// VendorOut is a vendor that the daemon remembers as out after a rate limit or
// out of credits, or because the owner marked it (S169, *proposed*). The
// memory lasts until Until, `ork vendor back` or a daemon restart. A mark the
// owner set holds until back, and a daemon restart keeps it (S299); it has no
// Until (the zero time) unless the owner gave an end. Wire fields are proposed.
type VendorOut struct {
	Vendor string    `json:"vendor"`
	Reason string    `json:"reason,omitempty"`
	Since  time.Time `json:"since"`
	Until  time.Time `json:"until,omitzero"`
}

// dayText is t as HH:MM when it falls on the day of ref, as "2 Jan 15:04" on
// another day of the year of ref, and as "2 Jan 2006 15:04" in another year
// (S299). ref is read in the zone of t.
func dayText(t, ref time.Time) string {
	ry, rm, rd := ref.In(t.Location()).Date()
	y, m, d := t.Date()
	switch {
	case y != ry:
		return t.Format("2 Jan 2006 15:04")
	case m != rm || d != rd:
		return t.Format("2 Jan 15:04")
	}
	return t.Format("15:04")
}

// UntilText is when the mark ends, as HH:MM, with the day ("4 Nov 07:12", and
// the year when it is not the year the mark began) when that is not the day it
// began (S299), or "back" for a mark the owner set with no end, which holds until
// `ork vendor back`.
func (v VendorOut) UntilText() string {
	if v.Until.IsZero() {
		return "back"
	}
	return dayText(v.Until, v.Since)
}

// Sentence is how ork status, ork vendor and a run plan say a vendor is out:
// the end first, then when it began and why. A start that is not today names its
// day.
func (v VendorOut) Sentence() string { return v.SentenceAt(time.Now()) }

// SentenceAt is Sentence with the time that counts as today.
func (v VendorOut) SentenceAt(now time.Time) string {
	detail := "since " + dayText(v.Since, now)
	if reason := strings.Join(strings.Fields(v.Reason), " "); reason != "" {
		detail += "; " + reason
	}
	return fmt.Sprintf("%s is out until %s (%s)", v.Vendor, v.UntilText(), detail)
}

// EngineWork is one step of an engine run that is running now: a role round or
// the checks (S235, proposed). Daemon memory only; nothing is written to run.json.
type EngineWork struct {
	What         string    `json:"what"`                    // "implementer round 2", "checks"
	Since        time.Time `json:"since"`                   // when the step started
	LastOutput   time.Time `json:"last_output,omitzero"`    // the last sign of life from a role; absent for a check and before the first
	SleptSeconds int       `json:"slept_seconds,omitempty"` // seconds the machine slept since Since
}

// EngineCheck is the newest check row of an engine run (S285, proposed): the
// command that ran, so a status says whether the round command or the full
// command ran last.
type EngineCheck struct {
	Round   int    `json:"round"`
	Command string `json:"command"`
	OK      bool   `json:"ok"`
	Log     string `json:"log,omitempty"`
}

// Text is the line `ork status` and the TUI run pane show for the check
// (S325, proposed): the command, its result and the round. Terminal controls in
// the command are taken out.
func (c EngineCheck) Text() string {
	prefix, command, suffix := c.Parts()
	return prefix + command + suffix
}

// Parts splits Text into the label before the command, the command with its
// terminal controls taken out, and the result and round after it, so a narrow
// view can cut the command and keep the result (S325, proposed).
func (c EngineCheck) Parts() (prefix, command, suffix string) {
	result := "red"
	if c.OK {
		result = "ok"
	}
	return "last check: ", runrec.PlainText(c.Command), fmt.Sprintf(" (%s, round %d)", result, c.Round)
}

// EngineRun is the daemon's display of one engine run. Wire fields are proposed.
type EngineRun struct {
	ReleaseTarget    string                `json:"release_target,omitempty"`
	PlannedWave      int                   `json:"planned_wave,omitempty"`
	HumanChecks      []runrec.HumanCheck   `json:"human_checks,omitempty"`    // proposed (S318): marks retained after approval, with original check indexes
	LastCheck        *EngineCheck          `json:"last_check,omitempty"`      // proposed (S285): the newest check row, so a status names the command that ran
	ShapeRetry       bool                  `json:"shape_retry,omitempty"`     // proposed (S275): automatic retry active
	ResumeWaiting    bool                  `json:"resume_waiting,omitempty"`  // proposed (S274, adj 177): a paused run whose answer or retry waits for a slot
	ResumeQueuedAt   time.Time             `json:"resume_queued_at,omitzero"` // queue time of the stored resume (S449)
	StopAfter        string                `json:"stop_after,omitempty"`      // proposed: per-run stop point (S177)
	Dismissed        bool                  `json:"dismissed,omitempty"`       // retained for an open run pane; hidden from lists
	Findings         []EngineFinding       `json:"findings,omitempty"`        // proposed: owner and later findings (adj 163)
	Card             *runrec.ApprovalCard  `json:"card,omitempty"`            // proposed: the approval card of an awaiting-approval run (S118)
	Question         *runrec.OwnerQuestion `json:"question,omitempty"`
	LiveUsageKnown   bool                  `json:"live_usage_known,omitempty"` // proposed: current attempt reported usage
	UsageKnown       bool                  `json:"usage_known,omitempty"`      // proposed: includes reported zero usage
	TailTruncated    bool                  `json:"tail_truncated,omitempty"`   // proposed: older memory-only text was dropped
	Tail             string                `json:"tail,omitempty"`             // proposed: daemon memory only
	Tokens           int                   `json:"tokens,omitempty"`           // proposed: run total including live attempt
	CostUSD          float64               `json:"cost_usd,omitempty"`         // proposed: completed rounds only
	Key              string                `json:"key,omitempty"`              // proposed: pending question decision key
	Unavailable      bool                  `json:"unavailable,omitempty"`      // proposed: no engine or owner actions
	Error            string                `json:"error,omitempty"`            // proposed: daemon memory only
	Activity         []int                 `json:"activity,omitempty"`         // proposed: current role stream events, ten 30 s buckets
	Working          []EngineWork          `json:"working,omitempty"`          // proposed: daemon memory only; the roles and checks running now (S235)
	Worktree         string                `json:"worktree,omitempty"`
	Branch           string                `json:"branch,omitempty"`
	Merged           *bool                 `json:"merged,omitempty"`         // nil: unknown
	Landed           bool                  `json:"landed,omitempty"`         // proposed: ork landed the slice on the base branch (S119)
	CleanupFailed    string                `json:"cleanup_failed,omitempty"` // proposed: why the cleanup after a landing failed (S119)
	Cleaned          bool                  `json:"cleaned,omitempty"`        // proposed: the worktree and branch are gone (S95)
	WorktreeGone     bool                  `json:"worktree_gone,omitempty"`  // proposed: a committed run's worktree path no longer exists, so the cleanup skips git worktree remove (S153)
	Roles            []EngineRole          `json:"roles,omitempty"`
	ID               string                `json:"id"`
	Item             string                `json:"item"`
	Parent           string                `json:"parent,omitempty"`
	Chain            string                `json:"chain,omitempty"`
	SliverIndex      int                   `json:"sliver_index,omitempty"`
	SliverCount      int                   `json:"sliver_count,omitempty"`
	ReviewEachSliver bool                  `json:"review_each_sliver,omitempty"` // *proposed* (S1601): each sliver of the chain runs its own review and gate
	State            string                `json:"state"`
	Wait             string                `json:"wait,omitempty"`
	VendorWait       string                `json:"vendor_wait,omitempty"` // proposed: the vendor whose slot a round of this run waits for (S169); daemon memory only
	LandFixes        int                   `json:"land_fixes,omitempty"`  // proposed: fix rounds a red landing re-check has had; a second approval follows (S238)
	Pending          string                `json:"pending,omitempty"`     // paused runrec pending kind (ui.pending-kind)
	Blocker          bool                  `json:"blocker,omitempty"`     // S1985, *proposed*: a paused question that holds work while work has stalled
	Denials          []string              `json:"denials,omitempty"`     // distinct denial texts in first-seen order, with " xN" for repeats
	RelayRun         string                `json:"relay_run,omitempty"`
	Wave             string                `json:"wave,omitempty"`      // proposed (S222): the wave the run was started in, so the TUI can tell which runs share one
	WaveName         string                `json:"wave_name,omitempty"` // proposed (S326): the saved wave's name, a label and not an id
	CreatedAt        time.Time             `json:"created_at"`
	WaitStartedAt    time.Time             `json:"wait_started_at,omitzero"` // entry into awaiting-approval or paused (S138)
	UpdatedAt        time.Time             `json:"updated_at,omitzero"`

	// Lineup is the run's planned rows by role, copied from the record: the first
	// entry of a role is the primary, the rest its fallbacks. The TUI shows the
	// plan on a queued role's row (S267, proposed, ui.queued-plan-source).
	Lineup map[string][]runrec.LineupEntry `json:"lineup,omitempty"`
}

// DenialsText formats at most three denials and counts any remaining entries.
func DenialsText(denials []string) string {
	if len(denials) <= 3 {
		return strings.Join(denials, ", ")
	}
	return fmt.Sprintf("%s and %d more", strings.Join(denials[:3], ", "), len(denials)-3)
}

// Superseded reports a stopped run replaced by a newer engine run of its slice.
// The caller supplies runs for a single project. Ledger runs do not participate.
func (r EngineRun) Superseded(runs []EngineRun) bool {
	if r.State != runrec.StateStopped {
		return false
	}
	for _, newer := range runs {
		if newer.Item == r.Item && newer.CreatedAt.After(r.CreatedAt) {
			return true
		}
	}
	return false
}

// Section is the proposed shared classification for status and the Overview.
type Section int

const (
	SectionHidden Section = iota
	SectionNeeds
	SectionRunning
)

// Section classifies a run among runs for a single project.
func (r EngineRun) Section(runs []EngineRun) Section {
	if r.Dismissed {
		return SectionHidden
	}
	if r.Unavailable {
		return SectionNeeds
	}
	if r.Dismissed || r.State == runrec.StateCommitted || r.Superseded(runs) {
		return SectionHidden
	}
	if r.State == runrec.StatePaused && r.ResumeWaiting {
		// The owner has answered or retried; the run waits for a slot, not for
		// the owner (S274, adj 177).
		return SectionRunning
	}
	if r.Pending == "permission" {
		return SectionNeeds
	}
	switch r.State {
	case runrec.StateAwaitingApproval, runrec.StatePaused, runrec.StateStopped:
		return SectionNeeds
	default:
		return SectionRunning
	}
}

// BoardReader supplies proposed board data without adding a cached Part.
type BoardReader interface {
	BoardRuns(context.Context, registry.Project) Result[[]slicercli.RelayRun]
}

// BoardRuns keeps stale runs and a coarse hour of ended runs. The UI applies
// the exact cutoff with its injected render clock.
func (d *Direct) BoardRuns(ctx context.Context, p registry.Project) Result[[]slicercli.RelayRun] {
	runs, err := d.Slicer.RelayRuns(ctx, p.Path, false)
	if err != nil {
		return result[[]slicercli.RelayRun](nil, err)
	}
	cutoff := time.Now().Add(-time.Hour)
	var kept []slicercli.RelayRun
	for _, r := range runs {
		at, e := time.Parse(time.RFC3339Nano, r.UpdatedAt)
		if r.State == "stale" || (r.State == "ended" && e == nil && !at.Before(cutoff)) {
			kept = append(kept, r)
		}
	}
	return result(kept, nil)
}

// UnavailableReader supplies display-only groups without registry entries.
// These snapshots have no project data to poll or refresh.
type UnavailableReader interface {
	UnavailableProjects(context.Context) ([]Snapshot, error)
}

// RemovedProjectHelp gives the recovery steps for a display-only run group.
func RemovedProjectHelp(name string) string {
	return fmt.Sprintf("No actions: project %q is not registered. Re-add it with ork projects add PATH --name %s, then run ork daemon restart.", name, name)
}

// OpenFindings lists the unresolved findings that the owner can act on: an
// unfiled later finding and an unanswered owner finding of a run that is not
// unavailable, landed, dismissed or superseded. ork status prints each one, so
// the list matches the count (S240, proposed).
func (r EngineRun) OpenFindings(runs ...EngineRun) []EngineFinding {
	if r.Unavailable || r.Landed || r.Dismissed || r.Superseded(runs) {
		return nil
	}
	var open []EngineFinding
	for _, f := range r.Findings {
		if (f.Kind == runrec.FindingLater && f.Filed == "") || (f.Kind == runrec.FindingOwner && f.Answer == "") {
			open = append(open, f)
		}
	}
	return open
}

// FindingNeeds counts unresolved findings that the owner can act on.
func (r EngineRun) FindingNeeds(runs ...EngineRun) int {
	return len(r.OpenFindings(runs...))
}
