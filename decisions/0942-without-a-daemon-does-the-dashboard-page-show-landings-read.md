---
{
  "id": 942,
  "title": "Without a daemon, does the dashboard page show landings read from the run store, or \"Not known\" as adj 940 decided?",
  "status": "decided",
  "key": "dashboard.partial-landings",
  "asked_by": "Jon",
  "decided_by": "Jon",
  "created": "2026-12-04",
  "decided_at": "2026-12-04",
  "context": "Question: Without a daemon, does the dashboard page show landings read from the run store, or \"Not known\" as adj 940 decided?\nOptions:\n1. not-known: follow adj 940. Step 4 fills only Name and Cap in partial mode, as the `DashboardInput` doc says, and does not read the run store. TestDashboardWithoutDaemonIsPartial checks for \"Live data incomplete: daemon:\", alpha's cap 2, and \"Not known\" in the Landed 24 h column.\n2. run-store: S1101 also changes `internal/relayreport/dashboard.go` and `internal/relayreport/dashboard.html` (both added to Files) so a page with a live error still shows Landed 24 h and the chart from committed run records. It rewrites S1100's `TestDashboardPageLiveError` to match and supersedes adj 940.\nRecommend: 1 - adj 940 is the newest record on this and S1100's tests enforce it. As written, step 4 and the test cannot pass: S1100's `dashboard.html` shows \"Not known\" for every landing count and chart under a live error, and the slice lists `dashboard.go` as read-only.\nDecision key: dashboard.partial-landings",
  "decision": "not-known: follow adj 940. Step 4 fills only Name and Cap in partial mode, as the `DashboardInput` doc says, and does not read the run store. TestDashboardWithoutDaemonIsPartial checks for \"Live data incomplete: daemon:\", alpha's cap 2, and \"Not known\" in the Landed 24 h column.",
  "rationale": "Answered in ork on 2026-12-04: Without a daemon, does the dashboard page show landings read from the run store, or \"Not known\" as adj 940 decided? (S1101)",
  "refs": [
    "S1101"
  ],
  "history": [
    {
      "date": "2026-12-04",
      "event": "ask"
    },
    {
      "date": "2026-12-04",
      "event": "decide"
    }
  ]
}
---
