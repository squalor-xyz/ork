// SPDX-License-Identifier: GPL-3.0-or-later

package engine

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

const addedRoleSrc = "package engine\n\nconst RoleArchitect = 1\nconst RoleReviewer = 2\nconst RoleImplementer = 3\n"

func addedRoleTestWithRows(rows string) string {
	return "package engine\n\nimport \"testing\"\n\nfunc TestBriefTempDirGrantSentences(t *testing.T) {\n\tsentence := \"grants the temp dir\"\n\t_ = sentence\n\trows := []struct {\n\t\trole string\n\t\tgrant bool\n\t}{\n" + rows + "\t}\n\t_ = rows\n}\n"
}

func TestAddedRoleFalseRows(t *testing.T) {
	pos := "\t\t{RoleArchitect, false},\n"
	keyed := "\t\t{role: RoleArchitect, grant: false},\n"
	trueRow := "\t\t{RoleArchitect, true},\n"
	other := "\t\t{RoleReviewer, false},\n"
	for _, tc := range []struct {
		name, files, implement string
		tree                   map[string]string
		want                   []string
	}{
		{name: "positional and keyed rows", files: "- `internal/engine/a.go`", implement: "1. Change it.\nAdded roles: `RoleArchitect` \"grants the temp dir\"",
			tree: map[string]string{"internal/engine/a.go": addedRoleSrc, "internal/engine/a_test.go": addedRoleTestWithRows(pos + keyed + trueRow + other)},
			want: []string{"- internal/engine/a_test.go:12: {RoleArchitect, false},", "- internal/engine/a_test.go:13: {role: RoleArchitect, grant: false},"}},
		{name: "fragment with backticks and quotes", files: "- `internal/engine/a.go`", implement: "1. Change it.\nAdded roles: `RoleArchitect` \"the `code` \"x\" sentence\"",
			tree: map[string]string{"internal/engine/a.go": addedRoleSrc, "internal/engine/a_test.go": "package engine\n\nimport \"testing\"\n\nfunc TestX(t *testing.T) {\n\t_ = \"the `code` \\\"x\\\" sentence\"\n\trows := []struct{ role string; grant bool }{\n\t\t{RoleArchitect, false},\n\t\t{code, false},\n\t}\n\t_ = rows\n}\n"},
			want: []string{"- internal/engine/a_test.go:8: {RoleArchitect, false},"}},
		{name: "no fragment function not matched", files: "- `internal/engine/a.go`", implement: "1. Change it.\nAdded roles: `RoleArchitect` \"grants the temp dir\"",
			tree: map[string]string{"internal/engine/a.go": addedRoleSrc, "internal/engine/a_test.go": "package engine\n\nimport \"testing\"\n\nfunc TestX(t *testing.T) {\n\t_ = \"unrelated\"\n\trows := []struct{ role string; grant bool }{\n\t\t{RoleArchitect, false},\n\t}\n\t_ = rows\n}\n"}},
		{name: "two roles and second line dedup", files: "- `internal/engine/a.go`", implement: "1. Change it.\nAdded roles: `RoleArchitect` `RoleReviewer` \"grants the temp dir\"\nAdded roles: `RoleReviewer` \"second sentence\"\nAdded roles: `RoleArchitect` \"grants the temp dir\"",
			tree: map[string]string{"internal/engine/a.go": addedRoleSrc, "internal/engine/a_test.go": addedRoleTestWithRows(pos+other) + "func TestSecond(t *testing.T) {\n\t_ = \"second sentence\"\n\trows := []struct{ role string; grant bool }{\n\t\t{RoleReviewer, false},\n\t}\n\t_ = rows\n}\n"},
			want: []string{"- internal/engine/a_test.go:12: {RoleArchitect, false},", "- internal/engine/a_test.go:13: {RoleReviewer, false},", "- internal/engine/a_test.go:20: {RoleReviewer, false},"}},
		{name: "line order across digit boundary", files: "- `internal/engine/a.go`", implement: "1. Change it.\nAdded roles: `RoleArchitect` \"grants the temp dir\"",
			tree: map[string]string{"internal/engine/a.go": addedRoleSrc, "internal/engine/a_test.go": "package engine\n\nimport \"testing\"\n\nfunc TestX(t *testing.T) {\n\t_ = \"grants the temp dir\"\n\trows := []struct{ role string; grant bool }{\n\t\t{RoleArchitect, false},\n\t\t{role: RoleArchitect, grant: false},\n\t\t{RoleArchitect, false},\n\t}\n\t_ = rows\n}\n"},
			want: []string{"- internal/engine/a_test.go:8: {RoleArchitect, false},", "- internal/engine/a_test.go:9: {role: RoleArchitect, grant: false},", "- internal/engine/a_test.go:10: {RoleArchitect, false},"}},
		{name: "only test file listed", files: "- `internal/engine/a_test.go`", implement: "1. Change it.\nAdded roles: `RoleArchitect` \"grants the temp dir\"",
			tree: map[string]string{"internal/engine/a_test.go": addedRoleTestWithRows(pos)},
			want: []string{"- internal/engine/a_test.go:12: {RoleArchitect, false},"}},
		{name: "no marker", files: "- `internal/engine/a.go`", implement: "1. Change it."},
		{name: "no quoted fragment", files: "- `internal/engine/a.go`", implement: "1. Change it.\nAdded roles: `RoleArchitect`"},
		{name: "no backticked role", files: "- `internal/engine/a.go`", implement: "1. Change it.\nAdded roles: RoleArchitect \"grants the temp dir\""},
		{name: "unparsable test file skipped", files: "- `internal/engine/a.go`", implement: "1. Change it.\nAdded roles: `RoleArchitect` \"grants the temp dir\"",
			tree: map[string]string{"internal/engine/a.go": addedRoleSrc, "internal/engine/a_test.go": "package engine\n\nfunc broken( {\n"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			tree := tc.tree
			if tree == nil {
				tree = map[string]string{"internal/engine/a.go": addedRoleSrc, "internal/engine/a_test.go": addedRoleTestWithRows(pos)}
			}
			for path, body := range tree {
				writeWireMethodFile(t, root, path, body)
			}
			raw := sectionsSliceJSON(t, "S1", [2]string{"Files", tc.files}, [2]string{"Implement", tc.implement})
			if got := addedRoleFalseRowFindings(root, raw); !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("got %q; want %q", got, tc.want)
			}
		})
	}
}

func TestAddedRoleFalseRowsPathOutsideCheckout(t *testing.T) {
	base := t.TempDir()
	root := filepath.Join(base, "root")
	if err := os.MkdirAll(root, 0o755); err != nil {
		t.Fatal(err)
	}
	writeWireMethodFile(t, base, "other/a_test.go", addedRoleTestWithRows("\t\t{RoleArchitect, false},\n"))
	raw := sectionsSliceJSON(t, "S1", [2]string{"Files", "- `../other/a.go`"}, [2]string{"Implement", "1. Change it.\nAdded roles: `RoleArchitect` \"grants the temp dir\""})
	if got := addedRoleFalseRowFindings(root, raw); got != nil {
		t.Fatalf("got %q; want nil", got)
	}
}

func TestSpecCheckBriefListsAddedRoleFalseRows(t *testing.T) {
	tree := map[string]string{
		"internal/engine/prose.go":      addedRoleSrc,
		"internal/engine/prose_test.go": addedRoleTestWithRows("\t\t{RoleArchitect, false},\n"),
	}
	brief := deletedSymBriefWithTree(t, tree, "- `internal/engine/prose.go`", "1. Change it.\nAdded roles: `RoleArchitect` \"grants the temp dir\"")
	const heading = "\n## Added role false rows\n"
	if n := strings.Count(brief, heading); n != 1 {
		t.Fatalf("got %d added role sections, want 1:\n%s", n, brief)
	}
	_, body, _ := strings.Cut(brief, heading)
	body, _, _ = strings.Cut(body, "\n## ")
	if !strings.Contains(body, "- S10: internal/engine/prose_test.go:12: {RoleArchitect, false},") {
		t.Fatalf("missing S10 finding: %s", body)
	}
	if strings.Contains(body, "S11") {
		t.Fatalf("S11 has a finding: %s", body)
	}
}
