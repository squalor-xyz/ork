// SPDX-License-Identifier: GPL-3.0-or-later

package engine

import (
	"context"
	"strings"
	"testing"

	"github.com/squalor-xyz/ork/internal/registry"
	"github.com/squalor-xyz/ork/internal/runrec"
)

// TestSpecCheckBriefSaysWhenTheProjectHasNoAdj checks that spec check briefs
// carry the No decision log section when the project has no adj repo, and that
// the section is absent when the project does (S1106).
func TestSpecCheckBriefSaysWhenTheProjectHasNoAdj(t *testing.T) {
	for _, adj := range []bool{false, true} {
		name := "false"
		if adj {
			name = "true"
		}
		t.Run(name, func(t *testing.T) {
			h := specHarness(t)
			h.proj.Adj = adj
			h.runner.script = func(Request, int) (Result, error) { return Result{Exit: ExitOK, Report: specReport}, nil }
			cfg := specConfig(h, t)
			cfg.Project.Adj = adj
			if _, err := RunSpecCheck(context.Background(), h.deps, cfg); err != nil {
				t.Fatal(err)
			}
			req := h.runner.requests()[0]
			hasSection := strings.Contains(req.Brief, "## No decision log")
			if hasSection != !adj {
				t.Errorf("brief has No decision log with Adj=%v, want %v", adj, !adj)
			}
			if !adj && !strings.Contains(req.Brief, noAdjBody) {
				t.Errorf("brief with Adj=false lacks %q", noAdjBody)
			}
			if adj && strings.Contains(req.Brief, noAdjBody) {
				t.Errorf("brief with Adj=true contains %q", noAdjBody)
			}
		})
	}
}

// TestSpecDraftBriefSaysWhenTheProjectHasNoAdj checks that spec draft briefs
// carry the No decision log section when the project has no adj repo, and that
// the section is absent when the project does (S1106).
func TestSpecDraftBriefSaysWhenTheProjectHasNoAdj(t *testing.T) {
	for _, adj := range []bool{false, true} {
		name := "false"
		if adj {
			name = "true"
		}
		t.Run(name, func(t *testing.T) {
			h := specHarnessStatusReads(t, nil, "", "", "?? src/a.py\n")
			h.proj.Adj = adj
			h.runner.script = func(Request, int) (Result, error) {
				return Result{Exit: ExitOK, Report: draftReport}, nil
			}
			cfg := SpecDraftConfig{Project: registry.Project{Name: "ork", Path: h.P, Adj: adj}, Item: "S10", Dir: t.TempDir(), Lineup: []runrec.LineupEntry{{Vendor: "claude", Model: "sonnet", Effort: "high"}}}
			// The tree will be reported changed; RunSpecDraft returns an error.
			// That is fine: the test inspects the request's brief.
			h.runner.script = func(req Request, _ int) (Result, error) {
				return Result{Exit: ExitOK, Report: draftReport}, nil
			}
			_, err := RunSpecDraft(context.Background(), h.deps, cfg)
			_ = err // tree change is expected
			req := h.runner.requests()[0]
			hasSection := strings.Contains(req.Brief, "## No decision log")
			if hasSection != !adj {
				t.Errorf("brief has No decision log with Adj=%v, want %v", adj, !adj)
			}
			if !adj && !strings.Contains(req.Brief, noAdjBody) {
				t.Errorf("brief with Adj=false lacks %q", noAdjBody)
			}
			if adj && strings.Contains(req.Brief, noAdjBody) {
				t.Errorf("brief with Adj=true contains %q", noAdjBody)
			}
		})
	}
}
