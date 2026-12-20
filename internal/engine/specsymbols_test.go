// SPDX-License-Identifier: GPL-3.0-or-later

package engine

import (
	"strings"
	"testing"
)

// symbolCaseStore defines the other-case names the cases call: a function, a
// method, a type, a package-level var and const, and Func for the keyword case.
const symbolCaseStore = `package pkg

func roleTempRoot(run string) string { return run }

type Store struct{}

func (s *Store) render() {}

type Other struct{}

func (o Other) render() {}

type scanner struct{}

var limit = 1

const mode = 2

func Func() {}
`

// TestSpecSymbolCaseNote: a backticked call whose name the worktree defines only
// with other letter case gives the Spec symbol case note, once per name. The
// note is empty for a spelling that exists, a name with no definition, and the
// other cases the spec's rules leave out.
func TestSpecSymbolCaseNote(t *testing.T) {
	for _, tc := range []struct {
		name                     string
		filesBody, failing, impl string
		extra                    map[string]string
		// want lists substrings the note holds, in order; none means the note is empty.
		want []string
		// once lists substrings the note holds exactly once.
		once []string
	}{
		{name: "implement call", impl: "Call `RoleTempRoot(run)/refs` from the runner.",
			want: []string{"Spec symbol case:", "`RoleTempRoot`", "`pkg/store.go`", "`roleTempRoot`"}},
		{name: "files section call", filesBody: "- `pkg/store.go`, helper `RoleTempRoot(run)`.",
			want: []string{"`RoleTempRoot`", "`roleTempRoot`"}},
		{name: "failing tests call", failing: "- `TestRoot` calls `RoleTempRoot(run)`.",
			want: []string{"`RoleTempRoot`", "`roleTempRoot`"}},
		{name: "qualified call", impl: "Call `runrec.RoleTempRoot(x)`.",
			want: []string{"`RoleTempRoot`", "`roleTempRoot`"}},
		{name: "nested call", impl: "Write `filepath.Join(RoleTempRoot(x), y)`.",
			want: []string{"`RoleTempRoot`"}},
		{name: "method type var and const", impl: "Call `Render(x)`, `Scanner(x)`, `Limit(x)` and `Mode(x)`.",
			want: []string{"`Render`", "`render`", "`Scanner`", "`scanner`", "`Limit`", "`limit`", "`Mode`", "`mode`"}},
		{name: "name on several lines once", filesBody: "- `pkg/store.go` calls `RoleTempRoot(run)`.", impl: "Call `RoleTempRoot(run)` and `RoleTempRoot(x)`.",
			want: []string{"`RoleTempRoot`"}, once: []string{"`RoleTempRoot`"}},
		{name: "same name on two methods once", impl: "Call `Render(x)`.",
			want: []string{"`render`"}, once: []string{"`pkg/store.go`"}},
		{name: "spelled as defined", impl: "Call `roleTempRoot(run)`."},
		{name: "no definition in any case", impl: "Call `MissingName(run)`."},
		{name: "exact spelling is an identifier elsewhere", impl: "Call `strings.Join(a, b)`.",
			extra: map[string]string{"pkg/util.go": "package pkg\n\nimport \"strings\"\n\nfunc join(a ...string) string { return strings.Join(a, \"\") }\n"}},
		{name: "name outside backticks", impl: "Call RoleTempRoot(run) from the runner."},
		{name: "name not followed by parenthesis", impl: "Use `RoleTempRoot` as the root."},
		{name: "go keyword", impl: "Start `func(x)` for each run."},
		{name: "only definition under testdata", impl: "Call `TempDir(x)`.",
			extra: map[string]string{"pkg/testdata/gen.go": "package gen\n\nfunc tempDir() {}\n"}},
		{name: "only definition under worktrees", impl: "Call `WorkTree(x)`.",
			extra: map[string]string{".worktrees/x/x.go": "package x\n\nfunc worktree() {}\n"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			files := map[string]string{"pkg/store.go": symbolCaseStore}
			for name, body := range tc.extra {
				files[name] = body
			}
			root := writeTestdataTree(t, files)
			note := specSymbolNote(root, sectionsSliceJSON(t, "S04",
				[2]string{"Files", tc.filesBody}, [2]string{"Failing tests", tc.failing}, [2]string{"Implement", tc.impl}))
			if len(tc.want) == 0 {
				if note != "" {
					t.Errorf("note = %q, want none", note)
				}
				return
			}
			if !strings.HasPrefix(note, "Spec symbol case:") {
				t.Fatalf("note does not start with Spec symbol case::\n%s", note)
			}
			pos := 0
			for _, w := range tc.want {
				i := strings.Index(note[pos:], w)
				if i < 0 {
					t.Fatalf("note lacks %q in order:\n%s", w, note)
				}
				pos += i + len(w)
			}
			for _, w := range tc.once {
				if n := strings.Count(note, w); n != 1 {
					t.Errorf("note holds %q %d times, want once:\n%s", w, n, note)
				}
			}
		})
	}
}

// TestBriefFilesResolutionFlagsSymbolCase: the implementer and part briefs hold
// the Spec symbol case paragraph under Files resolution for a call spelled in
// other letter case than its only definition, and the reviewer brief does not.
func TestBriefFilesResolutionFlagsSymbolCase(t *testing.T) {
	const para = "Spec symbol case: the spec spells `RoleTempRoot`, and `pkg/store.go` defines `roleTempRoot`."
	root := writeTestdataTree(t, map[string]string{"pkg/store.go": symbolCaseStore})
	sliceJSON := sectionsSliceJSON(t, "S04", [2]string{"Files", "- `pkg/store.go`"}, [2]string{"Implement", "1. Call `RoleTempRoot(run)`."})
	for _, role := range []string{RoleImplementer, RolePart} {
		in := baseBrief()
		in.Role = role
		in.Worktree = root
		in.SliceJSON = sliceJSON
		brief, err := BuildBrief(in)
		if err != nil {
			t.Fatal(err)
		}
		if sec := filesResolutionSection(t, brief); !strings.Contains(sec, para) {
			t.Errorf("%s Files resolution lacks the Spec symbol case paragraph:\n%s", role, sec)
		}
	}
	rev := baseBrief()
	rev.Role = RoleReviewer
	rev.Worktree = root
	rev.SliceJSON = sliceJSON
	brief, err := BuildBrief(rev)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(brief, "Spec symbol case:") {
		t.Errorf("reviewer brief holds the Spec symbol case paragraph:\n%s", brief)
	}
}
