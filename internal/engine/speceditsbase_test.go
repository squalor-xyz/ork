// SPDX-License-Identifier: GPL-3.0-or-later

package engine

import (
	"archive/tar"
	"bytes"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/squalor-xyz/ork/internal/runrec"
)

// tarEntry is one entry of a test archive.
type tarEntry struct {
	name   string
	body   string
	dir    bool
	link   string
	global bool
}

// slicerTar writes entries as a tar archive, as git archive does.
func slicerTar(t *testing.T, entries ...tarEntry) []byte {
	t.Helper()
	var buf bytes.Buffer
	w := tar.NewWriter(&buf)
	for _, e := range entries {
		hdr := &tar.Header{Name: e.name, Mode: 0o644, Typeflag: tar.TypeReg, Size: int64(len(e.body))}
		switch {
		case e.dir:
			hdr.Typeflag, hdr.Mode, hdr.Size = tar.TypeDir, 0o755, 0
		case e.link != "":
			hdr.Typeflag, hdr.Linkname, hdr.Size = tar.TypeSymlink, e.link, 0
		case e.global:
			hdr = &tar.Header{Name: e.name, Typeflag: tar.TypeXGlobalHeader, PAXRecords: map[string]string{"comment": "base"}, Format: tar.FormatPAX}
		}
		if err := w.WriteHeader(hdr); err != nil {
			t.Fatal(err)
		}
		if hdr.Typeflag == tar.TypeReg {
			if _, err := w.Write([]byte(e.body)); err != nil {
				t.Fatal(err)
			}
		}
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// treeOf lists every path under root, relative to it.
func treeOf(t *testing.T, root string) []string {
	t.Helper()
	var paths []string
	err := filepath.WalkDir(root, func(path string, _ os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if rel, _ := filepath.Rel(root, path); rel != "." {
			paths = append(paths, filepath.ToSlash(rel))
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return paths
}

func TestExtractSlicerArchive(t *testing.T) {
	good := []tarEntry{
		{name: "pax_global_header", global: true},
		{name: ".slicer/", dir: true},
		{name: ".slicer/config.json", body: `{"changelog_path":""}`},
		{name: ".slicer/slices/S04.json", body: `{"id":"S04"}`},
	}
	t.Run("slicer files", func(t *testing.T) {
		dir := filepath.Join(t.TempDir(), "base")
		if err := os.Mkdir(dir, 0o700); err != nil {
			t.Fatal(err)
		}
		if err := extractSlicerArchive(slicerTar(t, good...), dir); err != nil {
			t.Fatalf("extract: %v", err)
		}
		for _, e := range good[2:] {
			got, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(e.name)))
			if err != nil || string(got) != e.body {
				t.Errorf("%s = %q, %v; want %q", e.name, got, err, e.body)
			}
			if info, err := os.Stat(filepath.Join(dir, filepath.FromSlash(e.name))); err != nil || info.Mode().Perm() != 0o600 {
				t.Errorf("%s mode = %v, %v; want 0600", e.name, info.Mode().Perm(), err)
			}
		}
		if info, err := os.Stat(filepath.Join(dir, ".slicer")); err != nil || info.Mode().Perm() != 0o700 {
			t.Errorf(".slicer mode = %v, %v; want 0700", info.Mode().Perm(), err)
		}
		want := []string{".slicer", ".slicer/config.json", ".slicer/slices", ".slicer/slices/S04.json"}
		if got := treeOf(t, dir); !reflect.DeepEqual(got, want) {
			t.Errorf("tree = %q; want %q", got, want)
		}
	})
	for _, bad := range []tarEntry{
		{name: "../x", body: "x"},
		{name: "/abs", body: "x"},
		{name: "other/file", body: "x"},
		{name: ".slicer/../x", body: "x"},
		{name: ".slicerx/file", body: "x"},
		{name: ".slicer/link", link: "../../x"},
	} {
		t.Run(bad.name, func(t *testing.T) {
			root := t.TempDir()
			dir := filepath.Join(root, "base")
			if err := os.Mkdir(dir, 0o700); err != nil {
				t.Fatal(err)
			}
			err := extractSlicerArchive(slicerTar(t, append(append([]tarEntry{}, good...), bad)...), dir)
			if err == nil {
				t.Fatalf("extract %s: no error", bad.name)
			}
			for _, p := range treeOf(t, root) {
				if p != "base" && !strings.HasPrefix(p, "base/") {
					t.Errorf("extract %s wrote %s outside the dir", bad.name, p)
				}
			}
			if _, err := os.Lstat(filepath.Join(dir, ".slicer", "link")); err == nil {
				t.Errorf("extract wrote the symlink")
			}
		})
	}
}

// specEditsBaseReads returns the roots of the slicer show calls that read
// neither the worktree nor the main checkout (the merge base's temp dirs), and
// how often the main checkout was read.
func specEditsBaseReads(h *harness) (base []string, mainReads int) {
	for _, call := range h.fake.CallsTo("slicer") {
		if len(call.Args) != 6 || call.Args[0] != "show" || call.Args[4] != "--root" {
			continue
		}
		switch call.Args[5] {
		case h.W:
		case h.P:
			mainReads++
		default:
			base = append(base, call.Args[5])
		}
	}
	return base, mainReads
}

func TestSpecEditsSectionComparesWithTheMergeBase(t *testing.T) {
	work := strings.Replace(uiSliceJSON(tuiFiles), `"heading":"Why"`, `"heading":"Failing tests"`, 1)
	for _, tc := range []struct {
		name, base, want string
	}{
		{"failing tests changed", strings.Replace(work, "Because.", "Old tests.", 1), "The implementer changed these sections of the slice on this branch: Failing tests.\n" + specEditsCurrent},
		{"unchanged since the merge base", work, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := specEditsHarness(t, tc.base, 0)
			e := h.start()
			requireState(t, e, runrec.StateAwaitingApproval)
			seen := map[string]bool{}
			for _, req := range h.runner.requests() {
				if req.Role == RoleImplementer {
					continue
				}
				seen[req.Role] = true
				_, rest, has := strings.Cut(req.Brief, "## Spec edited on this branch\n\n")
				body, _, _ := strings.Cut(rest, "\n## ")
				if tc.want == "" && has {
					t.Errorf("%s brief has the section: %q", req.Role, body)
				}
				if tc.want != "" && (!has || strings.TrimSpace(body) != tc.want) {
					t.Errorf("%s section = %q; want %q", req.Role, body, tc.want)
				}
			}
			for _, role := range []string{RoleReviewer, RoleGate, RoleArchitect, RoleUI} {
				if !seen[role] {
					t.Errorf("%s did not run", role)
				}
			}
			base, mainReads := specEditsBaseReads(h)
			// The Files resync copies once per round that runs alone and once for
			// the reviewer and UI pass together, which copy before either starts
			// (S1816). Each copy reads the main checkout and the merge base.
			copies := len(h.runner.requests()) - 1
			// The cited paths are read from the main checkout once at launch and
			// once per round (adj 1029), and the spec edits add no read of it.
			if want := 1 + len(h.runner.requests()) + copies; mainReads != want {
				t.Errorf("main checkout slice reads = %d; want %d, for the cited paths and the resync", mainReads, want)
			}
			// The spec edits read the merge base for reviewer, gate, architect and
			// UI. The Files resync reads it once per copy (S1816).
			if want := 4 + copies; len(base) != want {
				t.Errorf("merge base reads = %d; want %d (reviewer, gate, architect, UI, and one per copy for the resync)", len(base), want)
			}
			tmp := filepath.Join(e.run.Dir(), "tmp")
			for _, dir := range base {
				if filepath.Dir(dir) != tmp {
					t.Errorf("merge base dir %s is not in %s", dir, tmp)
				}
				if _, err := os.Stat(dir); !os.IsNotExist(err) {
					t.Errorf("merge base dir %s was not removed: %v", dir, err)
				}
			}
		})
	}
}

// An archive with an entry outside .slicer omits the section and does not
// pause the run; the merge base's slice is never read.
func TestSpecEditsSectionRefusesUnsafeArchive(t *testing.T) {
	work := strings.Replace(uiSliceJSON(tuiFiles), `"heading":"Why"`, `"heading":"Failing tests"`, 1)
	archive := slicerTar(t, tarEntry{name: ".slicer/", dir: true}, tarEntry{name: "../escape", body: "x"})
	h := specEditsHarnessTar(t, strings.Replace(work, "Because.", "Old tests.", 1), 0, archive)
	requireState(t, h.start(), runrec.StateAwaitingApproval)
	for _, req := range h.runner.requests() {
		if strings.Contains(req.Brief, "## Spec edited on this branch") {
			t.Errorf("%s brief has the section from an unsafe archive", req.Role)
		}
	}
	if base, _ := specEditsBaseReads(h); len(base) != 0 {
		t.Errorf("merge base slice read from %q after an unsafe archive", base)
	}
}
