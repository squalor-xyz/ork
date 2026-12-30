// SPDX-License-Identifier: GPL-3.0-or-later

package engine

import (
	"context"
	"testing"

	"github.com/squalor-xyz/ork/internal/clitest"
	"github.com/squalor-xyz/ork/internal/runrec"
)

func TestUntouchedFilesFailedReadKeepsTheChecks(t *testing.T) {
	h := newHarness(t, func(o *harnessOpts) {
		o.routesFor = func(P, W string) []clitest.Route {
			return []clitest.Route{
				{Tool: "slicer", Args: []string{"show", item, "--json", "--lean", "--root", W}, Exit: 1},
			}
		}
	})
	e, err := New(context.Background(), h.deps, h.cfg)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	if !e.touchesSliceFiles(context.Background(), runrec.Record{Worktree: h.W, Item: item}, []string{"internal/other/b.go"}) {
		t.Fatal("touchesSliceFiles = false after a failed show; want true")
	}
}
