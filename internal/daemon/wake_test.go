// SPDX-License-Identifier: GPL-3.0-or-later

package daemon

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/squalor-xyz/ork/internal/clitest"
	"github.com/squalor-xyz/ork/internal/ipc"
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

func TestProjectWakePushFailureIsAResult(t *testing.T) {
	d, _ := trackingDaemon(t)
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
