// SPDX-License-Identifier: GPL-3.0-or-later

package engine

import (
	"context"
	"crypto/sha256"
	"fmt"
	"regexp"
	"slices"
	"strings"

	"github.com/squalor-xyz/ork/internal/runrec"
)

// checkTreeKey names the tree a check ran on: the HEAD commit and the full tree
// content, so a change in any file, an untracked file or the base moves it
// (S1555, *proposed*).
func (e *Engine) checkTreeKey(ctx context.Context, worktree string) (string, error) {
	head, err := e.gitRead(ctx, worktree, "rev-parse", "HEAD")
	if err != nil {
		return "", fmt.Errorf("git rev-parse: %w", err)
	}
	content, err := e.treeFullContent(ctx, worktree)
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("%x", sha256.Sum256([]byte(strings.TrimSpace(head)+"\x00"+content))), nil
}

// shellAssignment is a word that only sets a shell variable.
var shellAssignment = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*\+?=`)

// plainCommand is a command word the shell runs as written: no quote, escape,
// expansion, negation or redirection.
var plainCommand = regexp.MustCompile(`^[A-Za-z0-9_./+-]+$`)

// chainParts is the parts of a plain && chain (S1555): a green run of the
// command ran each of them with exit 0, at the command's own start folder and
// environment. A command that is anything else comes back whole: another
// operator, a newline, a subshell, a comment, or a part that changes what the
// later parts see.
func chainParts(command string) []string {
	whole := []string{command}
	mask, closed := maskQuoted(command)
	if !closed || strings.ContainsAny(command, "\n`") || strings.ContainsAny(mask, ";|()#") ||
		strings.Contains(strings.ReplaceAll(mask, "&&", ""), "&") {
		return whole
	}
	var parts []string
	start := 0
	for _, m := range strings.Split(mask, "&&") {
		part := strings.TrimSpace(command[start : start+len(m)])
		start += len(m) + len("&&")
		words := strings.Fields(m)
		for len(words) > 0 && shellAssignment.MatchString(words[0]) {
			words = words[1:]
		}
		// No word left is an empty part, or one that only sets variables.
		if len(words) == 0 || !plainCommand.MatchString(words[0]) {
			return whole
		}
		switch words[0] {
		case "cd", "pushd", "popd", "export", "readonly", "unset", "set", "source", ".", "eval", "exec", "exit", "return", "command", "builtin", "time":
			return whole
		}
		parts = append(parts, part)
	}
	return parts
}

// maskQuoted is command with every quoted, escaped and $(...) byte replaced by
// a double quote, at the same length, so only the shell's own operators and
// words are left. closed is false when a quote or a $( is still open at the end.
func maskQuoted(command string) (mask string, closed bool) {
	out := []byte(command)
	var open []byte // the open quotes and parentheses, innermost last
	for i := 0; i < len(command); i++ {
		c := command[i]
		var top byte
		if len(open) > 0 {
			top = open[len(open)-1]
		}
		switch {
		case c == '\\' && top != '\'':
			out[i] = '"'
			if i+1 < len(command) {
				i++
			}
		case top == '\'':
			if c == '\'' {
				open = open[:len(open)-1]
			}
		case c == '$' && i+1 < len(command) && command[i+1] == '(':
			open = append(open, '(')
			out[i] = '"'
			i++
		case c == '"':
			if top == '"' {
				open = open[:len(open)-1]
			} else {
				open = append(open, c)
			}
		case top == '"':
		case c == '\'':
			open = append(open, c)
		case c == '(' && top == '(':
			open = append(open, c)
		case c == ')' && top == '(':
			open = open[:len(open)-1]
		case top == 0:
			continue
		}
		out[i] = '"'
	}
	return string(out), len(open) == 0
}

// reusableCheck is the newest green project check of round on the tree key that
// ran command, alone or as one part of its && chain (S1555). A red, flaky or
// not-run row, a slice row and a row with no tree key are never a source.
func reusableCheck(checks []runrec.CheckRecord, round int, key, command string) (runrec.CheckRecord, bool) {
	for i := len(checks) - 1; i >= 0; i-- {
		c := checks[i]
		if c.Slice || c.Round != round || !c.OK || c.Flaky || c.NotRun != "" || c.TreeSHA256 == "" || c.TreeSHA256 != key {
			continue
		}
		if command == c.Command || slices.Contains(chainParts(c.Command), command) {
			return c, true
		}
	}
	return runrec.CheckRecord{}, false
}
