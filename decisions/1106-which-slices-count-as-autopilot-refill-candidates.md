---
{
  "id": 1106,
  "title": "Which slices count as autopilot refill candidates?",
  "status": "decided",
  "key": "launch.autopilot-refill-candidates",
  "asked_by": "Jon",
  "decided_by": "Jon",
  "created": "2026-12-09",
  "decided_at": "2026-12-09",
  "context": "Question: Which slices count as autopilot refill candidates?\nOptions:\n1. Include cap-deferred: take the next wave's items plus those NextWave deferred only because of the cap, so a free local slot is used\n2. Waves only: take only the items in the wave itself, so a free local slot stays unused when the cap holds a local slice back\nRecommend: 1 - the failing test for local slots (global cap 1, one cloud run active, local slots free) needs a slice the cap deferred\nDecision key: launch.autopilot-refill-candidates",
  "decision": "1",
  "rationale": "Answered in ork on 2026-12-09: Which slices count as autopilot refill candidates?",
  "refs": [
    "S1617"
  ],
  "history": [
    {
      "date": "2026-12-09",
      "event": "ask"
    },
    {
      "date": "2026-12-09",
      "event": "decide"
    }
  ]
}
---
