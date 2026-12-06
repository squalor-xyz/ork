// SPDX-License-Identifier: GPL-3.0-or-later

package engine

import (
	"go/parser"
	"go/token"
	"testing"
)

// TestLaunchesFakeProcess covers S1270 (adj 978): the markers in a test body,
// the one-level helper, and the cases that give false.
func TestLaunchesFakeProcess(t *testing.T) {
	const head = "package x\nimport (\n\t\"os\"\n\t\"os/exec\"\n)\nvar _ = os.Args\nvar _ = exec.ErrNotFound\n"
	cases := []struct {
		name, body, want string
		ok               bool
	}{
		{"exec.Command", "func TestA(t *testing.T) { exec.Command(\"x\") }\n", "exec.Command", true},
		{"exec.CommandContext", "func TestA(t *testing.T) { exec.CommandContext(nil, \"x\") }\n", "exec.CommandContext", true},
		{"os.StartProcess", "func TestA(t *testing.T) { os.StartProcess(\"x\", nil, nil) }\n", "os.StartProcess", true},
		{"shebang literal", "func TestA(t *testing.T) { _ = \"#!/bin/sh\\nexit 0\\n\" }\n", "#!/", true},
		{"raw shebang literal", "func TestA(t *testing.T) { _ = `#!/bin/sh` }\n", "#!/", true},
		{"concatenated shebang", "func TestA(t *testing.T) { s := \"#!/bin/sh\\n\" + \"x\"; _ = s }\n", "#!/", true},
		{"helper with shebang", "func TestA(t *testing.T) { writeFake(t, \"exit 0\") }\nfunc writeFake(t *testing.T, body string) { _ = \"#!/bin/sh\\n\" + body }\n", "#!/ in helper writeFake", true},
		{"helper with exec", "func TestA(t *testing.T) { run() }\nfunc run() { exec.Command(\"x\") }\n", "exec.Command in helper run", true},
		{"helper declared first", "func run() { os.StartProcess(\"x\", nil, nil) }\nfunc TestA(t *testing.T) { defer run() }\n", "os.StartProcess in helper run", true},
		{"nothing", "func TestA(t *testing.T) { _ = \"plain\" }\n", "", false},
		{"not shebang", "func TestA(t *testing.T) { _ = \"a #!/ b\" }\n", "", false},
		{"match only in a function TestA does not call", "func TestA(t *testing.T) {}\nfunc other() { exec.Command(\"x\") }\n", "", false},
		{"two levels", "func TestA(t *testing.T) { one() }\nfunc one() { two() }\nfunc two() { exec.Command(\"x\") }\n", "", false},
		{"other test", "func TestA(t *testing.T) {}\nfunc TestB(t *testing.T) { exec.Command(\"x\") }\n", "", false},
		{"unknown test", "func TestB(t *testing.T) { exec.Command(\"x\") }\n", "", false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			source := []byte(head + tc.body)
			file, err := parser.ParseFile(token.NewFileSet(), "a_test.go", source, 0)
			if err != nil {
				t.Fatal(err)
			}
			got, ok := launchesFakeProcess(file, source, "TestA")
			if got != tc.want || ok != tc.ok {
				t.Errorf("launchesFakeProcess = %q, %v; want %q, %v", got, ok, tc.want, tc.ok)
			}
		})
	}
}

// TestLaunchesFakeProcessUsesTheImportName reads the selector as imported: an
// aliased os/exec counts, an unrelated package named exec does not.
func TestLaunchesFakeProcessUsesTheImportName(t *testing.T) {
	cases := []struct {
		name, source, want string
		ok                 bool
	}{
		{"alias", "package x\nimport ex \"os/exec\"\nfunc TestA(t *testing.T) { ex.Command(\"x\") }\n", "ex.Command", true},
		{"unrelated exec", "package x\nimport \"example.com/exec\"\nfunc TestA(t *testing.T) { exec.Command(\"x\") }\n", "", false},
		{"no import", "package x\nfunc TestA(t *testing.T) { exec.Command(\"x\") }\n", "", false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			file, err := parser.ParseFile(token.NewFileSet(), "a_test.go", tc.source, 0)
			if err != nil {
				t.Fatal(err)
			}
			got, ok := launchesFakeProcess(file, []byte(tc.source), "TestA")
			if got != tc.want || ok != tc.ok {
				t.Errorf("launchesFakeProcess = %q, %v; want %q, %v", got, ok, tc.want, tc.ok)
			}
		})
	}
}

// TestFastPassLine covers S1270 (adj 978): only the top-level (0.00s) PASS line
// of the named test counts.
func TestFastPassLine(t *testing.T) {
	const pass = "--- PASS: TestA (0.00s)"
	cases := []struct {
		name, output string
		want         string
		ok           bool
	}{
		{"pass", "=== RUN   TestA\n" + pass + "\nPASS\nok  \tx\t0.005s\n", pass, true},
		{"carriage return", "=== RUN   TestA\r\n" + pass + "\r\nPASS\r\n", pass, true},
		{"slower", "=== RUN   TestA\n--- PASS: TestA (0.01s)\nPASS\n", "", false},
		{"skip", "=== RUN   TestA\n--- SKIP: TestA (0.00s)\nPASS\n", "", false},
		{"fail", "=== RUN   TestA\n--- FAIL: TestA (0.00s)\nFAIL\n", "", false},
		{"subtest only", "=== RUN   TestA/sub\n    --- PASS: TestA/sub (0.00s)\nPASS\n", "", false},
		{"other test", "=== RUN   TestB\n--- PASS: TestB (0.00s)\nPASS\n", "", false},
		{"name prefix", "--- PASS: TestAB (0.00s)\n", "", false},
		{"empty", "", "", false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, ok := fastPassLine(tc.output, "TestA")
			if got != tc.want || ok != tc.ok {
				t.Errorf("fastPassLine = %q, %v; want %q, %v", got, ok, tc.want, tc.ok)
			}
		})
	}
}
