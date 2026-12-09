// SPDX-License-Identifier: GPL-3.0-or-later

package relayreport

import (
	"reflect"
	"testing"
	"time"

	"github.com/squalor-xyz/ork/internal/slicercli"
)

var specClock = time.Date(2026, 12, 7, 12, 0, 0, 0, time.UTC)

// specRun is a ledger run with one step per role.
func specRun(begun, outcome string, roles []string, items ...string) slicercli.RelayRun {
	run := slicercli.RelayRun{Items: items, BeganAt: begun, Outcome: outcome}
	for _, role := range roles {
		run.Steps = append(run.Steps, slicercli.Step{Role: role})
	}
	return run
}

// specCheck is a spec-check-only ledger run.
func specCheck(begun, outcome string, items ...string) slicercli.RelayRun {
	return specRun(begun, outcome, []string{"spec-check"}, items...)
}

// specLedger is the ledger of TestSpecChurnRows, in begin order.
func specLedger() []slicercli.RelayRun {
	return []slicercli.RelayRun{
		specCheck("2026-12-05T09:00:00Z", "pass", "S1"),
		specCheck("2026-12-06T09:00:00Z", "fail", "S1", "S2"),
		specRun("2026-12-06T10:00:00Z", "pass", []string{"implementer"}, "S1"),
		specCheck("2026-12-07T09:00:00Z", "pass", "S1"),
	}
}

func specDayRow(day string, first, recheck, failed int) map[string]any {
	return map[string]any{"kind": "spec_day", "key": "spec_day:" + day, "day": day, "first": first, "recheck": recheck, "failed": failed}
}

func specSliceRow(id, title string, checks int) map[string]any {
	return map[string]any{"kind": "spec_slice", "key": "spec_slice:" + id, "slice": id, "title": title, "checks": checks}
}

// specRows is the rows AddSpecChurn adds for runs at specClock.
func specRows(runs []slicercli.RelayRun, titles map[string]string) []map[string]any {
	var r Report
	AddSpecChurn(&r, runs, titles, specClock)
	return r.Rows
}

func TestSpecChurnRows(t *testing.T) {
	// A run with spec-check and any other step is a relay run, and so is a
	// run with no step.
	ledger := append(specLedger(),
		specRun("2026-12-04T09:00:00Z", "fail", []string{"spec-check", "implementer"}, "S1", "S3"),
		specRun("2026-12-04T10:00:00Z", "fail", nil, "S1", "S3"))
	want := []map[string]any{
		specDayRow("2026-12-05", 1, 0, 0),
		specDayRow("2026-12-06", 1, 1, 1),
		specDayRow("2026-12-07", 0, 1, 0),
		specSliceRow("S1", "One", 3),
	}
	titles := map[string]string{"S1": "One", "S2": "Two"}
	if got := specRows(ledger, titles); !reflect.DeepEqual(got, want) {
		t.Errorf("rows = %v, want %v", got, want)
	}
	// slicer's list order is not relied on: begun_at orders the walk.
	newestFirst := specLedger()
	for i, j := 0, len(newestFirst)-1; i < j; i, j = i+1, j-1 {
		newestFirst[i], newestFirst[j] = newestFirst[j], newestFirst[i]
	}
	if got := specRows(newestFirst, titles); !reflect.DeepEqual(got, want) {
		t.Errorf("newest first: rows = %v, want %v", got, want)
	}
}

func TestSpecChurnWindow(t *testing.T) {
	// The 14 UTC days that end on 12-07 are 11-24 to 12-07.
	got := specRows([]slicercli.RelayRun{
		// Before the window: no row, no count, but S1 is seen.
		specCheck("2026-11-23T23:59:59Z", "fail", "S1"),
		specCheck("2026-11-24T00:00:00Z", "pass", "S1"),
		// 11-30 in its own zone is 12-01 in UTC.
		specCheck("2026-11-30T20:00:00-05:00", "pass", "S2", "S3"),
		specCheck("2026-12-07T23:00:00Z", "stopped", "S2", "S4", "S10"),
		specCheck("2026-12-07T23:30:00Z", "pass", "S10", "S4"),
		// After today and with no begin time: left out.
		specCheck("2026-12-08T00:00:00Z", "pass", "S3"),
		specCheck("", "fail", "S3"),
	}, nil)
	want := []map[string]any{
		specDayRow("2026-11-24", 0, 1, 0),
		specDayRow("2026-12-01", 2, 0, 0),
		specDayRow("2026-12-07", 2, 3, 1),
		// Most checks first, then the lower id. S1 and S3 were checked once
		// in the window.
		specSliceRow("S2", "", 2),
		specSliceRow("S4", "", 2),
		specSliceRow("S10", "", 2),
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("rows = %v, want %v", got, want)
	}
	more := specRows([]slicercli.RelayRun{
		specCheck("2026-12-05T09:00:00Z", "pass", "S1", "S2"),
		specCheck("2026-12-06T09:00:00Z", "pass", "S2", "S1"),
		specCheck("2026-12-07T09:00:00Z", "pass", "S2"),
	}, nil)
	if want := []map[string]any{specSliceRow("S2", "", 3), specSliceRow("S1", "", 2)}; len(more) != 5 || !reflect.DeepEqual(more[3:], want) {
		t.Errorf("rows = %v, want 3 days and then %v", more, want)
	}
}

func TestSpecChurnRowsAreFlat(t *testing.T) {
	rows := specRows(specLedger(), nil)
	var keys []string
	for _, row := range rows {
		key, _ := row["key"].(string)
		keys = append(keys, key)
		for name, v := range row {
			switch v.(type) {
			case string, int:
			default:
				t.Errorf("%s: %s is %T, not a scalar", key, name, v)
			}
		}
	}
	if want := []string{"spec_day:2026-12-05", "spec_day:2026-12-06", "spec_day:2026-12-07", "spec_slice:S1"}; !reflect.DeepEqual(keys, want) {
		t.Errorf("keys = %q, want %q", keys, want)
	}
}

func TestSpecChurnRunningIsNotFailed(t *testing.T) {
	// S1 is still running: it has no outcome yet. It is a first check, not a
	// failed one. The fail is counted, the pass is not.
	got := specRows([]slicercli.RelayRun{
		specCheck("2026-12-07T09:00:00Z", "", "S1"),
		specCheck("2026-12-07T10:00:00Z", "fail", "S2"),
		specCheck("2026-12-07T11:00:00Z", "pass", "S3"),
	}, nil)
	want := []map[string]any{specDayRow("2026-12-07", 3, 0, 1)}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("rows = %v, want %v", got, want)
	}
}
