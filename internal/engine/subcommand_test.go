// SPDX-License-Identifier: GPL-3.0-or-later

package engine

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestMissingSubcommandWarnings(t *testing.T) {
	binDir := t.TempDir()
	log := filepath.Join(t.TempDir(), "probes.log")
	slicer := `#!/bin/sh
printf '%s\n' "slicer $*" >> "$STUB_LOG"
case "$*" in
  "changelog --help"|"changelog add --help"|"show --help"|"note --help"|"check --help") exit 0 ;;
  "find "*"--help") exit 0 ;;
  *) exit 2 ;;
esac
`
	adj := `#!/bin/sh
printf '%s\n' "adj $*" >> "$STUB_LOG"
case "$*" in
  "check --help") exit 0 ;;
  *) exit 2 ;;
esac
`
	for name, script := range map[string]string{"slicer": slicer, "adj": adj} {
		if err := os.WriteFile(filepath.Join(binDir, name), []byte(script), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("PATH", binDir+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("STUB_LOG", log)

	cases := []struct {
		name    string
		entry   string
		want    []string
		wantLog []string
	}{
		{
			name:  "missing second word",
			entry: "slicer changelog check S1",
			want:  []string{`Check entry "slicer changelog check S1": slicer has no subcommand "changelog check" (slicer changelog check --help exited 2)`},
			wantLog: []string{
				"slicer changelog --help",
				"slicer changelog check --help",
			},
		},
		{
			name:    "valid two words",
			entry:   "slicer changelog add S1 --text 'x'",
			wantLog: []string{"slicer changelog --help", "slicer changelog add --help"},
		},
		{
			name:    "positional is not a subcommand word",
			entry:   "slicer show S05 --root DIR",
			wantLog: []string{"slicer show --help"},
		},
		{
			name:    "flag value is not probed",
			entry:   "slicer note S1 --text check",
			wantLog: []string{"slicer note --help"},
		},
		{
			name:  "leading flag",
			entry: "slicer --root DIR show S1",
		},
		{
			name:    "positional help accepted",
			entry:   "slicer find widget",
			wantLog: []string{"slicer find --help", "slicer find widget --help"},
		},
		{
			name:    "adj missing",
			entry:   "adj nosuch",
			want:    []string{`Check entry "adj nosuch": adj has no subcommand "nosuch" (adj nosuch --help exited 2)`},
			wantLog: []string{"adj nosuch --help"},
		},
		{
			name:    "adj one word deep",
			entry:   "adj check nosuch",
			wantLog: []string{"adj check --help"},
		},
		{
			name:  "second simple command",
			entry: "slicer check && slicer changelog check",
			want:  []string{`Check entry "slicer check && slicer changelog check": slicer has no subcommand "changelog check" (slicer changelog check --help exited 2)`},
			wantLog: []string{
				"slicer check --help",
				"slicer changelog --help",
				"slicer changelog check --help",
			},
		},
		{
			name:  "quoted executable",
			entry: "'slicer' changelog check S1",
			want:  []string{`Check entry "'slicer' changelog check S1": slicer has no subcommand "changelog check" (slicer changelog check --help exited 2)`},
			wantLog: []string{
				"slicer changelog --help",
				"slicer changelog check --help",
			},
		},
		{
			name:  "other tool",
			entry: "git nosuch",
		},
		{
			name:  "human check",
			entry: "[HUMAN CHECK] `slicer changelog check`",
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			_ = os.Remove(log)
			body := "- `" + c.entry + "`\n"
			if strings.HasPrefix(c.entry, "[HUMAN CHECK]") {
				body = "- " + c.entry + "\n"
			}
			raw, err := json.Marshal(map[string]any{"slice": map[string]any{"sections": []map[string]string{
				{"heading": "Check", "body": body},
			}}})
			if err != nil {
				t.Fatal(err)
			}
			got := MissingSubcommandWarnings(context.Background(), string(raw), t.TempDir())
			if !reflect.DeepEqual(got, c.want) {
				t.Errorf("warnings got %q, want %q", got, c.want)
			}
			data, _ := os.ReadFile(log)
			var probes []string
			for _, line := range strings.Split(strings.TrimSpace(string(data)), "\n") {
				if line != "" {
					probes = append(probes, line)
				}
			}
			if !reflect.DeepEqual(probes, c.wantLog) {
				t.Errorf("probes got %q, want %q", probes, c.wantLog)
			}
		})
	}
}
