// SPDX-License-Identifier: GPL-3.0-or-later

package daemon

import (
	"context"
	"errors"
	"fmt"
	"os"
	"slices"
	"strconv"
	"strings"
	"sync"

	"github.com/squalor-xyz/ork/internal/adjcli"
	"github.com/squalor-xyz/ork/internal/engine"
	"github.com/squalor-xyz/ork/internal/feedbackinbox"
	"github.com/squalor-xyz/ork/internal/ipc"
	"github.com/squalor-xyz/ork/internal/registry"
	"github.com/squalor-xyz/ork/internal/runrec"
	"github.com/squalor-xyz/ork/internal/source"
)

// toolFeedbackFiling remembers the decided tool feedback records that the
// daemon has filed or is filing since it started (S388, *proposed*). The
// memory is in this process only: a restart sees a record again, and slicer
// returns the item that its key already names, so nothing is filed twice.
type toolFeedbackFiling struct {
	mu      sync.Mutex
	done    map[string]bool // project path and record id
	running map[string]bool // project paths with a filing job running; guarded by mu (S2175)
	closing bool            // the daemon is stopping, so no job starts; guarded by mu (S2175)
	jobs    sync.WaitGroup  // the filing jobs; Run joins them at stop (S2175)
}

// startToolFeedbackFiling starts the background job that files the decided records
// of p and then reads slicer's feedback log for p (S2175, *proposed*). It returns
// at once. It starts no job while one runs for p, or once the daemon is stopping:
// a record that only this fetch held is tried by a later fetch.
func (d *Daemon) startToolFeedbackFiling(p registry.Project, records []adjcli.Record) {
	d.toolFeedback.mu.Lock()
	if d.toolFeedback.closing || d.toolFeedback.running[p.Path] {
		d.toolFeedback.mu.Unlock()
		return
	}
	if d.toolFeedback.running == nil {
		d.toolFeedback.running = map[string]bool{}
	}
	d.toolFeedback.running[p.Path] = true
	d.toolFeedback.jobs.Add(1)
	d.toolFeedback.mu.Unlock()

	d.runs.mu.Lock()
	ctx := d.runs.ctx
	d.runs.mu.Unlock()
	go func() {
		defer d.toolFeedback.jobs.Done()
		defer func() {
			d.toolFeedback.mu.Lock()
			delete(d.toolFeedback.running, p.Path)
			d.toolFeedback.mu.Unlock()
		}()
		d.fileDecidedToolFeedback(ctx, p, records)
		d.askSlicerFeedbackLog(ctx, p)
	}()
}

// joinToolFeedbackFiling is the daemon's stop for the filing jobs: no job starts
// after it, and it returns once the running jobs end. The caller cancels the run
// manager's context first, so a job in a slicer call ends at once (S2175).
func (d *Daemon) joinToolFeedbackFiling() {
	d.toolFeedback.mu.Lock()
	d.toolFeedback.closing = true
	d.toolFeedback.mu.Unlock()
	d.toolFeedback.jobs.Wait()
}

// fileDecidedToolFeedback files a slice in p for each record of a fetched
// decided part whose key starts with "tool-feedback." and whose decision is
// "file", unless it has handled that record since start (S388, *proposed*; adj
// 415, 416). Whoever decided the record, ork or the owner's delegate with a
// direct `adj decide`, the next fetch of the part gets here. It never decides
// a record. A failure is printed and the record is tried again on the next
// fetch. A checkout that cannot take a write ends the pass at its first record,
// since every later record would fail the same way (S2175).
func (d *Daemon) fileDecidedToolFeedback(ctx context.Context, p registry.Project, records []adjcli.Record) {
	for _, rec := range records {
		if !engine.ToolFeedbackDecidedFile(rec) {
			continue
		}
		mark := p.Path + "\x00" + strconv.Itoa(rec.ID)
		d.toolFeedback.mu.Lock()
		if d.toolFeedback.done[mark] {
			d.toolFeedback.mu.Unlock()
			continue
		}
		if d.toolFeedback.done == nil {
			d.toolFeedback.done = map[string]bool{}
		}
		d.toolFeedback.done[mark] = true
		d.toolFeedback.mu.Unlock()
		if err := d.fileToolFeedbackRecord(ctx, p, rec); err != nil {
			d.toolFeedback.mu.Lock()
			delete(d.toolFeedback.done, mark)
			d.toolFeedback.mu.Unlock()
			fmt.Fprintf(os.Stderr, "tool feedback %s adj #%d: %v\n", p.Name, rec.ID, err)
			if errors.Is(err, engine.ErrNotReady) {
				return
			}
		}
	}
}

// feedbackFile stages one tool feedback entry from outside a run (S723, S2098,
// *proposed*; adj 768, 771). It writes no repository and asks adj nothing: the
// owner accepts the entry from the inbox with feedback.accept. Item is the
// entry's item, and Run names an ork run in the entry's evidence and also
// counts toward the entry's runs.
func (d *Daemon) feedbackFile(ctx context.Context, p FeedbackFileParams) (*FeedbackFileResult, error) {
	f := runrec.ToolFeedback{Role: p.By, Tool: p.Tool, Kind: p.Kind, Proposal: p.Proposal, Evidence: p.Evidence}
	if strings.TrimSpace(p.By) == "" {
		return nil, badParams(fmt.Errorf("by is required"))
	}
	if err := engine.ValidateToolFeedback(f); err != nil {
		return nil, badParams(err)
	}
	if err := rejectLeadingDash("item", p.Item); err != nil {
		return nil, err
	}
	for _, field := range []struct{ name, value string }{{"by", p.By}, {"item", p.Item}, {"run", p.Run}} {
		if strings.ContainsAny(field.value, "\r\n") {
			return nil, badParams(fmt.Errorf("%s must be on one line", field.name))
		}
	}
	proj, err := d.registered(p.Project)
	if err != nil {
		return nil, err
	}
	res := engine.StageToolFeedback(ctx, d.runDeps(proj), proj, p.Item, engine.ToolFeedbackSource{RunID: p.Run, By: p.By}, []engine.ToolFeedback{f})[0]
	if res.Err != nil {
		return nil, feedbackFileError(res)
	}
	target := engine.ToolFeedbackTarget(proj, p.Item, d.toolProject, f).Project
	return &FeedbackFileResult{Key: res.Key, Project: target.Name, Staged: res.Staged, Dropped: res.Dropped, Filed: res.Filed, Asked: res.Asked}, nil
}

func feedbackFileError(res engine.ToolFeedbackResult) error {
	e := ipc.ErrorOf(res.Err)
	return &ipc.Error{Code: e.Code, Message: res.Err.Error()}
}

// feedbackInbox lists the staged entries of the feedback inbox (S2098, *proposed*).
// It reads the inbox file and writes nothing.
func (d *Daemon) feedbackInbox() (*FeedbackInboxResult, error) {
	inbox, err := d.feedbackStore()
	if err != nil {
		return nil, err
	}
	list, err := inbox.List()
	if err != nil {
		return nil, err
	}
	out := &FeedbackInboxResult{Entries: make([]FeedbackInboxEntry, 0, len(list))}
	for _, e := range list {
		out.Entries = append(out.Entries, FeedbackInboxEntry{Key: e.Key, Tool: e.Tool, Kind: e.Kind, Proposal: e.Proposal, Project: e.Project, Title: e.Title, Sources: len(e.Sources), Runs: e.Runs(), Error: e.Error})
	}
	return out, nil
}

// feedbackAccept publishes one staged entry to its project: one commit and one
// push, as engine.PublishFeedback does (S2098, *proposed*). The entry is marked
// published with the item it became. A failure keeps its reason on the entry and
// leaves it staged, so accepting it again is safe.
func (d *Daemon) feedbackAccept(ctx context.Context, p FeedbackKeyParams) (*FeedbackAcceptResult, error) {
	inbox, err := d.feedbackStore()
	if err != nil {
		return nil, err
	}
	stateDir, err := d.publishStateDir()
	if err != nil {
		return nil, err
	}
	e, ok, err := inbox.Get(p.Key)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, &ipc.Error{Code: CodeNotFound, Message: "no feedback entry " + p.Key}
	}
	proj, err := d.registered(e.Project)
	if err != nil {
		return nil, err
	}
	release, err := inbox.Claim(e.Key)
	if err != nil {
		return nil, err
	}
	defer release()
	res, err := engine.PublishFeedback(ctx, d.runDeps(proj), proj, stateDir, engine.PublishRequest{
		Key: e.Key, Tool: e.Tool, Title: e.Title, DiscoveredFrom: e.DiscoveredFrom,
		Why: engine.StagedWhy(e), Repeat: engine.StagedRepeatNote(e),
	})
	if err != nil {
		return nil, errors.Join(err, inbox.SetError(e.Key, err.Error()))
	}
	if err := inbox.Published(e.Key, res.ID); err != nil {
		return nil, fmt.Errorf("%s was published as %s, but the inbox did not record it: %w", e.Key, res.ID, err)
	}
	// The write is done; the refresh is only freshness.
	_ = d.cache.Refresh(ctx, proj, source.Items, source.Deps)
	return &FeedbackAcceptResult{Key: e.Key, Project: proj.Name, Outcome: res.Outcome, ID: res.ID, Committed: res.Committed, Near: res.Near, Covered: res.Covered, Warning: res.Warning}, nil
}

// feedbackMerge moves the staged entry From into the staged entry Into, so the
// sources of both are kept under Into (S2098, *proposed*).
func (d *Daemon) feedbackMerge(p FeedbackMergeParams) (*FeedbackMergeResult, error) {
	inbox, err := d.feedbackStore()
	if err != nil {
		return nil, err
	}
	if err := inbox.Merge(p.From, p.Into); err != nil {
		return nil, err
	}
	return &FeedbackMergeResult{Into: p.Into}, nil
}

// feedbackDrop marks the staged entry as dropped: it is not published, and a later
// report of the same entry is dropped too (S2098, *proposed*).
func (d *Daemon) feedbackDrop(p FeedbackKeyParams) (*FeedbackDropResult, error) {
	inbox, err := d.feedbackStore()
	if err != nil {
		return nil, err
	}
	if err := inbox.Drop(p.Key); err != nil {
		return nil, err
	}
	return &FeedbackDropResult{Key: p.Key}, nil
}

// feedbackStore is the daemon's feedback inbox. It is nil only when the daemon
// has no state directory.
func (d *Daemon) feedbackStore() (*feedbackinbox.Store, error) {
	if s := d.runs.deps.Inbox; s != nil {
		return s, nil
	}
	return nil, errors.New("feedback inbox: the daemon has no state directory")
}

// publishStateDir is the state directory that a publish writes its temporary
// worktrees under. It is empty only when the daemon has no state directory.
func (d *Daemon) publishStateDir() (string, error) {
	if d.cfg.Paths.Dir == "" {
		return "", errors.New("feedback publish: the daemon has no state directory")
	}
	return d.cfg.Paths.Dir, nil
}

// feedbackConsolidate lists the groups of likely duplicate open tool feedback
// slices of a project. With apply it confirms the one group whose keeper is
// apply: its duplicates are retired into the keeper, which gets one note
// (S1823, *proposed*; adj 1226). Without apply it writes nothing.
func (d *Daemon) feedbackConsolidate(ctx context.Context, p FeedbackConsolidateParams) (*FeedbackConsolidateResult, error) {
	if err := rejectLeadingDash("apply", p.Apply); err != nil {
		return nil, err
	}
	proj, err := d.registered(p.Project)
	if err != nil {
		return nil, err
	}
	deps := d.runDeps(proj)
	items, err := deps.Slicer.List(ctx, proj.Path)
	if err != nil {
		return nil, err
	}
	groups := engine.ConsolidateGroups(items)
	out := &FeedbackConsolidateResult{Project: proj.Name, Groups: []FeedbackSliceGroup{}}
	if p.Apply == "" {
		for _, g := range groups {
			out.Groups = append(out.Groups, feedbackSliceGroup(g))
		}
		return out, nil
	}
	i := slices.IndexFunc(groups, func(g engine.FeedbackGroup) bool { return g.Keeper.ID == p.Apply })
	if i < 0 {
		return nil, badParams(fmt.Errorf("%s keeps no group of likely duplicates in %s; run ork feedback consolidate %s to list them", p.Apply, proj.Name, proj.Name))
	}
	w := runrec.Writer{Now: deps.Now, Sleep: deps.Sleep, Backoff: deps.Backoff}
	err = engine.ApplyFeedbackGroup(ctx, deps, w, proj.Path, groups[i])
	// The writes are done, or stopped part way; the refresh is only freshness.
	_ = d.cache.Refresh(ctx, proj, source.Items, source.Deps)
	if err != nil {
		return nil, err
	}
	out.Groups = []FeedbackSliceGroup{feedbackSliceGroup(groups[i])}
	out.Applied = true
	return out, nil
}

func feedbackSliceGroup(g engine.FeedbackGroup) FeedbackSliceGroup {
	out := FeedbackSliceGroup{
		Keeper:     FeedbackSlice{ID: g.Keeper.ID, Title: g.Keeper.Title},
		Duplicates: make([]FeedbackSlice, 0, len(g.Duplicates)),
	}
	for _, dup := range g.Duplicates {
		out.Duplicates = append(out.Duplicates, FeedbackSlice{ID: dup.ID, Title: dup.Title})
	}
	return out
}

// fileToolFeedbackRecord publishes the decided record rec in p (S388, *proposed*;
// adj 415, 416; S2098). It does not refresh the project's cache.
func (d *Daemon) fileToolFeedbackRecord(ctx context.Context, p registry.Project, rec adjcli.Record) error {
	stateDir, err := d.publishStateDir()
	if err != nil {
		return err
	}
	res, err := engine.FileDecidedToolFeedback(ctx, d.runDeps(p), stateDir, p, rec)
	if err != nil {
		return err
	}
	if res.Warning != "" {
		fmt.Fprintf(os.Stderr, "tool feedback %s adj #%d: %s\n", p.Name, rec.ID, res.Warning)
	}
	return nil
}
