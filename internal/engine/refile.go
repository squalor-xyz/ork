// SPDX-License-Identifier: GPL-3.0-or-later

package engine

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path"
	"reflect"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/squalor-xyz/ork/internal/adjcli"
	"github.com/squalor-xyz/ork/internal/clirun"
	"github.com/squalor-xyz/ork/internal/runrec"
	"github.com/squalor-xyz/ork/internal/slicercli"
)

// The ork refile (S1821, adj 1158): after an ID clash with origin, the main
// checkout's local-only slices and open adj asks are filed again on top of
// origin under fresh IDs. Decided by adj 1220, 1236 and 1237.

// RefileTools is what a refile calls on slicer and adj (S1821). Reads take a
// tracking root: a project checkout, or an archive of one commit's tracking
// state. CLIRefileTools runs the calls through the slicer and adj CLIs.
type RefileTools interface {
	Items(ctx context.Context, root string) ([]slicercli.Item, error)
	Detail(ctx context.Context, root, id string) (*slicercli.Detail, error)
	Goals(ctx context.Context, root string) (*slicercli.Goals, error)
	Records(ctx context.Context, root string) ([]adjcli.Record, error)
	// File files a slice under a fresh ID and returns it.
	File(ctx context.Context, root string, s RefileSlice) (string, error)
	// Update changes a filed slice: the fields and text that are set in u.
	Update(ctx context.Context, root, id string, u RefileUpdate) error
	Note(ctx context.Context, root, id, text string) error
	Render(ctx context.Context, root string) error
	// Ask files an open question and returns its number.
	Ask(ctx context.Context, root string, spec adjcli.AskSpec) (int, error)
}

// RefileSlice is a local-only slice as a refile files it again.
type RefileSlice struct {
	Title, ShortTitle, Key, Size, ReleaseTarget string
	Wave, Importance, Urgency, Effort           int
	Flags                                       []string
	Lead, Boundary                              string
	Sections                                    []slicercli.Section
	Parked                                      bool
}

// RefileUpdate sets fields and text of a refiled slice. A nil field is left
// as it is. Sections names the headings whose bodies change.
type RefileUpdate struct {
	Title, ShortTitle      *string
	DependsOn              *[]string
	Parent, DiscoveredFrom *string
	Lead, Boundary         *string
	Sections               []slicercli.Section
}

// RefiledItem is one old ID and the ID it has on origin now. Existing is true
// when origin already held the item's filing key, so nothing was filed.
type RefiledItem struct {
	Old, New string
	Existing bool
}

// RefileResult is what a refile did. Backup is the branch that holds the old
// main. Refiled lists the slices, then the asks, with their old and new IDs.
type RefileResult struct {
	Clash    bool
	Backup   string
	Refiled  []RefiledItem
	Asks     []RefiledItem
	Unlinked []string
	Commit   TrackingCommit
}

// RefileRefused is a refile that changed nothing. Causes says what stops it.
type RefileRefused struct {
	Causes []string
}

func (e *RefileRefused) Error() string {
	return "refile refused: " + strings.Join(e.Causes, "; ")
}

// refileBackupPrefix names the backup branch: the prefix and a UTC stamp.
const refileBackupPrefix = "ork-refile-backup-"

// refileNoteDate is the "**DATE** — " slicer puts before a note's text; the
// date is its first group.
var refileNoteDate = regexp.MustCompile(`^\*\*([^*]+)\*\* \x{2014} `)

// refileToken is a slice ID or an adj reference, as a whole word: S12 or adj 12.
var refileToken = regexp.MustCompile(`\badj \d+\b|\b[A-Za-z]+\d+\b`)

// refileAdjRef matches an adj number reference in text.
var refileAdjRef = regexp.MustCompile(`\badj (\d+)\b`)

// RefileClash reports whether the main checkout P clashes with the origin it
// last fetched. It reads only: nothing is fetched and nothing is written.
func RefileClash(ctx context.Context, d Deps, P string) (bool, error) {
	p, err := refilePlanAt(ctx, d, refileTools(d), P)
	if err != nil {
		return false, err
	}
	defer p.close()
	return p.clash, nil
}

// Refile re-files the local-only slices and open asks of the main checkout P
// under fresh IDs on top of origin, after an ID clash (S1821). Before any write
// it fetches origin and collects every refusal; a refusal changes nothing and
// comes back as a *RefileRefused. Without a clash it changes nothing either.
func Refile(ctx context.Context, d Deps, P string) (RefileResult, error) {
	tools := refileTools(d)
	release, ok := d.landings().TryAcquire(P)
	if !ok {
		return RefileResult{}, &RefileRefused{Causes: []string{"a landing is in progress; run ork refile again when it ends"}}
	}
	defer release()
	// A checkout off main, or with no upstream, is refused before anything is read,
	// whether or not main clashes (S1821).
	if causes := refileBranchCauses(ctx, d, P); len(causes) > 0 {
		return RefileResult{}, &RefileRefused{Causes: causes}
	}
	fetch, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()
	if _, err := clirun.Run(fetch, clirun.Call{Bin: d.gitBin(), Args: []string{"-C", P, "fetch", "--quiet"}, Env: append(os.Environ(), "GIT_TERMINAL_PROMPT=0"), Timeout: 2 * time.Minute}); err != nil {
		return RefileResult{}, fmt.Errorf("git fetch: %s", oneLine(err.Error()))
	}
	p, err := refilePlanAt(ctx, d, tools, P)
	if err != nil {
		return RefileResult{}, err
	}
	defer p.close()
	if !p.clash {
		return RefileResult{}, nil
	}
	// The staged and tracking-file refusals come after the clash check, so a checkout
	// that holds an uncommitted file refuses only when there is a clash to re-file.
	// They are read right before the first write, and returned with the
	// branch causes (S1821).
	causes, err := refileStateCauses(ctx, d, P)
	if err != nil {
		return RefileResult{}, err
	}
	causes = append(causes, p.causes...)
	if len(causes) > 0 {
		return RefileResult{Clash: true}, &RefileRefused{Causes: causes}
	}
	return refileApply(ctx, d, tools, P, p)
}

// refileTools is the tools a refile calls: d.RefileTools, or the CLIs.
func refileTools(d Deps) RefileTools {
	if d.RefileTools != nil {
		return d.RefileTools
	}
	return CLIRefileTools(d)
}

// refileBranchCauses refuses a checkout that is not on main or has no upstream.
func refileBranchCauses(ctx context.Context, d Deps, P string) []string {
	branch, err := PlainGit(d)(ctx, P, "symbolic-ref", "--short", "HEAD")
	if err != nil || strings.TrimSpace(string(branch.Stdout)) != filingBaseBranch {
		return []string{"the main checkout is not on " + filingBaseBranch + "; check it out first"}
	}
	if _, err := PlainGit(d)(ctx, P, "rev-parse", "--abbrev-ref", "--symbolic-full-name", "@{u}"); err != nil {
		return []string{filingBaseBranch + " has no upstream to refile onto"}
	}
	return nil
}

// refileStateCauses refuses a checkout that is not on main with an upstream, or
// that holds staged changes or uncommitted tracking files. It reads the checkout.
func refileStateCauses(ctx context.Context, d Deps, P string) ([]string, error) {
	causes := refileBranchCauses(ctx, d, P)
	out, err := PlainGit(d)(ctx, P, "status", "--porcelain=v1", "-z", "--untracked-files=all")
	if err != nil {
		return nil, fmt.Errorf("git status: %w", err)
	}
	return append(causes, refileDirty(ctx, d, P, string(out.Stdout))...), nil
}

// refileDirty refuses staged changes and uncommitted tracking files, which
// the owner commits first with ork tracking commit. status is the porcelain
// output of the checkout.
func refileDirty(ctx context.Context, d Deps, P, status string) []string {
	store, err := adjStore(P)
	if err != nil {
		return []string{err.Error()}
	}
	prefix := refileShowPrefix(ctx, d, P)
	var staged, tracking []string
	for _, en := range parseStatusZ(status) {
		rel, _ := strings.CutPrefix(en.path, prefix)
		switch {
		case en.staged():
			staged = append(staged, en.path)
		case commitPath(store, rel):
			tracking = append(tracking, rel)
		}
	}
	var causes []string
	if len(staged) > 0 {
		causes = append(causes, "staged changes to "+strings.Join(staged, ", ")+"; commit or unstage them first")
	}
	if len(tracking) > 0 {
		causes = append(causes, "uncommitted tracking files "+strings.Join(tracking, ", ")+"; run ork tracking commit first")
	}
	return causes
}

// refileShowPrefix is the project's folder in the repository, ending in a slash
// or empty at the root.
func refileShowPrefix(ctx context.Context, d Deps, P string) string {
	res, err := PlainGit(d)(ctx, P, "rev-parse", "--show-prefix")
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(res.Stdout))
}

// refileSide is one tracking state, read through the tools.
type refileSide struct {
	sha     string
	root    string
	items   map[string]slicercli.Item
	records map[int]adjcli.Record
	goals   *slicercli.Goals
}

// refileGoalsOf is a side's goals by value: a side with no .slicer folder has no
// goals, the same as one with none written.
func refileGoalsOf(s refileSide) slicercli.Goals {
	if s.goals == nil {
		return slicercli.Goals{}
	}
	return *s.goals
}

// refilePlan is what a refile would do, read without a write. close removes
// the extracted tracking states.
type refilePlan struct {
	clash bool
	// causes refuse the refile. They are collected before any write.
	causes []string
	head   string // the local main commit
	up     string // origin's main commit
	store  string
	prefix string
	base   refileSide
	local  refileSide
	origin refileSide
	// details holds the local-only slices, read from the local state.
	details map[string]slicercli.Detail
	// localSlices and localRecords are the added items, ascending by old ID.
	localSlices  []string
	localRecords []int
	// matchedSlice and matchedRecord map an added item that origin already
	// holds by filing key to origin's ID.
	matchedSlice  map[string]string
	matchedRecord map[int]int
	// added are the notes added locally to existing slices, by ID.
	added map[string][]string
	dirs  []string
}

func (p *refilePlan) close() {
	for _, dir := range p.dirs {
		_ = os.RemoveAll(dir)
	}
}

// refilePlanAt reads the base, local and origin states and works out the clash
// and every refusal. It writes nothing.
func refilePlanAt(ctx context.Context, d Deps, tools RefileTools, P string) (*refilePlan, error) {
	p := &refilePlan{prefix: refileShowPrefix(ctx, d, P)}
	head, err := PlainGit(d)(ctx, P, "rev-parse", "HEAD")
	if err != nil {
		return nil, fmt.Errorf("git rev-parse: %w", err)
	}
	p.head = strings.TrimSpace(string(head.Stdout))
	up, err := PlainGit(d)(ctx, P, "rev-parse", "@{u}")
	if err != nil {
		// Without an upstream there is nothing to compare. Refile refuses such a
		// checkout before it plans (refileBranchCauses), so it is not repeated here.
		return p, nil
	}
	p.up = strings.TrimSpace(string(up.Stdout))
	base, err := PlainGit(d)(ctx, P, "merge-base", p.head, p.up)
	if err != nil {
		return nil, fmt.Errorf("git merge-base: %w", err)
	}
	baseSHA := strings.TrimSpace(string(base.Stdout))
	// Without a commit on both sides there is no clash to find: one side is an
	// ancestor of the other, so the other added nothing (S1821, adj 1158).
	if baseSHA == p.head || baseSHA == p.up {
		return p, nil
	}
	if p.store, err = adjStore(P); err != nil {
		return nil, err
	}
	if p.base, err = p.snapshot(ctx, d, tools, P, baseSHA); err != nil {
		return nil, err
	}
	if p.local, err = p.snapshot(ctx, d, tools, P, p.head); err != nil {
		return nil, err
	}
	if p.origin, err = p.snapshot(ctx, d, tools, P, p.up); err != nil {
		return nil, err
	}
	p.clash = refileClashes(p.base, p.local, p.origin)
	if !p.clash {
		return p, nil
	}
	p.classify()
	p.causes = append(p.causes, refileCommitCauses(ctx, d, P, p.up, p.head, p.store, p.prefix)...)
	p.causes = append(p.causes, p.refuseLocalOnly()...)
	if err := p.refuseChanges(ctx, d, tools, P, baseSHA); err != nil {
		return nil, err
	}
	return p, nil
}

// snapshot extracts the tracking state of sha and reads it through tools.
func (p *refilePlan) snapshot(ctx context.Context, d Deps, tools RefileTools, P, sha string) (refileSide, error) {
	side := refileSide{sha: sha, items: map[string]slicercli.Item{}, records: map[int]adjcli.Record{}}
	dir, present, err := refileExtract(ctx, d, P, sha, p.prefix, p.store)
	if err != nil {
		return side, err
	}
	p.dirs = append(p.dirs, dir)
	side.root = dir
	// A commit with no .slicer folder has no items and no goals, and one with no
	// .adjudicate.json has no records; slicer and adj would fail to read them (S1821).
	if present[".slicer"] {
		items, err := tools.Items(ctx, dir)
		if err != nil {
			return side, fmt.Errorf("slicer list: %w", err)
		}
		for _, it := range items {
			side.items[it.ID] = it
		}
		if side.goals, err = tools.Goals(ctx, dir); err != nil {
			return side, fmt.Errorf("slicer goals: %w", err)
		}
	}
	if present[".adjudicate.json"] {
		recs, err := tools.Records(ctx, dir)
		if err != nil {
			return side, fmt.Errorf("adj list: %w", err)
		}
		for _, r := range recs {
			side.records[r.ID] = r
		}
	}
	return side, nil
}

// refileExtract writes the tracking state of commit sha under a new temp dir:
// the .slicer folder, .adjudicate.json and the adj store, where the commit has
// them. present names those that the commit has. The caller removes the dir.
// git archive run in the project's folder names its entries relative to that
// folder, so they carry no prefix (S1821).
func refileExtract(ctx context.Context, d Deps, P, sha, prefix, store string) (dir string, present map[string]bool, err error) {
	specs := []string{".slicer", ".adjudicate.json"}
	if store != "" {
		specs = append(specs, store)
	}
	present = map[string]bool{}
	var found []string
	for _, rel := range specs {
		if _, err := PlainGit(d)(ctx, P, "cat-file", "-e", sha+":"+prefix+rel); err == nil {
			present[rel] = true
			found = append(found, rel)
		}
	}
	dir, err = os.MkdirTemp("", "ork-refile-")
	if err != nil {
		return "", nil, err
	}
	if len(found) == 0 {
		return dir, present, nil
	}
	res, err := PlainGit(d)(ctx, P, append([]string{"archive", "--format=tar", sha, "--"}, found...)...)
	if err != nil {
		_ = os.RemoveAll(dir)
		return "", nil, fmt.Errorf("git archive: %w", err)
	}
	keep := func(rel string) bool {
		return rel == ".adjudicate.json" || rel == ".slicer" || strings.HasPrefix(rel, ".slicer/") ||
			(store != "" && (rel == store || strings.HasPrefix(rel, store+"/")))
	}
	if err := extractArchive(res.Stdout, dir, "", keep); err != nil {
		_ = os.RemoveAll(dir)
		return "", nil, err
	}
	return dir, present, nil
}

// refileClashes reports whether origin added an ID or adj number that the local
// main also added, for a different item. The same filing key is the same item.
func refileClashes(base, local, origin refileSide) bool {
	for id, it := range local.items {
		if _, ok := base.items[id]; ok {
			continue
		}
		if o, ok := origin.items[id]; ok && !refileSameItem(it.Fields.Key, it.Title, o.Fields.Key, o.Title) {
			return true
		}
	}
	for n, rec := range local.records {
		if _, ok := base.records[n]; ok {
			continue
		}
		if o, ok := origin.records[n]; ok && !refileSameItem(rec.Key, rec.Title, o.Key, o.Title) {
			return true
		}
	}
	return false
}

// refileSameItem reports whether two items are one: the same filing key, or
// with no key on either side, the same title.
func refileSameItem(keyA, titleA, keyB, titleB string) bool {
	if keyA != "" || keyB != "" {
		return keyA == keyB
	}
	return titleA == titleB
}

// classify splits the added items into the local-only ones, which are filed
// again, and the ones origin already holds by filing key.
func (p *refilePlan) classify() {
	p.matchedSlice = map[string]string{}
	p.matchedRecord = map[int]int{}
	p.details = map[string]slicercli.Detail{}
	p.added = map[string][]string{}
	for id, it := range p.local.items {
		if _, ok := p.base.items[id]; ok {
			continue
		}
		if key := it.Fields.Key; key != "" {
			if o, ok := refileByKey(p.origin.items, key); ok {
				p.matchedSlice[id] = o.ID
				continue
			}
		}
		p.localSlices = append(p.localSlices, id)
	}
	sortSliceIDs(p.localSlices)
	for n, rec := range p.local.records {
		if _, ok := p.base.records[n]; ok {
			continue
		}
		if rec.Key != "" {
			if o, ok := refileRecordByKey(p.origin.records, rec.Key); ok {
				p.matchedRecord[n] = o.ID
				continue
			}
		}
		p.localRecords = append(p.localRecords, n)
	}
	sort.Ints(p.localRecords)
}

// refileByKey finds the item of items with filing key key.
func refileByKey(items map[string]slicercli.Item, key string) (slicercli.Item, bool) {
	ids := make([]string, 0, len(items))
	for id := range items {
		ids = append(ids, id)
	}
	sortSliceIDs(ids)
	for _, id := range ids {
		if items[id].Fields.Key == key {
			return items[id], true
		}
	}
	return slicercli.Item{}, false
}

// refileRecordByKey finds the record of records with key key, lowest number first.
func refileRecordByKey(records map[int]adjcli.Record, key string) (adjcli.Record, bool) {
	nums := make([]int, 0, len(records))
	for n := range records {
		nums = append(nums, n)
	}
	sort.Ints(nums)
	for _, n := range nums {
		if records[n].Key == key {
			return records[n], true
		}
	}
	return adjcli.Record{}, false
}

// sortSliceIDs orders slice IDs by prefix and number.
func sortSliceIDs(ids []string) {
	sort.Slice(ids, func(i, j int) bool {
		a, b := splitNumbered(ids[i]), splitNumbered(ids[j])
		if a.prefix != b.prefix {
			return a.prefix < b.prefix
		}
		if a.n != b.n {
			return a.n < b.n
		}
		return ids[i] < ids[j]
	})
}

// refuseLocalOnly refuses an added record that is not open, which a refile
// never decides (adj 1220), and an added slice that is neither open nor parked.
// The matched ones count too: origin holds their key, but the local status
// would be lost in the reset.
func (p *refilePlan) refuseLocalOnly() []string {
	var causes []string
	nums := slices.Clone(p.localRecords)
	for n := range p.matchedRecord {
		nums = append(nums, n)
	}
	sort.Ints(nums)
	for _, n := range nums {
		if rec := p.local.records[n]; rec.Status != "open" {
			causes = append(causes, fmt.Sprintf("local adj %d is %s; refile re-files only open asks, so move this record by hand first", n, rec.Status))
		}
	}
	ids := slices.Clone(p.localSlices)
	for id := range p.matchedSlice {
		ids = append(ids, id)
	}
	sortSliceIDs(ids)
	for _, id := range ids {
		if it := p.local.items[id]; it.Status != "open" && it.Status != "parked" {
			causes = append(causes, fmt.Sprintf("local %s is %s; refile re-files only open or parked slices", id, it.Status))
		}
	}
	return causes
}

// refileCommitCauses refuses a local-only commit that changes a path that is
// not a tracking file, and names the commit (adj 1236).
func refileCommitCauses(ctx context.Context, d Deps, P, up, head, store, prefix string) []string {
	res, err := PlainGit(d)(ctx, P, "rev-list", "--reverse", up+".."+head)
	if err != nil {
		return []string{"git rev-list: " + oneLine(err.Error())}
	}
	var causes []string
	for _, commit := range strings.Fields(string(res.Stdout)) {
		files, err := PlainGit(d)(ctx, P, "diff-tree", "--root", "--no-commit-id", "--name-only", "-r", commit)
		if err != nil {
			return []string{"git diff-tree: " + oneLine(err.Error())}
		}
		var other []string
		for _, name := range strings.Split(strings.TrimSpace(string(files.Stdout)), "\n") {
			if name == "" {
				continue
			}
			rel, ok := strings.CutPrefix(name, prefix)
			if !ok || !commitPath(store, rel) {
				other = append(other, name)
			}
		}
		if len(other) > 0 {
			short, _ := PlainGit(d)(ctx, P, "rev-parse", "--short", commit)
			causes = append(causes, fmt.Sprintf("local commit %s changes %s, which is not a tracking file; push or move it first", strings.TrimSpace(string(short.Stdout)), strings.Join(other, ", ")))
		}
	}
	return causes
}

// refuseChanges refuses a change to an existing slice, goal or record that is
// not an added note (adj 1237). A note added to an existing slice is kept for
// the replay, and p.added holds it.
func (p *refilePlan) refuseChanges(ctx context.Context, d Deps, tools RefileTools, P, baseSHA string) error {
	changed, err := refileChangedSliceIDs(ctx, d, P, baseSHA, p.head, p.prefix)
	if err != nil {
		return err
	}
	var ids []string
	for id := range p.base.items {
		ids = append(ids, id)
	}
	sortSliceIDs(ids)
	for _, id := range ids {
		was := p.base.items[id]
		now, ok := p.local.items[id]
		if !ok {
			p.causes = append(p.causes, fmt.Sprintf("local main removed %s", id))
			continue
		}
		if !refileSameFields(was, now) {
			p.causes = append(p.causes, fmt.Sprintf("local main changed %s: its title, status, fields, links or size", id))
			continue
		}
		if !refileNotesExtend(was.Notes, now.Notes) {
			p.causes = append(p.causes, fmt.Sprintf("local main edited or removed a note of %s", id))
			continue
		}
		if extra := now.Notes[len(was.Notes):]; len(extra) > 0 {
			if _, ok := p.origin.items[id]; !ok {
				p.causes = append(p.causes, fmt.Sprintf("%s is not on origin, so its added notes cannot be replayed", id))
				continue
			}
			p.added[id] = extra
		}
		if !changed[id] {
			continue
		}
		baseDet, err := tools.Detail(ctx, p.base.root, id)
		if err != nil {
			return fmt.Errorf("slicer show %s: %w", id, err)
		}
		localDet, err := tools.Detail(ctx, p.local.root, id)
		if err != nil {
			return fmt.Errorf("slicer show %s: %w", id, err)
		}
		// The keys Fields does not decode, such as trees or cites, are compared apart,
		// so a field edit is caught even when it comes with a note (adj 1237).
		changes := refileSectionChanges(*baseDet, *localDet)
		if !reflect.DeepEqual(baseDet.Fields.Other, localDet.Fields.Other) {
			changes = append(changes, "its other fields")
		}
		if len(changes) > 0 {
			p.causes = append(p.causes, fmt.Sprintf("local main changed %s: %s", id, strings.Join(changes, ", ")))
		}
	}
	for n, was := range p.base.records {
		now, ok := p.local.records[n]
		if !ok {
			p.causes = append(p.causes, fmt.Sprintf("local main removed adj %d", n))
		} else if !reflect.DeepEqual(was, now) {
			p.causes = append(p.causes, fmt.Sprintf("local main changed adj %d", n))
		}
	}
	if !reflect.DeepEqual(refileGoalsOf(p.base), refileGoalsOf(p.local)) {
		p.causes = append(p.causes, "local main changed the goals or a non-goal")
	}
	// The added slices, filed again or matched, are read in full for their text and notes.
	added := append([]string{}, p.localSlices...)
	for id := range p.matchedSlice {
		added = append(added, id)
	}
	for _, id := range added {
		det, err := tools.Detail(ctx, p.local.root, id)
		if err != nil {
			return fmt.Errorf("slicer show %s: %w", id, err)
		}
		p.details[id] = *det
	}
	return nil
}

// refileNotesExtend reports whether now holds was as its first notes, in order.
func refileNotesExtend(was, now []string) bool {
	if len(now) < len(was) {
		return false
	}
	for i := range was {
		if now[i] != was[i] {
			return false
		}
	}
	return true
}

// refileSameFields compares what slicer lists for an existing item, but not its
// notes, which are compared apart.
func refileSameFields(a, b slicercli.Item) bool {
	return a.Title == b.Title && a.ShortTitle == b.ShortTitle && a.Status == b.Status && a.ParentID() == b.ParentID() &&
		a.HasSlice == b.HasSlice && reflect.DeepEqual(a.DependsOn, b.DependsOn) && reflect.DeepEqual(a.Fields, b.Fields)
}

// refileSectionChanges names what differs between two slice specs: the lead,
// the boundary, each section body, and whether either has a spec at all.
func refileSectionChanges(a, b slicercli.Detail) []string {
	if a.Slice == nil || b.Slice == nil {
		if (a.Slice == nil) != (b.Slice == nil) {
			return []string{"its spec"}
		}
		return nil
	}
	var out []string
	if strings.Join(a.Slice.Lead, "\n") != strings.Join(b.Slice.Lead, "\n") {
		out = append(out, "lead")
	}
	if a.Slice.Boundary != b.Slice.Boundary {
		out = append(out, "boundary")
	}
	bodies := map[string]string{}
	for _, s := range a.Slice.Sections {
		bodies[s.Heading] = s.Body
	}
	seen := map[string]bool{}
	for _, s := range b.Slice.Sections {
		seen[s.Heading] = true
		if old, ok := bodies[s.Heading]; !ok || old != s.Body {
			out = append(out, s.Heading)
		}
	}
	for _, s := range a.Slice.Sections {
		if !seen[s.Heading] {
			out = append(out, s.Heading)
		}
	}
	return out
}

// refileChangedSliceIDs names the slices whose file changed between base and
// head. Only those are read in full, through slicer show.
func refileChangedSliceIDs(ctx context.Context, d Deps, P, base, head, prefix string) (map[string]bool, error) {
	res, err := PlainGit(d)(ctx, P, "diff", "--name-only", "-z", base, head, "--", ".slicer")
	if err != nil {
		return nil, fmt.Errorf("git diff: %w", err)
	}
	out := map[string]bool{}
	for _, name := range strings.Split(string(res.Stdout), "\x00") {
		rel, ok := strings.CutPrefix(name, prefix)
		if !ok {
			continue
		}
		if strings.HasPrefix(rel, ".slicer/slices/") {
			if id, ok := strings.CutSuffix(path.Base(rel), ".json"); ok {
				out[id] = true
			}
		}
	}
	return out, nil
}

// refileApply changes the checkout: a backup branch at the old HEAD, a reset to
// origin, the re-filed slices and asks, their links, text and notes, then one
// tracking commit. Each step after the reset names the backup branch on error.
func refileApply(ctx context.Context, d Deps, tools RefileTools, P string, p *refilePlan) (RefileResult, error) {
	now, err := PlainGit(d)(ctx, P, "rev-parse", "HEAD")
	if err != nil {
		return RefileResult{}, fmt.Errorf("git rev-parse: %w", err)
	}
	if strings.TrimSpace(string(now.Stdout)) != p.head {
		return RefileResult{Clash: true}, &RefileRefused{Causes: []string{"main moved while the refile read it; run ork refile again"}}
	}
	backup := refileBackupPrefix + d.now().UTC().Format("20060102-150405")
	if _, err := PlainGit(d)(ctx, P, "branch", backup, p.head); err != nil {
		return RefileResult{}, fmt.Errorf("git branch %s: %w", backup, err)
	}
	if _, err := PlainGit(d)(ctx, P, "reset", "--keep", p.up); err != nil {
		return RefileResult{}, fmt.Errorf("git reset --keep %s, the old main is on branch %s: %s", p.up, backup, oneLine(err.Error()))
	}
	out := RefileResult{Clash: true, Backup: backup}
	fail := func(err error) (RefileResult, error) {
		return out, fmt.Errorf("refile failed after the reset; the old main is on branch %s: %w", backup, err)
	}
	mapping := map[string]string{}
	for _, old := range p.localSlices {
		det := p.details[old]
		s := refileSliceFromDetail(det)
		id, err := tools.File(ctx, P, s)
		if err != nil {
			return fail(fmt.Errorf("slicer add for %s: %w", old, err))
		}
		mapping[old] = id
		out.Refiled = append(out.Refiled, RefiledItem{Old: old, New: id})
	}
	for old, id := range p.matchedSlice {
		mapping[old] = id
		out.Refiled = append(out.Refiled, RefiledItem{Old: old, New: id, Existing: true})
	}
	sortRefiled(out.Refiled)
	// The matched records are mapped first, so an ask that names one is rewritten
	// to origin's number and is not reported as unmapped (S1821).
	for n, id := range p.matchedRecord {
		mapping[fmt.Sprintf("adj %d", n)] = fmt.Sprintf("adj %d", id)
		out.Asks = append(out.Asks, RefiledItem{Old: fmt.Sprintf("adj %d", n), New: fmt.Sprintf("adj %d", id), Existing: true})
	}
	for _, n := range p.localRecords {
		rec := p.local.records[n]
		old := fmt.Sprintf("adj %d", n)
		spec := adjcli.AskSpec{Title: rec.Title, Key: rec.Key, By: rec.AskedBy, Tags: rec.Tags}
		var unlinked []string
		rewrite := func(text string) string {
			unlinked = append(unlinked, refileUnmappedAdj(text, n, p.localRecords, mapping)...)
			return refileRewrite(text, mapping)
		}
		spec.Title = rewrite(rec.Title)
		spec.Context = rewrite(rec.Context)
		spec.Context = strings.TrimSpace(spec.Context + "\n\nRefiled from local adj " + fmt.Sprint(n) + ".")
		for _, ref := range rec.Refs {
			unlinked = append(unlinked, refileUnmappedAdj(ref, n, p.localRecords, mapping)...)
			spec.Refs = append(spec.Refs, refileRewrite(ref, mapping))
		}
		for _, o := range rec.Options {
			spec.Options = append(spec.Options, adjcli.AskOption{Label: o.Label, Summary: rewrite(o.Summary), Tradeoffs: rewrite(o.Tradeoffs)})
		}
		if rec.Recommendation != nil {
			spec.Recommend = rec.Recommendation.Label
			spec.Reasoning = rewrite(rec.Recommendation.Reasoning)
		}
		out.Unlinked = append(out.Unlinked, unlinked...)
		num, err := tools.Ask(ctx, P, spec)
		if err != nil {
			return fail(fmt.Errorf("adj ask for %s: %w", old, err))
		}
		mapping[old] = fmt.Sprintf("adj %d", num)
		out.Asks = append(out.Asks, RefiledItem{Old: old, New: mapping[old]})
	}
	sortRefiled(out.Asks)
	if err := refileLinkAndNote(ctx, tools, P, p, mapping, backup); err != nil {
		return fail(err)
	}
	if err := refileReplay(ctx, tools, P, p); err != nil {
		return fail(err)
	}
	if err := tools.Render(ctx, P); err != nil {
		return fail(fmt.Errorf("slicer render: %w", err))
	}
	commit, err := CommitTrackingFiles(ctx, PlainGit(d), P, filingBaseBranch, nil)
	var refusal *TrackingError
	if errors.As(err, &refusal) && refusal.Code == TrackingNothingToDo {
		return out, nil
	}
	if err != nil {
		return fail(err)
	}
	out.Commit = commit
	return out, nil
}

// refileSliceFromDetail is the slice a local-only item is filed as.
func refileSliceFromDetail(det slicercli.Detail) RefileSlice {
	s := RefileSlice{
		Title: det.Title, ShortTitle: det.ShortTitle, Key: det.Fields.Key, Size: det.Fields.Size,
		ReleaseTarget: det.Fields.ReleaseTarget, Wave: det.Fields.Wave, Flags: det.Fields.Flags,
		Importance: det.Fields.Importance, Urgency: det.Fields.Urgency, Effort: det.Fields.Effort,
		Parked: det.Status == "parked",
	}
	if det.Slice != nil {
		s.Lead = strings.Join(det.Slice.Lead, "\n\n")
		s.Boundary = det.Slice.Boundary
		s.Sections = det.Slice.Sections
	}
	return s
}

// refileLinkAndNote sets the links of each refiled slice, rewrites the old IDs
// in its own text, then adds its carried notes and a note naming its old ID.
// Matched slices get their carried notes only, and their text stays as origin
// has it. Notes are rewritten with the same map.
func refileLinkAndNote(ctx context.Context, tools RefileTools, P string, p *refilePlan, mapping map[string]string, backup string) error {
	shortHead := p.head
	if len(shortHead) > 7 {
		shortHead = shortHead[:7]
	}
	for _, old := range p.localSlices {
		det := p.details[old]
		id := mapping[old]
		var u RefileUpdate
		title := refileRewrite(det.Title, mapping)
		if title != det.Title {
			u.Title = &title
		}
		if st := refileRewrite(det.ShortTitle, mapping); st != det.ShortTitle {
			u.ShortTitle = &st
		}
		if len(det.DependsOn) > 0 {
			deps := make([]string, 0, len(det.DependsOn))
			for _, dep := range det.DependsOn {
				deps = append(deps, refileRewrite(dep, mapping))
			}
			u.DependsOn = &deps
		}
		if det.ParentID() != "" {
			parent := refileRewrite(det.ParentID(), mapping)
			u.Parent = &parent
		}
		if det.Fields.DiscoveredFrom != "" {
			from := refileRewrite(det.Fields.DiscoveredFrom, mapping)
			u.DiscoveredFrom = &from
		}
		if det.Slice != nil {
			if lead := strings.Join(det.Slice.Lead, "\n\n"); lead != "" {
				if text := refileRewrite(lead, mapping); text != lead {
					u.Lead = &text
				}
			}
			if boundary := det.Slice.Boundary; boundary != "" {
				if text := refileRewrite(boundary, mapping); text != boundary {
					u.Boundary = &text
				}
			}
			for _, s := range det.Slice.Sections {
				if body := refileRewrite(s.Body, mapping); body != s.Body {
					u.Sections = append(u.Sections, slicercli.Section{Heading: s.Heading, Body: body})
				}
			}
		}
		if u.Title != nil || u.ShortTitle != nil || u.DependsOn != nil || u.Parent != nil || u.DiscoveredFrom != nil || u.Lead != nil || u.Boundary != nil || len(u.Sections) > 0 {
			if err := tools.Update(ctx, P, id, u); err != nil {
				return fmt.Errorf("slicer set %s: %w", id, err)
			}
		}
		for _, note := range det.Notes {
			if err := tools.Note(ctx, P, id, refileRewrite(refileCarried(note), mapping)); err != nil {
				return fmt.Errorf("slicer note %s: %w", id, err)
			}
		}
		if err := tools.Note(ctx, P, id, fmt.Sprintf("Refiled from local %s at commit %s; the old main is on branch %s.", old, shortHead, backup)); err != nil {
			return fmt.Errorf("slicer note %s: %w", id, err)
		}
	}
	for old, id := range p.matchedSlice {
		det := p.details[old]
		have := map[string]bool{}
		for _, note := range p.origin.items[id].Notes {
			have[refileNoteText(note)] = true
		}
		for _, note := range det.Notes {
			// A note origin already holds is not carried again (adj 1237).
			if have[refileNoteText(note)] {
				continue
			}
			if err := tools.Note(ctx, P, id, refileRewrite(refileCarried(note), mapping)); err != nil {
				return fmt.Errorf("slicer note %s: %w", id, err)
			}
		}
	}
	return nil
}

// refileReplay adds each note added locally to an existing slice to origin's
// copy, once. A note origin already holds is not added again (adj 1237).
func refileReplay(ctx context.Context, tools RefileTools, P string, p *refilePlan) error {
	ids := make([]string, 0, len(p.added))
	for id := range p.added {
		ids = append(ids, id)
	}
	sortSliceIDs(ids)
	for _, id := range ids {
		have := map[string]bool{}
		for _, note := range p.origin.items[id].Notes {
			have[refileNoteText(note)] = true
		}
		for _, note := range p.added[id] {
			plain := refileNoteText(note)
			if have[plain] {
				continue
			}
			have[plain] = true
			if err := tools.Note(ctx, P, id, refileCarried(note)); err != nil {
				return fmt.Errorf("slicer note %s: %w", id, err)
			}
		}
	}
	return nil
}

// refileCarried is a note as the refile posts it on origin's copy: its text
// with the date it was first written before it, since slicer stamps a new note
// with the day it is written (owner answer, S1821: keep the original date in
// the text).
func refileCarried(note string) string {
	m := refileNoteDate.FindStringSubmatch(note)
	if m == nil {
		return note
	}
	return "Originally written " + m[1] + ": " + note[len(m[0]):]
}

// refileNoteText is a note's text without the date slicer puts before it.
func refileNoteText(note string) string {
	if loc := refileNoteDate.FindStringIndex(note); loc != nil {
		return note[loc[1]:]
	}
	return note
}

// refileRewrite replaces each whole-word ID of text that the map names. It is
// one pass, so a new ID is never mapped again. A longer ID is not a match.
func refileRewrite(text string, mapping map[string]string) string {
	return refileToken.ReplaceAllStringFunc(text, func(tok string) string {
		if to, ok := mapping[tok]; ok {
			return to
		}
		return tok
	})
}

// refileUnmappedAdj lists the references in text to a local-only adj record
// that is asked after record n and so has no new number yet.
func refileUnmappedAdj(text string, n int, local []int, mapping map[string]string) []string {
	var out []string
	for _, m := range refileAdjRef.FindAllStringSubmatch(text, -1) {
		num, err := strconv.Atoi(m[1])
		if err != nil || num <= n || mapping[m[0]] != "" {
			continue
		}
		if slices.Contains(local, num) {
			out = append(out, fmt.Sprintf("adj %d names adj %d, which is asked after it", n, num))
		}
	}
	return out
}

// sortRefiled orders the refiled items by old ID, slices by number.
func sortRefiled(items []RefiledItem) {
	sort.SliceStable(items, func(i, j int) bool {
		a, b := splitNumbered(items[i].Old), splitNumbered(items[j].Old)
		if a.prefix != b.prefix {
			return a.prefix < b.prefix
		}
		return a.n < b.n
	})
}

// CLIRefileTools runs the refile calls through the slicer and adj CLIs of d.
func CLIRefileTools(d Deps) RefileTools {
	return cliRefileTools{slicer: d.Slicer, adj: d.Adj, w: runrec.Writer{Now: d.now, Sleep: d.Sleep, Backoff: d.Backoff}}
}

// cliRefileTools is RefileTools over the slicer and adj CLIs (S1821).
type cliRefileTools struct {
	slicer slicercli.Client
	adj    adjcli.Client
	w      runrec.Writer
}

func (c cliRefileTools) Items(ctx context.Context, root string) ([]slicercli.Item, error) {
	return c.slicer.ListAll(ctx, root)
}

func (c cliRefileTools) Detail(ctx context.Context, root, id string) (*slicercli.Detail, error) {
	return c.slicer.Show(ctx, root, id)
}

func (c cliRefileTools) Goals(ctx context.Context, root string) (*slicercli.Goals, error) {
	return c.slicer.Goals(ctx, root)
}

func (c cliRefileTools) Records(ctx context.Context, root string) ([]adjcli.Record, error) {
	return c.adj.List(ctx, root, "")
}

// File adds the slice with its fields, its first section in the add, then the
// other sections, the lead and the boundary, its flags, and parks it when it
// was parked.
func (c cliRefileTools) File(ctx context.Context, root string, s RefileSlice) (string, error) {
	it := slicercli.FiledItem{Title: s.Title, ShortTitle: s.ShortTitle, Key: s.Key, Size: s.Size, ReleaseTarget: s.ReleaseTarget,
		Wave: s.Wave, Importance: s.Importance, Urgency: s.Urgency, Effort: s.Effort}
	var rest []slicercli.Section
	for _, sec := range s.Sections {
		if it.Section == "" && sec.Body != "" {
			it.Section, it.Text = sec.Heading, sec.Body
			continue
		}
		if sec.Body != "" {
			rest = append(rest, sec)
		}
	}
	added, err := c.slicer.FileItem(ctx, c.w, root, it)
	if err != nil {
		return "", err
	}
	for _, sec := range rest {
		if err := c.slicer.EditReplace(ctx, c.w, root, added.ID, sec.Heading, sec.Body); err != nil {
			return added.ID, err
		}
	}
	if s.Lead != "" {
		if err := c.slicer.EditLead(ctx, c.w, root, added.ID, s.Lead); err != nil {
			return added.ID, err
		}
	}
	if s.Boundary != "" {
		if err := c.slicer.EditBoundary(ctx, c.w, root, added.ID, s.Boundary); err != nil {
			return added.ID, err
		}
	}
	if len(s.Flags) > 0 {
		args := make([]string, 0, len(s.Flags))
		for _, f := range s.Flags {
			args = append(args, "--flag="+f)
		}
		if err := c.slicer.SetFields(ctx, c.w, root, added.ID, args...); err != nil {
			return added.ID, err
		}
	}
	if s.Parked {
		if err := c.slicer.Park(ctx, c.w, root, added.ID); err != nil {
			return added.ID, err
		}
	}
	return added.ID, nil
}

// Update sets the fields that u names with one `slicer set`, then replaces the
// lead, the boundary and the sections that u names.
func (c cliRefileTools) Update(ctx context.Context, root, id string, u RefileUpdate) error {
	var args []string
	if u.Title != nil {
		args = append(args, "--title="+*u.Title)
	}
	if u.ShortTitle != nil {
		args = append(args, "--short-title="+*u.ShortTitle)
	}
	if u.DependsOn != nil {
		for _, dep := range *u.DependsOn {
			args = append(args, "--depends-on="+dep)
		}
	}
	if u.Parent != nil {
		args = append(args, "--parent="+*u.Parent)
	}
	if u.DiscoveredFrom != nil {
		args = append(args, "--discovered-from="+*u.DiscoveredFrom)
	}
	if len(args) > 0 {
		if err := c.slicer.SetFields(ctx, c.w, root, id, args...); err != nil {
			return err
		}
	}
	if u.Lead != nil {
		if err := c.slicer.EditLead(ctx, c.w, root, id, *u.Lead); err != nil {
			return err
		}
	}
	if u.Boundary != nil {
		if err := c.slicer.EditBoundary(ctx, c.w, root, id, *u.Boundary); err != nil {
			return err
		}
	}
	for _, sec := range u.Sections {
		if err := c.slicer.EditReplace(ctx, c.w, root, id, sec.Heading, sec.Body); err != nil {
			return err
		}
	}
	return nil
}

func (c cliRefileTools) Note(ctx context.Context, root, id, text string) error {
	return c.slicer.Note(ctx, c.w, root, id, text)
}

func (c cliRefileTools) Render(ctx context.Context, root string) error {
	return c.slicer.Render(ctx, c.w, root)
}

func (c cliRefileTools) Ask(ctx context.Context, root string, spec adjcli.AskSpec) (int, error) {
	return c.adj.AskQuestion(ctx, c.w, root, spec)
}
