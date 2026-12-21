// SPDX-License-Identifier: GPL-3.0-or-later

package cli

import (
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/squalor-xyz/ork/internal/ipc"
)

// aiGuide is the agent guide that ork ai instructions prints and ork ai skill
// builds its SKILL.md from (S233, *proposed*). It is plain text; the skill's
// front matter is added here. TestAIGuideCommandsAreInUsage keeps its command
// lines to the commands and options of the usage text.
//
//go:embed ai_instructions.md
var aiGuide string

// aiFeedback is the shared tool feedback entry that ork ai feedback prints
// (S722, *proposed*; adj 767, 768). It is the one definition for ork, slicer and
// adj. TestAIFeedbackKeyRuleMatchesEngine and TestAIFeedbackLineMatchesRolePrompts
// keep it to the key rule and the role prompts.
//
//go:embed ai_feedback.md
var aiFeedback string

// aiTick is the orchestrator tick guide (S1759, *proposed*).
//
//go:embed ai_tick.md
var aiTick string

const aiTickSkillFront = "---\n" +
	"name: ork-tick\n" +
	"description: Act on ork wave tick output to drive an orchestrator tick.\n" +
	"---\n\n"

// aiSkillFront is the YAML front matter of the skill, ahead of the guide.
const aiSkillFront = "---\n" +
	"name: ork\n" +
	"description: Drive ork from the command line. Use it to launch and steer slice runs, " +
	"answer run questions, and know which steps are the owner's alone.\n" +
	"---\n\n"

// aiUsage names the subcommands in every usage error.
const aiUsage = "usage: ork ai instructions | ork ai tick | ork ai feedback | ork ai skill [--output PATH | --install] [--force] | ork ai hook --install [--force] [--json] | ork ai hook --guard"

// aiSkillDirs are the folders, under the current directory, that --install
// writes ork/SKILL.md and ork-tick/SKILL.md into: Claude Code, Codex and Grok.
var aiSkillDirs = []string{".claude", ".agents", ".grok"}

// codeFileExists is the --json error code of a skill file that holds other text.
const codeFileExists = "file_exists"

// aiSkill is the SKILL.md text: the front matter, then the guide.
func aiSkill() string { return aiSkillFront + aiGuide }

// ai is `ork ai instructions`, `ork ai feedback` (S722, *proposed*) and `ork ai
// skill [--output PATH | --install] [--force]` (S233, *proposed*). None needs
// the daemon, except ork ai hook --guard (S1355), which asks it for the spec
// questions and allows the command when that call fails.
func (a *App) ai(ctx context.Context, o *output, args []string) int {
	if len(args) == 0 || strings.HasPrefix(args[0], "-") {
		return o.usage("ai needs a subcommand; %s", aiUsage)
	}
	sub, rest := args[0], args[1:]
	flags := flag.NewFlagSet("ai "+sub, flag.ContinueOnError)
	flags.BoolVar(&o.json, "json", o.json, "print JSON")
	switch sub {
	case "hook":
		install := flags.Bool("install", false, "install the Claude Code hooks")
		guard := flags.Bool("guard", false, "run the PreToolUse guard that denies a blind run confirm")
		force := flags.Bool("force", false, "replace a different ork hook")
		pos, err := parse(flags, rest)
		if err != nil {
			return o.usage("ai hook: %v", err)
		}
		if *install == *guard || len(pos) != 0 {
			return o.usage("ai hook takes --install or --guard, not both, and no arguments; %s", aiUsage)
		}
		if *guard {
			return a.guardHook(ctx, o)
		}
		wd, err := a.getwd()
		if err != nil {
			return o.fail(ExitFailure, ipc.CodeInternal, err.Error())
		}
		return o.writeHook(filepath.Join(wd, ".claude", "settings.json"), *force)
	case "tick":
		pos, err := parse(flags, rest)
		if err != nil {
			return o.usage("ai tick: %v", err)
		}
		if len(pos) > 0 {
			return o.usage("ai tick takes no arguments, got %q; %s", pos[0], aiUsage)
		}
		return o.printText(aiTick)
	case "instructions":
		pos, err := parse(flags, rest)
		if err != nil {
			return o.usage("ai instructions: %v", err)
		}
		if len(pos) > 0 {
			return o.usage("ai instructions takes no arguments, got %q; %s", pos[0], aiUsage)
		}
		return o.printText(aiGuide)
	case "feedback":
		pos, err := parse(flags, rest)
		if err != nil {
			return o.usage("ai feedback: %v", err)
		}
		if len(pos) > 0 {
			return o.usage("ai feedback takes no arguments, got %q; %s", pos[0], aiUsage)
		}
		return o.printText(aiFeedback)
	case "skill":
		output := flags.String("output", "", "write the skill to this file")
		install := flags.Bool("install", false, "write the skill under .claude, .agents and .grok")
		force := flags.Bool("force", false, "replace a file that holds other text")
		pos, err := parse(flags, rest)
		if err != nil {
			return o.usage("ai skill: %v", err)
		}
		if len(pos) > 0 {
			return o.usage("ai skill takes no arguments, got %q; %s", pos[0], aiUsage)
		}
		outputGiven := false
		flags.Visit(func(f *flag.Flag) { outputGiven = outputGiven || f.Name == "output" })
		switch {
		case outputGiven && *output == "":
			return o.usage("ai skill --output needs a path; %s", aiUsage)
		case outputGiven && *install:
			return o.usage("ai skill: --output and --install cannot be used together; %s", aiUsage)
		case *force && !outputGiven && !*install:
			return o.usage("ai skill: --force needs --output or --install; %s", aiUsage)
		case outputGiven:
			return o.writeSkill([]skillFile{{*output, aiSkill()}}, *force)
		case *install:
			wd, err := a.getwd()
			if err != nil {
				return o.fail(ExitFailure, ipc.CodeInternal, err.Error())
			}
			var files []skillFile
			for _, d := range aiSkillDirs {
				files = append(files,
					skillFile{filepath.Join(wd, d, "skills", "ork", "SKILL.md"), aiSkill()},
					skillFile{filepath.Join(wd, d, "skills", "ork-tick", "SKILL.md"), aiTickSkillFront + aiTick})
			}
			return o.writeSkill(files, *force)
		}
		return o.printText(aiSkill())
	}
	return o.usage("unknown ai subcommand %q; %s", sub, aiUsage)
}

// aiHook is one Claude Code hook that ork ai hook --install writes.
type aiHook struct{ event, matcher, command string }

// aiHooks are the hooks ork ai hook --install writes: the tick report at session
// start (S1760), and the guard before each Bash call (S1355, adj 1369).
var aiHooks = []aiHook{
	{event: "SessionStart", command: "ork wave tick"},
	{event: "PreToolUse", matcher: "Bash", command: "ork ai hook --guard"},
}

// writeHook merges the ork hooks into Claude Code settings without a daemon.
func (o *output) writeHook(path string, force bool) int {
	settings := map[string]any{}
	old, err := os.ReadFile(path)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return o.fail(ExitFailure, ipc.CodeInternal, err.Error())
	}
	invalid := func() int {
		return o.fail(ExitFailure, ipc.CodeInternal, path+": invalid JSON settings or hook structure")
	}
	if err == nil {
		if !json.Valid(old) {
			return invalid()
		}
		decoder := json.NewDecoder(strings.NewReader(string(old)))
		decoder.UseNumber()
		if decoder.Decode(&settings) != nil || settings == nil {
			return invalid()
		}
	}
	hooks, ok := settings["hooks"].(map[string]any)
	if !ok {
		if _, exists := settings["hooks"]; exists {
			return invalid()
		}
		hooks = map[string]any{}
		settings["hooks"] = hooks
	}
	var changed bool
	for _, h := range aiHooks {
		added, other, valid := mergeHook(hooks, h, force)
		if !valid {
			return invalid()
		}
		if other != "" {
			return o.fail(ExitFailure, codeFileExists,
				fmt.Sprintf("%s holds a different ork hook %q; --force replaces it", path, other))
		}
		changed = changed || added
	}
	if !changed {
		if o.json {
			return o.printJSON(map[string][]string{"unchanged": {path}})
		}
		fmt.Fprintf(o.stdout, "%s (unchanged)\n", path)
		return ExitOK
	}
	data, err := json.MarshalIndent(settings, "", "  ")
	if err != nil {
		return o.fail(ExitFailure, ipc.CodeInternal, err.Error())
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return o.fail(ExitFailure, ipc.CodeInternal, err.Error())
	}
	if err := os.WriteFile(path, append(data, '\n'), 0o644); err != nil {
		return o.fail(ExitFailure, ipc.CodeInternal, err.Error())
	}
	if o.json {
		return o.printJSON(map[string][]string{"written": {path}})
	}
	fmt.Fprintln(o.stdout, path)
	return ExitOK
}

// mergeHook adds h to the entries of its event in hooks. It reports whether the
// entries changed. other is the text of a different ork hook it refused, which
// is set only when force is false. valid is false when the entries do not have
// the shape of Claude Code settings. A matching hook is left alone. A different
// ork hook needs force, and then replaceForeign moves it. h is added in its own
// entry when no entry with h's matcher already runs it.
func mergeHook(hooks map[string]any, h aiHook, force bool) (changed bool, other string, valid bool) {
	starts, ok := hooks[h.event].([]any)
	if !ok {
		if _, exists := hooks[h.event]; exists {
			return false, "", false
		}
	}
	var matching, fitForeign bool
	var foreign int
	for _, value := range starts {
		entry, ok := value.(map[string]any)
		if !ok {
			return false, "", false
		}
		commands, ok := entry["hooks"].([]any)
		if !ok {
			return false, "", false
		}
		for _, value := range commands {
			hook, ok := value.(map[string]any)
			if !ok {
				return false, "", false
			}
			text, _ := hook["command"].(string)
			if hook["type"] != "command" || !strings.HasPrefix(text, "ork ") {
				continue
			}
			fits := entryFits(entry, h.matcher)
			if text == h.command {
				matching = matching || fits
				continue
			}
			if !force {
				return false, text, true
			}
			foreign++
			fitForeign = fitForeign || fits
		}
	}
	if matching && foreign == 0 {
		return false, "", true
	}
	if foreign > 0 {
		starts = replaceForeign(starts, h)
	}
	if !matching && !fitForeign {
		entry := map[string]any{"hooks": []any{map[string]any{"type": "command", "command": h.command}}}
		if h.matcher != "" {
			entry["matcher"] = h.matcher
		}
		starts = append(starts, entry)
	}
	hooks[h.event] = starts
	return true, "", true
}

// entryFits reports whether an entry has the matcher that h needs. A hook with
// no matcher (SessionStart) fits every entry.
func entryFits(entry map[string]any, matcher string) bool {
	return matcher == "" || entry["matcher"] == matcher
}

// replaceForeign gives each different ork hook that sits in an entry with h's
// matcher the command of h. It removes a different ork hook from an entry with
// another matcher, and drops an entry that this leaves with no hooks. The
// entries that keep their hooks keep their matchers. mergeHook has validated
// the shape of starts already.
func replaceForeign(starts []any, h aiHook) []any {
	var kept []any
	for _, value := range starts {
		entry := value.(map[string]any)
		fits := entryFits(entry, h.matcher)
		var keep []any
		removed := false
		for _, value := range entry["hooks"].([]any) {
			hook := value.(map[string]any)
			text, _ := hook["command"].(string)
			if hook["type"] == "command" && strings.HasPrefix(text, "ork ") && text != h.command {
				if !fits {
					removed = true
					continue
				}
				hook["command"] = h.command
			}
			keep = append(keep, hook)
		}
		switch {
		case !removed:
			kept = append(kept, entry)
		case len(keep) > 0:
			entry["hooks"] = keep
			kept = append(kept, entry)
		}
	}
	return kept
}

// guardHook is the PreToolUse guard that ork ai hook --install adds for Bash
// (S1355, adj 1369). It reads the Claude Code payload from stdin. It denies a
// Bash `ork run P ID --yes` with no --answer and no --questions when that run's
// --questions call exits 3, which means spec questions remain open. Every other
// input prints nothing and exits 0, and a failure of the guard itself never
// blocks.
func (a *App) guardHook(ctx context.Context, o *output) int {
	input := a.Input
	if input == nil {
		input = os.Stdin
	}
	var payload struct {
		ToolName  string `json:"tool_name"`
		ToolInput struct {
			Command string `json:"command"`
		} `json:"tool_input"`
	}
	if json.NewDecoder(input).Decode(&payload) != nil || payload.ToolName != "Bash" {
		return ExitOK
	}
	project, item, blind := blindConfirm(payload.ToolInput.Command)
	if !blind {
		return ExitOK
	}
	if a.Run(ctx, []string{"run", project, item, "--questions", "--json"}, io.Discard, io.Discard) != ExitWaitQuestion {
		return ExitOK
	}
	reason := fmt.Sprintf("ork run %[1]s %[2]s --yes would confirm a plan with open spec questions. "+
		"Read them with `ork run %[1]s %[2]s --questions`, pass --answer for each one, or ask the owner.", project, item)
	return o.printJSON(map[string]any{"hookSpecificOutput": map[string]string{
		"hookEventName":            "PreToolUse",
		"permissionDecision":       "deny",
		"permissionDecisionReason": reason,
	}})
}

// blindConfirm reports whether command is `ork run P ID` with --yes and with no
// --answer and no --questions, and returns P and ID. P and ID are the first two
// words after run, as the usage shows them.
func blindConfirm(command string) (project, item string, blind bool) {
	words := strings.Fields(command)
	if len(words) < 4 || words[0] != "ork" || words[1] != "run" || strings.HasPrefix(words[2], "-") || strings.HasPrefix(words[3], "-") {
		return "", "", false
	}
	yes := false
	for _, w := range words[4:] {
		switch {
		case w == "--yes":
			yes = true
		case w == "--questions", w == "--answer", strings.HasPrefix(w, "--answer="):
			return "", "", false
		}
	}
	return words[2], words[3], yes
}

// getwd is the directory --install writes under.
func (a *App) getwd() (string, error) {
	if a.Getwd != nil {
		return a.Getwd()
	}
	return os.Getwd()
}

// printText prints text as it is, or as {"text": ...} with --json.
func (o *output) printText(text string) int {
	if o.json {
		return o.printJSON(map[string]string{"text": text})
	}
	fmt.Fprint(o.stdout, text)
	return ExitOK
}

type skillFile struct {
	path string
	text string
}

// writeSkill writes each SKILL.md text to its path. A path that already holds
// the text is left alone, and one that holds other text is kept and refused
// unless force is set. It checks every path before it writes any, so a refusal
// writes nothing.
func (o *output) writeSkill(files []skillFile, force bool) int {
	var write, same, refused []string
	for _, file := range files {
		p := file.path
		old, err := os.ReadFile(p)
		switch {
		case err == nil && string(old) == file.text:
			same = append(same, p)
		case err == nil && !force:
			refused = append(refused, p)
		case err == nil || errors.Is(err, fs.ErrNotExist):
			write = append(write, p)
		default:
			return o.fail(ExitFailure, ipc.CodeInternal, err.Error())
		}
	}
	if len(refused) > 0 {
		return o.fail(ExitFailure, codeFileExists,
			fmt.Sprintf("%s holds different text; --force replaces it", strings.Join(refused, ", ")))
	}
	for _, file := range files {
		p := file.path
		if !slices.Contains(write, p) {
			continue
		}
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			return o.fail(ExitFailure, ipc.CodeInternal, err.Error())
		}
		if err := os.WriteFile(p, []byte(file.text), 0o644); err != nil {
			return o.fail(ExitFailure, ipc.CodeInternal, err.Error())
		}
	}
	if o.json {
		res := map[string][]string{"written": append([]string{}, write...)}
		if len(same) > 0 {
			res["unchanged"] = same
		}
		return o.printJSON(res)
	}
	for _, file := range files {
		p := file.path
		if slices.Contains(same, p) {
			fmt.Fprintf(o.stdout, "%s (unchanged)\n", p)
			continue
		}
		fmt.Fprintln(o.stdout, p)
	}
	return ExitOK
}
