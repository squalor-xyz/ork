// SPDX-License-Identifier: GPL-3.0-or-later

package tui

import (
	"strings"
	"testing"
)

func TestSettingsPaneShowsHelpCommand(t *testing.T) {
	h, _ := settingsHarness(t)
	r := settingsFixture()
	for _, cmd := range []string{"ork", ""} {
		r.Project.HelpCommand = cmd
		lines, _ := h.m.settingsLines(r, 160)
		v := strings.Join(strings.Fields(strings.Join(lines, " ")), " ")
		value := cmd
		if value == "" {
			value = "unset"
		}
		if !strings.Contains(v, "ui_doc unset help_command "+value+" ui_pass_skills") {
			t.Fatalf("help_command row missing after ui_doc: %s", v)
		}
	}
}
