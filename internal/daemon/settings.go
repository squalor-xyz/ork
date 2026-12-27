// SPDX-License-Identifier: GPL-3.0-or-later

package daemon

import (
	"errors"
	"fmt"
	"maps"
	"os"
	"slices"
	"strings"

	"github.com/squalor-xyz/ork/internal/engine"
	"github.com/squalor-xyz/ork/internal/ipc"
	"github.com/squalor-xyz/ork/internal/registry"
)

// validateProjectExtras checks the environment_lines, ref_bundle (S1420),
// permissions, implementer_preset, allow_add and vendor_env values of a
// projects.set call (S174 and S265, *proposed*), before the registry lock. A preset's name is
// checked when it is applied. Which roles may hold which permission is checked later, on
// the project as it would be saved. A key removed with a nil value is not
// checked, so an entry that a hand edit made odd can still be removed. No
// message quotes a vendor_env value.
func validateProjectExtras(p SetProjectParams) error {
	bad := func(err error) error {
		return &ipc.Error{Code: CodeBadParams, Message: err.Error()}
	}
	if p.EnvironmentLines != nil {
		for _, line := range *p.EnvironmentLines {
			if err := registry.ValidateEnvLine(line); err != nil {
				return bad(err)
			}
		}
	}
	if p.RefBundle != nil {
		// S1420; adj 1014: each file must exist now, as a regular file.
		if err := registry.ValidateRefBundle(*p.RefBundle); err != nil {
			return bad(err)
		}
		for _, path := range *p.RefBundle {
			info, err := os.Stat(path)
			if err != nil {
				return bad(fmt.Errorf("ref_bundle path %q: %w", path, err))
			}
			if !info.Mode().IsRegular() {
				return bad(fmt.Errorf("ref_bundle path %q is not a regular file", path))
			}
		}
	}
	for _, role := range slices.Sorted(maps.Keys(p.Permissions)) {
		if entry := p.Permissions[role]; entry != nil {
			if err := registry.ValidatePermissionEntry(role, *entry); err != nil {
				return bad(err)
			}
		}
	}
	if p.Preset != nil {
		if _, has := p.Permissions[engine.RoleImplementer]; has {
			return bad(errors.New("permissions and implementer_preset both set implementer"))
		}
	}
	for _, role := range slices.Sorted(maps.Keys(p.AllowAdd)) {
		if _, has := p.Permissions[role]; has {
			return bad(fmt.Errorf("permissions and allow_add both set %s", role))
		}
		if err := registry.ValidatePermissionEntry(role, registry.Permission{Allow: p.AllowAdd[role]}); err != nil {
			return bad(err)
		}
	}
	for _, vendor := range slices.Sorted(maps.Keys(p.VendorEnv)) {
		for _, key := range slices.Sorted(maps.Keys(p.VendorEnv[vendor])) {
			if v := p.VendorEnv[vendor][key]; v != nil {
				if err := registry.ValidateVendorEnv(vendor, key, *v); err != nil {
					return bad(err)
				}
			}
		}
	}
	return nil
}

// permissionError is the bad_params error for a role whose permission does not
// resolve. It names the registry key, permissions.ROLE, the form
// registry.ValidatePermissionEntry uses, so a --allow call reads as the
// registry entry it would write (S192).
func permissionError(role string, err error) error {
	return &ipc.Error{Code: CodeBadParams, Message: "permissions." + role + ": " + err.Error()}
}

// withProjectExtras returns proj with the environment_lines, permissions,
// implementer_preset, allow_add and vendor_env changes of p applied, in that
// order (proj holds the check command the call saves), on copies: proj is not changed. Every role
// in the permissions patch must resolve (engine.ResolvePermission) in the
// result, so a read-only role cannot get an allowlist and an unknown role is
// refused; the exception is a null entry for a key already in the file. An emptied map is dropped, so the file does not hold `{}`.
func withProjectExtras(proj registry.Project, p SetProjectParams) (registry.Project, error) {
	if p.EnvironmentLines != nil {
		proj.EnvironmentLines = slices.Clone(*p.EnvironmentLines)
		if len(proj.EnvironmentLines) == 0 {
			proj.EnvironmentLines = nil
		}
	}
	if len(p.Permissions) != 0 {
		had := proj.Permissions
		perms := maps.Clone(proj.Permissions)
		if perms == nil {
			perms = map[string]registry.Permission{}
		}
		for role, entry := range p.Permissions {
			if entry == nil {
				delete(perms, role)
				continue
			}
			perms[role] = registry.Permission{Preset: entry.Preset, Allow: slices.Clone(entry.Allow)}
		}
		if len(perms) == 0 {
			perms = nil
		}
		proj.Permissions = perms
		for _, role := range slices.Sorted(maps.Keys(p.Permissions)) {
			// A null entry removes any role key that is in the file, even one
			// ork does not know, so a hand-edited typo can be cleaned up.
			if _, existed := had[role]; existed && p.Permissions[role] == nil {
				continue
			}
			if _, err := engine.ResolvePermission(proj, role); err != nil {
				return registry.Project{}, permissionError(role, err)
			}
		}
	}
	if p.Preset != nil || len(p.AllowAdd) != 0 {
		perms := maps.Clone(proj.Permissions)
		if perms == nil {
			perms = map[string]registry.Permission{}
		}
		proj.Permissions = perms
		if p.Preset != nil {
			// The check command is the one the call saves, so the preset holds its entry.
			list, err := engine.ImplementerPreset(*p.Preset, proj.CheckCommand)
			if err != nil {
				return registry.Project{}, &ipc.Error{Code: CodeBadParams, Message: err.Error()}
			}
			perms[engine.RoleImplementer] = registry.Permission{Allow: list}
		}
		for _, role := range slices.Sorted(maps.Keys(p.AllowAdd)) {
			var list []string
			if role == engine.RoleImplementer {
				// No entry means the built-in default, which the owner then edits.
				current, err := engine.ResolvePermission(proj, role)
				if err != nil {
					return registry.Project{}, permissionError(role, err)
				}
				if current.ReadOnly {
					return registry.Project{}, &ipc.Error{Code: CodeBadParams, Message: "role implementer has the read-only preset, so allow_add cannot add to it (reset it with permissions, or replace the list)"}
				}
				list = slices.Clone(current.Allow)
			}
			for _, pattern := range p.AllowAdd[role] {
				if !slices.Contains(list, pattern) {
					list = append(list, pattern)
				}
			}
			perms[role] = registry.Permission{Allow: list}
		}
		for _, role := range slices.Sorted(maps.Keys(p.AllowAdd)) {
			if _, err := engine.ResolvePermission(proj, role); err != nil {
				return registry.Project{}, permissionError(role, err)
			}
		}
	}
	if len(p.VendorEnv) != 0 {
		env := map[string]map[string]string{}
		for vendor, keys := range proj.VendorEnv {
			env[vendor] = maps.Clone(keys)
		}
		for vendor, keys := range p.VendorEnv {
			for key, value := range keys {
				if value == nil {
					delete(env[vendor], key)
					continue
				}
				if env[vendor] == nil {
					env[vendor] = map[string]string{}
				}
				env[vendor][key] = *value
			}
			if len(env[vendor]) == 0 {
				delete(env, vendor)
			}
		}
		if len(env) == 0 {
			env = nil
		}
		proj.VendorEnv = env
	}
	return proj, nil
}

// settingsResult is the file-level settings of f, stored and effective.
func settingsResult(f *registry.File) SettingsResult {
	res := SettingsResult{
		GlobalCap: f.GlobalCap, DaemonIdleMinutes: f.DaemonIdleMinutes,
		EffectiveGlobalCap: f.GlobalCap, EffectiveDaemonIdleMinutes: f.DaemonIdleMinutes,
		LocalSlotCap: f.LocalSlotCap, EffectiveLocalSlotCap: f.LocalSlotCap,
		Owner: f.Owner, FileAnswers: f.FileAnswersOn(),
		DashboardArtifact: f.DashboardArtifact,
		VendorOutMinutes:  maps.Clone(f.VendorOutMinutes),
	}
	res.EffectiveVendorOutMinutes = make(map[string]int, len(vendorNames))
	for _, name := range vendorNames {
		res.EffectiveVendorOutMinutes[name] = engine.VendorOutMinutes(f.VendorOutMinutes, name)
	}
	if res.EffectiveGlobalCap == 0 {
		res.EffectiveGlobalCap = defaultGlobalCap
	}
	if res.EffectiveDaemonIdleMinutes == 0 {
		res.EffectiveDaemonIdleMinutes = registry.DefaultDaemonIdleMinutes
	}
	if res.EffectiveLocalSlotCap <= 0 {
		res.EffectiveLocalSlotCap = engine.DefaultLocalSlotCap
	}
	return res
}

// getSettings returns the registry's global_cap and daemon_idle_minutes with
// the values the daemon uses, and the owner and file_answers (S174 and S314,
// *proposed*).
func (d *Daemon) getSettings() (SettingsResult, error) {
	f, err := d.loadRegistry()
	if err != nil {
		return SettingsResult{}, err
	}
	return settingsResult(f), nil
}

// setSettings changes global_cap and daemon_idle_minutes (S174, *proposed*).
// Unfinished runs do not block it: the cap is read for every admission and the
// idle minutes each time the idle clock arms. It holds the run lock through
// Save, as setProject does, and then starts the queued runs that now fit, so a
// raised cap takes effect at once. A lowered cap stops nothing.
func (d *Daemon) setSettings(p SetSettingsParams) (SettingsResult, error) {
	bad := func(format string, args ...any) error {
		return &ipc.Error{Code: CodeBadParams, Message: fmt.Sprintf(format, args...)}
	}
	if p.GlobalCap == nil && p.DaemonIdleMinutes == nil && p.LocalSlotCap == nil && p.Owner == nil && p.FileAnswers == nil && p.DashboardArtifact == nil && len(p.VendorOutMinutes) == 0 {
		return SettingsResult{}, bad("settings.set sets no field")
	}
	for _, vendor := range slices.Sorted(maps.Keys(p.VendorOutMinutes)) {
		if !supportsVendor(vendor) {
			return SettingsResult{}, bad("vendor_out_minutes: unknown vendor %q (use one of %s)", vendor, vendorList())
		}
		if n := p.VendorOutMinutes[vendor]; n < 0 {
			return SettingsResult{}, bad("vendor_out_minutes: %s must not be negative, got %d", vendor, n)
		}
	}
	artifact := ""
	if p.DashboardArtifact != nil {
		artifact = strings.TrimSpace(*p.DashboardArtifact)
		if err := registry.ValidateArtifactSlug(artifact); err != nil {
			return SettingsResult{}, bad("dashboard_artifact: %v", err)
		}
	}
	owner := ""
	if p.Owner != nil {
		owner = strings.TrimSpace(*p.Owner)
		if strings.ContainsAny(owner, "\r\n\x00") {
			return SettingsResult{}, bad("owner must be one line without a NUL byte")
		}
	}
	for _, n := range []struct {
		name string
		v    *int
	}{{"global_cap", p.GlobalCap}, {"daemon_idle_minutes", p.DaemonIdleMinutes}, {"local_slot_cap", p.LocalSlotCap}} {
		if n.v != nil && *n.v < 0 {
			return SettingsResult{}, bad("%s must not be negative, got %d", n.name, *n.v)
		}
	}

	d.regMu.Lock()
	defer d.regMu.Unlock()
	f, err := d.loadRegistry()
	if err != nil {
		return SettingsResult{}, err
	}
	d.runs.mu.Lock()
	defer d.runs.mu.Unlock()
	if p.GlobalCap != nil {
		f.GlobalCap = *p.GlobalCap
	}
	if p.DaemonIdleMinutes != nil {
		f.DaemonIdleMinutes = *p.DaemonIdleMinutes
	}
	if p.LocalSlotCap != nil {
		f.LocalSlotCap = *p.LocalSlotCap
	}
	if p.Owner != nil {
		f.Owner = owner
	}
	if p.DashboardArtifact != nil {
		f.DashboardArtifact = artifact
	}
	if p.FileAnswers != nil {
		// On is the default: the key is stored only for off.
		f.FileAnswers = nil
		if !*p.FileAnswers {
			off := false
			f.FileAnswers = &off
		}
	}
	if len(p.VendorOutMinutes) != 0 {
		// Keys merge into the stored map; 0 removes one, and an empty map is nil (S1533).
		stored := maps.Clone(f.VendorOutMinutes)
		if stored == nil {
			stored = map[string]int{}
		}
		for vendor, n := range p.VendorOutMinutes {
			if n == 0 {
				delete(stored, vendor)
				continue
			}
			stored[vendor] = n
		}
		if len(stored) == 0 {
			stored = nil
		}
		f.VendorOutMinutes = stored
	}
	if err := registry.Save(d.registryPath(), f); err != nil {
		return SettingsResult{}, &ipc.Error{Code: CodeRegistry, Message: err.Error()}
	}
	if len(p.VendorOutMinutes) != 0 {
		d.runs.deps.Vendors.SetOutMinutes(f.VendorOutMinutes)
	}
	if p.LocalSlotCap != nil {
		d.runs.deps.Vendors.SetLocalCap(f.LocalSlotCap)
	}
	d.runs.lastRegistry = f
	d.startQueuedLocked(f)
	return settingsResult(f), nil
}
