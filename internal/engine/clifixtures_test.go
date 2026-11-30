// SPDX-License-Identifier: GPL-3.0-or-later

package engine

import (
	"reflect"
	"slices"
	"strings"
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

// specdraft.go is printed by the spec-draft and spec-draft-apply fixtures, so a
// change to it points the UI pass at them (S743, adj 763).
func TestCLIFixturesForSpecDraft(t *testing.T) {
	path := "internal/cli/specdraft.go"
	want := []string{"spec-draft", "spec-draft-apply"}
	if got := cliFixturesFor(path); !reflect.DeepEqual(got, want) {
		t.Fatalf("cliFixturesFor(%s) = %v, want %v", path, got, want)
	}
	body := cliFixturesSection([]string{path}).Body
	var line string
	for _, l := range strings.Split(body, "\n") {
		if strings.HasPrefix(l, "- `"+path+"`") {
			line = l
		}
	}
	if line != "- `"+path+"`: spec-draft,spec-draft-apply" {
		t.Errorf("the line for %s is %q, want it to name spec-draft,spec-draft-apply", path, line)
	}
	if strings.Contains(body, "No fixture prints this file's output") {
		t.Errorf("the section says no fixture prints %s:\n%s", path, body)
	}
}

// stats.go is printed by the stats-friction fixture, so a change to it points the
// UI pass at it instead of none (S768, adj 781).
func TestCLIFixturesForStatsFriction(t *testing.T) {
	path := "internal/cli/stats.go"
	want := []string{"stats-friction"}
	if got := cliFixturesFor(path); !reflect.DeepEqual(got, want) {
		t.Fatalf("cliFixturesFor(%s) = %v, want %v", path, got, want)
	}
	body := cliFixturesSection([]string{path}).Body
	var line string
	for _, l := range strings.Split(body, "\n") {
		if strings.HasPrefix(l, "- `"+path+"`") {
			line = l
		}
	}
	if line != "- `"+path+"`: stats-friction" {
		t.Errorf("the line for %s is %q, want it to name stats-friction", path, line)
	}
	if strings.Contains(body, "No fixture prints this file's output") {
		t.Errorf("the section says no fixture prints %s:\n%s", path, body)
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
