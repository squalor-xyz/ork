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

const replySequenceFixture = `package p
func seqRoute() clitest.Route {
 return clitest.Route{Tool: "git", Args: []string{"-C", W, "status", "--porcelain"}, Seq: []clitest.Reply{{}, {}}}
}
func prefixRoute() clitest.Route {
 return clitest.Route{Tool: "git", Args: []string{"-C", W, "status"}, Prefix: true, Seq: []clitest.Reply{{}}}
}
func plainRoute() clitest.Route {
 return clitest.Route{Tool: "git", Args: []string{"-C", W, "status", "--porcelain"}}
}
func otherRoute() clitest.Route {
 return clitest.Route{Tool: "git", Args: []string{"-C", W, "diff"}, Seq: []clitest.Reply{{}}}
}
`

func writeReplySequenceFixture(t *testing.T, root string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Join(root, "p"), 0o755); err != nil {
		t.Fatal(err)
	}
	for path, body := range map[string]string{"a.go": "package p\n", "a_test.go": replySequenceFixture} {
		if err := os.WriteFile(filepath.Join(root, "p", path), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

func TestReplySequenceFindings(t *testing.T) {
	root := t.TempDir()
	writeReplySequenceFixture(t, root)
	want := []string{
		"- `p/a_test.go:3` (`seqRoute`) routes `git -C W status --porcelain` with a fixed sequence of replies (Seq); it answers `git status --porcelain` that Implement names, so one more call to that command shifts the reply each later call gets.",
		"- `p/a_test.go:6` (`prefixRoute`) routes `git -C W status` (Prefix, so it matches any call that starts with those words) with a fixed sequence of replies (Seq); it answers `git status --porcelain` that Implement names, so one more call to that command shifts the reply each later call gets.",
	}
	cases := []struct {
		name, files, implement string
		want                   []string
	}{
		{"matches", "- `p/a.go:1`", "4. Call `git -C W status --porcelain` once more.", want},
		{"listed", "- `p/a.go`\n- `p/a_test.go:3-12`", "Call `git -C W status --porcelain`.", nil},
		{"other command", "- `p/a.go`", "Run `git -C W log` first.", nil},
		{"no backticks", "- `p/a.go`", "Run git status.", nil},
		{"duplicate Files", "- `p/a.go:1`\n- `p/a.go:1`", "4. Call `git -C W status --porcelain` once more.", want},
		{"duplicate commands", "- `p/a.go:1`", "4. Call `git -C W status --porcelain` and `git status --porcelain` once more.", want},
		{"invalid commands", "- `p/a.go`", "`Git status` `git` `git PATH` `git -C W`", nil},
		{"nonlocal or non-Go", "- `../p/a.go`\n- `/p/a.go`\n- `p/a.txt`", "Call `git status --porcelain`.", nil},
		{"test-only Files", "- `p/b_test.go`", "Call `git -C W status --porcelain`.", nil},
		{"product file in another directory", "- `p/b_test.go`\n- `q/b.go`", "Call `git -C W status --porcelain`.", want},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			raw := sectionsSliceJSON(t, "S1", [2]string{"Files", c.files}, [2]string{"Implement", c.implement})
			if got := replySequenceFindings(root, raw); !reflect.DeepEqual(got, c.want) {
				t.Fatalf("got %q\nwant %q", got, c.want)
			}
		})
	}
	if err := os.WriteFile(filepath.Join(root, "p/a_test.go"), []byte("not Go"), 0o644); err != nil {
		t.Fatal(err)
	}
	raw := sectionsSliceJSON(t, "S1", [2]string{"Files", "- `p/a.go`"}, [2]string{"Implement", "Call `git status --porcelain`."})
	if got := replySequenceFindings(root, raw); got != nil {
		t.Fatalf("unparsable file: %q", got)
	}
}

func TestReplySequenceFindingsAddedCallsLine(t *testing.T) {
	root := t.TempDir()
	writeReplySequenceFixture(t, root)
	other := []string{"- `p/a_test.go:12` (`otherRoute`) routes `git -C W diff` with a fixed sequence of replies (Seq); it answers `git diff` that Implement names, so one more call to that command shifts the reply each later call gets."}
	all := []string{
		"- `p/a_test.go:3` (`seqRoute`) routes `git -C W status --porcelain` with a fixed sequence of replies (Seq); it answers `git status --porcelain` that Implement names, so one more call to that command shifts the reply each later call gets.",
		"- `p/a_test.go:6` (`prefixRoute`) routes `git -C W status` (Prefix, so it matches any call that starts with those words) with a fixed sequence of replies (Seq); it answers `git status --porcelain` that Implement names, so one more call to that command shifts the reply each later call gets.",
	}
	cases := []struct {
		name, implement string
		want            []string
	}{
		{"declared diff only", "Call `git -C W status --porcelain`.\nAdded calls: `git diff`", other},
		{"declared none", "Call `git -C W status --porcelain`.\nAdded calls: none", nil},
		{"declared none period", "Call `git -C W status --porcelain`.\nAdded calls: none.", nil},
		{"declared no backticks", "Call `git -C W status --porcelain`.\nAdded calls: git status", all},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			raw := sectionsSliceJSON(t, "S1", [2]string{"Files", "- `p/a.go`"}, [2]string{"Implement", c.implement})
			if got := replySequenceFindings(root, raw); !reflect.DeepEqual(got, c.want) {
				t.Fatalf("got %q\nwant %q", got, c.want)
			}
		})
	}
}

func TestReplySequenceCommandsCountsDeclaredGoTest(t *testing.T) {
	raw := sectionsSliceJSON(t, "S1", [2]string{"Implement", "Added calls: `go -C W test ./x`"})
	want := []replySequenceCommand{{"go", []string{"test", "./x"}}}
	if got := replySequenceCommands(raw); !reflect.DeepEqual(got, want) {
		t.Fatalf("got %+v\nwant %+v", got, want)
	}
}

func TestReplySequenceCommandsSkipsGoldenUpdate(t *testing.T) {
	raw := sectionsSliceJSON(t, "S1", [2]string{"Implement", "Run `go test ./internal/cli -update`, then `go -C W test ./internal/cli -run TestX`."})
	if got := replySequenceCommands(raw); got != nil {
		t.Fatalf("go test spans: got %+v", got)
	}
	raw = sectionsSliceJSON(t, "S1", [2]string{"Implement", "Run `go test ./internal/cli -update=true`."})
	if got := replySequenceCommands(raw); got != nil {
		t.Fatalf("-update=true: got %+v", got)
	}
	raw = sectionsSliceJSON(t, "S1", [2]string{"Implement", "Run `go vet ./...` and `go -C W test ./x`."})
	if got := replySequenceCommands(raw); got != nil {
		t.Fatalf("go vet and go test: got %+v", got)
	}
	raw = sectionsSliceJSON(t, "S1", [2]string{"Implement", "Run `go build ./cmd/ork`."})
	want := []replySequenceCommand{{"go", []string{"build", "./cmd/ork"}}}
	if got := replySequenceCommands(raw); !reflect.DeepEqual(got, want) {
		t.Fatalf("go build: got %+v\nwant %+v", got, want)
	}
}

func TestReplySequenceCommandsSkipsErrorPrefix(t *testing.T) {
	cases := []struct {
		name      string
		implement string
		want      []replySequenceCommand
	}{
		{"error prefix colon", "Set Err to `slicer note in NAME: ...`.", nil},
		{"error prefix bare", "The error starts `slicer note in NAME`.", nil},
		{"percent placeholder", "Return `adj list in %s: %w`.", nil},
		{"real and error prefix", "Call `slicer note ITEM`, and on failure report `slicer note in NAME: ...`.", []replySequenceCommand{{"slicer", []string{"note"}}}},
		{"lowercase after in", "Run `slicer find in progress`.", []replySequenceCommand{{"slicer", []string{"find", "in", "progress"}}}},
		{"declared not filtered", "Added calls: `slicer note in NAME`", []replySequenceCommand{{"slicer", []string{"note", "in"}}}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			raw := sectionsSliceJSON(t, "S1", [2]string{"Implement", c.implement})
			if got := replySequenceCommands(raw); !reflect.DeepEqual(got, c.want) {
				t.Fatalf("got %+v\nwant %+v", got, c.want)
			}
		})
	}
}

func TestReplySequenceFindingsListsHelperUsers(t *testing.T) {
	root := t.TempDir()
	files := map[string]string{
		"p/a.go": "package p\n",
		"p/h_test.go": `package p
func withStat() clitest.Route {
 _ = clitest.Route{Tool: "git", Args: []string{"-C", W, "diff", "--stat", "HEAD"}, Seq: []clitest.Reply{{}}}
 return clitest.Route{Tool: "git", Args: []string{"-C", W, "diff", "--stat", "HEAD"}, Seq: []clitest.Reply{{}}}
}
func TestStatRoute(t *testing.T) {
 _ = clitest.Route{Tool: "git", Args: []string{"-C", W, "diff", "--stat", "HEAD"}, Seq: []clitest.Reply{{}}}
}
`,
		"p/u_test.go": "package p\nfunc TestUse(t *testing.T) {\n withStat()\n}\n",
		"p/v_test.go": "package p\nfunc TestOther(t *testing.T) {\n withStatAll()\n TestStatRoute(t)\n}\n",
		"q/b.go":      "package q\n",
		"q/w_test.go": "package q\nfunc TestW(t *testing.T) {\n withStat()\n}\n",
	}
	for path, body := range files {
		full := filepath.Join(root, path)
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	const implement = "Run `git diff --stat HEAD`."
	want := []string{"- `p/u_test.go` calls `withStat` (`p/h_test.go:3`), which routes `git -C W diff --stat HEAD` with a fixed sequence of replies (Seq); it answers `git diff --stat` that Implement names, so one more call to that command shifts the reply each later call gets."}
	raw := sectionsSliceJSON(t, "S1", [2]string{"Files", "- `p/a.go`\n- `p/h_test.go`\n- `q/b.go`"}, [2]string{"Implement", implement})
	if got := replySequenceFindings(root, raw); !reflect.DeepEqual(got, want) {
		t.Fatalf("got %q\nwant %q", got, want)
	}
	raw = sectionsSliceJSON(t, "S1", [2]string{"Files", "- `p/a.go`\n- `p/h_test.go`\n- `p/u_test.go`\n- `q/b.go`"}, [2]string{"Implement", implement})
	if got := replySequenceFindings(root, raw); got != nil {
		t.Fatalf("user listed in Files: %q", got)
	}
}

func TestReplySequenceFindingsSortsHelperUses(t *testing.T) {
	root := t.TempDir()
	files := map[string]string{
		"p/a.go": "package p\n",
		"p/h_test.go": `package p
func withStat() clitest.Route {
 return clitest.Route{Tool: "git", Args: []string{"-C", W, "diff", "--stat", "HEAD"}, Seq: []clitest.Reply{{}}}
}
func withStatB() clitest.Route {
 return clitest.Route{Tool: "git", Args: []string{"-C", W, "diff", "--stat", "HEAD"}, Seq: []clitest.Reply{{}}}
}
`,
		"p/u_test.go":  "package p\nfunc TestUse(t *testing.T) {\n withStat()\n}\n",
		"p/a2_test.go": "package p\nfunc TestA(t *testing.T) {\n withStatB()\n}\n",
		"p/b_test.go":  "package p\nfunc TestB(t *testing.T) {\n _ = clitest.Route{Tool: \"git\", Args: []string{\"-C\", W, \"diff\", \"--stat\", \"HEAD\"}, Seq: []clitest.Reply{{}}}\n}\n",
	}
	for path, body := range files {
		full := filepath.Join(root, path)
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	raw := sectionsSliceJSON(t, "S1", [2]string{"Files", "- `p/a.go`\n- `p/h_test.go`"}, [2]string{"Implement", "Run `git diff --stat HEAD`."})
	want := []string{
		"- `p/b_test.go:3` (`TestB`) routes `git -C W diff --stat HEAD` with a fixed sequence of replies (Seq); it answers `git diff --stat` that Implement names, so one more call to that command shifts the reply each later call gets.",
		"- `p/a2_test.go` calls `withStatB` (`p/h_test.go:6`), which routes `git -C W diff --stat HEAD` with a fixed sequence of replies (Seq); it answers `git diff --stat` that Implement names, so one more call to that command shifts the reply each later call gets.",
		"- `p/u_test.go` calls `withStat` (`p/h_test.go:3`), which routes `git -C W diff --stat HEAD` with a fixed sequence of replies (Seq); it answers `git diff --stat` that Implement names, so one more call to that command shifts the reply each later call gets.",
	}
	if got := replySequenceFindings(root, raw); !reflect.DeepEqual(got, want) {
		t.Fatalf("got %q\nwant %q", got, want)
	}
}

const replySequenceAdvice = "These test routes answer a command that the slice's Implement names with a fixed sequence of replies, so a slice that adds a call to that command shifts the replies and can turn the tests red. For each line above where the slice adds such a call, write a Finding: line after the slice's Ready: add the test file to Files and say in Implement how its replies change. Before you write a Finding for a line, confirm that the listed test can reach the new call at all: a test whose worktree lacks what it needs (for example no go.mod in its harness, or no test files on disk) stops before the call, so write no Finding for it. This list is advisory."

func TestReplySequenceSection(t *testing.T) {
	for _, findings := range []map[string][]string{nil, {"S1": nil}} {
		if got := replySequenceSection(findings); got != nil {
			t.Fatalf("empty: %+v", got)
		}
	}
	want := &BriefSection{Title: "Command reply sequences", Body: "- S1: a\n- S1: b\n- S2: c\n\n" + replySequenceAdvice}
	if got := replySequenceSection(map[string][]string{"S2": {"- c"}, "S1": {"- a", "- b"}}); !reflect.DeepEqual(got, want) {
		t.Fatalf("got %+v\nwant %+v", got, want)
	}
}

func TestSpecCheckBriefListsCommandReplySequences(t *testing.T) {
	h := newHarness(t, func(o *harnessOpts) {
		o.routesFor = func(P, W string) []clitest.Route {
			writeReplySequenceFixture(t, P)
			return []clitest.Route{
				{Tool: "git", Args: []string{"-C", P, "rev-parse", "HEAD"}, Stdout: "abc"},
				{Tool: "git", Args: []string{"-C", P, "rev-parse", "--show-prefix"}},
				{Tool: "git", Args: []string{"-C", P, "status", "--porcelain"}, Prefix: true},
				{Tool: "slicer", Args: []string{"log"}, Prefix: true, Stdout: `[]`},
				{Tool: "slicer", Args: []string{"show", "S10"}, Prefix: true, Stdout: sectionsSliceJSON(t, "S10", [2]string{"Files", "- `p/a.go`"}, [2]string{"Implement", "4. Call `git -C W status --porcelain` once more."})},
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
	if n := strings.Count(brief, "\n## Command reply sequences\n"); n != 1 {
		t.Fatalf("%d Command reply sequences sections, want 1", n)
	}
	_, body, _ := strings.Cut(brief, "\n## Command reply sequences\n")
	body, _, _ = strings.Cut(body, "\n## ")
	if !strings.Contains(body, "- S10: `p/a_test.go:3` (`seqRoute`) routes `git -C W status --porcelain` with") {
		t.Fatalf("missing finding: %s", body)
	}
}
