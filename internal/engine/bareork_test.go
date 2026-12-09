// SPDX-License-Identifier: GPL-3.0-or-later

package engine

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestBareOrkCheckWarnings(t *testing.T) {
	body := "- `ork api spec S10`\n- `ORK_X=1 ork status`\n- `go -C . run ./cmd/ork api spec S10`\n"
	raw, err := json.Marshal(map[string]any{"slice": map[string]any{"sections": []map[string]string{
		{"heading": "Check", "body": body},
	}}})
	if err != nil {
		t.Fatal(err)
	}
	checkout := t.TempDir()
	if err := os.MkdirAll(filepath.Join(checkout, "cmd", "ork"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(checkout, "cmd", "ork", "main.go"), []byte("package main\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	const tail = `: it runs the installed ork, not this slice's build; write "go -C DIR run ./cmd/ork ARGS" with DIR the worktree`
	want := []string{
		`Check entry "ork api spec S10"` + tail,
		`Check entry "ORK_X=1 ork status"` + tail,
	}
	if got := BareOrkCheckWarnings(string(raw), checkout); !reflect.DeepEqual(got, want) {
		t.Errorf("with cmd/ork: got %q, want %q", got, want)
	}
	if got := BareOrkCheckWarnings(string(raw), t.TempDir()); len(got) != 0 {
		t.Errorf("without cmd/ork: got %q, want none", got)
	}
}
