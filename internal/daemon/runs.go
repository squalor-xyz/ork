// SPDX-License-Identifier: GPL-3.0-or-later

package daemon

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"sort"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/squalor-xyz/ork/internal/clirun"
	"github.com/squalor-xyz/ork/internal/engine"
	"github.com/squalor-xyz/ork/internal/feedbackinbox"
	"github.com/squalor-xyz/ork/internal/ipc"
	"github.com/squalor-xyz/ork/internal/registry"
	"github.com/squalor-xyz/ork/internal/runrec"
	"github.com/squalor-xyz/ork/internal/slicercli"
	"github.com/squalor-xyz/ork/internal/source"
)

const (
	MethodRunLandCheck = "run.landcheck" // read-only landing warning (S217)
	MethodRunDismiss   = "run.dismiss"
	MethodRunPlan      = "run.plan"
	MethodRunStart     = "run.start"
	MethodRunApprove   = "run.approve"
	MethodRunStop      = "run.stop"
	MethodRunAnswer    = "run.answer"
	MethodRunRetry     = "run.retry"
	MethodRunFile      = "run.file"   // proposed: file a later finding as a slice (adj 163)
	MethodRunFix       = "run.fix"    // proposed: send the owner's note to a fix round (S118)
	MethodRunCheck     = "run.check"  // proposed: tick a human check or mark it later (S118)
	MethodRunReport    = "run.report" // proposed: role report text (S176)
	MethodRunRender    = "run.render" // proposed: the text of one UI pass render of a run (S121)
	MethodRunShow      = "run.show"   // proposed: a run's pause, roles, checks and findings in full (S297)

	MethodRunEndLedger = "run.end-ledger" // proposed: end a stale ledger run (S175)
)

// defaultGlobalCap is the global cap when the registry sets none (adj 172).
const defaultGlobalCap = 2

var trialCountRE = regexp.MustCompile(`trial run: size ([A-Z]), \d+ of (\d+) runs left`)

// RunParams are the owner's launch inputs (run.lineup-inputs, run.launch-wire).
type RunParams struct {
	StopAfter        string                          `json:"stop_after,omitempty"`
	chained          bool                            // daemon-assigned: this plan is one sliver of a chain, which is never carved (S359)
	wave             string                          // daemon-assigned; never accepted from a run.start client
	waveName         string                          // daemon-assigned from WaveStartParams.Name (S215, *proposed*)
	after            []string                        // daemon-assigned: the wave members this run waits on until they land (S342, *proposed*; adj 477)
	Project          string                          `json:"project"`
	Item             string                          `json:"item"`
	WellSpecified    bool                            `json:"well_specified"`
	Split            bool                            `json:"split"`
	Slivers          bool                            `json:"slivers,omitempty"`            // ork run PARENT --slivers (S62)
	ReviewEachSliver bool                            `json:"review_each_sliver,omitempty"` // --review-each-sliver: each sliver of the chain runs its own review and gate (adj 1066)
	Expected         *RunPlan                        `json:"expected,omitempty"`
	Lineup           map[string][]runrec.LineupEntry `json:"lineup,omitempty"`
	Budgets          *registry.Budgets               `json:"budgets,omitempty"`
	AllowNoCheck     bool                            `json:"allow_no_check,omitempty"` // proposed (S265, adj 191): start although the project has no check command
}

// RunAction names a run, and an owner answer when answering.
type RunAction struct {
	Check   int    `json:"check,omitempty"`   // run.check: the one-based human check
	State   string `json:"state,omitempty"`   // run.check: "ticked", "later" or "" to reopen
	Finding int    `json:"finding,omitempty"` // run.file: the one-based finding to file
	Name    string `json:"name,omitempty"`    // run.render or run.report: a file name listed in the stored record
	Project string `json:"project,omitempty"` // run.end-ledger: the registered project that holds the ledger run
	Adj     bool   `json:"adj,omitempty"`
	By      string `json:"by,omitempty"`
	Run     string `json:"run"`
	Text    string `json:"text,omitempty"`
	// run.answer --read (adj 1274, roles.answer-read-grant): the paths the owner
	// grants read-only access to for the rest of the run. The daemon checks them.
	Read   []string `json:"read,omitempty"`
	Rounds int      `json:"rounds,omitempty"` // run.retry: additional implementer rounds; 0 means 2
	// run.retry at a capped shape pause (S298, *proposed*): keep the refused
	// report's owner findings that have no options, or run the role once more.
	AcceptShape bool `json:"accept_shape,omitempty"`
	Again       bool `json:"again,omitempty"`
	// run.retry (S346, *proposed*; adj 479): tool patterns granted to this run's
	// implementer only. The registry is not written.
	Allow      []string `json:"allow,omitempty"`
	NoWait     bool     `json:"no_wait,omitempty"`     // proposed, run.answer and run.retry: return once the action is applied and the run has left its pause (S237)
	WaitQueued bool     `json:"wait_queued,omitempty"` // CLI answer/retry --wait also waits for a stored resume (adj 511)
	// run.retry --restart-chain (adj 706): restart the role's vendor chain at its
	// first row, whatever the pause kind.
	RestartChain bool `json:"restart_chain,omitempty"`
	// run.retry --merge-main (adj 738, retry.merge-main): fast-forward the run's
	// branch to the base branch before the checks run again.
	MergeMain   bool                 `json:"merge_main,omitempty"`
	Implementer []runrec.LineupEntry `json:"implementer,omitempty"`
	Force       bool                 `json:"force,omitempty"`
	// S316 (*proposed*; adj 233, 234): run.check with All marks every open check
	// later (State must be "later"); run.approve with LaterChecks does the same
	// and then approves.
	All         bool `json:"all,omitempty"`
	LaterChecks bool `json:"later_checks,omitempty"`
	// S355 (*proposed*; adj 524, adj 525): run.answer files the answer in adj by
	// default when an owner is known (the caller's By, else the registry's owner);
	// NoAdj opts this call out.
	NoAdj bool `json:"no_adj,omitempty"`
}

// RunPlan is checkpoint 1 (run.launch-wire).
type RunPlan struct {
	checkFindings     []string                        // private admission gate; Warnings keeps the public plan unchanged
	proposedFindings  []string                        // Implement steps that keep a decided key proposed (S735); private, same gate
	unspecified       []string                        // required sections slicer lists as empty (S992); private, same gate
	emptyUnspecified  []string                        // listed sections with no text (S1059); private warning detail
	placeholders      []string                        // listed sections with text that slicer treats as placeholders (S1059)
	StopAfter         string                          `json:"stop_after,omitempty"`
	project           registry.Project                // registry settings are private to the daemon
	effective         registry.Project                // project with the check command the run uses (S246); the engine gets this one
	Project           registry.Project                `json:"project"`
	Item              string                          `json:"item"`
	Parent            string                          `json:"parent,omitempty"`             // set when the item is a sliver, or the parent of a sliver chain (S62)
	Split             bool                            `json:"split,omitempty"`              // a lead and parts in one worktree (S61, *proposed*); the lineup then has a part chain
	Slivers           []SliverPlan                    `json:"slivers,omitempty"`            // the chain, in slicer's order; empty for one item
	ReviewEachSliver  bool                            `json:"review_each_sliver,omitempty"` // each sliver of the chain runs its own review and gate (adj 1066)
	carved            []engine.CarvedSliver           // the saved carve report whose filing a spec check finishes (S359); private to the daemon
	Carve             bool                            `json:"carve,omitempty"` // a local implementer on a slice above size S with its slivers not filed yet: the spec check carves them, and the plan is made again to list them (S359, *proposed*)
	Worktree          string                          `json:"worktree"`
	Branch            string                          `json:"branch"`
	CheckCommand      string                          `json:"check_command"`
	CheckSource       string                          `json:"check_source,omitempty"`        // S246: where CheckCommand came from, "slicer", "registry" or "none"
	RoundCheckCommand string                          `json:"round_check_command,omitempty"` // S285, *proposed*: the faster check after implementer rounds
	Lineup            map[string][]runrec.LineupEntry `json:"lineup"`
	Budgets           registry.Budgets                `json:"budgets"`
	Permissions       map[string]engine.Permission    `json:"permissions"`
	LocalTrial        string                          `json:"local_trial,omitempty"` // S2211: trial size this plan runs under, when a local trial applies
	Note              string                          `json:"note,omitempty"`        // why rule-based roles could not be identified
	Warnings          []string                        `json:"warnings,omitempty"`    // proposed (S265): setup problems, see engine.SetupWarnings
	// MatrixNote says why the role matrix sync before the plan was skipped or
	// failed; the launch goes on with the current matrix (S2210, adj 1457).
	MatrixNote string `json:"matrix_note,omitempty"`
}

// SliverPlan is one sliver of a chain the owner confirms as one plan (S62).
type SliverPlan struct {
	Item   string                          `json:"item"`
	Parent string                          `json:"parent,omitempty"`
	Index  int                             `json:"index"`
	Count  int                             `json:"count"`
	Lineup map[string][]runrec.LineupEntry `json:"lineup,omitempty"`
}

// EngineRun is the owner's status of one engine run. Wire fields are proposed.
type EngineRun = source.EngineRun

type runResult struct {
	err    error
	record runrec.Record
}

type managedRun struct {
	failure        error
	recoveryFailed bool // failed recovery does not hold off idle exit
	engine         *engine.Engine
	cancel         context.CancelFunc
	done           chan struct{}
	result         *runResult
	busy           bool
	filing         bool          // an owner answer is being filed in adj for a resume that waits; no other owner action starts (S274)
	filed          chan struct{} // closed when that filing ends; a stop waits on it
	stopping       bool
	stop           *stopCall // the owner stop in flight, which later stops join
	queuedResume   *stopCall // a CLI waiter joins the next resume or stop job
	// queuedAnswer is the owner's answer taken while another role of the run
	// still ran; the job's end hands it to the waiting resume (S1861).
	queuedAnswer *RunAction
	// queuedFor is the question the queued answer answers (S1899): the job's end
	// applies the answer only while that question still pauses the run.
	queuedFor runrec.Pending
	// lastPermission is how the run's last permission call stopped waiting,
	// guarded by d.runs.mu; approveTool replaces it and never changes it (S1362).
	lastPermission *permissionEnd
}

// stopCall is an owner stop that has not returned. A stop that arrives while
// it is in flight joins it: the joiner waits for the stop's job and returns
// that job's record and error. A queued CLI resume uses the same handle to
// wait for the next resume or stop job.
type stopCall struct {
	started chan struct{} // closed once done and result are set
	done    chan struct{} // closed when the stop's job ends
	result  *runResult    // the stop's job outcome, read once done is closed
}

// begin records the stop's job. The caller holds the manager lock.
func (c *stopCall) begin(done chan struct{}, result *runResult) {
	c.done, c.result = done, result
	close(c.started)
}

// abandon ends a stop that gives up before its job starts.
func (c *stopCall) abandon(err error) {
	done := make(chan struct{})
	close(done)
	c.begin(done, &runResult{err: err})
}

// runManager serializes admission and owner actions; the engine serializes
// each run's state transitions. Background jobs use the daemon's lifetime.
type runManager struct {
	reports         *reportQueue
	handoffs        *handoffQueue
	notifications   *notifier
	approvals       map[string]*approvalSession // live local attempts, guarded by mu
	permissionSeq   uint64                      // monotonically orders live permission questions
	recordLocks     map[string]*sync.Mutex      // per-run record writes; guarded by mu
	cleaning        map[string]bool             // cleanup calls in flight; guarded by mu
	heads           map[string]string
	merged          map[string]*bool
	mergeLogged     map[string]string          // run ID to the last merge detection error logged for it; guarded by mu (S263)
	lastRegistry    *registry.File             // last successful run-manager read; guarded by mu
	waveStops       map[string]int             // suppress queued members while a wave stop is in progress
	specs           map[string]specEntry       // the spec checks the daemon remembers, by project and item; guarded by mu
	drafts          map[string]specDraftEntry  // the spec drafts the owner has not approved yet, by project and item; guarded by mu (S179)
	specAheadSlots  int                        // spec-ahead drafts and checks holding a global slot; guarded by mu (S1780)
	specJobs        int                        // spec checks in flight; guarded by mu
	specSeq         int                        // numbers the spec check jobs; guarded by mu
	specCancels     map[int]context.CancelFunc // cancels each spec check job; guarded by mu
	specMu          sync.Mutex                 // serializes spec checks and answers
	specStateMu     sync.Mutex                 // short state operations; lock order: specMu -> specStateMu -> mu
	closed          bool
	localWakeCancel context.CancelFunc
	mu              sync.Mutex
	ctx             context.Context
	deps            engine.Deps
	runs            map[string]*managedRun
	wg              sync.WaitGroup
	// The CI watch after a push (S1900). The seams are for tests; nil or zero
	// means the real call or value.
	ciWatch    func(proj registry.Project, sha string)                               // the watch calls, instead of watching; nil watches
	ciLookPath func(name string) (string, error)                                     // nil means exec.LookPath
	ciGH       func(ctx context.Context, dir string, args ...string) ([]byte, error) // nil runs gh
	ciPoll     time.Duration                                                         // between polls; 0 means ciWatchPoll
	ciTimeout  time.Duration                                                         // the whole watch; 0 means ciWatchTimeout
	ciLog      io.Writer                                                             // where a watch logs; nil means os.Stderr
	// ciCtx is the context of the CI watches, made by the first one; guarded by
	// mu. closeRuns cancels it, so a watch never holds the close (S1900).
	ciCtx    context.Context
	ciCancel context.CancelFunc
	// ciSeen is the commit each project's last CI watch started for, by project
	// path; guarded by mu. A wake that finds the same HEAD starts no watch.
	ciSeen map[string]string
}

func (d *Daemon) initRunManager() {
	deps := engine.Deps{}
	if d.cfg.Engine != nil {
		deps = *d.cfg.Engine
	}
	if deps.Store == nil {
		deps.Store = &runrec.Store{Dir: filepath.Join(d.cfg.Paths.Dir, "runs")}
	}
	deps.StateDir = d.cfg.Paths.Dir
	if deps.Vendors == nil {
		// One value for every run of the daemon, so the cap holds across runs (S169).
		deps.Vendors = engine.NewVendors(defaultVendorCaps)
		if d.cfg.Clock != nil {
			deps.Vendors.WithClock(d.cfg.Clock.Now)
		}
		// The owner's marks outlive the daemon (S299, *proposed*). A store that cannot be
		// read leaves the daemon with no marks, and says so.
		if d.cfg.Paths.Dir != "" {
			if _, err := deps.Vendors.WithStore(filepath.Join(d.cfg.Paths.Dir, vendorMarksFile), supportsVendor); err != nil {
				fmt.Fprintf(os.Stderr, "vendor marks: %v\n", err)
			}
		}
		// The stored length of an automatic mark (S1533; adj 1043) and the stored
		// local pool size (S2138; adj 1342). A registry that cannot be read leaves
		// the defaults.
		if f, err := registry.Load(d.registryPath()); err == nil {
			deps.Vendors.SetOutMinutes(f.VendorOutMinutes)
			deps.Vendors.SetLocalCap(f.LocalSlotCap)
		}
	}
	if deps.Inbox == nil && d.cfg.Paths.Dir != "" {
		// The feedback inbox, in the state directory (S2098, *proposed*).
		deps.Inbox = feedbackinbox.New(d.cfg.Paths.Dir)
	}
	if deps.Hold == nil {
		// One hold for every run of the daemon (S431): a drain for a rebuild sets
		// it, and a run's role start waits while it is set. No spec check role
		// waits at it (S1365; adj 997).
		deps.Hold = engine.NewHold(d.rebuildKick)
	}
	if deps.Landings == nil {
		// One slot per project for every landing of the daemon, which a rebuild's
		// build takes too (S777).
		deps.Landings = &engine.Landings{}
	}
	if deps.LookPath == nil {
		// A vendor's helper binary is looked up before its round starts (adj 1202), on PATH and beside the resolved vendor binary (S1964).
		deps.LookPath = helperLookPath
	}
	if deps.Behind == nil {
		// The same signal as behind_main in status (S598, adj 591).
		deps.Behind = func(ctx context.Context, p registry.Project) bool {
			selfHost, behind := d.projectBuild(ctx, p)
			return selfHost && behind
		}
	}
	if deps.Wake == nil {
		// One detector for every run of the daemon (S235); recoverRuns starts it.
		now := time.Now
		if d.cfg.Clock != nil {
			now = d.cfg.Clock.Now
		}
		deps.Wake = engine.NewWake(now)
	}
	d.runs = runManager{recordLocks: map[string]*sync.Mutex{}, cleaning: map[string]bool{}, heads: map[string]string{}, merged: map[string]*bool{}, mergeLogged: map[string]string{}, ctx: context.Background(), deps: deps, runs: map[string]*managedRun{}, waveStops: map[string]int{}, specs: map[string]specEntry{}, specCancels: map[int]context.CancelFunc{}}
	d.runs.notifications = newNotifier(d)
	d.runs.reports = newReportQueue(d.rewriteReport, os.Stderr)
	d.runs.handoffs = newHandoffQueue(d.daemonHandoff, os.Stderr)
	deps.Store.OnChange = func(run *runrec.Run, before, after runrec.Record) {
		if reportEnd(before, after) {
			d.runs.reports.request(after.Project)
		}
		// Every change of state saves the session handoff (S1585, adj 1061).
		if before.State != after.State {
			d.runs.handoffs.request()
		}
		d.runs.notifications.changed(run, before, after)
		if runNoticeDue(before, after) {
			d.changedRuns(after.Project, source.Runs, []string{after.ID})
		}
		// A friction event can make a kind repeat: ask its draft (S727). The ask
		// calls adj, so it runs on its own goroutine, as the look below does.
		// closeRuns joins it: the call must not still be running, or logging,
		// after the daemon is gone.
		if frictionChanged(before, after) {
			project := after.Project
			d.runs.mu.Lock()
			if !d.runs.closed {
				d.runs.wg.Add(1)
				go func() {
					defer d.runs.wg.Done()
					d.askFrictionDrafts(project)
				}()
			}
			d.runs.mu.Unlock()
		}
		// A landing can leave the daemon behind main (S431, *proposed*; adj 464).
		if before.LandedAt.IsZero() && !after.LandedAt.IsZero() {
			d.rebuild.bg.Go(d.checkRebuild)
		}
		// A run that enters its land step frees its slot: look at the queue.
		// The write may come from code that holds the manager lock, so the
		// look runs on its own goroutine (S731; adj 760 `land.slot-cap`).
		if before.State != runrec.StateLand && after.State == runrec.StateLand {
			go d.startQueuedAfterLand()
		}
	}
}

// startQueuedAfterLand starts the queued runs that fit once a run has entered
// its land step and released its slot.
func (d *Daemon) startQueuedAfterLand() {
	d.runs.mu.Lock()
	defer d.runs.mu.Unlock()
	if d.runs.closed {
		return
	}
	f, err := d.loadRunRegistryLocked()
	if err != nil {
		fmt.Fprintf(os.Stderr, "start queued runs: %v\n", err)
	}
	d.startQueuedLocked(f)
}

// runNoticeDue reports whether a record write is one a waiting ork wait must
// learn of: the state, the pending kind or key, or the number of role rounds
// with an end differs (S403, *proposed*; adj 451, cli.wait-signal). A write of
// tokens or updated_at alone is not.
func runNoticeDue(before, after runrec.Record) bool {
	if before.State != after.State {
		return true
	}
	var bk, ak, bkey, akey string
	if before.Pending != nil {
		bk, bkey = before.Pending.Kind, before.Pending.Key
	}
	if after.Pending != nil {
		ak, akey = after.Pending.Kind, after.Pending.Key
	}
	if bk != ak || bkey != akey {
		return true
	}
	return endedRoles(before) != endedRoles(after)
}

// endedRoles counts the role rounds of a record that have an end.
func endedRoles(rec runrec.Record) int {
	n := 0
	for _, role := range rec.Roles {
		if !role.EndedAt.IsZero() {
			n++
		}
	}
	return n
}

// watchLocalSlots admits queued runs when a local role/spec check frees a
// slot, even when no managed run job ends. closeRuns cancels and joins it.
// The caller holds the manager lock. It starts lazily for local runs only.
func (d *Daemon) watchLocalSlots() {
	if d.runs.localWakeCancel != nil || d.runs.closed {
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	d.runs.localWakeCancel = cancel
	changes := d.runs.deps.Vendors.SlotChanges()
	d.runs.wg.Add(1)
	go func() {
		defer d.runs.wg.Done()
		for {
			select {
			case <-ctx.Done():
				return
			case <-changes:
				d.runs.mu.Lock()
				if !d.runs.closed && len(d.runs.runs) > 0 {
					if f, err := d.loadRunRegistryLocked(); err == nil {
						d.startQueuedLocked(f)
					}
				}
				d.runs.mu.Unlock()
			}
		}
	}()
}

// toolProject resolves the registered project that a tool feedback entry's tool
// slug names (S387, *proposed*; adj 412). The registry is read when an entry is
// filed; a project is matched by its name's slug, so case does not matter. An
// unreadable registry resolves nothing, and the entry is filed in the run's own
// project. A project whose FeedbackFor lists the slug wins over the project
// registered under that name (S1763, *proposed*).
func (d *Daemon) toolProject(slug string) (registry.Project, bool) {
	f, err := d.loadRegistry()
	if err != nil {
		return registry.Project{}, false
	}
	for _, p := range f.Projects {
		if slices.Contains(p.FeedbackFor, slug) {
			return p, true
		}
	}
	for _, p := range f.Projects {
		if engine.ToolFeedbackSlug(p.Name) == slug {
			return p, true
		}
	}
	return registry.Project{}, false
}

// proposedFindingsFor reports Implement steps that say to keep a change
// proposed until a key adj already reports decided (S735). A project without
// adj skips the scan.
func (d *Daemon) proposedFindingsFor(ctx context.Context, proj registry.Project, raw string) []string {
	if !proj.Adj {
		return nil
	}
	return engine.ProposedUntilDecidedFindings(engine.ImplementBody(raw), func(key string) (string, int, error) {
		return d.runs.deps.Adj.Check(ctx, runrec.Writer{}, proj.Path, key)
	})
}

func (d *Daemon) runDeps(p registry.Project) engine.Deps {
	deps := d.runs.deps
	if deps.ProcessAlive == nil {
		deps.ProcessAlive = func(pgid int) bool { return !errors.Is(syscall.Kill(-pgid, 0), syscall.ESRCH) }
	}
	if deps.HungAfter == 0 {
		deps.HungAfter = engine.DefaultHungAfter // a role silent for 30 minutes is killed (S182); not a setting
	}
	if deps.Project == nil {
		deps.Project = d.toolProject
	}
	if deps.Runner == nil {
		envFor := func(vendor string) []string {
			if len(p.VendorEnv[vendor]) == 0 {
				return nil
			}
			env := os.Environ()
			for k, v := range p.VendorEnv[vendor] {
				env = append(env, k+"="+v)
			}
			return env
		}
		deps.Runner = vendorRunner{
			claude:      claudeRunner{fixtureDir: filepath.Join(d.cfg.Paths.Dir, "fixtures", "claude"), env: envFor("claude"), root: p.Path, approval: d.prepareApproval},
			codex:       codexRunner{fixtureDir: filepath.Join(d.cfg.Paths.Dir, "fixtures", "codex"), env: envFor("codex"), root: p.Path},
			grok:        grokRunner{fixtureDir: filepath.Join(d.cfg.Paths.Dir, "fixtures", "grok"), env: envFor("grok"), root: p.Path},
			claudeLocal: claudeRunner{fixtureDir: filepath.Join(d.cfg.Paths.Dir, "fixtures", "claude-local"), root: p.Path, approval: d.prepareApproval},
			codexLocal:  codexRunner{fixtureDir: filepath.Join(d.cfg.Paths.Dir, "fixtures", "codex-local"), root: p.Path},
			grokLocal:   grokRunner{fixtureDir: filepath.Join(d.cfg.Paths.Dir, "fixtures", "grok-local"), root: p.Path},
		}
	}
	// S2142; adj 1456: a keyed routine answer is filed in adj only while file_answers
	// is on. A registry that cannot be read files nothing.
	deps.FileAnswers = func() bool {
		f, err := d.loadRegistry()
		return err == nil && f.FileAnswersOn()
	}
	return deps
}

// recoverRuns reconciles outside the manager lock, then publishes each fully
// initialized run under the lock used by run-manager readers.
func (d *Daemon) recoverRuns(ctx context.Context) error {
	d.sweepSpecDirs(ctx)
	defer func() { d.runs.mu.Lock(); defer d.runs.mu.Unlock(); d.pruneRunsLocked() }()
	d.runs.ctx = ctx
	d.runs.deps.Wake.Start(ctx) // samples until the daemon's context ends
	stored, err := d.runs.deps.Store.List()
	if err != nil {
		fmt.Fprintf(os.Stderr, "recover runs: %v\n", err)
	}
	if len(stored) == 0 {
		return nil
	}
	d.runs.mu.Lock()
	f, err := d.loadRunRegistryLocked()
	d.runs.mu.Unlock()
	if err != nil {
		return err
	}
	var rebuildResumes []string
	for _, r := range stored {
		rec := r.Snapshot()
		if rec.RebuildResume {
			// Consume before retrying, including failed recovery or a refused
			// retry. A later daemon must not repeat this automatic attempt.
			if err := r.Update(func(rec *runrec.Record) {
				rec.RebuildResume = false
				rec.CloseFriction(engine.FrictionRebuildWait, time.Now().UTC())
			}); err != nil {
				fmt.Fprintf(os.Stderr, "clear rebuild resume %s: %v\n", rec.ID, err)
			} else {
				rebuildResumes = append(rebuildResumes, rec.ID)
			}
		}
		if runrec.IsFinal(rec.State) {
			if !rec.LandedAt.IsZero() {
				d.runs.specStateMu.Lock()
				d.runs.mu.Lock()
				d.removeSpecDirLocked(rec.Project, rec.Item)
				d.runs.mu.Unlock()
				d.runs.specStateMu.Unlock()
			}
			// A stopped sliver keeps its chain's branch for a retry; its later
			// slivers must stay queued after a restart too. A committed sliver
			// that is not the last is loaded so its chain keeps its one cap slot
			// while the next sliver waits (S62). Neither is reconciled or started.
			chainRest := rec.State == runrec.StateStopped || (rec.State == runrec.StateCommitted && rec.SliverIndex < rec.SliverCount)
			if rec.Chain != "" && chainRest && rec.DismissedAt.IsZero() {
				if p, ok := find(f, rec.Project); ok {
					ep := d.runProject(ctx, p)
					d.runs.mu.Lock()
					d.runs.runs[rec.ID] = &managedRun{engine: engine.Load(d.runDeps(ep), ep, r)}
					d.runs.mu.Unlock()
				}
			}
			continue
		}
		p, ok := find(f, rec.Project)
		if !ok {
			err := fmt.Errorf("project %q is not registered", rec.Project)
			fmt.Fprintf(os.Stderr, "run %s: %v\n", rec.ID, err)
			if rec.State == runrec.StateQueued {
				// StopQueued only needs the stored record, not project settings.
				p = registry.Project{Name: rec.Project}
				e := engine.Load(d.runDeps(p), p, r)
				m := &managedRun{engine: e}
				if err := e.StopQueued(ctx, "project was removed"); err != nil {
					m.failure = err
					m.recoveryFailed = true
					fmt.Fprintf(os.Stderr, "stop queued run %s: %v\n", rec.ID, err)
				}
				d.runs.mu.Lock()
				d.runs.runs[rec.ID] = m
				d.runs.mu.Unlock()
			} else {
				d.runs.mu.Lock()
				d.runs.runs[rec.ID] = &managedRun{failure: err, recoveryFailed: true}
				d.runs.mu.Unlock()
			}
			continue
		}
		// A run loaded again uses the same check command rule as a new one (S246).
		ep := d.runProject(ctx, p)
		e := engine.Load(d.runDeps(ep), ep, r)
		if rec.State == runrec.StateQueued {
			// A queued run has no process and wrote nothing; it keeps its place.
			d.runs.mu.Lock()
			d.runs.runs[rec.ID] = &managedRun{engine: e}
			d.runs.mu.Unlock()
			continue
		}
		if err := e.Reconcile(ctx); err != nil {
			fmt.Fprintf(os.Stderr, "reconcile %s: %v\n", rec.ID, err)
			d.runs.mu.Lock()
			d.runs.runs[rec.ID] = &managedRun{engine: e, failure: err, recoveryFailed: true}
			d.runs.mu.Unlock()
			continue
		}
		// No local slot is taken here (adj 1341, S2139): Reconcile leaves a run
		// paused or awaiting approval, and a resume takes a slot when it starts.
		d.runs.mu.Lock()
		d.runs.runs[rec.ID] = &managedRun{engine: e}
		d.runs.mu.Unlock()
	}
	// All recovered runs are published before retry uses the ordinary owner
	// action path, including its cap and durable waiting-resume handling.
	for _, id := range rebuildResumes {
		if _, err := d.ownerRunReply(ctx, MethodRunRetry, RunAction{Run: id, NoWait: true}); err != nil {
			fmt.Fprintf(os.Stderr, "rebuild resume %s: %v\n", id, err)
		}
	}
	d.runs.mu.Lock()
	defer d.runs.mu.Unlock()
	d.startQueuedLocked(f)
	return nil
}
func (d *Daemon) closeRuns() {
	d.runs.mu.Lock()
	d.runs.closed = true
	if d.runs.localWakeCancel != nil {
		d.runs.localWakeCancel()
	}
	if d.runs.ciCancel != nil {
		d.runs.ciCancel()
	}
	for _, r := range d.runs.runs {
		if r.queuedResume != nil {
			r.queuedResume.abandon(errors.New("run manager is closed"))
			r.queuedResume = nil
		}
		if r.cancel != nil {
			r.cancel()
		}
	}
	for _, cancel := range d.runs.specCancels {
		cancel()
	}
	d.runs.mu.Unlock()
	d.runs.notifications.close()
	d.runs.reports.close()
	d.runs.handoffs.close()
	d.runs.wg.Wait()
	d.runs.mu.Lock()
	defer d.runs.mu.Unlock()
	for _, r := range d.runs.runs {
		if r.engine != nil {
			r.engine.ReleaseLocal()
		}
	}
}
func (d *Daemon) activeRuns() bool {
	d.runs.mu.Lock()
	defer d.runs.mu.Unlock()
	return d.activeRunsLocked()
}

func (d *Daemon) activeRunsLocked() bool {
	if d.runs.specJobs > 0 {
		return true
	}
	for _, r := range d.runs.runs {
		if r.busy {
			return true
		}
	}
	stored, err := d.runs.deps.Store.List()
	if err != nil {
		return true
	} // preserve the daemon when the run state cannot be read
	for _, r := range stored {
		rec := r.Snapshot()
		if m := d.runs.runs[rec.ID]; m != nil && m.recoveryFailed {
			continue
		}
		switch rec.State {
		case runrec.StateCommitted, runrec.StateStopped, runrec.StatePaused, runrec.StateAwaitingApproval:
		default:
			return true
		}
	}
	return false
}

func (d *Daemon) busyRuns() bool {
	d.runs.mu.Lock()
	defer d.runs.mu.Unlock()
	return d.busyRunsLocked()
}

func (d *Daemon) busyRunsLocked() bool {
	if d.runs.specJobs > 0 {
		return true
	}
	skipped := map[string]bool{}
	for id, r := range d.runs.runs {
		if r.engine != nil && r.engine.HeldForRebuild() {
			skipped[id] = true
			continue
		}
		if r.busy {
			return true
		}
	}
	stored, err := d.runs.deps.Store.List()
	if err != nil {
		return true
	}
	for _, r := range stored {
		rec := r.Snapshot()
		if skipped[rec.ID] {
			continue
		}
		if m := d.runs.runs[rec.ID]; m != nil && m.recoveryFailed {
			continue
		}
		switch rec.State {
		case runrec.StateCommitted, runrec.StateStopped, runrec.StatePaused, runrec.StateAwaitingApproval:
		default:
			return true
		}
	}
	return false
}

// stopDaemon closes admission under the same lock used to start work. It
// waits for cancelled jobs before replying; the server then ends its context.
func (d *Daemon) stopDaemon(p StopParams) (*StopResult, error) {
	d.runs.mu.Lock()
	if !p.Force && (d.cfg.WaveRunning() || d.busyRunsLocked()) {
		d.runs.mu.Unlock()
		return nil, &ipc.Error{Code: "daemon_busy", Message: "a role or engine job is running; use --force to stop the daemon"}
	}
	for id, m := range d.runs.runs {
		if m.engine != nil && m.engine.HeldForRebuild() {
			if err := m.engine.MarkRebuildResume(); err != nil {
				fmt.Fprintf(os.Stderr, "mark rebuild resume %s: %v\n", id, err)
			}
		}
	}
	d.runs.closed = true
	d.runs.mu.Unlock()
	d.closeRuns()
	return &StopResult{Stopped: true}, nil
}

// matrixAdapters maps matrix agents to the names used by the dispatcher.
var matrixAdapters = map[string]string{"claude code": "claude", "codex": "codex", "grok": "grok", "claude-local": "claude-local", "codex-local": "codex-local", "grok-local": "grok-local"}

// launcherMissing checks only local launchers. Cloud binaries retain their
// existing adapter launch and fallback behavior.
func launcherMissing(vendor string) string {
	if engine.IsLocalVendor(vendor) {
		if _, err := exec.LookPath(vendor); err != nil {
			return "skipped: launcher " + vendor + " is not on PATH"
		}
	}
	return ""
}

// helperVendors names the vendor binary that installs each vendor helper beside
// itself (S1964).
var helperVendors = map[string]string{"codex-code-mode-host": "codex"}

// helperLookPath finds a vendor helper binary. It looks on PATH first. When
// PATH does not hold it, it looks in the directory of the resolved vendor
// binary, the symlink target, where the vendor installs its helpers (S1964, the
// S1805 gate finding). The file must be executable. Otherwise it returns the
// PATH error.
func helperLookPath(name string) (string, error) {
	found, err := exec.LookPath(name)
	if err == nil {
		return found, nil
	}
	vendor, ok := helperVendors[name]
	if !ok {
		return "", err
	}
	vendorBin, verr := exec.LookPath(vendor)
	if verr != nil {
		return "", err
	}
	resolved, verr := filepath.EvalSymlinks(vendorBin)
	if verr != nil {
		return "", err
	}
	candidate := filepath.Join(filepath.Dir(resolved), name)
	info, serr := os.Stat(candidate)
	if serr != nil || info.IsDir() || info.Mode()&0o111 == 0 {
		return "", err
	}
	return candidate, nil
}

// appendEntry adds an entry to a fallback chain, unless it is identical to the
// entry before it: two matrix rows with the same vendor, model and effort give
// one step of the chain, not two.
func appendEntry(chain []runrec.LineupEntry, e runrec.LineupEntry) []runrec.LineupEntry {
	if n := len(chain); n > 0 && chain[n-1] == e {
		return chain
	}
	return append(chain, e)
}

func (d *Daemon) planRun(ctx context.Context, p RunParams) (*RunPlan, error) {
	if p.StopAfter == "" {
		p.StopAfter = runrec.StopAfterLand
	}
	if p.StopAfter != runrec.StopAfterLand && p.StopAfter != runrec.StopAfterCommit {
		return nil, badParams(errors.New("stop_after must be land or commit"))
	}
	if p.Project == "" || p.Item == "" {
		return nil, badParams(errors.New("run needs project and item"))
	}
	d.runs.mu.Lock()
	f, err := d.loadRunRegistryLocked()
	d.runs.mu.Unlock()
	if err != nil {
		return nil, err
	}
	registered, ok := find(f, p.Project)
	if !ok {
		return nil, notFound(p.Project, f)
	}
	// proj is the project the run uses: the registry entry with the check
	// command slicer names, when it names one (S246). registered stays the
	// entry the plan-changed checks compare.
	proj, checkSource, checkErr := d.effectiveProject(ctx, registered)
	if p.Slivers {
		if p.Split {
			return nil, badParams(errors.New("--slivers cannot be combined with --split y"))
		}
		return d.planSliverChain(ctx, p, proj)
	}
	// A split run (S61, *proposed*) asks the matrix twice: split no for the lead
	// (the implementer's slot, the reviewer, the gate and the architect, which the
	// matrix gives to size L only) and split yes for the parts, whose rows only the
	// part chain takes.
	rec, err := d.runs.deps.Slicer.RecommendRoles(ctx, proj.Path, p.Item, p.WellSpecified, false)
	if err != nil {
		return nil, err
	}
	var partRec *slicercli.Recommendation
	if p.Split {
		if partRec, err = d.runs.deps.Slicer.RecommendRoles(ctx, proj.Path, p.Item, p.WellSpecified, true); err != nil {
			return nil, err
		}
	}
	var matrix *slicercli.Matrix
	rules, rulesErr := func() ([]slicercli.Rule, error) {
		m, err := d.runs.deps.Slicer.RelayMatrix(ctx, proj.Path)
		if err != nil {
			return nil, err
		}
		matrix = m
		return m.Rules, nil
	}()
	if rulesErr != nil {
		rules = nil
	}
	// UI rows are selected in project or rule order. All UI rows, including
	// classified trial rows, stay out of reviewer and gate fallbacks.
	uiIDs := uiPassRows(proj, rules)
	uiSet := uiPassRowSet(proj, rules)
	// The spec check row is a reviewer row too (rule u11). It runs only the
	// spec check, so a run's chains never hold it. The project's
	// spec_check_rows are spec check rows too (S258). A Spec draft row
	// (S2229) is held out the same way, and only its rule can release it.
	specRows := specCheckRowSet(proj, rules)
	// A fix-round gate row runs only a gate after a fix round, from its own
	// chain, so the reviewer and gate chains never hold it (adj 1052, adj 1062).
	fixIDs := slicercli.GateFixRowIDs(rules)
	var uiRows, fixRows []slicercli.Row
	// The chains are built here, each entry with whether its row is local
	// (vendor column Local), and become plan.Lineup once their models are
	// resolved (S244).
	chains := map[string][]chainEntry{}
	plan := &RunPlan{Split: p.Split, StopAfter: p.StopAfter, project: registered, effective: proj, Project: registry.Project{Name: proj.Name, Path: proj.Path}, Item: p.Item, CheckCommand: proj.CheckCommand, CheckSource: checkSource, RoundCheckCommand: proj.RoundCheckCommand, Lineup: map[string][]runrec.LineupEntry{}, Permissions: map[string]engine.Permission{}}
	if checkErr != nil {
		plan.Note = checkErr.Error()
	}
	if rulesErr != nil {
		if plan.Note != "" {
			plan.Note += "; "
		}
		plan.Note += "slicer relay-roles show failed; planning without UI or spec-check rules: " + rulesErr.Error()
	}
	for _, role := range []string{engine.RoleImplementer, engine.RoleReviewer, engine.RoleGate, engine.RoleArchitect} {
		// The gate uses its own matrix rows. UI and spec-check skips stay on the
		// reviewer scan, so a cloned reviewer chain does not gain those rows.
		sourceRole := role
		recommended := false
		// An error from the permission waits for the check below.
		perm, permErr := engine.ResolvePermission(proj, role)
		var skipped []string
		var specSkipped []string
		for _, choice := range rec.Roles {
			if choice.Role != sourceRole {
				continue
			}
			if role == engine.RoleArchitect && choice.Row == nil && len(choice.Alternatives) == 0 {
				continue
			}
			recommended = true
			rows := choice.Alternatives
			if choice.Row != nil {
				rows = append([]slicercli.Row{*choice.Row}, rows...)
			}
			for _, row := range rows {
				if sourceRole == engine.RoleReviewer && slices.Contains(specRows, row.ID) {
					specSkipped = append(specSkipped, row.ID)
					continue
				}
				if sourceRole == engine.RoleReviewer && slices.Contains(uiSet, row.ID) {
					if role == engine.RoleReviewer {
						uiRows = append(uiRows, row)
					}
					continue
				}
				if (sourceRole == engine.RoleReviewer || sourceRole == engine.RoleGate) && slices.Contains(fixIDs, row.ID) {
					if sourceRole == engine.RoleGate {
						fixRows = append(fixRows, row)
					}
					continue
				}
				if vendor := matrixAdapters[strings.ToLower(row.Agent)]; vendor != "" {
					entry := runrec.LineupEntry{Vendor: vendor, Model: row.Model, Effort: row.Reasoning}
					chains[role] = appendChain(chains[role], chainEntry{entry, isLocalRow(row)})
				}
			}
		}
		// No gate role, or no gate row with an adapter: the gate runs the
		// reviewer's chain, local mark included (adj 820). A missing launcher
		// is not this case; the filter below drops it from the chosen chain.
		if role == engine.RoleGate && len(chains[role]) == 0 {
			chains[role] = slices.Clone(chains[engine.RoleReviewer])
		}
		if role == engine.RoleArchitect && !recommended {
			continue
		}
		if len(chains[role]) == 0 {
			if len(specSkipped) > 0 {
				var draftSkipped, checkSkipped, bothSkipped []string
				draftIDs := slicercli.SpecDraftRowIDs(rules)
				checkIDs := append(append(slices.Clone(specCheckRows(proj, rules)), slicercli.SpecCheckRowIDs(rules)...), slicercli.LocalSpecCheckRowIDs(rules)...)
				for _, id := range specSkipped {
					inDraft := slices.Contains(draftIDs, id)
					inCheck := slices.Contains(checkIDs, id)
					switch {
					case inDraft && inCheck:
						bothSkipped = append(bothSkipped, id)
					case inDraft:
						draftSkipped = append(draftSkipped, id)
					default:
						checkSkipped = append(checkSkipped, id)
					}
				}
				if len(bothSkipped) > 0 {
					return nil, &ipc.Error{Code: CodeRefused, Message: fmt.Sprintf("spec_check_rows and the Spec draft row rule exclude reviewer rows %s and leave no reviewer chain; fix: ork projects set %s --spec-check-rows ... and change the Spec draft row (rNN) rule with slicer relay-roles rule-edit (keep a reviewer row for review)", strings.Join(bothSkipped, ", "), engine.ShellWord(proj.Name))}
				}
				if len(draftSkipped) > 0 {
					return nil, &ipc.Error{Code: CodeRefused, Message: fmt.Sprintf("the Spec draft row rule excludes reviewer rows %s and leaves no reviewer chain; fix: change the Spec draft row (rNN) rule with slicer relay-roles rule-edit (keep a reviewer row for review)", strings.Join(draftSkipped, ", "))}
				}
				return nil, &ipc.Error{Code: CodeRefused, Message: fmt.Sprintf("spec_check_rows excludes reviewer rows %s and leaves no reviewer chain; fix: ork projects set %s --spec-check-rows ... (keep a reviewer row for review)", strings.Join(checkSkipped, ", "), engine.ShellWord(proj.Name))}
			}
			if len(skipped) > 0 {
				return nil, fmt.Errorf("lineup has no row that can run as %s: %s", sourceRole, strings.Join(skipped, "; "))
			}
			return nil, fmt.Errorf("lineup has no row with an adapter for %s", sourceRole)
		}
		if permErr != nil {
			return nil, permErr
		}
		if len(skipped) > 0 {
			if plan.Note != "" {
				plan.Note += "; "
			}
			plan.Note += strings.Join(skipped, "; ")
		}
		plan.Permissions[role] = perm
	}
	if p.Split {
		// The parts' chain is the implementer rows the matrix gives a part of a
		// split slice (split yes). A part has the implementer's permission, less
		// the slicer commands that write.
		for _, choice := range partRec.Roles {
			if choice.Role != engine.RoleImplementer {
				continue
			}
			rows := choice.Alternatives
			if choice.Row != nil {
				rows = append([]slicercli.Row{*choice.Row}, rows...)
			}
			for _, row := range rows {
				if vendor := matrixAdapters[strings.ToLower(row.Agent)]; vendor != "" {
					entry := runrec.LineupEntry{Vendor: vendor, Model: row.Model, Effort: row.Reasoning}
					chains[engine.RolePart] = appendChain(chains[engine.RolePart], chainEntry{entry, isLocalRow(row)})
				}
			}
		}
		if len(chains[engine.RolePart]) == 0 {
			return nil, errors.New("lineup has no row with an adapter for a part")
		}
		perm, err := engine.ResolvePermission(proj, engine.RolePart)
		if err != nil {
			return nil, err
		}
		plan.Permissions[engine.RolePart] = perm
	}
	var uiChain []chainEntry
	for _, id := range uiIDs {
		for _, row := range uiRows {
			if row.ID != id {
				continue
			}
			if vendor := matrixAdapters[strings.ToLower(row.Agent)]; vendor != "" {
				entry := runrec.LineupEntry{Vendor: vendor, Model: row.Model, Effort: row.Reasoning}
				uiChain = appendChain(uiChain, chainEntry{entry, isLocalRow(row)})
			}
		}
	}
	if len(uiChain) > 0 {
		perm, err := engine.ResolvePermission(proj, engine.RoleUI)
		if err != nil {
			return nil, err
		}
		chains[engine.RoleUI] = uiChain
		plan.Permissions[engine.RoleUI] = perm
	}
	// In rule order. The gate's permission covers this chain.
	for _, id := range fixIDs {
		for _, row := range fixRows {
			if row.ID != id {
				continue
			}
			if vendor := matrixAdapters[strings.ToLower(row.Agent)]; vendor != "" {
				entry := runrec.LineupEntry{Vendor: vendor, Model: row.Model, Effort: row.Reasoning}
				chains[engine.LineupGateFix] = appendChain(chains[engine.LineupGateFix], chainEntry{entry, isLocalRow(row)})
			}
		}
	}
	// S2211 (adj 1458, 1459): a counted local size trial puts the matrix's
	// whole-slice local implementer rows first and skips the fit filter.
	trialRows, trialLeft, trialApplies := d.planLocalTrial(ctx, p, proj, matrix, rec.Sliver)
	if trialApplies {
		var nonLocal []chainEntry
		for _, e := range chains[engine.RoleImplementer] {
			if !e.local {
				nonLocal = append(nonLocal, e)
			}
		}
		chains[engine.RoleImplementer] = append(slices.Clone(trialRows), nonLocal...)
	}
	// S1933 (Jon, 2026-12-15): the matrix's local implementer rows stay only
	// for a slice that fits a local run. An owner's --implementer override is
	// not filtered (adj 134, adj 963): the override loop below replaces the chain.
	if !trialApplies {
		if _, overridden := p.Lineup[engine.RoleImplementer]; !p.Split && !overridden && slices.ContainsFunc(chains[engine.RoleImplementer], func(e chainEntry) bool { return e.local }) {
			detail, err := d.runs.deps.Slicer.Show(ctx, proj.Path, p.Item)
			if err != nil {
				return nil, err
			}
			if problems := localFitProblems(detail); len(problems) > 0 {
				var cloud []chainEntry
				for _, e := range chains[engine.RoleImplementer] {
					if !e.local {
						cloud = append(cloud, e)
					}
				}
				why := strings.Join(problems, "; ")
				if len(cloud) == 0 {
					return nil, fmt.Errorf("%s does not fit a local run (%s) and the matrix gives its implementer no cloud row", p.Item, why)
				}
				chains[engine.RoleImplementer] = cloud
				if plan.Note != "" {
					plan.Note += "; "
				}
				plan.Note += fmt.Sprintf("local rows dropped: %s does not fit a local run (%s)", p.Item, why)
			}
		}
	}
	for role, entries := range p.Lineup {
		if role != engine.RoleImplementer && role != engine.RoleReviewer && role != engine.RoleArchitect && !(role == engine.RolePart && p.Split) {
			return nil, badParams(fmt.Errorf("cannot override lineup role %q", role))
		}
		if role == engine.RoleArchitect && len(entries) == 0 {
			delete(chains, role)
			delete(plan.Permissions, role)
			continue
		}
		if len(entries) == 0 {
			return nil, badParams(fmt.Errorf("lineup for %s needs at least one entry", role))
		}
		// The wire may send a vendor in any case; it is lowercase from here on.
		entries, err = normalizeLineupEntries(role, entries)
		if err != nil {
			return nil, err
		}
		// An override replaces the role's chain, and with it every local mark.
		// A reviewer override replaces the gate chain too, including when the
		// matrix gate chain was non-empty (adj 820). An implementer or
		// architect override leaves the gate chain as the matrix built it.
		replaced := make([]chainEntry, len(entries))
		for i, entry := range entries {
			replaced[i] = chainEntry{LineupEntry: entry}
		}
		chains[role] = replaced
		// S1238 (adj 963): the caller passes the cloud row after a local
		// implementer; a chain of only local rows is kept, with a warning.
		if role == engine.RoleImplementer && !slices.ContainsFunc(entries, func(entry runrec.LineupEntry) bool { return !engine.IsLocalVendor(entry.Vendor) }) {
			if plan.Note != "" {
				plan.Note += "; "
			}
			plan.Note += "implementer chain has only local rows; a local failure has no cloud row to fall back to"
		}
		if role == engine.RoleReviewer {
			chains[engine.RoleGate] = slices.Clone(replaced)
			// Every gate runs on the override rows (adj 1075).
			delete(chains, engine.LineupGateFix)
		}
		if role == engine.RoleArchitect {
			perm, err := engine.ResolvePermission(proj, role)
			if err != nil {
				return nil, err
			}
			plan.Permissions[role] = perm
		}
	}
	for _, role := range slices.Sorted(maps.Keys(chains)) {
		var available []chainEntry
		for _, entry := range chains[role] {
			if reason := launcherMissing(entry.Vendor); reason != "" {
				if plan.Note != "" {
					plan.Note += "; "
				}
				plan.Note += reason
				continue
			}
			available = append(available, entry)
		}
		if len(available) == 0 {
			return nil, fmt.Errorf("lineup for %s has no available launcher: %s", role, plan.Note)
		}
		chains[role] = available
	}
	if trialApplies && len(chains[engine.RoleImplementer]) > 0 && engine.IsLocalVendor(chains[engine.RoleImplementer][0].Vendor) {
		plan.LocalTrial = proj.LocalTrial.Size
		if plan.Note != "" {
			plan.Note += "; "
		}
		plan.Note += fmt.Sprintf("trial run: size %s, %d of %d runs left; %s goes to the local implementer whole", plan.LocalTrial, trialLeft, proj.LocalTrial.Runs, p.Item)
	} else {
		trialApplies = false
	}
	// Models are resolved last, after the overrides replaced their roles' rows
	// and the missing launchers dropped theirs, so a family that cannot be
	// resolved in a row the owner overrides does not refuse the plan. The gate
	// is resolved on its own chain: the matrix Gate rows, the reviewer's chain
	// when none of those have an adapter, or the reviewer override.
	for _, role := range slices.Sorted(maps.Keys(chains)) {
		resolved, err := d.resolveEntries(ctx, chains[role])
		if err != nil {
			return nil, fmt.Errorf("lineup for %s: %w", role, err)
		}
		plan.Lineup[role] = resolved
	}
	if note := d.vendorNote(plan.Lineup); note != "" {
		if plan.Note != "" {
			plan.Note += "; "
		}
		plan.Note += note
	}
	plan.Warnings = engine.SetupWarnings(proj, func(name string) bool {
		_, err := os.Stat(filepath.Join(proj.Path, name))
		return err == nil
	})
	// S348 (adj 480): missing slicer merge drivers show in the plan, before
	// the start, as ork doctor words them. A warning never refuses the
	// start, and the plan does not run slicer setup-git (adj 289).
	if info, err := os.Stat(proj.Path); err == nil && info.IsDir() {
		if missing, err := engine.MissingMergeDrivers(ctx, proj.Path, d.runs.deps.GitBin); err != nil {
			plan.Warnings = append(plan.Warnings, fmt.Sprintf(engine.MissingDriversPrefix+": %v", err))
		} else if len(missing) > 0 {
			plan.Warnings = append(plan.Warnings, engine.MissingDriversWarning(missing))
		}
	}
	// S295 (*proposed*): a check command that cannot run in the project's
	// folder shows in the plan, before the start. The worktree does not exist
	// yet, so the main checkout's folder stands in for the folder the check
	// runs in (the same folder, S293); setup verifies again in the worktree.
	if info, err := os.Stat(proj.Path); err == nil && info.IsDir() && !proj.NoVerifyCheck {
		if problems, flag := engine.CheckCommandProblems(ctx, proj, proj.Path, nil); len(problems) > 0 {
			// A command that came from slicer is fixed in slicer's config: ork
			// projects set --check writes the registry, which slicer's value
			// overrides (S246, adj 367). The round check stays in the registry.
			fix := fmt.Sprintf("ork projects set %s %s CMD", engine.ShellWord(proj.Name), flag)
			if checkSource == "slicer" && flag == "--check" {
				fix = fmt.Sprintf("slicer config check_command CMD --root %s", engine.ShellWord(proj.Path))
			}
			plan.Warnings = append(plan.Warnings, fmt.Sprintf(engine.CheckCannotRunPrefix+"%s: %s (fix: %s)",
				proj.Path, strings.Join(problems, "; "), fix))
		}
	}
	plan.Budgets = proj.Budgets
	if p.Budgets != nil {
		if p.Budgets.Minutes < 0 || p.Budgets.Tokens < 0 {
			return nil, badParams(errors.New("budgets must not be negative"))
		}
		if p.Budgets.Minutes != 0 {
			plan.Budgets.Minutes = p.Budgets.Minutes
		}
		if p.Budgets.Tokens != 0 {
			plan.Budgets.Tokens = p.Budgets.Tokens
		}
	}
	if rec.Sliver {
		detail, showErr := d.runs.deps.Slicer.Show(ctx, proj.Path, p.Item)
		if showErr != nil {
			return nil, showErr
		}
		parentID := detail.ParentID()
		if parentID == "" {
			// S1792: a sliver with no parent runs as a standalone slice.
			plan.Warnings = append(plan.Warnings, fmt.Sprintf("%s is a sliver with no parent in slicer; it runs as a standalone slice (S1792)", p.Item))
		} else {
			parent, parentErr := d.runs.deps.Slicer.Show(ctx, proj.Path, parentID)
			if parentErr != nil {
				return nil, parentErr
			}
			// S1792: a sliver of a done parent runs as a standalone slice too. A
			// chain of a done parent keeps the parent's worktree with no warning
			// (adj 1150): planSliverChain sets the parent, so the plan stays empty.
			if parent.Status == "done" {
				if !p.chained {
					plan.Warnings = append(plan.Warnings, fmt.Sprintf("%s is a sliver of %s, which is done; it runs as a standalone slice (S1792)", p.Item, parentID))
				}
			} else {
				plan.Parent = parentID
			}
		}
	}
	// A local implementer takes a slice above size S as slivers (S359, *proposed*).
	if !trialApplies && !rec.Sliver && !p.Split && !p.chained && engine.IsLocalRun(plan.Lineup) {
		chain, err := d.localSliverGate(ctx, p, proj, plan)
		if err != nil {
			return nil, err
		}
		if chain != nil {
			return chain, nil
		}
	}
	treeID := p.Item
	if plan.Parent != "" {
		treeID = plan.Parent
	}
	plan.Worktree, plan.Branch = filledTree(proj, treeID)
	if raw, err := d.runs.deps.Slicer.ShowRaw(ctx, proj.Path, p.Item); err == nil {
		// S1642 (*proposed*): the rows run and are validated in the project
		// folder inside the worktree; before the worktree exists, in the same
		// folder of the main checkout.
		checkDir := engine.SliceCheckDir(ctx, d.runs.deps.GitBin, proj.Path, plan.Worktree)
		var shown struct {
			Unspecified []string `json:"unspecified"`
			Slice       *struct {
				Sections []struct {
					Heading string `json:"heading"`
					Body    string `json:"body"`
				} `json:"sections"`
			} `json:"slice"`
		}
		if err := json.Unmarshal(raw, &shown); err == nil {
			// A carved sliver keeps its instructions under Failing tests, so
			// its empty Implement is not a missing spec (S2197).
			if rec.Sliver {
				sectionBody := func(heading string) string {
					if shown.Slice != nil {
						for _, section := range shown.Slice.Sections {
							if section.Heading == heading {
								return section.Body
							}
						}
					}
					return ""
				}
				if strings.TrimSpace(sectionBody("Implement")) == "" && !slices.Contains(shown.Unspecified, "Failing tests") && strings.TrimSpace(sectionBody("Failing tests")) != "" {
					shown.Unspecified = slices.DeleteFunc(shown.Unspecified, func(heading string) bool { return heading == "Implement" })
				}
			}
		}
		if len(shown.Unspecified) > 0 {
			plan.unspecified = shown.Unspecified
			for _, heading := range shown.Unspecified {
				var body string
				if shown.Slice != nil {
					for _, section := range shown.Slice.Sections {
						if section.Heading == heading {
							body = section.Body
							break
						}
					}
				}
				if strings.TrimSpace(body) == "" {
					plan.emptyUnspecified = append(plan.emptyUnspecified, heading)
				} else {
					plan.placeholders = append(plan.placeholders, heading)
				}
			}
			plan.Warnings = append(plan.Warnings, unspecifiedWarning(p.Item, plan.emptyUnspecified, plan.placeholders))
		}
		plan.checkFindings = engine.SliceCheckBlockingWarnings(string(raw), checkDir)
		plan.proposedFindings = d.proposedFindingsFor(ctx, proj, string(raw))
		plan.Warnings = append(plan.Warnings, plan.checkFindings...)
		plan.Warnings = append(plan.Warnings, engine.SliceCheckAdvisoryWarnings(string(raw), checkDir)...)
		plan.Warnings = append(plan.Warnings, plan.proposedFindings...)
	}
	return plan, nil
}

// unspecifiedWarning names empty sections (S992) and written placeholders
// (S1059), keeping slicer's order within each group.
func unspecifiedWarning(item string, empty, placeholders []string) string {
	var parts []string
	if len(empty) > 0 {
		parts = append(parts, fmt.Sprintf("slicer lists %s as unspecified (the spec is not written)", strings.Join(empty, ", ")))
	}
	for _, heading := range placeholders {
		text := "it has text, which slicer reads as a placeholder"
		if heading == "Failing tests" {
			text = "it has text but no test name in backticks, which slicer reads as a placeholder; name at least one test in backticks (for a docs-only slice, an existing test that must still pass)"
		}
		parts = append(parts, fmt.Sprintf("slicer lists %s as unspecified: %s", heading, text))
	}
	return item + ": " + strings.Join(parts, "; ")
}

// localSliverGate decides what a local implementer may take of a slice that is
// not a sliver (S359, *proposed*; adj 338, owner decision 2026-11-16, rule u6):
//   - an effort 3 slice is refused, whatever its size: rule u6 never slivers it;
//   - a slice above size S that already has slivers is planned as the chain of
//     those slivers, which is returned;
//   - a slice above size S with none is marked in the plan to be carved
//     (plan.Carve), and nil is returned: the spec check carves and files the
//     slivers, and the plan is made again to show them for the owner's one
//     approval (owner decision 2026-11-16, adj 396). A start of a plan still
//     marked is refused;
//   - any other slice goes whole, and nil is returned.
//
// A slice with no size or no effort is not above size S and not effort 3.
func (d *Daemon) localSliverGate(ctx context.Context, p RunParams, proj registry.Project, plan *RunPlan) (*RunPlan, error) {
	detail, err := d.runs.deps.Slicer.Show(ctx, proj.Path, p.Item)
	if err != nil {
		return nil, err
	}
	if detail.Fields.Effort >= 3 {
		return nil, &ipc.Error{Code: CodeRefused, Message: fmt.Sprintf("%s is an effort 3 slice. Rule u6 never slivers one, and a local implementer takes only slivers or a slice of size S, so ork does not run it on a local implementer. Pick a cloud implementer for it.", p.Item)}
	}
	size := detail.Fields.Size
	if size == "" && detail.Slice != nil {
		size = detail.Slice.Size
	}
	if size != "M" && size != "L" {
		return nil, nil
	}
	kids, err := d.runs.deps.Slicer.ListChildren(ctx, proj.Path, p.Item)
	if err != nil {
		return nil, err
	}
	if len(kids) > 0 {
		// A carve whose filing failed part way saved its report: when it holds
		// more slivers than are filed, the start files the rest from it, so the
		// chain does not land the parent with part of its work.
		saved := d.savedCarve(proj.Name, p.Item)
		if len(saved) <= len(kids) {
			p.Slivers = true
			return d.planSliverChain(ctx, p, proj)
		}
		plan.Carve, plan.carved = true, saved
		if plan.Note != "" {
			plan.Note += "; "
		}
		plan.Note += fmt.Sprintf("%s has %d of the %d slivers of its saved carve filed: the spec check files the rest from that report, with no new carve, and the plan then lists them as one chain", p.Item, len(kids), len(saved))
		return nil, nil
	}
	plan.Carve = true
	if plan.Note != "" {
		plan.Note += "; "
	}
	plan.Note += fmt.Sprintf("%s is size %s and the implementer is local: the spec check carves slivers (size S, effort 1) and ork files them under %s with no confirmation, and the plan then lists them as one chain for your approval", p.Item, size, p.Item)
	return nil, nil
}

// filledTree is the project's worktree and branch patterns with id filled.
// A relative worktree is joined to the project directory.
func filledTree(proj registry.Project, id string) (string, string) {
	pattern := proj.WorktreePattern
	if pattern == "" {
		pattern = ".worktrees/{id}"
	}
	worktree := registry.FillPattern(pattern, id)
	if !filepath.IsAbs(worktree) {
		worktree = filepath.Join(proj.Path, worktree)
	}
	pattern = proj.BranchPattern
	if pattern == "" {
		pattern = "{id}"
	}
	return filepath.Clean(worktree), registry.FillPattern(pattern, id)
}

// planSliverChain plans every sliver of p.Item, in slicer's order, as one
// plan. The plan's item is the parent. Each sliver keeps its own lineup. The
// worktree and branch are the parent's (record 124).
func (d *Daemon) planSliverChain(ctx context.Context, p RunParams, proj registry.Project) (*RunPlan, error) {
	kids, err := d.runs.deps.Slicer.ListChildren(ctx, proj.Path, p.Item)
	if err != nil {
		return nil, err
	}
	if len(kids) == 0 {
		return nil, fmt.Errorf("%s has no slivers", p.Item)
	}
	var slivers []SliverPlan
	var first *RunPlan
	for _, kid := range kids {
		child := p
		child.Item = kid.ID
		child.Slivers = false
		child.chained = true
		child.Split = false
		child.Expected = nil
		cp, err := d.planRun(ctx, child)
		if err != nil {
			return nil, err
		}
		if cp.Parent == "" {
			cp.Parent = p.Item
		}
		if cp.Parent != p.Item {
			return nil, fmt.Errorf("sliver %s belongs to %s, not %s", kid.ID, cp.Parent, p.Item)
		}
		slivers = append(slivers, SliverPlan{
			Item: kid.ID, Parent: p.Item, Index: len(slivers) + 1, Count: len(kids), Lineup: cp.Lineup,
		})
		if first == nil {
			first = cp
		}
	}
	worktree, branch := filledTree(proj, p.Item)
	first.Item = p.Item
	first.Parent = p.Item
	first.Worktree = worktree
	first.Branch = branch
	first.Slivers = slivers
	first.ReviewEachSliver = p.ReviewEachSliver
	first.Lineup = slivers[0].Lineup
	return first, nil
}

// effectiveProject is p with the check command a run of it uses (S246; adj 32,
// project.check-command, slicer-then-registry): slicer's `check_command` when
// it is set, else the registry's. The source is "slicer", "registry", or
// "none" when both are empty. A failed read keeps the registry value and
// returns the failure for the caller to show. It never writes the registry.
func (d *Daemon) effectiveProject(ctx context.Context, p registry.Project) (registry.Project, string, error) {
	source := "registry"
	if p.CheckCommand == "" {
		source = "none"
	}
	value, err := d.runs.deps.Slicer.Config(ctx, p.Path, "check_command")
	if err != nil {
		return p, source, fmt.Errorf("slicer config check_command failed: %w", err)
	}
	if value = strings.TrimSpace(value); value != "" {
		p.CheckCommand = value
		source = "slicer"
	}
	return p, source, nil
}

// runProject is effectiveProject for a run that is loaded again, where there
// is no plan to show a failed read in: it is logged, and the registry's
// command stays.
func (d *Daemon) runProject(ctx context.Context, p registry.Project) registry.Project {
	eff, _, err := d.effectiveProject(ctx, p)
	if err != nil {
		fmt.Fprintf(os.Stderr, "project %s: %v; using the registry's check command\n", p.Name, err)
	}
	return eff
}

// NoCheckRefusalMessage is why a start on a project with no check command is
// refused, and how to fix it (adj 191, launch.no-check-command). The command
// line and the daemon say it the same way.
func NoCheckRefusalMessage(project string) string {
	return "project " + project + ": " + engine.NoCheckMessage(project)
}

func noCheckRefusal(project string) error {
	return &ipc.Error{Code: CodeRefused, Message: NoCheckRefusalMessage(project)}
}

func (d *Daemon) startRun(ctx context.Context, p RunParams) (runrec.Record, error) {
	reply, err := d.startRunReply(ctx, p, "")
	return reply.Record, err
}

// startRunReply starts the slice, or resumes the stopped run of the item when
// its worktree is unchanged (S296, *proposed*; owner decision 2026-11-07). The
// message says which, and why a stopped run was not resumed. matrixNote is why
// the role matrix sync before the launch did not write (S2210, adj 1457); the
// launch goes on and the message carries the note.
func (d *Daemon) startRunReply(ctx context.Context, p RunParams, matrixNote string) (RunReply, error) {
	plan, err := d.planRun(ctx, p)
	if err != nil {
		return RunReply{}, err
	}
	plan.MatrixNote = matrixNote
	if !p.AllowNoCheck && plan.effective.CheckCommand == "" {
		return RunReply{}, noCheckRefusal(plan.project.Name)
	}
	if len(plan.unspecified) > 0 {
		return RunReply{}, &ipc.Error{Code: CodeRefused, Message: fmt.Sprintf("%s; write them with ork spec draft %s %s --apply or slicer edit %s --section NAME, then start again", unspecifiedWarning(p.Item, plan.emptyUnspecified, plan.placeholders), plan.project.Name, p.Item, p.Item)}
	}
	if len(plan.checkFindings) > 0 || len(plan.proposedFindings) > 0 {
		var sentences []string
		if len(plan.checkFindings) > 0 {
			sentences = append(sentences, fmt.Sprintf("%s: %s; edit the Check section, then start again", p.Item, strings.Join(plan.checkFindings, "; ")))
		}
		if len(plan.proposedFindings) > 0 {
			sentences = append(sentences, fmt.Sprintf("%s: %s; edit the Implement step, then start again", p.Item, strings.Join(plan.proposedFindings, "; ")))
		}
		return RunReply{}, &ipc.Error{Code: CodeRefused, Message: strings.Join(sentences, " ")}
	}
	if err := d.restoreRunSpecAnswers(ctx, plan.project, p.Item); err != nil {
		return RunReply{}, err
	}
	if p.Expected != nil {
		// The matrix note is not part of what the owner confirmed: a note that
		// differs from the plan's does not stop the start (S2210).
		expected, current := *p.Expected, *plan
		expected.MatrixNote, current.MatrixNote = "", ""
		shown, _ := json.Marshal(&expected)
		now, _ := json.Marshal(&current)
		// The trial note's count changes as runs start; a count change alone
		// must not refuse a confirmed start (adj 1459). admitRun recounts.
		normalize := func(b []byte) string {
			return trialCountRE.ReplaceAllString(string(b), "trial run: size $1, # of $2 runs left")
		}
		if normalize(shown) != normalize(now) {
			return RunReply{}, errors.New("plan changed; run the command again to confirm it")
		}
	}
	// A local implementer on a slice above size S runs its slivers, which the
	// spec check carves and files (S359, *proposed*; owner decision 2026-11-16,
	// adj 396). A start never carves: with no slivers filed yet, the owner has
	// not seen the chain, so the start refuses instead of running the slice whole.
	if plan.Carve {
		return RunReply{}, &ipc.Error{Code: CodeRefused, Message: fmt.Sprintf("%s has no slivers filed yet, and a local implementer runs a slice above size S only as slivers. The spec check carves them: run it first, then confirm the chain it plans, or pick a cloud implementer.", p.Item)}
	}
	// The tree is fingerprinted here, outside the locks; admitRun re-checks
	// under the lock that the run it probed is unchanged.
	probe := d.probeResume(ctx, plan.effective, p.Item, plan.Worktree)
	rec, message, resumed, err := d.admitRun(ctx, plan, p, probe)
	if err != nil {
		return RunReply{}, err
	}
	if resumed != nil {
		// The reply waits until the engine applied the resume, so it never
		// shows the run as stopped, and never says resumed when the engine
		// refused the resume after all.
		select {
		case <-ctx.Done():
			return RunReply{}, ctx.Err()
		case <-resumed.applied:
		case <-resumed.done:
		}
		select {
		case <-resumed.applied:
		default:
			err := resumed.result.err
			if err == nil {
				err = fmt.Errorf("stopped run %s was not resumed", resumed.m.engine.Snapshot().ID)
			}
			if engine.IsRefusal(err) {
				err = &ipc.Error{Code: CodeRefused, Message: err.Error()}
			}
			return RunReply{}, err
		}
		rec = resumed.m.engine.Snapshot()
	}
	return RunReply{Record: rec, Message: withMatrixNote(message, matrixNote)}, nil
}

// resumeLaunch is a stopped run an admission resumed: its job started, and
// applied closes once the engine has applied the resume.
type resumeLaunch struct {
	m       *managedRun
	result  *runResult // the resume job's outcome, read once done is closed
	applied chan struct{}
	done    chan struct{}
}

// admitRun admits the planned run under the manager lock: it resumes the
// item's stopped run, or creates and starts a new run.
func (d *Daemon) admitRun(ctx context.Context, plan *RunPlan, p RunParams, probe *resumeProbe) (runrec.Record, string, *resumeLaunch, error) {
	d.runs.specStateMu.Lock()
	defer d.runs.specStateMu.Unlock()
	d.runs.mu.Lock()
	defer d.runs.mu.Unlock()
	if d.runs.closed {
		return runrec.Record{}, "", nil, errors.New("run manager is closed")
	}
	stored, err := d.runs.deps.Store.List()
	if err != nil {
		return runrec.Record{}, "", nil, err
	}
	// A second ordinary run on a worktree is refused. A sliver, alone or in a
	// chain, queues behind the run that owns the parent's worktree (S62).
	behind := false
	for _, r := range stored {
		rec := r.Snapshot()
		if m := d.runs.runs[rec.ID]; m != nil && m.engine != nil {
			rec = m.engine.Snapshot()
		}
		if rec.Worktree == plan.Worktree && d.runs.cleaning[rec.ID] {
			return runrec.Record{}, "", nil, fmt.Errorf("run %s cleanup is in progress", rec.ID)
		}
		if runrec.IsFinal(rec.State) || rec.Worktree != plan.Worktree {
			continue
		}
		if plan.Parent == "" && len(plan.Slivers) == 0 {
			return runrec.Record{}, "", nil, fmt.Errorf("run %s already owns %s", rec.ID, rec.Worktree)
		}
		behind = true
		break
	}
	// Admission is here and only here: owner actions never reach startRun, so
	// approve and stop bypass the caps (adj 122). An answer or retry of a
	// paused run waits for a slot instead (ownerRunReply, adj 177).
	f, err := d.loadRunRegistryLocked()
	if err != nil {
		return runrec.Record{}, "", nil, err
	}
	current, ok := find(f, plan.project.Name)
	if !ok || current.Path != plan.project.Path {
		return runrec.Record{}, "", nil, notFound(plan.project.Name, f)
	}
	// projects.set (S161) holds this lock to save. A set between planRun's
	// read and here, including one of the fields it may change while runs are
	// unfinished (the cap, the budgets, the patterns; S265), would leave the plan
	// on the old fields, so refuse.
	if !reflect.DeepEqual(current, plan.project) {
		return runrec.Record{}, "", nil, errors.New("plan changed; run the command again to confirm it")
	}
	// An item whose newest run is a stopped one with work in its worktree
	// resumes that run when the tree is unchanged, and otherwise starts fresh
	// and says so (S296 Q1, option b).
	wave := p.wave
	if wave == "" {
		wave = newWaveID(time.Now())
	}
	if len(plan.Slivers) > 0 {
		return d.admitChainLocked(ctx, plan, p, wave, behind)
	}
	// current equals plan.project here, so the plan's effective project is
	// current with the check command the run uses (S246).
	// A member held behind another does not resume a stopped run: the resume
	// would start it now (S342, adj 477).
	message := ""
	if len(p.after) == 0 {
		var resumed *resumeLaunch
		var overrides []string
		if len(p.Lineup) > 0 {
			overrides = slices.Sorted(maps.Keys(p.Lineup))
		}
		message, resumed, err = d.autoResumeLocked(ctx, f, plan.effective, p.Item, plan.Worktree, wave, p.waveName, stored, probe, overrides)
		if err != nil {
			return runrec.Record{}, "", nil, err
		}
		if resumed != nil {
			return resumed.m.engine.Snapshot(), message, resumed, nil
		}
	}
	if plan.LocalTrial != "" {
		if left, err := d.trialRunsLeftLocked(plan.project.Name, current.LocalTrial); err != nil {
			return runrec.Record{}, "", nil, err
		} else if left <= 0 {
			return runrec.Record{}, "", nil, errors.New("plan changed; run the command again to confirm it")
		}
	}
	local := engine.IsLocalRun(plan.Lineup)
	if local {
		d.watchLocalSlots()
	}
	// Local admission claims its shared slot after New has saved a queued
	// record. This avoids a check/claim race with spec checks and role slots.
	// A sliver whose parent's worktree is already owned waits, even when a
	// cap slot is free (S62).
	held := len(p.after) > 0
	// A pending daemon restart queues every new run (S1638, owner decision
	// 2026-12-09).
	restart := d.rebuildHoldsStarts()
	queued := local || !d.hasRoomLocked(f, plan.project.Name) || behind || held || restart
	// A spec check that the owner answered gave the item decisions that its
	// worktree's spec lacks; the run carries them into every brief (S116).
	cfg := engine.Config{StopAfter: plan.StopAfter, Project: plan.effective, Item: p.Item, Lineup: plan.Lineup, Split: plan.Split, Budgets: plan.Budgets, Wave: wave, WaveName: p.waveName, After: p.after, Queued: queued, Decisions: d.runs.specs[specKey(plan.project.Name, p.Item)].decisions, Worktree: plan.Worktree, Branch: plan.Branch, Parent: plan.Parent, LocalTrial: plan.LocalTrial}
	var orientation []byte
	if local {
		orientation, err = os.ReadFile(filepath.Join(d.specDir(plan.project.Name, p.Item), "orientation.md"))
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			return runrec.Record{}, "", nil, fmt.Errorf("read orientation: %w", err)
		}
	}
	e, err := engine.New(ctx, d.runDeps(plan.effective), cfg)
	if err != nil {
		return runrec.Record{}, "", nil, err
	}
	if len(orientation) > 0 {
		if err := os.WriteFile(filepath.Join(d.runs.deps.Store.RunDir(e.Snapshot().ID), "orientation.md"), orientation, 0600); err != nil {
			return runrec.Record{}, "", nil, fmt.Errorf("copy orientation: %w", err)
		}
	}
	// The run record now owns the paragraph, including for queued runs.
	if err := os.Remove(filepath.Join(d.specDir(plan.project.Name, p.Item), "answers.json")); err != nil && !errors.Is(err, os.ErrNotExist) {
		fmt.Fprintf(os.Stderr, "remove transferred spec answers: %v\n", err)
	}
	delete(d.runs.specs, specKey(plan.project.Name, p.Item))
	r := &managedRun{engine: e}
	if local && !held && !restart && e.TryReserveLocal() {
		if err := e.Dequeue(); err != nil {
			e.ReleaseLocal()
			return runrec.Record{}, "", nil, err
		}
		queued = false
	}
	rec := e.Snapshot()
	d.runs.runs[rec.ID] = r
	if !queued {
		d.launchRun(r, e.Run)
	}
	return rec, message, nil, nil
}

// admitChainLocked starts one run per sliver in the parent's worktree. The
// first takes a cap slot when one is free and the worktree is free. The rest
// wait, and the chain keeps that one slot until the last sliver ends. The
// caller holds the manager lock.
func (d *Daemon) admitChainLocked(ctx context.Context, plan *RunPlan, p RunParams, wave string, behind bool) (runrec.Record, string, *resumeLaunch, error) {
	chain := newChainID(time.Now())
	f, err := d.loadRunRegistryLocked()
	if err != nil {
		return runrec.Record{}, "", nil, err
	}
	// A pending daemon restart leaves no room: the slivers queue (S1638).
	restart := d.rebuildHoldsStarts()
	room := d.hasRoomLocked(f, plan.project.Name) && !restart
	// engine.New checks one sliver at a time, after earlier ones have started, so
	// check every sliver's cited paths before the first run (adj 1029).
	for _, sliver := range plan.Slivers {
		if err := engine.CheckCitedPaths(ctx, d.runDeps(plan.effective), plan.effective.Path, sliver.Item, plan.Worktree); err != nil {
			return runrec.Record{}, "", nil, err
		}
	}
	var first runrec.Record
	for i, sliver := range plan.Slivers {
		local := engine.IsLocalRun(sliver.Lineup)
		if local {
			d.watchLocalSlots()
		}
		held := len(p.after) > 0
		queued := behind || i > 0 || local || !room || held
		var orientation []byte
		if local {
			orientation, err = os.ReadFile(filepath.Join(d.specDir(plan.project.Name, sliver.Item), "orientation.md"))
			if err != nil && !errors.Is(err, os.ErrNotExist) {
				return runrec.Record{}, "", nil, fmt.Errorf("read orientation: %w", err)
			}
		}
		cfg := engine.Config{
			StopAfter: plan.StopAfter, Project: plan.effective, Item: sliver.Item, Lineup: sliver.Lineup,
			Budgets: plan.Budgets, Wave: wave, WaveName: p.waveName, After: p.after, Queued: queued,
			Decisions: d.runs.specs[specKey(plan.project.Name, sliver.Item)].decisions,
			Worktree:  plan.Worktree, Branch: plan.Branch, Parent: plan.Parent,
			Chain: chain, SliverIndex: sliver.Index, SliverCount: sliver.Count,
			ReviewEachSliver: plan.ReviewEachSliver,
		}
		e, err := engine.New(ctx, d.runDeps(plan.effective), cfg)
		if err != nil {
			return runrec.Record{}, "", nil, err
		}
		if len(orientation) > 0 {
			if err := os.WriteFile(filepath.Join(d.runs.deps.Store.RunDir(e.Snapshot().ID), "orientation.md"), orientation, 0600); err != nil {
				return runrec.Record{}, "", nil, fmt.Errorf("copy orientation: %w", err)
			}
		}
		if i == 0 && !behind && local && !held && !restart && e.TryReserveLocal() {
			if err := e.Dequeue(); err != nil {
				e.ReleaseLocal()
				return runrec.Record{}, "", nil, err
			}
			queued = false
		}
		rec := e.Snapshot()
		d.runs.runs[rec.ID] = &managedRun{engine: e}
		if !queued {
			d.launchRun(d.runs.runs[rec.ID], e.Run)
		}
		if i == 0 {
			first = e.Snapshot()
		}
	}
	for _, id := range append([]string{p.Item}, sliverItems(plan.Slivers)...) {
		if err := os.Remove(filepath.Join(d.specDir(plan.project.Name, id), "answers.json")); err != nil && !errors.Is(err, os.ErrNotExist) {
			fmt.Fprintf(os.Stderr, "remove transferred spec answers: %v\n", err)
		}
		delete(d.runs.specs, specKey(plan.project.Name, id))
	}
	return first, fmt.Sprintf("sliver chain %s: %d slivers, one cap slot", chain, len(plan.Slivers)), nil, nil
}

func sliverItems(slivers []SliverPlan) []string {
	ids := make([]string, len(slivers))
	for i, sliver := range slivers {
		ids[i] = sliver.Item
	}
	return ids
}

// newChainID links the run records of one sliver chain.
func newChainID(now time.Time) string {
	b := make([]byte, 4)
	rand.Read(b)
	return "chain-" + now.UTC().Format("20060102-150405") + "-" + hex.EncodeToString(b)
}

// resumeProbe is what a start learned about the item's stopped run before it
// took the manager lock: the run it looked at and that run's UpdatedAt, and
// whether the resume would be accepted and whether the worktree is still what
// the last implementer round left. Fingerprinting the tree runs git, which
// the start does not do under the lock (S296, *proposed*).
type resumeProbe struct {
	id        string
	updatedAt time.Time
	canErr    error // CanResume's refusal, or a record that could not be opened
	round     int   // the last implementer round
	match     bool  // the worktree equals that round's tree_sha256
	cmpErr    error // why the tree cannot be compared
}

// resumeCandidateLocked is the item's newest run when a start may consider
// resuming it (S296, *proposed*; owner decision 2026-11-07, Q1 option b).
// Only the newest run counts, and only when it is stopped, not dismissed,
// resumable from its record, idle, and holds the planned worktree on disk. A
// dismissed run is the owner's word that the run is done, so a start never
// resumes it. The caller holds the manager lock.
func (d *Daemon) resumeCandidateLocked(proj registry.Project, item, worktree string, stored []*runrec.Run) *runrec.Record {
	var newest *runrec.Record
	for _, r := range stored {
		rec := r.Snapshot()
		if m := d.runs.runs[rec.ID]; m != nil && m.engine != nil {
			rec = m.engine.Snapshot()
		}
		if rec.Project != proj.Name || rec.Item != item {
			continue
		}
		if newest == nil || rec.CreatedAt.After(newest.CreatedAt) || rec.CreatedAt.Equal(newest.CreatedAt) && rec.ID > newest.ID {
			c := rec
			newest = &c
		}
	}
	if newest == nil || newest.State != runrec.StateStopped || !newest.DismissedAt.IsZero() || engine.NotResumable(*newest) != "" || engine.RelandsOnRetry(*newest) || newest.Worktree != worktree {
		return nil
	}
	if m := d.runs.runs[newest.ID]; m != nil && (m.busy || m.stopping || m.filing || m.engine == nil) {
		return nil
	}
	if info, err := os.Stat(newest.Worktree); err != nil || !info.IsDir() {
		return nil
	}
	return newest
}

// probeResume looks at the item's stopped run without the locks held for the
// git calls: the manager lock is taken only to pick the run.
func (d *Daemon) probeResume(ctx context.Context, proj registry.Project, item, worktree string) *resumeProbe {
	d.runs.mu.Lock()
	var cand *runrec.Record
	if stored, err := d.runs.deps.Store.List(); err == nil {
		cand = d.resumeCandidateLocked(proj, item, worktree, stored)
	}
	d.runs.mu.Unlock()
	if cand == nil {
		return nil
	}
	probe := &resumeProbe{id: cand.ID, updatedAt: cand.UpdatedAt}
	run, err := d.runs.deps.Store.Open(cand.ID)
	if err != nil {
		probe.canErr = err
		return probe
	}
	probe.updatedAt = run.Snapshot().UpdatedAt
	e := engine.Load(d.runDeps(proj), proj, run)
	if probe.canErr = e.CanResume(ctx); probe.canErr == nil {
		probe.round, probe.match, probe.cmpErr = e.TreeMatchesLastRound(ctx)
	}
	return probe
}

// freshStart is the message of a start that did not resume the stopped run.
func freshStart(id, why string) string {
	return fmt.Sprintf("started a new run at implementer round 1 in the same worktree; stopped run %s not resumed: %s", id, why)
}

// autoResumeLocked decides what a start does with the stopped run of the item
// (S296, *proposed*; owner decision 2026-11-07, Q1 option b): it resumes the
// run when its worktree is unchanged (the tree fingerprint equals the last
// implementer round's tree_sha256, probed outside the lock), through the same
// resume as ork retry, with the default grant and in the wave of this start.
// Anything else starts fresh, and the message says why. With no free slot the
// start is refused, so the work is not restarted at round 1 behind the
// owner's back; so it is while another action holds the run's record, or when
// the run changed since the probe. The resume uses the stopped run's lineup,
// budgets and stop-after, not the confirmed plan's, so a start with lineup
// roles (overrides, sorted) that would resume is refused instead (S1922). The
// caller holds the manager lock.
func (d *Daemon) autoResumeLocked(ctx context.Context, f *registry.File, proj registry.Project, item, worktree, wave, waveName string, stored []*runrec.Run, probe *resumeProbe, overrides []string) (string, *resumeLaunch, error) {
	cand := d.resumeCandidateLocked(proj, item, worktree, stored)
	if cand == nil && probe == nil {
		return "", nil, nil
	}
	id := ""
	switch {
	case cand != nil:
		id = cand.ID
	case probe != nil:
		id = probe.id
	}
	// A finding action writes the record through a handle of its own while it
	// holds this lock; opening the record beside it could lose its update.
	lock := d.recordLockLocked(id)
	if !lock.TryLock() {
		return "", nil, &ipc.Error{Code: CodeRefused, Message: fmt.Sprintf("stopped run %s is being changed by another action; start again in a moment", id)}
	}
	defer lock.Unlock()
	if cand == nil || probe == nil || probe.id != cand.ID || !probe.updatedAt.Equal(cand.UpdatedAt) {
		return "", nil, &ipc.Error{Code: CodeRefused, Message: fmt.Sprintf("stopped run %s changed while the start was being checked; start again", id)}
	}
	if probe.canErr != nil {
		return freshStart(id, strings.TrimPrefix(probe.canErr.Error(), "run "+id+" ")), nil, nil
	}
	if probe.cmpErr != nil {
		return freshStart(id, probe.cmpErr.Error()), nil, nil
	}
	if !probe.match {
		return freshStart(id, fmt.Sprintf("its worktree changed since implementer round %d", probe.round)), nil, nil
	}
	if len(overrides) > 0 {
		return "", nil, &ipc.Error{Code: CodeRefused, Message: lineupRefusal(id, overrides)}
	}
	run, err := d.runs.deps.Store.Open(id)
	if err != nil {
		return "", nil, err
	}
	e := engine.Load(d.runDeps(proj), proj, run)
	if d.runBlockedByLocked(f, e) != "" || !e.TryReserveLocal() {
		return "", nil, &ipc.Error{Code: CodeRefused, Message: fmt.Sprintf("stopped run %s has work in its worktree and no slot is free; resume it now with ork retry %s, or ork dismiss %s to start a new run", id, id, id)}
	}
	m := &managedRun{engine: e}
	d.runs.runs[id] = m
	launch := &resumeLaunch{m: m, applied: make(chan struct{})}
	var once sync.Once
	d.launchRun(m, func(ctx context.Context) error {
		ctx = engine.WithApplied(engine.WithWaveName(engine.WithWave(ctx, wave), waveName), func() { once.Do(func() { close(launch.applied) }) })
		return e.RetryNote(ctx, "")
	})
	launch.done, launch.result = m.done, m.result
	return fmt.Sprintf("resumed stopped run %s: its worktree is unchanged since implementer round %d; %s; granted 2 more implementer rounds; uses the stopped run's lineup, budgets and stop-after", id, probe.round, engine.ResumeEntry(*cand)), launch, nil
}

// lineupRefusal is the refusal of a start that passed lineup roles (overrides,
// sorted) to an item whose stopped run id would resume (S1922). Only an
// implementer override has ork retry for it, since ork retry takes only
// --implementer.
func lineupRefusal(id string, overrides []string) string {
	flags := make([]string, 0, len(overrides))
	for _, role := range overrides {
		flags = append(flags, "--"+role)
	}
	msg := fmt.Sprintf("stopped run %s would resume with its own lineup, so %s is not applied; ", id, strings.Join(flags, ", "))
	if len(overrides) == 1 && overrides[0] == engine.RoleImplementer {
		return msg + fmt.Sprintf("resume it with that implementer with ork retry %s --implementer VENDOR:MODEL:EFFORT, or ork dismiss %s to start a new run", id, id)
	}
	return msg + fmt.Sprintf("ork dismiss %s to start a new run with it", id)
}

// unfinishedOfItemLocked names another unfinished run of the item. The caller
// holds the manager lock.
func (d *Daemon) unfinishedOfItemLocked(project, item, except string) (string, error) {
	stored, err := d.runs.deps.Store.List()
	if err != nil {
		return "", err
	}
	for _, r := range stored {
		rec := r.Snapshot()
		if m := d.runs.runs[rec.ID]; m != nil && m.engine != nil {
			rec = m.engine.Snapshot()
		}
		if rec.ID != except && rec.Project == project && rec.Item == item && !runrec.IsFinal(rec.State) {
			return rec.ID, nil
		}
	}
	return "", nil
}

// prepareResume readies a retry of a stopped run (S296, *proposed*): it
// refuses a run that cannot be resumed, and replaces the manager's entry of
// the run, or adds one when a daemon restart left none, with an engine built
// from the project as the registry has it now, so a fixed check command
// reaches the resumed run. Anything else, a run that is not stopped, busy or
// unknown, is left to the retry that follows. The record lock keeps a
// finding action from writing through an older handle meanwhile.
//
// The read of slicer's check command (S246) is a command with a deadline, so
// it runs with no lock held: a first pass under the locks decides whether
// there is anything to prepare and copies the registry project, the read
// follows, and a second pass under the locks checks again and installs the
// engine only when the run is still resumable and the project is unchanged.
func (d *Daemon) prepareResume(ctx context.Context, p RunAction) error {
	proj, ok, err := d.resumableProject(p)
	if err != nil || !ok {
		return err
	}
	effective := d.runProject(ctx, proj)
	lock := d.runRecordLock(p.Run)
	lock.Lock()
	defer lock.Unlock()
	d.runs.mu.Lock()
	defer d.runs.mu.Unlock()
	again, ok, err := d.resumableProjectLocked(p)
	if err != nil || !ok {
		return err
	}
	if !reflect.DeepEqual(again, proj) {
		return &ipc.Error{Code: CodeRefused, Message: fmt.Sprintf("project %s or run %s changed while the retry was being prepared; retry again", proj.Name, p.Run)}
	}
	run, err := d.runs.deps.Store.Open(p.Run)
	if err != nil {
		return err
	}
	d.runs.runs[p.Run] = &managedRun{engine: engine.Load(d.runDeps(effective), effective, run)}
	return nil
}

// resumableProject is resumableProjectLocked under the record and manager locks.
func (d *Daemon) resumableProject(p RunAction) (registry.Project, bool, error) {
	lock := d.runRecordLock(p.Run)
	lock.Lock()
	defer lock.Unlock()
	d.runs.mu.Lock()
	defer d.runs.mu.Unlock()
	return d.resumableProjectLocked(p)
}

// resumableProjectLocked refuses a run that cannot be resumed and returns the
// registry project of one that can. ok is false when there is nothing to
// prepare and the retry that follows says the rest. The caller holds the
// record lock and the manager lock.
func (d *Daemon) resumableProjectLocked(p RunAction) (proj registry.Project, ok bool, err error) {
	if d.runs.closed {
		return proj, false, nil
	}
	var rec runrec.Record
	if m := d.runs.runs[p.Run]; m != nil {
		if m.busy || m.stopping || m.filing || m.engine == nil {
			return proj, false, nil
		}
		rec = m.engine.Snapshot()
	} else {
		run, err := d.runs.deps.Store.Open(p.Run)
		if err != nil {
			return proj, false, nil // no such run, or not readable: the retry says so
		}
		rec = run.Snapshot()
	}
	if rec.State == runrec.StateCommitted {
		return proj, false, &ipc.Error{Code: CodeRefused, Message: "run " + p.Run + " is committed; there is nothing to resume"}
	}
	if rec.State != runrec.StateStopped {
		return proj, false, nil
	}
	if why := engine.NotResumable(rec); why != "" {
		return proj, false, &ipc.Error{Code: CodeRefused, Message: why}
	}
	if other, err := d.unfinishedOfItemLocked(rec.Project, rec.Item, rec.ID); err != nil {
		return proj, false, err
	} else if other != "" {
		return proj, false, &ipc.Error{Code: CodeRefused, Message: fmt.Sprintf("run %s cannot resume while run %s of %s is unfinished; ork stop %s first", p.Run, other, rec.Item, other)}
	}
	stored, err := d.runs.deps.Store.List()
	if err != nil {
		return proj, false, err
	}
	if newer := supersededBy(rec, stored); newer != "" {
		return proj, false, &ipc.Error{Code: CodeRefused, Message: fmt.Sprintf("run %s is superseded by run %s, which uses the same worktree; resume or stop %s instead", p.Run, newer, newer)}
	}
	f, err := d.loadRunRegistryLocked()
	if err != nil {
		return proj, false, err
	}
	found, isRegistered := find(f, rec.Project)
	if !isRegistered {
		return proj, false, notFound(rec.Project, f)
	}
	return found, true, nil
}

// supersededBy names a newer run of the same item that uses the same worktree
// as rec, or "". Resuming the older run would continue work the newer run has
// since replaced (S296, *proposed*).
func supersededBy(rec runrec.Record, stored []*runrec.Run) string {
	for _, r := range stored {
		o := r.Snapshot()
		if o.ID == rec.ID || o.Project != rec.Project || o.Item != rec.Item || o.Worktree != rec.Worktree {
			continue
		}
		if o.CreatedAt.After(rec.CreatedAt) || o.CreatedAt.Equal(rec.CreatedAt) && o.ID > rec.ID {
			return o.ID
		}
	}
	return ""
}

// stoppedNext is the command that resumes a stopped run, as ork status and
// ork show print it, or "" when the run cannot be resumed (S296, *proposed*).
func stoppedNext(rec runrec.Record, stored []*runrec.Run) string {
	if engine.NotResumable(rec) != "" || engine.RelandsOnRetry(rec) || supersededBy(rec, stored) != "" {
		return ""
	}
	if info, err := os.Stat(rec.Worktree); err != nil || !info.IsDir() {
		return ""
	}
	return "ork retry " + rec.ID + " [--rounds N] or ork dismiss " + rec.ID
}

// newWaveID returns a wave id in the form docs/state.md shows. A run started
// alone is a wave of one. The generator is proposed.
func newWaveID(now time.Time) string {
	b := make([]byte, 4)
	rand.Read(b)
	return "wave-" + now.UTC().Format("20060102-150405") + "-" + hex.EncodeToString(b)
}

// WaveStartParams carries each chosen item's run.plan inputs, including any
// launch overrides and optional confirmed plan (run.launch-wire).
type WaveStartParams struct {
	Items []RunParams `json:"items"`
	// Name starts a saved wave (S215, *proposed*): the project must have a saved
	// wave of that name and every item must be one of its members. The name is
	// stamped on each run record; the wave id is still a fresh one.
	Name string `json:"name,omitempty"`
}

// WaveAction identifies a wave using the wave- prefix (wave.stop-target).
type WaveAction struct {
	Wave string `json:"wave"`
}

// WaveItemResult reports an admission or stop error without hiding peers.
type WaveItemResult struct {
	Item  string         `json:"item"`
	Run   *runrec.Record `json:"run,omitempty"`
	Error *ipc.Error     `json:"error,omitempty"`
	// Message says what the start did with a stopped run of the item (S296,
	// *proposed*): resumed it, or started fresh and why.
	Message string `json:"message,omitempty"`
}

// WaveResult is the proposed result shape of wave.start and wave.stop.
type WaveResult struct {
	Wave  string           `json:"wave"`
	Name  string           `json:"name,omitempty"` // proposed (S215): the saved wave's name, when wave.start named one
	Items []WaveItemResult `json:"items"`
}

func waveItem(item string, rec runrec.Record, err error, message ...string) WaveItemResult {
	if err != nil {
		return WaveItemResult{Item: item, Error: ipc.ErrorOf(err)}
	}
	res := WaveItemResult{Item: item, Run: &rec}
	if len(message) > 0 {
		res.Message = message[0]
	}
	return res
}

// blockedItems reads slicer's dependency state before any member is admitted.
func (d *Daemon) blockedItems(ctx context.Context, proj registry.Project, params []RunParams) error {
	seen := make(map[string]bool, len(params))
	var ids []string
	var deps []slicercli.ItemDeps
	for _, p := range params {
		id := p.Item
		if seen[id] {
			continue
		}
		seen[id] = true
		ids = append(ids, id)
		item, err := d.runs.deps.Slicer.ItemDeps(ctx, proj.Path, id)
		if err != nil {
			return err
		}
		// The requested id names the item even when lean output omits it.
		item.ID = id
		// A run of a parent's slivers, or a plan that will carve them, is not
		// blocked by its own open slivers (S1475); other blockers still refuse.
		if len(item.BlockedBy) > 0 && (p.Slivers || engine.IsLocalRun(p.Lineup)) {
			if plan, planErr := d.planRun(ctx, p); planErr == nil && (len(plan.Slivers) > 0 || plan.Carve) {
				if children, listErr := d.runs.deps.Slicer.ListChildren(ctx, proj.Path, id); listErr == nil {
					child := make(map[string]bool, len(children))
					for _, c := range children {
						child[c.ID] = true
					}
					kept := item.BlockedBy[:0]
					for _, blocker := range item.BlockedBy {
						if !child[blocker] {
							kept = append(kept, blocker)
						}
					}
					item.BlockedBy = kept
				}
			}
		}
		deps = append(deps, *item)
	}
	titles := map[string]string{}
	for _, item := range deps {
		for _, blocker := range item.BlockedBy {
			if _, read := titles[blocker]; read {
				continue
			}
			// Remember failed reads too: titles are optional, the refusal is not.
			titles[blocker] = ""
			if detail, err := d.runs.deps.Slicer.Show(ctx, proj.Path, blocker); err == nil {
				titles[blocker] = detail.Title
			}
		}
	}
	if message := BlockedMessage(ids, deps, titles); message != "" {
		return &ipc.Error{Code: CodeRefused, Message: message}
	}
	return nil
}

func (d *Daemon) startWave(ctx context.Context, p WaveStartParams) (*WaveResult, error) {
	if len(p.Items) == 0 {
		return nil, badParams(errors.New("wave needs items from one project"))
	}
	project := p.Items[0].Project
	for _, item := range p.Items {
		if project == "" || item.Project != project {
			return nil, badParams(errors.New("wave needs items from one project"))
		}
		if item.Item == "" {
			return nil, badParams(errors.New("wave item is empty"))
		}
	}
	proj, err := d.registered(project)
	if err != nil {
		return nil, err
	}
	// A named wave must be saved, and the items its members, before anything
	// is read from slicer or admitted (S215, *proposed*).
	ids := make([]string, 0, len(p.Items))
	for _, item := range p.Items {
		ids = append(ids, item.Item)
	}
	if p.Name != "" {
		if err := d.checkSavedWave(project, p.Name, ids); err != nil {
			return nil, err
		}
	}
	// A project with no check command refuses the whole wave, before any
	// member is admitted, unless every item carries allow_no_check.
	if proj.CheckCommand == "" && d.runProject(ctx, proj).CheckCommand == "" { // slicer's check_command counts too (S246)
		for _, item := range p.Items {
			if !item.AllowNoCheck {
				return nil, noCheckRefusal(project)
			}
		}
	}
	if err := d.blockedItems(ctx, proj, p.Items); err != nil {
		return nil, err
	}
	// Inspect every Files section before admitting any member.
	if len(p.Items) > 1 {
		first := ""
		for _, item := range p.Items {
			detail, err := d.runs.deps.Slicer.Show(ctx, proj.Path, item.Item)
			if err != nil {
				return nil, err
			}
			if EngineSlice(detail) {
				if first != "" {
					return nil, badParams(errors.New(EngineConflict(first, item.Item)))
				}
				first = item.Item
			}
		}
	}
	// Members that share Files paths start in the typed order: a later one waits
	// until the earlier one lands (S342, *proposed*; adj 477 wave.overlap-order).
	var holds []OrderHold
	var distinct []string
	for _, id := range ids {
		if !slices.Contains(distinct, id) {
			distinct = append(distinct, id)
		}
	}
	if len(distinct) > 1 {
		overlap, err := d.runs.deps.Slicer.DepsOverlap(ctx, proj.Path, distinct...)
		if err != nil {
			return nil, err
		}
		holds = WaveOrder(ids, overlap.Overlap)
	}
	// The role matrix syncs once, before the first member is planned (S2210, adj
	// 1457). A skipped or failed sync is a note on each member; the wave goes on.
	matrixNote := d.matrixSyncNote(ctx, project)
	// A member that did not start leaves no run to wait on.
	failed := map[string]bool{}
	result := &WaveResult{Wave: newWaveID(time.Now()), Name: p.Name, Items: []WaveItemResult{}}
	for _, item := range p.Items {
		item.wave = result.Wave
		item.waveName = p.Name
		behind := holdsOf(holds, item.Item, failed)
		for _, h := range behind {
			item.after = append(item.after, h.After)
		}
		if err := d.specGate(ctx, item.Project, item.Item); err != nil {
			failed[item.Item] = true
			result.Items = append(result.Items, waveItem(item.Item, runrec.Record{}, err))
			continue
		}
		reply, err := d.startRunReply(ctx, item, matrixNote)
		if err != nil {
			failed[item.Item] = true
		} else if len(behind) > 0 {
			reply.Message = withMatrixNote(holdMessage(behind), matrixNote)
		}
		result.Items = append(result.Items, waveItem(item.Item, reply.Record, err, reply.Message))
	}
	return result, nil
}

func (d *Daemon) stopWave(ctx context.Context, p WaveAction) (*WaveResult, error) {
	if !strings.HasPrefix(p.Wave, "wave-") {
		return nil, badParams(errors.New("wave id needs wave- prefix"))
	}
	d.runs.mu.Lock()
	stored, err := d.runs.deps.Store.List()
	if err != nil {
		d.runs.mu.Unlock()
		return nil, err
	}
	var members []runrec.Record
	found := false
	for _, run := range stored {
		rec := run.Snapshot()
		if r := d.runs.runs[rec.ID]; r != nil && r.engine != nil {
			rec = r.engine.Snapshot()
		}
		if rec.Wave != p.Wave {
			continue
		}
		found = true
		if !runrec.IsFinal(rec.State) {
			members = append(members, rec)
		}
	}
	if !found {
		d.runs.mu.Unlock()
		return nil, &ipc.Error{Code: CodeNotFound, Message: "no wave " + p.Wave}
	}
	// Stopping an active member frees a slot. Keep its queued peers from
	// starting before their owner stop has been durably applied.
	d.runs.waveStops[p.Wave]++
	d.runs.mu.Unlock()
	defer func() {
		d.runs.mu.Lock()
		d.runs.waveStops[p.Wave]--
		if d.runs.waveStops[p.Wave] == 0 {
			delete(d.runs.waveStops, p.Wave)
		}
		f, err := d.loadRunRegistryLocked()
		if err != nil {
			fmt.Fprintf(os.Stderr, "start queued runs: %v\n", err)
		}
		d.startQueuedLocked(f)
		d.runs.mu.Unlock()
	}()
	result := &WaveResult{Wave: p.Wave, Items: []WaveItemResult{}}
	for _, rec := range members {
		d.runs.mu.Lock()
		final := false
		if r := d.runs.runs[rec.ID]; r != nil && r.engine != nil {
			final = runrec.IsFinal(r.engine.Snapshot().State)
		}
		d.runs.mu.Unlock()
		if final {
			continue
		}
		stopped, err := d.ownerRun(ctx, MethodRunStop, RunAction{Run: rec.ID})
		result.Items = append(result.Items, waveItem(rec.Item, stopped, err))
	}
	return result, nil
}

// loadRunRegistryLocked remembers successful reads for queue advancement.
// On error it returns the last good registry and the error. Admission still
// requires a fresh read. The caller holds the manager lock.
func (d *Daemon) loadRunRegistryLocked() (*registry.File, error) {
	f, err := d.loadRegistry()
	if err != nil {
		return d.runs.lastRegistry, err
	}
	d.runs.lastRegistry = f
	return f, nil
}

// hasRoomLocked reports whether one more busy frontier run fits under the global cap
// and the project's cap. Zero reads as unset: the global cap then defaults
// and a project has no cap (adj 57, adj 172). Only busy frontier runs hold
// these slots; local reservations are checked by runBlockedByLocked.
// A paused frontier run holds none (adj 122, adj 177). A busy run in state
// land holds none: landing is serialized per project by Landings.Acquire and
// the run runs no role (S731; adj 760 `land.slot-cap`). A paused run whose
// pending step is land needs no slot to resume either (adj 760). The caller
// holds the manager lock.
func (d *Daemon) hasRoomLocked(f *registry.File, project string) bool {
	return d.blockedByLocked(f, project) == ""
}

// blockedByLocked names the cap that leaves no room for one more busy run of
// the project, "project cap N" or "global cap N", or is empty when there is
// room. The project cap is named first when both hold. The caller holds the
// manager lock.
func (d *Daemon) blockedByLocked(f *registry.File, project string) string {
	global := f.GlobalCap
	if global == 0 {
		global = defaultGlobalCap
	}
	projectCap := 0
	if p, ok := find(f, project); ok {
		projectCap = p.Cap
	}
	total, inProject := d.frontierSlotsLocked(project)
	if projectCap != 0 && inProject >= projectCap {
		return fmt.Sprintf("project cap %d", projectCap)
	}
	if total >= global {
		return fmt.Sprintf("global cap %d", global)
	}
	return ""
}

// runBlockedByLocked applies the admitted primary's cap class. Local runs
// that already hold their lifetime reservation need no second slot.
func (d *Daemon) runBlockedByLocked(f *registry.File, e *engine.Engine) string {
	return d.recordBlockedByLocked(f, e.Snapshot(), e.HasLocalReservation())
}

// landingOnly reports that a run needs no cap slot for its landing: its record
// is in state land, or it is paused at a land step, whose retry only re-enters
// landing (adj 760 `land.slot-cap`).
func landingOnly(rec runrec.Record) bool {
	if rec.State == runrec.StateLand {
		return true
	}
	return rec.State == runrec.StatePaused && rec.Pending != nil && rec.Pending.State == runrec.StateLand
}

func (d *Daemon) recordBlockedByLocked(f *registry.File, rec runrec.Record, held bool) string {
	// A landing takes no slot, local or cap (adj 760, S2139): it is checked first,
	// so a local run paused at landing does not wait for a local slot.
	if landingOnly(rec) {
		return ""
	}
	if engine.IsLocalRun(rec.Lineup) {
		if held || d.runs.deps.Vendors.HasSlot("claude-local") {
			return ""
		}
		return fmt.Sprintf("local pool cap %d", d.runs.deps.Vendors.LocalCap())
	}
	return d.blockedByLocked(f, rec.Project)
}

// frontierSlotsLocked counts cap slots. A busy frontier run holds one, unless
// its record is in state land or paused at a land step: landing is serialized
// per project by Landings.Acquire and the run runs no role, so it holds none
// (S731; adj 760 `land.slot-cap`). A sliver chain holds one between its
// slivers too: the slot stays taken from the first sliver that leaves the
// queue until the chain has no queued sliver left, so another run cannot take
// it in the gap. A chain
// that has not started, or that a sliver stopped, holds none. The caller holds
// the manager lock. A running spec-ahead draft or check holds one global slot
// (S1780).
func (d *Daemon) frontierSlotsLocked(project string) (total, inProject int) {
	seen := map[string]bool{}
	add := func(key, proj string) {
		if key == "" || seen[key] {
			return
		}
		seen[key] = true
		total++
		if proj == project {
			inProject++
		}
	}
	chains := map[string][]runrec.Record{}
	for _, r := range d.runs.runs {
		if r.engine == nil {
			continue
		}
		rec := r.engine.Snapshot()
		if rec.Chain != "" && !r.engine.LocalPrimary() {
			chains[rec.Chain] = append(chains[rec.Chain], rec)
		}
		if !r.busy || r.engine.LocalPrimary() || landingOnly(rec) {
			continue
		}
		key := rec.ID
		if rec.Chain != "" {
			key = rec.Chain
		}
		add(key, rec.Project)
	}
	for id, members := range chains {
		if chainHolds(members) {
			add(id, members[0].Project)
		}
	}
	return total + d.runs.specAheadSlots, inProject
}

// slotUseLocked is the slots held now and their caps, counted as admission
// counts them (S1503; adj 1034). The caller holds the manager lock.
func (d *Daemon) slotUseLocked(f *registry.File) SlotUse {
	global := f.GlobalCap
	if global == 0 {
		global = defaultGlobalCap
	}
	total, _ := d.frontierSlotsLocked("")
	return SlotUse{CloudUsed: total, CloudCap: global, LocalUsed: d.runs.deps.Vendors.HeldLocal(), LocalCap: d.runs.deps.Vendors.LocalCap()}
}

// chainHolds reports that a chain has started, has not been stopped, and
// still has a sliver waiting.
func chainHolds(members []runrec.Record) bool {
	admitted, queued, stopped := false, false, false
	for _, m := range members {
		switch m.State {
		case runrec.StateStopped:
			stopped = true
		case runrec.StateQueued:
			queued = true
		default:
			admitted = true
		}
	}
	return admitted && queued && !stopped
}

// sliverBlockedLocked reports that an earlier sliver of this chain has not
// finished, or stopped. The chain does not pass a stopped sliver.
func (d *Daemon) sliverBlockedLocked(rec runrec.Record) bool {
	if rec.Chain == "" || rec.SliverIndex <= 1 {
		return false
	}
	for _, r := range d.runs.runs {
		if r.engine == nil {
			continue
		}
		other := r.engine.Snapshot()
		if other.Chain != rec.Chain || other.SliverIndex >= rec.SliverIndex {
			continue
		}
		if (other.State == runrec.StateStopped && other.DismissedAt.IsZero()) || !runrec.IsFinal(other.State) {
			return true
		}
	}
	return false
}

// worktreeOwnedLocked reports a non-queued run that still holds rec's
// worktree, or a stopped sliver of another chain that keeps the worktree and
// its branch for a retry while a later sliver of that chain has not finished.
func (d *Daemon) worktreeOwnedLocked(rec runrec.Record) bool {
	var all []runrec.Record
	for _, r := range d.runs.runs {
		if r.engine == nil {
			continue
		}
		all = append(all, r.engine.Snapshot())
	}
	for _, other := range all {
		if other.ID == rec.ID || other.Worktree != rec.Worktree {
			continue
		}
		if !runrec.IsFinal(other.State) && other.State != runrec.StateQueued {
			return true
		}
		if other.Chain != "" && other.Chain != rec.Chain && other.State == runrec.StateStopped && other.DismissedAt.IsZero() {
			for _, later := range all {
				if later.Chain == other.Chain && later.SliverIndex > other.SliverIndex && !runrec.IsFinal(later.State) {
					return true
				}
			}
		}
	}
	return false
}

// chainContinuesLocked reports that rec is the waiting sliver of a chain that
// already holds its one cap slot.
func (d *Daemon) chainContinuesLocked(rec runrec.Record) bool {
	if rec.Chain == "" || rec.State != runrec.StateQueued {
		return false
	}
	var members []runrec.Record
	for _, r := range d.runs.runs {
		if r.engine == nil {
			continue
		}
		other := r.engine.Snapshot()
		if other.Chain == rec.Chain {
			members = append(members, other)
		}
	}
	return chainHolds(members)
}

// startQueuedLocked first starts the paused runs whose answer or retry waits
// for a slot, oldest request first, then the oldest queued run whose caps have
// room, and repeats until none fits (adj 177: a waiting resume goes before any
// queued run). The caller holds the manager lock.
func (d *Daemon) startQueuedLocked(f *registry.File) {
	if d.runs.closed || f == nil {
		return
	}
	for _, r := range d.runs.runs {
		if r.engine != nil && r.engine.LocalPrimary() {
			d.watchLocalSlots()
			break
		}
	}
	d.startResumesLocked(f)
	// A pending daemon restart starts no queued run (S1638, owner decision
	// 2026-12-09). Waiting resumes above still start: their role start waits at
	// the hold, as an owner retry does. Queued runs keep their order across the
	// restart with no new code: recoverRuns keeps a queued run queued, and this
	// function sorts by CreatedAt.
	if d.rebuildHoldsStarts() {
		return
	}
	type waiting struct {
		r   *managedRun
		rec runrec.Record
	}
	var queue []waiting
	for _, r := range d.runs.runs {
		if r.busy || r.engine == nil {
			continue
		}
		if rec := r.engine.Snapshot(); rec.State == runrec.StateQueued && d.runs.waveStops[rec.Wave] == 0 {
			queue = append(queue, waiting{r, rec})
		}
	}
	sort.Slice(queue, func(i, j int) bool {
		a, b := queue[i].rec, queue[j].rec
		if !a.CreatedAt.Equal(b.CreatedAt) {
			return a.CreatedAt.Before(b.CreatedAt)
		}
		return a.ID < b.ID
	})
	var all []runrec.Record // read once, and only when a queued run is held
	for _, w := range queue {
		if _, ok := find(f, w.rec.Project); !ok {
			if err := w.r.engine.StopQueued(d.runs.ctx, "project was removed"); err != nil {
				fmt.Fprintf(os.Stderr, "stop queued run %s: %v\n", w.rec.ID, err)
			}
			continue
		}
		// A member held behind another stays queued until that one has landed.
		// An earlier run that stopped or failed does not release it (S342, adj 477).
		if len(w.rec.After) > 0 {
			if all == nil {
				all = d.runRecordsLocked()
			}
			if len(waitingOn(w.rec, all)) > 0 {
				continue
			}
		}
		if d.sliverBlockedLocked(w.rec) || d.worktreeOwnedLocked(w.rec) {
			continue
		}
		// The next sliver of a chain that already holds its slot does not take
		// a second one (S62).
		if (!d.chainContinuesLocked(w.rec) && d.runBlockedByLocked(f, w.r.engine) != "") || !w.r.engine.TryReserveLocal() {
			continue
		}
		if err := w.r.engine.Dequeue(); err != nil {
			w.r.engine.ReleaseLocal()
			fmt.Fprintf(os.Stderr, "start queued run %s: %v\n", w.rec.ID, err)
			continue
		}
		d.launchRun(w.r, w.r.engine.Run)
	}
}

// startResumesLocked starts the waiting resumes that fit, oldest request first.
// A resume of a project that is no longer registered stays for the owner to
// stop. The caller holds the manager lock.
func (d *Daemon) startResumesLocked(f *registry.File) {
	type waiting struct {
		r   *managedRun
		rec runrec.Record
	}
	var resumes []waiting
	for _, r := range d.runs.runs {
		if r.busy || r.stopping || r.engine == nil {
			continue
		}
		if rec := r.engine.Snapshot(); rec.State == runrec.StatePaused && rec.Resume != nil && d.runs.waveStops[rec.Wave] == 0 {
			resumes = append(resumes, waiting{r, rec})
		}
	}
	sort.Slice(resumes, func(i, j int) bool {
		a, b := resumes[i].rec, resumes[j].rec
		if !a.Resume.At.Equal(b.Resume.At) {
			return a.Resume.At.Before(b.Resume.At)
		}
		return a.ID < b.ID
	})
	for _, w := range resumes {
		if _, ok := find(f, w.rec.Project); !ok || d.runBlockedByLocked(f, w.r.engine) != "" {
			continue
		}
		// A landing takes no local slot (adj 760, S2139), so its resume starts
		// even when the pool is full. Any other resume takes one first.
		held := w.r.engine.HasLocalReservation()
		took := false
		if !landingOnly(w.rec) {
			if !w.r.engine.TryReserveLocal() {
				continue
			}
			took = !held
		}
		// The request leaves the record first: a start the engine refuses is
		// not tried again at the next free slot.
		if err := w.r.engine.ClearResume(); err != nil {
			if took {
				w.r.engine.ReleaseLocal()
			}
			fmt.Fprintf(os.Stderr, "start waiting resume %s: %v\n", w.rec.ID, err)
			continue
		}
		req := w.rec.Resume
		d.launchRun(w.r, d.resumeJob(w.r, req.Method, RunAction{Run: w.rec.ID, Text: req.Text, Rounds: req.Rounds, AcceptShape: req.AcceptShape, Again: req.Again, Allow: req.Allow, RestartChain: req.RestartChain, MergeMain: req.MergeMain, Implementer: req.Implementer, Adj: req.Adj, By: req.By, Read: keptReadPaths(w.r.engine, w.rec.ID, req.Read)}, nil))
	}
}

// keptReadPaths returns the read paths of a waiting answer that still pass the
// engine's check when its resume starts (adj 1274). A path that fails now, such as
// one deleted since the answer, is left out with a line on stderr, so the answer
// still goes in, as a later round leaves such a path out.
func keptReadPaths(e *engine.Engine, id string, paths []string) []string {
	var kept []string
	for _, p := range paths {
		ok, err := e.CheckReadPaths([]string{p})
		if err != nil {
			fmt.Fprintf(os.Stderr, "start waiting resume %s: left out read path %s: %v\n", id, p, err)
			continue
		}
		kept = append(kept, ok...)
	}
	return kept
}

// fileWaitingAnswerLocked files the owner's answer of a run in adj for a resume
// that waits for a slot. The adj calls run outside the manager lock, so
// r.filing keeps every other owner action of the run out, and a stop waits for
// r.filed. It returns with the lock held and r.filing cleared, whatever the
// outcome. Anything that touched the run meanwhile (a stop or job in flight, a
// closed manager, another state) is a change: the caller stores no resume and
// starts no job (S274).
func (d *Daemon) fileWaitingAnswerLocked(ctx context.Context, r *managedRun, p RunAction) (string, error) {
	r.filing, r.filed = true, make(chan struct{})
	d.runs.mu.Unlock()
	notice, err := r.engine.FileAnswer(ctx, p.Text, p.By)
	d.runs.mu.Lock()
	r.filing = false
	close(r.filed)
	if err != nil {
		return "", err
	}
	if d.runs.closed {
		return "", errors.New("run manager is closed")
	}
	rec := r.engine.Snapshot()
	if r.busy || r.stopping || r.stop != nil || rec.State != runrec.StatePaused || rec.Pending == nil || rec.Pending.Kind != runrec.PendingQuestion || rec.Resume != nil {
		return "", fmt.Errorf("run %s changed while its answer was filed in adj; check ork status", p.Run)
	}
	return notice, nil
}

// runAnswerFilingLocked says whether a run.answer is filed in adj and under
// whose name (S355, *proposed*; adj 524, adj 525). The owner is the caller's By,
// else the registry's owner. The daemon files by default when the question has
// a decision key, the project uses adj and an owner is known; NoAdj opts the
// call out, and the registry's file_answers off stops it for every caller. An
// explicit Adj files without the project check and is refused later when no
// owner is known. The notice says why a wanted filing did not happen (no
// owner, or file_answers off in a project that has adj). The
// caller holds the manager lock and has checked that a question is pending.
func (d *Daemon) runAnswerFilingLocked(rec runrec.Record, p RunAction) (adj bool, by, notice string) {
	by = strings.TrimSpace(p.By)
	f, err := d.loadRunRegistryLocked()
	if err != nil {
		fmt.Fprintf(os.Stderr, "answer %s: %v\n", p.Run, err)
	}
	if f == nil {
		return p.Adj && !p.NoAdj, by, ""
	}
	by = engine.ResolveOwner(p.By, f.Owner)
	if p.NoAdj || rec.Pending.Key == "" {
		return false, by, ""
	}
	proj, _ := find(f, rec.Project)
	if !f.FileAnswersOn() {
		// An answer that would have been filed says why it was not.
		if p.Adj || proj.Adj {
			return false, by, "file_answers is off; answer not filed in adj (ork settings set --file-answers on)"
		}
		return false, by, ""
	}
	if p.Adj {
		return true, by, ""
	}
	if !proj.Adj {
		return false, by, ""
	}
	if by == "" {
		return false, by, "no owner set; run ork settings set --owner NAME (answer not filed in adj)"
	}
	return true, by, ""
}

// queueAnswerLocked keeps the owner's answer to a question that a role raised
// while roles of the run still run, and returns at once (S1861). The job's end
// applies it (applyQueuedAnswerLocked). The adj checks are those of a waiting
// answer (S355). The caller holds the manager lock and gives it up.
func (d *Daemon) queueAnswerLocked(r *managedRun, p RunAction, roles string) (RunReply, error) {
	if r.queuedAnswer != nil {
		return RunReply{}, fmt.Errorf("run %s already has a queued answer; use ork stop %s", p.Run, p.Run)
	}
	if strings.TrimSpace(p.Text) == "" {
		return RunReply{}, errors.New("run needs a pending question and a non-empty answer")
	}
	rec := r.engine.Snapshot()
	// ork answers a routine question itself when the role ends (S1899). Queuing
	// the owner's answer to it would let that answer land on the next question.
	if d.routineQuestionLocked(rec) {
		return RunReply{}, fmt.Errorf("ork answers this routine question itself when %s ends; the answer is not queued", roles)
	}
	var notFiled string
	p.Adj, p.By, notFiled = d.runAnswerFilingLocked(rec, p)
	if p.Adj && rec.Pending.Key != "" && strings.TrimSpace(p.By) == "" {
		return RunReply{}, errors.New("ADJ_DECIDED_BY is unset and no owner is set; set it in the caller or run ork settings set --owner NAME before filing an answer in adj")
	}
	queued := p
	r.queuedAnswer = &queued
	if rec.Pending != nil {
		r.queuedFor = *rec.Pending
	}
	message := "answer queued; ork applies it when " + roles + " ends"
	if notFiled != "" {
		message = notFiled + "; " + message
	}
	return RunReply{Record: rec, Message: message}, nil
}

// applyQueuedAnswerLocked hands an answer queued while a role of the run ran to
// the waiting-resume path, which starts it when a slot fits, as any waiting
// answer (S1861). A run that no longer waits for an answer drops it. The caller
// holds the manager lock.
func (d *Daemon) applyQueuedAnswerLocked(r *managedRun, q RunAction) {
	rec := r.engine.Snapshot()
	if rec.State != runrec.StatePaused || rec.Pending == nil || rec.Pending.Kind != runrec.PendingQuestion || rec.Resume != nil {
		fmt.Fprintf(os.Stderr, "queued answer of %s dropped: the run no longer waits for an answer\n", q.Run)
		return
	}
	// The answer was given for the question queuedFor. A run that now waits on
	// another question takes no answer meant for the old one (S1899).
	if !sameQuestion(*rec.Pending, r.queuedFor) {
		fmt.Fprintf(os.Stderr, "queued answer of %s dropped: the run now waits on another question\n", q.Run)
		return
	}
	req := runrec.ResumeRequest{Method: runrec.ResumeAnswer, Text: q.Text, Adj: q.Adj, By: q.By, Read: q.Read, At: time.Now()}
	if err := r.engine.SetResume(req); err != nil {
		fmt.Fprintf(os.Stderr, "queued answer of %s dropped: %v\n", q.Run, err)
	}
}

// sameQuestion reports whether a and b are one pending question: its kind, role,
// round and text (S1899).
func sameQuestion(a, b runrec.Pending) bool {
	return a.Kind == b.Kind && a.Role == b.Role && a.Round == b.Round && a.Question == b.Question
}

// queuedAnswerLocked says whether the owner's answer to the run's question is
// queued (S1861). The caller holds d.runs.mu.
func (d *Daemon) queuedAnswerLocked(id string) bool {
	m := d.runs.runs[id]
	return m != nil && m.queuedAnswer != nil
}

// resumeJob is the job of an answer or a retry of a paused run. Both the owner
// action and a waiting resume that starts later run it. A filed adj notice
// goes to message when it is not nil.
func (d *Daemon) resumeJob(r *managedRun, method string, p RunAction, message *string) func(context.Context) error {
	if method == MethodRunAnswer || method == runrec.ResumeAnswer {
		return func(ctx context.Context) error {
			if p.Adj {
				notice, err := r.engine.FileAnswer(ctx, p.Text, p.By)
				if err != nil {
					return err
				}
				if message != nil {
					*message = notice
				}
			}
			return r.engine.Answer(ctx, p.Text, p.Read...)
		}
	}
	return func(ctx context.Context) error {
		return r.engine.RetryWith(ctx, engine.RetryOptions{Note: p.Text, Rounds: p.Rounds, AcceptShape: p.AcceptShape, Again: p.Again, Allow: p.Allow, RestartChain: p.RestartChain, MergeMain: p.MergeMain, Implementer: p.Implementer})
	}
}

// launchRun starts a job with the manager lock held. When the job ends it
// starts the queued runs that now fit.
func (d *Daemon) launchRun(r *managedRun, fn func(context.Context) error) {
	ctx, cancel := context.WithCancel(d.runs.ctx)
	r.cancel = cancel
	r.busy = true
	r.done = make(chan struct{})
	r.result = &runResult{}
	r.failure = nil
	r.recoveryFailed = false
	r.stop = nil // a handle left by an earlier stop must not join this job
	if r.queuedResume != nil {
		r.queuedResume.begin(r.done, r.result)
		r.queuedResume = nil
	}
	result := r.result
	d.runs.wg.Add(1)
	go func() {
		defer d.runs.wg.Done()
		defer cancel()
		landedBefore := !r.engine.Snapshot().LandedAt.IsZero()
		var landMark ciPushMark
		if !landedBefore {
			landMark = d.markLandingPush(r.engine.Snapshot().Project)
		}
		err := fn(ctx)
		if !r.engine.Snapshot().LandedAt.IsZero() {
			d.runs.specStateMu.Lock()
			defer d.runs.specStateMu.Unlock()
		}
		d.runs.mu.Lock()
		result.err = err
		// A refusal changed nothing: the caller has the text, and the run row
		// shows no error for it (S141).
		if !errors.Is(err, context.Canceled) && !engine.IsRefusal(err) {
			r.failure = err
		}
		result.record = r.engine.Snapshot()
		// A job that ends waiting gives its local slot back (adj 1341, S2139), also
		// when a resume ended before the engine's advance released it.
		if state := result.record.State; runrec.IsFinal(state) || state == runrec.StateAwaitingApproval || state == runrec.StatePaused {
			r.engine.ReleaseLocal()
		}
		if !result.record.LandedAt.IsZero() {
			d.removeSpecDirLocked(result.record.Project, result.record.Item)
		}
		r.busy = false
		if q := r.queuedAnswer; q != nil {
			r.queuedAnswer = nil
			d.applyQueuedAnswerLocked(r, *q)
		}
		close(r.done)
		f, err := d.loadRunRegistryLocked()
		if err != nil {
			fmt.Fprintf(os.Stderr, "start queued runs: %v\n", err)
		}
		d.startQueuedLocked(f)
		d.runs.mu.Unlock()
		d.rebuildKick() // a drain looks again: this run's job is over
		if !landedBefore && !result.record.LandedAt.IsZero() {
			d.startPushCIWatch(d.runs.ctx, landMark)
		}
	}()
}

// ResumeWaitNote is the owner's notice when an answer or retry waits for a slot.
const ResumeWaitNote = "resume waits for a slot; it starts before queued runs"

// RunReply adds a proposed transient notice to the usual run record reply.
type RunReply struct {
	runrec.Record
	Message string `json:"message,omitempty"`
	// Deferred lists the human checks a run.approve with later_checks, or a
	// run.check with all, marked later, as "N. text" (S316, *proposed*).
	Deferred []string `json:"deferred,omitempty"`
}

func (d *Daemon) ownerRun(ctx context.Context, method string, p RunAction) (runrec.Record, error) {
	reply, err := d.ownerRunReply(ctx, method, p)
	return reply.Record, err
}

func (d *Daemon) ownerRunReply(ctx context.Context, method string, p RunAction) (RunReply, error) {
	d.runs.mu.Lock()
	if d.runs.closed {
		d.runs.mu.Unlock()
		return RunReply{}, errors.New("run manager is closed")
	}
	r := d.runs.runs[p.Run]
	if r == nil {
		text := "no run " + p.Run
		// The slicer relay run id is not an ork run id; name the ork run (S237).
		for id, m := range d.runs.runs {
			if m.engine != nil && p.Run != "" && m.engine.Snapshot().RelayRun == p.Run {
				text += "; that is the slicer run of ork run " + id
				break
			}
		}
		d.runs.mu.Unlock()
		return RunReply{}, &ipc.Error{Code: CodeNotFound, Message: text}
	}
	if r.engine == nil {
		run, err := d.runs.deps.Store.Open(p.Run)
		failure := r.failure
		d.runs.mu.Unlock()
		if err != nil {
			return RunReply{}, err
		}
		return RunReply{Record: run.Snapshot()}, failure
	}
	// A stop waits for an answer that is being filed in adj, then stops the run:
	// it must not start a job beside the filing (S274).
	for method == MethodRunStop && r.filing {
		filed := r.filed
		d.runs.mu.Unlock()
		select {
		case <-filed:
		case <-ctx.Done():
			return RunReply{}, ctx.Err()
		}
		d.runs.mu.Lock()
		if d.runs.closed {
			d.runs.mu.Unlock()
			return RunReply{}, errors.New("run manager is closed")
		}
	}
	// A stop that arrives while another stop is in flight joins it.
	if method == MethodRunStop && r.stop != nil && (r.busy || r.stopping) {
		rec, err := d.joinStop(ctx, r.stop)
		return RunReply{Record: rec}, err
	}
	if r.stopping {
		d.runs.mu.Unlock()
		return RunReply{}, fmt.Errorf("run %s is stopping", p.Run)
	}
	// adj 1274, roles.answer-read-grant: an answer's read paths are checked before
	// anything is answered, queued or filed in adj. A permission answer takes none.
	if method == MethodRunAnswer && len(p.Read) > 0 {
		if d.firstPermissionLocked(p.Run) != nil {
			d.runs.mu.Unlock()
			return RunReply{}, &ipc.Error{Code: CodeRefused, Message: "a permission answer takes no --read path; a read grant goes with an answer to a question"}
		}
		paths, err := r.engine.CheckReadPaths(p.Read)
		if err != nil {
			d.runs.mu.Unlock()
			if engine.IsRefusal(err) {
				err = &ipc.Error{Code: CodeRefused, Message: err.Error()}
			}
			return RunReply{}, err
		}
		p.Read = paths
	}
	if method == MethodRunAnswer {
		if waiting := d.firstPermissionLocked(p.Run); waiting != nil {
			answer, err := permissionAnswer(p.Text)
			if err != nil {
				d.runs.mu.Unlock()
				return RunReply{}, err
			}
			select {
			case waiting.reply <- answer:
			default:
				d.runs.mu.Unlock()
				return RunReply{}, fmt.Errorf("permission answer is already being delivered")
			}
			waiting.answered = true
			rec := r.engine.Snapshot()
			d.runs.mu.Unlock()
			return RunReply{Record: rec}, nil
		}
	}
	if (r.busy || r.filing) && method != MethodRunStop {
		busy, last := r.busy, r.lastPermission
		// S1739, S1861: a question that a role raised while another role still
		// runs is answered once that role ends. ork queues the answer here and
		// applies it when the job ends (launchRun).
		if method == MethodRunAnswer && busy {
			if roles := d.questionWaitRolesLocked(p.Run, r.engine.Snapshot()); roles != "" {
				reply, err := d.queueAnswerLocked(r, p, roles)
				d.runs.mu.Unlock()
				return reply, err
			}
		}
		d.runs.mu.Unlock()
		if method == MethodRunRetry {
			return RunReply{}, fmt.Errorf("run %s is busy; use ork stop %s to stop it", p.Run, p.Run)
		}
		// S1362: an answer that finds no waiting call says so and names the
		// run's last permission call, how it ended and how long ago.
		if method == MethodRunAnswer && busy {
			if last != nil {
				return RunReply{}, fmt.Errorf("run %s is busy: no permission question waits now; the last one (call %d) %s %s ago", p.Run, last.seq, last.outcome, time.Since(last.at).Round(time.Second))
			}
			return RunReply{}, fmt.Errorf("run %s is busy: its role runs and no permission question waits", p.Run)
		}
		return RunReply{}, fmt.Errorf("run %s is busy", p.Run)
	}
	// Only a stop leaves a handle for later stops to join; any other job clears it.
	var call *stopCall
	if method == MethodRunStop {
		call = &stopCall{started: make(chan struct{})}
		r.queuedAnswer = nil // a stop drops the answer queued for the running role (S1861)
	}
	r.stop = call
	if r.busy {
		r.stopping = true
		r.cancel()
		done := r.done
		d.runs.mu.Unlock()
		<-done
		d.runs.mu.Lock()
		if d.runs.closed {
			call.abandon(errors.New("run manager is closed"))
			d.runs.mu.Unlock()
			return RunReply{}, errors.New("run manager is closed")
		}
	}
	r.stopping = false
	// A resume that waits for a slot blocks a second answer or retry of either
	// kind: the owner hears that one waits, not that the pause has another kind.
	if (method == MethodRunAnswer || method == MethodRunRetry) && r.engine.Snapshot().Resume != nil {
		d.runs.mu.Unlock()
		return RunReply{}, fmt.Errorf("run %s already has a resume waiting; use ork stop %s", p.Run, p.Run)
	}
	var fn func(context.Context) error
	var message string
	var deferred []string // set by the job; read once the job is done
	var resume *runrec.ResumeRequest
	switch method {
	case MethodRunAnswer:
		rec := r.engine.Snapshot()
		if rec.State == runrec.StatePaused && (rec.Pending == nil || rec.Pending.Kind != runrec.PendingQuestion) {
			d.runs.mu.Unlock()
			return RunReply{}, fmt.Errorf("run %s has no pending question; use ork retry %s", p.Run, p.Run)
		}
		if strings.TrimSpace(p.Text) == "" || rec.State != runrec.StatePaused || rec.Pending == nil || rec.Pending.Kind != runrec.PendingQuestion {
			d.runs.mu.Unlock()
			return RunReply{}, errors.New("run needs a pending question and a non-empty answer")
		}
		var notFiled string
		p.Adj, p.By, notFiled = d.runAnswerFilingLocked(rec, p)
		if p.Adj && rec.Pending.Key != "" && strings.TrimSpace(p.By) == "" {
			d.runs.mu.Unlock()
			return RunReply{}, errors.New("ADJ_DECIDED_BY is unset and no owner is set; set it in the caller or run ork settings set --owner NAME before filing an answer in adj")
		}
		message = notFiled
		fn = d.resumeJob(r, method, p, &message)
		resume = &runrec.ResumeRequest{Method: runrec.ResumeAnswer, Text: p.Text, Adj: p.Adj, By: p.By, Read: p.Read}
	case MethodRunRetry:
		rec := r.engine.Snapshot()
		if rec.State == runrec.StateStopped {
			// A stopped run resumes from its worktree (prepareResume built
			// this engine from the current project). Owner actions bypass
			// frontier caps (adj 122); a local run reacquires its pool slot
			// when the engine advances.
			fn = d.resumeJob(r, method, p, nil)
			break
		}
		if rec.State != runrec.StatePaused || rec.Pending == nil {
			d.runs.mu.Unlock()
			return RunReply{}, fmt.Errorf("run %s is not paused with a pending step; use ork stop %s to stop it", p.Run, p.Run)
		}
		if rec.Pending.Kind == runrec.PendingQuestion {
			d.runs.mu.Unlock()
			return RunReply{}, fmt.Errorf("run %s waits for an answer; use ork answer %s TEXT or ork stop %s", p.Run, p.Run, p.Run)
		}
		fn = d.resumeJob(r, method, p, nil)
		resume = &runrec.ResumeRequest{Method: runrec.ResumeRetry, Text: p.Text, Rounds: p.Rounds, AcceptShape: p.AcceptShape, Again: p.Again, Allow: p.Allow, RestartChain: p.RestartChain, MergeMain: p.MergeMain, Implementer: p.Implementer}
	case MethodRunApprove:
		fn = r.engine.Approve
		if p.LaterChecks {
			fn = func(ctx context.Context) (err error) {
				deferred, err = r.engine.ApproveLater(ctx)
				return err
			}
		}
	case MethodRunFix:
		fn = func(ctx context.Context) error { return r.engine.Fix(ctx, p.Text) }
	case MethodRunCheck:
		fn = func(context.Context) error { return r.engine.MarkCheck(p.Check, p.State) }
		if p.All {
			// Ticking says the owner looked, so all marks later only (adj 234).
			if p.State != runrec.CheckLater {
				d.runs.mu.Unlock()
				return RunReply{}, &ipc.Error{Code: CodeRefused, Message: "all marks checks later only; tick each check on its own"}
			}
			fn = func(context.Context) (err error) {
				deferred, err = r.engine.MarkOpenLater()
				return err
			}
		}
	case MethodRunStop:
		fn = func(ctx context.Context) error {
			// A cancelled round leaves its role live in the record. Reconcile checks
			// and kills any surviving group before recording the owner's stop.
			if err := r.engine.Reconcile(ctx); err != nil {
				d.runs.mu.Lock()
				r.recoveryFailed = true
				d.runs.mu.Unlock()
				return err
			}
			return r.engine.Stop(ctx, "CLI stop")
		}
	default:
		d.runs.mu.Unlock()
		return RunReply{}, errors.New("unknown owner action")
	}
	// A paused run holds no slot, so its answer or retry needs one (adj 177). With
	// none free the request is kept in the record, and the run starts ahead of
	// queued runs when a slot frees (startResumesLocked). Only CLI --wait joins
	// that future job; other callers hear the slot-wait notice at once.
	if resume != nil {
		f, err := d.loadRunRegistryLocked()
		if err != nil {
			fmt.Fprintf(os.Stderr, "resume %s: %v\n", p.Run, err)
		}
		waits := f != nil && d.runBlockedByLocked(f, r.engine) != ""
		if waits && resume.Adj && r.engine.Snapshot().Pending.Key != "" {
			// The answer goes to adj now; only the engine resume waits.
			notice, err := d.fileWaitingAnswerLocked(d.runs.ctx, r, p)
			if err != nil {
				d.runs.mu.Unlock()
				return RunReply{}, err
			}
			// Filed: neither the waiting resume nor a start files it again.
			message, resume.Adj = notice, false
			fn = d.resumeJob(r, method, RunAction{Run: p.Run, Text: p.Text, Read: p.Read}, nil)
			if f, err = d.loadRunRegistryLocked(); err != nil {
				fmt.Fprintf(os.Stderr, "resume %s: %v\n", p.Run, err)
			}
			waits = f != nil && d.runBlockedByLocked(f, r.engine) != ""
		}
		if waits {
			resume.At = time.Now()
			err := r.engine.SetResume(*resume)
			rec := r.engine.Snapshot()
			if err == nil && p.WaitQueued {
				queued := &stopCall{started: make(chan struct{})}
				r.queuedResume = queued
				rec, err := d.joinStop(ctx, queued)
				return d.finishOwnerReply(ctx, r, p.Run, RunReply{Record: rec, Message: message}, err)
			}
			d.runs.mu.Unlock()
			if engine.IsRefusal(err) {
				err = &ipc.Error{Code: CodeRefused, Message: err.Error()}
			}
			if err != nil {
				return RunReply{}, err
			}
			note := ResumeWaitNote
			if message != "" {
				note = message + "; " + note
			}
			return RunReply{Record: rec, Message: note}, nil
		}
	}
	// A caller that asks not to wait is answered once the engine has applied the
	// action and the run has left its pause; the job goes on under the manager's
	// context (S237). A refusal never fires the hook, so it comes back on done.
	var appliedCh chan struct{}
	if p.NoWait && (method == MethodRunAnswer || method == MethodRunRetry) {
		appliedCh = make(chan struct{})
		var once sync.Once
		run := fn
		fn = func(ctx context.Context) error {
			return run(engine.WithApplied(ctx, func() { once.Do(func() { close(appliedCh) }) }))
		}
	}
	d.launchRun(r, fn)
	r.stop = call // launchRun cleared the handle; a stop sets it again for later stops to join
	if call != nil {
		call.begin(r.done, r.result)
	}
	result := r.result
	done := r.done
	d.runs.mu.Unlock()
	// Owner commands return once the engine has durably applied the action
	// and, unless the caller asked not to wait, the run rests.
	select {
	case <-ctx.Done():
		return RunReply{}, ctx.Err()
	case <-appliedCh: // nil when the caller waits
		select {
		case <-done: // the job also ended: its result, and any error, is the reply
		default:
			return RunReply{Record: r.engine.Snapshot(), Message: message}, nil
		}
	case <-done:
	}
	return d.finishOwnerReply(ctx, r, p.Run, RunReply{Record: result.record, Message: message, Deferred: deferred}, result.err)
}

// finishOwnerReply keeps the filing notice when a stop cancelled either an
// immediate answer or a queued answer whose resumed round has now started.
func (d *Daemon) finishOwnerReply(ctx context.Context, r *managedRun, id string, reply RunReply, err error) (RunReply, error) {
	if errors.Is(err, context.Canceled) && reply.Message != "" {
		d.runs.mu.Lock()
		if stop := r.stop; stop != nil {
			rec, stopErr := d.joinStop(ctx, stop)
			if stopErr != nil {
				return RunReply{}, stopErr
			}
			if number, filed := strings.CutPrefix(reply.Message, "decided in adj as #"); filed {
				reply.Message = fmt.Sprintf("run %s was stopped; answer filed in adj as #%s", id, number)
			} else {
				reply.Message = fmt.Sprintf("run %s was stopped; %s", id, reply.Message)
			}
			reply.Record = rec
			return reply, nil
		}
		d.runs.mu.Unlock()
	}
	if engine.IsRefusal(err) {
		// A refusal has its own wire code, so a client shows its text as it is (S141).
		err = &ipc.Error{Code: CodeRefused, Message: err.Error()}
	}
	return reply, err
}

// joinStop waits for the stop in flight and returns its outcome. The caller
// holds the manager lock and gives it up.
func (d *Daemon) joinStop(ctx context.Context, c *stopCall) (runrec.Record, error) {
	d.runs.mu.Unlock()
	select {
	case <-ctx.Done():
		return runrec.Record{}, ctx.Err()
	case <-d.runs.ctx.Done():
		return runrec.Record{}, d.runs.ctx.Err()
	case <-c.started:
	}
	select {
	case <-ctx.Done():
		return runrec.Record{}, ctx.Err()
	case <-d.runs.ctx.Done():
		return runrec.Record{}, d.runs.ctx.Err()
	case <-c.done:
	}
	return c.result.record, c.result.err
}

// fileFinding files a later finding of a run as a slice. It does not take the
// run's owner-action turn: the run may be busy, and a role keeps running.
func (d *Daemon) fileFinding(ctx context.Context, p RunAction) (RunReply, error) {
	return d.findingAction(ctx, p, false)
}

func (d *Daemon) findingAction(ctx context.Context, p RunAction, answer bool) (RunReply, error) {
	lock := d.runRecordLock(p.Run)
	lock.Lock()
	defer lock.Unlock()
	d.runs.mu.Lock()
	if d.runs.closed {
		d.runs.mu.Unlock()
		return RunReply{}, errors.New("run manager is closed")
	}
	var eng *engine.Engine
	if r := d.runs.runs[p.Run]; r != nil {
		eng = r.engine
	}
	d.runs.mu.Unlock()
	if eng == nil {
		var err error
		eng, err = d.loadFinishedEngine(p.Run)
		if err != nil {
			return RunReply{}, err
		}
	}
	var id string
	var err error
	if answer {
		fix := false
		id, err = eng.AnswerFinding(engine.WithFixStarted(ctx, func() { fix = true }), p.Finding, p.Text, p.By)
		if fix {
			d.runFixRound(p.Run)
		}
		if err != nil {
			return RunReply{}, err
		}
		return RunReply{Record: eng.Snapshot(), Message: id}, nil
	}
	id, err = eng.FileLater(ctx, p.Finding)
	if err != nil {
		return RunReply{}, err
	}
	return RunReply{Record: eng.Snapshot(), Message: "filed as " + id}, nil
}

// runFixRound runs the fix round a finding's answer started (S1881). Like
// run.fix it takes no slot. A job still marked busy has given up the engine and
// is ending, so it is waited for.
func (d *Daemon) runFixRound(id string) {
	d.runs.mu.Lock()
	defer d.runs.mu.Unlock()
	r := d.runs.runs[id]
	for r != nil && r.busy && !d.runs.closed {
		done := r.done
		d.runs.mu.Unlock()
		<-done
		d.runs.mu.Lock()
	}
	if r != nil && !d.runs.closed {
		d.launchRun(r, r.engine.Run)
	}
}

// runRecordLock returns the mutex shared by finding actions, dismissal and
// cleanup. Callers take it before the manager lock and keep it through writes.
func (d *Daemon) runRecordLock(id string) *sync.Mutex {
	d.runs.mu.Lock()
	defer d.runs.mu.Unlock()
	return d.recordLockLocked(id)
}

// recordLockLocked is runRecordLock for a caller that holds the manager lock.
func (d *Daemon) recordLockLocked(id string) *sync.Mutex {
	lock := d.runs.recordLocks[id]
	if lock == nil {
		lock = &sync.Mutex{}
		d.runs.recordLocks[id] = lock
	}
	return lock
}

func (d *Daemon) loadFinishedEngine(id string) (*engine.Engine, error) {
	// A stopped or committed run is not rebuilt at a daemon start, but its
	// findings stay actionable. Open it fresh while holding the per-run lock
	// so other finished-run writes cannot be overwritten by an older snapshot.
	run, err := d.openRun(id)
	if err != nil {
		return nil, err
	}
	rec := run.Snapshot()
	if !runrec.IsFinal(rec.State) {
		return nil, &ipc.Error{Code: CodeNotFound, Message: "no run engine for " + id}
	}
	proj, err := d.registered(rec.Project)
	if err != nil {
		return nil, err
	}
	return engine.Load(d.runDeps(proj), proj, run), nil
}

func (d *Daemon) handleRun(ctx context.Context, method string, params json.RawMessage) (any, error) {
	if method == MethodRunPlan || method == MethodRunStart {
		var p RunParams
		if err := decode(params, &p); err != nil {
			return nil, err
		}
		// The role matrix syncs before the plan or the launch (S2210, adj 1457).
		if method == MethodRunPlan {
			matrixNote := d.matrixSyncNote(ctx, p.Project)
			plan, err := d.planRun(ctx, p)
			if plan != nil {
				plan.MatrixNote = matrixNote
			}
			return plan, err
		}
		// A project with no check command refuses the start before the spec
		// gate asks the owner anything (adj 191). startRun checks it again.
		if proj, err := d.registered(p.Project); err == nil && proj.CheckCommand == "" && !p.AllowNoCheck {
			// slicer's check_command counts too (S246).
			if eff := d.runProject(ctx, proj); eff.CheckCommand == "" {
				return nil, noCheckRefusal(proj.Name)
			}
		}
		matrixNote := d.matrixSyncNote(ctx, p.Project)
		if err := d.specGate(ctx, p.Project, p.Item); err != nil {
			return nil, err
		}
		return d.startRunReply(ctx, p, matrixNote)
	}
	var p RunAction
	if err := decode(params, &p); err != nil {
		return nil, err
	}
	if method == MethodRunDismiss {
		lock := d.runRecordLock(p.Run)
		lock.Lock()
		defer lock.Unlock()
		rec, err := d.dismissRun(p)
		if err != nil {
			return nil, err
		}
		defer func() { d.runs.mu.Lock(); delete(d.runs.cleaning, rec.ID); d.runs.mu.Unlock() }()
		owner, err := d.dismissWorktreeOwner(rec)
		if err != nil {
			return nil, err
		}
		if owner != "" {
			return RunReply{Record: rec, Message: fmt.Sprintf("worktree and branch kept: run %s uses the worktree", owner)}, nil
		}
		message, err := d.dismissCleanup(ctx, rec, p.Force)
		if err != nil {
			return nil, err
		}
		if message != "" {
			return RunReply{Record: rec, Message: message}, nil
		}
		return rec, nil
	}
	if method == MethodRunAnswer && p.Finding != 0 {
		if strings.TrimSpace(p.Text) == "" {
			return nil, errors.New("the answer is empty")
		}
		return d.findingAction(ctx, p, true)
	}
	if method == MethodRunRetry {
		if p.Implementer != nil {
			var err error
			p.Implementer, err = normalizeLineupEntries(engine.RoleImplementer, p.Implementer)
			if err != nil {
				return nil, err
			}
		}
		// A bad pattern is refused before anything changes (S346).
		if err := registry.ValidatePatterns("--allow", p.Allow); err != nil {
			return nil, &ipc.Error{Code: CodeRefused, Message: err.Error()}
		}
		if err := d.prepareResume(ctx, p); err != nil {
			return nil, err
		}
	}
	if method == MethodRunAnswer || method == MethodRunRetry {
		return d.ownerRunReply(ctx, method, p)
	}
	if method == MethodRunFile {
		return d.fileFinding(ctx, p)
	}
	if method == MethodRunReport {
		return d.runReport(p)
	}
	if method == MethodRunShow {
		return d.runShow(p)
	}
	if method == MethodRunRender {
		return d.runRender(p)
	}
	if method == MethodRunLandCheck {
		return d.runLandCheck(ctx, p)
	}
	if method == MethodRunEndLedger {
		return d.endLedger(ctx, p)
	}
	if method == MethodRunApprove || method == MethodRunCheck {
		return d.ownerRunReply(ctx, method, p) // the reply names the checks it deferred (S316)
	}
	return d.ownerRun(ctx, method, p)
}

// runLandCheck reads the stored record without holding a run-manager or
// per-run lock. The git reads must never delay snapshots or owner actions.
func (d *Daemon) runLandCheck(ctx context.Context, p RunAction) (engine.LandCheck, error) {
	run, err := d.openRun(p.Run)
	if err != nil {
		return engine.LandCheck{}, err
	}
	rec := run.Snapshot()
	if rec.State != runrec.StateAwaitingApproval || (rec.StopAfter != "" && rec.StopAfter != runrec.StopAfterLand) {
		return engine.LandCheck{}, nil
	}
	project, err := d.registered(rec.Project)
	if err != nil {
		return engine.LandCheck{}, err
	}
	return engine.CheckLanding(ctx, d.runDeps(project), project, rec), nil
}

// dismissRun holds the manager lock so dismissal cannot race an owner action.
func (d *Daemon) dismissRun(p RunAction) (runrec.Record, error) {
	d.runs.mu.Lock()
	defer d.runs.mu.Unlock()
	if d.runs.closed {
		return runrec.Record{}, errors.New("run manager is closed")
	}
	if r := d.runs.runs[p.Run]; r != nil {
		if r.busy || r.stopping {
			return runrec.Record{}, fmt.Errorf("run %s is busy", p.Run)
		}
		if r.engine != nil {
			if err := r.engine.Dismiss(); err != nil {
				return runrec.Record{}, err
			}
			d.runs.cleaning[p.Run] = true
			return r.engine.Snapshot(), nil
		}
	}
	r, err := d.runs.deps.Store.Open(p.Run)
	if errors.Is(err, os.ErrNotExist) {
		return runrec.Record{}, &ipc.Error{Code: CodeNotFound, Message: "no run " + p.Run}
	}
	if err != nil {
		return runrec.Record{}, err
	}
	if err := r.Dismiss(); err != nil {
		return runrec.Record{}, err
	}
	d.runs.cleaning[p.Run] = true
	return r.Snapshot(), nil
}

func normalizeLineupEntries(role string, entries []runrec.LineupEntry) ([]runrec.LineupEntry, error) {
	if len(entries) == 0 {
		return nil, badParams(fmt.Errorf("lineup for %s needs at least one entry", role))
	}
	entries = slices.Clone(entries)
	for i := range entries {
		typed := entries[i].Vendor
		entries[i].Vendor = strings.ToLower(strings.TrimSpace(typed))
		if !supportsVendor(entries[i].Vendor) {
			return nil, badParams(fmt.Errorf("unsupported vendor %q for %s; use %s", typed, role, vendorList()))
		}
		if strings.TrimSpace(entries[i].Model) == "" || strings.TrimSpace(entries[i].Effort) == "" {
			return nil, badParams(fmt.Errorf("lineup for %s needs a model and effort", role))
		}
	}
	return entries, nil
}

func (d *Daemon) dismissWorktreeOwner(rec runrec.Record) (string, error) {
	if rec.Worktree == "" {
		return "", nil
	}
	d.runs.mu.Lock()
	defer d.runs.mu.Unlock()
	runs, err := d.runs.deps.Store.List()
	if err != nil {
		return "", err
	}
	for _, run := range runs {
		other := run.Snapshot()
		if managed := d.runs.runs[other.ID]; managed != nil && managed.engine != nil {
			other = managed.engine.Snapshot()
		}
		if other.ID == rec.ID || other.Worktree != rec.Worktree || !other.DismissedAt.IsZero() {
			continue
		}
		if !runrec.IsFinal(other.State) || other.CreatedAt.After(rec.CreatedAt) || other.CreatedAt.Equal(rec.CreatedAt) && other.ID > rec.ID {
			return other.ID, nil
		}
	}
	return "", nil
}

func (d *Daemon) dismissCleanup(ctx context.Context, rec runrec.Record, force bool) (string, error) {
	if rec.Worktree == "" && rec.Branch == "" {
		return "", nil
	}
	if strings.HasPrefix(rec.Branch, "-") || strings.HasPrefix(rec.Worktree, "-") {
		return "", errors.New("invalid worktree or branch")
	}
	project, err := d.registered(rec.Project)
	if err != nil {
		return "", err
	}
	call := func(args ...string) (clirun.Result, error) {
		result, err := d.git(ctx, project, args...)
		return result, err
	}
	if rec.Worktree != "" && !worktreeGone(rec) {
		if !force {
			status, err := call("-C", rec.Worktree, "status", "--porcelain", "--untracked-files=all")
			if err != nil {
				if len(status.Stderr) != 0 {
					return "", errors.New(string(status.Stderr))
				}
				return "", err
			}
			paths := 0
			for _, line := range strings.Split(string(status.Stdout), "\n") {
				if strings.TrimSpace(line) != "" {
					paths++
				}
			}
			if paths > 0 {
				// Keep the worktree and the branch; the run stays dismissed (S1923).
				if rec.Branch == "" {
					return fmt.Sprintf("worktree %s has uncommitted changes (%d paths); kept it; ork dismiss %s --force removes them", rec.Worktree, paths, rec.ID), nil
				}
				return fmt.Sprintf("worktree %s has uncommitted changes (%d paths); kept it and branch %s; ork dismiss %s --force removes them", rec.Worktree, paths, rec.Branch, rec.ID), nil
			}
		}
		result, err := call("worktree", "remove", "--force", rec.Worktree)
		if err != nil {
			if len(result.Stderr) != 0 {
				return "", errors.New(string(result.Stderr))
			}
			return "", err
		}
	}
	if rec.Branch == "" {
		return "", nil
	}
	result, err := call("show-ref", "--verify", "--quiet", "refs/heads/"+rec.Branch)
	if err != nil {
		if result.ExitCode == 1 {
			return "", nil
		}
		return "", err
	}
	result, err = call("merge-base", "--is-ancestor", rec.Branch, "HEAD")
	if err != nil && result.ExitCode != 1 {
		return "", err
	}
	if err != nil && !force {
		return fmt.Sprintf("branch %s has unmerged commits; ork dismiss %s --force deletes it", rec.Branch, rec.ID), nil
	}
	message := ""
	flag := "-d"
	if err != nil && force {
		head, headErr := call("rev-parse", "refs/heads/"+rec.Branch)
		if headErr != nil {
			return "", headErr
		}
		message = fmt.Sprintf("deleted branch %s at %s", rec.Branch, strings.TrimSpace(string(head.Stdout)))
		flag = "-D"
	}
	result, err = call("branch", flag, rec.Branch)
	if err != nil {
		if len(result.Stderr) != 0 {
			return "", errors.New(string(result.Stderr))
		}
		return "", err
	}
	return message, nil
}

// unfinishedRunsLocked returns sorted unfinished run IDs for the project.
// The caller holds d.runs.mu.
func (d *Daemon) unfinishedRunsLocked(project string) ([]string, error) {
	stored, err := d.runs.deps.Store.List()
	if err != nil {
		return nil, err
	}
	var ids []string
	for _, r := range stored {
		rec := r.Snapshot()
		if m := d.runs.runs[rec.ID]; m != nil && m.engine != nil {
			rec = m.engine.Snapshot()
		}
		if rec.Project == project && !runrec.IsFinal(rec.State) {
			ids = append(ids, rec.ID)
		}
	}
	sort.Strings(ids)
	return ids, nil
}

func runTokens(roles []runrec.RoleRecord, live map[string]engine.Live) int {
	tokens := 0
	counted := map[string]bool{}
	for _, role := range roles {
		tokens += role.Tokens
		if role.EndedAt.IsZero() && !counted[role.Role] {
			tokens += live[role.Role].Tokens
			counted[role.Role] = true
		}
	}
	return tokens
}

func (d *Daemon) engineRuns(project string) []EngineRun {
	runs, _ := d.engineRunsRead(project)
	return runs
}

// engineRunsRead is engineRuns with the error of the run-store listing. A failed
// listing still returns the runs it could read (adj 703, *proposed*).
func (d *Daemon) engineRunsRead(project string) ([]EngineRun, error) {
	d.runs.mu.Lock()
	defer d.runs.mu.Unlock()
	stored, err := d.runs.deps.Store.List()
	if err != nil {
		fmt.Fprintf(os.Stderr, "run status: %v\n", err)
	}
	runs := []EngineRun{}
	var heldAll []runrec.Record // read once, and only when a queued run is held
	restartPending := d.rebuildHoldsStarts()
	for _, r := range stored {
		rec := r.Snapshot()
		var byRole map[string]engine.Live
		if m := d.runs.runs[rec.ID]; m != nil && m.engine != nil {
			// Read live first, record second: a role that ends between the reads
			// is counted from the record, ignoring its stale live entry.
			byRole = m.engine.LiveByRole()
			rec = m.engine.Snapshot()
		}
		if rec.Project != project {
			continue
		}

		var question *runrec.OwnerQuestion
		questionKey := ""
		pending := ""
		if rec.State == runrec.StatePaused && rec.Pending != nil {
			pending = rec.Pending.Kind
			questionKey = rec.Pending.Key
			if pending == runrec.PendingQuestion {
				question = rec.Pending.Ask
			}
		}
		wait := rec.Reason
		if rec.State == runrec.StatePaused && rec.Pending != nil {
			wait = rec.Pending.Reason
			if rec.Pending.Kind == runrec.PendingQuestion && rec.Pending.Question != "" {
				wait = rec.Pending.Question
			}
		}
		switch rec.State {
		case runrec.StatePaused:
			next := pausedNext(rec)
			if roles := d.questionWaitRolesLocked(rec.ID, rec); roles != "" {
				next = answerOnceEnds(rec.ID, roles) // S1739
				if d.queuedAnswerLocked(rec.ID) {
					next = queuedAnswerNext(roles) // S1861
				}
				if d.routineQuestionLocked(rec) {
					next = routineAnswerNext(roles) // S1899
				}
			}
			wait += "; next: " + next
		case runrec.StateAwaitingApproval:
			wait = "owner approval"
		case runrec.StateStopped:
			if next := stoppedNext(rec, stored); next != "" {
				wait += "; next: " + next
			}
		}
		var resumeQueuedAt time.Time
		if rec.State == runrec.StatePaused && rec.Resume != nil {
			// The owner has answered or retried; the run waits for a slot (adj 177).
			resumeQueuedAt = rec.Resume.At
			wait = "resume waits for a slot"
			if f, _ := d.loadRunRegistryLocked(); f != nil {
				held := false
				if m := d.runs.runs[rec.ID]; m != nil && m.engine != nil {
					held = m.engine.HasLocalReservation()
				}
				if why := d.recordBlockedByLocked(f, rec, held); why != "" {
					wait += " under " + why
				}
			}
			wait += "; next: ork stop " + rec.ID
		}
		if rec.State == runrec.StateQueued && len(rec.After) > 0 {
			// A member held behind another says what it waits on (S342, adj 477).
			if heldAll == nil {
				heldAll = d.runRecordsLocked()
			}
			if on := waitingOn(rec, heldAll); len(on) > 0 {
				wait = "waits on " + strings.Join(on, ", ")
			}
		}
		if rec.State == runrec.StateQueued && wait == "" && restartPending {
			// No start goes on while a restart is pending (S1655, S1638).
			wait = engine.HoldReason
		}
		if permission := d.firstPermissionLocked(rec.ID); permission != nil {
			question = permission.question
			pending = "permission"
			wait = question.Title + "; next: ork answer " + rec.ID + " allow|deny"
		}
		var denials []string
		denialCounts := map[string]int{}
		shapeRetry := rec.AutomaticShapeRetry() != nil
		var roles []source.EngineRole
		for _, role := range rec.Roles {
			roles = append(roles, source.EngineRole{ShapeRetry: role.ShapeRetry != nil && role.ShapeRetry.ShapePauses == 0, Report: role.Report, Role: role.Role, Part: role.Part, Round: role.Round, Vendor: role.Vendor, Model: role.Model, Effort: role.Effort, Step: role.Step, StartedAt: role.StartedAt, EndedAt: role.EndedAt, Exit: role.Exit, Tokens: role.Tokens, CostUSD: role.CostUSD})
			for _, text := range roleDenials(role) {
				if denialCounts[text] == 0 {
					denials = append(denials, text)
				}
				denialCounts[text]++
			}
		}
		for i, text := range denials {
			if count := denialCounts[text]; count > 1 {
				denials[i] = fmt.Sprintf("%s x%d", text, count)
			}
		}
		tokens := runTokens(rec.Roles, byRole)
		usageKnown := false
		cost := 0.0
		for _, role := range rec.Roles {
			usageKnown = usageKnown || role.Tokens != 0 || role.CostUSD != 0
			cost += role.CostUSD
		}
		var live engine.Live
		var activity []int
		var working []source.EngineWork
		if m := d.runs.runs[rec.ID]; m != nil && m.engine != nil {
			activity = m.engine.Activity(d.cfg.Clock.Now())
			live = m.engine.Live()
			for _, w := range m.engine.Working() {
				working = append(working, source.EngineWork{What: w.What, Since: w.Since, LastOutput: w.LastOutput, SleptSeconds: int(w.Slept.Seconds())})
			}
		}
		// A run whose next role start waits for the daemon's rebuild says so (S431).
		if m := d.runs.runs[rec.ID]; m != nil && m.engine != nil && m.engine.WaitsForHold() && d.runs.deps.Hold.Held() {
			wait = engine.HoldReason
		} else if m := d.runs.runs[rec.ID]; m != nil && m.engine != nil && m.engine.WaitsForLanding() && d.rebuildHoldsSlot(m.engine.ProjectPath()) {
			// A landing that waits for the slot while the build holds it says so;
			// one that waits behind another landing says nothing (S784).
			wait = engine.LandBuildReason
		}
		unavailable := false
		if m := d.runs.runs[rec.ID]; m != nil {
			unavailable = m.engine == nil
		}
		if unavailable {
			wait = source.RemovedProjectHelp(rec.Project)
		}
		failure := ""
		if m := d.runs.runs[rec.ID]; m != nil && !m.busy && m.failure != nil {
			failure = m.failure.Error()
		}
		var findings []source.EngineFinding
		for i, f := range rec.Findings {
			findings = append(findings, source.EngineFinding{N: i + 1, Kind: f.Kind, Title: f.Title, Ask: f.Ask, Filed: f.Filed, Answer: f.Answer, Key: f.Key, Scores: f.Scores})
		}
		var card *runrec.ApprovalCard
		if rec.State == runrec.StateAwaitingApproval {
			card = rec.Card
		}
		vendorWait := ""
		if m := d.runs.runs[rec.ID]; m != nil && m.engine != nil {
			vendorWait = m.engine.VendorWait()
		}
		var lastCheck *source.EngineCheck
		if n := len(rec.Checks); n > 0 {
			c := rec.Checks[n-1]
			lastCheck = &source.EngineCheck{Round: c.Round, Command: c.Command, OK: c.OK, Log: c.Log}
		}
		runs = append(runs, EngineRun{ResumeQueuedAt: resumeQueuedAt, LastCheck: lastCheck, Lineup: rec.Lineup, VendorWait: vendorWait, StopAfter: rec.StopAfter, Findings: findings, Card: card, Question: question, Key: questionKey, Unavailable: unavailable, Error: failure, Activity: activity, Working: working, Tail: live.Text, TailTruncated: live.TailTruncated, UsageKnown: usageKnown || live.UsageKnown, LiveUsageKnown: live.UsageKnown, Tokens: tokens, CostUSD: cost, Roles: roles, Denials: denials, ID: rec.ID, Item: rec.Item, Parent: rec.Parent, Chain: rec.Chain, SliverIndex: rec.SliverIndex, SliverCount: rec.SliverCount, ReviewEachSliver: rec.ReviewEachSliver, Branch: rec.Branch, Worktree: rec.Worktree, Merged: d.runs.merged[rec.ID], Landed: !rec.LandedAt.IsZero(), LandFixes: rec.LandFixes, Dismissed: !rec.DismissedAt.IsZero(), CleanupFailed: cleanupFailed(rec), Cleaned: rec.Cleaned(), WorktreeGone: rec.State == runrec.StateCommitted && !rec.Cleaned() && worktreeGone(rec), State: rec.State, ShapeRetry: shapeRetry, Wait: wait, ResumeWaiting: rec.State == runrec.StatePaused && rec.Resume != nil, Pending: pending, RelayRun: rec.RelayRun, Wave: rec.Wave, WaveName: rec.WaveName, CreatedAt: rec.CreatedAt, UpdatedAt: rec.UpdatedAt, WaitStartedAt: rec.WaitStartedAt})
		if rec.Card != nil {
			runs[len(runs)-1].HumanChecks = rec.Card.HumanChecks
		}
	}
	return runs, err
}

// PausedNext is pausedNext for a caller outside the package, so a render
// fixture of the CLI or the TUI takes its next: hint from the daemon's own rule
// (S538, adj 651).
func PausedNext(rec runrec.Record) string { return pausedNext(rec) }

// pausedNext is the command that resumes a paused run, as ork status and
// ork show print it.
func pausedNext(rec runrec.Record) string {
	next := "ork retry " + rec.ID
	if rec.Pending != nil && rec.Pending.Kind == runrec.PendingRounds {
		next += " [--rounds N] or ork stop " + rec.ID
	}
	if rec.Pending != nil && rec.Pending.Kind == runrec.PendingError && strings.HasPrefix(rec.Pending.Reason, engine.CheckCannotRunPrefix) {
		// S295 (*proposed*): a plain retry verifies the same command again; the
		// reason names the fix, which starts with a stop.
		next = "ork stop " + rec.ID
	}
	if rec.Pending != nil && rec.Pending.Kind == runrec.PendingQuestion {
		next = "ork answer " + rec.ID + " TEXT"
	}
	if rec.Pending != nil && rec.Pending.Kind == runrec.PendingShape && rec.Pending.ShapePauses >= runrec.ShapePauseCap {
		// S298 (*proposed*): a plain retry is refused here; the reason names the
		// report, and ork show prints it.
		next = fmt.Sprintf("ork retry %s --accept-shape, ork retry %s --again or ork stop %s", rec.ID, rec.ID, rec.ID)
	}
	return next
}

// questionWaitRolesLocked names the roles that a run paused on a question waits
// for: the roles still running while the run is busy (S1739). It returns "" when
// the run is not busy, its record is not paused on a question, or no role runs.
// The caller holds d.runs.mu.
func (d *Daemon) questionWaitRolesLocked(id string, rec runrec.Record) string {
	m := d.runs.runs[id]
	if m == nil || m.engine == nil || !m.busy || rec.State != runrec.StatePaused || rec.Pending == nil || rec.Pending.Kind != runrec.PendingQuestion {
		return ""
	}
	live := m.engine.LiveByRole()
	roles := make([]string, 0, len(live))
	for role := range live {
		roles = append(roles, role)
	}
	slices.Sort(roles)
	return strings.Join(roles, ", ")
}

// answerOnceEnds is the next command of a run paused on a question while roles
// still run: the answer is taken once they end (S1739).
func answerOnceEnds(id, roles string) string {
	return "ork answer " + id + " TEXT once " + roles + " ends"
}

// queuedAnswerNext is the next command of a run paused on a question while roles
// still run, once the owner's answer is queued (S1861).
func queuedAnswerNext(roles string) string {
	return "answer queued; applies when " + roles + " ends"
}

// routineAnswerNext is the next step of a run paused on a routine question while
// roles still run: ork answers the question when they end, so no answer command
// is named, as the owner's answer would be refused (S1899, adj 1279).
func routineAnswerNext(roles string) string {
	return "ork answers this routine question itself when " + roles + " ends"
}

// routineQuestionLocked reports whether ork answers the question that rec waits on
// by itself, under the project's auto-answer setting (S1899; adj 1270). The caller
// holds d.runs.mu.
func (d *Daemon) routineQuestionLocked(rec runrec.Record) bool {
	f, err := d.loadRunRegistryLocked()
	if err != nil || f == nil {
		return false
	}
	proj, ok := find(f, rec.Project)
	return ok && engine.RoutineQuestion(proj, rec)
}

// roleDenials returns the text of each denial a role had (DeniedCommand.Text).
// A record from before S45 has no denied_commands, so its tool names stand.
func roleDenials(role runrec.RoleRecord) []string {
	if len(role.DeniedCommands) == 0 {
		return role.Denials
	}
	texts := make([]string, 0, len(role.DeniedCommands))
	for _, d := range role.DeniedCommands {
		texts = append(texts, d.Text())
	}
	return texts
}

// cleanupFailed is the reason a landed run's cleanup failed: a run that
// landed and is committed keeps the reason in its record (S119).
func cleanupFailed(rec runrec.Record) string {
	if rec.LandedAt.IsZero() || rec.State != runrec.StateCommitted {
		return ""
	}
	return rec.Reason
}

// ReportReply is the answer of run.report (proposed, S176).
type ReportReply struct {
	Name string `json:"name"`
	Text string `json:"text"`
}

// ShowReply is the answer of run.show (proposed, S297): what the stored record
// says of a run, in full. It carries file names, never file text; run.report
// serves the text. It has no owner retry note.
type ShowReply struct {
	ID           string        `json:"id"`
	Item         string        `json:"item"`
	State        string        `json:"state"`
	Reason       string        `json:"reason,omitempty"`
	Next         string        `json:"next,omitempty"` // the command that resumes a paused run, as ork status prints it
	Pending      *ShowPending  `json:"pending,omitempty"`
	Roles        []ShowRole    `json:"roles"`
	Checks       []ShowCheck   `json:"checks"`
	Findings     []ShowFinding `json:"findings"`
	LatestReport string        `json:"latest_report,omitempty"` // the pending role and round's newest report, else the newest report
	Landed       bool          `json:"landed,omitempty"`        // proposed (S257): committed and landed on the base branch by ork
	Grants       []string      `json:"grants,omitempty"`        // proposed (S346): the patterns ork retry --allow granted this run's implementer

	ToolFeedback []ShowToolFeedback `json:"tool_feedback,omitempty"` // proposed (S389; adj 417): the kept entries, in report order

	OrkAnswers []ShowOrkAnswer `json:"ork_answers,omitempty"` // S1899: the pausing questions ork answered
}

// ShowToolFeedback is one kept tool feedback entry with what came of staging it:
// Staged is set when the feedback inbox holds it, Filed is the item id its key
// already names, Asked the adj record id of its question and Error why nothing
// was staged or asked. It has no evidence and no key.
type ShowToolFeedback struct {
	N        int    `json:"n"`
	Role     string `json:"role"`
	Tool     string `json:"tool"`
	Kind     string `json:"kind"`
	Proposal string `json:"proposal"`
	Staged   bool   `json:"staged,omitempty"`
	Filed    string `json:"filed,omitempty"`
	Asked    int    `json:"asked,omitempty"`
	Error    string `json:"error,omitempty"`
}

// ShowCheck is one run of the project's checks, with the name of its log. It
// has none of the record's other fields (the log's hash).
type ShowCheck struct {
	Round    int      `json:"round"`
	Command  string   `json:"command"`
	OK       bool     `json:"ok"`
	Seconds  int      `json:"seconds"`
	Log      string   `json:"log,omitempty"`
	Deferred []string `json:"deferred,omitempty"`
}

// ShowPending is the pause of a run, with the whole reason.
type ShowPending struct {
	Ask      *runrec.OwnerQuestion `json:"ask,omitempty"`
	Kind     string                `json:"kind"`
	State    string                `json:"state"`
	Role     string                `json:"role,omitempty"`
	Round    int                   `json:"round,omitempty"`
	Reason   string                `json:"reason"`
	Question string                `json:"question,omitempty"`
	Key      string                `json:"key,omitempty"`
}

// ShowRole is one role attempt. Denied counts its denied commands and
// DeniedFirst holds the first three.
type ShowRole struct {
	Role        string    `json:"role"`
	Round       int       `json:"round"`
	Attempt     int       `json:"attempt"`
	Exit        string    `json:"exit,omitempty"`
	Reason      string    `json:"reason,omitempty"`
	EndedAt     time.Time `json:"ended_at,omitzero"` // zero while the round runs (S403, *proposed*)
	Report      string    `json:"report,omitempty"`
	ExitLog     string    `json:"exit_log,omitempty"` // the role's exit log (S1218, *proposed*)
	Denied      int       `json:"denied,omitempty"`
	DeniedFirst []string  `json:"denied_first,omitempty"`
	// DeniedReasons is parallel to DeniedFirst: the deny reason of each shown
	// denial, "" when it has none (S1731).
	DeniedReasons []string `json:"denied_reasons,omitempty"`
	// Local is the role's local metrics, for a local round (S2136, *proposed*).
	Local *runrec.LocalMetrics `json:"local,omitempty"`
}

// ShowFinding is an owner or later finding with its full text.
type ShowFinding struct {
	Ask        *runrec.OwnerQuestion `json:"ask,omitempty"`
	N          int                   `json:"n"`
	Kind       string                `json:"kind"`
	Title      string                `json:"title"`
	Text       string                `json:"text"`
	Answer     string                `json:"answer,omitempty"`
	AnsweredBy string                `json:"answered_by,omitempty"` // "ork" for an answer ork gave (S1899)
	Filed      string                `json:"filed,omitempty"`
}

// ShowOrkAnswer is a pausing question that ork answered under the project's
// auto-answer setting (S1899). Role and Round name the role that asked.
type ShowOrkAnswer struct {
	Role   string `json:"role"`
	Round  int    `json:"round"`
	Title  string `json:"title"`
	Answer string `json:"answer"`
}

// questionTitle is the title of a recorded question: the structured title, or the
// first line of the text of a free-text question.
func questionTitle(q runrec.Question) string {
	if q.Ask != nil {
		return q.Ask.Title
	}
	first, _, _ := strings.Cut(q.Text, "\n")
	return first
}

// openRun opens the stored record of a run for a read-only call. A run id that
// is not a plain name and a run with no record are not_found. A record that is
// there but cannot be read is not "no run": it is a plain error, so the wire
// code is internal, and its message names the run and says why (S147): "the
// record of run ID is unreadable: CAUSE". The cause has no path, as the
// approval card's reason has none (S201); the error still wraps the original.
func (d *Daemon) openRun(id string) (*runrec.Run, error) {
	run, err := d.runs.deps.Store.Open(id)
	switch {
	case err == nil:
		return run, nil
	case errors.Is(err, runrec.ErrBadRunID), errors.Is(err, os.ErrNotExist):
		return nil, &ipc.Error{Code: CodeNotFound, Message: "no run " + id}
	}
	return nil, &unreadableRecordError{id: id, cause: d.unreadableCause(id, err), err: err}
}

// unreadableRecordError is a run record that is there and cannot be read. Its
// text is "the record of run ID is unreadable: CAUSE" with no path; it wraps
// the original error, so errors.Is and errors.As still see the cause.
type unreadableRecordError struct {
	id, cause string
	err       error
}

func (e *unreadableRecordError) Error() string {
	return "the record of run " + e.id + " is unreadable: " + e.cause
}
func (e *unreadableRecordError) Unwrap() error { return e.err }

// unreadableCause is why a run record cannot be read, without a path: the
// system's reason for a file error, else the error text with the record's path
// (or, failing that, the run directory) taken out.
func (d *Daemon) unreadableCause(id string, err error) string {
	var pe *fs.PathError
	if errors.As(err, &pe) {
		return pe.Err.Error()
	}
	dir := d.runs.deps.Store.RunDir(id)
	text := err.Error()
	if rest, ok := strings.CutPrefix(text, "run record "+filepath.Join(dir, "run.json")+": "); ok {
		return rest
	}
	return strings.ReplaceAll(text, dir+string(filepath.Separator), "")
}

// runReport reads only a file the stored record lists: a role report
// (roles[].report), a role's exit log (roles[].exit_log, S1218) or a check
// log (checks[].log, S297). It does not wait for
// the run; every missing name or file is not_found, and so is a run with no
// record. A record that cannot be read is an error that says so. The reader
// applies its guards to the file (engine.ReadReport).
func (d *Daemon) runReport(p RunAction) (ReportReply, error) {
	run, err := d.openRun(p.Run)
	if err != nil {
		return ReportReply{}, err
	}
	missing := &ipc.Error{Code: CodeNotFound, Message: "no report " + p.Name + " for run " + p.Run}
	rec := run.Snapshot()
	listed := slices.ContainsFunc(rec.Roles, func(r runrec.RoleRecord) bool { return r.Report == p.Name || r.ExitLog == p.Name }) ||
		slices.ContainsFunc(rec.Checks, func(c runrec.CheckRecord) bool { return c.Log == p.Name })
	if p.Name == "" || !listed {
		return ReportReply{}, missing
	}
	text, err := engine.ReadReport(d.runs.deps.Store.RunDir(p.Run), p.Name)
	if err != nil {
		return ReportReply{}, missing
	}
	return ReportReply{Name: p.Name, Text: text}, nil
}

// maxShownDenials is how many denied commands a role row of run.show names.
const maxShownDenials = 3

// runShow answers what the stored record says of a run (run.show, S297,
// *proposed*). Like run.report it reads the stored record and does not wait for
// the run. It serves no file and writes nothing. Besides the record it reads
// the run's live permission question, which is memory-only (S370).
func (d *Daemon) runShow(p RunAction) (ShowReply, error) {
	run, err := d.openRun(p.Run)
	if err != nil {
		return ShowReply{}, err
	}
	rec := run.Snapshot()
	reply := ShowReply{ID: rec.ID, Item: rec.Item, State: rec.State, Reason: rec.Reason, Landed: !rec.LandedAt.IsZero() && rec.State == runrec.StateCommitted, Grants: rec.Grants, Roles: []ShowRole{}, Checks: []ShowCheck{}, Findings: []ShowFinding{}}
	var pendingRole string
	pendingRound := 0
	if rec.State == runrec.StatePaused && rec.Pending != nil {
		pd := rec.Pending
		reply.Pending = &ShowPending{Ask: pd.Ask, Kind: pd.Kind, State: pd.State, Role: pd.Role, Round: pd.Round, Reason: pd.Reason, Question: pd.Question, Key: pd.Key}
		reply.Reason = pd.Reason
		pendingRole, pendingRound = pd.Role, pd.Round
	}
	// A live permission question is not in the record. It shows with the whole
	// tool input, as ork status does (S370).
	d.runs.mu.Lock()
	permission := d.firstPermissionLocked(rec.ID)
	questionRoles := d.questionWaitRolesLocked(rec.ID, rec)
	queued := d.queuedAnswerLocked(rec.ID)
	routine := d.routineQuestionLocked(rec)
	d.runs.mu.Unlock()
	if permission != nil {
		ask := *permission.question
		reply.Pending = &ShowPending{Ask: &ask, Kind: "permission", State: rec.State, Reason: ask.Reason}
		reply.Next = "ork answer " + rec.ID + " allow|deny"
	}
	if rec.State == runrec.StatePaused && permission == nil {
		reply.Next = pausedNext(rec) // as ork status, also for a record with no pending
		if questionRoles != "" {
			reply.Next = answerOnceEnds(rec.ID, questionRoles) // S1739, as ork status
			if queued {
				reply.Next = queuedAnswerNext(questionRoles) // S1861
			}
			if routine {
				reply.Next = routineAnswerNext(questionRoles) // S1899, as ork status
			}
		}
	}
	if rec.State == runrec.StateStopped {
		stored, _ := d.runs.deps.Store.List()
		reply.Next = stoppedNext(rec, stored) // S296: the command that resumes a stopped run
	}
	attempts := map[string]int{}
	for _, role := range rec.Roles {
		key := fmt.Sprintf("%s\x00%d", role.Role, role.Round)
		attempts[key]++
		row := ShowRole{Role: role.Role, Round: role.Round, Attempt: attempts[key], Exit: role.Exit, Reason: role.Reason, EndedAt: role.EndedAt, Report: role.Report, ExitLog: role.ExitLog, Local: role.Local}
		denials := roleDenials(role)
		row.Denied = len(denials)
		row.DeniedFirst = denials[:min(len(denials), maxShownDenials)]
		// S1731: the same shown calls, with the reason each one has ("" for none).
		for _, dc := range role.DeniedCommands[:min(len(role.DeniedCommands), maxShownDenials)] {
			row.DeniedReasons = append(row.DeniedReasons, dc.Reason)
		}
		reply.Roles = append(reply.Roles, row)
		if role.Report != "" {
			reply.LatestReport = role.Report
		}
	}
	if pendingRole != "" {
		// The pending role and round's newest report wins over a later report of another role.
		for i := len(reply.Roles) - 1; i >= 0; i-- {
			if r := reply.Roles[i]; r.Role == pendingRole && r.Round == pendingRound && r.Report != "" {
				reply.LatestReport = r.Report
				break
			}
		}
	}
	for _, c := range rec.Checks {
		reply.Checks = append(reply.Checks, ShowCheck{Round: c.Round, Command: c.Command, OK: c.OK, Seconds: c.Seconds, Log: c.Log, Deferred: c.Deferred})
	}
	for i, f := range rec.Findings {
		reply.Findings = append(reply.Findings, ShowFinding{Ask: f.Ask, N: i + 1, Kind: f.Kind, Title: f.Title, Text: f.Text, Answer: f.Answer, AnsweredBy: f.AnsweredBy, Filed: f.Filed})
	}
	for _, q := range rec.Questions {
		// The pausing questions ork answered under the auto-answer setting (S1899).
		if q.AnsweredBy == runrec.AnsweredByOrk {
			reply.OrkAnswers = append(reply.OrkAnswers, ShowOrkAnswer{Role: q.Role, Round: q.Round, Title: questionTitle(q), Answer: q.Answer})
		}
	}
	for i, f := range rec.ToolFeedback {
		reply.ToolFeedback = append(reply.ToolFeedback, ShowToolFeedback{N: i + 1, Role: f.Role, Tool: f.Tool, Kind: f.Kind, Proposal: f.Proposal, Staged: f.Staged, Filed: f.Filed, Asked: f.Asked, Error: f.FileError})
	}
	return reply, nil
}

// RenderReply is the answer of run.render: the render's name and its text,
// plain text of at most 64 KiB.
type RenderReply struct {
	Name string `json:"name"`
	Text string `json:"text"`
}

// runRender reads one render of a run (run.render, S121, *proposed*). The
// render must be one the run's card lists, and the engine's ReadRender applies
// its guards to the file: a regular .txt file of the UI pass's renders
// directory, not a link, as plain text of at most 64 KiB. Any run, name or file
// that fails is not_found, except a record that exists and cannot be read: that
// is an error saying so (openRun). It does not wait for the run: it reads the
// stored record and the file.
func (d *Daemon) runRender(p RunAction) (RenderReply, error) {
	run, err := d.openRun(p.Run)
	if err != nil {
		return RenderReply{}, err
	}
	missing := &ipc.Error{Code: CodeNotFound, Message: "no render " + p.Name + " for run " + p.Run}
	card := run.Snapshot().Card
	if card == nil || card.UIRound == 0 || !slices.ContainsFunc(card.Renders, func(r runrec.Render) bool { return r.Name == p.Name }) {
		return RenderReply{}, missing
	}
	text, err := engine.ReadRender(d.runs.deps.Store.RunDir(p.Run), card.UIRound, p.Name)
	if err != nil {
		return RenderReply{}, missing
	}
	return RenderReply{Name: p.Name, Text: text}, nil
}

// LedgerEndReply is the reply of run.end-ledger: the ledger run it ended.
type LedgerEndReply struct {
	Run string `json:"run"`
}

// endLedger ends a stale slicer ledger run with outcome stopped and its running
// steps failed (S175, *proposed*). It re-reads the ledger, so a heartbeat that
// arrived after the owner opened the pane wins. It refuses a ledger run that an
// unfinished engine run owns: the owner stops that run on its own pane.
func (d *Daemon) endLedger(ctx context.Context, p RunAction) (LedgerEndReply, error) {
	proj, err := d.registered(p.Project)
	if err != nil {
		return LedgerEndReply{}, err
	}
	runs, err := d.runs.deps.Slicer.RelayRuns(ctx, proj.Path, false)
	if err != nil {
		return LedgerEndReply{}, err
	}
	i := slices.IndexFunc(runs, func(r slicercli.RelayRun) bool { return r.ID == p.Run })
	if i < 0 {
		return LedgerEndReply{}, &ipc.Error{Code: CodeNotFound, Message: "no ledger run " + p.Run}
	}
	if state := runs[i].State; state != "stale" {
		return LedgerEndReply{}, &ipc.Error{Code: CodeRefused, Message: fmt.Sprintf("ledger run %s is %s, not stale", p.Run, state)}
	}
	d.runs.mu.Lock()
	stored, err := d.runs.deps.Store.List()
	d.runs.mu.Unlock()
	if err != nil {
		return LedgerEndReply{}, err
	}
	for _, r := range stored {
		if rec := r.Snapshot(); rec.RelayRun == p.Run && !runrec.IsFinal(rec.State) {
			return LedgerEndReply{}, &ipc.Error{Code: CodeRefused, Message: fmt.Sprintf("ledger run %s belongs to engine run %s; stop that run instead", p.Run, rec.ID)}
		}
	}
	if err := d.runs.deps.Slicer.RelayEnd(ctx, runrec.Writer{}, proj.Path, p.Run, "stopped", "fail"); err != nil {
		return LedgerEndReply{}, err
	}
	return LedgerEndReply{Run: p.Run}, nil
}

// usageRoleOrder is the role order `ork stats --usage` prints. Any other role
// follows, in name order.
var usageRoleOrder = []string{"implementer", "reviewer", "gate", "architect", "orchestrator", "ui", "ui-pass"}

func usageRoleRank(role string) int {
	if i := slices.Index(usageRoleOrder, role); i >= 0 {
		return i
	}
	return len(usageRoleOrder)
}

func usageSeconds(role runrec.RoleRecord) int {
	if role.StartedAt.IsZero() || role.EndedAt.IsZero() || role.EndedAt.Before(role.StartedAt) {
		return 0
	}
	return int(role.EndedAt.Sub(role.StartedAt).Seconds())
}

func usageReviewRole(role string) bool {
	switch role {
	case engine.RoleReviewer, engine.RoleArchitect, engine.RoleUI, "ui-pass":
		return true
	default:
		return false
	}
}

// countUsageFindings counts fix, owner and later findings in one role report.
// Implementer and orchestrator reports are not finding reports. A stored
// Record.Findings entry is not counted here: the report is the source.
// Use accepted-report rules, including the owner's --accept-shape choice.
func countUsageFindings(role, report string) (fix, owner, later int) {
	if strings.TrimSpace(report) == "" {
		return 0, 0, 0
	}
	switch {
	case role == engine.RoleGate:
		t, err := engine.TriageGateAccepted(report)
		if err != nil || t == nil {
			return 0, 0, 0
		}
		return t.FixCount, len(t.Owner), len(t.Later)
	case usageReviewRole(role):
		t, err := engine.TriageAccepted(report)
		if err != nil || t == nil {
			return 0, 0, 0
		}
		return t.FixCount, len(t.Owner), len(t.Later)
	default:
		return 0, 0, 0
	}
}

// usageFindingRole reports whether a role writes a finding report that
// countUsageFindings reads: a reviewer, architect, UI pass or gate.
func usageFindingRole(role string) bool {
	return role == engine.RoleGate || usageReviewRole(role)
}

// findingReportText reads a stored finding report by the file name its record
// holds, from the run directory (S1554). It returns "" when the record names no
// report, the role writes no finding report, or the file cannot be read.
func findingReportText(dir string, role runrec.RoleRecord) string {
	if role.Report == "" || !usageFindingRole(role.Role) {
		return ""
	}
	text, err := engine.ReadReport(dir, role.Report)
	if err != nil {
		return ""
	}
	return text
}

// usageEmptyFix reports a run that reached round 2 with no fix finding in any
// round-1 finding report. A round-1 report that cannot be read leaves the run
// uncounted (S1554).
func usageEmptyFix(dir string, rec runrec.Record) bool {
	if rec.Round < 2 {
		return false
	}
	for _, role := range rec.Roles {
		if role.Round != 1 || role.Report == "" || !usageFindingRole(role.Role) {
			continue
		}
		text, err := engine.ReadReport(dir, role.Report)
		if err != nil {
			return false
		}
		fix, _, _ := countUsageFindings(role.Role, text)
		if fix > 0 {
			return false
		}
	}
	return true
}

type usageKey struct{ role, vendor, model string }

type localModelKey struct{ role, vendor, model, served string }

type usageAcc struct {
	steps, tokens, seconds int
	cost                   float64
	known                  bool
}

type exitKey struct{ role, vendor, class string }

type findingAcc struct{ fix, owner, later int }

func usageCostValue(known bool, cost float64) *float64 {
	if !known {
		return nil
	}
	v := cost
	return &v
}

// localVendor reports whether a vendor runs on this machine: its name ends in
// -local (for example claude-local, codex-local).
func localVendor(vendor string) bool {
	return strings.HasSuffix(vendor, "-local")
}

// roleCost returns a step's cost in USD and whether that cost is known. A local
// vendor costs nothing, so its step is $0 and known whatever the record holds;
// the claude CLI prices a local model's run as if a cloud model ran (S1894).
// Any other vendor is known when its own or session cost is non-zero.
func roleCost(role runrec.RoleRecord) (float64, bool) {
	if localVendor(role.Vendor) {
		return 0, true
	}
	if role.CostUSD != 0 || role.SessionCostUSD != 0 {
		return role.CostUSD, true
	}
	return 0, false
}

// statsUsage folds the project's stored run records into usage totals (S386,
// *proposed*). ork keeps only the latest finished runs, so the read covers the
// runs still on disk. Tokens and cost are each round's own, not the vendor
// session total. The reply carries no report text. It also counts
// sliver chains and reads the spec checks from slicer's ledger (S1587).
func (d *Daemon) statsUsage(ctx context.Context, p UsageParams) (UsageResult, error) {
	var since time.Time
	if p.Since != "" {
		t, err := time.Parse("2006-01-02", p.Since)
		if err != nil {
			return UsageResult{}, badParams(fmt.Errorf("since %q is not a YYYY-MM-DD date", p.Since))
		}
		since = t
	}
	stored, err := d.runs.deps.Store.List()
	if err != nil {
		return UsageResult{}, err
	}
	rows := map[usageKey]*usageAcc{}
	localModels := map[localModelKey]int{}
	exits := map[exitKey]int{}
	reasons := map[UsageExitReason]int{}
	rounds := map[int]int{}
	findings := map[string]*findingAcc{}
	var runCount, empty, haikuRequests, haikuLongRequests int
	var earliest time.Time
	var chains UsageChains
	var midCost float64
	var midKnown, midUnknown bool
	chainIDs := map[string]bool{}
	for _, r := range stored {
		rec := r.Snapshot()
		if p.Project != "" && rec.Project != p.Project {
			continue
		}
		if !since.IsZero() && rec.CreatedAt.Before(since) {
			continue
		}
		runCount++
		rounds[rec.Round]++
		dir := r.Dir()
		if usageEmptyFix(dir, rec) {
			empty++
		}
		if earliest.IsZero() || rec.CreatedAt.Before(earliest) {
			earliest = rec.CreatedAt
		}
		mid := false
		if rec.Chain != "" {
			chains.Slivers++
			chainIDs[rec.Chain] = true
			if mid = rec.SliverIndex < rec.SliverCount; mid {
				chains.MidSlivers++
			}
		}
		for _, role := range rec.Roles {
			// "ork" is the vendor of a gate ork passed in code: no model call.
			if mid && usageFindingRole(role.Role) && role.Vendor != "ork" {
				chains.MidSteps++
				chains.MidTokens += role.Tokens
				if cost, known := roleCost(role); known {
					midKnown = true
					midCost += cost
				} else {
					midUnknown = true
				}
			}
			key := usageKey{role.Role, role.Vendor, role.Model}
			acc := rows[key]
			if acc == nil {
				acc = &usageAcc{}
				rows[key] = acc
			}
			acc.steps++
			acc.tokens += role.Tokens
			acc.seconds += usageSeconds(role)
			if cost, known := roleCost(role); known {
				acc.known = true
				acc.cost += cost
			}
			if role.Exit != "" && role.Exit != string(engine.ExitOK) {
				exits[exitKey{role.Role, role.Vendor, role.Exit}]++
				if p.ExitReasons {
					reason, _, _ := strings.Cut(role.Reason, "\n")
					reason = strings.TrimSpace(reason)
					runes := []rune(reason)
					if len(runes) > 90 {
						reason = string(runes[:90])
					}
					if reason == "" {
						reason = "(none)"
					}
					reasons[UsageExitReason{Role: role.Role, Vendor: role.Vendor, Class: role.Exit, Reason: reason}]++
				}
			}
			if localVendor(role.Vendor) {
				served := ""
				if role.Local != nil {
					served = role.Local.ServedModel
				}
				localModels[localModelKey{role.Role, role.Vendor, role.Model, served}]++
			}
			haikuRequests += role.HaikuRequests
			haikuLongRequests += role.HaikuLongRequests
			fix, owner, later := countUsageFindings(role.Role, findingReportText(dir, role))
			if fix+owner+later == 0 {
				continue
			}
			f := findings[role.Role]
			if f == nil {
				f = &findingAcc{}
				findings[role.Role] = f
			}
			f.fix += fix
			f.owner += owner
			f.later += later
		}
	}
	res := UsageResult{
		Project:        p.Project,
		Since:          p.Since,
		Runs:           runCount,
		Rows:           make([]UsageRow, 0, len(rows)),
		Exits:          make([]UsageExit, 0, len(exits)),
		Rounds:         make([]UsageRounds, 0, len(rounds)),
		EmptyFixRounds: empty,
		Findings:       make([]UsageFinding, 0, len(findings)),
		LocalModels:    make([]UsageLocalModel, 0, len(localModels)),
		Outside:        []UsageOutside{},
	}
	if haikuRequests > 0 {
		res.Haiku = &UsageHaiku{Requests: haikuRequests, LongRequests: haikuLongRequests}
	}
	chains.Chains = len(chainIDs)
	chains.MidCostUSD = usageCostValue(midKnown, midCost)
	chains.MidCostKnown = !midUnknown
	res.Chains = chains
	// The spec check runs outside a run, so only slicer's ledger has it. A
	// failed read is named in the reply and changes no other number (S1587).
	from := p.Since
	if from == "" && !earliest.IsZero() {
		from = earliest.UTC().Format("2006-01-02")
	}
	if p.Project != "" && from != "" {
		file, err := d.loadRegistry()
		if err != nil {
			res.OutsideError = err.Error()
		} else if project, ok := find(file, p.Project); ok {
			res.OutsideSince = from
			stats, err := d.runs.deps.Slicer.RelayStatsPerRun(ctx, project.Path, from)
			if err != nil {
				res.OutsideError = err.Error()
			} else {
				row := UsageOutside{Role: engine.RoleSpecCheck}
				for _, run := range stats.PerRun {
					// The ledger role of the spec check on contract v12 and v13.
					if seconds, ok := run.RoleSeconds[engine.RoleSpecCheck]; ok {
						row.Runs++
						row.Seconds += seconds
					}
				}
				if row.Runs > 0 {
					res.Outside = append(res.Outside, row)
				}
			}
		}
	}
	rowKeys := make([]usageKey, 0, len(rows))
	for key := range rows {
		rowKeys = append(rowKeys, key)
	}
	slices.SortFunc(rowKeys, func(a, b usageKey) int {
		if c := usageRoleRank(a.role) - usageRoleRank(b.role); c != 0 {
			return c
		}
		if a.role != b.role {
			return strings.Compare(a.role, b.role)
		}
		if a.vendor != b.vendor {
			return strings.Compare(a.vendor, b.vendor)
		}
		return strings.Compare(a.model, b.model)
	})
	for _, key := range rowKeys {
		acc := rows[key]
		res.Rows = append(res.Rows, UsageRow{
			Role: key.role, Vendor: key.vendor, Model: key.model,
			Steps: acc.steps, Tokens: acc.tokens, Seconds: acc.seconds,
			CostUSD: usageCostValue(acc.known, acc.cost),
		})
	}
	localKeys := make([]localModelKey, 0, len(localModels))
	for key := range localModels {
		localKeys = append(localKeys, key)
	}
	slices.SortFunc(localKeys, func(a, b localModelKey) int {
		if c := usageRoleRank(a.role) - usageRoleRank(b.role); c != 0 {
			return c
		}
		if a.role != b.role {
			return strings.Compare(a.role, b.role)
		}
		if a.vendor != b.vendor {
			return strings.Compare(a.vendor, b.vendor)
		}
		if a.model != b.model {
			return strings.Compare(a.model, b.model)
		}
		return strings.Compare(a.served, b.served)
	})
	for _, key := range localKeys {
		res.LocalModels = append(res.LocalModels, UsageLocalModel{
			Role: key.role, Vendor: key.vendor, Model: key.model, Served: key.served, Rounds: localModels[key],
		})
	}
	exitKeys := make([]exitKey, 0, len(exits))
	for key := range exits {
		exitKeys = append(exitKeys, key)
	}
	slices.SortFunc(exitKeys, func(a, b exitKey) int {
		if c := usageRoleRank(a.role) - usageRoleRank(b.role); c != 0 {
			return c
		}
		if a.role != b.role {
			return strings.Compare(a.role, b.role)
		}
		if a.vendor != b.vendor {
			return strings.Compare(a.vendor, b.vendor)
		}
		return strings.Compare(a.class, b.class)
	})
	for _, key := range exitKeys {
		res.Exits = append(res.Exits, UsageExit{Role: key.role, Vendor: key.vendor, Class: key.class, Count: exits[key]})
	}
	if p.ExitReasons {
		list := make([]UsageExitReason, 0, len(reasons))
		for key, count := range reasons {
			key.Count = count
			list = append(list, key)
		}
		slices.SortFunc(list, func(a, b UsageExitReason) int {
			if a.Count != b.Count {
				return b.Count - a.Count
			}
			if c := strings.Compare(a.Reason, b.Reason); c != 0 {
				return c
			}
			if c := strings.Compare(a.Role, b.Role); c != 0 {
				return c
			}
			if c := strings.Compare(a.Vendor, b.Vendor); c != 0 {
				return c
			}
			return strings.Compare(a.Class, b.Class)
		})
		res.ExitReasons = &list
	}
	roundKeys := make([]int, 0, len(rounds))
	for n := range rounds {
		roundKeys = append(roundKeys, n)
	}
	slices.Sort(roundKeys)
	for _, n := range roundKeys {
		res.Rounds = append(res.Rounds, UsageRounds{Rounds: n, Runs: rounds[n]})
	}
	findKeys := make([]string, 0, len(findings))
	for role := range findings {
		findKeys = append(findKeys, role)
	}
	slices.SortFunc(findKeys, func(a, b string) int {
		if c := usageRoleRank(a) - usageRoleRank(b); c != 0 {
			return c
		}
		return strings.Compare(a, b)
	})
	for _, role := range findKeys {
		f := findings[role]
		res.Findings = append(res.Findings, UsageFinding{Role: role, Fix: f.fix, Owner: f.owner, Later: f.later})
	}
	return res, nil
}
