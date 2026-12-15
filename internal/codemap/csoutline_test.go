// SPDX-License-Identifier: GPL-3.0-or-later

package codemap

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

// csFixture is the outline fixture of S1798: a block namespace, a class with
// two constructors, a method, an expression-bodied method, two properties, an
// indexer, an event and a field, and nested types of each kind. Only the types,
// constructors, methods and properties are listed.
const csFixture = `// SPDX-License-Identifier: GPL-3.0-or-later
using System;

namespace Demo.Shapes
{
    /// <summary>A shape.</summary>
    [Serializable]
    public class Shape
    {
        private int _count;
        public event EventHandler Changed;
        public int this[int i] { get { return i; } }

        public Shape() { }

        public Shape(int count)
            : this()
        {
            _count = count;
        }

        public int Count { get; set; }

        public int Size
        {
            get { return _count; }
            set { _count = value; }
        }

        public int Double() => _count * 2;

        public void Run(
            int a,
            string b)
        {
            if (a > 0)
            {
                Console.WriteLine(b);
            }
        }

        public class Inner
        {
            public void Go() { }
        }

        public struct Point { }
        public interface IDraw { void Draw(); }
        public enum Color { Red, Green }
        public record Pair(int A, int B);
    }
}
`

// csWant is the item of a C# declaration named name. Bare and Recv come from
// the dotted name, as csItems sets them.
func csWant(kind, name string, start, end int) item {
	it := item{Kind: kind, Name: name, Bare: name, Start: start, End: end}
	if i := strings.LastIndex(name, "."); i >= 0 {
		it.Recv, it.Bare = name[:i], name[i+1:]
	}
	return it
}

func TestCSItemsOutlineShape(t *testing.T) {
	want := []item{
		csWant("type", "Shape", 6, 51),
		csWant("method", "Shape.Shape", 14, 14),
		csWant("method", "Shape.Shape", 16, 20),
		csWant("property", "Shape.Count", 22, 22),
		csWant("property", "Shape.Size", 24, 28),
		csWant("method", "Shape.Double", 30, 30),
		csWant("method", "Shape.Run", 32, 40),
		csWant("type", "Inner", 42, 45),
		csWant("method", "Inner.Go", 44, 44),
		csWant("type", "Point", 47, 47),
		csWant("type", "IDraw", 48, 48),
		csWant("method", "IDraw.Draw", 48, 48),
		csWant("type", "Color", 49, 49),
		csWant("type", "Pair", 50, 50),
	}
	if got := csItems(csFixture); !slices.Equal(got, want) {
		t.Fatalf("items %+v, want %+v", got, want)
	}
}

// TestCSItemsScan covers what the S1798 fixture does not: comments and each
// literal kind hiding braces, attribute and doc lines, a signature over lines,
// a method ending in a semicolon, generic methods, statements in a body, a
// file-scoped namespace, a destructor, field initializers, expression-bodied
// and accessor properties, record forms and a body that never closes.
func TestCSItemsScan(t *testing.T) {
	for _, tc := range []struct {
		name string
		src  string
		want []string
	}{
		{"comments hide braces and types",
			"class A\n{\n    // class B {\n    /* class C\n       { */\n    public void M() { } // }\n}\n",
			[]string{"type A 1-7", "method A.M 6-6"}},
		{"strings and char literals hide braces and types",
			"class A\n{\n    string s = \"a\\\" { class B {\";\n    string v = @\"{ \"\" }\";\n" +
				"    string i = $\"{x} {{ }}\";\n    string r = \"\"\"\n        { class B {\n        \"\"\";\n" +
				"    char c = '{';\n    public void M() { }\n}\n",
			[]string{"type A 1-11", "method A.M 10-10"}},
		{"attribute and doc line above a member",
			"class A\n{\n    /// <summary>Does M.</summary>\n    [Obsolete]\n    public void M()\n    {\n    }\n}\n",
			[]string{"type A 1-8", "method A.M 3-7"}},
		{"signature over several lines, with a default value",
			"class A\n{\n    public void M(\n        int a = 1,\n        string b)\n    {\n    }\n}\n",
			[]string{"type A 1-8", "method A.M 3-7"}},
		{"verbatim string with a doubled quote over lines",
			"class A\n{\n    string v = @\"a\"\"\n{ class B {\n\";\n    public void M() { }\n}\n",
			[]string{"type A 1-7", "method A.M 6-6"}},
		{"verbatim string that ends in a backslash",
			"class A\n{\n    string p = @\"C:\\dir\\\";\n    public void M() { }\n}\n",
			[]string{"type A 1-5", "method A.M 4-4"}},
		{"preprocessor line above a member",
			"class A\n{\n#region Public\n    /// <summary>Does M.</summary>\n    public void M() { }\n#endregion\n}\n",
			[]string{"type A 1-7", "method A.M 4-5"}},
		{"delegate, operator and event accessors are not listed",
			"class A\n{\n    public delegate void D(int x);\n    public static A operator +(A a, A b) => a;\n" +
				"    public static implicit operator int(A a) => 0;\n    public event EventHandler E\n    {\n" +
				"        add { }\n        remove { }\n    }\n    public void M() { }\n}\n",
			[]string{"type A 1-12", "method A.M 11-11"}},
		{"methods that end in a semicolon",
			"interface I\n{\n    void M();\n    int N(int x);\n}\n",
			[]string{"type I 1-5", "method I.M 3-3", "method I.N 4-4"}},
		{"generic methods with and without a where clause",
			"class A\n{\n    public T Get<T>() { return default; }\n    public T Set<T>(T x) where T : class { return x; }\n}\n",
			[]string{"type A 1-5", "method A.Get 3-3", "method A.Set 4-4"}},
		{"statements in a body are not listed",
			"class A\n{\n    void M()\n    {\n        if (x) {\n        }\n        foreach (var y in z) {\n        }\n    }\n}\n",
			[]string{"type A 1-10", "method A.M 3-9"}},
		{"file-scoped namespace",
			"namespace Demo;\npublic class B\n{\n    public void M() { }\n}\n",
			[]string{"type B 2-5", "method B.M 4-4"}},
		{"destructor is not a constructor",
			"class A\n{\n    ~A() { }\n    public void M() { }\n}\n",
			[]string{"type A 1-5", "method A.M 4-4"}},
		{"field initializers with a call or a lambda are not methods",
			"class A\n{\n    int f = Make(1);\n    Func<int> g = () => { return 1; };\n    public void M() { }\n}\n",
			[]string{"type A 1-6", "method A.M 5-5"}},
		{"expression-bodied and accessor properties",
			"class A\n{\n    public int X => 1;\n    public int Y { get; init; }\n    public int Z\n    {\n        get { return 1; }\n    }\n}\n",
			[]string{"type A 1-9", "property A.X 3-3", "property A.Y 4-4", "property A.Z 5-8"}},
		{"record class and record struct",
			"public record class Q\n{\n}\npublic record struct R(int X);\n",
			[]string{"type Q 1-3", "type R 4-4"}},
		{"lambda block and chained call form one member",
			"class A\n{\n    public object M() => Xs.Select(x =>\n    {\n        return x;\n    })\n    .ToList();\n    public void N() { }\n}\n",
			[]string{"type A 1-9", "method A.M 3-7", "method A.N 8-8"}},
		{"field initializer with an object initializer and a call",
			"class A\n{\n    static object f = new B { X = 1 }.Build();\n    public void N() { }\n}\n",
			[]string{"type A 1-5", "method A.N 4-4"}},
		{"expression-bodied properties with an object initializer and a switch",
			"class A\n{\n    public B P => new B { X = 1 };\n    public int Q => K switch\n    {\n        1 => 2,\n        _ => 3,\n    };\n    public void N() { }\n}\n",
			[]string{"type A 1-10", "property A.P 3-3", "property A.Q 4-8", "method A.N 9-9"}},
		{"two where clauses and a statement in the body",
			"class A\n{\n    public void Copy<T, U>(T a) where T : class where U : struct\n    {\n        if (a != null)\n        {\n        }\n    }\n}\n",
			[]string{"type A 1-9", "method A.Copy 3-8"}},
		{"one-line attributed members, one above another",
			"class A\n{\n    [Fact] public void One() { }\n    [Fact] public void Two() { }\n}\n",
			[]string{"type A 1-5", "method A.One 3-3", "method A.Two 4-4"}},
		{"global:: in a return type and a property type",
			"class A\n{\n    public global::System.Text.StringBuilder M() { return null; }\n    public global::System.Text.StringBuilder P => null;\n}\n",
			[]string{"type A 1-5", "method A.M 3-3", "property A.P 4-4"}},
		{"accessors that start with a modifier or an attribute",
			"class A\n{\n    public int X { private get; set; }\n    public int Z { [Obsolete] get { return 1; } }\n}\n",
			[]string{"type A 1-5", "property A.X 3-3", "property A.Z 4-4"}},
		{"a type keyword in an expression body is not a type",
			"class A\n{\n    public bool M() => record is null;\n    public int N() { return 1; }\n}\n",
			[]string{"type A 1-5", "method A.M 3-3", "method A.N 4-4"}},
		{"body that never closes ends at the last line",
			"class A\n{\n    public void M()\n    {\n",
			[]string{"type A 1-4", "method A.M 3-4"}},
	} {
		var got []string
		for _, it := range csItems(tc.src) {
			got = append(got, fmt.Sprintf("%s %s %d-%d", it.Kind, it.Name, it.Start, it.End))
		}
		if !slices.Equal(got, tc.want) {
			t.Errorf("%s: got %q, want %q", tc.name, got, tc.want)
		}
	}
}

// csSmall is a small C# file: a class with a property and a method.
const csSmall = "class Store\n" +
	"{\n" +
	"    public int Count { get; set; }\n" +
	"    public void Add(int x)\n" +
	"    {\n" +
	"    }\n" +
	"}\n"

func TestOutlineCSFile(t *testing.T) {
	root := t.TempDir()
	writeFile(t, filepath.Join(root, "a.cs"), csSmall)
	writeFile(t, filepath.Join(root, "pkg", "a.cs"), csSmall)
	writeFile(t, filepath.Join(root, "pkg", "b.txt"), "not code\n")
	got, code := Outline(root, "a.cs", "")
	want := "a.cs  7 lines\n" +
		"1-7  type  Store\n" +
		"3-3  property  Store.Count\n" +
		"4-6  method  Store.Add\n"
	if code != 0 || got != want {
		t.Fatalf("code %d\n--- got\n%s--- want\n%s", code, got, want)
	}
	got, code = Outline(root, "a.cs", "Add")
	if want := "a.cs  7 lines\n4-6  method  Store.Add\n"; code != 0 || got != want {
		t.Fatalf("match Add: code %d\n--- got\n%s--- want\n%s", code, got, want)
	}
	got, code = Outline(root, "pkg", "")
	if want := oneBlock(t, root, "pkg/a.cs"); code != 0 || got != want {
		t.Fatalf("directory: code %d\n--- got\n%s--- want\n%s", code, got, want)
	}
}

// csDeclText is the one-declaration Sym text of src: header, then lines start
// to end with their numbers.
func csDeclText(src, header string, start, end int) string {
	lines := splitLines(src)
	var b strings.Builder
	b.WriteString(header + "\n")
	for n := start; n <= end; n++ {
		fmt.Fprintf(&b, "%d\t%s\n", n, lines[n-1])
	}
	return b.String()
}

func TestSymCSharp(t *testing.T) {
	root := t.TempDir()
	const cs = "namespace Lab\n" +
		"{\n" +
		"    public class DiffractResult\n" +
		"    {\n" +
		"        public double Peak { get; set; }\n" +
		"        public void Fit(double x)\n" +
		"        {\n" +
		"        }\n" +
		"    }\n" +
		"}\n"
	writeFile(t, filepath.Join(root, "a.cs"), cs)
	writeFile(t, filepath.Join(root, "b.go"), "package lab\n\nfunc Fit() {}\n")
	for _, tc := range []struct{ name, want string }{
		{"DiffractResult", csDeclText(cs, "a.cs:3-9  type  DiffractResult", 3, 9)},
		{"Peak", csDeclText(cs, "a.cs:5-5  property  DiffractResult.Peak", 5, 5)},
		{"DiffractResult.Peak", csDeclText(cs, "a.cs:5-5  property  DiffractResult.Peak", 5, 5)},
		{"DiffractResult.Fit", csDeclText(cs, "a.cs:6-8  method  DiffractResult.Fit", 6, 8)},
		{"Fit", "a.cs:6-8  method  DiffractResult.Fit\nb.go:3-3  func  Fit\npass one path to print one declaration\n"},
	} {
		got, code := Sym(root, tc.name, nil)
		if code != 0 || got != tc.want {
			t.Errorf("%s: code %d\n--- got\n%s--- want\n%s", tc.name, code, got, tc.want)
		}
	}
}

// TestRefsSkipsCSharpFiles guards ork api refs, which stays Go only: goFiles
// keeps .cs files for sym, and the .cs file here parses as Go, so only the
// extension keeps it out (S1798).
// ork:passes-on-base
func TestRefsSkipsCSharpFiles(t *testing.T) {
	root := t.TempDir()
	writeFile(t, filepath.Join(root, "a.cs"), "package p\n\nfunc caller() {\n\ttop()\n}\n")
	writeFile(t, filepath.Join(root, "b.go"), "package p\n\nfunc caller() {\n\ttop()\n}\n")
	got, code := Refs(root, "top", nil)
	if want := "b.go:4  caller\n"; code != 0 || got != want {
		t.Fatalf("code %d\n--- got\n%s--- want\n%s", code, got, want)
	}
}

// csGit runs git in dir with a fixed identity and returns its trimmed output.
func csGit(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
	cmd.Env = append(os.Environ(),
		"GIT_AUTHOR_NAME=Ork Test", "GIT_AUTHOR_EMAIL=ork@example.com",
		"GIT_COMMITTER_NAME=Ork Test", "GIT_COMMITTER_EMAIL=ork@example.com",
		"GIT_CONFIG_COUNT=1", "GIT_CONFIG_KEY_0=commit.gpgsign", "GIT_CONFIG_VALUE_0=false",
	)
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("git -C %s %v: %v", dir, args, err)
	}
	return strings.TrimSpace(string(out))
}

// csBase and csEdited are the two versions of a.cs for TestChangedCSharpMembers:
// the edit changes one line of Fit, and Gone is deleted.
const csBase = "class DiffractResult\n" +
	"{\n" +
	"    public void Fit(double x)\n" +
	"    {\n" +
	"        Run(x);\n" +
	"    }\n" +
	"\n" +
	"    public void Gone()\n" +
	"    {\n" +
	"    }\n" +
	"}\n"

const csEdited = "class DiffractResult\n" +
	"{\n" +
	"    public void Fit(double x)\n" +
	"    {\n" +
	"        Run(x * 2);\n" +
	"    }\n" +
	"}\n"

func TestChangedCSharpMembers(t *testing.T) {
	root := t.TempDir()
	csGit(t, root, "init", "-q")
	writeFile(t, filepath.Join(root, "a.cs"), csBase)
	writeFile(t, filepath.Join(root, "view.xaml"), "<Window />\n")
	csGit(t, root, "add", ".")
	csGit(t, root, "commit", "-q", "-m", "base")
	base := csGit(t, root, "rev-parse", "HEAD")
	writeFile(t, filepath.Join(root, "a.cs"), csEdited)
	writeFile(t, filepath.Join(root, "view.xaml"), "<Window x:Name=\"w\" />\n")
	diff := csGit(t, root, "diff", "-U0", "--no-renames", base)
	_, got, code := Changed(context.Background(), ChangedInput{
		Root: root, Git: "git", Timeout: time.Minute,
		Base: "main", MergeBase: base, Diff: diff,
	})
	want := "base main\n" +
		"merge-base " + base + "\n" +
		"a.cs\n" +
		"1-7  type  DiffractResult\n" +
		"3-6  method  DiffractResult.Fit\n" +
		"8-10  method  DiffractResult.Gone  deleted\n" +
		"view.xaml\n"
	if code != 0 || got != want {
		t.Fatalf("code %d\n--- got\n%s--- want\n%s", code, got, want)
	}
}
