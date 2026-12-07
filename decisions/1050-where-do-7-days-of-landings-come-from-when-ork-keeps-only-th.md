---
{
  "id": 1050,
  "title": "Where do 7 days of landings come from, when ork keeps only the latest 100 finished runs?",
  "status": "decided",
  "key": "dashboard.week-landings-source",
  "asked_by": "Jon",
  "decided_by": "Jon",
  "created": "2026-12-07",
  "decided_at": "2026-12-07",
  "context": "Question: Where do 7 days of landings come from, when ork keeps only the latest 100 finished runs?\nOptions:\n1. age-retention: also keep every finished run updated in the last 8 days, which changes state.runs-retention; the slice's source and rows stay as written\n2. landing-log: ork records each landing's project and time in a new file of its own, kept at least 8 days, and the grid reads that\n3. as-kept: draw only the runs ork keeps, say so on the page, and work out the rates over the span those runs cover\nRecommend: 1 - it gives a true 7 days without a new file or reader; the cost is more run records and logs on disk and a larger dashboard.json\nDecision key: dashboard.week-landings-source\n\nThe spec says the run records already hold the landings. Adj 14 (`state.runs-retention`, count-100) keeps the latest 100 finished runs, and `internal/daemon/landed.go` (`pruneRunsLocked`) removes older landed ones from the one store. At the spec's own figure of 38 landings in 24 hours, 100 runs cover less than 3 days. The older rows of the grid would be empty and the daily and hourly rates too low. Options 1 and 2 add files and tests that the slice does not list.",
  "decision": "age-retention: also keep every finished run updated in the last 8 days, which changes state.runs-retention; the slice's source and rows stay as written",
  "rationale": "Answered in ork on 2026-12-07: Where do 7 days of landings come from, when ork keeps only the latest 100 finished runs? (S1505)",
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
