// SPDX-License-Identifier: GPL-3.0-or-later

package cli

import (
	"os"
	"path/filepath"
	"strconv"
	"testing"
)

func TestAPIRefsMatch(t *testing.T) {
	app := apiFixture(t)
	dir, err := app.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "use.go"), []byte("package sample\n\nfunc Use() {\n\tDraw()\n}\nfunc Other() { Draw() }\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, jsonOutput := range []bool{false, true} {
		t.Run(strconv.FormatBool(jsonOutput), func(t *testing.T) {
			args := []string{"api", "refs", "Draw", "--match", "Use"}
			if jsonOutput {
				args = append(args, "--json")
			}
			code, stdout, stderr := run(t, app, args...)
			if code != 0 || stderr != "" {
				t.Fatalf("json %t: exit %d stderr %q", jsonOutput, code, stderr)
			}
			if !jsonOutput {
				if stdout != "use.go:4  Use\n" {
					t.Fatalf("text = %q, want use.go:4  Use", stdout)
				}
				return
			}
			var doc struct {
				Items []struct {
					Path string `json:"path"`
					Line int    `json:"line"`
					In   string `json:"in"`
				} `json:"items"`
			}
			mustJSON(t, stdout, &doc)
			if len(doc.Items) != 1 || doc.Items[0].Path != "use.go" || doc.Items[0].Line != 4 || doc.Items[0].In != "Use" {
				t.Fatalf("json items = %+v", doc.Items)
			}
		})
	}
}
