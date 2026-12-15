// SPDX-License-Identifier: GPL-3.0-or-later

package daemon

import (
	"os"
	"syscall"
	"testing"
)

func TestDeadRoleDaemonProcessProbe(t *testing.T) {
	d, _, p := runDaemon(t, nil)
	alive := d.runDeps(p).ProcessAlive
	if alive == nil {
		t.Fatal("daemon did not configure a process group probe")
	}
	pgid, err := syscall.Getpgid(os.Getpid())
	if err != nil {
		t.Fatal(err)
	}
	if !alive(pgid) {
		t.Fatal("current process group reported gone")
	}
	if alive(2147483647) {
		t.Fatal("nonexistent process group reported alive")
	}
}
