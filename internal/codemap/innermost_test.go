// SPDX-License-Identifier: GPL-3.0-or-later

package codemap

import (
	"fmt"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestResolveFilesMarkdownParagraphHoldsTheRange(t *testing.T) {
	root := t.TempDir()
	src := "# Big\n\n"
	for i := 1; i <= 40; i++ {
		src += fmt.Sprintf("row %d\n", i)
	}
	writeFile(t, filepath.Join(root, "long.md"), src+"\n"+mdParas(1, 3))
	checkResolvedFiles(t, root, "- `long.md:38-40`\n",
		"S1\nlong.md  54 lines\n  38-40  h1  Big  1-54\n  38-40  paragraph  3-42  row 1\n",
		[]anchorDoc{{Start: 38, End: 40, Kind: "h1", Name: "Big", SymbolStart: 1, SymbolEnd: 54},
			{Start: 38, End: 40, Note: "paragraph", Name: "row 1", SymbolStart: 3, SymbolEnd: 42}})
}

func TestResolveFilesGoBlockInLongFunc(t *testing.T) {
	root := t.TempDir()
	writeFile(t, filepath.Join(root, "a.go"), "package a\n\nfunc Long(x int) int {\n"+
		strings.Repeat("_ = x\n", 30)+"if x > 0 {\nx++\nx--\n}\n"+
		strings.Repeat("_ = x\n", 10)+"return x\n}\n")
	checkResolvedFiles(t, root, "- `a.go:35-36`\n",
		"S1\na.go  49 lines\n  35-36  func  Long  3-49\n  35-36  block  34-37  if x > 0 {\n",
		[]anchorDoc{{Start: 35, End: 36, Kind: "func", Name: "Long", SymbolStart: 3, SymbolEnd: 49},
			{Start: 35, End: 36, Note: "block", Name: "if x > 0 {", SymbolStart: 34, SymbolEnd: 37}})
}

// TestResolveFilesGoBlockGuards covers ranges without a block and short funcs.
// ork:passes-on-base
func TestResolveFilesGoBlockGuards(t *testing.T) {
	root := t.TempDir()
	writeFile(t, filepath.Join(root, "a.go"), "package a\n\nfunc Long(x int) int {\n"+
		strings.Repeat("_ = x\n", 30)+"if x > 0 {\nx++\nx--\n}\n"+
		strings.Repeat("_ = x\n", 10)+"return x\n}\n")
	t.Run("no compound statement", func(t *testing.T) {
		checkResolvedFiles(t, root, "- `a.go:10-12`\n", "S1\na.go  49 lines\n  10-12  func  Long  3-49\n",
			[]anchorDoc{{Start: 10, End: 12, Kind: "func", Name: "Long", SymbolStart: 3, SymbolEnd: 49}})
	})
	writeFile(t, filepath.Join(root, "short.go"), "package a\n\nfunc Short(x int) {\nif x > 0 {\nx++\n}\n}\n")
	t.Run("short func", func(t *testing.T) {
		checkResolvedFiles(t, root, "- `short.go:5`\n", "S1\nshort.go  7 lines\n  5-5  func  Short  3-7\n",
			[]anchorDoc{{Start: 5, End: 5, Kind: "func", Name: "Short", SymbolStart: 3, SymbolEnd: 7}})
	})
	// The statement must be shorter than the func (Implement 4).
	writeFile(t, filepath.Join(root, "same.go"), "package a\n\nfunc Same(x int) { if x > 0 {\n"+
		strings.Repeat("x++\n", 30)+"} }\n")
	t.Run("statement as long as func", func(t *testing.T) {
		checkResolvedFiles(t, root, "- `same.go:10-12`\n", "S1\nsame.go  34 lines\n  10-12  func  Same  3-34\n",
			[]anchorDoc{{Start: 10, End: 12, Kind: "func", Name: "Same", SymbolStart: 3, SymbolEnd: 34}})
	})
	// Only a func or method gets a block line (Implement 4).
	writeFile(t, filepath.Join(root, "lit.go"), "package a\n\nvar F = func(x int) {\nif x > 0 {\nx++\n}\n"+
		strings.Repeat("x++\n", 30)+"}\n")
	t.Run("var with func literal", func(t *testing.T) {
		checkResolvedFiles(t, root, "- `lit.go:5`\n", "S1\nlit.go  37 lines\n  5-5  var  F  3-37\n",
			[]anchorDoc{{Start: 5, End: 5, Kind: "var", Name: "F", SymbolStart: 3, SymbolEnd: 37}})
	})
	// A parse error gives no block line (Implement 3).
	writeFile(t, filepath.Join(root, "broken.go"), "package a\n\nfunc Long(x int) int {\n"+
		strings.Repeat("_ = x\n", 30)+"if x > 0 {\nx++\nx--\n}\n"+
		strings.Repeat("_ = x\n", 10)+"return x\n}\n\nfunc Broken( {\n")
	t.Run("parse error", func(t *testing.T) {
		v, got, _ := ResolveFiles(root, "S1", "- `broken.go:35-36`\n")
		if !strings.HasPrefix(got, "S1\nbroken.go  51 lines\n  35-36  func  Long  3-49\n") || strings.Contains(got, "  block  ") {
			t.Fatalf("text %q; want the func line and no block line", got)
		}
		want := []anchorDoc{{Start: 35, End: 36, Kind: "func", Name: "Long", SymbolStart: 3, SymbolEnd: 49}}
		if a := v.(filesDoc).Files[0].Anchors; !reflect.DeepEqual(a, want) {
			t.Fatalf("anchors %#v; want %#v", a, want)
		}
	})
}

// TestResolveFilesGoBlockKinds covers Implement steps 3 and 4 through real output.
func TestResolveFilesGoBlockKinds(t *testing.T) {
	for _, tc := range []struct {
		name, block, first string
		start, end, cited  int
	}{
		{"if", "if true {\nx++\n}", "if true {", 35, 37, 36},
		{"for", "for x > 0 {\nx--\n}", "for x > 0 {", 35, 37, 36},
		{"range", "for range []int{x} {\nx++\n}", "for range []int{x} {", 35, 37, 36},
		{"switch", "switch x {\ncase 0: x++\n}", "switch x {", 35, 37, 35},
		{"type switch", "switch v := any(x).(type) {\ncase int: _ = v\n}", "switch v := any(x).(type) {", 35, 37, 35},
		{"select", "select {\ndefault: x++\n}", "select {", 35, 37, 35},
		{"case", "switch x {\ncase 0:\nx++\n}", "case 0:", 36, 37, 37},
		{"comm", "select {\ncase <-make(chan int):\nx++\n}", "case <-make(chan int):", 36, 37, 37},
		{"literal", "_ = func() {\nx++\n}", "_ = func() {", 35, 37, 36},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			src := "package a\n\nfunc Long(x int) {\n" + strings.Repeat("_ = x\n", 30) +
				"if x > 0 {\n\t" + strings.ReplaceAll(tc.block, "\n", "\n\t") + "\n}\n}\n"
			writeFile(t, filepath.Join(root, "a.go"), src)
			n := strings.Count(src, "\n")
			checkResolvedFiles(t, root, fmt.Sprintf("- `a.go:%d`\n", tc.cited),
				fmt.Sprintf("S1\na.go  %d lines\n  %d-%d  func  Long  3-%d\n  %d-%d  block  %d-%d  %s\n", n, tc.cited, tc.cited, n, tc.cited, tc.cited, tc.start, tc.end, tc.first),
				[]anchorDoc{{Start: tc.cited, End: tc.cited, Kind: "func", Name: "Long", SymbolStart: 3, SymbolEnd: n},
					{Start: tc.cited, End: tc.cited, Note: "block", Name: tc.first, SymbolStart: tc.start, SymbolEnd: tc.end}})
		})
	}
}

func TestResolveFilesGoBlockMethodThreshold(t *testing.T) {
	root := t.TempDir()
	writeFile(t, filepath.Join(root, "a.go"), "package a\ntype T int\nfunc (t T) Long() {\nif true {\n"+
		strings.Repeat("_ = t\n", 26)+"}\n}\n")
	checkResolvedFiles(t, root, "- `a.go:5-13`\n", "S1\na.go  32 lines\n  5-13  method  (T) Long  3-32\n  5-13  block  4-31  if true {\n",
		[]anchorDoc{{Start: 5, End: 13, Kind: "method", Name: "(T) Long", SymbolStart: 3, SymbolEnd: 32},
			{Start: 5, End: 13, Note: "block", Name: "if true {", SymbolStart: 4, SymbolEnd: 31}})
}

// TestResolveFilesGoBlockRatioGuard covers Implement step 4 at exactly 3x.
// ork:passes-on-base
func TestResolveFilesGoBlockRatioGuard(t *testing.T) {
	root := t.TempDir()
	writeFile(t, filepath.Join(root, "a.go"), "package a\ntype T int\nfunc (t T) Long() {\nif true {\n"+
		strings.Repeat("_ = t\n", 26)+"}\n}\n")
	checkResolvedFiles(t, root, "- `a.go:5-14`\n", "S1\na.go  32 lines\n  5-14  method  (T) Long  3-32\n",
		[]anchorDoc{{Start: 5, End: 14, Kind: "method", Name: "(T) Long", SymbolStart: 3, SymbolEnd: 32}})
}
