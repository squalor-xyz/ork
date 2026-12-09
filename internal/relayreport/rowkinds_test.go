// SPDX-License-Identifier: GPL-3.0-or-later

package relayreport

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/squalor-xyz/ork/internal/slicercli"
)

// TestReportHTMLSkipsOtherRowKinds checks that a row of another kind whose
// runs, rounds, state or paths key has another JSON type does not stop the
// page from rendering (S961), and that the data file still holds it.
//
// ork:passes-on-base
func TestReportHTMLSkipsOtherRowKinds(t *testing.T) {
	r := runReport([]slicercli.Item{reportItem("S1", "open", "v1.2")}, nil)
	r.Rows = append(r.Rows, map[string]any{"kind": "other_kind", "key": "other_kind:x", "runs": "three", "rounds": "two", "state": 7, "paths": 1})
	dir := t.TempDir()
	if _, err := Write(dir, r, true); err != nil {
		t.Fatal(err)
	}
	page, err := os.ReadFile(filepath.Join(dir, "relay-report.html"))
	if err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(dir, "relay-report.json"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(page), "Title S1") {
		t.Error("visible page missing the left row Title S1")
	}
	if !strings.Contains(string(data), `"key": "other_kind:x"`) {
		t.Error("report JSON missing the other_kind row")
	}
}
