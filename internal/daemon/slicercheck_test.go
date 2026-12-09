// SPDX-License-Identifier: GPL-3.0-or-later

package daemon

import (
	"context"
	"encoding/json"
	"slices"
	"testing"

	"github.com/squalor-xyz/ork/internal/registry"
)

// S1197, adj 979: projects.set stores slicer_check_command, an empty value clears it.
func TestProjectsSetSlicerCheckCommand(t *testing.T) {
	d, _, _ := runDaemon(t, nil)
	for _, cmd := range []string{"PYTHONPATH=src python3 -m slicer check --json", ""} {
		raw, _ := json.Marshal(map[string]any{"name": "p", "slicer_check_command": cmd})
		if _, err := d.handle(context.Background(), MethodProjectsSet, raw); err != nil {
			t.Fatal(err)
		}
		f, err := registry.Load(d.registryPath())
		if err != nil {
			t.Fatal(err)
		}
		if f.Projects[0].SlicerCheckCommand != cmd {
			t.Fatalf("stored slicer_check_command = %q, want %q", f.Projects[0].SlicerCheckCommand, cmd)
		}
	}
}

// A started run reads the command at each check, so it is refused while the
// project has unfinished runs, and a call that sets only it sets something.
func TestSlicerCheckCommandIsReadByARun(t *testing.T) {
	cmd := "x"
	p := SetProjectParams{SlicerCheckCommand: &cmd}
	if p.SetsNothing() {
		t.Error("slicer check command sets no field")
	}
	if !slices.Equal(p.fieldsReadByARun(), []string{"--slicer-check"}) {
		t.Errorf("busy flags = %q", p.fieldsReadByARun())
	}
}
