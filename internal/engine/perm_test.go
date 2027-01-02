// SPDX-License-Identifier: GPL-3.0-or-later

package engine

import (
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/squalor-xyz/ork/internal/registry"
	"github.com/squalor-xyz/ork/internal/runrec"
)

// allowlistMatches reports whether a Bash(...) entry matches the command, with
// `*` as a wildcard for any text (Claude Code's prefix-pattern rule).
func allowlistMatches(entry, command string) bool {
	pat, ok := strings.CutSuffix(strings.TrimPrefix(entry, "Bash("), ")")
	if !ok || !strings.HasPrefix(entry, "Bash(") {
		return false
	}
	parts := strings.Split(pat, "*")
	for i := range parts {
		parts[i] = regexp.QuoteMeta(parts[i])
	}
	return regexp.MustCompile("^" + strings.Join(parts, ".*") + "$").MatchString(command)
}

// The slicer entries must be plain read-only: no form that writes tracking
// may match (S505 fix round 2, adj 519).
func TestReadOnlyAllowlistMatchesNoTrackingWrite(t *testing.T) {
	// The fixed list of known tracking-write commands (S509, adj 543): slicer
	// note, done, set, ai relay --init-roles and changelog add, each bare and
	// with a trailing --root, plus the --help look-alikes of S505.
	writes := []string{
		`slicer note S505 --text "x"`,
		`slicer note S505 --text "x" --root /w`,
		`slicer note S505 --text " --help"`,
		`slicer note S505 --text "x --help"`,
		`slicer done S505 --note "x"`,
		`slicer done S505 --note "x" --render --check`,
		`slicer done S505 --note "x" --root /w`,
		`slicer set S505 --field status=done`,
		`slicer set S505 --field status=done --root /w`,
		"slicer ai relay --init-roles",
		"slicer ai relay --init-roles --force",
		"slicer ai relay --init-roles --force --root /w",
		`slicer changelog add S505 --text "x"`,
		`slicer changelog add S505 --text "x" --replace`,
		`slicer changelog add S505 --text "x" --root /w`,
	}
	lists := map[string][]string{
		"local":   LocalReadOnlyAllowlist("/w"),
		"cloudui": CloudUIAllowlist("/w"),
	}
	for name, list := range lists {
		for _, command := range writes {
			t.Run(name+"/"+command, func(t *testing.T) {
				for _, entry := range list {
					if allowlistMatches(entry, command) {
						t.Errorf("entry %s matches %q", entry, command)
					}
				}
			})
		}
		for _, command := range []string{"slicer ai relay", "slicer ai relay --help", "slicer show --help"} {
			t.Run(name+"/allows "+command, func(t *testing.T) {
				for _, entry := range list {
					if allowlistMatches(entry, command) {
						return
					}
				}
				t.Errorf("no entry matches %q", command)
			})
		}
	}
}

// The model must match as the real rule does: a non-Bash entry and a malformed
// entry match no command, and `*` spans any text.
func TestAllowlistMatchesModel(t *testing.T) {
	for _, tc := range []struct {
		entry, command string
		want           bool
	}{
		{"Bash(slicer note*)", `slicer note S1 --text "x"`, true},
		{"Bash(slicer * --help)", "slicer note S1 --help", true},
		{"Bash(slicer * --help)", `slicer note S1 --text "x --help"`, false},
		{"Bash(slicer ai relay)", "slicer ai relay --init-roles", false},
		{"Skill", "Skill", false},
		{"Bash(slicer note*", "slicer note S1", false},
		// S586: a mid-pattern `*` spans the subcommand, so an unpinned
		// `git -C *` entry matches a write that ends in the subcommand name.
		// This is why the lists pin the worktree (adj 577).
		{"Bash(git -C * show*)", "git -C /w commit -m show", true},
		{"Bash(git -C /w show*)", "git -C /w commit -m show", false},
		{"Bash(go -C * test*)", "go -C /w get example.com/m test", true},
		{"Bash(go -C /w test*)", "go -C /w get example.com/m test", false},
	} {
		if got := allowlistMatches(tc.entry, tc.command); got != tc.want {
			t.Errorf("allowlistMatches(%q, %q) = %v, want %v", tc.entry, tc.command, got, tc.want)
		}
	}
}

func TestReadOnlyAllowlistBatch(t *testing.T) {
	list := LocalReadOnlyAllowlist("/w")
	for _, entry := range []string{"Bash(slicer * --help)", "Bash(slicer ai relay)", "Bash(ls*)", "Bash(git ls-files*)", "Bash(git -C /w ls-files*)"} {
		t.Run(entry, func(t *testing.T) {
			if !slices.Contains(list, entry) {
				t.Errorf("read-only allowlist missing %s", entry)
			}
		})
	}
	for _, forbidden := range []string{"rg", "$", ";", "&&", "="} {
		t.Run("excludes_"+forbidden, func(t *testing.T) {
			for _, entry := range list {
				// rg is banned as a command (adj 520, adj 457), not as a
				// substring: merge-base contains the letters rg.
				bad := strings.Contains(entry, forbidden)
				if forbidden == "rg" {
					bad = strings.HasPrefix(entry, "Bash(rg")
				}
				if bad {
					t.Errorf("read-only allowlist contains forbidden %q in %s", forbidden, entry)
				}
			}
		})
	}
}

// S346 (*proposed*): rolePermission adds a run's grants to the implementer and
// to a part (less its slicer writes), and to no other role.
func TestRolePermissionAddsTheRunsGrants(t *testing.T) {
	grants := []string{"Bash(make test*)", "Bash(slicer note*)"}
	e := &Engine{proj: registry.Project{Permissions: map[string]registry.Permission{RoleImplementer: {Allow: []string{"Read", "Edit"}}}}}
	rec := runrec.Record{Grants: grants}
	for _, tc := range []struct {
		role string
		want []string // nil: read-only
	}{
		{RoleImplementer, []string{"Read", "Edit", "Bash(make test*)", "Bash(slicer note*)"}},
		{RolePart, []string{"Read", "Edit", "Bash(make test*)"}},
		{RoleReviewer, nil}, {RoleGate, nil}, {RoleArchitect, nil}, {RoleUI, nil},
	} {
		got, err := e.rolePermission(rec, tc.role)
		if err != nil || got.ReadOnly != (tc.want == nil) || !reflect.DeepEqual(got.Allow, tc.want) {
			t.Errorf("%s: %+v, %v; want allow %v", tc.role, got, err, tc.want)
		}
	}
	// A run with no grants resolves as the registry says; a read-only
	// implementer stays read-only.
	if got, _ := e.rolePermission(runrec.Record{}, RoleImplementer); !reflect.DeepEqual(got.Allow, []string{"Read", "Edit"}) {
		t.Errorf("no grants: %v", got.Allow)
	}
	e.proj.Permissions = map[string]registry.Permission{RoleImplementer: {Preset: "read-only"}}
	if got, err := e.rolePermission(rec, RoleImplementer); err != nil || !got.ReadOnly || len(got.Allow) != 0 {
		t.Errorf("read-only implementer with grants: %+v, %v", got, err)
	}
}

func TestReadOnlyAllowlistIncludesEntries(t *testing.T) {
	for _, tc := range []struct{ name, entry string }{
		{"TestReadOnlyAllowlistIncludesAdjLint", "Bash(adj lint*)"},
		{"TestReadOnlyAllowlistIncludesSlicerCheck", "Bash(slicer check*)"},
		{"TestReadOnlyAllowlistIncludesOrkAPI", "Bash(ork api *)"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if !slices.Contains(LocalReadOnlyAllowlist("/w"), tc.entry) {
				t.Fatalf("read-only allowlist missing %s", tc.entry)
			}
		})
	}
}

// S575 (adj 574): read-only roles may run git merge-base, plain and with
// git -C, and no other git subcommand is newly allowed.
func TestReadOnlyAllowlistIncludesMergeBase(t *testing.T) {
	entries := []string{"Bash(git merge-base*)", "Bash(git -C /w merge-base*)"}
	for name, list := range map[string][]string{"read-only": LocalReadOnlyAllowlist("/w"), "cloud-ui": CloudUIAllowlist("/w")} {
		for _, entry := range entries {
			if !slices.Contains(list, entry) {
				t.Errorf("%s allowlist missing %s", name, entry)
			}
		}
		for _, command := range []string{
			"git merge-base main HEAD",
			"git -C /w merge-base main HEAD",
			"git -C /w merge-base --is-ancestor main HEAD",
		} {
			ok := false
			for _, entry := range entries {
				ok = ok || allowlistMatches(entry, command)
			}
			if !ok {
				t.Errorf("%s allowlist entries do not match %q", name, command)
			}
		}
		for _, command := range []string{"git -C /w merge main", "git merge main", "git -C /w push origin main"} {
			for _, entry := range list {
				if allowlistMatches(entry, command) {
					t.Errorf("%s allowlist entry %s matches %q", name, entry, command)
				}
			}
		}
	}
}

func TestDefaultImplementerAllowlistIsExactlyTheDecidedOne(t *testing.T) {
	want := []string{
		"Read", "Grep", "Glob", "Edit", "Write",
		"Bash(slicer *)", "Bash(git status*)", "Bash(git diff*)", "Bash(git log*)", "Bash(git show*)",
		"Bash(git ls-files*)", "Bash(git mv*)", "Bash(git rm *)", "Bash(rm *)",
		"Bash(go -C * test*)", "Bash(go -C * vet*)", "Bash(go test*)", "Bash(go vet*)",
		"Bash(go doc*)", "Bash(go -C * doc*)", "Bash(go build ./...)", "Bash(go -C * build ./...)", "Bash(gofmt *)",
		"Bash(git -C * status*)", "Bash(git -C * diff*)", "Bash(git -C * log*)", "Bash(git -C * show*)",
		"Bash(git -C * ls-files*)", "Bash(git -C * mv*)", "Bash(git -C * rm *)",
		"Bash(git -C * grep*)",
		"Bash(adj check*)", "Bash(adj lint*)", "Bash(adj show*)", "Bash(adj inbox*)",
		"Bash(ork show*)",
		"Bash(ork api *)",
		"Bash(go test ./...*)",
	}
	if got := DefaultImplementerAllowlist("go test ./..."); !reflect.DeepEqual(got, want) {
		t.Fatalf("got  %q\nwant %q", got, want)
	}
	if got := DefaultImplementerAllowlist(""); !reflect.DeepEqual(got, want[:len(want)-1]) {
		t.Fatalf("without a check command: %q", got)
	}
	// Each call returns a slice of its own.
	a := DefaultImplementerAllowlist("x")
	a[0] = "Changed"
	if b := DefaultImplementerAllowlist("x"); b[0] != "Read" {
		t.Fatalf("callers share the default: %q", b)
	}
}

const quotedCheckCmd = `go vet ./... && go test ./... && test -z "$(gofmt -l .)"`

// TestQuotedCheckCommandGetsNoAllowEntry: a check command with a quote, a
// backtick or $( gets no Bash(CMD*) entry, because the permission check
// refuses it (S1564, adj 1096).
func TestQuotedCheckCommandGetsNoAllowEntry(t *testing.T) {
	for _, cmd := range []string{
		quotedCheckCmd,
		`echo 'x'`,
		`echo "x"`,
		"echo `x`",
		`echo $(x)`,
	} {
		lists := map[string][]string{"default": DefaultImplementerAllowlist(cmd)}
		for _, name := range PresetNames() {
			got, err := ImplementerPreset(name, cmd)
			if err != nil {
				t.Fatal(err)
			}
			lists[name] = got
		}
		for name, got := range lists {
			for _, entry := range got {
				if strings.Contains(entry, cmd) || strings.Contains(entry, `gofmt -l .)"`) {
					t.Errorf("%s list for %q holds %q", name, cmd, entry)
				}
			}
		}
	}
	if got := DefaultImplementerAllowlist("go test ./..."); got[len(got)-1] != "Bash(go test ./...*)" {
		t.Errorf("default, unquoted command: last entry %q", got[len(got)-1])
	}
	for _, name := range PresetNames() {
		got, _ := ImplementerPreset(name, "go test ./...")
		if last := got[len(got)-1]; last != "Bash(go test ./...*)" {
			t.Errorf("%s: unquoted command: last entry %q", name, last)
		}
	}
}

// TestResolvePermissionDropsASavedQuotedCheckEntry: a saved allow list that
// holds the quoted check command's entry loses it (S1564, adj 1096).
func TestResolvePermissionDropsASavedQuotedCheckEntry(t *testing.T) {
	p := registry.Project{CheckCommand: quotedCheckCmd, Permissions: map[string]registry.Permission{
		"implementer": {Allow: []string{"Edit", "Bash(" + quotedCheckCmd + "*)"}},
	}}
	for _, role := range []string{RoleImplementer, RolePart} {
		got, err := ResolvePermission(p, role)
		if err != nil || !reflect.DeepEqual(got.Allow, []string{"Edit"}) {
			t.Errorf("%s: %+v, %v", role, got, err)
		}
	}
	if p.Permissions["implementer"].Allow[1] == "" || len(p.Permissions["implementer"].Allow) != 2 {
		t.Errorf("the registry list was changed: %q", p.Permissions["implementer"].Allow)
	}
	keep := registry.Project{CheckCommand: "go test ./...", Permissions: map[string]registry.Permission{
		"implementer": {Allow: []string{"Edit", "Bash(go test ./...*)"}},
	}}
	for _, role := range []string{RoleImplementer, RolePart} {
		got, err := ResolvePermission(keep, role)
		if err != nil || !reflect.DeepEqual(got.Allow, []string{"Edit", "Bash(go test ./...*)"}) {
			t.Errorf("%s: unquoted entry: %+v, %v", role, got, err)
		}
	}
}

func TestImplementerGetsTheRegistryAllowlistAsIs(t *testing.T) {
	p := registry.Project{CheckCommand: "go test ./...", Permissions: map[string]registry.Permission{
		"implementer": {Allow: []string{"Edit", "Bash(dotnet test*)"}},
	}}
	got, err := ResolvePermission(p, RoleImplementer)
	if err != nil {
		t.Fatal(err)
	}
	if got.ReadOnly || !reflect.DeepEqual(got.Allow, []string{"Edit", "Bash(dotnet test*)"}) {
		t.Fatalf("the registry list must replace the default, not extend it: %+v", got)
	}
}

func TestImplementerWithoutARegistryEntryGetsTheDefault(t *testing.T) {
	for name, p := range map[string]registry.Project{
		"no permissions":  {CheckCommand: "go test ./..."},
		"other role only": {CheckCommand: "go test ./...", Permissions: map[string]registry.Permission{"reviewer": {Preset: "read-only"}}},
		"empty list":      {CheckCommand: "go test ./...", Permissions: map[string]registry.Permission{"implementer": {Allow: []string{}}}},
	} {
		got, err := ResolvePermission(p, RoleImplementer)
		if err != nil || got.ReadOnly || !reflect.DeepEqual(got.Allow, DefaultImplementerAllowlist("go test ./...")) {
			t.Errorf("%s: %+v, %v", name, got, err)
		}
	}
}

func TestImplementerPresetReadOnlyAndUnknownPreset(t *testing.T) {
	p := registry.Project{Permissions: map[string]registry.Permission{"implementer": {Preset: "read-only"}}}
	if got, err := ResolvePermission(p, RoleImplementer); err != nil || !got.ReadOnly || len(got.Allow) != 0 {
		t.Fatalf("%+v, %v", got, err)
	}
	p.Permissions["implementer"] = registry.Permission{Preset: "yolo"}
	if _, err := ResolvePermission(p, RoleImplementer); err == nil || !strings.Contains(err.Error(), "yolo") {
		t.Fatalf("unknown preset: %v", err)
	}
}

func TestReadOnlyRolesGetReadOnlyMode(t *testing.T) {
	for _, role := range []string{RoleReviewer, RoleGate, "architect"} {
		for name, p := range map[string]registry.Project{
			"no entry": {},
			"preset":   {Permissions: map[string]registry.Permission{role: {Preset: "read-only"}}},
		} {
			got, err := ResolvePermission(p, role)
			if err != nil || !got.ReadOnly || len(got.Allow) != 0 {
				t.Errorf("%s %s: %+v, %v", role, name, got, err)
			}
		}
		p := registry.Project{Permissions: map[string]registry.Permission{role: {Allow: []string{"Edit"}}}}
		_, err := ResolvePermission(p, role)
		if err == nil || !strings.Contains(err.Error(), role) {
			t.Errorf("%s with an allowlist must be an error naming the role: %v", role, err)
		} else if want := "role " + role + " is read-only, so it takes no allowlist"; err.Error() != want {
			t.Errorf("%s with an allowlist: got %q, want %q", role, err.Error(), want)
		}
	}
	if _, err := ResolvePermission(registry.Project{}, "janitor"); err == nil {
		t.Error("an unknown role was accepted")
	}
}

// S2008 (adj 1264): the shared read-only allowlist admits slicer status,
// including -r, and still denies slicer writes that hold the word status.
func TestReadOnlyAllowlistAdmitsSlicerStatus(t *testing.T) {
	lists := map[string][]string{
		"local":         LocalReadOnlyAllowlist("/w"),
		"cloudui":       CloudUIAllowlist("/w"),
		"reviewer-gate": ReviewerGateReadOnlyAllowlist("/w"),
	}
	admitted := []string{"slicer status", "slicer status --root /w --json --lean", "slicer status -r"}
	denied := []string{"slicer set S1 --status done", "slicer start S1"}
	for name, list := range lists {
		for _, command := range admitted {
			t.Run(name+"/admits "+command, func(t *testing.T) {
				for _, entry := range list {
					if allowlistMatches(entry, command) {
						return
					}
				}
				t.Errorf("no entry matches %q", command)
			})
		}
		for _, command := range denied {
			t.Run(name+"/denies "+command, func(t *testing.T) {
				for _, entry := range list {
					if allowlistMatches(entry, command) {
						t.Errorf("entry %s matches %q", entry, command)
					}
				}
			})
		}
	}
}

// S2176, launch.spec-role-tracker-reads (adj 1427): a spec check and a spec
// draft may run the slicer and adj commands that only read. No other read-only
// role gains them, and no read-only role gains a command that writes.
// `slicer status` is now also on the shared list (adj 1264), so the other
// read-only roles may run it too.
func TestSpecRolesGetTheTrackerReads(t *testing.T) {
	reads := []string{
		"slicer --help", "slicer --version", "slicer import --skeleton", "adj --help", "adj ai", "adj inbox",
		"slicer status", "slicer stats --root /w", "slicer log S1", "slicer sections S1", "slicer next-id", "slicer plan-parallel S1",
		"adj list", "adj context S1", "adj decide --help",
	}
	writes := []string{"slicer set S1 --size S", "slicer import x.md", "slicer next --render", "slicer config", "adj decide 1 x", "adj inbox -i", "adj decide 1 x --by Jon --why --help", "adj reject 1 --by Jon --why --help"}
	matchesAny := func(list []string, command string) bool {
		return slices.ContainsFunc(list, func(entry string) bool { return allowlistMatches(entry, command) })
	}
	for _, role := range []string{RoleSpecCheck, RoleSpecDraft} {
		p, err := ResolvePermission(registry.Project{}, role)
		if err != nil {
			t.Fatal(err)
		}
		for _, command := range reads {
			if !matchesAny(p.Allow, command) {
				t.Errorf("%s: %q is denied, want admitted", role, command)
			}
		}
		for _, command := range writes {
			if matchesAny(append(LocalReadOnlyAllowlist("/w"), p.Allow...), command) {
				t.Errorf("%s: %q is admitted, want denied", role, command)
			}
		}
	}
	for _, role := range []string{RoleReviewer, RoleGate, RoleArchitect, RoleUI} {
		p, err := ResolvePermission(registry.Project{}, role)
		if err != nil {
			t.Fatal(err)
		}
		if len(p.Allow) != 0 {
			t.Errorf("%s: allowlist %q, want none", role, p.Allow)
		}
		for _, command := range writes {
			if matchesAny(LocalReadOnlyAllowlist("/w"), command) {
				t.Errorf("%s: %q is admitted, want denied", role, command)
			}
		}
	}
}

func TestResolvePermissionUnknownRoleListsTheRoles(t *testing.T) {
	_, err := ResolvePermission(registry.Project{}, "bogus")
	if err == nil {
		t.Fatal("an unknown role was accepted")
	}
	msg := err.Error()
	if !strings.Contains(msg, `unknown role "bogus"`) {
		t.Errorf("message does not name the role: %s", msg)
	}
	for _, role := range []string{RoleImplementer, RoleReviewer, RoleGate, RoleArchitect, RoleUI, RoleSpecCheck, RoleSpecDraft} {
		if !strings.Contains(msg, role) {
			t.Errorf("message does not list %s: %s", role, msg)
		}
	}
	want := `unknown role "bogus" (roles: architect, gate, implementer, reviewer, spec-check, spec-draft, ui)`
	if msg != want {
		t.Errorf("message = %q, want %q", msg, want)
	}
}

func TestImplementerPresetGoIsTheBuiltInDefault(t *testing.T) {
	for _, check := range []string{"go test ./...", ""} {
		got, err := ImplementerPreset("go", check)
		if !slices.Contains(got, "Bash(ork show*)") {
			t.Error("go preset missing Bash(ork show*)")
		}
		if err != nil || !reflect.DeepEqual(got, DefaultImplementerAllowlist(check)) {
			t.Errorf("check %q: %q, %v", check, got, err)
		}
	}
}

func TestImplementerPresetPython(t *testing.T) {
	check := "python3 -m unittest discover -s tests -t tests"
	want := []string{
		"Read", "Grep", "Glob", "Edit", "Write",
		"Bash(slicer *)", "Bash(git status*)", "Bash(git diff*)", "Bash(git log*)", "Bash(git show*)",
		"Bash(git ls-files*)", "Bash(git mv*)", "Bash(git rm *)", "Bash(rm *)",
		"Bash(git -C * status*)", "Bash(git -C * diff*)", "Bash(git -C * log*)", "Bash(git -C * show*)",
		"Bash(git -C * ls-files*)", "Bash(git -C * mv*)", "Bash(git -C * rm *)",
		"Bash(git -C * grep*)",
		"Bash(adj check*)", "Bash(adj lint*)", "Bash(adj show*)", "Bash(adj inbox*)",
		"Bash(ork show*)",
		"Bash(ork api *)",
		"Bash(python3 -m unittest*)", "Bash(python3 -m unittest discover -s tests -t tests*)",
	}
	got, err := ImplementerPreset("python", check)
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("got  %q, %v\nwant %q", got, err, want)
	}
	// Without a check command the list ends with the unittest entry.
	got, err = ImplementerPreset("python", "")
	if err != nil || !reflect.DeepEqual(got, want[:len(want)-1]) {
		t.Fatalf("without a check command: %q, %v", got, err)
	}
	// Each call returns a slice of its own.
	got[0] = "Changed"
	if again, _ := ImplementerPreset("python", ""); again[0] != "Read" {
		t.Fatalf("callers share the preset: %q", again)
	}
}

func TestImplementerPresetsAllowOrkShow(t *testing.T) {
	for _, preset := range []string{"go", "python"} {
		t.Run(preset, func(t *testing.T) {
			list, err := ImplementerPreset(preset, "")
			if err != nil {
				t.Fatal(err)
			}
			if !slices.Contains(list, "Bash(ork show*)") {
				t.Error("preset missing Bash(ork show*)")
			}
			if !slices.Contains(list, "Bash(ork api *)") {
				t.Error("preset missing Bash(ork api *)")
			}
			show := slices.Index(list, "Bash(ork show*)")
			if slices.Index(list, "Bash(ork api *)") != show+1 {
				t.Errorf("Bash(ork api *) is not immediately after Bash(ork show*)")
			}
			for _, entry := range list {
				if strings.HasPrefix(entry, "Bash(ork") && entry != "Bash(ork show*)" && entry != "Bash(ork api *)" {
					t.Errorf("unexpected ork permission: %s", entry)
				}
			}
		})
	}
}

func TestImplementerPresetsAllowGitLsFilesAndMv(t *testing.T) {
	for _, preset := range PresetNames() {
		for _, entry := range []string{"Bash(git ls-files*)", "Bash(git -C * ls-files*)", "Bash(git mv*)", "Bash(git -C * mv*)"} {
			t.Run(preset+"/"+entry, func(t *testing.T) {
				list, err := ImplementerPreset(preset, "")
				if err != nil || !slices.Contains(list, entry) {
					t.Fatalf("%s missing %s: %v", preset, entry, err)
				}
			})
		}
	}
}

// TestImplementerPresetsAllowGitShow: the prefix entry and the worktree-pinned
// git -C entry admit read-only git show, and the pinned entry does not admit
// another worktree (S1230, adj 1348).
func TestImplementerPresetsAllowGitShow(t *testing.T) {
	for _, preset := range PresetNames() {
		t.Run(preset, func(t *testing.T) {
			list, err := ImplementerPreset(preset, "")
			if err != nil {
				t.Fatal(err)
			}
			for _, entry := range []string{"Bash(git show*)", "Bash(git -C * show*)"} {
				if !slices.Contains(list, entry) {
					t.Fatalf("%s missing %s", preset, entry)
				}
			}
			pinned := PinGitC(list, "/w")
			if !slices.Contains(pinned, "Bash(git -C /w show*)") {
				t.Fatalf("%s: git -C show entry is not pinned to /w", preset)
			}
			if !allowlistMatches("Bash(git -C /w show*)", "git -C /w show HEAD:internal/ids/ids_test.go") {
				t.Errorf("pinned entry does not match git -C /w show")
			}
			if allowlistMatches("Bash(git -C /w show*)", "git -C /other show HEAD:x") {
				t.Errorf("pinned entry matches another worktree")
			}
			t.Logf("preset %s allows git show", preset)
		})
	}
}

func TestImplementerPresetsAllowFileRemoval(t *testing.T) {
	for _, preset := range PresetNames() {
		for _, entry := range []string{"Bash(git rm *)", "Bash(git -C * rm *)", "Bash(rm *)"} {
			t.Run(preset+"/"+entry, func(t *testing.T) {
				list, err := ImplementerPreset(preset, "")
				if err != nil || !slices.Contains(list, entry) {
					t.Fatalf("%s missing %s: %v", preset, entry, err)
				}
			})
		}
	}
}

func TestImplementerPresetUnknownName(t *testing.T) {
	got, err := ImplementerPreset("rust", "")
	if err == nil || err.Error() != `unknown preset "rust" (presets: go, python)` || got != nil {
		t.Fatalf("got %q, %v", got, err)
	}
	if !reflect.DeepEqual(PresetNames(), []string{"go", "python"}) {
		t.Fatalf("PresetNames: %q", PresetNames())
	}
}

// gitWritesEndingIn is the fixed list of git write commands whose last
// argument is x (S586, S585). A `git -C * x*` entry let `*` span the
// subcommand and match every one of them.
func gitWritesEndingIn(x string) []string {
	return []string{
		"git -C /w commit -m " + x,
		"git -C /w push origin " + x,
		"git -C /w checkout " + x,
		"git -C /w reset --hard " + x,
		"git -C /w branch -D " + x,
		"git -C /w tag " + x,
	}
}

func matchingEntries(list []string, command string) []string {
	var got []string
	for _, entry := range list {
		if allowlistMatches(entry, command) {
			got = append(got, entry)
		}
	}
	return got
}

// S2003 (adj 1260): every read-only Claude list admits exactly
// `ork ai feedback`, and no other form of that command or of `ork ai`.
func TestReadOnlyAllowlistAllowsAIFeedback(t *testing.T) {
	lists := map[string][]string{
		"LocalReadOnlyAllowlist":        LocalReadOnlyAllowlist("/w"),
		"CloudUIAllowlist":              CloudUIAllowlist("/w"),
		"ReviewerGateReadOnlyAllowlist": ReviewerGateReadOnlyAllowlist("/w"),
	}
	denied := []string{
		"ork ai feedback --json", "ork ai feedback extra",
		"ork ai instructions", "ork ai skill --install",
		"ork ai hook --install", "ork ai tick", "ork feedback accept k",
	}
	for name, list := range lists {
		if got := matchingEntries(list, "ork ai feedback"); !slices.Equal(got, []string{"Bash(ork ai feedback)"}) {
			t.Errorf("%s: entries matching %q = %q, want only Bash(ork ai feedback)", name, "ork ai feedback", got)
		}
		for _, command := range denied {
			if got := matchingEntries(list, command); len(got) != 0 {
				t.Errorf("%s: entries %q match %q", name, got, command)
			}
		}
	}
}

// S1513: the spec check may list worktrees, plain or pinned to its own
// checkout, and no other git worktree subcommand.
func TestSpecCheckWorktreeListAllowlist(t *testing.T) {
	list := SpecCheckWorktreeList("/w")
	for _, command := range []string{"git worktree list", "git worktree list --porcelain", "git -C /w worktree list", "git -C /w worktree list --porcelain"} {
		if got := matchingEntries(list, command); len(got) == 0 {
			t.Errorf("no entry matches %q in %q", command, list)
		}
	}
	for _, sub := range []string{"add", "remove", "prune", "move", "unlock"} {
		for _, command := range []string{"git worktree " + sub, "git -C /w worktree " + sub} {
			if got := matchingEntries(list, command); len(got) != 0 {
				t.Errorf("entries %q match %q", got, command)
			}
		}
	}
	if got := matchingEntries(list, "git -C /other worktree list"); len(got) != 0 {
		t.Errorf("entries %q match git -C /other worktree list", got)
	}
	if got := matchingEntries(list, "git -C /w commit -m 'worktree list'"); len(got) != 0 {
		t.Errorf("entries %q match commit whose message is worktree list", got)
	}
	if got := SpecCheckWorktreeList("/w with space"); !slices.Equal(got, []string{"Bash(git worktree list*)"}) {
		t.Errorf("space worktree list = %q", got)
	}
}

// S586 (adj 577, launch.read-only-git-c-form): no read-only entry may match a
// git write that ends in a subcommand name.
func TestReadOnlyAllowlistRefusesGitWritesEndingInASubcommand(t *testing.T) {
	lists := map[string][]string{"local": LocalReadOnlyAllowlist("/w"), "cloudui": CloudUIAllowlist("/w")}
	for name, list := range lists {
		for _, x := range []string{"diff", "log", "status", "show", "ls-files", "merge-base"} {
			for _, command := range gitWritesEndingIn(x) {
				t.Run(name+"/"+command, func(t *testing.T) {
					if got := matchingEntries(list, command); len(got) != 0 {
						t.Errorf("entries %q match %q", got, command)
					}
				})
			}
		}
	}
}

func TestEveryRoleAllowlistHoldsOrkAPI(t *testing.T) {
	for _, preset := range []string{"go", "python"} {
		list, err := ImplementerPreset(preset, "")
		if err != nil || !slices.Contains(list, "Bash(ork api *)") {
			t.Fatalf("%s preset: %v, %v", preset, list, err)
		}
	}
	if !slices.Contains(LocalReadOnlyAllowlist("/w"), "Bash(ork api *)") {
		t.Fatal("LocalReadOnlyAllowlist lacks Bash(ork api *)")
	}
	if !slices.Contains(CloudUIAllowlist("/w"), "Bash(ork api *)") {
		t.Fatal("CloudUIAllowlist lacks Bash(ork api *)")
	}
	for _, role := range []string{RoleReviewer, RoleGate, RoleArchitect, RoleUI} {
		got, err := ResolvePermission(registry.Project{}, role)
		if err != nil || !got.ReadOnly || len(got.Allow) != 0 {
			t.Fatalf("%s: %+v, %v", role, got, err)
		}
	}
}

func TestOrkAPIGrantMatchesNoOtherOrkCommand(t *testing.T) {
	list, err := ImplementerPreset("go", "")
	if err != nil || !slices.Contains(list, "Bash(ork api *)") {
		t.Fatalf("preset lacks the grant: %v", err)
	}
	const entry = "Bash(ork api *)"
	if !allowlistMatches(entry, "ork api outline a.go") {
		t.Error("grant does not match ork api outline a.go")
	}
	if !allowlistMatches(entry, "ork api sym ReadLogEntry --json") {
		t.Error("grant does not match ork api sym ReadLogEntry --json")
	}
	if allowlistMatches(entry, "ork approve X") {
		t.Error("grant matches ork approve X")
	}
	if allowlistMatches(entry, "ork apix") {
		t.Error("grant matches ork apix")
	}
}

func TestAllowlistMatchesAPIRefs(t *testing.T) {
	const entry = "Bash(ork api *)"
	if !allowlistMatches(entry, "ork api refs Foo") {
		t.Fatal("grant does not match ork api refs Foo")
	}
	if !allowlistMatches(entry, "ork api refs Foo --json") {
		t.Fatal("grant does not match ork api refs Foo --json")
	}
	list, err := ImplementerPreset("go", "")
	if err != nil || !slices.Contains(list, entry) {
		t.Fatalf("implementer preset lacks %s: %v", entry, err)
	}
	if !slices.Contains(LocalReadOnlyAllowlist("/w"), entry) {
		t.Fatal("local read-only list lacks Bash(ork api *)")
	}
}

func TestAllowlistMatchesAPIChanged(t *testing.T) {
	const entry = "Bash(ork api *)"
	if !allowlistMatches(entry, "ork api changed") {
		t.Fatal("grant does not match ork api changed")
	}
	if !allowlistMatches(entry, "ork api changed --json") {
		t.Fatal("grant does not match ork api changed --json")
	}
}

func TestReadOnlyAllowlistPinsGitCToTheWorktree(t *testing.T) {
	lists := map[string][]string{"local": LocalReadOnlyAllowlist("/w"), "cloudui": CloudUIAllowlist("/w")}
	for name, list := range lists {
		for _, command := range []string{"git -C /w status", "git -C /w show HEAD:f", "git -C /w merge-base main HEAD"} {
			if len(matchingEntries(list, command)) == 0 {
				t.Errorf("%s: no entry matches %q", name, command)
			}
		}
		for _, command := range []string{"git -C /other status", "git -C /w/sub status"} {
			if got := matchingEntries(list, command); len(got) != 0 {
				t.Errorf("%s: entries %q match %q", name, got, command)
			}
		}
		for _, entry := range list {
			if strings.HasPrefix(entry, "Bash(git -C *") {
				t.Errorf("%s: unpinned entry %s", name, entry)
			}
		}
	}
}

// S586, S585 (adj 577): the implementer presets, pinned to the worktree, refuse
// the writes that end in one of their subcommand names.
func TestImplementerGitCEntriesRefuseWritesEndingInASubcommand(t *testing.T) {
	for _, preset := range PresetNames() {
		list, err := ImplementerPreset(preset, "")
		if err != nil {
			t.Fatal(err)
		}
		pinned := PinGitC(list, "/w")
		for _, x := range []string{"status", "diff", "log", "ls-files", "mv", "rm"} {
			for _, command := range gitWritesEndingIn(x) {
				if got := matchingEntries(pinned, command); len(got) != 0 {
					t.Errorf("%s: entries %q match %q", preset, got, command)
				}
			}
		}
		for _, command := range []string{"git -C /w status", "git -C /w mv a b", "git -C /w rm f"} {
			if len(matchingEntries(pinned, command)) == 0 {
				t.Errorf("%s: no entry matches %q", preset, command)
			}
		}
	}
}

func TestPinGitC(t *testing.T) {
	in := []string{"Read", "Bash(git -C * status*)", "Bash(git -C * rm *)", "Bash(go -C * test*)", "Bash(go -C * vet*)", "Bash(go test*)", "Bash(git status*)"}
	want := []string{"Read", "Bash(git -C /w status*)", "Bash(git -C /w rm *)", "Bash(go -C /w test*)", "Bash(go -C /w vet*)", "Bash(go test*)", "Bash(git status*)"}
	snapshot := slices.Clone(in)
	got := PinGitC(in, "/w")
	if !reflect.DeepEqual(got, want) {
		t.Errorf("PinGitC = %q, want %q", got, want)
	}
	if !reflect.DeepEqual(in, snapshot) {
		t.Errorf("PinGitC changed its input: %q", in)
	}
	got[0] = "Changed"
	if in[0] != "Read" {
		t.Errorf("the result shares the input's array")
	}
	// A worktree that is not one safe absolute path drops every git -C and go -C entry.
	for _, bad := range []string{"", "w", "rel/w", "/a b", "/a*b", "/a,b", "/a'b", `/a"b`, "/a(b", "/a)b"} {
		if got, want := PinGitC(in, bad), []string{"Read", "Bash(go test*)", "Bash(git status*)"}; !reflect.DeepEqual(got, want) {
			t.Errorf("worktree %q: %q, want %q", bad, got, want)
		}
	}
}

// S586 (adj 579): rolePermission pins the implementer's and a part's git -C
// entries to the run's worktree, with or without grants. Grants are added as
// written. A read-only role gets no allowlist.
func TestRolePermissionPinsGitCForImplementerAndPart(t *testing.T) {
	e := &Engine{proj: registry.Project{CheckCommand: "go test ./..."}}
	grant := "Bash(git -C * log*)"
	for name, rec := range map[string]runrec.Record{
		"no grants": {Worktree: "/w"},
		"grants":    {Worktree: "/w", Grants: []string{grant}},
	} {
		for _, role := range []string{RoleImplementer, RolePart} {
			got, err := e.rolePermission(rec, role)
			if err != nil || got.ReadOnly {
				t.Fatalf("%s %s: %+v, %v", name, role, got, err)
			}
			for _, entry := range []string{"Bash(git -C /w status*)", "Bash(git -C /w diff*)", "Bash(git -C /w mv*)", "Bash(git -C /w rm *)", "Bash(go -C /w test*)", "Bash(go -C /w vet*)"} {
				if !slices.Contains(got.Allow, entry) {
					t.Errorf("%s %s: missing %s in %q", name, role, entry, got.Allow)
				}
			}
			for _, entry := range got.Allow {
				if (strings.HasPrefix(entry, "Bash(git -C *") || strings.HasPrefix(entry, "Bash(go -C *")) && entry != grant {
					t.Errorf("%s %s: unpinned entry %s", name, role, entry)
				}
			}
			if has := slices.Contains(got.Allow, grant); has != (len(rec.Grants) > 0) {
				t.Errorf("%s %s: grant present = %v", name, role, has)
			}
		}
	}
	for _, role := range []string{RoleReviewer, RoleGate, RoleArchitect, RoleUI} {
		got, err := e.rolePermission(runrec.Record{Worktree: "/w", Grants: []string{grant}}, role)
		if err != nil || !got.ReadOnly || len(got.Allow) != 0 {
			t.Errorf("%s: %+v, %v", role, got, err)
		}
	}
	// The registry's own list is not rewritten.
	if got, _ := ResolvePermission(e.proj, RoleImplementer); !slices.Contains(got.Allow, "Bash(git -C * status*)") {
		t.Errorf("ResolvePermission rewrote the template: %q", got.Allow)
	}
	if got, _ := ResolvePermission(e.proj, RoleImplementer); !slices.Contains(got.Allow, "Bash(go -C * test*)") {
		t.Errorf("ResolvePermission rewrote the Go template: %q", got.Allow)
	}
}

func TestReviewerTempSlicerWritesPinTheRootToTheTempDir(t *testing.T) {
	list := ReviewerTempSlicerWrites("/t/run/reviewer-1")
	for _, command := range []string{
		"slicer init --root /t/run/reviewer-1", "slicer init --force --relay-roles --root /t/run/reviewer-1",
		`slicer add "x" --root /t/run/reviewer-1`, "slicer set S1 --status done --root /t/run/reviewer-1",
		`slicer note S1 --text "x" --root /t/run/reviewer-1`, `slicer done S1 --note "x" --root /t/run/reviewer-1`, "slicer relay-roles add r1 --root /t/run/reviewer-1",
	} {
		t.Run(command, func(t *testing.T) {
			if len(matchingEntries(list, command)) == 0 {
				t.Errorf("no entry matches %q", command)
			}
		})
	}
}

func TestReviewerTempSlicerWritesRefuseOtherRoots(t *testing.T) {
	list := append(LocalReadOnlyAllowlist("/w"), ReviewerTempSlicerWrites("/t/run/reviewer-1")...)
	for _, command := range []string{
		"slicer init --root /w", "slicer init --root /t/run/reviewer-10", "slicer init --root /t/run/reviewer-1/sub", "slicer init --root /t/run/reviewer-1/../x", "slicer init --root /t/run/reviewer-1 --root /w",
		"slicer init --root /t/run/reviewer-1 /w", "slicer init", "slicer init --root=/t/run/reviewer-1",
		`slicer note S1 --text "--root /t/run/reviewer-1" --root /w`, `slicer note S1 --root /w --text "x --root /t/run/reviewer-1"`,
		"slicer --root /t/run/reviewer-1 init", "slicer ai relay --init-roles --root /t/run/reviewer-1", `slicer changelog add S1 --text "x" --root /t/run/reviewer-1`,
		`slicer note S505 --text "x" --root /w`, `slicer done S505 --note "x" --root /w`, `slicer set S505 --field status=done --root /w`, "slicer ai relay --init-roles --force --root /w", `slicer changelog add S505 --text "x" --root /w`,
	} {
		t.Run(command, func(t *testing.T) {
			if got := matchingEntries(list, command); len(got) != 0 {
				t.Errorf("entries %q match %q", got, command)
			}
		})
	}
}

func TestReviewerTempSlicerWritesNeedASafeTempDir(t *testing.T) {
	for _, bad := range []string{"", "t", "rel/t", "/t/../u", "/a b", "/a*b", "/a,b", "/a'b", `/a"b`, "/a(b", "/a)b"} {
		t.Run(bad, func(t *testing.T) {
			if got := ReviewerTempSlicerWrites(bad); len(got) != 0 {
				t.Errorf("unsafe temp dir %q: %q", bad, got)
			}
		})
	}
	a := ReviewerTempSlicerWrites("/t/run/reviewer-1")
	snapshot := slices.Clone(a)
	b := ReviewerTempSlicerWrites("/t/run/reviewer-1")
	if len(a) == 0 || len(b) == 0 {
		t.Fatal("missing temp slicer writes")
	}
	a[0] = "changed"
	if !slices.Equal(b, snapshot) {
		t.Errorf("calls share their backing array: %q", b)
	}
}

// A reviewer or gate may run its own Python script from its temp dir in
// isolated mode (adj 1268, S1130). The entry admits any arguments, so the test
// pins the script's place and the -I flag, not the arguments.
func TestReviewerTempPythonPinsTheTempDir(t *testing.T) {
	list := ReviewerTempPython("/t/run/reviewer-1")
	if !slices.Equal(list, []string{"Bash(python3 -I /t/run/reviewer-1/*)"}) {
		t.Fatalf("ReviewerTempPython = %q", list)
	}
	for _, command := range []string{
		"python3 -I /t/run/reviewer-1/codes.py",
		"python3 -I /t/run/reviewer-1/codes.py /w/internal/a.go /refs/ids.py",
	} {
		if len(matchingEntries(list, command)) == 0 {
			t.Errorf("no entry matches %q", command)
		}
	}
	for _, command := range []string{
		"python3 /t/run/reviewer-1/codes.py",
		"python3 -I -c print(1)",
		"python3 -I /w/codes.py",
	} {
		if got := matchingEntries(list, command); len(got) != 0 {
			t.Errorf("entries %q match %q", got, command)
		}
	}
	for _, bad := range []string{"t/run", "/t/../u", "/a b"} {
		if got := ReviewerTempPython(bad); len(got) != 0 {
			t.Errorf("unsafe temp dir %q: %q", bad, got)
		}
	}
}

// A claude or claude-local architect, reviewer or gate may run probe.go from its
// process temp dir with go run (S1263, adj 1329). The entry is one exact argv: no
// program argument, second source, other file name, sub-directory, `..` path,
// worktree file or flag before the path matches it.
func TestReviewerTempGoRunIsOneExactEntry(t *testing.T) {
	const tmp = "/t/run/reviewer-1"
	list := ReviewerTempGoRun(tmp)
	if !slices.Equal(list, []string{"Bash(go run /t/run/reviewer-1/probe.go)"}) {
		t.Errorf("ReviewerTempGoRun = %q", list)
	}
	if len(matchingEntries(list, "go run "+tmp+"/probe.go")) == 0 {
		t.Errorf("no entry matches the probe command")
	}
	for _, command := range []string{
		"go run " + tmp + "/probe.go arg",
		"go run " + tmp + "/probe.go " + tmp + "/other.go",
		"go run " + tmp + "/other.go",
		"go run " + tmp + "/sub/probe.go",
		"go run " + tmp + "/../reviewer-1/probe.go",
		"go run /w/probe.go",
		"go run -race " + tmp + "/probe.go",
	} {
		if got := matchingEntries(list, command); len(got) != 0 {
			t.Errorf("entries %q match %q", got, command)
		}
	}
	for _, bad := range []string{"t/run", "/t/../u", "/a b", "/a*b"} {
		if got := ReviewerTempGoRun(bad); len(got) != 0 {
			t.Errorf("unsafe temp dir %q: %q", bad, got)
		}
	}
}

// A reviewer or gate may run the worktree's CLI with go run, pinned to its own
// temp dir by the HOME and XDG prefix and a trailing --root (S1325, adj 1357).
// The entry admits a CLI package and its arguments before --root, and nothing
// else: no other prefix, worktree, root, tail or go form.
func TestReviewerTempCLIRunPinsWorktreeAndTempDir(t *testing.T) {
	const tmp = "/t/run/reviewer-1"
	list := ReviewerTempCLIRun("/w", tmp)
	if !slices.Equal(list, []string{"Bash(HOME=/t/run/reviewer-1 XDG_CONFIG_HOME=/t/run/reviewer-1 XDG_STATE_HOME=/t/run/reviewer-1 go -C /w run ./cmd/* --root /t/run/reviewer-1)"}) {
		t.Fatalf("ReviewerTempCLIRun = %q", list)
	}
	pre := "HOME=" + tmp + " XDG_CONFIG_HOME=" + tmp + " XDG_STATE_HOME=" + tmp + " "
	for _, command := range []string{
		pre + "go -C /w run ./cmd/slicer init --root " + tmp,
		pre + "go -C /w run ./cmd/slicer init --json --root " + tmp,
	} {
		if len(matchingEntries(list, command)) == 0 {
			t.Errorf("no entry matches %q", command)
		}
	}
	for _, command := range []string{
		"go -C /w run ./cmd/slicer init --root " + tmp,
		pre + "go -C /x run ./cmd/slicer init --root " + tmp,
		"HOME=/u XDG_CONFIG_HOME=" + tmp + " XDG_STATE_HOME=" + tmp + " go -C /w run ./cmd/slicer init --root " + tmp,
		pre + "go -C /w run ./cmd/slicer init --root /t/run/reviewer-2",
		pre + "go -C /w run ./cmd/slicer init --root " + tmp + " extra",
		pre + "go -C /w build ./cmd/slicer --root " + tmp,
		pre + "go -C /w test ./internal/engine --root " + tmp,
	} {
		if got := matchingEntries(list, command); len(got) != 0 {
			t.Errorf("entries %q match %q", got, command)
		}
	}
	for _, bad := range []string{"t/run", "/t/../u", "/a b", "/a*b"} {
		if got := ReviewerTempCLIRun(bad, tmp); len(got) != 0 {
			t.Errorf("unsafe worktree %q: %q", bad, got)
		}
		if got := ReviewerTempCLIRun("/w", bad); len(got) != 0 {
			t.Errorf("unsafe temp dir %q: %q", bad, got)
		}
	}
}

func TestReviewerTempCopiesPinWorktreeAndTempDir(t *testing.T) {
	list := ReviewerTempCopies("/w", "/t/run/reviewer-1")
	for _, command := range []string{
		"cp /w/internal/engine/brief.go /t/run/reviewer-1",
		"cp /w/a /t/run/reviewer-1",
	} {
		t.Run(command, func(t *testing.T) {
			if len(matchingEntries(list, command)) == 0 {
				t.Errorf("no entry matches %q", command)
			}
		})
	}
}

// The grant admits several worktree sources before the exact temp dir, and
// refuses a destination with a trailing slash or a path under the temp dir
// (S714, adj 766). The reviewer brief names the same form.
func TestReviewerTempCopiesAdmitSeveralSources(t *testing.T) {
	list := ReviewerTempCopies("/w", "/t/run/reviewer-1")
	if len(list) == 0 {
		t.Fatal("no copy entries, so the cases prove nothing")
	}
	for _, tc := range []struct {
		command string
		want    bool
	}{
		{"cp /w/a /w/b /t/run/reviewer-1", true},
		{"cp /w/a /t/run/reviewer-1/", false},
		{"cp /w/a /t/run/reviewer-1/a", false},
	} {
		t.Run(tc.command, func(t *testing.T) {
			if got := len(matchingEntries(list, tc.command)) > 0; got != tc.want {
				t.Errorf("%q matches = %v, want %v", tc.command, got, tc.want)
			}
		})
	}
}

func TestReviewerTempCopiesRefuseOtherTargets(t *testing.T) {
	list := append(LocalReadOnlyAllowlist("/w"), ReviewerTempCopies("/w", "/t/run/reviewer-1")...)
	if len(ReviewerTempCopies("/w", "/t/run/reviewer-1")) == 0 {
		t.Fatal("no copy entries, so the refusals prove nothing")
	}
	for _, command := range []string{
		"cp /w/a /w/b",
		"cp /w/a /t/run/reviewer-10",
		"cp /w/a /t/run/reviewer-1/sub",
		"cp /t/run/reviewer-1/a /w/a",
		"cp /etc/passwd /t/run/reviewer-1",
		"cp /w/a /t/run/reviewer-1 /w",
		"cp -t /w/d /w/a /t/run/reviewer-1",
		"cp /w/a /t/run/reviewer-1 ; rm /w/a",
	} {
		t.Run(command, func(t *testing.T) {
			if got := matchingEntries(list, command); len(got) != 0 {
				t.Errorf("entries %q match %q", got, command)
			}
		})
	}
}

// The glob cannot refuse a -t DIR flag after the first source or a second
// source. The code comment on ReviewerTempCopies names that residual risk
// (adj 726, roles.reviewer-temp-copy); this test pins the note.
func TestReviewerTempCopiesCommentNamesResidualRisk(t *testing.T) {
	src, err := os.ReadFile("perm.go")
	if err != nil {
		t.Fatal(err)
	}
	text := string(src)
	at := strings.Index(text, "func ReviewerTempCopies(")
	if at < 0 {
		t.Fatal("perm.go has no ReviewerTempCopies")
	}
	doc := text[:at]
	doc = doc[strings.LastIndex(doc, "\n\n")+2:]
	for _, want := range []string{"Residual risk", "-t DIR", "second source", "adj 726", "S668"} {
		if !strings.Contains(doc, want) {
			t.Errorf("the ReviewerTempCopies comment lacks %q:\n%s", want, doc)
		}
	}
}

// The glob's `*` admits every flag cp takes. The comment on ReviewerTempCopies
// must name each one the table in globflags.go lists for cp, so a flag added to
// the table fails here until the comment names it (S699, adj 744).
func TestReviewerTempCopiesCommentNamesEveryAdmittedFlag(t *testing.T) {
	src, err := os.ReadFile("perm.go")
	if err != nil {
		t.Fatal(err)
	}
	text := string(src)
	at := strings.Index(text, "func ReviewerTempCopies(")
	if at < 0 {
		t.Fatal("perm.go has no ReviewerTempCopies")
	}
	doc := text[:at]
	doc = doc[strings.LastIndex(doc, "\n\n")+2:]
	risks := globFlagsFor("cp")
	if len(risks) == 0 {
		t.Fatal("the cp table is empty, so the comment check proves nothing")
	}
	for _, risk := range risks {
		for _, flag := range risk.Flags {
			// A flag is a whole word: `-s` must not match inside `--symbolic-link`.
			if !regexp.MustCompile(`(^|[^A-Za-z0-9-])` + regexp.QuoteMeta(flag) + `($|[^A-Za-z0-9-])`).MatchString(doc) {
				t.Errorf("the ReviewerTempCopies comment does not name the cp flag %q:\n%s", flag, doc)
			}
		}
	}
}

// The trailing * of gofmt -l* and gofmt -d* admits every flag gofmt takes.
// The comment on LocalReadOnlyAllowlist must name each one the table in
// globflags.go lists for gofmt, and must name that table, so a flag added to
// the table fails here until the comment names it (S773, adj 744).
func TestLocalReadOnlyAllowlistCommentNamesEveryGofmtFlag(t *testing.T) {
	src, err := os.ReadFile("perm.go")
	if err != nil {
		t.Fatal(err)
	}
	text := string(src)
	at := strings.Index(text, "func LocalReadOnlyAllowlist(")
	if at < 0 {
		t.Fatal("perm.go has no LocalReadOnlyAllowlist")
	}
	doc := text[:at]
	doc = doc[strings.LastIndex(doc, "\n\n")+2:]
	risks := globFlagsFor("gofmt")
	if len(risks) == 0 {
		t.Fatal("the gofmt table is empty, so the comment check proves nothing")
	}
	for _, risk := range risks {
		for _, flag := range risk.Flags {
			// A flag is a whole word: `-w` must not match inside a longer flag.
			if !regexp.MustCompile(`(^|[^A-Za-z0-9-])` + regexp.QuoteMeta(flag) + `($|[^A-Za-z0-9-])`).MatchString(doc) {
				t.Errorf("the LocalReadOnlyAllowlist comment does not name the gofmt flag %q:\n%s", flag, doc)
			}
		}
	}
	if !strings.Contains(doc, "globFlagRisks") {
		t.Errorf("the LocalReadOnlyAllowlist comment does not name globFlagRisks:\n%s", doc)
	}
}

// The trailing * of go list* admits the build flags -toolexec and -exec, which
// run a program. The comment on LocalReadOnlyAllowlist must name each flag the
// go table in globflags.go lists, and must name that table (S1408, adj 1394).
func TestLocalReadOnlyAllowlistCommentNamesEveryGoFlag(t *testing.T) {
	src, err := os.ReadFile("perm.go")
	if err != nil {
		t.Fatal(err)
	}
	text := string(src)
	at := strings.Index(text, "func LocalReadOnlyAllowlist(")
	if at < 0 {
		t.Fatal("perm.go has no LocalReadOnlyAllowlist")
	}
	doc := text[:at]
	doc = doc[strings.LastIndex(doc, "\n\n")+2:]
	risks := globFlagsFor("go")
	if len(risks) == 0 {
		t.Fatal("the go table is empty, so the comment check proves nothing")
	}
	for _, risk := range risks {
		for _, flag := range risk.Flags {
			// A flag is a whole word: `-exec` must not match inside `-toolexec`.
			if !regexp.MustCompile(`(^|[^A-Za-z0-9-])` + regexp.QuoteMeta(flag) + `($|[^A-Za-z0-9-])`).MatchString(doc) {
				t.Errorf("the LocalReadOnlyAllowlist comment does not name the go flag %q:\n%s", flag, doc)
			}
		}
	}
	if !strings.Contains(doc, "globFlagRisks") {
		t.Errorf("the LocalReadOnlyAllowlist comment does not name globFlagRisks:\n%s", doc)
	}
}

func TestReviewerTempCopiesNeedSafeDirs(t *testing.T) {
	bads := []string{"", "t", "rel/t", "/t/../u", "/a b", "/a*b", "/a,b", "/a'b", `/a"b`, "/a(b", "/a)b"}
	for _, bad := range bads {
		t.Run("tmp "+bad, func(t *testing.T) {
			if got := ReviewerTempCopies("/w", bad); len(got) != 0 {
				t.Errorf("unsafe temp dir %q: %q", bad, got)
			}
		})
		t.Run("worktree "+bad, func(t *testing.T) {
			if got := ReviewerTempCopies(bad, "/t/run/reviewer-1"); len(got) != 0 {
				t.Errorf("unsafe worktree %q: %q", bad, got)
			}
		})
	}
	a := ReviewerTempCopies("/w", "/t/run/reviewer-1")
	snapshot := slices.Clone(a)
	b := ReviewerTempCopies("/w", "/t/run/reviewer-1")
	if len(a) == 0 || len(b) == 0 {
		t.Fatal("missing temp copies")
	}
	a[0] = "changed"
	if !slices.Equal(b, snapshot) {
		t.Errorf("calls share their backing array: %q", b)
	}
}

// ReviewerRefsCompare lets cmp and diff compare a run reference copy, first,
// with a worktree file, second (S1243, owner decision of 2026-12-11). The
// operands must be in that order, so a refs file as the second operand, or a
// first operand outside the refs dir, matches no entry.
func TestReviewerRefsComparePinRefsAndWorktree(t *testing.T) {
	list := ReviewerRefsCompare("/t/run/refs", "/w")
	if len(list) == 0 {
		t.Fatal("no compare entries, so the cases prove nothing")
	}
	for _, command := range []string{
		"cmp /t/run/refs/python-ref/ids.py /w/internal/x/ids.go",
		"diff /t/run/refs/python-ref/ids.py /w/internal/x/ids.go",
	} {
		t.Run(command, func(t *testing.T) {
			if len(matchingEntries(list, command)) == 0 {
				t.Errorf("no entry matches %q", command)
			}
		})
	}
	for _, command := range []string{
		"cmp /w/internal/x/ids.go /t/run/refs/python-ref/ids.py",
		"diff /w/internal/x/ids.go /t/run/refs/python-ref/ids.py",
		"cmp /etc/passwd /w/internal/x/ids.go",
		"cmp /t/run/refs-other/ids.py /w/internal/x/ids.go",
		"cp /t/run/refs/python-ref/ids.py /w/internal/x/ids.go",
	} {
		t.Run("refused "+command, func(t *testing.T) {
			if got := matchingEntries(list, command); len(got) != 0 {
				t.Errorf("entries %q match %q", got, command)
			}
		})
	}
	for _, bad := range []string{"", "refs", "rel/refs", "/t/../refs", "/a b", "/a*b"} {
		if got := ReviewerRefsCompare(bad, "/w"); len(got) != 0 {
			t.Errorf("unsafe refs dir %q: %q", bad, got)
		}
		if got := ReviewerRefsCompare("/t/run/refs", bad); len(got) != 0 {
			t.Errorf("unsafe worktree %q: %q", bad, got)
		}
	}
}

// RefsDirListings gives the refs dir and each real directory under it, at any
// depth, an exact ls entry (S1262, adj 1328, S1346, adj 1364). A file, a symlink
// (even one to a dir), a directory whose name holds a comma (and what is under
// it) and an unsafe refs dir get none. An unreadable dir keeps its own entry only.
func TestRefsDirListingsEntries(t *testing.T) {
	refs := t.TempDir()
	for _, dir := range []string{"python-ref/src/slicer", "a,b/inner"} {
		if err := os.MkdirAll(filepath.Join(refs, dir), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(refs, "python-ref", "src", "slicer", "sync.py"), []byte("x\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(refs, "top.txt"), []byte("x\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(refs, "python-ref"), filepath.Join(refs, "link")); err != nil {
		t.Fatal(err)
	}
	want := []string{
		"Bash(ls " + refs + ")",
		"Bash(ls " + filepath.Join(refs, "python-ref") + ")",
		"Bash(ls " + filepath.Join(refs, "python-ref", "src") + ")",
		"Bash(ls " + filepath.Join(refs, "python-ref", "src", "slicer") + ")",
	}
	if got := RefsDirListings(refs); !slices.Equal(got, want) {
		t.Errorf("RefsDirListings(%q) = %q, want %q", refs, got, want)
	}
	if got := RefsDirListings("/t/run/missing"); !slices.Equal(got, []string{"Bash(ls /t/run/missing)"}) {
		t.Errorf("unreadable dir: %q", got)
	}
	for _, bad := range []string{"", "refs", "/t/../refs", "/t/refs/"} {
		if got := RefsDirListings(bad); len(got) != 0 {
			t.Errorf("unsafe refs dir %q: %q", bad, got)
		}
	}
}

// The compare grant's glob admits every diff flag that reads a named file, so
// the comment on ReviewerRefsCompare must name each one the table in
// globflags.go lists for diff (S1243, adj 744).
func TestReviewerRefsCompareCommentNamesEveryAdmittedFlag(t *testing.T) {
	src, err := os.ReadFile("perm.go")
	if err != nil {
		t.Fatal(err)
	}
	text := string(src)
	at := strings.Index(text, "func ReviewerRefsCompare(")
	if at < 0 {
		t.Fatal("perm.go has no ReviewerRefsCompare")
	}
	doc := text[:at]
	doc = doc[strings.LastIndex(doc, "\n\n")+2:]
	risks := globFlagsFor("diff")
	if len(risks) == 0 {
		t.Fatal("the diff table is empty, so the comment check proves nothing")
	}
	for _, risk := range risks {
		for _, flag := range risk.Flags {
			// A flag is a whole word: `--from-file` must not match inside a longer flag.
			if !regexp.MustCompile(`(^|[^A-Za-z0-9-])` + regexp.QuoteMeta(flag) + `($|[^A-Za-z0-9-])`).MatchString(doc) {
				t.Errorf("the ReviewerRefsCompare comment does not name the diff flag %q:\n%s", flag, doc)
			}
		}
	}
}

// ImplementerGoRun is the one go run entry (S1417, adj 1010,
// launch.implementer-go-run, temp-home): the env prefix names the role temp dir
// three times, and go -C pins the worktree.
func TestImplementerGoRunPinsWorktreeAndTempDir(t *testing.T) {
	got := ImplementerGoRun("/w", "/t")
	want := []string{"Bash(HOME=/t XDG_CONFIG_HOME=/t XDG_STATE_HOME=/t go -C /w run ./cmd/*)"}
	if !slices.Equal(got, want) {
		t.Errorf("ImplementerGoRun = %q, want %q", got, want)
	}
}

// A path that is not absolute, clean and free of shell words gives no entry, as
// ReviewerTempCopies does.
func TestImplementerGoRunNeedsSafeDirs(t *testing.T) {
	bads := []string{"", "w", "rel/t", "/w/../x", "/a b", "/a*b", "/a,b", "/a'b", `/a"b`, "/a(b", "/a)b"}
	for _, bad := range bads {
		t.Run("tmp "+bad, func(t *testing.T) {
			if got := ImplementerGoRun("/w", bad); len(got) != 0 {
				t.Errorf("unsafe temp dir %q: %q", bad, got)
			}
		})
		t.Run("worktree "+bad, func(t *testing.T) {
			if got := ImplementerGoRun(bad, "/t"); len(got) != 0 {
				t.Errorf("unsafe worktree %q: %q", bad, got)
			}
		})
	}
	a := ImplementerGoRun("/w", "/t")
	snapshot := slices.Clone(a)
	b := ImplementerGoRun("/w", "/t")
	if len(a) == 0 || len(b) == 0 {
		t.Fatal("missing go run entry")
	}
	a[0] = "changed"
	if !slices.Equal(b, snapshot) {
		t.Errorf("calls share their backing array: %q", b)
	}
}

// The entry admits the CLI package path and its arguments, and no go build form
// (S1417, adj 1010).
func TestImplementerGoRunMatchesOnlyTheRunForm(t *testing.T) {
	list := ImplementerGoRun("/w", "/t")
	if len(list) == 0 {
		t.Fatal("no go run entry, so the cases prove nothing")
	}
	pre := "HOME=/t XDG_CONFIG_HOME=/t XDG_STATE_HOME=/t "
	for _, tc := range []struct {
		command string
		want    bool
	}{
		{pre + "go -C /w run ./cmd/ork status", true},
		{pre + "go -C /w run ./cmd/ork", true},
		{"go -C /w run ./cmd/ork status", false},
		{pre + "go -C /x run ./cmd/ork status", false},
		{"HOME=/u XDG_CONFIG_HOME=/t XDG_STATE_HOME=/t go -C /w run ./cmd/ork", false},
		{pre + "go -C /w build ./cmd/ork", false},
		{pre + "go -C /w run -o x ./cmd/ork", false},
		{pre + "go -C /w run ./internal/x", false},
	} {
		t.Run(tc.command, func(t *testing.T) {
			if got := len(matchingEntries(list, tc.command)) > 0; got != tc.want {
				t.Errorf("%q matches = %v, want %v", tc.command, got, tc.want)
			}
		})
	}
}

func goWritesEndingIn(x string) []string {
	return []string{
		"go -C /w get example.com/m " + x,
		"go -C /w mod edit -droprequire=x " + x,
		"go -C /w build -o /w/bin " + x,
		"go -C /w install example.com/m " + x,
		"go -C /w generate " + x,
	}
}

func TestReadOnlyAllowlistIncludesGoDoc(t *testing.T) {
	for name, list := range map[string][]string{"local": LocalReadOnlyAllowlist("/w"), "cloudui": CloudUIAllowlist("/w")} {
		for _, entry := range []string{"Bash(go doc*)", "Bash(go -C /w doc*)"} {
			if !slices.Contains(list, entry) {
				t.Errorf("%s missing %s", name, entry)
			}
		}
		for _, command := range []string{"go doc ./internal/adjcli Client.Init", "go -C /w doc ./internal/adjcli Client.Init"} {
			if len(matchingEntries(list, command)) == 0 {
				t.Errorf("%s: no entry matches %q", name, command)
			}
		}
		for _, entry := range list {
			if strings.HasPrefix(entry, "Bash(go -C *") {
				t.Errorf("%s: unpinned %s", name, entry)
			}
		}
	}
}

func TestReadOnlyAllowlistIncludesGofmtDiff(t *testing.T) {
	for name, list := range map[string][]string{"local": LocalReadOnlyAllowlist("/w"), "cloudui": CloudUIAllowlist("/w")} {
		for _, entry := range []string{"Bash(gofmt -d*)", "Bash(gofmt -l*)"} {
			if !slices.Contains(list, entry) {
				t.Errorf("%s missing %s", name, entry)
			}
		}
		for _, command := range []string{"gofmt -d /w/internal/engine/brief_test.go", "gofmt -d .", "gofmt -l ."} {
			if len(matchingEntries(list, command)) == 0 {
				t.Errorf("%s: no entry matches %q", name, command)
			}
		}
	}
}

func TestReadOnlyAllowlistRefusesGofmtWrites(t *testing.T) {
	for name, list := range map[string][]string{"local": LocalReadOnlyAllowlist("/w"), "cloudui": CloudUIAllowlist("/w")} {
		for _, command := range []string{"gofmt -w /w/a.go", "gofmt -s -w /w/a.go", "gofmt -w -d /w/a.go", "gofmt /w/a.go -w"} {
			t.Run(name+"/"+command, func(t *testing.T) {
				if got := matchingEntries(list, command); len(got) != 0 {
					t.Errorf("entries %q match %q", got, command)
				}
			})
		}
	}
}

func TestReadOnlyAllowlistRefusesGoWritesEndingInDoc(t *testing.T) {
	for name, list := range map[string][]string{"local": LocalReadOnlyAllowlist("/w"), "cloudui": CloudUIAllowlist("/w")} {
		for _, command := range append(goWritesEndingIn("doc"), "go -C /other doc ./x", "go -C /w/sub doc ./x") {
			t.Run(name+"/"+command, func(t *testing.T) {
				if got := matchingEntries(list, command); len(got) != 0 {
					t.Errorf("entries %q match %q", got, command)
				}
			})
		}
	}
}

func TestReadOnlyAllowlistIncludesSlicerRelayRolesShow(t *testing.T) {
	for name, list := range map[string][]string{"local": LocalReadOnlyAllowlist("/w"), "cloudui": CloudUIAllowlist("/w")} {
		if !slices.Contains(list, "Bash(slicer relay-roles show*)") {
			t.Errorf("%s missing Bash(slicer relay-roles show*)", name)
		}
		for _, command := range []string{"slicer relay-roles show", "slicer relay-roles show --json --root /w", "slicer relay-roles show --root /w"} {
			if len(matchingEntries(list, command)) == 0 {
				t.Errorf("%s: no entry matches %q", name, command)
			}
		}
	}
}

func TestReadOnlyAllowlistRefusesRelayRolesWrites(t *testing.T) {
	for name, list := range map[string][]string{"local": LocalReadOnlyAllowlist("/w"), "cloudui": CloudUIAllowlist("/w")} {
		for _, command := range []string{"slicer relay-roles init", "slicer relay-roles init --force --root /w", "slicer relay-roles add r1 --root /w", "slicer relay-roles set r1 --root /w", "slicer relay-roles remove r1", "slicer relay-roles move r1 --root /w", "slicer relay-roles rule-add --root /w", "slicer relay-roles rule-edit --root /w", "slicer relay-roles rule-remove --root /w", "slicer relay-roles apply --stdin --root /w", "slicer relay-roles --root /w add r1", "slicer ai relay-roles --root /w"} {
			t.Run(name+"/"+command, func(t *testing.T) {
				if got := matchingEntries(list, command); len(got) != 0 {
					t.Errorf("entries %q match %q", got, command)
				}
			})
		}
	}
}

func TestReadOnlyAllowlistRefusesGoWritesEndingInTestOrVet(t *testing.T) {
	for name, list := range map[string][]string{"local": LocalReadOnlyAllowlist("/w"), "cloudui": CloudUIAllowlist("/w")} {
		for _, x := range []string{"test", "vet"} {
			for _, command := range goWritesEndingIn(x) {
				t.Run(name+"/"+command, func(t *testing.T) {
					if got := matchingEntries(list, command); len(got) != 0 {
						t.Errorf("entries %q match %q", got, command)
					}
				})
			}
		}
	}
}

func TestReadOnlyAllowlistPinsGoCToTheWorktree(t *testing.T) {
	for name, list := range map[string][]string{"local": LocalReadOnlyAllowlist("/w"), "cloudui": CloudUIAllowlist("/w")} {
		for _, command := range []string{"go -C /w test ./...", "go -C /w vet ./..."} {
			if len(matchingEntries(list, command)) == 0 {
				t.Errorf("%s: no entry matches %q", name, command)
			}
		}
		for _, command := range []string{"go -C /other test ./...", "go -C /w/sub test ./..."} {
			if got := matchingEntries(list, command); len(got) != 0 {
				t.Errorf("%s: entries %q match %q", name, got, command)
			}
		}
		for _, entry := range list {
			if strings.HasPrefix(entry, "Bash(go -C *") {
				t.Errorf("%s: unpinned entry %s", name, entry)
			}
		}
	}
}

func TestReadOnlyAllowlistIncludesGoListAndEnv(t *testing.T) {
	for name, list := range map[string][]string{"local": LocalReadOnlyAllowlist("/w"), "cloudui": CloudUIAllowlist("/w")} {
		for _, entry := range []string{"Bash(go list*)", "Bash(go -C /w list*)", "Bash(go env)", "Bash(go env GOROOT)", "Bash(go env GOPATH)", "Bash(go env GOOS)", "Bash(go env GOARCH)"} {
			if !slices.Contains(list, entry) {
				t.Errorf("%s missing %s", name, entry)
			}
		}
		for _, command := range []string{"go list -tags windows ./...", "go -C /w list -tags windows ./...", "go env", "go env GOROOT", "go env GOPATH", "go env GOOS", "go env GOARCH"} {
			if len(matchingEntries(list, command)) == 0 {
				t.Errorf("%s: no entry matches %q", name, command)
			}
		}
		for _, entry := range list {
			if strings.HasPrefix(entry, "Bash(go -C *") {
				t.Errorf("%s: unpinned %s", name, entry)
			}
		}
	}
}

// It asserts that writes stay denied, so it passes on the base by design. It
// guards against a grant (go env*, or go -C * list*) that admits a write.
// ork:passes-on-base
func TestReadOnlyAllowlistRefusesGoEnvWritesAndGoWritesEndingInList(t *testing.T) {
	for name, list := range map[string][]string{"local": LocalReadOnlyAllowlist("/w"), "cloudui": CloudUIAllowlist("/w")} {
		commands := append(goWritesEndingIn("list"), "go env -w GOFLAGS=x", "go env -u GOFLAGS", "go env GOROOT GOPATH", "go env -json", "go env GOFLAGS", "go -C /other list ./x", "go -C /w/sub list ./x")
		for _, command := range commands {
			t.Run(name+"/"+command, func(t *testing.T) {
				if got := matchingEntries(list, command); len(got) != 0 {
					t.Errorf("entries %q match %q", got, command)
				}
			})
		}
	}
}

func TestImplementerGoCEntriesRefuseWritesEndingInTestOrVet(t *testing.T) {
	list, err := ImplementerPreset("go", "")
	if err != nil {
		t.Fatal(err)
	}
	pinned := PinGitC(list, "/w")
	for _, x := range []string{"test", "vet"} {
		for _, command := range goWritesEndingIn(x) {
			if got := matchingEntries(pinned, command); len(got) != 0 {
				t.Errorf("entries %q match %q", got, command)
			}
		}
		if command := "go -C /w " + x + " ./..."; len(matchingEntries(pinned, command)) == 0 {
			t.Errorf("no entry matches %q", command)
		}
	}
	for _, entry := range pinned {
		if strings.HasPrefix(entry, "Bash(go -C *") {
			t.Errorf("unpinned entry %s", entry)
		}
	}
}

func TestImplementerPresetGoAllowsGoDoc(t *testing.T) {
	goList, err := ImplementerPreset("go", "")
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range []string{"Bash(go doc*)", "Bash(go -C * doc*)"} {
		if !slices.Contains(goList, entry) {
			t.Errorf("go preset missing %s", entry)
		}
	}
	pyList, err := ImplementerPreset("python", "")
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range pyList {
		if strings.HasPrefix(entry, "Bash(go") {
			t.Errorf("python preset holds %s", entry)
		}
	}
}

// S1242 (adj 1312): the go preset admits exactly
// `go build ./...` and exactly `go -C WORKTREE build ./...`, and no other go
// build form.
func TestImplementerPresetGoAllowsGoBuild(t *testing.T) {
	list, err := ImplementerPreset("go", "")
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range []string{"Bash(go build ./...)", "Bash(go -C * build ./...)"} {
		if !slices.Contains(list, entry) {
			t.Errorf("go preset missing %s", entry)
		}
	}
	pinned := PinGitC(list, "/w")
	for _, command := range []string{"go build ./...", "go -C /w build ./..."} {
		if len(matchingEntries(pinned, command)) == 0 {
			t.Errorf("no entry matches %q", command)
		}
	}
	for _, command := range []string{
		"go build", "go build ./cmd/ork", "go build -o bin ./...", "go build ./... -o bin",
		"go -C /x build ./...", "go -C /w/sub build ./...", "go -C /w build -o /w/bin ./...",
	} {
		if got := matchingEntries(pinned, command); len(got) != 0 {
			t.Errorf("entries %q match %q", got, command)
		}
	}
	pyList, err := ImplementerPreset("python", "")
	if err != nil {
		t.Fatal(err)
	}
	for _, command := range []string{"go build ./...", "go -C /w build ./..."} {
		if got := matchingEntries(pyList, command); len(got) != 0 {
			t.Errorf("python preset entries %q match %q", got, command)
		}
	}
}

func TestImplementerGoCEntriesRefuseWritesEndingInDoc(t *testing.T) {
	list, err := ImplementerPreset("go", "")
	if err != nil {
		t.Fatal(err)
	}
	pinned := PinGitC(list, "/w")
	for _, entry := range pinned {
		if strings.HasPrefix(entry, "Bash(go -C *") {
			t.Errorf("unpinned entry %s", entry)
		}
	}
	for _, command := range []string{"go -C /w doc ./internal/clitest Route", "go doc ./internal/clitest Route"} {
		if len(matchingEntries(pinned, command)) == 0 {
			t.Errorf("no entry matches %q", command)
		}
	}
	for _, command := range append(goWritesEndingIn("doc"), "go -C /other doc ./x", "go -C /w/sub doc ./x") {
		if got := matchingEntries(pinned, command); len(got) != 0 {
			t.Errorf("entries %q match %q", got, command)
		}
	}
}

func TestRolePermissionPinsTheImplementersGoDocEntry(t *testing.T) {
	e := &Engine{proj: registry.Project{CheckCommand: "go test ./..."}}
	got, err := e.rolePermission(runrec.Record{Worktree: "/w"}, RoleImplementer)
	if err != nil || got.ReadOnly {
		t.Fatalf("%+v, %v", got, err)
	}
	for _, entry := range []string{"Bash(go -C /w doc*)", "Bash(go doc*)"} {
		if !slices.Contains(got.Allow, entry) {
			t.Errorf("missing %s in %q", entry, got.Allow)
		}
	}
	if slices.Contains(got.Allow, "Bash(go -C * doc*)") {
		t.Errorf("unpinned doc entry in %q", got.Allow)
	}
	// A worktree that cannot be pinned drops the go -C entry and keeps go doc.
	got, err = e.rolePermission(runrec.Record{Worktree: ""}, RoleImplementer)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(got.Allow, "Bash(go doc*)") {
		t.Errorf("unpinned worktree dropped Bash(go doc*): %q", got.Allow)
	}
	for _, entry := range got.Allow {
		if strings.HasPrefix(entry, "Bash(go -C ") && strings.Contains(entry, " doc*") {
			t.Errorf("unpinned worktree kept %s", entry)
		}
	}
}

// S779 (adj 793, launch.implementer-git-grep): both presets allow the git -C
// grep template and no plain git grep.
func TestImplementerPresetsAllowGitGrep(t *testing.T) {
	for _, name := range PresetNames() {
		list, err := ImplementerPreset(name, "")
		if err != nil {
			t.Fatal(err)
		}
		if !slices.Contains(list, "Bash(git -C * grep*)") {
			t.Errorf("%s preset missing Bash(git -C * grep*): %q", name, list)
		}
		if slices.Contains(list, "Bash(git grep*)") {
			t.Errorf("%s preset holds a plain git grep entry", name)
		}
	}
}

func TestImplementerGitCGrepRefusesWritesEndingInGrep(t *testing.T) {
	list, err := ImplementerPreset("go", "")
	if err != nil {
		t.Fatal(err)
	}
	pinned := PinGitC(list, "/w")
	for _, entry := range pinned {
		if strings.HasPrefix(entry, "Bash(git -C *") {
			t.Errorf("unpinned entry %s", entry)
		}
	}
	allowed := "git -C /w grep -n spec-draft-apply -- internal/engine/brief.go docs/guide.md"
	if len(matchingEntries(pinned, allowed)) == 0 {
		t.Errorf("no entry matches %q", allowed)
	}
	for _, command := range append(gitWritesEndingIn("grep"), "git -C /other grep x", "git -C /w/sub grep x", "git grep x") {
		if got := matchingEntries(pinned, command); len(got) != 0 {
			t.Errorf("entries %q match %q", got, command)
		}
	}
}

// TestExactBash pins the exact-argument entry builder (S1781, Jon 2026-12-12).
func TestExactBash(t *testing.T) {
	for _, tc := range []struct {
		name string
		argv []string
		want string
		ok   bool
	}{
		{"plain", []string{"slicer", "refs", "S1", "--root", "ROOT"}, "Bash(slicer refs S1 --root ROOT)", true},
		{"space is quoted", []string{"echo", "a b"}, "Bash(echo 'a b')", true},
		{"empty argv", nil, "", false},
		{"empty arg", []string{"slicer", ""}, "", false},
		{"star", []string{"slicer", "S*"}, "", false},
		{"comma", []string{"a,b"}, "", false},
		{"open paren", []string{"a(b"}, "", false},
		{"close paren", []string{"a)b"}, "", false},
		{"newline", []string{"a\nb"}, "", false},
		{"carriage return", []string{"a\rb"}, "", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, ok := ExactBash(tc.argv...)
			if got != tc.want || ok != tc.ok {
				t.Errorf("ExactBash(%q) = %q, %v; want %q, %v", tc.argv, got, ok, tc.want, tc.ok)
			}
		})
	}
}

func TestRolePermissionPinsTheImplementersGitGrepEntry(t *testing.T) {
	e := &Engine{proj: registry.Project{CheckCommand: "go test ./..."}}
	for _, role := range []string{RoleImplementer, RolePart} {
		got, err := e.rolePermission(runrec.Record{Worktree: "/w"}, role)
		if err != nil || got.ReadOnly {
			t.Fatalf("%s: %+v, %v", role, got, err)
		}
		if !slices.Contains(got.Allow, "Bash(git -C /w grep*)") {
			t.Errorf("%s: missing Bash(git -C /w grep*) in %q", role, got.Allow)
		}
		if slices.Contains(got.Allow, "Bash(git -C * grep*)") {
			t.Errorf("%s: unpinned grep entry in %q", role, got.Allow)
		}
		// A worktree that cannot be pinned drops the entry (adj 580).
		got, err = e.rolePermission(runrec.Record{Worktree: ""}, role)
		if err != nil {
			t.Fatal(err)
		}
		for _, entry := range got.Allow {
			if strings.Contains(entry, "git -C") && strings.Contains(entry, " grep*") {
				t.Errorf("%s: unpinned worktree kept %s", role, entry)
			}
		}
	}
}
