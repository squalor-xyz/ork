// SPDX-License-Identifier: GPL-3.0-or-later

package engine

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestReplySequencePrefixRouteNeedsLeadingWords(t *testing.T) {
	root := t.TempDir()
	writeReplySequenceFixture(t, root)
	const fixture = `package p
func addRoute() clitest.Route {
 return clitest.Route{Tool: "slicer", Args: []string{"add"}, Prefix: true, Seq: []clitest.Reply{{}}}
}
`
	if err := os.WriteFile(filepath.Join(root, "p/a_test.go"), []byte(fixture), 0o644); err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		name, implement string
		want            []string
	}{
		{"not leading", "Run `slicer changelog add S1 --text 'x'`.", nil},
		{"leading", "Call `slicer add Title` once more.", []string{"- `p/a_test.go:3` (`addRoute`) routes `slicer add` (Prefix, so it matches any call that starts with those words) with a fixed sequence of replies (Seq); it answers `slicer add Title` that Implement names, so one more call to that command shifts the reply each later call gets."}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			raw := sectionsSliceJSON(t, "S1", [2]string{"Files", "- `p/a.go`"}, [2]string{"Implement", c.implement})
			if got := replySequenceFindings(root, raw); !reflect.DeepEqual(got, c.want) {
				t.Fatalf("got %q\nwant %q", got, c.want)
			}
		})
	}
}
