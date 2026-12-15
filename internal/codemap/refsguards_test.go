// SPDX-License-Identifier: GPL-3.0-or-later

package codemap

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestRefsGuardsListsEnclosingConditions(t *testing.T) {
	root := t.TempDir()
	src := `package p
func f() {
 for _, r := range runs { if n < cap { slot() }; _ = r }
 if ok {} else { slot() }
 switch kind { case "a": slot() }
}
`
	if err := os.WriteFile(filepath.Join(root, "p.go"), []byte(src), 0600); err != nil {
		t.Fatal(err)
	}
	doc, text, code := RefsValueShown(root, "", "slot", nil, "", true)
	if code != 0 {
		t.Fatalf("refs: %s", text)
	}
	want := "p.go:3  f\n    range runs\n    if n < cap\np.go:4  f\n    else of if ok\np.go:5  f\n    case \"a\"\n"
	if text != want {
		t.Errorf("text = %q, want %q", text, want)
	}
	items := doc.(refsDoc).Items
	for i, guards := range [][]string{{"range runs", "if n < cap"}, {"else of if ok"}, {`case "a"`}} {
		if !reflect.DeepEqual(items[i].Guards, guards) {
			t.Errorf("guards %d = %v, want %v", i, items[i].Guards, guards)
		}
	}
	_, plain, code := RefsValueShown(root, "", "slot", nil, "", false)
	_, old, oldCode := RefsValue(root, "slot", nil, "")
	if code != oldCode || plain != old || strings.Contains(plain, "    ") {
		t.Errorf("plain = %q, old = %q", plain, old)
	}
}

func TestRefsGuardsOtherConditions(t *testing.T) {
	root := t.TempDir()
	src := `package p
func f() {
 for i := 0; i < 3; i++ { slot() }
 select { case x := <-ch: slot(); _ = x; default: slot() }
 switch x { default: slot() }
 if slot() { }
 if ok { func() { slot() }() }
}
`
	if err := os.WriteFile(filepath.Join(root, "p.go"), []byte(src), 0600); err != nil {
		t.Fatal(err)
	}
	_, got, code := RefsValueShown(root, "", "slot", nil, "", true)
	want := "p.go:3  f\n    for i < 3\np.go:4  f\n    select case x := <-ch\np.go:4  f\n    select default\np.go:5  f\n    default\np.go:6  f\np.go:7  f\n"
	if code != 0 || got != want {
		t.Fatalf("code %d got %q want %q", code, got, want)
	}
}
