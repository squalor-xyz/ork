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
(committed, dismissed, superseded) are not listed.

### Row kinds

| Kind | Key | Fields | Source |
|---|---|---|---|
| `dash_totals` | `totals` | running, needs_you, landed_24h, active_projects, projects, global_cap, live_error, now, zone | sums of the rows below; global cap from the registry; now and its zone abbreviation from the builder's clock |
| `dash_project` | `project:NAME` | project, running, cap, over_cap, needs_you, landed_24h, unavailable | running from the status runs; cap from the registry (0 is unset); needs_you is the daemon's own count |
| `dash_run` | `run:ID` | project, item, run, state, section, updated, minutes, doing, wait | each status run that is not hidden; doing is the role, vendor and model of the last role that has not ended; wait is cut to 140 runes |
| `dash_need` | `need:PROJECT:KIND:ID` | project, type, id, title | the status needs (decision, held slice, spec question), then one `run` need per run that waits on the owner |
| `dash_landed` | `landed:RUN` | project, item, run, at | committed runs updated within the 24 hours before now |
| `dash_hour` | `hour:HOUR:PROJECT` | hour, project, count | landings by hour in now's zone; only hours with a landing are rows |

A need's kind is its `type` field, since `kind` names the row kind.

### Sections

1. A lede: "N runs in progress across M projects; K items need you; L runs
   landed in the last 24 hours."
2. Three cards: Running now, Needs you, Landed 24 h.
3. Projects: running, cap ("unset" when none), needs you and landed in 24 h.
   A running count over the cap reads "N over cap" in amber. A project the
   daemon marks unavailable has "(project unavailable)" after its landed
   count. Projects with nothing running, nothing that needs you, no landing
   and no cap are left out, with a line "N idle projects not shown". A line
   "Global cap: N." follows when the registry sets a global cap.
4. Runs in progress: project, slice, stage, running role, minutes since the
   last update and run id. Over 30 minutes reads "N stale" in amber.
5. Needs you: project, kind, item and what.
6. Landings by hour: 24 stacked bars for the 24 hours that end at the current
   hour, one fill per project from a palette of 8, each part titled
   "PROJECT: N landed, HH:00", the total above each bar, a legend with the
   project names and the zone. A landing of the last 24 hours that falls in
   the hour before the first bar is not drawn; the page says "N earlier
   landing(s) (before HH:00) not drawn", and the Landed 24 h count includes
   it. With no landing it says "No landings in the last 24 hours."

Color is never the only signal: over cap, stale and the bar counts are also
words or numbers.

When the daemon status cannot be read, the lede reads "Not known: runs in
progress, items that need you and runs landed in the last 24 hours across M
projects.", with "Live data incomplete: TEXT" under it. Running now, Landed
24 h, Runs in progress, Needs you, Landings by hour and each project's
running, needs-you and landed cells say "Not known": landings come from the
same status, so a zero would be false (adj 940). Projects and caps still
show, and no project is left out as idle, since its activity is not known.

The static page refreshes every 30 seconds. The live page has no refresh and
one inline `EventSource` on the relative `events` stream that reloads on a
report event, as the relay report's served page does. Neither loads anything
from the network.

## Command

S1101 adds `ork dashboard`.
