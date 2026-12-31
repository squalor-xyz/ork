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

	"github.com/squalor-xyz/ork/internal/adjcli"
	"github.com/squalor-xyz/ork/internal/engine"
	"github.com/squalor-xyz/ork/internal/handoff"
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
// spec check: it runs on the spec draft row (S2229, adj 1484; narrows
// roles.spec-draft-row), outside any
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
	// answers are the owner's answers recorded for this draft, so a redraft gets
	// them with its new ones (S2227, adj 1490).
	answers []engine.FiledAnswer
}

// draftFile is the file that keeps an item's draft while it waits for an owner
// answer, in the draft folder of the item's spec directory (S2227, adj 1490,
// *proposed*).
func (d *Daemon) draftFile(project, item string) string {
	return filepath.Join(d.specDir(project, item), "draft", "draft.json")
}

// savedDraft is the file form of a specDraftEntry (S2227, adj 1490, *proposed*).
type savedDraft struct {
	Fingerprint string                 `json:"fingerprint"`
	OwnerNeeded string                 `json:"owner_needed"`
	Sections    []SpecDraftSectionView `json:"sections"`
	Applied     map[string]bool        `json:"applied,omitempty"`
	Size        string                 `json:"size,omitempty"`
	Effort      int                    `json:"effort,omitempty"`
	Answers     []engine.FiledAnswer   `json:"answers,omitempty"`
}

// putDraft remembers the draft of key in memory (S2227).
func (d *Daemon) putDraft(key string, e specDraftEntry) {
	d.runs.mu.Lock()
	defer d.runs.mu.Unlock()
	if d.runs.drafts == nil {
		d.runs.drafts = map[string]specDraftEntry{}
	}
	d.runs.drafts[key] = e
}

// persistDraft keeps the draft of an item in its draft file while the draft has an
// open question, so a daemon restart keeps it. A draft with no open question has no
// file (S2227, adj 1490, *proposed*). A failed write is written to stderr; the draft
// stays in memory.
func (d *Daemon) persistDraft(project, item string, e specDraftEntry) {
	if strings.TrimSpace(e.ownerNeeded) == "" {
		d.forgetDraft(project, item)
		return
	}
	path := d.draftFile(project, item)
	b, err := json.Marshal(savedDraft{Fingerprint: e.fingerprint, OwnerNeeded: e.ownerNeeded, Sections: e.sections, Applied: e.applied, Size: e.size, Effort: e.effort, Answers: e.answers})
	if err == nil {
		err = ipc.MkdirPrivate(filepath.Dir(path))
	}
	if err == nil {
		err = handoff.WriteFile(path, append(b, '\n'))
	}
	if err != nil {
		fmt.Fprintf(os.Stderr, "spec draft: save the draft of %s: %v\n", item, err)
	}
}

// forgetDraft removes the draft file of an item, if it has one (S2227).
func (d *Daemon) forgetDraft(project, item string) {
	if err := os.Remove(d.draftFile(project, item)); err != nil && !errors.Is(err, os.ErrNotExist) {
		fmt.Fprintf(os.Stderr, "spec draft: forget the draft of %s: %v\n", item, err)
	}
}

// loadDraft returns the item's remembered draft: the entry in memory, or else the
// draft file, which a restart leaves (S2227). A file that cannot be read is reported
// and gives no draft.
func (d *Daemon) loadDraft(project, item string) (specDraftEntry, bool) {
	d.runs.mu.Lock()
	e, ok := d.runs.drafts[specKey(project, item)]
	d.runs.mu.Unlock()
	if ok {
		return e, true
	}
	b, err := os.ReadFile(d.draftFile(project, item))
	if errors.Is(err, os.ErrNotExist) {
		return specDraftEntry{}, false
	}
	var s savedDraft
	if err == nil {
		err = json.Unmarshal(b, &s)
	}
	if err != nil {
		fmt.Fprintf(os.Stderr, "spec draft: read the draft of %s: %v\n", item, err)
		return specDraftEntry{}, false
	}
	if s.Applied == nil {
		s.Applied = map[string]bool{}
	}
	return specDraftEntry{fingerprint: s.Fingerprint, ownerNeeded: s.OwnerNeeded, sections: s.Sections, applied: s.Applied, size: s.Size, effort: s.Effort, answers: s.Answers}, true
}

// markProblems is the problem of each mark in text: the question it cites has no
// answer yet, or the draft has no such question. A problem of this kind names the
// question, and goes away when the mark is cited (S2227, adj 1490, *proposed*).
func markProblems(text string, questions []engine.SpecQuestion) []string {
	var out []string
	for _, n := range engine.DraftMarks(text) {
		if n < 1 || n > len(questions) {
			out = append(out, fmt.Sprintf("cites owner question #%d, which Owner needed does not hold", n))
			continue
		}
		title := ""
		if q := questions[n-1]; q.Ask != nil {
			title = q.Ask.Title
		}
		out = append(out, fmt.Sprintf("cites owner question #%d (%s), which the owner has not answered", n, title))
	}
	return out
}

// isMarkProblem reports whether a problem message is one markProblems wrote.
func isMarkProblem(msg string) bool {
	return strings.HasPrefix(msg, "cites owner question #")
}

// citeEntry returns the draft e with the questions in answered taken out and their
// marks cited (S2227, adj 1490, *proposed*). answered maps each answered question's
// number, from 1, to its adj record, or to 0 when there is none. The questions still
// open keep their text, take the numbers they have now, and their marks follow them.
// Each section's problems are its own, with the marks that are still open. A section
// the owner already applied is written: it is unchanged, its applied text is its
// current text, and no approval offers it again (S2227).
func citeEntry(item string, e specDraftEntry, answered map[int]int) (specDraftEntry, error) {
	questions, err := engine.ParseOwnerQuestions(e.ownerNeeded)
	if err != nil {
		return e, err
	}
	drop := map[int]bool{}
	renumber := map[int]int{}
	for i := range questions {
		n := i + 1
		if _, ok := answered[n]; ok {
			drop[n] = true
		} else {
			renumber[n] = len(renumber) + 1
		}
	}
	ne := e
	ne.ownerNeeded = engine.DropOwnerQuestions(e.ownerNeeded, drop)
	remaining, _ := engine.ParseOwnerQuestions(ne.ownerNeeded)
	ne.sections = nil
	for _, s := range e.sections {
		if e.applied[s.Name] {
			ne.sections = append(ne.sections, SpecDraftSectionView{Name: s.Name, Current: s.Text, Unchanged: true})
			continue
		}
		v := s
		v.Problems = nil
		for _, msg := range s.Problems {
			if !isMarkProblem(msg) {
				v.Problems = append(v.Problems, msg)
			}
		}
		if !s.Unchanged {
			v.Text = engine.CiteDraftMarks(s.Text, answered, renumber)
			v.Command = matrixCommand(slicercli.EditReplaceArgs(item, s.Name, v.Text))
			v.Problems = append(v.Problems, markProblems(v.Text, remaining)...)
		}
		ne.sections = append(ne.sections, v)
	}
	return ne, nil
}

// sameText reports whether two texts are the same, whitespace aside.
func sameText(a, b string) bool {
	return strings.Join(strings.Fields(a), " ") == strings.Join(strings.Fields(b), " ")
}

// answersRecommended reports whether the answers of one call take the recommended
// option of each question they answer, on the spec the draft was made against, and
// whether each keyed question that adj already decided holds the answer the owner
// gave (S2227, adj 1490, *proposed*). Then the draft cites the records and no draft
// runs. A record that cannot be read is not the answer, so the draft runs again.
func (d *Daemon) answersRecommended(ctx context.Context, deps engine.Deps, proj registry.Project, item string, earlier specDraftEntry, asked []engine.SpecQuestion, filed []engine.FiledAnswer) (bool, error) {
	if len(asked) == 0 || len(filed) != len(asked) {
		return false, nil
	}
	for i, q := range asked {
		if !engine.IsRecommendedAnswer(q, filed[i].Answer) {
			return false, nil
		}
	}
	raw, err := deps.Slicer.ShowRaw(ctx, proj.Path, item)
	if err != nil {
		return false, err
	}
	fp, err := engine.SpecFingerprint(raw)
	if err != nil {
		return false, err
	}
	if fp != earlier.fingerprint {
		return false, nil
	}
	for _, f := range filed {
		if !f.Already {
			continue
		}
		rec, err := deps.Adj.Show(ctx, proj.Path, f.ID)
		if err != nil {
			fmt.Fprintf(os.Stderr, "spec draft: adj %d of %s not read; the draft runs again: %v\n", f.ID, item, err)
			return false, nil
		}
		if !sameText(rec.Decision, f.Answer) {
			return false, nil
		}
	}
	return true, nil
}

// citeRecommendedDraft is the spec-ahead answer to a decided draft question (S2227,
// adj 1490, *proposed*). When the saved draft is the one the record decided, its
// marks cite the record and no draft runs, and it reports true. It changes nothing,
// and reports false, unless the spec still has the draft's fingerprint, the record's
// context is the draft's Owner needed text and the record's decision takes every
// recommended option.
func (d *Daemon) citeRecommendedDraft(ctx context.Context, deps engine.Deps, proj registry.Project, item string, rec *adjcli.Record) (*SpecDraftResult, bool, error) {
	d.runs.specMu.Lock()
	defer d.runs.specMu.Unlock()
	e, ok := d.loadDraft(proj.Name, item)
	if !ok {
		return nil, false, nil
	}
	questions, err := engine.ParseOwnerQuestions(e.ownerNeeded)
	if err != nil || !sameText(rec.Context, e.ownerNeeded) || !engine.RecommendedDecision(rec.Decision, questions) {
		return nil, false, nil
	}
	raw, err := deps.Slicer.ShowRaw(ctx, proj.Path, item)
	if err != nil {
		return nil, false, err
	}
	fp, err := engine.SpecFingerprint(raw)
	if err != nil {
		return nil, false, err
	}
	if fp != e.fingerprint {
		return nil, false, nil
	}
	cited := map[int]int{}
	for i := range questions {
		cited[i+1] = rec.ID
	}
	ne, err := citeEntry(item, e, cited)
	if err != nil {
		return nil, false, err
	}
	d.putDraft(specKey(proj.Name, item), ne)
	d.persistDraft(proj.Name, item, ne)
	return &SpecDraftResult{Item: item, Sections: ne.sections, OwnerNeeded: ne.ownerNeeded, fingerprint: ne.fingerprint}, true, nil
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
func matchDraftAnswers(item, ownerNeeded string, raw []string) ([]engine.SpecQuestion, []int, []string, error) {
	questions, err := engine.ParseOwnerQuestions(ownerNeeded)
	if err != nil {
		return nil, nil, nil, refused("the draft of %s has no open questions to answer", item)
	}
	index := map[string]int{}
	for i, q := range questions {
		address := q.Key
		if address == "" {
			address = fmt.Sprintf("#%d", i+1)
		}
		if _, dup := index[address]; dup {
			return nil, nil, nil, refused("the draft of %s has two questions with the key %s", item, address)
		}
		index[address] = i
	}
	resolved := map[int]string{}
	for _, a := range raw {
		key, value, ok := strings.Cut(a, "=")
		if !ok {
			return nil, nil, nil, refused("answer %q needs KEY=value", a)
		}
		i, ok := index[key]
		if !ok {
			var accepted []string
			for qi, q := range questions {
				address := q.Key
				if address == "" {
					address = fmt.Sprintf("#%d", qi+1)
				}
				accepted = append(accepted, address)
			}
			return nil, nil, nil, refused("no open question of %s matches %s; accepted keys: %s", item, key, strings.Join(accepted, ", "))
		}
		if _, dup := resolved[i]; dup {
			return nil, nil, nil, refused("duplicate answer for %s", key)
		}
		text, err := engine.ResolveSpecAnswer(questions[i], value)
		var outOfRange *engine.AnswerRangeError
		switch {
		case errors.Is(err, engine.ErrEmptyAnswer):
			return nil, nil, nil, refused("empty answer for %s", key)
		case errors.As(err, &outOfRange):
			return nil, nil, nil, refused("answer for %s must be 1-%d or text", key, outOfRange.Max)
		case err != nil:
			return nil, nil, nil, refused("answer for %s: %v", key, err)
		}
		resolved[i] = text
	}
	// nums are the questions' numbers in the draft, from 1 (S2227).
	var asked []engine.SpecQuestion
	var nums []int
	var answers []string
	for i, q := range questions {
		if text, ok := resolved[i]; ok {
			asked = append(asked, q)
			nums = append(nums, i+1)
			answers = append(answers, text)
		}
	}
	return asked, nums, answers, nil
}

// specDraft runs one read-only pass of the spec-draft role over the item and
// remembers the proposal. It writes nothing to the item. A draft that fails
// leaves no proposal, and a new draft replaces an old one. Drafts, spec checks
// and approvals run one at a time, so no edit lands under a running role.
//
// With Answers (S730, adj 759, draft.answer-fold, *proposed*) it first files
// each answer to a question of the remembered draft in adj. When every answer
// takes the recommended option, the draft still matches and adj holds no other
// decision for a key, the sections cite the records and no draft runs (S2227).
// Otherwise it drafts again with the answers in the role's brief, so the new
// sections follow them. A redraft that fails leaves the earlier draft in place,
// so the same call can be repeated: a key already filed is then reported as
// already decided.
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
	earlier, hadEarlier := d.loadDraft(proj.Name, p.Item)
	var asked []engine.SpecQuestion
	var nums []int
	var answered []string
	if len(p.Answers) > 0 {
		if !hadEarlier {
			return nil, refused("%s has no spec draft to answer; draft it first", p.Item)
		}
		if asked, nums, answered, err = matchDraftAnswers(p.Item, earlier.ownerNeeded, p.Answers); err != nil {
			return nil, err
		}
	}
	d.runs.mu.Lock()
	delete(d.runs.drafts, key)
	d.runs.mu.Unlock()
	remembered := false
	defer func() {
		if remembered {
			return
		}
		if len(p.Answers) == 0 {
			// A new draft that fails leaves no saved draft (S2227).
			d.forgetDraft(proj.Name, p.Item)
			return
		}
		// A failure after this point puts the earlier draft back; its saved file was not changed (S2227).
		d.putDraft(key, earlier)
	}()
	deps := d.runDeps(proj)
	chain, err := d.draftChain(ctx, deps, proj, p.Item)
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
	// remember keeps a draft as the item's remembered draft, with its saved file, and
	// returns the result the call gives (S2227).
	remember := func(e specDraftEntry, notices []string) *SpecDraftResult {
		// An answered draft that asks nothing more releases the autopilot's remembered
		// question for the item (S1986). A failed write is reported, not returned.
		if len(p.Answers) > 0 && strings.TrimSpace(e.ownerNeeded) == "" {
			if err := d.setAsked(redraftKey{proj.Name, p.Item}, ""); err != nil {
				fmt.Fprintf(os.Stderr, "spec draft: release the question of %s: %v\n", p.Item, err)
			}
		}
		d.putDraft(key, e)
		d.persistDraft(proj.Name, p.Item, e)
		remembered = true
		return &SpecDraftResult{Item: p.Item, Sections: e.sections, OwnerNeeded: e.ownerNeeded, Notices: notices, fingerprint: e.fingerprint}
	}
	// Answers that all take the recommended options, on the spec the draft was made
	// against, cite their records and run no draft (S2227, adj 1490).
	if len(p.Answers) > 0 {
		cited, err := d.answersRecommended(ctx, deps, proj, p.Item, earlier, asked, filed)
		if err != nil {
			return nil, err
		}
		if cited {
			answeredNums := map[int]int{}
			for i, f := range filed {
				answeredNums[nums[i]] = f.ID
			}
			entry, err := citeEntry(p.Item, earlier, answeredNums)
			if err != nil {
				return nil, err
			}
			entry.answers = slices.Concat(earlier.answers, filed)
			// A section the owner applied earlier stays applied, and the notice says so (S2227).
			for _, s := range earlier.sections {
				if earlier.applied[s.Name] {
					notices = append(notices, "already applied: "+s.Name)
				}
			}
			return remember(entry, notices), nil
		}
	}
	// A redraft gets the answers recorded for this draft, with the new ones (S2227).
	var prior []engine.FiledAnswer
	if len(p.Answers) > 0 {
		prior = earlier.answers
	}
	answersSoFar := slices.Concat(prior, filed)
	res, err := engine.RunSpecDraft(ctx, deps, engine.SpecDraftConfig{Project: proj, Item: p.Item, Lineup: chain, Dir: filepath.Join(d.specDir(proj.Name, p.Item), "draft"), Answers: answersSoFar, Decided: p.decided})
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
	questions, _ := engine.ParseOwnerQuestions(res.Draft.OwnerNeeded)
	var views []SpecDraftSectionView
	for _, s := range res.Draft.Sections {
		v := SpecDraftSectionView{Name: s.Name, Current: current[strings.ToLower(s.Name)], Unchanged: s.Unchanged, Problems: problems[s.Name], Advisories: advisories[s.Name], CurrentProblems: currentProblems[s.Name]}
		if !s.Unchanged {
			v.Text = s.Text
			v.Command = matrixCommand(slicercli.EditReplaceArgs(p.Item, s.Name, s.Text))
			// A mark cites an open question, so its section waits for the owner (S2227).
			v.Problems = append(v.Problems, markProblems(s.Text, questions)...)
		}
		views = append(views, v)
	}
	entry := specDraftEntry{fingerprint: res.Fingerprint, ownerNeeded: res.Draft.OwnerNeeded, sections: views, applied: map[string]bool{}, size: res.Draft.Size, effort: res.Draft.Effort, answers: answersSoFar}
	return remember(entry, notices), nil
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
	closed := d.runs.closed
	d.runs.mu.Unlock()
	if closed {
		return nil, errors.New("run manager is closed")
	}
	e, ok := d.loadDraft(proj.Name, p.Item)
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
		case e.applied[v.Name]:
			return nil, refused("%s of %s is already applied", v.Name, p.Item)
		case v.Unchanged:
			return nil, refused("the draft leaves %s of %s unchanged; there is nothing to apply", v.Name, p.Item)
		case len(v.Problems) > 0:
			return nil, refused("%s of %s has a problem and cannot be applied: %s", v.Name, p.Item, strings.Join(v.Problems, "; "))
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
		d.forgetDraft(proj.Name, p.Item)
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
	d.putDraft(key, e)
	d.persistDraft(proj.Name, p.Item, e)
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
		d.forgetDraft(proj.Name, item)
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
	d.putDraft(key, e)
	d.persistDraft(proj.Name, item, e)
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
