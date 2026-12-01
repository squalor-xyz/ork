// SPDX-License-Identifier: GPL-3.0-or-later

package cli

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"strings"

	"github.com/squalor-xyz/ork/internal/codemap"
	"github.com/squalor-xyz/ork/internal/ipc"
	"github.com/squalor-xyz/ork/internal/slicercli"
)

// api is `ork api outline`, `ork api sym` and `ork api files` (S811 and S804,
// *proposed*). Each is read-only, prints at most 150 lines, and none dials
// the daemon.
func (a *App) api(ctx context.Context, o *output, args []string) int {
	if len(args) == 0 || strings.HasPrefix(args[0], "-") {
		return apiUsage(o, "api needs a subcommand")
	}
	sub, rest := args[0], args[1:]
	switch sub {
	case "outline", "sym", "files":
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
	if sub == "files" && len(pos) != 1 {
		if len(pos) == 0 {
			return apiUsage(o, "api files needs an ID")
		}
		return apiUsage(o, "api files takes one ID")
	}
	root, err := a.getwd()
	if err != nil {
		return o.fail(ExitFailure, ipc.CodeInternal, err.Error())
	}
	var doc any
	var text string
	var code int
	switch sub {
	case "outline":
		doc, text, code = codemap.OutlineValue(root, pos[0], match)
	case "sym":
		doc, text, code = codemap.SymValue(root, pos[0], pos[1:])
	default:
		raw, err := (slicercli.Client{Bin: a.Tools.Slicer}).ShowRaw(ctx, root, pos[0])
		if err != nil {
			return o.fail(ExitFailure, ipc.CodeInternal, err.Error())
		}
		doc, text, code = codemap.ResolveFiles(root, pos[0], filesBody(raw))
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

// filesBody is the Files section of `slicer show --json --lean`, matched
// without regard to the heading's case, as sliceChecklistSections reads a
// section.
func filesBody(raw []byte) string {
	var detail struct {
		Slice struct {
			Sections []struct{ Heading, Body string }
		}
	}
	if json.Unmarshal(raw, &detail) != nil {
		return ""
	}
	body := ""
	for _, s := range detail.Slice.Sections {
		if strings.EqualFold(s.Heading, "Files") {
			body = s.Body
		}
	}
	return body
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
