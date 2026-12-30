// SPDX-License-Identifier: GPL-3.0-or-later

package engine

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// writeTestdataTree writes each file of files under a new temporary root,
// creating its directories, and returns the root. The root is dot-named, as a
// worktree under .worktrees is, so the walk must not skip it.
func writeTestdataTree(t *testing.T, files map[string]string) string {
	t.Helper()
	root := filepath.Join(t.TempDir(), ".worktree")
	for name, body := range files {
		p := filepath.Join(root, name)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

// testdataSource wraps the declarations of a test file in its package and
// imports. The lock check parses the file and never compiles it, so an import
// the declarations do not use is harmless.
func testdataSource(decls string) string {
	return "package pkg\n\nimport (\n\t\"context\"\n\t\"os\"\n\t\"os/exec\"\n\t\"path/filepath\"\n\t\"testing\"\n)\n\n" + decls
}

// testdataGenerate is a helper that runs the generator process (S1170).
const testdataGenerate = `
func generate() error {
	return exec.Command("python3", "gen.py").Run()
}
`

func TestTestdataLockNote(t *testing.T) {
	gen := testdataSource(`func TestGen(t *testing.T) {
	if _, err := os.ReadDir("testdata"); err != nil {
		t.Fatal(err)
	}
}
` + testdataGenerate)
	for _, tc := range []struct {
		name  string
		files map[string]string
		body  string
		// want lists substrings the note holds, in order; none means the note is empty.
		want []string
		// once lists substrings the note holds exactly once.
		once []string
	}{
		{name: "listed and the file runs a process", files: map[string]string{"pkg/gen_test.go": gen}, body: "- `pkg/testdata/b.json` (new)",
			want: []string{"Locked testdata:", "`pkg/testdata/b.json`", "`TestGen`", "`pkg/gen_test.go`"}},
		{name: "filepath.Join of literals", body: "- `pkg/sub/testdata/b.json` (new)", files: map[string]string{"pkg/gen_test.go": testdataSource(`func TestGen(t *testing.T) {
	os.ReadDir(filepath.Join("sub", "testdata"))
}
` + testdataGenerate)},
			want: []string{"`pkg/sub/testdata/b.json`", "`TestGen`", "`pkg/gen_test.go`"}},
		{name: "constant", body: "- `pkg/testdata/b.json` (new)", files: map[string]string{"pkg/gen_test.go": testdataSource(`const fixtures = "testdata"

func TestGen(t *testing.T) {
	os.ReadDir(fixtures)
}
` + testdataGenerate)},
			want: []string{"`pkg/testdata/b.json`", "`TestGen`"}},
		{name: "local variable bound to Join", body: "- `pkg/testdata/b.json` (new)", files: map[string]string{"pkg/gen_test.go": testdataSource(`func TestGen(t *testing.T) {
	dir := filepath.Join("testdata")
	os.ReadDir(dir)
}
` + testdataGenerate)},
			want: []string{"`pkg/testdata/b.json`", "`TestGen`"}},
		{name: "exec.CommandContext", body: "- `pkg/testdata/b.json` (new)", files: map[string]string{"pkg/gen_test.go": testdataSource(`func TestGen(t *testing.T) {
	os.ReadDir("testdata")
}

func generate() error {
	return exec.CommandContext(context.Background(), "gen").Run()
}
`)},
			want: []string{"`pkg/testdata/b.json`", "`TestGen`"}},
		{name: "relative path into the package testdata from another directory", body: "- `pkg/testdata/b.json` (new)", files: map[string]string{"other/x_test.go": testdataSource(`func TestX(t *testing.T) {
	os.ReadDir("../pkg/testdata")
}
` + testdataGenerate)},
			want: []string{"`pkg/testdata/b.json`", "`TestX`", "`other/x_test.go`"}},
		{name: "two Files lines for one path, and a second new path", body: "- `pkg/testdata/b.json` (new)\n- `pkg/testdata/a.json` (new)\n- `pkg/testdata/b.json:3` (new)", files: map[string]string{"pkg/gen_test.go": gen},
			want: []string{"`pkg/testdata/b.json`", "`pkg/testdata/a.json`"}, once: []string{"`pkg/testdata/b.json`"}},
		{name: "test file runs no process", body: "- `pkg/testdata/b.json` (new)", files: map[string]string{"pkg/gen_test.go": testdataSource(`func TestGen(t *testing.T) {
	os.ReadDir("testdata")
}
`)}},
		{name: "only another test file of the package runs a process", body: "- `pkg/testdata/b.json` (new)", files: map[string]string{
			"pkg/gen_test.go":    testdataSource("func TestGen(t *testing.T) {\n\tos.ReadDir(\"testdata\")\n}\n"),
			"pkg/helper_test.go": testdataSource(testdataGenerate)}},
		{name: "listing is in a helper or a method, not a top-level Test function", body: "- `pkg/testdata/b.json` (new)", files: map[string]string{"pkg/gen_test.go": testdataSource(`func load() {
	os.ReadDir("testdata")
}

func (suite) TestGen(t *testing.T) {
	os.ReadDir("testdata")
}
` + testdataGenerate)}},
		{name: "listed directory is not the one that holds the new file", body: "- `pkg/testdata/b.json` (new)", files: map[string]string{"pkg/gen_test.go": testdataSource(`func TestGen(t *testing.T) {
	os.ReadDir("fixtures")
}
` + testdataGenerate)}},
		{name: "Files line not marked new", body: "- `pkg/testdata/b.json`", files: map[string]string{"pkg/gen_test.go": gen}},
		{name: "(new) only after a symbol", body: "- `pkg/testdata/b.json` (`gen` (new))", files: map[string]string{"pkg/gen_test.go": gen}},
		{name: "new path has no testdata directory", body: "- `pkg/b.json` (new)", files: map[string]string{"pkg/gen_test.go": testdataSource(`func TestGen(t *testing.T) {
	os.ReadDir(".")
}
` + testdataGenerate)}},
		{name: "test file does not parse", body: "- `pkg/testdata/b.json` (new)", files: map[string]string{"pkg/gen_test.go": "package pkg\n\nimport \"os\"\n\nfunc TestGen(t *testing.T) {\n\tos.ReadDir(\"testdata\")\n\texec.Command(\"gen\")\n}\n\nfunc broken( {\n"}},
		{name: "walk skips testdata, vendor and dot directories below the root", body: "- `pkg/testdata/b.json` (new)", files: map[string]string{
			"pkg/testdata/gen_test.go": testdataSource("func TestGen(t *testing.T) {\n\tos.ReadDir(\".\")\n}\n" + testdataGenerate),
			"pkg/vendor/gen_test.go":   testdataSource("func TestGen(t *testing.T) {\n\tos.ReadDir(\"../testdata\")\n}\n" + testdataGenerate),
			"pkg/.hidden/gen_test.go":  testdataSource("func TestGen(t *testing.T) {\n\tos.ReadDir(\"../testdata\")\n}\n" + testdataGenerate)}},
		{name: "a file that is not a _test.go file is not read", body: "- `pkg/testdata/b.json` (new)", files: map[string]string{"pkg/gen.go": testdataSource("func TestGen(t *testing.T) {\n\tos.ReadDir(\"testdata\")\n}\n" + testdataGenerate)}},
		{name: "a name bound twice is not resolved", body: "- `pkg/testdata/b.json` (new)", files: map[string]string{"pkg/gen_test.go": testdataSource(`func TestGen(t *testing.T) {
	dir := "testdata"
	dir = "fixtures"
	os.ReadDir(dir)
}
` + testdataGenerate)}},
		{name: "a name bound to an expression that names itself", body: "- `pkg/testdata/b.json` (new)", files: map[string]string{"pkg/gen_test.go": testdataSource(`func TestGen(t *testing.T) {
	dir := filepath.Join(dir, "testdata")
	os.ReadDir(dir)
}
` + testdataGenerate)}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := writeTestdataTree(t, tc.files)
			got := testdataLockNote(root, tc.body)
			if len(tc.want) == 0 {
				if got != "" {
					t.Fatalf("note = %q, want none", got)
				}
				return
			}
			if !strings.HasPrefix(got, "Locked testdata:") {
				t.Fatalf("note = %q, want the Locked testdata: paragraph", got)
			}
			pos := 0
			for _, w := range tc.want {
				i := strings.Index(got[pos:], w)
				if i < 0 {
					t.Fatalf("note lacks %q after offset %d, or it is out of order: %q", w, pos, got)
				}
				pos += i + len(w)
			}
			for _, o := range tc.once {
				if n := strings.Count(got, o); n != 1 {
					t.Errorf("note names %q %d times, want 1: %q", o, n, got)
				}
			}
		})
	}
}

// TestBriefFilesResolutionNamesLockedTestdata: the implementer and part briefs
// hold the Locked testdata paragraph under Files resolution, the reviewer brief
// does not, and a worktree whose test file runs no process gives no paragraph.
func TestBriefFilesResolutionNamesLockedTestdata(t *testing.T) {
	const files = "- `pkg/testdata/b.json` (new)"
	const para = "\nLocked testdata: `pkg/testdata/b.json` is new in `pkg/testdata`"
	locked := writeTestdataTree(t, map[string]string{"pkg/gen_test.go": testdataSource(`func TestGen(t *testing.T) {
	os.ReadDir("testdata")
}
` + testdataGenerate)})
	quiet := writeTestdataTree(t, map[string]string{"pkg/gen_test.go": testdataSource("func TestGen(t *testing.T) {\n\tos.ReadDir(\"testdata\")\n}\n")})
	for _, role := range []string{RoleImplementer, RolePart} {
		in := baseBrief()
		in.Role = role
		in.Worktree = locked
		in.SliceJSON = sectionsSliceJSON(t, "S04", [2]string{"Files", files})
		brief, err := BuildBrief(in)
		if err != nil {
			t.Fatal(err)
		}
		if sec := filesResolutionSection(t, brief); !strings.Contains(sec, para) || !strings.Contains(sec, "`TestGen` in `pkg/gen_test.go`") {
			t.Errorf("%s Files resolution lacks the Locked testdata paragraph:\n%s", role, sec)
		}
		in.Worktree = quiet
		brief, err = BuildBrief(in)
		if err != nil {
			t.Fatal(err)
		}
		if sec := filesResolutionSection(t, brief); strings.Contains(sec, "Locked testdata:") {
			t.Errorf("%s Files resolution holds the paragraph with no process in the test file:\n%s", role, sec)
		}
	}

	rev := baseBrief()
	rev.Role = RoleReviewer
	rev.Worktree = locked
	rev.SliceJSON = sectionsSliceJSON(t, "S04", [2]string{"Files", files})
	brief, err := BuildBrief(rev)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(brief, "Locked testdata:") {
		t.Errorf("reviewer brief holds the Locked testdata paragraph:\n%s", brief)
	}
}
