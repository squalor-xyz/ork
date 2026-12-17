// SPDX-License-Identifier: GPL-3.0-or-later

package engine

import (
	"context"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/squalor-xyz/ork/internal/clitest"
	"github.com/squalor-xyz/ork/internal/runrec"
)

const (
	wiringBaseA   = "package x\n\nfunc f(a int) int { return a }\n"
	wiringBranchA = "package x\n\nfunc f(a int, names []string) int { return a + len(names) }\n"
	wiringBaseB   = "package x\n\nfunc g() int { return f(1) }\n"
	wiringBranchB = "package x\n\nfunc g() int { return f(1, []string{\"z\"}) }\n"
)

const wiringIntroWant = "A \"Wiring-only revert\" line reverts this file's function bodies to the base, keeps the declarations this slice added to this file, and passes the zero value for each parameter this slice added to a function of the same package, so a test of what the call now passes should fail. It reverts this file only. Add -run NAME before the package to run one test."

const wiringLinePrefix = "  - Wiring-only revert ("

// wiringHarness changes f in internal/x/a.go and its call in internal/x/b.go,
// with branchB as the worktree version of b.go.
func wiringHarness(t *testing.T, branchB string, replies ...clitest.Reply) *harness {
	t.Helper()
	return overlayBaseSourceHarness(t,
		map[string]string{"internal/x/a.go": wiringBranchA, "internal/x/b.go": branchB},
		map[string]string{"internal/x/a.go": wiringBaseA, "internal/x/b.go": wiringBaseB},
		"internal/x/a.go\x00internal/x/b.go\x00", false, replies...)
}

func wiringLineWant(h *harness, tmp, overlay string) string {
	command := "go -C " + ShellWord(h.W) + " test -overlay " + ShellWord(filepath.Join(tmp, overlay)) + " -count=1 ./internal/x"
	return wiringLinePrefix + "zero values passed for the parameters this slice added to `f`): `" + command + "`"
}

// wiringSubLines are the section's indented wiring lines, for failure messages.
func wiringSubLines(body string) []string {
	var lines []string
	for _, line := range strings.Split(body, "\n") {
		if strings.HasPrefix(line, wiringLinePrefix) {
			lines = append(lines, line)
		}
	}
	return lines
}

// wiringSection calls baseOverlaySection directly with the given temp directory.
func wiringSection(t *testing.T, h *harness, tmp string, changed ...string) string {
	t.Helper()
	e := &Engine{d: h.deps, proj: h.proj}
	section := e.baseOverlaySection(context.Background(), runrec.Record{Worktree: h.W}, tmp, branchChangeResult{MergeBase: "base", Paths: changed}, "", nil)
	if section == nil {
		t.Fatal("no Base overlays section")
	}
	return section.Body
}

func checkWiringSource(t *testing.T, file, want string) {
	t.Helper()
	got, err := os.ReadFile(file)
	if err != nil {
		t.Error(err)
		return
	}
	if string(got) != want {
		t.Errorf("wiring source = %q, want %q", got, want)
	}
}

// wiringSource runs wiringRevertSource on b.go, with a.go declaring the changed
// functions.
func wiringSource(t *testing.T, src, base, branch string) (string, []string) {
	t.Helper()
	out, names, err := wiringRevertSource("b.go", []byte(src),
		map[string][]byte{"a.go": []byte(base), "b.go": []byte(src)},
		map[string][]byte{"a.go": []byte(branch), "b.go": []byte(src)})
	if err != nil {
		t.Fatal(err)
	}
	return string(out), names
}

func checkWiringRewrite(t *testing.T, got string, names []string, want string, wantNames ...string) {
	t.Helper()
	if got != want {
		t.Errorf("source = %q, want %q", got, want)
	}
	if !reflect.DeepEqual(names, wantNames) {
		t.Errorf("names = %q, want %q", names, wantNames)
	}
}

func TestWiringRevertSourcePassesTheZeroValue(t *testing.T) {
	// The odd spacing shows that the result is gofmt formatted.
	got, names := wiringSource(t, "package x\n\nfunc g()   { f( 1 ) }\n",
		"package x\n\nfunc f(a int) {}\n",
		"package x\n\nfunc f(a int, names []string) {}\n")
	checkWiringRewrite(t, got, names, "package x\n\nfunc g() { f(1, *new([]string)) }\n", "f")
}

func TestWiringRevertSourceRewritesPositions(t *testing.T) {
	for _, tc := range []struct {
		name, src, base, branch, want string
		wantNames                     []string
	}{
		{"TestWiringRevertSourceHandlesALeadingParameterAndAMethod",
			"package x\n\nfunc g(v *T) {\n\tf(1)\n\tv.m(1)\n}\n",
			"package x\n\ntype T struct{}\n\nfunc f(a int) {}\n\nfunc (t *T) m(a int) {}\n",
			"package x\n\ntype T struct{}\n\nfunc f(ctx string, a int) {}\n\nfunc (t *T) m(a int, b bool) {}\n",
			"package x\n\nfunc g(v *T) {\n\tf(*new(string), 1)\n\tv.m(1, *new(bool))\n}\n", []string{"T.m", "f"}},
		{"TestWiringRevertSourceFillsEveryAddedPosition",
			"package x\n\nfunc g() {\n\tn()\n\tp(p(1, 2), 3)\n}\n",
			"package x\n\nfunc n() {}\n\nfunc p(a, b int) int { return a }\n",
			"package x\n\nfunc n(c int, d string) {}\n\nfunc p(a int, c bool, b int) int { return a }\n",
			"package x\n\nfunc g() {\n\tn(*new(int), *new(string))\n\tp(p(1, *new(bool), 2), *new(bool), 3)\n}\n", []string{"n", "p"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, names := wiringSource(t, tc.src, tc.base, tc.branch)
			checkWiringRewrite(t, got, names, tc.want, tc.wantNames...)
		})
	}
}

func TestWiringRevertSourceAddsTheImportTheTypeNeeds(t *testing.T) {
	got, names := wiringSource(t, "package x\n\nfunc g() { f(1) }\n",
		"package x\n\nfunc f(a int) {}\n",
		"package x\n\nimport \"time\"\n\nfunc f(a int, d time.Duration) {}\n")
	checkWiringRewrite(t, got, names, "package x\n\nimport (\n\t\"time\"\n)\n\nfunc g() { f(1, *new(time.Duration)) }\n", "f")
}

func TestWiringRevertSourceNothingToRewrite(t *testing.T) {
	const call = "package x\n\nfunc g() { f(1) }\n"
	const f = "package x\n\nfunc f(a int) {}\n"
	for _, tc := range []struct{ name, src, base, branch string }{
		{"no added parameter", call, f, "package x\n\nfunc f(a int) { println(a) }\n"},
		{"call has the new count", "package x\n\nfunc g() { f(1, 2) }\n", f, "package x\n\nfunc f(a int, b int) {}\n"},
		{"parameter removed", "package x\n\nfunc g() { f(1, \"s\") }\n", "package x\n\nfunc f(a int, b string) {}\n", "package x\n\nfunc f(a int, c bool, d int) {}\n"},
		{"parameter type changed", call, f, "package x\n\nfunc f(a int64, b int) {}\n"},
		{"parameter renamed", call, f, "package x\n\nfunc f(z int, b int) {}\n"},
		{"result changed", call, f, "package x\n\nfunc f(a int, b int) error { return nil }\n"},
		{"type parameter added", call, f, "package x\n\nfunc f[T any](a int, b int) {}\n"},
		{"added variadic only", call, f, "package x\n\nfunc f(a int, xs ...string) {}\n"},
		{"selector on an imported package", "package x\n\nimport \"strings\"\n\nfunc g() { strings.m(1) }\n", "package x\n\nfunc (T) m(a int) {}\n", "package x\n\nfunc (T) m(a int, b int) {}\n"},
		{"method name shared by two changed methods", "package x\n\nfunc g(v A) { v.m(1) }\n", "package x\n\nfunc (A) m(a int) {}\n\nfunc (B) m(a int) {}\n", "package x\n\nfunc (A) m(a int, b int) {}\n\nfunc (B) m(a int, b int) {}\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			out, names, err := wiringRevertSource("b.go", []byte(tc.src),
				map[string][]byte{"a.go": []byte(tc.base)}, map[string][]byte{"a.go": []byte(tc.branch)})
			if out != nil || names != nil || err != nil {
				t.Errorf("= %q, %q, %v, want nil, nil, nil", out, names, err)
			}
		})
	}
}

func TestWiringRevertSourceKeepsAVariadicTail(t *testing.T) {
	// w gains only a variadic parameter, so it is not among the rewritten names.
	got, names := wiringSource(t, "package x\n\nfunc g() {\n\tv()\n\tv(1)\n\tv(1, 2, 3)\n\tw(1)\n}\n",
		"package x\n\nfunc v(a int, xs ...int) {}\n\nfunc w(a int) {}\n",
		"package x\n\nfunc v(a int, s string, xs ...int) {}\n\nfunc w(a int, xs ...string) {}\n")
	checkWiringRewrite(t, got, names, "package x\n\nfunc g() {\n\tv()\n\tv(1, *new(string))\n\tv(1, *new(string), 2, 3)\n\tw(1)\n}\n", "v")
}

func TestWiringRevertSourceReadsEachDeclaringBranchFile(t *testing.T) {
	// f moves from a.go to c.go, and z.go needs another import.
	src := []byte("package x\n\nfunc g() {\n\tz(1)\n\tf(1)\n}\n")
	out, names, err := wiringRevertSource("b.go", src,
		map[string][]byte{"a.go": []byte("package x\n\nfunc f(a int) {}\n"), "z.go": []byte("package x\n\nfunc z(a int) {}\n")},
		map[string][]byte{
			"c.go": []byte("package x\n\nimport \"time\"\n\nfunc f(a int, d time.Duration) {}\n"),
			"z.go": []byte("package x\n\nimport \"io\"\n\nfunc z(a int, w io.Writer) {}\n"),
		})
	if err != nil {
		t.Fatal(err)
	}
	checkWiringRewrite(t, string(out), names, "package x\n\nimport (\n\t\"io\"\n\t\"time\"\n)\n\nfunc g() {\n\tz(1, *new(io.Writer))\n\tf(1, *new(time.Duration))\n}\n", "f", "z")
}

func TestBaseOverlayListsAWiringRevert(t *testing.T) {
	h := wiringHarness(t, wiringBranchB, clitest.Reply{})
	req, body, _ := overlayVetResult(t, h)
	file := filepath.Join(req.TMPDir, "overlay-2-wiring.json")
	want := wiringLineWant(h, req.TMPDir, "overlay-2-wiring.json")
	_, bEntry, found := strings.Cut(body, "\n- `internal/x/b.go`")
	if !found || !strings.Contains(bEntry, "\n"+want+"\n") {
		t.Errorf("missing wiring line in the b.go entry, wiring lines = %q", wiringSubLines(body))
	}
	if got := strings.Count(body, wiringLinePrefix); got != 1 {
		t.Errorf("wiring lines = %d, want 1", got)
	}
	if got := strings.Count(body, wiringIntroWant); got != 1 {
		t.Errorf("wiring intro listed %d times, want 1", got)
	}
	copied := filepath.Join(req.TMPDir, "wiring", "internal/x/b.go")
	if _, err := os.Stat(file); err != nil {
		t.Fatal(err)
	}
	if got, want := baseOverlayReplace(t, file), map[string]string{wantOverlayKey(h.W, "internal/x/b.go"): copied}; !reflect.DeepEqual(got, want) {
		t.Errorf("wiring Replace = %v, want %v", got, want)
	}
	checkWiringSource(t, copied, "package x\n\nfunc g() int { return f(1, *new([]string)) }\n")
	vets := 0
	for _, call := range baseOverlayReviewerGoCalls(h) {
		if !slices.Contains(call.Args, file) {
			continue
		}
		if call.Args[2] != "vet" {
			t.Errorf("wiring tests ran automatically: %v", call)
		}
		vets++
	}
	if vets != 1 {
		t.Errorf("wiring vets = %d, want 1", vets)
	}
	// One read each by the implementer, reviewer and gate briefs: none added.
	if got := len(h.calls("git", "-C", h.W, "show", "base:internal/x/b.go")); got != 3 {
		t.Errorf("wiring overlay reread the base: %d reads, want 3", got)
	}
}

func TestBaseOverlayWiringRevertThatDoesNotBuild(t *testing.T) {
	plain := wiringHarness(t, wiringBranchB, clitest.Reply{})
	overlayVetResult(t, plain)
	seq := make([]clitest.Reply, len(baseOverlayVetCalls(plain)))
	seq[len(seq)-1] = clitest.Reply{Exit: 1, Stderr: "internal/x/b.go:3:2: undefined: gone"}
	h := wiringHarness(t, wiringBranchB, seq...)
	_, body, _ := overlayVetResult(t, h)
	want := wiringLinePrefix + "zero values passed to `f`): does not build: internal/x/b.go:3:2: undefined: gone."
	if !strings.Contains(body, "\n"+want+"\n") {
		t.Errorf("missing wiring failure, wiring lines = %q", wiringSubLines(body))
	}
	if strings.Contains(body, "overlay-2-wiring.json") || strings.Contains(body, wiringIntroWant) {
		t.Error("failed wiring overlay offered a command or the intro")
	}
	if strings.Contains(body, "Sample of a real `go vet` failure") {
		t.Error("wiring vet supplied the main overlay failure sample")
	}
}

func TestBaseOverlayWiringRevertKeepsNewDeclarations(t *testing.T) {
	h := wiringHarness(t, "package x\n\nconst extra = \"e\"\n\nfunc g() int { return f(1, []string{extra}) }\n", clitest.Reply{})
	req, body, _ := overlayVetResult(t, h)
	if !strings.Contains(body, wiringLineWant(h, req.TMPDir, "overlay-2-wiring.json")) {
		t.Errorf("missing wiring line, wiring lines = %q", wiringSubLines(body))
	}
	checkWiringSource(t, filepath.Join(req.TMPDir, "wiring", "internal/x/b.go"), "package x\n\nfunc g() int { return f(1, *new([]string)) }\n\nconst extra = \"e\"\n")
}

// A change to function bodies only has nothing to rewrite.
//
// ork:passes-on-base
func TestBaseOverlayNoWiringRevertWithoutAnAddedParameter(t *testing.T) {
	h := overlayBaseSourceHarness(t,
		map[string]string{"internal/x/a.go": "package x\n\nfunc f(a int) int { return a + 1 }\n", "internal/x/b.go": "package x\n\nfunc g() int { return f(2) }\n"},
		map[string]string{"internal/x/a.go": wiringBaseA, "internal/x/b.go": wiringBaseB},
		"internal/x/a.go\x00internal/x/b.go\x00", false, clitest.Reply{})
	req, body, _ := overlayVetResult(t, h)
	if strings.Contains(body, "Wiring-only") {
		t.Errorf("body-only change got wiring text: %q", wiringSubLines(body))
	}
	for _, name := range []string{"overlay-1-wiring.json", "overlay-2-wiring.json"} {
		file := filepath.Join(req.TMPDir, name)
		if _, err := os.Stat(file); !os.IsNotExist(err) {
			t.Errorf("unexpected wiring file %s: %v", name, err)
		}
		for _, call := range baseOverlayVetCalls(h) {
			if slices.Contains(call.Args, file) {
				t.Errorf("body-only wiring vet: %v", call)
			}
		}
	}
}

func TestBaseOverlayNoWiringRevertInAnotherPackage(t *testing.T) {
	h := overlayBaseSourceHarness(t,
		map[string]string{"internal/x/a.go": wiringBranchA, "internal/x/b.go": wiringBranchB, "internal/y/c.go": "package y\n\nfunc h() int { return f(2) }\n"},
		map[string]string{"internal/x/a.go": wiringBaseA, "internal/x/b.go": wiringBaseB, "internal/y/c.go": "package y\n\nfunc h() int { return f(1) }\n"},
		"internal/x/a.go\x00internal/x/b.go\x00internal/y/c.go\x00", false, clitest.Reply{})
	tmp := t.TempDir()
	body := wiringSection(t, h, tmp, "internal/x/a.go", "internal/x/b.go", "internal/y/c.go")
	if !strings.Contains(body, wiringLineWant(h, tmp, "overlay-2-wiring.json")) || strings.Count(body, wiringLinePrefix) != 1 {
		t.Errorf("want one wiring line, for internal/x/b.go, got %q", wiringSubLines(body))
	}
	if _, err := os.Stat(filepath.Join(tmp, "overlay-3-wiring.json")); !os.IsNotExist(err) {
		t.Errorf("a call in another package was rewritten: %v", err)
	}
}

func TestBaseOverlayNoWiringRevertWhenTheAPIMergeFails(t *testing.T) {
	// b.go adds an implicit constant to a base group, which apiKeptSource
	// cannot extract; c.go has the same call and no such constant.
	h := overlayBaseSourceHarness(t,
		map[string]string{"internal/x/a.go": wiringBranchA, "internal/x/b.go": "package x\n\nconst (\n\tfirst = iota\n\tsecond\n)\n\nfunc g() int { return f(1, nil) }\n", "internal/x/c.go": "package x\n\nfunc h() int { return f(1, nil) }\n"},
		map[string]string{"internal/x/a.go": wiringBaseA, "internal/x/b.go": "package x\n\nconst (\n\tfirst = iota\n)\n\nfunc g() int { return f(1) }\n", "internal/x/c.go": "package x\n\nfunc h() int { return f(1) }\n"},
		"internal/x/a.go\x00internal/x/b.go\x00internal/x/c.go\x00", false, clitest.Reply{})
	tmp := t.TempDir()
	body := wiringSection(t, h, tmp, "internal/x/a.go", "internal/x/b.go", "internal/x/c.go")
	if !strings.Contains(body, wiringLineWant(h, tmp, "overlay-3-wiring.json")) || strings.Count(body, wiringLinePrefix) != 1 {
		t.Errorf("want one wiring line, for internal/x/c.go, got %q", wiringSubLines(body))
	}
	if _, err := os.Stat(filepath.Join(tmp, "overlay-2-wiring.json")); !os.IsNotExist(err) {
		t.Errorf("wiring overlay for a file whose API merge failed: %v", err)
	}
}

func TestBaseOverlayWiringRevertWriteFailureOmitsTheLine(t *testing.T) {
	for _, blocked := range []string{"", "wiring", "overlay-2-wiring.json"} {
		t.Run("blocked "+blocked, func(t *testing.T) {
			h := wiringHarness(t, wiringBranchB, clitest.Reply{})
			tmp := t.TempDir()
			// A file where a directory is needed, or the reverse, fails the write.
			switch blocked {
			case "wiring":
				if err := os.WriteFile(filepath.Join(tmp, blocked), nil, 0o600); err != nil {
					t.Fatal(err)
				}
			case "overlay-2-wiring.json":
				if err := os.Mkdir(filepath.Join(tmp, blocked), 0o700); err != nil {
					t.Fatal(err)
				}
			}
			body := wiringSection(t, h, tmp, "internal/x/a.go", "internal/x/b.go")
			want := 0
			if blocked == "" {
				want = 1
			}
			if got := strings.Count(body, wiringLinePrefix); got != want {
				t.Errorf("wiring lines = %d, want %d", got, want)
			}
			if got := strings.Count(body, wiringIntroWant); got != want {
				t.Errorf("wiring intro = %d, want %d", got, want)
			}
		})
	}
}

func TestBaseOverlayWiringRevertForAMovedFunction(t *testing.T) {
	// f moves from a.go to the new file c.go as it gains the parameter.
	h := overlayBaseSourceHarness(t,
		map[string]string{"internal/x/a.go": "package x\n", "internal/x/b.go": wiringBranchB, "internal/x/c.go": wiringBranchA},
		map[string]string{"internal/x/a.go": wiringBaseA, "internal/x/b.go": wiringBaseB, "internal/x/c.go": overlayBaseAbsent},
		"internal/x/a.go\x00internal/x/b.go\x00internal/x/c.go\x00", false, clitest.Reply{})
	tmp := t.TempDir()
	body := wiringSection(t, h, tmp, "internal/x/a.go", "internal/x/b.go", "internal/x/c.go")
	// c.go is new, so it is overlay-1 and b.go is overlay-3.
	if !strings.Contains(body, wiringLineWant(h, tmp, "overlay-3-wiring.json")) {
		t.Errorf("missing wiring line for a moved function, wiring lines = %q", wiringSubLines(body))
	}
}
