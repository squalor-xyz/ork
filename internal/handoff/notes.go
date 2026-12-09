// SPDX-License-Identifier: GPL-3.0-or-later

package handoff

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"time"
)

// NotesName is the session notes' file in the handoff directory (S1620, adj
// 1080, *proposed*).
const NotesName = "notes.json"

// Note is one open session note of a project.
type Note struct {
	ID      int       `json:"id"`
	Project string    `json:"project"`
	Text    string    `json:"text"`
	AddedAt time.Time `json:"added_at"`
}

// NotesFile is notes.json: the open notes, oldest first, and the id the next
// note takes. Ids count up across all projects and are never reused.
type NotesFile struct {
	NextID int    `json:"next_id"`
	Notes  []Note `json:"notes"`
}

// ReadNotes returns the notes in dir. A directory with none gives an empty file
// whose next id is 1.
func ReadNotes(dir string) (NotesFile, error) {
	path := filepath.Join(dir, NotesName)
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return NotesFile{NextID: 1}, nil
	}
	if err != nil {
		return NotesFile{}, err
	}
	var f NotesFile
	if err := json.Unmarshal(data, &f); err != nil {
		return NotesFile{}, fmt.Errorf("%s: %w", path, err)
	}
	// A next id at or below a note's id would hand out an id twice.
	f.NextID = max(f.NextID, 1)
	for _, n := range f.Notes {
		f.NextID = max(f.NextID, n.ID+1)
	}
	return f, nil
}

// WriteNotes replaces the notes in dir, which it makes when it is missing.
func WriteNotes(dir string, f NotesFile) error {
	if f.Notes == nil {
		f.Notes = []Note{}
	}
	data, err := json.MarshalIndent(f, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	return WriteFile(filepath.Join(dir, NotesName), append(data, '\n'))
}
