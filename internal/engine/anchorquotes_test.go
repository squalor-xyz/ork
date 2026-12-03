// SPDX-License-Identifier: GPL-3.0-or-later

package engine

import (
	"context"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/squalor-xyz/ork/internal/clitest"
)

func writeAnchorFixture(t *testing.T, root string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Join(root, "docs"), 0o700); err != nil {
		t.Fatal(err)
	}
	const text = "line 1\nline 2\nline 3\nline 4\nThe gate uses the reviewer's lineup.\nline 6\nA rule that\nwraps two lines.\nline 9\nline 10\n"
	if err := os.WriteFile(filepath.Join(root, "docs/a.md"), []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestAnchorQuoteFindings(t *testing.T) {
	root := t.TempDir()
	writeAnchorFixture(t, root)
	body := "1. In `docs/a.md:5`, replace `The gate uses the reviewer's lineup.` with `New.`\n" +
		"2. In `docs/a.md:3`, replace `The gate uses the reviewer's lineup.` with `New.`\n" +
		"3. In `docs/a.md:2-3`, change `No such sentence.` to `x`.\n" +
		"4. In `docs/a.md:40`, replace `line 1` with `z`.\n" +
		"5. In `docs/missing.md:3`, replace `abc` with `d`.\n" +
		"6. In `docs/a.md:3`, run `go test ./...`.\n" +
		"7. In `docs/a.md:7-8`, replace `A rule that wraps two lines.` with `x`.\n" +
		"8. In `../x.md:1`, replace `abc` with `d`.\n" +
		"9. In `docs/a.md:5-3`, replace `line 9` with `x`.\n"
	want := []string{
		"- `docs/a.md:3` does not hold `The gate uses the reviewer's lineup.`; it is at line 5.",
		"- `docs/a.md:2-3` does not hold `No such sentence.`; it is not in the file.",
		"- `docs/a.md:40` is past the end of the file, which has 10 lines.",
		"- `docs/a.md:5-3` does not hold `line 9`; it is at line 9.",
	}
	if got := anchorQuoteFindings(root, body); !reflect.DeepEqual(got, want) {
		t.Fatalf("got %q\nwant %q", got, want)
	}
}

func TestCitationAnchorsSection(t *testing.T) {
	t.Run("text", func(t *testing.T) {
		s := citationAnchorsSection(map[string][]string{"S2": {"- x"}, "S1": {"- y"}})
		if s == nil {
			t.Fatal("nil section")
		}
		if s.Title != "Citation anchors" {
			t.Errorf("title %q", s.Title)
		}
		if !strings.HasPrefix(s.Body, "- S1: y\n- S2: x\n") {
			t.Errorf("body prefix: %q", s.Body)
		}
		if !strings.Contains(s.Body, "This list is advisory") {
			t.Errorf("missing advice: %q", s.Body)
		}
	})
	t.Run("empty map", func(t *testing.T) {
		if s := citationAnchorsSection(map[string][]string{}); s != nil {
			t.Errorf("empty map: %+v", s)
		}
	})
	t.Run("empty lists", func(t *testing.T) {
		if s := citationAnchorsSection(map[string][]string{"S1": nil}); s != nil {
			t.Errorf("empty lists: %+v", s)
		}
	})
}

func anchorSpecCheckBrief(t *testing.T, implement string) string {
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
	writeAnchorFixture(t, h.P)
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

func TestSpecCheckBriefListsStaleCitationAnchors(t *testing.T) {
	t.Run("stale", func(t *testing.T) {
		brief := anchorSpecCheckBrief(t, "1. In `docs/a.md:3`, replace `The gate uses the reviewer's lineup.` with `New.`")
		_, body, found := strings.Cut(brief, "\n## Citation anchors\n")
		if !found {
			t.Fatalf("no Citation anchors section:\n%s", brief)
		}
		body, _, _ = strings.Cut(body, "\n## ")
		if !strings.Contains(body, "- S10: `docs/a.md:3` does not hold `The gate uses the reviewer's lineup.`; it is at line 5.") {
			t.Errorf("missing finding: %s", body)
		}
	})
	t.Run("current", func(t *testing.T) {
		brief := anchorSpecCheckBrief(t, "1. In `docs/a.md:5`, replace `The gate uses the reviewer's lineup.` with `New.`")
		if strings.Contains(brief, "Citation anchors") {
			t.Error("current anchor got a Citation anchors section")
		}
	})
}
