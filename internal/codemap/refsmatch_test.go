// SPDX-License-Identifier: GPL-3.0-or-later

package codemap

import (
	"path/filepath"
	"testing"
)

func TestRefsMatchKeepsEnclosingNames(t *testing.T) {
	root := t.TempDir()
	writeFile(t, filepath.Join(root, "a.go"), "package p\nfunc Draw() {}\nfunc UseOne() { Draw() }\nfunc UseTwo() { Draw() }\nfunc Other() { Draw() }\n")
	for _, tc := range []struct {
		match, text string
		code, items int
	}{
		{"Use", "a.go:3  UseOne\na.go:4  UseTwo\n", 0, 2},
		{"", "a.go:3  UseOne\na.go:4  UseTwo\na.go:5  Other\n", 0, 3},
		{"Nope", "no use of Draw in a name containing Nope\n", 1, 0},
		{"use", "no use of Draw in a name containing use\n", 1, 0},
	} {
		t.Run(tc.match, func(t *testing.T) {
			value, text, code := RefsValue(root, "Draw", nil, tc.match)
			if code != tc.code || text != tc.text {
				t.Fatalf("code %d text %q, want code %d text %q", code, text, tc.code, tc.text)
			}
			if tc.code != 0 {
				if value != nil {
					t.Fatalf("error value = %#v, want nil", value)
				}
				return
			}
			doc, ok := value.(refsDoc)
			if !ok || len(doc.Items) != tc.items || doc.Cut != 0 {
				t.Fatalf("doc = %#v, want %d items and no cut", value, tc.items)
			}
			for i, item := range doc.Items {
				want := []string{"UseOne", "UseTwo", "Other"}[i]
				if item.Path != "a.go" || item.Line != i+3 || item.In != want {
					t.Fatalf("item %d = %+v, want a.go:%d %s", i, item, i+3, want)
				}
			}
		})
	}
}
