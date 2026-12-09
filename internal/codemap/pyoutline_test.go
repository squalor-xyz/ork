// SPDX-License-Identifier: GPL-3.0-or-later

package codemap

import (
	"fmt"
	"path/filepath"
	"strings"
	"testing"
)

// pyFixture is the a.py fixture of S969: a decorated function with a nested
// one, a class with a docstring holding a def line, a decorated method and a
// method whose signature runs over three lines, and a top-level async def.
const pyFixture = "import os\n" +
	"\n" +
	"@decorator\n" +
	"def top(a, b):\n" +
	"    def inner():\n" +
	"        return 1\n" +
	"    return inner()\n" +
	"\n" +
	"class Store(Base):\n" +
	"    \"\"\"Doc.\n" +
	"def not_a_def():\n" +
	"    \"\"\"\n" +
	"    @property\n" +
	"    def path(self):\n" +
	"        return self._p\n" +
	"\n" +
	"    async def load(\n" +
	"        self,\n" +
	"):\n" +
	"        pass\n" +
	"\n" +
	"async def main():\n" +
	"    pass\n"

func TestPyItemsOutlineShape(t *testing.T) {
	items := pyItems(pyFixture)
	var got []string
	for _, it := range items {
		got = append(got, fmt.Sprintf("{%s %s %d-%d}", it.Kind, it.Name, it.Start, it.End))
	}
	want := []string{
		"{func top 3-7}",
		"{class Store 9-20}",
		"{method Store.path 13-15}",
		"{method Store.load 17-20}",
		"{func main 22-23}",
	}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Fatalf("items:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	if items[2].Bare != "path" || items[2].Recv != "Store" {
		t.Fatalf("Store.path: Bare %q Recv %q", items[2].Bare, items[2].Recv)
	}
	if items[3].Bare != "load" || items[3].Recv != "Store" {
		t.Fatalf("Store.load: Bare %q Recv %q", items[3].Bare, items[3].Recv)
	}
	for _, it := range items {
		if it.Bare == "inner" || it.Bare == "not_a_def" {
			t.Fatalf("listed %s", it.Name)
		}
	}
}

// TestPyItemsScannerEdges covers what the a.py fixture does not: brackets in
// a comment or a quoted string, an escaped quote, a triple-quoted string that
// closes on its own line, a comment at column 0 inside a function, defs and
// classes nested in a method or a class, and a trailing comment at the end of
// the file (the last non-blank line ends the last block).
func TestPyItemsScannerEdges(t *testing.T) {
	const src = "def a(x=\"(\", y=')'):\n" + // 1
		"    s = \"\"\"one line\"\"\"\n" + // 2
		"    t = 1  # comment (\n" + // 3
		"# comment at column 0\n" + // 4
		"    u = 'a\\'('\n" + // 5
		"    return x\n" + // 6
		"\n" + // 7
		"class C:\n" + // 8
		"    def m(self):\n" + // 9
		"        def helper():\n" + // 10
		"            pass\n" + // 11
		"        return helper\n" + // 12
		"    class Inner:\n" + // 13
		"        def deep(self):\n" + // 14
		"            pass\n" + // 15
		"    def n(self):\n" + // 16
		"        return 1\n" + // 17
		"\n" + // 18
		"def b():\n" + // 19
		"    pass\n" + // 20
		"# end\n" // 21
	var got []string
	for _, it := range pyItems(src) {
		got = append(got, fmt.Sprintf("{%s %s %d-%d}", it.Kind, it.Name, it.Start, it.End))
	}
	want := []string{
		"{func a 1-6}",
		"{class C 8-17}",
		"{method C.m 9-12}",
		"{method C.n 16-17}",
		"{func b 19-21}",
	}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Fatalf("items:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

// TestPyItemsStrayCloser: a stray closing bracket does not carry a negative
// depth, so a later multi-line signature still reads as one header.
func TestPyItemsStrayCloser(t *testing.T) {
	const src = "x = 1)\n" + // 1
		"def b(\n" + // 2
		"    a,\n" + // 3
		"):\n" + // 4
		"    pass\n" // 5
	items := pyItems(src)
	if len(items) != 1 || items[0].Name != "b" || items[0].Start != 2 || items[0].End != 5 {
		t.Fatalf("items %+v, want b 2-5", items)
	}
}

func TestOutlinePythonFile(t *testing.T) {
	root := t.TempDir()
	writeFile(t, filepath.Join(root, "a.py"), pyFixture)
	got, code := Outline(root, "a.py", "")
	want := "a.py  23 lines\n" +
		"3-7  func  top\n" +
		"9-20  class  Store\n" +
		"13-15  method  Store.path\n" +
		"17-20  method  Store.load\n" +
		"22-23  func  main\n"
	if code != 0 || got != want {
		t.Fatalf("code %d\n--- got\n%s--- want\n%s", code, got, want)
	}
	got, code = Outline(root, "a.py", "Store")
	want = "a.py  23 lines\n" +
		"9-20  class  Store\n" +
		"13-15  method  Store.path\n" +
		"17-20  method  Store.load\n"
	if code != 0 || got != want {
		t.Fatalf("match Store: code %d\n--- got\n%s--- want\n%s", code, got, want)
	}
}

func TestSymFindsPythonDefinitions(t *testing.T) {
	root := t.TempDir()
	writeFile(t, filepath.Join(root, "a.py"), pyFixture)
	writeFile(t, filepath.Join(root, "b.go"), "package p\nfunc Other() {}\n")
	lines := splitLines(pyFixture)
	body := func(header string, start, end int) string {
		var b strings.Builder
		b.WriteString(header + "\n")
		for n := start; n <= end; n++ {
			fmt.Fprintf(&b, "%d\t%s\n", n, lines[n-1])
		}
		return b.String()
	}
	got, code := Sym(root, "top", nil)
	if want := body("a.py:3-7  func  top", 3, 7); code != 0 || got != want {
		t.Fatalf("top: code %d\n--- got\n%s--- want\n%s", code, got, want)
	}
	got, code = Sym(root, "Store.load", nil)
	if want := body("a.py:17-20  method  Store.load", 17, 20); code != 0 || got != want {
		t.Fatalf("Store.load: code %d\n--- got\n%s--- want\n%s", code, got, want)
	}
	got, code = Sym(root, "load", []string{"a.py"})
	if want := body("a.py:17-20  method  Store.load", 17, 20); code != 0 || got != want {
		t.Fatalf("load in a.py: code %d\n--- got\n%s--- want\n%s", code, got, want)
	}
	got, code = Sym(root, "Other", nil)
	if want := "b.go:2-2  func  Other\n2\tfunc Other() {}\n"; code != 0 || got != want {
		t.Fatalf("Other: code %d\n--- got\n%s--- want\n%s", code, got, want)
	}
}

// TestRefsSkipsPythonFiles guards ork api refs: goFiles now keeps .py files
// for sym, and refs must still read Go only (S969). The .py file holds text
// that parses as Go, so only the extension keeps it out.
// ork:passes-on-base
func TestRefsSkipsPythonFiles(t *testing.T) {
	root := t.TempDir()
	writeFile(t, filepath.Join(root, "a.py"), "package p\n\nfunc caller() {\n\ttop()\n}\n")
	writeFile(t, filepath.Join(root, "b.go"), "package p\n\nfunc caller() {\n\ttop()\n}\n")
	got, code := Refs(root, "top", nil)
	if want := "b.go:4  caller\n"; code != 0 || got != want {
		t.Fatalf("code %d\n--- got\n%s--- want\n%s", code, got, want)
	}
}

func TestSymSkipsVirtualenvs(t *testing.T) {
	root := t.TempDir()
	writeFile(t, filepath.Join(root, "a.py"), "def top():\n    pass\n")
	writeFile(t, filepath.Join(root, ".venv", "lib", "x.py"), "def top():\n    pass\n")
	writeFile(t, filepath.Join(root, "venv", "y.py"), "def top():\n    pass\n")
	got, code := Sym(root, "top", nil)
	if want := "a.py:1-2  func  top\n1\tdef top():\n2\t    pass\n"; code != 0 || got != want {
		t.Fatalf("code %d\n--- got\n%s--- want\n%s", code, got, want)
	}
	got, code = Sym(root, "top", []string{"venv"})
	if want := "venv/y.py:1-2  func  top\n1\tdef top():\n2\t    pass\n"; code != 0 || got != want {
		t.Fatalf("path venv: code %d\n--- got\n%s--- want\n%s", code, got, want)
	}
}
