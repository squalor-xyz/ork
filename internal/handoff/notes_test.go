// SPDX-License-Identifier: GPL-3.0-or-later

package handoff

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"
)

// Implement step 2 (S1620, adj 1080): the notes file reads back as written, a
// missing one is empty, and a write leaves only notes.json.
func TestNotesRoundTrip(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "handoff")
	empty, err := ReadNotes(dir)
	if err != nil || empty.NextID != 1 || len(empty.Notes) != 0 {
		t.Fatalf("ReadNotes of a missing directory = %+v, %v", empty, err)
	}

	f := NotesFile{NextID: 4, Notes: []Note{
		{ID: 1, Project: "ork", Text: "fix the dashboard publish", AddedAt: time.Date(2026, 12, 8, 10, 0, 0, 0, time.UTC)},
		{ID: 3, Project: "slicer", Text: "second\nline", AddedAt: time.Date(2026, 12, 8, 11, 0, 0, 0, time.UTC)},
	}}
	if err := WriteNotes(dir, f); err != nil {
		t.Fatal(err)
	}
	got, err := ReadNotes(dir)
	if err != nil || !reflect.DeepEqual(got, f) {
		t.Errorf("ReadNotes = %+v, %v; want %+v", got, err, f)
	}
	entries, err := os.ReadDir(dir)
	if err != nil || len(entries) != 1 || entries[0].Name() != NotesName {
		t.Errorf("dir = %v, %v", entries, err)
	}
	info, err := os.Stat(filepath.Join(dir, NotesName))
	if err != nil || info.Mode().Perm() != 0o600 {
		t.Errorf("notes.json = %v, %v", info, err)
	}

	// A second write replaces the first, and an empty file keeps its next id.
	if err := WriteNotes(dir, NotesFile{NextID: 9}); err != nil {
		t.Fatal(err)
	}
	if got, err := ReadNotes(dir); err != nil || got.NextID != 9 || len(got.Notes) != 0 {
		t.Errorf("ReadNotes = %+v, %v", got, err)
	}

	// A file that is not JSON is an error that names it.
	if err := os.WriteFile(filepath.Join(dir, NotesName), []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := ReadNotes(dir); err == nil {
		t.Error("ReadNotes of a broken file succeeded")
	}
}
