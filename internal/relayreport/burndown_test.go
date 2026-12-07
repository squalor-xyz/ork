// SPDX-License-Identifier: GPL-3.0-or-later

package relayreport

import (
	"reflect"
	"testing"
	"time"

	"github.com/squalor-xyz/ork/internal/slicercli"
)

var burndownClock = time.Date(2026, 12, 7, 12, 0, 0, 0, time.UTC)

// burndownItems are five open v1.4 slices, two done ones and a retired one,
// and a done v1.3 slice.
func burndownItems() []slicercli.Item {
	return []slicercli.Item{
		reportItem("S1", "done", "v1.4"), reportItem("S2", "done", "v1.4"),
		reportItem("S3", "open", "v1.4"), reportItem("S4", "retired", "v1.4"),
		reportItem("S5", "open", "v1.4"), reportItem("S6", "started", "v1.4"),
		reportItem("S7", "open", "v1.4"), reportItem("S8", "open", "v1.4"),
		reportItem("S9", "done", "v1.3"),
	}
}

func logEntry(when, item, action, to string) slicercli.LogEntry {
	return slicercli.LogEntry{When: when, Item: item, Action: action, To: to}
}

func burndownLog() []slicercli.LogEntry {
	return []slicercli.LogEntry{
		logEntry("2026-12-07T09:00:00Z", "S2", "status", "done"),
		logEntry("2026-12-06T11:00:00Z", "S9", "status", "done"),
		logEntry("2026-12-06T10:00:00Z", "S4", "retire", "retired"),
		logEntry("2026-12-06T09:00:00Z", "S1", "status", "done"),
		logEntry("2026-12-05T09:00:00Z", "S3", "add", "open"),
	}
}

// burndownCounts maps each burndown row's day to its open and done counts.
func burndownCounts(r Report) map[string][2]any {
	counts := map[string][2]any{}
	for _, row := range r.Rows {
		if row["kind"] == "burndown" {
			day, _ := row["day"].(string)
			counts[day] = [2]any{row["open"], row["done"]}
		}
	}
	return counts
}

func TestBurndownCountsBack(t *testing.T) {
	items := burndownItems()
	r := Build("p", "", "v1.4", &slicercli.RelayReportStats{}, items, nil, burndownClock)
	before := len(r.Rows)
	AddBurndown(&r, items, Target(r), burndownLog(), burndownClock)
	var days []string
	for _, row := range r.Rows[before:] {
		if row["kind"] != "burndown" || row["release"] != "v1.4" {
			t.Fatalf("added row: %v", row)
		}
		days = append(days, row["day"].(string))
	}
	want := []string{"2026-11-24", "2026-11-25", "2026-11-26", "2026-11-27", "2026-11-28", "2026-11-29", "2026-11-30",
		"2026-12-01", "2026-12-02", "2026-12-03", "2026-12-04", "2026-12-05", "2026-12-06", "2026-12-07"}
	if !reflect.DeepEqual(days, want) {
		t.Fatalf("days = %q, want %q", days, want)
	}
	counts := burndownCounts(r)
	for day, want := range map[string][2]any{"2026-12-07": {5, 1}, "2026-12-06": {6, 1}, "2026-12-05": {8, 0}, "2026-12-04": {7, 0}, "2026-11-24": {7, 0}} {
		if counts[day] != want {
			t.Errorf("%s open, done = %v, want %v", day, counts[day], want)
		}
	}
}

// A status change to retired counts as a retire does, another status change
// counts nowhere, and a day is the UTC day of the entry and of now.
func TestBurndownStatusEntriesAndUTCDays(t *testing.T) {
	items := []slicercli.Item{reportItem("S1", "retired", "v1.4"), reportItem("S2", "started", "v1.4"), reportItem("S3", "done", "v1.4")}
	zone := time.FixedZone("EST", -5*60*60)
	now := time.Date(2026, 12, 6, 23, 0, 0, 0, zone) // 12-07 in UTC
	r := Build("p", "", "v1.4", &slicercli.RelayReportStats{}, items, nil, now)
	AddBurndown(&r, items, "v1.4", []slicercli.LogEntry{
		logEntry("2026-12-07T01:00:00Z", "S2", "status", "started"),
		logEntry("2026-12-05T23:30:00-05:00", "S3", "status", "done"), // 12-06 in UTC
		logEntry("2026-12-05T10:00:00Z", "S1", "status", "retired"),
	}, now)
	counts := burndownCounts(r)
	for day, want := range map[string][2]any{"2026-12-07": {1, 0}, "2026-12-06": {1, 1}, "2026-12-05": {2, 0}, "2026-12-04": {3, 0}} {
		if counts[day] != want {
			t.Errorf("%s open, done = %v, want %v", day, counts[day], want)
		}
	}
}

// The target is the release row marked target; items with only slicer's
// deprecated pass field count under it too.
func TestBurndownTarget(t *testing.T) {
	items := []slicercli.Item{reportItem("S1", "done", "v1.3"), {ID: "S2", Status: "open", Fields: slicercli.Fields{Pass: "v1.4"}}, reportItem("S3", "open", "v1.5")}
	r := Build("p", "", "", &slicercli.RelayReportStats{}, items, nil, burndownClock)
	if got := Target(r); got != "v1.4" {
		t.Fatalf("target = %q, want v1.4", got)
	}
	AddBurndown(&r, items, Target(r), nil, burndownClock)
	if got, want := burndownCounts(r)["2026-12-07"], [2]any{1, 0}; got != want {
		t.Errorf("open, done = %v, want %v", got, want)
	}
}

func TestBurndownNoTarget(t *testing.T) {
	// Done slices only, one of them with no release: there is no target.
	items := []slicercli.Item{reportItem("S1", "done", "v1.3"), reportItem("S2", "open", "")}
	r := Build("p", "", "", &slicercli.RelayReportStats{}, items, nil, burndownClock)
	before := len(r.Rows)
	AddBurndown(&r, items, Target(r), burndownLog(), burndownClock)
	if len(r.Rows) != before {
		t.Errorf("added rows with no target: %v", r.Rows[before:])
	}
}

func TestBurndownRowsAreFlat(t *testing.T) {
	items := burndownItems()
	r := Build("p", "", "v1.4", &slicercli.RelayReportStats{}, items, nil, burndownClock)
	AddBurndown(&r, items, "v1.4", burndownLog(), burndownClock)
	rows := 0
	for _, row := range r.Rows {
		if row["kind"] != "burndown" {
			continue
		}
		rows++
		if want := "burndown:" + row["day"].(string); row["key"] != want {
			t.Errorf("key = %v, want %s", row["key"], want)
		}
		for name, value := range row {
			switch value.(type) {
			case string, int, float64, bool:
			default:
				t.Errorf("%s: %s is not a scalar: %T", row["key"], name, value)
			}
		}
	}
	if rows != 14 {
		t.Errorf("%d burndown rows, want 14", rows)
	}
}
