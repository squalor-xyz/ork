// SPDX-License-Identifier: GPL-3.0-or-later

package engine

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestTUIFixtureNames(t *testing.T) {
	const rows = `package tui

var flagCases = []struct{ name string }{
	{name: "flag-case"},
}

func renderViews() []renderView {
	return []renderView{
		{name: "a", build: buildA},
		{name: "b", general: true, build: func(t *testing.T) *Model { return nil }},
	}
}
`
	cases := []struct {
		name string
		src  string // "" writes no file
		want []string
	}{
		{name: "names in order", src: rows, want: []string{"a", "b"}},
		{name: "no file", want: nil},
		{name: "does not parse", src: "package tui\n\nfunc renderViews() []renderView {", want: nil},
		{name: "no renderViews", src: "package tui\n\nfunc other() {}\n", want: nil},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			w := t.TempDir()
			if tc.src != "" {
				dir := filepath.Join(w, "internal", "tui")
				if err := os.MkdirAll(dir, 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(filepath.Join(dir, "render_views_test.go"), []byte(tc.src), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			if got := tuiFixtureNames(w); !slices.Equal(got, tc.want) {
				t.Errorf("tuiFixtureNames = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestTUIFixturesSectionFlagsAddedOutput(t *testing.T) {
	added := map[string][]string{"internal/tui/model.go": {"rebuild pending: hold released"}}
	fixtures := []string{"rebuild-building", "rebuild-draining"}
	sec := tuiFixturesSection(tuiChange{Added: added}, fixtures)
	if sec == nil {
		t.Fatal("no section for added output that no fixture shows")
	}
	if sec.Title != uiTUIFixturesTitle {
		t.Errorf("title = %q, want %q", sec.Title, uiTUIFixturesTitle)
	}
	for _, want := range []string{`"rebuild pending: hold released"`, "`internal/tui/model.go`", "rebuild-building,rebuild-draining", "leaves `internal/tui/render_views_test.go` unchanged"} {
		if !strings.Contains(sec.Body, want) {
			t.Errorf("body lacks %q:\n%s", want, sec.Body)
		}
	}
	if got := tuiFixturesSection(tuiChange{Added: added, RenderViewsChanged: true}, fixtures); got != nil {
		t.Errorf("section when render_views_test.go changed:\n%s", got.Body)
	}
	if got := tuiFixturesSection(tuiChange{}, fixtures); got != nil {
		t.Errorf("section when no output was added:\n%s", got.Body)
	}
}
