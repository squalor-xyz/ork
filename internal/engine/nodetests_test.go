// SPDX-License-Identifier: GPL-3.0-or-later

package engine

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/squalor-xyz/ork/internal/runrec"
)

func TestNodeGatedTests(t *testing.T) {
	root := t.TempDir()
	lookup := "exec.LookPath(\"node\")"
	write := func(rel, body string) {
		t.Helper()
		full := root + "/" + rel
		if idx := strings.LastIndex(full, "/"); idx >= 0 {
			if err := os.MkdirAll(full[:idx], 0o755); err != nil {
				t.Fatal(err)
			}
		}
		writeFile(t, full, body)
	}
	write("a_test.go", "package y\n\nfunc TestA(t *testing.T) {\n\t_ = "+lookup+"\n}\n\nfunc TestB(t *testing.T) {}\n")
	write("pkg/b_test.go", "package y\n\nfunc TestC(t *testing.T) {\n\t_ = "+lookup+"\n\t_ = "+lookup+"\n}\n")
	write("c_test.go", "package y\n\nfunc needNode(t *testing.T) {\n\t_ = "+lookup+"\n}\n\nfunc TestD(t *testing.T) { needNode(t) }\n")
	write("main.go", "package y\n\nfunc main() { _ = "+lookup+" }\n")
	write("testdata/d_test.go", "package y\n\nfunc TestE(t *testing.T) { _ = "+lookup+" }\n")
	write("vendor/e_test.go", "package y\n\nfunc TestF(t *testing.T) { _ = "+lookup+" }\n")
	write("m_test.go", "package y\n\ntype A struct{}\ntype B struct{}\nfunc (A) needNode(t *testing.T) { _ = "+lookup+" }\nfunc (B) needNode(t *testing.T) { _ = "+lookup+" }\n")
	// Symlink to a _test.go outside the worktree: not scanned.
	outside := t.TempDir()
	writeFile(t, outside+"/ext_test.go", "package y\n\nfunc Ext(t *testing.T) { _ = "+lookup+" }\n")
	if err := os.Symlink(outside+"/ext_test.go", root+"/link_test.go"); err != nil {
		t.Fatal(err)
	}
	got := nodeGatedTests(root)
	want := []string{"TestA (a_test.go)", "needNode (c_test.go)", "needNode (m_test.go)", "needNode (m_test.go)", "TestC (pkg/b_test.go)"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("nodeGatedTests = %v, want %v", got, want)
	}
}

func TestRoundCheckSaysWhetherNodeGatedTestsSkip(t *testing.T) {
	cases := []struct {
		name       string
		node       CheckOutput
		nodeErr    error
		want       string
		noNodeLine bool
	}{
		{name: "on PATH", node: CheckOutput{OK: true, Output: "/x/node\n"}, want: "node is on the check PATH (/x/node), so these node-gated tests do not skip for lack of node: TestA (a_test.go)."},
		{name: "exit 1", node: CheckOutput{OK: false, Output: ""}, want: "node is not on the check PATH, so these node-gated tests skip and are not verified: TestA (a_test.go)."},
		{name: "exit 127 missing tool", node: CheckOutput{OK: false, Output: "sh: 1: node: not found\n", MissingTool: "node"}, want: "node is not on the check PATH, so these node-gated tests skip and are not verified: TestA (a_test.go)."},
		{name: "timed out", node: CheckOutput{TimedOut: true}, want: "could not run: command -v node: timed out", noNodeLine: true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			h := newHarness(t)
			lookup := "exec.LookPath(\"node\")"
			h.runner.script = func(req Request, n int) (Result, error) {
				if req.Role == RoleImplementer && req.Round == 1 {
					writeFile(t, h.W+"/go.mod", "module github.com/x/y\n\ngo 1.27\n")
					writeFile(t, h.W+"/a_test.go", "package y\n\nfunc TestA(t *testing.T) {\n\t_ = "+lookup+"\n}\n")
				}
				return Result{}, nil
			}
			h.checks.byCommand = map[string]CheckOutput{"command -v node": tc.node}
			if tc.nodeErr != nil {
				h.checks.errByCommand = map[string]error{"command -v node": tc.nodeErr}
			}
			rec := requireState(t, h.start(), runrec.StateAwaitingApproval)
			if len(rec.Checks) != 1 || !rec.Checks[0].OK {
				t.Fatalf("checks: %+v", rec.Checks)
			}
			log := h.readReport(rec, rec.Checks[0].Log)
			if !strings.Contains(log, tc.want) {
				t.Errorf("log does not hold %q:\n%s", tc.want, log)
			}
			if tc.noNodeLine {
				if strings.Contains(log, "node is on the check PATH") || strings.Contains(log, "node is not on the check PATH") {
					t.Errorf("log holds a node PATH line:\n%s", log)
				}
			}
			found := false
			for _, req := range h.runner.requests() {
				if req.Role == RoleReviewer && strings.Contains(req.Brief, tc.want) {
					found = true
				}
			}
			if !found {
				t.Errorf("reviewer brief does not hold %q", tc.want)
			}
		})
	}
	t.Run("no node-gated test", func(t *testing.T) {
		h := newHarness(t)
		h.runner.script = func(req Request, n int) (Result, error) {
			if req.Role == RoleImplementer && req.Round == 1 {
				writeFile(t, h.W+"/go.mod", "module github.com/x/y\n\ngo 1.27\n")
				writeFile(t, h.W+"/a_test.go", "package y\n\nfunc TestA(t *testing.T) {}\n")
			}
			return Result{}, nil
		}
		h.checks.byCommand = map[string]CheckOutput{"command -v node": {OK: true, Output: "/x/node\n"}}
		rec := requireState(t, h.start(), runrec.StateAwaitingApproval)
		for _, c := range h.ranCommands() {
			if c == "command -v node" {
				t.Errorf("command -v node ran with no node-gated test: %v", h.ranCommands())
			}
		}
		if log := h.readReport(rec, rec.Checks[0].Log); strings.Contains(log, "node is on the check PATH") || strings.Contains(log, "node is not on the check PATH") || strings.Contains(log, "command -v node") {
			t.Errorf("log holds a node line:\n%s", log)
		}
	})
}

func TestFullCheckLogSaysWhetherNodeGatedTestsSkip(t *testing.T) {
	h := roundCheckHarness(t)
	lookup := "exec.LookPath(\"node\")"
	h.runner.script = func(req Request, n int) (Result, error) {
		if req.Role == RoleImplementer && req.Round == 1 {
			writeFile(t, h.W+"/go.mod", "module github.com/x/y\n\ngo 1.27\n")
			writeFile(t, h.W+"/a_test.go", "package y\n\nfunc TestA(t *testing.T) {\n\t_ = "+lookup+"\n}\n")
		}
		return Result{}, nil
	}
	h.checks.byCommand = map[string]CheckOutput{"command -v node": {OK: true, Output: "/x/node\n"}}
	rec := requireState(t, h.start(), runrec.StateAwaitingApproval)
	want := "node is on the check PATH (/x/node), so these node-gated tests do not skip for lack of node: TestA (a_test.go)."
	for _, name := range []string{"checks-1.log", "checks-full-1.log"} {
		if log := h.readReport(rec, name); !strings.Contains(log, want) {
			t.Errorf("%s does not hold %q:\n%s", name, want, log)
		}
	}
	found := false
	for _, req := range h.runner.requests() {
		if req.Role == RoleReviewer && strings.Contains(req.Brief, want) {
			found = true
			if !strings.Contains(req.Brief, "Check log: checks-full-1.log") {
				t.Errorf("reviewer brief does not identify checks-full-1.log")
			}
		}
	}
	if !found {
		t.Errorf("reviewer brief does not hold the node line")
	}
}

func TestRoundCheckSectionPreservesNodeLineInLargeLog(t *testing.T) {
	dir := t.TempDir()
	pad := strings.Repeat("ok example/pkg\n", 5000)
	node := "node is not on the check PATH, so these node-gated tests skip and are not verified: TestA (a_test.go)."
	if err := os.WriteFile(filepath.Join(dir, "checks-1.log"), []byte(pad+"\n"+node+"\n"), 0600); err != nil {
		t.Fatal(err)
	}
	check := runrec.CheckRecord{Round: 1, Command: "go test ./...", Log: "checks-1.log", OK: true}
	section, err := roundCheckSection(dir, []runrec.CheckRecord{check})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(section.Body, node) {
		t.Errorf("brief does not hold node line after truncation:\n%s", section.Body)
	}
}

func TestRoundCheckSectionNodeLineWithinLimit(t *testing.T) {
	dir := t.TempDir()
	pad := strings.Repeat("ok example/pkg\n", 5000)
	var names []string
	for i := 0; i < 2000; i++ {
		names = append(names, "Test"+string(rune('A'+i%26))+string(rune('0'+i%10))+" (pkg/file_test.go)")
	}
	node := "node is not on the check PATH, so these node-gated tests skip and are not verified: " + strings.Join(names, ", ") + "."
	if err := os.WriteFile(filepath.Join(dir, "checks-1.log"), []byte(pad+"\n"+node+"\n"), 0600); err != nil {
		t.Fatal(err)
	}
	check := runrec.CheckRecord{Round: 1, Command: "go test ./...", Log: "checks-1.log", OK: true}
	section, err := roundCheckSection(dir, []runrec.CheckRecord{check})
	if err != nil {
		t.Fatal(err)
	}
	parts := strings.Split(section.Body, "```")
	if len(parts) != 3 {
		t.Fatalf("section has %d fence parts, want 3", len(parts))
	}
	if len(strings.Trim(parts[1], "\n")) > maxReportBytes {
		t.Errorf("excerpt is %d bytes, want <= %d", len(strings.Trim(parts[1], "\n")), maxReportBytes)
	}
	if !strings.Contains(parts[1], "node is not on the check PATH") {
		t.Errorf("excerpt does not keep node status visible:\n%s", parts[1])
	}
	if !strings.Contains(parts[1], "checks-1.log") {
		t.Errorf("excerpt does not point to the full log for the remaining names:\n%s", parts[1])
	}
}
