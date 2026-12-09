// SPDX-License-Identifier: GPL-3.0-or-later

package release

import (
	"os"
	"strings"
	"testing"
)

// ciWorkflowChecks guards ci.yml as text, as workflowChecks guards
// release.yml. release is the normalized release workflow: ci.yml must use
// its checkout and setup-go pins byte for byte.
func ciWorkflowChecks(release string) []workflowCheck {
	return []workflowCheck{
		{"triggers", func(t reporter, s string) {
			require(t, s, "on:\n  push:\n    branches: [main]\n  pull_request:")
			for _, bad := range []string{"tags:", "workflow_dispatch"} {
				if strings.Contains(s, bad) {
					t.Errorf("unexpected trigger %q", bad)
				}
			}
		}},
		{"permissions", func(t reporter, s string) {
			require(t, s, "\npermissions:\n  contents: read\n")
			if strings.Contains(s, "contents: write") {
				t.Errorf("CI must not grant contents write")
			}
		}},
		{"one_job", func(t reporter, s string) {
			_, jobs, ok := strings.Cut(s, "\njobs:\n")
			if !ok {
				t.Fatalf("missing jobs:")
			}
			var names []string
			for _, line := range strings.Split(jobs, "\n") {
				if strings.HasPrefix(line, "  ") && !strings.HasPrefix(line, "   ") && strings.HasSuffix(line, ":") {
					names = append(names, strings.TrimSuffix(strings.TrimSpace(line), ":"))
				}
			}
			if len(names) != 1 || names[0] != "test" {
				t.Errorf("got jobs %v, want only test", names)
			}
			test := job(t, s, "test")
			require(t, test, "runs-on: ubuntu-latest")
			for _, bad := range []string{"matrix:", "macos", "windows"} {
				if strings.Contains(test, bad) {
					t.Errorf("test job holds %q", bad)
				}
			}
		}},
		{"pinned_actions", func(t reporter, s string) {
			allowed := map[string]bool{}
			for _, action := range usesValues(release) {
				if strings.HasPrefix(action, "actions/checkout@") || strings.HasPrefix(action, "actions/setup-go@") {
					allowed[action] = true
				}
			}
			seen := map[string]bool{}
			for _, action := range usesValues(s) {
				if !allowed[action] {
					t.Errorf("action not pinned as in release.yml: %s", action)
				}
				seen[strings.Split(action, "@")[0]] = true
			}
			for _, name := range []string{"actions/checkout", "actions/setup-go"} {
				if !seen[name] {
					t.Errorf("missing action %s", name)
				}
			}
		}},
		{"checkout", func(t reporter, s string) {
			require(t, step(t, job(t, s, "test"), "actions/checkout@"), "\n        with:\n          persist-credentials: false")
		}},
		{"setup_go", func(t reporter, s string) {
			require(t, step(t, job(t, s, "test"), "actions/setup-go@"), "\n          go-version-file: go.mod")
		}},
		{"steps", func(t reporter, s string) {
			test := job(t, s, "test")
			parts := []string{
				"\n      - run: go test -race -timeout 20m ./...\n",
				"\n      - run: go vet ./...\n",
				"\n      - name: Check formatting\n",
			}
			last := -1
			for _, part := range parts {
				at := strings.Index(test, part)
				if at < 0 {
					t.Errorf("missing step %q", strings.TrimSpace(part))
					return
				}
				if at < last {
					t.Errorf("step %q out of order", strings.TrimSpace(part))
				}
				last = at
			}
			_, gofmt, _ := strings.Cut(test, parts[2])
			if end := strings.Index(gofmt, "\n      - "); end >= 0 {
				gofmt = gofmt[:end]
			}
			require(t, gofmt, "        run: |\n          unformatted=$(gofmt -l .)\n          printf '%s' \"$unformatted\"\n          test -z \"$unformatted\"")
		}},
		{"secrets", func(t reporter, s string) {
			if strings.Contains(s, "secrets.") {
				t.Errorf("CI must use no secrets")
			}
		}},
	}
}

// usesValues returns the value of every uses: line in s, comment included.
func usesValues(s string) []string {
	var values []string
	for _, line := range strings.Split(s, "\n") {
		if _, action, ok := strings.Cut(line, "uses:"); ok {
			values = append(values, strings.TrimSpace(action))
		}
	}
	return values
}

func readCIWorkflow(t *testing.T) string {
	t.Helper()
	data, err := os.ReadFile("../../.github/workflows/ci.yml")
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func TestCIWorkflow(t *testing.T) {
	s := normalize(readCIWorkflow(t))
	for _, c := range ciWorkflowChecks(normalize(readWorkflow(t))) {
		t.Run(c.name, func(t *testing.T) { c.check(t, s) })
	}
}

// TestCIGuardsStillFailOnRealChanges runs each guard on a changed copy of
// ci.yml and wants it to fail.
func TestCIGuardsStillFailOnRealChanges(t *testing.T) {
	base := readCIWorkflow(t)
	checks := ciWorkflowChecks(normalize(readWorkflow(t)))
	for _, c := range checks {
		if failures := runCheck(c, normalize(base)); len(failures) > 0 {
			t.Fatalf("guard %s fails on the unchanged copy: %v", c.name, failures)
		}
	}
	tests := []struct {
		guard string
		edit  func(string) string
	}{
		{"triggers", func(s string) string { return removeLine(s, "pull_request:") }},
		{"triggers", func(s string) string { return strings.Replace(s, "branches: [main]", "branches: [dev]", 1) }},
		{"triggers", func(s string) string { return insertAfter(s, "pull_request:", "  workflow_dispatch:") }},
		{"triggers", func(s string) string { return insertAfter(s, "pull_request:", "    tags: ['v*']") }},
		{"permissions", func(s string) string { return strings.Replace(s, "contents: read", "contents: write", 1) }},
		{"permissions", func(s string) string {
			return insertAfter(s, "runs-on: ubuntu-latest", "    permissions:\n      contents: write")
		}},
		{"one_job", func(s string) string { return strings.Replace(s, "runs-on: ubuntu-latest", "runs-on: ubuntu-22.04", 1) }},
		{"one_job", func(s string) string { return s + "      - run: echo macos\n" }},
		{"one_job", func(s string) string {
			return insertAfter(s, "runs-on: ubuntu-latest", "    strategy:\n      matrix:\n        go: [stable]")
		}},
		{"one_job", func(s string) string {
			return s + "\n  lint:\n    runs-on: ubuntu-latest\n    steps:\n      - run: go vet ./...\n"
		}},
		{"one_job", func(s string) string { return strings.Replace(s, "\n  test:\n", "\n  check:\n", 1) }},
		{"one_job", func(s string) string { return s + "      - run: echo windows\n" }},
		{"pinned_actions", func(s string) string {
			return strings.Replace(s, "11bd71901bbe5b1630ceea73d27597364c9af683", "11bd71901bbe5b1630ceea73d27597364c9af684", 1)
		}},
		{"pinned_actions", func(s string) string { return strings.Replace(s, "# v5.5.0", "# v5.5.1", 1) }},
		{"pinned_actions", func(s string) string {
			return strings.Replace(s, "actions/setup-go@d35c59abb061a4a6fb18e82ac0862c26744d6ab5 # v5.5.0", "actions/checkout@11bd71901bbe5b1630ceea73d27597364c9af683 # v4.2.2", 1)
		}},
		{"checkout", func(s string) string { return removeLine(s, "persist-credentials: false") }},
		{"setup_go", func(s string) string { return removeLine(s, "go-version-file: go.mod") }},
		{"steps", func(s string) string { return strings.Replace(s, "go test -race -timeout", "go test -timeout", 1) }},
		{"steps", func(s string) string { return strings.Replace(s, "-timeout 20m", "-timeout 10m", 1) }},
		{"steps", func(s string) string { return removeLine(s, "- run: go vet ./...") }},
		{"steps", func(s string) string {
			moved := removeLine(s, "- run: go vet ./...")
			return insertBefore(moved, "- run: go test -race", "      - run: go vet ./...")
		}},
		{"steps", func(s string) string { return removeLine(s, "test -z \"$unformatted\"") }},
		{"steps", func(s string) string { return removeLine(s, "printf '%s' \"$unformatted\"") }},
		{"steps", func(s string) string { return strings.Replace(s, "unformatted=$(gofmt -l .)", "unformatted=", 1) }},
		{"secrets", func(s string) string {
			return insertAfter(s, "- run: go vet ./...", "        env:\n          TOKEN: ${{ secrets.GITHUB_TOKEN }}")
		}},
	}
	for _, tt := range tests {
		t.Run(tt.guard, func(t *testing.T) {
			changed := tt.edit(base)
			if changed == base {
				t.Fatal("edit changed nothing")
			}
			for _, c := range checks {
				if c.name != tt.guard {
					continue
				}
				if failures := runCheck(c, normalize(changed)); len(failures) == 0 {
					t.Errorf("guard %s still passes after the edit", tt.guard)
				}
				return
			}
			t.Fatalf("no guard named %s", tt.guard)
		})
	}
}
