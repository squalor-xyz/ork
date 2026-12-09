// SPDX-License-Identifier: GPL-3.0-or-later

package engine

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/squalor-xyz/ork/internal/clitest"
)

// TestImplementAnchorsBehindFiles covers S926, including parser guards.
func TestImplementAnchorsBehindFiles(t *testing.T) {
	const files = "- `a/x.go:133-155` (`absBrief`, the pattern)\n- `a/y.go:10-20` (`other`)"
	const stale = "1. Reuse `absBrief` (`a/x.go:116-138`)."
	const finding = "- Implement cites `a/x.go:116-138` for `absBrief`; the Files line has `a/x.go:133-155`."
	cases := []struct {
		name, implement, files string
		want                   []string
	}{
		{"stale", stale, files, []string{finding}},
		{"contained", "1. In `absBrief` (`a/x.go:140-150`), add a case.", files, nil},
		{"equal", "1. In `absBrief` (`a/x.go:133-155`), add a case.", files, nil},
		{"no name", "1. In `a/x.go:116-138`, add a case.", files, nil},
		{"other path", "1. Copy `other` (`a/x.go:1-5`).", files, nil},
		{"no anchor", stale, "- `a/x.go` (`absBrief`)", nil},
		{"no symbol", stale, "- `a/x.go:133-155`", nil},
		{"not bullet", stale, "See `a/x.go:133-155` (`absBrief`)", nil},
		{"not first span", stale, "- `note` `a/x.go:133-155` (`absBrief`)", nil},
		{"leading text", stale, "- a sufficiently long prefix before `a/x.go:133-155` (`absBrief`)", nil},
		{"ambiguous", stale, files + "\n- `a/x.go:1-5` (`absBrief`)\n" + files, nil},
		{"same duplicate", stale, files + "\n" + files, []string{finding}},
		{"later identifier", stale, " * `a/x.go:133-155` (`not a name`, `absBrief`)", []string{finding}},
		{"one per anchor", "`absBrief` `alias` `a/x.go:116-138`", files + "\n+ `a/x.go:133-155` (`alias`)", []string{finding}},
		{"ordered anchors", stale + "\n`absBrief` `a/x.go:1`", files, []string{finding, "- Implement cites `a/x.go:1` for `absBrief`; the Files line has `a/x.go:133-155`."}},
		{"single line", "`absBrief` `a/x.go:1`", "- `a/x.go:2` (`absBrief`)", []string{"- Implement cites `a/x.go:1` for `absBrief`; the Files line has `a/x.go:2`."}},
		{"end outside", "`absBrief` `a/x.go:140-160`", files, []string{"- Implement cites `a/x.go:140-160` for `absBrief`; the Files line has `a/x.go:133-155`."}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := implementFilesMismatches(tc.implement, tc.files); !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("got %q; want %q", got, tc.want)
			}
		})
	}
}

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
	if got := anchorQuoteFindings(root, body, ""); !reflect.DeepEqual(got, want) {
		t.Fatalf("got %q\nwant %q", got, want)
	}
}

// TestAnchorQuoteLineFindings (S1066): a double-quoted text followed by its
// own line number is checked against the last file path named before it.
func TestAnchorQuoteLineFindings(t *testing.T) {
	dir := t.TempDir()
	root := filepath.Join(dir, "root")
	writeAnchorFixture(t, root)
	if err := os.WriteFile(filepath.Join(dir, "out.md"), []byte("out\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	const moved = "- `docs/a.md:3` does not hold `gate uses`; it is at line 5."
	const wraps = "- `docs/a.md:1-2` does not hold `A rule that wraps two lines.`; it is at lines 7-8."
	cases := []struct {
		name, body, files string
		want              []string
	}{
		{"moved", "1. In `docs/a.md` change \"gate uses\" (line 3) and \"line 9\" (line 2).", "",
			[]string{moved, "- `docs/a.md:2` does not hold `line 9`; it is at line 9."}},
		{"lines range", "1. In `docs/a.md` change \"A rule that wraps two lines.\" (lines 1-2).", "", []string{wraps}},
		{"line range", "1. In `docs/a.md` change \"A rule that wraps two lines.\" (line 1-2).", "", []string{wraps}},
		{"current", "1. In `docs/a.md` change \"gate uses\" (line 5) and \"A rule that wraps two lines.\" (lines 7-8).", "", nil},
		{"symbol between", "1. In `docs/a.md` raise `maxRenderBytes` and change \"gate uses\" (line 3).", "", []string{moved}},
		{"directory between", "1. In `docs/a.md` under `docs` change \"gate uses\" (line 3).", "", []string{moved}},
		{"outside between", "1. In `docs/a.md` and `../out.md` change \"gate uses\" (line 3).", "", []string{moved}},
		{"last file wins", "1. After `../out.md` and `docs/b.md`, in `docs/a.md` change \"gate uses\" (line 3).", "", []string{moved}},
		{"anchor as path", "1. In `docs/a.md:9` change \"gate uses\" (line 3).", "", []string{moved}},
		{"range anchor as path", "1. In `docs/a.md:8-9` change \"gate uses\" (line 3).", "", []string{moved}},
		{"path after", "1. Change \"gate uses\" (line 3) in `docs/a.md`.", "", nil},
		{"no file path", "1. In `maxRenderBytes` change \"gate uses\" (line 3).", "", nil},
		// With no path before it, the outer quote must not hide the anchor
		// written inside it.
		{"no path adds nothing", "1. Write \"in `docs/a.md:3`, replace `gate uses` here\" (line 2).", "", []string{moved}},
		// A quoted text is not a named record: only its first line is given.
		{"on two lines", "1. In `docs/b.md` change \"same\" (line 1).", "",
			[]string{"- `docs/b.md:1` does not hold `same`; it is at line 2."}},
		{"why", "Why: `docs/a.md` held \"gate uses\" (line 3).", "", nil},
		{"backticks", "1. In `docs/a.md` change `gate uses` (line 3).", "", nil},
		{"files line", "1. In `docs/a.md` change \"gate uses\" (line 3).", "- `docs/a.md:3`",
			[]string{moved + " The Files line `docs/a.md:3` has the same anchor."}},
	}
	if err := os.WriteFile(filepath.Join(root, "docs/b.md"), []byte("p1\nsame\nsame\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := anchorQuoteFindings(root, tc.body, tc.files); !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("got %q\nwant %q", got, tc.want)
			}
		})
	}
}

// TestAnchorQuoteLineNotClaimedByEarlierAnchor (S1066): an anchor before a
// quote that has its own line number does not claim that quote.
func TestAnchorQuoteLineNotClaimedByEarlierAnchor(t *testing.T) {
	root := t.TempDir()
	writeAnchorFixture(t, root)
	if got := anchorQuoteFindings(root, "1. In `docs/a.md:3`, replace \"gate uses\" (line 5).", ""); got != nil {
		t.Fatalf("got %q; want none", got)
	}
}

func TestAnchorFindingNamesTheLineThatHoldsTheText(t *testing.T) {
	root := t.TempDir()
	writeAnchorFixture(t, root)
	if err := os.WriteFile(filepath.Join(root, "docs/d.md"), []byte("p1\np2\np3\np4\np5\nThe S891 rule.\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	want := []string{"- `docs/d.md:1-4` does not hold `S891`; it is at line 6."}
	if got := anchorQuoteFindings(root, "1. In `docs/d.md:1-4`, change the S891 paragraph.\n", ""); !reflect.DeepEqual(got, want) {
		t.Fatalf("got %q\nwant %q", got, want)
	}
}

func TestAnchorFindingGivesARangeForTextOverTwoLines(t *testing.T) {
	root := t.TempDir()
	writeAnchorFixture(t, root)
	want := []string{"- `docs/a.md:1-3` does not hold `A rule that wraps two lines.`; it is at lines 7-8."}
	if got := anchorQuoteFindings(root, "1. In `docs/a.md:1-3`, replace `A rule that wraps two lines.` with `x`.\n", ""); !reflect.DeepEqual(got, want) {
		t.Fatalf("got %q\nwant %q", got, want)
	}
}

func TestAnchorFindingListsEachLineOfANamedRecord(t *testing.T) {
	cases := []struct {
		name, path, text, body, want string
	}{
		{"two lines", "docs/n.md", "p1\np2\nsee S510 here.\np4\np5\n*Proposed (S510):* rule.\np7\n",
			"1. In `docs/n.md:1-2`, change the S510 paragraph.\n",
			"- `docs/n.md:1-2` does not hold `S510`; it is on lines 3 and 6."},
		{"whole word", "docs/w.md", "a\nS510 x\nS51 y\n",
			"1. In `docs/w.md:1`, change the S51 paragraph.\n",
			"- `docs/w.md:1` does not hold `S51`; it is at line 3."},
		{"capped", "docs/m.md", "x\nS7\nS7\nS7\nS7\nS7\nS7\nS7\n",
			"1. In `docs/m.md:1`, change the S7 paragraph.\n",
			"- `docs/m.md:1` does not hold `S7`; it is on lines 2, 3, 4, 5, 6 and 2 more."},
		{"three lines", "docs/n.md", "x\nS7\nS7\nS7\n",
			"1. In `docs/n.md:1`, change the S7 paragraph.\n",
			"- `docs/n.md:1` does not hold `S7`; it is on lines 2, 3 and 4."},
		{"five lines", "docs/n.md", "x\nS7\nS7\nS7\nS7\nS7\n",
			"1. In `docs/n.md:1`, change the S7 paragraph.\n",
			"- `docs/n.md:1` does not hold `S7`; it is on lines 2, 3, 4, 5 and 6."},
		{"letter and digit boundaries", "docs/n.md", "x\nAS51\nS51x\néS51\nS51٢\n(S51)\n",
			"1. In `docs/n.md:1`, change the S51 paragraph.\n",
			"- `docs/n.md:1` does not hold `S51`; it is at line 6."},
		{"fallback", "docs/n.md", "x\ny\nS510\n",
			"1. In `docs/n.md:1-2`, change the S51 paragraph.\n",
			"- `docs/n.md:1-2` does not hold `S51`; it is at line 3."},
		{"quoted token", "docs/n.md", "x\ny\nS510\nS51\n",
			"1. In `docs/n.md:1-2`, replace `S51` with `x`.\n",
			"- `docs/n.md:1-2` does not hold `S51`; it is at line 3."},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			writeAnchorFixture(t, root)
			if err := os.WriteFile(filepath.Join(root, tc.path), []byte(tc.text), 0o600); err != nil {
				t.Fatal(err)
			}
			if got := anchorQuoteFindings(root, tc.body, ""); !reflect.DeepEqual(got, []string{tc.want}) {
				t.Fatalf("got %q\nwant %q", got, tc.want)
			}
		})
	}
}

// writeAnchorFixtureB writes docs/b.md for the S891 tests.
func writeAnchorFixtureB(t *testing.T, root string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Join(root, "docs"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "docs/b.md"), []byte("p1\np2\np3\np4\np5\nThe S697 rule says x.\np7\n"), 0o600); err != nil {
		t.Fatal(err)
	}
}

const anchorParagraphCase = "3. `docs/b.md` (the rule paragraph at 2-3): add after the S697 sentence: `z`."

func TestAnchorQuoteFindingsWiderForms(t *testing.T) {
	root := t.TempDir()
	writeAnchorFixtureB(t, root)
	body := "1. In `docs/b.md:3`, add after `The S697 rule says x.` the line `y`.\n" +
		"2. In `docs/b.md:6`, add before `The S697 rule says x.` a line.\n" +
		anchorParagraphCase + "\n" +
		"4. `docs/b.md` (the rule paragraph at 5-7): add after the S697 sentence.\n" +
		"5. `docs/b.md` (adj 878): add after the S697 sentence.\n" +
		"6. `docs/b.md` (line 2): replace `p7` with `q`.\n" +
		"7. In `docs/b.md:4`, change the adj 878 paragraph.\n"
	want := []string{
		"- `docs/b.md:3` does not hold `The S697 rule says x.`; it is at line 6.",
		"- `docs/b.md:2-3` does not hold `S697`; it is at line 6.",
		"- `docs/b.md:2` does not hold `p7`; it is at line 7.",
		"- `docs/b.md:4` does not hold `adj 878`; it is not in the file.",
	}
	if got := anchorQuoteFindings(root, body, ""); !reflect.DeepEqual(got, want) {
		t.Fatalf("got %q\nwant %q", got, want)
	}
}

// TestAnchorQuoteFindingsDoubleQuotedText (S920): a step that names its
// edited text in double quotes is checked against that text, not a later
// backticked word on the same line.
func TestAnchorQuoteFindingsDoubleQuotedText(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "docs"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "docs/c.md"), []byte("p1\np2\nholding `Ready` or one question;\np4\nthe word `Ready` again\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		name, body string
		want       []string
	}{
		{"held", "1. `docs/c.md:3`: after \"holding `Ready` or one question;\" add \"x\".", nil},
		{"later span", "2. `docs/c.md:1`: after \"holding `Ready` or one question;\" add \"x\", then see after `Ready` later.",
			[]string{"- `docs/c.md:1` does not hold `holding `Ready` or one question;`; it is at line 3."}},
		{"replace double", "3. `docs/c.md:1`: replace \"p4\" with \"q\".",
			[]string{"- `docs/c.md:1` does not hold `p4`; it is at line 4."}},
		{"replace backtick", "4. `docs/c.md:1`: replace `p2` with \"q\".",
			[]string{"- `docs/c.md:1` does not hold `p2`; it is at line 2."}},
	}
	for _, tc := range cases {
		if got := anchorQuoteFindings(root, tc.body, ""); !reflect.DeepEqual(got, tc.want) {
			t.Errorf("%s: got %q\nwant %q", tc.name, got, tc.want)
		}
	}
}

func TestAnchorQuoteFindingsParenRangesAndSegments(t *testing.T) {
	root := t.TempDir()
	writeAnchorFixtureB(t, root)
	body := "1. `docs/b.md` (2-3): replace `p7` with `q`.\n" +
		"2. `docs/b.md` (lines 1-2): replace `p5` with `q`.\n" +
		"3. `docs/b.md:1` stays; in `docs/b.md:2`, replace `p7` with `q`.\n" +
		"4. `docs/b.md` (lines 1): replace `p5` with `q`.\n" +
		"5. `docs/b.md` (the line at 3): replace `p5` with `q`.\n" +
		"6. `docs/b.md:1`b.md` (at 2): replace `p7` with `q`.\n"
	want := []string{
		"- `docs/b.md:2-3` does not hold `p7`; it is at line 7.",
		"- `docs/b.md:1-2` does not hold `p5`; it is at line 5.",
		"- `docs/b.md:2` does not hold `p7`; it is at line 7.",
		"- `docs/b.md:1` does not hold `p5`; it is at line 5.",
		"- `docs/b.md:3` does not hold `p5`; it is at line 5.",
		"- `docs/b.md:1` does not hold `p7`; it is at line 7.",
	}
	if got := anchorQuoteFindings(root, body, ""); !reflect.DeepEqual(got, want) {
		t.Fatalf("got %q\nwant %q", got, want)
	}
}

func TestAnchorQuoteFindingsNamesTheFilesLine(t *testing.T) {
	root := t.TempDir()
	writeAnchorFixtureB(t, root)
	t.Run("same anchor", func(t *testing.T) {
		want := []string{"- `docs/b.md:2-3` does not hold `S697`; it is at line 6. The Files line `docs/b.md:2-3` has the same anchor."}
		if got := anchorQuoteFindings(root, anchorParagraphCase, "- `docs/b.md:2-3`\n- `docs/a.md:5`"); !reflect.DeepEqual(got, want) {
			t.Fatalf("got %q\nwant %q", got, want)
		}
	})
	t.Run("other anchor", func(t *testing.T) {
		want := []string{"- `docs/b.md:2-3` does not hold `S697`; it is at line 6."}
		if got := anchorQuoteFindings(root, anchorParagraphCase, "- `docs/b.md:1-9`"); !reflect.DeepEqual(got, want) {
			t.Fatalf("got %q\nwant %q", got, want)
		}
	})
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
		if !strings.Contains(s.Body, "Finding:") {
			t.Errorf("missing Finding: %q", s.Body)
		}
		if !strings.Contains(s.Body, "do not hold the text the step quotes or names") {
			t.Errorf("closing text (S891): %q", s.Body)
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
	return anchorSpecCheckBriefJSON(t, implementSliceJSON(t, "S10", implement))
}

// anchorSpecCheckBriefJSON runs the spec check with s10 as slicer show S10.
func anchorSpecCheckBriefJSON(t *testing.T, s10 string) string {
	t.Helper()
	h := newHarness(t, func(o *harnessOpts) {
		o.routesFor = func(P, W string) []clitest.Route {
			return []clitest.Route{
				{Tool: "git", Args: []string{"-C", P, "rev-parse", "HEAD"}, Stdout: "abc"},
				{Tool: "git", Args: []string{"-C", P, "rev-parse", "--show-prefix"}},
				{Tool: "git", Args: []string{"-C", P, "status", "--porcelain"}, Prefix: true},
				{Tool: "slicer", Args: []string{"show", "S10"}, Prefix: true, Stdout: s10},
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
	t.Run("paragraph form", func(t *testing.T) {
		brief := anchorSpecCheckBrief(t, "1. `docs/a.md` (the gate paragraph at 1-2): add after `The gate uses the reviewer's lineup.` the line `x`.")
		_, body, found := strings.Cut(brief, "\n## Citation anchors\n")
		if !found {
			t.Fatalf("no Citation anchors section:\n%s", brief)
		}
		body, _, _ = strings.Cut(body, "\n## ")
		if !strings.Contains(body, "- S10: `docs/a.md:1-2` does not hold `The gate uses the reviewer's lineup.`; it is at line 5.") {
			t.Errorf("missing finding: %s", body)
		}
	})
	t.Run("files line", func(t *testing.T) {
		raw, err := json.Marshal(map[string]any{
			"id": "S10", "title": "TS10", "status": "ready",
			"slice": map[string]any{
				"id": "S10", "title": "TS10", "size": "M",
				"sections": []map[string]string{
					{"heading": "Why", "body": "why"},
					{"heading": "Files", "body": "- `docs/a.md:3`"},
					{"heading": "Implement", "body": "1. In `docs/a.md:3`, replace `The gate uses the reviewer's lineup.` with `New.`"},
				},
			},
		})
		if err != nil {
			t.Fatal(err)
		}
		brief := anchorSpecCheckBriefJSON(t, string(raw))
		if !strings.Contains(brief, "- S10: `docs/a.md:3` does not hold `The gate uses the reviewer's lineup.`; it is at line 5. The Files line `docs/a.md:3` has the same anchor.") {
			t.Errorf("missing Files sentence:\n%s", brief)
		}
	})
	t.Run("quoted line number", func(t *testing.T) {
		brief := anchorSpecCheckBrief(t, "1. In `docs/a.md` change \"gate uses\" (line 3).")
		if !strings.Contains(brief, "- S10: `docs/a.md:3` does not hold `gate uses`; it is at line 5.") {
			t.Errorf("missing finding:\n%s", brief)
		}
	})
	t.Run("current", func(t *testing.T) {
		brief := anchorSpecCheckBrief(t, "1. In `docs/a.md:5`, replace `The gate uses the reviewer's lineup.` with `New.`")
		if strings.Contains(brief, "Citation anchors") {
			t.Error("current anchor got a Citation anchors section")
		}
	})
}
