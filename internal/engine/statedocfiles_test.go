// SPDX-License-Identifier: GPL-3.0-or-later

package engine

import (
	"context"
	"reflect"
	"strings"
	"testing"

	"github.com/squalor-xyz/ork/internal/clitest"
)

const stateDocWant = "- Files lists `internal/runrec/record.go` but not `docs/state.md`; a new or renamed run.json field must be documented there."

func TestStateDocFindings(t *testing.T) {
	for _, tc := range []struct {
		name, files string
		noStateDoc  bool
		want        []string
	}{
		{name: "record listed", files: "- `internal/runrec/record.go`", want: []string{stateDocWant}},
		{name: "record listed with anchor", files: "- `internal/runrec/record.go:540-560`", want: []string{stateDocWant}},
		{name: "record and other files", files: "- `internal/engine/brief.go`\n- `internal/runrec/record.go`", want: []string{stateDocWant}},
		{name: "state doc listed", files: "- `internal/runrec/record.go`\n- `docs/state.md`"},
		{name: "state doc listed with anchor", files: "- `internal/runrec/record.go`\n- `docs/state.md:10-20`"},
		{name: "no record", files: "- `internal/engine/brief.go`"},
		{name: "other record file", files: "- `internal/runrec/writer.go`"},
		{name: "no state doc under root", files: "- `internal/runrec/record.go`", noStateDoc: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			if !tc.noStateDoc {
				writeWireMethodFile(t, root, "docs/state.md", "# State\n")
			}
			raw := sectionsSliceJSON(t, "S1", [2]string{"Files", tc.files})
			if got := stateDocFindings(root, raw); !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("got %q; want %q", got, tc.want)
			}
		})
	}
}

func TestStateDocSection(t *testing.T) {
	for name, findings := range map[string]map[string][]string{"nil": nil, "empty lists": {"S1": nil}} {
		t.Run(name, func(t *testing.T) {
			if got := stateDocSection(findings); got != nil {
				t.Fatalf("empty findings: %+v", got)
			}
		})
	}
	got := stateDocSection(map[string][]string{"S2": {"- z"}, "S1": {"- x"}, "S0": nil})
	want := &BriefSection{
		Title: "Run record fields without docs/state.md",
		Body:  "- S1: x\n- S2: z\n\nIf the slice adds or renames a json field of the run record, add `docs/state.md` to Files and a step that documents it; write a `Finding:` line after the slice's Ready. This list is advisory: a slice that changes no field needs nothing.",
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %+v; want %+v", got, want)
	}
}

func TestSpecCheckBriefListsRunRecordWithoutStateDoc(t *testing.T) {
	h := newHarness(t, func(o *harnessOpts) {
		o.routesFor = func(P, W string) []clitest.Route {
			return []clitest.Route{
				{Tool: "git", Args: []string{"-C", P, "rev-parse", "HEAD"}, Stdout: "abc"},
				{Tool: "git", Args: []string{"-C", P, "rev-parse", "--show-prefix"}},
				{Tool: "git", Args: []string{"-C", P, "status", "--porcelain"}, Prefix: true},
				{Tool: "slicer", Args: []string{"log"}, Prefix: true, Stdout: `[]`},
				{Tool: "slicer", Args: []string{"show", "S10"}, Prefix: true, Stdout: sectionsSliceJSON(t, "S10",
					[2]string{"Files", "- `internal/runrec/record.go`"})},
				{Tool: "slicer", Args: []string{"show", "S11"}, Prefix: true, Stdout: specSliceJSON("S11", "eleven")},
			}
		}
	})
	writeWireMethodFile(t, h.P, "docs/state.md", "# State\n")
	var brief string
	h.runner.script = func(req Request, _ int) (Result, error) {
		brief = req.Brief
		return Result{Exit: ExitOK, Report: specReport}, nil
	}
	if _, err := RunSpecCheck(context.Background(), h.deps, specConfig(h, t)); err != nil {
		t.Fatal(err)
	}
	const heading = "\n## Run record fields without docs/state.md\n"
	if n := strings.Count(brief, heading); n != 1 {
		t.Fatalf("got %d run record sections, want 1:\n%s", n, brief)
	}
	_, body, _ := strings.Cut(brief, heading)
	body, _, _ = strings.Cut(body, "\n## ")
	if !strings.Contains(body, "- S10: Files lists `internal/runrec/record.go` but not `docs/state.md`;") {
		t.Fatalf("missing run record finding: %s", body)
	}
}
