// SPDX-License-Identifier: GPL-3.0-or-later

package runrec

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

func requireMode(t *testing.T, path string, want os.FileMode) {
	t.Helper()
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if got := info.Mode().Perm(); got != want {
		t.Errorf("%s mode %04o, want %04o", path, got, want)
	}
}

func TestPruneTmpOlderThan(t *testing.T) {
	s := newStore(t)
	for _, row := range []struct {
		id, state string
		newer     bool
	}{{"old-committed", StateCommitted, false}, {"old-stopped", StateStopped, false}, {"new", StateCommitted, true}, {"active", StateImplement, false}} {
		if row.newer {
			s.Now = func() time.Time { return t0.Add(48 * time.Hour) }
		} else {
			s.Now = func() time.Time { return t0 }
		}
		r := rec(row.id)
		r.State = row.state
		run, err := s.Create(r)
		if err != nil {
			t.Fatal(err)
		}
		for _, path := range []string{filepath.Join(run.Dir(), "tmp", "asset"), filepath.Join(roleTempRoot(filepath.Dir(s.Dir), row.id), "role")} {
			if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(path, []byte("data"), 0600); err != nil {
				t.Fatal(err)
			}
		}
	}
	got, err := s.PruneTmp(t0.Add(24*time.Hour), false)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 {
		t.Fatalf("pruned %v, want two old final runs", got)
	}
	for _, id := range []string{"old-committed", "old-stopped", "new", "active"} {
		for _, path := range []string{filepath.Join(s.RunDir(id), "tmp"), roleTempRoot(filepath.Dir(s.Dir), id)} {
			_, err := os.Stat(path)
			if id == "old-committed" || id == "old-stopped" {
				if !errors.Is(err, os.ErrNotExist) {
					t.Errorf("%s exists: %v", path, err)
				}
			} else if err != nil {
				t.Errorf("%s missing: %v", path, err)
			}
		}
		if _, err := os.Stat(filepath.Join(s.RunDir(id), "run.json")); err != nil {
			t.Errorf("%s record missing: %v", id, err)
		}
	}
}

func TestPruneDryRun(t *testing.T) {
	s := newStore(t)
	r := rec("old")
	r.State = StateStopped
	run, err := s.Create(r)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(run.Dir(), "tmp", "asset")
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("hello"), 0600); err != nil {
		t.Fatal(err)
	}
	got, err := s.PruneTmp(t0.Add(24*time.Hour), true)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].ID != "old" || got[0].Bytes != 5 {
		t.Errorf("dry run = %+v, want old 5 bytes", got)
	}
	if _, err := os.Stat(path); err != nil {
		t.Errorf("dry run removed asset: %v", err)
	}
}

func TestRunDirectoriesAre0700(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("requires Unix modes")
	}
	s := newStore(t)
	run, err := s.Create(rec("private"))
	if err != nil {
		t.Fatal(err)
	}
	requireMode(t, s.Dir, 0o700)
	requireMode(t, run.Dir(), 0o700)
}

// oldModeRun models a run written before S51 and S75.
func oldModeRun(t *testing.T) (*Store, string) {
	t.Helper()
	s := newStore(t)
	run, err := s.Create(rec("old"))
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(run.Dir(), "run.json")
	for p, mode := range map[string]os.FileMode{s.Dir: 0o755, run.Dir(): 0o755, path: 0o644} {
		if err := os.Chmod(p, mode); err != nil {
			t.Fatal(err)
		}
	}
	return s, path
}

func TestSaveTightensAnOldRunDirectory(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("requires Unix modes")
	}
	s, path := oldModeRun(t)
	run, err := s.Open("old")
	if err != nil {
		t.Fatal(err)
	}
	if err := run.Update(func(r *Record) { r.Round++ }); err != nil {
		t.Fatal(err)
	}
	requireMode(t, run.Dir(), 0o700)
	requireMode(t, path, 0o600)
	// Saving one run does not change the existing runs root.
	requireMode(t, s.Dir, 0o755)
}

func TestLoadDoesNotChangeModes(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("requires Unix modes")
	}
	s, path := oldModeRun(t)
	if _, err := s.Open("old"); err != nil {
		t.Fatal(err)
	}
	runs, err := s.List()
	if err != nil || len(runs) != 1 {
		t.Fatalf("List: %d runs, %v", len(runs), err)
	}
	requireMode(t, s.Dir, 0o755)
	requireMode(t, s.RunDir("old"), 0o755)
	requireMode(t, path, 0o644)
}

// A run id that is not a plain name is ErrBadRunID, so a caller can tell it
// from a record that is missing or unreadable (S147).
func TestOpenNamesABadRunID(t *testing.T) {
	s := &Store{Dir: t.TempDir()}
	for _, id := range []string{"", ".", "..", "../r1", `a\b`, "a/b"} {
		if _, err := s.Open(id); !errors.Is(err, ErrBadRunID) {
			t.Errorf("Open(%q) = %v, want ErrBadRunID", id, err)
		}
	}
	if _, err := s.Open("missing"); errors.Is(err, ErrBadRunID) || !errors.Is(err, os.ErrNotExist) {
		t.Errorf("Open(missing) = %v, want a not-exist error", err)
	}
}

// S296 (*proposed*): stopped_from is stored for a stopped run and left out
// otherwise.
func TestStoppedFromRoundTripsAndIsOmittedWhenEmpty(t *testing.T) {
	s := newStore(t)
	record := rec("a")
	record.State = StateStopped
	record.StoppedFrom = StateImplement
	r, err := s.Create(record)
	if err != nil {
		t.Fatal(err)
	}
	again, err := s.Open("a")
	if err != nil || again.Snapshot().StoppedFrom != StateImplement {
		t.Fatalf("stopped_from after reopen: %q, %v", again.Snapshot().StoppedFrom, err)
	}
	if !strings.Contains(readFile(t, filepath.Join(r.Dir(), "run.json")), `"stopped_from": "implement"`) {
		t.Fatal("run.json lacks stopped_from")
	}
	if err := r.Update(func(rec *Record) { rec.StoppedFrom = "" }); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(readFile(t, filepath.Join(r.Dir(), "run.json")), "stopped_from") {
		t.Fatal("an empty stopped_from is written")
	}
}

func TestPruneRemovesRunTmpOfLandedRun(t *testing.T) {
	s := newStore(t)
	r := rec("landed")
	r.State = StateCommitted
	run, err := s.Create(r)
	if err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{filepath.Join(run.Dir(), "tmp", "asset"), filepath.Join(roleTempRoot(filepath.Dir(s.Dir), r.ID), "role"), filepath.Join(run.Dir(), "report.md")} {
		if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte("data"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := s.Prune(100, 0, func(Record) bool { return true }); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{filepath.Join(run.Dir(), "tmp"), roleTempRoot(filepath.Dir(s.Dir), r.ID)} {
		if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
			t.Errorf("%s still exists: %v", path, err)
		}
	}
	for _, path := range []string{filepath.Join(run.Dir(), "run.json"), filepath.Join(run.Dir(), "report.md")} {
		if _, err := os.Stat(path); err != nil {
			t.Errorf("%s missing: %v", path, err)
		}
	}
}

// TestPruneKeepsRunTmpOfUnlandedRun guards against pruning resumable runs.
// ork:passes-on-base
func TestPruneKeepsRunTmpOfUnlandedRun(t *testing.T) {
	s := newStore(t)
	for _, state := range []string{StateStopped, StateCommitted} {
		r := rec(state)
		r.State = state
		run, err := s.Create(r)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.MkdirAll(filepath.Join(run.Dir(), "tmp"), 0700); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := s.Prune(100, 0, func(Record) bool { return false }); err != nil {
		t.Fatal(err)
	}
	for _, state := range []string{StateStopped, StateCommitted} {
		if _, err := os.Stat(filepath.Join(s.RunDir(state), "tmp")); err != nil {
			t.Errorf("%s tmp missing: %v", state, err)
		}
	}
}
