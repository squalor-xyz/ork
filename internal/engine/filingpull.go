// SPDX-License-Identifier: GPL-3.0-or-later

package engine

import (
	"context"
	"fmt"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/squalor-xyz/ork/internal/clirun"
)

const (
	// filingPullEvery is how long a pull attempt, successful or failed, holds the
	// next one off (S1644, S1686).
	filingPullEvery = 60 * time.Second
	// filingPullTimeout is the deadline of the pull itself.
	filingPullTimeout = 30 * time.Second
	// filingBaseBranch is the only branch ork pulls before a filing.
	filingBaseBranch = "main"
)

// filingPull is the last pull attempt in a checkout: when it ran, and the
// warning it returned (empty after a success).
type filingPull struct {
	at      time.Time
	warning string
}

// filingPulls keeps the last pull attempt per checkout (S1644, S1686).
var filingPulls = struct {
	mu   sync.Mutex
	last map[string]filingPull
}{last: map[string]filingPull{}}

// PullBeforeFiling runs `git pull --ff-only` in the main checkout dir before
// ork files a slice there, so a slice filed from another clone is seen first
// (S1644, adj 1110). It pulls only when dir is on its base branch (main) and
// that branch has an upstream, at most once a minute per checkout, and never
// while a landing of the project runs. It never stops the filing: a failed
// pull returns a one-line warning ("pull before filing: ..."), and the caller
// files anyway and keeps the warning. Within a minute of the last pull attempt,
// successful or failed, it returns that attempt's warning without running git
// and without writing stderr again. It returns "" when it pulled or skipped
// without cause for a warning. A new warning is also written to stderr, which
// is the daemon's log.
func PullBeforeFiling(ctx context.Context, d Deps, dir string) string {
	release, ok := d.landings().TryAcquire(dir)
	if !ok {
		return filingWarn(dir, "pull before filing skipped: a landing is in progress")
	}
	defer release()
	filingPulls.mu.Lock()
	last, pulled := filingPulls.last[dir]
	filingPulls.mu.Unlock()
	if pulled && d.now().Sub(last.at) < filingPullEvery {
		return last.warning
	}
	git := func(timeout time.Duration, env []string, args ...string) (string, error) {
		res, err := clirun.Run(ctx, clirun.Call{Bin: d.gitBin(), Args: append([]string{"-C", dir}, args...), Env: env, Timeout: timeout})
		return strings.TrimSpace(string(res.Stdout)), err
	}
	if branch, err := git(30*time.Second, nil, "symbolic-ref", "--short", "HEAD"); err != nil || branch != filingBaseBranch {
		return ""
	}
	if _, err := git(30*time.Second, nil, "rev-parse", "--abbrev-ref", "--symbolic-full-name", "@{u}"); err != nil {
		return ""
	}
	if _, err := git(filingPullTimeout, append(os.Environ(), "GIT_TERMINAL_PROMPT=0"), "pull", "--ff-only"); err != nil {
		warning := filingWarn(dir, "pull before filing: "+oneLine(err.Error()))
		filingPulls.mu.Lock()
		filingPulls.last[dir] = filingPull{at: d.now(), warning: warning}
		filingPulls.mu.Unlock()
		return warning
	}
	filingPulls.mu.Lock()
	filingPulls.last[dir] = filingPull{at: d.now()}
	filingPulls.mu.Unlock()
	return ""
}

// filingWarn writes a pre-filing pull warning to stderr and returns it.
func filingWarn(dir, warning string) string {
	fmt.Fprintf(os.Stderr, "ork: %s: %s\n", dir, warning)
	return warning
}
