// SPDX-License-Identifier: GPL-3.0-or-later

package engine

import (
	"reflect"
	"strings"
	"testing"
)

func TestFakedToolFindings(t *testing.T) {
	cases := []struct {
		name  string
		tests string
		want  []string
	}{
		{name: "env words skipped, other program flagged",
			tests: "- `TestX` (`internal/x_test.go`, new): runs `PYTHONPATH=src python3 -m x` through `requireCheckCommands`.",
			want:  []string{"- `PYTHONPATH=src python3 -m x` runs `python3` for real in `requireCheckCommands`, whose harness fakes only `go` and `gofmt`."}},
		{name: "go and gofmt not flagged",
			tests: "- `TestX` (`internal/x_test.go`, new): through `requireCheckCommands` with `go test ./x` and `gofmt -l .`."},
		{name: "no requireCheckCommands",
			tests: "- `TestX` (`internal/x_test.go`, new): runs `python3 -m x`."},
		{name: "single-word spans not flagged",
			tests: "- `TestX` (`internal/x_test.go`, new): through `requireCheckCommands`."},
		{name: "one finding per distinct span",
			tests: "- `TestX` (`internal/x_test.go`, new): `python3 -m x`, `python3 -m x` and `ruby -e y` through `requireCheckCommands`.",
			want: []string{
				"- `python3 -m x` runs `python3` for real in `requireCheckCommands`, whose harness fakes only `go` and `gofmt`.",
				"- `ruby -e y` runs `ruby` for real in `requireCheckCommands`, whose harness fakes only `go` and `gofmt`.",
			}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			raw := sectionsSliceJSON(t, "S1", [2]string{"Failing tests", c.tests})
			if got := fakedToolFindings(raw); !reflect.DeepEqual(got, c.want) {
				t.Fatalf("got %q\nwant %q", got, c.want)
			}
		})
	}
	t.Run("no Failing tests section", func(t *testing.T) {
		raw := sectionsSliceJSON(t, "S1", [2]string{"Implement", "- `PYTHONPATH=src python3 -m x` through `requireCheckCommands`."})
		if got := fakedToolFindings(raw); got != nil {
			t.Fatalf("got %q, want nil", got)
		}
	})
}

func TestFakedToolSection(t *testing.T) {
	t.Run("text", func(t *testing.T) {
		s := fakedToolSection(map[string][]string{"S2": {"- x"}, "S1": {"- y"}})
		if s == nil {
			t.Fatal("nil section")
		}
		if s.Title != "Faked tools in Check harness" {
			t.Errorf("title %q", s.Title)
		}
		if !strings.HasPrefix(s.Body, "- S1: y\n- S2: x\n\n") {
			t.Errorf("body prefix: %q", s.Body)
		}
		if !strings.HasSuffix(s.Body, "This list is advisory.") {
			t.Errorf("missing advice: %q", s.Body)
		}
	})
	t.Run("empty lists", func(t *testing.T) {
		if s := fakedToolSection(map[string][]string{"S1": nil}); s != nil {
			t.Errorf("empty lists: %+v", s)
		}
		if s := fakedToolSection(nil); s != nil {
			t.Errorf("empty map: %+v", s)
		}
	})
}

func TestSpecCheckBriefListsFakedToolCommands(t *testing.T) {
	const heading = "\n## Faked tools in Check harness\n"
	files := "- `internal/x.go`\n- `internal/x_test.go` (new)"
	t.Run("python3", func(t *testing.T) {
		tests := "- `TestX` (`internal/x_test.go`, new): run through `requireCheckCommands` with `python3 -m x`."
		brief := testsOutsideSpecCheckBrief(t, files, tests)
		if n := strings.Count(brief, heading); n != 1 {
			t.Fatalf("%d Faked tools in Check harness sections, want 1:\n%s", n, brief)
		}
		_, body, _ := strings.Cut(brief, heading)
		body, _, _ = strings.Cut(body, "\n## ")
		if !strings.Contains(body, "- S10: `python3 -m x` runs `python3` for real in `requireCheckCommands`") {
			t.Errorf("missing finding: %s", body)
		}
	})
	t.Run("go only", func(t *testing.T) {
		tests := "- `TestX` (`internal/x_test.go`, new): run through `requireCheckCommands` with `go test ./x`."
		brief := testsOutsideSpecCheckBrief(t, files, tests)
		if strings.Contains(brief, heading) {
			t.Error("go-only Failing tests entry got a Faked tools in Check harness section")
		}
	})
}
