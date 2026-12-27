// SPDX-License-Identifier: GPL-3.0-or-later

package cli

import (
	"reflect"
	"strings"
	"testing"

	"github.com/squalor-xyz/ork/internal/daemon"
	"github.com/squalor-xyz/ork/internal/registry"
)

func TestSettingsSetAndShow(t *testing.T) {
	keep := registry.Project{Name: "keep", Path: "/p/keep", Cap: 2, EnvironmentLines: []string{"x"}}
	w := newWorld(t, stubSource{}, keep)
	f, err := registry.Load(w.regPath)
	if err != nil {
		t.Fatal(err)
	}
	f.DaemonIdleMinutes = 15
	if err := registry.Save(w.regPath, f); err != nil {
		t.Fatal(err)
	}

	code, stdout, stderr := run(t, w.app, "settings", "set", "--global-cap", "6", "--daemon-idle-minutes", "0")
	if code != 0 || stdout != "updated settings: global_cap=6, daemon_idle_minutes=unset\n" {
		t.Fatalf("set: exit %d\nstdout: %q\nstderr: %q", code, stdout, stderr)
	}
	saved, err := registry.Load(w.regPath)
	if err != nil {
		t.Fatal(err)
	}
	if saved.GlobalCap != 6 || saved.DaemonIdleMinutes != 0 || !reflect.DeepEqual(saved.Projects, []registry.Project{keep}) {
		t.Fatalf("saved: %+v", saved)
	}

	code, stdout, stderr = run(t, w.app, "settings", "show")
	if code != 0 || stdout != "global_cap=6 (effective 6)\nlocal_slot_cap=unset (effective 2)\ndaemon_idle_minutes=unset (effective 10)\nowner=unset\nfile_answers=on\ndashboard_artifact=unset\n"+outLineDefault+"\n" {
		t.Fatalf("show: exit %d\nstdout: %q\nstderr: %q", code, stdout, stderr)
	}

	code, stdout, _ = run(t, w.app, "settings", "show", "--json")
	var shown struct{ Settings daemon.SettingsResult }
	mustJSON(t, stdout, &shown)
	if code != 0 || !reflect.DeepEqual(shown.Settings, withOutDefaults(daemon.SettingsResult{GlobalCap: 6, EffectiveGlobalCap: 6, EffectiveDaemonIdleMinutes: 10, FileAnswers: true})) {
		t.Fatalf("show --json: exit %d: %s", code, stdout)
	}
	if !strings.Contains(stdout, `"settings": {`) || !strings.Contains(stdout, `"effective_global_cap": 6`) {
		t.Fatalf("show --json shape: %s", stdout)
	}

	// One field alone leaves the other; --json prints the result of a set.
	code, stdout, _ = run(t, w.app, "settings", "set", "--daemon-idle-minutes", "20", "--json")
	var set struct{ Settings daemon.SettingsResult }
	mustJSON(t, stdout, &set)
	if code != 0 || !reflect.DeepEqual(set.Settings, withOutDefaults(daemon.SettingsResult{GlobalCap: 6, DaemonIdleMinutes: 20, EffectiveGlobalCap: 6, EffectiveDaemonIdleMinutes: 20, FileAnswers: true})) {
		t.Fatalf("set --json: exit %d: %s", code, stdout)
	}

	// 0 clears the cap; the default shows as the effective value.
	code, stdout, _ = run(t, w.app, "settings", "set", "--global-cap", "0")
	if code != 0 || stdout != "updated settings: global_cap=unset\n" {
		t.Fatalf("clear: exit %d: %q", code, stdout)
	}
	code, stdout, _ = run(t, w.app, "settings", "show")
	if code != 0 || stdout != "global_cap=unset (effective 2)\nlocal_slot_cap=unset (effective 2)\ndaemon_idle_minutes=20 (effective 20)\nowner=unset\nfile_answers=on\ndashboard_artifact=unset\n"+outLineDefault+"\n" {
		t.Fatalf("show after clear: exit %d: %q", code, stdout)
	}

	// --vendor-out-minutes is repeatable, is stored, and shows with the effective lengths (S1533; adj 1043).
	code, stdout, stderr = run(t, w.app, "settings", "set", "--vendor-out-minutes", "codex=120", "--vendor-out-minutes", "claude=30")
	if code != 0 || stdout != "updated settings: vendor_out_minutes=claude=30,codex=120\n" {
		t.Fatalf("set vendor-out-minutes: exit %d\nstdout: %q\nstderr: %q", code, stdout, stderr)
	}
	if saved, _ = registry.Load(w.regPath); !reflect.DeepEqual(saved.VendorOutMinutes, map[string]int{"claude": 30, "codex": 120}) {
		t.Fatalf("saved: %v", saved.VendorOutMinutes)
	}
	code, stdout, _ = run(t, w.app, "settings", "show")
	const stored = "vendor_out_minutes=claude=30,codex=120 (effective claude=30 claude-local=60 codex=120 codex-local=60 grok=60 grok-local=60)\n"
	if code != 0 || !strings.HasSuffix(stdout, "dashboard_artifact=unset\n"+stored) {
		t.Fatalf("show with lengths: exit %d: %q", code, stdout)
	}
	// 0 restores the default for that vendor.
	code, stdout, _ = run(t, w.app, "settings", "set", "--vendor-out-minutes", "claude=0")
	if code != 0 || stdout != "updated settings: vendor_out_minutes=codex=120\n" {
		t.Fatalf("clear one: exit %d: %q", code, stdout)
	}
	code, stdout, _ = run(t, w.app, "settings", "set", "--vendor-out-minutes", "codex=0")
	if code != 0 || stdout != "updated settings: vendor_out_minutes=unset\n" {
		t.Fatalf("clear all: exit %d: %q", code, stdout)
	}
	// The daemon refuses a vendor it does not know.
	code, _, stderr = run(t, w.app, "settings", "set", "--vendor-out-minutes", "gemini=10")
	if code == 0 || !strings.Contains(stderr, "gemini") {
		t.Fatalf("unknown vendor: exit %d: %q", code, stderr)
	}

	// --local-slot-cap is stored and shown; a negative value is refused (S2138; adj 1342).
	code, stdout, _ = run(t, w.app, "settings", "set", "--local-slot-cap", "3")
	if code != 0 || stdout != "updated settings: local_slot_cap=3\n" {
		t.Fatalf("set local-slot-cap: exit %d: %q", code, stdout)
	}
	code, stdout, _ = run(t, w.app, "settings", "show", "local-slot-cap")
	if code != 0 || stdout != "3\n" {
		t.Fatalf("show local-slot-cap: exit %d: %q", code, stdout)
	}
	code, _, stderr = run(t, w.app, "settings", "set", "--local-slot-cap", "-1")
	if code == 0 || !strings.Contains(stderr, "--local-slot-cap must not be negative") {
		t.Fatalf("negative local-slot-cap: exit %d: %q", code, stderr)
	}
}

// outLineDefault is the settings show line when no length is stored (S1533).
const outLineDefault = "vendor_out_minutes=unset (effective claude=60 claude-local=60 codex=120 codex-local=60 grok=60 grok-local=60)"

// withOutDefaults sets the effective lengths of a result with nothing stored.
func withOutDefaults(r daemon.SettingsResult) daemon.SettingsResult {
	r.EffectiveVendorOutMinutes = map[string]int{"claude": 60, "claude-local": 60, "codex": 120, "codex-local": 60, "grok": 60, "grok-local": 60}
	r.EffectiveLocalSlotCap = 2
	return r
}

// The owner and whether answers are filed are set and shown with the other
// settings (S314, *proposed*; owner decision owner.setting-command).
func TestSettingsSetOwnerAndFileAnswers(t *testing.T) {
	w := newWorld(t, stubSource{}, registry.Project{Name: "keep", Path: "/p/keep"})
	code, stdout, stderr := run(t, w.app, "settings", "set", "--owner", "Jon Robbins", "--file-answers", "off")
	if code != 0 || stdout != "updated settings: owner=Jon Robbins, file_answers=off\n" {
		t.Fatalf("set: exit %d\nstdout: %q\nstderr: %q", code, stdout, stderr)
	}
	saved, err := registry.Load(w.regPath)
	if err != nil {
		t.Fatal(err)
	}
	if saved.Owner != "Jon Robbins" || saved.FileAnswersOn() {
		t.Fatalf("saved: %q %v", saved.Owner, saved.FileAnswers)
	}
	code, stdout, _ = run(t, w.app, "settings", "show")
	if code != 0 || !strings.Contains(stdout, "owner=Jon Robbins\nfile_answers=off\n") {
		t.Fatalf("show: exit %d: %q", code, stdout)
	}
	code, stdout, _ = run(t, w.app, "settings", "show", "--json")
	var shown struct{ Settings daemon.SettingsResult }
	mustJSON(t, stdout, &shown)
	if code != 0 || shown.Settings.Owner != "Jon Robbins" || shown.Settings.FileAnswers {
		t.Fatalf("show --json: exit %d: %s", code, stdout)
	}
	// An empty owner clears it; on turns filing back on.
	code, stdout, _ = run(t, w.app, "settings", "set", "--owner", "", "--file-answers", "on")
	if code != 0 || stdout != "updated settings: owner=unset, file_answers=on\n" {
		t.Fatalf("clear: exit %d: %q", code, stdout)
	}
	if saved, _ = registry.Load(w.regPath); saved.Owner != "" || !saved.FileAnswersOn() {
		t.Fatalf("saved after clear: %q %v", saved.Owner, saved.FileAnswers)
	}
}

// settings show KEY prints one bare effective value (S1777).
func TestSettingsShowKey(t *testing.T) {
	w := newWorld(t, stubSource{}, registry.Project{Name: "keep", Path: "/p/keep"})
	run(t, w.app, "settings", "set", "--owner", "Jon")
	for _, tc := range []struct{ key, want string }{
		{"global-cap", "2\n"},
		{"daemon-idle-minutes", "10\n"},
		{"local-slot-cap", "2\n"},
		{"owner", "Jon\n"},
		{"file-answers", "on\n"},
		{"dashboard-artifact", "unset\n"},
		{"vendor-out-minutes", "claude=60 claude-local=60 codex=120 codex-local=60 grok=60 grok-local=60\n"},
	} {
		code, stdout, stderr := run(t, w.app, "settings", "show", tc.key)
		if code != 0 || stdout != tc.want {
			t.Errorf("show %s: exit %d stdout %q stderr %q, want %q", tc.key, code, stdout, stderr, tc.want)
		}
	}
	code, stdout, _ := run(t, w.app, "settings", "show", "global-cap", "--json")
	var one struct {
		Key   string
		Value int
	}
	mustJSON(t, stdout, &one)
	if code != 0 || one.Key != "global-cap" || one.Value != 2 || strings.Contains(stdout, `"2"`) {
		t.Errorf("show --json: exit %d: %s", code, stdout)
	}
	code, _, stderr := run(t, w.app, "settings", "show", "nope")
	if code != 2 {
		t.Errorf("unknown key: exit %d", code)
	}
	for _, k := range []string{"global-cap", "daemon-idle-minutes", "local-slot-cap", "owner", "file-answers", "dashboard-artifact", "vendor-out-minutes"} {
		if !strings.Contains(stderr, k) {
			t.Errorf("unknown key message lacks %s: %q", k, stderr)
		}
	}
	if code, _, _ := run(t, w.app, "settings", "show", "owner", "extra"); code != 2 {
		t.Errorf("two arguments: exit %d", code)
	}
}

func TestSettingsIncreaseDecrease(t *testing.T) {
	w := newWorld(t, stubSource{}, registry.Project{Name: "keep", Path: "/p/keep"})
	step := func(args ...string) (int, string, string) {
		return run(t, w.app, append([]string{"settings"}, args...)...)
	}
	for _, tc := range []struct {
		args []string
		want string
	}{
		{[]string{"increase", "--global-cap", "1"}, "3\n"},
		{[]string{"increase", "--global-cap", "-1"}, "2\n"},
		{[]string{"decrease", "--global-cap", "1"}, "1\n"},
		{[]string{"increase", "--daemon-idle-minutes", "5"}, "15\n"},
	} {
		code, stdout, stderr := step(tc.args...)
		if code != 0 || stdout != tc.want {
			t.Errorf("%v: exit %d stdout %q stderr %q, want %q", tc.args, code, stdout, stderr, tc.want)
		}
	}
	if saved, _ := registry.Load(w.regPath); saved.GlobalCap != 1 || saved.DaemonIdleMinutes != 15 {
		t.Fatalf("saved: %+v", saved)
	}
	code, stdout, _ := step("increase", "--global-cap", "2", "--json")
	var one struct {
		Key   string
		Value int
	}
	mustJSON(t, stdout, &one)
	if code != 0 || one.Key != "global-cap" || one.Value != 3 {
		t.Errorf("--json: exit %d: %s", code, stdout)
	}
	step("decrease", "--global-cap", "2")
	for _, args := range [][]string{
		{"decrease", "--global-cap", "1"},
		{"increase", "--global-cap", "-5"},
		{"increase", "--owner", "x"},
		{"increase"},
		{"increase", "--global-cap", "1", "--daemon-idle-minutes", "1"},
		{"decrease", "extra", "--global-cap", "1"},
	} {
		if code, _, stderr := step(args...); code == 0 {
			t.Errorf("%v: exit 0, stderr %q", args, stderr)
		}
	}
	if _, _, stderr := step("increase"); !strings.Contains(stderr, "--global-cap") || !strings.Contains(stderr, "--daemon-idle-minutes") {
		t.Errorf("no flag message: %q", stderr)
	}
	if saved, _ := registry.Load(w.regPath); saved.GlobalCap != 1 {
		t.Fatalf("a refused step changed global_cap: %+v", saved)
	}
}

func TestSettingsUsage(t *testing.T) {
	w := newWorld(t, stubSource{}, registry.Project{Name: "keep", Path: "/p/keep"})
	starts := w.starts.Load()
	for _, tc := range []struct {
		args []string
		want string
	}{
		{[]string{"settings"}, "settings needs show, set, increase or decrease"},
		{[]string{"settings", "nope"}, `unknown settings command "nope"`},
		{[]string{"settings", "set"}, "needs at least one flag (--global-cap, --daemon-idle-minutes, --local-slot-cap, --owner, --file-answers, --dashboard-artifact, --vendor-out-minutes)"},
		{[]string{"settings", "set", "--vendor-out-minutes", "codex"}, "want VENDOR=N"},
		{[]string{"settings", "set", "--vendor-out-minutes", "codex=x"}, "want VENDOR=N with N a whole number"},
		{[]string{"settings", "set", "--vendor-out-minutes", "codex=-5"}, "want VENDOR=N with N a whole number"},
		{[]string{"settings", "set", "--vendor-out-minutes", "=5"}, "want VENDOR=N"},
		{[]string{"settings", "set", "--file-answers", "maybe"}, "--file-answers must be on or off"},
		{[]string{"settings", "set", "--global-cap", "-1"}, "--global-cap must not be negative"},
		{[]string{"settings", "set", "--daemon-idle-minutes", "-5"}, "--daemon-idle-minutes must not be negative"},
		{[]string{"settings", "set", "--global-cap", "many"}, `invalid value "many" for flag -global-cap`},
		{[]string{"settings", "set", "--nope", "1"}, "flag provided but not defined: -nope"},
		{[]string{"settings", "set", "extra", "--global-cap", "1"}, "settings set takes no arguments"},
		{[]string{"settings", "show", "extra"}, `unknown setting "extra"`},
	} {
		code, _, stderr := run(t, w.app, tc.args...)
		if code != 2 || !strings.Contains(stderr, "settings") || !strings.Contains(stderr, tc.want) {
			t.Errorf("%v: exit %d: %q, want %q", tc.args, code, stderr, tc.want)
		}
	}
	if w.starts.Load() != starts {
		t.Fatal("a usage error started the daemon")
	}
	if saved, _ := registry.Load(w.regPath); saved.GlobalCap != 0 || saved.DaemonIdleMinutes != 0 {
		t.Fatalf("a usage error changed the registry: %+v", saved)
	}
}
