// SPDX-License-Identifier: GPL-3.0-or-later

package engine

import (
	"context"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/squalor-xyz/ork/internal/clitest"
	"github.com/squalor-xyz/ork/internal/registry"
)

func TestMergeDrivers(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("GIT_CONFIG_GLOBAL", filepath.Join(dir, "global"))
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	gitRun(t, dir, "init", "-q")
	check := func(want []string) {
		t.Helper()
		got, err := MissingMergeDrivers(context.Background(), dir, "git")
		if err != nil || !reflect.DeepEqual(got, want) {
			t.Errorf("missing drivers = %v, %v; want %v", got, err, want)
		}
	}
	check(nil)
	writeFile(t, filepath.Join(dir, ".slicer", ".gitattributes"), "# ignored merge=comment\nindex.json merge=slicer-index\nrender/* merge=slicer-generated\nother merge=slicer-index # merge=comment\nlog.jsonl merge=union\ntextfile merge=text\nbinaryfile merge=binary\n")
	check([]string{"slicer-generated", "slicer-index"})
	gitRun(t, dir, "config", "merge.slicer-index.driver", "true")
	gitRun(t, dir, "config", "merge.slicer-generated.driver", "true")
	check(nil)
}

// TestConfigureMergeDriversRunsSetupGitLines: ConfigureMergeDrivers runs the
// lines slicer setup-git prints, in the project directory (S1647).
func TestConfigureMergeDriversRunsSetupGitLines(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("GIT_CONFIG_GLOBAL", filepath.Join(dir, "global"))
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	gitRun(t, dir, "init", "-q")
	writeFile(t, filepath.Join(dir, ".slicer", ".gitattributes"), "index.json merge=slicer-index\n")
	fake := clitest.Install(t, clitest.Route{Tool: "slicer", Args: []string{"setup-git", "--root", dir}, Stdout: "git config merge.slicer-index.driver true\n"})
	if err := ConfigureMergeDrivers(context.Background(), fake.Bin("slicer"), "git", dir); err != nil {
		t.Fatal(err)
	}
	if got, err := MissingMergeDrivers(context.Background(), dir, "git"); err != nil || len(got) != 0 {
		t.Errorf("missing drivers after configure = %v, %v", got, err)
	}
	if got := gitRun(t, dir, "config", "--get", "merge.slicer-index.driver"); got != "true" {
		t.Errorf("merge.slicer-index.driver = %q, want true", got)
	}
	if calls := fake.CallsTo("slicer"); len(calls) != 1 {
		t.Errorf("slicer calls: %+v", calls)
	}
}

// TestConfigureMergeDriversSkipsWhenNoneMissing: with no slicer attributes, and
// with every driver set, slicer is not called (S1647).
// ork:passes-on-base
func TestConfigureMergeDriversSkipsWhenNoneMissing(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("GIT_CONFIG_GLOBAL", filepath.Join(dir, "global"))
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	gitRun(t, dir, "init", "-q")
	fake := clitest.Install(t, clitest.Route{Tool: "slicer", Args: []string{"setup-git"}, Prefix: true, Stdout: "git config merge.slicer-index.driver true\n"})
	if err := ConfigureMergeDrivers(context.Background(), fake.Bin("slicer"), "git", dir); err != nil {
		t.Fatal(err)
	}
	if calls := fake.CallsTo("slicer"); len(calls) != 0 {
		t.Errorf("no .slicer/.gitattributes: slicer calls %+v", calls)
	}
	writeFile(t, filepath.Join(dir, ".slicer", ".gitattributes"), "index.json merge=slicer-index\n")
	gitRun(t, dir, "config", "merge.slicer-index.driver", "true")
	if err := ConfigureMergeDrivers(context.Background(), fake.Bin("slicer"), "git", dir); err != nil {
		t.Fatal(err)
	}
	if calls := fake.CallsTo("slicer"); len(calls) != 0 {
		t.Errorf("every driver set: slicer calls %+v", calls)
	}
	if got := gitRun(t, dir, "config", "--get", "merge.slicer-index.driver"); got != "true" {
		t.Errorf("driver changed: %q", got)
	}
}

func TestMissingDriversWarning(t *testing.T) {
	got := MissingDriversWarning([]string{"slicer-index", "slicer-render"})
	want := "merge drivers missing: slicer-index, slicer-render (fix: run the lines slicer setup-git prints)"
	if got != want {
		t.Errorf("MissingDriversWarning = %q, want %q", got, want)
	}
	if got := MissingDriversWarning([]string{"slicer-render"}); got != "merge drivers missing: slicer-render (fix: run the lines slicer setup-git prints)" {
		t.Errorf("one name: %q", got)
	}
}

func TestSetupWarnings(t *testing.T) {
	const pyCheck = "python3 -m unittest discover -s tests -t tests"
	const noCheck = "no check command: ork refuses to start a run (fix: slicer config check_command CMD, ork projects set slicer --check CMD, or start with --allow-no-check)"
	const goDefault = "the implementer has the built-in Go allowlist, but slicer has no go.mod (fix: ork projects set slicer --preset python)"
	files := func(names ...string) func(string) bool {
		return func(name string) bool {
			for _, n := range names {
				if n == name {
					return true
				}
			}
			return false
		}
	}
	implementer := func(allow ...string) map[string]registry.Permission {
		return map[string]registry.Permission{"implementer": {Allow: allow}}
	}
	tests := []struct {
		name string
		p    registry.Project
		has  func(string) bool
		want []string
	}{
		{"go project", registry.Project{Name: "slicer", CheckCommand: "go test ./..."}, files("go.mod"), nil},
		{"no check command", registry.Project{Name: "slicer"}, files("go.mod"), []string{noCheck}},
		{"no check command, python project", registry.Project{Name: "slicer"}, files("pyproject.toml"), []string{noCheck, goDefault}},
		{"no marker file", registry.Project{Name: "slicer"}, files(), []string{noCheck,
			"the implementer has the built-in Go allowlist, but slicer has no go.mod (fix: ork projects set slicer --preset go|python, or --allow implementer=PATTERN)"}},
		{"a nil has reads as no files", registry.Project{Name: "slicer", CheckCommand: "make"}, nil, []string{
			"the implementer has the built-in Go allowlist, but slicer has no go.mod (fix: ork projects set slicer --preset go|python, or --allow implementer=PATTERN)"}},
		{"allowlist without Read, Edit or Write", registry.Project{Name: "slicer", CheckCommand: pyCheck, Permissions: implementer("Bash(python3 -m unittest*)")}, files("pyproject.toml"), []string{
			"the implementer allowlist has no Read, Edit or Write; it replaces the built-in list as a whole (fix: ork projects set slicer --preset python)"}},
		{"allowlist without Read or Write", registry.Project{Name: "slicer", CheckCommand: pyCheck, Permissions: implementer("Edit", "Bash(python3 *)")}, files("pyproject.toml"), []string{
			"the implementer allowlist has no Read or Write; it replaces the built-in list as a whole (fix: ork projects set slicer --preset python)"}},
		{"allowlist without Edit only", registry.Project{Name: "slicer", CheckCommand: pyCheck, Permissions: implementer("Read", "Write", "Bash(python3 *)")}, files("pyproject.toml"), []string{
			"the implementer allowlist has no Edit; it replaces the built-in list as a whole (fix: ork projects set slicer --preset python)"}},
		{"allowlist without a check pattern", registry.Project{Name: "slicer", CheckCommand: pyCheck, Permissions: implementer("Read", "Edit", "Write")}, files(), []string{
			`the implementer allowlist has no pattern for the check command "python3 -m unittest discover -s tests -t tests" (fix: ork projects set slicer --allow 'implementer=Bash(python3 -m unittest*)')`}},
		{"exact check pattern", registry.Project{Name: "slicer", CheckCommand: "make test", Permissions: implementer("Read", "Edit", "Write", "Bash(make test)")}, files(), nil},
		{"prefix check pattern", registry.Project{Name: "slicer", CheckCommand: pyCheck, Permissions: implementer("Read", "Edit", "Write", "Bash(python3 *)")}, files(), nil},
		{"an exact pattern is not a prefix", registry.Project{Name: "slicer", CheckCommand: "make test all", Permissions: implementer("Read", "Edit", "Write", "Bash(make test)")}, files(), []string{
			`the implementer allowlist has no pattern for the check command "make test all" (fix: ork projects set slicer --allow 'implementer=Bash(make test all*)')`}},
		{"read-only implementer", registry.Project{Name: "slicer", CheckCommand: pyCheck, Permissions: map[string]registry.Permission{"implementer": {Preset: "read-only"}}}, files(), nil},
		{"a name with a space", registry.Project{Name: "my proj"}, files("go.mod"), []string{
			"no check command: ork refuses to start a run (fix: slicer config check_command CMD, ork projects set 'my proj' --check CMD, or start with --allow-no-check)"}},
	}
	for _, tt := range tests {
		if got := SetupWarnings(tt.p, tt.has); !reflect.DeepEqual(got, tt.want) {
			t.Errorf("%s:\n got %q\nwant %q", tt.name, got, tt.want)
		}
	}
}

func TestShellWordQuotesOnlyWhenNeeded(t *testing.T) {
	for in, want := range map[string]string{"slicer": "slicer", "a/b-c_d.e": "a/b-c_d.e", "my proj": "'my proj'", "it's": `'it'"'"'s'`, "": "''"} {
		if got := ShellWord(in); got != want {
			t.Errorf("ShellWord(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestNoCheckMessage(t *testing.T) {
	if got := NoCheckMessage("p"); got != "no check command: ork refuses to start a run (fix: slicer config check_command CMD, ork projects set p --check CMD, or start with --allow-no-check)" {
		t.Fatal(got)
	}
}

func TestNoCheckMessageNamesSlicerCheckCommand(t *testing.T) {
	want := "no check command: ork refuses to start a run (fix: slicer config check_command CMD, ork projects set p --check CMD, or start with --allow-no-check)"
	if got := NoCheckMessage("p"); got != want {
		t.Fatalf("NoCheckMessage = %q; want %q", got, want)
	}
}

func TestNoCheckAllowedNote(t *testing.T) {
	if got := NoCheckAllowedNote(); got != "no check command: only slicer check runs after landing" {
		t.Fatal(got)
	}
}
