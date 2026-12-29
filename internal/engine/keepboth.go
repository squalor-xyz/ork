// SPDX-License-Identifier: GPL-3.0-or-later

package engine

import (
	"context"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strings"

	"github.com/squalor-xyz/ork/internal/runrec"
)

// keepBothInsertions keeps branch lines before base-branch lines only when
// every diff3 conflict has an empty ancestor (S716, adj 853).
func keepBothInsertions(text string) (string, bool) {
	var out strings.Builder
	state, hunks := 0, 0
	for _, line := range strings.SplitAfter(text, "\n") {
		if line == "" {
			continue
		}
		switch {
		case strings.HasPrefix(line, "<<<<<<< "):
			if state != 0 {
				return text, false
			}
			state = 1
			hunks++
		case strings.HasPrefix(line, "||||||| "):
			if state != 1 {
				return text, false
			}
			state = 2
		case strings.TrimSuffix(line, "\n") == "=======":
			if state != 2 {
				return text, false
			}
			state = 3
		case strings.HasPrefix(line, ">>>>>>> "):
			if state != 3 {
				return text, false
			}
			state = 0
		default:
			if state == 2 {
				return text, false
			}
			out.WriteString(line)
		}
	}
	if state != 0 || hunks == 0 {
		return text, false
	}
	return out.String(), true
}

// keepBothFile resolves only insert-only conflicts with all three index stages.
// For a .go file it parses the joined text first and leaves the conflict as
// git made it when the joined text does not parse.
func (e *Engine) keepBothFile(ctx context.Context, rec runrec.Record, base, f string) (bool, error) {
	W := rec.Worktree
	stages := e.unmergedStages(ctx, W, f)
	if !stages["1"] || !stages["2"] || !stages["3"] {
		return false, nil
	}
	var texts [3]string
	for i, stage := range []string{"2", "1", "3"} {
		text, err := e.gitRead(ctx, W, "show", ":"+stage+":"+f)
		if err != nil {
			return false, nil
		}
		texts[i] = text
	}
	dir, err := os.MkdirTemp(e.run.Dir(), "keepboth-")
	if err != nil {
		return false, err
	}
	defer os.RemoveAll(dir)
	paths := []string{filepath.Join(dir, "ours"), filepath.Join(dir, "ancestor"), filepath.Join(dir, "theirs")}
	for i, path := range paths {
		if err := os.WriteFile(path, []byte(texts[i]), 0o600); err != nil {
			return false, err
		}
	}
	if _, err := e.gitRead(ctx, W, "merge-file", "--diff3", "-L", rec.Branch, "-L", "merge base", "-L", base, paths[0], paths[1], paths[2]); err != nil && !hasConflictMarkers(paths[0]) {
		return false, nil
	}
	b, err := os.ReadFile(paths[0])
	if err != nil {
		return false, err
	}
	text, ok := keepBothInsertions(string(b))
	if !ok {
		return false, nil
	}
	if strings.HasSuffix(f, ".go") {
		if _, err := parser.ParseFile(token.NewFileSet(), f, text, parser.SkipObjectResolution); err != nil {
			return false, nil
		}
	}
	path := filepath.Join(W, f)
	mode := os.FileMode(0o644)
	if info, err := os.Stat(path); err == nil {
		mode = info.Mode().Perm()
	} else if !os.IsNotExist(err) {
		return false, err
	}
	if err := os.WriteFile(path, []byte(text), mode); err != nil {
		return false, err
	}
	if _, err := e.gitWrite(ctx, W, "add", "--", f); err != nil {
		return false, err
	}
	return true, nil
}
