# Changelog

## Unreleased

## v1.5.0 (2026-12-17)

- Daemon tests now wait up to 60 seconds for an expected event instead of 2 to 10 seconds, so a slow CI runner no longer fails them
- The spec check brief now has a section, Cited paths that do not exist, that lists each cited path that would make a slice launch refuse it (adj 1029), so a spec is fixed before the wave starts. The list uses the same path rules as the launch check. The spec check still runs when a path is missing.
- Files anchors moved lines now give the current range of a Python, JavaScript or C# symbol the bullet names.
- Tests: the cited-path api tests pass when the temp dir is a symlink, as on macOS.
- Spec-ahead commits each slice it drafts on main right after the draft is applied when wake_commit is on, so a later landing no longer pauses on that slice tracking files. With wake_commit off nothing is committed (adj 1296).
- The guide shows how to let a project reviewer and gate run its affected-test script, using ork projects set --reviewer-scripts with the slicer project as the example.
- Base overlays: when a test in a changed test file is named by the slice Failing tests, or its body differs from the base, the entry lists only the added, named and changed tests and says how many other tests it left out. A fixture revert lists its named and changed existing tests the same way (adj 1294).
- The queued-stop test TestStopQueuedRunMakesNoWrites no longer fails when a background handoff save reaches git rev-list between its two call counts. The test now turns the handoff save off, as TestHandoffNoteAddListDone does. The tool-call filter is unchanged, so any other tool call still fails the test.
- Tests: the blocker tests no longer change the process time zone, which raced with daemon goroutines under go test -race.
- A daemon test no longer fails when a read-only plan-parallel call lands while it counts tool calls.
- AGENTS.md Discovery now tells agents to search with the harness search tool first and to use shell rg only where the shell allows it. No permission list changed.
- Fixed a flaky test. TestFreshSessionsShareTheNinetyMinuteWatchdog no longer lets the fake clock jump trip the no-process-group deadline, and it checks that both fresh sessions of a local implementer round share one role record and one restart.
- Test fix: the slot-freed answer case without a stop now waits for its answer job to end instead of a 5-second state wait, so a slow CI machine no longer fails it on that wait.
- A retry of a run paused at its landing step now starts at once under a full cloud cap, because landing holds no cap slot (adj 760). Other paused runs still wait for a slot (adj 177).
- A landing whose push is refused because the upstream base branch moved now fetches, merges the upstream into the slice branch, renders, re-checks, fast-forwards the base branch and pushes again. It pauses only on a merge conflict, a red re-check or another failed step (S1989).
- Autopilot spec-ahead no longer redrafts the same slice on every pass when its draft asks an owner question and the project has no adj, or has file_answers off. The question is remembered in auto-asked.json and the slice is skipped as unanswered until an answer from ork spec draft leaves a draft with no question, or until the spec of the slice changes.
- ork auto holds owner questions until work stalls, lists blockers apart from held questions in ork status and ork wave tick, and sends one morning summary.
- Autopilot refill goes on to later planned waves and release targets until the free slots are filled, and ork auto status says why a slot stayed free.
- The vendor helper preflight also finds a helper beside the resolved vendor binary, so codex rounds no longer pause when codex-code-mode-host is not on PATH.
- ork api moved checks order only for non-blank lines whose text occurs once in the removed lines and once in the added lines, so a repeated line such as `}`, a blank line or the `)` of a new import block does not make a verbatim move report `order differs`; it also prints the order result before the unmatched lists so the line cap does not hide it.
- The spec check now holds a slice that has no Check, and the spec draft prompt keeps commands out of the acceptance line.
- Autopilot redrafts a slice whose draft question was decided. The next pass redrafts and spec-checks the slice with the decision, and no hand step is needed. A question that is still open or closed still skips the slice. A redraft that asks again files the new question under the next numbered key, `autopilot.ID-draft-2` and then `-3`, and each decided question is redrafted once.
- ork now reads slicer plan-parallel exit 2 with a plan on stdout as an empty plan, so the autopilot pass drafts unspecified slices instead of stopping on an error.
- ork now plans a matrix local implementer row only for a slice that fits a local run (size S, at most 3 Files paths, no internal/engine or internal/daemon path); other slices go to the next cloud row, and the plan note says why.
- The test suite now fails when daemon code runs a git pull, merge or checkout without taking the landing lock (S1932).
- ork auto status shows pass in progress since the pass start time for every project of a running autopilot pass that has no result from that pass yet, instead of no pass yet, and the mark goes when the project result is stored (adj 1271)
- ork dismiss now keeps a worktree with uncommitted changes, and its branch, unless --force, and says so.
- ork run and ork wave start with lineup flags no longer resume the stopped run of the item with its old lineup; they refuse and name ork retry RUN --implementer or ork dismiss RUN.
- The launch path check no longer refuses a slice over a backticked root-anchored pattern such as `/.tools/` or over a Files path marked (new) that the slice creates. Any other cited path that does not exist still refuses the launch.
- The gate of a fix round started by an owner change answer now gets the chosen option and fails a diff that does not make it.
- After each push ork makes that moves the origin branch and changes a file outside .slicer, the daemon watches the CI runs of the pushed commits for up to 30 minutes and files each failed run as an item with its failing log lines.
- With ork projects set NAME --auto-answer on, ork applies the recommended option to a question a role marks as routine, and ork show marks each answer as given by ork
- ork project set --spec-ahead-buffer N sets how many ready slices the autopilot keeps specced ahead (default 8).
- The autopilot pass approves runs whose gate passed, pulls before it pushes, and runs notify_command only when it files a question or fails.
- Add exit reason breakdowns to ork stats usage.
- ork stats --usage shows a local-model step (a vendor whose name ends in -local, such as claude-local or codex-local) at $0.00 instead of the cost the claude CLI reports for it; ork stats --score keeps local attempts out of the per-size cost median, so cloud scores do not change. Stored run records are not rewritten.
- Prune landed run temporary files and add ork prune for old final runs.
- The UI pass brief tests no longer spell out every CLI render fixture name, so adding a fixture no longer edits internal/engine/brief_test.go.
- Owner question options carry a [change] or [keep] tag; answering a finding with a change option starts a fix round before the run lands.
- The reviewer brief also finds the implementer Deviations when the report writes them as a numbered item or a bold label.
- The approval card shows at most two lines of output strings no render shows, then +N more; see the gate brief.
- The run pane says how many step lines the approval card hides when it leaves them no room.
- ork answer to a question raised while another role of the run still runs is now queued and applied when that role ends, instead of refused.
- The TUI sidebar marks a project muted with --mute with an x in the cue column, apart from the bell-off m.
- New CLI render fixture api-color, so the UI pass can render ork api color with hues, gray, --against contrast and a bad HEX.
- A later implementer round now gets the latest Tests counts an earlier round reported, labelled as earlier-round counts, so it need not rerun the baseline.
- New CLI render fixtures dismiss and retry-local-chain, so the UI pass can render the ork dismiss branch messages and the ork retry local-chain warning.
- The gate brief and the approval card now name output strings a diff adds to internal/cli that no UI-pass render shows.
- New CLI render fixtures settings, daemon-status, api-pyinspect and api-spec-no-decision-log, so the UI pass can render ork settings, ork daemon status, ork api pyinspect and the api spec no-decision-log line.
- scripts/install-node.sh installs a pinned Node LTS into .tools/node; ork puts it first on PATH for checks and roles, so node-gated tests run.
- The Unreached changes section names the changed lines inside a wider coverage range, and quotes the line when only one changed.
- The implementer, lead and part prompts say a refutation covers the whole slice; a step whose premise alone is false is skipped and named under Deviations.
- `ork api refs NAME --guards` prints the if, case, for and range conditions that enclose each use.
- The reviewer brief copies the Deviations of the implementer report into its own section, so the reviewer checks each one.
- Tool feedback: ork feedback consolidate P lists the groups of likely duplicate open tool-feedback slices, each with a proposed keeper, and changes nothing. ork feedback consolidate P --apply KEEPER confirms one group: its duplicates are retired through slicer, and KEEPER gets one note that lists them (S1823; adj 1159, 1226 to 1230).
- Tool feedback: an entry that repeats an open tool feedback slice of the same tool in other words is noted on that slice, with its run, role, project, item, proposal and evidence, and is neither filed nor asked. A feature entry gets the note too, with no adj question. Matching is by the stable filing key and a title word overlap of 0.5 or more (adj 1159, 1224, 1225).
- ork refile re-files local-only slices and adj asks under fresh IDs after an ID clash with origin; the wake_refile project setting, off by default, does it on a relay wake.
- The Base overlays section of a .NET slice now says that a .NET slice has no overlay or revert command, in place of the Go-only note, and keeps the base-version git show lines (adj 1223).
- Flag inner whitespace drift in reviewer and gate briefs as an advisory check.
- When main changes a slice Files section after a run worktree exists, ork copies it into the worktree slice before each role brief, so the brief lists the new Files. A Files edit made on the branch is kept.
- Local implementer prompt now says the report numbers are not part of the report and that the Owner needed heading is written as `## Owner needed` with no number.
- Design doc says a project names its tool venv or needs a network install in the Environment section of its AGENTS.md, and that ork adds no such note in the brief
- The Decision keys not found check no longer lists a renamed or deleted file as could not be read; its added lines are already in the diff, and other unreadable paths still give the notice.
- ork now renders stale slicer output itself before retrying a round whose only failure is stale renders.
- The reviewer and gate Diff base section now says that git diff against the base leaves out untracked new files, and names git status --short and ork api changed to find them.
- When a later owner answer changes a key that an earlier Owner decisions line or a cited adj record already answers, the brief marks the old line and the record superseded by the owner answer below, with the new answer, and labels the new answer current (adj 1207).
- Reviewer and gate briefs of a round after the first now list the check log lines that the round shares with the base round log, with timestamps and durations removed, so a test output setting that has no effect shows up for the reviewer to judge.
- An implementer report can name a Check line its sandbox blocked with a Test run: COMMAND line. ork runs a line that equals a Check row or a whole Check line it runs itself, outside the sandbox, and the result returns in the next fix round as a Test runs section. Other requests are named as not a Check row and are not run.
- The reviewer prompt gives one command that runs one existing .NET test by name, with the build-server and node-reuse settings, and says those settings are unverified against SocketException (13). It does not count as a revert check.
- Flag added Unicode format characters in reviewer and gate briefs.
- A round now checks that its vendor helper binary is on PATH before the vendor process starts. codex needs codex-code-mode-host, so a missing helper pauses the slice with a message that names the vendor and the binary, and Retry runs the check again. No failed codex process is launched.
- The Grep scope line in the read-only brief and docs/design.md now gives the glob `!**/{.slicer,decisions}/**` (at any depth), so a Grep over the worktree leaves out a nested project .slicer folder as well as the root one.
- Add ork api moved, a read-only check for refactor and move slices. It compares the removed and added lines of the branch diff and of its untracked files as exact multisets, lists unmatched lines as path:line with their text, reports whether moved lines keep their order, and prints at most 150 lines. Reviewer and gate briefs name it (S1803, adj 1195, adj 1196).
- ork api sym finds the positional parameters of a C# record as `Record.Param`, such as `BatchItem.RelativePath`, by bare name or with the record name. Text in C# comments and strings is not read as a record.
- A role brief in a monorepo run now has a "Check folder" section naming the project folder its slice Check commands resolve from; a brief for a project at the repository root is unchanged.
- Doc-only slices now get a Removed phrases section in the implementer and reviewer briefs. It lists each AGENTS.md, CLAUDE.md and docs/ line that still holds a phrase the slice removes, from a Removed phrases line in its spec (S1799, adj 1189-1192).
- ork api outline, sym and changed read C# files: types, constructors, methods and properties.
- A local implementer or part round that exits ok with no report and no worktree change is now an error exit that falls back to the next row, naming vendor, model, duration and session, instead of a report-shape retry and pause.
- ork run runs a sliver whose parent is missing or done as a standalone slice, with a plan warning, instead of refusing it.
- A cloud reviewer with the cmp, diff or cp glob grant is denied a .. operand and the diff flags that read an outside file.
- The cited-path check skips a missing path written inside a Go string literal in a code span, so test-case fixture paths no longer refuse a slice (adj 1148).
- A slice flagged tracking-only (slicer set ID --add-flag tracking-only) runs its checks and review when its round changed only tracking files, instead of being sent back as an empty round.
- ork has an exact-argument allowlist entry builder: the entry matches the full argv, flags included, so later slices can allow a read-only form of a write-capable command.
- A running spec-ahead (ork wave spec-ahead and autopilot) holds one global_cap slot; when the cap is full it skips the tick.
- ork settings show KEY prints one setting value (ork settings show global-cap prints 2), and ork settings increase|decrease --global-cap N or --daemon-idle-minutes N steps an integer setting and prints the new value.
- ork runs a Check line test -z "$(gofmt -l DIRS)" itself, as gofmt -l DIRS that must print nothing.
- The dashboard-html and dashboard-live render fixtures name dashboard.js instead of inlining it, so they fit the 64 KiB render cap.
- ork daemon restart no longer refuses because of a run that only waits for the daemon rebuild; the new daemon resumes it.
- ork daemon restart --drain starts the rebuild drain on demand: no new role starts, running roles finish, then the daemon rebuilds and restarts.
- ork projects set --feedback-for routes the tool feedback of a tool to another project, so slicer feedback can go to slicer-go.
- ork wave tick prints one read-only tick report with the next actions as data.
- ork ai hook --install adds a SessionStart hook that prints ork wave tick.
- ork ai tick prints the orchestrator tick guide; ork ai skill --install also installs it as the ork-tick skill.
- Tests: the pull-before-filing stderr test runs serially and counts only the warning lines for its own checkout, so a warning from a parallel test no longer fails it (S1755).
- The TUI stop refusal for a stopped run puts ork dismiss RUN on its own line.
- design.md names the run.dismiss message for a kept unmerged branch; state.md retry wording fixed.
- Role briefs judge Check rows from the project folder in a subfolder project.
- design.md, state.md and tui.md describe dismiss removing the worktree and branch.
- The TUI stopped-run hint says that ork dismiss removes the worktree.
- A reviewer whose branch adds a git worktree remove sees every code path that admits a run into the same worktree.
- A role round that reports no process group within 2 minutes is treated as died: ork reruns it once, then pauses (adj 1137).
- A refuted claim no longer retires the slice when the owner answered the review question or the reviewer reported a fix finding.
- ork dismiss removes the stopped run worktree and branch, and ork retry takes --implementer to change the implementer chain.
- The spec check flags a slice that edits the run record but leaves docs/state.md out of Files.
- The reviewer brief keeps its slicer check section when the check log is over 64 KiB.
- Unreached changes names an older test that calls the function holding a listed range.
- Engine test helper docs: the sliceWith comment now says a runnable Check row such as slicer check runs as a real command in the worktree, so a test needs a stub on PATH and the git routes of the slice-check step. Test comment only.
- ork answer names the role that still runs when a question cannot be answered yet, and ork status says the answer is taken once it ends.
- Test fakes are written under the fork lock and renamed into place, so a parallel test no longer sees text file busy.
- A red slice check at landing is run once more before it blocks the landing, so a one-off failure no longer costs a fix round.
- A local role that is asked to rewrite its report for shape gets a fill-in report skeleton.
- A codex or codex-local round that does not exit ok keeps an exit log, and its reason names the failed turn message or the exit code.
- ork show prints the reason the approval hook gave for each shown denied call.
- Engine tests: merged the resumed-brief, launch-tracking, shape-retry, free-text, fresh-session and unreadable-status scenario families into tables and dropped duplicate scenarios. No production change.
- Tests: the tui tests drop view text checks that the golden files already pin.
- Tests: the base-overlay generator tests in internal/engine/baseoverlay_test.go are grouped into tables with one subtest per old test, and four tests whose checks another test already makes are removed. No product code changed.
- Test cleanup: the projects set tests in the cli and daemon packages no longer repeat each other. Cli tests that only checked a result the daemon decides were dropped, while the cli tests of flag parsing stay. The on/off, bad-value and field-validation cases were merged into tables with every case kept as a subtest. Coverage of both packages is unchanged.
- Tests: merged the per-role brief phrase tests in internal/engine/brief_test.go into tables (temp-dir grant, renders dir, read-only shell rules, run pipe, resumed brief, local implementer, check-command warnings, helpers phrases); every case still runs as a subtest and engine coverage holds at 93.4%.
- docs/guide.md says that ork auto pass ends with no pass ran when the daemon refuses the pass or cannot be reached.
- A run whose implementer finds the slice refuted, with no code change, and whose reviewer agrees retires the slice with the reviewer reason instead of looping on empty rounds.
- Base overlays run the automatic revert pass with the -count the Check uses, up to 20, so a race test is not reported as passing in full.
- A reviewer or gate brief shows ork slicer check result for the run item only, and does not ask the role to rerun slicer check.
- ork notices a role whose process died mid-round, reruns the round once, and pauses if it dies again.
- The Base bodies API kept line of Base overlays names the new functions that keep their branch body, so a test that calls only them is not read as covered.
- A Check row in a subfolder project may use ../ paths that stay inside the worktree.
- ork api spec in a project without a decision log no longer counts a Go code name such as watch.touch as a cited key.
- The spec check flags a Check row that runs TestRenderCLIViews or TestRenderTUIViews with no -renders flag, since that test then checks nothing.
- ork status says a queued run waits for the daemon rebuild while a restart is pending.
- Tests cover the autopilot refill when a plan, a wave or one wave item is refused.
- Out of scope warning resolves the project prefix of Files paths, so a project in a repository subfolder no longer lists its own listed files as out of scope
- ork grants and copies into cited/ a reference file that a slice names in plain prose in its Why, as it already does for a backticked path; a prose path that does not exist is ignored and never refuses a launch
- Base overlays mark a changed Go file inconclusive when its package tests run `go build`, `go run` or `go install` themselves, because that inner build ignores `-overlay`; such an entry gets an Inconclusive line, and other entries are unchanged.
- A Claude role environment now names GOMODCACHE and GOCACHE explicitly, so the allowed HOME-prefixed go run form reuses the real module and build caches instead of downloading modules and rebuilding. Values already set are kept.
- The spec check flags a backticked path that is neither in the checkout nor an absolute or ../ path.
- CLI render fixtures show ork handoff output on approval cards: handoff-resume shows a two-line question and a vendor out, and handoff-save shows the three paths one save prints.
- A spec draft no longer fails when main moves by tracking commits only, and it redrafts once when main moves otherwise.
- A claude-local round that ends on a stream stall (No data arrived) is retried once in a fresh session, as a connection failure is, also when its only denials are from the ork approval hook.
- The API-kept base overlay intro warns that a test replacing a seam can fail there only because the base never calls it.
- A CLI render fixture writes the dashboard run detail, its Steps table and Timeline, as text.
- On claude-local, a read-only command or pipe without a bounded head is denied with a reason that says to pipe it through head -n N within the Read cap, instead of asking the owner.
- ork wave start and ork run no longer hold a slice with 0 open spec questions; it goes ahead.
- The spec check flags an Implement step that says proposed when any sentence of the step cites a decided record.
- The Command reply sequences advisory also lists test files outside Files that call a helper whose fixed reply sequence answers a command the slice names.
- The base overlay intro tells the reviewer to rerun with -v a fake-subprocess test that passes in well under a millisecond.
- The read-only brief says a Grep glob such as *.md replaces the .slicer and decisions exclusion, so such a Grep needs a path.
- The dashboard Roles and models panel hides its table header when no row matches the filters.
- The dashboard Usage by vendor and model table prints tokens with thousands separators, like the Roles and models table.
- The spec-check brief flags a run file a slice serves through runReport or ReadReport whose suffix ReadReport refuses.
- Base overlays list a file new in the slice first, so its own revert and added tests lead the section.
- The spec-check Command reply sequences list no longer reports a go test or go vet command from Implement.
- A reviewer may run cmp or diff from a run reference copy to a worktree file, to check an embedded copy byte for byte.
- Dashboard table headers show a muted up-down arrow until sorted, so they read as sortable before the first click.
- The implementer prompt warns that an edit tool may turn a backslash-u escape into its character, and says to build the literal text by concatenation.
- New ork api color HEX... [--against HEX] prints the HSL hue of hex colors and their WCAG contrast ratio, so a read-only role can check a color spec.
- The spec-check brief lists test files outside the Files list of a slice that assert on template text the slice changes.
- When an API-kept base overlay does not build, the reviewer brief says how to check the new behavior by hand.
- ork projects set NAME --mute on|off hides the open asks of a project from ork status, which shows NAME (muted), and from the TUI Needs you list; the asks stay open.
- The dashboard script shows run times and the Landings by hour chart in the time zone of the viewing browser.
- The CLI render fixtures dashboard-partial-text and dashboard-empty-text show the dashboard page with no daemon and with no runs, as text, for the UI pass.
- ork api pyinspect lets a role read the signature, doc or source of a Python standard library name.
- The rename test for the decision-key, proposed-text and friction-event checks now covers all three, so a renamed doc gives no unreadable-path notice. Test only; no behavior change.
- The UI pass brief says the TUI views are unchanged when a slice diff changes no TUI render code or golden file, comments aside and compared token by token, and it still asks for the renders (adj 1290).
- The spec check lists lines that commits added after a spec was written and that hold a string the slice rewrites.
- Files resolution warns about a new testdata file in a directory that a generator test lists.
- The spec check brief lists under Reference paths not found a bare Python file name that a slice says to Port, when neither the checkout nor a path the slice cites reaches that file. The role gets no new read access (adj 1285).
- The spec draft and spec check prompts now require an external-checkout Check to print the line touches N of M files, where N counts the checkout files its test reads and M counts the files of that kind the checkout holds. The reviewer reports that line, or writes touches unknown when neither its brief nor its own run shows it (adj 1283).
- The spec-check brief lists unlisted tests that count calls to a git command the slice names, under Command call counts.
- Files anchors moved lines now give the current range of a list item the bullet names, such as the S814 item.
- A round check command that exits 2 and asks for the project check command now runs that command, and its result decides the round.
- The spec check flags a docs step that inserts a bare line inside a paragraph, when the project forbids it, and rewords the step to extend a line or add a new paragraph.
- The spec-check brief no longer lists a Go call such as PinGitC(list, "/w") under Absolute paths in commands.
- Command reply sequences in the spec-check brief name the routed argv each test matches, and say when it matches by prefix.
- Reviewer and gate briefs list a ported Go regexp that drops a literal character of its cited Python source.
- The brief says when a Files path is not Go or Markdown, so its anchors get line counts only and the role re-finds symbols with ork api outline or rg.
- The `ork api outline`, `sym` and `refs` commands read the files and directories a slice cites outside the worktree, which a Claude round names in `ORK_CITED_PATHS`. Every other outside path is still refused (adj 1273).
- ParseSpecCheck accepts Finding: lines ahead of a slice first Question: block, as it already did between and after the blocks, so a spec check report is no longer refused for that order. The spec check prompt and both retry nudges say that Finding: lines may come before, between or after the question blocks.
- A spec check may run git --version.
- A claude or claude-local reviewer or gate may now run its own Python script from its process temp dir in isolated mode, `python3 -I TMPDIR/SCRIPT.py ARGS`. Its arguments may name the refs dir of the run and the paths the slice cites. A script path with a `..` is refused, and a cloud role gets a matching deny rule. No other role gets this grant. The owner accepted the residual risk that the script is arbitrary code.
- The spec-check brief no longer lists fixed reply sequences for a go test -update command, which only rewrites goldens.
- A project can name scripts with ork projects set --reviewer-scripts, and its Claude reviewer and gate may then run each one with python3 -I -B.
- A spec check may run slicer refs ID, plain or with --root, on each slice it checks; --fix stays denied.
- Allow an implementer or part to run the exact python3 command of each Check line whose script the base commit holds, for that run only (adj 1246). A script the slice creates gets no grant, and no other python3 form is allowed.
- Read, Grep and Glob from a hooked Claude role now reach the directory of a cited file, the same one --add-dir already grants, so a sibling of a cited file can be read. Edit and Write there stay denied, and Bash gains no new path (adj 1243).
- The spec check, spec draft and carve briefs now name the paths a slice cites outside the project root, so the role no longer has to choose between the brief and the grant. A Claude row gets a read-only grant and any other vendor gets copies in its temp directory. A missing cited path does not stop these roles.
- The spec check, spec draft and carve prompts no longer say the role may write scratch files in its temp directory.

## v1.4.0 (2026-12-10)

- CI: a nightly macOS workflow (`.github/workflows/macos-nightly.yml`) runs go test -race, go vet and the gofmt check on macos-latest every day and on demand (adj 1120).
- Tests: run the internal/engine tests in parallel (git identity set once in TestMain, fake CLIs find their routes beside the link, fixture helpers call t.Parallel), so the package takes about 115 s under -race instead of 279 s.
- Fixed: overlay Replace keys now name the worktree file by its symlink-resolved path, so a reverted file that does not build is reported as such on macOS, where the temp directory is under the /var link.
- Tests: each roles prompt is pinned by a whole-text golden in internal/roles/testdata/golden (go test ./internal/roles -update rewrites them), and the 64 prompt phrase tests are cut.
- Tests: the daemon run-plan tests share one rig-setup helper, the gate-chain cases are one table test, and three run-start tests that only repeated engine and daemon Check-warning tests are removed.
- Tests: merged near-duplicate tests in codemap, docscheck, registry and agent/claude into table tests; every case kept as a subtest.
- Tests: cut one daemon run-start refusal test that re-checks an engine Check-entry rule, and merge four near-duplicate daemon tests into table tests.
- Tests: nine groups of near-duplicate engine tests are merged into table tests, one subtest per old test name; no assertion changes.
- Tests: merged near-duplicate engine brief tests into tables and cut two phrase tests and one absence test that TestCloudImplementerByteBaseline already pins; no production change.
- Fixed flaky daemon tests (TestRecoverySkipsBadRuns, TestNoOwnerActionStartsWhileAnAnswerIsBeingFiled, TestWaitingAnswerFilingOutlivesTheRequest) that raced under go test -race with a background handoff save: each test now joins the save before it swaps os.Stderr or the run manager adj client.
- Tests only: one usage golden (testdata/golden/usage.txt) replaces 17 cli tests that each checked one phrase of the usage text, and ten render fixture tests are merged into three table tests.
- Tests: removed one tui help test that a golden already pins and merged three pairs of near-duplicate tui tests into table tests, with no change to behavior.
- Add the test-keep rule (adj 1116) to AGENTS.md and the reviewer role prompt: add a test only when no test at another level already verifies the behavior, and the reviewer flags a duplicate new test.
- The Checks failed block of a fix round drops a missing-test line for a test the Failing tests section no longer names.
- Fixed the CI-red test TestSpecCheckFlagsABareOrkCheckLine, which passed only when ork was installed on PATH; it now puts a fake ork on PATH and is hermetic.
- ork auto pass says no pass ran when the daemon refuses the pass or cannot be reached.
- ork auto pass no longer runs a pass while the daemon stops; the call says the daemon is stopping.
- A failed pull before filing is not retried for a minute, so a wake that files many findings warns once.
- Base overlays say when a file entry full package run took a minute or more, and point to -run NAME.
- Tests cover an ork auto pass client that leaves: the pass still finishes, and a queued request is dropped.
- ork auto pass says on stderr which pass it is running before the daemon replies.
- ork projects show labels the check command problems row check_command, since it lists syntax and missing-file problems as well as missing tools.
- A slice Check row whose command could not start pauses with (not found), not (exit 127).
- ork projects show no longer says check_tools found when the daemon reported no PATH or the project has no check command.
- Implementer and reviewer briefs list the docs lines that cite a superseded decision the slice cites, or a slice in its refs, so stale sentences are found.
- Briefs say ork api outline reads only Go, JavaScript, Python and Markdown files.
- ork projects add configures the slicer merge drivers itself, and a landing that merges the base renders inside the merge commit instead of adding a separate render commit.
- ork auto pass [PROJECT] runs one autopilot pass now, for every project on the autopilot or for the named project even when it is off, and prints the auto status.
- ork pulls the main checkout (fast-forward only) before it files a slice, so a slice filed on another PC is seen first; a failed pull is kept as a warning and the filing goes on.
- Slice Check rows now run and are validated from the project folder inside the worktree, and only a backticked span that starts a row runs; the spec check warns on a later span that looks like a command.
- A check that cannot find its tool (exit 127) now pauses and names the tool and the daemon PATH instead of spending a round; ork status and ork projects show show the daemon PATH, and a daemon started on demand keeps the PATH of the last ork daemon restart.
- Landing no longer pauses when main moved the slice JSON to done/ while the branch edited it: the tracking commit takes the done/ copy and ork merges the branch edit into it; a modify/delete pause now says how to stage the deletion.
- A pending daemon rebuild holds role starts from the start of the drain, before the build, and admits no new or queued run until the daemon has restarted; queued runs then start in their old order.
- A codex-local role never resumes a session; its implementer and part rounds start from the S1244 handoff, and each round records its end-of-turn context as context_tokens (adj 1094, adj 1095).
- ork api spec looks up no adj key in a project with no .adjudicate.json, and says so in one line.
- ork projects show prints the auto switch in the projects.json block.
- The spec check flags a new CLI render fixture whose slice does not list internal/engine/clifixtures.go in Files.
- ork handoff note add, list and done keep session notes per project; each handoff save shows the 10 newest, the options of the adj ask linked to a held slice, and no empty subsections or idle project sections (adj 1080, 1081, 1082).
- ork auto: each autopilot pass drafts specs when fewer than 8 slices are ready and rebuilds the dashboard publish pages, inside the daemon; a session still publishes them.
- ork auto: each autopilot pass retries once a run stopped or paused by an infra error, and a run stopped on a rate limit or out of credits once its vendor is back, within the caps (adj 1086).
- ork auto: each autopilot pass starts the next planned wave slices that the spec check finds ready, within the free cloud and local slots; a spec question is filed in adj and that slice is skipped.
- The spec check no longer reads http.MethodGet and other package-qualified Method names as new daemon wire methods.
- ork api outline DIR now outlines each Go, JavaScript, Python or Markdown file directly in DIR.
- ork stats --usage prints - and not ~- for a chain with no mid-sliver cost.
- The spec check flags a slice that adds a daemon Method constant without internal/engine/citekeys.go in its Files.
- The Sliver chain brief section shows each earlier sliver with its slicer status, so a sliver that is not done is not called committed.
- The spec check now shows Finding lines written under a slice that also has an owner question.
- The approval card names an implementer move to the next row after two gate FAILs on one row as `role switched: implementer FROM to TO (gate FAIL twice)`, with FROM and TO as vendor, model and effort.
- ork auto on|off|status: projects on the autopilot allowlist get a daemon pass every 10 minutes that commits tracking, pushes and saves the handoff.
- Copy the files a slice cites outside the worktree into the role temp dir and name the copies in the brief, for every vendor (adj 1079).
- A sliver chain now runs only the code checks on each sliver and one review and one gate on the combined diff; ork run --review-each-sliver keeps the old per-sliver review (adj 1064, adj 1066).
- `ork dashboard publish` builds the static all-projects page and the relay report of each project with an artifact slug, and lists them in `publish.json`. Set the slugs with `ork settings set --dashboard-artifact SLUG` and `ork projects set NAME --report-artifact SLUG`.
- ork spec draft now refuses a Check that opens with a command, a Files item with no backticked path and a Failing tests section with no test name, and its JSON scores the current spec with the same checks (S1588).
- ork stats --usage now counts sliver chains and their mid-sliver review and gate steps, and the spec checks recorded in the slicer ledger (S1587).
- A gate after a fix round runs on the matrix row a Fix-round gate row rule names (sonnet low for ork), then on the Gate rows (adj 1052).
- ork handoff save writes a snapshot of runs, worktrees, caps, vendor outs, open asks and the ready queue, and ork handoff resume prints it; the daemon saves it on every run state change (adj 1061).
- The spec check flags a Check line that runs bare ork in a checkout with cmd/ork, and names the go -C DIR run ./cmd/ork form.
- A red-check brief leaves out the slicer check warnings and gives their count, so the failure stays in view.
- The gate brief keeps the Deferred tracking problems section when the slice has its own Check rows.
- A landed run now frees its role temp directories and refs copies at the next retention pass; its record stays for the 8-day dashboard window (S1568, adj 1056).
- The 7-day landing grid of the dashboard no longer draws the hours outside its 168-hour window.
- A check command with quotes or a substitution is no longer listed as an allowed form; the implementer brief names its parts to run one at a time (adj 1096).
- The relay report counts a spec check as failed only once it has ended with an outcome other than pass, so a running check no longer shows as failed (S1563).
- A report-shape retry no longer tells a role to keep its owner question as it was when the brief also lists the owner answers given to other roles.
- The round check is red when a Go test the slice names in Failing tests is not declared in the worktree.
- A slice check row that repeats a green project check on the same tree, such as go test ./... at the gate and at landing, reuses that result instead of running the suite again (S1555).
- ork stats --usage and ork stats --score read each role report from its file, so fix rounds with no fix finding, the findings per role and the score count real findings (S1554).
- The implementer brief names a missing changelog entry and its slicer changelog add command, so a forgotten entry no longer costs a fix round at the gate (S1553).
- A clean first round passes the gate in code with no model call; the card, the ledger and ork stats --usage show it as an ork in-code gate (S1552).
- ork show RUN NAME accepts a report name without its .md suffix.
- Cited decisions lists every number in a list such as adj 926, 946, 947 or adj 960 and 961.
- On a phone the dashboard Runs table keeps its Project column, so the same slice in two projects can be told apart (adj 1047).
- The local-implementer carve now states each sliver effort and files the slivers only when every one is effort 1 (rule u6); otherwise the spec check holds the slice for a cloud implementer (adj 1087).
- The UI pass gets dashboard-text-400 and report-text-400: the dashboard and relay report pages as text at 400 px, with estimated column widths and a flag on each cell that would break inside a word or overflow (S1539, adj 1057).
- ork api outline reads a JavaScript file and lists its named functions.
- On a phone the static bar charts hide totals and week labels that would overlap at the larger text.
- On a phone the dashboard day table hides Tokens and Cost, and its dates and the role names of Roles and models no longer break inside a word.
- An automatic vendor-out mark lasts the vendor out minutes: 120 for codex and 60 for the others by default, set with ork settings set --vendor-out-minutes VENDOR=N.
- Two gate FAILs on one implementer row now move the next round to the next cloud row of the lineup; the run stops at the second FAIL on the last row instead of the third FAIL in total (S1530, adj 1058, adj 1059).
- The relay report shows spec-check churn: spec checks per day split into first checks and re-checks, and the slices checked most, from the slicer relay-run ledger (adj 1034).
- The all-projects dashboard shows landings per hour over the last 7 days as a day-by-hour grid, with landings a day and an hour and the busiest hour (adj 1034). ork now also keeps every finished run updated in the last 8 days, beside the latest 100 (adj 1050).
- The relay report draws a 14-day burndown of the target release (open slices at the end of each day), counted from slicer log (adj 1034).
- ork status data carries the cloud and local slots in use, and the all-projects dashboard shows them against the global cap and the local pool as meters (adj 1034).
- Both dashboard pages draw vendor failure windows of the last 24 hours as a strip per vendor, out-of-credits windows hatched, above the vendor table.
- The relay report page draws runs per day, rounds per run, the local trial and fallback paths as charts, with no script.
- On a phone-width screen the dashboard pages hide secondary table columns, tighten padding and draw chart labels large enough to read.
- The relay report page uses the squalor palette, font and label like the all-projects page, both dashboard pages show the ork mark beside the label (adj 945, adj 1035), and the relay report drops the stale S916 models line.
- The relay report page no longer embeds a copy of its rows (relay-report.json holds them), the What is left section shows counts by state and the first 10 slices, and ork dashboard --project NAME --html --static writes a page with no script or refresh (adj 1033).
- The static dashboard page (--html --static) draws landings, role steps and failed steps per day for the last 14 days as small SVG charts, with no script.
- ork dashboard --html --static writes a small all-projects page with no script, no embedded data and no refresh, for copies published to a phone (adj 1033).
- A Files note that names several Go symbols in backticks now resolves every one of them, in the moved-anchors section as well as in Files changed after the spec.
- Claude roles can now read the paths outside the worktree that a slice cites, read-only, and run its env-prefixed Check lines in-round; a cited path that does not exist fails the launch (adj 1029).
- The spec-check section Files changed after the spec lists only commits that touch the passages a Files entry names, or a path newest five with a count, with short subjects, instead of every commit.
- A go test Check line whose -run pattern runs no matching test or subtest is now red, instead of passing on exit 0.
- claude-local roles get CLAUDE_STREAM_IDLE_TIMEOUT_MS=1800000 (30 minutes) instead of Claude Code default 5 minutes, so a slow first token on a busy local server no longer ends the round.
- ork wave spec-ahead counts only the slices a wave can place toward its buffer, so slices with no Files no longer make the buffer look full.
- A read-only Claude architect may copy worktree files into its own temp directory with the pinned cp grant, as the reviewer and gate do, so it can run go test -overlay probes (adj 1025).
- An implementer round that leaves no change outside tracking files goes back to the implementer without a check, review or gate.
- docs/guide.md and the docs/design.md projects set synopsis list --ref-bundle, and the guide names every flag allowed while runs are unfinished.
- A projects-show CLI render fixture and a projects-set step with --env-line and --ref-bundle let a UI pass show the list rows and summary words.
- ork records the worktree as a git tree at the start of each implementer fix round, and the reviewer and gate get Fix round overlays that revert only that round change, so a new fix-round test can be shown red without reverting earlier rounds (adj 1015).
- ork projects set NAME --ref-bundle PATH names reference files that ork copies read-only into every run refs dir at launch, beside any copies staged by hand (adj 1014).
- The TUI rebuild render fixtures also write a render at the widest width where the rebuild notice is cut, so the UI pass sees the short form without guessing a size.
- An implementer of a Go project may run its CLI with go run ./cmd/NAME, with HOME and the XDG config and state dirs set to its own temp dir.
- The Unreached changes section of the reviewer brief also runs the tests a slice changed, not only the ones it added, so a line only a changed test reaches is no longer listed as unreached.
- A Claude round that fails with only ork approval-hook denials is classified by its result (for example the API timeout) instead of permission denied, so a claude-local round no longer falls back to cloud because of ork corrective denials.
- The spec check no longer lists a git diff whose revision is a command substitution, such as $(git merge-base main HEAD), as a two-dot diff.
- claude-local roles get API_TIMEOUT_MS=1800000 (30 minutes) instead of Claude Code default 10 minutes, and the shared local pool holds two runs instead of four.
- A slice may list write forms with their expected decision in an optional Not covered section; the reviewer and gate checklists then get one Probe row per bullet (adj 1005).
- Rewrapped the **Drain.** item in `docs/design.md` to lines of at most 80 columns; no wording or behaviour changed.
- The rebuild hold doc comments in `internal/daemon/runs.go` and `internal/engine/hold.go` now say that no spec check role waits at the hold (S1365; adj 997). Comment-only; no behaviour change.
- The TUI render fixture rebuild-released and the CLI render fixture status-rebuild-released show the daemon rebuild line after the drain hold limit (rebuild pending: hold released; restarts when no role runs).
- The spec draft and spec check briefs name the chosen option of each decided record in their Cited decisions lines, so a spec role need not run adj check to learn it.
- The Proposed text cites decided check no longer flags a record that a step only quotes to locate existing text (the paragraph that starts with a quoted opening, or a marker the step removes), or a line that says No *Proposed* marker.
- The api CLI render fixture now shows ork api config: a string, a list, the --json form and a refused key.
- A claude-local Edit whose old_string carries one extra leading tab per line (copied from the Read line prefix) is denied at once with the fix, and the local system prompt says the Read tab is not part of the file and that ork api is a Bash command.
- A daemon rebuild no longer holds spec checks (so the spec lock and ork tracking commit stay free), and it releases its hold on role starts after 20 minutes; the daemon then restarts at the first moment no role runs.
- A claude-local Bash call that writes a file from the shell (sed -i, a redirect, tee, python -c) or reads the home directory is denied at once with a corrective reason instead of waiting for an owner answer.
- ork answer on a busy run with no waiting permission call now says so and names the last call: its number, how it ended and how long ago.
- When uncommitted changes in a reused worktree block setup, the pause now suggests git stash push or git restore, not a commit that would stop the branch fast-forwarding to main.
- A claude-local Bash call that pipes read-only commands (head, tail, cat, grep, wc, sort, uniq, cut, git diff/log/show/status, ork api) inside the worktree and ends in a bounded head, tail or wc is allowed at once instead of waiting for an owner answer.
- Brief lint test: the grant sites are cited by symbol, and a test checks that they still exist.
- ork api outline takes --match more than once and keeps items that match any of the texts; every brief says --match is plain text, so a role does not write --match a|b|c.
- A retried or resumed first implementer round no longer tells the role to run slicer start when an earlier attempt already started the slice.
- Role tool feedback about a harness tool (Bash, Read, Edit, Write, Grep, Glob, adj, the sandbox or the allowlist) is filed in the ork project, not in the project of the run (adj 1016).
- TestPartsRunInParallelOnlyWhenFilesAreDisjoint no longer depends on sleep timing: parts that may overlap wait for each other before they end.
- Fix a data race in the daemon tests: the status and snapshot run-list error tests wait for background cache reads before they restore os.Stderr.
- The spec check brief lists each git diff A B or A..B in a slice Implement or Check section, and suggests A...B where the spec means what the second side changed.
- A Check line whose command is followed by "exits N" or "exits nonzero" is green only on that exit, so an absence check such as rg ... exits 1 (no match) passes.
- docs/design.md no longer marks the S993 cited-name rule as proposed; adj 861 decides it.
- Cited decisions no longer lists a js or css file name, such as dashboard.js, as a not-found adj key (adj 1011).
- On the dashboard, a step with no end on a stopped, paused or committed run no longer counts as running to now, so it no longer stretches the run timeline.
- A dashboard project filter that leaves out the project of the open run now closes the run detail.
- The dashboard run detail is drawn again only when the chosen run changes, so sorting or filtering no longer has a screen reader read the whole panel again.
- The UI pass can render the all-projects dashboard as text with the dashboard-text fixture: no markup or script, and each chart as one line.
- A Go test runs node --check on the dashboard and report page JavaScript, and skips when node is not on PATH.
- The Trends section of the web dashboard says "No run history for PROJECT." when the project filter leaves it empty.
- A project has the same color in the Landings by hour and Trends charts of the web dashboard.
- A click on the Trends brush without a drag no longer narrows the dashboard charts to one day.
- Each Trends chart on the web dashboard is one tab stop; the arrow keys move between its days.
- A test pins that a claude-local implementer or part round pauses before any session starts when git status fails at its start (adj 975).
- The Base overlays section runs go test -v on each added test that launches a fake subprocess and flags one that passes in under 5 ms, so the reviewer checks it really reached the fake.
- An exit log marks an empty stderr or stream tail as (empty) instead of leaving the header bare.
- A spec check whose ork command exits now stops: the daemon releases the spec lock, and the spec-check step fails with a reason that says the command exited.
- A claude-local implementer gets its own role prompt of at most 5,500 bytes, about 40 percent of the cloud prompt, with the same rules and report shape.
- A claude-local round always starts a fresh session with a short handoff (diff stat, changed files, progress note, open findings) instead of resuming.
- A claude-local round ends at a 90,000-token turn or a message over 64 KB of text, records its prompt size, and restarts at 70,000 tokens from the short handoff.
- When uncommitted changes in a reused worktree block the setup fast-forward, the pause now names the files and says to commit or discard them, then ork retry.
- A local implementer report over 64 KB counts as an error exit and falls back to the next row, and the run plan warns when an implementer chain has only local rows.
- With no TUI attached, a read of a cached part older than its interval reads it again first, so ork status no longer lists adj asks decided with the adj CLI as open (adj 1017).
- ork api tests lists each skipped top-level test by package and name (Skipped test: lines, skipped_tests in --json), not only the count.
- A claude-local or codex-local implementer fix round now takes one review finding at a time; the reviewer reviews the whole diff again after each round (adj 1085, adj 1088).
- The claude-local approval hook allows an allowlisted Bash call that ends in a trailing 2>&1 instead of asking the owner; other redirects still ask.
- Implementer, reviewer and architect briefs now name the staged read-only reference copies in the run refs dir and list their files, and Claude roles may read that dir (adj 959).
- A malformed Decision key now names the key and the allowed characters in the shape error, and every role prompt states them (lowercase letters, digits and -, dot-joined; no _, capitals or spaces).
- The Proposed text cites a decided record check no longer flags a sentence whose only proposed marker is a slice marker such as (S1101, *proposed*) that cites no record.
- ork show names an exit log for an implementer round that ends in an error: the end of its stderr and streamed text, redacted, kept in the run directory.
- Fixed a flaky daemon test: TestProjectsSetAutoRebuildRules now waits for the rebuild check and drain it starts before its temp directories are removed.
- The web dashboard lists every recorded run; a click on one shows its role steps and a timeline with waits, fix rounds and gate retries.
- The web dashboard has all-time per-day charts of landings, role steps by vendor, failed steps, tokens and cost, with hover values and a range brush.
- The web dashboard has a roles and models table (steps, OK share, landed runs, tokens, cost, hours) with 24 h, 7 d and all-time, project and role filters.
- The web dashboard uses the squalor palette and type; a click on a project filters every section to it, tables sort by any column, and the view stays as it was across reloads.
- The web dashboard data (dashboard.json) carries every run record as per-step, per-run, per-day and per-model rows for the deep dives.
- A project can set ork projects set NAME --slicer-check CMD: the command runs in the worktree after the installed slicer check in every check and its output is logged for the reviewer; the installed slicer check stays the gate.
- Files anchors moved after the spec now lists every anchor on a Files line, not only the first.
- Entries of the slicer feedback log are asked under the key and tool slicer stored for them, so an entry slicer keyed for another tool gets the same key in ork.
- ork api outline, sym and refs read the run reference copies named in ORK_REFS_DIR and print their absolute paths; ork now sets ORK_REFS_DIR for Claude rounds that have a refs dir (adj 988, adj 1023).
- Spec draft and spec check briefs for a project without adj now say so, so the role does not run adj commands that fail there.
- ork stats --report and ork stats --serve are removed; use ork dashboard --project NAME (add --html for the static page). The old flags print the replacement and exit 2.
- The web dashboard shows vendor availability (vendors out now and failure windows in the last 24 hours) and usage per vendor and model across all projects.
- A test now compares the role brief with what each runner grants, and three UI pass brief conditions check read-only as the runners do.
- Role briefs and the gate prompt now say that only an unquoted pipe in a go test -run pattern is denied, and that a listed Check command with a quoted pattern runs as listed.
- The Files anchors moved ranges count every commit that reached the main checkout after the spec was written, including slice commits dated before it.
- The anchor checks in spec-check and worker briefs now read a quoted text followed by its line number, and name the line that holds the text when it has moved.
- Base overlays offers a wiring-only revert for a changed call: the base file with the zero value passed for each parameter the slice added.
- Cited decisions no longer reads an adj id that a slice names only inside backticks, such as test fixture ids (adj 989).
- ork api outline, sym, refs and files print a note when internal/codemap in the checkout differs from the commit the running ork was built at, so stale output is flagged.
- The spec check brief now lists each backticked Type.Field span whose struct, declared in a Files Go path, has no such field, json name or method, so a wrong field name is caught before a run (adj 986).
- A backticked word in the expected output of a Check line is no longer sorted or run as its own command; only spans joined to a command by a comma, and, or or then count.
- The Check lint flags an entry under Commands: that has no backticked command, instead of dropping it without a word.
- The Base overlays section of a review brief now warns that a new test can fail on the base only because a hook it relies on is nil there, so the reviewer reads the first failure message.
- The spec brief Cited decisions no longer lists a code name such as watch.touch as a missing adj key when ork api sym finds it in the project.
- New read-only `ork api config KEY` prints one slicer config value of the project, so a spec check can confirm a cited value such as changelog_categories (adj 983).
- ork api outline and ork api sym now read Python files: top-level functions and classes, and class methods as Class.name.
- A gate on Claude or claude-local may now write files in its own temp directory and copy worktree files there with cp, as its prompt says, so its revert probes work (adj 982).
- The reviewer brief lists changed product lines that none of the slice new tests reaches, from a coverage run of those tests, so an early return before the tested branch shows up.
- The relay report page shows vendor failure windows with short MM-DD HH:MM start and end times, so the table stays readable on a phone.
- The relay report page counts its snapshot age again every minute, so a live page left open no longer shows the age it had at load.
- In a test-only change, the reviewer brief marks each focused test the implementer mutation table names and gives a ready command that reruns that deletion.
- The relay report data file and page show work and effectiveness by role and model from slicer relay-run stats by_model.
- ork wave spec-ahead PROJECT [--buffer N] [--batch K] drafts, applies and spec-checks the next unspecced slices when fewer than N are ready, and notes each applied draft as not reviewed (adj 972, adj 857).
- Grok is retired from the role matrix ahead of the account end on 2026-12-09: every cloud Grok row now follows a Claude row, is marked retired and is pinned to `grok-4.7`, so reviewer, gate and architect start on Claude and no run plan reads the grok model list for these rows. `grok-local` stays. The guide says how to hold a cancelled vendor out with `ork vendor out NAME` (adj 380, adj 381, adj 1028).

## v1.3.0 (2026-12-04)

- ork dashboard serves the web dashboard for all projects on 127.0.0.1 (or one project with --project NAME); --html writes a static page instead.
- internal/relayreport builds the all-projects dashboard page (totals, projects with cap and running, runs in progress, needs-you, landings per hour) from daemon status rows.
- ork calls its terminal UI the TUI; docs/dashboard.md is now docs/tui.md, and "dashboard" is kept for the web pages of ork dashboard.
- Claude reviewer and gate roles may run python3 -m unittest Check commands, so unittest Check lines in a Python project are no longer marked as denied.
- A project can name its own CLI with ork projects set --help-command, and the spec check may then run that CLI with --help to confirm cited flags.
- The spec check lists a Prefix reply route only for a command whose first words are the route arguments, so slicer add no longer matches slicer changelog add.
- A Claude role prompt longer than 64 KiB goes to the process on stdin, so a long gate brief no longer fails with argument list too long.
- Read-only Claude briefs say the ork api helpers are allowed, so the shell bans in Done when do not keep a role from them.
- Reviewer and gate briefs list the Implement steps that say to do something without a named value, so the call site is checked.
- A read-only Grok role is no longer told to run ork api commands, which Grok plan mode refuses, ending the round.
- The spec check lists role prompts that name ork api commands when a slice changes what roles are told about them.
- The Base overlays intro says a red caused by a shifted fake reply sequence does not show coverage, so the reviewer reads the first failure message.
- ork api refs takes --match TEXT to keep the uses inside functions whose name contains TEXT.
- The spec check lists test routes that answer a command named in Implement with a fixed sequence of replies, so a spec that adds a call can name the tests it shifts.
- The brief and runner field comments say which temp directory a role sees, so specs name the process temp directory for role-visible paths.
- The spec check lists tests that pin a sha256 of output from a changed file, such as the cloud brief byte baseline, so a spec can plan the hash update.
- Base overlays say when an importer fails to build only because a file the branch also changed calls the new API.
- The Files changed after the spec section of the spec-check brief names every commit of a path with its subject, not only the first three.
- Citation anchors check only the text quoted in the anchor own clause and also read extend the line, so a later sentence no longer makes a false finding.
- Files resolution names the paragraph that holds a Markdown range, and the innermost statement block of a Go range in a long function.
- A run start refused because Failing tests has text but no backticked test name now says slicer reads it as a placeholder and asks for a test name in backticks, instead of saying the spec is not written.
- The implementer and lead prompts and the spec answers brief section now show slicer edit with a single-quoted body, and a file for a body with an apostrophe, so a body that holds backticks is not denied.
- Implementer briefs redirect .scratch paths a spec names to the role temp directory.
- Reviewer and gate briefs now name the merge base to diff against, so a diff against main does not pull in commits main gained after the branch point.
- The served relay report page no longer says that its live rows stay zero; only the report file says so.
- The spec check lists a git-ignored path under Paths a slice worktree lacks only when the path exists in the project checkout.
- The UI brief maps changed CLI files to render fixtures from the worktree table, so a fixture the slice adds and maps is named for its files.
- Base overlays: the API-kept line says it reverts only its own file and keeps new functions on the branch, and a failed one points to the plain revert command.
- The Proposed text cites a decided record section gives each record decided option and marks tool-feedback records as only filing the need.
- Files anchors moved lines give the current range of the symbol, heading or paragraph the bullet names, and say when the shifted range no longer holds it.
- Claude reviewer and gate roles may run read-only git check-ignore, so a slice that calls it can be checked against real git output.
- The Base overlays guard note now also names a guard against a bug that only the new code of the slice could add, as the implementer prompt does.
- The brief write-path lint no longer reads a Go comment marker after a write cue as an absolute write path.
- The relay report page ends a cut title or stuck reason with "...", so a cut text is visible as cut.
- On the served relay report page, the Stuck table fits the Slice, Waits on and Minutes columns to their content, so the Reason column gets the rest of a phone screen.
- The report-html and report-live CLI render fixtures write the relay report page and the served live page as HTML text, so a UI pass can read them without a browser.
- Files resolution names the Files paths that hold uncommitted edits, so an implementer does not re-anchor to a range its own earlier diff moved.
- The spec check brief lists a Failing tests entry whose test file is missing from the slice Files section.
- The Direction section lists an open item as a likely duplicate when its title nearly matches the slice title: 80% of the shorter title words, at least 3.
- A run that reuses a worktree left by an earlier run fast-forwards its branch to main before any role starts, so roles read the current spec; if git refuses, setup pauses with what to do.
- Spec edited on this branch now names only the sections the branch changed since its merge base, not edits made on main after the branch was cut.
- Every role brief lists the owner answers given to other roles in the run, so a reviewer or gate can see an owner-approved scope change.
- ork api tests: the stderr-tail line is shorter, fits 80 columns, and says "last stderr line" for a one-line tail.
- The api-tests CLI render fixture shows each kind of ork api tests output, including the go test exit diagnostics and the stderr tail.
- Citation anchors skip an Implement line that starts with Why:, so an anchor quoted as history is no longer flagged.
- Reviewer and gate briefs mark an implementer-runnable Check command that their read-only sandbox denies.
- The implementer brief no longer recommends ork api helpers when the project allowlist denies them.
- ork run refuses a slice whose spec is not written (slicer lists its Implement or Check as unspecified) and says how to write it, instead of starting an implementer on an empty spec.
- docs/design.md: the S933 sentence uses the same indent as the rest of its list item.
- A slice whose diff changes only internal/engine files and docs, such as brief or prompt text, no longer starts a UI pass.
- The spec check flags an Implement line that says a slice is held on an adj record that is already decided.
- The spec check no longer lists a bare slash in a Go expression or a message template as an absolute path.
- Daemon tests now answer the relay report slicer list call from the recorded list-all fixture, so tests that stop or land a run no longer log a clitest no route error (test code only).
- The approval card keeps up to 64 KiB of each UI render (was 24 KiB), so the help render is no longer cut.
- ork api tests --ci-path runs go test with only Go, git and system basics on PATH, as CI does.
- ork api spec now prints a line naming the empty headings when no section of the slice has text, instead of printing nothing.
- ork api refs takes PKG.NAME, such as clitest.Main, and lists only the uses of that package name.
- A CI workflow runs go test -race, go vet and the gofmt check on ubuntu-latest on every push to main and every pull request.
- A Codex UI pass is told it starts in its renders directory, where the ork api helpers cannot read the worktree.
- The relay report page shows Slices by release beside Progress, and What is left for the target release below them.
- The report page decodes only the run rows it shows, so a new row kind with a different field type cannot break the page.
- Base overlays: the intro says a shared constant or template change fails every test that compares those bytes, so collateral reds are expected.
- A role report whose Owner needed section holds prose with no Question: block is sent back once for a Question: block or none, and pauses the run as a free-text owner question only if the retry is still prose.
- The spec check and implementer briefs list each Files anchor that later commits moved, with its range now from git diff, or say the range changed.
- TestCloudImplementerByteBaseline drops its unused default hash and fails on a vendor with no hash.
- Cloud Claude implementer and part briefs now say a go test -run pattern must not end in $ or join names with |.
- The Proposed-cites-decided check reads only the citations in the sentence that says proposed, not the whole line.
- In a test-only change, Base overlays lists a ready command that runs the package with one changed test file put back to its base version.
- AGENTS.md says to add a sentence to a docs paragraph by changing one of its lines, since the docs paragraph test rejects a bare inserted line.
- The spec check names every commit that changed a Files path after the spec, giving the ones past the first three by short hash.
- Role briefs flag an Implement anchor left behind when the Files line for the same symbol was re-anchored; the reviewer and gate briefs carry the Implement anchors section too.
- Files resolution prints holds, not moved, when the named symbol lies wholly inside the cited range, such as a var block cited with its doc comment.
- A green round check in the reviewer and gate briefs now says it replaces an earlier report count of sandbox-limited failures.
- The implementer prompt says to mark a test that passes on the base by design with // ork:passes-on-base, so the reviewer sees why it stays green.
- The spec check brief lists paths a slice cites that git ignores, such as .scratch files, since a slice worktree does not have them.
- ork stats --serve shows stuck runs, what is running now, what needs you and the vendors out.

## v1.2.0 (2026-12-03)

- A citation anchor finding names the line that holds the quoted text, or its lines when it spans more than one, and lists each line that names a cited record, instead of the start of a window.
- ork api tests prints the exit code and the last 20 lines of go test stderr when go test fails with no failed test or package.
- Files resolution names the heading or paragraph a Markdown bullet names when the cited range has drifted away from it.
- The Check lint now says when a flagged backticked word sits in a prose line and tells you to drop the backticks.
- A cloud spec-check role that stays silent for 30 minutes is ended and the next lineup row runs the check.
- Test fakes for slicer, adj, git and go now run a small binary built without the race detector, so go test -race finishes on CI.
- Tests no longer need claude-local, slicer or rg on PATH, so go test passes on a CI runner.
- A role report whose Owner needed section says none no longer pauses the run when a Tests line, a fence, tool feedback or a second Owner needed heading sits in it, and common ways of writing none count.
- The UI brief lists the CLI render fixtures the worktree has, read from its renderFixtureNames, instead of the list built into ork.
- A spec check no longer fails when an adj record is written or a tracking-only commit lands on main while it runs.
- ork tracking commit no longer hangs behind a running spec check: it waits up to 10 seconds for the spec lock, then refuses with a message.
- Cited decisions no longer reads a Go index expression as an adj key, and the proposed-text check ignores records cited only in the old text a step replaces or inserts next to.
- A Claude architect may now write scratch files, such as a probe test, in its own temp directory, as the reviewer already could.
- The UI brief render commands run only the render test: the other render tests were renamed so the unanchored -run name matches one test.
- A Codex implementer brief now asks for the report as the final message, which ork saves, instead of a report file its sandbox cannot write.
- The Cited decisions brief section also reads the adj records that earlier role reports cite, from the main checkout, so a record decided during the run is in the gate brief.
- The implementer brief lists Implement steps whose line anchor no longer holds the quoted text, with the line where the text is now.
- The spec-check citation anchor check reads a double-quoted text after replace, change, add after or add before, so a later backticked word on the same line no longer stands in for the edited text.
- The docs blank-line check accepts a table row inserted next to another row of the same Markdown table.
- ork stats --report adds what is left of the target release by state, vendor failure windows, the fallback share and the local trial comparison, and the page shows the snapshot age.
- The spec check brief lists Files paths marked (new) that already exist in the checkout.
- The reviewer brief names each new run record JSON field that docs/state.md does not describe yet.
- The landing tracking commit on main now takes the slice-file moves and renders of items retired or done on main when it commits the index, so main no longer fails slicer check after a landing.
- A landing whose re-check is red only on slicer check problems the base branch already has now pauses as base-red for the owner instead of spending the implementer fix round on them.
- The spec-check brief no longer lists a Go line comment such as // SPDX-License-Identifier as a command with an absolute path outside the worktree.
- A stats-usage CLI render fixture shows ork stats --usage output and its empty report, and the UI pass maps internal/cli/stats.go to it as well as to stats-friction.
- Base overlays now list the tests a slice added first, offer an overlay that keeps the new helpers and signatures of the slice but reverts every function body so a revert check shows a behavior failure instead of a build failure, and offer a fixture revert overlay for changed test files in a package with no product change.
- Files resolution prints the paragraph nearest a Markdown range that sits in a much larger section, so a stale paragraph anchor shows.
- Files resolution and ork api sym find package-level var and const names, including entries of a grouped var block, and Files resolution names the cited symbol when the range now sits in a different one.
- When a run reuses a worktree that already holds uncommitted product changes, the implementer brief lists them and says whether the slice is already started, instead of saying it is not started.
- The spec-check brief lists each Files path that commits changed after the spec was last written, with those commits, so the check can catch a spec that misses a field a later slice added.
- The spec check can list a correction that is not an owner question as a Finding: line under a Ready slice; the slice stays ready and ork shows the finding as a notice.
- The spec check Citation anchors list also catches anchors written after the path, add after and add before steps, and the SNNN sentence references, and names a Files line with the same stale anchor.
- The spec check brief lists spec commands that hold an absolute path outside the worktree, which ork never offers a role as runnable.
- Reviewer and gate briefs point a Check render command at the role temp directory, so a read-only role does not write renders into the worktree.
- Files resolution now names the current range of a symbol when a cited range has drifted: the symbol the Files line names, or the symbols the range overlaps.
- Spec checks now see a line under Cited decisions when a slice Implement step asks for a Proposed marker on text that cites a decided record.
- When a slice changes only test files, the Base overlays section lists a ready go test -run command for each test the slice added, so a reviewer can rerun a test the mutation table names.
- The gate prompt now puts any run it made fail on purpose, such as a Mutation command or its own overlay probe, on the Intended red line, so a PASS is not refused for it.
- The spec check brief lists Implement steps whose line anchor does not hold the text they replace, with the line where it is.
- When a round check fails on a test whose file is outside the slice Files list, ork runs it once on the merge base and tells the reviewer and gate when the base was already red (adj 878).
- ork show names the cause of a failed role attempt, and a retried claude-local attempt preserves the read log of the earlier attempt.
- ork stats --serve serves the relay report page live on 127.0.0.1 with a URL token, and reloads it when a run changes.
- ork stats --score shows a 0-100 implementer score and scorecard per model and slice size, from the run records ork keeps.
- A claude-local implementer has thinking bounded by its matrix row effort, now `low` for r33, and no thinking-token cap exists because the launcher documents no variable for it.
- The Base overlays section tells the reviewer that a failed overlay run is named by its first lines, so a run whose long output is cut off still counts as red.
- Reviewer and UI briefs name an ork api subcommand the branch adds and say the installed ork lacks it, so the role does not run it.
- New ork api tests runs go test -json and prints the Tests line and the failed names, so a role does not total a large test log by hand.
- Spec check and spec draft briefs list Implement steps that name a vendor CLI command, so a step the implementer cannot run is caught before the run.
- ork spec draft --apply --check puts a blank line between slices and indents a question under ID QUESTION:, and the spec-draft-apply render fixture shows the held and question views.
- A test feeds the spec draft Check normalizer and the Check entry parser the same bodies and fails when they read a command entry differently.
- TUI render fixtures settings and settings-end draw the project settings pane, so a UI pass can render a new settings row with the render command.
- A test checks that every ork usage entry starts its description, and each wrapped line, at column 30.
- A claude-local implementer round now ends with the error `diff stat unchanged` when a fresh-session restart would show the same `git diff --stat HEAD` as the session started with, instead of starting another session.
- Add `ork stats --report` for relay progress JSON and a self-contained HTML page that refreshes every 30 seconds. Share rendering with the daemon, which rewrites reports at run end, coalesces writes per project and joins workers on shutdown. Model rows remain deferred to S916.
- Cited decisions no longer lists a date, a Go call, a file name or a daemon method name as a missing adj record or key.
- ork api spec opens its Cited decisions lines with its own intro and no longer says the text is in a Slice JSON above or that the check is advisory.
- ork api spec leaves out an empty section and a boundary that holds only its label. The --json view keeps both.
- An api CLI render fixture shows ork api outline, sym, files and spec, and the UI pass maps internal/cli/api.go to it.
- The long-output fix brief test bounds the growth over a short-output baseline, so new brief text in other slices no longer breaks it.
- docs/how-it-works.md and docs/state.md say the gate runs the matrix Gate rows and falls back to the reviewer lineup only with no Gate adapter or a reviewer override.
- The lineup editor says a reviewer edit also sets the gate, since an unedited plan now runs the matrix Gate rows.
- Role briefs say the ork api commands read the worktree they run in and take no --root flag.
- The UI pass brief for a CLI-only change now says to keep the NAME.txt files the CLI render command writes, not to rename them VIEW-80x24.txt.
- ork wait --wake puts a blank line between each wake tick and the wait lines.
- ork wait --wake prints a push failure as push: exit N: and git message, without the repeated git push: prefix and the git call.
- A feedback CLI render fixture shows ork feedback output, including the possible-duplicate and possibly-covered lines, and the UI pass maps internal/cli/feedback.go to it.
- Reviewer, gate, architect and UI briefs name the slice sections the implementer edited on the branch, so an older report cannot be mistaken for the current spec.
- ork api refs NAME prints where a Go identifier is used as path:line with the enclosing function, in at most 150 lines, and every role brief names it.
- ork api changed prints the branch changed files and the functions and tests each diff hunk overlaps, by name and line range, for the reviewer, gate and architect.
- Role helpers ork api outline and ork api sym print a Go or Markdown file outline and one symbol in at most 150 lines, refuse a path outside the working directory, and run with no daemon. Every role allowlist and brief names both commands.
- The review gate runs on the matrix Gate rows, including a Claude Code opus low row ahead of r6, and uses the reviewer chain when no Gate row has an adapter or the launch overrides the reviewer (adj 811, adj 819, adj 820).
- ork projects set NAME --file-later on makes ork wait --wake file every open later finding as a slice
- ork spec draft --apply --check rewrites each drafted Check section, applies the sections it can, and prints one ready or held line per slice. A draft that still needs an owner answer is not written.
- ork wait --until paused no longer ends on a run whose resume only waits for a slot or the daemon, so one wait covers every pause that needs the owner.
- A landing waiting on a stray tracking file from another item releases the project landing slot for that wait and takes the slot back before the next read.
- ork api spec ID prints a slice sections and the status of every adj key they cite, with no daemon. Spec draft and spec check briefs carry those key lines and keep the slice JSON.
- ork api files resolves a slice Files anchors into the implementer, lead, and part briefs so the re-anchor step does not look them up.
- ork wait --wake prints a short status and, when the project settings say so, commits tracking files and pushes, before the wait and again after.
- The S768 human check names the stats friction drafts heading and its state and where lines as ork prints them.
- Check changed Markdown lines under docs for emphasis markers inside fenced code blocks, while allowing prose, indented code and globs.
- Read-only roles on Grok are told that plan mode plan files and exit_plan_mode do not apply and the report is the final message.
- A Running row reserves the full width of a daemon wait on line 2, cutting the title first down to 12 columns so the wait stays whole when the line has room (*proposed*, S792).
- A run waiting for the daemon build or the rebuild hold shows a dim heard time with no stale cue.
- When the reviewer brief has no Timed events section, it says whether the diff opens a friction event, so a memory-only wait is not left for the reviewer to classify.
- A Check line whose -renders directory does not exist yet no longer holds the spec check, blocks a spec draft, or refuses run start. The render tests create that directory. Any other missing relative path still holds.
- The TUI render fixtures `rebuild-building` and `rebuild-draining` and the CLI render fixture `status-rebuild-building` render the daemon rebuild status line, so a UI pass can see it.
- A landing that waits for the daemon build now says so: its Running row shows `landing waits for daemon build` on line 2 and its pane gives the same reason, once the build holds the project landing slot.
- A new Bash glob grant with no flag table adds that command short help to the implementer and reviewer briefs, including git grep -h for a git grep grant.
- The implementer git grep residual-risk note in the code comment and in docs/design.md now names --textconv, which runs the textconv programs set in git config, beside -O, --no-index and -f. No allowlist entry or behaviour changes.
- An implementer brief that lists a decided record now tells the role not to mark text citing it as proposed.
- A Claude role that hits the vendor usage limit now exits out of credits and falls back to the next lineup row, and any other unclassified Claude exit names the first line of its result text as the cause.
- The implementer presets (go and python) and the built-in default allowlist now include `git -C WORKTREE grep`, pinned to the run worktree at launch, so an implementer can search text without a permission denial. Run `ork projects set NAME --preset go` again to add it to a stored list.
- The landing fix brief for a red project check now names the files the slice changes (up to 30) and says what to do with a failing test in a package those files do not reach.
- The daemon auto-rebuild now builds first, while roles run, and holds role starts only after the build has succeeded. A held role start no longer waits through the build, and a failed build never holds one. The build takes the project landing slot, so a landing in progress finishes first and a new landing waits for the build.
- ork tracking commit now runs slicer render before it commits, so the render it commits is current and no render is left modified in the main checkout for a later landing to pause on. A render error stops it with nothing committed.
- The guard note on a marked `Test` line in the Base overlays section now also covers a test that asserts that something does not happen, so a reviewer reads its pass with the file reverted as expected, not as a gap.
- The UI pass brief says no renders are expected when a diff changes only test files under internal/cli and internal/tui and docs directly under docs/, for example a render-helper test change with a doc edit.
- The gofmt entry of the Bash glob flag table lists -w, which formats the file in place, and -cpuprofile, which writes a CPU profile to any path. A new gofmt glob grant lists those flags in the reviewer brief, and the read-only allowlist comment names each one.
- A relative `-renders` path in the CLI and TUI render tests now resolves against the module root, so a Check line such as `-renders .scratch/NAME` writes into the ignored `.scratch/` at the worktree root and no longer leaves `internal/cli/.scratch`. An absolute path is used as given.
- The reviewer brief gets a `Timed events` section when the implementer reports `Timed event:` lines, listing the function where each timed event opens and closes so the reviewer can check them against the owner decision.
- Add the stats-friction render fixture, so a UI pass shows the ork stats --friction report and the empty report, and a change to internal/cli/stats.go points the UI pass at it.
- ork feedback names the item it already filed when a later step fails, and says running it again is safe.
- Feedback filed with ork feedback now says who filed it, not "The NAME reported this" or "A role proposed it".
- ork feedback prints possibly covered by done item ids when a new entry matches a done slice.
- ork stats --friction shows each friction draft adj state, open, filed, dropped, closed or not asked, and where an open or not-asked draft is answered.
- The implementer and lead prompts now ask for a test for each Implement step that no listed failing test covers, named in the report with the step it covers.
- The default implementer allowlist and the `go` preset now allow `go doc` and `go -C WORKTREE doc`, as the read-only reviewer list does, so an implementer can read a Go doc comment without a permission denial. The `go -C` entry is pinned to the run worktree at launch. A stored registry list gets them with `ork projects set NAME --preset go`.
- Read-only roles can run `gofmt -d` on worktree files to see the diff that `gofmt -l` lists. `gofmt -w` stays denied.
- Fixed a flaky engine test, TestParallelRoundsKeepSeparateActivity: it now waits for the UI role's activity ring to end instead of the run record's end stamp, and a hang fails the test.
- The `spec-draft` CLI render now echoes each typed answer after its prompt, as a terminal does, so `Apply Why? [y/N] y` is followed by `Applied Why (uncommitted)`. The `ork spec draft` command itself is unchanged.
- Implementer and reviewer briefs no longer ask a role to run a Check line that only ork runs, such as `go -C DIR run ./cmd/ork ai feedback`.
- The docs blank-line check no longer flags a line added inside an indented or fenced code block, such as one more command in a command list. A prose line joined to a paragraph or a code block is still reported.
- The implementer prompt and the gate feedback for a missing changelog entry now show `slicer changelog add ID --text` with a single-quoted text and say why: a backtick inside double quotes is command substitution and the command is denied.
- Fixed a flaky daemon test, TestSubscriberGetsANoticeOnlyWhenAPartChanges: it now waits for the first Head read before it subscribes, because that read sends a Runs notice. A new test pins that a late subscriber gets exactly one Runs notice from the first Head read. Test-only; no product change.
- When a round check fails twice in tests of a package the diff changes or imports, ork now runs those tests alone and then each failing package alone once, and the round goes on, flagged, when both pass.
- Read-only role briefs now say a `go test -run` pattern must not join test names with `|`, because that command is denied, and that each test runs in its own command.
- Added two `-render-fixture` names for `ork spec draft`: `spec-draft` (a prompt for each section, the `--answer` notices and the no-terminal refusal) and `spec-draft-apply` (`--apply` applied, nothing to apply, a daemon refusal and the `--json` usage error). A change to `internal/cli/specdraft.go` now points the UI pass at them instead of reporting that no fixture prints it.
- When the daemon cannot be reached and cannot be started, the error from ork names the socket once and ends with the cause (connect: connection refused), without the repeated dial unix path.
- ork spec draft --apply now prints each problem as 'Problem in NAME: ...', so each line names its own section; the interactive mode keeps 'Problem: ...' under its section header.
- The gate prompt now tells a gate whose only test runs were base overlay runs to report `Tests: relied on ork round results` with the overlay failures on the `Intended red: N failed` line, and never a zero-count Tests line.
- The implementer, reviewer and gate briefs now flag an added line that says proposed while citing an adj record that adj reports decided, in a new `## Proposed text cites a decided record` section. The check is advisory and never blocks a run.
- The UI pass brief now reads the slice diff for the CLI render fixtures: a changed `internal/cli` file that adds output strings no fixture is known to print is flagged as `none` with the quoted strings, and the render fixtures the slice adds to `render_test.go` are named.
- An Implement step that says to keep a change proposed until an adj key is decided is flagged before the run starts when adj check reports that key decided.
- A CLI command whose connection to the daemon drops with EOF or a reset, because the daemon is restarting (for example after an auto-rebuild), now prints `ork: waiting for the daemon to restart` once and sends the call again once, polling for the daemon for up to the start wait. A second drop, or the end of the wait, fails with an error that names the socket and the last error. An error the daemon sends is never retried.
- ork finding RUN N accept records an owner finding's recommended option, and ork finding RUN N TEXT records a free-text answer, so a CLI-only owner no longer needs the TUI run pane. ork status now names the command on its own line under each owner finding.
- A later finding whose title is similar to an earlier later finding in the same run is now merged into it, and the kept finding notes the role and round that repeated it, so a reworded repeat no longer shows as its own needs-you line.
- A run in its land step no longer holds a global or project slot, so a queued run starts while another run lands; a run that leaves the land step for a fix round takes a slot again.
- ork spec draft PROJECT ID --answer KEY=LABEL (repeatable) files the owner's answer to a draft question in adj and drafts again with the answer in the role's brief. The new sections cite the adj record and name the chosen option, with no "see Owner needed" text left. Nothing is written to the spec until a section is approved.
- ork spec draft --apply writes every drafted section that can be applied in one call, with no terminal. It prints each problem, the owner question and the count, and exits 0. --apply with --json is a usage error.
- ork stats --friction: counts merge-conflict pauses, landings stopped on stray tracking files, unclassified exits, rebuild waits and flaky retries per run and per day with the minutes each cost, and drafts a shared feedback entry when one repeats.
- ork asks you to file or drop each entry in slicer feedback log, as it does for a role feature entry, so all feedback is triaged in one place.
- ork feedback: files an owner or orchestrator tool feedback entry through the same key, dedupe, routing and near-duplicate steps as a role's. It needs --by NAME and prints the item id.
- ork ai feedback: prints the one tool feedback entry that ork, slicer and adj share (fields, three kinds, key rule). It needs no daemon.
- The daemon no longer drains and rebuilds itself after a landing that changed only tests, docs, decision records, tracking files or root Markdown files, so new roles start at once. Any other changed file still drains.
- A spec draft now checks each proposed Decision key with adj check. A key adj already holds, in any state, is shown with its adj record and replaced by the first free KEY-2 to KEY-9 in the Owner needed text. The saved draft report is unchanged.
- The spec-draft role now writes each Check section in the shape the Check lint accepts: a plain-prose acceptance line, one runnable backticked command per entry, worktree-relative paths and the project's closing commands, so a draft needs no manual normalizing pass.
- ORK: before a landing stops on another item's uncommitted slice file or render, it waits briefly and checks again, so a file that was just committed or discarded no longer stops it
- A landing merge conflict where both sides only inserted lines no longer pauses: ork keeps both insertions, branch first, records the files in the run and names them in the merge commit message (adj 853).
- Base overlays mark a test that reads the reverted file from disk with os.ReadFile as unaffected by the overlay, and do not say the package passes in full when such a test is present.
- The reviewer brief now says a `cp` into its temp directory must end with the exact temp directory path (no trailing slash, sub-directory or file name) and may name several worktree files first. The grant is unchanged.
- The retry help and the agent guide now say that `ork retry RUN --merge-main` takes no TEXT at a rounds pause, where the checks run before the next implementer round. The refusal is unchanged.
- The design doc now describes the spec check refusal when some rows are out for a vendor mark and others have no launcher on PATH: the first line names both causes, and the message lists each missing launcher.
- Spec check: the all-rows-out refusal test now pins the vendors-only first line and the absence of any launcher or PATH text.
- The run pane's text wrap keeps a `+N more` count on one line, so a wrapped landing-conflict reason no longer ends a line with `+2` and starts the next with `more;`.
- The UI pass brief's CLI render fixtures section now joins each path's fixture names with a bare comma, so the list can be pasted into `-render-fixture`.
- Cache Get waits again when a newer read's change notice started while it waited, so a caller never sees a value before that value's notice is out.
- The reviewer's Base overlays section now opens with a note when the slice changes `internal/engine/baseoverlay.go`: the ork binary that ran the round predates that change, so lines the slice adds are not in the list. It shows whether or not the binary is behind main.
- A `go test` project check that fails twice on tests in packages the branch does not touch now runs those tests alone once; if they pass alone, the round goes on, the check is marked `flaky` with `flaky_tests` naming them, and the check log shows the third run.
- The render tests (`TestRenderCLIViews` and `TestRenderTUIViews`) now create a missing `-renders` directory, with its parents, instead of failing with `no such file or directory`. `-render-print` without `-renders` still creates nothing.
- The reviewer's brief gets a Bash glob grants section when a branch adds a Bash glob grant to a non-test Go file. It lists the binary's dangerous flags from a table in ork (cp: -t, --target-directory, -l, --link, -s, --symbolic-link), and the comment on the cp grant now names all of them.
- Fixed a flaky daemon test: a cache read that finds a part's read finished but its change notice still being sent now waits for the notice, so a client that reads a part and then subscribes no longer gets a stale notice.
- When every changed Go file is a test file and the slice's Check says to delete anchored lines of a product file, the reviewer and gate briefs' Base overlays section now offers a ready `go test -overlay` command for that mutation: ork writes the copy without those lines and the overlay, and runs `go vet -overlay` first.
- The gate brief's Out of scope files section now marks a listed file whose content equals the same path at the tip of the main checkout's branch with (identical to BASE). The file stays listed, and an unreadable comparison leaves the line plain.
- ork retry RUN --merge-main fast-forwards a paused run's branch to main before the checks run again, so a check that main has fixed no longer needs hand-copied files. It keeps the implementer's uncommitted work, and at a rounds pause the checks run before the next implementer round. When the branch has its own commits, an uncommitted file is also changed on main, or the branch already has main, the retry is refused with git's text and nothing changes.
- A test covers a passing base-overlay entry whose importers all fall past the 20-line cap: it gets no importer pointer and no failing-importer sentence.
- Read-only Claude roles now get one Done when item that says a Grep over the whole worktree also searches .slicer/ and decisions/ and gives a glob that leaves them out.
- Answering an open adj record by ID in ork is now refused when another record has already decided the same key. The error names the key and the deciding record, and nothing is recorded.
- Docs: design.md now shows the adj next step of ork doctor and ork projects pin with backticked commands, matching the CLI output.
- ork status and ork show print the next: command in backticks, like the other command hints; ork wait and the daemon text stay bare.
- A muted project's sidebar row in a narrow sidebar now cuts its name first, with no ellipsis, and keeps its badge and the dim `m` cue; the badge is cut from the right only when it alone is wider than the row.
- The Base overlays intro now tells the reviewer that a test which lists the package directory with os.ReadDir does not see an overlay file, so a probe must swap the source the test parses in memory instead.
- Added a `pane-landing-conflict` TUI render fixture: an open run pane paused on a landing conflict, so a UI pass can see the pane's wrapped reason with `-render-fixture pane-landing-conflict`.
- A role in a worktree now sees the adj records that the slice or the owner decisions cite, with their decision text, in a Cited decisions section of its brief. ork reads them in the project main checkout, so a record decided after the branch was cut is no longer missing.
- The spec check refusal when every row is left out now also names the local launchers that are not on PATH, not only the vendors that are out, so `ork vendor back` does not lead to a second refusal.
- Base overlays: a test whose doc comment carries a `// ork:passes-on-base` line (a guard against over-skipping) now gets a note on its `Test` line saying it passes on the base by design, and the section intro explains the note when such a line is listed. ork reads the marker from source and does not run the test.
- Added CLI render fixtures for the `(no keys)` vendor label and the `permissions.ROLE:` refusal (test code only; CLI output is unchanged).
- The read-only refusal now reads `role ROLE is read-only, so it takes no allowlist`, for a `projects set` or `--allow` call and at run start, and no longer claims the registry holds an allowlist.
- The `snapshot` result masks `vendor_env` values as `***`, as `projects list` does; the registry file and runs keep the real values.
- The UI pass brief now names, for each internal/cli source file the slice lists, the CLI render fixtures that print its output, or says that none does, so the pass renders the right views and flags changed lines no render shows.
- Added the `pane-last-check-long` TUI render fixture, a run pane whose last check command is too long for 80x24, so `-render-fixture pane-last-check-long` shows the middle cut (`go test -r... (red, round 2)`) without a hand-picked size. It is a non-default fixture and is listed in the guide and design docs.
- The reviewer's Base overlays section now lists the helper functions a slice adds to changed test files (name, path:line and signature) under each overlay entry, so a probe test can call them without reading the diff.
- Added a `waves-spec-check` TUI render fixture: the Waves screen with three ticked items showing ready, no-spec and Check-finding spec-check notes, so a UI pass on those notes has a fixture to name. It is not a default fixture.
- `-render-fixture` now offers `status-release-target` and `summary-release-target`. They render `ork status` runs, and the `Next` rows of `ork status --summary`, that carry a release target and planned wave. The UI pass brief, `docs/guide.md` and `docs/design.md` list them; `-renders` alone still writes the same five files.
- Test only: for every claude-local role and request shape, each Edit or Write rule in the --allowedTools argv must also be in the approval hook allowlist, so a rule on the command line alone can no longer slip in unnoticed.
- A codex UI pass can now write its renders: it runs with the renders directory as its only writable workspace, and the worktree stays read-only.
- Tests cover a slice-check pipeline whose time runs out between stages, a stage that times out, and a later stage that cannot start.
- A reviewer on Claude can now copy a worktree file into its own temp directory with `cp WORKTREE/PATH TMPDIR`, so it can change the copy and overlay it for a revert probe.
- A claude-local UI pass can now write its renders directory: it keeps the Edit and Write tools with a write rule for only its run temp directory, and its brief names the renders directory as an exception. codex, codex-local, grok and grok-local UI passes are unchanged.
- A Check line's unquoted DIR word, or DIR/ prefix, is replaced with the absolute worktree path before ork runs it, so a spec's go -C DIR test line no longer fails a round with a chdir error.
- The UI pass prompt and brief now keep the CLI and TUI render file names the brief's commands write, limit VIEW- names to views the render sections do not cover, apply the Renders fallback when either render section is missing, and tell the UI role to keep at most 24 files in renders/.
- TestProjectPrefix's `not a repository` subtest sets `GIT_CEILING_DIRECTORIES`, so it passes when `TMPDIR` points inside a git checkout.
- Added an engine test that parses the engine's test files and fails on a `strings.Index` call whose "## heading" literal a role prompt text also contains, so a brief test cannot pass by finding the heading in the prompt instead of the brief section. `pause_test.go` now cuts its report without such a literal.
- UI briefs detect CLI and TUI render tests in the worktree, fall back to project render tooling when absent, and write render files directly into the approval-card renders directory.
- The Base overlays pass note now says no test in the file's own package covers the reverted file, points to the importer lines when importers are listed, and names any listed importer that does not build with the file reverted.
- When the running ork binary is behind main, the `## Decision keys not found` section opens with an older-binary note and shows the files that cite each key.
- A red round check whose log is byte-identical to the previous round's, with the worktree changed, is now run once more before the next implementer starts. A green rerun lets the round go on; a red rerun with new output is the fix round's feedback; a red rerun that repeats the output again still starts the fix round, with a possible-replay notice at the top of its "Checks failed" section.
- Run, chain and wave IDs now end in 8 hex digits instead of 4, and starting a run retries up to 8 times with a new suffix when the run directory already exists, so two runs started in the same second no longer fail with "file exists".
- The reviewer and gate brief section Decision keys not found now skips every `_test.go` file, so citation-shaped test fixtures are no longer listed as missing decisions.
- The implementer's brief now carries the two advisory decision sections, `Decision keys not found` and `Spec text calls a decided key open`, built from the slice's own spec and diff, so a slice that adds such a check sees its own false positives before the review. Both stay advisory.
- Read-only Claude roles (claude and claude-local) now get one Done when item that says to search file contents with the Grep tool and that git grep, rg and grep are denied in the shell. No allowlist entry was added.
- The gate report may carry a separate `Intended red: N failed` line for a base-overlay run that fails by design. ork reads it apart from the `Tests:` line, so it no longer triggers `PASS reports failed tests`.
- Gate the UI renders directory permission sentence on Claude and lint named brief permissions against their vendor grants.
- Add a docs test that compares pure Markdown insertions against the merge base with main and reports missing blank lines at unchanged paragraph boundaries. Skip when git or main is unavailable.
- The Base overlays intro now says an entry marked "reverted too" reverts more than one file: the listed file and each file named after "with", all together in one overlay.
- Base overlays now list up to 20 per-test revert commands, offer product-only overlays when closure reverts tests, and quote a short sample from the first real vet failure.
- Scope render fixture documentation checks to the `-render-fixture` lists so mentions elsewhere cannot hide missing list entries.
- A Check entry whose text names a second command outside the backticks is now flagged by the plan, the spec check and the spec draft.
- The reviewer brief's Base overlays section now reverts a second changed Go file in the same overlay when the first file's vet output names it (for example a field one file adds and another reads), so the entry reads "(with other.go reverted too)" and carries a test command instead of "does not build".
- Added three `-render-fixture` names for `ork wait` output: `wait-block` (one run's text block with a pause, question, decision key and the slot-wait state), `wait-lines` (several runs, one line each) and `wait-stop` (the stage-end line, the timeout message and the nothing-active messages), so the UI pass needs no overlay test for wait views.
- New tool feedback filed as a slice now gets a note when a done item has a near-identical title, and the reviewer Direction section lists open items with a title like the slice's under Likely duplicates.
- The reviewer brief carries the Ork round check result section, with the captured log and failing lines, so a truncated go test failure can be identified.
- Reviewer Base overlays now run each buildable single-file overlay test with a two-minute timeout and mark packages that pass with the file reverted; test-only Go changes explain why overlays cannot isolate the product change.
- Fix ork wait reporting an answered question again while its run waits for a slot under the global cap. Such runs count as in progress until they resume or ask a new question.
- Base overlays skip slicer tracking paths, offer vetted direct-importer package commands with a section-wide limit of 20, and disable the test cache for every overlay test run.
- Spec draft retries after denied commands or malformed reports now explicitly request all five spec sections and owner questions together, preserving the full draft report format.
- Base overlays list per-file base-read commands for changed non-Go and test files, including prompt-only diffs, with a separate 20-file cap and new-file notices.
- Flag live slice notes recorded after the last spec edit or promotion for conflict review before implementation, and refresh cached spec checks when flagged note IDs change.
- Engine diff-route test helpers include the run tracking paths by default, with an exact-path opt-out; the no-renders harness uses that default.
- Check entries now warn for missing relative path arguments before a run starts, in spec checks and in spec drafts; Files paths and their parent directories are exempt.
- ORK: landings and run-start tracking commits take a per-repository lock (ork-main.lock in the git common directory) and wait for it instead of pausing; a fast-forward or run-start commit that fails because main moved is retried once
- Add exact-name coverage checks for every additional CLI render fixture in the guide and design document, alongside the existing UI brief check.
- Read-only briefs explain that go test -run patterns ending in $ are denied and recommend the full test name with no anchor.
- Strengthen the adj guard regression checker to flag client arguments, var bindings, and guards with incorrect polarity.
- Strip quotes from go.mod require paths in reviewer briefs and deduplicate quoted and unquoted spellings.
- List the three matrix-copy render fixtures in UI briefs and test that every optional CLI render fixture is named exactly.
- Reviewer and gate briefs say socket-bound test failures in the sandbox are sandbox-limited and ork's round check is the evidence, so the reviewer need not run go test ./....
- Fix page keys skipping lines in Decisions and Questions details, Waves items and Settings, accounting for scroll markers and pinned Settings headings.
- Roadmap list: while the Goals are lifted, the marker names the selected row and enter opens it (adj 589)
- The reviewer brief's Base overlays section now opens with a note when the running ork binary is behind main, since an older binary may list test commands that do not build.
- The UI pass prompt now tells the pass to also render a view at the test's height, as VIEW-WxH.txt, when the changed behavior only shows below 80x24, and to name that size in its report.
- Offer a combined base overlay when at least two single-file overlays were written and none builds, so reviewers can revert interdependent Go changes together.
- Pin go -C test and vet permission templates to the role worktree at launch, drop them for unusable worktree paths, and classify gate Check commands against the pinned implementer list.
- Base overlays also revert changed test files named by vet, label their omitted new tests, and skip misleading pass probes. Every gate round gets fresh overlays in its own process temp directory.
- Check each base overlay with go vet before offering a revert test. Show non-zero vet exits as short build diagnostics with a git show pointer; retain test commands when vet cannot run.
- The reviewer's Base overlays section now ends with a note, when the diff holds any changed file other than a non-test Go file, that tells the reviewer to read that file's base version with `git -C WORKTREE show MERGEBASE:PATH` and that `git grep` is not available. The unreadable-diff notice now says each changed file, not only each Go file. No allowlist entry was added (adj 594).
- The reviewer's brief now lists the require paths of the worktree's go.mod under a Go module imports section, so a probe test imports a library by the path the module uses (for example charm.land/bubbletea/v2) and not one from memory. A worktree with no go.mod gets no section.
- Extend scroll-sweep fixtures to Decisions detail, Questions detail, the Waves item pane and Settings; cover passing heights and record paging gaps in S601-S604.
- Untested call sites ignores selector calls on *testing.T parameters and reports ambiguous reached names with their declarations. Reviewer Base overlays and Untested call sites now share one branch diff read per round.
- Read-only and implementer `git -C` allowlist entries now name the role's worktree (`Bash(git -C PATH status*)`) instead of `*`, so a write such as `git -C /w commit -m show` no longer matches a read-only entry. A worktree that cannot be pinned drops the `git -C` entries.
- When a UI pass's diff changes only `_test.go` files under `internal/tui`, the ui role's brief now says no renders are expected, with a "No renders expected" section and a matching Done-when item. A diff that cannot be read, or that touches any other path, gives the brief as before.
- ork makes the UI pass's empty renders directory before the pass starts, so the pass and its test files no longer call MkdirAll first.
- Roadmap list: pgup, up and home on the first row scroll the hidden Goals lines into view (adj 578)
- The page keys in the Roadmap item, role matrix and spec-draft panes now move by the pane's lines minus the "+N more lines" marker line, so paging no longer skips the line under the marker.
- Spec draft keeps malformed role reports as spec-draft-failed-N.md and names the last kept path in the shape error; a new or successful draft removes failed reports.
- Read-only roles (reviewer, gate, architect, spec-check, spec-draft, cloud UI pass) may now run `git merge-base`, also with `git -C`, without a permission prompt (adj 574).
- The CLI render test flag has a new fixture, `wave-start-finding`: `-renders DIR -render-fixture wave-start-finding` writes a `ork wave start --yes` view that holds one item on a Check finding and starts the other, so a UI pass renders it without an overlay test.
- The spec-answer paragraph now puts each question and answer on its own line, and the decision-paths check reads only the text after `->` on each line, so a path named only in a question's title is no longer flagged as one the owner chose.
- A Check entry that names an existing directory or non-executable file listed in Files is now flagged as not a runnable command; only a Files path that does not exist yet is exempt. `--questions` exits 0 for an item held only by a Check finding, and the TUI writes its held note as `ITEM: finding`.
- The UI brief, the Base overlays section, the gate prompt and the spec-draft prompt now say one `go -C DIR test -run NAME PKG` command per test and never a `-run` pattern that joins names, because a pipe makes a compound command that the read-only allowlist denies.
- A go/parser test in internal/engine fails when a new adj client call is not guarded by the project's Adj flag; adjrecord.go and answer_adj.go are allowlisted.
- The reviewer and gate briefs now list docs/ lines that still name a command a role prompt change removed, as an advisory section.
- The rerun brief names the decided adj key and record for an owner answer, for example Owner answer (adj 564, spec.check-command-finding), so a reviewer need not run adj check. ork keeps the adj id in pending.adj_id when it files the answer or finds the key already decided; an unfiled answer names the key alone.
- Role briefs check owner decision keys without an adj id and explicitly mark keys that adj cannot find.
- The UI pass brief now says that a `go test -run` pattern must not contain a pipe, and gives the one-test-per-command form that the permission check allows.
- The reviewer brief now lists new functions that tests call only directly while no test reaches the product call sites, as an advisory section.
- Refuse non-command Check entries before run admission, report deterministic spec-check findings, and block invalid drafted Check sections. Exempt command paths listed in Files.
- Before review, flag changelog entry paths named by owner decisions but absent from the branch diff against the base. The reviewer receives the missing paths; the check is advisory.
- Spec-check and spec-draft use adj check TEXT to find existing decisions by topic and never use adj find. Clarify that the first slice check after a retry reruns a red batch once, while green batches remain cached.
- ork roles matrix copy now binds the write to the content of the rows the preview showed, as well as its steps: the preview carries a per-project digest of the planned rows, the write sends it back (expect_rows), and the daemon refuses a project whose source rows changed since the preview with stale_preview, writing nothing to it and going on to the others.
- The Direction brief lists likely duplicate open items when at least 60% of their unique title content words occur in the current slice Why, within the existing digest budget.
- Added a permanent test that sweeps the help hint across widths 30 to 130 at heights 16, 24 and 40, asserting it keeps pgup/pgdown wherever the help overflows and the keys-only form fits, and shows the close hint alone, never q quit, below that width.
- The reviewer brief now carries a Base overlays section: for each changed non-test Go file, ork writes the base version and an overlay JSON into the reviewer's temp directory and gives a ready go test -overlay command that runs the package's tests with only that file reverted, so a read-only reviewer can run the revert check. The reviewer prompt also carries the go test -overlay probe recipe. The dead Bash(adj find*) grant is gone from the local spec-check allowlist.
- `ork status` prints a run's `wave:` line after the wait's numbered options and the `next:` line, so the question, its options and its command stay together.
- The UI pass brief now names the CLI render test flag `-render-fixture NAME[,NAME...]` and its eight fixtures, and says `-renders` alone writes five files: status, status-summary, status-summary-long, show and help.
- ork roles matrix copy now binds the write to the steps each project's preview showed: the write carries them (expect_steps), and the daemon refuses a project whose steps changed since the preview with stale_preview, writing nothing to it and going on to the others. It also fails a project whose added row ids differ between its two dry runs.
- Matrix copy asks after each project preview, labels written results without repeating steps, wraps refusal status lines, and shows changed set fields. Copied rule text is bound to the preview, add-id mismatches have recovery guidance, and CLI render fixtures cover preview, questions and stale refusal.
- The settings pane pins the block heading, dimmed, under the `+N lines above` marker when the window starts inside a block, and pads the relay role columns so the use text starts at one column.
- `ork retry` now reruns a red slice check whose product and Check text are unchanged, so a flaky red no longer pins a run across retries. A green batch stays cached.
- Fixed a flaky daemon test: the cache now sends a read's change notice before the read returns, so a client that reads and then subscribes no longer gets that read's notice.
- The start commit "Tracking edits on main before starting ID" now carries each retired or done item's slice-file move and render along with the index, so a new worktree no longer has an active copy of a slice the index calls retired.
- The UI pass renders TUI views with one command, `go test ./internal/tui -run TestRenderTUIViews -renders DIR`, which writes `NAME-80x24.txt`, `NAME-120x40.txt` and `NAME-ascii.txt` for the fixtures `overview`, `roadmap`, `launch-confirm`, `approval-card` and `approval-render`. `-render-fixture` picks fixtures, `-render-size WxH[,WxH...]` adds sizes and `-render-print` prints each text to stdout. The UI brief names the command and the overlay recipe is gone from `AGENTS.md` and the UI prompt. The `wait-block` CLI fixture now takes its `next:` hint from the daemon's own rule, so a question pause shows `ork answer r1 TEXT`.
- Reviewer and gate briefs now flag owner-decision keys absent from adj and spec lines that still call a decided key open. Both checks are advisory.
- The help overlay scrolls with the mouse wheel (one line a notch, mouse mode on). While it overflows, the hint keeps the scroll keys on narrow screens and drops `q quit` first, and `pgup` pages back to where `pgdown` started.
- Added a scroll-sweep test in internal/tui (TestScrollSweep). It pages each scrollable view to the end and back at heights 10, 16, 24 and 40, and fails when a line never appears. Test only: no change to the TUI.
- Allow read-only Claude roles to run go doc and slicer relay-roles show, and reviewers to run the fixed slicer writes with a final --root naming their own process temp directory.
- Role briefs show an unquoted `-run` pattern that contains `|` in single quotes, so a read-only role can run a Check line as written, and the reviewer brief now lists the Check commands the way the gate's does.
- Check lines also accept "finds nothing", "matches nothing" and "returns nothing", case-insensitively, for the existing empty-output and search no-match exit rule.
- Run read-only ls and rg Check pipelines without a shell, recording one row with the last stage exit and all stage diagnostics.
- Accept Tests lines with list markers and let gates report reliance on ork round results, showing that evidence on the approval card instead of zero counts.
- A new test flags every function that writes a field of the run pane, so a writer added for one mode cannot silently change what another mode reads as its starting value.
- The ui, architect, gate, reviewer, spec-check, implementer, lead and part prompts now say `## Owner needed` takes at most one `Question:` block and one `Decision key:` line, and that ork refuses a report with a second of either.
- A reviewer may now write files under its own temp directory (cloud Claude and claude-local), as its brief says; every other role stays read-only.
- Tests: the read-only allowlist test now checks every entry of the local and cloud UI lists against a fixed list of tracking-write commands (slicer note, done, set, ai relay --init-roles, changelog add) and fails on any match.
- The run plan warns about backticked Check entries whose first word cannot be found on PATH or as an executable file in the worktree, without refusing the start.
- Read-only briefs name denied shell forms; allow plain slicer help, slicer ai relay, ls and git ls-files. Implementer briefs explain sandbox-limited socket tests and round-check evidence.
- The CLI render test flag `-render-fixture NAME[,NAME...]` writes named fixtures beside the five default files: `projects-set`, `projects-set-refusals`, `wave-start`, `status-queued-held`, `status-engine`, `summary-real`, `projects-setup` and `fake-reply`, so a UI pass renders those command texts without an overlay test.
- A spec check whose report fails its shape now keeps that report as spec-check-failed-N.md in the check's directory, and the error names the file and quotes the first line of each offending section.
- Added a test over the built briefs for every role and vendor that checks each path a brief tells the role to write is inside the temp directory, the renders directory, the report path or the progress note.
- UI passes can render CLI status, show and help as plain text with a test flag; their brief names the command and role temp directory.
- Read-only roles (cloud and local Claude) may run `slicer check`, including `slicer check --root DIR`, so a reviewer can run the Check list in full (adj 504).
- Tell Claude reviewers that their permission allowlist comes from the ork build that started the run, and to hand denied commands to the orchestrator under section (C) without starting a fix round.
- Read-only local and cloud Claude roles may run `adj lint`, including `adj lint --root DIR` (adj 499).
- A Go test, `internal/docscheck/cliout_test.go`, now fails when a CLI output string quoted in `docs/design.md` disagrees with the string `internal/cli/cli_test.go` expects. It also fixes the quoted `permissions=implementer:2 patterns` line in the design doc.
- A resumed read-only brief whose tree is unchanged now says when the slice is marked done and whether a fix round ran since the role's last report.
- Landing tracking commits include listed untracked slice files and renders when committing the slicer index.
- UI briefs waive renders for CLI tests and docs, and request one file per view for CLI-only output changes (adj 643).
- Waves refuses plans without a check command before the spec check. The launch confirmation scrolls a line at a time with up and down to its clipped warnings. A queued resume shows its own wait age, reads `resume queued` in its role cell, keeps `x stop` at 80x24, and refuses t and answers in one line.
- Make TestHeartbeatStopsAtStepEnd wait for a heartbeat retry and verify cancellation before the terminal write, avoiding sleep-based cancellation of the fake CLI under -race.
- Flag near-duplicate tool feedback titles with a possible duplicate note on newly filed slices, preserving exact-key deduplication and advisory failures.
- Runs held at a role start during an auto-rebuild resume on the successor daemon without an owner retry. The durable marker is consumed once; unmarked owner waits remain paused.
- Give slice-run Claude and Codex roles a short private TMPDIR under the state root, preserving run assets and UI render paths; remove these directories with retained-run cleanup.
- Add stable text golden fixtures for ork doctor and doctor --upgrade with known and unknown install sources, plus a CLI -update test flag.
- Accept slicer relay v12 and v13, refuse v11, and require the v13 finish_runner obligation. Role prompts now name v13; the implementer still runs the finish step.
- A self-host project that sets `ork projects set NAME --auto-rebuild on` now has a daemon that rebuilds and restarts itself after a landing that leaves it behind main. It holds new role starts, lets running roles finish (none is killed), builds, and starts the rebuilt daemon. A failed build, or a build that leaves the daemon's own executable at the old revision, keeps the old daemon and shows `daemon not rebuilt` with the reason and output lines. A held run shows `waiting for daemon rebuild`. Off by default; `ork daemon restart --rebuild` is unchanged.
- Resumed reviewer, gate and architect briefs state when the tree is unchanged since their last round, including untracked file contents, and skip redundant git re-run instructions (adj 490). Untracked nested repositories and other non-regular entries use name and mode without pausing rounds.
- Read-only role briefs now give one report instruction: return the whole report as the final message for ork to save. Writable roles keep the file-writing instruction, and a drifted report sentence fails brief construction with the role name.
- S420: a grok round whose credits or usage-limit error appears only on
  stderr or as a plain stdout line (not a stream event) now ends
  out_of_credits with the same fixed reason, so the role falls back to the
  next matrix row and grok is marked out. Before, it stayed unclassified and
  stopped the run. A round that completed cleanly is not reclassified.
- A Check line that says it prints nothing now passes when its output is empty and its exit is 0, or 1 from rg, grep or git grep (no match). Output, exit 2 or more, or exit 1 from another command fails it. A line worded "prints nothing" is an empty-output check, like "must print nothing" (adj 468).
- Cloud Claude read-only roles use the fixed read-only allowlist with no permission prompts instead of plan mode. Grok read-only roles retain plan mode, and the cloud UI pass retains its scoped render write grant.
- Implementers using the Go or Python permission preset may read run reports named by their slice with `ork show RUN NAME`.
- The UI pass renders TUI views from a test file outside the tree (`go test -overlay` with files in its temp dir), runs one plain command per shell call, and a cloud Claude UI pass's brief lists the command forms it may run. No permission is added.
- Check lines ork runs itself are no longer asked about: the brief splits Check commands into implementer-runnable, run by ork and orchestrator-run, and ork runs a plain && chain as its parts, in order, stopping at the first failure.
- ork tracking commit P commits a project's uncommitted slicer and adj tracking files in one commit on the base branch (main unless --base), with a subject built from the slice IDs and adj numbers; it refuses when another path is staged, the checkout is on another branch, or nothing is left to commit (S405).
- ork run and ork wave start no longer read spec answers from input that is not a terminal: they print every open question with its answer address and exit 3. --answer KEY=LABEL picks the option with that label, and a held answer batch prints each unanswered question in full.
- S403 (*proposed*, adj 449, 450, 451, 460): `ork wait` follows several runs.
  `ork wait RUN...` and `ork wait --project P` (every unfinished run of P at
  the start, replacing the usage error of adj 203) end on the first read in
  which a followed run is done, and print one line per such run. `--stage` also
  ends the wait when a role round of a followed run ends, with exit 6
  (`ExitWaitStage`); 3 still beats 0, and 0 beats 6. The daemon sends a
  `snapshot.changed` notice for part `runs`, with an optional `runs` list, when
  a run record's state, pending kind or key, or ended role count changes, and
  `run.show` role rows carry `ended_at`, so the wait wakes at once and not on
  its 30 s read. One RUN prints what it printed before. Docs updated:
  `docs/guide.md`, `docs/design.md`, `docs/state.md`.
- Help scrolls by line with up/down or j/k and by page with pgup/pgdown, including on Welcome. Paging reaches every line in either direction. Full labels wrap between hints first, help reopens at the top, and the hint offers scrolling only when needed. Overview help keeps fitting at 100x30.
- Add realistic fix-round run-tree goldens in mono, colour and ASCII; wrap engine details between cells without a lone last cell when the last pair fits; count parked Roadmap items separately.
- Put O slicer tui first in the Roadmap hint, share its help availability check, and restore the cursor only from a read started after exit; item-list errors and owner cursor movement cancel restoration.
- `ork doctor --upgrade` names the tool once in the installed-version reason (`installed: 1.22.1`, not `installed: slicer 1.22.1`). The docs say what the files-scope warning sees after the slice commit and use "Other spec-check errors".
- The guide lists the Roadmap `n` and `N` keys and `ork note`. docs/orchestrator-parity.md and docs/diagrams.md cite code by file and symbol, and the docscheck tests check those citations (S395, S227).
- A text field whose start has scrolled off begins with `...`, the stale-build notice in the status line reads `restart daemon`, and an engine run with no ledger run counts its `!!` cue from the role's last output.
- TUI: omit missing-file wire codes in report and render viewers, avoid repeated report role and round headings, hang wrapped report list items under their text, and show leading Roadmap note dates without Markdown markup (S227). Fix Unix fake CLI call locks surviving process cancellation, which could stall heartbeat tests.
- Daemon writes (adj answer and ask, item new, park, unpark and move) report success when only the refresh after them fails. Free text that starts with a dash reaches slicer as text (`--text=TEXT`, `--title=`, `--option=`). The run plan's vendor note gives each out vendor its own sentence. `ork note` names TEXT when it is empty (S227).
- After two sibling roles (the reviewer and the UI pass) hang or are lost, the pause names both and a retry briefs both with the "Earlier process lost" section. ork reads every role-written report file without blocking on a FIFO and treats a FIFO, symlink or device as no report file. A test pins two waiters re-picking a row behind a codex holder that hits a limit (S227).
- ork show lists a run's tool feedback with each entry's filed item, adj question or filing error, and run.show carries it as tool_feedback; a spec check now files its own tool feedback through the same filer.
- S388 (*proposed*, adj 415, 416): a `feature` tool feedback entry is asked in
  the target project's adj as `tool-feedback.SLUG-HASH`, with options `file` and
  `drop` and `file` recommended, so it shows in Needs you. The entry keeps the
  record id as `asked`; a target without adj, or a key adj already holds, leaves
  `file_error` and asks nothing. When the record is decided `file`, by the owner
  or by the relay-session orchestrator as the owner's delegate, the daemon files
  one slice in that project on its next read of the decided records. ork never
  runs `adj decide` for these records. Docs updated: `docs/boundaries.md`,
  `docs/design.md`, `docs/state.md`, `docs/orchestrator-parity.md`.
- Add proposed `ork stats --usage` for usage, exits, rounds and individual finding counts with date filtering and JSON; include shape-accepted reports and mark shortened text with `~` while retaining distinguishing suffixes.
- Guide and design code citations use paths and symbols instead of line numbers, checked by tests with document line diagnostics.
- ork runs the closing note and the finish step itself on a plain relay v13 run, with no implementer round: the note is the Outcome: line of the last accepted implementer report, a missing line takes the usual report-shape retry, and a failed call pauses the run for ork retry. Split runs, slivers and relay v12 runs keep the implementer finish round.
- The reviewer's and the architect's brief carries a Direction digest (goals, the open items that touch the diff's files, the rest by title; at most 8,000 bytes) instead of telling them to read the whole queue.
- *Proposed (S382):* a cloud Claude role passes `--disallowedTools` (WebFetch, WebSearch, Task, Agent, NotebookEdit, and Skill except for a UI pass) and `--disable-slash-commands` (omitted for a UI pass). The Bash output cap stays on claude-local only (adj 408).
- S381 (*proposed*, adj 406): A reviewer or UI section that opens with
  "nothing" or "none" is empty, even with prose after it. The prose is evidence
  and no longer starts a fix round; a tagged finding after it still counts. The
  reviewer and UI prompts say so. Docs updated: `docs/design.md`.
- Use a slice Git section only for its first double-quoted commit title; otherwise fall back to ID: title. Explicit empty quoted titles still pause at commit.
- Answers to run questions are filed in adj by default. `ork answer` files them under the owner setting (`ork settings set --owner NAME`); the TUI uses its `ADJ_DECIDED_BY` first. `file_answers off` stops it, and ctrl+a in the run pane turns it off for that pane.
- Pause landing before the fast-forward when a project contract probe fails or prints a relay version ork does not accept; set or clear the probe with projects set --contract-probe.
- Landing pauses before committing another item's overlapping uncommitted slice files or renders on main, names the files and recovery commands, and keeps committing the landing item's own and shared tracking files (adj 483).
- Retrying a stopped run that held review, architect, gate or owner findings now starts an implementer fix round that carries them, instead of re-entering the checks and dropping them. A retry also resets the gate FAIL count, so a run stopped by its third gate FAIL is no longer stopped again by its first FAIL after the resume. A red-check or no-feedback stop still re-enters the checks. The start message of ork run names the path it took.
- Run plans warn before the start when the slicer merge drivers are not configured in the clone: `ork run`, `ork wave start` and the TUI launch confirm show `merge drivers missing: NAME (fix: run the lines slicer setup-git prints)`, the text `ork doctor` prints. The warning does not refuse the start (adj 480).
- `ork retry RUN --allow PATTERN` (*proposed*): S346. Grants a tool pattern to one paused or stopped run's implementer, also while other runs of the project run and `ork projects set --allow` is refused. The grant is kept in the run's `grants`, `ork show RUN` lists it as `granted:`, read-only roles keep their permission, and the registry is not written.
- Implementer presets and the built-in default now allow git ls-files, git mv, git rm and non-recursive rm (adj 478). The approval hook denies a removal outside the worktree and never grants a recursive rm through the plain rm entry. Cloud Claude write roles now run the approval hook too, but only to deny outside paths, a recursive rm and a removal it cannot check; every other call is left to the CLI's own allowlist, with no owner questions and no Read cap. Cloud roles also get recursive rm deny rules. Projects that store a list pick up the new entries with ork projects set NAME --preset go|python, or with --allow implementer=PATTERN.
- ork wave start now holds a member whose Files share a path with an earlier member in the typed order: it stays queued, with the earlier item in its run record's after list, until that run has landed. A run that stopped or failed keeps it queued, ork status says what it waits on, and the order is printed before the confirm.
- The read-only check of the spec check, the spec draft and the carve now names the paths that changed (`: changed src/a.py`, at most five and then `and N more`). The spec check leaves the project's own `.slicer/` out of its fingerprint (adj 476), so another session filing a slice while the check runs no longer fails it.
- `ork status` lists each item whose spec check left questions open, with the question keys and the `ork wave start P ITEM --questions` command that prints them, and counts each question under needs you.
- projects add prints advisory setup warnings with preset and check-command fixes, using the effective slicer check command with registry fallback. JSON includes the same warnings under setup; no settings are applied.
- Add --spec-check off to ork run and ork wave start to skip the spec check for one CLI start while preserving confirmation and daemon refusals for open spec questions.
- `ork wave start` with no `--yes`, `--questions` or `--answer` and input that is not a terminal now prints the plans and `not started: input is not a terminal to confirm on`, exits 2 and runs no spec check (no model call), instead of checking and then failing the confirm.
- S332 (*proposed*, adj 402, adj 403, adj 404): slices write their changelog entry with `slicer changelog add ID --text` into `landed-changed/ID.md`, and roles stop editing `CHANGELOG.md`. ork fails a slice at the gate step, before the gate role runs, when `changelog_path` is set in the slicer config and the entry file is missing; a failed config read pauses the run. The item's own entry is not an out-of-scope file. The implementer prompt carries the rule. The `## Unreleased` bullets are imported into `landed-changed/`, and the CHANGELOG resolver stays as the fallback for a project without the folder. Docs updated: `AGENTS.md`, `docs/release.md`, `docs/design.md`.
- `ork status --json` now shows `wave_name` on engine runs started from a saved wave. A run with no saved wave has no `wave_name` key.
- The TUI run pane of an engine run now shows the newest check's command as a dim `last check: CMD (ok|red, round N)` line above the run tree, the same line `ork status` prints.
- The spec check skips a spec check row whose local launcher (`claude-local`, `codex-local` or `grok-local`) is not on PATH and runs the next listed row. When no row is left it refuses and names the missing launchers.
- Docs: the guide and docs/slivering.md now say a local-primary run keeps its local pool slot through pauses, approval waits and cloud rounds, and describe the local launchers (adapters since S301; no headless local role had reached the server at S301's handoff).
- The dashboard status line shows a warning `+N out` field when a narrow line has no room for every vendor-out field, so a hidden out mark no longer disappears with no cue.
- Waves and Roadmap launch holds for items without a slice spec now say no slice spec and show the slicer promote command instead of waits on 0 spec questions.
- *Proposed:* Add `ork status --summary [--project P] [--json]` with bounded Running, Needs you, Blocked and Next sections, using slicer dependency reasons and order.
- Quote spec-check fixes and align matrix labels and reviewer refusals; make CLI answer/retry --wait wait for queued resumes, preserve adj filing across stop and disconnect, report added and already-listed allow patterns, and document upgrading clients with the daemon.
- A pinned sibling citation repo@rev:path:lines is checked as the sibling path repo/path, so a missing agents checkout is skipped instead of a missing file inside ork.
- Read release targets and planned waves from slicer, with pass fallback. Add wave start PROJECT --next with target and wave overrides, cap-limited parallel selection and deferred reasons. Show targets in status, summary and Waves.
- The Decisions tab for a project without adj now says how to set it up: `no adj in this project; press S, then i, to run adj init`. The answer pane keeps its short `no adj in this project`.
- Add `ork roles matrix copy FROM (TO... | --all)` and the daemon method `matrix.copy`: copy one registered project's role matrix to others through slicer's atomic `relay-roles apply` replace, after a dry run the owner confirms per project. Each target keeps its own spec check and UI pass rows (the rows its rules name, its `spec_check_rows` and `ui_pass_rows` settings list and its Local trial rows) and the rules that name them, and row ids in copied rules are rewritten to the target's.
- Release workflow guard: a new release_notes check requires the tag-message write, the CHANGELOG section file, the cat line that appends it, the --notes-file argument and their order, with six mutation tests.
- A landing-conflict pause no longer names ork retry in its reason (ork status shows it once on the next: line), and says a file resolved by deleting it needs git rm FILE. The ? help says j/k and g/G also scroll a pane, hangWrap keeps its hang width across a newline, and the Roadmap pane offset is clamped when its content loads or the window resizes. ork vendor with none out says a vendor's end time is learned when a role fails and that ork vendor out NAME --until TIME sets it. ork retry RUN --restart-chain restarts the role's vendor chain at its first row (a vendor still out is skipped); a plain retry keeps the sticky row.
- Project settings pane in the TUI: `S` opens a pane for the active project that shows every setting by owner (ork registry, ork global, slicer config, slicer relay roles, adj) from `projects.show`. `i` runs a setup step (`slicer-init`, `relay-roles-init`, `adj-init`, `adj-off`) after a `[y/N]` that shows the exact command, and `m` opens the role matrix. Fields are still edited with `ork projects set`.
- Add matrix.apply and ork roles matrix apply for atomic slicer matrix change sets, dry-run validation and adapter warnings.
- Proposed: set up registered projects through slicer init, slicer relay-roles init and adj init with ork projects setup; preview commands and enable or disable the registry adj flag.
- *Proposed:* ork status text says which id a command takes: relay rows start with relay, and an owner command given a run- id says it is a slicer relay run. Each run row shows when its state began (waiting since HH:MM (AGE) or updated HH:MM (AGE ago)), a multi-line question prints one line per line with the next command on its own line, the project line counts runs in progress, and every open finding that needs-you counts has a finding line. JSON is unchanged.
- A project with bell off shows a dim m at the end of its sidebar row, and a failed run-store read no longer makes every old run ring once. Command hints in CLI messages use backticks, doctor's relay pin next step names one pin command per accepted version, and the accepted-version list follows the test hook.
- ork ai: `ork ai instructions` prints a short guide for an agent that drives ork from the command line, and `ork ai skill` prints or installs (`--output PATH`, `--install`, `--force`) a SKILL.md built from it for Claude Code, Codex and Grok. Both read text embedded in the binary and need no daemon.
- `projects list --json`, `projects show --json` and `projects set --json` keep each project's `vendor_env` vendors and keys and mask every value as `***`. `projects.json` is now written at mode 0600, and an older 0644 file is tightened at its next save. A `projects set` refusal about a role starts with `permissions.ROLE:`, and an unknown role lists the valid roles. A vendor left with no keys prints `vendor_env=VENDOR:(no keys)` instead of `VENDOR:unset`.
- S390 (*proposed*, adj 418, adj 419): with the ASCII option the Recent
  outcomes read `+ pass`, `x fail` and `+ landed` and keep their colours; a
  wrapped Waves `both touch` overlap line hangs its continuation four columns
  in, like the engine-conflict marker.
- S402 (*proposed*, adj 405): a merged run removes its item's spec-check
  directory only when the run has a commit time and no file in the check is
  newer than that commit. A restart or a git error no longer removes a later spec check
  of the same item. A run with no commit time removes nothing.
- S397 (*proposed*): Spec-check question text from a role is shown as plain
  text, with its line breaks kept. Each line wraps at 80 columns, an option
  continues under its label, and the answer prompt wraps on its last line.
- S409 (*proposed*): Check lines are classified by quotes, not by every
  character. A `;`, `|`, `&`, `<` or `>` inside single or double quotes, as in
  `go test -run 'A|B'`, no longer makes a Check command orchestrator-only; an
  unquoted one still does. `rg` Check lines stay orchestrator-only: the
  implementer presets do not allow `rg` (`launch.allowlist-rg`).
- S407 (*proposed*): Slice checks skip the Acceptance criteria list. In a
  slice's Check section, entries after a line `Acceptance criteria:` and up to
  a line `Commands:` are prose: ork no longer runs a backticked word in them
  before the gate, and no longer lists them as Check commands in a brief. Docs
  updated: `docs/design.md`.
- S380 (*proposed*): A step records its own cost and tokens, not the session
  total. A resumed Claude session reports its running cost and a resumed Codex
  thread its running tokens; ork now stores the step's part (new role fields
  `session_tokens` and `session_cost_usd` keep the vendor's total), so run
  totals and token budgets stop counting the same usage twice. Older run
  records are read as they are.
- S387 (*proposed*): A role's safe tool feedback is filed as a slice. Each kept
  tool feedback entry gets a stable `key`, and a repeat in a run is dropped.
  An entry of kind `friction` or `deterministic-check` is filed with `slicer add`
  and `slicer promote`, with no confirmation, in the registered project the tool
  names, else in the run's own project with the tool in the title; a failure is
  `file_error` on the entry and never stops the run. A `feature` entry is only
  kept.
- S335 (*proposed*): Batched snapshot polling. The daemon reads the items,
  goals and runs parts of every project that is due with one `slicer snapshot`
  process (slicer 1.22.1, snapshot schema 2) instead of one process per part per
  project, and a part whose revision did not change is not decoded or announced.
  A failed batched call falls back to the per-part calls for that tick, and a
  project with an `error` in the reply fails only its own parts. Deps, adj
  records and git HEAD stay one call per project.
- S379 (*proposed*): The spec check skips a vendor marked out. A spec check row
  on an out vendor is left out of the chain, so the next row runs; a spec-check
  role that exits rate-limited or out of credits marks its vendor out and the
  check moves to the next row. With every row out, the check is refused with
  code `refused`, naming the vendors and when each one ends.
- S179 (*proposed*): Spec drafting. `D` in the Roadmap item pane and `ork spec
  draft PROJECT ID` ask a read-only role, the new `spec-draft` role on the
  spec-check row, to propose new text for a slice's Why, Files, Failing tests,
  Implement and Check sections; it may draft every section from the title alone.
  Both show each section's current text and its proposal. Nothing is written
  until the owner approves a section (`y` in the TUI, `y` at the CLI prompt,
  which needs a terminal); ork then runs `slicer edit ID --section NAME --text
  ... --render` for that section, after it checks that the spec did not change
  since the draft. A Files path that is not in the checkout, and not marked
  `(new)`, is a problem and blocks that section. The daemon methods are
  `spec.draft` and `spec.draft-apply`; `ork roles print spec-draft` prints the
  prompt. Owner decisions 2026-11-16: `scope.spec-drafting` (lifts the wait of
  `scope.v1` for spec text), `roles.spec-draft-row`, `roles.spec-draft-empty`,
  `ui.spec-draft-key`, `cli.spec-draft`.
- S359 (*proposed*): a local implementer takes a slice above size S as
  slivers. The spec check that runs before the start has the spec check row
  carve the slice once it is Ready (read-only, with its own carve prompt) and
  files each sliver with `slicer add --parent PARENT --size S --effort 1` with
  no owner confirmation (adj 337, 338). `ork run` and `ork wave start` then plan
  again, show the filed slivers as the chain, and the owner approves that chain
  once (adj 388, 396), in the TUI too (adj 401); it runs in the parent's worktree (S62). A start never
  carves. Slivers that already exist are run, not carved again, except that a
  filing that failed part way is finished from the saved carve report by the
  next spec check. An effort 3 slice is refused on a local implementer (rule
  u6) and a cloud implementer is not slivered. Before the check the plan shows
  `carve`. `--questions` starts nothing but still carves, and says which
  slivers it filed. Docs updated: `docs/design.md`, `docs/dashboard.md`.
- S378 (*proposed*): a grok round that stops on the free usage limit ("You've
  reached your free Grok Build usage limit") is classed out, like out of
  credits, so the role falls back to its next row instead of stopping the run
  as unclassified. The text arrives in the `errors` of an
  `error_during_execution` result, which ork now reads. Fixture:
  `testdata/vendors/grok/08-usage-limit`. Docs updated: `docs/design.md`.
- S377 (*proposed*): a landing whose base branch gains a commit after the
  merge-in merges that commit in once and then fast-forwards, instead of
  pausing. The same retry covers ork's own tracking commit when a landing
  resumes with an older merge still open: the commit happens first, then the
  settlement, so the landing merges the base in again before the
  fast-forward. A base that moves again pauses at the fast-forward with the
  same one-line `git merge --ff-only` reason. Docs updated: `docs/design.md`.
- S222 (*proposed*): Approve a wave in order. `ork approve WAVE-ID`, the daemon
  method `wave.approve` and the `A` key (Overview row or run pane, after a
  `y/N` that names the runs) approve every run of a wave that waits for
  approval, one after the other in start order, each only after the previous run
  rests again, and stop at the first run that does not end `committed` (a
  landing that goes to a fix round, a pause or an error); the rest are reported
  `not-attempted`. A run set to stop after its commit ends `committed` without
  landing, counts as done and the wave goes on. The call never ticks a human check: with any check
  open on a waiting run it is refused whole and approves nothing. The engine
  run rows carry `wave` (omitted when empty).
- S206: ork pins and checks a project's adj contract (*proposed*). `ork projects
  pin NAME [--relay N] [--adj M]` sets the slicer pin, the adj pin, or both
  (slicer first). `ork projects unpin NAME` clears both when the project has
  adj on; `--adj` clears only the adj pin. Doctor shows the adj pin, and a
  run refuses a pin or a spoken version outside adj-json v1 before it starts
  (adj 97). On a project with adj on, the slicer recovery says `unpin NAME`
  clears both pins. Doctor puts the adj column on the next line (`adj-json v1
  pinned` or `adj-json v1 unpinned`). Docs updated: `docs/design.md`,
  `docs/boundaries.md`, `docs/guide.md`.
- S247 (*proposed*): `ork projects show NAME [--json]` and the daemon method
  `projects.show` print every setting of one project in one read: the registry
  entry, ork's global settings, slicer's config and role matrix (read through
  `slicer config --json` and `slicer relay-roles show --json`) and adj's state
  (the registry flag, and whether `.adjudicate.json` is a regular file). A part
  slicer cannot read is null with slicer's code and message, and the call still
  succeeds. Text has one block per owner and leaves out `vendor_env` values;
  `--json` prints them as `projects list --json` does (S192 decides masking
  later). It writes nothing. Docs updated: `docs/design.md`, `docs/guide.md`.
- S372: a claude-local implementer's Read is capped at 150 lines. A larger
  limit, or a Read with no limit of a longer file, is denied with guidance
  to Grep for the symbol and Read 150 lines around it. Read-only local roles
  stay at 500 lines with the previous denial. The local system prompt and
  the implementer's brief name those caps (roles.local-read-cap). Docs
  updated: `docs/design.md`.
- S375: the spec-check screen shows a pending permission question's whole
  command (the question's `detail`) under the title, wrapped the same way the
  run pane wraps it, with a blank line before the options. A command that
  does not leave room for the options, the Why line and the footer is omitted,
  and one dim line says `+N detail lines hidden`, so the owner can still allow
  or deny (adj 377). Docs updated: `docs/dashboard.md`.
- S373: the run pane of a permission question shows the call's whole input
  (the question's `detail`) under the title, wrapped at the pane width with a
  2-space hanging indent on a wrapped line, so the owner can read every token
  of a command before an allow (adj 369, 378). On a short terminal a detail
  that does not fit drops whole and a line says `+N detail lines hidden; ork
  show RUN`. A question with no detail looks as before. Docs updated:
  `docs/dashboard.md`.
- S371: ork keeps the read log of a claude-local role. Its approval point
  appends each allowed Read (`path:start-end`) and Grep (`pattern in path`) to
  `RUNDIR/tmp/readlog-ROLE-ROUND.txt`, and a fresh session's brief carries it
  under `## Already read` after the progress note, merged, newest last, at most
  80 lines, with "do not read them again unless you are about to edit that
  range" (adj roles.local-read-log-content, roles.local-read-log-reuse). Cloud
  roles are unchanged.
- S369: a cloud Claude UI pass can write its renders. It no longer runs in plan
  mode (a probe showed plan mode refuses a write even under an allow rule) or
  accept-edits mode (it auto-approves shell file commands in the worktree).
  It runs on the reviewer's read-only allowlist plus Skill, and Edit and Write
  under its own run temp directory, with `--permission-prompts none`, so every
  other call is denied (adj 372, 374). The reviewer, architect, gate and spec check keep
  plain plan mode.
- S370: a permission question keeps a title of at most 120 characters and
  carries the whole tool input (the command, else the path) in a new `detail`
  field. `ork status --json` has it on the run's question, and `ork show RUN`
  prints it in full under `Input:` while the call waits. Docs updated:
  `docs/design.md`.
- S246: a run's check command is slicer's `check_command` config key when it
  is set, and the registry's only when slicer's is empty (adj 32). `run.plan`
  gains `check_source` (`slicer`, `registry` or `none`) and `ork run` prints
  `check: CMD (from slicer)`; a failed read keeps the registry's command and
  adds a plan note. A run loaded again after a restart or a retry uses the same
  rule. `ork doctor` checks the same command and names a slicer source in its
  finding. `ork projects set --check` still writes the registry, so the
  plan warning for a slicer command that cannot run names
  `slicer config check_command CMD --root PATH` as the fix.
- S368 (*proposed*): tell the implementer to apply spec-check answers that
  change the slice's text before anything else, and the reviewer to confirm
  it. A backticked Check entry that starts with `-` is recorded as not a
  command and not run, so it no longer pauses the run.
- S242: add `ork daemon status` for daemon build, pid, stale state, running
  roles and behind-main state without starting a daemon. Doctor always prints
  a daemon line and shows behind-main while roles run. CLI stale checks ignore
  clean revision differences proven to change only non-binary inputs;
  embedded prompts still count. Unknown, modified or unverifiable builds keep
  the existing warning. The TUI marker keeps its existing rule.
- S241 (*proposed*): label fallback roles and show push, UI skills and engine
  paths in CLI launch plans. Check the wave pair rule before the visible spec
  check; print ready results, item names and follow/stop commands. Show push
  and UI skills in project lists, and explain that planning flags do not skip
  the spec check.
- S367: make approval-hook Bash path and operator scans quote-aware; allow
  quoted test-filter operators and ask before tilde or brace expansion.
  Known outside paths deny before expansion or incomplete-quoting questions.
- S313 (*proposed*): reuse fitting decided adj options by exact decision key
  during spec checks, record `[KEY, adj N]` in the slice and skip the prompt.
  Open records hold daemon, CLI and TUI launches with `waits on adj N`;
  stale options show their old answer and date before asking again. Lookup
  failures keep the question with a notice. The spec-check prompt searches
  decided records before inventing a key.
- S366: honor run and wave lineup overrides when requesting orientation
  packs, and recheck cached verdicts missing a pack for a local implementer.
- *Proposed (S311):* store and clear per-project `notify_command`
  with `ork projects set NAME --notify CMD`, including while runs are
  unfinished. Execute the whole value as one program, without arguments,
  on question, approval, pause, stop and landing events. Event data arrives
  in ORK environment variables. Delivery has a ten-second timeout and a
  persisted per-occurrence claim (adj 359), never blocks a run, and logs
  failures without retrying. `ork projects list` and `ork doctor` display
  it; doctor warns about unresolved executables. The `failed` event waits
  for a ledger read.
- *Proposed (S317):* run the slice's plain backticked Check commands before
  the gate and at the landing re-check, with environment prefixes, per-row
  deadlines, exit status and logs. The gate receives every row as tests-green
  evidence. Failed rows send their logs to a fix round; docs/tracking-only
  fixes reuse the earlier result. Unsupported shell commands stay with the
  orchestrator. Human and after-land checks keep their existing workflow.
- S365 (*proposed*): have the spec check write bounded orientation packs for
  planned local implementers and include the saved pack in claude-local briefs.
- *Proposed (S364; adj 351, 352):* a claude-local role gets ork's own short
  system prompt (`--system-prompt-file`) in place of Claude Code's default and
  only six built-in tools (`--tools Read,Grep,Glob,Edit,Write,Bash`; a
  read-only role drops Edit and Write unless it holds its progress-note
  grant; a UI pass adds Skill), replacing S360's `--disallowedTools`. The
  daemon's `ORK_LOCAL_FRESH_TOKENS` overrides the 70,000-token fresh-session
  threshold for a measurement. Cloud roles do not change.
- *Proposed (S363):* shorten the claude-local implementer brief: tool rules
  first, progress note before reads, an anchor log and one test at a time.
  Fresh sessions use the note, or start at step 1 when no progress was saved.
  Cloud implementer briefs are unchanged.
- S362: allow missing-file Reads through the approval hook's line-count
  check. Approval-point denials no longer block role fallback, including
  across fresh local sessions; allowlist denials still stop unsuccessful rounds.
- S361: keep claude-local progress notes in `RUNDIR/tmp/progress-ROLE.md`,
  without creating project `.scratch/` directories. Allow simple read-only
  commands on the role's own temp files, report and progress note without
  an owner question; read-only roles retain their exact-note write grant.
- S356: claude-local uses manual mode and an ork hook for every tool call.
  The hook enforces worktree boundaries and a 500-line Read cap, checks the
  role allowlist, and blocks uncovered calls on an owner answer without
  pausing the run. Hook denials are recorded even when Claude omits them.
  Local spec checks ask through their pending Roadmap/Waves sitting. The
  path rule permits each role's assigned temp directory and exact report
  file while keeping its allowlist and Read cap.
- *Proposed (S358):* claude-local roles start a fresh session when current
  input context exceeds 70,000 tokens, including cached input. Restarts keep
  the original brief, a role-written scratch progress note and the worktree
  diff stat. One role row and the 90-minute runtime limit span all sessions;
  the run records each restart's time and token count. Read-only local roles
  get an exact-file write exception for their progress note. Cloud roles do
  not change. Docs updated: `docs/design.md` and `docs/state.md`.
- S344: add trial-only local spec check and UI pass matrix rows, keep them out of reviewer and gate chains, and select ordered UI fallbacks with `projects set --ui-pass-rows`.
- Launch tracking commits include untracked slice JSON and renders for listed
  items with `has_slice: true` when committing the index (S347, adj 321).
  Unrelated owner edits and staged files stay uncommitted.
- *Proposed (S360):* a claude-local role starts
  with less fixed context: ork passes `--disallowedTools` (WebFetch,
  WebSearch, Task, Agent, NotebookEdit, and Skill except for a UI pass) and
  `--disable-slash-commands` (a UI pass omits this flag too, so it keeps its
  skills), and sets `BASH_MAX_OUTPUT_LENGTH` in its
  environment to cap one Bash result. The cap is 10000 characters (owner
  decision 2026-11-12); output over the cap is saved to a file and the role
  sees a short preview. Cloud roles do not change.
- *Proposed (S354; adj 325, 326):* ork accepts slicer relay v11 and v12 and
  drops v10 (`boundary.contract-set`); its role prompts move to v12. Every role
  may end its report with up to 3 advisory tool feedback lines. ork reads them
  from the report (a malformed or surplus line is dropped, never a shape error)
  and keeps up to 3 in the run record's `tool_feedback`, each with its role. They are not
  findings, the gate never decides on them, and showing them in the TUI or
  `ork show` is not built. A project pinned to v10 fails `ork doctor` until it
  is re-pinned with `ork projects pin NAME --relay 12`.
- *Proposed (S314; adj 228, 229, 230):* `ork settings set --owner NAME` stores
  the owner's name once for adj; `ADJ_DECIDED_BY` still wins when set. Answers
  to spec questions that have a decision key are now filed in adj under that
  name by default, for an option you picked (a typed answer stays in the slice
  only); `ork settings set --file-answers off` turns that off. Without a name
  one notice per item says `no owner set; run ork settings set --owner NAME`.
  `ork settings show` and `ork doctor` show the owner and whether spec answers
  are filed (run answers and ledger answers still need `ADJ_DECIDED_BY`). `projects.json` is now version 3; an older ork refuses it with a
  version error, and ork still reads versions 1 and 2.
- *Proposed (S315; adj 231, 232):* projects can set `build_command` with
  `ork projects set NAME --build CMD`. `ork daemon restart --rebuild` checks
  for running roles, builds the self-host project with a ten minute timeout,
  then restarts. A failed build keeps the daemon running. Status, doctor and
  the self-host landed action line offer the rebuild command when configured.
  `build-only-in-home-dir.sh` builds into `~/.local/bin/ork` without restarting;
  the existing manual script stays. Rebuilds are always explicit.
- Relay stats (*proposed*): `ork stats [PROJECT] [--since DATE] [--json]`
  displays slicer's relay-run aggregates on every call, without a daemon or
  local calculations. JSON preserves the aggregate keys and omits `per_run`.
- *Proposed (S312):* `ork run` and `ork wave start` print every open spec
  question with `--questions`, without planning, recording answers or
  starting runs (exit 3 when questions remain, 0 otherwise). Repeat
  `--answer KEY=N` or `KEY=text` to answer a whole batch in any order;
  waves require `ITEM:KEY=value`, and keyless questions use `#N`.
  Invalid or incomplete batches record nothing and start nothing.
  JSON question entries include `item`, `address`, `ask`, optional `key`
  and `text`; `answered` entries are `{item,key,answer}`. Text listings show
  wave answer prefixes, keyless addresses and an explicit empty result.
  Existing interactive and piped-input prompts are unchanged.
- S343 (adj 307, 308, 315): read-only claude-local roles use a fixed read-only
  tool allowlist with permission prompts disabled, avoiding plan mode's
  model-backed classifier. Local briefs request targeted reads and brief
  reasoning, and local roles get 90 minutes of active runtime. Cloud roles
  keep their existing permissions, briefs and timeout.
- *Proposed (S316; adj 233, 234):* `ork approve RUN --later-checks` marks every
  open human check `later`, approves, and prints a `deferred: N. TEXT` line for
  each check it deferred. `ork check RUN all later` marks them without
  approving. A check already `ticked` or `later` is left alone; there is no
  `all ticked`. The plain `ork approve` still stops on open checks, and its
  refusal names `--later-checks`.
- S334: a landing whose branch moved the item's slice JSON to `done/` while
  main edited the old path now merges main's change into the `done/` copy
  and goes on; a conflict pauses naming the `done/` file, and `ork retry`
  stages the absent old path as deleted.
- Polling (S336, adj 301): with no TUI attached the daemon reads nothing on a
  timer, and a TUI that attaches reads the parts of the projects it shows that are due at once. Merge
  detection rides on the git HEAD read, so with no TUI attached it waits until
  one attaches (owner decision 2026-11-11). With a TUI attached, a live run is
  read every 2 s instead of every 1 s.
- *Proposed (S248):* `ork projects set NAME ... --dry-run` runs every check
  the real call runs, including the busy check, and prints the project as it
  would be saved without saving it. JSON adds `dry_run: true`; the text verb
  is `would update`. A call without `--dry-run` is unchanged.
- S408 (adj 458, adj 459): `ork retry RUN` re-lands a committed run that
  stopped in land. It merges the base branch again, re-runs the landing
  checks and lands when they are green. The land fix count resets, so a red
  re-check gets one implementer fix round and then stops with `land blocked`
  if it is still red. `--rounds` is refused. Any other committed run, or one
  whose worktree or branch is gone, stays refused. `ork run` does not resume
  it.
- S396 (*proposed*): `item.park` checks again for an unfinished run after
  `slicer park` and undoes the park with `slicer unpark` when a run started in
  between. The call stays `refused` and names that run; a failed unpark is
  `internal` and says the item is parked although the run is unfinished.
  `Note`, `Park`, `Unpark`, `Move`, `Show` and `ShowRaw` refuse an id that
  starts with `-`, and the `item.*` handlers refuse it as `bad_params`. Docs
  updated: `docs/design.md`.

## v1.1.0 (2026-11-11)

- Docs: re-anchor file:line citations in `docs/guide.md` (S219).
  Audit `docs/design.md`; its three sibling references remain unverified
  because the sibling checkouts are absent. Add a stdlib citation guard for
  both documents, including range lists, multiline spans and missing siblings.
  Leave dashboard citations out of scope. Remove the guide's unsupported
  stale-flag clause, as approved by the owner on 2026-11-11, and cite the
  current timeout description.
  Verified corrections (citation: old -> new):
  citation: `docs/design.md:162-221` -> `docs/design.md:175-361`.
  citation: `docs/design.md:162-221` -> `docs/design.md:356-361` (approval).
  citation: `docs/design.md:358-389` -> `docs/design.md:646-810`.
  citation: `README.md:46-47` -> `README.md:66-67`.
  citation: `cmd/ork/main.go:139-153` -> `cmd/ork/main.go:151-166`.
  citation: `README.md:24-33` -> `README.md:40-46`.
  citation: `internal/cli/cli.go:73-75` -> `internal/cli/cli.go:204-210`.
  citation: `docs/design.md:1165-1204` -> `docs/design.md:2368-2495`.
  citation: `docs/design.md:189` -> `docs/design.md:207-216`.
  citation: `docs/design.md:1423-1434` -> `docs/design.md:2412-2422`.
  citation: `docs/design.md:1263-1269` -> `docs/design.md:2561-2568`.
  citation: `internal/cli/cli.go:58-59` ->
    `internal/cli/daemoncmds.go:234-247`.
  citation: `docs/design.md:1261-1270` -> `docs/design.md:2561-2568`.
  citation: `docs/design.md:1273-1277` -> `docs/design.md:2604-2608`.
  citation: `docs/state.md:28-33` -> `docs/state.md:34-36`.
  citation: `internal/cli/cli.go:61-67` -> `internal/cli/cli.go:141-154`.
  citation: `internal/engine/states.go:197-202` ->
    `internal/engine/states.go:437-440`.
  citation: `docs/design.md:1278-1295` -> `docs/design.md:2704-2716`.
  citation: `docs/state.md:94-103` -> `docs/state.md:188-211`.
  citation: `docs/design.md:167-186` -> `docs/design.md:189-208`.
  citation: `docs/design.md:272-275` -> `docs/design.md:485-488`.
  citation: `internal/slicercli/write.go:96` ->
    `internal/slicercli/write.go:108`.
  citation: `docs/design.md:184-198` -> `docs/design.md:207-222`.
  citation: `docs/design.md:170-175` -> `docs/design.md:196-201`.
  citation: `internal/tui/keys.go:258-262` -> `internal/tui/keys.go:313-322`.
  citation: `docs/design.md:223-307` -> `docs/design.md:391-631`.
  citation: `internal/cli/cli.go:56` -> `internal/cli/cli.go:54`.
  citation: `internal/cli/cli.go:77` -> `internal/cli/cli.go:212`.
  citation: `internal/tui/keys.go:258-277` -> `internal/tui/keys.go:313-322`.
  citation: `docs/design.md:1034-1056` -> `docs/design.md:1958-1973`.
  citation: `internal/cli/wave.go:341` -> `internal/cli/wave.go:378-385`.
  citation: `docs/design.md:1064-1068` -> `docs/design.md:2045-2051`.
  citation: `docs/design.md:212-214` -> `docs/design.md:315-316,330-332`.
  citation: `internal/tui/keys.go:106-108` -> `internal/tui/keys.go:139`.
  citation: `internal/tui/pane.go:284-297,498` ->
    `internal/tui/pane.go:362-368,615-618`.
  citation: `internal/cli/run.go:247,264-268` ->
    `internal/cli/run.go:322,339-346`.
  citation: `internal/tui/keys.go:80` -> `internal/tui/keys.go:113`.
  citation: `internal/cli/cli.go:52` -> `internal/cli/cli.go:97`.
  citation: `docs/design.md:351-397` -> `docs/design.md:646-810`.
  citation: `internal/cli/cli.go:47-50` -> `internal/cli/cli.go:86-89`.
  citation: `internal/tui/keys.go:87-93` -> `internal/tui/keys.go:121-127`.
  citation: `docs/design.md:1088-1091` -> `docs/design.md:2070-2077`.
  citation: `docs/design.md:986-997` -> `docs/design.md:1860-1869`.
  citation: `internal/tui/pane.go:327` -> `internal/tui/pane.go:413-416`.
  citation: `internal/daemon/runs.go:1418-1429` ->
    `internal/daemon/runs.go:2515-2531`.
  citation: `internal/daemon/runs.go:919-921` ->
    `internal/daemon/runs.go:1624-1635`.
  citation: `docs/design.md:154-160` -> `docs/design.md:167-173`.
  citation: `internal/tui/keys.go:71` -> `internal/tui/keys.go:89`.
  citation: `internal/tui/keys.go:13-124` -> `internal/tui/keys.go:82-157`.
  citation: `internal/cli/cli.go:40-77` -> `internal/cli/cli.go:212`.
  citation: `internal/tui/ledgerend.go:27` -> `internal/tui/ledgerend.go:21`.
  citation: `docs/state.md:76-78` -> `docs/state.md:87-89`.
- S330: before creating a worktree, commit the item's edited slicer spec,
  render and index on main by path so the worktree receives them. Leave other
  tracking and non-tracking edits uncommitted. A failed commit pauses setup.
- Missing slicer merge drivers (*proposed*, S328, adj 288 and 289): doctor
  warns per project and prints the `slicer setup-git` commands. `doctor --fix`
  runs them after a `[y/N]` confirmation (Enter means No). A landing conflict
  under `.slicer/` also names missing drivers and the setup/retry steps.
  Docs updated: `docs/guide.md` and `docs/design.md`.
- Resume sampled vendor connection failures (S329, adj 291): wait 30 seconds
  and resume the same session once in the same round. Another connection
  failure falls back like an error; without a next row, pause with the vendor
  and error on one line. Matches only the sampled Grok reqwest send error and
  Claude `connection_failed` result. Docs updated: `docs/design.md`.
- Quieter Running view (*proposed*): S333, adj 282, 283, 284. The TUI opens on
  Running. An open Running row adds one dim line per working role (role, vendor,
  model, effort, elapsed, tokens, cost) and that role's last output line, and
  nothing its row shows (a question, paused or stopped run, with no role
  working, adds one line with its question or stop reason); the detail line
  under the rows holds only what the row lacks. Recent lists real runs, not spec-check results. A stale relay ledger
  leaves the Running list for one dim `stale: N` line that `enter` or `space`
  opens, so `x end run` stays reachable. In the run detail an out-of-credits
  attempt followed by a fallback is one dim `*` note, not a red `fail` line, and the
  `S298 implementer` sub-lines are gone. Docs updated: `docs/dashboard.md`.
- Land a passing run without an approve call (*proposed*): S331, adj 281
  (`landing.auto-approve`). When the gate returns `VERDICT: PASS`, no owner
  finding is open and the latest check is green, ork approves the run itself,
  finishes, commits, lands and cleans up, for every project; `ork projects set
  NAME --auto-land off` opts a project out (registry field `auto_land`, absent
  means on; refused while runs are unfinished). Human checks never block: each
  open one is marked later, and a landing adds the checks marked later to
  `human-checks-todo.md` at the project root and commits it with the tracking
  commit. A run stopped after its commit, or one the card could not read, still
  waits for `ork approve`. Docs updated: `docs/design.md`, `docs/guide.md` and
  `docs/state.md`.
- A report-shape pause names what is wrong with an owner finding and quotes the
  line; the rerun's brief carries that finding's text; the second shape pause in
  a row for one role and round names the refused report and
  `ork retry RUN --accept-shape` (*proposed*): S298. A plain `ork retry RUN` is
  refused there; `--again` runs the role once more, and `--accept-shape` keeps
  an owner finding that has no options as an open owner finding (an
  `[owner blocker]` as a free-text question) and runs no role. Docs updated:
  `docs/design.md`, `docs/guide.md` and `docs/state.md`.
- Set the per-project bell with `ork projects set NAME --bell on|off`
  (*proposed*): S224. `on` stores `true` and `off` stores `false` in the
  registry field `bell` (S100) through `projects.set`, and the text line says
  `bell=on` or `bell=off`. Any other value is a usage error. The call is allowed
  while the project has unfinished runs (owner decision 2026-11-11), so the
  busy refusal lists `--bell` among the fields that may change. The TUI reads
  the setting at start. Docs updated: `docs/design.md`, `docs/guide.md` and
  `docs/state.md`.
- Daemon-session test builds on the BSDs (*proposed*): S225. The `getsid` test
  helper moved from `cmd/ork/getsid_darwin_test.go` to
  `cmd/ork/getsid_bsd_test.go` (darwin, dragonfly, freebsd, netbsd, openbsd), so
  `go vet ./...` passes for those targets. The release workflow's Linux test job
  gets one `Vet another unix target` step that runs `go vet ./...` with
  `GOOS=freebsd`; it builds nothing that ships.
- CHANGELOG resolver accepts compact entries (*proposed*): S327. Landing's
  merge of the root `CHANGELOG.md` (S180) treats every `- ` line as a new entry,
  so entries with no blank line between them, and a body that mixes both
  layouts as `CHANGELOG.md` does, merge instead of pausing. New entries join
  with the separator at the top of the base's Unreleased; the original entries
  keep their separators. Docs updated: `docs/design.md`.
- Non-blocking owner questions in the relay ledger (*proposed*): S223. A
  non-blocking `[owner]` finding is asked at once with `slicer relay-run ask`
  and no `--blocker`, so the orchestrator step keeps running, and its id is
  kept on the finding (`ledger_question`). The owner's answer in ork is written
  to the ledger question. ork reads the question (`relay-run answer RUN QID
  --get`) before the approval card and before the finish step, and records an
  answer given there on the finding; it is not filed in adj. Ledger calls are
  advisory. `Client.RelayAsk` takes a `blocker` argument and the paused-question
  mirror still passes it. Docs updated: `docs/design.md`, `docs/state.md` and
  `docs/orchestrator-parity.md`.
- Role matrix editor in the TUI (*proposed*): S226, the TUI half of S173. In
  the Roadmap's matrix pane, `e` changes a row, `n` adds one, `d` removes one,
  `m` moves one and `r` edits a rule's text (`r` no longer refreshes there).
  Each key opens a form of typed-id lines in the status area: the row id (or
  rule id) first, then the lines of the key (`e`: agent, vendor, model,
  reasoning and note; `n`: role, then the same five; `d`: nothing more; `m`:
  the row to go before; `r`: the new text). `tab` and `shift+tab` move between
  lines, `enter` on the last line or `ctrl+s` sends. The form is checked
  against the loaded rows first. The status then shows `Run: <the exact slicer relay-roles command>`,
  the daemon's warning when the agent has no ork adapter, and `[y/N] (Enter is
  No)`; `y` runs it through `matrix.edit` and reads the matrix again, and the
  change is left uncommitted. Slicer's refusal shows verbatim. The daemon is
  unchanged.
- Resolved latest models in plans and lineups (*proposed*): S245. A lineup
  entry whose model was resolved from `FAMILY@latest` prints as `latest
  (resolves to MODEL)` in `ork run`'s plan, the launch confirmation and the
  lineup editor (rows, fallbacks and the UI pass row), through one helper,
  `runrec.ModelLabel`; the narrow Waves lineup column shows `MODEL (latest)`.
  The editor's custom model field
  starts from the requested `FAMILY@latest` text, so an edit round-trips. The
  run tree and the Overview rows are unchanged. Docs updated: `docs/dashboard.md`,
  `docs/design.md` and `docs/guide.md`.
- Named wave in the Waves screen (*proposed*): S216. On a project's Waves tab,
  `w` saves the ticked items under a name (a one-line input; `enter` saves,
  `esc` cancels, and a name already saved asks `Replace NAME? [y/N]`), and `L`
  lists the project's saved waves with each member's status. `enter` on a saved
  wave ticks the members that are still to do and are rows of the table, plans
  them one after another, and names the done members and the members slicer's
  suggestion does not offer; it never launches. `l` then sends the saved name on
  `wave.start` only when the launched items are exactly the saved wave's members
  that are still to do; a member the table lacks, an untick, an added tick or a
  held item sends no name. The screen does not show the name, and `ork wave rm`
  still removes a saved wave. The Waves hint adds `w save; L saved`: the tick
  hint is now `space tick` (was `space tick item`) and `enter item` is the first
  row hint to go, so `e edit lineup; w save; L saved` fit at 100x30 with items
  ticked (at 80x24 `L saved` goes). With nothing ticked `L saved` fits beside
  `tab views` at 80x24 and takes the place of `+ add project` at 100x30. Docs updated:
  `docs/dashboard.md` and `docs/guide.md`.
- S173 (*proposed*): the wire half of the role matrix editor. The slicer client
  runs `slicer relay-roles add|set|remove|move|rule-edit` (values attached as
  `--name=VALUE`, so a dash-leading value reaches slicer), and the daemon
  method `matrix.edit` previews or runs one of them in the registered project,
  with `--render`, no run record and the change left uncommitted. The result
  has the command to confirm, a warning when ork has no adapter for the agent,
  and the new row's id after an add. `roles.matrix` rows also carry `vendor`,
  `model`, `reasoning` and `note`. No TUI and no CLI command yet. Docs updated:
  `docs/design.md` and `docs/boundaries.md`.
- Named wave (*proposed*): S215. A set of items of one project can be saved
  under a name and started by name. `ork wave define --project P NAME ITEM...
  [--replace]`, `ork wave list [--project P]` and `ork wave rm [--project P]
  NAME` manage the saved waves, and `ork wave start [--project P] NAME` starts
  one: it leaves out the members that are done, retired or gone from slicer,
  names them, and plans and starts the rest as `ork wave start P ITEM...` does.
  The waves are kept in the new file `waves.json` beside `projects.json` (mode
  0600, only names and item ids; status is read from slicer on each use) and
  are dropped with `ork projects rm`. The daemon has the new methods
  `wave.define`, `wave.list` and `wave.rm`, and `wave.start` takes an optional
  `name`; each run record of a started saved wave carries `wave_name`, which an
  older ork refuses as an unknown key. The Waves screen does not use saved waves
  yet. Docs updated: `docs/state.md`, `docs/design.md`, `docs/guide.md`,
  `docs/boundaries.md`, `docs/glossary.md` and `README.md`.
- S204 (*proposed*): the engine follows two relay v11 process rules. A v11
  gate round closes its ledger step with the report's verdict only when the
  engine accepts the round; a round paused for a shape problem, an owner
  question or a blocker finding closes without one, and the rerun is a new
  step. A Check line marked `[AFTER LAND]` (with or without `[HUMAN CHECK]`)
  shows on the approval card as `deferred to land: ...`, already in state
  `later`, and the implementer and gate prompts say not to run it. Docs
  updated: `docs/design.md`, `docs/state.md` and `docs/orchestrator-parity.md`
  (a table of the v11 process rules).
- S244 (*proposed*): resolve a matrix model of `FAMILY@latest` to the newest
  model of the family. A row's model `gpt-*-sol@latest` or `grok-*@latest` (one
  `*` for the version) is resolved when the plan is built, from `codex debug
  models --bundled` or `grok models`, read once per daemon; the highest version
  wins, compared number by number. `opus@latest`, `sonnet@latest` and
  `haiku@latest` resolve to the alias, with no list call. The lineup entry
  keeps the matrix text in `requested` and the resolved name in `model`; the
  engine, the adapters, the run record and the ledger get `model`, and a resumed
  round keeps the recorded one. A bare `latest` is refused at plan, as is a list
  that cannot be read (the plan names the command, its exit and the family; a
  failed read is not kept) or has no match (the plan names the family); a launch
  override of the role gets past either. Local rows (`claude-local`,
  `codex-local`, `grok-local`, vendor `Local`) are never resolved, and `@latest` on
  one is refused. A launch override of `FAMILY@latest` is resolved too. An older
  ork refuses a `run.json` that holds `requested`. The fixture
  `testdata/vendors/codex/models-bundled.json` omits the `model_messages` and
  `base_instructions` prompt fields of each model. Docs: `docs/design.md`,
  `docs/state.md`, `docs/guide.md`, `docs/how-it-works.md`.
- S132 (*proposed*): question and answer polish. Needs you gets a `Questions`
  group (before `Paused`) for runs that wait on an owner question; `Paused`
  keeps the runs paused for another reason. Question options wrap with a hang
  under their text, drop whole on a short pane with `+N more options` as the
  last line, and show an empty summary as the label alone. `Recommend: N - reason`
  accepts an en or em dash. A cancelled adj answer confirmation puts the typed
  free answer back in the field, and the help line offers no `1-N pick` for a
  record with no options. A ledger answer filed in adj keeps its channel (`cli`
  or `tui`) in the rationale. Owner decision 2026-10-31. Docs:
  `docs/dashboard.md`, `docs/design.md`, `docs/guide.md`.
- S295 (*proposed*): verify the check command where it will run, once, before a
  role is spent on it. The check is static and runs nothing but `sh -n`: the
  shell must parse the command, the first word of each simple command must
  resolve, and the plain file names the command lists (not flags, globs,
  `./...`, redirect targets, output flags, the words after `-m`, or the words
  of commands that make files, such as `mkdir` or `git`) must exist in the
  directory the round check uses. `ork projects set --check` (and `--round-check`) refuses a command
  that fails, naming the file, the folder and the command; `--no-verify`
  stores it anyway and remembers it (`no_verify_check` in the registry entry;
  owner decision 2026-11-10), so setup and the plan skip the verification until
  a check is set again without it. A run whose check cannot run pauses at setup, before round
  1, with `check command cannot run in DIR: ...`; the fix is `ork stop ID`,
  `ork projects set PROJECT --check CMD` (`--round-check CMD` when the round
  command is the one that fails), then `ork retry ID` (S296), and the wait
  line's `next:` is `ork stop ID`. The run plan shows a warning (in the launch
  confirm, by the check line), and `ork doctor` names a later command's first word and
  a missing named file. Owner decisions 2026-11-05. Docs: `docs/design.md`,
  `docs/guide.md`.
- S285 (*proposed*): a faster check command for the checks after implementer
  rounds. `ork projects set NAME --round-check CMD` stores `round_check_command`
  (refused only while the project would have no `check_command`; empty
  clears it). With it set, the check after each implementer round runs it; when
  it differs from `check_command`, a green result is followed by one run of
  `check_command` (log `checks-full-N.log`) before the review or the gate. The
  landing re-check runs `check_command` only. With it unset nothing changes. `ork status` adds `last check: COMMAND
  (ok|red, round N)` to a run with a check row, and the plan shows `round
  check:` when the key is set. Owner decisions 2026-11-09 (adj 252 to 254):
  the key lives in the ork registry, it needs a `check_command`, and the full
  command runs after a green round check and at the landing. Docs:
  `docs/state.md`, `docs/design.md`, `docs/guide.md`, `docs/dashboard.md`.
- S264 (*proposed*): say to wait for the spec check, with its elapsed time, and
  keep the role's prose out of the Owner needed text. While the check runs
  after `l`, the Waves status line (and the Roadmap launch body) reads
  `spec check: 2 items, 1m12s; wait for the confirmation`; `l` stays refused
  until the reply. `ork run` and `ork wave start` print `spec check: S1, S2;
  wait for it to finish` before the call. The shared `Owner needed` text drops
  code fence lines and is empty when it starts with `none` (also for a stored
  `answers.json`); the Waves list shows its first line and `(+N more lines)`.
  Owner decision 2026-11-03. Docs: `docs/dashboard.md`, `docs/design.md`,
  `docs/guide.md`.

- S218 (*proposed*): wave suggest and the engine rule. `wave.suggest` and
  `ork wave suggest` keep the first slice of a wave whose Files touch
  `internal/engine`, `internal/daemon` or `cmd` and move every further one,
  alone, into a wave right after it, with the reason `engine: ID`; the
  Waves screen reads it as `one engine slice per wave; ID goes first`. The
  waves are renumbered, so a suggested wave can be launched as shown. ork
  reads each placed item with `slicer show` (eight at a time); a failed read
  leaves that item alone, and the refusal at `wave.start` stays. This is an
  exception to showing slicer's suggestion as is (owner decision 2026-11-07).
  Docs: `docs/design.md`, `docs/dashboard.md`, `docs/boundaries.md`,
  `docs/guide.md`.

- S236 (*proposed*): kill the descendants of a killed role or check that left
  its process group. A role or check killed on a hung watchdog, an owner stop,
  a timeout or a restart reconcile no longer leaves `go test` and its test
  binaries behind when they started in a session of their own. ork finds them
  from a `ps` snapshot of the role's pid taken before the kill; a process
  already reparented to pid 1 is not found. Docs: `docs/design.md`,
  `docs/state.md`.

- S267 (*proposed*): the Running entry and the run pane stop showing a stale
  cue on a run queued behind the cap: its heard cell reads `queued 19m`, dim,
  from the engine run's `created_at`. A queued role row names its planned
  vendor, model and effort (`. reviewer    queued  codex sol medium`), and
  Running line 2 reads `plan: implementer claude sonnet high`. ork's own
  orchestrator step (agent `ork`) reads `ork engine`, dim, with no clock. A
  role that fell back shows a dim `fell back from codex sol high`. The wire
  row `EngineRun` gains `lineup` (additive, `omitempty`). Docs:
  `docs/dashboard.md`.

- S293 (*proposed*): the project check command runs in the project's own
  folder of the worktree when the project lives in a subfolder of its repository
  (a monorepo), not at the worktree root, where a build file such as
  `PrismUi.slnx` was not found. ork reads the folder with `git rev-parse
  --show-prefix`. The round check, its rerun and the landing re-check all use
  it, and the check log gets a line `(in libraries/p)` after `$ COMMAND` for a
  subfolder project. A folder missing in the worktree, or a git error, pauses
  the slice with a reason that starts `check directory:`. No new setting.
  Docs: `docs/design.md`, `docs/state.md`.
- S263 (*proposed*): the daemon log prints a run's merge detection error once
  instead of on every HEAD change; it prints again when the text changes or
  after a pass for that run works. A committed run whose branch and worktree
  are gone and whose work is not in HEAD is marked cleaned with a
  `cleaned_reason` instead of failing on every pass. New run record field
  `cleaned_reason`. Docs: `docs/state.md`, `docs/design.md`.
- S257 (*proposed*): `ork wait [RUN] [--until STATE,...] [--timeout D]
  [--project P]` blocks until a run changes state and prints it, so scripts
  stop polling `ork status`. Exit 0 changed or entered an `--until` state, 3
  question pending, 4 nothing active, 5 timeout. `--until` takes `question`,
  `awaiting-approval`, `paused`, `stopped` and `landed`; there is no `failed`
  for now (adj 247). Without RUN it follows the only unfinished run
  of the project. `run.show` and `ork show --json` gain `landed`. Docs:
  `docs/guide.md`, `docs/state.md`.

- S259 (*proposed*): the sleep detector counts no sleep until the daemon
  starts it, so a watchdog look that arrives a little late can no longer be
  read as sleep and hide a hung role. A test pins the daemon's start of it
  (`Wake.Started()`). Docs: `docs/design.md`.
- S255 (*proposed*): a retry that starts a fresh round (a `rounds` pause
  retry, or the resume of a stopped run) restarts each role's vendor chain at
  its first lineup row; inside a round the fallback row stays sticky. A vendor
  still marked out is skipped as before. New run record field `chain_from`.
  Docs: `docs/design.md`, `docs/state.md`.
- S283 (*proposed*): `ork wave start` no longer fails the whole wave for an
  item with no slice spec. It starts the items that have one and prints
  `ID: no slice spec; run slicer promote ID` for the others; exit 0 when a
  wave starts, 1 when no item is left. The JSON result has a `no_spec` array
  beside `held`. Other plan failures still abort. The daemon spec check
  reports the missing spec as a `no_spec` row. Docs: `docs/guide.md`,
  `docs/design.md`.

- S131 (*proposed*): the self-host check compares the daemon build with the
  branch the main checkout is on. Unchanged tips need one git call per
  snapshot or status read; changed tips refresh a bounded result cache.
  The notice and `behind_main` field keep their names. Docs:
  `docs/design.md`, `docs/state.md`, `docs/dashboard.md`.

- S310: normalized stale macOS paths in 46 tracking items, including
  completed slices. Commands use the current checkout and scratch paths are
  repo-relative. Historical paths outside the old ork checkout use `~` for
  the home directory. The tracking search uses `slicer find`.
  S73 keeps its `--root`-first allowlist probe with `.` as the root.
  Its old probe note is retracted and replaced with the corrected path;
  slicer retains the original as audit history.
- S103 (*proposed*): `ork --version` prints the mark only on a terminal;
  on a pipe or file it prints plain `ork VERSION`. The TUI refreshes the
  daemon build from snapshots so the stale-build marker clears after a
  matching daemon restart without reopening the TUI.

- S309 (*proposed*): spec-check flags slice Check commands outside the
  implementer's resolved allowlist, with environment prefixes or with paths
  outside the worktree. Gate briefs separate runnable and orchestrator-only
  lines and include ork's round check log and result as tests-green evidence
  for the read-only gate. The Gate section requires accepting that evidence
  without running the suite; prose bullets without backticks stay out of both
  command lists. Docs: `docs/design.md`.

- S129 (*proposed*): finished roles with no recorded tokens or cost show
  `tokens -  $-`; any vendor's non-zero recorded cost is displayed. Run token
  totals keep live usage until final usage is recorded and count live tokens
  only for roles still running. Docs: `docs/dashboard.md`, `docs/design.md`,
  `docs/state.md`.

- Landing check (*proposed*, S217): the approval card warns about files in
  main that overlap the slice's changes, including uncommitted worktree
  changes, and about main being detached or on the slice branch. It refreshes
  on pane open and project refresh, excludes tracking files landing handles,
  and leaves approval available. Failed checks show no warning.
  Docs: `docs/dashboard.md`, `docs/design.md`, `docs/guide.md`.

- S308 (*proposed*): `ork status` lists stale manual relays from the same
  board data as the TUI, marked `stale`, and includes them in the active-relays
  count. Recently ended relays stay out of status. Docs: `docs/guide.md`.
- S254 (*proposed*): the landing looks at the main checkout before it merges
  the base branch in, and again right before the fast-forward. If it holds
  uncommitted changes to files the slice branch also changes, and any of them
  is not one of the project's tracking files, the run pauses at once, before
  the merge-in and the re-check, with one line that names up to five files:
  `landing stopped: uncommitted changes in P to files the slice changes: ...;
  commit or stash them`. If only tracking files overlap (`.slicer/` except
  `config.json` and `relay-roles.json`, under the project's folder), ork
  commits them on the base branch as `Tracking edits on main before landing
  ID`, by name, so staged files stay staged; the merge-in then takes them in
  and the re-check runs. A tracking edit made during the re-check is
  committed and the landing merges again once; a further overlap pauses.
  Uncommitted files the slice does not change are left alone (the `ID done`
  commit after `slicer land` still commits any `.slicer` change). A failed
  fast-forward now pauses with git's message on one line. No wire change.
  Docs: `docs/design.md`, `docs/boundaries.md`, `docs/state.md`.
- S271 (*proposed*): ork sets `TMPDIR` to a role's own temp directory in the
  process environment of every Claude and Codex role, so a role no longer
  needs `env TMPDIR=DIR cmd` or `mkdir -p DIR`, which no allowlist pattern
  matches and which were denied. A `TMPDIR` in the project's `vendor_env` does
  not win over the role's directory. Codex roles keep `GOCACHE` in the same
  directory. Every role prompt now says so. Grok roles are unchanged. No wire
  change. Docs: `docs/design.md`, `docs/state.md`.
- S266 (*proposed*): a spec check whose report has a shape error, or whose
  round ended with denied commands (for example `rg ... | head`), resumes its
  own session once with the shape problems or the denied commands and the
  expected forms, instead of failing or starting over. A second shape error or
  denial fails the check with no start over, and its message names the slices
  and says that checking again is safe. The check resumes at most once, even if
  it starts over. A check still starts over once when main moves or the main
  checkout changes outside the check, and when a shape error has no session to
  resume. The refused round is a failed `spec-check` ledger step with a short
  reason, and the resumed round is a second step. No wire change. This
  replaces the S143 rule that denials are never retried (2026-10-28). Docs:
  `docs/design.md`, `docs/dashboard.md`, `docs/guide.md`.
- S299 (*proposed*): a vendor you mark out with `ork vendor out` survives a
  daemon restart and an idle exit, and can end at a set time. The daemon
  writes your marks to `vendors-out.json` in the state directory (mode 0600)
  and reads them at start; a mark whose end passed while it was down is
  dropped. `ork vendor out NAME --until TIME` ends the mark at TIME (`HH:MM`,
  the next time the clock shows it, `YYYY-MM-DD HH:MM`, or an RFC 3339 time;
  it must be in the future), and the footer, `ork vendor` and `ork status`
  name the day too when the end is not the day the mark began (`4 Nov 07:12`),
  and the year when that differs; a start that is not today names its day.
  The 60-minute marks ork makes on a rate limit or out of credits stay in
  memory and a restart still clears them. A mark or a back that cannot be
  written is refused with an error and changes nothing; a stored vendor ork
  cannot run is not loaded; a store that cannot be read is
  reported on the daemon's standard error and starts with no marks. Wire:
  `vendors.set` takes an optional `until` (RFC 3339). The help text no longer
  says a restart clears the marks. ork does not read a reset time from a
  vendor's message. Docs: `docs/design.md`, `docs/guide.md`,
  `docs/state.md`, `docs/dashboard.md`, `docs/orchestrator-parity.md`.
- S302 (*proposed*): add several projects at once. In the TUI, `+` with a
  folder that holds projects below it opens a checklist (space ticks, `a` all,
  `n` none, `y` adds, Esc goes back; Enter does nothing); tracked projects
  (`.slicer` or `.adjudicate.json`) start ticked, plain git repos do not, a
  registered path (matched after symbolic links are resolved), a clashing name
  and all but one of several same-named folders (a tracked one is kept before a
  plain git repo, then the earlier path) are blocked with their reason, and
  the results name each row. The scan quits after 500 folders or 200 projects
  and says so (`stopped after N folders and M projects`); names and paths show
  as plain text.
  A folder that is itself a project keeps the single-add confirmation. On the
  command line, `ork projects add --scan DIR [--yes]` lists the projects and
  adds the tracked ones only, asking on standard input without `--yes`; `--json`
  needs `--yes` and reports `stopped` and `folders`. The walk is two levels deep, stops at a project and skips
  hidden folders, `node_modules` and symbolic links; each project is named after
  its folder (owner decisions 2026-11-07). No wire change. Docs:
  `docs/dashboard.md`, `docs/design.md`, `docs/guide.md`, `docs/state.md`.
- S296 (*proposed*): `ork retry RUN [--rounds N]` resumes a stopped run from its
  worktree, also after a daemon restart and for a dismissed run (which clears
  the dismissal). It needs no commit and a worktree that is still there, and
  it refuses a run stopped in setup. It reloads the project from the registry
  (a fixed check command takes effect), grants N implementer rounds (2 by
  default), begins a new ledger run and re-enters the checks, or implementer
  round 1 when no implementer round has run (a run S295 paused at setup). `stop`
  now records `stopped_from` in `run.json`. `ork status` and `ork show` name the
  command for a stopped run. `ork run` and `ork wave start` on an item whose
  newest run is a resumable stopped run resume it when the worktree equals the
  last implementer round's `tree_sha256` (owner decision 2026-11-07, Q1 option
  b); otherwise they start a new run and print why (`message` in the
  `run.start` and `wave.start` replies). A dismissed run is not resumed by a
  start. When no slot is free for the resume, the start is refused and names the
  stopped run, instead of queuing a new run that would restart at round 1.
  Docs: `docs/design.md`, `docs/guide.md`, `docs/state.md`.
- S239 (*proposed*): when the project check command exits non-zero, ork runs it
  once more before it starts a fix round. A pass on the rerun does not spend the
  round and is recorded as flaky (`checks[].attempts` 2, `checks[].flaky` true in
  `run.json`, and both runs in the check log). If it fails again, the fix-round
  brief starts with the failing Go test names and their assertion lines (at most
  8000 bytes), then the end of the log as before; the landing re-check does the
  same. A timeout and `slicer check` are not run again (owner decisions
  2026-11-02). Docs: `docs/design.md`, `docs/guide.md`, `docs/state.md`.
- S297 (*proposed*): `ork show RUN [NAME] [--json]` prints a run's state, the
  whole pause reason, its role reports, check results and findings, and with
  NAME one role report or check log, so a paused run can be read without
  opening the run directory (S297). A paused run also prints its newest report
  (the pending role's when it has one). New wire method `run.show`;
  `run.report` now also serves a check log listed in `checks[].log` (owner decisions 2026-11-05, Q1 to Q4).
  Docs: `docs/design.md`, `docs/state.md`, `docs/guide.md`.
- S288 (*proposed*): an `[owner]` or `[owner blocker]` finding in a reviewer,
  UI pass or gate report no longer pauses the run because its body holds more
  than the block (owner decision 2026-11-04, `slicer show S288`). The parser
  strips one leading `- `, `* ` or `+ ` list marker from `Options:`, the option
  lines and `Recommend:`, and keeps every other body line, before `Options:` or
  after `Recommend:`, as context in the finding's text (a blocker's question
  shows them above its block). A line between two options, a malformed numbered
  option, a repeated or misplaced `Options:` or `Recommend:`, and a body
  without both still refuse. The reviewer, UI and gate
  prompts now state the body rule and show a refused and an accepted example.
  The `## Owner needed` block and the spec check's question blocks get the same
  leniency (owner decision 2026-11-07): list markers are stripped and other
  lines inside or after the block stay as context. In an `## Owner needed`
  block the pause shows the context above the block, as for a finding; in a
  spec-check block it stays in the block's text and is filed with the adj
  record when the block has a decision key, and the TUI and CLI do not show it.
  A line between two options, an option line after `Recommend:`, a
  `Decision key:` line behind a list marker, and a missing or malformed
  `Options:` or `Recommend:` still refuse. The `VERDICT:` line is never lenient. The
  `## Owner needed` wording in all six prompts that carry the block changed to
  match. Docs: `docs/design.md`, `docs/dashboard.md`.
- S279 (*proposed*): a round check no longer goes red on `slicer check`
  problems that belong to other items when the branch is behind its base
  branch (adj 178, `checks.outside-problems`, owner decision 2026-11-05). It
  defers when every problem reads `ITEM: ...` or `ITEM / SECTION: ...` for an
  item other than the run's own, `stale_render`, `orphan_render` and
  `stale_sync` are empty, and `git merge-base --is-ancestor BASE HEAD` says the
  base is not in the branch. A git error, a problem with no item and an
  up-to-date branch keep the round red; the landing re-check never defers. ork
  writes `deferred to land (branch behind BASE): PROBLEM` lines to the check
  log, records them in `checks[].deferred`, and names them in the reviewer, gate
  and finish-step briefs (the reviewer and gate name them in their reports as
  deferred, not as findings; the finish step's `--check` may be red on exactly
  them, which is expected). The landing merge and re-check decide them; on a
  run that stops after the commit ork does not land, and the owner's own
  landing decides. No git write happens during the rounds. `slicer check`'s `orphan_render` is now read from its
  JSON. Docs: `docs/design.md`, `docs/how-it-works.md`, `docs/state.md`,
  `docs/guide.md`.
- S260 (*proposed*): launch no longer asks well specified or split (adj 189,
  `launch.well-specified-default`, owner decision 2026-11-07, replacing adj 86,
  87 and 135 once the owner supersedes them). `ork run`, `ork wave start`, a
  tick on the Waves view and the single launch on the Roadmap plan every item
  as well specified = yes and split = no; the spec check still holds an item
  that is not Ready. `--well-specified y/n` and `--split y/n` stay as optional
  overrides, `--yes` needs neither flag, and a value other than y, yes, n or no
  is still a usage error (its text is now `--well-specified y/n and --split y/n
  each take y or n`). The wire (`well_specified`, `split`) is unchanged. In the
  TUI, space ticks and plans at once with no inputs rows, the launch goes from
  the list to the plan, the input hints are gone, and the keys help reads
  `space tick item and plan it (Waves)`. The `waves-inputs-*` golden views are
  now `waves-ticked-*`. Docs: `docs/design.md`, `docs/dashboard.md`,
  `docs/guide.md`, `docs/diagrams.md`.

- S306 (*proposed*): the approval card pane keeps `x stop` on the hint line
  when `p report` shows (owner decision 2026-11-07). On a card pane, when the
  line is too narrow, hints drop in this order: the scroll keys, then `p
  report`, then `x stop`, then (with open checks) the check digits, `F fix
  round`, `o answer` and `f file slice`, and `a approve` last (the way out never
  drops). With every check marked the digits and `F fix round` are not needed
  and drop before all of these, the scroll keys included. On a card with a
  report and no owner findings, at 80x24 an approvable card shows `p report`,
  `a approve` and `x stop`; with open checks the line holds `x stop`, the check
  digits and `F fix round`, and `p report` goes first. Other run panes are
  unchanged. Docs: `docs/dashboard.md`.

- S274 (*proposed*): a resumed paused run waits for a slot, ahead of queued
  runs (adj 177, `wave.resume-slot`). A paused run still holds no slot. When
  you answer or retry it and the project cap or the global cap leaves no room,
  the request is stored in the run record (`resume`), the command replies at
  once that the resume waits, and the run stays `paused`. `ork status` shows
  `resume waits for a slot under project cap N; next: ork stop ID` (or `under
  global cap N`). A
  freed slot starts waiting resumes first, oldest request first, then the
  queued runs. A second answer or retry, of either kind, is refused while one
  waits, `ork stop` clears it and a daemon restart keeps it. An answer filed in
  adj is filed at once. Approve and stop still bypass the caps. In the TUI the
  run leaves Needs you and the Questions view and shows under Running, with no
  answer field or retry hint, and the retry status says the resume waits.
  Docs: `docs/design.md`, `docs/guide.md`, `docs/state.md`,
  `docs/dashboard.md`.

- S258 (*proposed*): a project names the matrix rows its spec check runs on:
  `ork projects set NAME --spec-check-rows r16,r24` (registry
  `spec_check_rows`, owner decision 2026-11-07). The first row with an adapter
  runs and the next is its fallback. Every listed row, and every row a
  `Spec check row (rNN)` rule names, stays out of a run's reviewer and gate
  chains, and `ork roles matrix` labels each one. With no setting ork uses
  every row that a `Spec check row (rNN)` rule names, in rule order: the
  first runs and each next one is its fallback. A spec check with no row to
  run on now fails with the new `no_spec_check_row` code, not `internal`. The
  message has lines for the fix command (with a real row), the other way out,
  the reviewer rows with an adapter and a warning that a spec check row
  leaves every run's reviewer and gate chains. Docs:
  `docs/design.md`, `docs/state.md`, `docs/guide.md`, `docs/dashboard.md`,
  `docs/glossary.md`.

- S294 (*proposed*): pause red loops after round 3, or sooner when the
  worktree content and check log repeat. `ork retry RUN [--rounds N]` grants
  two more rounds by default. Status names the failure and retry/stop
  choices. Approval-card Fix runs within the current granted limit.

- S280 (*proposed*): a Grok round that the CLI cancelled because a command
  needed approval is an error exit. The role's next row takes the same round,
  and Grok is not marked out. A finished report is kept instead: a non-empty
  report file, or the last complete message that holds `## Owner needed`. A
  read-only Grok role's brief names the command forms that run in plan mode
  and asks for one command per call. A spec check builds each row's brief
  with that row's vendor. Docs: `docs/design.md`, `docs/how-it-works.md`.

- S278 (*proposed*): the spec check counts a slice as ready only when its
  Failing tests name their assertions and its Check gives a command the
  sandbox can run with the result that means done, or a `[HUMAN CHECK]` that
  says what the owner looks at. Otherwise it asks one owner question for the
  slice that proposes concrete wording. Prompt and tests only. Docs:
  `docs/design.md`.

- S277 (*proposed*): every role brief ends with a `## Done when` checklist,
  also on resumed rounds: the role's acceptance criteria and exact report
  lines, its read-only limits or the allowed command forms, and what to report
  when a check cannot run. The implementer's lists the slice's Failing tests
  and Check items and one proving test per `[fix]` finding; a finish round
  lists its commands in order. Docs: `docs/design.md`, `docs/state.md`.

- S275 (*proposed*): a report that fails the shape check and asks no owner
  question retries the same role once, in the same round and session, with
  the shape problems as its brief. A second bad report pauses the run (kind
  `shape`). This covers the implementer and its finish step, the reviewer,
  the gate, the architect and the UI pass, and uses no extra implementer
  round. Status and role rows say "shape retry". Docs: `docs/design.md`,
  `docs/state.md`.

- S256: a resumed role is told to re-read the tree (*proposed*); a read-only
  role is told to report in its final message; a fenced owner question is
  accepted; `ork retry RUN [TEXT]` sends a note. Docs: `docs/design.md`,
  `docs/state.md`, `docs/guide.md`.

- S237: `ork answer` and `ork retry` return once the run has resumed
  (*proposed*); `--wait` waits until it rests. A relay run id passed as a run
  names the ork run. Docs: `docs/design.md`, `docs/guide.md`.

- S72: Grok adapter (*proposed*). ork runs read-only roles on the `grok` CLI
  (`--permission-mode plan`, streamed output so the watchdog sees a live role)
  as a third vendor next to `claude` and `codex`. `grok` is accepted in a
  launch override, by `ork vendor out|back`, and as the matrix agent `Grok`
  (case-insensitive); a matrix model of `latest` passes no model flag. A 403
  "used all available credits" is classed out of credits; every other failure
  is unclassified. A write role is refused: headless grok refuses every write
  under `dontAsk` and `acceptEdits` (probes 10 to 12), and the owner rules out
  `bypassPermissions` and `--always-approve`.
  Grok is never a default. Docs: `docs/design.md`, `docs/guide.md`,
  `docs/diagrams.md`.

- S235: sleep and wake awareness (*proposed*). Do not count machine sleep as
  silence for the hung-role watchdog; show working time, last output and slept
  time in `ork status`. Docs: `docs/design.md`, `docs/guide.md`,
  `docs/state.md`, `docs/dashboard.md`.

- S213: release workflow hardening (*proposed*). The release fails, before
  it is created, when `CHANGELOG.md` has no section for the tag. A signed
  tag's signature is left out of the release notes. The test and build
  checkouts set `persist-credentials: false`, and the build job's
  `setup-go` sets `cache: false`, so a release build restores no cache. The
  guard test `internal/release/workflow_test.go` reads the workflow through
  a normaliser, so a reformat (indent width, quote style, comments, blank
  lines, CRLF, list dashes at the key's indent) no longer fails it, and
  real changes still do.

- S238: landing merge-in without a role (*proposed*). When merging the base
  branch conflicts, ork merges the `CHANGELOG.md` entries itself even when
  other files conflict, then pauses the run with a one-line reason that names
  the remaining files, the worktree and `ork retry RUN`. After the owner
  resolves them (no `git add` needed), ork stages them, commits the merge,
  renders and re-checks. No role is asked to commit. The land fix round now
  covers a red re-check only, and `ork status` marks the second approval
  after it as a repeat. Docs: `docs/design.md`, `docs/guide.md`,
  `docs/state.md`, `docs/dashboard.md`.

- S190: TUI notes sweep. A launch replan that returns no plan keeps the
  confirmation of the old plan instead of closing the launch. `esc` in the
  lineup editor's custom fields steps back to the rows; a second `esc`
  discards the editor (*proposed*). The Roadmap item pane scrolls by line
  (`j`/`k`), page and to its ends, and the matrix pane takes `g`/`G` too
  (*proposed*); the matrix pane's first lines use the two columns they
  lost. The focused stop and budget rows of the lineup editor are drawn as a
  bar. After a failed answer write the launch status says
  `ITEM: answers not saved; l starts the launch again`, and
  a failed write after the launch closed shows its error. The report viewer
  no longer writes the pane in the draw path, and an older report reply no
  longer overwrites a newer one. Docs: the neutral approve question.

- S207: read the relay contract once during engine setup and use one accepted
  version phrase. Name the set once on doctor's unsupported-contract FAIL
  line, return `not_found` (exit 1) with a project-list hint for an unknown
  pin or unpin name, and shorten the gate's no-fix criterion. Refuse duplicate
  UI pass skill names on every path (*proposed*).

- S100: ring once when a run ends; add the *proposed* per-project `bell`
  registry field (on when absent). Muting a project keeps counts and badges
  updating. Restart the TUI after editing; the setter command lands in S224.

- S188: polish doctor upgrade reasons with installed versions and consistent
  checkout placeholders; note the PyPI assumption for slicer venv commands
  (*proposed*). Keep an empty `held` array in declined `ork run --json`
  results, prefix spec-check errors, wrap spec questions at 80 columns,
  filter control characters from adj record text, and put held or cancelled
  output on its own line when input ends without a newline.

- S67: add *proposed* Roadmap keys `P` to park or unpark and `J` / `K`
  to reorder, each with an exact slicer command confirmation. Refuse parking
  during an unfinished run, label parked rows, follow moved items and report
  when ranking leaves the list unchanged. Follow moves even when the snapshot
  arrives before the edit reply. Keep matrix and edit hints at 100x30 and the
  existing 80x24 hint line; keep lineup editing in compact Roadmap help.
  Docs: `docs/dashboard.md`.

- S50: add a *proposed* gate-brief warning for changed files outside the
  slice's Files list, using slicer's paths and exempting `.slicer/`.
  Fence check commands containing backticks or newlines in implementer briefs,
  and cite the default-cap decision beside the default in the design doc.

- S130: compact usage token counts, ASCII gate verdicts, repeated-role
  ordinals, stopped rows without "running", wrapped Waves conflict markers,
  an A-key toggle between three waves and all, and a short behind-main notice
  (*proposed*). Add fix-round goldens and document raw markdown tails and the
  measured 80x24 limit: fitting panes have six Overview lines above them;
  overflowing panes have five lines above them: a dim `+N lines above` marker,
  then four Overview lines. Gate FAIL verdicts omit the reason suffix and keep
  the reason on the dim task line. Collapsing Waves moves a hidden selection
  to the last item of the last visible wave, before Unplaced items.
  The `xN` count and `#N` ordinal now count the same lane steps.

- S108: done steps in the run tree show one node line without a task line.
  All other phases keep their task text, including failed steps. The gate
  FAIL line stays visible. Docs updated: `docs/dashboard.md`.

- S212: a *proposed* GitHub Actions release workflow tests on Ubuntu and
  macOS, then builds darwin/arm64, darwin/amd64 and linux/amd64 archives when
  the owner pushes a `v*` tag. Archives include the license, notice and README;
  releases include checksums. New release notes combine the annotated tag
  summary and matching CHANGELOG section; existing notes stay unchanged.
  Manual dispatch keeps build artifacts without publishing a release.
  The daemon session test now uses platform-specific getsid helpers so it
  compiles on Linux as well as macOS.

- S180: landing resolves a conflict only in the root `CHANGELOG.md` with
  an entry-aware merge in Go, preserving complete Unreleased entries exactly
  once with branch additions first, then commits silently (*proposed*).
  Changed existing entries or surrounding text, other conflicts and resolver
  failures keep the existing implementer fix round. File or staging failures
  attempt to restore conflict markers. Docs updated: `docs/design.md`,
  `docs/manual-steps.md` and `docs/orchestrator-parity.md`.

- S69: `O` opens slicer's TUI from the Roadmap and re-reads the project on
  return (*proposed*), following the selected item or clamping the old row if
  it is gone. The action needs no daemon, reports a missing slicer binary
  and exit errors, and refuses an open item pane. Add Roadmap help and a hint
  after row actions that drops with project additions and new slices.
  Docs updated: `docs/dashboard.md`.

- Non-Go projects (S265, *proposed*): `ork projects set --preset go|python`
  sets a full implementer allowlist as plain patterns, with the check command's
  pattern from the same call. `--allow` adds a pattern to the role's list (from
  the built-in default when the role has none) and skips a duplicate, and
  `--replace-allow` replaces the list as `--allow` did before (owner decision
  2026-11-07, adj 190). The run plan, the launch confirm and `ork doctor` warn
  of a missing check command or an allowlist that does not fit the project (no
  `go.mod` for the Go default, no Read, Edit or Write, no pattern for the check
  command). A run or wave start on a project with no check command is refused
  unless `ork run` or `ork wave start` gets `--allow-no-check` (adj 191); the
  TUI launch confirm shows the refusal and the fix. While runs are unfinished
  `ork projects set` still changes `cap`, the budgets and the worktree and
  branch patterns, and refuses the other fields by flag name. Raising a
  project's cap starts the queued runs that now fit. Docs updated: `docs/state.md`,
  `docs/design.md`, `docs/guide.md`, `docs/dashboard.md`.

- Daemon and engine wording leftovers (S229; closes the later-notes rows S186,
  S191 and S201): the blocked-wave refusal shows a shared blocker's title once,
  joins names with `and` (`untick S2 and S3, or land S1 and S4 first`) and
  quotes a title plainly. A run stopped after commit drops its spec-check
  directory when its branch is found merged (*proposed*). An unreadable
  `run.json` is an `internal` error for finding actions too (not `not_found`),
  and its message, `the record of run ID is unreadable: WHY`, no longer repeats
  itself or shows the path. The renders error names a file as `NAME (WHY)` and
  says `replaced while being read` for a swapped link. Docs updated:
  `docs/design.md`, `docs/state.md`, `docs/dashboard.md`.

- Correctness sweep (S194): keep a clean role result when the watchdog fires
  in the same tick; refuse swapped FIFO and symlink report/render opens without
  blocking; keep vendor-slot waits fresh with a *proposed* orchestrator-step
  heartbeat; treat a successful item note as success even if its refresh fails;
  and attach owner-answer flag values so dash-leading answers reach slicer intact.

- Claude fallback implementer: the Claude implementer's brief keeps its
  resolved allowed shell commands and adds rules for editing and plain shell
  calls in `## Done when`, including finish steps (*proposed*, S243).
  `ork status` shows the distinct denied-command count and the first denial
  cut to 40 characters (*proposed*); JSON and the TUI stay unchanged.

- Running shows only its Overview and Questions tabs; a wave launch (and a
  single-item Roadmap launch) moves to Running with the new run selected, unless
  an item waits on spec questions or failed (*proposed*, S262). S140's combined
  Waves, Roadmap and Decisions tabs are removed.

- Local model through a vendor CLI (*proposed*, S301, adj 179 to 181, 183,
  186 to 188, 192, 194, 195, 198): a matrix row whose Agent is `claude-local`,
  `codex-local` or `grok-local` runs the launcher of that name as the vendor's
  binary, with the row's model and effort and the daemon's environment; ork
  holds no URL or key, and a cloud `vendor_env` does not reach a local twin.
  Each local vendor has its own out mark, and the three share one pool of four
  slots, spec checks included. A run whose first implementer row is local
  reserves one pool slot for its lifetime and takes no global or project cap
  slot. A local role is stopped after 45 minutes of runtime, machine sleep not
  counted, and falls back to the next row; cloud roles keep the 30-minute
  silence limit. A missing launcher is skipped with a named reason. The
  `grok-local` row's model is `latest`, so the Grok adapter passes no `-m`.
  Local costs show as `local`, with no dollar amount. No role defaults to
  local, and an unreachable-endpoint rule is not part of this change. Docs
  updated: `docs/design.md`, `docs/boundaries.md`, `docs/state.md` and
  `docs/dashboard.md`.
- Planning skips a Grok write row (*proposed*, S268): a plan leaves a `grok` or
  `grok-local` implementer row out (unless the implementer is the read-only
  preset) and names the reason in the plan note, and the matrix view shows the
  row as skipped. A plan with no implementer row left is refused, and a launch
  override with a Grok implementer entry is refused with `bad_params`. Docs
  updated: `docs/guide.md`, `docs/how-it-works.md` and `docs/design.md`.
- Role prompts show the report lines literally (*proposed*, S276): the
  implementer and gate prompts show `Tests: N passed, M failed` and `## Owner
  needed` as their own lines, say a list number is never part of a heading, and
  the other role prompts say the heading is exactly `## Owner needed`. The
  report-shape check is unchanged.
- Shape retry also covers a malformed report that asks the owner (*proposed*,
  S287, adj 277): the role is resumed once in the same session with a brief that
  says to keep its owner question, then the question is asked, or the run
  pauses on shape if the second report is malformed too. The run record's
  pending entry gains `asked` (additive, no migration). Docs updated:
  `docs/design.md` and `docs/state.md`.
- Landing conflicts only in tracking files (*proposed*, S289, adj 292): when the
  merge-in of the base stops with every conflicted file a slicer tracking file
  under the project's `.slicer/slices/`, the pause says both sides changed the
  file, gives the commands to see each side, and says to keep both changes,
  remove the markers and run `ork retry`. A mix with other files keeps the
  generic pause. Docs updated: `docs/design.md`.
- Subcommand help (*proposed*, S290): `ork SUB --help` and `-h` print that
  command's usage block, cut from the one usage text, and exit 0; a group
  prints all its blocks. `ork help SUB` prints the same text and an unknown SUB
  exits 2. `ork daemon run --help` prints `usage: ork daemon run` and exits 0.
  Docs updated: `docs/design.md` and `docs/guide.md`.
- Vendor names on the command line (*proposed*, S291): `--implementer`,
  `--reviewer`, `--architect`, `ork vendor out` and `ork vendor back` read a
  vendor name in any case and store it lowercase, on the CLI and on the
  `run.plan` and `run.start` wire. An unknown name is refused with the list of
  vendors, built from one list in the daemon behind `supportsVendor`. Matrix
  agent names such as `Claude Code` are not accepted there. Docs updated:
  `docs/guide.md` and `docs/design.md`.
- Spec check and a sibling project's writes (*proposed*, S292): the read-only
  fingerprint of the main checkout covers only the paths under the project's
  own root (`git status --porcelain -- .`), so a sibling project's tracking
  write in the same repository no longer fails the check. A write in the
  project's own root, its `.slicer` included, still does. The spec check takes
  no lock. Docs updated: `docs/design.md`.

## v1.0.0 (2026-10-31)

- S209: a project can name `ui_pass_skills` for its Claude UI pass
  (*proposed*, adj 171). `ork projects set NAME --ui-pass-skills a,b`
  replaces the list; an empty value clears it. Only a `claude` UI pass
  gets the brief line advising it to load the named skills. Codex gets no
  skills line, and the neutral role prompt stays unchanged. ork never
  checks skill existence or reads vendor files.
  Docs updated: `docs/state.md`, `docs/design.md`, `docs/guide.md` and
  `docs/glossary.md`.

- S208: the global run cap defaults to 2 busy runs (*proposed*, adj 172).
  An unset or cleared `global_cap` uses 2; an explicit registry value still
  overrides it. A third run queues until a slot frees.
  Docs updated: `PROJECT.md`, `docs/design.md`, `docs/guide.md`,
  `docs/diagrams.md`, `docs/orchestrator-parity.md`, `docs/state.md` and
  `docs/review-2026-10-26-orchestration-trial.md`.

- S24: ork pins and checks a project's slicer contract (*proposed*).
  `ork projects pin NAME --relay N` (N is 10 or 11) runs
  `slicer config relay_contract N --root PROJECT` and reports the pin slicer
  prints; `ork projects unpin NAME` clears it. Neither needs the daemon, and
  ork never writes the pin to `projects.json` (adj 97). `ork doctor` adds
  `contract.projects`: each registered project is asked with its own `--root`,
  and a project fails on `contract_mismatch` or a pin outside the accepted set.
  Engine start refuses a project whose slicer reports `contract_mismatch`,
  with slicer's error naming both versions and no run record. ork now reads
  the contract from `slicer ai relay --json` instead of the first text line.
  The recorded exit code for `contract_mismatch` is 2, not 3. The adj pin is a
  later slice behind adjudicate S45.
  Docs updated: `docs/boundaries.md`, `docs/design.md`, `docs/guide.md`.

- S198: ork accepts slicer relay v11 (*proposed*). The accepted set is v10 and
  v11; v9 is dropped (adj 175). The role prompts are written against v11: the
  gate fails on every `fix` finding (a minor item is `[later]`), and the
  implementer's self-check runs before each review, fix rounds included, and
  reports each check or `n/a`. v11 validation needs the conformance keys
  `role_fallback` and `blocker_wait` and the `gate` entry in `roles[]`; v10
  still needs `vendor_limit`. `stop[]` entries decode as `{key, text}` (v10's
  plain strings still decode). On v11 a gate round closes its ledger step with
  `--phase done --verdict pass|fail`; v10 sends no verdict. The engine's other
  v11 process rules are S204.
  Docs updated: `AGENTS.md`, `docs/boundaries.md`, `docs/design.md`,
  `docs/glossary.md`, `docs/guide.md`, `docs/orchestrator-parity.md`.

- S176: open a role report with `p` in an engine run pane (*proposed*).
  Reports run newest to oldest, then back to the run; `esc` returns at once.
  `run.report` reads only a stored role report name, with regular-file guards,
  terminal controls removed and a 64 KiB bound. Rows carry names only.
  Ledger panes and check logs have no report viewer.

- S177: per-run stop point (*proposed*). `--stop-after commit` on run or wave
  start, or the shared lineup editor's stop row, commits after approval and
  keeps the branch and worktree for the owner to land. The default is `land`.
  Plans confirm the choice; approval prompts, cards and status name it.
  Ready rows keep the slicer land commands; there is no land key or registry
  default.

- S181: wave start and the spec check read slicer's dependency state before
  running roles or admitting any member. A blocked item refuses the whole
  call, naming its blockers, including dependencies selected in the same
  wave. Refusals include blocker titles and a short next step naming what to
  untick or land first. Titles are read once per distinct blocker per call;
  a failed title read falls back to the id. Failed dependency reads still
  prevent launch. Waves keeps the ticks and shows the refusal; the CLI
  refuses before confirmation.

- S175: end a stale ledger run from its pane (*proposed*). On the pane of a
  ledger run that slicer calls stale (no event for 30 minutes), `x` asks
  `slicer relay-run end RUN`, `--outcome stopped --close-steps fail` and
  `End this run as stopped and fail its unfinished steps? [y/N]`, and `y`
  ends the run through the new daemon method `run.end-ledger`. The daemon
  reads the ledger again and refuses a run that is no longer stale, and a
  ledger run that an unfinished engine run owns. Active, waiting and ended
  ledger panes stay read-only. There is no `ork end` shell command.

- S141: approval card follow-ups (*proposed*). `ork check RUN N [ticked|later|open]`
  and `ork fix RUN TEXT` call `run.check` and `run.fix`, so `ork approve` works
  from the shell on a slice with human checks. When the card could not read the
  checks, approval writes a slicer note that says so. The owner's fix note goes to
  every gate round until a gate passes it (a red check or a gate FAIL no longer
  drops it). A note written before a failed save is not written twice. A
  refused owner action no longer leaves an `error:` marker on the run row.
  In the TUI, checks 10 and above are marked by typing the number (digits
  wait for the next digit or enter when the number could be longer); new files
  align with the diff stat; a blank line sets the card's blocks apart above 24
  rows (never taking room the body needs); and the landing line goes before an
  owner finding on a short pane (the push line stays above it). A waiting
  number shows in the hint line, and numbers of 10 or more checks line up.
  Refusals have a new wire code, `refused`: the CLI and the TUI show the text
  alone.

- S139: an empty or missing slice Git section falls back to `ID: slice title`
  from `slicer show` for the commit message. Explicit Git titles keep their
  precedence. There is no pre-launch refusal; retrying a commit pause resumes
  at commit without repeating the finish step.

- S121: renders on the approval card (adj #165, *proposed*). The UI pass
  writes the changed views as text files at 80x24, 120x40 and in ASCII mode in
  `tmp/ui-N/renders/` of the run directory, with the project's own tooling;
  ork has no render code. The card keeps them (plain text without escape
  sequences, at most 24 files of 24 KiB, links not followed, each view's
  80x24, 120x40 and ascii file in that order) and `v view renders` shows them
  in the pane, which then takes the whole body (the Overview rows collapse).
  The card and snapshots hold only each render's name and size; the pane reads
  the text on demand through a new `run.render` call. `run.json` gains
  `card.ui_round`, `card.renders` (name, size) and `card.renders_dropped`.

- S120: finding kinds (adj #163). The reviewer, the UI pass and the gate tag
  each finding `[fix]`, `[owner]` (`[owner blocker]` to block the gate) or
  `[later]`; an untagged finding is a fix. Only fix findings go to the fix
  round. An owner finding is a structured question: it blocks only when
  marked, and otherwise shows in the run pane. A later finding is offered in
  the pane, and `f` then `y` makes ork run `slicer add TITLE
  --discovered-from ID` and `slicer promote` (a Why section from the finding)
  in the project. `run.json` gains `findings[]`; the daemon gains `run.file`.

- S96: first run opens a blank Welcome view. Projects are never seeded.
  The TUI add confirms the exact command, then registers and fetches the
  project. The registry is created on the first add. Empty CLI status shows
  the registration guide; `projects add` without PATH offers the current
  directory in text mode.

- S13: the binary joins the parts. `ork` opens the TUI over the daemon's
  socket and starts the daemon when none answers; `ork status`, `projects`,
  `roles`, `doctor` and `help` go through `internal/cli`; `ork daemon run`
  serves the socket. The start runs `ork daemon run` detached, in its own
  session with its stdio on /dev/null. The TUI's `r` asks the daemon to read
  the project now, and the TUI tells the daemon which project it shows
  (`daemon.Feed` keeps the notice connection apart from the requests). A
  daemon start that races an exiting daemon's lock retries it for two
  seconds.

- S04: the engine core for one slice (`internal/engine`): setup, implement,
  checks, review, gate, awaiting approval, commit and the finish step, run
  against a `Runner` interface (the Claude adapter is S16, the owner surface
  S17), with the slicer ledger, stop rules, owner questions and restart
  reconcile. Run records (`internal/runrec`) hold `writes[]`, every slicer,
  adj and git write, and `locked` slicer writes are retried with backoff. ork
  and `ork doctor` accept a set of slicer contract versions (v7) instead of
  one pin. The role prompts now say ork shows an owner question to the owner
  (and may file it).

- S16: the Claude role adapter (`internal/agent/claude`). Builds the
  `claude -p` command, streams events, classifies the exit (ok, denied,
  unclassified) and saves a raw 0600 fixture candidate for every round that
  is not ok. Tested against a fake `claude` that replays the S01 fixtures.
  Not yet joined to the engine (S17). `clirun` now exports `OwnProcessGroup`
  and `KillGroup`.

- S11: `ork` opens a read-only TUI with project tabs, a badge and bell for
  what needs the owner, and the Overview (Needs you, Running with relays
  started elsewhere, Ready to land). Polls the visible project every 5 s and
  the others every 30 s. Direct.Snapshot now runs its calls at the same time.
  Adds Bubble Tea, Lip Gloss and Bubbles (NOTICE).

- Project docs and definitions: README, PROJECT, glossary, boundaries,
  manual steps, AGENTS. Spec only, no code.
- Dashboard goal: cross-project TUI for roadmaps, decisions and live relays;
  dashboard and state docs.
- Spec review (docs/review-2026-10-18.md) and v1 interview: v1 is the
  monitoring dashboard plus launching slice waves; engine design
  (docs/design.md); 48 owner decisions recorded in adj; license
  GPL-3.0-or-later.
- S03: the daemon (`internal/daemon`), its Unix socket protocol
  (`internal/ipc`) and the first JSON CLI commands (`internal/cli`): status,
  projects add|list|rm, roles print and doctor. Registry version 2 adds
  `daemon_idle_minutes`; version 1 files still load. `clirun` kills a call's
  process group when the call ends, so a grandchild holding stdout no longer
  stalls it. The binary is wired in S13.
