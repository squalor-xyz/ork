// SPDX-License-Identifier: GPL-3.0-or-later

package daemon

import (
	"path/filepath"
	"testing"

	"github.com/squalor-xyz/ork/internal/registry"
)

// A project that lists a tool in FeedbackFor receives that tool's feedback
// instead of the project registered under the tool's name; with no listing the
// name match stands (S1763, *proposed*).
func TestToolProjectPrefersFeedbackFor(t *testing.T) {
	d, _, p := runDaemon(t, nil)
	old := registry.Project{Name: "slicer", Path: filepath.Join(filepath.Dir(p.Path), "slicer")}
	next := registry.Project{Name: "slicer-go", Path: filepath.Join(filepath.Dir(p.Path), "slicer-go")}
	save := func(projects ...registry.Project) {
		t.Helper()
		if err := registry.Save(d.cfg.RegistryPath, &registry.File{Version: registry.Version, Projects: projects}); err != nil {
			t.Fatal(err)
		}
	}
	save(p, old, next)
	if got, ok := d.toolProject("slicer"); !ok || got.Name != "slicer" {
		t.Errorf("without the setting, slicer resolves to %+v, %v", got, ok)
	}
	next.FeedbackFor = []string{"slicer"}
	save(p, old, next)
	if got, ok := d.toolProject("slicer"); !ok || got.Name != "slicer-go" {
		t.Errorf("with the setting, slicer resolves to %+v, %v", got, ok)
	}
	if got, ok := d.toolProject("slicer-go"); !ok || got.Name != "slicer-go" {
		t.Errorf("slicer-go resolves to %+v, %v", got, ok)
	}
}

// feedback_for is a setting, and no started run reads a copy of it: toolProject
// reads the registry each time an entry is filed, so the setting is allowed
// while runs are unfinished (S1763; adj 1146, decided).
func TestFeedbackForIsNotReadByARun(t *testing.T) {
	p := SetProjectParams{Name: "p", FeedbackFor: &[]string{"slicer"}}
	if p.SetsNothing() {
		t.Fatal("feedback_for treated as no setting")
	}
	if got := p.fieldsReadByARun(); len(got) != 0 {
		t.Fatalf("feedback_for read by a run: %v", got)
	}
}

// A run's engine resolves the project a tool feedback entry names from the
// registry (S387, *proposed*; adj 412): by the slug of the project's name, so
// case does not matter, and nothing resolves for an unregistered tool.
func TestRunDepsResolveARegisteredToolProject(t *testing.T) {
	d, _, p := runDaemon(t, nil)
	other := registry.Project{Name: "Slicer", Path: filepath.Join(filepath.Dir(p.Path), "slicer")}
	if err := registry.Save(d.cfg.RegistryPath, &registry.File{Version: registry.Version, Projects: []registry.Project{p, other}}); err != nil {
		t.Fatal(err)
	}
	lookup := d.runDeps(p).Project
	if lookup == nil {
		t.Fatal("runDeps leaves Deps.Project unset")
	}
	if got, ok := lookup("slicer"); !ok || got.Path != other.Path {
		t.Errorf("slicer resolves to %+v, %v", got, ok)
	}
	if got, ok := lookup("some-cli"); ok {
		t.Errorf("an unregistered tool resolves to %+v", got)
	}
}
