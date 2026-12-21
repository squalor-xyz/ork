// SPDX-License-Identifier: GPL-3.0-or-later

package cli

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/squalor-xyz/ork/internal/agent/claude"
	"github.com/squalor-xyz/ork/internal/clirun"
	"github.com/squalor-xyz/ork/internal/engine"
	"github.com/squalor-xyz/ork/internal/ipc"
)

// allowlistEnv names the role's Bash allowlist, one entry per line, in a Claude
// round's environment. The daemon declares the same name (S1380, adj 1379).
const allowlistEnv = "ORK_ALLOWLIST"

// apiRunSplitTimeout bounds one run-split command, as apiTestsTimeout bounds go
// test. Tests replace it.
var apiRunSplitTimeout = apiTestsTimeout

// apiRunSplit is `ork api run-split CMD` (S1380, adj 1379, adj 1381). It runs CMD
// in root with no shell, and only when the role's Bash allowlist, read from
// ORK_ALLOWLIST, admits the same command under the hook's own rules. Otherwise
// it prints the reason and runs nothing. It prints the stdout, the stderr and the
// exit code apart, as labeled text or, with --json, one object. It exits 1 when
// the command is not admitted, cannot start or exits non-zero.
func (a *App) apiRunSplit(ctx context.Context, o *output, root string, words []string) int {
	getenv := a.Getenv
	if getenv == nil {
		getenv = os.Getenv
	}
	var list []string
	for _, entry := range strings.Split(getenv(allowlistEnv), "\n") {
		if entry != "" {
			list = append(list, entry)
		}
	}
	quoted := make([]string, len(words))
	for i, w := range words {
		quoted[i] = engine.ShellWord(w)
	}
	input, err := json.Marshal(map[string]string{"command": strings.Join(quoted, " ")})
	if err != nil {
		return o.fail(ExitFailure, ipc.CodeInternal, err.Error())
	}
	policy := claude.ApprovalPolicy{Worktree: root, Allowlist: list}
	if decision := policy.Evaluate(claude.ToolCall{ToolName: "Bash", ToolInput: input, CWD: root}); decision.Decision != "allow" {
		fmt.Fprintf(o.stdout, "not run: %s\n", decision.Reason)
		return ExitFailure
	}
	res, err := clirun.Run(ctx, clirun.Call{Bin: words[0], Args: words[1:], Dir: root, Timeout: apiRunSplitTimeout})
	// A command that never started has no streams. One that exited, was killed by a
	// signal or passed its deadline ran, so its streams are printed (S1380).
	var exitErr *clirun.ExitError
	var timeoutErr *clirun.TimeoutError
	if err != nil && !errors.As(err, &exitErr) && !errors.As(err, &timeoutErr) {
		fmt.Fprintf(o.stdout, "run-split: %s\n", err)
		return ExitFailure
	}
	if errors.As(err, &timeoutErr) && !o.json {
		fmt.Fprintf(o.stdout, "run-split: %s\n", err)
	}
	code := res.ExitCode
	if o.json {
		doc := struct {
			Stdout string `json:"stdout"`
			Stderr string `json:"stderr"`
			Exit   int    `json:"exit"`
		}{string(res.Stdout), string(res.Stderr), code}
		if jc := o.printJSON(doc); jc != ExitOK {
			return jc
		}
	} else {
		writeRunSplitStream(o.stdout, "stdout:", res.Stdout)
		writeRunSplitStream(o.stdout, "stderr:", res.Stderr)
		fmt.Fprintf(o.stdout, "exit: %d\n", code)
	}
	if code != 0 {
		return ExitFailure
	}
	return ExitOK
}

// writeRunSplitStream prints label on its own line, then each line of b. The
// final newline of b ends the last line and adds no empty one; empty b adds none.
func writeRunSplitStream(w io.Writer, label string, b []byte) {
	fmt.Fprintln(w, label)
	if len(b) == 0 {
		return
	}
	for _, line := range strings.Split(strings.TrimSuffix(string(b), "\n"), "\n") {
		fmt.Fprintln(w, line)
	}
}
