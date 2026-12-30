# Human checks to do

Checks that a person runs by hand. They never block a landing: a slice that passes its gates and checks lands, and its human checks are added here (owner decision 2026-11-11, adj 281). The owner usually tests after a release, and anything found becomes a fix slice.

Tick a box when the check is done, or delete the line. Write `-> SNNN` after a check that found a problem, naming the fix slice.

## S217 (run ork-20261108-031326-416c, 2026-11-08)

- [ ] At 100x30 and 80x24 in a live terminal: start a small slice, dirty a file it changes in the main checkout while it awaits approval, open the pane and read the warning; clean the file and see it go away on the next refresh; leave a `.slicer/` file modified and see no warning.
- [ ] [AFTER LAND] The next real landing with an unrelated dirty `.slicer/` file shows no warning and lands.

## S129 (run ork-20261108-050917-2c18, 2026-11-08)

- [ ] Open a project that holds a run recorded by an older build (no `tokens` on its roles) at 100x30 and 80x24 and confirm the run pane shows `tokens - $-` on finished roles and the Overview row shows no `tokens` cell.

## S243 (run ork-20261108-173940-bee0, 2026-11-08)

- [ ] `ork status` in a terminal at 100x30 and 80x24 with a run that has five long denied commands: the denied part is one bounded piece of the run's line (about 70 characters), not several lines of command text.
- [ ] [AFTER LAND] After the daemon is restarted on the landed build, watch the next Claude stand-in implementer run (Codex out of credits) once: its Done when checklist holds the Claude-only shell rules (owner a2, no new section), and status shows the short denied count.

## S103 (run ork-20261109-062107-5b00, 2026-11-09)

- [ ] [AFTER LAND] With a stale daemon, open the TUI at 100x30 and 80x24; restart the rebuilt daemon while no role runs and confirm the marker clears without reopening. Owner runs the new build from ~/bin/ork.

## S292 (run ork-20261109-123943-0249, 2026-11-09)

- [ ] [AFTER LAND] Start `ork wave start` on prism-ui and, within seconds, on prism (same repo). Both spec checks pass.

## S283 (run ork-20261109-144832-c7de, 2026-11-09)

- [ ] `ork wave start PROJECT READY-ITEM UNSPECCED-ITEM` against a real project: the person confirms the ready item starts and the other prints the `slicer promote` hint.

## S255 (run ork-20261109-162648-88ba, 2026-11-09)

- [ ] The owner has superseded adj 115 with the narrowed text before the relay starts (the owner looks at `adj show 115`).

## S257 (run ork-20261109-164713-3e64, 2026-11-09)

- [ ] Start a real small run with `ork wait RUN --until awaiting-approval,paused,stopped,landed` in a second terminal; the person confirms it prints once, at the right state, and the exit code (`echo $?`) matches the table.

## S267 (run ork-20261109-172316-057f, 2026-11-09)

- [ ] Open the Running pane with one run queued behind the cap, one running, and one that fell back: the person confirms the queued row is dim with no `!`, the orchestrator reads `ork engine` with no clock, and the fell-back row names the skipped entry.

## S293 (run ork-20261109-172735-a04e, 2026-11-09)

- [ ] On a project inside a monorepo subfolder (prism-ui), start a small run: the person confirms the check log shows the command succeeding from the project folder.

## S236 (run ork-20261109-200509-488e, 2026-11-09)

- [ ] [AFTER LAND] Start a run whose role runs a long `go test`, `ork stop` it, and confirm with `ps -axo pid,ppid,etime,command | rg 'go test|\.test'` that no `go test` or test binary of that worktree remains.

## S262 (run ork-20261109-203116-e85a, 2026-11-09)

- [ ] At 100x30 and 80x24: select Running; the bar shows `Overview (Running)` and `Questions` (with its count at both sizes); `tab` and `shift+tab` move between the two; from a project's Waves, `[` to Running opens its Overview.
- [ ] [AFTER LAND] After rebuilding `~/bin/ork` and restarting the daemon on it: launch a two-item wave with no spec questions; the screen moves to Running with the first new run selected and the launch text on the status line. Launch a wave where one item has spec questions and skip them; the screen stays on Waves with the held item ticked.

## S218 (run ork-20261109-203425-8ad5, 2026-11-09)

- [ ] At 100x30 and 80x24 in a live terminal: open Waves on a project with several engine slices and read the deferred items' reason lines; confirm opening the screen is not noticeably slower (it adds the parallel `show` reads).

## S264 (run ork-20261109-231648-f30b, 2026-11-10)

- [ ] In the TUI, tick two items on Waves and press `l`: the status line reads `spec check: 2 items, Ns; wait for the confirmation` and the clock moves each second until the confirmation opens. On a check whose report ends with `none` and prose, the Waves list shows no `Owner needed` line.

## S285 (run ork-20261109-231932-1c95, 2026-11-10)

- [ ] [AFTER LAND] On the slicer project with a round command set: the round checks' logs start with the round command, the check before the gate and the landing re-check run the full one, and the status line names which ran.

## S295 (run ork-20261110-005207-8a84, 2026-11-10)

- [ ] [AFTER LAND] `ork projects set prism-ui --check 'dotnet build Missing.slnx'` refuses with the file and the directory; the real prism-ui check is accepted.
- [ ] [AFTER LAND] A run paused at setup on a bad check is fixed with `ork stop ID`, `ork projects set PROJECT --check CMD` and `ork retry ID`; implementer round 1 runs with the new check, without a new `ork run`.

## S244 (run ork-20261110-015348-c816, 2026-11-10)

- [ ] [AFTER LAND] After the owner rebuilds and restarts the daemon and sets one scratch project's Codex row to `gpt-*-sol@latest`, `ork run ITEM --json` shows the resolved model and `requested`.

## S132 (run ork-20261110-022842-1d19, 2026-11-10)

- [ ] At 100x30 and 80x24, with a run paused on a structured question and another paused on an error: the Overview shows `Questions 1` and `Paused 1` in that order; open the question pane, shrink the terminal to a short height and see `+N more options` instead of silently missing options; wrapped options hang under their text.
- [ ] In the Decisions pane of an open record, press `t`, type, Enter, `n`: the typed answer is still in the field.

## S204 (run ork-20261110-023739-91bf, 2026-11-10)

- [ ] [AFTER LAND] After this lands, on a scratch project with slicer v1.17 installed, one relay whose slice has a `[AFTER LAND]` Check line reaches approval with that line shown as "deferred to land" and approves without a tick.

## S215 (run ork-20261110-033739-3cc4, 2026-11-10)

- [ ] [AFTER LAND] After the owner rebuilds and restarts the daemon (`ork daemon restart`, which refuses while a role runs), run `ork wave define --help`-style usage, define a wave of two open items, `ork wave list` (members show their status; a done item shows done), and `ork wave rm` it. Do not start a real wave for this check. Confirm the file exists beside `projects.json` with the agreed mode.

## S216 (run ork-20261110-123716-4600, 2026-11-10)

- [ ] At 100x30 and 80x24 in a live terminal: tick two items, save under a name, close and reopen Waves, open the saved list, load the wave, and confirm the ticks, the done member, and the status text read clearly and nothing wraps badly.
- [ ] [AFTER LAND] Launch a saved wave from the screen once with a real pair of small slices, then check the run record carries `wave_name` (`ork status --json`).

## S245 (run ork-20261110-142155-9975, 2026-11-11)

- [ ] At 100x30 and 80x24, the launch lineup of a scratch project's slice whose implementer row is `gpt-*-sol@latest` reads `latest (resolves to ...)` and fits.

## S226 (run ork-20261111-014137-e9b1, 2026-11-11)

- [ ] At 100x30 and 80x24, in a scratch project (`slicer init`, `slicer relay-roles init`, registered with `ork projects add`), open the matrix with `m`, change a model with `e`, confirm that the command shown is the one that ran (`slicer relay-roles show`), that `n` and Enter cancel, and that an unknown agent shows the warning. Do not edit the real project's matrix for this check.

## S223 (run ork-20261111-024142-12c2, 2026-11-11)

- [ ] [AFTER LAND] After landing and an `ork daemon restart` (the owner rebuilds `~/bin/ork` first), a relay whose reviewer raises an `[owner]` finding shows the question in `slicer relay-run list RUN` with the orchestrator step still running, and `slicer relay-run answer RUN QID --option LABEL` is visible on the finding in ork before approval.

## S291 (run ork-20261111-033730-1ee8, 2026-11-11)

- [ ] `ork run P ID --implementer Claude:sonnet:high` shows a plan whose implementer row reads `claude`.

## S290 (run ork-20261111-034737-4976, 2026-11-11)

- [ ] `ork retry --help`, `ork projects -h` and `ork help wave` in a terminal print the expected blocks and exit 0.

## S287 (run ork-20261111-115520-fdff, 2026-11-11)

- [ ] [AFTER LAND] On the next wave with Claude reviewers or gates, a report with a malformed `[owner]` finding and an `## Owner needed` question shows "shape retry" once and then asks the owner, with no `ork retry` by hand.

## S225 (run ork-20261111-120354-e6fc, 2026-11-11)

- [ ] [AFTER LAND] The owner runs the workflow once with `workflow_dispatch` and confirms the new `Vet another unix target` step passes on the Linux test job and does not appear on the macOS one.

## S224 (run ork-20261111-121508-fc5d, 2026-11-11)

- [ ] [AFTER LAND] After a rebuild and `ork daemon restart`, `ork projects set NAME --bell off` prints `updated NAME: bell=off`, `~/.config/ork/projects.json` has `"bell": false` for that project, and a restarted TUI rings no bell for it.

## S298 (run ork-20261111-124323-1746, 2026-11-11)

- [ ] [AFTER LAND] A reviewer report with a misnumbered option under an owner finding pauses with a message that names that line, a detail line after `Recommend:` no longer pauses (S288), and a second shape pause on the same role shows the report file name and the accept command.

## S333 (run ork-20261111-132100-a59e, 2026-11-11)

- [ ] Open the TUI at 100x30 and 80x24 with two runs live: it starts on Running; `E` adds only role lines; Recent shows no `pass` rows; an open run shows a Codex out-of-credits fallback as a dim note.

## S289 (run ork-20261111-150602-fa84, 2026-11-11)

- [ ] [AFTER LAND] The next tracking-only conflict in a landing shows the new reason, and after the owner follows it, `slicer show ID` still holds the notes and section edits of both sides.

## S220 (run ork-20261111-160241-e417, 2026-11-11)

- [ ] [AFTER LAND] The owner reads the CHANGELOG v1.1.0 section and the tag summary, runs the workflow dry run if needed, creates and pushes the annotated tag, and checks the release page. ork does none of these.

## S123 (run ork-20261111-215047-32d5, 2026-11-11)

- [ ] The owner reads the display against `slicer relay-run stats` and confirms the numbers match; for a TUI panel, at 100x30 and 80x24 in a live terminal.

## S315 (run ork-20261111-215046-00fa, 2026-11-11)

- [ ] [AFTER LAND] HUMAN CHECK : with main ahead of the daemon, run `ork daemon restart --rebuild` and see the new build id in `ork status`.

## S356 (run ork-20261113-011329-81c8, 2026-11-14)

- [ ] [AFTER LAND] `` S304 trial 3 runs a claude-local implementer on a size S slice with the approval point live, and records the denials and the time in S304's notes.

## S363 (run ork-20261115-014017-53a1, 2026-11-15)

- [ ] [AFTER LAND] `` S304 trial 4 runs a claude-local implementer on S248 with this brief and records sessions, restarts, edits and time in S304's notes.

## S364 (run ork-20261115-015903-0b71, 2026-11-15)

- [ ] [AFTER LAND] `` The orchestrator runs the micro-task for settings 1-4 and records the table in this slice's notes and S304's.

## S365 (run ork-20261115-030723-2a71, 2026-11-15)

- [ ] [AFTER LAND] `` S304 trial 4 or 5 runs S248 with the pack and records it in S304's notes.

## S311 (run ork-20261115-033114-333e, 2026-11-15)

- [ ] [AFTER LAND] HUMAN CHECK : set a command that appends to a file, start a small slice, and see one line for each time it needs you and one on landing.

## S366 (run ork-20261115-150511-7d21, 2026-11-15)

- [ ] [AFTER LAND] `` S304 trial 5 runs S248 with the pack and records it in S304's notes.

## S241 (run ork-20261116-015040-d93b, 2026-11-16)

- [ ] After landing and a rebuild, the owner runs `ork wave start ork ITEM ITEM` for two slices where only one touches the engine paths, reads the plan before answering `n`, and confirms that the labels, the pair rule line and the spec check lines are clear at 80 columns.

## S242 (run ork-20261116-015041-3103, 2026-11-16)

- [ ] After landing and a rebuild of `~/bin/ork` and a restart, the owner runs `ork daemon status`, `ork doctor` and `ork status` once with the daemon running, and once after a commit that only touches `.slicer/` (no warning expected), and after a Go change (warning expected).

## S371 (run ork-20261116-155616-1207, 2026-11-16)

- [ ] [AFTER LAND] `` S304 trial 6 runs a local implementer on a slice with a large file and records sessions, reads and edits in S304's notes.

## S247 (run ork-20261116-175515-ebde, 2026-11-16)

- [ ] `ork projects show ork` and `ork projects show ork --json` against the owner's running daemon after rebuild: the matrix lines match `slicer relay-roles show`.

## S206 (run ork-20261116-172629-3a8b, 2026-11-16)

- [ ] [AFTER LAND] On a scratch project with `adj: true`: `ork projects pin NAME --adj 1`, then `ork doctor` shows the adj pin; edit nothing by hand; `ork projects unpin NAME --adj` clears it.

## S222 (run ork-20261116-190149-a0bf, 2026-11-16)

- [ ] [AFTER LAND] With a real pair wave of two small slices, both at `awaiting-approval`: tick every human check, press the key, read the confirm at 100x30 and 80x24, confirm, and watch the first land and then the second. Then repeat with a pair whose second landing hits a conflict and confirm the first lands, the second goes to a fix round, and nothing else is approved.

## S179 (run ork-20261116-203847-b14e, 2026-11-16)

- [ ] review the diff in testdata/golden/; the owner should see only the new spec-draft views

## S335 (run ork-20261117-014448-b5d2, 2026-11-17)

- [ ] [AFTER LAND] With the TUI open on a project with a live run, the run's state changes still show within about a second, and `ps` sampling shows far fewer slicer processes than before.

## S66 (run ork-20261117-022055-182f, 2026-11-17)

- [ ] At 100x30 and 80x24 in a real terminal: select text with the mouse at launch, press `M`, click a tab, a project and a row, press `M` again and select text again.

## S397 (run ork-20261117-215731-f05c, 2026-11-17)

- [ ] In an 80x24 terminal, run `ork run ork ID` on a slice whose spec check asks a question with an option longer than one line: the option's second line starts under the label, and the `Answer 1-N` prompt fits within 80 columns with the cursor after `back): `.

## S390 (run ork-20261117-233555-6d1c, 2026-11-18)

- [ ] At 80x24, start `LC_ALL=C ork` with a run that ended within the hour; press `tab` until the Overview shows; the Recent row reads `+ pass` (or `x fail`) in green (red), and the rules are `|` and `-`.
- [ ] At 80x24 in a UTF-8 terminal, open Waves (`tab` to Waves), tick two items with `space` that share a long path; the `! A and B both touch` line wraps with its path four columns in.

## S388 (run ork-20261117-233556-f24d, 2026-11-18)

- [ ] In a real run, a feature line reaches Needs you, and answering `file` files one slice in the target.

## S431 (run ork-20261118-130342-787e, 2026-11-18)

- [ ] With `ork projects set ork --auto-rebuild on`, land a slice that changes internal/engine while another run is implementing; the daemon restarts on the new build after that role ends.

## S393 (run ork-20261118-151519-8395, 2026-11-18)

- [ ] At 100x30, open a run with reports (`enter` on the run, then `p`): the heading names the file once; a report with a long `- ` list item wraps under the text. At 80x24, `4` (Roadmap), `enter` on an item with notes: each note starts with its plain date.

## S432 (run ork-20261118-172104-db18, 2026-11-18)

- [ ] [AFTER LAND] after slicer s460 lands and the daemon is rebuilt, ork doctor shows the contract line as ok for relay v13.

## S437 (run ork-20261118-225522-3de5, 2026-11-19)

- [ ] in the next ork run on this project, the implementer's report shows the daemon tests ran with no "no temp directory short enough for a socket" skip.

## S353 (run ork-20261120-001408-907b, 2026-11-20)

- [ ] [AFTER LAND] the owner sets the probe on the slicer project and runs ork doctor; it shows the contract line as ok.

## S449 (run ork-20261120-133801-8a30, 2026-11-20)

- [ ] The owner looks at the Waves launch with no check command and a queued-resume run in the TUI at 80x24.

## S389 (run ork-20261120-145742-cab5, 2026-11-20)

- [ ] UI pass (r14): `ork show RUN` with three entries reads clearly at 80 columns.

## S394 (run ork-20261120-152522-c419, 2026-11-22)

- [ ] At 80x24 and 100x30: `4` (Roadmap), press `N` and type past the field's width: the field starts with `...`. With a scratch daemon on an older build and `ork vendor out codex`, `ork vendor out claude` (scratch daemon only), the status line reads `restart daemon | claude out until back | codex out until ...` at 100x30, or at 80x24 with the sidebar hidden (`s`); at 80x24 with the sidebar showing the status line has 60 columns and drops the codex field.

## S400 (run ork-20261122-031627-c98e, 2026-11-22)

- [ ] In a 100x30 terminal, open the Overview with a stopped engine run selected: the detail under the rows shows two lines, the second `N of M steps  AGE`. Resize to 80x24: still two lines, nothing cut.
- [ ] In a 100x30 terminal, park an item on the Roadmap with `P`: the heading changes to `... open, 1 parked` without `other` when no other status is present.
- [ ] In a colour terminal at 100x30, open the run pane of a run in its second implementer round: the times, vendor, `#1` and token count line up readably; then start ork with `LC_ALL=C` (ASCII, `internal/brand/mark.go:60-68`) and the gate verdict uses `x`.

## S240 (run ork-20261120-152559-6a31, 2026-11-22)

- [ ] After landing and a rebuild, with a paused run that has a multi-line question and a run in `checks`, the owner runs `ork status --project ork` in an 80-column terminal and reads: the ids, the times, the question, the counts.

## S399 (run ork-20261122-043418-2637, 2026-11-22)

- [ ] In a 200x40 terminal, open the Roadmap: the hint line starts `O slicer tui;`. At 100x30 and 80x24 the hint line does not show it (unchanged drop tier).
- [ ] In a 100x30 terminal, open the Roadmap, select the third item, press `O`; inside slicer's TUI resize the terminal to 80x24, then quit it normally: ork redraws at 80x24 with the cursor on the same item and no stale lines.
- [ ] In a 100x30 terminal, press `O` on the Roadmap, then quit slicer's TUI with ctrl+c: record whether the status line shows `slicer tui: exit status N` (and which N), and that ork stays responsive.

## S401 (run ork-20261122-081958-ba4a, 2026-11-25)

- [ ] In an 80x24 terminal, on the Roadmap press `?`, then `down` 3 times, `pgdown` until the end, `pgup` to the top, and `?` again: the text moves smoothly, the markers count right, nothing is cut mid-word, and the second `?` closes help. Repeat on the Overview and Waves views.

## S251 (run ork-20261125-015357-ca10, 2026-11-25)

- [ ] At 100x30 and 80x24, with a scratch project registered (no `.slicer/`, no `.adjudicate.json`), open the pane, run `slicer-init`, `relay-roles-init` and `adj-init` from it, and see each block fill in. Not against this repository.

## S233 (run ork-20261125-015129-4c21, 2026-11-25)

- [ ] After landing and a rebuild, the owner reads "ork ai instructions" once and says whether it matches how an agent should drive ork, and decides whether to install the skill in a project.

## S554 (run ork-20261125-175814-f2ae, 2026-11-25)

- [ ] In the next real reviewer round, open the reviewer's brief under the run's role files. You should see a `## Base overlays` section with one `go -C WORKTREE test -overlay ... ./DIR` command for each changed non-test Go file. Run one of them from your shell. It should fail (red) for the test the slice added, and `git -C WORKTREE status --porcelain` should be unchanged.

## S565 (run ork-20261125-182244-1153, 2026-11-25)

- [ ] Read the rendered UI brief. It should show `## Test run patterns` after `## CLI text renders`, with the one-test-per-command example. The implementer, reviewer and gate briefs should not show it.

## S564 (run ork-20261125-184829-ca71, 2026-11-25)

- [ ] In the next real reviewer round for a slice that adds a function tests call only directly, open the reviewer's brief under the run's role files. You should see a `## Untested call sites` section naming the function and its unreached call site. The run should not have paused for it.

## S531 (run ork-20261125-185405-f675, 2026-11-25)

- [ ] Read the TestScrollSweep table in internal/tui/scroll_sweep_test.go. It should name the help overlay on each tab view, the Roadmap row list, the launch confirm and the Roadmap item pane, and no scrollable view you know of in the launch harness is left out.

## S579 (run ork-20261125-203305-0dc5, 2026-11-25)

- [ ] Open a long item on the Roadmap at 80x24 and press pgdown until the end. Each page should start with the line that sat under the "+N more lines" marker on the page before. Press pgup back up the same way. Open the spec draft pane on a long draft and page it; it should behave the same.

## S586 (run ork-20261125-203302-a88e, 2026-11-25)

- [ ] Probe the real Claude Code matcher (not run by this draft). In a scratch git repo, start Claude Code with the allow rule Bash(git -C * show*) and ask it to run git -C /scratch commit --allow-empty -m show. If it runs without a prompt, the CLI's * spans the subcommand like ork's hook does. Then repeat with Bash(git -C /scratch show*): the commit command should prompt or be denied, and git -C /scratch show HEAD should run. Record the result on S586.

## S571 (run ork-20261125-203303-45c3, 2026-11-25)

- [ ] Read the rendered UI brief and the reviewer brief's ## Base overlays section. Each should say one test per command with go -C DIR test -run NAME PKG, with no | character in the -run text. Read internal/roles/prompts/gate.md and internal/roles/prompts/spec-draft.md; each should carry the same rule.

## S593 (run ork-20261125-211625-10ac, 2026-11-25)

- [ ] In the next reviewer round for a slice that changes a signature, open the reviewer's brief under the run's role files. The ## Base overlays section should show does not build: ... with the compiler error for the file whose revert cannot compile. That entry should have no go -C ... test -overlay command. The other files should keep their commands.

## S580 (run ork-20261125-204703-eec0, 2026-11-25)

- [ ] Run ork in a terminal of 80x10, open a project's Roadmap with several goals and press pgup on the first row. The Goals lines should scroll into view and +N lines above should count down to the Goals heading. Then press down: the cursor should reach the second row and its row should be on screen.

## S588 (run ork-20261125-222934-1f3d, 2026-11-25)

- [ ] Open the doc comment of TestScrollSweep in internal/tui/scroll_sweep_test.go. Each of decisions detail, questions detail, waves item pane and settings should be either a table row or a named Left out entry with a reason and a follow-up slice ID. No pane should be missing from both.

## S600 (run ork-20261125-222936-fc21, 2026-11-25)

- [ ] Run ork in a terminal of 80x10 and open a Roadmap with several goals. Press home twice: the Goals show, and the dim line under them reads +N more lines, cursor: S90 (the first row's ID). Press enter: that item opens. Press esc, then down: the cue is gone.

## S596 (run ork-20261125-222937-c7ce, 2026-11-25)

- [ ] In the next reviewer round for a slice where two changed Go files depend on each other's new fields, open the reviewer's brief under the run's role files. The ## Base overlays section should show does not build: ... for each single file. It should end with an All changed Go files at once entry holding one go -C ... test -overlay .../overlay-all.json ./PKG ... command. Run it from your shell. It should build, and git -C WORKTREE status --porcelain should be unchanged.

## S576 (run ork-20261125-222939-8d33, 2026-11-25)

- [ ] [AFTER LAND] The next time ork spec draft ork ID --json fails with report shape: ..., the error ends with [report kept in .../draft/spec-draft-failed-2.md], and that file holds what the role wrote, so you can see why no block was found.

## S589 (run ork-20261125-224829-7bd0, 2026-11-26)

- [ ] In the next real reviewer round of a Go project, open the reviewer's brief under the run's role files. You should see a ## Go module imports section listing every require path of the worktree's go.mod, for ork charm.land/bubbletea/v2, charm.land/bubbles/v2 and charm.land/lipgloss/v2. In a round of a project with no go.mod, the brief should have no such section.

## S598 (run ork-20261125-232714-f9a7, 2026-11-26)

- [ ] Start a reviewer round on a self-host daemon that ork daemon status reports as behind main, on a slice that changes a Go file. Open the reviewer brief under the run's role files. The ## Base overlays section should open with the "older than this slice's code" line, and the file entries should follow. After ork daemon restart --rebuild, the next round's section should not show that line.

## S592 (run ork-20261126-004139-f69b, 2026-11-26)

- [ ] In the next reviewer round for a slice that changes a Go file and a non-Go file, open the reviewer's brief under the run's role files. The ## Base overlays section should end with a paragraph saying other changed files are read with git -C WORKTREE show MERGEBASE:PATH and that git grep is not available. It should name no changed file, and the entry lines for the Go files should look as before.

## S584 (run ork-20261126-002418-89aa, 2026-11-26)

- [ ] On the next slice whose diff is only _test.go files under internal/tui, open the ui role's brief in the run directory. It should hold ## No renders expected and no "Produce the required renders" Done-when item. The ui report should say that no renders were expected.

## S569 (run ork-20261126-013618-22bf, 2026-11-26)

- [ ] In the next real reviewer round for a slice that removes a backticked command from a role prompt that docs/ still names, open the reviewer's brief under the run's role files. You should see a ## Stale doc references section listing each docs/...:LINE hit with the command name, and the gate's brief should hold the same section. The run should not have paused for it.

## S601 (run ork-20261127-131401-a265, 2026-11-27)

- [ ] Open a long record on Decisions at 80x24 and press pgdown to the end. Each page should start with the line that sat under the "+N more lines" marker on the page before. Press pgup back up the same way. Do the same in a Questions detail, a Waves item pane and the Settings pane (S on the Roadmap). In Settings, a page that starts inside a block shows that block's dim heading under the "+N lines above" marker and still starts at the next unseen row.

## S622 (run ork-20261127-141336-9ee9, 2026-11-27)

- [ ] In the next reviewer round for a slice that changes a non-test Go file with no test of its own, open the reviewer's brief under the run's role files. In ## Base overlays, that file's entry should end with "Passes in full with this file reverted: ..." after its command. An entry for a file whose revert fails a test should have no such sentence.
- [ ] In the next reviewer round for a slice whose only Go changes are _test.go files, open the reviewer's brief. ## Base overlays should hold a paragraph saying a base overlay cannot isolate the product change, and no go -C ... test -overlay command.

## S610 (run ork-20261127-141849-b10e, 2026-11-27)

- [ ] Read the new sentence in the denied-forms line of a read-only brief. It must name the $ anchor as denied and show -run NAME as the form to use.

## S634 (run ork-20261127-163048-8b5b, 2026-11-27)

- [ ] In the next reviewer round on a slice where one changed Go file adds a field or helper that another changed Go file uses (as in S615, check.go and brief.go), open the reviewer brief's ## Base overlays section.

## S594 (run ork-20261127-183633-38ab, 2026-11-27)

- [ ] In the next reviewer round on a slice where one changed Go file adds a struct field that a changed test file reads (as in S579, roadmap.go and matrix_test.go), open the reviewer brief's ## Base overlays section.

## S521 (run ork-20261127-183723-3908, 2026-11-27)

- [ ] Open an approval card whose gate reported Tests: relied on ork round results. The first line reads Gate PASS (round N)  Tests: relied on ork round results, with no 0 passed, 0 failed.

## S450 (run ork-20261127-194937-ac89, 2026-11-27)

- [ ] On the next slice whose diff is only internal/cli _test.go files and docs, open the ui role's brief in the run directory. It should hold ## No renders expected for CLI tests and docs and no "Produce the required renders" Done-when item. On the next slice that changes CLI output text, the UI brief should hold ## Renders are identical at every size, and the role should write one VIEW-80x24.txt for each view.

## S538 (run ork-20261127-194957-90f9, 2026-11-27)

- [ ] Open the UI pass brief in the next UI round. You should see a ## TUI renders section with the go test ./internal/tui ... -renders command and the fixture names. Open AGENTS.md and internal/roles/prompts/ui.md. You should see no overlay JSON recipe.

## S664 (run ork-20261128-035119-16e09e6b, 2026-11-28)

- [ ] In internal/engine/speccheck_test.go, the not a repository subtest holds a t.Setenv("GIT_CEILING_DIRECTORIES", ...) call. Deleting that line makes go test -run TestProjectPrefix ./internal/engine fail with project prefix outside a repository succeeded.

## S321 (run ork-20261129-172233-51fb6515, 2026-11-29)

- [ ] In the Waves screen with a project that has a slice item with no spec, tick it and an item with a spec, then press l. The no-spec item's row should read no slice spec; run slicer promote ID, never waits on 0 spec questions. The confirmation should end ID: no slice spec; run slicer promote ID.

## S325 (run ork-20261129-172237-02afc5a1, 2026-11-29)

- [ ] Run ork with an engine run that has finished a check, open its run pane with enter at 80x24, and look at the pane. You should see one dim line last check: COMMAND (ok, round N) or (red, round N), where it sits as you chose, with the command the same as ork status prints for that run.

## S323 (run ork-20261129-172309-2bd7b523, 2026-11-29)

- [ ] Read docs/guide.md near "Runs start as slots free". It should say a local-primary run keeps its pool slot through pauses and that only frontier-primary runs get the resume waits for a slot notice. Read the F5 table and line 24 of docs/slivering.md. They should say adapters exist but that no headless run had reached the server at S301's handoff.

## S286 (run ork-20261129-172232-31c0b332, 2026-11-29)

- [ ] [AFTER LAND] On a project whose slicer items carry release_target and wave, run ork wave start PROJECT --next. You should see the lowest unfinished wave of the first release target, only its items that fit one parallel set and the cap, a deferred: line for the rest, and the usual Start this wave? question.
- [ ] [AFTER LAND] Open the Waves tab and run ork status on that project. You should see a dim Target column (v1.2 w2) on the Waves screen and a release target: v1.2, planned wave 2 line under each run. A project with only pass data shows the pass as the target and no wave.

## S192 (run ork-20261129-193626-b857d664, 2026-11-29)

- [ ] On a project that has ork projects set P --vendor-env codex:VENDOR_CODEX_NETWORK=1, run ork projects list --json, ork projects show P --json and ork projects set P --vendor-env codex:X=2 --json. You should see "VENDOR_CODEX_NETWORK": "***" (the mask text you chose) and no real value in any of them. ls -l ~/.config/ork/projects.json should show -rw-------.

## S270 (run ork-20261129-193944-5b2280bf, 2026-11-29)

- [ ] Open the TUI on a project without adj and switch to the Decisions view. The tab shows the project name and then the hint line. Press S, then i: the chooser offers adj-init.

## S650 (run ork-20261129-203732-d3735786, 2026-11-29)

- [ ] In the next claude reviewer round, open the reviewer's brief under the run's role files. The ## Done when list should have an item after the "Run one plain command per call" item that tells the reviewer to search with the Grep tool and says git grep, rg and grep are denied. A codex reviewer's brief should not have it.

## S234 (run ork-20261129-193628-00949d6d, 2026-11-29)

- [ ] With "bell": false on one project in ~/.config/ork/projects.json and the TUI restarted, the owner sees a dim m at the right edge of that project's sidebar row at 100x30 and 80x24, the label is not cut off beyond one column, and no other row changed.
- [ ] ork doctor with a project pinned outside the accepted set shows the next step run  then one ork projects pin NAME --relay V per accepted version, joined by or, then , or  and the unpin command, each command in backticks.

## S252 (run ork-20261129-193630-b98a276e, 2026-11-29)

- [ ] Run ork in an 80x24 terminal with a run paused on a five-file landing conflict. The pane shows the reason wrapped, with no cut file name, and the reason does not name ork retry. It says to use git rm FILE for a file resolved by deleting it. ork status shows ork retry RUN once, on the next: line.
- [ ] Press ? on the Roadmap with an item pane open. The j/k and g/G line says it moves a pane line and goes to the pane top or bottom.
- [ ] With no vendor out, ork vendor prints "no vendor is out" and one line that says the end time is learned on a failure and that ork vendor out NAME --until TIME sets it.

## S674 (run ork-20261129-231515-259fe1ab, 2026-11-29)

- [ ] Read the printed waves-spec-check-120x40 text. Three rows should be ticked [x] with the notes spec ready, no slice spec; run slicer promote B and fix Check. The Waves hint line should still show l launch.

## S679 (run ork-20261129-231511-6c42dfdf, 2026-11-29)

- [ ] On a project with ork projects set P --vendor-env codex:VENDOR_CODEX_NETWORK=1, call the snapshot method for P, for example by opening the TUI and checking the raw wire call. You should see "VENDOR_CODEX_NETWORK": "***" and no 1 as a value. projects.json should still hold "1".

## S675 (run ork-20261129-231516-ace5b713, 2026-11-29)

- [ ] In the next reviewer round on a slice that adds a helper function to a changed _test.go file, open the reviewer's brief under the run's role files. The ## Base overlays section should list that helper by name, path:line and signature, beside the Test lines for the same package. A helper that the base file already had should not appear.

## S681 (run ork-20261129-235135-59d4f893, 2026-11-30)

- [ ] Run go -C /home/jon/code/squalor-xyz/ork test -run TestRenderCLIViews ./internal/cli -renders DIR -render-fixture projects-set,projects-set-refusals for a scratch DIR. In projects-set.txt you should see $ ork projects set demo --unset-vendor-env 'codex:K' followed by updated demo: vendor_env=codex:(no keys). In projects-set-refusals.txt you should see $ ork projects set demo --allow 'bogus=Read' (exit 1) followed by ork: permissions.bogus: unknown role "bogus" (roles: architect, gate, implementer, reviewer, spec-check, spec-draft, ui).

## S685 (run ork-20261130-000455-55751045, 2026-11-30)

- [ ] Run go -C /home/jon/code/squalor-xyz/ork test ./internal/tui -run TestRenderTUIViews -v -render-fixture pane-landing-conflict -render-print and read the printed pane-landing-conflict-80x24 text. You should see the open run pane titled Run engine and the conflict reason wrapped inside the pane. All five file names should be whole on their lines, and the worktree path and git rm FILE should be there. The hint line should show t retry, and no line should be wider than 80 columns.

## S688 (run ork-20261130-003411-ec9c07e5, 2026-11-30)

- [ ] Look at bell-muted-no-slicer-45x24 and bell-muted-no-slicer-42x24 from the render command. The muted no slicer and removed rows should still show their badge and the dim m before the rule, with the name cut short or gone, and no row should lose a letter of its badge at 45 columns.

## S690 (run ork-20261130-003414-fb009562, 2026-11-30)

- [ ] Read docs/design.md around lines 4248 and 4863. Both adj next steps should show run, then the backticked ork projects pin NAME --adj 1, then , or, then the backticked ork projects unpin NAME --adj, matching adjPinOrUnpin.

## S689 (run ork-20261130-003412-f2e240ed, 2026-11-30)

- [ ] In the status-engine and show renders (go -C /home/jon/code/squalor-xyz/ork test ./internal/cli -run TestRenderCLIViews -renders RENDERS_DIR), every next: line shows its command in backticks, like the file it: hints on the same screen.

## S702 (run ork-20261130-005646-f0093ece, 2026-11-30)

- [ ] In the next reviewer round on a slice that changes internal/engine/baseoverlay.go, open the reviewer's brief under the run's role files. The ## Base overlays section should open with the slice-change note, with or without the older-binary note above it.

## S695 (run ork-20261130-005643-8d40d0dc, 2026-11-30)

- [ ] [AFTER LAND] On a run paused at a rounds pause whose branch is behind main, run ork retry RUN --merge-main. git -C WORKTREE log --oneline -1 shows main's tip, git -C WORKTREE status still shows the implementer's uncommitted files, and ork status shows the run in checks or review, not a new implementer round.

## S699 (run ork-20261130-013817-7574823f, 2026-11-30)

- [ ] In the next real reviewer round of a slice that adds a Bash(BIN ...*) literal to a non-test Go file, open the reviewer's brief under the run's role files. You should see a ## Bash glob grants section that names the binary and lists its dangerous flags. The gate's brief should have no such section, and the run should not have paused for it.

## S707 (run ork-20261130-034541-4e2c1647, 2026-11-30)

- [ ] Run go -C /home/jon/code/squalor-xyz/ork test ./internal/tui -run TestRenderTUIViews -v -render-fixture pane-landing-conflict -render-print and read the printed pane-landing-conflict-80x24 text. You should see +2 more; together on one line, not +2 at the end of a line and more; at the start of the next. All five file names should still be whole, and no line should be wider than 80 columns.

## S733 (run ork-20261130-045525-81041dc5, 2026-11-30)

- [ ] The owner runs ork status with an unanswered owner finding. They should see the finding line, then an indented answer it: ork finding RUN N TEXT  line with real ids, and no mention of the TUI run pane.
- [ ] The owner runs ork finding RUN N accept on a finding with a recommended option. They should see the recorded answer message, and ork status should no longer list the finding.

## S743 (run ork-20261130-064046-87a352ea, 2026-11-30)

- [ ] Write the two views with the render command from docs/guide.md and -render-fixture spec-draft,spec-draft-apply. Open spec-draft.txt and spec-draft-apply.txt. Each step has a $ ork spec draft ... header. The refusal and usage steps show (exit 1) and (exit 2). You see the section text, the problem and owner-needed lines, and the N of M sections applied line.

## S727 (run ork-20261130-075016-95be2d3a, 2026-11-30)

- [ ] After the daemon is rebuilt, run ork stats ork --friction and look at the counts, minutes and drafts: the kinds you filed by hand on 2026-11-29 and 2026-11-30 should appear with their run ids, and a draft should read as a complete entry you could file or drop.

## S768 (run ork-20261130-172411-26c9d8c9, 2026-11-30)

- [ ] Open .scratch/S768/stats-friction.txt in the worktree. The first step shows the headline and the three tables aligned, then a drafts heading with a tool feedback: 1. ork | ... line, a key: line, a state: line and, when the draft has a place, a where: line. The second step shows only no friction recorded.

## S382 (run ork-20261201-132449-acee467b, 2026-12-01)

- [ ] Open the slice notes with slicer show S382. They should hold five first-turn input token counts: before the change, after it, and with the user instruction file, the project instruction file and MCP servers off one at a time.
- [ ] Run one size S slice with a Claude implementer and a UI pass. The implementer should finish without asking for a turned-off tool, and the UI pass report should name the design skills it loaded.

## S822 (run ork-20261202-173531-6f24b4e6, 2026-12-02)

- [ ] Open .scratch/S822/wait-wake.txt in the worktree. A blank line sits after the first tick and before the second, and the second tick lists r1 S1 paused.

## S783 (run ork-20261202-180041-b661b44e, 2026-12-02)

- [ ] On the next implementer or reviewer round whose branch adds a Bash glob grant for a command with no flag table, open that role's brief under the run's role files. The Bash glob grants section shows a Help from line naming the command and the command's short help under it, and the run did not pause for that section. The gate brief has no Bash glob grants section.

## S832 (run ork-20261202-205637-a1cc56f2, 2026-12-02)

- [ ] Open .scratch/S832/api.txt in the worktree. It has four $ ork api ... steps; the outline, sym and files views match their goldens, and the spec view ends with the Cited decisions lines.

## S847 (run ork-20261202-215745-433fbd19, 2026-12-02)

- [ ] Open .scratch/S847/spec-draft-apply.txt in the worktree. Steps 6 and 7 show the two slices as separate blocks, with the question indented under S1 QUESTION:.

## S816 (run ork-20261202-231614-281e387f, 2026-12-02)

- [ ] Open .scratch/S816/feedback.txt in the worktree. Step 1 shows filed S190 in slicer, possible duplicate of S41, S42 and possibly covered by done S12, S13 on three lines; steps 2 and 3 show the already-filed and asked lines.

## S839 (run ork-20261203-045711-02833c06, 2026-12-03)

- [ ] [AFTER LAND] After the daemon rebuild, run ork stats ork --report --html and open the printed page: done count, v1.2 ring and first-pass rate match slicer list --all and slicer relay-run stats.

## S859 (run ork-20261203-100016-7a18de19, 2026-12-03)

- [ ] [AFTER LAND] After the daemon rebuild, run ork stats ork --serve, open the printed URL, and start or stop a run: the page reloads on its own within a few seconds. Change one character of the token in the URL: the page is not found.

## S858 (run ork-20261203-081843-9b1749c8, 2026-12-03)

- [ ] Open .scratch/S858/stats-score.txt in the worktree. The two tables read clearly at 80 columns, the qwen row shows a dash for cost, and the empty step says no implementer attempts recorded.

## S1208 (run ork-20261205-005733-ba5a3b72, 2026-12-05)

- [ ] Open the page from ork dashboard --html --out DIR in a browser: it is in teal and gold on the dark ground with no blue, purple or red; clicking a project hides other projects' rows and bar parts and "Show all projects" brings them back; a header click sorts its table; after the 30-second refresh the filter and sort are unchanged.

## S1209 (run ork-20261205-015036-2d5d1827, 2026-12-05)

- [ ] On the page from ork dashboard --html --out DIR, switch the range to 7 d and All time, pick a project and a role, and sort by Cost: the rows and sums change to match, and the choice survives the 30-second refresh.

## S1210 (run ork-20261205-090122-db6e561c, 2026-12-05)

- [ ] On the page from ork dashboard --html --out DIR with real history, hover a day on each chart and read its values in the readout; drag the brush over one week and see all five charts narrow to it; pick a project and see the charts change; click Whole history.

## S1211 (run ork-20261205-093631-a9f1d157, 2026-12-05)

- [ ] On the page from ork dashboard --html --out DIR with real history, click a run with a fix round: its steps table and timeline show, the fix round and any gate retry are labelled, waits show between steps, and the detail is still open after the 30-second refresh.

## S1279 (run ork-20261205-100531-4827efc9, 2026-12-05)

- [ ] On the page from `ork dashboard --html --out DIR` with real history, drag a range on the brush, then click once on the brush: the charts keep the dragged range.

## S1278 (run ork-20261205-102101-8585febb, 2026-12-05)

- [ ] On the page from `ork dashboard --html --out DIR` with real history, Tab from the brush crosses each Trends chart in one stop, the arrow keys walk the days of a chart and the readout follows.

## S1280 (run ork-20261205-103636-9dc46f54, 2026-12-05)

- [ ] On the page from `ork dashboard --html --out DIR` with real history from two or more projects, each project's swatch has the same color in the Landings by hour legend and the Trends landings legend.

## S1281 (run ork-20261205-105706-6af763e6, 2026-12-05)

- [ ] On the page from `ork dashboard --html --out DIR` with a registered project that has no run history, click that project's filter: Trends says "No run history for PROJECT."; clear the filter and the charts return.

## S1071 (run ork-20261207-022137-5c2580cc, 2026-12-07)

- [ ] After landing and a daemon rebuild, look at the report of the first claude reviewer or gate whose brief lists a quoted joined -run command as runnable. It should name no denial of that command. A denial means the vendor CLI refuses what ork's matchers allow, and adj 1027 needs another look.

## S374 (run ork-20261207-051716-19b3012b, 2026-12-07)

- [ ] [AFTER LAND] `` On 2026-12-08 the orchestrator runs `ork vendor out grok --reason "accounts end 2026-12-09"` and `ork vendor` shows grok out with no end time.

## S1620 (run ork-20261209-190423-f3d7563f, 2026-12-09)

- [ ] the handoff-resume render shows one Project section per project with content, an idle line, a Notes list of 10 lines plus 2 more, and the held slice's options under it.

## S1203 (run ork-20261211-135537-4b1b1217, 2026-12-11)

- [ ] Open the live dashboard in a browser set to US Eastern: the Runs times, a run detail and the hour chart titles read in Eastern, and the detail says "Times in EST".

## S1763 (run ork-20261211-214726-4311d1ee, 2026-12-11)

- [ ] [AFTER LAND] ork projects set slicer-go --feedback-for slicer exits 0 and ork projects show slicer-go prints feedback_for with slicer.

## S1235 (run ork-20261211-232037-805e3fd7, 2026-12-12)

- [ ] Open the dashboard (`ork dashboard`); unsorted headers show a dim up-down arrow; click one and it shows ▲ in teal with no extra arrow.

## S1860 (run ork-20261213-063906-cf469bae, 2026-12-13)

- [ ] the UI pass's needs-you-muted-80x24.txt shows the muted project row ending in x.

## S1829 (run ork-20261213-065003-c55c0de5, 2026-12-13)

- [ ] run `sh scripts/install-node.sh` once on the host; `.tools/node/bin/node --version` prints v26.15.0, and the next round check log shows `TestDashboardTimesUseBrowserZone` run, not SKIP.

## S1879 (run ork-20261213-204336-4de732e5, 2026-12-13)

- [ ] the UI pass's approval-card-unrendered-80x24.txt shows two warning lines then +N more; see the gate brief.

## S1876 (run ork-20261214-050842-058a2d5f, 2026-12-14)

- [ ] the UI pass's approval-card-unrendered-80x24.txt shows +N step lines hidden on the Run header line, and no card line is lost.

## S1181 (run ork-20261217-124451-8dc7ac4b, 2026-12-17)

- [ ] With no unfinished slicer runs, the owner sets the slicer project's reviewer scripts to include tests/affected.py, keeping any script already listed. The project's settings then show it under reviewer_scripts.
- [ ] In the next slicer run that reaches a claude or claude-local reviewer or gate, the role's brief names the script command with `-I -B` and the worktree path. When the role runs it with the run and lines arguments, it is not denied and the script runs its tests. An import error or a missing-environment error means isolated mode does not work for this script.

## S2077 (run ork-20261217-155337-5332b72a, 2026-12-17)

- [ ] After landing and a daemon rebuild, start a run while main has another slice's uncommitted status change. A slicer check in the new worktree's project folder should report no stale renders.

## S2098 (run ork-20261220-051425-7c1c0bea, 2026-12-20)

- [ ] In a real registered project, accept one staged item from a terminal. One new commit with the slice is on origin, the main checkout is clean and level with it, and no temporary worktree remains. This also proves that the real slicer writes correctly in the temporary worktree, which the fake in the tests does not.

## S1443 (run ork-20261228-200444-caa4f485, 2026-12-28)

- [ ] Read the anchor sentence in the Done when list of a read-only brief. It should name the unquoted and double-quoted cases, and still recommend the plain test name.

## S2140 (run ork-20261229-145256-6a10d923, 2026-12-29)

- [ ] After landing and a daemon rebuild, run one claude-local round and read the project's usage report. The local-models table should show the row model and, under served, the id of the model the Studio actually ran, not "-". If the server only echoes the requested name, or codex-local's stream turns out to carry a model id, file a follow-up.

## S2100 (run ork-20261229-212116-33d4ec98, 2026-12-30)

- [ ] In a real registered project with a clean checkout, file one later finding with proposed scores. One new commit with the slice and its scores is on origin, the main checkout is clean and level with it, and no temporary worktree remains. This shows that the real slicer writes correctly in the temporary worktree, which the fake in the tests does not.

## S2226 (run ork-20261230-144700-6827dd94, 2026-12-30)

- [ ] After landing, the owner rebuilds the daemon and lets one cloud haiku implementer run finish on work large enough to pass 80,000 prompt tokens. The usage statistics for runs since that day show 0 haiku requests over 100,000 out of a non-zero total. The run's stream also shows that compaction happened, so the window value was honoured.
