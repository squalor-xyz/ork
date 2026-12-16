// SPDX-License-Identifier: GPL-3.0-or-later

package engine

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/squalor-xyz/ork/internal/adjcli"
	"github.com/squalor-xyz/ork/internal/slicercli"
)

// These tests run real git in temp repos with a bare origin (S1821). The slicer
// and adj calls go to refileFake, which keeps each tracking root as JSON files
// in place: a slice is a .slicer/slices/ID.json holding a slicercli.Detail, and
// an adj record is a decisions/NNNN-KEY.md holding an adjcli.Record. The fake
// writes files, so CommitTrackingFiles has real changes to commit.

const refileStore = "decisions"

// refileNow stamps the backup branch name and the fake's notes.
var refileNow = time.Date(2026, 12, 16, 4, 30, 7, 0, time.UTC)

// refileFake is the slicer and adj of a refile test. It holds no state of its
// own: every call reads or writes the files under its root.
type refileFake struct{}

func refileSliceDir(root string) string { return filepath.Join(root, ".slicer", "slices") }

// refileSlices reads every slice file under root, keyed by ID. A root with no
// slices reads as empty.
func refileSlices(root string) (map[string]slicercli.Detail, error) {
	out := map[string]slicercli.Detail{}
	entries, err := os.ReadDir(refileSliceDir(root))
	if errors.Is(err, fs.ErrNotExist) {
		return out, nil
	}
	if err != nil {
		return nil, err
	}
	for _, e := range entries {
		id, ok := strings.CutSuffix(e.Name(), ".json")
		if !ok {
			continue
		}
		var d slicercli.Detail
		if err := refileReadJSON(filepath.Join(refileSliceDir(root), e.Name()), &d); err != nil {
			return nil, err
		}
		out[id] = d
	}
	return out, nil
}

// refileRecords reads every record file under root, keyed by number.
func refileRecords(root string) (map[int]adjcli.Record, error) {
	out := map[int]adjcli.Record{}
	entries, err := os.ReadDir(filepath.Join(root, refileStore))
	if errors.Is(err, fs.ErrNotExist) {
		return out, nil
	}
	if err != nil {
		return nil, err
	}
	for _, e := range entries {
		n, err := strconv.Atoi(strings.SplitN(e.Name(), "-", 2)[0])
		if err != nil {
			continue
		}
		var rec adjcli.Record
		if err := refileReadJSON(filepath.Join(root, refileStore, e.Name()), &rec); err != nil {
			return nil, err
		}
		out[n] = rec
	}
	return out, nil
}

func refileReadJSON(path string, v any) error {
	b, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	return json.Unmarshal(b, v)
}

func refileSaveSlice(root string, d slicercli.Detail) error {
	return refileSaveJSON(filepath.Join(refileSliceDir(root), d.ID+".json"), d)
}

// refileSetJSONField sets key inside the object object of the JSON file at path,
// so a test can change a field the fake's structs do not hold.
func refileSetJSONField(t *testing.T, path, object, key string, value any) {
	t.Helper()
	var doc map[string]any
	if err := refileReadJSON(path, &doc); err != nil {
		t.Fatal(err)
	}
	fields, ok := doc[object].(map[string]any)
	if !ok {
		t.Fatalf("%s has no %s object", path, object)
	}
	fields[key] = value
	if err := refileSaveJSON(path, doc); err != nil {
		t.Fatal(err)
	}
}

func refileSaveJSON(path string, v any) error {
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return os.WriteFile(path, append(b, '\n'), 0o644)
}

// refileSliceNumber is the number of a slice ID such as S12, or -1.
func refileSliceNumber(id string) int {
	n, err := strconv.Atoi(strings.TrimPrefix(id, "S"))
	if err != nil || !strings.HasPrefix(id, "S") {
		return -1
	}
	return n
}

// refileNeedsTracking is the error slicer gives for a root with no .slicer folder,
// and adj for one with no .adjudicate.json (the real CLIs, S1821).
func refileNeedsTracking(root, name string) error {
	if _, err := os.Stat(filepath.Join(root, name)); err != nil {
		return fmt.Errorf("no %s in %s", name, root)
	}
	return nil
}

func (refileFake) Items(_ context.Context, root string) ([]slicercli.Item, error) {
	if err := refileNeedsTracking(root, ".slicer"); err != nil {
		return nil, err
	}
	dets, err := refileSlices(root)
	if err != nil {
		return nil, err
	}
	var items []slicercli.Item
	for _, d := range dets {
		// The list is read without the keys Fields does not decode, so the show
		// comparison in refuseChanges is the one that sees them (S1821).
		it := d.Item
		it.Fields.Other = nil
		items = append(items, it)
	}
	sort.Slice(items, func(i, j int) bool { return refileSliceNumber(items[i].ID) < refileSliceNumber(items[j].ID) })
	return items, nil
}

func (refileFake) Detail(_ context.Context, root, id string) (*slicercli.Detail, error) {
	dets, err := refileSlices(root)
	if err != nil {
		return nil, err
	}
	d, ok := dets[id]
	if !ok {
		return nil, fmt.Errorf("no item %s", id)
	}
	return &d, nil
}

func (refileFake) Goals(_ context.Context, root string) (*slicercli.Goals, error) {
	if err := refileNeedsTracking(root, ".slicer"); err != nil {
		return nil, err
	}
	var g slicercli.Goals
	err := refileReadJSON(filepath.Join(root, ".slicer", "goals.json"), &g)
	if errors.Is(err, fs.ErrNotExist) {
		return &g, nil
	}
	if err != nil {
		return nil, err
	}
	return &g, nil
}

func (refileFake) Records(_ context.Context, root string) ([]adjcli.Record, error) {
	if err := refileNeedsTracking(root, ".adjudicate.json"); err != nil {
		return nil, err
	}
	recs, err := refileRecords(root)
	if err != nil {
		return nil, err
	}
	var out []adjcli.Record
	for _, r := range recs {
		out = append(out, r)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out, nil
}

func (refileFake) File(_ context.Context, root string, s RefileSlice) (string, error) {
	dets, err := refileSlices(root)
	if err != nil {
		return "", err
	}
	top := 0
	for id := range dets {
		top = maxInt(top, refileSliceNumber(id))
	}
	id := fmt.Sprintf("S%d", top+1)
	status := "open"
	if s.Parked {
		status = "parked"
	}
	var lead []string
	if s.Lead != "" {
		lead = []string{s.Lead}
	}
	d := slicercli.Detail{
		Item: slicercli.Item{ID: id, Title: s.Title, ShortTitle: s.ShortTitle, Status: status, HasSlice: true,
			Fields: slicercli.Fields{Key: s.Key, Size: s.Size, ReleaseTarget: s.ReleaseTarget, Wave: s.Wave, Flags: s.Flags,
				Importance: s.Importance, Urgency: s.Urgency, Effort: s.Effort}},
		Slice: &slicercli.Spec{ID: id, Title: s.Title, Lead: lead, Boundary: s.Boundary, Sections: s.Sections},
	}
	return id, refileSaveSlice(root, d)
}

func (refileFake) Update(_ context.Context, root, id string, u RefileUpdate) error {
	dets, err := refileSlices(root)
	if err != nil {
		return err
	}
	d, ok := dets[id]
	if !ok {
		return fmt.Errorf("no item %s", id)
	}
	if u.Title != nil {
		d.Title, d.Slice.Title = *u.Title, *u.Title
	}
	if u.ShortTitle != nil {
		d.ShortTitle = *u.ShortTitle
	}
	if u.DependsOn != nil {
		d.DependsOn = *u.DependsOn
	}
	if u.Parent != nil {
		d.Parent = *u.Parent
	}
	if u.DiscoveredFrom != nil {
		d.Fields.DiscoveredFrom = *u.DiscoveredFrom
	}
	if u.Lead != nil {
		d.Slice.Lead = []string{*u.Lead}
	}
	if u.Boundary != nil {
		d.Slice.Boundary = *u.Boundary
	}
	for _, sec := range u.Sections {
		for i := range d.Slice.Sections {
			if d.Slice.Sections[i].Heading == sec.Heading {
				d.Slice.Sections[i].Body = sec.Body
			}
		}
	}
	return refileSaveSlice(root, d)
}

func (refileFake) Note(_ context.Context, root, id, text string) error {
	dets, err := refileSlices(root)
	if err != nil {
		return err
	}
	d, ok := dets[id]
	if !ok {
		return fmt.Errorf("no item %s", id)
	}
	d.Notes = append(d.Notes, "**2026-12-16** — "+text)
	return refileSaveSlice(root, d)
}

func (refileFake) Render(context.Context, string) error { return nil }

func (refileFake) Ask(_ context.Context, root string, spec adjcli.AskSpec) (int, error) {
	recs, err := refileRecords(root)
	if err != nil {
		return 0, err
	}
	top := 0
	for n := range recs {
		top = maxInt(top, n)
	}
	rec := adjcli.Record{ID: top + 1, Title: spec.Title, Status: "open", Key: spec.Key, Context: spec.Context, Refs: spec.Refs, Tags: spec.Tags, AskedBy: spec.By}
	for _, o := range spec.Options {
		rec.Options = append(rec.Options, adjcli.Option{Label: o.Label, Summary: o.Summary, Tradeoffs: o.Tradeoffs})
	}
	if spec.Recommend != "" || spec.Reasoning != "" {
		rec.Recommendation = &adjcli.Recommendation{Label: spec.Recommend, Reasoning: spec.Reasoning}
	}
	return rec.ID, refileSaveJSON(refileRecordPath(root, rec.ID, rec.Key), rec)
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

func refileRecordPath(root string, n int, key string) string {
	return filepath.Join(root, refileStore, fmt.Sprintf("%04d-%s.md", n, strings.ReplaceAll(key, ".", "-")))
}

// refileDetail is a slice with the given sections and no lead or boundary.
func refileDetail(id, title, key, status string, sections ...slicercli.Section) slicercli.Detail {
	return slicercli.Detail{
		Item:  slicercli.Item{ID: id, Title: title, Status: status, HasSlice: true, Fields: slicercli.Fields{Key: key, Importance: 2, Urgency: 2, Size: "S"}},
		Slice: &slicercli.Spec{ID: id, Title: title, Sections: sections},
	}
}

// refileRecord is an adj record with a context and no options.
func refileRecord(n int, title, key, status string) adjcli.Record {
	return adjcli.Record{ID: n, Title: title, Key: key, Status: status, Context: "Context of " + title + ".", AskedBy: "Tester"}
}

// refileRepos is a project with a bare origin. P is the main checkout, and B is
// a clone that stands for another machine. The base commit holds one slice
// (S8), a goals file and one decided record (adj 1).
type refileRepos struct {
	t            *testing.T
	origin, P, B string
	deps         Deps
}

func newRefileRepos(t *testing.T) *refileRepos {
	return newRefileReposWith(t, "", true)
}

// newRefileReposWith is newRefileRepos with the main checkout in folder sub of
// the repository. When tracked is false the base commit holds no tracking state:
// no .slicer folder and no .adjudicate.json (S1821).
func newRefileReposWith(t *testing.T, sub string, tracked bool) *refileRepos {
	t.Helper()
	parallel(t)
	root := t.TempDir()
	repo := filepath.Join(root, "p")
	r := &refileRepos{t: t, origin: filepath.Join(root, "origin.git"), P: filepath.Join(repo, sub)}
	gitRun(t, root, "init", "-q", "--bare", "-b", "main", r.origin)
	gitRun(t, root, "init", "-q", "-b", "main", repo)
	gitRun(t, repo, "remote", "add", "origin", r.origin)
	if tracked {
		writeFile(t, filepath.Join(r.P, ".adjudicate.json"), "{\"store\":\"decisions\"}\n")
		refileWriteSlice(t, r.P, refileDetail("S8", "Base item", "base-key", "open", slicercli.Section{Heading: "Why", Body: "Base why."}))
		refileWriteRecord(t, r.P, refileRecord(1, "Base question", "base.q", "decided"))
		refileWriteGoals(t, r.P, "Base goal.")
	}
	gitRun(t, repo, "add", "-A")
	gitRun(t, repo, "commit", "-q", "--allow-empty", "-m", "base")
	gitRun(t, repo, "push", "-q", "-u", "origin", "main")
	clone := filepath.Join(root, "b")
	gitRun(t, root, "clone", "-q", r.origin, clone)
	r.B = filepath.Join(clone, sub)
	r.deps = Deps{GitBin: "git", Now: func() time.Time { return refileNow }, Landings: &Landings{}, RefileTools: refileFake{}}
	return r
}

// local runs edit in the main checkout and commits what it wrote on main.
func (r *refileRepos) local(msg string, edit func(dir string)) {
	r.t.Helper()
	edit(r.P)
	gitRun(r.t, r.P, "add", "-A")
	gitRun(r.t, r.P, "commit", "-q", "-m", msg)
}

// origin runs edit in the clone B, then commits and pushes what it wrote.
func (r *refileRepos) originCommit(msg string, edit func(dir string)) {
	r.t.Helper()
	edit(r.B)
	gitRun(r.t, r.B, "add", "-A")
	gitRun(r.t, r.B, "commit", "-q", "-m", msg)
	gitRun(r.t, r.B, "push", "-q", "origin", "main")
}

// refileWriteSlice writes a slice file under dir, without committing it.
func refileWriteSlice(t *testing.T, dir string, d slicercli.Detail) {
	t.Helper()
	if err := refileSaveSlice(dir, d); err != nil {
		t.Fatal(err)
	}
}

func refileWriteRecord(t *testing.T, dir string, rec adjcli.Record) {
	t.Helper()
	if err := refileSaveJSON(refileRecordPath(dir, rec.ID, rec.Key), rec); err != nil {
		t.Fatal(err)
	}
}

func refileWriteGoals(t *testing.T, dir, goal string) {
	t.Helper()
	g := slicercli.Goals{Goals: goal}
	if err := refileSaveJSON(filepath.Join(dir, ".slicer", "goals.json"), g); err != nil {
		t.Fatal(err)
	}
}

// refileSliceAt reads slice id from the checkout at dir.
func refileSliceAt(t *testing.T, dir, id string) slicercli.Detail {
	t.Helper()
	dets, err := refileSlices(dir)
	if err != nil {
		t.Fatal(err)
	}
	d, ok := dets[id]
	if !ok {
		t.Fatalf("no slice %s in %s", id, dir)
	}
	return d
}

// refileBackups lists the backup branches of the main checkout.
func (r *refileRepos) backups() string {
	return gitRun(r.t, r.P, "branch", "--list", "ork-refile-backup-*")
}

func TestRefileRefilesLocalOnlyItemsUnderFreshIDs(t *testing.T) {
	r := newRefileRepos(t)
	r.originCommit("origin files", func(dir string) {
		refileWriteSlice(t, dir, refileDetail("S9", "Origin item", "origin-key", "open", slicercli.Section{Heading: "Why", Body: "Origin why."}))
		refileWriteRecord(t, dir, refileRecord(2, "Origin question", "origin.q", "open"))
	})
	originMain := gitRun(t, r.origin, "rev-parse", "main")
	r.local("local files", func(dir string) {
		local := refileDetail("S9", "Local item", "local-key", "open", slicercli.Section{Heading: "Why", Body: "Local why."})
		local.Slice.Lead = []string{"Local lead."}
		local.Slice.Boundary = "**Not in this slice:** none."
		local.Fields.Size, local.Fields.ReleaseTarget, local.Fields.Importance, local.Fields.Flags = "M", "v1.4", 3, []string{"keep"}
		local.Notes = []string{"**2026-12-10** — first local note"}
		refileWriteSlice(t, dir, local)
		refileWriteSlice(t, dir, refileDetail("S10", "Parked local", "parked-key", "parked", slicercli.Section{Heading: "Why", Body: "Parked why."}))
		refileWriteRecord(t, dir, refileRecord(2, "Local question", "local.q", "open"))
	})
	oldHead := gitRun(t, r.P, "rev-parse", "HEAD")

	res, err := Refile(context.Background(), r.deps, r.P)
	if err != nil {
		t.Fatal(err)
	}
	if !res.Clash {
		t.Fatal("no clash found, want one: S9 and adj 2 were added on both sides")
	}
	if want := []RefiledItem{{Old: "S9", New: "S10"}, {Old: "S10", New: "S11"}}; !reflect.DeepEqual(res.Refiled, want) {
		t.Errorf("refiled slices = %+v, want %+v", res.Refiled, want)
	}
	if want := []RefiledItem{{Old: "adj 2", New: "adj 3"}}; !reflect.DeepEqual(res.Asks, want) {
		t.Errorf("refiled asks = %+v, want %+v", res.Asks, want)
	}
	if want := "ork-refile-backup-20261216-043007"; res.Backup != want {
		t.Errorf("backup = %q, want %q", res.Backup, want)
	}
	if got := gitRun(t, r.P, "rev-parse", res.Backup); got != oldHead {
		t.Errorf("backup branch holds %s, want the old HEAD %s", got, oldHead)
	}

	moved := refileSliceAt(t, r.P, "S10")
	if moved.Title != "Local item" || moved.Fields.Key != "local-key" || moved.Fields.Size != "M" || moved.Fields.ReleaseTarget != "v1.4" || moved.Fields.Importance != 3 {
		t.Errorf("refiled fields = %+v, want the local title, key, size, release target and importance", moved)
	}
	if len(moved.Fields.Flags) != 1 || moved.Fields.Flags[0] != "keep" {
		t.Errorf("refiled flags = %v, want [keep]", moved.Fields.Flags)
	}
	if moved.Slice == nil || len(moved.Slice.Sections) != 1 || moved.Slice.Sections[0].Body != "Local why." {
		t.Errorf("refiled sections = %+v, want the local Why", moved.Slice)
	}
	if moved.Slice.Lead == nil || moved.Slice.Lead[0] != "Local lead." || moved.Slice.Boundary != "**Not in this slice:** none." {
		t.Errorf("refiled lead %v boundary %q, want the local ones", moved.Slice.Lead, moved.Slice.Boundary)
	}
	if n := len(moved.Notes); n != 2 || moved.Notes[0] != "**2026-12-16** — Originally written 2026-12-10: first local note" || !strings.Contains(moved.Notes[1], "Refiled from local S9") {
		t.Errorf("refiled notes = %q, want the carried note and a note naming S9", moved.Notes)
	}
	if got := refileSliceAt(t, r.P, "S11"); got.Status != "parked" || got.Title != "Parked local" {
		t.Errorf("refiled parked slice = %s %q, want parked Parked local", got.Status, got.Title)
	}
	if got := refileSliceAt(t, r.P, "S9"); got.Title != "Origin item" || got.Fields.Key != "origin-key" {
		t.Errorf("origin's S9 = %q key %q, want its own item", got.Title, got.Fields.Key)
	}
	if got, want := gitRun(t, r.P, "show", "HEAD:.slicer/slices/S9.json"), gitRun(t, r.origin, "show", "main:.slicer/slices/S9.json"); got != want {
		t.Errorf("origin's S9 file changed:\n%s", got)
	}
	ask := refileRecordAt(t, r.P, 3)
	if ask.Title != "Local question" || ask.Key != "local.q" || ask.Status != "open" || !strings.Contains(ask.Context, "Refiled from local adj 2") {
		t.Errorf("refiled ask = %+v, want the local question with a note of its old number", ask)
	}
	if got := gitRun(t, r.P, "rev-parse", "origin/main"); got != originMain {
		t.Errorf("origin/main = %s, want %s", got, originMain)
	}
	if n := gitRun(t, r.P, "rev-list", "--count", "origin/main..HEAD"); n != "1" {
		t.Errorf("main is ahead of origin by %s commits, want one tracking commit", n)
	}
	for _, f := range strings.Split(gitRun(t, r.P, "show", "--name-only", "--pretty=format:", "HEAD"), "\n") {
		if !strings.HasPrefix(f, ".slicer/") && !strings.HasPrefix(f, refileStore+"/") {
			t.Errorf("the tracking commit holds %s, which is not a tracking file", f)
		}
	}
}

// refileRecordAt reads adj record n from the checkout at dir.
func refileRecordAt(t *testing.T, dir string, n int) adjcli.Record {
	t.Helper()
	recs, err := refileRecords(dir)
	if err != nil {
		t.Fatal(err)
	}
	rec, ok := recs[n]
	if !ok {
		t.Fatalf("no record %d in %s", n, dir)
	}
	return rec
}

func TestRefileRewritesLinksToRefiledIDs(t *testing.T) {
	r := newRefileRepos(t)
	r.originCommit("origin files", func(dir string) {
		refileWriteSlice(t, dir, refileDetail("S9", "Origin mentions S10", "origin-key", "open"))
		refileWriteRecord(t, dir, refileRecord(2, "Origin question", "origin.q", "open"))
	})
	r.local("local files", func(dir string) {
		first := refileDetail("S9", "Needs S10", "dep-key", "open", slicercli.Section{Heading: "Why", Body: "Refers to S9 and adj 2. S123 is another item."})
		first.DependsOn = []string{"S10"}
		first.Notes = []string{"**2026-12-10** — follows S10"}
		refileWriteSlice(t, dir, first)
		second := refileDetail("S10", "Follows S10 and S100", "follow-key", "open")
		second.Parent, second.Fields.DiscoveredFrom = "S9", "S9"
		refileWriteSlice(t, dir, second)
		ask := refileRecord(2, "Which of S9 or S10?", "local.q", "open")
		ask.Context = "Question about S9 and S10."
		ask.Refs = []string{"S9"}
		ask.Options = []adjcli.Option{{Label: "A", Summary: "Use S10"}}
		ask.Recommendation = &adjcli.Recommendation{Label: "A", Reasoning: "Because S10 is cheap."}
		refileWriteRecord(t, dir, ask)
	})

	if _, err := Refile(context.Background(), r.deps, r.P); err != nil {
		t.Fatal(err)
	}

	first := refileSliceAt(t, r.P, "S10")
	if first.Title != "Needs S11" || !reflect.DeepEqual(first.DependsOn, []string{"S11"}) {
		t.Errorf("refiled S9 = %q depends on %v, want Needs S11 depending on [S11]", first.Title, first.DependsOn)
	}
	if len(first.Slice.Sections) != 1 {
		t.Fatalf("refiled S9 has %d sections, want 1", len(first.Slice.Sections))
	}
	if got := first.Slice.Sections[0].Body; got != "Refers to S10 and adj 3. S123 is another item." {
		t.Errorf("section Why = %q, want the new IDs and S123 unchanged", got)
	}
	if n := len(first.Notes); n != 2 || first.Notes[0] != "**2026-12-16** — Originally written 2026-12-10: follows S11" || !strings.Contains(first.Notes[1], "Refiled from local S9") {
		t.Errorf("notes = %q, want the rewritten note and a note that keeps S9", first.Notes)
	}
	second := refileSliceAt(t, r.P, "S11")
	if second.Title != "Follows S11 and S100" || second.Parent != "S10" || second.Fields.DiscoveredFrom != "S10" {
		t.Errorf("refiled S10 = %q parent %q discovered-from %q, want S11 links to S10", second.Title, second.Parent, second.Fields.DiscoveredFrom)
	}
	ask := refileRecordAt(t, r.P, 3)
	if ask.Context != "Question about S10 and S11.\n\nRefiled from local adj 2." || !reflect.DeepEqual(ask.Refs, []string{"S10"}) {
		t.Errorf("ask context %q refs %v, want the new IDs and the note of the old number", ask.Context, ask.Refs)
	}
	if ask.Title != "Which of S10 or S11?" || ask.Options[0].Summary != "Use S11" || ask.Recommendation.Reasoning != "Because S11 is cheap." {
		t.Errorf("ask title %q option %q reasoning %q, want the new IDs", ask.Title, ask.Options[0].Summary, ask.Recommendation.Reasoning)
	}
	if got := refileSliceAt(t, r.P, "S9"); got.Title != "Origin mentions S10" {
		t.Errorf("origin's S9 title = %q, want it unchanged", got.Title)
	}
}

func TestRefileCarriesAddedNotes(t *testing.T) {
	r := newRefileRepos(t)
	r.originCommit("origin files", func(dir string) {
		refileWriteSlice(t, dir, refileDetail("S9", "Origin item", "origin-key", "open"))
		origin := refileDetail("S11", "Origin shared", "shared-key", "open", slicercli.Section{Heading: "Why", Body: "Origin why."})
		origin.Notes = []string{"**2026-12-10** — same note"}
		refileWriteSlice(t, dir, origin)
	})
	r.local("local files", func(dir string) {
		base := refileSliceAt(t, dir, "S8")
		base.Notes = []string{"**2026-12-10** — local note on base"}
		refileWriteSlice(t, dir, base)
		refileWriteSlice(t, dir, refileDetail("S9", "Local item", "local-key", "open"))
		shared := refileDetail("S10", "Local shared", "shared-key", "open", slicercli.Section{Heading: "Why", Body: "Local why."})
		shared.Notes = []string{"**2026-12-10** — local shared note", "**2026-12-10** — same note"}
		refileWriteSlice(t, dir, shared)
	})

	res, err := Refile(context.Background(), r.deps, r.P)
	if err != nil {
		t.Fatal(err)
	}
	if want := []RefiledItem{{Old: "S9", New: "S12"}, {Old: "S10", New: "S11", Existing: true}}; !reflect.DeepEqual(res.Refiled, want) {
		t.Errorf("refiled = %+v, want %+v", res.Refiled, want)
	}
	count := 0
	for _, n := range refileSliceAt(t, r.P, "S8").Notes {
		if n == "**2026-12-16** — Originally written 2026-12-10: local note on base" {
			count++
		}
	}
	if count != 1 {
		t.Errorf("origin's S8 holds the local note %d times, want once with its original date", count)
	}
	shared := refileSliceAt(t, r.P, "S11")
	if got := shared.Slice.Sections[0].Body; got != "Origin why." {
		t.Errorf("origin's shared section = %q, want it not overwritten", got)
	}
	wantNotes := []string{"**2026-12-10** — same note", "**2026-12-16** — Originally written 2026-12-10: local shared note"}
	if !reflect.DeepEqual(shared.Notes, wantNotes) {
		t.Errorf("origin's shared notes = %q, want %q: a note origin holds is not added again", shared.Notes, wantNotes)
	}
	items, err := refileFake{}.Items(context.Background(), r.P)
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 4 {
		t.Errorf("origin's copy holds %d items after the refile, want 4: the matched local slice was filed again", len(items))
	}
}

func TestRefileRefusalsChangeNothing(t *testing.T) {
	cases := []struct {
		name, cause string
		local       func(t *testing.T, r *refileRepos) string
	}{
		{"code file", "main.go, which is not a tracking file", func(t *testing.T, r *refileRepos) string {
			r.local("code", func(dir string) { writeFile(t, filepath.Join(dir, "main.go"), "package main\n") })
			return gitRun(t, r.P, "rev-parse", "--short", "HEAD")
		}},
		{"decided record", "local adj 2 is decided", func(t *testing.T, r *refileRepos) string {
			r.local("decided", func(dir string) {
				rec := refileRecord(2, "Local question", "local.q", "decided")
				rec.Decision = "yes"
				refileWriteRecord(t, dir, rec)
			})
			return ""
		}},
		{"rejected record", "local adj 2 is rejected", func(t *testing.T, r *refileRepos) string {
			r.local("rejected", func(dir string) { refileWriteRecord(t, dir, refileRecord(2, "Local question", "local.q", "rejected")) })
			return ""
		}},
		{"edited section", "S8", func(t *testing.T, r *refileRepos) string {
			r.local("edit S8", func(dir string) {
				base := refileSliceAt(t, dir, "S8")
				base.Slice.Sections[0].Body = "Changed why."
				refileWriteSlice(t, dir, base)
			})
			return ""
		}},
		{"changed goal", "goals", func(t *testing.T, r *refileRepos) string {
			r.local("goal", func(dir string) { refileWriteGoals(t, dir, "A new goal.") })
			return ""
		}},
		{"done slice that origin's key also holds", "local S9 is done", func(t *testing.T, r *refileRepos) string {
			r.local("done", func(dir string) {
				refileWriteSlice(t, dir, refileDetail("S9", "Local item", "origin-key", "done"))
			})
			return ""
		}},
		{"decided record that origin's key also holds", "local adj 2 is decided", func(t *testing.T, r *refileRepos) string {
			r.local("decided", func(dir string) {
				if err := os.Remove(refileRecordPath(dir, 2, "local.q")); err != nil {
					t.Fatal(err)
				}
				rec := refileRecord(2, "Local question", "origin.q", "decided")
				rec.Decision = "yes"
				refileWriteRecord(t, dir, rec)
			})
			return ""
		}},
		{"edited field the fake does not hold", "S8", func(t *testing.T, r *refileRepos) string {
			r.local("trees", func(dir string) {
				refileSetJSONField(t, filepath.Join(refileSliceDir(dir), "S8.json"), "fields", "trees", []string{"internal/x"})
			})
			return ""
		}},
		{"uncommitted tracking file", "uncommitted tracking files", func(t *testing.T, r *refileRepos) string {
			refileWriteSlice(t, r.P, refileDetail("S12", "Untracked", "untracked-key", "open"))
			return ""
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			r := newRefileRepos(t)
			r.originCommit("origin files", func(dir string) {
				refileWriteSlice(t, dir, refileDetail("S9", "Origin item", "origin-key", "open"))
				refileWriteRecord(t, dir, refileRecord(2, "Origin question", "origin.q", "open"))
			})
			r.local("local clash", func(dir string) {
				refileWriteSlice(t, dir, refileDetail("S9", "Local item", "local-key", "open"))
				refileWriteRecord(t, dir, refileRecord(2, "Local question", "local.q", "open"))
			})
			short := tc.local(t, r)
			head := gitRun(t, r.P, "rev-parse", "HEAD")
			status := gitRun(t, r.P, "status", "--porcelain")
			branches := gitRun(t, r.P, "branch")

			_, err := Refile(context.Background(), r.deps, r.P)
			var refused *RefileRefused
			if !errors.As(err, &refused) {
				t.Fatalf("error %v, want a *RefileRefused", err)
			}
			if joined := strings.Join(refused.Causes, "; "); !strings.Contains(joined, tc.cause) || (short != "" && !strings.Contains(joined, short)) {
				t.Errorf("causes %q, want them to name %q and %q", joined, tc.cause, short)
			}
			if got := gitRun(t, r.P, "rev-parse", "HEAD"); got != head {
				t.Errorf("HEAD moved to %s", got)
			}
			if got := gitRun(t, r.P, "status", "--porcelain"); got != status {
				t.Errorf("the tree changed: %q, was %q", got, status)
			}
			if got := gitRun(t, r.P, "branch"); got != branches {
				t.Errorf("the branch list changed: %q, was %q", got, branches)
			}
			if got := r.backups(); got != "" {
				t.Errorf("a backup branch was made: %s", got)
			}
		})
	}
}

func TestRefileRewritesRefsToMatchedAdjRecords(t *testing.T) {
	r := newRefileRepos(t)
	r.originCommit("origin files", func(dir string) {
		refileWriteSlice(t, dir, refileDetail("S9", "Origin item", "origin-key", "open"))
		refileWriteRecord(t, dir, refileRecord(2, "Origin question", "origin.q", "open"))
		refileWriteRecord(t, dir, refileRecord(3, "Origin shared question", "shared.q", "open"))
	})
	r.local("local files", func(dir string) {
		refileWriteSlice(t, dir, refileDetail("S9", "Local item", "local-key", "open"))
		refileWriteRecord(t, dir, refileRecord(2, "Local shared question", "shared.q", "open"))
		later := refileRecord(3, "Later question", "later.q", "open")
		later.Context = "Depends on adj 2."
		refileWriteRecord(t, dir, later)
	})

	res, err := Refile(context.Background(), r.deps, r.P)
	if err != nil {
		t.Fatal(err)
	}
	want := []RefiledItem{{Old: "adj 2", New: "adj 3", Existing: true}, {Old: "adj 3", New: "adj 4"}}
	if !reflect.DeepEqual(res.Asks, want) {
		t.Errorf("asks = %+v, want %+v", res.Asks, want)
	}
	if len(res.Unlinked) != 0 {
		t.Errorf("unlinked = %v, want none: adj 2 is origin's adj 3", res.Unlinked)
	}
	if got := refileRecordAt(t, r.P, 4).Context; got != "Depends on adj 3.\n\nRefiled from local adj 3." {
		t.Errorf("ask context %q, want it to name origin's adj 3", got)
	}
}

func TestRefileRunsInASubfolderOfTheRepository(t *testing.T) {
	r := newRefileReposWith(t, "sub", true)
	r.originCommit("origin files", func(dir string) {
		refileWriteSlice(t, dir, refileDetail("S9", "Origin item", "origin-key", "open"))
	})
	r.local("local files", func(dir string) {
		refileWriteSlice(t, dir, refileDetail("S9", "Local item", "local-key", "open"))
	})

	res, err := Refile(context.Background(), r.deps, r.P)
	if err != nil {
		t.Fatal(err)
	}
	if want := []RefiledItem{{Old: "S9", New: "S10"}}; !reflect.DeepEqual(res.Refiled, want) {
		t.Errorf("refiled = %+v, want %+v", res.Refiled, want)
	}
	if got := refileSliceAt(t, r.P, "S10").Title; got != "Local item" {
		t.Errorf("S10 = %q, want the local item", got)
	}
}

// A project with no .slicer folder and no .adjudicate.json in its base commit
// still refiles a clash; the reads of the missing stores are skipped, not run.
func TestRefileProjectWithoutTrackingStores(t *testing.T) {
	r := newRefileReposWith(t, "", false)
	r.originCommit("origin files", func(dir string) {
		refileWriteSlice(t, dir, refileDetail("S9", "Origin item", "origin-key", "open"))
	})
	r.local("local files", func(dir string) {
		refileWriteSlice(t, dir, refileDetail("S9", "Local item", "local-key", "open"))
	})

	res, err := Refile(context.Background(), r.deps, r.P)
	if err != nil {
		t.Fatal(err)
	}
	if want := []RefiledItem{{Old: "S9", New: "S10"}}; !reflect.DeepEqual(res.Refiled, want) {
		t.Errorf("refiled = %+v, want %+v", res.Refiled, want)
	}
}

// refileWritingFake writes an untracked tracking file into dir during the third
// read of the refile, the origin snapshot, which is the last read before it acts.
type refileWritingFake struct {
	refileFake
	t     *testing.T
	dir   string
	reads *int
}

func (f refileWritingFake) Goals(ctx context.Context, root string) (*slicercli.Goals, error) {
	*f.reads++
	if *f.reads == 3 {
		refileWriteSlice(f.t, f.dir, refileDetail("S12", "Untracked", "untracked-key", "open"))
	}
	return f.refileFake.Goals(ctx, root)
}

func TestRefileStopsWhenATrackingFileAppearsDuringTheReads(t *testing.T) {
	r := newRefileRepos(t)
	r.originCommit("origin files", func(dir string) {
		refileWriteSlice(t, dir, refileDetail("S9", "Origin item", "origin-key", "open"))
	})
	r.local("local files", func(dir string) {
		refileWriteSlice(t, dir, refileDetail("S9", "Local item", "local-key", "open"))
	})
	reads := 0
	r.deps.RefileTools = refileWritingFake{t: t, dir: r.P, reads: &reads}
	head := gitRun(t, r.P, "rev-parse", "HEAD")

	_, err := Refile(context.Background(), r.deps, r.P)
	var refused *RefileRefused
	if !errors.As(err, &refused) || !strings.Contains(strings.Join(refused.Causes, "; "), "uncommitted tracking files") {
		t.Fatalf("error %v, want a refusal for the uncommitted tracking file", err)
	}
	if got := gitRun(t, r.P, "rev-parse", "HEAD"); got != head {
		t.Errorf("HEAD moved to %s", got)
	}
	if got := r.backups(); got != "" {
		t.Errorf("a backup branch was made: %s", got)
	}
}

// A checkout that is not on main, or has no upstream, is refused before the
// refile plans anything, even when main clashes with origin (S1821).
func TestRefileRefusesACheckoutOffMainOrWithoutUpstream(t *testing.T) {
	cases := []struct {
		name, cause string
		setup       func(dir string)
	}{
		{"side branch", "the main checkout is not on main", func(dir string) {
			gitRun(t, dir, "checkout", "-q", "-b", "side")
		}},
		{"detached HEAD", "the main checkout is not on main", func(dir string) {
			gitRun(t, dir, "checkout", "-q", "--detach")
		}},
		{"no upstream", "main has no upstream", func(dir string) {
			gitRun(t, dir, "branch", "--unset-upstream")
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			r := newRefileRepos(t)
			r.originCommit("origin files", func(dir string) {
				refileWriteSlice(t, dir, refileDetail("S9", "Origin item", "origin-key", "open"))
			})
			r.local("local files", func(dir string) {
				refileWriteSlice(t, dir, refileDetail("S9", "Local item", "local-key", "open"))
			})
			tc.setup(r.P)
			head := gitRun(t, r.P, "rev-parse", "HEAD")

			_, err := Refile(context.Background(), r.deps, r.P)
			var refused *RefileRefused
			if !errors.As(err, &refused) || !strings.Contains(strings.Join(refused.Causes, "; "), tc.cause) {
				t.Fatalf("error %v, want a refusal that says %q", err, tc.cause)
			}
			if got := gitRun(t, r.P, "rev-parse", "HEAD"); got != head {
				t.Errorf("HEAD moved to %s", got)
			}
			if got := r.backups(); got != "" {
				t.Errorf("a backup branch was made: %s", got)
			}
		})
	}
}

// ork:passes-on-base
// The test asserts that nothing happens, so it stays green on a stub.
func TestRefileWithoutClashDoesNothing(t *testing.T) {
	cases := []struct {
		name   string
		origin func(dir string)
		local  func(dir string)
	}{
		{"only ahead", nil, func(dir string) {
			refileWriteSlice(t, dir, refileDetail("S9", "Local item", "local-key", "open"))
		}},
		{"only behind", func(dir string) {
			refileWriteSlice(t, dir, refileDetail("S9", "Origin item", "origin-key", "open"))
		}, nil},
		{"diverged with no shared ID", func(dir string) {
			refileWriteSlice(t, dir, refileDetail("S10", "Origin item", "origin-key", "open"))
		}, func(dir string) {
			refileWriteSlice(t, dir, refileDetail("S9", "Local item", "local-key", "open"))
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			r := newRefileRepos(t)
			if tc.origin != nil {
				r.originCommit("origin files", tc.origin)
			}
			if tc.local != nil {
				r.local("local files", tc.local)
			}
			head := gitRun(t, r.P, "rev-parse", "HEAD")
			res, err := Refile(context.Background(), r.deps, r.P)
			if err != nil {
				t.Fatal(err)
			}
			if res.Clash || res.Backup != "" || len(res.Refiled) != 0 || len(res.Asks) != 0 {
				t.Errorf("result %+v, want no clash and nothing refiled", res)
			}
			if got := gitRun(t, r.P, "rev-parse", "HEAD"); got != head {
				t.Errorf("HEAD moved to %s", got)
			}
			if got := r.backups(); got != "" {
				t.Errorf("a backup branch was made: %s", got)
			}
		})
	}
}
