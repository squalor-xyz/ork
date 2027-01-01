// SPDX-License-Identifier: GPL-3.0-or-later

package engine

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeProjectDirFixture(t *testing.T, root string) string {
	t.Helper()
	sub := filepath.Join(root, "sub")
	if err := os.MkdirAll(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	write := func(p, s string) {
		if err := os.WriteFile(p, []byte(s), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	var rootReadme strings.Builder
	for i := 0; i < 9; i++ {
		rootReadme.WriteString("root line\n")
	}
	write(filepath.Join(root, "README.md"), rootReadme.String())
	write(filepath.Join(sub, "p.go"), resolveGoFixture)
	var subReadme strings.Builder
	for i := 0; i < 11; i++ {
		subReadme.WriteString("sub line\n")
	}
	subReadme.WriteString("## Column map\n")
	write(filepath.Join(sub, "README.md"), subReadme.String())
	write(filepath.Join(sub, "p_test.go"), "package p\n\nimport (\n\t\"os\"\n\t\"os/exec\"\n\t\"testing\"\n)\n\nfunc TestList(t *testing.T) {\n\t_, _ = os.ReadDir(\"testdata\")\n\t_ = exec.Command(\"true\")\n}\n")
	return sub
}

func projectDirBrief(t *testing.T, root, sub, implement string) BriefInput {
	t.Helper()
	in := baseBrief()
	in.SliceID = "S1"
	in.Worktree = root
	in.CheckDir = sub
	in.SliceJSON = sectionsSliceJSON(t, "S1",
		[2]string{"Files", "- `p.go:4-5`\n- `README.md:12`\n- `testdata/x.txt` (new)\n"},
		[2]string{"Implement", implement + "\n"})
	return in
}

func TestBriefResolvesAnchorsInProjectFolder(t *testing.T) {
	root := t.TempDir()
	sub := writeProjectDirFixture(t, root)
	const good = "1. In `README.md:12`, replace `## Column map`. Call `f()`."
	for _, role := range []string{RoleImplementer, RoleReviewer} {
		in := projectDirBrief(t, root, sub, good)
		in.Role = role
		got, err := BuildBrief(in)
		if err != nil {
			t.Fatal(err)
		}
		if _, has := section(got, "## Implement anchors"); has {
			t.Fatalf("%s brief has ## Implement anchors:\n%s", role, got)
		}
	}
	in := projectDirBrief(t, root, sub, good)
	got, err := BuildBrief(in)
	if err != nil {
		t.Fatal(err)
	}
	body, ok := section(got, "## Files resolution")
	if !ok {
		t.Fatalf("no Files resolution:\n%s", got)
	}
	if !strings.Contains(body, "p.go  8 lines") || !strings.Contains(body, "func  F") {
		t.Fatalf("Files resolution lacks p.go F:\n%s", body)
	}
	if !strings.Contains(body, "README.md  12 lines") {
		t.Fatalf("Files resolution lacks sub README 12 lines:\n%s", body)
	}
	if !strings.Contains(body, "Locked testdata:") || !strings.Contains(body, "`testdata/x.txt`") {
		t.Fatalf("Files resolution lacks Locked testdata:\n%s", body)
	}
	if !strings.Contains(body, "`p.go` defines `F`") || strings.Contains(body, "sub/p.go") {
		t.Fatalf("Files resolution lacks p.go defines F (or names sub/p.go):\n%s", body)
	}
	for _, role := range []string{RoleImplementer, RoleReviewer} {
		in := projectDirBrief(t, root, sub, "1. In `README.md:2`, replace `## Column map`.")
		in.Role = role
		got, err := BuildBrief(in)
		if err != nil {
			t.Fatal(err)
		}
		body, has := section(got, "## Implement anchors")
		if !has || !strings.Contains(body, "12") {
			t.Fatalf("%s drift brief = %q", role, body)
		}
	}
	in = projectDirBrief(t, root, sub, good)
	in.CheckDir = filepath.Join(t.TempDir(), "outside")
	got, err = BuildBrief(in)
	if err != nil {
		t.Fatal(err)
	}
	body, _ = section(got, "## Files resolution")
	if !strings.Contains(body, "README.md  9 lines") {
		t.Fatalf("outside CheckDir should read root README:\n%s", body)
	}
}

func TestBriefDirtyNoteInProjectFolder(t *testing.T) {
	root := t.TempDir()
	sub := writeProjectDirFixture(t, root)
	in := projectDirBrief(t, root, sub, "1. Edit `p.go:4-5`.")
	in.DirtyPaths = []string{"sub/p.go"}
	got, err := BuildBrief(in)
	if err != nil {
		t.Fatal(err)
	}
	body, _ := section(got, "## Files resolution")
	if !strings.Contains(body, "Uncommitted changes:") || !strings.Contains(body, "`p.go`") {
		t.Fatalf("dirty sub/p.go missing note:\n%s", body)
	}
	in.DirtyPaths = []string{"p.go"}
	got, err = BuildBrief(in)
	if err != nil {
		t.Fatal(err)
	}
	body, _ = section(got, "## Files resolution")
	if strings.Contains(body, "Uncommitted changes:") {
		t.Fatalf("root p.go should not draw note:\n%s", body)
	}
	cafe := filepath.Join(root, "café")
	if err := os.MkdirAll(cafe, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(cafe, "p.go"), []byte(resolveGoFixture), 0o644); err != nil {
		t.Fatal(err)
	}
	in.CheckDir = cafe
	// uncommittedPaths already decoded the porcelain quoting, so
	// DirtyPaths holds the decoded path.
	in.DirtyPaths = []string{"café/p.go"}
	got, err = BuildBrief(in)
	if err != nil {
		t.Fatal(err)
	}
	body, _ = section(got, "## Files resolution")
	if !strings.Contains(body, "Uncommitted changes:") || !strings.Contains(body, "`p.go`") {
		t.Fatalf("quoted café dirty path missing note:\n%s", body)
	}
	// A path whose decoded form still carries literal quotes (porcelain
	// ` M "\"sub/p.go\""`) is outside the project folder and must not
	// match after a second decode.
	in.CheckDir = sub
	in.DirtyPaths = []string{`"sub/p.go"`}
	got, err = BuildBrief(in)
	if err != nil {
		t.Fatal(err)
	}
	body, _ = section(got, "## Files resolution")
	if strings.Contains(body, "Uncommitted changes:") {
		t.Fatalf("literal-quote dirty path should not draw note:\n%s", body)
	}
}
