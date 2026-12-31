// SPDX-License-Identifier: GPL-3.0-or-later

package engine

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/squalor-xyz/ork/internal/clitest"
	"github.com/squalor-xyz/ork/internal/runrec"
)

// citedTree is a fake host: a project with its worktree, a sibling repo, a home
// dir and ork's run store, all under one temp dir.
type citedTree struct{ root, projects, P, W, sib, home, store string }

func newCitedTree(t *testing.T) citedTree {
	t.Helper()
	root := t.TempDir()
	projects := filepath.Join(root, "projects")
	c := citedTree{root: root, projects: projects,
		P: filepath.Join(projects, "ork"), W: filepath.Join(projects, "ork", ".worktrees", "S04"),
		sib: filepath.Join(projects, "sib"), home: filepath.Join(root, "users", "dev"), store: filepath.Join(root, "state")}
	for _, dir := range []string{c.W, c.sib, c.home, c.store} {
		citedMkdir(t, dir)
	}
	return c
}

func citedMkdir(t *testing.T, dir string) string {
	t.Helper()
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	return dir
}

func citedFile(t *testing.T, path string) string {
	t.Helper()
	citedMkdir(t, filepath.Dir(path))
	if err := os.WriteFile(path, []byte("x\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

// spans is each word in backticks, one per line.
func spans(words ...string) string {
	var b strings.Builder
	for _, w := range words {
		b.WriteString("- `" + w + "`\n")
	}
	return b.String()
}

func (c citedTree) cited(t *testing.T, sections ...[2]string) (granted, missing []string) {
	t.Helper()
	return citedPaths([]byte(sectionsSliceJSON(t, "S04", sections...)), c.P, c.W, c.home, c.store)
}

func TestCitedPathsFinds(t *testing.T) {
	c := newCitedTree(t)
	doc := citedFile(t, filepath.Join(c.sib, "docs", "tui.md"))
	dir := citedMkdir(t, filepath.Join(c.sib, "assets"))
	one := citedFile(t, filepath.Join(c.sib, "src", "one.go"))
	two := citedFile(t, filepath.Join(c.sib, "src", "two.go"))
	dot := citedFile(t, filepath.Join(c.sib, "src", "dot.go"))
	comma := citedFile(t, filepath.Join(c.sib, "src", "comma.go"))
	env := citedMkdir(t, filepath.Join(c.sib, "envsrc"))
	// Each of these exists, so only the rule under test can leave it out.
	inW := citedFile(t, filepath.Join(c.W, "internal", "in.go"))
	scratch := citedFile(t, filepath.Join(c.P, ".scratch", "note", "n.md"))
	after := citedFile(t, filepath.Join(c.sib, "after", "after.md"))

	for _, tc := range []struct {
		name     string
		sections [][2]string
		want     []string
	}{
		{"sibling relative to the project root", [][2]string{{"Why", spans("../sib/docs/tui.md")}}, []string{doc}},
		{"absolute dir", [][2]string{{"Why", spans(dir)}}, []string{dir}},
		{"line anchors", [][2]string{{"Files", spans(one+":12", two+":3-9")}}, []string{one, two}},
		{"trailing punctuation", [][2]string{{"Why", spans("see "+dot+".", "see "+comma+", then")}}, []string{comma, dot}},
		{"quoted and unclean", [][2]string{{"Why", spans(`cat "` + c.sib + `/docs/../assets/"`)}}, []string{dir}},
		{"check line env value", [][2]string{{"Check", spans("SIB_SRC=" + env + " go test ./parity/ -run TestParity/version")}}, []string{env}},
		{"each path once", [][2]string{{"Why", spans(dir, dir+"/")}, {"Check", spans("SIB_SRC=" + dir + " go test ./...")}}, []string{dir}},
		{"quoted env value", [][2]string{{"Check", spans(`SIB_SRC="` + env + `" go test ./...`)}}, []string{env}},
		// Only the Check row, with DIR as the worktree, names this path.
		{"check line DIR placeholder", [][2]string{{"Check", spans("ls DIR/../../../sib/assets")}}, []string{dir}},
		{"not cited", [][2]string{
			{"Why", spans(inW, c.W, scratch, c.sib+"/*.md", c.sib+"/?.md", c.sib+"/{a}.md", "$HOME/x", c.sib+"/$X", "~/x", "/", "go test ./...", "run // "+after)},
		}, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			granted, missing := c.cited(t, tc.sections...)
			want := slices.Clone(tc.want)
			slices.Sort(want)
			if !slices.Equal(granted, want) || len(missing) != 0 {
				t.Fatalf("granted %q missing %q, want granted %q and no missing", granted, missing, want)
			}
		})
	}
}

// TestCitedPathsMissing: a missing path is reported, and a word with only an
// opening quote is not a Go literal, so it is still reported (adj 1148).
//
// ork:passes-on-base
func TestCitedPathsMissing(t *testing.T) {
	c := newCitedTree(t)
	abs := filepath.Join(c.root, "gone", "dir")
	unclosed := filepath.Join(c.root, "gone", "unclosed")
	granted, missing := c.cited(t, [2]string{"Why", spans("../sib/nope.md", abs, abs+":4", c.sib, `"`+unclosed)})
	want := []string{filepath.Join(c.sib, "nope.md"), abs, unclosed}
	slices.Sort(want)
	if !slices.Equal(missing, want) || !slices.Equal(granted, []string{c.sib}) {
		t.Fatalf("granted %q missing %q, want granted %q missing %q", granted, missing, c.sib, want)
	}
}

// TestCitedPathsSkipsMissingGoLiteral: a missing path in a double-quoted Go
// string literal is skipped, so a test-case fixture does not refuse the slice
// (adj 1148). An existing quoted path is still granted, and the same missing
// path written unquoted elsewhere in the slice is still reported.
func TestCitedPathsSkipsMissingGoLiteral(t *testing.T) {
	c := newCitedTree(t)
	abs := filepath.Join(c.root, "gone", "fixture")
	rel := filepath.Join("..", "sib", "fixture")
	granted, missing := c.cited(t,
		[2]string{"Implement", spans(fmt.Sprintf("call %q %q %q", abs, rel, c.sib))},
		[2]string{"Why", spans(abs)})
	if !slices.Equal(missing, []string{abs}) || !slices.Equal(granted, []string{c.sib}) {
		t.Fatalf("granted %q missing %q, want granted %q and missing %q", granted, missing, c.sib, abs)
	}
}

// TestCitedPathsSkipsRootAnchoredPattern: a backticked word that starts with a
// slash and whose first path element is absent at the filesystem root is a
// root-anchored pattern or a repository-relative path, not a host path, so it is
// neither granted nor reported missing (S1904).
func TestCitedPathsSkipsRootAnchoredPattern(t *testing.T) {
	c := newCitedTree(t)
	granted, missing := c.cited(t, [2]string{"Implement", spans("/.tools/", "/nosuchtop/x.go")})
	if len(granted) != 0 || len(missing) != 0 {
		t.Fatalf("granted %q missing %q, want neither", granted, missing)
	}
}

// TestCitedPathsSkipsMissingSiblingExample: an example path such as ../x, with
// no directory x beside the project, is skipped, while a missing file in an
// existing sibling repository is still reported (adj 1498).
func TestCitedPathsSkipsMissingSiblingExample(t *testing.T) {
	c := newCitedTree(t)
	granted, missing := c.cited(t,
		[2]string{"Failing tests", spans("../x", "../x:3", "../x/y.go")},
		[2]string{"Check", spans(`ls "../x"`)},
		[2]string{"Why", spans("../sib/nope.md")})
	if len(granted) != 0 || !slices.Equal(missing, []string{filepath.Join(c.sib, "nope.md")}) {
		t.Fatalf("granted %q missing %q, want no granted and missing %q", granted, missing, filepath.Join(c.sib, "nope.md"))
	}
}

// TestCitedPathsSkipsNewFilesEntry: a path that a Files line marks (new) does not
// exist yet, so it is neither granted nor reported missing. The same path named
// by a Files line without (new) is still reported (S1904).
func TestCitedPathsSkipsNewFilesEntry(t *testing.T) {
	c := newCitedTree(t)
	path := filepath.Join(c.projects, "sib", "new.go")
	granted, missing := c.cited(t, [2]string{"Files", "- `../sib/new.go` (new)\n"})
	if len(granted) != 0 || len(missing) != 0 {
		t.Fatalf("granted %q missing %q, want neither", granted, missing)
	}
	granted, missing = c.cited(t, [2]string{"Files", "- `../sib/new.go`\n"})
	if len(granted) != 0 || !slices.Equal(missing, []string{path}) {
		t.Fatalf("granted %q missing %q, want missing %q", granted, missing, path)
	}
	granted, missing = c.cited(t, [2]string{"Files", "- `../sib/new.go` (`New` (new))\n"})
	if len(granted) != 0 || !slices.Equal(missing, []string{path}) {
		t.Fatalf("(new) after a symbol: granted %q missing %q, want missing %q", granted, missing, path)
	}
	granted, missing = c.cited(t, [2]string{"Files", "- `../sib/new.go`  (new)\n"})
	if len(granted) != 0 || len(missing) != 0 {
		t.Fatalf("two spaces before (new): granted %q missing %q, want neither", granted, missing)
	}
}

// TestCitedPathsGrantsProseWhyPath: a path that the Why names in plain prose is
// granted when it exists, but not when the worktree or a home dot entry holds it.
// A prose path that does not exist is in neither list, so it cannot refuse a
// launch, and a backticked path that does not exist is still reported (S1637).
func TestCitedPathsGrantsProseWhyPath(t *testing.T) {
	c := newCitedTree(t)
	ref := citedFile(t, filepath.Join(c.sib, "install.sh"))
	inW := citedFile(t, filepath.Join(c.W, "internal", "in.go"))
	secret := citedFile(t, filepath.Join(c.home, ".ssh", "id_ed25519"))
	tagged := filepath.Join(c.sib, "tagged.md")
	why := "The slice compares ../sib/install.sh, and ../sib/gone.sh is not there. It also names " + inW + " and " + secret + ", and `../sib/tagged.md` is missing.\n"
	granted, missing := c.cited(t, [2]string{"Why", why})
	if !slices.Equal(granted, []string{ref}) || !slices.Equal(missing, []string{tagged}) {
		t.Fatalf("granted %q missing %q, want granted %q and missing %q", granted, missing, ref, tagged)
	}
}

func TestCitedPathsNeverGrantsHomeSecrets(t *testing.T) {
	c := newCitedTree(t)
	ssh := citedFile(t, filepath.Join(c.home, ".ssh", "id_ed25519"))
	claudeFile := citedFile(t, filepath.Join(c.home, ".claude", "settings.json"))
	codex := citedFile(t, filepath.Join(c.home, ".codex", "auth.json"))
	grok := citedMkdir(t, filepath.Join(c.home, ".grok"))
	config := citedMkdir(t, filepath.Join(c.home, ".config"))
	ok := citedMkdir(t, filepath.Join(c.home, "code", "sib"))
	link := filepath.Join(c.home, "code", "link")
	if err := os.Symlink(filepath.Join(c.home, ".ssh"), link); err != nil {
		t.Fatal(err)
	}
	run := citedFile(t, filepath.Join(c.store, "runs", "r1", "run.json"))
	denied := []string{ssh, filepath.Dir(ssh), claudeFile, codex, grok, config, c.home, filepath.Dir(c.home), "/", link, filepath.Join(link, "id_ed25519"), c.store, run,
		// A denied path that does not exist is not reported either.
		filepath.Join(c.home, ".aws", "credentials"), filepath.Join(c.store, "runs", "gone")}
	granted, missing := c.cited(t, [2]string{"Why", spans(denied...) + spans(ok)})
	if !slices.Equal(granted, []string{ok}) || len(missing) != 0 {
		t.Fatalf("granted %q missing %q, want only %q granted", granted, missing, ok)
	}
	// A home dir named through a symlink still covers a link into it.
	alias := filepath.Join(c.root, "alias")
	if err := os.Symlink(c.home, alias); err != nil {
		t.Fatal(err)
	}
	secrets := filepath.Join(c.sib, "secrets")
	if err := os.Symlink(filepath.Join(c.home, ".ssh"), secrets); err != nil {
		t.Fatal(err)
	}
	c.home = alias
	if granted, missing := c.cited(t, [2]string{"Why", spans(secrets)}); len(granted) != 0 || len(missing) != 0 {
		t.Fatalf("through a symlinked home: granted %q missing %q, want nothing", granted, missing)
	}
	// So does a run store named through a symlink.
	storeAlias := filepath.Join(c.root, "state-alias")
	if err := os.Symlink(c.store, storeAlias); err != nil {
		t.Fatal(err)
	}
	runs := filepath.Join(c.sib, "runs")
	if err := os.Symlink(filepath.Dir(run), runs); err != nil {
		t.Fatal(err)
	}
	c.store = storeAlias
	if granted, missing := c.cited(t, [2]string{"Why", spans(runs)}); len(granted) != 0 || len(missing) != 0 {
		t.Fatalf("through a symlinked store: granted %q missing %q, want nothing", granted, missing)
	}
}

// A run store outside the home dir, as XDG_STATE_HOME can place it: a grant of
// an ancestor would hold every run record.
func TestCitedPathsNeverGrantsRunStoreAncestor(t *testing.T) {
	c := newCitedTree(t)
	data := filepath.Join(c.root, "data")
	c.store = citedMkdir(t, filepath.Join(data, "ork"))
	beside := citedFile(t, filepath.Join(data, "n.md")) // its parent holds the store
	other := citedFile(t, filepath.Join(data, "other", "ok.md"))
	link := filepath.Join(c.sib, "data")
	if err := os.Symlink(data, link); err != nil {
		t.Fatal(err)
	}
	granted, missing := c.cited(t, [2]string{"Why", spans(data, beside, link, filepath.Join(link, "n.md"), other)})
	if !slices.Equal(granted, []string{other}) || len(missing) != 0 {
		t.Fatalf("granted %q missing %q, want only %q granted", granted, missing, other)
	}
}

// adj 1036, roles.cited-system-paths.
func TestCitedPathsNeverGrantsSystemDirs(t *testing.T) {
	c := newCitedTree(t)
	ok := citedMkdir(t, filepath.Join(c.sib, "src"))
	link := filepath.Join(c.sib, "etc")
	if err := os.Symlink("/etc", link); err != nil {
		t.Fatal(err)
	}
	denied := []string{"/etc/passwd", "/dev/null", "/usr", link}
	for _, dir := range []string{"/etc", "/dev", "/proc", "/sys", "/usr", "/bin", "/sbin", "/run", "/boot", "/root", "/System", "/Library", "/var", "/private"} {
		denied = append(denied, dir+"/ork-none")
	}
	// A name that only starts like a system dir is not one. Its first element is
	// absent at the root, so the S1904 skip applies: it is neither granted nor
	// reported, and systemPath alone shows it is not refused as a system dir.
	like := "/etcetera/ork-none"
	granted, missing := c.cited(t, [2]string{"Why", spans(denied...) + spans(like, ok)})
	if !slices.Equal(granted, []string{ok}) || len(missing) != 0 {
		t.Fatalf("granted %q missing %q, want granted %q and no missing", granted, missing, ok)
	}
	if systemPath(like, os.TempDir()) {
		t.Fatalf("systemPath(%q) = true, want false", like)
	}
	// The temp dir is the one exception, and only under /var and /private. /private
	// exists only on macOS: S1904 skips a missing path whose first element is absent
	// at the root, so that case is reported only where /private exists.
	_, privateErr := os.Stat("/private")
	for _, tc := range []struct {
		temp     string
		reported bool
	}{
		{"/var/folders/x", true},
		{"/private/tmp/x", privateErr == nil},
		{"/etc/x", false},
	} {
		t.Setenv("TMPDIR", tc.temp)
		var want []string
		if tc.reported {
			want = []string{tc.temp + "/gone"}
		}
		granted, missing := c.cited(t, [2]string{"Why", spans(tc.temp+"/gone", "/var/other/x", "/private/other/x")})
		if len(granted) != 0 || !slices.Equal(missing, want) {
			t.Errorf("temp dir %s: granted %q missing %q, want missing %q", tc.temp, granted, missing, want)
		}
	}
	// A link's target is judged against the resolved temp dir, as /var/folders
	// needs on macOS. A "private" dir of the tree stands for /private.
	saved := tempDirRoots
	t.Cleanup(func() { tempDirRoots = saved })
	private := filepath.Join(c.root, "private")
	tempDirRoots = append(slices.Clone(saved), private)
	target := citedMkdir(t, filepath.Join(private, "tmp", "sib"))
	alias := filepath.Join(c.root, "tmp")
	if err := os.Symlink(filepath.Dir(target), alias); err != nil {
		t.Fatal(err)
	}
	cited := filepath.Join(alias, "sib")
	for temp, want := range map[string][]string{alias: {cited}, "/var/folders/x": nil} {
		t.Setenv("TMPDIR", temp)
		if granted, missing := c.cited(t, [2]string{"Why", spans(cited)}); !slices.Equal(granted, want) || len(missing) != 0 {
			t.Errorf("temp dir %s: granted %q missing %q, want granted %q", temp, granted, missing, want)
		}
	}
}

// adj 1030, roles.cited-grant-bounds.
func TestCitedPathsBoundsGrant(t *testing.T) {
	c := newCitedTree(t)
	inHome := citedFile(t, filepath.Join(c.home, "notes.md"))
	beside := citedFile(t, filepath.Join(c.projects, "beside.md")) // parent is an ancestor of the project root
	inProject := citedFile(t, filepath.Join(c.P, "go.mod"))        // parent is the project root
	linkHome := filepath.Join(c.sib, "to-home-file")
	if err := os.Symlink(inHome, linkHome); err != nil {
		t.Fatal(err)
	}
	linkProject := filepath.Join(c.sib, "to-project")
	if err := os.Symlink(c.P, linkProject); err != nil {
		t.Fatal(err)
	}
	sibFile := citedFile(t, filepath.Join(c.sib, "ok.md"))
	homeFile := citedFile(t, filepath.Join(c.home, "code", "ok.md"))
	granted, missing := c.cited(t, [2]string{"Why", spans(inHome, "../", c.P, c.projects, c.root, beside, inProject, linkHome, linkProject, sibFile, homeFile)})
	want := []string{sibFile, homeFile}
	slices.Sort(want)
	if !slices.Equal(granted, want) || len(missing) != 0 {
		t.Fatalf("granted %q missing %q, want granted %q and no missing", granted, missing, want)
	}
	// A project root named through a symlink still covers a link to it.
	alias := filepath.Join(c.root, "project-alias")
	if err := os.Symlink(c.P, alias); err != nil {
		t.Fatal(err)
	}
	c.P = alias
	if granted, missing := c.cited(t, [2]string{"Why", spans(linkProject)}); len(granted) != 0 || len(missing) != 0 {
		t.Fatalf("through a symlinked project: granted %q missing %q, want nothing", granted, missing)
	}
}

func TestCitedPathsAdmitsCheckLines(t *testing.T) {
	c := newCitedTree(t)
	abs := citedMkdir(t, filepath.Join(c.sib, "src"))
	allow := PinGitC(DefaultImplementerAllowlist(""), c.W)
	const run = " go test ./parity/ -run TestParity/version"
	good := "SIB_SRC=" + abs + run
	under := "SIB_SRC=" + abs + "/sub OTHER=" + abs + run
	type tc struct {
		name, line string
		want       bool
	}
	cases := []tc{
		{"granted env value", good, true},
		{"under a granted path, two env words", under, true},
		{"value not granted", "SIB_SRC=" + c.sib + run, false},
		{"second value not granted", "SIB_SRC=" + abs + " B=" + c.sib + run, false},
		{"value climbs out", "SIB_SRC=" + abs + "/../x" + run, false},
		{"relative value", "SIB_SRC=src" + run, false},
		{"rest not allowed", "SIB_SRC=" + abs + " curl x", false},
		{"rest with an outside absolute path", "SIB_SRC=" + abs + " go test " + c.sib, false},
		{"comma", "SIB_SRC=" + abs + " go test -tags a,b ./x", false},
		{"parenthesis", "SIB_SRC=" + abs + " go test -run 'Test(A)' ./x", false},
		{"open parenthesis", "SIB_SRC=" + abs + " go test -run 'Test(' ./x", false},
		{"close parenthesis", "SIB_SRC=" + abs + " go test -run 'Test)' ./x", false},
		{"a star would make the entry a pattern", "SIB_SRC=" + abs + " go test -run 'Test*' ./x", false},
		{"variable in a value", "SIB_SRC=" + abs + "/$X" + run, false},
		{"quoted env word is a program name", `"SIB_SRC=` + abs + `"` + run, false},
		{"no env prefix", "go test ./parity/", false},
		// checkCommandRunnable alone passes a relative path out of the worktree.
		{"rest checkStage does not run", "SIB_SRC=" + abs + " go test ../other", false},
	}
	for _, name := range []string{"PATH", "HOME", "BASH_ENV", "ENV", "IFS", "GOFLAGS", "GOTOOLCHAIN", "GOROOT", "GOPATH", "GOCACHE", "LD_PRELOAD", "DYLD_LIBRARY_PATH", "GIT_DIR"} {
		cases = append(cases, tc{"name " + name, name + "=" + abs + run, false})
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			rows := sliceChecks(sectionsSliceJSON(t, "S04", [2]string{"Check", spans(tc.line)}), c.W, c.W)
			if len(rows) != 1 || rows[0].command != tc.line {
				t.Fatalf("rows %+v, want one row %q", rows, tc.line)
			}
			var want []string
			if tc.want {
				want = []string{"Bash(" + tc.line + ")"}
			}
			if got := admittedCheckLines(rows, []string{abs}, c.W, allow); !slices.Equal(got, want) {
				t.Fatalf("admitted %q, want %q", got, want)
			}
		})
	}
	twice := sliceChecks(sectionsSliceJSON(t, "S04", [2]string{"Check", spans(good, good)}), c.W, c.W)
	if got := admittedCheckLines(twice, []string{abs}, c.W, allow); len(twice) != 2 || !slices.Equal(got, []string{"Bash(" + good + ")"}) {
		t.Fatalf("%d rows of one line admitted %q, want one entry", len(twice), got)
	}
}

// TestCitedPathsAdmitsSlicerPySrcCheckLine checks the Check-line shape with the
// real SLICER_PY_SRC name: a granted directory is admitted as one exact entry,
// while an ungranted directory or a PATH= prefix is not (S1356, adj 1368).
// ork:passes-on-base
func TestCitedPathsAdmitsSlicerPySrcCheckLine(t *testing.T) {
	c := newCitedTree(t)
	abs := citedMkdir(t, filepath.Join(c.sib, "src"))
	allow := PinGitC(DefaultImplementerAllowlist(""), c.W)
	const run = " go test ./parity/ -run TestParity/version"
	good := "SLICER_PY_SRC=" + abs + run
	type tc struct {
		name, line string
		want       bool
	}
	for _, tc := range []tc{
		{"granted SLICER_PY_SRC", good, true},
		{"ungranted SLICER_PY_SRC", "SLICER_PY_SRC=" + c.sib + run, false},
		{"PATH in place of SLICER_PY_SRC", "PATH=" + abs + run, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rows := sliceChecks(sectionsSliceJSON(t, "S04", [2]string{"Check", spans(tc.line)}), c.W, c.W)
			if len(rows) != 1 || rows[0].command != tc.line {
				t.Fatalf("rows %+v, want one row %q", rows, tc.line)
			}
			var want []string
			if tc.want {
				want = []string{"Bash(" + tc.line + ")"}
			}
			if got := admittedCheckLines(rows, []string{abs}, c.W, allow); !slices.Equal(got, want) {
				t.Fatalf("admitted %q, want %q", got, want)
			}
		})
	}
	if !t.Failed() {
		t.Log("SLICER_PY_SRC check line admitted")
	}
}

func TestCitedPathsCheckCommandRunnable(t *testing.T) {
	const command = "SIB_SRC=/srv/sib go test ./parity/"
	if !checkCommandRunnable(command, "/w", []string{"Bash(go test*)", "Bash(" + command + ")"}) {
		t.Errorf("an exact entry does not make %q runnable", command)
	}
	if checkCommandRunnable(command, "/w", []string{"Bash(go test*)"}) {
		t.Errorf("%q is runnable with no exact entry", command)
	}
}

// The Workspace limit names the cited paths in both its forms, and the
// Reference copies section then denies only the other originals (step 4).
func TestCitedPathsBriefSentences(t *testing.T) {
	const words = " You may also read, but not change, these paths the slice cites (adj 1029): `/srv/a`, `/srv/b/f.md`."
	const original = "Do not read the original files in sibling repositories: the sandbox denies those paths."
	const narrowed = "Do not read other original files in sibling repositories: the sandbox denies every path outside the worktree except the cited paths above."
	for name, in := range refsBriefInputs() {
		for _, cited := range []bool{false, true} {
			t.Run(name+map[bool]string{false: " none", true: " cited"}[cited], func(t *testing.T) {
				in := in
				in.RefsDir, in.RefFiles = testRefsDir, []string{"python-ref/ids.py"}
				if cited {
					in.CitedPaths = []string{"/srv/a", "/srv/b/f.md"}
				}
				got, err := BuildBrief(in)
				if err != nil {
					t.Fatal(err)
				}
				_, limit, found := strings.Cut(got, "## Workspace limit\n\n")
				if !found {
					t.Fatal("no Workspace limit")
				}
				limit, _, _ = strings.Cut(limit, "\n")
				if strings.HasSuffix(limit, words) != cited {
					t.Errorf("Workspace limit %q; ends with the cited paths: want %v", limit, cited)
				}
				if strings.Contains(got, narrowed) != cited || strings.Contains(got, original) == cited {
					t.Errorf("Reference copies sentence is wrong for cited=%v", cited)
				}
			})
		}
	}
	// With no reference copies the limit still names the cited paths.
	in := baseBrief()
	in.CitedPaths = []string{"/srv/a", "/srv/b/f.md"}
	got, err := BuildBrief(in)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(got, words+"\n") || strings.Contains(got, "## Reference copies") {
		t.Error("a brief with no reference copies does not end its Workspace limit with the cited paths")
	}
}

// TestReadGrantBriefSaysWhatIsGranted: when a brief's only cited paths are owner
// grants, its sandbox sentence and its ork api sentence name them as owner grants
// (adj 1274). A brief with no grants keeps the cited-path wording.
func TestReadGrantBriefSaysWhatIsGranted(t *testing.T) {
	const grant = "/srv/granted"
	for _, granted := range []bool{false, true} {
		t.Run(map[bool]string{false: "cited only", true: "owner grants only"}[granted], func(t *testing.T) {
			in := baseBrief()
			in.Vendor = "claude"
			in.RefsDir, in.RefFiles = testRefsDir, []string{"python-ref/ids.py"}
			in.CitedPaths = []string{grant}
			citedAbove, citedHelp := "the cited paths above", "the paths the slice cites"
			if granted {
				in.ReadGrants = []string{grant}
				citedAbove, citedHelp = "the cited and owner-granted paths above", "the paths the slice cites or the owner granted"
			}
			got, err := BuildBrief(in)
			if err != nil {
				t.Fatal(err)
			}
			if want := "except " + citedAbove + "."; !strings.Contains(got, want) {
				t.Errorf("brief does not say %q", want)
			}
			helpers, _ := section(got, "## Helpers")
			if want := "also read " + citedHelp + ", given as absolute paths (adj 1273)."; !strings.Contains(helpers, want) {
				t.Errorf("helpers do not say %q", want)
			}
		})
	}
}

// pathsSliceJSON is the harness slice with more sections.
func pathsSliceJSON(t *testing.T, sections ...[2]string) string {
	t.Helper()
	var spec map[string]any
	if err := json.Unmarshal([]byte(sliceJSON()), &spec); err != nil {
		t.Fatal(err)
	}
	s := spec["slice"].(map[string]any)
	for _, section := range sections {
		s["sections"] = append(s["sections"].([]any), map[string]string{"heading": section[0], "body": section[1]})
	}
	b, err := json.Marshal(spec)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// pathsHarness answers `slicer show` on the project root with root and on the
// worktree with branch.
func pathsHarness(t *testing.T, root, branch string) *harness {
	t.Helper()
	t.Setenv("HOME", t.TempDir())
	return newHarness(t, serialHarness, func(o *harnessOpts) {
		o.routesFor = func(P, W string) []clitest.Route {
			return []clitest.Route{
				{Tool: "slicer", Args: []string{"show", item, "--json", "--lean", "--root", P}, Stdout: root},
				{Tool: "slicer", Args: []string{"show", item, "--json", "--lean", "--root", W}, Stdout: branch},
			}
		}
	})
}

func TestCitedPathsLaunchFailsOnMissing(t *testing.T) {
	gone := t.TempDir()
	a, b := filepath.Join(gone, "a.md"), filepath.Join(gone, "b.md")
	raw := pathsSliceJSON(t, [2]string{"Implement", spans(b, a)})
	h := pathsHarness(t, raw, sliceJSON())
	_, err := New(context.Background(), h.deps, h.cfg)
	want := "slice S04 cites paths that do not exist: " + a + ", " + b + "; fix the slice text or create them (adj 1029)"
	if err == nil || err.Error() != want {
		t.Fatalf("New: %v, want %q", err, want)
	}
	runs, lerr := h.store.List()
	if lerr != nil || len(runs) != 0 {
		t.Fatalf("store holds %d runs (%v), want none", len(runs), lerr)
	}
	if entries, _ := os.ReadDir(h.store.Dir); len(entries) != 0 {
		t.Fatalf("run dir left behind: %v", entries)
	}
}

func TestCitedPathsRoundGrantsClaudeRoles(t *testing.T) {
	for _, tc := range []struct {
		implementer, reviewer             string
		implementerClaude, reviewerClaude bool
	}{
		{"claude", "claude-local", true, true},
		{"codex", "grok", false, false},
		// The runnable list follows the implementer's vendor, not the reader's.
		{"claude", "codex", true, false},
		{"codex", "claude", false, true},
	} {
		t.Run(tc.implementer+" and "+tc.reviewer, func(t *testing.T) {
			d, e := t.TempDir(), t.TempDir()
			line := "SIB_SRC=" + d + " go test ./parity/ -run TestParity/version"
			entry := "Bash(" + line + ")"
			rootRaw := pathsSliceJSON(t, [2]string{"Why", spans(d)}, [2]string{"Check", spans(line)})
			branchRaw := pathsSliceJSON(t, [2]string{"Why", spans(d, e)}, [2]string{"Check", spans(line)})
			h := pathsHarness(t, rootRaw, branchRaw)
			h.cfg.Lineup[RoleImplementer][0].Vendor = tc.implementer
			h.cfg.Lineup[RoleReviewer][0].Vendor = tc.reviewer
			h.start()
			sentence := "these paths the slice cites (adj 1029): `" + d + "`."
			seen := map[string]bool{}
			for _, req := range h.runner.requests() {
				seen[req.Role] = true
				claude := tc.reviewerClaude
				if req.Role == RoleImplementer {
					claude = tc.implementerClaude
				}
				var want []string
				if claude {
					want = []string{d}
				}
				if !reflect.DeepEqual(req.CitedPaths, want) {
					t.Errorf("%s CitedPaths %q, want %q", req.Role, req.CitedPaths, want)
				}
				_, limit, _ := strings.Cut(req.Brief, "## Workspace limit\n\n")
				limit, _, _ = strings.Cut(limit, "\n")
				if got := strings.Contains(limit, "read, but not change") && strings.HasSuffix(limit, sentence); got != claude {
					t.Errorf("%s Workspace limit names the cited path: %v, want %v: %q", req.Role, got, claude, limit)
				}
				switch req.Role {
				case RoleImplementer:
					if got := slices.Contains(req.Allowlist, entry); got != claude {
						t.Errorf("implementer allowlist holds the Check entry: %v, want %v: %q", got, claude, req.Allowlist)
					}
					if got := strings.Contains(req.Brief, entry); got != claude {
						t.Errorf("implementer brief names the entry: %v, want %v", got, claude)
					}
				default:
					_, runnable, _ := strings.Cut(req.Brief, "## Implementer-runnable Check commands\n")
					runnable, _, _ = strings.Cut(runnable, "\n## ")
					if got := strings.Contains(runnable, line); got != tc.implementerClaude {
						t.Errorf("%s brief lists the line as runnable: %v, want %v: %q", req.Role, got, tc.implementerClaude, runnable)
					}
				}
			}
			if !seen[RoleImplementer] || !seen[RoleReviewer] {
				t.Fatalf("roles run: %v", seen)
			}
		})
	}
}

// A fallback row or a part may change the vendor between rounds: the newest
// implementing round is the one whose commands a later brief lists.
func TestCitedPathsImplementedBy(t *testing.T) {
	rec := runrec.Record{Roles: []runrec.RoleRecord{
		{Role: RoleImplementer, Vendor: "codex"},
		{Role: RolePart, Vendor: "claude"},
		{Role: RoleReviewer, Vendor: "grok"},
	}}
	if got := implementedBy(rec); got != "claude" {
		t.Errorf("implementedBy %q, want the newest part round's claude", got)
	}
	if got := implementedBy(runrec.Record{}); got != "" {
		t.Errorf("implementedBy %q with no round, want empty", got)
	}
}

func TestCitedPathsRoundPausesOnMissing(t *testing.T) {
	d := filepath.Join(t.TempDir(), "sib")
	citedMkdir(t, d)
	h := pathsHarness(t, pathsSliceJSON(t, [2]string{"Why", spans(d)}), sliceJSON())
	e, err := New(context.Background(), h.deps, h.cfg)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(d); err != nil {
		t.Fatal(err)
	}
	if err := e.Run(context.Background()); err != nil {
		t.Fatal(err)
	}
	rec := requireState(t, e, runrec.StatePaused)
	if !strings.Contains(rec.Reason, d) || !strings.Contains(rec.Reason, "cited paths") {
		t.Errorf("pause reason %q does not name %s", rec.Reason, d)
	}
	if got := h.runner.roles(); len(got) != 0 {
		t.Errorf("roles started: %v", got)
	}
}

// askFirst makes the implementer ask the owner one question. The engine runs the
// implementer again after the first question, so the question comes twice (as in
// TestANonEmptyOwnerNeededPausesTheSliceAndAnAnswerResumesTheRole); the rounds after
// those two get the default result.
func askFirst(req Request, n int) (Result, error) {
	if n < 2 {
		return Result{Exit: ExitOK, Session: "sess-implementer", Report: withQuestion(implReport)}, nil
	}
	return Result{}, nil
}

// readCheck is the slice's Check line in the read-grant tests. Its env value is a
// quoted path under dir that does not exist, so the slice cites nothing before a
// grant (a missing quoted Go literal is skipped, adj 1148).
func readCheck(dir string) string {
	return `SIB_SRC="` + filepath.Join(dir, "src") + `" go test ./parity/ -run TestParity/version`
}

// readGrantRun starts a run of a vendor lineup whose first implementer round asks
// one question. The Check line runs over dir. Later rounds call later, if it is
// set, before they return their default result.
func readGrantRun(t *testing.T, vendor, dir string, later func(req Request, n int)) (*harness, *Engine) {
	t.Helper()
	raw := pathsSliceJSON(t, [2]string{"Check", spans(readCheck(dir))})
	// A slice with a Check row makes the gate list the worktree's files, which
	// pathsHarness has no route for.
	t.Setenv("HOME", t.TempDir())
	h := newHarness(t, serialHarness, func(o *harnessOpts) {
		o.routesFor = func(P, W string) []clitest.Route {
			return []clitest.Route{
				{Tool: "slicer", Args: []string{"show", item, "--json", "--lean", "--root", P}, Stdout: raw},
				{Tool: "slicer", Args: []string{"show", item, "--json", "--lean", "--root", W}, Stdout: raw},
				{Tool: "git", Args: []string{"-C", W, "ls-files", "--cached", "--others", "--exclude-standard", "-z"}},
			}
		}
	})
	h.cfg.Lineup[RoleImplementer][0].Vendor = vendor
	h.cfg.Lineup[RoleReviewer][0].Vendor = vendor
	h.runner.script = func(req Request, n int) (Result, error) {
		if n < 2 {
			return askFirst(req, n)
		}
		if later != nil {
			later(req, n)
		}
		return Result{}, nil
	}
	return h, h.start()
}

// stagedCopy reports whether the role's temp dir holds ork's copy of path (adj 1079).
func stagedCopy(req Request, path string) bool {
	_, err := os.Stat(filepath.Join(req.TMPDir, "cited", path))
	return err == nil
}

// briefLimit is the first line of the brief's Workspace limit section.
func briefLimit(brief string) string {
	_, limit, _ := strings.Cut(brief, "## Workspace limit\n\n")
	limit, _, _ = strings.Cut(limit, "\n")
	return limit
}

// TestReadGrantRefusesPaths: an owner read grant that is not readable is refused
// with an error that names the path, and the run stays paused with no answer
// recorded (adj 1030, adj 1036, adj 1274).
func TestReadGrantRefusesPaths(t *testing.T) {
	h := pathsHarness(t, sliceJSON(), sliceJSON())
	home := os.Getenv("HOME")
	root := filepath.Dir(h.P)
	sib := citedMkdir(t, filepath.Join(root, "sib"))
	ssh := citedMkdir(t, filepath.Join(home, ".ssh"))
	link := filepath.Join(sib, "to-home")
	if err := os.Symlink(home, link); err != nil {
		t.Fatal(err)
	}
	// A file the daemon cannot read is refused at once, not at the round that copies it.
	locked := citedFile(t, filepath.Join(sib, "locked.md"))
	if err := os.Chmod(locked, 0); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(locked, 0o600) })
	h.runner.script = askFirst
	e := h.start()
	for _, tc := range []struct{ name, path, also string }{
		{"relative path", "sib", ""},
		{"missing path", filepath.Join(root, "gone"), ""},
		{"relative missing path", "../gone", filepath.Join(root, "gone")},
		{"unreadable file", locked, ""},
		{"home dir", home, ""},
		{"dot entry under home", ssh, ""},
		{"system dir", "/etc", ""},
		{"project root", h.P, ""},
		{"run store", h.store.Dir, ""},
		{"symlink to a refused target", link, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			err := e.Answer(context.Background(), "8", tc.path)
			if err == nil || !strings.Contains(err.Error(), tc.path) || tc.also != "" && !strings.Contains(err.Error(), tc.also) {
				t.Fatalf("Answer with read path %q: %v, want an error that names it and %q", tc.path, err, tc.also)
			}
			rec := requireState(t, e, runrec.StatePaused)
			if q := rec.Questions[0]; q.Answer != "" || len(q.ReadPaths) != 0 {
				t.Fatalf("an answer was recorded: %+v", q)
			}
		})
	}
}

// TestReadGrantDropsReadablePaths: a path in the worktree or under the project's
// .scratch is readable already, so the answer takes it without an error and
// grants nothing. A ../ path is resolved against the project root and granted as
// its absolute path.
func TestReadGrantDropsReadablePaths(t *testing.T) {
	h := pathsHarness(t, sliceJSON(), sliceJSON())
	h.runner.script = askFirst
	e := h.start()
	inW := citedFile(t, filepath.Join(h.W, "internal", "in.go"))
	scratch := citedFile(t, filepath.Join(h.P, ".scratch", "note.md"))
	sib := citedMkdir(t, filepath.Join(filepath.Dir(h.P), "sib"))
	if err := e.Answer(context.Background(), "8", inW, scratch, "../sib"); err != nil {
		t.Fatal(err)
	}
	rec := requireState(t, e, runrec.StateAwaitingApproval)
	if q := rec.Questions[0]; !reflect.DeepEqual(q.ReadPaths, []string{sib}) {
		t.Fatalf("ReadPaths %q, want only the ../ path as %q", q.ReadPaths, sib)
	}
}

// TestReadGrantReachesEveryLaterRound: an answer's read grants reach every later
// round of the run. A Claude lineup gets the directory and the file as cited paths,
// its brief names them as owner grants, and its Check line runs over the
// directory. A codex lineup gets a copy of the file and no grant. The path that
// only the answer text names reaches no request, and no round before the answer
// has either grant.
func TestReadGrantReachesEveryLaterRound(t *testing.T) {
	for _, vendor := range []string{"claude", "codex"} {
		t.Run(vendor, func(t *testing.T) {
			sib := citedMkdir(t, filepath.Join(t.TempDir(), "sib"))
			dir := citedMkdir(t, filepath.Join(sib, "parity"))
			file := citedFile(t, filepath.Join(sib, "docs", "tui.md"))
			third := citedFile(t, filepath.Join(sib, "third.md"))
			entry := "Bash(" + readCheck(dir) + ")"
			h, e := readGrantRun(t, vendor, dir, nil)
			before := h.runner.requests()
			for _, pre := range before {
				if len(pre.CitedPaths) != 0 || slices.Contains(pre.Allowlist, entry) || stagedCopy(pre, file) {
					t.Fatalf("a round before the answer has a grant: cited %q, allowlist names the Check line %v, copy %v",
						pre.CitedPaths, slices.Contains(pre.Allowlist, entry), stagedCopy(pre, file))
				}
			}
			if err := e.Answer(context.Background(), "use the parity fixtures; "+third+" is the reference", dir, file); err != nil {
				t.Fatal(err)
			}
			requireState(t, e, runrec.StateAwaitingApproval)
			later := h.runner.requests()[len(before):]
			if len(later) == 0 {
				t.Fatal("no round after the answer")
			}
			want := []string{dir, file}
			slices.Sort(want)
			for _, req := range later {
				if !stagedCopy(req, file) || stagedCopy(req, third) {
					t.Errorf("%s: copy of the granted file %v, of the path named only in the text %v", req.Role, stagedCopy(req, file), stagedCopy(req, third))
				}
				if !strings.Contains(req.Brief, "the slice cites or the owner granted") {
					t.Errorf("%s: the cited copies section does not say the owner granted the file", req.Role)
				}
				if vendor != "claude" {
					if len(req.CitedPaths) != 0 || strings.Contains(briefLimit(req.Brief), "owner granted") {
						t.Errorf("%s: a codex round has a grant: cited %q", req.Role, req.CitedPaths)
					}
					continue
				}
				if !reflect.DeepEqual(req.CitedPaths, want) {
					t.Errorf("%s: CitedPaths %q, want %q", req.Role, req.CitedPaths, want)
				}
				if limit := briefLimit(req.Brief); !strings.Contains(limit, "owner granted") || !strings.Contains(limit, dir) || !strings.Contains(limit, file) {
					t.Errorf("%s: Workspace limit does not name the owner grants: %q", req.Role, limit)
				}
				if req.Role == RoleImplementer {
					if !slices.Contains(req.Allowlist, entry) {
						t.Errorf("implementer allowlist lacks the Check line over the directory: %q", req.Allowlist)
					}
					continue
				}
				_, runnable, _ := strings.Cut(req.Brief, "## Implementer-runnable Check commands\n")
				runnable, _, _ = strings.Cut(runnable, "\n## ")
				if !strings.Contains(runnable, readCheck(dir)) {
					t.Errorf("%s brief does not list the Check line as runnable: %q", req.Role, runnable)
				}
			}
		})
	}
}

// TestReadGrantDeletedPathDoesNotPauseTheRun: a granted file that is deleted before
// a later round is left out of that round, and the run goes on.
func TestReadGrantDeletedPathDoesNotPauseTheRun(t *testing.T) {
	sib := citedMkdir(t, filepath.Join(t.TempDir(), "sib"))
	dir := citedMkdir(t, filepath.Join(sib, "parity"))
	file := citedFile(t, filepath.Join(sib, "docs", "tui.md"))
	h, e := readGrantRun(t, "claude", dir, func(req Request, n int) {
		if req.Role == RoleImplementer && n == 2 {
			_ = os.Remove(file) // a failed remove leaves file granted, and the check below fails
		}
	})
	before := len(h.runner.requests())
	if err := e.Answer(context.Background(), "8", dir, file); err != nil {
		t.Fatal(err)
	}
	requireState(t, e, runrec.StateAwaitingApproval)
	for _, req := range h.runner.requests()[before:] {
		if req.Role == RoleImplementer {
			continue // the resumed implementer still had the file
		}
		if !reflect.DeepEqual(req.CitedPaths, []string{dir}) {
			t.Errorf("%s after the file was deleted: CitedPaths %q, want %q", req.Role, req.CitedPaths, []string{dir})
		}
	}
}

// S1135 (adj 1273): a brief with cited paths says ork api outline, sym and refs
// read them by absolute path; a brief without cited paths has no such sentence.
func TestCitedPathsBriefNamesOrkAPI(t *testing.T) {
	const sentence = "`ork api outline`, `sym` and `refs` also read the paths the slice cites, given as absolute paths (adj 1273)."
	for _, tc := range []struct {
		name  string
		cited []string
		want  int
	}{
		{"with cited paths", []string{"/cited/ids.py"}, 1},
		{"without cited paths", nil, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			in := baseBrief()
			in.CitedPaths = tc.cited
			brief, err := BuildBrief(in)
			if err != nil {
				t.Fatal(err)
			}
			helpers, _ := section(brief, "## Helpers")
			if n := strings.Count(helpers, sentence); n != tc.want {
				t.Fatalf("sentence count = %d, want %d in helpers %q", n, tc.want, helpers)
			}
		})
	}
}
