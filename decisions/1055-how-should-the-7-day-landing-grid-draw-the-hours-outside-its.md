---
{
  "id": 1055,
  "title": "How should the 7-day landing grid draw the hours outside its 168-hour window (S1567)?",
  "status": "decided",
  "key": "ui.dashboard-week-grid-outside",
  "asked_by": "Jon",
  "decided_by": "Jon",
  "recorded_by": "Claude",
  "via": "wave-tick standing instruction 2026-12-07: take the recommendation on routine owner questions",
  "created": "2026-12-07",
  "decided_at": "2026-12-07",
  "context": "hourGrid (internal/relayreport/svggrid.go) draws all 24 cells of each day row; a cell with no count is h0, so the hours before the window on the first row and the hours still to come on the last row look like hours with no landing (at 07:38 the last row shows 16 future hours that way). hourGrid gets only days and counts, so the caller (dashboard.go, the WeekGrid build) would pass the window's first and last hour. docs/dashboard.md item 8 (S1505) describes the grid.",
  "options": [
    {
      "label": "undrawn",
      "summary": "cells outside the window are not drawn; the row keeps its place, so the first and last rows look shorter"
    },
    {
      "label": "outline",
      "summary": "cells outside the window are drawn as an outline with no fill (a new class, say hout), titled 'outside the last 7 days'"
    },
    {
      "label": "retire",
      "summary": "keep h0 for them and retire S1567"
    }
  ],
  "recommendation": {
    "label": "undrawn",
    "reasoning": "Least markup and no new style; an empty place reads as no data, which is what it is."
  },
  "decision": "undrawn",
  "rationale": "Recommended option taken under the owner's standing wave-tick instruction (2026-12-07).",
  "refs": [
    "S1567"
  ],
  "history": [
    {
      "date": "2026-12-07",
      "event": "ask"
    },
    {
      "date": "2026-12-07",
      "event": "decide"
    }
  ]
}
---
