// SPDX-License-Identifier: GPL-3.0-or-later

package daemon

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/squalor-xyz/ork/internal/clirun"
	"github.com/squalor-xyz/ork/internal/clitest"
	"github.com/squalor-xyz/ork/internal/ipc"
	"github.com/squalor-xyz/ork/internal/runrec"
)

func wakeCall(d *Daemon, raw string) (map[string]any, error) {
	v, err := d.handle(context.Background(), "project.wake", json.RawMessage(raw))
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

func wakeSettings(t *testing.T, d *Daemon, raw string) {
	t.Helper()
	if _, err := d.handle(context.Background(), MethodProjectsSet, json.RawMessage(raw)); err != nil {
		t.Fatal(err)
	}
}

func wakeStep(t *testing.T, out map[string]any, name string) map[string]any {
	t.Helper()
	step, _ := out[name].(map[string]any)
	if step == nil {
		t.Fatalf("result has no %s step: %v", name, out)
	}
	return step
}

func TestProjectWakePullsBeforePush(t *testing.T) {
	d, project := trackingDaemon(t)
	wakeSettings(t, d, `{"name":"p","push":true}`)
	bare := filepath.Join(t.TempDir(), "origin.git")
	trackingGit(t, t.TempDir(), "init", "-q", "--bare", "-b", "main", bare)
	trackingGit(t, project, "remote", "add", "origin", bare)
	trackingGit(t, project, "push", "-u", "origin", "HEAD")
	other := t.TempDir()
	trackingGit(t, other, "clone", "-q", bare, "clone")
	clone := filepath.Join(other, "clone")
	trackingGit(t, clone, "config", "user.name", "Test")
	trackingGit(t, clone, "config", "user.email", "test@example.invalid")
	trackingWrite(t, filepath.Join(clone, "remote.txt"), "remote\n")
	trackingGit(t, clone, "add", "remote.txt")
	trackingGit(t, clone, "commit", "-q", "-m", "remote")
	trackingGit(t, clone, "push", "-q")
	want := trackingGit(t, clone, "rev-parse", "HEAD")
	out, err := wakeCall(d, `{"project":"p"}`)
	if err != nil {
		t.Fatal(err)
	}
	if got := trackingGit(t, project, "rev-parse", "HEAD"); got != want {
		t.Fatalf("project HEAD = %s, want pulled %s; result %v", got, want, out)
	}
}

func TestProjectWakeSkipsPullDuringLanding(t *testing.T) {
	d, project := trackingDaemon(t)
	wakeSettings(t, d, `{"name":"p","push":true}`)
	bare := filepath.Join(t.TempDir(), "origin.git")
	trackingGit(t, t.TempDir(), "init", "-q", "--bare", "-b", "main", bare)
	trackingGit(t, project, "remote", "add", "origin", bare)
	trackingGit(t, project, "push", "-u", "origin", "HEAD")
	other := t.TempDir()
	trackingGit(t, other, "clone", "-q", bare, "clone")
	clone := filepath.Join(other, "clone")
	trackingGit(t, clone, "config", "user.name", "Test")
	trackingGit(t, clone, "config", "user.email", "test@example.invalid")
	trackingGit(t, clone, "commit", "-q", "--allow-empty", "-m", "remote")
	trackingGit(t, clone, "push", "-q")
	before := trackingGit(t, project, "rev-parse", "HEAD")
	release, ok := d.runs.deps.Landings.TryAcquire(project)
	if !ok {
		t.Fatal("could not hold landing lock")
	}
	defer release()
	out, err := wakeCall(d, `{"project":"p"}`)
	if err != nil {
		t.Fatal(err)
	}
	if got := trackingGit(t, project, "rev-parse", "HEAD"); got != before {
		t.Fatalf("pull changed HEAD during landing: %s, was %s", got, before)
	}
	if push := wakeStep(t, out, "push"); push["state"] != "error" || push["error"] != "git pull skipped: a landing is in progress" {
		t.Fatalf("push = %v, want landing lock error", push)
	}
}

// TestProjectWakeReleasesLandingLock checks both successful and failed pulls.
// ork:passes-on-base
func TestProjectWakeReleasesLandingLock(t *testing.T) {
	for _, withRemote := range []bool{false, true} {
		t.Run(fmt.Sprint(withRemote), func(t *testing.T) {
			d, project := trackingDaemon(t)
			wakeSettings(t, d, `{"name":"p","push":true}`)
			if withRemote {
				bare := filepath.Join(t.TempDir(), "origin.git")
				trackingGit(t, t.TempDir(), "init", "-q", "--bare", "-b", "main", bare)
				trackingGit(t, project, "remote", "add", "origin", bare)
				trackingGit(t, project, "push", "-u", "origin", "HEAD")
			}
			if _, err := wakeCall(d, `{"project":"p"}`); err != nil {
				t.Fatal(err)
			}
			release, ok := d.runs.deps.Landings.TryAcquire(project)
			if !ok {
				t.Fatal("wake retained the landing lock")
			}
			release()
		})
	}
}

func TestProjectWakeHoldsLandingLockDuringPush(t *testing.T) {
	d, project := trackingDaemon(t)
	wakeSettings(t, d, `{"name":"p","push":true}`)
	dir := t.TempDir()
	started := filepath.Join(dir, "started")
	proceed := filepath.Join(dir, "proceed")
	script := filepath.Join(dir, "git")
	body := "#!/bin/sh\ncase \"$3\" in\n" +
		"symbolic-ref) echo main ;;\n" +
		"push) : > '" + started + "'; while [ ! -f '" + proceed + "' ]; do sleep 0.01; done ;;\n" +
		"esac\n"
	if err := os.WriteFile(script, []byte(body), 0o700); err != nil {
		t.Fatal(err)
	}
	setGitBin(d, script)
	done := make(chan error, 1)
	go func() {
		_, err := wakeCall(d, `{"project":"p"}`)
		done <- err
	}()
	defer func() {
		_ = os.WriteFile(proceed, nil, 0o600)
		<-done
	}()
	deadline := time.Now().Add(5 * time.Second)
	for {
		if _, err := os.Stat(started); err == nil {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("push did not start")
		}
		time.Sleep(5 * time.Millisecond)
	}
	release, ok := d.runs.deps.Landings.TryAcquire(project)
	if ok {
		release()
		t.Fatal("landing lock is free during push")
	}
}

func TestProjectWakePullFailureSkipsPush(t *testing.T) {
	d, project := trackingDaemon(t)
	wakeSettings(t, d, `{"name":"p","push":true}`)
	bare := filepath.Join(t.TempDir(), "origin.git")
	trackingGit(t, t.TempDir(), "init", "-q", "--bare", "-b", "main", bare)
	trackingGit(t, project, "remote", "add", "origin", bare)
	trackingGit(t, project, "push", "-u", "origin", "HEAD")
	trackingGit(t, project, "branch", "--unset-upstream")
	trackingGit(t, project, "config", "push.default", "current")
	trackingWrite(t, filepath.Join(project, "local.txt"), "local\n")
	trackingGit(t, project, "add", "local.txt")
	trackingGit(t, project, "commit", "-q", "-m", "local")
	before := trackingGit(t, bare, "rev-parse", "main")
	out, err := wakeCall(d, `{"project":"p"}`)
	if err != nil {
		t.Fatal(err)
	}
	push := wakeStep(t, out, "push")
	if after := trackingGit(t, bare, "rev-parse", "main"); after != before {
		t.Fatalf("remote moved to %s after pull failed", after)
	}
	if msg, _ := push["error"].(string); push["state"] != "error" || !strings.HasPrefix(msg, "git pull:") {
		t.Fatalf("push = %v, want git pull error", push)
	}
}

func TestProjectWakeCommitsThenPushes(t *testing.T) {
	d, P := trackingDaemon(t)
	wakeSettings(t, d, `{"name":"p","push":true,"wake_commit":true}`)
	bare := filepath.Join(t.TempDir(), "origin.git")
	if err := os.MkdirAll(bare, 0o755); err != nil {
		t.Fatal(err)
	}
	trackingGit(t, bare, "init", "-q", "--bare", "-b", "main")
	trackingGit(t, P, "remote", "add", "origin", bare)
	trackingGit(t, P, "push", "-u", "origin", "HEAD")
	trackingWrite(t, filepath.Join(P, ".slicer", "slices", "S1.json"), "{}\n")
	out, err := wakeCall(d, `{"project":"p"}`)
	if err != nil {
		t.Fatal(err)
	}
	tracking := wakeStep(t, out, "tracking")
	push := wakeStep(t, out, "push")
	if tracking["state"] != "committed" || tracking["hash"] != trackingGit(t, P, "rev-parse", "--short", "HEAD") || tracking["subject"] != trackingGit(t, P, "log", "-1", "--format=%s") || tracking["files"] != float64(1) {
		t.Fatalf("tracking %v", tracking)
	}
	if push["state"] != "ok" {
		t.Fatalf("push %v", push)
	}
	if trackingGit(t, bare, "rev-parse", "main") != trackingGit(t, P, "rev-parse", "HEAD") {
		t.Fatal("the bare repository main does not equal the project's HEAD")
	}
}

// Covers Implement step 5, third bullet: a tracking error stops the push, and
// the push step carries the tracking message.
func TestProjectWakeTrackingErrorSkipsThePush(t *testing.T) {
	d, P := trackingDaemonWith(t, clitest.Route{Tool: "slicer", Args: []string{"render"}, Prefix: true, Stderr: "render broke", Exit: 1})
	wakeSettings(t, d, `{"name":"p","push":true,"wake_commit":true}`)
	bare := filepath.Join(t.TempDir(), "origin.git")
	if err := os.MkdirAll(bare, 0o755); err != nil {
		t.Fatal(err)
	}
	trackingGit(t, bare, "init", "-q", "--bare", "-b", "main")
	trackingGit(t, P, "remote", "add", "origin", bare)
	trackingGit(t, P, "push", "-u", "origin", "HEAD")
	// A local commit that a push would send.
	trackingWrite(t, filepath.Join(P, "extra.txt"), "x\n")
	trackingGit(t, P, "add", "extra.txt")
	trackingGit(t, P, "commit", "-q", "-m", "local")
	trackingWrite(t, filepath.Join(P, ".slicer", "slices", "S1.json"), "{}\n")
	pushed := trackingGit(t, bare, "rev-parse", "main")
	out, err := wakeCall(d, `{"project":"p"}`)
	if err != nil {
		t.Fatalf("error %v, want a result", err)
	}
	tracking := wakeStep(t, out, "tracking")
	push := wakeStep(t, out, "push")
	msg, _ := tracking["error"].(string)
	if tracking["state"] != "error" || !strings.HasPrefix(msg, "slicer render: ") {
		t.Fatalf("tracking %v", tracking)
	}
	if push["state"] != "error" || push["error"] != msg {
		t.Fatalf("push %v, want state error with the tracking message %q", push, msg)
	}
	if after := trackingGit(t, bare, "rev-parse", "main"); after != pushed {
		t.Fatalf("the bare repository main moved to %s: git push ran", after)
	}
}

func TestProjectWakeOffRunsNoGit(t *testing.T) {
	d, P := trackingDaemon(t)
	logPath := filepath.Join(t.TempDir(), "git.log")
	script := filepath.Join(t.TempDir(), "git")
	if err := os.WriteFile(script, []byte("#!/bin/sh\necho \"$@\" >> '"+logPath+"'\nexit 1\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	setGitBin(d, script)
	trackingWrite(t, filepath.Join(P, ".slicer", "slices", "S1.json"), "{}\n")
	before := trackingGit(t, P, "rev-list", "--count", "HEAD")
	out, err := wakeCall(d, `{"project":"p"}`)
	if err != nil {
		t.Fatal(err)
	}
	if wakeStep(t, out, "push")["state"] != "off" || wakeStep(t, out, "tracking")["state"] != "off" {
		t.Fatalf("result %v", out)
	}
	if after := trackingGit(t, P, "rev-list", "--count", "HEAD"); after != before || before != "1" {
		t.Fatalf("commit count %s, was %s", after, before)
	}
	logged, err := os.ReadFile(logPath)
	if err == nil && len(logged) != 0 {
		t.Fatalf("git ran: %s", logged)
	}
}

func TestProjectWakeNothingToCommitIsOk(t *testing.T) {
	d, P := trackingDaemon(t)
	wakeSettings(t, d, `{"name":"p","wake_commit":true}`)
	before := trackingGit(t, P, "rev-list", "--count", "HEAD")
	out, err := wakeCall(d, `{"project":"p"}`)
	if err != nil {
		t.Fatalf("error %v, want a result", err)
	}
	if wakeStep(t, out, "tracking")["state"] != "nothing_to_commit" || wakeStep(t, out, "push")["state"] != "off" {
		t.Fatalf("result %v", out)
	}
	if after := trackingGit(t, P, "rev-list", "--count", "HEAD"); after != before || before != "1" {
		t.Fatalf("commit count %s, was %s", after, before)
	}
}

// Covers Implement step 5, last bullet: nothing_to_commit is not an error, so a
// clean tree with both settings on still runs git push.
func TestProjectWakeNothingToCommitStillPushes(t *testing.T) {
	d, P := trackingDaemon(t)
	wakeSettings(t, d, `{"name":"p","push":true,"wake_commit":true}`)
	bare := filepath.Join(t.TempDir(), "origin.git")
	if err := os.MkdirAll(bare, 0o755); err != nil {
		t.Fatal(err)
	}
	trackingGit(t, bare, "init", "-q", "--bare", "-b", "main")
	trackingGit(t, P, "remote", "add", "origin", bare)
	trackingGit(t, P, "push", "-u", "origin", "HEAD")
	// A local commit the clean-tree wake must still send.
	trackingWrite(t, filepath.Join(P, "extra.txt"), "x\n")
	trackingGit(t, P, "add", "extra.txt")
	trackingGit(t, P, "commit", "-q", "-m", "local")
	out, err := wakeCall(d, `{"project":"p"}`)
	if err != nil {
		t.Fatalf("error %v, want a result", err)
	}
	if wakeStep(t, out, "tracking")["state"] != "nothing_to_commit" || wakeStep(t, out, "push")["state"] != "ok" {
		t.Fatalf("result %v", out)
	}
	if trackingGit(t, bare, "rev-parse", "main") != trackingGit(t, P, "rev-parse", "HEAD") {
		t.Fatal("the bare repository main does not equal the project's HEAD")
	}
}

func wakeBrokenPushRemote(t *testing.T, project string) {
	t.Helper()
	bare := filepath.Join(t.TempDir(), "origin.git")
	trackingGit(t, t.TempDir(), "init", "-q", "--bare", "-b", "main", bare)
	trackingGit(t, project, "remote", "add", "origin", bare)
	trackingGit(t, project, "push", "-u", "origin", "HEAD")
	trackingGit(t, project, "remote", "set-url", "--push", "origin", filepath.Join(t.TempDir(), "missing"))
}

func TestProjectWakePushFailureIsAResult(t *testing.T) {
	d, project := trackingDaemon(t)
	wakeBrokenPushRemote(t, project)
	wakeSettings(t, d, `{"name":"p","push":true}`)
	out, err := wakeCall(d, `{"project":"p"}`)
	if err != nil {
		t.Fatalf("error %v, want a result", err)
	}
	push := wakeStep(t, out, "push")
	msg, _ := push["error"].(string)
	if push["state"] != "error" || !strings.HasPrefix(msg, "git push:") || wakeStep(t, out, "tracking")["state"] != "off" {
		t.Fatalf("result %v", out)
	}
}

func TestPushErrorText(t *testing.T) {
	exit := &clirun.ExitError{Result: clirun.Result{ExitCode: 128, Stderr: []byte("fatal: no remote\n")}}
	for _, tc := range []struct {
		name string
		err  error
		want string
	}{
		{"stderr", exit, "git push: exit 128: fatal: no remote"},
		{"empty stderr", &clirun.ExitError{Result: clirun.Result{ExitCode: 128}}, "git push: exit 128"},
		{"plain", errors.New("boom"), "git push: boom"},
		{"wrapped", fmt.Errorf("wrapper: %w", exit), "git push: exit 128: fatal: no remote"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := pushErrorText(tc.err); got != tc.want {
				t.Errorf("pushErrorText = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestProjectWakePushErrorHasNoCallText(t *testing.T) {
	d, project := trackingDaemon(t)
	wakeBrokenPushRemote(t, project)
	wakeSettings(t, d, `{"name":"p","push":true}`)
	out, err := wakeCall(d, `{"project":"p"}`)
	if err != nil {
		t.Fatal(err)
	}
	push := wakeStep(t, out, "push")
	msg, _ := push["error"].(string)
	if !strings.HasPrefix(msg, "git push: exit ") {
		t.Errorf("push error has no short exit prefix: %q", msg)
	}
	if strings.Contains(msg, " -C ") {
		t.Errorf("push error contains call arguments: %q", msg)
	}
	if strings.Contains(msg, project) {
		t.Errorf("push error contains project path: %q", msg)
	}
	parts := strings.SplitN(msg, ": ", 3)
	if len(parts) != 3 || strings.TrimSpace(parts[2]) == "" {
		t.Errorf("push error lacks git stderr: %q", msg)
	}
}

func TestProjectWakeRefusesACheckoutOffMain(t *testing.T) {
	d, P := trackingDaemon(t)
	wakeSettings(t, d, `{"name":"p","push":true,"wake_commit":true}`)
	trackingGit(t, P, "checkout", "-q", "-b", "dev")
	trackingWrite(t, filepath.Join(P, ".slicer", "slices", "S1.json"), "{}\n")
	before := trackingGit(t, P, "rev-parse", "HEAD")
	renders := 0
	for _, c := range lastFake.CallsTo("slicer") {
		if len(c.Args) > 0 && c.Args[0] == "render" {
			renders++
		}
	}
	out, err := wakeCall(d, `{"project":"p"}`)
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"push", "tracking"} {
		step := wakeStep(t, out, name)
		msg, _ := step["error"].(string)
		if step["state"] != "error" || !strings.Contains(msg, "not the base branch main") {
			t.Fatalf("%s %v", name, step)
		}
	}
	if wakeStep(t, out, "file")["state"] != "off" {
		t.Fatalf("file %v, want off when file_later is off", wakeStep(t, out, "file"))
	}
	if after := trackingGit(t, P, "rev-parse", "HEAD"); after != before {
		t.Fatalf("HEAD moved to %s", after)
	}
	afterRenders := 0
	for _, c := range lastFake.CallsTo("slicer") {
		if len(c.Args) > 0 && c.Args[0] == "render" {
			afterRenders++
		}
	}
	if afterRenders != renders {
		t.Fatalf("slicer render calls %d, was %d", afterRenders, renders)
	}
}

func TestProjectWakeRejectsAnEmptyOrUnknownProject(t *testing.T) {
	d, _ := trackingDaemon(t)
	_, err := wakeCall(d, `{}`)
	if e := ipc.ErrorOf(err); err == nil || e.Code != CodeBadParams {
		t.Fatalf("empty project: %v", err)
	}
	_, err = wakeCall(d, `{"project":"nope"}`)
	if e := ipc.ErrorOf(err); err == nil || e.Code != CodeNotFound {
		t.Fatalf("unknown project: %v", err)
	}
}

func TestProjectWakeRefusesADetachedCheckout(t *testing.T) {
	d, P := trackingDaemon(t)
	wakeSettings(t, d, `{"name":"p","push":true,"wake_commit":true}`)
	trackingGit(t, P, "checkout", "-q", "--detach")
	trackingWrite(t, filepath.Join(P, ".slicer", "slices", "S1.json"), "{}\n")
	before := trackingGit(t, P, "rev-parse", "HEAD")
	renders := 0
	for _, c := range lastFake.CallsTo("slicer") {
		if len(c.Args) > 0 && c.Args[0] == "render" {
			renders++
		}
	}
	out, err := wakeCall(d, `{"project":"p"}`)
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"push", "tracking"} {
		step := wakeStep(t, out, name)
		msg, _ := step["error"].(string)
		// This git reports a detached HEAD as exit 128, so the read keeps its
		// own message. Exit 1 still uses the not-on-a-branch message.
		if step["state"] != "error" || (!strings.Contains(msg, "not a symbolic ref") && !strings.Contains(msg, "not on a branch, not the base branch main")) {
			t.Fatalf("%s %v", name, step)
		}
	}
	if after := trackingGit(t, P, "rev-parse", "HEAD"); after != before {
		t.Fatalf("HEAD moved to %s", after)
	}
	afterRenders := 0
	for _, c := range lastFake.CallsTo("slicer") {
		if len(c.Args) > 0 && c.Args[0] == "render" {
			afterRenders++
		}
	}
	if afterRenders != renders {
		t.Fatalf("slicer render calls %d, was %d", afterRenders, renders)
	}
}

func wakeLaterFinding(title string) runrec.Finding {
	return runrec.Finding{Kind: runrec.FindingLater, Role: "reviewer", Round: 1, Title: title, Text: title}
}

func wakePutRun(t *testing.T, d *Daemon, rec runrec.Record, at time.Time) {
	t.Helper()
	r, err := d.runs.deps.Store.Create(rec)
	if err != nil {
		t.Fatal(err)
	}
	if err := r.Update(func(got *runrec.Record) {
		got.CreatedAt = at
		if !rec.LandedAt.IsZero() {
			got.LandedAt = rec.LandedAt
		}
		if !rec.DismissedAt.IsZero() {
			got.DismissedAt = rec.DismissedAt
		}
	}); err != nil {
		t.Fatal(err)
	}
}

func wakeFiled(t *testing.T, d *Daemon, id string) []string {
	t.Helper()
	r, err := d.runs.deps.Store.Open(id)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, f := range r.Snapshot().Findings {
		got = append(got, f.Filed)
	}
	return got
}

func wakeSlicerVerbs(verbs ...string) []string {
	want := map[string]bool{}
	for _, v := range verbs {
		want[v] = true
	}
	var got []string
	for _, c := range lastFake.CallsTo("slicer") {
		if len(c.Args) > 0 && (len(want) == 0 || want[c.Args[0]]) {
			got = append(got, c.Args[0])
		}
	}
	return got
}

func wakeIDs(step map[string]any) []string {
	raw, _ := step["ids"].([]any)
	var ids []string
	for _, id := range raw {
		s, _ := id.(string)
		ids = append(ids, s)
	}
	return ids
}

func TestProjectWakeFileLaterOffDoesNotFile(t *testing.T) {
	d, _ := trackingDaemon(t)
	wakePutRun(t, d, runrec.Record{ID: "r-off", Project: "p", Item: "S1", State: runrec.StateCommitted, Findings: []runrec.Finding{wakeLaterFinding("Leave it")}}, time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC))
	logPath := filepath.Join(t.TempDir(), "git.log")
	script := filepath.Join(t.TempDir(), "git")
	if err := os.WriteFile(script, []byte("#!/bin/sh\necho \"$@\" >> '"+logPath+"'\nexit 1\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	setGitBin(d, script)
	before := len(wakeSlicerVerbs("add"))
	out, err := wakeCall(d, `{"project":"p"}`)
	if err != nil {
		t.Fatal(err)
	}
	file := wakeStep(t, out, "file")
	if file["state"] != "off" || file["ids"] != nil || file["error"] != nil {
		t.Fatalf("file %v", file)
	}
	if wakeStep(t, out, "push")["state"] != "off" || wakeStep(t, out, "tracking")["state"] != "off" {
		t.Fatalf("result %v", out)
	}
	if got := wakeFiled(t, d, "r-off"); len(got) != 1 || got[0] != "" {
		t.Fatalf("filed %q", got)
	}
	if verbs := wakeSlicerVerbs("add"); len(verbs) != before {
		t.Fatalf("slicer add calls %v", verbs)
	}
	logged, readErr := os.ReadFile(logPath)
	if readErr == nil && len(logged) != 0 {
		t.Fatalf("git ran: %s", logged)
	}
}

func TestProjectWakeFilesEachOpenLaterFinding(t *testing.T) {
	d, _ := trackingDaemonWith(t,
		clitest.Route{Tool: "slicer", Args: []string{"add"}, Prefix: true, Seq: []clitest.Reply{
			{Stdout: `{"id":"S901","existing":false}`},
			{Stdout: `{"id":"S902","existing":false}`},
			{Stdout: `{"id":"S903","existing":false}`},
			{Stdout: `{"id":"S904","existing":false}`},
		}},
		clitest.Route{Tool: "slicer", Args: []string{"promote"}, Prefix: true, Stdout: `{}`},
	)
	wakeSettings(t, d, `{"name":"p","file_later":true}`)
	at := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	landedAt := at.Add(time.Hour)
	wakePutRun(t, d, runrec.Record{ID: "r-open", Project: "p", Item: "S1", State: runrec.StateCommitted, Findings: []runrec.Finding{
		wakeLaterFinding("Alpha"),
		{Kind: runrec.FindingOwner, Title: "Ask the owner", Text: "Ask the owner"},
		{Kind: runrec.FindingLater, Title: "Already", Text: "Already", Filed: "SOLD"},
		wakeLaterFinding("Beta"),
	}}, at)
	wakePutRun(t, d, runrec.Record{ID: "r-landed", Project: "p", Item: "S2", State: runrec.StateStopped, LandedAt: landedAt, Findings: []runrec.Finding{wakeLaterFinding("Landed work")}}, at.Add(time.Second))
	wakePutRun(t, d, runrec.Record{ID: "r-dismissed", Project: "p", Item: "S3", State: runrec.StateCommitted, DismissedAt: landedAt, Findings: []runrec.Finding{wakeLaterFinding("Dismissed work")}}, at.Add(2*time.Second))
	wakePutRun(t, d, runrec.Record{ID: "r-old", Project: "p", Item: "S4", State: runrec.StateStopped, Findings: []runrec.Finding{wakeLaterFinding("Old work")}}, at.Add(3*time.Second))
	wakePutRun(t, d, runrec.Record{ID: "r-new", Project: "p", Item: "S4", State: runrec.StateCommitted, Findings: []runrec.Finding{wakeLaterFinding("Gamma")}}, at.Add(4*time.Second))
	wakePutRun(t, d, runrec.Record{ID: "r-stop", Project: "p", Item: "S5", State: runrec.StateStopped, Findings: []runrec.Finding{wakeLaterFinding("Delta")}}, at.Add(5*time.Second))
	out, err := wakeCall(d, `{"project":"p"}`)
	if err != nil {
		t.Fatal(err)
	}
	file := wakeStep(t, out, "file")
	if file["state"] != "filed" || strings.Join(wakeIDs(file), ",") != "S901,S902,S903,S904" {
		t.Fatalf("file %v", file)
	}
	if wakeStep(t, out, "push")["state"] != "off" || wakeStep(t, out, "tracking")["state"] != "off" {
		t.Fatalf("result %v", out)
	}
	var titles []string
	for _, c := range lastFake.CallsTo("slicer") {
		if len(c.Args) > 0 && c.Args[0] == "add" {
			titles = append(titles, c.Args[1])
		}
	}
	if strings.Join(titles, ",") != "Alpha,Beta,Gamma,Delta" {
		t.Fatalf("slicer add titles %q", titles)
	}
	if got := wakeFiled(t, d, "r-open"); strings.Join(got, ",") != "S901,,SOLD,S902" {
		t.Fatalf("r-open filed %q", got)
	}
	if got := wakeFiled(t, d, "r-landed"); strings.Join(got, ",") != "" {
		t.Fatalf("landed filed %q", got)
	}
	if got := wakeFiled(t, d, "r-dismissed"); strings.Join(got, ",") != "" {
		t.Fatalf("dismissed filed %q", got)
	}
	if got := wakeFiled(t, d, "r-old"); strings.Join(got, ",") != "" {
		t.Fatalf("superseded filed %q", got)
	}
	if got := wakeFiled(t, d, "r-new"); strings.Join(got, ",") != "S903" {
		t.Fatalf("newer run filed %q", got)
	}
	if got := wakeFiled(t, d, "r-stop"); strings.Join(got, ",") != "S904" {
		t.Fatalf("stopped run filed %q", got)
	}
}

// wakePullRepos gives project p (path P) a bare origin and a second clone that
// pushes a commit, the other PC of S1644. With diverge set, p also has a local
// commit that origin does not, so the fast-forward pull fails.
func wakePullRepos(t *testing.T, P string, diverge bool) (second string) {
	t.Helper()
	bare := filepath.Join(t.TempDir(), "origin.git")
	trackingGit(t, filepath.Dir(bare), "init", "-q", "--bare", "-b", "main", bare)
	trackingGit(t, P, "remote", "add", "origin", bare)
	trackingGit(t, P, "push", "-q", "-u", "origin", "HEAD")
	second = filepath.Join(t.TempDir(), "second")
	trackingGit(t, filepath.Dir(second), "clone", "-q", bare, second)
	trackingWrite(t, filepath.Join(second, "other.txt"), "other\n")
	trackingGit(t, second, "add", "-A")
	trackingGit(t, second, "commit", "-q", "-m", "other pc")
	trackingGit(t, second, "push", "-q", "origin", "main")
	if diverge {
		trackingWrite(t, filepath.Join(P, "local.txt"), "local\n")
		trackingGit(t, P, "add", "local.txt")
		trackingGit(t, P, "commit", "-q", "-m", "local")
	}
	return second
}

func wakeFileLaterDaemon(t *testing.T) (*Daemon, string) {
	t.Helper()
	d, P := trackingDaemonWith(t,
		clitest.Route{Tool: "slicer", Args: []string{"add"}, Prefix: true, Seq: []clitest.Reply{
			{Stdout: `{"id":"S901","existing":false}`},
			{Stdout: `{"id":"S902","existing":false}`},
		}},
		clitest.Route{Tool: "slicer", Args: []string{"promote"}, Prefix: true, Stdout: `{}`},
	)
	wakeSettings(t, d, `{"name":"p","file_later":true}`)
	wakePutRun(t, d, runrec.Record{ID: "r-pull", Project: "p", Item: "S1", State: runrec.StateCommitted, Findings: []runrec.Finding{
		wakeLaterFinding("Alpha"), wakeLaterFinding("Beta"),
	}}, time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC))
	return d, P
}

// S1644, adj 1110: a pull that cannot fast-forward does not stop the filing;
// its warning is on the File step.
func TestWakeFileLaterCarriesThePullWarning(t *testing.T) {
	d, P := wakeFileLaterDaemon(t)
	wakePullRepos(t, P, true)
	head := trackingGit(t, P, "rev-parse", "HEAD")
	out, err := wakeCall(d, `{"project":"p"}`)
	if err != nil {
		t.Fatal(err)
	}
	file := wakeStep(t, out, "file")
	if file["state"] != "filed" || strings.Join(wakeIDs(file), ",") != "S901,S902" {
		t.Fatalf("file %v", file)
	}
	warning, _ := file["warning"].(string)
	if !strings.HasPrefix(warning, "pull before filing: ") || strings.Contains(warning, "\n") {
		t.Errorf("file warning = %q", warning)
	}
	if got := trackingGit(t, P, "rev-parse", "HEAD"); got != head {
		t.Errorf("HEAD moved to %s", got)
	}
}

// S1644: a checkout that can fast-forward is pulled before the filing and the
// File step has no warning.
func TestWakeFileLaterPullsBeforeFiling(t *testing.T) {
	d, P := wakeFileLaterDaemon(t)
	second := wakePullRepos(t, P, false)
	out, err := wakeCall(d, `{"project":"p"}`)
	if err != nil {
		t.Fatal(err)
	}
	file := wakeStep(t, out, "file")
	if file["state"] != "filed" || file["warning"] != nil {
		t.Fatalf("file %v", file)
	}
	if got, want := trackingGit(t, P, "rev-parse", "HEAD"), trackingGit(t, second, "rev-parse", "HEAD"); got != want {
		t.Errorf("HEAD = %s, want the other PC's %s", got, want)
	}
}

func TestProjectWakeFileLaterWithNothingOpen(t *testing.T) {
	d, _ := trackingDaemon(t)
	wakeSettings(t, d, `{"name":"p","file_later":true}`)
	at := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	wakePutRun(t, d, runrec.Record{ID: "r-none", Project: "p", Item: "S1", State: runrec.StateCommitted, Findings: []runrec.Finding{
		{Kind: runrec.FindingOwner, Title: "Ask the owner", Text: "Ask the owner"},
		{Kind: runrec.FindingLater, Title: "Already", Text: "Already", Filed: "SOLD"},
	}}, at)
	before := len(wakeSlicerVerbs("add"))
	out, err := wakeCall(d, `{"project":"p"}`)
	if err != nil {
		t.Fatal(err)
	}
	file := wakeStep(t, out, "file")
	if file["state"] != "nothing_to_file" || file["ids"] != nil {
		t.Fatalf("file %v", file)
	}
	if verbs := wakeSlicerVerbs("add"); len(verbs) != before {
		t.Fatalf("slicer add calls %v", verbs)
	}
	if got := wakeFiled(t, d, "r-none"); strings.Join(got, ",") != ",SOLD" {
		t.Fatalf("filed %q", got)
	}
}

func TestProjectWakeFileLaterKeepsGoingAfterOneFailure(t *testing.T) {
	d, P := trackingDaemonWith(t,
		clitest.Route{Tool: "slicer", Args: []string{"add"}, Prefix: true, Seq: []clitest.Reply{
			{Exit: 1, Stderr: "add broke"},
			{Stdout: `{"id":"S910","existing":false}`},
		}},
		clitest.Route{Tool: "slicer", Args: []string{"promote"}, Prefix: true, Stdout: `{}`},
	)
	wakeSettings(t, d, `{"name":"p","file_later":true,"wake_commit":true,"push":true}`)
	bare := filepath.Join(t.TempDir(), "origin.git")
	if err := os.MkdirAll(bare, 0o755); err != nil {
		t.Fatal(err)
	}
	trackingGit(t, bare, "init", "-q", "--bare", "-b", "main")
	trackingGit(t, P, "remote", "add", "origin", bare)
	trackingGit(t, P, "push", "-u", "origin", "HEAD")
	wakePutRun(t, d, runrec.Record{ID: "r1", Project: "p", Item: "S1", State: runrec.StateCommitted, Findings: []runrec.Finding{
		wakeLaterFinding("First"),
		wakeLaterFinding("Second"),
	}}, time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC))
	trackingWrite(t, filepath.Join(P, ".slicer", "slices", "S1.json"), "{}\n")
	out, err := wakeCall(d, `{"project":"p"}`)
	if err != nil {
		t.Fatalf("error %v, want a result", err)
	}
	file := wakeStep(t, out, "file")
	msg, _ := file["error"].(string)
	if file["state"] != "error" || strings.Join(wakeIDs(file), ",") != "S910" || !strings.Contains(msg, "run r1 finding 1: ") || !strings.Contains(msg, "add broke") {
		t.Fatalf("file %v", file)
	}
	if wakeStep(t, out, "tracking")["state"] != "committed" || wakeStep(t, out, "push")["state"] != "ok" {
		t.Fatalf("result %v", out)
	}
	if got := wakeFiled(t, d, "r1"); strings.Join(got, ",") != ",S910" {
		t.Fatalf("filed %q", got)
	}
	if trackingGit(t, bare, "rev-parse", "main") != trackingGit(t, P, "rev-parse", "HEAD") {
		t.Fatal("the bare repository main does not equal the project's HEAD")
	}
}

func TestProjectWakeFileLaterJoinsFailures(t *testing.T) {
	d, _ := trackingDaemonWith(t,
		clitest.Route{Tool: "slicer", Args: []string{"add"}, Prefix: true, Stderr: "add broke", Exit: 1},
	)
	wakeSettings(t, d, `{"name":"p","file_later":true}`)
	wakePutRun(t, d, runrec.Record{ID: "r1", Project: "p", Item: "S1", State: runrec.StateCommitted, Findings: []runrec.Finding{
		wakeLaterFinding("First"),
		wakeLaterFinding("Second"),
	}}, time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC))
	out, err := wakeCall(d, `{"project":"p"}`)
	if err != nil {
		t.Fatal(err)
	}
	file := wakeStep(t, out, "file")
	msg, _ := file["error"].(string)
	if file["state"] != "error" || file["ids"] != nil || !strings.Contains(msg, "run r1 finding 1: ") || !strings.Contains(msg, "; run r1 finding 2: ") || !strings.Contains(msg, "add broke") {
		t.Fatalf("file %v", file)
	}
	if wakeStep(t, out, "tracking")["state"] != "off" || wakeStep(t, out, "push")["state"] != "off" {
		t.Fatalf("result %v", out)
	}
	if got := wakeFiled(t, d, "r1"); strings.Join(got, ",") != "," {
		t.Fatalf("filed %q", got)
	}
}

func TestProjectWakeFileLaterRefusesACheckoutOffTheBaseBranch(t *testing.T) {
	d, P := trackingDaemon(t)
	wakeSettings(t, d, `{"name":"p","file_later":true}`)
	wakePutRun(t, d, runrec.Record{ID: "r-off", Project: "p", Item: "S1", State: runrec.StateCommitted, Findings: []runrec.Finding{wakeLaterFinding("Leave it")}}, time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC))
	trackingGit(t, P, "checkout", "-q", "-b", "dev")
	before := len(wakeSlicerVerbs("add"))
	out, err := wakeCall(d, `{"project":"p"}`)
	if err != nil {
		t.Fatal(err)
	}
	file := wakeStep(t, out, "file")
	msg, _ := file["error"].(string)
	if file["state"] != "error" || !strings.Contains(msg, "not the base branch main") {
		t.Fatalf("file %v", file)
	}
	if wakeStep(t, out, "push")["state"] != "off" || wakeStep(t, out, "tracking")["state"] != "off" {
		t.Fatalf("result %v", out)
	}
	if verbs := wakeSlicerVerbs("add"); len(verbs) != before {
		t.Fatalf("slicer add calls %v", verbs)
	}
	if got := wakeFiled(t, d, "r-off"); strings.Join(got, ",") != "" {
		t.Fatalf("filed %q", got)
	}
}

func TestProjectWakeFilesBeforeTheTrackingCommit(t *testing.T) {
	d, P := trackingDaemonWith(t,
		clitest.Route{Tool: "slicer", Args: []string{"add"}, Prefix: true, Stdout: `{"id":"S920","existing":false}`},
		clitest.Route{Tool: "slicer", Args: []string{"promote"}, Prefix: true, Stdout: `{}`},
	)
	wakeSettings(t, d, `{"name":"p","file_later":true,"wake_commit":true}`)
	wakePutRun(t, d, runrec.Record{ID: "r1", Project: "p", Item: "S1", State: runrec.StateCommitted, Findings: []runrec.Finding{wakeLaterFinding("Alpha")}}, time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC))
	trackingWrite(t, filepath.Join(P, ".slicer", "slices", "S1.json"), "{}\n")
	out, err := wakeCall(d, `{"project":"p"}`)
	if err != nil {
		t.Fatal(err)
	}
	if wakeStep(t, out, "tracking")["state"] != "committed" || strings.Join(wakeIDs(wakeStep(t, out, "file")), ",") != "S920" {
		t.Fatalf("result %v", out)
	}
	if verbs := strings.Join(wakeSlicerVerbs("add", "promote", "render"), ","); verbs != "add,promote,render" {
		t.Fatalf("slicer calls %s", verbs)
	}
	if got := wakeFiled(t, d, "r1"); strings.Join(got, ",") != "S920" {
		t.Fatalf("filed %q", got)
	}
}

func TestProjectWakeFileLaterKeepsTheListingError(t *testing.T) {
	d, _ := trackingDaemonWith(t,
		clitest.Route{Tool: "slicer", Args: []string{"add"}, Prefix: true, Stdout: `{"id":"S930","existing":false}`},
		clitest.Route{Tool: "slicer", Args: []string{"promote"}, Prefix: true, Stdout: `{}`},
	)
	wakeSettings(t, d, `{"name":"p","file_later":true}`)
	at := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	wakePutRun(t, d, runrec.Record{ID: "r-ok", Project: "p", Item: "S1", State: runrec.StateCommitted, Findings: []runrec.Finding{wakeLaterFinding("Alpha")}}, at)
	wakePutRun(t, d, runrec.Record{ID: "r-bad", Project: "p", Item: "S2", State: runrec.StateCommitted, Findings: []runrec.Finding{wakeLaterFinding("Hidden")}}, at.Add(time.Second))
	path := filepath.Join(d.runs.deps.Store.RunDir("r-bad"), "run.json")
	if err := os.WriteFile(path, []byte("{"), 0o644); err != nil {
		t.Fatal(err)
	}
	_, listErr := d.runs.deps.Store.List()
	if listErr == nil {
		t.Fatal("the broken run record listed without an error")
	}
	out, err := wakeCall(d, `{"project":"p"}`)
	if err != nil {
		t.Fatal(err)
	}
	file := wakeStep(t, out, "file")
	msg, _ := file["error"].(string)
	if file["state"] != "error" || strings.Join(wakeIDs(file), ",") != "S930" || !strings.Contains(msg, listErr.Error()) {
		t.Fatalf("file %v", file)
	}
	if got := wakeFiled(t, d, "r-ok"); strings.Join(got, ",") != "S930" {
		t.Fatalf("filed %q", got)
	}
}

// wakeRefileRoutes answer the reads of a refile. The base has no S9; the local
// main's S9 (key local-key) and origin's S9 (key origin-key) clash, so the local
// one is filed again, as S10.
func wakeRefileRoutes() []clitest.Route {
	return []clitest.Route{
		{Tool: "slicer", Args: []string{"list", "--all", "--json", "--lean", "--root", clitest.AnyArg}, Seq: []clitest.Reply{
			{Stdout: `[]`},
			{Stdout: `[{"id":"S9","title":"Local item","status":"open","fields":{"key":"local-key"}}]`},
			{Stdout: `[{"id":"S9","title":"Origin item","status":"open","fields":{"key":"origin-key"}}]`},
		}},
		{Tool: "slicer", Args: []string{"show"}, Prefix: true, Stdout: `{"id":"S9","title":"Local item","status":"open","fields":{"key":"local-key"}}`},
		{Tool: "slicer", Args: []string{"goals"}, Prefix: true, Stdout: `{}`},
		{Tool: "slicer", Args: []string{"add"}, Prefix: true, Stdout: `{"id":"S10","existing":false}`},
		{Tool: "slicer", Args: []string{"note"}, Prefix: true, Stdout: `{}`},
		{Tool: "adj", Args: []string{"list"}, Prefix: true, Stdout: `{"records":[]}`},
	}
}

// wakeRemote makes a bare origin for project, pushes its main there and sets the
// upstream, so the main is level with origin. It returns the origin's path.
func wakeRemote(t *testing.T, project string) string {
	t.Helper()
	bare := filepath.Join(t.TempDir(), "origin.git")
	trackingGit(t, t.TempDir(), "init", "-q", "--bare", "-b", "main", bare)
	trackingGit(t, project, "remote", "add", "origin", bare)
	trackingGit(t, project, "push", "-q", "-u", "origin", "HEAD")
	return bare
}

// wakeRefileClash gives project a main whose S9 clashes with origin's S9, and
// fetches, so @{u} holds origin's commit.
func wakeRefileClash(t *testing.T, project string) string {
	t.Helper()
	bare := wakeRemote(t, project)
	other := t.TempDir()
	trackingGit(t, other, "clone", "-q", bare, "clone")
	clone := filepath.Join(other, "clone")
	trackingGit(t, clone, "config", "user.name", "Test")
	trackingGit(t, clone, "config", "user.email", "test@example.invalid")
	trackingWrite(t, filepath.Join(clone, ".slicer", "slices", "S9.json"), "{\"origin\":true}\n")
	trackingGit(t, clone, "add", "-A")
	trackingGit(t, clone, "commit", "-q", "-m", "origin S9")
	trackingGit(t, clone, "push", "-q")
	trackingWrite(t, filepath.Join(project, ".slicer", "slices", "S9.json"), "{\"local\":true}\n")
	trackingGit(t, project, "add", "-A")
	trackingGit(t, project, "commit", "-q", "-m", "local S9")
	trackingGit(t, project, "fetch", "-q")
	return bare
}

func TestProjectWakeRefileSwitch(t *testing.T) {
	t.Run("off reports the clash and changes nothing", func(t *testing.T) {
		d, P := trackingDaemonWith(t, wakeRefileRoutes()...)
		wakeRefileClash(t, P)
		wakeSettings(t, d, `{"name":"p","wake_commit":true}`)
		before := trackingGit(t, P, "rev-parse", "HEAD")
		out, err := wakeCall(d, `{"project":"p"}`)
		if err != nil {
			t.Fatal(err)
		}
		refile := wakeStep(t, out, "refile")
		if refile["state"] != "clash" || !strings.Contains(fmt.Sprint(refile["warning"]), "ork refile p") {
			t.Fatalf("refile %v", refile)
		}
		if after := trackingGit(t, P, "rev-parse", "HEAD"); after != before {
			t.Fatalf("HEAD moved to %s", after)
		}
		if branches := trackingGit(t, P, "branch", "--list", "ork-refile-backup-*"); branches != "" {
			t.Fatalf("backup branch %q", branches)
		}
	})
	t.Run("on re-files after the tracking commit and before the push", func(t *testing.T) {
		d, P := trackingDaemonWith(t, wakeRefileRoutes()...)
		bare := wakeRefileClash(t, P)
		trackingWrite(t, filepath.Join(P, ".slicer", "slices", "S5.json"), "{}\n")
		wakeSettings(t, d, `{"name":"p","wake_commit":true,"push":true,"wake_refile":true}`)
		out, err := wakeCall(d, `{"project":"p"}`)
		if err != nil {
			t.Fatal(err)
		}
		if tracking := wakeStep(t, out, "tracking"); tracking["state"] != "committed" {
			t.Fatalf("tracking %v", tracking)
		}
		if refile := wakeStep(t, out, "refile"); refile["state"] != "refiled" {
			t.Fatalf("refile %v", refile)
		}
		if push := wakeStep(t, out, "push"); push["state"] != "ok" {
			t.Fatalf("push %v", push)
		}
		if got, want := trackingGit(t, bare, "rev-parse", "main"), trackingGit(t, P, "rev-parse", "HEAD"); got != want {
			t.Errorf("origin's main is %s, want the refile commit %s", got, want)
		}
		if branches := trackingGit(t, P, "branch", "--list", "ork-refile-backup-*"); branches == "" {
			t.Fatal("no backup branch holds the old main")
		}
	})
	t.Run("on with no clash, an uncommitted tracking file does not stop the push", func(t *testing.T) {
		d, P := trackingDaemonWith(t, wakeRefileRoutes()...)
		bare := wakeRemote(t, P)
		trackingWrite(t, filepath.Join(P, ".slicer", "slices", "S7.json"), "{}\n")
		trackingGit(t, P, "add", "-A")
		trackingGit(t, P, "commit", "-q", "-m", "local S7")
		trackingWrite(t, filepath.Join(P, ".slicer", "slices", "S5.json"), "{}\n")
		wakeSettings(t, d, `{"name":"p","push":true,"wake_refile":true}`)
		out, err := wakeCall(d, `{"project":"p"}`)
		if err != nil {
			t.Fatal(err)
		}
		if refile := wakeStep(t, out, "refile"); refile["state"] != "off" {
			t.Fatalf("refile %v, want off: there is no clash to re-file", refile)
		}
		if push := wakeStep(t, out, "push"); push["state"] != "ok" {
			t.Fatalf("push %v", push)
		}
		if got, want := trackingGit(t, bare, "rev-parse", "main"), trackingGit(t, P, "rev-parse", "HEAD"); got != want {
			t.Errorf("origin's main is %s, want %s", got, want)
		}
	})
	t.Run("off with no adj store still reports the clash", func(t *testing.T) {
		d, P := trackingDaemonWith(t, wakeRefileRoutes()...)
		trackingGit(t, P, "rm", "-q", ".adjudicate.json")
		trackingGit(t, P, "commit", "-q", "-m", "drop the adj store")
		wakeRefileClash(t, P)
		wakeSettings(t, d, `{"name":"p","wake_commit":true}`)
		out, err := wakeCall(d, `{"project":"p"}`)
		if err != nil {
			t.Fatal(err)
		}
		if refile := wakeStep(t, out, "refile"); refile["state"] != "clash" || refile["error"] != nil {
			t.Fatalf("refile %v, want a clash and no error", refile)
		}
	})
}

// TestWakeErrorsNamesTheRefileError: a refile error alone is the wake's error,
// so autopilot reports it (S1821).
func TestWakeErrorsNamesTheRefileError(t *testing.T) {
	res := &WakeResult{Refile: WakeStep{State: "error", Error: "refile broke"}}
	if got := wakeErrors(res); got != "refile broke" {
		t.Errorf("wakeErrors = %q, want the refile error", got)
	}
}
