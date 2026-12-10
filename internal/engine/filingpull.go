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
	// filingPullEvery is how long a successful pull holds the next one off.
	filingPullEvery = 60 * time.Second
	// filingPullTimeout is the deadline of the pull itself.
	filingPullTimeout = 30 * time.Second
	// filingBaseBranch is the only branch ork pulls before a filing.
	filingBaseBranch = "main"
)

// filingPulls keeps the time of the last successful pull per checkout (S1644).
var filingPulls = struct {
	mu sync.Mutex
	at map[string]time.Time
}{at: map[string]time.Time{}}

// PullBeforeFiling runs `git pull --ff-only` in the main checkout dir before
// ork files a slice there, so a slice filed from another clone is seen first
// (S1644, adj 1110). It pulls only when dir is on its base branch (main) and
// that branch has an upstream, at most once a minute per checkout, and never
// while a landing of the project runs. It never stops the filing: a failed
// pull returns a one-line warning ("pull before filing: ..."), and the caller
// files anyway and keeps the warning. It returns "" when it pulled or skipped
// without cause for a warning. Each warning is also written to stderr, which
// is the daemon's log.
func PullBeforeFiling(ctx context.Context, d Deps, dir string) string {
	release, ok := d.landings().TryAcquire(dir)
	if !ok {
		return filingWarn(dir, "pull before filing skipped: a landing is in progress")
	}
	defer release()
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
	now := d.now()
	filingPulls.mu.Lock()
	last, pulled := filingPulls.at[dir]
	filingPulls.mu.Unlock()
	if pulled && now.Sub(last) < filingPullEvery {
		return ""
	}
	if _, err := git(filingPullTimeout, append(os.Environ(), "GIT_TERMINAL_PROMPT=0"), "pull", "--ff-only"); err != nil {
		return filingWarn(dir, "pull before filing: "+oneLine(err.Error()))
	}
	filingPulls.mu.Lock()
	filingPulls.at[dir] = d.now()
	filingPulls.mu.Unlock()
	return ""
}

// filingWarn writes a pre-filing pull warning to stderr and returns it.
func filingWarn(dir, warning string) string {
	fmt.Fprintf(os.Stderr, "ork: %s: %s\n", dir, warning)
	return warning
}
