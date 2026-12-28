// SPDX-License-Identifier: GPL-3.0-or-later

package cli

import (
	"context"
	"flag"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"

	"github.com/squalor-xyz/ork/internal/daemon"
	"github.com/squalor-xyz/ork/internal/registry"
)

// settings is `ork settings show|set`, the registry's file-level settings
// global_cap and daemon_idle_minutes (S174, *proposed*), and owner and
// file_answers (S314, *proposed*).
func (a *App) settings(ctx context.Context, o *output, args []string) int {
	if len(args) == 0 {
		return o.usage("settings needs show, set, increase or decrease")
	}
	sub, rest := args[0], args[1:]
	fs := flag.NewFlagSet("settings "+sub, flag.ContinueOnError)
	fs.BoolVar(&o.json, "json", o.json, "print JSON")
	switch sub {
	case "show":
		pos, err := parse(fs, rest)
		if err != nil {
			return o.usage("settings show: %v", err)
		}
		if len(pos) > 1 {
			return o.usage("settings show takes at most one key, got %d arguments (keys: %s)", len(pos), strings.Join(settingKeys, ", "))
		}
		if len(pos) == 1 && !slices.Contains(settingKeys, pos[0]) {
			return o.usage("settings show: unknown setting %q (keys: %s)", pos[0], strings.Join(settingKeys, ", "))
		}
		return a.withDaemon(ctx, o, func(c *daemon.Client) int {
			res, err := c.Settings(ctx)
			if err != nil {
				return o.failErr(err)
			}
			if len(pos) == 1 {
				var value any
				switch pos[0] {
				case "global-cap":
					value = res.EffectiveGlobalCap
				case "daemon-idle-minutes":
					value = res.EffectiveDaemonIdleMinutes
				case "local-slot-cap":
					value = res.EffectiveLocalSlotCap
				case "owner":
					value = ownerOr(res.Owner)
				case "file-answers":
					value = onOff(res.FileAnswers)
				case "dashboard-artifact":
					value = slugOr(res.DashboardArtifact)
				case "vendor-out-minutes":
					value = outMinutesList(res.EffectiveVendorOutMinutes, " ")
				}
				if o.json {
					return o.printJSON(map[string]any{"key": pos[0], "value": value})
				}
				fmt.Fprintln(o.stdout, value)
				return ExitOK
			}
			if o.json {
				return o.printJSON(map[string]any{"settings": res})
			}
			fmt.Fprintf(o.stdout, "global_cap=%s (effective %d)\n", unsetOr(res.GlobalCap), res.EffectiveGlobalCap)
			fmt.Fprintf(o.stdout, "local_slot_cap=%s (effective %d)\n", unsetOr(res.LocalSlotCap), res.EffectiveLocalSlotCap)
			fmt.Fprintf(o.stdout, "daemon_idle_minutes=%s (effective %d)\n", unsetOr(res.DaemonIdleMinutes), res.EffectiveDaemonIdleMinutes)
			fmt.Fprintf(o.stdout, "owner=%s\n", ownerOr(res.Owner))
			fmt.Fprintf(o.stdout, "file_answers=%s\n", onOff(res.FileAnswers))
			fmt.Fprintf(o.stdout, "dashboard_artifact=%s\n", slugOr(res.DashboardArtifact))
			fmt.Fprintf(o.stdout, "vendor_out_minutes=%s (effective %s)\n", outMinutesOr(res.VendorOutMinutes, ","), outMinutesList(res.EffectiveVendorOutMinutes, " "))
			return ExitOK
		})
	case "increase", "decrease":
		globalCap := fs.Int("global-cap", 0, "the most runs that work at once, over all projects")
		idle := fs.Int("daemon-idle-minutes", 0, "minutes an idle daemon waits before it exits")
		pos, err := parse(fs, rest)
		if err != nil {
			return o.usage("settings %s: %v", sub, err)
		}
		given := map[string]bool{}
		fs.Visit(func(f *flag.Flag) { given[f.Name] = true })
		if len(pos) > 0 || given["global-cap"] == given["daemon-idle-minutes"] {
			return o.usage("settings %s takes exactly one of --global-cap N or --daemon-idle-minutes N", sub)
		}
		key, n := "global-cap", *globalCap
		if given["daemon-idle-minutes"] {
			key, n = "daemon-idle-minutes", *idle
		}
		if sub == "decrease" {
			n = -n
		}
		return a.withDaemon(ctx, o, func(c *daemon.Client) int {
			cur, err := c.Settings(ctx)
			if err != nil {
				return o.failErr(err)
			}
			base := cur.EffectiveGlobalCap
			if key == "daemon-idle-minutes" {
				base = cur.EffectiveDaemonIdleMinutes
			}
			next := base + n
			if next < 1 {
				return o.usage("settings %s: --%s would be %d (from %d); the result must be 1 or more", sub, key, next, base)
			}
			var p daemon.SetSettingsParams
			if key == "global-cap" {
				p.GlobalCap = &next
			} else {
				p.DaemonIdleMinutes = &next
			}
			if _, err := c.SetSettings(ctx, p); err != nil {
				return o.failErr(err)
			}
			if o.json {
				return o.printJSON(map[string]any{"key": key, "value": next})
			}
			fmt.Fprintln(o.stdout, next)
			return ExitOK
		})
	case "set":
		globalCap := fs.Int("global-cap", 0, "the most runs that work at once, over all projects; 0 clears it")
		idle := fs.Int("daemon-idle-minutes", 0, "minutes an idle daemon waits before it exits; 0 clears it")
		localSlotCap := fs.Int("local-slot-cap", 0, "the most local rounds at once, over all projects (default 2); 0 restores the default")
		owner := fs.String("owner", "", "the owner's name for adj, used when ADJ_DECIDED_BY is not set; empty clears it")
		fileAnswers := fs.String("file-answers", "", "on or off: file spec-question answers in adj (on is the default)")
		artifact := fs.String("dashboard-artifact", "", "the artifact slug of the published all-projects page; empty clears it")
		outMinutes := map[string]int{}
		fs.Func("vendor-out-minutes", "VENDOR=N: minutes an automatic out mark of the vendor lasts (default 60, codex 120); 0 restores the default; repeatable", func(s string) error {
			vendor, n, err := parseVendorOutMinutes(s)
			if err != nil {
				return err
			}
			outMinutes[vendor] = n
			return nil
		})
		pos, err := parse(fs, rest)
		if err != nil {
			return o.usage("settings set: %v", err)
		}
		if len(pos) > 0 {
			return o.usage("settings set takes no arguments, got %q", pos[0])
		}
		var p daemon.SetSettingsParams
		given := map[string]bool{}
		fs.Visit(func(f *flag.Flag) { given[f.Name] = true })
		if given["global-cap"] {
			if *globalCap < 0 {
				return o.usage("settings set: --global-cap must not be negative, got %d", *globalCap)
			}
			p.GlobalCap = globalCap
		}
		if given["daemon-idle-minutes"] {
			if *idle < 0 {
				return o.usage("settings set: --daemon-idle-minutes must not be negative, got %d", *idle)
			}
			p.DaemonIdleMinutes = idle
		}
		if given["local-slot-cap"] {
			if *localSlotCap < 0 {
				return o.usage("settings set: --local-slot-cap must not be negative, got %d", *localSlotCap)
			}
			p.LocalSlotCap = localSlotCap
		}
		if given["owner"] {
			p.Owner = owner
		}
		if given["file-answers"] {
			switch strings.ToLower(strings.TrimSpace(*fileAnswers)) {
			case "on":
				on := true
				p.FileAnswers = &on
			case "off":
				off := false
				p.FileAnswers = &off
			default:
				return o.usage("settings set: --file-answers must be on or off, got %q", *fileAnswers)
			}
		}
		if given["dashboard-artifact"] {
			if err := registry.ValidateArtifactSlug(*artifact); err != nil {
				return o.usage("settings set: --dashboard-artifact: %v", err)
			}
			p.DashboardArtifact = artifact
		}
		if given["vendor-out-minutes"] {
			p.VendorOutMinutes = outMinutes
		}
		if p.GlobalCap == nil && p.DaemonIdleMinutes == nil && p.LocalSlotCap == nil && p.Owner == nil && p.FileAnswers == nil && p.DashboardArtifact == nil && p.VendorOutMinutes == nil {
			return o.usage("settings set needs at least one flag (--global-cap, --daemon-idle-minutes, --local-slot-cap, --owner, --file-answers, --dashboard-artifact, --vendor-out-minutes)")
		}
		return a.withDaemon(ctx, o, func(c *daemon.Client) int {
			res, err := c.SetSettings(ctx, p)
			if err != nil {
				return o.failErr(err)
			}
			if o.json {
				return o.printJSON(map[string]any{"settings": res})
			}
			// Say what the registry holds now.
			var changed []string
			if p.GlobalCap != nil {
				changed = append(changed, "global_cap="+unsetOr(res.GlobalCap))
			}
			if p.DaemonIdleMinutes != nil {
				changed = append(changed, "daemon_idle_minutes="+unsetOr(res.DaemonIdleMinutes))
			}
			if p.LocalSlotCap != nil {
				changed = append(changed, "local_slot_cap="+unsetOr(res.LocalSlotCap))
			}
			if p.Owner != nil {
				changed = append(changed, "owner="+ownerOr(res.Owner))
			}
			if p.FileAnswers != nil {
				changed = append(changed, "file_answers="+onOff(res.FileAnswers))
			}
			if p.DashboardArtifact != nil {
				changed = append(changed, "dashboard_artifact="+slugOr(res.DashboardArtifact))
			}
			if p.VendorOutMinutes != nil {
				changed = append(changed, "vendor_out_minutes="+outMinutesOr(res.VendorOutMinutes, ","))
			}
			fmt.Fprintf(o.stdout, "updated settings: %s\n", strings.Join(changed, ", "))
			return ExitOK
		})
	}
	return o.usage("unknown settings command %q", sub)
}

// settingKeys are the keys of `ork settings show KEY`: the set flag names.
var settingKeys = []string{"global-cap", "daemon-idle-minutes", "local-slot-cap", "owner", "file-answers", "dashboard-artifact", "vendor-out-minutes"}

// parseVendorOutMinutes reads one VENDOR=N value of --vendor-out-minutes: N is
// a whole number of 0 or more (S1533; adj 1043). The daemon checks the vendor.
func parseVendorOutMinutes(s string) (string, int, error) {
	vendor, num, ok := strings.Cut(s, "=")
	vendor = strings.TrimSpace(vendor)
	if !ok || vendor == "" {
		return "", 0, fmt.Errorf("want VENDOR=N, got %q", s)
	}
	n, err := strconv.Atoi(strings.TrimSpace(num))
	if err != nil || n < 0 {
		return "", 0, fmt.Errorf("want VENDOR=N with N a whole number of 0 or more, got %q", s)
	}
	return vendor, n, nil
}

// outMinutesList prints VENDOR=N pairs by vendor name, joined by sep.
func outMinutesList(m map[string]int, sep string) string {
	pairs := make([]string, 0, len(m))
	for _, vendor := range slices.Sorted(maps.Keys(m)) {
		pairs = append(pairs, fmt.Sprintf("%s=%d", vendor, m[vendor]))
	}
	return strings.Join(pairs, sep)
}

// outMinutesOr prints the stored lengths, and "unset" for none.
func outMinutesOr(m map[string]int, sep string) string {
	if len(m) == 0 {
		return "unset"
	}
	return outMinutesList(m, sep)
}

// slugOr prints a stored artifact slug, and "unset" for none.
func slugOr(slug string) string {
	if slug == "" {
		return "unset"
	}
	return slug
}

// ownerOr prints the stored owner, and "unset" for none.
func ownerOr(owner string) string {
	if owner == "" {
		return "unset"
	}
	return owner
}

func onOff(on bool) string {
	if on {
		return "on"
	}
	return "off"
}

// unsetOr prints a stored number, and "unset" for 0.
func unsetOr(n int) string {
	if n == 0 {
		return "unset"
	}
	return fmt.Sprint(n)
}
