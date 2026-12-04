// SPDX-License-Identifier: GPL-3.0-or-later

package engine

import (
	"reflect"
	"strings"
	"testing"

	"github.com/squalor-xyz/ork/internal/clitest"
)

func TestBaseOverlayImporterBrokenBySiblingChangeSaysWhy(t *testing.T) {
	listed := importerJSON("internal/x", "") + importerJSON("internal/cli", "Imports", "m/internal/x")
	h := importerHarness(t, "internal/x/x.go\x00internal/cli/c.go\x00", listed, 0,
		clitest.Reply{}, clitest.Reply{}, clitest.Reply{Exit: 1, Stderr: "internal/cli/c.go:3:2: undefined: x.New"})
	_, body, _ := overlayVetResult(t, h)
	want := []string{"- Importer `./internal/cli` of `internal/x/x.go`: does not build only because `internal/cli/c.go`, also changed on this branch, uses this file's changed API."}
	if got := importerLines(body); !reflect.DeepEqual(got, want) {
		t.Errorf("importer lines = %q, want %q", got, want)
	}
	for _, line := range importerLines(body) {
		if strings.Contains(line, "undefined") {
			t.Errorf("importer line retains vet message: %s", line)
		}
	}
}

// TestBaseOverlayImporterKeepsVetMessageForNonSibling guards against explaining
// failures in the reverted file or another package as an importer sibling call.
// ork:passes-on-base
func TestBaseOverlayImporterKeepsVetMessageForNonSibling(t *testing.T) {
	for _, tc := range []struct {
		name string
		file string
	}{
		{"reverted-file", "internal/x/x.go"},
		{"other-package", "internal/y/y.go"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			listed := importerJSON("internal/x", "") + importerJSON("internal/y", "") +
				importerJSON("internal/cli", "Imports", "m/internal/x")
			message := tc.file + ":3:2: undefined: x.New"
			h := importerHarness(t, "internal/x/x.go\x00internal/cli/c.go\x00internal/y/y.go\x00", listed, 0,
				clitest.Reply{}, clitest.Reply{}, clitest.Reply{}, clitest.Reply{Exit: 1, Stderr: message})
			_, body, _ := overlayVetResult(t, h)
			want := []string{"- Importer `./internal/cli` of `internal/x/x.go`: does not build: " + message + "."}
			if got := importerLines(body); !reflect.DeepEqual(got, want) {
				t.Errorf("importer lines = %q, want %q", got, want)
			}
		})
	}
}
