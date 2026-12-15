// SPDX-License-Identifier: GPL-3.0-or-later

package cli

import (
	"context"
	"encoding/json"
	"fmt"
	"os/exec"
	"regexp"
	"strings"
	"time"

	"github.com/squalor-xyz/ork/internal/clirun"
	"github.com/squalor-xyz/ork/internal/ipc"
)

// apiPyName is a dotted Python identifier, the only form `ork api pyinspect`
// passes to python3 (S1187).
var apiPyName = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*(\.[A-Za-z_][A-Za-z0-9_]*)*$`)

const (
	// apiPyCap is the most lines `ork api pyinspect` prints.
	apiPyCap = 150
	// apiPyTimeout bounds one python3 run.
	apiPyTimeout = 30 * time.Second
)

// pyInspectProgram is the fixed program `ork api pyinspect` gives to
// `python3 -I -c`. sys.argv[1] is NAME and sys.argv[2:] may hold --source. It
// prints one JSON object on stdout: the error key when it refuses (exit 1),
// otherwise name, kind, signature, doc and source. Isolated mode keeps the
// working directory and PYTHON* variables out of the import path. The top-level
// module is found, and checked to be in the standard library, before anything
// is imported, so no other code runs. A name with a __main__ part, antigravity
// or idlelib.idle is refused before that: importing it runs a program, which
// can write to the working directory or open a window.
const pyInspectProgram = `
import contextlib, importlib, importlib.util, inspect, io, json, os, sys, sysconfig

def out(doc, code=0):
    sys.stdout.write(json.dumps(doc))
    sys.exit(code)

def refuse(msg):
    out({"error": msg}, 1)

name = sys.argv[1]
want_source = "--source" in sys.argv[2:]
parts = name.split(".")
std = os.path.realpath(sysconfig.get_paths()["stdlib"])

def origin_ok(origin):
    if origin in ("built-in", "frozen"):
        return True
    if not origin:
        return False
    path = os.path.realpath(origin)
    if not path.startswith(std + os.sep):
        return False
    rel = path[len(std) + 1:].split(os.sep)
    return "site-packages" not in rel and "dist-packages" not in rel

programs = ("antigravity", "idlelib.idle")
if "__main__" in parts or any(".".join(parts[:i]) in programs for i in range(1, len(parts) + 1)):
    refuse("%s is not inspected: importing it runs a program, not a library" % name)
try:
    spec = importlib.util.find_spec(parts[0])
except (ImportError, ValueError, AttributeError):
    spec = None
if spec is None or not origin_ok(spec.origin):
    refuse("%s is not in the standard library" % name)

def load():
    with contextlib.redirect_stdout(io.StringIO()), contextlib.redirect_stderr(io.StringIO()):
        for i in range(len(parts), 0, -1):
            try:
                return importlib.import_module(".".join(parts[:i])), None
            except ImportError:
                continue
            except Exception as e:
                return None, "%s: import failed: %s" % (name, type(e).__name__)
    return None, "%s: cannot be imported" % name

mod, err = load()
if mod is None:
    refuse(err)
obj = sys.modules[parts[0]]
try:
    for p in parts[1:]:
        obj = getattr(obj, p)
except AttributeError:
    refuse("%s: no such name" % name)

if inspect.ismodule(obj):
    kind = "module"
elif inspect.isclass(obj):
    kind = "class"
elif inspect.ismethod(obj):
    kind = "method"
elif inspect.isroutine(obj):
    kind = "function"
else:
    kind = type(obj).__name__

sig = ""
if kind != "module":
    try:
        sig = str(inspect.signature(obj))
    except (TypeError, ValueError):
        pass

doc = ""
source = ""
if want_source:
    try:
        source = inspect.getsource(obj)
    except (TypeError, OSError):
        refuse("%s: no source is available" % name)
elif kind in ("module", "class", "method", "function"):
    doc = "\n".join((inspect.getdoc(obj) or "").splitlines()[:40])
out({"name": name, "kind": kind, "signature": sig, "doc": doc, "source": source})
`

// pyInspectResult is what pyInspectProgram prints.
type pyInspectResult struct {
	Name      string `json:"name"`
	Kind      string `json:"kind"`
	Signature string `json:"signature"`
	Doc       string `json:"doc"`
	Source    string `json:"source"`
	Error     string `json:"error,omitempty"`
}

// capPyLines keeps at most apiPyCap lines. A longer list ends with a note that
// counts the lines left out.
func capPyLines(lines []string) []string {
	if len(lines) <= apiPyCap {
		return lines
	}
	cut := len(lines) - (apiPyCap - 1)
	return append(lines[:apiPyCap-1:apiPyCap-1], fmt.Sprintf("cut: %d more lines", cut))
}

// textLines splits s into lines without a trailing empty line.
func textLines(s string) []string {
	if s == "" {
		return nil
	}
	return strings.Split(strings.TrimRight(s, "\n"), "\n")
}

// apiPyInspect is `ork api pyinspect NAME [--source] [--json]`. It runs
// `python3 -I -c` with the fixed pyInspectProgram in root and prints the
// signature and doc, or the source, of one Python standard library name
// (S1187). It does not dial the daemon.
func (a *App) apiPyInspect(ctx context.Context, o *output, root, name string, source bool) int {
	py, err := exec.LookPath("python3")
	if err != nil {
		return o.fail(ExitFailure, ipc.CodeInternal, "python3 is not on PATH")
	}
	args := []string{"-I", "-c", pyInspectProgram, name}
	if source {
		args = append(args, "--source")
	}
	res, err := clirun.Run(ctx, clirun.Call{Bin: py, Args: args, Dir: root, Timeout: apiPyTimeout})
	var r pyInspectResult
	if jerr := json.Unmarshal(res.Stdout, &r); jerr != nil || (err != nil && r.Error == "") {
		// err holds the whole argv, program text included: say the status only.
		msg := "python3 printed no result"
		if res.ExitCode > 0 {
			msg = fmt.Sprintf("python3 exited with status %d", res.ExitCode)
		} else if err != nil {
			msg = "python3 did not finish"
		}
		if tail := textLines(strings.TrimSpace(string(res.Stderr))); len(tail) > 0 {
			msg = "python3: " + strings.Join(tail[max(0, len(tail)-5):], "; ")
		}
		return o.fail(ExitFailure, ipc.CodeInternal, msg)
	}
	if r.Error != "" {
		return o.fail(ExitFailure, ipc.CodeBadRequest, r.Error)
	}
	if o.json {
		r.Source = strings.Join(capPyLines(textLines(r.Source)), "\n")
		return o.printJSON(r)
	}
	lines := []string{r.Name, "kind: " + r.Kind}
	if r.Signature != "" {
		lines = append(lines, "signature: "+r.Signature)
	}
	body := r.Doc
	if source {
		body = r.Source
	}
	if body != "" {
		lines = append(lines, "")
		lines = append(lines, textLines(body)...)
	}
	fmt.Fprintln(o.stdout, strings.Join(capPyLines(lines), "\n"))
	return ExitOK
}
