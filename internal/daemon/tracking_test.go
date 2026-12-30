// SPDX-License-Identifier: GPL-3.0-or-later

package daemon

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/squalor-xyz/ork/internal/clitest"
	"github.com/squalor-xyz/ork/internal/ipc"
)

func trackingGit(t *testing.T, dir string, args ...string) string {
	t.Helper()
	out, err := exec.Command("git", append([]string{"-C", dir}, args...)...).CombinedOutput()
	if err != nil {
		t.Fatalf("git %s: %v\n%s", strings.Join(args, " "), err, out)
	}
	return strings.TrimSpace(string(out))
}

func trackingWrite(t *testing.T, path, text string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

// trackingDaemon is a daemon whose project p is a git repository on main with
// slicer files and an adj store committed.
func trackingDaemon(t *testing.T) (*Daemon, string) {
	t.Helper()
	return trackingDaemonWith(t)
}

// trackingDaemonWith is trackingDaemon with extra slicer routes. They go before
// the success route of `slicer render`, so one of them can answer it first.
func trackingDaemonWith(t *testing.T, routes ...clitest.Route) (*Daemon, string) {
	t.Helper()
	t.Setenv("GIT_CONFIG_GLOBAL", filepath.Join(t.TempDir(), "gitconfig"))
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	for _, key := range []string{"GIT_AUTHOR_NAME", "GIT_COMMITTER_NAME"} {
		t.Setenv(key, "Test")
	}
	for _, key := range []string{"GIT_AUTHOR_EMAIL", "GIT_COMMITTER_EMAIL"} {
		t.Setenv(key, "test@example.invalid")
	}
	root := t.TempDir()
	renderRoute := clitest.Route{Tool: "slicer", Args: []string{"render", "--json", "--root", filepath.Join(root, "p")}, Stdout: `{}`}
	// A wake reads the refile state (S1821). With nothing tracked on either side
	// there is no clash, so the reads answer empty.
	refileReads := []clitest.Route{
		{Tool: "slicer", Args: []string{"list", "--all", "--json", "--lean", "--root", clitest.AnyArg}, Stdout: `[]`},
		{Tool: "slicer", Args: []string{"goals", "--json", "--root", clitest.AnyArg}, Stdout: `{}`},
		{Tool: "adj", Args: []string{"list", "--json", "--root", clitest.AnyArg}, Stdout: `{"records":[]}`},
	}
	d, _, p := runDaemonIn(t, root, nil, append(append(routes, refileReads...), renderRoute)...)
	d.runs.deps.GitBin = "git"
	trackingWrite(t, filepath.Join(p.Path, ".adjudicate.json"), "{\"store\":\"decisions\"}\n")
	trackingWrite(t, filepath.Join(p.Path, ".slicer", "index.json"), "{}\n")
	trackingGit(t, p.Path, "init", "-q", "-b", "main")
	trackingGit(t, p.Path, "add", "-A")
	trackingGit(t, p.Path, "commit", "-q", "-m", "init")
	return d, p.Path
}

// trackingDaemonWithOrigin is trackingDaemonWith with a bare origin on main,
// so a filing publish can fetch and push.
func trackingDaemonWithOrigin(t *testing.T, routes ...clitest.Route) (*Daemon, string) {
	d, P := trackingDaemonWith(t, routes...)
	origin := filepath.Join(filepath.Dir(P), "origin.git")
	trackingGit(t, filepath.Dir(P), "init", "-q", "--bare", origin)
	trackingGit(t, P, "remote", "add", "origin", origin)
	trackingGit(t, P, "push", "-q", "-u", "origin", "main")
	return d, P
}

func trackingCall(d *Daemon, raw string) (map[string]any, error) {
	v, err := d.handle(context.Background(), MethodTrackingCommit, json.RawMessage(raw))
	if err != nil {
		return nil, err
	}
	b, _ := json.Marshal(v)
	var out map[string]any
	if err := json.Unmarshal(b, &out); err != nil {
		return nil, err
	}
	return out, nil
}

func TestTrackingCommitMethodCommitsOnTheBaseBranch(t *testing.T) {
	d, P := trackingDaemon(t)
	trackingWrite(t, filepath.Join(P, ".slicer", "slices", "S9.json"), "{}\n")
	trackingWrite(t, filepath.Join(P, ".slicer", "slices", "S8.json"), "{}\n")
	trackingWrite(t, filepath.Join(P, "decisions", "0007-x.md"), "x\n")
	out, err := trackingCall(d, `{"project":"p","leave":[".slicer/slices/S8.json"]}`)
	if err != nil {
		t.Fatal(err)
	}
	if out["subject"] != "Tracking edits on main: S9; adj 7" || out["files"] != float64(2) || out["hash"] != trackingGit(t, P, "rev-parse", "--short", "HEAD") {
		t.Errorf("result %v", out)
	}
	if n := trackingGit(t, P, "rev-list", "--count", "HEAD"); n != "2" {
		t.Errorf("%s commits, want 2", n)
	}
	if left := trackingGit(t, P, "ls-files", "--others", "--exclude-standard"); left != ".slicer/slices/S8.json" {
		t.Errorf("untracked %q, want the left file", left)
	}
}

func TestTrackingCommitMethodRendersBeforeCommitting(t *testing.T) {
	d, P := trackingDaemon(t)
	trackingWrite(t, filepath.Join(P, ".slicer", "slices", "S9.json"), "{}\n")
	if _, err := trackingCall(d, `{"project":"p"}`); err != nil {
		t.Fatal(err)
	}
	var renders [][]string
	for _, c := range lastFake.CallsTo("slicer") {
		if len(c.Args) > 0 && c.Args[0] == "render" {
			renders = append(renders, c.Args)
		}
	}
	want := []string{"render", "--json", "--root", P}
	if len(renders) != 1 || strings.Join(renders[0], " ") != strings.Join(want, " ") {
		t.Errorf("slicer render calls %v, want exactly one: %v", renders, want)
	}
}

func TestTrackingCommitMethodRenderFailureCommitsNothing(t *testing.T) {
	d, P := trackingDaemonWith(t, clitest.Route{Tool: "slicer", Args: []string{"render"}, Prefix: true, Stderr: "render broke", Exit: 1})
	trackingWrite(t, filepath.Join(P, ".slicer", "slices", "S9.json"), "{}\n")
	before := trackingGit(t, P, "rev-parse", "HEAD")
	_, err := trackingCall(d, `{"project":"p"}`)
	if err == nil || !strings.HasPrefix(err.Error(), "slicer render: ") {
		t.Fatalf("error %v, want one that starts with %q", err, "slicer render: ")
	}
	if after := trackingGit(t, P, "rev-parse", "HEAD"); after != before {
		t.Errorf("HEAD moved to %s", after)
	}
	if left := trackingGit(t, P, "ls-files", "--others", "--exclude-standard"); left != ".slicer/slices/S9.json" {
		t.Errorf("untracked %q, want the dirty tracking file", left)
	}
}

func TestTrackingCommitMethodErrorCodes(t *testing.T) {
	d, P := trackingDaemon(t)
	for _, tc := range []struct {
		name, raw, code, message string
	}{
		{"nothing", `{"project":"p"}`, CodeNothingToCommit, "no uncommitted tracking files"},
		{"other base", `{"project":"p","base":"x"}`, CodeRefused, "the main checkout is on main, not the base branch x"},
		{"unknown project", `{"project":"nope"}`, CodeNotFound, ""},
		{"no project", `{}`, CodeBadParams, ""},
		{"unknown field", `{"project":"p","message":"m"}`, CodeBadParams, ""},
		{"bad leave", `{"project":"p","leave":["README.md"]}`, CodeBadParams, "--leave README.md is not a tracking path"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			trackingWrite(t, filepath.Join(P, ".slicer", "index.json"), "{\"edit\":\""+tc.name+"\"}\n")
			if tc.name == "nothing" {
				trackingGit(t, P, "checkout", "-q", ".slicer/index.json")
			}
			before := trackingGit(t, P, "rev-parse", "HEAD")
			_, err := trackingCall(d, tc.raw)
			e := ipc.ErrorOf(err)
			if err == nil || e.Code != tc.code || (tc.message != "" && e.Message != tc.message) {
				t.Fatalf("error %v, want code %s message %q", err, tc.code, tc.message)
			}
			if after := trackingGit(t, P, "rev-parse", "HEAD"); after != before {
				t.Errorf("HEAD moved to %s", after)
			}
		})
	}
}

func TestTrackingCommitMethodWaitsForTheSpecLock(t *testing.T) {
	d, P := trackingDaemon(t)
	trackingWrite(t, filepath.Join(P, ".slicer", "index.json"), "{\"edit\":1}\n")
	d.runs.specMu.Lock()
	done := make(chan error, 1)
	go func() {
		_, err := trackingCall(d, `{"project":"p"}`)
		done <- err
	}()
	select {
	case err := <-done:
		d.runs.specMu.Unlock()
		t.Fatalf("committed while a spec answer held the lock (error %v)", err)
	case <-time.After(200 * time.Millisecond):
	}
	d.runs.specMu.Unlock()
	if err := <-done; err != nil {
		t.Fatal(err)
	}
}

func TestTrackingCommitMethodGivesUpOnAHeldSpecLock(t *testing.T) {
	old := trackingSpecWait
	trackingSpecWait = 100 * time.Millisecond
	t.Cleanup(func() { trackingSpecWait = old })
	d, P := trackingDaemon(t)
	trackingWrite(t, filepath.Join(P, ".slicer", "index.json"), "{\"edit\":1}\n")
	before := trackingGit(t, P, "rev-parse", "HEAD")
	d.runs.specMu.Lock()
	defer d.runs.specMu.Unlock()
	done := make(chan error, 1)
	go func() {
		_, err := trackingCall(d, `{"project":"p"}`)
		done <- err
	}()
	var err error
	select {
	case err = <-done:
	case <-time.After(testWait):
		t.Fatal("tracking commit still waits for the spec lock")
	}
	e := ipc.ErrorOf(err)
	want := "a spec check, spec answer or spec draft on p holds the spec lock; run ork tracking commit again when it ends"
	if err == nil || e.Code != CodeRefused || e.Message != want {
		t.Fatalf("error %v, want code %s message %q", err, CodeRefused, want)
	}
	if after := trackingGit(t, P, "rev-parse", "HEAD"); after != before {
		t.Errorf("HEAD moved to %s", after)
	}
}

func TestTrackingCommitMethodStopsWaitingWhenCanceled(t *testing.T) {
	d, P := trackingDaemon(t)
	trackingWrite(t, filepath.Join(P, ".slicer", "index.json"), "{\"edit\":1}\n")
	before := trackingGit(t, P, "rev-parse", "HEAD")
	d.runs.specMu.Lock()
	defer d.runs.specMu.Unlock()
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() {
		_, err := d.handle(ctx, MethodTrackingCommit, json.RawMessage(`{"project":"p"}`))
		done <- err
	}()
	time.Sleep(100 * time.Millisecond)
	cancel()
	select {
	case err := <-done:
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("error %v, want %v", err, context.Canceled)
		}
	case <-time.After(testWait):
		t.Fatal("tracking commit still waits for the spec lock after its context ended")
	}
	if after := trackingGit(t, P, "rev-parse", "HEAD"); after != before {
		t.Errorf("HEAD moved to %s", after)
	}
}
