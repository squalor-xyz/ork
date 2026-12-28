// SPDX-License-Identifier: GPL-3.0-or-later

package daemon

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/squalor-xyz/ork/internal/engine"
	"github.com/squalor-xyz/ork/internal/ipc"
	"github.com/squalor-xyz/ork/internal/registry"
	"github.com/squalor-xyz/ork/internal/runrec"
	"github.com/squalor-xyz/ork/internal/slicercli"
	"github.com/squalor-xyz/ork/internal/source"
)

// The spec draft (S179, scope.spec-drafting, decided 2026-11-16). A read-only
// role proposes the text of one slice's spec sections; the daemon remembers the
// proposal with the fingerprint of the spec it was made against and writes
// nothing. An approval names the sections the owner approved, and the daemon
// replaces each with `slicer edit ID --section NAME --text ... --render`, after
// it checks that the spec still has that fingerprint. The job is modelled on the
// spec check: it runs on the spec check row (roles.spec-draft-row), outside any
// run, with the read-only fingerprint of the tree (role.readonly-fingerprint).
const (
	MethodSpecDraft      = "spec.draft"       // proposed wire; params SpecDraftParams, result SpecDraftResult
	MethodSpecDraftApply = "spec.draft-apply" // proposed wire; params SpecDraftApplyParams, result SpecDraftApplyResult
)

// SpecDraftParams names the project and the one item to draft.
//
// Answers (S730, adj 759, draft.answer-fold, *proposed*) are KEY=value strings,
// each answering one open question of the item's remembered draft: the key is
// the question's Decision key, or #N for the Nth question when it has none, and
// the value is an option's number or label, or free text. By is the caller's
// ADJ_DECIDED_BY, the owner filing the answers in adj.
type SpecDraftParams struct {
	Project string   `json:"project"`
	Item    string   `json:"item"`
	Answers []string `json:"answers,omitempty"`
	By      string   `json:"by,omitempty"`
	// SpecAhead marks a spec-ahead call: it holds one global_cap slot while it
	// runs and fails with CodeCapFull when the cap is full (S1780).
	SpecAhead bool `json:"spec_ahead,omitempty"`
	// decided are the decided draft questions a spec-ahead redraft follows (S1954,
	// adj 1234). They are not on the wire: only the autopilot sets them.
	decided []engine.DecidedDraftQuestion
}

// SpecDraftSectionView is one section of the draft as the owner sees it: the
// text the slice has now, the proposal, and the command an approval runs. An
// unchanged section has no proposal and no command. Problems are what ork found
// wrong in the proposal; a section with a problem cannot be approved.
type SpecDraftSectionView struct {
	Name      string   `json:"name"`
	Current   string   `json:"current,omitempty"`
	Text      string   `json:"text,omitempty"`
	Unchanged bool     `json:"unchanged,omitempty"`
	Command   string   `json:"command,omitempty"`
	Problems  []string `json:"problems,omitempty"`
	// Advisories are notes about the proposal that never block an approval (S1312,
	// adj 1375).
	Advisories []string `json:"advisories,omitempty"`
	// CurrentProblems are what the same code checks find in the current text,
	// for comparing a draft with the spec it would replace (S1588). They never
	// block an approval.
	CurrentProblems []string `json:"current_problems,omitempty"`
}

// SpecDraftResult is the draft of one item. OwnerNeeded is the text the role
// wrote under Owner needed, empty for none. Notices say what went to adj, or
// why not, when the call carried answers (S730).
type SpecDraftResult struct {
	Item        string                 `json:"item"`
	Sections    []SpecDraftSectionView `json:"sections"`
	OwnerNeeded string                 `json:"owner_needed,omitempty"`
	Notices     []string               `json:"notices,omitempty"`
	// fingerprint is the spec fingerprint the draft was made against (S1986). It is
	// not on the wire: the autopilot keeps it with an unfiled question.
	fingerprint string
}

// SpecDraftApplyParams names the sections of the item's draft that the owner
// approved.
type SpecDraftApplyParams struct {
	Project  string   `json:"project"`
	Item     string   `json:"item"`
	Sections []string `json:"sections"`
	// specAhead marks the autopilot's apply: it writes the spec-ahead note and,
	// when wake_commit is on, commits the item's tracking files, under specMu
	// (S2057). It is not on the wire.
	specAhead bool
}

// SpecDraftApplyResult names the sections that were replaced, in order.
type SpecDraftApplyResult struct {
	Item    string   `json:"item"`
	Applied []string `json:"applied"`
}

// specDraftEntry is what the daemon remembers of a draft until it is replaced,
// fails to be redone or the daemon stops: the views, the fingerprint of the
// spec the draft is valid for, and the sections already applied. An approval
// moves the fingerprint on past its own edits and no further.
type specDraftEntry struct {
	fingerprint string
	ownerNeeded string
	sections    []SpecDraftSectionView
	applied     map[string]bool
	// size and effort are the draft's Estimate block; an apply sets each one on the
	// slice where that field is empty (S2177).
	size   string
	effort int
}

// currentSections maps each heading of `slicer show --json` to its body.
func currentSections(raw []byte) (map[string]string, error) {
	var detail slicercli.Detail
	if err := json.Unmarshal(raw, &detail); err != nil {
		return nil, fmt.Errorf("slicer show: %w", err)
	}
	out := map[string]string{}
	if detail.Slice != nil {
		for _, s := range detail.Slice.Sections {
			out[strings.ToLower(s.Heading)] = strings.TrimSpace(s.Body)
		}
	}
	return out, nil
}

func refused(format string, a ...any) error {
	return &ipc.Error{Code: CodeRefused, Message: fmt.Sprintf(format, a...)}
}

// matchDraftAnswers pairs each KEY=value answer with an open question of the
// draft's Owner needed text and resolves its value, as the run's --answer does
// (a question with no key is #N, the Nth question). It returns the answered
// questions in the draft's order with their answers, and refuses, before
// anything is filed, a draft with no questions, an answer with no `=`, an empty
// or out-of-range value, an unknown key and a repeated key.
func matchDraftAnswers(item, ownerNeeded string, raw []string) ([]engine.SpecQuestion, []string, error) {
	questions, err := engine.ParseOwnerQuestions(ownerNeeded)
	if err != nil {
		return nil, nil, refused("the draft of %s has no open questions to answer", item)
	}
	index := map[string]int{}
	for i, q := range questions {
		address := q.Key
		if address == "" {
			address = fmt.Sprintf("#%d", i+1)
		}
		if _, dup := index[address]; dup {
			return nil, nil, refused("the draft of %s has two questions with the key %s", item, address)
		}
		index[address] = i
	}
	resolved := map[int]string{}
	for _, a := range raw {
		key, value, ok := strings.Cut(a, "=")
		if !ok {
			return nil, nil, refused("answer %q needs KEY=value", a)
		}
		i, ok := index[key]
		if !ok {
			return nil, nil, refused("no open question of %s matches %s", item, key)
		}
		if _, dup := resolved[i]; dup {
			return nil, nil, refused("duplicate answer for %s", key)
		}
		text, err := engine.ResolveSpecAnswer(questions[i], value)
		var outOfRange *engine.AnswerRangeError
		switch {
		case errors.Is(err, engine.ErrEmptyAnswer):
			return nil, nil, refused("empty answer for %s", key)
		case errors.As(err, &outOfRange):
			return nil, nil, refused("answer for %s must be 1-%d or text", key, outOfRange.Max)
		case err != nil:
			return nil, nil, refused("answer for %s: %v", key, err)
		}
		resolved[i] = text
	}
	var asked []engine.SpecQuestion
	var answers []string
	for i, q := range questions {
		if text, ok := resolved[i]; ok {
			asked = append(asked, q)
			answers = append(answers, text)
		}
	}
	return asked, answers, nil
}

// specDraft runs one read-only pass of the spec-draft role over the item and
// remembers the proposal. It writes nothing to the item. A draft that fails
// leaves no proposal, and a new draft replaces an old one. Drafts, spec checks
// and approvals run one at a time, so no edit lands under a running role.
//
// With Answers (S730, adj 759, draft.answer-fold, *proposed*) it first files
// each answer to a question of the remembered draft in adj, and then drafts
// again with the answers in the role's brief, so the new sections follow them.
// A redraft that fails leaves the earlier draft in place, so the same call can
// be repeated: a key already filed is then reported as already decided.
func (d *Daemon) specDraft(ctx context.Context, p SpecDraftParams) (*SpecDraftResult, error) {
	if p.Project == "" || p.Item == "" {
		return nil, badParams(errors.New("spec draft needs a project and an item"))
	}
	if p.SpecAhead {
		release, err := d.takeSpecAheadSlot()
		if err != nil {
			return nil, err
		}
		defer release()
	}
	d.runs.specMu.Lock()
	defer d.runs.specMu.Unlock()
	proj, err := d.registered(p.Project)
	if err != nil {
		return nil, err
	}
	key := specKey(proj.Name, p.Item)
	d.runs.mu.Lock()
	earlier, hadEarlier := d.runs.drafts[key]
	d.runs.mu.Unlock()
	var asked []engine.SpecQuestion
	var answered []string
	if len(p.Answers) > 0 {
		if !hadEarlier {
			return nil, refused("%s has no spec draft to answer; draft it first", p.Item)
		}
		if asked, answered, err = matchDraftAnswers(p.Item, earlier.ownerNeeded, p.Answers); err != nil {
			return nil, err
		}
	}
	d.runs.mu.Lock()
	delete(d.runs.drafts, key)
	d.runs.mu.Unlock()
	remembered := false
	if len(p.Answers) > 0 {
		// A failure after this point puts the earlier draft back.
		defer func() {
			if remembered {
				return
			}
			d.runs.mu.Lock()
			if d.runs.drafts == nil {
				d.runs.drafts = map[string]specDraftEntry{}
			}
			d.runs.drafts[key] = earlier
			d.runs.mu.Unlock()
		}()
	}
	deps := d.runDeps(proj)
	chain, err := d.specChain(ctx, deps, proj, p.Item)
	if err != nil {
		return nil, err
	}
	ctx, end, err := d.beginSpecJob(ctx)
	if err != nil {
		return nil, err
	}
	defer end()
	d.runs.specStateMu.Lock()
	_, err = d.registered(proj.Name)
	d.runs.specStateMu.Unlock()
	if err != nil {
		return nil, err
	}
	var filed []engine.FiledAnswer
	var notices []string
	if len(p.Answers) > 0 {
		// The owner is the caller's ADJ_DECIDED_BY, else the registry's owner; the
		// registry's file_answers turns filing off, as for a spec check's answers.
		reg, err := d.loadRegistry()
		if err != nil {
			return nil, err
		}
		by := engine.ResolveOwner(p.By, reg.Owner)
		filed, notices = engine.FileSpecAnswers(ctx, deps, engine.SpecAnswerConfig{Project: proj, Item: p.Item, Questions: asked, Answers: answered, Adj: proj.Adj && reg.FileAnswersOn(), By: by})
		if !proj.Adj {
			for _, q := range asked {
				if q.Key != "" {
					notices = append(notices, "no adj in this project; not filed in adj: "+q.Key)
				}
			}
		}
	}
	res, err := engine.RunSpecDraft(ctx, deps, engine.SpecDraftConfig{Project: proj, Item: p.Item, Lineup: chain, Dir: filepath.Join(d.specDir(proj.Name, p.Item), "draft"), Answers: filed, Decided: p.decided})
	if errors.Is(err, engine.ErrNoSpec) {
		return nil, refused("%s has no slice spec to draft into; run slicer promote %s first", p.Item, p.Item)
	}
	if err != nil {
		return nil, err
	}
	current, err := currentSections(res.Raw)
	if err != nil {
		return nil, err
	}
	// bySection groups the messages whose advisory flag is advisory (S1312,
	// adj 1375): a blocking problem holds an apply, an advisory never does.
	bySection := func(list []engine.SpecDraftProblem, advisory bool) map[string][]string {
		out := map[string][]string{}
		for _, pr := range list {
			if pr.Advisory == advisory {
				out[pr.Section] = append(out[pr.Section], pr.Message)
			}
		}
		return out
	}
	problems, advisories := bySection(res.Problems, false), bySection(res.Problems, true)
	currentProblems := bySection(res.CurrentProblems, false)
	out := &SpecDraftResult{Item: p.Item, OwnerNeeded: res.Draft.OwnerNeeded, Notices: notices, fingerprint: res.Fingerprint}
	for _, s := range res.Draft.Sections {
		v := SpecDraftSectionView{Name: s.Name, Current: current[strings.ToLower(s.Name)], Unchanged: s.Unchanged, Problems: problems[s.Name], Advisories: advisories[s.Name], CurrentProblems: currentProblems[s.Name]}
		if !s.Unchanged {
			v.Text = s.Text
			v.Command = matrixCommand(slicercli.EditReplaceArgs(p.Item, s.Name, s.Text))
		}
		out.Sections = append(out.Sections, v)
	}
	// An answered draft that asks nothing more releases the autopilot's remembered
	// question for the item (S1986). A failed write is reported, not returned.
	if len(p.Answers) > 0 && strings.TrimSpace(out.OwnerNeeded) == "" {
		if err := d.setAsked(redraftKey{proj.Name, p.Item}, ""); err != nil {
			fmt.Fprintf(os.Stderr, "spec draft: release the question of %s: %v\n", p.Item, err)
		}
	}
	d.runs.mu.Lock()
	if d.runs.drafts == nil {
		d.runs.drafts = map[string]specDraftEntry{}
	}
	d.runs.drafts[key] = specDraftEntry{fingerprint: res.Fingerprint, ownerNeeded: out.OwnerNeeded, sections: out.Sections, applied: map[string]bool{}, size: res.Draft.Size, effort: res.Draft.Effort}
	d.runs.mu.Unlock()
	remembered = true
	return out, nil
}

// specDraftApply replaces each approved section of the item's draft with its
// proposal, one `slicer edit` for each, in the order given. It refuses, before
// it edits anything, an item with no draft, a spec that changed since the draft
// (or since the last approval), and a section that is not in the draft, was left
// unchanged, has a problem or is already applied. A change in the spec made by
// anyone else between the draft and an approval is what the fingerprint catches.
func (d *Daemon) specDraftApply(ctx context.Context, p SpecDraftApplyParams) (*SpecDraftApplyResult, error) {
	if p.Project == "" || p.Item == "" || len(p.Sections) == 0 {
		return nil, badParams(errors.New("spec draft approval needs a project, an item and sections"))
	}
	d.runs.specMu.Lock()
	defer d.runs.specMu.Unlock()
	proj, err := d.registered(p.Project)
	if err != nil {
		return nil, err
	}
	key := specKey(proj.Name, p.Item)
	d.runs.mu.Lock()
	e, ok := d.runs.drafts[key]
	closed := d.runs.closed
	d.runs.mu.Unlock()
	if closed {
		return nil, errors.New("run manager is closed")
	}
	if !ok {
		return nil, refused("%s has no spec draft to approve; draft it first", p.Item)
	}
	deps := d.runDeps(proj)
	raw, err := deps.Slicer.ShowRaw(ctx, proj.Path, p.Item)
	if err != nil {
		return nil, err
	}
	if fp, err := engine.SpecFingerprint(raw); err != nil {
		return nil, err
	} else if fp != e.fingerprint {
		return nil, refused("spec changed since the draft of %s; draft it again", p.Item)
	}
	var names []string
	for _, want := range p.Sections {
		i := slices.IndexFunc(e.sections, func(v SpecDraftSectionView) bool { return strings.EqualFold(v.Name, strings.TrimSpace(want)) })
		if i < 0 {
			return nil, refused("%s has no section %q in its draft", p.Item, want)
		}
		v := e.sections[i]
		switch {
		case slices.Contains(names, v.Name):
			continue
		case v.Unchanged:
			return nil, refused("the draft leaves %s of %s unchanged; there is nothing to apply", v.Name, p.Item)
		case len(v.Problems) > 0:
			return nil, refused("%s of %s has a problem and cannot be applied: %s", v.Name, p.Item, strings.Join(v.Problems, "; "))
		case e.applied[v.Name]:
			return nil, refused("%s of %s is already applied", v.Name, p.Item)
		}
		names = append(names, v.Name)
	}
	out := &SpecDraftApplyResult{Item: p.Item, Applied: []string{}}
	// A section that was written stays written, so the spec-ahead note and commit
	// follow it on every return, a partial apply included (S2057). The defer runs
	// before specMu is released.
	defer func() {
		if p.specAhead && len(out.Applied) > 0 {
			d.recordSpecAhead(ctx, deps, proj, p.Item)
		}
	}()
	forget := func() {
		d.runs.mu.Lock()
		delete(d.runs.drafts, key)
		d.runs.mu.Unlock()
	}
	for _, name := range names {
		v := e.sections[slices.IndexFunc(e.sections, func(v SpecDraftSectionView) bool { return v.Name == name })]
		if err := deps.Slicer.EditReplace(ctx, runrec.Writer{}, proj.Path, p.Item, name, v.Text); err != nil {
			// What was applied stays applied; the draft stays valid for the rest
			// only when the spec can be read again.
			d.keepDraft(ctx, deps, proj, p.Item, key, e, out.Applied)
			return nil, fmt.Errorf("%s: %w", name, err)
		}
		out.Applied = append(out.Applied, name)
	}
	// The sections are written, so the draft's estimate follows them. It goes
	// before the spec is read again, so the new fingerprint has it (S2177).
	setEstimate(ctx, deps, proj.Path, p.Item, raw, e.size, e.effort)
	raw, err = deps.Slicer.ShowRaw(ctx, proj.Path, p.Item)
	if err != nil {
		forget()
		return nil, fmt.Errorf("sections applied to %s, but its spec could not be read again: %w", p.Item, err)
	}
	fp, err := engine.SpecFingerprint(raw)
	if err != nil {
		forget()
		return nil, err
	}
	e.fingerprint = fp
	applied := map[string]bool{}
	for k := range e.applied {
		applied[k] = true
	}
	for _, name := range out.Applied {
		applied[name] = true
	}
	e.applied = applied
	d.runs.mu.Lock()
	d.runs.drafts[key] = e
	d.runs.mu.Unlock()
	// The edit is the write; the refresh is only freshness.
	_ = d.cache.Refresh(ctx, proj, source.Items)
	return out, nil
}

// keepDraft records the sections applied before a failed edit and moves the
// draft's fingerprint to the spec as it is now. When the spec cannot be read, the
// draft is forgotten, so the next approval asks for a new one.
func (d *Daemon) keepDraft(ctx context.Context, deps engine.Deps, proj registry.Project, item, key string, e specDraftEntry, applied []string) {
	forget := func() {
		d.runs.mu.Lock()
		delete(d.runs.drafts, key)
		d.runs.mu.Unlock()
	}
	raw, err := deps.Slicer.ShowRaw(ctx, proj.Path, item)
	if err != nil {
		forget()
		return
	}
	fp, err := engine.SpecFingerprint(raw)
	if err != nil {
		forget()
		return
	}
	e.fingerprint = fp
	marks := map[string]bool{}
	for k := range e.applied {
		marks[k] = true
	}
	for _, name := range applied {
		marks[name] = true
	}
	e.applied = marks
	d.runs.mu.Lock()
	d.runs.drafts[key] = e
	d.runs.mu.Unlock()
}

// setEstimate sets the draft's size and effort on the slice, only where the slice
// has no value for them (S2177). A size or effort the slice already has in its
// fields is never changed. A size held only in the slice object is not replaced
// by the draft either: the set passes that same size, so the slice keeps it. A
// draft with no estimate, or with nothing empty to fill, sets nothing. It is one
// slicer set with only the flags that apply. A failed set is written to stderr
// and stops nothing, as the spec-ahead note does. raw is the slice as
// `slicer show --json --lean` printed it.
func setEstimate(ctx context.Context, deps engine.Deps, root, id string, raw []byte, size string, effort int) {
	var detail slicercli.Detail
	if err := json.Unmarshal(raw, &detail); err != nil {
		fmt.Fprintf(os.Stderr, "spec draft: estimate of %s not set: %v\n", id, err)
		return
	}
	if detail.Fields.Size != "" {
		size = ""
	}
	if detail.Fields.Effort != 0 {
		effort = 0
	}
	if size == "" && effort == 0 {
		return
	}
	if detail.Fields.Size == "" && detail.Slice != nil && detail.Slice.Size != "" {
		size = detail.Slice.Size
	}
	if err := deps.Slicer.SetEstimate(ctx, runrec.Writer{}, root, id, size, effort); err != nil {
		fmt.Fprintf(os.Stderr, "spec draft: estimate of %s not set: %v\n", id, err)
	}
}
