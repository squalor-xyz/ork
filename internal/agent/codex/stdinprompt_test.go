// SPDX-License-Identifier: GPL-3.0-or-later

package codex

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
)

func TestCodexArgsPromptTransport(t *testing.T) {
	for _, resume := range []string{"", "thread"} {
		for _, n := range []int{promptArgMax, promptArgMax + 1} {
			prompt := strings.Repeat("a", n)
			s := Spec{Dir: "/work", Prompt: prompt, Resume: resume}
			args, err := s.Args()
			if err != nil {
				t.Fatalf("resume %q, %d bytes: %v", resume, n, err)
			}
			if n == promptArgMax {
				if args[len(args)-1] != prompt || s.promptOnStdin() {
					t.Errorf("resume %q: %d-byte prompt is not the last argument", resume, n)
				}
				continue
			}
			if slices.Contains(args, prompt) || args[len(args)-1] != "-" || !s.promptOnStdin() {
				t.Errorf("resume %q: %d-byte prompt is not sent on stdin", resume, n)
			}
		}
	}
}

func TestCodexRunPassesALongPromptOnStdin(t *testing.T) {
	testRunPromptInput(t, strings.Repeat("a", 3<<20), true)
}

// ork:passes-on-base
func TestCodexRunSendsNoStdinForAShortPrompt(t *testing.T) {
	testRunPromptInput(t, "brief", false)
}

func testRunPromptInput(t *testing.T, prompt string, stdin bool) {
	t.Helper()
	s := fake(t, fixture(t, "01-plain-stream-jsonl"), false)
	dir := t.TempDir()
	argsLog := filepath.Join(dir, "args.json")
	stdinLog := filepath.Join(dir, "stdin.txt")
	s.Prompt = prompt
	s.Env = append(os.Environ(), "ORK_CODEX_CAPTURE="+argsLog, "ORK_CODEX_STDIN_LOG="+stdinLog)
	round, err := Run(context.Background(), s)
	if err != nil || round.Exit != ExitOK {
		t.Fatalf("round %+v: %v", round, err)
	}
	data, err := os.ReadFile(argsLog)
	if err != nil {
		t.Fatal(err)
	}
	var capture struct {
		Dir  string
		Args []string
	}
	if err := json.Unmarshal(data, &capture); err != nil {
		t.Fatal(err)
	}
	want, err := s.Args()
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(capture.Args, want) {
		t.Error("binary arguments differ from Args")
	}
	if !reflect.DeepEqual(round.Command, append([]string{"codex"}, want...)) {
		t.Error("Round.Command differs from started command")
	}
	if stdin {
		if slices.Contains(capture.Args, prompt) || capture.Args[len(capture.Args)-1] != "-" {
			t.Error("binary did not receive a dash for the long prompt")
		}
	} else if capture.Args[len(capture.Args)-1] != prompt {
		t.Error("binary did not receive short prompt last")
	}
	input, err := os.ReadFile(stdinLog)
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
