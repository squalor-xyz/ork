// SPDX-License-Identifier: GPL-3.0-or-later

package engine

import (
	"context"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/squalor-xyz/ork/internal/clitest"
)

// writeStructFieldFixture writes the package source of S1029's tests under
// root: VendorOut with two tagged fields and a value method in source.go, and
// a pointer method, a struct with an embedded field and a named string type in
// extra.go.
func writeStructFieldFixture(t *testing.T, root string) {
	t.Helper()
	writePinnedFile(t, root, "internal/source/source.go", "package source\n\ntype VendorOut struct {\n\tVendor string `json:\"vendor\"`\n\tReason string `json:\"reason,omitempty\"`\n}\n\nfunc (v VendorOut) Label() string { return v.Vendor }\n")
	writePinnedFile(t, root, "internal/source/extra.go", "package source\n\nfunc (v *VendorOut) Key() string { return v.Reason }\n\ntype Wrap struct {\n\tVendorOut\n\tN int\n}\n\ntype Name string\n")
	writePinnedFile(t, root, "internal/source/bad.go", "package source\nfunc Broken(\n")
	writePinnedFile(t, root, "internal/source/generic.go", "package source\n\ntype Box[T any] struct {\n\tA T\n}\n")
}

func structFieldFinding(span, field string) string {
	return "- `" + span + "`: struct `VendorOut` in `internal/source/source.go` has no field or json name `" + field + "` (fields: Vendor, Reason); name an existing field, or say in Implement that this slice adds it."
}

func TestStructFieldFindings(t *testing.T) {
	base := t.TempDir()
	root := filepath.Join(base, "proj")
	writeStructFieldFixture(t, root)
	writeStructFieldFixture(t, filepath.Join(base, "internal"))
	writePinnedFile(t, root, "internal/broken/broken.go", "package broken\ntype VendorOut struct {\n")
	const files = "- `internal/source/source.go`"
	owner := []string{structFieldFinding("VendorOut.Owner", "Owner")}
	cases := []struct {
		name     string
		sections [][2]string
		want     []string
	}{
		{name: "implement", sections: [][2]string{{"Files", files}, {"Implement", "1. set `VendorOut.Owner`."}}, want: owner},
		{name: "why", sections: [][2]string{{"Files", files}, {"Why", "It names `VendorOut.Owner`."}}, want: owner},
		{name: "failing tests", sections: [][2]string{{"Files", files}, {"Failing tests", "- `VendorOut.Owner` is set."}}, want: owner},
		{name: "check", sections: [][2]string{{"Files", files}, {"Check", "- `VendorOut.Owner` holds x."}}, want: owner},
		{name: "same span twice", sections: [][2]string{{"Files", files}, {"Why", "`VendorOut.Owner`"}, {"Implement", "1. set `VendorOut.Owner` and `VendorOut.Owner`."}}, want: owner},
		{name: "go field", sections: [][2]string{{"Files", files}, {"Implement", "1. set `VendorOut.Reason`."}}},
		{name: "json name", sections: [][2]string{{"Files", files}, {"Implement", "1. set `VendorOut.reason`."}}},
		{name: "value method", sections: [][2]string{{"Files", files}, {"Implement", "1. call `VendorOut.Label`."}}},
		{name: "pointer method in another file", sections: [][2]string{{"Files", files}, {"Implement", "1. call `VendorOut.Key`."}}},
		{name: "prose", sections: [][2]string{{"Files", files}, {"Implement", "1. set the owner field of VendorOut."}}},
		{name: "no such type", sections: [][2]string{{"Files", files}, {"Implement", "1. set `Other.Owner`."}}},
		{name: "not a struct", sections: [][2]string{{"Files", "- `internal/source/extra.go`"}, {"Implement", "1. set `Name.Owner`."}}},
		{name: "embedded field", sections: [][2]string{{"Files", "- `internal/source/extra.go`"}, {"Implement", "1. set `Wrap.Owner`."}}},
		{name: "line anchor", sections: [][2]string{{"Files", "- `internal/source/source.go:343-348`"}, {"Implement", "1. set `VendorOut.Owner`."}}, want: owner},
		{name: "file not listed", sections: [][2]string{{"Files", "- `internal/other/x.go`"}, {"Implement", "1. set `VendorOut.Owner`."}}},
		{name: "new file missing", sections: [][2]string{{"Files", "- `internal/source/new.go` (new)"}, {"Implement", "1. set `VendorOut.Owner`."}}},
		{name: "file does not parse", sections: [][2]string{{"Files", "- `internal/broken/broken.go`"}, {"Implement", "1. set `VendorOut.Owner`."}}},
		{name: "outside root", sections: [][2]string{{"Files", "- `../internal/internal/source/source.go`"}, {"Implement", "1. set `VendorOut.Owner`."}}},
		{name: "package qualified", sections: [][2]string{{"Files", files}, {"Implement", "1. read `source.VendorOut`."}}},
		{name: "go file name", sections: [][2]string{{"Files", files}, {"Implement", "1. edit `VendorOut.go`."}}},
		{name: "go file name and unknown field", sections: [][2]string{{"Files", files}, {"Implement", "1. edit `VendorOut.go` and set `VendorOut.Owner`."}}, want: owner},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := structFieldFindings(root, sectionsSliceJSON(t, "S1", c.sections...)); !reflect.DeepEqual(got, c.want) {
				t.Fatalf("got %q\nwant %q", got, c.want)
			}
		})
	}
}

// TestStructFieldFindingsUnion checks that a struct declared in two Files
// paths unions their fields.
func TestStructFieldFindingsUnion(t *testing.T) {
	root := t.TempDir()
	writePinnedFile(t, root, "a/a.go", "package a\ntype T struct {\n\tA int\n}\n")
	writePinnedFile(t, root, "b/b.go", "package b\ntype T struct {\n\tB int `json:\"bee\"`\n\tC int `json:\"-\"`\n}\n")
	raw := sectionsSliceJSON(t, "S1", [2]string{"Files", "- `a/a.go`\n- `b/b.go`"}, [2]string{"Implement", "`T.A` `T.B` `T.bee` `T.D`"})
	want := []string{"- `T.D`: struct `T` in `a/a.go` has no field or json name `D` (fields: A, B, C); name an existing field, or say in Implement that this slice adds it."}
	if got := structFieldFindings(root, raw); !reflect.DeepEqual(got, want) {
		t.Fatalf("got %q\nwant %q", got, want)
	}
}

// TestStructFieldFindingsGenericReceivers checks that a method on a generic
// struct, with one or two type parameters, counts as a name of the struct.
func TestStructFieldFindingsGenericReceivers(t *testing.T) {
	root := t.TempDir()
	writePinnedFile(t, root, "g/g.go", "package g\ntype G[T any] struct {\n\tA T\n}\nfunc (g *G[T]) One() {}\ntype H[K comparable, V any] struct {\n\tM map[K]V\n}\nfunc (h H[K, V]) Two() {}\n")
	raw := sectionsSliceJSON(t, "S1", [2]string{"Files", "- `g/g.go`"}, [2]string{"Implement", "`G.One` `H.Two` `G.Two`"})
	want := []string{"- `G.Two`: struct `G` in `g/g.go` has no field or json name `Two` (fields: A); name an existing field, or say in Implement that this slice adds it."}
	if got := structFieldFindings(root, raw); !reflect.DeepEqual(got, want) {
		t.Fatalf("got %q\nwant %q", got, want)
	}
}

// TestStructFieldFindingsImplementDeclaresMethod checks that a method
// declared in Implement counts as a name of its receiver type.
func TestStructFieldFindingsImplementDeclaresMethod(t *testing.T) {
	root := t.TempDir()
	writeStructFieldFixture(t, root)
	const files = "- `internal/source/source.go`"
	owner := []string{structFieldFinding("VendorOut.Owner", "Owner")}
	cases := []struct {
		name     string
		sections [][2]string
		want     []string
	}{
		{name: "pointer receiver", sections: [][2]string{{"Files", files}, {"Implement", "1. set `VendorOut.Owner` by adding `func (v *VendorOut) Owner() string`."}}},
		{name: "value receiver", sections: [][2]string{{"Files", files}, {"Implement", "1. set `VendorOut.Owner` by adding `func (v VendorOut) Owner()`."}}},
		{name: "unnamed receiver", sections: [][2]string{{"Files", files}, {"Implement", "1. set `VendorOut.Owner` by adding `func (*VendorOut) Owner()`."}}},
		{name: "generic receiver", sections: [][2]string{{"Files", files}, {"Implement", "1. set `VendorOut.Owner` by adding `func (v *VendorOut[T]) Owner()`."}}},
		{name: "fenced code block", sections: [][2]string{{"Files", files}, {"Implement", "1. set `VendorOut.Owner`:\n```go\nfunc (v *VendorOut) Owner() string { return \"\" }\n```"}}},
		{name: "span in why", sections: [][2]string{{"Files", files}, {"Why", "It names `VendorOut.Owner`."}, {"Implement", "1. add `func (v *VendorOut) Owner() string`."}}},
		{name: "declaration only in why", sections: [][2]string{{"Files", files}, {"Why", "It names `VendorOut.Owner` via `func (v *VendorOut) Owner() string`."}, {"Implement", "1. set `VendorOut.Owner`."}}, want: owner},
		{name: "other type", sections: [][2]string{{"Files", files}, {"Implement", "1. set `VendorOut.Owner` by adding `func (w *Wrap) Owner()`."}}, want: owner},
		{name: "other method", sections: [][2]string{{"Files", files}, {"Implement", "1. set `VendorOut.Owner` by adding `func (v VendorOut) Owners()`."}}, want: owner},
		{name: "plain function", sections: [][2]string{{"Files", files}, {"Implement", "1. set `VendorOut.Owner` by adding `func Owner()`."}}, want: owner},
		{name: "function type", sections: [][2]string{{"Files", files}, {"Implement", "1. set `VendorOut.Owner` via `type Callback func(VendorOut[int]) Owner`."}}, want: owner},
		{name: "generic receiver on generic struct", sections: [][2]string{{"Files", "- `internal/source/generic.go`"}, {"Implement", "1. set `Box.Owner` by adding `func (v *Box[T]) Owner()`."}}},
		{name: "generic receiver spaced bracket", sections: [][2]string{{"Files", "- `internal/source/generic.go`"}, {"Implement", "1. set `Box.Owner` by adding `func (v *Box [T]) Owner()`."}}},
		{name: "unicode method name", sections: [][2]string{{"Files", "- `internal/source/generic.go`"}, {"Implement", "1. set `Box.Owner` by adding `func (v *Box[T]) Owneré() {}`."}}, want: []string{"- `Box.Owner`: struct `Box` in `internal/source/generic.go` has no field or json name `Owner` (fields: A); name an existing field, or say in Implement that this slice adds it."}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := structFieldFindings(root, sectionsSliceJSON(t, "S1", c.sections...)); !reflect.DeepEqual(got, c.want) {
				t.Fatalf("got %q\nwant %q", got, c.want)
			}
		})
	}
}

func TestStructFieldSection(t *testing.T) {
	const advice = "Each span above names a field that the struct in Files does not declare, by Go name or json name. For each one that is a mistake, write a `Finding:` line after the slice's `Ready`. This list is advisory: a field the slice itself adds is fine."
	for _, findings := range []map[string][]string{{}, {"S1": nil}} {
		if got := structFieldSection(findings); got != nil {
			t.Fatalf("got %+v, want nil", got)
		}
	}
	want := &BriefSection{Title: "Struct field names", Body: "- S1: y\n- S2: x\n\n" + advice}
	if got := structFieldSection(map[string][]string{"S2": {"- x"}, "S1": {"- y"}}); !reflect.DeepEqual(got, want) {
		t.Fatalf("got %+v\nwant %+v", got, want)
	}
}

func structFieldSpecCheckBrief(t *testing.T, implement string) string {
	t.Helper()
	h := newHarness(t, func(o *harnessOpts) {
		o.routesFor = func(P, W string) []clitest.Route {
			writeStructFieldFixture(t, P)
			return []clitest.Route{
				{Tool: "git", Args: []string{"-C", P, "rev-parse", "HEAD"}, Stdout: "abc"},
				{Tool: "git", Args: []string{"-C", P, "rev-parse", "--show-prefix"}},
				{Tool: "git", Args: []string{"-C", P, "status", "--porcelain"}, Prefix: true},
				{Tool: "slicer", Args: []string{"log"}, Prefix: true, Stdout: `[]`},
				{Tool: "slicer", Args: []string{"show", "S10"}, Prefix: true, Stdout: sectionsSliceJSON(t, "S10", [2]string{"Files", "- `internal/source/source.go`"}, [2]string{"Implement", implement})},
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
	return brief
}

func TestSpecCheckBriefListsStructFieldNames(t *testing.T) {
	t.Run("unknown field", func(t *testing.T) {
		brief := structFieldSpecCheckBrief(t, "1. set `VendorOut.Owner`.")
		_, body, found := strings.Cut(brief, "\n## Struct field names\n")
		if !found {
			t.Fatalf("no Struct field names section:\n%s", brief)
		}
		body, _, _ = strings.Cut(body, "\n## ")
		if !strings.Contains(body, "- S10: ") || !strings.Contains(body, "`VendorOut.Owner`") {
			t.Errorf("missing finding: %s", body)
		}
	})
	t.Run("known field", func(t *testing.T) {
		brief := structFieldSpecCheckBrief(t, "1. set `VendorOut.Reason`.")
		if strings.Contains(brief, "Struct field names") {
			t.Error("known field got a Struct field names section")
		}
	})
}
