// SPDX-License-Identifier: GPL-3.0-or-later

package daemon

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/squalor-xyz/ork/internal/clitest"
	"github.com/squalor-xyz/ork/internal/engine"
	"github.com/squalor-xyz/ork/internal/ipc"
	"github.com/squalor-xyz/ork/internal/registry"
	"github.com/squalor-xyz/ork/internal/runrec"
)

// autoEdit loads the daemon's registry, changes it and saves it.
func autoEdit(t *testing.T, d *Daemon, edit func(*registry.File)) {
	t.Helper()
	f, err := registry.Load(d.registryPath())
	if err != nil {
		t.Fatal(err)
	}
	edit(f)
	if err := registry.Save(d.registryPath(), f); err != nil {
		t.Fatal(err)
	}
}

// autoStored returns the keys projects.json holds for the named project.
func autoStored(t *testing.T, d *Daemon, name string) map[string]any {
	t.Helper()
	data, err := os.ReadFile(d.registryPath())
	if err != nil {
		t.Fatal(err)
	}
	var f struct{ Projects []map[string]any }
	if err := json.Unmarshal(data, &f); err != nil {
		t.Fatal(err)
	}
	for _, p := range f.Projects {
		if p["name"] == name {
			return p
		}
	}
	t.Fatalf("projects.json has no project %q:\n%s", name, data)
	return nil
}

// autoReport reads auto.status.
func autoReport(t *testing.T, d *Daemon) AutoStatusResult {
	t.Helper()
	var out AutoStatusResult
	if err := json.Unmarshal(request(t, d, MethodAutoStatus, `{}`), &out); err != nil {
		t.Fatal(err)
	}
	return out
}

// autoPushRepo makes dir, a git repository on main, push to a new bare origin
// and returns the origin.
func autoPushRepo(t *testing.T, dir string) string {
	t.Helper()
	origin := t.TempDir()
	trackingGit(t, origin, "init", "-q", "--bare", "-b", "main")
	trackingGit(t, dir, "remote", "add", "origin", origin)
	trackingGit(t, dir, "push", "-q", "-u", "origin", "HEAD")
	return origin
}

// autoSecondRepo makes a repository like the one trackingDaemon makes.
func autoSecondRepo(t *testing.T, dir string) {
	t.Helper()
	trackingWrite(t, filepath.Join(dir, ".adjudicate.json"), "{\"store\":\"decisions\"}\n")
	trackingWrite(t, filepath.Join(dir, ".slicer", "index.json"), "{}\n")
	trackingGit(t, dir, "init", "-q", "-b", "main")
	trackingGit(t, dir, "add", "-A")
	trackingGit(t, dir, "commit", "-q", "-m", "init")
}

// autoQuietRefill answers the slicer reads of the refill step (S1617) with an
// empty plan, so a pass test that is not about the refill sees it start nothing.
func autoQuietRefill() []clitest.Route {
	return []clitest.Route{
		{Tool: "slicer", Args: []string{"plan-parallel"}, Prefix: true, Stdout: `{"width":4,"waves":[]}`},
		{Tool: "slicer", Args: []string{"list", "--json", "--lean"}, Prefix: true, Stdout: `[]`},
	}
}

func TestAutoSetStoresTheSwitch(t *testing.T) {
	d, store, _ := runDaemon(t, nil)
	// An unfinished run does not block the switch.
	if _, err := store.Create(runrec.Record{ID: "a-run", Project: "p", State: runrec.StatePaused}); err != nil {
		t.Fatal(err)
	}

	request(t, d, MethodAutoSet, `{"project":"p","on":true}`)
	if got := autoStored(t, d, "p")["auto"]; got != true {
		t.Errorf("after on, auto = %v, want true", got)
	}
	d.runs.mu.Lock()
	last := d.runs.lastRegistry
	d.runs.mu.Unlock()
	if last == nil || !last.Projects[0].Auto {
		t.Errorf("the run manager's last registry has no switch: %+v", last)
	}

	request(t, d, MethodAutoSet, `{"project":"p","on":false}`)
	if got, ok := autoStored(t, d, "p")["auto"]; ok {
		t.Errorf("after off, auto = %v, want no key", got)
	}

	before, err := os.ReadFile(d.registryPath())
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct{ params, code string }{
		{`{"project":"nope","on":true}`, CodeNotFound},
		{`{"project":"","on":true}`, CodeBadParams},
		{`{"on":true}`, CodeBadParams},
	} {
		_, err := d.handle(context.Background(), MethodAutoSet, json.RawMessage(c.params))
		if err == nil || ipc.ErrorOf(err).Code != c.code {
			t.Errorf("%s: err = %v, want code %s", c.params, err, c.code)
		}
	}
	after, err := os.ReadFile(d.registryPath())
	if err != nil {
		t.Fatal(err)
	}
	if string(after) != string(before) {
		t.Errorf("a refused call changed projects.json:\n%s", after)
	}
}

func TestAutoStatusListsEveryProject(t *testing.T) {
	d, _, _ := runDaemon(t, nil)
	// "a" comes after "p" in the registry and must stay after it.
	autoEdit(t, d, func(f *registry.File) {
		f.Projects = append(f.Projects, registry.Project{Name: "a", Path: "/p/a", Auto: true})
	})
	got := string(request(t, d, MethodAutoStatus, `{}`))
	const want = `{"every_minutes":10,"projects":[{"name":"p","on":false},{"name":"a","on":true}]}`
	if got != want {
		t.Errorf("auto.status = %s\nwant %s", got, want)
	}
}

func TestAutoPassRunsWakeForAutoProjectsOnly(t *testing.T) {
	bPath := filepath.Join(t.TempDir(), "b")
	d, aPath := trackingDaemonWith(t, append(autoQuietRefill(), clitest.Route{Tool: "slicer", Args: []string{"render", "--json", "--root", bPath}, Stdout: `{}`})...)
	d.cfg.Clock = &fakeClock{}
	autoSecondRepo(t, bPath)
	aOrigin, bOrigin := autoPushRepo(t, aPath), autoPushRepo(t, bPath)
	// a and b differ only in the switch.
	autoEdit(t, d, func(f *registry.File) {
		a := f.Projects[0]
		a.Name, a.Auto, a.WakeCommit, a.Push = "a", true, true, true
		b := a
		b.Name, b.Path, b.Auto = "b", bPath, false
		f.Projects = []registry.Project{a, b}
	})
	trackingWrite(t, filepath.Join(aPath, ".slicer", "slices", "S9.json"), "{}\n")
	trackingWrite(t, filepath.Join(bPath, ".slicer", "slices", "S9.json"), "{}\n")
	aInit, bInit := trackingGit(t, aPath, "rev-parse", "HEAD"), trackingGit(t, bPath, "rev-parse", "HEAD")
	snapshots := func() (n int) {
		for _, c := range lastFake.CallsTo("slicer") {
			if c.Args[0] == "plan-parallel" && slices.Contains(c.Args, aPath) {
				n++
			}
		}
		return n
	}
	before := snapshots()

	d.autoPass(context.Background())

	aHead := trackingGit(t, aPath, "rev-parse", "HEAD")
	if aHead == aInit {
		t.Error("a has no tracking commit")
	}
	if got := trackingGit(t, aOrigin, "rev-parse", "main"); got != aHead {
		t.Errorf("a's origin = %s, want the tracking commit %s", got, aHead)
	}
	if got := trackingGit(t, bPath, "rev-parse", "HEAD"); got != bInit {
		t.Errorf("b was committed: HEAD = %s", got)
	}
	if got := trackingGit(t, bOrigin, "rev-parse", "main"); got != bInit {
		t.Errorf("b was pushed: origin = %s", got)
	}
	// The refill ran for a with no slice to start: both pools are still free (S1984).
	free := &AutoFree{Cloud: defaultGlobalCap, Local: engine.DefaultLocalSlotCap}
	want := []AutoProject{
		{Name: "a", On: true, LastPass: "2026-10-19T12:00:00Z", Tracking: "committed", Push: "ok", Free: free},
		{Name: "b"},
	}
	report := autoReport(t, d)
	if !reflect.DeepEqual(report.Projects, want) || report.Error != "" {
		t.Errorf("status = %+v\nwant projects %+v and no error", report, want)
	}
	// One plan-parallel read is the handoff snapshot, one is the refill of a and
	// one is the spec-ahead step (S1619).
	if got := snapshots() - before; got != 3 {
		t.Errorf("the pass read %d plans of a, want 3: one handoff snapshot, one refill and one spec-ahead", got)
	}
	if got := readHandoff(t, d).SavedBy; got != "daemon" {
		t.Errorf("handoff saved by %q, want daemon", got)
	}
}

// autoNowRig is two projects like the ones of TestAutoPassRunsWakeForAutoProjectsOnly:
// a with auto on and b with auto off, each with a tracking file to commit and an
// origin to push to. It returns the daemon and the two paths.
func autoNowRig(t *testing.T) (d *Daemon, aPath, bPath string) {
	t.Helper()
	bPath = filepath.Join(t.TempDir(), "b")
	d, aPath = trackingDaemonWith(t, append(autoQuietRefill(), clitest.Route{Tool: "slicer", Args: []string{"render", "--json", "--root", bPath}, Stdout: `{}`})...)
	d.cfg.Clock = &fakeClock{}
	autoSecondRepo(t, bPath)
	autoPushRepo(t, aPath)
	autoPushRepo(t, bPath)
	autoEdit(t, d, func(f *registry.File) {
		a := f.Projects[0]
		a.Name, a.Auto, a.WakeCommit, a.Push = "a", true, true, true
		b := a
		b.Name, b.Path, b.Auto = "b", bPath, false
		f.Projects = []registry.Project{a, b}
	})
	trackingWrite(t, filepath.Join(aPath, ".slicer", "slices", "S9.json"), "{}\n")
	trackingWrite(t, filepath.Join(bPath, ".slicer", "slices", "S9.json"), "{}\n")
	return d, aPath, bPath
}

// autoPlanReads counts the plan-parallel reads of the project at path.
func autoPlanReads(path string) (n int) {
	for _, c := range lastFake.CallsTo("slicer") {
		if c.Args[0] == "plan-parallel" && slices.Contains(c.Args, path) {
			n++
		}
	}
	return n
}

// S1646 (adj 1111): auto.pass with a project runs that project alone, whatever
// its switch, and leaves the switch as it was.
func TestAutoPassNowRunsNamedProjectEvenWhenOff(t *testing.T) {
	d, aPath, bPath := autoNowRig(t)
	aInit := trackingGit(t, aPath, "rev-parse", "HEAD")
	bInit := trackingGit(t, bPath, "rev-parse", "HEAD")

	var got AutoStatusResult
	if err := json.Unmarshal(request(t, d, MethodAutoPass, `{"project":"b"}`), &got); err != nil {
		t.Fatal(err)
	}

	if trackingGit(t, aPath, "rev-parse", "HEAD") != aInit {
		t.Error("a was committed by a pass for b")
	}
	if trackingGit(t, bPath, "rev-parse", "HEAD") == bInit {
		t.Error("b has no tracking commit")
	}
	want := []AutoProject{
		{Name: "a", On: true},
		{Name: "b", LastPass: "2026-10-19T12:00:00Z", Tracking: "committed", Push: "ok", Free: &AutoFree{Cloud: defaultGlobalCap, Local: engine.DefaultLocalSlotCap}},
	}
	if !reflect.DeepEqual(got.Projects, want) || got.Error != "" {
		t.Errorf("auto.pass = %+v\nwant projects %+v and no error", got, want)
	}
	if !reflect.DeepEqual(autoReport(t, d).Projects, want) {
		t.Errorf("auto.status = %+v, want the reply's projects", autoReport(t, d).Projects)
	}
	if got := autoStored(t, d, "b")["auto"]; got != nil {
		t.Errorf("b's switch = %v, want it left off", got)
	}
	// The handoff snapshot reads a once, and b's refill and spec-ahead read b too.
	if n := autoPlanReads(aPath); n != 1 {
		t.Errorf("the pass read %d plans of a, want 1 (the handoff snapshot)", n)
	}
	if n := autoPlanReads(bPath); n != 3 {
		t.Errorf("the pass read %d plans of b, want 3: handoff snapshot, refill and spec-ahead", n)
	}
	if got := readHandoff(t, d).SavedBy; got != "daemon" {
		t.Errorf("handoff saved by %q, want daemon", got)
	}
}

// S1646: with no project named, auto.pass runs the projects with auto on, as the
// timed pass does.
func TestAutoPassNowWithNoProjectRunsAutoOnProjects(t *testing.T) {
	d, aPath, bPath := autoNowRig(t)
	bInit := trackingGit(t, bPath, "rev-parse", "HEAD")

	var got AutoStatusResult
	if err := json.Unmarshal(request(t, d, MethodAutoPass, `{}`), &got); err != nil {
		t.Fatal(err)
	}

	want := []AutoProject{
		{Name: "a", On: true, LastPass: "2026-10-19T12:00:00Z", Tracking: "committed", Push: "ok", Free: &AutoFree{Cloud: defaultGlobalCap, Local: engine.DefaultLocalSlotCap}},
		{Name: "b"},
	}
	if !reflect.DeepEqual(got.Projects, want) {
		t.Errorf("auto.pass = %+v\nwant projects %+v", got.Projects, want)
	}
	if trackingGit(t, bPath, "rev-parse", "HEAD") != bInit {
		t.Error("b was committed")
	}
	if n := autoPlanReads(aPath); n != 3 {
		t.Errorf("the pass read %d plans of a, want 3", n)
	}
	if got := readHandoff(t, d).SavedBy; got != "daemon" {
		t.Errorf("handoff saved by %q, want daemon", got)
	}
}

// S1646: with no project on and none named, auto.pass is refused and runs nothing.
func TestAutoPassNowRefusesWhenNothingIsOn(t *testing.T) {
	d, aPath, _ := autoNowRig(t)
	autoEdit(t, d, func(f *registry.File) { f.Projects[0].Auto = false })
	aInit := trackingGit(t, aPath, "rev-parse", "HEAD")

	_, err := d.handle(context.Background(), MethodAutoPass, json.RawMessage(`{}`))

	if e := ipc.ErrorOf(err); err == nil || e.Code != CodeBadParams || !strings.Contains(e.Message, "no project has auto on; name a PROJECT") {
		t.Errorf("err = %v, want bad params: no project has auto on; name a PROJECT", err)
	}
	if trackingGit(t, aPath, "rev-parse", "HEAD") != aInit || autoPlanReads(aPath) != 0 {
		t.Error("a wake ran")
	}
	if _, err := os.Stat(filepath.Join(d.cfg.Paths.Dir, "handoff")); !os.IsNotExist(err) {
		t.Errorf("a refused pass wrote the handoff: %v", err)
	}
}

// S1646: an unregistered project is not found, as auto.set gives.
func TestAutoPassNowUnknownProject(t *testing.T) {
	d, aPath, _ := autoNowRig(t)

	_, err := d.handle(context.Background(), MethodAutoPass, json.RawMessage(`{"project":"nope"}`))

	if err == nil || ipc.ErrorOf(err).Code != CodeNotFound {
		t.Errorf("err = %v, want code %s", err, CodeNotFound)
	}
	if autoPlanReads(aPath) != 0 {
		t.Error("a wake ran")
	}
}

// S1646: a pass asked for while the loop's pass is running waits for it and then
// runs; the two never run at once. The hook of each project's push marks it busy
// (mkdir fails when the other holds it), and the first holds until released.
func TestAutoPassNowDoesNotOverlapTheLoop(t *testing.T) {
	d, aPath, bPath := autoNowRig(t)
	clock := &fakeClock{}
	d.cfg.Clock = clock
	scratch := t.TempDir()
	busy, overlap, release := filepath.Join(scratch, "busy"), filepath.Join(scratch, "overlap"), filepath.Join(scratch, "release")
	for name, path := range map[string]string{"a": aPath, "b": bPath} {
		trackingGit(t, path, "commit", "-q", "--allow-empty", "-m", "ahead")
		hook := filepath.Join(path, ".git", "hooks", "pre-push")
		script := "#!/bin/sh\n" +
			"mkdir '" + busy + "' || echo " + name + " >> '" + overlap + "'\n" +
			": > '" + filepath.Join(scratch, "in-"+name) + "'\n" +
			"while [ ! -f '" + release + "' ]; do sleep 0.02; done\n" +
			"rmdir '" + busy + "'\n"
		trackingWrite(t, hook, script)
		if err := os.Chmod(hook, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	exists := func(name string) bool {
		_, err := os.Stat(filepath.Join(scratch, name))
		return err == nil
	}
	ctx, cancel := context.WithCancel(context.Background())
	loopDone := make(chan struct{})
	go func() { defer close(loopDone); d.autoLoop(ctx) }()
	defer func() {
		cancel()
		<-loopDone
	}()
	waitFor(t, "pass timer armed", func() bool { return clock.Pending() == 1 })
	clock.Advance(10 * time.Minute)
	waitFor(t, "the loop's pass in a's push", func() bool { return exists("in-a") })

	type reply struct {
		res AutoStatusResult
		err error
	}
	replied := make(chan reply, 1)
	go func() {
		v, err := d.handle(context.Background(), MethodAutoPass, json.RawMessage(`{"project":"b"}`))
		res, _ := v.(AutoStatusResult)
		replied <- reply{res, err}
	}()
	settle()
	select {
	case r := <-replied:
		t.Fatalf("auto.pass answered during the loop's pass: %+v, %v", r.res, r.err)
	default:
	}
	if exists("in-b") {
		t.Fatal("b's push ran during the loop's pass")
	}

	trackingWrite(t, release, "x")
	var r reply
	select {
	case r = <-replied:
	case <-time.After(testWait):
		t.Fatal("auto.pass did not answer after the loop's pass ended")
	}
	if r.err != nil {
		t.Fatal(r.err)
	}
	if !exists("in-b") {
		t.Error("b's push never ran")
	}
	if exists("overlap") {
		t.Error("two passes ran at once")
	}
	if len(r.res.Projects) != 2 || r.res.Projects[0].LastPass == "" || r.res.Projects[1].LastPass == "" {
		t.Errorf("auto.pass = %+v, want both projects passed", r.res.Projects)
	}
}

// autoEntry is the auto.status entry of the named project.
func autoEntry(t *testing.T, d *Daemon, name string) AutoProject {
	t.Helper()
	for _, p := range autoReport(t, d).Projects {
		if p.Name == name {
			return p
		}
	}
	t.Fatalf("auto.status has no project %s", name)
	return AutoProject{}
}

// S1929 (adj 1271): while a pass runs, every project it covers with no result from
// it yet has PassStarted, the time the whole pass started, and not the time of its
// own turn. A project's PassStarted goes when its own result is stored.
func TestAutoStatusMarksPendingProjects(t *testing.T) {
	d, aPath, bPath := autoNowRig(t)
	clock := &fakeClock{}
	d.cfg.Clock = clock
	autoEdit(t, d, func(f *registry.File) { f.Projects[1].Auto = true })
	scratch := t.TempDir()
	inA, inB := filepath.Join(scratch, "in-a"), filepath.Join(scratch, "in-b")
	releaseA, releaseB := filepath.Join(scratch, "release-a"), filepath.Join(scratch, "release-b")
	pushHooks := map[string]string{
		aPath: "#!/bin/sh\n: > '" + inA + "'\nwhile [ ! -f '" + releaseA + "' ]; do sleep 0.02; done\n",
		bPath: "#!/bin/sh\n: > '" + inB + "'\nwhile [ ! -f '" + releaseB + "' ]; do sleep 0.02; done\n",
	}
	for path, script := range pushHooks {
		trackingGit(t, path, "commit", "-q", "--allow-empty", "-m", "ahead")
		hook := filepath.Join(path, ".git", "hooks", "pre-push")
		trackingWrite(t, hook, script)
		if err := os.Chmod(hook, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	exists := func(p string) bool {
		_, err := os.Stat(p)
		return err == nil
	}
	const passStart = "2026-10-19T12:00:00Z"
	done := make(chan struct{})
	go func() { defer close(done); d.autoPass(context.Background()) }()
	defer func() {
		trackingWrite(t, releaseA, "x")
		trackingWrite(t, releaseB, "x")
		<-done
	}()

	waitFor(t, "a's push held", func() bool { return exists(inA) })
	for _, name := range []string{"a", "b"} {
		if e := autoEntry(t, d, name); e.PassStarted != passStart || e.LastPass != "" {
			t.Errorf("%s while a is held = %+v, want PassStarted %s and no LastPass", name, e, passStart)
		}
	}

	clock.Advance(time.Minute)
	trackingWrite(t, releaseA, "x")
	waitFor(t, "b's push held", func() bool { return exists(inB) })
	if e := autoEntry(t, d, "a"); e.LastPass == "" || e.PassStarted != "" {
		t.Errorf("a while b is held = %+v, want a LastPass and no PassStarted", e)
	}
	if e := autoEntry(t, d, "b"); e.PassStarted != passStart || e.LastPass != "" {
		t.Errorf("b while it is held = %+v, want the pass start %s, not its own turn", e, passStart)
	}

	trackingWrite(t, releaseB, "x")
	select {
	case <-done:
	case <-time.After(testWait):
		t.Fatal("the pass did not return after b was released")
	}
	for _, name := range []string{"a", "b"} {
		if e := autoEntry(t, d, name); e.PassStarted != "" {
			t.Errorf("%s after the pass = %+v, want no PassStarted", name, e)
		}
	}
}

// S1929 (adj 1271): a pass for one named project marks that project only, with
// a switch that is off, and the mark goes when the pass returns.
func TestAutoStatusMarksOnlyTheNamedProjectOfAPass(t *testing.T) {
	d, _, bPath := autoNowRig(t)
	scratch := t.TempDir()
	inB, release := filepath.Join(scratch, "in-b"), filepath.Join(scratch, "release")
	trackingGit(t, bPath, "commit", "-q", "--allow-empty", "-m", "ahead")
	hook := filepath.Join(bPath, ".git", "hooks", "pre-push")
	trackingWrite(t, hook, "#!/bin/sh\n: > '"+inB+"'\nwhile [ ! -f '"+release+"' ]; do sleep 0.02; done\n")
	if err := os.Chmod(hook, 0o755); err != nil {
		t.Fatal(err)
	}
	done := make(chan struct{})
	go func() { defer close(done); d.autoPassFor(context.Background(), "b") }()
	defer func() {
		trackingWrite(t, release, "x")
		<-done
	}()

	waitFor(t, "b's push held", func() bool {
		_, err := os.Stat(inB)
		return err == nil
	})
	if e := autoEntry(t, d, "b"); e.PassStarted != "2026-10-19T12:00:00Z" {
		t.Errorf("b while its pass is held = %+v, want PassStarted", e)
	}
	if e := autoEntry(t, d, "a"); e.PassStarted != "" {
		t.Errorf("a, not in the pass, = %+v, want no PassStarted", e)
	}

	trackingWrite(t, release, "x")
	select {
	case <-done:
	case <-time.After(testWait):
		t.Fatal("the pass did not return after b was released")
	}
	if e := autoEntry(t, d, "b"); e.PassStarted != "" {
		t.Errorf("b after its pass = %+v, want no PassStarted", e)
	}
}

// S1683: a client that leaves auto.pass after the loop took its request does not
// cancel the pass, which still ends with its push. ork:passes-on-base
func TestAutoPassNowClientLeavingDoesNotCancelThePass(t *testing.T) {
	d, _, bPath := autoNowRig(t)
	clock := &fakeClock{}
	d.cfg.Clock = clock
	scratch := t.TempDir()
	started, release := filepath.Join(scratch, "in-b"), filepath.Join(scratch, "release")
	trackingGit(t, bPath, "commit", "-q", "--allow-empty", "-m", "ahead")
	hook := filepath.Join(bPath, ".git", "hooks", "pre-push")
	trackingWrite(t, hook, "#!/bin/sh\n: > '"+started+"'\nwhile [ ! -f '"+release+"' ]; do sleep 0.02; done\n")
	if err := os.Chmod(hook, 0o755); err != nil {
		t.Fatal(err)
	}
	loopCtx, stopLoop := context.WithCancel(context.Background())
	loopDone := make(chan struct{})
	go func() { defer close(loopDone); d.autoLoop(loopCtx) }()
	defer func() {
		stopLoop()
		trackingWrite(t, release, "x")
		<-loopDone
	}()
	waitFor(t, "pass timer armed", func() bool { return clock.Pending() == 1 })

	ctx, leave := context.WithCancel(context.Background())
	replied := make(chan error, 1)
	go func() {
		_, err := d.handle(ctx, MethodAutoPass, json.RawMessage(`{"project":"b"}`))
		replied <- err
	}()
	waitFor(t, "b's push started", func() bool {
		_, err := os.Stat(started)
		return err == nil
	})
	leave()
	select {
	case err := <-replied:
		if err == nil {
			t.Error("auto.pass returned no error to a client that left")
		}
	case <-time.After(testWait):
		t.Fatal("auto.pass did not return after its client left")
	}

	trackingWrite(t, release, "x")
	waitFor(t, "b's pass finished", func() bool { e := autoEntry(t, d, "b"); return e.LastPass != "" && e.PassStarted == "" })
	want := AutoProject{Name: "b", LastPass: "2026-10-19T12:00:00Z", Tracking: "committed", Push: "ok", Free: &AutoFree{Cloud: defaultGlobalCap, Local: engine.DefaultLocalSlotCap}}
	if got := autoEntry(t, d, "b"); !reflect.DeepEqual(got, want) {
		t.Errorf("b after its client left = %+v\nwant %+v: the pass was cancelled", got, want)
	}
}

// S1683: a client that leaves auto.pass before the loop takes its request gets an
// error, and the request never runs. ork:passes-on-base
func TestAutoPassNowClientLeavingWhileQueued(t *testing.T) {
	d, aPath, bPath := autoNowRig(t)
	clock := &fakeClock{}
	d.cfg.Clock = clock
	scratch := t.TempDir()
	inA, inB, release := filepath.Join(scratch, "in-a"), filepath.Join(scratch, "in-b"), filepath.Join(scratch, "release")
	// a's push holds the loop's timed pass until release; b's push only marks that it ran.
	pushHooks := map[string]string{
		aPath: "#!/bin/sh\n: > '" + inA + "'\nwhile [ ! -f '" + release + "' ]; do sleep 0.02; done\n",
		bPath: "#!/bin/sh\n: > '" + inB + "'\n",
	}
	for path, script := range pushHooks {
		trackingGit(t, path, "commit", "-q", "--allow-empty", "-m", "ahead")
		hook := filepath.Join(path, ".git", "hooks", "pre-push")
		trackingWrite(t, hook, script)
		if err := os.Chmod(hook, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	exists := func(p string) bool {
		_, err := os.Stat(p)
		return err == nil
	}
	loopCtx, stopLoop := context.WithCancel(context.Background())
	loopDone := make(chan struct{})
	go func() { defer close(loopDone); d.autoLoop(loopCtx) }()
	defer func() {
		stopLoop()
		trackingWrite(t, release, "x")
		<-loopDone
	}()
	waitFor(t, "pass timer armed", func() bool { return clock.Pending() == 1 })
	clock.Advance(10 * time.Minute)
	waitFor(t, "the loop's pass in a's push", func() bool { return exists(inA) })

	// The loop is busy, so the request cannot be taken: the call returns on its
	// cancelled context while the loop's pass still holds.
	ctx, leave := context.WithCancel(context.Background())
	leave()
	replied := make(chan error, 1)
	go func() {
		_, err := d.handle(ctx, MethodAutoPass, json.RawMessage(`{"project":"b"}`))
		replied <- err
	}()
	select {
	case err := <-replied:
		if err == nil {
			t.Error("auto.pass returned no error to a client that had left")
		}
	case <-time.After(testWait):
		t.Fatal("auto.pass did not return while the loop's pass held")
	}

	trackingWrite(t, release, "x")
	waitFor(t, "a's pass finished", func() bool { e := autoEntry(t, d, "a"); return e.LastPass != "" && e.PassStarted == "" })
	settle()
	if exists(inB) {
		t.Error("b's push ran for an auto.pass whose client had left")
	}
}

// S1688 (adj 1114): an auto.pass request queued while the loop's pass runs is not
// run when the loop's context ends first; the call says the daemon is stopping.
func TestAutoPassNowWhenTheLoopStops(t *testing.T) {
	d, aPath, bPath := autoNowRig(t)
	clock := &fakeClock{}
	d.cfg.Clock = clock
	scratch := t.TempDir()
	inA, inB, release := filepath.Join(scratch, "in-a"), filepath.Join(scratch, "in-b"), filepath.Join(scratch, "release")
	pushHooks := map[string]string{
		aPath: "#!/bin/sh\n: > '" + inA + "'\nwhile [ ! -f '" + release + "' ]; do sleep 0.02; done\n",
		bPath: "#!/bin/sh\n: > '" + inB + "'\n",
	}
	for path, script := range pushHooks {
		trackingGit(t, path, "commit", "-q", "--allow-empty", "-m", "ahead")
		hook := filepath.Join(path, ".git", "hooks", "pre-push")
		trackingWrite(t, hook, script)
		if err := os.Chmod(hook, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	exists := func(p string) bool {
		_, err := os.Stat(p)
		return err == nil
	}
	loopCtx, stopLoop := context.WithCancel(context.Background())
	loopDone := make(chan struct{})
	go func() { defer close(loopDone); d.autoLoop(loopCtx) }()
	defer func() {
		stopLoop()
		trackingWrite(t, release, "x")
		<-loopDone
	}()
	waitFor(t, "pass timer armed", func() bool { return clock.Pending() == 1 })
	clock.Advance(10 * time.Minute)
	waitFor(t, "the loop's pass in a's push", func() bool { return exists(inA) })

	replied := make(chan error, 1)
	go func() {
		_, err := d.handle(context.Background(), MethodAutoPass, json.RawMessage(`{"project":"b"}`))
		replied <- err
	}()
	settle()
	stopLoop()
	trackingWrite(t, release, "x")
	select {
	case err := <-replied:
		if err == nil || !strings.Contains(err.Error(), "the daemon is stopping") {
			t.Errorf("auto.pass error = %v, want it to say the daemon is stopping", err)
		}
	case <-time.After(testWait):
		t.Fatal("auto.pass did not return after the loop stopped")
	}
	<-loopDone
	if exists(inB) {
		t.Error("b's push ran for an auto.pass taken after the loop's context ended")
	}
}

// S1619 (adj 1083): a pass drafts specs for an auto project that has fewer than
// eight ready slices and rebuilds the dashboard publish pages once. A second
// project with auto off has the same plan and gets no draft.
func TestAutoPassRunsSpecAheadAndPublish(t *testing.T) {
	// The routes match any project root, so a draft for the second project would
	// show as a second draft round.
	rig, _ := aheadRig(t, aheadPlan([]string{"R1", "R2"}, "S1"), aheadList("S1"))
	d := rig.d
	d.cfg.Clock = &fakeClock{}
	autoEdit(t, d, func(f *registry.File) {
		f.DashboardArtifact = "ork-dash"
		f.Projects[0].Auto = true
		off := f.Projects[0]
		off.Name, off.Path, off.Auto = "off", filepath.Join(t.TempDir(), "off"), false
		f.Projects = append(f.Projects, off)
	})

	d.autoPass(context.Background())

	report := autoReport(t, d)
	if len(report.Projects) != 2 || !reflect.DeepEqual(report.Projects[0].Drafted, []string{"S1"}) {
		t.Errorf("projects = %+v, want S1 drafted for the first project", report.Projects)
	} else if len(report.Projects[1].Drafted) != 0 || report.Projects[1].On {
		t.Errorf("the project with auto off = %+v, want no draft", report.Projects[1])
	}
	if len(rig.drafts) != 1 {
		t.Errorf("the draft role ran %d times, want 1 (the auto project only)", len(rig.drafts))
	}
	if want := (&AutoPublish{BuiltAt: "2026-10-19T12:00:00Z", Pages: 1}); !reflect.DeepEqual(report.Publish, want) {
		t.Errorf("publish = %+v, want %+v", report.Publish, want)
	}
	if got := len(rig.edits()); got != 4 {
		t.Errorf("the pass applied %d sections, want 4", got)
	}
	if got := len(rig.notes()); got != 1 {
		t.Errorf("the pass wrote %d notes, want 1", got)
	}
	dir := filepath.Join(d.cfg.Paths.Dir, "reports", "publish")
	for _, name := range []string{"publish.json", filepath.Join("all", "dashboard.html")} {
		if _, err := os.Stat(filepath.Join(dir, name)); err != nil {
			t.Errorf("the pass did not write %s: %v", name, err)
		}
	}
}

// S1619: a failed page build is reported on Publish.Error, not on the handoff's
// Error, and a build that works afterwards clears it and keeps the new time.
func TestAutoPassKeepsAPageBuildErrorApartFromTheHandoff(t *testing.T) {
	rig, _ := aheadRig(t, aheadPlan(ready8, "S1"), aheadList("S1"))
	d := rig.d
	d.cfg.Clock = &fakeClock{}
	autoEdit(t, d, func(f *registry.File) {
		f.DashboardArtifact = "ork-dash"
		f.Projects[0].Auto = true
	})
	// A file where the reports directory belongs stops every page write.
	blocker := filepath.Join(d.cfg.Paths.Dir, "reports")
	if err := os.MkdirAll(d.cfg.Paths.Dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(blocker, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}

	d.autoPass(context.Background())

	report := autoReport(t, d)
	if report.Publish == nil || report.Publish.Error == "" || report.Publish.BuiltAt != "" || report.Publish.Pages != 0 {
		t.Errorf("publish = %+v, want an error and no build", report.Publish)
	}
	if report.Error != "" {
		t.Errorf("the page build error reached the handoff error: %q", report.Error)
	}

	if err := os.Remove(blocker); err != nil {
		t.Fatal(err)
	}
	d.autoPass(context.Background())

	report = autoReport(t, d)
	if want := (&AutoPublish{BuiltAt: "2026-10-19T12:00:00Z", Pages: 1}); !reflect.DeepEqual(report.Publish, want) {
		t.Errorf("publish after a good build = %+v, want %+v", report.Publish, want)
	}
}

// With neither artifact slug set the pass builds no pages and reports none.
func TestAutoPassWithNoArtifactBuildsNoPages(t *testing.T) {
	rig, _ := aheadRig(t, aheadPlan(ready8, "S1"), aheadList("S1"))
	d := rig.d
	d.cfg.Clock = &fakeClock{}
	autoEdit(t, d, func(f *registry.File) { f.Projects[0].Auto = true })

	d.autoPass(context.Background())

	report := autoReport(t, d)
	if report.Publish != nil {
		t.Errorf("publish = %+v, want none", report.Publish)
	}
	if _, err := os.Stat(filepath.Join(d.cfg.Paths.Dir, "reports")); !os.IsNotExist(err) {
		t.Errorf("the pass wrote reports: %v", err)
	}
	if len(report.Projects[0].Drafted) != 0 || len(rig.drafts) != 0 {
		t.Errorf("a full buffer drafted: %+v", report.Projects[0])
	}
}

func TestAutoPassKeepsGoingAfterAProjectError(t *testing.T) {
	d, aPath := trackingDaemonWith(t, autoQuietRefill()...)
	cPath := filepath.Join(t.TempDir(), "c")
	autoSecondRepo(t, cPath)
	cOrigin := autoPushRepo(t, cPath)
	trackingGit(t, cPath, "commit", "-q", "--allow-empty", "-m", "ahead")
	// a has no remote, so its pull fails before the push.
	autoEdit(t, d, func(f *registry.File) {
		a := f.Projects[0]
		a.Name, a.Auto, a.Push = "a", true, true
		c := a
		c.Name, c.Path = "c", cPath
		f.Projects = []registry.Project{a, c}
	})
	if got := trackingGit(t, aPath, "remote"); got != "" {
		t.Fatalf("a has a remote: %q", got)
	}

	d.autoPass(context.Background())

	if got, want := trackingGit(t, cOrigin, "rev-parse", "main"), trackingGit(t, cPath, "rev-parse", "HEAD"); got != want {
		t.Errorf("c's origin = %s, want %s", got, want)
	}
	report := autoReport(t, d)
	if len(report.Projects) != 2 {
		t.Fatalf("status = %+v", report)
	}
	a, c := report.Projects[0], report.Projects[1]
	if a.LastPass == "" || a.Tracking != "off" || a.Push != "error" || !strings.HasPrefix(a.Error, "git pull: exit ") {
		t.Errorf("a = %+v, want a pull error", a)
	}
	if c.LastPass == "" || c.Push != "ok" || c.Error != "" {
		t.Errorf("c = %+v, want a push", c)
	}
}

// Implement step 3: a wake call that fails outright is recorded as its error
// text, and the pass goes on to the next project. The first project's pre-push
// hook breaks the registry, so every later wake call fails.
func TestAutoPassRecordsAFailedWakeCall(t *testing.T) {
	d, aPath := trackingDaemonWith(t, autoQuietRefill()...)
	autoPushRepo(t, aPath)
	trackingGit(t, aPath, "commit", "-q", "--allow-empty", "-m", "ahead")
	autoEdit(t, d, func(f *registry.File) {
		a := f.Projects[0]
		a.Auto, a.Push = true, true
		q := a
		q.Name = "q"
		r := a
		r.Name = "r"
		f.Projects = []registry.Project{a, q, r}
	})
	good, err := os.ReadFile(d.registryPath())
	if err != nil {
		t.Fatal(err)
	}
	hook := filepath.Join(aPath, ".git", "hooks", "pre-push")
	trackingWrite(t, hook, "#!/bin/sh\nprintf broken > '"+d.registryPath()+"'\n")
	if err := os.Chmod(hook, 0o755); err != nil {
		t.Fatal(err)
	}

	d.autoPass(context.Background())

	if err := os.WriteFile(d.registryPath(), good, 0o600); err != nil {
		t.Fatal(err)
	}
	report := autoReport(t, d)
	if len(report.Projects) != 3 {
		t.Fatalf("status = %+v", report)
	}
	// p's wake went through, and its refill ran after the hook broke the registry.
	if p := report.Projects[0]; p.Push != "ok" || !strings.Contains(p.Error, "projects.json") {
		t.Errorf("p = %+v, want a push and the refill's registry error", p)
	}
	for _, got := range report.Projects[1:] {
		if got.LastPass == "" || got.Tracking != "" || got.Push != "" || !strings.Contains(got.Error, "projects.json") {
			t.Errorf("%s = %+v, want the wake call's error and no step states", got.Name, got)
		}
	}
}

// Implement step 3: the kept pass time is sent in UTC, and an error that two
// steps share is named once.
func TestAutoStatusReportsAKeptPass(t *testing.T) {
	d, _, _ := runDaemon(t, nil)
	d.auto.last = map[string]autoLast{"p": {
		at: time.Date(2026, 12, 8, 9, 5, 0, 0, time.FixedZone("east", -5*3600)),
		res: &WakeResult{
			Tracking: WakeStep{State: "error", Error: "dirty"},
			Push:     WakeStep{State: "skipped", Error: "dirty"},
			File:     WakeStep{State: "error", Error: "adj failed"},
		},
	}}
	want := []AutoProject{{Name: "p", LastPass: "2026-12-08T14:05:00Z", Tracking: "error", Push: "skipped", Error: "dirty; adj failed"}}
	if got := autoReport(t, d); !reflect.DeepEqual(got.Projects, want) {
		t.Errorf("projects = %+v\nwant %+v", got.Projects, want)
	}
}

// Implement step 3: with no project on, a pass saves no handoff snapshot.
func TestAutoPassWithNoProjectOnSavesNoHandoff(t *testing.T) {
	d, _, _ := runDaemon(t, nil)
	d.autoPass(context.Background())
	if _, err := os.Stat(filepath.Join(d.cfg.Paths.Dir, "handoff")); !os.IsNotExist(err) {
		t.Errorf("a pass with no project on wrote the handoff: %v", err)
	}
}

// Implement step 3: the handoff error is kept until a pass saves the snapshot.
func TestAutoPassKeepsTheHandoffError(t *testing.T) {
	root := t.TempDir()
	// The owner-question step lists the items of an auto-on project (S1985).
	routes := append(handoffRoutes(root), clitest.Route{Tool: "slicer", Args: []string{"list", "--json", "--lean", "--root", filepath.Join(root, "p")}, Stdout: "[]"})
	d, _, _ := runDaemonIn(t, root, nil, routes...)
	autoEdit(t, d, func(f *registry.File) { f.Projects[0].Auto = true })
	// A file where the handoff directory belongs makes the save fail.
	blocker := filepath.Join(d.cfg.Paths.Dir, "handoff")
	trackingWrite(t, blocker, "x")

	d.autoPass(context.Background())
	if got := autoReport(t, d); !strings.Contains(got.Error, "handoff") {
		t.Errorf("status error = %q, want the handoff failure", got.Error)
	}

	if err := os.Remove(blocker); err != nil {
		t.Fatal(err)
	}
	d.autoPass(context.Background())
	if got := autoReport(t, d); got.Error != "" {
		t.Errorf("status error after a good save = %q", got.Error)
	}
}

// Implement steps 3 and 6: Run starts the loop, which runs a pass every 10
// minutes and stops its timer when the daemon does.
func TestAutoRunPassesEveryTenMinutes(t *testing.T) {
	root := shortDir(t)
	d, _, _ := runDaemonIn(t, root, nil, handoffRoutes(root)...)
	clock := &fakeClock{}
	d.cfg.Clock = clock
	autoEdit(t, d, func(f *registry.File) { f.Projects[0].Auto = true })
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan error, 1)
	go func() { done <- d.Run(ctx) }()
	select {
	case <-d.Ready():
	case err := <-done:
		t.Fatalf("daemon stopped before it was ready: %v", err)
	}
	// The idle timer and the pass timer.
	armed := func() bool { return clock.Pending() == 2 }
	lastPass := func() string { return autoReport(t, d).Projects[0].LastPass }

	waitFor(t, "pass timer armed", armed)
	clock.Advance(10*time.Minute - time.Second)
	settle()
	if got := lastPass(); got != "" {
		t.Fatalf("a pass ran before 10 minutes: %s", got)
	}
	clock.Advance(time.Second)
	waitFor(t, "first pass", func() bool { return lastPass() == "2026-10-19T12:10:00Z" })
	waitFor(t, "pass timer armed again", armed)
	clock.Advance(10 * time.Minute)
	waitFor(t, "second pass", func() bool { return lastPass() == "2026-10-19T12:20:00Z" })
	waitFor(t, "pass timer armed a third time", armed)

	cancel()
	select {
	case <-done:
	case <-time.After(testWait):
		t.Fatal("daemon did not stop")
	}
	// Run has stopped the pass timer. The idle timer is stopped too.
	if got := clock.Pending(); got != 0 {
		t.Errorf("%d timers pending after Run returned", got)
	}
}

// Implement steps 3 and 6: a daemon that exits during a pass's tracking commit
// lets the commit finish. A killed git would leave .git/index.lock behind.
func TestAutoExitDuringCommitLetsItFinish(t *testing.T) {
	d, p := trackingDaemon(t)
	d.cfg.Paths = PathsIn(shortDir(t)) // a socket path has a length limit
	clock := &fakeClock{}
	d.cfg.Clock = clock
	autoEdit(t, d, func(f *registry.File) { f.Projects[0].Auto, f.Projects[0].WakeCommit = true, true })
	trackingWrite(t, filepath.Join(p, ".slicer", "slices", "S9.json"), "{}\n")
	// The hook says the commit is in flight, then holds it there.
	marker := filepath.Join(t.TempDir(), "committing")
	hook := filepath.Join(p, ".git", "hooks", "pre-commit")
	trackingWrite(t, hook, "#!/bin/sh\n: > '"+marker+"'\nsleep 1\n")
	if err := os.Chmod(hook, 0o755); err != nil {
		t.Fatal(err)
	}
	before := trackingGit(t, p, "rev-parse", "HEAD")

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan error, 1)
	go func() { done <- d.Run(ctx) }()
	select {
	case <-d.Ready():
	case err := <-done:
		t.Fatalf("daemon stopped before it was ready: %v", err)
	}
	// The idle timer and the pass timer.
	waitFor(t, "pass timer armed", func() bool { return clock.Pending() == 2 })
	clock.Advance(10 * time.Minute)
	waitFor(t, "commit in flight", func() bool {
		_, err := os.Stat(marker)
		return err == nil
	})
	cancel()
	select {
	case <-done:
	case <-time.After(testWait):
		t.Fatal("daemon did not stop")
	}

	if got := trackingGit(t, p, "rev-parse", "HEAD"); got == before {
		t.Error("the tracking commit was not made")
	}
	if _, err := os.Stat(filepath.Join(p, ".git", "index.lock")); !os.IsNotExist(err) {
		t.Errorf("index.lock is left behind: %v", err)
	}
}

func TestIdleTimerHoldsWhileAutoIsOn(t *testing.T) {
	for _, c := range []struct {
		name string
		off  func(t *testing.T, e *env, p registry.Project)
	}{
		{"switched off", func(t *testing.T, e *env, p registry.Project) {
			p.Auto = false
			e.writeRegistry(t, 1, p)
		}},
		// A registry that cannot be read counts as off.
		{"unreadable registry", func(t *testing.T, e *env, _ registry.Project) {
			if err := os.WriteFile(e.regPath, []byte("broken"), 0o600); err != nil {
				t.Fatal(err)
			}
		}},
	} {
		t.Run(c.name, func(t *testing.T) {
			e := newEnv(t)
			p := registry.Project{Name: "alpha", Path: "/p/alpha", Auto: true}
			e.writeRegistry(t, 1, p)
			r := e.start(t)
			waitFor(t, "idle timer armed", func() bool { return e.clock.Pending() > 0 })

			e.clock.Advance(time.Minute)
			r.stays(t, "daemon exited with auto on, no client and no run")

			c.off(t, e, p)
			e.clock.Advance(time.Minute)
			r.waitExit(t)
		})
	}
}

// Implement step 5: the client sends both methods over the socket.
func TestAutoClientMethods(t *testing.T) {
	e := newEnv(t)
	e.writeRegistry(t, 0, registry.Project{Name: "alpha", Path: "/p/alpha"})
	e.start(t)
	c := e.dial(t)
	ctx := context.Background()

	set, err := c.AutoSet(ctx, AutoSetParams{Project: "alpha", On: true})
	if err != nil || !reflect.DeepEqual(set, AutoProject{Name: "alpha", On: true}) {
		t.Fatalf("AutoSet = %+v, %v", set, err)
	}
	got, err := c.AutoStatus(ctx)
	if err != nil || got.EveryMinutes != 10 || !reflect.DeepEqual(got.Projects, []AutoProject{{Name: "alpha", On: true}}) {
		t.Errorf("AutoStatus = %+v, %v", got, err)
	}

	// S1646: auto.pass over the socket runs one pass and returns the status.
	passed, err := c.AutoPass(ctx, AutoPassParams{Project: "alpha"})
	if err != nil || len(passed.Projects) != 1 || passed.Projects[0].Name != "alpha" || passed.Projects[0].LastPass == "" {
		t.Errorf("AutoPass = %+v, %v, want a pass of alpha", passed, err)
	}
}

// restartAutoDaemon starts a second daemon on the same config, as recoverRig.restart does.
func restartAutoDaemon(t *testing.T, d *Daemon) *Daemon {
	t.Helper()
	d2 := New(d.cfg)
	t.Cleanup(d2.closeRuns)
	if err := d2.recoverRuns(context.Background()); err != nil {
		t.Fatal(err)
	}
	return d2
}

func startAutoLoop(t *testing.T, d *Daemon, clock *fakeClock) context.CancelFunc {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	go d.autoLoop(ctx)
	waitFor(t, "auto loop timer armed", func() bool { return clock.Pending() == 1 })
	return cancel
}

func stopAutoLoop(t *testing.T, cancel context.CancelFunc, clock *fakeClock) {
	t.Helper()
	waitFor(t, "auto loop next timer armed", func() bool { return clock.Pending() == 1 })
	cancel()
	waitFor(t, "auto loop stopped", func() bool { return clock.Pending() == 0 })
}

// S2212: a restart at 12:04 keeps the wait until 12:10.
func TestAutoLoopKeepsTheWaitAcrossARestart(t *testing.T) {
	root := t.TempDir()
	d, _, _ := runDaemonIn(t, root, nil, handoffRoutes(root)...)
	clock := &fakeClock{}
	d.cfg.Clock = clock
	autoEdit(t, d, func(f *registry.File) { f.Projects[0].Auto = true })
	d.autoPass(context.Background())
	clock.Advance(4 * time.Minute)
	d2 := restartAutoDaemon(t, d)
	cancel := startAutoLoop(t, d2, clock)
	defer stopAutoLoop(t, cancel, clock)
	clock.Advance(5*time.Minute + 59*time.Second)
	settle()
	if got := autoReport(t, d2).Projects[0].LastPass; got != "2026-10-19T12:00:00Z" {
		t.Fatalf("a pass ran before 12:10: %s", got)
	}
	clock.Advance(time.Second)
	waitFor(t, "pass at 12:10", func() bool { return autoReport(t, d2).Projects[0].LastPass == "2026-10-19T12:10:00Z" })
}

// S2212: a due pass runs at once after a restart, and a further restart does not run one again.
func TestAutoLoopStartsADuePassSoonAfterARestart(t *testing.T) {
	root := t.TempDir()
	d, _, _ := runDaemonIn(t, root, nil, handoffRoutes(root)...)
	clock := &fakeClock{}
	d.cfg.Clock = clock
	autoEdit(t, d, func(f *registry.File) { f.Projects[0].Auto = true })
	d.autoPass(context.Background())
	clock.Advance(25 * time.Minute)
	d2 := restartAutoDaemon(t, d)
	cancel := startAutoLoop(t, d2, clock)
	clock.Advance(0)
	waitFor(t, "due pass at 12:25", func() bool { return autoReport(t, d2).Projects[0].LastPass == "2026-10-19T12:25:00Z" })
	stopAutoLoop(t, cancel, clock)
	d3 := restartAutoDaemon(t, d2)
	cancel3 := startAutoLoop(t, d3, clock)
	defer stopAutoLoop(t, cancel3, clock)
	clock.Advance(0)
	settle()
	if got, want := autoReport(t, d3).Projects[0], (AutoProject{Name: "p", On: true, LastPass: "2026-10-19T12:25:00Z"}); !reflect.DeepEqual(got, want) {
		t.Fatalf("a pass ran at once on the third daemon: %+v", got)
	}
	clock.Advance(9*time.Minute + 59*time.Second)
	settle()
	if got := autoReport(t, d3).Projects[0].LastPass; got != "2026-10-19T12:25:00Z" {
		t.Fatalf("a pass ran before 12:35: %s", got)
	}
	clock.Advance(time.Second)
	waitFor(t, "pass at 12:35", func() bool { return autoReport(t, d3).Projects[0].LastPass == "2026-10-19T12:35:00Z" })
}

// S2212: auto.status of a restarted daemon keeps only the last pass time.
func TestAutoStatusKeepsTheLastPassAcrossARestart(t *testing.T) {
	root := t.TempDir()
	d, _, _ := runDaemonIn(t, root, nil, handoffRoutes(root)...)
	clock := &fakeClock{}
	d.cfg.Clock = clock
	autoEdit(t, d, func(f *registry.File) { f.Projects[0].Auto = true })
	d.autoPass(context.Background())
	d2 := restartAutoDaemon(t, d)
	want := AutoProject{Name: "p", On: true, LastPass: "2026-10-19T12:00:00Z"}
	if got := autoReport(t, d2).Projects[0]; !reflect.DeepEqual(got, want) {
		t.Errorf("auto.status after restart = %+v, want %+v", got, want)
	}
}

// S2212: a cancelled pass does not move the end time, so the next daemon runs it when due.
func TestAutoLoopDoesNotCountACancelledPass(t *testing.T) {
	root := t.TempDir()
	d, _, _ := runDaemonIn(t, root, nil, handoffRoutes(root)...)
	clock := &fakeClock{}
	d.cfg.Clock = clock
	autoEdit(t, d, func(f *registry.File) { f.Projects[0].Auto = true })
	d.autoPass(context.Background())
	clock.Advance(10 * time.Minute)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	d.autoPassFor(ctx, "")
	clock.Advance(time.Minute)
	d2 := restartAutoDaemon(t, d)
	c := startAutoLoop(t, d2, clock)
	defer stopAutoLoop(t, c, clock)
	clock.Advance(0)
	waitFor(t, "pass at 12:11", func() bool { return autoReport(t, d2).Projects[0].LastPass == "2026-10-19T12:11:00Z" })
}
