// SPDX-License-Identifier: GPL-3.0-or-later

package cli

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/squalor-xyz/ork/internal/clirun"
	"github.com/squalor-xyz/ork/internal/ipc"
)

// apiWorktreeTimeout bounds the go build of the worktree's cmd/ork and the run
// of the built binary (S1303).
const apiWorktreeTimeout = 10 * time.Minute

// apiWorktreeSubs are the read-only subcommands `ork api worktree` runs with the
// worktree's own build. tests, worktree and run-split are not among them (S1303,
// adj 1351; S1380).
var apiWorktreeSubs = []string{"outline", "sym", "refs", "spec", "files", "changed", "moved", "config", "pyinspect", "color"}

// apiWorktree is `ork api worktree SUB ARGS` (S1303, adj 1351). It builds the
// worktree's cmd/ork into a temporary directory with the configured go, then
// runs `ork api SUB ARGS` with that binary in root and returns its exit code.
// inner is SUB and ARGS, passed through verbatim. A failed build prints the tail
// of its stderr and runs nothing. The temporary directory is removed on every
// path. It does not dial the daemon.
func (a *App) apiWorktree(ctx context.Context, o *output, root string, inner []string) int {
	dir, err := os.MkdirTemp("", "ork-worktree-")
	if err != nil {
		return o.fail(ExitFailure, ipc.CodeInternal, err.Error())
	}
	defer os.RemoveAll(dir)
	goBin := a.Tools.Go
	if goBin == "" {
		goBin = "go"
	}
	bin := filepath.Join(dir, "ork")
	build, err := clirun.Run(ctx, clirun.Call{Bin: goBin, Args: []string{"build", "-o", bin, "./cmd/ork"}, Dir: root, Timeout: apiWorktreeTimeout})
	if err != nil {
		if build.ExitCode < 0 {
			fmt.Fprintf(o.stdout, "go build: %s\n", err)
			return ExitFailure
		}
		tail := apiWorktreeTail(build.Stderr)
		if len(tail) == 0 {
			fmt.Fprintf(o.stdout, "go build exited %d with no stderr output.\n", build.ExitCode)
		} else {
			fmt.Fprintf(o.stdout, "go build exited %d; last %d stderr lines:\n", build.ExitCode, len(tail))
			for _, line := range tail {
				fmt.Fprintln(o.stdout, line)
			}
		}
		return ExitFailure
	}
	res, err := clirun.Run(ctx, clirun.Call{Bin: bin, Args: append([]string{"api"}, inner...), Dir: root, Timeout: apiWorktreeTimeout})
	o.stdout.Write(res.Stdout)
	o.stderr.Write(res.Stderr)
	if err != nil && res.ExitCode <= 0 {
		fmt.Fprintf(o.stdout, "ork api worktree: %s\n", err)
		return ExitFailure
	}
	return res.ExitCode
}

// apiWorktreeTail is the last apiTestsStderrLines non-empty lines of a build's
// stderr.
func apiWorktreeTail(stderr []byte) []string {
	var tail []string
	for _, line := range strings.Split(string(stderr), "\n") {
		if line != "" {
			tail = append(tail, line)
		}
	}
	if len(tail) > apiTestsStderrLines {
		tail = tail[len(tail)-apiTestsStderrLines:]
	}
	return tail
}
