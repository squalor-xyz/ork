// SPDX-License-Identifier: GPL-3.0-or-later

package engine

import (
	"path/filepath"
	"slices"
)

// withGoMod returns perm with the four exact go mod entries for an
// implementer or a part of a slice whose Files section lists a go.mod path
// (adj 1468). rootJSON is the main checkout's slice, so an edit to the
// worktree's slice cannot widen the grant. The grant is not stored.
func withGoMod(perm Permission, role, worktree, rootJSON string) Permission {
	if perm.ReadOnly || (role != RoleImplementer && role != RolePart) {
		return perm
	}
	found := false
	for path := range checkFilesPaths(sliceChecklistSections(rootJSON)["Files"]) {
		if filepath.Base(path) == "go.mod" {
			found = true
			break
		}
	}
	if !found {
		return perm
	}
	entries := PinGitC([]string{"Bash(go mod download)", "Bash(go mod tidy)", "Bash(go -C * mod download)", "Bash(go -C * mod tidy)"}, worktree)
	allow := slices.Clone(perm.Allow)
	for _, entry := range entries {
		if !slices.Contains(allow, entry) {
			allow = append(allow, entry)
		}
	}
	perm.Allow = allow
	return perm
}
