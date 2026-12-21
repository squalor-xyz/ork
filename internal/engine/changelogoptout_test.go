// SPDX-License-Identifier: GPL-3.0-or-later

package engine

import (
	"context"
	"strings"
	"testing"

	"github.com/squalor-xyz/ork/internal/clitest"
)

func TestChangelogOptOutFindings(t *testing.T) {
	for _, tc := range []struct {
		name, implement string
		on              bool
		quote           string
	}{
		{name: "entry folder on, no changelog entry", on: true, implement: "1. No changelog entry.", quote: "No changelog entry."},
		{name: "entry folder on, no changelog phrase", on: true, implement: "1. Edit the file; no changelog.", quote: "Edit the file; no changelog."},
		{name: "entry folder off", on: false, implement: "1. No changelog entry."},
		{name: "entry folder on, the implementer writes the entry", on: true, implement: "1. Write the entry with `slicer changelog add S1 --text '...'`."},
	} {
		t.Run(tc.name, func(t *testing.T) {
			raw := sectionsSliceJSON(t, "S1", [2]string{"Implement", tc.implement})
			got := changelogOptOutFindings(tc.on, raw)
			if tc.quote == "" {
				if len(got) != 0 {
					t.Fatalf("got %q; want none", got)
				}
				return
			}
			if len(got) != 1 || !strings.Contains(got[0], tc.quote) {
				t.Fatalf("got %q; want one finding quoting %q", got, tc.quote)
			}
		})
	}
}

func TestSpecCheckBriefListsChangelogOptOut(t *testing.T) {
	for _, tc := range []struct {
		name, config string
		listed       bool
	}{
		{name: "entry folder on", config: `{"changelog_path":"CHANGELOG.md","changelog_entries_dir":"landed-changed"}`, listed: true},
		{name: "entry folder off", config: `{"changelog_path":"","changelog_entries_dir":"landed-changed"}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := newHarness(t, func(o *harnessOpts) {
				o.routesFor = func(P, W string) []clitest.Route {
					return []clitest.Route{
						{Tool: "git", Args: []string{"-C", P, "rev-parse", "HEAD"}, Stdout: "abc"},
						{Tool: "git", Args: []string{"-C", P, "rev-parse", "--show-prefix"}},
						{Tool: "git", Args: []string{"-C", P, "status", "--porcelain"}, Prefix: true},
						{Tool: "slicer", Args: []string{"log"}, Prefix: true, Stdout: `[]`},
						{Tool: "slicer", Args: []string{"show", "S10"}, Prefix: true, Stdout: sectionsSliceJSON(t, "S10",
							[2]string{"Implement", "1. No changelog entry."})},
						{Tool: "slicer", Args: []string{"show", "S11"}, Prefix: true, Stdout: specSliceJSON("S11", "eleven")},
						{Tool: "slicer", Args: []string{"config", "--json", "--root", P}, Stdout: tc.config},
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
			body, ok := briefSection(brief, "Changelog entry required")
			if ok != tc.listed {
				t.Fatalf("section present = %v; want %v:\n%s", ok, tc.listed, brief)
			}
			if tc.listed && (!strings.Contains(body, "S10: ") || !strings.Contains(body, "No changelog entry.")) {
				t.Fatalf("section lacks S10 or the line: %s", body)
			}
		})
	}
}
