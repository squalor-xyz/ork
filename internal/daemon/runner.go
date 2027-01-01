// SPDX-License-Identifier: GPL-3.0-or-later

package daemon

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"sort"
	"strings"
	"unicode/utf8"

	"github.com/squalor-xyz/ork/internal/agent/claude"
	"github.com/squalor-xyz/ork/internal/agent/codex"
	"github.com/squalor-xyz/ork/internal/agent/grok"
	"github.com/squalor-xyz/ork/internal/engine"
	"github.com/squalor-xyz/ork/internal/roles"
	"github.com/squalor-xyz/ork/internal/runrec"
)

// localStreamCapBytes is the most text one claude-local assistant message may
// stream before ork ends its session as an error exit (adj 962). The S17 round
// 1 junk report (ork-20261205-002140-f5762635) was 380,362 bytes.
const localStreamCapBytes = 64 << 10

// localStreamCapReason is the error reason of a session the stream cap ended.
const localStreamCapReason = "local message streamed over 64 KB"

// haikuCompactWindow is the auto-compact window for a cloud haiku round
// (S2226, adj 1489): to make compaction run before a prompt passes
// haikuLongPromptTokens, where haiku pricing rises five times
// (not yet verified on a real run).
const haikuCompactWindow = "80000"

// haikuLongPromptTokens is the prompt size over which haiku pricing rises
// (S2226).
const haikuLongPromptTokens = 100000

// cloudHaiku reports a cloud haiku round: vendor claude and a model whose
// lower-cased name contains haiku (S2226).
func cloudHaiku(vendor, model string) bool {
	return vendor == "claude" && strings.Contains(strings.ToLower(model), "haiku")
}

// localStreamStallText is in Claude Code's stream idle error.
const localStreamStallText = "No data arrived for more than"

// localStreamStall is Claude Code's stream idle error on a claude-local round
// (S1464): the engine retries it once as a connection exit.
func localStreamStall(round claude.Round) bool {
	return strings.Contains(round.Reason, localStreamStallText) ||
		strings.Contains(string(round.Stderr), localStreamStallText) ||
		strings.Contains(round.Tail, localStreamStallText)
}

// claudeRunner connects the engine's vendor-neutral request to S16.
type claudeRunner struct {
	approval   func(context.Context, engine.Request, []string, string) (string, func() []runrec.DeniedCommand, error)
	round      func(context.Context, claude.Spec) (claude.Round, error)
	fixtureDir string
	env        []string
	root       string // the project root, for ROOT/.tools/node/bin (S1829)
}

func (r claudeRunner) Run(ctx context.Context, req engine.Request) (engine.Result, error) {
	if req.Vendor != "claude" && req.Vendor != "claude-local" {
		return engine.Result{}, fmt.Errorf("unsupported vendor %q", req.Vendor)
	}
	call := r.round
	if call == nil {
		call = claude.Run
	}
	allowlist := req.Allowlist
	if req.ReadOnly {
		allowlist = engine.LocalReadOnlyAllowlist(req.Worktree)
		// A reviewer or gate also gets read-only git check-ignore (S1041, adj 919).
		if req.Role == engine.RoleReviewer || req.Role == engine.RoleGate {
			allowlist = engine.ReviewerGateReadOnlyAllowlist(req.Worktree)
			// The project's reviewer_scripts, each as python3 -I -B (S1123, adj 1266).
			allowlist = append(allowlist, engine.ReviewerScripts(req.Worktree, req.ReviewerScripts)...)
		}
		if req.Role == engine.RoleSpecCheck {
			allowlist = append(allowlist, engine.SpecCheckHelpAllowlist(req.HelpCommand)...)
			// A spec check may confirm git is there with git --version, exactly (S1133, S1781).
			if entry, ok := engine.ExactBash("git", "--version"); ok {
				allowlist = append(allowlist, entry)
			}
			// A spec check may run git worktree list, plain or pinned to its worktree (S1513).
			allowlist = append(allowlist, engine.SpecCheckWorktreeList(req.Worktree)...)
			// A spec check may run slicer refs on each slice it checks, in exactly these forms; --fix writes and is not covered (S1121, S1781).
			for _, id := range req.SpecItems {
				if entry, ok := engine.ExactBash("slicer", "refs", id); ok {
					allowlist = append(allowlist, entry)
				}
				if req.ProjectRoot != "" {
					if entry, ok := engine.ExactBash("slicer", "refs", id, "--root", req.ProjectRoot); ok {
						allowlist = append(allowlist, entry)
					}
				}
			}
		}
		// A spec check and a spec draft may run the slicer and adj reads in
		// engine.SpecTrackerReads (S2176, launch.spec-role-tracker-reads).
		if req.Role == engine.RoleSpecCheck || req.Role == engine.RoleSpecDraft {
			allowlist = append(allowlist, engine.SpecTrackerReads()...)
		}
	}
	// A UI pass on claude or claude-local may write its renders under its run
	// temp dir (S369, S667, adj 372, 374 and 687, *proposed*). Plan mode cannot
	// allow that write, so the pass runs on an allowlist instead: the read-only
	// tools a reviewer gets, Skill (it loads skills), plus the write rule Args
	// adds. A claude-local approval hook gets the same rule below, and Args adds
	// no TMPDIR rule on claude-local, so the command line and the hook agree.
	writeDir := ""
	if req.ReadOnly && req.Role == engine.RoleUI && req.TempDir != "" {
		writeDir = req.TempDir
		allowlist = engine.CloudUIAllowlist(req.Worktree)
	}
	// A reviewer, architect, gate, spec check or spec draft may write its own
	// process temp dir (S510, S931, S966, adj 541, 895, 982, 1390 and 1391), as its
	// prompt says. Args adds the rules to the command line; a claude-local role's
	// approval hook gets the same rules, because the hook decides there.
	writeTMP := req.ReadOnly && (req.Role == engine.RoleReviewer || req.Role == engine.RoleArchitect || req.Role == engine.RoleGate || req.Role == engine.RoleSpecCheck || req.Role == engine.RoleSpecDraft) && req.TMPDir != ""
	// The temp slicer writes (adj 634 and 639) stay reviewer-only.
	if writeTMP && req.Role == engine.RoleReviewer {
		allowlist = append(slices.Clone(allowlist), engine.ReviewerTempSlicerWrites(req.TMPDir)...)
	}
	// The copy entry (S668, adj 726) lets a reviewer, gate (S966, adj 982) or
	// architect (S1456, adj 1025) copy a worktree file into its temp dir for a
	// revert or mutation probe.
	if writeTMP && (req.Role == engine.RoleReviewer || req.Role == engine.RoleGate || req.Role == engine.RoleArchitect) {
		allowlist = append(slices.Clone(allowlist), engine.ReviewerTempCopies(req.Worktree, req.TMPDir)...)
	}
	// The temp-dir Python grant (adj 1268, S1130, and adj 1390 and 1391 for the
	// spec check and spec draft) lets a reviewer, gate, spec check or spec draft
	// run its own script from its temp dir in isolated mode. The claude-local hook
	// gets it too, because it is in allowlist when the hook list is built.
	if writeTMP && (req.Role == engine.RoleReviewer || req.Role == engine.RoleGate || req.Role == engine.RoleSpecCheck || req.Role == engine.RoleSpecDraft) {
		allowlist = append(slices.Clone(allowlist), engine.ReviewerTempPython(req.TMPDir)...)
	}
	// The temp CLI run grant (S1325, adj 1357) lets a reviewer or gate run the
	// worktree's CLI with go run, pinned to its temp dir. The claude-local hook
	// gets it too, because it is in allowlist when the hook list is built.
	if writeTMP && (req.Role == engine.RoleReviewer || req.Role == engine.RoleGate) {
		allowlist = append(slices.Clone(allowlist), engine.ReviewerTempCLIRun(req.Worktree, req.TMPDir)...)
	}
	// The temp Go run grant (S1263, adj 1329) lets a read-only architect, reviewer
	// or gate run probe.go from its temp dir with go run. writeTMP also covers the
	// spec roles, which get none of this. The claude-local hook gets it too.
	if writeTMP && (req.Role == engine.RoleArchitect || req.Role == engine.RoleReviewer || req.Role == engine.RoleGate) {
		allowlist = append(slices.Clone(allowlist), engine.ReviewerTempGoRun(req.TMPDir)...)
	}
	// The compare grant (S1243, owner decision of 2026-12-11) lets a read-only
	// reviewer with a run refs dir run cmp or diff from a reference copy to a
	// worktree file. The claude-local hook gets the same entries here.
	if req.ReadOnly && req.Role == engine.RoleReviewer && req.RefsDir != "" {
		allowlist = append(slices.Clone(allowlist), engine.ReviewerRefsCompare(req.RefsDir, req.Worktree)...)
	}
	// The listing grant (S1262, adj 1328; S1346, adj 1364) lets any Claude role
	// with a refs dir run a plain ls on the dir and each real directory under it,
	// at any depth. The claude-local hook gets the same entries, because it is in
	// allowlist.
	if req.RefsDir != "" {
		allowlist = append(slices.Clone(allowlist), engine.RefsDirListings(req.RefsDir)...)
	}
	addDir := ""
	if req.Vendor == "claude-local" && req.ProgressFile != "" {
		if !filepath.IsAbs(req.ProgressFile) || filepath.Clean(req.ProgressFile) != req.ProgressFile {
			return engine.Result{}, fmt.Errorf("progress file must be an absolute clean path")
		}
		// Edit(path) governs both Edit and Write. Escape gitignore characters
		// so a project path never turns this exact-file grant into a wildcard.
		escape := strings.NewReplacer(`\`, `\\`, "*", `\*`, "?", `\?`, "[", `\[`, "]", `\]`, "!", `\!`)
		allowlist = append(slices.Clone(allowlist), "Edit(/"+escape.Replace(filepath.ToSlash(req.ProgressFile))+")")
		addDir = filepath.Dir(req.ProgressFile)
	}
	live := newLiveRedactor(r.env, req.OnLive)
	hookCommand := ""
	finishApproval := func() []runrec.DeniedCommand { return nil }
	// A cloud write role runs the same path-checking hook (owner answer
	// launch.cloud-remove-paths, 2026-11-18), so a removal outside the
	// worktree is denied there too. A failed setup stops the role before launch.
	if (req.Vendor == "claude-local" || (req.Vendor == "claude" && !req.ReadOnly)) && r.approval != nil {
		var err error
		hookAllow := allowlist
		if writeTMP && req.Vendor == "claude-local" {
			hookAllow = append(slices.Clone(allowlist), claude.EditRules(req.TMPDir)...)
		}
		if writeDir != "" && req.Vendor == "claude-local" {
			hookAllow = append(slices.Clone(hookAllow), claude.EditRules(writeDir)...)
		}
		hookCommand, finishApproval, err = r.approval(ctx, req, hookAllow, addDir)
		if err != nil {
			return engine.Result{}, err
		}
		defer finishApproval()
	}
	systemFile := ""
	if req.Vendor == "claude-local" {
		dir := req.TempDir
		if dir == "" {
			var err error
			if dir, err = os.MkdirTemp("", "ork-local-"); err != nil {
				return engine.Result{}, err
			}
			defer os.RemoveAll(dir)
		}
		// ork's own system prompt replaces Claude Code's default one (S364).
		systemFile = filepath.Join(dir, "local-system.md")
		if err := os.WriteFile(systemFile, []byte(roles.LocalSystemPrompt()), 0o600); err != nil {
			return engine.Result{}, fmt.Errorf("write local system prompt: %w", err)
		}
	}
	var message claude.Usage
	used := 0
	lastContext := 0
	total := func(u claude.Usage) int {
		return int(u.InputTokens + u.OutputTokens + u.CacheReadTokens + u.CacheCreationTokens)
	}
	// S2136: a local round's split of usage. A session that ends with no result
	// keeps the split its streamed messages reported (streamedDone holds the
	// messages before the current one).
	split := func(u claude.Usage) engine.RoundUsage {
		return engine.RoundUsage{Input: int(u.InputTokens + u.CacheCreationTokens + u.CacheReadTokens), Cached: int(u.CacheReadTokens), Output: int(u.OutputTokens)}
	}
	addSplit := func(a, b engine.RoundUsage) engine.RoundUsage {
		return engine.RoundUsage{Input: a.Input + b.Input, Cached: a.Cached + b.Cached, Output: a.Output + b.Output}
	}
	var streamedDone engine.RoundUsage
	var servedModel string
	// Cloud haiku request counts (S2226): message_start events only, since
	// assistant lines repeat a request's usage.
	haiku := cloudHaiku(req.Vendor, req.Model)
	haikuRequests, haikuLongRequests := 0, 0
	processTemp := req.TMPDir
	if processTemp == "" {
		processTemp = req.TempDir
	}
	// A claude-local assistant message that streams more than
	// localStreamCapBytes of text ends its session (S1240, adj 962).
	callCtx, endStream := context.WithCancel(ctx)
	defer endStream()
	streamed, capped := 0, false
	env := claudeEnv(engine.NoEditorEnv(engine.ToolsPathEnv(r.root, r.env)), processTemp, req.Vendor)
	if haiku {
		env = roleEnv(env, map[string]string{"CLAUDE_CODE_AUTO_COMPACT_WINDOW": haikuCompactWindow})
	}
	if req.RefsDir != "" {
		env = roleEnv(env, map[string]string{refsDirEnv: req.RefsDir})
	}
	if len(req.CitedPaths) > 0 {
		env = roleEnv(env, map[string]string{citedPathsEnv: strings.Join(req.CitedPaths, "\n")})
	}
	// A round with no allowlist must hold no ORK_ALLOWLIST, even one it inherited.
	if len(allowlist) > 0 {
		env = roleEnv(env, map[string]string{allowlistEnv: strings.Join(allowlist, "\n")})
	} else {
		env = slices.DeleteFunc(slices.Clone(env), func(entry string) bool { return strings.HasPrefix(entry, allowlistEnv+"=") })
	}
	round, err := call(callCtx, claude.Spec{Bin: req.Vendor, Dir: req.Worktree, AddDir: addDir, TMPDir: req.TMPDir, RefsDir: req.RefsDir, CitedPaths: req.CitedPaths, WriteDir: writeDir, WriteTMP: writeTMP, Env: env, Prompt: req.Brief, Model: req.Model, Effort: req.Effort,
		HookCommand: hookCommand, SystemPromptFile: systemFile,
		ReadOnly: req.ReadOnly, Allowlist: allowlist, KeepSkills: req.Role == engine.RoleUI, Resume: req.Resume, ReportFile: req.ReportPath, OnStart: req.OnStart, OnEvent: func(ev claude.Event) {
			if haiku && ev.UsageStart {
				haikuRequests++
				if ev.ContextTokens > haikuLongPromptTokens {
					haikuLongRequests++
				}
			}
			// S2136, adj 1417: text and usage events carry model output; init does not.
			if req.OnOutput != nil && (ev.Kind == claude.EventTextDelta || ev.Kind == claude.EventUsage) {
				req.OnOutput()
			}
			if ev.UsageStart && servedModel == "" && ev.Model != "" {
				servedModel = ev.Model
			}
			if ev.ContextTokens > 0 {
				lastContext = ev.ContextTokens
			}
			if ev.ContextTokens > 0 && req.OnContext != nil {
				req.OnContext(ev.ContextTokens)
			}
			switch ev.Kind {
			case claude.EventTextDelta:
				live.send(ev.Text, 0, false)
				if req.Vendor == "claude-local" && !capped {
					if streamed += len(ev.Text); streamed > localStreamCapBytes {
						capped = true
						endStream()
					}
				}
			case claude.EventUsage:
				before := total(message)
				if ev.UsageStart {
					streamedDone = addSplit(streamedDone, split(message))
					message = ev.Usage
					before = 0
					streamed = 0
				} else {
					if ev.Usage.InputTokens != 0 {
						message.InputTokens = ev.Usage.InputTokens
					}
					if ev.Usage.CacheReadTokens != 0 {
						message.CacheReadTokens = ev.Usage.CacheReadTokens
					}
					if ev.Usage.CacheCreationTokens != 0 {
						message.CacheCreationTokens = ev.Usage.CacheCreationTokens
					}
					message.OutputTokens = ev.Usage.OutputTokens
				}
				delta := total(message) - before
				used += delta
				live.usage(delta)
			}
			if req.OnEvent != nil {
				req.OnEvent()
			}
		}, FixtureDir: r.fixtureDir})
	live.send("", 0, true)
	class := exitClassOf(round.Class)
	// CostUSD is the session's running cost; the engine records the step's own
	// (engine.stepUsage, S380).
	result := engine.Result{Exit: class, Reason: round.Reason, Session: round.SessionID, Report: round.Report, CostUSD: round.Usage.CostUSD,
		Tokens:        int(round.Usage.InputTokens + round.Usage.OutputTokens + round.Usage.CacheReadTokens + round.Usage.CacheCreationTokens),
		HaikuRequests: haikuRequests, HaikuLongRequests: haikuLongRequests}
	if req.Vendor == "claude-local" {
		result.ServedModel = servedModel
		// S2136: the input total counts every input kind; the cache read is its cached part.
		result.Usage = split(round.Usage)
		if round.Result == nil {
			// No result event: the session ended mid-stream, so keep the split of the
			// messages it streamed, including the one in progress.
			result.Usage = addSplit(streamedDone, split(message))
		}
	}
	if req.Vendor == "claude-local" && err != nil && round.Result == nil {
		result.Tokens = max(used, lastContext)
	}
	// The capped session is an error exit, not a cancelled one, so the engine
	// falls back to the next row (S1238). A cancel from the caller stays one.
	if capped && ctx.Err() == nil {
		class, err = engine.ExitError, nil
		result.Exit, result.Reason = class, localStreamCapReason
	}
	for _, d := range round.Denials {
		result.Denials = append(result.Denials, runrec.DeniedCommand{Tool: d.ToolName, Command: d.Detail()})
	}
	// Hook denials need not appear in Claude's permission_denials. Preserve
	// them independently, without double-counting a vendor-reported copy.
	hookDenials := finishApproval()
	result.ApprovalDenials = len(hookDenials)
	matched := 0
	for i := range result.Denials {
		denial := &result.Denials[i]
		for j, hook := range hookDenials {
			// The vendor's copy has no reason, so match on the call alone and
			// give the copy the hook's reason (S1731).
			if hook.Tool == denial.Tool && hook.Command == denial.Command {
				denial.Reason = hook.Reason
				hookDenials = append(hookDenials[:j], hookDenials[j+1:]...)
				matched++
				break
			}
		}
	}
	result.Denials = append(result.Denials, hookDenials...)
	// S1410, adj 1007: a hook deny does not end a Claude Code round (the model
	// gets the reason and goes on), so when every reported denial is one of
	// ork's own approval-hook denials, they are not the round's cause. Such a
	// round is classified by its result alone, and by stderr as any
	// unclassified round is. A stream-capped round keeps its error exit. The
	// denials and their count stay in the result.
	if round.Class == claude.ClassDenied && round.Result != nil && len(round.Denials) > 0 && matched == len(round.Denials) && !capped {
		alone := *round.Result
		alone.Denials = nil
		c, reason := claude.ClassifyRound(round.ExitCode, &alone, round.Stderr)
		class = exitClassOf(c)
		result.Exit, result.Reason = class, reason
		round.Reason = reason
	}
	// A stalled local stream is a connection exit (S1464). This comes after the
	// reclassification above, so a stall with hook denials is one too (adj
	// 1152). A stream-capped round is an error exit by now and stays one.
	if req.Vendor == "claude-local" && class == engine.ExitUnclassified && localStreamStall(round) {
		class = engine.ExitConnection
		result.Exit, result.Reason = class, engine.LocalStreamStallReason+round.Reason
	}
	// A round that did not exit ok keeps the end of its stderr and stream tail,
	// redacted, so a quick error exit with no report still says why (S1218,
	// *proposed*). A cancelled round's stderr and tail are kept as well.
	if err != nil || class != engine.ExitOK {
		result.ExitTail = exitTail(round.Stderr, round.Tail, secretValues(r.env))
	}
	return result, err
}

// exitClassOf maps a Claude round class to the engine's exit class. A class
// it does not name, such as denied, is an error exit.
func exitClassOf(c claude.Class) engine.ExitClass {
	switch c {
	case claude.ClassOK:
		return engine.ExitOK
	case claude.ClassUnclassified:
		return engine.ExitUnclassified
	case claude.ClassRateLimited:
		return engine.ExitRateLimited
	case claude.ClassOutOfCredits:
		return engine.ExitOutOfCredits
	case claude.ClassConnection:
		return engine.ExitConnection
	}
	return engine.ExitError
}

// exitTailStderrBytes is how much of a failed round's stderr its exit log keeps
// (S1218, *proposed*).
const exitTailStderrBytes = 4096

// exitTail is a failed round's exit log text: the last exitTailStderrBytes of
// stderr, then the stream tail (already bounded by the adapter), each cut at a
// rune start and with every secret value replaced by [redacted]. A part with
// nothing in it after that is written as (empty) (S1268, *proposed*), so a
// reader can tell it from a lost one.
func exitTail(stderr []byte, tail string, secrets []string) string {
	redact := func(s string) string {
		for _, secret := range secrets {
			s = strings.ReplaceAll(s, secret, "[redacted]")
		}
		return s
	}
	runeStart := func(s string) string {
		for len(s) > 0 && !utf8.RuneStart(s[0]) {
			s = s[1:]
		}
		return s
	}
	// Redact the whole stderr, then cut to the bound: a cut made before the
	// redaction could split a secret and leave part of it (round.Stderr is
	// already held whole in memory by the adapter).
	errText := redact(string(stderr))
	if len(errText) > exitTailStderrBytes {
		errText = errText[len(errText)-exitTailStderrBytes:]
	}
	errText, tail = runeStart(errText), runeStart(redact(tail))
	part := func(s string) string {
		if s = strings.TrimRight(s, "\n"); s == "" {
			return "(empty)"
		}
		return s
	}
	return "stderr:\n" + part(errText) + "\n\nstream tail:\n" + part(tail) + "\n"
}

// localEventsBytes is how much of a codex-local round's raw --json event stream
// its exit log keeps when the round is flagged as a no-output stall (S2137,
// *proposed*).
const localEventsBytes = 256 << 10

// localEvents is the end of a codex-local round's raw event stream for its exit
// log (S2137). Every secret value, in its raw form and in the JSON-escaped form
// the stream holds, is replaced by [redacted] over the whole text first, so the
// cut cannot leave part of a secret. Then only the last localEventsBytes bytes
// are kept, from the byte after the first newline in them, so the text starts on
// a whole line. A window with no newline is kept raw, as the owner decided
// (adj 1429).
func localEvents(stdout []byte, secrets []string) string {
	text := string(stdout)
	for _, secret := range secrets {
		text = strings.ReplaceAll(text, jsonStringBody(secret), "[redacted]")
		text = strings.ReplaceAll(text, secret, "[redacted]")
	}
	if len(text) <= localEventsBytes {
		return text
	}
	window := text[len(text)-localEventsBytes:]
	i := strings.IndexByte(window, '\n')
	if i < 0 {
		return window
	}
	return window[i+1:]
}

// jsonStringBody is s as it reads between the quotes of a JSON string (S2137).
// HTML escaping is off, so <, > and & stay as they are, as a vendor stream
// writes them.
func jsonStringBody(s string) string {
	var b strings.Builder
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(s); err != nil {
		return s
	}
	// Encode writes the quoted string and a newline; keep what lies between.
	return strings.TrimSuffix(strings.TrimSuffix(b.String(), "\n"), `"`)[1:]
}

// vendorRunner dispatches cloud identities and local launchers to the same
// adapters, with independent environments and fixture directories.
type vendorRunner struct{ claude, codex, grok, claudeLocal, codexLocal, grokLocal engine.Runner }

// vendorNames are the vendor names ork accepts, the one list behind
// supportsVendor and every error that names the vendors.
var vendorNames = []string{"claude", "codex", "grok", "claude-local", "codex-local", "grok-local"}

// Vendors returns the vendor names ork accepts, in the order its errors list
// them. The caller may change the slice.
func Vendors() []string { return slices.Clone(vendorNames) }

func supportsVendor(v string) bool { return slices.Contains(vendorNames, v) }

// vendorList is the text the errors give for the vendors ork accepts.
func vendorList() string { return strings.Join(vendorNames, ", ") }

func (r vendorRunner) Run(ctx context.Context, req engine.Request) (engine.Result, error) {
	switch req.Vendor {
	case "claude":
		return r.claude.Run(ctx, req)
	case "codex":
		return r.codex.Run(ctx, req)
	case "grok":
		return r.grok.Run(ctx, req)
	case "claude-local":
		return r.claudeLocal.Run(ctx, req)
	case "codex-local":
		return r.codexLocal.Run(ctx, req)
	case "grok-local":
		return r.grokLocal.Run(ctx, req)
	default:
		return engine.Result{}, fmt.Errorf("unsupported vendor %q", req.Vendor)
	}
}

type codexRunner struct {
	fixtureDir string
	env        []string
	root       string // the project root, for ROOT/.tools/node/bin (S1829)
	round      func(context.Context, codex.Spec) (codex.Round, error)
}

func (r codexRunner) Run(ctx context.Context, req engine.Request) (engine.Result, error) {
	dir, readOnly := req.Worktree, req.ReadOnly
	// The temp directory is no Git repository, so the round skips the check (S2170).
	skipGit := false
	// S670, adj 685, 851 and 852: probe 13 uses renders as -C so the
	// worktree stays read-only. Resume uses the same fields, so its writable
	// roots are TempDir, TMPDIR and renders, not the worktree. That resume
	// shape is unverified (no probe).
	if req.ReadOnly && req.Role == engine.RoleUI && req.TempDir != "" {
		dir = filepath.Join(req.TempDir, "renders")
		if err := os.MkdirAll(dir, 0o700); err != nil {
			return engine.Result{}, err
		}
		readOnly, skipGit = false, true
	}
	// S2170, adj 1406: a read-only reviewer or gate starts in its temp directory
	// with workspace-write, so go test can run there and only that directory is
	// writable. The round already created the directory.
	if req.ReadOnly && (req.Role == engine.RoleReviewer || req.Role == engine.RoleGate) && req.TempDir != "" {
		dir, readOnly, skipGit = req.TempDir, false, true
	}
	call := r.round
	if call == nil {
		call = codex.Run
	}
	live := newLiveRedactor(r.env, req.OnLive)
	// streamed holds the agent messages of the round, for the exit tail (S1732).
	var streamed strings.Builder
	env := codexEnv(engine.NoEditorEnv(engine.ToolsPathEnv(r.root, r.env)), req.TempDir)
	if req.TMPDir != "" {
		env = roleEnv(env, map[string]string{"TMPDIR": req.TMPDir})
	}
	round, err := call(ctx, codex.Spec{Bin: req.Vendor, Dir: dir, AddDir: req.TempDir, TMPDir: req.TMPDir, Env: env, Prompt: req.Brief, Model: req.Model, Effort: req.Effort, ReadOnly: readOnly, SkipGitCheck: skipGit, Resume: req.Resume, ReportFile: req.ReportPath, OnStart: req.OnStart, OnEvent: func(ev codex.Event) {
		// S2136, adj 1417: codex reports whole items, so each item counts as output.
		if req.OnOutput != nil && strings.HasPrefix(ev.Type, "item.") {
			req.OnOutput()
		}
		if ev.Type == "item.completed" && ev.Item != nil && ev.Item.Type == "agent_message" {
			live.send(ev.Item.Text+"\n", 0, false)
			streamed.WriteString(ev.Item.Text + "\n")
		}
		if ev.Type == "turn.completed" {
			live.usage(ev.Usage.InputTokens + ev.Usage.OutputTokens)
			// S1634, adj 1094: the end-of-turn input total is the only context
			// size codex reports.
			if req.OnContext != nil {
				req.OnContext(ev.Usage.InputTokens)
			}
		}
		if req.OnEvent != nil {
			req.OnEvent()
		}
	}, FixtureDir: r.fixtureDir})
	live.send("", 0, true)
	class := engine.ExitError
	switch round.Exit {
	case codex.ExitOK:
		class = engine.ExitOK
	case codex.ExitUnclassified:
		class = engine.ExitUnclassified
	case codex.ExitOutOfCredits:
		class = engine.ExitOutOfCredits
	case codex.ExitRateLimited:
		class = engine.ExitRateLimited
	}
	result := engine.Result{Exit: class, Reason: round.Reason, Session: round.Session, Report: round.Report, Tokens: round.Tokens}
	if req.Vendor == "codex-local" {
		// S2136: the turn's usage, with the cached input as its cached part.
		result.Usage = engine.RoundUsage{Input: round.Usage.InputTokens, Cached: round.Usage.CachedInputTokens, Output: round.Usage.OutputTokens}
		// S2137: the redacted end of the raw event stream, whatever the exit, for
		// the exit log of a round flagged as a no-output stall.
		result.Events = localEvents(round.Stdout, secretValues(r.env))
	}
	// A round that did not exit ok keeps the end of its stderr and of the agent
	// messages it streamed, redacted (S1732, like S1218 for claude). The text is
	// redacted before it is cut, so the bound cannot split a secret.
	if err != nil || class != engine.ExitOK {
		secrets := secretValues(r.env)
		tail := streamed.String()
		for _, secret := range secrets {
			tail = strings.ReplaceAll(tail, secret, "[redacted]")
		}
		if len(tail) > exitTailStderrBytes {
			tail = tail[len(tail)-exitTailStderrBytes:]
		}
		result.ExitTail = exitTail(round.Stderr, tail, secrets)
	}
	return result, err
}

// grokRunner connects the engine's vendor-neutral request to the grok adapter
// (S72, *proposed*). TempDir is not used. A read-only role runs in plan mode;
// a write role runs in dontAsk mode with allow rules built from
// Request.Allowlist (S305, adj 373).
type grokRunner struct {
	fixtureDir string
	env        []string
	root       string // the project root, for ROOT/.tools/node/bin (S1829)
	round      func(context.Context, grok.Spec) (grok.Round, error)
}

func (r grokRunner) Run(ctx context.Context, req engine.Request) (engine.Result, error) {
	call := r.round
	if call == nil {
		call = grok.Run
	}
	live := newLiveRedactor(r.env, req.OnLive)
	round, err := call(ctx, grok.Spec{Bin: req.Vendor, Dir: req.Worktree, Env: engine.NoEditorEnv(engine.ToolsPathEnv(r.root, r.env)), Prompt: req.Brief, Model: req.Model, Effort: req.Effort, Allowlist: req.Allowlist, ReadOnly: req.ReadOnly, Resume: req.Resume, ReportFile: req.ReportPath, OnStart: req.OnStart, OnEvent: func(ev grok.Event) {
		if text, ok := ev.TextDelta(); ok {
			live.send(text, 0, false)
		}
		if ev.Type == "result" && ev.Usage != nil {
			live.usage(ev.Usage.Total())
		}
		if req.OnEvent != nil {
			req.OnEvent()
		}
	}, FixtureDir: r.fixtureDir})
	live.send("", 0, true)
	class := engine.ExitError
	switch round.Exit {
	case grok.ExitOK:
		class = engine.ExitOK
	case grok.ExitUnclassified:
		class = engine.ExitUnclassified
	case grok.ExitOutOfCredits:
		class = engine.ExitOutOfCredits
	case grok.ExitConnection:
		class = engine.ExitConnection
	}
	return engine.Result{Exit: class, Reason: round.Reason, Session: round.Session, Report: round.Report, Tokens: round.Tokens}, err
}

// refsDirEnv names the run's refs dir in a Claude round's environment, so
// `ork api outline`, `sym` and `refs` can read it (S1111, adj 988). The name is
// *proposed*; adj 988 decides a new variable, not its name. internal/cli
// declares the same name.
const refsDirEnv = "ORK_REFS_DIR"

// citedPathsEnv names the paths the slice cites outside the worktree, one per
// line, in a Claude round's environment, so `ork api outline`, `sym` and `refs`
// can read them (S1135, adj 1273). The name is *proposed*. internal/cli declares
// the same name.
const citedPathsEnv = "ORK_CITED_PATHS"

// allowlistEnv names the role's Bash allowlist, one entry per line, in a Claude
// round's environment, so `ork api run-split` runs a command only when that
// allowlist admits it (S1380, adj 1379). The name is *proposed*. internal/cli
// declares the same name.
const allowlistEnv = "ORK_ALLOWLIST"

// roleEnv returns base (the process environment when nil) with each named
// variable set to the given value, replacing every inherited entry of that
// name. With nothing to set it returns base unchanged. base is not modified.
func roleEnv(base []string, set map[string]string) []string {
	if len(set) == 0 {
		return base
	}
	if base == nil {
		base = os.Environ()
	}
	env := make([]string, 0, len(base)+len(set))
	for _, entry := range base {
		name, _, _ := strings.Cut(entry, "=")
		if _, replaced := set[name]; !replaced {
			env = append(env, entry)
		}
	}
	for _, name := range slices.Sorted(maps.Keys(set)) {
		env = append(env, name+"="+set[name])
	}
	return env
}

// localBashOutputCap is the character cap on one Bash result for a claude-local
// role (S360, *proposed*, roles.local-output-cap). The Claude Code CLI reads it
// from BASH_MAX_OUTPUT_LENGTH. The owner measured the variable on 2026-11-12
// (claude 2.1.322): with 2000 set, an 18.9 KB output became a "persisted-output"
// notice with a ~2.2 KB preview. The owner chose 10000 for local roles.
const localBashOutputCap = "10000"

// localAPITimeout is Claude Code's request timeout, in milliseconds, for a
// claude-local role (S1405, adj 1008): 30 minutes, under the 90-minute local
// role limit (adj 315). A turn on a busy shared local server can pass Claude
// Code's 600000 ms default. Claude Code names the variable and the default in
// its "Request timed out" error.
const localAPITimeout = "1800000"

// localStreamIdleTimeout is Claude Code's stream idle timeout, in
// milliseconds, for a claude-local role (S1463, adj 1008): 30 minutes (the
// maximum Claude Code states), under the 90-minute local role limit (adj 315).
// A long prompt on a busy shared local server can pass the 300000 ms default
// before its first token. Claude Code names the variable, the default and the
// maximum in its "No data arrived" error.
const localStreamIdleTimeout = "1800000"

// lastEnvValue returns the value of the last entry named name in env, which is
// the one os/exec keeps when a name repeats, or "" when there is none.
func lastEnvValue(env []string, name string) string {
	value := ""
	for _, entry := range env {
		if k, v, ok := strings.Cut(entry, "="); ok && k == name {
			value = v
		}
	}
	return value
}

// goCacheEnv returns the Go module and build cache paths for a Claude role
// (S1635), read from base (the process environment when nil). The allowed
// `HOME=T ... go -C W run` form moves HOME, and Go derives its default
// GOMODCACHE and GOCACHE from HOME, so the run would download modules and
// rebuild again. A value already set in base is kept. The defaults are Go's:
// GOMODCACHE is the first GOPATH entry plus pkg/mod, else HOME/go/pkg/mod;
// GOCACHE is HOME/Library/Caches/go-build on darwin, else XDG_CACHE_HOME or
// HOME/.cache, plus go-build. A `go env -w` file is not read (residual risk).
// With no HOME it returns nothing.
func goCacheEnv(base []string) map[string]string {
	if base == nil {
		base = os.Environ()
	}
	home := lastEnvValue(base, "HOME")
	if home == "" {
		return nil
	}
	set := map[string]string{}
	if mod := lastEnvValue(base, "GOMODCACHE"); mod != "" {
		set["GOMODCACHE"] = mod
	} else {
		root := filepath.Join(home, "go")
		for _, dir := range filepath.SplitList(lastEnvValue(base, "GOPATH")) {
			if dir != "" {
				root = dir
				break
			}
		}
		set["GOMODCACHE"] = filepath.Join(root, "pkg", "mod")
	}
	if cache := lastEnvValue(base, "GOCACHE"); cache != "" {
		set["GOCACHE"] = cache
	} else if runtime.GOOS == "darwin" {
		set["GOCACHE"] = filepath.Join(home, "Library", "Caches", "go-build")
	} else if xdg := lastEnvValue(base, "XDG_CACHE_HOME"); xdg != "" {
		set["GOCACHE"] = filepath.Join(xdg, "go-build")
	} else {
		set["GOCACHE"] = filepath.Join(home, ".cache", "go-build")
	}
	return set
}

// claudeEnv points the role's TMPDIR at its own temp directory (S271,
// *proposed*), so it needs no "env TMPDIR=DIR" prefix or mkdir. The role's
// directory wins over a vendor_env TMPDIR. A claude-local role also gets the
// Bash output cap (S360), the API timeout (S1405) and the stream idle timeout
// (S1463). A Claude role also gets the Go cache paths (S1635), so a HOME prefix
// does not move them.
func claudeEnv(base []string, tempDir, vendor string) []string {
	set := map[string]string{}
	maps.Copy(set, goCacheEnv(base))
	if tempDir != "" {
		set["TMPDIR"] = tempDir
	}
	if vendor == "claude-local" {
		set["BASH_MAX_OUTPUT_LENGTH"] = localBashOutputCap
		set["API_TIMEOUT_MS"] = localAPITimeout
		set["CLAUDE_STREAM_IDLE_TIMEOUT_MS"] = localStreamIdleTimeout
	}
	return roleEnv(base, set)
}

// codexEnv keeps the role's Go build cache inside its writable temp directory
// (S87) and points TMPDIR there too (S271, *proposed*).
func codexEnv(base []string, tempDir string) []string {
	if tempDir == "" {
		return base
	}
	return roleEnv(base, map[string]string{"GOCACHE": filepath.Join(tempDir, "gocache"), "TMPDIR": tempDir})
}

// liveRedactor withholds a possible secret prefix across assistant text events.
// Only redacted text is passed to the engine's in-memory ring.
type liveRedactor struct {
	secrets []string
	pending string
	emit    func(engine.Live)
}

func newLiveRedactor(env []string, emit func(engine.Live)) *liveRedactor {
	return &liveRedactor{emit: emit, secrets: secretValues(env)}
}

// secretValues returns the values a role's output must not show: those of env
// (the process environment when nil) whose name holds KEY, TOKEN, SECRET,
// PASSWORD or CREDENTIAL and that have 8 or more runes, longest first. The live
// ring and the exit log both use it (S1218).
func secretValues(env []string) []string {
	var secrets []string
	if env == nil {
		env = os.Environ()
	}
	for _, entry := range env {
		name, value, ok := strings.Cut(entry, "=")
		if !ok || utf8.RuneCountInString(value) < 8 {
			continue
		}
		name = strings.ToUpper(name)
		for _, word := range []string{"KEY", "TOKEN", "SECRET", "PASSWORD", "CREDENTIAL"} {
			if strings.Contains(name, word) {
				secrets = append(secrets, value)
				break
			}
		}
	}
	// Prefer the longest matching value when secrets share a prefix.
	sort.Slice(secrets, func(i, j int) bool { return len(secrets[i]) > len(secrets[j]) })
	return secrets
}
func (r *liveRedactor) send(text string, tokens int, flush bool) {
	if r.emit == nil {
		return
	}
	r.pending += text
	var out strings.Builder
	for len(r.pending) > 0 {
		match := ""
		wait := false
		for _, secret := range r.secrets {
			if len(r.pending) < len(secret) && strings.HasPrefix(secret, r.pending) {
				if flush {
					match = r.pending
				} else {
					wait = true
				}
				break
			}
			if strings.HasPrefix(r.pending, secret) {
				match = secret
				break
			}
		}
		if wait {
			break
		}
		if match != "" {
			out.WriteString("***")
			r.pending = r.pending[len(match):]
		} else {
			out.WriteByte(r.pending[0])
			r.pending = r.pending[1:]
		}
	}
	if out.Len() > 0 || tokens != 0 {
		r.emit(engine.Live{Text: out.String(), Tokens: tokens})
	}
}

func (r *liveRedactor) usage(tokens int) {
	if r.emit != nil {
		r.emit(engine.Live{Tokens: tokens, UsageKnown: true})
	}
}
