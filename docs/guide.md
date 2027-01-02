# Guide

A walk-through for a new owner: install ork, add a project, run one slice,
run a wave, answer questions, approve and land, and keep an eye on several
projects. The pictures are in [diagrams.md](diagrams.md). The details behind
each step are in [design.md](design.md), [tui.md](tui.md) and
[state.md](state.md).

Citations are `path:line` in this repository. Where a design document calls
a command *proposed* but the code has it, this guide says "built" and cites
the code. Where only a document says it, the guide says so.

## 1. What ork does

ork runs slice relays for you across projects. A slice is one tracked unit of
work in slicer. For each slice ork makes a git worktree, runs an implementer,
runs the project checks, runs a reviewer, runs fix rounds, runs a gate, and
then waits for you. You approve; ork finishes, commits and lands the slice on
the base branch (`docs/design.md:356-361`, `docs/design.md:646-810`). *Proposed
(S331, adj 281):* a run that passes everything lands with no approve step (see
"Approve and land").

What ork owns: the list of projects, a record per run, role reports, and the
daemon (`docs/state.md:8-26`). What it does not own: the roadmap and the
ledger (slicer), decisions (adj) and the code (git). ork reaches those only
through their command lines (`docs/boundaries.md`, `README.md:66-67`).

Two programs make up ork:

- The **daemon** runs the work. It keeps running when you close the TUI.
- The **TUI** and the **commands** are clients. They ask the daemon
  (`docs/design.md:22-24`).

You never start the daemon by hand. `ork` and every command that needs it
start it when nothing answers (`docs/design.md:24-40`,
`cmd/ork/main.go`, `run`). It exits after 10 idle minutes by default
(`docs/design.md:26-29`).

## 2. Install and build

From the repository root, with Go installed (`README.md:40-46`):

    go install ./cmd/ork

Go writes `ork` to `$(go env GOBIN)`, or to `$(go env GOPATH)/bin`. Put that
directory on your `PATH`. *Proposed (S103):* `ork --version` prints the mark
only on a terminal (a character-device stdout). Otherwise its first line is
plain `ork VERSION` (`cmd/ork/main.go`, `run`).

Keep the binary and the daemon in step. After you rebuild, run `ork daemon
restart`. `ork daemon status` shows whether it runs, its pid and build,
whether it is stale, whether roles run and whether the self-host project is
behind main. It never starts a daemon, and exits 0 when none runs. Add
`--json` for structured output. A failed status read omits roles and main
but still shows the build and pid.
A daemon from a different code build makes every command print a warning
that names restart. Clean revisions that differ only in tracking, docs,
root Markdown, tests, root testdata or GitHub configuration do not warn
when a registered repository proves that difference. Embedded prompts still
count; unknown, modified or unverifiable builds keep the warning. Doctor
always shows a daemon line, and shows behind-main even while roles run.
`ork daemon stop` refuses
while a role is running unless you add `--force` (`docs/design.md:41-48`).

When the slicer project is an editable install, protect its landings with a
probe that imports the worktree's source (S353; adj 484,
`land.contract-bump-guard`):

    ork projects set slicer --contract-probe 'PYTHONPATH="$PWD/src" python3 -m slicer ai relay'

The probe runs in the slice worktree before the fast-forward. Its first
output line must name a relay contract ork accepts. A newer contract, failed
command or missing contract line pauses the landing. Update ork to accept
the new contract, then use `ork retry RUN` to probe again and land. The
command must be read-only. Clear it with `--contract-probe ""`. The installed
`slicer` command can still import main, even with `--root WORKTREE`; the
explicit `PYTHONPATH` makes this probe read the worktree instead.

## 3. Check your tools: `ork doctor`

    ork doctor

It prints the path of the ork binary first, then one line per check
(`internal/cli/cli.go`, `usageTemplate`, `docs/design.md:2368-2495`):

- the slicer and adj versions;
- each vendor CLI (claude, codex, grok) and its version. ork runs roles on `claude`, `codex` and `grok` (`docs/design.md:207-216`); grok runs read-only roles in plan mode and write roles under `dontAsk` with allow rules (*proposed*; adj 373, S305). A missing vendor is
  reported and does not fail the check, because ork needs only the vendors
  your lineup uses;
- the slicer relay contract (`slicer ai relay --json`), for the directory you
  run doctor in and for each registered project with its own pin. ork accepts
  v12 and v13 only (`boundary.contract-set`, adj 470); any other version fails.
  So does a project whose slicer
  refuses its pin (`contract_mismatch`); an unpinned project is checked against
  the accepted set alone (`docs/design.md:2412-2422`). *Proposed:* a project
  with adj on is checked the same way (`adj contract --help`). An ok project
  puts the adj column on the next indented line: `adj-json v1 pinned`,
  `adj-json v1 unpinned`, or `adj -` when adj is off. A failed adj check
  names `ork projects pin NAME --adj 1` or `ork projects unpin NAME --adj`;
- each registered project: the path exists, the check command parses, and the
  worktree and branch patterns contain `{id}` or `{id_lower}`;
- the owner ork files spec answers under in adj (`ADJ_DECIDED_BY`, else the
  one set with `ork settings set --owner NAME`), and whether that filing is on
  (*proposed*, S314). It is advisory and does not change the exit code.

`ork doctor` exits 1 when slicer, adj or the contract check fails. Fix those
before you run anything. Advisory project findings do not change the exit code.
A failed `--fix` exits 1.

Doctor also checks the slicer merge drivers named in each project's
`.slicer/.gitattributes`. A missing driver produces a warning and the commands
from `slicer setup-git --root PROJECT`. Run those commands in the project before
starting parallel work, or run `ork doctor --fix`. That option names the missing
drivers in the project header, shows the commands and asks
`Configure slicer merge drivers? [y/N]` for each affected project.
Enter means No. Yes runs the commands in that project and changes the clone's
git configuration (S328, adj 288 and 289). Success replaces the missing finding
with `merge drivers configured: NAME, NAME`; the project shows `[ok]` when no
other warning remains. With `--json`, commands are in
`merge_driver_commands`; confirmation prompts go to stderr. *Proposed (S1647):*
doctor still covers projects added before `ork projects add` configured drivers
(section 4).

The run plan names missing merge drivers too, in the same words, as
`warning: merge drivers missing: NAME, NAME (fix: ...)` in `ork run` and
`ork wave start` and in the TUI launch confirm. It is shown before the start and
does not refuse it; the plan never runs the commands (S348, adj 480).

*Proposed (S1829):* node-gated tests, such as `TestDashboardTimesUseBrowserZone`, skip when node is not on PATH. Run `sh scripts/install-node.sh` once to install a pinned Node LTS into `.tools/node` in the project. The directory is git-ignored, and the script checks the archive's SHA-256 and writes nothing outside `.tools`. When `.tools/node/bin` exists, ork puts it first on PATH for the round check, the slice check, the landing checks and the role sandboxes (`internal/engine/toolspath.go`, `ToolsPathEnv`); when it does not, nothing changes.

ork never reads vendor credentials. Log in with each vendor CLI's own login
(`AGENTS.md`, Project Rules).

## 4. Add a project

*Proposed (S241):* `ork projects list` shows name and path, followed by
the applicable words `adj`, `push`, `ui-pass-skills=a,b` in that order.
With none set the third column is `-`. JSON output is unchanged.

ork needs an existing absolute directory (`docs/design.md:2561-2568`). The
TUI Welcome view offers the current directory only if it holds `.slicer` or
`.adjudicate.json` (`docs/tui.md:31-35`), and the roadmap and ledger
features need slicer. *Proposed (S249):* after registering a directory, run
`ork projects setup NAME STEP [--dry-run] [--json]`. Choose `slicer-init`
for `slicer init`, `relay-roles-init` for `slicer relay-roles init --render`,
`adj-init` for `adj init` and enabling adj in ork, or `adj-off` to disable
adj in ork without calling adj or removing its files. A dry run prints
`would run: COMMAND` and changes nothing. A successful step prints
`ran: COMMAND`, with `(adj on)` or `(adj off)` for adj steps. JSON returns
`{command, done, adj?}`. The tools run in the registered main checkout,
leave changes uncommitted and never receive `--force`. Adj steps refuse
while the project has unfinished runs; slicer steps defer to slicer.

After `slicer init`, run `slicer setup-git` and run the `git config` lines it
prints in the same project. They configure slicer's merge drivers once per
clone, including the generated files and index used during landing. *Proposed
(S1647):* `ork projects add` runs `slicer setup-git` and its lines itself when
the project's drivers are missing; a failure does not stop the add.

Add it in either way:

- **In the TUI.** With no projects, ork opens the Welcome view. Press `+`,
  type an absolute path (a leading `~` works) and press `y` to confirm
  (`docs/tui.md:27-51`). `+` works from every view, and `-` removes the
  selected project (`docs/tui.md:65-83`).
- **On the command line.**
  `ork projects add /abs/path/to/project --name NAME`. With no path in text
  mode it offers the current directory (`internal/cli/daemoncmds.go`, `projects`,
  `docs/design.md:2561-2568`).

After adding a path, the CLI prints advisory `setup:` lines with fix commands
for missing setup. A Python project with `pyproject.toml` and no `go.mod` gets
a `--preset python` suggestion. A missing check command gets both
`slicer config check_command CMD` and `ork projects set NAME --check CMD`
as fixes. The check command is read from slicer first, with the registry as
fallback. These warnings keep exit 0 and apply no settings. JSON output has
the same lines in a `setup` array beside `project`, empty when none apply.

To add every project in a folder such as `~/code`, press `+` in the TUI, type
the folder and press Enter: when it holds projects below it, ork shows a
checklist (space ticks, `a` all, `n` none, `y` adds; Enter does nothing there).
Tracked projects (a
`.slicer` directory or `.adjudicate.json`) start ticked and plain git repos
do not. On the command line,
`ork projects add --scan /abs/folder [--yes]` lists them and adds the tracked
ones after a yes (`docs/tui.md`, `docs/design.md`). Each is named after
its folder. A row is skipped when its path or its name is registered, or when
another row has the same name (a tracked project keeps it ahead of a plain git
repo; add the other with `--name`). The scan looks at 500
folders at most, and says when it stopped.

Other commands: `ork projects list`, `ork projects show NAME` and
`ork projects rm NAME`. Removal is refused while the project has unfinished
runs (`docs/design.md:2604-2608`).

*Proposed (S247):* `ork projects show NAME` prints every setting of one
project in one read: ork's registry entry and global settings, slicer's config
and role matrix, and adj's state. *Proposed (S1623):* the registry block includes
the `auto` switch. It changes nothing. Text leaves out the
`vendor_env` values; `--json` prints the whole result with the `vendor_env`
keys and every value masked as `***`.

The first add creates `~/.config/ork/projects.json`; ork never seeds it
(`docs/state.md:34-36`).

To pin the project's slicer relay contract, run
`ork projects pin NAME --relay 12` (v12 or v13, adj 470). ork runs
`slicer config relay_contract 12 --root PROJECT` and prints the pin slicer
then reports; the pin lives in the project's slicer config, not in
`projects.json`. On a project with adj off, `ork projects unpin NAME` clears
the slicer pin (`--json` prints `{"project":NAME,"pinned":null}`). On a
project with adj on, that same command clears the slicer pin and the adj pin.
If your slicer serves a different version than the pin, slicer refuses and the
command exits 1 naming both versions; the pin stays set, and `ork doctor`
lists the project as failed until you run `ork projects pin NAME --relay N`
with the version slicer serves, or `ork projects unpin NAME` (on a project
with adj on, that clears both pins), or install a slicer that serves the pin.
Neither command needs the daemon.

*Proposed:* `ork projects pin NAME --adj 1` pins the adj contract. The version
ork accepts is adj-json v1 (`adj contract --help`). With `--relay` and `--adj`
together, ork pins slicer first and pins adj only if that call succeeded, then
prints both pins. The printed adj version is the pin, `adj-json vN`. A
read-back whose pin is not the version adj speaks exits 1 and says the pin
stays set. If adj's call fails after the slicer pin was set, the message says
the relay pin stays set. `ork projects unpin NAME` clears the slicer pin and,
when the project has adj on, the adj pin; that is the recovery after a refused
slicer pin, and the message says so. If the adj unpin then fails, the message
says the relay pin was cleared and the adj pin is unchanged. `ork projects
unpin NAME --adj` clears only the adj pin. A project with adj off is unchanged:
unpin clears the slicer pin only. None of these write the pin into
`projects.json`.

## 5. Set a project's options

The registry holds optional per-project settings. Change them with
`ork projects set` (`internal/cli/cli.go`, `usageTemplate`):

| Flag | What it sets |
|---|---|
| `--check CMD` | the check command ork runs after each implementer round. With none set, `ork run` and `ork wave start` refuse to start unless you add `--allow-no-check`, and `ork doctor` reports it (*proposed*, S265, adj 191). *Proposed (S1564, adj 1096):* a check command with quotes or a substitution gets no allow entry (`internal/engine/perm.go`, `quotedCommand`); the implementer brief names its parts to run one at a time |
| `--no-verify` | with `--check` or `--round-check`: store the command even when ork finds it cannot run in the project's folder. ork remembers it for the project (`no_verify_check`), so runs do not pause at setup on that command; a later `--check` or `--round-check` without `--no-verify` verifies again and clears it. Without it ork checks, without running anything but `sh -n`, that the shell parses the command, the first word of each command is found, and the plain file names the command lists (`App.slnx`, `scripts/test.sh`, not flags, globs or `./...`) exist in the folder the check runs in, and refuses a command that fails, naming the file and the folder (*proposed*, S295). A run whose check cannot run pauses before round 1 with the same line; to fix it, `ork stop ID`, `ork projects set NAME --check CMD`, then `ork retry ID` |
| `--round-check CMD` | a faster command for the checks after implementer rounds (*proposed*, S285). Your `--check` command still runs in the landing re-check and, when it differs from the round command, after a green round check, before the review or the gate. Refused only while the project would have no `--check` command (a saved one is enough); empty clears it; refused while the project has unfinished runs. A round command that exits 2 and whose output says run followed by the check command makes ork run the check command instead |
| `--slicer-check CMD` | a command that runs in the worktree after the installed `slicer check` in every check, such as `PYTHONPATH=src python3 -m slicer check --json` for the slicer project; its output is logged beside the installed check for the reviewer, and the installed check stays the gate (S1197, adj 979). Empty clears it; refused while the project has unfinished runs |
| `--check-minutes N` | minutes the check command may run (default 10; `internal/engine/states.go`, `runChecks`, `docs/state.md:87-89`) |
| `--worktree-pattern P` | worktree path; must contain `{id}` or `{id_lower}` (default `.worktrees/{id}`) |
| `--branch-pattern P` | branch name; same rule (default `{id}`) |
| `--cap N` | how many runs of this project may be busy at once (unset means no project cap) |
| `--budget-minutes N` | run-time budget per slice |
| `--budget-tokens N` | token budget per slice |
| `--push on\|off` | push the base branch after landing; off by default. This is the existing landing switch (adj 162, `landing.in-ork`) |
| `--wake-commit on\|off` | commit tracking files on a relay wake (`ork wait --wake`) and on an autopilot pass (S1594, proposed); off by default (S803, adj 806). A started run does not read it, so it may change while runs are unfinished |
| `--file-later on\|off` | file every open later finding as a slice on a relay wake (`ork wait --wake`) and on an autopilot pass (S1594, proposed), through `run.file`; off by default (S809, adj 808, decided). A started run does not read it, so it may change while runs are unfinished. With it off, the owner files them with `ork file RUN N` or the run pane |
| `--wake-refile on\|off` | re-file an ID clash with origin on a relay wake (`ork wait --wake`) and on an autopilot pass, as `ork refile P` does, after the tracking commit and before the push (S1821, adj 1220); off by default. With it off, the wake only reports the clash. A started run does not read it, so it may change while runs are unfinished |
| `--auto-land on\|off` | ork approves and lands a run whose gate passes with no open owner finding, no change answer without a fix round (S1881) and a green check, with no `ork approve`; on when unset, `off` is the opt-out (*proposed*, S331, adj 281). Refused while runs are unfinished: a started run reads it at its gate |
| `--auto-answer on\|off` | ork answers an owner question that a role marks `Routine: yes` when it has no decision key and its recommended option is a keep option, with that option, and `ork show` marks the answer as ork's; off unless set on (adj 1270, S1899). Refused while runs are unfinished: a started run reads it when a role's report asks the owner a question |
| `--auto-answer-routine on\|off` | ork answers an owner question that a role marks `Routine: yes`, under the owner's standing delegation (S2142, adj 1410): a keyless question with any recommended option, or a keyed one whose key is not in a major area (stack, release, scope, boundary, vendor, launch), when adj files the answer as `ork-autopilot`; ork also decides a spec draft whose questions are all routine (adj 1451). Off unless set on. Refused while runs are unfinished, as `--auto-answer` is |
| `--bell on\|off` | the terminal bell for the project's runs and counts; on when unset (*proposed*, S224). Allowed while runs are unfinished; the TUI reads it at start, so restart ork to apply it |
| `--mute on\|off` | *Proposed (S1204):* leave the project's asks (open records, held items, spec questions) out of `ork status`, which shows `NAME (muted)`; they stay open. Off when unset. Allowed while runs are unfinished. A mute also leaves them out of the web dashboard (adj 1161) and the TUI's Needs you list (adj 1162); the TUI reads it at start, so restart ork to apply it there |
| `--notify CMD` | *Proposed (S311):* run this executable when a run needs the owner or lands; `--notify ''` clears it. The whole value is one executable name or path, including spaces, with no arguments or implicit shell (adj 358). Allowed while runs are unfinished (adj 279). `ork projects list` and `ork doctor` display it; doctor warns if it cannot resolve to an executable |
| `--ui-doc PATH` | the project's UI design doc, relative to the project; the UI pass reads it |
| `--ui-pass-skills A,B` | comma-separated skill names stored in `ui_pass_skills`; only a Claude UI pass is advised to load them (*proposed*, S209) |
| `--reviewer-scripts A,B` | comma-separated project scripts, stored in `reviewer_scripts`, that a claude or claude-local reviewer and gate may run as `python3 -I -B WORKTREE/SCRIPT`, alone or with any arguments (on claude-local the approval hook still denies an argument that names a path outside the worktree); `''` clears it. A started run reads it, so the call is refused while runs are unfinished (*proposed*, S1123, adj 1266) |
| `--feedback-for TOOL[,TOOL]` | tool names whose tool feedback this project receives instead of the project registered under that name, for example `ork projects set slicer-go --feedback-for slicer`; `''` clears (*proposed*, S1763) |
| `--spec-check-rows rNN,rNN` | the matrix rows the spec check runs on, in order: the first with an adapter runs, the next is its fallback; **a row listed here leaves every run's reviewer and gate chains**; `""` clears it, and with none set ork uses every row the matrix's `Spec check row (rNN)` rules name, in rule order (*proposed*, S258) |
| `--local-trial SIZE:N` | a counted local size trial (S2211; adj 1458, adj 1459): the next N well-specified slices of size S, M or L with effort 1 or 2 and a Files path go to the local implementer whole, without carving, until the count is spent; a plan reads it, so it may change while runs are unfinished; `''` clears it |
| `--dry-run` | takes no value: every check a real call runs, including the busy check, still runs, and the output shows the project as it would be saved, without saving it; it still needs a field flag, so `--dry-run` alone is a usage error (*proposed*, S248) |

`ork stats [PROJECT] --trial` reports a project's trial runs beside the
haiku figures for the trial size, with the runs left counted from the
marked run records; it is a separate read from `--score`, `--usage` and
`--friction`.

*Proposed (S311):* the notification executable runs in the project directory
with `ORK_EVENT`, `ORK_PROJECT`, `ORK_RUN`, `ORK_ITEM`, `ORK_STATE`,
`ORK_REASON` and `ORK_NEXT` in its environment. `ORK_EVENT` is `question`,
`awaiting-approval`, `paused`, `stopped` or `landed`; for the autopilot (*proposed*, S1985) `auto-question`, `auto-summary` or `auto-failure`, where `ORK_PROJECT` lists the projects that share the command in a summary. An autopilot project's `question` waits until a pass finds work stalled. `ORK_STATE` is the raw
run state. Reasons are cleaned to one line without terminal controls.
`ORK_NEXT` holds the next owner command when one is available. Use an
executable wrapper script when the integration needs arguments.
Each fresh transition into a need is attempted once, including across daemon
restarts (adj 359). A later question, pause or approval in the same run
notifies again; same-state polls do not repeat an occurrence. Setting the
command does not notify for an existing state.
Delivery runs independently of the slice, has a ten-second timeout, and
logs a failure without retrying or failing the run. Daemon shutdown cancels
and joins outstanding deliveries. A recorded attempt may be lost if the
daemon exits before delivery; notification is best effort. The `failed`
event waits for a ledger read, as with `ork wait`.

Give one flag value, for example `--ui-pass-skills tui-design,frontend-design`.
The list replaces the previous list; `--ui-pass-skills ""` clears it.
The CLI trims whitespace around each comma-separated name, so `a, b`
stores `["a","b"]`. The shared validator refuses blank names, commas,
leading or trailing whitespace, NUL, CR and LF on every settings and registry
load or save path. Errors quote the bad name and identify a blank item's
position (counted from 1); `a,,b` and `a,` report blank item 2.
ork does not check whether a skill exists or read vendor files. With no list, the UI pass
gets only the neutral prompt; a Codex UI pass always gets no skills line.

The slicer project's affected-test selector is the example for `--reviewer-scripts` (S1181, adj 1295). The owner runs `ork projects set slicer --reviewer-scripts tests/affected.py` while slicer has no unfinished runs. The list replaces the previous list, so the command names every script to keep. A claude or claude-local reviewer or gate of a later run can then run `python3 -I -B WORKTREE/tests/affected.py --run --lines FILE:N-M`, where WORKTREE is the run's worktree. That lets it do the part of a HUMAN CHECK that needs this command. The setting admits only that form, with `-I -B` and the full worktree path.

An empty value or 0 clears a field. While the project has unfinished runs the
command is refused, except a call that sets only `--cap`, `--bell`, `--mute`,
`--budget-minutes`, `--budget-tokens`, `--worktree-pattern`, `--branch-pattern`,
`--build`, `--wake-commit`, `--file-later`, `--wake-refile`, `--ref-bundle`, `--feedback-for` or `--local-trial`, which no running
slice reads (*proposed*, S265). The refusal names the fields it will not change
now; set them after the runs finish or stop. The daemon needs no restart: the
next run uses the new values (`docs/design.md:2704-2716`, `docs/state.md:188-211`).

Three more fields take repeatable flags (*proposed*, S174):

| Flag | What it sets |
|---|---|
| `--env-line LINE` | an environment line for the role briefs; the lines given replace the list, and one empty `--env-line ""` clears it |
| `--ref-bundle PATH` | a reference file that ork copies read-only into every run's refs dir at launch (S1420, adj 1014); the paths given replace the list, each absolute and clean, a regular file, with distinct base names, and one empty `--ref-bundle ""` clears it |
| `--permission ROLE=read-only` | the role's preset; `--permission ROLE=` removes the role's entry, so the default applies |
| `--preset go\|python` | the implementer's full allowlist for a language, written as plain patterns with the check command's pattern from the same call; for a Python project run `ork projects set NAME --check "python3 -m unittest discover -s tests -t tests" --preset python` (*proposed*, S265) |
| `--allow ROLE=PATTERN` | adds a tool pattern to the role's list, starting from the default list when the role has none, and skips a pattern already there (*proposed*, S265, adj 190; before S265 it replaced the list) |
| `--replace-allow` | with `--allow`, the patterns of the call become the role's whole list; it needs `--allow` and cannot go with `--preset` for the implementer |
| `--vendor-env VENDOR:KEY=VALUE` | one environment variable for a vendor's processes; `--unset-vendor-env VENDOR:KEY` removes one |

The presets include git ls-files, git mv, git rm (plain and `git -C` forms)
and non-recursive rm (adj 478), and `git -C` grep, pinned to the worktree
(S779, adj 793). Existing stored lists keep their patterns. An implementer or part also runs the exact `python3` command of each Check line whose script the run's base commit holds, for that run only (S1119, adj 1246). An implementer or part of a slice whose Files section lists a `go.mod` path also gets the four exact `go mod download` and `go mod tidy` entries, plain and pinned to the worktree with `go -C`, for that run (adj 1468).
Run `ork projects set NAME --preset go|python` again to replace the list
with the current preset, or add an entry with
`--allow implementer=PATTERN` (adj 190). The approval hook checks paths and
recursive rm flags for claude-local roles and for cloud Claude write roles
(`launch.cloud-remove-paths`). For cloud it denies paths outside the
worktree, a recursive rm and a removal it cannot check, and, for both kinds of role, a Grep with no path or with the worktree root as its path unless its glob is `!**/{.slicer,decisions}/**` (adj 1470) and an `rg` call that no allowlist entry grants, whose denial directs the role to the Grep tool (S1847, adj 457), and leaves every
other call to the CLI's own allowlist: it asks no owner questions and applies
no Read cap (`launch.cloud-hook-scope`, `launch.cloud-hook-passthrough`). A single `git diff --no-index` command (also with `-C DIR`), with no shell operators, may name `/dev/null` (`launch.dev-null-argument`, adj 1494).
Cloud Claude also receives conservative
recursive rm deny rules; their runtime behavior is unprobed.

*Proposed (S346; adj 479):* when a run's implementer was denied a call that you
want to allow (`ork show RUN` names the denied calls and, *proposed* (S1731), the reason the approval hook gave for each shown one), retry the run with the
pattern: `ork retry RUN --allow "Bash(git mv*)"`. Repeat `--allow` to grant
several. The grant goes to that run's implementer only (and the lead or parts of
a split run, less the slicer writes for a part); the reviewer, the gate and the
other read-only roles stay read-only, other runs of the project do not get it,
and the registry is not written. It works on a paused run and on a stopped run
you resume, also while other runs of the project are running. The run keeps the
grant for its later rounds; `ork show RUN` lists it as `granted: ...`. A blank
pattern, or one with a newline or a NUL byte, is refused before anything
changes, and so is a project whose implementer is `read-only`. To change the
default for every run, use `ork projects set --allow implementer=PATTERN`; it is
refused while the project has an unfinished run, so set it once none is left.

A role or a vendor key changes alone, so you do not retype the others. ork's
text output and error messages name vendor variables and never print their
values; `--json` of `projects list`, `projects show` and `projects set` prints
the vendor keys and masks every value as `***`. `projects.json` keeps the real
values, because a run reads them from it, and ork writes it at mode 0600 (an
older file is tightened at its next save). Still do not put secrets in
`vendor_env` (`docs/state.md`). When a vendor has no keys left, `projects set`
prints `vendor_env=VENDOR:(no keys)`. A refusal about a role starts with
`permissions.ROLE:`, and an unknown role lists the valid roles.

Three settings belong to the whole registry. Change them with `ork settings set
[--global-cap N] [--local-slot-cap N] [--daemon-idle-minutes N]` and read them
with `ork settings show`. `global_cap` defaults to 2, `local_slot_cap` (the most
local rounds at once, over all projects; adj 1342, S2138) to 2 and
`daemon_idle_minutes` to 10; 0 clears one. Unlike `projects set`, `settings set` works while runs are unfinished, and
a higher cap starts queued runs at once. `ork settings show global-cap` prints
just the effective value (`2`), and `ork settings increase --global-cap 1` or
`ork settings decrease --global-cap 1` steps an integer setting and prints the
new value; a result below 1 is refused (*proposed*, S1777).

*Proposed (S314):* two more settings say who you are to adj. `ork settings set
--owner NAME` stores your name once for all projects (an `ADJ_DECIDED_BY` in
the environment of the caller still wins). With a name known, the answers you
give to spec questions are filed in adj under it, for each question that has a
decision key and an adj-enabled project, and only when you picked one of the
offered options (a typed answer stays in the slice). `ork settings set
--file-answers off` turns that filing off. Without a name nothing is filed and
one notice says `no owner set; run ork settings set --owner NAME`. `ork
doctor` shows the owner and whether spec answers are filed.

## 6. The role lineup

Which model runs each role comes from the role matrix, which slicer owns.
ork does not edit it. Read it in ork: press `m` on the Roadmap, or run

    ork roles matrix PROJECT

Both show slicer's matrix text and a short `ork` section that says, row by
row, what ork does with it (the pane puts the `ork` section first, the command
puts slicer's text first): `used as claude`, `used as codex` or `used as grok`
(a Grok Implementer row too, *proposed*, S305), `skipped: no
adapter for AGENT`, `UI pass row` for every reviewer row that a rule or the
project's `ui_pass_rows` names, `Spec check row` for every row that a rule
or the project's `spec_check_rows` names, and `Spec draft row` (*proposed*, S2229, adj 1484) for every reviewer row that only a `Spec draft row (rNN)` rule names (the spec draft and carve run on it, apart from the spec check), `used as claude`, `used as codex` or `used as grok` for a Gate row,
or `skipped: no adapter for AGENT` when that row's agent has none, `not run by ork` for the Orchestrator
row (ork is the orchestrator), and `not used: ork has no role ROLE` for any other
role. The view is read-only. Change the matrix with
slicer:

    slicer relay-roles show --root DIR
    slicer relay-roles add|set|remove|move|rule-add|rule-edit|rule-remove

To make other projects' matrices the same as one project's (*proposed*,
S261), copy it:

    ork roles matrix copy ork adjudicate --dry-run
    ork roles matrix copy ork adjudicate
    ork roles matrix copy ork --all

The first shows what would change and writes nothing. The second shows it,
then asks `Copy ork's matrix to adjudicate? [y/N]` (Enter is no); `--yes`
skips the question for a script. `--all` copies to every other registered
project, checks all of them before it writes any, and asks per project.
Each project keeps its own spec check and UI pass rows: the rows its
`Spec check row (rNN)`, `Spec draft row (rNN)` and `UI pass row (rNN)` rules name, the rows in its
`spec_check_rows` and `ui_pass_rows` settings and its Local trial rows, and
the rules that name them. A project with no `Spec check row (rNN)` rule is
refused: add one with `slicer relay-roles rule-add` first. The source's own
such rows and rules are not copied. Everything else is replaced, so
rules that describe only the source (ork's, for example, name `internal/tui`)
land in the other projects. Row ids in copied rules are rewritten to the
project's own. The change is left uncommitted in each project; a project
with no matrix is skipped, with the `ork projects setup NAME relay-roles-init`
command to run. It needs a slicer that has `relay-roles apply`.

Every registered project follows ork's matrix unless you unpin it (S2210; adj
1455, adj 1457). A sync runs before a run, a wave or an autopilot pass starts,
and a project with no matrix gets ork's rows and rules at its first sync. The
sync copies the rows that came from ork through `slicer relay-roles apply`,
keeps the project's own spec check and UI pass rows, and commits the two matrix
files as `Sync the role matrix from ork`.

The mark is a digest of the rows that came from ork. Edits to the project's own
spec check and UI pass rows, and to the rules that name them, do not drift the
matrix; an edit to any other row does. So does a first sync with no stored mark
when the matrices differ. A drifted project's syncs write nothing, and its run
plan and `ork status` say so. `ork roles matrix pin NAME` clears the mark, so
the next sync follows the first-sync rule. `ork roles matrix unpin NAME` stops
the sync. `ork roles matrix resync NAME` overwrites the matrix with ork's after
a preview and a `[y/N]` question (Enter is no; `--yes` skips it), first commits
any uncommitted matrix edits, and clears the drift.

A sync that does not write leaves a note on the run's plan, for example when a
spec check holds the spec lock, the checkout is not on main, or a run of the
project is landing; the launch goes on. `ork status` and `ork projects list`
show a drifted or unpinned matrix, and `ork projects show` has a `matrix_pin`
row.

`ork projects set PROJECT --ui-pass-rows r36,r14` selects the UI pass rows
in order: the first usable row runs and later rows are fallbacks. The list
uses matrix row IDs, trims spaces and refuses duplicates and invalid IDs.
`--ui-pass-rows ""` restores the rule defaults (r14 in ork). Every listed
row stays out of reviewer and gate chains. An unfinished run refuses this
setting change.

For the S304 trial only, ork's matrix classifies r35 as the local spec check
row and r36 as the local UI pass row (adj 341, 342). They stay excluded from
reviewer and gate chains even when unlisted. Normal runs use the cloud
defaults. The trial sets `--spec-check-rows r35,r16` and
`--ui-pass-rows r36,r14`, then clears both lists after the trial.

For each slice ork calls `slicer relay-roles recommend ID --well-specified
y/n --split y/n` (with yes and no unless you override them, *proposed*, adj 189;
the spec check holds a slice that is not ready) and turns the answer into the lineup for implementer,
reviewer, gate, and an architect when the lineup has one (the matrix gives one on size L) (`docs/design.md:189-208`, `docs/design.md:485-488`,
`internal/slicercli/write.go`, `RecommendRoles`). A matrix row for a vendor ork has no adapter
for is skipped; ork runs `claude`, `codex` and `grok` (`docs/design.md:207-222`)
and the local launchers `claude-local`, `codex-local` and `grok-local` when an
executable of that name is on PATH; a missing launcher is skipped with its name
in the plan's note (`docs/design.md:2785-2789`). Grok
runs read-only roles (reviewer, gate, architect, spec check) in plan mode and
write roles (the implementer) under `--permission-mode dontAsk` with `--allow`
rules (adj 373, S305, *proposed*): `Edit` becomes `search_replace`, `Write`
becomes `write` and a `Bash(...)` entry passes as it is. A plan keeps a Grok
implementer row, and a launch override may name Grok as the implementer. The
rules do not contain Grok; ork relies on the tree fingerprint, the project
check, review and the gate. A matrix model written `FAMILY@latest`, such as `gpt-*-sol@latest` or
`grok-*@latest`, runs the newest model of that family: ork reads the vendor's
model list when it builds the plan and shows the result in the lineup (*proposed*,
S244). The plan, the launch pane and the lineup editor print such an entry as
`latest (resolves to MODEL)`, for example `codex latest (resolves to
gpt-6.2-sol) medium`, in place of the model name; the Waves lineup column shows
the compact `MODEL (latest)`; the lineup editor's custom
fields start from the text that was asked for (`gpt-*-sol@latest`), so keeping
the field asks for the latest again (*proposed*, S245). A bare `latest` is refused. A model without `@latest` is passed as written.

At launch you can change the lineup and the budgets for that one run. The
matrix stays as it was (`docs/design.md:196-201`). In the TUI the key is `e`
on the Waves view (section 9), or at the Roadmap launch confirmation.
To plan a split slice or one that is not well specified, use the command line:
`ork run PROJECT ID --split y` or `ork wave start PROJECT ITEM... --well-specified n`.
The TUI always plans well specified and not split; `e` edits the lineup, not
these two inputs.
On the command line, `--implementer`, `--reviewer` and `--architect` take
`VENDOR:MODEL:EFFORT`. The vendor name may be in any case (`Claude` and
`claude` are the same) and ork keeps it lowercase; an unknown name is refused
with the list of vendors. Repeat a role flag to give its whole chain, primary
first; `--architect off` alone drops that role. Gate follows reviewer and the
UI pass stays from the matrix. `--budget-minutes N` and `--budget-tokens N`
set run budgets; zero uses the project default. On `ork wave start`, these
flags apply to every selected item.

## 7. Run one slice

Pick a slice that is ready in the roadmap. A slice that lists its files,
failing tests, steps and checks is "well specified".

**In the TUI.** Open the Roadmap view and select the project. Press `l` to
open the list of ready slices, move to one and press `enter`. ork asks
nothing about well specified or split (it plans as well specified, not split,
*proposed*, adj 189); read the plan (worktree, branch, check command and lineup, plus budgets when overridden;
setup warnings follow the roles, and a project with no check command shows
`check: none` and cannot start, *proposed*, S265).
Before confirmation, ork runs the spec check. While it runs, the launch body
reads `spec check: ID, 1m12s; wait for the confirmation` (*proposed*, S264);
the clock counts from the plan reply, and the status line stays empty. Questions use the same
sitting as Waves: pick with `1`-`N`, or press `t`, type an answer and press
`enter`.
The last answer is recorded before confirmation. `s` or `esc` skips the rest
and closes the launch with `ITEM waits on N spec questions; l starts the
launch again`.
A failed check also blocks launch; there is no skip key. A refusal shows its
message without `refused:`; other errors keep their code. A project with no
spec check row fails with `no_spec_check_row`; the message gives the fix:
`ork projects set NAME --spec-check-rows rNN` or a `Spec check row (rNN)` rule
in the matrix. When the message says "spec draft row", the fix is to change
the `Spec draft row (rNN)` rule with `slicer relay-roles rule-edit`.
Press `e` at the
confirmation to edit the lineup and budgets, `enter` to save and replan, or
`esc` to discard. Replanning an edited lineup does not repeat the spec check.
Press `y` at the confirmation to start (`docs/tui.md:1374-1402`,
`internal/tui/keys.go`, `newKeyMap`).

**On the command line.**

    ork run PROJECT ID [--slivers [--review-each-sliver]]

It plans the slice as well specified and not split, prints the plan, and runs
the spec check before asking `Start this slice? [y/N]` (*proposed*, adj 189).
*Proposed (S241):* before the check it prints
`spec check: reading ID (it runs even with --well-specified)`, then
`spec check: ID ready` for ready items. The call waits for the role to finish.
`--well-specified` and `--split` do not skip it. `--slivers` (*proposed*, S62)
runs the parent's slivers one after another in the parent's worktree and
branch, as one plan and one landing. The slivers are reviewed and gated once,
after the last one, unless `--review-each-sliver` gives each sliver its own
review and gate (S1590; adj 1064, adj 1066). The plan of a chain says which
on its `review:` line. A sliver whose parent slicer does not name, or whose parent is done, runs as a standalone slice in its own worktree, with a plan warning (S1792). A chain of a done parent runs in the parent's worktree, with no such warning. Answer each spec question
with an option number or text. A role's question text is shown as plain
text, and its line breaks are kept. An empty line or end of input holds the
slice and exits 1. A failed check also blocks launch. Other spec-check errors
carry the `spec check failed: ` prefix in text mode; refusals do not. Text
mode prints only `ork: spec check failed: MESSAGE`; the error code shows with
`--json`. A spec check whose report has a shape error, or whose commands were
denied and that gave no valid report, resumes its own session once with the
error before it fails (*proposed*, S266, S2174). A failure after that retry
names the slices and says that checking
again is safe: the check changes nothing. A project with no spec check row
fails with `no_spec_check_row`; the message gives the fix:
`ork projects set NAME --spec-check-rows rNN` or a
`Spec check row (rNN)` rule in the matrix. When the message says "spec draft
row", the fix is to change the `Spec draft row (rNN)` rule with
`slicer relay-roles rule-edit`.
For a script, give `--yes`; it needs no other flag and still runs the spec
check by default. `--well-specified y/n` and `--split y/n` override the defaults (yes and
no). With `--json`, the sitting goes to stderr and
stdout holds one result. A held slice returns
`{"started":false,"held":["ID"]}`; declining the start returns
`{"started":false,"held":[]}` (`internal/cli/run.go`).

Use `--spec-check off` on `ork run` or `ork wave start` to skip the check
for one start (adj 473, `cli.spec-check-skip`). Only `off` is accepted;
it cannot be combined with `--questions` or `--answer`. Ork prints
`spec check: off (--spec-check off)`, keeps every planned item, and asks
the usual start confirmation unless `--yes` is given. With `--json`, that
line goes to stderr. The TUI still runs the check.
A skip produces no new answers' decisions paragraph, local orientation pack
or local carve. Existing cached material is retained. A local slice above
size S still needs its slivers filed before it can start, and the daemon
still refuses unanswered questions from the last check of the same spec.

*Proposed (S312):* `ork run PROJECT ID --questions` runs only the spec check
and prints every open question, numbered with its options, recommendation
and decision key. It records no answers, changes nothing in the project and
starts no run. It exits 3 when questions are pending (the same question code
as `ork wait`, S257), or 0 when none are pending. An item held only by a Check
finding prints its `held:` line and gives 0. The daemon may cache the check.
`ork wave start PROJECT ITEM... --questions` does the same for all items;
the saved-wave form accepts the flag too. When no questions are open, text
mode prints `no open spec questions: S1, S2`; a saved wave with no startable
items names the wave instead.

Answer all questions in one call with repeatable `--answer KEY=LABEL`, which
picks the option whose label is LABEL (trimmed, upper or lower case), plus
`--yes` to confirm the launch. `--answer KEY=N` picks an option by its
position, and other text is free text; a label does not move when the options
change, a number does (*proposed*, S404). A
question without a key uses `#N`, its one-based position within the item.
Quote that address in a shell, for example `--answer '#2=custom limit'`.
Flag order does not matter. A wave requires an item prefix on every answer:
`--answer ITEM:KEY=N` or `--answer 'ITEM:#N=text'`.
The wave listing shows `Decision key: k1 (answer as S1:k1)`. Keyless questions
show `Answer as: #N` for run and `Answer as: ITEM:#N` for wave.
Unknown keys, duplicate keys, empty answers and option numbers outside the
range are refused before any answer is recorded; an unknown key also lists
the accepted keys (the addresses, with the item prefix for a wave) when there
are accepted addresses. Missing answers hold the
whole batch, list the missing addresses, print each missing question in full
with its options and answer address, and exit 3 without recording answers
or starting anything. Answers with no pending questions are refused.
Standard input that is not a terminal is never read for answers (*proposed*,
S404): `printf '1\n1\n' | ork run P ID` with open questions prints every
question with its answer address, prints
`held: ID: input is not a terminal; answer with --answer KEY=LABEL`,
starts nothing and exits 3. An item with a keyless question gets instead the
exact quoted flag for its first such question, such as `--answer '#2=N'`
(`--answer '#2=TEXT'` for a free-text question), where `N` or `TEXT` stands
for your answer; every other open question still needs its own `--answer`.
With `--yes`, `ork wave start` does the same for the whole wave, with the
item prefix: `--answer 'S1:#2=N'` for an item with a keyless question, and
`--answer ITEM:KEY=LABEL` for an item whose questions all have keys.
`--questions` cannot be combined with `--yes` or `--answer`.

With `--json`, these flags add `questions` and `answered` arrays to the one
stdout result. Each question has `item` and `address` plus the existing `ask`,
optional `key` and `text` fields. Use `address` as the left side of `--answer`;
it includes the item prefix for waves. `answered` entries are
`{item,key,answer}`, using `#N` for a keyless question and the recorded
`Label: summary` or free text as `answer`.
Listings and incomplete batches return only `{questions,answered}`, with an
empty `answered` array and no `held` field. The
interactive and piped-input prompts retain their existing behaviour.

For example, to use a Codex primary with a Claude fallback for this run:

    ork run PROJECT ID --implementer codex:gpt-6.1-sol:medium --implementer claude:sonnet:high --budget-minutes 20

The printed plan includes lineup overrides and, when overridden, budgets.
It is the plan confirmed at start.

*Proposed (S241):* the plan prints `push: on` or `push: off` after `stop:`;
the CLI reads the setting and the UI skills from `projects.list`, because the
daemon's plan carries only the project name and path (text mode only).
Fallback role entries end in ` (fallback)`; permissions stay once per role.
The UI role lists configured skills as `  skills: a, b` after permissions.
After the plan, `files:` says whether the slice touches `internal/engine`,
`internal/daemon` or `cmd`, has no engine path, lists no files, or could not
be read. A failed file read does not block launch. A started run prints
`RUNID STATE`, then ``follow: `ork status --project PROJECT` `` and
``stop it: `ork stop RUNID` ``. JSON results keep their existing shape.
The run is now in the daemon. Closing the TUI or the shell does not stop it.

An agent that drives these commands can read `ork ai instructions` for the
`RUN` id rule, the steering commands and the owner-only steps (*proposed*,
S233; section 14).

The roles run in this order (`docs/design.md:391-631`):

1. **setup**: git worktree and branch, and a slicer ledger run.
2. **implement**: one implementer role.
3. **checks**: your check command and `slicer check`. A red result goes back
   to the implementer without spending a review. *Proposed (S239):* when your
   check command exits non-zero, ork runs it once more before it sends the
   round back; if the rerun passes, the round goes on and `run.json` marks the
   check `flaky`. If it fails again, the implementer's brief starts with the
   failing Go tests and their assertion lines. A timeout is not run again.

   *Proposed (S701):* when your check command is a plain `go test` and both
   runs failed with plain test failures (no panic or build error), ork runs
   those tests alone once. If they pass alone, the round goes on and `run.json`
   marks the check `flaky` and names the tests in `flaky_tests`; the check log
   shows the third run. If one fails alone, or the check is anything else, the
   round goes back as before.

   S746: when the branch changes the failing package or a package it imports,
   ork also runs each failing package as a whole, alone, once, after the tests
   passed alone. The round goes on only when both pass, and the check log shows
   the package run too. If the package fails, or the branch changes `go.mod`,
   `go.sum` or `go.work`, the round goes back as before. For this rerun, ork
   does not run the tests on main to compare.

   *Decided (S865, adj 878):* when a test is still red and its test file is
   outside the slice Files list, ork runs it once alone on the merge base. If it
   fails there too, the reviewer's and the gate's briefs say the base was
   already red, once the round check passes.

   *Proposed (S655):* when a red check prints exactly the same log as the
   previous round's although the code changed, ork runs the check once more
   before it starts another implementer. If that run is green, the round goes
   on. If it is red again with the same text, the round still goes back, and the
   implementer's brief opens with a notice that the output may be a replay and
   asks it to run the failing test and report what it saw.

   *Proposed (S285):* with a round check command set (`--round-check`), this
   step runs it instead of your check command, and when it differs from your
   check command a green result is followed by one run of your check command
   before the review or the gate. The landing re-check always runs your check
   command.
   *Proposed:* when your branch
   is behind main and `slicer check` is red only on other items, the round
   goes on to review; ork names those problems to the reviewer, the gate and
   the finish step, and the landing merge and re-check decide them. On a run
   that stops after the commit, ork does not land, so your own landing decides
   them.
4. **review**: a reviewer, and the UI pass beside it on a slice that touches
   the UI. Findings go to one fix round.
5. **architect**: only when the lineup has an architect entry; the matrix gives one on size L (`docs/design.md:485-488`).
6. **gate**: the first line of its report is `VERDICT: PASS` or
   `VERDICT: FAIL`. Two FAILs on one implementer row move the next round to the
   next cloud row of the lineup, and the second FAIL on the last row stops the
   run (*proposed*, S1530; adj 1058, adj 1059).
7. **awaiting approval**: your turn (section 10).

**Writing Check lines.** Before the gate, ork runs each backticked plain
command in the slice's Check section (`docs/design.md`, slice checks). *Proposed
(S419, `checks.prints-nothing-exit`, adj 468):* word a line that finds nothing
as "prints nothing", "must print nothing", "finds nothing", "matches nothing"
or "returns nothing" (case-insensitive; S525). Such a line passes when its
output is empty and its exit is 0, or 1 from `rg`, `grep` or `git grep` (their
no-match code). Output, exit 2 or more, or exit 1 from any other command
fails it. *Proposed (S1775):* a line `test -z "$(gofmt -l DIRS)"` runs as `gofmt -l DIRS` and passes only when it prints nothing. *Proposed (S524, adj 677, `checks.read-only-pipes`):* ork runs a
pipeline of `ls` and `rg` without a shell in the worktree, with one row and
one timeout for the pipeline. No stage may use an environment assignment
prefix, an outside-worktree path, other shell syntax, or `rg --pre` or
`--hostname-bin` (including `=` forms). Exit and ok come from the last stage;
the judged output is every stage's stderr, then the last stage's stdout.
Any stage timeout fails the row. Unsupported pipelines stay orchestrator-run,
judged by their last command. A line not worded that way must exit 0, unless
the words right after its backticked command are "exits N" or "exits nonzero"
(S1315, `checks.expected-exit`, adj 980): then it must exit N, or with any code
but 0. Backticked entries that are not commands refuse a start and hold the spec
check or draft; paths listed in Files that do not exist yet are exempt, so edit Check before
starting again when ork names a non-command entry. Give each command its own
backticked entry, because ork applies the entry's wording to the backticked
command only; an entry whose text names a second command outside the
backticks is flagged the same way. *Proposed (S1007):* so is an entry after a
`Commands:` line that has no backticked command, because ork runs only
backticked commands. *Proposed (S1642):* only a backticked span that starts the
entry runs; a later span, or a span after words, is prose, and the spec check
warns when it looks like a command. Rows run from the project folder inside the
worktree, and `DIR` stays the worktree root. *Proposed (S1312):* when Implement says to rewrap, a backticked `rg` or `grep` entry whose pattern has a space and no `-U`, `--multiline` or `-z` flag gets a warning, because a rewrap can split the phrase across lines; match one word, or use `rg -U` with `\s+` between the words. It shows in the run plan and beside a draft section as a note, and it stops neither a run start nor a draft apply (adj 1370, adj 1375). *Proposed (S1424):* a backticked `rg` entry that counts a literal phrase with `-c`, `--count` or `--count-matches` also gets a warning when a `.md` file the command names or walks wraps that phrase across lines, because the count misses that occurrence there. ork reads those `.md` files itself (adj 1420), and it does not follow symbolic links or apply a `-g` value that holds a `/` or a `{`. This warning is advisory too: it shows in the run plan and beside a draft section, and it stops neither a run start nor a draft apply.

*Proposed (S1758, `checks.child-items-trigger`, adj 1553):* a Check that says "parent
ID" for its own item makes its runnable `slicer list` rows that expect exit 0,
with no empty-output requirement and no `--parent` flag naming another item,
red while the item has no children, even when the command exits 0.

*Proposed (S666, `checks.dir-placeholder`, adj 724):* `go -C DIR test ...` in a
Check line runs in the slice's worktree. Before it runs a line, ork replaces an
unquoted `DIR` word, or a `DIR/` prefix, with the absolute worktree path. The
exception is the DIRS of a whole `test -z "$(gofmt -l DIRS)"` line, where DIR
and a `DIR/` prefix are replaced too (S1788, adj 1566). A word that only
contains `DIR`, such as `DIRECT`, and a quoted `"DIR"` stay as written.

## 8. Watch it

The Overview shows **Needs you** first, then **Running**, then recent and
ready slices. Each Running row shows the role at work, the stage bar and when
ork last heard from it. `!` after 10 minutes and `!!` after 30 minutes without
an event mark a slow or stale run (`docs/tui.md:503-506`). `enter` opens
a run's pane with the role tree, the live output and the actions.

When Codex runs out of credits or hits a limit, ork marks it out for 60
minutes (S169, *proposed*): the status line shows `codex out until 17:02`, and
new rounds start on the next row of the chain on another vendor, if there is
one. Only one Codex role runs at a time over all runs (spec-check rounds are
not counted); a run that waits for the slot says `waits for codex` on its
Running row. `ork vendor` lists the vendors that are out, `ork vendor out NAME
[--reason TEXT] [--until TIME]` marks one until you say it is back, or until
TIME (S299, *proposed*), and `ork vendor back NAME` clears it. TIME is `HH:MM`
(the next time the clock shows it), `YYYY-MM-DD HH:MM` in your zone, or a full
date and time with a zone such as `2026-11-04T07:12:00+01:00`. It must be in
the future. When the end is not the day the mark began, the footer and the list
show the day too (`codex out until 4 Nov 07:12`), and the year when that
differs. The list also shows the day of a start that is not today. `ork vendor`
shows no vendor out until a role of that vendor fails, because ork learns the
end time only then (adj 705). With none out it says so and names `ork vendor
out NAME --until TIME`, which sets the end before a failure.

Marks you set are kept in the state directory, so a daemon restart or an idle
exit does not lose them. A mark whose end passed while the daemon was down is
not brought back. The marks that ork makes on its own (60 minutes, 120 for codex, set per vendor with `ork settings set --vendor-out-minutes VENDOR=N`; S1533, adj 1043) are not kept,
and a restart clears them. ork does not read a reset time out of a vendor's
message, so give the end yourself.

When a vendor account is cancelled, move its role matrix rows behind a row of
another vendor and note the date on them (`slicer relay-roles`). Then, before
the end date, run `ork vendor out NAME --reason TEXT` with no `--until`. The
mark has no end and a daemon restart keeps it, so a new round that would start
on one of those rows takes a later row on a vendor that is in, if there is one.
The skip looks only at later rows. When there is none, for example after the
rows before a retired row fail, ork still tries the retired row, and a failed
login there stops the run. A run plan still reads the vendor's model list for a
`FAMILY@latest` row of that vendor, and a list that fails or has no match
refuses the plan, so pin each retired row to one model name. This project's
Grok rows are pinned to `grok-4.7` (adj 1028). The grok accounts end on
2026-12-09 (adj 380): on 2026-12-08 run
`ork vendor out grok --reason "accounts end 2026-12-09"` and check that
`ork vendor` prints `grok is out until back`. The mark does not cover
`grok-local`, which stays in use (adj 381).

On the command line, `ork status [--project P]` prints the same counts and
rows, plus open spec questions, which the TUI does not show yet.
*Proposed (S340, adj 475):* an item whose spec check left questions open
shows one line after the open adj records and held items, such as
`S1  2 open spec questions: a.b, c.d (answer: ork wave start P S1 --questions)`,
and each question counts in needs you. The line goes away once the questions
are answered or the spec changes; an item that waits on an adj record shows
that record instead. Answer with `ork wave start --answer` or
`ork run --answer`; a daemon restart asks again. *Proposed (S1985):* for a
project on the autopilot, `ork status` puts its open adj records, spec
questions and paused question runs under `blockers:` and `held:` groups, and
leaves out an empty group. A blocker holds work, and is listed once work
stalls. A paused question run has `(blocker)` or `(held)` after its state.
A run the owner answered waits for a slot, so it has no group. *Proposed (S308):* `ork status` also lists stale manual relays, marked `stale`,
and includes them in the active-relays count. Recently ended manual relays
are not listed. It prints a line such as
`codex is out until 17:02 (since 16:02; reason)` for each vendor that is out.
Under the row of a run whose role or checks step is
running, it prints `working: implementer round 2, 14m (last output 2m ago,
slept 1h03m)` (S235, *proposed*): how long the step has run, how long ago the
role last sent output, and how long the machine slept meanwhile.
*Proposed (S285):* under a run with a check row, it first prints `last check:
CMD (ok|red, round N)`, the command of the newest check, so you can tell the
round command from the full one. *Proposed (S325):* the TUI run pane shows the
same line, dim, under the stage bar and above the run tree. *Proposed (S240, adj 526):* the first line
reads `NAME: needs you N, in progress M, active relays K`. A run's row starts
with its `ork-` id, the `RUN` that `ork approve`, `ork answer`, `ork retry` and
the other commands take; a row that starts with `relay` is slicer's, and its
`run-` id is not a `RUN` (a command given one says so). Each run row says when its
state began, as `waiting since 00:55 (2h10m)` or `updated 02:41 (4m ago)`. A
question with several lines prints one line per line, then ``next: `COMMAND` ``
(the command in backticks, like the `file it:` hint).
Every open finding that `needs you` counts has a `finding RUN N ...` line.
Add `--json` to any command for scripts (`internal/cli/cli.go`, `usageTemplate`,
`internal/cli/cli.go`, `ExitUsage`).

*Proposed (S318):* `ork status --summary [--project P]` shows one project's
Running, Needs you, Blocked and Next sections. Without `--project`, the current
folder selects the registered project. Each section shows up to five rows and
`+N more` for the rest; an empty section says `none`. Running names the run,
item, state, current vendor and role round, and elapsed working time. Needs you
names open adj and spec questions, approval and paused runs, and human checks
marked `later`, with commands to inspect or act on them. After approval, the
summary keeps the check text and points to `ork show RUN` for run details.
Landed checks also live in
`human-checks-todo.md`. Blocked uses slicer's dependency reasons and items flagged
`needs-owner`. Next starts with slicer's next item, followed by unblocked items
in slicer's order, excluding held items, with a note for existing open spec
questions. ork does not
score items or compute dependencies. `--json` has `project`, `running`,
`needs_you`, `blocked` and `next`; each section has `rows` and a `more` count.
Text wraps each logical row at 80 columns, with two spaces on its first line
and four on continuation lines. JSON keeps each row whole. Runs awaiting
approval point to `ork approve RUN`; other needs-you runs point to `ork show RUN`
for the reason and next steps. Failures reading items or open adj records, or
slicer status or deps, are errors rather than empty sections. Failed snapshot
parts the summary does not read do not prevent it from printing.

### Wait for a change

*Proposed (S257, S403, S803, S809):* `ork wait [RUN...] [--until STATE,...] [--timeout D]
[--project P] [--stage] [--wake]` blocks until a run changes, so a script or an agent
does not poll `ork status`. `--wake` prints a short status of one project and, when
the project settings say so, files every open later finding as a slice (`file_later`,
off by default, S809, adj 808, decided; a filing needs a clean checkout on `main`, level with or behind its upstream, and commits and pushes one commit through the publish step, showing the reason and filing nothing when the checkout cannot take the write, with a `warning` on the file step when the fast-forward fails), then commits its tracking files
(`wake_commit`, off by default, adj 806), then re-files a clash with origin
(`wake_refile`, off by default, adj 1220; with it off, the step only reports the clash), then pushes the main checkout (`push`,
the existing landing switch, adj 162, `landing.in-ork`), before the wait and again
after it. A blank line separates each tick from the wait's own lines in text
output (S822, adj 865). Without
`--wake`, `ork wait` stays a read. The question exit code stays 3, also when the
after tick fails; a failed `project.wake` call on that tick prints as an `error:`
line under `wake P`, and any other wait code becomes 1. The outer
session uses `ork wait --project P --wake --until question,stopped,landed --timeout 1h`.
With one RUN it prints `RUN STATE` (for a pause
also the pause kind, the question title and decision key of a question, and
`next:`), exits, and the exit code says why:

| Code | Meaning |
| --- | --- |
| 0 | a run changed state, or entered a state in `--until` |
| 3 | a run is paused on an owner question |
| 4 | nothing is active: every run is final or unknown, or the project has no unfinished run |
| 5 | `--timeout` passed with no stop condition |
| 6 | `--stage`: a role round ended, and no run changed state |
| 1, 2 | failure, usage error, as every command |

When one read has several results, 3 wins over 0, and 0 over 6.

- Without `--until`, any change of the run's state from the first read ends the
  wait. Output from a running role does not change the state, so it does not
  end it.
- With `--until`, the wait ends when the run is in one of the listed states,
  also at the first read. The states are `question`, `awaiting-approval`,
  `paused`, `stopped` and `landed` (a committed run that ork landed); the list
  is in `docs/state.md`. There is no `failed` state for now: a run's record
  does not say whether a ledger run ended with outcome fail, so `--until
  failed` is an unknown state (S311 can add it later).
- A pending question ends the wait with code 3, whatever `--until` says,
  except when the run only waits for a slot under the global cap, or only
  waits for the daemon (`Wait` is `waiting for daemon rebuild` or `landing
  waits for daemon build`). That run counts as in progress and matches no
  wait state, so one wait stays open until a pause that needs the owner.
  `paused` has the same exception. A pause that needs the owner still matches
  `paused`.
- A run that is final (`committed`, `stopped`) and matches nothing ends the
  wait with code 4 and a one-line message.
- Name several runs (`ork wait r1 r2 r3`) to follow them together. Each read
  reads every followed run. The wait ends on the first read in which at least
  one run is done, and prints one line per run that is done, in the order
  given: `RUN ITEM STATE`, then ` key: KEY` for a question (its state reads
  `question`), then ` next: COMMAND` when there is one. For example
  `r2 S2 question key: cache.store next: ork answer r2 TEXT`. A run that is
  final and matches nothing is dropped, with `r1 is stopped, so nothing is
  active; still waiting on r2` on stderr; when none is left the wait ends with
  code 4 and `nothing is active: r1 stopped, r2 landed`. A name the daemon does
  not know is dropped the same way, as `unknown`.
- Without RUN, the wait follows every unfinished run of `--project P`, or of
  the only registered project, as of the start. A run that starts later is not
  followed. It is a usage error when there are several projects and no
  `--project`. When that is one run, the output is that of one RUN.
- `--stage` also ends the wait when a role round of a followed run ends: the
  number of its role rounds with an end grew since the last read. It prints
  `RUN ITEM stage ROLE round N ended EXIT`, for example
  `r1 S1 stage implementer round 1 ended clean`, and exits 6 when no run
  changed state in the same read. A round that ended before the first read is
  not a stage end. A state change in the same read is printed as a state
  change.
- With `--json` and one run the state it stopped on is one object:
  `{"run","item","state","reason","next","pending":{"kind"}}` (empty fields
  left out). With several runs it is an array of these objects. A stage end is
  such an object with `state` `stage` and `reason` `ROLE round N ended EXIT`
  (adj 460, `cli.wait-stage-json`). A timeout or nothing-active result is the
  usual `{"error":...}` object with code `timeout` or `nothing_active`.
- The wait subscribes to the daemon's change notices. The daemon sends one when
  a run record's state, pending question or ended role count changes
  (`docs/design.md`), so the wait reads at once. It also reads every 30 seconds
  as a safety net. If the daemon connection drops it connects again once (and
  starts the daemon as other commands do); a second drop before a read is a
  failure.

For example `ork wait r1 r2 --until awaiting-approval,paused,stopped,landed;
echo $?`.

## 9. Run a wave

A wave is several slices of one project that start together
(`docs/design.md:175-361`).

**In the TUI.** Open the Waves view (`tab` from Questions). It loads slicer's
suggested waves. For each item you want:

1. Press `space` to tick it. ork plans it at once as well specified and not
   split, and asks nothing (*proposed*, adj 189). `e` edits the lineup, not
   these two inputs; for a split or not-well-specified item use
   `ork wave start PROJECT ITEM... --split y` or `--well-specified n`.
2. Press `e` to edit the lineup or budgets for that run, if you want to.
3. Press `l` to launch. ork first runs the spec check over every ticked item.
   If it has questions, they come one at a time: `1`-`4` picks an option, `t`
   types an answer, `s` or `esc` skips the rest. Items with open questions are
   held back. The Roadmap launch uses the same sitting for one slice
   (section 7); skipping closes that launch.
4. Confirm with `y`. The status line shows `ork wave start PROJECT ID...`
   (`docs/tui.md:1187-1223`, `internal/tui/keys.go`, `newKeyMap`).

**On the command line.**

    ork wave suggest PROJECT
    ork wave start PROJECT ITEM... [--yes] [--well-specified y/n] [--split y/n]
    ork stop WAVE-ID

    ork wave start PROJECT --next [--release-target T] [--wave N] [--yes]

`--next` reads unfinished items from slicer and chooses the first release
target in slicer's list order, then that target's lowest unfinished planned
wave (adj 691-693). It keeps only that
group's first engine-safe parallel set, bounded by the global cap (default 2)
and any smaller project cap. `--release-target T` and `--wave N` override
the choice and require `--next`. ork prints `suggested:` with the selected
ids and `deferred:` with each remaining item's reason (`in flight` for an
item already started). The `suggested:` line names only what slicer has: no
wave number for pass-only data, and `no release target` for items without
one; it ends in `none` when nothing is ready. Nothing ready starts
nothing and exits 1. The selected ids follow the same plans, spec checks and
confirmation as typed ids; `--next` takes only PROJECT, not a saved-wave name.
Release target and planned wave come from slicer's current list, with `pass`
as the fallback target. ork stores no copy. `ork status` shows them below
each run's launched wave id; `status --summary` adds `(v1.2, wave 2)` to
Next rows. The Waves screen shows a dim Target column when any visible item
has a target, using `v1.2 w2` or just the target when no wave is set.

**Save a wave and start it by name** (S215, *proposed*). A wave you start
often can be saved under a name. ork keeps the name and the item ids of one
project in `waves.json`, beside `projects.json`, and nothing in the project's
repository:

    ork wave define --project PROJECT NAME ITEM... [--replace]
    ork wave list [--project PROJECT]
    ork wave start [--project PROJECT] NAME [--yes] [--well-specified y/n]
                   [--split y/n]
    ork wave rm [--project PROJECT] NAME

- A name is 1 to 32 characters of `a-z`, `0-9`, `.`, `_` and `-`, starts with a
  letter or digit, and does not start with `wave-`. A wave holds 1 to 20 items
  that slicer knows, each once. A name the project already has is refused
  unless you add `--replace`.
- `--project` is required on `define`. On `list` it limits the output. On `rm`
  and `start` you can leave it out when the name is saved for one project only;
  if two projects each have a wave of that name, ork says so and asks for
  `--project`.
- `ork wave list` prints each wave as `NAME  PROJECT` and then one line for each
  member with its status and title, read from slicer each time. A member that
  has finished shows as `done`; one that slicer no longer lists shows as
  `missing`.
- `ork wave start NAME` leaves out the members that are done, retired or
  missing, and prints `skipped ID: STATUS` for each. It then plans, checks the
  specs, confirms and starts the others exactly as `ork wave start PROJECT
  ITEM...` does, with the same flags for every member. If nothing is left, it
  starts nothing, prints `no item is ready to start` and exits 1. Each run's
  record carries the name as `wave_name`; each start is still a new wave id,
  and `ork stop` takes that id, not the name.
- `ork projects rm PROJECT` drops the project's saved waves.

In the Waves view (S216, *proposed*), tick the items you want and press `w` to
save them under a name: type the name and press `enter` (`esc` cancels). A name
the project already has asks `Replace NAME? [y/N]`. Press `L` for the project's
saved waves, each with its members, their status and titles; `up` and `down`
pick one and `enter` loads it. A load ticks the members that are still to do and
that the table lists, plans them, and names what it left out (done members, and
members slicer's suggestion does not offer, with the reason). It never starts
anything: press `l` as for any ticked set. The start carries the saved name only
when the items you launch are exactly the saved wave's members that are still to
do. It starts as a plain wave, with no name, if you untick or add an item, if a
member is still to do but the table does not list it (blocked, held or
unspecified), or if an item is held for spec questions. The screen does not show
the name, and removing a saved wave stays `ork wave rm`.

A wave may hold only one slice that touches `internal/engine`,
`internal/daemon` or `cmd` (`docs/design.md`, Self-hosting). The suggestion,
in the TUI and in `ork wave suggest`, keeps the first such slice of a wave and
puts each further one alone in the next wave, with the reason `engine: ID`
(S218, *proposed*). Such a slice runs alone unless you tick another slice
with it.

`ork wave spec-ahead PROJECT [--buffer N] [--batch K]` keeps a buffer of specced slices (S863, adj 972). It counts the slices `slicer plan-parallel` can place, and when there are fewer than N (default 8) it runs `ork spec draft --apply --check` on the next K (default 5) open slices with empty sections or no Files (a row with no slice file is left out), in `slicer list` order. It spends model tokens only when you run it. Applied drafts are not reviewed by you (adj 857): each gets a slicer note that starts `spec-ahead (S863, adj 857)`. The note shows in `slicer show ID` and in the `notes` field of `slicer list --json` (add `--all` to include done slices); `slicer find` does not search notes. A draft that applies no section gets no note. While it drafts or checks, it holds one global_cap slot; when the cap is full it skips this tick (S1780).

*Proposed (S1761):* `ork wave tick [P] [--buffer N] [--json]` prints one tick report, for P or, with no P, for every registered project: runs ready to land, free slots against the cap, ready slices against the spec-ahead threshold (default 8), whether the daemon is behind main, the latest main CI run when `gh` is available, open tool-feedback asks and owner questions, then the next actions as data. It changes nothing. *Proposed (S1985):* for a project with `auto` on, the report lists its open questions as blockers and held questions, and asks for an answer only to a blocker.

An unset project cap uses the cloud cap in the tick report (adj 1141).
Unresolved owner questions and tool-feedback asks get read-only inspection
commands; the report selects no owner answer. `next` lists land, answer,
refill, spec-ahead, rebuild-daemon, check-ci and file-feedback in that order,
omitting actions that are not due. Refill needs free project slots and placed
slices; spec-ahead needs fewer placed slices than the threshold. A daemon
behind main gets a rebuild action only while roles are idle. CI that is not
completed successfully, including unavailable CI, gets a check-ci action.
CI is read in each registered project directory. A tick never starts the
daemon when it is down (`internal/cli/wavetick.go`, `waveTick`). The text view prints a count and one short line per tool-feedback ask and owner question; `--json` holds the full records.

Like `ork run`, `wave start` asks the spec-check questions on standard input
unless `--spec-check off` skips the check for this start (also for saved waves),
and prints each plan before it asks to start (`docs/design.md:1958-1973`,
`internal/cli/wave.go`, `startWave`). `ork stop` takes the `wave-` id it prints and
stops every unfinished run in that wave, queued ones included
(`docs/design.md:2045-2051`).

*Proposed (S337):* a caller with no terminal (standard input from a pipe or
`/dev/null`) cannot confirm the start. Without `--yes`, `--questions` or
`--answer`, `wave start` prints the plans and
`not started: input is not a terminal to confirm on; rerun with --yes, or with --questions to see the spec questions`,
exits 2 and runs no spec check, so it makes no model call. Pass `--yes`, or
run `--questions` and then `--answer`. With `--json` it first prints
`{"started":false,"held":[],"no_spec":[]}` on stdout. `ork run` is unchanged.

*Proposed (S241):* when a launch plans two or more items, it prints
`pair rule: ok, no engine slice` or
`pair rule: ok, one engine slice (ID)` before the spec check. Two engine
slices are refused with exit 1 before the spec check, including with `--yes`
or `--json`. `--questions` plans nothing, so it prints no pair rule line and
refuses nothing. A started wave prints its wave id, one `ITEM RUNID STATE`
line per successful item, ``follow: `ork status --project PROJECT` `` and
``stop the wave: `ork stop WAVEID` ``. Item errors stay on stderr. When no item
started, the two commands are not printed.

An item that has no slice spec does not fail the wave (S283, *proposed*, adj
245). `wave start` leaves it out, prints ``ID: no slice spec; run `slicer
promote ID` ``, and starts the others; the exit code is 0 when a wave starts. If
no item is left, nothing starts, it prints `no item is ready to start` and
exits 1. With `--json`, the line goes to stderr and the result has a
`no_spec` array of the skipped IDs beside `held` (`[]` when none). Any other
failure while planning an item still stops the whole command before anything
starts.

Runs start as slots free. The global cap is 2 and a project's cap is its
`cap` setting. A run over a cap waits as `queued`
(`docs/design.md:315-316,330-332`). One failed run does not stop the others.

A paused frontier-primary run holds no slot, so other runs start while it waits
for you. A paused local-primary run (the first implementer row of its admitted
plan is `claude-local`, `codex-local` or `grok-local`) gives its slot in the
shared local pool (`local_slot_cap`, default 2) back while it is paused or
waits for your approval, so a queued local run can start. It keeps its slot through cloud review and gate
rounds and through fix rounds, and it takes no global or project slot
(`docs/design.md:434-444`). Answering or retrying it takes a local slot again;
with the pool full it waits for one, ahead of queued runs, and the same notice,
`ork status` line and refusal of a second answer apply to it as to a
frontier-primary run (`docs/design.md:486`). When you then
answer or retry a frontier-primary run, other than a retry of one paused at its land
step (adj 760), and the project cap or the global cap leaves no room (S274, *proposed*),
the command replies at once with `resume waits for a slot; it starts before queued
runs`. The run stays `paused`, `ork
status` shows
`resume waits for a slot under project cap N; next: ork stop RUN` (or `under
global cap N`), and it
starts as soon as a slot frees, ahead of any queued run. An answer you file in
adj from the TUI is filed at once; only the run's resume waits. A second answer
or retry is refused while one waits; `ork stop RUN` ends the run and drops the
request. Approve, stop and a retry of a run paused in its land step do not wait
for a slot (adj 760). In the TUI the run leaves Needs you and the Questions view
and shows under Running while it waits.

*Proposed (S307, adj 472, adj 511):* `ork answer --wait` and
`ork retry --wait` also wait for a queued resume to get a slot and rest again.
Without `--wait`, and in the TUI, the slot-wait notice still returns at once.
A waiting answer's adj filing finishes even if its client disconnects.
Stopping an answer after its adj filing succeeds reports
`run RUN was stopped; answer filed in adj as #N`.

## 10. Answer questions, approve and land

### Answer questions

A run pauses when a role says it needs you. Questions from every project
appear in the **Questions** view and under **Needs you** on the Overview.

- In the TUI: `enter` opens the run. A digit `1`-`4` loads that option and `y`
  sends it; `t` types a free answer and `enter` sends it. *Proposed (S355):*
  the daemon files the answer in adj when the question has a decision key, the
  project has adj and your name is known (the TUI's `ADJ_DECIDED_BY`, else
  `ork settings set --owner NAME`); `ctrl+a` turns that off for the pane you
  have open.
- On the command line: `ork answer RUN TEXT [--read PATH ...]`. `--read` grants
  read-only access to PATH for the rest of the run; words in TEXT grant nothing
  (adj 1274). A Claude role reads PATH itself; a role of another vendor gets
  a copy of a granted file and a copy of the regular files under a granted directory (adj 1079, adj 1402).
  *Proposed (S355):* the daemon files the answer in adj by the same default,
  under your `ADJ_DECIDED_BY` when set, else the owner setting
  (`ork settings set --file-answers off` stops it, and the CLI has no flag to
  opt out). *Proposed (S237):* the
  command returns as soon as the run has resumed and prints its new state
  (for example `r1 implement`); `ork status` shows the role at work. Add
  `--wait` to wait until the run rests again. `ork retry RUN` works the same
  way, also for a stopped run (S296). RUN is the ork run id; a slicer relay
  run id gets an error that names the ork run. A question that a role raises
  while another role of the run still runs can be answered at once; ork queues
  the answer and applies it when that role ends, and ork answer and ork status
  say the answer is queued (S1861, Jon 2026-12-12).
- Findings tagged owner but not blocking do not pause the run. Answer one
  with `o` in the run pane (`internal/tui/keys.go`, `newKeyMap`).
- A finding tagged later can become a new slice: `f` in the run pane, or
  `ork file RUN N` (`internal/cli/cli.go`, `usageTemplate`).

Spec-check questions (before a wave) are answered in the sitting that opens
at launch. See section 9.

*Proposed (S313):* ork reuses an exact decision key's decided adj option when
it still matches the question's label and summary. It records the reused
answer with `[KEY, adj N]` in the slice and proceeds without asking again.
When the option changed or disappeared, the question shows `decided as X on
DATE` and asks again. An open record holds the item with `waits on adj N` in
the CLI and spec pane; answer it in adj, then run the check again. Questions
for that item wait until its open adj records resolve. Missing records are
asked normally. A lookup failure keeps the question and prints one notice
explaining the failure.

### Approve and land

A slice's Git section names its commit title in double quotes, for example
`One commit on the slice branch, message "S04: engine core".` ork uses the
first double-quoted title. Anything without a double-quoted title, including
an empty or missing Git section, gives `ID: slice title` from `slicer show`.
An explicit empty quoted title (`""`) pauses the run at commit
(adj 485, `git.commit-title`).

*Proposed (S331; owner decision 2026-11-11, adj 281):* there is no approve step
for a run that passes everything. When the gate says `VERDICT: PASS`, no owner
finding is still open and the latest check is green, ork approves the run
itself, runs the finish step, commits, lands and cleans up, with no
`ork approve`. This holds for every project; `ork projects set NAME --auto-land
off` opts one out. Human checks never hold a landing back: ork marks each open
one *later*, and at landing it adds the checks marked later to
`human-checks-todo.md` at the project root, under `## ID (run RUN, DATE)` as
`- [ ] TEXT` lines (a deferred line starts with `[AFTER LAND]`). The file is
created with a header when it is missing, and the section is committed with the
landing's tracking commit. A run goes to the card below instead when the gate
fails, an owner finding is open, a change answer has no fix round yet (S1881), the check is red, the project opted out, the
run was started with `--stop-after commit`, the card could not read the
slice's human checks, or ork could not record the approval (the reason shows on
the run). A landing that pauses (a merge conflict, a red re-check, a failed
push) pauses as before, and `ork retry` carries on with the landing. *Proposed
(S1989):* a push that origin refused only because its base moved is merged,
re-checked and pushed again without you; the pauses that remain are a merge
conflict, a red re-check of that merge (fix it in the worktree, commit, then
`ork retry`) and another failed step.
S910 (adj 890): a re-check that is red only on tracking problems the base
branch already has pauses with `land paused: base-red: ...`; fix them on the
base branch, then `ork retry RUN`. A landing
that already used its one fix round stops with `land blocked: ...; ork retry RUN re-lands with one more fix round`. `ork retry RUN` on that run merges the base branch again and lands when the re-check is green (adj 458, adj 459). A landing
you approve by hand adds the checks you marked *later* to the same file.

When the gate passes and the run does not land by itself, it waits in **Needs
you** as "Approve". Open it.
The approval card shows the gate result, the diff summary, owner findings and
the slice's human checks (`docs/tui.md:836-945`). When you answer an owner
finding with an option tagged `[change]`, ork starts a fix round with your answer
as its note before the run lands (S1881, adj 1169). A `[keep]` or untagged
option, or other text, only records the answer.

*Proposed (S217):* on open and refresh, the card warns about overlapping
uncommitted files in main (excluding tracking files landing handles), or
main being detached or on the slice branch; the warning does not disable
approval, and directory-versus-file clashes are not detected.

- Press the check's number to mark each human check: ticked, then later, then
  open again. `a` works only when none is open.
- `F` opens a fix note. Type it and press `enter`. The run goes through a fix
  round and comes back to the card.
- `v` shows the UI pass's renders, if it wrote any.
- `a` approves. ork runs the finish step, commits, and lands the slice: it
  merges the base branch into the worktree if the base moved, re-runs the
  checks, fast-forwards the main checkout, runs `slicer land`, pushes if the
  project's `push` setting is on, and removes the worktree and the branch
  (`docs/design.md:646-810`).

Each specialized render section appears only when the worktree has its
render test. For missing tests, the brief gives a generic `## Renders`
section pointing to the project's `AGENTS.md` and docs. Use only that
tooling. If it cannot render a view without changing the tree, write no
file for that view and say so in the report.

For ork CLI text views, the UI pass brief gives this command with the role's
renders directory in place of DIR:

    go test ./internal/cli -run TestRenderCLIViews -renders DIR

It writes `status.txt`, `status-summary.txt`, `status-summary-long.txt`,
`show.txt` and `help.txt` from the CLI test fixtures to that directory,
without changing the tree. The test creates the directory, with its parents,
when it is missing. A relative `-renders` path is resolved against the module
root (the worktree, the nearest parent directory with a `go.mod`), not the
package directory `go test` runs in, so `-renders .scratch/NAME` writes into
the ignored `.scratch/NAME` at the worktree root; an absolute path is used as
given (S770). Add `-render-fixture NAME[,NAME...]` to
write only `NAME.txt` for each name. The names are the five above (without
`.txt`) and `projects-set`, `projects-set-fields` (the `ork projects set`
field flags that `projects-set` does not run), `projects-set-refusals`, `projects-show`
(*proposed*, S1431: `ork projects show` with environment lines, a ref bundle,
permissions and a masked vendor key), `wave-start`,
`status-queued-held`, `status-engine`, `summary-real`, `projects-setup`,
`fake-reply`, `matrix-copy-preview`, `matrix-copy-ask`,
`matrix-copy-stale-preview`, `wave-start-finding` (a wave start with `--yes` that holds one
item on a Check finding and starts the other), `wait-block` (`ork wait` on one run: the text
block of a question pause with its decision key, a shape pause with none, and the slot-wait
run that stops on a new question), `wait-lines` (several runs, one line each), `wait-stop`
(the stage-end line, the timeout message and the nothing-active messages), `wait-wake`
(one tick with both settings off and one run line, the wait's line, and a second
tick where the run is paused),
`status-release-target` (`ork status` with runs that carry a release target and
planned wave, and one run that has none), `summary-release-target`
(`ork status --summary` with `Next` rows that carry a release target and wave,
a target only, or neither), `spec-draft` (`ork spec draft` with a prompt for
each section and the typed answers echoed after each prompt, with `--answer`
notices, and without a terminal),
`spec-draft-apply` (`ork spec draft --apply`: applied, nothing to apply, a
daemon refusal and the `--json` usage error; `ork spec draft --apply --check`:
the applied lines and `S1: ready`, two slices with one held, and a question;
S847), `stats-friction`
(`ork stats --friction`: the report with its per-day, per-run and drafts
tables, and the empty report), `status-rebuild-building` (S785, *proposed*;
`ork status` while the daemon builds), `status-rebuild-queued` (S1655,
*proposed*; a queued run waits for the rebuild), `status-rebuild-released` (S1400,
*proposed*; `ork status` after the hold limit released role starts), `api`
(`ork api outline`, `sym`, `files` and `spec` on one sample file and slice,
then *proposed (S1375)* `ork api config` printing a string, a list, `--json`
and a refused key, then `ork api refs`, `changed`, `moved`, `run-split` and
`worktree`; a test requires every `ork api` subcommand to be shown by an `api`
or `api-*` fixture), `api-moved` (S2000; `ork api moved` with lines out of order, unmatched lines and a file not read, then its `--json` form, then a branch with no changes), `api-tests` (S1011, *proposed*; `ork api tests` passing
with a skipped count, with a failed test and a failed package, exiting with no
failure with and without a stderr tail, and the JSON form), `feedback`
(`ork feedback`: a staged entry, an entry already filed, and an asked adj
record; `ork feedback consolidate`: the list and the apply, S1823), and `stats-usage`
(`ork stats --usage`: the per-role and model table with a known and an unknown cost, the local-models table, exits, rounds per
run, fix rounds with no fix finding and findings, and the empty report)
(adj 629; S743, adj 763; S768, adj 781; S832; S816; S901; S858; S1011). *Proposed (S2226):* `ork stats --usage` also prints a count of haiku requests over 100,000 prompt tokens when there are any; this fixture does not show it. The
`stats-score` fixture (`ork stats --score`) shows the scorecard tables and the
empty report. The `stats-trial` fixture (`ork stats --trial`) shows the local
size trial runs beside the haiku figures for the trial size, and the empty
report.

*Proposed (S1033, adj 913):* the `report-html` fixture is the HTML source of
the page `ork dashboard --project NAME --html` writes, with a target release,
and the `report-live` fixture is the HTML source of the page `ork dashboard
--project NAME` serves (S1103), with stuck, running, needs-you and vendors-out rows from a fixed
daemon snapshot, a title over 80 runes and a wait reason over 140 runes.

*Proposed (S1100; adj 924, 925, 926):* the `dashboard-html` fixture is the
HTML source of the static all-projects dashboard page, and the
`dashboard-live` fixture is its live form, the one S1101 serves with
`ork dashboard` (the web dashboard, docs/dashboard.md); both replace the inlined `dashboard.js` with one line that names the file, so each stays under the 64 KiB render cap (*proposed*, S1766). Both show two active
projects and one idle one: a project
over its cap with a stale run, a paused run whose wait is over 140 runes and a
decision whose title is over 80 runes, and a project with no cap, one landing
and one held slice. *Proposed (S1101):* both are built by `ork dashboard` from
a fixed daemon status, and the `dashboard-help` fixture is
`ork dashboard --help`. The `dashboard-text` fixture (S1284, adj 977) is that page as text, without markup or script, and with each chart as one `[chart: LABEL]` line. *Decided (S1496; adj 1033: static flag):* the `dashboard-static` fixture is the HTML source of the page `ork dashboard --html --static` writes from the same status. To show a phone layout, adj 1057 chose a text render at a width. *Proposed (S1539):* the `dashboard-text-400` and `report-text-400` fixtures render the static dashboard page and the relay report page as text at 400 px: they drop the columns the phone rules hide, put a `[width 400 px: ...]` line of estimated column widths above each table, flag each cell whose longest word (or whole text, for a nowrap cell) is wider than its column with a `[breaks: ...]` or `[overflows: ...]` line, and end with a count; the widths are an estimate at 6.5 px per character, not a layout. *Proposed (S1594):* the `auto-status` fixture is `ork auto status` with one project on and one off. *Proposed (S1617):* the project on has a started slice and a skipped one. *Proposed (S1646):* the `auto-pass` fixture is `ork auto pass ork` with one project off that has a pass that started a slice and one on with no pass. *Proposed (S1695):* the view also shows stderr in the order a terminal does, and a second, refused `ork auto pass` that ends with `no pass ran`. *Proposed (S1620):* the `handoff-resume` fixture is `ork handoff resume` on a saved snapshot with a running and a paused run (the paused run's question has two lines), a vendor out, twelve notes, a held slice with its ask, a failed read and an idle line, and the `handoff-note` fixture is `ork handoff note` add, list and done. *Proposed (S1606):* the `handoff-save` fixture is `ork handoff save --scratch DIR` over a fixed daemon reply with the JSON, markdown and scratch paths. *Proposed (S1641):* the `status-daemon-path` fixture is `ork status` with the `daemon PATH:` line, and the `projects-show-check-tools` fixture is `ork projects show` with the `daemon` block, a PATH and one check command whose first word is not found. *Proposed (S1672):* the `projects-show-no-daemon-path` fixture is `ork projects show` over a reply with no daemon PATH, so its `daemon` block has the `PATH not reported (restart the daemon)` row and no `check_command` row. *Proposed (S1352):* the `dashboard-run-detail` fixture is the dashboard run detail panel as text, its Steps table and its Timeline of steps and waits, for one run. *Proposed (S1188):* the `dashboard-partial-text` fixture is the dashboard page written with no daemon, as text, with its `Not known` cells, and `dashboard-empty-text` is the page for two projects with no runs. *Proposed (S1830):* the `settings` fixture is `ork settings show`, `show KEY` and a refused decrease; `daemon-status` is `ork daemon status` with roles idle and with roles running and main behind; `api-pyinspect` is `ork api pyinspect` over a fake python3 (a result, a cut result, a python3 failure and a bad NAME); `api-spec-no-decision-log` is `ork api spec` in a project with no decision log. *Proposed (S1857):* the `dismiss` fixture is `ork dismiss` with an unmerged branch, which the daemon keeps, and with `--force`, which deletes it; `retry-local-chain` is `ork retry --implementer` with an all-local chain (the local-rows warning) and with a cloud row (no warning). *Proposed (S1859):* the `api-color` fixture is `ork api color` with a hue and a gray color, with --against, and with a bad HEX. *Proposed (S1821):* the `refile` fixture is `ork refile prism` over a fixed daemon reply that re-files one slice and one ask, and prints the backup branch, the new IDs and the commit. *Proposed (S1771):* the `ai-tick-skill` fixture is `ork ai tick`, then `ork ai skill --install` writing the skills, finding them unchanged, and refusing a file that holds other text. *Proposed (S1942):* the `api-refs-guards` fixture is `ork api refs slot --guards` and its `--json` form on a sample file with a range loop, an if, an else, a case and a use under no condition.

A view of several commands puts a `$ ork ARGS` line, with the
arguments quoted for a shell, above each command's output. The files contain
plain text as printed, without imposing a terminal width. Without `-renders`
the render test writes nothing. The CLI render test has no `-render-size` or
`-render-print` flag, which are the TUI render test's. The command writes straight into `renders/`;
ork's approval card lists every `.txt` file there. The UI brief and prompt tell
the role to keep at most 24 files in `renders/`, counting the CLI and TUI files
together, because the card keeps 24 (`maxRenders`). `VIEW-` names are for views
the brief's render sections do not cover.

`TestRenderFixtureDocsListEveryFixture` checks that every additional render
fixture has an exact name in the `-render-fixture` lists in this guide and the
design document, ignoring mentions elsewhere in the documents.

The UI pass brief also says that a `go test -run` pattern must not contain an
unquoted pipe, because that makes a compound command that the permission check
denies; a listed Check command with a quoted pattern runs as listed (S1071,
adj 1027). It gives the form that is allowed: `go -C WORKTREE test -run NAME PKG`,
one test per command, and the next test in its own command. When the CLI
render test is present it also gives `TestRenderCLIViews ./internal/cli`
as an example.

For TUI views, the same brief has a `## TUI renders` section with this
command, again with the renders directory in place of DIR:

    go test ./internal/tui -run TestRenderTUIViews -renders DIR

It writes `NAME-80x24.txt`, `NAME-120x40.txt` and `NAME-ascii.txt` for each
fixture, as plain text from the TUI test harnesses and without changing the
tree. With no `-render-fixture` it writes the five default fixtures:
`overview`, `roadmap`, `launch-confirm`, `approval-card` and
`approval-render`. Add `-render-fixture NAME[,NAME...]` to write only the
named ones; `waves-target` (the Waves release target column) and
`pane-last-check` (S325, *proposed*; a run pane with its last check line),
`pane-last-check-long` (S676, *proposed*; the same pane with a command too long
for 80x24, cut in the middle) and
`decisions-no-adj` (S270; the Decisions tab of a project without adj) and
`bell-muted` (S234, *proposed*; the sidebar cue of a project with bell off),
`needs-you-muted` (S1204, adj 1162; the aggregate Needs you with a muted
project), `bell-muted-no-slicer` (S688, *proposed*; a narrow sidebar with muted no-slicer
and removed rows) and
`waves-spec-check` (S674, *proposed*; the Waves screen with three ticked items
showing ready, no-spec and Check-finding notes) and `spec-draft-advisory` (S1312, adj 1375, *proposed*; the spec draft with a Check advisory shown as a `Note:` line) and
`pane-landing-conflict` (S685, *proposed*; a run pane paused on a landing
conflict, with the wrapped reason) and
`rebuild-building` (S785, *proposed*; the status line with the build running) and
`rebuild-draining` (S785, *proposed*; the status line while the daemon
drains) and `rebuild-released` (S1400, *proposed*; the status line after the
hold limit; *proposed* (S1418, adj 1006): the three rebuild fixtures also write `NAME-WxH.txt` at the widest width, at height 24, where the notice is cut to `rebuild pending`) and
`running-landing-wait` (S784, *proposed*; a Running landing row whose line 2
says it waits for the daemon's build) and
`running-daemon-wait` (S792, *proposed*; two Running rows whose long titles
share line 2 with a daemon wait) and
`lineup-editor` (S829, *proposed*; the Waves lineup editor with its run-only line) and
`settings` (S843, *proposed*; the project settings pane at its top) and
`settings-end` (S843, *proposed*; the same pane after G, at its end) and
`approval-card-gate-in-code` (S1552, *proposed*; the card of a gate ork passed in code) and `approval-card-unrendered` (S1831, *proposed*; the card with the unrendered output warning) and `approval-card-unrendered-long-id` (S1947, *proposed*; the same card with a full-length run ID) and `approval-card-renders` (S1943, *proposed*; the card with its renders line and no warning) and `pane-batched-sliver` (S1601, *proposed*; the open pane of a batched mid sliver, with no reviewer and the gate in code) and
`stop-refusal-stopped` (S1754, *proposed*; the status line after stop on a stopped run, with a full-length run id) are
not defaults and are written only when named. Add `-render-size WxH[,WxH...]` to write one more `NAME-WxH.txt`
for each size. Add `-render-print` (and `-v`, so go test shows it) to print each
file's text to stdout under a `## NAME-SIZE` header, with or without
`-renders`. No file is written without `-renders`. When the `-renders`
directory is missing, the test creates it, with its parents. A relative
`-renders` path is resolved against the module root (the worktree), not the
package directory, and an absolute path is used as given (S770). A slice that changes a TUI
view adds its fixture in `internal/tui/render_views_test.go`; a view with no
fixture is reported, not rendered.

`TestRenderTUIFixtureDocsListEveryFixture` checks that this guide and the
design document name every TUI fixture in that list.

*Proposed (S254):* before it merges, ork looks at the main checkout. If you
have uncommitted changes there to a file the slice also changes, the run
pauses at once with one line that names the files; commit or stash them and
press `t` (`ork retry`). If the only such files are the project's tracking
files (`.slicer/`, except `config.json` and `relay-roles.json`), ork commits
the item's own and shared files on the base branch itself as
`Tracking edits on main before landing ID` and goes on. Another item's
overlapping slice JSON (including under `slices/done/`) or slice render
pauses the landing before any commit (adj 483, which narrows adj 193).
The reason names at most five files and a count of the rest. Commit them
with `ork tracking commit` or discard them, then `ork retry`. This also
applies to edits made during the landing's re-check.
Files the slice does not change are left alone (the `ID done`
commit after `slicer land` still commits any `.slicer` change).

From the shell: `ork check RUN N [ticked|later|open]`, `ork fix RUN TEXT`,
`ork approve RUN` (`internal/cli/cli.go`, `usageTemplate`).

*Proposed (S316):* `ork approve RUN` stops while a human check is open and
names the open ones. `ork approve RUN --later-checks` marks every open human
check `later` first, then approves in the one call, and prints a line
`deferred: N. TEXT` for each check it deferred (TEXT cut to its first 80
characters, with `...` after a cut), so you see what was pushed out. `ork check RUN all later` does the
same marking and approves nothing. A check already `ticked` or `later` is left
as it is. The marks are the ones `ork check RUN N later` writes, so the
follow-up list and the `[AFTER LAND]` handling do not change. `later` means you
have not looked: use the flag when you mean that. There is no `all ticked`;
ticking stays per check.

*Proposed (S222):* when a wave has two or more runs waiting at the card, you can
approve them as one action instead of one after the other: `ork approve
WAVE-ID`, or `A` on an Overview row or in a run pane (it acts on the wave of the
selected run and asks `y/N` first, naming the runs in start order). ork approves
the first run, waits until it has landed (or come back to its card after a fix
round), then approves the next, in the order the runs were started. It stops at
the first run that does not end committed: that run keeps its state (a fix
round or a pause), the runs after it stay at their cards, and `ork approve`
prints `failed` and `not-attempted` for them and exits 1. A run that landed
stays landed. A run you started with `--stop-after commit` ends committed
without landing; that counts as done, the wave goes on, and you land that run
yourself later. It never ticks a check for you: if any waiting run has a human check
that is neither ticked nor marked later, the whole call is refused, approving
nothing, and names each run and its open checks. Mark them (`ork check RUN N`),
then run it again. `--later-checks` is for one run and is refused with a wave
id. For a single run use `a` or `ork approve RUN` as before.

*Proposed (S238):* if the merge has a conflict, ork merges the `CHANGELOG.md`
entries itself and pauses the run on any other file, with a one-line message
that names the files and the worktree. S716 (adj 853): a conflict where both
sides only inserted lines at the same spot (for example two new fixture rows)
does not pause: ork keeps both, the branch's first, and names the files in the
merge commit message. This applies on a fresh landing merge to files with
all three index stages outside the project's `.slicer/` and `decisions/`;
`CHANGELOG.md` keeps its existing resolver. Resolve remaining conflicts in the
worktree (no need to `git add`; a file you resolve by deleting it needs
`git rm FILE`), then run
`ork retry RUN` (the message says "then retry"; `ork status` shows ``next: `ork
retry RUN` `` once, and `t` in the TUI retries): ork stages the files, commits the
merge, renders, re-checks and lands. No role takes part. If the re-check is
red, the slice gets one implementer fix round and comes back for a new
approval; `ork status` then says the approval is a repeat. A second red
re-check stops the run with the worktree kept (`docs/design.md`, land).

## 11. Watch several projects

Use this loop each day:

1. Open `ork`. The sidebar lists **Running**, **Needs you** and each project.
   `0` jumps to Needs you, `1`-`9` to a project, `[` and `]` move between them
   (`internal/tui/keys.go`, `newKeyMap`).
2. Clear **Needs you** from the top. Group order is Decisions, Held, Stopped,
   Questions, Paused, Approve, Findings, Errors (`docs/tui.md:463-464`).
3. Open **Questions** for every open question in one list.
4. Open **Decisions** for adj records and **Roadmap** for what is next.
5. Press `r` to refresh now. `/` filters projects. `?` shows every key.

ork rings the terminal bell once when an open adj or held-item count rises,
or a run ends (`internal/tui/model.go`, `apply`, S100).
An engine run ends at `committed` or `stopped`; a ledger-only relay ends at
`ended`. Linked engine and ledger runs ring only once. The first good
reading is a baseline and rings nothing. The per-project registry field
`bell` (*proposed*) is on when absent or `true`; `"bell": false` silences
every bell for that project. Counts and sidebar badges still update, and the
project's sidebar row ends with a dim `m` so the silence shows on screen.
A failed read of the run store rings nothing and does not set the baseline.
The TUI reads the setting at start, so restart ork after changing it.
Set it with `ork projects set NAME --bell on|off` (*proposed*, S224).

## 12. Recover

| Situation | What to do |
|---|---|
| A run is paused with no question (shape, error, lost, interrupted) | `t` on the row, or `ork retry RUN` (`docs/design.md:2070-2077`). *Proposed (S256):* `ork retry RUN "TEXT"` also sends a note, for example after you fixed the tree: the rerun brief shows it as an owner note. A resumed role is told to read `git status` and the diff again; the `t` key sends no note. `ork answer` and `ork fix` do not work on such a pause |
| A run is paused on report shape twice in a row for one role and round (*proposed*, S298) | The reason names what is wrong (for an owner finding: the missing or misnumbered part, with the offending line), the refused report file and `ork show RUN`. A plain `ork retry RUN` (and `t`) is refused. Read the report with `ork show RUN`, then choose: `ork retry RUN --accept-shape` keeps each owner finding that has no options as an open owner finding (an `[owner blocker]` becomes a question you answer in words) and runs no role; it refuses any other shape problem. `ork retry RUN --again` runs the role once more; if that fails too the pause is capped again. Or `ork stop RUN`. The first shape pause is not capped: `ork retry RUN` works as before, and its brief now carries the exact error and the finding's lines |
| You need to know why a run is paused, or read the report that was refused | `ork show RUN` (*proposed*, S297) prints the whole pause reason (and the question with its options), the roles with their report names, the check results with their log names, the owner and later findings, and the paused role's newest report (or the run's last report when that role has none). A failed attempt has a `cause:` line under its role row when its cause was recorded, even after a later retry (S864, *proposed*). `ork show RUN NAME` prints one report (`reviewer-1-attempt-3.md`) or one check log (`checks-2.log`); *proposed (S1551):* a report name may leave out `.md`. Both take `--json`. It reads only reports and check logs, so you need not open `~/.local/state/ork` |
| A run is paused at a budget limit | `t` or `ork retry RUN` grants one more role round (`docs/design.md:1860-1869`) |
| A run is paused after red rounds or no progress (*proposed*, S294) | Read the named failure in Needs you or `ork status`. `t` or `ork retry RUN` grants two more implementer rounds; `ork retry RUN --rounds N` grants a positive count. A retry at a `rounds` pause keeps the escalated implementer row. If still red at the granted limit, it pauses again. To change the check, `ork stop RUN`, set the check (`ork projects set P --check CMD`), then `ork retry RUN` resumes the stopped run at the checks with the new command (*proposed*, S296). Or stop the run. The pane shows the choices in words; status adds retry and stop commands in its trailing next-step hint |
| A run is stopped | Read the reason in the pane. Fix the cause and continue, or clear it with `ork dismiss RUN`. When another run owns the worktree, dismiss keeps the worktree and branch and names that run. Otherwise dismiss removes its clean worktree and merged branch. It keeps a worktree with uncommitted changes, and its branch, unless `--force`, and names the number of changed paths (S1923, Jon 2026-12-15). It keeps an unmerged branch unless `--force`, which prints the head SHA and deletes it (adj 1128, adj 1132). `ork retry RUN --implementer VENDOR:MODEL:EFFORT` replaces the implementer chain from its first row; repeat the flag for alternatives (adj 1130). *Proposed (S296):* `ork retry RUN [--rounds N]` resumes a stopped run that has no commit and whose worktree is intact: it grants N more implementer rounds (2 by default), reloads the project's settings, begins a new ledger run and resets the gate FAIL count. It re-enters the checks (a green check goes on to review) when the stopped run's last pause held a red check or no feedback; it starts an implementer fix round that carries the findings (the gate's, the reviewer's, the architect's or the owner's) when the pause held those (*proposed*, S349); and it starts implementer round 1 when no implementer round has run. A dismissed run can be resumed only if its worktree still exists. `ork status` and `ork show RUN` name the command (`ork retry RUN [--rounds N] or ork dismiss RUN`), and name none for a run that a newer run of the item has superseded. `ork retry` gets past the project and global caps, like every owner action. `ork run` or `ork wave start` on the same item resumes the newest stopped run by itself when its worktree is exactly what the last implementer round left; it joins the new run's wave and keeps the stopped run's lineup, budgets and stop-after (the message says so). A start that passes `--implementer`, `--reviewer` or `--architect` is refused there instead, so the flag is not dropped: the refusal names `ork retry RUN --implementer` for an implementer override and `ork dismiss RUN` (S1922, Jon 2026-12-15). When the worktree differs, or cannot be compared, the start (with or without these flags) starts a new run at implementer round 1 in the same worktree and prints why. A dismissed run is not resumed that way. With no free slot the start is refused, naming the stopped run: resume it with `ork retry RUN`, or `ork dismiss RUN` to start a new run. A committed run that stopped while landing (`land blocked: ...`) is different (adj 458, adj 459): `ork retry RUN` merges the base branch again, re-runs the landing checks and lands when they are green. A red re-check gets one implementer fix round, then stops with `land blocked` again if it is still red. `ork retry RUN --rounds N` is refused, because that landing gets one fix round. A committed run that stopped in any other state, or whose worktree or branch is gone, is refused with a line that says why. `ork run` and `ork wave start` do not resume a committed run stopped in land |
| A run is paused with a reason like `implementer round 1 hung: no output for 30m` | ork killed a role that sent nothing for 30 minutes. Time the machine slept does not count, so a wake alone does not cause this (S235, *proposed*). Read the reason in the pane, then retry with `t` or `ork retry RUN`: the same role runs again and is told that the earlier process was lost. ork does not retry for you |
| A relay that ork did not start shows `!!` and `stale` | Open its pane and press `x`. It ends the ledger run as stopped (`internal/tui/pane.go`, `paneKey`, `internal/tui/ledgerend.go`, `ledgerEndCommand`), but only when the run is stale and no unfinished ork run owns it (`internal/daemon/runs.go`, `endLedger`). `ork stop RUN` does not take such a run: it names ork runs and waves, and the daemon answers `no run` for a ledger id (`internal/daemon/runs.go`, `ownerRunReply`) |
| Codex is out of credits or at a limit | Nothing is needed: ork marks it out for 120 minutes (60 for the other vendors; `ork settings set --vendor-out-minutes codex=N` changes it, S1533) and starts new rounds on the next row of another vendor. Check with `ork vendor`. To keep it out longer, `ork vendor out codex` holds until you run `back` (it survives a daemon restart), and `ork vendor out codex --until 07:12` holds until then. `ork vendor back codex` ends the mark early, for example after you add credits. A run that waits for the one Codex slot is not stuck: it starts when the other Codex role ends. A retry keeps the row a run fell back to, so a run on Claude stays there after Codex is back; `ork retry RUN --restart-chain` (adj 706) restarts its chain at the first row instead, skipping a vendor that is still out. A vendor that is out is still tried when no later row is on another vendor, so give a local implementer a cloud row after it (`--implementer` repeats, for example `--implementer claude-local:MODEL:low --implementer claude:sonnet:high`), or a failed or out local row has nowhere to go; the run plan warns about an implementer chain of only local rows (S1238, adj 963). A claude-local implementer report over 64 KB is an error exit that falls back to that cloud row (adj 964). A local implementer or part that is stuck can stop with one question: a read-only claude haiku session answers it and the local role runs again in the same round; a second request in that round is an error exit that moves to the next row (S1921, adj 1630; (`internal/engine/help.go`, `askForHelp`)) |
| You want to stop work | `x` on a row or `ork stop RUN`; `ork stop WAVE-ID` for a wave |
| Status or the TUI status line says `rebuild pending: waiting for N roles` (*proposed*, S431) | The project has `ork projects set NAME --auto-rebuild on` and a landing left the daemon behind main, or the owner ran `ork daemon restart --drain` (*proposed*, S1764), and the daemon is draining: from the start of the drain, before the build, it starts no new role and no queued run, and a new run queues (*proposed*, S1638); it lets the N running roles finish and kills none, builds meanwhile, restarts itself, and the queued runs then start in their old order (S721, adj 761: it does not drain when every changed file is a test, doc, decision record, tracking file or root `.md` file; any other changed file, an unreadable diff or a modified daemon build drains). A run that reaches its next role waits with `waiting for daemon rebuild`, and so does a queued run while the restart is pending (*proposed*, S1655; S1638 keeps it queued). Nothing is needed. After the restart each held run resumes its role on the new build (adj 467). Spec checks do not wait for the drain (S1365, adj 997). 20 minutes after the build the daemon releases the hold, held and queued runs go on with the current build, status says `rebuild pending: hold released; restarts when no role runs`, and the daemon restarts as soon as no role, check or job runs. A limit after each release the daemon holds again, unless an implementer or split part role of a local vendor runs, and the next limit releases it again (S2192, adj 1436). While the drain runs `ork daemon stop` is refused while a role still runs (a run that only waits at the hold does not count, S1765); `ork daemon stop --force` ends the drain but also cancels any role that runs |
| Status says `daemon not rebuilt: build failed (exit 1)` with output lines (*proposed*, S431) | The build command of a project with `--auto-rebuild on` failed, the built file was not an executable, or the build left the daemon's own executable at its old revision (the message names the file: the build command must write the file the daemon runs from). The old daemon keeps running, the hold is released and held runs went on with the old build. Fix the build, then land the next change: the daemon tries again only when main moves. Or run `ork daemon restart --rebuild` by hand when no role runs. `ork projects set NAME --auto-rebuild off` returns to the manual restart |
| The daemon died or you stopped it | Start `ork` again. On start the daemon checks every unfinished run against live processes and marks a role with no process and no report as lost, then the slice waits for you (`docs/design.md:167-173`) |
| A run is paused with a reason that says a tool `was not found on the daemon's PATH` (*proposed*, S1641) | A check, or a slice Check row, exited 127 or could not start its command: the daemon runs with the PATH it started with, which can lack a directory your shell has (a daemon that started itself on demand may have a shorter PATH than your login shell). No round is spent, and the reason ends with the shell's `not found` line or the end of the output. Only a bare name that a PATH could supply pauses (adj 1113): a command named by a path (one with a `/`, such as `./scripts/check.sh`) is an ordinary red round. Run `ork daemon restart` from a shell that has the tool, then `ork retry RUN`. ork saves the PATH of that restart in `~/.local/state/ork/daemon-path`, and every daemon started later, on demand or by a rebuild, uses it. A restart keeps the existing saved folders the shell lacks and names them; add `--drop-path` to drop them instead (S2213, adj 1463). `ork status` prints `daemon PATH:`, and `ork projects show NAME` prints it with whether the first word of each check command resolves on it. *Proposed (S1672):* a daemon that reports no PATH shows `PATH not reported (restart the daemon)` and no `check_command` row |
| Commands warn that the daemon build differs | `ork daemon restart`. It refuses while a role runs unless you add `--force` (`docs/design.md:41-48`) |
| The self-host daemon is behind main (*proposed*, S315) | Set a build-only command once with `ork projects set ork --build 'sh ./build-only-in-home-dir.sh'`, then run `ork daemon restart --rebuild`. It refuses while a role runs, naming the run, even with `--force`; a run that only waits for the rebuild (`waiting for daemon rebuild`) does not count, and the new daemon resumes it (*proposed*, S1765). A failed build prints its last twenty output lines and `daemon not restarted`; the old daemon stays running. The script writes `~/.local/bin/ork` outside the workspace, so the owner or a session with approval runs it. ork does not rebuild on its own unless the project sets `--auto-rebuild on` (next rows); `ork daemon restart --drain` starts that same drain once, without the setting (*proposed*, S1764). `--build ''` clears the setting; without it the behind notice keeps the plain restart hint. `build-in-home-dir.sh` remains the manual build-and-restart script |
| A merged slice left its worktree behind | `c` on the Ready row removes the merged worktree and branch (`internal/tui/keys.go`, `newKeyMap`) |

Run `ork doctor` after you upgrade slicer or adj. The slicer contract must
still be one ork accepts.

Upgrade the CLI and TUI together with the daemon. An older client against a
restarted newer daemon may see `plan changed; run the command again to confirm
it` for a plan with warnings. Since S307 (adj 512), `projects.set` replies with
a wrapper containing the project and per-role added and already-listed pattern
lists; an older CLI cannot read this reply. `ork projects set --allow` now
reports both counts, for example `implementer: 1 pattern added, 1 already listed`.

## 13. Keys at a glance

The TUI draws the keys that work right now on its hint line, and `?` lists
them all (`internal/tui/keys.go`, `newKeyMap`).

| Where | Key | Action |
|---|---|---|
| Anywhere | `tab` / `shift+tab` | next / previous view |
| Anywhere | `[` `]`, `1`-`9`, `0` | previous or next project, jump to project, Needs you |
| Anywhere | `+` / `-` | add / remove project |
| Anywhere | `/`, `s`, `r`, `?`, `q` | filter, sidebar, refresh, help, quit |
| Anywhere (*proposed*, S251) | `S` | open the project settings pane: every setting by owner (`esc` closes) |
| Project settings pane | `i`, `m`, `j` `k` | run a setup step after a `[y/N]` that shows the command; open the role matrix; scroll |
| Lists | `j` `k`, `g` `G`, `pgup` `pgdown`, `ctrl+d` `ctrl+u` | move and scroll |
| Overview | `enter`, `esc` | open / close a run |
| Overview, run pane | `a`, `x`, `t`, `c` | approve, stop, retry, clean up a merged worktree |
| Overview, run pane (*proposed*, S222) | `A` | approve every waiting run of the selected run's wave, in start order (asks first) |
| Run pane | `1`-`9`, `F`, `v`, `f`, `o` | mark check, fix note, renders, file slice, answer owner finding |
| Question | `1`-`4` then `y`; `t` then `enter`; `ctrl+a` | load an option and send it; type a free answer and send it; turn adj filing off or on for this pane |
| Running entry | `space`, `E` | expand a run, expand all |
| Roadmap | `l`, `m`, `n`, `N` | launch a ready slice, show the role matrix (read-only; `esc` closes), file a new slice, add a note to the item (as `ork note` does) |
| Waves | `space`, `e`, `l`, `A` | tick, edit lineup, launch, show all waves |
| Waves (*proposed*, S216) | `w`, `L` | save the ticked items under a name, list and load saved waves |
| Decisions | `A` | all projects / one project |
| Confirmations | `y` / `n` | yes / no (Enter is No) |

## 14. Commands at a glance

### Relay statistics (S123, proposed)

`ork stats [PROJECT] [--since DATE] [--json]` reads slicer's relay-run
statistics on every call, without the daemon. PROJECT is a registered project
name; omit it to use the current directory. The default is all-time. `--since`
passes your date to slicer, which validates it and chooses the range.

The text shows runs and outcomes, measured wall time, fix rounds, gates
(including those counted by proxy), owner wait and role times. Durations use
slicer's units; `-` means no measurement. `--json` returns slicer's aggregate
keys with their null values and omits `per_run`. Ork computes no statistics,
caches nothing and preserves slicer's error code and message when it fails.

The relay report of one project is on `ork dashboard --project NAME` (see
Web dashboard below); `ork stats --report` and `ork stats --serve` were
removed in S1103 (adj 927). `ork dashboard --project NAME --html [--out DIR]
[--since DATE] [--release KEY]` writes `relay-report.json` and
`relay-report.html` and prints both paths. The default directory is
`$XDG_STATE_HOME/ork/reports/<project-key>/`, falling back to
`~/.local/state/ork/reports/<project-key>/`. The key is the SHA-256 of the
registered project name. `--out DIR` writes a one-off copy there. Writing
needs no daemon.

The version-1 data file has `generated_at`, `project` and `rows`.
Progress and release scope is done plus open, with retired items separate.
Started and other unfinished statuses count as open. The release ring
defaults to the lowest release with open items; `--release KEY` overrides it.
First-pass rate counts passing runs with at least one implementer round and
zero fix rounds over passing runs with at least one implementer round. Its
denominator is `first_pass_runs`. Rounds group by implementer round count.
Days use UTC end dates: committed counts pass outcomes and other counts
every other outcome. *Proposed (S1501):* with the inline SVG charts of
adj 946 and 947, and no script, the page draws Runs per day (the newest 14
days, committed and other stacked) and Rounds per run as bar charts, Local
trial as OK-share and landed-share charts above its table, and Fallback paths
as bars, largest first; the data file is unchanged. Hard rows sum runs and
fix rounds per slice. The page
shows the 10 slices with the most fix rounds; the data file keeps every slice.
Absent per-run measurements remain zero. Live counters, reviewer runs, UI
runs and tokens stay zero. *Proposed (S916):* the file has one `model` row per
row of slicer's `by_model` (role, vendor, model, steps, done, fail, gate pass
and fail, runs, first passes, fix rounds, and `ok_pct`), the page draws them as
a Models table, and `models_unavailable` is true only when slicer prints no
`by_model`.

S915: the file also has `left` rows (open slices of the target release by
state), `outage` and `outage_axis` rows (vendor failure windows in the last
24 hours), one `fallback` row and two `trial` rows. These use only the run
records ork still keeps (adj 896). The page shows the snapshot age, amber
when it exceeds 30 minutes; *proposed (S959):* it counts the age again
every minute while the page stays open. Fallback share is the percentage of
implementer rounds started in the last 24 hours whose first attempt failed
and that later tried another vendor or model. Failure windows end at the last
failure, not recovery; *proposed (S960):* the page shows a window's start
and end as `MM-DD HH:MM` in UTC, and the data file keeps the full times. *Proposed (S1502):* the relay report draws the same strip above its table.
Local runs have a `claude-local` implementer attempt;
attempt metrics use each attempt's vendor, including cloud attempts in a
local run. Trial durations and time to first review are medians in minutes.
Running, stuck and needs-you live rows are on the served page only
(adj 897); in the file their counters stay zero.
When there is no named target release, the page omits the What's left section;
else What's left shows the count of open target slices by state and the first
10 rows, and the data file keeps every row (*proposed*, S1498).
Empty vendor and fallback sections say that there are no failure windows or
fallbacks. Partial run-store read errors go to the command's stderr both when
it writes and when it serves; readable records still appear in the report. Also
*proposed* (S1504; adj 1034): `burndown` rows hold the target release's open
slices at the end of each of the last 14 UTC days, and the slices done that
day. They are counted back from today's open count with the done, added and
retired events of `slicer log`, over the slices whose release target is the
target now, and the page draws them under the ring, below a line that says
what the bars count, each bar titled with its day, open and done. With no
target release there are no rows and no chart. A failed `slicer log` call
leaves them out; the command names the error on stderr and the daemon in its
log. Also *proposed* (S1506; adj 1034): `spec_day` and `spec_slice` rows count
spec-check-only relay runs of the last 14 UTC days as first checks and
re-checks, and the slices checked twice or more, and the page draws them in a
Spec checks section after Most fix rounds, with the 10 most checked slices.
The counts are one for each slice a run names (adj 1049), and `failed` counts
the ended runs whose outcome is not pass; a check still running is not counted as failed (S1563). A check is a first check when no earlier
spec check in the whole ledger named the slice. A failed `slicer relay-run
list` call leaves the rows out, so the page then says there were no spec
checks; the command names the error on stderr and the daemon in its log.

The page is a self-contained static file with no network resources; it embeds
no copy of the rows, since `relay-report.json` beside it holds them
(*proposed*, S1498). Open the printed path locally. It refreshes every 30 seconds and restores scroll
position when browser session storage is available. The daemon rewrites the
default project report when a run lands, stops or fails, and refreshes an
existing page too. It uses all-time data and the default release target.
Ends during a write coalesce into one follow-up write. Failures are logged
and do not change the run. Copies written with `--out` are updated only by
the command.

*Proposed (S1498; adj 1033):* `ork dashboard --project NAME --html --static`
writes the page with no script, no refresh and a fixed generated-at line, for
published copies.

`ork dashboard --project NAME [--addr HOST:PORT] [--since DATE]` (S859;
adj 859, 880, 881; S1103) serves the same page live in the foreground until you
press Ctrl-C. It listens on 127.0.0.1 only: a random free port by default,
or the port `--addr` names, whose host must be `127.0.0.1` or `localhost`.
It prints `serving NAME at http://127.0.0.1:PORT/TOKEN/` and
`press Ctrl-C to stop`. The URL holds a random 32-character token; a wrong
token or path is not found. The page has no 30-second refresh. It reloads
itself a few seconds after a run of that project changes, and not for other
projects. The command keeps one connection to the daemon (starting it when
none answers); when that connection drops it keeps serving the last page and
tries again every 30 seconds. *Proposed (S892):* the served page also shows
the stuck runs and who they wait on, what is running now, what needs you
(decisions, slices, tool feedback) and the vendors out, as of the last
rebuild; the file `--html` writes does not. It also rebuilds when
the open adj records or the items of the project change. When the daemon
cannot be read, the page shows a "Live data incomplete" line, keeps the
other rows, and each section it could not fill says "Not known" instead of
"Nothing running." or "No vendor is out.". Nothing is written to disk, and the daemon
opens no TCP port.

*Proposed (S727):* `ork stats [PROJECT] [--since DATE] [--friction] [--json]`
prints, instead of slicer's statistics, the relay friction in ork's own run
records. It asks the daemon and shows, per kind, per UTC day and per run, how
many times each of five kinds happened and the minutes it cost: merge-conflict
pauses, landings stopped on uncommitted files in the main checkout
(stray-tracking), roles that exited unclassified, daemon rebuild waits and
retries after a flaky check. A pause-type event costs the time from its start
to the retry, resume, stop or land that ends it. The rebuild wait runs from the
moment a role start first waits for the rebuild to the release of the hold, or
to the new daemon resuming the run. It includes the build time: the hold starts
with the drain, before the build (*proposed*, S1638). An event that has not ended counts 0 minutes. An
unclassified exit costs the round's run time and a flaky retry the check's run
time. Only the runs ork still keeps are counted (the latest 100 finished
runs, and every finished run updated in the last 8 days). Without PROJECT the registered project at the current directory is used.
`--since` takes a `YYYY-MM-DD` date and leaves earlier events out. With no
events the text is `no friction recorded`; `--json` carries every number the
text shows, the events and the drafts.

When one kind happens twice on one UTC date, or one event costs 20 minutes or
more, the report drafts one feedback entry in the shared format of
`ork ai feedback` (tool `ork`, kind `friction`, a fixed proposal line per kind,
the run ids as evidence, the key from the proposal). The daemon also asks each
draft as a file-or-drop question in the adj of the `ork` project, once per key;
`file` files a slice, `drop` ends it. Plain `ork stats` does not change.

*Proposed (S764):* The draft heading is `drafts`. Each draft prints `state`
as `open`, `filed`, `dropped`, `closed`, `decided` or `not asked`. An open
draft prints the Needs you where line (`Needs you in ork status, adj inbox
--root` for that project, plus the ask key). A not-asked draft prints where
the daemon will ask it, or that the project does not use adj. `--json`
includes `state` and `where` on each draft.

*Proposed (S386):* `ork stats [PROJECT] [--since DATE] [--usage] [--json]`
prints, instead of slicer's statistics, totals from the run records ork still
keeps. Per role, vendor and model it shows steps, tokens, cost and role time.
A cost the vendor did not report is `-`. A reported cost, including a step
whose own cost is zero, is dollars and cents. When there are local rounds, a local models table counts them by role, vendor, model and the model id the server reported (`-` when it reported none). Then it shows non-ok exits per
role, vendor and exit class; how many runs had each round count; how many
runs reached round 2 with no fix finding in a round-1 reviewer, architect, UI
pass or gate report; and fix, owner and later findings per role. Tokens and
cost are each step's own, not the vendor session total. `--since` takes a
`YYYY-MM-DD` date and leaves runs created before that UTC day out. Without exit reasons, each line
fits 80 columns. `--json` carries every number the text shows and no report
text. With `--exit-reasons`, `--usage` also groups non-ok exits by their first-line reason, limited to 90 characters. Plain `ork stats` does not change. `--usage` and `--friction` are
separate reads. *Proposed* (S1587): `--usage` also prints the sliver chains and the spec check's runs and time from slicer's ledger. A `~` before the mid-sliver cost means at least one of those steps has no recorded cost, so the sum is partial. When no mid-sliver step has a cost, the cost shows `-` with no `~`. With no run record in the window, it still prints the ledger rows or the read error after `no usage recorded`.

Only text columns are shortened to fit; numeric counts stay intact. Shortened
cells start with `~` and keep the end of the name to distinguish related
models. `--json` carries the full names. Finding counts use the engine's
accepted-report triage rules, including reports kept with `--accept-shape`
and bold finding tags.
A tag quoted inside an owner finding does not count as a fix. Records with
zero own cost and zero session cost cannot distinguish a reported zero
from an unreported cost; these show `-`. A local vendor's step shows `$0.00`, whatever its record holds (S1894).

Per `stats.untagged-fixes` (adj 855), each untagged list item or paragraph
kept by review triage counts separately alongside tagged fixes. Wrapped
lines and indented paragraph evidence stay with their list item. Counting
uses the original paragraph boundaries before triage combines the fix text.
Gate fix counts use tagged findings.

S858: `ork stats [PROJECT] --score [--since DATE] [--json]` shows a 0-100
implementer score and two scorecard tables per vendor, model and slice size,
plus an all-sizes row per model (adj 846, 847). It uses only retained run
records, with no reviewer verdicts (adj 826). An attempt is a committed or
stopped run with an implementer record, attributed to its first implementer
record's vendor and model. Paused, running and queued runs are excluded.
Without PROJECT it uses the registered project at the current directory.
`--since` excludes runs created before that UTC date. `--json` lists every
attempt and group without report text. Unknown size is `-`; unknown cost is
`-` in text and null in JSON. With no attempts, text says
`no implementer attempts recorded`. Score, usage, friction and trial are
separate reads.

The fixed weights are landed 30, first pass 25, fewer fix rounds 15, fewer
fix findings 10, no landing fixes 5, no error or lost exits 5, no shape
retries 5, and time and cost 5 (adj 858). Fix rounds are
`max(0, Round - 1 - LandFixes - len(Fixes))`; first pass means landed with
zero fix rounds. Fix findings sum the accepted-report fix counts over every
role. Error/lost exits, shape retries, minutes and own cost count implementer
records only. Cost is unknown when none has non-zero own or session cost, except a local vendor's step, which is known at `$0` (S1894).
The fix-round value is `1 - min(rounds, 3)/3`; the findings value is
`1 - min(findings, 5)/5`. The other quality values are 1 when their stated
condition holds, else 0 (adj 879).

Time and cost are normalised within each slice size across all models in
the selected attempts. Let Mt be median minutes and Mc median known cost of non-local attempts (adj 1171);
an even median averages its two middle values. Time value is 1 at zero or
at most Mt, else Mt/minutes. Cost value is 1 at most Mc or when Mc is zero,
else Mc/cost. Their mean is the time-and-cost value; unknown cost uses time
alone. Round the weighted sum to the nearest integer for each attempt;
each group score rounds the mean of those integer scores. Group rounds,
findings and minutes are means; cost averages known costs only, counting a local attempt's `$0`. Landed and
first pass are counts; landing fixes, error/lost exits and shape retries
are sums. Text columns are shortened to fit 80 columns; JSON keeps names.

### Session handoff (S1585, proposed)

*Proposed (S1585; adj 1061):* `ork handoff save [--prompt FILE]
[--scratch DIR] [--json]` writes a snapshot of what a new session needs to go
on after a stop, a crash or a context clear, and `ork handoff resume [--json]`
prints it. Code makes it, with no model call. It holds every run that is not
final, and every committed run that is not landed and not dismissed (item,
role, state, round, fix rounds, worktree, branch, question); the unpushed
commit count of each project; the vendors that are out and until when; the
caps and slots; open adj records, held items and items with spec questions;
slicer's parallel plan as the ready queue; and the tick prompt. In
`handoff.md` each run has one line with its question and decision key, and what
it waits for follows, indented, one line each, with the command that moves it
on last. The files are
`handoff.json` and `handoff.md` in `~/.local/state/ork/handoff/`; each save
replaces the last. The daemon also saves after every change of a run's state,
one save at a time, with the changes made during a save folded into the next.
Its markdown copy goes to `.scratch/handoff-latest.md` in the checkout ork
runs from, when that directory exists; `--scratch DIR` puts it in DIR
instead, and when only that copy fails the error says the snapshot is saved.
`--prompt FILE` stores the text of FILE as `prompt.md` beside the
snapshot, and every later save repeats it (adj 1073). A slicer or git read
that fails leaves its field empty, says why, and the snapshot is still
written. `resume` reads the file and needs no daemon; with `--json` it prints
`handoff.json`.

`ork handoff note add [--project NAME] TEXT`, `note list [--project NAME]` and
`note done ID...` keep session notes per project in `notes.json` beside the
snapshot (S1620, *proposed*; adj 1080, 1081, 1082). With no `--project`, `add` and `list` use the
registered project at the working directory; `list` with none there lists every
project, and `add` with none there fails. `done` removes the notes it names, and
none of them if one is not open; a done note leaves no history. Each change
asks for a save. `handoff.md` shows the 10 newest notes of a project with a
`N more` line after them, and `handoff.json` keeps every open note (adj 1080).
A held slice shows the options and the recommendation of the open adj record
that references it (adj 1081). `handoff.md` drops every
empty subsection, every `none` line and the `needs files_section` error, and
puts the projects with nothing to show on one `idle:` line; `handoff.json` keeps
everything (adj 1082). The tick prompt is stored and repeated as before (adj
1073).

### Autopilot (S1594, proposed)

`ork auto on PROJECT` puts a project on the autopilot allowlist and `ork auto
off PROJECT` takes it off (adj 1069, adj 1070); it is off by default.
*Proposed (S1594):* every 10 minutes the daemon runs the wake steps for each
project on the list, as `ork wait --wake` does: it commits tracking files,
pushes and files later findings only where the project's `wake_commit`, `push`
and `file_later` settings say so. Then it saves the session handoff. A daemon
restart does not reset the 10-minute wait, a due pass starts when the daemon is
up, and `ork auto status` keeps only the time of each project's last pass
across a restart (adj 1461). The daemon
does not idle-exit while a project is on the list, but nothing starts it again
after a stop: the next `ork` command does. `ork auto status [--json]` shows
each project's switch, its last pass (time in UTC, tracking and push states,
the slices the pass started and skipped, and any error) and the pass interval. With `--json`, on `ork auto status` and on `ork auto pass`, a slice skipped with reason `finding` also carries the finding texts in `findings`. While a pass runs, each project it covers with no result from it yet shows `pass in progress since` and the start time of the whole pass (adj 1271).
For a project with a slot left free, unless its refill step ended with an
error, it also shows the free cloud and local counts, then up to 5 slices with
their reasons and a count of the rest (S1984; adj 1250). *Proposed (S1617):* after the wake steps the pass
starts the next planned wave slices, and those that only the wave cap left out
(adj 1106), that fit the free cloud and local slots and that the spec check
finds ready (adj 1068, adj 1070). *Proposed (S1984):* while slots are free, the
pass goes on through later waves, later parallel sets of a wave (adj 1256) and
later release targets. Each pass still takes from one parallel set (adj 692),
until the slots are full. It leaves held and needs-owner slices out. A slice
with a spec question is not started: the pass files the question in adj and
skips the slice (adj 1071). A project with no adj, or with `file_answers` off,
files nothing and the slice is skipped with that reason. *Proposed (S1618):*
before the refill the pass retries, once per run, a run stopped on a
connection or unclassified exit, a run paused as lost, interrupted or error,
and a run stopped on a rate limit or out of credits once its vendor's out mark
has ended (adj 1070, adj 1086). A stopped run is retried only when its pool,
cloud or local, has a free slot; a run kept back for a slot keeps its retry.
It never retries a stop by the owner, a run paused on a question, rounds,
budget or shape, or a stop on exit error, and a run gets no second retry, also
after a daemon restart. A run stopped before a restart is retried after it.
`ork auto status` lists the retried runs. *Proposed (S1619, S2171):* after every project's refill,
when fewer than the project's `spec_ahead_buffer` slices are ready (default 8), the pass drafts, applies and spec-checks up to 5 slices per project that are unspecced or have no Files, one per project per round, starting after the project that drafted last (adj 1407). It first promotes a row with no slice file, which `ork wave spec-ahead` does not do (adj 1083, adj 857, adj
972). It puts a slicer note on each slice it wrote to, and `ork auto status`
lists them as drafted. When `wake_commit` is on, the pass also commits that
slice's tracking files on main right after the apply, and with it off it commits
nothing (S2057, adj 1296). A draft with an owner question is not applied: the pass
files the question in adj as `autopilot.ITEM-draft`, or as `autopilot.ITEM-draft-2`
and so on when that key is taken (adj 1235), and skips the slice. With `auto_answer_routine` on and every question of the draft routine, ork decides that record itself, once per slice, and the skip says `draft question decided by ork; adj N`; the next pass applies the saved draft with the record cited when the saved draft still matches (S2227), and redrafts otherwise. While the
latest question is open or closed, every later pass skips the slice with no new
draft (adj 1233). When the latest question is decided, the pass redrafts the
slice once from it, and the decided questions go into the brief as adj holds
them (adj 1229, adj 1234); a redraft that the cap or a move of main stopped does
not count. *Proposed (S2227, adj 1485, adj 1490):* when the decided record's decision takes every recommended option, written as one line `KEY: N - LABEL` for each question (`#N: N - LABEL` for a question with no key; a single question also takes `N`, `LABEL` or `LABEL: summary`), and the saved draft matches it, the pass applies the saved sections with each mark cited as `adj N` and runs no draft. A project with
no adj, or with `file_answers` off, files nothing, and the slice is skipped until the question is answered with `ork spec draft` and `--answer`, or its spec changes (S1986, *proposed*). The skip says `draft question unanswered; run ork spec draft PROJECT ID`, and the question is kept in `auto-asked.json`. While it drafts or checks, it holds one global_cap slot; when the cap is full it skips this tick (S1780). Once per pass,
when `dashboard_artifact` or a `report_artifact` is set, it also builds the pages
that `ork dashboard publish` builds, and `ork auto status` shows when, or the
build's error on a `pages build error:` line. A session still publishes them
(adj 1063). S1646: `ork auto pass [PROJECT]` runs one pass now (adj 1111, decided), for the projects on the list or for PROJECT even when its switch is off; it first says on stderr which pass it runs (`running one pass for PROJECT...`, S1680), then prints the `ork auto status` lines; when the daemon refuses the pass or cannot be reached, it ends with the stderr line `no pass ran` and a nonzero exit, but a command cancelled while the pass runs prints no such line, because the pass keeps running in the daemon, and with `--json` neither stderr line is printed (S1690; `internal/cli/auto.go`, the `auto pass` case); it never changes the switch, never overlaps the timed pass (it waits for a pass in progress) and keeps running if you leave the command, and the 10-minute timer restarts after it. With no PROJECT and none on the list it is refused. *Proposed (S1985):* an open question of a project on the list is held while work can still start. The pass tells the owner about a blocker, a question that holds work, once, and only when a cloud slot is free and no ready slice can take it; the other questions go in one morning summary a day, at or after 08:00 local time. `ork status` marks the blockers while work is stalled.

### Web dashboard (S1101, proposed)

`ork dashboard [--all | --project NAME] [--html [--out DIR]] [--addr HOST:PORT]
[--since DATE] [--release KEY] [--static]` is the web dashboard (adj 924; see
[dashboard.md](dashboard.md)). With no flag, or with `--all`, it serves the
all-projects page live in the foreground until you press Ctrl-C, on the same
server as the relay report page: 127.0.0.1 only, a random free port or the
loopback `--addr`, a random 32-character token in the URL, and a Host check.
It prints `serving all projects at http://127.0.0.1:PORT/TOKEN/` and
`press Ctrl-C to stop`. The page reloads itself a few seconds after a run,
the open adj records or the items of any project change. *Proposed (S1589):*
`ork dashboard publish` builds the static pages that have an artifact slug and
lists them in `publish.json` ([dashboard.md](dashboard.md), Command).

`--html` writes the static page instead, `dashboard.json` and
`dashboard.html`, into `$XDG_STATE_HOME/ork/reports/all/` (adj 932), or
into `--out DIR`, and prints both paths. The static page refreshes every 30
seconds. *Proposed (S1496; adj 1033):* with `--static` as well, the page is a
small one with no script, no embedded data and no refresh, for copies
published to a phone.

The page reads one `ork status` call and the registry's caps. When no daemon
answers, the command starts one, as `ork status` does; when that fails too,
the page still builds from the registry alone (adj 929): it says "Live data
incomplete: daemon: ...", lists each project with its cap, and shows "Not
known" for runs, needs-you counts and landings (adj 940, adj 942). While
serving, the command tries its daemon connection again every 30 seconds and
rebuilds the page on the next change notice.

`--project NAME` is that project's relay report page (Relay statistics
above): it replaced `ork stats NAME --serve` and, with `--html`,
`ork stats NAME --report --html` (S1103). `--since` and `--release` need
`--project`, and `--release` also needs `--html`. `--addr` and `--html`,
`--all` and `--project`, `--out` or `--static` without `--html`, `--json` and any
argument are usage errors (exit 2).

### Command list

*Proposed (S103):* `ork --version` prints the mark only on a terminal;
on a pipe or file line 1 is plain `ork VERSION`.

    ork                          open the TUI
    ork --version
    ork status [--project P] [--summary]
    ork stats [PROJECT] [--since DATE] [--usage | --friction | --score | --trial] [--json]
    ork handoff save [--prompt FILE] [--scratch DIR] [--json] | resume [--json] | note add|list|done
    ork auto on|off PROJECT | status [--json]
    ork dashboard [--all | --project NAME] [--html [--out DIR]] [--addr HOST:PORT]
    ork show RUN [NAME]
    ork wait [RUN...] [--until STATE,...] [--timeout D] [--project P] [--stage] [--wake]
    ork projects list | add [PATH] [--name N] | rm NAME | set NAME [flags]
    ork projects show NAME
    ork projects pin NAME [--relay N] [--adj M] | unpin NAME [--adj]
    ork run P ID [--slivers [--review-each-sliver]]
    ork wave suggest P
    ork wave spec-ahead P [--buffer N] [--batch K]
    ork wave start P ITEM...
    ork wave define --project P NAME ITEM... [--replace]
    ork wave list [--project P]
    ork wave start [--project P] NAME
    ork wave rm [--project P] NAME
    ork answer RUN TEXT [--read PATH ...] [--wait]
    ork check RUN N [ticked|later|open]
    ork check RUN all later
    ork fix RUN TEXT
    ork approve RUN [--later-checks]
    ork approve WAVE-ID
    ork retry RUN [TEXT] [--wait] [--rounds N] [--accept-shape | --again]
              [--allow PATTERN ...] [--restart-chain] [--merge-main]
              [--implementer VENDOR:MODEL:EFFORT ...]
                                 replace the implementer chain from its first
                                 row; repeat the flag for alternatives
    ork stop RUN|WAVE
    ork dismiss RUN [--force]    clear a stopped run from Needs you; removes
                                 its clean worktree and a merged branch;
                                 --force also removes a worktree with
                                 uncommitted changes and deletes an unmerged
                                 branch after printing its head SHA
    ork file RUN N               file a later finding as a slice
    ork note P ITEM [--] TEXT    add a slice note
    ork finding RUN N (accept | TEXT)
                                 answer an owner finding
    ork tracking commit P [--base BRANCH] [--leave PATH]...
    ork vendor [list] | out NAME [--reason TEXT] [--until TIME] | back NAME
    ork roles print [ROLE]
    ork roles matrix PROJECT
    ork daemon status
    ork daemon run | stop [--force] | restart [--force] [--rebuild | --drain] [--drop-path]
    ork doctor
    ork feedback P --tool T --kind K --proposal TEXT --evidence TEXT --by NAME
              [--item ID] [--run RUN]
    ork feedback inbox | accept KEY | merge KEY INTO | drop KEY [--json]
    ork feedback consolidate P [--apply KEEPER] [--json]
    ork ai instructions          print the guide for an agent that drives ork
    ork ai feedback              print the shared tool feedback entry
    ork ai skill [--output PATH | --install] [--force]
    ork api outline PATH [--match TEXT]... [--json]
    ork api sym NAME [PATH...] [--json]
    ork api refs NAME|PKG.NAME [PATH...] [--match TEXT] [--guards] [--json]
    ork api files ID [--json]
    ork api spec ID [--root DIR] [--json]
    ork api config KEY [--root DIR] [--json]
    ork api changed [--json]
    ork api moved [--json]
    ork api tests [-run RE] [-count N] [--ci-path] [--symlink-tmpdir]
                  [PKG...] [--json]
    ork api pyinspect NAME [--source] [--json]
    ork api color HEX... [--against HEX] [--json]
    ork api worktree SUB ARGS
    ork api run-split [--json] CMD [ARG...]

*Proposed (S2076):* `ork api spec` and `ork api config` take `--root DIR`, which
must be the worktree or a folder inside it, and read slicer from that folder.
Any other DIR is a usage error.

*Decided (adj 1351), not yet landed (S1303):* `ork api worktree SUB ARGS` builds the worktree's
`cmd/ork` into a temporary directory with the configured go, then runs
`ork api SUB ARGS` with that binary in the worktree and returns its exit code.
SUB is one read-only subcommand: outline, sym, refs, spec, files, changed,
moved, config, pyinspect or color. tests, worktree and run-split are refused
with a usage error before anything is built. A failed build prints the tail of its stderr and
exits 1 without running the command. Flags after SUB pass through to the built
binary. A --json before SUB goes to the built binary after SUB. -h and --help
before SUB print this usage, and any other flag before SUB is a usage error.
It adds no allowlist entry (`Bash(ork api *)` already admits it) and
does not dial the daemon (`internal/cli/apiworktree.go`, `apiWorktree`).

*Decided (adj 1379, adj 1381, S1380):* `ork api run-split [--json] CMD [ARG...]`
runs CMD in the worktree with no shell, and the first word of CMD is the program.
It runs CMD only when the role's own Bash allowlist would admit the same command,
so it adds no power and no allowlist entry. The run gives a Claude round that
allowlist in `ORK_ALLOWLIST` (*proposed*, S1380), one entry per line, and a round
with no allowlist gets none. A denied command runs nothing; the subcommand prints
`not run:` and the reason and exits 1. An admitted command prints `stdout:` and
its stdout lines, then `stderr:` and its stderr lines, then `exit: N`, and exits 1
when N is not 0. A command that is killed by a signal or passes its 30 minute
timeout keeps the output it printed, prints `exit: -1`, and exits 1; in text mode a
`run-split:` line before the streams names the timeout. With `--json` it prints one
object with `stdout`, `stderr` and `exit`, when a `--json` comes before CMD; one
after CMD belongs to CMD. A command that is not run or cannot start still prints
its text line, not an object, and exits 1. The flags after CMD belong to CMD.
`ork api worktree` refuses the subcommand (`internal/cli/apirunsplit.go`,
`apiRunSplit`).

*Proposed (S811):* `ork api outline` prints the outline of one Go or Markdown
file, and `ork api sym` prints one definition or the places a name is defined.
Each prints at most 150 lines. Neither needs the daemon.

*Proposed (S969):* `ork api outline` also reads a Python file: top-level
functions and classes, and the methods of a top-level class as `Class.name`.
`ork api sym` finds them too, with `Class.name` for a method, and its walk
skips `.venv` and `venv`. Files resolution stays Go and Markdown only,
`ork api refs` stays Go only, and `ork api changed` lists a Python file by
path only.

*Proposed (S1538):* `ork api outline` also reads a JavaScript file: every named
function, as `function NAME(` or a `var`, `let` or `const` set to a function or
a braced arrow, at any depth. It is a line scanner in `internal/codemap`
(`jsItems`); `ork api sym` and `ork api refs` do not read `.js`. *Proposed (S1798):* `ork api outline` and `ork api sym` also read `.cs` files: types, constructors, methods and properties, and `ork api changed` lists those members. A changed `.xaml` file is listed by path only, and `ork api refs` stays Go only (`internal/codemap/codemap.go`, `csItems`). `ork api sym` also finds the positional parameters of a C# record as `Record.Param`, such as `BatchItem.RelativePath` (S1801, adj 1194; `internal/codemap/codemap.go`, `csParamItems`).

*Proposed (S813):* `ork api refs NAME` prints where a Go identifier is used,
as path:line with the enclosing function. It prints at most 150 lines and
needs no daemon. Every role brief names it.

*Proposed (S971):* `ork api refs PKG.NAME` keeps the uses written `PKG.NAME`
and the bare uses of NAME in files of package PKG, so a common name such as
`clitest.Main` can be told apart.

*Proposed (S1076):* `ork api refs NAME --match TEXT` keeps the uses whose
enclosing function name contains TEXT, case-sensitive, as outline's `--match`
does.

*Proposed (S1825):* `ork api refs NAME --guards` prints under each use the
`if`, `else`, `case`, `select`, `for` and `range` conditions that enclose it
inside its function, outermost first, as indented lines. An early return before
the use is not listed.

*Proposed (S1348):* `ork api outline PATH --match A --match B` keeps the
items whose name contains A or B. `--match` is plain text, not a pattern, so
`a|b` matches nothing and, unquoted, is a shell pipe that the approval hook
asks about.

*Proposed (S1633):* `ork api sym` has no `--match`; its PATH arguments
narrow it to the files or directories given. Passing `--match` gives a usage
error that says so.

*Proposed (S1610):* `ork api outline DIR` prints the outline of each Go,
C#, JavaScript, Python or Markdown file directly in DIR, in name order, with
`--match` applied to each; a file with no kept item is left out. The whole
text is at most 150 lines, whole files are left out past that, and `--json`
gives `dir`, `files` and `cut_files`. When the first file alone fills all 150
lines and more files follow, its text is one line shorter so the cut note
fits. *Proposed (S1649):* every brief's Helpers line says outline reads only
these five kinds of file. *Proposed (S1579):* the error for any other file,
`.html` included, names the supported types and says to use Grep and Read in
line ranges.

*Proposed (S804):* `ork api files ID` prints each path in the slice's Files
section, its line count, and the symbol each cited range sits in now, with
that symbol's current range. It prints at most 150 lines and needs no daemon.
*Proposed* (S1571): a path marked `(new)` that is already a file there
prints with its line count, like any other existing file. The implementer,
lead and part briefs carry the same text. Their Files
resolution section also carries the Locked testdata warning for a new
testdata file that a test locks (*proposed*, S1170, adj 1288), which this
command does not print. The same section also carries a Spec symbol case
note for a spec-named call that the worktree defines only with other letter
case (*proposed*, S1248, adj 1327), which this command does not print either.

*Proposed (S885):* when no symbol contains a cited range, it names the symbol
the bullet gives in backticks after the path (moved), or else each innermost
symbol the range overlaps, at most three (overlaps), with its current range;
a range that overlaps nothing and names nothing stays no symbol.

*Proposed (S896):* Files resolution and `ork api sym` also find package-level
var and const names, including entries of a grouped `var ( ... )` block.
When a cited range sits in a symbol other than the one the bullet names,
Files resolution prints the containing symbol and then the named symbol's
current range (moved). *Proposed (S923):* a named symbol that lies wholly
inside the cited range, such as a var block cited with its doc comment,
is printed as holds with its range, not as moved.
Outline, refs and changed are unchanged.

*Proposed (S898):* when a Markdown range sits in a heading section at least
30 lines long and more than three times the range, Files resolution also
prints the paragraph (a blank-line separated block) that starts nearest the
range's first line, with its range and its first line cut to 60 characters,
so a stale paragraph anchor shows.

*Proposed (S1060):* a paragraph that holds the whole range wins over a
nearer start. A Go range in a func or method of that size gets a block
line too: the innermost if, for, switch, select, case or func literal that
holds the range, with its range and first line.

*Proposed (S937):* when a Markdown bullet names a heading (its full text,
at least 8 characters), `the SNNN paragraph` or `the adj N paragraph` after
the path, and the cited range is not in that heading section or paragraph,
Files resolution also prints the named target's current range (moved).

*Proposed (S1045):* in a checkout that has `internal/codemap`, `ork api
outline`, `sym`, `refs` and `files` first print a note when that directory
differs from the commit the running ork was built at, uncommitted changes
included, since their output then comes from older codemap code. With
`--json` the note goes to stderr. A binary with no build commit, or a commit
the checkout lacks, prints no note. *Proposed (S1919):* the note prints once
per checkout and build in each temp directory (`TMPDIR`), so once in each Claude
or Codex role round. A Grok round gets no temp directory of its own, so it can
miss a note an earlier round claimed. With no absolute, writable `TMPDIR` it
prints on every call.

*Proposed (S805, adj 822):* `ork api spec ID` prints that slice's sections and
the status of every adj key they cite. It has no 150-line cap and needs no
daemon. The spec draft and spec check briefs carry those key lines and keep
the Slice JSON. *Proposed (S834):* the text view leaves out a section with no
body and a boundary that holds only the label, and `--json` keeps both. *Proposed
(S1629):* in a project with no `.adjudicate.json` it looks up no key and,
when the slice cites a key or number, says so in one line (`--json` sets
`no_decision_log` and lists no keys). *Decided (S1184, adj 1298):* the spec
draft and spec check briefs and `ork api spec` also list each uncited decided
adj record that refs a direct dependency of the slice and was decided on or
after the day of the slice's newest Implement write, where a promote counts as
a write. `--json` lists them in `dependency_decisions`, without the decision
text. A failed read prints one Check incomplete line and stops nothing.

*Decided (S983, adj 983, `launch.spec-check-slicer-config`):* `ork api config
KEY` runs `slicer config KEY --json` on the current directory's project and
prints the value: a string as is, any other value as one line of JSON;
`--json` prints the key and value. It takes exactly one key name and no value
or `--unset`, so it cannot change the config, and it needs no daemon. The spec
draft and spec check briefs name it.

*Proposed (S974):* when no section has text, the text view prints one line
that says so and names the empty headings.

*Decided (S835, adj 863, `api.spec-intro`):* the key lines open with the
command's own intro and carry no advisory line; the spec draft and spec check
briefs keep theirs.

*Proposed (S812, adj 838, roles.changed-base):* `ork api changed` prints the
branch's changed files and the functions and tests each diff hunk overlaps,
by name and line range. It prints at most 150 lines and needs no daemon. The
reviewer, gate and architect briefs name it. The base is the main checkout's
branch. A file under a `.slicer/render/` folder is listed by path only
*Proposed (S1720)*.

*Decided (S1803, adj 1195, adj 1196):* `ork api moved` is a read-only check
that the removed and added lines of the branch's diff match exactly. It
compares the lines of the diff and of the untracked files as multisets, with
no line ignored, so new package, import and license lines of a split file are
listed for the reviewer to judge. It lists the unmatched lines as path:line
with their text and reports whether moved lines keep their order in each new
file. It prints at most 150 lines, exits 0 whether or not lines differ, and
needs no daemon. *Proposed (S1803):* an untracked symlink or binary file, and
a tracked binary change, is listed as not read, so its target or bytes are not
printed. *Proposed (S1963):* the order check counts only non-blank lines whose
text occurs once in the removed lines and once in the added lines. Other lines,
such as a `)` that a new import block repeats, are not counted, so a reorder of
those lines alone is not reported. A repeated line pairs with the earliest equal
copy, so which equal copy is listed as unmatched may differ from the one
removed. A reorder of counted lines still reports `order differs`. The order
result prints before the unmatched lists, so the line cap does not hide it.

*Proposed (S851):* `ork api tests [PKG...]` runs `go test -json` in the
current directory (adj 867, decided) and prints `Tests: N passed, M failed`
for the top-level tests, then the skipped count and the failed tests and
packages by name and, *proposed (S1233)*, each skipped test by name
(`Skipped test: PKG NAME`, `skipped_tests` in `--json`), at most 150 lines.
It exits 1 when go test fails. `-run RE` and `-count N` pass through to go
test; with no PKG it tests `./...`. It needs no daemon. Unlike the other
`ork api` commands it runs a command. The implementer, lead, part and gate
briefs name it.

*Proposed (S976):* `--ci-path` runs go test with PATH set to a temporary
directory of links to Go, git and system basics, without claude-local,
claude, codex, grok, slicer or rg, as on CI, and prints a `PATH: CI-like`
line first (`ci_path` in `--json`). `Bash(ork api *)` already allows it.
Adj 908 decided to file this need.

`--symlink-tmpdir` (S2073, adj 1299) runs go test with `TMPDIR` set to a
symlink to a temporary directory and `GOTMPDIR` unset. It removes the link and
its directory afterwards, prints a `TMPDIR: symlink to a temporary directory`
line first (`symlink_tmpdir` in `--json`), and needs no new permission.

*Proposed (S1187):* `ork api pyinspect` prints the signature and doc, or with
`--source` the source, of one Python standard library name, through
`python3 -I -c` with a fixed program. It refuses a name outside the standard
library, and a name with a `__main__` part, `antigravity` or `idlelib.idle`,
whose import runs a program. It is how a role checks a stdlib claim (Jon,
2026-12-11). The spec draft and spec check briefs name it (S1189, adj 1300).

*Proposed (S1228):* `ork api color` prints the HSL hue of each hex color (#RGB
or #RRGGBB) and, with `--against HEX`, its WCAG 2 contrast ratio against that
color. It is pure Go and reads no files, so a read-only role can check a color
spec without an interpreter (Jon, 2026-12-12).

*Proposed (S233):* `ork ai instructions` prints a short guide for an agent that
drives ork from the command line, and `ork ai skill` prints a `SKILL.md` built
from the same text (front matter `name: ork`, then the guide). Both read the
text embedded in the binary, so it follows the CLI, and neither needs the
daemon. `--output PATH` writes the skill to one file, creating parent
directories. `--install` writes `.claude/skills/ork/SKILL.md`,
`.agents/skills/ork/SKILL.md` and `.grok/skills/ork/SKILL.md` under the current
directory. A file that holds other text is kept and the command exits 1 naming
it, with nothing written, unless you add `--force`; a file that already holds
the text is left alone. With `--json`, `ai instructions` prints `{"text": ...}`
and a write prints `{"written": [PATH, ...]}`, plus `unchanged` when a file
needed no write. Checking a skill into a project is the owner's call.

*Proposed (S1759):* `ork ai tick` prints the orchestrator tick guide: how to act
on `ork wave tick` output (land then push, answer routine questions, batch owner
questions, refill slots, spec ahead, rebuild a stale idle daemon, check CI, file
tool friction, fix local runs instead of falling back). `ork ai skill --install`
also writes it as the `ork-tick` skill beside `ork`.

*Proposed (S1760):* `ork ai hook --install [--force]` adds a Claude Code
SessionStart hook to `.claude/settings.json` that runs `ork wave tick` for every
registered project, so each session and each resume starts from the tick report.
It keeps every other setting, leaves a matching hook alone, and refuses to
replace a different ork hook without `--force`. It needs no daemon.

*Decided (S1355; adj 994, 1367, 1369):* `ork ai hook --install` also adds a
Claude Code PreToolUse hook for Bash that runs `ork ai hook --guard`. The guard
denies a Bash `ork run P ID --yes` with no `--answer` while
`ork run P ID --questions` exits 3, so a plan with open spec questions is not
confirmed blind. Other commands are allowed, and a failure of the guard never
blocks. The tick guide that `ork ai tick` prints now also carries the
outer-loop rules: read the questions before a reconfirm, land then push main,
retry on index.lock races, commit tracking edits promptly, and watch local runs
with `ork wait`. Codex and Grok sessions do not run Claude Code hooks, so for
them only the guide text applies.

*Proposed (S722; adj 767, 768):* `ork ai feedback` prints the one tool feedback
entry that ork, slicer and adj share: its fields (tool, kind, proposal,
evidence, source, project, item, run, date, key), its three kinds (`friction`,
`feature`, `deterministic-check`; slicer's `bug` is `friction`), the key rule, and the
report line that roles end a report with. It needs no daemon, and every read-only
Claude role may run that exact command (S2003, adj 1260). `--json` prints
`{"text": ...}`. slicer and adj adopt the entry in their own slices.

*Proposed (S726; adj 778, 779, 780):* ork also reads the feedback log of the
registered project named `slicer` (through `slicer feedback --json`, never the
log file) and stages each entry that the project's adj does not hold yet in the
feedback inbox (S2098: before that, it asked the owner in adj). An entry that adj
holds is not staged. The daemon reads the log when it reads the project's
decided records, at most every five minutes.

*Proposed (S723; adj 768, 771; S2098):* `ork feedback P --tool T --kind K
--proposal TEXT --evidence TEXT --by NAME` stages that entry from outside a run,
for an owner or an orchestrator, in the feedback inbox. It gets the key and the
routing to the tool's registered project, as a role's entry does. `--by` names
who reports it and has no default. `--item ID` is the item it came up on and
`--run RUN` names an ork run, kept with the entry. It prints
`staged KEY for PROJECT`. A key whose entry was dropped prints
`KEY is already dropped`, a key already published prints
`ID in PROJECT is already filed`, and a key that adj already holds prints
`already asked as adj #N in PROJECT`; nothing is staged for those.

*Proposed (S2098):* the owner works the inbox from the command line:
`ork feedback inbox` lists the staged entries, each showing how many different
runs reported it; a run is a different ork run id, or a spec check of a
different set of items in a project, while a feedback log entry, or a
hand-filed report without `--run`, adds none. Accept an entry once two runs
have reported it, though an entry with fewer runs may still be accepted;
`ork feedback accept KEY` asks
`publish to PROJECT? [y/N]`, needs a terminal, and on y adds the item to the
project's main checkout as one commit pushed to its upstream, with the commit
`Tool feedback: ID TITLE` and no trailer. It prints `filed ID in PROJECT`,
`noted on ID in PROJECT` for a repeat of an open slice, or
`ID in PROJECT is already filed`; `ork feedback merge KEY INTO` moves
one entry's sources into another; `ork feedback drop KEY` drops an entry, which
is then not published. A failed accept keeps its reason on the entry, which stays
staged. Accept refuses a checkout with uncommitted changes, one that is not on
main, or one whose main is ahead of its upstream.

*Proposed (S765):* a similar done item also prints `possibly covered by done ID, ID`, on accept.

*Proposed (S1823):* `ork feedback consolidate P` lists the groups of likely duplicate open tool-feedback slices of P, with a proposed keeper for each group, and changes nothing. `ork feedback consolidate P --apply KEEPER` confirms the group of KEEPER: its duplicates are retired into KEEPER, and KEEPER gets one note that lists them. Two open slices of one tool are likely duplicates when their titles share most of their words or nearly match (adj 1227 `feedback.consolidate-match`). The keeper is the slice with the most notes, then the lowest number (adj 1228 `feedback.consolidate-keeper`). `--json` prints the result object.

*Decided (S1821; adj 1158, 1220, 1236, 1237):* after an ID clash with origin, `ork refile P` re-files the local-only slices and open adj asks of P's main checkout under fresh IDs on top of origin. It fetches origin and reads the base, local and origin tracking states. Before any write it refuses, and changes nothing, when the checkout is not on main, has no upstream, has staged changes or uncommitted tracking files, or a landing is in progress; when a local commit changes a file that is not tracking; when a local-only adj record is not open; when a local-only slice is neither open nor parked; or when a local edit changes an existing slice or record other than by adding a note. Otherwise it keeps the old main on a backup branch named `ork-refile-backup-` and a UTC stamp, resets main to origin, files the local-only items again with a note of each old ID, carries the notes added to existing slices, and commits the tracking files. The branch refusal applies even with no clash; the other refusals apply only after a clash, and with no clash otherwise it does nothing. ork never decides an adj record itself.

*Proposed (S405; adj 462 for the ranges):* `ork tracking commit P` commits the tracking files that
filing slices, spec answers and owner decisions leave uncommitted on the base
branch, in one commit, in place of `git add .slicer decisions` by hand. It takes
`.slicer/` without `config.json` and `relay-roles.json`, plus the adj store
folder named in `.adjudicate.json`; the subject names the slice IDs and adj
numbers (consecutive runs as ranges, such as `S387-S389; adj 402-405, 410-446`),
and there is no message flag. `--leave PATH` (repeatable) keeps a
tracking path out. It refuses, committing nothing, when any other path is
staged, when the main checkout is not on the base branch (`--base BRANCH`,
default `main`), or when there is nothing to commit (code `nothing_to_commit`,
exit 1). An unstaged edit to another file stays as it is. It prints
`committed 3b1c2d4 Tracking edits on main: S9; adj 7 (3 files)`. It runs
`slicer render` first, so the render it commits is current and none is left
modified; a render error stops it with nothing committed. *Proposed (S932):* while a spec check, spec answer or spec draft runs on the project, it waits up to 10 seconds, then refuses with code `refused` and asks you to run it again when that ends.

Every command takes `--json`. Exit codes: 0 ok, 1 failure, 2 usage
(`internal/cli/cli.go`, `ExitUsage`); `ork wait` also returns 3 question pending, 4
nothing active, 5 timeout (S257, *proposed*) and 6 a stage end (S403,
*proposed*).

`ork COMMAND --help` (or `-h`) and `ork help COMMAND` print that command's
usage and exit 0; `ork projects --help` prints every `ork projects` form
(S290, *proposed*).

## 15. What ork does not do yet

The owner still does these outside ork today. The list and a proposed slice
for each is in [orchestrator-parity.md](orchestrator-parity.md).

- Edit the role matrix (`slicer relay-roles ...`); ork shows it and can copy
  one project's matrix to others (`ork roles matrix copy`).
- Write or fill in slice specs, and add or promote roadmap items by hand.
- Decide in adj: ork can file an answer you give, but you make decisions
  with `adj` (`AGENTS.md`, Decisions).
- Pull and rebuild slicer or adj, and rebuild ork.
