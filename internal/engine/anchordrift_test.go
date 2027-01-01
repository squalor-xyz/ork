// SPDX-License-Identifier: GPL-3.0-or-later

package engine

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/squalor-xyz/ork/internal/clitest"
	"github.com/squalor-xyz/ork/internal/codemap"
	"github.com/squalor-xyz/ork/internal/runrec"
)

const driftDiff = "@@ -37 +37 @@ x\n@@ -42,0 +43 @@\n@@ -381,0 +383,5 @@\n@@ -402,0 +409,5 @@\n@@ -430,0 +442,15 @@\n@@ -722 +748 @@\n"
const driftLine = "- `internal/x.go:579-582` is now `internal/x.go:605-608` (moved down 26 lines since the Files section was written)."

func TestParseZeroContextHunks(t *testing.T) {
	diff := "diff --git a/x b/x\n--- a/x\n+++ b/x\n@@ -37 +37 @@ x\n-text\n+text\n@@ -42,0 +43 @@\n@@ -381,0 +383,5 @@\n@@ -722 +748 @@\n@@ -815,2 +842,22 @@\n"
	want := []diffHunk{{37, 1, 37, 1}, {42, 0, 43, 1}, {381, 0, 383, 5}, {722, 1, 748, 1}, {815, 2, 842, 22}}
	if got := parseZeroContextHunks(diff); !reflect.DeepEqual(got, want) {
		t.Fatalf("hunks = %#v; want %#v", got, want)
	}
}

func TestShiftRange(t *testing.T) {
	hunks := []diffHunk{{37, 1, 37, 1}, {42, 0, 43, 1}, {381, 0, 383, 5}, {402, 0, 409, 5}, {430, 0, 442, 15}, {722, 1, 748, 1}}
	for _, tc := range []struct {
		name             string
		start, end, a, b int
		changed          bool
	}{
		{"S780", 579, 582, 605, 608, false}, {"before", 36, 36, 36, 36, false}, {"insertion before", 43, 50, 44, 51, false},
		{"insertion inside", 40, 45, 0, 0, true}, {"replacement", 37, 37, 0, 0, true}, {"replacement inside", 720, 725, 0, 0, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a, b, c := shiftRange(hunks, tc.start, tc.end)
			if c != tc.changed || (!c && (a != tc.a || b != tc.b)) {
				t.Fatalf("range = %d-%d changed=%v; want %d-%d changed=%v", a, b, c, tc.a, tc.b, tc.changed)
			}
		})
	}
}

func TestAnchorDriftFindings(t *testing.T) {
	for _, tc := range []struct {
		name, files, diff string
		want              []string
	}{
		{"ordered", "- `a/x.go:579-582`\n- `a/x.go:722`\n- `a/x.go:10-12` (`F`)\n- `a/y.go:5`\n- `docs/new.md` (new)", driftDiff, []string{
			"- `a/x.go:579-582` is now `a/x.go:605-608` (moved down 26 lines since the Files section was written).",
			"- `a/x.go:722`: commits since the Files section was written changed lines in this range; read it again."}},
		{"up", "- `a/x.go:50-55`", "@@ -10,4 +10 @@", []string{"- `a/x.go:50-55` is now `a/x.go:47-52` (moved up 3 lines since the Files section was written)."}},
		{"single", "- `a/x.go:50`", "@@ -10,0 +11,3 @@", []string{"- `a/x.go:50` is now `a/x.go:53` (moved down 3 lines since the Files section was written)."}},
		{"list markers and every anchor", "prose `a/x.go:50`\n  * `a/x.go:50` then `a/x.go:60`\n+ `a/x.go:50`", "@@ -10,0 +11,3 @@", []string{"- `a/x.go:50` is now `a/x.go:53` (moved down 3 lines since the Files section was written).", "- `a/x.go:60` is now `a/x.go:63` (moved down 3 lines since the Files section was written).", "- `a/x.go:50` is now `a/x.go:53` (moved down 3 lines since the Files section was written)."}},
		{"two anchors, second moved", "- `a/x.go:257-261` (`Cap`), `a/x.go:360-363` (`GlobalCap`; read only)", "@@ -300,0 +301,15 @@", []string{"- `a/x.go:360-363` is now `a/x.go:375-378` (moved down 15 lines since the Files section was written)."}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := anchorDriftFindings(tc.files, map[string]string{"a/x.go": tc.diff}, nil, nil); !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("findings = %q; want %q", got, tc.want)
			}
		})
	}
}

// S1179: each anchor's note runs from its end to the next anchor on the line.
func TestAnchorDriftFindingsSplitsTheNotePerAnchor(t *testing.T) {
	var notes []string
	lookup := func(path, note string) []codemap.Target {
		notes = append(notes, note)
		return nil
	}
	anchorDriftFindings("- `a/x.go:50-55` (`F`), `a/x.go:60` (`G`)", map[string]string{"a/x.go": "@@ -10,0 +11,3 @@"}, lookup, nil)
	if want := []string{" (`F`), ", " (`G`)"}; !reflect.DeepEqual(notes, want) {
		t.Fatalf("notes = %q; want %q", notes, want)
	}
}

func TestAnchorDriftFindingsNamesTheTarget(t *testing.T) {
	const moved = "- `a/x.go:50-55` is now `a/x.go:53-58` (moved down 3 lines since the Files section was written)."
	const changed = "- `a/x.go:722`: commits since the Files section was written changed lines in this range; read it again."
	for _, tc := range []struct {
		label, anchor, symbol, diff string
		start, end                  int
		found                       bool
		want                        string
	}{
		{"grown", "50-55", "F", "@@ -10,0 +11,3 @@", 53, 60, true, moved + fmt.Sprintf(" The bullet names func `F`, now at `a/x.go:%d-%d`; the moved range does not hold all of it.", 53, 60)},
		{"contained", "50-55", "F", "@@ -10,0 +11,3 @@", 54, 57, true, moved},
		{"starts before", "50-55", "F", "@@ -10,0 +11,3 @@", 52, 57, true, moved + fmt.Sprintf(" The bullet names func `F`, now at `a/x.go:%d-%d`; the moved range does not hold all of it.", 52, 57)},
		{"changed", "722", "G", driftDiff, 748, 760, true, changed + fmt.Sprintf(" The bullet names func `G`, now at `a/x.go:%d-%d`.", 748, 760)},
		{"single", "722", "G", driftDiff, 748, 748, true, changed + fmt.Sprintf(" The bullet names func `G`, now at `a/x.go:%d`.", 748)},
		{"missing moved", "50-55", "F", "@@ -10,0 +11,3 @@", 0, 0, false, moved},
		{"missing changed", "722", "G", driftDiff, 0, 0, false, changed},
	} {
		t.Run(tc.label, func(t *testing.T) {
			note := fmt.Sprintf(" (`%s`; read only)", tc.symbol)
			lookup := func(path, gotNote string) []codemap.Target {
				if path != "a/x.go" || gotNote != note || !tc.found {
					return nil
				}
				return []codemap.Target{{Kind: "func", Name: tc.symbol, Start: tc.start, End: tc.end}}
			}
			got := anchorDriftFindings(fmt.Sprintf("- `a/x.go:%s`%s", tc.anchor, note), map[string]string{"a/x.go": tc.diff}, lookup, nil)
			if !reflect.DeepEqual(got, []string{tc.want}) {
				t.Fatalf("findings = %q; want %q", got, tc.want)
			}
		})
	}
}

// S1492: one sentence for each named target the moved range does not hold.
func TestAnchorDriftFindingsNamesEveryTarget(t *testing.T) {
	const moved = "- `a/x.go:50-55` is now `a/x.go:53-58` (moved down 3 lines since the Files section was written)."
	const namesF = " The bullet names func `F`, now at `a/x.go:53-60`; the moved range does not hold all of it."
	const namesG = " The bullet names func `G`, now at `a/x.go:70-72`; the moved range does not hold all of it."
	for _, tc := range []struct {
		label      string
		start, end int // G's range
		want       string
	}{
		{"both outside", 70, 72, moved + namesF + namesG},
		{"second held", 54, 57, moved + namesF},
	} {
		t.Run(tc.label, func(t *testing.T) {
			lookup := func(path, note string) []codemap.Target {
				return []codemap.Target{{Kind: "func", Name: "F", Start: 53, End: 60}, {Kind: "func", Name: "G", Start: tc.start, End: tc.end}}
			}
			got := anchorDriftFindings("- `a/x.go:50-55` (`F`, `G`)", map[string]string{"a/x.go": "@@ -10,0 +11,3 @@"}, lookup, nil)
			if !reflect.DeepEqual(got, []string{tc.want}) {
				t.Fatalf("findings = %q; want %q", got, tc.want)
			}
		})
	}
}

// S1473: a moved line whose bullet names no symbol lists the symbols the
// checkout now has at the written range.
func TestAnchorDriftFindingsAnnotatesAnUnnamedBullet(t *testing.T) {
	const moved = "- `a/x.go:50-55` is now `a/x.go:53-58` (moved down 3 lines since the Files section was written)."
	const changed = "- `a/x.go:722`: commits since the Files section was written changed lines in this range; read it again."
	for _, tc := range []struct {
		label  string
		anchor string
		diff   string
		named  []codemap.Target
		ranged []codemap.Target
		want   string
	}{
		{"one symbol", "50-55", "@@ -10,0 +11,3 @@", nil, []codemap.Target{{Kind: "var", Name: "a", Start: 50, End: 50}}, moved + " At the written range the checkout now has var `a` at `a/x.go:50`."},
		{"five symbols capped at three", "50-55", "@@ -10,0 +11,3 @@", nil, []codemap.Target{{Kind: "var", Name: "a", Start: 50, End: 50}, {Kind: "func", Name: "F", Start: 52, End: 52}, {Kind: "func", Name: "G", Start: 53, End: 55}, {Kind: "func", Name: "H", Start: 56, End: 56}, {Kind: "func", Name: "I", Start: 57, End: 57}}, moved + " At the written range the checkout now has var `a` at `a/x.go:50`, func `F` at `a/x.go:52`, func `G` at `a/x.go:53-55`, and 2 more."},
		{"no symbol", "50-55", "@@ -10,0 +11,3 @@", nil, nil, moved},
		{"named held", "50-55", "@@ -10,0 +11,3 @@", []codemap.Target{{Kind: "func", Name: "F", Start: 54, End: 57}}, []codemap.Target{{Kind: "var", Name: "a", Start: 50, End: 50}}, moved},
		{"named not held", "50-55", "@@ -10,0 +11,3 @@", []codemap.Target{{Kind: "func", Name: "F", Start: 53, End: 60}}, []codemap.Target{{Kind: "var", Name: "a", Start: 50, End: 50}}, moved + " The bullet names func `F`, now at `a/x.go:53-60`; the moved range does not hold all of it."},
		{"changed", "722", driftDiff, nil, []codemap.Target{{Kind: "var", Name: "a", Start: 722, End: 722}}, changed},
	} {
		t.Run(tc.label, func(t *testing.T) {
			var rangeCalls [][3]int
			named := func(path, note string) []codemap.Target { return tc.named }
			ranged := func(path string, start, end int) []codemap.Target {
				rangeCalls = append(rangeCalls, [3]int{start, end, len(rangeCalls)})
				return tc.ranged
			}
			got := anchorDriftFindings(fmt.Sprintf("- `a/x.go:%s` (prose)", tc.anchor), map[string]string{"a/x.go": tc.diff}, named, ranged)
			if !reflect.DeepEqual(got, []string{tc.want}) {
				t.Fatalf("findings = %q; want %q", got, tc.want)
			}
			if tc.label == "one symbol" || tc.label == "five symbols capped at three" || tc.label == "no symbol" {
				if !reflect.DeepEqual(rangeCalls, [][3]int{{50, 55, 0}}) {
					t.Fatalf("range calls = %v; want written range 50-55", rangeCalls)
				}
			} else if len(rangeCalls) != 0 {
				t.Fatalf("range calls = %v; want none", rangeCalls)
			}
		})
	}
}

// S1157: a note that names a list item gives the item's current range when the
// moved range does not hold all of it.
func TestAnchorDriftFindingsRefindsTheNamedItem(t *testing.T) {
	const moved = "- `docs/spec.md:50-55` is now `docs/spec.md:53-58` (moved down 3 lines since the Files section was written)."
	root := t.TempDir()
	// Line 70 starts the S814 item (70-72), outside the moved range 53-58.
	body := strings.Repeat("filler\n", 68) + "\n- S814 opens the item\n  continues here.\n  and ends here.\n"
	if err := os.MkdirAll(filepath.Join(root, "docs"), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "docs/spec.md"), []byte(body), 0644); err != nil {
		t.Fatal(err)
	}
	lookup := func(path, note string) []codemap.Target { return codemap.NamedTargets(root, path, note) }
	got := anchorDriftFindings("- `docs/spec.md:50-55` (the S814 item)", map[string]string{"docs/spec.md": "@@ -10,0 +11,3 @@"}, lookup, nil)
	want := moved + " The bullet names item `- S814 opens the item`, now at `docs/spec.md:70-72`; the moved range does not hold all of it."
	if !reflect.DeepEqual(got, []string{want}) {
		t.Fatalf("findings = %q; want %q", got, want)
	}
}

// S1492: every symbol the bullet names is resolved in the checkout.
func TestFileAnchorDriftNamesTheTarget(t *testing.T) {
	for _, tc := range []struct{ name, source, bullet, want string }{
		{"TestFileAnchorDriftNamesTheTarget", "package x\n\nfunc F() {}\n", "- `internal/x.go:50-55` (`F`)",
			"- `internal/x.go:50-55` is now `internal/x.go:53-58` (moved down 3 lines since the Files section was written). The bullet names func `F`, now at `internal/x.go:3`; the moved range does not hold all of it."},
		{"TestFileAnchorDriftNamesEveryTarget", "package x\n\nfunc F() {}\n\nfunc G() {}\n", "- `internal/x.go:50-55` (`F`, `G`)",
			"- `internal/x.go:50-55` is now `internal/x.go:53-58` (moved down 3 lines since the Files section was written). The bullet names func `F`, now at `internal/x.go:3`; the moved range does not hold all of it. The bullet names func `G`, now at `internal/x.go:5`; the moved range does not hold all of it."},
		{"TestFileAnchorDriftNamesTheSymbolsAtTheWrittenRange", "package x\n" + strings.Repeat("\n", 48) + "var a = 1\n\nfunc F() {}\n", "- `internal/x.go:50-55` (the constants and functions)",
			"- `internal/x.go:50-55` is now `internal/x.go:53-58` (moved down 3 lines since the Files section was written). At the written range the checkout now has var `a` at `internal/x.go:50`, func `F` at `internal/x.go:52`."},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var root string
			h := newHarness(t, func(o *harnessOpts) {
				o.routesFor = func(P, W string) []clitest.Route {
					root = W
					routes := driftRoutes(t, W, item, "base1", "@@ -10,0 +11,3 @@", 0)
					if err := os.WriteFile(filepath.Join(W, "internal/x.go"), []byte(tc.source), 0644); err != nil {
						t.Fatal(err)
					}
					return routes
				}
			})
			got := fileAnchorDrift(context.Background(), h.deps, root, root, item, tc.bullet)
			if !reflect.DeepEqual(got, []string{tc.want}) {
				t.Fatalf("findings = %q; want %q", got, tc.want)
			}
		})
	}
}

// S1179: every path anchored on a Files line gets its diff read.
func TestFileAnchorDriftReadsEveryAnchorPath(t *testing.T) {
	var root string
	h := newHarness(t, func(o *harnessOpts) {
		o.routesFor = func(P, W string) []clitest.Route {
			root = W
			routes := driftRoutes(t, W, item, "base1", "", 0)
			if err := os.WriteFile(filepath.Join(W, "internal/y.go"), []byte("package x\n"), 0644); err != nil {
				t.Fatal(err)
			}
			return append(routes, clitest.Route{Tool: "git", Args: []string{"-C", W, "diff", "-U0", "base1", "HEAD", "--", "internal/y.go"}, Stdout: "@@ -10,0 +11,3 @@"})
		}
	})
	got := fileAnchorDrift(context.Background(), h.deps, root, root, item, "- `internal/x.go:50` (`F`), `internal/y.go:50`")
	want := "- `internal/y.go:50` is now `internal/y.go:53` (moved down 3 lines since the Files section was written)."
	if !reflect.DeepEqual(got, []string{want}) {
		t.Fatalf("findings = %q; want %q", got, want)
	}
}

// reflogRoute answers the HEAD reflog call of the checkout at root.
func reflogRoute(root, stdout string, exit int) clitest.Route {
	return clitest.Route{Tool: "git", Args: []string{"-C", root, "log", "-g", "--date=unix", "--format=%H%x09%gd", "HEAD"}, Stdout: stdout, Exit: exit}
}

// ancestorRoute answers whether the HEAD of the checkout at root contains hash:
// exit 0 for yes, 1 for no.
func ancestorRoute(root, hash string, exit int) clitest.Route {
	return clitest.Route{Tool: "git", Args: []string{"-C", root, "merge-base", "--is-ancestor", hash, "HEAD"}, Exit: exit}
}

// reflogLine is one reflog entry, offset seconds from the Files write that
// driftRoutes logs.
func reflogLine(hash string, offset int) string {
	wrote := time.Date(2026, 11, 26, 2, 0, 0, 0, time.UTC).Unix()
	return fmt.Sprintf("%s\tHEAD@{%d}\n", hash, wrote+int64(offset))
}

// S1070: the diff's base is what HEAD held at the Files write, not the newest
// commit dated before it. A commit the diff root's HEAD does not contain is not
// a base, and neither is an older entry in its place.
func TestFileAnchorDriftBaseIsTheHeadHeldAtTheWrite(t *testing.T) {
	for _, tc := range []struct {
		name, reflog          string
		exit, ancestor, moved int
	}{
		{"held before the write", reflogLine("base3", 60) + reflogLine("base2", -60) + reflogLine("base0", -3600), 0, 0, 10},
		{"same second as the write", reflogLine("base3", 60) + reflogLine("base2", 0) + reflogLine("base0", -3600), 0, 0, 10},
		{"reflog does not reach back", reflogLine("base2", 60) + reflogLine("base2", 1), 0, 0, 5},
		{"reflog fails", reflogLine("base2", -60), 128, 0, 5},
		{"held commit not in HEAD", reflogLine("base2", -60) + reflogLine("base0", -3600), 0, 1, 5},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var root string
			h := newHarness(t, func(o *harnessOpts) {
				o.routesFor = func(P, W string) []clitest.Route {
					root = W
					return append(driftRoutes(t, W, item, "base1", "@@ -10,0 +11,5 @@", 0),
						reflogRoute(W, tc.reflog, tc.exit),
						ancestorRoute(W, "base2", tc.ancestor),
						ancestorRoute(W, "base0", 0),
						clitest.Route{Tool: "git", Args: []string{"-C", W, "diff", "-U0", "base2", "HEAD", "--", "internal/x.go"}, Stdout: "@@ -10,0 +11,10 @@"})
				}
			})
			got := fileAnchorDrift(context.Background(), h.deps, root, root, item, "- `internal/x.go:50`")
			want := fmt.Sprintf("- `internal/x.go:50` is now `internal/x.go:%d` (moved down %d lines since the Files section was written).", 50+tc.moved, tc.moved)
			if !reflect.DeepEqual(got, []string{want}) {
				t.Fatalf("findings = %q; want %q", got, want)
			}
		})
	}
}

// S1070: a worktree's own HEAD reflog starts when the worktree is made, so the
// brief reads the main checkout's and diffs in the worktree.
func TestImplementerBriefAnchorBaseComesFromTheMainCheckout(t *testing.T) {
	h := newHarness(t, func(o *harnessOpts) {
		o.routesFor = func(P, W string) []clitest.Route {
			return append(driftRoutes(t, W, item, "base1", driftDiff, 0),
				reflogRoute(P, reflogLine("base2", -60), 0),
				ancestorRoute(W, "base2", 0),
				clitest.Route{Tool: "git", Args: []string{"-C", W, "diff", "-U0", "base2", "HEAD", "--", "internal/x.go"}, Stdout: "@@ -10,0 +11,3 @@"},
				clitest.Route{Tool: "git", Args: []string{"-C", W, "rev-parse", "--show-toplevel"}, Stdout: W},
				clitest.Route{Tool: "git", Args: []string{"-C", W, "rev-parse", "--git-common-dir"}, Stdout: filepath.Join(P, ".git")},
				clitest.Route{Tool: "git", Args: []string{"-C", W, "symbolic-ref", "--short", "HEAD"}, Stdout: item},
				clitest.Route{Tool: "git", Args: []string{"-C", W, "status", "--porcelain=v1", "-z", "--untracked-files=all"}},
				clitest.Route{Tool: "slicer", Args: []string{"show", item, "--json", "--lean", "--root", W}, Stdout: sectionsSliceJSON(t, item, [2]string{"Files", "- `internal/x.go:579-582`"})})
		}
	})
	requireState(t, h.start(), runrec.StateAwaitingApproval)
	var brief string
	for _, req := range h.runner.requests() {
		if req.Role == RoleImplementer {
			brief = req.Brief
			break
		}
	}
	body, has := section(brief, "## Files anchors moved")
	const want = "- `internal/x.go:579-582` is now `internal/x.go:582-585` (moved down 3 lines since the Files section was written)."
	if !has || !strings.Contains(body, want) {
		t.Fatalf("implementer drift section = %q; want %q", body, want)
	}
}

func driftRoutes(t *testing.T, root, id, base, diff string, diffExit int) []clitest.Route {
	t.Helper()
	if err := os.MkdirAll(filepath.Join(root, "internal"), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "internal/x.go"), []byte("package x\n"), 0644); err != nil {
		t.Fatal(err)
	}
	return []clitest.Route{
		{Tool: "slicer", Args: []string{"log", "--item", id, "--action", "edit", "--action", "promote", "--limit", "200", "--json", "--lean", "--root", root}, Stdout: `[{"when":"2026-11-26T02:00:00Z","action":"edit","note":"Files"}]`},
		{Tool: "git", Args: []string{"-C", root, "rev-list", "-1", "--before=2026-11-26T02:00:00Z", "HEAD"}, Stdout: base},
		{Tool: "git", Args: []string{"-C", root, "diff", "-U0", "base1", "HEAD", "--", "internal/x.go"}, Stdout: diff, Exit: diffExit},
	}
}

func TestSpecCheckBriefListsMovedFilesAnchors(t *testing.T) {
	for _, tc := range []struct {
		name, base, diff string
		exit             int
		want             bool
	}{
		{"moved", "base1\n", driftDiff, 0, true}, {"no base", "", driftDiff, 0, false}, {"failed diff", "base1", driftDiff, 1, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := newHarness(t, func(o *harnessOpts) {
				o.routesFor = func(P, W string) []clitest.Route {
					routes := driftRoutes(t, P, "S10", tc.base, tc.diff, tc.exit)
					return append(routes,
						clitest.Route{Tool: "git", Args: []string{"-C", P, "rev-parse", "HEAD"}, Stdout: "abc"},
						clitest.Route{Tool: "git", Args: []string{"-C", P, "rev-parse", "--show-prefix"}},
						clitest.Route{Tool: "git", Args: []string{"-C", P, "status", "--porcelain"}, Prefix: true},
						clitest.Route{Tool: "slicer", Args: []string{"show", "S10"}, Prefix: true, Stdout: sectionsSliceJSON(t, "S10", [2]string{"Files", "- `internal/x.go:579-582`"})},
						clitest.Route{Tool: "slicer", Args: []string{"show", "S11"}, Prefix: true, Stdout: specSliceJSON("S11", "eleven")})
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
			body, has := section(brief, "## Files anchors moved after the spec")
			if has != tc.want {
				t.Fatalf("drift section present=%v; want %v", has, tc.want)
			}
			if tc.want && (strings.Count(brief, "\n## Files anchors moved after the spec\n") != 1 || !strings.Contains(body, "- S10: "+strings.TrimPrefix(driftLine, "- "))) {
				t.Fatalf("wrong drift section: %s", body)
			}
		})
	}
}

// S1070: the spec check runs in the main checkout, so its root is both the diff
// root and the checkout whose reflog gives the base.
func TestSpecCheckBriefAnchorBaseComesFromTheReflog(t *testing.T) {
	h := newHarness(t, func(o *harnessOpts) {
		o.routesFor = func(P, W string) []clitest.Route {
			return append(driftRoutes(t, P, "S10", "base1", driftDiff, 0),
				reflogRoute(P, reflogLine("base2", -60), 0),
				ancestorRoute(P, "base2", 0),
				clitest.Route{Tool: "git", Args: []string{"-C", P, "diff", "-U0", "base2", "HEAD", "--", "internal/x.go"}, Stdout: "@@ -10,0 +11,3 @@"},
				clitest.Route{Tool: "git", Args: []string{"-C", P, "rev-parse", "HEAD"}, Stdout: "abc"},
				clitest.Route{Tool: "git", Args: []string{"-C", P, "rev-parse", "--show-prefix"}},
				clitest.Route{Tool: "git", Args: []string{"-C", P, "status", "--porcelain"}, Prefix: true},
				clitest.Route{Tool: "slicer", Args: []string{"show", "S10"}, Prefix: true, Stdout: sectionsSliceJSON(t, "S10", [2]string{"Files", "- `internal/x.go:579-582`"})},
				clitest.Route{Tool: "slicer", Args: []string{"show", "S11"}, Prefix: true, Stdout: specSliceJSON("S11", "eleven")})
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
	body, has := section(brief, "## Files anchors moved after the spec")
	const want = "- S10: `internal/x.go:579-582` is now `internal/x.go:582-585` (moved down 3 lines since the Files section was written)."
	if !has || !strings.Contains(body, want) {
		t.Fatalf("spec-check drift section = %q; want %q", body, want)
	}
}

func TestImplementerBriefListsMovedFilesAnchors(t *testing.T) {
	h := newHarness(t, func(o *harnessOpts) {
		o.routesFor = func(P, W string) []clitest.Route {
			return append(driftRoutes(t, W, item, "base1", driftDiff, 0),
				clitest.Route{Tool: "git", Args: []string{"-C", W, "rev-parse", "--show-toplevel"}, Stdout: W},
				clitest.Route{Tool: "git", Args: []string{"-C", W, "rev-parse", "--git-common-dir"}, Stdout: filepath.Join(P, ".git")},
				clitest.Route{Tool: "git", Args: []string{"-C", W, "symbolic-ref", "--short", "HEAD"}, Stdout: item},
				clitest.Route{Tool: "git", Args: []string{"-C", W, "status", "--porcelain=v1", "-z", "--untracked-files=all"}},
				clitest.Route{Tool: "slicer", Args: []string{"show", item, "--json", "--lean", "--root", W}, Stdout: sectionsSliceJSON(t, item, [2]string{"Files", "- `internal/x.go:579-582`"})})
		}
	})
	requireState(t, h.start(), runrec.StateAwaitingApproval)
	var brief string
	for _, req := range h.runner.requests() {
		if req.Role == RoleImplementer {
			brief = req.Brief
			break
		}
	}
	body, has := section(brief, "## Files anchors moved")
	if !has || !strings.Contains(body, driftLine) {
		t.Fatalf("implementer drift section = %q", body)
	}
}

func TestImplementerBriefListsMovedFilesAnchorsInAMonorepo(t *testing.T) {
	h := monorepoHarnessRoutes(t, true, func(P, W string) []clitest.Route {
		cd := subfolderOf(W)
		return append(driftRoutes(t, cd, item, "base1", driftDiff, 0),
			clitest.Route{Tool: "git", Args: []string{"-C", W, "rev-parse", "--show-toplevel"}, Stdout: W},
			clitest.Route{Tool: "git", Args: []string{"-C", W, "rev-parse", "--git-common-dir"}, Stdout: filepath.Join(P, ".git")},
			clitest.Route{Tool: "git", Args: []string{"-C", W, "symbolic-ref", "--short", "HEAD"}, Stdout: item},
			clitest.Route{Tool: "git", Args: []string{"-C", W, "status", "--porcelain=v1", "-z", "--untracked-files=all"}},
			clitest.Route{Tool: "slicer", Args: []string{"show", item, "--json", "--lean", "--root", cd}, Stdout: sectionsSliceJSON(t, item, [2]string{"Files", "- `internal/x.go:579-582`"})})
	})
	requireState(t, h.start(), runrec.StateAwaitingApproval)
	var brief string
	for _, req := range h.runner.requests() {
		if req.Role == RoleImplementer {
			brief = req.Brief
			break
		}
	}
	body, has := section(brief, "## Files anchors moved")
	if !has || !strings.Contains(body, driftLine) {
		t.Fatalf("implementer drift section = %q", body)
	}
}
