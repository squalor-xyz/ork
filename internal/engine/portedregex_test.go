// SPDX-License-Identifier: GPL-3.0-or-later

package engine

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/squalor-xyz/ork/internal/clitest"
	"github.com/squalor-xyz/ork/internal/runrec"
)

// portedLines joins lines into a file body with a final newline.
func portedLines(lines ...string) string {
	return strings.Join(lines, "\n") + "\n"
}

// portedWrite writes body to path, making its directories.
func portedWrite(t *testing.T, path, body string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

// portedPy is a Python source whose _BLOB_AT is on line 3.
var portedPy = portedLines("import re", "", `_BLOB_AT = re.compile(r"blob\s+at:")`)

// portedPyBare is portedPy without the colon.
var portedPyBare = portedLines("import re", "", `_BLOB_AT = re.compile(r"blob\s+at")`)

// portedGo is a changed Go file whose blobAtRE is on line 5 and drops the colon.
var portedGo = portedLines("package engine", "", `import "regexp"`, "", "var blobAtRE = regexp.MustCompile(`blob\\s+at`)")

// portedGoFull is portedGo with the colon kept.
var portedGoFull = portedLines("package engine", "", `import "regexp"`, "", "var blobAtRE = regexp.MustCompile(`blob\\s+at:`)")

// portedGoRenamed holds the Python pattern under another name.
var portedGoRenamed = portedLines("package engine", "", `import "regexp"`, "", "var otherRE = regexp.MustCompile(`blob\\s+at`)")

// portedFinding is the section body of portedGo against a Python file at py.
func portedFinding(py string) string {
	return "internal/engine/vcs.go:5 blobAtRE drops `:` (Go 0, Python 1); Python " + py + ":3 _BLOB_AT\n\n" + portedExplain + "\n\n" + portedAdvisory
}

// portedNotice is a section body that holds only an incomplete-check notice.
func portedNotice(text string) string {
	return text + "\n\n" + portedAdvisory
}

// portedSliceRaw is a slice JSON whose Files section has body files.
func portedSliceRaw(t *testing.T, files string) []byte {
	t.Helper()
	raw, err := json.Marshal(map[string]any{"slice": map[string]any{"sections": []map[string]string{{"heading": "Files", "body": files}}}})
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func TestPortedRegexNames(t *testing.T) {
	for _, name := range []string{"blobAtRE", "_BLOB_AT", "BLOB_AT_RE"} {
		if got := portedRegexName(name); got != "blobat" {
			t.Errorf("portedRegexName(%q) = %q, want blobat", name, got)
		}
	}
	if got := portedRegexName("blobRevRE"); got != "blobrev" {
		t.Errorf("portedRegexName(blobRevRE) = %q, want blobrev", got)
	}
	for _, name := range []string{"_", "re", "RE_"} {
		if got := portedRegexName(name); got != "" {
			t.Errorf("portedRegexName(%q) = %q, want nothing", name, got)
		}
	}
}

func TestPortedRegexLiterals(t *testing.T) {
	for _, tc := range []struct{ pattern, want string }{
		{`:`, ":"},
		{`a:b`, "a:b"},
		{`(?:a:)`, "a:"},
		{`(?P<name>:)`, ":"},
		{`(?i):`, ":"},
		{`\:`, ":"},
		{`\x3a`, ":"},
		{`\x{3a}`, ":"},
		{`\\:`, `\:`},
		{`[:]`, ":"},
		{`[a:]`, "a:"},
		{`[^a]`, "a"},
		{`(?:)`, ""},
		{`(?P<name>)`, ""},
		{`(?i)`, ""},
		{`(?#note)`, ""},
		{`(?P=name)`, ""},
		{`a{2,3}`, "a"},
		{`[:alpha:]`, ""},
		{`[[:alpha:]]`, ""},
		{`[a-z]`, ""},
		{`\d\s`, ""},
		{`\pL`, ""},
		{`\u2014`, ""},
		{`\U0001F600:`, ":"},
		{`[\u4e00-\u9fff:]`, ":"},
		{`a\ b`, "a b"},
		{`.^$*+?|()`, ""},
	} {
		if got := string(portedRegexLiterals(tc.pattern)); got != tc.want {
			t.Errorf("portedRegexLiterals(%q) = %q, want %q", tc.pattern, got, tc.want)
		}
	}
}

func TestPortedRegexPython(t *testing.T) {
	src := portedLines(
		`import re`,
		``,
		`_BLOB_AT = re.compile(r"blob\s+at:")`,
		`REV_RE: re.Pattern = re.compile(`,
		`    "rev\\:x"  # a comment`,
		`    'more'`,
		`)`,
		`  INDENTED = re.compile("""`,
		`tri:ple`,
		`""")`,
		`PLAIN = re.compile(r'''raw\:''')`,
		`QUOTE = re.compile('it\'s\\:')`,
		`VAR = re.compile(pattern)`,
		`FMT = re.compile(f"x{y}")`,
		`SUM = re.compile("a" + b)`,
		`VERB = re.compile(r"a:", re.VERBOSE)`,
		`FLAG = re.compile(r"a:", flags=re.X)`,
		`INLINE = re.compile(r"(?x) a:")`,
	)
	want := []portedRegexp{
		{File: "vcs.py", Name: "_BLOB_AT", Line: 3, Pattern: `blob\s+at:`},
		{File: "vcs.py", Name: "REV_RE", Line: 4, Pattern: `rev\:xmore`},
		{File: "vcs.py", Name: "INDENTED", Line: 8, Pattern: "\ntri:ple\n"},
		{File: "vcs.py", Name: "PLAIN", Line: 11, Pattern: `raw\:`},
		{File: "vcs.py", Name: "QUOTE", Line: 12, Pattern: `it's\:`},
	}
	if got := portedPythonRegexps("vcs.py", src); !reflect.DeepEqual(got, want) {
		t.Errorf("portedPythonRegexps = %#v, want %#v", got, want)
	}
}

// TestPortedRegexGo reads the regexps a Go file compiles from literals, with the
// first name of the left side.
func TestPortedRegexGo(t *testing.T) {
	src := portedLines(
		`package x`,
		``,
		`import "regexp"`,
		``,
		`var a = regexp.MustCompile("a:")`,
		`var b, err = regexp.Compile("b" + "c:")`,
		`var d = regexp.MustCompile(other)`,
		`var e = fmt.Sprint("e:")`,
		``,
		"func init() { x = regexp.MustCompile(`raw:`) }",
	)
	want := []portedRegexp{
		{File: "vcs.go", Name: "a", Line: 5, Pattern: "a:"},
		{File: "vcs.go", Name: "b", Line: 6, Pattern: "bc:"},
		{File: "vcs.go", Name: "x", Line: 10, Pattern: "raw:"},
	}
	got, err := portedGoRegexps("vcs.go", []byte(src))
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("portedGoRegexps = %#v, %v, want %#v", got, err, want)
	}
}

// portedCase is one slice for portedRegexSection. Paths hold @ROOT@ (the project
// root), @WT@ (the worktree) or @EXT@ (a cited directory outside both), which
// portedRun replaces with real directories.
type portedCase struct {
	name       string
	files      map[string]string // file body by path
	cite       string            // the Files section body
	granted    []string
	changed    []string // branch paths; nil means internal/engine/vcs.go
	readErr    bool     // the branch read fails
	unreadable string   // a file the test makes unreadable
	want       string   // the expected body; "" means no section
}

// portedRun runs portedRegexSection for c in fresh directories. It returns the
// section and the function that replaces the placeholders in a body.
func portedRun(t *testing.T, c portedCase) (*BriefSection, func(string) string) {
	t.Helper()
	base := t.TempDir()
	dirs := map[string]string{
		"@ROOT@": filepath.Join(base, "ork"),
		"@EXT@":  filepath.Join(base, "ext"),
	}
	dirs["@WT@"] = filepath.Join(dirs["@ROOT@"], ".worktrees", "S1139")
	sub := func(s string) string {
		for k, v := range dirs {
			s = strings.ReplaceAll(s, k, v)
		}
		return s
	}
	for path, body := range c.files {
		portedWrite(t, sub(path), body)
	}
	if c.unreadable != "" {
		path := sub(c.unreadable)
		if err := os.Chmod(path, 0); err != nil {
			t.Fatal(err)
		}
		if _, err := os.ReadFile(path); err == nil {
			t.Skip("the file stays readable (running as root?), so it cannot be unreadable")
		}
	}
	var granted []string
	for _, g := range c.granted {
		granted = append(granted, sub(g))
	}
	changed := c.changed
	if changed == nil {
		changed = []string{"internal/engine/vcs.go"}
	}
	change := branchChangeResult{MergeBase: "base", Paths: changed}
	if c.readErr {
		change.Err = errors.New("read")
	}
	return portedRegexSection(dirs["@ROOT@"], dirs["@WT@"], portedSliceRaw(t, sub(c.cite)), granted, change), sub
}

// portedCheck runs each case and compares its section with the expected body.
func portedCheck(t *testing.T, cases []portedCase) {
	t.Helper()
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, sub := portedRun(t, c)
			var want *BriefSection
			if c.want != "" {
				want = &BriefSection{Title: "Ported regexps", Body: sub(c.want)}
			}
			if !reflect.DeepEqual(got, want) {
				t.Errorf("section = %#v, want %#v", got, want)
			}
		})
	}
}

func TestPortedRegexSection(t *testing.T) {
	const cite = "- `@EXT@/vcs.py`"
	portedCheck(t, []portedCase{
		{name: "dropped colon", files: map[string]string{"@EXT@/vcs.py": portedPy, "@WT@/internal/engine/vcs.go": portedGo}, cite: cite, granted: []string{"@EXT@/vcs.py"}, want: portedFinding("@EXT@/vcs.py")},
		{name: "cited directory", files: map[string]string{"@EXT@/vcs.py": portedPy, "@WT@/internal/engine/vcs.go": portedGo}, cite: "- `@EXT@`", granted: []string{"@EXT@"}, want: portedFinding("@EXT@/vcs.py")},
		{name: "relative path in the worktree", files: map[string]string{"@WT@/docs/vcs.py": portedPy, "@WT@/internal/engine/vcs.go": portedGo}, cite: "- `docs/vcs.py`", want: portedFinding("@WT@/docs/vcs.py")},
		{name: "scratch path in the project root", files: map[string]string{"@ROOT@/.scratch/vcs.py": portedPy, "@WT@/internal/engine/vcs.go": portedGo}, cite: "- `.scratch/vcs.py`", want: portedFinding("@ROOT@/.scratch/vcs.py")},
		{name: "cited twice is read once", files: map[string]string{"@EXT@/vcs.py": portedPy, "@WT@/internal/engine/vcs.go": portedGo}, cite: cite, granted: []string{"@EXT@/vcs.py", "@EXT@"}, want: portedFinding("@EXT@/vcs.py")},
		{name: "deleted Go file is skipped", files: map[string]string{"@EXT@/vcs.py": portedPy, "@WT@/internal/engine/vcs.go": portedGo}, cite: cite, granted: []string{"@EXT@/vcs.py"}, changed: []string{"internal/engine/gone.go", "internal/engine/vcs.go"}, want: portedFinding("@EXT@/vcs.py")},
		{name: "failed branch read", files: map[string]string{"@EXT@/vcs.py": portedPy}, cite: cite, granted: []string{"@EXT@/vcs.py"}, changed: []string{}, readErr: true, want: portedNotice("Check incomplete: the branch diff against the base could not be read.")},
		{name: "unparsable Go file", files: map[string]string{"@EXT@/vcs.py": portedPy, "@WT@/internal/engine/vcs.go": "package engine\n\nvar x = (\n"}, cite: cite, granted: []string{"@EXT@/vcs.py"}, want: portedNotice("Check incomplete: Go file internal/engine/vcs.go could not be read or parsed.")},
		{name: "unreadable Go file", files: map[string]string{"@EXT@/vcs.py": portedPy, "@WT@/internal/engine/vcs.go": portedGo}, cite: cite, granted: []string{"@EXT@/vcs.py"}, unreadable: "@WT@/internal/engine/vcs.go", want: portedNotice("Check incomplete: Go file internal/engine/vcs.go could not be read or parsed.")},
		{name: "unreadable Python file", files: map[string]string{"@EXT@/vcs.py": portedPy, "@WT@/internal/engine/vcs.go": portedGo}, cite: cite, granted: []string{"@EXT@/vcs.py"}, unreadable: "@EXT@/vcs.py", want: portedNotice("Check incomplete: cited Python file @EXT@/vcs.py could not be read.")},
	})
}

// TestPortedRegexSectionSilent holds the cases that give no section.
// ork:passes-on-base
func TestPortedRegexSectionSilent(t *testing.T) {
	const cite = "- `@EXT@/vcs.py`"
	twoDefinitions := portedLines("import re", "", `_BLOB_AT = re.compile(r"blob\s+at:")`, `_blob_at = re.compile(r"blob")`)
	portedCheck(t, []portedCase{
		{name: "equal pattern", files: map[string]string{"@EXT@/vcs.py": portedPy, "@WT@/internal/engine/vcs.go": portedGoFull}, cite: cite, granted: []string{"@EXT@/vcs.py"}},
		{name: "only extra Go characters", files: map[string]string{"@EXT@/vcs.py": portedPyBare, "@WT@/internal/engine/vcs.go": portedGoFull}, cite: cite, granted: []string{"@EXT@/vcs.py"}},
		{name: "more copies of a Python character in Go", files: map[string]string{"@EXT@/vcs.py": portedPy, "@WT@/internal/engine/vcs.go": portedLines("package engine", "", `import "regexp"`, "", "var blobAtRE = regexp.MustCompile(`blob\\s+at::`)")}, cite: cite, granted: []string{"@EXT@/vcs.py"}},
		{name: "renamed regexp", files: map[string]string{"@EXT@/vcs.py": portedPy, "@WT@/internal/engine/vcs.go": portedGoRenamed}, cite: cite, granted: []string{"@EXT@/vcs.py"}},
		{name: "name in two Python files", files: map[string]string{"@EXT@/a.py": portedPy, "@EXT@/b.py": portedPy, "@WT@/internal/engine/vcs.go": portedGo}, cite: "- `@EXT@`", granted: []string{"@EXT@"}},
		{name: "name defined twice in one file", files: map[string]string{"@EXT@/vcs.py": twoDefinitions, "@WT@/internal/engine/vcs.go": portedGo}, cite: cite, granted: []string{"@EXT@/vcs.py"}},
		{name: "name defined in a verbose second file", files: map[string]string{"@EXT@/a.py": portedPy, "@EXT@/b.py": portedLines("import re", "", `_BLOB_AT = re.compile(r"blob", re.VERBOSE)`), "@WT@/internal/engine/vcs.go": portedGo}, cite: "- `@EXT@`", granted: []string{"@EXT@"}},
		{name: "subdirectory not searched", files: map[string]string{"@EXT@/sub/vcs.py": portedPy, "@WT@/internal/engine/vcs.go": portedGo}, cite: "- `@EXT@`", granted: []string{"@EXT@"}},
		{name: "empty name pairs with nothing", files: map[string]string{"@EXT@/vcs.py": portedLines("import re", "", `_ = re.compile(r"a:")`), "@WT@/internal/engine/vcs.go": portedLines("package engine", "", `import "regexp"`, "", "var _ = regexp.MustCompile(`a`)")}, cite: cite, granted: []string{"@EXT@/vcs.py"}},
		{name: "test file is not compared", files: map[string]string{"@EXT@/vcs.py": portedPy, "@WT@/internal/engine/vcs_test.go": portedGo}, cite: cite, granted: []string{"@EXT@/vcs.py"}, changed: []string{"internal/engine/vcs_test.go"}},
		{name: "no Python cited, failed read", files: map[string]string{"@WT@/internal/engine/vcs.go": portedGo}, cite: "- `internal/engine/vcs.go`", changed: []string{}, readErr: true},
		{name: "missing Python path is ignored", files: map[string]string{"@WT@/internal/engine/vcs.go": portedGo}, cite: "- `@EXT@/missing.py`", granted: []string{"@EXT@/missing.py"}},
		{name: "cited path outside the worktree is read only when granted", files: map[string]string{"@EXT@/vcs.py": portedPy, "@WT@/internal/engine/vcs.go": portedGo}, cite: cite},
	})
}

// TestPortedRegexSectionLimitsLines lists at most 20 findings, sorted by Go file
// and line, and says how many it left out. The Go file that sorts first is
// listed second in the branch paths.
func TestPortedRegexSectionLimitsLines(t *testing.T) {
	py := []string{"import re", `A = re.compile(r"a:")`}
	gosrc := []string{"package engine", "", `import "regexp"`}
	for i := range 21 {
		py = append(py, fmt.Sprintf(`X%d = re.compile(r"a:")`, i))
		gosrc = append(gosrc, fmt.Sprintf("var x%dRE = regexp.MustCompile(`a`)", i))
	}
	goA := portedLines("package engine", "", `import "regexp"`, "", "var aRE = regexp.MustCompile(`a`)")
	got, _ := portedRun(t, portedCase{
		files: map[string]string{
			"@EXT@/x.py":                  portedLines(py...),
			"@WT@/internal/engine/vcs.go": portedLines(gosrc...),
			"@WT@/internal/engine/a.go":   goA,
		},
		cite:    "- `@EXT@/x.py`",
		granted: []string{"@EXT@/x.py"},
		changed: []string{"internal/engine/vcs.go", "internal/engine/a.go"},
	})
	if got == nil {
		t.Fatal("no section, want findings")
	}
	if !strings.HasPrefix(got.Body, "internal/engine/a.go:5 aRE drops") {
		t.Errorf("first finding is not the Go file that sorts first:\n%s", got.Body)
	}
	if n := strings.Count(got.Body, " drops `:`"); n != 20 {
		t.Errorf("%d findings listed, want 20:\n%s", n, got.Body)
	}
	if !strings.Contains(got.Body, "\n2 more not listed.\n\n") {
		t.Errorf("body does not say two findings were left out:\n%s", got.Body)
	}
}

func TestPortedRegexReviewerAndGateBriefs(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	py := filepath.Join(t.TempDir(), "vcs.py")
	portedWrite(t, py, portedPy)
	h := newHarness(t, serialHarness, func(o *harnessOpts) {
		o.routesFor = func(P, W string) []clitest.Route {
			raw := pathsSliceJSON(t, [2]string{"Files", "- `" + py + "`"})
			routes := []clitest.Route{
				{Tool: "slicer", Args: []string{"show", item, "--json", "--lean", "--root", P}, Stdout: raw},
				{Tool: "slicer", Args: []string{"show", item, "--json", "--lean", "--root", W}, Stdout: raw},
				{Tool: "git", Args: []string{"-C", W, "diff", "--no-color", "--no-ext-diff", "--no-renames", "--unified=0", "base"}},
			}
			return append(append(routes, baseOverlayRoutes(W, "internal/x/x.go\x00", "")...), ucsWorktree(P, W)...)
		}
	})
	ucsWrite(t, h, map[string]string{"internal/x/x.go": portedLines("package x", "", `import "regexp"`, "", "var blobAtRE = regexp.MustCompile(`blob\\s+at`)")})
	requireState(t, h.start(), runrec.StateAwaitingApproval)
	finding := "## Ported regexps\n\ninternal/x/x.go:5 blobAtRE drops `:` (Go 0, Python 1); Python " + py + ":3 _BLOB_AT"
	seen := map[string]bool{}
	for _, req := range h.runner.requests() {
		switch req.Role {
		case RoleReviewer, RoleGate:
			seen[string(req.Role)] = true
			if !strings.Contains(req.Brief, finding) {
				t.Errorf("%s brief lacks the ported regexp finding", req.Role)
			}
		case RoleImplementer:
			if strings.Contains(req.Brief, "## Ported regexps") {
				t.Errorf("implementer brief holds the ported regexps section")
			}
		}
	}
	if !seen[string(RoleReviewer)] || !seen[string(RoleGate)] {
		t.Errorf("missing reviewer or gate: %v", seen)
	}
}
