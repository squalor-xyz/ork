// SPDX-License-Identifier: GPL-3.0-or-later

package claude

import (
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"
)

const localSystemPath = "/run/tmp/local-system.md"

func TestArgsCloudRemovalDenyRules(t *testing.T) {
	for _, rule := range []string{"Bash(rm -*r*)", "Bash(rm -*R*)", "Bash(rm * -*r*)", "Bash(rm * -*R*)", "Bash(rm --recursive*)", "Bash(rm * --recursive*)"} {
		t.Run(rule, func(t *testing.T) {
			got, err := (Spec{Bin: "claude", Prompt: "implement", Allowlist: []string{"Bash(rm *)"}}).Args()
			if err != nil {
				t.Fatal(err)
			}
			i := slices.Index(got, "--disallowedTools")
			if i < 0 || i+1 >= len(got) || !slices.Contains(strings.Split(got[i+1], ","), rule) {
				t.Fatalf("cloud argv lacks deny rule %s: %q", rule, got)
			}
		})
	}
}

func TestArgsCloudCompareGrantDenyRules(t *testing.T) {
	rules := []string{
		"Bash(cmp *..*)", "Bash(diff *..*)", "Bash(cp *..*)",
		"Bash(diff *-X*)", "Bash(diff *--exclude-from*)", "Bash(diff *--from-file*)", "Bash(diff *--to-file*)",
	}
	for _, tc := range []struct {
		name  string
		allow []string
		want  bool
	}{
		{"granted", []string{"Bash(cmp /r/* /w/*)", "Bash(diff /r/* /w/*)", "Bash(cp /w/* /r/*)"}, true},
		{"not granted", []string{"Read"}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := (Spec{Bin: "claude", Prompt: "review", ReadOnly: true, Allowlist: tc.allow}).Args()
			if err != nil {
				t.Fatal(err)
			}
			i := slices.Index(got, "--disallowedTools")
			if i < 0 || i+1 >= len(got) {
				t.Fatalf("cloud argv lacks --disallowedTools: %q", got)
			}
			denied := strings.Split(got[i+1], ",")
			for _, rule := range rules {
				if slices.Contains(denied, rule) != tc.want {
					t.Errorf("deny rule %s present = %t, want %t: %q", rule, !tc.want, tc.want, got[i+1])
				}
			}
		})
	}
}

// A read-only cloud role with the temp-dir Python grant (adj 1268) gets the
// `..` deny rule for it (S1791 pattern); a role without the grant does not.
func TestArgsCloudTempPythonDenyRules(t *testing.T) {
	const rule = "Bash(python3 -I *..*)"
	for _, tc := range []struct {
		name  string
		allow []string
		want  bool
	}{
		{"granted", []string{"Read", "Bash(python3 -I /t/run/r1/*)"}, true},
		{"not granted", []string{"Read"}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := (Spec{Bin: "claude", Prompt: "review", ReadOnly: true, Allowlist: tc.allow}).Args()
			if err != nil {
				t.Fatal(err)
			}
			i := slices.Index(got, "--disallowedTools")
			if i < 0 || i+1 >= len(got) {
				t.Fatalf("cloud argv lacks --disallowedTools: %q", got)
			}
			if has := slices.Contains(strings.Split(got[i+1], ","), rule); has != tc.want {
				t.Errorf("deny rule %s present = %v, want %v: %q", rule, has, tc.want, got[i+1])
			}
		})
	}
}

func TestArgsCloudWriteRoleUsesApprovalHook(t *testing.T) {
	const hook = "'/bin/ork' hook pretool --socket '/s' --session 'tok'"
	for _, resume := range []string{"", "prior"} {
		t.Run("resume="+resume, func(t *testing.T) {
			got, err := (Spec{Bin: "claude", Prompt: "implement", Resume: resume, HookCommand: hook, Allowlist: []string{"Read", "Bash(rm *)"}}).Args()
			if err != nil {
				t.Fatal(err)
			}
			i := slices.Index(got, "--settings")
			if i < 0 || i+3 != len(got) || got[i+1] != HookSettings(hook) || got[i+2] != "implement" {
				t.Fatalf("cloud write argv lacks the bound hook settings: %q", got)
			}
			if slices.Contains(got, "--permission-mode") {
				t.Fatalf("cloud write argv gained a permission mode: %q", got)
			}
		})
	}
	// A cloud role with no hook command, and a cloud read-only role, keep no hook.
	for name, spec := range map[string]Spec{
		"no hook":   {Bin: "claude", Prompt: "p", Allowlist: []string{"Read"}},
		"read-only": {Bin: "claude", Prompt: "p", ReadOnly: true, HookCommand: hook, Allowlist: []string{"Read"}},
	} {
		t.Run(name, func(t *testing.T) {
			got, err := spec.Args()
			if err != nil {
				t.Fatal(err)
			}
			if slices.Contains(got, "--settings") {
				t.Fatalf("unexpected hook settings: %q", got)
			}
		})
	}
}

func TestCloudClaudeReadOnlyRunsOnTheAllowlist(t *testing.T) {
	got, err := (Spec{Bin: "claude", Prompt: "review", ReadOnly: true, Allowlist: []string{"Read", "Bash(go test*)"}}).Args()
	want := []string{"-p", "--output-format", "stream-json", "--verbose", "--include-partial-messages",
		"--disallowedTools", "WebFetch,WebSearch,Task,Agent,NotebookEdit,Skill", "--disable-slash-commands",
		"--allowedTools", "Read,Bash(go test*)", "--permission-prompts", "none", "review"}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("cloud read-only argv = %q, err = %v; want %q", got, err, want)
	}
}

func TestCloudClaudeReadOnlyNeedsAnAllowlist(t *testing.T) {
	if _, err := (Spec{Bin: "claude", Prompt: "review", ReadOnly: true}).Args(); err == nil {
		t.Fatal("cloud read-only role accepted an empty allowlist")
	}
}

func TestArgsLocalReadOnlyUsesAllowlist(t *testing.T) {
	for _, vendor := range []string{"claude-local", "claude"} {
		t.Run(vendor, func(t *testing.T) {
			got, err := (Spec{Bin: vendor, Prompt: "review", ReadOnly: true, SystemPromptFile: localSystemPath, Allowlist: []string{"Read", "Grep", "Glob"}}).Args()
			if err != nil {
				t.Fatal(err)
			}
			want := []string{"-p", "--output-format", "stream-json", "--verbose", "--include-partial-messages"}
			if vendor == "claude-local" {
				want = append(want, "--system-prompt-file", localSystemPath, "--tools", "Read,Grep,Glob,Bash", "--disable-slash-commands", "--allowedTools", "Read,Grep,Glob", "--permission-prompts", "none")
				want = append(want, "--permission-mode", "manual", "--settings", HookSettings(""))
			} else {
				want = append(want, "--disallowedTools", "WebFetch,WebSearch,Task,Agent,NotebookEdit,Skill", "--disable-slash-commands",
					"--allowedTools", "Read,Grep,Glob", "--permission-prompts", "none")
			}
			want = append(want, "review")
			if !reflect.DeepEqual(got, want) {
				t.Fatalf("read-only argv: got %q; want %q", got, want)
			}
		})
	}
}

// A local write role gets ork's own system prompt and the six tools (S364,
// adj 351 and 352, *proposed*); the S360 deny list is redundant with --tools.
func TestArgsLocalWriteRoleUsesOwnPromptAndSixTools(t *testing.T) {
	got, err := (Spec{Bin: "claude-local", Prompt: "implement", SystemPromptFile: localSystemPath, Allowlist: []string{"Read", "Edit"}}).Args()
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"-p", "--output-format", "stream-json", "--verbose", "--include-partial-messages",
		"--system-prompt-file", localSystemPath, "--tools", "Read,Grep,Glob,Edit,Write,Bash", "--disable-slash-commands",
		"--allowedTools", "Read,Edit", "--permission-prompts", "none", "--permission-mode", "manual", "--settings", HookSettings(""), "implement"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("local implementer argv: got %q; want %q", got, want)
	}
}

// A claude-local implementer receives the matrix row's reasoning as --effort
// (S855, adj 854). An empty effort adds no flag.
func TestArgsLocalImplementerPassesTheRowEffort(t *testing.T) {
	got, err := (Spec{Bin: "claude-local", Model: "qwen3.8-27b", Effort: "low", Prompt: "implement", SystemPromptFile: localSystemPath, Allowlist: []string{"Read", "Edit"}}).Args()
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"-p", "--output-format", "stream-json", "--verbose", "--include-partial-messages",
		"--model", "qwen3.8-27b", "--effort", "low",
		"--system-prompt-file", localSystemPath, "--tools", "Read,Grep,Glob,Edit,Write,Bash", "--disable-slash-commands",
		"--allowedTools", "Read,Edit", "--permission-prompts", "none", "--permission-mode", "manual", "--settings", HookSettings(""), "implement"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("local implementer argv: got %q; want %q", got, want)
	}
	empty, err := (Spec{Bin: "claude-local", Model: "qwen3.8-27b", Prompt: "implement", SystemPromptFile: localSystemPath, Allowlist: []string{"Read", "Edit"}}).Args()
	if err != nil {
		t.Fatal(err)
	}
	if slices.Contains(empty, "--effort") {
		t.Fatalf("empty effort argv has --effort: %q", empty)
	}
}

// A read-only role loses Edit and Write unless it holds the progress-note
// grant (AddDir), which is an Edit rule the hook applies to Edit and Write.
func TestArgsLocalReadOnlyToolsKeepEditWriteOnlyForProgressNote(t *testing.T) {
	for _, tc := range []struct{ addDir, want string }{
		{"", "Read,Grep,Glob,Bash"},
		{"/run/progress", "Read,Grep,Glob,Edit,Write,Bash"},
	} {
		got, err := (Spec{Bin: "claude-local", Prompt: "review", ReadOnly: true, AddDir: tc.addDir, SystemPromptFile: localSystemPath, Allowlist: []string{"Read"}}).Args()
		if err != nil {
			t.Fatal(err)
		}
		i := slices.Index(got, "--tools")
		if i < 0 || got[i+1] != tc.want {
			t.Fatalf("AddDir %q: --tools in %q, want %q", tc.addDir, got, tc.want)
		}
	}
}

func TestArgsLocalUIPassKeepsSkill(t *testing.T) {
	got, err := (Spec{Bin: "claude-local", Prompt: "ui", ReadOnly: true, KeepSkills: true, SystemPromptFile: localSystemPath, Allowlist: []string{"Read"}}).Args()
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"-p", "--output-format", "stream-json", "--verbose", "--include-partial-messages",
		"--system-prompt-file", localSystemPath, "--tools", "Read,Grep,Glob,Bash,Skill",
		"--allowedTools", "Read", "--permission-prompts", "none", "--permission-mode", "manual", "--settings", HookSettings(""), "ui"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("local UI pass argv: got %q; want %q", got, want)
	}
}

// A claude-local UI pass with a write directory (S667, adj 687) keeps Edit and
// Write, gets the directory as --add-dir and the Edit and Write rules for it,
// and refuses a relative or unclean directory.
func TestArgsLocalUIPassWriteDirAddsEditWrite(t *testing.T) {
	spec := Spec{Bin: "claude-local", Prompt: "ui", ReadOnly: true, KeepSkills: true, WriteDir: "/run/tmp/ui-1", SystemPromptFile: localSystemPath, Allowlist: []string{"Read"}}
	got, err := spec.Args()
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"-p", "--output-format", "stream-json", "--verbose", "--include-partial-messages",
		"--system-prompt-file", localSystemPath, "--tools", "Read,Grep,Glob,Edit,Write,Bash,Skill",
		"--add-dir", "/run/tmp/ui-1",
		"--allowedTools", "Read,Edit(//run/tmp/ui-1/**),Write(//run/tmp/ui-1/**)", "--permission-prompts", "none", "--permission-mode", "manual", "--settings", HookSettings(""), "ui"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("local UI pass with write dir argv: got %q; want %q", got, want)
	}
	// A process TMPDIR is not granted to a claude-local UI pass: the approval
	// hook knows only the write directory, so the command line adds no more.
	spec.TMPDir = "/run/tmp/proc-1"
	got, err = spec.Args()
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("local UI pass with write dir and TMPDIR argv: got %q; want %q", got, want)
	}
	spec.TMPDir = ""
	for _, dir := range []string{"run/tmp/ui-1", "/run/tmp/../tmp/ui-1", "/run/tmp/ui-1/"} {
		spec.WriteDir = dir
		if _, err := spec.Args(); err == nil {
			t.Errorf("WriteDir %q was accepted", dir)
		}
	}
}

func TestArgsLocalSystemPromptFileMustBeAbsolute(t *testing.T) {
	_, err := (Spec{Bin: "claude-local", Prompt: "implement", SystemPromptFile: "local-system.md", Allowlist: []string{"Read"}}).Args()
	if err == nil {
		t.Fatal("a relative system prompt file was accepted")
	}
}

// A cloud UI pass writes its renders to its run temp dir (S369, adj 372,
// *proposed*). Plan mode refuses every write, even under an allow rule
// (probe, claude 2.1, 2026-11-16), and accept-edits mode auto-approves shell
// file commands in the worktree (adj 371), so the UI pass has no permission
// mode flag: its allowlist (read-only tools plus Edit and Write under the
// directory) and --permission-prompts none deny every other call. A reviewer,
// with no write directory, gets only the read-only allowlist (adj 489).
func TestUIPassMayWriteOnlyItsTempDir(t *testing.T) {
	base := []string{"-p", "--output-format", "stream-json", "--verbose", "--include-partial-messages"}
	ui, err := (Spec{Bin: "claude", Dir: "/work/tree", WriteDir: "/run/tmp/ui-1", Prompt: "ui", ReadOnly: true, KeepSkills: true, Allowlist: []string{"Read", "Bash(go test*)"}}).Args()
	if err != nil {
		t.Fatal(err)
	}
	want := append(slices.Clone(base), "--disallowedTools", "WebFetch,WebSearch,Task,Agent,NotebookEdit",
		"--add-dir", "/run/tmp/ui-1",
		"--allowedTools", "Read,Bash(go test*),Edit(//run/tmp/ui-1/**),Write(//run/tmp/ui-1/**)",
		"--permission-prompts", "none", "ui")
	if !reflect.DeepEqual(ui, want) {
		t.Fatalf("UI pass argv: got %q; want %q", ui, want)
	}
	reviewer, err := (Spec{Bin: "claude", Dir: "/work/tree", Prompt: "review", ReadOnly: true, Allowlist: []string{"Read", "Bash(go test*)"}}).Args()
	if err != nil {
		t.Fatal(err)
	}
	want = append(slices.Clone(base), "--disallowedTools", "WebFetch,WebSearch,Task,Agent,NotebookEdit,Skill", "--disable-slash-commands",
		"--allowedTools", "Read,Bash(go test*)", "--permission-prompts", "none", "review")
	if !reflect.DeepEqual(reviewer, want) {
		t.Fatalf("reviewer argv: got %q; want %q", reviewer, want)
	}
}

// The write directory must be absolute and clean: a relative path would turn
// the rule into a pattern about the wrong place.
func TestUIPassWriteDirNeedsAbsolutePaths(t *testing.T) {
	for _, tc := range []struct{ name, write string }{
		{"relative write dir", "tmp/ui-1"},
		{"unclean write dir", "/run/tmp/../tmp/ui-1"},
		{"comma in write dir", "/run/tmp,x/ui-1"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := (Spec{Bin: "claude", WriteDir: tc.write, Prompt: "ui", ReadOnly: true}).Args(); err == nil {
				t.Fatal("accepted")
			}
		})
	}
}

// Characters that mean something in a rule pattern are escaped in the path.
func TestUIPassWriteDirEscapesPatternCharacters(t *testing.T) {
	got, err := (Spec{Bin: "claude", WriteDir: "/run/a*b/ui-1", Prompt: "ui", ReadOnly: true}).Args()
	if err != nil {
		t.Fatal(err)
	}
	i := slices.Index(got, "--allowedTools")
	if i < 0 || got[i+1] != `Edit(//run/a\*b/ui-1/**),Write(//run/a\*b/ui-1/**)` {
		t.Fatalf("allow rules in %q", got)
	}
}

// A reviewer may write its own process temp dir (S510, roles.read-only-temp-write,
// *proposed*): --add-dir plus Edit and Write rules for that directory, on cloud
// Claude and on claude-local. Without the grant a reviewer's args hold none.
func TestReviewerMayWriteOnlyItsTMPDir(t *testing.T) {
	const tmp = "/state/t/run/reviewer-1"
	rules := "Edit(/" + tmp + "/**),Write(/" + tmp + "/**)"
	base := []string{"-p", "--output-format", "stream-json", "--verbose", "--include-partial-messages"}
	cloud, err := (Spec{Bin: "claude", Dir: "/work/tree", TMPDir: tmp, WriteTMP: true, Prompt: "review", ReadOnly: true, Allowlist: []string{"Read", "Bash(go test*)"}}).Args()
	if err != nil {
		t.Fatal(err)
	}
	want := append(slices.Clone(base), "--disallowedTools", "WebFetch,WebSearch,Task,Agent,NotebookEdit,Skill", "--disable-slash-commands",
		"--add-dir", tmp, "--allowedTools", "Read,Bash(go test*),"+rules, "--permission-prompts", "none", "review")
	if !reflect.DeepEqual(cloud, want) {
		t.Fatalf("cloud reviewer argv: got %q; want %q", cloud, want)
	}
	local, err := (Spec{Bin: "claude-local", TMPDir: tmp, WriteTMP: true, Prompt: "review", ReadOnly: true, SystemPromptFile: localSystemPath, Allowlist: []string{"Read"}}).Args()
	if err != nil {
		t.Fatal(err)
	}
	want = append(slices.Clone(base), "--system-prompt-file", localSystemPath, "--tools", "Read,Grep,Glob,Edit,Write,Bash", "--disable-slash-commands",
		"--add-dir", tmp, "--allowedTools", "Read,"+rules, "--permission-prompts", "none", "--permission-mode", "manual", "--settings", HookSettings(""), "review")
	if !reflect.DeepEqual(local, want) {
		t.Fatalf("local reviewer argv: got %q; want %q", local, want)
	}
	for _, bin := range []string{"claude", "claude-local"} {
		got, err := (Spec{Bin: bin, TMPDir: tmp, Prompt: "review", ReadOnly: true, SystemPromptFile: localSystemPath, Allowlist: []string{"Read"}}).Args()
		if err != nil {
			t.Fatal(err)
		}
		if slices.Contains(got, "--add-dir") || strings.Contains(strings.Join(got, " "), "Edit(") {
			t.Fatalf("%s read-only role without the grant: %q", bin, got)
		}
	}
}

// The run's reference copies are a read-only --add-dir on every Claude role
// (S1223, adj 959): no Edit or Write rule, and no Edit or Write tool for a
// read-only claude-local role.
func TestArgsAddsReadOnlyRefsDir(t *testing.T) {
	const refs = "/state/t/0123456789abcdef/refs"
	const tmp = "/state/t/0123456789abcdef/implementer-1"
	for _, bin := range []string{"claude", "claude-local"} {
		for _, readOnly := range []bool{false, true} {
			t.Run(bin+"/read-only="+strconv.FormatBool(readOnly), func(t *testing.T) {
				s := Spec{Bin: bin, TMPDir: tmp, RefsDir: refs, Prompt: "work", ReadOnly: readOnly, SystemPromptFile: localSystemPath, Allowlist: []string{"Read", "Bash(go test*)"}}
				got, err := s.Args()
				if err != nil {
					t.Fatal(err)
				}
				i := slices.Index(got, refs)
				if i < 1 || got[i-1] != "--add-dir" {
					t.Fatalf("argv lacks --add-dir %s: %q", refs, got)
				}
				if a := slices.Index(got, "--allowedTools"); a < i {
					t.Fatalf("--add-dir %s is not before --allowedTools: %q", refs, got)
				}
				if !readOnly {
					if j := slices.Index(got, tmp); j < 0 || j > i {
						t.Fatalf("refs --add-dir is not after the TMPDIR one: %q", got)
					}
				}
				for _, arg := range got {
					if strings.Contains(arg, "Edit(") || strings.Contains(arg, "Write(") {
						t.Fatalf("refs dir got a write rule: %q", got)
					}
				}
				if bin == "claude-local" && readOnly {
					tools := got[slices.Index(got, "--tools")+1]
					if strings.Contains(tools, "Edit") || strings.Contains(tools, "Write") {
						t.Fatalf("read-only local role got write tools for the refs dir: %s", tools)
					}
				}
				s.RefsDir = ""
				without, err := s.Args()
				if err != nil {
					t.Fatal(err)
				}
				if slices.Contains(without, refs) || len(without) != len(got)-2 {
					t.Fatalf("args without RefsDir: %q", without)
				}
			})
		}
	}
	for _, refs := range []string{"state/refs", "/state/../t/refs", "/state/refs/"} {
		if _, err := (Spec{Bin: "claude", RefsDir: refs, Prompt: "work", Allowlist: []string{"Read"}}).Args(); err == nil || !strings.Contains(err.Error(), "refs directory is not an absolute clean path") {
			t.Fatalf("refs dir %q: err %v", refs, err)
		}
	}
}

// Each cited path is a read-only --add-dir on a Claude role: a dir itself, a
// file's parent, each once, after the refs dir, with no Edit or Write rule (adj
// 1029).
func TestArgsAddsReadOnlyCitedPaths(t *testing.T) {
	root := t.TempDir()
	dir, other := filepath.Join(root, "d"), filepath.Join(root, "o")
	file, second, inDir := filepath.Join(other, "f.md"), filepath.Join(other, "g.md"), filepath.Join(dir, "h.md")
	for _, path := range []string{file, second, inDir} {
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte("x\n"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	const refs = "/state/t/0123456789abcdef/refs"
	for _, bin := range []string{"claude", "claude-local"} {
		for _, readOnly := range []bool{false, true} {
			t.Run(bin+"/read-only="+strconv.FormatBool(readOnly), func(t *testing.T) {
				s := Spec{Bin: bin, RefsDir: refs, CitedPaths: []string{dir, file, second, inDir}, Prompt: "work", ReadOnly: readOnly, SystemPromptFile: localSystemPath, Allowlist: []string{"Read", "Bash(go test*)"}}
				got, err := s.Args()
				if err != nil {
					t.Fatal(err)
				}
				var added []string
				for i, arg := range got {
					if arg == "--add-dir" {
						added = append(added, got[i+1])
					}
				}
				if want := []string{refs, dir, other}; !slices.Equal(added, want) {
					t.Fatalf("--add-dir %q, want %q: %q", added, want, got)
				}
				if slices.Index(got, "--allowedTools") < slices.Index(got, other) {
					t.Fatalf("--add-dir is not before --allowedTools: %q", got)
				}
				for _, arg := range got {
					if (strings.Contains(arg, "Edit(") || strings.Contains(arg, "Write(")) && (strings.Contains(arg, dir) || strings.Contains(arg, other)) {
						t.Fatalf("a cited path got a write rule: %q", got)
					}
				}
				if bin == "claude-local" && readOnly {
					tools := got[slices.Index(got, "--tools")+1]
					if strings.Contains(tools, "Edit") || strings.Contains(tools, "Write") {
						t.Fatalf("read-only local role got write tools for the cited paths: %s", tools)
					}
				}
				s.CitedPaths = nil
				without, err := s.Args()
				if err != nil {
					t.Fatal(err)
				}
				if len(without) != len(got)-4 || slices.Contains(without, dir) || slices.Contains(without, other) {
					t.Fatalf("args without CitedPaths: %q", without)
				}
			})
		}
	}
	for _, path := range []string{"state/sib", "/state/../sib", "/state/sib/"} {
		if _, err := (Spec{Bin: "claude", CitedPaths: []string{path}, Prompt: "work", Allowlist: []string{"Read"}}).Args(); err == nil || !strings.Contains(err.Error(), "cited path is not an absolute clean path") {
			t.Fatalf("cited path %q: err %v", path, err)
		}
	}
}

func TestReviewerTMPDirGrantNeedsAnAbsoluteCleanPath(t *testing.T) {
	for _, tmp := range []string{"t/run", "/state/../t/run"} {
		if _, err := (Spec{Bin: "claude", TMPDir: tmp, WriteTMP: true, Prompt: "review", ReadOnly: true, Allowlist: []string{"Read"}}).Args(); err == nil {
			t.Fatalf("TMPDIR %q accepted", tmp)
		}
	}
}

// A cloud write role drops the unused built-in tools and the slash commands
// (S382, adj 408). It does not get the claude-local --tools list or system
// prompt, even when SystemPromptFile is set.
func TestArgsCloudRoleTurnsOffUnusedTools(t *testing.T) {
	got, err := (Spec{Bin: "claude", Prompt: "implement", KeepSkills: false, SystemPromptFile: localSystemPath, Allowlist: []string{"Read", "Edit"}}).Args()
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"-p", "--output-format", "stream-json", "--verbose", "--include-partial-messages",
		"--disallowedTools", "WebFetch,WebSearch,Task,Agent,NotebookEdit,Skill", "--disable-slash-commands",
		"--allowedTools", "Read,Edit", "--permission-prompts", "none", "implement"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("cloud write argv: got %q; want %q", got, want)
	}
	if slices.Contains(got, "--tools") || slices.Contains(got, "--system-prompt-file") {
		t.Fatalf("cloud write argv took a local-only flag: %q", got)
	}

	got, err = (Spec{Bin: "claude", Prompt: "implement", Allowlist: []string{"Read", "Bash(rm *)"}}).Args()
	if err != nil {
		t.Fatal(err)
	}
	const rm = "Bash(rm -*r*),Bash(rm -*R*),Bash(rm * -*r*),Bash(rm * -*R*),Bash(rm --recursive*),Bash(rm * --recursive*)"
	want = []string{"-p", "--output-format", "stream-json", "--verbose", "--include-partial-messages",
		"--disallowedTools", "WebFetch,WebSearch,Task,Agent,NotebookEdit,Skill," + rm, "--disable-slash-commands",
		"--allowedTools", "Read,Bash(rm *)", "--permission-prompts", "none", "implement"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("cloud write argv with rm: got %q; want %q", got, want)
	}
	if n := strings.Count(strings.Join(got, "\n"), "--disallowedTools"); n != 1 {
		t.Fatalf("cloud write argv has %d --disallowedTools flags: %q", n, got)
	}
}

// A cloud reviewer or gate gets the same denied tools. Its argv stays the
// allowlist and --permission-prompts none, with no permission mode and no hook.
func TestArgsCloudReadOnlyRoleTurnsOffUnusedTools(t *testing.T) {
	got, err := (Spec{Bin: "claude", Prompt: "review", ReadOnly: true, Allowlist: []string{"Read", "Bash(go test*)"}}).Args()
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"-p", "--output-format", "stream-json", "--verbose", "--include-partial-messages",
		"--disallowedTools", "WebFetch,WebSearch,Task,Agent,NotebookEdit,Skill", "--disable-slash-commands",
		"--allowedTools", "Read,Bash(go test*)", "--permission-prompts", "none", "review"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("cloud read-only argv: got %q; want %q", got, want)
	}
	if slices.Contains(got, "--permission-mode") || slices.Contains(got, "--settings") {
		t.Fatalf("cloud read-only argv gained a mode or a hook: %q", got)
	}
}

// A cloud UI pass keeps Skill and the slash commands, and still writes only
// its temp directory.
func TestArgsCloudUIPassKeepsSkill(t *testing.T) {
	got, err := (Spec{Bin: "claude", Prompt: "ui", ReadOnly: true, KeepSkills: true, WriteDir: "/run/tmp/ui-1", Allowlist: []string{"Read", "Bash(go test*)"}}).Args()
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"-p", "--output-format", "stream-json", "--verbose", "--include-partial-messages",
		"--disallowedTools", "WebFetch,WebSearch,Task,Agent,NotebookEdit",
		"--add-dir", "/run/tmp/ui-1",
		"--allowedTools", "Read,Bash(go test*),Edit(//run/tmp/ui-1/**),Write(//run/tmp/ui-1/**)",
		"--permission-prompts", "none", "ui"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("cloud UI pass argv: got %q; want %q", got, want)
	}
	if slices.Contains(strings.Split(got[slices.Index(got, "--disallowedTools")+1], ","), "Skill") {
		t.Fatalf("cloud UI pass denied Skill: %q", got)
	}
	if slices.Contains(got, "--disable-slash-commands") {
		t.Fatalf("cloud UI pass disabled slash commands: %q", got)
	}
}

// --disallowedTools takes a list of values, so a flag must follow it. The
// prompt must not.
func TestArgsCloudToolListComesBeforeAllowlist(t *testing.T) {
	for _, tc := range []struct {
		name string
		spec Spec
		next string
	}{
		{"write", Spec{Bin: "claude", Prompt: "implement", Allowlist: []string{"Read", "Edit"}}, "--disable-slash-commands"},
		{"ui", Spec{Bin: "claude", Prompt: "render the views", ReadOnly: true, KeepSkills: true, WriteDir: "/run/tmp/ui-1", Allowlist: []string{"Read"}}, "--add-dir"},
		{"rm", Spec{Bin: "claude", Prompt: "implement", Allowlist: []string{"Bash(rm *)"}}, "--disable-slash-commands"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := tc.spec.Args()
			if err != nil {
				t.Fatal(err)
			}
			i := slices.Index(got, "--disallowedTools")
			if i < 0 || i+2 >= len(got) {
				t.Fatalf("--disallowedTools is not followed by a flag: %q", got)
			}
			if got[i+1] == tc.spec.Prompt || got[i+2] == tc.spec.Prompt || got[i+2] != tc.next {
				t.Fatalf("after --disallowedTools, got %q then %q; want the tool list then %s in %q", got[i+1], got[i+2], tc.next, got)
			}
			allow := slices.Index(got, "--allowedTools")
			if allow < 0 || allow < i {
				t.Fatalf("--allowedTools does not follow --disallowedTools: %q", got)
			}
		})
	}
}
