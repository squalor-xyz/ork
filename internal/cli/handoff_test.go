// SPDX-License-Identifier: GPL-3.0-or-later

package cli

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/squalor-xyz/ork/internal/daemon"
	"github.com/squalor-xyz/ork/internal/handoff"
	"github.com/squalor-xyz/ork/internal/ipc"
	"github.com/squalor-xyz/ork/internal/registry"
)

// handoffApp records the saves and answers each with what it was asked for.
func handoffApp(t *testing.T, sent *[]daemon.HandoffSaveParams) *App {
	return &App{
		Socket: "/nonexistent/ork-handoff.sock",
		Start:  func(context.Context) error { t.Error("a daemon was started"); return nil },
		Call: func(_ context.Context, method string, params, result any) error {
			if method != "handoff.save" {
				t.Errorf("method = %q", method)
			}
			p := params.(daemon.HandoffSaveParams)
			*sent = append(*sent, p)
			*result.(*daemon.HandoffSaveResult) = daemon.HandoffSaveResult{JSON: "/s/handoff.json", Markdown: "/s/handoff.md", Scratch: p.Scratch}
			return nil
		},
	}
}

func TestHandoffSaveCallsTheDaemon(t *testing.T) {
	dir := t.TempDir()
	prompt := filepath.Join(dir, "tick.md")
	if err := os.WriteFile(prompt, []byte("tick: keep going\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	var sent []daemon.HandoffSaveParams
	app := handoffApp(t, &sent)
	code, stdout, stderr := run(t, app, "handoff", "save", "--prompt", prompt)
	if code != 0 || stderr != "" || stdout != "/s/handoff.json\n/s/handoff.md\n" {
		t.Errorf("exit %d, stdout %q, stderr %q", code, stdout, stderr)
	}
	text := "tick: keep going\n"
	if want := []daemon.HandoffSaveParams{{By: "tick", Prompt: &text}}; !reflect.DeepEqual(sent, want) {
		t.Errorf("sent = %+v", sent)
	}

	sent = nil
	code, stdout, stderr = run(t, app, "handoff", "save", "--prompt", filepath.Join(dir, "none.md"))
	if code != 1 || stdout != "" || !strings.Contains(stderr, "none.md") {
		t.Errorf("missing file: exit %d, stdout %q, stderr %q", code, stdout, stderr)
	}
	if len(sent) != 0 {
		t.Errorf("missing file sent %+v", sent)
	}
}

// Implement step 5: --scratch names a directory, which the daemon is given as an
// absolute path because it does not share the caller's working directory.
func TestHandoffSaveScratchAndJSON(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)
	var sent []daemon.HandoffSaveParams
	app := handoffApp(t, &sent)
	code, stdout, stderr := run(t, app, "handoff", "save", "--scratch", "notes")
	// The temp directory's path may hold a symlink, so ask for the same one.
	wd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	want := filepath.Join(wd, "notes", "handoff-latest.md")
	if code != 0 || stderr != "" || stdout != "/s/handoff.json\n/s/handoff.md\n"+want+"\n" {
		t.Errorf("exit %d, stdout %q, stderr %q", code, stdout, stderr)
	}
	if len(sent) != 1 || sent[0].Scratch != want || sent[0].Prompt != nil || sent[0].By != "tick" {
		t.Errorf("sent = %+v", sent)
	}
	code, stdout, stderr = run(t, app, "handoff", "save", "--json")
	var got daemon.HandoffSaveResult
	if err := json.Unmarshal([]byte(stdout), &got); err != nil {
		t.Fatalf("exit %d, stdout %q, stderr %q: %v", code, stdout, stderr, err)
	}
	if code != 0 || got != (daemon.HandoffSaveResult{JSON: "/s/handoff.json", Markdown: "/s/handoff.md"}) {
		t.Errorf("exit %d, result %+v", code, got)
	}
}

// Implement step 5: a failed save exits 1 and prints no path.
func TestHandoffSaveReportsADaemonError(t *testing.T) {
	app := &App{Call: func(context.Context, string, any, any) error { return errors.New("disk is full") }}
	code, stdout, stderr := run(t, app, "handoff", "save")
	if code != 1 || stdout != "" || !strings.Contains(stderr, "disk is full") {
		t.Errorf("exit %d, stdout %q, stderr %q", code, stdout, stderr)
	}
}

func TestHandoffResumePrintsTheMarkdown(t *testing.T) {
	state := t.TempDir()
	t.Setenv("XDG_STATE_HOME", state)
	code, stdout, stderr := run(t, helpApp(t), "handoff", "resume")
	if code != 1 || stdout != "" || !strings.Contains(stderr, "no handoff saved yet; run ork handoff save") {
		t.Errorf("none saved: exit %d, stdout %q, stderr %q", code, stdout, stderr)
	}

	dir := filepath.Join(state, "ork", "handoff")
	snap := handoff.Snapshot{Version: handoff.Version, SavedAt: time.Date(2026, 12, 8, 14, 17, 0, 0, time.UTC), SavedBy: "tick"}
	if err := handoff.Write(dir, snap, ""); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		args []string
		file string
	}{
		{[]string{"handoff", "resume"}, "handoff.md"},
		{[]string{"handoff", "resume", "--json"}, "handoff.json"},
	} {
		want, err := os.ReadFile(filepath.Join(dir, c.file))
		if err != nil {
			t.Fatal(err)
		}
		code, stdout, stderr := run(t, helpApp(t), c.args...)
		if code != 0 || stderr != "" || stdout != string(want) {
			t.Errorf("%q: exit %d, stdout %q, stderr %q; want %s", c.args, code, stdout, stderr, c.file)
		}
	}
}

// handoffNoteApp answers each handoff.note call with reply and records the
// params. The registry holds one project, "ork", at /projects/ork, and the
// working directory is that path.
func handoffNoteApp(t *testing.T, sent *[]daemon.HandoffNoteParams, reply func(daemon.HandoffNoteParams) (daemon.HandoffNoteResult, error)) *App {
	t.Helper()
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	path, err := registry.DefaultPath()
	if err != nil {
		t.Fatal(err)
	}
	file := &registry.File{Version: registry.Version, Projects: []registry.Project{{Name: "ork", Path: "/projects/ork"}}}
	if err := registry.Save(path, file); err != nil {
		t.Fatal(err)
	}
	return &App{
		Socket: "/nonexistent/ork-note.sock",
		Start:  func(context.Context) error { t.Error("a daemon was started"); return nil },
		Getwd:  func() (string, error) { return "/projects/ork", nil },
		Call: func(_ context.Context, method string, params, result any) error {
			if method != daemon.MethodHandoffNote {
				t.Errorf("method = %q", method)
			}
			p := params.(daemon.HandoffNoteParams)
			*sent = append(*sent, p)
			res, err := reply(p)
			if err != nil {
				return err
			}
			*result.(*daemon.HandoffNoteResult) = res
			return nil
		},
	}
}

// Implement step 6: note add, list and done send handoff.note and print one
// plain line for each result.
func TestHandoffNoteCommands(t *testing.T) {
	localZone(t)
	at := time.Date(2026, 12, 8, 14, 17, 0, 0, time.UTC)
	notes := []handoff.Note{
		{ID: 4, Project: "ork", Text: "check the docs", AddedAt: at.Add(time.Hour)},
		{ID: 3, Project: "slicer", Text: "ask Jon", AddedAt: at},
	}
	var sent []daemon.HandoffNoteParams
	app := handoffNoteApp(t, &sent, func(p daemon.HandoffNoteParams) (daemon.HandoffNoteResult, error) {
		switch p.Op {
		case "add":
			return daemon.HandoffNoteResult{Notes: []handoff.Note{{ID: 5, Project: p.Project, Text: p.Text, AddedAt: at}}}, nil
		case "list":
			return daemon.HandoffNoteResult{Notes: notes}, nil
		}
		for _, id := range p.IDs {
			if id == 9 {
				return daemon.HandoffNoteResult{}, &ipc.Error{Code: daemon.CodeNotFound, Message: "no open note 9"}
			}
		}
		return daemon.HandoffNoteResult{Notes: notes}, nil
	})

	code, stdout, stderr := run(t, app, "handoff", "note", "add", "--project", "slicer", "ask", "Jon")
	if code != 0 || stderr != "" || stdout != "note 5 added to slicer\n" {
		t.Errorf("add: exit %d, stdout %q, stderr %q", code, stdout, stderr)
	}
	if want := (daemon.HandoffNoteParams{Op: "add", Project: "slicer", Text: "ask Jon"}); !reflect.DeepEqual(sent[0], want) {
		t.Errorf("add sent %+v, want %+v", sent[0], want)
	}

	sent = nil
	code, stdout, stderr = run(t, app, "handoff", "note", "list", "--project", "ork")
	want := "#4 2026-12-08 17:17 T ork: check the docs\n#3 2026-12-08 16:17 T slicer: ask Jon\n"
	if code != 0 || stderr != "" || stdout != want {
		t.Errorf("list: exit %d, stdout %q, stderr %q; want %q", code, stdout, stderr, want)
	}
	if want := (daemon.HandoffNoteParams{Op: "list", Project: "ork"}); !reflect.DeepEqual(sent[0], want) {
		t.Errorf("list sent %+v, want %+v", sent[0], want)
	}

	code, stdout, stderr = run(t, app, "handoff", "note", "list", "--project", "ork", "--json")
	var got daemon.HandoffNoteResult
	if err := json.Unmarshal([]byte(stdout), &got); err != nil {
		t.Fatalf("list --json: exit %d, stdout %q, stderr %q: %v", code, stdout, stderr, err)
	}
	if code != 0 || len(got.Notes) != 2 || got.Notes[0].ID != 4 || got.Notes[1].Text != "ask Jon" {
		t.Errorf("list --json: exit %d, result %+v", code, got)
	}

	sent = nil
	code, stdout, stderr = run(t, app, "handoff", "note", "done", "3", "4")
	if code != 0 || stderr != "" || stdout != "done: 3, 4\n" {
		t.Errorf("done: exit %d, stdout %q, stderr %q", code, stdout, stderr)
	}
	if want := (daemon.HandoffNoteParams{Op: "done", IDs: []int{3, 4}}); !reflect.DeepEqual(sent[0], want) {
		t.Errorf("done sent %+v, want %+v", sent[0], want)
	}

	code, stdout, stderr = run(t, app, "handoff", "note", "done", "9")
	if code != 1 || stdout != "" || !strings.Contains(stderr, "no open note 9") {
		t.Errorf("done of a missing note: exit %d, stdout %q, stderr %q", code, stdout, stderr)
	}

	empty := handoffNoteApp(t, &sent, func(daemon.HandoffNoteParams) (daemon.HandoffNoteResult, error) {
		return daemon.HandoffNoteResult{}, nil
	})
	code, stdout, stderr = run(t, empty, "handoff", "note", "list")
	if code != 0 || stderr != "" || stdout != "no open notes\n" {
		t.Errorf("empty list: exit %d, stdout %q, stderr %q", code, stdout, stderr)
	}
}

// Implement step 6: a bad note command exits 2 and sends nothing.
func TestHandoffNoteUsage(t *testing.T) {
	var sent []daemon.HandoffNoteParams
	app := handoffNoteApp(t, &sent, func(daemon.HandoffNoteParams) (daemon.HandoffNoteResult, error) {
		return daemon.HandoffNoteResult{}, nil
	})
	for _, args := range [][]string{
		{"handoff", "note"},
		{"handoff", "note", "nonsense"},
		{"handoff", "note", "add"},
		{"handoff", "note", "add", "--project", "ork"},
		{"handoff", "note", "list", "extra"},
		{"handoff", "note", "done"},
		{"handoff", "note", "done", "x"},
		{"handoff", "note", "done", "0"},
		{"handoff", "note", "done", "-2"},
		{"handoff", "note", "done", "3", "3"},
		{"handoff", "note", "done", "--project", "ork", "3"},
	} {
		code, stdout, stderr := run(t, app, args...)
		if code != 2 || stdout != "" || !strings.Contains(stderr, "handoff note") {
			t.Errorf("%q: exit %d, stdout %q, stderr %q", args, code, stdout, stderr)
		}
	}
	if len(sent) != 0 {
		t.Errorf("bad usage sent %+v", sent)
	}
}

// Implement step 6: note list prints each note on one line, even when the stored
// text holds a newline or runs of spaces.
func TestHandoffNoteListPrintsOneLinePerNote(t *testing.T) {
	localZone(t)
	at := time.Date(2026, 12, 8, 14, 17, 0, 0, time.UTC)
	var sent []daemon.HandoffNoteParams
	app := handoffNoteApp(t, &sent, func(daemon.HandoffNoteParams) (daemon.HandoffNoteResult, error) {
		return daemon.HandoffNoteResult{Notes: []handoff.Note{
			{ID: 2, Project: "ork", Text: "first\nsecond  third\r\n", AddedAt: at},
			{ID: 1, Project: "ork", Text: "plain", AddedAt: at},
		}}, nil
	})
	code, stdout, stderr := run(t, app, "handoff", "note", "list", "--project", "ork")
	want := "#2 2026-12-08 16:17 T ork: first second third\n#1 2026-12-08 16:17 T ork: plain\n"
	if code != 0 || stderr != "" || stdout != want {
		t.Errorf("list: exit %d, stdout %q, stderr %q; want %q", code, stdout, stderr, want)
	}
}

// Implement step 6: `ork handoff` with no subcommand names every subcommand.
func TestHandoffUsageNamesNote(t *testing.T) {
	var sent []daemon.HandoffNoteParams
	app := handoffNoteApp(t, &sent, func(daemon.HandoffNoteParams) (daemon.HandoffNoteResult, error) {
		return daemon.HandoffNoteResult{}, nil
	})
	code, stdout, stderr := run(t, app, "handoff")
	if code != 2 || stdout != "" || !strings.Contains(stderr, "handoff needs save, resume or note") {
		t.Errorf("exit %d, stdout %q, stderr %q", code, stdout, stderr)
	}
}

// Implement step 6: with no --project, add and list use the registered project
// at the working directory. Add needs one; list falls back to every project.
func TestHandoffNoteDefaultsToTheCurrentProject(t *testing.T) {
	var sent []daemon.HandoffNoteParams
	app := handoffNoteApp(t, &sent, func(p daemon.HandoffNoteParams) (daemon.HandoffNoteResult, error) {
		return daemon.HandoffNoteResult{Notes: []handoff.Note{{ID: 1, Project: p.Project, Text: p.Text}}}, nil
	})
	code, stdout, stderr := run(t, app, "handoff", "note", "add", "later")
	if code != 0 || stderr != "" || stdout != "note 1 added to ork\n" {
		t.Errorf("add: exit %d, stdout %q, stderr %q", code, stdout, stderr)
	}
	if code, _, stderr := run(t, app, "handoff", "note", "list"); code != 0 {
		t.Errorf("list: exit %d, stderr %q", code, stderr)
	}
	want := []daemon.HandoffNoteParams{{Op: "add", Project: "ork", Text: "later"}, {Op: "list", Project: "ork"}}
	if !reflect.DeepEqual(sent, want) {
		t.Errorf("sent %+v, want %+v", sent, want)
	}

	sent = nil
	app.Getwd = func() (string, error) { return "/somewhere/else", nil }
	code, stdout, stderr = run(t, app, "handoff", "note", "add", "later")
	if code != 1 || stdout != "" || !strings.Contains(stderr, "no registered project at /somewhere/else; name one with --project") {
		t.Errorf("add elsewhere: exit %d, stdout %q, stderr %q", code, stdout, stderr)
	}
	if len(sent) != 0 {
		t.Errorf("add elsewhere sent %+v", sent)
	}
	if code, _, stderr := run(t, app, "handoff", "note", "list"); code != 0 {
		t.Errorf("list elsewhere: exit %d, stderr %q", code, stderr)
	}
	if want := []daemon.HandoffNoteParams{{Op: "list"}}; !reflect.DeepEqual(sent, want) {
		t.Errorf("list elsewhere sent %+v, want %+v", sent, want)
	}
}

func TestHandoffUsage(t *testing.T) {
	for _, args := range [][]string{
		{"handoff"},
		{"handoff", "nonsense"},
		{"handoff", "save", "extra"},
		{"handoff", "resume", "extra"},
	} {
		code, stdout, stderr := run(t, helpApp(t), args...)
		if code != 2 || stdout != "" || !strings.Contains(stderr, "handoff") {
			t.Errorf("%q: exit %d, stdout %q, stderr %q", args, code, stdout, stderr)
		}
	}
	want := wantBlocks(t, "handoff")
	for _, entry := range []string{"  ork handoff save ", "  ork handoff resume ", "  ork handoff note add ", "10 newest"} {
		if !strings.Contains(want, entry) {
			t.Errorf("no usage entry %q:\n%s", entry, want)
		}
	}
	code, stdout, stderr := run(t, helpApp(t), "handoff", "--help")
	if code != 0 || stderr != "" || stdout != want {
		t.Errorf("--help: exit %d, stdout:\n%s\nstderr %q\nwant:\n%s", code, stdout, stderr, want)
	}
}
