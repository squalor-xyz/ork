// SPDX-License-Identifier: GPL-3.0-or-later

package cli

import (
	"context"
	"flag"
	"fmt"
	"strings"

	"github.com/squalor-xyz/ork/internal/adjcli"
	"github.com/squalor-xyz/ork/internal/codemap"
	"github.com/squalor-xyz/ork/internal/engine"
	"github.com/squalor-xyz/ork/internal/ipc"
	"github.com/squalor-xyz/ork/internal/runrec"
	"github.com/squalor-xyz/ork/internal/slicercli"
)

// api is `ork api outline`, `ork api sym` (S811) and `ork api spec` (S805,
// adj 822). All three are read-only and none dials the daemon. Outline and
// sym print at most 150 lines. Spec prints the whole slice.
func (a *App) api(ctx context.Context, o *output, args []string) int {
	if len(args) == 0 || strings.HasPrefix(args[0], "-") {
		return apiUsage(o, "api needs a subcommand")
	}
	sub, rest := args[0], args[1:]
	switch sub {
	case "outline", "sym", "spec":
	default:
		return apiUsage(o, fmt.Sprintf("unknown api subcommand %q", sub))
	}
	flags := flag.NewFlagSet("api "+sub, flag.ContinueOnError)
	flags.BoolVar(&o.json, "json", o.json, "print JSON")
	var match string
	if sub == "outline" {
		flags.StringVar(&match, "match", "", "keep items whose name contains TEXT")
	}
	pos, err := parse(flags, rest)
	if err != nil {
		return o.usage("api "+sub+": %v", err)
	}
	if sub == "outline" && len(pos) != 1 {
		return apiUsage(o, "api outline takes one PATH")
	}
	if sub == "sym" && len(pos) < 1 {
		return apiUsage(o, "api sym needs a NAME")
	}
	if sub == "spec" && len(pos) != 1 {
		return apiUsage(o, "api spec takes one ID")
	}
	root, err := a.getwd()
	if err != nil {
		return o.fail(ExitFailure, ipc.CodeInternal, err.Error())
	}
	if sub == "spec" {
		return a.apiSpec(ctx, o, root, pos[0])
	}
	var doc any
	var text string
	var code int
	if sub == "outline" {
		doc, text, code = codemap.OutlineValue(root, pos[0], match)
	} else {
		doc, text, code = codemap.SymValue(root, pos[0], pos[1:])
	}
	if o.json && code == ExitOK && doc != nil {
		if c := o.printJSON(doc); c != ExitOK {
			return c
		}
		return ExitOK
	}
	fmt.Fprint(o.stdout, text)
	return code
}

// apiSpec is `ork api spec ID`. It reads the slice and the status of every
// adj key it cites, and it does not dial the daemon (S805, adj 822).
func (a *App) apiSpec(ctx context.Context, o *output, root, id string) int {
	raw, err := (slicercli.Client{Bin: a.Tools.Slicer}).ShowRaw(ctx, root, id)
	if err != nil {
		return o.failErr(err)
	}
	check := func(key string) (string, *adjcli.Record, error) {
		return (adjcli.Client{Bin: a.Tools.Adj}).CheckRecord(ctx, runrec.Writer{}, root, key)
	}
	show := func(n int) (*adjcli.Record, error) {
		return (adjcli.Client{Bin: a.Tools.Adj}).Show(ctx, root, n)
	}
	if o.json {
		view, err := engine.SpecViewOf(raw, check, show)
		if err != nil {
			return o.fail(ExitFailure, ipc.CodeInternal, err.Error())
		}
		return o.printJSON(view)
	}
	text, err := engine.SpecText(raw, check, show)
	if err != nil {
		return o.fail(ExitFailure, ipc.CodeInternal, err.Error())
	}
	fmt.Fprint(o.stdout, text)
	return ExitOK
}

// apiUsage reports an argument error. With --json it is the same error object
// as every other command. Otherwise it is an ork: line, then the group usage.
func apiUsage(o *output, msg string) int {
	if o.json {
		return o.usage("%s", msg)
	}
	text, ok := commandUsage([]string{"api"})
	if !ok {
		return o.usage("unknown command %q", "api")
	}
	fmt.Fprintf(o.stderr, "ork: %s\n%s", msg, text)
	return ExitUsage
}
