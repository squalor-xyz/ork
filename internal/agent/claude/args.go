// SPDX-License-Identifier: GPL-3.0-or-later

package claude

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// promptArgMax (S1088) sends longer prompts on stdin: Linux refuses one
// argument over 128 KiB and macOS an argument list over 1 MiB. A gate brief
// from round 2 on can exceed both limits.
const promptArgMax = 64 << 10

func (s Spec) promptOnStdin() bool { return len(s.Prompt) > promptArgMax }

// localTools are the built-in tools a relay role on claude-local is sent
// (S364, adj 352, *proposed*). A write role gets six. A read-only role loses
// Edit and Write unless it holds the progress-note grant (AddDir): that grant
// is an Edit rule the approval hook applies to Edit and Write, or holds a
// write directory (S667), the UI pass's temp dir. A UI pass loads skills, so it
// keeps Skill.
func (s Spec) localTools() []string {
	tools := []string{"Read", "Grep", "Glob"}
	if !s.ReadOnly || s.AddDir != "" || s.writesTMP() || s.WriteDir != "" {
		tools = append(tools, "Edit", "Write")
	}
	tools = append(tools, "Bash")
	if s.KeepSkills {
		tools = append(tools, "Skill")
	}
	return tools
}

// cloudDisabledTools are the built-in tools a cloud Claude role is not sent
// (S382, adj 408). A UI pass keeps Skill, so its design skills
// still load. The names are the ones S360 recorded from the stream init event.
func (s Spec) cloudDisabledTools() []string {
	tools := []string{"WebFetch", "WebSearch", "Task", "Agent", "NotebookEdit"}
	if !s.KeepSkills {
		tools = append(tools, "Skill")
	}
	return tools
}

// patternEscape makes a path literal in a rule pattern (gitignore syntax).
var patternEscape = strings.NewReplacer(`\`, `\\`, "*", `\*`, "?", `\?`, "[", `\[`, "]", `\]`, "!", `\!`)

// writesTMP reports whether a read-only role holds the temp-dir write grant
// (S510): WriteTMP with a TMPDir to apply it to.
func (s Spec) writesTMP() bool { return s.WriteTMP && s.TMPDir != "" }

// writesDirOnCloud reports whether a read-only role holds a write directory on
// cloud Claude (the UI pass), where it also gets its TMPDir rules.
func (s Spec) writesDirOnCloud() bool { return s.WriteDir != "" && s.Bin != "claude-local" }

// EditRules are the Edit and Write allow rules for everything under an
// absolute directory. The leading // makes the path absolute in a rule. The
// daemon gives the same rules to the approval hook of a claude-local role.
func EditRules(dir string) []string {
	path := "//" + patternEscape.Replace(strings.TrimPrefix(filepath.ToSlash(dir), "/")) + "/**"
	return []string{"Edit(" + path + ")", "Write(" + path + ")"}
}

// Args returns the arguments after the binary. The shape follows the
// measured commands (testdata/vendors/claude/*.cmd) and `claude --help`:
//
//	-p [--resume SESSION] --output-format stream-json --verbose
//	   --include-partial-messages [--model M] [--effort E]
//	   [--system-prompt-file F --tools a,b [--disable-slash-commands]]   (claude-local only)
//	   [--disallowedTools a,b [--disable-slash-commands]]                (cloud Claude)
//	   [--add-dir TMPDIR] [--add-dir REFS]                 (REFS: read-only, adj 959)
//	   [--add-dir CITED ...]                               (read-only, adj 1029)
//	   (--allowedTools a,b --permission-prompts none |
//	    --add-dir DIR --allowedTools a,b,Edit(//DIR/**),Write(//DIR/**) --permission-prompts none)
//	   [--permission-mode manual --settings JSON]          (claude-local only)
//	   PROMPT
//
// PROMPT is omitted when longer than promptArgMax; Run sends it on stdin
// (S1088).
//
// Every role needs an allowlist. Cloud read-only roles use the fixed read-only
// list with no mode flag (adj 489); a UI pass also gets its WriteDir rules
// (adj 372; claude-local too, S667), and a reviewer (WriteTMP) gets rules for
// its TMPDIR (S510).
// claude-local uses manual mode and ork's PreToolUse hook
// with a read-only allowlist for read-only roles (adj 307, 328-331).
// A cloud Claude role gets --disallowedTools (WebFetch, WebSearch, Task,
// Agent, NotebookEdit, and Skill unless KeepSkills) and, unless KeepSkills,
// --disable-slash-commands (S382, adj 408). KeepSkills keeps the Skill tool
// and the slash commands on every Claude role. Both list flags come before
// --allowedTools, because each takes a variadic value list.
// `--include-partial-messages` gives the
// text deltas for the output tail. `--effort <level>` is listed by
// `claude --help` ("Effort level
// for the current session", claude 2.1.x). The allowlist is one comma-joined
// value, one of the two forms `--help` documents; an entry holding a comma
// is refused rather than split wrongly.
func (s Spec) Args() ([]string, error) {
	if strings.TrimSpace(s.Prompt) == "" {
		return nil, errors.New("claude: empty prompt")
	}
	if strings.HasPrefix(s.Prompt, "-") {
		return nil, errors.New("claude: prompt starts with '-' and would read as a flag")
	}
	if strings.HasPrefix(s.Resume, "-") {
		return nil, errors.New("claude: resume id starts with '-'")
	}
	args := []string{"-p"}
	if s.Resume != "" {
		args = append(args, "--resume", s.Resume)
	}
	args = append(args, "--output-format", "stream-json", "--verbose", "--include-partial-messages")
	if s.Model != "" {
		args = append(args, "--model", s.Model)
	}
	if s.Effort != "" {
		args = append(args, "--effort", s.Effort)
	}
	// A local role starts with less fixed context (S360, S364, *proposed*):
	// ork's own short system prompt replaces the default one, only the tools
	// it uses are sent, and slash commands are off. The flags come before
	// --allowedTools because --tools takes a variadic value list.
	if s.Bin == "claude-local" {
		if s.SystemPromptFile != "" {
			if !filepath.IsAbs(s.SystemPromptFile) {
				return nil, errors.New("claude: system prompt file is not absolute")
			}
			args = append(args, "--system-prompt-file", s.SystemPromptFile)
		}
		args = append(args, "--tools", strings.Join(s.localTools(), ","))
		if !s.KeepSkills {
			args = append(args, "--disable-slash-commands")
		}
		if s.AddDir != "" {
			if !filepath.IsAbs(s.AddDir) {
				return nil, errors.New("claude: progress directory is not absolute")
			}
			args = append(args, "--add-dir", s.AddDir)
		}
	} else {
		// Cloud Claude (S382, adj 408). The flag sits here, before --add-dir
		// and --allowedTools, so a flag always follows the tool list. When
		// the allowlist holds Bash(rm *), the rm deny patterns share that
		// one --disallowedTools value.
		denied := s.cloudDisabledTools()
		if slices.Contains(s.Allowlist, "Bash(rm *)") {
			denied = append(denied,
				"Bash(rm -*r*)", "Bash(rm -*R*)",
				"Bash(rm * -*r*)", "Bash(rm * -*R*)",
				"Bash(rm --recursive*)", "Bash(rm * --recursive*)",
			)
		}
		// A pinned cmp, diff or cp glob grant admits a .. word and diff's file
		// flags, so a cloud role gets deny rules for them (S1791).
		for _, bin := range []string{"cmp", "diff", "cp"} {
			if !slices.ContainsFunc(s.Allowlist, func(entry string) bool { return strings.HasPrefix(entry, "Bash("+bin+" ") }) {
				continue
			}
			denied = append(denied, "Bash("+bin+" *..*)")
			if bin == "diff" {
				denied = append(denied,
					"Bash(diff *-X*)", "Bash(diff *--exclude-from*)",
					"Bash(diff *--from-file*)", "Bash(diff *--to-file*)",
				)
			}
		}
		// A read-only cloud role with the temp-dir Python grant (adj 1268, S1130)
		// gets the same `..` refusal for its whole command, arguments included.
		if s.ReadOnly && slices.ContainsFunc(s.Allowlist, func(entry string) bool { return strings.HasPrefix(entry, "Bash(python3 -I ") }) {
			denied = append(denied, "Bash(python3 -I *..*)")
		}
		args = append(args, "--disallowedTools", strings.Join(denied, ","))
		if !s.KeepSkills {
			args = append(args, "--disable-slash-commands")
		}
	}
	// A cloud UI pass (WriteDir) also gets its process TMPDIR. A claude-local UI
	// pass does not: its approval hook holds only the write directory's rules
	// (S667), so the command line grants no more than the hook.
	if s.TMPDir != "" && (!s.ReadOnly || s.writesDirOnCloud() || s.WriteTMP) {
		if !filepath.IsAbs(s.TMPDir) || filepath.Clean(s.TMPDir) != s.TMPDir {
			return nil, errors.New("claude: TMPDIR is not an absolute clean path")
		}
		args = append(args, "--add-dir", s.TMPDir)
	}
	// The run's reference copies (S1223, adj 959) on every Claude role: an
	// --add-dir with no Edit or Write rule, so the role may only read there.
	if s.RefsDir != "" {
		if !filepath.IsAbs(s.RefsDir) || filepath.Clean(s.RefsDir) != s.RefsDir {
			return nil, errors.New("claude: refs directory is not an absolute clean path")
		}
		args = append(args, "--add-dir", s.RefsDir)
	}
	// The paths the slice cites (adj 1029), read-only like the refs dir. A
	// cited file grants its parent (adj 1030 bounds which parents may be).
	var citedDirs []string
	for _, path := range s.CitedPaths {
		if !filepath.IsAbs(path) || filepath.Clean(path) != path {
			return nil, errors.New("claude: cited path is not an absolute clean path")
		}
		if info, err := os.Stat(path); err == nil && !info.IsDir() {
			path = filepath.Dir(path)
		}
		if !slices.Contains(citedDirs, path) {
			citedDirs = append(citedDirs, path)
			args = append(args, "--add-dir", path)
		}
	}
	allow := s.Allowlist
	if s.ReadOnly && s.WriteDir != "" {
		// A UI pass on claude or claude-local (S369, S667, adj 372, 687,
		// *proposed*). On claude-local the approval hook gets the same rules
		// and decides, with its usual manual mode. On cloud, plan mode refuses
		// every write, even under an allow rule (probe, claude 2.1,
		// 2026-11-16), and accept-edits mode auto-approves shell file
		// commands in the worktree (adj 371). So it has no permission
		// mode flag: the allowlist (the caller's read-only tools plus
		// Edit and Write under the write directory) and
		// --permission-prompts none deny every other call. --add-dir
		// matches the probe and the claude-local progress note, and comes
		// before --allowedTools like there.
		if !filepath.IsAbs(s.WriteDir) || filepath.Clean(s.WriteDir) != s.WriteDir {
			return nil, errors.New("claude: write directory is not an absolute clean path")
		}
		args = append(args, "--add-dir", s.WriteDir)
		allow = append(slices.Clone(allow), EditRules(s.WriteDir)...)
		if s.TMPDir != "" && s.writesDirOnCloud() {
			allow = append(allow, EditRules(s.TMPDir)...)
		}
	} else if len(allow) == 0 {
		return nil, errors.New("claude: a role needs an allowlist")
	} else if s.ReadOnly && s.writesTMP() {
		// A reviewer may write its own process temp dir (S510,
		// roles.read-only-temp-write, *proposed*), nothing else.
		allow = append(slices.Clone(allow), EditRules(s.TMPDir)...)
	}
	for _, tool := range allow {
		if strings.TrimSpace(tool) == "" {
			return nil, errors.New("claude: empty allowlist entry")
		}
		if strings.Contains(tool, ",") {
			return nil, errors.New("claude: allowlist entry " + tool + " holds a comma")
		}
	}
	args = append(args, "--allowedTools", strings.Join(allow, ","), "--permission-prompts", "none")
	if s.Bin == "claude-local" {
		args = append(args, "--permission-mode", "manual", "--settings", HookSettings(s.HookCommand))
	} else if !s.ReadOnly && s.HookCommand != "" {
		// A cloud write role runs the same path-checking hook as a local
		// role (owner: launch.cloud-remove-paths, 2026-11-18). It keeps its
		// permission mode; only the hook is added.
		args = append(args, "--settings", HookSettings(s.HookCommand))
	}
	if s.promptOnStdin() {
		return args, nil
	}
	return append(args, s.Prompt), nil
}
