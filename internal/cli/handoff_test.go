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
	for _, entry := range []string{"  ork handoff save ", "  ork handoff resume "} {
		if !strings.Contains(want, entry) {
			t.Errorf("no usage entry %q:\n%s", entry, want)
		}
	}
	code, stdout, stderr := run(t, helpApp(t), "handoff", "--help")
	if code != 0 || stderr != "" || stdout != want {
		t.Errorf("--help: exit %d, stdout:\n%s\nstderr %q\nwant:\n%s", code, stdout, stderr, want)
	}
}
