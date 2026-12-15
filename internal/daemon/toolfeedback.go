// SPDX-License-Identifier: GPL-3.0-or-later

package daemon

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"

	"github.com/squalor-xyz/ork/internal/adjcli"
	"github.com/squalor-xyz/ork/internal/engine"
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
	mu   sync.Mutex
	done map[string]bool // project path and record id
}

// toolFeedbackDir is where the Why outlines of filed items are written.
func (d *Daemon) toolFeedbackDir() string {
	return filepath.Join(d.cfg.Paths.Dir, "tool-feedback")
}

// fileDecidedToolFeedback files a slice in p for each record of a fetched
// decided part whose key starts with "tool-feedback." and whose decision is
// "file", unless it has handled that record since start (S388, *proposed*; adj
// 415, 416). Whoever decided the record, ork or the owner's delegate with a
// direct `adj decide`, the next fetch of the part gets here. It never decides
// a record. A failure is printed and the record is tried again on the next
// fetch.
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
		}
	}
}

// feedbackFile files one tool feedback entry from outside a run through the
// same steps as a role's (S723, *proposed*; adj 768, 771): key, dedupe by the
// key, target routing, near-duplicate notes, and for a feature entry the adj
// question. It writes no run record. Item is the entry's item, and Run only
// names an ork run in the filed text.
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
	dir := d.toolFeedbackDir()
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, err
	}
	deps := d.runDeps(proj)
	w := runrec.Writer{Now: deps.Now, Sleep: deps.Sleep, Backoff: deps.Backoff}
	res := engine.FileToolFeedback(ctx, deps, w, dir, proj, p.Item, engine.ToolFeedbackSource{RunID: p.Run, By: p.By}, []runrec.ToolFeedback{f})[0]
	target := engine.ToolFeedbackTarget(proj, p.Item, d.toolProject, f).Project
	if res.Err != nil {
		return nil, feedbackFileError(res, target.Name)
	}
	// The write is done; the refresh is only freshness.
	_ = d.cache.Refresh(ctx, target, source.Items, source.Deps)
	return &FeedbackFileResult{Key: res.Key, Project: target.Name, Filed: res.Filed, Existing: res.Existing, Asked: res.Asked, Near: res.Near, Covered: res.Covered}, nil
}

func feedbackFileError(res engine.ToolFeedbackResult, project string) error {
	e := ipc.ErrorOf(res.Err)
	message := res.Err.Error()
	if res.Filed != "" {
		message = "filed " + res.Filed + " in " + project + ", but " + message + "; running ork feedback again is safe"
	}
	return &ipc.Error{Code: e.Code, Message: message}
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

func (d *Daemon) fileToolFeedbackRecord(ctx context.Context, p registry.Project, rec adjcli.Record) error {
	dir := d.toolFeedbackDir()
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	deps := d.runDeps(p)
	w := runrec.Writer{Now: deps.Now, Sleep: deps.Sleep, Backoff: deps.Backoff}
	_, err := engine.FileDecidedToolFeedback(ctx, deps, w, dir, p, rec)
	return err
}
