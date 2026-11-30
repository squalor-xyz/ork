// SPDX-License-Identifier: GPL-3.0-or-later

package tui

import (
	"errors"
	"fmt"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/squalor-xyz/ork/internal/adjcli"
	"github.com/squalor-xyz/ork/internal/registry"
	"github.com/squalor-xyz/ork/internal/slicercli"
	"github.com/squalor-xyz/ork/internal/source"
)

func bellWant(t *testing.T, h *harness, want int) {
	t.Helper()
	if h.bells != want {
		t.Fatalf("bells = %d, want %d", h.bells, want)
	}
}

func bellRead(h *harness, s source.Snapshot) {
	h.src.set(s)
	refreshProject(h, s.Project.Name)
}

func bellEngine(p registry.Project, state string) source.Snapshot {
	s := snap(p, nil, nil)
	s.EngineRuns = []source.EngineRun{{ID: "engine-1", State: state}}
	return s
}

func bellLedger(s source.Snapshot, state string) source.Snapshot {
	s.BoardRuns.Value = []slicercli.RelayRun{{ID: "run-1", State: state, Outcome: "fail"}}
	return s
}

func TestBellRingsWhenAnEngineRunEnds(t *testing.T) {
	for _, state := range []string{"committed", "stopped"} {
		t.Run(state, func(t *testing.T) {
			h := newHarness(t, four[0])
			bellRead(h, bellEngine(four[0], "implement"))
			bellWant(t, h, 0)
			bellRead(h, bellEngine(four[0], state))
			bellWant(t, h, 1)
			bellRead(h, bellEngine(four[0], state))
			bellWant(t, h, 1)
		})
	}
}

func TestBellRingsWhenALedgerOnlyRunEnds(t *testing.T) {
	h := newHarness(t, four[0])
	bellRead(h, bellLedger(snap(four[0], nil, nil), "active"))
	bellWant(t, h, 0)
	bellRead(h, bellLedger(snap(four[0], nil, nil), "ended"))
	bellWant(t, h, 1)
	bellRead(h, bellLedger(snap(four[0], nil, nil), "ended"))
	bellWant(t, h, 1)
}

func TestBellRingsOnceForALinkedEngineAndLedgerRun(t *testing.T) {
	for _, staggered := range []bool{false, true} {
		t.Run(map[bool]string{false: "together", true: "two-readings"}[staggered], func(t *testing.T) {
			h := newHarness(t, four[0])
			s := bellLedger(bellEngine(four[0], "implement"), "active")
			s.EngineRuns[0].RelayRun = "run-1"
			bellRead(h, s)
			s.EngineRuns[0].State = "committed"
			if !staggered {
				s.BoardRuns.Value[0].State = "ended"
			}
			bellRead(h, s)
			bellWant(t, h, 1)
			s.BoardRuns.Value[0].State = "ended"
			bellRead(h, s)
			bellWant(t, h, 1)
		})
	}
}

func TestBellDoesNotRingForARunAlreadyEndedAtStart(t *testing.T) {
	h := newHarness(t, four[0])
	s := bellLedger(bellEngine(four[0], "committed"), "ended")
	bellRead(h, s)
	bellWant(t, h, 0)
	bellRead(h, s)
	bellWant(t, h, 0)
}

func TestBellEndedRunsBaselineAgainAfterSetup(t *testing.T) {
	h := newHarness(t, four[0])
	bellRead(h, snap(four[0], nil, nil))
	bellRead(h, noSlicer(four[0]))
	s := bellLedger(bellEngine(four[0], "committed"), "ended")
	bellRead(h, s)
	bellWant(t, h, 0)
	bellRead(h, s)
	bellWant(t, h, 0)
	// A new end after setup still rings.
	s.EngineRuns = append(s.EngineRuns, source.EngineRun{ID: "new", State: "stopped"})
	bellRead(h, s)
	bellWant(t, h, 1)
}

func TestBellFailedBoardReadKeepsTheEndedRunsAndRingsNothing(t *testing.T) {
	h := newHarness(t, four[0])
	s := bellLedger(snap(four[0], nil, nil), "ended")
	bellRead(h, s)
	failed := snap(four[0], nil, nil)
	failed.BoardRuns.Err = errors.New("board unavailable")
	failed.BoardRuns.Value = []slicercli.RelayRun{{ID: "bad", State: "ended"}}
	bellRead(h, failed)
	bellWant(t, h, 0)
	bellRead(h, s)
	bellWant(t, h, 0)
	// An id supplied by the failed read must still be new on recovery.
	s.BoardRuns.Value = failed.BoardRuns.Value
	bellRead(h, s)
	bellWant(t, h, 1)
}

func TestBellRingsOncePerSnapshot(t *testing.T) {
	h := newHarness(t, four[0])
	bellRead(h, bellEngine(four[0], "implement"))
	withOpen(h, 1)
	s := h.src.snaps[four[0].Name]
	s = bellLedger(s, "ended")
	s.EngineRuns = bellEngine(four[0], "committed").EngineRuns
	bellRead(h, s)
	bellWant(t, h, 1)
}

func TestBellStillRingsWhenCountRises(t *testing.T) {
	for _, held := range []bool{false, true} {
		t.Run(map[bool]string{false: "open", true: "held"}[held], func(t *testing.T) {
			h := newHarness(t, four[0])
			bellRead(h, snap(four[0], nil, nil))
			withOpen(h, 1)
			s := h.src.snaps[four[0].Name]
			if held {
				s.Open.Value = nil
				s.Items.Value = []slicercli.Item{item("S1", "held", "needs-owner")}
			}
			bellRead(h, s)
			bellWant(t, h, 1)
		})
	}
}

func TestBellOffForAProjectWithBellOff(t *testing.T) {
	off := false
	p := four[0]
	p.Bell = &off
	for _, event := range []string{"open", "held", "end"} {
		t.Run(event, func(t *testing.T) {
			h := newHarness(t, p, four[1])
			bellRead(h, snap(p, nil, nil))
			s := snap(p, nil, nil)
			switch event {
			case "open":
				s.Open.Value = append(s.Open.Value, openRec(1, "bell.test", "bell question"))
			case "held":
				s.Items.Value = []slicercli.Item{item("S1", "bell held", "needs-owner")}
			case "end":
				s.EngineRuns = []source.EngineRun{{ID: "engine-1", State: "stopped"}}
			}
			bellRead(h, s)
			bellWant(t, h, 0)
			if v := compactSpaces(h.view()); !strings.Contains(v, "slicer 1") {
				t.Fatalf("muted project badge did not update: %s", v)
			}
			bellRead(h, snap(four[1], nil, nil))
			bellRead(h, bellEngine(four[1], "stopped"))
			bellWant(t, h, 1)
		})
	}
}

func TestBellOnWhenTheFieldIsAbsentOrTrue(t *testing.T) {
	on := true
	for _, value := range []*bool{nil, &on} {
		t.Run(map[bool]string{true: "absent", false: "true"}[value == nil], func(t *testing.T) {
			p := four[0]
			p.Bell = value
			h := newHarness(t, p)
			bellRead(h, snap(p, nil, nil))
			bellRead(h, bellEngine(p, "stopped"))
			bellWant(t, h, 1)
		})
	}
}

func TestBellSkipsUnavailableEngineRuns(t *testing.T) {
	h := newHarness(t, four[0])
	bellRead(h, snap(four[0], nil, nil))
	s := bellEngine(four[0], "stopped")
	s.EngineRuns[0].Unavailable = true
	bellRead(h, s)
	bellWant(t, h, 0)
	s.EngineRuns[0].Unavailable = false
	bellRead(h, s)
	bellWant(t, h, 1)
}

// sideRowOf returns the sidebar part (the first w columns) of the first screen
// row whose sidebar holds every one of the words, or "".
func sideRowOf(view string, w int, words ...string) string {
	for _, line := range strings.Split(view, "\n") {
		cells := []rune(line)
		if len(cells) < w {
			continue
		}
		side := string(cells[:w])
		ok := true
		for _, word := range words {
			ok = ok && strings.Contains(side, word)
		}
		if ok {
			return side
		}
	}
	return ""
}

func TestSidebarMarksAProjectWithBellOff(t *testing.T) {
	off, on := false, true
	for _, size := range []struct{ w, h, side int }{{100, 30, 28}, {80, 24, 20}} {
		t.Run(fmt.Sprintf("%dx%d", size.w, size.h), func(t *testing.T) {
			muted := four[0]
			muted.Bell = &off
			explicit := four[1]
			explicit.Bell = &on
			h := newHarness(t, muted, explicit, four[3])
			for _, p := range []registry.Project{muted, explicit, four[3]} {
				bellRead(h, snap(p, nil, nil))
			}
			h.m.Update(tea.WindowSizeMsg{Width: size.w, Height: size.h})
			view := plainView(h.m)
			vertical, _ := h.m.cfg.Theme.rules(false)
			row := sideRowOf(view, size.side, "slicer")
			if !strings.HasSuffix(row, "m"+vertical) {
				t.Fatalf("muted row %q does not end with m and the rule", row)
			}
			for _, name := range []string{"adjudicate", "agents", "Needs", "Running"} {
				row := sideRowOf(view, size.side, name)
				if row == "" || strings.HasSuffix(row, "m"+vertical) {
					t.Errorf("row of %s is %q, want a row with no m cue", name, row)
				}
			}
			// The badge of a muted row still follows the counts.
			s := snap(muted, []adjcli.Record{openRec(1, "bell.test", "q")}, nil)
			bellRead(h, s)
			bellWant(t, h, 0)
			h.m.Update(tea.WindowSizeMsg{Width: size.w, Height: size.h})
			row = sideRowOf(plainView(h.m), size.side, "slicer")
			if !strings.HasSuffix(row, " 1 m"+vertical) {
				t.Errorf("muted row after a rise is %q, want the badge 1 then the m cue", row)
			}
		})
	}
}

func TestSidebarBellOffMarkCostsTheLabelOneColumn(t *testing.T) {
	off := false
	long := "a-project-with-a-very-long-name"
	const w = 28
	build := func(bell *bool, mutate func(h *harness)) (rows []string, row string) {
		p := proj(long, true)
		p.Bell = bell
		h := newHarness(t, p, four[1])
		bellRead(h, snap(p, nil, nil))
		bellRead(h, snap(four[1], nil, nil))
		if mutate != nil {
			mutate(h)
		}
		h.m.Update(tea.WindowSizeMsg{Width: 100, Height: 30})
		for _, l := range h.m.sidebar(w, 30) {
			plain := sgr.ReplaceAllString(l, "")
			rows = append(rows, plain)
			if strings.Contains(plain, "a-project") {
				row = plain
			}
		}
		return rows, row
	}
	mutedRows, muted := build(&off, nil)
	_, plain := build(nil, nil)
	for i, r := range mutedRows {
		if lipgloss.Width(r) != w {
			t.Errorf("muted sidebar row %d is %d wide, want %d: %q", i, lipgloss.Width(r), w, r)
		}
	}
	labelOf := func(row string) string { return row[:strings.Index(row, "...")] }
	if got, want := len([]rune(labelOf(muted))), len([]rune(labelOf(plain)))-1; got != want {
		t.Errorf("muted label is %d columns before the ellipsis, want %d (one less than %q)", got, want, plain)
	}
	if !strings.HasSuffix(muted, "m│") || strings.Contains(plain, "m│") {
		t.Errorf("rows: muted %q, plain %q", muted, plain)
	}
	// No slicer, and a removed project, keep the m and the badge.
	for badge, mutate := range map[string]func(h *harness){
		"no slicer": func(h *harness) { bellRead(h, noSlicer(h.m.projects[0].reg)) },
		"removed":   func(h *harness) { h.m.projects[0].snap.Unavailable = true },
	} {
		rows, row := build(&off, mutate)
		if !strings.Contains(row, badge) || !strings.HasSuffix(row, "m│") {
			t.Errorf("%s row is %q, want its badge and the m cue", badge, row)
		}
		for i, r := range rows {
			if lipgloss.Width(r) != w {
				t.Errorf("%s: sidebar row %d is %d wide, want %d: %q", badge, i, lipgloss.Width(r), w, r)
			}
		}
	}
}

// A muted row (adj 702) cuts its name first with no ellipsis and keeps the badge
// and the m cue at every sidebar width; the badge is cut from the right only
// when it alone exceeds the row (S688, adj 733).
func TestSidebarMutedRowFitsAndKeepsTheCueInANarrowSidebar(t *testing.T) {
	off := false
	badges := []struct {
		name   string
		badge  string
		mutate func(h *harness, p registry.Project)
	}{
		{"no slicer", " no slicer", func(h *harness, p registry.Project) { bellRead(h, noSlicer(p)) }},
		{"removed", " removed", func(h *harness, p registry.Project) { h.m.projects[0].snap.Unavailable = true }},
		{"count", " 1", func(h *harness, p registry.Project) {
			bellRead(h, snap(p, []adjcli.Record{openRec(1, "bell.test", "q")}, nil))
		}},
	}
	for _, b := range badges {
		for w := 13; w <= 20; w++ {
			t.Run(fmt.Sprintf("%s/%d", b.name, w), func(t *testing.T) {
				p := proj("a-project-with-a-very-long-name", true)
				p.Bell = &off
				h := newHarness(t, p)
				bellRead(h, snap(p, nil, nil))
				b.mutate(h, p)
				h.m.Update(tea.WindowSizeMsg{Width: 100, Height: 30})
				lines := h.m.sidebar(w, 30)
				for i, l := range lines {
					plain := sgr.ReplaceAllString(l, "")
					if got := lipgloss.Width(plain); got != w {
						t.Errorf("sidebar row %d is %d wide, want %d: %q", i, got, w, plain)
					}
				}
				// Rows: the header, Running, Needs you, then the project.
				row := sgr.ReplaceAllString(lines[3], "")
				if !strings.HasSuffix(row, "m│") {
					t.Errorf("muted row is %q, want it to end with m and the rule", row)
				}
				if lipgloss.Width(b.badge) <= w-5 && !strings.Contains(row, b.badge) {
					t.Errorf("muted row is %q, want the whole badge %q", row, b.badge)
				}
				if w-5-lipgloss.Width(b.badge) < 3 && strings.Contains(row, "...") {
					t.Errorf("muted row is %q, want no ellipsis when the name has under 3 columns", row)
				}
			})
		}
	}
}

func TestBellEngineBaselineWaitsForAGoodRunRead(t *testing.T) {
	h := newHarness(t, four[0])
	failed := snap(four[0], nil, nil)
	failed.EngineRunsError = "run record bad"
	bellRead(h, failed)
	bellWant(t, h, 0)
	// The first good read holds an old run: it is the baseline, not a ring.
	s := bellEngine(four[0], "committed")
	bellRead(h, s)
	bellWant(t, h, 0)
	s.EngineRuns = append(s.EngineRuns, source.EngineRun{ID: "new", State: "stopped"})
	bellRead(h, s)
	bellWant(t, h, 1)
}

func TestBellFailedRunReadKeepsTheEndedRunsAndRingsNothing(t *testing.T) {
	h := newHarness(t, four[0])
	s := bellEngine(four[0], "committed")
	bellRead(h, s)
	failed := snap(four[0], nil, nil)
	failed.EngineRunsError = "run record bad"
	bellRead(h, failed)
	bellWant(t, h, 0)
	bellRead(h, s)
	bellWant(t, h, 0)
	// A run the failed read lists is not recorded, so it is new on recovery.
	failed.EngineRuns = []source.EngineRun{{ID: "late", State: "stopped"}}
	bellRead(h, failed)
	bellWant(t, h, 0)
	s.EngineRuns = failed.EngineRuns
	bellRead(h, s)
	bellWant(t, h, 1)
}

func TestBellBoardBaselineWaitsForGoodRead(t *testing.T) {
	h := newHarness(t, four[0])
	s := bellLedger(snap(four[0], nil, nil), "ended")
	s.BoardRuns.Err = errors.New("board unavailable")
	bellRead(h, s)
	bellWant(t, h, 0)
	s.BoardRuns.Err = nil
	bellRead(h, s)
	bellWant(t, h, 0)
	s.BoardRuns.Value = append(s.BoardRuns.Value, slicercli.RelayRun{ID: "new", State: "ended"})
	bellRead(h, s)
	bellWant(t, h, 1)
}
