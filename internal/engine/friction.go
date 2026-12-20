// SPDX-License-Identifier: GPL-3.0-or-later

package engine

import (
	"context"
	"fmt"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/squalor-xyz/ork/internal/adjcli"
	"github.com/squalor-xyz/ork/internal/feedbackinbox"
	"github.com/squalor-xyz/ork/internal/registry"
	"github.com/squalor-xyz/ork/internal/runrec"
)

// Relay friction (S727, *proposed*; adj 772-775). The engine records each
// friction event in its run's record (runrec.FrictionEvent); the functions
// here fold events of many runs into counts and minutes and draft a shared
// tool feedback entry for a kind that repeats. They hold no state and read no
// file.

// The friction kinds, in the order a report lists them.
const (
	FrictionMergeConflict    = runrec.FrictionMergeConflict // a landing paused on merge conflicts
	FrictionStrayTracking    = runrec.FrictionStrayTracking // a landing stopped on uncommitted files in the main checkout
	FrictionUnclassifiedExit = "unclassified-exit"          // a role exited with the class unclassified
	FrictionRebuildWait      = runrec.FrictionRebuildWait   // a role start held for a daemon rebuild
	FrictionFlakyRetry       = "flaky-retry"                // a check that failed and passed on a retry
)

// FrictionKinds lists every kind in report order.
var FrictionKinds = []string{FrictionMergeConflict, FrictionStrayTracking, FrictionUnclassifiedExit, FrictionRebuildWait, FrictionFlakyRetry}

// The repeat rule (adj 774): a kind repeats when it happens FrictionRepeatPerDay
// times on one UTC date, or once with FrictionLongSeconds or more.
const (
	FrictionRepeatPerDay = 2
	FrictionLongSeconds  = 20 * 60
)

// FrictionEvent is one recorded event with the run it happened in.
type FrictionEvent struct {
	Kind    string    `json:"kind"`
	Run     string    `json:"run"`
	Item    string    `json:"item,omitempty"`
	At      time.Time `json:"at"`
	Seconds int       `json:"seconds"` // what the event cost; 0 when none was recorded
}

// FrictionTotal is the count and cost of one kind in all.
type FrictionTotal struct {
	Kind    string  `json:"kind"`
	Count   int     `json:"count"`
	Seconds int     `json:"seconds"`
	Minutes float64 `json:"minutes"`
}

// FrictionRunCount is the count and cost of one kind in one run.
type FrictionRunCount struct {
	Run     string  `json:"run"`
	Item    string  `json:"item,omitempty"`
	Kind    string  `json:"kind"`
	Count   int     `json:"count"`
	Seconds int     `json:"seconds"`
	Minutes float64 `json:"minutes"`
}

// FrictionDayCount is the count and cost of one kind on one UTC date.
type FrictionDayCount struct {
	Day     string  `json:"day"` // YYYY-MM-DD, UTC
	Kind    string  `json:"kind"`
	Count   int     `json:"count"`
	Seconds int     `json:"seconds"`
	Minutes float64 `json:"minutes"`
}

// FrictionDraft is a feedback entry in the shared format of `ork ai feedback`
// (S722): tool, kind, proposal, evidence and the filing key. Friction is the
// friction kind it is about and Runs the runs that make the kind repeat.
type FrictionDraft struct {
	Friction string   `json:"friction"`
	Tool     string   `json:"tool"`
	Kind     string   `json:"kind"`
	Proposal string   `json:"proposal"`
	Evidence string   `json:"evidence"`
	Key      string   `json:"key"`
	Runs     []string `json:"runs"`
	State    string   `json:"state,omitempty"`
	Where    string   `json:"where,omitempty"`
}

// FrictionDraftState is the word `ork stats --friction` prints for an adj
// record (S764, *proposed*). A nil record has not been asked. A decided
// record is `filed` or `dropped` for those labels, and `decided` for any
// other label. Any other status is printed as adj wrote it.
func FrictionDraftState(rec *adjcli.Record) string {
	if rec == nil {
		return "not asked"
	}
	switch rec.Status {
	case "open":
		return "open"
	case "closed":
		return "closed"
	case "decided":
		switch rec.Decision {
		case "file":
			return "filed"
		case "drop":
			return "dropped"
		default:
			return "decided"
		}
	default:
		return rec.Status
	}
}

// FrictionReport is the fold of a list of events.
type FrictionReport struct {
	Totals []FrictionTotal    `json:"totals"`
	Runs   []FrictionRunCount `json:"runs"`
	Days   []FrictionDayCount `json:"days"`
	Drafts []FrictionDraft    `json:"drafts"`
}

// frictionProposals is the one fixed proposal line of each kind. A proposal
// holds no pipe character: a feedback line splits on it.
var frictionProposals = map[string]string{
	FrictionMergeConflict:    "Stop landings from pausing the run on merge conflicts; merge the base branch earlier or resolve tracking-file conflicts without the owner",
	FrictionStrayTracking:    "Stop landings from waiting on uncommitted files in the main checkout; settle or commit them without the owner",
	FrictionUnclassifiedExit: "Classify role exits that end unclassified, so that each one retries or names its cause",
	FrictionRebuildWait:      "Shorten the wait for a daemon rebuild, or let held roles run on while it builds",
	FrictionFlakyRetry:       "Find and fix the flaky test that makes a check fail once and pass on the retry",
}

// FrictionProposal is the fixed proposal line of a kind, or "" for a name that
// is not a kind.
func FrictionProposal(kind string) string { return frictionProposals[kind] }

func kindOrder(kind string) int {
	for i, k := range FrictionKinds {
		if k == kind {
			return i
		}
	}
	return len(FrictionKinds)
}

// frictionDay is the UTC date of a time, YYYY-MM-DD (adj 774).
func frictionDay(t time.Time) string { return t.UTC().Format("2006-01-02") }

func minutesOf(seconds int) float64 { return float64(seconds) / 60 }

// AnnotateFrictionDrafts copies drafts and sets each one's state (S764, *proposed*;
// S2098). The state comes from the adj record of the draft's question first, when
// the target's adj holds one. Otherwise it is the draft's state in the feedback
// inbox: staged, dropped or filed (published). A draft in neither is not staged.
// It does not stage or file. project is the name the read asked for: empty
// means there is no own project, and the target is the registered project the
// draft's tool names. found is false when that name is not registered.
func AnnotateFrictionDrafts(ctx context.Context, d Deps, project string, own registry.Project, found bool, drafts []FrictionDraft) ([]FrictionDraft, error) {
	out := append([]FrictionDraft(nil), drafts...)
	if len(out) == 0 {
		return out, nil
	}
	for i, dr := range out {
		state, where, err := frictionDraftState(ctx, d, project, own, found, dr)
		if err != nil {
			return nil, err
		}
		out[i].State, out[i].Where = state, where
	}
	return out, nil
}

// frictionDraftState is the state and the where line of one draft (see
// AnnotateFrictionDrafts).
func frictionDraftState(ctx context.Context, d Deps, project string, own registry.Project, found bool, dr FrictionDraft) (string, string, error) {
	target, unresolved, ok := frictionDraftTarget(d, project, own, found, dr)
	if ok && target.Adj {
		ask := ToolFeedbackAskKey(dr.Key)
		w := runrec.Writer{Now: d.now, Sleep: d.Sleep, Backoff: d.Backoff}
		state, rec, err := d.Adj.CheckRecord(ctx, w, target.Path, ask)
		if err != nil {
			return "", "", err
		}
		if state != "not found" && rec != nil {
			st := FrictionDraftState(rec)
			where := ""
			if st == "open" {
				where = fmt.Sprintf("Needs you in ork status, adj inbox --root %s, key %s", target.Path, ask)
			}
			return st, where, nil
		}
	}
	if d.Inbox != nil {
		e, held, err := d.Inbox.Get(dr.Key)
		if err != nil {
			return "", "", err
		}
		if held {
			switch e.State {
			case feedbackinbox.StateStaged:
				return "staged", "ork feedback inbox", nil
			case feedbackinbox.StateDropped:
				return "dropped", "", nil
			case feedbackinbox.StatePublished:
				return "filed", "", nil
			}
		}
	}
	if !ok {
		return "not staged", unresolved, nil
	}
	return "not staged", "the daemon stages this when a friction event next changes", nil
}

// frictionDraftTarget is the project whose adj holds a draft's question.
// ok is false when there is no project to read, and unresolved is the where
// line for that draft.
func frictionDraftTarget(d Deps, project string, own registry.Project, found bool, dr FrictionDraft) (registry.Project, string, bool) {
	if project == "" {
		slug := ToolFeedbackSlug(dr.Tool)
		if d.Project != nil {
			if p, ok := d.Project(slug); ok {
				return p, "", true
			}
		}
		return registry.Project{}, "no registered project named " + slug, false
	}
	if !found {
		return registry.Project{}, "no registered project named " + project, false
	}
	f := ToolFeedback{Role: dr.Tool, Tool: dr.Tool, Kind: dr.Kind, Proposal: dr.Proposal, Evidence: dr.Evidence, Key: dr.Key}
	return ToolFeedbackTarget(own, "", d.Project, f).Project, "", true
}

// StageFrictionDrafts stages each draft in the feedback inbox (S727; adj 773,
// adj 774; S2098, adj 1321). The target is the registered project named by the
// draft's tool, else own. A key that adj holds is not staged: its result names
// the record. A repeated draft is one staged entry. It returns one result per
// draft, and the owner accepts a staged draft like any other item.
func StageFrictionDrafts(ctx context.Context, d Deps, own registry.Project, drafts []FrictionDraft) []ToolFeedbackResult {
	out := make([]ToolFeedbackResult, len(drafts))
	for i, dr := range drafts {
		f := ToolFeedback{Role: dr.Tool, Tool: dr.Tool, Kind: dr.Kind, Proposal: dr.Proposal, Evidence: dr.Evidence, Key: dr.Key}
		out[i] = StageToolFeedback(ctx, d, own, "", ToolFeedbackSource{RunID: strings.Join(dr.Runs, ", ")}, []ToolFeedback{f})[0]
	}
	return out
}

// FoldFriction counts events per kind, per run and kind, and per UTC date and
// kind, adds up the seconds of each as minutes, and drafts one entry for each
// kind that repeats. Events are taken oldest first; an event with no recorded
// duration adds 0. The input is not changed.
func FoldFriction(events []FrictionEvent) FrictionReport {
	sorted := append([]FrictionEvent(nil), events...)
	sort.SliceStable(sorted, func(i, j int) bool { return sorted[i].At.Before(sorted[j].At) })

	type runKey struct{ run, kind string }
	type dayKey struct{ day, kind string }
	totals := map[string]*FrictionTotal{}
	runs := map[runKey]*FrictionRunCount{}
	var runOrder []runKey
	days := map[dayKey]*FrictionDayCount{}
	for _, ev := range sorted {
		seconds := max(ev.Seconds, 0)
		day := frictionDay(ev.At)

		t := totals[ev.Kind]
		if t == nil {
			t = &FrictionTotal{Kind: ev.Kind}
			totals[ev.Kind] = t
		}
		t.Count++
		t.Seconds += seconds

		rk := runKey{ev.Run, ev.Kind}
		r := runs[rk]
		if r == nil {
			r = &FrictionRunCount{Run: ev.Run, Item: ev.Item, Kind: ev.Kind}
			runs[rk] = r
			runOrder = append(runOrder, rk)
		}
		r.Count++
		r.Seconds += seconds

		dk := dayKey{day, ev.Kind}
		d := days[dk]
		if d == nil {
			d = &FrictionDayCount{Day: day, Kind: ev.Kind}
			days[dk] = d
		}
		d.Count++
		d.Seconds += seconds
	}

	report := FrictionReport{Totals: []FrictionTotal{}, Runs: []FrictionRunCount{}, Days: []FrictionDayCount{}, Drafts: []FrictionDraft{}}
	for _, t := range totals {
		t.Minutes = minutesOf(t.Seconds)
		report.Totals = append(report.Totals, *t)
	}
	sort.Slice(report.Totals, func(i, j int) bool { return kindOrder(report.Totals[i].Kind) < kindOrder(report.Totals[j].Kind) })
	for _, rk := range runOrder {
		r := runs[rk]
		r.Minutes = minutesOf(r.Seconds)
		report.Runs = append(report.Runs, *r)
	}
	for _, d := range days {
		d.Minutes = minutesOf(d.Seconds)
		report.Days = append(report.Days, *d)
	}
	sort.Slice(report.Days, func(i, j int) bool {
		a, b := report.Days[i], report.Days[j]
		if a.Day != b.Day {
			return a.Day < b.Day
		}
		return kindOrder(a.Kind) < kindOrder(b.Kind)
	})

	// One draft per kind, so that a kind that repeats on two days is asked once.
	// Its runs are those of the events that make it repeat, oldest first.
	for _, kind := range FrictionKinds {
		var ids []string
		var count, seconds int
		for _, ev := range sorted {
			if ev.Kind != kind || days[dayKey{frictionDay(ev.At), kind}].Count < FrictionRepeatPerDay && ev.Seconds < FrictionLongSeconds {
				continue
			}
			count++
			seconds += max(ev.Seconds, 0)
			if !slices.Contains(ids, ev.Run) {
				ids = append(ids, ev.Run)
			}
		}
		if len(ids) == 0 {
			continue
		}
		proposal := frictionProposals[kind]
		report.Drafts = append(report.Drafts, FrictionDraft{
			Friction: kind,
			Tool:     "ork",
			Kind:     "friction",
			Proposal: proposal,
			Evidence: fmt.Sprintf("%s: %d events costing %.1f minutes in ork run records; runs %s", kind, count, minutesOf(seconds), strings.Join(ids, ", ")),
			Key:      ToolFeedbackKey("ork", "friction", proposal),
			Runs:     ids,
		})
	}
	return report
}
