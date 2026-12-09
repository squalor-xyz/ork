// SPDX-License-Identifier: GPL-3.0-or-later

package daemon

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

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
