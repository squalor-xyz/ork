// SPDX-License-Identifier: GPL-3.0-or-later

package cli

import (
	"context"
	"strings"
	"testing"

	"github.com/squalor-xyz/ork/internal/daemon"
	"github.com/squalor-xyz/ork/internal/registry"
)

func TestProjectsHelpCommand(t *testing.T) {
	for _, cmd := range []string{"ork", ""} {
		app := &App{Call: func(_ context.Context, method string, params, result any) error {
			if method != daemon.MethodProjectsSet {
				t.Fatalf("method %q", method)
			}
			p := params.(daemon.SetProjectParams)
			if p.Name != "keep" || p.HelpCommand == nil || *p.HelpCommand != cmd {
				t.Fatalf("set params: %+v", p)
			}
			result.(*daemon.SetProjectResult).Project = registry.Project{Name: "keep", HelpCommand: cmd}
			return nil
		}}
		code, stdout, stderr := run(t, app, "projects", "set", "keep", "--help-command", cmd)
		want := `help_command="ork"`
		if cmd == "" {
			want = "help_command=unset"
		}
		if code != 0 || !strings.Contains(stdout, want) {
			t.Fatalf("set: exit %d stdout %q stderr %q", code, stdout, stderr)
		}
		var calls []any
		show := showApp(t, daemon.ProjectsShowResult{Project: registry.Project{Name: "ork", HelpCommand: cmd}}, &calls)
		code, stdout, stderr = run(t, show, "projects", "show", "ork")
		value := cmd
		if value == "" {
			value = "unset"
		}
		if code != 0 || !strings.Contains(strings.Join(strings.Fields(stdout), " "), "ui_doc unset help_command "+value+" report_artifact unset ui_pass_skills") {
			t.Fatalf("show: exit %d stdout %q stderr %q", code, stdout, stderr)
		}
	}
}

func TestHelpCommandUsage(t *testing.T) {
	if !strings.Contains(usageText, "[--help-command CMD]") {
		t.Fatal("usage lacks --help-command")
	}
	w := newWorld(t, stubSource{})
	_, _, stderr := run(t, w.app, "projects", "set", "keep")
	if !strings.Contains(stderr, "--help-command") {
		t.Fatal("no-field error lacks --help-command")
	}
}
