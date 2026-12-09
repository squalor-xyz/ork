// SPDX-License-Identifier: GPL-3.0-or-later

package claude

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestArgsKeepsAShortPromptLast(t *testing.T) {
	s := Spec{Bin: "claude", Prompt: strings.Repeat("a", promptArgMax), Allowlist: []string{"Read"}}
	args, err := s.Args()
	if err != nil {
		t.Fatal(err)
	}
	if len(args) == 0 || args[len(args)-1] != s.Prompt {
		t.Fatal("short prompt is not the last argument")
	}
	if s.promptOnStdin() {
		t.Fatal("short prompt selected stdin")
	}
}

func TestArgsLeavesALongPromptOff(t *testing.T) {
	s := Spec{Bin: "claude", Prompt: strings.Repeat("a", promptArgMax+1), Allowlist: []string{"Read"}}
	args, err := s.Args()
	if err != nil {
		t.Fatal(err)
	}
	if slices.Contains(args, s.Prompt) {
		t.Error("long prompt is an argument")
	}
	if len(args) == 0 || args[len(args)-1] != "none" {
		t.Error("last argument is not the permission-prompts value none")
	}
	if !s.promptOnStdin() {
		t.Error("long prompt did not select stdin")
	}
}

func TestRunPassesALongPromptOnStdin(t *testing.T) {
	testRunPromptInput(t, strings.Repeat("a", 3<<20), true)
}

// TestRunSendsNoStdinForAShortPrompt guards the existing argument transport.
// ork:passes-on-base
func TestRunSendsNoStdinForAShortPrompt(t *testing.T) {
	testRunPromptInput(t, "review", false)
}

func testRunPromptInput(t *testing.T, prompt string, stdin bool) {
	t.Helper()
	p := replayPlanExit(t, "02-stream-json")
	dir := t.TempDir()
	p.ArgsLog = filepath.Join(dir, "args.json")
	p.StdinLog = filepath.Join(dir, "stdin.txt")
	s := fakeSpec(t, p)
	s.Prompt = prompt
	s.Allowlist = []string{"Read"}
	round, err := Run(context.Background(), s)
	if err != nil {
		t.Fatal(err)
	}
	if round.Class != ClassOK {
		t.Errorf("round class = %s, want ok", round.Class)
	}
	data, err := os.ReadFile(p.ArgsLog)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	if err := json.Unmarshal(data, &got); err != nil {
		t.Fatal(err)
	}
	want, err := s.Args()
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(got, want) {
		t.Error("binary arguments differ from Args")
	}
	if !slices.Equal(round.Command, append([]string{s.Bin}, want...)) {
		t.Error("Round.Command differs from started command")
	}
	if stdin {
		if slices.Contains(got, prompt) {
			t.Error("binary received long prompt argument")
		}
	} else if len(got) == 0 || got[len(got)-1] != prompt {
		t.Error("binary did not receive short prompt last")
	}
	input, err := os.ReadFile(p.StdinLog)
	if err != nil {
		t.Fatal(err)
	}
	wantInput := ""
	if stdin {
		wantInput = prompt
	}
	if string(input) != wantInput {
		t.Errorf("stdin differs from expected prompt input: got %d bytes, want %d", len(input), len(wantInput))
	}
}
