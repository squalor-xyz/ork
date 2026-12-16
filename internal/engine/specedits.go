// SPDX-License-Identifier: GPL-3.0-or-later

package engine

import (
	"archive/tar"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"strings"

	"github.com/squalor-xyz/ork/internal/runrec"
	"github.com/squalor-xyz/ork/internal/slicercli"
)

// specEditsSection compares slice bodies read through slicer, in worktree order.
// resynced is the SHA-256 of the Files body ork last copied into the worktree
// (Record.FilesResynced); a Files body with that hash is not named. The notice
// is advisory: missing or unreadable specs produce no section.
func specEditsSection(worktree, main []byte, resynced string) *BriefSection {
	var work, base slicercli.Detail
	if json.Unmarshal(worktree, &work) != nil || json.Unmarshal(main, &base) != nil || work.Slice == nil || base.Slice == nil {
		return nil
	}
	pairs := func(spec *slicercli.Spec) []slicercli.Section {
		return append([]slicercli.Section{
			{Heading: "Lead", Body: strings.Join(spec.Lead, "\n")},
			{Heading: "Boundary", Body: spec.Boundary},
		}, spec.Sections...)
	}
	mainBodies := map[string]string{}
	for _, section := range pairs(base.Slice) {
		mainBodies[section.Heading] = strings.TrimSpace(section.Body)
	}
	var changed []string
	for _, section := range pairs(work.Slice) {
		// The Files body ork copied from main is not the implementer's edit (S1816).
		if section.Heading == "Files" && resynced != "" && filesSum(section.Body) == resynced {
			continue
		}
		body, exists := mainBodies[section.Heading]
		if !exists || strings.TrimSpace(section.Body) != body {
			changed = append(changed, section.Heading)
		}
	}
	if len(changed) == 0 {
		return nil
	}
	return &BriefSection{
		Title: "Spec edited on this branch",
		Body: "The implementer changed these sections of the slice on this branch: " + strings.Join(changed, ", ") + ".\n" +
			"The Slice JSON above is the current text. An earlier report may describe the old text; where they disagree, the Slice JSON wins.",
	}
}

// extractSlicerArchive writes the .slicer tree of a git archive tar under dir
// (S1020). It takes only directories and regular files named .slicer or
// .slicer/..., relative and without "..". Any other entry is an error. The pax
// global header git archive writes for a commit carries no file and is skipped.
func extractSlicerArchive(tarBytes []byte, dir string) error {
	return extractArchive(tarBytes, dir, "", func(rel string) bool {
		return rel == ".slicer" || strings.HasPrefix(rel, ".slicer/")
	})
}

// extractArchive writes the entries of a git archive tar under dir (S1020,
// S1821). Each entry name must start with prefix, the project's folder in the
// repository, and the rest, relative to it, must pass keep. Only directories and
// regular files are taken, and a name with ".." never passes a keep that checks
// the start of the name. The pax global header carries no file and is skipped.
func extractArchive(tarBytes []byte, dir, prefix string, keep func(rel string) bool) error {
	r := tar.NewReader(bytes.NewReader(tarBytes))
	for {
		hdr, err := r.Next()
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return err
		}
		if hdr.Typeflag == tar.TypeXGlobalHeader {
			continue
		}
		name := path.Clean(hdr.Name)
		rel, ok := strings.CutPrefix(name, prefix)
		if !ok || !keep(rel) {
			return fmt.Errorf("archive entry %q is outside the project's tracking state", hdr.Name)
		}
		target := filepath.Join(dir, filepath.FromSlash(rel))
		switch hdr.Typeflag {
		case tar.TypeDir:
			if err := os.MkdirAll(target, 0o700); err != nil {
				return err
			}
		case tar.TypeReg:
			if err := os.MkdirAll(filepath.Dir(target), 0o700); err != nil {
				return err
			}
			if err := writeArchiveFile(target, r); err != nil {
				return err
			}
		default:
			return fmt.Errorf("archive entry %q is not a directory or regular file", hdr.Name)
		}
	}
}

// writeArchiveFile copies one tar entry to a new file and closes it on every path.
func writeArchiveFile(target string, r io.Reader) error {
	f, err := os.OpenFile(target, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return err
	}
	if _, err := io.Copy(f, r); err != nil {
		_ = f.Close()
		return err
	}
	return f.Close()
}

// sliceAtCommit reads the run's slice as it was at commit, through slicer from
// git archive of .slicer in a temp dir that this call removes (S1020, adj 922).
func (e *Engine) sliceAtCommit(ctx context.Context, rec runrec.Record, commit string) ([]byte, error) {
	archive, err := e.gitRead(ctx, rec.Worktree, "archive", "--format=tar", commit, "--", ".slicer")
	if err != nil {
		return nil, err
	}
	parent := filepath.Join(e.run.Dir(), "tmp")
	if err := os.MkdirAll(parent, 0o700); err != nil {
		return nil, err
	}
	dir, err := os.MkdirTemp(parent, "spec-edits-")
	if err != nil {
		return nil, err
	}
	defer func() { _ = os.RemoveAll(dir) }()
	if err := extractSlicerArchive([]byte(archive), dir); err != nil {
		return nil, err
	}
	return e.d.Slicer.ShowRaw(ctx, dir, rec.Item)
}

// specEditsBriefSection compares the worktree's slice with the slice at the
// branch's merge base (S1020, adj 922). A spec edit made on main after the
// branch was cut is not the implementer's. The caller passes the merge base its
// round already read (adj 937). An empty merge base or any failed read gives no
// section and never pauses the run.
func (e *Engine) specEditsBriefSection(ctx context.Context, rec runrec.Record, worktreeJSON []byte, mergeBase string) *BriefSection {
	if mergeBase == "" {
		return nil
	}
	baseJSON, err := e.sliceAtCommit(ctx, rec, mergeBase)
	if err != nil {
		return nil
	}
	return specEditsSection(worktreeJSON, baseJSON, rec.FilesResynced)
}
