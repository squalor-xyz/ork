// SPDX-License-Identifier: GPL-3.0-or-later

package cli

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// needPython3 skips the test when python3 is not on PATH.
func needPython3(t *testing.T) {
	t.Helper()
	if _, err := exec.LookPath("python3"); err != nil {
		t.Skip("python3 is not on PATH")
	}
}

// TestAPIPyInspectPrintsStdlibSignatureAndSource checks the text and JSON views
// of `ork api pyinspect`, the 150-line cap and the --source view (S1187).
func TestAPIPyInspectPrintsStdlibSignatureAndSource(t *testing.T) {
	needPython3(t)
	app := apiFixture(t)

	t.Run("signature and doc", func(t *testing.T) {
		code, stdout, stderr := run(t, app, "api", "pyinspect", "json.dumps")
		if code != ExitOK {
			t.Fatalf("exit %d, stdout %q stderr %q", code, stdout, stderr)
		}
		lines := strings.Split(strings.TrimSuffix(stdout, "\n"), "\n")
		if lines[0] != "json.dumps" || lines[1] != "kind: function" || !strings.HasPrefix(lines[2], "signature: (obj, *, skipkeys=False") {
			t.Fatalf("header lines wrong:\n%s", stdout)
		}
		if !strings.Contains(stdout, "Serialize ``obj`` to a JSON formatted ``str``.") {
			t.Fatalf("stdout lacks the doc:\n%s", stdout)
		}
		if strings.Contains(stdout, "def dumps(") {
			t.Fatalf("stdout holds source without --source:\n%s", stdout)
		}
	})

	t.Run("unittest.main", func(t *testing.T) {
		code, stdout, stderr := run(t, app, "api", "pyinspect", "unittest.main")
		if code != ExitOK {
			t.Fatalf("exit %d, stdout %q stderr %q", code, stdout, stderr)
		}
		if !strings.Contains(stdout, "\nkind: ") || !strings.Contains(stdout, "\nsignature: (") {
			t.Fatalf("stdout lacks a kind and a signature:\n%s", stdout)
		}
		code, stdout, stderr = run(t, app, "api", "pyinspect", "unittest.main", "--source")
		if code != ExitOK || !strings.Contains(stdout, "class TestProgram") {
			t.Fatalf("exit %d, stdout %q stderr %q", code, stdout, stderr)
		}
		if n := strings.Count(stdout, "\n"); n > 150 {
			t.Fatalf("output has %d lines, want at most 150", n)
		}
	})

	t.Run("source", func(t *testing.T) {
		code, stdout, stderr := run(t, app, "api", "pyinspect", "json.dumps", "--source")
		if code != ExitOK {
			t.Fatalf("exit %d, stdout %q stderr %q", code, stdout, stderr)
		}
		if !strings.Contains(stdout, "def dumps(obj, *, skipkeys=False") || !strings.Contains(stdout, "return cls(") {
			t.Fatalf("stdout lacks the source:\n%s", stdout)
		}
		if !strings.HasPrefix(stdout, "json.dumps\nkind: function\nsignature: (obj, *, skipkeys=False") {
			t.Fatalf("stdout lacks the header:\n%s", stdout)
		}
	})

	t.Run("module source is cut at 150 lines", func(t *testing.T) {
		code, stdout, stderr := run(t, app, "api", "pyinspect", "typing", "--source")
		if code != ExitOK {
			t.Fatalf("exit %d, stdout %q stderr %q", code, stdout, stderr)
		}
		lines := strings.Split(strings.TrimSuffix(stdout, "\n"), "\n")
		if len(lines) != 150 {
			t.Fatalf("got %d lines, want 150", len(lines))
		}
		if last := lines[149]; !strings.HasSuffix(last, " more lines") || !strings.HasPrefix(last, "cut: ") {
			t.Fatalf("last line %q is not the cut note", last)
		}
	})

	t.Run("doc is cut at 40 lines", func(t *testing.T) {
		code, stdout, stderr := run(t, app, "api", "pyinspect", "unittest")
		if code != ExitOK {
			t.Fatalf("exit %d, stdout %q stderr %q", code, stdout, stderr)
		}
		// Three header lines (name, kind, blank; a module has no signature)
		// then the first 40 lines of a doc that is longer.
		if n := strings.Count(stdout, "\n"); n != 3+40 {
			t.Fatalf("output has %d lines, want 43:\n%s", n, stdout)
		}
	})

	t.Run("json", func(t *testing.T) {
		code, stdout, stderr := run(t, app, "api", "pyinspect", "json.dumps", "--json")
		if code != ExitOK {
			t.Fatalf("exit %d, stdout %q stderr %q", code, stdout, stderr)
		}
		var got struct {
			Name, Kind, Signature, Doc, Source string
		}
		mustJSON(t, stdout, &got)
		if got.Name != "json.dumps" || got.Kind != "function" || !strings.HasPrefix(got.Signature, "(obj, *, skipkeys=False") || !strings.Contains(got.Doc, "JSON formatted") || got.Source != "" {
			t.Fatalf("json = %+v", got)
		}
		code, stdout, stderr = run(t, app, "api", "pyinspect", "--source", "json.dumps", "--json")
		if code != ExitOK {
			t.Fatalf("exit %d, stdout %q stderr %q", code, stdout, stderr)
		}
		got.Doc, got.Source = "", ""
		mustJSON(t, stdout, &got)
		if got.Doc != "" || !strings.Contains(got.Source, "def dumps(") {
			t.Fatalf("json with --source = %+v", got)
		}
		code, stdout, stderr = run(t, app, "api", "pyinspect", "typing", "--source", "--json")
		if code != ExitOK {
			t.Fatalf("exit %d, stdout %q stderr %q", code, stdout, stderr)
		}
		mustJSON(t, stdout, &got)
		lines := strings.Split(got.Source, "\n")
		if len(lines) != 150 || !strings.HasSuffix(lines[149], " more lines") {
			t.Fatalf("json source has %d lines, last %q; want 150 ending in the cut note", len(lines), lines[len(lines)-1])
		}
	})
}

// TestAPIPyInspectRefusesNonStdlibAndBadNames checks that a name outside the
// standard library, or one that is not a dotted identifier, runs no user code
// from the working directory (S1187).
func TestAPIPyInspectRefusesNonStdlibAndBadNames(t *testing.T) {
	needPython3(t)
	app := apiFixture(t)
	dir, _ := app.Getwd()
	marker := filepath.Join(dir, "marker")
	writeMarker := "open(" + `"marker"` + ", " + `"w"` + ").close()\n"
	for _, name := range []string{"localmod.py", "json.py"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(writeMarker), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	t.Run("bad names are usage errors", func(t *testing.T) {
		for _, name := range []string{"", "a-b", "1x", "a..b", ".a", "a.", "os;x", "os path", "os.path\n", "a/b"} {
			code, stdout, stderr := run(t, app, "api", "pyinspect", name)
			if code != ExitUsage {
				t.Errorf("name %q: exit %d, stdout %q stderr %q, want %d", name, code, stdout, stderr, ExitUsage)
			}
		}
		for _, args := range [][]string{{"api", "pyinspect"}, {"api", "pyinspect", "os", "sys"}, {"api", "pyinspect", "--bogus", "os"}} {
			if code, stdout, stderr := run(t, app, args...); code != ExitUsage {
				t.Errorf("%v: exit %d, stdout %q stderr %q, want %d", args, code, stdout, stderr, ExitUsage)
			}
		}
		if _, err := os.Stat(marker); err == nil {
			t.Fatal("a bad name ran code from the working directory")
		}
	})

	t.Run("a module in the working directory is refused", func(t *testing.T) {
		code, stdout, stderr := run(t, app, "api", "pyinspect", "localmod")
		if code != ExitFailure || !strings.Contains(stderr, "localmod is not in the standard library") {
			t.Fatalf("exit %d, stdout %q stderr %q", code, stdout, stderr)
		}
		if _, err := os.Stat(marker); err == nil {
			t.Fatal("localmod ran from the working directory")
		}
	})

	t.Run("a working directory module does not shadow the stdlib", func(t *testing.T) {
		code, stdout, stderr := run(t, app, "api", "pyinspect", "json.dumps")
		if code != ExitOK || !strings.Contains(stdout, "kind: function") {
			t.Fatalf("exit %d, stdout %q stderr %q", code, stdout, stderr)
		}
		if _, err := os.Stat(marker); err == nil {
			t.Fatal("json.py ran from the working directory")
		}
	})

	t.Run("a missing attribute is refused", func(t *testing.T) {
		code, stdout, stderr := run(t, app, "api", "pyinspect", "json.nosuchname")
		if code != ExitFailure || !strings.Contains(stderr, "json.nosuchname") {
			t.Fatalf("exit %d, stdout %q stderr %q", code, stdout, stderr)
		}
	})

	t.Run("a program module is refused and not imported", func(t *testing.T) {
		// venv.__main__ makes a directory named after argv[1] when it is
		// imported; unittest.__main__ runs unittest.main(); idlelib.idle
		// starts IDLE.
		for _, name := range []string{"venv.__main__", "unittest.__main__", "idlelib.idle", "idlelib.idle.x", "antigravity"} {
			code, stdout, stderr := run(t, app, "api", "pyinspect", name)
			if code != ExitFailure || !strings.Contains(stderr, name+" is not inspected") {
				t.Errorf("%s: exit %d, stdout %q stderr %q", name, code, stdout, stderr)
			}
		}
		if _, err := os.Stat(filepath.Join(dir, "venv.__main__")); err == nil {
			t.Fatal("venv.__main__ ran and made a directory in the working directory")
		}
	})

	t.Run("json error", func(t *testing.T) {
		code, stdout, stderr := run(t, app, "api", "pyinspect", "localmod", "--json")
		if code != ExitFailure || !strings.Contains(stdout, "localmod is not in the standard library") {
			t.Fatalf("exit %d, stdout %q stderr %q", code, stdout, stderr)
		}
	})
}

// TestAPIPyInspectRefusesInstalledNonStdlib checks that an installed third-party
// module, one that python3 -I can import from a venv's site-packages, is refused
// and not imported (S1187). It skips when python3 cannot make a venv.
func TestAPIPyInspectRefusesInstalledNonStdlib(t *testing.T) {
	needPython3(t)
	venv := filepath.Join(t.TempDir(), "venv")
	if out, err := exec.Command("python3", "-m", "venv", "--without-pip", venv).CombinedOutput(); err != nil {
		t.Skipf("python3 -m venv: %v\n%s", err, out)
	}
	sites, _ := filepath.Glob(filepath.Join(venv, "lib", "python*", "site-packages"))
	if len(sites) != 1 {
		t.Skipf("venv site-packages: %v", sites)
	}
	marker := filepath.Join(t.TempDir(), "marker")
	src := "open(" + `"` + marker + `"` + ", " + `"w"` + ").close()\ndef f(): pass\n"
	if err := os.WriteFile(filepath.Join(sites[0], "thirdparty.py"), []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", filepath.Join(venv, "bin")+string(os.PathListSeparator)+os.Getenv("PATH"))
	code, stdout, stderr := run(t, apiFixture(t), "api", "pyinspect", "thirdparty.f")
	if code != ExitFailure || !strings.Contains(stderr, "thirdparty.f is not in the standard library") {
		t.Fatalf("exit %d, stdout %q stderr %q", code, stdout, stderr)
	}
	if _, err := os.Stat(marker); err == nil {
		t.Fatal("the third-party module was imported")
	}
}

// TestAPIPyInspectNoPython3 checks the message when python3 is not on PATH
// (S1187, step 3).
func TestAPIPyInspectNoPython3(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	code, stdout, stderr := run(t, apiFixture(t), "api", "pyinspect", "json.dumps")
	if code != ExitFailure || !strings.Contains(stderr, "python3 is not on PATH") {
		t.Fatalf("exit %d, stdout %q stderr %q", code, stdout, stderr)
	}
}

// TestAPIPyInspectPython3Failure checks the message when python3 itself fails:
// it names the exit status, not the program text, and not "<nil>" (S1187).
func TestAPIPyInspectPython3Failure(t *testing.T) {
	for _, tc := range []struct {
		name, script, want string
	}{
		{"exit 3 with no output", "#!/bin/sh\nexit 3\n", "ork: python3 exited with status 3\n"},
		{"exit 0 with no result", "#!/bin/sh\nexit 0\n", "ork: python3 printed no result\n"},
		{"killed", "#!/bin/sh\nkill -9 $$\n", "ork: python3 did not finish\n"},
		{"stderr tail", "#!/bin/sh\necho boom >&2\nexit 1\n", "ork: python3: boom\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			if err := os.WriteFile(filepath.Join(dir, "python3"), []byte(tc.script), 0o755); err != nil {
				t.Fatal(err)
			}
			t.Setenv("PATH", dir)
			code, stdout, stderr := run(t, apiFixture(t), "api", "pyinspect", "json.dumps")
			if code != ExitFailure || stderr != tc.want {
				t.Fatalf("exit %d, stdout %q stderr %q, want stderr %q", code, stdout, stderr, tc.want)
			}
		})
	}
}

// TestAPIPyInspectUsageLines checks that the api usage and apiSubcommands name
// pyinspect (S1187, step 4).
func TestAPIPyInspectUsageLines(t *testing.T) {
	_, _, stderr := run(t, apiFixture(t), "api")
	if !strings.Contains(stderr, "  ork api pyinspect NAME [--source] [--json]") {
		t.Fatalf("usage lacks the pyinspect line:\n%s", stderr)
	}
	found := false
	for _, n := range apiSubcommands {
		found = found || n == "pyinspect"
	}
	if !found {
		t.Fatal("apiSubcommands lacks pyinspect")
	}
}
