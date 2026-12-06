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
