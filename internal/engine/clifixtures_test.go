// SPDX-License-Identifier: GPL-3.0-or-later

package engine

import (
	"reflect"
	"slices"
	"testing"
)

func TestCLIFixturesFor(t *testing.T) {
	// A path the table maps gives its fixtures, in the table's order.
	want := []string{"status-summary", "status-summary-long", "summary-real", "summary-release-target"}
	if got := cliFixturesFor("internal/cli/status_summary.go"); !reflect.DeepEqual(got, want) {
		t.Errorf("cliFixturesFor(status_summary.go) = %v, want %v", got, want)
	}
	// Every file of the table gives exactly the fixtures that list it, in the
	// order of the table.
	table := CLIRenderFixtureFiles()
	if len(table) == 0 {
		t.Fatal("the table is empty")
	}
	for _, entry := range table {
		for _, file := range entry.Files {
			var wantNames []string
			for _, other := range table {
				if slices.Contains(other.Files, file) {
					wantNames = append(wantNames, other.Fixture)
				}
			}
			if got := cliFixturesFor(file); !reflect.DeepEqual(got, wantNames) {
				t.Errorf("cliFixturesFor(%s) = %v, want %v", file, got, wantNames)
			}
		}
	}
	// A path no fixture lists gives none.
	for _, path := range []string{"internal/cli/unmapped.go", "internal/cli/status_summary_test.go", "internal/tui/model.go", ""} {
		if got := cliFixturesFor(path); len(got) != 0 {
			t.Errorf("cliFixturesFor(%q) = %v, want none", path, got)
		}
	}
}

// The table that CLIRenderFixtureFiles returns is a copy: a caller cannot
// change the engine's table.
func TestCLIRenderFixtureFilesReturnsACopy(t *testing.T) {
	first := CLIRenderFixtureFiles()
	first[0].Fixture = "changed"
	first[0].Files[0] = "internal/cli/changed.go"
	second := CLIRenderFixtureFiles()
	if second[0].Fixture == "changed" || second[0].Files[0] == "internal/cli/changed.go" {
		t.Fatalf("a caller changed the table: %+v", second[0])
	}
}
