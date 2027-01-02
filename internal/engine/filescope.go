// SPDX-License-Identifier: GPL-3.0-or-later

package engine

import (
	"context"
	"encoding/json"
	"strings"

	"github.com/squalor-xyz/ork/internal/runrec"
	"github.com/squalor-xyz/ork/internal/slicercli"
)

// parsePorcelainZ reads status v1 with -z, where rename and copy records
// carry the destination first, then a separate NUL-terminated source path.
func parsePorcelainZ(out string) []string {
	records := strings.Split(out, "\x00")
	var paths []string
	for i := 0; i < len(records); i++ {
		record := records[i]
		if len(record) < 4 || record[2] != ' ' || record[:2] == "!!" {
			continue
		}
		paths = append(paths, record[3:])
		if strings.ContainsAny(record[:2], "RC") && i+1 < len(records) {
			i++
			if records[i] != "" {
				paths = append(paths, records[i])
			}
		}
	}
	return paths
}

// changedPaths reads tracked changes and untracked files in the worktree.
func (e *Engine) changedPaths(ctx context.Context, worktree string) ([]string, error) {
	out, err := e.gitRead(ctx, worktree, "status", "--porcelain=v1", "-z", "--untracked-files=all")
	if err != nil {
		return nil, err
	}
	return parsePorcelainZ(out), nil
}

// coveredByFiles reports whether path is an allowed entry or lies under a
// listed directory, with trailing slashes trimmed.
func coveredByFiles(path string, allowed []string) bool {
	for _, entry := range allowed {
		entry = strings.TrimRight(entry, "/")
		if path == entry || strings.HasPrefix(path, entry+"/") {
			return true
		}
	}
	return false
}

// touchesSliceFiles reports whether any path is covered by the slice's Files
// list. An empty list or any failed read (the slice, the prefix) reports true,
// so a failed read never stops a round.
func (e *Engine) touchesSliceFiles(ctx context.Context, rec runrec.Record, paths []string) bool {
	root, err := e.slicerRoot(ctx, rec)
	if err != nil {
		return true
	}
	raw, err := e.d.Slicer.ShowRaw(ctx, root, rec.Item)
	if err != nil {
		return true
	}
	var detail slicercli.Detail
	if json.Unmarshal(raw, &detail) != nil || len(detail.Paths) == 0 {
		return true
	}
	allowed := detail.Paths
	if prefix, err := projectPrefixWith(ctx, e.d.gitBin(), e.proj.Path); err != nil {
		return true
	} else if prefix != "" {
		joined := make([]string, len(allowed))
		for i, entry := range allowed {
			joined[i] = prefix + entry
		}
		allowed = joined
	}
	for _, path := range paths {
		if coveredByFiles(path, allowed) {
			return true
		}
	}
	return false
}

// scopeSection is advisory: unavailable scope or status never blocks a gate.
func (e *Engine) scopeSection(ctx context.Context, rec runrec.Record) *BriefSection {
	root, err := e.slicerRoot(ctx, rec)
	if err != nil {
		return nil
	}
	raw, err := e.d.Slicer.ShowRaw(ctx, root, rec.Item)
	if err != nil {
		return nil
	}
	var detail slicercli.Detail
	if json.Unmarshal(raw, &detail) != nil || len(detail.Paths) == 0 {
		return nil
	}
	changed, err := e.changedPaths(ctx, rec.Worktree)
	if err != nil {
		return nil
	}
	allowed := detail.Paths
	// S332: the item's own changelog entry is part of the slice. A config read
	// error leaves the list as it is; the section is advisory.
	if entry, on, err := e.changelogEntry(ctx, rec); err == nil && on {
		allowed = append(append([]string(nil), allowed...), entry)
	}
	// S1643: git status paths are relative to the repository root, while the Files
	// list and the changelog entry are relative to the project. A prefix read error
	// leaves the list as it is. S1975: the project's own .slicer folder under the
	// prefix is exempt too, so its tracking files are not flagged.
	if prefix, err := projectPrefixWith(ctx, e.d.gitBin(), e.proj.Path); err == nil && prefix != "" {
		joined := make([]string, len(allowed)+1)
		for i, entry := range allowed {
			joined[i] = prefix + entry
		}
		joined[len(allowed)] = prefix + ".slicer"
		allowed = joined
	}
	warnings := ScopeWarnings(changed, allowed)
	if len(warnings) == 0 {
		return nil
	}
	// S696: the marking is advisory; an unreadable comparison leaves the line plain.
	base, same := e.identicalToBase(ctx, rec.Worktree, warnings)
	lines := make([]string, len(warnings))
	for i, path := range warnings {
		lines[i] = path
		if same[path] {
			lines[i] += " (identical to " + base + ")"
		}
	}
	text := "- " + strings.Join(lines, "\n- ") +
		"\n\nThis is a warning from the Files list (adj 119); the gate decides whether each file is needed, and this warning does not fail the gate by itself."
	if len(same) > 0 {
		text += " A path marked identical has the same content as the tip of " + base + "."
	}
	return &BriefSection{Title: "Out of scope files", Body: text}
}

// identicalToBase reports which paths hold, in the worktree, the same content as
// the same path at the tip of the main checkout's branch (S696). Staged, unstaged
// and untracked content count alike. Any failed read (no base branch, a detached
// HEAD, a path absent on base, a file deleted in the worktree) leaves that path
// out of the map; nothing is returned or recorded for it.
func (e *Engine) identicalToBase(ctx context.Context, worktree string, paths []string) (string, map[string]bool) {
	out, err := e.gitRead(ctx, e.proj.Path, "symbolic-ref", "--short", "HEAD")
	base := strings.TrimSpace(out)
	if err != nil || base == "" {
		return "", nil
	}
	same := map[string]bool{}
	for _, path := range paths {
		onBase, err := e.gitRead(ctx, worktree, "rev-parse", "--verify", "-q", base+":"+path)
		if err != nil || strings.TrimSpace(onBase) == "" {
			continue
		}
		inTree, err := e.gitRead(ctx, worktree, "hash-object", "--", path)
		if err != nil || strings.TrimSpace(inTree) != strings.TrimSpace(onBase) {
			continue
		}
		same[path] = true
	}
	return base, same
}
