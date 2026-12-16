// SPDX-License-Identifier: GPL-3.0-or-later

package cli

import (
	"context"
	"flag"
	"fmt"
	"strings"

	"github.com/squalor-xyz/ork/internal/daemon"
)

// refileCommand is `ork refile PROJECT` (S1821, adj 1158): re-file the
// local-only slices and open asks of a main that clashes with origin, under
// fresh IDs on top of origin. It runs whether the wake_refile switch is on or
// off. A refile that refuses changes nothing: its causes go to stderr and the
// exit is ExitFailure.
func (a *App) refileCommand(ctx context.Context, o *output, args []string) int {
	fs := flag.NewFlagSet("refile", flag.ContinueOnError)
	fs.BoolVar(&o.json, "json", o.json, "print JSON")
	pos, err := parse(fs, args)
	if err != nil {
		return o.usage("refile: %v", err)
	}
	if len(pos) != 1 {
		return o.usage("refile: takes PROJECT")
	}
	var out daemon.RefileResult
	if code := a.call(ctx, o, daemon.MethodProjectRefile, daemon.RefileParams{Project: pos[0]}, &out); code != ExitOK {
		return code
	}
	if o.json {
		if len(out.Refused) > 0 {
			o.printJSON(out)
			return ExitFailure
		}
		return o.printJSON(out)
	}
	if len(out.Refused) > 0 {
		fmt.Fprintln(o.stderr, "refile refused; nothing changed:")
		for _, cause := range out.Refused {
			fmt.Fprintln(o.stderr, "  "+plainLine(cause))
		}
		return ExitFailure
	}
	if !out.Clash {
		fmt.Fprintln(o.stdout, "no clash with origin: nothing to re-file")
		return ExitOK
	}
	fmt.Fprintf(o.stdout, "old main is on branch %s\n", plainLine(out.Backup))
	for _, it := range out.Refiled {
		fmt.Fprintf(o.stdout, "%s -> %s%s\n", plainLine(it.Old), plainLine(it.New), refileExisting(it.Existing))
	}
	for _, it := range out.Asks {
		fmt.Fprintf(o.stdout, "%s -> %s%s\n", plainLine(it.Old), plainLine(it.New), refileExisting(it.Existing))
	}
	if len(out.Unlinked) > 0 {
		fmt.Fprintf(o.stdout, "could not rewrite these references: %s\n", plainLine(strings.Join(out.Unlinked, ", ")))
	}
	if out.Hash != "" {
		fmt.Fprintf(o.stdout, "committed %s %s (%d files)\n", plainLine(out.Hash), plainLine(out.Subject), out.Files)
	}
	return ExitOK
}

// refileExisting says an item origin already held by its filing key.
func refileExisting(existing bool) string {
	if existing {
		return " (origin already had it)"
	}
	return ""
}
