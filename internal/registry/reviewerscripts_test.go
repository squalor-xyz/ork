// SPDX-License-Identifier: GPL-3.0-or-later

package registry

import (
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"
)

// TestValidateReviewerScripts checks the reviewer_scripts list (S1123; adj
// 1266): a clean relative path inside the project, unique, with no character a
// shell word may not hold. Load refuses a bad list too.
func TestValidateReviewerScripts(t *testing.T) {
	for _, scripts := range [][]string{nil, {}, {"parity/drift/extract.py"}} {
		if err := ValidateReviewerScripts(scripts); err != nil {
			t.Errorf("ValidateReviewerScripts(%q) = %v, want nil", scripts, err)
		}
	}
	bad := map[string][]string{
		"blank item":     {""},
		"absolute path":  {"/abs/a.py"},
		"dot":            {"."},
		"leaves project": {"../a.py"},
		"unclean":        {"./a.py"},
		"duplicate":      {"a.py", "a.py"},
		"white space":    {"a b.py"},
		"double quote":   {`a"b.py`},
		"single quote":   {"a'b.py"},
		"comma":          {"a,b.py"},
		"star":           {"a*.py"},
		"question mark":  {"a?.py"},
		"bracket":        {"a[1].py"},
		"shell operator": {"a|b.py"},
		"backslash":      {`a\b.py`},
	}
	for name, scripts := range bad {
		err := ValidateReviewerScripts(scripts)
		if err == nil || !strings.HasPrefix(err.Error(), "reviewer_scripts") {
			t.Errorf("%s: ValidateReviewerScripts(%q) = %v, want an error starting with reviewer_scripts", name, scripts, err)
		}
	}

	path := filepath.Join(t.TempDir(), "projects.json")
	f := &File{Version: Version, Projects: []Project{{Name: "p", Path: "/p", ReviewerScripts: []string{"/abs/a.py"}}}}
	raw, err := json.Marshal(f)
	if err != nil {
		t.Fatal(err)
	}
	writeFile(t, path, raw)
	if _, err := Load(path); err == nil {
		t.Fatal("Load accepted a registry whose reviewer_scripts item is absolute")
	}
}
