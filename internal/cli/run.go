// SPDX-License-Identifier: GPL-3.0-or-later

package cli

import (
	"bufio"
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"

	"github.com/squalor-xyz/ork/internal/daemon"
	"github.com/squalor-xyz/ork/internal/engine"
	"github.com/squalor-xyz/ork/internal/ipc"
	"github.com/squalor-xyz/ork/internal/registry"
	"github.com/squalor-xyz/ork/internal/runrec"
)

func (a *App) call(ctx context.Context, o *output, method string, params, result any) int {
	return a.callWith(ctx, o, "", method, params, result)
}

func (a *App) callWith(ctx context.Context, o *output, prefix, method string, params, result any) int {
	return a.callRewriting(ctx, o, prefix, nil, method, params, result)
}

// callRunAction is a call that names one run. A not-found error for an id that
// starts with run- says that the id is a slicer relay run, and which id the
// command takes (S240, proposed; ui.status-text-layout). The error is the
// same in text and in --json. No id is looked up or matched by prefix.
func (a *App) callRunAction(ctx context.Context, o *output, run, method string, params, result any) int {
	return a.callRewriting(ctx, o, "", func(err error) error {
		e := ipc.ErrorOf(err)
		if e.Code != daemon.CodeNotFound || !strings.HasPrefix(run, "run-") {
			return err
		}
		return &ipc.Error{Code: e.Code, Message: fmt.Sprintf("%s (%s is a slicer relay run; use the ork- id that starts the run's row in ork status)", e.Message, run)}
	}, method, params, result)
}

// callRewriting is callWith where rewrite, when it is not nil, may change a
// call's error before it is printed.
func (a *App) callRewriting(ctx context.Context, o *output, prefix string, rewrite func(error) error, method string, params, result any) int {
	fail := func(err error) int {
		if rewrite != nil {
			err = rewrite(err)
		}
		// A spec-ahead call that found global_cap full is a skipped tick, not
		// an error: the caller says so (S1780).
		if e := ipc.ErrorOf(err); e.Code == daemon.CodeCapFull {
			return ExitFailure
		}
		return o.failErrWith(prefix, err)
	}
	finish := func() int {
		if method == daemon.MethodStatus {
			if status, ok := result.(*daemon.StatusResult); ok {
				if a.Call != nil {
					a.warnStale(ctx, o, status.BuildID)
				}
				if notice := daemon.BehindWarning(status); notice != "" {
					fmt.Fprintf(o.stderr, "ork: warning: %s\n", notice)
				}
			}
		}
		return ExitOK
	}
	if a.Call != nil {
		if err := a.Call(ctx, method, params, result); err != nil {
			return fail(err)
		}
		return finish()
	}
	// A call that gets EOF is run again on the restarted daemon (S734,
	// *proposed*). callErr is the error of the last call, so that an error of
	// the connect or the build check is not printed with the call's prefix.
	var callErr error
	err := a.callDaemon(ctx, o, func(c *daemon.Client) error {
		callErr = c.Call(ctx, method, params, result)
		return callErr
	})
	var gone *unavailable
	switch {
	case err == nil:
		return finish()
	case errors.As(err, &gone):
		return o.fail(ExitFailure, codeDaemon, err.Error())
	case callErr != nil && errors.Is(err, callErr):
		return fail(err)
	}
	return o.failErr(err)
}

func (a *App) runSlice(ctx context.Context, o *output, args []string) int {
	fs := flag.NewFlagSet("run", flag.ContinueOnError)
	yes := fs.Bool("yes", false, "confirm the plan")
	var spec specFlags
	spec.register(fs)
	well := fs.String("well-specified", "", "y/n")
	split := fs.String("split", "", "y/n")
	slivers := fs.Bool("slivers", false, "run the parent's slivers as one chain")
	reviewEach := fs.Bool("review-each-sliver", false, "with --slivers, give each sliver its own review and gate (adj 1066)")
	allowNoCheck := fs.Bool("allow-no-check", false, "start although the project has no check command")
	var lineup lineupFlags
	lineup.register(fs)
	fs.BoolVar(&o.json, "json", o.json, "print JSON")
	pos, err := parse(fs, args)
	if err != nil {
		return o.usage("run: %v", err)
	}
	if err := spec.validate(*yes); err != nil {
		return o.usage("run: %v", err)
	}
	if len(pos) != 2 {
		return o.usage("run takes PROJECT ID")
	}
	// Adj 189 launch.well-specified-default: every item plans as well specified
	// = yes and split = no, and the spec check holds an item that is not Ready.
	// The flags override the defaults; y, yes, n and no are accepted in any case.
	wellSpecified, splitItem, ok := lineupAnswers(*well, *split)
	if !ok {
		return o.usage("run: --well-specified y/n and --split y/n each take y or n")
	}
	if *slivers && splitItem {
		return o.usage("run: --slivers cannot be combined with --split y")
	}
	if *reviewEach && !*slivers {
		return o.usage("run: --review-each-sliver requires --slivers")
	}
	var overrides daemon.RunParams
	if err := lineup.apply(&overrides); err != nil {
		return o.usage("run: %v", err)
	}
	input := a.Input
	if input == nil {
		input = os.Stdin
	}
	reader := bufio.NewReader(input)
	prompts := o.stdout
	if o.json {
		prompts = o.stderr
	}
	// Enter alone takes def; with no default it is an error. Input that ends
	// without a newline is read as typed, but closed input is not Enter.
	ask := func(label, hint, def string) (string, error) {
		fmt.Fprintf(prompts, "%s [%s]: ", label, hint)
		line, err := readLine(reader, prompts)
		if err != nil && err != io.EOF {
			return "", err
		}
		line = strings.TrimSpace(line)
		answer := yesNo(line)
		if line == "" && err == nil {
			answer = def
		}
		if answer == "" {
			return "", fmt.Errorf("%s requires y or n", label)
		}
		return answer, nil
	}
	params := daemon.RunParams{Project: pos[0], Item: pos[1], WellSpecified: wellSpecified, Split: splitItem, Slivers: *slivers, ReviewEachSliver: *reviewEach}
	params.Lineup, params.Budgets, params.StopAfter = overrides.Lineup, overrides.Budgets, overrides.StopAfter
	params.AllowNoCheck = *allowNoCheck
	if spec.questions {
		checked := daemon.WaveStartParams{Items: []daemon.RunParams{params}}
		_, _, code := a.specCheck(ctx, o, reader, prompts, &checked, &spec)
		return code
	}
	var plan daemon.RunPlan
	if code := a.call(ctx, o, daemon.MethodRunPlan, params, &plan); code != 0 {
		return code
	}
	// In JSON mode the plan is one diagnostic JSON value on stderr; stdout
	// remains one result value for the command.
	if o.json {
		if code := (&output{stdout: o.stderr, stderr: o.stderr, json: true}).printJSON(plan); code != 0 {
			return code
		}
	} else {
		show := a.planSettings(ctx, o, params.Project)
		printRunPlan(o.stdout, noCheckPlanText(show(plan), params.AllowNoCheck), params.Budgets != nil)
	}
	a.launchDetail(ctx, o, params.Project, params.Item)
	// The daemon refuses the start too (adj 191); refusing here spares the
	// prompts and the spec check.
	if plan.CheckCommand == "" && !params.AllowNoCheck {
		return o.fail(ExitFailure, daemon.CodeRefused, daemon.NoCheckRefusalMessage(params.Project))
	}
	checked := daemon.WaveStartParams{Items: []daemon.RunParams{params}}
	held, code := []string{}, ExitOK
	if spec.off {
		fmt.Fprintln(prompts, "spec check: off (--spec-check off)")
	} else {
		held, _, code = a.specCheck(ctx, o, reader, prompts, &checked, &spec)
	}
	if code != ExitOK {
		return code
	}
	if held == nil {
		held = []string{}
	}
	if len(checked.Items) == 0 {
		if o.json {
			if code := o.printJSON(map[string]any{"started": false, "held": held}); code != ExitOK {
				return code
			}
		}
		return ExitFailure
	}
	// A carve in the spec check filed slivers: the plan it made again, which
	// lists them, is the one the owner confirms below (S359, *proposed*).
	if checked.Items[0].Expected != nil {
		plan = *checked.Items[0].Expected
	}
	if !*yes {
		confirm, err := ask("Start this slice?", "y/N", "no")
		if err != nil {
			return o.usage("%v", err)
		}
		if confirm != "yes" {
			if o.json {
				if spec.active() {
					return o.printJSON(struct {
						Started bool     `json:"started"`
						Held    []string `json:"held"`
						*specData
					}{false, held, spec.data})
				}
				return o.printJSON(map[string]any{"started": false, "held": held})
			}
			fmt.Fprintln(o.stdout, "cancelled")
			return ExitOK
		}
	}
	params.Expected = &plan
	var reply daemon.RunReply
	if code := a.call(ctx, o, daemon.MethodRunStart, params, &reply); code != 0 {
		return code
	}
	if o.json && spec.active() {
		return o.printJSON(struct {
			daemon.RunReply
			*specData
		}{reply, spec.data})
	}
	code = printRunReply(o, reply)
	if !o.json {
		printLaunch(o, params.Project, reply.Record.ID, false)
	}
	return code
}

// printRunReply prints the started run, and what the start did with a stopped
// run of the item (S296, *proposed*): resumed it, or started fresh and why.
func printRunReply(o *output, r daemon.RunReply) int {
	if o.json {
		return o.printJSON(r)
	}
	code := printRun(o, r.Record)
	if r.Message != "" {
		fmt.Fprintln(o.stdout, r.Message)
	}
	return code
}

// printAnswerReply prints the reply of an owner answer: the run's line, then the
// reply's message, such as an answer queued while another role runs (S1861).
// printRun adds the slot-wait note when the run waits for a slot; a message that
// already carries that note prints it, so the note is not printed twice.
func printAnswerReply(o *output, r daemon.RunReply) int {
	if o.json {
		return o.printJSON(r)
	}
	rec := r.Record
	if strings.Contains(r.Message, daemon.ResumeWaitNote) {
		rec.Resume = nil
	}
	code := printRun(o, rec)
	if r.Message != "" {
		fmt.Fprintln(o.stdout, r.Message)
	}
	return code
}

// lineupAnswers is the planning inputs for well specified and split: the flag
// values, or the defaults (yes and no) for a flag left out (adj 189). ok is
// false when a flag holds anything but y, yes, n or no.
func lineupAnswers(well, split string) (wellSpecified, splitItem, ok bool) {
	valid := func(v string) bool { return v == "" || yesNo(v) != "" }
	if !valid(well) || !valid(split) {
		return false, false, false
	}
	return yesNo(well) != "no", yesNo(split) == "yes", true
}

// yesNo maps y, yes, n and no, in any case, to "yes" or "no". Anything else
// gives "".
func yesNo(v string) string {
	switch strings.ToLower(v) {
	case "y", "yes":
		return "yes"
	case "n", "no":
		return "no"
	}
	return ""
}

// noCheckPlanText returns plan as ork shows it. The daemon's no-check warning
// says ork refuses, and the refusal prints that text as the error, so a
// refused start leaves it out of the plan; with --allow-no-check the plan
// warns in plain words instead (adj 191). The plan the daemon compares at
// start is the original, not this copy.
func noCheckPlanText(plan daemon.RunPlan, allowed bool) daemon.RunPlan {
	var warnings []string
	for _, w := range plan.Warnings {
		switch {
		case w != engine.NoCheckMessage(plan.Project.Name):
			warnings = append(warnings, w)
		case allowed:
			warnings = append(warnings, engine.NoCheckAllowedNote())
		}
	}
	plan.Warnings = warnings
	return plan
}

func printRunPlan(w io.Writer, p daemon.RunPlan, budgetsOverridden bool) {
	check := p.CheckCommand
	if check == "" {
		check = "none"
	} else if p.CheckSource == "slicer" || p.CheckSource == "registry" {
		check += " (from " + p.CheckSource + ")" // S246
	}
	fmt.Fprintf(w, "%s %s\nworktree: %s\nbranch: %s\ncheck: %s\n", p.Project.Name, p.Item, p.Worktree, p.Branch, check)
	if p.MatrixNote != "" {
		fmt.Fprintf(w, "role matrix: %s\n", p.MatrixNote) // S2210: why the sync did not write
	}
	if p.Parent != "" && p.Item != p.Parent {
		fmt.Fprintf(w, "parent: %s\n", p.Parent)
	}
	if len(p.Slivers) > 0 {
		fmt.Fprintf(w, "slivers: %d, one landing of %s\n", len(p.Slivers), p.Parent)
	}
	// The role rows below list reviewer and gate for every sliver, so say which
	// slivers use them (adj 1064, 1066).
	switch {
	case p.ReviewEachSliver:
		fmt.Fprintln(w, "review: each sliver")
	case len(p.Slivers) > 1:
		fmt.Fprintln(w, "review: once, after the last sliver; earlier slivers run only implementer rows")
	}
	if p.RoundCheckCommand != "" {
		fmt.Fprintf(w, "round check: %s\n", p.RoundCheckCommand)
	}
	stop := "after landing"
	if p.StopAfter == runrec.StopAfterCommit {
		stop = "after commit (you land it)"
	}
	fmt.Fprintf(w, "stop: %s\n", stop)
	push := "off"
	if p.Project.Push {
		push = "on"
	}
	fmt.Fprintf(w, "push: %s\n", push)
	if budgetsOverridden {
		fmt.Fprintf(w, "budgets: %d min, %d tokens\n", p.Budgets.Minutes, p.Budgets.Tokens)
	}
	if len(p.Slivers) > 0 {
		// Each sliver has its own rows (S62); the owner confirms all of them.
		for _, sliver := range p.Slivers {
			fmt.Fprintf(w, "sliver %d of %d: %s\n", sliver.Index, sliver.Count, sliver.Item)
			printRoleRows(w, p, sliver.Lineup)
		}
	} else {
		printRoleRows(w, p, p.Lineup)
	}
	for _, warning := range p.Warnings {
		fmt.Fprintf(w, "warning: %s\n", warning)
	}
	if p.Note != "" {
		fmt.Fprintf(w, "note: %s\n", p.Note)
	}
}

// printRoleRows prints each role's rows from lineup, with the plan's
// permissions.
func printRoleRows(w io.Writer, p daemon.RunPlan, lineup map[string][]runrec.LineupEntry) {
	for _, role := range []string{"implementer", "part", "reviewer", "ui", "architect", "gate"} {
		if (role == "architect" || role == "ui" || role == "part") && len(lineup[role]) == 0 {
			continue
		}
		// In a split run (S61, *proposed*) the implementer's slot is the lead.
		label := role
		if role == "implementer" && p.Split {
			label = "lead"
		}
		for i, entry := range lineup[role] {
			fallback := ""
			if i > 0 {
				fallback = " (fallback)"
			}
			fmt.Fprintf(w, "%s: %s %s %s%s\n", label, entry.Vendor, runrec.ModelLabel(entry), entry.Effort, fallback)
		}
		perm := p.Permissions[role]
		if perm.ReadOnly {
			fmt.Fprintf(w, "  permissions: read-only\n")
		} else {
			fmt.Fprintf(w, "  allowlist: %s\n", strings.Join(perm.Allow, ", "))
		}
		if role == "ui" && len(p.Project.UIPassSkills) > 0 {
			fmt.Fprintf(w, "  skills: %s\n", strings.Join(p.Project.UIPassSkills, ", "))
		}
	}
}

func printRun(o *output, r runrec.Record) int {
	if o.json {
		return o.printJSON(r)
	}
	fmt.Fprintf(o.stdout, "%s %s\n", r.ID, r.State)
	// An answer or retry that waits for a slot leaves the run paused (S274).
	if r.State == runrec.StatePaused && r.Resume != nil {
		fmt.Fprintln(o.stdout, daemon.ResumeWaitNote)
	}
	return ExitOK
}
func (a *App) ownerCommand(ctx context.Context, o *output, command string, args []string) int {
	fs := flag.NewFlagSet(command, flag.ContinueOnError)
	fs.BoolVar(&o.json, "json", o.json, "print JSON")
	// answer and retry return once the run has resumed; --wait waits until it
	// rests again, as the TUI's calls do (S237, *proposed*).
	var wait, acceptShape, again, laterChecks, restartChain, mergeMain bool
	var rounds int
	var allows stringList
	var force bool
	var retryLineup lineupFlags
	retryLineup.fs = fs
	// approve --later-checks marks every open human check later, then approves
	// (S316, *proposed*; adj 233). The owner chooses it; it is never the default.
	if command == "approve" {
		fs.BoolVar(&laterChecks, "later-checks", false, "mark every open human check later, then approve")
	}
	if command == "retry" {
		fs.Var(&retryLineup.implementer, "implementer", "VENDOR:MODEL:EFFORT; repeat for alternatives")
		fs.IntVar(&rounds, "rounds", 0, "grant additional implementer rounds (default 2 at a rounds pause or a resume)")
		fs.BoolVar(&acceptShape, "accept-shape", false, "keep a refused report's owner findings that have no options (S298, proposed)")
		fs.BoolVar(&again, "again", false, "run the role once more after a repeated shape pause (S298, proposed)")
		fs.BoolVar(&restartChain, "restart-chain", false, "restart the role's vendor chain at its first row (adj 706)")
		fs.BoolVar(&mergeMain, "merge-main", false, "merge main into the run's branch before the checks run again (adj 738)")
		fs.Var(&allows, "allow", "PATTERN grants a tool pattern to this run's implementer; repeat to grant several (S346, proposed)")
	}
	if command == "dismiss" {
		fs.BoolVar(&force, "force", false, "delete an unmerged branch")
	}
	// answer --read grants read-only access to a path for the rest of the run
	// (adj 1274). The daemon checks each path; retry takes no --read.
	var reads stringList
	if command == "answer" {
		fs.Var(&reads, "read", "PATH the run may read, read-only, for the rest of the run; repeat for several (adj 1274)")
	}
	if command == "answer" || command == "retry" {
		fs.BoolVar(&wait, "wait", false, "wait until the run rests")
	}
	pos, err := parse(fs, args)
	if err != nil {
		return o.usage("%s: %v", command, err)
	}
	invalidRounds := false
	fs.Visit(func(f *flag.Flag) {
		if f.Name == "rounds" && rounds < 1 {
			invalidRounds = true
		}
	})
	if invalidRounds {
		return o.usage("rounds must be a positive integer")
	}
	if acceptShape && again {
		return o.usage("retry: --accept-shape and --again cannot be used together")
	}
	if err := registry.ValidatePatterns("retry --allow", allows); err != nil {
		return o.usage("%v", err)
	}
	var lineup daemon.RunParams
	if err := retryLineup.apply(&lineup); err != nil {
		return o.usage("%v", err)
	}
	want := 1
	if command == "answer" || command == "file" {
		want = 2
	}
	// retry takes an optional TEXT, a note for the rerun (S256, *proposed*).
	if len(pos) != want && !(command == "retry" && len(pos) == 2) {
		if command == "retry" {
			return o.usage("retry takes RUN [TEXT]")
		}
		if command == "stop" {
			return o.usage("stop takes RUN or WAVE")
		}
		if command == "file" {
			return o.usage("file takes RUN N")
		}
		return o.usage("%s takes RUN%s", command, map[bool]string{true: " TEXT"}[command == "answer"])
	}
	if command == "stop" && strings.HasPrefix(pos[0], "wave-") {
		var result daemon.WaveResult
		if code := a.call(ctx, o, daemon.MethodWaveStop, daemon.WaveAction{Wave: pos[0]}, &result); code != ExitOK {
			return code
		}
		return printWave(o, result)
	}
	// ork approve WAVE-ID (S222, *proposed*) approves each waiting run of the
	// wave in order and stops at the first that does not land. It never marks a
	// human check, so --later-checks stays with a single run.
	if command == "approve" && strings.HasPrefix(pos[0], "wave-") {
		if laterChecks {
			return o.usage("approve: --later-checks is for one run; tick or mark each check of the wave's runs first")
		}
		var result daemon.WaveApproveResult
		if code := a.call(ctx, o, daemon.MethodWaveApprove, daemon.WaveAction{Wave: pos[0]}, &result); code != ExitOK {
			return code
		}
		return printWaveApprove(o, result)
	}
	p := daemon.RunAction{Run: pos[0], Rounds: rounds, AcceptShape: acceptShape, Again: again, Allow: allows, Read: reads, NoWait: (command == "answer" || command == "retry") && !wait, WaitQueued: (command == "answer" || command == "retry") && wait, RestartChain: restartChain, MergeMain: mergeMain}
	p.Implementer, p.Force = lineup.Lineup["implementer"], force
	if command == "answer" {
		getenv := a.Getenv
		if getenv == nil {
			getenv = os.Getenv
		}
		p.By = getenv("ADJ_DECIDED_BY")
	}
	if command == "file" {
		n, err := strconv.Atoi(pos[1])
		if err != nil || n < 1 {
			return o.usage("file N must be a positive finding number")
		}
		p.Finding = n
		var reply daemon.RunReply
		if code := a.callRunAction(ctx, o, p.Run, daemon.MethodRunFile, p, &reply); code != 0 {
			return code
		}
		if o.json {
			return o.printJSON(reply)
		}
		fmt.Fprintln(o.stdout, reply.Message)
		return ExitOK
	}
	if command == "answer" || (command == "retry" && len(pos) == 2) {
		p.Text = pos[1]
		if strings.TrimSpace(p.Text) == "" {
			return o.usage("%s TEXT is empty", command)
		}
	}
	if command == "approve" {
		p.LaterChecks = laterChecks
		var reply daemon.RunReply
		if code := a.callRunAction(ctx, o, p.Run, "run."+command, p, &reply); code != ExitOK {
			return code
		}
		return printDeferred(o, reply)
	}
	if command == "dismiss" {
		var reply daemon.RunReply
		if code := a.callRunAction(ctx, o, p.Run, "run.dismiss", p, &reply); code != ExitOK {
			return code
		}
		return printRunReply(o, reply)
	}
	if command == "answer" {
		var reply daemon.RunReply
		if code := a.callRunAction(ctx, o, p.Run, "run."+command, p, &reply); code != 0 {
			return code
		}
		return printAnswerReply(o, reply)
	}
	var rec runrec.Record
	if code := a.callRunAction(ctx, o, p.Run, "run."+command, p, &rec); code != 0 {
		return code
	}
	if command == "retry" && len(p.Implementer) > 0 && !o.json {
		local := true
		for _, entry := range p.Implementer {
			if !engine.IsLocalVendor(entry.Vendor) {
				local = false
				break
			}
		}
		if local {
			fmt.Fprintln(o.stdout, "implementer chain has only local rows; a local failure has no cloud row to fall back to")
		}
	}
	return printRun(o, rec)
}

// printDeferred prints one line for each human check the call marked later, so
// the owner sees what was pushed out, then the run (S316, *proposed*). In JSON
// the reply carries them as "deferred".
func printDeferred(o *output, reply daemon.RunReply) int {
	if o.json {
		return o.printJSON(reply)
	}
	for _, line := range reply.Deferred {
		fmt.Fprintf(o.stdout, "deferred: %s\n", line)
	}
	return printRun(o, reply.Record)
}

// cardCommand is ork check and ork fix: the shell's side of the approval card,
// so that ork approve works on a slice with human checks (S141, *proposed*).
// ork check RUN N [ticked|later|open] marks the one-based check, ticked unless
// told; ork check RUN all later marks every open check later and approves
// nothing (S316, *proposed*; adj 233); ork fix RUN TEXT sends the note to a fix
// round and returns when the run rests again. Both print the run record like
// the other owner commands.
func (a *App) cardCommand(ctx context.Context, o *output, command string, args []string) int {
	fs := flag.NewFlagSet(command, flag.ContinueOnError)
	fs.BoolVar(&o.json, "json", o.json, "print JSON")
	pos, err := parse(fs, args)
	if err != nil {
		return o.usage("%s: %v", command, err)
	}
	p := daemon.RunAction{}
	if command == "fix" {
		if len(pos) != 2 || strings.TrimSpace(pos[1]) == "" {
			return o.usage("fix takes RUN TEXT")
		}
		p.Run, p.Text = pos[0], pos[1]
	} else {
		// all is for later only: ticking says the owner looked, so it stays per
		// check (adj 234).
		if len(pos) >= 2 && pos[1] == "all" {
			if len(pos) != 3 || pos[2] != runrec.CheckLater {
				return o.usage("check RUN all later is the only form of all: ticking stays per check")
			}
			p.Run, p.State, p.All = pos[0], runrec.CheckLater, true
			var reply daemon.RunReply
			if code := a.callRunAction(ctx, o, p.Run, "run.check", p, &reply); code != ExitOK {
				return code
			}
			return printDeferred(o, reply)
		}
		if len(pos) < 2 || len(pos) > 3 {
			return o.usage("check takes RUN N [ticked|later|open]")
		}
		n, err := strconv.Atoi(pos[1])
		if err != nil || n < 1 {
			return o.usage("check takes RUN N [ticked|later|open]: N must be a positive check number")
		}
		p.Run, p.Check, p.State = pos[0], n, runrec.CheckTicked
		if len(pos) == 3 {
			switch pos[2] {
			case runrec.CheckTicked, runrec.CheckLater:
				p.State = pos[2]
			case "open":
				p.State = ""
			default:
				return o.usage("check takes RUN N [ticked|later|open]: %q is not a state", pos[2])
			}
		}
	}
	var rec runrec.Record
	if code := a.callRunAction(ctx, o, p.Run, "run."+command, p, &rec); code != ExitOK {
		return code
	}
	return printRun(o, rec)
}
