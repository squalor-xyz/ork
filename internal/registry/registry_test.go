// SPDX-License-Identifier: GPL-3.0-or-later

package registry

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

// stateExample returns the projects.json example from docs/state.md, so the
// test follows the document.
func stateExample(t *testing.T) []byte {
	t.Helper()
	doc, err := os.ReadFile(filepath.Join("..", "..", "docs", "state.md"))
	if err != nil {
		t.Fatal(err)
	}
	text := string(doc)
	_, rest, ok := strings.Cut(text, "## projects.json")
	if !ok {
		t.Fatal("docs/state.md has no projects.json section")
	}
	_, rest, ok = strings.Cut(rest, "```json\n")
	if !ok {
		t.Fatal("projects.json section has no json block")
	}
	block, _, ok := strings.Cut(rest, "```")
	if !ok {
		t.Fatal("projects.json json block is not closed")
	}
	return []byte(block)
}

func asAny(t *testing.T, data []byte) any {
	t.Helper()
	var v any
	if err := json.Unmarshal(data, &v); err != nil {
		t.Fatalf("not json: %v\n%s", err, data)
	}
	return v
}

func writeFile(t *testing.T, path string, data []byte) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}
}

func dirNames(t *testing.T, dir string) []string {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, e := range entries {
		names = append(names, e.Name())
	}
	return names
}

func TestRegistryRoundTripsContractProbe(t *testing.T) {
	path := filepath.Join(t.TempDir(), "projects.json")
	writeFile(t, path, []byte(`{"version":3,"projects":[{"name":"demo","path":"/p/demo"}]}`))
	f, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if f.Projects[0].ContractProbe != "" {
		t.Fatal("missing probe was not empty")
	}
	for _, value := range []string{"probe relay", ""} {
		f.Projects[0].ContractProbe = value
		if err := Save(path, f); err != nil {
			t.Fatal(err)
		}
		b, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(b), `"contract_probe"`) != (value != "") {
			t.Fatalf("probe JSON: %s", b)
		}
		got, err := Load(path)
		if err != nil {
			t.Fatal(err)
		}
		if got.Projects[0].ContractProbe != value {
			t.Fatalf("loaded probe %q, want %q", got.Projects[0].ContractProbe, value)
		}
	}
}

func TestRoundTripKeepsEveryField(t *testing.T) {
	example := stateExample(t)
	dir := t.TempDir()
	in := filepath.Join(dir, "in", "projects.json")
	out := filepath.Join(dir, "out", "projects.json")
	writeFile(t, in, example)

	f, err := Load(in)
	if err != nil {
		t.Fatal(err)
	}
	if f.Version != 3 || f.GlobalCap != 2 || f.DaemonIdleMinutes != 10 || len(f.Projects) != 1 {
		t.Fatalf("loaded: %+v", f)
	}
	if f.Owner != "Jon Robbins" || f.FileAnswers == nil || *f.FileAnswers || f.FileAnswersOn() {
		t.Fatalf("owner and file_answers: the docs example sets Jon Robbins and false, the file has %q and %v", f.Owner, f.FileAnswers)
	}
	p := f.Projects[0]
	if p.Name != "DataBall" || p.Adj || p.Cap != 2 || p.CheckMinutes != 10 ||
		p.CheckCommand != "dotnet test" || p.WorktreePattern != ".worktrees/{id}" ||
		p.BranchPattern != "{id}" || len(p.EnvironmentLines) != 2 ||
		p.Budgets.Minutes != 120 || p.Budgets.Tokens != 2000000 {
		t.Fatalf("project fields: %+v", p)
	}
	if got := p.Permissions["reviewer"]; got.Preset != "read-only" {
		t.Fatalf("reviewer permission: %+v", got)
	}
	if got := p.Permissions["implementer"]; len(got.Allow) != 4 || got.Allow[2] != "Bash(dotnet test*)" {
		t.Fatalf("implementer permission: %+v", got)
	}
	if p.VendorEnv["codex"]["VENDOR_CODEX_NETWORK"] != "1" {
		t.Fatalf("vendor_env: %+v", p.VendorEnv)
	}
	if p.UIDoc != "docs/ui.md" {
		t.Fatalf("ui_doc: the docs example sets docs/ui.md, the project has %q", p.UIDoc)
	}
	if !reflect.DeepEqual(p.SpecCheckRows, []string{"r16", "r24"}) {
		t.Fatalf("spec_check_rows: the docs example sets r16 and r24, the project has %q", p.SpecCheckRows)
	}
	if !p.Push {
		t.Fatalf("push: the docs example sets it, the project has %v", p.Push)
	}

	if err := Save(out, f); err != nil {
		t.Fatal(err)
	}
	saved, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(asAny(t, saved), asAny(t, example)) {
		t.Fatalf("saved file differs from the docs/state.md example\nsaved:\n%s", saved)
	}
	if !bytes.HasSuffix(saved, []byte("\n")) {
		t.Fatal("saved file does not end in a newline")
	}
}

// The push setting is off unless the file turns it on, and ork writes it
// only for a project that has it on (S119, adj 162).
func TestPushIsOffByDefaultAndOnlyWrittenWhenOn(t *testing.T) {
	path := filepath.Join(t.TempDir(), "projects.json")
	f := &File{Version: Version, Projects: []Project{{Name: "a", Path: "/p/a"}, {Name: "b", Path: "/p/b", Push: true}}}
	if err := Save(path, f); err != nil {
		t.Fatal(err)
	}
	saved, _ := os.ReadFile(path)
	if strings.Count(string(saved), `"push"`) != 1 || !strings.Contains(string(saved), `"push": true`) {
		t.Fatalf("push is written for a project that has it off, or not for one that has it on:\n%s", saved)
	}
	back, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if back.Projects[0].Push || !back.Projects[1].Push {
		t.Fatalf("loaded push: %v %v", back.Projects[0].Push, back.Projects[1].Push)
	}
}

func TestRegistryRoundTripsWakeCommit(t *testing.T) {
	path := filepath.Join(t.TempDir(), "projects.json")
	if err := Save(path, &File{Version: Version, Projects: []Project{{Name: "a", Path: "/p/a", WakeCommit: true}, {Name: "b", Path: "/p/b"}}}); err != nil {
		t.Fatal(err)
	}
	saved, _ := os.ReadFile(path)
	if strings.Count(string(saved), `"wake_commit"`) != 1 || !strings.Contains(string(saved), `"wake_commit": true`) {
		t.Fatalf("wake_commit written wrong:\n%s", saved)
	}
	back, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if !back.Projects[0].WakeCommit || back.Projects[1].WakeCommit {
		t.Fatalf("loaded wake_commit: %v %v", back.Projects[0].WakeCommit, back.Projects[1].WakeCommit)
	}
	if err := Save(path, &File{Version: Version, Projects: []Project{{Name: "a", Path: "/p/a"}}}); err != nil {
		t.Fatal(err)
	}
	saved, _ = os.ReadFile(path)
	if strings.Contains(string(saved), "wake_commit") {
		t.Fatalf("saving false wrote wake_commit:\n%s", saved)
	}
	back, err = Load(path)
	if err != nil || back.Projects[0].WakeCommit {
		t.Fatalf("a file without the key loaded %v (%v)", back.Projects[0].WakeCommit, err)
	}
}

// S1821 (adj 1220): wake_refile is written only when on, survives a save and load,
// and a file without the key loads as off.
func TestRegistryRoundTripsWakeRefile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "projects.json")
	if err := Save(path, &File{Version: Version, Projects: []Project{{Name: "a", Path: "/p/a", WakeRefile: true}, {Name: "b", Path: "/p/b"}}}); err != nil {
		t.Fatal(err)
	}
	saved, _ := os.ReadFile(path)
	if strings.Count(string(saved), `"wake_refile"`) != 1 || !strings.Contains(string(saved), `"wake_refile": true`) {
		t.Fatalf("wake_refile written wrong:\n%s", saved)
	}
	back, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if !back.Projects[0].WakeRefile || back.Projects[1].WakeRefile {
		t.Fatalf("loaded wake_refile: %v %v", back.Projects[0].WakeRefile, back.Projects[1].WakeRefile)
	}
	if err := Save(path, &File{Version: Version, Projects: []Project{{Name: "a", Path: "/p/a"}}}); err != nil {
		t.Fatal(err)
	}
	saved, _ = os.ReadFile(path)
	if strings.Contains(string(saved), "wake_refile") {
		t.Fatalf("saving false wrote wake_refile:\n%s", saved)
	}
	back, err = Load(path)
	if err != nil || back.Projects[0].WakeRefile {
		t.Fatalf("a file without the key loaded %v (%v)", back.Projects[0].WakeRefile, err)
	}
}

func TestRegistryRoundTripsFileLater(t *testing.T) {
	path := filepath.Join(t.TempDir(), "projects.json")
	if err := Save(path, &File{Version: Version, Projects: []Project{{Name: "a", Path: "/p/a", FileLater: true}, {Name: "b", Path: "/p/b"}}}); err != nil {
		t.Fatal(err)
	}
	saved, _ := os.ReadFile(path)
	if strings.Count(string(saved), `"file_later"`) != 1 || !strings.Contains(string(saved), `"file_later": true`) {
		t.Fatalf("file_later written wrong:\n%s", saved)
	}
	back, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if !back.Projects[0].FileLater || back.Projects[1].FileLater {
		t.Fatalf("loaded file_later: %v %v", back.Projects[0].FileLater, back.Projects[1].FileLater)
	}
	if err := Save(path, &File{Version: Version, Projects: []Project{{Name: "a", Path: "/p/a"}}}); err != nil {
		t.Fatal(err)
	}
	saved, _ = os.ReadFile(path)
	if strings.Contains(string(saved), "file_later") {
		t.Fatalf("saving false wrote file_later:\n%s", saved)
	}
	back, err = Load(path)
	if err != nil || back.Projects[0].FileLater {
		t.Fatalf("a file without the key loaded %v (%v)", back.Projects[0].FileLater, err)
	}
}

// no_verify_check is written only for a project that has it on, and read back
// (S295, *proposed*).
func TestNoVerifyCheckIsOnlyWrittenWhenOn(t *testing.T) {
	path := filepath.Join(t.TempDir(), "projects.json")
	f := &File{Version: Version, Projects: []Project{{Name: "a", Path: "/p/a", CheckCommand: "go test"}, {Name: "b", Path: "/p/b", CheckCommand: "go test", NoVerifyCheck: true}}}
	if err := Save(path, f); err != nil {
		t.Fatal(err)
	}
	saved, _ := os.ReadFile(path)
	if strings.Count(string(saved), `"no_verify_check"`) != 1 || !strings.Contains(string(saved), `"no_verify_check": true`) {
		t.Fatalf("no_verify_check is written for a project that has it off, or not for one that has it on:\n%s", saved)
	}
	back, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if back.Projects[0].NoVerifyCheck || !back.Projects[1].NoVerifyCheck {
		t.Fatalf("loaded: %v %v", back.Projects[0].NoVerifyCheck, back.Projects[1].NoVerifyCheck)
	}
}

func TestSaveKeepsAdjFalse(t *testing.T) {
	path := filepath.Join(t.TempDir(), "projects.json")
	f := &File{Version: Version, Projects: []Project{{Name: "a", Path: "/p/a", Adj: false}}}
	if err := Save(path, f); err != nil {
		t.Fatal(err)
	}
	saved, _ := os.ReadFile(path)
	if !strings.Contains(string(saved), `"adj": false`) {
		t.Fatalf("adj false is not written:\n%s", saved)
	}
}

func TestUnknownVersionRefused(t *testing.T) {
	for _, tc := range []struct {
		name, body, want string
		got              int
	}{
		{"newer", `{"version": 4, "projects": [], "future_field": true}`, "version 4", 4},
		{"missing", `{"projects": []}`, "version 0", 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "projects.json")
			writeFile(t, path, []byte(tc.body))
			_, err := Load(path)
			if err == nil {
				t.Fatal("Load accepted an unknown version")
			}
			if !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("error does not name the version: %v", err)
			}
			var ve *VersionError
			if !errors.As(err, &ve) || ve.Got != tc.got {
				t.Fatalf("not a *VersionError with Got=%d: %v", tc.got, err)
			}
		})
	}
}

func TestVersion1FileLoadsAndSavesAsVersion3(t *testing.T) {
	dir := t.TempDir()
	in := filepath.Join(dir, "projects.json")
	writeFile(t, in, []byte(`{"version": 1, "global_cap": 3, "projects": [{"name": "a", "path": "/p/a", "adj": true, "cap": 2}]}`))
	f, err := Load(in)
	if err != nil {
		t.Fatalf("a version 1 file must load: %v", err)
	}
	if f.Version != 3 || f.GlobalCap != 3 || f.DaemonIdleMinutes != 0 || len(f.Projects) != 1 || f.Projects[0].Cap != 2 {
		t.Fatalf("loaded: %+v", f)
	}
	if err := Save(in, f); err != nil {
		t.Fatal(err)
	}
	saved, _ := os.ReadFile(in)
	var head struct {
		Version int `json:"version"`
	}
	if err := json.Unmarshal(saved, &head); err != nil || head.Version != 3 {
		t.Fatalf("saved version %d, %v:\n%s", head.Version, err, saved)
	}
	if strings.Contains(string(saved), "daemon_idle_minutes") {
		t.Fatalf("an unset daemon_idle_minutes is written:\n%s", saved)
	}
}

func TestOldVersionFileRefusesAKeyItDoesNotHold(t *testing.T) {
	for _, tc := range []struct{ name, file, key, msg string }{
		{"TestVersion1FileRefusesVersion2Field", `{"version": 1, "daemon_idle_minutes": 5, "projects": []}`,
			"daemon_idle_minutes", "a version 1 file with a version 2 key must fail naming it"},
		{"TestVersion2UnknownKeyRefused", `{"version": 2, "daemon_idle_minute": 5, "projects": []}`,
			"daemon_idle_minute", "an unknown key must fail naming it"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "projects.json")
			writeFile(t, path, []byte(tc.file))
			_, err := Load(path)
			if err == nil || !strings.Contains(err.Error(), tc.key) {
				t.Fatalf("%s: %v", tc.msg, err)
			}
		})
	}
}

// A version 2 file loads and is saved as version 3 (S314, *proposed*; owner
// decision owner.setting-store). It is strict about the keys version 3 added.
func TestVersion2FileLoadsAsVersion3AndRefusesVersion3Keys(t *testing.T) {
	path := filepath.Join(t.TempDir(), "projects.json")
	writeFile(t, path, []byte(`{"version": 2, "global_cap": 3, "daemon_idle_minutes": 5, "projects": []}`))
	f, err := Load(path)
	if err != nil {
		t.Fatalf("a version 2 file must load: %v", err)
	}
	if f.Version != 3 || f.GlobalCap != 3 || f.DaemonIdleMinutes != 5 || f.Owner != "" || !f.FileAnswersOn() {
		t.Fatalf("loaded: %+v", f)
	}
	for _, key := range []string{`"owner": "Jon"`, `"file_answers": false`} {
		writeFile(t, path, []byte(`{"version": 2, `+key+`, "projects": []}`))
		if _, err := Load(path); err == nil || !strings.Contains(err.Error(), strings.Split(key, `"`)[1]) {
			t.Fatalf("a version 2 file with %s must fail naming the key: %v", key, err)
		}
	}
}

// owner and file_answers are written only when set, and file_answers false is
// kept: absent means on (S314, *proposed*).
func TestOwnerAndFileAnswersAreWrittenOnlyWhenSet(t *testing.T) {
	path := filepath.Join(t.TempDir(), "projects.json")
	if err := Save(path, &File{Version: Version, Projects: []Project{}}); err != nil {
		t.Fatal(err)
	}
	saved, _ := os.ReadFile(path)
	if strings.Contains(string(saved), "owner") || strings.Contains(string(saved), "file_answers") {
		t.Fatalf("unset settings are written:\n%s", saved)
	}
	off := false
	if err := Save(path, &File{Version: Version, Owner: "Jon", FileAnswers: &off, Projects: []Project{}}); err != nil {
		t.Fatal(err)
	}
	back, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if back.Owner != "Jon" || back.FileAnswersOn() {
		t.Fatalf("loaded: %+v", back)
	}
	if !(&File{}).FileAnswersOn() {
		t.Fatal("an absent file_answers must mean on")
	}
}

func TestDaemonIdle(t *testing.T) {
	for _, tc := range []struct {
		minutes int
		want    time.Duration
	}{
		{0, 10 * time.Minute}, // 0 equals absent (registry.zero-values)
		{1, time.Minute},
		{25, 25 * time.Minute},
	} {
		if got := (&File{DaemonIdleMinutes: tc.minutes}).DaemonIdle(); got != tc.want {
			t.Errorf("DaemonIdle for %d minutes = %v, want %v", tc.minutes, got, tc.want)
		}
	}
	f := &File{Version: Version, DaemonIdleMinutes: -1, Projects: []Project{}}
	if err := f.Validate(); err == nil || !strings.Contains(err.Error(), "daemon_idle_minutes") {
		t.Fatalf("a negative daemon_idle_minutes must fail validation: %v", err)
	}
}

func TestSaveRefusesUnknownVersion(t *testing.T) {
	path := filepath.Join(t.TempDir(), "projects.json")
	err := Save(path, &File{Version: 4})
	if err == nil || !strings.Contains(err.Error(), "version 4") {
		t.Fatalf("Save of version 4: %v", err)
	}
	if _, statErr := os.Stat(path); statErr == nil {
		t.Fatal("Save wrote a file with an unknown version")
	}
}

func TestLoadMissingRegistryIsEmptyAndWritesNothing(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "missing")
	f, err := Load(filepath.Join(dir, "projects.json"))
	if err != nil {
		t.Fatal(err)
	}
	if f.Version != Version || f.Projects == nil || len(f.Projects) != 0 {
		t.Fatalf("registry: %+v", f)
	}
	if _, err := os.Stat(dir); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("directory created: %v", err)
	}
}

func TestValidate(t *testing.T) {
	for _, tc := range []struct {
		name, body, want string
	}{
		{"empty name", `{"version":1,"projects":[{"name":"","path":"/p"}]}`, "name"},
		{"duplicate name", `{"version":1,"projects":[{"name":"a","path":"/p"},{"name":"a","path":"/q"}]}`, "duplicate"},
		{"relative path", `{"version":1,"projects":[{"name":"a","path":"p"}]}`, "absolute"},
		{"negative cap", `{"version":1,"global_cap":-1,"projects":[]}`, "global_cap"},
		{"negative local slot cap", `{"version":3,"local_slot_cap":-1,"projects":[]}`, "local_slot_cap must not be negative"},
		{"unknown key", `{"version":1,"projects":[{"name":"a","path":"/p","bogus":1}]}`, "bogus"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "projects.json")
			writeFile(t, path, []byte(tc.body))
			_, err := Load(path)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("want error containing %q, got %v", tc.want, err)
			}
		})
	}
}

func TestSaveWritesTempInSameDirAndRenames(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "ork", "projects.json")
	var tempName string
	orig := writeTemp
	t.Cleanup(func() { writeTemp = orig })
	writeTemp = func(f *os.File, data []byte) error {
		tempName = f.Name()
		if filepath.Dir(tempName) != filepath.Dir(path) {
			t.Errorf("temp file %s is not in %s", tempName, filepath.Dir(path))
		}
		if tempName == path {
			t.Errorf("temp file is the target")
		}
		if _, err := os.Stat(path); err == nil {
			t.Errorf("target exists before the rename")
		}
		return orig(f, data)
	}
	f := &File{Version: Version, Projects: []Project{{Name: "a", Path: "/p/a"}}}
	if err := Save(path, f); err != nil {
		t.Fatal(err)
	}
	if tempName == "" {
		t.Fatal("no temp file was written")
	}
	if _, err := os.Stat(tempName); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("temp file survived the rename: %v", err)
	}
	if names := dirNames(t, filepath.Dir(path)); !reflect.DeepEqual(names, []string{"projects.json"}) {
		t.Fatalf("directory holds %v", names)
	}
	if _, err := Load(path); err != nil {
		t.Fatal(err)
	}
}

func TestSaveFailureKeepsOldFileAndLeavesNoTemp(t *testing.T) {
	old := []byte(`{"version": 1, "projects": []}` + "\n")
	f := &File{Version: Version, Projects: []Project{{Name: "a", Path: "/p/a"}}}

	t.Run("write fails", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "projects.json")
		writeFile(t, path, old)
		orig := writeTemp
		t.Cleanup(func() { writeTemp = orig })
		writeTemp = func(f *os.File, data []byte) error {
			f.Write(data[:len(data)/2]) // a partial write, then the failure
			return errors.New("disk full")
		}
		err := Save(path, f)
		if err == nil || !strings.Contains(err.Error(), "disk full") {
			t.Fatalf("Save error: %v", err)
		}
		got, _ := os.ReadFile(path)
		if !bytes.Equal(got, old) {
			t.Fatalf("old file changed: %q", got)
		}
		if names := dirNames(t, filepath.Dir(path)); !reflect.DeepEqual(names, []string{"projects.json"}) {
			t.Fatalf("directory holds %v", names)
		}
	})

	t.Run("rename fails", func(t *testing.T) {
		dir := t.TempDir()
		path := filepath.Join(dir, "projects.json")
		if err := os.Mkdir(path, 0o755); err != nil { // a rename onto a directory fails
			t.Fatal(err)
		}
		if err := Save(path, f); err == nil {
			t.Fatal("Save succeeded over a directory")
		}
		if names := dirNames(t, dir); !reflect.DeepEqual(names, []string{"projects.json"}) {
			t.Fatalf("directory holds %v", names)
		}
	})
}

func TestSaveWritesRegistryAtMode0600(t *testing.T) {
	f := &File{Version: Version, Projects: []Project{{Name: "a", Path: "/p/a"}}}

	t.Run("new file", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "ork", "projects.json")
		if err := Save(path, f); err != nil {
			t.Fatal(err)
		}
		info, err := os.Stat(path)
		if err != nil {
			t.Fatal(err)
		}
		if got := info.Mode().Perm(); got != 0o600 {
			t.Fatalf("new registry mode = %o, want 600", got)
		}
	})

	t.Run("existing 0644 file", func(t *testing.T) {
		dir := t.TempDir()
		path := filepath.Join(dir, "projects.json")
		writeFile(t, path, []byte(`{"version": 1, "projects": []}`)) // mode 0644
		if err := os.Chmod(path, 0o644); err != nil {
			t.Fatal(err)
		}
		if err := Save(path, f); err != nil {
			t.Fatal(err)
		}
		info, err := os.Stat(path)
		if err != nil {
			t.Fatal(err)
		}
		if got := info.Mode().Perm(); got != 0o600 {
			t.Fatalf("saved registry mode = %o, want 600", got)
		}
		got, err := Load(path)
		if err != nil || len(got.Projects) != 1 || got.Projects[0].Name != "a" {
			t.Fatalf("content changed: %+v, %v", got, err)
		}
		if names := dirNames(t, dir); !reflect.DeepEqual(names, []string{"projects.json"}) {
			t.Fatalf("directory holds %v", names)
		}
	})
}

func TestWithMaskedVendorEnvKeepsKeysAndHidesValues(t *testing.T) {
	orig := Project{
		Name: "p",
		Path: "/p",
		VendorEnv: map[string]map[string]string{
			"codex":  {"A": "s3cr3t", "EMPTY": ""},
			"gemini": {"B": "other"},
		},
	}
	before := map[string]map[string]string{
		"codex":  {"A": "s3cr3t", "EMPTY": ""},
		"gemini": {"B": "other"},
	}
	got := orig.WithMaskedVendorEnv()
	want := map[string]map[string]string{
		"codex":  {"A": MaskedValue, "EMPTY": MaskedValue},
		"gemini": {"B": MaskedValue},
	}
	if !reflect.DeepEqual(got.VendorEnv, want) {
		t.Fatalf("masked vendor_env = %v, want %v", got.VendorEnv, want)
	}
	if !reflect.DeepEqual(orig.VendorEnv, before) {
		t.Fatalf("receiver changed: %v", orig.VendorEnv)
	}
	got.VendorEnv["codex"]["A"] = "changed"
	if orig.VendorEnv["codex"]["A"] != "s3cr3t" {
		t.Fatal("the copy shares a map with the receiver")
	}

	// Only vendor_env differs.
	got.VendorEnv = orig.VendorEnv
	if !reflect.DeepEqual(got, orig) {
		t.Fatalf("other fields changed: %+v", got)
	}

	none := Project{Name: "q", Path: "/q"}
	if m := none.WithMaskedVendorEnv(); m.VendorEnv != nil || !reflect.DeepEqual(m, none) {
		t.Fatalf("project without vendor_env = %+v", m)
	}
}

func TestDefaultPaths(t *testing.T) {
	t.Run("XDG_CONFIG_HOME", func(t *testing.T) {
		t.Setenv("XDG_CONFIG_HOME", "/xdg")
		got, err := DefaultPath()
		if err != nil || got != "/xdg/ork/projects.json" {
			t.Fatalf("DefaultPath = %q, %v", got, err)
		}
	})
	t.Run("home fallback", func(t *testing.T) {
		t.Setenv("XDG_CONFIG_HOME", "")
		t.Setenv("HOME", "/home/x")
		got, err := DefaultPath()
		if err != nil || got != "/home/x/.config/ork/projects.json" {
			t.Fatalf("DefaultPath = %q, %v", got, err)
		}
	})
}

func TestSaveStillReplaces(t *testing.T) {
	path := filepath.Join(t.TempDir(), "projects.json")
	writeFile(t, path, []byte(`{"version": 1, "projects": []}`))
	f := &File{Version: Version, Projects: []Project{{Name: "a", Path: "/p/a"}}}
	if err := Save(path, f); err != nil {
		t.Fatal(err)
	}
	got, err := Load(path)
	if err != nil || len(got.Projects) != 1 {
		t.Fatalf("Load after Save: %+v, %v", got, err)
	}
}

func TestValidateUIDocAcceptsOnlyPathsInsideTheProject(t *testing.T) {
	for _, ok := range []string{"", "docs/ui.md", "ui.md", "a/b/c.md", "docs/../ui.md"} {
		if err := ValidateUIDoc(ok); err != nil {
			t.Errorf("ValidateUIDoc(%q) = %v, want nil", ok, err)
		}
	}
	for _, bad := range []string{"/etc/ui.md", "../ui.md", "docs/../../ui.md", "..", ".", "./", "docs/..", "a\x00b"} {
		if err := ValidateUIDoc(bad); err == nil {
			t.Errorf("ValidateUIDoc(%q) = nil, want an error", bad)
		}
	}
}

func TestValidateUIDocNamesTheProblem(t *testing.T) {
	if err := ValidateUIDoc("/etc/ui.md"); err == nil || !strings.Contains(err.Error(), "not absolute") {
		t.Errorf("absolute path: %v", err)
	}
	if err := ValidateUIDoc("../ui.md"); err == nil || !strings.Contains(err.Error(), "inside the project") {
		t.Errorf("escaping path: %v", err)
	}
}

func TestValidatePatternNeedsAnIDPlaceholder(t *testing.T) {
	for _, ok := range []string{"", "{id}", ".worktrees/{id}", "{id_lower}", "/abs/{id_lower}/x", "{id}-{id_lower}"} {
		if err := ValidatePattern("worktree_pattern", ok); err != nil {
			t.Errorf("ValidatePattern(%q) = %v, want nil", ok, err)
		}
	}
	err := ValidatePattern("branch_pattern", "feature")
	if err == nil || !strings.Contains(err.Error(), "branch_pattern") || !strings.Contains(err.Error(), "{id}") {
		t.Errorf("ValidatePattern without a placeholder = %v", err)
	}
	if err := ValidatePattern("branch_pattern", "{ID}"); err == nil {
		t.Error("ValidatePattern({ID}) = nil, want an error: placeholders are case sensitive")
	}
}

func TestValidateEnvLineAndVendorEnv(t *testing.T) {
	for _, ok := range []string{"zsh on darwin", "Go 1.27.x; use go -C DIR", "tab\there", "x"} {
		if err := ValidateEnvLine(ok); err != nil {
			t.Errorf("ValidateEnvLine(%q) = %v, want nil", ok, err)
		}
	}
	for _, bad := range []string{"", "   ", "\t", "two\nlines", "carriage\rreturn", "nul\x00byte"} {
		err := ValidateEnvLine(bad)
		if err == nil || !strings.Contains(err.Error(), "environment_lines") {
			t.Errorf("ValidateEnvLine(%q) = %v, want an error naming environment_lines", bad, err)
		}
	}

	for _, ok := range [][3]string{{"codex", "VENDOR_CODEX_NETWORK", "1"}, {"claude", "_x9", ""}, {"my-vendor_2", "A", "a b=c\nd"}} {
		if err := ValidateVendorEnv(ok[0], ok[1], ok[2]); err != nil {
			t.Errorf("ValidateVendorEnv(%q, %q, %q) = %v, want nil", ok[0], ok[1], ok[2], err)
		}
	}
	for _, bad := range []struct {
		vendor, key, value string
		field              string
	}{
		{"", "A", "1", "vendor"},
		{"Codex", "A", "1", "vendor"},
		{"co dex", "A", "1", "vendor"},
		{"co/dex", "A", "1", "vendor"},
		{"codex", "", "1", "key"},
		{"codex", "1A", "1", "key"},
		{"codex", "A-B", "1", "key"},
		{"codex", "A=B", "1", "key"},
		{"codex", "A B", "1", "key"},
		{"codex", "A", "x\x00y", "value"},
	} {
		err := ValidateVendorEnv(bad.vendor, bad.key, bad.value)
		if err == nil || !strings.Contains(err.Error(), "vendor_env") || !strings.Contains(err.Error(), bad.field) {
			t.Errorf("ValidateVendorEnv(%q, %q, %q) = %v, want an error naming vendor_env and %s", bad.vendor, bad.key, bad.value, err, bad.field)
		}
	}
	// An error never quotes the value.
	if err := ValidateVendorEnv("codex", "A", "sec\x00ret"); err == nil || strings.Contains(err.Error(), "sec") {
		t.Errorf("value error quotes the value: %v", err)
	}
}

func TestValidatePermissionEntry(t *testing.T) {
	for _, ok := range []Permission{{Preset: "read-only"}, {Allow: []string{"Read"}}, {Allow: []string{"Read", "Bash(go test*)"}}} {
		if err := ValidatePermissionEntry("implementer", ok); err != nil {
			t.Errorf("ValidatePermissionEntry(%+v) = %v, want nil", ok, err)
		}
	}
	for _, bad := range []Permission{
		{},
		{Allow: []string{}},
		{Preset: "write-all"},
		{Preset: "read-only", Allow: []string{"Read"}},
		{Allow: []string{""}},
		{Allow: []string{"Read", "  "}},
		{Allow: []string{"Re\nad"}},
		{Allow: []string{"Re\x00ad"}},
	} {
		err := ValidatePermissionEntry("implementer", bad)
		if err == nil || !strings.Contains(err.Error(), "permissions.implementer") {
			t.Errorf("ValidatePermissionEntry(%+v) = %v, want an error naming permissions.implementer", bad, err)
		}
	}
}

func TestUIPassSkillsRoundTrip(t *testing.T) {
	path := filepath.Join(t.TempDir(), "projects.json")
	raw := []byte(`{"version":3,"projects":[{"name":"p","path":"/p","adj":false,"ui_pass_skills":["tui-design","frontend-design"]}]}`)
	writeFile(t, path, raw)
	f, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := Save(path, f); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(asAny(t, data), asAny(t, raw)) {
		t.Fatalf("skills lost: %s", data)
	}
}

func TestUIPassSkillsRefusesInvalidNamesAndUnknownKey(t *testing.T) {
	for _, name := range []string{"", " ", "\t", "a\x00b", "a\nb", "a\rb"} {
		t.Run(fmt.Sprintf("%q", name), func(t *testing.T) {
			raw, _ := json.Marshal(map[string]any{"version": 2, "projects": []any{map[string]any{"name": "p", "path": "/p", "ui_pass_skills": []string{name}}}})
			path := filepath.Join(t.TempDir(), "projects.json")
			writeFile(t, path, raw)
			_, err := Load(path)
			if err == nil || !strings.Contains(err.Error(), "ui_pass_skills") || strings.Contains(err.Error(), "unknown field") {
				t.Fatalf("invalid name: %v", err)
			}
		})
	}
	path := filepath.Join(t.TempDir(), "projects.json")
	writeFile(t, path, []byte(`{"version":2,"projects":[{"name":"p","path":"/p","ui_pass_skillz":[]}]}`))
	if _, err := Load(path); err == nil || !strings.Contains(err.Error(), "unknown field") {
		t.Fatalf("unknown key: %v", err)
	}
}

func TestUIPassSkillsStrictNamesOnLoadAndSave(t *testing.T) {
	for _, bad := range []string{"a,b", " b", "b ", "", " ", "a\r", "a\n", "a\x00"} {
		t.Run(fmt.Sprintf("%q", bad), func(t *testing.T) {
			p := Project{Name: "p", Path: "/p", UIPassSkills: []string{"ok", bad}}
			f := &File{Version: Version, Projects: []Project{p}}
			path := filepath.Join(t.TempDir(), "projects.json")
			raw, err := json.Marshal(f)
			if err != nil {
				t.Fatal(err)
			}
			writeFile(t, path, raw)
			check := func(err error) {
				t.Helper()
				if err == nil || !strings.Contains(err.Error(), "ui_pass_skills:") || !strings.Contains(err.Error(), fmt.Sprintf("%q", bad)) {
					t.Fatalf("name %q: error must quote it: %v", bad, err)
				}
				if strings.TrimSpace(bad) == "" && !strings.Contains(err.Error(), "item 2") {
					t.Fatalf("blank name must identify item 2: %v", err)
				}
			}
			_, err = Load(path)
			check(err)
			check(Save(path, f))
		})
	}
}

func TestUIPassSkillsRefusesDuplicateNames(t *testing.T) {
	skills := []string{"a", "b", "a"}
	p := Project{Name: "p", Path: "/p", UIPassSkills: skills}
	f := &File{Version: Version, Projects: []Project{p}}
	raw, err := json.Marshal(f)
	if err != nil {
		t.Fatal(err)
	}
	for _, pathway := range []string{"validate", "load", "save"} {
		t.Run(pathway, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "projects.json")
			writeFile(t, path, raw)
			var err error
			switch pathway {
			case "validate":
				err = ValidateUIPassSkills(skills)
			case "load":
				_, err = Load(path)
			case "save":
				err = Save(path, f)
			}
			if err == nil || !strings.Contains(err.Error(), `name "a" is listed twice (items 1 and 3)`) {
				t.Fatalf("duplicate error: %v", err)
			}
		})
	}
}

func TestRegistryBellFieldDefaultsOn(t *testing.T) {
	for _, value := range []string{"absent", "false", "true"} {
		t.Run(value, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "projects.json")
			field := ""
			if value != "absent" {
				field = ",\"bell\":" + value
			}
			writeFile(t, path, []byte(`{"version":2,"projects":[{"name":"a","path":"/p/a","adj":false`+field+`}]}`))
			for round := 0; round < 2; round++ {
				f, err := Load(path)
				if err != nil {
					t.Fatal(err)
				}
				p := f.Projects[0]
				if p.BellOn() != (value != "false") {
					t.Fatalf("BellOn() = %v for %s", p.BellOn(), value)
				}
				if (p.Bell == nil) != (value == "absent") {
					t.Fatalf("Bell presence differs for %s", value)
				}
				if err := Save(path, f); err != nil {
					t.Fatal(err)
				}
				data, err := os.ReadFile(path)
				if err != nil {
					t.Fatal(err)
				}
				if bytes.Contains(data, []byte(`"bell"`)) != (value != "absent") {
					t.Fatalf("saved bell presence differs for %s: %s", value, data)
				}
			}
		})
	}
}

// S331 (*proposed*; adj 281): an absent auto_land reads as on, and a stored
// false is kept through a load and a save.
func TestRegistryAutoLandFieldDefaultsOn(t *testing.T) {
	for _, value := range []string{"absent", "false", "true"} {
		t.Run(value, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "projects.json")
			field := ""
			if value != "absent" {
				field = ",\"auto_land\":" + value
			}
			writeFile(t, path, []byte(`{"version":2,"projects":[{"name":"a","path":"/p/a","adj":false`+field+`}]}`))
			for round := 0; round < 2; round++ {
				f, err := Load(path)
				if err != nil {
					t.Fatal(err)
				}
				p := f.Projects[0]
				if p.AutoLandOn() != (value != "false") {
					t.Fatalf("AutoLandOn() = %v for %s", p.AutoLandOn(), value)
				}
				if (p.AutoLand == nil) != (value == "absent") {
					t.Fatalf("AutoLand presence differs for %s", value)
				}
				if err := Save(path, f); err != nil {
					t.Fatal(err)
				}
				data, err := os.ReadFile(path)
				if err != nil {
					t.Fatal(err)
				}
				if bytes.Contains(data, []byte(`"auto_land"`)) != (value != "absent") {
					t.Fatalf("saved auto_land presence differs for %s: %s", value, data)
				}
				if value == "false" && !bytes.Contains(data, []byte(`"auto_land": false`)) {
					t.Fatalf("saved file lacks auto_land: false: %s", data)
				}
			}
		})
	}
}

func TestRegistryUIPassRows(t *testing.T) {
	path := filepath.Join(t.TempDir(), "projects.json")
	for _, rows := range [][]string{{"r36", "r14"}, {}} {
		if err := Save(path, &File{Version: Version, Projects: []Project{{Name: "p", Path: "/p", UIPassRows: rows}}}); err != nil {
			t.Fatal(err)
		}
		f, err := Load(path)
		if err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(f.Projects[0].UIPassRows, append([]string(nil), rows...)) {
			t.Errorf("loaded rows %v, want %v", f.Projects[0].UIPassRows, rows)
		}
	}
	for _, rows := range [][]string{{"r36", "r36"}, {""}, {"16"}, {" r36"}, {"r1x"}} {
		raw, _ := json.Marshal(map[string]any{"version": Version, "projects": []any{map[string]any{"name": "p", "path": "/p", "ui_pass_rows": rows}}})
		writeFile(t, path, raw)
		if _, err := Load(path); err == nil || !strings.Contains(err.Error(), "ui_pass_rows") {
			t.Errorf("load %v: %v", rows, err)
		}
		if err := Save(path, &File{Version: Version, Projects: []Project{{Name: "p", Path: "/p", UIPassRows: rows}}}); err == nil || !strings.Contains(err.Error(), "ui_pass_rows") {
			t.Errorf("save %v: %v", rows, err)
		}
	}
}

func TestRegistryKeepsSpecCheckRows(t *testing.T) {
	path := filepath.Join(t.TempDir(), "projects.json")
	raw := []byte(`{"version":3,"projects":[{"name":"p","path":"/p","adj":false,"spec_check_rows":["r16","r24"]}]}`)
	writeFile(t, path, raw)
	f, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(f.Projects[0].SpecCheckRows, []string{"r16", "r24"}) {
		t.Fatalf("loaded %+v", f.Projects[0])
	}
	if err := Save(path, f); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(asAny(t, data), asAny(t, raw)) {
		t.Fatalf("rows lost: %s", data)
	}
	// An empty list is not written.
	f.Projects[0].SpecCheckRows = []string{}
	if err := Save(path, f); err != nil {
		t.Fatal(err)
	}
	if data, _ = os.ReadFile(path); strings.Contains(string(data), "spec_check_rows") {
		t.Fatalf("an empty list is written: %s", data)
	}
}

// TestRegistryKeepsTheMatrixPinKeys checks the role matrix pin keys (S2210,
// adj 1455, adj 1457): they survive Save and Load, and a project with none of
// them set writes none of them.
func TestRegistryKeepsTheMatrixPinKeys(t *testing.T) {
	path := filepath.Join(t.TempDir(), "projects.json")
	f := &File{Version: Version, Projects: []Project{
		{Name: "a", Path: "/p/a", MatrixUnpinned: true, MatrixMark: "sha256:abc", MatrixDrifted: true},
		{Name: "b", Path: "/p/b"},
	}}
	if err := Save(path, f); err != nil {
		t.Fatal(err)
	}
	saved, _ := os.ReadFile(path)
	for _, key := range []string{"matrix_unpinned", "matrix_mark", "matrix_drifted"} {
		if strings.Count(string(saved), `"`+key+`"`) != 1 {
			t.Fatalf("%s is not written once:\n%s", key, saved)
		}
	}
	back, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	a, b := back.Projects[0], back.Projects[1]
	if !a.MatrixUnpinned || a.MatrixMark != "sha256:abc" || !a.MatrixDrifted {
		t.Fatalf("loaded pin keys of a: %+v", a)
	}
	if b.MatrixUnpinned || b.MatrixMark != "" || b.MatrixDrifted {
		t.Fatalf("loaded pin keys of b: %+v", b)
	}
	if err := Save(path, &File{Version: Version, Projects: []Project{{Name: "b", Path: "/p/b"}}}); err != nil {
		t.Fatal(err)
	}
	saved, _ = os.ReadFile(path)
	if strings.Contains(string(saved), "matrix_") {
		t.Fatalf("a project with no pin keys wrote some:\n%s", saved)
	}
}

// TestValidateRefBundle covers the ref_bundle list (S1420, adj 1014).
func TestValidateRefBundle(t *testing.T) {
	for _, ok := range [][]string{nil, {}, {"/a/cli_track.py", "/b/errors.py"}} {
		if err := ValidateRefBundle(ok); err != nil {
			t.Errorf("%q: %v", ok, err)
		}
	}
	for _, bad := range [][]string{{""}, {"a.py"}, {"/a/../b.py"}, {"/a/x\x00.py"}, {"/a/x.py", "/b/x.py"}, {"/"}} {
		err := ValidateRefBundle(bad)
		if err == nil || !strings.HasPrefix(err.Error(), "ref_bundle") {
			t.Errorf("%q: error %v", bad, err)
		}
	}
}

// TestValidateArtifactSlug covers the artifact slugs of ork dashboard publish
// (S1589; adj 1072): empty or a lowercase UUID, and both keys load and save.
func TestValidateArtifactSlug(t *testing.T) {
	const slug = "0da1130e-cad2-468f-a6fc-5a1b6472695f"
	for _, ok := range []string{"", slug} {
		if err := ValidateArtifactSlug(ok); err != nil {
			t.Errorf("%q: %v", ok, err)
		}
	}
	for name, bad := range map[string]string{
		"uppercase":              strings.ToUpper(slug),
		"no hyphens":             strings.ReplaceAll(slug, "-", ""),
		"leading space":          " " + slug,
		"trailing space":         slug + " ",
		"path separator":         slug[:35] + "/",
		"not hex":                "g" + slug[1:],
		"hex where a hyphen is":  slug[:8] + "a" + slug[9:],
		"hyphen where hex is":    "-" + slug[1:],
		"too long, hex":          slug + "a",
		"too short":              slug[:35],
		"36 characters, no form": strings.Repeat("a", 36),
	} {
		err := ValidateArtifactSlug(bad)
		if err == nil || !strings.Contains(err.Error(), "artifact slug") {
			t.Errorf("%s %q: error %v", name, bad, err)
		}
	}

	path := filepath.Join(t.TempDir(), "projects.json")
	const other = "777070bd-5fa2-424d-aafc-b79ec2a6210d"
	writeFile(t, path, []byte(`{"version": 3, "dashboard_artifact": "`+slug+`", "projects": [{"name": "p", "path": "/p", "adj": false, "report_artifact": "`+other+`"}]}`))
	for _, step := range []string{"as written", "after a save"} {
		f, err := Load(path)
		if err != nil {
			t.Fatalf("%s: %v", step, err)
		}
		if f.DashboardArtifact != slug || len(f.Projects) != 1 || f.Projects[0].ReportArtifact != other {
			t.Fatalf("%s: loaded %+v", step, f)
		}
		if err := Save(path, f); err != nil {
			t.Fatal(err)
		}
	}
	// Unset slugs are not written.
	if err := Save(path, &File{Version: Version, Projects: []Project{{Name: "p", Path: "/p"}}}); err != nil {
		t.Fatal(err)
	}
	if data, _ := os.ReadFile(path); strings.Contains(string(data), "_artifact") {
		t.Fatalf("an unset slug is written:\n%s", data)
	}
}

// TestVendorOutMinutesRoundTrips covers S1533 (adj 1043): vendor_out_minutes
// saves, loads back equal, is absent when unset and refuses a negative value.
func TestVendorOutMinutesRoundTrips(t *testing.T) {
	path := filepath.Join(t.TempDir(), "projects.json")
	in := &File{Version: Version, Projects: []Project{}, VendorOutMinutes: map[string]int{"codex": 120}}
	if err := Save(path, in); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var raw map[string]any
	if err := json.Unmarshal(data, &raw); err != nil {
		t.Fatal(err)
	}
	if got, want := raw["vendor_out_minutes"], any(map[string]any{"codex": float64(120)}); !reflect.DeepEqual(got, want) {
		t.Fatalf("vendor_out_minutes saved as %#v\n%s", got, data)
	}
	out, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(out.VendorOutMinutes, in.VendorOutMinutes) {
		t.Fatalf("loaded %v", out.VendorOutMinutes)
	}

	// A file without the key loads with a nil map, and an unset map is not written.
	writeFile(t, path, []byte(`{"version": 3, "projects": []}`))
	out, err = Load(path)
	if err != nil || out.VendorOutMinutes != nil {
		t.Fatalf("no key: %v, %v", out.VendorOutMinutes, err)
	}
	if err := Save(path, out); err != nil {
		t.Fatal(err)
	}
	if data, _ := os.ReadFile(path); strings.Contains(string(data), "vendor_out_minutes") {
		t.Fatalf("an unset map is written:\n%s", data)
	}

	// A negative value is refused on load and on save.
	writeFile(t, path, []byte(`{"version": 3, "vendor_out_minutes": {"codex": -1}, "projects": []}`))
	if _, err := Load(path); err == nil || !strings.Contains(err.Error(), "vendor_out_minutes") {
		t.Fatalf("load of a negative value: %v", err)
	}
	if err := Save(path, &File{Version: Version, Projects: []Project{}, VendorOutMinutes: map[string]int{"claude": -5}}); err == nil || !strings.Contains(err.Error(), "vendor_out_minutes") {
		t.Fatalf("save of a negative value: %v", err)
	}
}

func TestRegistryRefusesInvalidSpecCheckRows(t *testing.T) {
	for _, bad := range []string{"", "r1x", "16", "R16", " r16", "r"} {
		raw, _ := json.Marshal(map[string]any{"version": 2, "projects": []any{map[string]any{"name": "p", "path": "/p", "spec_check_rows": []string{bad}}}})
		path := filepath.Join(t.TempDir(), "projects.json")
		writeFile(t, path, raw)
		if _, err := Load(path); err == nil || !strings.Contains(err.Error(), "spec_check_rows") || strings.Contains(err.Error(), "unknown field") {
			t.Errorf("%q: load error %v", bad, err)
		}
		if err := Save(path, &File{Version: Version, Projects: []Project{{Name: "p", Path: "/p", SpecCheckRows: []string{bad}}}}); err == nil || !strings.Contains(err.Error(), "spec_check_rows") {
			t.Errorf("%q: save error %v", bad, err)
		}
	}
	err := ValidateSpecCheckRows([]string{"r16", "r16"})
	if err == nil || !strings.Contains(err.Error(), `"r16" is listed twice`) {
		t.Errorf("duplicate: %v", err)
	}
}

func TestParseLocalTrial(t *testing.T) {
	for _, tc := range []struct {
		in, size string
		runs     int
	}{
		{"M:3", "M", 3}, {"S:1", "S", 1}, {"L:2", "L", 2},
	} {
		got, err := ParseLocalTrial(tc.in)
		if err != nil || got.Size != tc.size || got.Runs != tc.runs || !got.SetAt.IsZero() {
			t.Errorf("%q: got %+v, err %v; want %s %d", tc.in, got, err, tc.size, tc.runs)
		}
	}
	for _, bad := range []string{"", "M", "M:0", "M:-1", "M:x", "X:2", "m:3"} {
		if _, err := ParseLocalTrial(bad); err == nil || !strings.Contains(err.Error(), "local_trial") {
			t.Errorf("%q: err %v; want error naming local_trial", bad, err)
		}
	}
}
