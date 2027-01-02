// SPDX-License-Identifier: GPL-3.0-or-later

package engine

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/squalor-xyz/ork/internal/clitest"
)

func TestSpecCheckBriefListsBareRefPaths(t *testing.T) {
	h := newHarness(t, func(o *harnessOpts) {
		o.routesFor = func(P, W string) []clitest.Route {
			return []clitest.Route{
				{Tool: "git", Args: []string{"-C", P, "rev-parse", "HEAD"}, Stdout: "abc"},
				{Tool: "git", Args: []string{"-C", P, "rev-parse", "--show-prefix"}},
				{Tool: "git", Args: []string{"-C", P, "status", "--porcelain"}, Prefix: true},
				{Tool: "slicer", Args: []string{"log"}, Prefix: true, Stdout: `[]`},
				{Tool: "slicer", Args: []string{"show", "S10"}, Prefix: true, Stdout: sectionsSliceJSON(t, "S10",
					[2]string{"Files", "- `internal/engine/brief.go`"},
					[2]string{"Why", "Port the tests in `tests/test_ids.py`."})},
				{Tool: "slicer", Args: []string{"show", "S11"}, Prefix: true, Stdout: specSliceJSON("S11", "eleven")},
			}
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
	const heading = "\n## Reference paths not found\n"
	if n := strings.Count(brief, heading); n != 1 {
		t.Fatalf("got %d reference path sections, want 1:\n%s", n, brief)
	}
	_, body, _ := strings.Cut(brief, heading)
	body, _, _ = strings.Cut(body, "\n## ")
	if !strings.Contains(body, "- S10: `tests/test_ids.py` is neither in the checkout") {
		t.Fatalf("missing reference path finding: %s", body)
	}
}

func bareRefWant(path string) string {
	return "- `" + path + "` is neither in the checkout nor an absolute or ../ path; no role can read it."
}

func TestBareRefPathFindings(t *testing.T) {
	const files = "- `internal/engine/gone.go` (new)\n- `a/listed.go:5-9`\n- `parity/scenarios/e2e/mutation.json`"
	for _, tc := range []struct {
		name, why string
		want      []string
	}{
		{name: "bare path", why: "S70 names `tests/test_ids.py`.",
			want: []string{bareRefWant("tests/test_ids.py")}},
		{name: "bare path with anchor", why: "See `tests/test_ids.py:3-9`.",
			want: []string{bareRefWant("tests/test_ids.py")}},
		{name: "in checkout", why: "See `a/b.go`."},
		{name: "in checkout with anchor", why: "See `a/b.go:3-9`."},
		{name: "in Files but missing", why: "See `internal/engine/gone.go` and `a/listed.go`."},
		{name: "absolute", why: "See `/abs/x.py`."},
		{name: "parent relative", why: "See `../slicer/x.py`."},
		{name: "dot relative", why: "Run `./...` and `./x/y.go`."},
		{name: "space", why: "Run `go test x/y.go`."},
		{name: "no slash", why: "See `y.go`."},
		{name: "no extension", why: "See `x/y` and `x/y.d/z`."},
		{name: "once per slice", why: "`tests/a.py`, `tests/a.py`.",
			want: []string{bareRefWant("tests/a.py")}},
		{name: "Files tail", why: "Why names `e2e/mutation.json`."},
		{name: "Files tail with anchor", why: "Why names `scenarios/e2e/mutation.json:3-9`."},
		{name: "text suffix not component tail", why: "Why names `2e/mutation.json`.",
			want: []string{bareRefWant("2e/mutation.json")}},
		{name: "tail with other file", why: "Why names `e2e/other.json`.",
			want: []string{bareRefWant("e2e/other.json")}},
		{name: "directory tail no extension", why: "Why names `scenarios/e2e`."},
		{name: "longer than Files entry", why: "Why names `x/parity/scenarios/e2e/mutation.json`.",
			want: []string{bareRefWant("x/parity/scenarios/e2e/mutation.json")}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			writeWireMethodFile(t, root, "a/b.go", "package a\n")
			raw := sectionsSliceJSON(t, "S1", [2]string{"Files", files}, [2]string{"Why", tc.why})
			if got := bareRefPathFindings(root, raw, nil); !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("got %q; want %q", got, tc.want)
			}
		})
	}
	t.Run("once across sections", func(t *testing.T) {
		root := t.TempDir()
		raw := sectionsSliceJSON(t, "S1", [2]string{"Files", files},
			[2]string{"Why", "`t/x.py`"}, [2]string{"Implement", "1. Read `t/x.py` and `t/w.py`."})
		want := []string{bareRefWant("t/x.py"), bareRefWant("t/w.py")}
		if got := bareRefPathFindings(root, raw, nil); !reflect.DeepEqual(got, want) {
			t.Fatalf("got %q; want %q", got, want)
		}
	})
	t.Run("Files section is not scanned", func(t *testing.T) {
		raw := sectionsSliceJSON(t, "S1", [2]string{"Files", "- `t/x.py`"})
		if got := bareRefPathFindings(t.TempDir(), raw, nil); got != nil {
			t.Fatalf("got %q; want none", got)
		}
	})
}

func TestBareRefPathSection(t *testing.T) {
	for name, findings := range map[string]map[string][]string{"nil": nil, "empty lists": {"S1": nil}} {
		t.Run(name, func(t *testing.T) {
			if got := bareRefPathSection(findings); got != nil {
				t.Fatalf("empty findings: %+v", got)
			}
		})
	}
	got := bareRefPathSection(map[string][]string{"S2": {"- z"}, "S1": {"- x", "- y"}, "S0": nil})
	want := &BriefSection{
		Title: "Reference paths not found",
		Body:  "- S1: x\n- S1: y\n- S2: z\n\nIf the path is in another repo, name it from the project root as ../REPO/PATH so ork can copy it in (S1593); if it is a new file, list it in Files. Write a `Finding:` line after the slice's Ready. This list is advisory.",
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %+v; want %+v", got, want)
	}
}

// leadSliceJSON builds slice JSON with a title, a lead, a boundary and the given
// heading and body pairs as its sections, as slicer show --json gives it.
func leadSliceJSON(t *testing.T, id, title, lead, boundary string, sections ...[2]string) string {
	t.Helper()
	var list []map[string]string
	for _, s := range sections {
		list = append(list, map[string]string{"heading": s[0], "body": s[1]})
	}
	b, err := json.Marshal(map[string]any{
		"id": id, "title": title, "status": "ready",
		"slice": map[string]any{"id": id, "title": title, "size": "S", "lead": []string{lead}, "boundary": boundary, "sections": list},
	})
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// portedWant is the finding for graph.py, as portedNameFindings returns it.
const portedWant = "- `graph.py` follows Port, but neither the checkout nor a path the slice cites has it."

// TestPortedNameFindings: a bare Python file name that a slice says to Port is
// listed once, unless the checkout, a cited path or the Files section reaches it
// (S1165).
func TestPortedNameFindings(t *testing.T) {
	const graph = "graph.py"
	why := func(text string) [][2]string { return [][2]string{{"Why", text}} }
	dir := func(d string) []string { return []string{d} }
	file := func(d string) []string { return []string{filepath.Join(d, graph)} }
	for _, tc := range []struct {
		name, title, lead, boundary string
		sections                    [][2]string
		checkout, outside           []string // files written in the checkout and in the cited directory
		grant                       func(outside string) []string
		want                        []string
	}{
		{name: "title", title: "Port `graph.py`", want: []string{portedWant}},
		{name: "lead", lead: "Port `graph.py`.", want: []string{portedWant}},
		{name: "section", sections: why("Port `graph.py`."), want: []string{portedWant}},
		{name: "lower case without backticks", lead: "We port graph.py here.", want: []string{portedWant}},
		{name: "cited directory lacks it", sections: why("Port `graph.py`."), grant: dir, want: []string{portedWant}},
		{name: "listed once", title: "Port `graph.py`", sections: why("Port `graph.py`."), want: []string{portedWant}},
		{name: "granted path is the file", sections: why("Port `graph.py`."), grant: file},
		{name: "granted directory holds it", sections: why("Port `graph.py`."), outside: []string{graph}, grant: dir},
		{name: "granted directory holds it in a subdirectory", sections: why("Port `graph.py`."), outside: []string{"sub/graph.py"}, grant: dir},
		{name: "file at checkout root", sections: why("Port `graph.py`."), checkout: []string{graph}},
		{name: "relative path exists in checkout", sections: why("Port `graph.py` in `a/graph.py`."), checkout: []string{"a/graph.py"}},
		{name: "Files lists a path with that name", sections: [][2]string{{"Files", "- `internal/x/graph.py` (new)"}, {"Why", "Port `graph.py`."}}},
		{name: "import is not a port", sections: why("import graph.py")},
		{name: "port of a tests path", sections: why("Port the tests in `tests/test_ids.py`.")},
		{name: "port of a parent path", sections: why("Port `../slicer/src/slicer/graph.py`.")},
		{name: "port of a Go file", sections: why("Port `graph.go`.")},
		{name: "port only in Not in this slice", boundary: "**Not in this slice:** Port `graph.py`."},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root, outside := t.TempDir(), t.TempDir()
			for _, f := range tc.checkout {
				writeWireMethodFile(t, root, f, "x\n")
			}
			for _, f := range tc.outside {
				writeWireMethodFile(t, outside, f, "x\n")
			}
			var granted []string
			if tc.grant != nil {
				granted = tc.grant(outside)
			}
			raw := leadSliceJSON(t, "S1", tc.title, tc.lead, tc.boundary, tc.sections...)
			if got := portedNameFindings(root, raw, granted); !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("got %q; want %q", got, tc.want)
			}
		})
	}
	t.Run("a ../ path to a file in the checkout's parent is not the checkout", func(t *testing.T) {
		root := t.TempDir()
		writeWireMethodFile(t, filepath.Dir(root), "sib/graph.py", "x\n")
		raw := leadSliceJSON(t, "S1", "", "", "", [2]string{"Why", "Port `graph.py` in `../sib/graph.py`."})
		if got := portedNameFindings(root, raw, nil); !reflect.DeepEqual(got, []string{portedWant}) {
			t.Fatalf("got %q; want %q", got, []string{portedWant})
		}
	})
	t.Run("granted symlink to a directory that holds it", func(t *testing.T) {
		outside := t.TempDir()
		writeWireMethodFile(t, outside, "real/graph.py", "x\n")
		link := filepath.Join(t.TempDir(), "link")
		if err := os.Symlink(filepath.Join(outside, "real"), link); err != nil {
			t.Fatal(err)
		}
		raw := leadSliceJSON(t, "S1", "", "", "", [2]string{"Why", "Port `graph.py`."})
		if got := portedNameFindings(t.TempDir(), raw, []string{link}); got != nil {
			t.Fatalf("got %q; want none", got)
		}
	})
}

// TestSpecCheckBriefListsPortedName: a slice that says to Port a Python file by
// its bare name, and cites no path that holds it, is listed as not found for
// that slice (S1165). The request adds no grant. Each slice is judged by its own
// cited paths, so a slice that ports the file without citing it is still listed
// when another slice in the batch cites it.
func TestSpecCheckBriefListsPortedName(t *testing.T) {
	serial(t)
	t.Setenv("HOME", t.TempDir())
	const heading = "\n## Reference paths not found\n"
	ported := leadSliceJSON(t, "S10", "TS10", "Port `graph.py`.", "", [2]string{"Why", "Ported from the reference."})
	t.Run("one slice", func(t *testing.T) {
		h := specHarnessRoutes(t, []clitest.Route{
			{Tool: "slicer", Args: []string{"show", "S10"}, Prefix: true, Stdout: ported},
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
			t.Fatalf("got %d reference path sections, want 1:\n%s", n, brief)
		}
		_, body, _ := strings.Cut(brief, heading)
		body, _, _ = strings.Cut(body, "\n## ")
		if !strings.Contains(body, "- S10: `graph.py` follows Port") {
			t.Fatalf("missing ported name finding: %s", body)
		}
		if len(reqs[0].CitedPaths) != 0 {
			t.Fatalf("CitedPaths %q; want none", reqs[0].CitedPaths)
		}
	})
	t.Run("two slices", func(t *testing.T) {
		cited := citedFile(t, filepath.Join(t.TempDir(), "graph.py"))
		h := specHarnessRoutes(t, []clitest.Route{
			{Tool: "slicer", Args: []string{"show", "S10"}, Prefix: true, Stdout: ported},
			{Tool: "slicer", Args: []string{"show", "S11"}, Prefix: true, Stdout: citedWhySliceJSON("S11", cited)},
		}, nil)
		h.runner.script = func(Request, int) (Result, error) { return Result{Exit: ExitOK, Report: specReport}, nil }
		if _, err := RunSpecCheck(context.Background(), h.deps, specConfig(h, t)); err != nil {
			t.Fatal(err)
		}
		reqs := h.runner.requests()
		if len(reqs) != 1 {
			t.Fatalf("%d requests, want one", len(reqs))
		}
		_, body, _ := strings.Cut(reqs[0].Brief, heading)
		body, _, _ = strings.Cut(body, "\n## ")
		if !strings.Contains(body, "- S10: `graph.py` follows Port") || strings.Contains(body, "S11:") {
			t.Fatalf("want S10 listed and S11 not: %s", body)
		}
	})
}

func TestBareRefPathFindingsSkipsIgnoredPathImplementNames(t *testing.T) {
	for _, tc := range []struct {
		name, why, implement string
		ignored              map[string]bool
		want                 []string
	}{
		{name: "ignored and named in backticks", why: "See `.cache/cover-before.out`.", implement: "1. Record `.cache/cover-before.out`.", ignored: map[string]bool{".cache/cover-before.out": true}},
		{name: "ignored and named as coverprofile value", why: "See `.cache/cover-before.out`.", implement: "1. Run `go test -coverprofile=.cache/cover-before.out ./...`", ignored: map[string]bool{".cache/cover-before.out": true}},
		{name: "ignored and named with anchor", why: "See `.cache/cover-before.out`.", implement: "1. Record `.cache/cover-before.out:3`.", ignored: map[string]bool{".cache/cover-before.out": true}},
		{name: "ignored but not named", why: "See `.cache/cover-before.out`.", implement: "1. Record something else.", ignored: map[string]bool{".cache/cover-before.out": true}, want: []string{bareRefWant(".cache/cover-before.out")}},
		{name: "longer path is not a mention", why: "See `.cache/a.out` and `x.cache/a.out`.", implement: "1. Record `x.cache/a.out`.", ignored: map[string]bool{".cache/a.out": true, "x.cache/a.out": true}, want: []string{bareRefWant(".cache/a.out")}},
		{name: "not ignored", why: "See `tests/a.py`.", implement: "1. Record `tests/a.py`.", ignored: map[string]bool{".other/x.out": true}, want: []string{bareRefWant("tests/a.py")}},
		{name: "nil ignored", why: "See `tests/a.py`.", implement: "1. Record `tests/a.py`.", want: []string{bareRefWant("tests/a.py")}},
		{name: "ignored and named after nonbreaking space", why: "See `.scratch/s2017.out`.", implement: "1. Record\u00a0.scratch/s2017.out", ignored: map[string]bool{".scratch/s2017.out": true}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			raw := sectionsSliceJSON(t, "S1", [2]string{"Why", tc.why}, [2]string{"Implement", tc.implement})
			if got := bareRefPathFindings(t.TempDir(), raw, tc.ignored); !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("got %q; want %q", got, tc.want)
			}
		})
	}
}

func TestSpecCheckBriefSkipsIgnoredPathImplementCreates(t *testing.T) {
	h := newHarness(t, func(o *harnessOpts) {
		o.routesFor = func(P, W string) []clitest.Route {
			return []clitest.Route{
				{Tool: "git", Args: []string{"-C", P, "rev-parse", "HEAD"}, Stdout: "abc"},
				{Tool: "git", Args: []string{"-C", P, "rev-parse", "--show-prefix"}},
				{Tool: "git", Args: []string{"-C", P, "status", "--porcelain"}, Prefix: true},
				{Tool: "git", Args: []string{"-C", P, "check-ignore", "--stdin", "-z"}, Prefix: true, Stdout: ".cache/cover-before.out\x00"},
				{Tool: "slicer", Args: []string{"log"}, Prefix: true, Stdout: `[]`},
				{Tool: "slicer", Args: []string{"show", "S10"}, Prefix: true, Stdout: sectionsSliceJSON(t, "S10",
					[2]string{"Files", "- `internal/x.go`"},
					[2]string{"Why", "See `.cache/cover-before.out` and `tests/test_ids.py`."},
					[2]string{"Implement", "1. Run `go test -coverprofile=.cache/cover-before.out ./...`"})},
				{Tool: "slicer", Args: []string{"show", "S11"}, Prefix: true, Stdout: specSliceJSON("S11", "eleven")},
			}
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
	const heading = "\n## Reference paths not found\n"
	_, body, found := strings.Cut(brief, heading)
	if !found {
		t.Fatalf("no Reference paths not found section:\n%s", brief)
	}
	body, _, _ = strings.Cut(body, "\n## ")
	if !strings.Contains(body, "- S10: `tests/test_ids.py` is neither in the checkout") {
		t.Fatalf("missing tests/test_ids.py finding: %s", body)
	}
	if strings.Contains(body, ".cache/cover-before.out") {
		t.Fatalf("ignored path named by Implement is listed: %s", body)
	}
	var saw bool
	for _, c := range h.fake.CallsTo("git") {
		if slices.Contains(c.Args, "check-ignore") && strings.Contains(c.Stdin, ".cache/cover-before.out") {
			saw = true
		}
	}
	if !saw {
		t.Fatalf("git check-ignore calls did not include .cache/cover-before.out on stdin: %q", h.fake.CallsTo("git"))
	}
}

func TestGitIgnoredPathsColonPrefixAndNonASCII(t *testing.T) {
	root := t.TempDir()
	fake := clitest.Install(t, clitest.Route{Tool: "git", Args: []string{"-C", root, "check-ignore", "--stdin", "-z"}, Stdout: "./:!foo/a.out\x00.scratch/café.out\x00"})
	got := gitIgnoredPaths(context.Background(), Deps{GitBin: fake.Bin("git")}, root, []string{":!foo/a.out", ".scratch/café.out", "plain/x.out"})
	if !got[":!foo/a.out"] || !got[".scratch/café.out"] || got["plain/x.out"] {
		t.Fatalf("got %v, want :!foo/a.out and .scratch/café.out only", got)
	}
	calls := fake.CallsTo("git")
	if len(calls) != 1 || calls[0].Stdin != "./:!foo/a.out\x00.scratch/café.out\x00plain/x.out\x00" {
		t.Fatalf("calls = %q, want one call with ./-prefixed colon path on stdin", calls)
	}
}

func TestSpecCheckBriefListsPortedNameCitingFirst(t *testing.T) {
	serial(t)
	t.Setenv("HOME", t.TempDir())
	const heading = "\n## Reference paths not found\n"
	t.Run("two slices, citing slice first", func(t *testing.T) {
		cited := citedFile(t, filepath.Join(t.TempDir(), "graph.py"))
		h := specHarnessRoutes(t, []clitest.Route{
			{Tool: "slicer", Args: []string{"show", "S10"}, Prefix: true, Stdout: citedWhySliceJSON("S10", cited)},
			{Tool: "slicer", Args: []string{"show", "S11"}, Prefix: true, Stdout: leadSliceJSON(t, "S11", "TS11", "Port `graph.py`.", "", [2]string{"Why", "Ported from the reference."})},
		}, nil)
		h.runner.script = func(Request, int) (Result, error) { return Result{Exit: ExitOK, Report: specReport}, nil }
		if _, err := RunSpecCheck(context.Background(), h.deps, specConfig(h, t)); err != nil {
			t.Fatal(err)
		}
		reqs := h.runner.requests()
		if len(reqs) != 1 {
			t.Fatalf("%d requests, want one", len(reqs))
		}
		_, body, _ := strings.Cut(reqs[0].Brief, heading)
		body, _, _ = strings.Cut(body, "\n## ")
		if !strings.Contains(body, "- S11: `graph.py` follows Port") || strings.Contains(body, "S10:") {
			t.Fatalf("want S11 listed and S10 not: %s", body)
		}
	})
}
