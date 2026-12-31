// SPDX-License-Identifier: GPL-3.0-or-later

package codemap

import (
	"encoding/json"
	"errors"
	"fmt"
	"go/parser"
	"go/scanner"
	"go/token"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
)

func writeFile(t *testing.T, path, body string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestNamedTarget(t *testing.T) {
	base := t.TempDir()
	root := filepath.Join(base, "root")
	writeFile(t, filepath.Join(base, "a.go"), "package p\nfunc F() {}\n")
	writeFile(t, filepath.Join(root, "a.go"), "package p\n\nfunc F() {\n\n\n\n\n\n}\nvar V = 1\n")
	writeFile(t, filepath.Join(root, "dup.go"), "package p\nfunc F() {}\nfunc F() {}\n")
	writeFile(t, filepath.Join(root, "d.md"), "## Slice state machine\n\nheading text\n\n## Other heading\n\nS851 begins here.\nsecond line\nthird line\n")
	writeFile(t, filepath.Join(root, "a.txt"), "func F() {}\n")
	for _, tc := range []struct {
		label, path, note, kind, name string
		start, end                    int
		ok                            bool
	}{
		{"func", "a.go", "(`F`; read only)", "func", "F", 3, 9, true},
		{"first identifier", "a.go", "(`not an identifier`, `F`, `V`)", "func", "F", 3, 9, true},
		{"value", "a.go", "(`V`)", "var", "V", 10, 10, true},
		{"no identifier", "a.go", "(F)", "", "", 0, 0, false},
		{"unknown", "a.go", "(`Missing`)", "", "", 0, 0, false},
		{"duplicate", "dup.go", "(`F`)", "", "", 0, 0, false},
		{"heading", "d.md", "(Slice state machine; render fixture list)", "h2", "Slice state machine", 1, 4, true},
		{"paragraph", "d.md", "(the S851 paragraph)", "paragraph", "S851 begins here.", 7, 9, true},
		{"missing", "missing.go", "(`F`)", "", "", 0, 0, false},
		{"outside", "../a.go", "(`F`)", "", "", 0, 0, false},
		{"unsupported", "a.txt", "(`F`)", "", "", 0, 0, false},
		{"directory", ".", "(`F`)", "", "", 0, 0, false},
	} {
		t.Run(tc.label, func(t *testing.T) {
			kind, name, start, end, ok := NamedTarget(root, tc.path, tc.note)
			if kind != tc.kind || name != tc.name || start != tc.start || end != tc.end || ok != tc.ok {
				t.Fatalf("target = %q %q %d-%d %v; want %q %q %d-%d %v", kind, name, start, end, ok, tc.kind, tc.name, tc.start, tc.end, tc.ok)
			}
		})
	}
}

// S1492: every backticked identifier that resolves is a target.
func TestNamedTargets(t *testing.T) {
	base := t.TempDir()
	root := filepath.Join(base, "root")
	writeFile(t, filepath.Join(base, "a.go"), "package p\nfunc F() {}\n")
	writeFile(t, filepath.Join(root, "a.go"), "package p\n\nfunc F() {\n\n\n\n\n\n}\nvar V = 1\n")
	writeFile(t, filepath.Join(root, "dup.go"), "package p\nfunc F() {}\nfunc F() {}\n")
	writeFile(t, filepath.Join(root, "d.md"), "## Slice state machine\n\nheading text\n\n## Other heading\n\nS851 begins here.\nsecond line\nthird line\n")
	writeFile(t, filepath.Join(root, "a.txt"), "func F() {}\n")
	f := Target{Kind: "func", Name: "F", Start: 3, End: 9}
	v := Target{Kind: "var", Name: "V", Start: 10, End: 10}
	for _, tc := range []struct {
		label, path, note string
		want              []Target
	}{
		{"every identifier", "a.go", "(`not an identifier`, `F`, `V`)", []Target{f, v}},
		{"unknown first", "a.go", "(new `Missing`; `V`)", []Target{v}},
		{"repeat", "a.go", "(`F`, `F`)", []Target{f}},
		{"heading", "d.md", "(Slice state machine)", []Target{{Kind: "h2", Name: "Slice state machine", Start: 1, End: 4}}},
		{"duplicate", "dup.go", "(`F`)", nil},
		{"unsupported", "a.txt", "(`F`)", nil},
		{"missing", "missing.go", "(`F`)", nil},
		{"outside", "../a.go", "(`F`)", nil},
	} {
		t.Run(tc.label, func(t *testing.T) {
			if got := NamedTargets(root, tc.path, tc.note); !slices.Equal(got, tc.want) {
				t.Fatalf("targets = %+v; want %+v", got, tc.want)
			}
		})
	}
}

// S1182: a Python, JavaScript or C# note names symbols as a Go note does.
func TestNamedTargetsScripts(t *testing.T) {
	root := t.TempDir()
	writeFile(t, filepath.Join(root, "a.py"), "def run():\n    pass\n\n@dec\ndef main():\n    pass\n\nclass C:\n    def run(self):\n        pass\n    def stop(self):\n        pass\n\nclass D:\n    x = 1\n    def stop(self):\n        pass\n")
	writeFile(t, filepath.Join(root, "b.js"), "function add(a, b) {\n  return a + b;\n}\n\nconst sub = (a, b) => {\n  return a - b;\n};\n")
	writeFile(t, filepath.Join(root, "c.cs"), "class Foo\n{\n    public Foo()\n    {\n    }\n\n    public void Bar()\n    {\n    }\n}\n")
	writeFile(t, filepath.Join(root, "d.js"), "function $f() {\n}\n")
	for _, tc := range []struct {
		label, path, note string
		want              []Target
	}{
		{"python decorated function", "a.py", "(`main`)", []Target{{Kind: "func", Name: "main", Start: 4, End: 6}}},
		{"python repeat", "a.py", "(`run`, `run`)", []Target{{Kind: "func", Name: "run", Start: 1, End: 2}}},
		{"javascript dollar name", "d.js", "(`$f`)", []Target{{Kind: "func", Name: "$f", Start: 1, End: 2}}},
		{"python method", "a.py", "(`C.run`)", []Target{{Kind: "method", Name: "C.run", Start: 9, End: 10}}},
		{"python top-level function", "a.py", "(`run`)", []Target{{Kind: "func", Name: "run", Start: 1, End: 2}}},
		{"python dotted method", "a.py", "(`D.stop`)", []Target{{Kind: "method", Name: "D.stop", Start: 16, End: 17}}},
		{"python ambiguous method", "a.py", "(`stop`)", nil},
		{"python unknown", "a.py", "(`Missing`)", nil},
		{"javascript functions", "b.js", "(`add`, `sub`)", []Target{{Kind: "func", Name: "add", Start: 1, End: 3}, {Kind: "func", Name: "sub", Start: 5, End: 7}}},
		{"csharp type not constructor", "c.cs", "(`Foo`)", []Target{{Kind: "type", Name: "Foo", Start: 1, End: 10}}},
		{"csharp bare method", "c.cs", "(`Bar`)", []Target{{Kind: "method", Name: "Foo.Bar", Start: 7, End: 9}}},
		{"csharp dotted method", "c.cs", "(`Foo.Bar`)", []Target{{Kind: "method", Name: "Foo.Bar", Start: 7, End: 9}}},
		{"csharp constructor", "c.cs", "(`Foo.Foo`)", []Target{{Kind: "method", Name: "Foo.Foo", Start: 3, End: 5}}},
	} {
		t.Run(tc.label, func(t *testing.T) {
			if got := NamedTargets(root, tc.path, tc.note); !slices.Equal(got, tc.want) {
				t.Fatalf("targets = %+v; want %+v", got, tc.want)
			}
		})
	}
}

// S1157: a Markdown note can name a list item by its SNNN or adj NNN text.
func TestNamedTargetsListItem(t *testing.T) {
	root := t.TempDir()
	// Lines: 1-5 the S814 item with a nested S815 item (2-3) and text after a
	// blank line (5); 6 a sibling that only mentions S814; 8 a numbered item; 10-12
	// a fenced block; 14 a plain paragraph; 16 an item whose marker holds S818,
	// which line 3 also names; 18-21 an item with a fenced block; 22 a heading and
	// 23 a line after it; 25-28 a parent with a child, then a sibling with a lazy
	// line.
	writeFile(t, filepath.Join(root, "items.md"), "- S814 opens the item (adj 869)\n"+
		"  - S815 nests under it\n"+
		"    Child text names S819 and S818.\n"+
		"\n"+
		"  Parent text after the blank line.\n"+
		"- S816 sibling only mentions S814 here\n"+
		"\n"+
		"2. S820 numbered item\n"+
		"\n"+
		"```\n"+
		"- S830 in a fence\n"+
		"```\n"+
		"\n"+
		"A plain paragraph names S840.\n"+
		"\n"+
		"- S818 later item marker\n"+
		"\n"+
		"- S850 item holds a fence\n"+
		"  ```\n"+
		"  - S860 only in the fence\n"+
		"  ```\n"+
		"## Heading names S871\n"+
		"Lazy text names S872.\n"+
		"\n"+
		"- S874 parent\n"+
		"  - S875 child\n"+
		"- S876 sibling\n"+
		"  lazy names S877\n")
	parent := Target{Kind: "item", Name: "- S814 opens the item (adj 869)", Start: 1, End: 5}
	child := Target{Kind: "item", Name: "- S815 nests under it", Start: 2, End: 3}
	for _, tc := range []struct {
		label, note string
		want        []Target
	}{
		{"the S814 item", "(the S814 item)", []Target{parent}},
		{"the adj 869 item", "(the adj 869 item)", []Target{parent}},
		{"nested marker line", "(the S815 item)", []Target{child}},
		{"continuation line, innermost", "(the S819 item)", []Target{child}},
		{"marker line before earlier mention", "(the S818 item)", []Target{{Kind: "item", Name: "- S818 later item marker", Start: 16, End: 16}}},
		{"numbered marker line", "(the S820 item)", []Target{{Kind: "item", Name: "2. S820 numbered item", Start: 8, End: 8}}},
		{"fenced block", "(the S830 item)", nil},
		{"plain paragraph", "(the S840 item)", nil},
		{"shorter token", "(the S81 item)", nil},
		{"fence inside an item", "(the S850 item)", []Target{{Kind: "item", Name: "- S850 item holds a fence", Start: 18, End: 21}}},
		{"fenced token inside an item", "(the S860 item)", nil},
		{"line after a heading", "(the S872 item)", nil},
		{"nested parent ends at its sibling", "(the S874 item)", []Target{{Kind: "item", Name: "- S874 parent", Start: 25, End: 25}}},
		{"lazy line after a sibling", "(the S877 item)", []Target{{Kind: "item", Name: "- S876 sibling", Start: 27, End: 28}}},
	} {
		t.Run(tc.label, func(t *testing.T) {
			if got := NamedTargets(root, "items.md", tc.note); !slices.Equal(got, tc.want) {
				t.Fatalf("targets = %+v; want %+v", got, tc.want)
			}
		})
	}
}

// S1492: NamedTarget does not go on to a later identifier of a Go note.
//
// ork:passes-on-base
func TestNamedTargetStopsAtTheFirstIdentifier(t *testing.T) {
	root := t.TempDir()
	writeFile(t, filepath.Join(root, "a.go"), "package p\nvar V = 1\n")
	if kind, name, start, end, ok := NamedTarget(root, "a.go", "(new `Missing`; `V`)"); ok {
		t.Fatalf("target = %q %q %d-%d; want none", kind, name, start, end)
	}
}

func TestOutlineGoFile(t *testing.T) {
	root := t.TempDir()
	const src = "package p\n" +
		"\n" +
		"const C = 1\n" +
		"\n" +
		"var V = 2\n" +
		"\n" +
		"// T is a thing.\n" +
		"type T struct{}\n" +
		"\n" +
		"// M is a pointer method.\n" +
		"func (t *T) M() {}\n" +
		"\n" +
		"// N is a value method.\n" +
		"func (t T) N() {}\n" +
		"\n" +
		"// F is a function.\n" +
		"func F() {}\n" +
		"\n" +
		"func TestF() {}\n"
	writeFile(t, filepath.Join(root, "f.go"), src)
	got, code := Outline(root, "f.go", "")
	const want = "f.go  19 lines\n" +
		"7-8  type  T\n" +
		"10-11  method  (*T) M\n" +
		"13-14  method  (T) N\n" +
		"16-17  func  F\n" +
		"19-19  func  TestF\n"
	if code != 0 || got != want {
		t.Fatalf("code %d\n--- got\n%s\n--- want\n%s", code, got, want)
	}
	if strings.Contains(got, "const") || strings.Contains(got, "var") {
		t.Fatalf("constants or variables are present:\n%s", got)
	}
}

func TestOutlineMarkdownFile(t *testing.T) {
	root := t.TempDir()
	const src = "# Title\n" +
		"\n" +
		"intro\n" +
		"\n" +
		"## Section\n" +
		"\n" +
		"body\n" +
		"\n" +
		"### Deep\n" +
		"\n" +
		"still\n" +
		"\n" +
		"## Next\n" +
		"\n" +
		"# Other\n" +
		"\n" +
		"```\n" +
		"# not a heading\n" +
		"```\n" +
		"\n" +
		"~~~~\n" +
		"# also not\n" +
		"~~~~\n" +
		"\n" +
		"#### After\n"
	writeFile(t, filepath.Join(root, "doc.md"), src)
	got, code := Outline(root, "doc.md", "")
	const want = "doc.md  25 lines\n" +
		"1-14  h1  Title\n" +
		"5-12  h2  Section\n" +
		"9-12  h3  Deep\n" +
		"13-14  h2  Next\n" +
		"15-25  h1  Other\n" +
		"25-25  h4  After\n"
	if code != 0 || got != want {
		t.Fatalf("code %d\n--- got\n%s\n--- want\n%s", code, got, want)
	}
	if strings.Contains(got, "not a heading") || strings.Contains(got, "also not") {
		t.Fatalf("a fenced # line was taken as a heading:\n%s", got)
	}
}

func TestOutlineMatch(t *testing.T) {
	root := t.TempDir()
	const src = "package p\n" +
		"\n" +
		"func TestKeep() {}\n" +
		"\n" +
		"func testSkip() {}\n" +
		"\n" +
		"func MyTest() {}\n" +
		"\n" +
		"func Plain() {}\n"
	writeFile(t, filepath.Join(root, "m.go"), src)
	got, code := Outline(root, "m.go", "Test")
	const want = "m.go  9 lines\n" +
		"3-3  func  TestKeep\n" +
		"7-7  func  MyTest\n"
	if code != 0 || got != want {
		t.Fatalf("code %d\n--- got\n%s\n--- want\n%s", code, got, want)
	}
}

// TestOutlineValueKeepsAnyMatch checks that OutlineValue keeps an item whose
// name contains any of the texts, ignores an empty text, and keeps every item
// when no text is given (S1348).
func TestOutlineValueKeepsAnyMatch(t *testing.T) {
	root := t.TempDir()
	const src = "package m\n" +
		"\n" +
		"func Alpha() {}\n" +
		"\n" +
		"func Beta() {}\n" +
		"\n" +
		"func Gamma() {}\n"
	writeFile(t, filepath.Join(root, "m.go"), src)
	for _, tc := range []struct {
		label   string
		matches []string
		keep    []string
		drop    []string
	}{
		{"two texts", []string{"Alpha", "Gamma"}, []string{"Alpha", "Gamma"}, []string{"Beta"}},
		{"empty text ignored", []string{"", "Beta"}, []string{"Beta"}, []string{"Alpha", "Gamma"}},
		{"no text", nil, []string{"Alpha", "Beta", "Gamma"}, nil},
	} {
		t.Run(tc.label, func(t *testing.T) {
			_, text, code := OutlineValue(root, "m.go", tc.matches...)
			if code != 0 {
				t.Fatalf("code %d\n%s", code, text)
			}
			for _, name := range tc.keep {
				if !strings.Contains(text, "func  "+name+"\n") {
					t.Fatalf("%s is missing:\n%s", name, text)
				}
			}
			for _, name := range tc.drop {
				if strings.Contains(text, name) {
					t.Fatalf("%s is present:\n%s", name, text)
				}
			}
		})
	}
}

func TestOutlineIsBounded(t *testing.T) {
	root := t.TempDir()
	var b strings.Builder
	b.WriteString("package p\n")
	for i := 0; i < 400; i++ {
		b.WriteString("func F")
		b.WriteString(itoa(i))
		b.WriteString("() {}\n")
	}
	src := b.String()
	writeFile(t, filepath.Join(root, "many.go"), src)
	got, code := Outline(root, "many.go", "")
	if code != 0 {
		t.Fatalf("code %d\n%s", code, got)
	}
	lines := strings.Split(strings.TrimSuffix(got, "\n"), "\n")
	if len(lines) != 150 {
		t.Fatalf("got %d lines, want 150\n%s", len(lines), got)
	}
	n := strings.Count(src, "\n")
	wantFirst := "many.go  " + itoa(n) + " lines"
	if lines[0] != wantFirst {
		t.Fatalf("first line %q, want %q", lines[0], wantFirst)
	}
	const wantLast = "cut: 252 items omitted; narrow with --match TEXT"
	if lines[len(lines)-1] != wantLast {
		t.Fatalf("last line %q, want %q", lines[len(lines)-1], wantLast)
	}
}

func TestOutlineBrokenGoFile(t *testing.T) {
	root := t.TempDir()
	const src = "package p\n" +
		"\n" +
		"func Ok() {}\n" +
		"\n" +
		"func Bad( {\n" +
		"}\n"
	path := filepath.Join(root, "bad.go")
	writeFile(t, path, src)
	fset := token.NewFileSet()
	_, err := parser.ParseFile(fset, path, src, parser.ParseComments|parser.SkipObjectResolution)
	var list scanner.ErrorList
	if !errors.As(err, &list) || len(list) == 0 {
		t.Fatalf("fixture did not fail to parse: %v", err)
	}
	got, code := Outline(root, "bad.go", "")
	if code != 1 {
		t.Fatalf("code %d, want 1\n%s", code, got)
	}
	lines := strings.Split(strings.TrimSuffix(got, "\n"), "\n")
	if len(lines) == 0 || !strings.Contains(lines[len(lines)-1], list[0].Msg) {
		t.Fatalf("last line %q lacks parser error %q\n%s", lines[len(lines)-1], list[0].Msg, got)
	}
	if !strings.Contains(got, "3-3  func  Ok") {
		t.Fatalf("missing the declaration before the error:\n%s", got)
	}
	if strings.Contains(got, "func  Bad") {
		t.Fatalf("included a declaration that starts at the error:\n%s", got)
	}
}

func TestOutlineOtherFile(t *testing.T) {
	root := t.TempDir()
	writeFile(t, filepath.Join(root, "a.html"), "hello\n")
	got, code := Outline(root, "a.html", "")
	if code != 2 || got != "outline reads a .go, .cs, .js, .py or .md file; for any other file, use Grep and Read in line ranges\n" {
		t.Fatalf("code %d, text %q", code, got)
	}
}

// oneBlock is the one-file outline of path, which must succeed.
func oneBlock(t *testing.T, root, path string, matches ...string) string {
	t.Helper()
	_, text, code := OutlineValue(root, path, matches...)
	if code != 0 {
		t.Fatalf("%s: code %d\n%s", path, code, text)
	}
	return text
}

// goFuncs is a Go source with n functions named prefix0 to prefixN-1.
func goFuncs(prefix string, n int) string {
	var b strings.Builder
	b.WriteString("package p\n")
	for i := 0; i < n; i++ {
		b.WriteString("func " + prefix + itoa(i) + "() {}\n")
	}
	return b.String()
}

// encode is v as JSON.
func encode(t *testing.T, v any) string {
	t.Helper()
	raw, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

func TestOutlineDirectoryListsEachFile(t *testing.T) {
	root := t.TempDir()
	writeFile(t, filepath.Join(root, "pkg", "b.go"), "package p\nfunc B() {}\n")
	writeFile(t, filepath.Join(root, "pkg", "a.go"), "package p\nfunc A() {}\n")
	writeFile(t, filepath.Join(root, "pkg", "notes.txt"), "func N() {}\n")
	writeFile(t, filepath.Join(root, "pkg", "sub", "c.go"), "package p\nfunc C() {}\n")
	got, code := Outline(root, "pkg", "")
	want := oneBlock(t, root, "pkg/a.go") + oneBlock(t, root, "pkg/b.go")
	if code != 0 || got != want {
		t.Fatalf("code %d\n--- got\n%s\n--- want\n%s", code, got, want)
	}
}

func TestOutlineDirectoryReadsEachKind(t *testing.T) {
	root := t.TempDir()
	writeFile(t, filepath.Join(root, "pkg", "a.js"), "function a() {}\n")
	writeFile(t, filepath.Join(root, "pkg", "b.md"), "# B\n")
	writeFile(t, filepath.Join(root, "pkg", "c.py"), "def c():\n    pass\n")
	writeFile(t, filepath.Join(root, "pkg", "d.go"), "package p\nfunc D() {}\n")
	got, code := Outline(root, "pkg", "")
	want := oneBlock(t, root, "pkg/a.js") + oneBlock(t, root, "pkg/b.md") +
		oneBlock(t, root, "pkg/c.py") + oneBlock(t, root, "pkg/d.go")
	if code != 0 || got != want {
		t.Fatalf("code %d\n--- got\n%s\n--- want\n%s", code, got, want)
	}
}

func TestOutlineDirectorySkipsNonRegularEntries(t *testing.T) {
	base := t.TempDir()
	root := filepath.Join(base, "root")
	writeFile(t, filepath.Join(base, "out.go"), "package p\nfunc Outside() {}\n")
	writeFile(t, filepath.Join(root, "pkg", "a.go"), "package p\nfunc A() {}\n")
	writeFile(t, filepath.Join(root, "pkg", "dir.go", "c.go"), "package p\nfunc C() {}\n")
	if err := os.Symlink(filepath.Join(base, "out.go"), filepath.Join(root, "pkg", "z.go")); err != nil {
		t.Fatal(err)
	}
	got, code := Outline(root, "pkg", "")
	want := oneBlock(t, root, "pkg/a.go")
	if code != 0 || got != want {
		t.Fatalf("code %d\n--- got\n%s\n--- want\n%s", code, got, want)
	}
}

func TestOutlineDirectoryKeepsFileWithNoItem(t *testing.T) {
	root := t.TempDir()
	writeFile(t, filepath.Join(root, "pkg", "a.go"), "package p\nconst C = 1\n")
	got, code := Outline(root, "pkg", "")
	const want = "pkg/a.go  2 lines\n"
	if code != 0 || got != want {
		t.Fatalf("code %d\n--- got\n%s\n--- want\n%s", code, got, want)
	}
}

func TestOutlineDirectoryShownPath(t *testing.T) {
	root := t.TempDir()
	writeFile(t, filepath.Join(root, "pkg", "a.go"), "package p\nfunc A() {}\n")
	v, got, code := OutlineValueShown(root, "/refs", "pkg")
	_, want, _ := OutlineValueShown(root, "/refs", "pkg/a.go")
	if code != 0 || got != want {
		t.Fatalf("code %d\n--- got\n%s\n--- want\n%s", code, got, want)
	}
	if raw := encode(t, v); !strings.HasPrefix(raw, `{"dir":"/refs/pkg",`) {
		t.Fatalf("value %s", raw)
	}
}

func TestOutlineDirectoryMatch(t *testing.T) {
	root := t.TempDir()
	writeFile(t, filepath.Join(root, "pkg", "a.go"), "package p\nfunc A() {}\nfunc Other() {}\n")
	writeFile(t, filepath.Join(root, "pkg", "b.go"), "package p\nfunc B() {}\n")
	_, got, code := OutlineValue(root, "pkg", "A")
	want := oneBlock(t, root, "pkg/a.go", "A")
	if code != 0 || got != want {
		t.Fatalf("code %d\n--- got\n%s\n--- want\n%s", code, got, want)
	}
	v, got, code := OutlineValue(root, "pkg", "Nothing")
	if code != 0 || got != "pkg  no item matches\n" {
		t.Fatalf("code %d, text %q", code, got)
	}
	if raw := encode(t, v); raw != `{"dir":"pkg","files":[],"cut_files":0}` {
		t.Fatalf("value %s", raw)
	}
}

func TestOutlineDirectoryJSON(t *testing.T) {
	root := t.TempDir()
	writeFile(t, filepath.Join(root, "pkg", "b.go"), "package p\nfunc B() {}\n")
	writeFile(t, filepath.Join(root, "pkg", "a.go"), "package p\nfunc A() {}\n")
	var files []string
	for _, path := range []string{"pkg/a.go", "pkg/b.go"} {
		v, text, code := OutlineValue(root, path)
		if code != 0 {
			t.Fatalf("%s: code %d\n%s", path, code, text)
		}
		files = append(files, encode(t, v))
	}
	v, text, code := OutlineValue(root, "pkg")
	if code != 0 {
		t.Fatalf("code %d\n%s", code, text)
	}
	want := `{"dir":"pkg","files":[` + strings.Join(files, ",") + `],"cut_files":0}`
	if got := encode(t, v); got != want {
		t.Fatalf("--- got\n%s\n--- want\n%s", got, want)
	}
}

func TestOutlineDirectoryIsBounded(t *testing.T) {
	root := t.TempDir()
	for _, name := range []string{"a", "b", "c", "d", "e"} {
		writeFile(t, filepath.Join(root, "pkg", name+".go"), goFuncs("F", 60))
	}
	v, got, code := OutlineValue(root, "pkg")
	if code != 0 {
		t.Fatalf("code %d\n%s", code, got)
	}
	if n := strings.Count(got, "\n"); n > 150 {
		t.Fatalf("got %d lines, want at most 150", n)
	}
	want := oneBlock(t, root, "pkg/a.go") + oneBlock(t, root, "pkg/b.go") +
		"cut: 3 files omitted; outline one file or narrow with --match TEXT\n"
	if got != want {
		t.Fatalf("--- got\n%s\n--- want\n%s", got, want)
	}
	if raw := encode(t, v); !strings.HasSuffix(raw, `],"cut_files":3}`) || strings.Count(raw, `"path":`) != 2 {
		t.Fatalf("value %s", raw)
	}
}

// The second block is added only while one line is left for the cut note.
func TestOutlineDirectoryBoundKeepsRoomForNote(t *testing.T) {
	for _, tc := range []struct {
		label  string
		second int // functions in b.go; a.go's block is 100 lines
		lines  int
		note   string
	}{
		{"fits with the note", 48, 150, "cut: 1 files omitted"},
		{"no line for the note", 49, 101, "cut: 2 files omitted"},
	} {
		t.Run(tc.label, func(t *testing.T) {
			root := t.TempDir()
			writeFile(t, filepath.Join(root, "pkg", "a.go"), goFuncs("A", 99))
			writeFile(t, filepath.Join(root, "pkg", "b.go"), goFuncs("B", tc.second))
			writeFile(t, filepath.Join(root, "pkg", "c.go"), goFuncs("C", 1))
			got, code := Outline(root, "pkg", "")
			if code != 0 {
				t.Fatalf("code %d\n%s", code, got)
			}
			if n := strings.Count(got, "\n"); n != tc.lines || !strings.Contains(got, tc.note) {
				t.Fatalf("got %d lines, want %d with %q\n%s", n, tc.lines, tc.note, got)
			}
		})
	}
}

// A first block that fills the bound gives up one line for the cut note
// (adj 815); its JSON value stays the one-file value.
func TestOutlineDirectoryFirstFileFillsBound(t *testing.T) {
	root := t.TempDir()
	writeFile(t, filepath.Join(root, "pkg", "a.go"), goFuncs("A", 200))
	alone, code := Outline(root, "pkg", "")
	if want := oneBlock(t, root, "pkg/a.go"); code != 0 || alone != want {
		t.Fatalf("code %d\n--- got\n%s\n--- want\n%s", code, alone, want)
	}
	writeFile(t, filepath.Join(root, "pkg", "b.go"), goFuncs("B", 1))
	v, got, code := OutlineValue(root, "pkg")
	if code != 0 {
		t.Fatalf("code %d\n%s", code, got)
	}
	const tail = "cut: 53 items omitted; narrow with --match TEXT\n" +
		"cut: 1 files omitted; outline one file or narrow with --match TEXT\n"
	if n := strings.Count(got, "\n"); n != 150 || !strings.HasSuffix(got, tail) {
		t.Fatalf("got %d lines\n%s", n, got)
	}
	one, _, _ := OutlineValue(root, "pkg/a.go")
	want := `{"dir":"pkg","files":[` + encode(t, one) + `],"cut_files":1}`
	if raw := encode(t, v); raw != want {
		t.Fatalf("--- got\n%s\n--- want\n%s", raw, want)
	}
}

func TestOutlineDirectoryBrokenFile(t *testing.T) {
	root := t.TempDir()
	writeFile(t, filepath.Join(root, "pkg", "a.go"), "package p\n\nfunc Ok() {}\n\nfunc Bad( {\n}\n")
	writeFile(t, filepath.Join(root, "pkg", "b.go"), "package p\nfunc B() {}\n")
	broken, brokenCode := Outline(root, "pkg/a.go", "")
	if brokenCode != 1 {
		t.Fatalf("fixture did not fail: code %d\n%s", brokenCode, broken)
	}
	v, got, code := OutlineValue(root, "pkg")
	want := broken + oneBlock(t, root, "pkg/b.go")
	if code != 1 || got != want {
		t.Fatalf("code %d\n--- got\n%s\n--- want\n%s", code, got, want)
	}
	if v != nil {
		t.Fatalf("value %v, want nil", v)
	}
}

func TestOutlineDirectoryUnreadableFile(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "pkg", "a.go")
	writeFile(t, path, "package p\nfunc A() {}\n")
	if err := os.Chmod(path, 0); err != nil {
		t.Fatal(err)
	}
	if _, err := os.ReadFile(path); err == nil {
		t.Skip("the file is still readable")
	}
	v, got, code := OutlineValue(root, "pkg", "A")
	if code != 1 || !strings.Contains(got, "permission denied") || v != nil {
		t.Fatalf("code %d, value %v, text %q", code, v, got)
	}
}

func TestOutlineDirectoryUnlistable(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "pkg")
	writeFile(t, filepath.Join(dir, "a.go"), "package p\nfunc A() {}\n")
	if err := os.Chmod(dir, 0); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(dir, 0o755) })
	if _, err := os.ReadDir(dir); err == nil {
		t.Skip("the directory is still readable")
	}
	v, got, code := OutlineValue(root, "pkg")
	if code != 1 || !strings.Contains(got, "permission denied") || v != nil {
		t.Fatalf("code %d, value %v, text %q", code, v, got)
	}
}

func TestOutlineEmptyDirectory(t *testing.T) {
	root := t.TempDir()
	writeFile(t, filepath.Join(root, "pkg", "notes.txt"), "hello\n")
	got, code := Outline(root, "pkg", "")
	if code != 2 || got != "pkg holds no .go, .cs, .js, .py or .md file\n" {
		t.Fatalf("code %d, text %q", code, got)
	}
}

func TestSymOneDefinition(t *testing.T) {
	root := t.TempDir()
	const src = "package p\n" +
		"\n" +
		"// Only adds.\n" +
		"func Only() int {\n" +
		"\treturn 1\n" +
		"}\n"
	writeFile(t, filepath.Join(root, "one.go"), src)
	got, code := Sym(root, "Only", nil)
	want := "one.go:3-6  func  Only\n" +
		"3\t// Only adds.\n" +
		"4\tfunc Only() int {\n" +
		"5\t\treturn 1\n" +
		"6\t}\n"
	if code != 0 || got != want {
		t.Fatalf("code %d\n--- got\n%q\n--- want\n%q", code, got, want)
	}
}

func TestSymQualifiedMethod(t *testing.T) {
	root := t.TempDir()
	const src = "package p\n" +
		"\n" +
		"func (t *pkg.T) M() {}\n" +
		"\n" +
		"func (t T) M() {}\n" +
		"\n" +
		"func M() {}\n" +
		"\n" +
		"type M struct{}\n"
	writeFile(t, filepath.Join(root, "q.go"), src)
	one, code := Sym(root, "T.M", []string{"q.go"})
	if code != 0 {
		t.Fatalf("T.M code %d\n%s", code, one)
	}
	for _, want := range []string{"method  (*pkg.T) M", "method  (T) M"} {
		if !strings.Contains(one, want) {
			t.Fatalf("T.M lacks %q\n%s", want, one)
		}
	}
	if strings.Contains(one, "func  M") || strings.Contains(one, "type  M") {
		t.Fatalf("T.M matched a non-method:\n%s", one)
	}
	if _, code := Sym(root, "Other.M", []string{"q.go"}); code != 1 {
		t.Fatalf("Other.M code %d, want 1", code)
	}
}

func TestSymLongDefinitionIsCut(t *testing.T) {
	root := t.TempDir()
	var b strings.Builder
	b.WriteString("package p\n")
	b.WriteString("func Long() {\n")
	for i := 0; i < 298; i++ {
		b.WriteString("\t// x\n")
	}
	b.WriteString("}\n")
	writeFile(t, filepath.Join(root, "long.go"), b.String())
	got, code := Sym(root, "Long", nil)
	if code != 0 {
		t.Fatalf("code %d\n%s", code, got)
	}
	lines := strings.Split(strings.TrimSuffix(got, "\n"), "\n")
	if len(lines) != 150 {
		t.Fatalf("got %d lines, want 150", len(lines))
	}
	if lines[0] != "long.go:2-301  func  Long" {
		t.Fatalf("header %q", lines[0])
	}
	if lines[1] != "2\tfunc Long() {" {
		t.Fatalf("first body line %q", lines[1])
	}
	const wantLast = "rest: offset 150 limit 150"
	if lines[len(lines)-1] != wantLast {
		t.Fatalf("last line %q, want %q", lines[len(lines)-1], wantLast)
	}
}

func TestSymSeveralDefinitions(t *testing.T) {
	root := t.TempDir()
	const src = "package p\n\nfunc Dup() {}\n"
	writeFile(t, filepath.Join(root, "b.go"), src)
	writeFile(t, filepath.Join(root, "a.go"), src)
	got, code := Sym(root, "Dup", nil)
	const want = "a.go:3-3  func  Dup\n" +
		"b.go:3-3  func  Dup\n" +
		"pass one path to print one declaration\n"
	if code != 0 || got != want {
		t.Fatalf("code %d\n--- got\n%s\n--- want\n%s", code, got, want)
	}
	if strings.Contains(got, "\t") || strings.Contains(got, "func Dup()") {
		t.Fatalf("several definitions printed a body:\n%s", got)
	}
}

func TestSymNotFound(t *testing.T) {
	root := t.TempDir()
	writeFile(t, filepath.Join(root, "f.go"), "package p\n\nfunc F() {}\n")
	got, code := Sym(root, "Missing", nil)
	if code != 1 || got != "no definition of Missing\n" {
		t.Fatalf("code %d, text %q", code, got)
	}
}

func TestSymSkipsDirs(t *testing.T) {
	root := t.TempDir()
	writeFile(t, filepath.Join(root, "keep.go"), "package p\n\nfunc Visible() {}\n")
	skipped := []struct{ dir, name string }{
		{".git", "InGit"},
		{".worktrees", "InWorktrees"},
		{".scratch", "InScratch"},
		{"vendor", "InVendor"},
		{"testdata", "InTestdata"},
	}
	for _, s := range skipped {
		body := "package p\n\nfunc " + s.name + "() {}\n"
		writeFile(t, filepath.Join(root, s.dir, "f.go"), body)
	}
	writeFile(t, filepath.Join(root, "sub", "testdata", "f.go"), "package p\n\nfunc Nested() {}\n")
	for _, s := range skipped {
		got, code := Sym(root, s.name, nil)
		if code != 1 || strings.Contains(got, s.name+"()") || strings.Contains(got, "func  "+s.name) {
			t.Fatalf("walk found %s in %s: code %d\n%s", s.name, s.dir, code, got)
		}
		got, code = Sym(root, s.name, []string{s.dir})
		if code != 0 || !strings.Contains(got, s.dir+"/") || !strings.Contains(got, "func  "+s.name) {
			t.Fatalf("path %s did not find %s: code %d\n%s", s.dir, s.name, code, got)
		}
	}
	if _, code := Sym(root, "Nested", nil); code != 1 {
		t.Fatalf("walk searched a nested testdata, code %d", code)
	}
	if got, code := Sym(root, "Visible", nil); code != 0 || !strings.Contains(got, "func  Visible") {
		t.Fatalf("visible: code %d\n%s", code, got)
	}
}

func TestPathOutsideRootRefused(t *testing.T) {
	parent := t.TempDir()
	root := filepath.Join(parent, "root")
	if err := os.Mkdir(root, 0o755); err != nil {
		t.Fatal(err)
	}
	const secret = "SECRET_OUTSIDE_BYTES"
	outside := filepath.Join(parent, "x.go")
	writeFile(t, outside, "package p\n\nfunc "+secret+"() {}\n")
	if err := os.Symlink(outside, filepath.Join(root, "link.go")); err != nil {
		t.Fatal(err)
	}
	checks := []string{"../x.go", outside, "link.go"}
	for _, path := range checks {
		for _, call := range []struct {
			name string
			run  func() (string, int)
		}{
			{"outline", func() (string, int) { return Outline(root, path, "") }},
			{"sym", func() (string, int) { return Sym(root, secret, []string{path}) }},
		} {
			got, code := call.run()
			if code != 2 || got != path+" is outside the working directory\n" {
				t.Fatalf("%s %s: code %d, text %q", call.name, path, code, got)
			}
			if strings.Contains(got, secret) {
				t.Fatalf("%s %s printed the outside file", call.name, path)
			}
		}
	}
}

func TestOutputIsDeterministic(t *testing.T) {
	root := t.TempDir()
	const src = "package p\n\nfunc Dup() {}\n"
	writeFile(t, filepath.Join(root, "z.go"), src)
	writeFile(t, filepath.Join(root, "a.go"), src)
	first, code := Sym(root, "Dup", nil)
	second, code2 := Sym(root, "Dup", nil)
	if code != 0 || code2 != 0 || first != second {
		t.Fatalf("codes %d %d\n--- first\n%s\n--- second\n%s", code, code2, first, second)
	}
	a := strings.Index(first, "a.go:")
	z := strings.Index(first, "z.go:")
	if a < 0 || z < 0 || a > z {
		t.Fatalf("paths are not sorted:\n%s", first)
	}
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var d [16]byte
	i := len(d)
	for n > 0 {
		i--
		d[i] = byte('0' + n%10)
		n /= 10
	}
	return string(d[i:])
}

// resolveGoSrc is the Go fixture the Files tests share: F's doc starts on
// line 3 and the function ends on line 5; line 6 is between F and G.
const resolveGoSrc = "package p\n" +
	"\n" +
	"// F is a function.\n" +
	"func F() {\n" +
	"}\n" +
	"\n" +
	"func G() {\n" +
	"}\n"

func resolveGoRoot(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	writeFile(t, filepath.Join(root, "p.go"), resolveGoSrc)
	return root
}

func TestResolveFilesGoCitations(t *testing.T) {
	for _, tc := range []struct{ name, body, want string }{
		{"TestResolveFilesGoSymbol", "- `p.go:4-5`\n",
			"S1\np.go  8 lines\n  4-5  func  F  3-5\n"},
		{"TestResolveFilesNoSymbol", "- `p.go:6`\n",
			"S1\np.go  8 lines\n  6-6  no symbol\n"},
		{"TestResolveFilesDotSlash", "- `./p.go:4-5`\n",
			"S1\np.go  8 lines\n  4-5  func  F  3-5\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, got, code := ResolveFiles(resolveGoRoot(t), "S1", tc.body)
			if code != 0 || got != tc.want {
				t.Fatalf("code %d\n--- got\n%s\n--- want\n%s", code, got, tc.want)
			}
		})
	}
}

func checkResolvedFiles(t *testing.T, root, body, want string, anchors []anchorDoc) {
	t.Helper()
	v, got, code := ResolveFiles(root, "S1", body)
	t.Run("text", func(t *testing.T) {
		if code != 0 || got != want {
			t.Fatalf("code %d, text %q; want %q", code, got, want)
		}
	})
	t.Run("anchors", func(t *testing.T) {
		got := v.(filesDoc).Files[0].Anchors
		if !reflect.DeepEqual(got, anchors) {
			t.Fatalf("anchors %#v; want %#v", got, anchors)
		}
	})
}

func TestResolveFilesOverlapsWhenRangeDrifted(t *testing.T) {
	checkResolvedFiles(t, resolveGoRoot(t), "- `p.go:4-7`\n",
		"S1\np.go  8 lines\n  4-7  overlaps  func  F  3-5\n  4-7  overlaps  func  G  7-8\n",
		[]anchorDoc{{Start: 4, End: 7, Note: "overlaps", Kind: "func", Name: "F", SymbolStart: 3, SymbolEnd: 5},
			{Start: 4, End: 7, Note: "overlaps", Kind: "func", Name: "G", SymbolStart: 7, SymbolEnd: 8}})
}

func TestResolveFilesNamedSymbolMoved(t *testing.T) {
	for _, tc := range []struct {
		name, body, want string
		anchors          []anchorDoc
	}{
		{"TestResolveFilesNamedSymbolWhenRangeDrifted", "- `p.go:20-25` (`G`)\n",
			"S1\np.go  8 lines\n  20-25  moved  func  G  7-8\n",
			[]anchorDoc{{Start: 20, End: 25, Note: "moved", Kind: "func", Name: "G", SymbolStart: 7, SymbolEnd: 8}}},
		{"TestResolveFilesNamedSymbolBeatsOverlap", "- `p.go:4-7` (`G`)\n",
			"S1\np.go  8 lines\n  4-7  moved  func  G  7-8\n",
			[]anchorDoc{{Start: 4, End: 7, Note: "moved", Kind: "func", Name: "G", SymbolStart: 7, SymbolEnd: 8}}},
		{"TestResolveFilesNamedSymbolFirstIdentifier", "- `p.go:20-25` (`bad-name`, `G`, `F`)\n",
			"S1\np.go  8 lines\n  20-25  moved  func  G  7-8\n",
			[]anchorDoc{{Start: 20, End: 25, Note: "moved", Kind: "func", Name: "G", SymbolStart: 7, SymbolEnd: 8}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			checkResolvedFiles(t, resolveGoRoot(t), tc.body, tc.want, tc.anchors)
		})
	}
}

func TestResolveFilesNamedSymbolUnknownFallsBack(t *testing.T) {
	root := resolveGoRoot(t)
	t.Run("no overlap", func(t *testing.T) {
		checkResolvedFiles(t, root, "- `p.go:20-25` (`Nope`)\n",
			"S1\np.go  8 lines\n  20-25  no symbol\n",
			[]anchorDoc{{Start: 20, End: 25, Note: "no symbol"}})
	})
	t.Run("overlap", func(t *testing.T) {
		checkResolvedFiles(t, root, "- `p.go:4-7` (`Nope`)\n",
			"S1\np.go  8 lines\n  4-7  overlaps  func  F  3-5\n  4-7  overlaps  func  G  7-8\n",
			[]anchorDoc{{Start: 4, End: 7, Note: "overlaps", Kind: "func", Name: "F", SymbolStart: 3, SymbolEnd: 5},
				{Start: 4, End: 7, Note: "overlaps", Kind: "func", Name: "G", SymbolStart: 7, SymbolEnd: 8}})
	})
}

func TestResolveFilesNamedSymbolMovedFromContainingItem(t *testing.T) {
	checkResolvedFiles(t, resolveGoRoot(t), "- `p.go:4-5` (`G`)\n",
		"S1\np.go  8 lines\n  4-5  func  F  3-5\n  4-5  moved  func  G  7-8\n",
		[]anchorDoc{{Start: 4, End: 5, Kind: "func", Name: "F", SymbolStart: 3, SymbolEnd: 5},
			{Start: 4, End: 5, Note: "moved", Kind: "func", Name: "G", SymbolStart: 7, SymbolEnd: 8}})
}

const valueGoSrc = "package p\n\nconst one = 1\n\nvar (\n\t// a is first.\n\ta = 1\n\tb = 2\n)\n\n// C is a constant.\nconst C = 3\n\nfunc F() {}\n"

func TestResolveFilesNamedSymbolInsideTheRange(t *testing.T) {
	t.Run("var block", func(t *testing.T) {
		root := t.TempDir()
		writeFile(t, filepath.Join(root, "v.go"), valueGoSrc)
		checkResolvedFiles(t, root, "- `v.go:5-9` (`a`)\n",
			"S1\nv.go  14 lines\n  5-9  holds  var  a  6-7\n",
			[]anchorDoc{{Start: 5, End: 9, Note: "holds", Kind: "var", Name: "a", SymbolStart: 6, SymbolEnd: 7}})
	})
	t.Run("comment and block", func(t *testing.T) {
		root := t.TempDir()
		writeFile(t, filepath.Join(root, "v.go"), valueGoSrc)
		checkResolvedFiles(t, root, "- `v.go:4-9` (`b`)\n",
			"S1\nv.go  14 lines\n  4-9  holds  var  b  8-8\n",
			[]anchorDoc{{Start: 4, End: 9, Note: "holds", Kind: "var", Name: "b", SymbolStart: 8, SymbolEnd: 8}})
	})
	t.Run("markdown child", func(t *testing.T) {
		root := t.TempDir()
		writeFile(t, filepath.Join(root, "doc.md"), "# Parent\n## Child\ntext\n")
		checkResolvedFiles(t, root, "- `doc.md:1-3` (`Child`)\n",
			"S1\ndoc.md  3 lines\n  1-3  h1  Parent  1-3\n",
			[]anchorDoc{{Start: 1, End: 3, Kind: "h1", Name: "Parent", SymbolStart: 1, SymbolEnd: 3}})
	})
}

func TestResolveFilesNamedFullHeadingInsideTheRange(t *testing.T) {
	root := t.TempDir()
	writeFile(t, filepath.Join(root, "doc.md"), "# Parent\n## Child heading\ntext\n")
	checkResolvedFiles(t, root, "- `doc.md:1-3` (`Child heading`)\n",
		"S1\ndoc.md  3 lines\n  1-3  h1  Parent  1-3\n",
		[]anchorDoc{{Start: 1, End: 3, Kind: "h1", Name: "Parent", SymbolStart: 1, SymbolEnd: 3}})
}

func TestResolveFilesGroupedVar(t *testing.T) {
	root := t.TempDir()
	writeFile(t, filepath.Join(root, "v.go"), valueGoSrc)
	checkResolvedFiles(t, root, "- `v.go:8`\n", "S1\nv.go  14 lines\n  8-8  var  b  8-8\n",
		[]anchorDoc{{Start: 8, End: 8, Kind: "var", Name: "b", SymbolStart: 8, SymbolEnd: 8}})
}

func TestResolveFilesVarDocAndConst(t *testing.T) {
	root := t.TempDir()
	writeFile(t, filepath.Join(root, "v.go"), valueGoSrc)
	for _, tc := range []struct {
		line, kind, name, span string
		at, start, end         int
	}{
		{"7", "var", "a", "6-7", 7, 6, 7},
		{"12", "const", "C", "11-12", 12, 11, 12},
		{"3", "const", "one", "3-3", 3, 3, 3},
	} {
		t.Run(tc.name, func(t *testing.T) {
			checkResolvedFiles(t, root, "- `v.go:"+tc.line+"`\n",
				"S1\nv.go  14 lines\n  "+tc.line+"-"+tc.line+"  "+tc.kind+"  "+tc.name+"  "+tc.span+"\n",
				[]anchorDoc{{Start: tc.at, End: tc.at, Kind: tc.kind, Name: tc.name, SymbolStart: tc.start, SymbolEnd: tc.end}})
		})
	}
}

func TestResolveFilesNamedVarMoved(t *testing.T) {
	root := t.TempDir()
	writeFile(t, filepath.Join(root, "v.go"), valueGoSrc)
	checkResolvedFiles(t, root, "- `v.go:40-41` (`b`)\n", "S1\nv.go  14 lines\n  40-41  moved  var  b  8-8\n",
		[]anchorDoc{{Start: 40, End: 41, Note: "moved", Kind: "var", Name: "b", SymbolStart: 8, SymbolEnd: 8}})
}

func TestResolveFilesNamedSymbolThatContainsTheRange(t *testing.T) {
	t.Run("same", func(t *testing.T) {
		checkResolvedFiles(t, resolveGoRoot(t), "- `p.go:4-5` (`F`)\n", "S1\np.go  8 lines\n  4-5  func  F  3-5\n",
			[]anchorDoc{{Start: 4, End: 5, Kind: "func", Name: "F", SymbolStart: 3, SymbolEnd: 5}})
	})
	t.Run("parent", func(t *testing.T) {
		root := t.TempDir()
		writeFile(t, filepath.Join(root, "doc.md"), "# Parent\n## Child\ntext\n")
		checkResolvedFiles(t, root, "- `doc.md:3` (`Parent`)\n", "S1\ndoc.md  3 lines\n  3-3  h2  Child  2-3\n",
			[]anchorDoc{{Start: 3, End: 3, Kind: "h2", Name: "Child", SymbolStart: 2, SymbolEnd: 3}})
	})
}

func TestSymGroupedVar(t *testing.T) {
	root := t.TempDir()
	writeFile(t, filepath.Join(root, "v.go"), valueGoSrc)
	writeFile(t, filepath.Join(root, "m.go"), "package p\n\nvar x, y = 4, 5\n")
	for _, tc := range []struct{ name, want string }{
		{"b", "v.go:8-8  var  b\n8\t\tb = 2\n"},
		{"C", "v.go:11-12  const  C\n11\t// C is a constant.\n12\tconst C = 3\n"},
		{"y", "m.go:3-3  var  y\n3\tvar x, y = 4, 5\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, code := Sym(root, tc.name, nil)
			if code != 0 || got != tc.want {
				t.Fatalf("code %d, text %q; want %q", code, got, tc.want)
			}
		})
	}
}

func TestOutlineLeavesOutValues(t *testing.T) {
	root := t.TempDir()
	writeFile(t, filepath.Join(root, "v.go"), valueGoSrc)
	got, code := Outline(root, "v.go", "")
	if code != 0 || got != "v.go  14 lines\n14-14  func  F\n" {
		t.Fatalf("code %d, text %q", code, got)
	}
}

func TestResolveFilesOverlapsCappedAtThree(t *testing.T) {
	root := t.TempDir()
	writeFile(t, filepath.Join(root, "q.go"), "package p\n\nfunc A() {}\n\nfunc B() {}\n\nfunc C() {}\n\nfunc D() {}\n\nfunc E() {}\n")
	checkResolvedFiles(t, root, "- `q.go:2-12`\n",
		"S1\nq.go  11 lines\n  2-12  overlaps  func  A  3-3\n  2-12  overlaps  func  B  5-5\n  2-12  overlaps  func  C  7-7\n  2-12  2 more overlapping symbols left out\n",
		[]anchorDoc{{Start: 2, End: 12, Note: "overlaps", Kind: "func", Name: "A", SymbolStart: 3, SymbolEnd: 3},
			{Start: 2, End: 12, Note: "overlaps", Kind: "func", Name: "B", SymbolStart: 5, SymbolEnd: 5},
			{Start: 2, End: 12, Note: "overlaps", Kind: "func", Name: "C", SymbolStart: 7, SymbolEnd: 7}})
}

func TestResolveFilesOverlapsInnermost(t *testing.T) {
	root := t.TempDir()
	writeFile(t, filepath.Join(root, "doc.md"), "# Parent\n## Child\ntext\n")
	checkResolvedFiles(t, root, "- `doc.md:1-4`\n",
		"S1\ndoc.md  3 lines\n  1-4  overlaps  h2  Child  2-3\n",
		[]anchorDoc{{Start: 1, End: 4, Note: "overlaps", Kind: "h2", Name: "Child", SymbolStart: 2, SymbolEnd: 3}})
}

func TestResolveFilesNamedSymbolAmbiguousFallsBack(t *testing.T) {
	root := t.TempDir()
	writeFile(t, filepath.Join(root, "doc.md"), "# Same\ntext\n# Same\n")
	checkResolvedFiles(t, root, "- `doc.md:2-4` (`Same`)\n",
		"S1\ndoc.md  3 lines\n  2-4  overlaps  h1  Same  1-2\n  2-4  overlaps  h1  Same  3-3\n",
		[]anchorDoc{{Start: 2, End: 4, Note: "overlaps", Kind: "h1", Name: "Same", SymbolStart: 1, SymbolEnd: 2},
			{Start: 2, End: 4, Note: "overlaps", Kind: "h1", Name: "Same", SymbolStart: 3, SymbolEnd: 3}})
}

func TestResolveFilesNoAnchor(t *testing.T) {
	root := resolveGoRoot(t)
	_, got, code := ResolveFiles(root, "S1", "- `p.go`\n")
	const want = "S1\n" +
		"p.go  8 lines\n"
	if code != 0 || got != want {
		t.Fatalf("code %d\n--- got\n%s\n--- want\n%s", code, got, want)
	}
}

func TestResolveFilesTightestHeading(t *testing.T) {
	root := t.TempDir()
	const src = "# Title\n" +
		"\n" +
		"## Section\n" +
		"\n" +
		"### Deep\n" +
		"\n" +
		"text\n" +
		"\n" +
		"## Next\n"
	writeFile(t, filepath.Join(root, "doc.md"), src)
	_, got, code := ResolveFiles(root, "S1", "- `doc.md:7`\n- `doc.md:3-7`\n")
	const want = "S1\n" +
		"doc.md  9 lines\n" +
		"  7-7  h3  Deep  5-8\n" +
		"  3-7  h2  Section  3-8\n"
	if code != 0 || got != want {
		t.Fatalf("code %d\n--- got\n%s\n--- want\n%s", code, got, want)
	}
}

// mdParas is paragraphs from to to, 3 lines each, one blank line between them
// (S898).
func mdParas(from, to int) string {
	var parts []string
	for k := from; k <= to; k++ {
		parts = append(parts, fmt.Sprintf("Para %d first line.\nsecond line\nthird line\n", k))
	}
	return strings.Join(parts, "\n")
}

// bigMDRoot holds big.md: an h1 on line 1, a blank line, then 12 paragraphs.
// Paragraph k starts on line 3+4*(k-1); the file is 49 lines (S898).
func bigMDRoot(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	writeFile(t, filepath.Join(root, "big.md"), "# Big\n\n"+mdParas(1, 12))
	return root
}

func checkResolvedText(t *testing.T, root, body, want string) {
	t.Helper()
	_, got, code := ResolveFiles(root, "S1", body)
	if code != 0 || got != want {
		t.Fatalf("code %d\n--- got\n%s\n--- want\n%s", code, got, want)
	}
}

func TestResolveFilesMarkdownParagraph(t *testing.T) {
	checkResolvedFiles(t, bigMDRoot(t), "- `big.md:23-25`\n",
		"S1\nbig.md  49 lines\n  23-25  h1  Big  1-49\n  23-25  paragraph  23-25  Para 6 first line.\n",
		[]anchorDoc{{Start: 23, End: 25, Kind: "h1", Name: "Big", SymbolStart: 1, SymbolEnd: 49},
			{Start: 23, End: 25, Note: "paragraph", Name: "Para 6 first line.", SymbolStart: 23, SymbolEnd: 25}})
}

func TestResolveFilesMarkdownParagraphNearestStart(t *testing.T) {
	root := bigMDRoot(t)
	for _, tc := range []struct{ name, bullet, want string }{
		{"blank before", "22-25", "  22-25  h1  Big  1-49\n  22-25  paragraph  23-25  Para 6 first line.\n"},
		{"inside", "20", "  20-20  h1  Big  1-49\n  20-20  paragraph  19-21  Para 5 first line.\n"},
		{"tie", "21-22", "  21-22  h1  Big  1-49\n  21-22  paragraph  23-25  Para 6 first line.\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			checkResolvedText(t, root, "- `big.md:"+tc.bullet+"`\n", "S1\nbig.md  49 lines\n"+tc.want)
		})
	}
}

func TestResolveFilesMarkdownParagraphLongFirstLine(t *testing.T) {
	long := strings.Repeat("abcdefghij", 10)
	exact := strings.Repeat("0123456789", 6)
	root := t.TempDir()
	writeFile(t, filepath.Join(root, "long.md"), "# Big\n\n"+
		long+"\nsecond\n\n"+
		"  - Indented item.\n  more\n\n"+
		exact+"\n\n"+
		mdParas(1, 6))
	for _, tc := range []struct{ name, line, want string }{
		{"long", "3", "  3-3  paragraph  3-4  " + long[:60] + "...\n"},
		{"indented", "6", "  6-6  paragraph  6-7  - Indented item.\n"},
		{"exactly 60", "9", "  9-9  paragraph  9-9  " + exact + "\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			checkResolvedText(t, root, "- `long.md:"+tc.line+"`\n",
				"S1\nlong.md  33 lines\n  "+tc.line+"-"+tc.line+"  h1  Big  1-33\n"+tc.want)
		})
	}
}

func TestResolveFilesMarkdownParagraphSkipsFences(t *testing.T) {
	root := t.TempDir()
	writeFile(t, filepath.Join(root, "fence.md"), "# Big\n\n"+
		mdParas(1, 3)+"\n"+
		"```go\n# not a heading\n\nmore\n```\n\n"+
		mdParas(4, 5)+
		"## Sub\nsub text\n\n"+
		mdParas(6, 7))
	t.Run("fence", func(t *testing.T) {
		checkResolvedText(t, root, "- `fence.md:17`\n",
			"S1\nfence.md  37 lines\n  17-17  h1  Big  1-37\n  17-17  paragraph  15-19  ```go\n")
	})
	t.Run("heading", func(t *testing.T) {
		checkResolvedText(t, root, "- `fence.md:27`\n",
			"S1\nfence.md  37 lines\n  27-27  h1  Big  1-37\n  27-27  paragraph  25-27  Para 5 first line.\n")
	})
}

func TestResolveFilesMarkdownSmallSectionNoParagraph(t *testing.T) {
	root := t.TempDir()
	writeFile(t, filepath.Join(root, "small.md"), "# Small\n\n"+mdParas(1, 7))
	writeFile(t, filepath.Join(root, "edge.md"), "# Edge\n\n"+mdParas(1, 7)+"tail\n")
	writeFile(t, filepath.Join(root, "big.go"), "package p\n\nfunc F() {\n"+strings.Repeat("\t_ = 0\n", 40)+"}\n")
	t.Run("under 30 lines", func(t *testing.T) {
		checkResolvedText(t, root, "- `small.md:23`\n", "S1\nsmall.md  29 lines\n  23-23  h1  Small  1-29\n")
	})
	t.Run("not more than 3 times the range", func(t *testing.T) {
		checkResolvedText(t, root, "- `edge.md:3-12`\n- `edge.md:3-11`\n",
			"S1\nedge.md  30 lines\n  3-12  h1  Edge  1-30\n  3-11  h1  Edge  1-30\n  3-11  paragraph  3-5  Para 1 first line.\n")
	})
	t.Run("go file", func(t *testing.T) {
		checkResolvedText(t, root, "- `big.go:20`\n", "S1\nbig.go  44 lines\n  20-20  func  F  3-44\n")
	})
}

func namedMDRoot(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	writeFile(t, filepath.Join(root, "named.md"), "# Guide\n\n## 9. Run a wave\n\nwave text\n\n## 13. Keys at a glance\n\n| key | does |\n\n## 14. Commands at a glance\n\n*Proposed (S668):* cp y.\nsee S852 too.\n\n*Proposed (S852):* when x.\nmore x.\n")
	return root
}

func TestResolveFilesNamedMarkdownMoved(t *testing.T) {
	for _, tc := range []struct {
		name, body, want string
		anchors          []anchorDoc
	}{
		{"TestResolveFilesNamedHeadingMoved", "- `named.md:5` (13. Keys at a glance, the table)",
			"S1\nnamed.md  17 lines\n  5-5  h2  9. Run a wave  3-6\n  5-5  moved  h2  13. Keys at a glance  7-10\n",
			[]anchorDoc{{Start: 5, End: 5, Kind: "h2", Name: "9. Run a wave", SymbolStart: 3, SymbolEnd: 6},
				{Start: 5, End: 5, Note: "moved", Kind: "h2", Name: "13. Keys at a glance", SymbolStart: 7, SymbolEnd: 10}}},
		{"TestResolveFilesNamedParagraphMoved", "- `named.md:13-14` (after the S852 paragraph)",
			"S1\nnamed.md  17 lines\n  13-14  h2  14. Commands at a glance  11-17\n  13-14  moved  paragraph  *Proposed (S852):* when x.  16-17\n",
			[]anchorDoc{{Start: 13, End: 14, Kind: "h2", Name: "14. Commands at a glance", SymbolStart: 11, SymbolEnd: 17},
				{Start: 13, End: 14, Note: "moved", Kind: "paragraph", Name: "*Proposed (S852):* when x.", SymbolStart: 16, SymbolEnd: 17}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			checkResolvedFiles(t, namedMDRoot(t), tc.body, tc.want, tc.anchors)
		})
	}
}

func TestResolveFilesNamedHeadingHolds(t *testing.T) {
	for _, tc := range []struct{ line, note, want string }{
		{"9", "13. Keys at a glance", "  9-9  h2  13. Keys at a glance  7-10\n"},
		{"5", "Run a wave", "  5-5  h2  9. Run a wave  3-6\n"},
		{"5", "the Guide", "  5-5  h2  9. Run a wave  3-6\n"},
		{"40", "the Guide", "  40-40  no symbol\n"},
		{"40", "Run a wave", "  40-40  no symbol\n"},
	} {
		t.Run(tc.note, func(t *testing.T) {
			checkResolvedText(t, namedMDRoot(t), "- `named.md:"+tc.line+"` ("+tc.note+")", "S1\nnamed.md  17 lines\n"+tc.want)
		})
	}
}

func TestResolveFilesNamedHeadingPastTheEnd(t *testing.T) {
	checkResolvedText(t, namedMDRoot(t), "- `named.md:40-42` (13. Keys at a glance)",
		"S1\nnamed.md  17 lines\n  40-42  moved  h2  13. Keys at a glance  7-10\n")
}

func TestResolveFilesNamedParagraphHolds(t *testing.T) {
	for _, note := range []string{"the S852 paragraph", "the adj 99 paragraph"} {
		t.Run(note, func(t *testing.T) {
			checkResolvedText(t, namedMDRoot(t), "- `named.md:16-17` ("+note+")",
				"S1\nnamed.md  17 lines\n  16-17  h2  14. Commands at a glance  11-17\n")
		})
	}
}

// These cases cover the matching and boundary rules in Implement steps 3-5.
func TestResolveFilesNamedMarkdownRules(t *testing.T) {
	for _, tc := range []struct{ name, src, cite, note, want string }{
		{"empty heading", "# Guide\n\ntext\n\n##\n\nmore\n", "3", "nothing named", "  3-3  h1  Guide  1-7\n"},
		{"whitespace", "# Guide\n\n## Long   heading\ntext\n", "1", "Long\theading", "  1-1  h1  Guide  1-4\n  1-1  moved  h2  Long   heading  3-4\n"},
		{"longest", "# Guide title\n\n## Guide title extended\ntext\n", "40", "Guide title extended", "  40-40  moved  h2  Guide title extended  3-4\n"},
		{"duplicate", "# Long heading\n\n# Long heading\ntext\n", "40", "Long heading", "  40-40  no symbol\n"},
		{"runes", "# Guide\n\n## 界界界界\ntext\n", "1", "界界界界", "  1-1  h1  Guide  1-4\n"},
		{"fallback", "# Guide\n\nfirst line\nsee adj 99 here.\n", "40", "the adj 99 sentence", "  40-40  moved  paragraph  first line  3-4\n"},
		{"whole word", "# Guide\n\nS8520 XS852 S852x\n\nS852 text\n", "40", "the S852 paragraph", "  40-40  moved  paragraph  S852 text  5-5\n"},
		{"after blank", "# Guide\n\nS852 text\n\nother\n", "4", "the S852 paragraph", "  4-4  h1  Guide  1-5\n"},
		{"after line", "# Guide\n\nS852 text\n\nother\n", "5", "the S852 paragraph", "  5-5  h1  Guide  1-5\n"},
		{"beyond after", "# Guide\n\nS852 text\n\nother\n", "6", "the S852 paragraph", "  6-6  moved  paragraph  S852 text  3-3\n"},
		{"both", "# Guide\n\n## Long heading\n\nS852 text\n", "40", "Long heading, the S852 paragraph", "  40-40  moved  h2  Long heading  3-5\n  40-40  moved  paragraph  S852 text  5-5\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			writeFile(t, filepath.Join(root, "named.md"), tc.src)
			checkResolvedText(t, root, "- `named.md:"+tc.cite+"` ("+tc.note+")",
				fmt.Sprintf("S1\nnamed.md  %d lines\n%s", lineCount(tc.src), tc.want))
		})
	}
}

func TestResolveFilesEmptyHeadingAnchors(t *testing.T) {
	root := t.TempDir()
	writeFile(t, filepath.Join(root, "named.md"), "# Guide\n\ntext\n\n##\n\nmore\n")
	t.Run("no note", func(t *testing.T) {
		checkResolvedFiles(t, root, "- `named.md:3`",
			"S1\nnamed.md  7 lines\n  3-3  h1  Guide  1-7\n",
			[]anchorDoc{{Start: 3, End: 3, Kind: "h1", Name: "Guide", SymbolStart: 1, SymbolEnd: 7}})
	})
	t.Run("past end", func(t *testing.T) {
		checkResolvedFiles(t, root, "- `named.md:40`",
			"S1\nnamed.md  7 lines\n  40-40  no symbol\n",
			[]anchorDoc{{Start: 40, End: 40, Note: "no symbol"}})
	})
}

func TestResolveFilesNewMissingOutside(t *testing.T) {
	root := t.TempDir()
	writeFile(t, filepath.Join(root, "fresh.go"), "package p\n")
	docAny, got, code := ResolveFiles(root, "S1", "- `fresh.go` (new)\n- `absent.go` (new)\n- `gone.go`\n- `../out.go`\n- `/etc/passwd`\n")
	const want = "S1\n" +
		"fresh.go  1 lines\n" +
		"absent.go  (new)\n" +
		"gone.go  missing\n" +
		"../out.go  outside the working directory\n" +
		"/etc/passwd  outside the working directory\n"
	if code != 0 || got != want {
		t.Fatalf("code %d\n--- got\n%s\n--- want\n%s", code, got, want)
	}
	doc, ok := docAny.(filesDoc)
	if !ok || len(doc.Files) != 5 {
		t.Fatalf("doc %T %+v", docAny, docAny)
	}
	if doc.Files[0].New || doc.Files[0].Lines != 1 {
		t.Fatalf("fresh.go doc: %+v", doc.Files[0])
	}
	if !doc.Files[1].New {
		t.Fatalf("absent.go doc: %+v", doc.Files[1])
	}
}

// TestResolveFilesNewOnlyAfterPath: a (new) after a symbol, inside the
// parentheses following the path, does not mark the file new; only a (new)
// right after the path's closing backtick does.
func TestResolveFilesNewOnlyAfterPath(t *testing.T) {
	root := resolveGoRoot(t)
	_, got, code := ResolveFiles(root, "S1", "- `p.go:4-5` (`F` (new))\n")
	if code != 0 || got != "S1\np.go  8 lines\n  4-5  func  F  3-5\n" {
		t.Fatalf("symbol (new): code %d\n--- got\n%s", code, got)
	}
	_, got, code = ResolveFiles(root, "S1", "- `gone.go:4-5` (`F` (new))\n")
	if code != 0 || got != "S1\ngone.go  missing\n" {
		t.Fatalf("missing with symbol (new): code %d\n--- got\n%s", code, got)
	}
	_, got, code = ResolveFiles(root, "S1", "- `absent.go`  (new)\n")
	if code != 0 || got != "S1\nabsent.go  (new)\n" {
		t.Fatalf("two spaces before (new): code %d\n--- got\n%s", code, got)
	}
}

func TestResolveFilesNotGo(t *testing.T) {
	root := t.TempDir()
	writeFile(t, filepath.Join(root, "a.sh"), "echo\n")
	_, got, code := ResolveFiles(root, "S1", "- `a.sh:1`\n")
	const want = "S1\n" +
		"a.sh  1 lines\n" +
		"  1-1  not a Go or Markdown file\n"
	if code != 0 || got != want {
		t.Fatalf("code %d\n--- got\n%s\n--- want\n%s", code, got, want)
	}
}

func TestResolveFilesBrokenGo(t *testing.T) {
	root := t.TempDir()
	const src = "package p\n" +
		"\n" +
		"func Ok() {}\n" +
		"\n" +
		"func Bad( {\n" +
		"}\n"
	path := filepath.Join(root, "bad.go")
	writeFile(t, path, src)
	fset := token.NewFileSet()
	_, err := parser.ParseFile(fset, path, src, parser.ParseComments|parser.SkipObjectResolution)
	var list scanner.ErrorList
	if !errors.As(err, &list) || len(list) == 0 {
		t.Fatalf("fixture did not fail to parse: %v", err)
	}
	_, got, code := ResolveFiles(root, "S1", "- `bad.go:3`\n")
	if code != 1 {
		t.Fatalf("code %d, want 1\n%s", code, got)
	}
	if !strings.Contains(got, "func  Ok") {
		t.Fatalf("missing the declaration before the error:\n%s", got)
	}
	if !strings.Contains(got, list[0].Msg) {
		t.Fatalf("text lacks parser error %q\n%s", list[0].Msg, got)
	}
	if strings.Contains(got, "func  Bad") {
		t.Fatalf("included a declaration that starts at the error:\n%s", got)
	}
}

func TestResolveFilesBounded(t *testing.T) {
	root := t.TempDir()
	var body strings.Builder
	for i := 0; i < 200; i++ {
		body.WriteString("- `m")
		body.WriteString(itoa(i))
		body.WriteString("`\n")
	}
	doc, got, code := ResolveFiles(root, "S1", body.String())
	if code != 0 {
		t.Fatalf("code %d\n%s", code, got)
	}
	lines := strings.Split(strings.TrimSuffix(got, "\n"), "\n")
	if len(lines) != 150 {
		t.Fatalf("got %d lines, want 150", len(lines))
	}
	if lines[0] != "S1" {
		t.Fatalf("first line %q, want S1", lines[0])
	}
	if lines[1] != "m0  missing" {
		t.Fatalf("line 2 %q, want the first path", lines[1])
	}
	const wantLast = "cut: 52 lines omitted"
	if lines[len(lines)-1] != wantLast {
		t.Fatalf("last line %q, want %q", lines[len(lines)-1], wantLast)
	}
	raw, err := json.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	var parsed struct {
		Cut   int `json:"cut"`
		Files []struct {
			Path    string `json:"path"`
			Missing bool   `json:"missing"`
		} `json:"files"`
	}
	if err := json.Unmarshal(raw, &parsed); err != nil {
		t.Fatal(err)
	}
	if parsed.Cut != 52 || len(parsed.Files) != 148 {
		t.Fatalf("cut %d, files %d", parsed.Cut, len(parsed.Files))
	}
	if parsed.Files[0].Path != "m0" || !parsed.Files[0].Missing {
		t.Fatalf("first file %+v", parsed.Files[0])
	}
}

func TestResolveFilesNoPaths(t *testing.T) {
	root := t.TempDir()
	for _, body := range []string{"", "no bullets here\n"} {
		doc, got, code := ResolveFiles(root, "S1", body)
		const want = "S1\nno paths\n"
		if code != 0 || got != want {
			t.Fatalf("body %q: code %d\n--- got\n%s\n--- want\n%s", body, code, got, want)
		}
		raw, err := json.Marshal(doc)
		if err != nil {
			t.Fatal(err)
		}
		var parsed struct {
			ID    string `json:"id"`
			Files []any  `json:"files"`
			Cut   int    `json:"cut"`
			Note  string `json:"note"`
		}
		if err := json.Unmarshal(raw, &parsed); err != nil {
			t.Fatal(err)
		}
		if parsed.ID != "S1" || parsed.Note != "no paths" || parsed.Cut != 0 || len(parsed.Files) != 0 {
			t.Fatalf("body %q: doc %s", body, raw)
		}
	}
}

func TestResolveFilesDirectory(t *testing.T) {
	root := t.TempDir()
	if err := os.Mkdir(filepath.Join(root, "sub"), 0o755); err != nil {
		t.Fatal(err)
	}
	_, got, code := ResolveFiles(root, "S1", "- `sub`\n")
	const want = "S1\nsub  not a file\n"
	if code != 0 || got != want {
		t.Fatalf("code %d\n--- got\n%s\n--- want\n%s", code, got, want)
	}
}

func TestRefsListsUsesWithEnclosingFunction(t *testing.T) {
	root := t.TempDir()
	const src = "package p\n" +
		"\n" +
		"type Widget struct{}\n" +
		"\n" +
		"func (w *Widget) Draw() {}\n" +
		"\n" +
		"func Use() {\n" +
		"\tvar w Widget\n" +
		"\tw.Draw()\n" +
		"}\n"
	writeFile(t, filepath.Join(root, "a.go"), src)
	got, code := Refs(root, "Draw", nil)
	const wantDraw = "a.go:9  Use\n"
	if code != 0 || got != wantDraw {
		t.Fatalf("Draw: code %d\n--- got\n%s\n--- want\n%s", code, got, wantDraw)
	}
	if strings.Contains(got, "a.go:5") {
		t.Fatalf("Draw listed the declaration:\n%s", got)
	}
	got, code = Refs(root, "Widget", nil)
	const wantWidget = "a.go:5  (*Widget) Draw\n" +
		"a.go:8  Use\n"
	if code != 0 || got != wantWidget {
		t.Fatalf("Widget: code %d\n--- got\n%s\n--- want\n%s", code, got, wantWidget)
	}
	if strings.Contains(got, "a.go:3") {
		t.Fatalf("Widget listed the type declaration:\n%s", got)
	}
}

func TestRefsOutsideAnyFunction(t *testing.T) {
	root := t.TempDir()
	const src = "package p\n" +
		"\n" +
		"var x Widget\n" +
		"\n" +
		"type Box struct {\n" +
		"\tF Widget\n" +
		"}\n"
	writeFile(t, filepath.Join(root, "a.go"), src)
	got, code := Refs(root, "Widget", nil)
	const want = "a.go:3  -\n" +
		"a.go:6  Box\n"
	if code != 0 || got != want {
		t.Fatalf("code %d\n--- got\n%s\n--- want\n%s", code, got, want)
	}
}

func TestRefsCollapsesSameLine(t *testing.T) {
	root := t.TempDir()
	const src = "package p\n" +
		"\n" +
		"func Use() { Draw(Draw()) }\n"
	writeFile(t, filepath.Join(root, "a.go"), src)
	got, code := Refs(root, "Draw", nil)
	const want = "a.go:3  Use\n"
	if code != 0 || got != want {
		t.Fatalf("code %d\n--- got\n%s\n--- want\n%s", code, got, want)
	}
	lines := strings.Split(strings.TrimSuffix(got, "\n"), "\n")
	if len(lines) != 1 {
		t.Fatalf("got %d lines, want 1:\n%s", len(lines), got)
	}
}

func TestRefsNotFound(t *testing.T) {
	root := t.TempDir()
	writeFile(t, filepath.Join(root, "a.go"), "package p\n\nfunc Use() { Draw() }\n")
	got, code := Refs(root, "Missing", nil)
	if code != 1 || got != "no use of Missing\n" {
		t.Fatalf("code %d, text %q", code, got)
	}
}

func TestRefsRejectsNonIdentifier(t *testing.T) {
	root := t.TempDir()
	const secret = "SECRET_FILE_BYTES"
	writeFile(t, filepath.Join(root, "a.go"), "package p\n\nfunc Use() { "+secret+"() }\n")
	for _, name := range []string{"a b", "", "a.b.c", ".Draw", "T.", "1x.Draw"} {
		got, code := Refs(root, name, nil)
		if code != 2 || got != "refs takes NAME or PKG.NAME, each a Go identifier\n" {
			t.Fatalf("name %q: code %d, text %q", name, code, got)
		}
		if strings.Contains(got, secret) {
			t.Fatalf("name %q printed file text", name)
		}
	}
}

func TestRefsQualifiedName(t *testing.T) {
	root := t.TempDir()
	writeFile(t, filepath.Join(root, "clitest", "clitest.go"), "package clitest\n"+
		"\n"+
		"func Main() {}\n"+
		"\n"+
		"func helper() {\n"+
		"\tMain()\n"+
		"}\n")
	writeFile(t, filepath.Join(root, "app", "app.go"), "package app\n"+
		"\n"+
		"import \"x/clitest\"\n"+
		"\n"+
		"func Main() {}\n"+
		"\n"+
		"func Run() {\n"+
		"\tclitest.Main()\n"+
		"\tMain()\n"+
		"}\n")
	writeFile(t, filepath.Join(root, "other", "other.go"), "package other\n"+
		"\n"+
		"type T struct{ Main int }\n"+
		"\n"+
		"func F(t T) int { return t.Main }\n")

	got, code := Refs(root, "clitest.Main", nil)
	const wantClitest = "app/app.go:8  Run\n" +
		"clitest/clitest.go:6  helper\n"
	if code != 0 || got != wantClitest {
		t.Fatalf("clitest.Main: code %d\n--- got\n%s\n--- want\n%s", code, got, wantClitest)
	}

	got, code = Refs(root, "app.Main", nil)
	const wantApp = "app/app.go:9  Run\n"
	if code != 0 || got != wantApp {
		t.Fatalf("app.Main: code %d\n--- got\n%s\n--- want\n%s", code, got, wantApp)
	}

	got, code = Refs(root, "nosuch.Main", nil)
	if code != 1 || got != "no use of nosuch.Main\n" {
		t.Fatalf("nosuch.Main: code %d, text %q", code, got)
	}

	got, code = Refs(root, "Main", nil)
	const wantBare = "app/app.go:8  Run\n" +
		"app/app.go:9  Run\n" +
		"clitest/clitest.go:6  helper\n" +
		"other/other.go:3  T\n" +
		"other/other.go:5  F\n"
	if code != 0 || got != wantBare {
		t.Fatalf("Main: code %d\n--- got\n%s\n--- want\n%s", code, got, wantBare)
	}
}

func TestRefsIsBounded(t *testing.T) {
	root := t.TempDir()
	var b strings.Builder
	b.WriteString("package p\n")
	for i := 0; i < 200; i++ {
		b.WriteString("func F")
		b.WriteString(itoa(i))
		b.WriteString("() { Draw() }\n")
	}
	writeFile(t, filepath.Join(root, "a.go"), b.String())
	got, code := Refs(root, "Draw", nil)
	if code != 0 {
		t.Fatalf("code %d\n%s", code, got)
	}
	lines := strings.Split(strings.TrimSuffix(got, "\n"), "\n")
	if len(lines) != 150 {
		t.Fatalf("got %d lines, want 150", len(lines))
	}
	const wantLast = "cut: 51 more uses omitted; narrow with PATH"
	if lines[len(lines)-1] != wantLast {
		t.Fatalf("last line %q, want %q", lines[len(lines)-1], wantLast)
	}
	doc, text, vcode := RefsValue(root, "Draw", nil, "")
	if vcode != 0 || text != got {
		t.Fatalf("value code %d\n%s", vcode, text)
	}
	value, ok := doc.(refsDoc)
	if !ok {
		t.Fatalf("doc type %T", doc)
	}
	if value.Cut != 51 || len(value.Items) != 149 || value.Name != "Draw" {
		t.Fatalf("cut %d items %d name %q", value.Cut, len(value.Items), value.Name)
	}
}

func TestRefsSkipsDirsAndOutsideRoot(t *testing.T) {
	root := t.TempDir()
	writeFile(t, filepath.Join(root, "keep.go"), "package p\n\nfunc Use() { Visible() }\n")
	skipped := []struct{ dir, name string }{
		{".git", "InGit"},
		{".worktrees", "InWorktrees"},
		{".scratch", "InScratch"},
		{"vendor", "InVendor"},
		{"testdata", "InTestdata"},
	}
	for _, s := range skipped {
		body := "package p\n\nfunc Use() { " + s.name + "() }\n"
		writeFile(t, filepath.Join(root, s.dir, "f.go"), body)
	}
	writeFile(t, filepath.Join(root, "sub", "testdata", "f.go"), "package p\n\nfunc Use() { Nested() }\n")
	for _, s := range skipped {
		got, code := Refs(root, s.name, nil)
		if code != 1 || got != "no use of "+s.name+"\n" {
			t.Fatalf("walk found %s in %s: code %d\n%s", s.name, s.dir, code, got)
		}
		got, code = Refs(root, s.name, []string{s.dir})
		if code != 0 || !strings.Contains(got, s.dir+"/") || !strings.Contains(got, "Use") {
			t.Fatalf("path %s did not find %s: code %d\n%s", s.dir, s.name, code, got)
		}
	}
	if got, code := Refs(root, "Nested", nil); code != 1 || got != "no use of Nested\n" {
		t.Fatalf("walk searched a nested testdata, code %d\n%s", code, got)
	}
	if got, code := Refs(root, "Visible", nil); code != 0 || !strings.Contains(got, "Use") {
		t.Fatalf("visible: code %d\n%s", code, got)
	}

	parent := t.TempDir()
	inner := filepath.Join(parent, "root")
	if err := os.Mkdir(inner, 0o755); err != nil {
		t.Fatal(err)
	}
	const secret = "SECRET_OUTSIDE_BYTES"
	outside := filepath.Join(parent, "x.go")
	writeFile(t, outside, "package p\n\nfunc Use() { "+secret+"() }\n")
	if err := os.Symlink(outside, filepath.Join(inner, "link.go")); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{"../x.go", outside, "link.go"} {
		got, code := Refs(inner, secret, []string{path})
		if code != 2 || got != path+" is outside the working directory\n" {
			t.Fatalf("%s: code %d, text %q", path, code, got)
		}
		if strings.Contains(got, secret) {
			t.Fatalf("%s printed the outside file", path)
		}
	}
}

func TestRefsIsDeterministic(t *testing.T) {
	root := t.TempDir()
	const src = "package p\n\nfunc Use() { Draw() }\n"
	writeFile(t, filepath.Join(root, "z.go"), src)
	writeFile(t, filepath.Join(root, "a.go"), src)
	first, code := Refs(root, "Draw", nil)
	second, code2 := Refs(root, "Draw", nil)
	if code != 0 || code2 != 0 || first != second {
		t.Fatalf("codes %d %d\n--- first\n%s\n--- second\n%s", code, code2, first, second)
	}
	const want = "a.go:3  Use\n" +
		"z.go:3  Use\n"
	if first != want {
		t.Fatalf("not sorted by path then line:\n--- got\n%s\n--- want\n%s", first, want)
	}
}

func TestRefsMatchesLocalAndField(t *testing.T) {
	root := t.TempDir()
	const src = "package p\n" +
		"\n" +
		"type Box struct {\n" +
		"\tDraw int\n" +
		"}\n" +
		"\n" +
		"func Use() {\n" +
		"\tDraw := 1\n" +
		"\t_ = Draw\n" +
		"}\n"
	writeFile(t, filepath.Join(root, "a.go"), src)
	got, code := Refs(root, "Draw", nil)
	const want = "a.go:4  Box\n" +
		"a.go:8  Use\n" +
		"a.go:9  Use\n"
	if code != 0 || got != want {
		t.Fatalf("code %d\n--- got\n%s\n--- want\n%s", code, got, want)
	}
}

func TestRefsReadsPartialAST(t *testing.T) {
	root := t.TempDir()
	const src = "package p\n" +
		"\n" +
		"func Use() { Draw() }\n" +
		"\n" +
		"func Bad( {\n" +
		"\tDraw()\n" +
		"}\n"
	writeFile(t, filepath.Join(root, "a.go"), src)
	got, code := Refs(root, "Draw", nil)
	const want = "a.go:3  Use\n"
	if code != 0 || got != want {
		t.Fatalf("code %d\n--- got\n%s\n--- want\n%s", code, got, want)
	}
}
