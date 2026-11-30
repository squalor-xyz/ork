// SPDX-License-Identifier: GPL-3.0-or-later

package cli

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"strconv"
	"strings"

	"github.com/squalor-xyz/ork/internal/daemon"
	"github.com/squalor-xyz/ork/internal/runrec"
)

const findingUsage = "finding takes RUN N (accept | TEXT)"

// findingCommand is ork finding RUN N (accept | TEXT): the shell's side of the
// TUI run pane's answer to an owner finding (S733; adj 752, ui.owner-finding-cli). It sends
// the run.answer call with the finding number, so the daemon records the answer
// and files it in adj when the finding has a key. accept answers with the
// finding's recommended option, as the pane does for an option; any other
// argument is the free-text answer. The daemon does the filing and the refusals.
func (a *App) findingCommand(ctx context.Context, o *output, args []string) int {
	fs := flag.NewFlagSet("finding", flag.ContinueOnError)
	fs.BoolVar(&o.json, "json", o.json, "print JSON")
	pos, err := parse(fs, args)
	if err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return o.usage("finding: %v", err)
		}
		return o.usage("%s: %v", findingUsage, err)
	}
	if len(pos) != 3 || strings.TrimSpace(pos[2]) == "" {
		return o.usage("%s", findingUsage)
	}
	n, err := strconv.Atoi(pos[1])
	if err != nil || n < 1 {
		return o.usage("%s: N must be a positive finding number", findingUsage)
	}
	run, text := pos[0], pos[2]
	getenv := a.Getenv
	if getenv == nil {
		getenv = os.Getenv
	}
	if text == "accept" {
		code := a.session(ctx, o, func(call func(method string, params, result any) error) int {
			var shown daemon.ShowReply
			if err := call(daemon.MethodRunShow, daemon.RunAction{Run: run}, &shown); err != nil {
				return o.failErr(err)
			}
			answer, reason := recommendedAnswer(shown.Findings, n)
			if reason != "" {
				return o.fail(ExitFailure, daemon.CodeRefused, fmt.Sprintf("finding %d of %s: %s", n, run, reason))
			}
			text = answer
			return ExitOK
		})
		if code != ExitOK {
			return code
		}
	}
	p := daemon.RunAction{Run: run, Finding: n, Text: text, By: getenv("ADJ_DECIDED_BY")}
	var reply daemon.RunReply
	if code := a.callRunAction(ctx, o, run, daemon.MethodRunAnswer, p, &reply); code != ExitOK {
		return code
	}
	if o.json {
		return o.printJSON(reply)
	}
	fmt.Fprintln(o.stdout, reply.Message)
	return ExitOK
}

// recommendedAnswer is the answer text of finding n's recommended option, the
// text the TUI records for an option: the label, then ": " and the summary
// unless the summary is blank. When there is no such answer it returns the
// reason instead.
func recommendedAnswer(findings []daemon.ShowFinding, n int) (answer, reason string) {
	for _, f := range findings {
		if f.N != n {
			continue
		}
		switch {
		case f.Kind != runrec.FindingOwner:
			return "", "not an owner finding"
		case f.Answer != "":
			return "", "already answered"
		case f.Ask == nil || f.Ask.Recommend < 1 || f.Ask.Recommend > len(f.Ask.Options):
			return "", "no recommended option; answer with TEXT"
		}
		option := f.Ask.Options[f.Ask.Recommend-1]
		if strings.TrimSpace(option.Summary) == "" {
			return option.Label, ""
		}
		return option.Label + ": " + option.Summary, ""
	}
	return "", "it does not exist"
}
