// SPDX-License-Identifier: GPL-3.0-or-later

package engine

import (
	"os"
	"strings"
)

// NoEditorEnv returns a new slice with env (the process environment when nil)
// without any EDITOR or VISUAL entry, followed by EDITOR=false and
// VISUAL=false (adj 1619). A program honoring either variable then gets a
// failing editor at once instead of opening an interactive editor. env is
// never modified.
func NoEditorEnv(env []string) []string {
	if env == nil {
		env = os.Environ()
	}
	out := make([]string, 0, len(env)+2)
	for _, entry := range env {
		name, _, _ := strings.Cut(entry, "=")
		if name == "EDITOR" || name == "VISUAL" {
			continue
		}
		out = append(out, entry)
	}
	return append(out, "EDITOR=false", "VISUAL=false")
}
