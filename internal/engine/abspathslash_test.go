// SPDX-License-Identifier: GPL-3.0-or-later

package engine

import (
	"reflect"
	"testing"
)

// TestAbsPathCommandFindingsSkipsBareSlash checks that a bare / word, a Go
// string or a template separator, is not listed as an absolute path, while a
// real absolute path outside the worktree still is (S981, S989).
func TestAbsPathCommandFindingsSkipsBareSlash(t *testing.T) {
	const root = "/home/u/proj"
	const bt = "`"
	cases := []struct {
		name string
		raw  string
		want []string
	}{
		{
			name: "go expression",
			raw:  sectionsSliceJSON(t, "S1", [2]string{"Implement", "1. Join with " + bt + `prefix + store + "/"` + bt + "."}),
		},
		{
			name: "template separator",
			raw:  sectionsSliceJSON(t, "S1", [2]string{"Implement", "1. Warn with " + bt + "{id} / Failing tests: none" + bt + "."}),
		},
		{
			name: "real path still listed",
			raw:  sectionsSliceJSON(t, "S1", [2]string{"Check", "- " + bt + "go test ./x -renders /state/r" + bt}),
			want: []string{"- " + bt + "go test ./x -renders /state/r" + bt + " holds the absolute path " + bt + "/state/r" + bt + ", outside the worktree."},
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := absPathCommandFindings(root, c.raw); !reflect.DeepEqual(got, c.want) {
				t.Fatalf("got %q\nwant %q", got, c.want)
			}
		})
	}
}
