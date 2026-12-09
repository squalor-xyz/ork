// SPDX-License-Identifier: GPL-3.0-or-later

package engine

import (
	"fmt"
	"os"
	"path/filepath"
)

// BareOrkCheckWarnings flags a Check entry whose first word, after NAME=value
// words, is ork, in a checkout that has cmd/ork. Such an entry runs the ork on
// PATH, the installed build, so it cannot see the slice's change; the entry
// should run `go -C DIR run ./cmd/ork ARGS` instead (adj 790,
// launch.check-line-go-run). S1582, *proposed*.
func BareOrkCheckWarnings(raw, checkout string) []string {
	if info, err := os.Stat(filepath.Join(checkout, "cmd", "ork")); err != nil || !info.IsDir() {
		return nil
	}
	var warnings []string
	for _, entry := range checkBodyCommands(sliceChecklistSections(raw)["Check"]) {
		if leadingCommandWord(entry.command) == "ork" {
			warnings = append(warnings, fmt.Sprintf("Check entry %q: it runs the installed ork, not this slice's build; write \"go -C DIR run ./cmd/ork ARGS\" with DIR the worktree", entry.command))
		}
	}
	return warnings
}
