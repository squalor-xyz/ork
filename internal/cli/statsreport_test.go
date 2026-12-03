// SPDX-License-Identifier: GPL-3.0-or-later

package cli

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"github.com/squalor-xyz/ork/internal/clitest"
	"github.com/squalor-xyz/ork/internal/relayreport"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

var reportClock = time.Date(2026, 12, 3, 12, 0, 0, 0, time.UTC)

func reportApp(t *testing.T, since string) *App {
	t.Helper()
	app := statsApp(t, "relay-run-stats-per-run.json", since)
	args := []string{"relay-run", "stats", "--json"}
	if since != "" {
		args = append(args, "--since", since)
	}
	args = append(args, "--root", "/projects/stats")
	fake := clitest.Install(t,
		clitest.Route{Tool: "slicer", Args: args, File: recordedSlicer("relay-run-stats-per-run.json")},
		clitest.Route{Tool: "slicer", Args: []string{"list", "--all", "--json", "--lean", "--root", "/projects/stats"}, File: recordedSlicer("list-all.json")})
	app.Tools.Slicer = fake.Bin("slicer")
	app.Now = func() time.Time { return reportClock }
	return app
}

func TestStatsReportWritesFilesAndPrintsPaths(t *testing.T) {
	for _, tc := range []struct {
		name  string
		flags []string
		html  bool
	}{{"default", nil, false}, {"html", []string{"--html"}, true}, {"out", []string{"--html", "--out"}, true}, {"cwd", nil, false}, {"release", []string{"--release", "v9.0"}, false}} {
		t.Run(tc.name, func(t *testing.T) {
			state := t.TempDir()
			t.Setenv("XDG_STATE_HOME", state)
			app := reportApp(t, "2026-12-03")
			dir := filepath.Join(state, "ork", "reports", fmt.Sprintf("%x", sha256.Sum256([]byte("p"))))
			flags := append([]string{}, tc.flags...)
			if tc.name == "out" {
				dir = t.TempDir()
				flags = append(flags, dir)
			}
			args := append([]string{"stats", "p", "--report", "--since", "2026-12-03"}, flags...)
			if tc.name == "cwd" {
				args = []string{"stats", "--report", "--since", "2026-12-03"}
			}
			code, out, stderr := run(t, app, args...)
			want := filepath.Join(dir, "relay-report.json") + "\n"
			if tc.html {
				want += filepath.Join(dir, "relay-report.html") + "\n"
			}
			if code != 0 || stderr != "" || out != want {
				t.Fatalf("exit %d, stdout %q, stderr %q; want %q", code, out, stderr, want)
			}
			b, err := os.ReadFile(filepath.Join(dir, "relay-report.json"))
			if err != nil {
				t.Fatal(err)
			}
			var r relayreport.Report
			if err := json.Unmarshal(b, &r); err != nil {
				t.Fatal(err)
			}
			if r.Version != 1 || r.Project != "p" || r.GeneratedAt != "2026-12-03T12:00:00Z" {
				t.Errorf("file: %+v", r)
			}
			for _, row := range r.Rows {
				if row["kind"] == "release" && row["target"] != (tc.name != "release") {
					t.Errorf("release flag in file: %v", row)
				}
			}
			if tc.html {
				if _, err := os.Stat(filepath.Join(dir, "relay-report.html")); err != nil {
					t.Fatal(err)
				}
			}
		})
	}
}

func TestStatsWithoutReportIsUnchanged(t *testing.T) {
	TestStatsPrintsTheLinesSlicerPrints(t)
	TestStatsJSONIsSlicersOutputWithoutPerRun(t)
}

func TestReportHelpNamesOptions(t *testing.T) {
	code, out, stderr := run(t, &App{}, "stats", "--help")
	if code != 0 || stderr != "" {
		t.Fatalf("help: %d %s", code, stderr)
	}
	for _, flag := range []string{"--report", "--html", "--out", "--release"} {
		if !strings.Contains(out, flag) {
			t.Errorf("help missing %s", flag)
		}
	}
	for _, want := range []string{
		"ork stats [PROJECT] [--since DATE] [--friction] [--usage] [--score]\n                              [--report [--html] [--out DIR] [--release KEY]]\n",
		"finding kinds per role (proposed);\n",
		"excludes --json, --friction, --usage and --score.",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("help missing %q", want)
		}
	}
	for _, line := range strings.Split(out, "\n") {
		if len(line) > 80 {
			t.Errorf("help line over 80 columns: %q", line)
		}
	}
}

func TestReportFlagsRequireReport(t *testing.T) {
	app := reportApp(t, "")
	code, out, stderr := run(t, app, "stats", "p", "--report", "--out", t.TempDir())
	if code != ExitOK || !strings.Contains(out, "relay-report.json") || stderr != "" {
		t.Fatalf("valid report flags: %d %q %q", code, out, stderr)
	}
	for _, flags := range [][]string{{"--html"}, {"--out", "elsewhere"}, {"--release", "v1.2"}, {"--report", "--usage"}, {"--report", "--friction"}, {"--report", "--json"}} {
		app := reportApp(t, "")
		code, _, _ := run(t, app, append([]string{"stats", "p"}, flags...)...)
		if code != ExitUsage {
			t.Errorf("%v exit %d, want usage", flags, code)
		}
	}
}
