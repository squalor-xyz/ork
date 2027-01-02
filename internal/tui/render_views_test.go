// SPDX-License-Identifier: GPL-3.0-or-later

package tui

import (
	"context"
	"flag"
	"fmt"
	"os"
	osexec "os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/squalor-xyz/ork/internal/adjcli"
	"github.com/squalor-xyz/ork/internal/engine"
	"github.com/squalor-xyz/ork/internal/runrec"
	"github.com/squalor-xyz/ork/internal/slicercli"
	"github.com/squalor-xyz/ork/internal/source"
)

// The TUI render flags mirror the CLI's (adj 644, adj 649, adj 651): a UI pass
// renders a TUI view with one plain command and no test file of its own.

var renders = flag.String("renders", "", "write plain-text TUI views to this directory")

// renderFixture picks the fixtures: a comma-separated list of names. With none,
// the five default fixtures are used.
var renderFixture = flag.String("render-fixture", "", "write or print only these comma-separated TUI fixtures")

// renderPrint prints each view's text to stdout, under a header line.
var renderPrint = flag.Bool("render-print", false, "print each TUI view's text to stdout")

// renderSize adds sizes beside the default ones.
var renderSize = flag.String("render-size", "", "also render each fixture at these comma-separated WxH sizes, as NAME-WxH.txt")

// renderView is one fixture: its name and a builder of the model it draws.
type renderView struct {
	name    string
	general bool // one of the fixtures -renders writes with no -render-fixture
	build   func(t *testing.T) *Model
	// cut is the full status-line notice whose cut form the render run also
	// shows (S1418, adj 1006).
	cut string
}

// unrenderedCard is the card that names output strings no render shows, with
// enough strings to overflow the two lines the warning takes at 80 columns.
func unrenderedCard() *runrec.ApprovalCard {
	c := rendersCard()
	c.Unrendered = []string{
		"spec-ahead: global cap is full; skipped this tick", "cut: N more lines",
		"launch: the title runs past the pane", "approval: checks wait for a human",
		"diff: twelve files changed in internal/cli",
	}
	return c
}

// renderViews lists every fixture.
func renderViews() []renderView {
	return []renderView{
		{name: "waves-target", build: wavesTargetModel},
		{name: "waves-spec-check", build: wavesSpecCheckModel},
		// S1312, adj 1375: a Check advisory shows as a Note beside its section.
		{name: "spec-draft-advisory", build: specDraftAdvisoryModel},
		{name: "overview", general: true, build: func(t *testing.T) *Model {
			return goldenModel(plainTheme(), 80, 24)
		}},
		{name: "roadmap", general: true, build: func(t *testing.T) *Model {
			return roadmapHarness(t).m
		}},
		{name: "launch-confirm", general: true, build: func(t *testing.T) *Model {
			h, _ := launchHarness(t)
			launchConfirmed(t, h)
			return h.m
		}},
		{name: "approval-card", general: true, build: func(t *testing.T) *Model {
			return cardHarness(t, approvalCard(openChecksThree()...)).m
		}},
		{name: "approval-render", general: true, build: func(t *testing.T) *Model {
			h := rendersHarness(t)
			h.deliver(press("v"))
			return h.m
		}},
		// S1552: the card of a gate that ork passed in code.
		{name: "approval-card-gate-in-code", general: false, build: func(t *testing.T) *Model {
			c := approvalCard()
			c.GateInCode, c.RelianceOnRound = true, true
			c.Passed = 0
			return cardHarness(t, c).m
		}},
		// S1943: the card of approval-card-unrendered without the warning (S1943, adj 1166).
		{name: "approval-card-renders", general: false, build: func(t *testing.T) *Model {
			return cardHarness(t, rendersCard()).m
		}},
		// S1831: the card that names output strings no render shows. S1879: enough
		// strings to overflow the two lines the warning takes at 80 columns.
		{name: "approval-card-unrendered", general: false, build: func(t *testing.T) *Model {
			return cardHarness(t, unrenderedCard()).m
		}},
		// S1947: the same card on a run with a full-length id, so the no-spare-row
		// marker can be checked at 80 columns with a real id.
		{name: "approval-card-unrendered-long-id", general: false, build: func(t *testing.T) *Model {
			return cardHarnessID(t, stopRefusalRunID, unrenderedCard()).m
		}},
		{name: "decisions-no-adj", general: false, build: func(t *testing.T) *Model {
			h := decisionsHarness(t)
			h.send(press("3"))
			return h.m
		}},
		{name: "pane-last-check", general: false, build: func(t *testing.T) *Model {
			return paneLastCheckModel(t, "go vet ./... && go test ./...")
		}},
		// S676: the same pane with a command too long for the 80x24 pane body.
		{name: "pane-last-check-long", general: false, build: func(t *testing.T) *Model {
			return paneLastCheckModel(t, "go vet ./... && go test -race ./... && go build ./... && gofmt -l .")
		}},
		{name: "pane-landing-conflict", general: false, build: landingConflictPaneModel},
		// S1601: the open pane of a batched mid sliver: no reviewer, gate in code.
		{name: "pane-batched-sliver", general: false, build: func(t *testing.T) *Model {
			return sliverHarness(t, "run-b", batchedSliverB).m
		}},
		// S784: a landing run that waits for the daemon's build shows the wait on
		// line 2 of its Running row, in place of its tail.
		{name: "running-landing-wait", general: false, build: landingWaitModel},
		// S792: both daemon waits share line 2 with a long title on the golden
		// Overview. Where the 12-column floor leaves the wait room, it stays whole.
		{name: "running-daemon-wait", general: false, build: daemonWaitModel},
		// S234 (adj 702): the sidebar row of a project with bell false ends with m.
		{name: "bell-muted", general: false, build: func(t *testing.T) *Model {
			off := false
			muted := proj("slicer", true)
			muted.Bell = &off
			h := newHarness(t, muted, four[1])
			bellRead(h, snap(muted, nil, nil))
			bellRead(h, snap(four[1], nil, nil))
			return h.m
		}},
		// S1204 (adj 1162): a muted project's asks stay off the aggregate Needs
		// you, and its sidebar row shows no count.
		{name: "needs-you-muted", general: false, build: mutedNeedsModel},
		// S688 (adj 702, adj 733): two muted projects with long names, one with no
		// slicer and one removed, so a narrow sidebar shows the cue where it is tight.
		{name: "bell-muted-no-slicer", general: false, build: func(t *testing.T) *Model {
			off := false
			bare := proj("a-project-with-a-very-long-name", false)
			bare.Bell = &off
			gone := proj("another-project-with-a-long-name", false)
			gone.Bell = &off
			h := newHarness(t, bare, gone)
			bellRead(h, noSlicer(bare))
			bellRead(h, snap(gone, nil, nil))
			h.m.projects[1].snap.Unavailable = true
			return h.m
		}},
		// S785: the status line while the daemon builds, and while it drains.
		{name: "rebuild-building", general: false, cut: "rebuild pending: building", build: func(t *testing.T) *Model {
			return rebuildStatusModel(&source.Rebuild{State: "building", Message: "rebuild pending: building"})
		}},
		{name: "rebuild-draining", general: false, cut: "rebuild pending: waiting for 2 roles", build: func(t *testing.T) *Model {
			return rebuildStatusModel(&source.Rebuild{State: "draining", Waiting: 2, Held: 1, Message: "rebuild pending: waiting for 2 roles"})
		}},
		// S1400: the status line after the drain hold limit released role starts (S1365, adj 997).
		{name: "rebuild-released", general: false, cut: "rebuild pending: hold released; restarts when no role runs", build: func(t *testing.T) *Model {
			return rebuildStatusModel(&source.Rebuild{State: "released", Waiting: 2, Message: "rebuild pending: hold released; restarts when no role runs"})
		}},
		// S829: the lineup editor and its run-only line.
		{name: "lineup-editor", general: false, build: func(t *testing.T) *Model { h, _ := lineupHarness(t); return h.m }},
		// S843: the settings pane, at its top and at its end (G), from the settingsHarness the goldens use.
		{name: "settings", general: false, build: func(t *testing.T) *Model { h, _ := settingsHarness(t); return h.m }},
		{name: "settings-end", general: false, build: func(t *testing.T) *Model { h, _ := settingsHarness(t); h.m.Update(press("G")); return h.m }},
		// S1754: the stop refusal of a stopped run, with a run id of the real length.
		{name: "stop-refusal-stopped", general: false, build: func(t *testing.T) *Model { return stopRefusalStoppedHarness(t).m }},
	}
}

// mutedNeedsModel is the needs-you-muted fixture (S1204): the aggregate Needs you
// with one held item of its own and a muted project that holds two asks.
func mutedNeedsModel(t *testing.T) *Model {
	muted := proj("slicer", true)
	muted.Muted = true
	h := newHarness(t, four[1], muted)
	h.src.set(snap(four[1], nil, []slicercli.Item{item("S7", "Held elsewhere", "needs-owner")}))
	h.src.set(snap(muted,
		[]adjcli.Record{openRec(11, "ui.slicer-tui", "Reuse slicer tui?")},
		[]slicercli.Item{item("S12", "Roadmap screen", "needs-owner")}))
	h.start()
	h.m.active = needsEntry
	return h.m
}

// stopRefusalRunID is an engine run id of the real length (28 characters).
const stopRefusalRunID = "ork-20261211-013009-601e66c3"

// stopRefusalStoppedHarness is the stop-refusal-stopped fixture (S1754): the
// overview with a stopped run of a real-length id, after pressing x.
func stopRefusalStoppedHarness(t *testing.T) *harness {
	t.Helper()
	h := actionHarnessID(t, stopRefusalRunID, "stopped", "")
	h.deliver(press("x"))
	return h
}

// rebuildStatusModel is the overview of a self-host project that is behind main
// with roles running and the given daemon rebuild (S785).
func rebuildStatusModel(rebuild *source.Rebuild) *Model {
	m := goldenModel(plainTheme(), 80, 24)
	m.projects[0].snap.SelfHost, m.projects[0].snap.BehindMain = true, true
	m.projects[0].snap.RolesRunning = true
	m.projects[0].snap.Rebuild = rebuild
	return m
}

// landingConflictPaneModel is the pane-landing-conflict fixture (S685): an open
// run pane, paused with a pending error, whose reason is the landing conflict
// text. renderViewTexts sets each size.
func landingConflictPaneModel(t *testing.T) *Model {
	h := paneHarness(t, "paused", "error")
	reason, _, _ := landingConflictReason()
	setPaneWait(h, reason)
	return h.m
}

// landingWaitModel is the running-landing-wait fixture (S784): the golden
// overview with a run in state land that waits for the daemon's build. Its item
// has no title in the golden snapshot, so line 2 holds the wait text alone and
// the 80x24 view shows it whole; a run with a long title shares line 2 with it
// at that width, and the output clips (the layout rule of S145).
func landingWaitModel(t *testing.T) *Model {
	m := goldenModel(plainTheme(), 80, 24)
	s := m.projects[0].snap
	s.EngineRuns = []source.EngineRun{
		{ID: "landing", Item: "S13", State: "land", Wait: engine.LandBuildReason, Tail: "last tail line here", CreatedAt: time.Date(2026, 10, 19, 16, 30, 0, 0, time.UTC)},
	}
	m.Update(snapshotMsg{name: s.Project.Name, snap: s})
	return m
}

// daemonWaitModel is the running-daemon-wait fixture (S792): the golden
// overview with two engine runs whose short title is too long for line 1. One
// waits for the daemon rebuild and one for the daemon's build. The cursor sits
// on the second run so both waits are inside an 80x24 window.
func daemonWaitModel(t *testing.T) *Model {
	m := goldenModel(plainTheme(), 80, 24)
	s := m.projects[0].snap
	const long = "Make the very long slice title clip nicely"
	hold := item("S791", long)
	hold.ShortTitle = long
	land := item("S792", long)
	land.ShortTitle = long
	s.Items.Value = append(s.Items.Value, hold, land)
	s.EngineRuns = []source.EngineRun{
		{ID: "held", Item: "S791", State: "implement", Wait: engine.HoldReason, Tail: "hold tail line here", CreatedAt: time.Date(2026, 10, 19, 16, 30, 0, 0, time.UTC)},
		{ID: "landing", Item: "S792", State: "land", Wait: engine.LandBuildReason, Tail: "land tail line here", CreatedAt: time.Date(2026, 10, 19, 16, 30, 0, 0, time.UTC)},
	}
	m.Update(snapshotMsg{name: s.Project.Name, snap: s})
	needs, _ := m.rows()
	m.cursor = len(needs) + 1
	return m
}

// paneLastCheckModel is the run pane of liveDetailEngine with a red last check
// of the given command in round 2.
func paneLastCheckModel(t *testing.T, command string) *Model {
	h := treeHarness(t, nil, liveDetailEngine)
	h.m.byName["ork"].snap.EngineRuns[0].LastCheck = &source.EngineCheck{Round: 2, Command: command, OK: false}
	return h.m
}

// renderDims is a view's width and height.
type renderDims struct{ w, h int }

// cutSize finds the widest width, at height 24, where the status line cuts the
// notice message to the text before its first colon: no row holds message and a
// row holds the short form. It draws a fresh model at each width from 119 down to
// 1, so one draw cannot change the next. It reports false when no width cuts it
// (S1418, adj 1006).
func cutSize(build func(t *testing.T) *Model, t *testing.T, message string) (renderDims, bool) {
	t.Helper()
	short, _, _ := strings.Cut(message, ":")
	for w := 119; w >= 1; w-- {
		m := build(t)
		m.Update(tea.WindowSizeMsg{Width: w, Height: 24})
		text := plainView(m)
		if !strings.Contains(text, message) && strings.Contains(text, short) {
			return renderDims{w, 24}, true
		}
	}
	return renderDims{}, false
}

// renderViewTexts draws the model at 80x24 and 120x40, at each extra size, and
// last in ASCII mode at 80x24. Keys are NAME-80x24, NAME-120x40, NAME-WxH and
// NAME-ascii.
func renderViewTexts(name string, m *Model, extra ...renderDims) map[string]string {
	files := map[string]string{}
	for _, size := range append([]renderDims{{80, 24}, {120, 40}}, extra...) {
		m.Update(tea.WindowSizeMsg{Width: size.w, Height: size.h})
		files[fmt.Sprintf("%s-%dx%d", name, size.w, size.h)] = plainView(m)
	}
	m.cfg.Theme, m.cfg.ASCII = NewTheme(true), true
	m.Update(tea.WindowSizeMsg{Width: 80, Height: 24})
	files[name+"-ascii"] = plainView(m)
	return files
}

// renderFileNames lists the keys renderViewTexts gives, in print order: the
// three default renders, then each extra size.
func renderFileNames(name string, extra []renderDims) []string {
	names := []string{name + "-80x24", name + "-120x40", name + "-ascii"}
	for _, size := range extra {
		names = append(names, fmt.Sprintf("%s-%dx%d", name, size.w, size.h))
	}
	return names
}

// parseRenderSizes reads -render-size: WxH[,WxH...].
func parseRenderSizes(spec string) ([]renderDims, error) {
	var sizes []renderDims
	if strings.TrimSpace(spec) == "" {
		return nil, nil
	}
	for _, part := range strings.Split(spec, ",") {
		part = strings.TrimSpace(part)
		w, h, ok := strings.Cut(part, "x")
		width, werr := strconv.Atoi(w)
		height, herr := strconv.Atoi(h)
		if !ok || werr != nil || herr != nil || width < 1 || height < 1 {
			return nil, fmt.Errorf("render size %q: want WxH, for example 100x30", part)
		}
		sizes = append(sizes, renderDims{width, height})
	}
	return sizes, nil
}

// renderViewByName returns the named fixture, or fails with the fixture list.
func renderViewByName(t *testing.T, name string) renderView {
	t.Helper()
	var names []string
	for _, view := range renderViews() {
		if view.name == name {
			return view
		}
		names = append(names, view.name)
	}
	t.Fatalf("no render fixture %q; the fixtures are %s", name, strings.Join(names, ", "))
	return renderView{}
}

// renderSelected returns the fixtures one render run uses: the ones named by
// -render-fixture, or the default fixtures when it is empty.
func renderSelected(spec string) []string {
	if strings.TrimSpace(spec) == "" {
		var names []string
		for _, view := range renderViews() {
			if view.general {
				names = append(names, view.name)
			}
		}
		return names
	}
	var names []string
	for _, name := range strings.Split(spec, ",") {
		names = append(names, strings.TrimSpace(name))
	}
	return names
}

// rendersDir returns the directory -renders names. An empty or absolute value is
// used as given. A relative one resolves against the module root, the nearest
// parent of the working directory that holds go.mod, because go test runs the
// binary in the package directory (S770). With no go.mod it stays relative.
func rendersDir() (string, error) {
	if *renders == "" || filepath.IsAbs(*renders) {
		return *renders, nil
	}
	dir, err := os.Getwd()
	if err != nil {
		return "", err
	}
	for {
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			return filepath.Join(dir, *renders), nil
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return *renders, nil
		}
		dir = parent
	}
}

func TestRenderLineupEditorFixture(t *testing.T) {
	view := renderViewByName(t, "lineup-editor")
	files := renderViewTexts(view.name, view.build(t))
	for _, name := range renderFixtureFiles("lineup-editor") {
		t.Run(name, func(t *testing.T) {
			if !strings.Contains(files[strings.TrimSuffix(name, ".txt")], "Run only; a reviewer edit also sets the gate.") {
				t.Errorf("%s lacks reviewer edit line", name)
			}
		})
	}
}

// TestSettingsRenderFixtures checks the two settings pane fixtures (S843): the
// top shows the registry head, and the end shows the adj block and the hint.
func TestSettingsRenderFixtures(t *testing.T) {
	top := renderViewByName(t, "settings")
	end := renderViewByName(t, "settings-end")
	if top.general || end.general {
		t.Fatalf("settings fixtures are general: settings %t, settings-end %t", top.general, end.general)
	}
	topText := renderViewTexts(top.name, top.build(t))["settings-80x24"]
	for _, want := range []string{"Project settings: ork", "wake_commit"} {
		if !strings.Contains(topText, want) {
			t.Errorf("settings-80x24 lacks %q:\n%s", want, topText)
		}
	}
	endTexts := renderViewTexts(end.name, end.build(t))
	for _, key := range []string{"settings-end-80x24", "settings-end-120x40"} {
		text := endTexts[key]
		for _, want := range []string{"Project settings: ork", "Edit a field with: ork projects set NAME --FIELD VALUE"} {
			if !strings.Contains(text, want) {
				t.Errorf("%s lacks %q:\n%s", key, want, text)
			}
		}
		if !hasPaneHeading(text, "adj") {
			t.Errorf("%s lacks the adj heading line:\n%s", key, text)
		}
	}
}

// TestRenderApprovalCardRendersFixtureOmitsTheUnrenderedWarning checks the
// approval-card-renders fixture (S1943): the renders card without the
// unrendered warning, so it compares with approval-card-unrendered at the
// same size.
func TestRenderApprovalCardRendersFixtureOmitsTheUnrenderedWarning(t *testing.T) {
	view := renderViewByName(t, "approval-card-renders")
	if view.general {
		t.Errorf("approval-card-renders is a default fixture")
	}
	texts := renderViewTexts(view.name, view.build(t))
	for _, key := range []string{"approval-card-renders-80x24", "approval-card-renders-120x40", "approval-card-renders-ascii"} {
		text := texts[key]
		if !strings.Contains(text, "Renders: 3 from the UI pass (round 1)") {
			t.Errorf("%s lacks the Renders line:\n%s", key, text)
		}
		if strings.Contains(text, "No render shows") {
			t.Errorf("%s holds the unrendered warning:\n%s", key, text)
		}
	}
	unrendered := renderViewByName(t, "approval-card-unrendered")
	unrenderedText := renderViewTexts(unrendered.name, unrendered.build(t))["approval-card-unrendered-120x40"]
	if !strings.Contains(unrenderedText, "Renders: 3 from the UI pass (round 1)") {
		t.Errorf("approval-card-unrendered-120x40 lacks the Renders line:\n%s", unrenderedText)
	}
	if !strings.Contains(unrenderedText, "No render shows") {
		t.Errorf("approval-card-unrendered-120x40 lacks the unrendered warning:\n%s", unrenderedText)
	}
}

// TestRenderApprovalCardLongIDFixtureMarksHiddenSteps checks the
// approval-card-unrendered-long-id fixture (S1947): at 80x24 and in ASCII
// mode the no-spare-row card shows the whole full-length run ID and the whole
// hidden step lines marker on one row.
func TestRenderApprovalCardLongIDFixtureMarksHiddenSteps(t *testing.T) {
	view := renderViewByName(t, "approval-card-unrendered-long-id")
	if view.general {
		t.Errorf("approval-card-unrendered-long-id is a default fixture")
	}
	texts := renderViewTexts(view.name, view.build(t))
	for _, key := range []string{"approval-card-unrendered-long-id-80x24", "approval-card-unrendered-long-id-ascii"} {
		found := 0
		for _, row := range strings.Split(texts[key], "\n") {
			if !strings.Contains(row, stopRefusalRunID) {
				continue
			}
			found++
			if !regexp.MustCompile(`Run ` + regexp.QuoteMeta(stopRefusalRunID) + `  \+[1-9][0-9]* step lines hidden$`).MatchString(strings.TrimRight(row, " \t")) {
				t.Errorf("%s row with the run ID does not end with Run, the ID and the hidden marker:\n%s", key, row)
			}
			if n := len([]rune(row)); n > 80 {
				t.Errorf("%s row with the run ID is %d runes, over 80:\n%s", key, n, row)
			}
		}
		if found != 1 {
			t.Errorf("%s holds the run ID in %d rows, want 1:\n%s", key, found, texts[key])
		}
	}
}

// hasPaneHeading reports whether a line of the view holds only heading to the
// right of the sidebar border.
func hasPaneHeading(view, heading string) bool {
	for _, line := range strings.Split(view, "\n") {
		if _, body, ok := strings.Cut(line, "│"); ok && strings.TrimSpace(body) == heading {
			return true
		}
	}
	return false
}

// TestRenderTUIViews renders the TUI fixtures. With no flag it does no work and
// writes and prints nothing.
func TestRenderTUIViews(t *testing.T) {
	if *renders == "" && !*renderPrint {
		return
	}
	outDir, err := rendersDir()
	if err != nil {
		t.Fatal(err)
	}
	sizes, err := parseRenderSizes(*renderSize)
	if err != nil {
		t.Fatal(err)
	}
	names := renderSelected(*renderFixture)
	views := make([]renderView, len(names))
	for i, name := range names {
		views[i] = renderViewByName(t, name) // an unknown name fails before any file is written
	}
	for _, view := range views {
		sizes := sizes
		if view.cut != "" {
			cut, ok := cutSize(view.build, t, view.cut)
			if !ok {
				t.Fatalf("no width cuts the notice of %s", view.name)
			}
			if !slices.Contains(sizes, cut) {
				sizes = append(slices.Clone(sizes), cut)
			}
		}
		files := renderViewTexts(view.name, view.build(t), sizes...)
		for _, key := range renderFileNames(view.name, sizes) {
			if *renders != "" {
				if err := os.MkdirAll(outDir, 0o700); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(filepath.Join(outDir, key+".txt"), []byte(files[key]), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			if *renderPrint {
				fmt.Fprintf(os.Stdout, "## %s\n%s\n", key, files[key])
			}
		}
	}
}

// renderRun runs this test binary on TestRenderTUIViews with the flags. A
// "-renders" flag takes dir as its value.
func renderRun(t *testing.T, dir string, flags ...string) (string, error) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	args := []string{"-test.run=^TestRenderTUIViews$"}
	for _, f := range flags {
		args = append(args, f)
		if f == "-renders" {
			args = append(args, dir)
		}
	}
	cmd := osexec.CommandContext(ctx, os.Args[0], args...)
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	return string(out), err
}

// renderHead cuts a long output for a failure message.
func renderHead(out string) string {
	if len(out) > 400 {
		return out[:400] + "\n..."
	}
	return out
}

// renderFiles lists the names in dir, sorted.
func renderFiles(t *testing.T, dir string) []string {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	names := []string{}
	for _, entry := range entries {
		names = append(names, entry.Name())
	}
	return names
}

// renderFixtureFiles are the three default files of each named fixture.
func renderFixtureFiles(names ...string) []string {
	files := []string{}
	for _, name := range names {
		files = append(files, name+"-80x24.txt", name+"-120x40.txt", name+"-ascii.txt")
	}
	sort.Strings(files)
	return files
}

func allRenderFixtures() []string {
	var names []string
	for _, view := range renderViews() {
		names = append(names, view.name)
	}
	return names
}

func TestTUIRenderFlagWritesFiles(t *testing.T) {
	for _, name := range []string{"renders", "render-fixture", "render-print", "render-size"} {
		if flag.Lookup(name) == nil {
			t.Fatalf("missing -%s test flag", name)
		}
	}
	type renderCase struct {
		name    string
		flags   []string
		want    []string
		failure string // text the failing run must print
	}
	sized := append(renderFixtureFiles("overview"), "overview-100x30.txt", "overview-60x20.txt")
	sort.Strings(sized)
	cases := []renderCase{
		{name: "unset", want: []string{}},
		{name: "defaults", flags: []string{"-renders"}, want: renderFixtureFiles(renderSelected("")...)},
		{name: "two", flags: []string{"-renders", "-render-fixture", "roadmap,overview"}, want: renderFixtureFiles("roadmap", "overview")},
		{name: "unknown", flags: []string{"-renders", "-render-fixture", "nope"}, failure: `no render fixture "nope"`},
		{name: "fixture without renders", flags: []string{"-render-fixture", "roadmap"}, want: []string{}},
		{name: "sizes", flags: []string{"-renders", "-render-fixture", "overview", "-render-size", "100x30,60x20"}, want: sized},
		{name: "size without renders", flags: []string{"-render-size", "100x30"}, want: []string{}},
		{name: "bad size", flags: []string{"-renders", "-render-fixture", "overview", "-render-size", "wide"}, failure: `render size "wide"`},
	}
	for _, name := range allRenderFixtures() {
		want := renderFixtureFiles(name)
		if view := renderViewByName(t, name); view.cut != "" {
			size, ok := cutSize(view.build, t, view.cut)
			if !ok {
				t.Fatalf("no width cuts the notice of %s", name)
			}
			want = append(want, fmt.Sprintf("%s-%dx%d.txt", name, size.w, size.h))
			sort.Strings(want)
		}
		cases = append(cases, renderCase{name: name, flags: []string{"-renders", "-render-fixture", name}, want: want})
	}
	released := renderViewByName(t, "rebuild-released")
	releasedSize, ok := cutSize(released.build, t, released.cut)
	if !ok {
		t.Fatal("no width cuts the notice of rebuild-released")
	}
	sameSize := append(renderFixtureFiles("rebuild-released"), fmt.Sprintf("rebuild-released-%dx%d.txt", releasedSize.w, releasedSize.h))
	sort.Strings(sameSize)
	cases = append(cases, renderCase{
		name:  "rebuild cut with the same size",
		flags: []string{"-renders", "-render-fixture", "rebuild-released", "-render-size", fmt.Sprintf("%dx%d", releasedSize.w, releasedSize.h)},
		want:  sameSize,
	})
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			out, err := renderRun(t, dir, tc.flags...)
			if tc.failure != "" {
				if err == nil || !strings.Contains(out, tc.failure) {
					t.Fatalf("render command: %v, want it to fail with %q\n%s", err, tc.failure, out)
				}
				return
			}
			if err != nil {
				t.Fatalf("render command: %v\n%s", err, out)
			}
			names := renderFiles(t, dir)
			if strings.Join(names, " ") != strings.Join(tc.want, " ") {
				t.Fatalf("render files %q, want %q", names, tc.want)
			}
			for _, name := range names {
				text, err := os.ReadFile(filepath.Join(dir, name))
				if err != nil {
					t.Fatal(err)
				}
				if strings.TrimSpace(string(text)) == "" {
					t.Errorf("%s is empty", name)
				}
				if strings.ContainsRune(string(text), '\x1b') {
					t.Errorf("%s contains ANSI escapes", name)
				}
				if name == "overview-60x20.txt" {
					if rows := len(strings.Split(strings.TrimRight(string(text), "\n"), "\n")); rows > 20 {
						t.Errorf("%s has %d rows, want at most 20", name, rows)
					}
				}
			}
		})
	}
}

// renderRunArgs runs this test binary on TestRenderTUIViews in the working
// directory cwd, with the flags as given.
func renderRunArgs(t *testing.T, cwd string, flags ...string) (string, error) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	cmd := osexec.CommandContext(ctx, os.Args[0], append([]string{"-test.run=^TestRenderTUIViews$"}, flags...)...)
	cmd.Dir = cwd
	out, err := cmd.CombinedOutput()
	return string(out), err
}

// A -renders path that does not exist is created, with its parents (S700, adj 742).
func TestTUIRenderFlagCreatesRendersDir(t *testing.T) {
	work := t.TempDir()
	path := filepath.Join(work, "missing", "r")
	out, err := renderRunArgs(t, work, "-renders", path, "-render-fixture", "overview")
	if err != nil {
		t.Fatalf("render command: %v\n%s", err, renderHead(out))
	}
	names := renderFiles(t, path)
	want := renderFixtureFiles("overview")
	if strings.Join(names, " ") != strings.Join(want, " ") {
		t.Fatalf("render files %q, want %q", names, want)
	}
	for _, name := range names {
		text, err := os.ReadFile(filepath.Join(path, name))
		if err != nil {
			t.Fatal(err)
		}
		if strings.TrimSpace(string(text)) == "" {
			t.Errorf("%s is empty", name)
		}
	}
}

// A relative -renders path resolves against the module root, not the package
// directory the test binary runs in (S770, S771, S772).
func TestTUIRenderFlagResolvesRelativeRendersDir(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "go.mod"), []byte("module x\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	pkg := filepath.Join(root, "internal", "pkg")
	if err := os.MkdirAll(pkg, 0o700); err != nil {
		t.Fatal(err)
	}
	out, err := renderRunArgs(t, pkg, "-renders", ".scratch/r", "-render-fixture", "overview")
	if err != nil {
		t.Fatalf("render command: %v\n%s", err, renderHead(out))
	}
	names := renderFiles(t, filepath.Join(root, ".scratch", "r"))
	want := renderFixtureFiles("overview")
	if strings.Join(names, " ") != strings.Join(want, " ") {
		t.Fatalf("render files %q, want %q", names, want)
	}
	if _, err := os.Stat(filepath.Join(pkg, ".scratch")); !os.IsNotExist(err) {
		t.Errorf("the package directory has a .scratch directory: stat error %v", err)
	}
	// An absolute path is used as given, even below a module root.
	abs := filepath.Join(t.TempDir(), "abs")
	out, err = renderRunArgs(t, pkg, "-renders", abs, "-render-fixture", "overview")
	if err != nil {
		t.Fatalf("render command with an absolute path: %v\n%s", err, renderHead(out))
	}
	if got := renderFiles(t, abs); strings.Join(got, " ") != strings.Join(want, " ") {
		t.Errorf("absolute path files %q, want %q", got, want)
	}
}

// -render-print without -renders prints and creates nothing (S700).
func TestTUIRenderFlagPrintCreatesNoDir(t *testing.T) {
	work := t.TempDir()
	out, err := renderRunArgs(t, work, "-test.v", "-render-print", "-render-fixture", "overview")
	if err != nil {
		t.Fatalf("render command: %v\n%s", err, renderHead(out))
	}
	if !strings.Contains(out, "## overview-80x24") {
		t.Errorf("no printed view:\n%s", renderHead(out))
	}
	if names := renderFiles(t, work); len(names) != 0 {
		t.Fatalf("working directory holds %q, want it empty", names)
	}
}

// A -render-size that names the cut size writes and prints it once (S1418, adj
// 1006). The files of the render run cannot tell, so this reads the print.
func TestTUIRenderFlagPrintsTheCutSizeOnce(t *testing.T) {
	view := renderViewByName(t, "rebuild-released")
	size, ok := cutSize(view.build, t, view.cut)
	if !ok {
		t.Fatal("no width cuts the notice of rebuild-released")
	}
	header := fmt.Sprintf("## rebuild-released-%dx%d\n", size.w, size.h)
	for _, flags := range [][]string{
		{"-test.v", "-render-print", "-render-fixture", "rebuild-released"},
		{"-test.v", "-render-print", "-render-fixture", "rebuild-released", "-render-size", fmt.Sprintf("%dx%d", size.w, size.h)},
	} {
		out, err := renderRunArgs(t, t.TempDir(), flags...)
		if err != nil {
			t.Fatalf("render command: %v\n%s", err, renderHead(out))
		}
		if n := strings.Count(out, header); n != 1 {
			t.Errorf("%v prints %q %d times, want 1:\n%s", flags, header, n, renderHead(out))
		}
	}
}

func TestTUIRenderFlagViewsFitTheirSize(t *testing.T) {
	for _, name := range allRenderFixtures() {
		t.Run(name, func(t *testing.T) {
			files := renderViewTexts(name, renderViewByName(t, name).build(t))
			for _, size := range []renderDims{{80, 24}, {120, 40}} {
				key := fmt.Sprintf("%s-%dx%d", name, size.w, size.h)
				text, ok := files[key]
				if !ok {
					t.Fatalf("no %s render", key)
				}
				rows := strings.Split(strings.TrimRight(text, "\n"), "\n")
				if len(rows) > size.h {
					t.Errorf("%s has %d rows, want at most %d", key, len(rows), size.h)
				}
				for i, row := range rows {
					if w := utf8.RuneCountInString(row); w > size.w {
						t.Errorf("%s row %d is %d runes wide, want at most %d: %q", key, i+1, w, size.w, row)
					}
				}
			}
			ascii, ok := files[name+"-ascii"]
			if !ok {
				t.Fatalf("no %s-ascii render", name)
			}
			if strings.ContainsAny(ascii, "│─") {
				t.Errorf("%s-ascii has box-drawing runes:\n%s", name, ascii)
			}
		})
	}
}

// The rebuild-building and rebuild-draining fixtures (S785) and the
// rebuild-released fixture (S1400) show the daemon's rebuild notice in the
// status line: each render has one row with the message and none with the
// behind notice, which the rebuild notice replaces.
func TestRenderRebuildFixturesShowTheStatusLine(t *testing.T) {
	for name, message := range map[string]string{
		"rebuild-building": "rebuild pending: building",
		"rebuild-draining": "rebuild pending: waiting for 2 roles",
		"rebuild-released": "rebuild pending: hold released; restarts when no role runs",
	} {
		t.Run(name, func(t *testing.T) {
			files := renderViewTexts(name, renderViewByName(t, name).build(t))
			for _, key := range []string{name + "-80x24", name + "-120x40", name + "-ascii"} {
				text, ok := files[key]
				if !ok {
					t.Fatalf("no %s render", key)
				}
				rows := 0
				for _, row := range strings.Split(text, "\n") {
					if strings.Contains(row, message) {
						rows++
					}
					if strings.Contains(row, "behind main") {
						t.Errorf("%s has a behind main row: %q", key, row)
					}
				}
				if rows != 1 {
					t.Errorf("%s has %d rows with %q, want 1:\n%s", key, rows, message, text)
				}
			}
			if strings.ContainsAny(files[name+"-ascii"], "│─") {
				t.Errorf("%s-ascii has box-drawing runes:\n%s", name, files[name+"-ascii"])
			}
		})
	}
}

// The three rebuild fixtures also write a render at the widest width, at height
// 24, where the status line cuts the notice to its short form (S1418, adj 1006).
func TestRenderRebuildFixturesWriteACutSize(t *testing.T) {
	for _, name := range []string{"rebuild-building", "rebuild-draining", "rebuild-released"} {
		t.Run(name, func(t *testing.T) {
			view := renderViewByName(t, name)
			if view.cut == "" {
				t.Fatalf("%s has no cut message", name)
			}
			size, ok := cutSize(view.build, t, view.cut)
			if !ok {
				t.Fatalf("no width cuts the notice of %s", name)
			}
			if size.h != 24 || size.w >= 80 {
				t.Fatalf("cut size %dx%d, want height 24 and a width below 80", size.w, size.h)
			}
			key := fmt.Sprintf("%s-%dx%d", name, size.w, size.h)
			text, found := renderViewTexts(name, view.build(t), size)[key]
			if !found {
				t.Fatalf("no %s render", key)
			}
			short, full := 0, 0
			for _, row := range strings.Split(text, "\n") {
				if strings.Contains(row, "rebuild pending") {
					short++
				}
				if strings.Contains(row, view.cut) {
					full++
				}
			}
			if short == 0 || full != 0 {
				t.Errorf("%s has %d short rows and %d full rows, want some short and no full:\n%s", key, short, full, text)
			}
			wider := renderDims{size.w + 1, 24}
			key = fmt.Sprintf("%s-%dx%d", name, wider.w, wider.h)
			text = renderViewTexts(name, view.build(t), wider)[key]
			if !strings.Contains(text, view.cut) {
				t.Errorf("%s has no row with %q, want one:\n%s", key, view.cut, text)
			}
		})
	}
}

// The waves-spec-check fixture (S674) shows what the Waves screen says about
// three ticked items after a spec check: ready, no slice spec, a Check finding.
func TestRenderWavesSpecCheckFixtureShowsSpecResults(t *testing.T) {
	const name = "waves-spec-check"
	texts := renderViewTexts(name, renderViewByName(t, name).build(t))
	text, ok := texts[name+"-120x40"]
	if !ok {
		t.Fatalf("no %s-120x40 render", name)
	}
	if got := strings.Count(text, "[x]"); got != 3 {
		t.Errorf("%d ticked rows, want 3:\n%s", got, text)
	}
	for _, note := range []string{"spec ready", "no slice spec; run slicer promote B", "fix Check"} {
		if !strings.Contains(text, note) {
			t.Errorf("missing note %q:\n%s", note, text)
		}
	}
	if strings.Contains(text, "waits on") {
		t.Errorf("render contains waits on:\n%s", text)
	}
	if strings.Contains(text, "\x1b") {
		t.Errorf("render contains an ESC byte:\n%q", text)
	}
}

// The running-landing-wait fixture (S784) shows the wait text on line 2 of the
// landing run's row, under the row and not in place of it, at every size; the
// ASCII render holds ASCII only.
func TestRenderRunningLandingWaitFixtureShowsTheWait(t *testing.T) {
	const name = "running-landing-wait"
	files := renderViewTexts(name, renderViewByName(t, name).build(t))
	for _, key := range renderFileNames(name, nil) {
		text, ok := files[key]
		if !ok {
			t.Fatalf("no %s render", key)
		}
		lines := strings.Split(text, "\n")
		found := false
		for i, line := range lines {
			if strings.Contains(line, "S13") && strings.Contains(line, "land") {
				found = i+1 < len(lines) && strings.Contains(lines[i+1], engine.LandBuildReason)
			}
		}
		if !found {
			t.Errorf("%s: line 2 of the landing row is not %q:\n%s", key, engine.LandBuildReason, text)
		}
		if strings.Contains(text, "last tail line here") {
			t.Errorf("%s shows the tail in place of the wait:\n%s", key, text)
		}
	}
	for i, r := range files[name+"-ascii"] {
		if r > 0x7e || (r < 0x20 && r != '\n') {
			t.Fatalf("%s-ascii has a non-ASCII rune %U at byte %d", name, r, i)
		}
	}
}

// The running-daemon-wait fixture (S792) draws both waits on the golden Overview.
// At 80 columns the 12-column floor still clips the wait (adj 804). At 100
// columns the same overview has room, so the whole wait shows only once line 2
// reserves the wait's own width. The ASCII render holds ASCII only.
func TestRenderRunningDaemonWaitFixtureKeepsTheWait(t *testing.T) {
	const name = "running-daemon-wait"
	extra := []renderDims{{100, 24}}
	files := renderViewTexts(name, renderViewByName(t, name).build(t), extra...)
	for _, key := range renderFileNames(name, extra) {
		text, ok := files[key]
		if !ok {
			t.Fatalf("no %s render", key)
		}
		lines := strings.Split(text, "\n")
		floor := strings.HasSuffix(key, "-80x24") || strings.HasSuffix(key, "-ascii")
		fits := strings.HasSuffix(key, "-100x24") || strings.HasSuffix(key, "-120x40")
		for _, wait := range []struct{ item, reason, tail string }{
			{"S791", engine.HoldReason, "hold tail line here"},
			{"S792", engine.LandBuildReason, "land tail line here"},
		} {
			found := false
			for i, line := range lines {
				if !strings.Contains(line, wait.item) {
					continue
				}
				if i+1 >= len(lines) {
					t.Errorf("%s: %s has no line under it", key, wait.item)
					found = true
					break
				}
				under := lines[i+1]
				if strings.Contains(under, wait.tail) {
					t.Errorf("%s: the line under %s shows its tail: %q", key, wait.item, under)
				}
				if floor {
					if !strings.Contains(under, "...") {
						t.Errorf("%s: the line under %s does not cut the title: %q", key, wait.item, under)
					}
					if strings.Contains(under, wait.reason) {
						t.Errorf("%s: the 12-column floor still clips %q: %q", key, wait.reason, under)
					}
				}
				if fits && !strings.Contains(under, wait.reason) {
					t.Errorf("%s: the line under %s lacks the whole wait %q: %q", key, wait.item, wait.reason, under)
				}
				found = true
				break
			}
			if !found {
				t.Errorf("%s: no line contains %s:\n%s", key, wait.item, text)
			}
		}
	}
	for i, r := range files[name+"-ascii"] {
		if r > 0x7e && r != '\n' {
			t.Fatalf("%s-ascii has a rune above 0x7e (%U) at byte %d", name, r, i)
		}
	}
}

// The running-landing-wait fixture (S791) drops the stale heard cue on the
// landing row. Line 2 still names the daemon-build wait.
func TestRenderRunningLandingWaitFixtureDropsTheHeardCue(t *testing.T) {
	const name = "running-landing-wait"
	files := renderViewTexts(name, renderViewByName(t, name).build(t))
	for _, key := range renderFileNames(name, nil) {
		text, ok := files[key]
		if !ok {
			t.Fatalf("no %s render", key)
		}
		lines := strings.Split(text, "\n")
		found := false
		for i, line := range lines {
			if !strings.Contains(line, "S13") {
				continue
			}
			if !strings.Contains(line, "heard 12m") {
				t.Errorf("%s: the S13 line lacks heard 12m: %q", key, line)
			}
			if strings.Contains(line, "!") {
				t.Errorf("%s: the S13 line still has a heard cue: %q", key, line)
			}
			if i+1 >= len(lines) || !strings.Contains(lines[i+1], engine.LandBuildReason) {
				t.Errorf("%s: the line after S13 lacks %q:\n%s", key, engine.LandBuildReason, text)
			}
			found = true
		}
		if !found {
			t.Errorf("%s: no line contains S13:\n%s", key, text)
		}
	}
}

// S688: in a narrow sidebar a muted no-slicer row and a muted removed row keep
// their badge (cut from the right only when it alone exceeds the row) and end
// with the m cue before the rule.
func TestRenderBellMutedNoSlicerFixtureShowsTheCue(t *testing.T) {
	const name = "bell-muted-no-slicer"
	files := renderViewTexts(name, renderViewByName(t, name).build(t), renderDims{45, 24}, renderDims{42, 24})
	for _, size := range []struct{ key, side int }{{45, 15}, {42, 14}} {
		text := files[fmt.Sprintf("%s-%dx24", name, size.key)]
		for _, badge := range []string{" no slicer", " removed"} {
			want := string([]rune(badge)[:min(len([]rune(badge)), size.side-5)])
			var row string
			for _, line := range strings.Split(text, "\n") {
				cells := []rune(line)
				if len(cells) >= size.side && strings.HasSuffix(string(cells[:size.side]), want+" m│") {
					row = string(cells[:size.side])
				}
			}
			if row == "" {
				t.Errorf("%dx24 has no sidebar row of %d columns that ends with %q and the m cue:\n%s", size.key, size.side, want, text)
			}
		}
	}
}

// The pane-landing-conflict fixture (S685) shows an open run pane paused on the
// five-file landing conflict, so a UI pass sees the pane's wrapped reason.
func TestRenderLandingConflictPaneFixtureShowsReason(t *testing.T) {
	const name = "pane-landing-conflict"
	texts := renderViewTexts(name, renderViewByName(t, name).build(t))
	_, files, worktree := landingConflictReason()
	small, ok := texts[name+"-80x24"]
	if !ok {
		t.Fatalf("no %s-80x24 render", name)
	}
	lines := strings.Split(small, "\n")
	for _, line := range lines {
		if w := lipgloss.Width(line); w > 80 {
			t.Errorf("line is %d columns wide: %q", w, line)
		}
	}
	for _, f := range files {
		found := false
		for _, line := range lines {
			if strings.Contains(line, f) {
				found = true
			}
		}
		if !found {
			t.Errorf("file name %s is not whole on one line:\n%s", f, small)
		}
	}
	var pane []string
	for _, line := range lines {
		if _, right, ok := strings.Cut(line, "│"); ok {
			pane = append(pane, strings.TrimSpace(right))
		}
	}
	flat := strings.Join(strings.Fields(strings.Join(pane, " ")), " ")
	for _, want := range []string{"+2 more", worktree, "git rm FILE", "then retry; ork commits the merge"} {
		if !strings.Contains(flat, want) {
			t.Errorf("the wrapped reason lacks %q:\n%s", want, small)
		}
	}
	for _, key := range []string{name + "-120x40", name + "-ascii"} {
		text, ok := texts[key]
		if !ok {
			t.Fatalf("no %s render", key)
		}
		for _, want := range []string{"+2 more", worktree} {
			if !strings.Contains(strings.Join(strings.Fields(text), " "), want) {
				t.Errorf("%s lacks %q:\n%s", key, want, text)
			}
		}
	}
	if strings.ContainsAny(texts[name+"-ascii"], "│─") {
		t.Errorf("%s-ascii has box-drawing runes:\n%s", name, texts[name+"-ascii"])
	}
}

func TestTUIRenderFlagPrintsText(t *testing.T) {
	const name = "overview"
	want := renderViewTexts(name, renderViewByName(t, name).build(t), renderDims{100, 30})
	t.Run("print", func(t *testing.T) {
		dir := t.TempDir()
		out, err := renderRun(t, dir, "-test.v", "-render-print", "-render-fixture", name, "-render-size", "100x30")
		if err != nil {
			t.Fatalf("render command: %v\n%s", err, out)
		}
		for _, key := range renderFileNames(name, []renderDims{{100, 30}}) {
			text, ok := want[key]
			if !ok {
				t.Fatalf("no %s render", key)
			}
			if !strings.Contains(out, "## "+key+"\n"+text+"\n") {
				t.Errorf("output lacks the header and text of %s:\n%s", key, renderHead(out))
			}
		}
		if files := renderFiles(t, dir); len(files) != 0 {
			t.Errorf("-render-print without -renders wrote %q", files)
		}
	})
	t.Run("print and write", func(t *testing.T) {
		dir := t.TempDir()
		out, err := renderRun(t, dir, "-test.v", "-render-print", "-renders", "-render-fixture", name)
		if err != nil {
			t.Fatalf("render command: %v\n%s", err, out)
		}
		if !strings.Contains(out, "## overview-80x24\n") {
			t.Errorf("no printed text:\n%s", renderHead(out))
		}
		if got := renderFiles(t, dir); strings.Join(got, " ") != strings.Join(renderFixtureFiles(name), " ") {
			t.Errorf("files %q", got)
		}
	})
	t.Run("write without print", func(t *testing.T) {
		out, err := renderRun(t, t.TempDir(), "-test.v", "-renders", "-render-fixture", name)
		if err != nil {
			t.Fatalf("render command: %v\n%s", err, out)
		}
		if strings.Contains(out, "## ") {
			t.Errorf("printed with no -render-print:\n%s", renderHead(out))
		}
	})
	t.Run("neither flag", func(t *testing.T) {
		out, err := renderRun(t, t.TempDir(), "-test.v", "-render-fixture", name)
		if err != nil {
			t.Fatalf("render command: %v\n%s", err, out)
		}
		if strings.Contains(out, "## ") {
			t.Errorf("printed with no -render-print:\n%s", renderHead(out))
		}
	})
}

// The pane-last-check-long fixture draws a command too long for the 80x24 pane
// body, so the render shows the cut in the middle that lastCheckLine makes. The
// spec's command ended its cut inside "./...", which reads as the whole command,
// so this fixture's command has "-race" for the cut to land in.
func TestRenderPaneLastCheckLongFixtureClipsAt80x24(t *testing.T) {
	const suffix = " (red, round 2)"
	files := renderViewTexts("pane-last-check-long", renderViewByName(t, "pane-last-check-long").build(t))
	for _, key := range []string{"pane-last-check-long-80x24", "pane-last-check-long-ascii"} {
		var rows []string
		for _, line := range strings.Split(files[key], "\n") {
			if strings.Contains(line, "last check: go vet") {
				rows = append(rows, line)
			}
		}
		if len(rows) != 1 {
			t.Fatalf("%s: %d rows with %q, want 1:\n%s", key, len(rows), "last check: go vet", files[key])
		}
		row := strings.TrimRight(rows[0], " ")
		// The command holds "./..." itself, so the cut is shown by a word cut short:
		// "-race" loses its end to the ellipsis and the rest of the command is gone.
		if !strings.HasSuffix(row, "go test -r..."+suffix) || strings.Contains(row, "-race") || strings.Contains(row, "gofmt") {
			t.Errorf("%s: want the command cut to %q and the row ending in %q: %q", key, "go test -r...", suffix, row)
		}
		if n := utf8.RuneCountInString(rows[0]); n > 80 {
			t.Errorf("%s: row is %d runes, want at most 80: %q", key, n, rows[0])
		}
	}
}

func TestRenderTUIFixtureDocsListEveryFixture(t *testing.T) {
	const marker = "go test ./internal/tui -run TestRenderTUIViews -renders DIR"
	for _, doc := range []string{"guide.md", "design.md"} {
		t.Run(doc, func(t *testing.T) {
			data, err := os.ReadFile(filepath.Join("..", "..", "docs", doc))
			if err != nil {
				t.Fatal(err)
			}
			_, rest, ok := strings.Cut(string(data), marker)
			if !ok {
				t.Fatalf("docs/%s lacks the TUI render command %q", doc, marker)
			}
			list, _, ok := strings.Cut(rest, "No file is written without `-renders`.")
			if !ok {
				t.Fatalf("docs/%s TUI render list lacks its ending", doc)
			}
			for _, name := range allRenderFixtures() {
				t.Run(name, func(t *testing.T) {
					if !strings.Contains(list, "`"+name+"`") {
						t.Errorf("docs/%s TUI render list lacks exact name %q", doc, name)
					}
				})
			}
			for _, flagName := range []string{"`-render-fixture NAME[,NAME...]`", "`-render-print`", "`-render-size WxH[,WxH...]`"} {
				if !strings.Contains(list, flagName) {
					t.Errorf("docs/%s TUI render list lacks %s", doc, flagName)
				}
			}
		})
	}
}
