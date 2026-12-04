// SPDX-License-Identifier: GPL-3.0-or-later

package engine

import (
	"reflect"
	"testing"
)

// TestAnchorQuoteSkipsWhyLines covers S1002: an Implement line that starts
// with Why: quotes history, not an edit target, and gives no finding.
func TestAnchorQuoteSkipsWhyLines(t *testing.T) {
	const bt = "`"
	const a1 = bt + "docs/a.md:1" + bt
	const gate = bt + "The gate uses the reviewer's lineup." + bt
	why := "Why: S912's brief mapped " + a1 + " to replace " + gate + " there."
	step := "1. In " + a1 + ", replace " + gate + " with " + bt + "x" + bt + "."
	finding := "- " + a1 + " does not hold " + gate + "; it is at line 5."
	cases := []struct {
		name, body string
		want       []string
	}{
		{"why line", why, nil},
		{"indented why line", "  " + why, nil},
		{"numbered step", step, []string{finding}},
		{"why then step", why + "\n" + step, []string{finding}},
	}
	root := t.TempDir()
	writeAnchorFixture(t, root)
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := anchorQuoteFindings(root, tc.body, ""); !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("got %q\nwant %q", got, tc.want)
			}
		})
	}
}
