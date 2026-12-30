// SPDX-License-Identifier: GPL-3.0-or-later

package feedbackinbox

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// sameTool accepts two titles that both name a dashboard, so a reworded entry
// joins its entry.
func sameTool(a, b string) bool {
	return strings.Contains(a, "dashboard") && strings.Contains(b, "dashboard")
}

func testEntry(key, tool, title string) Entry {
	return Entry{Key: key, Tool: tool, Kind: "friction", Proposal: title, Project: "ork", Title: title}
}

func testSource(role, run string) Source {
	return Source{At: time.Date(2026, 12, 20, 9, 0, 0, 0, time.UTC), Role: role, Project: "ork", Run: run, Item: "S1", Evidence: "seen"}
}

func mustStage(t *testing.T, s *Store, e Entry, src Source) Entry {
	t.Helper()
	got, err := s.Stage(e, src, sameTool)
	if err != nil {
		t.Fatalf("stage %s: %v", e.Key, err)
	}
	return got
}

func mustList(t *testing.T, s *Store) []Entry {
	t.Helper()
	list, err := s.List()
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	return list
}

func TestInboxStageMergesRepeats(t *testing.T) {
	dir := t.TempDir()
	s := New(dir)
	first := testEntry("tool-feedback-ork-aaaaaaaa", "ork", "Show the dashboard counts")
	mustStage(t, s, first, testSource("reviewer", "r1"))
	mustStage(t, s, first, testSource("implementer", "r2"))
	if list := mustList(t, s); len(list) != 1 || len(list[0].Sources) != 2 {
		t.Fatalf("same key staged twice: %+v, want one entry with two sources", list)
	}
	reopened := New(dir)
	if list := mustList(t, reopened); len(list) != 1 || len(list[0].Sources) != 2 {
		t.Fatalf("after a reopen: %+v, want one entry with two sources", list)
	}
	reworded := testEntry("tool-feedback-ork-bbbbbbbb", "ork", "Show the dashboard totals")
	mustStage(t, reopened, reworded, testSource("reviewer", "r3"))
	list := mustList(t, reopened)
	if len(list) != 1 || len(list[0].Sources) != 3 || len(list[0].Aliases) != 1 || list[0].Aliases[0] != reworded.Key {
		t.Fatalf("reworded entry: %+v, want it to join with its key as an alias", list)
	}
	mustStage(t, reopened, testEntry("tool-feedback-slicer-cccccccc", "slicer", "Show the dashboard totals"), testSource("reviewer", "r4"))
	if list := mustList(t, reopened); len(list) != 2 {
		t.Fatalf("another tool's entry joined: %+v", list)
	}
	elsewhere := testEntry("tool-feedback-ork-dddddddd", "ork", "Show the dashboard totals")
	elsewhere.Project = "slicer"
	mustStage(t, reopened, elsewhere, testSource("reviewer", "r5"))
	if list := mustList(t, reopened); len(list) != 3 {
		t.Fatalf("a similar entry for another project joined: %+v, want its own entry", list)
	}
}

func TestInboxDroppedStaysDropped(t *testing.T) {
	s := New(t.TempDir())
	e := testEntry("tool-feedback-ork-aaaaaaaa", "ork", "Show the dashboard counts")
	mustStage(t, s, e, testSource("reviewer", "r1"))
	reworded := testEntry("tool-feedback-ork-bbbbbbbb", "ork", "Show the dashboard totals")
	mustStage(t, s, reworded, testSource("reviewer", "r2"))
	if err := s.Drop(e.Key); err != nil {
		t.Fatal(err)
	}
	dropped, _, err := s.Get(e.Key)
	if err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{e.Key, reworded.Key} {
		got := mustStage(t, s, testEntry(key, "ork", "Show the dashboard counts"), testSource("reviewer", "r3"))
		if got.State != StateDropped {
			t.Errorf("staging %s reports state %q, want dropped", key, got.State)
		}
	}
	if list := mustList(t, s); len(list) != 0 {
		t.Errorf("a dropped key came back staged: %+v", list)
	}
	if after, _, err := s.Get(e.Key); err != nil || len(after.Sources) != len(dropped.Sources) {
		t.Errorf("staging a dropped entry added sources: %d, want %d (err %v)", len(after.Sources), len(dropped.Sources), err)
	}
}

func TestInboxMergeKeepsSourcesAndAliases(t *testing.T) {
	dir := t.TempDir()
	s := New(dir)
	into := testEntry("tool-feedback-ork-aaaaaaaa", "ork", "Keep the log short")
	from := testEntry("tool-feedback-ork-bbbbbbbb", "ork", "Cut the banner")
	mustStage(t, s, into, testSource("reviewer", "r1"))
	mustStage(t, s, from, testSource("implementer", "r2"))
	if err := s.Merge(from.Key, into.Key); err != nil {
		t.Fatalf("merge: %v", err)
	}
	list := mustList(t, s)
	if len(list) != 1 || len(list[0].Sources) != 2 || list[0].Key != into.Key {
		t.Fatalf("after merge: %+v, want one entry %s with both sources", list, into.Key)
	}
	mustStage(t, s, from, testSource("reviewer", "r3"))
	list = mustList(t, s)
	if len(list) != 1 || len(list[0].Sources) != 3 {
		t.Fatalf("a later stage of the merged key: %+v, want it to land on %s", list, into.Key)
	}

	dropped := testEntry("tool-feedback-ork-cccccccc", "ork", "Other")
	mustStage(t, s, dropped, testSource("reviewer", "r4"))
	if err := s.Drop(dropped.Key); err != nil {
		t.Fatal(err)
	}
	mustStage(t, s, testEntry("tool-feedback-ork-dddddddd", "ork", "Published"), testSource("reviewer", "r5"))
	if err := s.Published("tool-feedback-ork-dddddddd", "S9"); err != nil {
		t.Fatal(err)
	}
	mustStage(t, s, testEntry("tool-feedback-ork-ffffffff", "ork", "Unrelated"), testSource("reviewer", "r6"))
	release, err := s.Claim(into.Key)
	if err != nil {
		t.Fatal(err)
	}
	defer release()
	before, err := os.ReadFile(filepath.Join(dir, fileName))
	if err != nil {
		t.Fatal(err)
	}
	refusals := map[string]error{
		"into itself": s.Merge(into.Key, into.Key),
		"unknown":     s.Merge("tool-feedback-ork-eeeeeeee", into.Key),
		"dropped":     s.Merge(dropped.Key, into.Key),
		"published":   s.Merge("tool-feedback-ork-dddddddd", into.Key),
		"claimed":     s.Merge("tool-feedback-ork-ffffffff", into.Key),
	}
	for name, err := range refusals {
		if err == nil {
			t.Errorf("merge refused for %s: no error", name)
		}
	}
	after, err := os.ReadFile(filepath.Join(dir, fileName))
	if err != nil {
		t.Fatal(err)
	}
	if string(before) != string(after) {
		t.Errorf("a refused merge changed the file")
	}
}

func TestInboxEntryRunsCountsDistinctRuns(t *testing.T) {
	spec := func(project string, items ...string) Source {
		return Source{Project: project, SpecItems: items}
	}
	for _, tc := range []struct {
		name    string
		sources []Source
		want    int
	}{
		{"no sources", nil, 0},
		{"same run different role", []Source{{Run: "r1", Role: "a"}, {Run: "r1", Role: "b", Evidence: "x"}}, 1},
		{"two runs", []Source{{Run: "r1"}, {Run: "r2"}}, 2},
		{"comma joined plus overlap", []Source{{Run: "r1, r2"}, {Run: "r2"}}, 2},
		{"spec check same items reordered", []Source{spec("ork", "S1", "S2"), spec("ork", "S2", "S1")}, 1},
		{"spec checks different sets", []Source{spec("ork", "S1"), spec("ork", "S2")}, 2},
		{"same set two projects", []Source{spec("ork", "S1"), spec("slicer", "S1")}, 2},
		{"run plus spec check", []Source{{Run: "r1"}, spec("ork", "S1")}, 2},
		{"log and hand filed no run", []Source{{Log: "x"}, {By: "Jon"}}, 0},
		{"hand filed with run", []Source{{By: "Jon", Run: "r1"}}, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := (Entry{Sources: tc.sources}).Runs(); got != tc.want {
				t.Errorf("Runs() = %d, want %d", got, tc.want)
			}
		})
	}
}

func TestInboxRefusesAnUnreadableFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, fileName)
	corrupt := []byte("{\"entries\": [")
	if err := os.WriteFile(path, corrupt, 0o600); err != nil {
		t.Fatal(err)
	}
	s := New(dir)
	if _, err := s.Stage(testEntry("tool-feedback-ork-aaaaaaaa", "ork", "Show"), testSource("reviewer", "r1"), sameTool); err == nil {
		t.Fatal("staging into a corrupt file: no error")
	}
	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != string(corrupt) {
		t.Errorf("the corrupt file changed to %q", got)
	}
}
