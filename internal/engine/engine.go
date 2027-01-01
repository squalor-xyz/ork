// SPDX-License-Identifier: GPL-3.0-or-later

package engine

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/squalor-xyz/ork/internal/adjcli"
	"github.com/squalor-xyz/ork/internal/clirun"
	"github.com/squalor-xyz/ork/internal/feedbackinbox"
	"github.com/squalor-xyz/ork/internal/registry"
	"github.com/squalor-xyz/ork/internal/roles"
	"github.com/squalor-xyz/ork/internal/runrec"
	"github.com/squalor-xyz/ork/internal/slicercli"
)

// DefaultPauseRound is the first red round that needs the owner's OK.
const DefaultPauseRound = 3

// runIDTries is how many run ids New tries when the run directory exists.
const runIDTries = 8

// CheckOutput is the result of the project's check command.
type CheckOutput struct {
	OK       bool
	Output   string
	TimedOut bool // the command ran out of time (S239: a timeout is not run again)
	// MissingTool is the command a check could not find (exit 127), S1641,
	// *proposed*. A check with it set pauses; it does not spend a round.
	MissingTool string
	// ExitCode is the exit status of a command that exited non-zero, and 0
	// otherwise (S1151). A round check with 2 may ask for the check command.
	ExitCode int
}

// CheckFunc runs the project's check command in dir.
type CheckFunc func(ctx context.Context, dir, command string, timeout time.Duration) (CheckOutput, error)

// VerifyFunc is the static check of a check command in dir (VerifyCheck).
type VerifyFunc func(ctx context.Context, dir, command string) []string

// Proc looks at and kills process groups. The engine uses it only on the
// process groups its own run records name (engine.restart).
type Proc interface {
	Alive(pgid int) bool
	Kill(pgid int) error
}

// Deps are what an Engine calls out to.
type Deps struct {
	Adj            adjcli.Client
	Runner         Runner
	Slicer         slicercli.Client
	GitBin         string // empty means "git"
	GoBin          string // empty means "go"
	Store          *runrec.Store
	StateDir       string     // the ork state directory publish filings work in; empty makes a filing return an error and write nothing
	Check          CheckFunc  // nil means RunCheck
	Verify         VerifyFunc // nil means VerifyCheck (S295, *proposed*)
	Proc           Proc       // nil means the operating system's
	Now            func() time.Time
	Sleep          func(ctx context.Context, d time.Duration) error // nil sleeps for real
	Backoff        []time.Duration                                  // locked-retry delays; nil means runrec.DefaultBackoff
	RandHex        func() string                                    // eight hex digits for run ids; nil is random
	HeartbeatEvery time.Duration                                    // 0 means heartbeatInterval
	HungAfter      time.Duration                                    // 0 means DefaultHungAfter; negative turns the hung-role watchdog off
	NoPGIDAfter    time.Duration                                    // 0 means DefaultNoPGIDAfter
	ProcessAlive   func(pgid int) bool                              // nil means process groups are always alive
	MaxRounds      int                                              // first pause after this red round; 0 means DefaultPauseRound
	Landings       *Landings                                        // one landing per project at a time; nil means one shared by the process
	Vendors        *Vendors                                         // the per-vendor slot cap and vendor-out memory (S169); nil means no cap and no memory
	Wake           *Wake                                            // the sleep detector (S235); nil means sleep is not detected
	Project        func(name string) (registry.Project, bool)       // the registered project a tool feedback entry names (S387, *proposed*); nil resolves nothing, so the run's own project is used
	Hold           *Hold                                            // holds new role starts while the daemon drains for a rebuild (S431, *proposed*); nil holds nothing
	LookPath       func(name string) (string, error)                // finds a vendor's helper binary before its round starts (adj 1202); nil means no helper preflight
	RefileTools    RefileTools                                      // the slicer and adj calls a refile makes (S1821); nil means the slicer and adj CLIs
	Inbox          *feedbackinbox.Store                             // the feedback inbox tool feedback is staged in (S2098, *proposed*); nil stages nothing and reports an error
	FileAnswers    func() bool                                      // whether ork files answers in adj (S2142); nil means on

	// Behind reports whether the running ork binary is behind main for the
	// project (S598, *proposed*; adj 591); nil means not behind.
	Behind func(ctx context.Context, p registry.Project) bool
}

// behind reports whether the running ork binary is behind main for p. A nil
// Behind means not behind.
func (d Deps) behind(ctx context.Context, p registry.Project) bool {
	return d.Behind != nil && d.Behind(ctx, p)
}

func (d Deps) now() time.Time {
	if d.Now != nil {
		return d.Now().UTC()
	}
	return time.Now().UTC()
}

func (d Deps) gitBin() string {
	if d.GitBin != "" {
		return d.GitBin
	}
	return "git"
}

func (d Deps) goBin() string {
	if d.GoBin != "" {
		return d.GoBin
	}
	return "go"
}

func (d Deps) maxRounds() int {
	if d.MaxRounds > 0 {
		return d.MaxRounds
	}
	return DefaultPauseRound
}

func (d Deps) proc() Proc {
	if d.Proc != nil {
		return d.Proc
	}
	return osProc{}
}

func (d Deps) randHex() string {
	if d.RandHex != nil {
		return d.RandHex()
	}
	b := make([]byte, 4)
	rand.Read(b)
	return hex.EncodeToString(b)
}

// Config starts one slice run.
type Config struct {
	StopAfter string
	Project   registry.Project
	Item      string
	Lineup    map[string][]runrec.LineupEntry // by role; the gate defaults to the reviewer's
	Budgets   registry.Budgets
	Wave      string
	WaveName  string // proposed (S215): the saved wave's name; a label, not an id
	Queued    bool   // create the run in state queued; Dequeue moves it to setup
	// After lists the items whose runs must land before this queued run starts
	// (S342, *proposed*; adj 477). The daemon holds the run; the engine only keeps it.
	After []string
	// Decisions is the "Owner decisions" paragraph that a spec check recorded
	// in the main checkout's spec of the item (S116). The run keeps it and
	// gives it to every role, because its worktree lacks the edit.
	Decisions string
	// Split makes the run a split: a lead and parts in one worktree (S61,
	// *proposed*). The lineup then needs a part chain beside the lead's, which is
	// the implementer chain.
	Split bool
	// Worktree and Branch override the patterns filled from Item. Empty keeps
	// the pattern. A sliver sets them to the parent's (S62, record 124).
	Worktree    string
	Branch      string
	Parent      string // the slice this sliver was carved from
	Chain       string // set for a sliver of `ork run PARENT --slivers`; empty for a lone sliver
	SliverIndex int
	SliverCount int
	// ReviewEachSliver gives each sliver of a chain its own review and gate
	// (adj 1066). False is the batched default (adj 1064).
	ReviewEachSliver bool
	// LocalTrial is the trial size this run was planned under (S2211); empty
	// for a normal run.
	LocalTrial string
}

// Engine runs one slice. The methods that move it (Run, Approve, Reject,
// Answer, Retry, Stop, Reconcile) run one at a time; Snapshot may be called
// at any moment.
type Engine struct {
	activity       sync.Map // role name -> *activityRing
	heartbeatEvery time.Duration
	mu             sync.Mutex
	fileMu         sync.Mutex // one filing of a later finding at a time
	d              Deps
	proj           registry.Project
	run            *runrec.Run
	wr             runrec.Writer
	noted          string      // the checks note written for an approval (guarded by mu)
	checkVerified  bool        // setup verified the check command of this engine, so implement need not (S295; guarded by mu)
	vendorWait     vendorWaits // the vendors whose slot a round waits for (S169); own lock, because Run holds mu
	holdWait       holdWaiting // the role starts that wait for the rebuild hold (S431); own lock, because Run holds mu
	landWait       holdWaiting // the landings that wait for the project's slot (S784); own lock, because Run holds mu
	work           workings    // the roles and checks that run now (S235); own lock, because Run holds mu
	localMu        sync.Mutex  // protects the lifetime reservation, independently of e.mu
	localRelease   func()
	localRoles     *Vendors // one local role at a time under RESERVED-ONE; nil for frontier-primary runs
}

func newEngine(d Deps, proj registry.Project, run *runrec.Run) *Engine {
	e := &Engine{d: d, heartbeatEvery: d.HeartbeatEvery, proj: proj, run: run, wr: runrec.Writer{Sink: run, Now: d.now, Sleep: d.Sleep, Backoff: d.Backoff}}
	if IsLocalRun(run.Snapshot().Lineup) {
		e.localRoles = NewVendors(map[string]int{"reserved-role": 1})
	}
	return e
}

// LocalPrimary is fixed by the admitted lineup and survives fallback/reload.
func (e *Engine) LocalPrimary() bool { return e.localRoles != nil }

func (e *Engine) HasLocalReservation() bool {
	e.localMu.Lock()
	defer e.localMu.Unlock()
	return e.localRelease != nil
}

// TryReserveLocal is used under the daemon's admission lock. Frontier-primary
// runs need no reservation. A queued local run changes no state on failure.
func (e *Engine) TryReserveLocal() bool {
	if !e.LocalPrimary() {
		return true
	}
	e.localMu.Lock()
	defer e.localMu.Unlock()
	if e.localRelease != nil {
		return true
	}
	vendor := e.Snapshot().Lineup[RoleImplementer][0].Vendor
	release, ok := e.d.Vendors.TryAcquire(vendor)
	if ok {
		e.localRelease = release
	}
	return ok
}

func (e *Engine) reserveLocal(ctx context.Context) error {
	if !e.LocalPrimary() || e.HasLocalReservation() {
		return nil
	}
	vendor := e.Snapshot().Lineup[RoleImplementer][0].Vendor
	release, waited, err := e.d.Vendors.AcquireWait(ctx, vendor, func() { e.vendorWait.add(vendor, 1) })
	if waited {
		e.vendorWait.add(vendor, -1)
	}
	if err != nil {
		return err
	}
	e.localMu.Lock()
	if e.localRelease == nil {
		e.localRelease = release
		release = nil
	}
	e.localMu.Unlock()
	if release != nil {
		release()
	}
	return nil
}

// ReleaseLocal is called after terminal work or daemon shutdown has joined all
// roles. Approval waits and pauses give the slot back (adj 1341 supersedes adj
// 242); cloud fallback rounds and fix rounds keep it.
func (e *Engine) ReleaseLocal() {
	e.localMu.Lock()
	release := e.localRelease
	e.localRelease = nil
	e.localMu.Unlock()
	if release != nil {
		release()
	}
}

// releaseLocalIfWaiting gives the slot back when the run is final, waits for
// approval or is paused (adj 1341, S2139). A queued run holds none.
func (e *Engine) releaseLocalIfWaiting() {
	switch state := e.Snapshot().State; {
	case runrec.IsFinal(state), state == runrec.StateAwaitingApproval, state == runrec.StatePaused:
		e.ReleaseLocal()
	}
}

func (e *Engine) acquireRoleSlot(ctx context.Context, vendor string, onWait func()) (func(), bool, error) {
	if IsLocalVendor(vendor) && e.LocalPrimary() {
		if err := e.reserveLocal(ctx); err != nil {
			return nil, false, err
		}
		return e.localRoles.AcquireWait(ctx, "reserved-role", onWait)
	}
	return e.d.Vendors.AcquireWait(ctx, vendor, onWait)
}

// worktreePath is the project's worktree pattern with its item placeholders filled, relative
// to the project directory unless it is absolute (git.worktrees).
func worktreePath(p registry.Project, id string) string {
	pattern := p.WorktreePattern
	if pattern == "" {
		pattern = ".worktrees/{id}"
	}
	pattern = registry.FillPattern(pattern, id)
	if filepath.IsAbs(pattern) {
		return filepath.Clean(pattern)
	}
	return filepath.Join(p.Path, pattern)
}

func branchName(p registry.Project, id string) string {
	pattern := p.BranchPattern
	if pattern == "" {
		pattern = "{id}"
	}
	return registry.FillPattern(pattern, id)
}

// lineup returns the primary entry for a role. The gate is the resumed
// reviewer, so it defaults to the reviewer's entry.
func lineup(l map[string][]runrec.LineupEntry, role string) (runrec.LineupEntry, bool) {
	if e := l[role]; len(e) > 0 {
		return e[0], true
	}
	if role == RoleGate {
		return lineup(l, RoleReviewer)
	}
	return runrec.LineupEntry{}, false
}

// gateFailPrewalk walks rec.Roles[GateFrom:ChainFrom] for implementer gate
// FAILs only. It returns the reached row and the FAIL count per row. Vendor
// fallbacks move only the search cursor, so they are forgotten; the reached
// row never moves down.
func gateFailPrewalk(rec runrec.Record, entries []runrec.LineupEntry) (int, map[int]int) {
	from := min(max(rec.GateFrom, 0), len(rec.Roles))
	to := min(max(rec.ChainFrom, 0), len(rec.Roles))
	if from > to {
		from = to
	}
	reached, cursor := 0, 0
	counts := map[int]int{}
	for _, record := range rec.Roles[from:to] {
		if record.Role != RoleImplementer {
			continue
		}
		find := func(start int) int {
			for j := start; j < len(entries); j++ {
				if record.Vendor == entries[j].Vendor && record.Model == entries[j].Model && record.Effort == entries[j].Effort {
					return j
				}
			}
			return -1
		}
		j := find(cursor)
		if j < 0 {
			j = find(reached)
		}
		if j < 0 {
			continue
		}
		if fallbackExit(ExitClass(record.Exit)) {
			cursor = nextEntry(entries, j, ExitClass(record.Exit))
		} else if record.GateFail {
			counts[j]++
			if counts[j] == 2 {
				reached = nextCloudEntry(entries, j)
				cursor = reached
			} else {
				cursor = j
			}
		} else {
			cursor = j
		}
	}
	return reached, counts
}

// currentEntry derives the sticky row from the role history. A failed row
// advances the chain; a successful row stays selected for later rounds.
// A gate with no history follows the reviewer's current row when its lineup
// is empty or a copy of the reviewer's. Its own records take precedence.
// If its first record matches the reviewer seed, walk from that seed so a
// repeated entry cannot send the gate back through earlier failed rows.
// Walking forward through records distinguishes identical lineup entries.
// Records before rec.ChainFrom are not walked: a retry that starts a fresh
// round sets it, so the chain restarts at the first entry (S255, *proposed*).
// A gate that ork passed in code is no lineup row and is not walked (S1552,
// *proposed*).
// Two gate FAILs on one implementer row move the chain to the next cloud row
// (S1530, adj 1058, adj 1059). A retry at a rounds pause keeps the row that
// gate FAILs reached, and each row's count (adj 1074): records from GateFrom
// up to ChainFrom are pre-walked for gate FAILs only.
// A gate after a fix round with a LineupGateFix chain walks gateEntries over its
// own records of rounds after the first only, with no reviewer seed, so a round
// 1 gate does not keep it on a Gate row (adj 1052). round is read for the gate
// only.
func currentEntry(rec runrec.Record, role string, round int) int {
	entries := rec.Lineup[role]
	cur := 0
	roles := slices.DeleteFunc(slices.Clone(rec.Roles[min(max(rec.ChainFrom, 0), len(rec.Roles)):]), func(r runrec.RoleRecord) bool {
		return r.Vendor == gateInCodeVendor && r.Model == gateInCodeModel
	})
	if role == RoleGate && round > 1 && len(rec.Lineup[LineupGateFix]) > 0 {
		entries = gateEntries(rec, round)
		roles = slices.DeleteFunc(roles, func(r runrec.RoleRecord) bool { return r.Role == RoleGate && r.Round <= 1 })
	} else if role == RoleGate && (len(entries) == 0 || slices.Equal(entries, rec.Lineup[RoleReviewer])) {
		entries = rec.Lineup[RoleReviewer]
		seed := currentEntry(rec, RoleReviewer, round)
		firstGate := slices.IndexFunc(roles, func(record runrec.RoleRecord) bool { return record.Role == RoleGate })
		if firstGate < 0 {
			cur = seed
		} else if seed < len(entries) {
			first, entry := roles[firstGate], entries[seed]
			if first.Vendor == entry.Vendor && first.Model == entry.Model && first.Effort == entry.Effort {
				cur = seed
			}
		}
	}
	exhausted := map[string]bool{}
	gateFails := map[int]int{} // implementer row index to its gate FAILs
	if role == RoleImplementer {
		cur, gateFails = gateFailPrewalk(rec, entries)
	}
	for _, record := range roles {
		if record.Role != role {
			continue
		}
		if record.Exit == string(ExitOutOfCredits) {
			exhausted[record.Vendor] = true
		}
		matched := false
		for j := cur; j < len(entries); j++ {
			entry := entries[j]
			if record.Vendor == entry.Vendor && record.Model == entry.Model && record.Effort == entry.Effort {
				cur = j
				if fallbackExit(ExitClass(record.Exit)) {
					cur = nextEntry(entries, j, ExitClass(record.Exit))
				} else if role == RoleImplementer && record.GateFail {
					gateFails[j]++
					if gateFails[j] == 2 {
						cur = nextCloudEntry(entries, j)
					}
				}
				matched = true
				break
			}
		}
		// Lost attempts may lack row identity; retry them at the current row.
		if !matched && record.Exit != "lost" {
			// Other incompatible history exhausts the chain instead of replaying it.
			return len(entries)
		}
	}
	for cur < len(entries) && exhausted[entries[cur].Vendor] {
		cur++
	}
	return cur
}

// New checks the contract, resolves permissions and creates the run record in
// the setup state (the queued state when cfg.Queued is set). It changes nothing in the project.
func New(ctx context.Context, d Deps, cfg Config) (*Engine, error) {
	if cfg.Item == "" {
		return nil, errors.New("no slice id")
	}
	if d.Store == nil || d.Runner == nil {
		return nil, errors.New("engine needs a run store and a runner")
	}
	for _, role := range []string{RoleImplementer, RoleReviewer} {
		if _, ok := lineup(cfg.Lineup, role); !ok {
			return nil, fmt.Errorf("the lineup has no %s", role)
		}
	}
	roleList := []string{RoleImplementer, RoleReviewer, RoleGate}
	if _, ok := lineup(cfg.Lineup, RoleUI); ok {
		roleList = append(roleList, RoleUI)
	}
	if cfg.Split {
		// The lead has the implementer's chain; the parts need their own (S61).
		if _, ok := lineup(cfg.Lineup, RolePart); !ok {
			return nil, fmt.Errorf("the lineup has no %s", RolePart)
		}
		roleList = append(roleList, RolePart)
	}
	for _, role := range roleList {
		if _, err := ResolvePermission(cfg.Project, role); err != nil {
			return nil, err
		}
	}
	// A project whose pin differs from what its slicer serves fails here with
	// slicer's contract_mismatch error, which names both versions.
	contract, err := d.Slicer.ReadContract(ctx, cfg.Project.Path)
	if err != nil {
		return nil, fmt.Errorf("slicer ai relay --json: %w", err)
	}
	version, err := roles.CheckContractLine("Contract: " + contract.Contract)
	if err != nil {
		return nil, err
	}
	if err := contract.Validate(); err != nil {
		return nil, fmt.Errorf("slicer ai relay --json: %w", err)
	}
	// A project with adj on is checked the same way, before any other adj
	// read and before the run record exists (adj 97, *proposed*).
	if cfg.Project.Adj {
		got, err := d.Adj.Contract(ctx, cfg.Project.Path)
		if err != nil {
			return nil, fmt.Errorf("adj contract --json: %w", err)
		}
		if err := roles.CheckAdjContract(got.Contract, got.Version, got.Pinned); err != nil {
			return nil, err
		}
	}
	ledgerRoles := map[string]string{}
	for _, role := range append(roles.Names(), "orchestrator") {
		if role == RoleSpecDraft {
			continue // a draft is no step of a run, and the contract has no ledger role for it (S179)
		}
		ledgerRoles[role] = contract.LedgerRole(role)
	}
	// The contract has no lead and no part: the ledger records both as
	// implementers, a part's step under the lead's (S61, *proposed*).
	ledgerRoles[RoleLead] = ledgerRoles[RoleImplementer]
	ledgerRoles[RolePart] = ledgerRoles[RoleImplementer]
	// Nor a helper: it is part of the implementer's round (S1921).
	ledgerRoles[RoleHelp] = ledgerRoles[RoleImplementer]
	copied := map[string][]runrec.LineupEntry{}
	for role, entries := range cfg.Lineup {
		copied[role] = append([]runrec.LineupEntry(nil), entries...)
	}
	stamp := d.now().Format("20060102-150405")
	state := runrec.StateSetup
	if cfg.Queued {
		state = runrec.StateQueued
	}
	budgets := cfg.Project.Budgets
	if cfg.Budgets.Minutes != 0 {
		budgets.Minutes = cfg.Budgets.Minutes
	}
	if cfg.Budgets.Tokens != 0 {
		budgets.Tokens = cfg.Budgets.Tokens
	}
	worktree, branch := cfg.Worktree, cfg.Branch
	if worktree == "" {
		worktree = worktreePath(cfg.Project, cfg.Item)
	}
	if branch == "" {
		branch = branchName(cfg.Project, cfg.Item)
	}
	// The project's ref bundle is read before the run record exists, so a file
	// that cannot be read fails the launch with no run left behind (S1420; adj
	// 1014, roles.reference-bundle).
	bundle := make(map[string][]byte, len(cfg.Project.RefBundle))
	for _, path := range cfg.Project.RefBundle {
		data, err := os.ReadFile(path)
		if err != nil {
			return nil, fmt.Errorf("ref bundle %s: %w", path, err)
		}
		bundle[path] = data
	}
	// The same holds for a path the slice cites that does not exist (adj 1029).
	if err := CheckCitedPaths(ctx, d, cfg.Project.Path, cfg.Item, worktree); err != nil {
		return nil, err
	}
	// A run directory that already exists means two runs drew the same suffix in
	// the same second: draw a new suffix and try again (S654, adj 657).
	var run *runrec.Run
	for range runIDTries {
		run, err = d.Store.Create(runrec.Record{
			ID: "ork-" + stamp + "-" + d.randHex(), StopAfter: cfg.StopAfter, Wave: cfg.Wave, WaveName: cfg.WaveName, After: slices.Clone(cfg.After), Project: cfg.Project.Name, Item: cfg.Item,
			Parent: cfg.Parent, Chain: cfg.Chain, SliverIndex: cfg.SliverIndex, SliverCount: cfg.SliverCount, ReviewEachSliver: cfg.ReviewEachSliver,
			Worktree: worktree, Branch: branch,
			Split: cfg.Split, Contract: version, GateCriteria: contract.Gate.Criteria, LedgerRoles: ledgerRoles, State: state, Round: 1, Lineup: copied, Budgets: budgets, Decisions: cfg.Decisions, LocalTrial: cfg.LocalTrial,
		})
		if !errors.Is(err, os.ErrExist) {
			break
		}
	}
	if err != nil {
		return nil, err
	}
	// Copy the bundle into the run's refs dir (S1420; adj 1014). A project with
	// no bundle creates no dir.
	if len(bundle) > 0 {
		dir := runrec.RunRefsDir(filepath.Dir(d.Store.Dir), run.Snapshot().ID)
		if err := stageRefBundle(dir, bundle); err != nil {
			return nil, err
		}
	}
	return newEngine(d, cfg.Project, run), nil
}

// stageRefBundle writes each bundle file (path to bytes) read-only (0444) under
// its base name in dir, which it creates (S1420; adj 1014,
// roles.reference-bundle). The paths are distinct by base name
// (registry.ValidateRefBundle).
func stageRefBundle(dir string, files map[string][]byte) error {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return fmt.Errorf("ref bundle: %w", err)
	}
	for path, data := range files {
		if err := os.WriteFile(filepath.Join(dir, filepath.Base(path)), data, 0o444); err != nil {
			return fmt.Errorf("ref bundle %s: %w", path, err)
		}
	}
	return nil
}

// Load returns the engine of a stored run.
func Load(d Deps, proj registry.Project, run *runrec.Run) *Engine { return newEngine(d, proj, run) }

// Snapshot returns a copy of the run record.
func (e *Engine) Snapshot() runrec.Record { return e.run.Snapshot() }

// LiveRun returns the run the engine writes. A save through another copy of the
// record would overwrite the engine's view of it (S1985).
func (e *Engine) LiveRun() *runrec.Run { return e.run }

// chainMid reports a sliver that is not the last of its chain. The owner
// approves once, after the last sliver (S62), so a mid sliver is accepted at
// its gate with no owner stop, runs its finish step, is committed and does not
// land; the chain then goes on to the next sliver.
func chainMid(rec runrec.Record) bool {
	return rec.Chain != "" && rec.SliverIndex < rec.SliverCount
}

// batchedMid reports a mid sliver of a batched chain: it runs implement and the
// code checks, and no review or gate role (adj 1064).
func batchedMid(rec runrec.Record) bool {
	return chainMid(rec) && !rec.ReviewEachSliver
}

// batchedLast reports the last sliver of a batched chain: its one review and one
// gate judge the combined diff of every sliver (adj 1064).
func batchedLast(rec runrec.Record) bool {
	return rec.Chain != "" && rec.SliverCount > 1 && rec.SliverIndex == rec.SliverCount && !rec.ReviewEachSliver
}

// orkFinishes reports whether ork itself runs the closing note and the finish
// step of rec, with no implementer round: a plain run on relay v13. A split
// run, a sliver (chain or lone) and every run on v12 keep the implementer's
// finish round (S384; adj 407 engine.finish-runner, adj 500
// engine.finish-scope). Every sliver, in a chain or alone, has a Parent (the
// daemon sets it for each). A plain run's implementer reports also carry the
// Outcome line that becomes the closing note.
func orkFinishes(rec runrec.Record) bool {
	return rec.Contract == 13 && !rec.Split && rec.Parent == ""
}

// Dismiss records the owner's dismissal on the managed run handle.
func (e *Engine) Dismiss() error { return e.run.Dismiss() }

// AdjRoot is the directory where `adj ask` runs: the project's main checkout,
// never a worktree, so record IDs do not collide across worktrees. Filing a
// question is S06.
func (e *Engine) AdjRoot() string { return e.proj.Path }

// resting reports whether a state waits for the owner or for a slot, or is
// final.
func resting(state string) bool {
	switch state {
	case runrec.StateAwaitingApproval, runrec.StatePaused, runrec.StateStopped, runrec.StateCommitted, runrec.StateQueued:
		return true
	}
	return false
}

// Run advances the slice until it rests: awaiting approval, paused, stopped or
// committed. On a slice that already rests it does nothing.
func (e *Engine) Run(ctx context.Context) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.advance(ctx)
}

// advance runs the state machine until a rest. The caller holds e.mu. An
// error means the engine could not go on at all (the context ended or the run
// record cannot be written); a stop or a pause is not an error.
func (e *Engine) advance(ctx context.Context) error {
	defer e.releaseLocalIfWaiting()
	defer e.ownerWait(context.WithoutCancel(ctx))
	// The finish and land steps take no slot up front (adj 1341, S2139); a local
	// role run in them still reserves in acquireRoleSlot.
	if state := e.Snapshot().State; !resting(state) && state != runrec.StateFinish && state != runrec.StateLand {
		if err := e.reserveLocal(ctx); err != nil {
			return err
		}
	}
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		rec := e.run.Snapshot()
		if !resting(rec.State) && len(rec.QueuedQuestions) > 0 {
			err := e.run.Update(func(r *runrec.Record) {
				p := r.QueuedQuestions[0]
				r.QueuedQuestions = r.QueuedQuestions[1:]
				if r.Pending != nil && p.Retry == nil {
					p.Retry = r.Pending.Retry // a retry context waits through every queued question
				}
				r.Pending = &p
				r.State = runrec.StatePaused
				r.Reason = p.Reason
			})
			if err != nil {
				return err
			}
			// The queued question is the pause now, so the loop checks it for ork's
			// answer as it checks any other pause (S1899).
			continue
		}
		if rec.State == runrec.StatePaused {
			answered, err := e.routineAnswer(ctx)
			if err != nil {
				return err
			}
			if answered {
				continue
			}
		}
		var err error
		switch state := e.run.Snapshot().State; state {
		case runrec.StateSetup:
			err = e.setup(ctx)
		case runrec.StateImplement:
			err = e.implement(ctx)
		case runrec.StateChecks:
			err = e.checks(ctx)
		case runrec.StateReview:
			err = e.review(ctx)
		case runrec.StateArchitect:
			err = e.architect(ctx)
		case runrec.StateGate:
			err = e.gate(ctx)
		case runrec.StateCommit:
			err = e.commit(ctx)
		case runrec.StateFinish:
			err = e.finish(ctx)
		case runrec.StateLand:
			err = e.land(ctx)
		default:
			if resting(state) {
				return nil
			}
			return fmt.Errorf("run %s is in unknown state %q", e.run.Snapshot().ID, state)
		}
		if err != nil {
			return err
		}
	}
}

// Approve accepts a slice that awaits approval: finish, then one commit (adj #81).
func (e *Engine) Approve(ctx context.Context) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	if err := e.accept(ctx); err != nil {
		return err
	}
	e.orchestratorPhase(ctx, "start", "")
	return e.advance(ctx)
}

// accept records the approval of a slice that awaits it and moves it to the
// finish step. The owner's Approve and the engine's automatic approval at the
// gate (S331, *proposed*) both come here. The caller holds e.mu and runs the
// engine on.
func (e *Engine) accept(ctx context.Context) error {
	rec := e.run.Snapshot()
	if rec.State != runrec.StateAwaitingApproval {
		return refusef("the slice is %s, not awaiting approval", rec.State)
	}
	if open := openChecks(rec.Card); len(open) > 0 {
		noun := "checks"
		if len(open) == 1 {
			noun = "check"
		}
		return refusef("%d human %s still open; tick each, mark it later, or approve with --later-checks: %s", len(open), noun, strings.Join(open, "; "))
	}
	// The owner's marks are recorded before the finish step closes the slice;
	// when the card could not read the checks, the note says so (S141). A failed
	// note refuses the approval: the owner approves again. A second approval,
	// after a landing fix round, finds the note already written; so does one
	// after the approval record could not be saved (e.noted).
	if note := checksNote(rec.Item, rec.Card); note != "" && len(rec.Approvals) == 0 && note != e.noted {
		if err := e.writeChecksNote(ctx, rec, note); err != nil {
			return fmt.Errorf("record the human checks as a slicer note: %w", err)
		}
	}
	return e.run.Update(func(r *runrec.Record) {
		r.Approvals = append(r.Approvals, runrec.Approval{What: "slice", At: e.d.now()})
		r.State = runrec.StateFinish
	})
}

// Reject stops a slice that awaits approval.
func (e *Engine) Reject(ctx context.Context, why string) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	defer e.releaseLocalIfWaiting()
	if state := e.run.Snapshot().State; state != runrec.StateAwaitingApproval {
		return refusef("the slice is %s, not awaiting approval", state)
	}
	return e.stop(ctx, "rejected by the owner: "+why)
}

// Answer gives the owner's answer to the question a paused slice shows, and
// resumes the role with it. read are the paths the owner grants read-only access
// to for the rest of the run (adj 1274); each is checked before anything is
// recorded.
func (e *Engine) Answer(ctx context.Context, text string, read ...string) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	text = strings.TrimSpace(text)
	rec := e.run.Snapshot()
	if rec.State != runrec.StatePaused || rec.Pending == nil || rec.Pending.Kind != runrec.PendingQuestion {
		return refusef("the slice has no owner question to answer")
	}
	if text == "" {
		return refusef("the answer is empty")
	}
	paths, err := e.CheckReadPaths(read)
	if err != nil {
		return err
	}
	if err := e.answerQuestion(ctx, text, "", paths); err != nil {
		return err
	}
	applied(ctx)()
	return e.advance(ctx)
}

// answerQuestion records text as the answer to the paused question and resumes the
// role with it. by is who answered: empty for the owner, runrec.AnsweredByOrk for
// an answer ork gave (S1899). read are the owner's read grants of the answer (adj
// 1274). The caller holds e.mu and has checked that the run is paused on a question.
func (e *Engine) answerQuestion(ctx context.Context, text, by string, read []string) error {
	rec := e.run.Snapshot()
	err := e.run.Update(func(r *runrec.Record) {
		for i := len(r.Questions) - 1; i >= 0; i-- {
			if r.Questions[i].Answer == "" && r.Questions[i].Role == r.Pending.Role && r.Questions[i].Round == r.Pending.Round && r.Questions[i].Text == r.Pending.Question {
				r.Questions[i].Answer = text
				r.Questions[i].AnsweredAt = e.d.now()
				r.Questions[i].AnsweredBy = by
				r.Questions[i].ReadPaths = read
				break
			}
		}
		r.Pending.Answer = text
		r.State = r.Pending.State
		r.Reason = ""
	})
	if err != nil {
		return err
	}
	if rec.Pending.LedgerQuestion != "" {
		e.d.Slicer.RelayAnswer(ctx, e.wr, rec.Worktree, rec.RelayRun, rec.Pending.LedgerQuestion, slicercli.RelayAnswerSpec{Text: text})
	}
	e.orchestratorPhase(ctx, "start", "")
	return nil
}

// Retry runs again the role, or the step, that a paused slice stopped at. A
// question needs an answer instead.
func (e *Engine) Retry(ctx context.Context) error { return e.RetryNote(ctx, "") }

// retryGrant checks that a retry of rec is allowed and returns the number of
// rounds it grants at a rounds pause. RetryNote and SetResume share it, so a
// retry that waits for a slot is refused now for what the engine would refuse
// when it starts (S274, *proposed*).
func retryGrant(rec runrec.Record, rounds []int, o RetryOptions) (int, error) {
	if rec.State != runrec.StatePaused || rec.Pending == nil {
		return 0, refusef("the slice is not paused")
	}
	for _, role := range rec.Roles {
		if role.Running() {
			return 0, refusef("a role is still running; reconcile it before retrying")
		}
	}
	if rec.Pending.Kind == runrec.PendingQuestion {
		return 0, refusef("the slice waits for an answer; answer it or stop the slice")
	}
	// A shape pause that repeated (S298, *proposed*; owner decision 2026-11-05):
	// a plain retry is refused, the owner picks a way past.
	capped := shapeCapped(rec.Pending)
	switch {
	case o.AcceptShape && o.Again:
		return 0, refusef("--accept-shape and --again cannot be used together")
	case o.AcceptShape && rec.Pending.Kind != runrec.PendingShape:
		return 0, refusef("--accept-shape applies only to a report-shape pause")
	case o.AcceptShape && !capped:
		return 0, refusef("--accept-shape is for a shape pause that repeated; this is the first, so ork retry %s", rec.ID)
	case capped && !o.AcceptShape && !o.Again:
		return 0, refusef("%s", cappedRetryRefusal(rec.ID, rec.Pending.ShapePauses))
	}
	grant := 2
	if len(rounds) > 0 && rounds[0] != 0 {
		grant = rounds[0]
	}
	if grant < 1 || grant > int(^uint(0)>>1)-rec.Round {
		return 0, refusef("rounds must be a positive count within the round limit")
	}
	if len(rounds) > 0 && rounds[0] != 0 && rec.Pending.Kind != runrec.PendingRounds {
		return 0, refusef("rounds can only be granted at a rounds pause")
	}
	return grant, nil
}

// SetResume records an answer or retry that waits for a slot, on a paused
// run that holds none (S274, *proposed*; adj 177). A retry the engine would
// refuse is refused here. The run stays paused until ClearResume and the
// action itself.
func (e *Engine) SetResume(req runrec.ResumeRequest) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	rec := e.run.Snapshot()
	if req.Method == runrec.ResumeRetry {
		if err := checkRetryImplementer(req.Implementer); err != nil {
			return err
		}
		o := RetryOptions{Rounds: req.Rounds, AcceptShape: req.AcceptShape, Again: req.Again, Allow: req.Allow, RestartChain: req.RestartChain, MergeMain: req.MergeMain}
		if _, err := retryGrant(rec, []int{req.Rounds}, o); err != nil {
			return err
		}
		if o.MergeMain {
			if err := checkMergeMain(rec, strings.TrimSpace(req.Text)); err != nil {
				return err
			}
		}
		if err := e.checkAllow(o.Allow); err != nil {
			return err
		}
		if req.AcceptShape {
			if err := e.acceptShapeCheck(rec); err != nil {
				return err
			}
		}
	} else if rec.State != runrec.StatePaused || rec.Pending == nil || rec.Pending.Kind != runrec.PendingQuestion {
		return refusef("the slice has no owner question to answer")
	}
	return e.run.Update(func(r *runrec.Record) { r.Resume = &req })
}

// ClearResume drops a waiting resume before the daemon starts it, so a
// refused start is not tried again.
func (e *Engine) ClearResume() error {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.run.Snapshot().Resume == nil {
		return nil
	}
	return e.run.Update(func(r *runrec.Record) { r.Resume = nil })
}

// RetryNote is Retry with the owner's note for the rerun (S256, *proposed*).
// The note goes to the rerun's brief as an owner note and is held in
// pending.note, or in pending.retry.note while a sibling's queued question is
// asked first, until the round ends. A blank note adds nothing.
// At a rounds pause the optional count grants that many more implementer
// rounds; an omitted or zero count grants two. Other pauses reject a count.
// A stopped run is resumed from its worktree instead (resumeStopped, S296,
// *proposed*), and the count grants rounds there too.
func (e *Engine) RetryNote(ctx context.Context, note string, rounds ...int) error {
	o := RetryOptions{Note: note}
	if len(rounds) > 0 {
		o.Rounds = rounds[0]
	}
	return e.RetryWith(ctx, o)
}

// RetryOptions is what an owner's retry carries (S298, *proposed*).
type RetryOptions struct {
	Implementer []runrec.LineupEntry
	Note        string
	Rounds      int
	// AcceptShape keeps a refused report's owner findings that have no
	// options, at a capped shape pause, and runs no role.
	AcceptShape bool
	// Again reruns the role once more at a capped shape pause.
	Again bool
	// Allow grants tool patterns to this run's implementer (S346, *proposed*;
	// adj 479). They are kept in the record's Grants; the registry is not
	// written.
	Allow []string
	// RestartChain restarts the role's vendor chain at its first row on this
	// retry, whatever the pause kind (adj 706, retry.vendor-after-fallback).
	// Vendors still out are skipped as usual. A plain retry keeps the sticky row.
	RestartChain bool
	// MergeMain fast-forwards the run's branch to the base branch before the
	// checks run again (adj 738, retry.merge-main). A plain pause only; git or
	// the run's state refusing it refuses the retry and changes nothing (adj 739,
	// retry.merge-main-failure). At a rounds pause the checks run before the next
	// implementer round (adj 740, retry.merge-main-checks-first).
	MergeMain bool
}

func checkRetryImplementer(entries []runrec.LineupEntry) error {
	if entries != nil && len(entries) == 0 {
		return refusef("implementer chain must not be empty")
	}
	for _, e := range entries {
		switch e.Vendor {
		case "claude", "codex", "grok", "claude-local", "codex-local", "grok-local":
		default:
			return refusef("unsupported vendor %q", e.Vendor)
		}
		if strings.TrimSpace(e.Model) == "" || strings.TrimSpace(e.Effort) == "" {
			return refusef("implementer model and effort are required")
		}
	}
	return nil
}

func replaceImplementer(r *runrec.Record, entries []runrec.LineupEntry) {
	if entries == nil {
		return
	}
	if r.Lineup == nil {
		r.Lineup = make(map[string][]runrec.LineupEntry)
	}
	r.Lineup[RoleImplementer] = append([]runrec.LineupEntry(nil), entries...)
	r.ChainFrom = len(r.Roles)
	r.GateFrom = len(r.Roles)
}

// checkAllow refuses a grant before anything changes (S346): a bad pattern, or
// a project whose implementer is read-only.
func (e *Engine) checkAllow(allow []string) error {
	if len(allow) == 0 {
		return nil
	}
	if err := registry.ValidatePatterns("--allow", allow); err != nil {
		return refusef("%v", err)
	}
	perm, err := ResolvePermission(e.proj, RoleImplementer)
	if err != nil {
		return refusef("implementer permissions: %v", err)
	}
	if perm.ReadOnly {
		return refusef("the project's implementer is read-only, so --allow cannot grant it a tool")
	}
	return nil
}

// checkMergeMain refuses ork retry --merge-main from the record and the note
// alone (adj 738, retry.merge-main): only a paused run whose branch holds no
// commit of its own and that waits for no question can take the fast-forward.
// SetResume and RetryWith share it.
func checkMergeMain(rec runrec.Record, note string) error {
	switch {
	case rec.State == runrec.StateStopped:
		return refusef("run %s is stopped; ork retry %s resumes it without --merge-main", rec.ID, rec.ID)
	case rec.State != runrec.StatePaused || rec.Pending == nil:
		return refusef("--merge-main applies to a paused run; the slice is not paused")
	case rec.Pending.Kind == runrec.PendingQuestion:
		return refusef("--merge-main cannot answer a question; the slice waits for an answer")
	case rec.Pending.State == runrec.StateLand:
		return refusef("--merge-main does not apply to a land pause; the landing merges the base branch itself")
	case rec.Commit != nil:
		return refusef("--merge-main needs a branch without ork's commit; this run has committed")
	case len(rec.QueuedQuestions) > 0:
		return refusef("--merge-main: a sibling's owner question is queued; answer it first")
	case note != "" && rec.Pending.Kind == runrec.PendingRounds:
		// The checks run before the implementer's next round, which is where a
		// note goes.
		return refusef("--merge-main at a rounds pause runs the checks first, so it takes no note; retry with the note after the checks")
	}
	return nil
}

// mergeMainIn fast-forwards the run's branch to the base branch in the
// worktree (adj 738, retry.merge-main). Before the commit step the branch has
// no commit of its own and the work is uncommitted, so the fast-forward keeps
// that work. Git refuses it, and changes nothing, when an uncommitted file is
// also changed on the base or the branch has commits of its own; ork then
// refuses the retry with git's text and never merges for the owner, aborts or
// stashes (adj 739, retry.merge-main-failure). It writes only the worktree, so
// it takes no main lock. It is a git write that the owner asks for on one retry;
// the no-git-write rule of S279's deferral (adj 178) is unchanged.
func (e *Engine) mergeMainIn(ctx context.Context, rec runrec.Record) error {
	out, err := e.gitRead(ctx, e.proj.Path, "symbolic-ref", "--short", "HEAD")
	base := strings.TrimSpace(out)
	if err != nil || base == "" {
		return refusef("--merge-main: the main checkout is not on a branch (%s); merge the base branch by hand", oneLine(errText(err)))
	}
	W := rec.Worktree
	has, err := e.isAncestor(ctx, W, base, "HEAD")
	if err != nil {
		return refusef("--merge-main: git merge-base --is-ancestor %s HEAD: %s", base, oneLine(err.Error()))
	}
	if has {
		return refusef("the branch already has %s; nothing to merge", base)
	}
	if _, err := e.gitWrite(ctx, W, "merge", "--ff-only", base); err != nil {
		text := err.Error()
		var exit *clirun.ExitError
		if errors.As(err, &exit) && strings.TrimSpace(string(exit.Result.Stderr)) != "" {
			text = string(exit.Result.Stderr)
		}
		return refusef("git merge --ff-only %s refused: %s; nothing changed, merge %s by hand", base, oneLine(text), base)
	}
	return nil
}

// mergeGrants appends the patterns that the grants lack, in order.
func mergeGrants(have, add []string) []string {
	out := slices.Clone(have)
	for _, pattern := range add {
		if !slices.Contains(out, pattern) {
			out = append(out, pattern)
		}
	}
	return out
}

// RetryWith is RetryNote with the options of ork retry.
func (e *Engine) RetryWith(ctx context.Context, o RetryOptions) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	if err := checkRetryImplementer(o.Implementer); err != nil {
		return err
	}
	if err := e.checkAllow(o.Allow); err != nil {
		return err
	}
	note := strings.TrimSpace(o.Note)
	rounds := []int{}
	if o.Rounds != 0 {
		rounds = []int{o.Rounds}
	}
	rec := e.run.Snapshot()
	switch rec.State {
	case runrec.StateStopped:
		if o.AcceptShape {
			return refusef("run %s is stopped; --accept-shape applies only to a report-shape pause", rec.ID)
		}
		if o.MergeMain {
			return checkMergeMain(rec, note)
		}
		return e.resumeStopped(ctx, rec, note, rounds, o.Allow, o.Implementer)
	case runrec.StateCommitted:
		return refusef("run %s is committed; there is nothing to resume", rec.ID)
	}
	grant, err := retryGrant(rec, rounds, o)
	if err != nil {
		return err
	}
	if o.AcceptShape {
		if err := e.acceptShapeCheck(rec); err != nil {
			return err
		}
	}
	// ork retry --merge-main (adj 738): the fast-forward is the last thing that
	// can refuse, so a refusal leaves the run as it was (adj 739).
	merged := false
	if o.MergeMain {
		if err := checkMergeMain(rec, note); err != nil {
			return err
		}
		if err := e.mergeMainIn(ctx, rec); err != nil {
			return err
		}
		merged = true
	}
	grantRounds := func(r *runrec.Record) {
		replaceImplementer(r, o.Implementer)
		// An owner retry reruns a red slice check that nothing has changed
		// since (S545, adj checks.red-evidence-retry).
		r.RecheckSlice = true
		if rec.Pending.Kind == runrec.PendingRounds {
			r.RoundLimit = r.Round + grant
			if merged {
				// The checks run first (adj 740): the entered round is not an
				// implementer round, so the grant follows it, as in resumeStopped.
				r.RoundLimit++
			}
			r.Round++
			// A fresh round restarts the vendor chain at the first entry (S255,
			// *proposed*; adj 244). The implementer keeps the row and count that
			// gate FAILs reached, because GateFrom is not set here (S1542,
			// adj 1074). Vendors still out are skipped as usual.
			r.ChainFrom = len(r.Roles)
		}
		// ork retry --restart-chain restarts the chain at any pause kind
		// (adj 706). The S169 out marks still apply when the row is chosen.
		if o.RestartChain {
			r.ChainFrom = len(r.Roles)
			r.GateFrom = len(r.Roles)
		}
	}
	if rec.Pending.Retry == nil && len(rec.QueuedQuestions) > 0 {
		// A sibling's owner question is asked before the role runs again. The
		// pause that is retried rides on the question, so the rerun still has
		// its context (report shape or lost process section; a question or
		// shape pause also resumes the session) after the answer (S159).
		defer e.ownerWait(ctx)
		err := e.run.Update(func(r *runrec.Record) {
			grantRounds(r)
			r.Grants = mergeGrants(r.Grants, o.Allow)
			q := r.QueuedQuestions[0]
			r.QueuedQuestions = r.QueuedQuestions[1:]
			retry := *r.Pending
			if note != "" {
				retry.Note = note
			}
			retry.AcceptShape = o.AcceptShape
			q.Retry = &retry
			r.Pending = &q
			r.Reason = q.Reason
		})
		if err == nil {
			applied(ctx)()
		}
		return err
	}
	if err := e.run.Update(func(r *runrec.Record) {
		grantRounds(r)
		r.Grants = mergeGrants(r.Grants, o.Allow)
		r.State = r.Pending.State
		r.Reason = ""
		if merged && rec.Pending.Kind == runrec.PendingRounds {
			// adj 740: the merged tree is checked before the next implementer
			// round. The stored findings are stale after the merge.
			r.State = runrec.StateChecks
			r.Feedback = nil
			r.Pending = nil
			return
		}
		if note != "" {
			r.Pending.Note = note
		}
		r.Pending.AcceptShape = o.AcceptShape
	}); err != nil {
		return err
	}
	e.orchestratorPhase(ctx, "start", "")
	applied(ctx)()
	return e.advance(ctx)
}

// Stop stops a slice that is not finished and records why. It waits for a
// round that is running to end; cancel the context given to Run to interrupt
// one.
func (e *Engine) Stop(ctx context.Context, why string) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	defer e.releaseLocalIfWaiting()
	if state := e.run.Snapshot().State; runrec.IsFinal(state) {
		return refusef("the slice is already %s", state)
	}
	return e.stop(ctx, "stopped by the owner: "+why)
}

// markStopped moves the record to stopped. It keeps the state the run left,
// for a resume (S296): the state it was in, or for a paused run the step it
// waits to re-enter. A stop ends any pause, queued question or resume that
// waits for a slot (S274).
func markStopped(r *runrec.Record, reason string) {
	r.StoppedFrom = r.State
	if r.State == runrec.StatePaused && r.Pending != nil && r.Pending.State != "" {
		r.StoppedFrom = r.Pending.State
	}
	r.State = runrec.StateStopped
	r.Reason = reason
	r.Pending = nil
	r.QueuedQuestions = nil
	r.Resume = nil
}

// stop ends the slice: state stopped, the reason, and the ledger run ended
// with outcome stopped. The caller holds e.mu.
//
// Two roles of one state run at the same time (the reviewer and the UI pass),
// and both may ask to stop: the first stop is kept.
func (e *Engine) stop(ctx context.Context, reason string) error {
	already, ended := false, false
	err := e.run.Update(func(r *runrec.Record) {
		if already = r.State == runrec.StateStopped; already {
			return
		}
		ended = r.Commit != nil // the finish step closed the ledger run with PASS
		markStopped(r, reason)
	})
	if err != nil || already {
		return err
	}
	if !ended {
		// A sibling can cancel the review context after the stop is recorded.
		// The ledger end must finish; each CLI call still has its own timeout.
		e.endRelay(context.WithoutCancel(ctx), "stopped", "fail")
	}
	return nil
}

// pause moves the slice to paused, waiting for the owner. The caller holds
// e.mu. A slice that is already paused or stopped keeps its first pause or
// stop: two roles of one state (the reviewer and the UI pass) may both ask.
// A sibling owner question is persisted in the queue until its turn. A second
// lost pause of the same state and round adds its reason to the first, so the
// pause names every role that was lost (S391, *proposed*).
// stop() is the stronger of the two: it refuses only when already stopped.
func (e *Engine) pause(p runrec.Pending) error { return e.pauseFriction(p, "") }

// pauseFriction is pause that also records a friction event of the given kind
// (S727; "" records none) when this call is the one that pauses the slice. The
// event stays open until the run leaves the pause (runrec.Run.Update).
func (e *Engine) pauseFriction(p runrec.Pending, friction string) error {
	return e.run.Update(func(r *runrec.Record) {
		if r.State == runrec.StateStopped {
			return
		}
		if r.State == runrec.StatePaused {
			if p.Kind == runrec.PendingQuestion {
				r.QueuedQuestions = append(r.QueuedQuestions, p)
			}
			if first := r.Pending; p.Kind == runrec.PendingLost && first != nil && first.Kind == runrec.PendingLost && first.State == p.State && first.Round == p.Round {
				first.Reason += "; " + p.Reason
				r.Reason += "; " + p.Reason
			}
			return
		}
		r.State = runrec.StatePaused
		r.Reason = p.Reason
		r.Pending = &p
		if friction != "" {
			r.OpenFriction(friction, e.d.now())
		}
	})
}

// pauseShape pauses on a shape problem (S298, *proposed*). The pending slot is
// single, so a role that does not take it keeps its counted context on its own
// newest role record of the round, where the next round of that role
// reads it: otherwise a second role's count would be lost and that role could
// never reach the cap. A shape pause with a higher count takes the slot from one
// with a lower count, so that a capped role always holds it and a plain retry is
// refused; the role it displaces keeps its context on its record. A stopped
// slice keeps its stop. A question or another kind of pause keeps the slot.
func (e *Engine) pauseShape(p runrec.Pending) error {
	return e.run.Update(func(r *runrec.Record) {
		if r.State == runrec.StateStopped {
			return
		}
		keep := func(role string, round int, ctx runrec.Pending) {
			ctx.AutomaticShapeRetry = false
			for i := len(r.Roles) - 1; i >= 0; i-- {
				// Parts share a role: the record is the part's own (S61).
				if r.Roles[i].Role == role && r.Roles[i].Round == round && r.Roles[i].Part == ctx.Part {
					r.Roles[i].ShapeRetry = &ctx
					return
				}
			}
		}
		switch cur := r.Pending; {
		case r.State != runrec.StatePaused:
			r.State, r.Reason, r.Pending = runrec.StatePaused, p.Reason, &p
		case cur != nil && cur.Kind == runrec.PendingShape && (cur.Role != p.Role || cur.Part != p.Part) && p.ShapePauses > cur.ShapePauses:
			keep(cur.Role, cur.Round, *cur)
			r.Reason, r.Pending = p.Reason, &p
		default:
			keep(p.Role, p.Round, p)
		}
	})
}

// takePending keeps the resume context durable until the round ends.
func (e *Engine) takePending() *runrec.Pending { return e.run.Snapshot().Pending }

// endRelay ends the slicer ledger run. Recording is advisory: a failed call
// is in writes[] and never stops the relay.
func (e *Engine) endRelay(ctx context.Context, outcome, closeSteps string) {
	rec := e.run.Snapshot()
	if rec.RelayRun == "" {
		return
	}
	e.d.Slicer.RelayEnd(ctx, e.wr, rec.Worktree, rec.RelayRun, outcome, closeSteps)
}

// StopQueued stops a queued run and records the reason as given.
func (e *Engine) StopQueued(ctx context.Context, reason string) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	if state := e.run.Snapshot().State; state != runrec.StateQueued {
		return fmt.Errorf("the slice is %s, not queued", state)
	}
	return e.stop(ctx, reason)
}

// Dequeue moves a queued run to setup, so Run can start it. It writes only the
// run record.
func (e *Engine) Dequeue() error {
	e.mu.Lock()
	defer e.mu.Unlock()
	if state := e.run.Snapshot().State; state != runrec.StateQueued {
		return fmt.Errorf("the slice is %s, not queued", state)
	}
	return e.run.Update(func(r *runrec.Record) { r.State = runrec.StateSetup })
}
