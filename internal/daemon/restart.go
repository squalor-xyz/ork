// SPDX-License-Identifier: GPL-3.0-or-later

package daemon

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/squalor-xyz/ork/internal/ipc"
)

// StartExe starts `ork daemon run` from exe, detached: in its own session, with
// stderr in daemon.log beside the socket. The command that started it waits for
// the socket, as cli.App.connect does for StartWait. A child that finds the lock
// held by a daemon that is exiting retries it for two seconds (cmd/ork
// serveWithRetry), so the race with that exit still serves. The CLI and a
// daemon that rebuilds itself (S431, *proposed*; adj 464 and adj 465) both
// start a daemon this way.
func StartExe(ctx context.Context, exe string, paths Paths) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := ipc.MkdirPrivate(paths.Dir); err != nil {
		return err
	}
	log, err := os.OpenFile(filepath.Join(paths.Dir, "daemon.log"), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	defer log.Close()
	devNull, err := os.OpenFile(os.DevNull, os.O_RDWR, 0)
	if err != nil {
		return err
	}
	defer devNull.Close()
	cmd := exec.Command(exe, "daemon", "run")
	cmd.Env = startEnv(paths, os.Environ())
	cmd.Stdin, cmd.Stdout, cmd.Stderr = devNull, devNull, log
	detach(cmd)
	if err := cmd.Start(); err != nil {
		return err
	}
	go cmd.Wait() // the daemon outlives this command; the wait only reaps it
	return nil
}

// startPathFile is the file in the state directory that holds the PATH of the
// last explicit `ork daemon restart` (S1641, *proposed*).
const startPathFile = "daemon-path"

// SaveStartPath writes path as the PATH every later daemon start uses (S1641,
// *proposed*), at mode 0600, through a temp file and a rename. Only PATH is
// kept: the rest of the environment can hold vendor keys and tokens.
func SaveStartPath(paths Paths, path string) error {
	if err := ipc.MkdirPrivate(paths.Dir); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(paths.Dir, startPathFile+".*")
	if err != nil {
		return err
	}
	name := tmp.Name()
	_, err = tmp.WriteString(path)
	if cerr := tmp.Close(); err == nil {
		err = cerr
	}
	if err == nil {
		err = os.Chmod(name, 0o600)
	}
	if err == nil {
		err = os.Rename(name, filepath.Join(paths.Dir, startPathFile))
	}
	if err != nil {
		os.Remove(name)
	}
	return err
}

// SaveRestartPath saves path for later daemon starts (S2213, adj 1463).
// Unless drop is set, existing folders of the previously saved PATH that the
// new PATH lacks are kept at the end, and returned. The write goes through
// SaveStartPath; on error no kept folders are returned.
func SaveRestartPath(paths Paths, path string, drop bool) ([]string, error) {
	var kept []string
	if !drop {
		if saved, ok := startPath(paths); ok {
			inNew := map[string]bool{}
			for _, e := range filepath.SplitList(path) {
				inNew[filepath.Clean(e)] = true
			}
			seen := map[string]bool{}
			for _, e := range filepath.SplitList(saved) {
				if !filepath.IsAbs(e) || inNew[filepath.Clean(e)] || seen[filepath.Clean(e)] {
					continue
				}
				info, err := os.Stat(e)
				if err != nil || !info.IsDir() {
					continue
				}
				seen[filepath.Clean(e)] = true
				kept = append(kept, e)
			}
			if len(kept) > 0 {
				if path == "" {
					path = strings.Join(kept, string(filepath.ListSeparator))
				} else {
					path += string(filepath.ListSeparator) + strings.Join(kept, string(filepath.ListSeparator))
				}
			}
		}
	}
	if err := SaveStartPath(paths, path); err != nil {
		return nil, err
	}
	return kept, nil
}

// startPath is the PATH SaveStartPath saved, and false when there is none.
func startPath(paths Paths) (string, bool) {
	b, err := os.ReadFile(filepath.Join(paths.Dir, startPathFile))
	if err != nil || len(b) == 0 {
		return "", false
	}
	return string(b), true
}

// startEnv is the environment a daemon starts with: environ with its PATH
// replaced by the saved one (or added), or environ itself when none is saved.
func startEnv(paths Paths, environ []string) []string {
	path, ok := startPath(paths)
	if !ok {
		return environ
	}
	out := make([]string, 0, len(environ)+1)
	replaced := false
	for _, kv := range environ {
		if strings.HasPrefix(kv, "PATH=") {
			if !replaced {
				out = append(out, "PATH="+path)
				replaced = true
			}
			continue
		}
		out = append(out, kv)
	}
	if !replaced {
		out = append(out, "PATH="+path)
	}
	return out
}

// PrepareRestartExe captures the launch target before daemon.stop: it checks
// that exe is an executable file and returns the function that starts it.
func PrepareRestartExe(ctx context.Context, exe string, paths Paths) (func(context.Context) error, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	exe = strings.TrimSuffix(exe, " (deleted)")
	info, err := os.Stat(exe)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() || info.Mode().Perm()&0111 == 0 {
		return nil, fmt.Errorf("daemon executable %q is not executable", exe)
	}
	return func(ctx context.Context) error { return StartExe(ctx, exe, paths) }, nil
}
