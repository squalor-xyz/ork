// SPDX-License-Identifier: GPL-3.0-or-later

package cli

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/squalor-xyz/ork/internal/clirun"
)

// apiTestsCap is the most lines `ork api tests` prints (adj 815).
const apiTestsCap = 150

const apiTestsStderrLines = 20

// apiTestsTimeout bounds one `ork api tests` run of go test.
const apiTestsTimeout = 30 * time.Minute

// ciPathTools leaves out claude-local, claude, codex, grok, slicer and rg on
// purpose (Jon's CI rule, 2026-12-03; S967, S976).
var ciPathTools = strings.Fields("go gofmt git sh bash env cat ls cp mv rm rmdir mkdir ln chmod touch true false echo printf test grep sed awk find xargs sort uniq head tail wc tr cut tee date sleep dirname basename readlink realpath mktemp diff cmp ps kill pgrep setsid uname id whoami tar gzip curl make jq perl python3 gcc cc ld as ar")

// ciPathDir links the fixed CI tool list using the caller's PATH. Missing
// optional tools are skipped; Go must resolve. Errors remove partial output.
func ciPathDir(goBin string) (dir string, err error) {
	dir, err = os.MkdirTemp("", "ork-ci-path-")
	if err != nil {
		return "", err
	}
	defer func() {
		if err != nil {
			os.RemoveAll(dir)
		}
	}()
	for _, name := range ciPathTools {
		bin := name
		if name == "go" {
			bin = goBin
		}
		bin, err = exec.LookPath(bin)
		if err != nil {
			if name != "go" && errors.Is(err, exec.ErrNotFound) {
				err = nil
				continue
			}
			return dir, err
		}
		bin, err = filepath.Abs(bin)
		if err != nil {
			return dir, err
		}
		if err = os.Symlink(bin, filepath.Join(dir, name)); err != nil {
			return dir, err
		}
	}
	return dir, nil
}

// testCounts is what `ork api tests` reads from a go test -json stream: the
// top-level tests that passed, failed and were skipped, the failed tests by
// name, the packages that failed with no failed test (S851, adj 867) and the
// skipped tests by name (S1233). StderrTail explains a non-zero exit with no
// failed test or package (S938). CIPath and SymlinkTMPDIR say which run
// options were set (S976, S2073).
type testCounts struct {
	Passed         int           `json:"passed"`
	Failed         int           `json:"failed"`
	Skipped        int           `json:"skipped"`
	FailedTests    []failedTest  `json:"failed_tests"`
	FailedPackages []string      `json:"failed_packages"`
	SkippedTests   []skippedTest `json:"skipped_tests"`
	StderrTail     []string      `json:"stderr_tail,omitempty"`
	ExitCode       int           `json:"-"`
	CIPath         bool          `json:"ci_path,omitempty"`
	SymlinkTMPDIR  bool          `json:"symlink_tmpdir,omitempty"`
}

// failedTest is one failed top-level test.
type failedTest struct {
	Package string `json:"package"`
	Test    string `json:"test"`
}

// skippedTest is one skipped top-level test (S1233).
type skippedTest struct {
	Package string `json:"package"`
	Test    string `json:"test"`
}

// countTestEvents counts the pass, fail and skip events of top-level tests in
// a go test -json stream. A subtest (a Test with a slash) is not counted. A
// package-level fail event with no failed test in that package is listed in
// FailedPackages, for example a build failure or a panic outside a test. Each
// skipped top-level test is listed in SkippedTests (S1233). A line that is not
// a JSON event is ignored. All three lists keep first-seen order.
func countTestEvents(r io.Reader) testCounts {
	c := testCounts{FailedTests: []failedTest{}, FailedPackages: []string{}, SkippedTests: []skippedTest{}}
	var failedPkgs []string
	seen := map[string]bool{}
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 0, 64*1024), 4<<20)
	for sc.Scan() {
		var ev struct{ Action, Package, Test string }
		if json.Unmarshal(sc.Bytes(), &ev) != nil {
			continue
		}
		if ev.Test == "" {
			if ev.Action == "fail" && !seen[ev.Package] {
				seen[ev.Package] = true
				failedPkgs = append(failedPkgs, ev.Package)
			}
			continue
		}
		if strings.Contains(ev.Test, "/") {
			continue
		}
		switch ev.Action {
		case "pass":
			c.Passed++
		case "fail":
			c.Failed++
			c.FailedTests = append(c.FailedTests, failedTest{Package: ev.Package, Test: ev.Test})
		case "skip":
			c.Skipped++
			c.SkippedTests = append(c.SkippedTests, skippedTest{Package: ev.Package, Test: ev.Test})
		}
	}
	for _, pkg := range failedPkgs {
		hasTest := false
		for _, ft := range c.FailedTests {
			if ft.Package == pkg {
				hasTest = true
				break
			}
		}
		if !hasTest {
			c.FailedPackages = append(c.FailedPackages, pkg)
		}
	}
	return c
}

// apiTestsText is the text of `ork api tests`: the PATH line with --ci-path and
// the TMPDIR line with --symlink-tmpdir (S2073), then the Tests line, the
// skipped count, then the failed tests and the failed packages or an
// unexplained exit and its stderr tail, then the skipped tests by name (S1233),
// cut at apiTestsCap lines, so the skipped names are cut first.
func apiTestsText(c testCounts) string {
	lines := []string{fmt.Sprintf("Tests: %d passed, %d failed", c.Passed, c.Failed)}
	if c.SymlinkTMPDIR {
		lines = append([]string{"TMPDIR: symlink to a temporary directory"}, lines...)
	}
	if c.CIPath {
		lines = append([]string{"PATH: CI-like (Go, git and system basics only)"}, lines...)
	}
	if c.Skipped > 0 {
		lines = append(lines, fmt.Sprintf("Skipped: %d", c.Skipped))
	}
	for _, ft := range c.FailedTests {
		lines = append(lines, "Failed: "+ft.Package+" "+ft.Test)
	}
	for _, pkg := range c.FailedPackages {
		lines = append(lines, "Package failed: "+pkg+" (no test failed; run go test on it for the output)")
	}
	if c.ExitCode != 0 && len(c.FailedTests) == 0 && len(c.FailedPackages) == 0 {
		if len(c.StderrTail) > 0 {
			if len(c.StderrTail) == 1 {
				lines = append(lines, fmt.Sprintf("go test exited %d, no failed test or package; last stderr line:", c.ExitCode))
			} else {
				lines = append(lines, fmt.Sprintf("go test exited %d, no failed test or package; last %d stderr lines:", c.ExitCode, len(c.StderrTail)))
			}
			lines = append(lines, c.StderrTail...)
		} else {
			lines = append(lines, fmt.Sprintf("go test exited %d with no failed test or package and no stderr output.", c.ExitCode))
		}
	}
	for _, st := range c.SkippedTests {
		lines = append(lines, "Skipped test: "+st.Package+" "+st.Test)
	}
	if len(lines) > apiTestsCap {
		lines = append(lines[:apiTestsCap-1], fmt.Sprintf("Output cut after %d lines.", apiTestsCap))
	}
	return strings.Join(lines, "\n") + "\n"
}

// symlinkTMPDIR makes the TMPDIR of a go test run a symlink (S2073). It makes a
// base directory under the caller's TMPDIR, a real directory in it and a symlink
// to that directory. It returns the symlink and a function that removes the base.
func symlinkTMPDIR() (link string, remove func(), err error) {
	base, err := os.MkdirTemp("", "ork-symlink-tmp-")
	if err != nil {
		return "", nil, err
	}
	remove = func() { os.RemoveAll(base) }
	target := filepath.Join(base, "real")
	link = filepath.Join(base, "tmp")
	if err = os.Mkdir(target, 0o700); err == nil {
		err = os.Symlink(target, link)
	}
	if err != nil {
		remove()
		return "", nil, err
	}
	return link, remove, nil
}

// envWithout returns env without the entries whose name is in names.
func envWithout(env []string, names ...string) []string {
	var out []string
	for _, entry := range env {
		name, _, _ := strings.Cut(entry, "=")
		if !slices.Contains(names, name) {
			out = append(out, entry)
		}
	}
	return out
}

// apiTests is `ork api tests`. It runs go test -json in root and prints the
// counts of the top-level tests, not go test's output. It exits 1 when go test
// does. It does not dial the daemon (S851, adj 867). With symlinkTMP it runs go
// test with TMPDIR set to a symlink that it makes and removes, and GOTMPDIR
// unset (S2073, adj 1299).
func (a *App) apiTests(ctx context.Context, o *output, root, run string, count int, pkgs []string, ciPath, symlinkTMP bool) int {
	goBin := a.Tools.Go
	if goBin == "" {
		goBin = "go"
	}
	var env []string
	if ciPath || symlinkTMP {
		env = os.Environ()
	}
	if ciPath {
		dir, err := ciPathDir(goBin)
		if err != nil {
			fmt.Fprintf(o.stdout, "go test: %s\n", err)
			return ExitFailure
		}
		defer os.RemoveAll(dir)
		goBin = filepath.Join(dir, "go")
		env = append(envWithout(env, "PATH"), "PATH="+dir)
	}
	if symlinkTMP {
		link, remove, err := symlinkTMPDIR()
		if err != nil {
			fmt.Fprintf(o.stdout, "go test: %s\n", err)
			return ExitFailure
		}
		defer remove()
		// GOTMPDIR is dropped too: t.TempDir would use it instead of the link.
		env = append(envWithout(env, "TMPDIR", "GOTMPDIR"), "TMPDIR="+link)
	}
	args := []string{"test", "-json"}
	if run != "" {
		args = append(args, "-run", run)
	}
	if count > 0 {
		args = append(args, "-count", strconv.Itoa(count))
	}
	if len(pkgs) == 0 {
		pkgs = []string{"./..."}
	}
	args = append(args, pkgs...)
	res, err := clirun.Run(ctx, clirun.Call{Bin: goBin, Args: args, Dir: root, Env: env, Timeout: apiTestsTimeout})
	if err != nil && res.ExitCode < 0 {
		fmt.Fprintf(o.stdout, "go test: %s\n", err)
		return ExitFailure
	}
	c := countTestEvents(bytes.NewReader(res.Stdout))
	c.CIPath = ciPath
	c.SymlinkTMPDIR = symlinkTMP
	code := ExitOK
	if err != nil {
		code = ExitFailure
		c.ExitCode = res.ExitCode
		if len(c.FailedTests) == 0 && len(c.FailedPackages) == 0 {
			for _, line := range strings.Split(string(res.Stderr), "\n") {
				if line != "" {
					c.StderrTail = append(c.StderrTail, line)
				}
			}
			if len(c.StderrTail) > apiTestsStderrLines {
				c.StderrTail = c.StderrTail[len(c.StderrTail)-apiTestsStderrLines:]
			}
		}
	}
	if o.json {
		if jc := o.printJSON(c); jc != ExitOK {
			return jc
		}
		return code
	}
	fmt.Fprint(o.stdout, apiTestsText(c))
	return code
}
