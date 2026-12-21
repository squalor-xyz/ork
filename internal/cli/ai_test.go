// SPDX-License-Identifier: GPL-3.0-or-later

package cli

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/squalor-xyz/ork/internal/engine"
	"github.com/squalor-xyz/ork/internal/roles"
)

// S233 (*proposed*): ork ai instructions and ork ai skill print the agent guide
// and the SKILL.md built from it, with no daemon.

// aiApp is an App with no daemon: it has no socket and no Start function, and
// it fails the test on any daemon call. cwd is the directory the install option
// writes under.
func aiApp(t *testing.T, cwd string) *App {
	t.Helper()
	return &App{
		Getwd: func() (string, error) { return cwd, nil },
		Call: func(_ context.Context, method string, _, _ any) error {
			t.Errorf("the daemon was called with %s", method)
			return nil
		},
	}
}

func readFile(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestAIInstructionsPrintsGuideWithoutDaemon(t *testing.T) {
	code, stdout, stderr := run(t, aiApp(t, t.TempDir()), "ai", "instructions")
	if code != 0 || stderr != "" {
		t.Fatalf("exit %d, stderr %q; want exit 0", code, stderr)
	}
	if !strings.HasPrefix(stdout, "# ") {
		t.Errorf("the guide does not start with a heading line: %.60q", stdout)
	}
	if !strings.Contains(stdout, "ork- id") {
		t.Errorf("the guide does not name the ork- id rule:\n%s", stdout)
	}
	if stdout != aiGuide {
		t.Errorf("ai instructions did not print the embedded guide")
	}
}

func TestAISkillPrintsSkillMD(t *testing.T) {
	code, stdout, stderr := run(t, aiApp(t, t.TempDir()), "ai", "skill")
	if code != 0 || stderr != "" {
		t.Fatalf("exit %d, stderr %q; want exit 0", code, stderr)
	}
	front, body, ok := strings.Cut(strings.TrimPrefix(stdout, "---\n"), "\n---\n")
	if !strings.HasPrefix(stdout, "---\n") || !ok {
		t.Fatalf("the skill does not start with YAML front matter:\n%.200s", stdout)
	}
	lines := strings.Split(front, "\n")
	if len(lines) != 2 || lines[0] != "name: ork" || !strings.HasPrefix(lines[1], "description: ") || len(lines[1]) < len("description: x") {
		t.Errorf("front matter is not name: ork and a one-line description: %q", front)
	}
	if strings.TrimPrefix(body, "\n") != aiGuide {
		t.Errorf("the skill body is not the guide")
	}
}

func TestAITickPrintsGuide(t *testing.T) {
	want := ""
	for _, json := range []bool{false, true} {
		t.Run(fmt.Sprint(json), func(t *testing.T) {
			args := []string{"ai", "tick"}
			if json {
				args = append(args, "--json")
			}
			code, stdout, stderr := run(t, aiApp(t, t.TempDir()), args...)
			if code != ExitOK || stderr != "" {
				t.Fatalf("tick: exit %d, stderr %q", code, stderr)
			}
			if json {
				var text struct{ Text string }
				mustJSON(t, stdout, &text)
				stdout = text.Text
			}
			if want == "" {
				want = readFile(t, "ai_tick.md")
			}
			if stdout == "" || stdout != want {
				t.Errorf("tick output differs from ai_tick.md: %q", stdout)
			}
		})
	}
}

func TestAIHookInstallMerges(t *testing.T) {
	for _, initial := range []string{"", `{"permissions":{"allow":["Bash(go test*)"]},"enabledPlugins":{"local":true},"hooks":{"Stop":[],"SessionStart":[{"matcher":"startup","hooks":[{"type":"command","command":"echo hello"}]}]}}`} {
		t.Run(fmt.Sprint(initial == ""), func(t *testing.T) {
			dir := t.TempDir()
			path := filepath.Join(dir, ".claude", "settings.json")
			if initial != "" {
				if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(path, []byte(initial), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			app := aiApp(t, dir)
			code, stdout, stderr := run(t, app, "ai", "hook", "--install", "--json")
			if code != ExitOK || stderr != "" {
				t.Fatalf("install: exit %d, stderr %q", code, stderr)
			}
			var result map[string][]string
			mustJSON(t, stdout, &result)
			if !reflect.DeepEqual(result, map[string][]string{"written": {path}}) {
				t.Errorf("written result: %v", result)
			}
			want := map[string]any{}
			if initial != "" {
				mustJSON(t, initial, &want)
			}
			hooks, _ := want["hooks"].(map[string]any)
			if hooks == nil {
				hooks = map[string]any{}
				want["hooks"] = hooks
			}
			starts, _ := hooks["SessionStart"].([]any)
			var entry any
			mustJSON(t, `{"hooks":[{"type":"command","command":"ork wave tick"}]}`, &entry)
			hooks["SessionStart"] = append(starts, entry)
			pre, _ := hooks["PreToolUse"].([]any)
			var guard any
			mustJSON(t, `{"matcher":"Bash","hooks":[{"type":"command","command":"ork ai hook --guard"}]}`, &guard)
			hooks["PreToolUse"] = append(pre, guard)
			raw := readFile(t, path)
			var got map[string]any
			mustJSON(t, raw, &got)
			if !reflect.DeepEqual(got, want) {
				t.Errorf("settings: got %v, want %v", got, want)
			}
			formatted, err := json.MarshalIndent(want, "", "  ")
			if err != nil {
				t.Fatal(err)
			}
			if raw != string(formatted)+"\n" {
				t.Errorf("settings lack two-space indent and trailing newline: %q", raw)
			}
			past := time.Unix(1000000000, 0)
			if err := os.Chtimes(path, past, past); err != nil {
				t.Fatal(err)
			}
			code, stdout, stderr = run(t, app, "ai", "hook", "--install", "--json")
			if code != ExitOK || stderr != "" {
				t.Fatalf("repeat: exit %d, stderr %q", code, stderr)
			}
			// Decode into a fresh map; JSON decoding retains absent map keys.
			result = nil
			mustJSON(t, stdout, &result)
			if !reflect.DeepEqual(result, map[string][]string{"unchanged": {path}}) {
				t.Errorf("unchanged result: %v", result)
			}
			info, err := os.Stat(path)
			if err != nil {
				t.Fatal(err)
			}
			if !info.ModTime().Equal(past) || readFile(t, path) != raw {
				t.Error("matching hook was rewritten")
			}
		})
	}
}

// S1355 (adj 1369): a different ork hook on either event is refused without
// --force, and --force replaces it and keeps every other setting.
func TestAIHookRefusesOtherOrkHook(t *testing.T) {
	for _, tc := range []struct{ name, initial, foreign, want string }{
		{
			name:    "SessionStart",
			initial: `{"permissions":{"allow":[]},"hooks":{"SessionStart":[{"hooks":[{"type":"command","command":"echo keep"}]},{"hooks":[{"type":"command","command":"ork old tick"}]}]}}`,
			foreign: "ork old tick",
			want:    `{"permissions":{"allow":[]},"hooks":{"SessionStart":[{"hooks":[{"type":"command","command":"echo keep"}]},{"hooks":[{"type":"command","command":"ork wave tick"}]}],"PreToolUse":[{"matcher":"Bash","hooks":[{"type":"command","command":"ork ai hook --guard"}]}]}}`,
		},
		{
			name:    "PreToolUse",
			initial: `{"permissions":{"allow":[]},"hooks":{"PreToolUse":[{"matcher":"Bash","hooks":[{"type":"command","command":"ork old guard"}]}]}}`,
			foreign: "ork old guard",
			want:    `{"permissions":{"allow":[]},"hooks":{"PreToolUse":[{"matcher":"Bash","hooks":[{"type":"command","command":"ork ai hook --guard"}]}],"SessionStart":[{"hooks":[{"type":"command","command":"ork wave tick"}]}]}}`,
		},
		{
			name:    "PreToolUse under another matcher",
			initial: `{"permissions":{"allow":[]},"hooks":{"PreToolUse":[{"matcher":"Edit","hooks":[{"type":"command","command":"ork old guard"}]}]}}`,
			foreign: "ork old guard",
			want:    `{"permissions":{"allow":[]},"hooks":{"PreToolUse":[{"matcher":"Bash","hooks":[{"type":"command","command":"ork ai hook --guard"}]}],"SessionStart":[{"hooks":[{"type":"command","command":"ork wave tick"}]}]}}`,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			path := filepath.Join(dir, ".claude", "settings.json")
			if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(path, []byte(tc.initial), 0o644); err != nil {
				t.Fatal(err)
			}
			app := aiApp(t, dir)
			code, stdout, _ := run(t, app, "ai", "hook", "--install", "--json")
			if code != ExitFailure {
				t.Fatalf("refusal exit %d, want 1: %s", code, stdout)
			}
			var failure struct {
				Error struct{ Code, Message string }
			}
			mustJSON(t, stdout, &failure)
			if failure.Error.Code != "file_exists" || !strings.Contains(failure.Error.Message, tc.foreign) {
				t.Errorf("refusal: %+v", failure)
			}
			if readFile(t, path) != tc.initial {
				t.Error("refusal wrote settings")
			}
			code, stdout, stderr := run(t, app, "ai", "hook", "--install", "--force")
			if code != ExitOK || stderr != "" || stdout != path+"\n" {
				t.Fatalf("force: exit %d, stdout %q, stderr %q", code, stdout, stderr)
			}
			var got, want any
			mustJSON(t, readFile(t, path), &got)
			mustJSON(t, tc.want, &want)
			if !reflect.DeepEqual(got, want) {
				t.Errorf("force changed other settings: got %v, want %v", got, want)
			}
		})
	}
}

func TestAIHookInvalidJSON(t *testing.T) {
	for _, initial := range []string{"{", "null", "[]", `{"hooks":[]}`, `{"hooks":{"SessionStart":{}}}`} {
		t.Run(initial, func(t *testing.T) {
			dir := t.TempDir()
			path := filepath.Join(dir, ".claude", "settings.json")
			if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(path, []byte(initial), 0o644); err != nil {
				t.Fatal(err)
			}
			code, _, _ := run(t, aiApp(t, dir), "ai", "hook", "--install", "--force")
			if code != ExitFailure {
				t.Errorf("invalid settings: exit %d, want 1", code)
			}
			if readFile(t, path) != initial {
				t.Error("invalid settings rewritten")
			}
		})
	}
}

// S1355 (adj 1369): ork ai hook --guard is the PreToolUse guard. It denies a Bash
// ork run P ID --yes with no --answer and no --questions while the questions
// call exits 3.
func TestAIHookGuardDeniesBlindConfirm(t *testing.T) {
	app := &App{
		Input: strings.NewReader(`{"tool_name":"Bash","tool_input":{"command":"ork run p S1 --yes"}}`),
		Call: func(_ context.Context, _ string, _, result any) error {
			return json.Unmarshal([]byte(`{"items":[{"item":"S1","ready":false,"questions":[{"text":"Question?"}]}]}`), result)
		},
	}
	code, stdout, stderr := run(t, app, "ai", "hook", "--guard")
	if code != ExitOK || stderr != "" {
		t.Fatalf("guard: exit %d, stderr %q", code, stderr)
	}
	var got struct {
		Hook struct {
			Event    string `json:"hookEventName"`
			Decision string `json:"permissionDecision"`
			Reason   string `json:"permissionDecisionReason"`
		} `json:"hookSpecificOutput"`
	}
	mustJSON(t, stdout, &got)
	if got.Hook.Event != "PreToolUse" || got.Hook.Decision != "deny" || !strings.Contains(got.Hook.Reason, "ork run p S1 --questions") {
		t.Errorf("deny: %+v", got)
	}
}

// The guard blocks only the blind confirm. Every other input prints nothing and
// exits 0, and a failed questions call is not a block either. A nil check means
// the guard must not call the daemon.
func TestAIHookGuardAllows(t *testing.T) {
	for _, tc := range []struct{ name, input, check string }{
		{"yes with answer", `{"tool_name":"Bash","tool_input":{"command":"ork run p S1 --yes --answer k=1"}}`, ""},
		{"questions exit 0", `{"tool_name":"Bash","tool_input":{"command":"ork run p S1 --yes"}}`, `{"items":[{"item":"S1","ready":true}]}`},
		{"questions call fails", `{"tool_name":"Bash","tool_input":{"command":"ork run p S1 --yes"}}`, "not json"},
		{"no yes", `{"tool_name":"Bash","tool_input":{"command":"ork run p S1"}}`, ""},
		{"not an ork run", `{"tool_name":"Bash","tool_input":{"command":"ork wave tick p"}}`, ""},
		{"non-Bash tool", `{"tool_name":"Edit","tool_input":{"command":"ork run p S1 --yes"}}`, ""},
		{"malformed stdin", `{`, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			app := &App{
				Input: strings.NewReader(tc.input),
				Call: func(_ context.Context, method string, _, result any) error {
					if tc.check == "" {
						t.Errorf("the guard called the daemon with %s", method)
						return nil
					}
					return json.Unmarshal([]byte(tc.check), result)
				},
			}
			code, stdout, stderr := run(t, app, "ai", "hook", "--guard")
			if code != ExitOK || stdout != "" || stderr != "" {
				t.Errorf("exit %d, stdout %q, stderr %q; want exit 0 and no output", code, stdout, stderr)
			}
		})
	}
}

// S1355 (adj 1369): --install and --guard are exclusive, and the usage line lists
// --guard.
func TestAIHookUsage(t *testing.T) {
	for _, args := range [][]string{{"ai", "hook"}, {"ai", "hook", "--force"}, {"ai", "hook", "--install", "project"}, {"ai", "hook", "--guard", "--install"}} {
		code, _, stderr := run(t, aiApp(t, t.TempDir()), args...)
		if code != ExitUsage {
			t.Errorf("%v: exit %d, want usage", args, code)
		}
		if !strings.Contains(stderr, "ork ai hook --guard") {
			t.Errorf("%v: the usage line does not list --guard: %q", args, stderr)
		}
	}
}

func TestAIHookListedInUsage(t *testing.T) {
	t.Run("error", func(t *testing.T) {
		_, _, stderr := run(t, aiApp(t, t.TempDir()), "ai", "hook")
		if !strings.Contains(stderr, "ork ai hook --install [--force] [--json]") {
			t.Error("usage error omits hook command")
		}
	})
}

func TestAISkillInstallWritesTickSkill(t *testing.T) {
	for _, mode := range []string{"install", "unchanged", "keep", "force"} {
		t.Run(mode, func(t *testing.T) {
			dir := t.TempDir()
			app := aiApp(t, dir)
			if mode != "install" {
				if code, _, stderr := run(t, app, "ai", "skill", "--install"); code != 0 {
					t.Fatalf("setup: exit %d: %s", code, stderr)
				}
			}
			changed := filepath.Join(dir, ".agents", "skills", "ork-tick", "SKILL.md")
			if mode == "keep" || mode == "force" {
				if err := os.MkdirAll(filepath.Dir(changed), 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(changed, []byte("custom tick\n"), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			args := []string{"ai", "skill", "--install"}
			if mode == "force" {
				args = append(args, "--force")
			}
			code, stdout, stderr := run(t, app, args...)
			if mode == "keep" {
				if code != ExitFailure || !strings.Contains(stderr, changed) {
					t.Errorf("keep: exit %d, stderr %q", code, stderr)
				}
				if got := readFile(t, changed); got != "custom tick\n" {
					t.Errorf("custom tick replaced: %q", got)
				}
				return
			}
			if code != ExitOK || stderr != "" {
				t.Errorf("%s: exit %d, stderr %q", mode, code, stderr)
			}
			var wantLines []string
			for _, d := range skillDirs {
				for _, name := range []string{"ork", "ork-tick"} {
					path := filepath.Join(dir, d, "skills", name, "SKILL.md")
					line := path
					if mode == "unchanged" || mode == "force" && path != changed {
						line += " (unchanged)"
					}
					wantLines = append(wantLines, line)
					got := readFile(t, path)
					if name == "ork-tick" {
						front, body, ok := strings.Cut(strings.TrimPrefix(got, "---\n"), "\n---\n\n")
						if !strings.HasPrefix(got, "---\n") || !ok || !regexp.MustCompile(`^name: ork-tick\ndescription: [^\n]+$`).MatchString(front) {
							t.Errorf("invalid tick front matter: %q", front)
						}
						if body != readFile(t, "ai_tick.md") {
							t.Errorf("tick skill body differs from guide: %q", body)
						}
					}
				}
			}
			if stdout != strings.Join(wantLines, "\n")+"\n" {
				t.Errorf("%s output = %q, want six skill paths %v", mode, stdout, wantLines)
			}
		})
	}
}

func TestAISkillOutputWritesOneFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "deep", "er", "SKILL.md")
	app := aiApp(t, dir)
	_, printed, _ := run(t, app, "ai", "skill")
	code, stdout, stderr := run(t, app, "ai", "skill", "--output", path)
	if code != 0 || stderr != "" {
		t.Fatalf("exit %d, stderr %q", code, stderr)
	}
	if got := readFile(t, path); got != printed {
		t.Errorf("the file differs from the printed skill")
	}
	if !strings.Contains(stdout, path) {
		t.Errorf("stdout does not list %s: %q", path, stdout)
	}
	if strings.Contains(stdout, "name: ork") {
		t.Errorf("stdout printed the skill as well as writing it: %q", stdout)
	}
}

var skillDirs = []string{".claude", ".agents", ".grok"}

func TestAISkillInstallWritesThreeDirs(t *testing.T) {
	dir := t.TempDir()
	app := aiApp(t, dir)
	_, printed, _ := run(t, app, "ai", "skill")
	code, stdout, stderr := run(t, app, "ai", "skill", "--install")
	if code != 0 || stderr != "" {
		t.Fatalf("exit %d, stderr %q", code, stderr)
	}
	for _, d := range skillDirs {
		path := filepath.Join(dir, d, "skills", "ork", "SKILL.md")
		if got := readFile(t, path); got != printed {
			t.Errorf("%s differs from the printed skill", path)
		}
		if !strings.Contains(stdout, path) {
			t.Errorf("stdout does not list %s:\n%s", path, stdout)
		}
	}
}

func TestAISkillInstallRefusesDifferentText(t *testing.T) {
	dir := t.TempDir()
	app := aiApp(t, dir)
	_, printed, _ := run(t, app, "ai", "skill")
	agents := filepath.Join(dir, ".agents", "skills", "ork", "SKILL.md")
	if err := os.MkdirAll(filepath.Dir(agents), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(agents, []byte("my own skill\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	code, _, stderr := run(t, app, "ai", "skill", "--install")
	if code != 1 || !strings.Contains(stderr, agents) {
		t.Fatalf("exit %d, stderr %q; want exit 1 naming %s", code, stderr, agents)
	}
	if got := readFile(t, agents); got != "my own skill\n" {
		t.Errorf("the different text was replaced: %q", got)
	}
	// A refusal writes nothing: the other two destinations stay absent.
	for _, d := range []string{".claude", ".grok"} {
		if _, err := os.Stat(filepath.Join(dir, d)); err == nil {
			t.Errorf("%s was written although another destination was refused", d)
		}
	}

	code, _, stderr = run(t, app, "ai", "skill", "--install", "--force")
	if code != 0 {
		t.Fatalf("--force: exit %d, stderr %q", code, stderr)
	}
	if got := readFile(t, agents); got != printed {
		t.Errorf("--force did not replace the text")
	}

	// Identical text is left alone: its modification time stays.
	old := filepath.Join(dir, ".claude", "skills", "ork", "SKILL.md")
	before, err := os.Stat(old)
	if err != nil {
		t.Fatal(err)
	}
	past := before.ModTime().Add(-3600 * 1e9)
	if err := os.Chtimes(old, past, past); err != nil {
		t.Fatal(err)
	}
	code, _, stderr = run(t, app, "ai", "skill", "--install")
	if code != 0 {
		t.Fatalf("identical text: exit %d, stderr %q", code, stderr)
	}
	after, err := os.Stat(old)
	if err != nil {
		t.Fatal(err)
	}
	if !after.ModTime().Equal(past) {
		t.Errorf("identical text was rewritten")
	}
}

func TestAIJSON(t *testing.T) {
	dir := t.TempDir()
	app := aiApp(t, dir)
	_, stdout, _ := run(t, app, "ai", "instructions", "--json")
	var text struct{ Text string }
	mustJSON(t, stdout, &text)
	if text.Text != aiGuide {
		t.Errorf("--json text is not the guide: %.80q", text.Text)
	}

	path := filepath.Join(dir, "out", "SKILL.md")
	code, stdout, stderr := run(t, app, "ai", "skill", "--output", path, "--json")
	if code != 0 {
		t.Fatalf("exit %d, stderr %q", code, stderr)
	}
	var written struct{ Written []string }
	mustJSON(t, stdout, &written)
	if !slices.Equal(written.Written, []string{path}) {
		t.Errorf("written = %v, want [%s]", written.Written, path)
	}

	_, stdout, _ = run(t, app, "ai", "skill", "--json")
	mustJSON(t, stdout, &text)
	if !strings.HasPrefix(text.Text, "---\nname: ork\n") {
		t.Errorf("ai skill --json text is not the skill: %.80q", text.Text)
	}

	// A refusal is a --json error object, as for every command.
	_, stdout, _ = run(t, app, "ai", "bogus", "--json")
	var e struct{ Error struct{ Code string } }
	mustJSON(t, stdout, &e)
	if e.Error.Code != codeUsage {
		t.Errorf("error code %q, want %q", e.Error.Code, codeUsage)
	}
}

func TestAIUnknownSubcommandIsUsageError(t *testing.T) {
	for _, args := range [][]string{
		{"ai"},
		{"ai", "bogus"},
		{"ai", "instructions", "extra"},
		{"ai", "feedback", "extra"},
		{"ai", "skill", "extra"},
		{"ai", "skill", "--output", "a", "--install"},
		{"ai", "skill", "--force"},
	} {
		code, stdout, stderr := run(t, aiApp(t, t.TempDir()), args...)
		if code != ExitUsage || stdout != "" {
			t.Errorf("%v: exit %d, stdout %q; want exit 2 and no stdout", args, code, stdout)
		}
		for _, want := range []string{"ork ai instructions", "ork ai feedback", "ork ai skill"} {
			if !strings.Contains(stderr, want) {
				t.Errorf("%v: the usage line does not list %q: %q", args, want, stderr)
			}
		}
	}
}

func TestAIHelpPrintsItsBlocks(t *testing.T) {
	for _, args := range [][]string{{"ai", "--help"}, {"ai", "instructions", "-h"}, {"ai", "feedback", "-h"}, {"ai", "skill", "--help"}} {
		code, stdout, stderr := run(t, helpApp(t), args...)
		if code != 0 || stderr != "" || !strings.Contains(stdout, "  ork ai ") {
			t.Errorf("%v: exit %d, stdout %q, stderr %q", args, code, stdout, stderr)
		}
	}
}

// guideCommandLines are the guide lines that start with "ork ", after a leading
// dash and indent.
func guideCommandLines(texts ...string) []string {
	var lines []string
	for _, line := range strings.Split(aiGuide+strings.Join(texts, "\n"), "\n") {
		line = strings.TrimLeft(line, " \t-")
		if strings.HasPrefix(line, "ork ") {
			lines = append(lines, line)
		}
	}
	return lines
}

var (
	leadingWords = regexp.MustCompile(`^ork((?: [a-z][a-z-]*)+)`)
	optionWord   = regexp.MustCompile(`--[a-z][a-z-]*`)
)

func TestAIGuideNamesTheWakeFlag(t *testing.T) {
	n := 0
	for _, line := range guideCommandLines() {
		if strings.Contains(line, "ork wait") && strings.Contains(line, "--wake") {
			n++
		}
	}
	if n != 1 {
		t.Fatalf("the driving guide names %d ork wait commands that include --wake", n)
	}
}

func TestAIGuideCommandsAreInUsage(t *testing.T) {
	table := commandWords(t)
	lines := guideCommandLines(readFile(t, "ai_tick.md"))
	if len(lines) < 10 {
		t.Fatalf("the guide has only %d command lines", len(lines))
	}
	for _, line := range lines {
		m := leadingWords.FindStringSubmatch(line)
		if m == nil {
			t.Errorf("no command word in %q", line)
			continue
		}
		words := strings.Fields(m[1])
		// The longest run of words that is a command of the usage text.
		for len(words) > 0 && !slices.ContainsFunc(table, func(w []string) bool { return slices.Equal(w, words) }) {
			words = words[:len(words)-1]
		}
		if len(words) == 0 {
			t.Errorf("the usage text has no command %q: %q", strings.TrimSpace(m[1]), line)
		}
		for _, opt := range optionWord.FindAllString(line, -1) {
			if !regexp.MustCompile(`(^|[^a-z-])` + regexp.QuoteMeta(opt) + `($|[^a-z-])`).MatchString(usageText) {
				t.Errorf("the usage text has no option %s: %q", opt, line)
			}
		}
	}
}

// ownerSection is the guide's section about the owner's own steps.
func ownerSection(t *testing.T) string {
	t.Helper()
	var out []string
	in := false
	for _, line := range strings.Split(aiGuide, "\n") {
		switch {
		case strings.HasPrefix(line, "## "):
			in = strings.Contains(strings.ToLower(line), "owner-only")
		case in:
			out = append(out, line)
		}
	}
	if len(out) == 0 {
		t.Fatal("the guide has no Owner-only section")
	}
	return strings.ToLower(strings.Join(strings.Fields(strings.Join(out, " ")), " "))
}

func TestAIGuideNamesOwnerOnlySteps(t *testing.T) {
	section := ownerSection(t)
	for _, want := range []string{
		"ork approve",
		"adj answers",
		"scope or design questions",
		"from an interactive question only",
	} {
		if !strings.Contains(section, want) {
			t.Errorf("the owner-only section lacks %q:\n%s", want, section)
		}
	}
}

func TestUsageListsAI(t *testing.T) {
	for _, want := range []string{"  ork ai instructions", "  ork ai tick", "  ork ai feedback", "  ork ai skill "} {
		if !strings.Contains(usageText, want) {
			t.Errorf("the usage text lacks %q", want)
		}
	}
	if !slices.Contains(groupCommands, "ai") {
		t.Errorf("ai is not a group command, so ork ai --help prints nothing")
	}
	// TestLaunchUsageFitsEightyColumns reads the same text for the new lines'
	// width.
}

func TestAIGuideIsPlainASCII(t *testing.T) {
	for i, line := range strings.Split(aiGuide, "\n") {
		if strings.ContainsFunc(line, func(r rune) bool { return r > 126 }) {
			t.Errorf("line %d is not ASCII: %q", i+1, line)
		}
	}
	if n := strings.Count(aiGuide, "\n"); n > 100 {
		t.Errorf("the guide has %d lines, want about 100 at most", n)
	}
}

// S722 (*proposed*; adj 767, 768): ork ai feedback prints the one tool feedback
// entry that ork, slicer and adj share, with no daemon.

// feedbackSection is the lines of the "## NAME" section of aiFeedback, up to the
// next heading.
func feedbackSection(t *testing.T, name string) []string {
	t.Helper()
	var out []string
	in, found := false, false
	for _, line := range strings.Split(aiFeedback, "\n") {
		switch {
		case strings.HasPrefix(line, "## "):
			in = line == "## "+name
			found = found || in
		case in:
			out = append(out, line)
		}
	}
	if !found {
		t.Fatalf("the feedback text has no %q section", name)
	}
	return out
}

// feedbackListNames are the names that start the "- NAME: ..." list lines.
func feedbackListNames(lines []string) []string {
	var names []string
	for _, line := range lines {
		if rest, ok := strings.CutPrefix(line, "- "); ok {
			name, _, _ := strings.Cut(rest, ":")
			names = append(names, name)
		}
	}
	return names
}

func TestAIFeedbackPrintsDefinitionWithoutDaemon(t *testing.T) {
	code, stdout, stderr := run(t, aiApp(t, t.TempDir()), "ai", "feedback")
	if code != 0 || stderr != "" {
		t.Fatalf("exit %d, stderr %q; want exit 0", code, stderr)
	}
	if !strings.HasPrefix(stdout, "# ") {
		t.Errorf("the text does not start with a heading line: %.60q", stdout)
	}
	if stdout != aiFeedback {
		t.Errorf("ai feedback did not print the embedded text")
	}
}

func TestAIFeedbackJSON(t *testing.T) {
	code, stdout, stderr := run(t, aiApp(t, t.TempDir()), "ai", "feedback", "--json")
	if code != 0 || stderr != "" {
		t.Fatalf("exit %d, stderr %q; want exit 0", code, stderr)
	}
	var text struct{ Text string }
	mustJSON(t, stdout, &text)
	if text.Text == "" || text.Text != aiFeedback {
		t.Errorf("--json text is not the feedback text: %.80q", text.Text)
	}
}

func TestAIFeedbackNamesFieldsAndKinds(t *testing.T) {
	wantFields := []string{"tool", "kind", "proposal", "evidence", "source", "project", "item", "run", "date", "key"}
	if got := feedbackListNames(feedbackSection(t, "Fields")); !slices.Equal(got, wantFields) {
		t.Errorf("fields = %v, want %v", got, wantFields)
	}
	wantKinds := []string{"friction", "feature", "deterministic-check"}
	if got := feedbackListNames(feedbackSection(t, "Kinds")); !slices.Equal(got, wantKinds) {
		t.Errorf("kinds = %v, want %v", got, wantKinds)
	}
	if !strings.Contains(strings.Join(feedbackSection(t, "Kinds"), " "), "slicer's old kind bug is friction") {
		t.Errorf("the kinds section does not say that bug is friction")
	}
	// The report line lists the same three kinds and no other.
	if !strings.Contains(aiFeedback, "| kind: friction|feature|deterministic-check |") {
		t.Errorf("the report line does not list exactly the three kinds")
	}
}

func TestAIFeedbackKeyRuleMatchesEngine(t *testing.T) {
	section := strings.Join(feedbackSection(t, "Key"), "\n")
	for _, want := range []string{"tool-feedback-SLUG-HASH", "first 8 hex digits of the sha256", "slug, the kind and the proposal"} {
		if !strings.Contains(section, want) {
			t.Errorf("the key section lacks %q:\n%s", want, section)
		}
	}
	m := regexp.MustCompile(`(?m)^Example: tool (\S+), kind (\S+), proposal "([^"]+)"\.\nKey: (\S+)$`).FindStringSubmatch(section)
	if m == nil {
		t.Fatalf("the key section has no worked example:\n%s", section)
	}
	if want := engine.ToolFeedbackKey(m[1], m[2], m[3]); m[4] != want {
		t.Errorf("the example key is %s, engine.ToolFeedbackKey gives %s", m[4], want)
	}
}

func TestAIFeedbackLineMatchesRolePrompts(t *testing.T) {
	var template string
	for _, line := range strings.Split(aiFeedback, "\n") {
		if strings.HasPrefix(line, "tool feedback: N. ROLE | ") {
			template = line
		}
	}
	if template == "" {
		t.Fatalf("the feedback text has no report line template")
	}
	prompt, err := roles.Prompt("implementer")
	if err != nil {
		t.Fatal(err)
	}
	if line := strings.Replace(template, "ROLE", "implementer", 1); !strings.Contains(prompt, line) {
		t.Errorf("the implementer prompt lacks the report line %q", line)
	}
}

func TestAIFeedbackIsPlainASCII(t *testing.T) {
	for i, line := range strings.Split(aiFeedback, "\n") {
		if strings.ContainsFunc(line, func(r rune) bool { return r > 126 }) {
			t.Errorf("line %d is not ASCII: %q", i+1, line)
		}
	}
	if n := strings.Count(aiFeedback, "\n"); n > 70 {
		t.Errorf("the feedback text has %d lines, want 70 at most", n)
	}
}

func TestAIGuideRefersToFeedback(t *testing.T) {
	if !slices.ContainsFunc(guideCommandLines(), func(l string) bool { return strings.HasPrefix(l, "ork ai feedback") }) {
		t.Errorf("the guide has no line that starts ork ai feedback")
	}
}

// S1355 (adj 1367): the tick guide names each outer-loop rule as a command or a
// phrase.
func TestAITickGuideCoversOuterLoop(t *testing.T) {
	text := readFile(t, "ai_tick.md")
	rules := []struct{ rule, phrase string }{
		{"read the questions before a reconfirm", "ork run P ID --questions"},
		{"land, then push main", "then push main"},
		{"retry on index.lock and push races", "index.lock"},
		{"a stopped run's reused worktree", "reused worktree"},
		{"spec-ahead", "spec-ahead"},
		{"local-run watching", "ork wait"},
		{"commit tracking edits promptly", "Commit tracking edits promptly"},
	}
	covered := 0
	for _, r := range rules {
		if !strings.Contains(text, r.phrase) {
			t.Errorf("the tick guide does not cover %s: no %q", r.rule, r.phrase)
			continue
		}
		covered++
	}
	t.Logf("guide covers %d rules", covered)
}
