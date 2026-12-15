// SPDX-License-Identifier: GPL-3.0-or-later

package tui

import (
	"fmt"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
)

// S1860 (adj 1164): a project muted with --mute ends its sidebar row with an x
// in the cue column, apart from the bell-off m (adj 702). Either cue takes one
// column, and a project both muted and bell-off shows the x only.
func TestSidebarMutedProjectCue(t *testing.T) {
	off := false
	const name = "a-project-with-a-very-long-name"
	// row returns the project's sidebar row at width w (the project is the
	// fourth line: header, Running, Needs you, then the project), raw and plain.
	row := func(t *testing.T, mute bool, bell *bool, w int) (raw, plain, vertical string) {
		t.Helper()
		p := proj(name, true)
		p.Muted = mute
		p.Bell = bell
		h := newHarness(t, p)
		bellRead(h, snap(p, nil, nil))
		h.m.Update(tea.WindowSizeMsg{Width: 100, Height: 30})
		vertical, _ = h.m.cfg.Theme.rules(false)
		raw = h.m.sidebar(w, 30)[3]
		return raw, sgr.ReplaceAllString(raw, ""), vertical
	}
	for w := 13; w <= 24; w++ {
		t.Run(fmt.Sprintf("width-%d", w), func(t *testing.T) {
			_, plain, vertical := row(t, false, nil, w)
			mutedRaw, muted, _ := row(t, true, nil, w)
			_, both, _ := row(t, true, &off, w)
			_, bell, _ := row(t, false, &off, w)
			for _, r := range []string{plain, muted, both, bell} {
				if got := lipgloss.Width(r); got != w {
					t.Errorf("sidebar row is %d wide, want %d: %q", got, w, r)
				}
			}
			if !strings.HasSuffix(muted, "x"+vertical) {
				t.Errorf("muted row is %q, want it to end with the x cue and the rule", muted)
			}
			if !strings.HasSuffix(both, "x"+vertical) || both != muted {
				t.Errorf("muted and bell-off row is %q, want the x cue only, as the muted row %q", both, muted)
			}
			if !strings.HasSuffix(bell, "m"+vertical) {
				t.Errorf("bell-off row is %q, want it to end with the m cue and the rule", bell)
			}
			if strings.Contains(plain, "x") || strings.HasSuffix(plain, "m"+vertical) {
				t.Errorf("plain row is %q, want no cue", plain)
			}
			if w == 24 {
				// The cue takes a column, so the label gives up one as for m.
				labelOf := func(row string) int { return len([]rune(row[:strings.Index(row, "...")])) }
				if got, want := labelOf(muted), labelOf(plain)-1; got != want {
					t.Errorf("muted label is %d columns before the ellipsis, want %d: %q", got, want, mutedRaw)
				}
			}
		})
	}
	// A muted row is dim unless it is the active row, as the m cue is.
	t.Run("dim-unless-active", func(t *testing.T) {
		for _, active := range []int{0, 1} {
			p := proj(name, true)
			p.Muted = true
			h := newHarness(t, p, four[1])
			bellRead(h, snap(p, nil, nil))
			bellRead(h, snap(four[1], nil, nil))
			h.m.active = active
			h.m.Update(tea.WindowSizeMsg{Width: 100, Height: 30})
			var raw string
			for _, l := range h.m.sidebar(28, 30) {
				if strings.Contains(sgr.ReplaceAllString(l, ""), "a-project") {
					raw = l
				}
			}
			if raw == "" {
				t.Fatalf("active %d: no sidebar row for the muted project", active)
			}
			vertical, _ := h.m.cfg.Theme.rules(false)
			if active == 0 {
				if !strings.HasSuffix(sgr.ReplaceAllString(raw, ""), "x"+vertical) {
					t.Errorf("active muted row is %q, want the x cue and the rule", raw)
				}
				continue
			}
			if !strings.HasSuffix(raw, h.m.cfg.Theme.Dim.Render("x")+vertical) {
				t.Errorf("inactive muted row is %q, want the dim x cue and the rule", raw)
			}
		}
	})
}
