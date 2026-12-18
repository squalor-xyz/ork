// SPDX-License-Identifier: GPL-3.0-or-later

//go:build unix

package engine

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// A folder that cannot be listed leaves its check incomplete, and the rest of the
// section stands (S1221 Implement step 8). Root reads any folder, so it skips.
func TestPortDepsSectionReportsAnUnlistableFolder(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root reads a folder without the read bit")
	}
	base := t.TempDir()
	pkg := filepath.Join(base, "slicer")
	render := portFile(t, filepath.Join(pkg, "render.py"), "from . import model\n")
	portFile(t, filepath.Join(pkg, "model.py"), "x = 1\n")
	if err := os.Chmod(pkg, 0o311); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(pkg, 0o700) })

	s := portDepsSection(filepath.Join(base, "proj"), filepath.Join(base, "refs"), nil, []string{render}, nil)
	if s == nil {
		t.Fatal("no section")
	}
	for _, want := range []string{"- slicer/model.py: imported by slicer/render.py", "Check incomplete: slicer/ could not be read."} {
		if !strings.Contains(s.Body, want) {
			t.Errorf("body lacks %q:\n%s", want, s.Body)
		}
	}
}

// A sibling file that cannot be read is named as incomplete, and the rest of the
// folder still counts (S1221 Implement step 8). Root reads any file, so it skips.
func TestPortDepsSectionReportsAnUnreadableSibling(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root reads a file without the read bit")
	}
	base := t.TempDir()
	pkg := filepath.Join(base, "slicer")
	render := portFile(t, filepath.Join(pkg, "render.py"), "from . import model\n")
	portFile(t, filepath.Join(pkg, "model.py"), "x = 1\n")
	locked := portFile(t, filepath.Join(pkg, "locked.py"), "from slicer import render\n")
	if err := os.Chmod(locked, 0); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(locked, 0o600) })

	s := portDepsSection(filepath.Join(base, "proj"), filepath.Join(base, "refs"), nil, []string{render}, nil)
	if s == nil {
		t.Fatal("no section")
	}
	for _, want := range []string{"- slicer/model.py: imported by slicer/render.py", "Check incomplete: slicer/locked.py could not be read."} {
		if !strings.Contains(s.Body, want) {
			t.Errorf("body lacks %q:\n%s", want, s.Body)
		}
	}
}
