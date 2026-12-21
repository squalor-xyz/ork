// SPDX-License-Identifier: GPL-3.0-or-later

package engine

import (
	"context"
	"fmt"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/squalor-xyz/ork/internal/clitest"
)

// helperPy is the granted Python file. _begin_write calls heal_render (line 2),
// _write, which no granted file defines, and len, a builtin. heal_render is
// defined in the same file.
const helperPy = "def _begin_write(self, path):\n    heal_render(self, path)\n    _write(self, path)\n    return len(path)\n\n\ndef heal_render(self, path):\n    return path\n"

const helperPlanGo = "package render\n\ntype Plan struct{}\n\nfunc WriteAtomic() {}\n"

// helperTree is the checkout. It declares Plan and WriteAtomic, not a heal helper.
var helperTree = map[string]string{"internal/render/plan.go": helperPlanGo}

// helperFinding is the one finding for heal_render, called by _begin_write at
// line of the Python file py.
func helperFinding(py string, line int) string {
	return fmt.Sprintf("- `heal_render` is called by `_begin_write` (%s:%d) and has no Go declaration in the checkout; the slice text does not name it.", py, line)
}

// TestPortedHelperFindings: a helper that a granted Python function the slice
// ports calls is listed once, unless a Go file declares it or the slice text
// names it (adj 1389).
func TestPortedHelperFindings(t *testing.T) {
	const begin = "1. Port `_begin_write`."
	fileGrant := func(name string) func(string) []string {
		return func(outside string) []string { return []string{filepath.Join(outside, name)} }
	}
	for _, tc := range []struct {
		name, title, file, src string
		tree                   map[string]string
		grant                  func(outside string) []string // nil grants the file
		sections               [][2]string
		want                   bool
		line                   int // the call line; 0 means line 2
	}{
		{name: "slice names the function and no Go file declares the helper", sections: [][2]string{{"Implement", begin}}, want: true},
		{name: "Go file declares HealRender", sections: [][2]string{{"Implement", begin}},
			tree: map[string]string{"internal/render/plan.go": helperPlanGo, "internal/render/heal.go": "package render\n\nfunc HealRender() {}\n"}},
		{name: "section names heal_render", sections: [][2]string{{"Implement", begin}, {"Why", "Calls `heal_render`."}}},
		{name: "title names healRender", title: "Port `_begin_write` as healRender", sections: [][2]string{{"Implement", begin}}},
		{name: "called name is a builtin", src: "def _begin_write(self, path):\n    return len(path)\n", sections: [][2]string{{"Implement", begin}}},
		{name: "slice names no function the granted file defines", sections: [][2]string{{"Implement", "1. Port `_other`."}}},
		{name: "granted path is not .py", file: "ops.txt", sections: [][2]string{{"Implement", begin}}},
		{name: "no granted path", grant: func(string) []string { return nil }, sections: [][2]string{{"Implement", begin}}},
		{name: "granted directory holds the .py file", grant: func(outside string) []string { return []string{outside} }, sections: [][2]string{{"Implement", begin}}, want: true},
		{name: "unparsable Go file is skipped", tree: map[string]string{"internal/render/plan.go": helperPlanGo, "internal/render/bad.go": "package render\n\nfunc HealRender(\n"},
			sections: [][2]string{{"Implement", begin}}, want: true},
		{name: "helper called twice is listed once",
			src:      "def _begin_write(self, path):\n    heal_render(self, path)\n    heal_render(path)\n\n\ndef heal_render(self, path):\n    return path\n",
			sections: [][2]string{{"Implement", begin}}, want: true},
		{name: "a recursive call is not a helper", src: "def _begin_write(self, path):\n    _begin_write(self, path)\n    return path\n", sections: [][2]string{{"Implement", begin}}},
		{name: "a nested def is not a helper", src: "def _begin_write(self, path):\n    def inner(x):\n        return x\n    return path\n", sections: [][2]string{{"Implement", begin}}},
		{name: "a call after the body is not a helper", src: "def _begin_write(self, path):\n    return path\nheal_render(path)\n\n\ndef heal_render(self, path):\n    return path\n", sections: [][2]string{{"Implement", begin}}},
		{name: "multi-line signature", line: 5, want: true,
			src:      "def _begin_write(\n    self,\n    path,\n):\n    heal_render(self, path)\n\n\ndef heal_render(self, path):\n    return path\n",
			sections: [][2]string{{"Implement", begin}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root, outside := t.TempDir(), t.TempDir()
			name, src, tree := tc.file, tc.src, tc.tree
			if name == "" {
				name = "ops.py"
			}
			if src == "" {
				src = helperPy
			}
			if tree == nil {
				tree = helperTree
			}
			for path, body := range tree {
				writeWireMethodFile(t, root, path, body)
			}
			writeWireMethodFile(t, outside, name, src)
			// A granted directory is walked for .py files only, so notes.txt, which
			// holds the same source, must not be read.
			writeWireMethodFile(t, outside, "notes.txt", src)
			grant := tc.grant
			if grant == nil {
				grant = fileGrant(name)
			}
			var want []string
			if tc.want {
				line := tc.line
				if line == 0 {
					line = 2
				}
				want = []string{helperFinding(filepath.Join(outside, name), line)}
			}
			raw := leadSliceJSON(t, "S1", tc.title, "", "", tc.sections...)
			if got := portedHelperFindings(root, raw, grant(outside)); !reflect.DeepEqual(got, want) {
				t.Fatalf("got %q; want %q", got, want)
			}
		})
	}
}

// TestPortedHelperSection: no section without a finding; otherwise one line per
// finding, in slice id order.
func TestPortedHelperSection(t *testing.T) {
	if got := portedHelperSection(map[string][]string{"S1": nil}); got != nil {
		t.Fatalf("no findings: %+v", got)
	}
	got := portedHelperSection(map[string][]string{"S2": {"- z"}, "S1": {"- x"}})
	if got == nil || got.Title != "Ported helpers without a Go counterpart" || !strings.HasPrefix(got.Body, "- S1: x\n- S2: z\n") || !strings.HasSuffix(got.Body, "This list is advisory.") {
		t.Fatalf("got %+v; want S1 then S2 under Ported helpers without a Go counterpart", got)
	}
}

// TestSpecCheckBriefListsPortedHelpers: the spec check brief lists the ported
// helper of S10 under Ported helpers without a Go counterpart, once, and not the
// slice S11, which ports nothing.
func TestSpecCheckBriefListsPortedHelpers(t *testing.T) {
	serial(t)
	t.Setenv("HOME", t.TempDir())
	const heading = "\n## Ported helpers without a Go counterpart\n"
	dir := t.TempDir()
	writeWireMethodFile(t, dir, "ops.py", helperPy)
	ported := sectionsSliceJSON(t, "S10",
		[2]string{"Why", "Ported from `" + filepath.Join(dir, "ops.py") + "`."},
		[2]string{"Implement", "1. Port `_begin_write`."})
	h := specHarnessRoutes(t, []clitest.Route{
		{Tool: "slicer", Args: []string{"show", "S10"}, Prefix: true, Stdout: ported},
		{Tool: "slicer", Args: []string{"show", "S11"}, Prefix: true, Stdout: specSliceJSON("S11", "eleven")},
	}, nil)
	h.runner.script = func(Request, int) (Result, error) { return Result{Exit: ExitOK, Report: specReport}, nil }
	if _, err := RunSpecCheck(context.Background(), h.deps, specConfig(h, t)); err != nil {
		t.Fatal(err)
	}
	reqs := h.runner.requests()
	if len(reqs) != 1 {
		t.Fatalf("%d requests, want one", len(reqs))
	}
	brief := reqs[0].Brief
	if n := strings.Count(brief, heading); n != 1 {
		t.Fatalf("got %d ported helper sections, want 1:\n%s", n, brief)
	}
	_, body, _ := strings.Cut(brief, heading)
	body, _, _ = strings.Cut(body, "\n## ")
	if !strings.Contains(body, "- S10: "+strings.TrimPrefix(helperFinding(filepath.Join(dir, "ops.py"), 2), "- ")) {
		t.Fatalf("missing S10 ported helper finding: %s", body)
	}
	if strings.Contains(body, "S11:") || !strings.HasSuffix(strings.TrimSpace(body), "This list is advisory.") {
		t.Fatalf("want S11 not listed and the advisory sentence last: %s", body)
	}
}
