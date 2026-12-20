// SPDX-License-Identifier: GPL-3.0-or-later

package engine

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"

	"github.com/squalor-xyz/ork/internal/adjcli"
	"github.com/squalor-xyz/ork/internal/feedbackinbox"
	"github.com/squalor-xyz/ork/internal/registry"
	"github.com/squalor-xyz/ork/internal/runrec"
	"github.com/squalor-xyz/ork/internal/slicercli"
)

// Tool feedback (S387, *proposed*; adj 410-414). Every entry is staged in the
// feedback inbox (S2098, *proposed*; adj 1315): staging writes to no repository.
// An accepted item is published by PublishFeedback. The functions here hold no
// state: the engine calls them and keeps the outcome on the entry.

// ToolFeedbackSlug turns a tool name into the slug of its key and title: lower
// case, every rune outside [a-z0-9-] becomes "-", trimmed of "-". A name with
// nothing left is "tool".
func ToolFeedbackSlug(tool string) string {
	slug := strings.Map(func(r rune) rune {
		if r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || r == '-' {
			return r
		}
		return '-'
	}, strings.ToLower(tool))
	if slug = strings.Trim(slug, "-"); slug == "" {
		return "tool"
	}
	return slug
}

// ToolFeedbackKey is the stable filing identity of an entry, which a repeat in
// the same run or in a later run shares (adj 414): `tool-feedback-SLUG-HASH`,
// HASH the first 8 hex digits of the sha256 of the slug, the kind and the
// proposal (lower case, white space folded to one space), joined by NUL.
func ToolFeedbackKey(tool, kind, proposal string) string {
	slug := ToolFeedbackSlug(tool)
	norm := strings.ToLower(strings.Join(strings.Fields(proposal), " "))
	sum := sha256.Sum256([]byte(slug + "\x00" + kind + "\x00" + norm))
	return "tool-feedback-" + slug + "-" + hex.EncodeToString(sum[:])[:8]
}

// FeedbackTarget is where an entry is filed: the project, the slice title, and
// the item to pass as --discovered-from (empty in another project, which has no
// such item).
type FeedbackTarget struct {
	Project        registry.Project
	Title          string
	DiscoveredFrom string
}

// harnessToolSlugs lists the tool slugs that belong to a role's harness (adj
// 1016, feedback.unregistered-tool). They are routed to ork.
var harnessToolSlugs = []string{"bash", "read", "edit", "write", "grep", "glob", "adj", "sandbox", "allowlist"}

// harnessTool reports whether slug is a role harness tool (S1331; adj 1016).
func harnessTool(slug string) bool {
	return slices.Contains(harnessToolSlugs, slug)
}

// ToolFeedbackTarget picks the project an entry is filed in (adj 412): the
// registered project that the tool's slug names, else the run's own project. In
// the run's own project the title names the tool unless the tool is that
// project, and the new slice is discovered from the run's item. S1331 (adj
// 1016, feedback.unregistered-tool, which refines adj 412 for harness tools): an entry whose tool slug is bash, read, edit, write, grep, glob, adj,
// sandbox or allowlist (a role harness tool) is filed in the registered ork
// project, with the title `SLUG: PROPOSAL` and no `--discovered-from`; when ork
// is the run's own project or is not registered, the rule above applies. lookup
// returns a registered project by slug; nil resolves nothing.
func ToolFeedbackTarget(own registry.Project, item string, lookup func(name string) (registry.Project, bool), f ToolFeedback) FeedbackTarget {
	slug := ToolFeedbackSlug(f.Tool)
	ownTool := slug == ToolFeedbackSlug(own.Name)
	if !ownTool && lookup != nil && harnessTool(slug) {
		if p, ok := lookup("ork"); ok && p.Name != own.Name && p.Path != own.Path {
			return FeedbackTarget{Project: p, Title: slug + ": " + f.Proposal}
		}
	}
	if !ownTool && lookup != nil {
		if p, ok := lookup(slug); ok && p.Name != own.Name && p.Path != own.Path {
			return FeedbackTarget{Project: p, Title: f.Proposal}
		}
	}
	t := FeedbackTarget{Project: own, Title: f.Proposal, DiscoveredFrom: item}
	if !ownTool {
		t.Title = slug + ": " + f.Proposal
	}
	return t
}

// ValidateToolFeedback checks an entry that does not come from a report line
// (S723, *proposed*; adj 768 feedback.entry-kinds). The tool, the proposal and
// the evidence are non-blank and on one line, the tool and the proposal hold no
// "|" (the evidence comes last in a report line, so it may), and the kind is
// friction, feature or deterministic-check. Each error names the field.
func ValidateToolFeedback(f ToolFeedback) error {
	for _, field := range []struct{ name, value string }{{"tool", f.Tool}, {"proposal", f.Proposal}, {"evidence", f.Evidence}} {
		if strings.TrimSpace(field.value) == "" {
			return fmt.Errorf("%s must not be blank", field.name)
		}
		if strings.ContainsAny(field.value, "\r\n") {
			return fmt.Errorf("%s must be on one line", field.name)
		}
		if field.name != "evidence" && strings.Contains(field.value, "|") {
			return fmt.Errorf("%s must not contain %q", field.name, "|")
		}
	}
	switch f.Kind {
	case "friction", ToolFeedbackAskKind, "deterministic-check":
		return nil
	}
	return fmt.Errorf("kind must be friction, feature or deterministic-check, not %q", f.Kind)
}

// ToolFeedbackResult is what staging one entry came to (S2098, *proposed*): its
// key; whether it is now staged in the inbox (Staged), or names a dropped entry
// (Dropped); the published item's id when the key already names one (Filed); the
// adj record that already holds the key (Asked, 0 when none); and the failure,
// if any.
type ToolFeedbackResult struct {
	Key     string
	Staged  bool
	Dropped bool
	Filed   string
	Asked   int
	Err     error
}

// ToolFeedbackAskKind is the kind that ork asks about in the target's adj instead
// of filing (S388, *proposed*; adj 415). Staging no longer asks; the kind still
// names the feature entries that adj holds from before S2098.
const ToolFeedbackAskKind = "feature"

// toolFeedbackAskPrefix starts the adj key of a tool feedback question; the
// filing key's own prefix is the same with "-" for ".".
const (
	toolFeedbackAskPrefix     = "tool-feedback."
	toolFeedbackFilePrefix    = "tool-feedback-"
	toolFeedbackFiledByPrefix = "Filed by: "
)

// toolFeedbackProposalPrefix starts the Proposal line of a question's context,
// which filing a decided question reads back.
const toolFeedbackProposalPrefix = "Proposal: "

// ToolFeedbackAskKey is the adj key of the question about an entry: its filing
// key with the first "-" after "tool-feedback" as ".", which fits an adj
// decision key (S388, *proposed*).
func ToolFeedbackAskKey(filingKey string) string {
	return toolFeedbackAskPrefix + strings.TrimPrefix(filingKey, toolFeedbackFilePrefix)
}

// ToolFeedbackSource is where entries came from: a run (RunID) or a spec check
// of SpecItems, which has no run (S389, *proposed*; adj 417). With neither, it
// is a session outside a run (S723, *proposed*). Log names an entry of a
// tool's feedback log instead (S726, *proposed*), for example `slicer feedback
// log, entry at AT`; it wins over the other two.
type ToolFeedbackSource struct {
	// By is the name given to ork feedback --by; when set, a person or an
	// orchestrator filed the entry with ork feedback, not a role in a run (S766).
	By        string
	RunID     string
	SpecItems []string
	Log       string
}

// outsideRun says whether the source is a session that has no run and no spec
// check.
func (s ToolFeedbackSource) outsideRun() bool {
	return s.RunID == "" && len(s.SpecItems) == 0
}

// where names the source in the text of a slice or a question.
func (s ToolFeedbackSource) where() string {
	if s.Log != "" {
		return s.Log
	}
	if s.outsideRun() {
		return "a session outside a run"
	}
	if s.RunID == "" {
		return "spec check of " + strings.Join(s.SpecItems, ", ")
	}
	return "ork run " + s.RunID
}

// ToolFeedbackDecidedFile says whether a decided adj record is a tool feedback
// question that was answered "file".
func ToolFeedbackDecidedFile(rec adjcli.Record) bool {
	return strings.HasPrefix(rec.Key, toolFeedbackAskPrefix) && rec.Decision == "file"
}

// FeedbackLogProposal splits the text of a feedback log entry (S726,
// *proposed*; adj 780): the proposal is its first non-empty line, trimmed, and
// the evidence is the rest of the text, trimmed. Text with no non-empty line
// has neither.
func FeedbackLogProposal(text string) (proposal, evidence string) {
	lines := strings.Split(text, "\n")
	for i, line := range lines {
		if strings.TrimSpace(line) != "" {
			return strings.TrimSpace(line), strings.TrimSpace(strings.Join(lines[i+1:], "\n"))
		}
	}
	return "", ""
}

// feedbackLogKind maps the kind of a slicer feedback log entry to the kind of
// its tool feedback entry: bug is friction; friction, feature and
// deterministic-check stay. Any other kind is not ok.
func feedbackLogKind(kind string) (string, bool) {
	switch kind {
	case "bug", "friction":
		return "friction", true
	case ToolFeedbackAskKind, "deterministic-check":
		return kind, true
	}
	return "", false
}

// FeedbackLogKey is the filing key of an entry of slicer's feedback log (S726,
// *proposed*): the key of tool slicer, the entry's kind (bug as friction) and
// the proposal. An unknown kind or a text with no proposal is not ok. The
// stored key wins when present and starts with "tool-feedback-" (S1122).
func FeedbackLogKey(e slicercli.FeedbackEntry) (key string, ok bool) {
	kind, ok := feedbackLogKind(e.Kind)
	if !ok {
		return "", false
	}
	proposal, _ := FeedbackLogProposal(e.Text)
	if proposal == "" {
		return "", false
	}
	if strings.HasPrefix(e.Key, "tool-feedback-") {
		return e.Key, true
	}
	return ToolFeedbackKey("slicer", kind, proposal), true
}

// adjRecordsByKey reads the adj records of project p by key. A project without adj
// and a failed list give nil, which holds no key.
func adjRecordsByKey(ctx context.Context, d Deps, p registry.Project) map[string]adjcli.Record {
	if !p.Adj {
		return nil
	}
	records, err := d.Adj.List(ctx, p.Path, "")
	if err != nil {
		return nil
	}
	held := make(map[string]adjcli.Record, len(records))
	for _, rec := range records {
		held[rec.Key] = rec
	}
	return held
}

// stageEntry stages one entry of target t, which came from src, and sets what the
// inbox says on out. A nil inbox stages nothing and says so.
func stageEntry(d Deps, t FeedbackTarget, own registry.Project, item string, src ToolFeedbackSource, f ToolFeedback, key string, out *ToolFeedbackResult) {
	if d.Inbox == nil {
		out.Err = errors.New("feedback inbox: this daemon has no inbox")
		return
	}
	e := feedbackinbox.Entry{Key: key, Tool: ToolFeedbackSlug(f.Tool), Kind: f.Kind, Proposal: f.Proposal,
		Project: t.Project.Name, Title: t.Title, DiscoveredFrom: t.DiscoveredFrom}
	s := feedbackinbox.Source{Role: f.Role, Project: own.Name, Run: src.RunID, SpecItems: src.SpecItems,
		By: src.By, Log: src.Log, Item: item, Evidence: f.Evidence}
	got, err := d.Inbox.Stage(e, s, func(title, other string) bool { return similarTitles(title, other, nearDuplicateMin) })
	if err != nil {
		out.Err = fmt.Errorf("feedback inbox: %w", err)
		return
	}
	switch got.State {
	case feedbackinbox.StateDropped:
		out.Dropped = true
	case feedbackinbox.StatePublished:
		out.Filed = got.PublishedID
	default:
		out.Staged = true
	}
}

// StageToolFeedback stages each entry in the feedback inbox and returns one result
// per entry, in order (S2098, *proposed*; adj 1315, 1316). It runs no pull, no
// slicer write and no adj ask, and writes no repository. The target is resolved
// as ToolFeedbackTarget does. An entry whose target uses adj, and whose ask key
// adj already holds, is not staged: its result names the record. A failed adj
// list stages anyway. The item and src say where the entries came from: a run,
// or a spec check (S389, *proposed*), whose item is its one item or empty.
func StageToolFeedback(ctx context.Context, d Deps, own registry.Project, item string, src ToolFeedbackSource, entries []ToolFeedback) []ToolFeedbackResult {
	out := make([]ToolFeedbackResult, len(entries))
	held := map[string]map[string]adjcli.Record{} // adj records by key, per target path
	for i, f := range entries {
		key := f.Key
		if key == "" {
			key = ToolFeedbackKey(f.Tool, f.Kind, f.Proposal)
		}
		out[i].Key = key
		t := ToolFeedbackTarget(own, item, d.Project, f)
		if t.Project.Adj {
			records, ok := held[t.Project.Path]
			if !ok {
				records = adjRecordsByKey(ctx, d, t.Project)
				held[t.Project.Path] = records
			}
			if rec, ok := records[ToolFeedbackAskKey(key)]; ok {
				out[i].Asked = rec.ID
				continue
			}
		}
		stageEntry(d, t, own, item, src, f, key, &out[i])
	}
	return out
}

// StageFeedbackLog stages each entry of slicer's feedback log (S726, *proposed*;
// adj 778-780; S2098, adj 1323). An entry whose key adj holds is not staged: its
// result names the record. A bad kind or an empty text is that entry's Err, and
// the entries after it are still staged. A failed adj list stages nothing and
// returns the error, so a held entry is never staged. The entries have no run and
// no ask. A project without adj, or no entries, reads and stages nothing.
func StageFeedbackLog(ctx context.Context, d Deps, p registry.Project, entries []slicercli.FeedbackEntry) ([]ToolFeedbackResult, error) {
	if len(entries) == 0 {
		return nil, nil
	}
	var held map[string]adjcli.Record
	if p.Adj {
		records, err := d.Adj.List(ctx, p.Path, "")
		if err != nil {
			return nil, fmt.Errorf("adj list in %s: %w", p.Name, err)
		}
		held = make(map[string]adjcli.Record, len(records))
		for _, rec := range records {
			held[rec.Key] = rec
		}
	}
	out := make([]ToolFeedbackResult, len(entries))
	for i, e := range entries {
		key, ok := FeedbackLogKey(e)
		if !ok {
			if strings.TrimSpace(e.Text) == "" {
				out[i].Err = fmt.Errorf("feedback log entry at %s has no text", e.At)
			} else {
				out[i].Err = fmt.Errorf("feedback log entry at %s has kind %q, not friction, bug, feature or deterministic-check", e.At, e.Kind)
			}
			continue
		}
		out[i].Key = key
		if rec, ok := held[ToolFeedbackAskKey(key)]; ok {
			out[i].Asked = rec.ID
			continue
		}
		kind, _ := feedbackLogKind(e.Kind)
		proposal, evidence := FeedbackLogProposal(e.Text)
		tool := "slicer"
		if e.Tool != "" {
			tool = e.Tool
		}
		f := ToolFeedback{Role: "feedback log", Tool: tool, Kind: kind, Proposal: proposal, Evidence: evidence}
		src := ToolFeedbackSource{Log: "slicer feedback log, entry at " + e.At}
		stageEntry(d, FeedbackTarget{Project: p, Title: proposal}, p, e.Item, src, f, key, &out[i])
	}
	return out, nil
}

// sourceOf is the source of an inbox source, for the text a publish writes.
func sourceOf(s feedbackinbox.Source) ToolFeedbackSource {
	return ToolFeedbackSource{By: s.By, RunID: s.Run, SpecItems: s.SpecItems, Log: s.Log}
}

// StagedWhy is the Why section of an item published from the inbox (S2098,
// *proposed*). It has one paragraph for each source, in the form of
// toolFeedbackWhy, so the slice reads on its own.
func StagedWhy(e feedbackinbox.Entry) string {
	head := "## " + e.Title + "\n\n### Why\n\n"
	parts := make([]string, 0, len(e.Sources))
	for _, s := range e.Sources {
		f := ToolFeedback{Role: s.Role, Tool: e.Tool, Kind: e.Kind, Proposal: e.Proposal, Evidence: s.Evidence}
		body := toolFeedbackWhy(FeedbackTarget{Title: e.Title}, f, registry.Project{Name: s.Project}, s.Item, sourceOf(s))
		parts = append(parts, strings.TrimRight(strings.TrimPrefix(body, head), "\n"))
	}
	return head + strings.Join(parts, "\n\n") + "\n"
}

// StagedRepeatNote is the note an open slice of the tool gets when an item from
// the inbox repeats it (S2098, *proposed*). It names the newest source.
func StagedRepeatNote(e feedbackinbox.Entry) string {
	if len(e.Sources) == 0 {
		return "repeat tool feedback: " + e.Proposal
	}
	s := e.Sources[len(e.Sources)-1]
	f := ToolFeedback{Role: s.Role, Tool: e.Tool, Kind: e.Kind, Proposal: e.Proposal, Evidence: s.Evidence}
	return repeatNote(registry.Project{Name: s.Project}, s.Item, sourceOf(s), f)
}

// FileDecidedToolFeedback publishes the slice for a tool feedback question that
// was decided "file", in project p (S388, *proposed*; adj 415, 416; S2098,
// adj 1325). The title is the context's Proposal line, the slicer key is the
// filing key the adj key stands for, and the first ref is the item it was
// discovered from. It writes through PublishFeedback, so a dirty or unready
// checkout writes nothing and the caller tries again on the next fetch. It never
// decides the record. stateDir is ork's state directory.
func FileDecidedToolFeedback(ctx context.Context, d Deps, stateDir string, p registry.Project, rec adjcli.Record) (PublishResult, error) {
	title := ""
	for _, line := range strings.Split(rec.Context, "\n") {
		if rest, ok := strings.CutPrefix(strings.TrimSpace(line), strings.TrimSpace(toolFeedbackProposalPrefix)); ok {
			title = strings.TrimSpace(rest)
			break
		}
	}
	if title == "" {
		return PublishResult{}, fmt.Errorf("adj #%d has no Proposal line in its context", rec.ID)
	}
	key := toolFeedbackFilePrefix + strings.TrimPrefix(rec.Key, toolFeedbackAskPrefix)
	from := ""
	if len(rec.Refs) > 0 {
		from = rec.Refs[0]
	}
	source := "A role proposed this as tool feedback"
	for _, line := range strings.Split(rec.Context, "\n") {
		line = strings.TrimSpace(line)
		if name, ok := strings.CutPrefix(line, toolFeedbackFiledByPrefix); ok {
			source = "Filed with ork feedback by " + strings.TrimSpace(name)
			break
		}
		if strings.HasPrefix(line, "Log: ") {
			source = "Taken from the slicer feedback log"
		}
	}
	why := fmt.Sprintf("## %s\n\n### Why\n\n%s, and adj #%d was decided to file it:\n\n%s\n", title, source, rec.ID, rec.Context)
	tool := ""
	if m := toolFeedbackKeyPattern.FindStringSubmatch(key); m != nil {
		tool = m[1]
	}
	return PublishFeedback(ctx, d, p, stateDir, PublishRequest{Key: key, Tool: tool, Title: title, DiscoveredFrom: from,
		Why: why, Repeat: fmt.Sprintf("repeat tool feedback: adj #%d was decided to file it: %s", rec.ID, title)})
}

// toolFeedbackWhy is the Why section of a filed entry. It names the role, the
// run, the project, the item and the evidence, so that the slice reads on its
// own in a project that has no link to the run.
func toolFeedbackWhy(t FeedbackTarget, f ToolFeedback, own registry.Project, item string, src ToolFeedbackSource) string {
	itemText := "item " + item
	if src.outsideRun() && item == "" {
		itemText = "no item" // S723, *proposed*
	}
	who := "The " + f.Role + " reported this"
	if src.By != "" {
		who = src.By + " filed this with ork feedback"
	}
	return fmt.Sprintf("## %s\n\n### Why\n\n%s as tool feedback (%s) on %s in %s, project %s, %s:\n\n%s\n\nEvidence: %s\n",
		t.Title, who, f.Kind, f.Tool, src.where(), own.Name, itemText, f.Proposal, f.Evidence)
}

// isToolFeedbackHash says whether s is the 8-digit lower case hex hash of a
// filing key (adj 414).
func isToolFeedbackHash(s string) bool {
	if len(s) != 8 {
		return false
	}
	for _, r := range s {
		if !(r >= '0' && r <= '9' || r >= 'a' && r <= 'f') {
			return false
		}
	}
	return true
}

// repeatedSlice returns the open slice of the target that repeats an entry in
// other words (adj 1159, feedback.dedupe-similar), with the entry's key and
// title. It is an item of the entry's tool (its key is the tool's filing key
// prefix and an 8-digit hash), not done or retired, with a title similar by the
// possible-duplicate rule (adj 1224, feedback.match-bar). An item that holds
// the entry's exact key, whatever its status, means no match, so the exact-key
// path of adj 414 stays as it is. The first match in list order wins.
func repeatedSlice(items []slicercli.Item, tool, key, title string) (string, bool) {
	if slices.ContainsFunc(items, func(it slicercli.Item) bool { return it.Fields.Key == key }) {
		return "", false
	}
	prefix := toolFeedbackFilePrefix + ToolFeedbackSlug(tool) + "-"
	for _, it := range items {
		if it.Status == "done" || it.Status == "retired" {
			continue
		}
		hash, ok := strings.CutPrefix(it.Fields.Key, prefix)
		if !ok || !isToolFeedbackHash(hash) {
			continue
		}
		if similarTitles(title, it.Title, nearDuplicateMin) {
			return it.ID, true
		}
	}
	return "", false
}

// repeatNote is the note on the open slice that an entry repeats. It names the
// kind, role, run, project, item, proposal and evidence of the repeat, so the
// slice shows where the repeat came from (adj 1159).
func repeatNote(own registry.Project, item string, src ToolFeedbackSource, f ToolFeedback) string {
	where := "no item"
	if item != "" {
		where = "item " + item
	}
	return fmt.Sprintf("repeat tool feedback (%s) from %s in %s, project %s, %s: %s. Evidence: %s", f.Kind, f.Role, src.where(), own.Name, where, f.Proposal, f.Evidence)
}

// FeedbackGroup is one keeper and the likely duplicates it absorbs (S1823,
// *proposed*; adj 1226-1230).
type FeedbackGroup struct {
	Keeper     slicercli.Item
	Duplicates []slicercli.Item
}

// toolFeedbackKeyPattern matches a filing key, `tool-feedback-SLUG-HASH`, with
// an 8 hex digit HASH (adj 414). Its first group is the slug of the tool.
var toolFeedbackKeyPattern = regexp.MustCompile(`^tool-feedback-([a-z0-9-]+)-[0-9a-f]{8}$`)

// consolidateCandidate is an open tool-feedback slice with its tool's slug.
type consolidateCandidate struct {
	item slicercli.Item
	slug string
}

// ConsolidateGroups groups the likely duplicate open tool-feedback slices of
// each tool (S1823, *proposed*; adj 1226-1230). Candidates are the open items
// whose key is a tool-feedback key. They are taken in keeper order: the most
// notes first, then the lowest number (adj 1228). Each still ungrouped
// candidate takes every ungrouped candidate of its tool that matches it directly
// (adj 1230, no chaining). Two titles match by the word-set Jaccard index of
// nearDuplicateMin, or by the near-title rule (adj 1227). A candidate that
// takes none makes no group. Groups come in keeper order.
func ConsolidateGroups(items []slicercli.Item) []FeedbackGroup {
	var cands []consolidateCandidate
	for _, it := range items {
		m := toolFeedbackKeyPattern.FindStringSubmatch(it.Fields.Key)
		if m != nil && it.Status == "open" {
			cands = append(cands, consolidateCandidate{item: it, slug: m[1]})
		}
	}
	slices.SortFunc(cands, func(a, b consolidateCandidate) int {
		if d := len(b.item.Notes) - len(a.item.Notes); d != 0 {
			return d
		}
		switch {
		case idBefore(a.item.ID, b.item.ID):
			return -1
		case idBefore(b.item.ID, a.item.ID):
			return 1
		}
		return 0
	})
	taken := make([]bool, len(cands))
	var groups []FeedbackGroup
	for i, keeper := range cands {
		if taken[i] {
			continue
		}
		var g FeedbackGroup
		for j := i + 1; j < len(cands); j++ {
			other := cands[j]
			if taken[j] || other.slug != keeper.slug || !titlesMatch(keeper.item.Title, other.item.Title) {
				continue
			}
			taken[j] = true
			g.Duplicates = append(g.Duplicates, other.item)
		}
		if len(g.Duplicates) == 0 {
			continue
		}
		taken[i] = true
		g.Keeper = keeper.item
		groups = append(groups, g)
	}
	return groups
}

// titlesMatch says whether two slice titles are likely duplicates (adj 1227):
// the Jaccard rule of nearDuplicateMin, or the near-title rule of adj 920.
func titlesMatch(a, b string) bool {
	return similarTitles(a, b, nearDuplicateMin) || titleNearlyMatches(a, b)
}

// idBefore orders slice IDs by number, so that S99 comes before S100. IDs
// without a number compare as text.
func idBefore(a, b string) bool {
	x, y := splitNumbered(a), splitNumbered(b)
	if x.ok && y.ok && x.prefix == y.prefix {
		return x.n < y.n
	}
	return a < b
}

// ApplyFeedbackGroup confirms one group of ConsolidateGroups (S1823, *proposed*;
// adj 1226, 1228). It retires each duplicate in order with slicer, reason
// `duplicate of KEEPER (ork feedback consolidate)`, and passes no force, so
// slicer's own guards stand. Then, when at least one was retired, it writes one
// note on the keeper that lists them. It stops at the first failed retire and
// still notes the keeper for the ones retired before it. Errors name the failed
// slice and the retired ones.
func ApplyFeedbackGroup(ctx context.Context, d Deps, w runrec.Writer, root string, g FeedbackGroup) error {
	keeper := g.Keeper.ID
	var retired []slicercli.Item
	var retireErr error
	failed := ""
	for _, dup := range g.Duplicates {
		if err := d.Slicer.Retire(ctx, w, root, dup.ID, "duplicate of "+keeper+" (ork feedback consolidate)"); err != nil {
			retireErr, failed = err, dup.ID
			break
		}
		retired = append(retired, dup)
	}
	var noteErr error
	if len(retired) > 0 {
		parts := make([]string, len(retired))
		for i, dup := range retired {
			parts[i] = dup.ID + " (" + dup.Title + ")"
		}
		noteErr = d.Slicer.Note(ctx, w, root, keeper, "absorbed duplicate tool feedback: "+strings.Join(parts, "; "))
	}
	ids := make([]string, len(retired))
	for i, dup := range retired {
		ids[i] = dup.ID
	}
	list := strings.Join(ids, ", ")
	switch {
	case retireErr == nil && noteErr == nil:
		return nil
	case retireErr == nil:
		return fmt.Errorf("retired %s into %s, but its note failed: slicer note: %w", list, keeper, noteErr)
	case len(retired) == 0:
		return fmt.Errorf("slicer retire %s: %w", failed, retireErr)
	case noteErr == nil:
		return fmt.Errorf("slicer retire %s: %w; retired %s into %s", failed, retireErr, list, keeper)
	default:
		return fmt.Errorf("slicer retire %s: %w; retired %s into %s, but its note failed: slicer note: %v", failed, retireErr, list, keeper, noteErr)
	}
}

// fileToolFeedback stages the entries that a report newly added to the run and
// keeps each outcome on its entry (S2098, *proposed*). Tool feedback is advisory:
// a failure is written on the entry as file_error and the run goes on, so nothing
// is returned. Staging writes to no repository, so no landing or filing lock is
// held.
func (e *Engine) fileToolFeedback(added []ToolFeedback) {
	if len(added) == 0 {
		return
	}
	rec := e.run.Snapshot()
	results := StageToolFeedback(context.Background(), e.d, e.proj, rec.Item, ToolFeedbackSource{RunID: rec.ID}, added)
	now := e.d.now()
	e.run.Update(func(rr *runrec.Record) {
		for _, res := range results {
			for i := range rr.ToolFeedback {
				if rr.ToolFeedback[i].Key != res.Key {
					continue
				}
				rr.ToolFeedback[i].Staged = res.Staged
				switch {
				case res.Err != nil:
					rr.ToolFeedback[i].FileError = res.Err.Error()
				case res.Asked != 0:
					rr.ToolFeedback[i].Asked, rr.ToolFeedback[i].FileError = res.Asked, ""
				case res.Filed != "":
					rr.ToolFeedback[i].Filed, rr.ToolFeedback[i].FiledAt, rr.ToolFeedback[i].FileError = res.Filed, now, ""
				case res.Staged, res.Dropped:
					rr.ToolFeedback[i].FileError = ""
				}
			}
		}
	})
}
