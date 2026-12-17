// SPDX-License-Identifier: GPL-3.0-or-later

package engine

import (
	"context"
	"go/scanner"
	"go/token"
	"path/filepath"
	"slices"
	"strings"

	"github.com/squalor-xyz/ork/internal/clirun"
	"github.com/squalor-xyz/ork/internal/runrec"
)

// uiTUIUnchangedTitle titles the UI round's section for a diff that changes no
// TUI render code and no TUI golden file (S1172, adj 1290). The render request
// stays as it is.
const uiTUIUnchangedTitle = "TUI views unchanged"

const uiTUIUnchangedBody = "The diff changes no TUI render code under `internal/tui` (comments and tests aside) and no file under `internal/tui/testdata/golden`, so the TUI renders should show unchanged views. A change in a package the TUI imports could still change one. The render request stays as it is."

// tuiViewsUnchanged reports whether the diff leaves the TUI views unchanged
// (S1172, adj 1290). A _test.go file does not count. A Go source under
// internal/tui counts as unchanged only when its base text and its worktree
// text hold the same tokens (sameGoTokens). Every other path under internal/tui
// is a change, and a source that cannot be read on either side is a change.
// Paths outside internal/tui do not count.
func (e *Engine) tuiViewsUnchanged(ctx context.Context, rec runrec.Record, mergeBase string, paths []string) bool {
	for _, p := range paths {
		if !strings.HasPrefix(p, "internal/tui/") || strings.HasSuffix(p, "_test.go") {
			continue
		}
		if strings.HasPrefix(p, "internal/tui/testdata/") || !strings.HasSuffix(p, ".go") {
			return false
		}
		base, err := e.gitRead(ctx, rec.Worktree, "show", mergeBase+":"+p)
		if err != nil {
			return false
		}
		src, err := clirun.ReadRegularFile(filepath.Join(rec.Worktree, filepath.FromSlash(p)))
		if err != nil || !sameGoTokens(base, string(src)) {
			return false
		}
	}
	return true
}

// sameGoTokens reports whether two Go sources hold the same tokens in order, so
// that a change to comments, blank lines or indentation alone is the same. Only
// the //go: and // +build comments are kept, since they change what is built. A
// semicolon compares by kind, so an inserted one equals a written one. A source
// that go/scanner reports an error for is never the same.
func sameGoTokens(a, b string) bool {
	ta, okA := goTokens(a)
	tb, okB := goTokens(b)
	return okA && okB && slices.Equal(ta, tb)
}

// goToken is one token of a Go source: its kind and its literal text.
type goToken struct {
	kind token.Token
	lit  string
}

// goTokens scans src with go/scanner and returns its tokens in order. ok is
// false when the scanner reports an error.
func goTokens(src string) (tokens []goToken, ok bool) {
	fset := token.NewFileSet()
	file := fset.AddFile("", fset.Base(), len(src))
	var s scanner.Scanner
	s.Init(file, []byte(src), nil, scanner.ScanComments)
	for {
		_, tok, lit := s.Scan()
		if tok == token.EOF {
			break
		}
		switch {
		case tok == token.COMMENT:
			if strings.HasPrefix(lit, "//go:") || strings.HasPrefix(lit, "// +build") {
				tokens = append(tokens, goToken{kind: tok, lit: lit})
			}
		case tok == token.SEMICOLON:
			tokens = append(tokens, goToken{kind: tok})
		default:
			tokens = append(tokens, goToken{kind: tok, lit: lit})
		}
	}
	return tokens, s.ErrorCount == 0
}
