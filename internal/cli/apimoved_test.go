// SPDX-License-Identifier: GPL-3.0-or-later

package cli

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// apiMovedCut writes sample.go without Draw and its blank line, the cut that
// the move tests paste into draw.go.
func apiMovedCut(t *testing.T, wt string) {
	t.Helper()
	writeAPIMovedFile(t, filepath.Join(wt, "sample.go"), "package sample\n\nfunc Keep() {}\n\nfunc TestDraw(t *testing.T) {}\n")
}

func writeAPIMovedFile(t *testing.T, path, body string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestAPIMovedVerbatimMove(t *testing.T) {
	app, wt := apiChangedWorktree(t)
	apiMovedCut(t, wt)
	writeAPIMovedFile(t, filepath.Join(wt, "draw.go"), "func Draw() {}\n\n")
	code, stdout, stderr := run(t, app, "api", "moved")
	if code != 0 || stderr != "" {
		t.Fatalf("exit %d, stderr %q\n%s", code, stderr, stdout)
	}
	sha := apiChangedMergeBase(t, wt)
	want := "base main\nmerge-base " + sha + "\n" +
		"counts: removed 2, added 2, matched 2, unmatched removed 0, unmatched added 0\n" +
		"order kept\n"
	if stdout != want {
		t.Fatalf("stdout %q, want %q", stdout, want)
	}
}

func TestAPIMovedChangedLine(t *testing.T) {
	app, wt := apiChangedWorktree(t)
	apiMovedCut(t, wt)
	writeAPIMovedFile(t, filepath.Join(wt, "draw.go"), "func Draw() { x := 1 }\n\n")
	// Committed, draw.go is a tracked addition: its added lines come from the
	// diff patch, not from the untracked file list.
	apiGit(t, wt, "add", "draw.go")
	apiGit(t, wt, "commit", "-m", "draw")
	code, stdout, stderr := run(t, app, "api", "moved")
	if code != 0 || stderr != "" {
		t.Fatalf("exit %d, stderr %q\n%s", code, stderr, stdout)
	}
	for _, want := range []string{
		"counts: removed 2, added 2, matched 1, unmatched removed 1, unmatched added 1\n",
		"unmatched removed:\nsample.go:5  func Draw() {}\n",
		"unmatched added:\ndraw.go:1  func Draw() { x := 1 }\n",
	} {
		if !strings.Contains(stdout, want) {
			t.Fatalf("stdout lacks %q:\n%s", want, stdout)
		}
	}
}

func TestAPIMovedSplitFileHeader(t *testing.T) {
	app, wt := apiChangedWorktree(t)
	apiMovedCut(t, wt)
	writeAPIMovedFile(t, filepath.Join(wt, "draw.go"), "package sample\nimport \"testing\"\n\nfunc Draw() {}\n")
	code, stdout, stderr := run(t, app, "api", "moved")
	if code != 0 || stderr != "" {
		t.Fatalf("exit %d, stderr %q\n%s", code, stderr, stdout)
	}
	for _, want := range []string{
		"counts: removed 2, added 4, matched 2, unmatched removed 0, unmatched added 2\n",
		"unmatched added:\ndraw.go:1  package sample\ndraw.go:2  import \"testing\"\n",
	} {
		if !strings.Contains(stdout, want) {
			t.Fatalf("stdout lacks %q:\n%s", want, stdout)
		}
	}
}

func TestAPIMovedOrder(t *testing.T) {
	app, wt := apiChangedWorktree(t)
	// Keep and Draw leave sample.go in that order; draw.go takes them back as
	// Draw, then Keep, with their blank lines.
	writeAPIMovedFile(t, filepath.Join(wt, "sample.go"), "package sample\n\nfunc TestDraw(t *testing.T) {}\n")
	writeAPIMovedFile(t, filepath.Join(wt, "draw.go"), "func Draw() {}\n\nfunc Keep() {}\n\n")
	code, stdout, stderr := run(t, app, "api", "moved")
	if code != 0 || stderr != "" {
		t.Fatalf("exit %d, stderr %q\n%s", code, stderr, stdout)
	}
	if !strings.Contains(stdout, "counts: removed 4, added 4, matched 4, unmatched removed 0, unmatched added 0\n") {
		t.Fatalf("stdout lacks the matched counts:\n%s", stdout)
	}
	if !strings.Contains(stdout, "draw.go: order differs") || strings.Contains(stdout, "order kept") {
		t.Fatalf("stdout does not say the order differs in draw.go:\n%s", stdout)
	}
}

// TestAPIMovedSplitRepeatedLines: a verbatim split of two functions into two
// files keeps their order, though the `}` lines repeat.
func TestAPIMovedSplitRepeatedLines(t *testing.T) {
	patch := "diff --git a/two.go b/two.go\n" +
		"deleted file mode 100644\n" +
		"--- a/two.go\n" +
		"+++ /dev/null\n" +
		"@@ -1,7 +0,0 @@\n" +
		"-func A() {\n" +
		"-\tx := 1\n" +
		"-}\n" +
		"-\n" +
		"-func B() {\n" +
		"-\ty := 2\n" +
		"-}\n"
	files := []movedFile{
		{Path: "b.go", Content: "func B() {\n\ty := 2\n}\n"},
		{Path: "a.go", Content: "func A() {\n\tx := 1\n}\n"},
	}
	doc, text := movedReport("main", "sha", patch, files)
	if !strings.Contains(text, "order kept\n") || strings.Contains(text, "order differs") {
		t.Fatalf("stdout does not keep the order:\n%s", text)
	}
	if doc.Matched != 6 || doc.UnmatchedRemovedCount != 1 || !doc.OrderKept {
		t.Fatalf("matched %d, unmatched removed %d, order kept %t, want 6, 1, true", doc.Matched, doc.UnmatchedRemovedCount, doc.OrderKept)
	}
}

// TestAPIMovedSplitMiddleFunction: a verbatim split of three functions that moves
// the middle one out keeps the order of the two that stay together.
func TestAPIMovedSplitMiddleFunction(t *testing.T) {
	patch := "diff --git a/three.go b/three.go\n" +
		"deleted file mode 100644\n" +
		"--- a/three.go\n" +
		"+++ /dev/null\n" +
		"@@ -1,11 +0,0 @@\n" +
		"-func A() {\n" +
		"-\tx := 1\n" +
		"-}\n" +
		"-\n" +
		"-func B() {\n" +
		"-\ty := 2\n" +
		"-}\n" +
		"-\n" +
		"-func C() {\n" +
		"-\tz := 3\n" +
		"-}\n"
	files := []movedFile{
		{Path: "b.go", Content: "func B() {\n\ty := 2\n}\n"},
		{Path: "ac.go", Content: "func A() {\n\tx := 1\n}\n\nfunc C() {\n\tz := 3\n}\n"},
	}
	doc, text := movedReport("main", "sha", patch, files)
	if !strings.Contains(text, "order kept\n") || strings.Contains(text, "order differs") {
		t.Fatalf("stdout does not keep the order:\n%s", text)
	}
	if doc.Matched != 10 || doc.UnmatchedRemovedCount != 1 || !doc.OrderKept {
		t.Fatalf("matched %d, unmatched removed %d, order kept %t, want 10, 1, true", doc.Matched, doc.UnmatchedRemovedCount, doc.OrderKept)
	}
}

// movedDeletedPatch is the patch of a file body removed as a whole.
func movedDeletedPatch(path, body string) string {
	lines := strings.Split(strings.TrimSuffix(body, "\n"), "\n")
	var b strings.Builder
	fmt.Fprintf(&b, "diff --git a/%s b/%s\ndeleted file mode 100644\n--- a/%s\n+++ /dev/null\n@@ -1,%d +0,0 @@\n", path, path, path, len(lines))
	for _, l := range lines {
		b.WriteString("-" + l + "\n")
	}
	return b.String()
}

// TestAPIMovedSplitRepeatedFunctions: two functions of the same shape, split into
// two files with the later function in the file listed first, keep their order.
func TestAPIMovedSplitRepeatedFunctions(t *testing.T) {
	f := "func F() error {\n\tif err := doF(); err != nil {\n\t\treturn err\n\t}\n\treturn nil\n}\n"
	g := strings.ReplaceAll(f, "F", "G")
	files := []movedFile{{Path: "n1.go", Content: g}, {Path: "n2.go", Content: f}}
	doc, text := movedReport("main", "sha", movedDeletedPatch("old.go", f+"\n"+g), files)
	if !strings.Contains(text, "order kept\n") || strings.Contains(text, "order differs") {
		t.Fatalf("stdout does not keep the order:\n%s", text)
	}
	if doc.Matched != 12 || doc.UnmatchedRemovedCount != 1 || !doc.OrderKept {
		t.Fatalf("matched %d, unmatched removed %d, order kept %t, want 12, 1, true", doc.Matched, doc.UnmatchedRemovedCount, doc.OrderKept)
	}
}

// TestAPIMovedSplitLargeRepeatedBlocks: four functions whose bodies repeat the same
// blocks, split alternately into two files with the second file listed first, keep
// their order.
func TestAPIMovedSplitLargeRepeatedBlocks(t *testing.T) {
	fn := func(name string) string {
		return "func " + name + "() error {\n" +
			"\tif err := do" + name + "(); err != nil {\n\t\treturn err\n\t}\n" +
			"\tif err := next(); err != nil {\n\t\treturn err\n\t}\n" +
			"\treturn nil\n}\n"
	}
	old := fn("A") + "\n" + fn("B") + "\n" + fn("C") + "\n" + fn("D")
	files := []movedFile{
		{Path: "y.go", Content: fn("B") + "\n" + fn("D")},
		{Path: "x.go", Content: fn("A") + "\n" + fn("C")},
	}
	doc, text := movedReport("main", "sha", movedDeletedPatch("old.go", old), files)
	if !strings.Contains(text, "order kept\n") || strings.Contains(text, "order differs") {
		t.Fatalf("stdout does not keep the order:\n%s", text)
	}
	if doc.Matched != 38 || doc.UnmatchedRemovedCount != 1 || !doc.OrderKept {
		t.Fatalf("matched %d, unmatched removed %d, order kept %t, want 38, 1, true", doc.Matched, doc.UnmatchedRemovedCount, doc.OrderKept)
	}
}

// TestAPIMovedSplitHeaderCopies: three functions that share a header line, split
// so the middle one is in the second file. The header of the first file's last
// function could pair with the middle one's copy, which would put the second
// file's lines out of order; the order check counts only lines with one source,
// so it reports the split as kept.
func TestAPIMovedSplitHeaderCopies(t *testing.T) {
	fn := func(n string) string {
		return "func f() int {\n\treturn " + n + "\n}\n"
	}
	old := fn("1") + "\n" + fn("2") + "\n" + fn("3")
	files := []movedFile{
		{Path: "n1.go", Content: fn("1") + "\n" + fn("3")},
		{Path: "n2.go", Content: fn("2")},
	}
	doc, text := movedReport("main", "sha", movedDeletedPatch("old.go", old), files)
	if !strings.Contains(text, "order kept\n") || strings.Contains(text, "order differs") {
		t.Fatalf("stdout does not keep the order:\n%s", text)
	}
	if !doc.OrderKept {
		t.Fatalf("order kept is false:\n%s", text)
	}
}

// TestAPIMovedSplitWithHeaders: a verbatim move into files that have their own
// package line or imports keeps its order, though a blank line or `)` of a new
// header has the same text as a line of the moved code.
func TestAPIMovedSplitWithHeaders(t *testing.T) {
	q := "func Q() {\n\ta := 1\n\n\tuse(a)\n}\n"
	f := "func F() {\n\tx := 1\n}\n"
	v := "var v = build(\n\ta,\n)\n"
	g := "func G() {}\n"
	for _, tc := range []struct {
		name, old string
		files     []movedFile
		matched   int
	}{
		{"blank line in the body", q, []movedFile{{Path: "n1.go", Content: "package p\n\n" + q}}, 5},
		{"trailing blank line", f + "\n", []movedFile{{Path: "n1.go", Content: "package p\n\n" + f}}, 4},
		{"import block", v + "\n" + g, []movedFile{
			{Path: "n1.go", Content: "package p\n\nimport (\n\t\"fmt\"\n)\n\n" + v},
			{Path: "n2.go", Content: "package p\n\n" + g},
		}, 5},
	} {
		t.Run(tc.name, func(t *testing.T) {
			doc, text := movedReport("main", "sha", movedDeletedPatch("old.go", tc.old), tc.files)
			if !strings.Contains(text, "order kept\n") || strings.Contains(text, "order differs") {
				t.Fatalf("stdout does not keep the order:\n%s", text)
			}
			if doc.Matched != tc.matched || doc.UnmatchedRemovedCount != 0 || !doc.OrderKept {
				t.Fatalf("matched %d, unmatched removed %d, order kept %t, want %d, 0, true", doc.Matched, doc.UnmatchedRemovedCount, doc.OrderKept, tc.matched)
			}
		})
	}
}

// TestAPIMovedSeparateHunkRepeatedLine: a repeated line whose copies sit in
// separate hunks, one of them before the other moved lines, does not make the
// order differ.
func TestAPIMovedSeparateHunkRepeatedLine(t *testing.T) {
	patch := "diff --git a/one.go b/one.go\n" +
		"--- a/one.go\n" +
		"+++ b/one.go\n" +
		"@@ -1 +0,0 @@\n" +
		"-}\n" +
		"@@ -10 +9,0 @@\n" +
		"-y := 2\n" +
		"@@ -20 +18,0 @@\n" +
		"-}\n"
	files := []movedFile{{Path: "new.go", Content: "y := 2\n}\n"}}
	_, text := movedReport("main", "sha", patch, files)
	if !strings.Contains(text, "order kept\n") || strings.Contains(text, "order differs") {
		t.Fatalf("stdout does not keep the order:\n%s", text)
	}
}

// TestAPIMovedOrderBeforeCut: the order result prints before the unmatched
// lists, so the line cap does not hide it.
func TestAPIMovedOrderBeforeCut(t *testing.T) {
	app, wt := apiChangedWorktree(t)
	// As in TestAPIMovedOrder, draw.go takes Keep and Draw back in swapped order.
	writeAPIMovedFile(t, filepath.Join(wt, "sample.go"), "package sample\n\nfunc TestDraw(t *testing.T) {}\n")
	writeAPIMovedFile(t, filepath.Join(wt, "draw.go"), "func Draw() {}\n\nfunc Keep() {}\n\n")
	var b strings.Builder
	for i := 0; i < 200; i++ {
		fmt.Fprintf(&b, "func F%d() {}\n", i)
	}
	writeAPIMovedFile(t, filepath.Join(wt, "big.go"), b.String())
	code, stdout, stderr := run(t, app, "api", "moved")
	if code != 0 || stderr != "" {
		t.Fatalf("exit %d, stderr %q\n%s", code, stderr, stdout)
	}
	lines := strings.Split(strings.TrimSuffix(stdout, "\n"), "\n")
	if len(lines) != 150 || !strings.HasPrefix(lines[3], "draw.go: order differs") || !strings.HasPrefix(lines[149], "cut:") {
		t.Fatalf("got %d lines, want 150 with the order row at line 4 and cut last:\n%s", len(lines), stdout)
	}
	code, stdout, stderr = run(t, app, "api", "moved", "--json")
	if code != 0 || stderr != "" {
		t.Fatalf("json exit %d, stderr %q\n%s", code, stderr, stdout)
	}
	var doc struct {
		OrderKept  bool `json:"order_kept"`
		OutOfOrder []struct {
			Path string `json:"path"`
		} `json:"out_of_order"`
	}
	mustJSON(t, stdout, &doc)
	if doc.OrderKept || len(doc.OutOfOrder) != 1 || doc.OutOfOrder[0].Path != "draw.go" {
		t.Fatalf("order_kept %t, out_of_order %+v, want false and draw.go", doc.OrderKept, doc.OutOfOrder)
	}
}

func TestAPIMovedDuplicateLines(t *testing.T) {
	app, wt := apiChangedWorktree(t)
	apiMovedCut(t, wt)
	writeAPIMovedFile(t, filepath.Join(wt, "draw.go"), "func Draw() {}\n\n\n")
	code, stdout, stderr := run(t, app, "api", "moved")
	if code != 0 || stderr != "" {
		t.Fatalf("exit %d, stderr %q\n%s", code, stderr, stdout)
	}
	if !strings.Contains(stdout, "unmatched added 1\n") {
		t.Fatalf("stdout lacks one unmatched added line:\n%s", stdout)
	}
	if n := strings.Count(stdout, "draw.go:"); n != 1 {
		t.Fatalf("stdout lists %d unmatched added lines, want 1:\n%s", n, stdout)
	}
}

func TestAPIMovedNoChanges(t *testing.T) {
	app, wt := apiChangedWorktree(t)
	sha := apiChangedMergeBase(t, wt)
	code, stdout, stderr := run(t, app, "api", "moved")
	if stderr != "" {
		t.Fatalf("stderr %q", stderr)
	}
	if code != 0 {
		t.Fatalf("exit %d\n%s", code, stdout)
	}
	want := "base main\nmerge-base " + sha + "\nno changes\n"
	if stdout != want {
		t.Fatalf("stdout %q, want %q", stdout, want)
	}
}

func TestAPIMovedJSON(t *testing.T) {
	app, wt := apiChangedWorktree(t)
	apiMovedCut(t, wt)
	writeAPIMovedFile(t, filepath.Join(wt, "draw.go"), "func Draw() { x := 1 }\n\n")
	code, stdout, stderr := run(t, app, "api", "moved", "--json")
	if code != 0 || stderr != "" {
		t.Fatalf("exit %d, stderr %q\n%s", code, stderr, stdout)
	}
	type movedLineJSON struct {
		Path string `json:"path"`
		Line int    `json:"line"`
		Text string `json:"text"`
	}
	var doc struct {
		Base                  string          `json:"base"`
		MergeBase             string          `json:"merge_base"`
		Removed               int             `json:"removed"`
		Added                 int             `json:"added"`
		Matched               int             `json:"matched"`
		UnmatchedRemoved      []movedLineJSON `json:"unmatched_removed"`
		UnmatchedAdded        []movedLineJSON `json:"unmatched_added"`
		UnmatchedRemovedCount int             `json:"unmatched_removed_count"`
		UnmatchedAddedCount   int             `json:"unmatched_added_count"`
		OrderKept             bool            `json:"order_kept"`
	}
	mustJSON(t, stdout, &doc)
	sha := apiChangedMergeBase(t, wt)
	if doc.Base != "main" || doc.MergeBase != sha {
		t.Fatalf("doc base %q merge %q", doc.Base, doc.MergeBase)
	}
	if doc.Removed != 2 || doc.Added != 2 || doc.Matched != 1 {
		t.Fatalf("counts removed %d added %d matched %d", doc.Removed, doc.Added, doc.Matched)
	}
	if doc.UnmatchedRemovedCount != 1 || doc.UnmatchedAddedCount != 1 {
		t.Fatalf("unmatched counts removed %d added %d, want 1 and 1", doc.UnmatchedRemovedCount, doc.UnmatchedAddedCount)
	}
	if len(doc.UnmatchedRemoved) != 1 || doc.UnmatchedRemoved[0] != (movedLineJSON{"sample.go", 5, "func Draw() {}"}) {
		t.Fatalf("unmatched removed %+v", doc.UnmatchedRemoved)
	}
	if len(doc.UnmatchedAdded) != 1 || doc.UnmatchedAdded[0] != (movedLineJSON{"draw.go", 1, "func Draw() { x := 1 }"}) {
		t.Fatalf("unmatched added %+v", doc.UnmatchedAdded)
	}
	if !doc.OrderKept {
		t.Fatalf("order_kept is false")
	}
}

func TestAPIMovedLineCap(t *testing.T) {
	app, wt := apiChangedWorktree(t)
	var b strings.Builder
	b.WriteString("package big\n")
	for i := 0; i < 200; i++ {
		fmt.Fprintf(&b, "func F%d() {}\n", i)
	}
	writeAPIMovedFile(t, filepath.Join(wt, "big.go"), b.String())
	code, stdout, stderr := run(t, app, "api", "moved")
	if code != 0 || stderr != "" {
		t.Fatalf("exit %d, stderr %q\n%s", code, stderr, stdout)
	}
	lines := strings.Split(strings.TrimSuffix(stdout, "\n"), "\n")
	if len(lines) != 150 {
		t.Fatalf("got %d lines, want 150", len(lines))
	}
	var omitted int
	if _, err := fmt.Sscanf(lines[149], "cut: %d lines omitted", &omitted); err != nil || omitted <= 0 {
		t.Fatalf("last line %q", lines[149])
	}
	// Past the cap the --json lists are short, but the counts are not: big.go
	// adds 201 lines.
	code, stdout, stderr = run(t, app, "api", "moved", "--json")
	if code != 0 || stderr != "" {
		t.Fatalf("json exit %d, stderr %q\n%s", code, stderr, stdout)
	}
	var doc struct {
		UnmatchedAddedCount int `json:"unmatched_added_count"`
	}
	mustJSON(t, stdout, &doc)
	if doc.UnmatchedAddedCount != 201 {
		t.Fatalf("unmatched_added_count %d, want 201", doc.UnmatchedAddedCount)
	}
}

// TestAPIMovedOutsideSymlink keeps a symlink out of the worktree unread, as
// TestAPIChangedOutsideSymlink does for ork api changed.
func TestAPIMovedOutsideSymlink(t *testing.T) {
	app, wt := apiChangedWorktree(t)
	outside := filepath.Join(t.TempDir(), "outside.go")
	writeAPIMovedFile(t, outside, "package outside\n\nfunc Secret() {}\n// OUTSIDE-SECRET\n")
	if err := os.Symlink(outside, filepath.Join(wt, "leak.go")); err != nil {
		t.Fatal(err)
	}
	code, stdout, stderr := run(t, app, "api", "moved")
	if code != 0 || stderr != "" {
		t.Fatalf("exit %d, stderr %q\n%s", code, stderr, stdout)
	}
	if !strings.Contains(stdout, "not read: leak.go\n") {
		t.Fatalf("stdout lacks the skipped link:\n%s", stdout)
	}
	if strings.Contains(stdout, "OUTSIDE-SECRET") {
		t.Fatalf("stdout contains the outside file:\n%s", stdout)
	}
}

// TestAPIMovedBinaryChange lists a tracked binary file as not read. Its diff has
// no hunk, so it must not read as no changes.
func TestAPIMovedBinaryChange(t *testing.T) {
	app, wt := apiChangedWorktree(t)
	writeAPIMovedFile(t, filepath.Join(wt, "data.bin"), "BIN\x00\x01")
	apiGit(t, wt, "add", "data.bin")
	apiGit(t, wt, "commit", "-m", "data")
	code, stdout, stderr := run(t, app, "api", "moved")
	if code != 0 || stderr != "" {
		t.Fatalf("exit %d, stderr %q\n%s", code, stderr, stdout)
	}
	if strings.Contains(stdout, "no changes") || !strings.Contains(stdout, "not read: data.bin\n") {
		t.Fatalf("stdout does not list the binary file as not read:\n%s", stdout)
	}
}

// TestAPIMovedBinaryUntracked does not print the bytes of an untracked binary
// file. It lists the file as not read.
func TestAPIMovedBinaryUntracked(t *testing.T) {
	app, wt := apiChangedWorktree(t)
	writeAPIMovedFile(t, filepath.Join(wt, "raw.bin"), "RAW\x00\x1b[31mRED-BYTES\n")
	code, stdout, stderr := run(t, app, "api", "moved")
	if code != 0 || stderr != "" {
		t.Fatalf("exit %d, stderr %q\n%s", code, stderr, stdout)
	}
	if !strings.Contains(stdout, "not read: raw.bin\n") {
		t.Fatalf("stdout lacks the binary file as not read:\n%s", stdout)
	}
	if strings.Contains(stdout, "RED-BYTES") || strings.Contains(stdout, "\x00") {
		t.Fatalf("stdout prints the bytes of the binary file:\n%q", stdout)
	}
}

func TestAPIMovedUsageExtra(t *testing.T) {
	app := apiFixture(t)
	code, stdout, stderr := run(t, app, "api", "moved", "extra")
	if code != ExitUsage {
		t.Fatalf("exit %d, want 2", code)
	}
	if stdout != "" {
		t.Fatalf("stdout %q", stdout)
	}
	if !strings.Contains(stderr, "ork: api moved takes no arguments") {
		t.Fatalf("stderr %q", stderr)
	}
	code, stdout, _ = run(t, app, "api", "moved", "extra", "--json")
	if code != ExitUsage {
		t.Fatalf("json exit %d, want 2", code)
	}
	var e struct {
		Error struct {
			Code    string `json:"code"`
			Message string `json:"message"`
		} `json:"error"`
	}
	mustJSON(t, stdout, &e)
	if e.Error.Code != codeUsage || e.Error.Message != "api moved takes no arguments" {
		t.Fatalf("error %+v", e.Error)
	}
}
