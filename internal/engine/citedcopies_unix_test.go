// SPDX-License-Identifier: GPL-3.0-or-later

//go:build unix

package engine

import (
	"path/filepath"
	"syscall"
	"testing"
)

// A daemon with a narrow umask still leaves the copy at mode 0444 (adj 1079).
func TestStageCitedCopiesModeIgnoresUmask(t *testing.T) {
	orig := citedFile(t, filepath.Join(t.TempDir(), "a.md"))
	tmpDir := t.TempDir()
	old := syscall.Umask(0o077)
	t.Cleanup(func() { syscall.Umask(old) })
	if _, err := stageCitedCopies(tmpDir, []string{orig}); err != nil {
		t.Fatal(err)
	}
	requireCopy(t, Request{TMPDir: tmpDir}, orig, "x\n")
}
