// SPDX-License-Identifier: GPL-3.0-or-later

package daemon

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/squalor-xyz/ork/internal/clitest"
	"github.com/squalor-xyz/ork/internal/engine"
	"github.com/squalor-xyz/ork/internal/slicercli"
)

// A slice fits a local implementer when it is size S, has one to three Files
// paths, and names no path under internal/engine/ or internal/daemon/ (S1933,
// Jon's decision 2026-12-15).
func TestLocalFitProblems(t *testing.T) {
	detail := func(size string, paths ...string) *slicercli.Detail {
		return &slicercli.Detail{Item: slicercli.Item{Fields: slicercli.Fields{Size: size}}, Paths: paths}
	}
	for _, tc := range []struct {
		name   string
		detail *slicercli.Detail
		want   []string
	}{
		{"size S, three paths", detail("S", "internal/cli/a.go", "internal/cli/a_test.go", "docs/guide.md"), nil},
		{"cmd is allowed", detail("S", "cmd/ork/main.go", "cmd/ork/main_test.go"), nil},
		{"size from the spec when the fields have none", &slicercli.Detail{Slice: &slicercli.Spec{Size: "S"}, Paths: []string{"internal/cli/a.go"}}, nil},
		{"size M", detail("M", "internal/cli/a.go"), []string{"size M, not S"}},
		{"no size", detail("", "internal/cli/a.go"), []string{"no size"}},
		{"four paths", detail("S", "internal/cli/a.go", "internal/cli/b.go", "internal/cli/c.go", "internal/cli/d.go"), []string{"4 Files paths, more than 3"}},
		{"no paths", detail("S"), []string{"no Files paths"}},
		{"engine and daemon paths", detail("S", "internal/engine/round.go", "internal/daemon/runs.go"), []string{"touches internal/engine/round.go, internal/daemon/runs.go"}},
		{"leading ./ is trimmed", detail("S", "./internal/daemon/runs.go"), []string{"touches internal/daemon/runs.go"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := localFitProblems(tc.detail); !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("problems: got %q, want %q", got, tc.want)
			}
		})
	}
}

// localFitDaemon is a daemon whose matrix gives S1's implementer a codex-local
// row (vendor Local), with a haiku cloud row as its alternative when cloud is
// set, and whose `slicer show S1` answers with showRoute. S1 has no children,
// so a size M local plan carves nothing.
func localFitDaemon(t *testing.T, cloud bool, showRoute clitest.Route) *Daemon {
	t.Helper()
	localLaunchers(t)
	alternative := ""
	if cloud {
		alternative = `,"alternatives":[{"agent":"Claude Code","vendor":"Claude","model":"haiku","reasoning":"high"}]`
	}
	recommend := `{"roles":[{"role":"implementer","row":{"id":"r33","agent":"codex-local","vendor":"Local","model":"qwen3.8-27b","reasoning":"low"}` + alternative + `},` +
		`{"role":"reviewer","row":{"id":"r5","agent":"Claude Code","vendor":"Claude","model":"opus","reasoning":"medium"}},` +
		`{"role":"architect","row":null,"alternatives":[]}]}`
	d, _, _ := runDaemon(t, nil,
		clitest.Route{Tool: "slicer", Args: []string{"relay-roles", "recommend"}, Prefix: true, Stdout: recommend},
		clitest.Route{Tool: "slicer", Args: []string{"relay-roles", "show"}, Prefix: true, Stdout: `{"rows":[],"rules":[]}`},
		showRoute,
		clitest.Route{Tool: "slicer", Args: []string{"list", "--parent", "S1"}, Prefix: true, Stdout: `[]`},
	)
	return d
}

// localFitRig is localFitDaemon with S1 of the given size and Files paths.
func localFitRig(t *testing.T, size string, paths []string, cloud bool) *Daemon {
	t.Helper()
	pathsJSON, err := json.Marshal(paths)
	if err != nil {
		t.Fatal(err)
	}
	show := filepath.Join(t.TempDir(), "show.json")
	body := fmt.Sprintf(`{"id":"S1","title":"T","fields":{"size":%q},"paths":%s}`, size, pathsJSON)
	if err := os.WriteFile(show, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	return localFitDaemon(t, cloud, clitest.Route{Tool: "slicer", Args: []string{"show", "S1"}, Prefix: true, File: show})
}

func TestPlanDropsLocalRowsOfASliceThatDoesNotFit(t *testing.T) {
	ctx := context.Background()
	fitting := []string{"internal/cli/a.go", "internal/cli/a_test.go"}
	t.Run("size M drops the local row and takes the cloud row", func(t *testing.T) {
		d := localFitRig(t, "M", fitting, true)
		plan, err := d.planRun(ctx, RunParams{Project: "p", Item: "S1"})
		if err != nil {
			t.Fatal(err)
		}
		chain := plan.Lineup[engine.RoleImplementer]
		if len(chain) != 1 || chain[0].Vendor != "claude" || engine.IsLocalRun(plan.Lineup) || plan.Carve {
			t.Fatalf("implementer chain: %+v, carve %v", chain, plan.Carve)
		}
		if !strings.Contains(plan.Note, "local rows dropped: S1 does not fit a local run (size M, not S)") {
			t.Fatalf("note: %q", plan.Note)
		}
	})
	t.Run("only local rows that do not fit are refused", func(t *testing.T) {
		d := localFitRig(t, "M", fitting, false)
		_, err := d.planRun(ctx, RunParams{Project: "p", Item: "S1"})
		if err == nil || !strings.Contains(err.Error(), "no cloud row") || !strings.Contains(err.Error(), "size M, not S") {
			t.Fatalf("error: %v", err)
		}
	})
	t.Run("a failed show refuses the plan", func(t *testing.T) {
		d := localFitDaemon(t, true, clitest.Route{Tool: "slicer", Args: []string{"show", "S1"}, Prefix: true, Stderr: "no such item S1", Exit: 1})
		_, err := d.planRun(ctx, RunParams{Project: "p", Item: "S1"})
		if err == nil || !strings.Contains(err.Error(), "no such item S1") {
			t.Fatalf("error: %v", err)
		}
	})
}

// ork:passes-on-base
// A slice that fits keeps its local row, and an owner's --implementer override
// is kept as given (adj 134, adj 963). A split run is not filtered. These are
// guards against the filter dropping rows it should keep.
func TestPlanKeepsLocalRowsOfASliceThatFitsAndAnOwnersOverride(t *testing.T) {
	ctx := context.Background()
	fitting := []string{"internal/cli/a.go", "internal/cli/a_test.go"}
	t.Run("size S keeps the local row before the cloud row", func(t *testing.T) {
		d := localFitRig(t, "S", fitting, true)
		plan, err := d.planRun(ctx, RunParams{Project: "p", Item: "S1"})
		if err != nil {
			t.Fatal(err)
		}
		chain := plan.Lineup[engine.RoleImplementer]
		if len(chain) != 2 || chain[0].Vendor != "codex-local" || chain[1].Vendor != "claude" {
			t.Fatalf("implementer chain: %+v", chain)
		}
		if strings.Contains(plan.Note, "local rows dropped") {
			t.Fatalf("note: %q", plan.Note)
		}
	})
	t.Run("an owner's local implementer override is kept when no cloud row is left", func(t *testing.T) {
		d := localFitRig(t, "M", fitting, false)
		plan, err := d.planRun(ctx, RunParams{Project: "p", Item: "S1", Lineup: localImplementer})
		if err != nil {
			t.Fatal(err)
		}
		chain := plan.Lineup[engine.RoleImplementer]
		if len(chain) != 1 || chain[0].Vendor != "claude-local" {
			t.Fatalf("implementer chain: %+v", chain)
		}
	})
	t.Run("a split run keeps its lead's local row without asking slicer for the slice", func(t *testing.T) {
		localLaunchers(t)
		lead := recommendation(`{"agent":"codex-local","vendor":"Local","model":"qwen3.8-27b","reasoning":"low"}`, claudeRow("opus", "medium"), "null")
		parts := recommendation(claudeRow("haiku", "medium"), claudeRow("opus", "medium"), "null")
		d, _, _ := runDaemon(t, nil, splitRoutes(lead, parts)...)
		plan := launchPlan(t, d, `{"project":"p","item":"S1","split":true}`)
		if got := plan.Lineup[engine.RoleImplementer]; len(got) != 1 || got[0].Vendor != "codex-local" {
			t.Fatalf("lead chain %+v, want the local row", got)
		}
	})
}
