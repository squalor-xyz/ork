// SPDX-License-Identifier: GPL-3.0-or-later

// Command fakecli is the small binary that clitest's fakes start. clitest
// builds it once per test process without the race detector, so a fake call
// does not start the large race-built test binary.
package main

import (
	"os"

	"github.com/squalor-xyz/ork/internal/clitest"
)

func main() {
	clitest.Main()
	os.Stderr.WriteString("fakecli: not started as a clitest fake\n")
	os.Exit(97)
}
