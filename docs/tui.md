# TUI

The screens of ork's terminal UI, the TUI. Owner decisions are cited by adj key. Layouts
and keys are *proposed* drafts to change after a prototype. v1.0 includes
filing a slice (S170), adding notes (S171), and answering or asking adj records
(S172, S185), as decided in `scope.v1-ork-edits` (#173). Roadmap reordering and
parking (S67, including S68) are in v1.1. The role matrix editor (S173, S226)
is in v1.1; spec drafting (S179) is in v1.2. `scope.spec-drafting` (owner
decision 2026-11-16) lifts the wait of `scope.v1` for slice spec text: ork
may replace a section of a slice's spec with `slicer edit`, only after the
owner approves that section.

## Principles

- **Needs-you first.** Every screen answers one question first: what needs
  the owner now.
- **One keystroke** for every common action on any screen.
  Mouse clicks do the same as keys, but only while the owner turns mouse
  capture on with `M`: it is off at every launch and not saved (S66, `ui.mouse`,
  adj 129). See Mouse below.
- **Color is never the only signal.** Every colored state also has a word
  or symbol, and there is a monochrome theme.
- **Show the command.** Every write shows the exact command it will run.
  Launch or stop asks for confirmation. Retry also confirms. Approve on an
  Overview row also asks (S119, owner decision 2026-10-26: it lands the slice
  and cleans up), while the approval card's own `a` runs on one key
  (`ui.confirm`).
- **Nothing blocks.** A slow call shows as pending on its row.
- **Errors verbatim.** A failed CLI call shows its `error.code` and
  message. ork does not guess.
- **Bell.** A terminal bell when an open or held count rises or a run ends
  (`ui.notify`, S100). A project with `bell: false` rings nothing; its
  counts and sidebar badge still update. Its sidebar row ends with a dim
  `m` (`ui.muted-bell-cue`, adj 702, S234). A project muted with `--mute` ends
  its row with an `x` instead (`ui.muted-project-sidebar-cue`, adj 1164,
  S1860). The TUI reads the setting at start.

## Welcome

With no registered projects, ork opens the Welcome view
(`registry.no-seed`, adj 157). The body says "No projects yet." and the hint
line shows `+ add project; q quit`. `+` opens a project path field. Enter with
an empty field offers the current
directory only when it holds a `.slicer` directory or `.adjudicate.json`
file. Otherwise the status names the directory: "DIR holds neither .slicer
nor .adjudicate.json; type a path" (unless the directory holds projects below
it, which opens the checklist under "Add several projects"). The path guidance
asks for an absolute path.
Esc cancels path entry and returns to "No projects yet." with
`+ add project; q quit` on the hint line. Typed paths are trimmed. A leading
`~` or `~/` expands to the home directory before confirmation and submission.
Other paths are sent as typed.

The proposed confirmation next to the field shows
`ork projects add 'PATH'? [y/N] (Enter is No)`, with PATH shell quoted (`ui.confirm`, adj 98). Its hint is
`y add project; n cancel`, or just `n cancel` without a daemon.
Enter, n, N and Esc cancel. y or Y adds once through the daemon. While the
add is pending, another y does nothing. The path field shows no cursor
during confirmation or the pending add. Errors show verbatim next to the
field, with the wire error code when present. Cancel and pending messages
also appear next to the field. The field keeps its text.
Without a daemon, the status says "No daemon connection; action unavailable".
On success the Overview appears with "Needs you" selected and status
`Added NAME PATH`. The new project is fetched at once and polled.

### Add several projects (S302, *proposed*)

The path guidance reads "Type an absolute path to a project, or to a folder to
pick projects from it. Leave it empty and press Enter to use the current
directory." (two lines at 100 columns).

Enter on a typed path, or on an empty field when the current directory holds
no `.slicer` or `.adjudicate.json`, scans the folder (`internal/projscan`).
When the folder holds projects below it, Enter opens a checklist instead of the
confirmation. A folder that is itself a project (a `.slicer` directory, an
`.adjudicate.json` file or a `.git`), a folder that holds none, and a path that
cannot be scanned keep the single-add confirmation above. The scan runs inside
the key press (an async scan is a later item), so it is bounded.

The scan lists a folder that holds `.slicer`, `.adjudicate.json` or `.git`.
It looks at the folder's children and their children (two levels), stops at the
first project on each branch, skips hidden folders (so `.worktrees`) and
`node_modules`, and does not follow symbolic links. It quits after it has looked
at 500 folders or found 200 projects, and stops for good there: a limit hit
inside a nested folder ends the whole walk. The checklist then adds a dim line
`Stopped after N folders and M projects; scan a narrower folder to see more.`
under the `Found` line (N and M are what it had looked at and found).

The checklist body is the heading `Add projects`, `Found N projects under
DIR:`, then one row each, then `X of Y ticked` (Y counts the rows that can be
ticked):

```
> [x] alpha    slicer+adj  alpha
  [x] beta     adj         tools/beta
  [ ] gamma    git         gamma
  [-] delta    slicer      delta
      already registered as delta
```

A row shows the box, the folder name, the tag and the path below the scanned
folder. The cursor row is a full-width reverse bar, as on Waves, and also
starts with `>`. Names, paths and errors show as one plain line each
(`runrec.PlainText`): an escape sequence or a line break in a folder name cannot
move the screen. The tag names the tracked markers (`slicer`, `adj` or
`slicer+adj`), or `git` for a plain git repo. Tracked rows start ticked and
plain git rows start unticked. A blocked row shows `[-]`, is drawn dim with its
reason on the next line, and cannot be ticked. A row is blocked when its path is
already registered (`already registered as NAME`; the two paths match after
symbolic links are resolved), when another registered project holds the folder
name (`name "NAME" is registered for PATH`), or when another row that can be
added holds the same folder name (`name "NAME" is also found at PATH; add it with
ork projects add PATH --name N`, PATH being the row that holds it). Of such
rows a tracked one (slicer or adj) holds the name before a plain git repo, and
rows of one kind go by path, so a plain repo never blocks a tracked project. When the
list is longer than the body, the rows scroll with the cursor and the count line
adds `(rows A-B of N)`.

Keys (settled by the owner, 2026-11-07): `j`/`k` or the arrow keys move the
cursor, `space` ticks or unticks the row, `a` ticks every row that is not
blocked, `n` unticks every row, `y` adds the ticked rows, and `Esc` returns to
the path field. Enter does nothing in the checklist (it closes the results
screen). The hint is `j/k row; space tick; a all; n none; y add ticked; esc
back` (`j/k row` drops first when the line is narrow, then `a all` and `n
none`). `y add ticked` is left out when nothing is ticked or there is no daemon.
y with nothing ticked says `Nothing ticked`; without a daemon it says `No daemon
connection; action unavailable`. Other keys, and a paste, do nothing in the
checklist.

y calls the daemon's `projects.add` once per ticked row, in list order, with the
folder name as the project name (the daemon's default for a path). While it runs
the hint is `ctrl+c quit` and the rows show `Adding projects...`. One refused
row does not stop the rest. The results then replace the list: `Added N of M
projects` (`Added N projects` when all went in), then `added   NAME  PATH` or
`failed  NAME: ERROR` for each row, a long line wrapping under the name column,
with the hint `enter close`. Enter or Esc closes them. Each added project is
fetched at once and polled, and the status reads as the summary.

The proposed TUI checks the daemon project list on each schedule tick, with
one list request in flight at a time. Projects added elsewhere are fetched
and polled too. The first registered project closes Welcome and its path
prompt, and shows status `Found NAME PATH`. Leaving Welcome also closes
help. A failed list request keeps the current projects and retries on the
next tick. With no projects, the status line shows `0 projects` without the
refresh field; pending can still show.

The proposed Welcome keys keep `?` for help and `q` or ctrl+c to quit
outside text entry; ctrl+c also quits during text entry. View, project,
filter, sidebar and run keys do nothing on Welcome.

The proposed `+` key opens the same path field from every view, including
help and detail panes. Esc returns to the previous view and project. Adding
with projects registered keeps that view and selection. Existing text fields
keep `+` and `-` as text. The hint and help list `+ add project`.

The proposed `-` key removes the active registered project from every view.
Select a project in the sidebar first; aggregate entries and removed groups
cannot be removed. It asks `ork projects rm 'NAME'? [y/N] (Enter is No)`.
A dim second line says: "Files on disk are untouched; past runs stay in a
read-only removed group."
Enter, n, N and Esc cancel. y or Y calls the daemon once; further keys do
nothing while removal is pending. Without a daemon the action is unavailable.
The daemon refuses projects with unfinished runs, including running and paused
runs, and its error code and message appear verbatim. A refusal keeps the
project registered. Success selects the first remaining registered project;
removing the last project returns to Welcome. Historical runs remain in a
read-only removed group. The hint lists `- remove project` for an active
registered project, and help lists `- remove active project`. On narrow
screens, the remove hint drops before the add hint.

## Layout

```
ork dev              | Overview | Questions 2 | Waves | Roadmap | Decisions
  Running         0  | --------------------------------------
> Needs you       3  | Needs you 3
  slicer          2* |   Decisions 2
  adjudicate      1  |   ? slicer      #11  ui.layout  Group rows?
  DataBall           |   ? adjudicate  #3   out.shape  JSON shape?
  agents             |   Held 1
                     |   # slicer      S12  Roadmap screen
                     | Running 0
                     |   nothing running
                     | --------------------------------------
                     |   #11 open | 2 options | recommends grouped
                     |   Group rows?
                     | --------------------------------------
                     |  enter go to project; tab views; q quit; ? help
                     | 4 projects | refreshed 16:42:00
```

The sketch uses ASCII rules. The view bar, sidebar edge and horizontal rules
use box-drawing lines when `cfg.ASCII` is false, including the rule above the
detail. The CLI already resolves that setting with `brand.ASCIILocale`.

**Hint line (*proposed*, S149).** One line sits above the status line and
shows the keys that work now, for the row under the cursor, the open pane and
the view. The status line keeps its place and its fields (refreshed, pending).
The line costs the body one row at every size: the body is `height - 5` rows
with no detail, where it was `height - 4`. The row's own keys come first, then
`tab views; q quit; ? help`; in a pane the pane's keys come first, then its
scroll keys, then `esc close pane` (or `esc back to card`) at the right end.
The way out, `esc` in a pane and `? help` elsewhere, never drops, and on the
main views and their decision and Roadmap item panes `q quit` never drops
either (S152). When the line
is too narrow, whole hints drop, lowest priority first: `M mouse` (S66; it
shows on the main views when the line has room), then `S settings` (S251,
*proposed*; owner 2026-11-24, `ui.settings-pane-hint`: it outlasts `M mouse`,
so it shows at 120 columns on most views, and it goes before `-` remove
project), `f file slice`,
`v renders`, `F fix round`, the check digits, `t retry`, `x stop`, then
`ctrl+d/u half page`, `p report`, `tab views`, `pgup/pgdown`, `a approve`
(with `A approve wave`, S222, *proposed*, which shows only when two runs of a
wave wait) and `c clean up`,
and last the row's main key. On a stale ledger pane `x end run` ranks with
the row's main key, above all scroll keys (S175). When open human checks refuse approval, the check
digits and `F fix round` rank above stop and all scroll keys; the way out stays
pinned. On an approval card pane (S306, *proposed*; owner decision 2026-11-07)
the keys outlast each other in this order: `a approve`; with open checks the
check digits, `F fix round`, `o answer` and `f file slice`; `x stop`;
`A approve wave` (S222, *proposed*; owner decision, adj 390: it drops just
before `x stop` and outlasts `p report`); `p report`; the scroll keys (these
drop first). With every check marked the digits and
`F fix round` are not needed: they drop before all of those, the scroll keys
included. So `x stop` outlasts `p report` and the scroll keys. On a card with a report and no owner findings, at 80x24
and with open checks the line reads `x stop; 1-3 tick/later; F fix round; esc close pane`
(the report drops before stop there); with every check marked
`p report; a approve; x stop` all fit, and the refill below brings `1-3 tick/later` back. Other run panes keep the order above.
After dropping, the line retries each omitted hint in priority order
(lowest drop value first), at its original position, and keeps it if it fits.
A shorter hint can return even when a higher-priority hint is too wide.
A hint is never cut in the middle. Width and drop decisions use visible
columns. Keys use the default colour; descriptions use dim (SGR 2 only), in both
colour and mono. The hint line is the one source of key lists: pane and Waves
body footers do not repeat them. Input fields, confirm prompts and errors stay.
At 80x24 the Overview row may scroll out of sight.

The list is built from the key bindings and from the checks that refuse a key,
not written by hand: a key shows only when pressing it would act. So `a
approve` shows on an awaiting-approval run whose human checks are all marked and
not before, `x stop` not on a stopped run, `t retry` only on a paused run that
does not wait for an answer and whose resume is not already waiting for a slot
(S274), `c clean up` only on a merged Ready row, and the
run keys not at all while there is no daemon connection. `x end run` shows
only on the pane of a stale ledger run, with a daemon connection and no end of
that run in progress (S175). `f file slice` shows
only with a later finding to file, a daemon that can file, and no filing in
flight. `o answer` shows in a run pane with an unanswered structured owner
finding and a daemon connection. Both finding keys stay ahead of scroll hints
when space is short. In a finding question, Esc reads `esc back to run`;
free text first returns to the options. The option digits and `enter submit`
of a question pane show only while
the answer would go out (a daemon, and no call in flight for the run). The check
digits and `F fix round` show only for a daemon that can mark checks and send
fixes; `space tick` not while a plan is pending for another item, and `l`
on the Roadmap and Waves only when it would act. Examples: a decision row shows
`enter go to project`; a run row shows `enter open`; an open run pane shows its
own keys, then `pgup/pgdown line; ctrl+d/u half page`;
Waves item and decision panes use `pgup/pgdown page; j/k line; ctrl+d/u half
page` for their page, line and half page movements. An answerable open record's
pane starts with `1-N pick; t free text` while no answer is in flight. Its
free-text field shows `enter review` only for non-empty trimmed text, followed
by `esc cancel`. Enter opens the confirmation; `y` confirms.
The Roadmap item pane and the role matrix pane show
`pgup/pgdown page; j/k line; ctrl+d/u half page` (S152; S190, *proposed*), and
the item pane also shows `D draft` when the daemon can draft (S179, see the
Roadmap section); on a narrow line the page and line hints go before `esc
close`. The Waves item
hint ends with `esc close pane`.
A pane of a relay started elsewhere shows `started elsewhere, read-only; esc close pane`;
a stale one shows `x end run; started elsewhere; esc close pane`, with no
`read-only` beside the key (S175).
The note has no key and is drawn in the Dim style of the theme (S152). Waves also lists
`e edit lineup` only when the selected ticked item has a plan and editing acts.
The Waves hint reads `l launch` (not `l launch wave`) so that `e edit lineup`
fits beside `q quit; ? help` at 100x30 (S152, owner decision 2026-10-29).
*Proposed (S216; owner, adj 270, `ui.waves-hint-priority`):* after `e edit
lineup` the Waves hint adds `w save` (with a ticked item that has a plan) and `L
saved` (once the plan has loaded), each only when it would act. So that `e edit
lineup`, `w save` and `L saved` all fit at 100x30, the tick hint reads `space
tick` (it was `space tick item`), and where the line is still too long `enter
item` is the first row hint to go (`enter open run` keeps its place). With items
ticked the line reads `space tick; l launch; e edit lineup; w save; L saved; q
quit; ? help` at 100x30, and at 80x24 `space tick; l launch; e edit lineup; w
save; q quit; ? help` (`L saved` goes next; the help lists both keys). At 120x40
`enter item` and `tab views` fit as well. The global hints still go before the
row keys. With nothing ticked, `L saved` fits beside `tab views` at 80x24 (`enter
item; space tick; L saved; tab views; q quit; ? help`) and at 100x30, where it
takes the place of `+ add project`.
Welcome shows `+ add project; q quit`; its path field shows
`enter review path; esc cancel`. The lineup hint offers `left/right cycle`
only when the focused role has more than one entry. Launch lists
`enter select slice` when a ready slice exists; `esc cancel` stays visible.
Neither Waves nor Launch asks well specified or split, so neither has an
input hint (*proposed*, adj 189). The lineup editor and spec
question sitting also show their current keys in this line. A confirmation
names what `y` does and, at the Roadmap launch, `e`, since the prompt above
it carries the rest: `y run; n cancel; e edit lineup; s split; up/down scroll`, `y start; n cancel`, `y approve; n
cancel`. At the Roadmap launch confirmation, `e` opens the lineup editor and
`s` turns split (a lead and parts, S61, *proposed*) on or off and plans again.
The help screen shows `? or esc close help; q quit`, led by
`up/down pgup/pgdown scroll` when the help does not fit (a shorter scroll hint
and no `q quit` on a narrow line, S535).

**Mouse (S66).** `M` turns mouse capture on and off. It is off at every launch and ork does not
save it, so the terminal's own text selection works from the start: the Ready
row's `slicer land` command (see Overview) is copied by selecting it with the
mouse. Capture stops that selection, so press `M` again before you copy. While
capture is on, the status line shows `mouse on` right after the project count,
and the Bubble Tea view asks for cell-motion mouse reporting. `M mouse` is on
the hint line of the main views when the line has room, and always on the help's
`+ add project` line; the hint is the first to drop on a narrow line. `M` is a key like `+`: it works
wherever no text field or confirm bar owns the keys, and typed into a field it
stays text.

With capture on, a left click does what the matching key does:

- A view tab is `tab` to that view. A click on the active tab does nothing.
- A sidebar entry is its number key (`0` Needs you, `1`-`9` a project), or `]`
  for the Running entry and a project below the ninth.
- A row of the Overview, the Running entry or the Roadmap list moves the row
  cursor to that row, as `j` and `k` do. A click on any line of a row counts
  (its second line, its command lines). The hit cells are those the last screen
  drew, so a scrolled list, the `lines above` marker and a selected row's extra
  lines are allowed for.

A click on anything else does nothing: a heading, a rule, the hint and status
lines, the detail area, a view whose rows do not move (Questions, Waves,
Decisions) and the cells past the screen. The wheel and the other buttons do
nothing, except that the wheel scrolls the help one line a notch (S535). A click also does nothing while a confirm bar, the help, a run pane, a
text field, a launch, a project removal or a spec sitting is open: the keys of
that state are in charge (`ui.confirm`, adj 98), and a key of the pane would
not switch view or project either. With a run pane open (S106 draws it under
its row) no row is hit, so a click never lands on a row the pane moved. The
Roadmap item pane lists no rows, and its view tabs and sidebar entries act as
their keys do.

The header shows the version next to ork (ui.version-mark, adj #130).
Development builds show the first seven revision characters, with `+` for a
modified build, or `dev` without a revision. A narrow header clips the version
first. The header does not carry a `?help` cue: the hint line names `? help`
(S152). With the sidebar hidden, the version appears at the
right of the status line when it fits after the existing text.

A stale or unknown daemon build puts
`restart daemon` first in the status line before the project and refresh
fields, unless the behind notice is shown (see Self-hosting). *Proposed (S394,
adj 429):* the notice is short, so two `V out until T` vendor fields still fit
on an 80-column status line (80x24 with the sidebar hidden, or 100 columns and
wider with it). The behind notice keeps its own text and its short form; it
replaces the stale-build marker. At narrow widths, trailing fields are dropped
first so the behind notice keeps priority.
*Proposed (S103):* each non-empty snapshot `daemon_build` refreshes the build
used for this marker. After `ork daemon restart` the marker clears on the next
snapshot when the builds match, without reopening the TUI. An empty field
keeps the last known build; before the first refresh, daemon.info is the fallback.

A vendor that the daemon remembers as out (S169, *proposed*) adds one warning
field, `codex out until 17:02` (`codex out until back` for a mark the owner
set with no end; `codex out until 4 Nov 07:12` when the end is not the day the
mark began, and the year when that differs, S299), for each such vendor, in
vendor order. The fields come after the daemon notice and before the project
count, so a narrow line drops the other fields first. The TUI only shows them;
the owner sets and clears the memory with `ork vendor` (see docs/design.md,
Vendors). A change made outside the TUI shows at the next snapshot.

*Proposed (S322, adj 690):* when the line is too narrow for every vendor
field, the fields that do not fit are replaced by one warning field `+N out`,
where N is the number of vendors not shown. The cue stays within the line
width, and a line that shows every vendor field has no cue.

The six-row text mark appears above `?` help only when the pane can fit the
mark, a blank line and every help line, and is at least twelve columns wide
(ui.version-mark, adj #131). At 100x30 it is omitted so quit stays visible.
*Proposed (S103):* `ork --version` prints the mark only when stdout is a
character device. On a pipe or file its first line is plain `ork VERSION`.
Text `ork doctor` also prints the mark. Non-UTF-8 locales
use ASCII; `NO_COLOR` and redirected output use no colour. Doctor JSON stays
unchanged.

The project sidebar comes from the registry (`registry.initial`,
`ui.project-nav`). The TUI opens on the Running entry (S333, adj 282
`ui.start-screen`, always; it replaces adj 149's start on Needs you and nothing
else of it: the sidebar order and the Needs you layout stay). "Needs you" shows
the existing all-projects Overview. A project selection limits its rows to that
project.
The view bar stays at the top of the main pane. Overview, Questions, Waves,
Roadmap and Decisions are selectable, except on the Running entry, which shows
only the first two (below).

**Running (*proposed*, S110, adj 169 `ui.sidebar-running`).** The first sidebar
entry, above "Needs you", opens a live summary of every project that has a live
run. It is always shown, so no row moves when a run starts: it carries the
count of live runs, and with none it is dim and its view says `nothing running`.
It is reached with the sidebar keys `]`/`[` like any other entry, not
with a digit key (`1`-`9` stay the projects, `Jump` is unchanged). It is the
entry the TUI opens on (S333). While the entry is selected the first tab of the view bar
reads `Overview (Running)` and the bar shows one more tab, Questions (*proposed*,
S262; below); the view is the Overview's Running section full
screen, then Recent, with no Needs you or Ready section. Each live run is one
row in project order: the project, then the item, the stage bar (with its round
word, as everywhere), last heard beside the bar (with the `!`
and `!!` cues of the run pane; S106 moved it ahead of the pipeline), the
pipeline with the running role in brackets and the ten-bucket activity
sparkline. A run that waits on the owner is marked by one
glyph in the mark slot before its project name, as a kind symbol is on
Needs you: `?` for a paused run that asks the owner, `x` for a stopped one. The
glyph is amber and bold (bold alone under `NO_COLOR`) and a space follows it,
so it never sits against the name. The space comes out of the row indent, so no
row moves or widens. A run with an error shows a red `!` in the same slot. A stopped run
names the role it stopped on, in brackets where a running role would stand
(its last role has ended). The heading
counts the runs and adds `? owner questions N` and `x stopped N`, both amber
and bold like the glyphs, and the detail line of the selected row keeps the
words. With no run row at all the view says `nothing running`; the stale line
(below) is a row, so it is listed without that line. Only live runs are counted,
in the heading and the sidebar badge: a relay started elsewhere that has gone
stale is not counted, while an engine run follows its engine state whatever its
linked ledger reads.

**Stale ledgers (S333, adj 284 `ui.running-declutter`, owner 2026-11-11
`ui.stale-ledger-access`).** A relay ledger started elsewhere that has gone
stale (slicer: no event for 30 minutes) is not a row of the list. The list ends
with one dim line, `stale: N` (ASCII), while N is more than 0. The line is a
cursor row: `enter` or `space` on it shows the N stale rows below it, and again
hides them. Each stale row opens its pane as before, so `x end run` (S175) stays
reachable; the hint on the line reads `enter show stale` or `enter hide stale`,
and the help names `space` for it (`space expand or collapse a run, or show the
stale rows (Running)`).
The count of the heading and the badge is unchanged. The Overview of a project
still lists its stale relays as it did.

The Overview's `Running N` counts the
live, non-stale runs its own Running section lists; a run that waits on the
owner is under Needs you there, so that number leaves it out. A run that waits
on the owner
stays on this view until it is answered or dismissed; a paused run with no
question, a run awaiting approval and a removed run stay on Needs you only.
The columns line up: the item, the bar and the pipeline are padded to the widest
row. The cells shown are chosen once for the whole view, from the widest row,
so every row shows the same cells (the selected row alone may be clipped). As
the pane narrows the cells go in this order: activity first, then the pipeline
(down to the bracketed running role), then last heard. A row never shows the
activity without its pipeline, so at 100x30 the activity is dropped. The item
and the stage bar stay, and so does the running role, except that a last heard
cell with a `!` or `!!` cue outlasts it: when the cue fits beside the item and
the bar but not beside the role too, the role goes (S146). The view is complete
at 80x24. The row cursor,
`enter` (which opens that run's pane, as on the Overview), the action keys and
the pane work as on the Overview; the pane follows the newest running run
(S109). The detail line under the rows holds only what the selected run's row
lacks (S333, adj 283 `ui.running-expand`): its state, what it waits on or failed
with, its step count and age, and its tokens. It wraps between cells and never
inside one. The run ID, the item, the stage bar, last heard, the pipeline and the
activity are in the row or the pane, so the line does not say them again. A row
that is not a live run (Recent, an error, the stale line) keeps its whole text on
the line. A run
that ends leaves Running and shows under Recent on the next snapshot, with no
keypress.

**Several runs open (S164, S333).** `space` opens the run under the cursor in
place. What it adds is only what its row lacks (adj 283 `ui.running-expand`):
one dim line per role that is working now, under the row, with the role, its
vendor, model and effort, its elapsed time, its tokens and its cost
(`reviewer  claude opus high  3m  tokens 12.4k  $-`), and under it the role's last
output line (`> checking the golden views`) when it has said something. No line
repeats the run ID, the item, the stage bar, last heard, the pipeline or the
activity. A run with no role working (a question, a pause, a stop) adds one line
of the facts its row lacks, the ones the detail line holds: its state, what it
waits on or stopped with, its step count and age (`paused  20m  Which store?`),
so its question or stop reason shows without selecting the row (owner
2026-11-11, `ui.running-expand-idle`). A relay started elsewhere has no usage
and no output: a step with no vendor, model or start time has no role line,
since the row names the role, and that run gets the facts line instead. The lines are drawn
faint (dim, and SGR 2 under `NO_COLOR`, as last heard is), and the run stays
open when the cursor moves away. `space` on an open run closes it. `E` opens
every run, or closes every run when all are open; it needs no run under the
cursor and works from any row of the Running entry, a Recent or an error row
included. Only `space` ignores a row that is not a live run. Neither key works
under the help overlay or outside the Running entry. The detail line is empty
while the selected run shows role lines under its row. The open runs are kept by project and run ID, in the model only: they survive a
refresh (on any entry) and a switch of view or entry, and a run that leaves the
list is forgotten, so it is closed if it comes back. While a run pane is open
the rows are drawn closed; they open again when the pane closes. The pane
scrolls and keeps the cursor row whole at every size, 80x24 included: the
row and all its detail lines are on the screen. `pgdown` and `pgup` count rows,
not lines, as before. The hint line offers `space expand` (`space collapse`
on an open run) on a live run's row, and `E expand all` (`E collapse all` when
all are open) on every row while any run can be opened; the help names both.
Owner decision 2026-10-28: the two hints may push `+ add project` (at 100
columns) and `tab views` (at 80 columns) off the Running entry's hint line;
they keep their place elsewhere and in the help.

*Proposed (S262, owner 2026-11-03; it reverses `ui.view-list` for this entry
and S140's combined tabs).* While the Running entry is selected the view bar
shows only `Overview (Running)` and Questions. Questions lists every project, as
on Needs you; a paused run that asks the owner is answered there. Waves,
Roadmap and Decisions are not on the bar, and no key reaches them: select Needs
you or a project. `tab` and `shift+tab` cycle the two tabs. Moving to Running
from Waves, Roadmap or Decisions opens the Overview, and asks the daemon for
no suggestion. From Questions the view stays Questions. With only two tabs the
Questions count fits beside `Overview (Running)` at 80 columns. S140's combined
Waves, Roadmap and Decisions are gone. With "Needs you" selected the Roadmap and
Waves still ask to select a project.

"Needs you" shows the aggregate Needs you row count, including error and
pending rows, matching the main heading (`ui.overview-layout`, adj 149).
Per-project counts keep their existing meaning and hide zero counts. A project
muted with `--mute` (S1204, adj 1162) adds no row to that list or its count,
shows no needs-you number and is not ranked first; selecting it still lists its
rows, and the Running entry keeps its waiting runs. The TUI reads the mute at
start, so restart ork to apply it.
Badge numbers align in a digit column; the next column reserves `*` for a
running project or `~` for a refresh. During refresh, `~` takes precedence.
Each project row shows its nonzero needs-you count (open adj records, slicer
items flagged `needs-owner`, and engine runs awaiting approval, paused, or
stopped and neither superseded nor dismissed). A stopped run stops counting
once a newer engine run exists for the same slice or the owner dismisses it
with `ork dismiss RUN` (`ui.dismiss-run`, adj #117). `*` marks a running
slice; engine runs in Needs you do not set it. `~` marks a loaded project
being refreshed.
Selection uses reverse and `>`, including under `NO_COLOR`. Projects with
needs come first, then running projects, then the rest; registry order breaks
ties. Selection follows the project.
The first nine project rows show their number, dimmed, in the margin where the
selection arrow stands. The selected row shows its number, then the arrow, as
`1>ork` (S151). "Needs you" shows a dimmed `0` there. Selected, it shows
`0>Needs you`. The Running entry has no number, so its selected row shows the
arrow alone.
A project with no `.slicer/` folder shows `no slicer`, dimmed, in place of its
count. It has no Overview rows and adds nothing to any count or to the bell.
When it is selected, its detail line says to run `slicer init`
(`ui.setup-errors`).

The list scrolls to keep selection visible and shows `+N more` for hidden
rows. Below 100 columns the sidebar narrows; names that do not fit end in
`...` and keep their badges. When a sidebar is too narrow for the name beside
its badge, the name is cut with no ellipsis, and the badge and the muted `m`
stay, in that order. Only a badge wider than the row is cut, from the right
(S688). `s` hides or shows the sidebar at any width.
In every view, keys `]` (next) and `[` (previous) move selection and wrap
through "Running", "Needs you" and the sorted projects
(`ui.project-keys`, adj 160). `left` and `right` never change the project:
they belong to the view's own tabs and fields (the Open and Decided tabs on
Decisions, the lineup, and text fields such as an answer). Outside those they
do nothing but set the status line to `[ and ] switch projects` (S144; no
layout cost). The help names `]` and `[` as next and previous "project or
entry", since they also land on Running and Needs you.

*Proposed (S394, adj 444):* a text field whose start has scrolled off begins
with `...`, so the owner can tell that the field holds more than it shows. This
holds for every one-line field: the answer and fix fields, the note and compose
fields, the matrix edit field, the saved-wave name, the welcome path, the
spec-check answer and the lineup budgets. A field that fits shows no `...`. A
field narrower than 6 columns has no room for the mark and shows the plain
tail.

`1`-`9` select the first nine projects in the order the sidebar draws them,
and the sidebar shows those numbers dimmed. `0` selects "Needs you"; the
Running entry has no number. A number with no project does nothing. `tab` and
`shift+tab` switch views in the order of the view bar (`ui.views`,
`ui.view-list`). Needs you and a project have all five views: Overview,
Questions, Waves, Roadmap and Decisions. `tab` cycles the views the selected
entry shows, which on the Running entry are Overview and Questions only (S262,
*proposed*). `/` filters project names without regard to
case; `enter`
keeps the filter and leaves text entry, and `esc` clears it. `r` refreshes the
selected project, or all projects on "Needs you". `?` shows keys and `q` quits.

The Overview has a row cursor (`ui.overview-cursor`). `down`/`j` and `up`/`k`
move it to the next and previous row. It goes through
"Needs you", Running and Ready, and it stops at the first and last row.
`g`/`home` and `G`/`end` move the cursor to the first and last row.
`pgdown` and `pgup` page like `less`: `pgdown` scrolls the window so the first
row not yet seen is its top row and puts the cursor on it; `pgup` is the mirror,
and puts the cursor on the last row above the window, which then ends the
window. Section headings, blank lines and multi-line rows are not counted as
rows. The last page ends flush with the body instead of leaving blank lines.
The window stays while `j`/`k` move the cursor inside it, and follows the cursor when it leaves. When
every row is already on screen, `pgdown` goes to the last row. On the last row
the lines after it come into view while they fit, so the empty Recent and Ready
to land sections can be seen (S151). `}` and `{` move it to
the first row of the next group and of the current or previous group. The
groups are the Needs you groups (Decisions, Held, Stopped, Questions, Paused, Approve,
Findings and Errors), then Running, Recent and Ready to land. On the Roadmap a group is a run
of items with the same pass, with the cursor on its first item under the
pass heading (S162), and on Waves a wave, then Unplaced (S151, *proposed*). The Roadmap, Questions, Decisions and Waves cursors take the first,
last and page keys; the Overview, Roadmap and Waves have the group keys. With
the help open, no row key moves the cursor, which is hidden under it. With a
pane open, no row key moves the cursor;
`pgdown` and `pgup` scroll a run, decision, Roadmap item, matrix or Waves item
pane, and `j`, `k`, `g` and `G` (or `down`, `up`, `home` and `end`) scroll a
Roadmap item or matrix pane by a line or to its ends (S190, *proposed*; the
Roadmap help says `pgdown/pgup page rows or scroll a pane`). A page key in a
decision, Roadmap item, matrix, spec-draft or Waves item pane moves by the
pane's lines minus the "+N more lines" marker line, so no line is skipped.
In a run, decision, Roadmap item or Waves item pane
`ctrl+d` and `ctrl+u` scroll it by half the pane's scrolling part (S149, S152,
*proposed*). `ctrl+u` in an answer or fix-note field still clears the field, so
there the hint shows only `ctrl+d`. The help says so on the scroll keys' line:
`ctrl+d/u scroll a pane half a page; ctrl+u clears a field` (S152). Keys that type into a
field keep their text: `g`, `G`, `0`, `{` and `}` typed into the filter or an
answer go into it, and digits still pick options in an owner question and mark
checks on the approval card. `n` and
`p` do not move rows; `n` is No in a confirmation. The row
under the cursor is drawn reversed across the pane width. A rule separates
the rows from its detail. Decisions show status, a nonzero option count and
the recommended label when present, then the wrapped title. Metadata uses
the theme's vertical rule as its separator. An empty detail block adds no
extra rule or band. Detail height reserves room for the hint and status lines. Other rows show
their full text, wrapped at the pane's width so no word is cut. The detail
of every row with a live run, a Running row or an engine run under Needs you,
wraps between its cells, which are separated by two spaces, so a cell such as
`active, 2 of 6 steps running` stays on one line (S146). Decision, held, Ready
and Recent rows keep the word wrap. `enter` opens
a run's detail pane; on decision and held-item rows it selects the row's project
(`ui.answer-pane-keys`). Project keys and `1`-`9` select a project and
put the cursor on its first row. Rows are cut with `...` to one line. A run's ID
is never cut: it stays whole or goes whole, when it does not fit with the rest
of the run's text, for every run row of the section at once (S146). The rows scroll to keep
the cursor row on screen, with `+N lines above` and `+N more lines` where lines
are hidden.

The terminal bell rings once per snapshot when a project's open adj or held-item
count rises past an earlier good reading, or when a run ends (S100). An engine
run ends at `committed` or `stopped`; a ledger-only relay ends at `ended`.
An engine run and its linked ledger run ring only once. The first good reading
is a baseline: counts and runs already ended at startup ring nothing.

A reading whose run-store read failed (`engine_runs_error` on the snapshot,
adj 703, S234) is not a good reading for engine runs: it rings nothing,
records no ended run and takes no baseline, so the first good read after a
failed first read is the baseline and old runs do not ring.

The optional per-project registry field `bell` (*proposed*) is on when absent
or `true`. With `"bell": false`, every bell for that project is silent;
counts and sidebar badges still update. The project's sidebar row ends with a
dim `m` in its last column, and its label is clipped one column shorter on that
row only (`ui.muted-bell-cue`, adj 702, S234); the `Needs you` and `Running`
rows and projects with the bell on and no `--mute` do not change. The TUI reads the setting at
start, so restart ork after editing it. The setter command lands in S224.
The status line shows project count, last refresh,
and the pending count only when it is nonzero. Daemon uptime and token
charts await their slices.

The TUI reads the daemon's shared snapshot and listens for change notices
(`dash.cache`). The daemon starts when none answers. Each snapshot and
manual refresh uses its own request connection, so later reads can reconnect
and a slow refresh does not hold another project's request. The notice
connection stays open when focus changes. Failed notice feeds retry on the
next timer tick, including when a focused project was removed. Notices that
arrive during a fetch queue a further read. On "Needs you" and "Running" the
daemon focuses all registered projects; on a project row it focuses that one
(`dash.refresh`).
While a visible project has a live run, the daemon reads its runs every 2 s
(*proposed*, S109; 2 s since S336) and the TUI refetches on the notice; see `docs/design.md`, which also says that with no TUI attached nothing is read on a timer.
On "Running" that holds for every project with a live run at once (S110); a
visible project without one stays at 5 s.
The local fallback schedule reads the selected project's items every 5 s and
other projects every 30 s. On "Needs you" and "Running", all projects poll
every 30 s. Goals
and decided records refresh every 5 min or on HEAD changes and manual refresh. `NO_COLOR` selects the monochrome theme.

## Overview (all projects)

Needs you and Running headings carry row counts. Needs you groups rows as
Decisions, Held, Stopped, Questions, Paused, Approve, Findings and Errors, omitting
empty groups (`ui.overview-layout`, adj 149). Questions holds the runs that wait
on an owner question (`? question` rows, engine and external); Paused holds the
runs paused for another reason (`= paused` rows). The Questions group and its
place before Paused are *proposed* (S132; the owner chose the name on
2026-10-31). Findings contains unfiled later and unanswered
owner findings from runs that are not landed, dismissed or superseded.
Findings rows open the run pane;
they are not additional pending owner questions. Errors includes failed calls,
removed runs and projects awaiting their first reply. Cursor order follows
these groups, keeping the existing order within each group. Each row retains its kind
symbol (`?`, `#`, `x`, `=`, `+`, `!` or `~`). Decision IDs, keys and titles
align in separate columns; keys use at most a third of the pane and longer
keys end in `...`. Held rows omit the redundant flag suffix. On the all-projects view,
Needs you, Running, Recent and Ready rows show a project column sized from
projects with any row. Selecting one project hides that column. A loaded
project refreshing shows `~` before its name. Ready commands hang beneath
the text column, falling back to a shorter indent when needed to fit.

1. **Needs you:**
   - slices awaiting approval after PASS;
   - owner questions;
   - stopped, paused or lost slices;
   - budget pauses;
   - unclassified vendor exits.
2. **Running:** every running slice across projects, two lines each
   (*proposed*, S145; the owner's decision of 2026-10-26). Line 1 is the slice
   id, its short title (the title when it has no short one), the role working
   now with its model, the stage bar with its round word, and last heard. Line 2
   is that role's latest output line, dim and set in under the id; it is
   omitted when the role has said nothing. Where the title does not fit on line
   1, every run in the section moves it down together: line 1 is then status
   only (the model comes back if it fits) and line 2 reads `Short title  latest
   line`, or the title alone when the role has said nothing, so the run has a
   line 2 even when its ledger label is bare. The title is in the default
   foreground and two spaces separate it from the output; only the output is
   dim (or amber, for a denial), so a denial does not colour the title. When
   the output would not fit beside the whole title, or would get fewer than 20
   columns, the title is cut to the room that leaves the output 20 columns,
   and never under 12 columns (*proposed*, S150); a title that fits beside its
   output stays whole. `waiting for daemon rebuild` and `landing waits for daemon build`
   reserve their whole width, and the title is still never under 12 columns
   (*proposed*, S792). Below that floor the wait is what clips. The selected run is drawn reversed
   on both lines (the second is not dimmed and not bold), which reads in
   monochrome too; a denial on the selected run keeps its warning colour as the
   reversed colour, black on amber in any terminal theme (`denied:` carries the
   cue in monochrome). The run id and `started elsewhere`
   are not on the row: the pane names the run (`Run ID`), and the hint line
   says a relay started elsewhere is read-only. The selected row's detail line
   keeps the run id, the engine state, the steps and the elapsed time in full. A project
   column leads on the all-projects view.
   - **Round word.** The bar's round counts review rounds, not implementer
     steps: `fix N` once N fix rounds have begun, and `gate` while the gate
     runs. The first round has no word. A fix round is an implementer round
     after the first review; a run of implementer steps in a row is one round
     (a resumed step does not count again), and the finish step does not count.
     The finish step is the implementer step after a passed gate. The last
     round has no review after it yet, so what came before it decides: after a
     review it is a fix round; after a gate it is a fix round when the gate
     step failed or its task says fix and not finish. For an engine run the
     engine's state decides after a gate, because the engine ends a failing
     gate step `done` and its task need not say fix: `implement`, `checks` or
     `review` is a fix round, and `finish`, `commit` or later is the finish
     step. Limit: a relay started elsewhere that records a failing gate as
     `done` with a task that does not say fix reads one fix round low until the
     next review begins. A UI pass and the orchestrator are not part of the
     count. The UI pass has no stage of its own: it counts in the reviewer
     stage of the bar and the pipeline, which reads running while the reviewer
     or the UI pass runs, failed if either failed, and done otherwise (S136). A
     UI pass step that comes after the gate is not part of the review. The pane's pipeline line keeps `round N` (the fix rounds plus one)
     only for a run whose bar has no round word. The Running row leaves the word
     `gate` off the bar when the gate is the working role (the role cell says
     it); the pane bar and the Running entry keep it.
   - **Line 2 for an engine run** is the newest nonblank line of the S99 output
     tail. A denied call shows as `denied: Bash: ...` on line 2 instead, in the
     warning colour. **For a relay started elsewhere** ork has no output stream;
     the ledger gives one line per step, its `--task` line (`slicer relay-run
     step --task`). Line 2 is the task of the running step (the last step with
     phase `start`, so a subagent shows ahead of its orchestrator). The relay
     contract asks for a bare label there, `ID role` such as `s145 implementer`,
     which line 1 already says. A leading `ID role` is cut from the task, with
     the `:`, `-` and spaces after it (case, spacing and `-`, `_`, `,` or `/`
     between the words do not matter; the ids of a run on several slices are joined), so
     `s145 implementer fix round 2` shows `fix round 2`. A task that is only that
     label (or the id or the role alone) says nothing, and gives no line 2 unless
     the title has moved there.
   - **The role** is the engine's own running role for an engine run (its state
     word, such as `checks`, between roles, drawn dim) and the running step for
     a relay started elsewhere. A stale run shows `stale` before its role,
     dimmed. When the only running step of a relay is ork's own orchestrator
     step (the step with agent `ork`), the role cell reads `ork engine`, dim,
     with no model and no line 2: the step's age is the relay's, not a
     role's work (S267, *proposed*). An orchestrator step with another agent
     keeps its role, model and task.
   - **A queued engine run** (S267, *proposed*) has not started, so it has not
     gone quiet: its heard cell reads `queued 19m`, the time since the engine
     run's `created_at`, dim, with no `!` or `!!` cue (`queued` alone when the
     record has no creation time). The pane's progress line says the same
     (`queued 19m`, not `last heard`). Line 2 reads `plan: implementer claude
     sonnet high`, the first planned role with its planned vendor, model and
     effort (the architect first when the run has one), in place of an output
     tail the run does not have. The plan is the run's lineup, which the daemon
     copies from the record onto the engine run (`lineup`, additive).
   - **One fit for the section.** The cells of line 1 are chosen once for all
     Running rows, from the widest content of each column: the tightest row
     decides which cells every row keeps, and the title and the role with its
     model are padded to shared widths, so the stage bars, the round words and
     last heard stand in one column. Narrow panes drop cells from the right of
     the id in this order: `tokens N` (an engine run's, when usage is known), the
     title shortens (to 12 columns), the model, then the title moves to line 2
     (the model returns if it fits), then last heard unless a row's carries a `!`
     or `!!` cue, the role, and the bar, so a cue outlasts the bar (S106). The id
     stays. A cue that cannot fit even beside the id alone gives way to the bar
     (S146). Line 2 does not depend on the width: it is cut to the pane with
     `...`. A run whose round waits for a full vendor slot (S169, *proposed*)
     has `waits for codex` on line 2 in place of the output tail (a denial
     still comes first), and its heard cell is dim with no `!` or `!!` cue, on
     the Running entry too (S146). A paused run whose resume waits for a slot
     (S274, *proposed*) has its wait text on line 2, after a denial and a vendor
     wait: `resume waits for a slot under project cap N`, without the closing
     `; next: ork stop RUN` (the pane drops it too; the detail line keeps it), so
     a cut line still shows the cap. The same order holds at 80x24, where the sidebar and the project
     column leave little for the title, so the titles usually sit on line 2
     there.
   `! heard` is amber after 10 minutes with no event; `!! heard` is red after
   30 minutes, the stale cutoff, and marks stale runs. The cue reads the ledger
   run's `updated_at`. A queued engine run has no cue (see above, S267).
   For an engine run that has a ledger run, ork's heartbeat
   (`relay-run step --phase start`, every 10 minutes while a role runs) refreshes
   it, so a hung role's row does not reach `!!`; it can show an amber `!`
   between two ticks. For an engine run with no ledger run, *proposed (S394,
   adj 427):* the cue counts from the role's last output (the `last_output` of
   the run's working step), or from the role's start before its first output,
   so `!!` shows 30 minutes after that. A role that wrote output 2 minutes ago
   reads `heard 2m` with no cue, however long ago it started. The engine's watchdog (S182, *proposed*, `docs/design.md`)
   kills a role that sends nothing for 30 minutes (time the machine slept is
   not counted, S235, *proposed*) and pauses the run, so a hung
   engine run reaches Needs you as a paused run instead of waiting for the
   cue. The unselected cell uses
   the warning color (amber) or the error color (red); in monochrome the words
   `!` and `!!` carry the cue, and red is bold. Stale runs stay under Running,
   dimmed; elapsed time freezes at their last event in the detail line. A row
   with an `error` keeps the older one-line form with its `! error` label (the
   run id, state, wait, denials and error), cut to the pane. The form drops its
   run id when the id does not fit with the rest of the row, whatever the
   terminal's width (S106, S146). A section decides this once: if any such row
   in it would drop its id, every such row does, so the item column lines up. Rows have a label column only while some
   Running row has a label
   (`! error` or `~ pending`); the other rows then pad to it so they line up
   (S33). The Running entry is unchanged but for the round word: it always
   keeps the bar. Last heard drops before the role or the pipeline, unless it
   carries a `!` or `!!` cue: the cue outlasts the role or the pipeline cell,
   which goes first when the cue fits beside the item and the bar (S146).
   For relays started elsewhere, the *proposed* step details (also indented
   under each relay in `ork status`) are `running: ROLE VENDOR/MODEL: TASK` for
   the last step in ledger order with phase `start` (a working subagent wins
   over its orchestrator; `ork status` cuts the leading `ID role` label from
   the running task, as line 2 does, and `--json` keeps the task as recorded),
   then `failed: ROLE: TASK` for the last step with
   phase `fail`. They are on the selected row's detail line in full and no
   longer on the row, which shows the role, the model and the task line instead.
3. **Recent (proposed):** ended ledger runs within the last hour, newest
   first. A spec-check result (an ended ledger run whose steps are all
   `spec-check`) is not a run and not a row (S333, adj 284); landed, stopped and
   failed runs are. Rows show `✓ pass` for pass, `✗ fail` for fail, and `~ stopped` for
   any other outcome (`✓ landed` for a pass that ork landed, `✓ landed, cleanup
   failed` when its cleanup failed; S148). With the ASCII option the glyphs are
   `+ pass`, `x fail` and `+ landed` (S390, adj 418); the colours stay. Then items, wall time,
   `ended N ago`, and counts such as `impl 1  review 1  gate -`. The first
   duration is wall time from the ledger's `begun_at` to `updated_at`, including
   waits. The parenthesised figure is active time, for example
   `13h27m (active 1h40m)`: the union of `begun_at` to `updated_at` intervals
   of done or failed implementer, reviewer, gate and architect steps.
   Overlaps count once; orchestrator and still-running steps are excluded.
   Wall time appears alone when no completed worker step has usable times.
   Review and gate show `-` when the ledger records no step of that role,
   and the number of recorded steps otherwise, including nested steps and
   repeated rounds. This also applies to relays started elsewhere; a dash
   does not say whether the role ran outside the ledger. Empty state: `none`.
   Rows follow Running in cursor order. Enter opens a read-only ledger pane,
   except that the pane of a stale run can end it (*proposed*, S175): `x`
   asks, on lines of their own, `slicer relay-run end RUN`, then
   `--outcome stopped --close-steps fail` indented, then `End this run as
   stopped and fail its unfinished steps? [y/N] (Enter is No)` (the keys go
   to a line of their own when the pane is too narrow for both), and `y`
   ends the run through the daemon. The daemon
   reads the ledger again first, so a run that has since had an event is
   refused (`ledger run RUN is active, not stale`), as is a ledger run that an
   unfinished engine run owns (stop that run on its own pane). The status line
   then reads `ended ledger run RUN`. An active, waiting or ended ledger run
   keeps the read-only pane, and `x` does nothing there.
4. **Ready to land:** committed engine runs that ork did not land, plus a landed run
   whose cleanup failed (see below), across projects, or for the
   selected project. Each row shows the slice and branch, with
   `slicer land 'ID' --branch 'B' --note 'Landed B'` on its own indented line to
   copy (select it with the mouse while capture is off; `M` turns capture on
   and stops that selection, see Mouse). Ready rows follow Needs you, Running and Recent in the cursor order and
   scroll into view with their command lines. The selected row shows full
   commands wrapped in the detail area; other rows keep clipped commands.
   Enter opens the run pane, including its findings and filing action.
   On the Ready row itself, run action keys explain that only cleanup is
   available on a merged row.
   An unknown merge state says "merge state unknown" and still offers the
   land command; slicer checks that the branch is merged. A known unmerged
   branch says "merge first" with no command.
   A known merged branch also offers `slicer render`, since render files can
   be stale after a merge (R8). The daemon supplies merge state when a
   project's HEAD changes (`landing.merge-detect`, adj #128). A missing
   branch says "branch unknown" with no command. With no committed runs,
   the section says "none" (`landing.v1`). Merged branches are detected and
   offered for cleanup (`git.cleanup`, `landing.v1`). On a selected merged row, `c` shows
   a y/n confirmation with each shell-quoted command on its own line:
   `git -C PATH worktree remove WORKTREE` then
   `git -C PATH branch -d BRANCH`. The question is on a separate line.
   Enter is No; `n` cancels; `y` calls `run.cleanup` once (`git.cleanup-key`, adj #152).
   The confirm shows only the steps that will run (S153): when the run's
   worktree path no longer exists, the daemon sends the proposed `worktree_gone`
   flag on the row, the confirm and the detail leave out `git worktree remove`,
   and the question reads `Remove branch?` instead of `Remove worktree and
   branch?`. The status line names the item, not the commands or the run id: `cleaning up
   S119: pending` (also on a second `c` while it runs), then `cleaned up S119`,
   or `cleanup S119: CODE: REASON` when the daemon refuses (the code is said
   once). A status that shows a daemon error says its code once too.
   Cleanup never forces removal, merges or lands a branch. Git errors are
   shown verbatim. After S119, a run that ork landed itself leaves this list, and
   its ledger run reads `✓ landed` in Recent instead of `✓ pass`. A run that ork
   landed but could not clean up stays here. Its row reads `S11  s11  landed
   cleanup failed`; the line under it is the reason (the failed git command and
   its error), clipped to one dim line and not one of the copy lines, and there
   is no landing command. Its detail on the selected row holds the reason in full
   (`landed; cleanup failed at git ...: ERROR`), wrapped to the pane. When the
   run's merge state is known to be merged, a second part reads `c finishes the
   cleanup: git -C P worktree remove W; git -C P branch -d B`, and `c` runs it
   (and clears the reason); the `worktree remove` step is left out when the
   worktree is gone (S153). With the merge state unknown the part is left out,
   because `c` refuses a run that is not known to be merged.
   After S95 a successful cleanup marks the run cleaned, and a cleaned run
   leaves this list, with its landing and render lines, whether ork landed it or
   `slicer land` did. A second `c` on it is refused ("already cleaned up").
   A run from before S95 whose branch and worktree are gone but never marked
   cleaned leaves the list by itself: when a merge pass finds no worktree and no
   branch and the run's recorded commit is in HEAD, the daemon marks it cleaned
   (S153). A worktree that is still there keeps the run as it was.
   When the item has left slicer's default list (`slicer land` ran outside ork,
   or the item was retired; the list hides done and retired items) the row reads
   `S09  s09  not listed` with no `slicer land` or `slicer render` line, and `c`
   still removes the branch and worktree. A
   snapshot whose slicer list was not read, or failed, keeps the lines.
   If `git worktree remove` succeeded and `git branch -d` failed, the row stays;
   the next `c` skips the worktree step when the worktree path is gone and
   runs `git branch -d`.

The Overview reads engine runs in the daemon snapshot, using the same builder
as `ork status` (`ui.engine-runs-read`). An engine row leads with the ork run
id, then slice, engine state and wait. The engine detail wraps between cells.
When the last cell would sit alone, the preceding cell moves down with it if
the pair fits and leaves the preceding line nonempty. A sliver row also names its parent and,
in a chain, its position (`parent S1 2 of 4`, *proposed*, S62), in the Overview
row and in the item cell of the Running row. A batched mid sliver (*proposed*, S1601) leaves
the reviewer out of its stage bar, pipeline and queued rows and shows its gate as `in code`; a
run with a recorded reviewer or UI role, a review-each chain, the last sliver of a chain, and a
gate that a vendor ran, which reads as a plain `gate`, are drawn as before. A committed sliver that is not the
last of its chain is not listed under Ready to land: the last sliver lands the
parent, and its land command names the parent. The run tree nests the sliver's roles under the sliver and the sliver
under the parent (`chain`, neutral while the chain runs). A sliver node reads
`done`, `queued`, `stopped`, `wait` (the owner's approval or answer) or
`start`; the stage bar above the tree is the open run's own. Denied calls appear as
`denied: Bash: git push origin main, Write: /x.txt`
(the tool, then its command or file path, capped at 200 characters; a denial
with no detail shows the tool name alone) from the snapshot's `denials` field
(`ui.denials-display`, `engine.denied-command`). Duplicate texts appear once,
with a repeat count such as `Write: /x.txt x2`, in first-seen order across roles.
At most three denials appear, then `and N more` counts the remaining texts.
*Proposed (S243):* `ork status` prints the distinct denial count and the first
denial cut to 40 characters (37 runes plus `...` when longer), as
`(denied: N commands, first: TEXT)` (`command` for one). `ork status --json`
lists every full denial. The Overview rows keep the three-and-more form.
When set, the *proposed*
`error` text follows the denials as `error: TEXT`. Its linked ledger
run supplies step progress and elapsed
time; without a ledger run, elapsed time starts at the engine record's creation.
A removed project's non-queued runs appear in a removed group named from
the stored project name. Needs you marks them `! removed`. The sidebar uses
`removed` and dims the label. Running rows with an error use `! error` so the
failure stays visible when the rest of the row is cut. The run id stays first.
The *proposed* `unavailable` flag disables retry, stop, approve and answer on a row.
The group is read once at TUI startup. It is not polled, refreshed, focused,
counted as a registered project, or offered for launches. It is separate from
the no-slicer setup case, whose rows and counts stay hidden (adj 83).
`ork status` marks the group as `(removed)`. A run's error is indented by four
spaces and stays on one line. The *proposed* wire flag is named `unavailable`.
Action keys and the pane explain: `No actions: project "NAME" is not registered.`
They direct the owner to re-add the project with
`ork projects add PATH --name NAME`, then run `ork daemon restart`.
The wire row's wait text gives the same steps. With no registered projects,
Welcome still offers Add. Removed groups remain reachable from the sidebar.
Re-adding the same name replaces its removed group.
Stopped rows show their age from the *proposed* optional `updated_at` field.
The age uses the largest unit: `45s ago`, `12m ago`, `3h ago`, or `2d ago`.
A stopped row with no `updated_at` shows no age.
The join matches the engine's `relay_run` to the ledger run id, making one row
per run (`ui.run-join-key`). Only unmatched ledger runs are started elsewhere;
the pane says so (S145 removed the label from the row).
A ledger run linked to a committed or superseded engine run is not shown.
This is by design. Ready-to-land rows do not show the run id.

Engine runs that are awaiting approval, paused, or stopped and neither
superseded nor dismissed appear under Needs you. Their kinds are
`+ approve`, `= paused`, and `x stopped`. A paused owner question uses
`? question` in amber instead. Overview and the project page also show an
amber `? owner questions N` alert beside the Running count while questions
are waiting. In monochrome, question kinds and the alert are bold. Each kind is a symbol and a word,
so monochrome still reads it.
An engine-linked row and its pane use the engine state even when the ledger
run is stale. Awaiting approval reads `awaiting approval`; the row stays
undimmed and Enter opens its engine pane with the linked ledger steps.
On Approve, Questions and Paused rows, the wait age goes immediately after the state
word, before the reason and other details: `paused  19h00m  Which store?`.
Narrow rows clip the tail after the age. Wait text that only says the state
again is left out of the row and the pane: an awaiting-approval run reads
`awaiting approval  19h00m`, not `awaiting approval  19h00m  owner approval`
(S154). Any other wait text stays.
A stopped engine run or one that waits on the owner (awaiting approval or
paused) counts its steps without the word `running`: `2 of 6 steps`.
A working run reads `2 of 6 steps running`. A relay started elsewhere
keeps slicer's own count, `2 of 6 steps running`, even with a step waiting
(S154).
Awaiting-approval and paused ages count from the persisted `wait_started_at`
using the current clock, including while the ledger is stale. Human-check
marks do not reset the age. Older records fall back to `updated_at`, then the
run's start when both timestamps are absent (see `docs/state.md`).
Every elapsed duration, including Running ages, uses days and hours from
24 hours up: `1d00h`, `3d02h`. Below 24 hours it keeps seconds, minutes, or
hours and minutes, such as `23h59m`.
Other active engine states appear under Running. Committed runs do not appear
in either section. A stopped run disappears once a newer engine record exists
for the same slice, ordered by `created_at`; ledger runs do not clear it
(`ui.stopped-newer`). The owner can also clear a stopped run with
`ork dismiss RUN` (`ui.dismiss-run`, adj #117). The snapshot keeps the run
marked `dismissed: true`, hidden from lists, Needs you and `ork status` text.
Its findings are excluded from counts. `ork status --json` includes the
dismissed run. Dismissal keeps its run record and run files. It removes a clean
worktree and a merged branch unless another run owns the worktree. A worktree
with uncommitted changes is kept, with its branch, unless `--force` (S1923). An
unmerged branch is kept unless `--force`.
A dismissed run still hides older stopped runs of the same slice.
Needs-you counts include open questions, held items and these engine waits
in both the sidebar and `ork status`. `ork status` text lists each open
record as `  #ID KEY  TITLE` and each held item as
`  SID  TITLE  (needs-owner)` before relay and engine rows. For an autopilot
project the open questions sit under a `  blockers:` or a `  held:` heading,
with four spaces before each row, and an empty heading is left out. Its engine
list uses the same Needs, Running and Hidden classification as the Overview, so
the needs list matches the count (`ui.status-list`, adj #125).
*Proposed (S240, adj 526 `ui.status-text-layout`):* the text also lists every
open finding the count includes, one line each after the engine rows, as
`  finding RUN N later: TITLE` followed by the line ``    file it: `ork file RUN N` ``
(its own line, so a long run id does not wrap inside the command) or
`  finding RUN N owner: TITLE` followed by the line
``    answer it: `ork finding RUN N TEXT` ``, including the findings of a hidden (committed, not landed) run. The project line reads
`NAME: needs you N, in progress M, active relays K`. A relay row starts with
`relay`; an engine row starts with the `ork-` id that the owner commands take.
A row says when its state began (`, waiting since HH:MM (AGE)` or
`, updated HH:MM (AGE ago)`, local time, nothing for a zero time), prints a
multi-line wait one line per line (the first on the row, the rest indented six
spaces) with the `; next:` command in backticks, as ``    next: `COMMAND` ``
(adj 704, S689; the daemon's text stays bare), and prints
`    wave: ID` when the run has a wave, after the wait's options and the `next:`
line (S553, `ui.status-wave-line-order`). The TUI does not change.
`ork status --json` includes hidden engine runs still in the snapshot and
the *proposed* optional `open:[{id,key,title}]` and `held:[{id,title}]` fields.
Those fields are omitted when empty.

On the cursor's engine row, `a` approves an awaiting-approval run (once its
human checks are marked; see the approval card), `x` stops a run, and `t`
retries a paused run. Stop and retry show the exact command (`ork stop RUN` or
`ork retry RUN`) in the detail area and ask `[y/N] (Enter is No)`. Approve asks
like the cleanup does: the command `ork approve RUN`, then the question on its
own line, naming what the approval does: `Land ITEM, then remove its worktree and
branch? [y/N] (Enter is No)`, or `Land and push ITEM, then remove its worktree
and branch? [y/N] (Enter is No)` when the project's `push` setting is on. A run
that stops at the commit asks `Commit ITEM on its branch? [y/N] (Enter is No)`.
When the run's item is not known, the question is neutral:
`Approve run RUN? [y/N] (Enter is No)`. When
the question and `[y/N] (Enter is No)` do not fit one line, the keys go on a line
of their own, so they are never cut. In the
pane, on the approval card, `a` still approves at once; the card's own line says
the same (below). Only `y` confirms; `n`, `esc` and Enter cancel. The
confirmation keeps its original run target while snapshots change. Approve
shows `landing ITEM: pending` (S148), then what happened: `landed ITEM` after a
landing (*proposed*, S315: `landed ITEM; ork daemon restart --rebuild` for a
self-host project whose post-landing build is behind main and has a
`build_command`), or `landing ITEM blocked; fix round done, awaiting approval` when the
landing was blocked: the reply comes after the fix round has ended and the run
waits for approval again. Any other result (a pause, a stop) reads `ork approve
RUN: done`, and a failure keeps the command with its error. The pane's approval
card says the same. The TUI reads the outcome from the run record in the
`run.approve` reply (`landed_at`, `land_fixes`, `state`). Calls run asynchronously;
every completed call refreshes the project's snapshot, and a failed call shows
its code and message verbatim in the detail area, except an engine refusal
(code `refused`, *proposed*, S141), which shows its text alone after the verb
(`approve: 2 human checks still open; ...`). Actions on other runs remain
available while a call is pending. Stop can interrupt a pending approve or
retry; another action on that run names the command that is pending. A stopped
run refuses stop. Each result names its command; the latest completed call
replaces the previous detail message. Moving to another row or project clears
the message; a late result appears only if its run is still selected.
Ineligible actions explain why there,
and ledger rows started elsewhere have no actions. `esc` dismisses
a pending message or action result and restores the selected row's detail.
Hiding a pending message leaves its call running.

*Proposed (S222):* `A` (shift-a) approves a wave as one action, on an Overview
row and in a run pane (on Decisions and Waves `A` keeps its meaning, all
projects or all waves). It acts on the wave of the selected run, and only when
two or more runs of that wave wait for approval; with fewer, the key is silent
and absent from the hint line, and `a` stays the way to approve one run. The
engine run rows carry `wave` for this. It always asks first, in the pane too:
the command `ork approve WAVE-ID`, a note on what each approval does, then
`Approve and land A, then B? [y/N] (Enter is No)`, naming the waiting runs'
items in start order. The note and the question follow the runs, as the
single-run confirm does: a landing run is landed, pushed when the project's
`push` setting is on (`Approve and land and push A, then B?`; the note says each
run is pushed), and then loses its worktree and branch; a run set to stop after
its commit reads `commit A on its branch` (`Approve and commit A on its branch,
then land B?`), and the note says it is committed and keeps its worktree. The
note ends with `The first run that does not end committed stops the rest.` Only
`y` confirms. With any human check open on a waiting run the key is refused and
the status line names each run and the numbers of its open checks (`Approve wave
needs every human check marked; S22 (RUN): open 1, 2 (enter on a run's row opens
its card)`); the key never ticks or marks a check. One `wave.approve` call runs
for each confirm; while it runs the status reads `approving WAVE-ID: A, B:
pending`, and a second press of `A`, or a press of `a`, on any run of the wave
names the command as pending (`ork approve WAVE-ID is pending`). The result
replaces the status, whichever row is selected: `landed A, B`, or `landed A; B
needs a fix round; C not approved`, with `committed A` for a run that stops at
its commit, `B failed: CODE: TEXT` for an error, `B is paused` for another
state, and the command with the refusal text when the daemon refuses the whole
call. The full help names the key on the Overview (`A approve wave`).

Retry uses the optional engine `pending` kind (`ui.pending-kind`). When it is
`question`, the detail area says to answer with `ork answer RUN TEXT` instead.
Other pending kinds, including an absent kind from an older snapshot, offer
retry. Launch is available from the Roadmap ready list described below.

### Run detail pane

`enter` opens the cursor's run inline under its row (*proposed*, S106): the
rows after it move down, so no blank lines come before the pane and the
sections keep their order, "Needs you" first (`ui.overview-layout`, adj 149).
It sits under the row's landing commands on a Ready row and under the Running
entry's row on that entry. The pane keeps that run's
ID while snapshots reorder the rows, and stays under that run's row even when
the cursor is on another. If the run has left the snapshot the pane stays under
the cursor's row, below the lines that belong to it: a Ready row's commands, a
Running run's second line (S146). Every pane line is indented four columns, so the pane sits inside
its row, and its title is "Run" and the run ID alone, in the row title style
(bold), not the section heading's colour: the row above names the item and the
stage. The Questions tab, with no row above its pane, keeps the full header.
The body scrolls to the pane's last line, and the pane takes at
most `height - 11` lines (`height - 8` under 24 lines), so its row and the
rows around it stay on screen. At 80x24 a fitting run pane has six Overview
lines above it when the Overview has that many. An overflowing pane has five:
a dim `+N lines above` marker line, then four Overview lines
(`internal/tui/view.go:183-190`).
The hint line takes the row the pane gave up (S149). It shows the full `wait` reason before
the run tree, without the daemon's closing `; next: ork ...` command: the
hint line names the key, and on a paused run `t retry` drops after the scroll
keys, so it stays at 80x24 (S134). A bare blank row sets the reason off from the
progress line when the pane has room for the reason, the blank and one
progress line (S134). `pgup` and `pgdown` scroll the reason and tree while the action
area stays visible. `esc` closes the pane (`ui.answer-ui`,
`ui.answer-pane-keys`, `ui.run-tree`). Ledger runs started elsewhere open a tree pane. A stale one offers only
`x end run` (S175, above). An external ledger run waiting on the owner with
an unanswered question appears in Needs you, counts there in the sidebar
and Overview, and uses the `?` mark. It leaves Running and suppresses
"nothing needs you". Linked engine runs keep the engine's classification
and answer path and are not counted twice. Approval waits and waits without
a question stay in Running.

Proposed (S112): the pane shows the latest unanswered question on any step
of a live, non-stale, unlinked run, including non-blocker questions. It offers
`1-N pick` for numbered options (N is the option count, at most 4) and
`t free text`. Enter reviews non-empty
text; `y` confirms and Enter, `n` or `esc` cancels. The confirmation names
the question, run, answer and owner from `ADJ_DECIDED_BY`. A missing owner
name refuses the answer. The daemon writes the ledger first. If the question's
adj key names an open record, the confirmation can also name that record.
The daemon answers adj only if that same confirmed ID is still open. The
result explains skipped or failed adj answers when the question has a key
and the project uses adj.
Non-blocker questions do not change Needs you or its counts. Runs without an
answerable question retain the "started elsewhere, read-only" hint; `esc`
closes the pane. Answering closes the pane and refreshes the project.

The pane follows the newest running run (*proposed*, S109). When the pane's
run is over (an engine run that is stopped, superseded or committed, or a
ledger run that has ended), the next snapshot points the pane at the newest
running run of the same project: an engine run in the Running section, or an
active ledger run that no engine run links to and that is not stale. The new
pane starts at the top, with no answer or filing state, and a line under the
header says why, cause first, for example `S27 committed; now showing S28`.
An ended ledger run reads `passed`, `failed` or `stopped`, as in Recent. The
line is dim (faint under `NO_COLOR`) and fades on the first snapshot 5 s or
more after the switch, or on the first key pressed in the pane (S134). While
the line shows, the followed run's Overview row carries a leading `>` in its
marker column, the column of the refresh `~` (S134). Only a pane opened on the Overview follows; the
Questions tab's pane stays on its run. Paused and awaiting-approval runs stay
in the pane, because they wait for the owner. The pane also stays put while its answer field holds text or a confirmation is
open, and when nothing else is running it stays on the ended run with its
final state. A run of another project never takes the pane.

The actions follow the state (`ui.answer-pane-scope`):

- Paused with `pending: question`: context lines in the raw question (before
  `Question:`, and since S288 also inside or after the block, *proposed*)
  appear above the options in the pane's scrollable reason area; ork moves
  the lines inside or after the block above the `Question:` line; the raw
  `Question:` and `Options:` block is not repeated
  there. Structured questions show a bold title,
  2 to 4 numbered options, the inline `(recommended)` marker and a
  `Why N: reason` line (`ui.structured-questions`, adj #168). A long option
  wraps with a hang: its later lines start under the option's text, after the
  number, so they do not look like a new option, and an option with an empty
  summary shows its label with no colon (S132, *proposed*). Each option drops
  whole on a short pane, and when options are left out the last footer line
  reads `+N more options` (S132, *proposed*). A digit with no option, such as `4`
  on a two-option question, does nothing; after `t`, digits go into the field. A digit opens a confirmation with the
  exact, pasteable `ork answer RUN 'LABEL: summary'` command. Answer text is
  shell-quoted, including embedded apostrophes; the confirmation suffix stays
  outside the quotes. The hint reads `y send; n cancel`; Enter or Esc also cancels.
  Only y sends it; Enter, n and esc cancel. The label and summary are the answer sent to the paused
  role and, when enabled, adj. `t` opens the free-text field; esc returns to
  the options, and a second esc closes the pane. Typing and paste are ignored
  until `t`. The options hint shows the actual range, such as
  `1-2 pick; t free text; esc close pane`. Free text shows
  `enter submit; esc back to options`. Questions from older records show the
  Answer field directly.
  The exact `ork answer RUN 'TEXT'` command follows the text live. A
  submit shows `sending answer` in the footer while the call runs, not the
  command form: the `ork answer` preview line leaves the pane while the call
  runs. The call returns only when the run rests, so the footer follows
  the snapshots meanwhile: once the run leaves paused it reads
  `answered; implementer resumed (round N)`, and after the call returns
  without a resumed role it reads `answered`. If the owner closed the pane
  first, the result shows `answered` with any adj notice, never the command
  form. Any adj notice follows. The
  status ends at the run's next state change, or when the run pauses again
  with other wait text (a new question), and does not return when a late
  result arrives; an error replaces it. It writes the status line only while
  the line still shows the status it wrote or is empty (typing in the field
  clears it), so another message stays (S134). A new question is told by its
  wait text or its decision key. Once the run is not
  paused, its Running row and pane header drop the answered question and
  their wait text (S127). Enter submits
  without y/n; an empty or whitespace-only answer is refused. The field owns
  typing keys, including the global action letters. Backspace deletes the
  previous rune, ctrl-u clears the field, and left/right move the cursor.
  Terminal paste inserts at the cursor and strips CR and LF, keeping one
  answer line; paste never submits (`ui.text-field`).
  *Proposed (S355; owner decisions adj 524, adj 525):* filing the answer in adj
  is on whenever the pane opens, and Ctrl+a turns it off for this pane only
  (a new pane, or the next run the pane follows, starts on again). The footer
  shows `[x] file answer in adj as KEY` (highlighted) when on and
  `[ ] file answer in adj as KEY` when off. A dim, inert line names why filing is disabled: `adj filing off:
  no adj in this project` or `adj filing off: question has no decision key`.
  The pane sends no filing flag of its own: the daemon files the answer when
  the question has a key, the project has adj, `file_answers` is not off and an
  owner is known (the TUI's `ADJ_DECIDED_BY`, else the owner setting from
  `ork settings set --owner NAME`). After Ctrl+a the request carries `no_adj`
  and the daemon files nothing. The pane does not read the owner setting, so it
  cannot warn about a missing owner: with none known the daemon files nothing
  and its notice `no owner set; run ork settings set --owner NAME (answer not
  filed in adj)` shows in the status. With `file_answers` off the toggle still
  shows `[x]`, and the status says `file_answers is off; answer not filed in
  adj (ork settings set --file-answers on)`. The hint for the key reads `ctrl+a
  no adj` while filing is on and `ctrl+a file in adj` while it is off. Owner
  findings keep their own filing flag: answering or leaving one does not change
  what ctrl+a set for run questions.
  ork checks the exact key, asks if missing or closed, and decides the open
  record with the typed answer. Success shows `decided in adj as #N`.
  An existing decision resumes the role and shows `KEY already decided as #N;
  not changed`. Errors keep the text and leave the role paused; retry reuses
  an ask left open by a failed decide. Short panes keep the Answer field,
  status, enabled toggle, off/disabled toggle and command preview
  in that priority order, dropping the lowest priority lines first.
  *Proposed (S355):* `ork answer` has no toggle; it files by the same daemon
  default, so an answer to a keyed question is filed whenever an owner is
  known.
- Paused with `pending: budget`: show the reason; the hint lists `t retry`
  when available. Retry grants exactly one
  role round, then the budget check applies again (`run.budget-resume`).
- Paused for another reason (not a question or budget): show the reason and
  `t` retries. A `lost` pause after the watchdog killed a hung role (S182,
  *proposed*) reads like any other: the reason names the role, the round, the
  30-minute limit and, when ork recorded one, the killed process group, and `t` runs the same row again, with the same
  `ork retry RUN` y/n confirmation as the Overview. When a sibling's owner
  question is queued, the retry shows that question first; the retried role
  runs after the answer (S159, *proposed*). A shape pause that repeated for
  one role and round (S298, *proposed*): the reason names the refused report
  and the way past; `t` asks as usual and the daemon refuses it with one line
  naming `ork show RUN`, `ork retry RUN --accept-shape`, `ork retry RUN --again`
  and `ork stop RUN`. The TUI has no key for those.
- Paused, and the owner's answer or retry waits for a slot (S274, *proposed*;
  adj 177): the run is not waiting for the owner. It leaves Needs you, its
  count and the Questions view, and shows under Running as `paused` with the
  wait text `resume waits for a slot under project cap N; next: ork stop RUN`
  (or `under global cap N`). The Running row's line 2 and the pane show it
  without the closing `; next: ork stop RUN`; the selected row's detail line
  keeps the whole text. The pane has no
  Answer field and no `t retry` hint, and `t` or an answer says
  `resume queued; x stops it`, a line that fits 80 columns with any run id
  (S449). `x` still stops it
  and drops the waiting request. The status line after an answer keeps its
  notice (`answered; resume waits for a slot; it starts before queued runs`, with
  the adj filing notice before it when the answer was filed, since the filing
  happens at once). After a retry it reads `ork retry RUN: resume waits for a
  slot; it starts before queued runs`, not `done`. When a slot frees, the run
  starts ahead of queued runs and shows as running again. Overview auto-switch
  (`newest running`) does not pick a run that only waits for a slot.
  *Proposed (S449):* the Running row's role cell reads `resume queued` in place of
  `paused`, including when the row is unselected, and the heard cell keeps the
  wait (`wait 5m`). The cue stays out of the heard cell, so it does not push the
  state column out of any Running row at 80x24. The wait age counts from the stored resume's
  queue time, falling back to the pause time for older snapshots. At 80x24 the
  pane keeps `x stop` ahead of its scroll hints.
- Stopped: show the full reason with no key actions. Stop is final; relaunch,
  or dismiss it with `ork dismiss RUN`, which removes its clean worktree. A
  worktree with uncommitted changes is kept unless `--force` (S1923).

For `stop_after: commit` (*proposed*, S177), Overview approval asks
`Commit ID on its branch? [y/N] (Enter is No)`. After approval, the status
reads `committed ID; ready to land`. The card says
`Approve commits it; its worktree and branch stay for you to land.`
The Ready row keeps its slicer land commands. There is no land key.
The default `land` approval prompt and card text remain as below.

Awaiting-approval runs offer `a` approve and `x` stop (and the approval card
below, when the run has one); other active runs offer `x` stop. A successful answer clears the field and refreshes the pane and row.
A failed call permits another attempt. Tool-coded errors retain their code and
message. Plain `adj ask` and `adj decide` errors show the tool, exit code and
trimmed stderr, without the request argv or question context. The daemon wraps
these plain errors with code `internal` in the TUI status. Closing the
pane leaves a pending call running. No structured answer options are offered.
The Questions tab also opens this pane for engine questions.

**Approval card** (*proposed*, S118; the retrospective's R5). The pane of a run
that awaits approval and has a card lists what the owner needs to decide, in
the action area under the run tree, in this order:

- `Gate PASS (round N)  Tests: P passed, F failed` (the gate's test counts), or
  `Gate PASS (round N)  Tests: relied on ork round results` in place of counts
  when the gate reported reliance on ork's round check (adj 635), or
  `Gate PASS in code (round 1)  Tests: relied on ork round results` when ork
  passed the gate of a clean first round itself, with no model call
  (*proposed*, S1552), and
  `Diff: 2 files, +48 -4, 1 new file` (one short line, from the last line of
  `git diff --stat`). The per-file diff stat, then the new files as `PATH | (new)`, scroll above the
  tree. The names are padded to one column, so the bar of every line, and the
  counts (git's own right-aligned padding is kept) and `(new)` after it, line
  up; a name longer than the pane less 12 columns is cut with `...` (S141).
- The owner findings, as under Finding kinds below (and the later findings
  count). S111's structured questions show here as `Owner question, not
  blocking: TITLE Recommended: LABEL.`
- With a terminal taller than 24 rows, a blank line sets apart the card's
  blocks: the summary, the findings, the human checks and the line below them
  (S141). At 24 rows, or when the pane is short, they are the first lines to
  go, and they never take room the scrolling body needs: when the body would
  keep fewer than 8 lines (or all of its lines, if fewer), they are left out. When the card leaves no room for the step lines, a dim `+N step lines hidden` line stands in for them (S1876, adj 1178): in the blank row above the card or, with no blank row, at the end of the title's last line, where a title too long for the count is cut with `...` first.
- `Human checks (K of N open)` and one line per `[HUMAN CHECK]` item of the
  slice: `1 [ ] TEXT` open, `2 [x] TEXT` ticked, `3 [~] TEXT (later)` marked
  for later. With no items the line reads `Human checks: none`; if the daemon
  could not read them it reads `Human checks: not read (WHY)`.
- `Approve lands it, then removes its worktree and branch.` (S119): the
  approval is the owner's confirm of the landing and its cleanup (adj 162 and
  adj 152). ork then merges the base branch in if it moved, re-checks, merges
  into the base branch, pushes when the project's `push` setting is on, and
  removes the worktree with `git worktree remove` and the branch with `git
  branch -d`. A landing whose re-check is red returns to this card after one fix
  round (`ork status` then says the approval is a repeat), or stops in Needs
  you with `land blocked: ...` and the worktree kept. A merge conflict pauses
  the run with a one-line reason that names the files and the worktree
  (*proposed*, S238); the owner resolves them there and retries. The pane's
  wrap keeps a `+N more` count on one line, so a reason that lists files and
  ends `+2 more` never leaves `+2` at the end of a line (*proposed*, S707).
  When the pane is short, lines drop in this order: the blank lines between the
  blocks, the later findings, then this line, then each owner finding whole
  (the last first), then the status line (its last wrapped line first), then
  the landing warning (whole), and the human checks last (S141: this line
  goes before an owner finding, so a check
  that wraps at 80x24 does not push the owner's recommendation out; with push
  on, the line that says approval pushes ranks above the owner findings, and
  the owner findings drop first). When the project's `push` setting is on, it reads
  `Approve lands and pushes it, then removes its worktree and branch.` (it wraps
  to two lines at 80x24; the TUI reads the setting from the registry entry);
  with push off it reads `Approve lands it, then removes its worktree and
  branch.`
- The shared hint line lists available card actions: `a approve`, `F fix round`,
  `x stop`, `1-N tick/later`, `v renders`, `f file slice`, then scroll keys
  and `esc close pane`. Actions drop by the priorities above; the card body
  has no key footer.
- Landing check (*proposed*, S217): for a run that will land, the pane reads
  the current main checkout on open and each refresh. If dirty or untracked
  files overlap the slice's changes, it shows
  `Landing will stop: main has uncommitted changes to A, B, C (+2 more).
  Commit, stash or remove them first.` above the hint line. It names up to
  three files. Both names of a rename count. The project's tracking files
  under `.slicer/` are excluded, except `config.json` and
  `relay-roles.json`, because landing handles tracking-only overlap itself.
  Main being detached or on the slice branch shows the landing's branch
  reason instead. This is a warning: `a` still works under its usual human
  check rule. The landing note drops before the warning when space is short.
  A clean checkout or a failed read shows no line. The check detects exact
  path overlap; it does not detect directory-versus-file clashes.
- `Renders: N from the UI pass (round R)` (dim; `, K more not kept` when the
  card dropped files), under the diff line. When the UI pass ran and wrote
  none it reads `Renders: the UI pass (round R) wrote none`. When the renders
  could not be read (`renders_error`, S147) it reads `Renders: the UI pass
  (round R) could not be read: WHY` instead, and when some were listed and
  another could not be read, the count is followed by `, some could not be
  read: WHY`. For a single file WHY reads `NAME (WHY)`, for example
  `b-80x24.txt (permission denied)`. Without a UI pass the card has no such line. *Proposed (S1831):*
  when the diff adds output strings to `internal/cli` source that no render
  shows, the lines below read `No render shows: "TEXT", "TEXT"`, wrapped, in
  the warning style, at most two lines. When the strings need more, a third
  line reads `+N more; see the gate brief`, N the strings left out. It is
  advisory: it pauses nothing.

A digit marks the human check of that number and moves it on: ticked, then
later, then open again. The mark is saved in the run record at once (`run.check`).
With ten or more checks the digits make a number (S141): a digit that no other
digit can make longer marks at once (check 3 of 12), and one that could start a
longer number (1 of 12) waits. While it waits the hint line, which is always in
view, reads `enter mark check 1_; 0-2 longer; esc drop`; the next digit makes
it `12`, or `enter` marks check 1. `esc` drops the number (the pane stays
open), and so does any other key, scroll keys included, and so does the run
leaving the card. A number past the last check says `the slice has no human
check 13`. On a card of nine checks or fewer every digit marks at once, as
before. With ten or more checks the numbers are padded to one width (` 1 [ ]`,
`12 [ ]`), so the brackets and the text line up, and a wrapped check hangs
under its text.
`a` approves only when every check is ticked or marked later. Otherwise the
status line says `Approve needs every human check marked; open: 2, 3 (press the
number)` in the pane, naming the open checks, and `Approve needs every human
check marked; 2 open; enter opens the card` on the Overview row. The daemon
applies one mark at a time, so a digit pressed while an earlier mark is still
pending waits: the status line names the pending mark (`mark of check N is
pending`) and the owner presses again. A mark says what it does in words, while
it runs and when it is done: `marking check 2 done` then `check 2 marked done`,
`marking check 2 for later` then `check 2 marked for later`, and `reopening
check 2` then `check 2 reopened`. When ork approves, it records the marks as a slicer
note on the slice, which replaces the human-check adj records. It writes the
note once: a second approval, after a landing fix round, or after the first
approval's record could not be saved, does not write it again. When the daemon
could not read the checks (`Human checks: not read (WHY)`), `a` approves without
marks and the note says the checks could not be read (S141). From the shell the
same marks are `ork check RUN N [ticked|later|open]` and the fix note is `ork
fix RUN TEXT` (`design.md`, CLI), so `ork approve` works on a slice with human
checks.

`F` (shift-f) opens the fix note. It is a capital because `f` files later
findings on the same card, and `e` keeps its meaning in Waves. The footer shows `Fix note: TEXT` and `enter sends the
note to a fix round; esc back to card`. The field owns every key, including digits and
the action letters. Enter sends the note: an empty note is refused, and the
status line follows the call, which returns when the run rests again. Meanwhile
the run goes through its fix round, the checks and the gate, and its pane shows
the card again on PASS, with the marks it had. A failed call (the round limit,
a stopped run) keeps the note in the field. The status line tells the call in
words, not as a command: `fix note
sent; fix round running` while it runs, then `fix round finished`; a failure
reads `fix note: ERROR`.
`esc` goes back to the card, and a second `esc` closes the pane. The
`Human checks` label is a heading in every case (open, none, not read), and a
check that wraps hangs under its text, which starts at column 6. A run without a
card (a record from before S118) lists `a approve; x stop` in the hint when
those actions are available.
At 80x24 the card's footer keeps one line for the header that names the run
(`Run ID  ITEM  STATE`), so the card gives up lower-priority lines first (the
later and owner findings) before that header goes; the
tree and Overview rows may scroll out of sight.

**Reports** (*proposed*, S176). `p` on an engine run pane opens the newest
role report. Each further `p` moves one report older; after the oldest it
returns to the run. `esc` returns at once. The hint lists `p report` when the
run has a report. It drops just after `ctrl+d/u half page`, so at 80x24 a
running or failed run pane keeps `p report`, `pgup/pgdown line` and
`esc close pane`. Other hints, such as `x stop`, remain when they fit.
In the viewer the hint lists `p next report; s sidebar` and `esc back to run`;
on the oldest report it lists `p back to run` instead of `p next report`.
Ledger panes have no reports. In an answer or fix field, `p` remains text.

The viewer takes the room of the card, findings, tree and Overview rows,
with a dim rule under the run line. Its heading is
`Report N of M: NAME`, with `  ROLE round R` appended only when the file name
does not already hold that role and round. The pane asks `run.report` for the
text each time it moves to a report; run rows carry file names only. The body
shows `Loading NAME ...` until the answer arrives, or
`Could not read NAME: WHY` if it fails; a missing report says
`Could not read NAME: no report NAME`, without the wire code. `p` and `esc`
still work after a failure. Prose lines wrap to the pane width. *Proposed*
(S393): list items with `-`, `*`, `+` or a numbered `.` or `)` marker and a
space keep a hanging indent under their text, including nested items. When
fewer than ten columns remain after the marker, they wrap as prose.
Lines starting with `|` (table rows) keep their columns and are cut with
`...` at the pane edge.

Only `p`, `esc`, the scroll keys (`pgup`/`pgdown` and `ctrl+d`/`ctrl+u`),
`s` and `ctrl+c` act while the viewer shows. `s` hides or shows the sidebar;
`ctrl+c` quits. There is no shell report command. Check logs remain outside
this viewer.

**Renders** (*proposed*, S121; adj #165). `v` on the card opens the viewer on
the first render the UI pass wrote. The order is each view's `VIEW-80x24.txt`,
`VIEW-120x40.txt` and `VIEW-ascii.txt`, the views by name, then any other file
by name. The card holds only each render's name and size; the pane asks the
daemon for the text (`run.render`) when the viewer opens and again for each
render the owner moves to. Until the answer arrives the body reads `Loading
NAME ...`; if the call fails it reads `Could not read NAME: WHY` (for example
`no render NAME for run ID`), and `v` and `esc` still work.

While a render shows, the Overview rows above the pane are gone: the pane has
the whole body, from the rule under the view bar to the rule above the status
line. The pane's first line still names the run (`Run ID  ITEM  STATE`); under
it a dim rule (the theme's horizontal rule, `-` with the ASCII option) sets the
render apart from that line and takes one row of the render's room; the render
fills the rows below the rule, and the footer shows `Render K of N: NAME`.
The hint shows `v next render; s sidebar` and the scroll and close keys. The card's summary,
checks and other keys give way. `v` moves to the next render; on the last one
the hint lists `v back to card` and `esc back to card`, and `v`
returns to the card, where the Overview rows return. If the card
changes while a render shows (a fix round started from another TUI), the pane
shows the card again.

`s` hides or shows the sidebar: a render is not wrapped, so a row wider than
the pane is cut with `...`, and the sidebar takes 20 columns below 100
columns and 28 from 100 columns up. A render taller than the pane scrolls, one line
for each press of `pgup` or `pgdown`, with `+N lines above` and `+N more
lines` markers. A 40-row render does not fit at 80x24 or at 120x40, since the
pane's name line and footer take rows too, so it scrolls at both. While a render shows, no card
key acts except those: the owner cannot mark a check or approve while the
card is hidden. `esc` returns to the card, and a second `esc` closes the pane.
ork draws the text it was given, after dropping control characters again; it
does not render the view itself.

**Finding kinds** (adj #163, `review.finding-kinds`). A reviewer, UI pass or
gate report tags each finding `fix`, `owner` or `later`. In every pane that is
not a question, the footer lists what the report left for the owner. Later
findings read `N later findings; next to file: "TITLE"`. When one can be
filed, the shared hint line offers `f file slice` when it fits, on a
stopped run too, and after a daemon restart for a stopped or committed run; `f` shows the command first:
`slicer add 'TITLE' --discovered-from ITEM`, followed by the note that
ork adds a Why section. When scores were proposed, the note also names
`slicer set`. The final line asks `File this finding as a slice? [y/N]
(Enter is No)`. `y` makes ork add the slice with its Why section, commit it and push it through the publish step, and the status line shows the error when the checkout cannot take the write.
The status line then says `filed as ID`, and the next press offers the
next finding. Filed findings read `Filed as slices: ID` and are not offered
again. An *owner* finding that does not block reads `Owner question, not
blocking: TITLE Recommended: LABEL.`; the slice goes on. Proposed (S137):
`o answer owner finding` opens the first unanswered finding as its structured
question. Answering records it without pausing the run; a decision key also
records the answer in adj when the project has adj (the caller must set
`ADJ_DECIDED_BY`). Otherwise it only records the answer on the finding.
The confirmation names the finding's title. The footer shows all four owner
findings when there are four; with five or more, it shows three and then
`+N more owner findings`. A single remaining finding is shown in full.
Unfiled later and unanswered owner findings appear in the Needs you Findings
group and contribute one each to the counts only until their run is landed,
dismissed or superseded. Those findings remain visible in an open run pane.
Enter on a Ready-to-land row
opens its run pane, where `f` works too. `ork file RUN N` files a later
finding through the daemon. `ork finding RUN N accept|TEXT` answers an owner
finding as `o` does: `accept` records the recommended option and TEXT records a
free-text answer (S733, adj 752). The filing confirmation says ork adds a Why section.
A role's complete proposed importance, urgency and effort scores are applied
after filing; absent scores leave it unscored.
An owner finding marked a blocker pauses the slice as an ordinary structured
question (the question pane above). A fix finding goes to the fix round and
shows nowhere in the pane. `f` and `F fix round` in the key help sit on the line with
approve, stop and retry, in the pane's order. The help has no room for a line
of its own for `F` or for the digits at the standard help height.

A failed call is an error row. A project has one error row per error code.
The parts that failed with that code come first, then the code, then the
tool's message as printed, for example `items, runs: locked: Ledger is busy.`
Different messages under one code are joined with ` / `. An items or inbox
failure sits under Needs you. A runs failure alone sits under Running. Error
rows never count toward the badge (`ui.setup-errors`).

## Questions (all projects)

Questions is the second view, after Overview (`ui.answer-ui`, `ui.view-list`).
Its tab in the view bar shows the number of questions the list holds ("Questions
3"; just "Questions" when there are none) on every view (S149, *proposed*). The
count is drawn in the Badge style (bold, amber in colour), the name keeps the
view bar's styles (S152). When
the bar would not fit the main pane, the count goes so that every tab name stays
whole. The Running entry's two tabs keep the count at 80 columns (S262).
It lists engine runs paused with `pending: question` and open adj records
from every project. Enter on an engine question opens the run detail pane
and its Answer field and optional adj filing toggle. Enter on an adj question
opens record detail, including options and the recommendation. `esc` returns
to the list. The proposed adj answer keys are shared with Decisions below
(S185).

The proposed rows follow registry order. Within a project, engine questions
come first, then adj records in inbox order. Every row names its project.
Names are padded to the widest project name, capped at 20 columns.
Removed projects and unavailable runs are skipped. An unloaded project shows
"~ pending" with "waiting for the first reply". A failed adj inbox call shows its
error code and message. Pending and error rows are display-only and never
take the cursor. An empty list says "No open questions" in dim text.
The "All projects" heading states the scope. A kind column marks engine
rows "? question", adj rows "? decision", pending rows "~ pending", and
errors "! error". The list has no footer: the hint line names `enter open`
(S152).

The proposed row keys (`down`/`j` and `up`/`k`) move the cursor.
In record detail, they scroll; `pgup` and `pgdown` scroll a page.
The list always shows all projects. Sidebar selection, project filtering and
`[`/`]` project keys do not change it. There is no scope toggle.
`a`, `x` and `c` have no action on the list or record detail. `t` opens a
free answer only in an answerable open record's detail.
The engine pane behaves as on Overview. It keeps its answer typing and
submit keys. If the run changes state while the pane is open, its approve,
stop and retry keys follow the run state and the shared hint line.

### Local tool permissions (S356)

A running `claude-local` role can wait for approval of one tool call. Its
run appears under Needs you as `? question` and in the Questions view, and
counts toward the questions total. The run keeps its current state and
round while it waits; it is not paused. Enter opens the same run detail
pane from either view.

The question names the tool and previews its command or file path. For other
inputs, it shows compact input JSON. The title is a preview of at most 120
characters (tool, start of the input with newlines shown as spaces, `...`,
call number). The whole input is in the question's `detail` field, which `ork
status --json` carries and `ork show RUN` prints under `Input:`. *Proposed
(S373, adj 369, 378):* the run pane shows the whole `detail` under the title.
Every token is shown, wrapped at the pane width (the spaces at a wrap point
go), with a tab shown as four spaces. A line of the input that wraps
continues under a 2-space hanging indent; a line at the margin is a new line of
the input. On a short terminal the detail drops whole, after the status, Why
and adj lines (before the status line while an answer is being confirmed) and
before the options. A dim line at the foot of the pane then says `+N detail lines hidden; ork
show RUN`, so a hidden command is never mistaken for a question with none.
A question with no detail shows the title and options only. The Questions list
still shows one line per question. Titles wrap to the
available width and use the pane's existing scrolling and overflow behavior.

The run pane offers `1-2 pick`: Allow or Deny for this call. Picking an option
shows the usual exact-command confirmation; `y` sends it, while `n`, Enter
or Esc cancels the confirmation. Esc from the question closes the pane
without answering. Permission questions have no `t free text` action. After
an answer the status says `answered`; it does not say the role resumed,
because the role and round were already running. The CLI equivalents are
`ork answer RUN allow` and `ork answer RUN deny`.

Before a run exists, Roadmap and Waves show a live permission question in
their pending spec-check sitting. The heading is `Spec check tool permission`,
with the same tool preview, Allow/Deny options, recommendation and reason.
*Proposed (S375, adj 377):* that screen shows the question's whole `detail`
under the title, the same way the run pane does: every token, wrapped at the
pane width, a tab as four spaces, and a wrapped line under a 2-space hanging
indent. A blank line separates the command from the Allow and Deny options.
When the wrapped command does not leave room for the options, the Why line
and the footer, the screen omits the command and shows one dim line
`+N detail lines hidden` (`line` when one line is hidden). It does not name
a run; this screen is before a run exists. The options stay on screen.
Here `1` or `2` sends the answer immediately; `s/esc deny call` denies it.
There is no free-text action. The footer says `The spec check is still
running.` or `Sending permission answer`; while sending, only `ctrl+c quit`
is offered. An answer lets the check continue without marking an item Ready
or recording a spec/adj decision. Its final report supplies that verdict.

## Waves (one project)

The Waves composer is available (S82). Select one project. `tab` and
`shift+tab` reach it between Questions and Roadmap. It loads `wave.suggest`
when opened or the project changes.
The first three suggested waves appear in slicer's order. A dim `N more
waves` line (`1 more wave` for one) offers `[A] show all` (shift-a, as on
Decisions; `a` is Approve and does nothing here); hidden waves cannot be
selected until expanded. With more than three waves, the expanded list ends
with a dim `[A] show first 3` line. Pressing `A` again returns to three waves.
The cursor stays on its item when visible. If its wave becomes hidden, it
moves to the last item of the last visible wave, before any Unplaced items.
Unplaced items remain available. Wave headers are full-width
box-drawing rules with item counts, or hyphens in ASCII mode. Tick, item id, title and
Shares form aligned columns. The dim Shares column contains only the
predecessor id, for example `<A` means shares files with predecessor A;
shared paths stay out of the table. `?` explains the `<` marker.
Unplaced reasons use plain words: `no_files` becomes `no files listed`.
The reason `engine: A` (*proposed*, S218) is ork's own: it marks a slice the
daemon moved out of a wave into a wave of its own, because a wave may hold only
one slice that touches `internal/engine`, `internal/daemon` or `cmd`. It reads
`one engine slice per wave; A goes first`.
Reasons that do not fit beside the title appear on the following lines, dim
and indented to the title column.
Long titles shorten to keep the tick, id and Shares columns visible.

When any visible item has a release target, a dim Target column appears
left of Shares. It reads `v1.2 w2` for a release target and planned wave,
or just `v1.2` without a wave. Items without a target have a blank cell.
Metadata comes from slicer's current list; `pass` is the fallback target.

The cursor bar spans the row's full width, including its Lineup continuation
lines. The single hint line stays above the status line while the body
scrolls; no body footer repeats the keys. A dim cell stays dim across all its columns.

S60 provides the CLI: `ork wave suggest PROJECT` prints the ordered waves
from `slicer plan-parallel`, including reasons, with a second engine slice of
a wave moved into a wave of its own as `(engine: A)` (*proposed*, S218; the
JSON carries the same reason). These are parallel sets, separate from the
owner's planned wave inside a release target. `ork wave start PROJECT --next`
selects the first release target in slicer's list order and that target's
lowest unfinished planned wave. `--release-target T` and `--wave N` override
the choice and require `--next`. ork keeps the first engine-safe parallel set
within the effective cap, prints `suggested:` and `deferred:` lines (the
suggestion names no wave for pass-only data and ends in `none` when nothing
is ready; a started item is deferred as `in flight`), then follows
the usual plan, spec-check and confirmation flow. Nothing ready starts
nothing and exits 1. Status run rows show `release target: v1.2, planned wave 2`
after ork's launched `wave:` id; `--summary` Next rows use `(v1.2, wave 2)`.
The planned wave is slicer's label; the launched wave has ork's `wave-` id.
`ork wave start PROJECT
ITEM...` takes the chosen item ids (`wave.start-input`), plans each item,
runs the spec check and asks its open questions (S116; see design.md, Wave
lifecycle), then asks for confirmation. Every item plans as well specified =
yes and split = no (*proposed*, adj 189); `--well-specified y/n` and
`--split y/n` are optional overrides that apply to every item, and `--yes`
needs neither. One wave
contains one project (`wave.scope`). Its runs share a wave id and respect
the global and project caps. A failed or stopped item leaves the others
running (`wave.failure`). `ork stop WAVE` uses the `wave-` prefix
(`wave.stop-target`) and stops each unfinished member once, including
queued members without tool writes.

*Proposed (S241):* CLI plans label fallback entries, show push and UI skills,
and say whether each slice lists an engine path. Before checking specs, a
multi-item launch prints the pair rule result or refuses two engine slices.
The spec check prints its reading step and ready results. Started waves
print `ITEM RUNID STATE` lines and commands to follow or stop the wave.

The composer uses `wave.suggest` and `wave.overlap` reads from S81 and
`wave.start` with per-item plans (well specified = yes, split = no) and
confirmed plans (`run.launch-wire`).
No launch writes happen before confirmation. Before the spec-check role runs,
ork reads slicer's dependencies for every ticked item. A blocked item refuses
the whole call, for example `S2 waits on S1 "Title" (in this wave, not done);
untick S2, or land S1 first` when both items are ticked. A blocker outside the
wave ends with `land S1 first`. Several names are joined as `A, B and C`. A
blocker shared by several items shows its title the first time only; later
mentions use the id and the reason. A title is shown as it is, in plain double
quotes. Blocker titles are read once per distinct
blocker per call; a failed title read falls back to the id alone. The status
line shows the refusal and keeps the ticks.
The daemon checks again at wave start; a newly blocked item also refuses the
whole call and keeps the ticks. A failed dependency read prevents launch.
The CLI shows the refusal before asking `Start this wave?`. Human refusal
output shows the text alone; JSON output includes code `refused`. Other
errors show their code and message verbatim, including per-item launch errors.

```
Suggested (slicer plan-parallel)
         Items           Target   Shares  Lineup (* edited)
-- Wave 2 ------------------------------------------------------- 2 items
  [x] A  Alpha           v1.2 w2          impl*: claude custom-model high
                                                 +2 fallbacks
                                          rev:   claude opus medium
                                          gate:  claude opus medium
  [x] B  Beta            v1.2 w2          impl:  claude sonnet high
                                          rev:   claude opus medium
                                          gate:  claude opus medium
-- Wave 4 -------------------------------------------------------- 1 item
  [ ] C  Gamma           v1.3     <A
-- Unplaced ------------------------------------------------------ 1 item
  [ ] D  Delta (no files listed)
  ! A and B both touch shared.go
  ! A and B both touch second.go

--------------------------------------------------------------------
  2 ticked, not launched
```

`enter` on a plain row opens a read-only item pane with its full title
and item detail from `item.show`. A shares reason appears as `Shares files
with ID`, followed by the single shared path on an indented line. Spaces
are part of that path; long paths wrap. Other reasons use the same plain words as the table and
remain visible in full.
`up`/`down` and `j`/`k` scroll one line. `pgup`/`pgdown` scroll one
visible page. `esc` returns to the same row. The pane offers no launch or
editing actions.

`space` ticks or unticks the selected item. Ticking asks nothing: it plans the
item at once as well specified = yes and split = no (*proposed*, adj 189,
`launch.well-specified-default`, replacing the ask-on-tick of adj 135), and the
spec check at launch holds an item that is not Ready. Ticking again unticks the
item and drops a plan still pending. The hint stays `enter item; space tick;
l launch` (`space tick item` before S216; see the hint paragraph above), plus `e edit lineup` once the item has a plan and when it
fits (and `w save; L saved`, see Saved waves below), and the status line counts the ticked items. The Lineup column appears
only while at least one item is ticked and fills from the plan (`ui.wave-composer`). It uses
short role labels: impl, rev, ui, gate and arch, padded so the values share one
column. The `ui` row shows only when the plan has a UI pass row (S136); it is
never marked `*`, since the launch edit does not change it. Each role shows its primary entry and a dim `+N fallbacks` line
under the values; `e` keeps the full chain available.
The column fits its longest line, capped at half the pane width. Long
primary entries wrap within the column.
`down`/`j` and `up`/`k` move between items. Unplaced items can also
be ticked.

Two or more ticked items trigger an overlap read. Each shared path gets a
warning; warnings permit launch (`wave.selection`). `l` launches the ticked
items with one y/n confirmation showing `ork wave start PROJECT ID...`.
Enter, n and esc cancel; y submits each item's answers and confirmed plan.
*Proposed (S449, adj 521):* before the spec check, a ticked plan with no check command
opens the wave confirm in refused form. It shows the first such item's plan,
including `check: none`, `refused:`, `fix:` and `start anyway:` lines as on the
Roadmap launch. The bar reads `ork wave start: refused (n or esc closes)`;
the hint drops `y`. Pressing `y` leaves it open and says
`Not started: no check command (see the fix above)`. Enter, n and esc close it.
No spec check or launch starts.
Otherwise `l` first runs the spec check (S116, adj 164) for every ticked item. *Proposed
(S264):* while it runs, the status line reads `spec check: N items, 1m12s; wait
for the confirmation` (one item names its id instead of `N items`). The clock
counts from `l` and moves with the poll tick: `59s`, then `1m00s`, then `1h02m`.
It is elapsed time, not a count of items done, since the daemon runs one role
pass for the whole batch (adj 164). `l` stays refused while the check runs, and
the line goes when the reply comes: the confirmation or the sitting takes its
place. The daemon asks the role only about specs with no check
yet or changed since it, so a ready item is asked again at no cost, and one
whose spec changed is not trusted. *Proposed (S359, adj 401):* the check sends
each ticked item's lineup, and an item the check or its answers carved into
slivers is planned again before the confirmation; its Lineup column adds
`slivers: N` and `y` starts the plan that lists them. A ready item's row says `spec ready` after
its title; an item with open questions says `waits on N spec questions`.

*Proposed (S321):* an item with no slice spec shows
`no slice spec; run slicer promote ID`.

*Proposed (S563):* an item whose Check holds an entry that is not a command
shows its spec-check findings on its row, joined with `; `. The confirmation,
launch status and all-held status repeat the findings, and `l` checks again.
*Proposed (S313):* an item held on an open adj record says `waits on adj N`;
the sitting opens no question for it, and a question whose decided option
no longer fits shows a dim `decided as X on DATE` line under its heading.
Items
with questions open one sitting that replaces the table: the heading `Spec
check: N questions for ID, ID` in dim text, then each question in turn as
`[ID n/of] Title` in the Heading style with its numbered options
(`(recommended)` marks the recommended one),
a dim `Why N: reason` and the decision key when it has one, a blank line, and
a dim `K of N answered` line. `1`-`N` picks an option, `t` types a free answer
(`enter` submits it, `esc` goes back to the options), and `s` or `esc` skips
the rest of the sitting. When an item's last question is answered, ork
appends the answers to its Implement section, keeps them for the item's run,
and the item counts as ready, unless the carve after the answers is blocked, in which case the answers stay saved and the item is held with the carve error on its row and in the prompt. The saved answers survive a daemon restart
until run start or a spec change. Spec checks and answer writes use separate
connections so their waits do not block other sitting requests. Any shared
`Owner needed` text from the report is kept in the sitting and the Waves
list. *Proposed (S264):* the text has no code fence lines and is empty when
its first non-blank line says `none`, so a role's prose after a `none` is not
shown (the saved report keeps it). The Waves list shows only its first line,
clipped to the pane, followed by ` (+N more lines)` when there are more; the
sitting shows the whole text. The Roadmap launch uses the same sitting for its selected slice (S184).
A question with a decision key is also filed in adj when the project has adj,
an owner is known (`ADJ_DECIDED_BY`, else the registry's `owner`, S314,
*proposed*) and `file_answers` is not off; only an option picked with `1`-`N`
is filed, not a typed answer. The status line says why not otherwise, once for
the item (`no owner set; run ork settings set --owner NAME ...`). When the
sitting ends, the confirmation below covers the ready items only, and says
which items it leaves out after the command, for
example `ork wave start P A? [y/N] (Enter is No)  B waits on 2 spec questions`
(the part after the command is not run). A held item stays ticked with `waits
on N spec questions` on its row, the launch status repeats that note, and
while a ticked item has answerable questions the hint reads `l answer spec
questions` instead of `l launch`. Pressing `l` again checks the ticked
items again and reopens the sitting. *Proposed (S313):* adj holds keep
`l launch` to recheck; the confirmation, launch status and all-held status
repeat each item's `waits on adj N` note. Lookup-failure notices from all
checked items appear together in the status. *Proposed (S321):* for an item
with no slice spec, the confirmation, launch status and all-held status repeat
`ID: no slice spec; run slicer promote ID`. No sitting opens for it, and its
hint stays `l launch`.
A check error shows its code and message
and leaves the ticks alone. A check automatically retries once if HEAD moves
or the checkout changes outside the check. If the report has a shape error, or
the role's commands were denied and it gave no valid report, the check gives
the role its error once in the same session instead (S266, S2174, *proposed*);
with no session to resume, a shape
error starts over once as before. A second failure names the slices and says
that checking again is safe.
At 80x24, spec notes share the rows beside the lineup so the overlap warnings
stay visible. `wave start --json` includes `held` item IDs when ready peers
start; the CLI files keyed answers in adj only when the registry enables adj
for that project.

Until launch the composer says `N ticked, not launched`
(not shown in the lineup editor). After admission it says `launched S78 as
RUN; enter opens it` for one item, or `launched N items; enter on a running
row opens its run`. A launched row stays dim, shows `[>]` instead of the tick
box and `running RUN` after the title (on its own dim line when it does not
fit), and cannot be ticked again. Its hint reads `enter open run`, and
`enter` selects the run in Overview, including when the run first appears
in the next refresh.

*Proposed (S262).* When the daemon accepts the launch, at least one item
launched, no item failed and none waits on spec questions, ork moves to the
Running entry with the first launched run (in the reply's order) selected, once
a snapshot shows it; the launch text stays on the status line. A launch with an
item error, one that holds an item for spec questions (its questions are
answered on this screen, and leaving drops the composer with its ticks), a
failed call, and a reply that arrives after the owner left the screen stay
where they are. The way back is the project's digit or `]`, then `tab` to Waves;
the composer reloads from the daemon.
Every ticked item must have a successful plan before launch. One failed
plan prevents launching the chosen set; the owner can untick it. The
wave.plan-failure decision remains open (adj 146).

### Saved waves (S216, *proposed*)

A saved wave is a name and the item ids of one project, kept by the daemon
(`wave.define`, `wave.list`; see design.md and state.md, `waves.json`). The
screen saves the ticked set under a name and loads a saved wave back into the
table. It adds no launch path: a loaded set launches with `l` like a hand-ticked
one, so the spec check, the overlap warnings, the engine-conflict mark and the
confirmation all run. The wave name is not shown on the screen (owner,
2026-11-10, NW-Q9); the run records carry it as `wave_name` (`ork status --json`).

`w` saves and `L` lists (owner, 2026-11-10, NW-Q7). Both are for one project's
Waves tab only: the combined Running entry has no Waves tab, so neither key acts
there. They need a daemon connection and a loaded plan; `w` also needs at least
one ticked item, and every ticked item must have its plan. Both are refused while
a plan, a spec check or a start is in flight. With no daemon the status line says
`No daemon connection; action unavailable` and the hint omits them.

**Save.** `w` opens a one-line name input in the status area, under `Save wave
A, B as:`, which lists the ticked ids in table order. `enter` sends `wave.define`
with the project, the name and those ids; `esc` cancels and sends nothing. On
success the status line reads `saved NAME: A, B`, the input closes and the ticks
stay. The daemon's refusal (a bad name, an unknown item) shows verbatim on the
status line and the input stays open with the name for another try. A name that is
already saved is refused by the daemon unless it is replaced (NW-Q3), so the
screen asks `Replace NAME? [y/N] (Enter is No)`: `y` sends the call again with
replace, and `n`, `enter` or `esc` returns to the name input (other keys do
nothing). The hint is `enter save; esc
cancel` (`enter` once the name is not blank), then `y replace; n cancel` for the
question.

**Saved list.** `L` calls `wave.list` for the project and replaces the table
body, as the item pane does. Each saved wave is one block: a rule with its name
and item count, then a row for each member with its id, its status and its title.
Statuses come from slicer on every call. A member that a start leaves out (`done`,
`retired`, `missing`, or `unknown` when slicer could not be read) is dim. A project
with no saved wave reads `No saved waves for PROJECT; w saves the ticked items`.
`up`/`down` and `j`/`k` move between waves, `enter` loads the wave under the
cursor, `esc` returns to the table. The hint is `enter load; up/down wave; esc
close list`. Removing a saved wave is not on the screen: use `ork wave rm`.

```
Saved waves of ork  (esc returns)
-- pair-a ------------------------------------------ 3 items
  A  open     Alpha
  B  done     Beta
  X  missing
-- solo --------------------------------------------- 1 item
  C  open     Gamma
```

**Load** (owner, 2026-11-10, NW-Q8 option a). `enter` ticks the saved wave's
startable members (those `wave.list` does not report as done, retired, missing or
unknown, the same rule as `ork wave start NAME`) that are rows of the table,
including Unplaced rows and rows in waves past the third (the table then shows
all waves). They are ticked in table order and planned one after another, as
`space` plans a ticked item; an item already ticked keeps its plan, and a load
never unticks anything. The status line names what was left out, for example
`loaded pair-a: ticked A, C, D; skipped B (done)`. A startable member that is not
a row of the table is named with the reason slicer's suggestion gives and is not
ticked: `E (blocked, waiting on C)`, `F (held: needs-owner)`, `G (unspecified:
missing files)`, or `H (not in slicer's suggestion)`. The CLI starts such members
anyway, so the screen and the CLI differ here. A load never launches.

**Launch by name.** `l` sends the wave name on `wave.start` only when the
launched items are exactly the loaded wave's startable members. Unticking a
member, ticking another, a member the table lacks, or an item held for spec
questions all send the items with no name, as a hand-ticked set does.

`e` edits the selected ticked item after its plan is ready (S83).
The Roadmap launch confirmation uses the same editor with `e` (S166).
The editor starts from that item's plan: implementer, reviewer and architect
(and, for a split plan, the part chain after them; the implementer row is
then the lead's), then budget minutes and tokens. The architect shows `off` when absent.
The editor has no gate field. A reviewer override replaces the gate chain, and an unedited plan keeps the matrix Gate chain.
When the plan has a `ui` entry (the matrix's UI pass rows, in `ui_pass_rows`
order or rule order), a line below the architect lists its chain for
information: the UI pass runs beside the reviewer
only on a slice that touches the UI (`roles.ui-pass`, adj #165), has no field,
and the cursor skips it.
`up`/`down`, `tab` and `shift+tab` move between rows.
`left` and `right` cycle the role's chain already in
`RunPlan.Lineup[role]`: primary first, then alternatives. Until S49, the
daemon plan has one row per role, so left and right have no effect; use
`c` to change a role. The TUI adds no matrix read.
`c` opens vendor, model and effort fields for a custom primary entry.
On the architect row, `c` adds an absent architect and `d` drops its whole
chain. A dropped architect shows `architect*: off` without cycle arrows or
an alternatives label. Saving sends an empty architect override to drop it.
`tab` and `shift+tab` switch fields; `enter` uses the custom entry; `esc`
steps back to the rows and drops the entry (S190, *proposed*). In the custom
fields the hint reads `tab/shift+tab field; enter use entry; esc back`.
Cycling moves the chosen row to the front; the rest keep their order.
Custom entry replaces the primary; fallback entries cannot be edited here.
Budget fields accept whole numbers of zero or more; zero uses the project
default, following the daemon's budget semantics. On a budget row the hint
reads `up/down/tab row; type a whole number; enter save and replan; esc
discard`; at 80 and 100 columns `up/down/tab row` goes first and the line reads
`type a whole number; enter save and replan; esc discard` (S152).
`enter` saves and replans; unchanged values do not call Plan.
Launch waits for the replan. Errors show verbatim and keep the old plan
and overrides. `esc` on the rows discards the editor's changes; in the custom
fields it steps back to the rows first, and a second `esc` discards. The
focused role, stop and budget rows are drawn as a bar; the budget field's
cursor is the inverse of the bar (S190, *proposed*).
The editor marks roles whose chains differ from its starting plan with `*`.
The Waves Lineup column marks overridden roles with `*` and shows a dropped
architect as `arch*: off`. At narrow widths, the drop hint disappears before
`enter save and replan`. When budgets are
overridden, it shows the effective budgets as `budgets*: MIN min, TOKENS tokens`;
a zero override shows the project default.
Edits apply to that run only and travel with that item's confirmed plan;
the matrix is unchanged (`ui.lineup-editor`, `lineup.override-scope`).

```
Edit lineup: A  Alpha
  Run only; a reviewer edit also sets the gate.
  > implementer: claude sonnet high (no alternatives)
    reviewer: claude opus medium
    architect: off
    ui: claude opus medium (UI slices only; from the matrix)
    stop: land
    Budget minutes: 45
    Budget tokens: 9000
  Zero budget uses the project default.
```

The run tree (S55) appears in the Overview detail pane. The wave charts and
animations below remain proposed work for S07.

Each running slice expands to its roles:

```
s374  review  round 1  23m  41k tok  $0.62   [■■■■■□□□] ▁▃▅▇▅
  implementer  claude sonnet high   done     +142 -12  tests 2621 ok
  checks       go test / slicer     green    58s
  reviewer     claude opus medium   running  ⠹ reading diff
  └ tail: "Checking rollback path in affected.py:88 ..."
```

The detail pane shows ledger steps under their parent, with the orchestrator
at the root (`ui.run-tree`). Unknown parents appear at the root. Cycles visit
each step once. An engine run uses its linked ledger tree when available;
otherwise its recorded role rounds appear flat under the run, except the parts
of a split run (below). The two sources are never combined.

*Proposed (S61):* a split run's parts show under the lead. The ledger records
the lead and each part as an `implementer` step, a part's with the lead's step
as its parent, so a linked tree nests the parts under the lead. Each part's node
says `part ID` in the role column in place of the role (read from the engine's
role record by step id), so a clipped row still names its part. Without a
ledger, the role records give the same nesting: a part's record names its id,
and its node sits under the lead's record of the same round. A fallback note
(`fell back from`, `out of credits, fell back to`) describes the attempts of one
part only, and the out-of-credits note names the part.
The launch confirm and `ork run` show the lead (the implementer's chain) and the
part chain as `lead:` and `part:` rows when the plan is a split, with `split:
yes` on the TUI confirm; the second entry of a chain is marked `(fallback)`.
The confirm's `s` key flips split and plans again (`esc` during the new plan keeps
the plan on screen); turning split off drops a `part` override. The lineup
editor of a split plan has a `part` row after the architect, and its
implementer row reads `lead`.

Each node shows `glyph role phase elapsed  vendor model effort` in that order.
Role and phase columns use text widths to align the phase and elapsed time,
with padding capped to fit deep nodes. Engine role nodes add `round N` on the
same line. A UI pass is recorded under its own `ui` ledger role. In a linked
engine tree it shows `round N`, read from the engine's role record by step id,
and does not count toward the reviewer's `xN`. Only the `ui` node shows a round
in a linked tree. A ledger run without an engine record also names the step
`ui`. A `start` step has an ASCII spinner (`| / - \`) and uses the heading
style (bold cyan in colour, bold in mono). A `done` step has `+` and is dim
(grey in colour, faint in mono). A `fail` step has `!` and uses the error style
(bold red in colour, bold in mono). A `wait` step uses the Needs-you glyph
`?` and the warning style, with `waiting on owner` or `waiting on approval`.
It is static and shows no elapsed time; the earlier time before the wait is
not a waiting duration. Other phases use a neutral `.` and retain
their raw text in plain style. ork's own orchestrator step, the one with agent
`ork`, reads `. ork engine` (`start`) or `+ ork engine` (`done`), dim, with no
vendor, model, effort, phase word or elapsed time, and no task line: ork runs
that step, and its age is the relay's, not a role's. A `wait` or `fail` step
keeps its glyph and style and adds the phase word. An orchestrator step with
another agent keeps its text (S267, *proposed*). An engine role that fell back
to another entry shows, dim after its text, `fell back from codex sol high`:
the entry the role skipped, the last one only. It shows when the record before
it for the same role failed on a different entry, and not for a retry on the
same entry. It follows the text on the same line when it fits there; in a
narrower pane it takes its own dim line under the node, indented like the task
line, so the skipped entry is always named (S267, *proposed*). An attempt that
ended `out_of_credits`, with a later attempt of the same role in the same round
on another entry, is an expected fallback, not a failure (S333, adj 284): it is
one dim note in place of the `fail` line, `* codex out of credits, fell back to
claude sonnet high`, clipped to the pane width (the mark is `*`, which no step
state uses; `.` is a queued step), and the attempt that follows it
has no `fell back from` cue, since the note names it. An attempt that failed any
other way (error, unclassified), or an `out_of_credits` attempt that nothing
followed, stays a red `fail` line. An unfinished engine role in a stopped, paused
or committed run uses that state word and the neutral glyph.
Elapsed time advances from the injected clock for running steps and stops at
`updated_at` for finished steps. A `done` step shows no task line. For every
other phase, task text is dim, clipped to the pane width, and starts four
columns past its node's glyph. A task that is only the engine's `ID role` label
(`S298 implementer`) has no task line: the node names the role already (S333).
The run header uses the
row title style (bold), not the section heading's colour (S106).

S07 adds a stage bar, a pulsing running cell and an activity sparkline.
S99 adds live assistant output and usage (see below). Worktree diff stats,
test counts and a wave timeline remain future role detail. The activity series counts vendor stream
events, not tokens. There is no bell or budget bar in S07.

The actions are approve, stop, answer, retry on another vendor, and open
the worktree path. Relays started outside ork appear with a "started
elsewhere" marker and no actions (`dash.external-runs`).

## Roadmap (one project)

Goals head the screen. The queue follows `slicer list` order and shows each
item's id and short title (or title), with size and effort combined as `S1`
in a right-aligned column. A dim `·` marks ready items (`*` in ASCII mode). On the cursor row the
marker shares the row's uninterrupted reverse style. Missing size and
effort show as `--`. The heading carries the counts, for example
`Roadmap  33 ready of 41, all open`; mixed statuses replace `all open` with
`N open, M parked, K other`, omitting parked and other when their counts are zero.
The selected slice opens in a detail pane. Readiness
comes from status and dependencies only. An item is ready when `slicer deps` includes it, its status
is open and it has a slice. No claim is shown (record 140, `roadmap.readiness`,
decided 2026-10-21). The data comes from
`slicer list --json --lean`, `slicer show ID --json --lean` and
`slicer goals --json`, plus `slicer deps --json --lean`.
A Goals error keeps the list. A Deps error makes readiness unknown (`?`).
`enter` loads the selected item's spec and shows pending until it arrives.
The detail wraps and clips to the pane. `esc` returns to the list.
On the first row, `pgup` and `up`/`k` scroll hidden Goals into view by a page
and by a line; `home`/`g` scrolls to the top. `down`/`j`, `pgdown`, `G`/`end`,
`{` and `}` move the cursor as usual and return the window to it (adj 578, 582).
While the Goals are lifted, the `+N more lines` marker names the selected row
(`cursor: S90`) and `enter` opens that row (adj 589).
Each run of items with the same pass sits under a dim heading line with the
pass and the run's size, for example `v1.0 (24)` (S162, owner decision
2026-10-27). Items with no pass fall under `No pass (N)`. Slicer lists a pass
together; a pass that comes back after another pass starts a new run with its
own heading and count, so `{` and `}` land on exactly the headings drawn. The
headings are not rows: the cursor skips them and lands on the first item under
one.
On "Needs you", select a project to see its roadmap.
`l` opens a ready list when a project is selected and no item detail is open.
It lists only open items with a slice included by `slicer deps`, in slicer
list order. Each row shows id, short title (or title), size and effort.
There is no claim check (record 140). A Deps error leaves nothing launchable.
An empty list says "No ready slices". Without a daemon, launch says
"No daemon connection; action unavailable". Up/down and j/k move through
the list. `enter` picks a slice; `esc` cancels.

Launch asks nothing before the plan (*proposed*, adj 189,
`launch.well-specified-default`): `enter` on a slice plans it as well
specified = yes and split = no. The TUI calls `run.plan` and shows
"pending: run.plan".
After the plan, it calls `spec.check` for the selected slice and shows
`spec check: ID, 1m12s; wait for the confirmation` (*proposed*, S264; the clock
counts from the plan reply and moves with the poll tick) in the launch body
only, with an empty status line, before confirmation (S184). A ready slice proceeds to confirmation. *Proposed
(S359, adj 401):* the check and the answers carry the slice's lineup, so a local
implementer's slice above size S is carved into slivers by the check (see
design.md, Carving for a local implementer). The TUI then calls `run.plan` again
and confirms the plan that lists them: after `branch:` it shows one wrapped
line, `slivers: N, one landing of ID: ID, ID, ...`, so a long chain does not
push the roles and the warnings out of the pane, and `y` starts the whole chain. A lineup edit that makes the implementer local runs the
check once more, to carve. Questions
open the same sitting as Waves: `1`-`N` picks an option, `t` types an answer
and `enter` submits it. The last answer is
recorded with `spec.answer` before confirmation. `s` or `esc` skips the rest
(`esc` in an option's free-text field first returns to the options). A slice
with open questions closes the launch with `ITEM waits on N spec questions;
l starts the launch again`; nothing starts (`l` runs the whole flow again,
S190, *proposed*).

*Proposed (S321):* an item with no slice spec closes the launch with
`ITEM: no slice spec; run slicer promote ITEM; l starts the launch again`.

*Proposed (S563):* a slice held by Check-command findings closes the launch
with `ITEM: FINDINGS; edit Check, then l starts the launch again`; edit the
slice's Check section before pressing `l` to check again. When the answers were recorded but the carve was blocked, the error comes first, then `ITEM: answers saved; l starts the launch again`. When the write of
the answers failed, the error comes first,
then `ITEM: answers not saved; l starts the launch again`. If the launch was
closed while the write ran and the write fails, the status reads `ITEM: ` and
the error. A replan that returns no plan keeps the confirmation of the plan the
owner was looking at, with the status `No run plan returned`. A check error,
including a blocked-item
refusal, closes the launch and uses the same `actionError` text as Waves
and plan errors. Refusals show the message without a `refused:` prefix;
other errors keep their code, for example `internal: Exact CHECK failure.`
There is no key to skip a failed check. An unchanged spec uses the daemon's
cache; a changed spec runs the check again.
The plan summary shows project, item, worktree, branch and check command.
*Proposed (S285):* a project with a round check command adds `round check: CMD`
under the `check:` line.
When budgets are overridden, it adds `budgets: N min, N tokens` with the
effective values; zero uses the project default. The lineup rows show
implementer, reviewer, ui (when the plan has a UI pass row, S136), architect
(when present) and gate lineup entries as vendor, model and effort, with each
role's permissions. *Proposed (S245):* an entry whose model was resolved from
`FAMILY@latest` (its `requested` is set) shows `latest (resolves to MODEL)` in
place of the model, for example `implementer: codex latest (resolves to
gpt-6.2-sol) medium`; the lineup editor's rows, fallbacks and UI pass row, and
`ork run` print the same label, and a pinned model prints its name. The narrow
Waves lineup column shows the compact `MODEL (latest)` instead, for example
`impl:  codex gpt-6.2-sol (latest) medium` (adj 273). The run tree and the Overview rows show the role's
recorded model, the resolved name, and are unchanged. When the plan has a `note` (the rules call failed, S159,
*proposed*), a `note: TEXT` line in the warning colour (plain in mono) follows the role rows, wrapped to the
pane; `ork run` prints the same rows in its plan text, in the same order, and
the same `note: TEXT` line after them. *Proposed* (S265): a plan with an
empty check command shows `check: none`, and a plan with setup `warnings`
(`engine.SetupWarnings`) shows a `warning: TEXT` line for each in the warning
colour, wrapped to the pane, after the role rows and before the note (`ork run`
prints the same lines). *Proposed (S348, adj 480):* a missing merge drivers
warning (`merge drivers missing: NAME (fix: ...)`, or `merge drivers: ERR`)
shows by the check line, not after the roles, where a plan with ui and
architect rows clips it at 80x24, and is said once; `ork run` and `ork wave
start` print every warning in their plan text. With no check command the daemon refuses the start
(adj 191), so the confirm shows, in the warning colour (plain in mono) just
under the `check: none` line, `refused: PROJECT has no check command, so only
slicer check would run.`, `fix: ork projects set PROJECT --check CMD` and
`start anyway: ork run PROJECT ITEM --allow-no-check`; the plan's own no-check
warning is not repeated. The confirmation bar offers no start: it reads `ork run
PROJECT ITEM: refused (n or esc closes)` and the hint line drops `y run` and
keeps `n cancel`. `y` still starts nothing, leaves the confirm open and sets the
status `Not started: no check command (see the fix above)`; `n`, Enter and Esc
cancel as before. The TUI has no flag for starting anyway. The confirmation bar shows
`ork run PROJECT ITEM? [y/N] (Enter is No)`. The displayed command omits the
two answers. `y` or `Y` calls `run.start` with those answers and the displayed
plan as Expected, including any lineup, budget and stop-point overrides.
*Proposed (S449):* up and down scroll the launch confirmation's plan, including warnings
and the note clipped at 80x24. Each press moves the view by one line, from the
top of the plan to the last full window, and the plan has no cursor line. The
confirmation stays open while scrolling; `y` still starts a plan with a check
command. The refused Waves confirmation does not scroll.

The shared lineup editor has a `stop` row between the roles and budgets (*proposed*,
S177). Left/right cycles `land` and `commit`; saving replans the item with
that choice. Both Waves and the Roadmap launch use this editor. Waves shows
`stop*: commit` (or `stop*: land`) only when the item has an explicit edit.
The Roadmap confirmation shows `stop: after landing` or
`stop: after commit (you land it)` and Start carries the confirmed choice.
There is no project default; the choice applies only to that run.
*Proposed (S245):* the editor's `c` custom fields start from the text that was
asked for: for a `latest (resolves to MODEL)` row the model field holds the
requested `FAMILY@latest` text, not the resolved name, so saving the field
unchanged asks the daemon for the latest again. A pinned row starts from its
model, as before.

At confirmation, `e` opens the shared lineup editor seeded from the displayed plan. `esc`
discards edits and returns to the same confirmation without planning.
Saving changed values shows `pending: run.plan`, then the new confirmation
without repeating the spec check; unchanged values return without a daemon
call. After an edit the status line adds dim `lineup edited` after the
unchanged command. A failed replan shows its error verbatim and restores the
prior plan and overrides; `y` can still
start that plan. The confirmation hint offers `e edit lineup`; it drops with
`y` and `n` at narrow widths. At confirmation, Enter, n, N and Esc cancel.
Esc during the first pending plan cancels the launch. During a pending edited
replan, the hint reads `esc back`: Esc cancels only that replan and returns
to the previous confirmation with its previous params. A late reply from the
cancelled replan is ignored, including while a newer replan is pending.
Changing project or view drops the launch, and late plan or spec-check replies
do not restore it. Once Start is sent, Esc and navigation close the launch
without cancelling Start. The status stays `ork run PROJECT ITEM: pending`.
Pressing `l` for that project says `ork run PROJECT ITEM is pending` until
the reply. Success refreshes the project, even after leaving the Roadmap or
project. *Proposed (S262):* when the owner is still on that project's Roadmap,
success moves to the Running entry with the new run selected, once a snapshot
shows it, and the status reads `launched ITEM as RUN; enter opens it`. After
the owner left, success shows `ork run PROJECT ITEM: done` and moves nothing.
Plan and Start errors show their code and message verbatim, and stay on the
Roadmap. A failed Start is not retried.

`m` opens the project's role matrix in a pane (S168, owner decision
2026-10-29; the pane shows the matrix, and the keys described below edit it),
in place of the list, with the heading `Role matrix  (esc returns)`
and `pending: roles.matrix` until the `roles.matrix` reply arrives. The pane
shows a short `## ork` section first, with one line per row (`- r3 implementer:
used as claude`), then a blank line and slicer's matrix text as
`slicer relay-roles show` prints it, which starts with slicer's own heading
(the owner chose this order for the pane on 2026-10-29; the command prints
slicer's text first). A wrapped line hangs two spaces under its first line, so
each table row and each rule bullet stands out. The words after the colon are
dim; a row that ork skips is in the warning colour (bold in mono). They say
what ork does with the row:
`used as claude` or `used as codex` (a row maps to an adapter by its agent,
adj 155), `UI pass row, ...` and `Spec check row, ...` for the reviewer
rows that a rule names (u10, u11, u12) or that the project's
`spec_check_rows` or `ui_pass_rows` lists (S258, S344), and `Spec draft row,
...` (S2229, adj 1484) for reviewer rows that only a `Spec draft row (rNN)`
rule names,
`skipped: no adapter for AGENT`,
`used as claude`, `used as codex` or `used as grok` for a Gate row, or
`skipped: no adapter for AGENT` when that row's agent has none, `not run by
ork` for an Orchestrator row (ork is the orchestrator), and `not used: ork has
no role ROLE` for any other role in the matrix. `j`/`k`, `pgup`/`pgdown`,
`g`/`G` (`home`/`end`) and `ctrl+d`/`ctrl+u` scroll the pane, `esc` closes it,
and the five edit keys below act in it once the matrix has loaded; no other key
acts in it. The key is offered on the hint line and in `?` on the Roadmap only,
when a project is selected and no pane is open; with no daemon it says "No
daemon connection; action unavailable". On a narrow hint line `- remove
project`, `+ add project`, `n new slice` and `O slicer tui` drop first, then
`N note` on its own tier. S67's 2026-11-01 higher-priority hint note keeps
Roadmap edits visible at 100 columns. There `tab views` drops before
`J/K move`, `P park` and `m matrix`; the tab bar still names the views.
With the daemon connected and an editable list, the 100x30 line is
`enter open; l launch; P park; J/K move; m matrix; q quit; ? help`.
`N note` stays dropped on this line.
Below 100 columns the edit hints drop first, preserving the 80x24 line:
`enter open; l launch; m matrix; tab views; q quit; ? help`. The matrix is
slicer's: ork reads it through `slicer relay-roles show --json`, changes it
only through the `slicer relay-roles` command the owner confirms (below), and
never opens `.slicer` files (`docs/boundaries.md`). The same text is
`ork roles matrix PROJECT`.

*Proposed* (S226, TUI half of S173; the owner chose a form of typed-id lines on
2026-11-11, and the five keys are the defaults of the S173 spec): the pane edits the matrix with five keys, once
the `roles.matrix` reply has loaded and the Live connection offers `matrix.edit`.
`e` changes a row, `n` adds a row, `d` removes a row, `m` moves a row and `r`
edits the text of a rule. Each key opens a form in the status area, one line
for each input. A row or rule is chosen by typing its id, as the pane has no
row cursor.

- `e` asks the row id, then agent, vendor, model, reasoning and note. When the
  typed id is a row, its current value shows dim beside each line (`now:
  gpt-6.1-sol`).
- `n` asks the role (required), then the same five lines.
- `d` asks the row id.
- `m` asks the row id and the row to place it before; an empty answer moves it
  last.
- `r` asks the rule id and the new text. Moving to the text line fills it with
  the rule's current text when the owner has not typed there yet.

`tab` and `shift+tab` move between lines, round the ends. `enter` moves to the
next line, and on the last line sends the form; `ctrl+s` sends it from any line.
An empty line means unchanged for `e`; clearing a field, and the row's
conditions (size, effort, importance, urgency, well-specified, split, sliver),
stay in `slicer relay-roles`. Paste never sends the form. `esc` cancels the
form, then closes the pane as before; `ctrl+c` quits. The form is checked against
the loaded rows and rules before any call: `no row r99`, `no rule u99`, `Role
must not be empty`, `Rule text must not be empty` and `Nothing to change` show in
the status, and the cursor goes to the line at fault.

Sending the form calls `matrix.edit` with `preview: true`. The status area then
shows the confirm in place of the form: `Run: <command>` (the daemon's exact
`slicer relay-roles ...` line), the daemon's warning in the warning colour
(bold in mono) when there is one (an agent that ork has no adapter for: a plan
skips the row; the edit can still be confirmed), and `[y/N] (Enter is No)`. `y`
calls `matrix.edit` again, without `preview`, and reads `roles.matrix` again;
the pane keeps its scroll offset. `n`, `enter` and `esc` cancel and make no run
call. While a call is out only `esc` and `ctrl+c` act. A reply to a closed
preview changes nothing. `esc` while a run is out closes the form, but slicer
may still apply the edit (owner, adj 275): the status says `Closed; the matrix
reloads when the edit ends`, and the run's reply then shows `Edited r5
(uncommitted)` and reloads the matrix, or shows slicer's refusal. Slicer's
refusal shows verbatim (code and
message) in the status and the form stays open for a change. After success the
status reads `Edited r5 (uncommitted)` (`Added`, `Removed` and `Moved` for the
other keys): the change is left uncommitted in the project, as the owner
decided on 2026-10-29. With no daemon the keys say `No daemon connection;
action unavailable`; a Live connection without `matrix.edit` says `Matrix
editing unavailable`; before the matrix has loaded they say `Matrix not loaded;
editing unavailable`; while the matrix reloads after an edit, `Matrix reloading;
editing unavailable`. In the pane `r` edits a rule and does not refresh the
project, and `?` leaves `r refresh now` out there.

While the pane is open the hint line offers `e/n/d/m/r edit` between the page
and line fields; it drops before the line field, and so is absent at 80
columns, where the line stays `pgup/pgdown page; j/k line; q quit; esc close; ?
help`. In the form it offers `tab/shift+tab line; enter next; ctrl+s review; esc
cancel` (`enter review` on the last line, and in the one-line form of `d`, with
no `tab/shift+tab`), and in the confirm `y run; n cancel`. `?` lists the five keys on a line of its
own while the pane is open.

`O` opens `slicer tui --root PROJECT_PATH` from the Roadmap (S69;
`ui.slicer-tui`, key confirmed by the owner on 2026-10-31). Bubble Tea's
`ExecProcess` hands over the terminal and resumes ork when slicer's TUI
exits. Slicer's TUI edits slicer's files itself; ork writes none of them
([boundaries.md](boundaries.md)). This action needs no daemon. On return,
ork re-reads that project, requesting a daemon refresh first when connected,
so the Roadmap, counts and readiness show the edits. After the refreshed
project arrives, the cursor follows the item selected when `O` was pressed.
If that item is gone, ork keeps the old row index clamped to the new list.
Restoration waits for a project read started after slicer's TUI exits. If a
read was already in flight, ork skips its reply for restoration and follows
it with a new read, requesting a daemon refresh when connected. An item-list
error drops the restore. Moving the cursor before the refreshed list arrives
also drops it, leaving the owner's selection alone. Returning while another
project is active leaves that project's cursor alone.
A failed exit shows `slicer tui: ERROR` on the status line and still
re-reads the project.

*Proposed:* `O` is refused outside the Roadmap, without a selected project,
with help open, or with an unloaded, unavailable or uninitialized project.
The matrix pane blocks it silently. An open item pane says
`Close the pane to open slicer tui` (owner, 2026-10-31). A missing slicer
binary shows `slicer tui: slicer not found on PATH` on the status line
without leaving ork (using the configured binary name). Other lookup errors
keep their original text. The hint offers `O slicer tui` only when the action
can run. It leads the Roadmap hint, before filing, notes and the row actions
(`enter open`, `l launch`), as decided in adj 440. The other entries keep
their order.
When notes and filing are unavailable, the 80x24 empty-list hint is
`O slicer tui; l launch; m matrix; tab views; q quit; ? help`.
Without a daemon, the 100x30 Roadmap hint is
`O slicer tui; enter open; tab views; + add project; q quit; ? help`.
`O slicer tui` drops with `+ add project` and `n new slice`, before `N note`.
At 100x30 Roadmap help groups `O slicer tui` with
`P park/unpark; J/K move item down/up` on one line. At 80x24 `O slicer tui`
shares the launch, matrix, note and new-slice line; the edit keys have their
own line. Help keeps full labels and breaks between hints at `; ` first,
packing as many complete hints as fit. Continuations hang two spaces. A hint
that is too wide wraps between words; prose notes also wrap between words.
The expand-all hint shares the group-navigation line so Overview help fits
at 100x30.
Roadmap help keeps `e edit lineup (Waves, launch)`, since `e` edits the
lineup on the launch confirmation. It omits the Running-only space keys.
When help does not fit, up/down (or j/k) scroll one line and pgup/pgdown
scroll a page without skipping lines in either direction. These keys also
scroll help on the Welcome screen. Dim `+N lines above` and `+N more lines`
markers count the hidden lines. Every help line can be reached at 80x24 without moving the row
cursor. Help starts at the top each time it opens. The hint names the scroll
keys only when the help does not fit, followed by `? or esc close help; q quit`.
While the help overflows, `q quit` is the first hint to go, and the scroll hint
takes the longest of three forms that fits beside `? or esc close help`:
`up/down pgup/pgdown scroll`, then `pgup/pgdown scroll`, then `pgup/pgdown`
alone (S535, owner 2026-11-25, `ui.help-narrow-hint`). Where not even the last
form fits, only `? or esc close help` shows: `q quit` never shows without the
scroll keys while the help overflows. With mouse mode on, one wheel notch over
the help scrolls it one line, like up and down; with mouse mode off the wheel
does nothing (S535, `ui.help-wheel-step`; adj 129). One `pgup` after one
`pgdown` returns to the offset it left.

Human checks for terminal handover (S399): at 200x40 the Roadmap hint starts
`O slicer tui;`; at 100x30 and 80x24 the unchanged drop tier hides it when
the line is full. From 100x30, select the third item, press `O`, resize to
80x24 inside slicer's TUI, then quit normally: ork should redraw at 80x24
on the same item without stale lines. Separately quit slicer's TUI with
ctrl+c: record any `slicer tui: exit status N` status and its N, and check
that ork remains responsive.

Adding an item to the wave composer comes in a later slice.
v1.0 includes filing a slice (S170), adding notes (S171), and answering or
asking adj records (S172, S185), as decided in `scope.v1-ork-edits` (#173).
Roadmap reordering and parking (S67, including S68) are in v1.1. The role
matrix editor (S173, S226) is described with the matrix pane above; spec
drafting (S179, `scope.spec-drafting`) is in v1.2 and is described below, with
the item pane's `D` key.

`n new slice` opens a form in the status area with Title and Why fields
(S170). It is available on the Roadmap with a loaded, available project and
a daemon, including when the project has no items. In the item pane it sets
that item as the source; the list files without a source.
The form shows `Discovered from ITEM` for that source and `pending: item.new`
while filing is in progress. Help and the matrix pane block the form. `tab`
and `shift+tab` switch fields, `enter send` files the slice and `esc cancel`
closes it without writing. The fields own action
letters, digits, `+` and `-`. A blank title keeps the form open with
`Title must not be empty`. There is no second confirmation: submitting is the
owner's act. While pending, a second Enter does nothing and `esc close`
closes the form without stopping the write. An error keeps the fields for
retry. Success says `Filed ID` or `ID is already filed` and refreshes the
project. The row appears in slicer's order. The new hint uses tier 16,
above note (15) and matrix (14); matrix stays visible at 80 and 100 columns.

**Spec draft** (S179, *proposed*; `scope.spec-drafting`, `roles.spec-draft-row`,
`roles.spec-draft-empty`, `ui.spec-draft-key`, decided 2026-11-16).
`D` (shift-d) in the item pane of a Roadmap item opens the draft view and calls
`spec.draft`: a read-only role, the spec draft row's lineup (*proposed*, S2229, adj 1484; the spec check row's when no rule names one), proposes new text
for the Why, Files, Failing tests, Implement and Check sections. It may draft
every section from the title alone. The view shows `pending: spec.draft` while
the role reads the checkout, which can take minutes, and then, for each section,
its name, the text the slice has now (`Current:`) and the proposal
(`Proposed:`). A section the role leaves says `unchanged`. A Files path that is
not in the checkout (and is not marked `(new)`) is shown as a `Problem:` and the
section cannot be approved. *Proposed (S2227):* a section that cites a question the owner has not answered (`{adj #N}`) is shown the same way, and the problem goes when the question is answered with `ork spec draft PROJECT ID --answer`; the draft view has no answer key, and `D` drafts again, which replaces the saved draft. A `Note:` line is an advisory and does not stop an approval (S1312, adj 1375). The role's `Owner needed` text follows the sections.
`left` and `right` move between sections, and the screen scrolls so that the
section under the cursor is at its top; `j`, `k`, `pgup`, `pgdown`, `g` and
`G` scroll by hand. `y` on a section the daemon can apply asks in the status
area with the exact command, `Run: slicer edit ID --section NAME --text='...'
--render`, and `[y/N] (Enter is No)`. A command longer than four lines is cut
after its first three and a dim `+N more lines of the command` follows, so the
question always shows; the whole text is the `Proposed:` text above. A second
`y` sends `spec.draft-apply` for that one section. `n`, Enter or `esc` at the
question cancels it (`Cancelled`) and keeps the draft. Outside the question,
`esc` closes the draft view and returns to the item pane; a closed draft is
gone, and `D` drafts again. ork writes nothing before that second `y`: the
draft changes no file, and the edit is left uncommitted in the project. The
daemon refuses the approval, `refused`, when the item's spec changed since the
draft. The item pane reads the item again after an edit. The hint line lists
`D draft` in the item pane, after the page field and before the line field, when
it can act. `D` drops with the page field (tier `dropPage`), after the line,
half-page and edit fields, so at 80 columns the line reads `pgup/pgdown page; D
draft; q quit; esc close; ? help`. Help does not list `D`. In the draft view
the line reads `y approve; left/right section; pgup/pgdown page; j/k line; esc
close`, and at the question `y apply; n/esc cancel`. Without a daemon, `D` shows
`No daemon connection; action unavailable`.

`ork spec draft PROJECT ID` (S179, `cli.spec-draft`) does the same on the
command line: it calls `spec.draft`, prints each section's current text, then
its new text, any problem, and any `Note: ...` advisory, and asks `Apply NAME? [y/N]` for each section
that can be applied. A `y` calls `spec.draft-apply` for that section alone; any
other answer, Enter, or the end of input skips it. It needs a terminal to ask
on and refuses without one, before it calls the daemon. `--json` prints the draft
and applies nothing. `--apply` (S729, adj 756, adj 757) writes every section
that can be applied, without a terminal and without a question, in one
`spec.draft-apply` call. It prints `NAME: unchanged` for an unchanged section
and each problem for a section that has one, and skips both. With `--apply`
each problem and note line names its section, `Problem in NAME: ...` and `Note in NAME: ...`, because `--apply`
prints no section header; the interactive mode keeps `Problem: ...` and `Note: ...` under its
`== NAME ==` header. A note does not stop its section applying (S1312, adj 1375). It prints `Applied
NAME (uncommitted)` for each section written, the `Owner needed:` text and `N of
M sections applied`. It makes no apply call when no section can be applied, and
it exits 0 when the apply call succeeds, even with skipped sections. When the
apply call fails it exits non-zero and prints no `Applied` line; a refusal
prints the daemon's reason bare, as every command does (adj 758), and any other
error prints it after `spec draft failed: `. `--apply` is the caller's
approval; the default stays the question for each section (`cli.spec-draft`,
adj 397). `--apply` with `--json` is a usage error. Without a daemon it prints
`No daemon connection; action unavailable`.

`--apply --check` (S808, adj 836, adj 837, adj 839) takes one or more ids.
For each id it drafts, writes every section that can be applied, runs
`spec.check` for that id and prints `ID: ready` or `ID: held` after that
slice's lines. A finding is `held: ID: FINDING` before the held line. A draft
whose Owner needed text is non-empty prints `ID QUESTION:` and that text,
indented two spaces, and is not written and not spec-checked; the command
continues with the next id. One blank line separates each id's block (S847,
`cli.spec-draft-check-blocks`, adj 866). It asks nothing. `--check` requires
`--apply`. `--json` with `--check`, and `--answer` with two or more ids, are
usage errors. `--apply` without `--check` still takes one id and does not
spec-check. The edits stay uncommitted.

*Proposed (S730; `draft.answer-fold`, adj 759):* when the draft asks owner
questions, `ork spec draft PROJECT ID --answer KEY=LABEL` answers them. Repeat
the flag for each question; the value is an option's number or label (any case)
or free text, and `#N=value` answers the Nth question when it has no key. The
command sends the answers with `ADJ_DECIDED_BY` to `spec.draft`, which files
each picked option in adj. When every answer takes the recommended option, the spec has not changed since the draft, and each keyed decision adj already holds is that answer, no draft runs and the marks become `adj N` (`owner answer` with no record) (S2227, adj 1485, adj 1490). Otherwise it drafts again with the answers in the role's brief. The command keeps its flags.
The command prints each notice (`filed in adj: KEY (adj N)`, `already decided in
adj: KEY (adj N); not changed`, `already applied: NAME`) and then the draft's
sections, and asks `Apply NAME? [y/N]` as above. After a redraft the new sections
name the option; after a cited answer they cite the record. A value with no `=` is
a usage error. An answer the daemon cannot match
(no earlier draft in the daemon, an unknown or repeated key, an empty value) is
refused and nothing is filed. `--json` prints the new draft, notices included,
and applies nothing.

Filing from an existing note is CLI-only:
`ork new PROJECT TITLE --from ITEM --from-note N`, with one-based N.
`--why TEXT` supplies the description; `--why -` reads stdin. Optional
`--size S|M|L`, `--importance N`, `--urgency N` and `--effort N` pass owner
scores to slicer. The slice has a Why section only; launch still checks its
spec. Repeating the same request returns the first slice. Spec drafting,
dependencies and passes remain outside this form.

`N` (shift-n) opens a one-line field in the status area: `Note for ITEM:`.
It targets the cursor row, or the item shown in the open item pane. It is
unavailable on Running, with no selected project, on an unavailable project,
in the matrix pane, with help open or without the daemon. The hint line
offers `N note` on the Roadmap list and item pane when it can act.
The field owns the keys, including `+`, `-`, digits and action letters.
`enter send` writes the note; `esc cancel` closes an unsent field without a
write. While a send is pending, `esc close` closes the field without stopping
the write. A blank field stays open with `Note must not be empty`. A pending
send cannot be sent twice; an error keeps the text for retry. Success says `Noted ITEM`,
refreshes the project and reloads the item pane if it still shows that item.
The item pane lists notes after the spec sections under `Notes (N)`, with
a `- ` bullet for each entry and a two-space hanging indent on wrapped
continuation lines. A leading `**YYYY-MM-DD**` shows as a plain date; other
`**` markup stays as written (S393, adj 432). Items with no notes have no
Notes heading.

`ork note PROJECT ITEM [--] TEXT [--json]` does the same write from the shell.
Quote TEXT as one argument. Leading dashes are literal:
`ork note P S12 "- text"` and `ork note P S12 -- "-x"` both work as typed.
`--json` may precede PROJECT or follow TEXT. TEXT `-` reads stdin and removes
its trailing newline. Blank ITEM is a usage error before dialing the daemon.
A blank note says `note: TEXT must not be empty`. Wrong argument counts report
`note: takes PROJECT ITEM TEXT, got N arguments; quote TEXT`. Text output is
`noted ITEM`; JSON is `{"item":"ITEM","noted":true}`. Slicer owns the
note and its date. ork reads and writes through the CLI and keeps no copy.
Editing or removing notes, note kinds and multi-line TUI notes remain outside
this slice.

On the Roadmap list, `P` parks the cursor item, or unparks a parked item
(S67, *proposed*). `J` moves it one place down in slicer's stored queue;
`K` moves it one place up. Each key shows the exact slicer command on the
confirm bar: `slicer park ID`, `slicer unpark ID`, or
`slicer move ID --before OTHER` / `slicer move ID --after OTHER`, followed by
`? [y/N] (Enter is No)`. Only `y` runs it through the daemon; Enter, `n` and
`esc` cancel. Parking refuses an item with an unfinished run and names the
run. Unparking is allowed. Parked rows show a dim `parked` word before the
size and effort fields. These keys act only on the list of a loaded,
available project with a daemon; item panes, the matrix and help block them.
A list with fewer than two items does not offer `J/K move`.
After a successful move, the cursor follows the item when the refreshed
list order changes, including when that snapshot arrives before the edit
reply; a row key cancels that follow. Slicer's stored queue order only
breaks ties: readiness, pass and effective score rank first.
A saved move that leaves the displayed index unchanged says
`Moved S12 after S13 in queue; list order unchanged`, using the actual IDs
and `before` or `after`. It reports the result without attributing a cause
at readiness or parked boundaries.
Lowercase `j` / `k` remain row movement keys.

## Project settings (one project)

*Proposed* (S251; owner decision 2026-11-25, `ui.settings-pane-key`: capital
`S`). `S` opens a pane for the active project on every view, and `esc` closes
it. It reads `projects.show` (S247) and shows every setting, one block per
owner, each with a heading line and `KEY  VALUE` lines whose values are cut to
the width with `...`:

1. `ork (projects.json)`: the project's registry entry. `vendor_env` shows the
   names of its keys and never a value (`docs/state.md`).
2. `ork (global)`: `global_cap`, `daemon_idle_minutes`, `owner`,
   `file_answers`.
3. `slicer config`: only `relay_contract`, `check_command`, `claim_owner` and
   `implement_finish`. The rest of slicer's config is in
   `ork projects show --json`.
4. `slicer relay roles`: one line for each row of the matrix, with its id,
   role, agent, model and reasoning, and what ork does with it (`use`) in dim
   text. Each of the five is padded to the widest value in its column, so the
   `use` text starts at one column on every row; a column no row fills takes no
   room (owner 2026-11-25, `ui.settings-pane-role-columns`). When the `use`
   text would get under 4 columns, no row shows it and the head is cut to the
   width.
5. `adj`: `enabled` and `config_file`.

A part slicer could not read shows slicer's code and message, dimmed, in its
block; the other blocks still draw. `j` / `k`, `pgup` / `pgdown` and `g` / `G`
scroll the body as the item pane does. When the window starts inside a block,
the first body line is that block's heading in dim text, under the `+N lines
above` marker, and the window shows one line fewer of the body, so a row is
never read under another block's heading (owner 2026-11-25,
`ui.settings-pane-scroll-heading`). A window that starts on a heading or on
the blank line between blocks pins nothing, and neither does a window under 4
lines. `pgdown` starts at the first line the window left out; `pgup` starts at
the first window that reaches the current top. A line under it names the way
to change a field: `ork projects set NAME --FIELD VALUE`. The pane edits no field.

The pane is the screen's body while it is open: the hint line lists its keys,
the mouse does nothing, and a read that was open when it closed is dropped.
`S` is typed while a text field owns the keys (the note and new slice forms,
the answer fields, the filter, the wave name prompt). It does nothing while
another pane or confirm owns the keys: help, a run pane, the confirm bar, the
Waves item pane, the wave lineup editor and the saved-wave list, the launch
flow, a spec sitting, the spec draft view and the matrix row editor. With no
selected project, an unavailable project, no daemon, or a Live
without the daemon calls, it says why on the status line.

`i` opens a one-line chooser of the setup steps that apply, and `left` /
`right` move between them. A step is offered only when it applies:

- `slicer-init` when the slicer config part failed with `no .slicer/ found`.
- `relay-roles-init` when the matrix part failed with `no_relay_roles`.
- `adj-init` when adj is off, and `adj-off` when it is on.

`enter` calls `project.setup` (S249) with `preview: true` and shows
`Run: <command>` and `[y/N] (Enter is No)` under the body. Only `y` runs the
step, once. `n`, Enter and `esc` cancel it without a run call. After a run the
pane reads `projects.show` again and says `Ran: <command>`. A refusal from
slicer or adj shows as it came, for example `state: slicer refuses ...`, and
nothing is read again. While a call is out `esc` closes the pane and the
reply is dropped; the next `S` reads the settings fresh.

`m` closes the pane and opens the Roadmap's role matrix pane for the project,
switching to the Roadmap first when another view is shown.

## Decisions (one project or all)

Open questions are on the first tab, each with its options, tradeoffs and
recommendation. The active tab uses the view heading style, distinct from the
record cursor. The scope heading names the project or says
`All projects using adj`. The hint line lists the tab, scope and
open-record keys. On "Needs you", it omits the scope toggle hint. `left` and
`right` switch the Open and Decided tabs; `[` and `]` switch projects or entries. `A`
(shift-a) toggles between the selected project and all projects that use adj. The toggle
persists when switching projects. With "Needs you" selected, Decisions shows
all projects that use adj. A project without adj shows `no adj in this project; press S, then i, to run adj init`.
If no registered project uses adj, the all-projects view says `No project uses adj`.

All-projects rows put the project name first, padded to the widest adj project
name in scope, capped at 20 columns. Each record takes one line, with a clipped
title. The cursor highlights the whole line. Tradeoffs and recommendation text
are dimmed and indented under their labels. Rows follow registry order. Within
each project, Open keeps `adj inbox` order (oldest first) and Decided keeps
`adj list` order. `down`/`j` and `up`/`k` move the record cursor.
`enter` opens the record from the snapshot, including options, recommendation,
decision, rationale and history; `esc` returns. The detail has project and record
headings, indented body text and a separate History heading. Row keys scroll
one line; `pgup`/`pgdown` scroll one page. Scrolling stops at either end. Leaving
the view or selecting a project closes the detail and resets the record cursor.
The view has no run cursor. Decisions help hides Approve and Add, and explains
how to reach "Needs you" through another view.

The *proposed* answer keys (S185) are available in an open record's detail on
Questions and Decisions when the project uses adj and the daemon supports
`adj.answer`. Numbered options show `1.` through `4.`; `1` through `N` pick
an option, and `t` opens a free answer field. In the field, `enter` opens the
confirmation and `esc` cancels; other keys, including `+`, `-` and `q`, type
text. Empty answers keep the field open. Decided records offer no answer keys.

Every answer requires confirmation naming the record id and title, the chosen
label or text, and the owner, for example:
`Decide #12 (Storage) as "Database" (recommended) in adj as Jon R? [y/N] (Enter is No)`.
The recommended option carries `(recommended)`. Only `y` sends the answer;
`n`, `enter` and `esc` cancel. The owner comes from the caller's
`ADJ_DECIDED_BY`. If unset, answer keys show
`ADJ_DECIDED_BY is unset; set it before answering in adj` and send nothing.
The TUI calls the daemon's `adj.answer` with `Via` `tui`; the daemon caller
must also set `ADJ_DECIDED_BY`. A daemon refusal is shown verbatim. Success
closes the record pane, shows `decided #ID in adj` and fetches the project.
While the call runs, the status reads `deciding #ID in adj`. A pending
answer blocks another answer to the same record. There is no TUI form to ask
an adj record; use `ork adj ask` (S172). ork never rejects, supersedes or
withdraws a record.

The data comes from `adj inbox --json` and `adj list --json --status decided`,
called per registered project. Failed inbox or list calls show their code and
message with wrapped continuations aligned under the message, while other
projects' rows remain visible. Non-visible projects poll every 30 seconds, so all-projects rows can be up to 30 seconds old. Opening a
record makes no additional adj call; confirming an answer is the write. Answering owner questions from a running
slice happens on the Waves screen (`owner.questions`).

The run pane's *proposed* board details keep the S55 tree. A pipeline above
it colors finished roles green, running cyan, failed red, and unstarted roles dim.
A role in phase `wait` reads `ROLE waiting` in the pipeline and ledger row,
using the warning style with no running brackets. Its detail line reads
`waiting: ROLE: task`.
The running role uses brackets only for live, non-stale runs. In monochrome
failed is bold and unstarted is dim; passed is not bold. Warning text is plain
with the `!` cue and no underline. `round N` counts review rounds (the fix
rounds plus one, S145), appears only when positive, and drops first when
narrow. It is right-aligned on the pipeline line only for a run whose bar has no
round word: once the bar says `fix N` or `gate`, the pane's pipeline line
carries no round (S106). For live runs, `last heard
N ago` is dim through 10 minutes, amber (the warning color) past 10 minutes,
and red (the error color) past 30 minutes or for a stale run; the cue is `!` for
amber and `!!` for red, so monochrome keeps it. It sits on the bar's line, after
the bar and its round (S106). Ended, stopped, paused and committed runs have a dim pipeline,
no queued tail rows. Their last-heard age stays dim, with no warning.
Awaiting-approval runs are in the same group: none of them runs, so the pane
shows no queued rows and no activity line, and the stage bar, the pipeline and
the spinner of an unfinished step (`|`) stay still across frames; no frame tick
is armed for the pane (S154). A run that
waits on the owner (awaiting approval, paused, or any ledger step in phase
`wait`) replaces last heard with `waiting since HH:MM`, dim, with no `!` or
`!!` alarm and no stale cue, regardless of age. It sits where last heard does:
on the bar's line in the pane and in the detail line. The time is when the wait
began, in the clock's zone: the wait step's `updated_at` for a ledger step, the
persisted `wait_started_at` (then `updated_at`) for an engine run. A wait that
began on an earlier day than the clock's names the day: `waiting since Oct 27
16:42`; the same day reads `waiting since 16:42`. The phrase does not age and
the detail line never breaks inside it. The row cell is shorter, as rows are
narrow: `wait 19m`, the age as `heard 19m` gives it, dim, in the same place. A
run that is not live and not waiting on the owner (stopped, committed or ended)
never reads as waiting, even if its ledger kept a step in phase `wait`. A
live run adds `queued` tail rows only for pipeline roles with no lane step;
queued steps keep their existing tree row. Queued rows share the tree's
phase column. A queued row of an engine run adds the role's planned vendor,
model and effort after the word, dim: `. reviewer    queued  codex sol medium`
(the first entry of its lineup; the gate, the resumed reviewer, follows the
reviewer's when it has none). A run with no recorded plan shows `queued` alone.
The plan names the first entry: a gate queued after a reviewer fell back still
shows the reviewer chain's first entry (limit, S267, *proposed*). Repeated roles carry `xN` on their latest lane node. Their lane
steps also show a per-role ordinal, `#1`, `#2`, and so on, before `xN`, unless
the node already shows `round N`. Nested subagents do not count toward the
ordinal or `xN`. A failed gate has a `✗ gate FAIL -> implementer round N`
line beneath it (`x gate FAIL -> implementer round N` in ASCII mode).
The verdict line has no reason suffix; the dim task line below it carries
the reason when the task is non-empty. Started steps
in stale or ended ledger runs use `~` and stop counting at the last event.
Engine runs without a ledger derive pipeline and round from role records,
and last heard from the latest role timestamp.

S07 adds an ASCII bar above the pane pipeline. Each role has a two-column
cell: done `##`, unstarted `..`, waiting `--`, failed `!!`, and running
`~~`, `~=`, `==`, `=~`. A waiting cell stays static.
The normal order is implementer, reviewer, gate; an architect leads when
present. A new implementer round reopens its cell and resets earlier reviewer,
gate and architect steps to unstarted. The round word follows the bar once there
is one (`fix 1`, `fix 2`, `gate`; it replaced `rN`, which counted implementer
steps and so counted the finish step and resumed steps, S145), and last heard
follows it on the same line (S106); a pane
too narrow for both keeps last heard on a line of its own.
The pipeline also resets earlier-round results. Finished cells never pulse.
Stopped, paused, stale and ended runs freeze the running cell at `~~` and
show no sparkline.

For the current engine role, a line below last heard reads
`activity <10 glyphs>  last 5m`. Ten wall-clock 30-second buckets count vendor
stream events, oldest first, scaled to the maximum in the window. No events
for five minutes gives a flat line before the stale cutoff. A new role attempt
starts empty. A source-less started-elsewhere run has no sparkline, but still
gets a bar from its steps. UTF-8 locales use `▁▂▃▄▅▆▇█`; other locales use
`._-=+#`. Locale precedence is LC_ALL, LC_CTYPE, LANG. This changes only
sparkline glyphs; the bar is always ASCII and existing check/cross glyphs stay.

*Proposed (S325, adj 696, `ui.run-pane-last-check-line`):* the pane of an
engine run whose newest check row exists adds one dim line after the board
lines (the bar, the pipeline, last heard and the activity line) and above the
run tree: `last check: CMD (ok|red, round N)`. It is the line `ork status`
prints, from the same formatter (`source.EngineCheck.Text`), so a reader can tell
the round command from the full command and the landing re-check. A line
wider than the pane is cut in the command, with `...`, so ` (ok|red, round N)`
stays at its end; a pane too narrow to hold that beside a command clips the
whole line instead. Terminal controls in the command are taken out.
A run with no check row and a ledger-only run have no such line; Overview rows
do not show it. The pane shows it in every state of an engine run, so a stopped
or ended run still names the last command that ran.

A separate 250 ms frame timer advances the bar and tree animation while the
Overview has a Running-section or live ledger row, or a live run pane is open.
It arms once and disarms on the next frame when no run qualifies. Idle ork
has no 4 fps timer. The existing one-second schedule tick stays unchanged.


## Self-hosting (engine.self-host, adj 166)

*Proposed behavior and wording:* `daemon behind main: restart with ork daemon restart`.
While no run is active, the status line shows it when a self-hosted daemon's
revision is behind the branch the main checkout is on. It fires on any
landing on that branch, not only engine landings. It replaces the stale-build
marker while shown; otherwise the stale marker still shows for a differing
build. At narrow widths the
behind notice takes priority over other status fields. The full notice plus
its leading space measures 52 columns. Below 52 columns, the status line uses
`behind main: ork daemon restart`, then clips if that text still does not fit.
Text `ork doctor`
prints `[WARN] daemon behind main: restart with ork daemon restart` on stdout.
Doctor also prints this warning while roles run, with a second indented line
`roles are running; restart waits` so neither line passes 80 columns. It always prints a daemon line:
`[ok] daemon  running, build REV12 (pid N)` for a current daemon,
the existing stale-build warning for a stale daemon, or
`[--] daemon  not running; the next command starts it`. JSON adds
`daemon_running` and, when known, `daemon_pid`.
`ork daemon status` probes without starting a daemon and exits 0 when none
runs. It shows build, socket, pid, stale state, roles and behind-main state;
while behind it prints `main: behind (restart waits for the roles, or use --force)`.
A failed status read omits roles and main. CLI stale checks ignore commits
whose only changes are excluded binary inputs, when a registered repository
can prove it. Embedded Markdown still counts. The TUI marker keeps its
existing build-string rule.
`ork status` prints `ork: warning: daemon behind main: restart with ork daemon restart`
on stderr. ork never restarts on its own.

*Proposed (S315):* when the project has a `build_command`, the TUI status
line, `ork doctor` and `ork status` end the notice in `--rebuild`. The full
notice with its leading space then measures 62 columns. Below 62 columns,
the TUI uses `behind main: ork daemon restart --rebuild`, then clips if that
text still does not fit. The rebuild flag stays in the short form.

*Proposed (S431; adj 464):* while the daemon of a project with
`--auto-rebuild on` rebuilds itself, the status line shows
`rebuild pending: building` (role starts are held from the start of the drain, before the build, *proposed*, S1638; then, once the build has succeeded,
`rebuild pending: waiting for N roles`; S777; after the hold limit, `rebuild pending: hold released; restarts when no role runs`; spec checks are never held; S1365, adj 997) in
the warning style, first among the daemon notices. It shows while roles run,
where the behind notice is silent, and it replaces the behind notice. After a
failed build it shows `daemon not rebuilt: build failed (exit 1)` in the same
place until main moves. A line too narrow for the text keeps the part before
the colon (`rebuild pending`, `daemon not rebuilt`). `ork status` prints the
same message, indented under the project line, with the failed build's last
lines under it. A run that waits at the hold shows the wait
`waiting for daemon rebuild` on line 2 of its Running row, in place of its output
tail, and as the reason in its pane. A landing run that waits for the daemon's
build shows `landing waits for daemon build` the same way, on line 2 of its
Running row in place of its output tail and as the pane reason (S784). A shared line 2 cuts the title first, down to 12 columns, so
the wait stays whole when that leaves the wait room (*proposed*, S792).
`landing waits for daemon build` shows only while the build holds the
project's landing slot. While either wait is showing, the row's heard cell
is dim `heard Nm` with no `!` or `!!`, on the Overview and the Running
entry, as a vendor-slot wait is (S169). The pane's last heard stays as it
is (S791, *proposed*). The landed action line leaves out
`ork daemon restart --rebuild` for a project with `--auto-rebuild on` (adj 469):
the daemon restarts itself.

Waves marks an engine conflict after planning two selected slices whose Files
touch `internal/engine`, `internal/daemon` or `cmd`, naming both:

```text
! engine conflict: A and B touch internal/engine, internal/daemon or cmd; launch separately
```

The marker starts two columns in; wrapped continuations start four columns in.
The `both touch` overlap lines hang their wrapped continuations four columns in,
like the conflict marker (S390, adj 419).

Pressing `l` puts the same conflict text, without the leading `! ` marker, in
the action status. Launch is blocked until the selection holds at most one
such slice. The daemon checks Files again before starting any member. See
docs/design.md for detection.

### Live output and usage (S99)

The running engine role shows up to three dim rows of assistant text after
its task. The tail has its own ASCII-safe `    > ` gutter. Text wraps to the
remaining pane width, blank lines are removed, and the newest text is last.
The tail shows markdown as written (owner, 2026-10-31).
When older text is cut by the three-row window or memory cap, only the first
row begins with `...`. The tail keeps at most 2 KB in daemon memory and
resets at each role attempt. Stopped, paused, stale and ended runs show no
tail. Relays started elsewhere have no tail or usage. Claude text streams as
deltas. Codex shows whole assistant messages when an item completes; it does
not expose text deltas in the measured fixtures. Tool calls and tool output
do not enter the tail.

Only the running node gets a separate `tokens N  $C` line. Until its first
usage event it has none (S146); then it shows `tokens N  $C`, and a reported
zero is shown as zero. Usage counts in the pane and Overview stay integers
below 1000. Larger counts round half up to one decimal place: `1000` becomes
`1.0k`, `23849` becomes `23.8k`, and `999950` becomes `1.0M`.
Configured token budgets keep their integer text.
Finished roles append recorded usage to their node line; that whole suffix
drops first when narrow. *Proposed* (S129): a finished role with zero tokens
and zero cost has no recorded usage and shows `tokens -  $-`.
An interrupted role in a stopped run also uses the
node suffix: missing recorded usage and cost show `tokens -  $-`, with no
live tail. A failed gate's verdict stays directly under its node, before any
separate usage or task line. The pane scrolls inside its own lines, which sit under their row with the
Overview rows around them (S106).

Running roles show `$-` until their round ends. *Proposed* (S129): a finished
role shows a cost whenever its record holds a non-zero `cost_usd`, for a cloud
vendor. Zero stored cost shows `$-`; it cannot establish a reported zero
price. A role whose vendor is `claude-local`, `codex-local` or `grok-local`
shows `local` in place of the cost, with no dollar amount (S301), for example
`tokens 123  local`. The Overview's `tokens N` is the run total:
recorded tokens plus live tokens for roles still running in the record.
*Proposed* (S129): final tokens enter the record before live usage ends, so
the total does not dip or count a completed role twice. The cell is omitted
until engine usage is available, and drops before heard when a Running row
narrows. Claude usage advances at message start and message delta; Codex
usage arrives only at turn completion. These counters show reported usage
and cannot estimate tokens between usage events.

Before text enters the tail, ork replaces run-environment values of at
least eight characters with `***` when their variable name contains KEY,
TOKEN, SECRET, PASSWORD or CREDENTIAL (case insensitive). A possible secret
prefix waits for the next text event so split values are masked too. Final
flush masks any held prefix instead of exposing it. This rule does not
recognize secrets absent from those environment variables.
