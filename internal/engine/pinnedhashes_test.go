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

const pinnedHashAdvice = "These tests pin a sha256 of output from a function that a Files path declares, or of a brief that can embed a role prompt in Files, so a slice that changes that output turns them red until the hash is updated. For each line above where the slice changes the output, write a Finding: line after the slice's Ready: add the test file to Files and an Implement step that updates the hash. This list is advisory."

func writePinnedFixture(t *testing.T, root string) {
	t.Helper()
	writePinnedFile(t, root, "p/out.go", "package p\nfunc Build() string { return \"out\" }\nfunc Other() string { return \"other\" }\n")
	writePinnedFile(t, root, "p/out_test.go", `package p
import ("crypto/sha256"; "fmt"; "testing")
func TestPinned(t *testing.T) {
 if got := fmt.Sprintf("%x", sha256.Sum256([]byte(Build()))); got != "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef" { t.Fatal(got) }
}
func TestPlain(t *testing.T) { t.Log(Build()) }
func TestSelfExcluded(t *testing.T) { TestPinned(t); _ = "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef" }
`)
}

func writePinnedFile(t *testing.T, root, path, body string) {
	t.Helper()
	path = filepath.Join(root, path)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func pinnedFinding(test, testPath, function, path string) string {
	return "- `" + test + "` (`" + testPath + "`) compares a sha256 of what `" + function + "` (`" + path + "`) returns; if this slice changes that output, list the test file in Files and say in Implement that its hash is updated."
}

func TestPinnedHashTestFindings(t *testing.T) {
	root := t.TempDir()
	writePinnedFixture(t, root)
	writePinnedFile(t, root, "p/out.txt", "package p\nfunc Build() {}")
	for _, c := range []struct {
		name, files, implement string
		want                   []string
	}{
		{"changed", "- `p/out.go:1-5` (`Build`)", "", []string{pinnedFinding("TestPinned", "p/out_test.go", "Build", "p/out.go")}},
		{"named", "- `p/out.go`", "Update TestPinned", nil},
		{"read only", "- `p/out.go` (`Build`; READ ONLY)", "", nil},
		{"reuse", "- `p/out.go` (`Build`; Reuse)", "", nil},
		{"test file", "- `p/out_test.go`", "", nil},
		{"missing", "- `p/missing.go`", "", nil},
		{"outside", "- `../" + filepath.Base(root) + "/p/out.go`", "", nil},
		{"absolute", "- `" + filepath.Join(root, "p/out.go") + "`", "", nil},
		{"not Go", "- `p/out.txt`", "", nil},
	} {
		t.Run(c.name, func(t *testing.T) {
			raw := sectionsSliceJSON(t, "S1", [2]string{"Files", c.files}, [2]string{"Implement", c.implement})
			if got := pinnedHashTestFindings(root, raw); !reflect.DeepEqual(got, c.want) {
				t.Fatalf("got %q, want %q", got, c.want)
			}
		})
	}
	// Each case changes one property of the positive fixture.
	hash := "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"
	for _, c := range []struct{ name, path, old, replacement string }{
		{"unparsable source", "p/out.go", "func Build()", "func Build("},
		{"unparsable test", "p/out_test.go", "func TestPinned(t *testing.T)", "func TestPinned("},
		{"no call", "p/out_test.go", "Build()", "Unknown()"},
		{"uppercase hash", "p/out_test.go", hash, strings.ToUpper(hash)},
		{"short hash", "p/out_test.go", hash, hash[:63]},
		{"not a test", "p/out_test.go", "func TestPinned", "func Helper"},
	} {
		t.Run(c.name, func(t *testing.T) {
			root := t.TempDir()
			writePinnedFixture(t, root)
			body, err := os.ReadFile(filepath.Join(root, c.path))
			if err != nil {
				t.Fatal(err)
			}
			writePinnedFile(t, root, c.path, strings.Replace(string(body), c.old, c.replacement, 1))
			files := "- `p/out.go`"
			if got := pinnedHashTestFindings(root, sectionsSliceJSON(t, "S1", [2]string{"Files", files})); got != nil {
				t.Fatalf("got %q, want nil", got)
			}
		})
	}
}

func TestPinnedHashTestFindingsOrder(t *testing.T) {
	root := t.TempDir()
	writePinnedFile(t, root, "p/out.go", "package p\ntype T struct{}\nfunc (T) Zebra() {}\nfunc Alpha() {}")
	writePinnedFile(t, root, "p/next.go", "package p\nfunc Next() {}")
	hash := strings.Repeat("a", 64)
	writePinnedFile(t, root, "p/z_test.go", "package p\nvar x T\nfunc TestZ() { x.Zebra(); Alpha(); _ = `"+hash+"`; _ = `"+hash+"` }\nfunc TestA() { x.Zebra(); _ = `"+hash+"` }")
	writePinnedFile(t, root, "p/a_test.go", "package p\nfunc TestFirst() { Alpha(); _ = `"+hash+"` }\nfunc TestNext() { Next(); _ = `"+hash+"` }")
	writePinnedFile(t, root, "p/bad_test.go", "package p\nfunc TestBad(")
	want := []string{pinnedFinding("TestNext", "p/a_test.go", "Next", "p/next.go"), pinnedFinding("TestFirst", "p/a_test.go", "Alpha", "p/out.go"), pinnedFinding("TestZ", "p/z_test.go", "Alpha", "p/out.go"), pinnedFinding("TestA", "p/z_test.go", "Zebra", "p/out.go")}
	raw := sectionsSliceJSON(t, "S1", [2]string{"Files", "- `p/next.go`\n- `p/out.go`\n- `p/out.go`"})
	if got := pinnedHashTestFindings(root, raw); !reflect.DeepEqual(got, want) {
		t.Fatalf("got %q, want %q", got, want)
	}
}

func TestPinnedHashTestFindingsReceiver(t *testing.T) {
	root := t.TempDir()
	writePinnedFile(t, root, "p/run.go", "package p\ntype Engine struct{}\nfunc (Engine) Run() {}\nfunc Build() {}\n")
	writePinnedFile(t, root, "p/other.go", "package p\ntype Other struct{}\nfunc (Other) Run() {}\n")
	hash := strings.Repeat("a", 64)
	writePinnedFile(t, root, "p/run_test.go", "package p\nimport (\"testing\"; \"example.com/q\")\nfunc TestEngineRun(t *testing.T) { e := Engine{}; e.Run(); _ = `"+hash+"` }\nfunc TestSubtest(t *testing.T) { t.Run(\"x\", func(t *testing.T) {}); _ = `"+hash+"` }\nfunc TestOtherRun(t *testing.T) { o := Other{}; o.Run(); _ = `"+hash+"` }\nfunc TestImportedBuild(t *testing.T) { q.Build(); _ = `"+hash+"` }\n")
	want := []string{pinnedFinding("TestEngineRun", "p/run_test.go", "Run", "p/run.go")}
	if got := pinnedHashTestFindings(root, sectionsSliceJSON(t, "S1", [2]string{"Files", "- `p/run.go`"})); !reflect.DeepEqual(got, want) {
		t.Fatalf("got %q, want %q", got, want)
	}
}

func TestPinnedHashTestFindingsExternalPackage(t *testing.T) {
	root := t.TempDir()
	writePinnedFile(t, root, "go.mod", "module example.com/m\n")
	writePinnedFile(t, root, "p/run.go", "package p\ntype Engine struct{}\nfunc (Engine) Run() {}\nfunc Build() {}\n")
	hash := strings.Repeat("a", 64)
	writePinnedFile(t, root, "p/ext_test.go", "package p_test\nimport (\"testing\"; p \"example.com/m/p\"; q \"example.com/m/q\")\nfunc TestExtBuild(t *testing.T) { p.Build(); _ = `"+hash+"` }\nfunc TestExtRun(t *testing.T) { e := p.Engine{}; e.Run(); _ = `"+hash+"` }\nfunc TestExtOtherBuild(t *testing.T) { q.Build(); _ = `"+hash+"` }\n")
	want := []string{pinnedFinding("TestExtBuild", "p/ext_test.go", "Build", "p/run.go"), pinnedFinding("TestExtRun", "p/ext_test.go", "Run", "p/run.go")}
	if got := pinnedHashTestFindings(root, sectionsSliceJSON(t, "S1", [2]string{"Files", "- `p/run.go`"})); !reflect.DeepEqual(got, want) {
		t.Fatalf("got %q, want %q", got, want)
	}
}

func pinnedPromptFinding(test, prompt string) string {
	return "- `" + test + "` (`internal/engine/brief_test.go`) compares a sha256 of what `BuildBrief` (`internal/engine/brief.go`) returns, and that brief can embed `" + prompt + "`; if this slice changes that output, list the test file in Files and say in Implement that its hash is updated."
}

func TestPinnedHashTestFindingsRolePrompt(t *testing.T) {
	root := t.TempDir()
	writePinnedFile(t, root, "internal/engine/brief.go", "package engine\nfunc BuildBrief() string { return \"b\" }\nfunc Other() string { return \"o\" }\n")
	hash := strings.Repeat("a", 64)
	writePinnedFile(t, root, "internal/engine/brief_test.go", "package engine\nimport \"testing\"\nfunc TestPinnedBrief(t *testing.T) { _ = `"+hash+"`; _ = BuildBrief() }\nfunc TestPinnedOther(t *testing.T) { _ = `"+hash+"`; _ = Other() }\nfunc TestPlainBrief(t *testing.T) { _ = BuildBrief() }\n")
	for _, p := range []string{"implementer", "reviewer", "carve", "local-system"} {
		writePinnedFile(t, root, "internal/roles/prompts/"+p+".md", "# "+p+"\n")
	}
	writePinnedFile(t, root, "docs/x.md", "# x\n")
	for _, c := range []struct {
		name, files, implement string
		want                   []string
	}{
		{"implementer", "- `internal/roles/prompts/implementer.md`", "", []string{pinnedPromptFinding("TestPinnedBrief", "internal/roles/prompts/implementer.md")}},
		{"anchored", "- `internal/roles/prompts/carve.md:3`", "", []string{pinnedPromptFinding("TestPinnedBrief", "internal/roles/prompts/carve.md")}},
		{"two prompts", "- `internal/roles/prompts/implementer.md`\n- `internal/roles/prompts/reviewer.md`", "", []string{pinnedPromptFinding("TestPinnedBrief", "internal/roles/prompts/implementer.md")}},
		{"local system", "- `internal/roles/prompts/local-system.md`", "", nil},
		{"read only", "- `internal/roles/prompts/implementer.md` (`x`; READ ONLY)", "", nil},
		{"reuse", "- `internal/roles/prompts/implementer.md` (`x`; Reuse)", "", nil},
		{"missing", "- `internal/roles/prompts/missing.md`", "", nil},
		{"outside prompts", "- `docs/x.md`", "", nil},
		{"already named", "- `internal/roles/prompts/implementer.md`", "Update TestPinnedBrief", nil},
	} {
		t.Run(c.name, func(t *testing.T) {
			raw := sectionsSliceJSON(t, "S1", [2]string{"Files", c.files}, [2]string{"Implement", c.implement})
			if got := pinnedHashTestFindings(root, raw); !reflect.DeepEqual(got, c.want) {
				t.Fatalf("got %q, want %q", got, c.want)
			}
		})
	}
}

func TestPinnedHashSection(t *testing.T) {
	for _, findings := range []map[string][]string{nil, {"S1": nil}} {
		if got := pinnedHashSection(findings); got != nil {
			t.Fatalf("got %+v, want nil", got)
		}
	}
	want := &BriefSection{Title: "Pinned output hashes", Body: "- S1: a\n- S1: b\n- S2: c\n\n" + pinnedHashAdvice}
	if got := pinnedHashSection(map[string][]string{"S2": {"- c"}, "S1": {"- a", "- b"}}); !reflect.DeepEqual(got, want) {
		t.Fatalf("got %+v, want %+v", got, want)
	}
}

func TestSpecCheckBriefListsPinnedHashTests(t *testing.T) {
	for _, named := range []bool{false, true} {
		t.Run(map[bool]string{false: "listed", true: "already named"}[named], func(t *testing.T) {
			tests := ""
			if named {
				tests = "Update TestPinned"
			}
			h := newHarness(t, func(o *harnessOpts) {
				o.routesFor = func(P, W string) []clitest.Route {
					writePinnedFixture(t, P)
					return []clitest.Route{
						{Tool: "git", Args: []string{"-C", P, "rev-parse", "HEAD"}, Stdout: "abc"},
						{Tool: "git", Args: []string{"-C", P, "rev-parse", "--show-prefix"}},
						{Tool: "git", Args: []string{"-C", P, "status", "--porcelain"}, Prefix: true},
						{Tool: "slicer", Args: []string{"log"}, Prefix: true, Stdout: `[]`},
						{Tool: "slicer", Args: []string{"show", "S10"}, Prefix: true, Stdout: sectionsSliceJSON(t, "S10", [2]string{"Files", "- `p/out.go:1-5` (`Build`)"}, [2]string{"Implement", tests})},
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
			heading := "\n## Pinned output hashes\n"
			if named {
				if strings.Contains(brief, heading) {
					t.Fatal("unexpected pinned hash section")
				}
				return
			}
			if n := strings.Count(brief, heading); n != 1 {
				t.Fatalf("%d Pinned output hashes sections, want 1", n)
			}
			_, body, _ := strings.Cut(brief, heading)
			body, _, _ = strings.Cut(body, "\n## ")
			want := "\n- S10: " + strings.TrimPrefix(pinnedFinding("TestPinned", "p/out_test.go", "Build", "p/out.go"), "- ") + "\n\n" + pinnedHashAdvice + "\n"
			if body != want {
				t.Fatalf("body %q, want %q", body, want)
			}
		})
	}
}
