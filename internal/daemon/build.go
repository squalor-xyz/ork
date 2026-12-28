// SPDX-License-Identifier: GPL-3.0-or-later

package daemon

import (
	"context"
	"debug/buildinfo"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path"
	"strings"
	"sync"
	"time"

	"github.com/squalor-xyz/ork/internal/clirun"
	"github.com/squalor-xyz/ork/internal/engine"
	"github.com/squalor-xyz/ork/internal/ipc"
	"github.com/squalor-xyz/ork/internal/registry"
	"github.com/squalor-xyz/ork/internal/runrec"
	"github.com/squalor-xyz/ork/internal/slicercli"
	"github.com/squalor-xyz/ork/internal/source"
)

const BehindNotice = "daemon behind main: restart with ork daemon restart"

// BuildTimeout and BuildTailLines bound the self-host build step that the CLI's
// restart --rebuild and the daemon's own rebuild share (S431, *proposed*).
const (
	BuildTimeout   = 10 * time.Minute
	BuildTailLines = 20
)

// BuildError is a failed self-host build: why it failed and the last lines of
// its output.
type BuildError struct {
	Reason string   // "exit 1", "timed out" or "cancelled"
	Lines  []string // the last BuildTailLines lines of output, or the cause
}

func (e *BuildError) Error() string {
	return fmt.Sprintf("build failed (%s)\n%s", e.Reason, strings.Join(e.Lines, "\n"))
}

// RunBuild runs a project's build command in its directory through sh, with the
// ten-minute timeout and the process-group cleanup of clirun. It returns nil
// when the build exits 0. The CLI and the daemon both call it, so the build is
// one piece of code.
func RunBuild(ctx context.Context, dir, command string) *BuildError {
	res, err := clirun.Run(ctx, clirun.Call{Bin: "sh", Args: []string{"-c", command}, Dir: dir, Timeout: BuildTimeout})
	if err == nil {
		return nil
	}
	tail := strings.TrimSpace(string(res.Stdout) + "\n" + string(res.Stderr))
	if tail == "" {
		tail = err.Error()
	}
	lines := strings.Split(tail, "\n")
	if len(lines) > BuildTailLines {
		lines = lines[len(lines)-BuildTailLines:]
	}
	reason := fmt.Sprintf("exit %d", res.ExitCode)
	if errors.Is(err, context.DeadlineExceeded) {
		reason = "timed out"
	}
	if errors.Is(err, context.Canceled) {
		reason = "cancelled"
	}
	return &BuildError{Reason: reason, Lines: lines}
}

// RebuildConfig holds the seams of the daemon's own rebuild (S431, *proposed*;
// adj 464). Every field may be nil.
type RebuildConfig struct {
	// Build runs the project's build command; nil means RunBuild.
	Build func(ctx context.Context, p registry.Project) *BuildError
	// Prepare validates the newly built executable and returns the function that
	// starts it as the successor daemon; nil means the executable of this process,
	// as the CLI's restart does (PrepareRestartExe).
	Prepare func(ctx context.Context) (func(context.Context) error, error)
	// Revision reads the revision of the executable the successor would run and
	// its path; nil means the executable of this process, read with
	// debug/buildinfo. A revision equal to the running build's means the build
	// did not replace the daemon's executable (S431 review).
	Revision func(ctx context.Context) (revision, path string, err error)
	// Poll is how often a drain looks for the last running role to end; 0 means
	// one second.
	Poll time.Duration
	// HoldLimit is how long a drain holds role starts; 0 means RebuildHoldLimit.
	HoldLimit time.Duration
}

// RebuildHoldLimit is the longest a drain holds role starts before it releases
// them (S1365; adj 997 selfhost.rebuild-drain-limit = both; 20 minutes is adj
// 997's example value).
const RebuildHoldLimit = 20 * time.Minute

// Rebuild states, as a project's status reports them.
const (
	RebuildDraining = "draining"
	RebuildReleased = "released"
	RebuildBuilding = "building"
	RebuildFailed   = "failed"
)

// RebuildStatus is the daemon's own rebuild of a project that opted in
// (S431, *proposed*; adj 464): a drain that waits for the running roles, the
// build, or the failure of the last build.
type RebuildStatus = source.Rebuild

// RebuildNotice is the message of the first project whose daemon rebuild is
// pending or failed, or "". Unlike BehindWarning it speaks while roles run: a
// drain is exactly then.
func RebuildNotice(status *StatusResult) string {
	if status == nil {
		return ""
	}
	for _, p := range status.Projects {
		if p.Rebuild != nil {
			return p.Rebuild.Message
		}
	}
	return ""
}

// rebuildFailure is the last failed build of a project, kept until main moves.
type rebuildFailure struct {
	head   string
	reason string
	lines  []string
}

// rebuildState is the daemon's rebuild bookkeeping. It has its own lock, a leaf
// lock: it is never held while another is taken.
type rebuildState struct {
	mu        sync.Mutex
	active    string // the path of the project that drains, "" when none
	state     string
	slot      string                      // the path of the project whose landing slot the build holds now, "" when none (S784)
	successor func(context.Context) error // starts the rebuilt daemon once this one has exited
	stop      context.CancelFunc          // ends Run
	failures  map[string]rebuildFailure   // by project path
	wake      chan struct{}               // a drain looks again when it receives; buffered by one
	bg        sync.WaitGroup              // the checkRebuild, drain and autoLoop goroutines this daemon started; only tests wait on it (S1213)
}

type buildEntry struct {
	selfHost, behind bool
}

// projectBuild compares the running revision with the main checkout's branch.
// A failed read is not evidence that this is ork's repository or is behind.
func (d *Daemon) projectBuild(ctx context.Context, p registry.Project) (selfHost, behind bool) {
	revision, _, _ := strings.Cut(d.cfg.BuildID, "+modified=")
	if len(revision) != 40 && len(revision) != 64 {
		return false, false
	}
	if _, err := hex.DecodeString(revision); err != nil {
		return false, false
	}
	d.buildMu.Lock()
	defer d.buildMu.Unlock()
	// Keep only registered paths, even after projects are removed or relocated.
	registered := false
	f, regErr := registry.Load(d.registryPath())
	if regErr == nil {
		paths := make(map[string]bool, len(f.Projects))
		for _, project := range f.Projects {
			paths[project.Path] = true
		}
		registered = paths[p.Path]
		for key := range d.builds {
			path, _, _ := strings.Cut(key, "\x00")
			if !paths[path] {
				delete(d.builds, key)
			}
		}
	}
	head, readErr := d.git(ctx, p, "rev-parse", "HEAD", "--symbolic-full-name", "HEAD")
	parts := strings.Fields(string(head.Stdout))
	valid := readErr == nil && len(parts) == 2 && strings.HasPrefix(parts[1], "refs/heads/")
	key := ""
	if valid {
		key = strings.Join([]string{p.Path, d.cfg.BuildID, parts[0], parts[1]}, "\x00")
		if entry, ok := d.builds[key]; ok {
			return entry.selfHost, entry.behind
		}
	}
	// A changed key, detached checkout or failed read invalidates the old entry.
	for old := range d.builds {
		if strings.HasPrefix(old, p.Path+"\x00") {
			delete(d.builds, old)
		}
	}
	if _, err := d.git(ctx, p, "cat-file", "-e", revision+"^{commit}"); err != nil {
		return false, false
	}
	if !valid {
		return true, false
	}
	behind = false
	if parts[0] != revision {
		result, err := d.git(ctx, p, "merge-base", "--is-ancestor", revision, parts[0])
		if err != nil && result.ExitCode != 1 {
			return true, false
		}
		behind = err == nil
	}
	if registered {
		if d.builds == nil {
			d.builds = make(map[string]buildEntry)
		}
		d.builds[key] = buildEntry{selfHost: true, behind: behind}
	}
	return true, behind
}

// EngineSlice reports a Files path under the code that runs a relay.
func EngineSlice(detail *slicercli.Detail) bool {
	if detail == nil || detail.Slice == nil {
		return false
	}
	for _, section := range detail.Slice.Sections {
		if !strings.EqualFold(section.Heading, "Files") {
			continue
		}
		// The project Files convention puts each path inside backticks.
		parts := strings.Split(section.Body, "`")
		for i := 1; i < len(parts); i += 2 {
			file, _, _ := strings.Cut(parts[i], ":")
			file = path.Clean(file)
			for _, dir := range []string{"internal/engine", "internal/daemon", "cmd"} {
				if file == dir || strings.HasPrefix(file, dir+"/") {
					return true
				}
			}
		}
	}
	return false
}

// EngineConflict names the two slices that cannot share a wave.
func EngineConflict(a, b string) string {
	return fmt.Sprintf("engine conflict: %s and %s touch internal/engine, internal/daemon or cmd; launch separately", a, b)
}

// BlockedMessage names blocked items and their blockers in the supplied order.
func BlockedMessage(ids []string, deps []slicercli.ItemDeps, titles map[string]string) string {
	members := make(map[string]bool, len(ids))
	for _, id := range ids {
		members[id] = true
	}
	var messages, blockedIDs, blockerIDs []string
	seenBlockers := map[string]bool{}
	titled := map[string]bool{}
	inWave := false
	for _, item := range deps {
		var blockers []string
		for _, blocker := range item.BlockedBy {
			reason := "not done"
			if blocker != item.ID && members[blocker] {
				reason = "in this wave, " + reason
				inWave = true
			}
			name := blocker
			// A blocker shared by several items shows its title the first time only.
			if title := strings.Join(strings.Fields(runrec.PlainText(titles[blocker])), " "); title != "" && !titled[blocker] {
				titled[blocker] = true
				name += ` "` + title + `"`
			}
			blockers = append(blockers, name+" ("+reason+")")
			if !seenBlockers[blocker] {
				seenBlockers[blocker] = true
				blockerIDs = append(blockerIDs, blocker)
			}
		}
		if len(blockers) > 0 {
			messages = append(messages, item.ID+" waits on "+strings.Join(blockers, ", "))
			blockedIDs = append(blockedIDs, item.ID)
		}
	}
	if len(messages) == 0 {
		return ""
	}
	next := "land " + joinAnd(blockerIDs) + " first"
	if inWave {
		next = "untick " + joinAnd(blockedIDs) + ", or " + next
	}
	return strings.Join(append(messages, next), "; ")
}

// joinAnd writes names as "A", "A and B" or "A, B and C".
func joinAnd(names []string) string {
	if len(names) < 2 {
		return strings.Join(names, "")
	}
	return strings.Join(names[:len(names)-1], ", ") + " and " + names[len(names)-1]
}

// BehindWarning is available only at the daemon's idle point.
func BehindWarning(status *StatusResult) string {
	if status == nil || status.RolesRunning {
		return ""
	}
	for _, p := range status.Projects {
		if p.SelfHost && p.BehindMain {
			if p.BuildCommand != "" {
				return BehindNotice + " --rebuild"
			}
			return BehindNotice
		}
	}
	return ""
}

// executableRevision reads the vcs revision stamped in the executable of this
// process, as a successor started from that path would carry it. A file with no
// stamp has the revision "".
func executableRevision(context.Context) (revision, path string, err error) {
	path, err = os.Executable()
	if err != nil {
		return "", "", err
	}
	path = strings.TrimSuffix(path, " (deleted)")
	info, err := buildinfo.ReadFile(path)
	if err != nil {
		return "", path, err
	}
	for _, s := range info.Settings {
		if s.Key == "vcs.revision" {
			return s.Value, path, nil
		}
	}
	return "", path, nil
}

// rebuildKick wakes a drain that waits for the running roles to end. It never
// blocks.
func (d *Daemon) rebuildKick() {
	select {
	case d.rebuild.wake <- struct{}{}:
	default:
	}
}

// mainHead is the commit the project's main checkout is at, or "".
func (d *Daemon) mainHead(ctx context.Context, p registry.Project) string {
	res, err := d.git(ctx, p, "rev-parse", "HEAD", "--symbolic-full-name", "HEAD")
	if err != nil {
		return ""
	}
	if parts := strings.Fields(string(res.Stdout)); len(parts) > 0 {
		return parts[0]
	}
	return ""
}

// inertPath reports whether a changed file, as git names it (a slash path from
// the repository root), cannot change the ork binary (S721; adj 761,
// selfhost.rebuild-skip-inert). The inert set is: a _test.go file; any file under
// docs/, decisions/, landed-changed/, .slicer/ or a testdata/ directory; and a
// *.md file in the repository root. A non-test .go file is never inert, nor is
// anything else, so a file that could enter the binary (go.mod, go.sum, scripts,
// the .md files embedded from internal/) is never skipped.
func inertPath(p string) bool {
	p = path.Clean(p)
	if p == "." || p == ".." || strings.HasPrefix(p, "../") || strings.HasPrefix(p, "/") {
		return false
	}
	if strings.HasSuffix(p, ".go") {
		return strings.HasSuffix(p, "_test.go")
	}
	if !strings.Contains(p, "/") {
		return strings.HasSuffix(p, ".md")
	}
	for _, dir := range []string{"docs/", "decisions/", "landed-changed/", ".slicer/"} {
		if strings.HasPrefix(p, dir) {
			return true
		}
	}
	return strings.HasPrefix(p, "testdata/") || strings.Contains(p, "/testdata/")
}

// landingNeedsRebuild reports whether a rebuild could change the daemon: true
// unless every file that differs between the running build and head is inert
// (S721; adj 761, selfhost.rebuild-skip-inert). The diff always runs
// from the running build, not from the last landing, so a later landing that
// changes code drains and the skipped files go into that rebuild. A modified
// running build, a diff that fails and an empty diff cannot be trusted and
// return true.
func (d *Daemon) landingNeedsRebuild(ctx context.Context, p registry.Project, head string) bool {
	revision, modified, _ := strings.Cut(d.cfg.BuildID, "+modified=")
	if modified == "true" {
		return true
	}
	// --no-renames: with rename detection git lists only the new path, so a file
	// moved from the binary to an inert path would look inert.
	res, err := d.git(ctx, p, "diff", "--name-only", "--no-renames", "-z", revision, head)
	if err != nil {
		return true
	}
	files := strings.Split(strings.TrimSuffix(string(res.Stdout), "\x00"), "\x00")
	// Empty output splits into one empty path, which inertPath refuses.
	for _, f := range files {
		if !inertPath(f) {
			return true
		}
	}
	return false
}

// startDrain triggers the drain manually (S1764), without requiring AutoRebuild
// or applying the remembered failure and inert-files skips. It refuses if no
// self-host project is registered, its build command is missing, or it is current.
func (d *Daemon) startDrain(ctx context.Context) (*DrainResult, error) {
	f, err := d.loadRegistry()
	if err != nil {
		return nil, err
	}
	for _, p := range f.Projects {
		selfHost, behind := d.projectBuild(ctx, p)
		if !selfHost {
			continue
		}
		if p.BuildCommand == "" {
			return nil, &ipc.Error{Code: "drain_refused", Message: fmt.Sprintf("project has no build command; use ork projects set %s --build CMD", p.Name)}
		}
		d.rebuild.mu.Lock()
		active := d.rebuild.active
		if active != "" {
			d.rebuild.mu.Unlock()
			for _, project := range f.Projects {
				if project.Path == active {
					if status := d.rebuildStatus(project); status != nil {
						return &DrainResult{Message: status.Message}, nil
					}
				}
			}
			return &DrainResult{Message: "rebuild pending: building"}, nil
		}
		if !behind {
			d.rebuild.mu.Unlock()
			return nil, &ipc.Error{Code: "drain_refused", Message: "daemon is current; nothing to rebuild"}
		}
		d.rebuild.active, d.rebuild.state = p.Path, RebuildBuilding
		d.rebuild.mu.Unlock()
		head := d.mainHead(ctx, p)
		d.runs.mu.Lock()
		bgctx := d.runs.ctx
		d.runs.mu.Unlock()
		d.rebuild.bg.Go(func() { d.drain(bgctx, p, head) })
		return &DrainResult{Started: true, Message: "rebuild pending: building"}, nil
	}
	return nil, &ipc.Error{Code: "drain_refused", Message: "no registered self-host project"}
}

// checkRebuild starts a drain for the first project that opted in to the
// daemon's own rebuild (S431, *proposed*; adj 464, selfhost.auto-rebuild), is
// self-host, has a build command and leaves the daemon behind main. It is called
// after a landing, when the daemon starts and when a project sets auto_rebuild.
// One drain runs at a time. A project whose last build failed is left alone
// until main moves again. It starts no goroutine when there is nothing to do.
func (d *Daemon) checkRebuild() {
	d.runs.mu.Lock()
	ctx, closed := d.runs.ctx, d.runs.closed
	d.runs.mu.Unlock()
	if closed {
		return
	}
	f, err := d.loadRegistry()
	if err != nil {
		return
	}
	for _, p := range f.Projects {
		if !p.AutoRebuild || p.BuildCommand == "" {
			continue
		}
		selfHost, behind := d.projectBuild(ctx, p)
		head, needsRebuild := "", true
		if selfHost && behind {
			head = d.mainHead(ctx, p)
			// Run git before the lock, not under it.
			needsRebuild = d.landingNeedsRebuild(ctx, p, head)
		}
		d.rebuild.mu.Lock()
		if !selfHost || !behind {
			delete(d.rebuild.failures, p.Path)
			d.rebuild.mu.Unlock()
			continue
		}
		if fail, ok := d.rebuild.failures[p.Path]; ok {
			if fail.head == head {
				d.rebuild.mu.Unlock()
				continue
			}
			delete(d.rebuild.failures, p.Path)
		}
		if !needsRebuild {
			// Every file that differs from the running build is inert (S721; adj
			// 761): no drain, no hold. The daemon stays reported behind main.
			d.rebuild.mu.Unlock()
			continue
		}
		if d.rebuild.active != "" {
			d.rebuild.mu.Unlock()
			return
		}
		d.rebuild.active, d.rebuild.state = p.Path, RebuildBuilding
		d.rebuild.mu.Unlock()
		d.rebuild.bg.Go(func() { d.drain(ctx, p, head) })
		return
	}
}

// drain holds every new role start, builds and checks the new executable while
// roles run, waits until no role runs and ends the daemon with a successor to
// start (S431; adj 464 and adj 465, decided). The hold is set first, before the
// build, and no new run or queued run starts while it is set (S1638, owner
// decision 2026-12-09; it replaces the build-first timing of adj 797 and adj 798).
// The build takes the project's landing slot: a landing in progress finishes
// first, and a landing that wants to start waits for the build to end. It never
// cancels a role: the hold only blocks a start, and the daemon ends only when
// every run is held or at rest. A failed build keeps this daemon and releases the
// hold. The hold limit (RebuildHoldLimit, or RebuildConfig.HoldLimit; S1365, adj
// 997) starts after the build: then the drain releases the hold, held starts and
// the queue go on with the current build, and the daemon ends at the first
// moment no role, check or job runs (adj 464's idle form). After one more limit
// the drain sets the hold again, unless an implementer or split part role of a
// local vendor runs; the hold and its release repeat until the daemon ends
// (S2192, adj 1436).
func (d *Daemon) drain(ctx context.Context, p registry.Project, head string) {
	hold := d.runs.deps.Hold
	// The hold comes before the build, so the roles that run are the only wait
	// (S1638). rebuildEnd and rebuildFail release it.
	hold.Set(true)
	d.changed(p.Name, source.Runs)
	build := d.cfg.Rebuild.Build
	if build == nil {
		build = func(ctx context.Context, p registry.Project) *BuildError {
			return RunBuild(ctx, p.Path, p.BuildCommand)
		}
	}
	prepare := d.cfg.Rebuild.Prepare
	if prepare == nil {
		prepare = func(ctx context.Context) (func(context.Context) error, error) {
			exe, err := os.Executable()
			if err != nil {
				return nil, err
			}
			return PrepareRestartExe(ctx, exe, d.cfg.Paths)
		}
	}
	revision := d.cfg.Rebuild.Revision
	if revision == nil {
		revision = executableRevision
	}
	poll := d.cfg.Rebuild.Poll
	if poll <= 0 {
		poll = time.Second
	}
	// The landing slot is held for the build only: roles run on meanwhile, and a
	// landing waits for it (owner decision 2026-11-30).
	release, err := d.runs.deps.Landings.Acquire(ctx, p.Path)
	if err != nil {
		d.rebuildEnd(p)
		return
	}
	// The wait text of a landing that waits for the slot shows only from here:
	// before it, the build itself waits for a landing in progress (S784).
	d.rebuildSetSlot(p.Path)
	d.changed(p.Name, source.Runs)
	start, ok := func() (func(context.Context) error, bool) {
		defer func() {
			d.rebuildSetSlot("")
			release()
			d.changed(p.Name, source.Runs)
		}()
		if berr := build(ctx, p); berr != nil {
			d.rebuildFail(p, head, "build failed ("+berr.Reason+")", berr.Lines)
			return nil, false
		}
		s, err := prepare(ctx)
		if err != nil {
			d.rebuildFail(p, head, "new executable not usable", []string{err.Error()})
			return nil, false
		}
		// A build that did not replace the file this daemon runs from would
		// start the same build again, and the successor would rebuild again,
		// with no end. Compare the revisions and keep this daemon.
		rev, path, rerr := revision(ctx)
		if rerr != nil {
			d.rebuildFail(p, head, "new executable not readable", []string{rerr.Error()})
			return nil, false
		}
		if running, _, _ := strings.Cut(d.cfg.BuildID, "+modified="); rev != "" && rev == running {
			d.rebuildFail(p, head, "the build did not change the daemon executable "+path, []string{"the executable still holds revision " + rev, "the build command must write the file the daemon runs from"})
			return nil, false
		}
		return s, true
	}()
	if !ok {
		return
	}
	// The build is good: the hold is already set (S1638), and the drain waits for
	// the roles that run.
	d.rebuildSetState(RebuildDraining)
	d.changed(p.Name, source.Runs)
	limit := d.cfg.Rebuild.HoldLimit
	if limit <= 0 {
		limit = RebuildHoldLimit
	}
	expire := time.After(limit)
	tick := time.NewTicker(poll)
	defer tick.Stop()
	// released says the hold is released since releasedAt (S2192, adj 1436).
	released, releasedAt := false, time.Time{}
	for {
		d.runs.mu.Lock()
		_, _, idle := d.drainStateLocked()
		closed := d.runs.closed
		// The manager lock keeps run admission out between the read of the records
		// and the hold, and the state changes with the hold under that lock. An engine
		// checks the hold without the lock and records a role only after its brief is
		// built, so a local role that passes the check but is not yet recorded is
		// missed: the hold is then set and released after one more limit (S2192).
		again := false
		if released && time.Since(releasedAt) >= limit {
			localRuns, readable := d.localImplementerRunsLocked()
			again = readable && !localRuns
		}
		if again {
			hold.Set(true)
			d.rebuildSetState(RebuildDraining)
		}
		d.runs.mu.Unlock()
		if closed || ctx.Err() != nil {
			d.rebuildEnd(p)
			return
		}
		if idle && d.exitForRebuild(start) {
			return
		}
		if again {
			// One more limit starts with the hold set again (S2192, adj 1436).
			d.changed(p.Name, source.Runs)
			expire = time.After(limit)
			released = false
		}
		select {
		case <-ctx.Done():
		case <-tick.C:
		case <-d.rebuild.wake:
		case <-expire:
			// The hold limit passed: held starts and the queue go on with the
			// current build. The state is set before the queue starts, which
			// reads it (S1638).
			hold.Set(false)
			d.rebuildSetState(RebuildReleased)
			d.changed(p.Name, source.Runs)
			d.startQueuedAfterLand()
			expire = nil
			released, releasedAt = true, time.Now()
		}
	}
}

func (d *Daemon) rebuildSetState(state string) {
	d.rebuild.mu.Lock()
	d.rebuild.state = state
	d.rebuild.mu.Unlock()
}

// rebuildSetSlot records the project whose landing slot the build holds, or ""
// when it holds none (S784).
func (d *Daemon) rebuildSetSlot(path string) {
	d.rebuild.mu.Lock()
	d.rebuild.slot = path
	d.rebuild.mu.Unlock()
}

// rebuildHoldsSlot reports that the build holds the landing slot of the project
// at path now (S784). It takes only the leaf rebuild lock.
func (d *Daemon) rebuildHoldsSlot(path string) bool {
	d.rebuild.mu.Lock()
	defer d.rebuild.mu.Unlock()
	return path != "" && d.rebuild.slot == path
}

// rebuildEnd ends a drain that the daemon's own stop interrupted.
func (d *Daemon) rebuildEnd(p registry.Project) {
	d.rebuild.mu.Lock()
	d.rebuild.active, d.rebuild.state = "", ""
	d.rebuild.mu.Unlock()
	d.runs.deps.Hold.Set(false)
	d.changed(p.Name, source.Runs)
}

// rebuildFail records the failure and keeps this daemon. The drain set the hold
// before the build, so it releases the hold and starts the queue with the current
// build (S1638). It is not tried again until main moves.
func (d *Daemon) rebuildFail(p registry.Project, head, reason string, lines []string) {
	d.rebuild.mu.Lock()
	if d.rebuild.failures == nil {
		d.rebuild.failures = map[string]rebuildFailure{}
	}
	d.rebuild.failures[p.Path] = rebuildFailure{head: head, reason: reason, lines: lines}
	d.rebuild.active, d.rebuild.state = "", ""
	d.rebuild.mu.Unlock()
	d.runs.deps.Hold.Set(false)
	fmt.Fprintf(os.Stderr, "daemon not rebuilt: %s: %s\n", reason, strings.Join(lines, "\n"))
	d.changed(p.Name, source.Runs)
	d.startQueuedAfterLand()
}

// rebuildHoldsStarts reports that a restart is pending: a drain runs and its
// hold is not released. While it is true a new run queues and no queued run
// starts (S1638, *proposed*). It takes only the leaf rebuild lock, so it is safe
// under the manager lock.
func (d *Daemon) rebuildHoldsStarts() bool {
	d.rebuild.mu.Lock()
	defer d.rebuild.mu.Unlock()
	return d.rebuild.active != "" && d.rebuild.state != RebuildReleased
}

// exitForRebuild ends the daemon, with start as its successor, when every run is
// held or at rest. It checks under the manager lock and closes admission under
// it, so no role starts between the check and the exit. It reports whether the
// daemon is ending. The hold stays set, unless the hold limit released it: a
// held start must not go on while the runs are being joined.
func (d *Daemon) exitForRebuild(start func(context.Context) error) bool {
	d.runs.mu.Lock()
	if d.runs.closed {
		d.runs.mu.Unlock()
		return true
	}
	if _, _, idle := d.drainStateLocked(); !idle {
		d.runs.mu.Unlock()
		return false
	}
	// Only a role actually waiting at the hold gets automatic recovery. Owner
	// pauses, queued runs and approval waits retain their existing behavior.
	for id, m := range d.runs.runs {
		if m.engine == nil || !m.engine.HeldForRebuild() {
			continue
		}
		if err := m.engine.MarkRebuildResume(); err != nil {
			fmt.Fprintf(os.Stderr, "mark rebuild resume %s: %v\n", id, err)
			// A missing marker leaves this run at the ordinary interrupted
			// pause. It must not stall the rebuild or every other held run.
		}
	}
	d.runs.closed = true
	d.runs.mu.Unlock()
	d.rebuild.mu.Lock()
	d.rebuild.successor = start
	stop := d.rebuild.stop
	d.rebuild.mu.Unlock()
	if stop != nil {
		stop()
	}
	return true
}

// startSuccessor starts the rebuilt daemon, once Run has joined its runs and
// before it releases the lock: the successor retries the lock for two seconds.
func (d *Daemon) startSuccessor() {
	d.rebuild.mu.Lock()
	start := d.rebuild.successor
	d.rebuild.successor = nil
	d.rebuild.mu.Unlock()
	if start == nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	if err := start(ctx); err != nil {
		fmt.Fprintf(os.Stderr, "start the rebuilt daemon: %v\n", err)
	}
}

// drainStateLocked counts what a drain waits for: waiting is the roles, checks
// and other jobs that still run, held the runs and spec checks that wait at the
// hold, and idle is true when nothing still runs. A queued run, a pause and an
// approval wait count for nothing: none has a role. A run counts as held only
// when a role start waits at the hold and none of its roles or checks runs. The
// caller holds the manager lock.
func (d *Daemon) drainStateLocked() (waiting, held int, idle bool) {
	hold := d.runs.deps.Hold
	specHeld := min(hold.SpecWaiting(), d.runs.specJobs)
	held += specHeld
	waiting += d.runs.specJobs - specHeld
	counted := map[string]bool{}
	for id, m := range d.runs.runs {
		if !m.busy || m.recoveryFailed {
			continue
		}
		counted[id] = true
		if m.engine != nil && m.engine.HeldForRebuild() {
			held++
			continue
		}
		waiting++
		if m.engine != nil {
			waiting += max(0, len(m.engine.Working())-1)
		}
	}
	stored, err := d.runs.deps.Store.List()
	if err != nil {
		return waiting + 1, held, false // as activeRunsLocked: keep the daemon when the run state cannot be read
	}
	for _, r := range stored {
		rec := r.Snapshot()
		if counted[rec.ID] {
			continue
		}
		if m := d.runs.runs[rec.ID]; m != nil && m.recoveryFailed {
			continue
		}
		switch rec.State {
		case runrec.StateCommitted, runrec.StateStopped, runrec.StatePaused, runrec.StateAwaitingApproval, runrec.StateQueued:
		default:
			waiting++
		}
	}
	return waiting, held, waiting == 0
}

// localImplementerRunsLocked reports whether an implementer or split part role of
// a local vendor runs, read from the run records (S2192, adj 1436). readable is
// false when the records cannot be read. The caller holds the manager lock. A run
// in a state that has no role now (drainStateLocked) is skipped: a role that did
// not end leaves an unended record there.
func (d *Daemon) localImplementerRunsLocked() (running, readable bool) {
	stored, err := d.runs.deps.Store.List()
	if err != nil {
		return false, false
	}
	for _, r := range stored {
		rec := r.Snapshot()
		switch rec.State {
		case runrec.StateCommitted, runrec.StateStopped, runrec.StatePaused, runrec.StateAwaitingApproval, runrec.StateQueued:
			continue
		}
		for _, role := range rec.Roles {
			if role.EndedAt.IsZero() && (role.Role == engine.RoleImplementer || role.Role == engine.RolePart) && engine.IsLocalVendor(role.Vendor) {
				return true, true
			}
		}
	}
	return false, true
}

// rebuildStatus is the project's rebuild for a status: the drain that runs, or
// the build that failed, or nil.
func (d *Daemon) rebuildStatus(p registry.Project) *RebuildStatus {
	d.rebuild.mu.Lock()
	active, state := d.rebuild.active, d.rebuild.state
	fail, failed := d.rebuild.failures[p.Path]
	d.rebuild.mu.Unlock()
	if active == p.Path && active != "" {
		d.runs.mu.Lock()
		waiting, held, _ := d.drainStateLocked()
		d.runs.mu.Unlock()
		message := "rebuild pending: building"
		if state == RebuildReleased {
			message = "rebuild pending: hold released; restarts when no role runs"
		} else if state != RebuildBuilding {
			message = fmt.Sprintf("rebuild pending: waiting for %d roles", waiting)
			if waiting == 1 {
				message = "rebuild pending: waiting for 1 role"
			}
		}
		return &RebuildStatus{State: state, Waiting: waiting, Held: held, Message: message}
	}
	if failed {
		return &RebuildStatus{State: RebuildFailed, Message: "daemon not rebuilt: " + fail.reason, Output: fail.lines}
	}
	return nil
}

// StaleBuild reports a differing or unknown daemon build.
func StaleBuild(own, theirs string) bool {
	if own == "" {
		own = "dev"
	}
	return theirs == "" || theirs == "unknown" || theirs != own
}
