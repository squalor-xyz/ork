// SPDX-License-Identifier: GPL-3.0-or-later

package engine

import (
	"context"
	"reflect"
	"strings"
	"testing"

	"github.com/squalor-xyz/ork/internal/clitest"
)

func reportSuffixWant(name string) string {
	return "- `" + name + "` is served through runReport or ReadReport, which read only names ending in .md, .log or -exit.txt (`internal/engine/report.go`, `readRunFile`); Files does not list that file."
}

func TestReportSuffixFindings(t *testing.T) {
	const other = "- `internal/engine/x.go`"
	const serve = "1. Serve `implementer-N-exit.txt` and `round.json` through runReport."
	for _, tc := range []struct {
		name, files, implement string
		want                   []string
	}{
		{name: "unlisted suffix", files: other, implement: serve, want: []string{reportSuffixWant("round.json")}},
		{name: "report.go listed", files: "- `internal/engine/report.go`", implement: serve},
		{name: "no reader", files: other, implement: "1. Serve `round.json` by hand."},
		{name: "go file and path", files: other, implement: "1. Serve `a.go` and `x/y.json` through runReport."},
		{name: "ReadReport reader", files: other, implement: "1. Serve `round.json` through ReadReport.", want: []string{reportSuffixWant("round.json")}},
		{name: "distinct names", files: other, implement: "1. Serve `round.json` through runReport.\n2. ReadReport serves `round.json` again.", want: []string{reportSuffixWant("round.json")}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			raw := sectionsSliceJSON(t, "S1", [2]string{"Files", tc.files}, [2]string{"Implement", tc.implement})
			if got := reportSuffixFindings(raw); !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("got %q; want %q", got, tc.want)
			}
		})
	}
}

func TestReportSuffixSection(t *testing.T) {
	for name, findings := range map[string]map[string][]string{"nil": nil, "empty lists": {"S1": nil}} {
		t.Run(name, func(t *testing.T) {
			if got := reportSuffixSection(findings); got != nil {
				t.Fatalf("empty findings: %+v", got)
			}
		})
	}
	got := reportSuffixSection(map[string][]string{"S2": {"- z"}, "S1": {"- x", "- y"}, "S0": nil})
	want := &BriefSection{
		Title: "Run files ReadReport refuses",
		Body:  "- S1: x\n- S1: y\n- S2: z\n\nFor each line above, write a Finding: line after the slice's Ready: add `internal/engine/report.go` to Files with a step that admits the suffix, or name the reader that serves the file. This list is advisory.",
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %+v; want %+v", got, want)
	}
}

func TestSpecCheckBriefListsRunFilesReadReportRefuses(t *testing.T) {
	h := newHarness(t, func(o *harnessOpts) {
		o.routesFor = func(P, W string) []clitest.Route {
			return []clitest.Route{
				{Tool: "git", Args: []string{"-C", P, "rev-parse", "HEAD"}, Stdout: "abc"},
				{Tool: "git", Args: []string{"-C", P, "rev-parse", "--show-prefix"}},
				{Tool: "git", Args: []string{"-C", P, "status", "--porcelain"}, Prefix: true},
				{Tool: "slicer", Args: []string{"log"}, Prefix: true, Stdout: `[]`},
				{Tool: "slicer", Args: []string{"show", "S10"}, Prefix: true, Stdout: sectionsSliceJSON(t, "S10",
					[2]string{"Files", "- `internal/x.go`"},
					[2]string{"Implement", "1. Serve `round.json` through runReport."})},
				{Tool: "slicer", Args: []string{"show", "S11"}, Prefix: true, Stdout: specSliceJSON("S11", "eleven")},
			}
		}
	})
	var brief string
	h.runner.script = func(req Request, _ int) (Result, error) {
		brief = req.Brief
		return Result{Exit: ExitOK, Report: specReport}, nil
	}
	if _, err := RunSpecCheck(context.Background(), h.deps, specConfig(h, t)); err != nil {
		t.Fatal(err)
	}
	const heading = "\n## Run files ReadReport refuses\n"
	if n := strings.Count(brief, heading); n != 1 {
		t.Fatalf("got %d run file sections, want 1:\n%s", n, brief)
	}
	_, body, _ := strings.Cut(brief, heading)
	body, _, _ = strings.Cut(body, "\n## ")
	if !strings.Contains(body, "- S10: `round.json` is served through runReport or ReadReport") {
		t.Fatalf("missing run file finding: %s", body)
	}
	if strings.Contains(body, "S11") {
		t.Fatalf("S11 has a finding: %s", body)
	}
}
