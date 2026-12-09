// SPDX-License-Identifier: GPL-3.0-or-later

package engine

import (
	"path/filepath"
	"reflect"
	"testing"
)

// S1561 (*proposed*): the names a slice's Failing tests section gives.
func TestFailingTestNames(t *testing.T) {
	body := "- `TestA` (`x_test.go`, new): ...\n" +
		"- `TestB/sub case` ...\n" +
		"- `internal/cli/render_test.go`, `TestRenderCLIViews`, subtest `auto-status`\n" +
		"- `helperFn` and `TestA` again"
	got := failingTestNames(sectionsSliceJSON(t, "S1", [2]string{"Failing tests", body}))
	if want := []string{"TestA", "TestB", "TestRenderCLIViews"}; !reflect.DeepEqual(got, want) {
		t.Errorf("failingTestNames = %v, want %v", got, want)
	}
	if got := failingTestNames(sectionsSliceJSON(t, "S1", [2]string{"Files", "- `TestA`"})); got != nil {
		t.Errorf("a slice with no Failing tests section: %v, want nil", got)
	}
	if got := failingTestNames("not json"); got != nil {
		t.Errorf("unreadable slice: %v, want nil", got)
	}
}

// S1561 (*proposed*): a name is missing when no _test.go file of a Go worktree
// declares it; vendor, testdata, .git and .worktrees are not searched.
func TestMissingNamedTests(t *testing.T) {
	W := t.TempDir()
	writeFile(t, filepath.Join(W, "go.mod"), "module x\n\ngo 1.27\n")
	writeFile(t, filepath.Join(W, "a", "a_test.go"), "package a\n\nfunc TestA(t *testing.T) {}\n")
	writeFile(t, filepath.Join(W, "vendor", "v", "v_test.go"), "package v\n\nfunc TestV(t *testing.T) {}\n")
	writeFile(t, filepath.Join(W, "a", "testdata", "d_test.go"), "package d\n\nfunc TestD(t *testing.T) {}\n")
	writeFile(t, filepath.Join(W, ".git", "g_test.go"), "package g\n\nfunc TestG(t *testing.T) {}\n")
	writeFile(t, filepath.Join(W, ".worktrees", "w", "w_test.go"), "package w\n\nfunc TestW(t *testing.T) {}\n")
	writeFile(t, filepath.Join(W, "a", "notest.go"), "package a\n\nfunc TestN(t *testing.T) {}\n")
	got := missingNamedTests(W, []string{"TestA", "TestB", "TestV", "TestD", "TestG", "TestW", "TestN"})
	if want := []string{"TestB", "TestV", "TestD", "TestG", "TestW", "TestN"}; !reflect.DeepEqual(got, want) {
		t.Errorf("missingNamedTests = %v, want %v", got, want)
	}
	if got := missingNamedTests(W, nil); got != nil {
		t.Errorf("no names: %v, want nil", got)
	}
	N := t.TempDir()
	writeFile(t, filepath.Join(N, "a_test.go"), "package a\n")
	if got := missingNamedTests(N, []string{"TestA", "TestB"}); got != nil {
		t.Errorf("no go.mod: %v, want nil", got)
	}
}
