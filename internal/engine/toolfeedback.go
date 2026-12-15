// SPDX-License-Identifier: GPL-3.0-or-later

package engine

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/squalor-xyz/ork/internal/adjcli"
	"github.com/squalor-xyz/ork/internal/registry"
	"github.com/squalor-xyz/ork/internal/runrec"
	"github.com/squalor-xyz/ork/internal/slicercli"
)

// Tool feedback filing (S387, *proposed*; adj 410-414). A role's tool feedback
// entry of a safe kind is filed as an unscored slice, once per report, without
// asking the owner. The functions here hold no state: the engine calls them
// and keeps the outcome on the entry.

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

// ToolFeedbackSafe says whether ork files an entry of this kind on its own
// (adj 411, by kind). A feature request is asked in adj instead (S388).
func ToolFeedbackSafe(kind string) bool {
	return kind == "friction" || kind == "deterministic-check"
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

// ToolFeedbackResult is what filing one entry came to: its key, the filed
// item's id (empty when nothing was filed), whether the key already named it
// (S723, *proposed*), the adj record id of the question asked about it (0 when
// none was), the open items with a similar title, the done items with a
// similar title (S765, *proposed*), the failure, if any, and the warning of the
// pull before filing (S1644, adj 1110), set on the entry that triggered it.
type ToolFeedbackResult struct {
	Key      string
	Filed    string
	Existing bool
	Asked    int
	Near     []string
	Covered  []string // done items with a similar title (S765, *proposed*)
	Err      error
	Warning  string // the pull-before-filing warning, "" when none (S1644)
}

// ToolFeedbackAskKind is the kind that ork asks about in the target's adj
// instead of filing (S388, *proposed*; adj 415).
const ToolFeedbackAskKind = "feature"

// toolFeedbackAskPrefix starts the adj key of a tool feedback question; the
// filing key's own prefix is the same with "-" for ".".
const (
	toolFeedbackAskPrefix     = "tool-feedback."
	toolFeedbackFilePrefix    = "tool-feedback-"
	toolFeedbackFiledByPrefix = "Filed by: "
)

// ToolFeedbackAskKey is the adj key of the question about an entry: its filing
// key with the first "-" after "tool-feedback" as ".", which fits an adj
// decision key (S388, *proposed*).
func ToolFeedbackAskKey(filingKey string) string {
	return toolFeedbackAskPrefix + strings.TrimPrefix(filingKey, toolFeedbackFilePrefix)
}

// toolFeedbackAskTitleMax is the most runes of a question's title.
const toolFeedbackAskTitleMax = 120

// toolFeedbackAskSpec is the question about a feature entry: file or drop,
// with file recommended (adj 415). Its context starts with the proposal line,
// which filing on a decision reads back, and names the role, run, project,
// item and evidence, so the question reads on its own.
func toolFeedbackAskSpec(t FeedbackTarget, f ToolFeedback, own registry.Project, item string, src ToolFeedbackSource, key string) adjcli.AskSpec {
	title := []rune(fmt.Sprintf("Tool feedback (%s, %s): %s", f.Kind, ToolFeedbackSlug(f.Tool), f.Proposal))
	if len(title) > toolFeedbackAskTitleMax {
		title = title[:toolFeedbackAskTitleMax]
	}
	who := "Role: " + f.Role
	if src.By != "" {
		who = toolFeedbackFiledByPrefix + src.By
	}
	spec := adjcli.AskSpec{
		Title: string(title),
		Key:   ToolFeedbackAskKey(key),
		Context: fmt.Sprintf("%s%s\n%s\n%s\nProject: %s\nItem: %s\nEvidence: %s",
			toolFeedbackProposalPrefix, f.Proposal, who, src.contextLine(), own.Name, item, f.Evidence),
		Options: []adjcli.AskOption{
			{Label: "file", Summary: "ork files it as a slice in " + t.Project.Name},
			{Label: "drop", Summary: "not acted on"},
		},
		Recommend: "file",
		Reasoning: "A role proposed it; code cannot judge its cost.",
	}
	if src.By != "" {
		spec.Reasoning = "Filed with ork feedback by " + src.By + "; code cannot judge its cost."
	}
	if src.Log != "" {
		spec.Reasoning = "Taken from the slicer feedback log; code cannot judge its cost." // S726, *proposed*
	}
	if t.DiscoveredFrom != "" {
		spec.Refs = []string{t.DiscoveredFrom}
	}
	return spec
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

// contextLine is the line of a question's context that names the source.
func (s ToolFeedbackSource) contextLine() string {
	if s.Log != "" {
		return "Log: " + s.Log
	}
	if s.outsideRun() {
		return "Source: outside a run"
	}
	if s.RunID == "" {
		return "Spec check: " + strings.Join(s.SpecItems, ", ")
	}
	return "Run: " + s.RunID
}

// toolFeedbackProposalPrefix starts the first line of a question's context.
const toolFeedbackProposalPrefix = "Proposal: "

// askToolFeedback asks about one feature entry in its target project's adj. A
// target without adj, or a key adj already holds, asks nothing and is an error
// the caller keeps on the entry.
func askToolFeedback(ctx context.Context, d Deps, own registry.Project, item string, src ToolFeedbackSource, f ToolFeedback, key string) (int, error) {
	t := ToolFeedbackTarget(own, item, d.Project, f)
	if !t.Project.Adj {
		return 0, fmt.Errorf("%s does not use adj; not asked", t.Project.Name)
	}
	id, err := AskRecord(ctx, d, AskRecordConfig{Project: t.Project, Spec: toolFeedbackAskSpec(t, f, own, item, src, key)})
	if err != nil {
		return 0, fmt.Errorf("adj ask in %s: %w", t.Project.Name, err)
	}
	return id, nil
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

// AskFeedbackLog asks, in project p's adj, about each entry of slicer's feedback
// log that adj does not hold yet (S726, *proposed*; adj 778, 779, 780, 415).
// An entry is triaged once adj holds a record with its ask key, open, decided
// or closed, so a drop is never asked again; ork keeps no state of its own.
// Two entries with the same key are asked once. It returns one result per
// entry, in order: an entry that was asked has Asked; one that adj holds, or
// that an earlier entry of the call covers, has Existing; a bad kind or an
// empty text, or a failed ask, is that entry's Err and the entries after it
// are still asked. A project without adj, or no entries, asks and reads
// nothing; a failed list returns the error and asks nothing. It never decides
// a record, and passes no refs, as slicer stores an entry's item as written.
func AskFeedbackLog(ctx context.Context, d Deps, p registry.Project, entries []slicercli.FeedbackEntry) ([]ToolFeedbackResult, error) {
	if !p.Adj || len(entries) == 0 {
		return nil, nil
	}
	records, err := d.Adj.List(ctx, p.Path, "")
	if err != nil {
		return nil, fmt.Errorf("adj list in %s: %w", p.Name, err)
	}
	held := make(map[string]bool, len(records))
	for _, rec := range records {
		held[rec.Key] = true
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
		askKey := ToolFeedbackAskKey(key)
		if held[askKey] {
			out[i].Existing = true
			continue
		}
		held[askKey] = true
		kind, _ := feedbackLogKind(e.Kind)
		proposal, evidence := FeedbackLogProposal(e.Text)
		tool := "slicer"
		if e.Tool != "" {
			tool = e.Tool
		}
		f := ToolFeedback{Role: "feedback log", Tool: tool, Kind: kind, Proposal: proposal, Evidence: evidence}
		src := ToolFeedbackSource{Log: "slicer feedback log, entry at " + e.At}
		spec := toolFeedbackAskSpec(FeedbackTarget{Project: p, Title: proposal}, f, p, e.Item, src, key)
		id, err := AskRecord(ctx, d, AskRecordConfig{Project: p, Spec: spec})
		if err != nil {
			out[i].Err = fmt.Errorf("adj ask in %s: %w", p.Name, err)
			continue
		}
		out[i].Asked = id
	}
	return out, nil
}

// FileDecidedToolFeedback files the slice for a tool feedback question that
// was decided "file", in project p (S388, *proposed*; adj 415, 416). The title
// is the context's Proposal line, the slicer key is the filing key the adj key
// stands for, and the first ref is the item it was discovered from. A key
// slicer already holds returns the item it filed, which is not promoted
// again, so seeing the record twice files one slice. It never decides the
// record. An outline is written in dir. It returns the filed item's id.
func FileDecidedToolFeedback(ctx context.Context, d Deps, w runrec.Writer, dir string, p registry.Project, rec adjcli.Record) (string, error) {
	title := ""
	for _, line := range strings.Split(rec.Context, "\n") {
		if rest, ok := strings.CutPrefix(strings.TrimSpace(line), strings.TrimSpace(toolFeedbackProposalPrefix)); ok {
			title = strings.TrimSpace(rest)
			break
		}
	}
	if title == "" {
		return "", fmt.Errorf("adj #%d has no Proposal line in its context", rec.ID)
	}
	key := toolFeedbackFilePrefix + strings.TrimPrefix(rec.Key, toolFeedbackAskPrefix)
	from := ""
	if len(rec.Refs) > 0 {
		from = rec.Refs[0]
	}
	PullBeforeFiling(ctx, d, p.Path) // S1644, adj 1110: the filing goes on whatever it returns
	added, err := d.Slicer.Add(ctx, w, p.Path, title, from, key)
	if err != nil {
		return "", fmt.Errorf("slicer add in %s: %w", p.Name, err)
	}
	if !(added.Existing && added.HasSlice) {
		path := filepath.Join(dir, key+".md")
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
		if err := os.WriteFile(path, []byte(why), 0o600); err != nil {
			return "", fmt.Errorf("outline: %w", err)
		}
		if err := d.Slicer.Promote(ctx, w, p.Path, added.ID, path); err != nil {
			return "", fmt.Errorf("filed %s in %s, but its Why section failed: slicer promote: %w", added.ID, p.Name, err)
		}
	}
	return added.ID, nil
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

// FileToolFeedback files each entry of a safe kind as an unscored slice and
// returns one result per entry, in order. An entry of the kind feature is
// asked in its target's adj instead (askToolFeedback). It runs `slicer add TITLE --key KEY`
// in the target project, then `slicer promote` with a Why outline written in
// dir; an item that the key already names and that has its spec is not
// promoted again. Before it files or asks, an entry that repeats an open
// slice of its tool in other words gets a note on that slice instead, and is
// neither filed nor asked (adj 1159, 1224, 1225). A failure is the entry's
// result, never the call's: the entries that follow are still filed. d.Project
// resolves the registered projects. src says where the entries came from: a
// run, or a spec check (S389, *proposed*), whose item is its one item or empty.
func FileToolFeedback(ctx context.Context, d Deps, w runrec.Writer, dir string, own registry.Project, item string, src ToolFeedbackSource, entries []ToolFeedback) []ToolFeedbackResult {
	out := make([]ToolFeedbackResult, len(entries))
	pulled := map[string]bool{} // target paths already pulled in this call (S1644)
	for i, f := range entries {
		key := f.Key
		if key == "" {
			key = ToolFeedbackKey(f.Tool, f.Kind, f.Proposal)
		}
		out[i].Key = key
		if f.Kind != ToolFeedbackAskKind && !ToolFeedbackSafe(f.Kind) {
			continue
		}
		t := ToolFeedbackTarget(own, item, d.Project, f)
		if !pulled[t.Project.Path] {
			// Once per target project (S1644, adj 1110); the filing goes on
			// whatever the pull returns.
			pulled[t.Project.Path] = true
			out[i].Warning = PullBeforeFiling(ctx, d, t.Project.Path)
		}
		// Read after the pull, so an item filed earlier in this call is seen. A
		// failed list is no reason to stop: the entry goes on as it did before.
		if items, err := d.Slicer.ListAll(ctx, t.Project.Path); err == nil {
			if id, ok := repeatedSlice(items, f.Tool, key, t.Title); ok {
				if err := d.Slicer.Note(ctx, w, t.Project.Path, id, repeatNote(own, item, src, f)); err != nil {
					out[i].Err = fmt.Errorf("slicer note in %s: %w", t.Project.Name, err)
				} else {
					out[i].Filed, out[i].Existing = id, true
				}
				continue
			}
		}
		if f.Kind == ToolFeedbackAskKind {
			out[i].Asked, out[i].Err = askToolFeedback(ctx, d, own, item, src, f, key)
			continue
		}
		added, err := d.Slicer.Add(ctx, w, t.Project.Path, t.Title, t.DiscoveredFrom, key)
		if err != nil {
			out[i].Err = fmt.Errorf("slicer add in %s: %w", t.Project.Name, err)
			continue
		}
		if !(added.Existing && added.HasSlice) {
			path := filepath.Join(dir, key+".md")
			if err := os.WriteFile(path, []byte(toolFeedbackWhy(t, f, own, item, src)), 0o600); err != nil {
				out[i].Err = fmt.Errorf("outline: %w", err)
				continue
			}
			if err := d.Slicer.Promote(ctx, w, t.Project.Path, added.ID, path); err != nil {
				out[i].Err = fmt.Errorf("filed %s in %s, but its Why section failed: slicer promote: %w", added.ID, t.Project.Name, err)
				continue
			}
		}
		out[i].Filed, out[i].Existing = added.ID, added.Existing
		if !added.Existing {
			items, err := d.Slicer.List(ctx, t.Project.Path)
			if err != nil {
				out[i].Err = fmt.Errorf("near duplicates: slicer list in %s: %w", t.Project.Name, err)
				continue
			}
			out[i].Near = NearDuplicateTitles(t.Title, added.ID, items, nearDuplicateMin)
			if len(out[i].Near) > 0 {
				if err := d.Slicer.Note(ctx, w, t.Project.Path, added.ID, "possible duplicate of "+strings.Join(out[i].Near, ", ")); err != nil {
					out[i].Err = fmt.Errorf("near duplicates: slicer note in %s: %w", t.Project.Name, err)
				}
			}
			// Covered is the same list the done note names, including when that
			// note fails. It is not copied onto the run record (adj 647).
			out[i].Covered = NearDoneTitles(t.Title, added.ID, items, nearDuplicateMin)
			if len(out[i].Covered) > 0 {
				if err := d.Slicer.Note(ctx, w, t.Project.Path, added.ID, "possibly covered by done "+strings.Join(out[i].Covered, ", ")); err != nil && out[i].Err == nil {
					out[i].Err = fmt.Errorf("near duplicates: slicer note in %s: %w", t.Project.Name, err)
				}
			}
		}
	}
	return out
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

// fileToolFeedback files the entries that a report newly added to the run and
// keeps each outcome on its entry. Tool feedback is advisory: a failure is
// written on the entry as file_error and the run goes on, so nothing is
// returned. It holds fileMu, as filing a later finding does.
func (e *Engine) fileToolFeedback(added []ToolFeedback) {
	var acted []ToolFeedback
	for _, f := range added {
		if ToolFeedbackSafe(f.Kind) || f.Kind == ToolFeedbackAskKind {
			acted = append(acted, f)
		}
	}
	if len(acted) == 0 {
		return
	}
	e.fileMu.Lock()
	defer e.fileMu.Unlock()
	rec := e.run.Snapshot()
	results := FileToolFeedback(context.Background(), e.d, e.wr, e.run.Dir(), e.proj, rec.Item, ToolFeedbackSource{RunID: rec.ID}, acted)
	now := e.d.now()
	e.run.Update(func(rr *runrec.Record) {
		for _, res := range results {
			if res.Warning != "" {
				rr.FilingWarning = res.Warning // S1644: the last warning of the run
			}
			for i := range rr.ToolFeedback {
				if rr.ToolFeedback[i].Key != res.Key {
					continue
				}
				if res.Filed != "" {
					rr.ToolFeedback[i].Filed, rr.ToolFeedback[i].FiledAt, rr.ToolFeedback[i].Near = res.Filed, now, res.Near
				}
				switch {
				case res.Err != nil:
					rr.ToolFeedback[i].FileError = res.Err.Error()
				case res.Asked != 0:
					rr.ToolFeedback[i].Asked, rr.ToolFeedback[i].FileError = res.Asked, ""
				case res.Filed != "":
					rr.ToolFeedback[i].FileError = ""
				}
			}
		}
	})
}
