// SPDX-License-Identifier: GPL-3.0-or-later

package engine

import (
	"io/fs"
	"os"
	"path/filepath"
	"slices"
)

// citedCopy is a cited file or dir and ork's copy of it in a role's temp dir.
type citedCopy struct{ Original, Copy string }

// stageCitedCopies copies each regular file in granted, the paths runCitedPaths
// returned, to tmpDir/cited plus its absolute path, read-only, so a role of any
// vendor reads the copy and needs no grant (adj 1079, roles.reference-copy-in).
// A cited dir is copied file by file: each regular file under it, at any depth,
// gets a copy, a link inside it is not followed, and the dir is named once in
// the result (S1423, adj 1402). A dir with no regular file gives no copy. The
// old cited dir goes first: a later attempt gets the current bytes, and a link
// the role left there is removed, never followed.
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
		dest := filepath.Join(root, path)
		if info.Mode().IsRegular() {
			if err := copyCited(path, dest); err != nil {
				return nil, err
			}
			copies = append(copies, citedCopy{Original: path, Copy: dest})
			continue
		}
		if !info.IsDir() {
			continue
		}
		n, err := copyCitedDir(path, dest)
		if err != nil {
			return nil, err
		}
		if n > 0 {
			copies = append(copies, citedCopy{Original: path, Copy: dest})
		}
	}
	return copies, nil
}

// copyCitedDir copies each regular file under dir to the same relative path
// under dest and returns how many it copied. It walks the resolved dir, and it
// skips every entry that is not a regular file, so a link inside dir is never
// followed.
func copyCitedDir(dir, dest string) (int, error) {
	resolved, err := filepath.EvalSymlinks(dir)
	if err != nil {
		return 0, err
	}
	n := 0
	err = filepath.WalkDir(resolved, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !d.Type().IsRegular() {
			return nil
		}
		rel, err := filepath.Rel(resolved, p)
		if err != nil {
			return err
		}
		if err := copyCited(p, filepath.Join(dest, rel)); err != nil {
			return err
		}
		n++
		return nil
	})
	return n, err
}

// copyCited writes the bytes of src to dest as a read-only file, with its
// parent dirs made private. A file cited on its own and also under a cited dir
// has the same dest, so an earlier copy at dest is replaced: a 0444 file
// cannot be opened for writing.
func copyCited(src, dest string) error {
	data, err := os.ReadFile(src)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(dest), 0o700); err != nil {
		return err
	}
	if err := os.Remove(dest); err != nil && !os.IsNotExist(err) {
		return err
	}
	if err := os.WriteFile(dest, data, 0o444); err != nil {
		return err
	}
	// The umask may have narrowed the mode.
	return os.Chmod(dest, 0o444)
}
