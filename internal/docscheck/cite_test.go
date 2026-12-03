// SPDX-License-Identifier: GPL-3.0-or-later

package docscheck

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

type lineRange struct{ first, last int }
type citation struct {
	path   string
	ranges []lineRange
}

type symbolCitation struct {
	path, symbol string
	line         int
}

func TestSymbolCitationParser(t *testing.T) {
	for _, text := range []string{
		"See (`internal/cli/wave.go`, `startWave`).",
		"See `internal/cli/wave.go`, `startWave` for details.",
		"```text\nignored\n```\n\nSee (`internal/cli/wave.go`,\n`startWave`).",
	} {
		want := []symbolCitation{{"internal/cli/wave.go", "startWave", 1}}
		if strings.HasPrefix(text, "```") {
			want[0].line = 5
		}
		if got := parseSymbolCitations(text); !reflect.DeepEqual(got, want) {
			t.Fatalf("symbol citations = %#v; want %#v", got, want)
		}
	}
}

func TestSymbolCitationResolves(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "a.go"), []byte("func startWave() {}"), 0600); err != nil {
		t.Fatal(err)
	}
	if errs := checkSymbolCitations(root, "docs/guide.md", "(`a.go`, `startWave`)"); len(errs) != 0 {
		t.Fatalf("valid symbol: %v", errs)
	}
}

func TestSymbolCitationFailsWhenTheSymbolIsGone(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "a.go"), []byte("func startWaveLater() {}"), 0600); err != nil {
		t.Fatal(err)
	}
	errs := checkSymbolCitations(root, "docs/guide.md", "Intro.\n\n(`a.go`, `startWave`)")
	if len(errs) != 1 || !strings.Contains(errs[0].Error(), "docs/guide.md:3") || !strings.Contains(errs[0].Error(), "a.go") || !strings.Contains(errs[0].Error(), "startWave") {
		t.Fatalf("missing whole-word symbol diagnostic = %v", errs)
	}
}

func TestGuideAndDesignHaveNoLineCitationsOfGoFiles(t *testing.T) {
	for _, doc := range []string{"docs/guide.md", "docs/design.md"} {
		errs := checkGoLineCitations(doc, "Intro.\n\n`internal/cli/wave.go:445-449`")
		if len(errs) != 1 || !strings.Contains(errs[0].Error(), doc+":3") {
			t.Fatalf("line citation diagnostic = %v", errs)
		}
		data, err := os.ReadFile(filepath.Join("..", "..", doc))
		if err != nil {
			t.Fatal(err)
		}
		for _, err := range checkGoLineCitations(doc, string(data)) {
			t.Error(err)
		}
	}
}

func TestGuideAndDesignSymbolCitationsResolve(t *testing.T) {
	root := filepath.Join("..", "..")
	for _, doc := range []string{"docs/guide.md", "docs/design.md"} {
		data, err := os.ReadFile(filepath.Join(root, doc))
		if err != nil {
			t.Fatal(err)
		}
		if len(parseSymbolCitations(string(data))) == 0 {
			t.Errorf("no symbol citations in %s", doc)
		}
		for _, err := range checkSymbolCitations(root, doc, string(data)) {
			t.Error(err)
		}
	}
}

func TestParityAndDiagramsHaveNoLineCitationsOfGoFiles(t *testing.T) {
	for _, doc := range []string{"docs/orchestrator-parity.md", "docs/diagrams.md"} {
		data, err := os.ReadFile(filepath.Join("..", "..", doc))
		if err != nil {
			t.Fatal(err)
		}
		for _, err := range checkGoLineCitations(doc, string(data)) {
			t.Error(err)
		}
	}
}

func TestParityAndDiagramsSymbolCitationsResolve(t *testing.T) {
	root := filepath.Join("..", "..")
	for _, doc := range []string{"docs/orchestrator-parity.md", "docs/diagrams.md"} {
		data, err := os.ReadFile(filepath.Join(root, doc))
		if err != nil {
			t.Fatal(err)
		}
		if len(parseSymbolCitations(string(data))) == 0 {
			t.Errorf("no symbol citations in %s", doc)
		}
		for _, err := range checkSymbolCitations(root, doc, string(data)) {
			t.Error(err)
		}
	}
}

func TestSymbolCitationMissingFile(t *testing.T) {
	errs := checkSymbolCitations(t.TempDir(), "docs/design.md", "\n(`missing.go`, `startWave`)")
	if len(errs) != 1 || !strings.Contains(errs[0].Error(), "docs/design.md:2") || !strings.Contains(errs[0].Error(), "missing.go") {
		t.Fatalf("missing file diagnostic = %v", errs)
	}
}

func TestSymbolCitationUniqueString(t *testing.T) {
	for _, tt := range []struct {
		text string
		bad  bool
	}{
		{"const message = \"every row is out\"", false},
		{"const message = \"every row is out; every row is out\"", true},
	} {
		root := t.TempDir()
		if err := os.WriteFile(filepath.Join(root, "a.go"), []byte(tt.text), 0600); err != nil {
			t.Fatal(err)
		}
		errs := checkSymbolCitations(root, "docs/design.md", "(`a.go`, `every row is out`)")
		if (len(errs) != 0) != tt.bad {
			t.Fatalf("unique string errors = %v; want error %v", errs, tt.bad)
		}
	}
}

func TestSymbolCitationParserIgnoresExamples(t *testing.T) {
	text := "```text\n(`ignored.go`, `fake`)\n```\n\n`a.go` alone. Then `unrelated` prose.\n\n`a.go`,\n\n`unrelated`"
	text += "\n\n`b.go`, `x/a.go`\n\n(`real.go`, `actual`)"
	if got := parseSymbolCitations(text); !reflect.DeepEqual(got, []symbolCitation{{"real.go", "actual", 13}}) {
		t.Fatalf("example citations = %v", got)
	}
	if errs := checkGoLineCitations("docs/design.md", "```text\n`example.go:1`\n```\n`docs/guide.md:1`"); len(errs) != 0 {
		t.Fatalf("example line citations = %v", errs)
	}
}

// Citations use adjacent backtick spans: `path.go`, `symbol`. A blank line
// ends a citation. Preserve offsets when masking examples for doc diagnostics.
var symbolCitationPattern = regexp.MustCompile("`([A-Za-z0-9_./-]+\\.go)`,[ \\t\\r\\n]*`([^`\\n]+)`")
var goLineCitationPattern = regexp.MustCompile("`[^`\\n]*\\.go:[0-9][^`\\n]*`")
var identifierPattern = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)

func citationText(text string) string {
	return fencedBlock.ReplaceAllStringFunc(text, func(block string) string {
		return strings.Map(func(r rune) rune {
			if r == '\n' {
				return r
			}
			return ' '
		}, block)
	})
}

func parseSymbolCitations(text string) []symbolCitation {
	var cites []symbolCitation
	text = citationText(text)
	for _, match := range symbolCitationPattern.FindAllStringSubmatchIndex(text, -1) {
		if strings.HasSuffix(text[match[4]:match[5]], ".go") {
			continue // A list of paths is not a path and symbol citation.
		}
		if strings.Contains(text[match[0]:match[1]], "\n\n") {
			continue
		}
		cites = append(cites, symbolCitation{
			path: text[match[2]:match[3]], symbol: text[match[4]:match[5]],
			line: 1 + strings.Count(text[:match[0]], "\n"),
		})
	}
	return cites
}

func checkSymbolCitations(root, doc, text string) []error {
	var errs []error
	for _, cite := range parseSymbolCitations(text) {
		data, err := os.ReadFile(filepath.Join(root, cite.path))
		if err == nil {
			if identifierPattern.MatchString(cite.symbol) {
				if !regexp.MustCompile(`\b` + regexp.QuoteMeta(cite.symbol) + `\b`).Match(data) {
					err = fmt.Errorf("symbol %q absent", cite.symbol)
				}
			} else if bytes.Count(data, []byte(cite.symbol)) != 1 {
				err = fmt.Errorf("string %q must occur exactly once", cite.symbol)
			}
		}
		if err != nil {
			errs = append(errs, fmt.Errorf("%s:%d: %s: %w", doc, cite.line, cite.path, err))
		}
	}
	return errs
}

func checkGoLineCitations(doc, text string) []error {
	var errs []error
	text = citationText(text)
	for _, match := range goLineCitationPattern.FindAllStringIndex(text, -1) {
		errs = append(errs, fmt.Errorf("%s:%d: Go citation must use a path and symbol: %s", doc, 1+strings.Count(text[:match[0]], "\n"), text[match[0]:match[1]]))
	}
	return errs
}

func TestCitationParserHandlesRangesAndSuffixes(t *testing.T) {
	for _, tt := range []struct {
		name, text string
		want       []citation
	}{
		{"line", "`a.go:5`", []citation{{"a.go", []lineRange{{5, 5}}}}},
		{"range", "`a.go:5-9`", []citation{{"a.go", []lineRange{{5, 9}}}}},
		{"suffix", "`a.go:5-9,12`", []citation{{"a.go", []lineRange{{5, 9}, {12, 12}}}}},
		{"suffixRange", "`a.go:5,9-12`", []citation{{"a.go", []lineRange{{5, 5}, {9, 12}}}}},
		{"prose", "See (`a.go:5`, `b.md:9-12`), next.", []citation{{"a.go", []lineRange{{5, 5}}}, {"b.md", []lineRange{{9, 12}}}}},
		{"insideSpan", "See `a.go:5,` and `b.md:9)`.", []citation{{"a.go", []lineRange{{5, 5}}}, {"b.md", []lineRange{{9, 9}}}}},
		{"plainProse", "a.go:5 outside a backtick span", nil},
		{"multilineSpan", "Use `ork daemon\nrestart` (`a.go:5`).", []citation{{"a.go", []lineRange{{5, 5}}}}},
		{"fencedBlock", "```text\n`ignored.go:1`\n```\n`a.go:5`", []citation{{"a.go", []lineRange{{5, 5}}}}},
		{"paragraphs", "Unmatched ` in prose.\n\nSee `a.go:5`.", []citation{{"a.go", []lineRange{{5, 5}}}}},
		{"pinnedSibling", "`agents@d7f869f:setup/lib/workflow-vendor.sh:22-41`", []citation{{"agents/setup/lib/workflow-vendor.sh", []lineRange{{22, 41}}}}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			if got := parseCitations(tt.text); !reflect.DeepEqual(got, tt.want) {
				t.Fatalf("citations = %#v; want %#v", got, tt.want)
			}
		})
	}
}

func TestCitationTestFailsOnAMissingFile(t *testing.T) {
	err := checkCitation(t.TempDir(), citation{"missing.go", []lineRange{{1, 1}}})
	if err == nil || !strings.Contains(err.Error(), "missing.go") {
		t.Fatalf("missing file error = %v", err)
	}
}

func TestCitationTestFailsOnAnOutOfRangeLine(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "a.go"), []byte("one\ntwo"), 0600); err != nil {
		t.Fatal(err)
	}
	for _, tt := range []struct {
		name   string
		ranges []lineRange
		bad    bool
	}{
		{"lastLine", []lineRange{{1, 2}}, false},
		{"pastEnd", []lineRange{{1, 3}}, true},
		{"zero", []lineRange{{0, 1}}, true},
		{"reversed", []lineRange{{2, 1}}, true},
		{"suffixPastEnd", []lineRange{{1, 1}, {3, 3}}, true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			err := checkCitation(root, citation{"a.go", tt.ranges})
			if (err != nil) != tt.bad {
				t.Fatalf("range error = %v; want error %v", err, tt.bad)
			}
		})
	}
}

func TestGuideAndDesignCitationsResolve(t *testing.T) {
	root := filepath.Join("..", "..")
	for _, doc := range []string{"docs/guide.md", "docs/design.md"} {
		data, err := os.ReadFile(filepath.Join(root, doc))
		if err != nil {
			t.Fatal(err)
		}
		cites := parseCitations(string(data))
		if len(cites) == 0 {
			t.Fatalf("no citations found in %s", doc)
		}
		for _, cite := range cites {
			t.Run(doc+"/"+cite.path, func(t *testing.T) {
				base := root
				for _, sibling := range []string{"slicer", "adjudicate", "agents"} {
					if strings.HasPrefix(cite.path, sibling+"/") {
						base = filepath.Join(root, "..")
						if _, err := os.Stat(filepath.Join(base, sibling)); os.IsNotExist(err) {
							t.Skipf("sibling %s absent", sibling)
						} else if err != nil {
							t.Fatal(err)
						}
					}
				}
				if err := checkCitation(base, cite); err != nil {
					t.Error(err)
				}
			})
		}
	}
}

var fencedBlock = regexp.MustCompile("(?ms)^```[^\n]*\n.*?^```[ \t]*(?:\n|$)")
var backtickSpan = regexp.MustCompile("`([^`]+)`")

// A sibling pin `repo@rev:path:lines` is the sibling path `repo/path`.
// The rev is not checked out; a missing sibling checkout is skipped.
var citationPattern = regexp.MustCompile(`(?:(slicer|adjudicate|agents)@[0-9a-fA-F]+:)?([A-Za-z0-9_./-]+\.(?:go|md|json|sh|yml|txt)):([0-9]+(?:-[0-9]+)?(?:,[0-9]+(?:-[0-9]+)?)*)`)

func parseCitations(text string) []citation {
	var cites []citation
	text = fencedBlock.ReplaceAllString(text, "")
	for _, paragraph := range strings.Split(text, "\n\n") {
		for _, span := range backtickSpan.FindAllStringSubmatch(paragraph, -1) {
			for _, match := range citationPattern.FindAllStringSubmatch(span[1], -1) {
				path := match[2]
				if match[1] != "" {
					path = match[1] + "/" + path
				}
				cite := citation{path: path}
				for _, part := range strings.Split(match[3], ",") {
					ends := strings.SplitN(part, "-", 2)
					first, err := strconv.Atoi(ends[0])
					if err != nil {
						first = 0
					}
					last := first
					if len(ends) == 2 {
						last, err = strconv.Atoi(ends[1])
						if err != nil {
							last = 0
						}
					}
					cite.ranges = append(cite.ranges, lineRange{first, last})
				}
				cites = append(cites, cite)
			}
		}
	}
	return cites
}

func checkCitation(root string, cite citation) error {
	data, err := os.ReadFile(filepath.Join(root, cite.path))
	if err != nil {
		return err
	}
	lines := bytes.Count(data, []byte("\n"))
	if len(data) > 0 && data[len(data)-1] != '\n' {
		lines++
	}
	for _, span := range cite.ranges {
		if span.first < 1 || span.last < span.first || span.last > lines {
			return fmt.Errorf("%s:%d-%d outside 1..%d", cite.path, span.first, span.last, lines)
		}
	}
	return nil
}
