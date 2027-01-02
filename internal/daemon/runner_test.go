// SPDX-License-Identifier: GPL-3.0-or-later

package daemon

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/squalor-xyz/ork/internal/agent/claude"
	"github.com/squalor-xyz/ork/internal/agent/codex"
	"github.com/squalor-xyz/ork/internal/agent/grok"
	"github.com/squalor-xyz/ork/internal/engine"
	"github.com/squalor-xyz/ork/internal/registry"
	"github.com/squalor-xyz/ork/internal/roles"
	"github.com/squalor-xyz/ork/internal/runrec"
)

func TestClaudeLocalRunnerReportsTheServedModel(t *testing.T) {
	lines := []string{
		`{"type":"stream_event","event":{"type":"message_start","message":{"model":"served-first","usage":{"input_tokens":0}}}}`,
		`{"type":"stream_event","event":{"type":"message_start","message":{"model":"served-second","usage":{"input_tokens":2}}}}`,
		`{"type":"result","usage":{"input_tokens":3,"output_tokens":1}}`,
	}
	run := func(vendor string) engine.Result {
		r := claudeRunner{round: func(_ context.Context, s claude.Spec) (claude.Round, error) {
			for _, line := range lines {
				ev, err := claude.ParseLine([]byte(line))
				if err != nil {
					t.Fatal(err)
				}
				s.OnEvent(ev)
			}
			return claude.Round{}, nil
		}}
		res, err := r.Run(context.Background(), engine.Request{Vendor: vendor})
		if err != nil {
			t.Fatal(err)
		}
		return res
	}
	if got := run("claude-local").ServedModel; got != "served-first" {
		t.Fatalf("claude-local ServedModel = %q, want %q", got, "served-first")
	}
	if got := run("claude").ServedModel; got != "" {
		t.Fatalf("cloud ServedModel = %q, want empty", got)
	}
}

func TestRoleTMPDIRIsWritableByTheRole(t *testing.T) {
	for _, vendor := range []string{"claude", "claude-local", "codex", "codex-local"} {
		for _, resume := range []string{"", "session"} {
			for _, readOnly := range []bool{false, true} {
				t.Run(fmt.Sprintf("%s/%s/readonly=%t", vendor, resume, readOnly), func(t *testing.T) {
					root := t.TempDir()
					assets := filepath.Join(root, "assets")
					short := filepath.Join(root, "short")
					for _, dir := range []string{assets, short} {
						if err := os.Mkdir(dir, 0o700); err != nil {
							t.Fatal(err)
						}
					}
					req := engine.Request{Vendor: vendor, Worktree: filepath.Join(root, "worktree"), TempDir: assets, TMPDir: short, Brief: "brief", Resume: resume, ReadOnly: readOnly, Allowlist: []string{"Write"}}
					check := func(env, args []string, err error) {
						t.Helper()
						if err != nil {
							t.Fatal(err)
						}
						var got []string
						for _, entry := range env {
							if strings.HasPrefix(entry, "TMPDIR=") {
								got = append(got, entry)
							}
						}
						if !reflect.DeepEqual(got, []string{"TMPDIR=" + short}) {
							t.Errorf("process environment TMPDIR %v, want %s", got, short)
						}
						if strings.Contains(strings.Join(args, "\n"), short) == readOnly {
							t.Errorf("sandbox TMPDIR grant inconsistent with readonly=%t: %v", readOnly, args)
						}
						var dirs []string
						for i := 0; i+1 < len(args); i++ {
							if args[i] == "--add-dir" {
								dirs = append(dirs, args[i+1])
							}
						}
						wantDirs := []string{short}
						if readOnly {
							wantDirs = nil
							for _, arg := range args {
								if strings.HasPrefix(arg, "sandbox_workspace_write.writable_roots=") {
									t.Errorf("read-only role has writable roots: %v", args)
								}
							}
						} else if strings.HasPrefix(vendor, "codex") {
							wantDirs = []string{assets, short}
							if resume != "" {
								wantDirs = nil
								want := fmt.Sprintf("sandbox_workspace_write.writable_roots=[%q,%q,%q]", assets, short, req.Worktree)
								if !slices.Contains(args, want) {
									t.Errorf("resume roots lack exact directories: %v", args)
								}
							}
						}
						if !reflect.DeepEqual(dirs, wantDirs) {
							t.Errorf("additional directories %v, want %v", dirs, wantDirs)
						}
					}
					var runner engine.Runner
					if strings.HasPrefix(vendor, "claude") {
						runner = claudeRunner{round: func(_ context.Context, s claude.Spec) (claude.Round, error) {
							args, err := s.Args()
							check(s.Env, args, err)
							return claude.Round{Class: claude.ClassOK}, nil
						}}
					} else {
						runner = codexRunner{round: func(_ context.Context, s codex.Spec) (codex.Round, error) {
							args, err := s.Args()
							check(s.Env, args, err)
							return codex.Round{Exit: codex.ExitOK}, nil
						}}
					}
					if _, err := runner.Run(context.Background(), req); err != nil {
						t.Fatal(err)
					}
				})
			}
		}
	}
}

func TestRoleTMPDIRApprovalBoundaries(t *testing.T) {
	root := t.TempDir()
	d := &Daemon{}
	req := engine.Request{Worktree: filepath.Join(root, "worktree"), TempDir: filepath.Join(root, "assets"), TMPDir: filepath.Join(root, "t", "run", "role")}
	if err := os.MkdirAll(req.TMPDir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(root, filepath.Join(req.TMPDir, "escape")); err != nil {
		t.Fatal(err)
	}
	_, finish, err := d.prepareApproval(context.Background(), req, []string{"Write"}, "")
	if err != nil {
		t.Fatal(err)
	}
	defer finish()
	var policy claude.ApprovalPolicy
	for _, session := range d.runs.approvals {
		policy = session.policy
	}
	for _, tc := range []struct{ name, path, want string }{
		{"assigned", filepath.Join(req.TMPDir, "output"), "allow"},
		{"assets", filepath.Join(req.TempDir, "output"), "allow"},
		{"parent", filepath.Join(filepath.Dir(req.TMPDir), "output"), "deny"},
		{"sibling", req.TMPDir + "-other/output", "deny"},
		{"symlink", filepath.Join(req.TMPDir, "escape", "output"), "deny"},
	} {
		for _, tool := range []string{"Write", "Bash"} {
			t.Run(tc.name+"/"+tool, func(t *testing.T) {
				input := map[string]string{"file_path": tc.path}
				if tool == "Bash" {
					input = map[string]string{"command": "cat " + tc.path}
				}
				in, err := json.Marshal(input)
				if err != nil {
					t.Fatal(err)
				}
				got := policy.Evaluate(claude.ToolCall{ToolName: tool, ToolInput: in})
				if got.Decision != tc.want {
					t.Errorf("write %s: %s, want %s (%s)", tc.path, got.Decision, tc.want, got.Reason)
				}
			})
		}
	}
}

func TestRoleTMPDIRCloudUIKeepsScratchAndRenderWrites(t *testing.T) {
	runner := claudeRunner{round: func(_ context.Context, s claude.Spec) (claude.Round, error) {
		args, err := s.Args()
		if err != nil {
			t.Fatal(err)
		}
		allow := ""
		for i := 0; i+1 < len(args); i++ {
			if args[i] == "--allowedTools" {
				allow = args[i+1]
			}
		}
		for _, rule := range []string{"Edit(//state/t/run/role/**)", "Write(//state/t/run/role/**)", "Edit(//state/runs/run/tmp/ui-1/**)", "Write(//state/runs/run/tmp/ui-1/**)"} {
			if !slices.Contains(strings.Split(allow, ","), rule) {
				t.Errorf("cloud UI allowlist lacks %s: %s", rule, allow)
			}
		}
		return claude.Round{Class: claude.ClassOK}, nil
	}}
	if _, err := runner.Run(context.Background(), engine.Request{Vendor: "claude", Role: engine.RoleUI, ReadOnly: true, Brief: "brief", TempDir: "/state/runs/run/tmp/ui-1", TMPDir: "/state/t/run/role"}); err != nil {
		t.Fatal(err)
	}
}

func TestClaudeRunnerCountsApprovalDenials(t *testing.T) {
	hook := runrec.DeniedCommand{Tool: "Read", Command: "long.go"}
	duplicate := claude.Denial{ToolName: "Read", ToolInput: json.RawMessage(`{"file_path":"long.go"}`)}
	other := claude.Denial{ToolName: "Bash", ToolInput: json.RawMessage(`{"command":"unlisted"}`)}
	for _, tc := range []struct {
		name   string
		hooks  []runrec.DeniedCommand
		vendor []claude.Denial
		count  int
		want   []runrec.DeniedCommand
	}{
		{"hook-only", []runrec.DeniedCommand{hook}, nil, 1, []runrec.DeniedCommand{hook}},
		{"duplicate", []runrec.DeniedCommand{hook}, []claude.Denial{duplicate}, 1, []runrec.DeniedCommand{hook}},
		{"mixed", []runrec.DeniedCommand{hook}, []claude.Denial{duplicate, other}, 1, []runrec.DeniedCommand{hook, {Tool: "Bash", Command: "unlisted"}}},
		{"vendor-only", nil, []claude.Denial{other}, 0, []runrec.DeniedCommand{{Tool: "Bash", Command: "unlisted"}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := claudeRunner{
				approval: func(context.Context, engine.Request, []string, string) (string, func() []runrec.DeniedCommand, error) {
					return "hook", func() []runrec.DeniedCommand { return slices.Clone(tc.hooks) }, nil
				},
				round: func(context.Context, claude.Spec) (claude.Round, error) {
					return claude.Round{Denials: tc.vendor}, context.DeadlineExceeded
				},
			}
			got, err := r.Run(context.Background(), engine.Request{Vendor: "claude-local"})
			if !errors.Is(err, context.DeadlineExceeded) || got.ApprovalDenials != tc.count || !reflect.DeepEqual(got.Denials, tc.want) {
				t.Fatalf("approval count=%d denials=%+v err=%v; want count=%d denials=%+v", got.ApprovalDenials, got.Denials, err, tc.count, tc.want)
			}
		})
	}
}

// S1731: a hook denial keeps its reason whether or not the vendor also reported
// it. The vendor's copy takes the hook's reason and is counted once, and a hook
// denial the vendor did not report keeps its reason as it is.
func TestClaudeRunnerKeepsTheHookReasonOfEachDenial(t *testing.T) {
	duplicated := runrec.DeniedCommand{Tool: "Read", Command: "long.go", Reason: "outside worktree"}
	hookOnly := runrec.DeniedCommand{Tool: "Write", Command: "/x.txt", Reason: "permitted directories only"}
	duplicate := claude.Denial{ToolName: "Read", ToolInput: json.RawMessage(`{"file_path":"long.go"}`)}
	r := claudeRunner{
		approval: func(context.Context, engine.Request, []string, string) (string, func() []runrec.DeniedCommand, error) {
			return "hook", func() []runrec.DeniedCommand { return []runrec.DeniedCommand{duplicated, hookOnly} }, nil
		},
		round: func(context.Context, claude.Spec) (claude.Round, error) {
			return claude.Round{Denials: []claude.Denial{duplicate}}, context.DeadlineExceeded
		},
	}
	want := []runrec.DeniedCommand{duplicated, hookOnly}
	got, err := r.Run(context.Background(), engine.Request{Vendor: "claude-local"})
	if !errors.Is(err, context.DeadlineExceeded) || got.ApprovalDenials != 2 || !reflect.DeepEqual(got.Denials, want) {
		t.Fatalf("approval count=%d denials=%+v err=%v; want count 2 and denials=%+v", got.ApprovalDenials, got.Denials, err, want)
	}
}

// deniedRoundRunner is a claude-local runner whose approval hook reports hooks
// and whose round is a denied, failed round with vendor denials and the given
// result text and api_error (S1410).
func deniedRoundRunner(hooks []runrec.DeniedCommand, vendor []claude.Denial, text, apiError string) claudeRunner {
	return claudeRunner{
		approval: func(context.Context, engine.Request, []string, string) (string, func() []runrec.DeniedCommand, error) {
			return "hook", func() []runrec.DeniedCommand { return slices.Clone(hooks) }, nil
		},
		round: func(context.Context, claude.Spec) (claude.Round, error) {
			return claude.Round{Class: claude.ClassDenied, Reason: "permission denied for 1 tool call(s), first Read", ExitCode: 1, Denials: vendor,
				Result: &claude.Result{Subtype: "error_during_execution", IsError: true, Text: text, APIError: apiError, Denials: vendor}}, nil
		},
	}
}

func TestClaudeRunnerHookOnlyDenialsUseTheResultClass(t *testing.T) {
	hook := runrec.DeniedCommand{Tool: "Read", Command: "long.go"}
	duplicate := claude.Denial{ToolName: "Read", ToolInput: json.RawMessage(`{"file_path":"long.go"}`)}
	timeout := "Request timed out. Set API_TIMEOUT_MS higher.\nmore"
	limit := "You've hit your 5-hour limit, resets 5pm"
	for _, tc := range []struct {
		name, text, api, stderr string
		exit                    engine.ExitClass
	}{
		{"timeout", timeout, "", "", engine.ExitUnclassified},
		{"connection", timeout, "connection_failed", "", engine.ExitConnection},
		{"usage-limit-text", limit, "", "", engine.ExitOutOfCredits},
		// The stderr usage-limit rule of an unclassified round still applies.
		{"usage-limit-stderr", "", "", limit, engine.ExitOutOfCredits},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := deniedRoundRunner([]runrec.DeniedCommand{hook}, []claude.Denial{duplicate}, tc.text, tc.api)
			denied := r.round
			r.round = func(ctx context.Context, s claude.Spec) (claude.Round, error) {
				round, err := denied(ctx, s)
				round.Stderr = []byte(tc.stderr)
				return round, err
			}
			got, err := r.Run(context.Background(), engine.Request{Vendor: "claude-local"})
			if err != nil {
				t.Fatal(err)
			}
			if got.Exit != tc.exit {
				t.Errorf("exit %q (reason %q), want %q", got.Exit, got.Reason, tc.exit)
			}
			if tc.exit == engine.ExitUnclassified && got.Reason != "Request timed out. Set API_TIMEOUT_MS higher." {
				t.Errorf("reason %q, want the result's first line", got.Reason)
			}
			if !reflect.DeepEqual(got.Denials, []runrec.DeniedCommand{hook}) || got.ApprovalDenials != 1 {
				t.Errorf("denials %+v approval count %d, want [%+v] and 1", got.Denials, got.ApprovalDenials, hook)
			}
		})
	}
}

func TestClaudeRunnerVendorDenialsStayDenied(t *testing.T) {
	hook := runrec.DeniedCommand{Tool: "Read", Command: "long.go"}
	duplicate := claude.Denial{ToolName: "Read", ToolInput: json.RawMessage(`{"file_path":"long.go"}`)}
	other := claude.Denial{ToolName: "Bash", ToolInput: json.RawMessage(`{"command":"unlisted"}`)}
	text := "Request timed out. Set API_TIMEOUT_MS higher.\nmore"
	for _, tc := range []struct {
		name   string
		hooks  []runrec.DeniedCommand
		vendor []claude.Denial
	}{
		{"mixed", []runrec.DeniedCommand{hook}, []claude.Denial{duplicate, other}},
		{"vendor-only", nil, []claude.Denial{other}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := deniedRoundRunner(tc.hooks, tc.vendor, text, "")
			got, err := r.Run(context.Background(), engine.Request{Vendor: "claude-local"})
			if err != nil {
				t.Fatal(err)
			}
			if got.Exit != engine.ExitError || got.Reason != "permission denied for 1 tool call(s), first Read" {
				t.Errorf("exit %q reason %q, want error with the permission denied reason", got.Exit, got.Reason)
			}
		})
	}
}

// TestClaudeRunnerCappedHookOnlyDenialsStayAnError: a stream-capped round
// whose only denials are ork's hook denials keeps the stream cap error exit
// (S1410, adj 1007); the result is not reclassified.
// ork:passes-on-base
func TestClaudeRunnerCappedHookOnlyDenialsStayAnError(t *testing.T) {
	hook := runrec.DeniedCommand{Tool: "Read", Command: "long.go"}
	duplicate := claude.Denial{ToolName: "Read", ToolInput: json.RawMessage(`{"file_path":"long.go"}`)}
	r := deniedRoundRunner([]runrec.DeniedCommand{hook}, []claude.Denial{duplicate}, "Request timed out. Set API_TIMEOUT_MS higher.", "")
	denied := r.round
	r.round = func(ctx context.Context, s claude.Spec) (claude.Round, error) {
		s.OnEvent(claude.Event{Kind: claude.EventUsage, UsageStart: true})
		s.OnEvent(claude.Event{Kind: claude.EventTextDelta, Text: strings.Repeat("x", 65537)})
		return denied(ctx, s)
	}
	got, err := r.Run(context.Background(), engine.Request{Vendor: "claude-local"})
	if err != nil || got.Exit != engine.ExitError || got.Reason != "local message streamed over 64 KB" {
		t.Fatalf("exit %q reason %q err %v; want an error exit with the stream cap reason", got.Exit, got.Reason, err)
	}
}

// These launchers exercise the real dispatcher and adapters without a server.
func localLaunchers(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	for vendor, output := range map[string]string{
		"claude-local": `{"type":"result","subtype":"success","is_error":false,"result":"local report","session_id":"local"}`,
		"codex-local":  "{\"type\":\"thread.started\",\"thread_id\":\"local\"}\n{\"type\":\"item.completed\",\"item\":{\"type\":\"agent_message\",\"text\":\"local report\"}}\n{\"type\":\"turn.completed\"}",
		"grok-local":   `{"type":"result","subtype":"success","is_error":false,"result":"local report","session_id":"local"}`,
	} {
		script := "#!/bin/sh\nprintf '%s\\n' \"$@\" > \"$ORK_CAPTURE\"\nprintf '%s\\n' \"${ORK_CLOUD_ONLY-unset}\" > \"$ORK_ENV_CAPTURE\"\nprintf '%s\\n' '" + output + "'\n"
		if err := os.WriteFile(filepath.Join(dir, vendor), []byte(script), 0700); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("PATH", dir)
	return dir
}

func TestLocalDispatcherUsesLaunchersAndRowFlags(t *testing.T) {
	for _, vendor := range []string{"claude-local", "codex-local", "grok-local"} {
		t.Run(vendor, func(t *testing.T) {
			d, _, p := runDaemon(t, nil)
			d.runs.deps.Runner = nil
			dir := localLaunchers(t)
			capture := filepath.Join(dir, "args")
			t.Setenv("ORK_CAPTURE", capture)
			t.Setenv("ORK_ENV_CAPTURE", filepath.Join(dir, "env"))
			model := "qwen3.8-27b"
			if vendor == "grok-local" {
				model = "latest"
			}
			got, err := d.runDeps(p).Runner.Run(context.Background(), engine.Request{Vendor: vendor, Brief: "brief", Worktree: dir, TempDir: dir, Model: model, Effort: "medium", Resume: "prior", ReadOnly: true})
			if err != nil || got.Report != "local report" {
				t.Fatalf("launcher result: %+v, %v", got, err)
			}
			b, err := os.ReadFile(capture)
			if err != nil {
				t.Fatal(err)
			}
			want := map[string][]string{
				"claude-local": {"-p", "--resume", "prior", "--output-format", "stream-json", "--verbose", "--include-partial-messages", "--model", model, "--effort", "medium", "--system-prompt-file", filepath.Join(dir, "local-system.md"), "--tools", "Read,Grep,Glob,Bash", "--disable-slash-commands", "--allowedTools", localReadOnlyToolsFor(dir), "--permission-prompts", "none", "brief"},
				"codex-local":  {"exec", "resume", "prior", "-m", model, "--json", "-c", "model_reasoning_effort=medium", "-c", `sandbox_mode="read-only"`, "brief"},
				"grok-local":   {"-p", "brief", "--output-format", "streaming-messages-json", "--include-partial-messages", "--reasoning-effort", "medium", "--resume", "prior", "--permission-mode", "plan", "--cwd", dir},
			}[vendor]
			if vendor == "claude-local" {
				// The command contains a fresh per-attempt session id. Check its
				// shape separately, then compare every other argument exactly.
				actual := strings.Split(strings.TrimSuffix(string(b), "\n"), "\n")
				i := slices.Index(actual, "--settings")
				if i < 0 || i+1 >= len(actual) || !strings.Contains(actual[i+1], "hook pretool --socket") {
					t.Fatalf("local hook settings missing: %q", actual)
				}
				want = append(want[:len(want)-1], "--permission-mode", "manual", "--settings", actual[i+1], "brief")
			}
			if string(b) != strings.Join(want, "\n")+"\n" {
				t.Fatalf("launcher argv: %q; want %q", b, want)
			}
			if vendor == "claude-local" {
				// ork writes its own system prompt into the role's temp directory.
				text, err := os.ReadFile(filepath.Join(dir, "local-system.md"))
				if err != nil || string(text) != roles.LocalSystemPrompt() {
					t.Fatalf("local system prompt file: %q, %v", text, err)
				}
			}
		})
	}
}

// localReadOnlyTemplate is the read-only list with its git -C and go -C entries as a
// template, `*` in place of the worktree (S586, adj 577).
const localReadOnlyTemplate = "Read,Grep,Glob,Bash(slicer * --help),Bash(slicer ai relay),Bash(ls*),Bash(git ls-files*),Bash(git -C * ls-files*),Bash(git diff*),Bash(git log*),Bash(git status*),Bash(git show*),Bash(git -C * diff*),Bash(git -C * log*),Bash(git -C * status*),Bash(git -C * show*),Bash(git merge-base*),Bash(git -C * merge-base*),Bash(slicer show*),Bash(slicer goals*),Bash(slicer list*),Bash(slicer deps*),Bash(slicer find*),Bash(slicer check*),Bash(slicer status*),Bash(slicer relay-roles show*),Bash(adj show*),Bash(adj check*),Bash(adj lint*),Bash(go test*),Bash(go vet*),Bash(go -C * test*),Bash(go -C * vet*),Bash(go doc*),Bash(go -C * doc*),Bash(go list*),Bash(go -C * list*),Bash(go env),Bash(go env GOROOT),Bash(go env GOPATH),Bash(go env GOOS),Bash(go env GOARCH),Bash(gofmt -l*),Bash(gofmt -d*),Bash(ork api *),Bash(ork ai feedback)"

// localReadOnlyToolsFor is the list a request with this worktree gets: each
// git -C and go -C entry names the worktree. An empty worktree cannot be pinned,
// so these entries are dropped (adj 580).
func localReadOnlyToolsFor(worktree string) string {
	var out []string
	for _, entry := range strings.Split(localReadOnlyTemplate, ",") {
		switch {
		case !strings.HasPrefix(entry, "Bash(git -C * ") && !strings.HasPrefix(entry, "Bash(go -C * "):
			out = append(out, entry)
		case worktree != "":
			out = append(out, strings.Replace(entry, "-C * ", "-C "+worktree+" ", 1))
		}
	}
	return strings.Join(out, ",")
}

// localReadOnlyTools is the list for a request with no worktree.
var localReadOnlyTools = localReadOnlyToolsFor("")

func TestReadOnlyRoleOnCloudClaudeGetsTheReadOnlyList(t *testing.T) {
	for _, role := range []string{engine.RoleReviewer, engine.RoleGate, engine.RoleArchitect, engine.RoleSpecCheck, engine.RoleSpecDraft} {
		t.Run(role, func(t *testing.T) {
			want := localReadOnlyToolsFor("/work/tree")
			if role == engine.RoleReviewer || role == engine.RoleGate {
				// The reviewer and the gate also get git check-ignore (S1041, adj 919)
				// and python3 -m unittest (S1098, adj 917).
				want += ",Bash(git check-ignore*),Bash(git -C /work/tree check-ignore*),Bash(python3 -m unittest*)"
			}
			if role == engine.RoleSpecCheck {
				// A spec check may run git --version (S1133) and git worktree list (S1513).
				want += ",Bash(git --version),Bash(git worktree list*),Bash(git -C /work/tree worktree list*)"
			}
			if role == engine.RoleSpecCheck || role == engine.RoleSpecDraft {
				// A spec check and a spec draft may run the tracker reads (S2176).
				want += "," + strings.Join(engine.SpecTrackerReads(), ",")
			}
			r := claudeRunner{round: func(_ context.Context, s claude.Spec) (claude.Round, error) {
				if strings.Join(s.Allowlist, ",") != want || s.WriteDir != "" {
					t.Errorf("read-only spec: allowlist %q, WriteDir %q; want %q and no write directory", s.Allowlist, s.WriteDir, want)
				}
				args, err := s.Args()
				expected := []string{"-p", "--output-format", "stream-json", "--verbose", "--include-partial-messages",
					"--disallowedTools", "WebFetch,WebSearch,Task,Agent,NotebookEdit,Skill", "--disable-slash-commands",
					"--allowedTools", want, "--permission-prompts", "none", "brief"}
				if err != nil || !reflect.DeepEqual(args, expected) {
					t.Errorf("read-only argv %q, err %v; want %q", args, err, expected)
				}
				return claude.Round{Class: claude.ClassOK}, nil
			}}
			if _, err := r.Run(context.Background(), engine.Request{Vendor: "claude", Role: role, ReadOnly: true, Worktree: "/work/tree", TempDir: "/run/tmp/review", Brief: "brief"}); err != nil {
				t.Fatal(err)
			}
		})
	}
}

// S586 (adj 577, adj 579): the runner pins a read-only role's git -C entries to
// the request's worktree. No entry keeps the `git -C *` wildcard.
func TestClaudeRunnerPinsReadOnlyGitCToTheWorktree(t *testing.T) {
	for _, vendor := range []string{"claude", "claude-local"} {
		t.Run(vendor, func(t *testing.T) {
			var got claude.Spec
			r := claudeRunner{round: func(_ context.Context, s claude.Spec) (claude.Round, error) {
				got = s
				return claude.Round{Class: claude.ClassOK}, nil
			}}
			if _, err := r.Run(context.Background(), engine.Request{Vendor: vendor, Role: engine.RoleReviewer, ReadOnly: true, Worktree: "/work", TempDir: t.TempDir(), Brief: "brief"}); err != nil {
				t.Fatal(err)
			}
			if !slices.Contains(got.Allowlist, "Bash(git -C /work status*)") {
				t.Errorf("allowlist lacks Bash(git -C /work status*): %q", got.Allowlist)
			}
			if !slices.Contains(got.Allowlist, "Bash(go -C /work test*)") {
				t.Errorf("allowlist lacks Bash(go -C /work test*): %q", got.Allowlist)
			}
			for _, entry := range got.Allowlist {
				if strings.Contains(entry, "git -C *") || strings.Contains(entry, "go -C *") {
					t.Errorf("unpinned entry %s", entry)
				}
			}
		})
	}
}

func TestUIPassStillGetsItsWriteRule(t *testing.T) {
	r := claudeRunner{round: func(_ context.Context, s claude.Spec) (claude.Round, error) {
		args, err := s.Args()
		want := []string{"-p", "--output-format", "stream-json", "--verbose", "--include-partial-messages",
			"--disallowedTools", "WebFetch,WebSearch,Task,Agent,NotebookEdit", "--add-dir", "/run/tmp/ui",
			"--allowedTools", localReadOnlyToolsFor("/work/tree") + ",Skill,Edit(//run/tmp/ui/**),Write(//run/tmp/ui/**)", "--permission-prompts", "none", "brief"}
		if err != nil || !reflect.DeepEqual(args, want) {
			t.Errorf("UI argv %q, err %v; want %q", args, err, want)
		}
		return claude.Round{Class: claude.ClassOK}, nil
	}}
	if _, err := r.Run(context.Background(), engine.Request{Vendor: "claude", Role: engine.RoleUI, ReadOnly: true, Worktree: "/work/tree", TempDir: "/run/tmp/ui", Brief: "brief"}); err != nil {
		t.Fatal(err)
	}
}

// Only a UI pass on claude or claude-local gets a write directory, its run
// temp dir (S369, S667, adj 687). On claude-local the approval hook decides, so
// its allowlist holds the same Edit and Write rules; the Spec allowlist does
// not, because Args adds them.
func TestClaudeRunnerGivesTheUIPassAWriteDir(t *testing.T) {
	for _, tc := range []struct {
		name, vendor, role string
		wantWrite          bool
	}{
		{"cloud UI pass", "claude", engine.RoleUI, true},
		{"cloud reviewer", "claude", engine.RoleReviewer, false},
		{"local UI pass", "claude-local", engine.RoleUI, true},
		{"local reviewer", "claude-local", engine.RoleReviewer, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			temp := t.TempDir()
			want := ""
			if tc.wantWrite {
				want = temp
			}
			var got claude.Spec
			var hook []string
			r := claudeRunner{
				round: func(_ context.Context, s claude.Spec) (claude.Round, error) {
					got = s
					return claude.Round{Class: claude.ClassOK}, nil
				},
				approval: func(_ context.Context, _ engine.Request, allow []string, _ string) (string, func() []runrec.DeniedCommand, error) {
					hook = slices.Clone(allow)
					return "hook", func() []runrec.DeniedCommand { return nil }, nil
				},
			}
			// Every role gets a process TMPDIR in production (round.go); the
			// command line must not grant it to a UI pass beyond the hook.
			tmp := t.TempDir()
			_, err := r.Run(context.Background(), engine.Request{Vendor: tc.vendor, Role: tc.role, ReadOnly: true, Worktree: "/work/tree", TempDir: temp, TMPDir: tmp, Brief: "brief"})
			if err != nil {
				t.Fatal(err)
			}
			if tc.wantWrite && tc.vendor == "claude-local" {
				// The hook decides on claude-local, so every Edit or Write rule
				// the command line carries must be in the hook's allowlist.
				args, err := got.Args()
				if err != nil {
					t.Fatal(err)
				}
				gaps, err := editRuleGaps(args, hook)
				if err != nil {
					t.Fatal(err)
				}
				for _, rule := range gaps {
					t.Errorf("argv rule %s is not in the approval hook allowlist", rule)
				}
				if slices.Contains(args, tmp) {
					t.Errorf("argv adds the process TMPDIR %s as a directory: %q", tmp, args)
				}
			}
			if got.WriteDir != want {
				t.Fatalf("WriteDir = %q, want %q", got.WriteDir, want)
			}
			if tc.wantWrite && strings.Join(got.Allowlist, ",") != localReadOnlyToolsFor("/work/tree")+",Skill" {
				t.Fatalf("UI pass allowlist = %q", got.Allowlist)
			}
			for _, rule := range claude.EditRules(temp) {
				if slices.Contains(got.Allowlist, rule) {
					t.Errorf("Spec allowlist holds %s; Args adds it", rule)
				}
				wantHook := tc.wantWrite && tc.vendor == "claude-local"
				if slices.Contains(hook, rule) != wantHook {
					t.Errorf("approval hook allowlist holds %s = %v, want %v: %q", rule, !wantHook, wantHook, hook)
				}
			}
		})
	}
}

// editRuleGaps returns each Edit or Write rule in the --allowedTools value of
// args that is not in hook. On claude-local the approval hook decides, so a
// rule only on the command line is never honored (S667, S672). It fails when
// args has no --allowedTools, so a check cannot pass by finding nothing.
func editRuleGaps(args, hook []string) ([]string, error) {
	i := slices.Index(args, "--allowedTools")
	if i < 0 || i+1 >= len(args) {
		return nil, fmt.Errorf("no --allowedTools value in %q", args)
	}
	var gaps []string
	for _, rule := range strings.Split(args[i+1], ",") {
		isEdit := rule == "Edit" || rule == "Write" || strings.HasPrefix(rule, "Edit(") || strings.HasPrefix(rule, "Write(")
		if isEdit && !slices.Contains(hook, rule) {
			gaps = append(gaps, rule)
		}
	}
	return gaps, nil
}

func TestEditRuleGapsNamesAnArgvRuleMissingFromTheHook(t *testing.T) {
	args := []string{"-p", "--allowedTools", "Read,Edit(//a/**),Write(//a/**),Bash(go test*)", "--permission-prompts", "none", "brief"}
	got, err := editRuleGaps(args, []string{"Edit(//a/**)"})
	if err != nil || !reflect.DeepEqual(got, []string{"Write(//a/**)"}) {
		t.Errorf("gaps = %q, err %v; want [Write(//a/**)]", got, err)
	}
	got, err = editRuleGaps(args, []string{"Edit(//a/**)", "Write(//a/**)"})
	if err != nil || len(got) != 0 {
		t.Errorf("hook holds both rules: gaps = %q, err %v; want none", got, err)
	}
	// Rules that are not Edit or Write are ignored, in or out of the hook.
	got, err = editRuleGaps([]string{"--allowedTools", "Read,Bash(go test*)", "brief"}, nil)
	if err != nil || len(got) != 0 {
		t.Errorf("non-edit rules: gaps = %q, err %v; want none", got, err)
	}
	// The bare tool names are Edit and Write rules too.
	got, err = editRuleGaps([]string{"--allowedTools", "Edit,Write", "brief"}, []string{"Edit"})
	if err != nil || !reflect.DeepEqual(got, []string{"Write"}) {
		t.Errorf("bare rules: gaps = %q, err %v; want [Write]", got, err)
	}
	if _, err := editRuleGaps([]string{"-p", "brief"}, []string{"Edit"}); err == nil {
		t.Error("an argv without --allowedTools returned no error")
	}
}

// For every claude-local role and request shape, each Edit or Write rule on
// the command line must be in the allowlist the approval hook gets (S672,
// adj 725). A later change to Args or Run cannot add a rule only to argv.
func TestClaudeLocalArgvEditRulesAreInTheApprovalHook(t *testing.T) {
	roles := []string{engine.RoleReviewer, engine.RoleGate, engine.RoleArchitect, engine.RoleSpecCheck, engine.RoleUI, engine.RoleImplementer}
	for _, shape := range []struct {
		name     string
		readOnly bool
		progress bool
		allow    []string
		// wantRules names the roles whose argv must show an Edit or Write rule.
		wantRules func(role string) bool
	}{
		{"read-only with temp dirs", true, false, nil, func(role string) bool { return role == engine.RoleUI || role == engine.RoleReviewer }},
		{"read-only with a progress file", true, true, nil, func(string) bool { return true }},
		{"write role", false, false, []string{"Edit", "Write", "Bash(git *)"}, func(string) bool { return true }},
	} {
		for _, role := range roles {
			t.Run(shape.name+"/"+role, func(t *testing.T) {
				var args, hook []string
				r := claudeRunner{
					round: func(_ context.Context, s claude.Spec) (claude.Round, error) {
						var err error
						args, err = s.Args()
						return claude.Round{Class: claude.ClassOK}, err
					},
					approval: func(_ context.Context, _ engine.Request, allow []string, _ string) (string, func() []runrec.DeniedCommand, error) {
						hook = slices.Clone(allow)
						return "hook", func() []runrec.DeniedCommand { return nil }, nil
					},
				}
				req := engine.Request{Vendor: "claude-local", Role: role, ReadOnly: shape.readOnly, Allowlist: shape.allow,
					Worktree: t.TempDir(), Brief: "brief", TempDir: t.TempDir(), TMPDir: t.TempDir()}
				if shape.progress {
					req.ProgressFile = filepath.Join(t.TempDir(), "progress.md")
				}
				if _, err := r.Run(context.Background(), req); err != nil {
					t.Fatal(err)
				}
				gaps, err := editRuleGaps(args, hook)
				if err != nil {
					t.Fatal(err)
				}
				for _, rule := range gaps {
					t.Errorf("%s, %s: argv rule %s is not in the approval hook allowlist %q", role, shape.name, rule, hook)
				}
				// Without a rule in the argv the check above proves nothing. Count
				// by rule, not by substring: a temp path can hold "Edit".
				rules := 0
				for _, rule := range strings.Split(args[slices.Index(args, "--allowedTools")+1], ",") {
					if rule == "Edit" || rule == "Write" || strings.HasPrefix(rule, "Edit(") || strings.HasPrefix(rule, "Write(") {
						rules++
					}
				}
				if shape.wantRules(role) && rules == 0 {
					t.Errorf("%s, %s: argv holds no Edit or Write rule: %q", role, shape.name, args)
				}
			})
		}
	}
}

// A reviewer, architect, gate, spec check or spec draft may write its process
// temp dir (S510, S931, S966, adj 982, adj 1390, adj 1391). On claude-local the
// approval hook gets the same rules, because the hook decides there.
func TestClaudeRunnerGivesTheReviewerArchitectAndGateATMPDirWriteGrant(t *testing.T) {
	const tmp = "/state/t/run/role-1"
	rules := claude.EditRules(tmp)
	for _, tc := range []struct {
		name, vendor, role, tmp string
		readOnly, want          bool
	}{
		{"cloud reviewer", "claude", engine.RoleReviewer, tmp, true, true},
		{"local reviewer", "claude-local", engine.RoleReviewer, tmp, true, true},
		{"reviewer without a process temp dir", "claude", engine.RoleReviewer, "", true, false},
		{"cloud gate", "claude", engine.RoleGate, tmp, true, true},
		{"local gate", "claude-local", engine.RoleGate, tmp, true, true},
		{"gate without a process temp dir", "claude", engine.RoleGate, "", true, false},
		{"cloud architect", "claude", engine.RoleArchitect, tmp, true, true},
		{"local architect", "claude-local", engine.RoleArchitect, tmp, true, true},
		{"architect without a process temp dir", "claude", engine.RoleArchitect, "", true, false},
		{"cloud spec check", "claude", engine.RoleSpecCheck, tmp, true, true},
		{"local spec check", "claude-local", engine.RoleSpecCheck, tmp, true, true},
		{"spec check without a process temp dir", "claude", engine.RoleSpecCheck, "", true, false},
		{"cloud spec draft", "claude", engine.RoleSpecDraft, tmp, true, true},
		{"local spec draft", "claude-local", engine.RoleSpecDraft, tmp, true, true},
		{"spec draft without a process temp dir", "claude", engine.RoleSpecDraft, "", true, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var spec claude.Spec
			var hook []string
			r := claudeRunner{
				approval: func(_ context.Context, _ engine.Request, allow []string, _ string) (string, func() []runrec.DeniedCommand, error) {
					hook = slices.Clone(allow)
					return "hook", func() []runrec.DeniedCommand { return nil }, nil
				},
				round: func(_ context.Context, s claude.Spec) (claude.Round, error) {
					spec = s
					return claude.Round{Class: claude.ClassOK}, nil
				},
			}
			if _, err := r.Run(context.Background(), engine.Request{Vendor: tc.vendor, Role: tc.role, ReadOnly: tc.readOnly, Worktree: "/work/tree", TempDir: t.TempDir(), TMPDir: tc.tmp, Brief: "brief"}); err != nil {
				t.Fatal(err)
			}
			if spec.WriteTMP != tc.want {
				t.Fatalf("WriteTMP = %v, want %v", spec.WriteTMP, tc.want)
			}
			if slices.Contains(spec.Allowlist, rules[0]) {
				t.Fatalf("the Spec allowlist holds the grant, which Args adds: %q", spec.Allowlist)
			}
			if got := slices.Contains(hook, rules[0]) && slices.Contains(hook, rules[1]); got != (tc.want && tc.vendor == "claude-local") {
				t.Fatalf("hook allowlist grant = %v for %s: %q", got, tc.vendor, hook)
			}
		})
	}
}

func TestClaudeRunnerGivesOnlyTheReviewerTheTempSlicerWrites(t *testing.T) {
	const tmp = "/state/t/run/role-1"
	for _, vendor := range []string{"claude", "claude-local"} {
		for _, tc := range []struct {
			name, role, tmp string
			readOnly, want  bool
		}{
			{"reviewer", engine.RoleReviewer, tmp, true, true},
			{"without TMPDir", engine.RoleReviewer, "", true, false},
			{"gate", engine.RoleGate, tmp, true, false},
			{"architect", engine.RoleArchitect, tmp, true, false},
			{"spec check", engine.RoleSpecCheck, tmp, true, false},
			{"UI pass", engine.RoleUI, tmp, true, false},
			{"write reviewer", engine.RoleReviewer, tmp, false, false},
		} {
			t.Run(vendor+"/"+tc.name, func(t *testing.T) {
				var spec claude.Spec
				var hook []string
				r := claudeRunner{
					approval: func(_ context.Context, _ engine.Request, allow []string, _ string) (string, func() []runrec.DeniedCommand, error) {
						hook = slices.Clone(allow)
						return "hook", func() []runrec.DeniedCommand { return nil }, nil
					},
					round: func(_ context.Context, s claude.Spec) (claude.Round, error) {
						spec = s
						return claude.Round{Class: claude.ClassOK}, nil
					},
				}
				if _, err := r.Run(context.Background(), engine.Request{Vendor: vendor, Role: tc.role, ReadOnly: tc.readOnly, Worktree: "/work/tree", TempDir: t.TempDir(), TMPDir: tc.tmp, Brief: "brief"}); err != nil {
					t.Fatal(err)
				}
				for _, sub := range []string{"init", "add", "set", "note", "done", "relay-roles"} {
					entry := "Bash(slicer " + sub + "* --root " + tmp + ")"
					if got := slices.Contains(spec.Allowlist, entry); got != tc.want {
						t.Errorf("Spec contains %s = %v, want %v", entry, got, tc.want)
					}
					if got, want := slices.Contains(hook, entry), tc.want && vendor == "claude-local"; got != want {
						t.Errorf("hook contains %s = %v, want %v", entry, got, want)
					}
				}
			})
		}
	}
}

// The temp-dir Python grant (adj 1268, S1130) goes to a read-only reviewer,
// gate, spec check (adj 1390) and spec draft (adj 1391) with a process temp
// dir, on claude or claude-local. The hook allowlist holds it on claude-local.
// The architect, the UI pass and a role with no process temp dir get none.
func TestClaudeRunnerGivesReviewerAndGateTheTempPython(t *testing.T) {
	const tmp = "/state/t/run/role-1"
	const entry = "Bash(python3 -I " + tmp + "/*)"
	for _, vendor := range []string{"claude", "claude-local"} {
		for _, tc := range []struct {
			name, role, tmp string
			readOnly, want  bool
		}{
			{"reviewer", engine.RoleReviewer, tmp, true, true},
			{"without TMPDir", engine.RoleReviewer, "", true, false},
			{"gate", engine.RoleGate, tmp, true, true},
			{"architect", engine.RoleArchitect, tmp, true, false},
			{"spec check", engine.RoleSpecCheck, tmp, true, true},
			{"spec check without TMPDir", engine.RoleSpecCheck, "", true, false},
			{"spec draft", engine.RoleSpecDraft, tmp, true, true},
			{"spec draft without TMPDir", engine.RoleSpecDraft, "", true, false},
			{"UI pass", engine.RoleUI, tmp, true, false},
			{"write reviewer", engine.RoleReviewer, tmp, false, false},
		} {
			t.Run(vendor+"/"+tc.name, func(t *testing.T) {
				var spec claude.Spec
				var hook []string
				r := claudeRunner{
					approval: func(_ context.Context, _ engine.Request, allow []string, _ string) (string, func() []runrec.DeniedCommand, error) {
						hook = slices.Clone(allow)
						return "hook", func() []runrec.DeniedCommand { return nil }, nil
					},
					round: func(_ context.Context, s claude.Spec) (claude.Round, error) {
						spec = s
						return claude.Round{Class: claude.ClassOK}, nil
					},
				}
				if _, err := r.Run(context.Background(), engine.Request{Vendor: vendor, Role: tc.role, ReadOnly: tc.readOnly, Worktree: "/work/tree", TempDir: t.TempDir(), TMPDir: tc.tmp, Brief: "brief"}); err != nil {
					t.Fatal(err)
				}
				if got := slices.Contains(spec.Allowlist, entry); got != tc.want {
					t.Errorf("Spec allowlist contains %s = %v, want %v", entry, got, tc.want)
				}
				if got, want := slices.Contains(hook, entry), tc.want && vendor == "claude-local"; got != want {
					t.Errorf("hook allowlist contains %s = %v, want %v", entry, got, want)
				}
			})
		}
	}
}

// The temp CLI run grant (S1325, adj 1357) goes to a read-only reviewer and gate
// with a process temp dir and a worktree, on claude or claude-local. The hook
// allowlist holds it on claude-local. The architect, the spec check, the UI pass
// and a write reviewer get none.
func TestClaudeRunnerGivesReviewerAndGateTheTempCLIRun(t *testing.T) {
	const tmp = "/state/t/run/role-1"
	const entry = "Bash(HOME=" + tmp + " XDG_CONFIG_HOME=" + tmp + " XDG_STATE_HOME=" + tmp + " go -C /work/tree run ./cmd/* --root " + tmp + ")"
	for _, vendor := range []string{"claude", "claude-local"} {
		for _, tc := range []struct {
			name, role, tmp string
			readOnly, want  bool
		}{
			{"reviewer", engine.RoleReviewer, tmp, true, true},
			{"without TMPDir", engine.RoleReviewer, "", true, false},
			{"gate", engine.RoleGate, tmp, true, true},
			{"architect", engine.RoleArchitect, tmp, true, false},
			{"spec check", engine.RoleSpecCheck, tmp, true, false},
			{"UI pass", engine.RoleUI, tmp, true, false},
			{"write reviewer", engine.RoleReviewer, tmp, false, false},
		} {
			t.Run(vendor+"/"+tc.name, func(t *testing.T) {
				var spec claude.Spec
				var hook []string
				r := claudeRunner{
					approval: func(_ context.Context, _ engine.Request, allow []string, _ string) (string, func() []runrec.DeniedCommand, error) {
						hook = slices.Clone(allow)
						return "hook", func() []runrec.DeniedCommand { return nil }, nil
					},
					round: func(_ context.Context, s claude.Spec) (claude.Round, error) {
						spec = s
						return claude.Round{Class: claude.ClassOK}, nil
					},
				}
				if _, err := r.Run(context.Background(), engine.Request{Vendor: vendor, Role: tc.role, ReadOnly: tc.readOnly, Worktree: "/work/tree", TempDir: t.TempDir(), TMPDir: tc.tmp, Brief: "brief"}); err != nil {
					t.Fatal(err)
				}
				if got := slices.Contains(spec.Allowlist, entry); got != tc.want {
					t.Errorf("Spec allowlist contains %s = %v, want %v", entry, got, tc.want)
				}
				if got, want := slices.Contains(hook, entry), tc.want && vendor == "claude-local"; got != want {
					t.Errorf("hook allowlist contains %s = %v, want %v", entry, got, want)
				}
			})
		}
	}
}

// The temp Go run grant (S1263, adj 1329) goes to a read-only claude or
// claude-local architect, reviewer or gate with a process temp dir. The hook
// allowlist holds it on claude-local. The spec check, the spec draft, the UI pass,
// a role with no process temp dir and a write role get none.
func TestClaudeRunnerGivesTheTempGoRun(t *testing.T) {
	const tmp = "/state/t/run/role-1"
	const entry = "Bash(go run " + tmp + "/probe.go)"
	for _, vendor := range []string{"claude", "claude-local"} {
		for _, tc := range []struct {
			name, role, tmp string
			readOnly, want  bool
		}{
			{"reviewer", engine.RoleReviewer, tmp, true, true},
			{"without TMPDir", engine.RoleReviewer, "", true, false},
			{"gate", engine.RoleGate, tmp, true, true},
			{"architect", engine.RoleArchitect, tmp, true, true},
			{"spec check", engine.RoleSpecCheck, tmp, true, false},
			{"spec draft", engine.RoleSpecDraft, tmp, true, false},
			{"UI pass", engine.RoleUI, tmp, true, false},
			{"write reviewer", engine.RoleReviewer, tmp, false, false},
			{"write gate", engine.RoleGate, tmp, false, false},
			{"write architect", engine.RoleArchitect, tmp, false, false},
		} {
			t.Run(vendor+"/"+tc.name, func(t *testing.T) {
				var spec claude.Spec
				var hook []string
				r := claudeRunner{
					approval: func(_ context.Context, _ engine.Request, allow []string, _ string) (string, func() []runrec.DeniedCommand, error) {
						hook = slices.Clone(allow)
						return "hook", func() []runrec.DeniedCommand { return nil }, nil
					},
					round: func(_ context.Context, s claude.Spec) (claude.Round, error) {
						spec = s
						return claude.Round{Class: claude.ClassOK}, nil
					},
				}
				if _, err := r.Run(context.Background(), engine.Request{Vendor: vendor, Role: tc.role, ReadOnly: tc.readOnly, Worktree: "/work/tree", TempDir: t.TempDir(), TMPDir: tc.tmp, Brief: "brief"}); err != nil {
					t.Fatal(err)
				}
				if got := slices.Contains(spec.Allowlist, entry); got != tc.want {
					t.Errorf("Spec allowlist contains %s = %v, want %v", entry, got, tc.want)
				}
				if got, want := slices.Contains(hook, entry), tc.want && vendor == "claude-local"; got != want {
					t.Errorf("hook allowlist contains %s = %v, want %v", entry, got, want)
				}
			})
		}
	}
}

// The temp-dir copy grant (S668, adj 726) goes to a read-only reviewer, gate
// (S966, adj 982) or architect (S1456, adj 1025) with a process temp dir, on
// claude or claude-local. The hook allowlist holds it on claude-local.
func TestClaudeRunnerGivesTheReviewerGateAndArchitectTheTempCopies(t *testing.T) {
	const tmp = "/state/t/run/role-1"
	const worktree = "/work/tree"
	entries := engine.ReviewerTempCopies(worktree, tmp)
	if len(entries) == 0 {
		t.Fatal("no copy entries, so the table proves nothing")
	}
	for _, vendor := range []string{"claude", "claude-local"} {
		for _, tc := range []struct {
			name, role, tmp string
			readOnly, want  bool
		}{
			{"reviewer", engine.RoleReviewer, tmp, true, true},
			{"without TMPDir", engine.RoleReviewer, "", true, false},
			{"gate", engine.RoleGate, tmp, true, true},
			{"write gate", engine.RoleGate, tmp, false, false},
			{"architect", engine.RoleArchitect, tmp, true, true},
			{"write architect", engine.RoleArchitect, tmp, false, false},
			{"spec check", engine.RoleSpecCheck, tmp, true, false},
			{"UI pass", engine.RoleUI, tmp, true, false},
			{"write reviewer", engine.RoleReviewer, tmp, false, false},
		} {
			t.Run(vendor+"/"+tc.name, func(t *testing.T) {
				var spec claude.Spec
				var hook []string
				r := claudeRunner{
					approval: func(_ context.Context, _ engine.Request, allow []string, _ string) (string, func() []runrec.DeniedCommand, error) {
						hook = slices.Clone(allow)
						return "hook", func() []runrec.DeniedCommand { return nil }, nil
					},
					round: func(_ context.Context, s claude.Spec) (claude.Round, error) {
						spec = s
						return claude.Round{Class: claude.ClassOK}, nil
					},
				}
				if _, err := r.Run(context.Background(), engine.Request{Vendor: vendor, Role: tc.role, ReadOnly: tc.readOnly, Worktree: worktree, TempDir: t.TempDir(), TMPDir: tc.tmp, Brief: "brief"}); err != nil {
					t.Fatal(err)
				}
				for _, entry := range entries {
					if got := slices.Contains(spec.Allowlist, entry); got != tc.want {
						t.Errorf("Spec contains %s = %v, want %v", entry, got, tc.want)
					}
					if got, want := slices.Contains(hook, entry), tc.want && vendor == "claude-local"; got != want {
						t.Errorf("hook contains %s = %v, want %v", entry, got, want)
					}
				}
			})
		}
	}
}

// The compare grant (S1243, owner decision of 2026-12-11) goes to a read-only
// reviewer with a run refs dir, on claude or claude-local. The hook allowlist
// holds it on claude-local. No other role, and no reviewer without a refs dir,
// gets it.
func TestClaudeRunnerGivesTheReviewerTheRefsCompare(t *testing.T) {
	const refs = "/state/t/run/refs"
	const worktree = "/work/tree"
	entries := []string{"Bash(cmp " + refs + "/* " + worktree + "/*)", "Bash(diff " + refs + "/* " + worktree + "/*)"}
	for _, vendor := range []string{"claude", "claude-local"} {
		for _, tc := range []struct {
			name, role string
			refsDir    string
			readOnly   bool
			want       bool
		}{
			{"reviewer", engine.RoleReviewer, refs, true, true},
			{"without RefsDir", engine.RoleReviewer, "", true, false},
			{"write reviewer", engine.RoleReviewer, refs, false, false},
			{"gate", engine.RoleGate, refs, true, false},
			{"architect", engine.RoleArchitect, refs, true, false},
			{"implementer", engine.RoleImplementer, refs, false, false},
		} {
			t.Run(vendor+"/"+tc.name, func(t *testing.T) {
				var spec claude.Spec
				var hook []string
				r := claudeRunner{
					approval: func(_ context.Context, _ engine.Request, allow []string, _ string) (string, func() []runrec.DeniedCommand, error) {
						hook = slices.Clone(allow)
						return "hook", func() []runrec.DeniedCommand { return nil }, nil
					},
					round: func(_ context.Context, s claude.Spec) (claude.Round, error) {
						spec = s
						return claude.Round{Class: claude.ClassOK}, nil
					},
				}
				req := engine.Request{Vendor: vendor, Role: tc.role, ReadOnly: tc.readOnly, Worktree: worktree, TempDir: t.TempDir(), RefsDir: tc.refsDir, Brief: "brief"}
				if _, err := r.Run(context.Background(), req); err != nil {
					t.Fatal(err)
				}
				for _, entry := range entries {
					if got := slices.Contains(spec.Allowlist, entry); got != tc.want {
						t.Errorf("Spec contains %s = %v, want %v", entry, got, tc.want)
					}
					if got, want := slices.Contains(hook, entry), tc.want && vendor == "claude-local"; got != want {
						t.Errorf("hook contains %s = %v, want %v", entry, got, want)
					}
				}
			})
		}
	}
}

// TestClaudeRunnerListsRefsDirs (S1262, adj 1328; S1346, adj 1364): a Claude
// round with a refs dir gets exact ls entries for the dir and each real directory
// under it, at any depth, on claude and claude-local, for a read-only reviewer and
// a write implementer. A file and a directory whose name holds a comma get none,
// and a round without a refs dir gets none. The hook allowlist holds them wherever
// the round has a hook.
func TestClaudeRunnerListsRefsDirs(t *testing.T) {
	refs := t.TempDir()
	for _, rel := range []string{"python-ref/src/ids.py", "top.txt", "a,b/x.txt"} {
		path := filepath.Join(refs, rel)
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte("x\n"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	const worktree = "/work/tree"
	entries := []string{"Bash(ls " + refs + ")", "Bash(ls " + filepath.Join(refs, "python-ref") + ")", "Bash(ls " + filepath.Join(refs, "python-ref", "src") + ")"}
	lsEntries := func(list []string) []string {
		var out []string
		for _, entry := range list {
			if strings.HasPrefix(entry, "Bash(ls ") {
				out = append(out, entry)
			}
		}
		return out
	}
	for _, vendor := range []string{"claude", "claude-local"} {
		for _, tc := range []struct {
			name, role string
			refsDir    string
			readOnly   bool
			want       bool
		}{
			{"reviewer", engine.RoleReviewer, refs, true, true},
			{"write implementer", engine.RoleImplementer, refs, false, true},
			{"without RefsDir", engine.RoleImplementer, "", false, false},
		} {
			t.Run(vendor+"/"+tc.name, func(t *testing.T) {
				var spec claude.Spec
				var hook []string
				r := claudeRunner{
					approval: func(_ context.Context, _ engine.Request, allow []string, _ string) (string, func() []runrec.DeniedCommand, error) {
						hook = lsEntries(allow)
						return "hook", func() []runrec.DeniedCommand { return nil }, nil
					},
					round: func(_ context.Context, s claude.Spec) (claude.Round, error) {
						spec = s
						return claude.Round{Class: claude.ClassOK}, nil
					},
				}
				req := engine.Request{Vendor: vendor, Role: tc.role, ReadOnly: tc.readOnly, Worktree: worktree, TempDir: t.TempDir(), RefsDir: tc.refsDir, Brief: "brief"}
				if _, err := r.Run(context.Background(), req); err != nil {
					t.Fatal(err)
				}
				var want []string
				if tc.want {
					want = entries
				}
				if got := lsEntries(spec.Allowlist); !slices.Equal(got, want) {
					t.Errorf("Spec ls entries = %q, want %q", got, want)
				}
				var hookWant []string
				if tc.want && (vendor == "claude-local" || !tc.readOnly) {
					hookWant = entries
				}
				if !slices.Equal(hook, hookWant) {
					t.Errorf("hook ls entries = %q, want %q", hook, hookWant)
				}
			})
		}
	}
}

// cloudLauncher installs a fake cloud claude that records its argv, waits for
// the release file when one is named, then prints one result. It uses shell
// builtins only, because PATH holds nothing but its directory.
func cloudLauncher(t *testing.T, exit int) (capture, release string) {
	t.Helper()
	dir := t.TempDir()
	capture, release = filepath.Join(dir, "args"), filepath.Join(dir, "release")
	script := "#!/bin/sh\nprintf '%s\\n' \"$@\" > \"$ORK_CAPTURE\"\nwhile [ -n \"$ORK_RELEASE\" ] && [ ! -e \"$ORK_RELEASE\" ]; do :; done\n" +
		`printf '%s\n' '{"type":"result","subtype":"success","is_error":false,"result":"report","session_id":"cloud"}'` + "\nexit " + fmt.Sprint(exit) + "\n"
	if err := os.WriteFile(filepath.Join(dir, "claude"), []byte(script), 0700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir)
	t.Setenv("ORK_CAPTURE", capture)
	t.Setenv("ORK_RELEASE", release)
	// A failed test must not leave the launcher spinning.
	t.Cleanup(func() { _ = os.WriteFile(release, []byte("go"), 0600) })
	return capture, release
}

// hookToken reads the approval session token from the --settings the cloud
// launcher received, failing when the argv carries no hook.
func hookToken(t *testing.T, capture string) string {
	t.Helper()
	b, err := os.ReadFile(capture)
	if err != nil {
		t.Fatal(err)
	}
	actual := strings.Split(strings.TrimSuffix(string(b), "\n"), "\n")
	i := slices.Index(actual, "--settings")
	if i < 0 || i+1 >= len(actual) || !strings.Contains(actual[i+1], "hook pretool --socket") {
		t.Fatalf("cloud write argv carries no approval hook: %q", actual)
	}
	var settings struct {
		Hooks struct {
			PreToolUse []struct {
				Hooks []struct{ Command string }
			}
		}
	}
	if err := json.Unmarshal([]byte(actual[i+1]), &settings); err != nil || len(settings.Hooks.PreToolUse) != 1 || len(settings.Hooks.PreToolUse[0].Hooks) != 1 {
		t.Fatalf("hook settings %q: %v", actual[i+1], err)
	}
	words := strings.Fields(settings.Hooks.PreToolUse[0].Hooks[0].Command)
	return strings.Trim(words[len(words)-1], "'")
}

func waitFile(t *testing.T, path string) {
	t.Helper()
	until := time.Now().Add(testWait)
	for time.Now().Before(until) {
		if b, err := os.ReadFile(path); err == nil && len(b) > 0 {
			return
		}
		time.Sleep(time.Millisecond)
	}
	t.Fatalf("%s was not written", path)
}

// The real dispatcher binds a cloud write role to the one approval policy
// (owner answer launch.cloud-remove-paths, 2026-11-18): removals inside the
// worktree pass and every removal outside it, by a relative path, an absolute
// path or a symlink inside the worktree, is denied.
func TestCloudRunnerRemovalApproval(t *testing.T) {
	d, _, p := runDaemon(t, nil)
	d.runs.deps.Runner = nil
	root := t.TempDir()
	outside := t.TempDir()
	if err := os.Symlink(outside, filepath.Join(root, "link")); err != nil {
		t.Fatal(err)
	}
	capture, release := cloudLauncher(t, 0)
	allow, err := engine.ImplementerPreset("go", "")
	if err != nil {
		t.Fatal(err)
	}
	req := engine.Request{Vendor: "claude", Role: engine.RoleImplementer, Worktree: root, TempDir: t.TempDir(), Brief: "brief", Allowlist: allow}
	done := make(chan error, 1)
	go func() { _, err := d.runDeps(p).Runner.Run(context.Background(), req); done <- err }()
	waitFile(t, capture)
	token := hookToken(t, capture)
	for _, tc := range []struct {
		command, want string
	}{
		// An ordinary removal is left to the CLI's allowlist (defer).
		{"git rm cmd/ork/start_unix.go", claude.DecisionDefer},
		{"rm tests/x.py.tail", claude.DecisionDefer},
		{"rm " + filepath.Join(root, "a.go"), claude.DecisionDefer},
		{"git -C " + root + " rm f", claude.DecisionDefer},
		{"rm ../other/file", "deny"},
		{"rm " + filepath.Join(outside, "file"), "deny"},
		{"rm " + filepath.Join(root, "link", "file"), "deny"},
		{"git -C /elsewhere rm f", "deny"},
		{"rm -rf tests", "deny"},
		{"rm ~/x", "deny"},
		{"rm $HOME/x", "deny"},
	} {
		got, err := approvalRequest(d, context.Background(), ApprovalParams{Session: token, Call: claude.ToolCall{ToolName: "Bash", CWD: root, ToolInput: json.RawMessage(`{"command":` + quoteJSON(tc.command) + `}`)}})
		if err != nil {
			t.Fatal(err)
		}
		if got.Decision != tc.want {
			t.Errorf("%s: %+v, want %s", tc.command, got, tc.want)
		}
	}
	if err := os.WriteFile(release, []byte("go"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := <-done; err != nil {
		t.Fatal(err)
	}
}

// The cloud hook covers paths and recursive rm only (owner answers
// launch.cloud-hook-scope and launch.cloud-hook-passthrough): the same session
// as a claude-local role would cap the implementer's Read and turn an
// uncovered call into an owner question. A cloud role gets neither: the hook
// defers every call it does not deny, with no owner question and no counted
// denial, so the CLI's own allowlist decides.
func TestCloudRunnerHookIsPathsOnly(t *testing.T) {
	for _, vendor := range []string{"claude", "claude-local"} {
		t.Run(vendor, func(t *testing.T) {
			d, req := approvalRun(t)
			req.Vendor = vendor
			req.Allowlist = []string{"Read", "Bash(git status*)"}
			long := filepath.Join(req.Worktree, "long.go")
			if err := os.WriteFile(long, []byte(strings.Repeat("line\n", 600)), 0o600); err != nil {
				t.Fatal(err)
			}
			var token string
			runner := claudeRunner{approval: d.prepareApproval, round: func(_ context.Context, s claude.Spec) (claude.Round, error) {
				words := strings.Fields(s.HookCommand)
				token = strings.Trim(words[len(words)-1], "'")
				// A 600-line Read: deferred for cloud, capped at 150 lines for claude-local.
				want := map[string]string{"claude": claude.DecisionDefer, "claude-local": "deny"}[vendor]
				got, err := approvalRequest(d, context.Background(), ApprovalParams{Session: token, Call: claude.ToolCall{ToolName: "Read", ToolInput: json.RawMessage(`{"file_path":` + quoteJSON(long) + `}`)}})
				if err != nil || got.Decision != want {
					return claude.Round{}, fmt.Errorf("%s Read: %+v, %v; want %s", vendor, got, err, want)
				}
				if vendor == "claude" {
					// A call outside the allowlist, a Bash command and a tool, is
					// deferred: neither denied nor turned into an owner question.
					for _, call := range []claude.ToolCall{
						{ToolName: "Bash", ToolInput: json.RawMessage(`{"command":"make test"}`)},
						{ToolName: "TodoWrite", ToolInput: json.RawMessage(`{"todos":[]}`)},
					} {
						got, err := approvalRequest(d, context.Background(), ApprovalParams{Session: token, Call: call})
						if err != nil || got.Decision != claude.DecisionDefer {
							return claude.Round{}, fmt.Errorf("%s: %+v, %v; want defer", call.ToolName, got, err)
						}
					}
				}
				return claude.Round{Class: claude.ClassOK}, nil
			}}
			got, err := runner.Run(context.Background(), req)
			if err != nil {
				t.Fatal(err)
			}
			// The cloud role's Read and uncovered calls were deferred, so no
			// denial is counted; the claude-local Read was denied once.
			wantDenials := map[string]int{"claude": 0, "claude-local": 1}[vendor]
			if got.ApprovalDenials != wantDenials {
				t.Fatalf("hook denials = %d (%+v), want %d", got.ApprovalDenials, got.Denials, wantDenials)
			}
		})
	}
}

func TestCloudRunnerApprovalSessionClosesOnError(t *testing.T) {
	d, _, p := runDaemon(t, nil)
	d.runs.deps.Runner = nil
	capture, _ := cloudLauncher(t, 1)
	t.Setenv("ORK_RELEASE", "")
	req := engine.Request{Vendor: "claude", Role: engine.RoleImplementer, Worktree: t.TempDir(), TempDir: t.TempDir(), Brief: "brief", Allowlist: []string{"Bash(git status*)"}}
	d.runDeps(p).Runner.Run(context.Background(), req) // the round fails; the error is not the point
	token := hookToken(t, capture)
	got, err := approvalRequest(d, context.Background(), ApprovalParams{Session: token, Call: claude.ToolCall{ToolName: "Bash", ToolInput: json.RawMessage(`{"command":"git status"}`)}})
	if err != nil || got.Decision != "deny" || !strings.Contains(got.Reason, "no longer active") {
		t.Fatalf("hook session after a failed round: %+v, %v", got, err)
	}
	d.runs.mu.Lock()
	left := len(d.runs.approvals)
	d.runs.mu.Unlock()
	if left != 0 {
		t.Fatalf("%d approval sessions remain after the round", left)
	}
}

func TestCloudRunnerStopsWhenApprovalSetupFails(t *testing.T) {
	setup := errors.New("no executable")
	rounds := 0
	r := claudeRunner{
		approval: func(context.Context, engine.Request, []string, string) (string, func() []runrec.DeniedCommand, error) {
			return "", nil, setup
		},
		round: func(context.Context, claude.Spec) (claude.Round, error) {
			rounds++
			return claude.Round{Class: claude.ClassOK}, nil
		},
	}
	_, err := r.Run(context.Background(), engine.Request{Vendor: "claude", Role: engine.RoleImplementer, Worktree: t.TempDir(), Brief: "brief", Allowlist: []string{"Read"}})
	if !errors.Is(err, setup) || rounds != 0 {
		t.Fatalf("err = %v, rounds = %d; want the setup error and no launch", err, rounds)
	}
}

// A cloud read-only role never ran the hook and still does not.
func TestCloudRunnerReadOnlyRoleHasNoApprovalHook(t *testing.T) {
	var got claude.Spec
	r := claudeRunner{
		approval: func(context.Context, engine.Request, []string, string) (string, func() []runrec.DeniedCommand, error) {
			return "hook", func() []runrec.DeniedCommand { return nil }, nil
		},
		round: func(_ context.Context, s claude.Spec) (claude.Round, error) {
			got = s
			return claude.Round{Class: claude.ClassOK}, nil
		},
	}
	if _, err := r.Run(context.Background(), engine.Request{Vendor: "claude", Role: engine.RoleReviewer, ReadOnly: true, Worktree: t.TempDir(), Brief: "brief"}); err != nil {
		t.Fatal(err)
	}
	if got.HookCommand != "" {
		t.Fatalf("cloud read-only role got hook %q", got.HookCommand)
	}
}

func TestClaudeContextReachesEngine(t *testing.T) {
	got := 0
	r := claudeRunner{round: func(_ context.Context, s claude.Spec) (claude.Round, error) {
		ev, err := claude.ParseLine([]byte(`{"type":"assistant","message":{"usage":{"input_tokens":1,"cache_read_input_tokens":70000}}}`))
		if err != nil {
			t.Fatal(err)
		}
		s.OnEvent(ev)
		return claude.Round{Class: claude.ClassOK}, nil
	}}
	_, err := r.Run(context.Background(), engine.Request{Vendor: "claude-local", Brief: "brief", OnContext: func(n int) { got = n }})
	if err != nil {
		t.Fatal(err)
	}
	if got != 70001 {
		t.Fatalf("engine context = %d, want 70001", got)
	}
}

func TestInterruptedClaudeLocalKeepsObservedInput(t *testing.T) {
	r := claudeRunner{round: func(_ context.Context, s claude.Spec) (claude.Round, error) {
		ev, err := claude.ParseLine([]byte(`{"type":"assistant","message":{"usage":{"input_tokens":1,"cache_read_input_tokens":70000}}}`))
		if err != nil {
			t.Fatal(err)
		}
		s.OnEvent(ev)
		return claude.Round{}, context.Canceled
	}}
	got, _ := r.Run(context.Background(), engine.Request{Vendor: "claude-local", Brief: "brief"})
	if got.Tokens != 70001 {
		t.Fatalf("interrupted usage = %d, want 70001", got.Tokens)
	}
}

// S1240, adj 962: a claude-local assistant message that streams more than
// 64 KB of text ends its session, and the result is an error exit with the
// stream cap reason. A usage start begins a new message and resets the count;
// a cloud claude stream is not capped.
func TestLocalStreamCapEndsTheSession(t *testing.T) {
	chunk := strings.Repeat("x", 1024)
	for _, tc := range []struct {
		name     string
		vendor   string
		messages []int
		capped   bool
	}{
		{"over", "claude-local", []int{65537}, true},
		{"at", "claude-local", []int{65536}, false},
		{"new-message-resets", "claude-local", []int{40000, 40000}, false},
		{"cloud", "claude", []int{2 * 65537}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ended := false
			r := claudeRunner{round: func(ctx context.Context, s claude.Spec) (claude.Round, error) {
				for _, n := range tc.messages {
					s.OnEvent(claude.Event{Kind: claude.EventUsage, UsageStart: true})
					for ; n > 0; n -= len(chunk) {
						s.OnEvent(claude.Event{Kind: claude.EventTextDelta, Text: chunk[:min(n, len(chunk))]})
					}
				}
				if ended = ctx.Err() != nil; ended {
					return claude.Round{Class: claude.ClassUnclassified}, ctx.Err()
				}
				return claude.Round{Class: claude.ClassOK, Report: "report"}, nil
			}}
			got, err := r.Run(context.Background(), engine.Request{Vendor: tc.vendor, Role: engine.RoleImplementer, Brief: "brief", TempDir: t.TempDir()})
			if ended != tc.capped {
				t.Fatalf("session ended = %t, want %t", ended, tc.capped)
			}
			if !tc.capped {
				if err != nil || got.Exit != engine.ExitOK {
					t.Fatalf("exit %q, err %v; want ok", got.Exit, err)
				}
				return
			}
			if err != nil || got.Exit != engine.ExitError || got.Reason != "local message streamed over 64 KB" {
				t.Fatalf("exit %q reason %q err %v; want an error exit with the stream cap reason", got.Exit, got.Reason, err)
			}
		})
	}
}

// exitTailLauncher installs a fake claude with the given shell body. It uses
// shell builtins only, because PATH holds nothing but its directory (S1218).
func exitTailLauncher(t *testing.T, body string) {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "claude"), []byte("#!/bin/sh\n"+body), 0700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir)
}

// exitTailRequest is a cloud claude implementer round in its own worktree.
func exitTailRequest(t *testing.T) engine.Request {
	return engine.Request{Vendor: "claude", Role: engine.RoleImplementer, Brief: "brief", Worktree: t.TempDir(), Allowlist: []string{"Read"}}
}

const streamedText = `{"type":"stream_event","event":{"type":"content_block_delta","index":0,"delta":{"type":"text_delta","text":"streamed words"}},"session_id":"s"}`

// S1218: a round that exits 1 keeps the end of its stderr and its stream tail,
// stderr first; an ok round keeps none.
func TestClaudeRunnerKeepsTheExitTailOfAFailedRound(t *testing.T) {
	exitTailLauncher(t, "printf '%s\\n' 'boom on stderr' >&2\nprintf '%s\\n' '"+streamedText+"'\nexit 1\n")
	got, err := (claudeRunner{fixtureDir: t.TempDir()}).Run(context.Background(), exitTailRequest(t))
	if err != nil || got.Exit == engine.ExitOK {
		t.Fatalf("exit %q, err %v; want a failed round", got.Exit, err)
	}
	stderr, tail := strings.Index(got.ExitTail, "boom on stderr"), strings.Index(got.ExitTail, "streamed words")
	if stderr < 0 || tail < 0 || stderr > tail {
		t.Fatalf("exit tail %q, want stderr then the stream tail", got.ExitTail)
	}
	if !strings.HasPrefix(got.ExitTail, "stderr:\n") || !strings.Contains(got.ExitTail, "stream tail:\n") {
		t.Fatalf("exit tail %q, want the stderr: and stream tail: labels", got.ExitTail)
	}

	exitTailLauncher(t, "printf '%s\\n' 'note on stderr' >&2\nprintf '%s\\n' '"+streamedText+"'\n"+
		`printf '%s\n' '{"type":"result","subtype":"success","is_error":false,"result":"report","session_id":"s"}'`+"\nexit 0\n")
	ok, err := (claudeRunner{fixtureDir: t.TempDir()}).Run(context.Background(), exitTailRequest(t))
	if err != nil || ok.Exit != engine.ExitOK || ok.ExitTail != "" {
		t.Fatalf("ok round: exit %q, exit tail %q, err %v; want ok with no exit tail", ok.Exit, ok.ExitTail, err)
	}
}

// S1218: a round cancelled through its context, as the fresh-session path
// ends one, keeps what it wrote to stderr.
func TestClaudeRunnerKeepsTheExitTailOfACancelledRound(t *testing.T) {
	mark := filepath.Join(t.TempDir(), "mark")
	t.Setenv("ORK_MARK", mark)
	exitTailLauncher(t, "printf '%s\\n' 'stuck on stderr' >&2\nprintf 'x' > \"$ORK_MARK\"\nwhile :; do :; done\n")
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go func() { waitFile(t, mark); cancel() }()
	got, err := (claudeRunner{fixtureDir: t.TempDir()}).Run(ctx, exitTailRequest(t))
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("err %v, want a cancelled round", err)
	}
	if !strings.Contains(got.ExitTail, "stuck on stderr") {
		t.Fatalf("exit tail %q, want the stderr of the cancelled round", got.ExitTail)
	}
}

// S1268: a part that is empty after trimming is written as (empty).
func TestExitTailMarksEmptyParts(t *testing.T) {
	for _, tc := range []struct {
		name   string
		stderr []byte
		tail   string
		want   string
	}{
		{"both empty", nil, "", "stderr:\n(empty)\n\nstream tail:\n(empty)\n"},
		{"stderr only", []byte("boom\n"), "", "stderr:\nboom\n\nstream tail:\n(empty)\n"},
		{"tail only", nil, "last words\n", "stderr:\n(empty)\n\nstream tail:\nlast words\n"},
		{"newlines only", []byte("\n\n"), "\n", "stderr:\n(empty)\n\nstream tail:\n(empty)\n"},
	} {
		if got := exitTail(tc.stderr, tc.tail, nil); got != tc.want {
			t.Errorf("%s: exitTail = %q, want %q", tc.name, got, tc.want)
		}
	}
}

// S1268: parts with text are written as before.
// ork:passes-on-base
func TestExitTailKeepsFullParts(t *testing.T) {
	const want = "stderr:\nerr\n\nstream tail:\ntail\n"
	if got := exitTail([]byte("err\n"), "tail\n", nil); got != want {
		t.Fatalf("exitTail = %q, want %q", got, want)
	}
}

// S1218: a secret env value is redacted, and stderr is cut to its last 4,096
// bytes at a rune start.
func TestExitTailIsRedactedAndBounded(t *testing.T) {
	const secret = "s3cr3t-token-value"
	env := []string{"ORK_TEST_TOKEN=" + secret, "PLAIN=" + "not-a-secret-value"}
	exitTailLauncher(t, "printf '%s\\n' 'leaked "+secret+" and not-a-secret-value' >&2\nexit 1\n")
	got, _ := (claudeRunner{fixtureDir: t.TempDir(), env: env}).Run(context.Background(), exitTailRequest(t))
	if strings.Contains(got.ExitTail, secret) || !strings.Contains(got.ExitTail, "leaked [redacted] and not-a-secret-value") {
		t.Fatalf("exit tail %q, want the token value redacted and the plain value kept", got.ExitTail)
	}

	// 100 KB of stderr: an "é" (2 bytes) straddles the 4,096-byte cut, so the
	// cut must move past its continuation byte.
	big := strings.Repeat("a", 100*1024-4096) + "é" + strings.Repeat("b", 4095)
	r := claudeRunner{fixtureDir: t.TempDir(), round: func(context.Context, claude.Spec) (claude.Round, error) {
		return claude.Round{Class: claude.ClassUnclassified, Stderr: []byte(big)}, nil
	}}
	got, err := r.Run(context.Background(), exitTailRequest(t))
	if err != nil {
		t.Fatal(err)
	}
	head, _, ok := strings.Cut(got.ExitTail, "stream tail:")
	if !ok {
		t.Fatalf("exit tail %q has no stream tail label", got.ExitTail)
	}
	kept := strings.TrimSuffix(strings.TrimPrefix(head, "stderr:\n"), "\n\n")
	if kept != strings.Repeat("b", 4095) {
		t.Fatalf("kept %d bytes of stderr starting %q, want the last 4,095 bytes after the cut rune", len(kept), kept[:min(len(kept), 8)])
	}

	// A secret that straddles the cut is redacted before the cut, so no part of
	// it is kept.
	straddle := "x" + secret + strings.Repeat("c", 4096-len(secret)/2)
	r = claudeRunner{env: env, round: func(context.Context, claude.Spec) (claude.Round, error) {
		return claude.Round{Class: claude.ClassUnclassified, Stderr: []byte(straddle)}, nil
	}}
	got, _ = r.Run(context.Background(), exitTailRequest(t))
	if strings.Contains(got.ExitTail, secret[len(secret)/2:]) {
		t.Fatalf("exit tail %q keeps the end of a secret cut at the bound", got.ExitTail)
	}

	// A secret further back, followed by later copies that redaction shortens,
	// is redacted too: no fragment of it moves into the kept bytes (reviewer-1
	// probe, fix round 1).
	const long = "ABCDEFGHIJKLMNOPQRSTUVWXYZ0123"
	back := "head" + long + strings.Repeat("z", 4126-20-90) + strings.Repeat(long, 3)
	r = claudeRunner{env: []string{"ORK_LONG_TOKEN=" + long}, round: func(context.Context, claude.Spec) (claude.Round, error) {
		return claude.Round{Class: claude.ClassUnclassified, Stderr: []byte(back)}, nil
	}}
	got, _ = r.Run(context.Background(), exitTailRequest(t))
	if strings.Contains(got.ExitTail, long[10:]) {
		t.Fatalf("exit tail keeps the secret fragment %q (exit tail len %d)", long[10:], len(got.ExitTail))
	}
}

func TestClaudeProgressPermissionIsOneAbsoluteFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "notes[1]", "progress-run-reviewer.md")
	var args []string
	r := claudeRunner{round: func(_ context.Context, s claude.Spec) (claude.Round, error) {
		var err error
		args, err = s.Args()
		// Without a role temp directory the file still exists during the round.
		if _, statErr := os.Stat(s.SystemPromptFile); statErr != nil {
			t.Errorf("system prompt file during the round: %v", statErr)
		}
		return claude.Round{Class: claude.ClassOK}, err
	}}
	_, err := r.Run(context.Background(), engine.Request{Vendor: "claude-local", Brief: "brief", ReadOnly: true, ProgressFile: path, Allowlist: []string{"Write"}})
	if err != nil {
		t.Fatal(err)
	}
	if i := slices.Index(args, "--tools"); i < 0 || args[i+1] != "Read,Grep,Glob,Edit,Write,Bash" {
		t.Fatalf("a read-only role with a progress note needs Edit and Write: %q", args)
	}
	escaped := strings.ReplaceAll(strings.ReplaceAll(path, "[", `\[`), "]", `\]`)
	want := localReadOnlyTools + ",Edit(/" + escaped + ")"
	i := slices.Index(args, "--allowedTools")
	if i < 0 || args[i+1] != want {
		t.Fatalf("scoped progress permissions: %q, want %q", args, want)
	}
	i = slices.Index(args, "--add-dir")
	if i < 0 || args[i+1] != filepath.Dir(path) {
		t.Fatalf("missing progress working directory: %q", args)
	}
}

// A claude-local UI pass also gets the write rule for its temp dir (S667).
func TestClaudeReadOnlyRoleArguments(t *testing.T) {
	for _, role := range []string{engine.RoleReviewer, engine.RoleGate, engine.RoleArchitect, engine.RoleSpecCheck, engine.RoleSpecDraft, engine.RoleUI} {
		for _, vendor := range []string{"claude-local", "claude"} {
			t.Run(role+"/"+vendor, func(t *testing.T) {
				perm, err := engine.ResolvePermission(registry.Project{}, role)
				if err != nil {
					t.Fatal(err)
				}
				temp := t.TempDir()
				r := claudeRunner{round: func(_ context.Context, s claude.Spec) (claude.Round, error) {
					got, err := s.Args()
					if err != nil {
						t.Fatal(err)
					}
					want := []string{"-p", "--output-format", "stream-json", "--verbose", "--include-partial-messages"}
					readOnly := localReadOnlyTools
					if role == engine.RoleReviewer || role == engine.RoleGate {
						// With no worktree, only the plain check-ignore entry stays (S1041);
						// python3 -m unittest takes no pin (S1098).
						readOnly += ",Bash(git check-ignore*),Bash(python3 -m unittest*)"
					}
					if role == engine.RoleSpecCheck {
						// A spec check may run git --version (S1133) and, with no worktree, only the plain git worktree list (S1513).
						readOnly += ",Bash(git --version),Bash(git worktree list*)"
					}
					if role == engine.RoleSpecCheck || role == engine.RoleSpecDraft {
						// A spec check and a spec draft may run the tracker reads (S2176).
						readOnly += "," + strings.Join(engine.SpecTrackerReads(), ",")
					}
					if vendor == "claude-local" {
						tools, slash := "Read,Grep,Glob,Bash", []string{"--disable-slash-commands"}
						allow, addDir := readOnly, []string(nil)
						if role == engine.RoleUI {
							// A UI pass loads skills (brief.go), so it keeps Skill,
							// and it may write its temp dir (S667).
							tools, slash = "Read,Grep,Glob,Edit,Write,Bash,Skill", nil
							addDir = []string{"--add-dir", temp}
							allow = localReadOnlyTools + ",Skill,Edit(/" + temp + "/**),Write(/" + temp + "/**)"
						}
						want = append(want, "--system-prompt-file", filepath.Join(temp, "local-system.md"), "--tools", tools)
						want = append(want, slash...)
						want = append(want, addDir...)
						want = append(want, "--allowedTools", allow, "--permission-prompts", "none")
						want = append(want, "--permission-mode", "manual", "--settings", claude.HookSettings(""))
					} else if role == engine.RoleUI {
						// A cloud UI pass has no plan mode: a read-only allowlist plus
						// a write rule for its temp dir, and no other call (S369).
						// It keeps Skill and the slash commands (S382, adj 408).
						want = append(want, "--disallowedTools", "WebFetch,WebSearch,Task,Agent,NotebookEdit",
							"--add-dir", temp,
							"--allowedTools", localReadOnlyTools+",Skill,Edit(/"+temp+"/**),Write(/"+temp+"/**)",
							"--permission-prompts", "none")
					} else {
						want = append(want, "--disallowedTools", "WebFetch,WebSearch,Task,Agent,NotebookEdit,Skill", "--disable-slash-commands",
							"--allowedTools", readOnly, "--permission-prompts", "none")
					}
					want = append(want, "review")
					if !reflect.DeepEqual(got, want) {
						t.Fatalf("role %s argv: got %q; want %q", role, got, want)
					}
					return claude.Round{Class: claude.ClassOK}, nil
				}}
				_, err = r.Run(context.Background(), engine.Request{Role: role, Vendor: vendor, Brief: "review", TempDir: temp, ReadOnly: perm.ReadOnly, Allowlist: []string{"Edit", "Write", "Bash(git *)"}})
				if err != nil {
					t.Fatal(err)
				}
			})
		}
	}
}

func TestLocalDispatcherDoesNotInheritCloudVendorEnv(t *testing.T) {
	for _, vendor := range []string{"claude-local", "codex-local", "grok-local"} {
		t.Run(vendor, func(t *testing.T) {
			d, _, p := runDaemon(t, nil)
			d.runs.deps.Runner = nil
			dir := localLaunchers(t)
			t.Setenv("ORK_CAPTURE", filepath.Join(dir, "args"))
			capture := filepath.Join(dir, "env")
			t.Setenv("ORK_ENV_CAPTURE", capture)
			t.Setenv("ORK_CLOUD_ONLY", "daemon")
			p.VendorEnv = map[string]map[string]string{strings.TrimSuffix(vendor, "-local"): {"ORK_CLOUD_ONLY": "cloud override"}}
			_, err := d.runDeps(p).Runner.Run(context.Background(), engine.Request{Vendor: vendor, Brief: "brief", Worktree: dir, ReadOnly: true})
			if err != nil {
				t.Fatalf("local run: %v", err)
			}
			b, err := os.ReadFile(capture)
			if err != nil || string(b) != "daemon\n" {
				t.Fatalf("local environment: %q, %v", b, err)
			}
		})
	}
}

func TestLocalDispatcherSavesFixturesUnderLocalIdentity(t *testing.T) {
	for _, vendor := range []string{"claude-local", "codex-local", "grok-local"} {
		t.Run(vendor, func(t *testing.T) {
			d, _, p := runDaemon(t, nil)
			d.runs.deps.Runner = nil
			dir := localLaunchers(t)
			if err := os.WriteFile(filepath.Join(dir, vendor), []byte("#!/bin/sh\nprintf 'unclassified local failure\\n'\nexit 1\n"), 0700); err != nil {
				t.Fatal(err)
			}
			_, _ = d.runDeps(p).Runner.Run(context.Background(), engine.Request{Vendor: vendor, Brief: "brief", Worktree: dir, ReadOnly: true})
			entries, err := os.ReadDir(filepath.Join(d.cfg.Paths.Dir, "fixtures", vendor))
			if err != nil || len(entries) == 0 {
				t.Fatalf("local fixture candidates missing: %v", err)
			}
		})
	}
}

func TestLocalVendorSupportAndOwnerMarks(t *testing.T) {
	for _, vendor := range []string{"claude-local", "codex-local", "grok-local"} {
		t.Run(vendor+"/support", func(t *testing.T) {
			if !supportsVendor(vendor) {
				t.Fatalf("unsupported local vendor %s", vendor)
			}
		})
		t.Run(vendor+"/mark", func(t *testing.T) {
			d, _, _ := runDaemon(t, nil)
			got, err := d.setVendor(SetVendorParams{Vendor: vendor, Out: true})
			if err != nil || len(got.VendorsOut) != 1 || got.VendorsOut[0].Vendor != vendor {
				t.Fatalf("local owner mark: %+v, %v", got, err)
			}
		})
	}
}

func TestClaudeRunnerForwardsRequestAndResult(t *testing.T) {
	started := 0
	req := engine.Request{Vendor: "claude", Model: "sonnet", Effort: "high", Brief: "brief", Worktree: "/work", ReportPath: "/report", Allowlist: []string{"Read", "Write"}, Resume: "old", OnStart: func(p int) { started = p }}
	r := claudeRunner{round: func(_ context.Context, s claude.Spec) (claude.Round, error) {
		if s.Dir != req.Worktree || s.Prompt != req.Brief || s.Model != req.Model || s.Effort != req.Effort || s.ReportFile != req.ReportPath || s.Resume != req.Resume || !reflect.DeepEqual(s.Allowlist, req.Allowlist) || s.ReadOnly != req.ReadOnly {
			t.Fatalf("spec %+v", s)
		}
		if s.OnStart == nil {
			t.Fatal("missing OnStart")
		}
		s.OnStart(123)
		return claude.Round{Class: claude.ClassOK, SessionID: "new", Report: "report", Usage: claude.Usage{InputTokens: 1, OutputTokens: 2, CacheReadTokens: 3, CacheCreationTokens: 4, CostUSD: 0.25}}, nil
	}}
	got, err := r.Run(context.Background(), req)
	want := engine.Result{Exit: engine.ExitOK, Session: "new", Report: "report", Tokens: 10, CostUSD: 0.25}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("result %+v, %v", got, err)
	}
	if started != 123 {
		t.Fatalf("PGID %d", started)
	}
}

func TestClaudeRunnerForwardsEffortForClaudeLocal(t *testing.T) {
	r := claudeRunner{round: func(_ context.Context, s claude.Spec) (claude.Round, error) {
		if s.Bin != "claude-local" {
			t.Fatalf("bin %q", s.Bin)
		}
		if s.Model != "qwen3.8-27b" {
			t.Fatalf("model %q", s.Model)
		}
		if s.Effort != "low" {
			t.Fatalf("effort %q", s.Effort)
		}
		return claude.Round{Class: claude.ClassOK}, nil
	}}
	_, err := r.Run(context.Background(), engine.Request{Vendor: "claude-local", Role: engine.RoleImplementer, Model: "qwen3.8-27b", Effort: "low"})
	if err != nil {
		t.Fatal(err)
	}
}

func TestClaudeRunnerRecordsTheCommandOfEachDenial(t *testing.T) {
	r := claudeRunner{round: func(_ context.Context, s claude.Spec) (claude.Round, error) {
		return claude.Round{Class: claude.ClassDenied, Denials: []claude.Denial{
			{ToolName: "Bash", ToolInput: json.RawMessage(`{"command":"git push origin main"}`)},
			{ToolName: "Write", ToolInput: json.RawMessage(`{"file_path":"/x.txt","content":"hi"}`)},
			{ToolName: "Glob", ToolInput: json.RawMessage(`{"pattern":"*"}`)},
		}}, nil
	}}
	got, err := r.Run(context.Background(), engine.Request{Vendor: "claude"})
	want := []runrec.DeniedCommand{{Tool: "Bash", Command: "git push origin main"}, {Tool: "Write", Command: "/x.txt"}, {Tool: "Glob"}}
	if err != nil || !reflect.DeepEqual(got.Denials, want) {
		t.Fatalf("denials %+v (%v), want %+v", got.Denials, err, want)
	}
}

func TestClaudeRunnerCapsTheCommandItHandsToTheRecord(t *testing.T) {
	long := strings.Repeat("x", 300)
	raw, _ := json.Marshal(map[string]string{"command": long})
	r := claudeRunner{round: func(_ context.Context, s claude.Spec) (claude.Round, error) {
		return claude.Round{Class: claude.ClassDenied, Denials: []claude.Denial{{ToolName: "Bash", ToolInput: raw}}}, nil
	}}
	got, _ := r.Run(context.Background(), engine.Request{Vendor: "claude"})
	if len(got.Denials) != 1 || got.Denials[0].Command != strings.Repeat("x", 197)+"..." {
		t.Fatalf("denials %+v, want one command of 197 x and ...", got.Denials)
	}
}

func TestClaudeRunnerMapsDenialsAndReadOnly(t *testing.T) {
	for _, class := range []claude.Class{claude.ClassOK, claude.ClassDenied, claude.ClassUnclassified, claude.ClassRateLimited} {
		r := claudeRunner{round: func(_ context.Context, s claude.Spec) (claude.Round, error) {
			if !s.ReadOnly {
				t.Fatal("read-only lost")
			}
			return claude.Round{Class: class, Denials: []claude.Denial{{ToolName: "Write"}}}, nil
		}}
		got, err := r.Run(context.Background(), engine.Request{Vendor: "claude", ReadOnly: true})
		want := engine.ExitError
		if class == claude.ClassOK {
			want = engine.ExitOK
		}
		if class == claude.ClassUnclassified {
			want = engine.ExitUnclassified
		}
		if class == claude.ClassRateLimited {
			want = engine.ExitRateLimited
		}
		if err != nil || got.Exit != want || !reflect.DeepEqual(got.Denials, []runrec.DeniedCommand{{Tool: "Write"}}) {
			t.Fatalf("class %s: %+v %v", class, got, err)
		}
	}
}

func TestCodexRunnerReturnsTheSameResultShape(t *testing.T) {
	dir := t.TempDir()
	script := `#!/bin/sh
printf '%s' "$ORK_CODEX_OUTPUT"
`
	if err := os.WriteFile(filepath.Join(dir, "codex"), []byte(script), 0700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir)
	t.Setenv("ORK_CODEX_OUTPUT", `{"type":"thread.started","thread_id":"session"}
{"type":"item.completed","item":{"type":"agent_message","text":"report"}}
{"type":"turn.completed","usage":{"input_tokens":10,"cached_input_tokens":5,"output_tokens":2}}`)
	started := 0
	got, err := (codexRunner{}).Run(context.Background(), engine.Request{Vendor: "codex", Brief: "brief", Worktree: dir, Model: "model", Effort: "high", Allowlist: []string{"ignored"}, OnStart: func(pid int) { started = pid }})
	want := engine.Result{Exit: engine.ExitOK, Session: "session", Report: "report", Tokens: 12}
	if err != nil || !reflect.DeepEqual(got, want) || started <= 0 {
		t.Fatalf("result %+v %v, started %d", got, err, started)
	}
}

// S2136: a local round reports the split of its usage. The input total counts
// every input kind, so the record can show what a local round read and reused.
func TestLocalRunnersReportTheUsageSplit(t *testing.T) {
	codexLocal := codexRunner{round: func(context.Context, codex.Spec) (codex.Round, error) {
		return codex.Round{Usage: codex.Usage{InputTokens: 1000, CachedInputTokens: 600, OutputTokens: 50}}, nil
	}}
	got, err := codexLocal.Run(context.Background(), engine.Request{Vendor: "codex-local"})
	if want := (engine.RoundUsage{Input: 1000, Cached: 600, Output: 50}); err != nil || got.Usage != want {
		t.Fatalf("codex-local usage %+v, %v; want %+v", got.Usage, err, want)
	}
	claudeLocal := claudeRunner{round: func(context.Context, claude.Spec) (claude.Round, error) {
		return claude.Round{Class: claude.ClassOK, Result: &claude.Result{}, Usage: claude.Usage{InputTokens: 100, CacheCreationTokens: 300, CacheReadTokens: 600, OutputTokens: 50}}, nil
	}}
	got, err = claudeLocal.Run(context.Background(), engine.Request{Vendor: "claude-local", TempDir: t.TempDir()})
	if want := (engine.RoundUsage{Input: 1000, Cached: 600, Output: 50}); err != nil || got.Usage != want {
		t.Fatalf("claude-local usage %+v, %v; want %+v", got.Usage, err, want)
	}
	// A session that ends with no result (killed, cancelled) keeps the split its
	// streamed messages reported: two messages, each 100 input, 600 cache read, 50 output.
	for _, cause := range []error{nil, context.Canceled} {
		killed := claudeRunner{round: func(_ context.Context, s claude.Spec) (claude.Round, error) {
			for range 2 {
				s.OnEvent(claude.Event{Kind: claude.EventUsage, UsageStart: true, Usage: claude.Usage{InputTokens: 100, CacheReadTokens: 600, OutputTokens: 1}})
				s.OnEvent(claude.Event{Kind: claude.EventUsage, Usage: claude.Usage{OutputTokens: 50}})
			}
			return claude.Round{Class: claude.ClassUnclassified}, cause
		}}
		got, _ = killed.Run(context.Background(), engine.Request{Vendor: "claude-local", TempDir: t.TempDir()})
		if want := (engine.RoundUsage{Input: 1400, Cached: 1200, Output: 100}); got.Usage != want {
			t.Fatalf("killed claude-local (cause %v) usage %+v; want %+v", cause, got.Usage, want)
		}
	}
}

// S2136, adj 1417: the first model output of a local round is an event that
// carries model output, not the CLI's start-up events.
func TestLocalRunnersReportModelOutput(t *testing.T) {
	for _, tc := range []struct {
		typ  string
		want int
	}{{"thread.started", 0}, {"turn.started", 0}, {"item.completed", 1}} {
		outputs := 0
		r := codexRunner{round: func(_ context.Context, s codex.Spec) (codex.Round, error) {
			s.OnEvent(codex.Event{Type: tc.typ})
			return codex.Round{}, nil
		}}
		if _, err := r.Run(context.Background(), engine.Request{Vendor: "codex-local", OnOutput: func() { outputs++ }}); err != nil {
			t.Fatal(err)
		}
		if outputs != tc.want {
			t.Errorf("codex-local %s: OnOutput called %d times, want %d", tc.typ, outputs, tc.want)
		}
	}
	for _, tc := range []struct {
		kind claude.EventKind
		want int
	}{{claude.EventInit, 0}, {claude.EventTextDelta, 1}, {claude.EventUsage, 1}} {
		outputs := 0
		r := claudeRunner{round: func(_ context.Context, s claude.Spec) (claude.Round, error) {
			s.OnEvent(claude.Event{Kind: tc.kind, Text: "text"})
			return claude.Round{Class: claude.ClassOK}, nil
		}}
		if _, err := r.Run(context.Background(), engine.Request{Vendor: "claude-local", TempDir: t.TempDir(), OnOutput: func() { outputs++ }}); err != nil {
			t.Fatal(err)
		}
		if outputs != tc.want {
			t.Errorf("claude-local %s: OnOutput called %d times, want %d", tc.kind, outputs, tc.want)
		}
	}
}

func TestDaemonRunnerDispatchesByVendor(t *testing.T) {
	for _, vendor := range []string{"claude", "codex", "grok", "acme"} {
		called := ""
		r := vendorRunner{claude: roundRunner(func(context.Context, engine.Request) (engine.Result, error) {
			called = "claude"
			return engine.Result{Session: "claude"}, nil
		}), codex: roundRunner(func(context.Context, engine.Request) (engine.Result, error) {
			called = "codex"
			return engine.Result{Session: "codex"}, nil
		}), grok: roundRunner(func(context.Context, engine.Request) (engine.Result, error) {
			called = "grok"
			return engine.Result{Session: "grok"}, nil
		})}
		got, err := r.Run(context.Background(), engine.Request{Vendor: vendor})
		if vendor == "acme" {
			if err == nil || !strings.Contains(err.Error(), "unsupported vendor") || called != "" {
				t.Fatalf("%+v %v called %s", got, err, called)
			}
		} else if err != nil || called != vendor || got.Session != vendor {
			t.Fatalf("%+v %v called %s", got, err, called)
		}
	}
}
func TestSupportsVendorNamesTheThreeAdapters(t *testing.T) {
	for vendor, want := range map[string]bool{"claude": true, "codex": true, "grok": true, "acme": false, "Grok": false, "": false} {
		if supportsVendor(vendor) != want {
			t.Errorf("supportsVendor(%q) = %v", vendor, !want)
		}
	}
}
func TestRunPlanAcceptsGrokOverride(t *testing.T) {
	d, _, _ := runDaemon(t, nil)
	useModelLists(d, map[string][]string{"grok": {"grok-4.7"}})
	plan := launchPlan(t, d, `{"project":"p","item":"S1","lineup":{"reviewer":[{"vendor":"grok","model":"grok-*@latest","effort":"high"}]}}`)
	if got := plan.Lineup[engine.RoleReviewer]; len(got) != 1 || got[0].Vendor != "grok" || got[0].Model != "grok-4.7" {
		t.Fatalf("%+v", plan.Lineup)
	}
}
func TestRoleRunnersSetNoEditor(t *testing.T) {
	check := func(t *testing.T, env []string) {
		t.Helper()
		var editorCount, visualCount, editorOK, visualOK, marker int
		for _, e := range env {
			switch {
			case strings.HasPrefix(e, "EDITOR="):
				editorCount++
				if e == "EDITOR=false" {
					editorOK++
				}
			case strings.HasPrefix(e, "VISUAL="):
				visualCount++
				if e == "VISUAL=false" {
					visualOK++
				}
			case e == "KEY=value":
				marker++
			}
		}
		if editorCount != 1 || visualCount != 1 || editorOK != 1 || visualOK != 1 || marker != 1 {
			t.Errorf("editor count %d ok %d, visual count %d ok %d, KEY=value present %v", editorCount, editorOK, visualCount, visualOK, marker == 1)
		}
	}
	for _, tc := range []struct {
		name string
		env  []string
	}{
		{"replace", []string{"KEY=value", "EDITOR=vi", "VISUAL=vim"}},
		{"add", []string{"KEY=value"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cr := claudeRunner{env: tc.env, round: func(_ context.Context, s claude.Spec) (claude.Round, error) {
				check(t, s.Env)
				return claude.Round{Class: claude.ClassOK}, nil
			}}
			if _, err := cr.Run(context.Background(), engine.Request{Vendor: "claude"}); err != nil {
				t.Fatal(err)
			}
			xr := codexRunner{env: tc.env, round: func(_ context.Context, s codex.Spec) (codex.Round, error) {
				check(t, s.Env)
				return codex.Round{Exit: codex.ExitOK}, nil
			}}
			if _, err := xr.Run(context.Background(), engine.Request{Vendor: "codex"}); err != nil {
				t.Fatal(err)
			}
			gr := grokRunner{env: tc.env, round: func(_ context.Context, s grok.Spec) (grok.Round, error) {
				check(t, s.Env)
				return grok.Round{Exit: grok.ExitOK}, nil
			}}
			if _, err := gr.Run(context.Background(), engine.Request{Vendor: "grok"}); err != nil {
				t.Fatal(err)
			}
		})
	}
	t.Run("nil base", func(t *testing.T) {
		t.Setenv("EDITOR", "vi")
		// Ensure KEY present in process env for check; use a distinct marker via env? KEY check would fail.
		// Instead check counts only here by clearing expectation: set KEY in process env.
		t.Setenv("KEY", "value")
		cr := claudeRunner{round: func(_ context.Context, s claude.Spec) (claude.Round, error) {
			check(t, s.Env)
			return claude.Round{Class: claude.ClassOK}, nil
		}}
		if _, err := cr.Run(context.Background(), engine.Request{Vendor: "claude"}); err != nil {
			t.Fatal(err)
		}
		xr := codexRunner{round: func(_ context.Context, s codex.Spec) (codex.Round, error) {
			check(t, s.Env)
			return codex.Round{Exit: codex.ExitOK}, nil
		}}
		if _, err := xr.Run(context.Background(), engine.Request{Vendor: "codex"}); err != nil {
			t.Fatal(err)
		}
		gr := grokRunner{round: func(_ context.Context, s grok.Spec) (grok.Round, error) {
			check(t, s.Env)
			return grok.Round{Exit: grok.ExitOK}, nil
		}}
		if _, err := gr.Run(context.Background(), engine.Request{Vendor: "grok"}); err != nil {
			t.Fatal(err)
		}
	})
}

func TestGrokRunnerForwardsRequestAndClasses(t *testing.T) {
	for _, class := range []grok.Exit{grok.ExitOK, grok.ExitOutOfCredits, grok.ExitUnclassified, grok.ExitError} {
		started := 0
		req := engine.Request{Vendor: "grok", Worktree: "/work", TempDir: "/temp", Brief: "brief", Model: "latest", Effort: "high", Resume: "sid", ReportPath: "/report", ReadOnly: true, OnStart: func(pid int) { started = pid }}
		sentinel := errors.New("round error")
		r := grokRunner{fixtureDir: "/state/fixtures/grok", env: []string{"KEY=value"}, round: func(_ context.Context, s grok.Spec) (grok.Round, error) {
			if s.Dir != req.Worktree || s.Prompt != req.Brief || s.Model != req.Model || s.Effort != req.Effort || s.Resume != req.Resume || s.ReportFile != req.ReportPath || s.FixtureDir != "/state/fixtures/grok" || !s.ReadOnly || !reflect.DeepEqual(s.Env, []string{"KEY=value", "EDITOR=false", "VISUAL=false"}) {
				t.Fatalf("spec %+v", s)
			}
			s.OnStart(123)
			return grok.Round{Exit: class, Reason: "why", Session: "session", Report: "report", Tokens: 12}, sentinel
		}}
		got, err := r.Run(context.Background(), req)
		want := engine.Result{Exit: engine.ExitClass(class), Reason: "why", Session: "session", Report: "report", Tokens: 12}
		if !errors.Is(err, sentinel) || !reflect.DeepEqual(got, want) || started != 123 {
			t.Fatalf("%s: %+v %v started %d", class, got, err, started)
		}
	}
}

// A write role on grok or grok-local passes the request's allowlist and runs
// in the slice worktree (S305, adj 373).
func TestGrokRunnerForwardsAWriteRolesAllowlist(t *testing.T) {
	for _, vendor := range []string{"grok", "grok-local"} {
		t.Run(vendor, func(t *testing.T) {
			allow := engine.DefaultImplementerAllowlist("go test ./...")
			req := engine.Request{Role: engine.RoleImplementer, Vendor: vendor, Worktree: "/work", Brief: "brief", Model: "latest", Effort: "high", Allowlist: allow}
			r := grokRunner{round: func(_ context.Context, s grok.Spec) (grok.Round, error) {
				if s.ReadOnly || s.Dir != "/work" || !reflect.DeepEqual(s.Allowlist, allow) || s.Bin != vendor {
					t.Fatalf("spec %+v", s)
				}
				return grok.Round{Exit: grok.ExitOK}, nil
			}}
			if got, err := r.Run(context.Background(), req); err != nil || got.Exit != engine.ExitOK {
				t.Fatalf("%+v %v", got, err)
			}
		})
	}
}

// The command the fake binary sees: dontAsk with the mapped rules, in the
// worktree, for both vendors; a read-only role gets plan mode and no rule.
func TestGrokRunnerBuildsTheWriteCommand(t *testing.T) {
	for _, vendor := range []string{"grok", "grok-local"} {
		for _, readOnly := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s/readonly=%v", vendor, readOnly), func(t *testing.T) {
				dir := t.TempDir()
				argsFile := filepath.Join(dir, "args")
				script := "#!/bin/sh\npwd > \"$ORK_GROK_ARGS\"\nprintf '%s\\n' \"$@\" >> \"$ORK_GROK_ARGS\"\nprintf '%s' \"$ORK_GROK_OUTPUT\"\n"
				if err := os.WriteFile(filepath.Join(dir, vendor), []byte(script), 0700); err != nil {
					t.Fatal(err)
				}
				work := t.TempDir()
				t.Setenv("PATH", dir+string(os.PathListSeparator)+"/bin"+string(os.PathListSeparator)+"/usr/bin")
				t.Setenv("ORK_GROK_ARGS", argsFile)
				t.Setenv("ORK_GROK_OUTPUT", `{"type":"result","subtype":"success","is_error":false,"result":"report","usage":{"input_tokens":1,"output_tokens":1}}`)
				req := engine.Request{Vendor: vendor, Brief: "brief", Worktree: work, Model: "latest", Effort: "high", ReadOnly: readOnly, Allowlist: []string{"Edit", "Write", "Bash(go test*)"}}
				if readOnly {
					req.Allowlist = nil
				}
				got, err := (grokRunner{fixtureDir: filepath.Join(dir, "fixtures")}).Run(context.Background(), req)
				if err != nil || got.Exit != engine.ExitOK {
					t.Fatalf("result %+v %v", got, err)
				}
				b, err := os.ReadFile(argsFile)
				if err != nil {
					t.Fatal(err)
				}
				lines := strings.Split(strings.TrimSpace(string(b)), "\n")
				wantDir, _ := filepath.EvalSymlinks(work)
				if gotDir, _ := filepath.EvalSymlinks(lines[0]); gotDir != wantDir {
					t.Errorf("ran in %q, want %q", lines[0], wantDir)
				}
				args := strings.Join(lines[1:], " ")
				if readOnly {
					if !strings.Contains(args, "--permission-mode plan") || strings.Contains(args, "--allow") {
						t.Errorf("read-only args %q", args)
					}
					return
				}
				if want := "--permission-mode dontAsk --allow search_replace --allow write --allow Bash(go test*) --cwd " + work; !strings.Contains(args, want) {
					t.Errorf("args %q lack %q", args, want)
				}
			})
		}
	}
}

func TestGrokRunnerStreamsTextAndTouchesTheWatchdog(t *testing.T) {
	var live []engine.Live
	events := 0
	r := grokRunner{round: func(_ context.Context, s grok.Spec) (grok.Round, error) {
		for _, line := range []string{
			`{"type":"system","subtype":"init","session_id":"s"}`,
			`{"type":"stream_event","event":{"type":"content_block_delta","index":0,"delta":{"type":"text_delta","text":"hel"}}}`,
			`{"type":"stream_event","event":{"type":"content_block_delta","index":0,"delta":{"type":"text_delta","text":"lo"}}}`,
			`{"type":"result","subtype":"success","is_error":false,"result":"hello","usage":{"input_tokens":10,"output_tokens":2,"cache_read_input_tokens":5}}`,
		} {
			ev, err := grok.ParseLine([]byte(line))
			if err != nil {
				t.Fatal(err)
			}
			s.OnEvent(ev)
		}
		return grok.Round{Exit: grok.ExitOK}, nil
	}}
	_, err := r.Run(context.Background(), engine.Request{Vendor: "grok", OnLive: func(l engine.Live) { live = append(live, l) }, OnEvent: func() { events++ }})
	var text strings.Builder
	tokens := 0
	for _, l := range live {
		text.WriteString(l.Text)
		if l.UsageKnown {
			tokens += l.Tokens
		}
	}
	if err != nil || events != 4 || text.String() != "hello" || tokens != 17 {
		t.Fatalf("events %d text %q tokens %d: %v", events, text.String(), tokens, err)
	}
}
func TestGrokRunnerRunsTheFakeBinaryEndToEnd(t *testing.T) {
	dir := t.TempDir()
	script := `#!/bin/sh
printf '%s' "$ORK_GROK_OUTPUT"
`
	if err := os.WriteFile(filepath.Join(dir, "grok"), []byte(script), 0700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir)
	t.Setenv("ORK_GROK_OUTPUT", `{"type":"system","subtype":"init","session_id":"session"}
{"type":"result","subtype":"success","is_error":false,"result":"report","usage":{"input_tokens":10,"output_tokens":2,"cache_read_input_tokens":5}}`)
	got, err := (grokRunner{fixtureDir: filepath.Join(dir, "fixtures")}).Run(context.Background(), engine.Request{Vendor: "grok", Brief: "brief", Worktree: dir, Model: "latest", Effort: "high", ReadOnly: true})
	want := engine.Result{Exit: engine.ExitOK, Session: "session", Report: "report", Tokens: 17}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("result %+v %v", got, err)
	}
}
func TestRunPlanAcceptsCodexOverride(t *testing.T) {
	d, _, _ := runDaemon(t, nil)
	plan := launchPlan(t, d, `{"project":"p","item":"S1","lineup":{"implementer":[{"vendor":"codex","model":"gpt","effort":"high"}]}}`)
	if plan.Lineup[engine.RoleImplementer][0].Vendor != "codex" {
		t.Fatalf("%+v", plan.Lineup)
	}
}

func TestCodexRunnerGivesTheUIPassTheRendersRoot(t *testing.T) {
	for _, vendor := range []string{"codex", "codex-local"} {
		for _, variant := range []string{"ui", "reviewer", "empty-temp", "write", "resume"} {
			t.Run(vendor+"/"+variant, func(t *testing.T) {
				tmp := t.TempDir()
				req := engine.Request{Vendor: vendor, Role: engine.RoleUI, ReadOnly: true, Worktree: "/work", TempDir: tmp}
				switch variant {
				case "reviewer":
					req.Role = engine.RoleReviewer
				case "empty-temp":
					req.TempDir = ""
				case "write":
					req.ReadOnly = false
				case "resume":
					req.Resume = "thread"
				}
				var spec codex.Spec
				r := codexRunner{round: func(_ context.Context, s codex.Spec) (codex.Round, error) {
					spec = s
					return codex.Round{Exit: codex.ExitOK}, nil
				}}
				if _, err := r.Run(context.Background(), req); err != nil {
					t.Fatal(err)
				}
				wantDir, wantRO := req.Worktree, req.ReadOnly
				// S2170: a reviewer starts in its temp directory, writable.
				if variant == "reviewer" {
					wantDir, wantRO = tmp, false
				}
				// S2170: the UI pass and a reviewer skip the git check.
				wantSkip := variant == "ui" || variant == "resume" || variant == "reviewer"
				if variant == "ui" || variant == "resume" {
					wantDir, wantRO = filepath.Join(tmp, "renders"), false
					info, err := os.Stat(wantDir)
					if err != nil {
						t.Error(err)
					} else if !info.IsDir() || info.Mode().Perm() != 0o700 {
						t.Errorf("renders mode %v", info.Mode())
					}
				}
				if spec.Dir != wantDir {
					t.Errorf("Dir %q, want %q", spec.Dir, wantDir)
				}
				if spec.ReadOnly != wantRO {
					t.Errorf("ReadOnly %v, want %v", spec.ReadOnly, wantRO)
				}
				if spec.AddDir != req.TempDir {
					t.Errorf("AddDir %q, want %q", spec.AddDir, req.TempDir)
				}
				if spec.SkipGitCheck != wantSkip {
					t.Errorf("SkipGitCheck %v, want %v", spec.SkipGitCheck, wantSkip)
				}
			})
		}
	}
}

// TestCodexRunnerStartsReviewersInTheTempDir (S2170, adj 1406): a read-only Codex
// reviewer or gate starts in its temp directory with workspace-write, so go test
// runs there; with no temp directory it keeps the read-only worktree.
func TestCodexRunnerStartsReviewersInTheTempDir(t *testing.T) {
	for _, vendor := range []string{"codex", "codex-local"} {
		for _, role := range []string{engine.RoleReviewer, engine.RoleGate} {
			for _, resume := range []string{"", "thread"} {
				for _, empty := range []bool{false, true} {
					t.Run(fmt.Sprintf("%s/%s/resume=%q/empty=%t", vendor, role, resume, empty), func(t *testing.T) {
						tmp := t.TempDir()
						req := engine.Request{Vendor: vendor, Role: role, ReadOnly: true, Worktree: "/work", TempDir: tmp, Resume: resume}
						wantDir, wantRO, wantSkip := tmp, false, true
						if empty {
							req.TempDir = ""
							wantDir, wantRO, wantSkip = req.Worktree, true, false
						}
						var spec codex.Spec
						r := codexRunner{round: func(_ context.Context, s codex.Spec) (codex.Round, error) {
							spec = s
							return codex.Round{Exit: codex.ExitOK}, nil
						}}
						if _, err := r.Run(context.Background(), req); err != nil {
							t.Fatal(err)
						}
						if spec.Dir != wantDir || spec.ReadOnly != wantRO || spec.SkipGitCheck != wantSkip || spec.AddDir != req.TempDir {
							t.Errorf("Dir %q ReadOnly %v AddDir %q SkipGitCheck %v, want Dir %q ReadOnly %v AddDir %q SkipGitCheck %v",
								spec.Dir, spec.ReadOnly, spec.AddDir, spec.SkipGitCheck, wantDir, wantRO, req.TempDir, wantSkip)
						}
					})
				}
			}
		}
	}
}

func TestCodexUIRendersDirectoryError(t *testing.T) {
	tmp := t.TempDir()
	if err := os.WriteFile(filepath.Join(tmp, "renders"), []byte("block"), 0o600); err != nil {
		t.Fatal(err)
	}
	r := codexRunner{round: func(context.Context, codex.Spec) (codex.Round, error) {
		t.Fatal("round called after mkdir failure")
		return codex.Round{}, nil
	}}
	if _, err := r.Run(context.Background(), engine.Request{Vendor: "codex", Role: engine.RoleUI, ReadOnly: true, TempDir: tmp}); err == nil {
		t.Error("missing renders mkdir error")
	}
}

// S1732: a codex round that does not exit ok keeps an exit tail (stderr, then
// the agent messages it streamed), redacted; an ok round keeps none.
func TestCodexRunnerKeepsExitTail(t *testing.T) {
	const secret = "s3cr3t-token-value"
	env := []string{"ORK_TEST_TOKEN=" + secret}
	run := func(exit codex.Exit) engine.Result {
		r := codexRunner{env: env, round: func(_ context.Context, s codex.Spec) (codex.Round, error) {
			s.OnEvent(codex.Event{Type: "item.completed", Item: &codex.Command{Type: "agent_message", Text: "streamed words " + secret}})
			return codex.Round{Exit: exit, Stderr: []byte("boom on stderr " + secret + "\n")}, nil
		}}
		got, err := r.Run(context.Background(), engine.Request{Vendor: "codex", Worktree: t.TempDir(), Brief: "brief"})
		if err != nil {
			t.Fatal(err)
		}
		return got
	}
	got := run(codex.ExitError)
	if !strings.HasPrefix(got.ExitTail, "stderr:\n") || !strings.Contains(got.ExitTail, "stream tail:\n") {
		t.Fatalf("exit tail %q, want the stderr: and stream tail: labels", got.ExitTail)
	}
	if strings.Contains(got.ExitTail, secret) || !strings.Contains(got.ExitTail, "boom on stderr [redacted]") || !strings.Contains(got.ExitTail, "streamed words [redacted]") {
		t.Fatalf("exit tail %q, want both parts with the secret redacted", got.ExitTail)
	}
	if ok := run(codex.ExitOK); ok.ExitTail != "" {
		t.Fatalf("ok round exit tail %q, want none", ok.ExitTail)
	}

	// Only the last 4,096 bytes of the streamed text are kept, and a secret cut
	// by the bound leaves no fragment.
	long := strings.Repeat("a", 5000) + secret + strings.Repeat("b", 4095-len(secret)/2)
	r := codexRunner{env: env, round: func(_ context.Context, s codex.Spec) (codex.Round, error) {
		s.OnEvent(codex.Event{Type: "item.completed", Item: &codex.Command{Type: "agent_message", Text: long}})
		return codex.Round{Exit: codex.ExitError}, nil
	}}
	cut, err := r.Run(context.Background(), engine.Request{Vendor: "codex", Worktree: t.TempDir(), Brief: "brief"})
	if err != nil {
		t.Fatal(err)
	}
	_, tail, _ := strings.Cut(cut.ExitTail, "stream tail:\n")
	if len(tail) > exitTailStderrBytes+1 || strings.Contains(tail, "aaaa") || strings.Contains(cut.ExitTail, secret[len(secret)/2:]) {
		t.Fatalf("stream tail of %d bytes %q, want the last 4,096 bytes with the secret redacted", len(tail), cut.ExitTail[:min(len(cut.ExitTail), 60)])
	}
}

// S2137: a codex-local round keeps the redacted end of its raw --json event
// stream in Events, whatever its exit, cut at a line start (raw when the window
// has no newline, adj 1429) and never with a fragment of a secret. Other vendors
// keep none.
func TestCodexLocalRunnerKeepsTheRedactedEventStream(t *testing.T) {
	const secret = "s3cr3t-token-value"
	env := []string{"ORK_TEST_TOKEN=" + secret}
	run := func(vendor, stdout string) engine.Result {
		t.Helper()
		r := codexRunner{env: env, round: func(_ context.Context, s codex.Spec) (codex.Round, error) {
			return codex.Round{Exit: codex.ExitOK, Stdout: []byte(stdout)}, nil
		}}
		got, err := r.Run(context.Background(), engine.Request{Vendor: vendor, Worktree: t.TempDir(), Brief: "brief"})
		if err != nil {
			t.Fatal(err)
		}
		return got
	}
	stream := `{"type":"item.completed","text":"` + secret + `"}` + "\n" + `{"type":"turn.completed"}` + "\n"
	if got := run("codex-local", stream).Events; got != strings.ReplaceAll(stream, secret, "[redacted]") {
		t.Fatalf("events %q, want the stream with the secret redacted", got)
	}
	if got := run("codex", stream).Events; got != "" {
		t.Fatalf("codex events %q, want none", got)
	}

	// A secret with a quote, a backslash and a newline shows JSON-escaped in the
	// stream (the raw text in the Go literal below), so its escaped form is redacted too.
	const escapedSecret = "pa\"ss\\word\nline-two"
	escaped := codexRunner{env: []string{"ORK_TEST_KEY=" + escapedSecret}, round: func(_ context.Context, s codex.Spec) (codex.Round, error) {
		return codex.Round{Exit: codex.ExitOK, Stdout: []byte(`{"type":"item.completed","text":"x pa\"ss\\word\nline-two y"}` + "\n")}, nil
	}}
	gotEscaped, err := escaped.Run(context.Background(), engine.Request{Vendor: "codex-local", Worktree: t.TempDir(), Brief: "brief"})
	if err != nil {
		t.Fatal(err)
	}
	if want := `{"type":"item.completed","text":"x [redacted] y"}` + "\n"; gotEscaped.Events != want {
		t.Fatalf("events %q, want the JSON-escaped secret redacted", gotEscaped.Events)
	}

	// Longer than the 256 KiB bound: the last bound bytes, from a line start (the
	// window keeps one line less at most).
	const bound = 256 << 10
	if got := run("codex-local", strings.Repeat("a\n", bound)+"LAST\n").Events; len(got) < bound-2 || len(got) > bound || !strings.HasSuffix(got, "LAST\n") || !strings.HasPrefix(got, "a\n") {
		t.Fatalf("events of %d bytes, want the last bound bytes from a line start", len(got))
	}

	// A window with no newline keeps its raw last bound bytes (adj 1429).
	if got := run("codex-local", strings.Repeat("x", bound+10)).Events; got != strings.Repeat("x", bound) {
		t.Fatalf("events of %d bytes, want the raw last bound bytes when the window has no newline", len(got))
	}

	// The bound cuts the secret in half and no newline follows the cut: the
	// second half of the secret must not show.
	straddle := "p\n" + secret + strings.Repeat("q", bound-len(secret)/2)
	if got := run("codex-local", straddle).Events; strings.Contains(got, secret) || strings.Contains(got, secret[len(secret)/2:]) {
		t.Fatalf("events of %d bytes hold a part of the secret", len(got))
	}
}

func TestCodexRunnerForwardsRequestAndClasses(t *testing.T) {
	for _, class := range []codex.Exit{codex.ExitOK, codex.ExitRateLimited, codex.ExitError} {
		started := 0
		req := engine.Request{Vendor: "codex", Worktree: "/work", Brief: "brief", Model: "model", Effort: "high", Resume: "thread", ReportPath: "/report", ReadOnly: true, OnStart: func(pid int) { started = pid }}
		sentinel := errors.New("round error")
		r := codexRunner{fixtureDir: "/state/fixtures/codex", env: []string{"KEY=value"}, round: func(_ context.Context, s codex.Spec) (codex.Round, error) {
			if s.Dir != req.Worktree || s.Prompt != req.Brief || s.Model != req.Model || s.Effort != req.Effort || s.Resume != req.Resume || s.ReportFile != req.ReportPath || s.FixtureDir != "/state/fixtures/codex" || !s.ReadOnly || !reflect.DeepEqual(s.Env, []string{"KEY=value", "EDITOR=false", "VISUAL=false"}) {
				t.Fatalf("spec %+v", s)
			}
			if s.OnStart == nil {
				t.Fatal("missing OnStart")
			}
			s.OnStart(123)
			return codex.Round{Exit: class, Session: "session", Report: "report", Tokens: 12}, sentinel
		}}
		got, err := r.Run(context.Background(), req)
		want := engine.Result{Exit: engine.ExitClass(class), Session: "session", Report: "report", Tokens: 12}
		want.ExitTail = exitTail(nil, "", []string{}) // an error return keeps a tail (S1732)
		if !errors.Is(err, sentinel) || !reflect.DeepEqual(got, want) || started != 123 {
			t.Fatalf("%+v %v started %d", got, err, started)
		}
	}
}

// S1634 (adj 1094): the codex runner hands the input total of each
// turn.completed event to OnContext, and only that event. A request with no
// OnContext still runs.
func TestCodexRunnerReportsTurnContext(t *testing.T) {
	turn := func(s codex.Spec) {
		s.OnEvent(codex.Event{Type: "item.completed", Item: &codex.Command{Type: "agent_message", Text: "hi"}})
		s.OnEvent(codex.Event{Type: "turn.completed", Usage: codex.Usage{InputTokens: 1234, OutputTokens: 56}})
	}
	r := codexRunner{round: func(_ context.Context, s codex.Spec) (codex.Round, error) {
		turn(s)
		return codex.Round{Exit: codex.ExitOK}, nil
	}}
	var got []int
	events := 0
	if _, err := r.Run(context.Background(), engine.Request{Vendor: "codex-local", OnEvent: func() { events++ }, OnContext: func(tokens int) { got = append(got, tokens) }}); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, []int{1234}) || events != 2 {
		t.Errorf("OnContext got %v, events %d; want [1234] and 2", got, events)
	}
	if _, err := r.Run(context.Background(), engine.Request{Vendor: "codex-local"}); err != nil {
		t.Errorf("nil OnContext: %v", err)
	}
}

func TestRunDepsWiresBothVendorEnvironments(t *testing.T) {
	d, _, p := runDaemon(t, nil)
	d.runs.deps.Runner = nil
	p.VendorEnv = map[string]map[string]string{"claude": {"ORK_VENDOR": "claude"}, "codex": {"ORK_VENDOR": "codex"}}
	r, ok := d.runDeps(p).Runner.(vendorRunner)
	if !ok {
		t.Fatal("missing dispatcher")
	}
	c, ok := r.claude.(claudeRunner)
	if !ok || !slices.Contains(c.env, "ORK_VENDOR=claude") {
		t.Fatalf("claude %+v", r.claude)
	}
	x, ok := r.codex.(codexRunner)
	if !ok || x.fixtureDir != filepath.Join(d.cfg.Paths.Dir, "fixtures", "codex") || !slices.Contains(x.env, "ORK_VENDOR=codex") || slices.Contains(x.env, "ORK_VENDOR=claude") {
		t.Fatalf("codex %+v", r.codex)
	}
}

// S1464: Claude Code's stream idle error on an unclassified claude-local round
// is a connection exit, so the engine retries the round once. A cloud claude
// round with the same text keeps its class.
func TestClaudeLocalStreamStallIsAConnectionExit(t *testing.T) {
	const stall = "API Error: Request timed out. No data arrived for more than 5 minutes"
	plain := claude.Round{Class: claude.ClassUnclassified, Reason: stall, SessionID: "s"}
	for _, tc := range []struct {
		name, vendor string
		round        claude.Round
		exit         engine.ExitClass
		reason       string
	}{
		{"local", "claude-local", plain, engine.ExitConnection, "local stream stall: " + stall},
		{"cloud", "claude", plain, engine.ExitUnclassified, stall},
		{"stderr", "claude-local", claude.Round{Class: claude.ClassUnclassified, Stderr: []byte(stall), SessionID: "s"}, engine.ExitConnection, "local stream stall: "},
		{"tail", "claude-local", claude.Round{Class: claude.ClassUnclassified, Tail: stall, SessionID: "s"}, engine.ExitConnection, "local stream stall: "},
		{"other-text", "claude-local", claude.Round{Class: claude.ClassUnclassified, Reason: "API Error: 500", SessionID: "s"}, engine.ExitUnclassified, "API Error: 500"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := claudeRunner{round: func(context.Context, claude.Spec) (claude.Round, error) { return tc.round, nil }}
			got, err := r.Run(context.Background(), engine.Request{Vendor: tc.vendor, TempDir: t.TempDir()})
			if err != nil || got.Exit != tc.exit || got.Reason != tc.reason || got.Session != "s" {
				t.Fatalf("exit %q reason %q session %q, want %q and %q; err = %v", got.Exit, got.Reason, got.Session, tc.exit, tc.reason, err)
			}
		})
	}
	// A stall that also had ork's own hook denials arrives as a denied round
	// (S1410) and is still a stall (adj 1152).
	t.Run("hook-only-denials", func(t *testing.T) {
		hook := runrec.DeniedCommand{Tool: "Read", Command: "long.go"}
		duplicate := claude.Denial{ToolName: "Read", ToolInput: json.RawMessage(`{"file_path":"long.go"}`)}
		r := deniedRoundRunner([]runrec.DeniedCommand{hook}, []claude.Denial{duplicate}, stall, "")
		got, err := r.Run(context.Background(), engine.Request{Vendor: "claude-local"})
		if err != nil || got.Exit != engine.ExitConnection || got.Reason != "local stream stall: "+stall || got.ApprovalDenials != 1 {
			t.Fatalf("exit %q reason %q approval count %d, want a connection exit for the stall; err = %v", got.Exit, got.Reason, got.ApprovalDenials, err)
		}
	})
}

// S1464: a stream-capped round keeps its error exit even when the stall text is
// in it, so the engine falls back instead of running the same row again.
// ork:passes-on-base
func TestClaudeLocalCappedStreamStallStaysAnError(t *testing.T) {
	r := claudeRunner{round: func(_ context.Context, s claude.Spec) (claude.Round, error) {
		s.OnEvent(claude.Event{Kind: claude.EventUsage, UsageStart: true})
		s.OnEvent(claude.Event{Kind: claude.EventTextDelta, Text: strings.Repeat("x", 65537)})
		return claude.Round{Class: claude.ClassUnclassified, Reason: "No data arrived for more than 5 minutes", SessionID: "s"}, nil
	}}
	got, err := r.Run(context.Background(), engine.Request{Vendor: "claude-local", TempDir: t.TempDir()})
	if err != nil || got.Exit != engine.ExitError || got.Reason != "local message streamed over 64 KB" {
		t.Fatalf("exit %q reason %q err %v; want an error exit with the stream cap reason", got.Exit, got.Reason, err)
	}
}

func TestClaudeRunnerMapsOutOfCredits(t *testing.T) {
	for _, vendor := range []string{"claude", "claude-local"} {
		t.Run(vendor, func(t *testing.T) {
			r := claudeRunner{round: func(context.Context, claude.Spec) (claude.Round, error) {
				return claude.Round{Class: claude.ClassOutOfCredits, Reason: "claude: the usage limit is reached"}, nil
			}}
			got, err := r.Run(context.Background(), engine.Request{Vendor: vendor, TempDir: t.TempDir()})
			if err != nil || got.Exit != engine.ExitOutOfCredits || got.Reason != "claude: the usage limit is reached" {
				t.Fatalf("exit %q reason %q, want out_of_credits with the adapter reason; err = %v", got.Exit, got.Reason, err)
			}
		})
	}
}

func TestClaudeAndCodexRunnersMapUnclassifiedToTheUnclassifiedClass(t *testing.T) {
	for _, vendor := range []string{"claude", "codex"} {
		t.Run(vendor, func(t *testing.T) {
			var runner engine.Runner
			if vendor == "claude" {
				runner = claudeRunner{round: func(context.Context, claude.Spec) (claude.Round, error) {
					return claude.Round{Class: claude.ClassUnclassified}, nil
				}}
			} else {
				runner = codexRunner{round: func(context.Context, codex.Spec) (codex.Round, error) {
					return codex.Round{Exit: codex.ExitUnclassified}, nil
				}}
			}
			got, err := runner.Run(context.Background(), engine.Request{Vendor: vendor})
			if err != nil || got.Exit != engine.ExitUnclassified {
				t.Fatalf("exit = %q, want unclassified; err = %v", got.Exit, err)
			}
		})
	}
}

func TestRunnersForwardStreamEvents(t *testing.T) {
	for _, vendor := range []string{"claude", "codex"} {
		t.Run(vendor, func(t *testing.T) {
			events := 0
			req := engine.Request{Vendor: vendor, OnEvent: func() { events++ }}
			var r engine.Runner
			if vendor == "claude" {
				r = claudeRunner{round: func(_ context.Context, s claude.Spec) (claude.Round, error) {
					if s.OnEvent == nil {
						t.Fatal("missing event hook")
					}
					s.OnEvent(claude.Event{})
					s.OnEvent(claude.Event{})
					return claude.Round{}, nil
				}}
			} else {
				r = codexRunner{round: func(_ context.Context, s codex.Spec) (codex.Round, error) {
					if s.OnEvent == nil {
						t.Fatal("missing event hook")
					}
					s.OnEvent(codex.Event{})
					s.OnEvent(codex.Event{})
					return codex.Round{}, nil
				}}
			}
			r.Run(context.Background(), req)
			if events != 2 {
				t.Fatalf("events %d", events)
			}
			req.OnEvent = nil
			r.Run(context.Background(), req)
		})
	}
}

func TestCodexRoundEnvSetsGOCACHEAndTMPDIR(t *testing.T) {
	t.Setenv("ORK_S87_ENV", "inherited")
	for _, tc := range []struct {
		name string
		env  []string
		temp string
	}{
		{"explicit", []string{"KEY=value"}, "/temp"},
		{"replace", []string{"KEY=value", "GOCACHE=/old", "TMPDIR=/old", "GOCACHE=/older", "TMPDIR=/older"}, "/temp"},
		{"inherit", nil, "/temp"},
		{"empty temp explicit", []string{"KEY=value", "GOCACHE=/old"}, ""},
		{"empty temp inherited", nil, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			before := append([]string(nil), tc.env...)
			base := tc.env
			if base == nil {
				base = os.Environ()
			}
			var want []string
			for _, entry := range base {
				if strings.HasPrefix(entry, "EDITOR=") || strings.HasPrefix(entry, "VISUAL=") {
					continue
				}
				if tc.temp != "" && (strings.HasPrefix(entry, "GOCACHE=") || strings.HasPrefix(entry, "TMPDIR=")) {
					continue
				}
				want = append(want, entry)
			}
			want = append(want, "EDITOR=false", "VISUAL=false")
			if tc.temp != "" {
				want = append(want, "GOCACHE="+filepath.Join(tc.temp, "gocache"), "TMPDIR="+tc.temp)
			}
			called := false
			runner := codexRunner{env: tc.env, round: func(_ context.Context, s codex.Spec) (codex.Round, error) {
				called = true
				if s.AddDir != tc.temp {
					t.Errorf("AddDir %q, want %q", s.AddDir, tc.temp)
				}
				if !reflect.DeepEqual(s.Env, want) {
					mismatches, first := 0, -1
					for i := 0; i < len(s.Env) || i < len(want); i++ {
						if i >= len(s.Env) || i >= len(want) || s.Env[i] != want[i] {
							mismatches++
							if first < 0 {
								first = i
							}
						}
					}
					t.Errorf("environment mismatch: %d differing entries, first at index %d (got %d entries, want %d)", mismatches, first, len(s.Env), len(want))
				}
				if len(s.Env) > 0 {
					s.Env[0] = "MUTATED=value"
				}
				return codex.Round{Exit: codex.ExitOK}, nil
			}}
			_, err := runner.Run(context.Background(), engine.Request{Vendor: "codex", TempDir: tc.temp})
			if err != nil || !called {
				t.Fatalf("round called %v, err %v", called, err)
			}
			if tc.temp != "" && !reflect.DeepEqual(tc.env, before) {
				t.Error("base environment mutated")
			}
		})
	}
}

// S360 (*proposed*): a claude-local role gets a Bash output cap in its
// environment, replacing an inherited value, with or without a temp directory.
// For a cloud role ork does not set or replace the variable, so an inherited
// value stays. S1405 (adj 1008): a claude-local role also gets API_TIMEOUT_MS
// of 30 minutes, replacing an inherited value; a cloud role keeps its own.
// S1463 (adj 1008): the same holds for CLAUDE_STREAM_IDLE_TIMEOUT_MS.
// roleEnv drops the replaced entries and appends the set names sorted, so
// API_TIMEOUT_MS comes before BASH_MAX_OUTPUT_LENGTH, which comes before
// CLAUDE_STREAM_IDLE_TIMEOUT_MS.
func TestClaudeLocalEnvCapsBashOutput(t *testing.T) {
	base := []string{"KEY=value", "BASH_MAX_OUTPUT_LENGTH=150000", "API_TIMEOUT_MS=5", "CLAUDE_STREAM_IDLE_TIMEOUT_MS=5"}
	for _, tc := range []struct {
		vendor, temp string
		want         []string
	}{
		{"claude-local", "/temp", []string{"KEY=value", "EDITOR=false", "VISUAL=false", "API_TIMEOUT_MS=1800000", "BASH_MAX_OUTPUT_LENGTH=10000", "CLAUDE_STREAM_IDLE_TIMEOUT_MS=1800000", "TMPDIR=/temp"}},
		{"claude-local", "", []string{"KEY=value", "EDITOR=false", "VISUAL=false", "API_TIMEOUT_MS=1800000", "BASH_MAX_OUTPUT_LENGTH=10000", "CLAUDE_STREAM_IDLE_TIMEOUT_MS=1800000"}},
		{"claude", "/temp", []string{"KEY=value", "BASH_MAX_OUTPUT_LENGTH=150000", "API_TIMEOUT_MS=5", "CLAUDE_STREAM_IDLE_TIMEOUT_MS=5", "EDITOR=false", "VISUAL=false", "TMPDIR=/temp"}},
		{"claude", "", []string{"KEY=value", "BASH_MAX_OUTPUT_LENGTH=150000", "API_TIMEOUT_MS=5", "CLAUDE_STREAM_IDLE_TIMEOUT_MS=5", "EDITOR=false", "VISUAL=false"}},
	} {
		t.Run(tc.vendor+"/"+tc.temp, func(t *testing.T) {
			// A claude-local round writes its system prompt into the temp
			// directory, so "/temp" stands for a real directory.
			temp, want := tc.temp, slices.Clone(tc.want)
			if temp != "" {
				temp = t.TempDir()
				for i := range want {
					want[i] = strings.ReplaceAll(want[i], "/temp", temp)
				}
			}
			runner := claudeRunner{env: base, round: func(_ context.Context, s claude.Spec) (claude.Round, error) {
				// S1380: a read-only round also holds ORK_ALLOWLIST, which the caps do not touch.
				env := slices.DeleteFunc(slices.Clone(s.Env), func(e string) bool { return strings.HasPrefix(e, "ORK_ALLOWLIST=") })
				if !reflect.DeepEqual(env, want) {
					t.Errorf("environment %v, want %v", env, want)
				}
				return claude.Round{Class: claude.ClassOK}, nil
			}}
			if _, err := runner.Run(context.Background(), engine.Request{Vendor: tc.vendor, TempDir: temp, ReadOnly: true}); err != nil {
				t.Fatal(err)
			}
		})
	}
}

// S382 (adj 408): a cloud Claude role does not gain a Bash output cap when
// the base environment has none. The cap stays on claude-local.
func TestClaudeCloudEnvHasNoBashCap(t *testing.T) {
	base := []string{"KEY=value"}
	temp := t.TempDir()
	got := claudeEnv(base, temp, "claude")
	want := []string{"KEY=value", "TMPDIR=" + temp}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("cloud env %v; want %v", got, want)
	}
	for _, entry := range got {
		if strings.HasPrefix(entry, "BASH_MAX_OUTPUT_LENGTH=") {
			t.Fatalf("cloud env added %s", entry)
		}
	}
}

// S1635: a Claude role's environment names GOMODCACHE and GOCACHE, so the
// allowed `HOME=T ... go -C W run` form, which moves HOME, still reuses the
// real module and build caches. A value already in the base is kept, and a
// base without HOME gets neither entry. The cache directory follows Go's
// defaults: HOME/Library/Caches/go-build on darwin, otherwise XDG_CACHE_HOME
// (when set) or HOME/.cache, plus go-build.
func TestClaudeEnvPinsGoCaches(t *testing.T) {
	linuxCache, xdgCache := "/h/.cache/go-build", "/x/go-build"
	if runtime.GOOS == "darwin" {
		linuxCache, xdgCache = "/h/Library/Caches/go-build", "/h/Library/Caches/go-build"
	}
	for _, tc := range []struct {
		name string
		base []string
		want []string
	}{
		{"home", []string{"HOME=/h"}, []string{"HOME=/h", "GOCACHE=" + linuxCache, "GOMODCACHE=/h/go/pkg/mod"}},
		{"xdg cache", []string{"HOME=/h", "XDG_CACHE_HOME=/x"}, []string{"HOME=/h", "XDG_CACHE_HOME=/x", "GOCACHE=" + xdgCache, "GOMODCACHE=/h/go/pkg/mod"}},
		{"gopath", []string{"HOME=/h", "GOPATH=/g:/g2"}, []string{"HOME=/h", "GOPATH=/g:/g2", "GOCACHE=" + linuxCache, "GOMODCACHE=/g/pkg/mod"}},
		{"kept", []string{"HOME=/h", "GOMODCACHE=/m", "GOCACHE=/c"}, []string{"HOME=/h", "GOCACHE=/c", "GOMODCACHE=/m"}},
		{"no home", []string{"GOPATH=/g", "KEY=value"}, []string{"GOPATH=/g", "KEY=value"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := claudeEnv(tc.base, "", "claude")
			if !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("environment %v, want %v", got, tc.want)
			}
		})
	}
}

// The round's cited paths reach the claude Spec and the approval policy (adj
// 1029), on claude-local and on a cloud write role's path hook; a request
// without them passes none.
func TestClaudeRunnerPassesCitedPaths(t *testing.T) {
	for _, vendor := range []string{"claude-local", "claude"} {
		for _, cited := range []bool{true, false} {
			t.Run(fmt.Sprintf("%s cited=%v", vendor, cited), func(t *testing.T) {
				d, req := approvalRun(t)
				req.Vendor = vendor
				req.TempDir = t.TempDir()
				var want []string
				if cited {
					want = []string{t.TempDir()}
				}
				req.CitedPaths = want
				var spec claude.Spec
				var policy claude.ApprovalPolicy
				runner := claudeRunner{approval: d.prepareApproval, round: func(_ context.Context, s claude.Spec) (claude.Round, error) {
					spec = s
					words := strings.Fields(s.HookCommand)
					token := strings.Trim(words[len(words)-1], "'")
					d.runs.mu.Lock()
					policy = d.runs.approvals[token].policy
					d.runs.mu.Unlock()
					return claude.Round{Class: claude.ClassOK}, nil
				}}
				if _, err := runner.Run(context.Background(), req); err != nil {
					t.Fatal(err)
				}
				if !slices.Equal(spec.CitedPaths, want) {
					t.Errorf("Spec.CitedPaths %q, want %q", spec.CitedPaths, want)
				}
				if !slices.Equal(policy.CitedPaths, want) {
					t.Errorf("policy CitedPaths %q, want %q", policy.CitedPaths, want)
				}
			})
		}
	}
}

// S1111 (adj 988): a Claude round whose request has a refs dir gets ORK_REFS_DIR
// set to it, for a cloud and a local role; a round without one gets no entry.
func TestClaudeRoundEnvNamesRefsDir(t *testing.T) {
	for _, vendor := range []string{"claude", "claude-local"} {
		for _, refs := range []string{"/refs/run", ""} {
			t.Run(vendor+"/"+refs, func(t *testing.T) {
				runner := claudeRunner{env: []string{"KEY=value"}, round: func(_ context.Context, s claude.Spec) (claude.Round, error) {
					var got []string
					for _, entry := range s.Env {
						if strings.HasPrefix(entry, "ORK_REFS_DIR=") {
							got = append(got, entry)
						}
					}
					if refs == "" && len(got) != 0 {
						t.Errorf("environment %v has %v without a refs dir", s.Env, got)
					}
					if refs != "" && !reflect.DeepEqual(got, []string{"ORK_REFS_DIR=" + refs}) {
						t.Errorf("environment %v, want ORK_REFS_DIR=%s once", s.Env, refs)
					}
					if !slices.Contains(s.Env, "KEY=value") {
						t.Errorf("environment %v lost KEY=value", s.Env)
					}
					return claude.Round{Class: claude.ClassOK}, nil
				}}
				req := engine.Request{Vendor: vendor, TempDir: t.TempDir(), ReadOnly: true, RefsDir: refs}
				if _, err := runner.Run(context.Background(), req); err != nil {
					t.Fatal(err)
				}
			})
		}
	}
}

// S1135 (adj 1273): a Claude round whose request names cited paths gets one
// ORK_CITED_PATHS entry that holds them, one per line, for a cloud and a local
// role; a round without cited paths gets no entry.
func TestClaudeRoundEnvNamesCitedPaths(t *testing.T) {
	cited := []string{"/cited/ids.py", "/cited/lib"}
	for _, vendor := range []string{"claude", "claude-local"} {
		for _, paths := range [][]string{cited, nil} {
			name := vendor
			if paths == nil {
				name += "/none"
			}
			t.Run(name, func(t *testing.T) {
				want := []string{}
				if paths != nil {
					want = []string{"ORK_CITED_PATHS=" + strings.Join(cited, "\n")}
				}
				runner := claudeRunner{env: []string{"KEY=value"}, round: func(_ context.Context, s claude.Spec) (claude.Round, error) {
					var got []string
					for _, entry := range s.Env {
						if strings.HasPrefix(entry, "ORK_CITED_PATHS=") {
							got = append(got, entry)
						}
					}
					if !slices.Equal(got, want) {
						t.Errorf("environment %q, want %q", got, want)
					}
					if !slices.Contains(s.Env, "KEY=value") {
						t.Errorf("environment %v lost KEY=value", s.Env)
					}
					return claude.Round{Class: claude.ClassOK}, nil
				}}
				req := engine.Request{Vendor: vendor, TempDir: t.TempDir(), ReadOnly: true, CitedPaths: paths}
				if _, err := runner.Run(context.Background(), req); err != nil {
					t.Fatal(err)
				}
			})
		}
	}
}

// S1380 (adj 1379): a Claude round's environment holds ORK_ALLOWLIST, the role's
// allowlist with one entry per line, for a cloud and a local role. A round with
// no allowlist holds none, even when the environment it inherits names one.
func TestRunnerAllowlistEnv(t *testing.T) {
	allow := []string{"Read", "Bash(echo *)"}
	for _, vendor := range []string{"claude", "claude-local"} {
		for _, list := range [][]string{allow, nil} {
			name := vendor
			if list == nil {
				name += "/none"
			}
			t.Run(name, func(t *testing.T) {
				want := []string{}
				if list != nil {
					want = []string{"ORK_ALLOWLIST=" + strings.Join(allow, "\n")}
				}
				runner := claudeRunner{env: []string{"KEY=value", "ORK_ALLOWLIST=stale"}, round: func(_ context.Context, s claude.Spec) (claude.Round, error) {
					var got []string
					for _, entry := range s.Env {
						if strings.HasPrefix(entry, "ORK_ALLOWLIST=") {
							got = append(got, entry)
						}
					}
					if !slices.Equal(got, want) {
						t.Errorf("environment %q, want %q", got, want)
					}
					return claude.Round{Class: claude.ClassOK}, nil
				}}
				req := engine.Request{Vendor: vendor, TempDir: t.TempDir(), Allowlist: list}
				if _, err := runner.Run(context.Background(), req); err != nil {
					t.Fatal(err)
				}
			})
		}
	}
}

// S271: a Claude role's process sees TMPDIR as its own temp directory, so it
// needs no "env TMPDIR=DIR" prefix (which no allowlist pattern matches) and no
// mkdir. The owner's vendor_env TMPDIR does not win over the role's directory.
// HOME is empty here, so the S1635 Go cache paths add nothing and the exact
// environments compared below differ only in TMPDIR.
func TestClaudeRoundEnvSetsTMPDIR(t *testing.T) {
	t.Setenv("ORK_S271_ENV", "inherited")
	t.Setenv("HOME", "")
	for _, tc := range []struct {
		name string
		env  []string
		temp string
	}{
		{"explicit", []string{"KEY=value"}, "/temp"},
		{"replace", []string{"KEY=value", "TMPDIR=/old", "TMPDIR=/older"}, "/temp"},
		{"inherit", nil, "/temp"},
		{"empty temp explicit", []string{"KEY=value", "TMPDIR=/old"}, ""},
		{"empty temp inherited", nil, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			before := append([]string(nil), tc.env...)
			base := tc.env
			if base == nil {
				base = os.Environ()
			}
			var want []string
			for _, entry := range base {
				if strings.HasPrefix(entry, "EDITOR=") || strings.HasPrefix(entry, "VISUAL=") || strings.HasPrefix(entry, "ORK_ALLOWLIST=") {
					continue
				}
				if tc.temp != "" && strings.HasPrefix(entry, "TMPDIR=") {
					continue
				}
				want = append(want, entry)
			}
			want = append(want, "EDITOR=false", "VISUAL=false")
			if tc.temp != "" {
				want = append(want, "TMPDIR="+tc.temp)
			}
			called := false
			runner := claudeRunner{env: tc.env, round: func(_ context.Context, s claude.Spec) (claude.Round, error) {
				called = true
				if !reflect.DeepEqual(s.Env, want) {
					mismatches, first := 0, -1
					for i := 0; i < len(s.Env) || i < len(want); i++ {
						if i >= len(s.Env) || i >= len(want) || s.Env[i] != want[i] {
							mismatches++
							if first < 0 {
								first = i
							}
						}
					}
					t.Errorf("environment mismatch: %d differing entries, first at index %d (got %d entries, want %d)", mismatches, first, len(s.Env), len(want))
				}
				for _, entry := range s.Env {
					if strings.HasPrefix(entry, "GOCACHE=") && !slices.Contains(base, entry) {
						t.Errorf("Claude role got %q: only TMPDIR is set", entry)
					}
				}
				if len(s.Env) > 0 {
					s.Env[0] = "MUTATED=value"
				}
				return claude.Round{Class: claude.ClassOK}, nil
			}}
			_, err := runner.Run(context.Background(), engine.Request{Vendor: "claude", TempDir: tc.temp})
			if err != nil || !called {
				t.Fatalf("round called %v, err %v", called, err)
			}
			if tc.temp != "" && !reflect.DeepEqual(tc.env, before) {
				t.Error("base environment mutated")
			}
		})
	}
}

// The dispatcher and runDeps carry the temp directory to the Claude process
// even when the project sets vendor_env TMPDIR for claude.
func TestRunDepsClaudeRoleGetsItsTempDirAsTMPDIR(t *testing.T) {
	d, _, p := runDaemon(t, nil)
	d.runs.deps.Runner = nil
	p.VendorEnv = map[string]map[string]string{"claude": {"TMPDIR": "/owner"}}
	r, ok := d.runDeps(p).Runner.(vendorRunner)
	if !ok {
		t.Fatal("missing dispatcher")
	}
	c := r.claude.(claudeRunner)
	var got []string
	c.round = func(_ context.Context, s claude.Spec) (claude.Round, error) {
		got = s.Env
		return claude.Round{Class: claude.ClassOK}, nil
	}
	r.claude = c
	if _, err := r.Run(context.Background(), engine.Request{Vendor: "claude", TempDir: "/role/tmp"}); err != nil {
		t.Fatal(err)
	}
	var tmpdirs []string
	for _, entry := range got {
		if strings.HasPrefix(entry, "TMPDIR=") {
			tmpdirs = append(tmpdirs, entry)
		}
	}
	if !reflect.DeepEqual(tmpdirs, []string{"TMPDIR=/role/tmp"}) {
		t.Fatalf("TMPDIR entries %v, want only the role temp directory", tmpdirs)
	}
}

func TestClaudeHaikuRoundCapsTheCompactWindow(t *testing.T) {
	for _, tc := range []struct {
		vendor, model, want string
	}{
		{"claude", "haiku", "80000"},
		{"claude", "claude-haiku-5-5", "80000"},
		{"claude", "sonnet", "500000"},
		{"claude-local", "haiku", "500000"},
		{"claude-local", "claude-haiku-5-5", "500000"},
	} {
		t.Run(tc.vendor+"/"+tc.model, func(t *testing.T) {
			var got []string
			r := claudeRunner{env: []string{"CLAUDE_CODE_AUTO_COMPACT_WINDOW=500000"}, round: func(_ context.Context, s claude.Spec) (claude.Round, error) {
				got = s.Env
				return claude.Round{Class: claude.ClassOK}, nil
			}}
			if _, err := r.Run(context.Background(), engine.Request{Vendor: tc.vendor, Model: tc.model}); err != nil {
				t.Fatal(err)
			}
			var entries []string
			for _, entry := range got {
				if strings.HasPrefix(entry, "CLAUDE_CODE_AUTO_COMPACT_WINDOW=") {
					entries = append(entries, entry)
				}
			}
			if want := []string{"CLAUDE_CODE_AUTO_COMPACT_WINDOW=" + tc.want}; !reflect.DeepEqual(entries, want) {
				t.Fatalf("compact window entries %v, want %v", entries, want)
			}
		})
	}
}

func haikuStreamLine(input, cacheCreation, cacheRead int) string {
	return fmt.Sprintf(`{"type":"stream_event","event":{"type":"message_start","message":{"model":"haiku","usage":{"input_tokens":%d,"cache_creation_input_tokens":%d,"cache_read_input_tokens":%d}}}}`, input, cacheCreation, cacheRead)
}

func TestClaudeHaikuRoundCountsLongRequests(t *testing.T) {
	lines := []string{
		haikuStreamLine(20000, 10000, 20000),
		haikuStreamLine(50000, 20000, 30000),
		haikuStreamLine(50000, 20000, 30001),
		`{"type":"assistant","message":{"usage":{"input_tokens":50000,"cache_creation_input_tokens":20000,"cache_read_input_tokens":30001}}}`,
	}
	run := func(model string) engine.Result {
		r := claudeRunner{round: func(_ context.Context, s claude.Spec) (claude.Round, error) {
			for _, line := range lines {
				ev, err := claude.ParseLine([]byte(line))
				if err != nil {
					t.Fatal(err)
				}
				s.OnEvent(ev)
			}
			return claude.Round{Class: claude.ClassOK}, nil
		}}
		res, err := r.Run(context.Background(), engine.Request{Vendor: "claude", Model: model})
		if err != nil {
			t.Fatal(err)
		}
		return res
	}
	if got := run("haiku"); got.HaikuRequests != 3 || got.HaikuLongRequests != 1 {
		t.Fatalf("haiku counts %d/%d, want 3/1", got.HaikuRequests, got.HaikuLongRequests)
	}
	if got := run("sonnet"); got.HaikuRequests != 0 || got.HaikuLongRequests != 0 {
		t.Fatalf("sonnet counts %d/%d, want 0/0", got.HaikuRequests, got.HaikuLongRequests)
	}
}
