// SPDX-License-Identifier: GPL-3.0-or-later

package tui

import (
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/squalor-xyz/ork/internal/daemon"
	"reflect"
	"regexp"
	"strings"
	"testing"

	"github.com/squalor-xyz/ork/internal/slicercli"
	"github.com/squalor-xyz/ork/internal/source"
)

func roadmapHarness(t *testing.T) *harness {
	t.Helper()
	h := newHarness(t, proj("ork", false), proj("other", false))
	// JSON keeps these behavioral tests runnable before Deps is implemented.
	var s source.Snapshot
	if err := json.Unmarshal([]byte(`{
 "Items":{"Value":[
 {"id":"S90","title":"Full ninety","short_title":"Ninety","status":"open","has_slice":true,"fields":{"size":"M","effort":2,"pass":"v1.0"},"claim":{"owner":"SECRET-CLAIM"}},
 {"id":"S02","title":"Two","status":"open","has_slice":true,"fields":{"size":"S","effort":1,"pass":"v1.0"}},
 {"id":"S03","title":"Started","status":"started","has_slice":true,"fields":{"pass":"v1.1"}},
 {"id":"S04","title":"Unspecified","status":"open","has_slice":false,"fields":{"pass":"v1.1"}}]},
 "Deps":{"Value":[{"id":"S90"},{"id":"S03"},{"id":"S04"}]},
 "Goals":{"Value":{"goals":"Keep the owner informed","records":{"goal":[{"id":"C01","title":"Visible progress","body":"Across projects"}]}}}
 }`), &s); err != nil {
		t.Fatal(err)
	}
	s.Project = proj("ork", false)
	h.src.set(s)
	h.start()
	h.m.switchTo(0)
	h.m.view = 3
	return h
}

func TestRoadmapGroupsByTheReleaseTargetWhenPassIsAbsent(t *testing.T) {
	items := []slicercli.Item{{Fields: slicercli.Fields{ReleaseTarget: "v1.2"}}, {Fields: slicercli.Fields{ReleaseTarget: "v1.2", Pass: "old"}}, {Fields: slicercli.Fields{Pass: "v1.1"}}}
	got := passRuns(items)
	if len(got) != 2 || got[0].pass != "v1.2" || got[0].n != 2 || got[1].pass != "v1.1" {
		t.Fatalf("groups: %+v", got)
	}
}

func roadmapGoalsHarness(t *testing.T) *harness {
	t.Helper()
	h := roadmapHarness(t)
	g := h.m.projects[0].snap.Goals.Value
	for i := 2; i <= 6; i++ {
		g.Records.Goal = append(g.Records.Goal, slicercli.GoalRecord{
			ID: fmt.Sprintf("C%02d", i), Title: fmt.Sprintf("Extra goal %d", i),
		})
	}
	h.m.Update(tea.WindowSizeMsg{Width: 80, Height: 10})
	return h
}

func roadmapLinesAbove(t *testing.T, v string) int {
	t.Helper()
	end := strings.Index(v, " lines above")
	if end < 0 {
		return 0
	}
	start := strings.LastIndex(v[:end], "+")
	var n int
	if start < 0 {
		t.Fatalf("missing marker number:\n%s", v)
	}
	if _, err := fmt.Sscanf(v[start:end], "+%d", &n); err != nil {
		t.Fatal(err)
	}
	return n
}

func TestRoadmapPageUpAtTopScrollsGoalsIntoView(t *testing.T) {
	h := roadmapGoalsHarness(t)
	v := plainView(h.m)
	if roadmapLinesAbove(t, v) == 0 || strings.Contains(v, "Visible progress") {
		t.Fatalf("fixture must hide the first goal:\n%s", v)
	}
	for _, page := range []struct {
		above int
		goal  string
	}{{7, "Extra goal 5"}, {4, "Extra goal 2"}, {0, "Visible progress"}} {
		h.send(press("pgup"))
		v = plainView(h.m)
		if got := roadmapLinesAbove(t, v); got != page.above || !strings.Contains(v, page.goal) || h.m.roadmapCursor != 0 {
			t.Fatalf("pgup did not reveal earlier Goals with cursor 0: above %d, want %d with %s, cursor %d\n%s", got, page.above, page.goal, h.m.roadmapCursor, v)
		}
	}
	if !strings.Contains(v, "Goals") || !strings.Contains(v, "Visible progress") {
		t.Fatalf("pgup did not reach the Goals heading and first goal:\n%s", v)
	}
	h.send(press("pgup"))
	if got := plainView(h.m); got != v {
		t.Fatalf("pgup moved past the top:\n%s", got)
	}
}

func TestRoadmapUpAtTopScrollsOneLine(t *testing.T) {
	h := roadmapGoalsHarness(t)
	v := plainView(h.m)
	for above := roadmapLinesAbove(t, v); above > 0; above = roadmapLinesAbove(t, v) {
		h.send(press("up"))
		v = plainView(h.m)
		if got := roadmapLinesAbove(t, v); got != above-1 || h.m.roadmapCursor != 0 {
			t.Fatalf("up must reveal one line with cursor 0: above %d -> %d, cursor %d\n%s", above, got, h.m.roadmapCursor, v)
		}
	}
	h.send(press("up"))
	if got := plainView(h.m); got != v {
		t.Fatalf("up moved past the top:\n%s", got)
	}
}

func TestRoadmapHomeScrollsToGoalsOnlyFromTheFirstRow(t *testing.T) {
	h := roadmapGoalsHarness(t)
	first := plainView(h.m)
	h.m.roadmapCursor = 3
	h.send(press("home"))
	if got := plainView(h.m); got != first || h.m.roadmapCursor != 0 {
		t.Fatalf("home from a later row must only select row 0:\n%s", got)
	}
	h.send(press("home"))
	v := plainView(h.m)
	if roadmapLinesAbove(t, v) != 0 || !strings.Contains(v, "Goals") || h.m.roadmapCursor != 0 {
		t.Fatalf("home on row 0 must show the Goals heading:\n%s", v)
	}
}

func TestRoadmapGoalsLiftDropsWhenTheCursorMoves(t *testing.T) {
	for _, k := range []string{"down", "pgdown", "G", "{", "}"} {
		t.Run(k, func(t *testing.T) {
			h := roadmapGoalsHarness(t)
			// Compare the same cursor key with and without a lift.
			h.send(press(k))
			want, cursor := plainView(h.m), h.m.roadmapCursor
			h.m.roadmapCursor = 0
			h.send(press("home"))
			if !strings.Contains(plainView(h.m), "Goals") {
				t.Fatal("home did not lift to Goals")
			}
			h.send(press(k))
			if got := plainView(h.m); got != want || h.m.roadmapCursor != cursor {
				t.Fatalf("%s did not end the lift and follow cursor %d:\n%s\nwant:\n%s", k, cursor, got, want)
			}
			if k == "G" && !strings.Contains(want, "S04") {
				t.Fatalf("G must show the last row:\n%s", want)
			}
			if cursor != 0 {
				h.send(press("home"))
			}
			before := roadmapLinesAbove(t, plainView(h.m))
			h.send(press("pgup"))
			if got := plainView(h.m); roadmapLinesAbove(t, got) >= before || h.m.roadmapCursor != 0 {
				t.Fatalf("pgup could not lift again from row 0:\n%s", got)
			}
		})
	}
}

func TestRoadmapGoalsLiftDropsWhenSwitching(t *testing.T) {
	for _, tc := range []struct {
		name       string
		switchBack func(*Model)
	}{
		{"view", func(m *Model) {
			m.showView(decisionsView)
			m.showView(roadmapView)
		}},
		{"project", func(m *Model) {
			m.switchTo(1)
			m.switchTo(0)
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := roadmapGoalsHarness(t)
			want := plainView(h.m)
			h.send(press("home"))
			if got := plainView(h.m); got == want {
				t.Fatal("home must lift before switching")
			}
			tc.switchBack(h.m)
			if got := plainView(h.m); got != want {
				t.Fatalf("%s switch retained the Goals lift:\n%s\nwant:\n%s", tc.name, got, want)
			}
		})
	}
}

func TestRoadmapGoalsLiftMarkerNamesTheCursorRow(t *testing.T) {
	marker := regexp.MustCompile(`(?m)(?:^|│)\s*\+\d+ more lines, cursor: S90\s*$`)
	for _, tc := range []struct {
		name       string
		keys       []string
		switchView bool
		wantCue    bool
	}{
		{name: "no lift"},
		{name: "home", keys: []string{"home"}, wantCue: true},
		{name: "pgup", keys: []string{"pgup"}, wantCue: true},
		{name: "down", keys: []string{"home", "down"}},
		{name: "down then home", keys: []string{"home", "down", "home"}},
		{name: "view switch", keys: []string{"home"}, switchView: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := roadmapGoalsHarness(t)
			for _, k := range tc.keys {
				h.send(press(k))
			}
			if tc.switchView {
				h.m.showView(decisionsView)
				h.m.showView(roadmapView)
			}
			v := plainView(h.m)
			if tc.wantCue {
				if !marker.MatchString(v) {
					t.Fatalf("lifted marker must name cursor S90:\n%s", v)
				}
			} else if strings.Contains(v, "cursor:") {
				t.Fatalf("unlifted view must not name a hidden cursor:\n%s", v)
			}
		})
	}
}

func TestRoadmapEnterWhileLiftedOpensTheCuedRow(t *testing.T) {
	h := roadmapGoalsHarness(t)
	h.send(press("home"))
	v := plainView(h.m)
	marker := regexp.MustCompile(`(?m)(?:^|│)\s*\+\d+ more lines, cursor: (\S+)\s*$`)
	match := marker.FindStringSubmatch(v)
	if len(match) != 2 || match[1] != "S90" {
		t.Fatalf("lifted marker must cue S90 before enter:\n%s", v)
	}
	h.m.Update(press("enter"))
	if h.m.itemPane == nil || h.m.itemPane.id != match[1] {
		t.Fatalf("enter must open cued row %s, got pane %+v", match[1], h.m.itemPane)
	}
}

func TestRoadmapListsItemsInSlicerOrder(t *testing.T) {
	h := roadmapHarness(t)
	v := h.view()
	if rowsWith(v, "·", "S90", "Ninety", "M2") != 1 ||
		rowsWith(v, "S02", "Two", "S1") != 1 ||
		strings.Index(v, "S90") >= strings.Index(v, "S02") {
		t.Fatalf("missing ordered roadmap rows and fields:\n%s", v)
	}
	if strings.Contains(v, "Full ninety") {
		t.Fatal("short title was not used")
	}
}

func TestRoadmapReadinessFromDeps(t *testing.T) {
	h := roadmapHarness(t)
	v := h.view()
	for _, id := range []string{"S02", "S03", "S04"} {
		if rowsWith(v, id) != 1 || rowsWith(v, id, "·") != 0 {
			t.Errorf("%s must not be ready:\n%s", id, v)
		}
	}
	if rowsWith(v, "S90", "·") != 1 || strings.Contains(v, "SECRET-CLAIM") || strings.Contains(v, "elsewhere") {
		t.Fatalf("readiness/claim:\n%s", v)
	}
	// A failed deps call must not use its retained value as readiness.
	s := h.m.projects[0].snap
	s.Deps.Err = errors.New("deps broke")
	h.m.projects[0].snap = s
	v = h.view()
	if rowsWith(v, "S90", "?") != 1 || !strings.Contains(v, "deps broke") || rowsWith(v, "S90", "·") != 0 {
		t.Fatalf("unknown deps:\n%s", v)
	}
}

func TestRoadmapGoalsHeadTheScreen(t *testing.T) {
	h := roadmapHarness(t)
	v := h.view()
	if !strings.Contains(v, "Keep the owner informed") || !strings.Contains(v, "Visible progress") ||
		strings.Index(v, "Keep the owner informed") > strings.Index(v, "S90") {
		t.Fatalf("goals must head rows:\n%s", v)
	}
	h.m.projects[0].snap.Goals.Err = errors.New("goals: precise failure")
	v = h.view()
	if !strings.Contains(v, "goals: precise failure") || !strings.Contains(v, "S90") {
		t.Fatalf("goals error blanked items:\n%s", v)
	}
}

type roadmapLive struct {
	fakeLive
	calls  []string
	writes int
	detail *slicercli.Detail
	err    error
}

func (l *roadmapLive) ItemShow(_ context.Context, p, id string) (*slicercli.Detail, error) {
	l.calls = append(l.calls, p+" "+id)
	return l.detail, l.err
}
func (l *roadmapLive) Approve(context.Context, string) error        { l.writes++; return nil }
func (l *roadmapLive) Stop(context.Context, string) error           { l.writes++; return nil }
func (l *roadmapLive) Retry(context.Context, string) error          { l.writes++; return nil }
func (l *roadmapLive) Answer(context.Context, string, string) error { l.writes++; return nil }

func TestRoadmapDetailLoadsOnEnter(t *testing.T) {
	h := roadmapHarness(t)
	l := &roadmapLive{detail: &slicercli.Detail{Item: slicercli.Item{ID: "S90", Title: "Detail title"}, Slice: &slicercli.Spec{Title: "Spec title", Size: "M", Lead: []string{"The lead"}, Sections: []slicercli.Section{{Heading: "Why", Body: "A wrapped body"}}}}}
	h.m.cfg.Live = l
	_, cmd := h.m.Update(press("enter"))
	if cmd == nil || len(l.calls) != 0 || !strings.Contains(h.view(), "pending: item.show") || strings.Contains(h.view(), "A wrapped body") {
		t.Fatalf("detail must load in command and show pending:\n%s", h.view())
	}
	h.m.Update(cmd())
	v := h.view()
	for _, word := range []string{"Spec title", "The lead", "M", "Why", "A wrapped body"} {
		if !strings.Contains(v, word) {
			t.Errorf("detail missing %q:\n%s", word, v)
		}
	}
	if len(l.calls) != 1 || l.calls[0] != "ork S90" {
		t.Fatalf("calls: %v", l.calls)
	}
	h.m.Update(press("esc"))
	if v := h.view(); !strings.Contains(v, "Ninety") || strings.Contains(v, "A wrapped body") {
		t.Fatalf("Esc did not return:\n%s", v)
	}
}

func TestRoadmapDetailErrorsAndStaleResults(t *testing.T) {
	h := roadmapHarness(t)
	l := &roadmapLive{err: errors.New("detail failed")}
	h.m.cfg.Live = l
	_, cmd := h.m.Update(press("enter"))
	if cmd == nil {
		t.Fatal("Enter returned no item.show command")
	}
	msg := cmd()
	h.m.Update(press("esc"))
	h.m.Update(press("down"))
	h.m.Update(msg)
	if strings.Contains(h.view(), "detail failed") {
		t.Fatal("closed result reopened detail")
	}
	_, cmd = h.m.Update(press("enter"))
	h.m.Update(cmd())
	if !strings.Contains(h.view(), "detail failed") {
		t.Fatal("detail error lost")
	}
	h.m.Update(press("esc"))
	_, cmd = h.m.Update(press("enter"))
	msg = cmd()
	h.m.switchTo(1)
	h.m.Update(msg)
	if strings.Contains(h.view(), "detail failed") {
		t.Fatal("other project's result shown")
	}
}

func TestRoadmapWritesNothing(t *testing.T) {
	for _, state := range []string{"awaiting-approval", "paused", "implement"} {
		for _, detail := range []bool{false, true} {
			h := roadmapHarness(t)
			l := &newLive{}
			h.m.cfg.Live = l
			h.m.projects[0].snap.EngineRuns = []source.EngineRun{{ID: "engine", Item: "S90", State: state, Pending: "question"}}
			if detail {
				_, cmd := h.m.Update(press("enter"))
				if cmd != nil {
					h.m.Update(cmd())
				}
			}
			for _, k := range []string{"a", "x", "t", "y", "enter", "hello", "esc", "N", "typed note", "esc", "down", "up", "j", "k", "n", "enter", "typed title", "esc", "p", "?", "?", "s", "s", "/", "esc", "r"} {
				// Refresh from r is a read and is allowed.
				_, cmd := h.m.Update(press(k))
				for _, msg := range exec(cmd) {
					if _, ok := msg.(noticeMsg); !ok {
						h.m.Update(msg)
					}
				}
			}
			if l.writes != 0 {
				t.Fatalf("%s detail=%v made %d writes", state, detail, l.writes)
			}
		}
	}
}

func TestTabReachesTheRoadmapView(t *testing.T) {
	h := roadmapHarness(t)
	h.m.view = 0
	h.m.Update(press("tab")) // Questions
	h.m.Update(press("tab")) // Waves
	h.m.Update(press("tab"))
	if h.m.view != 3 {
		t.Fatalf("tab reached %d, want Roadmap", h.m.view)
	}
	h.m.Update(press("shift+tab")) // Waves
	h.m.Update(press("shift+tab")) // Questions
	h.m.Update(press("shift+tab"))
	if h.m.view != 0 {
		t.Fatalf("shift+tab reached %d", h.m.view)
	}
}

func TestRoadmapNeedsAProject(t *testing.T) {
	h := roadmapHarness(t)
	h.m.switchTo(-1)
	if v := h.view(); !strings.Contains(strings.ToLower(v), "select a project") || strings.Contains(v, "S90") {
		t.Fatalf("Needs you:\n%s", v)
	}
}

func TestRoadmapCursorChoosesDetailAndRejectsStaleReplies(t *testing.T) {
	h := roadmapHarness(t)
	l := &roadmapLive{err: errors.New("obsolete")}
	h.m.cfg.Live = l
	_, cmd := h.m.Update(press("enter"))
	stale := cmd()
	h.m.Update(press("esc"))
	h.m.Update(press("down"))
	_, cmd = h.m.Update(press("enter"))
	if cmd == nil {
		t.Fatal("second row did not open")
	}
	h.m.Update(stale)
	if v := h.view(); strings.Contains(v, "obsolete") || !strings.Contains(v, "pending: item.show") {
		t.Fatalf("old item result accepted:\n%s", v)
	}
	l.err = nil
	l.detail = &slicercli.Detail{Item: slicercli.Item{Title: "Second item"}}
	h.m.Update(cmd())
	if len(l.calls) != 2 || l.calls[1] != "ork S02" || !strings.Contains(h.view(), "Second item") {
		t.Fatalf("cursor target: %v\n%s", l.calls, h.view())
	}
	h.m.Update(press("esc"))
	// An older request for the same item must also be ignored after reopening.
	l.detail = &slicercli.Detail{Item: slicercli.Item{Title: "Obsolete same-item detail"}}
	_, cmd = h.m.Update(press("enter"))
	older := cmd()
	h.m.Update(press("esc"))
	h.m.Update(press("enter"))
	h.m.Update(older)
	if v := h.view(); !strings.Contains(v, "pending: item.show") || strings.Contains(v, "Obsolete same-item detail") {
		t.Fatalf("old request replaced new request:\n%s", v)
	}
}

func TestRoadmapItemErrorKeepsGoalsAndDetailFits(t *testing.T) {
	h := roadmapHarness(t)
	h.m.projects[0].snap.Items.Err = errors.New("items exact failure")
	if v := h.view(); !strings.Contains(v, "items exact failure") || !strings.Contains(v, "Keep the owner informed") {
		t.Fatalf("items error:\n%s", v)
	}
	_, cmd := h.m.Update(press("enter"))
	if cmd != nil {
		t.Fatal("failed Items opened a detail")
	}
	h.m.projects[0].snap.Items.Err = nil
	h.m.cfg.Live = &roadmapLive{detail: &slicercli.Detail{Slice: &slicercli.Spec{
		Title: strings.Repeat("Long title ", 10), Lead: []string{strings.Repeat("Long lead ", 15)}, Sections: []slicercli.Section{{Heading: "Why", Body: strings.Repeat("Long body ", 80)}}}}}
	_, cmd = h.m.Update(press("enter"))
	h.m.Update(cmd())
	h.m.Update(tea.WindowSizeMsg{Width: 40, Height: 12})
	v := plainView(h.m)
	if len(strings.Split(v, "\n")) != 12 {
		t.Fatalf("wrong height: %s", v)
	}
	for _, line := range strings.Split(v, "\n") {
		if lipgloss.Width(line) > 40 {
			t.Fatalf("overwide: %q", line)
		}
	}
}

func TestRoadmapCursorMovesAfterListShrinks(t *testing.T) {
	for _, keys := range [][]string{{"up"}, {"down", "up"}} {
		t.Run(strings.Join(keys, "-"), func(t *testing.T) {
			h := roadmapHarness(t)
			for i := 0; i < 3; i++ {
				h.m.Update(press("down"))
			}
			if h.m.roadmapCursor != 3 {
				t.Fatalf("cursor = %d, want last row 3", h.m.roadmapCursor)
			}
			s := h.m.projects[0].snap
			s.Items.Value = s.Items.Value[:2]
			h.m.Update(snapshotMsg{name: "ork", snap: s})
			v := h.m.roadmap(100)
			if v.sel < 0 || !strings.Contains(v.body[v.sel], "S02") {
				t.Fatalf("shrunken list must select its last row: %+v", v)
			}
			for _, key := range keys {
				h.m.Update(press(key))
				want, cursor := "S90", 0
				if key == "down" {
					want, cursor = "S02", 1
				}
				v = h.m.roadmap(100)
				if h.m.roadmapCursor != cursor || v.sel < 0 || !strings.Contains(v.body[v.sel], want) {
					t.Fatalf("%s after shrink: cursor = %d, want %d (%s); view: %+v", key, h.m.roadmapCursor, cursor, want, v)
				}
			}
		})
	}
}

func TestRoadmapMoveViewResetsDetailAndCursor(t *testing.T) {
	h := roadmapHarness(t)
	h.m.cfg.Live = &roadmapLive{detail: &slicercli.Detail{Item: slicercli.Item{Title: "Detail before tab"}}}
	h.m.Update(press("down"))
	_, cmd := h.m.Update(press("enter"))
	if cmd == nil {
		t.Fatal("second row did not open")
	}
	h.m.Update(cmd())
	if !strings.Contains(h.view(), "Detail before tab") {
		t.Fatal("detail did not load")
	}
	h.m.Update(press("tab"))
	if h.m.view == roadmapView {
		t.Fatal("tab did not leave Roadmap")
	}
	h.m.Update(press("shift+tab"))
	if h.m.view != roadmapView {
		t.Fatal("shift+tab did not return to Roadmap")
	}
	if h.m.roadmapCursor != 0 {
		t.Errorf("cursor = %d, want 0", h.m.roadmapCursor)
	}
	if v := h.view(); !strings.Contains(v, "Ninety") || !strings.Contains(v, "Two") || strings.Contains(v, "Detail before tab") {
		t.Fatalf("view change did not return to the list:\n%s", v)
	}
}

func TestRoadmapUnusedSizeAndEffortShowDashes(t *testing.T) {
	h := roadmapHarness(t)
	v := h.view()
	for _, id := range []string{"S03", "S04"} {
		if rowsWith(v, id, "--") != 1 {
			t.Errorf("%s must show unused size and effort as dashes:\n%s", id, v)
		}
	}
	if rowsWith(v, "S90", "M2") != 1 || rowsWith(v, "S02", "S1") != 1 {
		t.Fatalf("used size and effort changed:\n%s", v)
	}
}

func (l *roadmapLive) AnswerAction(ctx context.Context, a daemon.RunAction) (string, error) {
	return "", l.Answer(ctx, a.Run, a.Text)
}

func TestRoadmapHeaderCountsParked(t *testing.T) {
	for _, openStarted := range []bool{false, true} {
		t.Run(fmt.Sprint(openStarted), func(t *testing.T) {
			h := roadmapHarness(t)
			h.m.projects[0].snap.Items.Value[3].Status = "parked"
			want := "Roadmap  1 ready of 4, 2 open, 1 parked, 1 other"
			if openStarted {
				h.m.projects[0].snap.Items.Value[2].Status = "open"
				want = "Roadmap  2 ready of 4, 3 open, 1 parked"
			}
			body := stripANSI(strings.Join(h.m.roadmap(100).body, "\n"))
			if !strings.Contains(body, want) {
				t.Fatalf("heading missing %q:\n%s", want, body)
			}
		})
	}
}

func TestRoadmapHeaderCarriesCounts(t *testing.T) {
	h := roadmapHarness(t)
	body := strings.Join(h.m.roadmap(80).body, "\n")
	if !strings.Contains(body, "Roadmap  1 ready of 4, 3 open, 1 other") {
		t.Fatal("mixed status counts missing")
	}
	h.m.projects[0].snap.Items.Value[2].Status = "open"
	if !strings.Contains(strings.Join(h.m.roadmap(80).body, "\n"), "Roadmap  2 ready of 4, all open") {
		t.Fatal("all-open counts missing")
	}
}
func TestRoadmapSizeEffortColumn(t *testing.T) {
	h := roadmapHarness(t)
	ov := h.m.roadmap(60)
	for _, line := range ov.body {
		plain := sgr.ReplaceAllString(line, "")
		if strings.Contains(plain, "S90") || strings.Contains(plain, "S02") {
			if lipgloss.Width(line) != 60 || !(strings.HasSuffix(plain, "M2") || strings.HasSuffix(plain, "S1")) {
				t.Errorf("compact right column missing: %q", plain)
			}
			if strings.Contains(plain, "open") || strings.Contains(plain, "effort") || strings.Contains(plain, "ready") {
				t.Errorf("repeated metadata: %q", plain)
			}
		}
	}
	h.m.roadmapCursor = 1
	if !strings.Contains(strings.Join(h.m.roadmap(60).body, "\n"), h.m.cfg.Theme.Dim.Render("·")) {
		t.Error("ready marker is not dim")
	}
	if !strings.Contains(sgr.ReplaceAllString(strings.Join(ov.body, "\n"), ""), "· S90") {
		t.Error("ready marker missing")
	}
}

func TestRoadmapASCIIAndUnbrokenCursor(t *testing.T) {
	for _, ascii := range []bool{false, true} {
		for _, mono := range []bool{false, true} {
			h := roadmapHarness(t)
			h.m.cfg.ASCII = ascii
			h.m.cfg.Theme = NewTheme(mono)
			ov := h.m.roadmap(60)
			if ascii {
				for _, r := range sgr.ReplaceAllString(strings.Join(ov.body, "\n"), "") {
					if r > 127 {
						t.Errorf("ASCII roadmap has non-ASCII glyph %q", r)
						break
					}
				}
			}
			line := ov.body[ov.sel]
			plain := sgr.ReplaceAllString(line, "")
			if line != h.m.cfg.Theme.TabActive.Render(plain) {
				t.Errorf("cursor bar interrupted by nested marker style: %q", line)
			}
		}
	}
}

// passItems is a roadmap with passes in slicer order: v1.0 twice, v1.1 once,
// two items with no pass, then v1.0 again after a gap (S162).
func passItems() []slicercli.Item {
	var items []slicercli.Item
	for i, pass := range []string{"v1.0", "v1.0", "v1.1", "", "", "v1.0"} {
		it := item(fmt.Sprintf("S%02d", i+1), fmt.Sprintf("title %d", i+1))
		it.HasSlice = true
		it.Fields.Pass = pass
		items = append(items, it)
	}
	return items
}

func passHarness(t *testing.T, items []slicercli.Item) *harness {
	t.Helper()
	h := newHarness(t, proj("ork", false))
	h.m.cfg.Theme = NewTheme(false)
	h.src.set(snap(proj("ork", false), nil, items))
	h.start()
	h.m.switchTo(0)
	h.m.view = roadmapView
	return h
}

// Each run of items with one pass sits under a dim heading naming the pass and
// the run's size. A pass that comes back after another is a new run with its
// own heading, and items with no pass say so (S162).
func TestRoadmapShowsPassHeadings(t *testing.T) {
	h := passHarness(t, passItems())
	th := h.m.cfg.Theme
	v := h.m.roadmap(80)
	if len(v.rows) != 6 {
		t.Fatalf("rows = %v, want one per item", v.rows)
	}
	want := map[int]string{0: "v1.0 (2)", 2: "v1.1 (1)", 3: "No pass (2)", 5: "v1.0 (1)"}
	for i, line := range v.rows {
		above := v.body[line-1]
		if text, ok := want[i]; ok {
			if above != indent+th.Dim.Render(text) {
				t.Errorf("above row %d = %q, want the dim heading %q", i, above, text)
			}
		} else if strings.Contains(sgr.ReplaceAllString(above, ""), "(") {
			t.Errorf("row %d has a heading above it inside a run: %q", i, above)
		}
	}
	plain := sgr.ReplaceAllString(strings.Join(v.body, "\n"), "")
	if n := strings.Count(plain, "v1.0 ("); n != 2 {
		t.Errorf("%d v1.0 headings, want one per run (2):\n%s", n, plain)
	}
}

// } and { put the cursor on the first row of a pass, and the heading that
// names the pass is on screen above it even in a short window (S162).
func TestRoadmapGroupKeysLandOnHeadings(t *testing.T) {
	var items []slicercli.Item
	for i := 0; i < 24; i++ {
		it := item(fmt.Sprintf("S%02d", i+1), fmt.Sprintf("title %d", i+1))
		it.HasSlice = true
		it.Fields.Pass = []string{"v1.0", "v1.1", "v1.2"}[i/8]
		items = append(items, it)
	}
	h := passHarness(t, items)
	h.m.Update(tea.WindowSizeMsg{Width: 80, Height: 14})
	for _, step := range []struct {
		key     string
		cursor  int
		heading string
	}{{"}", 8, "v1.1 (8)"}, {"}", 16, "v1.2 (8)"}, {"{", 8, "v1.1 (8)"}, {"{", 0, "v1.0 (8)"}} {
		h.send(press(step.key))
		if h.m.roadmapCursor != step.cursor {
			t.Fatalf("%s put the cursor on %d, want %d", step.key, h.m.roadmapCursor, step.cursor)
		}
		lines := strings.Split(plainView(h.m), "\n")
		at := -1
		for i, line := range lines {
			if strings.Contains(line, step.heading) {
				at = i
			}
		}
		id := fmt.Sprintf("S%02d", step.cursor+1)
		if at < 0 || at+1 >= len(lines) || !strings.Contains(lines[at+1], id) {
			t.Fatalf("%s: the heading %q is not on screen directly above %s:\n%s", step.key, step.heading, id, strings.Join(lines, "\n"))
		}
	}
}

func TestItemPaneNoteShowsALeadingDateWithoutMarkup(t *testing.T) {
	for _, tc := range []struct{ note, want string }{
		{"**2026-11-01** — first note", "2026-11-01 — first note"},
		{"see **this** word", "see **this** word"},
	} {
		t.Run(tc.note, func(t *testing.T) {
			h := roadmapHarness(t)
			h.m.itemPane = &itemPane{project: "ork", id: "S90", detail: &slicercli.Detail{Item: slicercli.Item{Notes: []string{tc.note}}}}
			lines := h.m.roadmap(100).body
			for _, line := range lines {
				if sgr.ReplaceAllString(line, "") == indent+"- "+tc.want {
					return
				}
			}
			t.Fatalf("note line missing: %q, lines %q", indent+"- "+tc.want, lines)
		})
	}
}

func TestItemPaneListsNotes(t *testing.T) {
	h := roadmapHarness(t)
	d := &slicercli.Detail{Item: slicercli.Item{Title: "Title", Notes: []string{"first note", "second note"}}, Slice: &slicercli.Spec{Sections: []slicercli.Section{{Heading: "Why", Body: "section text"}}}}
	h.m.itemPane = &itemPane{project: "ork", id: "S90", detail: d}
	v := h.view()
	if !strings.Contains(v, "Notes (2)") || !strings.Contains(v, "first note") || !strings.Contains(v, "second note") || strings.Index(v, "Notes (2)") < strings.Index(v, "section text") {
		t.Fatalf("notes missing or before sections:\n%s", v)
	}
	d.Notes = nil
	if strings.Contains(h.view(), "Notes (") {
		t.Fatal("empty notes heading")
	}
}

func TestItemPaneNotesUseHangingBullets(t *testing.T) {
	h := roadmapHarness(t)
	h.m.itemPane = &itemPane{project: "ork", id: "S90", detail: &slicercli.Detail{Item: slicercli.Item{Notes: []string{"first note wraps over several lines in this pane", "second note"}}}}
	lines := h.m.roadmap(24).body
	var notes []string
	inNotes := false
	for _, line := range lines {
		line = sgr.ReplaceAllString(line, "")
		if line == "Notes (2)" {
			inNotes = true
			continue
		}
		if inNotes {
			notes = append(notes, line)
		}
	}
	if len(notes) < 3 || !strings.HasPrefix(notes[0], indent+"- ") || !strings.HasPrefix(notes[1], indent+"  ") || notes[len(notes)-1] != indent+"- second note" {
		t.Fatalf("notes: %q", notes)
	}
	for _, line := range notes {
		if lipgloss.Width(line) > 24 {
			t.Errorf("overwide: %q", line)
		}
	}
}

// longItemDetail is an item with enough sections to scroll in a 100x30 pane.
func longItemDetail() *slicercli.Detail {
	spec := &slicercli.Spec{Title: "Spec title", Size: "M"}
	for i := range 60 {
		spec.Sections = append(spec.Sections, slicercli.Section{Heading: fmt.Sprintf("Section %03d", i), Body: fmt.Sprintf("body of section %03d", i)})
	}
	return &slicercli.Detail{Item: slicercli.Item{ID: "S90"}, Slice: spec}
}

func openLongItemPane(t *testing.T) *harness {
	t.Helper()
	h := roadmapHarness(t)
	h.m.cfg.Live = &roadmapLive{detail: longItemDetail()}
	_, cmd := h.m.Update(press("enter"))
	if cmd == nil {
		t.Fatal("enter returned no command")
	}
	h.m.Update(cmd())
	if v := h.view(); !strings.Contains(v, "Section 000") || strings.Contains(v, "Section 059") {
		t.Fatalf("the pane does not start at the top:\n%s", v)
	}
	return h
}

// The Roadmap item pane scrolls by line, page and to its ends, as the matrix
// and Waves panes do (S190, S190 note).
func TestRoadmapItemPaneScrollsByLinePageAndEnds(t *testing.T) {
	h := openLongItemPane(t)
	pane := h.m.itemPane
	room := pane.room
	if room < 5 {
		t.Fatalf("the pane drew %d lines of room", room)
	}
	offset := func(want int, what string) {
		t.Helper()
		if pane.offset != want {
			t.Fatalf("%s: offset %d, want %d", what, pane.offset, want)
		}
		h.view()
	}
	h.deliver(press("j"))
	offset(1, "j")
	h.deliver(press("down"))
	offset(2, "down")
	h.deliver(press("k"))
	offset(1, "k")
	h.deliver(press("up"))
	offset(0, "up")
	h.deliver(press("k"))
	offset(0, "k at the top")
	// A page moves by the lines the draw shows above the "+N more lines"
	// marker, so the line under the marker starts the next page (S579).
	page := pane.page
	if page != room-1 {
		t.Fatalf("the page step is %d, want the room %d less the marker line", page, room)
	}
	h.deliver(press("pgdown"))
	offset(page, "pgdown")
	h.deliver(press("pgup"))
	offset(0, "pgup")
	h.deliver(press("G"))
	h.view()
	last := pane.offset
	if last <= room {
		t.Fatalf("G stopped at %d, room %d", last, room)
	}
	if v := h.view(); !strings.Contains(v, "Section 059") {
		t.Fatalf("G does not show the last section:\n%s", v)
	}
	h.deliver(press("g"))
	offset(0, "g")
	h.deliver(tea.KeyPressMsg{Code: tea.KeyEnd})
	h.view()
	if pane.offset != last {
		t.Fatalf("end left the offset at %d, want %d", pane.offset, last)
	}
	h.deliver(tea.KeyPressMsg{Code: tea.KeyHome})
	offset(0, "home")
	// The cursor of the Roadmap under the pane does not move.
	if h.m.roadmapCursor != 0 {
		t.Errorf("the roadmap cursor moved to %d", h.m.roadmapCursor)
	}
	// A short pane stays at 0.
	h = roadmapHarness(t)
	h.m.cfg.Live = &roadmapLive{detail: &slicercli.Detail{Item: slicercli.Item{ID: "S90"}, Slice: &slicercli.Spec{Title: "Short"}}}
	_, cmd := h.m.Update(press("enter"))
	h.m.Update(cmd())
	h.view()
	for _, k := range []string{"j", "down", "pgdown", "G"} {
		h.deliver(press(k))
		if h.view(); h.m.itemPane.offset != 0 {
			t.Fatalf("%s moved a short pane to %d", k, h.m.itemPane.offset)
		}
	}
}

// hangWrap keeps the hang width for the lines after the first, also across a
// newline: every later paragraph wraps at rest columns (S190 note 3).
func TestHangWrapKeepsTheHangWidthAcrossANewline(t *testing.T) {
	want := []string{"one two", "three", "four", "five six", "seven", "eight"}
	for name, text := range map[string]string{
		"lf":   "one two three four\nfive six seven eight",
		"crlf": "one two three four\r\nfive six seven eight",
		"cr":   "one two three four\rfive six seven eight",
	} {
		if got := hangWrap(text, 12, 8); !reflect.DeepEqual(got, want) {
			t.Errorf("%s: hangWrap = %q, want %q", name, got, want)
		}
	}
	for _, line := range hangWrap("one two three four\nfive six seven eight", 12, 8)[1:] {
		if w := lipgloss.Width(line); w > 8 {
			t.Errorf("line %q is %d columns, want at most 8", line, w)
		}
	}
}

// The stored offset of a Roadmap pane is clamped when the content or the window
// changes, before any draw; the draw keeps its own clamp (adj 710,
// ui.pane-offset-clamp, S190 note 2).
func TestRoadmapPaneOffsetClampsOnLoadAndResize(t *testing.T) {
	// drawn is the offset the draw leaves; it is the last top line.
	drawn := func(h *harness) int {
		plainView(h.m)
		return h.m.itemPane.offset
	}
	t.Run("a shorter item load", func(t *testing.T) {
		h := openLongItemPane(t)
		pane := h.m.itemPane
		h.deliver(press("G"))
		h.view()
		bottom := pane.offset
		if bottom == 0 {
			t.Fatal("the long pane did not scroll")
		}
		short := longItemDetail()
		short.Slice.Sections = short.Slice.Sections[:35]
		h.m.Update(itemShowMsg{project: pane.project, id: pane.id, request: pane.request, detail: short})
		stored := pane.offset
		if stored >= bottom {
			t.Errorf("the stored offset is %d after a shorter load, was %d: not clamped before the draw", stored, bottom)
		}
		if last := drawn(h); stored != last {
			t.Errorf("the stored offset is %d, the draw leaves %d", stored, last)
		}
	})
	t.Run("a taller window", func(t *testing.T) {
		h := openLongItemPane(t)
		pane := h.m.itemPane
		h.deliver(press("G"))
		h.view()
		bottom := pane.offset
		h.m.Update(tea.WindowSizeMsg{Width: 100, Height: 50})
		stored := pane.offset
		if stored >= bottom {
			t.Errorf("the stored offset is %d after a taller window, was %d: not clamped before the draw", stored, bottom)
		}
		if last := drawn(h); stored != last {
			t.Errorf("the stored offset is %d, the draw leaves %d", stored, last)
		}
	})
}

// The Roadmap item pane offers the page and line keys in its hint, and they go
// before esc close at 80 columns (S190).
func TestRoadmapItemPaneHintOffersLineAndPage(t *testing.T) {
	h := openLongItemPane(t)
	hint := wideHint(h)
	for _, want := range []string{"pgup/pgdown page", "j/k line", "ctrl+d/u half page", "esc close"} {
		if !strings.Contains(hint, want) {
			t.Errorf("the item pane hint lacks %q: %s", want, hint)
		}
	}
	// Narrower, the hints go and esc close stays; the page and line hints are
	// among those that go first.
	dropped := false
	for width := 100; width >= 40; width -= 5 {
		h.send(tea.WindowSizeMsg{Width: width, Height: 24})
		hint = hintLine(plainView(h.m))
		if !strings.Contains(hint, "esc close") {
			t.Errorf("esc close was dropped at %d columns: %s", width, hint)
		}
		if lipgloss.Width(hint) > width {
			t.Errorf("the hint is %d columns at %d: %s", lipgloss.Width(hint), width, hint)
		}
		if !strings.Contains(hint, "pgup/pgdown page") && !strings.Contains(hint, "j/k line") {
			dropped = true
		}
	}
	if !dropped {
		t.Error("the page and line hints were never dropped before esc close")
	}
}
