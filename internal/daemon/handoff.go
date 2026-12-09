// SPDX-License-Identifier: GPL-3.0-or-later

package daemon

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"

	"github.com/squalor-xyz/ork/internal/engine"
	"github.com/squalor-xyz/ork/internal/handoff"
	"github.com/squalor-xyz/ork/internal/ipc"
	"github.com/squalor-xyz/ork/internal/runrec"
)

// MethodHandoffSave writes the session handoff snapshot (*proposed* wire,
// S1585; adj 1061).
const MethodHandoffSave = "handoff.save"

// MethodHandoffNote adds, lists or finishes session notes (*proposed* wire,
// S1620; adj 1080).
const MethodHandoffNote = "handoff.note"

// HandoffNoteParams is one note call. Op is "add", "list" or "done". add needs
// Project and Text. list takes a Project, or lists every project's notes when
// it is empty. done needs IDs.
type HandoffNoteParams struct {
	Op      string `json:"op"`
	Project string `json:"project,omitempty"`
	Text    string `json:"text,omitempty"`
	IDs     []int  `json:"ids,omitempty"`
}

// HandoffNoteResult holds the notes the call touched, newest first: add the new
// note, list the open ones, done the removed ones.
type HandoffNoteResult struct {
	Notes []handoff.Note `json:"notes"`
}

// Who asks for a save: the tick, with `ork handoff save`, or the daemon.
const (
	handoffByTick   = "tick"
	handoffByDaemon = "daemon"
)

// HandoffSaveParams asks for one save. By is "tick" or "daemon". A non-nil
// Prompt replaces the stored tick prompt (adj 1073). Scratch is where the
// markdown copy goes; empty leaves the choice to the daemon.
type HandoffSaveParams struct {
	By      string  `json:"by"`
	Prompt  *string `json:"prompt,omitempty"`
	Scratch string  `json:"scratch,omitempty"`
}

// HandoffSaveResult is the paths one save wrote.
type HandoffSaveResult struct {
	JSON     string `json:"json"`
	Markdown string `json:"markdown"`
	Scratch  string `json:"scratch,omitempty"`
}

// handoffSave writes one snapshot under the state directory. Saves run one at a
// time, so the files never go back to an older read.
func (d *Daemon) handoffSave(ctx context.Context, p HandoffSaveParams) (*HandoffSaveResult, error) {
	if p.By != handoffByTick && p.By != handoffByDaemon {
		return nil, badParams(errors.New(`by must be "tick" or "daemon"`))
	}
	d.runs.handoffs.saveMu.Lock()
	defer d.runs.handoffs.saveMu.Unlock()
	dir := filepath.Join(d.cfg.Paths.Dir, handoff.DirName)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, err
	}
	promptPath := filepath.Join(dir, handoff.PromptName)
	if p.Prompt != nil {
		if err := handoff.WriteFile(promptPath, []byte(*p.Prompt)); err != nil {
			return nil, err
		}
	}
	prompt, err := os.ReadFile(promptPath)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, err
	}
	snap, selfHost, err := d.buildHandoff(ctx, p.By)
	if err != nil {
		return nil, err
	}
	// A read cut short by a shutdown is not a snapshot: keep the last one.
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	snap.Prompt = string(prompt)
	scratch := p.Scratch
	if scratch == "" && selfHost != "" {
		if info, err := os.Stat(filepath.Join(selfHost, ".scratch")); err == nil && info.IsDir() {
			scratch = filepath.Join(selfHost, ".scratch", handoff.ScratchName)
		}
	}
	if err := handoff.Write(dir, *snap, scratch); err != nil {
		return nil, err
	}
	return &HandoffSaveResult{
		JSON:     filepath.Join(dir, handoff.JSONName),
		Markdown: filepath.Join(dir, handoff.MarkdownName),
		Scratch:  scratch,
	}, nil
}

// buildHandoff makes the snapshot from one status read, plus slicer's parallel
// plan and git's unpushed count per project. It also returns the path of the
// self-host project's checkout, or "" for none. A failed read of one project
// sets its error and the build goes on.
func (d *Daemon) buildHandoff(ctx context.Context, by string) (*handoff.Snapshot, string, error) {
	status, err := d.status(ctx, StatusParams{})
	if err != nil {
		return nil, "", err
	}
	snap := &handoff.Snapshot{
		Version: handoff.Version, SavedAt: d.cfg.Clock.Now(), SavedBy: by, BuildID: status.BuildID,
		Projects: make([]handoff.Project, 0, len(status.Projects)),
	}
	if s := status.Slots; s != nil {
		snap.Slots = handoff.Slots{CloudUsed: s.CloudUsed, CloudCap: s.CloudCap, LocalUsed: s.LocalUsed, LocalCap: s.LocalCap}
	}
	for _, v := range status.VendorsOut {
		snap.VendorsOut = append(snap.VendorsOut, handoff.VendorOut{Vendor: v.Vendor, Reason: v.Reason, Since: v.Since, Until: v.Until})
	}
	// The notes are read once; a failed read is an error of every project.
	notes, notesErr := handoff.ReadNotes(filepath.Join(d.cfg.Paths.Dir, handoff.DirName))
	selfHost := ""
	for _, ps := range status.Projects {
		if ps.SelfHost {
			selfHost = ps.Path
		}
		snap.Projects = append(snap.Projects, d.handoffProject(ctx, ps, notes.Notes, notesErr))
	}
	return snap, selfHost, nil
}

// projectNotes is the open notes of one project, newest first.
func projectNotes(notes []handoff.Note, project string) []handoff.Note {
	var out []handoff.Note
	for _, n := range notes {
		if project == "" || n.Project == project {
			out = append(out, n)
		}
	}
	slices.SortFunc(out, func(a, b handoff.Note) int { return b.ID - a.ID })
	return out
}

func (d *Daemon) handoffProject(ctx context.Context, ps ProjectStatus, notes []handoff.Note, notesErr error) handoff.Project {
	out := handoff.Project{Name: ps.Name, Path: ps.Path, BehindMain: ps.BehindMain, Notes: projectNotes(notes, ps.Name)}
	for _, r := range ps.EngineRuns {
		unlanded := r.State == runrec.StateCommitted && !r.Landed && !r.Dismissed
		if runrec.IsFinal(r.State) && !unlanded {
			continue
		}
		run := handoff.Run{
			ID: r.ID, Item: r.Item, Parent: r.Parent, State: r.State, Worktree: r.Worktree, Branch: r.Branch,
			QuestionKey: r.Key, Wait: r.Wait, UpdatedAt: r.UpdatedAt,
		}
		if r.SliverCount > 0 {
			run.Sliver = fmt.Sprintf("%d of %d", r.SliverIndex, r.SliverCount)
		}
		if n := len(r.Roles); n > 0 {
			run.Role, run.Round = r.Roles[n-1].Role, r.Roles[n-1].Round
			run.FixRounds = max(run.Round-1, 0)
		}
		if r.Question != nil {
			run.Question = r.Question.Title
		} else if r.Pending == runrec.PendingQuestion && !r.ResumeWaiting {
			// A question with no options has its text only in the wait, before
			// the command. A wait with no command says something else.
			if i := strings.LastIndex(r.Wait, handoff.NextSuffix); i >= 0 {
				run.Question = r.Wait[:i]
			}
		}
		out.Runs = append(out.Runs, run)
		if unlanded {
			out.Unlanded = append(out.Unlanded, r.ID)
		}
	}
	for _, a := range ps.Open {
		out.OpenAsks = append(out.OpenAsks, handoff.Ask{ID: a.ID, Key: a.Key, Title: a.Title})
	}
	// A held item's ask is the first open record, in id order, that references it
	// (adj 1081).
	byID := slices.Clone(ps.Open)
	slices.SortStableFunc(byID, func(a, b OpenRecord) int { return a.ID - b.ID })
	for _, h := range ps.Held {
		held := handoff.Held{ID: h.ID, Title: h.Title}
		if i := slices.IndexFunc(byID, func(r OpenRecord) bool { return slices.Contains(r.Refs, h.ID) }); i >= 0 {
			r := byID[i]
			held.Ask = &handoff.HeldAsk{ID: r.ID, Key: r.Key, Title: r.Title, Recommendation: r.Recommendation}
			for _, o := range r.Options {
				held.Ask.Options = append(held.Ask.Options, handoff.AskOption{Label: o.Label, Summary: o.Summary})
			}
		}
		out.Held = append(out.Held, held)
	}
	for _, q := range ps.SpecQuestions {
		out.SpecQuestions = append(out.SpecQuestions, handoff.SpecQuestion{Item: q.Item, Keys: q.Keys})
	}
	// Only the status parts the snapshot shows: an empty list from a failed read
	// must not look like none.
	for _, e := range ps.Errors {
		if e.Part == "items" || e.Part == "open" {
			out.Errors = append(out.Errors, e.Part+": "+e.Message)
		}
	}
	if notesErr != nil {
		out.Errors = append(out.Errors, "notes: "+notesErr.Error())
	}
	// A group of runs whose project is gone has no checkout to read.
	if ps.Path == "" {
		return out
	}
	if plan, err := d.runs.deps.Slicer.PlanParallel(ctx, ps.Path); err != nil {
		out.ReadyError = err.Error()
	} else {
		for _, wave := range plan.Waves {
			for _, item := range wave.Items {
				out.Ready = append(out.Ready, handoff.Ready{ID: item.ID, Title: item.Title, Wave: wave.Wave})
			}
		}
	}
	res, err := engine.PlainGit(d.runs.deps)(ctx, ps.Path, "rev-list", "--count", "@{upstream}..HEAD")
	if err == nil {
		var n int
		if n, err = strconv.Atoi(strings.TrimSpace(string(res.Stdout))); err == nil {
			out.Unpushed = n
		}
	}
	if err != nil {
		out.UnpushedError = err.Error()
	}
	return out
}

// handoffNote adds, lists or finishes session notes in notes.json beside the
// snapshot (*proposed*, S1620; adj 1080). It holds the save lock while it reads
// and writes the file, so a save never reads half a change. A change then asks
// for a daemon save.
func (d *Daemon) handoffNote(p HandoffNoteParams) (*HandoffNoteResult, error) {
	switch p.Op {
	case "add":
		p.Text = strings.TrimSpace(p.Text)
		if p.Project == "" {
			return nil, badParams(errors.New("add needs a project"))
		}
		if p.Text == "" {
			return nil, badParams(errors.New("add needs the text of the note"))
		}
	case "list":
	case "done":
		if len(p.IDs) == 0 {
			return nil, badParams(errors.New("done needs at least one note id"))
		}
	default:
		return nil, badParams(fmt.Errorf(`op must be "add", "list" or "done", got %q`, p.Op))
	}
	if d.cfg.Paths.Dir == "" {
		return nil, errors.New("no state directory to keep notes in")
	}
	if p.Op == "add" {
		f, err := d.loadRegistry()
		if err != nil {
			return nil, err
		}
		if _, ok := find(f, p.Project); !ok {
			return nil, notFound(p.Project, f)
		}
	}

	changed := false
	res, err := func() (*HandoffNoteResult, error) {
		d.runs.handoffs.saveMu.Lock()
		defer d.runs.handoffs.saveMu.Unlock()
		dir := filepath.Join(d.cfg.Paths.Dir, handoff.DirName)
		f, err := handoff.ReadNotes(dir)
		if err != nil {
			return nil, err
		}
		switch p.Op {
		case "list":
			return &HandoffNoteResult{Notes: nonNil(projectNotes(f.Notes, p.Project))}, nil
		case "add":
			n := handoff.Note{ID: f.NextID, Project: p.Project, Text: p.Text, AddedAt: d.cfg.Clock.Now()}
			f.NextID++
			f.Notes = append(f.Notes, n)
			if err := handoff.WriteNotes(dir, f); err != nil {
				return nil, err
			}
			changed = true
			return &HandoffNoteResult{Notes: []handoff.Note{n}}, nil
		}
		// done: every id must be an open note, or none is removed.
		var gone, kept []handoff.Note
		for _, n := range f.Notes {
			if slices.Contains(p.IDs, n.ID) {
				gone = append(gone, n)
			} else {
				kept = append(kept, n)
			}
		}
		for _, id := range p.IDs {
			if !slices.ContainsFunc(gone, func(n handoff.Note) bool { return n.ID == id }) {
				return nil, &ipc.Error{Code: CodeNotFound, Message: fmt.Sprintf("no open note %d", id)}
			}
		}
		f.Notes = kept
		if err := handoff.WriteNotes(dir, f); err != nil {
			return nil, err
		}
		changed = true
		return &HandoffNoteResult{Notes: nonNil(projectNotes(gone, ""))}, nil
	}()
	if err != nil {
		return nil, err
	}
	if changed {
		d.runs.handoffs.request()
	}
	return res, nil
}

// daemonHandoff is the save the daemon makes on its own. A daemon with no state
// directory has nowhere to put it.
func (d *Daemon) daemonHandoff(ctx context.Context) error {
	if d.cfg.Paths.Dir == "" {
		return nil
	}
	_, err := d.handoffSave(ctx, HandoffSaveParams{By: handoffByDaemon})
	return err
}

// handoffQueue runs the daemon's saves: one worker at a time, and every request
// made during a save folds into one follow-up.
type handoffQueue struct {
	saveMu sync.Mutex // one save writes at a time, the tick's too

	// mu guards the three flags. No call is made under it: a request may come
	// from code that holds the run manager's lock.
	mu      sync.Mutex
	running bool
	pending bool
	closed  bool

	ctx    context.Context
	cancel context.CancelFunc
	wg     sync.WaitGroup
	write  func(context.Context) error
	log    io.Writer
}

func newHandoffQueue(write func(context.Context) error, log io.Writer) *handoffQueue {
	ctx, cancel := context.WithCancel(context.Background())
	return &handoffQueue{ctx: ctx, cancel: cancel, write: write, log: log}
}

func (q *handoffQueue) request() {
	q.mu.Lock()
	defer q.mu.Unlock()
	if q.closed {
		return
	}
	if q.running {
		q.pending = true
		return
	}
	q.running = true
	q.wg.Add(1)
	go q.run()
}

func (q *handoffQueue) run() {
	defer q.wg.Done()
	for {
		if err := q.write(q.ctx); err != nil && q.ctx.Err() == nil {
			fmt.Fprintf(q.log, "handoff: %v\n", err)
		}
		q.mu.Lock()
		if !q.closed && q.pending {
			q.pending = false
			q.mu.Unlock()
			continue
		}
		q.pending, q.running = false, false
		q.mu.Unlock()
		return
	}
}

// close cancels the save in flight, drops the follow-up and joins the worker.
func (q *handoffQueue) close() {
	q.mu.Lock()
	q.closed = true
	q.cancel()
	q.mu.Unlock()
	q.wg.Wait()
}
