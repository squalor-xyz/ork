// SPDX-License-Identifier: GPL-3.0-or-later

package cli

import (
	"context"
	"flag"
	"fmt"
	"strings"
	"time"

	"github.com/squalor-xyz/ork/internal/daemon"
)

// auto is `ork auto on|off PROJECT`, `ork auto status [--json]` and `ork auto
// pass [PROJECT] [--json]` (S1594, S1646, *proposed*; adj 1069, adj 1070, adj
// 1111): the autopilot allowlist, what the daemon's last pass did for each
// project, and a pass run now.
func (a *App) auto(ctx context.Context, o *output, args []string) int {
	flags := flag.NewFlagSet("auto", flag.ContinueOnError)
	flags.BoolVar(&o.json, "json", o.json, "print JSON")
	pos, err := parse(flags, args)
	if err != nil {
		// "status" and "pass" have a usage block of their own; on and off share the first.
		words := "auto"
		if len(args) > 0 && (args[0] == "status" || args[0] == "pass") {
			words = "auto " + args[0]
		}
		return o.usage("%s: %v", words, err)
	}
	if len(pos) == 0 {
		return o.usage("auto needs on, off or status")
	}
	switch sub, rest := pos[0], pos[1:]; sub {
	case "on", "off":
		if len(rest) != 1 {
			return o.usage("auto %s takes one PROJECT", sub)
		}
		var res daemon.AutoProject
		if code := a.call(ctx, o, daemon.MethodAutoSet, daemon.AutoSetParams{Project: rest[0], On: sub == "on"}, &res); code != ExitOK {
			return code
		}
		if o.json {
			return o.printJSON(res)
		}
		fmt.Fprintf(o.stdout, "auto %s: %s\n", sub, plainLine(res.Name))
		return ExitOK
	case "status":
		if len(rest) > 0 {
			return o.usage("auto status takes no arguments, got %q", rest[0])
		}
		var res daemon.AutoStatusResult
		if code := a.call(ctx, o, daemon.MethodAutoStatus, nil, &res); code != ExitOK {
			return code
		}
		if o.json {
			return o.printJSON(res)
		}
		printAutoStatus(o, res)
		return ExitOK
	case "pass":
		// ork auto pass [PROJECT] (S1646, *proposed*; adj 1111): one pass now, for
		// the projects on the autopilot or for PROJECT even when its switch is off.
		if len(rest) > 1 {
			return o.usage("auto pass takes at most one PROJECT")
		}
		var params daemon.AutoPassParams
		if len(rest) == 1 {
			params.Project = rest[0]
		}
		// The daemon replies after the pass, which can take long: say which pass runs (S1680).
		if !o.json {
			if params.Project == "" {
				fmt.Fprintln(o.stderr, "running one pass for the projects on the autopilot...")
			} else {
				fmt.Fprintf(o.stderr, "running one pass for %s...\n", plainLine(params.Project))
			}
		}
		var res daemon.AutoStatusResult
		if code := a.call(ctx, o, daemon.MethodAutoPass, params, &res); code != ExitOK {
			// A cancelled command leaves the pass running in the daemon: say nothing more.
			if !o.json && ctx.Err() == nil {
				fmt.Fprintln(o.stderr, "no pass ran")
			}
			return code
		}
		if o.json {
			return o.printJSON(res)
		}
		printAutoStatus(o, res)
		return ExitOK
	default:
		return o.usage("unknown auto command %q", sub)
	}
}

// autoRefillText is what the last pass's refill step did (S1617, *proposed*):
// "started S1, S2; skipped S3 (adj 12)", or empty when it did neither; the
// runs the recovery step retried follow as "retried ork-1" (S1618, *proposed*),
// and the slices the spec-ahead step drafted as "drafted S7" (S1619, *proposed*).
func autoRefillText(p daemon.AutoProject) string {
	var parts []string
	if len(p.Started) > 0 {
		ids := make([]string, len(p.Started))
		for i, id := range p.Started {
			ids[i] = plainLine(id)
		}
		parts = append(parts, "started "+strings.Join(ids, ", "))
	}
	if len(p.Skipped) > 0 {
		skips := make([]string, len(p.Skipped))
		for i, s := range p.Skipped {
			skips[i] = plainLine(s.Item) + " (" + plainLine(s.Reason) + ")"
		}
		parts = append(parts, "skipped "+strings.Join(skips, ", "))
	}
	if len(p.Retried) > 0 {
		ids := make([]string, len(p.Retried))
		for i, id := range p.Retried {
			ids[i] = plainLine(id)
		}
		parts = append(parts, "retried "+strings.Join(ids, ", "))
	}
	if len(p.Drafted) > 0 {
		ids := make([]string, len(p.Drafted))
		for i, id := range p.Drafted {
			ids[i] = plainLine(id)
		}
		parts = append(parts, "drafted "+strings.Join(ids, ", "))
	}
	return strings.Join(parts, "; ")
}

// autoFreeText says what the last pass's refill left free in a project and why
// its slices did not start (S1984; adj 1250): the free cloud and local
// slots, then up to 5 "ID (reason)" entries and "N more", or "nothing left to start".
func autoFreeText(f *daemon.AutoFree) string {
	head := fmt.Sprintf("free cloud %d, local %d:", f.Cloud, f.Local)
	if len(f.Slices) == 0 {
		return head + " nothing left to start"
	}
	const shown = 5
	var entries []string
	for i, s := range f.Slices {
		if i == shown {
			break
		}
		entries = append(entries, plainLine(s.Item)+" ("+plainLine(s.Reason)+")")
	}
	if rest := len(f.Slices) - shown; rest > 0 {
		entries = append(entries, fmt.Sprintf("%d more", rest))
	}
	return head + " " + strings.Join(entries, ", ")
}

// autoClock is an RFC 3339 time of an autopilot pass as 15:04 UTC. Text that does
// not parse is printed as it is, on one line.
func autoClock(text string) string {
	if t, err := time.Parse(time.RFC3339, text); err == nil {
		return t.UTC().Format("15:04 UTC")
	}
	return plainLine(text)
}

// printAutoStatus prints one line per project, the pass interval, and the last
// pass's failure to save the handoff. Text from the daemon stays on one line.
func printAutoStatus(o *output, res daemon.AutoStatusResult) {
	if len(res.Projects) == 0 {
		fmt.Fprintln(o.stdout, daemon.NoProjectsGuide)
		return
	}
	for _, p := range res.Projects {
		state := "off"
		if p.On {
			state = "on"
		}
		line := plainLine(p.Name) + " " + state
		if p.PassStarted != "" {
			line += " pass in progress since " + autoClock(p.PassStarted)
		}
		if p.LastPass == "" {
			if p.PassStarted == "" {
				line += " no pass yet"
			}
		} else {
			sep := " "
			if p.PassStarted != "" {
				sep = "; "
			}
			line += sep + "last pass " + autoClock(p.LastPass)
			if p.Tracking != "" || p.Push != "" {
				line += " (tracking " + plainLine(p.Tracking) + ", push " + plainLine(p.Push) + ")"
			}
			if refill := autoRefillText(p); refill != "" {
				line += " " + refill
			}
			if p.Error != "" {
				line += " error: " + plainLine(p.Error)
			}
		}
		fmt.Fprintln(o.stdout, line)
		if p.Free != nil {
			fmt.Fprintln(o.stdout, "  "+autoFreeText(p.Free))
		}
	}
	fmt.Fprintf(o.stdout, "pass every %d minutes\n", res.EveryMinutes)
	if res.Publish != nil {
		if res.Publish.BuiltAt != "" {
			built := plainLine(res.Publish.BuiltAt)
			if t, err := time.Parse(time.RFC3339, res.Publish.BuiltAt); err == nil {
				built = t.UTC().Format("15:04 UTC")
			}
			fmt.Fprintf(o.stdout, "pages built %s (%d pages)\n", built, res.Publish.Pages)
		}
		if res.Publish.Error != "" {
			fmt.Fprintln(o.stdout, "pages build error: "+plainLine(res.Publish.Error))
		}
	}
	if res.Error != "" {
		fmt.Fprintln(o.stdout, "handoff error: "+plainLine(res.Error))
	}
}
