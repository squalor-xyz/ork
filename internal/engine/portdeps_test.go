// SPDX-License-Identifier: GPL-3.0-or-later

package engine

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// portFile writes content to path, making its folder first, and returns path.
func portFile(t *testing.T, path, content string) string {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

// portLines returns the list lines and the check lines of the port section, or nil
// when it has none.
func portLines(t *testing.T, s *BriefSection) []string {
	t.Helper()
	if s == nil {
		return nil
	}
	if s.Title != "Port modules not staged" {
		t.Fatalf("section title %q, want Port modules not staged", s.Title)
	}
	var lines []string
	for _, line := range strings.Split(s.Body, "\n") {
		if strings.HasPrefix(line, "- ") || strings.HasPrefix(line, "Check incomplete: ") {
			lines = append(lines, line)
		}
	}
	return lines
}

func TestPortDepsSectionListsImportsAndImporters(t *testing.T) {
	base := t.TempDir()
	pkg := filepath.Join(base, "slicer")
	render := portFile(t, filepath.Join(pkg, "render.py"), `"""Renders.

from slicer import docstring_only
"""
# from slicer import comment_only
from slicer.model import (
    Model,
    Status,
)
from slicer import ids, roles, __version__, nofile
from . import templates
import slicer.errors
import os


def load():
    from .config import Config
    return Config
`)
	for _, file := range []string{"model.py", "ids.py", "roles.py", "templates.py", "errors.py", "config.py", "__version__.py", "unrelated.py"} {
		portFile(t, filepath.Join(pkg, file), "x = 1\n")
	}
	portFile(t, filepath.Join(pkg, "only_dep.py"), "from slicer import model\n")
	portFile(t, filepath.Join(pkg, "doc_only.py"), `"""Notes.

from slicer import render
"""
# from slicer import render
`)
	portFile(t, filepath.Join(pkg, "cli_track.py"), "from slicer import queries, render\n")

	got := portLines(t, portDepsSection(filepath.Join(base, "proj"), filepath.Join(base, "refs"), nil, []string{render}, nil))
	want := []string{
		"- slicer/cli_track.py: imports slicer/render.py",
		"- slicer/config.py: imported by slicer/render.py",
		"- slicer/errors.py: imported by slicer/render.py",
		"- slicer/ids.py: imported by slicer/render.py",
		"- slicer/model.py: imported by slicer/render.py",
		"- slicer/roles.py: imported by slicer/render.py",
		"- slicer/templates.py: imported by slicer/render.py",
	}
	if !slices.Equal(got, want) {
		t.Errorf("lines:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

// A dependency is left out when a cited file or any staged file, a bundle copy
// included, has its base name (adj 1314). With every dependency present there is
// no section.
func TestPortDepsSectionSkipsPresentModules(t *testing.T) {
	base := t.TempDir()
	proj := filepath.Join(base, "proj")
	pkg := filepath.Join(base, "slicer")
	render := portFile(t, filepath.Join(pkg, "render.py"), "from slicer import ids, model, errors, templates\n")
	ids := portFile(t, filepath.Join(pkg, "ids.py"), "x = 1\n")
	portFile(t, filepath.Join(pkg, "model.py"), "x = 1\n")
	portFile(t, filepath.Join(pkg, "errors.py"), "x = 1\n")
	portFile(t, filepath.Join(pkg, "templates.py"), "x = 1\n")
	refs := filepath.Join(base, "refs")
	portFile(t, filepath.Join(refs, "python-ref", "src", "model.py"), "x = 1\n")
	portFile(t, filepath.Join(refs, "errors.py"), "x = 1\n")
	staged := []string{filepath.Join("python-ref", "src", "model.py"), "errors.py"}
	bundle := []string{"/elsewhere/errors.py"}

	got := portLines(t, portDepsSection(proj, refs, staged, []string{render, ids}, bundle))
	want := []string{"- slicer/templates.py: imported by slicer/render.py"}
	if !slices.Equal(got, want) {
		t.Errorf("lines %q, want %q", got, want)
	}
	portFile(t, filepath.Join(refs, "templates.py"), "x = 1\n")
	if s := portDepsSection(proj, refs, append(slices.Clone(staged), "templates.py"), []string{render, ids}, bundle); s != nil {
		t.Errorf("every dependency present: section %q, want none", s.Body)
	}
}

// With no cited file, a hand-staged copy yields the modules it imports and no
// importer.
func TestPortDepsSectionStagedCopyGetsImportsOnly(t *testing.T) {
	base := t.TempDir()
	refs := filepath.Join(base, "refs")
	staged := filepath.Join("python-ref", "src", "slicer", "render.py")
	portFile(t, filepath.Join(refs, staged), "from slicer.model import (\n    A,\n)\nfrom slicer import ids\nfrom . import templates\nimport slicer.errors\nfrom .config import Config\n")

	got := portLines(t, portDepsSection(filepath.Join(base, "proj"), refs, []string{staged}, nil, nil))
	want := []string{
		"- slicer/config.py: imported by slicer/render.py",
		"- slicer/errors.py: imported by slicer/render.py",
		"- slicer/ids.py: imported by slicer/render.py",
		"- slicer/model.py: imported by slicer/render.py",
		"- slicer/templates.py: imported by slicer/render.py",
	}
	if !slices.Equal(got, want) {
		t.Errorf("lines:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

// A copy directly in the refs dir has no folder name, so only its one-dot imports
// are read (S1221 Implement step 4).
func TestPortDepsSectionTopLevelCopyReadsOneDotImports(t *testing.T) {
	base := t.TempDir()
	refs := filepath.Join(base, "refs")
	portFile(t, filepath.Join(refs, "cli.py"), "from slicer import model\nfrom . import roles\nfrom .config import Config\n")

	got := portLines(t, portDepsSection(filepath.Join(base, "proj"), refs, []string{"cli.py"}, nil, nil))
	want := []string{"- config.py: imported by cli.py", "- roles.py: imported by cli.py"}
	if !slices.Equal(got, want) {
		t.Errorf("lines %q, want %q", got, want)
	}
}

// ork:passes-on-base
func TestPortDepsSectionDoesNotSearchBundleCopies(t *testing.T) {
	base := t.TempDir()
	refs := filepath.Join(base, "refs")
	portFile(t, filepath.Join(refs, "cli_track.py"), "from . import model\nfrom slicer import ids\n")
	if s := portDepsSection(filepath.Join(base, "proj"), refs, []string{"cli_track.py"}, nil, []string{"/home/elsewhere/cli_track.py"}); s != nil {
		t.Errorf("bundle copy: section %q, want none", s.Body)
	}
}

// ork:passes-on-base
func TestPortDepsSectionIgnoresNonPortSources(t *testing.T) {
	base := t.TempDir()
	proj := filepath.Join(base, "proj")
	pkg := filepath.Join(base, "slicer")
	notes := portFile(t, filepath.Join(pkg, "notes.md"), "from . import model\n")
	inRoot := portFile(t, filepath.Join(proj, "tool.py"), "from . import model\n")
	portFile(t, filepath.Join(pkg, "render.py"), "from . import model\n")
	portFile(t, filepath.Join(pkg, "model.py"), "x = 1\n")
	portFile(t, filepath.Join(proj, "model.py"), "x = 1\n")
	if s := portDepsSection(proj, filepath.Join(base, "refs"), nil, []string{notes, inRoot, pkg}, nil); s != nil {
		t.Errorf("non-port sources: section %q, want none", s.Body)
	}
}

// A dependency that a source imports through a subpackage or a parent package is
// not a sibling, and neither is a dunder name (S1221 Implement step 4).
func TestPortDepsSectionSkipsSubpackagesAndParentImports(t *testing.T) {
	base := t.TempDir()
	pkg := filepath.Join(base, "slicer")
	render := portFile(t, filepath.Join(pkg, "render.py"), "from ..model import Model\nfrom .sub.deep import X\nfrom slicer.sub.deep import Y\nimport slicer.sub.deep\n")
	portFile(t, filepath.Join(pkg, "model.py"), "x = 1\n")
	portFile(t, filepath.Join(pkg, "deep.py"), "x = 1\n")
	if s := portDepsSection(filepath.Join(base, "proj"), filepath.Join(base, "refs"), nil, []string{render}, nil); s != nil {
		t.Errorf("subpackage and parent imports: section %q, want none", s.Body)
	}
}

// A staged copy that cannot be read is named as incomplete, and the rest of the
// section stands (S1221 Implement step 8).
func TestPortDepsSectionReportsAnUnreadableCopy(t *testing.T) {
	base := t.TempDir()
	refs := filepath.Join(base, "refs")
	staged := filepath.Join("python-ref", "src", "slicer", "gone.py")
	portFile(t, filepath.Join(refs, "python-ref", "src", "slicer", "render.py"), "from . import model\n")
	got := portLines(t, portDepsSection(filepath.Join(base, "proj"), refs, []string{filepath.Join("python-ref", "src", "slicer", "render.py"), staged}, nil, nil))
	want := []string{
		"- slicer/model.py: imported by slicer/render.py",
		"Check incomplete: slicer/gone.py could not be read.",
	}
	if !slices.Equal(got, want) {
		t.Errorf("lines %q, want %q", got, want)
	}
	// A cited file that is gone is named the same way.
	got = portLines(t, portDepsSection(filepath.Join(base, "proj"), refs, nil, []string{filepath.Join(base, "slicer", "gone.py")}, nil))
	if want := []string{"Check incomplete: slicer/gone.py could not be read."}; !slices.Equal(got, want) {
		t.Errorf("cited gone.py: lines %q, want %q", got, want)
	}
}

func TestPortDepsSectionCapsTheList(t *testing.T) {
	base := t.TempDir()
	var names, want []string
	for i := range 63 {
		names = append(names, fmt.Sprintf("m%02d", i))
	}
	staged := filepath.Join("python-ref", "src", "slicer", "render.py")
	portFile(t, filepath.Join(base, "refs", staged), "from . import "+strings.Join(names, ", ")+"\n")
	for _, name := range names[:60] {
		want = append(want, "- slicer/"+name+".py: imported by slicer/render.py")
	}
	want = append(want, "- ... and 3 more")

	got := portLines(t, portDepsSection(filepath.Join(base, "proj"), filepath.Join(base, "refs"), []string{staged}, nil, nil))
	if !slices.Equal(got, want) {
		t.Errorf("got %d lines, want %d; last lines %q", len(got), len(want), got[max(len(got)-2, 0):])
	}
}
