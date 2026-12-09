// SPDX-License-Identifier: GPL-3.0-or-later

package daemon

import (
	"context"
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/squalor-xyz/ork/internal/registry"
	"github.com/squalor-xyz/ork/internal/runrec"
	"github.com/squalor-xyz/ork/internal/source"
)

func TestRebuildStatusAndSetting(t *testing.T) {
	dir := t.TempDir()
	reg := filepath.Join(dir, "projects.json")
	if err := registry.Save(reg, &registry.File{Version: registry.Version, Projects: []registry.Project{{Name: "ork", Path: dir}}}); err != nil {
		t.Fatal(err)
	}
	d := New(Config{Paths: PathsIn(dir), RegistryPath: reg})
	for _, command := range []string{"sh ./build-only-in-home-dir.sh", ""} {
		p, err := d.setProject(context.Background(), SetProjectParams{Name: "ork", BuildCommand: &command})
		if err != nil {
			t.Fatal(err)
		}
		f, err := registry.Load(reg)
		if err != nil {
			t.Fatal(err)
		}
		if p.Project.BuildCommand != command || f.Projects[0].BuildCommand != command {
			t.Fatalf("saved build command: reply %q disk %q want %q", p.Project.BuildCommand, f.Projects[0].BuildCommand, command)
		}
		status := projectStatus(f.Projects[0], source.Snapshot{}, time.Now())
		status.SelfHost, status.BehindMain = true, true
		want := BehindNotice
		if command != "" {
			want += " --rebuild"
		}
		if got := BehindWarning(&StatusResult{Projects: []ProjectStatus{status}}); got != want {
			t.Fatalf("status rebuild notice: %q want %q", got, want)
		}
	}
}

// S431 (*proposed*; adj 464): auto_rebuild is allowed only with a build command,
// on a self-host project, and a registered value is kept.
func TestProjectsSetAutoRebuildRules(t *testing.T) {
	d, _, _, fake := rebuildDaemon(t, false, nil)
	fake.fail = &BuildError{Reason: "exit 1", Lines: []string{"stop here"}} // a drain that starts ends at once
	set := func(raw string) error {
		_, err := d.handle(context.Background(), MethodProjectsSet, json.RawMessage(raw))
		return err
	}
	saved := func() registry.Project {
		f, err := registry.Load(d.cfg.RegistryPath)
		if err != nil {
			t.Fatal(err)
		}
		return f.Projects[0]
	}
	// No build command: refused, in the same call that clears it as well.
	if err := set(`{"name":"p","build_command":"","auto_rebuild":true}`); err == nil || !strings.Contains(err.Error(), "auto_rebuild needs a build_command") {
		t.Fatalf("auto_rebuild with no build command: %v", err)
	}
	if got := saved(); got.AutoRebuild || got.BuildCommand != "make build" {
		t.Fatalf("a refusal changed the registry: %+v", got)
	}
	// Not self-host (the daemon's build is not a commit of the project): refused.
	d.cfg.BuildID = "dev"
	if err := set(`{"name":"p","auto_rebuild":true}`); err == nil || !strings.Contains(err.Error(), "only for a self-host project") {
		t.Fatalf("auto_rebuild on a project that is not self-host: %v", err)
	}
	d.cfg.BuildID = rebuildOld + "+modified=false"
	if err := set(`{"name":"p","auto_rebuild":true}`); err != nil {
		t.Fatal(err)
	}
	if !saved().AutoRebuild {
		t.Fatal("auto_rebuild on was not saved")
	}
	// Clearing the build command under it is refused too.
	if err := set(`{"name":"p","build_command":""}`); err == nil || !strings.Contains(err.Error(), "auto_rebuild needs a build_command") {
		t.Fatalf("clearing the build command under auto_rebuild: %v", err)
	}
	if err := set(`{"name":"p","auto_rebuild":false}`); err != nil {
		t.Fatal(err)
	}
	if saved().AutoRebuild {
		t.Fatal("auto_rebuild off was not saved")
	}
	if (SetProjectParams{Name: "p", AutoRebuild: new(bool)}).SetsNothing() {
		t.Fatal("auto_rebuild alone counts as no setting")
	}
	// S1213: the drain that auto_rebuild: true started ends at once (its build
	// fails); wait for it and its check before the TempDir cleanup.
	d.rebuild.bg.Wait()
}

// S1213: the check that projects.set starts and the drain it starts are both
// counted in rebuild.bg, so a test can wait for them before its cleanup.
func TestSetAutoRebuildCountsItsCheckAndDrain(t *testing.T) {
	d, _, _, fake := rebuildDaemon(t, false, nil)
	fake.blockBuild(t)
	fake.fail = &BuildError{Reason: "exit 1"}
	if _, err := d.handle(context.Background(), MethodProjectsSet, json.RawMessage(`{"name":"p","auto_rebuild":true}`)); err != nil {
		t.Fatal(err)
	}
	fake.waitBuilding(t)
	done := make(chan struct{})
	go func() {
		d.rebuild.bg.Wait()
		close(done)
	}()
	select {
	case <-done:
		t.Fatal("rebuild.bg was done while the drain's build was blocked")
	case <-time.After(50 * time.Millisecond):
	}
	fake.releaseBuild()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("rebuild.bg never ended after the build was released")
	}
	if r := rebuildOf(t, d); r == nil || r.State != RebuildFailed {
		t.Fatalf("rebuild status after the drain ended: %+v, want %s", r, RebuildFailed)
	}
}

// S1213: rebuild.bg counts the check itself from the moment projects.set
// returns, so a Wait right after the call does not end before the check has
// started its drain, and the drain has built.
func TestSetAutoRebuildWaitCoversTheCheck(t *testing.T) {
	d, _, _, fake := rebuildDaemon(t, false, nil)
	fake.fail = &BuildError{Reason: "exit 1"}
	if _, err := d.handle(context.Background(), MethodProjectsSet, json.RawMessage(`{"name":"p","auto_rebuild":true}`)); err != nil {
		t.Fatal(err)
	}
	d.rebuild.bg.Wait()
	if builds, _ := fake.counts(); builds != 1 {
		t.Fatalf("builds = %d when rebuild.bg ended, want 1", builds)
	}
}

// S1213: the check a landing starts is counted in rebuild.bg as well.
func TestLandingRebuildCheckIsCounted(t *testing.T) {
	d, store, p, fake := rebuildDaemon(t, true, nil)
	fake.fail = &BuildError{Reason: "exit 1"}
	run, err := store.Create(runrec.Record{ID: "r1", Project: p.Name, Item: "S1", State: runrec.StateLand, Round: 1})
	if err != nil {
		t.Fatal(err)
	}
	if err := run.Update(func(r *runrec.Record) { r.State, r.LandedAt = runrec.StateCommitted, time.Unix(1, 0) }); err != nil {
		t.Fatal(err)
	}
	d.rebuild.bg.Wait()
	if builds, _ := fake.counts(); builds != 1 {
		t.Fatalf("builds = %d when rebuild.bg ended after a landing, want 1", builds)
	}
}

// The notice of a drain speaks while roles run, where the behind notice is
// silent; with nothing pending it says nothing and the manual notice stays.
func TestRebuildNotice(t *testing.T) {
	pending := &StatusResult{RolesRunning: true, Projects: []ProjectStatus{{SelfHost: true, BehindMain: true, BuildCommand: "make", Rebuild: &RebuildStatus{State: RebuildDraining, Message: "rebuild pending: waiting for 2 roles"}}}}
	if got := RebuildNotice(pending); got != "rebuild pending: waiting for 2 roles" {
		t.Fatalf("notice of a drain: %q", got)
	}
	manual := &StatusResult{Projects: []ProjectStatus{{SelfHost: true, BehindMain: true, BuildCommand: "make"}}}
	if RebuildNotice(manual) != "" || BehindWarning(manual) != BehindNotice+" --rebuild" {
		t.Fatalf("manual: %q, %q", RebuildNotice(manual), BehindWarning(manual))
	}
}

func TestRebuildWire(t *testing.T) {
	command := "sh ./build-only-in-home-dir.sh"
	p := SetProjectParams{Name: "ork", BuildCommand: &command}
	if p.SetsNothing() {
		t.Fatal("build command treated as no setting")
	}
	if got := strings.Join(p.fieldsReadByARun(), ","); got != "" {
		t.Fatalf("build command read by a run: %s", got)
	}
}
