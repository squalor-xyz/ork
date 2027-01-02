// SPDX-License-Identifier: GPL-3.0-or-later

package claude

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"
)

type ToolCall struct {
	ToolName       string          `json:"tool_name"`
	ToolInput      json.RawMessage `json:"tool_input"`
	TranscriptPath string          `json:"transcript_path"`
	SessionID      string          `json:"session_id"`
	CWD            string          `json:"cwd"`
}
type Approval struct {
	Decision string `json:"decision"`
	Reason   string `json:"reason"`
}
type ApprovalPolicy struct {
	Worktree, Scratch, AddDir, ToolResults string
	TempDir, TMPDir, ReportFile            string
	Allowlist                              []string
	// Role selects the Read cap (roles.local-read-cap, *proposed*). The
	// implementer is capped at 150 lines. Every other role, including an
	// empty role, keeps the 500-line cap.
	Role string
	// PathsOnly is the cloud write role's policy (owner answers
	// launch.cloud-hook-scope and launch.cloud-hook-passthrough). The hook
	// denies a path outside the worktree, a recursive rm, a removal or move
	// whose paths it cannot check, an unscoped Grep (adj 1470) and an rg call
	// that the allowlist does not grant (S1847, adj 457). It never
	// asks the owner, applies no Read cap and adds no read-only grant. Every
	// other call gets DecisionDefer, so the CLI's own allowlist and deny rules
	// decide it, as before the hook.
	PathsOnly bool
	// RefsDir is the run's read-only reference copies dir (S1223, adj 959).
	// Read, Grep and Glob may name a path under it; every other use of such a
	// path is still outside the worktree. An exact `ls` Allowlist entry may name
	// it too (S1262, adj 1328): the runner adds one for the dir and each real
	// directory under it, at any depth (S1346, adj 1364). A flag or a path with no
	// entry of its own does not match.
	RefsDir string
	// CitedPaths are the files and dirs outside the worktree the slice cites
	// (adj 1029). Read, Grep and Glob may name them and, for a cited file, its
	// directory (adj 1243). An `ork api outline`, `sym` or `refs` command may name
	// a cited file or a path under a cited dir (S1135, adj 1273), and a Bash word
	// may otherwise name one only in a command that is an exact Allowlist entry.
	CitedPaths []string
}

const (
	implementerReadCap = 150
	readOnlyReadCap    = 500
)

// ApprovalDetail is the whole tool input of a call, for the owner (S370): the
// command of a Bash call, else the file path of a file tool, else the compact
// JSON of the input. It is never cut, because an allow depends on every token.
// Newlines and tabs stay, as a newline separates commands; CR becomes a newline
// and other control characters are removed. Denial log details keep their
// command/path-only contract and 200-character cap (Denial.Detail).
func (c ToolCall) ApprovalDetail() string {
	text := (Denial{ToolInput: c.ToolInput}).rawDetail()
	if text == "" {
		var compact bytes.Buffer
		if err := json.Compact(&compact, c.ToolInput); err != nil {
			return ""
		}
		text = compact.String()
	}
	return strings.Map(func(r rune) rune {
		if r == '\n' || r == '\t' || !unicode.IsControl(r) {
			return r
		}
		return -1
	}, strings.NewReplacer("\r\n", "\n", "\r", "\n").Replace(text))
}

// Evaluate applies hard path/read rules before consulting the role allowlist.
// An ask is resolved by the daemon, never by Claude's permission classifier.
func (p ApprovalPolicy) Evaluate(call ToolCall) Approval {
	answer := p.evaluate(call)
	if p.PathsOnly && answer.Decision != "deny" {
		// The hook has no objection: the CLI's own allowlist and deny rules
		// decide, as they did before the hook (launch.cloud-hook-passthrough).
		return Approval{DecisionDefer, "cloud hook checks paths only; the CLI allowlist decides"}
	}
	return answer
}

// DecisionDefer is the result of a PathsOnly policy for a call it does not
// deny. The hook prints no permission decision for it, and the daemon neither
// asks the owner nor counts a denial.
const DecisionDefer = "defer"

// removalCommand reports whether a Bash command removes or moves files: an
// rm word, or git with an mv word. The words of a compound command are all
// scanned, so a removal behind && or ; is still found.
func removalCommand(words []shellWord) bool {
	git, mv := false, false
	for _, word := range words {
		switch word.text {
		case "rm":
			return true
		case "git":
			git = true
		case "mv":
			mv = true
		}
	}
	return git && mv
}

// noIndexDiffOperands reports a single `git diff --no-index` command (adj 1494),
// optionally with `-C DIR`, with no shell operators, comment or expansion,
// with `--no-index` before any `--`. Only such a command may name /dev/null,
// and only as a diff input operand (not as an option value such as the
// `--output` destination); it returns the operand word indices, or nil.
func noIndexDiffOperands(command string) map[int]bool {
	stages, ops, valid, comment := scanShellStages(command)
	if !valid || ops != "" || comment || len(stages) != 1 {
		return nil
	}
	words := stages[0]
	for _, w := range words {
		if w.expansion {
			return nil
		}
	}
	i := 0
	if len(words) == 0 || words[0].text != "git" {
		return nil
	}
	i++
	if i+1 < len(words) && words[i].text == "-C" {
		i += 2
	}
	if i >= len(words) || words[i].text != "diff" {
		return nil
	}
	operands := make(map[int]bool)
	found := false
	afterDashDash := false
	for j := i + 1; j < len(words); j++ {
		text := words[j].text
		if afterDashDash {
			operands[j] = true
			continue
		}
		if text == "--" {
			if !found {
				return nil
			}
			afterDashDash = true
			continue
		}
		if text == "--no-index" {
			found = true
			continue
		}
		if strings.HasPrefix(text, "--") {
			if _, _, ok := strings.Cut(text, "="); ok {
				continue
			}
			// Options taking a separate value; the value is not an operand.
			switch text {
			case "--output", "--src-prefix", "--dst-prefix", "--diff-algorithm", "--ignore-matching-lines":
				j++
			}
			continue
		}
		if strings.HasPrefix(text, "-") && len(text) > 1 {
			if text == "-o" || text == "-S" || text == "-G" {
				j++
			}
			continue
		}
		operands[j] = true
	}
	if !found {
		return nil
	}
	return operands
}

// goRunHomeHint (S1914) names the allowed go run form when a denied token
// sets HOME outside the permitted directories and the command is a go run.
// It takes the denied token and the scanned words, and returns the hint or
// an empty string.
func (p ApprovalPolicy) goRunHomeHint(token string, words []shellWord) string {
	if !strings.HasPrefix(token, "HOME=") {
		return ""
	}
	isRun := false
	for i, word := range words {
		if word.text != "go" {
			continue
		}
		if i+1 < len(words) && words[i+1].text == "run" {
			isRun = true
		}
		if i+3 < len(words) && words[i+1].text == "-C" && words[i+3].text == "run" {
			isRun = true
		}
	}
	if !isRun {
		return ""
	}
	for _, entry := range p.Allowlist {
		if strings.HasPrefix(entry, "Bash(HOME=") && strings.Contains(entry, " run ./cmd/*") {
			return `; to run the worktree CLI, set HOME as this allowed form does, with * replaced by the program and its arguments; set no GOMODCACHE or GOCACHE, your environment already names the real caches: ` + strings.TrimSuffix(strings.TrimPrefix(entry, "Bash("), ")")
		}
	}
	return ""
}

func (p ApprovalPolicy) evaluate(call ToolCall) Approval {
	var in struct {
		FilePath string `json:"file_path"`
		Path     string `json:"path"`
		Glob     string `json:"glob"`
		Pattern  string `json:"pattern"`
		Command  string `json:"command"`
		Limit    *int   `json:"limit"`
		Offset   *int   `json:"offset"`
		// OldString, NewString and ReplaceAll are the Edit input (S1371).
		OldString  string `json:"old_string"`
		NewString  string `json:"new_string"`
		ReplaceAll bool   `json:"replace_all"`
	}
	deny := func(reason string) Approval { return Approval{"deny", reason} }
	if err := json.Unmarshal(call.ToolInput, &in); err != nil {
		return deny("invalid tool input: " + err.Error())
	}
	// A read tool may name a path under the run's reference copies (S1223,
	// adj 959), one the slice cites (adj 1029) or the directory of a cited
	// file (adj 1243); contains stays unchanged, so nothing else may, except
	// as the Bash scan below says.
	readTool := call.ToolName == "Read" || call.ToolName == "Grep" || call.ToolName == "Glob"
	outside := func(path string) *Approval {
		if path != "" && !p.contains(path) && !(readTool && (p.inRefs(path) || p.inCited(path) || p.inCitedFileDir(path))) {
			a := deny(fmt.Sprintf("path %q is outside worktree %s and its permitted directories", path, p.Worktree))
			return &a
		}
		return nil
	}
	for _, path := range []string{in.FilePath, in.Path} {
		if a := outside(path); a != nil {
			return *a
		}
	}
	if call.ToolName == "Glob" && (filepath.IsAbs(in.Pattern) || strings.Contains(in.Pattern, "..")) {
		if a := outside(in.Pattern); a != nil {
			return *a
		}
	}
	if call.CWD != "" && !p.contains(call.CWD) {
		return deny("tool cwd is outside worktree " + p.Worktree)
	}
	// adj 1470: a Grep over the whole worktree, with no exclusion glob, is
	// denied on every hooked role, whether or not PathsOnly is set.
	if call.ToolName == "Grep" && in.Glob != "!**/{.slicer,decisions}/**" {
		resolved := in.Path
		if !filepath.IsAbs(resolved) {
			resolved = filepath.Join(p.Worktree, resolved)
		}
		if in.Path == "" || resolveAncestor(resolved) == resolveAncestor(p.Worktree) {
			return deny("this Grep searches the whole worktree, including .slicer/ and decisions/; give it a path inside the code you are searching, or set glob to !**/{.slicer,decisions}/** (Grep takes one glob)")
		}
	}
	// This parser validates every path itself before the general Bash scan.
	if call.ToolName == "Bash" && !p.PathsOnly && p.readOnlyOwnFiles(in.Command) {
		return Approval{"allow", "read-only on own files"}
	}
	if call.ToolName == "Bash" {
		tokens, operators, valid := scanShell(in.Command)
		expansion := false
		// S1111, adj 988: one `ork api outline|sym|refs` command may name a
		// path under the run's refs dir. S1135, adj 1273: it may also name a
		// cited file or a path under a cited dir. No other command or subcommand
		// may, except an exact `ls` entry for the refs dir (S1262, adj 1328, below).
		apiRead := operators == "" && len(tokens) >= 3 && tokens[0].text == "ork" && tokens[1].text == "api" &&
			(tokens[2].text == "outline" || tokens[2].text == "sym" || tokens[2].text == "refs")
		// adj 1029: only a command the allowlist holds word for word, such as an
		// admitted Check line, may name a cited path. S1262 (adj 1328): an exact
		// `ls` entry, the refs dir listing, may name a path under the refs dir.
		exact := slices.Contains(p.Allowlist, "Bash("+in.Command+")")
		lsRefs := exact && len(tokens) > 0 && tokens[0].text == "ls"
		// adj 1268, S1130: the reviewer's own script may name a refs or cited path.
		tempPy := p.tempPythonRun(tokens, operators)
		// adj 1494: a single git diff --no-index may name /dev/null, only
		// as a diff input operand, so the -C directory and option values
		// such as --output are still path-checked.
		devNullOperands := noIndexDiffOperands(in.Command)
		// The grant's command may hold no `..` (adj 1268). The cloud deny rule
		// refuses one anywhere in the command; the hook refuses one in the script
		// path, even with no refs or cited argument.
		if len(tokens) >= 3 && tokens[0].text == "python3" && tokens[1].text == "-I" && strings.Contains(tokens[2].text, "..") && p.hasTempPythonGrant() {
			return deny("the script path of python3 -I in the temp dir may hold no ..")
		}
		for idx, word := range tokens {
			expansion = expansion || word.expansion
			token := word.text
			// Flags such as --root=/path also name a path. ./... is a Go package
			// pattern rather than a parent component and remains usable.
			path := token
			if _, after, ok := strings.Cut(path, "="); ok {
				path = after
			}
			if filepath.IsAbs(path) || strings.Contains(strings.ReplaceAll(path, "...", ""), "..") {
				if !(devNullOperands[idx] && token == "/dev/null") && !p.contains(path) && !(apiRead && (p.inRefs(path) || p.inCited(path))) && !(exact && p.inCited(path)) && !(lsRefs && p.inRefs(path)) && !(tempPy && (p.inRefs(path) || p.inCited(path))) {
					reason := fmt.Sprintf("Bash token %q is outside worktree %s and its permitted directories", token, p.Worktree)
					// S1329, adj 1358: a cited path in a command that is not an
					// exact allowlist entry is told the way through: the Check line.
					if !exact && p.inCited(path) {
						reason += "; this path is cited by the slice, so run the slice's Check line word for word, with no change, to reach it"
					}
					reason += p.goRunHomeHint(token, tokens)
					return deny(reason)
				}
			}
		}
		// A PathsOnly policy cannot ask, and it must not leave a removal it
		// cannot check to the CLI's plain rm grant: deny a recursive rm and a
		// removal or move whose paths the scan cannot read (a variable, a
		// substitution, a tilde or brace form, a compound command, bad quoting).
		if p.PathsOnly && removalCommand(tokens) {
			if len(tokens) > 0 && tokens[0].text == "rm" && recursiveRemove(in.Command) {
				reason := "a recursive rm is not allowed"
				if slices.Contains(p.Allowlist, "Bash(rm *)") {
					reason += "; remove files by name with no flag, as rm FILE [FILE...] in one command, and leave build directories in place"
				}
				return deny(reason)
			}
			if !valid || expansion || operators != "" {
				return deny("the paths of this removal or move cannot be checked; use plain paths in one command")
			}
		}
		// A known outside path always denies, even when another word needs review.
		if !valid {
			return Approval{"ask", "Bash quoting is incomplete"}
		}
		if expansion {
			// S1364, adj 998: a home-directory read is denied at once on
			// claude-local; a brace form without a tilde still asks.
			if !p.PathsOnly && homeWord(in.Command) {
				return deny(homeReason)
			}
			return Approval{"ask", "Bash tilde or brace expansion requires owner approval"}
		}
	}
	if call.ToolName == "Read" && !p.PathsOnly {
		capLines := p.readCap()
		if in.Limit != nil && (*in.Limit < 1 || *in.Limit > capLines) {
			return deny(p.readLimitDenial(in.FilePath))
		}
		if in.Offset != nil && *in.Offset < 1 {
			return deny("Read offset must be positive")
		}
		if in.Limit == nil {
			path := in.FilePath
			if !filepath.IsAbs(path) {
				path = filepath.Join(p.Worktree, path)
			}
			n, err := countLines(path)
			if err != nil && !os.IsNotExist(err) {
				return deny("cannot count Read lines: " + err.Error())
			}
			if n > capLines {
				return deny(p.unboundedReadDenial(in.FilePath, n))
			}
		}
	}
	// S1371, adj 999: an Edit whose old_string carries the tab Read prints
	// after each line number is denied at once with the fix.
	if call.ToolName == "Edit" && !p.PathsOnly && !in.ReplaceAll {
		path := in.FilePath
		if !filepath.IsAbs(path) {
			path = filepath.Join(p.Worktree, path)
		}
		if content, err := os.ReadFile(path); err == nil && extraLeadingTab(string(content), in.OldString) {
			return deny("old_string is not in the file, but it is with one tab fewer at the start of every line; the tab after each Read line number is not part of the file, so retry the Edit with one tab fewer on every line of old_string and new_string")
		}
	}
	cmd := dropStderrToStdout(in.Command)
	for _, rule := range p.Allowlist {
		if rule == call.ToolName {
			return Approval{"allow", "role allowlist"}
		}
		if strings.HasPrefix(rule, "Bash(") && strings.HasSuffix(rule, ")") && call.ToolName == "Bash" {
			pattern := rule[5 : len(rule)-1]
			if wildcard(pattern, cmd) && shellOperators(pattern) == shellOperators(cmd) {
				if rule == "Bash(rm *)" && recursiveRemove(in.Command) {
					continue
				}
				return Approval{"allow", "role allowlist"}
			}
		}
		if strings.HasPrefix(rule, "Edit(") && strings.HasSuffix(rule, ")") && (call.ToolName == "Edit" || call.ToolName == "Write") {
			// The runner's S358 grant is one escaped absolute file, not a glob.
			if in.FilePath == progressPath(rule) {
				return Approval{"allow", "exact progress file"}
			}
			// A directory grant (S510, EditRules): a file under it. The path
			// is resolved like contains does, so a symlink or .. cannot leave
			// the directory.
			if dir := grantDir(rule); dir != "" && within(dir, in.FilePath) {
				return Approval{"allow", "role temp directory"}
			}
		}
	}
	// S1354, adj 993: a pipe of read-only stages is allowed outright on
	// claude-local; every other uncovered call still asks (adj 330).
	if !p.PathsOnly && call.ToolName == "Bash" && p.readOnlyPipe(in.Command) {
		return Approval{"allow", "read-only pipe"}
	}
	// S1364, adj 998: on claude-local, an uncovered shell write or home read
	// is denied at once with a corrective reason instead of asking the owner.
	if !p.PathsOnly && call.ToolName == "Bash" {
		if shellWrite(in.Command) {
			return deny("edit files with the Edit tool only: Read the lines, then Edit them; a shell write (sed -i, perl -i, a > or >> redirect, tee, python -c) is denied")
		}
		if homeWord(in.Command) {
			return deny(homeReason)
		}
		if reason := p.unboundedPipeReason(in.Command); reason != "" {
			return deny(reason)
		}
	}
	if call.ToolName == "Bash" {
		if reason := p.rgReason(in.Command); reason != "" {
			return deny(reason)
		}
	}
	return Approval{"ask", "call is not covered by the role allowlist"}
}

// rgReason is the S1847 (adj 457) denial of a shell rg call that no wildcard
// allowlist entry grants: rg --pre runs a program, so the presets leave rg
// out, and the role is told to use the Grep tool instead.
func (p ApprovalPolicy) rgReason(command string) string {
	for _, rule := range p.Allowlist {
		if strings.HasPrefix(rule, "Bash(rg") && strings.Contains(rule, "*") {
			return ""
		}
	}
	for _, words := range scanSimpleCommands(command).commands {
		if len(words) > 0 && !words[0].quoted && words[0].text == "rg" {
			return "rg is denied in the shell because rg --pre runs a program: search file contents with the Grep tool"
		}
	}
	return ""
}

// homeReason is the S1364 (adj 998) denial of a home-directory read.
const homeReason = "only paths inside the worktree and the paths your brief names may be read; an earlier session's work is in your progress note, whose path the brief gives"

// extraLeadingTab implements S1371, adj 999: it reports whether old is not in
// content, every non-empty line of old starts with a tab, and old with one
// leading tab removed from each non-empty line occurs exactly once in content.
func extraLeadingTab(content, old string) bool {
	if old == "" || strings.Contains(content, old) {
		return false
	}
	lines := strings.Split(old, "\n")
	for i, line := range lines {
		if line == "" {
			continue
		}
		if !strings.HasPrefix(line, "\t") {
			return false
		}
		lines[i] = line[1:]
	}
	return strings.Count(content, strings.Join(lines, "\n")) == 1
}

// dropStderrToStdout implements S1225, adj 955: a trailing 2>&1 after a space
// is stripped before the allowlist match. It trims trailing whitespace, checks
// for a space or tab before "2>&1", trims the text's trailing whitespace, and
// returns the result only when scanShell of that shorter text reports valid
// quoting. A doubled or glued 2>&1 is not dropped.
func dropStderrToStdout(command string) string {
	trimmed := strings.TrimRightFunc(command, unicode.IsSpace)
	if len(trimmed) < 5 {
		return command
	}
	if !strings.HasSuffix(trimmed, "2>&1") {
		return command
	}
	if trimmed[len(trimmed)-5] != ' ' && trimmed[len(trimmed)-5] != '\t' {
		return command
	}
	before := strings.TrimRight(trimmed[:len(trimmed)-5], " \t")
	if before == "" {
		return command
	}
	_, _, valid := scanShell(before)
	if !valid {
		return command
	}
	return before
}

// recursiveRemove checks decoded flags, including combined short options and
// options after a file. A literal -- ends option parsing, so rm -- -report
// still removes a single file. The plain rm grant never grants recursion.
func recursiveRemove(command string) bool {
	words, _, _ := scanShell(command)
	for _, word := range words[1:] {
		flag := word.text
		if flag == "--" {
			break
		}
		if strings.HasPrefix(flag, "--") {
			name, _, _ := strings.Cut(flag, "=")
			if strings.HasPrefix("--recursive", name) {
				return true
			}
		} else if strings.HasPrefix(flag, "-") && strings.ContainsAny(flag, "rR") {
			return true
		}
	}
	return false
}

// readCap is the most lines one Read may take. The implementer gets the
// smaller cap so one session spends less of its window on one file.
func (p ApprovalPolicy) readCap() int {
	if p.Role == "implementer" {
		return implementerReadCap
	}
	return readOnlyReadCap
}

// readCapExample is the offset-and-limit example appended to every Read
// cap denial (adj 1447), showing the call's own path and the role's cap.
func (p ApprovalPolicy) readCapExample(path string) string {
	return fmt.Sprintf("; this file may be read with offset and limit, for example Read {\"file_path\": %q, \"offset\": 1, \"limit\": %d}", path, p.readCap())
}

func (p ApprovalPolicy) readLimitDenial(path string) string {
	if p.Role == "implementer" {
		return fmt.Sprintf("Read limit must be 1 to %d; run ork api outline PATH for the line ranges, then Read at most %d lines", implementerReadCap, implementerReadCap) + p.readCapExample(path)
	}
	return fmt.Sprintf("Read limit must be 1 to %d; Grep first, then Read with offset and limit (at most %d lines)", readOnlyReadCap, readOnlyReadCap) + p.readCapExample(path)
}

func (p ApprovalPolicy) unboundedReadDenial(path string, n int) string {
	if p.Role == "implementer" {
		return fmt.Sprintf("this file has %d lines; run ork api outline PATH for the line ranges, then Read at most %d lines", n, implementerReadCap) + p.readCapExample(path)
	}
	return fmt.Sprintf("this file has %d lines; Grep first, then Read with offset and limit (at most %d lines)", n, readOnlyReadCap) + p.readCapExample(path)
}

// ReadLogEntry is one line for a local role's read log (S371, *proposed*), built
// from the call alone: `path:start-end` for a Read and `pattern in path` for a
// Grep, with a path inside the worktree shown relative to it. A call of another
// tool, or one whose input cannot be read, gives "". Call it for an allowed call.
func (p ApprovalPolicy) ReadLogEntry(call ToolCall) string {
	if call.ToolName == "Bash" {
		var cmd struct {
			Command string `json:"command"`
		}
		if json.Unmarshal(call.ToolInput, &cmd) != nil {
			return ""
		}
		if p.readOnlyPipe(cmd.Command) {
			// S1354: an allowed read-only pipe is logged whole.
			return "pipe " + strings.NewReplacer("\r\n", " ", "\n", " ", "\r", " ").Replace(cmd.Command)
		}
		return p.orkAPILog(cmd.Command)
	}
	var in struct {
		FilePath string `json:"file_path"`
		Path     string `json:"path"`
		Pattern  string `json:"pattern"`
		Limit    *int   `json:"limit"`
		Offset   *int   `json:"offset"`
	}
	if (call.ToolName != "Read" && call.ToolName != "Grep") || json.Unmarshal(call.ToolInput, &in) != nil {
		return ""
	}
	shown := func(path string) string {
		if path == "" {
			return "."
		}
		abs := path
		if !filepath.IsAbs(abs) {
			abs = filepath.Join(p.Worktree, abs)
		}
		if rel, err := filepath.Rel(p.Worktree, filepath.Clean(abs)); err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
			return rel
		}
		return filepath.Clean(abs)
	}
	oneLine := strings.NewReplacer("\r\n", " ", "\n", " ", "\r", " ").Replace
	if call.ToolName == "Grep" {
		if in.Pattern == "" {
			return ""
		}
		return oneLine(in.Pattern) + " in " + oneLine(shown(in.Path))
	}
	if in.FilePath == "" {
		return ""
	}
	start := 1
	if in.Offset != nil {
		start = *in.Offset
	}
	path := oneLine(shown(in.FilePath))
	if in.Limit != nil {
		return fmt.Sprintf("%s:%d-%d", path, start, start+*in.Limit-1)
	}
	// Without a limit Evaluate allows only a file of at most the role's Read
	// cap: the whole file from the offset.
	abs := in.FilePath
	if !filepath.IsAbs(abs) {
		abs = filepath.Join(p.Worktree, abs)
	}
	n, err := countLines(abs)
	if err != nil {
		return path
	}
	return fmt.Sprintf("%s:%d-%d", path, start, max(n, start))
}

// orkAPILog is the read-log line of an allowed `ork api` command (S811, S813,
// S851).
// Flags are left out. A path inside the worktree is relative.
func (p ApprovalPolicy) orkAPILog(command string) string {
	fields := strings.Fields(command)
	if len(fields) < 3 || fields[0] != "ork" || fields[1] != "api" {
		return ""
	}
	var pos []string
	for i := 3; i < len(fields); i++ {
		arg := fields[i]
		switch {
		case arg == "--":
			pos = append(pos, fields[i+1:]...)
			i = len(fields)
		case arg == "--match", arg == "-run", arg == "-count":
			i++
		case strings.HasPrefix(arg, "-"):
		default:
			pos = append(pos, arg)
		}
	}
	switch fields[2] {
	case "outline":
		if len(pos) < 1 {
			return ""
		}
		return "outline " + p.showPath(pos[0])
	case "sym":
		if len(pos) < 1 {
			return ""
		}
		if len(pos) == 1 {
			return "sym " + pos[0]
		}
		return "sym " + pos[0] + " in " + p.showPath(pos[1])
	case "refs":
		if len(pos) < 1 {
			return ""
		}
		if len(pos) == 1 {
			return "refs " + pos[0]
		}
		return "refs " + pos[0] + " in " + p.showPath(pos[1])
	case "files":
		if len(pos) < 1 {
			return ""
		}
		return "files " + pos[0]
	case "spec":
		if len(pos) < 1 {
			return ""
		}
		return "spec " + pos[0]
	case "changed":
		if len(pos) != 0 {
			return ""
		}
		return "changed"
	case "tests":
		if len(pos) == 0 {
			return "tests"
		}
		return "tests " + strings.Join(pos, " ")
	case "worktree":
		// The inner subcommand gives the summary. tests and a nested worktree
		// are refused by the CLI, so they get none (S1303, adj 1351).
		if len(pos) == 0 || pos[0] == "tests" || pos[0] == "worktree" {
			return ""
		}
		inner := p.orkAPILog("ork api " + strings.Join(pos, " "))
		if inner == "" {
			return ""
		}
		return "worktree " + inner
	default:
		return ""
	}
}

// showPath prints a path inside the worktree relative to it.
func (p ApprovalPolicy) showPath(path string) string {
	if path == "" {
		return "."
	}
	abs := path
	if !filepath.IsAbs(abs) {
		abs = filepath.Join(p.Worktree, abs)
	}
	if rel, err := filepath.Rel(p.Worktree, filepath.Clean(abs)); err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return rel
	}
	return filepath.Clean(abs)
}

// progressPath decodes the runner's exact, escaped Edit grant (also for Write).
func progressPath(rule string) string {
	if !strings.HasPrefix(rule, "Edit(/") || !strings.HasSuffix(rule, ")") {
		return ""
	}
	path := strings.TrimPrefix(rule[5:len(rule)-1], "/")
	return strings.NewReplacer(`\\`, `\`, `\*`, "*", `\?`, "?", `\[`, "[", `\]`, "]", `\!`, "!").Replace(path)
}

// grantDir decodes a directory grant from EditRules: Edit(//DIR/**) names DIR.
// Any other rule, including the exact progress file, gives "".
func grantDir(rule string) string {
	if !strings.HasSuffix(rule, "/**)") {
		return ""
	}
	return progressPath(strings.TrimSuffix(rule, "/**)") + ")")
}

// within reports whether path (relative paths are not accepted) is under dir
// after both resolve their symlinked ancestors.
func within(dir, path string) bool {
	if !filepath.IsAbs(path) {
		return false
	}
	rel, err := filepath.Rel(resolveAncestor(dir), resolveAncestor(path))
	return err == nil && rel != "." && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

var ownReadTokens = regexp.MustCompile(`"[^"\n\r]*"|'[^'\n\r]*'|[^\s"']+`)

func (p ApprovalPolicy) readOnlyOwnFiles(command string) bool {
	// Accept only simple reads. Never interpret shell syntax, expansions or
	// escapes; an unrecognized form falls through to the role allowlist.
	if shellOperators(command) != "" || strings.ContainsAny(command, "\\*?[]{}") {
		return false
	}
	var tokens []string
	end := 0
	for _, span := range ownReadTokens.FindAllStringIndex(command, -1) {
		if strings.TrimSpace(command[end:span[0]]) != "" || (end > 0 && span[0] == end) {
			return false
		}
		token := command[span[0]:span[1]]
		if token[0] == '\'' || token[0] == '"' {
			token = token[1 : len(token)-1]
		}
		tokens = append(tokens, token)
		end = span[1]
	}
	if strings.TrimSpace(command[end:]) != "" || len(tokens) < 2 {
		return false
	}
	switch tokens[0] {
	case "ls", "wc", "head", "tail", "cat", "stat":
	default:
		return false
	}
	paths := tokens[1:]
	if (tokens[0] == "ls" && paths[0] == "-la") || (tokens[0] == "wc" && paths[0] == "-l") {
		paths = paths[1:]
	}
	if len(paths) == 0 {
		return false
	}
	for _, path := range paths {
		if !filepath.IsAbs(path) {
			return false
		}
		path = resolveAncestor(path)
		own := p.ReportFile != "" && path == resolveAncestor(p.ReportFile)
		for _, root := range []string{p.TempDir, p.TMPDir} {
			if root != "" {
				rel, err := filepath.Rel(resolveAncestor(root), path)
				own = own || (err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)))
			}
		}
		for _, rule := range p.Allowlist {
			if progress := progressPath(rule); progress != "" && path == resolveAncestor(progress) {
				own = true
			}
		}
		if !own {
			return false
		}
	}
	return true
}

func wildcard(pattern, text string) bool {
	expression := regexp.QuoteMeta(pattern)
	expression = strings.ReplaceAll(expression, `\*`, ".*")
	matched, _ := regexp.MatchString("^"+expression+"$", text)
	return matched
}

func shellOperators(command string) string {
	_, operators, _ := scanShell(command)
	return operators
}

type shellWord struct {
	text      string
	expansion bool
}

// scanShell shares quote and escape handling between path and operator checks.
// It does not execute expansions. Unquoted tilde and brace forms require review.
func scanShell(command string) ([]shellWord, string, bool) {
	stages, operators, valid, _ := scanShellStages(command)
	var words []shellWord
	for _, stage := range stages {
		words = append(words, stage...)
	}
	return words, operators, valid
}

// scanShellStages is scanShell with the words split into stages at each
// unquoted | (S1354). Its operators and validity are scanShell's. comment
// reports an unquoted # that starts a word, which makes the shell ignore the
// rest of the line.
func scanShellStages(command string) (stages [][]shellWord, ops string, valid, comment bool) {
	stages = [][]shellWord{nil}
	var word, operators, braces strings.Builder
	var quote rune
	expansion := false
	flush := func() {
		if word.Len() > 0 {
			brace := braces.String()
			last := len(stages) - 1
			stages[last] = append(stages[last], shellWord{word.String(), expansion || (strings.Contains(brace, "{") && strings.Contains(brace, ","))})
		}
		word.Reset()
		braces.Reset()
		expansion = false
	}
	runes := []rune(command)
	for i := 0; i < len(runes); i++ {
		r := runes[i]
		if quote == '\'' {
			if r == '\'' {
				quote = 0
			} else {
				word.WriteRune(r)
			}
			continue
		}
		if r == '\\' {
			if i+1 == len(runes) {
				flush()
				return stages, operators.String(), false, comment
			}
			next := runes[i+1]
			if quote == 0 || strings.ContainsRune("$`\"\\\n", next) {
				i++
				if next != '\n' {
					word.WriteRune(next)
				}
				continue
			}
		}
		if quote == '"' {
			if r == '"' {
				quote = 0
			} else {
				word.WriteRune(r)
				if r == '$' || r == '`' {
					operators.WriteRune(r)
				}
			}
			continue
		}
		if r == '\'' || r == '"' {
			quote = r
			continue
		}
		if strings.ContainsRune(";&|<>()`$\n\r", r) {
			operators.WriteRune(r)
			flush()
			if r == '|' {
				stages = append(stages, nil)
			}
		} else if unicode.IsSpace(r) {
			flush()
		} else {
			if r == '#' && word.Len() == 0 {
				comment = true
			}
			if r == '~' && (word.Len() == 0 || strings.HasSuffix(word.String(), "=")) {
				expansion = true
			}
			if strings.ContainsRune("{,}", r) {
				braces.WriteRune(r)
			}
			word.WriteRune(r)
		}
	}
	flush()
	return stages, operators.String(), quote == 0, comment
}

// pipeStages splits a command that is only stages joined by unquoted single |
// (S1354). It is false for any other operator, a || or an empty stage, a $,
// backtick, newline or CR anywhere (quoted or not), an unquoted # that starts
// a comment, incomplete quoting, a tilde or brace expansion, or a command
// with no | at all.
func pipeStages(command string) ([][]shellWord, bool) {
	if strings.ContainsAny(command, "$`\n\r") {
		return nil, false
	}
	stages, operators, valid, comment := scanShellStages(command)
	if !valid || comment || len(stages) < 2 || strings.Trim(operators, "|") != "" {
		return nil, false
	}
	for _, stage := range stages {
		if len(stage) == 0 {
			return nil, false
		}
		for _, word := range stage {
			if word.expansion {
				return nil, false
			}
		}
	}
	return stages, true
}

// plainWord is a word of scanSimpleCommands. quoted reports that some part of
// it was quoted or escaped.
type plainWord struct {
	text   string
	quoted bool
}

// simpleCommands is the result of scanSimpleCommands (S1364, adj 998).
type simpleCommands struct {
	// commands holds the words of each simple command; a redirect's target
	// is not one of them.
	commands [][]plainWord
	// fileRedirect reports an unquoted > or >> whose target is a file.
	fileRedirect bool
	// tilde reports an unquoted word that starts with ~.
	tilde bool
	// home reports $HOME or ${HOME} outside single quotes.
	home bool
}

// scanSimpleCommands implements S1364, adj 998. It walks command with
// scanShell's quote and escape rules and splits it into simple commands at
// each unquoted |, ;, &, newline or CR (&& and || included); an unquoted <,
// parenthesis or backtick ends a word, as in scanShell. An unquoted > or >>
// (with an optional leading digit, or &>) is a redirect; its target, after
// optional spaces, is a file unless it starts with & or is /dev/null.
func scanSimpleCommands(command string) simpleCommands {
	var out simpleCommands
	out.commands = [][]plainWord{nil}
	var word strings.Builder
	var quote rune
	started, quoted, redirect := false, false, false
	flush := func() {
		if started {
			if redirect {
				out.fileRedirect = out.fileRedirect || word.String() != "/dev/null"
				redirect = false
			} else {
				last := len(out.commands) - 1
				out.commands[last] = append(out.commands[last], plainWord{word.String(), quoted})
			}
		}
		word.Reset()
		started, quoted = false, false
	}
	runes := []rune(command)
	// isHome reports $HOME or ${HOME} at the $ of runes[i]; $HOMEDIR is
	// another variable.
	isHome := func(i int) bool {
		rest := runes[i+1:]
		if strings.HasPrefix(string(rest), "{HOME}") {
			return true
		}
		if !strings.HasPrefix(string(rest), "HOME") {
			return false
		}
		if len(rest) == 4 {
			return true
		}
		next := rest[4]
		return next != '_' && !unicode.IsLetter(next) && !unicode.IsDigit(next)
	}
	for i := 0; i < len(runes); i++ {
		r := runes[i]
		if quote == '\'' {
			if r == '\'' {
				quote = 0
			} else {
				word.WriteRune(r)
			}
			continue
		}
		if r == '\\' {
			if i+1 == len(runes) {
				break
			}
			next := runes[i+1]
			if quote == 0 || strings.ContainsRune("$`\"\\\n", next) {
				i++
				if next != '\n' {
					word.WriteRune(next)
					started, quoted = true, true
				}
				continue
			}
		}
		if quote == '"' {
			if r == '"' {
				quote = 0
			} else {
				out.home = out.home || (r == '$' && isHome(i))
				word.WriteRune(r)
			}
			continue
		}
		switch {
		case r == '\'' || r == '"':
			quote = r
			started, quoted = true, true
		case strings.ContainsRune("|;&\n\r", r):
			flush()
			redirect = false
			out.commands = append(out.commands, nil)
		case r == '>':
			// The next word is the target. A descriptor copy such as 2>&1
			// has none: its & ends the simple command and clears redirect.
			flush()
			redirect = true
		case strings.ContainsRune("<()`", r) || unicode.IsSpace(r):
			flush()
		default:
			if r == '~' && !started {
				out.tilde = true
			}
			out.home = out.home || (r == '$' && isHome(i))
			word.WriteRune(r)
			started = true
		}
	}
	flush()
	return out
}

// shellWrite implements S1364, adj 998: it reports whether command writes a
// file from the shell. That is a redirect to a file, or a simple command whose
// unquoted first word is tee; sed with a later word that starts with -i or
// --in-place; perl with a later word that starts with - and holds i, e or E;
// or python, python3, ruby or node with a later word that starts with -c or
// -e. A quoted word never counts as a program or a redirect.
func shellWrite(command string) bool {
	scan := scanSimpleCommands(command)
	if scan.fileRedirect {
		return true
	}
	for _, words := range scan.commands {
		if len(words) == 0 || words[0].quoted {
			continue
		}
		for _, word := range words[1:] {
			arg := word.text
			switch words[0].text {
			case "sed":
				if strings.HasPrefix(arg, "-i") || strings.HasPrefix(arg, "--in-place") {
					return true
				}
			case "perl":
				if strings.HasPrefix(arg, "-") && strings.ContainsAny(arg, "ieE") {
					return true
				}
			case "python", "python3", "ruby", "node":
				if strings.HasPrefix(arg, "-c") || strings.HasPrefix(arg, "-e") {
					return true
				}
			}
		}
		if words[0].text == "tee" {
			return true
		}
	}
	return false
}

// homeWord implements S1364, adj 998: it reports whether an unquoted word of
// command starts with ~, or command holds $HOME or ${HOME} outside single
// quotes.
func homeWord(command string) bool {
	scan := scanSimpleCommands(command)
	return scan.tilde || scan.home
}

// pipeBareWord is a later pipe stage of one capitalized word (adj 995), such as
// the Help of an unquoted `--match NoAdj|Help`.
var pipeBareWord = regexp.MustCompile(`^[A-Z][A-Za-z0-9_]*$`)

// pipeCount is the plain decimal count of a bounded head or tail.
var pipeCount = regexp.MustCompile(`^[1-9][0-9]*$`)

// readOnlyPipe reports whether a claude-local Bash call is a pipe of read-only
// stages inside the worktree whose last stage bounds the output to the role's
// Read cap (S1354; adj 993, roles.local-corrective-deny = allow-read-only-pipes;
// adj 382, roles.local-read-cap; adj 995, roles.local-pipe-bare-word =
// uppercase-not-on-path). Any other pipe still asks the owner (adj 330).
func (p ApprovalPolicy) readOnlyPipe(command string) bool {
	stages, ok := pipeStages(command)
	if !ok {
		return false
	}
	worktree := resolveAncestor(p.Worktree)
	for _, stage := range stages {
		for _, word := range stage {
			text := word.text
			if strings.ContainsAny(text, "*?[") || strings.Contains(text, "..") || strings.HasPrefix(text, "~") {
				return false
			}
			path := text
			if strings.HasPrefix(text, "-") && !strings.HasPrefix(text, "--") && strings.Contains(text, "/") {
				// A short option may hold a path after its letters
				// (grep -f/etc/passwd): check the text from the first /.
				path = text[strings.Index(text, "/"):]
			} else if _, after, ok := strings.Cut(path, "="); ok {
				path = after
			}
			// Only the worktree counts: not the scratch, add-dir, temp or
			// refs directories.
			if filepath.IsAbs(path) && resolveAncestor(path) != worktree && !within(p.Worktree, path) {
				return false
			}
		}
	}
	first := stages[0]
	switch {
	case pipeFilter(first):
	case first[0].text == "ork" && len(first) > 1 && first[1].text == "api":
		// adj 816: ork api flags write nothing and run nothing.
	case first[0].text == "git":
		rest := first[1:]
		if len(rest) > 1 && rest[0].text == "-C" {
			if resolveAncestor(rest[1].text) != worktree {
				return false
			}
			rest = rest[2:]
		}
		if len(rest) == 0 {
			return false
		}
		switch rest[0].text {
		case "diff", "log", "show", "status":
		default:
			return false
		}
		for _, word := range rest {
			if refusedFlag(word.text, "", "--output") {
				return false
			}
		}
	default:
		return false
	}
	for _, stage := range stages[1:] {
		if !pipeFilter(stage) && !pipeBare(stage) {
			return false
		}
	}
	last := stages[len(stages)-1]
	if pipeBare(last) || last[0].text == "wc" {
		return true
	}
	if last[0].text != "head" && last[0].text != "tail" {
		return false
	}
	var count string
	switch {
	case len(last) == 3 && last[1].text == "-n":
		count = last[2].text
	case len(last) == 2 && strings.HasPrefix(last[1].text, "--lines="):
		count = strings.TrimPrefix(last[1].text, "--lines=")
	case len(last) == 2 && strings.HasPrefix(last[1].text, "-n"):
		count = strings.TrimPrefix(last[1].text, "-n")
	case len(last) == 2 && strings.HasPrefix(last[1].text, "-"):
		count = strings.TrimPrefix(last[1].text, "-")
	default:
		return false
	}
	if !pipeCount.MatchString(count) {
		return false
	}
	n, err := strconv.Atoi(count)
	return err == nil && n <= p.readCap()
}

// unboundedPipeReason is the S1327 denial of a claude-local read-only command or
// pipe that has no bounded last stage: it tells the role to pipe it through
// head -n N within the Read cap. It is "" unless head -n 1 bounds the command.
func (p ApprovalPolicy) unboundedPipeReason(command string) string {
	if !p.readOnlyPipe(command + " | head -n 1") {
		return ""
	}
	return fmt.Sprintf("bound the output: pipe the command through head -n N with N at most %d, for example %s | head -n %d", p.readCap(), command, p.readCap())
}

// pipeBare is a later pipe stage of one capitalized word not found on PATH
// (adj 995).
func pipeBare(stage []shellWord) bool {
	if len(stage) != 1 || !pipeBareWord.MatchString(stage[0].text) {
		return false
	}
	_, err := exec.LookPath(stage[0].text)
	return err != nil
}

// refusedFlag reports whether word is a short-option cluster holding one of the
// letters short, or names one of the long options: the whole name, a longer
// word starting with it, or an abbreviation of it, which GNU tools and git
// accept (`sort --out=x`).
func refusedFlag(word, short string, long ...string) bool {
	if len(word) > 1 && word[0] == '-' && word[1] != '-' {
		return strings.ContainsAny(word[1:], short)
	}
	name, _, _ := strings.Cut(word, "=")
	for _, option := range long {
		if strings.HasPrefix(word, option) || (len(name) > 2 && strings.HasPrefix(option, name)) {
			return true
		}
	}
	return false
}

// pipeFilter is a read-only filter stage (S1354): head, tail, cat, grep, wc,
// sort, uniq or cut, without a flag that follows, writes or runs a program.
func pipeFilter(stage []shellWord) bool {
	args := stage[1:]
	refused := func(short string, long ...string) bool {
		for _, word := range args {
			if refusedFlag(word.text, short, long...) {
				return true
			}
		}
		return false
	}
	switch stage[0].text {
	case "head", "cat", "grep", "cut":
		return true
	case "tail":
		return !refused("fF", "--follow", "--retry")
	case "sort":
		return !refused("o", "--output", "--compress-program")
	case "uniq":
		// A second operand is an output file.
		operands := 0
		for _, word := range args {
			if !strings.HasPrefix(word.text, "-") {
				operands++
			}
		}
		return operands <= 1
	case "wc":
		return !refused("", "--files0-from")
	}
	return false
}

// contains resolves symlinked ancestors, including for a not-yet-created file.
func (p ApprovalPolicy) contains(path string) bool {
	if !filepath.IsAbs(path) {
		path = filepath.Join(p.Worktree, path)
	}
	path = resolveAncestor(path)
	if p.ReportFile != "" && path == resolveAncestor(p.ReportFile) {
		return true
	}
	for _, rule := range p.Allowlist {
		if progress := progressPath(rule); progress != "" && path == resolveAncestor(progress) {
			return true
		}
	}
	for _, root := range []string{p.Worktree, p.Scratch, p.ToolResults, p.TempDir, p.TMPDir} {
		if root == "" {
			continue
		}
		rel, err := filepath.Rel(resolveAncestor(root), path)
		if err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
			return true
		}
	}
	return false
}

// inRefs reports whether a path is under the run's reference copies dir,
// resolved like contains (S1223, adj 959). It is false when RefsDir is empty.
func (p ApprovalPolicy) inRefs(path string) bool {
	if p.RefsDir == "" {
		return false
	}
	if !filepath.IsAbs(path) {
		path = filepath.Join(p.Worktree, path)
	}
	rel, err := filepath.Rel(resolveAncestor(p.RefsDir), resolveAncestor(path))
	return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

// inCited reports whether a path is a file the slice cites or is under a dir it
// cites, resolved like inRefs (adj 1029).
func (p ApprovalPolicy) inCited(path string) bool {
	if !filepath.IsAbs(path) {
		path = filepath.Join(p.Worktree, path)
	}
	path = resolveAncestor(path)
	return slices.ContainsFunc(p.CitedPaths, func(cited string) bool {
		rel, err := filepath.Rel(resolveAncestor(cited), path)
		return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
	})
}

// inCitedFileDir reports whether a path is under the parent dir of a cited
// entry that os.Stat shows is not a directory, so the read tools reach the
// dir as --add-dir does (adj 1243). The parent is taken from the entry as
// written, not from a symlink's target, and both sides are resolved like
// inCited. An entry that cannot be stat'ed adds nothing.
func (p ApprovalPolicy) inCitedFileDir(path string) bool {
	if !filepath.IsAbs(path) {
		path = filepath.Join(p.Worktree, path)
	}
	path = resolveAncestor(path)
	return slices.ContainsFunc(p.CitedPaths, func(cited string) bool {
		if !filepath.IsAbs(cited) {
			cited = filepath.Join(p.Worktree, cited)
		}
		if info, err := os.Stat(cited); err != nil || info.IsDir() {
			return false
		}
		rel, err := filepath.Rel(resolveAncestor(filepath.Dir(cited)), path)
		return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
	})
}

// tempPythonRun reports whether a Bash command is the reviewer's own script run,
// `python3 -I SCRIPT ARGS` (adj 1268, S1130): one simple command with no shell
// operators, whose script is under TMPDir, and whose allowlist holds the grant
// Bash(python3 -I TMPDIR/*). Only such a command may name a refs or cited path
// as an argument. Evaluate uses this result only after it denies a `..` in the
// script path.
// The grant is checked here, not in the caller, so a grant for another temp dir
// gives nothing.
func (p ApprovalPolicy) tempPythonRun(tokens []shellWord, operators string) bool {
	if operators != "" || len(tokens) < 3 || tokens[0].text != "python3" || tokens[1].text != "-I" || !p.hasTempPythonGrant() {
		return false
	}
	return within(p.TMPDir, tokens[2].text)
}

// hasTempPythonGrant reports whether the allowlist holds the reviewer's temp-dir
// Python entry for this TMPDir (adj 1268).
func (p ApprovalPolicy) hasTempPythonGrant() bool {
	return p.TMPDir != "" && slices.Contains(p.Allowlist, "Bash(python3 -I "+p.TMPDir+"/*)")
}

func resolveAncestor(path string) string {
	path = filepath.Clean(path)
	if resolved, err := filepath.EvalSymlinks(path); err == nil {
		return resolved
	}
	parent := filepath.Dir(path)
	if parent == path {
		return path
	}
	return filepath.Join(resolveAncestor(parent), filepath.Base(path))
}

func countLines(path string) (int, error) {
	info, err := os.Stat(path)
	if err != nil {
		return 0, err
	}
	if !info.Mode().IsRegular() {
		return 0, fmt.Errorf("not a regular file")
	}
	f, err := os.Open(path)
	if err != nil {
		return 0, err
	}
	defer f.Close()
	info, err = f.Stat()
	if err != nil {
		return 0, err
	}
	if !info.Mode().IsRegular() {
		return 0, fmt.Errorf("not a regular file")
	}
	reader := bufio.NewReader(f)
	n := 0
	for {
		line, err := reader.ReadSlice('\n')
		if err == nil {
			n++
			continue
		}
		if err == bufio.ErrBufferFull {
			for err == bufio.ErrBufferFull {
				_, err = reader.ReadSlice('\n')
			}
			if err == nil {
				n++
				continue
			}
		}
		if err == io.EOF {
			if len(line) > 0 {
				n++
			}
			return n, nil
		}
		return 0, err
	}
}

// HookSettings uses the documented PreToolUse command hook schema.
// The process deadline is shorter than Claude's timeout so timeout prints deny.
func HookSettings(command string) string {
	if command == "" {
		command = "ork hook pretool"
	}
	settings := map[string]any{"hooks": map[string]any{"PreToolUse": []any{map[string]any{"matcher": ".*", "hooks": []any{map[string]any{"type": "command", "command": command, "timeout": 1860, "onFailure": "block"}}}}}}
	b, _ := json.Marshal(settings)
	return string(b)
}
