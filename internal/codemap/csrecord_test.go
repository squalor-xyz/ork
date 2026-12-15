// SPDX-License-Identifier: GPL-3.0-or-later

package codemap

import (
	"path/filepath"
	"testing"
)

// csRecordFixture is the record fixture of S1801: a record with a multi-line
// positional list (an attribute, a default value and a generic type with a
// comma), a record struct, a record class, a generic record, and defaults that
// hold < and << operators. A comment and a string each hold text that looks like
// a record header.
const csRecordFixture = `namespace Shop
{
    // record Ghost(string Phantom) is only a comment.
    public class Log
    {
        public const string Text = "record Ghost(string Phantom) is only text";
    }

    public record BatchItem(
        [property: JsonPropertyName("path")] string RelativePath,
        int Count = 0,
        Dictionary<string, int> Tags);

    public record struct Pt(int X);
    public record class Named(string Name);
    public record Pair<TKey, TValue>(TKey Key, TValue Value);
    public record Bits(int Flags = 1 << 4, bool Ok = 1 < 2, int Mask = 2);
}
`

// TestSymFindsCSharpRecordParameters checks that sym finds each positional
// parameter of a C# record by its bare name and as Record.Param, and that text
// in a comment or a string is not read as a record (S1801, adj 1194).
func TestSymFindsCSharpRecordParameters(t *testing.T) {
	root := t.TempDir()
	writeFile(t, filepath.Join(root, "a.cs"), csRecordFixture)
	for _, tc := range []struct {
		name, header string
		line         int
	}{
		{"RelativePath", "a.cs:10-10  param  BatchItem.RelativePath", 10},
		{"BatchItem.RelativePath", "a.cs:10-10  param  BatchItem.RelativePath", 10},
		{"Count", "a.cs:11-11  param  BatchItem.Count", 11},
		{"Tags", "a.cs:12-12  param  BatchItem.Tags", 12},
		{"Pt.X", "a.cs:14-14  param  Pt.X", 14},
		{"Named.Name", "a.cs:15-15  param  Named.Name", 15},
		{"Pair.Value", "a.cs:16-16  param  Pair.Value", 16},
		{"Flags", "a.cs:17-17  param  Bits.Flags", 17},
		{"Ok", "a.cs:17-17  param  Bits.Ok", 17},
		{"Mask", "a.cs:17-17  param  Bits.Mask", 17},
	} {
		want := csDeclText(csRecordFixture, tc.header, tc.line, tc.line)
		got, code := Sym(root, tc.name, nil)
		if code != 0 || got != want {
			t.Errorf("%s: code %d\n--- got\n%s--- want\n%s", tc.name, code, got, want)
		}
	}
	// Phantom is only in the comment and the string. string is the type before the
	// comma of Dictionary<string, int>; a split there would read it as a parameter.
	for _, name := range []string{"Phantom", "string"} {
		if got, code := Sym(root, name, nil); code != 1 || got != "no definition of "+name+"\n" {
			t.Errorf("%s: code %d\n--- got\n%s", name, code, got)
		}
	}
}

const (
	csRecordFile = "namespace Shop\n{\n    public record BatchItem(string RelativePath);\n}\n"
	goWrapFile   = "package shop\n\ntype Wrap struct{}\n\nfunc (w Wrap) RelativePath() {}\n"
)

// TestSymRecordParameterNeedsRecordQualifier checks that a wrong record name finds
// no parameter, that the bare name finds the parameter and a Go method of the same
// name, and that sym on a .go file still finds its method (S1801).
func TestSymRecordParameterNeedsRecordQualifier(t *testing.T) {
	root := t.TempDir()
	writeFile(t, filepath.Join(root, "a.cs"), csRecordFile)
	writeFile(t, filepath.Join(root, "b.go"), goWrapFile)
	want := "a.cs:3-3  param  BatchItem.RelativePath\nb.go:5-5  method  (Wrap) RelativePath\npass one path to print one declaration\n"
	if got, code := Sym(root, "RelativePath", nil); code != 0 || got != want {
		t.Errorf("bare name: code %d\n--- got\n%s--- want\n%s", code, got, want)
	}
	if got, code := Sym(root, "Other.RelativePath", nil); code != 1 || got != "no definition of Other.RelativePath\n" {
		t.Errorf("wrong qualifier: code %d\n--- got\n%s", code, got)
	}
	wantGo := csDeclText(goWrapFile, "b.go:5-5  method  (Wrap) RelativePath", 5, 5)
	if got, code := Sym(root, "Wrap.RelativePath", []string{"b.go"}); code != 0 || got != wantGo {
		t.Errorf("go method: code %d\n--- got\n%s--- want\n%s", code, got, wantGo)
	}
}
