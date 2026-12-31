// SPDX-License-Identifier: GPL-3.0-or-later

package daemon

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"

	"github.com/squalor-xyz/ork/internal/adjcli"
	"github.com/squalor-xyz/ork/internal/engine"
	"github.com/squalor-xyz/ork/internal/handoff"
	"github.com/squalor-xyz/ork/internal/ipc"
	"github.com/squalor-xyz/ork/internal/registry"
	"github.com/squalor-xyz/ork/internal/runrec"
	"github.com/squalor-xyz/ork/internal/slicercli"
)

// SpecAheadNote is the slicer note on each slice that spec-ahead applied a
// draft to (S863, adj 857, adj 1021): the review list. The owner reads it in
// slicer show ID and in the notes field of slicer list --json (--all adds done
// slices); slicer find does not search notes. *Proposed:* the text.
const SpecAheadNote = "spec-ahead (S863, adj 857): ork drafted and applied this spec; not reviewed by the owner"

// recordSpecAhead runs when spec-ahead's apply has written a section of the
// item's draft, also when a later section then fails. It runs under specMu
// (S2057). It writes SpecAheadNote, then, when wake_commit is on,
// commits the item's tracking files on main, so the landing finds no uncommitted
// file of the draft (adj 1296). It checks the branch first and renders, because
// slicer renders lazily. A failure is written to stderr and stops nothing: a later
// wake step or the owner commits the files.
func (d *Daemon) recordSpecAhead(ctx context.Context, deps engine.Deps, proj registry.Project, id string) {
	if err := deps.Slicer.Note(ctx, runrec.Writer{}, proj.Path, id, SpecAheadNote); err != nil {
		fmt.Fprintf(os.Stderr, "autopilot: spec-ahead note on %s failed: %v\n", id, err)
	}
	d.commitSpecAhead(ctx, deps, proj, id)
}

// commitSpecAhead commits the item's tracking files on main when wake_commit
// is on, keeping the branch check, render and commit of recordSpecAhead. A
// failure is written to stderr and stops nothing.
func (d *Daemon) commitSpecAhead(ctx context.Context, deps engine.Deps, proj registry.Project, id string) {
	if !proj.WakeCommit {
		return
	}
	if msg, bad := wakeBranch(ctx, deps, proj); bad {
		fmt.Fprintf(os.Stderr, "autopilot: spec-ahead commit of %s skipped: %s\n", id, msg)
		return
	}
	if err := deps.Slicer.Render(ctx, runrec.Writer{}, proj.Path); err != nil {
		fmt.Fprintf(os.Stderr, "autopilot: spec-ahead commit of %s skipped: slicer render: %v\n", id, err)
		return
	}
	subject := "Tracking edits on main after spec-ahead of " + id
	if err := engine.CommitItemTracking(context.WithoutCancel(ctx), deps, proj.Path, id, subject); err != nil {
		fmt.Fprintf(os.Stderr, "autopilot: spec-ahead commit of %s failed: %v\n", id, err)
	}
}

// SpecAheadPick counts the ready slices of a plan-parallel plan and picks the
// slices to draft (S863, adj 972). *Proposed (S1457):* a ready slice is one the
// plan places in a wave, counted once per id; an unplaced slice is not, because
// no wave can start it. The picks are the first batch items in list order that
// are open, have no claim, and are neither held nor blocked, and that either
// have a slice file and are listed as unspecified, or are unplaced with reason
// no_files (which needs no slice file).
func SpecAheadPick(plan *slicercli.ParallelPlan, items []slicercli.Item, batch int) (ready int, pick []string) {
	seen := map[string]bool{}
	count := func(id string) {
		if !seen[id] {
			seen[id] = true
			ready++
		}
	}
	for _, wave := range plan.Waves {
		for _, item := range wave.Items {
			count(item.ID)
		}
	}
	unspecified, skip, noFiles := map[string]bool{}, map[string]bool{}, map[string]bool{}
	for _, item := range plan.Unplaced {
		if item.Reason == "no_files" {
			noFiles[item.ID] = true
		}
	}
	for _, item := range plan.Unspecified {
		unspecified[item.ID] = true
	}
	for _, item := range plan.Held {
		skip[item.ID] = true
	}
	for _, item := range plan.Blocked {
		skip[item.ID] = true
	}
	for _, item := range items {
		if len(pick) == batch {
			break
		}
		if item.Status == "open" && item.Claim == nil && !skip[item.ID] && (noFiles[item.ID] || (item.HasSlice && unspecified[item.ID])) {
			pick = append(pick, item.ID)
		}
	}
	return ready, pick
}

// specAheadKey is the adj key of the question a draft files for an item. The
// first is autopilot.ID-draft, and N of 2 or more is autopilot.ID-draft-N (adj
// 1235).
func specAheadKey(item string, n int) string {
	key := "autopilot." + strings.ToLower(item) + "-draft"
	if n >= 2 {
		key = fmt.Sprintf("%s-%d", key, n)
	}
	return key
}

// draftQuestion is one adj record of an item's draft questions.
type draftQuestion struct {
	key   string
	state string
	id    int
}

// draftQuestions checks the keys of an item's draft questions in order, until one
// is not found (adj 1235). It returns the records found, and the first key not
// found, which is where a new question is filed.
func draftQuestions(ctx context.Context, deps engine.Deps, proj registry.Project, w runrec.Writer, item string) ([]draftQuestion, string, error) {
	var found []draftQuestion
	for n := 1; ; n++ {
		key := specAheadKey(item, n)
		state, id, err := deps.Adj.Check(ctx, w, proj.Path, key)
		if err != nil {
			return nil, "", err
		}
		if state == "not found" {
			return found, key, nil
		}
		found = append(found, draftQuestion{key, state, id})
	}
}

// autoRedraftedFile is the file that keeps, per project and item, the adj number
// of the decided draft question the autopilot last redrafted the item from, in
// the daemon's state directory (S1954, adj 1229).
const autoRedraftedFile = "auto-redrafted.json"

// redraftKey names one item of one project in autoRedraftedFile.
type redraftKey struct{ project, item string }

// redraftEntry is one entry of autoRedraftedFile.
type redraftEntry struct {
	Project string `json:"project"`
	Item    string `json:"item"`
	Adj     int    `json:"adj"`
}

// loadAutoRedrafted reads the redrafted-question file. A missing file is an empty
// set; a file that cannot be read is reported and also gives an empty set.
func loadAutoRedrafted(dir string) map[redraftKey]int {
	out := map[redraftKey]int{}
	if dir == "" {
		return out
	}
	b, err := os.ReadFile(filepath.Join(dir, autoRedraftedFile))
	if errors.Is(err, os.ErrNotExist) {
		return out
	}
	var entries []redraftEntry
	if err == nil {
		err = json.Unmarshal(b, &entries)
	}
	if err != nil {
		fmt.Fprintf(os.Stderr, "autopilot redrafted questions: %v\n", err)
		return out
	}
	for _, e := range entries {
		out[redraftKey{e.Project, e.Item}] = e.Adj
	}
	return out
}

// redraftedFrom returns the adj number of the decided question the autopilot last
// redrafted the item from, or 0 for none.
func (d *Daemon) redraftedFrom(k redraftKey) int {
	d.auto.mu.Lock()
	defer d.auto.mu.Unlock()
	return d.auto.redrafted[k]
}

// setRedrafted records that the autopilot redrafts the item from adj record n, and
// writes the file as autoRetriedAdd writes its own. With n 0 it forgets the item.
// When the file cannot be written nothing is recorded and the error is returned,
// so no redraft goes ahead unrecorded.
func (d *Daemon) setRedrafted(k redraftKey, n int) error {
	d.auto.mu.Lock()
	defer d.auto.mu.Unlock()
	next := maps.Clone(d.auto.redrafted)
	if next == nil {
		next = map[redraftKey]int{}
	}
	if n == 0 {
		delete(next, k)
	} else {
		next[k] = n
	}
	if dir := d.cfg.Paths.Dir; dir != "" {
		if err := ipc.MkdirPrivate(dir); err != nil {
			return err
		}
		entries := make([]redraftEntry, 0, len(next))
		for key, adj := range next {
			entries = append(entries, redraftEntry{Project: key.project, Item: key.item, Adj: adj})
		}
		slices.SortFunc(entries, func(a, b redraftEntry) int {
			return cmp.Or(strings.Compare(a.Project, b.Project), strings.Compare(a.Item, b.Item))
		})
		b, err := json.Marshal(entries)
		if err != nil {
			return err
		}
		if err := handoff.WriteFile(filepath.Join(dir, autoRedraftedFile), append(b, '\n')); err != nil {
			return fmt.Errorf("record the redraft of %s: %w", k.item, err)
		}
	}
	d.auto.redrafted = next
	return nil
}

// autoAskedFile is the file that keeps, per project and item, the spec fingerprint
// of the draft whose owner question the autopilot could not file, in the daemon's
// state directory (S1986, *proposed*). The item is skipped while its spec has that
// fingerprint.
const autoAskedFile = "auto-asked.json"

// askedEntry is one entry of autoAskedFile.
type askedEntry struct {
	Project string `json:"project"`
	Item    string `json:"item"`
	Spec    string `json:"spec"`
}

// loadAutoAsked reads the unfiled-question file. A missing file is an empty set; a
// file that cannot be read is reported and also gives an empty set.
func loadAutoAsked(dir string) map[redraftKey]string {
	out := map[redraftKey]string{}
	if dir == "" {
		return out
	}
	b, err := os.ReadFile(filepath.Join(dir, autoAskedFile))
	if errors.Is(err, os.ErrNotExist) {
		return out
	}
	var entries []askedEntry
	if err == nil {
		err = json.Unmarshal(b, &entries)
	}
	if err != nil {
		fmt.Fprintf(os.Stderr, "autopilot unfiled questions: %v\n", err)
		return out
	}
	for _, e := range entries {
		out[redraftKey{e.Project, e.Item}] = e.Spec
	}
	return out
}

// askedFrom returns the spec fingerprint of the draft whose question the autopilot
// could not file for the item, and whether it has one.
func (d *Daemon) askedFrom(k redraftKey) (string, bool) {
	d.auto.mu.Lock()
	defer d.auto.mu.Unlock()
	spec, ok := d.auto.asked[k]
	return spec, ok
}

// setAsked records the spec fingerprint of the draft whose question the autopilot
// could not file, and writes the file as setRedrafted writes its own. With spec ""
// it forgets the item, and writes nothing when there is nothing to forget. When the
// file cannot be written nothing is recorded and the error is returned.
func (d *Daemon) setAsked(k redraftKey, spec string) error {
	d.auto.mu.Lock()
	defer d.auto.mu.Unlock()
	cur, had := d.auto.asked[k]
	if (had && cur == spec) || (!had && spec == "") {
		return nil
	}
	next := maps.Clone(d.auto.asked)
	if next == nil {
		next = map[redraftKey]string{}
	}
	if spec == "" {
		delete(next, k)
	} else {
		next[k] = spec
	}
	if dir := d.cfg.Paths.Dir; dir != "" {
		if err := ipc.MkdirPrivate(dir); err != nil {
			return err
		}
		entries := make([]askedEntry, 0, len(next))
		for key, s := range next {
			entries = append(entries, askedEntry{Project: key.project, Item: key.item, Spec: s})
		}
		slices.SortFunc(entries, func(a, b askedEntry) int {
			return cmp.Or(strings.Compare(a.Project, b.Project), strings.Compare(a.Item, b.Item))
		})
		b, err := json.Marshal(entries)
		if err != nil {
			return err
		}
		if err := handoff.WriteFile(filepath.Join(dir, autoAskedFile), append(b, '\n')); err != nil {
			return fmt.Errorf("record the question of %s: %w", k.item, err)
		}
	}
	d.auto.asked = next
	return nil
}

// promoteRow gives a no_files row a slice file from its notes, so a draft has
// a spec to write into (S2182). The caller holds specMu. The promote.md file
// is kept in the item's spec directory.
func (d *Daemon) promoteRow(ctx context.Context, deps engine.Deps, proj registry.Project, id string) error {
	detail, err := deps.Slicer.Show(ctx, proj.Path, id)
	if err != nil {
		return err
	}
	why := strings.Join(detail.Notes, "\n\n")
	if len(detail.Notes) == 0 {
		why = detail.Title
	}
	lines := strings.Split(strings.NewReplacer("\r\n", "\n", "\r", "\n").Replace(why), "\n")
	for i, line := range lines {
		if strings.HasPrefix(line, "#") {
			lines[i] = " " + line
		}
	}
	dir := d.specDir(proj.Name, id)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	path := filepath.Join(dir, "promote.md")
	if err := os.WriteFile(path, []byte(fmt.Sprintf("## %s\n\n### Why\n\n%s\n", detail.Title, strings.Join(lines, "\n"))), 0o644); err != nil {
		return err
	}
	return deps.Slicer.Promote(ctx, runrec.Writer{}, proj.Path, id, path)
}

// specAhead is the spec-ahead step of an autopilot pass (S1619, *proposed*; adj
// 1083, adj 857, adj 972). When the project has fewer than buffer ready slices,
// it drafts, applies and spec-checks the next batch unspecced slices as ork wave
// spec-ahead does. It applies every section of a draft that has no problem and
// is not unchanged. The apply writes SpecAheadNote on the slice and, when
// wake_commit is on, commits the slice's tracking files on main (S2057), and the
// step then runs the spec check for it. A draft the owner approves is not
// committed. A draft with an Owner needed question is not
// applied: when the project has adj and file_answers is on, the question is
// filed in adj under the first autopilot.ID-draft key that is not found, and the
// slice is skipped (adj 1235). With no adj, or with file_answers off, nothing is
// filed, so the draft's spec fingerprint is kept in auto-asked.json and the slice
// is skipped with "draft question unanswered" until its spec changes or an answer
// leads to a draft with no question (S1986). Before a draft, the pass reads the
// item's draft questions in order. A latest question that is open or closed skips the slice
// with no new draft, "draft question STATE; adj N" (adj 1233). A latest question
// that is decided is redrafted from once (adj 1229, adj 1234), or applied from the
// saved draft with its record cited when that record takes the recommended options
// and the draft still matches (S2227): each decided
// question goes into the role's brief as adj holds it, and the redraft is
// recorded in auto-redrafted.json before it starts, so a later pass skips the
// slice with "redrafted once from adj N" until a newer question is decided. The
// redraft goes through the same apply, note and spec check as a first draft. A
// daemon error stops the step and is returned with what was done before it. A
// draft or check holds one global_cap slot while it runs; when the cap is full
// the step stops without an error and the tick is skipped (S1780), and a redraft
// that the cap or a move of main stopped does not count.
func (d *Daemon) specAhead(ctx context.Context, proj registry.Project, buffer, batch int) (drafted []string, skipped []AutoSkip, err error) {
	picks, err := d.specAheadPicks(ctx, proj, buffer)
	if err != nil {
		return nil, nil, err
	}
	if picks == nil {
		return nil, nil, nil
	}
	used := 0
	for _, item := range picks {
		oneDrafted, skip, full, ran, err := d.specAheadOne(ctx, proj, item)
		if oneDrafted {
			drafted = append(drafted, item.ID)
		}
		if err != nil {
			return drafted, skipped, err
		}
		if skip != nil {
			skipped = append(skipped, *skip)
		}
		if full {
			return drafted, skipped, nil
		}
		if ran {
			used++
			if used >= batch {
				break
			}
		}
	}
	return drafted, skipped, nil
}

// specAheadPicks returns every draftable slice in list order, not only the
// first batch of them: a pick skipped before any draft runs does not use up a
// place in the batch, so the caller counts drafted and draft-run slices
// itself.
func (d *Daemon) specAheadPicks(ctx context.Context, proj registry.Project, buffer int) ([]slicercli.Item, error) {
	deps := d.runDeps(proj)
	plan, err := deps.Slicer.PlanParallel(ctx, proj.Path)
	if err != nil {
		return nil, err
	}
	items, err := deps.Slicer.List(ctx, proj.Path)
	if err != nil {
		return nil, err
	}
	ready, pick := SpecAheadPick(plan, items, len(items))
	if ready >= buffer || len(pick) == 0 {
		return nil, nil
	}
	byID := map[string]slicercli.Item{}
	for _, item := range items {
		byID[item.ID] = item
	}
	out := make([]slicercli.Item, 0, len(pick))
	for _, id := range pick {
		out = append(out, byID[id])
	}
	return out, nil
}

// specAheadResult is one project's outcome of a shared spec-ahead pass.
type specAheadResult struct {
	drafted []string
	skipped []AutoSkip
	err     error
}

// specAheadShare drafts picks round-robin over several projects (S2184): each
// project takes its first pick in turn, starting after the project named
// after, and a skip before any draft runs uses up neither a turn nor a place
// in the batch, while a draft role that ran uses up both, even when it ended
// in a question (adj 1407). A project stops once it has drafted or run a
// draft role for batch slices. It returns the last project that
// drafted, or after when none did.
func (d *Daemon) specAheadShare(ctx context.Context, projects []registry.Project, after string, batch int) (results map[string]specAheadResult, last string) {
	results = map[string]specAheadResult{}
	picks := make([][]slicercli.Item, len(projects))
	for i, proj := range projects {
		p, err := d.specAheadPicks(ctx, proj, proj.SpecAheadBufferOr())
		picks[i] = p
		if err != nil {
			results[proj.Name] = specAheadResult{err: err}
		}
	}
	next := make([]int, len(projects))
	used := make([]int, len(projects))
	start := 0
	for i, proj := range projects {
		if proj.Name == after {
			start = (i + 1) % len(projects)
			break
		}
	}
	last = after
	for {
		any := false
		for k := range len(projects) {
			i := (start + k) % len(projects)
			if next[i] >= len(picks[i]) || used[i] >= batch {
				continue
			}
			any = true
			for next[i] < len(picks[i]) && used[i] < batch {
				drafted, skip, full, ran, err := d.specAheadOne(ctx, projects[i], picks[i][next[i]])
				next[i]++
				if drafted {
					r := results[projects[i].Name]
					r.drafted = append(r.drafted, picks[i][next[i]-1].ID)
					results[projects[i].Name] = r
					last = projects[i].Name
				}
				if err != nil {
					r := results[projects[i].Name]
					r.err = err
					results[projects[i].Name] = r
					next[i] = len(picks[i])
					break
				}
				if full {
					return results, last
				}
				if drafted || ran {
					used[i]++
					if skip != nil {
						r := results[projects[i].Name]
						r.skipped = append(r.skipped, *skip)
						results[projects[i].Name] = r
					}
					break
				}
				if skip != nil {
					r := results[projects[i].Name]
					r.skipped = append(r.skipped, *skip)
					results[projects[i].Name] = r
					continue
				}
				break
			}
		}
		if !any {
			return results, last
		}
	}
}

// specAheadOne drafts one item. It reports drafted, the skip when the item
// was skipped, full when the global cap stopped the draft, and ran when a
// draft role ran or a saved draft was drafted from a decided record: a
// pre-draft skip reports ran false and does not use up a place in the batch.
func (d *Daemon) specAheadOne(ctx context.Context, proj registry.Project, item slicercli.Item) (drafted bool, skip *AutoSkip, full bool, ran bool, err error) {
	id := item.ID
	deps := d.runDeps(proj)
	f, err := d.loadRegistry()
	if err != nil {
		return false, nil, false, false, err
	}
	filing := proj.Adj && f.FileAnswersOn()
	w := runrec.Writer{Now: deps.Now, Sleep: deps.Sleep, Backoff: deps.Backoff}
	{
		key := specAheadKey(id, 1)
		redraft := redraftKey{proj.Name, id}
		var decided []engine.DecidedDraftQuestion
		// autoDecided says an earlier draft record of the slice was decided by ork (S2142; adj 1453).
		autoDecided := false
		from := 0 // the adj number a redraft starts from; 0 for a first draft
		// latestRec is the record of the latest draft question when it is decided
		// (S2227, adj 1490): the saved draft may be applied from it.
		var latestRec *adjcli.Record
		if filing {
			found, next, err := draftQuestions(ctx, deps, proj, w, id)
			if err != nil {
				return false, nil, false, false, err
			}
			key = next
			if n := len(found); n > 0 {
				latest := found[n-1]
				if latest.state != "decided" {
					s := AutoSkip{Item: id, Reason: fmt.Sprintf("draft question %s; adj %d", latest.state, latest.id)}
					return false, &s, false, false, nil
				}
				if d.redraftedFrom(redraft) == latest.id {
					s := AutoSkip{Item: id, Reason: fmt.Sprintf("redrafted once from adj %d; run ork spec draft %s", latest.id, id)}
					return false, &s, false, false, nil
				}
				for _, q := range found {
					if q.state != "decided" {
						continue
					}
					rec, err := deps.Adj.Show(ctx, proj.Path, q.id)
					if err != nil {
						return false, nil, false, false, err
					}
					decided = append(decided, engine.DecidedDraftQuestion{ID: q.id, Key: q.key, Context: rec.Context, Decision: rec.Decision})
					if rec.DecidedBy == engine.RoutineDecider {
						autoDecided = true
					}
					if q.id == latest.id {
						latestRec = rec
					}
				}
				if err := d.setRedrafted(redraft, latest.id); err != nil {
					return false, nil, false, false, err
				}
				from = latest.id
			}
		}
		if !filing {
			if spec, ok := d.askedFrom(redraft); ok {
				raw, err := deps.Slicer.ShowRaw(ctx, proj.Path, id)
				if err != nil {
					return false, nil, false, false, err
				}
				fp, err := engine.SpecFingerprint(raw)
				if err != nil {
					return false, nil, false, false, err
				}
				if fp == spec {
					s := AutoSkip{Item: id, Reason: fmt.Sprintf("draft question unanswered; run ork spec draft %s %s", proj.Name, id)}
					return false, &s, false, false, nil
				}
			}
		}
		if !item.HasSlice {
			// Reloaded: the caller may have set wake_commit after proj was
			// loaded, as the apply path reloads before its commit.
			fresh := proj
			for _, p := range f.Projects {
				if p.Name == proj.Name {
					fresh = p
				}
			}
			d.runs.specMu.Lock()
			if err := d.promoteRow(ctx, deps, proj, id); err != nil {
				d.runs.specMu.Unlock()
				return false, nil, false, false, err
			}
			d.commitSpecAhead(ctx, deps, fresh, id)
			d.runs.specMu.Unlock()
		}
		// A decided draft whose decision takes the recommended options is applied from
		// the saved draft, with its record cited, and no draft runs (S2227).
		var draft *SpecDraftResult
		cited := false
		if latestRec != nil {
			draft, cited, err = d.citeRecommendedDraft(ctx, deps, proj, id, latestRec)
			if err != nil {
				if rerr := d.setRedrafted(redraft, 0); rerr != nil {
					fmt.Fprintf(os.Stderr, "autopilot: redraft of %s not forgotten: %v\n", id, rerr)
				}
				return false, nil, false, false, err
			}
		}
		if !cited {
			draft, err = d.specDraft(ctx, SpecDraftParams{Project: proj.Name, Item: id, SpecAhead: true, decided: decided})
			if err != nil {
				if from != 0 && (capFull(err) || engine.IsSpecMainMoved(err)) {
					if err := d.setRedrafted(redraft, 0); err != nil {
						fmt.Fprintf(os.Stderr, "autopilot: redraft of %s not forgotten: %v\n", id, err)
					}
				}
				if capFull(err) {
					return false, nil, true, false, nil
				}
				return false, nil, false, false, err
			}
		}
		ran = true
		if !filing {
			// Without a record in adj the question is remembered by the draft's spec
			// fingerprint; a draft with no question forgets an earlier one (S1986).
			next := ""
			if strings.TrimSpace(draft.OwnerNeeded) != "" {
				next = draft.fingerprint
			}
			if err := d.setAsked(redraft, next); err != nil {
				return false, nil, false, true, err
			}
		}
		if strings.TrimSpace(draft.OwnerNeeded) != "" {
			s, filed := specAheadAsk(ctx, deps, proj, id, key, draft.OwnerNeeded, f)
			// One draft record per slice is decided by ork (S2142; adj 1453).
			if filed != 0 && proj.AutoAnswerRoutine && !autoDecided {
				s = decideDraftRoutine(ctx, deps, proj, id, filed, draft.OwnerNeeded, s)
			}
			return false, &s, false, true, nil
		}
		var sections []string
		for _, s := range draft.Sections {
			if !s.Unchanged && len(s.Problems) == 0 {
				sections = append(sections, s.Name)
			}
		}
		if len(sections) > 0 {
			// A section is written, even when the check fails after it.
			applied, err := d.specDraftApply(ctx, SpecDraftApplyParams{Project: proj.Name, Item: id, Sections: sections, specAhead: true})
			if err != nil {
				return false, nil, false, true, err
			}
			if len(applied.Applied) > 0 {
				drafted = true
			}
		}
		if _, err := d.specCheck(ctx, SpecCheckParams{Project: proj.Name, Items: []string{id}, SpecAhead: true}); err != nil {
			if capFull(err) {
				return drafted, nil, true, ran, nil
			}
			return drafted, nil, false, ran, err
		}
		return drafted, nil, false, ran, nil
	}
}

// takeSpecAheadSlot holds one global slot for a spec-ahead draft or check
// (S1780). It fails with CodeCapFull when the global cap is full. The caller
// calls release once, when the call ends.
func (d *Daemon) takeSpecAheadSlot() (release func(), err error) {
	f, err := d.loadRegistry()
	if err != nil {
		return nil, err
	}
	global := f.GlobalCap
	if global == 0 {
		global = defaultGlobalCap
	}
	d.runs.mu.Lock()
	defer d.runs.mu.Unlock()
	if total, _ := d.frontierSlotsLocked(""); total >= global {
		return nil, &ipc.Error{Code: CodeCapFull, Message: fmt.Sprintf("spec-ahead: global cap %d is full", global)}
	}
	d.runs.specAheadSlots++
	var once sync.Once
	return func() {
		once.Do(func() {
			d.runs.mu.Lock()
			d.runs.specAheadSlots--
			// The freed slot starts a queued run or a waiting resume, as the end
			// of a run's job does.
			if !d.runs.closed && len(d.runs.runs) > 0 {
				if f, err := d.loadRunRegistryLocked(); err == nil {
					d.startQueuedLocked(f)
				}
			}
			d.runs.mu.Unlock()
		})
	}, nil
}

// capFull reports whether err is a spec-ahead call that found the cap full.
func capFull(err error) bool {
	e := ipc.ErrorOf(err)
	return e != nil && e.Code == CodeCapFull
}

// decideDraftRoutine decides draft record n of item id, which specAheadAsk filed,
// as ork's own under the owner's standing delegation, when every question of the
// draft text is routine (S2142; adj 1451). The skip names the record. A failed
// decide leaves the record open, and the skip says so.
func decideDraftRoutine(ctx context.Context, deps engine.Deps, proj registry.Project, id string, n int, text string, skip AutoSkip) AutoSkip {
	decision, ok := engine.RoutineDraft(text)
	if !ok {
		return skip
	}
	w := runrec.Writer{Now: deps.Now, Sleep: deps.Sleep, Backoff: deps.Backoff}
	why := "Decided by ork under the owner's standing delegation (project setting auto_answer_routine): Spec draft of " + id + " needs an owner answer"
	if err := deps.Adj.Decide(ctx, w, proj.Path, n, decision, why, engine.RoutineDecider); err != nil {
		skip.Reason = fmt.Sprintf("draft question; adj %d; not decided by ork: %s", n, firstLine(err.Error()))
		return skip
	}
	skip.Reason = fmt.Sprintf("draft question decided by ork; adj %d", n)
	return skip
}

// specAheadAsk files the Owner needed text of a draft as one adj question and
// returns the skip that says so (S1619, *proposed*; adj 1083), and the record's ID
// (0 when nothing was filed; S2142). With no adj, or with file_answers off, nothing
// is filed and the skip says why; the caller keeps the draft's spec fingerprint for
// that question (S1986).
//
// The question is filed under key, the first key not found for the item (adj 1235).
func specAheadAsk(ctx context.Context, deps engine.Deps, proj registry.Project, id, key, text string, f *registry.File) (AutoSkip, int) {
	switch {
	case !proj.Adj:
		return AutoSkip{Item: id, Reason: "draft question; project has no adj"}, 0
	case !f.FileAnswersOn():
		return AutoSkip{Item: id, Reason: "draft question; file_answers is off"}, 0
	}
	n, err := engine.AskRecord(ctx, deps, engine.AskRecordConfig{Project: proj, Spec: adjcli.AskSpec{
		Title:   "Spec draft of " + id + " needs an owner answer",
		Key:     key,
		Context: text,
		Refs:    []string{id},
		By:      "ork autopilot",
	}})
	if err != nil {
		return AutoSkip{Item: id, Reason: "adj ask failed: " + firstLine(err.Error())}, 0
	}
	return AutoSkip{Item: id, Reason: fmt.Sprintf("draft question; adj %d", n)}, n
}
