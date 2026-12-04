// SPDX-License-Identifier: GPL-3.0-or-later

package relayreport

import (
	"strings"
	"testing"

	"github.com/squalor-xyz/ork/internal/slicercli"
)

// TestReportHTMLSkipsOtherRowKinds checks that a row of another kind whose
// runs, rounds, state or paths key has another JSON type does not stop the
// page from rendering (S961), and that the embedded JSON still holds it.
func TestReportHTMLSkipsOtherRowKinds(t *testing.T) {
	r := runReport([]slicercli.Item{reportItem("S1", "open", "v1.2")}, nil)
	r.Rows = append(r.Rows, map[string]any{"kind": "model", "key": "model:x", "runs": "three", "rounds": "two", "state": 7, "paths": 1})
	b, err := renderReportHTML(r)
	if err != nil {
		t.Fatal(err)
	}
	page, data, _ := strings.Cut(string(b), `<script id="report-data"`)
	if !strings.Contains(page, "Title S1") {
		t.Error("visible page missing the left row Title S1")
	}
	if !strings.Contains(data, `"key":"model:x"`) {
		t.Error("embedded report JSON missing the model row")
	}
}
