// SPDX-License-Identifier: GPL-3.0-or-later

package cli

import (
	"bufio"
	"context"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/squalor-xyz/ork/internal/daemon"
	"github.com/squalor-xyz/ork/internal/ipc"
)

// spec is the ork spec command group (S179, cli.spec-draft, adj 393). It has one
// command, draft.
func (a *App) spec(ctx context.Context, o *output, args []string) int {
	if len(args) == 0 {
		return o.usage("spec: takes draft")
	}
	switch args[0] {
	case "draft":
		return a.specDraft(ctx, o, args[1:])
	default:
		return o.usage("spec: unknown command %q", args[0])
	}
}

// terminal reports whether an owner is at a terminal to answer: the Terminal
// hook when it is set; input given to the App is the owner's by definition; else
// the standard input, which must be a terminal device (not /dev/null, a file or
// a pipe).
func (a *App) terminal() bool {
	if a.Terminal != nil {
		return a.Terminal()
	}
	if a.Input != nil {
		return true
	}
	info, err := os.Stdin.Stat()
	if err != nil || info.Mode()&os.ModeCharDevice == 0 {
		return false
	}
	if null, err := os.Stat(os.DevNull); err == nil && os.SameFile(info, null) {
		return false
	}
	return true
}

// specDraft is ork spec draft PROJECT ID [--json]. It drafts the item's spec
// sections with spec.draft, which writes nothing, and then prints each section's
// current text and its new text. For each section it can apply it asks y or n,
// and only a y calls spec.draft-apply, for that section alone (the same call
// the TUI makes). It needs a terminal to ask on; with --json it prints the draft
// and asks and applies nothing. With --apply (S729) the caller's flag is the
// approval: it needs no terminal and writes every section that can be applied
// in one spec.draft-apply call (applyDraft). With --apply --check (S808) it
// takes one or more ids, applies each, runs spec.check and prints one result
// line. A draft with owner questions is not written.
func (a *App) specDraft(ctx context.Context, o *output, args []string) int {
	fs := flag.NewFlagSet("spec draft", flag.ContinueOnError)
	fs.BoolVar(&o.json, "json", o.json, "print the draft as JSON; apply nothing")
	apply := fs.Bool("apply", false, "apply every section that can be applied, without asking")
	check := fs.Bool("check", false, "with --apply, draft, apply and spec-check each id")
	var answers []string
	fs.Func("answer", "answer a question of the last draft: KEY=LABEL, KEY=N or KEY=text (#N for a question with no key); repeat for each question", func(s string) error {
		if key, _, ok := strings.Cut(s, "="); !ok {
			return fmt.Errorf("answer %s needs KEY=value", key)
		}
		answers = append(answers, s)
		return nil
	})
	pos, err := parse(fs, args)
	if err != nil {
		return o.usage("spec draft: %v", err)
	}
	if *check && !*apply {
		return o.usage("spec draft: --check requires --apply")
	}
	if *check && o.json {
		return o.usage("spec draft: --check cannot be used with --json")
	}
	if len(answers) > 0 && len(pos) > 2 {
		return o.usage("spec draft: --answer takes one id")
	}
	if !*check && len(pos) != 2 {
		return o.usage("spec draft takes PROJECT ID")
	}
	if *check && len(pos) < 2 {
		return o.usage("spec draft --check takes PROJECT ID...")
	}
	if *apply && o.json {
		return o.usage("spec draft: --apply cannot be used with --json")
	}
	project, item := pos[0], pos[1]
	if !*check && !*apply && !o.json && !a.terminal() {
		return o.fail(ExitFailure, daemon.CodeRefused, "spec draft needs a terminal to approve each section; run it in one, or use --apply to write every section that can be applied, or --json to print the draft and apply nothing")
	}
	if a.Call == nil {
		c, err := a.connect(ctx)
		if err != nil {
			return o.fail(ExitFailure, codeDaemon, "No daemon connection; action unavailable")
		}
		c.Close()
	}
	if *check {
		return a.specDraftApplyCheck(ctx, o, project, pos[1:], answers)
	}
	params := daemon.SpecDraftParams{Project: project, Item: item}
	if len(answers) > 0 {
		// The owner files the answers in adj under their own name (S730).
		params.Answers, params.By = answers, os.Getenv("ADJ_DECIDED_BY")
	}
	var draft daemon.SpecDraftResult
	if code := a.callWith(ctx, o, "spec draft failed: ", daemon.MethodSpecDraft, params, &draft); code != ExitOK {
		return code
	}
	if o.json {
		return o.printJSON(draft)
	}
	if *apply {
		_, code := a.applyDraft(ctx, o, project, item, draft)
		return code
	}
	input := a.Input
	if input == nil {
		input = os.Stdin
	}
	reader := bufio.NewReader(input)
	w := o.stdout
	for _, notice := range draft.Notices {
		fmt.Fprintln(w, plainLine(notice))
	}
	fmt.Fprintf(w, "Spec draft of %s (nothing is written until you answer y):\n", plainLine(draft.Item))
	applied := 0
	for _, s := range draft.Sections {
		fmt.Fprintf(w, "\n== %s ==\n", plainLine(s.Name))
		if s.Unchanged {
			fmt.Fprintln(w, "unchanged")
			continue
		}
		current := strings.TrimSpace(s.Current)
		if current == "" {
			current = "(empty)"
		}
		fmt.Fprintf(w, "Current:\n%s\nNew:\n%s\n", indent(current, "  "), indent(s.Text, "  "))
		for _, p := range s.Problems {
			fmt.Fprintf(w, "Problem: %s\n", plainLine(p))
		}
		for _, n := range s.Advisories {
			fmt.Fprintf(w, "Note: %s\n", plainLine(n))
		}
		if len(s.Problems) > 0 {
			fmt.Fprintf(w, "%s has a problem and cannot be applied.\n", plainLine(s.Name))
			continue
		}
		fmt.Fprintf(w, "Run: %s\nApply %s? [y/N] ", plainLine(s.Command), plainLine(s.Name))
		line, err := readLine(reader, w)
		if err != nil && err != io.EOF {
			return o.failErr(err)
		}
		if yesNo(strings.TrimSpace(line)) != "yes" {
			fmt.Fprintf(w, "Skipped %s\n", plainLine(s.Name))
			continue
		}
		var out daemon.SpecDraftApplyResult
		if code := a.callWith(ctx, o, "spec draft failed: ", daemon.MethodSpecDraftApply, daemon.SpecDraftApplyParams{Project: project, Item: item, Sections: []string{s.Name}}, &out); code != ExitOK {
			return code
		}
		applied++
		fmt.Fprintf(w, "Applied %s (uncommitted)\n", plainLine(s.Name))
	}
	if text := strings.TrimSpace(draft.OwnerNeeded); text != "" {
		fmt.Fprintf(w, "\nOwner needed:\n%s\n", indent(text, "  "))
	}
	fmt.Fprintf(w, "\n%d of %d sections applied\n", applied, len(draft.Sections))
	return ExitOK
}

// applyDraft is ork spec draft --apply (S729, adj 756, adj 757). It prints each
// unchanged section and each problem, makes one spec.draft-apply call naming
// every section that has neither, and prints the owner's question and the
// count. It makes no apply call when no section can be applied, because the
// daemon refuses an empty list. It exits 0 when the apply call succeeds, even
// when it skipped sections with a problem. It returns the number of sections
// the daemon applied (S863).
func (a *App) applyDraft(ctx context.Context, o *output, project, item string, draft daemon.SpecDraftResult) (applied, code int) {
	w := o.stdout
	fmt.Fprintf(w, "Spec draft of %s:\n", plainLine(draft.Item))
	var names []string
	for _, s := range draft.Sections {
		if s.Unchanged {
			fmt.Fprintf(w, "%s: unchanged\n", plainLine(s.Name))
			continue
		}
		// No == NAME == header here, so each problem line names its section.
		for _, p := range s.Problems {
			fmt.Fprintf(w, "Problem in %s: %s\n", plainLine(s.Name), plainLine(p))
		}
		for _, n := range s.Advisories {
			fmt.Fprintf(w, "Note in %s: %s\n", plainLine(s.Name), plainLine(n))
		}
		if len(s.Problems) > 0 {
			fmt.Fprintf(w, "%s has a problem and cannot be applied.\n", plainLine(s.Name))
			continue
		}
		names = append(names, s.Name)
	}
	if len(names) > 0 {
		var out daemon.SpecDraftApplyResult
		if code := a.callWith(ctx, o, "spec draft failed: ", daemon.MethodSpecDraftApply, daemon.SpecDraftApplyParams{Project: project, Item: item, Sections: names}, &out); code != ExitOK {
			return 0, code
		}
		for _, name := range out.Applied {
			fmt.Fprintf(w, "Applied %s (uncommitted)\n", plainLine(name))
		}
		applied = len(out.Applied)
	}
	if text := strings.TrimSpace(draft.OwnerNeeded); text != "" {
		fmt.Fprintf(w, "\nOwner needed:\n%s\n", indent(text, "  "))
	}
	fmt.Fprintf(w, "\n%d of %d sections applied\n", applied, len(draft.Sections))
	return applied, ExitOK
}

// specDraftApplyCheck is ork spec draft PROJECT ID... --apply --check (S808,
// adj 836, adj 837, adj 839). For each id it drafts, and when the draft still
// needs an owner answer it prints ID QUESTION: and that text, indented two
// spaces, and writes nothing. One blank line separates each id's block (S847,
// adj 866). Otherwise it applies as --apply does, runs spec.check for that one
// id with no lineup override, and prints ID: ready or ID: held. It asks
// nothing. A daemon error stops the command, so a later id is not drafted.
func (a *App) specDraftApplyCheck(ctx context.Context, o *output, project string, ids, answers []string) int {
	w := o.stdout
	for i, item := range ids {
		if i > 0 {
			// One blank line between each id's block (S847, adj 866).
			fmt.Fprintln(w)
		}
		if _, _, _, _, code := a.draftApplyCheckOne(ctx, o, project, item, answers, false); code != ExitOK {
			return code
		}
	}
	return ExitOK
}

// draftApplyCheckOne is the body of specDraftApplyCheck for one id, which
// ork wave spec-ahead also calls (S863). It drafts, prints ID QUESTION: and
// stops when the draft needs an owner answer (drafted is then false), else
// applies, spec-checks and prints ID: ready or ID: held (ready says which).
// applied is true when at least one section was written: a draft whose
// sections are all unchanged or all have a problem is checked but applied
// nothing. A nonzero code is a daemon error that is already printed. With
// specAhead set, both calls hold a global_cap slot; when the daemon says the cap
// is full, capFull is true, nothing is printed and code is ExitOK (S1780).
func (a *App) draftApplyCheckOne(ctx context.Context, o *output, project, item string, answers []string, specAhead bool) (drafted, applied, ready, capFull bool, code int) {
	w := o.stdout
	params := daemon.SpecDraftParams{Project: project, Item: item, SpecAhead: specAhead}
	if len(answers) > 0 {
		params.Answers, params.By = answers, os.Getenv("ADJ_DECIDED_BY")
	}
	noteFull := func(err error) error {
		if ipc.ErrorOf(err).Code == daemon.CodeCapFull {
			capFull = true
		}
		return err
	}
	var draft daemon.SpecDraftResult
	if code := a.callRewriting(ctx, o, "spec draft failed: ", noteFull, daemon.MethodSpecDraft, params, &draft); code != ExitOK {
		if capFull {
			return false, false, false, true, ExitOK
		}
		return false, false, false, false, code
	}
	if text := strings.TrimSpace(draft.OwnerNeeded); text != "" {
		fmt.Fprintf(w, "%s QUESTION:\n%s\n", plainLine(item), indent(text, "  "))
		return false, false, false, false, ExitOK
	}
	count, code := a.applyDraft(ctx, o, project, item, draft)
	if code != ExitOK {
		return true, false, false, false, code
	}
	var check daemon.SpecCheckResult
	if code := a.callRewriting(ctx, o, "spec draft failed: ", noteFull, daemon.MethodSpecCheck, daemon.SpecCheckParams{Project: project, Items: []string{item}, SpecAhead: specAhead}, &check); code != ExitOK {
		// The draft is applied; the caller decides what that means for the id.
		if capFull {
			return true, count > 0, false, true, ExitOK
		}
		return true, count > 0, false, false, code
	}
	return true, count > 0, printSpecDraftCheck(w, item, check), false, ExitOK
}

// printSpecDraftCheck prints one spec.check result in the wording specCheck
// already uses, then ID: ready or ID: held. It asks nothing. It returns whether
// the item is ready.
func printSpecDraftCheck(w io.Writer, id string, check daemon.SpecCheckResult) bool {
	var item *daemon.SpecItemResult
	for i := range check.Items {
		if check.Items[i].Item == id {
			item = &check.Items[i]
			break
		}
	}
	if item == nil && len(check.Items) > 0 {
		item = &check.Items[0]
	}
	ready := false
	if item != nil {
		for _, notice := range item.Notices {
			fmt.Fprintln(w, notice)
		}
		for _, finding := range item.Findings {
			fmt.Fprintf(w, "held: %s: %s\n", id, finding)
		}
		if len(item.WaitsOn) > 0 {
			var names []string
			for _, n := range item.WaitsOn {
				names = append(names, fmt.Sprintf("adj %d", n))
			}
			fmt.Fprintf(w, "held: %s waits on %s\n", id, strings.Join(names, ", "))
		}
		if item.NoSpec {
			fmt.Fprintf(w, "%s: no slice spec; run `slicer promote %s`\n", id, id)
		}
		if len(item.Carved) > 0 {
			fmt.Fprintf(w, "spec check: carved %s into %d slivers: %s\n", id, len(item.Carved), strings.Join(item.Carved, ", "))
		}
		for _, q := range item.Questions {
			fmt.Fprintln(w, q.Text)
		}
		ready = item.Ready && !item.NoSpec
	}
	if ready {
		fmt.Fprintf(w, "%s: ready\n", id)
		return true
	}
	fmt.Fprintf(w, "%s: held\n", id)
	return false
}
