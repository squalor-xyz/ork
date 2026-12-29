// SPDX-License-Identifier: GPL-3.0-or-later

package daemon

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

// S2213 (adj 1463): SaveRestartPath keeps existing saved folders the new
// PATH lacks, unless drop is set.
func TestSaveRestartPath(t *testing.T) {
	join := func(parts ...string) string { return strings.Join(parts, string(filepath.ListSeparator)) }
	paths := Paths{Dir: t.TempDir()}
	newPath := join("/shell/bin", "/usr/bin")
	kept, err := SaveRestartPath(paths, newPath, false)
	if err != nil {
		t.Fatal(err)
	}
	if len(kept) != 0 {
		t.Errorf("no saved file: kept %v, want none", kept)
	}
	got, _ := startPath(paths)
	if got != newPath {
		t.Errorf("no saved file: saved %q, want %q", got, newPath)
	}
	keep1 := t.TempDir()
	keep2 := t.TempDir()
	both := t.TempDir()
	missing := filepath.Join(t.TempDir(), "missing")
	file := filepath.Join(t.TempDir(), "regular")
	if err := os.WriteFile(file, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	saved := join(keep1, missing, both, "relative/bin", keep2, file, keep1)
	if err := SaveStartPath(paths, saved); err != nil {
		t.Fatal(err)
	}
	newPath2 := join("/shell/bin", both)
	kept, err = SaveRestartPath(paths, newPath2, false)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(kept, []string{keep1, keep2}) {
		t.Errorf("kept = %v, want [%s %s]", kept, keep1, keep2)
	}
	if got, _ := startPath(paths); got != join(newPath2, keep1, keep2) {
		t.Errorf("saved = %q, want %q", got, join(newPath2, keep1, keep2))
	}
	if info, err := os.Stat(filepath.Join(paths.Dir, "daemon-path")); err != nil || info.Mode().Perm() != 0o600 {
		t.Errorf("daemon-path mode: %v, %v", info, err)
	}
	kept, err = SaveRestartPath(paths, newPath2, true)
	if err != nil {
		t.Fatal(err)
	}
	if len(kept) != 0 {
		t.Errorf("drop: kept %v, want none", kept)
	}
	if got, _ := startPath(paths); got != newPath2 {
		t.Errorf("drop: saved %q, want %q", got, newPath2)
	}
}

// S1641 (*proposed*): a daemon that is started on demand runs with the PATH of
// the last explicit `ork daemon restart`.
func TestStartExeUsesTheSavedPath(t *testing.T) {
	paths := Paths{Dir: t.TempDir()}
	environ := []string{"HOME=/h", "PATH=/usr/bin", "TOKEN=x"}

	if got := startEnv(paths, environ); !reflect.DeepEqual(got, environ) {
		t.Errorf("with no file the environment is unchanged: %v", got)
	}
	if _, ok := startPath(paths); ok {
		t.Error("startPath found a path before one was saved")
	}

	saved := t.TempDir()
	if err := SaveStartPath(paths, saved); err != nil {
		t.Fatal(err)
	}
	got, ok := startPath(paths)
	if !ok || got != saved {
		t.Errorf("startPath = %q, %v; want %q", got, ok, saved)
	}
	info, err := os.Stat(filepath.Join(paths.Dir, "daemon-path"))
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Errorf("daemon-path mode %v, want 0600", info.Mode().Perm())
	}
	want := []string{"HOME=/h", "PATH=" + saved, "TOKEN=x"}
	if got := startEnv(paths, environ); !reflect.DeepEqual(got, want) {
		t.Errorf("startEnv = %v, want %v", got, want)
	}
	if got := startEnv(paths, []string{"HOME=/h"}); !reflect.DeepEqual(got, []string{"HOME=/h", "PATH=" + saved}) {
		t.Errorf("an environment without PATH gains it: %v", got)
	}
	if environ[1] != "PATH=/usr/bin" {
		t.Errorf("startEnv changed its input: %v", environ)
	}

	// A second save replaces the first.
	other := t.TempDir()
	if err := SaveStartPath(paths, other); err != nil {
		t.Fatal(err)
	}
	if got, _ := startPath(paths); got != other {
		t.Errorf("startPath after a second save = %q, want %q", got, other)
	}
}
