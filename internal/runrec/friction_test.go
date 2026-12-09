// SPDX-License-Identifier: GPL-3.0-or-later

package runrec

import (
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// A pause-type friction event is recorded open and closed with the seconds the
// run spent paused when the run leaves the pause (S727, close-on-resume).
func TestPauseFrictionClosesWhenTheRunLeavesThePause(t *testing.T) {
	for _, kind := range []string{FrictionMergeConflict, FrictionStrayTracking} {
		for _, next := range []string{StateLand, StateStopped, StateImplement} {
			t.Run(kind+"/"+next, func(t *testing.T) {
				now := t0
				s := &Store{Dir: filepath.Join(t.TempDir(), "runs"), Now: func() time.Time { return now }}
				r, err := s.Create(rec("friction"))
				if err != nil {
					t.Fatal(err)
				}
				if err := r.Update(func(r *Record) { r.State = StatePaused; r.OpenFriction(kind, now) }); err != nil {
					t.Fatal(err)
				}
				now = now.Add(90 * time.Second)
				// A metadata write while paused leaves the event open.
				if err := r.Update(func(r *Record) { r.Reason = "still waiting" }); err != nil {
					t.Fatal(err)
				}
				if got := r.Snapshot().Friction; len(got) != 1 || !got[0].Open || got[0].Seconds != 0 {
					t.Fatalf("while paused: %+v, want one open event with 0 seconds", got)
				}
				now = now.Add(150 * time.Second)
				if err := r.Update(func(r *Record) { r.State = next }); err != nil {
					t.Fatal(err)
				}
				got := r.Snapshot().Friction
				if len(got) != 1 || got[0].Open || got[0].Seconds != 240 || got[0].Kind != kind || !got[0].At.Equal(t0) {
					t.Fatalf("after leaving the pause: %+v, want one closed event of 240 seconds", got)
				}
			})
		}
	}
}

// A rebuild wait is not a pause: the run's state does not close it.
func TestRebuildWaitFrictionIsNotClosedByAStateChange(t *testing.T) {
	now := t0
	s := &Store{Dir: filepath.Join(t.TempDir(), "runs"), Now: func() time.Time { return now }}
	r, err := s.Create(rec("friction"))
	if err != nil {
		t.Fatal(err)
	}
	if err := r.Update(func(r *Record) { r.OpenFriction(FrictionRebuildWait, now) }); err != nil {
		t.Fatal(err)
	}
	now = now.Add(5 * time.Minute)
	if err := r.Update(func(r *Record) { r.State = StateImplement }); err != nil {
		t.Fatal(err)
	}
	if got := r.Snapshot().Friction; len(got) != 1 || !got[0].Open || got[0].Seconds != 0 {
		t.Fatalf("%+v, want the rebuild wait still open", got)
	}
	if err := r.Update(func(r *Record) { r.CloseFriction(FrictionRebuildWait, now) }); err != nil {
		t.Fatal(err)
	}
	if got := r.Snapshot().Friction; len(got) != 1 || got[0].Open || got[0].Seconds != 300 {
		t.Fatalf("%+v, want a closed event of 300 seconds", got)
	}
}

func TestFrictionIsAbsentFromARecordWithNone(t *testing.T) {
	s := newStore(t)
	r, err := s.Create(rec("none"))
	if err != nil {
		t.Fatal(err)
	}
	if raw := readFile(t, filepath.Join(r.Dir(), "run.json")); strings.Contains(raw, `"friction"`) {
		t.Fatalf("run.json carries an empty friction field: %s", raw)
	}
}
