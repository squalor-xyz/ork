---
{
  "id": 1054,
  "title": "How should the static bar charts thin their totals when they would run into each other at the phone text size (S1548)?",
  "status": "decided",
  "key": "ui.dashboard-phone-bar-totals",
  "asked_by": "Jon",
  "decided_by": "Jon",
  "recorded_by": "Claude",
  "via": "wave-tick standing instruction 2026-12-07: take the recommendation on routine owner questions",
  "created": "2026-12-07",
  "decided_at": "2026-12-07",
  "context": "barChart.SVG writes a total over every bar (internal/relayreport/svgbars.go, SVG). The phone rule sets svg text to 22 units (dashboard.html and dashboard_static.html, @media max-width:600px). Every day chart today has 14 slots (dashboardStaticDays, pageRunDays, specDays), a step of 48 units, so 3-digit totals fit and 4-digit ones do not; the gate's arithmetic puts the 3-digit overlap past about 18 days. The script's own Trends charts (drawTrend in dashboard.js) write no totals.",
  "options": [
    {
      "label": "fit-or-skip",
      "summary": "barChart works out each total's width at 22 units; when the widest does not fit the step, it marks every other total, counted back from the last bar, with class opt, so the phone rule hides them and wide screens keep all"
    },
    {
      "label": "phone-hide",
      "summary": "every bar total carries class opt, so a phone shows none; the titles and the peak label keep the values"
    },
    {
      "label": "drop-totals",
      "summary": "day charts write no totals at all, as the script's Trends charts do; category charts keep theirs"
    },
    {
      "label": "retire",
      "summary": "no change; 14-slot charts fit up to 3 digits, and S1548 is retired"
    }
  ],
  "recommendation": {
    "label": "fit-or-skip",
    "reasoning": "It changes nothing until totals really collide, keeps every total on a wide screen and the last bar's total on a phone; it is pure Go plus the existing opt rule."
  },
  "decision": "fit-or-skip",
  "rationale": "Recommended option taken under the owner's standing wave-tick instruction (2026-12-07).",
  "refs": [
    "S1548"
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
