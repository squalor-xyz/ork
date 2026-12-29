// SPDX-License-Identifier: GPL-3.0-or-later

// Package cli is ork's command line: argument parsing and output for status,
// projects, roles and doctor. Every command takes --json (cli.json). The exit
// code is 0 for success, 1 for a failure and 2 for a usage error; ork wait
// also returns 3, 4, 5 and 6 (ExitWaitQuestion and the codes after it). Spec
// question listings and incomplete answer batches return 3 (S312, proposed).
package cli

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/squalor-xyz/ork/internal/daemon"
	"github.com/squalor-xyz/ork/internal/ipc"
	"github.com/squalor-xyz/ork/internal/roles"
	"github.com/squalor-xyz/ork/internal/runrec"
)

// Exit codes.
const (
	ExitOK      = 0
	ExitFailure = 1
	ExitUsage   = 2
)

// Exit codes of ork wait (S257, *proposed*; adj 201, cli.wait-exit-codes, and
// S403, *proposed*; adj 450). A wait that ends on a state change exits 0, as
// any command that did its work. With several runs, 3 beats 0, and 0 beats 6.
const (
	ExitWaitChanged       = ExitOK // a run changed state, or entered an --until state
	ExitWaitQuestion      = 3      // a run is paused on an owner question
	ExitWaitNothingActive = 4      // every run is final or unknown, or the project has no unfinished run
	ExitWaitTimeout       = 5      // --timeout passed with no stop condition
	ExitWaitStage         = 6      // --stage: a role round ended and no run changed state
)

const (
	defaultStartWait = 5 * time.Second
	defaultPollEvery = 50 * time.Millisecond
)

// codeUsage and codeDaemon are the error codes the CLI itself prints in a
// --json error object. Errors from the daemon keep the daemon's code.
const (
	codeUsage  = "usage"
	codeDaemon = "daemon_unavailable"
)

var usageText = strings.NewReplacer(
	"{CONTRACTS}", roles.AcceptedContractsPhrase(),
	"{ADJ}", roles.AcceptedAdjContractsPhrase(),
).Replace(usageTemplate)

const usageTemplate = `usage: ork COMMAND [ARGS] [--json]

  ork run P ID [--yes] [--well-specified y/n] [--split y/n] [--slivers]
                              [--review-each-sliver] [--spec-check off]
                              [--questions | --answer KEY=LABEL ...]
                              [--stop-after land|commit] [--allow-no-check]
                              [--implementer VENDOR:MODEL:EFFORT]
                              [--reviewer VENDOR:MODEL:EFFORT]
                              [--architect VENDOR:MODEL:EFFORT|off]
                              [--budget-minutes N] [--budget-tokens N]
                              role flags repeat to set the whole chain
                              show the plan and launch one slice; refused
                              when the project has no check command, unless
                              --allow-no-check
                              plans well specified y and split n unless the
                              flags say otherwise
                              --well-specified and --split do not skip
                              the spec check.
                              --spec-check off skips it for this start; refused
                              with --questions or --answer
                              --slivers runs the parent's slivers as one
                              chain in the parent's worktree. Each runs the
                              round check and its Check rows, and one review
                              and one gate run after the last sliver;
                              --review-each-sliver gives each its own.
                              --questions prints all spec questions and starts
                              nothing; --answer KEY=LABEL (or =N, or =text)
                              repeats for every question (#N when there is no
                              key). Input that is not a terminal is never read
                              for answers: the questions print and it exits 3
  ork wave suggest P          show slicer's suggested waves
  ork wave tick [P] [--buffer N] [--json]
                              print read-only tick facts and next actions
  ork wave spec-ahead P [--buffer N] [--batch K]
                              draft, apply and spec-check the next K unspecced
                              slices when fewer than N are ready (S863, adj 972)
  ork wave define --project P NAME ITEM... [--replace]
                              save the items under NAME (proposed: saved waves,
                              kept in waves.json beside the registry); a name
                              already saved is refused unless --replace
  ork wave list [--project P] list saved waves with each item's status
  ork wave rm [--project P] NAME
                              remove a saved wave; --project is needed only when
                              NAME is saved for more than one project
  ork wave start [--project P] NAME [the flags below]
                              start the saved wave NAME; a member that is done,
                              retired or gone from slicer is skipped and named
  ork wave start P --next [--release-target T] [--wave N] [the flags below]
                              suggest the next planned wave within the cap
  ork wave start P ITEM... [--yes] [--well-specified y/n] [--split y/n]
                              [--spec-check off]
                              [--questions | --answer ITEM:KEY=LABEL ...]
                              [--stop-after land|commit] [--allow-no-check]
                              the run lineup and budget flags, for every item;
                              well specified y and split n unless overridden
                              show the plans and launch the chosen items;
                              refused with no check command, as ork run
                              --spec-check off skips the check for this start;
                              refused with --questions or --answer
  ork spec draft P ID         draft the spec sections of one slice with the
                              spec check's row (proposed: a read-only role;
                              it may draft every section from the title
                              alone), print each section's current text and
                              its new text, and ask y or n for each; a y
                              replaces that section with slicer edit, and
                              nothing is written before it; needs a terminal;
                              --apply writes every section that can be applied
                              without a terminal or a question, prints the
                              problems and the owner question, and exits 0;
                              --apply --check takes one or more ids, drafts
                              and applies each, runs the spec check and prints
                              ID: ready or ID: held; a draft with an owner
                              question prints ID QUESTION: and is not written;
                              --check requires --apply; --json with --check
                              is a usage error; --answer with two or more ids
                              is a usage error;
                              --json prints the draft and applies nothing;
                              --answer KEY=LABEL (proposed, repeatable; #N=...
                              for a question with no key) files the answer to
                              a question of the last draft in adj and drafts
                              again, so the sections cite it
  ork approve RUN [--later-checks]
                              finish and commit a passed slice; it stops on an
                              open human check, unless --later-checks marks
                              every open one later first and names each
  ork approve WAVE-ID         approve each run of a wave that awaits approval,
                              in start order; stops at the first run that does
                              not end committed; refused, approving nothing,
                              while any human check is open
  ork check RUN N [ticked|later|open]
                              mark human check N of a slice that awaits approval
  ork check RUN all later     mark every open human check later; approve nothing
  ork fix RUN TEXT            send a fix note to a fix round
  ork stop RUN|WAVE           stop a slice or every unfinished run in a wave
  ork new P TITLE [--why TEXT|-] [--from ITEM] [--from-note N]
                              [--size S|M|L] [--importance N]
                              [--urgency N] [--effort N]
                              file a slice from a request or note
  ork note P ITEM [--] TEXT   add a slice note; quote TEXT; leading - is literal
                              TEXT - reads stdin; --json before P or after TEXT
  ork feedback P --tool T --kind K --proposal TEXT --evidence TEXT --by NAME
                              [--item ID] [--run RUN] [--json]
                              stage tool feedback from outside a run (proposed,
                              S723, S2098) in the feedback inbox with its key
                              and target routing; kind is friction, feature or
                              deterministic-check; a feature entry that adj
                              already holds is named, not staged; see ork ai
                              feedback
  ork feedback inbox [--json] list the staged feedback entries (proposed,
                              S2098)
  ork feedback accept KEY [--json]
                              publish a staged entry to its project, with one
                              commit and one push, after you answer y (proposed,
                              S2098); needs a terminal
  ork feedback merge KEY INTO [--json]
                              move the sources of staged KEY into INTO
                              (proposed, S2098)
  ork feedback drop KEY [--json]
                              drop a staged entry; it is not published
                              (proposed, S2098)
  ork feedback consolidate P [--apply KEEPER] [--json]
                              group likely duplicate open tool feedback slices
                              and propose a keeper for each group (proposed,
                              S1823; adj 1226); nothing changes until --apply
                              KEEPER retires that group's duplicates into it
  ork file RUN N              file a later finding as a slice
  ork finding RUN N (accept | TEXT)
                              answer an owner finding; accept takes the
                              recommended option
  ork adj answer P ID (--option LABEL | --text TEXT)
                              show the question and confirm an adj answer
  ork adj ask P TITLE [--key K] [--context TEXT|-]
                              [--option LABEL:SUMMARY]...
                              [--tradeoffs LABEL:TEXT]...
                              [--recommend LABEL] [--reasoning TEXT]
                              [--ref R]... [--tag T]...
                              ask an adj question without deciding it
  ork tracking commit P [--base BRANCH] [--leave PATH]...
                              commit P's uncommitted tracking files in one
                              commit on the base branch (main unless --base)
                              of its main checkout: slicer's .slicer files,
                              without config.json and relay-roles.json, and
                              the adj store's files (proposed: the store
                              folder named in .adjudicate.json); the subject
                              names the slice IDs and adj numbers (consecutive
                              runs as ranges); no message
                              flag; --leave keeps a tracking path out and
                              repeats; refused, committing nothing, when
                              another path is staged, when the checkout is not
                              on the base branch, or when there is nothing
                              to commit
  ork refile P [--json]
                              re-file P's local-only slices and open adj asks
                              under fresh IDs on top of origin after an ID
                              clash with origin (S1821); the old main stays on
                              a backup branch; refused, changing nothing, when
                              the checkout is not on main, has uncommitted
                              tracking files or staged changes, or a landing
                              is in progress, or the local commits change a
                              code file, change an existing item other than by
                              adding a note, or hold anything but open or
                              parked slices and open asks; with no clash, does
                              nothing
  ork answer RUN TEXT [--read PATH ...] [--wait]
                              answer and resume a paused role; returns once
                              it runs, --wait waits until it rests; --read
                              grants read-only access to PATH (absolute, or
                              ../ from the project root) for the rest of the
                              run (repeat; adj 1274)
  ork dismiss RUN [--force]   clear a stopped run from Needs you; removes its
                              clean worktree and a merged branch; --force also
                              removes a worktree with uncommitted changes and
                              deletes an unmerged branch after printing its
                              head SHA
  ork prune --older-than DURATION [--dry-run]
                              remove old final runs' temporary files
  ork retry RUN [TEXT] [--wait] [--rounds N] [--accept-shape | --again]
                              [--allow PATTERN ...] [--restart-chain]
                              [--merge-main]
                              [--implementer VENDOR:MODEL:EFFORT ...]
                              retry a paused role or step, with an optional
                              note for the rerun; returns like answer;
                              a stopped run resumes from its worktree with
                              N more implementer rounds (default 2) and
                              takes no TEXT; --restart-chain restarts the
                              role's vendor chain at its first row, skipping
                              a vendor still out (a plain retry keeps the
                              row it was on); --merge-main fast-forwards the
                              run's branch to main and takes no TEXT at a
                              rounds pause, where the checks run before the
                              next implementer round; git or the run's state
                              refusing it refuses the retry and changes
                              nothing;
                              --implementer replaces the implementer chain
                              from its first row and repeats for alternatives;
                              --allow grants a tool pattern to
                              this run's implementer only, also while
                              other runs of the project run, and writes
                              no registry; after two shape pauses in a
                              row a plain retry is refused: --accept-shape
                              keeps owner findings that have no options,
                              --again runs the role once more
  ork stats [PROJECT] [--since DATE] [--friction] [--usage] [--score] [--trial]
                              show slicer's relay-run statistics; all-time
                              by default, current directory without PROJECT;
                              --friction shows ork's own count and cost of
                              merge-conflict pauses, stray-tracking landing
                              stops, unclassified exits, rebuild waits and
                              flaky retries, and drafts a feedback entry for
                              a kind that repeats (proposed); --usage shows
                              steps, tokens, cost and role time per role,
                              vendor and model, non-ok exits, rounds per run,
                              fix rounds that followed no fix finding, and
                              finding kinds per role (proposed);
                              --score shows the 0-100 implementer score per
                              model and slice size, with its scorecard;
                              --trial shows the counted local size trial runs
                              beside the haiku figures for the trial size
  ork handoff save [--prompt FILE] [--scratch DIR]
                              write the session handoff snapshot (runs, caps,
                              vendor outs, open asks, ready queue); --prompt
                              stores FILE as the tick prompt that every later
                              save repeats; --scratch puts the markdown copy in
                              DIR (proposed, S1585)
  ork handoff resume          print the saved handoff; needs no daemon
  ork handoff note add [--project NAME] TEXT
  ork handoff note list [--project NAME]
  ork handoff note done ID...
                              keep session notes per project (the project at
                              the working directory by default); each save
                              shows the 10 newest per project (proposed, S1620)
  ork auto on|off PROJECT     put the project on the autopilot allowlist or take
                              it off; every 10 minutes the daemon runs the wake
                              steps (tracking commit, push, as the project's
                              settings say) for each project on it and saves
                              the handoff
  ork auto status [--json]    show each project's switch and its last pass
  ork auto pass [PROJECT] [--json]
                              run one autopilot pass now, for every project on
                              it or for PROJECT even when off, then show the
                              status (proposed, S1646; adj 1111)
  ork dashboard [--all | --project NAME] [--html [--out DIR]]
                              [--addr HOST:PORT] [--since DATE] [--release KEY]
                              [--static]
                              serve the web dashboard live on 127.0.0.1
                              until Ctrl-C (all projects by default);
                              --html writes a static page instead and
                              prints its paths; --project NAME is that
                              project's relay report page; --since and
                              --release need --project, and --release
                              also needs --html; --static (with --html)
                              writes the small page with no script, data
                              or refresh
  ork dashboard publish [--out DIR]
                              build the static pages that have an artifact
                              slug and write publish.json, which lists what
                              to publish; ork does not publish
  ork status [--project P] [--summary]
                              projects, needs-you counts, runs in progress
                              and active relays; a run row starts with its
                              ork- id and shows when its state began; a row
                              that says relay is slicer's, and its id is not
                              a RUN; --summary shows running, needs you,
                              blocked and next for one project
  ork show RUN [NAME]         print why a run is paused, its reports, checks
                              and findings; NAME prints one report or log
  ork wait [RUN...] [--until STATE,...] [--timeout D] [--project P]
                              [--stage] [--wake]
                              block until a run changes state and print it;
                              with --until, until it enters one of question,
                              awaiting-approval, paused, stopped, landed; a
                              pending question always ends the wait; several
                              RUN follow them together and print one line per
                              run that is done; without RUN, follows every
                              unfinished run of P (or of the only registered
                              project); --stage also ends the wait when a role
                              round ends; --wake prints the short status and,
                              when the project settings say so, commits
                              tracking files and pushes, and files open later
                              findings when file_later is on, and re-files an
                              ID clash with origin when wake_refile is on (off,
                              it only reports the clash), before the wait
                              and again after it; exit 0 changed, 3 question
                              pending, 4 nothing active, 5 timeout, 6 stage
                              end only
  ork projects list           list the registered projects
  ork projects show NAME      print every setting of a project, one block per
                              owner: ork's registry entry and global settings,
                              slicer's config and role matrix, and adj; text
                              leaves out vendor_env values, --json prints them
                              masked
  ork projects add [PATH] [--name N]
                              register a project
  ork projects add --scan DIR [--yes]
                              list the projects below DIR; add the tracked
                              ones after a yes, or at once with --yes
  ork projects rm NAME        unregister a project
  ork projects setup NAME STEP [--dry-run] [--json]
                              run slicer-init, relay-roles-init, adj-init or
                              adj-off; --dry-run prints the command only
  ork projects pin NAME [--relay N] [--adj M]
                              pin slicer at N ({CONTRACTS}) through slicer.
                              Or adj at M ({ADJ}); at least one flag.
                              needs no daemon
  ork projects unpin NAME [--adj]
                              clear both pins, or only the adj pin with
                              --adj; a project with adj off clears slicer
  ork projects set NAME [--push on|off] [--ui-doc PATH] [--ui-pass-skills A,B]
                              [--help-command CMD]
                              [--report-artifact SLUG]
                              [--reviewer-scripts A,B]
                              [--feedback-for TOOL[,TOOL]]
                              [--file-later on|off] [--wake-commit on|off]
                              [--wake-refile on|off]
                              [--bell on|off] [--mute on|off]
                              [--auto-land on|off] [--notify CMD]
                              [--auto-answer on|off]
                              [--auto-answer-routine on|off]
                              [--spec-check-rows rNN,rNN]
                              [--ui-pass-rows rNN,rNN]
                              [--worktree-pattern P] [--branch-pattern P]
                              [--check CMD] [--round-check CMD] [--no-verify]
                              [--slicer-check CMD]
                              [--build CMD] [--auto-rebuild on|off] [--dry-run]
                              [--check-minutes N]
                              [--cap N] [--budget-minutes N] [--budget-tokens N]
                              [--local-trial SIZE:N]
                              [--spec-ahead-buffer N]
                              [--env-line LINE]... [--ref-bundle PATH]...
                              [--preset go|python]
                              [--permission ROLE=read-only|ROLE=]...
                              [--allow ROLE=PATTERN]... [--replace-allow]
                              [--vendor-env VENDOR:KEY=VALUE]...
                              [--unset-vendor-env VENDOR:KEY]...
                              change a project's optional fields; an empty
                              value or 0 clears one; --ui-pass-skills takes
                              one comma-separated value; --spec-check-rows
                              lists the matrix rows the spec check runs on, in
                              order, as r16,r24 (a listed row leaves every
                              run's reviewer and gate chains); --ui-pass-rows
                              lists the UI pass rows in order, as r36,r14
                              (a listed row also leaves those chains; empty
                              restores the rule defaults); --reviewer-scripts
                              lists project scripts, comma-separated, that a
                              claude reviewer and gate may run as python3 -I -B
                              (empty clears them); --env-line
                              repeats to give the whole list, and one empty
                              --env-line clears it; --ref-bundle repeats to
                              give the reference files copied read-only into
                              every run's refs dir at launch (absolute paths,
                              distinct base names), and one empty --ref-bundle
                              clears it; --preset sets the implementer's full
                              allowlist for a language, with the check
                              command's pattern; --allow adds a pattern to the
                              role's list (the default list when it has none)
                              and --replace-allow makes the call's patterns
                              the whole list; a role or a vendor key changes
                              alone; --unset-vendor-env removes a key and an
                              empty --vendor-env value is kept; --check and
                              --round-check are refused when the command
                              cannot run in the project's folder (first word
                              not found, a named file missing) unless
                              --no-verify, which ork remembers
                              for the project; --slicer-check runs after the
                              installed slicer check in every check and is
                              logged for the reviewer, never the gate;
                              --bell sets the terminal bell
                              for the project, and the TUI reads it at start;
                              --mute on hides the project's asks from status,
                              the web dashboard and the TUI's Needs you list;
                              they stay open;
                              --auto-land is on unless set off: ork then
                              approves and lands a run whose gate passes, with
                              no open owner finding and green checks, and its
                              human checks go to human-checks-todo.md;
                              --auto-answer is off unless set on: ork then
                              answers a question that a role marks routine,
                              when it has no decision key and its recommended
                              option is keep, with that option; ork show marks
                              the answer as ork's;
                              --auto-answer-routine is off unless set on: ork
                              then answers a question a role marks routine,
                              under the owner's standing delegation: a keyless
                              one with any recommendation, or a keyed one whose
                              key is not in a major area (stack, release,
                              scope, boundary, vendor, launch), when adj files
                              the answer as ork's own; ork also decides a spec
                              draft whose questions are all routine, once per
                              slice;
                              --auto-rebuild is off unless set on, and needs
                              --build and a self-host project: the daemon then
                              holds new role starts after a landing that leaves
                              it behind main, lets running roles end, builds,
                              and restarts itself; a failed build keeps the old
                              daemon;
                              --spec-ahead-buffer N drafts specs ahead while
                              fewer than N slices are ready (default 8; S1898,
                              adj 1175), and 0 clears it;
                              --local-trial SIZE:N gives the next N
                              well-specified slices of size S, M or L,
                              effort 1 or 2, to the local implementer whole
                              (S2211, adj 1458), and an empty value clears it;
                              while runs are unfinished only --cap, --bell,
                              --mute, --notify, --file-later, --wake-refile,
                              --ref-bundle, --feedback-for, --local-trial,
                              --spec-ahead-buffer,
                              --report-artifact, the budgets and the worktree
                              and branch patterns may change;
                              --dry-run runs every check and shows the change
                              without saving
  ork settings show [KEY]     show global_cap, local_slot_cap and
                              daemon_idle_minutes, stored and effective,
                              dashboard_artifact and vendor_out_minutes; a
                              KEY (a set flag name, such as global-cap)
                              prints its bare effective value
  ork settings increase (--global-cap N | --daemon-idle-minutes N)
                              add N (negative allowed) to the effective value
                              and print the new one; a result below 1 is
                              refused
  ork settings decrease (--global-cap N | --daemon-idle-minutes N)
                              subtract N the same way
  ork settings set [--global-cap N] [--local-slot-cap N]
                              [--daemon-idle-minutes N]
                              [--dashboard-artifact SLUG]
                              [--vendor-out-minutes VENDOR=N]...
                              change them; --local-slot-cap is the most local
                              rounds at once (default 2); SLUG is the artifact
                              of the published all-projects page; VENDOR=N sets
                              how many minutes an automatic out mark of that
                              vendor lasts (default 60, codex 120); 0 or an
                              empty SLUG clears one; allowed while runs are
                              unfinished
  ork vendor [list]           list the vendors the daemon remembers as out;
                              marks happen on their own and end after the
                              vendor's out minutes (60 by default, codex 120)
                              or at a restart; marks set with
                              ork vendor out stay across a restart
  ork vendor out NAME [--reason TEXT] [--until TIME]
                              mark claude, codex or grok out until back, or
                              until TIME (HH:MM, YYYY-MM-DD HH:MM or a full
                              date and zone); a restart keeps it
                              also accepts claude-local, codex-local and
                              grok-local, with independent marks
  ork vendor back NAME        say the vendor is back; ends the mark early
  ork roles print [ROLE]      print the embedded role prompts
  ork roles matrix P          show the role matrix as slicer prints it, then
                              which rows ork uses, skips or does not run
  ork roles matrix apply P (--file PATH | --stdin) [--dry-run] [--json]
                              apply a slicer matrix change set
  ork roles matrix copy FROM (TO... | --all) [--dry-run] [--yes] [--json]
                              copy FROM's role matrix to other projects; each
                              keeps its own Spec check and UI pass rows; asks
                              per project unless --yes
  ork roles matrix pin P      sync P's role matrix from ork's before each run,
                              wave and autopilot pass
  ork roles matrix unpin P    stop syncing P's role matrix from ork's
  ork roles matrix resync P [--yes] [--json]
                              overwrite P's role matrix with ork's, after a
                              preview and a question unless --yes
  ork daemon run              serve the daemon in the foreground
  ork daemon status           show daemon build, state and running roles
  ork daemon stop [--force]   stop the daemon
  ork daemon restart [--force] [--rebuild | --drain] [--drop-path]
                              stop and start the daemon
  ork doctor [--upgrade]      check the slicer and adj versions, the vendor
                              CLIs, and the slicer contract here and for
                              each registered project with its pin; print the
                              path of this ork binary; print the commands to
                              upgrade a tool that is behind or missing
                              (slicer, adj and ork with --upgrade), and run
                              none of them
  ork ai instructions         print the guide for an agent that drives ork
                              (proposed, S233); needs no daemon
  ork ai tick                 print the orchestrator tick guide
                              (proposed, S1759); needs no daemon
  ork ai hook --install [--force] [--json]
                              add Claude Code hooks: a SessionStart hook that
                              runs ork wave tick, and a PreToolUse guard for
                              Bash (ork ai hook --guard); keep other settings;
                              replace a different ork hook only with --force;
                              needs no daemon
  ork ai hook --guard         the PreToolUse guard: read the hook payload on
                              stdin and deny a blind ork run P ID --yes while
                              spec questions remain open (S1355); it asks the
                              daemon, and allows the command when that fails
  ork ai feedback             print the shared tool feedback entry (proposed,
                              S722); needs no daemon
  ork ai skill [--output PATH | --install] [--force]
                              print the ork SKILL.md built from that guide;
                              --output writes one file; --install writes
                              ork and ork-tick skills under .claude, .agents
                              and .grok under the current directory; a file
                              with other text is kept unless --force; needs
                              no daemon
  ork api outline PATH [--match TEXT]... [--json]
                              print a Go, C#, JavaScript, Python or Markdown
                              outline; repeat --match to keep items that
                              match any TEXT; at most 150 lines; needs no
                              daemon
  ork api sym NAME [PATH...] [--json]
                              print one definition, or the places a name
                              is defined in a Go, C# or Python file; at most
                              150 lines; needs no daemon
  ork api refs NAME|PKG.NAME [PATH...] [--match TEXT] [--guards] [--json]
                              print each use of a Go identifier as
                              path:line with the enclosing function,
                              at most 150 lines; needs no daemon
  ork api files ID [--json]
                              print each Files path, its line count,
                              and the symbol each cited range sits in;
                              at most 150 lines; needs no daemon
  ork api spec ID [--root DIR] [--json]
                              print that slice's sections and the
                              status of every adj key they cite; no
                              line cap; needs no daemon
  ork api config KEY [--root DIR] [--json]
                              print one slicer config value of this
                              project; read-only; needs no daemon
  ork api changed [--json]    prints the branch's changed files and
                              the functions and tests each diff hunk
                              overlaps, by name and line range, at
                              most 150 lines, and needs no daemon
  ork api moved [--json]      compares the removed and added lines of
                              the branch's diff and prints at most 150
                              lines, and needs no daemon
  ork api tests [-run RE] [-count N] [--ci-path] [--symlink-tmpdir]
                              [PKG...] [--json]
                              run go test -json and print the Tests:
                              N passed, M failed line, the skipped
                              count, the failed names and the skipped
                              names; at most 150 lines; needs no
                              daemon; --ci-path runs it with only Go,
                              git and system basics on PATH;
                              --symlink-tmpdir runs it with TMPDIR set
                              to a symlink, as on macOS
  ork api pyinspect NAME [--source] [--json]
                              print the signature and doc, or with
                              --source the source, of one Python
                              standard library name; at most 150
                              lines; needs no daemon
  ork api color HEX... [--against HEX] [--json]
                              print the HSL hue of each hex color and,
                              with --against, its WCAG contrast ratio;
                              needs no daemon
  ork api worktree SUB ARGS
                              build the worktree's cmd/ork into a temporary
                              directory and run ork api SUB ARGS with it; SUB
                              is one read-only subcommand (not tests,
                              worktree or run-split); needs no daemon
  ork api run-split [--json] CMD [ARG...]
                              run CMD in the worktree with no shell, only
                              when the role's allowlist admits it, and print
                              its stdout, stderr and exit code apart (labeled
                              text, or one object with --json); needs no
                              daemon

RUN is the ork- id that starts a run's row in ork status. The run- id of a
relay row is slicer's, and the commands refuse it.
Every command takes --json. Exit codes: 0 ok, 1 failure, 2 usage; ork wait
also returns 3, 4, 5 and 6 (see above).
`

// Tools names the CLIs that doctor checks, the git that it reads a checkout
// with, and the go that `ork api tests` runs (S851). An empty field means the
// tool's own name, found on PATH.
type Tools struct {
	Slicer, Adj, Git, Claude, Codex, Grok, Go string
}

// App is the command line with its dependencies.
type App struct {
	Getenv  func(string) string                           // nil uses os.Getenv
	Getwd   func() (string, error)                        // current directory offer; nil uses os.Getwd
	BuildID string                                        // CLI build identity; empty means dev
	Input   io.Reader                                     // confirmation input; nil uses os.Stdin
	Call    func(context.Context, string, any, any) error // nil uses the daemon socket
	Now     func() time.Time                              // the clock for working times in status (S235); nil uses time.Now

	// ServeToken makes the URL token of ork dashboard (S1101; the report
	// server of S859); nil uses newServeToken.
	ServeToken func() string

	WaitPoll time.Duration // how often ork wait reads the run when no notice comes (S257); zero means 30s
	Terminal func() bool   // whether an owner is at a terminal to approve each section of ork spec draft (S179); nil tests the standard input

	Socket string                          // the daemon's socket
	Pid    string                          // the daemon's pid file; used only for the stop hint
	Start  func(ctx context.Context) error // starts the daemon; nil means it cannot be started
	// PrepareRestart validates and captures the executable after rebuilding,
	// before stopping the old daemon. Nil keeps an injected Start unchanged.
	PrepareRestart func(context.Context) (func(context.Context) error, error)
	StartWait      time.Duration // how long to wait for the daemon after Start; zero means 5s
	PollEvery      time.Duration // how often to try the socket in that time; zero means 50ms
	Tools          Tools
}

// Run runs the command line with the default App: the daemon's default
// socket, and no way to start a daemon. cmd/ork builds its own App with a
// Start function (S13).
func Run(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	paths, err := daemon.DefaultPaths()
	if err != nil {
		fmt.Fprintf(stderr, "ork: %v\n", err)
		return ExitFailure
	}
	return (&App{Socket: paths.Socket, Pid: paths.Pid}).Run(ctx, args, stdout, stderr)
}

// output is one command's writers and output format.
type output struct {
	stdout, stderr io.Writer
	json           bool
	holdJSON       bool // --json --wake keeps the wait's object for one later value
	held           any
}

// printJSON writes v as indented JSON and returns the exit code. While
// holdJSON is set it keeps v and writes nothing.
func (o *output) printJSON(v any) int {
	if o.holdJSON {
		o.held = v
		return ExitOK
	}
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return o.fail(ExitFailure, ipc.CodeInternal, err.Error())
	}
	fmt.Fprintf(o.stdout, "%s\n", b)
	return ExitOK
}

// fail prints an error and returns code. With --json the error is an object
// on stdout, as slicer prints its own; otherwise it is a line on stderr.
func (o *output) fail(code int, errCode, msg string) int {
	if o.json {
		o.printJSON(map[string]any{"error": ipc.Error{Code: errCode, Message: msg}})
		return code
	}
	fmt.Fprintf(o.stderr, "ork: %s\n", msg)
	if code == ExitUsage {
		fmt.Fprintln(o.stderr, "Run `ork help` for usage.")
	}
	return code
}

// usage reports a usage error. A command whose flags asked for help (-h or
// --help, which parse reports as flag.ErrHelp) prints its own usage on stdout
// and exits 0 instead (S290).
func (o *output) usage(format string, a ...any) int {
	msg := fmt.Sprintf(format, a...)
	if words, ok := helpRequested(msg, a); ok {
		if text, found := commandUsage(words); found {
			fmt.Fprint(o.stdout, text)
			return ExitOK
		}
	}
	return o.fail(ExitUsage, codeUsage, msg)
}

// failErr reports an error from the daemon.
func (o *output) failErr(err error) int {
	e := ipc.ErrorOf(err)
	return o.fail(ExitFailure, e.Code, e.Message)
}

// parse parses a command's flags and returns its positional arguments. Flags
// and positional arguments may be mixed, so "projects add PATH --name N" works.
func parse(fs *flag.FlagSet, args []string) ([]string, error) {
	fs.SetOutput(io.Discard)
	var pos []string
	for {
		if err := fs.Parse(args); err != nil {
			return nil, err
		}
		args = fs.Args()
		if len(args) == 0 {
			return pos, nil
		}
		pos = append(pos, args[0])
		args = args[1:]
	}
}

// Run runs one command line (without the program name) and returns the exit code.
func (a *App) Run(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	o := &output{stdout: stdout, stderr: stderr, json: slices.Contains(args, "--json")}
	if len(args) == 0 {
		return o.usage("no command given")
	}
	cmd, rest := args[0], args[1:]
	if slices.Contains(groupCommands, cmd) && len(rest) > 0 && isHelpFlag(rest[0]) {
		return o.printHelp(cmd)
	}
	switch cmd {
	case "-h", "--help":
		fmt.Fprint(stdout, usageText)
		return ExitOK
	case "help":
		// ork help SUB prints what ork SUB --help prints (S290). --json is
		// nor is a help flag, so ork help -h and ork help retry --help work.
		words := slices.DeleteFunc(slices.Clone(rest), func(w string) bool { return w == "--json" || isHelpFlag(w) })
		if len(words) == 0 {
			fmt.Fprint(stdout, usageText)
			return ExitOK
		}
		return o.printHelp(words...)
	case "adj":
		return a.adj(ctx, o, rest)
	case "ai":
		return a.ai(ctx, o, rest)
	case "api":
		return a.api(ctx, o, rest)
	case "tracking":
		return a.tracking(ctx, o, rest)
	case "refile":
		return a.refileCommand(ctx, o, rest)
	case "new":
		return a.newSlice(ctx, o, rest)
	case "note":
		return a.note(ctx, o, rest)
	case "feedback":
		return a.feedbackCommand(ctx, o, rest)
	case "run":
		return a.runSlice(ctx, o, rest)
	case "wave":
		return a.wave(ctx, o, rest)
	case "spec":
		return a.spec(ctx, o, rest)
	case "check", "fix":
		return a.cardCommand(ctx, o, cmd, rest)
	case "approve", "stop", "answer", "retry", "dismiss", "file":
		return a.ownerCommand(ctx, o, cmd, rest)
	case "finding":
		return a.findingCommand(ctx, o, rest)
	case "status":
		return a.status(ctx, o, rest)
	case "stats":
		return a.stats(ctx, o, rest)
	case "prune":
		return a.prune(ctx, o, rest)
	case "handoff":
		return a.handoff(ctx, o, rest)
	case "auto":
		return a.auto(ctx, o, rest)
	case "dashboard":
		return a.dashboard(ctx, o, rest)
	case "show":
		return a.show(ctx, o, rest)
	case "wait":
		return a.wait(ctx, o, rest)
	case "projects":
		return a.projects(ctx, o, rest)
	case "settings":
		return a.settings(ctx, o, rest)
	case "vendor":
		return a.vendor(ctx, o, rest)
	case "roles":
		return a.roles(ctx, o, rest)
	case "doctor":
		return a.doctor(ctx, o, rest)
	case "daemon":
		return a.daemonCommand(ctx, o, rest)
	}
	return o.usage("unknown command %q", cmd)
}

func (a *App) prune(ctx context.Context, o *output, args []string) int {
	fs := flag.NewFlagSet("prune", flag.ContinueOnError)
	age := fs.String("older-than", "", "age of final runs")
	dry := fs.Bool("dry-run", false, "list without removing")
	fs.BoolVar(&o.json, "json", o.json, "print JSON")
	pos, err := parse(fs, args)
	if err != nil {
		return o.usage("prune: %v", err)
	}
	if len(pos) != 0 {
		return o.usage("prune takes no positional arguments")
	}
	var duration time.Duration
	if strings.HasSuffix(*age, "d") {
		n, parseErr := strconv.ParseInt(strings.TrimSuffix(*age, "d"), 10, 64)
		if parseErr != nil || n <= 0 || n > int64((time.Duration(1<<63-1))/(24*time.Hour)) {
			return o.usage("prune: --older-than must be a positive duration")
		}
		duration = time.Duration(n) * 24 * time.Hour
	} else {
		duration, err = time.ParseDuration(*age)
		if err != nil || duration <= 0 {
			return o.usage("prune: --older-than must be a positive duration")
		}
	}
	var result []runrec.PrunedTmp
	if code := a.call(ctx, o, "run.prune", daemon.PruneParams{Before: time.Now().Add(-duration), DryRun: *dry}, &result); code != ExitOK {
		return code
	}
	if o.json {
		return o.printJSON(result)
	}
	var total int64
	for _, row := range result {
		fmt.Fprintf(o.stdout, "%s %d\n", row.ID, row.Bytes)
		total += row.Bytes
	}
	fmt.Fprintf(o.stdout, "total %d\n", total)
	return ExitOK
}

// dialCause cuts a failed dial to its cause (S742, *proposed*): Go's
// "dial unix SOCKET: connect: connection refused" becomes
// "connect: connection refused", so a message that names the socket does not
// name it twice. The cause keeps its chain, so errors.Is still matches. Any
// other error comes back unchanged.
func dialCause(err error) error {
	var op *net.OpError
	if errors.As(err, &op) && op.Op == "dial" && op.Err != nil {
		return op.Err
	}
	return err
}

// connect dials the daemon. When nothing answers it calls Start once and
// tries the socket again for StartWait.
func (a *App) connect(ctx context.Context) (*daemon.Client, error) {
	c, err := daemon.Dial(ctx, a.Socket)
	if err == nil {
		return c, nil
	}
	if a.Start == nil {
		return nil, fmt.Errorf("no daemon answers at %s and none can be started: %w", a.Socket, dialCause(err))
	}
	if err := a.Start(ctx); err != nil {
		return nil, fmt.Errorf("start the daemon: %w", err)
	}
	wait, poll := a.StartWait, a.PollEvery
	if wait <= 0 {
		wait = defaultStartWait
	}
	if poll <= 0 {
		poll = defaultPollEvery
	}
	deadline := time.Now().Add(wait)
	for {
		c, err = daemon.Dial(ctx, a.Socket)
		if err == nil {
			return c, nil
		}
		if time.Now().After(deadline) || ctx.Err() != nil {
			return nil, fmt.Errorf("the daemon did not answer at %s within %v of starting: %w", a.Socket, wait, dialCause(err))
		}
		select {
		case <-ctx.Done():
		case <-time.After(poll):
		}
	}
}

// Connect returns a connection to the daemon, starting one when nothing
// answers, as a command does. cmd/ork uses it for the TUI.
func (a *App) Connect(ctx context.Context) (*daemon.Client, error) {
	return a.connect(ctx)
}

// unavailable is an error that the daemon could not be reached: connect failed,
// or callDaemon gave up waiting for a restart. A command prints it as
// daemon_unavailable, not as an error the daemon sent.
type unavailable struct{ err error }

func (e *unavailable) Error() string { return e.err.Error() }
func (e *unavailable) Unwrap() error { return e.err }

// retryWait is how long a call waits for a daemon that dropped it: StartWait,
// the time connect waits for a started daemon (S734, *proposed*).
func (a *App) retryWait() time.Duration {
	if a.StartWait <= 0 {
		return defaultStartWait
	}
	return a.StartWait
}

// dropped reports whether err is a connection that failed, as opposed to the
// daemon answering with an error, and ctx is still running (S734, *proposed*).
// A failed connect is not a dropped connection: connect has waited already.
func (a *App) dropped(ctx context.Context, err error) bool {
	var gone *unavailable
	return ctx.Err() == nil && transport(err) && !errors.As(err, &gone)
}

// maxSends is how often callDaemon runs f: the call and one resend (adj 753,
// cli.daemon-restart-retry).
const maxSends = 2

// callDaemon connects, checks the daemon's build and runs f on the connection.
// A connection that drops (EOF, a reset) is a daemon that is restarting, for
// example after its own rebuild: callDaemon says so once on stderr and runs
// the attempt again for retryWait, every PollEvery. It polls the socket and
// the build check as long as that takes, but runs f at most maxSends times: a
// call that was dropped twice is not sent a third time. A dial that is refused
// on the first try is not a drop: connect starts a daemon and waits for it. It returns
// at once on success, on an error the daemon sent and when ctx ends. A connect
// failure and the end of the wait are *unavailable (S734, *proposed*).
func (a *App) callDaemon(ctx context.Context, o *output, f func(*daemon.Client) error) error {
	poll := a.PollEvery
	if poll <= 0 {
		poll = defaultPollEvery
	}
	var deadline time.Time
	sends := 0
	send := func(c *daemon.Client) error {
		sends++
		return f(c)
	}
	for {
		err := a.attempt(ctx, o, send)
		if err == nil || !a.dropped(ctx, err) {
			return err
		}
		if deadline.IsZero() {
			fmt.Fprintln(o.stderr, "ork: waiting for the daemon to restart")
			deadline = time.Now().Add(a.retryWait())
		}
		if sends >= maxSends {
			// Adj 753: a call is sent again once. A second drop is the answer.
			return &unavailable{fmt.Errorf("the daemon dropped the call again at %s after it was sent a second time: %w", a.Socket, err)}
		}
		if time.Now().After(deadline) {
			return &unavailable{fmt.Errorf("the daemon did not answer at %s within %v: %w", a.Socket, a.retryWait(), err)}
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(poll):
		}
	}
}

// attempt is one connection of callDaemon, closed when it ends.
func (a *App) attempt(ctx context.Context, o *output, f func(*daemon.Client) error) error {
	c, err := a.connect(ctx)
	if err != nil {
		return &unavailable{err}
	}
	defer c.Close()
	if _, err := a.CheckDaemonBuild(ctx, c, o.stderr); err != nil {
		return err
	}
	return f(c)
}

// withDaemon connects and runs f, waiting through a daemon restart as
// callDaemon does. A connection failure is reported as such. Only the connect
// and the build check are retried: f reports its own errors, so a call in f
// that gets EOF is not run again.
func (a *App) withDaemon(ctx context.Context, o *output, f func(*daemon.Client) int) int {
	code := ExitOK
	err := a.callDaemon(ctx, o, func(c *daemon.Client) error {
		code = f(c)
		return nil
	})
	var gone *unavailable
	switch {
	case err == nil:
		return code
	case errors.As(err, &gone):
		return o.fail(ExitFailure, codeDaemon, err.Error())
	}
	return o.failErr(err)
}
