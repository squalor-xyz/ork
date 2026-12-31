// SPDX-License-Identifier: GPL-3.0-or-later

package engine

import (
	"context"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"syscall"
	"testing"

	"github.com/squalor-xyz/ork/internal/clitest"
)

func outsideTestTree(root string, t *testing.T, tree map[string]string) {
	t.Helper()
	for path, body := range tree {
		writeWireMethodFile(t, root, path, body)
	}
}

func TestOutsideTestFindings(t *testing.T) {
	const engineConst = "package engine\n\nconst VendorOutFor = \"codex\"\n\nfunc Do() {}\n"
	const otherTest = "package daemon\n\nimport \"example.com/ork/internal/engine\"\n\nvar _ = engine.VendorOutFor\n"
	for _, tc := range []struct {
		name, files, implement string
		tree                   map[string]string
		want                   []string
	}{
		{name: "other package uses exported constant", files: "- `internal/engine/vendor.go`", implement: "1. Change it.\nEdited symbols: `VendorOutFor`",
			tree: map[string]string{"go.mod": "module example.com/ork\n", "internal/engine/vendor.go": engineConst, "internal/daemon/vendors_test.go": otherTest},
			want: []string{"- internal/daemon/vendors_test.go:5: var _ = engine.VendorOutFor"}},
		{name: "import alias uses exported constant", files: "- `internal/engine/vendor.go`", implement: "1. Change it.\nEdited symbols: `VendorOutFor`",
			tree: map[string]string{"go.mod": "module example.com/ork\n", "internal/engine/vendor.go": engineConst,
				"internal/daemon/vendors_test.go": "package daemon\n\nimport eng \"example.com/ork/internal/engine\"\n\nvar _ = eng.VendorOutFor\n"},
			want: []string{"- internal/daemon/vendors_test.go:5: var _ = eng.VendorOutFor"}},
		{name: "same name on different import not listed", files: "- `internal/engine/vendor.go`", implement: "1. Change it.\nEdited symbols: `VendorOutFor`",
			tree: map[string]string{"go.mod": "module example.com/ork\n", "internal/engine/vendor.go": engineConst,
				"internal/daemon/vendors_test.go": "package daemon\n\nimport other \"example.com/other\"\n\nvar _ = other.VendorOutFor\n"}},
		{name: "declaring directory not listed for constant", files: "- `internal/engine/vendor.go`", implement: "1. Change it.\nEdited symbols: `VendorOutFor`",
			tree: map[string]string{"go.mod": "module example.com/ork\n", "internal/engine/vendor.go": engineConst,
				"internal/engine/vendor_test.go": "package engine_test\n\nimport \"example.com/ork/internal/engine\"\n\nvar _ = engine.VendorOutFor\n"}},
		{name: "module root unaliased import uses package name", files: "- `vendor.go`", implement: "1. Change it.\nEdited symbols: `VendorOutFor`",
			tree: map[string]string{"go.mod": "module example.com/ork\n", "vendor.go": "package ork\n\nconst VendorOutFor = \"codex\"\n",
				"internal/daemon/vendors_test.go": "package daemon\n\nimport \"example.com/ork\"\n\nvar _ = ork.VendorOutFor\n"},
			want: []string{"- internal/daemon/vendors_test.go:5: var _ = ork.VendorOutFor"}},
		{name: "raw string import uses exported constant", files: "- `internal/engine/vendor.go`", implement: "1. Change it.\nEdited symbols: `VendorOutFor`",
			tree: map[string]string{"go.mod": "module example.com/ork\n", "internal/engine/vendor.go": engineConst,
				"internal/daemon/vendors_test.go": "package daemon\n\nimport `example.com/ork/internal/engine`\n\nvar _ = engine.VendorOutFor\n"},
			want: []string{"- internal/daemon/vendors_test.go:5: var _ = engine.VendorOutFor"}},
		{name: "two aliases for same package both listed", files: "- `internal/engine/vendor.go`", implement: "1. Change it.\nEdited symbols: `VendorOutFor`",
			tree: map[string]string{"go.mod": "module example.com/ork\n", "internal/engine/vendor.go": engineConst,
				"internal/daemon/vendors_test.go": "package daemon\n\nimport (eng \"example.com/ork/internal/engine\"; other \"example.com/ork/internal/engine\")\n\nvar _ = eng.VendorOutFor\nvar _ = other.VendorOutFor\n"},
			want: []string{"- internal/daemon/vendors_test.go:5: var _ = eng.VendorOutFor", "- internal/daemon/vendors_test.go:6: var _ = other.VendorOutFor"}},
		{name: "function and unexported constant give no line", files: "- `internal/engine/vendor.go`", implement: "1. Change it.\nEdited symbols: `Do`, `vendorOutFor`",
			tree: map[string]string{"go.mod": "module example.com/ork\n", "internal/engine/vendor.go": "package engine\n\nconst vendorOutFor = \"x\"\n\nfunc Do() {}\n",
				"internal/daemon/vendors_test.go": "package daemon\n\nimport \"example.com/ork/internal/engine\"\n\nvar _ = engine.vendorOutFor\nvar _ = engine.Do\n"}},
		{name: "removed phrase case-insensitive in any directory", files: "- `internal/cli/vendor.go`", implement: "1. Change it.\nRemoved phrases: \"after 60 minutes\"",
			tree: map[string]string{"go.mod": "module example.com/ork\n", "internal/cli/vendor.go": "package cli\n", "internal/daemon/vendors_test.go": "package daemon\n\nconst s = \"AFTER 60 MINUTES\"\n"},
			want: []string{"- internal/daemon/vendors_test.go:3: const s = \"AFTER 60 MINUTES\""}},
		{name: "listed test file not listed", files: "- `internal/engine/vendor.go`\n- `internal/daemon/vendors_test.go`", implement: "1. Change it.\nEdited symbols: `VendorOutFor`\nRemoved phrases: \"after 60 minutes\"",
			tree: map[string]string{"go.mod": "module example.com/ork\n", "internal/engine/vendor.go": engineConst,
				"internal/daemon/vendors_test.go": "package daemon\n\nimport \"example.com/ork/internal/engine\"\n\nconst s = \"after 60 minutes\"\nvar _ = engine.VendorOutFor\n"}},
		{name: "line matching both listed once", files: "- `internal/engine/vendor.go`", implement: "1. Change it.\nEdited symbols: `VendorOutFor`\nRemoved phrases: \"VendorOutFor\"",
			tree: map[string]string{"go.mod": "module example.com/ork\n", "internal/engine/vendor.go": engineConst, "internal/daemon/vendors_test.go": otherTest},
			want: []string{"- internal/daemon/vendors_test.go:5: var _ = engine.VendorOutFor"}},
		{name: "testdata and dot directories skipped", files: "- `internal/cli/vendor.go`", implement: "1. Change it.\nRemoved phrases: \"after 60 minutes\"",
			tree: map[string]string{"go.mod": "module example.com/ork\n", "internal/cli/vendor.go": "package cli\n",
				"internal/cli/testdata/x_test.go": "package cli\n\nconst s = \"after 60 minutes\"\n",
				".worktrees/x_test.go":            "package x\n\nconst s = \"after 60 minutes\"\n"}},
		{name: "cli render test skipped when cliRenderBodyFindings lists it", files: "- `internal/cli/vendor.go`", implement: "1. Change it.\nRemoved phrases: \"after 60 minutes\"",
			tree: map[string]string{"go.mod": "module example.com/ork\n", "internal/cli/vendor.go": "package cli\n",
				"internal/cli/render_test.go": "package cli\n\nconst s = \"after 60 minutes\"\n"}},
		{name: "path outside checkout declares no constant", files: "- `../other/vendor.go`", implement: "1. Change it.\nEdited symbols: `VendorOutFor`",
			tree: map[string]string{"go.mod": "module example.com/ork\n", "internal/daemon/vendors_test.go": otherTest}},
		{name: "neither marker line gives nil", files: "- `internal/engine/vendor.go`", implement: "1. Change it.",
			tree: map[string]string{"go.mod": "module example.com/ork\n", "internal/engine/vendor.go": engineConst, "internal/daemon/vendors_test.go": otherTest}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			outsideTestTree(root, t, tc.tree)
			raw := sectionsSliceJSON(t, "S1", [2]string{"Files", tc.files}, [2]string{"Implement", tc.implement})
			if got := outsideTestFindings(root, raw); !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("got %q; want %q", got, tc.want)
			}
		})
	}
}

func TestOutsideTestFindingsSymlinkLeavesCheckout(t *testing.T) {
	outside := t.TempDir()
	if err := os.WriteFile(filepath.Join(outside, "vendor.go"), []byte(engineConstDecl), 0o644); err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	writeWireMethodFile(t, root, "go.mod", "module example.com/ork\n")
	writeWireMethodFile(t, root, "internal/daemon/vendors_test.go", "package daemon\n\nimport \"example.com/ork/counter\"\n\nvar _ = counter.VendorOutFor\n")
	if err := os.Symlink(outside, filepath.Join(root, "counter")); err != nil {
		t.Fatal(err)
	}
	raw := sectionsSliceJSON(t, "S1", [2]string{"Files", "- `counter/vendor.go`"}, [2]string{"Implement", "1. Change it.\nEdited symbols: `VendorOutFor`"})
	if got := outsideTestFindings(root, raw); got != nil {
		t.Fatalf("got %q; want nil", got)
	}
}

func TestOutsideTestFindingsNamedPipeListed(t *testing.T) {
	root := t.TempDir()
	writeWireMethodFile(t, root, "go.mod", "module example.com/ork\n")
	writeWireMethodFile(t, root, "internal/daemon/vendors_test.go", "package daemon\n\nimport \"example.com/ork/counter\"\n\nvar _ = counter.VendorOutFor\n")
	if err := os.MkdirAll(filepath.Join(root, "counter"), 0o755); err != nil {
		t.Fatal(err)
	}
	pipe := filepath.Join(root, "counter", "vendor.go")
	if err := syscall.Mkfifo(pipe, 0o644); err != nil {
		t.Fatal(err)
	}
	go func() { // a writer lets the old code read the pipe; the fix must not open it at all
		if f, err := os.OpenFile(pipe, os.O_WRONLY, 0); err == nil {
			_, _ = f.WriteString(engineConstDecl)
			_ = f.Close()
		}
	}()
	raw := sectionsSliceJSON(t, "S1", [2]string{"Files", "- `counter/vendor.go`"}, [2]string{"Implement", "1. Change it.\nEdited symbols: `VendorOutFor`"})
	if got := outsideTestFindings(root, raw); got != nil {
		t.Fatalf("got %q; want nil (named pipe must not be opened)", got)
	}
}

const engineConstDecl = "package counter\n\nconst VendorOutFor = \"codex\"\n"

func TestSpecCheckBriefListsOutsideTests(t *testing.T) {
	tree := map[string]string{
		"go.mod":                          "module example.com/ork\n",
		"internal/engine/vendor.go":       "package engine\n\nconst VendorOutFor = \"codex\"\n",
		"internal/daemon/vendors_test.go": "package daemon\n\nimport \"example.com/ork/internal/engine\"\n\nvar _ = engine.VendorOutFor\n",
		"internal/cli/render_test.go":     "package cli\n\nconst s = \"after 60 minutes\"\n",
	}
	brief := deletedSymBriefWithTree(t, tree, "- `internal/engine/vendor.go`\n- `internal/cli/vendor.go`", "1. Change it.\nEdited symbols: `VendorOutFor`\nRemoved phrases: \"after 60 minutes\"")
	const heading = "\n## Tests outside Files on changed constants and strings\n"
	if n := strings.Count(brief, heading); n != 1 {
		t.Fatalf("got %d outside tests sections, want 1:\n%s", n, brief)
	}
	_, body, _ := strings.Cut(brief, heading)
	body, _, _ = strings.Cut(body, "\n## ")
	if !strings.Contains(body, "- S10: internal/daemon/vendors_test.go:5: var _ = engine.VendorOutFor") || strings.Contains(body, "render_test.go") {
		t.Fatalf("missing S10 findings: %s", body)
	}
	if strings.Contains(body, "S11") {
		t.Fatalf("S11 has a finding: %s", body)
	}
	// Two slices with distinct findings appear in slice id order in one section.
	{
		h := newHarness(t, func(o *harnessOpts) {
			o.routesFor = func(P, W string) []clitest.Route {
				return []clitest.Route{
					{Tool: "git", Args: []string{"-C", P, "rev-parse", "HEAD"}, Stdout: "abc"},
					{Tool: "git", Args: []string{"-C", P, "rev-parse", "--show-prefix"}},
					{Tool: "git", Args: []string{"-C", P, "status", "--porcelain"}, Prefix: true},
					{Tool: "slicer", Args: []string{"log"}, Prefix: true, Stdout: `[]`},
					{Tool: "slicer", Args: []string{"show", "S10"}, Prefix: true, Stdout: sectionsSliceJSON(t, "S10", [2]string{"Files", "- `internal/engine/vendor.go`"}, [2]string{"Implement", "1. Change it.\nEdited symbols: `VendorOutFor`"})},
					{Tool: "slicer", Args: []string{"show", "S11"}, Prefix: true, Stdout: sectionsSliceJSON(t, "S11", [2]string{"Files", "- `internal/cli/vendor.go`"}, [2]string{"Implement", "1. Change it.\nRemoved phrases: \"after 60 minutes\""})},
				}
			}
		})
		for path, body := range tree {
			writeWireMethodFile(t, h.P, path, body)
		}
		writeWireMethodFile(t, h.P, "internal/daemon/phrase_test.go", "package daemon\n\nconst s = \"after 60 minutes\"\n")
		var brief2 string
		h.runner.script = func(req Request, _ int) (Result, error) {
			brief2 = req.Brief
			return Result{Exit: ExitOK, Report: specReport}, nil
		}
		if _, err := RunSpecCheck(context.Background(), h.deps, specConfig(h, t)); err != nil {
			t.Fatal(err)
		}
		if n := strings.Count(brief2, heading); n != 1 {
			t.Fatalf("got %d outside tests sections, want 1:\n%s", n, brief2)
		}
		i10 := strings.Index(brief2, "- S10: internal/daemon/vendors_test.go:5: var _ = engine.VendorOutFor")
		i11 := strings.Index(brief2, "- S11: internal/daemon/phrase_test.go:3: const s = \"after 60 minutes\"")
		if i10 < 0 || i11 < 0 || i10 > i11 {
			t.Fatalf("findings not in slice id order (S10=%d S11=%d):\n%s", i10, i11, brief2)
		}
	}
	// Run with no finding: no section.
	brief = deletedSymBriefWithTree(t, map[string]string{"go.mod": "module example.com/ork\n", "internal/engine/vendor.go": "package engine\n\nfunc Do() {}\n"}, "- `internal/engine/vendor.go`", "1. Change it.\nEdited symbols: `Do`")
	if strings.Contains(brief, heading) {
		t.Fatalf("section present with no findings:\n%s", brief)
	}
	_ = context.Background()
}
