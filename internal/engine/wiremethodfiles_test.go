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

func writeWireMethodFile(t *testing.T, root, path, body string) {
	t.Helper()
	full := filepath.Join(root, path)
	if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(full, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func wireMethodWant(name string) string {
	return "- `" + name + "` is a new daemon Method constant; `TestWireMethodsMatchDaemonConstants` needs its value in `wireMethods` in `internal/engine/citekeys.go`, which Files does not list."
}

func TestWireMethodFindings(t *testing.T) {
	const files = "- `internal/engine/brief.go`"
	const added = "2. Add `MethodHandoffSave`."
	wire := map[string]string{
		"internal/daemon/wire.go":     "package daemon\n\nconst MethodOld = \"old.get\"\n",
		"internal/engine/citekeys.go": "package engine\n",
	}
	for _, tc := range []struct {
		name, files, implement string
		// fixture adds to or replaces the base files; an empty body leaves
		// that base file out.
		fixture map[string]string
		want    []string
	}{
		{name: "new method", files: files, implement: added,
			want: []string{wireMethodWant("MethodHandoffSave")}},
		{name: "citekeys listed", files: files + "\n- `internal/engine/citekeys.go`", implement: added},
		{name: "citekeys listed with anchor", files: files + "\n- `internal/engine/citekeys.go:160-170`", implement: added},
		{name: "already declared", files: files, implement: "2. Call `MethodOld`."},
		{name: "distinct names in order", files: files, implement: "2. Add `MethodB`, `MethodA`.\n3. Serve `daemon.MethodA`.",
			want: []string{wireMethodWant("MethodA"), wireMethodWant("MethodB")}},
		{name: "http qualified names", files: files,
			implement: "2. Check r.Method == http.MethodGet and http.MethodPost."},
		{name: "bare name", files: files, implement: "2. Add `MethodWaveFoo`.",
			want: []string{wireMethodWant("MethodWaveFoo")}},
		{name: "mixed qualified daemon and http", files: files,
			implement: "2. Add `MethodWaveFoo` and `http.MethodGet`.",
			want:      []string{wireMethodWant("MethodWaveFoo")}},
		{name: "daemon qualified names", files: files,
			implement: "2. Add `daemon.MethodWaveFoo` and `http.MethodGet`.",
			want:      []string{wireMethodWant("MethodWaveFoo")}},
		{name: "named outside Implement", files: files + " (`MethodElsewhere`)", implement: "2. Change the brief."},
		{name: "not a Method identifier", files: files, implement: "2. Add `wireMethodFindings`, `HasMethodX`, Methods and Method."},
		{name: "no citekeys", files: files, implement: added,
			fixture: map[string]string{"internal/engine/citekeys.go": ""}},
		{name: "citekeys is a directory", files: files, implement: added,
			fixture: map[string]string{"internal/engine/citekeys.go": "", "internal/engine/citekeys.go/x": "x"}},
		{name: "declared only in a test file", files: files, implement: "2. Call `MethodOld`.",
			fixture: map[string]string{"internal/daemon/wire.go": "", "internal/daemon/wire_test.go": "package daemon\n\nconst MethodOld = \"old.get\"\n"},
			want:    []string{wireMethodWant("MethodOld")}},
		{name: "declared only in a subdirectory", files: files, implement: added,
			fixture: map[string]string{"internal/daemon/sub/wire.go": "package sub\n\nconst MethodHandoffSave = \"handoff.save\"\n"},
			want:    []string{wireMethodWant("MethodHandoffSave")}},
		{name: "declared only as a var", files: files, implement: added,
			fixture: map[string]string{"internal/daemon/vars.go": "package daemon\n\nvar MethodHandoffSave = \"handoff.save\"\n"},
			want:    []string{wireMethodWant("MethodHandoffSave")}},
		{name: "declared only in a file that does not parse", files: files, implement: added,
			fixture: map[string]string{"internal/daemon/bad.go": "package daemon\n\nconst MethodHandoffSave = \"handoff.save\"\n\nfunc {\n"},
			want:    []string{wireMethodWant("MethodHandoffSave")}},
		{name: "declared in a const group", files: files, implement: added,
			fixture: map[string]string{"internal/daemon/more.go": "package daemon\n\nconst (\n\tMethodX, MethodHandoffSave = \"x\", \"handoff.save\"\n)\n"}},
		{name: "no daemon directory", files: files, implement: added,
			fixture: map[string]string{"internal/daemon/wire.go": ""},
			want:    []string{wireMethodWant("MethodHandoffSave")}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			all := map[string]string{}
			for path, body := range wire {
				all[path] = body
			}
			for path, body := range tc.fixture {
				all[path] = body
			}
			for path, body := range all {
				if body != "" {
					writeWireMethodFile(t, root, path, body)
				}
			}
			raw := sectionsSliceJSON(t, "S1", [2]string{"Files", tc.files}, [2]string{"Implement", tc.implement})
			if got := wireMethodFindings(root, raw); !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("got %q; want %q", got, tc.want)
			}
		})
	}
}

func TestWireMethodSection(t *testing.T) {
	for name, findings := range map[string]map[string][]string{"nil": nil, "empty lists": {"S1": nil}} {
		t.Run(name, func(t *testing.T) {
			if got := wireMethodSection(findings); got != nil {
				t.Fatalf("empty findings: %+v", got)
			}
		})
	}
	got := wireMethodSection(map[string][]string{"S2": {"- z"}, "S1": {"- x", "- y"}, "S0": nil})
	want := &BriefSection{
		Title: "New daemon wire methods",
		Body:  "- S1: x\n- S1: y\n- S2: z\n\nFor each line above, write a Finding: line after the slice's Ready: add `internal/engine/citekeys.go` to Files and an Implement step that adds the method's value to `wireMethods`. This list is advisory.",
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %+v; want %+v", got, want)
	}
}

func TestSpecCheckBriefListsNewWireMethods(t *testing.T) {
	h := newHarness(t, func(o *harnessOpts) {
		o.routesFor = func(P, W string) []clitest.Route {
			return []clitest.Route{
				{Tool: "git", Args: []string{"-C", P, "rev-parse", "HEAD"}, Stdout: "abc"},
				{Tool: "git", Args: []string{"-C", P, "rev-parse", "--show-prefix"}},
				{Tool: "git", Args: []string{"-C", P, "status", "--porcelain"}, Prefix: true},
				{Tool: "slicer", Args: []string{"log"}, Prefix: true, Stdout: `[]`},
				{Tool: "slicer", Args: []string{"show", "S10"}, Prefix: true, Stdout: sectionsSliceJSON(t, "S10",
					[2]string{"Files", "- `internal/engine/brief.go`"},
					[2]string{"Implement", "2. Add `MethodNewThing`."})},
				{Tool: "slicer", Args: []string{"show", "S11"}, Prefix: true, Stdout: specSliceJSON("S11", "eleven")},
			}
		}
	})
	writeWireMethodFile(t, h.P, "internal/daemon/wire.go", "package daemon\n\nconst MethodOld = \"old.get\"\n")
	writeWireMethodFile(t, h.P, "internal/engine/citekeys.go", "package engine\n")
	var brief string
	h.runner.script = func(req Request, _ int) (Result, error) {
		brief = req.Brief
		return Result{Exit: ExitOK, Report: specReport}, nil
	}
	if _, err := RunSpecCheck(context.Background(), h.deps, specConfig(h, t)); err != nil {
		t.Fatal(err)
	}
	const heading = "\n## New daemon wire methods\n"
	if n := strings.Count(brief, heading); n != 1 {
		t.Fatalf("got %d wire method sections, want 1:\n%s", n, brief)
	}
	_, body, _ := strings.Cut(brief, heading)
	body, _, _ = strings.Cut(body, "\n## ")
	if !strings.Contains(body, "- S10: `MethodNewThing` is a new daemon Method constant;") {
		t.Fatalf("missing wire method finding: %s", body)
	}
}
