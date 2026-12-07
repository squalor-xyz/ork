---
{
  "id": 1051,
  "title": "How does a 168-hour window fit a grid of 7 calendar-day rows?",
  "status": "decided",
  "key": "ui.dashboard-week-grid",
  "asked_by": "Jon",
  "decided_by": "Jon",
  "created": "2026-12-07",
  "decided_at": "2026-12-07",
  "context": "Question: How does a 168-hour window fit a grid of 7 calendar-day rows?\nOptions:\n1. eight-rows: keep the 168-hour window and draw one row for each day it touches, so 8 rows except in the 23:00 hour\n2. calendar-days: count from 00:00 six days ago to the current hour, draw 7 rows, and work out the rates over the hours elapsed\n3. note-undrawn: keep the window and 7 rows, and say how many earlier landings are not drawn, as Landings by hour does\nRecommend: 1 - every counted landing is drawn, and the rows, the rate line and TestBuildDashboardWeekHours stay as written\nDecision key: ui.dashboard-week-grid\n\nAt 07:38 on 12-07 the window starts at 08:00 on 11-30, but the 7 days that end today start on 12-01. Landings from 08:00 to 23:59 on 11-30 would be in the rows and the total, with no cell to show them.\n\nFinding: Implement step 6 and the acceptance criteria mark text that cites decided adj 1034 as *proposed*; drop the marker.\nFinding: Implement step 5 says to add `week-hours` to a list in `dashboard.js`; there is no list. The script shows every `.nofilter` element, so `dashboard.js` needs no change.\nFinding: S1500 added a phone `@media` rule that must stay last in each page's style block (`checkPhoneBlock`), so put the new `.h0` to `.h4` CSS before it.\nFinding: that phone rule draws SVG text at 22 units, so a `MM-DD ddd` label is wider than the 72-unit left margin; the grid's geometry has to allow for it.\nFinding: step 6 should also add the new section to the section order under `### Static page` in `docs/dashboard.md`, and to the paragraph there that lists what says \"Not known\" under a live error.",
  "decision": "eight-rows: keep the 168-hour window and draw one row for each day it touches, so 8 rows except in the 23:00 hour",
  "rationale": "Answered in ork on 2026-12-07: How does a 168-hour window fit a grid of 7 calendar-day rows? (S1505)",
  "refs": [
    "S1505"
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
