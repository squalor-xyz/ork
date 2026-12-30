// SPDX-License-Identifier: GPL-3.0-or-later

package cli

import (
	"bufio"
	"context"
	"flag"
	"fmt"
	"io"
	"os"
	"slices"
	"strings"

	"github.com/squalor-xyz/ork/internal/daemon"
	"github.com/squalor-xyz/ork/internal/engine"
	"github.com/squalor-xyz/ork/internal/runrec"
)

// feedbackVerbs are the words that name a feedback subcommand, in place of PROJECT.
var feedbackVerbs = []string{"consolidate", "inbox", "accept", "merge", "drop"}

// feedbackCommand stages one tool feedback entry from outside a run (S723,
// *proposed*; adj 768, 771; S2098). The daemon applies the key, the target
// routing and the dedupe that a role's entry gets; the entry waits in the
// feedback inbox until the owner accepts it. --by names the source and has no
// default. The words consolidate, inbox, accept, merge and drop, before any
// other argument but --json, run those subcommands instead.
func (a *App) feedbackCommand(ctx context.Context, o *output, args []string) int {
	if verb, rest, ok := feedbackVerb(args); ok {
		switch verb {
		case "consolidate":
			return a.feedbackConsolidate(ctx, o, rest)
		case "inbox":
			return a.feedbackInbox(ctx, o, rest)
		case "accept":
			return a.feedbackAccept(ctx, o, rest)
		case "merge":
			return a.feedbackMerge(ctx, o, rest)
		case "drop":
			return a.feedbackDrop(ctx, o, rest)
		}
	}
	fs := flag.NewFlagSet("feedback", flag.ContinueOnError)
	p := daemon.FeedbackFileParams{}
	fs.BoolVar(&o.json, "json", o.json, "print JSON")
	fs.StringVar(&p.Tool, "tool", "", "the tool the feedback is about")
	fs.StringVar(&p.Kind, "kind", "", "friction, feature or deterministic-check")
	fs.StringVar(&p.Proposal, "proposal", "", "what to change, one line")
	fs.StringVar(&p.Evidence, "evidence", "", "what was seen")
	fs.StringVar(&p.By, "by", "", "who reports it")
	fs.StringVar(&p.Item, "item", "", "the item it came up on")
	fs.StringVar(&p.Run, "run", "", "an ork run id, kept with the entry")
	pos, err := parse(fs, args)
	if err != nil {
		return o.usage("feedback: %v", err)
	}
	if len(pos) != 1 {
		return o.usage("feedback: takes PROJECT")
	}
	p.Project = pos[0]
	if strings.TrimSpace(p.By) == "" {
		return o.usage("feedback: --by NAME is required")
	}
	if err := engine.ValidateToolFeedback(runrec.ToolFeedback{Role: p.By, Tool: p.Tool, Kind: p.Kind, Proposal: p.Proposal, Evidence: p.Evidence}); err != nil {
		return o.usage("feedback: %v", err)
	}
	var out daemon.FeedbackFileResult
	if code := a.call(ctx, o, daemon.MethodFeedbackFile, p, &out); code != 0 {
		return code
	}
	if o.json {
		return o.printJSON(out)
	}
	switch {
	case out.Dropped:
		fmt.Fprintf(o.stdout, "%s is already dropped\n", out.Key)
	case out.Asked != 0:
		fmt.Fprintf(o.stdout, "already asked as adj #%d in %s\n", out.Asked, out.Project)
	case out.Filed != "":
		fmt.Fprintf(o.stdout, "%s in %s is already filed\n", out.Filed, out.Project)
	default:
		fmt.Fprintf(o.stdout, "staged %s for %s\n", out.Key, out.Project)
	}
	return ExitOK
}

// feedbackVerb says whether a feedback command names a subcommand: its first
// argument other than --json is one of feedbackVerbs. It returns the verb and the
// arguments without it (S1823; S2098).
func feedbackVerb(args []string) (string, []string, bool) {
	for i, arg := range args {
		if arg == "--json" {
			continue
		}
		if !slices.Contains(feedbackVerbs, arg) {
			return "", nil, false
		}
		return arg, slices.Concat(args[:i], args[i+1:]), true
	}
	return "", nil, false
}

// feedbackInbox lists the staged entries of the feedback inbox (S2098, *proposed*).
// It changes nothing.
func (a *App) feedbackInbox(ctx context.Context, o *output, args []string) int {
	fs := flag.NewFlagSet("feedback inbox", flag.ContinueOnError)
	fs.BoolVar(&o.json, "json", o.json, "print JSON")
	pos, err := parse(fs, args)
	if err != nil {
		return o.usage("feedback inbox: %v", err)
	}
	if len(pos) != 0 {
		return o.usage("feedback inbox: takes no arguments")
	}
	var out daemon.FeedbackInboxResult
	if code := a.call(ctx, o, daemon.MethodFeedbackInbox, nil, &out); code != 0 {
		return code
	}
	if o.json {
		return o.printJSON(out)
	}
	if len(out.Entries) == 0 {
		fmt.Fprintln(o.stdout, "no staged feedback")
		return ExitOK
	}
	for _, e := range out.Entries {
		writeInboxEntry(o.stdout, e)
	}
	return ExitOK
}

// writeInboxEntry prints one staged entry to w: its key, project, kind, tool,
// report count, run count and proposal, then its publish error when it has one
// (S2098).
func writeInboxEntry(w io.Writer, e daemon.FeedbackInboxEntry) {
	fmt.Fprintf(w, "%s  %s  %s  %s  reports %d  runs %d  %s\n", e.Key, e.Project, e.Kind, e.Tool, e.Sources, e.Runs, e.Proposal)
	if e.Error != "" {
		fmt.Fprintf(w, "  not published: %s\n", e.Error)
	}
}

// feedbackAccept publishes the staged entry KEY to its project, with one commit
// and one push, after the owner answers yes to the question on stderr (S2098,
// *proposed*). It needs a terminal to ask in; the daemon does not check one.
func (a *App) feedbackAccept(ctx context.Context, o *output, args []string) int {
	fs := flag.NewFlagSet("feedback accept", flag.ContinueOnError)
	fs.BoolVar(&o.json, "json", o.json, "print JSON")
	pos, err := parse(fs, args)
	if err != nil {
		return o.usage("feedback accept: %v", err)
	}
	if len(pos) != 1 {
		return o.usage("feedback accept: takes KEY")
	}
	key := pos[0]
	if !a.terminal() {
		return o.fail(ExitFailure, daemon.CodeRefused, "feedback accept needs a terminal to ask before it publishes; run it in one")
	}
	var list daemon.FeedbackInboxResult
	if code := a.call(ctx, o, daemon.MethodFeedbackInbox, nil, &list); code != 0 {
		return code
	}
	i := slices.IndexFunc(list.Entries, func(e daemon.FeedbackInboxEntry) bool { return e.Key == key })
	if i < 0 {
		return o.fail(ExitFailure, daemon.CodeNotFound, "no staged feedback entry "+key+"; ork feedback inbox lists them")
	}
	// The entry and the question go to stderr, so a JSON reply on stdout stays clean
	// and the owner sees what is about to be published.
	prompts := o.stderr
	writeInboxEntry(prompts, list.Entries[i])
	fmt.Fprintf(prompts, "publish to %s? [y/N] ", list.Entries[i].Project)
	input := a.Input
	if input == nil {
		input = os.Stdin
	}
	line, err := readLine(bufio.NewReader(input), prompts)
	if err != nil && err != io.EOF {
		return o.failErr(err)
	}
	if yesNo(strings.TrimSpace(line)) != "yes" {
		if o.json {
			return o.printJSON(struct {
				Cancelled bool `json:"cancelled"`
			}{true})
		}
		fmt.Fprintln(o.stdout, "cancelled")
		return ExitOK
	}
	var out daemon.FeedbackAcceptResult
	if code := a.call(ctx, o, daemon.MethodFeedbackAccept, daemon.FeedbackKeyParams{Key: key}, &out); code != 0 {
		return code
	}
	if o.json {
		return o.printJSON(out)
	}
	switch out.Outcome {
	case engine.PublishNoted:
		fmt.Fprintf(o.stdout, "noted on %s in %s\n", out.ID, out.Project)
	case engine.PublishHeld:
		// The spec gives no line for a key whose item is already there: it reads as filed.
		fmt.Fprintf(o.stdout, "%s in %s is already filed\n", out.ID, out.Project)
	default:
		fmt.Fprintf(o.stdout, "filed %s in %s\n", out.ID, out.Project)
	}
	if len(out.Near) > 0 {
		fmt.Fprintf(o.stdout, "possible duplicate of %s\n", strings.Join(out.Near, ", "))
	}
	if len(out.Covered) > 0 {
		fmt.Fprintf(o.stdout, "possibly covered by done %s\n", strings.Join(out.Covered, ", "))
	}
	if out.Warning != "" {
		fmt.Fprintf(o.stderr, "ork: %s\n", out.Warning)
	}
	return ExitOK
}

// feedbackMerge moves the staged entry KEY into the staged entry INTO: the sources
// of both are kept under INTO (S2098, *proposed*).
func (a *App) feedbackMerge(ctx context.Context, o *output, args []string) int {
	fs := flag.NewFlagSet("feedback merge", flag.ContinueOnError)
	fs.BoolVar(&o.json, "json", o.json, "print JSON")
	pos, err := parse(fs, args)
	if err != nil {
		return o.usage("feedback merge: %v", err)
	}
	if len(pos) != 2 {
		return o.usage("feedback merge: takes KEY INTO")
	}
	var out daemon.FeedbackMergeResult
	if code := a.call(ctx, o, daemon.MethodFeedbackMerge, daemon.FeedbackMergeParams{From: pos[0], Into: pos[1]}, &out); code != 0 {
		return code
	}
	if o.json {
		return o.printJSON(out)
	}
	fmt.Fprintf(o.stdout, "merged %s into %s\n", pos[0], out.Into)
	return ExitOK
}

// feedbackDrop marks the staged entry KEY as dropped: it is not published (S2098,
// *proposed*).
func (a *App) feedbackDrop(ctx context.Context, o *output, args []string) int {
	fs := flag.NewFlagSet("feedback drop", flag.ContinueOnError)
	fs.BoolVar(&o.json, "json", o.json, "print JSON")
	pos, err := parse(fs, args)
	if err != nil {
		return o.usage("feedback drop: %v", err)
	}
	if len(pos) != 1 {
		return o.usage("feedback drop: takes KEY")
	}
	var out daemon.FeedbackDropResult
	if code := a.call(ctx, o, daemon.MethodFeedbackDrop, daemon.FeedbackKeyParams{Key: pos[0]}, &out); code != 0 {
		return code
	}
	if o.json {
		return o.printJSON(out)
	}
	fmt.Fprintf(o.stdout, "dropped %s\n", out.Key)
	return ExitOK
}

// feedbackConsolidate lists the groups of likely duplicate open tool feedback
// slices of PROJECT (S1823, *proposed*; adj 1226). With --apply KEEPER it
// confirms that group: its duplicates are retired into KEEPER. Without --apply
// it changes nothing.
func (a *App) feedbackConsolidate(ctx context.Context, o *output, args []string) int {
	fs := flag.NewFlagSet("feedback consolidate", flag.ContinueOnError)
	p := daemon.FeedbackConsolidateParams{}
	fs.BoolVar(&o.json, "json", o.json, "print JSON")
	fs.StringVar(&p.Apply, "apply", "", "confirm the group of KEEPER: retire its duplicates into it")
	pos, err := parse(fs, args)
	if err != nil {
		return o.usage("feedback consolidate: %v", err)
	}
	if len(pos) != 1 {
		return o.usage("feedback consolidate: takes PROJECT")
	}
	p.Project = pos[0]
	var out daemon.FeedbackConsolidateResult
	if code := a.call(ctx, o, daemon.MethodFeedbackConsolidate, p, &out); code != 0 {
		return code
	}
	if o.json {
		return o.printJSON(out)
	}
	if out.Applied {
		for _, g := range out.Groups {
			fmt.Fprintf(o.stdout, "retired %s into %s in %s\n", sliceIDs(g.Duplicates), g.Keeper.ID, p.Project)
		}
		return ExitOK
	}
	if len(out.Groups) == 0 {
		fmt.Fprintf(o.stdout, "no likely duplicates in %s\n", p.Project)
		return ExitOK
	}
	for _, g := range out.Groups {
		fmt.Fprintf(o.stdout, "keep %s: %s\n", g.Keeper.ID, g.Keeper.Title)
		for _, dup := range g.Duplicates {
			fmt.Fprintf(o.stdout, "  retire %s: %s\n", dup.ID, dup.Title)
		}
		fmt.Fprintf(o.stdout, "confirm with: ork feedback consolidate %s --apply %s\n", p.Project, g.Keeper.ID)
	}
	return ExitOK
}

// sliceIDs joins the IDs of the slices with ", ".
func sliceIDs(items []daemon.FeedbackSlice) string {
	ids := make([]string, len(items))
	for i, item := range items {
		ids[i] = item.ID
	}
	return strings.Join(ids, ", ")
}
