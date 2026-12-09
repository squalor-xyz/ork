// SPDX-License-Identifier: GPL-3.0-or-later

package relayreport

import (
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/squalor-xyz/ork/internal/runrec"
	"github.com/squalor-xyz/ork/internal/slicercli"
	"github.com/squalor-xyz/ork/internal/source"
)

// liveRole is one running role of an active row, as its roles JSON holds it.
type liveRole struct {
	Role   string `json:"role"`
	Vendor string `json:"vendor"`
	Model  string `json:"model"`
	Min    int    `json:"min"`
}

// toolFeedbackKeyPrefix starts the adj key of a tool feedback question
// (engine's toolFeedbackAskPrefix).
const toolFeedbackKeyPrefix = "tool-feedback."

// questionGroups orders the question rows.
var questionGroups = []string{"decision", "slice", "feedback"}

// AddLive adds the rows of what runs now to a report that ork dashboard
// --project NAME serves (S892, adj 882, adj 897): active, stuck, question, vendor_out and
// live_error rows, from one daemon snapshot. It updates the summary row's live
// counters in place. The static report file never carries these rows, because
// it is rewritten only when a run ends (adj 830).
func AddLive(r *Report, snap source.Snapshot, now time.Time) {
	titles := map[string]string{}
	if snap.Items.Err == nil {
		for _, item := range snap.Items.Value {
			titles[item.ID] = itemTitle(item)
		}
	}
	var runs []source.EngineRun
	for _, run := range snap.EngineRuns {
		if run.Item != "" && !runrec.IsFinal(run.State) && !run.Dismissed {
			runs = append(runs, run)
		}
	}
	slices.SortStableFunc(runs, func(a, b source.EngineRun) int {
		if c := a.CreatedAt.Compare(b.CreatedAt); c != 0 {
			return c
		}
		return strings.Compare(a.ID, b.ID)
	})
	var active, stuck []map[string]any
	for _, run := range runs {
		round := 0
		roles := []liveRole{}
		for _, role := range run.Roles {
			if role.Role == "implementer" && role.Round > round {
				round = role.Round
			}
			if role.EndedAt.IsZero() {
				roles = append(roles, liveRole{role.Role, role.Vendor, role.Model, minutesSince(role.StartedAt, now)})
			}
		}
		active = append(active, map[string]any{"kind": "active", "key": "active:" + run.ID, "slice": run.Item, "title": titles[run.Item], "run": run.ID, "state": run.State, "round": round, "up_min": minutesSince(run.CreatedAt, now), "roles": rowJSON(roles)})
		if run.Wait == "" {
			continue
		}
		reason, next := waitParts(run.Wait)
		stuck = append(stuck, map[string]any{"kind": "stuck", "key": "stuck:" + run.ID, "slice": run.Item, "title": titles[run.Item], "run": run.ID, "waits_on": waitsOn(run), "reason": reason, "next": next, "wait_min": minutesSince(run.WaitStartedAt, now)})
	}
	var questions []map[string]any
	if snap.Open.Err == nil {
		for _, rec := range snap.Open.Value {
			group := "decision"
			if strings.HasPrefix(rec.Key, toolFeedbackKeyPrefix) {
				group = "feedback"
			}
			recommend := ""
			if rec.Recommendation != nil {
				recommend = rec.Recommendation.Label
				if recommend == "" {
					recommend = rec.Recommendation.Text
				}
			}
			questions = append(questions, map[string]any{"kind": "question", "key": fmt.Sprintf("adj:%d", rec.ID), "group": group, "title": rec.Title, "recommend": recommend, "refs": strings.Join(rec.Refs, ", ")})
		}
	}
	if snap.Items.Err == nil {
		for _, item := range snap.Items.Value {
			if slices.Contains(item.Fields.Flags, "needs-owner") {
				questions = append(questions, map[string]any{"kind": "question", "key": "slice:" + item.ID, "group": "slice", "title": titles[item.ID], "recommend": "", "refs": ""})
			}
		}
	}
	slices.SortStableFunc(questions, func(a, b map[string]any) int {
		if c := slices.Index(questionGroups, a["group"].(string)) - slices.Index(questionGroups, b["group"].(string)); c != 0 {
			return c
		}
		return strings.Compare(a["key"].(string), b["key"].(string))
	})
	needs := 0
	for _, q := range questions {
		if q["group"] != "feedback" {
			needs++
		}
	}
	out := slices.Clone(snap.VendorsOut)
	slices.SortStableFunc(out, func(a, b source.VendorOut) int { return strings.Compare(a.Vendor, b.Vendor) })
	var vendors []map[string]any
	for _, v := range out {
		until := ""
		if !v.Until.IsZero() {
			until = reportTime(v.Until)
		}
		vendors = append(vendors, map[string]any{"kind": "vendor_out", "key": "vendor_out:" + v.Vendor, "vendor": v.Vendor, "reason": v.Reason, "since": reportTime(v.Since), "until": until})
	}
	for _, row := range r.Rows {
		if row["kind"] == "summary" {
			row["active_runs"] = len(active)
			row["needs_you"] = needs
			row["roles_running"] = boolCount(snap.RolesRunning)
			row["behind_main"] = boolCount(snap.BehindMain)
			row["live"] = true
		}
	}
	r.Rows = append(r.Rows, stuck...)
	r.Rows = append(r.Rows, active...)
	r.Rows = append(r.Rows, questions...)
	r.Rows = append(r.Rows, vendors...)
	for _, part := range []struct {
		name string
		err  error
	}{{"open", snap.Open.Err}, {"items", snap.Items.Err}, {"runs", textErrorOf(snap.EngineRunsError)}} {
		if part.err != nil {
			AddLiveError(r, part.name, part.err)
		}
	}
}

// AddLiveError adds the live_error row of one part the live rows could not
// read; the served page shows it and keeps the rows it has.
func AddLiveError(r *Report, part string, err error) {
	r.Rows = append(r.Rows, map[string]any{"kind": "live_error", "key": "live_error:" + part, "part": part, "error": err.Error()})
}

// textError is an error the snapshot carries as text.
type textError string

func (e textError) Error() string { return string(e) }

// textErrorOf an empty text is no error.
func textErrorOf(text string) error {
	if text == "" {
		return nil
	}
	return textError(text)
}

func itemTitle(item slicercli.Item) string {
	title := item.ShortTitle
	if title == "" {
		title = item.Title
	}
	return cutRunes(title, 80)
}

// cutRunes returns s when it has at most n runes; otherwise it keeps the
// first n-3 runes, drops trailing spaces and appends "...", so a cut text
// shows its cut and stays within n runes (S1035). Callers pass n of at least 4.
func cutRunes(s string, n int) string {
	runes := []rune(s)
	if len(runes) <= n {
		return s
	}
	return strings.TrimRight(string(runes[:n-3]), " ") + "..."
}

// minutesSince is the whole minutes from at to now, 0 for a zero or later at.
func minutesSince(at, now time.Time) int {
	if at.IsZero() || at.After(now) {
		return 0
	}
	return int(now.Sub(at).Minutes())
}

func boolCount(b bool) int {
	if b {
		return 1
	}
	return 0
}

// waitsOn says who a stuck run waits on: the owner for an approval or a
// question, the daemon for a rebuild or a daemon wait, else the orchestrator.
func waitsOn(run source.EngineRun) string {
	wait := strings.ToLower(run.Wait)
	switch {
	case run.State == runrec.StateAwaitingApproval || run.Question != nil:
		return "owner"
	case strings.Contains(wait, "rebuild") || strings.Contains(wait, "daemon"):
		return "daemon"
	}
	return "orchestrator"
}

// waitParts cuts a wait into its reason, before "; next:" and before the
// first "{" or "[", at most 140 runes, a cut one ending in ...,
// and the text after "; next:".
func waitParts(wait string) (reason, next string) {
	reason, next, _ = strings.Cut(wait, "; next:")
	if i := strings.IndexAny(reason, "{["); i >= 0 {
		reason = reason[:i]
	}
	reason = strings.TrimSpace(reason)
	reason = cutRunes(reason, 140)
	return reason, strings.TrimSpace(next)
}
