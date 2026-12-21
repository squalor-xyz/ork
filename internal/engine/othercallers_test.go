// SPDX-License-Identifier: GPL-3.0-or-later

package engine

import (
	"strings"
	"testing"

	"github.com/squalor-xyz/ork/internal/runrec"
)

const (
	ocGoMod     = "module example.com/m\n\ngo 1.27\n"
	ocClassify  = "package claude\n\ntype Model string\n\nfunc Classify(s string) string { return s }\n"
	ocRunner    = "package engine\n\nimport \"example.com/m/internal/claude\"\n\nfunc run() string {\n\treturn claude.Classify(\"x\")\n}\n"
	ocClaudeRun = "package claude\n\nfunc Run() string {\n\treturn Classify(\"x\")\n}\n"
	ocOther     = "package other\n\nimport \"example.com/m/internal/claude\"\n\nfunc Use() string {\n\treturn claude.Classify(\"x\")\n}\n"
)

// otherCallersBody returns the body of the brief's Other callers section.
func otherCallersBody(brief string) (string, bool) {
	_, body, found := strings.Cut(brief, "## Other callers\n\n")
	if !found {
		return "", false
	}
	body, _, _ = strings.Cut(body, "\n## ")
	return body, true
}

func TestOtherCallersSectionListsUnchangedCallers(t *testing.T) {
	files := map[string]string{
		"go.mod":                      ocGoMod,
		"internal/engine/runner.go":   ocRunner,
		"internal/claude/classify.go": ocClassify,
		"internal/claude/run.go":      ocClaudeRun,
		"internal/other/o.go":         ocOther,
	}
	h := ucsReviewerHarness(t, files, "internal/engine/runner.go\x00", nil)
	requireState(t, h.start(), runrec.StateAwaitingApproval)
	row := "- `internal/engine/runner.go:6` calls `claude.Classify`; also called from `internal/claude/run.go:4`, `internal/other/o.go:6`"
	for _, role := range []string{RoleReviewer, RoleGate} {
		body, found := otherCallersBody(staleDocsRequest(t, h, role).Brief)
		if want := role == RoleReviewer; found != want {
			t.Errorf("%s brief holds the section = %v, want %v", role, found, want)
			continue
		}
		if !found {
			continue
		}
		if !strings.Contains(body, row) {
			t.Errorf("section does not list the changed call and both unchanged callers:\n%s", body)
		}
		if !strings.Contains(body, "advisory") || strings.Contains(body, "Check incomplete") {
			t.Errorf("section is not a plain advisory list:\n%s", body)
		}
	}
}

// TestOtherCallersSectionNoSection checks that nothing is added when no changed
// call has an unchanged caller that the rule accepts.
//
// ork:passes-on-base
func TestOtherCallersSectionNoSection(t *testing.T) {
	for _, tc := range []struct {
		name    string
		changed string
		files   map[string]string
	}{
		{"only other caller is a test file", "internal/engine/runner.go\x00", map[string]string{
			"go.mod": ocGoMod, "internal/claude/classify.go": ocClassify,
			"internal/engine/runner.go": ocRunner, "internal/other/o_test.go": ocOther,
		}},
		{"only other caller is a changed file", "internal/engine/runner.go\x00internal/other/o.go\x00", map[string]string{
			"go.mod": ocGoMod, "internal/claude/classify.go": ocClassify,
			"internal/engine/runner.go": ocRunner, "internal/other/o.go": ocOther,
		}},
		{"callee in the changed file's own package", "internal/claude/extra.go\x00", map[string]string{
			"go.mod": ocGoMod, "internal/claude/classify.go": ocClassify,
			"internal/claude/extra.go": "package claude\n\nimport \"example.com/m/internal/claude\"\n\nfunc Run() string {\n\treturn claude.Classify(\"x\")\n}\n",
			"internal/other/o.go":      ocOther,
		}},
		{"import outside the module", "internal/engine/runner.go\x00", map[string]string{
			"go.mod":                    ocGoMod,
			"internal/engine/runner.go": "package engine\n\nimport \"fmt\"\n\nfunc run() {\n\tfmt.Println(\"x\")\n}\n",
			"internal/other/o.go":       "package other\n\nimport \"fmt\"\n\nfunc Use() {\n\tfmt.Println(\"x\")\n}\n",
		}},
		{"name is not a top-level func", "internal/engine/runner.go\x00", map[string]string{
			"go.mod": ocGoMod, "internal/claude/classify.go": ocClassify,
			"internal/engine/runner.go": strings.Replace(ocRunner, "claude.Classify", "claude.Model", 1),
			"internal/other/o.go":       strings.Replace(ocOther, "claude.Classify", "claude.Model", 1),
		}},
		{"changed file is a test file", "internal/engine/runner_test.go\x00", map[string]string{
			"go.mod": ocGoMod, "internal/claude/classify.go": ocClassify,
			"internal/engine/runner_test.go": ocRunner, "internal/other/o.go": ocOther,
		}},
		{"only other caller is under testdata", "internal/engine/runner.go\x00", map[string]string{
			"go.mod": ocGoMod, "internal/claude/classify.go": ocClassify,
			"internal/engine/runner.go": ocRunner, "internal/other/testdata/o.go": ocOther,
		}},
		{"only other caller is under a dot directory", "internal/engine/runner.go\x00", map[string]string{
			"go.mod": ocGoMod, "internal/claude/classify.go": ocClassify,
			"internal/engine/runner.go": ocRunner, ".scratch/o.go": ocOther,
		}},
		{"import path outside the module names a module directory", "internal/engine/runner.go\x00", map[string]string{
			"go.mod": ocGoMod, "internal/claude/classify.go": ocClassify,
			"internal/engine/runner.go": strings.Replace(ocRunner, "example.com/m/internal/claude", "internal/claude", 1),
			"internal/other/o.go":       strings.Replace(ocOther, "example.com/m/internal/claude", "internal/claude", 1),
		}},
		{"no go.mod", "internal/engine/runner.go\x00", map[string]string{
			"internal/claude/classify.go": ocClassify, "internal/engine/runner.go": ocRunner,
			"internal/other/o.go": ocOther, "internal/other/broken.go": "package other\n\nfunc Use( {\n",
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := ucsReviewerHarness(t, tc.files, tc.changed, nil)
			requireState(t, h.start(), runrec.StateAwaitingApproval)
			if body, found := otherCallersBody(staleDocsRequest(t, h, RoleReviewer).Brief); found {
				t.Errorf("reviewer brief holds the section:\n%s", body)
			}
		})
	}
}

// TestOtherCallersSectionLimits checks the caps: at most baseOverlayLimit rows,
// then at most 3 callers in each row.
func TestOtherCallersSectionLimits(t *testing.T) {
	var src strings.Builder
	src.WriteString("package engine\n\nimport \"example.com/m/internal/claude\"\n\nfunc run() {\n")
	for i := 0; i < baseOverlayLimit+3; i++ {
		src.WriteString("\t_ = claude.Classify(\"x\")\n")
	}
	src.WriteString("}\n")
	files := map[string]string{
		"go.mod":                      ocGoMod,
		"internal/claude/classify.go": ocClassify,
		"internal/engine/runner.go":   src.String(),
		"internal/other/o1.go":        ocOther,
		"internal/other/o2.go":        ocOther,
		"internal/other/o3.go":        ocOther,
		"internal/other/o4.go":        ocOther,
	}
	h := ucsReviewerHarness(t, files, "internal/engine/runner.go\x00", nil)
	requireState(t, h.start(), runrec.StateAwaitingApproval)
	body, found := otherCallersBody(staleDocsRequest(t, h, RoleReviewer).Brief)
	if !found {
		t.Fatal("reviewer brief lacks the section")
	}
	if n := strings.Count(body, "\n- `"); n != baseOverlayLimit {
		t.Errorf("section lists %d rows, want %d:\n%s", n, baseOverlayLimit, body)
	}
	if !strings.Contains(body, "3 more calls left out") {
		t.Errorf("section does not count the rows left out:\n%s", body)
	}
	if !strings.Contains(body, "`internal/other/o3.go:6`, and 1 more") {
		t.Errorf("row does not cap its callers at 3:\n%s", body)
	}
}

func TestOtherCallersSectionIncompleteWhenFileUnparsable(t *testing.T) {
	files := map[string]string{
		"go.mod":                      ocGoMod,
		"internal/engine/runner.go":   ocRunner,
		"internal/claude/classify.go": ocClassify,
		"internal/other/broken.go":    "package other\n\nfunc Use( {\n",
		"internal/engine/bad.go":      "package engine\n\nfunc (\n",
	}
	h := ucsReviewerHarness(t, files, "internal/engine/runner.go\x00internal/engine/bad.go\x00", nil)
	rec := requireState(t, h.start(), runrec.StateAwaitingApproval)
	if rec.Pending != nil {
		t.Errorf("the run paused: %+v", rec.Pending)
	}
	body, found := otherCallersBody(staleDocsRequest(t, h, RoleReviewer).Brief)
	if !found || !strings.Contains(body, "Check incomplete: ork could not read `internal/engine/bad.go`, `internal/other/broken.go`.") {
		t.Errorf("section does not name the unparsable file (found %v):\n%s", found, body)
	}
}
