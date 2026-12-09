// SPDX-License-Identifier: GPL-3.0-or-later

package engine

import (
	"context"
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"github.com/squalor-xyz/ork/internal/clitest"
)

func TestVendorCommandLines(t *testing.T) {
	body := "1. Run `claude-local --help` and record the variable.\n" +
		"  2. Count tokens with `claude -p \"Reply with one word: ok\"`.  \n" +
		"\n" +
		"3. Keep `codex exec -s read-only` as it is.\n" +
		"4. Run `go test ./...`.\n" +
		"5. The `claudeEnv` helper is unchanged.\n" +
		"6. Neither `codexArgs` nor `grokfmt` is touched.\n" +
		"7. Try `grok-local --version`.\n" +
		"8. Name `codex-local` here.\n"
	got := vendorCommandLines(body)
	want := []string{
		"1. Run `claude-local --help` and record the variable.",
		"2. Count tokens with `claude -p \"Reply with one word: ok\"`.",
		"3. Keep `codex exec -s read-only` as it is.",
		"7. Try `grok-local --version`.",
		"8. Name `codex-local` here.",
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %q\nwant %q", got, want)
	}
}

const vendorStepsAdvice = "These Implement lines name a vendor CLI command. The implementer's allowlist cannot run vendor CLIs (adj 851, adj 871). For each line, decide whether the step must run the command. If it must, the slice is not ready: ask that the orchestrator run the command outside the role and save its output under testdata/ or in the slice, and that the step read the saved output instead. A line that only names the command is fine. This list is advisory."

func TestVendorStepsSectionText(t *testing.T) {
	s := vendorStepsSection(map[string][]string{
		"S2": {"1. Run `claude-local --help`."},
		"S1": {"2. `codex --version`"},
	})
	if s == nil {
		t.Fatal("nil section")
	}
	if s.Title != "Vendor CLI steps" {
		t.Errorf("title %q", s.Title)
	}
	want := "- S1: 2. `codex --version`\n- S2: 1. Run `claude-local --help`.\n\n" + vendorStepsAdvice
	if s.Body != want {
		t.Errorf("body %q\nwant %q", s.Body, want)
	}
	if s := vendorStepsSection(map[string][]string{}); s != nil {
		t.Errorf("empty map: %+v", s)
	}
	if s := vendorStepsSection(map[string][]string{"S1": nil}); s != nil {
		t.Errorf("empty lists: %+v", s)
	}
}

func implementSliceJSON(t *testing.T, id, implement string) string {
	t.Helper()
	b, err := json.Marshal(map[string]any{
		"id": id, "title": "T" + id, "status": "ready",
		"slice": map[string]any{
			"id": id, "title": "T" + id, "size": "M",
			"sections": []map[string]string{{"heading": "Why", "body": "why"}, {"heading": "Implement", "body": implement}},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func vendorSpecCheckBrief(t *testing.T, implement string) string {
	t.Helper()
	h := newHarness(t, func(o *harnessOpts) {
		o.routesFor = func(P, W string) []clitest.Route {
			return []clitest.Route{
				{Tool: "git", Args: []string{"-C", P, "rev-parse", "HEAD"}, Stdout: "abc"},
				{Tool: "git", Args: []string{"-C", P, "rev-parse", "--show-prefix"}},
				{Tool: "git", Args: []string{"-C", P, "status", "--porcelain"}, Prefix: true},
				{Tool: "slicer", Args: []string{"show", "S10"}, Prefix: true, Stdout: implementSliceJSON(t, "S10", implement)},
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
	return brief
}

func TestSpecCheckBriefListsVendorCLISteps(t *testing.T) {
	line := "1. Run `claude-local --help`."
	brief := vendorSpecCheckBrief(t, line+"\n2. Run `go test ./...`.")
	_, body, found := strings.Cut(brief, "\n## Vendor CLI steps\n")
	if !found {
		t.Fatalf("no Vendor CLI steps section:\n%s", brief)
	}
	body, _, _ = strings.Cut(body, "\n## ")
	if !strings.Contains(body, "- S10: "+line+"\n") {
		t.Errorf("section lacks the line: %s", body)
	}
	if strings.Contains(body, "go test") || strings.Contains(body, "S11") {
		t.Errorf("section lists a line that names no vendor command: %s", body)
	}
	if brief := vendorSpecCheckBrief(t, "1. Run `go test ./...`."); strings.Contains(brief, "Vendor CLI steps") {
		t.Errorf("a slice with no vendor line got the section")
	}
}

func TestSpecDraftBriefListsVendorCLISteps(t *testing.T) {
	raw := implementSliceJSON(t, "S10", "1. Check `codex --version` output.")
	brief := runSpecDraftBrief(t, specDraftBriefHarness(t, raw, false, nil))
	if !strings.Contains(brief, "\n## Vendor CLI steps\n") || !strings.Contains(brief, "- S10: 1. Check `codex --version` output.\n") {
		t.Fatalf("spec draft brief lacks the Vendor CLI steps section:\n%s", brief)
	}
	if brief := runSpecDraftBrief(t, specDraftBriefHarness(t, implementSliceJSON(t, "S10", "1. Run `go test ./...`."), false, nil)); strings.Contains(brief, "Vendor CLI steps") {
		t.Error("a draft with no vendor line got the section")
	}

	h := specHarnessRoutes(t, []clitest.Route{{Tool: "slicer", Args: []string{"show", "S10"}, Prefix: true, Stdout: raw}}, nil, "")
	h.runner.script = carveScript(carveReport)
	if _, err := RunCarve(context.Background(), h.deps, carveConfig(h, t)); err != nil {
		t.Fatal(err)
	}
	reqs := h.runner.requests()
	if len(reqs) != 1 {
		t.Fatalf("carve requests %+v", reqs)
	}
	if !strings.Contains(reqs[0].Brief, "codex --version") {
		t.Fatal("carve brief does not hold the slice with the vendor line")
	}
	if strings.Contains(reqs[0].Brief, "Vendor CLI steps") {
		t.Error("the carve brief got a Vendor CLI steps section")
	}
}
