// SPDX-License-Identifier: GPL-3.0-or-later

package cli

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/squalor-xyz/ork/internal/daemon"
	"github.com/squalor-xyz/ork/internal/engine"
	"github.com/squalor-xyz/ork/internal/ipc"
	"github.com/squalor-xyz/ork/internal/runrec"
)

func daemonBuild(ctx context.Context, call func(context.Context, string, any, any) error) (string, error) {
	var info daemon.DaemonInfoResult
	err := call(ctx, daemon.MethodDaemonInfo, nil, &info)
	var reply *ipc.Error
	if errors.As(err, &reply) && reply.Code == daemon.CodeUnknownMethod {
		return "unknown", nil
	}
	return info.BuildID, err
}

// CheckDaemonBuild warns about a stale daemon. It may compare committed files
// in registered repositories, but does not request daemon project status.
// An older daemon that does not know daemon.info has an unknown build.
func (a *App) CheckDaemonBuild(ctx context.Context, c *daemon.Client, stderr io.Writer) (string, error) {
	build, err := daemonBuild(ctx, c.Call)
	if err != nil {
		return "", err
	}
	a.warnStale(ctx, &output{stderr: stderr}, build)
	return build, nil
}

func (a *App) buildID() string {
	if a.BuildID == "" {
		return "dev"
	}
	return a.BuildID
}

func (a *App) staleWarning(ctx context.Context, build string) string {
	if stale, _ := a.staleBuild(ctx, build); !stale {
		return ""
	}
	if build == "" {
		build = "unknown"
	}
	return fmt.Sprintf("stale daemon build %s differs from CLI build %s; run `ork daemon restart`", build, a.buildID())
}

func (a *App) warnStale(ctx context.Context, o *output, build string) {
	if warning := a.staleWarning(ctx, build); warning != "" {
		fmt.Fprintf(o.stderr, "ork: warning: %s\n", warning)
	}
}

// saveRestartPath saves the shell PATH for later daemon starts (S2213,
// adj 1463), keeping existing saved folders the shell lacks unless drop.
func (a *App) saveRestartPath(o *output, drop bool) {
	kept, err := daemon.SaveRestartPath(daemon.PathsIn(filepath.Dir(a.Socket)), os.Getenv("PATH"), drop)
	if err != nil {
		fmt.Fprintf(o.stderr, "ork: warning: cannot save the daemon PATH: %v\n", err)
		return
	}
	if len(kept) > 0 {
		names := make([]string, len(kept))
		for i, d := range kept {
			names[i] = runrec.PlainText(d)
		}
		fmt.Fprintf(o.stderr, "ork: warning: this shell's PATH lacks folders of the saved daemon PATH; kept at the end: %s (--drop-path drops them)\n", strings.Join(names, ", "))
	}
}

// daemonCommand never starts a daemon just to stop it. Restart waits until
// the old socket is removed, then uses the usual start-and-connect path.
func (a *App) daemonCommand(ctx context.Context, o *output, args []string) int {
	if len(args) == 2 && args[0] == "run" && isHelpFlag(args[1]) {
		// ork daemon run is served by cmd/ork; its usage is still ork's own (S290).
		return o.printHelp("daemon", "run")
	}
	if len(args) == 0 {
		return o.usage("daemon needs status, stop, restart or run")
	}
	if args[0] == "status" {
		return a.daemonStatus(ctx, o, args[1:])
	}
	if args[0] != "stop" && args[0] != "restart" {
		return o.usage("unknown daemon command %q; use status, stop, restart or run", args[0])
	}
	sub := args[0]
	fs := flag.NewFlagSet("daemon "+sub, flag.ContinueOnError)
	force := fs.Bool("force", false, "cancel active work")
	rebuild := fs.Bool("rebuild", false, "build the self-host project before restarting")
	drain := fs.Bool("drain", false, "drain before rebuilding and restarting")
	dropPath := fs.Bool("drop-path", false, "drop saved PATH folders the shell lacks")
	fs.BoolVar(&o.json, "json", o.json, "print JSON")
	pos, err := parse(fs, args[1:])
	if err != nil {
		return o.usage("daemon %s: %v", sub, err)
	}
	if len(pos) != 0 {
		return o.usage("daemon %s takes no arguments", sub)
	}
	if *rebuild && sub != "restart" {
		return o.usage("--rebuild needs daemon restart")
	}
	if *drain && (sub != "restart" || *rebuild || *force) {
		return o.usage("--drain needs daemon restart without --rebuild or --force")
	}
	if *dropPath && sub != "restart" {
		return o.usage("--drop-path needs daemon restart")
	}
	restartApp := *a
	c, err := daemon.Dial(ctx, a.Socket)
	if *drain && err != nil {
		return o.fail(ExitFailure, codeDaemon, "daemon not restarted: --drain needs the running daemon")
	}
	if *rebuild && err != nil {
		return o.fail(ExitFailure, codeDaemon, "daemon not restarted: rebuild needs the running daemon's self-host status: "+err.Error())
	}
	if err != nil {
		// A missing socket or a dead daemon's leftover socket is already stopped.
		if !errors.Is(err, os.ErrNotExist) && !errors.Is(err, syscall.ECONNREFUSED) {
			return o.fail(ExitFailure, codeDaemon, err.Error())
		}
	} else {
		defer c.Close()
		if *drain {
			var result daemon.DrainResult
			err := c.Call(ctx, daemon.MethodDaemonDrain, nil, &result)
			var reply *ipc.Error
			if errors.As(err, &reply) && reply.Code == daemon.CodeUnknownMethod {
				return o.fail(ExitFailure, reply.Code, "daemon predates daemon.drain; use ork daemon restart --rebuild")
			}
			if err != nil {
				return o.failErr(err)
			}
			a.saveRestartPath(o, *dropPath)
			if o.json {
				return o.printJSON(result)
			}
			fmt.Fprintln(o.stdout, result.Message)
			fmt.Fprintln(o.stdout, "the daemon restarts when no role runs; follow it with ork daemon status")
			return ExitOK
		}
		if *rebuild {
			var status daemon.StatusResult
			if err := c.Call(ctx, daemon.MethodStatus, daemon.StatusParams{}, &status); err != nil {
				return o.fail(ExitFailure, codeDaemon, "daemon not restarted: cannot check rebuild safety: "+err.Error())
			}
			if err := rebuildProject(ctx, status); err != nil {
				return o.fail(ExitFailure, codeDaemon, err.Error())
			}
			if a.PrepareRestart != nil {
				start, err := a.PrepareRestart(ctx)
				if err != nil {
					return o.fail(ExitFailure, codeDaemon, "daemon not restarted: "+err.Error())
				}
				restartApp.Start = start
			}
		}
		// A failed build probe must not prevent an explicit shutdown request.
		_, _ = a.CheckDaemonBuild(ctx, c, o.stderr)
		var result daemon.StopResult
		err = c.Call(ctx, daemon.MethodDaemonStop, daemon.StopParams{Force: *force}, &result)
		c.Close()
		var reply *ipc.Error
		if errors.As(err, &reply) && reply.Code == daemon.CodeUnknownMethod {
			// ork sends no signal (decision 118): print the hint and stop.
			return o.fail(ExitFailure, reply.Code, a.predatesStop(ctx))
		}
		if err != nil {
			return o.failErr(err)
		}
		wait := a.StartWait
		if wait <= 0 {
			wait = defaultStartWait
		}
		waitCtx, cancel := context.WithTimeout(ctx, wait)
		defer cancel()
		for {
			_, err := os.Lstat(a.Socket)
			if errors.Is(err, os.ErrNotExist) {
				break
			}
			if err != nil {
				return o.fail(ExitFailure, codeDaemon, err.Error())
			}
			select {
			case <-waitCtx.Done():
				return o.fail(ExitFailure, codeDaemon, "daemon did not stop: "+waitCtx.Err().Error())
			case <-time.After(defaultPollEvery):
			}
		}
	}
	if sub == "restart" {
		// S1641 (*proposed*): the PATH of this shell, plus the existing saved
		// folders it lacks unless --drop-path (S2213, adj 1463), is the one
		// every daemon that starts later runs with. Only an explicit restart
		// saves it. A write error is a warning: the restart itself still works.
		a.saveRestartPath(o, *dropPath)
		c, err := restartApp.connect(ctx)
		if err != nil {
			return o.fail(ExitFailure, codeDaemon, err.Error())
		}
		c.Close()
	}
	state := "stopped"
	if sub == "restart" {
		state = "restarted"
	}
	if o.json {
		return o.printJSON(map[string]bool{state: true})
	}
	fmt.Fprintf(o.stdout, "daemon %s\n", state)
	return ExitOK
}

// rebuildProject fails closed before sending daemon.stop. --force never
// bypasses this check: a build can replace the executable a role is using.
func rebuildProject(ctx context.Context, status daemon.StatusResult) error {
	for _, p := range status.Projects {
		held := map[string]bool{}
		for _, r := range p.EngineRuns {
			if r.Wait == engine.HoldReason {
				held[r.Worktree] = true
			}
		}
		for _, r := range p.ActiveRelays {
			if r.Running > 0 && !held[r.Worktree] {
				return fmt.Errorf("daemon not restarted: run %s has a role running", r.ID)
			}
		}
		for _, r := range p.EngineRuns {
			if r.Wait == engine.HoldReason {
				continue
			}
			switch r.State {
			case runrec.StateCommitted, runrec.StateStopped, runrec.StatePaused, runrec.StateAwaitingApproval:
			default:
				return fmt.Errorf("daemon not restarted: run %s has a role running", r.ID)
			}
		}
	}
	if status.RolesRunning {
		return fmt.Errorf("daemon not restarted: a role is running; wait for its run to become idle")
	}
	for _, p := range status.Projects {
		if !p.SelfHost {
			continue
		}
		if p.BuildCommand == "" {
			return fmt.Errorf("daemon not restarted: no build_command; set it with `ork projects set %s --build CMD`", engine.ShellWord(p.Name))
		}
		// The build is the daemon's own code too (S431): one helper, one timeout.
		if berr := daemon.RunBuild(ctx, p.Path, p.BuildCommand); berr != nil {
			return fmt.Errorf("%s\ndaemon not restarted", berr)
		}
		return nil
	}
	return fmt.Errorf("daemon not restarted: registered project is not self-host")
}

// predatesStop is the guidance for a daemon that answers unknown_method to
// daemon.stop. The wording is *proposed*. It reads the pid file and asks the
// daemon's status whether a role runs; it uses the older status fields,
// because a daemon without daemon.stop lacks roles_running.
func (a *App) predatesStop(ctx context.Context) string {
	msg := "daemon predates daemon.stop; "
	b, err := os.ReadFile(a.Pid)
	pid := strings.TrimSpace(string(b))
	if n, aerr := strconv.Atoi(pid); err == nil && aerr == nil && n > 0 {
		msg += fmt.Sprintf("pid %s; stop it with: kill -TERM %s", pid, pid)
	} else {
		msg += fmt.Sprintf("cannot read its pid from %q; stop it by its pid with kill -TERM", a.Pid)
	}
	statusCtx, cancel := context.WithTimeout(ctx, defaultStartWait)
	defer cancel()
	switch running, err := a.roleMayRun(statusCtx); {
	case err != nil:
		msg += "\nwarning: a role may be running; stopping the daemon ends it"
	case running:
		msg += "\nwarning: a role is running; stopping the daemon ends it"
	}
	return msg
}

// roleMayRun reports an active relay with a running role, or an engine run
// outside the states the daemon treats as idle.
func (a *App) roleMayRun(ctx context.Context) (bool, error) {
	c, err := daemon.Dial(ctx, a.Socket)
	if err != nil {
		return false, err
	}
	defer c.Close()
	var st daemon.StatusResult
	if err := c.Call(ctx, daemon.MethodStatus, daemon.StatusParams{}, &st); err != nil {
		return false, err
	}
	for _, p := range st.Projects {
		for _, r := range p.ActiveRelays {
			if r.Running > 0 {
				return true, nil
			}
		}
		for _, r := range p.EngineRuns {
			switch r.State {
			case runrec.StateCommitted, runrec.StateStopped, runrec.StatePaused, runrec.StateAwaitingApproval:
			default:
				return true, nil
			}
		}
	}
	return false, nil
}
