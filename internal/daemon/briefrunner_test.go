// SPDX-License-Identifier: GPL-3.0-or-later

package daemon

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/squalor-xyz/ork/internal/agent/claude"
	"github.com/squalor-xyz/ork/internal/agent/codex"
	"github.com/squalor-xyz/ork/internal/engine"
)

// runnerGrant is what a runner did with one request, read from the vendor spec
// it built. codex.Spec has no write directory or temp write, so on Codex those
// two stay empty.
type runnerGrant struct {
	dir      string // Spec.Dir, the directory the vendor process starts in
	writeDir string // claude.Spec.WriteDir
	writeTMP bool   // claude.Spec.WriteTMP
}

// briefRunnerClaims pairs each brief sentence about a runner grant with what
// the runner does when it grants it. The runner's condition is observed here,
// never copied. A new brief sentence about a runner grant gets a row here.
var briefRunnerClaims = []struct {
	sentence string
	granted  func(engine.Request, runnerGrant) bool
}{
	{"The UI renders directory", func(req engine.Request, g runnerGrant) bool {
		if strings.HasPrefix(req.Vendor, "codex") {
			return g.dir == filepath.Join(req.TempDir, "renders")
		}
		return g.writeDir != ""
	}},
	{"This run starts in your renders directory", func(req engine.Request, g runnerGrant) bool {
		return g.dir == filepath.Join(req.TempDir, "renders")
	}},
	// S2170: a read-only Codex reviewer or gate starts in its temp directory.
	{"This run starts in its temp directory", func(req engine.Request, g runnerGrant) bool {
		return req.TempDir != "" && g.dir == req.TempDir
	}},
	{"You may create and change files only under your temp directory", func(req engine.Request, g runnerGrant) bool {
		return req.TempDir != "" && g.dir == req.TempDir
	}},
	{"You may create and change files under your temp directory with Edit or Write", func(_ engine.Request, g runnerGrant) bool {
		return g.writeTMP
	}},
	{"The only files you may write are scratch files in", func(req engine.Request, g runnerGrant) bool {
		return (req.Role == engine.RoleSpecCheck || req.Role == engine.RoleSpecDraft) && g.writeTMP
	}},
	// Only the cloud pass is told its allowed forms (S416).
	{"; Edit and Write under ", func(req engine.Request, g runnerGrant) bool {
		return req.Vendor == "claude" && g.writeDir != ""
	}},
}

func TestBriefClaimsMatchWhatTheRunnerGrants(t *testing.T) {
	roles := []string{engine.RoleImplementer, engine.RolePart, engine.RoleReviewer, engine.RoleGate,
		engine.RoleArchitect, engine.RoleUI, engine.RoleSpecCheck, engine.RoleSpecDraft}
	for _, role := range roles {
		for _, vendor := range []string{"claude", "claude-local", "codex", "codex-local"} {
			for _, readOnly := range []bool{true, false} {
				for _, processTemp := range []string{"set", "empty"} {
					name := fmt.Sprintf("role=%s/vendor=%s/readonly=%t/tmpdir=%s", role, vendor, readOnly, processTemp)
					t.Run(name, func(t *testing.T) {
						root := t.TempDir()
						req := engine.Request{Role: role, Vendor: vendor, ReadOnly: readOnly,
							Worktree: filepath.Join(root, "worktree"), TempDir: filepath.Join(root, "assets"),
							ReportPath: filepath.Join(root, "report.md")}
						if processTemp == "set" {
							req.TMPDir = filepath.Join(root, "tmp")
						}
						// The local Claude runner and the Codex UI pass write under
						// the run temp directory.
						if err := os.Mkdir(req.TempDir, 0o700); err != nil {
							t.Fatal(err)
						}
						brief, err := engine.BuildBrief(engine.BriefInput{Role: role, Vendor: vendor, ReadOnly: readOnly,
							SliceID: "S01", SliceJSON: `{"id":"S01"}`, Worktree: req.Worktree,
							TempDir: req.TempDir, TMPDir: req.TMPDir, ReportPath: req.ReportPath})
						if err != nil {
							t.Fatal(err)
						}
						req.Brief = brief
						var got runnerGrant
						var runner engine.Runner = claudeRunner{env: []string{}, round: func(_ context.Context, s claude.Spec) (claude.Round, error) {
							got = runnerGrant{dir: s.Dir, writeDir: s.WriteDir, writeTMP: s.WriteTMP}
							return claude.Round{Class: claude.ClassOK}, nil
						}}
						if strings.HasPrefix(vendor, "codex") {
							runner = codexRunner{env: []string{}, round: func(_ context.Context, s codex.Spec) (codex.Round, error) {
								got = runnerGrant{dir: s.Dir}
								return codex.Round{Exit: codex.ExitOK}, nil
							}}
						}
						if _, err := runner.Run(context.Background(), req); err != nil {
							t.Fatal(err)
						}
						for _, claim := range briefRunnerClaims {
							said, granted := strings.Contains(brief, claim.sentence), claim.granted(req, got)
							if said != granted {
								t.Errorf("role=%s vendor=%s readonly=%t tmpdir=%s sentence %q: in the brief %t, runner grants it %t",
									role, vendor, readOnly, processTemp, claim.sentence, said, granted)
							}
						}
					})
				}
			}
		}
	}
}
