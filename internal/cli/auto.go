// SPDX-License-Identifier: GPL-3.0-or-later

package cli

import (
	"context"
	"flag"
	"fmt"
	"time"

	"github.com/squalor-xyz/ork/internal/daemon"
)

// auto is `ork auto on|off PROJECT` and `ork auto status [--json]` (S1594,
// *proposed*; adj 1069, adj 1070): the autopilot allowlist and what the
// daemon's last pass did for each project.
func (a *App) auto(ctx context.Context, o *output, args []string) int {
	flags := flag.NewFlagSet("auto", flag.ContinueOnError)
	flags.BoolVar(&o.json, "json", o.json, "print JSON")
	pos, err := parse(flags, args)
	if err != nil {
		// "status" has a usage block of its own; on and off share the first.
		words := "auto"
		if len(args) > 0 && args[0] == "status" {
			words = "auto status"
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
	default:
		return o.usage("unknown auto command %q", sub)
	}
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
		if p.LastPass == "" {
			line += " no pass yet"
		} else {
			at := plainLine(p.LastPass)
			if t, err := time.Parse(time.RFC3339, p.LastPass); err == nil {
				at = t.UTC().Format("15:04 UTC")
			}
			line += " last pass " + at
			if p.Tracking != "" || p.Push != "" {
				line += " (tracking " + plainLine(p.Tracking) + ", push " + plainLine(p.Push) + ")"
			}
			if p.Error != "" {
				line += " error: " + plainLine(p.Error)
			}
		}
		fmt.Fprintln(o.stdout, line)
	}
	fmt.Fprintf(o.stdout, "pass every %d minutes\n", res.EveryMinutes)
	if res.Error != "" {
		fmt.Fprintln(o.stdout, "handoff error: "+plainLine(res.Error))
	}
}
