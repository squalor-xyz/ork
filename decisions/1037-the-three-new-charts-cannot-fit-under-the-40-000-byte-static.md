---
{
  "id": 1037,
  "title": "The three new charts cannot fit under the 40,000-byte static page test; which gives way?",
  "status": "decided",
  "key": "ui.dashboard-static-size",
  "asked_by": "Jon",
  "decided_by": "Jon",
  "created": "2026-12-07",
  "decided_at": "2026-12-07",
  "context": "Question: The three new charts cannot fit under the 40,000-byte static page test; which gives way?\nOptions:\n1. raise-limit: keep the charts as specced and change `TestDashboardStaticPageSize` to under 100,000 bytes (about 60,000 estimated after this slice; S1505 adds a grid later)\n2. no-titles: omit the hover titles from all static page charts, including Landings by hour, update the tests that assert them, and set the limit to 50,000 bytes (about 47,000 estimated)\nRecommend: 1 - the page is already 38,823 bytes, leaving 1,177 for about 160 new bar parts, and 100,000 leaves room for S1505 while staying far below the 438 KB interactive page\nDecision key: ui.dashboard-static-size\nFinding: the 38,823-byte figure is from S1496's landing note. The new page sizes are estimates, not measurements, because writing a scratch measuring test to the temp directory was denied.\nFinding: S1500 and S1505 also require `TestDashboardStaticPageSize` to pass, so they share this answer.\nFinding: Implement step 5 should drop the *Proposed* marker, because its text cites decided adj 947 and 1033. The Check line \"describes the charts as proposed with this slice\" should drop \"as proposed\" too.\nFinding: the Trends section in `internal/relayreport/dashboard_static.html` has no `id=\"trends\"`, which `TestDashboardStaticPageTrendCharts` looks in. Step 4 should add it.\nFinding: S1496 added \"Trends (the day table, cut to the newest 14 days)\" under ### Static page in `docs/dashboard.md`. Step 5 should also change that line to mention the charts.\nFinding: with plot top 8, the total above the tallest bar would be clipped, since the labels are 10 units high. Leave label room above the peak bar, as `dashLabelH` does in `internal/relayreport/dashboard.go`.\nFinding: give each chart a series only for projects or vendors with a value in the 14 days, as the script's `legend` does. Keep each fill index from the full name order.",
  "decision": "raise-limit: keep the charts as specced and change `TestDashboardStaticPageSize` to under 100,000 bytes (about 60,000 estimated after this slice; S1505 adds a grid later)",
  "rationale": "Answered in ork on 2026-12-07: The three new charts cannot fit under the 40,000-byte static page test; which gives way? (S1497)",
  "refs": [
    "S1497"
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
