// SPDX-License-Identifier: GPL-3.0-or-later

package engine

import (
	"os"
	"path/filepath"
	"slices"
)

// citedCopy is a cited file and ork's copy of it in a role's temp dir.
type citedCopy struct{ Original, Copy string }

// stageCitedCopies copies each regular file in granted, the paths runCitedPaths
// returned, to tmpDir/cited plus its absolute path, read-only, so a role of any
// vendor reads the copy and needs no grant (adj 1079, roles.reference-copy-in).
// Dirs are skipped. The old cited dir goes first: a later attempt gets the
// current bytes, and a link the role left there is removed, never followed.
func stageCitedCopies(tmpDir string, granted []string) (copies []citedCopy, err error) {
	root := filepath.Join(tmpDir, "cited")
	if err := os.RemoveAll(root); err != nil {
		return nil, err
	}
	for _, path := range slices.Sorted(slices.Values(granted)) {
		info, err := os.Stat(path)
		if err != nil {
			return nil, err
		}
		if !info.Mode().IsRegular() {
			continue
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return nil, err
		}
		dest := filepath.Join(root, path)
		if err := os.MkdirAll(filepath.Dir(dest), 0o700); err != nil {
			return nil, err
		}
		if err := os.WriteFile(dest, data, 0o444); err != nil {
			return nil, err
		}
		// The umask may have narrowed the mode.
		if err := os.Chmod(dest, 0o444); err != nil {
			return nil, err
		}
		copies = append(copies, citedCopy{Original: path, Copy: dest})
	}
	return copies, nil
}
