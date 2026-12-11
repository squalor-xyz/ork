// SPDX-License-Identifier: GPL-3.0-or-later

package relayreport

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/squalor-xyz/ork/internal/runrec"
)

// inlineScripts walks page for each <script open tag, reads the tag up to its
// ">", skips when the tag holds type="application/json", and returns the text
// of all other script bodies in order (S1283, adj 976).
func inlineScripts(page string) []string {
	var scripts []string
	for strings.Contains(page, "<script") {
		start := strings.Index(page, "<script")
		tagEnd := strings.Index(page[start:], ">")
		if tagEnd < 0 {
			break
		}
		tag := strings.ToLower(page[start : start+tagEnd+1])
		afterTag := page[start+tagEnd+1:]
		closeIdx := strings.Index(afterTag, "</script>")
		if closeIdx < 0 {
			if !strings.Contains(tag, `type="application/json"`) {
				scripts = append(scripts, afterTag)
			}
			break
		}
		page = afterTag[closeIdx+9:]
		if !strings.Contains(tag, `type="application/json"`) {
			scripts = append(scripts, afterTag[:closeIdx])
		}
	}
	return scripts
}

func TestInlineScripts(t *testing.T) {
	t.Run("drops JSON, keeps others", func(t *testing.T) {
		got := inlineScripts("<p>a</p><script id=\"d\" type=\"application/json\">{\"x\":1}</script><script>var a=1;</script><script>\nf()\n</script>")
		expected := []string{"var a=1;", "\nf()\n"}
		if len(got) != len(expected) {
			t.Fatalf("got %d scripts, want %d\n%q", len(got), len(expected), got)
		}
		for i := range got {
			if got[i] != expected[i] {
				t.Fatalf("script[%d]: %q, want %q", i, got[i], expected[i])
			}
		}
	})

	t.Run("no script gives empty slice", func(t *testing.T) {
		got := inlineScripts("<p>hello</p>")
		if len(got) != 0 {
			t.Fatalf("expected empty slice, got %q", got)
		}
	})

	t.Run("skips JSON element not only tag", func(t *testing.T) {
		got := inlineScripts("<script type=\"application/json\">{\"x\":\"<script>\"}</script><script>var a=1;</script>")
		expected := []string{"var a=1;"}
		if len(got) != len(expected) {
			t.Fatalf("got %d scripts, want %d\n%q", len(got), len(expected), got)
		}
		if got[0] != expected[0] {
			t.Fatalf("script[0]: %q, want %q", got[0], expected[0])
		}
	})
}

// TestDashboardTimesUseBrowserZone runs the script's time helpers block alone
// in node with TZ=America/New_York and checks that each time and day reads in
// the browser zone (S1203, Jon 2026-12-11).
func TestDashboardTimesUseBrowserZone(t *testing.T) {
	if _, err := exec.LookPath("node"); err != nil {
		t.Skip("node not on PATH (adj 976)")
	}
	const begin, end = "// time helpers begin", "// time helpers end"
	i, j := strings.Index(dashboardScript, begin), strings.Index(dashboardScript, end)
	if i < 0 || j < i {
		t.Fatalf("dashboard.js lacks the %q and %q comment lines", begin, end)
	}
	block := dashboardScript[i+len(begin) : j]
	program := block + `
console.log(JSON.stringify([
  fmtTime("2026-12-04T15:30:00Z"),
  fmtDay("2026-12-04T15:30:00Z"),
  fmtDay("2026-12-05T03:00:00Z"),
  fmtWhen("2026-12-05T03:00:00Z"),
  fmtTime(""), fmtDay(""), fmtWhen(""), fmtTime("nope"), fmtDay("nope"), fmtWhen("nope"),
  fmtTime("2026-12-04T00:05:00+00:00")
]));
`
	path := filepath.Join(t.TempDir(), "times.js")
	if err := os.WriteFile(path, []byte(program), 0644); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command("node", path)
	cmd.Env = append(os.Environ(), "TZ=America/New_York")
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("node: %v\n%s", err, out)
	}
	const want = `["10:30","2026-12-04","2026-12-04","2026-12-04 22:00","","","-","","","-","19:05"]`
	if got := strings.TrimSpace(string(out)); got != want {
		t.Fatalf("got %s\nwant %s", got, want)
	}
}

// TestDashboardZoneCaptionsAreHooked checks that the script page marks the
// landings and runs captions with data-zone, which the script rewrites to the
// browser zone, and that the static page, which has no script, does not (S1203).
func TestDashboardZoneCaptionsAreHooked(t *testing.T) {
	in, now := dashboardFixture()
	in.Records = []runrec.Record{{ID: "r30", Project: "alpha", Item: "S30", State: runrec.StateCommitted, CreatedAt: now.Add(-time.Hour), UpdatedAt: now.Add(-10 * time.Minute)}}
	report := BuildDashboard(in, now)
	page, err := DashboardPage(report, false)
	if err != nil {
		t.Fatal(err)
	}
	for _, tail := range []string{"One bar per hour", "Newest update first"} {
		if !strings.Contains(string(page), "<small data-zone>Times in EST. "+tail) {
			t.Errorf("script page lacks the data-zone caption of %q", tail)
		}
	}
	if !strings.Contains(dashboardScript, `small[data-zone]`) {
		t.Error("dashboard.js does not read small[data-zone]")
	}
	static, err := DashboardStaticPage(report)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(static), "data-zone") {
		t.Error("static page has a data-zone caption")
	}
}

func TestDashboardScriptsParseWithNode(t *testing.T) {
	if _, err := exec.LookPath("node"); err != nil {
		t.Skip("node not on PATH (adj 976)")
	}

	tmpDir := t.TempDir()

	// Sub-test: a file with "function (" should cause node --check to exit non-zero
	t.Run("rejects a syntax error", func(t *testing.T) {
		errFile := filepath.Join(tmpDir, "bad.js")
		if err := os.WriteFile(errFile, []byte("function ("), 0644); err != nil {
			t.Fatal(err)
		}
		if err := exec.Command("node", "--check", errFile).Run(); err != nil {
			return // node rejects; test passes
		}
		t.Fatal("node --check accepted a syntax error")
	})

	// Build dashboard pages
	now := time.Date(2026, 12, 6, 12, 0, 0, 0, time.UTC)

	staticDash, err := DashboardPage(BuildDashboard(DashboardInput{}, now), false)
	if err != nil {
		t.Fatal(err)
	}
	liveDash, err := DashboardPage(BuildDashboard(DashboardInput{}, now), true)
	if err != nil {
		t.Fatal(err)
	}

	staticReport, err := renderReportHTML(runReport(nil, nil))
	if err != nil {
		t.Fatal(err)
	}
	liveReport, err := LivePage(liveFixture())
	if err != nil {
		t.Fatal(err)
	}

	// Check dashboardScript (package-level constant, not extracted by inlineScripts)
	path := filepath.Join(tmpDir, "dashboardScript.js")
	if err := os.WriteFile(path, []byte(dashboardScript), 0644); err != nil {
		t.Fatal(err)
	}
	if out, err := exec.Command("node", "--check", path).CombinedOutput(); err != nil {
		t.Errorf("node --check dashboardScript: %s", string(out))
	}

	// Write one file per extracted script; fail when a page yields none.
	for _, pair := range []struct {
		name    string
		scripts []string
	}{
		{"static dashboard", inlineScripts(string(staticDash))},
		{"live dashboard", inlineScripts(string(liveDash))},
		{"static report", inlineScripts(string(staticReport))},
		{"live report", inlineScripts(string(liveReport))},
	} {
		if len(pair.scripts) == 0 {
			t.Fatalf("%s: no inline scripts extracted", pair.name)
		}
		for i, body := range pair.scripts {
			name := fmt.Sprintf("%s-%d", pair.name, i)
			path := filepath.Join(tmpDir, name+".js")
			if err := os.WriteFile(path, []byte(body), 0644); err != nil {
				t.Fatal(err)
			}
			if out, err := exec.Command("node", "--check", path).CombinedOutput(); err != nil {
				t.Errorf("node --check %s: %s", name, string(out))
			}
		}
	}
}
