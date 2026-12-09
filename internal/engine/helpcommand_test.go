// SPDX-License-Identifier: GPL-3.0-or-later

package engine

import (
	"context"
	"reflect"
	"strings"
	"testing"
)

func TestSpecCheckHelpAllowlist(t *testing.T) {
	cmd := "PYTHONPATH=src python3 -m slicer"
	list := SpecCheckHelpAllowlist(cmd)
	want := []string{"Bash(" + cmd + " --help)", "Bash(" + cmd + " * --help)"}
	if !reflect.DeepEqual(list, want) {
		t.Errorf("allowlist = %q, want %q", list, want)
	}
	if len(matchingEntries(list, cmd+" changelog add --help")) != 1 {
		t.Error("subcommand help denied")
	}
	if len(matchingEntries(list, cmd+" --help")) != 1 {
		t.Error("root help denied")
	}
	if len(matchingEntries(list, cmd+" changelog add --text x")) != 0 {
		t.Error("write command admitted")
	}
	if SpecCheckHelpAllowlist("") != nil {
		t.Error("empty command granted help")
	}
}

func TestSpecCheckRequestCarriesTheHelpCommand(t *testing.T) {
	for _, cmd := range []string{"PYTHONPATH=src python3 -m slicer", ""} {
		t.Run(cmd, func(t *testing.T) {
			h := specHarness(t)
			h.runner.script = func(Request, int) (Result, error) { return Result{Exit: ExitOK, Report: specReport}, nil }
			cfg := specConfig(h, t)
			cfg.Project.HelpCommand = cmd
			if _, err := RunSpecCheck(context.Background(), h.deps, cfg); err != nil {
				t.Fatal(err)
			}
			req := h.runner.requests()[0]
			if req.HelpCommand != cmd {
				t.Errorf("HelpCommand = %q, want %q", req.HelpCommand, cmd)
			}
			if got := strings.Contains(req.Brief, "Project CLI help"); got != (cmd != "") {
				t.Errorf("help section present = %v", got)
			}
			if cmd != "" {
				want := "You may run `" + cmd + " --help` and `" + cmd + " SUBCOMMAND --help` from the project root, with `--help` as the last word, to confirm a flag the slice cites."
				if !strings.Contains(req.Brief, want) {
					t.Errorf("brief lacks %q", want)
				}
			}
		})
	}
}
