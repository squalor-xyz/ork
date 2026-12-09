// SPDX-License-Identifier: GPL-3.0-or-later

package handoff

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"
)

// testZone is not UTC and not the host's zone, so a time rendered in another
// zone shows.
var testZone = time.FixedZone("EST", -5*3600)

// pausedWait is a wait as the daemon's status gives it for a paused owner
// question: the raw question block and the command to run.
const pausedWait = "Question: Which store?\nOptions:\n1. sqlite: one file\n\n2. files: no dependency\nRecommend: 1 - it is there; next: ork answer alpha-run-b TEXT"

func testSnapshot() Snapshot {
	saved := time.Date(2026, 12, 8, 14, 17, 0, 0, testZone)
	return Snapshot{
		Version: Version, SavedAt: saved, SavedBy: "tick", BuildID: "abc123",
		Slots: Slots{CloudUsed: 1, CloudCap: 2, LocalUsed: 0, LocalCap: 2},
		VendorsOut: []VendorOut{{Vendor: "codex", Reason: "out of credits",
			Since: time.Date(2026, 12, 8, 18, 0, 0, 0, time.UTC), Until: time.Date(2026, 12, 8, 20, 0, 0, 0, time.UTC)}},
		Prompt: "tick: keep two runs going",
		Projects: []Project{{
			Name: "alpha", Path: "/work/alpha", BehindMain: true,
			Runs: []Run{
				{ID: "alpha-run-a", Item: "S1", State: "implement", Role: "implementer", Round: 2, FixRounds: 1,
					Parent: "S100", Sliver: "2 of 4",
					Worktree: "/work/alpha/.worktrees/S1", Branch: "S1", UpdatedAt: saved.UTC()},
				{ID: "alpha-run-b", Item: "S2", State: "paused", Role: "reviewer", Round: 1,
					Worktree: "/work/alpha/.worktrees/S2", Branch: "S2", Question: "Which store?", QuestionKey: "storage.engine",
					Wait: pausedWait},
				{ID: "alpha-run-c", Item: "S3", State: "committed", Role: "gate", Round: 3, FixRounds: 2,
					Worktree: "/work/alpha/.worktrees/S3", Branch: "S3"},
			},
			Unlanded: []string{"alpha-run-c"},
			Unpushed: 3,
			OpenAsks: []Ask{{ID: 41, Key: "ui.colour", Title: "Which colour?"}},
			Held:     []Held{{ID: "S9", Title: "Needs the owner"}},
			SpecQuestions: []SpecQuestion{
				{Item: "S10", Keys: []string{"api.shape", "api.name"}},
			},
			Ready: []Ready{{ID: "S5", Title: "Fifth", Wave: 1}, {ID: "S6", Title: "Sixth", Wave: 2}},
		}},
	}
}

func headings(md []byte) []string {
	var out []string
	fence := ""
	for _, line := range strings.Split(string(md), "\n") {
		if fence != "" {
			if line == fence {
				fence = ""
			}
			continue
		}
		if strings.HasPrefix(line, "```") {
			fence = line[:len(line)-len(strings.TrimLeft(line, "`"))]
			continue
		}
		if strings.HasPrefix(line, "## ") || strings.HasPrefix(line, "### ") {
			out = append(out, strings.TrimLeft(line, "# "))
		}
	}
	return out
}

// section returns the text under one heading, up to the next heading.
func section(md []byte, heading string) string {
	var out []string
	in := false
	for _, line := range strings.Split(string(md), "\n") {
		if strings.HasPrefix(line, "## ") || strings.HasPrefix(line, "### ") {
			in = strings.TrimLeft(line, "# ") == heading
			continue
		}
		if in {
			out = append(out, line)
		}
	}
	return strings.Join(out, "\n")
}

func lineWith(t *testing.T, text, word string) string {
	t.Helper()
	for _, line := range strings.Split(text, "\n") {
		if strings.Contains(line, word) {
			return line
		}
	}
	t.Errorf("no line with %q in:\n%s", word, text)
	return ""
}

func wantAll(t *testing.T, where, text string, words ...string) {
	t.Helper()
	for _, w := range words {
		if !strings.Contains(text, w) {
			t.Errorf("%s lacks %q:\n%s", where, w, text)
		}
	}
}

func TestMarkdownListsEverySection(t *testing.T) {
	md := Markdown(testSnapshot())
	want := []string{"Saved", "Caps and vendors", "Tick prompt", "Project alpha",
		"Running", "Unlanded", "Unpushed", "Open asks", "Ready"}
	if got := headings(md); !reflect.DeepEqual(got, want) {
		t.Fatalf("headings = %q, want %q\n%s", got, want, md)
	}
	// The saved time and the vendor's end are shown in the snapshot's zone.
	wantAll(t, "Saved", section(md, "Saved"), "2026-12-08 14:17 EST", "tick", "abc123")
	caps := section(md, "Caps and vendors")
	wantAll(t, "Caps", caps, "cloud 1 of 2", "local 0 of 2")
	wantAll(t, "vendor line", lineWith(t, caps, "codex"), "until 2026-12-08 15:00 EST", "out of credits")
	wantAll(t, "Tick prompt", section(md, "Tick prompt"), "tick: keep two runs going")
	wantAll(t, "Project", section(md, "Project alpha"), "/work/alpha", "behind main")

	running := section(md, "Running")
	wantAll(t, "implement run", lineWith(t, running, "alpha-run-a"),
		"S1 sliver 2 of 4 of S100", "implement", "implementer", "round 2", "fix rounds 1",
		"/work/alpha/.worktrees/S1", "branch S1", "last change 2026-12-08 14:17 EST")
	wantAll(t, "paused run", lineWith(t, running, "alpha-run-b"),
		"S2", "paused", "reviewer", "round 1", "fix rounds 0", "/work/alpha/.worktrees/S2", "branch S2",
		"question: Which store? (key storage.engine)")
	wantAll(t, "paused run's lines", running, "\n      next: ork answer alpha-run-b TEXT")
	if strings.Contains(running, "alpha-run-c") {
		t.Errorf("the unlanded run is under Running:\n%s", running)
	}
	wantAll(t, "unlanded run", lineWith(t, section(md, "Unlanded"), "alpha-run-c"),
		"S3", "committed", "round 3", "fix rounds 2", "/work/alpha/.worktrees/S3", "branch S3")
	wantAll(t, "Unpushed", section(md, "Unpushed"), "3 commits")
	asks := section(md, "Open asks")
	wantAll(t, "ask line", lineWith(t, asks, "ui.colour"), "41", "Which colour?")
	wantAll(t, "held line", lineWith(t, asks, "S9"), "held", "Needs the owner")
	wantAll(t, "spec line", lineWith(t, asks, "S10"), "api.shape", "api.name")
	ready := section(md, "Ready")
	wantAll(t, "ready S5", lineWith(t, ready, "S5"), "Fifth", "wave 1")
	wantAll(t, "ready S6", lineWith(t, ready, "S6"), "Sixth", "wave 2")
}

// Implement step 2 and 3: an empty part is left out, and a failed read says why
// (S1620, adj 1082).
func TestMarkdownSaysWhatIsEmptyOrUnread(t *testing.T) {
	md := Markdown(Snapshot{SavedAt: time.Date(2026, 12, 8, 14, 17, 0, 0, testZone), SavedBy: "daemon",
		VendorsOut: []VendorOut{{Vendor: "grok"}},
		Projects: []Project{{Name: "beta", Path: "/work/beta"}, {
			Name: "gamma", Path: "/work/gamma", UnpushedError: "no upstream here", ReadyError: "slicer broke",
			Errors: []string{"open: adj broke"},
		}}})
	for _, l := range strings.Split(string(md), "\n") {
		if strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(l), "- ")) == "none" {
			t.Errorf("a none line: %q\n%s", l, md)
		}
	}
	for _, h := range []string{"Running", "Unlanded", "Open asks", "Notes"} {
		if slices.Contains(headings(md), h) {
			t.Errorf("an empty %s subsection is written:\n%s", h, md)
		}
	}
	wantAll(t, "Tick prompt", section(md, "Tick prompt"), "none stored")
	// A vendor with no end time holds until the owner says it is back.
	wantAll(t, "vendor line", lineWith(t, section(md, "Caps and vendors"), "grok"), "until back")
	text := string(md)
	wantAll(t, "failed reads", text, "no upstream here", "slicer broke", "open: adj broke")
	at := strings.Index(text, "## Project gamma")
	if at < 0 {
		t.Fatalf("no gamma heading:\n%s", md)
	}
	gamma := text[at:]
	if strings.Contains(section([]byte(gamma), "Unpushed"), "0 commits") {
		t.Errorf("a failed unpushed read reads as 0:\n%s", gamma)
	}
	wantAll(t, "failed unpushed read", section([]byte(gamma), "Unpushed"), "- not read: no upstream here")
	wantAll(t, "failed ready read", section([]byte(gamma), "Ready"), "- not read: slicer broke")
	// No vendor is out, and a project with no checkout has no count to show.
	gone := Markdown(Snapshot{Projects: []Project{{Name: "gone"}}})
	wantAll(t, "no vendor out", section(gone, "Caps and vendors"), "vendors out: none")
	if slices.Contains(headings(gone), "Unpushed") {
		t.Errorf("a project with no checkout has an Unpushed subsection:\n%s", gone)
	}
}

// Implement step 3 (S1620, adj 1082): an empty subsection is not written, and a
// count of 0 with no error is empty.
func TestMarkdownDropsEmptySubsections(t *testing.T) {
	saved := time.Date(2026, 12, 8, 14, 17, 0, 0, testZone)
	md := Markdown(Snapshot{SavedAt: saved, Projects: []Project{{Name: "p", Path: "/p",
		Runs: []Run{{ID: "r1", Item: "S1", State: "implement"}}}}})
	want := []string{"Saved", "Caps and vendors", "Tick prompt", "Project p", "Running"}
	if got := headings(md); !reflect.DeepEqual(got, want) {
		t.Errorf("headings = %q, want %q\n%s", got, want, md)
	}
	for _, l := range strings.Split(string(md), "\n") {
		if strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(l), "- ")) == "none" {
			t.Errorf("a none line: %q\n%s", l, md)
		}
	}
	two := Markdown(Snapshot{SavedAt: saved, Projects: []Project{{Name: "p", Path: "/p", Unpushed: 2}}})
	if got := strings.TrimSpace(section(two, "Unpushed")); got != "- 2 commits" {
		t.Errorf("Unpushed 2 = %q\n%s", got, two)
	}
	if !slices.Contains(headings(two), "Project p") {
		t.Errorf("a project with unpushed commits is idle:\n%s", two)
	}
}

// Implement step 3 (S1620, adj 1082): a project with nothing to show is named on
// one idle: line, and handoff.json keeps it.
func TestMarkdownListsIdleProjectsOnOneLine(t *testing.T) {
	snap := Snapshot{Version: Version, SavedAt: time.Date(2026, 12, 8, 14, 17, 0, 0, testZone), SavedBy: "tick",
		Projects: []Project{
			{Name: "ork", Path: "/work/ork", Runs: []Run{{ID: "r1", Item: "S1", State: "implement"}}},
			{Name: "slicer", Path: "/work/slicer"},
			{Name: "adjudicate", Path: "/work/adjudicate", ReadyError: "slicer: plan-parallel needs files_section on S5"},
			{Name: "suite"},
		}}
	md := Markdown(snap)
	text := string(md)
	if got := headings(md); !reflect.DeepEqual(got, []string{"Saved", "Caps and vendors", "Tick prompt", "Project ork", "Running"}) {
		t.Errorf("headings = %q\n%s", got, md)
	}
	if !strings.HasSuffix(text, "\n\nidle: slicer, adjudicate, suite\n") {
		t.Errorf("no idle line at the end:\n%s", md)
	}
	if strings.Contains(text, "files_section") {
		t.Errorf("the files_section error is written:\n%s", md)
	}
	if strings.Count(text, "idle:") != 1 {
		t.Errorf("idle lines:\n%s", md)
	}
	snap.Projects = snap.Projects[:1]
	if strings.Contains(string(Markdown(snap)), "idle:") {
		t.Errorf("an idle line with no idle project:\n%s", Markdown(snap))
	}

	// handoff.json keeps every project and the error.
	snap.Projects = []Project{
		{Name: "ork", Path: "/work/ork", Runs: []Run{{ID: "r1", Item: "S1", State: "implement"}}},
		{Name: "slicer", Path: "/work/slicer"},
		{Name: "adjudicate", Path: "/work/adjudicate", ReadyError: "slicer: plan-parallel needs files_section on S5"},
		{Name: "suite"},
	}
	dir := t.TempDir()
	if err := Write(dir, snap, ""); err != nil {
		t.Fatal(err)
	}
	got, err := Read(dir)
	if err != nil || len(got.Projects) != 4 || got.Projects[2].ReadyError != snap.Projects[2].ReadyError {
		t.Errorf("Read = %+v, %v", got, err)
	}
}

// Implement step 3 (S1620, adj 1082): only the files_section error is dropped.
func TestMarkdownKeepsOtherReadErrors(t *testing.T) {
	for _, c := range []struct {
		name string
		p    Project
		want string
	}{
		{"ready", Project{Name: "p", ReadyError: "slicer broke"}, "- not read: slicer broke"},
		{"unpushed", Project{Name: "p", UnpushedError: "no upstream"}, "- not read: no upstream"},
		{"status part", Project{Name: "p", Errors: []string{"open: adj broke"}}, "- not read: open: adj broke"},
	} {
		md := Markdown(Snapshot{Projects: []Project{c.p}})
		wantAll(t, c.name, string(md), c.want)
		if !slices.Contains(headings(md), "Project p") || strings.Contains(string(md), "idle:") {
			t.Errorf("%s: the project is idle:\n%s", c.name, md)
		}
	}
	// The error that is dropped does not hide a second one.
	md := Markdown(Snapshot{Projects: []Project{{Name: "p", ReadyError: "needs files_section", UnpushedError: "no upstream"}}})
	if strings.Contains(string(md), "files_section") || !strings.Contains(string(md), "no upstream") {
		t.Errorf("dropped the wrong error:\n%s", md)
	}
}

// notes makes n open notes of one project, ids 1..n, as a project holds them:
// newest first.
func notes(n int) []Note {
	var out []Note
	for i := n; i >= 1; i-- {
		out = append(out, Note{ID: i, Project: "p", Text: "note " + string(rune('a'+i-1)),
			AddedAt: time.Date(2026, 12, 8, 10, i, 0, 0, time.UTC)})
	}
	return out
}

// Implement step 3 (S1620, adj 1080): a project shows its 10 newest notes and a
// count of the rest.
func TestMarkdownCapsNotesAtTen(t *testing.T) {
	zoned := func(p Project) []byte {
		return Markdown(Snapshot{SavedAt: time.Date(2026, 12, 8, 14, 17, 0, 0, testZone), Projects: []Project{p}})
	}
	all := notes(13)
	all[0].Text = "line one\nline two"
	md := zoned(Project{Name: "p", Path: "/p", Notes: all})
	got := strings.Split(strings.TrimSpace(section(md, "Notes")), "\n")
	if len(got) != 11 {
		t.Fatalf("Notes = %q", got)
	}
	// 10:13 UTC is 05:13 in the snapshot's zone.
	if got[0] != "- #13 2026-12-08 05:13 EST line one line two" || got[1] != "- #12 2026-12-08 05:12 EST note l" || got[9] != "- #4 2026-12-08 05:04 EST note d" {
		t.Errorf("Notes = %q", got)
	}
	if got[10] != "- 3 more: ork handoff note list --project p" {
		t.Errorf("more line = %q", got[10])
	}
	if strings.Contains(string(md), "#3 ") {
		t.Errorf("a note past the cap is listed:\n%s", md)
	}
	// Notes come after Unpushed and before Open asks.
	full := zoned(Project{Name: "p", Path: "/p", Unpushed: 1, Notes: notes(1),
		OpenAsks: []Ask{{ID: 1, Key: "k", Title: "t"}}})
	want := []string{"Saved", "Caps and vendors", "Tick prompt", "Project p", "Unpushed", "Notes", "Open asks"}
	if h := headings(full); !reflect.DeepEqual(h, want) {
		t.Errorf("headings = %q, want %q", h, want)
	}

	for _, n := range []int{10, 1} {
		md := zoned(Project{Name: "p", Path: "/p", Notes: notes(n)})
		if strings.Contains(string(md), "more") || strings.Count(section(md, "Notes"), "\n- #") != n {
			t.Errorf("%d notes:\n%s", n, md)
		}
	}
	// A project whose only content is one note is not idle.
	md = zoned(Project{Name: "p", Path: "/p", Notes: notes(1)})
	if !slices.Contains(headings(md), "Project p") || strings.Contains(string(md), "idle:") {
		t.Errorf("a project with a note is idle:\n%s", md)
	}
}

// heldAsk is record 1090 of S1619's held slice.
func heldAsk() *HeldAsk {
	return &HeldAsk{ID: 1090, Key: "ops.autopilot-home", Title: "Where does autopilot run?",
		Options:        []AskOption{{Label: "daemon", Summary: "inside the daemon"}, {Label: "subprocess", Summary: "a child process"}},
		Recommendation: "daemon"}
}

// Implement step 3 (S1620, adj 1081): the open ask that references a held slice
// is under the slice, with its options.
func TestMarkdownPutsTheLinkedAskUnderAHeldSlice(t *testing.T) {
	md := Markdown(Snapshot{Projects: []Project{{Name: "p", Path: "/p",
		OpenAsks: []Ask{{ID: 1090, Key: "ops.autopilot-home", Title: "Where does autopilot run?"}, {ID: 1091, Key: "ui.x", Title: "Other"}},
		Held:     []Held{{ID: "S1619", Title: "Autopilot", Ask: heldAsk()}, {ID: "S7", Title: "Plain"}},
	}}})
	want := []string{
		"- held S1619: Autopilot",
		"      ask 1090 ops.autopilot-home: Where does autopilot run?",
		"      daemon: inside the daemon (recommended)",
		"      subprocess: a child process",
	}
	asks := strings.Split(strings.TrimSpace(section(md, "Open asks")), "\n")
	at := slices.Index(asks, want[0])
	if at < 0 || at+4 > len(asks) || !reflect.DeepEqual(asks[at:at+4], want) {
		t.Fatalf("Open asks = %q, want %q in it", asks, want)
	}
	if strings.Count(string(md), "ask 1090") != 1 {
		t.Errorf("record 1090 is listed twice:\n%s", md)
	}
	if !slices.Contains(asks, "- ask 1091 ui.x: Other") || !slices.Contains(asks, "- held S7: Plain") {
		t.Errorf("Open asks = %q", asks)
	}
	if i := slices.Index(asks, "- held S7: Plain"); i+1 < len(asks) && strings.HasPrefix(asks[i+1], " ") {
		t.Errorf("a held item with no ask has lines under it: %q", asks)
	}

	// A recommendation that names no option is said on its own line.
	free := heldAsk()
	free.Recommendation = "ask Jon in the morning"
	md = Markdown(Snapshot{Projects: []Project{{Name: "p", Path: "/p", Held: []Held{{ID: "S1619", Title: "Autopilot", Ask: free}}}}})
	wantAll(t, "free recommendation", string(md), "      subprocess: a child process\n      recommended: ask Jon in the morning\n")
	if strings.Contains(string(md), "(recommended)") {
		t.Errorf("an option is marked recommended:\n%s", md)
	}
	// No recommendation marks no option.
	none := heldAsk()
	none.Recommendation = ""
	md = Markdown(Snapshot{Projects: []Project{{Name: "p", Path: "/p", Held: []Held{{ID: "S1619", Title: "Autopilot", Ask: none}}}}})
	if strings.Contains(string(md), "recommended") {
		t.Errorf("no recommendation was made:\n%s", md)
	}
}

// Implement step 2: text from runs, asks and the prompt cannot add a heading or
// send a control code to the terminal.
func TestMarkdownKeepsFreeTextInPlace(t *testing.T) {
	s := testSnapshot()
	s.Prompt = "line one\n```\n## Not a heading\n\x1b[31mred\n"
	s.Projects[0].Runs[1].Question = "first\n## Injected\x1b[2J"
	s.Projects[0].Runs[1].Wait = "x\r\n## Under the run\x1b[2J; next: ork answer\r"
	s.Projects[0].OpenAsks[0].Title = "t\r\n### Also injected"
	md := Markdown(s)
	want := []string{"Saved", "Caps and vendors", "Tick prompt", "Project alpha",
		"Running", "Unlanded", "Unpushed", "Open asks", "Ready"}
	if got := headings(md); !reflect.DeepEqual(got, want) {
		t.Errorf("headings = %q, want %q\n%s", got, want, md)
	}
	if bytes.ContainsAny(md, "\x1b\r") {
		t.Errorf("control codes got through:\n%q", md)
	}
	// The prompt keeps its own lines.
	wantAll(t, "Tick prompt", string(md), "line one\n```\n## Not a heading\n")
	// Lines under a run are indented too far to start a markdown block.
	wantAll(t, "lines under the run", string(md), "\n      ## Injected[2J\n", "\n      ## Under the run[2J\n")
}

// entry returns a run's line and the indented lines under it.
func entry(t *testing.T, md []byte, id string) []string {
	t.Helper()
	var out []string
	for _, line := range strings.Split(string(md), "\n") {
		switch {
		case strings.HasPrefix(line, "- "+id+" "):
			out = append(out, line)
		case out != nil && strings.HasPrefix(line, " "):
			out = append(out, line)
		case out != nil:
			return out
		}
	}
	t.Fatalf("no run %q in:\n%s", id, md)
	return nil
}

// Implement step 2: what a run waits for is under its line, one line each, and
// the question is not said twice.
func TestMarkdownPutsTheWaitUnderTheRunLine(t *testing.T) {
	one := func(r Run) []string {
		r.ID, r.Item, r.State = "r", "S1", "paused"
		return entry(t, Markdown(Snapshot{Projects: []Project{{Name: "p", Path: "/p", Runs: []Run{r}}}}), "r")
	}
	const head = "- r S1 paused, round 0, fix rounds 0"
	for _, c := range []struct {
		name string
		run  Run
		want []string
	}{
		{"owner question", Run{Question: "Which store?", QuestionKey: "storage.engine", Wait: pausedWait}, []string{
			head + ", question: Which store? (key storage.engine)",
			"      Options:",
			"      1. sqlite: one file",
			"      2. files: no dependency",
			"      Recommend: 1 - it is there",
			"      next: ork answer alpha-run-b TEXT",
		}},
		{"context before the question", Run{Question: "Which store?", Wait: "Both work.\nQuestion: Which store?; next: ork answer r TEXT"}, []string{
			head + ", question: Which store?",
			"      Both work.",
			"      next: ork answer r TEXT",
		}},
		{"free-text question", Run{Question: "Which store should it use?\nsqlite is there.", QuestionKey: "storage.engine",
			Wait: "Which store should it use?\nsqlite is there.; next: ork answer r TEXT"}, []string{
			head + ", question: Which store should it use? (key storage.engine)",
			"      sqlite is there.",
			"      next: ork answer r TEXT",
		}},
		{"permission", Run{Question: "Allow go test?", Wait: "Allow go test?; next: ork answer r allow|deny"}, []string{
			head + ", question: Allow go test?",
			"      next: ork answer r allow|deny",
		}},
		{"key with no question", Run{QuestionKey: "storage.engine"}, []string{head + ", key storage.engine"}},
		{"no question", Run{Wait: "the check is red\nsee the log; next: ork retry r"}, []string{
			head,
			"      wait: the check is red",
			"      see the log",
			"      next: ork retry r",
		}},
		{"no command", Run{Wait: "waits on S2; next: "}, []string{head, "      wait: waits on S2; next:"}},
	} {
		if got := one(c.run); !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s:\n got %q\nwant %q", c.name, got, c.want)
		}
	}
}

// Implement step 2: one commit is not "1 commits". No commit is not written
// (S1620, adj 1082).
func TestMarkdownCountsOneCommit(t *testing.T) {
	for n, want := range map[int]string{0: "", 1: "- 1 commit", 2: "- 2 commits"} {
		md := Markdown(Snapshot{Projects: []Project{{Name: "p", Path: "/p", Unpushed: n}}})
		if got := strings.TrimSpace(section(md, "Unpushed")); got != want {
			t.Errorf("%d: %q, want %q", n, got, want)
		}
	}
}

// Implement step 2: when only the copy fails, the error says the snapshot is
// saved.
func TestWriteSaysTheSnapshotIsSavedWhenOnlyTheCopyFails(t *testing.T) {
	root := t.TempDir()
	dir, scratch := filepath.Join(root, "handoff"), filepath.Join(root, "missing", "handoff-latest.md")
	err := Write(dir, testSnapshot(), scratch)
	if err == nil || !strings.HasPrefix(err.Error(), "snapshot saved, but not the copy at "+scratch+": ") || !errors.Is(err, os.ErrNotExist) {
		t.Errorf("err = %v", err)
	}
	if _, err := Read(dir); err != nil {
		t.Error(err)
	}
	if _, err := os.Stat(filepath.Join(dir, MarkdownName)); err != nil {
		t.Error(err)
	}
}

func TestWriteIsAtomicAndCopiesTheMarkdown(t *testing.T) {
	root := t.TempDir()
	dir, scratch := filepath.Join(root, "state", "handoff"), filepath.Join(root, "handoff-latest.md")
	snap := testSnapshot()
	snap.SavedAt = snap.SavedAt.UTC()
	snap.VendorsOut[0].Until = snap.VendorsOut[0].Until.UTC()
	if err := Write(dir, snap, scratch); err != nil {
		t.Fatal(err)
	}
	names := func(dir string) []string {
		entries, err := os.ReadDir(dir)
		if err != nil {
			t.Fatal(err)
		}
		var out []string
		for _, e := range entries {
			out = append(out, e.Name())
		}
		return out
	}
	if got := names(dir); !reflect.DeepEqual(got, []string{"handoff.json", "handoff.md"}) {
		t.Fatalf("dir = %q", got)
	}
	if got := names(root); !reflect.DeepEqual(got, []string{"handoff-latest.md", "state"}) {
		t.Fatalf("scratch dir = %q", got)
	}
	md, err := os.ReadFile(filepath.Join(dir, MarkdownName))
	if err != nil || !bytes.Equal(md, Markdown(snap)) || len(md) == 0 {
		t.Fatalf("handoff.md = %q, %v", md, err)
	}
	if got, err := os.ReadFile(scratch); err != nil || !bytes.Equal(got, md) {
		t.Errorf("copy = %q, %v", got, err)
	}
	data, err := os.ReadFile(filepath.Join(dir, JSONName))
	if err != nil || !bytes.Contains(data, []byte("\n  \"saved_by\": \"tick\"")) {
		t.Errorf("handoff.json is not indented: %q, %v", data, err)
	}
	got, err := Read(dir)
	if err != nil || got == nil || !reflect.DeepEqual(*got, snap) {
		t.Errorf("Read = %+v, %v; want %+v", got, err, snap)
	}
	// A second save replaces the files, and no scratch path writes no copy.
	if err := os.Remove(scratch); err != nil {
		t.Fatal(err)
	}
	snap.SavedBy = "daemon"
	if err := Write(dir, snap, ""); err != nil {
		t.Fatal(err)
	}
	if got := names(root); !reflect.DeepEqual(got, []string{"state"}) {
		t.Errorf("an empty scratch path left %q", got)
	}
	if got, err := Read(dir); err != nil || got.SavedBy != "daemon" {
		t.Errorf("Read = %+v, %v", got, err)
	}
}

// Implement step 2: a write that cannot finish leaves no temp file behind.
func TestWriteFileLeavesNoTempFileOnError(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "taken")
	if err := os.MkdirAll(filepath.Join(target, "child"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := WriteFile(target, []byte("x")); err == nil {
		t.Fatal("WriteFile over a directory succeeded")
	}
	entries, err := os.ReadDir(dir)
	if err != nil || len(entries) != 1 {
		t.Errorf("entries = %v, %v", entries, err)
	}
}

func TestReadReportsAMissingSnapshot(t *testing.T) {
	if got, err := Read(t.TempDir()); !errors.Is(err, os.ErrNotExist) || got != nil {
		t.Errorf("Read = %+v, %v", got, err)
	}
}
