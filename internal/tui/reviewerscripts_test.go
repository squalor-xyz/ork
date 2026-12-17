// SPDX-License-Identifier: GPL-3.0-or-later

package tui

import (
	"strings"
	"testing"
)

// S1123 (adj 1266): the settings pane shows the reviewer_scripts row right after
// notify_command, with the list or unset.
func TestSettingsPaneShowsReviewerScripts(t *testing.T) {
	h, _ := settingsHarness(t)
	r := settingsFixture()
	for _, tc := range []struct {
		scripts []string
		value   string
	}{
		{[]string{"parity/drift/extract.py", "b/c.py"}, "parity/drift/extract.py,b/c.py"},
		{nil, "unset"},
	} {
		r.Project.ReviewerScripts = tc.scripts
		lines, _ := h.m.settingsLines(r, 160)
		v := strings.Join(strings.Fields(strings.Join(lines, " ")), " ")
		notify := strings.Index(v, "notify_command ")
		row := strings.Index(v, "reviewer_scripts "+tc.value+" environment_line")
		if notify < 0 || row < notify {
			t.Fatalf("reviewer_scripts %s row missing after notify_command: %s", tc.value, v)
		}
	}
}
