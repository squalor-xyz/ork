# Dashboard

*Proposed (S1100; adj 924, 925, 926).* The dashboard is the web pages of
`ork dashboard`. In ork, dashboard names only these pages (adj 928); the
terminal UI is the TUI ([tui.md](tui.md)). The per-project page is the relay
report ([guide.md](guide.md), Relay statistics).

## All projects

The all-projects page shows the relay runs of every registered project. The
builder (`internal/relayreport/dashboard.go`, `BuildDashboard`) lays out
flat rows in the report shape of adj 827, with an empty project. The page
(`internal/relayreport/dashboard.go`, `DashboardPage`) draws them from an
embedded template (`internal/relayreport/dashboard.html`), and
`WriteDashboard` writes `dashboard.json` and the static `dashboard.html`.

Sources (adj 925): the daemon status for runs, needs-you counts and needs;
the registry for each project's cap and the global cap; and ork's run records,
which the status carries as committed runs, for landings. The builder calls
neither slicer nor adj, so adj-off projects show too. Counts follow
`ork status`: a run is in progress when `EngineRun.Section` is
`SectionRunning`, a run in `SectionNeeds` waits on the owner, and hidden runs
(committed, dismissed, superseded) are not listed. A muted project (S1204,
adj 1161) adds no decision, held slice or spec question to the Needs you table,
and its needs-you count leaves them out; its runs stay listed.

### Row kinds

| Kind | Key | Fields | Source |
|---|---|---|---|
| `dash_totals` | `totals` | running, needs_you, landed_24h, active_projects, projects, global_cap, live_error, now, zone, cloud_used, cloud_cap, local_used, local_cap | sums of the rows below; global cap from the registry; now and its zone abbreviation from the builder's clock (the page script names the browser's zone and uses this one as the fallback, S1203); the last four from the daemon status's slots, absent when it sends none or cannot be read (proposed, S1503; adj 1034) |
| `dash_project` | `project:NAME` | project, running, cap, over_cap, needs_you, landed_24h, unavailable | running from the status runs; cap from the registry (0 is unset); needs_you is the daemon's own count |
| `dash_run` | `run:ID` | project, item, run, state, section, updated, minutes, doing, wait | each status run that is not hidden; doing is the role, vendor and model of the last role that has not ended; wait is cut to 140 runes |
| `dash_need` | `need:PROJECT:KIND:ID` | project, type, id, title | the status needs (decision, held slice, spec question), then one `run` need per run that waits on the owner |
| `dash_landed` | `landed:RUN` | project, item, run, at | committed runs updated within the 24 hours before now |
| `dash_hour` | `hour:HOUR:PROJECT` | hour, project, count | landings by hour in now's zone; only hours with a landing are rows |
| `dash_week_hour` | `week_hour:HOUR` | hour, count | committed runs updated in the 168 hours that end with the current hour, by hour in now's zone, summed over projects; only hours with a landing are rows, and none when the daemon status cannot be read (adj 1034 decided the landing-rate chart; these rows are *proposed*, S1505) |
| `outage`, `outage_axis` | `outage:VENDOR:START`, `outage_axis` | as in the relay report | `outageRows` over every project's run records, so a failure window spans projects (S1102) |
| `dash_vendor` | `vendor:NAME` | vendor, out, reason, since, until, sentence, windows, last_failure | each vendor that the status says is out, that ended a role in the 24 hours before now, or that runs a role now; sentence is `VendorOut.SentenceAt` as `ork status` prints it; windows counts its `outage` rows (S1102) |
| `dash_usage` | `usage:VENDOR:MODEL` | vendor, model, running, attempts, ok, failed, out_of_credits, tokens, cost_usd, cost_known, role_minutes, projects | running counts the status runs' roles with no end; the rest sums the run records' roles that ended in the 24 hours before now; cost_known is true when any of them reports a cost (S1102) |
| `dash_step` | `step:RUN:I` | project, item, run, i, role, round, vendor, model, effort, step, started, ended, exit, tokens, cost_usd, seconds, landed | one row per role record with a role name of every run record; I is its index in the record's roles; ended is "" and seconds 0 while it runs; landed is true for the run's landed step (S1207) |
| `dash_record` | `record:RUN` | project, item, run, state, created, updated, landed, live, steps, fix_rounds, gate_runs, tokens, cost_usd | one row per run record; landed when committed; live unless committed, stopped or paused (S1291, *proposed*); steps counts its step rows; fix_rounds is the highest implementer round minus 1, at least 0; gate_runs counts its gate steps; tokens and cost_usd sum its steps (S1207) |
| `dash_day` | `day:DAY:PROJECT:VENDOR` | day, project, vendor, steps, failed, tokens, cost_usd | ended steps by the day of their end in now's zone (S1207) |
| `dash_landed_day` | `landed_day:DAY:PROJECT` | day, project, landed | committed run records by the day of their update in now's zone (S1207) |
| `dash_model` | `model:WINDOW:PROJECT:ROLE:VENDOR:MODEL` | window, project, role, vendor, model, steps, ok, tokens, cost_usd, cost_known, seconds, landed | ended steps whose end is within 24 hours (`24h`) or 7 days (`7d`) before now, or any ended step (`all`); landed counts landed steps, so it stays 0 off the implementer (S1207) |

A need's kind is its `type` field, since `kind` names the row kind.

Adj 946 and 948 decided the deep dives and that the page carries every run
record the daemon holds. *Proposed (S1207):* the history rows above are the
data of those views (`dashboardHistoryRows`), built from every project's run
records and appended after the vendor rows. A step is one role record with a
role name; it counts in the day and model rows once it has ended, at its end
time. A step is OK when its exit is `ok`; failed steps are the rest. A
landing is a committed run, on the day of its update. A committed run's
landed step is its last OK implementer step, so the model rows say how many
landed runs each implementer model wrote. Records with no project or run id
are skipped, and a time that is not set is "".

Adj 926 decided that the page shows vendor availability and usage. *Proposed
(S1102):* the vendor rows come from the daemon status's
vendors out and its runs' roles, and from ork's run records of every
project, read read-only as the relay report reads them
(`internal/cli/statsreport.go`, `buildReport`; adj 896). A failure window
is a run of failed exits (error, lost, out_of_credits) of one vendor with no
clean exit between and no gap over 90 minutes, kept with 2 or more exits or
any out_of_credits (S915). Counts cover only the runs ork keeps
(`state.runs-retention`).

### Sections

1. A lede: "N runs in progress across M projects; K items need you; L runs
   landed in the last 24 hours."
2. Three cards: Running now, Needs you, Landed 24 h.
3. Slots: cloud slots used of the global cap and local slots used of the local
   pool, as the daemon's status counts them, each as a row of boxes
   (proposed, S1503; adj 1034). It reads "Cloud slots: N of CAP" and "Local
   slots: N of CAP", with one box per slot of the cap, used ones filled. Over
   the cap reads "N of CAP, over cap" in gold. With no slot data from the
   daemon the section is left out.
4. Projects: running, cap ("unset" when none), needs you and landed in 24 h.
   A running count over the cap reads "N over cap" in gold. A project the
   daemon marks unavailable has "(project unavailable)" after its landed
   count. Projects with nothing running, nothing that needs you, no landing
   and no cap are left out, with a line "N idle projects not shown". A line
   "Global cap: N." follows when the registry sets a global cap.
5. Runs in progress: project, slice, stage, running role, minutes since the
   last update and run id, a button that opens the run's detail, or says the
   run has no record yet (Run detail below). The slice, when the run has one,
   is the same button (adj 1046). Over 30 minutes reads "N stale" in gold.
6. Needs you: project, kind, item and what.
7. Landings by hour: 24 stacked bars for the 24 hours that end at the current
   hour, one fill per project from a palette of 8 (*proposed*, S1280: a
   project's fill comes from its place in name order among the projects of
   this chart and the Trends landings chart, so it has the same fill in
   each), each part titled "PROJECT: N landed, HH:00", the total above each
   bar, a legend with the names of the projects the chart draws and the
   zone. A landing of the last 24 hours that falls in
   the hour before the first bar is not drawn; the page says "N earlier
   landing(s) (before HH:00) not drawn", and the Landed 24 h count includes
   it. With no landing it says "No landings in the last 24 hours."
8. Landings by hour, last 7 days: adj 1034 decided that the dashboard charts
   the landing rate. *Proposed (S1505):* the section is a day-by-hour grid of
   the landings of the 168 hours that end with the current hour, summed over
   projects. An hour outside those 168 hours has no cell (adj 1055). The grid
   has one row for each day those hours touch, oldest first, so 8 rows except
   in the 23:00 hour (adj 1051), labelled "MM-DD ddd", and one column per hour,
   with 00, 06, 12 and 18 written under them. A cell with a
   landing writes its count, is titled "MM-DD HH:00: N landed" and has a teal
   fill by that count (1, 2, 3 or 4, 5 or more). The count is black on every
   fill (adj 1053). Above the grid a line says "N
   landings in the last 7 days: X a day, Y an hour; busiest hour MM-DD HH:00
   with M.": X is the total over 7 days and Y over 168 hours, and a tie for the
   busiest hour goes to the earliest. Under the grid the zone is named. With no
   landing it says "No landings in the last 7 days." It does not filter by
   project.
9. Vendor availability (S1102): one row per vendor with its state now, the
   word "out" and the sentence `ork status` prints, or "available", and its
   failure windows of the last 24 hours as "HH:MM-HH:MM, N exits, CAUSE" in
   now's zone, or "none". With no vendor row it says "No vendor is out and no
   failures in the last 24 hours." Adj 926 decided that the dashboard shows vendor availability. *Proposed (S1502):* above the table, a strip draws each vendor's failure windows of the last 24 hours as gold bars on its own lane, hatched when out of credits, each titled with its cause, exits and times.
10. Usage by vendor and model, last 24 hours (S1102): vendor, model, roles
   running now, attempts ("4 attempts"), ok, failed, out of credits, tokens,
   cost ("not reported" when no role reports one) and role time in minutes,
   with the note "Counts cover the runs ork keeps (state.runs-retention)."
   With no row it says "No role ran in the last 24 hours."

Color is never the only signal: over cap, stale, out and the bar counts are
also words or numbers.

When the daemon status cannot be read, the lede reads "Not known: runs in
progress, items that need you and runs landed in the last 24 hours across M
projects.", with "Live data incomplete: TEXT" under it. Running now, Landed
24 h, Runs in progress, Needs you, Landings by hour and each project's
running, needs-you and landed cells say "Not known": landings come from the
same status, so a zero would be false (adj 940). Projects and caps still
show, and no project is left out as idle, since its activity is not known. Slots
says "Not known: the daemon status could not be read." (proposed, S1503; adj
1034). The 7-day grid's section says the same (*proposed*, S1505).

The vendor and usage rows still show from the run records, but each vendor's
state now and each usage row's running count say "Not known"; with no vendor
row the section says "Not known whether a vendor is out: the daemon status
could not be read. No failures in the last 24 hours." (S1102).

The static page reloads every 30 seconds (Drill-down below). The live page has
no refresh and an `EventSource` on the relative `events` stream that reloads
on a report event, as the relay report's served page does. Neither loads
anything from the network.

### Static page

*Proposed (S1496; adj 1033):* `ork dashboard --html --static` writes
`dashboard.json` as `--html` does and a `dashboard.html` with no script, no
embedded data and no reload, for copies published to a phone. The page is
the size of what it draws (`internal/relayreport/dashboard.go`,
`DashboardStaticPage`). It has no buttons, sorting, filters or run detail,
and project names and run ids are plain text.

It shows, in this order: the header, the three cards, Slots, Projects, Runs in
progress, Needs you, Landings by hour with the same SVG chart and legend, the
7-day grid, Roles and models (the table of all projects over the last 24 hours), Trends
(three charts, then the day table cut to the newest 14 days), Runs, Vendor
availability, and Usage by vendor and model. Runs holds the newest 15 runs with the columns
Project, Slice, State, Updated, Fix rounds, Gate runs and Cost; with more
runs it says "Newest 15 of N runs.". Under the lede the header says
"Generated YYYY-MM-DD HH:MM ZONE. Static copy; it does not refresh.", the
time of the build. It says "Not known" where the page without `--static`
does.

*Proposed (S1497):* the static page's Trends section draws Landings per day
by project, Role steps per day by vendor, and Failed role steps per day over
the newest 14 days, the 14 calendar days that end on the last day of the
history, and keeps the day table under them. Adj 947 decided inline SVG and
adj 1033 that Go draws it for this page, with no script
(`internal/relayreport/svgbars.go`, `barChart`). A chart is 720 units wide
like the script's charts. Its y axis says 0 and the tallest day's total
(`12k` or `1.2M` from 10,000), the first day, the last day and each Monday 3
or more days from another date are written under it, each part is titled
`NAME: N, MM-DD`, and each day with a value has its total above the bar. A
project has the same fill as in Landings by hour, and vendors take fills in
name order. A stacked chart of two or more names has a legend after it. When
the daemon status cannot be read, the landings chart is "Not known: the daemon
status could not be read." and the other two still draw. Adj 1037 keeps the
page under 100,000 bytes for 13 projects and 135 runs
(`internal/relayreport/dashboard_test.go`, `TestDashboardStaticPageSize`).

### Look

Adj 945 decided the squalor palette of the style guide
(`../branding/STYLE_GUIDE.md`); S1208 applies it. *Proposed (S1208):* the
ground is #0f1419, sections are surface #18242d with lines and borders in
surface 2 #223542, text is #ffffff and muted text #b4c0c8. Headings, labels
and numbers are teal #6ee7d2. Gold #f6c177 is the warning color (over cap,
stale, out, live data incomplete, Not known) and is never a section or page
fill. Text on a teal ground (a selected project, the active filter) is black
#000000. The chart series (`dashboardSeries`) are teal, gold and their shades
and tints: #6ee7d2, #f6c177, #3fb8a5, #c99a52, #a8f1e4, #fbdcae, #2b9a88 and
#e0a95c, each at least 3:1 against the surface. The font is "Avenir Next",
"Segoe UI", "Helvetica Neue", sans-serif, and the label "SQUALOR / Relay runs"
is uppercase with 0.14em tracking. Color is never the only signal: each
warning keeps its words. Adj 945 sets that palette for the relay report too,
and adj 1035 puts the ork mark on both pages. *Proposed (S1499):* the relay
report uses the same palette and font, with the label "SQUALOR / Relay
progress", and both pages show the mark (`assets/logo.svg`) inline, 28 px
high, before the label. The inline copy drops the file's XML line and `xmlns`
address, and the mark keeps its own colors.

*Proposed (S1500):* on a screen 600 px wide or less, the pages tighten
padding, write chart labels at 22 units (about 10 px), and hide secondary
columns: Stage and Run of Runs in progress; Vendor, Tokens, Cost and Hours of
Roles and models; Run, Started, Steps, Gate runs, Tokens and Cost of Runs
(the static page's Runs has Gate runs and Cost of these), whose Project
column stays shown so a row names its project (adj 1047, S1549);
Running, OK, Tokens, Cost and Role time of the Usage table; Vendor, Tokens,
Cost, Started and Ended of a run's Steps table; Tokens and Cost of the Trends
day table (S1536); and on the relay report Size
and Note of What's left and End and Minutes of Vendor availability. The data
stays in the page, and wider screens show every column. The Slice cell still
opens a run's detail there (adj 1046). The Day cell of the Trends day table and
the Role cell of Roles and models stay on one line there, and those two first
columns are 80 px wide (S1536). A chart label at a chart's edge draws into the
padding instead of being cut, and the script places its run timeline and day
labels for the larger text, drawing again when the width crosses
600 px. The day labels of the 7-day grid drop the weekday there, so the date
fits its margin (*proposed*, S1505). A static chart hides a bar total wider than
its day or category slot and a week label too close to another label there
(S1537).

### Drill-down

Adj 946 decided the drill-down and adj 947 plain JavaScript and SVG.
*Proposed (S1208):* the page embeds the report as JSON in
`<script id="dashboard-data" type="application/json">`, and one script
(`internal/relayreport/dashboard.js`, embedded as
`dashboardScript`) reads it. It loads no library and nothing from the
network, and it exposes `window.orkDashboard` (rows, state, render and a
panels list) so later views join the same render pass. A Go test (`TestDashboardScriptsParseWithNode`, S1283, adj 976) runs `node --check` on the script and on the pages' inline scripts, and skips when node is not on PATH.

- Project filter: each project name in the Projects table is a button. A
  click shows only that project's Projects, Runs in progress and Needs you
  rows, its bar parts and legend entry; the lede and the three cards show its
  `dash_project` numbers, and the landings chart is redrawn from its
  `dash_hour` rows. The line of earlier landings not drawn counts only that
  project's and is hidden when it has none. When the filter leaves Runs in
  progress or Needs you with no row, or the chart with no landing, the empty
  table or chart is hidden and the section says "Nothing running for NAME.",
  "Nothing needs you for NAME." or "No landings for NAME in the last 24
  hours.". The filter bar under the lede reads "All projects", or
  "Showing NAME" with a "Show all projects" button that clears it. Slots, the
  7-day grid, Vendor availability and Usage by vendor and model have no per-project rows;
  while a filter is on they say "All projects; this section does not filter by
  project." Under a live error the filter still works on the rows shown, and
  every "Not known" stays.
- Sorting: each table's headers are buttons, so the mouse and the keyboard
  sort by any column, ascending then descending, and the script sets
  `aria-sort` on the sorted header; every other header shows a muted up-down
  arrow, so a header reads as sortable before the first sort (*proposed*,
  S1235). A cell sorts by its `data-sort` attribute when set, else by its
  text; a value that starts with a number sorts as that number.
- View state: the URL hash holds `key=value` pairs joined by `&`, each
  encoded with `encodeURIComponent`: `project`, the keys `run`, `runs`, `range`,
  `from` and `to` that later views use, and `sort=TABLEID:COL:asc|desc`, one
  entry per sorted table joined by commas. The script reads it at load and on
  `hashchange`.
- Refresh: the static page reloads with `location.reload()` every 30 seconds
  and the live page on a report event, so the hash, and with it the filter
  and the sort, stays. Without JavaScript the page shows every row as before
  and refreshes by `<noscript><meta http-equiv="refresh" content="30"></noscript>`.
- Times: the script shows each time and day it draws or rewrites in the
  viewing browser's zone through Intl (S1203, Jon 2026-12-11), with no
  setting, a time through one helper, `fmtTime`, and a day through `fmtDay`.
  That covers the Runs table, the run detail, and the Landings by hour axis
  labels, bar titles and "before" line, which keep the builder's hour buckets.
  The captions under the Landings by hour chart, the Runs table and the run
  detail name the browser zone, with the builder's `zone` as the fallback. The
  static page, the day rows, the week grid, the vendor availability times and
  the other captions keep the builder's zone.

### Roles and models

Adj 946 decided the panel and its filters. *Proposed (S1209; adj 946):* the
layout and the wording. After Landings by hour the page has a wide section
"Roles and models" (`id="models"`): one row per role, vendor and model with
Steps, OK share, Landed runs, Tokens ("1,200"), Cost ("$0.60", or "not
reported" when no step reported a cost) and Hours (to one decimal). The rows
are the `dash_model` rows of the chosen window, project and role, summed per
role, vendor and model and sorted by role, vendor and model; the builder
counts them, and the page only adds them up (`internal/relayreport/dashboard.go`,
`models`).

- Definitions, as the section's note says: steps count when they end; OK
  share is the steps that exited ok over the steps, rounded to a whole
  percent; landed runs credit a committed run to its last OK implementer
  step, so they show on implementer rows only and other rows read "-".
  Hours and cost round half up, in the builder and in the script alike.
- Filters: three range buttons, "24 h", "7 d" and "All time"
  (`data-range` 24h, 7d and all, with `aria-pressed`; 24 h by default), a
  project select ("All projects" and each project of the `dash_model` rows)
  and a role select ("All roles" and each role, in name order). The hash keys
  are `range`, `mproject` (`*` is all projects) and `mrole`. The page-wide
  project filter sets the project select too, and a click on it or on "Show
  all projects" drops `mproject`; choosing a project in the select does not
  change the page-wide filter. With no row for the filters the section says
  "No role steps match these filters." and hides the table, header row
  included, until a row matches again.
- Sorting: the table (`model-rows`) sorts by every column like the other
  tables; its number cells sort by `data-sort` (a cost not reported and a
  "-" sort as -1), and the sort stays across a redraw.
- Without JavaScript the table shows the 24-hour rows of all projects. With
  no `dash_model` row the section says "No role steps recorded." When the
  daemon status cannot be read, every landed runs cell says "Not known"
  (adj 940, 942), the note adds "Landed runs are not known: the daemon
  status could not be read.", and the other cells still show, since they
  come from the run records.

### Trends

Adj 946 decided the all-time charts, the hover values and the range brush,
adj 947 inline SVG from the page's own script, and adj 945 the teal and gold
series. *Proposed (S1210; adj 946, 947):* the chart forms and the wording.
After Roles and models the page has a wide section "Trends" (`id="trends"`)
with five per-day charts, each an `<svg role="img">` with an `aria-label`:
Landings per day, by project (`trend-landed`, bars stacked by project, from
the `dash_landed_day` rows); Role steps per day, by vendor (`trend-steps`,
bars stacked by vendor, from the `dash_day` rows); Failed role steps per day
(`trend-failed`); Tokens per day (`trend-tokens`); and Cost per day, where
reported (`trend-cost`), which draws only the cost the steps report. The
script (`internal/relayreport/dashboard.js`, `drawTrends`) draws them.

- Days: every day from the first to the last day of the `dash_day` and
  `dash_landed_day` rows, a day with no row drawn as zero, in now's zone.
  The page-wide project filter applies to every chart. *Proposed (S1281):*
  when the project filter names a project with no row in the history, the
  section says "No run history for PROJECT." (`trend-empty`) and hides the
  charts, the brush and the controls.
- Look: each stacked chart has a legend, and each project or vendor keeps
  its fill (`--p0` to `--p7`) by name order; *proposed* (S1280), a
  project's place in that order is among the projects of both this chart
  and Landings by hour, so it has the same fill in each. The y-axis labels
  0 and the peak; the tokens axis writes a peak of 10,000 or more as "45k" or
  "12.3M", and the cost axis writes "$0.60" under $100, whole dollars to
  $9999, then "$45k", so the label fits left of the plot. Day labels mark
  the first day, the last day and each Monday, leaving out a Monday label
  too close to another label to read.
- Hover: each day is a group with an SVG `<title>` that holds its values.
  *Proposed (S1278):* each chart is one tab stop, on the marked day (or the
  last day; that day has `tabindex="0"`, the others `tabindex="-1"`), and
  the Left and Right arrows move between days, Home and End to the first
  and last day. Pointing at or focusing a day writes "DAY: N landed
  (alpha 1, beta 1); N steps (claude 2, codex 2); N failed; N tokens; $N"
  to the readout (`trend-readout`, `aria-live="polite"`) and marks that day
  on every chart. A day with no reported cost ends "cost not reported".
- Range: dragging across the brush (`trend-brush`, a strip of steps per day
  over the whole history) picks a range of days, and the five charts show
  only that range; *proposed (S1279):* a click on the brush without a drag
  leaves the range as it was, and a one-day range is set with the two date
  inputs. The two date inputs (`trend-from`, `trend-to`, with min and max at
  the first and last day) show and set the same range, and "Whole history"
  clears it. The range is `from` and `to` in the view state, so a reload
  keeps it.
- Without JavaScript a `<noscript>` table lists each day that has a row,
  newest first, with Day, Landed, Steps, Failed, Tokens ("1,600") and Cost
  ("$0.60", or "not reported"), summed over projects and vendors
  (`internal/relayreport/dashboard.go`, `days`). The controls, the brush,
  the readout and the charts sit in a box (`trend-charts`) that stays
  hidden until the script draws them, so the page without JavaScript shows
  no empty chart or dead control. With no `dash_day` or `dash_landed_day`
  row the section says "No run history yet."
- When the daemon status cannot be read, the landings chart says "Not
  known: the daemon status could not be read." and the table's Landed
  column says "Not known" (adj 940, 942), as Landings by hour does; the
  readout says "landings not known". The Not known line sits outside the
  hidden box, so it shows with and without JavaScript. The step, token and
  cost charts still show, since they come from the run records.

### Runs

Adj 946 decided that a click on a run shows its role steps, and adj 948 that
the page carries every run record. *Proposed (S1211; adj 946):* the table
and the wording. After Trends the page has a wide section "Runs"
(`id="runs"`) with one row per `dash_record` row: Project, Slice, Run,
State, Started (created), Updated, Steps, Fix rounds, Gate runs, Tokens
("1,600") and Cost ("$0.60", or "not reported"). Times read
"YYYY-MM-DD HH:MM" in now's zone, or "-" when not set.

- Order: newest update first; a run with no update sorts by its creation.
  Only the newest 50 show until a "Show all N runs" button is pressed,
  which sets `runs=all` in the view state, so a reload keeps it. The
  builder's no-script table holds the same newest 50
  (`internal/relayreport/dashboard.go`, `dashboardViewOf`); the script
  draws the table again from the rows (`drawRuns`).
- Filter and sort: the table (`run-rows`) follows the page-wide project
  filter, and N counts that project's runs. When the filter leaves no row it
  says "No runs recorded for NAME.". It sorts like the other tables.
- Each run cell is a button with `data-run="ID"`, as is the run cell of each
  Runs in progress row. The Slice cell of a run with a slice is such a button
  too, in both tables (adj 1046). With no `dash_record` row the section says
  "No runs recorded."

### Run detail

Adj 946 decided the run timeline: the run's role steps on a time axis showing
waits, fix rounds and gate retries. *Proposed (S1211; adj 946):* the
readings of the run record below, the layout and the wording. A click on a
run button sets `run` in the view state, so the detail survives a reload
and a link with `#run=ID` opens it. The panel (`run-detail`, a section under
the Runs table with `aria-live="polite"`) stays empty and hidden until a run
is chosen; "Close" clears `run`, and a run with no `dash_record` row clears
it too, with a line under the Runs heading, "Run ID has no record on this
page yet.", focused so it scrolls into view. Without JavaScript the section
says "Run detail needs JavaScript." *Proposed (S1289):* the panel is drawn
again only when the chosen run changes, so a sort, a filter or Show all does
not have a screen reader read it out again. *Proposed (S1290):* a project
filter that leaves out the chosen run's project clears `run` too, so the
panel closes.

- Readings (`internal/relayreport/dashboard.js`): a wait is a gap between
  one step's end and the next step's start in which no step runs, or, for a
  run whose steps have all ended, the gap from the last end to the run's
  update (`runWaits`); a fix round is an implementer step of round 2 or more,
  "fix round N-1"; a gate retry is every gate step after the run's first,
  "gate retry K" (`stepLabel`). The run record holds no other wait times.
- Head: the run's project, slice, state, created and updated times.
- Steps: a table of the run's `dash_step` rows in record order
  (`runSteps`): Role, Vendor, Model, Round (with its fix round or gate retry),
  Exit ("ok", or the exit in gold with its word), Tokens, Cost (or "not
  reported"), Started, Ended (or "running") and Time ("40m 0s"; a running
  step counts to now). *Proposed (S1291):* a step with no end is running
  only while the run is live; on a run that is not live its Ended and Time
  read "-" and the timeline leaves it out.
- Timeline: an SVG with a time axis from the first step's start to the last
  step's end, or now while a step runs, or the run's update for a wait that
  ends the run, with the start, middle and end times. One lane per role, in
  the order implementer, architect, reviewer, ui, gate, then the other roles
  in name order. Each step is a bar from its start to its end: teal for an
  ok exit, gold for any other exit, hatched while it runs. The bar says its
  exit when it is wide enough, and its `<title>` always says the step's
  line. A fix round or a gate retry is labelled on its bar ("fix round 1",
  "gate retry 1"), or just after a bar too narrow for it (before the bar when
  after it would pass the timeline's right edge). Waits are dashed
  gaps on a lane under the roles, labelled "wait 12m" when wide enough and
  titled with their times. Pointing at or focusing a step or a wait writes
  its line to the readout under the timeline (`run-readout`).

*Proposed (S1352):* `relayreport.RunDetailText` writes the same panel as plain text, the Steps table and the Timeline as one line per step and wait, from the same rows. The CLI render fixture `dashboard-run-detail` writes it (`go test ./internal/cli -run TestRenderCLIViews -renders DIR -render-fixture dashboard-run-detail`), so the UI pass can read the panel without a browser.

## Command

*Proposed (S1101; adj 924, 929, 932, 940, 942).*

    ork dashboard [--all | --project NAME] [--html [--out DIR]]
                  [--addr HOST:PORT] [--since DATE] [--release KEY] [--static]

The command is `internal/cli/dashboard.go`, `dashboard`.

- No flag, or `--all`: serve the all-projects page live in the foreground
  until Ctrl-C. All projects is the default.
- `--html`: write the static page instead, and print the path of
  `dashboard.json` and of `dashboard.html`, one per line. The default
  directory is `$XDG_STATE_HOME/ork/reports/all/` (adj 932), falling back to
  `~/.local/state/ork/reports/all/`; a project report directory is a 64-hex
  key, so `all` never collides with one ([state.md](state.md)).
- `--out DIR`: write both files there instead; needs `--html`.
- `--static`, with `--html` only: without `--project` it writes the small
  page (adj 1033, Static page above); with `--project`, `relay-report.html` is
  written with no script, no refresh and a fixed generated-at line (adj 1033;
  *proposed*, S1498). Without `--html` it is a usage error.
- `--addr HOST:PORT`: the port to serve on; the host must be `127.0.0.1` or
  `localhost`. Without it a random free port is used. Not with `--html`.
- `--project NAME`: that registered project's relay report page instead,
  served, or with `--html` written as `relay-report.json` and
  `relay-report.html`. Not with `--all`.
- `--since DATE` and `--release KEY`: passed to the relay report; they need
  `--project`, and `--release` also needs `--html`.

`--json` and any argument are usage errors, as is each pair refused above
(exit 2).

`ork dashboard publish [--out DIR]` is its own command (`internal/cli/dashboard.go`,
`dashboardPublish`). Adj 1063 decided that ork builds the static pages and the
tick session publishes them, and adj 1072 that the artifact slugs are in the
registry. The rest of this paragraph is *proposed* (S1589). The command reads
`dashboard_artifact` (`ork settings set --dashboard-artifact SLUG`) and each
project's `report_artifact` (`ork projects set NAME --report-artifact SLUG`).
With `dashboard_artifact` set it writes the static all-projects page into
`DIR/all`, and for each project with a `report_artifact` it writes that
project's static relay report into `DIR/projects/NAME`. DIR is `reports/publish`
of ork's state directory unless `--out` names one. It then writes
`DIR/publish.json` and prints its path. The file holds `built_at` (RFC 3339,
UTC) and `pages`, one entry per page with `page` (`all` or `project`),
`project` (project pages only), `slug`, `as` (`index.html`, the name the
artifact serves) and `path` (the built page, absolute). An older
`publish.json` is removed first, so a failed build, or a registry with no
slug, exits 1 and leaves no list. `--out` is the only flag. ork does not
publish: the session calls `publish_files` for each entry with its `slug`,
`as` and `path`.

The per-project page replaced `ork stats --report` and `ork stats --serve`
in v1.4 (S1103, adj 927). For one release (adj 930) `ork stats` still
parses their flags, runs nothing and exits 2 with one line:

    ork: stats: --report was removed; run ork dashboard --project NAME --html [--out DIR] [--release KEY] (it writes relay-report.json and the page)
    ork: stats: --serve was removed; run ork dashboard --project NAME [--addr HOST:PORT] (ork dashboard serves all projects)

The first is for `--report`, `--html`, `--out` and `--release`, the second
for `--serve` and `--addr`; a later release drops the flags.

Serving uses the report server (`internal/cli/statsserve.go`,
`serveReport`; adj 859, 880, 881): it listens on 127.0.0.1 only and prints
`serving all projects at http://127.0.0.1:PORT/TOKEN/` and
`press Ctrl-C to stop`. TOKEN is 16 random bytes in hex. A wrong token or
path is 404, a Host header that is not `127.0.0.1` or `localhost` with the
server's port is 403, and a method other than GET is 405. Under `/TOKEN/`
it serves the live page, `report.json` (the rows) and `events`. The command
holds one daemon connection subscribed to every registered project; a
notice of any project that names a run, the open adj records or the items
rebuilds the page after a 2-second settle and sends a report event, and
the page reloads. A failed rebuild keeps the last page and writes one
`dashboard: rebuild failed` line on stderr; a lost connection writes one
`dashboard: daemon connection lost; retrying` line and is tried again
every 30 seconds. The server writes no file, and the daemon opens no TCP
port.

Each build reads the registry (caps and the global cap) and one status call
for every project. When no daemon answers, the command starts one, as
`ork status` does (adj 929). When the status still cannot be read, the page
builds from the registry alone: `LiveError` is "daemon: " and the error,
each registered project shows with its cap, and the live parts say "Not
known" as above (adj 940). The run store is not read for landings
(adj 942). `ork dashboard --html` then still exits 0.

Each build also lists ork's run store once, read-only, for the vendor rows,
with or without the status (S1102; `internal/cli/dashboard.go`,
`dashboardInput`). A record that cannot be read is named on stderr as
`dashboard: run records: ERR`; the readable records stay and the page
still builds.
