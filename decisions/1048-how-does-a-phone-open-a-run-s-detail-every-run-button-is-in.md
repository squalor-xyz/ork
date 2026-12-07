---
{
  "id": 1048,
  "title": "How does a phone open a run's detail? Every run button is in a hidden Run column (`dashboard.html:70`, `dashboard.html:103`, `dashboard.js:851`), so at 600 px or less only a `#run=ID` link opens the panel. The page still says \"A click on a run shows its role steps and timeline\", and the Steps columns you chose for phones cannot be reached by tapping. CONFIRMED.",
  "status": "decided",
  "key": "ui.dashboard-phone-run-detail",
  "asked_by": "Jon",
  "decided_by": "Jon",
  "created": "2026-12-07",
  "decided_at": "2026-12-07",
  "context": "Question: How does a phone open a run's detail? Every run button is in a hidden Run column (`dashboard.html:70`, `dashboard.html:103`, `dashboard.js:851`), so at 600 px or less only a `#run=ID` link opens the panel. The page still says \"A click on a run shows its role steps and timeline\", and the Steps columns you chose for phones cannot be reached by tapping. CONFIRMED.\nOptions:\n1. show-run: keep the Run column of the Runs table visible on a phone, as a fifth column\n2. slice-opens-run: make the Slice cell of Runs and Runs in progress a run button too, and keep Run hidden\n3. leave-hidden: run detail is for wide screens; a phone needs landscape or a link\nRecommend: 2 - it restores the tap without bringing back the long run id that breaks across lines",
  "decision": "Resolved by adj 1046: the Slice cell is a data-run button in Runs in progress, Runs and drawRuns (dashboard.html:70, :103, dashboard.js:840).",
  "rationale": "Answered in ork on 2026-12-07: How does a phone open a run's detail? Every run button is in a hidden Run column (`dashboard.html:70`, `dashboard.html:103`, `dashboard.js:851`), so at 600 px or less only a `#run=ID` link opens the panel. The page still says \"A click on a run shows its role steps and timeline\", and the Steps columns you chose for phones cannot be reached by tapping. CONFIRMED.",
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
