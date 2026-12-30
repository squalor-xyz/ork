// SPDX-License-Identifier: GPL-3.0-or-later

// Package feedbackinbox holds the tool feedback that ork has staged and the
// owner has not triaged yet (S2098, *proposed*; adj 1315, 1317). Staging writes
// to this one file in ork's state directory and to no repository. The file is
// feedback-inbox.json; every call reads it, so a corrupt file is an error and
// is never overwritten.
package feedbackinbox

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"
)

// fileName is the inbox file in the store's directory.
const fileName = "feedback-inbox.json"

// The states of an entry. A dropped or published entry is never staged again.
const (
	StateStaged    = "staged"
	StateDropped   = "dropped"
	StatePublished = "published"
)

// Source is one report of an entry: a role's report, a spec check, an owner
// entry, a slicer feedback log entry or a friction draft. Two sources that differ
// only in At are the same source, so a repeat read adds nothing.
type Source struct {
	At        time.Time `json:"at"`
	Role      string    `json:"role,omitempty"`
	Project   string    `json:"project,omitempty"`
	Run       string    `json:"run,omitempty"`
	SpecItems []string  `json:"spec_items,omitempty"`
	By        string    `json:"by,omitempty"`
	Log       string    `json:"log,omitempty"`
	Item      string    `json:"item,omitempty"`
	Evidence  string    `json:"evidence,omitempty"`
}

// sameSource says whether two sources report the same thing, ignoring At.
func sameSource(a, b Source) bool {
	return a.Role == b.Role && a.Project == b.Project && a.Run == b.Run &&
		slices.Equal(a.SpecItems, b.SpecItems) && a.By == b.By && a.Log == b.Log &&
		a.Item == b.Item && a.Evidence == b.Evidence
}

// Entry is one staged tool feedback item. Key is the filing key it was first
// staged under. Aliases are the keys of the entries that joined it, by a reworded
// repeat or a merge, so that a later stage of any of them lands here. Title is the
// slice title the item would be published with, and Project the name of the
// project it is published to.
type Entry struct {
	Key            string    `json:"key"`
	Aliases        []string  `json:"aliases,omitempty"`
	Tool           string    `json:"tool"`
	Kind           string    `json:"kind"`
	Proposal       string    `json:"proposal"`
	Project        string    `json:"project"`
	Title          string    `json:"title"`
	DiscoveredFrom string    `json:"discovered_from,omitempty"`
	State          string    `json:"state"`
	Sources        []Source  `json:"sources"`
	Error          string    `json:"error,omitempty"`
	PublishedID    string    `json:"published_id,omitempty"`
	StagedAt       time.Time `json:"staged_at"`
	UpdatedAt      time.Time `json:"updated_at"`
}

// Runs returns the number of different runs among e.Sources. A source with a
// Run counts each comma-separated id; a source with no Run but SpecItems is a
// spec check identified by Project and the sorted set of items; any other
// source adds nothing.
func (e Entry) Runs() int {
	seen := map[string]bool{}
	for _, s := range e.Sources {
		if s.Run != "" {
			for _, id := range strings.Split(s.Run, ",") {
				if id = strings.TrimSpace(id); id != "" {
					seen["run\x00"+id] = true
				}
			}
			continue
		}
		if len(s.SpecItems) > 0 {
			items := append([]string(nil), s.SpecItems...)
			sort.Strings(items)
			seen["spec\x00"+s.Project+"\x00"+strings.Join(items, ",")] = true
		}
	}
	return len(seen)
}

// file is the JSON shape of the inbox file.
type file struct {
	Entries []Entry `json:"entries"`
}

// Store is the inbox in one directory. It is safe for concurrent use: a mutex
// guards each call, and Claim marks a key while it publishes. A Store with no
// directory refuses every call, so nothing is written elsewhere.
type Store struct {
	dir string
	// Now stamps the times of an entry; nil means the wall clock.
	Now func() time.Time

	mu      sync.Mutex
	claimed map[string]bool // canonical keys being published
}

// New returns the inbox in dir. The file is created on the first staged entry.
func New(dir string) *Store {
	return &Store{dir: dir, claimed: map[string]bool{}}
}

func (s *Store) now() time.Time {
	if s.Now != nil {
		return s.Now().UTC()
	}
	return time.Now().UTC()
}

func (s *Store) path() (string, error) {
	if s.dir == "" {
		return "", errors.New("no feedback inbox directory")
	}
	return filepath.Join(s.dir, fileName), nil
}

// load reads the file. A missing file is an empty inbox; any other unreadable
// content is an error.
func (s *Store) load() (file, error) {
	path, err := s.path()
	if err != nil {
		return file{}, err
	}
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return file{}, nil
	}
	if err != nil {
		return file{}, err
	}
	var f file
	if err := json.Unmarshal(data, &f); err != nil {
		return file{}, fmt.Errorf("feedback inbox %s is unreadable: %w", path, err)
	}
	return f, nil
}

// save writes the file by a temporary file and a rename, so a reader never sees
// half of it.
func (s *Store) save(f file) error {
	path, err := s.path()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(s.dir, 0o700); err != nil {
		return err
	}
	data, err := json.MarshalIndent(f, "", "  ")
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(s.dir, fileName+".*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if _, err := tmp.Write(append(data, '\n')); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}

// index returns the position of the entry that key names, by its key or an
// alias, or -1.
func (f file) index(key string) int {
	for i, e := range f.Entries {
		if e.Key == key || slices.Contains(e.Aliases, key) {
			return i
		}
	}
	return -1
}

// Stage adds one source to the entry that e names. An exact key, or an alias, of
// a staged entry adds the source to it. A dropped or published entry is returned
// as it is and nothing is added. Otherwise a staged entry of the same tool and
// target project whose title match accepts takes the source, and e.Key becomes
// its alias. Failing
// both, e is a new staged entry. It returns the entry after the call.
func (s *Store) Stage(e Entry, src Source, match func(title, other string) bool) (Entry, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	f, err := s.load()
	if err != nil {
		return Entry{}, err
	}
	now := s.now()
	src.At = now
	if i := f.index(e.Key); i >= 0 {
		cur := &f.Entries[i]
		if cur.State != StateStaged {
			return *cur, nil
		}
		return s.addSource(f, i, src, now)
	}
	for i := range f.Entries {
		cur := f.Entries[i]
		if cur.State != StateStaged || cur.Tool != e.Tool || cur.Project != e.Project || match == nil || !match(cur.Title, e.Title) {
			continue
		}
		f.Entries[i].Aliases = append(f.Entries[i].Aliases, e.Key)
		return s.addSource(f, i, src, now)
	}
	entry := Entry{Key: e.Key, Tool: e.Tool, Kind: e.Kind, Proposal: e.Proposal, Project: e.Project,
		Title: e.Title, DiscoveredFrom: e.DiscoveredFrom, State: StateStaged, Sources: []Source{src}, StagedAt: now, UpdatedAt: now}
	f.Entries = append(f.Entries, entry)
	if err := s.save(f); err != nil {
		return Entry{}, err
	}
	return entry, nil
}

// addSource appends src to entry i unless an identical source is there, and
// saves the file. The caller holds mu.
func (s *Store) addSource(f file, i int, src Source, now time.Time) (Entry, error) {
	cur := &f.Entries[i]
	if !slices.ContainsFunc(cur.Sources, func(o Source) bool { return sameSource(o, src) }) {
		cur.Sources = append(cur.Sources, src)
		cur.UpdatedAt = now
	}
	if err := s.save(f); err != nil {
		return Entry{}, err
	}
	return *cur, nil
}

// List returns the staged entries, in the order they were staged.
func (s *Store) List() ([]Entry, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	f, err := s.load()
	if err != nil {
		return nil, err
	}
	var out []Entry
	for _, e := range f.Entries {
		if e.State == StateStaged {
			out = append(out, e)
		}
	}
	return out, nil
}

// Get returns the entry that key names, by its key or an alias, in any state.
// The bool is false when no entry has the key.
func (s *Store) Get(key string) (Entry, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	f, err := s.load()
	if err != nil {
		return Entry{}, false, err
	}
	i := f.index(key)
	if i < 0 {
		return Entry{}, false, nil
	}
	return f.Entries[i], true, nil
}

// Merge moves the sources and keys of the staged entry from into the staged
// entry into. From's key and aliases become aliases of into, so a later stage of
// from lands on into. It refuses a key that is into itself, unknown, not staged,
// or being published, and then changes nothing.
func (s *Store) Merge(from, into string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	f, err := s.load()
	if err != nil {
		return err
	}
	fi, ii := f.index(from), f.index(into)
	switch {
	case fi < 0:
		return fmt.Errorf("no feedback entry %s", from)
	case ii < 0:
		return fmt.Errorf("no feedback entry %s", into)
	case fi == ii:
		return fmt.Errorf("%s is %s already; merge into another entry", from, into)
	}
	src, dst := f.Entries[fi], f.Entries[ii]
	if src.State != StateStaged {
		return fmt.Errorf("%s is %s, not staged", from, src.State)
	}
	if dst.State != StateStaged {
		return fmt.Errorf("%s is %s, not staged", into, dst.State)
	}
	if s.claimed[src.Key] || s.claimed[dst.Key] {
		return fmt.Errorf("%s or %s is being published", from, into)
	}
	now := s.now()
	for _, o := range src.Sources {
		if !slices.ContainsFunc(dst.Sources, func(p Source) bool { return sameSource(p, o) }) {
			dst.Sources = append(dst.Sources, o)
		}
	}
	for _, k := range append([]string{src.Key}, src.Aliases...) {
		if k != dst.Key && !slices.Contains(dst.Aliases, k) {
			dst.Aliases = append(dst.Aliases, k)
		}
	}
	dst.UpdatedAt = now
	f.Entries[ii] = dst
	f.Entries = slices.Delete(f.Entries, fi, fi+1)
	return s.save(f)
}

// Drop marks the staged entry that key names as dropped. Its keys stay, so a
// later stage of any of them reports it dropped and adds nothing.
func (s *Store) Drop(key string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	f, err := s.load()
	if err != nil {
		return err
	}
	i := f.index(key)
	if i < 0 {
		return fmt.Errorf("no feedback entry %s", key)
	}
	cur := &f.Entries[i]
	if cur.State != StateStaged {
		return fmt.Errorf("%s is %s already", key, cur.State)
	}
	if s.claimed[cur.Key] {
		return fmt.Errorf("%s is being published", key)
	}
	cur.State = StateDropped
	cur.UpdatedAt = s.now()
	return s.save(f)
}

// Claim marks the staged entry that key names as being published. It returns the
// function that unmarks it. A second claim, or a claim of an entry that is not
// staged, is refused.
func (s *Store) Claim(key string) (func(), error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	f, err := s.load()
	if err != nil {
		return nil, err
	}
	i := f.index(key)
	if i < 0 {
		return nil, fmt.Errorf("no feedback entry %s", key)
	}
	canonical := f.Entries[i].Key
	if f.Entries[i].State != StateStaged {
		return nil, fmt.Errorf("%s is %s, not staged", key, f.Entries[i].State)
	}
	if s.claimed[canonical] {
		return nil, fmt.Errorf("%s is being published", key)
	}
	s.claimed[canonical] = true
	return func() {
		s.mu.Lock()
		defer s.mu.Unlock()
		delete(s.claimed, canonical)
	}, nil
}

// SetError keeps the reason a publish of the staged entry failed, and clears it
// when the reason is empty.
func (s *Store) SetError(key, reason string) error {
	return s.update(key, func(e *Entry, now time.Time) error {
		e.Error = reason
		return nil
	})
}

// Published marks the staged entry as published with the id of the item it
// became, and clears its error.
func (s *Store) Published(key, id string) error {
	return s.update(key, func(e *Entry, now time.Time) error {
		if e.State != StateStaged {
			return fmt.Errorf("%s is %s, not staged", key, e.State)
		}
		e.State, e.PublishedID, e.Error = StatePublished, id, ""
		return nil
	})
}

// update applies change to the entry that key names and saves the file.
func (s *Store) update(key string, change func(e *Entry, now time.Time) error) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	f, err := s.load()
	if err != nil {
		return err
	}
	i := f.index(key)
	if i < 0 {
		return fmt.Errorf("no feedback entry %s", key)
	}
	now := s.now()
	if err := change(&f.Entries[i], now); err != nil {
		return err
	}
	f.Entries[i].UpdatedAt = now
	return s.save(f)
}
