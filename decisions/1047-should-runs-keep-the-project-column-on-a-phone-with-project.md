---
{
  "id": 1047,
  "title": "Should Runs keep the Project column on a phone? With Project and Run both hidden, a row shows only Slice, State, Updated and Fix rounds, so the same slice id in two projects looks the same (`dashboard.html:103`, `dashboard_static.html:64`). The static page has no project filter to tell them apart. CONFIRMED.",
  "status": "decided",
  "key": "ui.dashboard-phone-runs-project",
  "asked_by": "Jon",
  "decided_by": "Jon",
  "created": "2026-12-07",
  "decided_at": "2026-12-07",
  "context": "Question: Should Runs keep the Project column on a phone? With Project and Run both hidden, a row shows only Slice, State, Updated and Fix rounds, so the same slice id in two projects looks the same (`dashboard.html:103`, `dashboard_static.html:64`). The static page has no project filter to tell them apart. CONFIRMED.\nOptions:\n1. show-project: keep Project visible in Runs, five columns of about 69 px at 400 px\n2. hide-project: keep the spec's list, four columns of about 86 px\nRecommend: 1 - the page covers all projects, and the row's identity matters more than the extra 17 px per column",
  "decision": "Keep the Project column visible on a phone on the all-projects pages; hide only Run there (Run stays reachable through the Slice button from finding 1).",
  "rationale": "Answered in ork on 2026-12-07: Should Runs keep the Project column on a phone? With Project and Run both hidden, a row shows only Slice, State, Updated and Fix rounds, so the same slice id in two projects looks the same (`dashboard.html:103`, `dashboard_static.html:64`). The static page has no project filter to tell them apart. CONFIRMED.",
  "refs": [
    "S1500"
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
